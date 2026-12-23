package org.non24.planner.data

import android.content.ContentValues
import android.database.sqlite.SQLiteDatabase
import java.time.Instant
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

interface SyncReplicaStore {
    fun activateScope(scope: String)
    fun cursor(): Long
    fun apply(page: PullPage, receivedAt: Instant)
    fun cache(projection: JsonObject, receivedAt: Instant)
    fun state(): CompanionState
    fun knownSources(): Map<String, SourceSyncRevision>

    /** The choice that stands for each name that travels between devices, downloaded or this phone's own (ADR-0074). */
    fun standingChoices(): Map<String, SharedChoice> = emptyMap()
    /** A task's newest revision as its record, with this phone's own waiting ticks or, for [downloaded], without. */
    fun task(taskId: String, downloaded: Boolean = false): JsonObject? = null
    fun cachedReview(observationId: String): SleepReview?
    fun cacheReview(review: JsonObject)
    fun clear()
}

/** Raw downloaded records, erasure metadata, cursor and projection share one SQLite transaction boundary. */
class SQLiteSyncReplicaStore(private val database: () -> SQLiteDatabase) : SyncReplicaStore {
    private var scope: String? = null

    override fun activateScope(scope: String) {
        val db = database()
        if (this.scope != scope) {
            if (meta("scope") != scope) {
                transaction {
                    clearRows(db)
                    putMeta("scope", scope)
                }
            }
            this.scope = scope
        }
        compactIfNeeded()
    }

    override fun cursor(): Long = meta("cursor")?.toLong() ?: 0L

    override fun apply(page: PullPage, receivedAt: Instant) {
        require(page.records.size <= SYNC_PULL_LIMIT)
        val db = database()
        transaction {
            var previous = cursor()
            val ids = HashSet<String>()
            page.records.forEach { record ->
                require(record.seq > previous && ids.add(record.recordId))
                validatePulledPayload(record.recordId, record.kind, record.payload)
                previous = record.seq
            }
            require(previous == page.cursor)
            // Tombstones win within a page, even if an older version precedes them.
            page.records.filter { it.kind == "tombstone" }.forEach(::erase)
            page.records.filter { it.kind != "tombstone" }.forEach { record ->
                val target = when (record.kind) {
                    "correction" -> record.payload.string("target_observation_id")
                    "task", "placement" -> record.payload.string("task_id")
                    // A medication's revisions and doses share its id as target,
                    // so erasing the medication finds them; a dose correction
                    // targets its dose.
                    "medication", "medication_event" -> record.payload.string("medication_id")
                    "medication_correction" -> record.payload.string("target_event_id")
                    // An event's revisions share its id, so erasing one finds them all.
                    "event" -> record.payload.string("event_id")
                    else -> record.recordId
                }
                val erased = exists("sync_erased_records", "record_id", record.recordId) ||
                    (record.kind in CORRECTION_KINDS && exists("sync_erased_records", "record_id", target)) ||
                    (record.kind in setOf("task", "placement") && exists("sync_erased_tasks", "task_id", target)) ||
                    exists("erased_health_sources", "observation_id", target)
                if (erased) return@forEach
                val existing = db.rawQuery("SELECT payload FROM sync_replica WHERE record_id = ?", arrayOf(record.recordId)).use {
                    if (it.moveToFirst()) Json.parseToJsonElement(it.getString(0)) else null
                }
                require(existing == null || existing == record.payload) { "A downloaded immutable record changed." }
                if (existing == null) db.insertOrThrow("sync_replica", null, ContentValues().apply {
                    put("record_id", record.recordId); put("kind", record.kind); put("target_id", target)
                    put("observation_kind", if (record.kind == "observation") record.payload.string("kind") else "")
                    put("task_status", if (record.kind == "task") record.payload.string("status") else "")
                    put("revision", if (record.kind in REVISED_KINDS) record.payload.integer("revision") else 0L)
                    put("seq", record.seq); put("payload", record.payload.toString())
                })
            }
            if (page.records.isNotEmpty()) db.delete("sync_replica_meta", "key IN ('projection', 'projection_received_at') OR key LIKE 'review:%'", null)
            putMeta("cursor", page.cursor.toString())
            putMeta("downloaded_at", receivedAt.toString())
        }
        compactIfNeeded()
    }

