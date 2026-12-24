package org.non24.planner.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import java.time.Clock
import java.time.DateTimeException
import java.time.Duration
import java.time.Instant
import java.time.LocalDateTime
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeFormatterBuilder
import java.time.format.ResolverStyle
import java.time.temporal.TemporalQueries
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.UUID
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import org.non24.planner.AppDependencies
import org.non24.planner.data.DurableLocalDataState
import org.non24.planner.data.HealthConnectPermissions
import org.non24.planner.data.PairingException
import org.non24.planner.data.PairingLink
import org.non24.planner.data.safeSyncError
import org.non24.planner.data.SleepRepository
import org.non24.planner.data.SleepReview
import org.non24.planner.data.SharedChoices
import org.non24.planner.data.StatusReporting
import org.non24.planner.data.WakeAnswer
import org.non24.planner.data.lengthWords
import org.non24.planner.data.formatReviewInput
import org.non24.planner.domain.AcquisitionMethod
import org.non24.planner.domain.AmbiguousLocalTimeException
import org.non24.planner.domain.AppSettings
import org.non24.planner.domain.DataMode
import org.non24.planner.domain.EffectiveSleepEpisode
import org.non24.planner.domain.EstimateSnapshot
import org.non24.planner.domain.EvidenceStatus
import org.non24.planner.domain.HealthConnectAvailability
import org.non24.planner.domain.HealthPermissionState
import org.non24.planner.domain.InvalidLocalTimeOffsetException
import org.non24.planner.domain.MedicationEvent
import org.non24.planner.domain.NonexistentLocalTimeException
import org.non24.planner.domain.Provenance
import org.non24.planner.domain.ResolvedLocalDateTime
import org.non24.planner.domain.SleepCorrection
import org.non24.planner.domain.SleepCorrectionReview
import org.non24.planner.domain.SleepCorrectionPolicy
import org.non24.planner.domain.SleepEpisode
import org.non24.planner.domain.resolveLocalDateTimeWithOffset

data class AppUiState(
    val settings: AppSettings = AppSettings(),
    val sleepEpisodes: List<EffectiveSleepEpisode> = emptyList(),
    val estimate: EstimateSnapshot? = null,
    val medicationEvents: List<MedicationEvent> = emptyList(),
    val healthAvailability: HealthConnectAvailability = HealthConnectAvailability.UNAVAILABLE,
    val healthPermissionState: HealthPermissionState = HealthPermissionState.UNKNOWN,
    val healthRefreshError: String? = null,
    /** What Android will be asked for: sleep, and what else this phone's Health Connect has. */
    val healthWanted: Set<String> = emptySet(),
    val localDataState: DurableLocalDataState = DurableLocalDataState.Loading,
    val correctionReviews: List<SleepCorrectionReview> = emptyList(),
) {
    val latestSleepEpisode: EffectiveSleepEpisode?
        get() = sleepEpisodes.maxByOrNull { it.start }
}

private data class SleepState(
    val episodes: List<EffectiveSleepEpisode>,
    val estimate: EstimateSnapshot?,
    val correctionReviews: List<SleepCorrectionReview>,
)

private data class HealthState(
    val episodes: List<EffectiveSleepEpisode>,
    val availability: HealthConnectAvailability,
    val permissionState: HealthPermissionState,
    val refreshError: String?,
    val correctionReviews: List<SleepCorrectionReview>,
)

sealed interface MedicationSaveState {
    data object Idle : MedicationSaveState

    data class Saving(val requestId: Long) : MedicationSaveState

    data class Succeeded(val requestId: Long) : MedicationSaveState

    data class Failed(val requestId: Long, val message: String) : MedicationSaveState
}

private const val NOT_SAVED = "That could not be saved. Connect this phone to your computer in Settings first."

/** Where setting the phone up stands (ADR-0090). Every step can be left, and taken later from Settings. */
enum class SetupStep { WELCOME, SCAN, CODE, SLEEP, NIGHTS, NO_NIGHTS }

