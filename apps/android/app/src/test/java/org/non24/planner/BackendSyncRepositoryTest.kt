package org.non24.planner

import java.time.Instant
import java.time.ZoneId
import java.time.ZoneOffset
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.non24.planner.data.BackendSyncClient
import org.non24.planner.data.BackendSyncRepository
import org.non24.planner.data.CompanionStatus
import org.non24.planner.data.FoundServer
import org.non24.planner.data.JoinedServer
import org.non24.planner.data.MAX_SYNC_BATCHES
import org.non24.planner.data.OutboxRecord
import org.non24.planner.data.PairingCode
import org.non24.planner.data.PairingException
import org.non24.planner.data.PairingLink
import org.non24.planner.data.SYNC_BATCH_LIMIT
import org.non24.planner.data.ServerPlace
import org.non24.planner.data.ServerSearch
import org.non24.planner.data.SourceSyncRevision
import org.non24.planner.data.StatusReporting
import org.non24.planner.data.SyncConfig
import org.non24.planner.data.SyncConfigStore
import org.non24.planner.data.SyncContract
import org.non24.planner.data.SyncOutboxStore
import org.non24.planner.data.SyncServer
import org.non24.planner.data.SyncState
import org.non24.planner.data.parseSyncedStatus
import org.non24.planner.data.sourceRevisionFromPayload
import org.non24.planner.domain.AcquisitionMethod
import org.non24.planner.domain.EvidenceStatus
import org.non24.planner.domain.Provenance
import org.non24.planner.domain.SleepEpisode

/** An in-memory outbox with the same ordering and idempotency contract. */
internal class FakeOutbox : SyncOutboxStore {
    override fun queueLocalCorrections(homeZone: ZoneId, knownSources: Map<String, SourceSyncRevision>, now: Instant, limit: Int) = org.non24.planner.data.LocalCorrectionQueueResult(false, 0)
    private val rows = LinkedHashMap<String, Pair<OutboxRecord, Instant?>>()
    private var scope = "synthetic-scope"
    override fun activateScope(scope: String) {
        if (scope != this.scope) rows.clear()
        this.scope = scope
    }

    override fun pending(limit: Int): List<OutboxRecord> =
        rows.values.filter { it.second == null }.map { it.first }
            .take(limit)

    override fun enqueue(records: List<OutboxRecord>) {
        for (record in records) {
            if (!rows.containsKey(record.recordId)) {
                rows[record.recordId] = record to null
            }
        }
    }

    override fun waiting(kind: String) = pending(Int.MAX_VALUE).filter { it.kind == kind }
    override fun withdraw(recordIds: List<String>) = recordIds.forEach { id -> if (rows[id]?.second == null) rows.remove(id) }
    override fun contains(recordId: String) = rows.containsKey(recordId)
    override fun lastQueued(kind: String): OutboxRecord? =
        rows.values.map { it.first }.filter { it.kind == kind }.maxByOrNull { it.createdAt }
    override fun hasPendingManualCorrection(observationId: String) = rows.values.any { (record, accepted) ->
        val payload = Json.parseToJsonElement(record.payload).jsonObject
        accepted == null && record.kind == "correction" && payload["acquisition_method"]?.jsonPrimitive?.content != "health_connect" &&
            payload["target_observation_id"]?.jsonPrimitive?.content == observationId
    }

    override fun markSynced(recordIds: List<String>, at: Instant) {
        for (id in recordIds) {
            rows[id]?.let { rows[id] = it.first to at }
        }
    }

    override fun knownSources(): Map<String, SourceSyncRevision> = buildMap {
        rows.values.forEach { (record, _) ->
            if (record.kind != "observation" && record.kind != "correction") return@forEach
            val payload = Json.parseToJsonElement(record.payload).jsonObject
            val isCorrection = record.kind == "correction"
            if (isCorrection && payload["acquisition_method"]?.jsonPrimitive?.content != "health_connect") return@forEach
            val key = payload.getValue(if (isCorrection) "target_observation_id" else "observation_id").jsonPrimitive.content
            val revision = SourceSyncRevision(sourceRevisionFromPayload(record.kind, record.payload), if (isCorrection) record.recordId else null)
            if (get(key)?.revision?.isAfter(revision.revision) != true) put(key, revision)
        }
    }

