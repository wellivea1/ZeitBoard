package org.non24.planner.ui

import android.Manifest
import android.app.Activity
import android.content.Intent
import android.content.pm.PackageManager
import android.provider.Settings
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.core.net.toUri
import androidx.core.view.WindowCompat
import androidx.lifecycle.compose.LifecycleResumeEffect
import java.time.ZoneId
import org.non24.planner.data.CompanionState
import org.non24.planner.data.HealthConnectPermissions
import org.non24.planner.data.PairingLink
import org.non24.planner.domain.HealthConnectAvailability
import org.non24.planner.domain.TimeWindow

// The phone's first screens (ADR-0090): what it is for, connecting it to the
// computer, letting it read sleep, and what it found. Each can be left.

/** What the setup can do, so that its screens need no view model. */
internal class SetupActions(
    val at: (SetupStep) -> Unit,
    val back: () -> Unit,
    val done: () -> Unit,
    val connect: (code: String, address: String) -> Unit,
    val withoutComputer: () -> Unit,
    val lookAround: () -> Unit,
    val openHealthConnect: () -> Unit,
    val getHealthConnect: () -> Unit,
    val lookAgain: () -> Unit,
)

@Composable
internal fun SetupScreen(
    step: SetupStep,
    state: AppUiState,
    companion: CompanionState,
    computer: String,
    busy: Boolean,
    error: String?,
    actions: SetupActions,
) {
    BackHandler(enabled = step != SetupStep.WELCOME, onBack = actions.back)
    when (step) {
        SetupStep.WELCOME -> WelcomeStep(actions)
        SetupStep.SCAN -> ScanStep(busy, error, actions)
        SetupStep.CODE -> CodeStep(busy, error, actions)
        SetupStep.SLEEP -> SleepStep(state, computer, busy, error, actions)
        SetupStep.NIGHTS -> NightsStep(state, companion, computer, busy, actions)
        SetupStep.NO_NIGHTS -> NoNightsStep(computer, busy, actions)
    }
}

/** A page of the setup: what it says scrolls, and what can be done stays in reach. */
@Composable
private fun SetupPage(foot: @Composable ColumnScope.() -> Unit, content: @Composable ColumnScope.() -> Unit) {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.TopCenter) {
        Column(Modifier.widthIn(max = 560.dp).fillMaxSize().padding(horizontal = 20.dp)) {
            Column(
                Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState()).padding(top = 26.dp, bottom = 16.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp),
                content = content,
            )
            Column(
                Modifier.fillMaxWidth().navigationBarsPadding().padding(bottom = 14.dp),
                verticalArrangement = Arrangement.spacedBy(2.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                content = foot,
            )
        }
    }
}

@Composable
private fun SetupTitle(text: String, color: Color = Ink) =
    Text(text, Modifier.semantics { heading() }, style = MaterialTheme.typography.headlineLarge, color = color)

@Composable
private fun SetupText(text: String, color: Color = Ink) =
    Text(text, style = MaterialTheme.typography.bodyLarge.copy(fontFamily = ReadingSerif), color = color)

/** Something else that can be done, as a word rather than a second button. */
@Composable
private fun QuietButton(text: String, onClick: () -> Unit, enabled: Boolean = true, color: Color = Muted) = Text(
    text,
    Modifier.clickable(enabled = enabled, role = Role.Button, onClick = onClick).heightIn(min = 48.dp).wrapContentHeight().padding(horizontal = 12.dp),
    style = MaterialTheme.typography.labelLarge.copy(textDecoration = TextDecoration.Underline),
    color = color,
)

@Composable
private fun SetupError(text: String?, color: Color = DangerText) {
    if (text != null) Text(text, Modifier.semantics { liveRegion = LiveRegionMode.Polite }, style = MaterialTheme.typography.bodyMedium, color = color)
}

@Composable
private fun Line(title: String, about: String, end: (@Composable () -> Unit)? = null) {
    Column(Modifier.fillMaxWidth()) {
        Row(
            Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            Column(Modifier.weight(1f)) {
                Text(title, style = MaterialTheme.typography.titleMedium, color = Ink)
                Text(about, style = MaterialTheme.typography.bodySmall, color = Muted)
            }
            end?.invoke()
        }
        HorizontalDivider(color = Divider)
    }
}

