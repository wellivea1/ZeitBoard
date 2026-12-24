package org.non24.planner.ui

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Snackbar
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.disabled
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.navigation.NavGraph.Companion.findStartDestination
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import java.time.Duration
import java.time.Instant
import java.time.YearMonth
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.util.Locale
import org.non24.planner.R
import org.non24.planner.data.DurableLocalDataState
import org.non24.planner.data.ServerCertificate
import org.non24.planner.data.SyncState
import org.non24.planner.data.CompanionMedication
import org.non24.planner.data.CompanionState
import org.non24.planner.data.fixturePlans
import org.non24.planner.data.SleepReview
import org.non24.planner.data.SleepReviewState
import org.non24.planner.data.formatReviewInput
import org.non24.planner.data.recordedAway
import org.non24.planner.data.CompanionStatus
import org.non24.planner.data.SharedChoices
import org.non24.planner.data.StatusReporting
import org.non24.planner.data.SyncedSleep
import kotlinx.coroutines.delay
import org.non24.planner.domain.AcquisitionMethod
import org.non24.planner.domain.BackgroundReadState
import org.non24.planner.domain.DataMode
import org.non24.planner.domain.EffectiveSleepEpisode
import org.non24.planner.domain.EstimateSnapshot
import org.non24.planner.domain.HealthConnectAvailability
import org.non24.planner.domain.HealthPermissionState
import org.non24.planner.domain.MedicationEvent
import org.non24.planner.domain.TimeWindow
import org.non24.planner.domain.resolveTemporalZone

// The desktop's words where the content matches: Now is the dial, Plan the
// synced tasks, Log the sleep records and their corrections. The routes keep
// their old names; nothing outside the app links to them.
internal enum class Destination(
    val route: String,
    val label: String,
) {
    STATUS("status", "Now"),
    TASKS("tasks", "Plan"),
    CORRECT("correct", "Log"),
    MEDICATION("medication", "Doses"),
    SETTINGS("settings", "Settings"),
}

@Composable
fun Non24App(
    viewModel: AppViewModel,
    requiredHealthPermissions: Set<String>,
    onRequestHealthPermissions: (Set<String>) -> Unit,
    onOpenHealthConnectListing: () -> Unit,
    onRequestBackgroundPermission: () -> Unit,
    onEnableNotices: () -> Unit,
) {
    val uiState by viewModel.uiState.collectAsStateWithLifecycle()
    val companion by viewModel.companion.collectAsStateWithLifecycle()
    val sleepReview by viewModel.sleepReview.collectAsStateWithLifecycle()
    val syncBusy by viewModel.syncBusy.collectAsStateWithLifecycle()
    val syncStatus by viewModel.syncStatus.collectAsStateWithLifecycle()
    var now by remember { mutableStateOf(Instant.now()) }
    LaunchedEffect(Unit) { while (true) { now = Instant.now(); delay(30_000) } }
    val message by viewModel.message.collectAsStateWithLifecycle()
    val sleepMark by viewModel.sleepMark.collectAsStateWithLifecycle()
    val wakeQuestion by viewModel.wakeQuestion.collectAsStateWithLifecycle()
    val medicationSaveState by viewModel.medicationSaveState.collectAsStateWithLifecycle()
    val navController = rememberNavController()
    val backStackEntry by navController.currentBackStackEntryAsState()
    val currentRoute = backStackEntry?.destination?.route ?: Destination.STATUS.route
    val snackbarHostState = remember { SnackbarHostState() }

    val goTo = { destination: Destination ->
        navController.navigate(destination.route) {
            popUpTo(navController.graph.findStartDestination().id) {
                saveState = true
            }
            launchSingleTop = true
            restoreState = true
        }
    }

    LifecycleResumeEffect(viewModel) {
        viewModel.onForeground()
        onPauseOrDispose { viewModel.onBackground() }
    }

    LaunchedEffect(message) {
        message?.let {
            snackbarHostState.showSnackbar(it)
            viewModel.clearMessage()
        }
    }

    Non24Theme {
        Scaffold(
            containerColor = MaterialTheme.colorScheme.background,
            topBar = {
                Column {
                    BrandBar(now)
                    if (uiState.settings.dataMode == DataMode.FIXTURE) {
                        FixtureBanner()
                    }
                }
            },
            snackbarHost = {
                SnackbarHost(snackbarHostState) { data ->
                    Snackbar(
                        snackbarData = data,
                        containerColor = Ink,
                        contentColor = Paper,
                        shape = MaterialTheme.shapes.medium,
                    )
                }
            },
            bottomBar = {
                DestinationBar(
                    currentRoute = currentRoute,
                    onDestinationSelected = goTo,
                )
            },
        ) { padding ->
            NavHost(
                navController = navController,
                startDestination = Destination.STATUS.route,
                modifier = Modifier.padding(padding),
            ) {
                composable(Destination.STATUS.route) {
                    StatusScreen(
                        state = if (uiState.settings.dataMode == DataMode.FIXTURE) uiState else
                            uiState.copy(estimate = companion.projection?.estimate(now)),
                        companion = companion,
                        connected = syncStatus.state != SyncState.OFF,
                        now = now,
                        onRetryLocalData = viewModel::retryLocalData,
                        onUseHealthConnect = { viewModel.setDataMode(DataMode.HEALTH_CONNECT) },
                        onRequestPermission = { onRequestHealthPermissions(requiredHealthPermissions) },
                        onRefreshHealth = viewModel::refreshHealthConnect,
                        onOpenHealthConnectListing = onOpenHealthConnectListing,
                        onReportStatus = viewModel::reportStatus,
                        onShareStatus = viewModel::setShareReportedStatus,
                        onFollowSleepTaps = viewModel::setFollowSleepTaps,
                        onOpenLog = { goTo(Destination.CORRECT) },
                    ) {
                        SleepTapsPanel(
                            mark = sleepMark,
                            question = wakeQuestion,
                            latest = companion.tappedSleeps.firstOrNull(),
                            zone = ZoneId.systemDefault(),
                            use24HourTime = uiState.settings.use24HourTime,
                            onSleep = viewModel::goingToSleep,
                            onStillUp = viewModel::stillUp,
                            onWake = viewModel::wokeUp,
                            onRecord = viewModel::recordSleep,
                            onDismiss = viewModel::dismissWakeQuestion,
                        )
                    }
                }
                composable(Destination.CORRECT.route) {
                    if (uiState.settings.dataMode != DataMode.FIXTURE && syncStatus.state != SyncState.OFF) {
                        ServerSleepReviewScreen(companion, sleepReview, syncBusy, uiState.settings.use24HourTime, viewModel::loadSleepReview, viewModel::saveServerSleepCorrection, viewModel::uploadNow)
                    } else CorrectionScreen(
                        state = uiState,
                        onRetryLocalData = viewModel::retryLocalData,
                        onSave = viewModel::saveLocalSleepCorrection,
                    )
                }
                composable(Destination.MEDICATION.route) {
                    MedicationScreen(
                        state = uiState,
                        medications = companion.medications,
                        saveState = medicationSaveState,
                        onRetryLocalData = viewModel::retryLocalData,
                        onLogDose = viewModel::logDose,
                        onSave = viewModel::addMedicationEvent,
                        onSaveResultConsumed = viewModel::consumeMedicationSaveResult,
                    )
                }
                composable(Destination.TASKS.route) {
                    TaskListScreen(
                        companion = companion,
                        state = uiState,
                        connected = syncStatus.state != SyncState.OFF,
                        syncing = syncStatus.state == SyncState.SYNCING,
                        onSync = viewModel::uploadNow,
                        onDone = viewModel::setTaskDone,
                    )
                }
                composable(Destination.SETTINGS.route) {
                    SettingsScreen(
                        state = uiState,
                        viewModel = viewModel,
                        onRequestBackgroundPermission = onRequestBackgroundPermission,
                        onEnableNotices = onEnableNotices,
                        onDataModeChanged = viewModel::setDataMode,
                        onClockChanged = viewModel::setClock,
                    )
                }
            }
        }
    }
}