    override fun pendingCount(): Int = rows.values.count { it.second == null }

    override fun lastSyncedAt(): Instant? = rows.values.mapNotNull { it.second }.maxOrNull()

    override fun clear() = rows.clear()

    fun total(): Int = rows.size
}

internal class FakeConfigStore(private var config: SyncConfig? = null) : SyncConfigStore {
    override fun load(): SyncConfig? = config

    override fun save(config: SyncConfig) {
        this.config = config
    }

    override fun clear() {
        config = null
    }
}

internal class FakeClient(
    var failPush: Exception? = null,
    var failJoin: Exception? = null,
    var homeZone: String? = null,
    var acknowledgedIds: List<String>? = null,
) : BackendSyncClient {
    val pushedBatches = mutableListOf<List<OutboxRecord>>()
    var reviewResponse: Result<kotlinx.serialization.json.JsonObject> = Result.failure(IllegalStateException("No review configured"))
    override suspend fun sleepReview(server: SyncServer, token: String, observationId: String) = reviewResponse
    override suspend fun pull(server: SyncServer, token: String, since: Long) = Result.success(org.non24.planner.data.PullPage(since, emptyList()))
    override suspend fun companion(server: SyncServer, token: String) = Result.success(emptyServerProjection())

    val servers = mutableListOf<SyncServer>()
    val left = mutableListOf<String>()

    /** A server that calls itself after its address, so that a test can tell two apart. */
    override suspend fun join(server: SyncServer, code: PairingCode, label: String): Result<JoinedServer> {
        servers += server
        return failJoin?.let { Result.failure(it) }
            ?: Result.success(JoinedServer("device_phone", "device-token", server.baseUrl.substringAfter("://"), "SHELF", homeZone))
    }

    override suspend fun leave(server: SyncServer, token: String, deviceId: String): Result<Unit> {
        left += deviceId
        return Result.success(Unit)
    }

    override suspend fun push(
        server: SyncServer,
        token: String,
        records: List<OutboxRecord>,
    ): Result<List<String>> {
        failPush?.let { return Result.failure(it) }
        pushedBatches += records
        return Result.success(acknowledgedIds ?: records.map { it.recordId })
    }
}

/** Finds a server wherever a code says one is, and nothing for a code alone. */
internal class FakeSearch(var movedTo: String? = null) : ServerSearch {
    var looked = 0

    override suspend fun forCode(link: PairingLink): FoundServer? =
        link.hosts.firstOrNull()?.let { FoundServer(ServerPlace(it, link.port), certificate = "kept certificate", shown = "kept certificate") }

    override suspend fun again(serverId: String, certificate: String): String? {
        looked++
        return movedTo
    }
}

/** A made-up code for a server at a made-up address. */
internal fun codeAt(host: String) = PairingLink.parse("ZEITBOARD:1/000G40R49SRMEEWC/47115/$host")

class BackendSyncRepositoryTest {

    @Test
    fun `a code that does not work leaves the earlier computer and its queue`() = runTest {
        val config = FakeConfigStore(SyncConfig("https://first.test", "old-token", zone, "synthetic-scope"))
        val client = FakeClient(failJoin = PairingException("That code no longer works."))
        val (repository, outbox, _) = repository(config = config, client = client)
        repository.enqueue(listOf(episode(0)))
        assertEquals("That code no longer works.", repository.connect(codeAt("second.test"), "phone").exceptionOrNull()?.message)
        // A typed code finds nothing here, because nothing answers.
        assertTrue(repository.connect(PairingLink.parse("000G 40R4 9SRM EEWC"), "phone").exceptionOrNull() is PairingException)
        assertEquals("https://first.test", config.load()?.baseUrl)
        assertEquals(1, outbox.pendingCount())
        assertEquals(1, repository.synchronize().getOrNull())
    }

