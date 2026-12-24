package org.non24.planner.data

import java.io.IOException
import java.security.MessageDigest
import java.time.Instant
import java.time.ZoneId
import java.util.UUID
import javax.net.ssl.SSLException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.non24.planner.domain.SleepEpisode

data class SyncConfig(
    val baseUrl: String,
    val token: String,
    val homeZoneId: String,
    val queueScope: String,
    /** PEM of the one certificate the server is known by (ADR-0090). */
    val serverCertificate: String? = null,
    /** What the server calls itself: a random name to find it by, and one for people. */
    val serverId: String = "",
    val serverName: String = "",
    /** This phone, as the server lists it. */
    val deviceId: String = "",
) {
    fun homeZone(): ZoneId = ZoneId.of(homeZoneId)

    fun server(): SyncServer = SyncServer(baseUrl, serverCertificate)
}

interface SyncConfigStore {
    fun load(): SyncConfig?
    fun save(config: SyncConfig)
    fun clear()
}

/** Four thousand records in one go: years of nights, the first time a phone reads them all. */
const val MAX_SYNC_BATCHES = 40
private const val MAX_PULL_PAGES = 100

/** One process-wide repository serializes enrollment, durable mapping and bounded uploads. */
class BackendSyncRepository(
    private val outbox: SyncOutboxStore,
    private val configStore: SyncConfigStore,
    private val client: BackendSyncClient,
    private val now: () -> Instant = Instant::now,
    private val io: CoroutineDispatcher = Dispatchers.IO,
    private val replica: SyncReplicaStore,
    private val onRecordsChanged: suspend (Boolean) -> Unit = {},
    /** The phone's own copy of the choices that travel between devices (ADR-0074). */
    private val choices: ChoiceKeeper? = null,
    /** When going to sleep was tapped, until waking is (ADR-0080). */
    private val marks: SleepMarkStore = InMemorySleepMarkStore(),
    private val phoneZone: () -> ZoneId = ZoneId::systemDefault,
    private val search: ServerSearch = NetworkServerSearch(),
) {
    private val mutex = Mutex()
    private val statusState = MutableStateFlow(SyncStatus())
    val status: StateFlow<SyncStatus> = statusState.asStateFlow()
    private val companionState = MutableStateFlow(CompanionState())
    val companion: StateFlow<CompanionState> = companionState.asStateFlow()
    private val reviewState = MutableStateFlow(SleepReviewState())
    val sleepReview: StateFlow<SleepReviewState> = reviewState.asStateFlow()
    private var reviewScope: String? = null
    private val markState = MutableStateFlow(marks.marked())

    /** When "I am going to sleep" was tapped, while no waking has followed it. */
    val sleepMark: StateFlow<Instant?> = markState.asStateFlow()

    private suspend fun <T> locked(block: suspend () -> T): T =
        withContext(io) { mutex.withLock { block() } }

    private fun configuration(): SyncConfig? = configStore.load()?.also {
        outbox.activateScope(it.queueScope)
        val tokenDigest = MessageDigest.getInstance("SHA-256").digest(it.token.toByteArray()).joinToString("") { byte -> "%02x".format(byte) }
        val scope = it.queueScope + ":" + tokenDigest
        if (reviewScope != scope) { reviewState.value = SleepReviewState(); reviewScope = scope }
        replica.activateScope(scope)
    }

    suspend fun isConfigured(): Boolean = locked { configuration() != null }

    suspend fun initialise() = locked {
        val config = configuration()
        if (config == null) {
            replica.clear()
            statusState.value = SyncStatus()
            companionState.value = CompanionState()
        } else {
            publishIdle(config)
            companionState.value = replica.state()
        }
    }

    /**
     * Joins the computer a code was made for (ADR-0090). [address] is only
     * needed for a server on another network. Nothing here changes until the
     * computer has let this phone in.
     */
    suspend fun connect(code: PairingLink, label: String, address: String = ""): Result<Unit> = locked {
        syncResult {
            val link = if (address.isBlank()) code else code.at(address)
            val found = search.forCode(link) ?: throw PairingException(NOT_FOUND)
            val joined = try {
                client.join(SyncServer(found.url, found.shown), link.code, label.trim()).getOrThrow()
            } catch (_: IOException) {
                throw PairingException(NOT_FOUND)
            }
            val existing = configStore.load()
            val config = SyncConfig(
                baseUrl = normalizeSyncUrl(found.url),
                token = joined.token,
                homeZoneId = (joined.homeZoneId?.let { runCatching { ZoneId.of(it) }.getOrNull() } ?: phoneZone()).id,
                queueScope = existing?.takeIf { it.serverId == joined.serverId }?.queueScope ?: UUID.randomUUID().toString(),
                serverCertificate = found.certificate,
                serverId = joined.serverId,
                serverName = joined.serverName,
                deviceId = joined.deviceId,
            )
            // The saved generation makes a crash between these steps safe:
            // every queue access reselects it and discards obsolete generations.
            configStore.save(config)
            companionState.value = CompanionState()
            outbox.activateScope(config.queueScope)
            configuration()
            companionState.value = replica.state()
            publishIdle(config)
        }
    }

    suspend fun disable() = locked {
        val config = configStore.load()
        // Forget authorization first, so a killed process cannot resume uploads.
        configStore.clear()
        outbox.clear()
        replica.clear()
        setMark(null)
        companionState.value = CompanionState()
        statusState.value = SyncStatus()
        reviewState.value = SleepReviewState()
        reviewScope = null
        // So that it is not listed there any more. A computer that is off
        // cannot be told, and lists a phone it has not heard from.
        if (config != null && config.deviceId.isNotEmpty()) client.leave(config.server(), config.token, config.deviceId)
        Unit
    }

    suspend fun loadSleepReview(observationId: String): Result<Unit> = locked {
        val result = syncResult {
            val config = configuration() ?: error("Not enrolled")
            require(validSyncId(observationId))
            if (outbox.hasPendingManualCorrection(observationId)) {
                reviewState.value = SleepReviewState(selectedId = observationId, pending = true)
                return@syncResult
            }
            reviewState.value = SleepReviewState(selectedId = observationId, context = replica.cachedReview(observationId), loading = true)
            val raw = client.sleepReview(config.server(), config.token, observationId).getOrThrow()
            require(parseSleepReview(raw).observationId == observationId)
            replica.cacheReview(raw)
            reviewState.value = SleepReviewState(selectedId = observationId, context = parseSleepReview(raw))
        }
        result.onFailure {
            val missing = it is BackendSyncException && it.status == 404
            reviewState.value = reviewState.value.copy(loading = false, context = if (missing) null else reviewState.value.context,
                error = if (missing) "This night is no longer there. Sync to refresh the list." else "Your computer could not be asked for the latest. You can still work from what this phone last had.")
        }
        result
    }

    suspend fun saveSleepReview(review: SleepReview, start: Instant, end: Instant, classification: String, excluded: Boolean): Result<Unit> = locked {
        val result = syncResult {
            val config = configuration() ?: error("Not enrolled")
            val state = reviewState.value
            check(state.context === review && !state.stale && !state.loading && !outbox.hasPendingManualCorrection(review.observationId))
            val record = manualCorrection(review, "cor-user-" + UUID.randomUUID().toString(), now(), start, end, classification, excluded)
            outbox.enqueue(listOf(record))
            check(outbox.contains(record.recordId)) { "That night has been deleted." }
            reviewState.value = SleepReviewState(selectedId = review.observationId, pending = true)
            publishIdle(config)
        }
        result.onFailure { reviewState.value = reviewState.value.copy(error = "That could not be saved. Sync, open the night again, and set it once more.") }
        result
    }

    /**
     * Records a dose of a medication from the owner's computer, taken or
     * skipped now, and queues it for upload (ADR-0048). It shows at once as
     * pending and uploads with the next sync.
     */
    suspend fun logDose(medicationId: String, status: String): Result<Unit> = locked {
        syncResult {
            val config = configuration() ?: error("Not enrolled")
            val medication = replica.state().medications.firstOrNull { it.medicationId == medicationId }
                ?: error("That medication is no longer on your computer's list.")
            val record = doseRecord("dose-" + UUID.randomUUID().toString().replace("-", "").take(24), medication, status, now(), config.homeZone())
            outbox.enqueue(listOf(record))
            check(outbox.contains(record.recordId)) { "That medication has been deleted." }
            companionState.value = replica.state()
            publishIdle(config)
        }
    }

    /**
     * Keeps a status the owner reports on this phone and queues it for their
     * server (ADR-0070). [status] may be "cleared", which takes the last one
     * back. [minutes] is how long it stands; zero is the usual length. It shows
     * at once as waiting, and uploads with the next sync.
     */
    suspend fun reportStatus(status: String, shared: Boolean, minutes: Int = 0): Result<Unit> = locked {
        syncResult { reportStatusLocked(status, shared, minutes) }
    }

    /**
     * Changes whether the owner's links may show the status that stands, which
     * still ends when it was going to. Gives whether there was one to change.
     */
    suspend fun shareStatus(shared: Boolean): Result<Boolean> = locked {
        syncResult {
            val standing = replica.state().reportedStatus?.takeIf { it.standsAt(now()) && it.shared != shared }
            if (standing != null) reportStatusLocked(standing.status, shared, until = standing.expiresAt)
            standing != null
        }
    }

    private suspend fun reportStatusLocked(status: String, shared: Boolean, minutes: Int = 0, until: Instant? = null) {
        val config = configuration() ?: error("Not enrolled")
        // The newest report stands, so this one is made later than any the
        // phone already knows of, however the two clocks compare.
        val newest = replica.state().reportedStatus
        var at = now().truncatedTo(java.time.temporal.ChronoUnit.MILLIS)
        if (newest != null && !at.isAfter(newest.reportedAt)) at = newest.reportedAt.plusMillis(1)
        val record = statusRecord("status-" + UUID.randomUUID().toString().replace("-", "").take(24), status, at, shared, minutes, until)
        outbox.enqueue(listOf(record))
        companionState.value = replica.state()
        publishIdle(config)
    }

    /** Marks going to sleep now, or with [on] false takes the mark back. Nothing is recorded either way. */
    suspend fun markSleep(on: Boolean): Result<Unit> = locked {
        syncResult {
            configuration() ?: error("Not enrolled")
            setMark(if (on) now() else null)
        }
    }

    private fun setMark(at: Instant?) {
        marks.mark(at)
        markState.value = at
    }

    /**
     * "I woke up": records the night when the two taps make a likely one, and
     * otherwise gives the question to ask.
     */
    suspend fun wake(): Result<WakeAnswer> = locked {
        syncResult {
            val config = configuration() ?: error("Not enrolled")
            val at = now()
            val likely = replica.state().projection?.takeIf { it.freshness != "withheld" }?.forecasts?.firstOrNull()?.sleep?.start
            SleepTaps.wake(marks.marked(), at, likely).also { answer ->
                if (answer is WakeAnswer.Record) recordSleepLocked(config, answer.start, answer.end, nap = false)
            }
        }
    }

    /** Records a sleep with the times the owner gave. */
    suspend fun recordSleep(start: Instant, end: Instant, nap: Boolean): Result<Unit> = locked {
        syncResult { recordSleepLocked(configuration() ?: error("Not enrolled"), start, end, nap) }
    }

    private fun recordSleepLocked(config: SyncConfig, start: Instant, end: Instant, nap: Boolean) {
        val id = "sleep-" + UUID.randomUUID().toString().replace("-", "").take(24)
        outbox.enqueue(listOf(tappedSleepRecord(id, start, end, nap, config.homeZone(), phoneZone(), now())))
        check(outbox.contains(id)) { "The sleep could not be saved." }
        // The mark goes only once the night is safe.
        setMark(null)
        companionState.value = replica.state()
        publishIdle(config)
    }

    /** Ticks a task off, or opens it again. It shows at once and uploads with the next sync. */
    suspend fun setTaskDone(taskId: String, done: Boolean): Result<Unit> = locked {
        syncResult {
            val config = configuration() ?: error("Not enrolled")
            val current = replica.task(taskId) ?: error("That task is no longer on your list.")
            if ((current.string("status") == "done") == done) return@syncResult
            val record = tickedTask(current, done, now())
            outbox.enqueue(listOf(record))
            check(outbox.contains(record.recordId)) { "That task has been deleted." }
            companionState.value = replica.state()
            publishIdle(config)
        }
    }

    /** Puts waiting ticks on top of tasks that changed elsewhere, before they are sent. */
    private fun retickLocked() {
        outbox.waiting("task").groupBy { parsePayload(it.payload).string("task_id") }.forEach { (taskId, waiting) ->
            val change = reticked(waiting, replica.task(taskId, downloaded = true), now()) ?: return@forEach
            outbox.withdraw(change.withdraw)
            change.again?.let { outbox.enqueue(listOf(it)) }
        }
    }

    /**
     * When a choice made on this phone now is dated: after the one that
     * stands, so it is the newest wherever it arrives (ADR-0074).
     */
    suspend fun nextChoiceAt(name: String): Instant = locked {
        SharedChoices.nextChangeAt(now(), if (configuration() == null) null else replica.standingChoices()[name])
    }

    /**
     * Sends the choices made on this phone that are newer than any standing,
     * and takes those made later elsewhere. Returns how many were queued.
     */
    suspend fun shareChoices(): Int = locked {
        val config = configuration() ?: return@locked 0
        val queued = reconcileChoicesLocked()
        publishIdle(config)
        queued
    }

    /**
     * Brings this phone's shared choices and the standing ones together
     * (ADR-0074): one made later elsewhere is taken, and one made here later
     * than any standing is queued for the owner's other devices.
     */
    private suspend fun reconcileChoicesLocked(): Int {
        val keeper = choices ?: return 0
        val standing = replica.standingChoices()
        var queued = 0
        for (held in keeper.held()) {
            val newest = standing[held.name]
            val mine = held.changedAt
            when {
                mine != null && (newest == null || mine.isAfter(newest.changedAt)) -> {
                    outbox.enqueue(listOf(SharedChoices.record(held.name, held.value, mine)))
                    queued++
                }
                newest != null && (mine == null || newest.changedAt.isAfter(mine)) -> keeper.adopt(newest)
            }
        }
        return queued
    }

    /**
     * Queues what [episodes] add or revise and, with [read], what Health
     * Connect no longer has or has again (ADR-0072).
     */
    suspend fun enqueue(episodes: List<SleepEpisode>, read: CompleteRead? = null): Int = locked {
        val config = configuration() ?: return@locked 0
        enqueueLocked(config, episodes, read)
    }

    private fun enqueueLocked(config: SyncConfig, episodes: List<SleepEpisode>, read: CompleteRead?): Int {
        val known = replica.knownSources().toMutableMap()
        outbox.knownSources().forEach { (id, revision) -> if (known[id]?.revision?.isAfter(revision.revision) != true) known[id] = revision }
        val own = if (read == null) emptyMap() else outbox.ownSources()
        val mapping = SyncContract.map(episodes, config.homeZone(), known, now(), read, own)
        val before = outbox.pendingCount()
        outbox.enqueue(mapping.records)
        publishIdle(config, mapping.held.size)
        return outbox.pendingCount() - before
    }

    suspend fun synchronize(): Result<Int> = locked {
        val config = configuration()
            ?: return@locked Result.failure(IllegalStateException("Sync is not configured."))
        val result = exchange(config)
        // The router may have given the computer another address.
        val moved = config.serverCertificate?.takeIf { config.serverId.isNotEmpty() && result.exceptionOrNull() is IOException }
            ?.let { search.again(config.serverId, it) }?.takeIf { it != config.baseUrl }
            ?: return@locked result
        val there = config.copy(baseUrl = moved)
        configStore.save(there)
        exchange(there)
    }

    /** Download erasures before uploading; only cache a projection matching the complete local cursor. */
    private suspend fun exchange(config: SyncConfig): Result<Int> {
        val cache = replica
        statusState.value = statusState.value.copy(state = SyncState.SYNCING, lastError = null)
        val result = try { syncResult {
            suspend fun pullUntilCaughtUp() {
                repeat(MAX_PULL_PAGES) {
                    val page = client.pull(config.server(), config.token, cache.cursor()).getOrThrow()
                    try { cache.apply(page, now()) } finally {
                        if (page.records.isNotEmpty()) {
                            val erased = page.records.any { it.kind == "tombstone" }
                            val selected = reviewState.value.selectedId
                            if (erased) reviewState.value = SleepReviewState(error = if (selected != null) "The night you had open was deleted, or others were. Choose one from the list." else null)
                            else if (reviewState.value.context != null && page.records.any { it.recordId == selected || (it.kind == "correction" && it.payload.string("target_observation_id") == selected) }) {
                                reviewState.value = reviewState.value.copy(stale = true)
                            }
                            onRecordsChanged(erased)
                        }
                    }
                    companionState.value = cache.state()
                    if (page.records.size < SYNC_PULL_LIMIT) return
                }
                throw SyncMorePagesException()
            }
            pullUntilCaughtUp()
            retickLocked()
            reconcileChoicesLocked()
            // Validate server generation before replaying locally accepted data.
            val beforeUpload = parseCompanion(client.companion(config.server(), config.token).getOrThrow())
            if (beforeUpload.cursor < cache.cursor()) throw SyncServerResetException()
            if (beforeUpload.cursor > cache.cursor()) throw SyncMorePagesException()
            outbox.reconcileAccepted()
            val local = outbox.queueLocalCorrections(config.homeZone(), replica.knownSources(), now(), 100)
            statusState.value = statusState.value.copy(heldLocalCorrectionCount = local.held)
            val uploaded = pushLocked(config)
            if (outbox.pendingCount() > 0) throw SyncMorePagesException()
            pullUntilCaughtUp()
            val projection = client.companion(config.server(), config.token).getOrThrow()
            val projectionCursor = parseCompanion(projection).cursor
            if (projectionCursor < cache.cursor()) throw SyncServerResetException()
            if (projectionCursor > cache.cursor()) throw SyncMorePagesException()
            cache.cache(projection, now())
            companionState.value = cache.state()
            if (local.hasMore) throw SyncMorePagesException()
            publishIdle(config)
            reviewState.value.selectedId?.let { id -> reviewState.value = reviewState.value.copy(pending = outbox.hasPendingManualCorrection(id)) }
            uploaded
        } } catch (cancelled: CancellationException) {
            publishIdle(config)
            companionState.value = runCatching { cache.state() }.getOrDefault(CompanionState())
            throw cancelled
        }
        if (result.isFailure) {
            val error = result.exceptionOrNull()!!
            val message = if (error is SyncMorePagesException) "There is more to sync. It continues by itself." else safeSyncError(error, config.serverName)
            companionState.value = runCatching { cache.state() }.getOrDefault(CompanionState()).copy(error = message)
            statusState.value = statusState.value.copy(state = if (error is SyncMorePagesException) SyncState.QUEUED else SyncState.ERROR,
                queuedCount = outbox.pendingCount(), lastError = message, unanswered = error is IOException && error !is SSLException)
        }
        return result
    }

    private suspend fun pushLocked(config: SyncConfig): Int {
        var accepted = 0
        repeat(MAX_SYNC_BATCHES) {
            val batch = outbox.prepareBatch(SYNC_BATCH_LIMIT, replica.knownSources())
            if (batch.isEmpty()) {
                if (outbox.pendingCount() == 0) return accepted
            } else {
                val ids = client.push(config.server(), config.token, batch).getOrThrow()
                require(ids.size == batch.size && ids.toSet() == batch.map { it.recordId }.toSet()) {
                    "The server did not acknowledge the complete batch."
                }
                outbox.markSynced(ids, now())
                accepted += ids.size
            }
        }
        return accepted
    }

    /**
     * Queues what a check of Health Connect found (ADR-0054), when it says
     * something the last report did not or the last is six hours old. Returns
     * whether a report was queued.
     */
    suspend fun reportSource(check: SourceCheck): Boolean = locked {
        val config = configuration() ?: return@locked false
        val record = SyncContract.sourceReport(check, statusState.value.heldCount)
        if (!SourceReporting.due(outbox.lastQueued(SourceReporting.KIND), record)) return@locked false
        outbox.enqueue(listOf(record))
        publishIdle(config)
        true
    }

    private fun publishIdle(config: SyncConfig, held: Int = statusState.value.heldCount) {
        val pending = outbox.pendingCount()
        val lastUpload = outbox.lastSyncedAt()
        statusState.value = SyncStatus(
            state = when {
                pending > 0 -> SyncState.QUEUED
                lastUpload != null -> SyncState.SYNCED
                else -> SyncState.READY
            },
            queuedCount = pending,
            heldCount = held,
            heldLocalCorrectionCount = statusState.value.heldLocalCorrectionCount,
            lastSyncedAt = lastUpload,
            serverName = config.serverName,
        )
    }


}

private const val UNREADABLE_ANSWER = "Your computer sent something this phone could not read. Check that both run the same version of ZeitBoard."
private const val NOT_FOUND = "No computer with that code was found on this network. Check that both are on the same network, and that the code is the one shown now."

internal class SyncMorePagesException : Exception("More sync work remains.")
internal class SyncServerResetException : Exception("The server history moved backwards.")

/** Transport/parser exceptions may contain private input; UI messages are deliberately bounded. */
internal fun safeSyncError(error: Throwable, computer: String = ""): String {
    val name = computer.ifBlank { "Your computer" }
    return when (error) {
        is PairingException -> error.message.orEmpty()
        is BackendSyncException -> if (error.status != 200) error.message.orEmpty() else UNREADABLE_ANSWER
        is SyncServerResetException -> "$name was set back to an earlier state. Connect this phone to it again."
        is SSLException -> "Another computer answers where $name did. If ZeitBoard was set up again there, connect this phone to it again."
        is IOException -> "$name did not answer. What you record here is safe, and goes over by itself later."
        else -> "The sync did not finish. What you recorded here is safe. Try again."
    }
}