class AppViewModel(
    private val container: AppDependencies,
    private val clock: Clock = Clock.systemUTC(),
) : ViewModel() {
    private val mutableMessage = MutableStateFlow<String?>(null)
    val message: StateFlow<String?> = mutableMessage.asStateFlow()
    private val medicationSaveGuard = AtomicBoolean(false)
    private val medicationSaveSequence = AtomicLong(0)
    private val mutableMedicationSaveState = MutableStateFlow<MedicationSaveState>(MedicationSaveState.Idle)
    private var retryableMedicationEvent: MedicationEvent? = null
    val medicationSaveState: StateFlow<MedicationSaveState> = mutableMedicationSaveState.asStateFlow()
    val syncStatus = container.syncStatus
    val companion = container.backendSyncRepository.companion
    val sleepReview = container.backendSyncRepository.sleepReview
    val backgroundReadState = container.healthConnectRepository.backgroundReadState
    private val syncGuard = AtomicBoolean(false)
    private val localCorrectionSaveGuard = AtomicBoolean(false)
    private val doseGuard = AtomicBoolean(false)
    private val statusGuard = AtomicBoolean(false)
    private val sleepGuard = AtomicBoolean(false)
    private val taskGuard = AtomicBoolean(false)
    val sleepMark = container.backendSyncRepository.sleepMark
    private val mutableWakeQuestion = MutableStateFlow<WakeAnswer.Ask?>(null)

    /** What to ask about a sleep the two taps could not settle. */
    val wakeQuestion: StateFlow<WakeAnswer.Ask?> = mutableWakeQuestion.asStateFlow()
    private val mutableSyncBusy = MutableStateFlow(false)
    val syncBusy = mutableSyncBusy.asStateFlow()
    private val mutableSyncError = MutableStateFlow<String?>(null)
    val syncError = mutableSyncError.asStateFlow()
    private val mutableSetup = MutableStateFlow(
        SetupStep.WELCOME.takeUnless { container.settingsRepository.settings.value.setUp },
    )

    /** The step of the setup being shown, or nothing once there is none to show. */
    val setup: StateFlow<SetupStep?> = mutableSetup.asStateFlow()
    private var foregroundJob: Job? = null

    fun onForeground() {
        foregroundJob?.cancel()
        foregroundJob = viewModelScope.launch {
            try {
                while (isActive) {
                    container.evidenceSync.refreshForeground()
                    container.healthConnectRepository.refreshPermissionState()
                    delay(60_000)
                }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                mutableSyncError.value = "The last sync did not finish. Try Sync now in Settings."
            }
        }
    }

    fun onBackground() { foregroundJob?.cancel() }

    private fun syncOperation(action: suspend () -> Unit) {
        if (!syncGuard.compareAndSet(false, true)) return
        mutableSyncBusy.value = true
        mutableSyncError.value = null
        viewModelScope.launch {
            try {
                action()
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                mutableSyncError.value = safeSyncError(error, syncStatus.value.serverName)
            } finally {
                mutableSyncBusy.value = false
                syncGuard.set(false)
            }
        }
    }

    fun setUpAt(step: SetupStep) {
        mutableSyncError.value = null
        mutableSetup.value = step
    }

    /** Back from a step: to the one before it, or to the app when it is already set up. */
    fun setUpBack() {
        mutableSyncError.value = null
        mutableSetup.value = when {
            mutableSetup.value == SetupStep.CODE -> SetupStep.SCAN
            container.settingsRepository.settings.value.setUp -> null
            mutableSetup.value == SetupStep.SCAN -> SetupStep.WELCOME
            else -> mutableSetup.value
        }
    }

    /** Ends the setup, wherever it stands. */
    fun setUpDone() {
        mutableSyncError.value = null
        viewModelScope.launch {
            container.settingsRepository.update { it.copy(setUp = true) }
            mutableSetup.value = null
        }
    }

    /** Keeps nights and doses on this phone, with no forecast. */
    fun useWithoutComputer() {
        viewModelScope.launch {
            container.settingsRepository.update { it.copy(dataMode = DataMode.HEALTH_CONNECT) }
            setUpAt(SetupStep.SLEEP)
        }
    }

    fun lookAround() {
        viewModelScope.launch {
            container.settingsRepository.update { it.copy(dataMode = DataMode.FIXTURE) }
            setUpDone()
        }
    }

    /** A QR Code the camera saw, or a code someone typed, with an address for a server on another network. */
    fun connect(code: String, address: String = "") = syncOperation {
        val link = PairingLink.parse(code)
        container.backendSyncRepository.connect(link, container.phoneName, address).getOrThrow()
        container.settingsRepository.update { it.copy(dataMode = DataMode.HEALTH_CONNECT) }
        container.healthConnectRepository.refreshPermissionState()
        if (container.healthConnectRepository.permissionState.value == HealthPermissionState.GRANTED) {
            readNights()
        } else {
            mutableSetup.value = SetupStep.SLEEP
        }
        container.evidenceSync.reconcileSchedule()
    }

    /** Reads what Health Connect holds and says how it went, sending it on where there is a computer. */
    private suspend fun readNights() {
        container.evidenceSync.refreshForeground()
        val found = container.healthConnectRepository.sourceEpisodes.value.isNotEmpty()
        mutableSetup.value = if (found) SetupStep.NIGHTS else SetupStep.NO_NIGHTS
        // The computer then has them, and its forecast is here with the next answer.
        if (container.backendSyncRepository.isConfigured()) container.backendSyncRepository.synchronize()
    }

    fun lookForNightsAgain() = syncOperation { readNights() }

    fun disableBackend() = syncOperation {
        container.backgroundScheduler.cancelAll()
        container.backendSyncRepository.disable()
        container.settingsRepository.update { it.copy(backgroundSyncEnabled = false, timeRequestNotices = false) }
        container.timeRequestNotifier.reset()
        mutableMessage.value = "Disconnected. Your computer keeps everything it has."
    }

    fun setBackgroundSyncEnabled(enabled: Boolean) = syncOperation {
        require(!enabled || container.backendSyncRepository.isConfigured())
        container.settingsRepository.update { it.copy(backgroundSyncEnabled = enabled) }
        container.evidenceSync.reconcileSchedule()
    }

    /** The screen asks for Android's notification permission before turning this on. */
    fun setTimeRequestNotices(enabled: Boolean) = syncOperation {
        require(!enabled || container.backendSyncRepository.isConfigured())
        container.settingsRepository.update { it.copy(timeRequestNotices = enabled) }
        if (enabled) {
            container.timeRequestNotifier.prepare()
            // Start at the feed's head now, so the first notice is about
            // something that happens after this moment.
            container.timeRequestNotifier.check().getOrThrow()
        } else {
            container.timeRequestNotifier.reset()
        }
        container.evidenceSync.reconcileSchedule()
        mutableMessage.value = if (enabled) {
            "Notices are on."
        } else {
            "Notices are off."
        }
    }

    fun onNoticePermissionDenied() {
        mutableMessage.value = "Android did not allow notifications, so notices stay off. You can allow them in the phone's settings."
    }

    fun uploadNow() = syncOperation {
        container.evidenceSync.uploadNow().getOrThrow()
        mutableMessage.value = "Up to date."
    }

    fun onBackgroundPermissionResult(granted: Set<String>) {
        syncOperation {
            container.healthConnectRepository.refreshPermissionState()
            container.evidenceSync.reconcileSchedule()
            mutableMessage.value = if (org.non24.planner.data.HealthConnectPermissions.READ_BACKGROUND in granted) {
                "ZeitBoard may now read new sleep while it is closed."
            } else "Not allowed. ZeitBoard still reads new sleep while it is open."
        }
    }

    private val fixtureState = combine(
        container.fixtureSleepRepository.sourceEpisodes,
        container.fixtureSleepRepository.activeCorrections,
        container.fixtureSleepRepository.correctionReviews,
        container.fixtureEstimateRepository.estimate,
    ) { episodes, activeCorrections, correctionReviews, estimate ->
        SleepState(
            episodes = effectiveEpisodes(episodes, activeCorrections),
            estimate = estimate,
            correctionReviews = reviewsForEpisodes(episodes, correctionReviews),
        )
    }

    private val healthSleepState = combine(
        container.healthConnectRepository.sourceEpisodes,
        container.healthConnectRepository.activeCorrections,
        container.healthConnectRepository.correctionReviews,
    ) { episodes, activeCorrections, correctionReviews ->
        SleepState(
            episodes = effectiveEpisodes(episodes, activeCorrections),
            estimate = null,
            correctionReviews = reviewsForEpisodes(episodes, correctionReviews),
        )
    }

    private val healthState = combine(
        healthSleepState,
        container.healthConnectRepository.availability,
        container.healthConnectRepository.permissionState,
        container.healthConnectRepository.lastRefreshError,
    ) { sleep, availability, permissionState, refreshError ->
        HealthState(
            episodes = sleep.episodes,
            availability = availability,
            permissionState = permissionState,
            refreshError = refreshError,
            correctionReviews = sleep.correctionReviews,
        )
    }

    val uiState: StateFlow<AppUiState> = combine(
        container.settingsRepository.settings,
        fixtureState,
        healthState,
        container.medicationRepository.events,
        container.localDataState,
    ) { settings, fixture, health, medications, localDataState ->
        val activeEpisodes = when (settings.dataMode) {
            DataMode.FIXTURE -> fixture.episodes
            DataMode.HEALTH_CONNECT -> health.episodes
        }
        val correctionReviews = when (settings.dataMode) {
            DataMode.FIXTURE -> fixture.correctionReviews
            DataMode.HEALTH_CONNECT -> health.correctionReviews
        }
        AppUiState(
            settings = settings,
            sleepEpisodes = activeEpisodes,
            estimate = if (settings.dataMode == DataMode.FIXTURE) fixture.estimate else null,
            medicationEvents = medications,
            healthAvailability = health.availability,
            healthPermissionState = health.permissionState,
            healthRefreshError = health.refreshError,
            healthWanted = container.healthConnectRepository.wantedPermissions,
            localDataState = localDataState,
            correctionReviews = correctionReviews,
        )
    }.stateIn(
        scope = viewModelScope,
        started = SharingStarted.WhileSubscribed(5_000),
        initialValue = AppUiState(),
    )

    init {
        viewModelScope.launch {
            try {
                container.initializeLocalUserData()
            } catch (exception: CancellationException) {
                throw exception
            } catch (_: Exception) {
                // The repository publishes a durable Failed state for affected screens.
            }
        }
        viewModelScope.launch {
            container.healthConnectRepository.refreshPermissionState()
        }
    }

    fun retryLocalData() {
        viewModelScope.launch {
            try {
                container.initializeLocalUserData()
            } catch (exception: CancellationException) {
                throw exception
            } catch (_: Exception) {
                // State is already published by the durable repository.
            }
        }
    }

    fun setDataMode(mode: DataMode) {
        syncOperation {
            container.settingsRepository.update { it.copy(dataMode = mode) }
            if (mode == DataMode.HEALTH_CONNECT) {
                container.evidenceSync.refreshForeground()
            }
            container.evidenceSync.reconcileSchedule()
        }
    }

    /**
     * Whether a status reported may be shown by the share links the owner
     * allowed. The choice travels to the owner's other devices (ADR-0074).
     */
    fun setShareReportedStatus(enabled: Boolean) = choose(
        SharedChoices.SHARE_STATUS,
        "Your choice could not be saved. Try again.",
        // The status that stands follows: switched off, links stop showing it.
        then = { container.backendSyncRepository.shareStatus(enabled).getOrThrow() },
    ) { it.copy(shareReportedStatus = enabled) }

    /** The clock times are written on: this phone's own format, or 12- or 24-hour. It travels too. */
    fun setClock(clock: String) = choose(SharedChoices.CLOCK, "The display setting could not be saved. Try again.") {
        it.copy(clock = clock)
    }

    /**
     * Keeps a choice that travels, dated after the one standing, and sends it
     * with the next sync when this phone is connected.
     */
    private fun choose(name: String, failure: String, then: suspend () -> Unit = {}, change: (AppSettings) -> AppSettings) {
        viewModelScope.launch {
            try {
                val at = container.backendSyncRepository.nextChoiceAt(name)
                container.settingsRepository.update { change(it).copy(choiceTimes = it.choiceTimes + (name to at)) }
                then()
                if (container.backendSyncRepository.shareChoices() > 0) container.backgroundScheduler.requestUpload()
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                mutableMessage.value = failure
            }
        }
    }

    /**
     * Reports a status (ADR-0070), or takes the last one back with "cleared",
     * then asks for an upload. It is saved on the phone first, so an upload
     * that cannot run yet loses nothing.
     */
    fun reportStatus(status: String, minutes: Int = 0) = saveThenSend(statusGuard, "Your status could not be saved. Connect this phone to your computer in Settings first.") {
        // What stands says for itself whether links may show it, on whichever
        // device that was chosen; otherwise it is the owner's usual choice.
        val standing = companion.value.reportedStatus?.takeIf { it.standsAt(Instant.now()) }
        val shared = standing?.shared ?: container.settingsRepository.settings.value.shareReportedStatus
        container.backendSyncRepository.reportStatus(status, shared, if (status == StatusReporting.CLEARED) 0 else minutes).getOrThrow()
        mutableMessage.value = if (status == StatusReporting.CLEARED) "Status cleared." else "Your status is set: " + StatusReporting.words(status).lowercase() + "."
    }

    /**
     * Saves something the owner did on this phone, then asks for an upload. It
     * is safe on the phone first, so an upload that cannot run yet loses
     * nothing, and the next sync sends it.
     */
    private fun saveThenSend(guard: AtomicBoolean, failure: String, save: suspend () -> Unit) {
        if (!guard.compareAndSet(false, true)) return
        viewModelScope.launch {
            try {
                save()
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                mutableMessage.value = failure
                return@launch
            } finally {
                guard.set(false)
            }
            try {
                container.evidenceSync.refreshForeground()
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                // It is saved and waiting; the next sync sends it.
            }
        }
    }

    /** "I am going to sleep": marks the time, and records nothing until waking. */
    fun goingToSleep() = saveThenSend(sleepGuard, NOT_SAVED) {
        mutableWakeQuestion.value = null
        container.backendSyncRepository.markSleep(true).getOrThrow()
        followSleepTap(StatusReporting.TRYING_TO_SLEEP)
        mutableMessage.value = "Sleep well. Tap I woke up when you get up."
    }

    /** Takes the mark back: still up after all. */
    fun stillUp() = saveThenSend(sleepGuard, NOT_SAVED) {
        container.backendSyncRepository.markSleep(false).getOrThrow()
        followSleepTap(StatusReporting.CLEARED)
    }

    /** "I woke up": records the night, or asks where the taps do not settle it. */
    fun wokeUp() = saveThenSend(sleepGuard, NOT_SAVED) {
        when (val answer = container.backendSyncRepository.wake().getOrThrow()) {
            is WakeAnswer.Ask -> mutableWakeQuestion.value = answer
            is WakeAnswer.Record -> slept(answer.start, answer.end)
        }
    }

    /** Records a sleep with the times the owner gave to the question. */
    fun recordSleep(start: Instant, end: Instant, nap: Boolean) = saveThenSend(sleepGuard, NOT_SAVED) {
        container.backendSyncRepository.recordSleep(start, end, nap).getOrThrow()
        mutableWakeQuestion.value = null
        slept(start, end)
    }

    fun dismissWakeQuestion() { mutableWakeQuestion.value = null }

    private suspend fun slept(start: Instant, end: Instant) {
        followSleepTap(StatusReporting.AWAKE)
        mutableMessage.value = "Recorded " + lengthWords(Duration.between(start, end)) + " of sleep."
    }

    /** Where the owner asked for it, the sleep buttons also say how they are (ADR-0070). */
    private suspend fun followSleepTap(status: String) {
        val settings = container.settingsRepository.settings.value
        if (settings.followSleepTaps) container.backendSyncRepository.reportStatus(status, settings.shareReportedStatus && status != StatusReporting.CLEARED)
    }

    fun setTaskDone(taskId: String, done: Boolean) = saveThenSend(taskGuard, "That could not be saved. Try again.") {
        container.backendSyncRepository.setTaskDone(taskId, done).getOrThrow()
    }

    /** Whether the sleep buttons also set the owner's status. It travels to their computer. */
    fun setFollowSleepTaps(enabled: Boolean) = choose(SharedChoices.FOLLOW_SLEEP_TAPS, "Your choice could not be saved. Try again.") {
        it.copy(followSleepTaps = enabled)
    }


    fun refreshHealthConnect() {
        syncOperation {
            container.evidenceSync.refreshForeground()
            mutableMessage.value = container.healthConnectRepository.lastRefreshError.value
                ?: when (container.healthConnectRepository.permissionState.value) {
                HealthPermissionState.GRANTED -> "Your sleep from Health Connect is up to date."
                HealthPermissionState.REQUIRED -> "ZeitBoard may not read your sleep yet."
                HealthPermissionState.UNAVAILABLE -> "This phone does not have Health Connect."
                HealthPermissionState.UNKNOWN -> "Health Connect did not answer. Try again."
            }
        }
    }

    fun onHealthPermissionResult(grantedPermissions: Set<String>) {
        syncOperation {
            val reads = grantedPermissions.containsAll(container.healthConnectRepository.requiredPermissions)
            container.healthConnectRepository.onPermissionResult(grantedPermissions)
            // Allowing it to read while closed is asking for it.
            if (HealthConnectPermissions.READ_BACKGROUND in grantedPermissions && container.backendSyncRepository.isConfigured()) {
                container.settingsRepository.update { it.copy(backgroundSyncEnabled = true) }
            }
            when {
                mutableSetup.value != null && reads -> readNights()
                mutableSetup.value != null -> throw PairingException("Android was told No, so no sleep was read. Open Health Connect again, and allow Sleep.")
                reads -> {
                    container.evidenceSync.refreshForeground()
                    mutableMessage.value = "ZeitBoard can now read your sleep."
                }
                else -> mutableMessage.value = "Not allowed, so no sleep was read."
            }
            container.evidenceSync.reconcileSchedule()
        }
    }

    fun saveLocalSleepCorrection(latest: EffectiveSleepEpisode, startText: String, endText: String) {
        val repository = selectedSleepRepository()
        if (repository.sourceEpisodes.value.none { it == latest.source }) {
            mutableMessage.value = "This night changed meanwhile. Reload it before you save."
            return
        }
        val correctedStart = if (startText == formatReviewInput(latest.start, org.non24.planner.domain.resolveTemporalZone(latest.ianaTimeZoneId, latest.startZoneOffset).id)) {
            ResolvedLocalDateTime(latest.start, latest.startZoneOffset ?: ZoneId.of(latest.ianaTimeZoneId ?: ZoneId.systemDefault().id).rules.getOffset(latest.start))
        } else parseLocalDateTime(
            startText,
            latest.ianaTimeZoneId,
            latest.startZoneOffset,
        ) ?: return
        val correctedEnd = if (endText == formatReviewInput(latest.end, org.non24.planner.domain.resolveTemporalZone(latest.ianaTimeZoneId, latest.endZoneOffset).id)) {
            ResolvedLocalDateTime(latest.end, latest.endZoneOffset ?: ZoneId.of(latest.ianaTimeZoneId ?: ZoneId.systemDefault().id).rules.getOffset(latest.end))
        } else parseLocalDateTime(
            endText,
            latest.ianaTimeZoneId,
            latest.endZoneOffset,
        ) ?: return
        val correction = SleepCorrection(
            id = "cor-user-" + UUID.randomUUID().toString(),
            targetEpisodeId = latest.source.id,
            targetLogicalSourceId = latest.source.logicalSourceId,
            correctedStart = correctedStart.instant,
            correctedEnd = correctedEnd.instant,
            ianaTimeZoneId = latest.ianaTimeZoneId,
            startZoneOffset = correctedStart.offset,
            endZoneOffset = correctedEnd.offset,
            createdAt = Instant.now(clock),
            supersedesCorrectionIds = listOfNotNull(latest.appliedCorrection?.id),
            provenance = Provenance(
                acquisitionMethod = AcquisitionMethod.MANUAL,
                evidenceStatus = EvidenceStatus.USER_CORRECTED,
                sourceId = "local-user",
            ),
        )
        if (!localCorrectionSaveGuard.compareAndSet(false, true)) return
        viewModelScope.launch {
            try { repository.appendCorrection(correction)
                .onSuccess { mutableMessage.value = "Saved on this phone." }
                .onFailure { mutableMessage.value = "That could not be saved. Try again." }
            } finally { localCorrectionSaveGuard.set(false) }
        }
    }

    fun loadSleepReview(observationId: String) = syncOperation {
        container.backendSyncRepository.loadSleepReview(observationId)
    }

    fun saveServerSleepCorrection(review: SleepReview, startText: String, endText: String, classification: String, excluded: Boolean) {
        val zone = review.effective.zoneId
        val start = if (startText == formatReviewInput(review.effective.start, zone)) review.effective.start
            else parseLocalDateTime(startText, zone, null)?.instant ?: return
        val end = if (endText == formatReviewInput(review.effective.end, zone)) review.effective.end
            else parseLocalDateTime(endText, zone, null)?.instant ?: return
        if (!end.isAfter(start)) { mutableMessage.value = "Waking has to come after falling asleep."; return }
        syncOperation {
            container.backendSyncRepository.saveSleepReview(review, start, end, classification, excluded).getOrThrow()
            mutableMessage.value = "Saved. It goes to your computer with the next sync."
            container.evidenceSync.refreshForeground()
        }
    }

    /**
     * Records a dose of a medication from the owner's computer, taken or
     * skipped now (ADR-0048), then asks for an upload. The dose is saved on
     * the phone first, so an upload that cannot run yet loses nothing.
     */
    fun logDose(medicationId: String, status: String) = saveThenSend(doseGuard, "The dose could not be recorded. Try again.") {
        container.backendSyncRepository.logDose(medicationId, status).getOrThrow()
        mutableMessage.value = "Recorded as ${if (status == "taken") "taken" else "skipped"} just now. You can change it on your computer."
    }

    fun addMedicationEvent(displayName: String, occurredAtText: String) {
        if (!medicationSaveGuard.compareAndSet(false, true)) return
        val requestId = medicationSaveSequence.incrementAndGet()
        val zone = ZoneId.systemDefault()
        val occurredAt = parseLocalDateTime(occurredAtText, zone.id, null)
        if (occurredAt == null) {
            val failure = mutableMessage.value ?: "That could not be saved. Try again."
            mutableMedicationSaveState.value = MedicationSaveState.Failed(requestId, failure)
            medicationSaveGuard.set(false)
            return
        }
        val normalizedDisplayName = displayName.trim().ifBlank { "Medication" }
        val retryable = retryableMedicationEvent?.takeIf {
            it.displayName == normalizedDisplayName && it.occurredAt == occurredAt.instant &&
                it.timeZoneId == zone.id
        }
        val event = retryable ?: MedicationEvent(
            id = UUID.randomUUID().toString(),
            displayName = normalizedDisplayName,
            occurredAt = occurredAt.instant,
            timeZoneId = zone.id,
            createdAt = Instant.now(clock),
            provenance = Provenance(
                acquisitionMethod = AcquisitionMethod.MANUAL,
                evidenceStatus = EvidenceStatus.USER_CORRECTED,
                sourceId = "local-user",
            ),
        )
        retryableMedicationEvent = event
        mutableMedicationSaveState.value = MedicationSaveState.Saving(requestId)
        viewModelScope.launch {
            try {
                container.medicationRepository.append(event)
                mutableMedicationSaveState.value = MedicationSaveState.Succeeded(requestId)
                retryableMedicationEvent = null
                mutableMessage.value = "Saved on this phone."
            } catch (exception: CancellationException) {
                mutableMedicationSaveState.value = MedicationSaveState.Idle
                throw exception
            } catch (_: Exception) {
                val failure = "That could not be saved. Try again."
                mutableMedicationSaveState.value = MedicationSaveState.Failed(requestId, failure)
                mutableMessage.value = failure
            } finally {
                medicationSaveGuard.set(false)
            }
        }
    }

    fun consumeMedicationSaveResult(requestId: Long) {
        val current = mutableMedicationSaveState.value
        if (
            (current is MedicationSaveState.Succeeded && current.requestId == requestId) ||
            (current is MedicationSaveState.Failed && current.requestId == requestId)
        ) {
            mutableMedicationSaveState.value = MedicationSaveState.Idle
        }
    }

    fun clearMessage() {
        mutableMessage.value = null
    }

    private fun parseLocalDateTime(
        value: String,
        ianaTimeZoneId: String?,
        preferredOffset: ZoneOffset?,
    ): ResolvedLocalDateTime? = try {
        val parsed = CORRECTION_INPUT_FORMATTER.parse(value.trim())
        val localDateTime = LocalDateTime.from(parsed)
        val explicitOffset = parsed.query(TemporalQueries.offset())
        resolveLocalDateTimeWithOffset(
            localDateTime = localDateTime,
            ianaTimeZoneId = ianaTimeZoneId,
            preferredOffset = preferredOffset,
            explicitOffset = explicitOffset,
        )
    } catch (exception: AmbiguousLocalTimeException) {
        mutableMessage.value = "The clocks went back and that time happened twice. Choose which one it was."
        null
    } catch (_: NonexistentLocalTimeException) {
        mutableMessage.value = "The clocks went forward and skipped that time. Choose another."
        null
    } catch (_: InvalidLocalTimeOffsetException) {
        mutableMessage.value = "That time could not be read. Choose it again."
        null
    } catch (_: DateTimeException) {
        mutableMessage.value = "That time could not be read. Choose it again."
        null
    }

    private fun selectedSleepRepository(): SleepRepository =
        when (uiState.value.settings.dataMode) {
            DataMode.FIXTURE -> container.fixtureSleepRepository
            DataMode.HEALTH_CONNECT -> container.healthConnectRepository
        }

    companion object {
        val INPUT_FORMATTER: DateTimeFormatter = DateTimeFormatter.ofPattern("uuuu-MM-dd HH:mm")
        private val CORRECTION_INPUT_FORMATTER: DateTimeFormatter = DateTimeFormatterBuilder()
            .parseStrict()
            .append(INPUT_FORMATTER)
            .optionalStart()
            .appendPattern(":ss")
            .appendFraction(java.time.temporal.ChronoField.NANO_OF_SECOND, 0, 9, true)
            .optionalEnd()
            .optionalStart()
            .appendLiteral(' ')
            .appendOffset("+HH:MM", "Z")
            .optionalEnd()
            .toFormatter()
            .withResolverStyle(ResolverStyle.STRICT)

        fun factory(container: AppDependencies): ViewModelProvider.Factory =
            object : ViewModelProvider.Factory {
                @Suppress("UNCHECKED_CAST")
                override fun <T : ViewModel> create(modelClass: Class<T>): T =
                    AppViewModel(container) as T
            }

        private fun effectiveEpisodes(
            episodes: List<SleepEpisode>,
            activeCorrections: Map<String, SleepCorrection>,
        ): List<EffectiveSleepEpisode> =
            SleepCorrectionPolicy.effectiveAll(episodes, activeCorrections)
                .sortedByDescending { it.start }

        private fun reviewsForEpisodes(
            episodes: List<SleepEpisode>,
            reviews: List<SleepCorrectionReview>,
        ): List<SleepCorrectionReview> {
            val currentIds = episodes.mapTo(HashSet(), SleepEpisode::id)
            return reviews.filter { it.currentEpisodeId in currentIds }
        }
    }
}
