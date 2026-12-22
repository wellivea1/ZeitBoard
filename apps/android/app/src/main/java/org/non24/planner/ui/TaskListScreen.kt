package org.non24.planner.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CheckboxDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import java.time.Duration
import java.time.Instant
import java.time.LocalDate
import java.time.LocalTime
import java.time.ZoneId
import org.non24.planner.data.CompanionState
import org.non24.planner.data.SyncedTask
import org.non24.planner.data.lengthWords
import org.non24.planner.domain.DataMode

// The owner's tasks, to look at and tick off. They are written and given times
// on the computer, where the planner is.

/** How many tasks a list shows before asking for more. */
private const val PAGE = 25

@Composable
internal fun TaskListScreen(
    companion: CompanionState,
    state: AppUiState,
    connected: Boolean,
    syncing: Boolean,
    onSync: () -> Unit,
    onDone: (String, Boolean) -> Unit,
) {
    var visible by remember { mutableIntStateOf(PAGE) }
    var showDone by remember { mutableStateOf(false) }
    // A task ticked here keeps its place until the screen is left. Moved at
    // once, the next task slid under the finger, and a mistaken tick had to be
    // looked for in the other list.
    val justTicked = remember { mutableStateListOf<String>() }
    val planned = companion.plans.associateBy({ it.taskId }, { it.start })
    val places = remember(companion.tasks.isEmpty()) { inOrder(companion.tasks, planned).withIndex().associate { (place, task) -> task.id to place } }
    val tick = { taskId: String, done: Boolean ->
        if (done && taskId !in justTicked) justTicked.add(taskId)
        onDone(taskId, done)
    }
    ScreenColumn {
        ScreenHeader("Plan", "Tasks", "Tick off what is done. Add tasks and accept times on your computer.")
        if (state.settings.dataMode == DataMode.FIXTURE || !connected) {
            InfoStrip("Your tasks appear here once this phone is connected to your server, in Settings.")
            return@ScreenColumn
        }
        companion.error?.let { InfoStrip(it) }
        val (open, done) = listedTasks(companion.tasks, justTicked, places)
        if (open.isEmpty()) {
            Text(
                if (done.isEmpty()) "No tasks yet." else "Nothing left to do.",
                style = MaterialTheme.typography.bodyLarge,
            )
        }
        Column(Modifier.fillMaxWidth()) {
            open.take(visible).forEach { task -> TaskRow(task, planned[task.id], state.settings.use24HourTime) { tick(task.id, it) } }
        }
        if (open.size > visible) SecondaryButton("Show more tasks", { visible += PAGE })
        if (done.isNotEmpty()) {
            SecondaryButton(if (showDone) "Hide done tasks" else "Show done tasks (${done.size})", { showDone = !showDone })
            if (showDone) {
                Column(Modifier.fillMaxWidth()) {
                    done.take(PAGE).forEach { task -> TaskRow(task, null, state.settings.use24HourTime) { tick(task.id, it) } }
                }
            }
        }
        SecondaryButton(if (syncing) "Syncing…" else "Sync now", onSync, enabled = !syncing)
        companion.downloadedAt?.let {
            Text(
                "Up to date as of " + dayClock(it.atZone(ZoneId.systemDefault()), state.settings.use24HourTime) + ".",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun TaskRow(task: SyncedTask, plannedAt: Instant?, use24HourTime: Boolean, onDone: (Boolean) -> Unit) {
    val done = task.status == "done"
    // The whole row is one control, read as the task and whether it is done.
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 56.dp)
            .toggleable(value = done, role = Role.Checkbox, onValueChange = onDone)
            .padding(vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Checkbox(
            checked = done,
            onCheckedChange = null,
            colors = CheckboxDefaults.colors(checkedColor = Ink, uncheckedColor = Ink, checkmarkColor = Paper),
        )
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                task.title,
                style = MaterialTheme.typography.titleMedium,
                textDecoration = if (done) TextDecoration.LineThrough else null,
                color = if (done) Muted else Ink,
            )
            Text(
                taskDetails(task, plannedAt, ZoneId.systemDefault(), use24HourTime).joinToString(" · "),
                style = MaterialTheme.typography.bodySmall,
                color = Muted,
            )
        }
    }
    HorizontalDivider(color = Divider)
}

/** Tasks with an accepted time first, by that time, then those with a deadline, then the newest. */
internal fun inOrder(tasks: List<SyncedTask>, planned: Map<String, Instant>): List<SyncedTask> =
    tasks.sortedWith(compareBy({ planned[it.id] ?: Instant.MAX }, { it.deadline ?: Instant.MAX }))

/**
 * The tasks to do and those done. Any [justTicked] stay among the first, and
 * every task keeps its place in [places]; one that arrived since comes on top.
 */
internal fun listedTasks(tasks: List<SyncedTask>, justTicked: List<String>, places: Map<String, Int>): Pair<List<SyncedTask>, List<SyncedTask>> =
    tasks.filter { it.status == "open" || it.status == "done" }.sortedBy { places[it.id] ?: -1 }
        .partition { it.status == "open" || it.id in justTicked }

/** What a task's row says under its title: its accepted time, its length and its limits. */
internal fun taskDetails(task: SyncedTask, plannedAt: Instant?, zone: ZoneId, use24HourTime: Boolean): List<String> = listOfNotNull(
    plannedAt?.let { dayClock(it.atZone(zone), use24HourTime) },
    lengthWords(Duration.ofMinutes(task.durationMinutes.toLong())),
    task.earliestStart?.let { "Not before " + dayClock(it.atZone(zone), use24HourTime) },
    task.deadline?.let { "Finish by " + dayClock(it.atZone(zone), use24HourTime) },
    task.preferredAfterWakeMinutes?.takeIf { it > 0 }?.let { lengthWords(Duration.ofMinutes(it.toLong())) + " after waking" },
    task.openHours?.let { hours ->
        "Only " + hours.words(zone.id) { clock(LocalTime.parse(it).atDate(LocalDate.ofEpochDay(0)).atZone(zone), use24HourTime) }
    },
)