    override fun cache(projection: JsonObject, receivedAt: Instant) {
        val parsed = parseCompanion(projection)
        transaction {
            require(parsed.cursor == cursor()) { "The server projection does not match downloaded records." }
            putMeta("projection", projection.toString())
            putMeta("projection_received_at", receivedAt.toString())
        }
    }

    override fun state(): CompanionState {
        val totalSleepSources = database().rawQuery("SELECT COUNT(*) FROM sync_replica WHERE observation_kind = 'sleep_episode'", null).use { it.moveToFirst(); it.getInt(0) }
        // A night the owner has corrected says so in the list. A provider's own
        // revision of its record is not the owner's correction, and is left out.
        val corrected = database().rawQuery("SELECT target_id, payload FROM sync_replica WHERE kind = 'correction'", null).use { rows ->
            buildSet {
                while (rows.moveToNext()) {
                    val payload = Json.parseToJsonElement(rows.getString(1)).jsonObject
                    if (payload["acquisition_method"]?.toString() != "\"health_connect\"") add(rows.getString(0))
                }
            }
        }
        // The provider's last word, including one this phone has not uploaded yet.
        val removed = providerWords(database()).filterValues { it }.keys
        val sources = database().rawQuery("SELECT record_id, payload FROM sync_replica WHERE observation_kind = 'sleep_episode' ORDER BY seq DESC LIMIT 500", null).use { rows ->
            buildList {
                while (rows.moveToNext()) {
                    val payload = Json.parseToJsonElement(rows.getString(1)).jsonObject
                    val id = rows.getString(0)
                    add(SyncedSleep(id, payload.instant("start_at"), payload.instant("end_at"), payload.string("zone_id"), id in corrected, id in removed,
                        nap = payload["sleep"]?.jsonObject?.get("classification")?.jsonPrimitive?.contentOrNull == "nap"))
                }
            }
        }
        val tasks = database().rawQuery(
            """SELECT r.record_id, r.payload FROM sync_replica r WHERE r.kind = 'task'
                AND NOT EXISTS (SELECT 1 FROM sync_replica newer WHERE newer.kind = 'task'
                    AND newer.target_id = r.target_id AND newer.revision > r.revision)
                ORDER BY CASE r.task_status WHEN 'open' THEN 0 ELSE 1 END, r.seq DESC LIMIT 500""", null,
        ).use { cursor -> buildList { while (cursor.moveToNext()) add(parseSyncedTask(cursor.getString(0), parsePayload(cursor.getString(1)))) } }
            .withTicks(queued("task").map { (id, payload) -> parseSyncedTask(id, payload) })
        val placements = database().rawQuery("SELECT record_id, payload FROM sync_replica WHERE kind = 'placement' ORDER BY seq DESC LIMIT 500", null).use { rows ->
            buildList { while (rows.moveToNext()) add(parseSyncedPlacement(rows.getString(0), Json.parseToJsonElement(rows.getString(1)).jsonObject)) }
        }
        return CompanionState(
            projection = meta("projection")?.let { parseCompanion(Json.parseToJsonElement(it).jsonObject) },
            tasks = tasks,
            plans = plansFrom(placements, tasks),
            downloadedAt = meta("downloaded_at")?.let(Instant::parse),
            totalTaskCount = database().rawQuery("SELECT COUNT(DISTINCT target_id) FROM sync_replica WHERE kind = 'task'", null).use { it.moveToFirst(); it.getInt(0) },
            sleepSources = sources, totalSleepSourceCount = totalSleepSources,
            medications = medications(),
            reportedStatus = reportedStatus(),
            tappedSleeps = queued("observation").mapNotNull { (id, payload) -> tappedSleep(id, payload) }.sortedByDescending { it.start },
        )
    }

    /** What this phone has sent or is waiting to send of [kind], and the server has not given back yet. */
    private fun queued(kind: String): List<Pair<String, JsonObject>> = database().rawQuery(
        "SELECT record_id, payload FROM sync_outbox o WHERE kind = ? AND NOT EXISTS (SELECT 1 FROM sync_replica r WHERE r.record_id = o.record_id)",
        arrayOf(kind),
    ).use { rows -> buildList { while (rows.moveToNext()) add(rows.getString(0) to parsePayload(rows.getString(1))) } }

