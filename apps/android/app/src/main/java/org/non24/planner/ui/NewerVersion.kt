package org.non24.planner.ui

import android.content.Context
import android.content.Intent
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.core.net.toUri
import org.non24.planner.data.newerVersion

private const val RELEASES = "https://github.com/wellivea1/ZeitBoard/releases"

/** The ZeitBoard on this phone, as "0.1.0". */
internal fun ownVersion(context: Context): String =
    runCatching { context.packageManager.getPackageInfo(context.packageName, 0).versionName }.getOrNull().orEmpty()

/**
 * Says when the computer has a newer ZeitBoard than this phone. The phone learns
 * it from the computer, and asks nobody.
 */
@Composable
internal fun NewerVersionRow(computerVersion: String) {
    val context = LocalContext.current
    val own = remember(context) { ownVersion(context) }
    if (!newerVersion(computerVersion, own)) return
    var open by rememberSaveable { mutableStateOf(false) }
    DetailRow(
        title = "ZeitBoard $computerVersion is out",
        value = "Your computer has it. This phone has $own.",
        open = open,
        onClick = { open = !open },
    ) {
        Text("It is installed over this one, and everything here stays.", style = MaterialTheme.typography.bodyMedium)
        PrimaryButton("Open the download", {
            runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, "$RELEASES/download/v$computerVersion/ZeitBoard.apk".toUri())) }
        })
    }
}
