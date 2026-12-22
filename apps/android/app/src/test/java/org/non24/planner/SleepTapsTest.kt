package org.non24.planner

import java.io.File
import java.time.Duration
import java.time.Instant
import java.time.ZoneId
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.put
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import org.non24.planner.data.BackendSyncRepository
import org.non24.planner.data.InMemorySleepMarkStore
import org.non24.planner.data.SleepTaps
import org.non24.planner.data.SyncConfig
import org.non24.planner.data.WakeAnswer
import org.non24.planner.data.lengthWords
import org.non24.planner.data.parsePayload
import org.non24.planner.data.reticked
import org.non24.planner.data.SyncedTask
import org.non24.planner.data.tappedSleep
import org.non24.planner.data.tappedSleepRecord
import org.non24.planner.data.tickedTask
import org.non24.planner.data.validatePulledPayload
import org.non24.planner.ui.inOrder
import org.non24.planner.ui.listedTasks
import org.non24.planner.ui.sleepTimesProblem

class SleepTapsTest {
    private val waking = Instant.parse("2026-12-22T14:05:00Z")
    private fun ago(hours: Long, minutes: Long = 0) = waking.minus(Duration.ofHours(hours)).minus(Duration.ofMinutes(minutes))

    /** The limits are the computer's (core/quicklog): 3 and 14 hours, and 20 before a mark is forgotten. */
    @Test
    fun twoTapsRecordALikelyNightAndAskAboutAnyOther() {
        assertEquals(WakeAnswer.Record(ago(7, 45), waking), SleepTaps.wake(ago(7, 45), waking, null))
        assertEquals(WakeAnswer.Record(ago(3), waking), SleepTaps.wake(ago(3), waking, null))
        assertEquals(WakeAnswer.Record(ago(14), waking), SleepTaps.wake(ago(14), waking, null))

        val short = SleepTaps.wake(ago(0, 40), waking, null) as WakeAnswer.Ask
        assertTrue(short.maybeNap)
        assertEquals("That was 40 minutes, short for a night. Was it a nap?", short.why)
        assertEquals(ago(0, 40) to waking, short.start to short.end)

        val long = SleepTaps.wake(ago(15), waking, null) as WakeAnswer.Ask
        assertEquals("That would be 15 hours of sleep. Check both times first.", long.why)

        // Forgotten, now is no evidence of when they woke, so it is not offered.
        val forgotten = SleepTaps.wake(ago(26), waking, null) as WakeAnswer.Ask
        assertEquals("You marked going to sleep 26 hours ago. When did you wake?", forgotten.why)
        assertEquals(ago(18), forgotten.end)
    }

    @Test
    fun wakingWithoutAMarkAsksAndSaysWhatAForecastIs() {
        val plain = SleepTaps.wake(null, waking, null) as WakeAnswer.Ask
        assertEquals("You did not mark going to sleep. When did you fall asleep?", plain.why)
        assertEquals(ago(8) to waking, plain.start to plain.end)

        val forecast = SleepTaps.wake(null, waking, ago(7)) as WakeAnswer.Ask
        assertTrue(forecast.why.contains("when the forecast expected it"))
        assertEquals(ago(7), forecast.start)

        // A forecast still ahead, or from another day, is no help.
        listOf(waking.plusSeconds(3600), ago(30)).forEach { assertEquals(plain, SleepTaps.wake(null, waking, it)) }
    }

    @Test
    fun lengthsReadAsAPersonSaysThem() {
        assertEquals(
            listOf("1 minute", "an hour", "1 hour 5 minutes", "2 hours", "7 hours 45 minutes"),
            listOf(1L, 60, 65, 120, 465).map { lengthWords(Duration.ofMinutes(it)) },
        )
    }

    /** The same bytes are validated by the server in android_contract_test.go. */
    @Test
    fun aTappedSleepIsTheRecordTheServerTakes() {
        val file = generateSequence(File(requireNotNull(System.getProperty("user.dir"))).absoluteFile) { it.parentFile }
            .map { File(it, "testdata/v1/sync-android-tapped-sleep.json") }.first { it.isFile }
        val (night, nap) = Json.parseToJsonElement(file.readText()).jsonObject.getValue("records").jsonArray.map { it.jsonObject }
        val home = ZoneId.of("America/New_York")
        val recorded = tappedSleepRecord("sleep-0a1b2c3d4e5f60718293a4b5", Instant.parse("2026-12-22T06:20:00.900Z"), waking, false, home, home, Instant.parse("2026-12-22T14:05:00.250999Z"))
        assertEquals(night.getValue("payload"), parsePayload(recorded.payload))
        // Away from home, the clock it was slept on goes with it (ADR-0073).
        val away = Instant.parse("2026-12-23T14:10:00Z")
        val napped = tappedSleepRecord("sleep-1b2c3d4e5f60718293a4b5c6", away.minusSeconds(70 * 60), away, true, home, ZoneId.of("Europe/Paris"), away)
        assertEquals(nap.getValue("payload"), parsePayload(napped.payload))
        validatePulledPayload(recorded.recordId, "observation", parsePayload(recorded.payload))
        assertEquals(true, tappedSleep(napped.recordId, parsePayload(napped.payload))?.nap)

        val fromHealthConnect = JsonObject(parsePayload(napped.payload) + ("provenance" to buildJsonObject { put("acquisition_method", "health_connect") }))
        assertNull(tappedSleep("hc-1", fromHealthConnect))
        assertThrows(Exception::class.java) { tappedSleepRecord("sleep-abc", waking, waking, false, home, home, waking) }
        assertThrows(Exception::class.java) { tappedSleepRecord("sleep-abc", ago(8), waking.plusSeconds(3600), false, home, home, waking) }
    }

