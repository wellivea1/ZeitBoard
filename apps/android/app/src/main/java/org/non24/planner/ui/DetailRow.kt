package org.non24.planner.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.collapse
import androidx.compose.ui.semantics.expand
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp

/** Whether text is large enough that what usually shares a line needs a line each. */
@Composable
@ReadOnlyComposable
internal fun largeText(): Boolean = LocalDensity.current.fontScale > 1.3f

/**
 * One thing and how it stands, on a line: "Status, Not set". The line opens the
 * rest under it, or, without [content], leads to where the rest is.
 */
@Composable
internal fun DetailRow(
    title: String,
    value: String,
    onClick: () -> Unit,
    open: Boolean = false,
    /** What should be seen without opening it. */
    note: String? = null,
    content: (@Composable ColumnScope.() -> Unit)? = null,
) {
    Column(Modifier.fillMaxWidth()) {
        HorizontalDivider(color = Divider)
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(role = Role.Button, onClick = onClick)
                .semantics {
                    // TalkBack then says whether it is open.
                    if (content != null && open) collapse { onClick(); true }
                    if (content != null && !open) expand { onClick(); true }
                }
                .heightIn(min = 52.dp)
                .padding(vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Text(title, modifier = Modifier.semantics { heading() }, style = MaterialTheme.typography.titleMedium, color = Ink)
            Text(value, modifier = Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium, color = Muted, textAlign = TextAlign.End)
            Text("›", modifier = Modifier.rotate(if (open) 90f else 0f).clearAndSetSemantics {}, style = MaterialTheme.typography.titleMedium, color = Muted)
        }
        note?.let {
            Text(it, modifier = Modifier.padding(bottom = 10.dp), style = MaterialTheme.typography.bodySmall, color = Muted)
        }
        if (open && content != null) {
            Column(Modifier.fillMaxWidth().padding(bottom = 16.dp), verticalArrangement = Arrangement.spacedBy(10.dp), content = content)
        }
    }
}