@Composable
private fun StatusScreen(
    state: AppUiState,
    companion: CompanionState,
    connected: Boolean,
    now: Instant,
    onRetryLocalData: () -> Unit,
    onUseHealthConnect: () -> Unit,
    onRequestPermission: () -> Unit,
    onRefreshHealth: () -> Unit,
    onOpenHealthConnectListing: () -> Unit,
    onReportStatus: (String, Int) -> Unit,
    onShareStatus: (Boolean) -> Unit,
    onFollowSleepTaps: (Boolean) -> Unit,
    onOpenLog: () -> Unit,
    sleepTaps: @Composable () -> Unit,
) {
    ScreenColumn {
        DurableLocalDataNotice(state.localDataState, onRetryLocalData)

        if (state.settings.dataMode != DataMode.FIXTURE) {
            companion.error?.let { InfoStrip(it) }
            companion.projection?.let { projection ->
                if (projection.containsSyntheticData) InfoStrip("Some of the sleep on your server is made up for testing, so this forecast is only a sample.")
            }
        }

        if (state.localDataState != DurableLocalDataState.Loading) {
            NowDial(state = state, companion = companion, connected = connected, now = now)

            // Both need the owner's server to go anywhere, so they are offered
            // once the phone is connected: recording sleep (ADR-0080), and what
            // the owner says about now (ADR-0070).
            val synced = connected && state.settings.dataMode != DataMode.FIXTURE
            if (synced) sleepTaps()
            Column(Modifier.fillMaxWidth()) {
                if (synced) {
                    // The screen's clock ticks every half minute. A report made
                    // since the last tick is dated after it, and would wait for the
                    // next one to appear, so it is read against the clock itself.
                    val moment = Instant.now().let { if (it.isAfter(now)) it else now }
                    val status = companion.reportedStatus?.takeIf { it.standsAt(moment) }
                    ReportedStatusRow(
                        status = status,
                        share = status?.shared ?: state.settings.shareReportedStatus,
                        follow = state.settings.followSleepTaps,
                        use24HourTime = state.settings.use24HourTime,
                        onReport = onReportStatus,
                        onShare = onShareStatus,
                        onFollow = onFollowSleepTaps,
                    )
                }
                LatestSleepRow(state, companion, now, onOpenLog)
                HealthConnectRow(
                    state = state,
                    onUseHealthConnect = onUseHealthConnect,
                    onRequestPermission = onRequestPermission,
                    onRefreshHealth = onRefreshHealth,
                    onOpenHealthConnectListing = onOpenHealthConnectListing,
                )
                HorizontalDivider(color = Divider)
            }
            DialKey(state = state, companion = companion, now = now)
        }
    }
}

/**
 * What the owner says about now (ADR-0070), on one line that opens the three
 * things they can say. It stands until the time shown or until cleared, and it
 * records no sleep: the buttons above do that. Whether links may show it is the
 * switch beneath, off unless the owner turns it on. While one stands, a length
 * or the switch changes that one there and then.
 */
@Composable
private fun ReportedStatusRow(
    status: CompanionStatus?,
    share: Boolean,
    follow: Boolean,
    use24HourTime: Boolean,
    onReport: (String, Int) -> Unit,
    onShare: (Boolean) -> Unit,
    onFollow: (Boolean) -> Unit,
) {
    val zone = ZoneId.systemDefault()
    var open by rememberSaveable { mutableStateOf(false) }
    // How long the next report stands. It is for that one report, and goes
    // back to the usual length once it is made.
    var next by remember { mutableIntStateOf(0) }
    val report = { value: String ->
        onReport(value, if (status == null) next else 0)
        next = 0
        open = false
    }
    DetailRow(
        title = "Status",
        value = status?.let { standing ->
            StatusReporting.words(standing.status) + standing.expiresAt?.let { ", until " + clock(it.atZone(zone), use24HourTime) }.orEmpty()
        } ?: "Not set",
        note = status?.let {
            listOfNotNull(
                "Your share links may show it.".takeIf { _ -> it.shared },
                "It has not reached your server yet.".takeIf { _ -> it.pending },
            ).joinToString(" ").ifBlank { null }
        },
        open = open,
        onClick = { open = !open },
    ) {
        Column(Modifier.fillMaxWidth()) {
            listOf(StatusReporting.AWAKE, StatusReporting.TRYING_TO_SLEEP, StatusReporting.DO_NOT_DISTURB).forEach { value ->
                val standing = status?.status == value
                Text(
                    (if (standing) "● " else "") + StatusReporting.words(value),
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable(role = Role.Button) { report(value) }
                        .semantics { contentDescription = StatusReporting.words(value) + if (standing) ", set now" else "" }
                        .heightIn(min = 48.dp)
                        .wrapContentHeight(),
                    style = MaterialTheme.typography.titleMedium,
                    color = Ink,
                )
                HorizontalDivider(color = Divider)
            }
        }
        if (status != null) SecondaryButton("Clear my status", { report(StatusReporting.CLEARED) }, modifier = Modifier.fillMaxWidth())
        Text("Lasts", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        // Whole choices move to the next line where one line does not hold them.
        FlowRow(Modifier.fillMaxWidth().selectableGroup(), horizontalArrangement = Arrangement.spacedBy(18.dp)) {
            StatusReporting.LIFETIME_CHOICES.forEach { choice ->
                val words = StatusReporting.lifetimeWords(choice)
                val chosen = status == null && next == choice
                Text(
                    (if (chosen) "● " else "○ ") + words,
                    softWrap = false,
                    modifier = Modifier
                        .selectable(chosen, role = Role.RadioButton) { if (status == null) next = choice else onReport(status.status, choice) }
                        .semantics { contentDescription = when (choice) { 0 -> "The usual length"; 60 -> "1 hour"; else -> "${choice / 60} hours" } }
                        .padding(vertical = 12.dp),
                )
            }
        }
        SwitchRow(
            "Let my share links show it",
            checked = share,
            onCheckedChange = onShare,
            titleStyle = LocalTextStyle.current,
        )
        SwitchRow(
            "Set it with the sleep buttons too",
            checked = follow,
            onCheckedChange = onFollow,
            titleStyle = LocalTextStyle.current,
        )
    }
}

/** The newest night, on a line that leads to the log, where it can be corrected. */
@Composable
private fun LatestSleepRow(state: AppUiState, companion: CompanionState, now: Instant, onOpenLog: () -> Unit) {
    val use24 = state.settings.use24HourTime
    val synced = companion.projection?.sleep?.firstOrNull().takeIf { state.settings.dataMode != DataMode.FIXTURE }
    val local = state.latestSleepEpisode
    val value = when {
        synced != null -> latestNightWords(synced.start, synced.end, ZoneId.of(synced.zoneId), now, use24) + if (synced.corrected) ", corrected" else ""
        local != null -> latestNightWords(local.start, local.end, resolveTemporalZone(local.ianaTimeZoneId, local.startZoneOffset), now, use24) +
            if (local.appliedCorrection != null) ", corrected" else ""
        state.localDataState == DurableLocalDataState.Ready -> "None yet"
        else -> return
    }
    val changed = synced == null && state.correctionReviews.any { it.currentEpisodeId == local?.source?.id }
    val zoneUnsaid = synced == null && local != null && local.ianaTimeZoneId == null &&
        (local.startZoneOffset == null || local.endZoneOffset == null)
    DetailRow(
        title = "Latest sleep",
        value = value,
        note = listOfNotNull(
            "Health Connect changed this night after you corrected it.".takeIf { changed },
            "Health Connect did not say which time zone this was in, so it is shown in this phone's.".takeIf { zoneUnsaid },
        ).joinToString(" ").ifBlank { null },
        onClick = onOpenLog,
    )
}

/**
 * The dial, the sentence under it, and why it can or cannot be trusted. The
 * forecast comes from the server when there is one and from this device's
 * estimate otherwise; a withheld forecast draws no bands, as on the desktop.
 */
@Composable
private fun NowDial(state: AppUiState, companion: CompanionState, connected: Boolean, now: Instant) {
    val zone = ZoneId.systemDefault()
    val use24 = state.settings.use24HourTime
    val fixture = state.settings.dataMode == DataMode.FIXTURE
    val projection = if (fixture) null else companion.projection
    val withheld = projection != null && (projection.status != "estimated" || projection.freshness == "withheld")
    val forecasts = when {
        withheld -> emptyList()
        projection != null -> projection.forecasts.map { ForecastPair(it.sleep, it.waking) }
        else -> state.estimate?.let { snapshotPairs(it.predictedSleepWindow, it.predictedWakingWindow) }.orEmpty()
    }
    // The dial draws 24 hours; the sentence reads further, so a waking band
    // that runs past the dial's edge is given whole rather than cut at it.
    val wakingUntil = projection?.wakingUntil.takeUnless { withheld }
    val segments = dialSegments(forecasts, now, now.plus(Duration.ofHours(24)), wakingUntil)
    val ahead = sleepAhead(dialSegments(forecasts, now, now.plus(Duration.ofHours(48)), wakingUntil))
    // Accepted times from the desktop (ADR-0047); sample data brings its own.
    val plans = dialPlans(if (fixture) fixturePlans(now) else companion.plans, now, now.plus(Duration.ofHours(24)))
    val clock = DateTimeFormatter.ofPattern(if (use24) "HH:mm" else "h:mm a", LocalConfiguration.current.locales[0]).withZone(zone)
    val recorded = (projection?.sleep?.map { TimeWindow(it.start, it.end) }).takeUnless { it.isNullOrEmpty() }
        ?: state.sleepEpisodes.map { TimeWindow(it.start, it.end) }
    // A sleep just recorded here is drawn at once, before the server has it.
    val nights = (companion.tappedSleeps.takeUnless { fixture }.orEmpty().filterNot { it.nap }.map { TimeWindow(it.start, it.end) } + recorded)
        .filter { !it.end.isAfter(now) }.sortedByDescending { it.start }.take(7)
    val current = when {
        projection != null -> projection.freshness == "current" && projection.isCurrentSnapshot(now)
        else -> nights.firstOrNull()?.let { Duration.between(it.end, now) < Duration.ofHours(20) } ?: false
    }
    val reading = dialCenter(nights.firstOrNull()?.end, now, zone, use24, current)
    val lead = leadParts(ahead, now, zone, use24)

    Column(
        modifier = Modifier.fillMaxWidth(),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        RhythmDial(
            segments = segments,
            nights = nights,
            plans = plans,
            now = now,
            zone = zone,
            use24HourTime = use24,
            reading = reading,
            // The forecast's sentence is not repeated here: TalkBack reads it
            // next, from the line under the dial.
            description = listOf(
                "The next 24 hours and the last ${nights.size} recorded nights.",
                "${reading.kicker.lowercase(Locale.ROOT).replaceFirstChar { it.uppercase() }} ${reading.figure}, ${reading.detail}.",
                if (plans.isEmpty()) "" else "Plans: " + plans.joinToString("; ") {
                    "${it.title}, ${clock.format(it.start)} to ${clock.format(it.end)}"
                } + ".",
            ).filter { it.isNotBlank() }.joinToString(" "),
            modifier = Modifier.padding(top = 4.dp),
        )
        val qualification = when {
            projection == null && forecasts.isEmpty() ->
                if (connected) "There is no forecast here yet. It arrives with the next sync."
                else "The forecast is worked out on your own server. Connect this phone to it in Settings to see it here."
            projection?.status == "refused" -> projection.refusal ?: "There is no forecast just now."
            projection != null && !projection.isCurrentSnapshot(now) ->
                "This forecast is from " + dayClock(projection.generatedAt.atZone(zone), use24) + " and may be out of date. Sync to get the latest."
            projection != null && projection.freshness != "current" -> projection.freshnessExplanation
            else -> projection?.note
        }
        if (lead.isNotEmpty()) {
            Text(
                buildAnnotatedString {
                    lead.forEach { part ->
                        if (part.strong) withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(part.text) }
                        else append(part.text)
                    }
                },
                modifier = Modifier.fillMaxWidth(),
                style = MaterialTheme.typography.headlineSmall,
                color = Ink,
            )
        }
        qualification?.let {
            Text(
                it,
                modifier = Modifier.fillMaxWidth(),
                style = MaterialTheme.typography.bodyMedium.copy(fontFamily = ReadingSerif, fontStyle = FontStyle.Italic),
                color = Muted,
            )
        }
    }
}