    override fun task(taskId: String, downloaded: Boolean): JsonObject? {
        val known = database().rawQuery("SELECT payload FROM sync_replica WHERE kind = 'task' AND target_id = ?", arrayOf(taskId))
            .use { rows -> buildList { while (rows.moveToNext()) add(parsePayload(rows.getString(0))) } }
        val waiting = if (downloaded) emptyList() else queued("task").map { it.second }.filter { it.string("task_id") == taskId }
        return (known + waiting).maxByOrNull { it.integer("revision") }
    }

    /**
     * The current revision of each active medication, with its latest dose:
     * downloaded doses after their corrections, and the phone's own taps,
     * pending until they have uploaded.
     */
    private fun medications(): List<CompanionMedication> {
        val db = database()
        fun rows(query: String): List<Pair<String, JsonObject>> = db.rawQuery(query, null).use { cursor ->
            buildList { while (cursor.moveToNext()) add(cursor.getString(0) to Json.parseToJsonElement(cursor.getString(1)).jsonObject) }
        }
        val current = rows("""SELECT r.record_id, r.payload FROM sync_replica r WHERE r.kind = 'medication'
            AND NOT EXISTS (SELECT 1 FROM sync_replica newer WHERE newer.kind = 'medication'
                AND newer.target_id = r.target_id AND newer.revision > r.revision)
            ORDER BY r.seq LIMIT 64""").map { (id, payload) -> parseSyncedMedication(id, payload) }.filter { it.active }
        if (current.isEmpty()) return emptyList()
        val corrections = rows("SELECT target_id, payload FROM sync_replica WHERE kind = 'medication_correction'")
            .groupBy({ it.first }, { it.second })
        val downloadedRows = rows("SELECT record_id, payload FROM sync_replica WHERE kind = 'medication_event' ORDER BY seq DESC LIMIT 500")
        // Every downloaded dose, whether or not a correction has since excluded
        // it. Taken after the exclusions, the list let a dose excluded on the
        // computer come back from the phone's own copy of the tap.
        val downloadedIds = downloadedRows.map { it.first }.toSet()
        val downloaded = downloadedRows
            .mapNotNull { (id, payload) -> effectiveDose(parseSyncedDose(id, payload), corrections[id].orEmpty()) }
            .map { CompanionDose(it.eventId, it.status, it.doseAt, it.zoneId, pending = false) to it.medicationId }
        val tapped = db.rawQuery("SELECT record_id, payload, synced_at IS NULL FROM sync_outbox WHERE kind = 'medication_event'", null).use { cursor ->
            buildList {
                while (cursor.moveToNext()) {
                    if (cursor.getString(0) in downloadedIds) continue
                    val dose = parseSyncedDose(cursor.getString(0), Json.parseToJsonElement(cursor.getString(1)).jsonObject)
                    add(CompanionDose(dose.eventId, dose.status, dose.doseAt, dose.zoneId, pending = cursor.getInt(2) == 1) to dose.medicationId)
                }
            }
        }
        val latest = (downloaded + tapped).groupBy({ it.second }, { it.first }).mapValues { (_, doses) -> doses.maxBy { it.doseAt } }
        return current.map {
            CompanionMedication(it.medicationId, it.label, it.scheduleKind, it.civilTimes, it.scheduleZoneId, latest[it.medicationId])
        }
    }

    /**
     * The newest status the owner reported: the ones downloaded, and the ones
     * said on this phone that are still waiting to upload.
     */
    private fun reportedStatus(): CompanionStatus? {
        val db = database()
        val downloaded = db.rawQuery("SELECT record_id, payload FROM sync_replica WHERE kind = 'status'", null).use { cursor ->
            buildList {
                while (cursor.moveToNext()) add(parseSyncedStatus(cursor.getString(0), Json.parseToJsonElement(cursor.getString(1)).jsonObject, pending = false))
            }
        }
        val downloadedIds = downloaded.map { it.statusId }.toSet()
        val queued = db.rawQuery("SELECT record_id, payload, synced_at IS NULL FROM sync_outbox WHERE kind = 'status'", null).use { cursor ->
            buildList {
                while (cursor.moveToNext()) {
                    if (cursor.getString(0) in downloadedIds) continue
                    add(parseSyncedStatus(cursor.getString(0), Json.parseToJsonElement(cursor.getString(1)).jsonObject, pending = cursor.getInt(2) == 1))
                }
            }
        }
        return newestStatus(downloaded + queued)
    }

