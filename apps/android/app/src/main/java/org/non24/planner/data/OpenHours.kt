package org.non24.planner.data

import java.time.ZoneId
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject

/**
 * The only hours a task can be done in, because someone else has to be there:
 * the hours of a shop or a clinic, on its own clock. A day that is not listed
 * is a day it is closed.
 */
data class OpenHours(val zoneId: String, val days: List<OpenDay>) {
    /** "Mon to Fri 09:00 to 17:00; Sat 10:00 to 13:00", with whose clock it is when it is not [home]'s. */
    fun words(home: String, clock: (String) -> String): String {
        val week = MONDAY_FIRST.mapNotNull { day -> days.firstOrNull { it.day == day } }
        val runs = mutableListOf<MutableList<OpenDay>>()
        for (day in week) {
            val last = runs.lastOrNull()?.last()
            val follows = last != null && MONDAY_FIRST.indexOf(day.day) == MONDAY_FIRST.indexOf(last.day) + 1
            if (follows && last.start == day.start && last.end == day.end) runs.last().add(day) else runs.add(mutableListOf(day))
        }
        val spoken = runs.joinToString("; ") { run ->
            val names = when (run.size) {
                1 -> NAMES[run[0].day]
                2 -> "${NAMES[run[0].day]} and ${NAMES[run[1].day]}"
                else -> "${NAMES[run.first().day]} to ${NAMES[run.last().day]}"
            }
            if (run[0].start == run[0].end) "$names all day" else "$names ${clock(run[0].start)} to ${clock(run[0].end)}"
        }
        return if (zoneId == home) spoken else "$spoken, ${zoneId.substringAfterLast('/').replace('_', ' ')} time"
    }

    private companion object {
        val MONDAY_FIRST = listOf(1, 2, 3, 4, 5, 6, 0)
        val NAMES = listOf("Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat")
    }
}

/** When it opens and closes on one weekday, Sunday 0 through Saturday 6. */
data class OpenDay(val day: Int, val start: String, val end: String)

private val CIVIL_CLOCK = Regex("^([01][0-9]|2[0-3]):[0-5][0-9]$")

internal fun parseOpenHours(value: JsonObject): OpenHours {
    value.exactKeys(setOf("zone_id", "days"))
    val days = value.getValue("days").jsonArray.map {
        val day = it.jsonObject
        day.exactKeys(setOf("day", "start_local", "end_local"))
        val parsed = OpenDay(day.integer("day").toInt(), day.string("start_local"), day.string("end_local"))
        require(parsed.day in 0..6 && CIVIL_CLOCK.matches(parsed.start) && CIVIL_CLOCK.matches(parsed.end))
        parsed
    }
    require(days.size in 1..7 && days.distinctBy { it.day }.size == days.size)
    return OpenHours(ZoneId.of(value.string("zone_id")).id, days)
}