    @Test
    fun `joining keeps what the computer is known by, and its home zone`() = runTest {
        val config = FakeConfigStore()
        val client = FakeClient(homeZone = "Europe/Berlin")
        val (repository, _, _) = repository(config = config, client = client)
        assertTrue(repository.connect(codeAt("192.168.1.24"), " Pixel 10 ").isSuccess)
        val kept = requireNotNull(config.load())
        assertEquals(SyncServer("https://192.168.1.24:47115", "kept certificate"), client.servers.single())
        assertEquals(SyncServer("https://192.168.1.24:47115", "kept certificate"), kept.server())
        assertEquals("Europe/Berlin", kept.homeZoneId)
        assertEquals("SHELF", kept.serverName)
        assertEquals("device_phone", kept.deviceId)
        assertEquals("SHELF", repository.status.value.serverName)
        // Without one, and with one this phone does not know, it uses its own.
        for (unsaid in listOf(null, "Invalid/Zone")) {
            client.homeZone = unsaid
            assertTrue(repository.connect(codeAt("192.168.1.24"), "phone").isSuccess)
            assertEquals(java.time.ZoneId.systemDefault().id, config.load()?.homeZoneId)
        }
    }

    @Test
    fun `joining the same computer again keeps what waits to be sent`() = runTest {
        val (repository, outbox, _) = repository(config = FakeConfigStore(
            SyncConfig("https://192.168.1.7:47115", "token", zone, "synthetic-scope", serverId = "192.168.1.24:47115"),
        ))
        repository.enqueue(listOf(episode(0)))
        assertTrue(repository.connect(codeAt("192.168.1.24"), "phone").isSuccess)
        assertEquals(1, outbox.pendingCount())
    }

    @Test
    fun `a computer with a new address is looked for once and followed`() = runTest {
        val config = FakeConfigStore(SyncConfig("https://192.168.1.7:47115", "token", zone, "synthetic-scope", "kept certificate", "0011223344556677", "SHELF"))
        val client = FakeClient(failPush = java.net.ConnectException("synthetic"))
        val search = FakeSearch(movedTo = "https://192.168.1.24:47115")
        val outbox = FakeOutbox()
        val repository = BackendSyncRepository(outbox, config, client, replica = FakeReplica(), search = search)
        repository.enqueue(listOf(episode(0)))
        assertTrue(repository.synchronize().isFailure)
        assertEquals("https://192.168.1.24:47115", config.load()?.baseUrl)
        assertEquals(1, search.looked)
        assertTrue(repository.status.value.unanswered)
        assertEquals("SHELF did not answer. What you record here is safe, and goes over by itself later.", repository.status.value.lastError)
        // Found where it already was, it is not asked twice in one go.
        client.failPush = null
        assertEquals(1, repository.synchronize().getOrNull())
        assertEquals(1, search.looked)
        assertFalse(repository.status.value.unanswered)
    }

    @Test
    fun `source revisions queued offline form one stable correction chain`() = runTest {
        val (repository, outbox, client) = repository()
        val original = episode(0)
        val firstRevision = original.provenance.sourceUpdatedAt!!.plusNanos(1)
        val revised = original.copy(
            start = original.start.plusSeconds(60),
            provenance = original.provenance.copy(sourceUpdatedAt = firstRevision),
        )
        assertEquals(1, repository.enqueue(listOf(original)))
        assertEquals(1, repository.enqueue(listOf(revised)))
        assertEquals(0, repository.enqueue(listOf(revised)))
        assertEquals(2, repository.synchronize().getOrNull())
        val firstCorrection = client.pushedBatches.flatten().single { it.kind == "correction" }
        assertFalse(firstCorrection.payload.contains("supersedes_correction_id"))

        val next = revised.copy(provenance = revised.provenance.copy(sourceUpdatedAt = firstRevision.plusNanos(1)))
        assertEquals(1, repository.enqueue(listOf(next)))
        val secondCorrection = outbox.pending(10).single()
        assertFalse(secondCorrection.payload.contains("supersedes_correction_id"))
        repository.synchronize()
        repeat(3) { assertEquals(0, repository.enqueue(listOf(next))) }
        assertEquals(3, outbox.total())
        assertEquals(firstRevision.plusNanos(1), outbox.knownSources()[SyncContract.observationId(original.logicalSourceId)]?.revision)
    }