@Composable
private fun WelcomeStep(actions: SetupActions) = SetupPage(foot = {
    PrimaryButton("Connect to my computer", { actions.at(SetupStep.SCAN) }, Modifier.fillMaxWidth())
    QuietButton("Look around with sample data", actions.lookAround)
}) {
    SetupTitle("ZeitBoard on your phone works with ZeitBoard on your computer.")
    SetupText("The computer makes the forecast. The phone reads your nights, shows what comes next, and records when you go to sleep and wake up.")
    HorizontalDivider(Modifier.padding(top = 8.dp), color = Divider)
    Line("Without a computer", "It keeps your nights and doses, and has no forecast.") {
        SecondaryButton("Use it alone", actions.withoutComputer)
    }
}

@Composable
private fun ScanStep(busy: Boolean, error: String?, actions: SetupActions) {
    val context = LocalContext.current
    fun mayUseCamera() = ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED
    var allowed by remember { mutableStateOf(mayUseCamera()) }
    var asked by rememberSaveable { mutableStateOf(false) }
    var noCamera by remember { mutableStateOf(false) }
    // A code that did not work is still in view. Only another one is tried.
    var tried by remember { mutableStateOf("") }
    var other by remember { mutableStateOf(false) }
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { allowed = it; asked = true }
    LaunchedEffect(Unit) { if (!allowed) ask.launch(Manifest.permission.CAMERA) }
    LifecycleResumeEffect(Unit) { allowed = mayUseCamera(); onPauseOrDispose { } }
    val light = InkPalette.ink
    val behind = InkPalette.canvas
    LightSystemBars()
    Box(Modifier.fillMaxSize().background(behind)) {
        if (allowed && !noCamera) {
            QrCodeCamera(
                onRead = { text ->
                    if (!busy && text != tried) {
                        tried = text
                        other = !PairingLink.isOne(text)
                        if (!other) actions.connect(text, "")
                    }
                },
                onNoCamera = { noCamera = true },
                modifier = Modifier.fillMaxSize().semantics { contentDescription = "What the camera sees" },
            )
            Corners(light, Modifier.align(Alignment.Center).fillMaxWidth(0.72f).aspectRatio(1f))
        }
        // Behind the words, so that they can be read over whatever is in view.
        Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.SpaceBetween) {
            Column(Modifier.fillMaxWidth().background(behind.copy(alpha = 0.88f)).safeDrawingPadding().padding(horizontal = 22.dp, vertical = 18.dp)) {
                SetupTitle("Scan the QR Code on your computer", light)
            }
            Column(
                Modifier.fillMaxWidth().background(behind.copy(alpha = 0.88f)).navigationBarsPadding().padding(horizontal = 22.dp, vertical = 14.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                when {
                    busy -> SetupText("Connecting…", light)
                    error != null -> SetupError(error, light)
                    other -> SetupText("That is another QR Code. The one you need is under Connect it to this computer.", light)
                    noCamera -> SetupText("The camera did not start. Type the code instead.", light)
                    !allowed && asked -> SetupText("ZeitBoard may not use the camera. Type the code instead, or allow the camera in Android's settings.", light)
                    else -> SetupText("None there? On the computer, open Settings, then Devices, and choose Show the QR Code.", light)
                }
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                    QuietButton("Type the code instead", { actions.at(SetupStep.CODE) }, enabled = !busy, color = light)
                    if (!allowed && asked) {
                        QuietButton("Open settings", {
                            context.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, "package:${context.packageName}".toUri()))
                        }, color = light)
                    }
                    QuietButton("Back", actions.back, enabled = !busy, color = light)
                }
            }
        }
    }
}

/** The clock and battery in light, over the dark page of the camera, and as they were afterwards. */
@Composable
private fun LightSystemBars() {
    val view = LocalView.current
    DisposableEffect(view) {
        val window = (view.context as? Activity)?.window
        val bars = window?.let { WindowCompat.getInsetsController(it, view) }
        val before = bars?.isAppearanceLightStatusBars
        val beforeBelow = bars?.isAppearanceLightNavigationBars
        bars?.isAppearanceLightStatusBars = false
        bars?.isAppearanceLightNavigationBars = false
        onDispose {
            if (before != null) bars.isAppearanceLightStatusBars = before
            if (beforeBelow != null) bars.isAppearanceLightNavigationBars = beforeBelow
        }
    }
}

