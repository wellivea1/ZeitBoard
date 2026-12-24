package org.non24.planner.data

import java.time.Duration
import java.time.Instant
import java.time.ZoneId
import kotlinx.serialization.json.*
import org.non24.planner.domain.*

const val SYNC_PULL_LIMIT = 100
data class PulledRecord(val seq: Long, val recordId: String, val kind: String, val payload: JsonObject)
data class PullPage(val cursor: Long, val records: List<PulledRecord>)
data class SyncedTask(
    val id: String, val title: String, val durationMinutes: Int, val status: String, val revision: Long,
    val earliestStart: Instant?, val deadline: Instant?, val preferredAfterWakeMinutes: Int?,
    val minimumConfidence: String? = null,
    val openHours: OpenHours? = null,
)
data class SyncedSleep(
    val id: String, val start: Instant, val end: Instant, val zoneId: String, val corrected: Boolean,
    /** Health Connect no longer has it (ADR-0072); it is kept and left out unless the owner corrected it. */
    val removed: Boolean = false,
    val nap: Boolean = false,
)
data class ServerForecast(val sleep: TimeWindow, val waking: TimeWindow, val zoneId: String)
data class CompanionProjection(
    val cursor: Long, val generatedAt: Instant, val validUntil: Instant, val algorithm: String,
    val status: String, val refusal: String?, val freshness: String, val freshnessExplanation: String,
    val confidence: Confidence?, val confidenceReasons: List<String>,
    val forecasts: List<ServerForecast>, val sleep: List<SyncedSleep>,
    val containsSyntheticData: Boolean = false,
    /**
     * Where the waking stretch under way stops being the likely state: the
     * latest time the next sleep is likely to begin. The forecasts hold no
     * window for the hours before the next sleep, so this is what makes the
     * start of that sleep a range rather than a sharp edge.
     */
    val wakingUntil: Instant? = null,
    /** What the owner should know about this forecast, in the server's words, shown as it is. */
    val note: String? = null,
    /** The ZeitBoard on the computer that answered. */
    val computerVersion: String = "",
) {
    fun isCurrentSnapshot(now: Instant): Boolean = now.isBefore(validUntil) && !generatedAt.isAfter(now.plusSeconds(60))
    fun estimate(now: Instant): EstimateSnapshot? {
        val next = forecasts.firstOrNull { it.waking.end.isAfter(now) } ?: return null
        val level = confidence ?: return null
        return EstimateSnapshot(
            label = if (containsSyntheticData) "Server sample forecast" else if (isCurrentSnapshot(now)) "Server forecast" else "Cached server forecast",
            predictedSleepWindow = next.sleep, predictedWakingWindow = next.waking,
            confidence = level, confidenceReasons = confidenceReasons,
            createdAt = generatedAt, algorithmVersion = algorithm,
            provenance = Provenance(AcquisitionMethod.SERVER, if (containsSyntheticData) EvidenceStatus.SYNTHETIC else EvidenceStatus.ESTIMATED, "self-hosted-server"),
        )
    }
}
/** An accepted time for a task, as the desktop sent it (ADR-0047). */
data class SyncedPlacement(val placementId: String, val taskId: String, val start: Instant, val end: Instant)

/** A plan the dial draws: an accepted time and its task's title. */
data class SyncedPlan(val title: String, val start: Instant, val end: Instant, val taskId: String = "")

data class CompanionState(
    val projection: CompanionProjection? = null,
    val tasks: List<SyncedTask> = emptyList(),
    val plans: List<SyncedPlan> = emptyList(),
    val downloadedAt: Instant? = null,
    val error: String? = null,
    val totalTaskCount: Int = tasks.size,
    val sleepSources: List<SyncedSleep> = emptyList(),
    val totalSleepSourceCount: Int = sleepSources.size,
    /** Active medications from the owner's computer, for dose logging (ADR-0048). */
    val medications: List<CompanionMedication> = emptyList(),
    /** The newest status the owner reported, on any device (ADR-0070). The screen reads it against the clock. */
    val reportedStatus: CompanionStatus? = null,
    /** Sleeps recorded by taps on this phone that the server has not given back yet, newest first (ADR-0080). */
    val tappedSleeps: List<TappedSleep> = emptyList(),
)

internal fun parsePayload(text: String): JsonObject = Json.parseToJsonElement(text).jsonObject