    @Test
    fun `missing acknowledgment cannot loop or discard queued records`() = runTest {
        val (repository, outbox, client) = repository(client = FakeClient(acknowledgedIds = emptyList()))
        repository.enqueue(listOf(episode(0)))
        assertTrue(repository.synchronize().isFailure)
        assertEquals(1, client.pushedBatches.size)
        assertEquals(1, outbox.pendingCount())
        assertEquals(SyncState.ERROR, repository.status.value.state)
    }

    @Test
    fun `each upload invocation has a finite request budget`() = runTest {
        val (repository, outbox, client) = repository()
        repository.enqueue(List(MAX_SYNC_BATCHES * SYNC_BATCH_LIMIT + 3) { episode(it) })
        assertTrue(repository.synchronize().isFailure)
        assertEquals(MAX_SYNC_BATCHES, client.pushedBatches.size)
        assertEquals(3, outbox.pendingCount())
        assertEquals(SyncState.QUEUED, repository.status.value.state)
    }

    @Test
    fun `cancellation leaves work queued and propagates to the scheduler`() = runTest {
        val (repository, outbox, _) = repository(client = FakeClient(failPush = CancellationException("stopped")))
        repository.enqueue(listOf(episode(0)))
        try {
            repository.synchronize()
            throw AssertionError("Expected cancellation")
        } catch (_: CancellationException) {
            assertEquals(1, outbox.pendingCount())
            assertEquals(SyncState.QUEUED, repository.status.value.state)
        }
    }

    @Test
    fun `empty uploads do not manufacture a successful upload time`() = runTest {
        val (repository, _, client) = repository()
        repository.initialise()
        assertEquals(SyncState.READY, repository.status.value.state)
        assertEquals(0, repository.synchronize().getOrNull())
        assertNull(repository.status.value.lastSyncedAt)
        assertFalse(repository.status.value.hasUploadedKnownRecords)
        assertTrue(client.pushedBatches.isEmpty())
    }

    private val zone = "America/New_York"

    // Offsets are derived from the zone rather than pinned, because a long run
    // of episodes crosses a daylight-saving boundary and a fixed offset would
    // be held back — correctly, but for a reason the test is not about.
    private fun episode(index: Int): SleepEpisode {
        val start = Instant.parse("2026-08-04T04:00:00Z").plusSeconds(index * 90_000L)
        val end = Instant.parse("2026-08-04T12:00:00Z").plusSeconds(index * 90_000L)
        val zoneRules = ZoneId.of(zone).rules
        return episodeAt(index, start, end, zoneRules.getOffset(start), zoneRules.getOffset(end))
    }

    private fun episodeAt(
        index: Int,
        start: Instant,
        end: Instant,
        startOffset: ZoneOffset,
        endOffset: ZoneOffset,
    ) = SleepEpisode(
        id = "rev-$index",
        logicalSourceId = "com.fitbit|episode-$index",
        start = start,
        end = end,
        ianaTimeZoneId = null,
        startZoneOffset = startOffset,
        endZoneOffset = endOffset,
        provenance = Provenance(
            acquisitionMethod = AcquisitionMethod.HEALTH_CONNECT,
            evidenceStatus = EvidenceStatus.IMPORTED,
            sourceId = "com.fitbit",
            sourceRecordId = "episode-$index",
            sourceUpdatedAt = end.plusSeconds(300),
        ),
    )

