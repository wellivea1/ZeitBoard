package org.non24.planner.ui

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.height
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.unit.dp
import java.time.Duration
import java.time.Instant
import java.time.ZoneId

// When a night fell on the clock, from midnight to midnight, as the computer's
// log draws it. Down a list of nights the bars drift the way the sleep does. The
// times are written beside each, so to TalkBack a bar is nothing.

private const val DAY = 24 * 60

/** The pieces of the clock a night covers, in minutes after midnight: two when it crosses midnight. */
internal fun nightPieces(start: Instant, end: Instant, zone: ZoneId): List<Pair<Int, Int>> {
    if (Duration.between(start, end) >= Duration.ofDays(1)) return listOf(0 to DAY)
    val from = start.atZone(zone).toLocalTime().toSecondOfDay() / 60
    val to = end.atZone(zone).toLocalTime().toSecondOfDay() / 60
    return when {
        to > from -> listOf(from to to)
        to == 0 -> listOf(from to DAY)
        else -> listOf(0 to to, from to DAY)
    }
}

/** [filled] is false for a night the forecast leaves out: drawn, but not counted. */
@Composable
internal fun NightBar(start: Instant, end: Instant, zone: ZoneId, filled: Boolean, modifier: Modifier = Modifier) {
    val palette = LocalAlmanacPalette.current
    val pieces = nightPieces(start, end, zone)
    Canvas(modifier.height(10.dp)) {
        val hairline = 1.dp.toPx()
        drawLine(palette.divider, Offset(0f, size.height / 2f), Offset(size.width, size.height / 2f), hairline)
        pieces.forEach { (from, to) ->
            val left = size.width * from / DAY
            val wide = size.width * (to - from) / DAY
            drawRect(palette.sleepBlue, Offset(left, 0f), Size(wide, size.height))
            if (!filled) drawRect(palette.canvas, Offset(left + hairline, hairline), Size((wide - 2 * hairline).coerceAtLeast(0f), size.height - 2 * hairline))
        }
    }
}

/** The hours over a column of bars. */
@Composable
internal fun NightAxis(use24HourTime: Boolean, modifier: Modifier = Modifier) {
    Row(modifier.clearAndSetSemantics {}, horizontalArrangement = Arrangement.SpaceBetween) {
        (if (use24HourTime) listOf("00", "12", "24") else listOf("12a", "12p", "12a")).forEach {
            Text(it, style = MaterialTheme.typography.labelSmall, color = Muted)
        }
    }
}
