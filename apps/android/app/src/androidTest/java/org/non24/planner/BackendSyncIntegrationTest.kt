package org.non24.planner

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.time.Instant
import java.time.ZoneOffset
import java.time.temporal.ChronoUnit
import java.net.HttpURLConnection
import java.net.URL
import java.util.UUID
import javax.net.ssl.HttpsURLConnection
import kotlinx.serialization.json.*
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.non24.planner.data.*
import org.non24.planner.domain.*

/**
 * The phone against a real server, which has to be a throwaway one and never an
 * owner's. It runs only when it is told a code of that server and where it is:
 * `-e zeitboardCode CODE -e zeitboardAddress 10.0.2.2:47115`.
 */
private object ThrowawayServer {
    val client = HttpBackendSyncClient()
    private var first: Pair<SyncServer, String>? = null

    fun assumeGiven() = assumeTrue(InstrumentationRegistry.getArguments().getString("zeitboardCode") != null)

    /** Another device of the same owner, which came first: where it reaches the server, and its token. */
    suspend fun computer(): Pair<SyncServer, String> {
        first?.let { return it }
        val given = InstrumentationRegistry.getArguments()
        val link = at(PairingLink.parse(requireNotNull(given.getString("zeitboardCode"))))
        val found = requireNotNull(NetworkServerSearch().forCode(link)) { "The throwaway server does not answer." }
        val joined = client.join(SyncServer(found.url, found.shown), link.code, "Synthetic computer").getOrThrow()
        return (SyncServer(found.url, found.certificate) to joined.token).also { first = it }
    }

    /** A new code for one more device, made by the first one. */
    suspend fun link(): PairingLink {
        val (server, token) = computer()
        return at(PairingLink.parse(post(server, token, "/v1/pairings", buildJsonObject { put("homeZoneId", "UTC") }).string("link")))
    }

    fun erase(server: SyncServer, token: String, ids: List<String>) {
        post(server, token, "/v1/sync/erase", buildJsonObject {
            put("schema_version", "v1")
            put("record_ids", JsonArray(ids.map(::JsonPrimitive)))
        })
    }

    // An emulator knows the computer it runs on by an address of its own.
    private fun at(link: PairingLink) = link.at(requireNotNull(InstrumentationRegistry.getArguments().getString("zeitboardAddress")))

    private fun post(server: SyncServer, token: String, path: String, body: JsonObject): JsonObject {
        val connection = URL(server.baseUrl + path).openConnection() as HttpURLConnection
        try {
            server.certificate?.let { ServerTrust.apply(connection as HttpsURLConnection, it) }
            connection.requestMethod = "POST"; connection.doOutput = true; connection.instanceFollowRedirects = false
            connection.connectTimeout = 15000; connection.readTimeout = 30000
            connection.setRequestProperty("Authorization", "Bearer $token"); connection.setRequestProperty("Content-Type", "application/json")
            connection.outputStream.use { it.write(body.toString().toByteArray(Charsets.UTF_8)) }
            assertTrue("$path answered ${connection.responseCode}", connection.responseCode in 200..299)
            return Json.parseToJsonElement(connection.inputStream.use { it.readBytes() }.toString(Charsets.UTF_8)).jsonObject
        } finally { connection.disconnect() }
    }
}

