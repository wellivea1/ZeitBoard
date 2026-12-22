package org.non24.planner.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.dp

/** Room kept beside each word, so two never read as one. */
private val BESIDE = 10.dp

/**
 * The five destinations along the bottom. They share one row while every word
 * fits it, and take two when it does not: at Android's largest text the words
 * ran together, and the last was cut off.
 */
@Composable
internal fun DestinationBar(currentRoute: String, onDestinationSelected: (Destination) -> Unit) {
    val locale = LocalConfiguration.current.locales[0]
    val style = MaterialTheme.typography.labelMedium
    val measurer = rememberTextMeasurer()
    val density = LocalDensity.current
    Column(modifier = Modifier.fillMaxWidth().background(Chrome).navigationBarsPadding()) {
        HorizontalDivider(color = Ink)
        BoxWithConstraints(Modifier.fillMaxWidth().selectableGroup()) {
            val needed = with(density) {
                Destination.entries.sumOf { measurer.measure(it.label.uppercase(locale), style, softWrap = false).size.width }.toDp()
            } + BESIDE * (Destination.entries.size * 2)
            val rows = if (needed <= maxWidth) listOf(Destination.entries) else Destination.entries.chunked(3)
            Column(Modifier.fillMaxWidth()) {
                rows.forEach { row ->
                    Row(Modifier.fillMaxWidth()) {
                        row.forEach { destination ->
                            DestinationTab(destination, destination.label.uppercase(locale), currentRoute == destination.route) { onDestinationSelected(destination) }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun RowScope.DestinationTab(destination: Destination, words: String, selected: Boolean, onClick: () -> Unit) {
    Column(
        modifier = Modifier
            // Room in proportion to the word: five equal slots broke
            // "Settings" across two lines on a narrow phone.
            .weight(destination.label.length + 3f)
            .heightIn(min = 56.dp)
            .selectable(selected = selected, role = Role.Tab, onClick = onClick)
            .padding(vertical = 8.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Text(
            words,
            modifier = Modifier.readAs(destination.label),
            style = MaterialTheme.typography.labelMedium,
            color = if (selected) Ink else Muted,
            maxLines = 1,
            softWrap = false,
        )
        Spacer(modifier = Modifier.height(5.dp))
        Box(modifier = Modifier.width(28.dp).height(1.dp).background(if (selected) Ink else Color.Transparent))
    }
}