/** What the dial's colours mean and how fresh the forecast is, at the foot of the page. */
@Composable
private fun DialKey(state: AppUiState, companion: CompanionState, now: Instant) {
    val fixture = state.settings.dataMode == DataMode.FIXTURE
    val projection = if (fixture) null else companion.projection
    val withheld = projection != null && (projection.status != "estimated" || projection.freshness == "withheld")
    val plans = dialPlans(if (fixture) fixturePlans(now) else companion.plans, now, now.plus(Duration.ofHours(24)))
    DialLegend(showPlans = plans.isNotEmpty())
    val estimate = state.estimate
    if (estimate != null && !withheld) {
        Text(
            forecastWords(estimate, now, ZoneId.systemDefault(), state.settings.use24HourTime),
            modifier = Modifier.fillMaxWidth(),
            style = MaterialTheme.typography.bodySmall,
            color = Muted,
        )
    }
}

/**
 * "Updated today at 11:03 AM.": how fresh the forecast is. Its confidence level
 * is not said, as on the computer's Home: on real records it did not tell better
 * forecasts from worse ones (ADR-0022). The ranges above say how sure it is.
 */
private fun forecastWords(estimate: EstimateSnapshot, now: Instant, zone: ZoneId, use24HourTime: Boolean): String =
    if (estimate.provenance.acquisitionMethod == AcquisitionMethod.FIXTURE) "A sample forecast."
    else "Updated " + dayAgo(estimate.createdAt, now, zone) + " at " + clock(estimate.createdAt.atZone(zone), use24HourTime) + "."

@Composable
private fun DialLegend(showPlans: Boolean) {
    val palette = LocalAlmanacPalette.current
    // One stop for TalkBack rather than one for each colour.
    val keys = listOfNotNull("Likely asleep", "Could go either way", "Plans".takeIf { showPlans }, "Now")
    // At large text the row runs out, and a key moves down whole rather than
    // breaking inside its word.
    FlowRow(
        modifier = Modifier.fillMaxWidth().clearAndSetSemantics { contentDescription = "Key: " + keys.joinToString(", ") },
        horizontalArrangement = Arrangement.spacedBy(14.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        LegendKey("Likely asleep") { drawRect(palette.sleepForecast) }
        LegendKey("Could go either way") {
            val step = 3.dp.toPx()
            var x = -size.height
            while (x < size.width) {
                drawLine(palette.uncertainFill, Offset(x, size.height), Offset(x + size.height, 0f), 1.2.dp.toPx())
                x += step
            }
        }
        if (showPlans) LegendKey("Plans") { drawRect(palette.ink, topLeft = Offset(0f, size.height / 2f - 2.dp.toPx()), size = Size(size.width, 4.dp.toPx())) }
        LegendKey("Now") { drawRect(palette.accent, topLeft = Offset(0f, size.height / 2f - 1.dp.toPx()), size = Size(size.width, 2.dp.toPx())) }
    }
}

@Composable
private fun LegendKey(label: String, swatch: DrawScope.() -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        Canvas(modifier = Modifier.width(14.dp).height(9.dp).clipToBounds(), onDraw = swatch)
        Text(label, style = MaterialTheme.typography.bodySmall, color = Muted)
    }
}