/** The four corners a QR Code goes between. */
@Composable
private fun Corners(color: Color, modifier: Modifier) = Canvas(modifier) {
    val arm = size.width * 0.12f
    val wide = 3.dp.toPx()
    for ((x, y) in listOf(0f to 0f, size.width to 0f, 0f to size.height, size.width to size.height)) {
        drawLine(color, Offset(x, y), Offset(if (x == 0f) arm else x - arm, y), wide)
        drawLine(color, Offset(x, y), Offset(x, if (y == 0f) arm else y - arm), wide)
    }
}

@Composable
private fun CodeStep(busy: Boolean, error: String?, actions: SetupActions) {
    // A code works once and for ten minutes, so it is not kept across a restart.
    var code by remember { mutableStateOf("") }
    var address by rememberSaveable { mutableStateOf("") }
    var elsewhere by rememberSaveable { mutableStateOf(false) }
    val ready = !busy && code.count(Char::isLetterOrDigit) == 16
    val connect = { if (ready) actions.connect(code, if (elsewhere) address else "") }
    SetupPage(foot = {
        PrimaryButton(if (busy) "Looking for it…" else "Connect", connect, Modifier.fillMaxWidth(), enabled = ready)
        QuietButton("Scan the QR Code instead", { actions.at(SetupStep.SCAN) }, enabled = !busy)
    }) {
        SetupTitle("Type the code from your computer")
        SetupText("There, choose Type a code instead.", Muted)
        DenseTextField(
            code, { code = it }, "Code", helper = "Sixteen letters and digits. Capitals and spaces do not matter.",
            imeAction = if (elsewhere) ImeAction.Next else ImeAction.Done, code = true, onDone = connect,
        )
        if (elsewhere) {
            DenseTextField(address, { address = it }, "Address", placeholder = "zeitboard.example.com", imeAction = ImeAction.Done, code = true, onDone = connect)
        }
        SetupError(error)
        if (!elsewhere) QuietButton("It is not on this network", { elsewhere = true }, enabled = !busy)
    }
}

@Composable
private fun SleepStep(state: AppUiState, computer: String, busy: Boolean, error: String?, actions: SetupActions) {
    val here = state.healthAvailability
    SetupPage(foot = {
        when (here) {
            HealthConnectAvailability.AVAILABLE ->
                PrimaryButton(if (busy) "Reading your nights…" else "Open Health Connect", actions.openHealthConnect, Modifier.fillMaxWidth(), enabled = !busy)
            HealthConnectAvailability.UPDATE_REQUIRED ->
                PrimaryButton("Get Health Connect", actions.getHealthConnect, Modifier.fillMaxWidth(), enabled = !busy)
            HealthConnectAvailability.UNAVAILABLE -> Unit
        }
        if (here == HealthConnectAvailability.UNAVAILABLE) PrimaryButton("Go on", actions.done, Modifier.fillMaxWidth())
        else QuietButton("Not now", actions.done, enabled = !busy)
    }) {
        Connected(computer)
        if (here == HealthConnectAvailability.UNAVAILABLE) {
            SetupTitle("This phone has no Health Connect")
            SetupText(
                if (computer.isEmpty()) "So ZeitBoard cannot read your watch here."
                else "So ZeitBoard cannot read your watch here. Record your nights with the two buttons on the first page, or on your computer.",
                Muted,
            )
            return@SetupPage
        }
        SetupTitle("Let ZeitBoard read your sleep")
        SetupText(
            "Your watch or sleep app keeps your nights in Health Connect. " +
                if (here == HealthConnectAvailability.UPDATE_REQUIRED) "It is an app from Google Play on this phone." else "Android asks about these there.",
            Muted,
        )
        Column {
            HorizontalDivider(color = Divider)
            Line("Sleep", "Your nights, and nothing else about your health")
            if (HealthConnectPermissions.READ_HISTORY in state.healthWanted) Line("Past data", "Nights from more than a month ago")
            if (HealthConnectPermissions.READ_BACKGROUND in state.healthWanted) Line("In the background", "New nights while ZeitBoard is closed")
        }
        SetupError(error)
    }
}

@Composable
private fun Connected(computer: String) {
    if (computer.isEmpty()) return
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(9.dp)) {
        val tick = Sage
        Canvas(Modifier.height(14.dp).aspectRatio(1f)) {
            drawLine(tick, Offset(size.width * 0.05f, size.height * 0.55f), Offset(size.width * 0.38f, size.height * 0.88f), 2.dp.toPx())
            drawLine(tick, Offset(size.width * 0.38f, size.height * 0.88f), Offset(size.width * 0.95f, size.height * 0.14f), 2.dp.toPx())
        }
        Text("Connected to $computer", style = MaterialTheme.typography.titleMedium, color = Ink)
    }
}