    @Test
    fun timesThatCannotBeASleepSayWhy() {
        assertNull(sleepTimesProblem(ago(8), waking, waking))
        assertEquals("Waking has to come after falling asleep.", sleepTimesProblem(waking, waking, waking))
        assertEquals("Waking cannot be later than now.", sleepTimesProblem(ago(8), waking.plusSeconds(600), waking))
        assertEquals("That is more than a day. Check both times.", sleepTimesProblem(ago(30), waking, waking))
        assertEquals("Choose both times.", sleepTimesProblem(null, waking, waking))
    }

    /** The mark outlives the app, and goes only once the night is safe. */
    @Test
    fun aNightIsQueuedAndItsMarkCleared() = runBlocking {
        var now = ago(8)
        val outbox = FakeOutbox()
        val marks = InMemorySleepMarkStore()
        val config = SyncConfig("https://server.example", "token", "America/New_York", "synthetic-scope")
        fun repository() = BackendSyncRepository(outbox, FakeConfigStore(config), FakeClient(), now = { now }, replica = FakeReplica(), marks = marks)
        val first = repository()
        first.markSleep(true).getOrThrow()
        assertEquals(ago(8), first.sleepMark.value)

        // Restarted overnight.
        now = waking
        val second = repository()
        assertEquals(ago(8), second.sleepMark.value)
        assertEquals(WakeAnswer.Record(ago(8), waking), second.wake().getOrThrow())
        assertNull(second.sleepMark.value)
        val night = outbox.waiting("observation").single()
        assertEquals(ago(8), tappedSleep(night.recordId, parsePayload(night.payload))?.start)

        // A tap that has to ask records nothing until it is answered.
        assertTrue(second.wake().getOrThrow() is WakeAnswer.Ask)
        assertEquals(1, outbox.waiting("observation").size)
        second.recordSleep(ago(2), ago(1), nap = true).getOrThrow()
        assertEquals(2, outbox.waiting("observation").size)
    }

    @Test
    fun nothingIsMarkedOnAPhoneWithNowhereToSendIt() = runBlocking {
        val repository = BackendSyncRepository(FakeOutbox(), FakeConfigStore(), FakeClient(), replica = FakeReplica())
        assertTrue(repository.markSleep(true).isFailure)
        assertTrue(repository.wake().isFailure)
        assertNull(repository.sleepMark.value)
    }

    private fun task(revision: Int, status: String = "open", title: String = "Synthetic errand") = buildJsonObject {
        put("task_id", "task_errand"); put("revision", revision); put("title", title); put("duration_minutes", 30)
        put("status", status); put("created_at", "2026-12-20T09:00:00Z"); put("updated_at", "2026-12-21T09:00:00Z")
        put("minimum_confidence", "medium"); put("preferred_after_wake_minutes", 60)
    }

    /** A tick made here stays put, so the next task does not slide under the finger. */
    @Test
    fun aTickedTaskKeepsItsPlaceUntilTheScreenIsLeft() {
        fun synced(id: String, status: String = "open", deadline: String? = null) = SyncedTask(
            id, revision = 1, title = id, durationMinutes = 30, status = status, deadline = deadline?.let(Instant::parse),
            earliestStart = null, preferredAfterWakeMinutes = null,
        )
        val tasks = listOf(synced("newest"), synced("oldest"), synced("due", deadline = "2026-12-24T17:00:00Z"), synced("planned"), synced("done", "done"))
        val order = inOrder(tasks, mapOf("planned" to waking)).map { it.id }
        assertEquals(listOf("planned", "due", "newest", "oldest", "done"), order)

        val places = order.withIndex().associate { (place, id) -> id to place }
        // The server sends a ticked task back first, as the one changed last.
        val after = listOf(synced("due", "done")) + tasks.filter { it.id != "due" } + synced("added")
        val (open, done) = listedTasks(after, listOf("due"), places)
        assertEquals(listOf("added", "planned", "due", "newest", "oldest"), open.map { it.id })
        assertEquals(listOf("done"), done.map { it.id })
    }

    @Test
    fun tickingATaskChangesItsStatusAndNothingElse() {
        val ticked = tickedTask(task(3), done = true, waking)
        assertEquals("task_errand_r4", ticked.recordId)
        val payload = parsePayload(ticked.payload)
        val changed = setOf("revision", "status", "updated_at")
        assertEquals(JsonObject(task(3) - changed), JsonObject(payload - changed))
        assertEquals(JsonPrimitive("done"), payload["status"])
        // A clock that runs behind does not date the change before the last one.
        val behind = tickedTask(task(3), done = true, Instant.parse("2026-12-01T00:00:00Z"))
        assertEquals(JsonPrimitive("2026-12-21T09:00:00Z"), parsePayload(behind.payload)["updated_at"])
    }

    @Test
    fun aTickIsPutOnTopOfAChangeMadeElsewhere() {
        val waiting = listOf(tickedTask(task(1), done = true, waking))
        // Nothing newer arrived, so the tick goes as it is.
        assertNull(reticked(waiting, task(1), waking))
        assertNull(reticked(waiting, null, waking))

        // Renamed on the computer meanwhile: the new name stays, ticked.
        val again = requireNotNull(reticked(waiting, task(2, title = "Renamed errand"), waking))
        assertEquals(listOf("task_errand_r2"), again.withdraw)
        val payload = parsePayload(requireNotNull(again.again).payload)
        assertEquals("task_errand_r3", requireNotNull(again.again).recordId)
        assertEquals(JsonPrimitive("Renamed errand"), payload["title"])
        assertEquals(JsonPrimitive("done"), payload["status"])

        // Already done there: there is nothing left to say.
        val done = requireNotNull(reticked(waiting, task(2, status = "done"), waking))
        assertNull(done.again)
        assertFalse(done.withdraw.isEmpty())
    }
}