/** Whether sleep is being read from the watch, on a line that opens what can be done about it. */
@Composable
private fun HealthConnectRow(
    state: AppUiState,
    onUseHealthConnect: () -> Unit,
    onRequestPermission: () -> Unit,
    onRefreshHealth: () -> Unit,
    onOpenHealthConnectListing: () -> Unit,
) {
    val granted = state.healthPermissionState == HealthPermissionState.GRANTED
    val reading = state.healthAvailability == HealthConnectAvailability.AVAILABLE && granted &&
        state.settings.dataMode == DataMode.HEALTH_CONNECT && state.healthRefreshError == null
    // Open until it reads by itself, so what is left to do is in sight.
    var open by rememberSaveable(reading) { mutableStateOf(!reading) }
    DetailRow(
        title = "Health Connect",
        value = when (state.healthAvailability) {
            HealthConnectAvailability.AVAILABLE -> if (granted) "Reading your sleep" else "Ready to read your sleep"
            HealthConnectAvailability.UPDATE_REQUIRED -> "Needs an update"
            HealthConnectAvailability.UNAVAILABLE -> "Not on this phone"
        },
        open = open,
        onClick = { open = !open },
    ) {
        // Said until it is allowed, which is when it matters.
        if (!granted) Text(
            "It reads sleep from your watch or sleep app, and nothing else.",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        state.healthRefreshError?.let { error ->
            Text(
                error,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
            )
        }
        when (state.healthAvailability) {
            HealthConnectAvailability.AVAILABLE -> {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    if (state.settings.dataMode != DataMode.HEALTH_CONNECT) {
                        SecondaryButton(
                            text = "Use my own sleep",
                            onClick = onUseHealthConnect,
                            modifier = Modifier.weight(1f),
                        )
                    }
                    if (!granted) {
                        PrimaryButton(
                            text = "Allow reading sleep",
                            onClick = onRequestPermission,
                            modifier = Modifier.weight(1f),
                        )
                    } else {
                        PrimaryButton(
                            text = "Read sleep now",
                            onClick = onRefreshHealth,
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
            }
            HealthConnectAvailability.UPDATE_REQUIRED -> {
                PrimaryButton(
                    text = "Update Health Connect",
                    onClick = onOpenHealthConnectListing,
                    modifier = Modifier.widthIn(min = 176.dp),
                )
            }
            HealthConnectAvailability.UNAVAILABLE -> Unit
        }
    }
}

/** The nights by month, one line each, with a bar for when it fell. A night opens under its own line. */
@Composable
private fun ServerSleepReviewScreen(
    companion: CompanionState, state: SleepReviewState, busy: Boolean, use24HourTime: Boolean,
    onReview: (String) -> Unit, onSave: (SleepReview, String, String, String, Boolean) -> Unit, onSync: () -> Unit,
) {
    var visibleCount by rememberSaveable { mutableIntStateOf(15) }
    var openId by rememberSaveable { mutableStateOf(state.selectedId) }
    val locale = LocalConfiguration.current.locales[0]
    val months = companion.sleepSources.take(visibleCount)
        .groupBy { YearMonth.from(it.start.atZone(ZoneId.of(it.zoneId))) }
    ScreenColumn {
        state.error?.let { InfoStrip(it) }
        if (state.pending) {
            InfoStrip("Your change is saved on this phone. Sync before you change this night again.")
            SecondaryButton("Sync now", onSync, enabled = !busy)
        }
        if (months.isEmpty()) {
            ScreenHeader("Log")
            InfoStrip("No nights here yet.")
        }
        months.entries.forEachIndexed { index, (month, nights) ->
            Column(modifier = Modifier.fillMaxWidth()) {
                ScreenHeader(monthName(month, YearMonth.now(), locale))
                if (index == 0) {
                    Row(Modifier.fillMaxWidth().padding(top = 6.dp, bottom = 5.dp), horizontalArrangement = Arrangement.End) {
                        NightAxis(use24HourTime, if (largeText()) Modifier.fillMaxWidth() else Modifier.width(NIGHT_BAR))
                    }
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outline)
                nights.forEach { source ->
                    val open = source.id == openId
                    NightRow(source, use24HourTime, open = open, enabled = !busy) {
                        openId = if (open) null else source.id
                        if (!open) onReview(source.id)
                    }
                    if (open) NightEditor(state, busy, use24HourTime, onSave) { onReview(source.id) }
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                }
            }
        }
        if (visibleCount < companion.sleepSources.size) SecondaryButton("Show more nights", { visibleCount += 15 })
        if (companion.totalSleepSourceCount > companion.sleepSources.size) InfoStrip("Showing the latest ${companion.sleepSources.size} of ${companion.totalSleepSourceCount} nights. Older ones are on your computer.")
        if (!state.pending) SecondaryButton("Sync now", onSync, enabled = !busy)
    }
}

/** What can be changed about the night that is open. */
@Composable
private fun NightEditor(
    state: SleepReviewState, busy: Boolean, use24HourTime: Boolean,
    onSave: (SleepReview, String, String, String, Boolean) -> Unit, onReload: () -> Unit,
) {
    val review = state.context
    var start by remember(review) { mutableStateOf(review?.let { formatReviewInput(it.effective.start, it.effective.zoneId) }.orEmpty()) }
    var end by remember(review) { mutableStateOf(review?.let { formatReviewInput(it.effective.end, it.effective.zoneId) }.orEmpty()) }
    var classification by remember(review) { mutableStateOf(review?.classification ?: "principal") }
    var excluded by remember(review) { mutableStateOf(review?.excluded ?: false) }
    Column(Modifier.fillMaxWidth().padding(top = 4.dp, bottom = 18.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        if (state.loading) Text("Opening this night…", style = MaterialTheme.typography.bodyMedium, color = Muted)
        if (state.stale) InfoStrip("This night changed somewhere else while you had it open. What you set is still here; reloading replaces it.")
        if (review != null) {
            // Said where it differs from what is set below, and where the clock is not this phone's.
            listOfNotNull(
                "As recorded: ${nightWords(review.source.start, review.source.end, review.source.zoneId, use24HourTime)}."
                    .takeIf { review.source.start != review.effective.start || review.source.end != review.effective.end },
                "In ${zoneWords(review.effective.zoneId)}.".takeIf { review.effective.zoneId != ZoneId.systemDefault().id },
            ).joinToString(" ").ifBlank { null }?.let {
                Text(it, style = MaterialTheme.typography.bodySmall, color = Muted)
            }
            // A night away is drawn on the home clock like any other (ADR-0073).
            recordedAway(review.sourceOffset, review.source.start, review.source.end, ZoneId.of(review.source.zoneId))?.let {
                Text(it, style = MaterialTheme.typography.bodySmall)
            }
            if (review.needsReview) InfoStrip("This night has changes that disagree. Forecasts wait until you choose the times to keep and save them.")
            // Kept and left out, unless the owner's own correction stands on it (ADR-0072).
            if (review.removedAtSource && !review.needsReview) InfoStrip(
                if (review.excluded) "Health Connect no longer has this night, so the forecast leaves it out. Turn off Leave out of the forecast and save to count it again."
                else "Health Connect no longer has this night. It still counts, because your correction stands.",
            )
            review.edits.forEachIndexed { index, edit ->
                val values = buildList {
                    edit.start?.let { add("Fell asleep: ${timeWords(it, review.source.zoneId, use24HourTime)}") }
                    edit.end?.let { add("Woke up: ${timeWords(it, review.source.zoneId, use24HourTime)}") }
                    edit.classification?.let { add("Kind: " + sleepKind(it)) }
                    edit.excluded?.let { add(if (it) "Left out of the forecast" else "Counted in the forecast") }
                }
                Text("Change ${index + 1}, made ${timeWords(edit.createdAt, review.source.zoneId, use24HourTime)}\n${values.joinToString("\n")}", style = MaterialTheme.typography.bodySmall)
                SecondaryButton("Use change ${index + 1}", {
                    start = formatReviewInput(edit.start ?: review.source.start, review.source.zoneId)
                    end = formatReviewInput(edit.end ?: review.source.end, review.source.zoneId)
                    classification = edit.classification ?: review.classification
                    excluded = edit.excluded ?: review.excluded
                }, enabled = !busy && !state.stale)
            }
            val reviewZone = ZoneId.of(review.effective.zoneId)
            SleepTimeField("Fell asleep", start, reviewZone, use24HourTime, { start = it }, enabled = !busy && !state.stale)
            SleepTimeField("Woke up", end, reviewZone, use24HourTime, { end = it }, enabled = !busy && !state.stale)
            Row(Modifier.fillMaxWidth().selectableGroup()) {
                listOf("principal", "nap", "unknown").forEach { value ->
                    Text((if (classification == value) "● " else "○ ") + sleepKind(value),
                        modifier = Modifier.weight(1f).selectable(classification == value, role = Role.RadioButton) { classification = value }.padding(vertical = 12.dp))
                }
            }
            SwitchRow("Leave out of the forecast", excluded, { excluded = it }, titleStyle = LocalTextStyle.current)
            PrimaryButton(if (review.needsReview) "Save the times to keep" else "Save correction", { onSave(review, start, end, classification, excluded) }, enabled = !busy && !state.loading && !state.stale && !state.pending)
        }
        if (!state.loading && !state.pending && (review == null || state.stale)) {
            SecondaryButton(if (review == null) "Open this night again" else "Reload this night (drops your changes)", onReload, enabled = !busy)
        }
    }
}

private val NIGHT_BAR = 126.dp

/**
 * One night on a line: its day, its hours, and a bar for where they fall on the
 * clock. The whole line opens it. Where text is large the bar goes underneath.
 */
@Composable
private fun NightRow(source: SyncedSleep, use24HourTime: Boolean, open: Boolean, enabled: Boolean, onClick: () -> Unit) {
    val zone = ZoneId.of(source.zoneId)
    val locale = LocalConfiguration.current.locales[0]
    val hours = clockRange(source.start, source.end, zone, use24HourTime)
    // A night the owner corrected counts on their word, removed or not (ADR-0072).
    val about = listOfNotNull(
        "nap".takeIf { source.nap },
        "corrected".takeIf { source.corrected },
        "gone from Health Connect".takeIf { source.removed && !source.corrected },
    )
    val large = largeText()
    val bar: @Composable (Modifier) -> Unit = { NightBar(source.start, source.end, zone, filled = !source.removed || source.corrected, modifier = it) }
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(enabled = enabled, role = Role.Button, onClickLabel = if (open) "Close this night" else "Open this night", onClick = onClick)
            .clearAndSetSemantics {
                contentDescription = (listOf(nightWords(source.start, source.end, source.zoneId, use24HourTime)) + about + listOfNotNull("open".takeIf { open })).joinToString(", ")
                role = Role.Button
                if (!enabled) disabled()
                onClick(if (open) "Close this night" else "Open this night") { onClick(); true }
            },
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Text(
                DateTimeFormatter.ofPattern("EEE d", locale).format(source.start.atZone(zone)),
                modifier = if (large) Modifier else Modifier.width(62.dp),
                style = MaterialTheme.typography.titleMedium,
                color = if (enabled) Ink else Muted,
                fontWeight = if (open) FontWeight.SemiBold else null,
            )
            Text(
                (listOf(hours) + about).joinToString(" · "),
                modifier = Modifier.weight(1f),
                style = MaterialTheme.typography.bodyMedium,
                color = Muted,
            )
            if (!large) bar(Modifier.width(NIGHT_BAR))
        }
        if (large) bar(Modifier.fillMaxWidth().padding(bottom = 12.dp))
    }
}

@Composable
private fun CorrectionScreen(
    state: AppUiState,
    onRetryLocalData: () -> Unit,
    onSave: (EffectiveSleepEpisode, String, String) -> Unit,
) {
    val canDisplaySnapshot = state.localDataState != DurableLocalDataState.Loading
    var selected by remember(state.settings.dataMode) { mutableStateOf(state.latestSleepEpisode) }
    LaunchedEffect(state.latestSleepEpisode) {
        if (selected == null || state.latestSleepEpisode == null) selected = state.latestSleepEpisode
    }
    val latest = selected
    val stale = latest != state.latestSleepEpisode
    val canSave = state.localDataState == DurableLocalDataState.Ready && !stale
    val startZone = resolveTemporalZone(latest?.ianaTimeZoneId, latest?.startZoneOffset)
    val endZone = resolveTemporalZone(latest?.ianaTimeZoneId, latest?.endZoneOffset)
    val usesDeviceZoneFallback = latest != null && latest.ianaTimeZoneId == null &&
        (latest.startZoneOffset == null || latest.endZoneOffset == null)
    val endpointZoneLabel = if (startZone == endZone) {
        zoneWords(startZone.id)
    } else {
        "${zoneWords(startZone.id)}, then ${zoneWords(endZone.id)}"
    }
    val zoneLabel = if (usesDeviceZoneFallback) "This phone's time" else endpointZoneLabel

    var startText by remember(latest?.source?.id, latest?.start, startZone) {
        mutableStateOf(latest?.start?.let { formatReviewInput(it, startZone.id) }.orEmpty())
    }
    var endText by remember(latest?.source?.id, latest?.end, endZone) {
        mutableStateOf(latest?.end?.let { formatReviewInput(it, endZone.id) }.orEmpty())
    }

    ScreenColumn {
        ScreenHeader("Correct sleep")
        DurableLocalDataNotice(state.localDataState, onRetryLocalData)
        if (stale) {
            InfoStrip("This night changed while you had it open. What you set is still here; reloading replaces it.")
            SecondaryButton("Reload this night (drops your changes)", { selected = state.latestSleepEpisode })
        }

        if (canDisplaySnapshot && latest == null && canSave) {
            RuledSection {
                Text("No sleep recorded yet.", style = MaterialTheme.typography.bodyMedium)
            }
        } else if (canDisplaySnapshot && latest != null) {
            RuledSection {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    Text("Your latest night", style = MaterialTheme.typography.titleMedium)
                    Text(
                        zoneLabel,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                SleepTimeField("Fell asleep", startText, startZone, state.settings.use24HourTime, { startText = it }, enabled = canSave)
                SleepTimeField("Woke up", endText, endZone, state.settings.use24HourTime, { endText = it }, enabled = canSave)
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End,
                ) {
                    PrimaryButton(
                        text = "Save correction",
                        onClick = { onSave(latest, startText, endText) },
                        enabled = canSave,
                        modifier = Modifier.widthIn(min = 150.dp),
                    )
                }
                latest.appliedCorrection?.let {
                    InlineStatus("You corrected this one.")
                }
            }
        }

        if (canDisplaySnapshot && state.correctionReviews.isNotEmpty()) {
            SectionHeading("Corrections to check")
            InfoStrip(
                "Health Connect changed these nights after you corrected them, so your corrections no longer apply.",
            )
            RuledSection {
                state.correctionReviews.take(5).forEachIndexed { index, review ->
                    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Text(
                            "You had set",
                            style = MaterialTheme.typography.titleSmall,
                        )
                        Text(
                            formatDisplay(
                                review.correction.correctedStart,
                                review.correction.ianaTimeZoneId,
                                review.correction.startZoneOffset,
                                state.settings.use24HourTime,
                            ) + " to " + formatDisplay(
                                review.correction.correctedEnd,
                                review.correction.ianaTimeZoneId,
                                review.correction.endZoneOffset,
                                state.settings.use24HourTime,
                            ),
                            style = MaterialTheme.typography.bodyMedium,
                        )
                        Text(
                            "Look at the night as it is now, and correct it again if it is still wrong.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    if (index < minOf(4, state.correctionReviews.lastIndex)) {
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    }
                }
                if (state.correctionReviews.size > 5) {
                    Text(
                        "And ${state.correctionReviews.size - 5} more.",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
    }
}

@Composable
private fun MedicationScreen(
    state: AppUiState,
    medications: List<CompanionMedication>,
    saveState: MedicationSaveState,
    onRetryLocalData: () -> Unit,
    onLogDose: (String, String) -> Unit,
    onSave: (String, String) -> Unit,
    onSaveResultConsumed: (Long) -> Unit,
) {
    val zone = ZoneId.systemDefault()
    var name by remember { mutableStateOf("") }
    var occurredAt by remember { mutableStateOf(formatForInput(Instant.now(), zone)) }
    val savePending = saveState is MedicationSaveState.Saving
    val canSave = state.localDataState == DurableLocalDataState.Ready && !savePending

    LaunchedEffect(saveState) {
        if (saveState is MedicationSaveState.Succeeded) {
            name = ""
            occurredAt = formatForInput(Instant.now(), zone)
            onSaveResultConsumed(saveState.requestId)
        }
    }

    ScreenColumn {
        ScreenHeader("Record a dose")
        DurableLocalDataNotice(state.localDataState, onRetryLocalData)

        if (medications.isNotEmpty()) {
            SyncedDoses(medications, state.settings.use24HourTime, onLogDose)
            SectionHeading("Something not on the list")
            Text(
                "Kept on this phone only",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        RuledSection {
            DenseTextField(
                value = name,
                onValueChange = { name = it },
                label = "What it was",
                placeholder = "Medication",
                imeAction = ImeAction.Done,
            )
            // The phone's own day and clock pickers, as on the correction
            // forms; this was the last time on the phone typed as text.
            SleepTimeField("When it happened", occurredAt, zone, state.settings.use24HourTime, { occurredAt = it }, enabled = !savePending)
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.End,
            ) {
                PrimaryButton(
                    text = if (savePending) "Saving…" else "Save",
                    onClick = { onSave(name, occurredAt) },
                    enabled = canSave,
                    modifier = Modifier.widthIn(min = 132.dp),
                )
            }
            when (saveState) {
                is MedicationSaveState.Failed -> InfoStrip(saveState.message)
                is MedicationSaveState.Saving,
                MedicationSaveState.Idle,
                is MedicationSaveState.Succeeded,
                -> Unit
            }
        }

        if (
            state.localDataState != DurableLocalDataState.Loading &&
            state.medicationEvents.isNotEmpty()
        ) {
            SectionHeading("Kept on this phone")
            RuledSection(verticalPadding = 0.dp, spacing = 0.dp) {
                state.medicationEvents.take(5).forEachIndexed { index, event ->
                    MedicationEventRow(event, state.settings.use24HourTime)
                    if (index < minOf(4, state.medicationEvents.lastIndex)) {
                        HorizontalDivider(
                            modifier = Modifier.padding(horizontal = 14.dp),
                            color = MaterialTheme.colorScheme.outlineVariant,
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun SettingsScreen(
    state: AppUiState,
    viewModel: AppViewModel,
    onRequestBackgroundPermission: () -> Unit,
    onEnableNotices: () -> Unit,
    onDataModeChanged: (DataMode) -> Unit,
    onClockChanged: (String) -> Unit,
) {
    ScreenColumn {
        ScreenHeader("Settings")

        SectionHeading("What to show")
        RuledSection {
            SegmentedDataMode(
                selected = state.settings.dataMode,
                healthConnectEnabled = true,
                onSelected = onDataModeChanged,
            )
        }

        BackendConnectionSection(viewModel, state, onRequestBackgroundPermission, onEnableNotices)

        SectionHeading("Display")
        RuledSection {
            Text("Clock", style = MaterialTheme.typography.titleMedium)
            Column(Modifier.fillMaxWidth().selectableGroup()) {
                listOf(
                    SharedChoices.CLOCK_SYSTEM to "As this phone is set",
                    SharedChoices.CLOCK_12 to "12-hour",
                    SharedChoices.CLOCK_24 to "24-hour",
                ).forEach { (clock, words) ->
                    val chosen = state.settings.clock == clock
                    Text(
                        (if (chosen) "● " else "○ ") + words,
                        modifier = Modifier
                            .fillMaxWidth()
                            .selectable(chosen, role = Role.RadioButton) { onClockChanged(clock) }
                            .padding(vertical = 12.dp),
                    )
                }
            }
        }

        SectionHeading("Privacy")
        RuledSection {
            PrivacyLine("What you record stays on this phone, and goes to your own server if you connect one.")
            PrivacyLine("No ads, no analytics and no tracking")
            PrivacyLine("ZeitBoard is not a medical device, and does not measure your body clock.")
        }
    }
}

/** What becomes of records still waiting to be sent, for a choice that drops them; empty when there are none. */
private fun unsentWords(count: Int, fate: String): String = when (count) {
    0 -> ""
    1 -> "1 thing you recorded here has not been sent yet. Sync first, or it " + (if (fate == "are lost") "is lost" else "is not passed on") + "."
    else -> "$count things you recorded here have not been sent yet. Sync first, or they $fate."
}

@Composable
private fun BackendConnectionSection(
    viewModel: AppViewModel,
    state: AppUiState,
    onRequestBackgroundPermission: () -> Unit,
    onEnableNotices: () -> Unit,
) {
    val status by viewModel.syncStatus.collectAsStateWithLifecycle()
    val busy by viewModel.syncBusy.collectAsStateWithLifecycle()
    val error by viewModel.syncError.collectAsStateWithLifecycle()
    val backgroundAccess by viewModel.backgroundReadState.collectAsStateWithLifecycle()
    val enrollmentRevision by viewModel.enrollmentRevision.collectAsStateWithLifecycle()
    val connected = status.state != SyncState.OFF
    var editing by remember { mutableStateOf(false) }
    var disconnecting by remember { mutableStateOf(false) }
    var address by remember { mutableStateOf("") }
    // Secrets deliberately use remember, never rememberSaveable or persistent UI state.
    var secret by remember { mutableStateOf("") }
    var homeZone by remember { mutableStateOf(ZoneId.systemDefault().id) }
    // The server's own certificate (ADR-0055): the kept one until the owner
    // chooses another or removes it.
    var certificate by remember { mutableStateOf<ServerCertificate?>(null) }
    var certificateChanged by remember { mutableStateOf(false) }
    var certificateError by remember { mutableStateOf<String?>(null) }
    val context = LocalContext.current
    val chooseCertificate = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        certificateError = null
        try {
            certificate = context.contentResolver.openInputStream(uri)?.use(ServerCertificate::read)
                ?: error("That file could not be opened.")
            certificateChanged = true
        } catch (error: Exception) {
            certificateError = error.message ?: "That file is not a certificate."
        }
    }

    LaunchedEffect(status.serverUrl) {
        if (address.isBlank()) address = status.serverUrl.orEmpty()
    }
    LaunchedEffect(status.serverCertificate) {
        if (!certificateChanged) certificate = status.serverCertificate
    }
    LaunchedEffect(enrollmentRevision) {
        if (enrollmentRevision > 0) {
            secret = ""
            editing = false
        }
    }

    SectionHeading("Your server")
    RuledSection {
        Text(
            when (status.state) {
                SyncState.OFF -> "Not connected"
                SyncState.READY -> "Connected"
                SyncState.QUEUED -> "Waiting to sync"
                SyncState.SYNCING -> "Syncing…"
                SyncState.SYNCED -> "Up to date"
                SyncState.ERROR -> "The last sync did not finish"
            },
            style = MaterialTheme.typography.titleMedium,
        )
        status.serverUrl?.let { Text(it, style = MaterialTheme.typography.bodySmall) }
        if (connected) {
            if (status.queuedCount > 0) DataRow("To send", status.queuedCount.toString())
            Text(
                status.lastSyncedAt?.let {
                    "Last sent to your server on " + dayClock(it.atZone(ZoneId.systemDefault()), state.settings.use24HourTime) + "."
                } ?: "This phone has sent nothing to your server yet.",
                style = MaterialTheme.typography.bodySmall,
            )
            val held = status.heldCount + status.heldLocalCorrectionCount
            if (held > 0) InfoStrip(
                (if (held == 1) "1 night stays" else "$held nights stay") + " on this phone, because Health Connect did not say which time zone " +
                    (if (held == 1) "it was" else "they were") + " in.",
            )
        }
        (error ?: status.lastError)?.let { InfoStrip(it) }
        if (!connected || editing) {
            Text(
                "What you record here goes to your server, with the sleep already on this phone. Your forecast, tasks and medications come back.",
                style = MaterialTheme.typography.bodySmall,
            )
            if (connected) InfoStrip(
                "The new server gets the sleep Health Connect has. " + unsentWords(status.queuedCount, "are not passed on"),
            )
            DenseTextField(address, { address = it }, "Server address", placeholder = "https://zeitboard.example", imeAction = ImeAction.Next)
            DenseTextField(secret, { secret = it }, "Enrollment secret", helper = "Made when you set up the server", imeAction = ImeAction.Next, secret = true)
            DenseTextField(homeZone, { homeZone = it }, "Home time zone", helper = "For example America/New_York", imeAction = ImeAction.Done)
            CertificateRow(
                certificate = certificate,
                error = certificateError,
                enabled = !busy,
                onChoose = { chooseCertificate.launch(arrayOf("*/*")) },
                onRemove = { certificate = null; certificateChanged = true },
            )
            PrimaryButton(
                text = if (busy) "Connecting…" else "Connect and sync",
                onClick = { viewModel.enrollBackend(address, secret, homeZone, certificate) },
                enabled = !busy && address.isNotBlank() && secret.isNotBlank() && homeZone.isNotBlank(),
                modifier = Modifier.fillMaxWidth(),
            )
            if (connected) SecondaryButton("Cancel", { editing = false; secret = "" }, enabled = !busy)
        } else {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                PrimaryButton("Sync now", viewModel::uploadNow, enabled = !busy && state.settings.dataMode == DataMode.HEALTH_CONNECT)
                SecondaryButton("Change server", { editing = true }, enabled = !busy)
            }
            if (disconnecting) {
                InfoStrip("The forecast, tasks and medications go from this phone, and it stops syncing. Your server keeps everything it has. " + unsentWords(status.queuedCount, "are lost"))
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    SecondaryButton("Disconnect", { viewModel.disableBackend(); disconnecting = false }, enabled = !busy)
                    SecondaryButton("Stay connected", { disconnecting = false }, enabled = !busy)
                }
            } else SecondaryButton("Disconnect…", { disconnecting = true }, enabled = !busy)
        }
    }

    if (connected) {
        SectionHeading("Staying up to date")
        RuledSection {
            SwitchRow(
                "Sync in the background",
                checked = state.settings.backgroundSyncEnabled,
                onCheckedChange = viewModel::setBackgroundSyncEnabled,
                enabled = !busy,
            )
            Text(
                "About every hour",
                style = MaterialTheme.typography.bodySmall,
            )
            if (state.settings.dataMode == DataMode.FIXTURE) InfoStrip("Paused while sample data is shown. Choose My data above.")
            Text(
                when (backgroundAccess) {
                    BackgroundReadState.GRANTED -> "ZeitBoard may read new sleep while it is closed."
                    BackgroundReadState.REQUIRED -> "To read new sleep while ZeitBoard is closed, it needs your permission."
                    BackgroundReadState.UNAVAILABLE -> "This phone's Health Connect can be read only while ZeitBoard is open."
                    BackgroundReadState.UNKNOWN -> "ZeitBoard could not tell whether it may read sleep while it is closed."
                },
                style = MaterialTheme.typography.bodySmall,
            )
            if (backgroundAccess == BackgroundReadState.REQUIRED) SecondaryButton(
                "Allow reading while closed", onRequestBackgroundPermission, enabled = !busy,
            )
        }

        SectionHeading("Time requests")
        RuledSection {
            SwitchRow(
                "Tell me when someone asks for a time",
                checked = state.settings.timeRequestNotices,
                onCheckedChange = { on -> if (on) onEnableNotices() else viewModel.setTimeRequestNotices(false) },
                enabled = !busy,
            )
            Text(
                "The notice says only that someone asked or wrote. You answer on your computer.",
                style = MaterialTheme.typography.bodySmall,
            )
        }
    }
}

@Composable
private fun DataRow(label: String, value: String) {
    // Wide enough for the longest word a key uses ("CORRECTIONS"), and sized in
    // sp so it grows with the font: a key breaks between words, never inside one.
    val keyWidth = with(LocalDensity.current) { 88.sp.toDp() }
    Row(
        // One stop, the key with its value: "Sleep: Thu, Oct 22 23:10 EDT".
        modifier = Modifier.fillMaxWidth().clearAndSetSemantics { contentDescription = "$label: $value" },
        verticalAlignment = Alignment.Top,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(
            label.uppercase(Locale.ROOT),
            modifier = Modifier.width(keyWidth),
            style = MaterialTheme.typography.labelSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Text(
            value,
            modifier = Modifier.weight(1f),
            style = MaterialTheme.typography.bodyMedium,
            fontWeight = FontWeight.Medium,
        )
    }
}

/**
 * The owner's medications from their computer (ADR-0048), each with its usual
 * time, its latest dose and a Taken and a Skipped button. Nothing here gives
 * medication or timing advice: it records what the owner says happened.
 */
@Composable
private fun SyncedDoses(
    medications: List<CompanionMedication>,
    use24HourTime: Boolean,
    onLogDose: (String, String) -> Unit,
) {
    val zone = ZoneId.systemDefault()
    val now = Instant.now()
    RuledSection(verticalPadding = 0.dp, spacing = 0.dp) {
        medications.forEachIndexed { index, medication ->
            Column(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text(medication.label, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                Text(
                    listOfNotNull(usualTimes(medication, zone, use24HourTime), lastDoseText(medication.lastDose, now, zone, use24HourTime))
                        .joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    PrimaryButton(
                        text = "Taken",
                        onClick = { onLogDose(medication.medicationId, "taken") },
                        modifier = Modifier.semantics { contentDescription = "Record ${medication.label} taken now" },
                    )
                    SecondaryButton(
                        text = "Skipped",
                        onClick = { onLogDose(medication.medicationId, "skipped") },
                        modifier = Modifier.semantics { contentDescription = "Record ${medication.label} skipped now" },
                    )
                }
            }
            if (index < medications.lastIndex) {
                HorizontalDivider(
                    modifier = Modifier.padding(horizontal = 14.dp),
                    color = MaterialTheme.colorScheme.outlineVariant,
                )
            }
        }
    }
}

@Composable
private fun MedicationEventRow(event: MedicationEvent, use24HourTime: Boolean) {
    Row(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            event.displayName,
            modifier = Modifier.weight(1f),
            style = MaterialTheme.typography.bodyMedium,
            fontWeight = FontWeight.SemiBold,
        )
        Text(
            formatDisplay(event.occurredAt, event.timeZoneId, null, use24HourTime),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun SegmentedDataMode(
    selected: DataMode,
    healthConnectEnabled: Boolean,
    onSelected: (DataMode) -> Unit,
) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.small,
        color = Paper,
        border = BorderStroke(1.dp, Ink),
    ) {
        Row(modifier = Modifier.fillMaxWidth().height(44.dp).selectableGroup()) {
            DataModeOption(
                // "Sample data", as the banner over it says; "fixture" is a word
                // for the code.
                text = "Sample data",
                selected = selected == DataMode.FIXTURE,
                onClick = { onSelected(DataMode.FIXTURE) },
                modifier = Modifier.weight(1f),
            )
            Box(modifier = Modifier.fillMaxHeight().width(1.dp).background(Ink))
            DataModeOption(
                text = "My data",
                selected = selected == DataMode.HEALTH_CONNECT,
                enabled = healthConnectEnabled,
                onClick = { onSelected(DataMode.HEALTH_CONNECT) },
                modifier = Modifier.weight(1f),
            )
        }
    }
}

@Composable
private fun DataModeOption(
    text: String,
    selected: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
) {
    Box(
        modifier = modifier
            .fillMaxHeight()
            .alpha(if (enabled) 1f else 0.45f)
            .background(if (selected) Ink else Color.Transparent)
            .selectable(
                selected = selected,
                enabled = enabled,
                role = Role.RadioButton,
                onClick = onClick,
            ),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text,
            style = MaterialTheme.typography.labelLarge,
            color = if (selected) Paper else Muted,
        )
    }
}

@Composable
private fun DenseTextField(
    value: String,
    onValueChange: (String) -> Unit,
    label: String,
    modifier: Modifier = Modifier,
    helper: String? = null,
    placeholder: String = "",
    imeAction: ImeAction,
    secret: Boolean = false,
) {
    val interactionSource = remember { MutableInteractionSource() }
    val focused by interactionSource.collectIsFocusedAsState()
    val shape = MaterialTheme.shapes.small

    Column(
        modifier = modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(5.dp),
    ) {
        Text(
            label.uppercase(Locale.ROOT),
            // The field below carries this name, so it is read once, there,
            // rather than first in capitals and again as the field.
            modifier = Modifier.clearAndSetSemantics {},
            style = MaterialTheme.typography.labelSmall,
            color = if (focused) SageDark else MaterialTheme.colorScheme.onSurfaceVariant,
        )
        BasicTextField(
            value = value,
            onValueChange = onValueChange,
            modifier = Modifier
                .fillMaxWidth()
                .semantics { contentDescription = label },
            textStyle = MaterialTheme.typography.bodyMedium.copy(color = Ink),
            singleLine = true,
            interactionSource = interactionSource,
            keyboardOptions = KeyboardOptions(
                imeAction = imeAction,
                keyboardType = if (secret) KeyboardType.Password else KeyboardType.Text,
                autoCorrectEnabled = !secret,
            ),
            visualTransformation = if (secret) PasswordVisualTransformation() else VisualTransformation.None,
            cursorBrush = SolidColor(SageDark),
            decorationBox = { innerTextField ->
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = 44.dp)
                        .clip(shape)
                        .background(Paper)
                        .border(1.dp, if (focused) Sage else Line, shape)
                        .padding(horizontal = 11.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Box(modifier = Modifier.weight(1f)) {
                        if (value.isEmpty() && placeholder.isNotEmpty()) {
                            Text(
                                placeholder,
                                style = MaterialTheme.typography.bodyMedium,
                                color = Subtle,
                            )
                        }
                        innerTextField()
                    }
                }
            },
        )
        helper?.let {
            Text(
                it,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
internal fun PrimaryButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
) {
    Button(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier.heightIn(min = 48.dp),
        shape = MaterialTheme.shapes.small,
        colors = ButtonDefaults.buttonColors(
            containerColor = Ink,
            contentColor = Paper,
        ),
        contentPadding = PaddingValues(horizontal = 13.dp, vertical = 0.dp),
    ) {
        Text(text, style = MaterialTheme.typography.labelLarge)
    }
}

@Composable
internal fun SecondaryButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
) {
    OutlinedButton(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier.heightIn(min = 44.dp),
        shape = MaterialTheme.shapes.small,
        border = BorderStroke(1.dp, if (enabled) Ink else Line),
        colors = ButtonDefaults.outlinedButtonColors(contentColor = Ink),
        contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp),
    ) {
        Text(text, style = MaterialTheme.typography.labelLarge)
    }
}

// A switch and what it switches, as one control. The whole row toggles it,
// and TalkBack reads the title once, with the state; the title and the switch
// were read as two stops that each said the title.
@Composable
private fun SwitchRow(
    title: String,
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    enabled: Boolean = true,
    detail: String? = null,
    titleStyle: TextStyle = MaterialTheme.typography.titleMedium,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .toggleable(value = checked, enabled = enabled, role = Role.Switch, onValueChange = onCheckedChange),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Text(title, style = titleStyle)
            detail?.let {
                Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        CompactSwitch(checked)
    }
}

// The switch's look; SwitchRow makes the row around it the control.
@Composable
private fun CompactSwitch(checked: Boolean) {
    Box(
        modifier = Modifier.size(48.dp),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            modifier = Modifier
                .width(36.dp)
                .height(20.dp)
                .background(if (checked) Ink else Paper)
                .border(1.dp, if (checked) Ink else Line),
        )
        Box(
            modifier = Modifier
                .align(if (checked) Alignment.CenterEnd else Alignment.CenterStart)
                .padding(horizontal = 9.dp)
                .size(14.dp)
                .background(if (checked) Paper else Subtle),
        )
    }
}

@Composable
internal fun RuledSection(
    modifier: Modifier = Modifier,
    verticalPadding: Dp = 12.dp,
    spacing: Dp = 10.dp,
    content: @Composable ColumnScope.() -> Unit,
) {
    Column(modifier = modifier.fillMaxWidth()) {
        HorizontalDivider(color = MaterialTheme.colorScheme.outline)
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(vertical = verticalPadding),
            verticalArrangement = Arrangement.spacedBy(spacing),
            content = content,
        )
        HorizontalDivider(color = MaterialTheme.colorScheme.outline)
    }
}

// Drawn in capitals, given to a screen reader as written: some voices read a
// word in capitals letter by letter, and a braille display shows it so.
internal fun Modifier.readAs(text: String) = semantics { contentDescription = text }

// A screen's title and its sections are headings, so TalkBack can move from one
// to the next, as a screen reader does through the desktop's.
@Composable
internal fun ScreenHeader(title: String) {
    Text(
        title,
        modifier = Modifier.semantics { heading() },
        style = MaterialTheme.typography.headlineLarge,
    )
}

@Composable
internal fun SectionHeading(text: String) {
    Text(
        text.uppercase(Locale.ROOT),
        modifier = Modifier.padding(top = 10.dp).readAs(text).semantics { heading() },
        style = MaterialTheme.typography.labelMedium,
        color = Ink,
    )
}

@Composable
private fun DurableLocalDataNotice(
    state: DurableLocalDataState,
    onRetry: () -> Unit,
) {
    when (state) {
        DurableLocalDataState.Loading ->
            InfoStrip("Loading…")
        DurableLocalDataState.Ready -> Unit
        is DurableLocalDataState.Failed -> {
            RuledSection {
                Text(
                    state.message,
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.error,
                )
                Text(
                    "What you see was read before that, and nothing new can be saved until it opens again.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                SecondaryButton(
                    text = "Try again",
                    onClick = onRetry,
                    modifier = Modifier.widthIn(min = 140.dp),
                )
            }
        }
    }
}

/**
 * The server's own certificate, trusted beside the system's roots with
 * verification on (ADR-0055). The fingerprint is shown whole: it is how the
 * owner checks it against what the server prints.
 */
@Composable
private fun CertificateRow(
    certificate: ServerCertificate?,
    error: String?,
    enabled: Boolean,
    onChoose: () -> Unit,
    onRemove: () -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text("Server certificate", style = MaterialTheme.typography.labelLarge)
        if (certificate == null) {
            Text(
                "Only if your server made its own",
                style = MaterialTheme.typography.bodySmall,
            )
            SecondaryButton("Choose certificate", onChoose, enabled = enabled)
        } else {
            val until = DateTimeFormatter.ofPattern("MMM d, yyyy", LocalConfiguration.current.locales[0])
                .withZone(ZoneId.systemDefault()).format(certificate.expiresAt)
            Text("${certificate.subject}, until $until", style = MaterialTheme.typography.bodySmall)
            // Two lines of sixteen bytes, so a line never breaks inside one.
            val bytes = certificate.fingerprint.split(':')
            Text("SHA-256 fingerprint", style = MaterialTheme.typography.labelSmall)
            Text(
                bytes.chunked(16).joinToString("\n") { it.joinToString(":") },
                style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace),
                modifier = Modifier.semantics { contentDescription = "SHA-256 fingerprint ${certificate.fingerprint}" },
            )
            SecondaryButton("Remove", onRemove, enabled = enabled)
        }
        error?.let { InfoStrip(it) }
    }
}

@Composable
internal fun InfoStrip(text: String) {
    // A note on a sheet of its own, as on the desktop: paper with a hairline
    // edge, so it stands off the page rather than floating on it.
    Text(
        text,
        modifier = Modifier
            .fillMaxWidth()
            .background(Paper)
            .border(1.dp, Divider)
            .padding(horizontal = 14.dp, vertical = 11.dp),
        style = MaterialTheme.typography.bodyMedium.copy(fontFamily = ReadingSerif),
        color = Muted,
    )
}

@Composable
private fun InlineStatus(text: String) {
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(7.dp),
    ) {
        StatusDot(color = Sage, size = 6.dp)
        Text(
            text,
            style = MaterialTheme.typography.labelMedium,
            color = Ink,
        )
    }
}

@Composable
private fun PrivacyLine(text: String) {
    Row(
        verticalAlignment = Alignment.Top,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        StatusDot(color = Sage, size = 5.dp, modifier = Modifier.padding(top = 5.dp))
        Text(
            text,
            modifier = Modifier.weight(1f),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
private fun StatusDot(
    color: Color,
    modifier: Modifier = Modifier,
    size: Dp = 7.dp,
) {
    Box(modifier = modifier.size(size).background(color, CircleShape))
}

@Composable
private fun BrandBar(now: Instant) {
    val locale = LocalConfiguration.current.locales[0]
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(Chrome)
            .statusBarsPadding(),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().heightIn(min = 52.dp).padding(horizontal = 18.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            // A drawing keeps its size, so that the date beside it has room when the reader's text is large.
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Image(painterResource(R.drawable.brand_mark), contentDescription = null, modifier = Modifier.height(20.dp))
                Image(painterResource(R.drawable.brand_name), contentDescription = "ZeitBoard", modifier = Modifier.height(20.dp))
            }
            val today = now.atZone(ZoneId.systemDefault())
            Text(
                DateTimeFormatter.ofPattern("EEE d MMM", locale).format(today).uppercase(locale),
                // "FRI 23 OCT" is read as the whole date.
                modifier = Modifier.readAs(DateTimeFormatter.ofPattern("EEEE d MMMM", locale).format(today)),
                style = MaterialTheme.typography.labelSmall,
                color = Muted,
            )
        }
        HorizontalDivider(color = Ink)
    }
}

@Composable
private fun FixtureBanner() {
    Column(modifier = Modifier.fillMaxWidth().background(Chrome)) {
        Text(
            "Sample data. Nothing here is yours.",
            modifier = Modifier.padding(horizontal = 18.dp, vertical = 7.dp),
            style = MaterialTheme.typography.bodySmall.copy(fontFamily = ReadingSerif, fontStyle = FontStyle.Italic),
            color = Amber,
        )
        HorizontalDivider(color = Divider)
    }
}

@Composable
internal fun ScreenColumn(content: @Composable ColumnScope.() -> Unit) {
    Box(
        modifier = Modifier.fillMaxSize(),
        contentAlignment = Alignment.TopCenter,
    ) {
        Column(
            modifier = Modifier
                .widthIn(max = 680.dp)
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 14.dp),
            verticalArrangement = Arrangement.spacedBy(11.dp),
            content = content,
        )
    }
}

private fun formatForInput(instant: Instant, zoneId: ZoneId): String =
    AppViewModel.INPUT_FORMATTER.format(instant.atZone(zoneId))

private fun formatDisplay(
    instant: Instant,
    ianaTimeZoneId: String?,
    offset: ZoneOffset?,
    use24HourTime: Boolean,
): String {
    val zone = resolveTemporalZone(ianaTimeZoneId, offset)
    val pattern = if (use24HourTime) "EEE, MMM d HH:mm z" else "EEE, MMM d h:mm a z"
    return DateTimeFormatter.ofPattern(pattern, Locale.getDefault()).format(instant.atZone(zone))
}
