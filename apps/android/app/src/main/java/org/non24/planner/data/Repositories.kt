package org.non24.planner.data

import kotlinx.coroutines.flow.StateFlow
import org.non24.planner.domain.AppSettings
import org.non24.planner.domain.EstimateSnapshot
import org.non24.planner.domain.HealthConnectAvailability
import org.non24.planner.domain.HealthPermissionState
import org.non24.planner.domain.MedicationEvent
import org.non24.planner.domain.SleepCorrection
import org.non24.planner.domain.SleepCorrectionReview
import org.non24.planner.domain.SleepEpisode

interface SleepRepository {
    val sourceEpisodes: StateFlow<List<SleepEpisode>>
    val activeCorrections: StateFlow<Map<String, SleepCorrection>>
    val correctionReviews: StateFlow<List<SleepCorrectionReview>>

    suspend fun refresh()

    suspend fun appendCorrection(correction: SleepCorrection): Result<Unit>
}

interface EstimateRepository {
    val estimate: StateFlow<EstimateSnapshot?>
}

interface MedicationRepository {
    val events: StateFlow<List<MedicationEvent>>

    suspend fun append(event: MedicationEvent)
}

interface SettingsRepository {
    val settings: StateFlow<AppSettings>

    suspend fun update(transform: (AppSettings) -> AppSettings)
}

interface HealthConnectRepository : SleepRepository {
    val backgroundReadState: StateFlow<org.non24.planner.domain.BackgroundReadState>
    val availability: StateFlow<HealthConnectAvailability>
    val permissionState: StateFlow<HealthPermissionState>
    val requiredPermissions: Set<String>

    /** What the setup asks for at once: sleep, and where this phone has them, past data and reading while closed. */
    val wantedPermissions: Set<String> get() = requiredPermissions
    val lastRefreshError: StateFlow<String?>

    /** What the newest check of Health Connect found, for the source report (ADR-0054). */
    val lastCheck: StateFlow<SourceCheck?>

    /** The newest read that completed, which says what Health Connect no longer has (ADR-0072). */
    val lastCompleteRead: StateFlow<CompleteRead?> get() = noCompleteRead

    suspend fun refreshPermissionState()

    suspend fun onPermissionResult(grantedPermissions: Set<String>)
}
