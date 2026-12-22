package org.non24.planner.data

import android.content.Context
import java.time.Duration
import java.time.Instant
import java.time.ZoneId
import java.time.temporal.ChronoUnit
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonObject

/**
 * Recording a night with two taps (ADR-0080): "I am going to sleep" and "I woke
 * up". The phone is what lies by the bed, and someone who has just woken should
 * not have to fill in a form.
 *
 * A tap is not a night. The first only marks a time, and nothing is recorded
 * until the second. Where the two do not make a likely night, or the first was
 * forgotten, the phone asks instead of guessing. The limits are the computer's
 * own (core/quicklog), so both answer the same.
 */
object SleepTaps {
    val SHORTEST_NIGHT: Duration = Duration.ofHours(3)
    val LONGEST_NIGHT: Duration = Duration.ofHours(14)

    /** Marked this long ago, now says nothing about when they woke. */
    val FORGOTTEN_AFTER: Duration = Duration.ofHours(20)

    /** Where the question starts when nothing says when they fell asleep. */
    private val USUAL_NIGHT: Duration = Duration.ofHours(8)

    /**
     * What "I woke up" means at [now]. [marked] is when going to sleep was
     * tapped, and [likely] a forecast sleep that has begun, which is only ever
     * offered as a start to change.
     */
    fun wake(marked: Instant?, now: Instant, likely: Instant?): WakeAnswer {
        if (marked == null) {
            val start = likely?.takeIf { it.isBefore(now) && it.isAfter(now.minus(FORGOTTEN_AFTER)) }
            return WakeAnswer.Ask(
                if (start != null) "You did not mark going to sleep. This is when the forecast expected it. Change it to when you fell asleep."
                else "You did not mark going to sleep. When did you fall asleep?",
                start ?: now.minus(USUAL_NIGHT), now,
            )
        }
        val length = Duration.between(marked, now)
        return when {
            length.isNegative || length.isZero -> WakeAnswer.Ask("The time you marked is later than now. When did you fall asleep?", now.minus(USUAL_NIGHT), now)
            length >= FORGOTTEN_AFTER -> WakeAnswer.Ask("You marked going to sleep ${lengthWords(length)} ago. When did you wake?", marked, marked.plus(USUAL_NIGHT))
            length > LONGEST_NIGHT -> WakeAnswer.Ask("That would be ${lengthWords(length)} of sleep. Check both times first.", marked, now)
            length < SHORTEST_NIGHT -> WakeAnswer.Ask("That was ${lengthWords(length)}, short for a night. Was it a nap?", marked, now, maybeNap = true)
            else -> WakeAnswer.Record(marked, now)
        }
    }
}

sealed interface WakeAnswer {
    data class Record(val start: Instant, val end: Instant) : WakeAnswer

    /** The phone cannot tell, so it asks, starting from these times. */
    data class Ask(val why: String, val start: Instant, val end: Instant, val maybeNap: Boolean = false) : WakeAnswer
}

/** A sleep recorded by taps on this phone, until the owner's server sends it back. */
data class TappedSleep(val id: String, val start: Instant, val end: Instant, val nap: Boolean)

/** "40 minutes", "an hour", "7 hours 45 minutes". */
internal fun lengthWords(length: Duration): String {
    val hours = length.toMinutes() / 60
    val minutes = length.toMinutes() % 60
    val minuteWords = if (minutes == 1L) "1 minute" else "$minutes minutes"
    return when {
        hours == 0L -> minuteWords
        minutes == 0L -> if (hours == 1L) "an hour" else "$hours hours"
        else -> (if (hours == 1L) "1 hour " else "$hours hours ") + minuteWords
    }
}

/**
 * A sleep the owner reported, as the observation the computer's own log makes:
 * in their home zone, with this phone's clock beside it when they are away
 * (ADR-0073).
 */
internal fun tappedSleepRecord(id: String, start: Instant, end: Instant, nap: Boolean, homeZone: ZoneId, phoneZone: ZoneId, now: Instant): OutboxRecord {
    val from = start.truncatedTo(ChronoUnit.SECONDS)
    val to = end.truncatedTo(ChronoUnit.SECONDS)
    require(validSyncId(id) && to.isAfter(from) && Duration.between(from, to) <= Duration.ofHours(24) && !to.isAfter(now.plusSeconds(60)))
    val at = now.truncatedTo(ChronoUnit.MILLIS)
    val payload = buildJsonObject {
        put("observation_id", id)
        put("kind", "sleep_episode")
        put("start_at", from.toString())
        put("end_at", to.toString())
        put("zone_id", homeZone.id)
        putJsonObject("sleep") { put("classification", if (nap) "nap" else "principal") }
        putJsonObject("provenance") {
            put("acquisition_method", "manual")
            put("evidence_status", "user_reported")
            put("recorded_at", at.toString())
        }
        val here = phoneZone.rules.getOffset(from) to phoneZone.rules.getOffset(to)
        if (here != homeZone.rules.getOffset(from) to homeZone.rules.getOffset(to)) {
            putJsonObject("source_offset") {
                put("start_seconds", here.first.totalSeconds)
                put("end_seconds", here.second.totalSeconds)
            }
        }
    }
    return OutboxRecord(recordId = id, kind = "observation", createdAt = at, sourceRevision = at, payload = payload.toString())
}

/** The tapped sleep an outbox record holds, or null for one read from Health Connect. */
internal fun tappedSleep(recordId: String, payload: JsonObject): TappedSleep? {
    if (payload.getValue("provenance").jsonObject.string("acquisition_method") != "manual") return null
    val classification = payload.getValue("sleep").jsonObject.string("classification")
    return TappedSleep(recordId, payload.instant("start_at"), payload.instant("end_at"), nap = classification == "nap")
}

/** Keeps when "I am going to sleep" was tapped, through a restart of the phone. */
interface SleepMarkStore {
    fun marked(): Instant?
    fun mark(at: Instant?)
}

class InMemorySleepMarkStore(private var at: Instant? = null) : SleepMarkStore {
    override fun marked(): Instant? = at
    override fun mark(at: Instant?) { this.at = at }
}

class SharedPreferencesSleepMarkStore(context: Context) : SleepMarkStore {
    private val preferences = context.getSharedPreferences("non24_sleep_mark", Context.MODE_PRIVATE)

    override fun marked(): Instant? = preferences.getString(MARKED_AT, null)?.let { runCatching { Instant.parse(it) }.getOrNull() }

    override fun mark(at: Instant?) {
        check(preferences.commitDurably { if (at == null) remove(MARKED_AT) else putString(MARKED_AT, at.toString()) }) {
            "The time could not be saved on this phone."
        }
    }

    private companion object {
        const val MARKED_AT = "marked_at"
    }
}
