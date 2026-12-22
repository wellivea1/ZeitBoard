package org.non24.planner.data

import java.time.Instant
import java.time.temporal.ChronoUnit
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

/**
 * Ticking a task off on the phone (ADR-0080). A task travels as whole revisions
 * (ADR-0020), so a tick is the newest revision with its status changed and
 * everything else as it was, including what this phone does not show.
 */
internal fun tickedTask(current: JsonObject, done: Boolean, now: Instant): OutboxRecord {
    val id = current.string("task_id")
    val revision = current.integer("revision") + 1
    // A phone whose clock is behind must not date a change before the last one.
    val updated = maxOf(now, current.instant("updated_at")).truncatedTo(ChronoUnit.MILLIS)
    val payload = JsonObject(
        current + mapOf(
            "revision" to JsonPrimitive(revision),
            "status" to JsonPrimitive(if (done) "done" else "open"),
            "updated_at" to JsonPrimitive(updated.toString()),
        ),
    )
    val recordId = "${id}_r$revision"
    parseSyncedTask(recordId, payload)
    return OutboxRecord(recordId = recordId, kind = "task", createdAt = updated, sourceRevision = updated, payload = payload.toString())
}

/** What to do with the ticks waiting for one task once a newer revision has arrived from elsewhere. */
internal data class Reticked(val withdraw: List<String>, val again: OutboxRecord?)

/**
 * The ticks [waiting] for a task when [downloaded] is its newest revision on
 * the server. If the task changed elsewhere meanwhile, the waiting revisions
 * would clash with that change; only the status was this phone's to set, so it
 * is set again on the newer task. Null when nothing has to change.
 */
internal fun reticked(waiting: List<OutboxRecord>, downloaded: JsonObject?, now: Instant): Reticked? {
    if (downloaded == null || waiting.isEmpty()) return null
    val ticks = waiting.map { it to parseSyncedTask(it.recordId, parsePayload(it.payload)) }
    if (ticks.minOf { it.second.revision } > downloaded.integer("revision")) return null
    val wanted = ticks.maxBy { it.second.revision }.second.status
    return Reticked(
        withdraw = ticks.map { it.first.recordId },
        again = if (downloaded.string("status") == wanted) null else tickedTask(downloaded, wanted == "done", now),
    )
}