@RunWith(AndroidJUnit4::class)
class BackendSyncIntegrationTest {
    /**
     * ADR-0048 through the real Go API: a medication another device (the
     * desktop) uploaded reaches the phone's Doses list, a tap there uploads a
     * dose, and the other device downloads it.
     */
    @Test
    fun aDoseTappedOnThePhoneReachesTheComputer() = runBlocking {
        ThrowawayServer.assumeGiven()
        val context: Context = ApplicationProvider.getApplicationContext()
        val name = "zeitboard-dose-round-trip-test.db"
        val config = SharedPreferencesSyncConfigStore(context, "zeitboard_dose_round_trip_test")
        val client = ThrowawayServer.client
        val (server, computer) = ThrowawayServer.computer()
        val medicationId = "med_round_trip_" + UUID.randomUUID().toString().replace("-", "").take(12)
        val now = Instant.now().truncatedTo(ChronoUnit.SECONDS)
        val definition = buildJsonObject {
            put("medication_id", medicationId); put("label", "Synthetic round-trip tablet"); put("active", true)
            put("created_at", now.toString()); put("revision", 1); put("updated_at", now.toString())
            put("schedule", buildJsonObject {
                put("kind", "fixed_clock"); put("zone_id", "UTC"); put("civil_times", buildJsonArray { add("21:00") }); put("reminder_enabled", false)
            })
        }
        context.deleteDatabase(name); config.clear()
        try {
            client.push(server, computer, listOf(OutboxRecord("${medicationId}_r1", "medication", now, now, definition.toString()))).getOrThrow()
            SQLiteLocalUserDataStore(context, name).use { store ->
                val sync = BackendSyncRepository(
                    SQLiteSyncOutboxStore({ store.readableDatabase }, { store.writableDatabase }), config, client,
                    replica = SQLiteSyncReplicaStore { store.writableDatabase },
                )
                sync.connect(ThrowawayServer.link(), "Synthetic phone").getOrThrow()
                sync.synchronize().getOrThrow()
                val listed = sync.companion.value.medications.single { it.medicationId == medicationId }
                assertEquals(listOf("21:00"), listed.civilTimes)
                assertNull(listed.lastDose)
                sync.logDose(medicationId, "taken").getOrThrow()
                assertEquals(true, sync.companion.value.medications.single { it.medicationId == medicationId }.lastDose?.pending)
                sync.synchronize().getOrThrow()
                val uploaded = sync.companion.value.medications.single { it.medicationId == medicationId }.lastDose
                assertEquals(false, uploaded?.pending)
                // The computer downloads the phone's dose.
                var since = 0L
                val doses = mutableListOf<PulledRecord>()
                while (true) {
                    val page = client.pull(server, computer, since).getOrThrow()
                    doses += page.records.filter { it.kind == "medication_event" && it.payload.string("medication_id") == medicationId }
                    if (page.records.size < SYNC_PULL_LIMIT) break
                    since = page.cursor
                }
                val dose = doses.single()
                assertEquals(uploaded?.eventId, dose.recordId)
                assertEquals("taken", dose.payload.string("status"))
                assertFalse(dose.payload.getValue("scheduled").jsonPrimitive.boolean)
            }
        } finally {
            config.clear(); context.deleteDatabase(name)
        }
    }

