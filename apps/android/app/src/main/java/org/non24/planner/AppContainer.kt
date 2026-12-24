package org.non24.planner

import android.content.Context
import android.os.Build
import android.provider.Settings
import kotlinx.coroutines.flow.StateFlow
import org.non24.planner.data.AndroidHealthConnectClientAdapter
import org.non24.planner.data.AndroidBackgroundSyncScheduler
import org.non24.planner.data.BackgroundSyncScheduler
import org.non24.planner.data.EvidenceSyncCoordinator
import org.non24.planner.data.SQLiteSyncReplicaStore
import org.non24.planner.data.BackendSyncRepository
import org.non24.planner.data.HttpBackendSyncClient
import org.non24.planner.data.SQLiteSyncOutboxStore
import org.non24.planner.data.SharedPreferencesSyncConfigStore
import org.non24.planner.data.SyncStatus
import org.non24.planner.data.DurableLocalDataState
import org.non24.planner.data.EstimateRepository
import org.non24.planner.data.FixtureSleepRepository
import org.non24.planner.data.HealthConnectSleepRepository
import org.non24.planner.data.HealthConnectRepository
import org.non24.planner.data.LocalMedicationRepository
import org.non24.planner.data.LocalUserDataRepository
import org.non24.planner.data.MedicationRepository
import org.non24.planner.data.SQLiteLocalUserDataStore
import org.non24.planner.data.SharedPreferencesSettingsRepository
import org.non24.planner.data.SharedPreferencesHistoryMark
import org.non24.planner.data.SharedPreferencesSleepMarkStore
import org.non24.planner.data.SettingsChoiceKeeper
import org.non24.planner.data.SleepRepository
import org.non24.planner.data.SettingsRepository
import org.non24.planner.data.fixtureEstimateRepository
import org.non24.planner.data.fixtureSleepEpisodes
import org.non24.planner.data.TimeRequestNotifier
import org.non24.planner.notices.AndroidNoticePoster
import org.non24.planner.notices.SharedPreferencesNoticeCursorStore

interface AppDependencies {
    val backgroundScheduler: BackgroundSyncScheduler
    val evidenceSync: EvidenceSyncCoordinator
    val settingsRepository: SettingsRepository
    val fixtureSleepRepository: SleepRepository
    val fixtureEstimateRepository: EstimateRepository
    val healthConnectRepository: HealthConnectRepository
    val medicationRepository: MedicationRepository
    val localDataState: StateFlow<DurableLocalDataState>

    /** Off until the phone is connected; without a computer the app still works. */
    val syncStatus: StateFlow<SyncStatus>

    val backendSyncRepository: BackendSyncRepository

    val timeRequestNotifier: TimeRequestNotifier

    /** What this phone is called, for the list of devices on the owner's computer. */
    val phoneName: String get() = "Android phone"

    suspend fun initializeLocalUserData()
}

class AppContainer(context: Context) : AppDependencies {
    private val applicationContext = context.applicationContext
    private val fixtureEpisodes = fixtureSleepEpisodes()
    private val localDataStore = SQLiteLocalUserDataStore(applicationContext)
    private val localUserDataRepository = LocalUserDataRepository(
        localDataStore,
        staticSleepEpisodes = fixtureEpisodes,
    )

    override val settingsRepository = SharedPreferencesSettingsRepository(applicationContext)
    override val fixtureSleepRepository: SleepRepository =
        FixtureSleepRepository(localUserDataRepository, fixtureEpisodes)
    override val fixtureEstimateRepository = fixtureEstimateRepository()
    override val healthConnectRepository: HealthConnectRepository = HealthConnectSleepRepository(
        AndroidHealthConnectClientAdapter(applicationContext),
        localUserDataRepository,
        history = SharedPreferencesHistoryMark(applicationContext),
    )
    override val phoneName: String
        get() = Settings.Global.getString(applicationContext.contentResolver, Settings.Global.DEVICE_NAME)
            ?.trim()?.take(60)?.takeIf(String::isNotEmpty) ?: Build.MODEL
    override val medicationRepository: MedicationRepository = LocalMedicationRepository(localUserDataRepository)
    override val localDataState: StateFlow<DurableLocalDataState> = localUserDataRepository.state

    // The outbox shares the app database so an erasure removes a queued record
    // and the episode it came from together.
    override val backendSyncRepository = BackendSyncRepository(
        outbox = SQLiteSyncOutboxStore(
            readable = { localDataStore.readableDatabase },
            writable = { localDataStore.writableDatabase },
        ),
        configStore = SharedPreferencesSyncConfigStore(applicationContext),
        client = HttpBackendSyncClient(),
        replica = SQLiteSyncReplicaStore { localDataStore.writableDatabase },
        onRecordsChanged = localUserDataRepository::reloadAfterSync,
        choices = SettingsChoiceKeeper(settingsRepository),
        marks = SharedPreferencesSleepMarkStore(applicationContext),
    )
    override val syncStatus: StateFlow<SyncStatus> = backendSyncRepository.status
    private val noticePoster = AndroidNoticePoster(applicationContext)
    override val timeRequestNotifier = TimeRequestNotifier(
        configStore = SharedPreferencesSyncConfigStore(applicationContext),
        client = HttpBackendSyncClient(),
        cursors = SharedPreferencesNoticeCursorStore(applicationContext),
        poster = noticePoster,
    )
    override val backgroundScheduler: BackgroundSyncScheduler = AndroidBackgroundSyncScheduler(applicationContext)
    override val evidenceSync = EvidenceSyncCoordinator(
        settingsRepository, healthConnectRepository, backendSyncRepository,
        backgroundScheduler, ::initializeLocalUserData,
    )

    override suspend fun initializeLocalUserData() {
        localUserDataRepository.initialize()
        backendSyncRepository.initialise()
    }
}