    private fun repository(
        outbox: FakeOutbox = FakeOutbox(),
        config: SyncConfigStore = FakeConfigStore(SyncConfig("https://host.test", "token", zone, "synthetic-scope")),
        client: FakeClient = FakeClient(),
    ) = Triple(BackendSyncRepository(outbox, config, client, replica = FakeReplica(), search = FakeSearch()), outbox, client)

    /** The switch changed only the next status, and links went on showing the one that stood. */
    @Test
    fun `sharing switched off reaches the status that stands, which keeps its end`() = runTest {
        val now = Instant.parse("2026-11-14T12:00:00Z")
        val standing = CompanionStatus("status-standing", StatusReporting.DO_NOT_DISTURB, now.minusSeconds(2220), now.plusSeconds(4980), shared = true, pending = false)
        val outbox = FakeOutbox()
        val replica = FakeReplica().apply { reportedStatus = standing }
        val config = FakeConfigStore(SyncConfig("https://host.test", "token", zone, "synthetic-scope"))
        val repository = BackendSyncRepository(outbox, config, FakeClient(), now = { now }, replica = replica)

        assertEquals(true, repository.shareStatus(false).getOrThrow())
        val record = outbox.pending(10).single()
        val sent = parseSyncedStatus(record.recordId, Json.parseToJsonElement(record.payload).jsonObject, pending = true)
        assertEquals(StatusReporting.DO_NOT_DISTURB, sent.status)
        assertEquals(false, sent.shared)
        assertEquals(standing.expiresAt, sent.expiresAt)
        assertTrue(sent.reportedAt.isAfter(standing.reportedAt))

        // Nothing is said when it is so already, or when nothing stands.
        assertEquals(false, repository.shareStatus(true).getOrThrow())
        replica.reportedStatus = standing.copy(expiresAt = now)
        assertEquals(false, repository.shareStatus(false).getOrThrow())
        assertEquals(1, outbox.pendingCount())
    }

    @Test
    fun `local only mode is a supported state, not an error`() = runTest {
        val (repository, _, _) = repository(config = FakeConfigStore(null))
        repository.initialise()
        assertEquals(SyncState.OFF, repository.status.value.state)

        // Enqueuing without configuration is a no-op rather than a crash.
        assertEquals(0, repository.enqueue(listOf(episode(0))))
    }

    @Test
    fun `records reach the server and are marked once accepted`() = runTest {
        val (repository, outbox, client) = repository()
        repository.enqueue(List(3) { episode(it) })
        assertEquals(3, outbox.pendingCount())

        val pushed = repository.synchronize()
        assertEquals(3, pushed.getOrNull())
        assertEquals(0, outbox.pendingCount())
        assertEquals(SyncState.SYNCED, repository.status.value.state)
        assertNotNull(repository.status.value.lastSyncedAt)
        assertEquals(1, client.pushedBatches.size)
    }

    /**
     * The failure that actually happens on a phone: the network drops. The
     * queue must survive intact, and the user must be told without losing the
     * last successful time.
     */
    @Test
    fun `a failed push keeps the queue and reports it`() = runTest {
        val outbox = FakeOutbox()
        val client = FakeClient()
        val repository = BackendSyncRepository(outbox, FakeConfigStore(SyncConfig("https://host.test", "t", zone, "synthetic-scope")), client, replica = FakeReplica())

        repository.enqueue(List(2) { episode(it) })
        repository.synchronize()
        val successAt = repository.status.value.lastSyncedAt
        assertNotNull(successAt)

        repository.enqueue(listOf(episode(5)))
        client.failPush = IllegalStateException("network unreachable")
        val result = repository.synchronize()

        assertTrue(result.isFailure)
        assertEquals(SyncState.ERROR, repository.status.value.state)
        assertEquals(1, outbox.pendingCount())
        assertEquals(successAt, repository.status.value.lastSyncedAt)
        assertNotNull(repository.status.value.lastError)

        // Recovery needs no resubmission by the user.
        client.failPush = null
        assertEquals(1, repository.synchronize().getOrNull())
        assertEquals(SyncState.SYNCED, repository.status.value.state)
    }