    /**
     * ADR-0080 through the real Go API: a night recorded with two taps, and a
     * task ticked off on the phone while the computer renamed it.
     */
    @Test
    fun aTappedNightAndATickedTaskReachTheComputer() = runBlocking {
        ThrowawayServer.assumeGiven()
        val context: Context = ApplicationProvider.getApplicationContext()
        val name = "zeitboard-taps-round-trip-test.db"
        val config = SharedPreferencesSyncConfigStore(context, "zeitboard_taps_round_trip_test")
        val client = ThrowawayServer.client
        val (server, computer) = ThrowawayServer.computer()
        val taskId = "task_round_trip_" + UUID.randomUUID().toString().replace("-", "").take(12)
        var now = Instant.now().truncatedTo(ChronoUnit.SECONDS).minusSeconds(9 * 3600)
        fun revision(number: Int, title: String): OutboxRecord {
            val payload = buildJsonObject {
                put("task_id", taskId); put("revision", number); put("title", title); put("duration_minutes", 30)
                put("status", "open"); put("created_at", now.toString()); put("updated_at", now.toString())
                put("open_hours", buildJsonObject {
                    put("zone_id", "UTC")
                    put("days", buildJsonArray { add(buildJsonObject { put("day", 1); put("start_local", "09:00"); put("end_local", "17:00") }) })
                })
            }
            return OutboxRecord("${taskId}_r$number", "task", now, now, payload.toString())
        }
        context.deleteDatabase(name); config.clear()
        try {
            client.push(server, computer, listOf(revision(1, "Synthetic errand"))).getOrThrow()
            SQLiteLocalUserDataStore(context, name).use { store ->
                val marks = InMemorySleepMarkStore()
                val sync = BackendSyncRepository(
                    SQLiteSyncOutboxStore({ store.readableDatabase }, { store.writableDatabase }), config, client, now = { now },
                    replica = SQLiteSyncReplicaStore { store.writableDatabase }, marks = marks,
                )
                sync.connect(ThrowawayServer.link(), "Synthetic phone").getOrThrow()
                sync.synchronize().getOrThrow()
                sync.markSleep(true).getOrThrow()
                val asleep = now
                now = now.plusSeconds(8 * 3600)
                assertEquals(WakeAnswer.Record(asleep, now), sync.wake().getOrThrow())
                assertEquals(asleep, sync.companion.value.tappedSleeps.single().start)

                sync.setTaskDone(taskId, done = true).getOrThrow()
                assertEquals("done", sync.companion.value.tasks.single { it.id == taskId }.status)
                client.push(server, computer, listOf(revision(2, "Renamed errand"))).getOrThrow()
                sync.synchronize().getOrThrow()
                val ticked = sync.companion.value.tasks.single { it.id == taskId }
                assertEquals(listOf("Renamed errand", "done", 3L), listOf(ticked.title, ticked.status, ticked.revision))
                assertEquals("Mon 09:00 to 17:00", ticked.openHours?.words("UTC") { it })
                assertTrue(sync.companion.value.tappedSleeps.isEmpty())
                assertEquals(0, sync.status.value.queuedCount)

                var since = 0L
                val seen = mutableListOf<PulledRecord>()
                while (true) {
                    val page = client.pull(server, computer, since).getOrThrow()
                    seen += page.records
                    if (page.records.size < SYNC_PULL_LIMIT) break
                    since = page.cursor
                }
                val night = seen.single { it.kind == "observation" && it.payload["start_at"]?.jsonPrimitive?.content == asleep.toString() }
                assertEquals(now.toString(), night.payload.string("end_at"))
                // Only the computer's two revisions and the tick on top of them.
                assertEquals(listOf(1L, 2L, 3L), seen.filter { it.kind == "task" && it.payload.string("task_id") == taskId }.map { it.payload.integer("revision") })
            }
        } finally {
            config.clear(); context.deleteDatabase(name)
        }
    }

    @Test
    fun preEnrollmentCorrectionHandoffPreservesUnseenRemoteChangesForReview() = runBlocking {
        ThrowawayServer.assumeGiven()
        val context: Context = ApplicationProvider.getApplicationContext()
        val name = "zeitboard-pre-enrollment-correction-test.db"
        val config = SharedPreferencesSyncConfigStore(context, "zeitboard_pre_enrollment_test")
        val client = ThrowawayServer.client
        val (server, computer) = ThrowawayServer.computer()
        val source = SleepEpisode("synthetic-local-before-enrollment", "synthetic-handoff-${UUID.randomUUID()}|sleep",
            Instant.parse("2026-08-01T02:00:00.123456789Z"), Instant.parse("2026-08-01T10:00:00.987654321Z"),
            null, ZoneOffset.UTC, ZoneOffset.UTC, Provenance(AcquisitionMethod.HEALTH_CONNECT, EvidenceStatus.IMPORTED, "synthetic-handoff", "sleep", Instant.parse("2026-08-01T11:00:00Z")))
        val edit = SleepCorrection("cor-local-${UUID.randomUUID()}", source.id, source.logicalSourceId, source.start.plusSeconds(60), source.end.plusNanos(1), null, ZoneOffset.UTC, ZoneOffset.UTC,
            source.end.plusSeconds(7200), Provenance(AcquisitionMethod.MANUAL, EvidenceStatus.USER_CORRECTED, "local-user"))
        val id = SyncContract.observationId(source.logicalSourceId)
        context.deleteDatabase(name); config.clear()
        try {
            SQLiteLocalUserDataStore(context, name).use { store ->
                store.replaceHealthConnectSleepSnapshot(listOf(source))
                store.appendSleepCorrection(edit)
                // Aging out of the recent provider snapshot must not strand its saved correction.
                store.replaceHealthConnectSleepSnapshot(emptyList())
                assertEquals(0, SQLiteSyncOutboxStore({ store.readableDatabase }, { store.writableDatabase }).pendingCount())
            }
            val changedSource = source.copy(start = source.start.plusSeconds(120), provenance = source.provenance.copy(sourceUpdatedAt = source.provenance.sourceUpdatedAt!!.plusSeconds(600)))
            client.push(server, computer, SyncContract.map(listOf(changedSource), java.time.ZoneId.of("UTC"), emptyMap(), Instant.now()).records).getOrThrow()
            val remoteReview = parseSleepReview(client.sleepReview(server, computer, id).getOrThrow())
            client.push(server, computer, listOf(manualCorrection(remoteReview, "cor-remote-${UUID.randomUUID()}", Instant.now(), changedSource.start, changedSource.end, "nap", false))).getOrThrow()
            SQLiteLocalUserDataStore(context, name).use { store ->
                val queue = SQLiteSyncOutboxStore({ store.readableDatabase }, { store.writableDatabase })
                val sync = BackendSyncRepository(queue, config, client, replica = SQLiteSyncReplicaStore { store.writableDatabase })
                sync.connect(ThrowawayServer.link(), "Synthetic handoff phone").getOrThrow()
                // No import, permission grant, explicit enqueue or separate upload method is needed.
                sync.synchronize().getOrThrow()
                assertTrue(queue.contains(edit.id))
                sync.loadSleepReview(id).getOrThrow()
                val review = requireNotNull(sync.sleepReview.value.context)
                assertTrue(review.needsReview); assertEquals(2, review.edits.size)
                assertEquals(changedSource.start, review.source.start)
                assertEquals(edit.correctedEnd, review.edits.single { it.id == edit.id }.end)
                sync.saveSleepReview(review, edit.correctedStart, edit.correctedEnd, "principal", false).getOrThrow()
                sync.synchronize().getOrThrow(); sync.loadSleepReview(id).getOrThrow()
                assertFalse(requireNotNull(sync.sleepReview.value.context).needsReview)
                assertEquals(0, sync.synchronize().getOrThrow())
            }
        } finally {
            ThrowawayServer.erase(server, computer, listOf(id))
            config.clear(); context.deleteDatabase(name)
        }
    }

