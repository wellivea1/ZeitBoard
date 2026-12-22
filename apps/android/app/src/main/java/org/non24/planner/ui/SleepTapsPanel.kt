package org.non24.planner.ui

import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import java.time.Duration
import java.time.Instant
import java.time.ZoneId
import org.non24.planner.data.TappedSleep
import org.non24.planner.data.WakeAnswer
import org.non24.planner.data.lengthWords

// Two buttons for the night, on the device that lies by the bed (ADR-0080). One
// of them is always the one wanted next, and it is the large one: before sleep
// "I am going to sleep", and once that is marked "I woke up".

@Composable
internal fun SleepTapsPanel(
    mark: Instant?,
    question: WakeAnswer.Ask?,
    latest: TappedSleep?,
    zone: ZoneId,
    use24HourTime: Boolean,
    onSleep: () -> Unit,
    onStillUp: () -> Unit,
    onWake: () -> Unit,
    onRecord: (Instant, Instant, Boolean) -> Unit,
    onDismiss: () -> Unit,
) {
    RuledSection {
        if (question != null) {
            WakeQuestion(question, zone, use24HourTime, onRecord, onDismiss)
            return@RuledSection
        }
        if (mark != null) {
            Text(
                "You marked going to sleep on " + formTimeWords(mark.atZone(zone), use24HourTime) + ".",
                modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                style = MaterialTheme.typography.bodyLarge,
            )
            PrimaryButton("I woke up", onWake, Modifier.fillMaxWidth().heightIn(min = 60.dp))
            SecondaryButton("I am still up", onStillUp, Modifier.fillMaxWidth())
            return@RuledSection
        }
        PrimaryButton("I am going to sleep", onSleep, Modifier.fillMaxWidth().heightIn(min = 60.dp))
        SecondaryButton("I woke up", onWake, Modifier.fillMaxWidth())
        latest?.let {
            Text(
                (if (it.nap) "Nap recorded: " else "Sleep recorded: ") + nightWords(it.start, it.end, zone.id, use24HourTime) +
                    ". It joins the forecast with the next sync.",
                modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun WakeQuestion(
    question: WakeAnswer.Ask,
    zone: ZoneId,
    use24HourTime: Boolean,
    onRecord: (Instant, Instant, Boolean) -> Unit,
    onDismiss: () -> Unit,
) {
    var asleep by remember(question) { mutableStateOf(formTimeText(question.start.atZone(zone))) }
    var awake by remember(question) { mutableStateOf(formTimeText(question.end.atZone(zone))) }
    Text(
        question.why,
        modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
        style = MaterialTheme.typography.bodyLarge,
    )
    SleepTimeField("Fell asleep", asleep, zone, use24HourTime, { asleep = it })
    SleepTimeField("Woke up", awake, zone, use24HourTime, { awake = it })
    val start = parseFormTime(asleep, zone)?.toInstant()
    val end = parseFormTime(awake, zone)?.toInstant()
    val problem = sleepTimesProblem(start, end, Instant.now())
    Text(
        problem ?: lengthWords(Duration.between(start, end)).replaceFirstChar { it.uppercase() } + " of sleep.",
        style = MaterialTheme.typography.bodyMedium,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
    val record = { nap: Boolean -> if (start != null && end != null) onRecord(start, end, nap) }
    if (question.maybeNap) {
        PrimaryButton("It was a nap", { record(true) }, Modifier.fillMaxWidth(), enabled = problem == null)
        SecondaryButton("It was my main sleep", { record(false) }, Modifier.fillMaxWidth(), enabled = problem == null)
    } else {
        PrimaryButton("Record this sleep", { record(false) }, Modifier.fillMaxWidth(), enabled = problem == null)
        SecondaryButton("It was a nap", { record(true) }, Modifier.fillMaxWidth(), enabled = problem == null)
    }
    SecondaryButton("Not now", onDismiss, Modifier.fillMaxWidth())
}

/** Why two times cannot be a sleep, or null when they can. */
internal fun sleepTimesProblem(start: Instant?, end: Instant?, now: Instant): String? = when {
    start == null || end == null -> "Choose both times."
    !end.isAfter(start) -> "Waking has to come after falling asleep."
    end.isAfter(now.plusSeconds(60)) -> "Waking cannot be later than now."
    Duration.between(start, end) > Duration.ofHours(24) -> "That is more than a day. Check both times."
    else -> null
}