/** The tasks with this phone's own [ticks] over them, so a tap shows at once. */
internal fun List<SyncedTask>.withTicks(ticks: List<SyncedTask>): List<SyncedTask> {
    val newest = ticks.groupBy { it.id }.mapValues { (_, revisions) -> revisions.maxBy { it.revision } }
    return map { task -> newest[task.id]?.takeIf { it.revision > task.revision } ?: task }
}

internal fun JsonObject.integer(key: String): Long =
    (get(key) as? JsonPrimitive)?.takeUnless { it.isString }?.longOrNull ?: error("Invalid integer field.")
internal fun JsonObject.instant(key: String): Instant = Instant.parse(string(key))
internal fun JsonObject.optionalInstant(key: String): Instant? = if (containsKey(key)) instant(key) else null
internal fun validSyncId(id: String): Boolean = Regex("^[a-z][a-z0-9_-]{2,63}$").matches(id)
internal fun JsonObject.exactKeys(required: Set<String>, optional: Set<String> = emptySet()) {
    require(keys.containsAll(required) && (keys - required - optional).isEmpty())
}
internal fun JsonObject.boundedString(key: String, max: Int, min: Int = 1): String =
    string(key).also { require(it.length in min..max) }

internal fun parsePullPage(json: JsonObject, since: Long): PullPage {
    json.exactKeys(setOf("schema_version", "cursor", "records"))
    require(json.string("schema_version") == SyncContract.SCHEMA_VERSION)
    val rows = json.getValue("records").jsonArray
    require(rows.size <= SYNC_PULL_LIMIT)
    var previous = since
    val seen = HashSet<String>()
    val records = rows.map { element ->
        val row = element.jsonObject
        row.exactKeys(setOf("seq", "recordId", "kind", "deviceId", "createdAt", "payload"))
        val seq = row.integer("seq")
        val id = row.string("recordId")
        require(seq > previous && validSyncId(id) && seen.add(id))
        previous = seq
        row.instant("createdAt")
        require(validSyncId(row.string("deviceId")))
        val kind = row.string("kind")
        val payload = row.getValue("payload").jsonObject
        validatePulledPayload(id, kind, payload)
        PulledRecord(seq, id, kind, payload)
    }
    require(json.integer("cursor") == previous)
    return PullPage(previous, records)
}

internal fun validatePulledPayload(id: String, kind: String, payload: JsonObject) {
    when (kind) {
        "observation" -> {
            require(payload.string("observation_id") == id)
            require(payload.instant("end_at").isAfter(payload.instant("start_at")))
            ZoneId.of(payload.string("zone_id"))
            payload.getValue("provenance").jsonObject.instant("recorded_at")
        }
        "correction" -> {
            require(payload.string("correction_id") == id && validSyncId(payload.string("target_observation_id")))
            payload.instant("created_at")
            val changes = payload.getValue("changes").jsonObject
            require(changes.isNotEmpty())
            changes["start_at"]?.let { Instant.parse(it.jsonPrimitive.content) }
            changes["end_at"]?.let { Instant.parse(it.jsonPrimitive.content) }
        }
        "task" -> parseSyncedTask(id, payload)
        "placement" -> parseSyncedPlacement(id, payload)
        "medication" -> parseSyncedMedication(id, payload)
        "medication_event" -> parseSyncedDose(id, payload)
        "medication_correction" -> validateSyncedDoseCorrection(id, payload)
        "context_marker" -> validateSyncedMarker(id, payload)
        SourceReporting.KIND -> validateSyncedSourceReport(id, payload)
        StatusReporting.KIND -> validateSyncedStatus(id, payload)
        "event" -> validateSyncedEvent(id, payload)
        SharedChoices.KIND -> parseSharedChoice(id, payload)
        "tombstone" -> {
            payload.exactKeys(setOf("record_id"), setOf("record_kind"))
            require(payload.string("record_id") == id)
            if (payload.containsKey("record_kind")) require(payload.string("record_kind") in SYNC_RECORD_KINDS)
        }
        else -> error("Unsupported sync record kind.")
    }
}

/** Every kind a pulled tombstone may name (ADR-0017, ADR-0047, ADR-0048, ADR-0054). */
internal val SYNC_RECORD_KINDS = setOf(
    "observation", "correction", "task", "placement",
    "medication", "medication_event", "medication_correction", "context_marker", SourceReporting.KIND,
    StatusReporting.KIND, "event", SharedChoices.KIND,
)