    @Test
    fun manualReviewSurvivesRestartResolvesConcurrentEditsAndClearsOnErasure() = runBlocking {
        ThrowawayServer.assumeGiven()
        val context: Context = ApplicationProvider.getApplicationContext()
        val name = "zeitboard-manual-review-integration-test.db"
        val config = SharedPreferencesSyncConfigStore(context, "zeitboard_manual_review_test")
        val client = ThrowawayServer.client
        val (server) = ThrowawayServer.computer()
        val source = SleepEpisode("synthetic-manual-source", "synthetic-review-${UUID.randomUUID()}|sleep",
            Instant.parse("2026-09-01T02:00:00.123456789Z"), Instant.parse("2026-09-01T10:00:00.987654321Z"),
            null, ZoneOffset.UTC, ZoneOffset.UTC, Provenance(AcquisitionMethod.HEALTH_CONNECT, EvidenceStatus.IMPORTED, "synthetic-review", "sleep", Instant.parse("2026-09-01T11:00:00Z")))
        val id = SyncContract.observationId(source.logicalSourceId)
        context.deleteDatabase(name); config.clear()
        var initial: SleepReview? = null
        try {
            SQLiteLocalUserDataStore(context, name).use { store ->
                val sync = BackendSyncRepository(SQLiteSyncOutboxStore({ store.readableDatabase }, { store.writableDatabase }), config, client, replica = SQLiteSyncReplicaStore { store.writableDatabase })
                sync.connect(ThrowawayServer.link(), "Synthetic review phone").getOrThrow()
                sync.enqueue(listOf(source)); sync.synchronize().getOrThrow()
                assertTrue(sync.companion.value.sleepSources.any { it.id == id })
                sync.loadSleepReview(id).getOrThrow()
                val review = requireNotNull(sync.sleepReview.value.context)
                initial = review
                sync.saveSleepReview(review, source.start, source.end.plusNanos(1), "nap", true).getOrThrow()
                assertTrue(sync.sleepReview.value.pending)
                assertEquals(1, sync.status.value.queuedCount)
            }
            SQLiteLocalUserDataStore(context, name).use { store ->
                val outbox = SQLiteSyncOutboxStore({ store.readableDatabase }, { store.writableDatabase })
                val replica = SQLiteSyncReplicaStore { store.writableDatabase }
                val sync = BackendSyncRepository(outbox, config, client, replica = replica)
                sync.initialise()
                assertEquals(1, sync.status.value.queuedCount)
                assertEquals(source.provenance.sourceUpdatedAt, outbox.knownSources()[id]?.revision)
                sync.synchronize().getOrThrow()
                sync.loadSleepReview(id).getOrThrow()
                var review = requireNotNull(sync.sleepReview.value.context)
                assertFalse(review.needsReview); assertTrue(review.excluded)
                assertEquals("nap", review.classification)
                assertEquals(source.start, review.effective.start)
                assertEquals(source.end.plusNanos(1), review.effective.end)
                val token = requireNotNull(config.load()).token
                val competing = manualCorrection(requireNotNull(initial), "cor-competing-${UUID.randomUUID()}", Instant.now(), source.start.plusSeconds(60), source.end, "principal", false)
                client.push(server, token, listOf(competing)).getOrThrow()
                sync.synchronize().getOrThrow()
                assertTrue(sync.sleepReview.value.stale)
                assertTrue(sync.saveSleepReview(review, source.start, source.end, "principal", false).isFailure)
                sync.loadSleepReview(id).getOrThrow()
                review = requireNotNull(sync.sleepReview.value.context)
                assertTrue(review.needsReview); assertEquals(2, review.edits.size)
                sync.saveSleepReview(review, source.start, source.end, "principal", false).getOrThrow()
                sync.synchronize().getOrThrow()
                assertFalse(sync.sleepReview.value.stale)
                sync.loadSleepReview(id).getOrThrow()
                assertFalse(requireNotNull(sync.sleepReview.value.context).needsReview)
                ThrowawayServer.erase(server, token, listOf(id))
                sync.synchronize().getOrThrow()
                assertNull(sync.sleepReview.value.context); assertNull(replica.cachedReview(id))
                assertFalse(sync.companion.value.sleepSources.any { it.id == id })
            }
        } finally {
            config.load()?.let { ThrowawayServer.erase(server, it.token, listOf(id)) }
            config.clear(); context.deleteDatabase(name)
        }
    }

