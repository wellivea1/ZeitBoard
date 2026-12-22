package org.non24.planner

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import org.non24.planner.ui.Non24Theme

class PermissionsRationaleActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContent {
            Non24Theme {
                PermissionsRationale()
            }
        }
    }
}

@Composable
private fun PermissionsRationale() {
    Surface(modifier = Modifier.fillMaxSize()) {
        Column(
            modifier = Modifier.padding(24.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            Text("Your sleep and ZeitBoard", style = MaterialTheme.typography.headlineSmall)
            Text(
                "ZeitBoard asks to read your sleep from Health Connect, and nothing else. It never writes to Health Connect. " +
                    "It uses your nights to work out when you are likely to be asleep and awake.",
            )
            Text(
                "What it reads stays inside ZeitBoard on this phone unless you connect your own server. Then your sleep, " +
                    "your corrections and the doses you record from your list go to that server over an encrypted connection, " +
                    "and nowhere else. There are no ads, no analytics and no tracking.",
            )
            Text(
                "Reading sleep while ZeitBoard is closed is a separate permission, and you do not have to give it. " +
                    "You can take either back at any time in Health Connect.",
            )
        }
    }
}