    @Test
    fun `repeated enqueues of unchanged episodes add nothing`() = runTest {
        val (repository, outbox, _) = repository()
        val episodes = List(4) { episode(it) }

        repository.enqueue(episodes)
        repository.synchronize()
        val afterFirst = outbox.total()

        repeat(3) { repository.enqueue(episodes) }
        assertEquals(afterFirst, outbox.total())
        assertEquals(0, outbox.pendingCount())
    }

    @Test
    fun `pushes are batched within the wire limit`() = runTest {
        val (repository, _, client) = repository()
        repository.enqueue(List(SYNC_BATCH_LIMIT + 25) { episode(it) })

        assertEquals(SYNC_BATCH_LIMIT + 25, repository.synchronize().getOrNull())
        assertTrue(client.pushedBatches.size >= 2)
        assertTrue(client.pushedBatches.all { it.size <= SYNC_BATCH_LIMIT })
    }

    /**
     * Re-enrolling against a different instance must not deliver records
     * captured for the previous one.
     */
    @Test
    fun `changing server clears the queue`() = runTest {
        val outbox = FakeOutbox()
        val config = FakeConfigStore(SyncConfig("https://first.test", "token", zone, "synthetic-scope", serverId = "first.test"))
        val repository = BackendSyncRepository(outbox, config, FakeClient(), replica = FakeReplica(), search = FakeSearch())

        repository.enqueue(List(2) { episode(it) })
        assertEquals(2, outbox.pendingCount())

        repository.connect(codeAt("second.test"), "phone").getOrThrow()
        assertEquals(0, outbox.pendingCount())
        assertEquals(0, outbox.total())
    }

    @Test
    fun `disabling sync forgets the queue and the token`() = runTest {
        val outbox = FakeOutbox()
        val config = FakeConfigStore(SyncConfig("https://host.test", "token", zone, "synthetic-scope"))
        val repository = BackendSyncRepository(outbox, config, FakeClient(), replica = FakeReplica())

        repository.enqueue(List(2) { episode(it) })
        repository.disable()

        assertEquals(SyncState.OFF, repository.status.value.state)
        assertEquals(0, outbox.total())
        assertFalse(config.load() != null)
    }

    // ADR-0073: a night away uploads with its own clock; only a night with no
    // clock recorded stays on the phone.
    @Test
    fun `travelling episodes upload and only an episode with no clock is held`() = runTest {
        val (repository, outbox, _) = repository()
        val travelling = episode(0).copy(
            startZoneOffset = ZoneOffset.ofHours(9),
            endZoneOffset = ZoneOffset.ofHours(9),
        )
        val unclocked = episode(2).copy(startZoneOffset = null, endZoneOffset = null)
        repository.enqueue(listOf(travelling, episode(1), unclocked))

        assertEquals(2, outbox.pendingCount())
        assertEquals(1, repository.status.value.heldCount)
    }

    @Test
    fun `status reports queued work after a restart`() = runTest {
        val outbox = FakeOutbox()
        val repository = BackendSyncRepository(
            outbox,
            FakeConfigStore(SyncConfig("https://host.test", "token", zone, "synthetic-scope")),
            FakeClient(), replica = FakeReplica())
        repository.enqueue(List(2) { episode(it) })

        // A fresh repository over the same durable outbox, as after a process
        // death.
        val restarted = BackendSyncRepository(
            outbox,
            FakeConfigStore(SyncConfig("https://host.test", "token", zone, "synthetic-scope")),
            FakeClient(), replica = FakeReplica())
        restarted.initialise()
        assertEquals(SyncState.QUEUED, restarted.status.value.state)
        assertEquals(2, restarted.status.value.queuedCount)
    }
}