    @Test
    fun nativePullCachesForecastAndTasksThenAppliesRemoteErasure() = runBlocking {
        ThrowawayServer.assumeGiven()
        val context: Context = ApplicationProvider.getApplicationContext()
        val databaseName = "zeitboard-companion-integration-test.db"
        val config = SharedPreferencesSyncConfigStore(context, "zeitboard_companion_integration_test")
        val runId = UUID.randomUUID().toString()
        val lastStart = Instant.now().truncatedTo(ChronoUnit.DAYS).plusSeconds(3 * 3600)
        val sources = (0..6).map { index ->
            val start = lastStart.minusSeconds((6 - index) * 86400L)
            SleepEpisode("synthetic-$index", "synthetic-companion-$runId|sleep-$index", start, start.plusSeconds(8 * 3600),
                null, ZoneOffset.UTC, ZoneOffset.UTC,
                Provenance(AcquisitionMethod.HEALTH_CONNECT, EvidenceStatus.IMPORTED, "synthetic-companion", "sleep-$index", start.plusSeconds(9 * 3600)))
        }
        val taskId = "task_" + runId.replace("-", "").take(16)
        val client = ThrowawayServer.client
        val (server) = ThrowawayServer.computer()
        context.deleteDatabase(databaseName)
        config.clear()
        try {
            SQLiteLocalUserDataStore(context, databaseName).use { store ->
                val sync = BackendSyncRepository(
                    SQLiteSyncOutboxStore({ store.readableDatabase }, { store.writableDatabase }), config, client,
                    replica = SQLiteSyncReplicaStore { store.writableDatabase },
                )
                sync.connect(ThrowawayServer.link(), "Synthetic companion test").getOrThrow()
                store.replaceHealthConnectSleepSnapshot(sources)
                sync.enqueue(sources)
                val token = requireNotNull(config.load()).token
                fun task(revision: Int) = OutboxRecord("${taskId}_r$revision", "task", lastStart, lastStart, buildJsonObject {
                    put("task_id", taskId); put("revision", revision); put("title", "Synthetic companion task")
                    put("duration_minutes", 30); put("status", if (revision == 1) "open" else "done")
                    put("created_at", lastStart.toString()); put("updated_at", lastStart.plusSeconds(revision.toLong()).toString())
                }.toString())
                client.push(server, token, listOf(task(1))).getOrThrow()
                sync.synchronize().getOrThrow()
                assertEquals("estimated", sync.companion.value.projection?.status)
                assertNotNull(sync.companion.value.projection?.estimate(Instant.now()))
                assertEquals("open", sync.companion.value.tasks.single { it.id == taskId }.status)
                client.push(server, token, listOf(task(2))).getOrThrow()
                sync.synchronize().getOrThrow()
                assertEquals("done", sync.companion.value.tasks.single { it.id == taskId }.status)
                val erasedIds = sources.map { SyncContract.observationId(it.logicalSourceId) } + "${taskId}_r1"
                ThrowawayServer.erase(server, token, erasedIds)
                sync.synchronize().getOrThrow()
                assertTrue(sync.companion.value.tasks.none { it.id == taskId })
                assertTrue(store.loadHealthConnectSleepSnapshot(100).isEmpty())
                assertEquals(0, sync.enqueue(sources))
            }
        } finally {
            config.load()?.let { saved -> ThrowawayServer.erase(server, saved.token, sources.map { SyncContract.observationId(it.logicalSourceId) } + "${taskId}_r1") }
            config.clear(); context.deleteDatabase(databaseName)
        }
    }