    override fun standingChoices(): Map<String, SharedChoice> = standingChoices(database())

    override fun cachedReview(observationId: String): SleepReview? = meta("review:$observationId")?.let { parseSleepReview(Json.parseToJsonElement(it).jsonObject) }

    override fun cacheReview(review: JsonObject) {
        val parsed = parseSleepReview(review)
        transaction {
            require(parsed.cursor == cursor() && exists("sync_replica", "record_id", parsed.observationId))
            putMeta("review:${parsed.observationId}", review.toString())
        }
    }

    override fun knownSources(): Map<String, SourceSyncRevision> = buildMap {
        database().rawQuery("SELECT record_id, kind, payload FROM sync_replica WHERE kind IN ('observation', 'correction') ORDER BY seq", null).use { cursor ->
            while (cursor.moveToNext()) {
                val id = cursor.getString(0); val kind = cursor.getString(1)
                val payload = Json.parseToJsonElement(cursor.getString(2)).jsonObject
                val target = outboxObservationId(kind, cursor.getString(2))
                if (!Regex("^hc-[a-f0-9]{24}$").matches(target)) continue
                if (kind == "correction" && payload["acquisition_method"]?.toString() != "\"health_connect\"") continue
                if (kind == "correction" && payload.string("reason") != "source_conflict") continue
                val candidate = SourceSyncRevision(sourceRevisionFromPayload(kind, cursor.getString(2)), if (kind == "correction") id else null)
                if (get(target)?.revision?.isAfter(candidate.revision) != true) put(target, candidate)
            }
        }
    }

    override fun clear() {
        if (meta("scope") != null) transaction { clearRows(database()) }
        scope = null
        compactIfNeeded()
    }

    private fun clearRows(db: SQLiteDatabase) {
        db.delete("sync_replica", null, null)
        db.delete("sync_erased_records", null, null)
        db.delete("sync_erased_tasks", null, null)
        db.delete("sync_replica_meta", null, null)
        // Health Connect suppression survives disconnect so deleted evidence is not re-imported.
        putMeta("compact_pending", "1")
    }

    private fun erase(record: PulledRecord) {
        val db = database()
        val id = record.recordId
        val erasedKind = if (record.payload.containsKey("record_kind")) record.payload.string("record_kind") else
            db.rawQuery("SELECT kind FROM sync_replica WHERE record_id = ?", arrayOf(id)).use {
                if (it.moveToFirst()) it.getString(0) else null
            }
        db.insertWithOnConflict("sync_erased_records", null, ContentValues().apply { put("record_id", id) }, SQLiteDatabase.CONFLICT_IGNORE)
        val revisionOf = if (erasedKind in REVISED_KINDS) Regex("^(.+)_r[1-9][0-9]*$").matchEntire(id)?.groupValues?.get(1) else null
        if (erasedKind == "task" && revisionOf != null) {
            db.insertWithOnConflict("sync_erased_tasks", null, ContentValues().apply { put("task_id", revisionOf) }, SQLiteDatabase.CONFLICT_IGNORE)
            db.delete("sync_replica", "kind IN ('task', 'placement') AND target_id = ?", arrayOf(revisionOf))
            db.delete("sync_outbox", "kind = 'task' AND observation_id = ?", arrayOf(revisionOf))
        }
        if (erasedKind == "event" && revisionOf != null) {
            // Any erased revision means the event was deleted (ADR-0068).
            db.delete("sync_replica", "kind = 'event' AND target_id = ?", arrayOf(revisionOf))
        }
        if (erasedKind == "medication" && revisionOf != null) {
            // Any erased revision means the medication was deleted, with every
            // dose and dose correction of it (ADR-0048), including a dose
            // tapped on this phone that has not uploaded yet.
            db.delete("sync_outbox", "kind = 'medication_event' AND observation_id = ?", arrayOf(revisionOf))
            db.delete("sync_replica", "kind = 'medication_correction' AND target_id IN " +
                "(SELECT record_id FROM sync_replica WHERE kind = 'medication_event' AND target_id = ?)", arrayOf(revisionOf))
            db.delete("sync_replica", "kind IN ('medication', 'medication_event') AND target_id = ?", arrayOf(revisionOf))
        }
        db.delete("sync_replica", "record_id = ? OR (kind IN ('correction', 'medication_correction') AND target_id = ?)", arrayOf(id, id))
        db.delete("sync_outbox", "record_id = ? OR observation_id = ?", arrayOf(id, id))
        db.delete("sleep_corrections", "id = ?", arrayOf(id))
        if ((erasedKind == null || erasedKind == "observation") && Regex("^hc-[a-f0-9]{24}$").matches(id)) {
            db.insertWithOnConflict("erased_health_sources", null, ContentValues().apply { put("observation_id", id) }, SQLiteDatabase.CONFLICT_IGNORE)
            db.delete("sleep_corrections", "target_logical_source_id IN (SELECT logical_source_id FROM health_sleep_episodes WHERE sync_observation_id = ?)", arrayOf(id))
            db.delete("health_sleep_episodes", "sync_observation_id = ?", arrayOf(id))
        }
        putMeta("compact_pending", "1")
    }