/** A source report a phone sent (ADR-0054): a read states its window and held count, nothing else does. */
internal fun validateSyncedSourceReport(recordId: String, payload: JsonObject) {
    val outcome = payload.string("outcome")
    val read = outcome == SourceOutcome.READ.wire
    val required = setOf("report_id", "source", "outcome", "reported_at", "background_reads")
    payload.exactKeys(if (read) required + setOf("covered", "held") else required)
    require(validSyncId(recordId) && payload.string("report_id") == recordId)
    require(payload.string("source") == "health_connect")
    require(SourceOutcome.entries.any { it.wire == outcome })
    val reportedAt = payload.instant("reported_at")
    payload.getValue("background_reads").jsonPrimitive.boolean
    if (read) {
        val covered = payload.getValue("covered").jsonObject
        covered.exactKeys(setOf("start_at", "end_at"))
        val window = ReadWindow(covered.instant("start_at"), covered.instant("end_at"))
        require(!window.end.isAfter(reportedAt))
        require(payload.getValue("held").jsonPrimitive.int in 0..10_000)
    }
}

internal fun parseSyncedPlacement(recordId: String, payload: JsonObject): SyncedPlacement {
    payload.exactKeys(setOf("placement_id", "task_id", "start_at", "end_at", "zone_id", "created_at"))
    require(validSyncId(recordId) && payload.string("placement_id") == recordId)
    val taskId = payload.string("task_id")
    require(validSyncId(taskId))
    val start = payload.instant("start_at")
    val end = payload.instant("end_at")
    require(end.isAfter(start) && !end.isAfter(start.plus(Duration.ofHours(24))))
    ZoneId.of(payload.string("zone_id"))
    payload.instant("created_at")
    return SyncedPlacement(recordId, taskId, start, end)
}

/** Accepted times of tasks still open, each titled from its task's latest revision, earliest first. */
internal fun plansFrom(placements: List<SyncedPlacement>, tasks: List<SyncedTask>): List<SyncedPlan> {
    val open = tasks.filter { it.status == "open" }.associateBy { it.id }
    return placements.mapNotNull { placement -> open[placement.taskId]?.let { SyncedPlan(it.title, placement.start, placement.end, it.id) } }
        .sortedBy { it.start }
}

internal fun parseSyncedTask(recordId: String, payload: JsonObject): SyncedTask {
    payload.exactKeys(setOf("task_id", "revision", "title", "duration_minutes", "status", "created_at", "updated_at"),
        setOf("earliest_start_at", "latest_finish_at", "preferred_after_wake_minutes", "minimum_confidence", "open_hours"))
    val id = payload.string("task_id")
    val revision = payload.integer("revision")
    require(validSyncId(id) && revision >= 1 && recordId == "${id}_r$revision")
    val title = payload.string("title")
    val duration = payload.integer("duration_minutes")
    val status = payload.string("status")
    require(title.isNotBlank() && title.length <= 120 && duration in 5..720 && status in setOf("open", "done"))
    payload.instant("created_at")
    payload.instant("updated_at")
    val earliest = payload.optionalInstant("earliest_start_at")
    val deadline = payload.optionalInstant("latest_finish_at")
    require(earliest == null || deadline == null || deadline.isAfter(earliest))
    val minimumConfidence = if (payload.containsKey("minimum_confidence")) payload.string("minimum_confidence").also {
        require(it in setOf("low", "medium", "high"))
    } else null
    val afterWake = if (payload.containsKey("preferred_after_wake_minutes")) payload.integer("preferred_after_wake_minutes").also { require(it in 0..1440) }.toInt() else null
    val openHours = payload["open_hours"]?.let { parseOpenHours(it.jsonObject) }
    return SyncedTask(id, title, duration.toInt(), status, revision, earliest, deadline, afterWake, minimumConfidence, openHours)
}