    @Test
    fun nativeHttpEnrollmentUploadRevisionAndRestart() = runBlocking {
        ThrowawayServer.assumeGiven()
        val context: Context = ApplicationProvider.getApplicationContext()
        val databaseName = "zeitboard-http-integration-test.db"
        val config = SharedPreferencesSyncConfigStore(context, "zeitboard_http_integration_test")
        val (server) = ThrowawayServer.computer()
        context.deleteDatabase(databaseName)
        config.clear()
        val source = SleepEpisode(
            id = "synthetic-http-revision", logicalSourceId = "synthetic-http-provider-${UUID.randomUUID()}|sleep-1",
            start = Instant.parse("2026-09-02T02:00:00Z"), end = Instant.parse("2026-09-02T10:00:00Z"),
            ianaTimeZoneId = null, startZoneOffset = ZoneOffset.UTC, endZoneOffset = ZoneOffset.UTC,
            provenance = Provenance(AcquisitionMethod.HEALTH_CONNECT, EvidenceStatus.IMPORTED, "synthetic-http-provider", "sleep-1", Instant.parse("2026-09-02T11:00:00.123456789Z")),
        )
        val revised = source.copy(
            start = source.start.plusSeconds(120),
            provenance = source.provenance.copy(sourceUpdatedAt = source.provenance.sourceUpdatedAt!!.plusNanos(1)),
        )
        try {
            SQLiteLocalUserDataStore(context, databaseName).use { store ->
                val sync = BackendSyncRepository(SQLiteSyncOutboxStore({ store.readableDatabase }, { store.writableDatabase }), config, ThrowawayServer.client, replica = SQLiteSyncReplicaStore { store.writableDatabase })
                assertTrue(sync.connect(ThrowawayServer.link(), "Synthetic instrumentation").isSuccess)
                assertEquals(1, sync.run { enqueue(listOf(source)); synchronize() }.getOrNull())
                assertEquals(1, sync.run { enqueue(listOf(revised)); synchronize() }.getOrNull())
                assertEquals(0, sync.status.value.queuedCount)
            }
            SQLiteLocalUserDataStore(context, databaseName).use { store ->
                val sync = BackendSyncRepository(SQLiteSyncOutboxStore({ store.readableDatabase }, { store.writableDatabase }), config, ThrowawayServer.client, replica = SQLiteSyncReplicaStore { store.writableDatabase })
                sync.initialise()
                assertNotNull(sync.status.value.lastSyncedAt)
                assertEquals(0, sync.run { enqueue(listOf(revised)); synchronize() }.getOrNull())
            }
        } finally {
            config.load()?.let { ThrowawayServer.erase(server, it.token, listOf(SyncContract.observationId(source.logicalSourceId))) }
            config.clear()
            context.deleteDatabase(databaseName)
        }
    }
}
