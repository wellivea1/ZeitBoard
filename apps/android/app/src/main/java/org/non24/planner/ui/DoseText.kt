package org.non24.planner.ui

import java.time.Instant
import java.time.LocalDate
import java.time.LocalTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.temporal.ChronoUnit
import java.util.Locale
import org.non24.planner.data.CompanionDose
import org.non24.planner.data.CompanionMedication

// The words beside each medication on the Doses screen, as the desktop's
// design sketches them: "Usually 10:00 PM · last taken yesterday at 10:05 PM".

/** "Usually 8:00 AM and 8:00 PM", "As needed", "Some days on, some days off"; null without a schedule. */
internal fun usualTimes(medication: CompanionMedication, deviceZone: ZoneId, use24HourTime: Boolean): String? {
    val times = medication.civilTimes
    return when {
        medication.scheduleKind == null -> null
        medication.scheduleKind == "as_needed" -> "As needed"
        times.isEmpty() -> if (medication.scheduleKind == "cycling") "Some days on, some days off" else null
        else -> {
            val zone = medication.scheduleZoneId?.let(ZoneId::of) ?: deviceZone
            val clocks = times.map { clock(LocalDate.now(zone).atTime(LocalTime.parse(it)).atZone(zone), use24HourTime) }
            // The schedule keeps its own zone; say so when the phone is elsewhere.
            val elsewhere = if (zone.rules != deviceZone.rules) " " + zoneWords(zone.id) else ""
            "Usually " + clocks.joinToString(" and ") + elsewhere
        }
    }
}

/** "New York time" for a region's zone; "UTC" for a zone that names no place. */
internal fun zoneWords(id: String): String =
    if ('/' in id) id.substringAfterLast('/').replace('_', ' ') + " time" else id

/** "Last taken yesterday at 10:05 PM", "Last skipped today at 8:00 AM, not sent yet", "Nothing recorded yet". */
internal fun lastDoseText(dose: CompanionDose?, now: Instant, deviceZone: ZoneId, use24HourTime: Boolean): String {
    if (dose == null) return "Nothing recorded yet"
    val verb = if (dose.status == "taken") "taken" else "skipped"
    val waiting = if (dose.pending) ", not sent yet" else ""
    return "Last $verb ${dayAgo(dose.doseAt, now, deviceZone)} at ${clock(dose.doseAt.atZone(deviceZone), use24HourTime)}$waiting"
}

/** "today", "yesterday", "on Monday", "on 3 Dec": the day something happened. */
internal fun dayAgo(instant: Instant, now: Instant, zone: ZoneId): String {
    val at = instant.atZone(zone)
    val days = ChronoUnit.DAYS.between(at.toLocalDate(), now.atZone(zone).toLocalDate())
    return when {
        days == 0L -> "today"
        days == 1L -> "yesterday"
        days in 2..6 -> "on " + DateTimeFormatter.ofPattern("EEEE", Locale.getDefault()).format(at)
        else -> "on " + DateTimeFormatter.ofPattern("d MMM", Locale.getDefault()).format(at)
    }
}

/** Since when something has been so: "8:25 PM" today, else "Monday at 8:25 PM". */
internal fun sinceWords(instant: Instant, now: Instant, zone: ZoneId, use24HourTime: Boolean): String {
    val time = clock(instant.atZone(zone), use24HourTime)
    val day = dayAgo(instant, now, zone).removePrefix("on ")
    return if (day == "today") time else "$day at $time"
}

/** What kind of sleep a record is, in the owner's words. */
internal fun sleepKind(classification: String): String = when (classification) {
    "principal" -> "Main sleep"
    "nap" -> "Nap"
    else -> "Not sure"
}