internal fun parseCompanion(json: JsonObject): CompanionProjection {
    json.exactKeys(setOf("schema_version", "source_cursor", "generated_at", "valid_until", "algorithm_version", "server_version", "provenance",
        "status", "freshness", "forecasts", "sleep", "contains_synthetic_data"), setOf("refusal", "confidence", "waking_until", "note"))
    require(json.string("schema_version") == "v2" && json.string("provenance") == "self_hosted_synced_sleep")
    val generated = json.instant("generated_at")
    val expires = json.instant("valid_until")
    require(expires.isAfter(generated) && !expires.isAfter(generated.plusSeconds(15 * 60)))
    val status = json.string("status")
    require(status in setOf("estimated", "refused"))
    val fresh = json.getValue("freshness").jsonObject
    fresh.exactKeys(setOf("state", "reason", "explanation"))
    fresh.boundedString("reason", 64, 0)
    val freshness = fresh.string("state")
    require(freshness in setOf("current", "stale", "withheld"))
    fun window(value: JsonElement): Pair<TimeWindow, String> {
        val obj = value.jsonObject
        obj.exactKeys(setOf("start_at", "end_at", "zone_id"))
        val zone = ZoneId.of(obj.string("zone_id")).id
        return TimeWindow(obj.instant("start_at"), obj.instant("end_at")) to zone
    }
    val forecastRows = json.getValue("forecasts").jsonArray
    val sleepRows = json.getValue("sleep").jsonArray
    require(forecastRows.size <= 14 && sleepRows.size <= 256)
    val forecasts = forecastRows.map {
        val obj = it.jsonObject
        obj.exactKeys(setOf("predicted_sleep_window", "predicted_waking_window"))
        val (sleep, zone) = window(obj.getValue("predicted_sleep_window"))
        val (wake, wakeZone) = window(obj.getValue("predicted_waking_window"))
        require(zone == wakeZone)
        ServerForecast(sleep, wake, zone)
    }
    val confidence = json["confidence"]?.jsonObject
    confidence?.exactKeys(setOf("level", "reasons"))
    val reasons = confidence?.getValue("reasons")?.jsonArray?.also { require(it.size <= 32) }?.map {
        val value = it.jsonPrimitive
        require(value.isString && value.content.length in 1..240)
        value.content
    }.orEmpty()
    val refusal = json["refusal"]?.jsonObject?.let {
        it.exactKeys(setOf("code", "message"))
        require(it.string("code") in setOf("insufficient_data", "ambiguous_cycle_index", "unsettled_rhythm", "conflicting_observations", "unsupported_input",
            "correction_review_required", "history_limit"))
        it.boundedString("message", 240)
    }
    val level = confidence?.string("level")?.let {
        when (it) { "low" -> Confidence.LOW; "medium" -> Confidence.MODERATE; "high" -> Confidence.HIGH; else -> error("Unsupported confidence.") }
    }
    require(if (status == "estimated") level != null && forecasts.isNotEmpty() && !json.containsKey("refusal")
        else level == null && forecasts.isEmpty() && json.containsKey("refusal") && !json.containsKey("waking_until") && !json.containsKey("note"))
    val note = if (json.containsKey("note")) json.boundedString("note", 240) else null
    val wakingUntil = if (json.containsKey("waking_until")) json.instant("waking_until").also { require(it.isAfter(generated)) } else null
    return CompanionProjection(
        json.integer("source_cursor").also { require(it >= 0) }, generated, expires, json.boundedString("algorithm_version", 64),
        status, refusal, freshness, fresh.boundedString("explanation", 400),
        level, reasons, forecasts,
        sleepRows.map {
            val obj = it.jsonObject
            obj.exactKeys(setOf("row_id", "start_at", "end_at", "zone_id", "classification", "corrected"))
            require(obj.string("classification") in setOf("principal", "nap", "unknown"))
            val start = obj.instant("start_at"); val end = obj.instant("end_at")
            require(end.isAfter(start))
            SyncedSleep(obj.boundedString("row_id", 240), start, end, ZoneId.of(obj.string("zone_id")).id,
                obj.getValue("corrected").jsonPrimitive.boolean, nap = obj.string("classification") == "nap")
        },
        json.getValue("contains_synthetic_data").jsonPrimitive.boolean,
        wakingUntil,
        note,
        json.boundedString("server_version", 32).also { require(versionParts(it) != null) },
    )
}

private fun versionParts(version: String): List<Int>? =
    version.split('.').map { it.toIntOrNull() ?: return null }.takeIf { it.size == 3 && it.all { part -> part >= 0 } }

/** Whether one version of ZeitBoard comes after another. What is no version comes after none. */
internal fun newerVersion(one: String, other: String): Boolean {
    val first = versionParts(one) ?: return false
    val second = versionParts(other) ?: return false
    return first.zip(second).firstOrNull { (a, b) -> a != b }?.let { (a, b) -> a > b } ?: false
}