    private fun compactIfNeeded() {
        if (meta("compact_pending") != "1") return
        val db = database()
        db.rawQuery("PRAGMA wal_checkpoint(TRUNCATE)", null).use { if (it.moveToFirst()) check(it.getInt(0) == 0) }
        db.execSQL("VACUUM")
        db.rawQuery("PRAGMA wal_checkpoint(TRUNCATE)", null).use { if (it.moveToFirst()) check(it.getInt(0) == 0) }
        db.delete("sync_replica_meta", "key = 'compact_pending'", null)
    }

    private fun meta(key: String): String? = database().rawQuery("SELECT value FROM sync_replica_meta WHERE key = ?", arrayOf(key)).use {
        if (it.moveToFirst()) it.getString(0) else null
    }
    private fun putMeta(key: String, value: String) {
        database().insertWithOnConflict("sync_replica_meta", null, ContentValues().apply { put("key", key); put("value", value) }, SQLiteDatabase.CONFLICT_REPLACE)
    }
    private fun exists(table: String, column: String, value: String): Boolean =
        database().rawQuery("SELECT 1 FROM $table WHERE $column = ? LIMIT 1", arrayOf(value)).use { it.moveToFirst() }
    private fun transaction(action: () -> Unit) {
        val db = database(); db.beginTransaction()
        try { action(); db.setTransactionSuccessful() } finally { db.endTransaction() }
    }

    companion object {
        /** Mutable records that travel as revisions "<id>_r<n>"; the highest is current. */
        private val REVISED_KINDS = setOf("task", "medication", "event")
        private val CORRECTION_KINDS = setOf("correction", "medication_correction")

        internal fun createSchema(db: SQLiteDatabase) {
            db.execSQL("CREATE TABLE sync_replica(record_id TEXT PRIMARY KEY NOT NULL, kind TEXT NOT NULL, observation_kind TEXT NOT NULL, target_id TEXT NOT NULL, task_status TEXT NOT NULL, revision INTEGER NOT NULL, seq INTEGER NOT NULL, payload TEXT NOT NULL)")
            db.execSQL("CREATE INDEX sync_replica_target_revision ON sync_replica(kind, target_id, revision)")
            db.execSQL("CREATE INDEX sync_replica_sleep ON sync_replica(observation_kind, seq)")
            db.execSQL("CREATE TABLE sync_replica_meta(key TEXT PRIMARY KEY NOT NULL, value TEXT NOT NULL)")
            db.execSQL("CREATE TABLE sync_erased_records(record_id TEXT PRIMARY KEY NOT NULL)")
            db.execSQL("CREATE TABLE sync_erased_tasks(task_id TEXT PRIMARY KEY NOT NULL)")
            db.execSQL("CREATE TABLE erased_health_sources(observation_id TEXT PRIMARY KEY NOT NULL)")
        }
    }
}