@Composable
private fun NightsStep(state: AppUiState, companion: CompanionState, computer: String, busy: Boolean, actions: SetupActions) {
    val context = LocalContext.current
    val nights = state.sleepEpisodes
    val forecast = companion.projection?.takeIf { it.status == "estimated" && it.freshness != "withheld" }?.forecasts.orEmpty().map { it.sleep }
    val sources = remember(nights.size) {
        nights.map { it.source.provenance.sourceId }.distinct().take(3).mapNotNull { appName(context, it) }.distinct()
    }
    SetupPage(foot = { PrimaryButton("Done", actions.done, Modifier.fillMaxWidth()) }) {
        SetupTitle(countWords(nights.size, "night") + if (forecast.isNotEmpty()) ", and a forecast" else "")
        NightsFigure(nights.take(31).map { TimeWindow(it.start, it.end) }, forecast.take(3), state.settings.use24HourTime)
        SetupText(
            listOfNotNull(
                "From " + sources.ifEmpty { listOf("Health Connect") }.let { if (it.size == 1) it[0] else it.dropLast(1).joinToString(", ") + " and " + it.last() } +
                    when {
                        computer.isEmpty() -> "."
                        busy -> ", and on their way to your computer."
                        else -> ", and on your computer already."
                    },
                "The faint ones are the forecast.".takeIf { forecast.isNotEmpty() },
                "The forecast comes after a week of nights.".takeIf { computer.isNotEmpty() && !busy && forecast.isEmpty() && nights.size < 7 },
            ).joinToString(" "),
            Muted,
        )
    }
}

/** The last nights, one line each, and the next few as the forecast has them. */
@Composable
private fun NightsFigure(nights: List<TimeWindow>, forecast: List<TimeWindow>, use24HourTime: Boolean) {
    val palette = LocalAlmanacPalette.current
    val zone = ZoneId.systemDefault()
    val rows = (nights.map { it to true } + forecast.map { it to false }).sortedBy { it.first.start }
    Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
        NightAxis(use24HourTime, Modifier.fillMaxWidth())
        Canvas(
            Modifier.fillMaxWidth().height((rows.size * 9).dp).semantics {
                contentDescription = "${countWords(nights.size, "night")}, from the earliest to the latest" +
                    if (forecast.isEmpty()) "" else ", and the next ${forecast.size} expected"
            },
        ) {
            val pitch = 9.dp.toPx()
            rows.forEachIndexed { index, (night, happened) ->
                val top = index * pitch
                drawLine(palette.divider, Offset(0f, top + pitch * 0.33f), Offset(size.width, top + pitch * 0.33f), 1.dp.toPx())
                nightPieces(night.start, night.end, zone).forEach { (from, to) ->
                    drawRect(
                        if (happened) palette.sleepBlue else palette.sleepForecast,
                        Offset(size.width * from / MINUTES_A_DAY, top), Size(size.width * (to - from) / MINUTES_A_DAY, pitch * 0.67f),
                    )
                }
            }
        }
    }
}

private const val MINUTES_A_DAY = 24 * 60

@Composable
private fun NoNightsStep(computer: String, busy: Boolean, actions: SetupActions) {
    val context = LocalContext.current
    val apps = remember { watchApps(context) }
    SetupPage(foot = {
        PrimaryButton(if (busy) "Looking…" else "Look again", actions.lookAgain, Modifier.fillMaxWidth(), enabled = !busy)
        QuietButton(if (computer.isEmpty()) "Go on without them" else "Record my nights by hand", actions.done, enabled = !busy)
    }) {
        SetupTitle("Health Connect has no nights yet")
        SetupText("Your watch's own app has to put them there. In its settings, look for Health Connect and turn on sleep.", Muted)
        Column {
            HorizontalDivider(color = Divider)
            apps.forEach { app ->
                Line(app.name, "On this phone") { SecondaryButton("Open", { runCatching { context.startActivity(app.open) } }) }
            }
            if (apps.isNotEmpty()) Line("Another app", "Look in its settings for Health Connect")
        }
        Text("Nights can take a few minutes to appear.", style = MaterialTheme.typography.bodySmall, color = Muted, fontWeight = FontWeight.Medium)
    }
}

internal fun countWords(count: Int, thing: String): String = if (count == 1) "1 $thing" else "$count ${thing}s"
