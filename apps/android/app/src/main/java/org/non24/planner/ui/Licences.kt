package org.non24.planner.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext

/** What is in the app under one licence: ZeitBoard itself, and what others made. */
internal data class Licence(val name: String, val works: List<String>, val paragraphs: List<String>)

/** Reads what the build gathers in licences.txt (GatherLicences): name, works and text, between ruled lines. */
internal fun readLicences(gathered: String): List<Licence> = gathered.split(Regex("(?m)^={20,}\n")).mapNotNull { part ->
    val lines = part.trim('\n').split("\n", limit = 3)
    if (lines.size < 3) null
    else Licence(
        name = lines[0],
        works = lines[1].split(", "),
        // Broken for a page wider than a phone.
        paragraphs = lines[2].trim().split(Regex("\n\\s*\n")).map { it.trim().replace(Regex("\\s*\n\\s*"), " ") },
    )
}

/** Which ZeitBoard this is, on a line that opens the licences of everything in it. */
@Composable
internal fun LicencesRow() {
    val context = LocalContext.current
    val version = remember(context) { ownVersion(context) }
    var open by rememberSaveable { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth()) {
        DetailRow(title = "ZeitBoard $version", value = "Licences", open = open, onClick = { open = !open }) {
            val licences = remember(context) {
                context.assets.open("licences.txt").bufferedReader().use { readLicences(it.readText()) }
            }
            Column(Modifier.fillMaxWidth()) {
                licences.forEach { LicenceRow(it) }
            }
        }
        HorizontalDivider(color = Divider)
    }
}

@Composable
private fun LicenceRow(licence: Licence) {
    var open by rememberSaveable { mutableStateOf(false) }
    DetailRow(
        title = licence.name,
        value = licence.works.singleOrNull() ?: "${licence.works.size} libraries",
        open = open,
        onClick = { open = !open },
    ) {
        if (licence.works.size > 1) Text(licence.works.joinToString(), style = MaterialTheme.typography.bodySmall, color = Muted)
        licence.paragraphs.forEach { Text(it, style = MaterialTheme.typography.bodySmall) }
    }
}
