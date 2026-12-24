package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"non24.app/core/civilfmt"
	"non24.app/core/domain"
	"non24.app/core/estimation"
	"non24.app/core/freshness"
	"non24.app/core/ingest"
	"non24.app/core/outlook"
	"non24.app/core/platform/activity"
	"non24.app/core/recompute"
	"non24.app/core/scheduling"
	"non24.app/core/sleepv1"
	storage "non24.app/core/storage/sqlite"
	"non24.app/desktop/internal/calendaraccounts"
	"non24.app/desktop/internal/localagent"
	"non24.app/desktop/internal/shell"
	"non24.app/desktop/platform/autostart"
	"non24.app/desktop/platform/tray"
	"non24.app/server/local"
)

const (
	disclaimer    = "The forecast is worked out from the sleep you recorded. It is not medical advice."
	deleteConfirm = "DELETE"

	// removeConfirm is typed back to remove what was brought in from
	// elsewhere and can be brought in again: a calendar, an export's activity.
	removeConfirm = "REMOVE"
)

var saveSleepDataDialog = shell.SaveFileDialog

type App struct {
	ctx               context.Context
	analysisMu        sync.Mutex
	analysisWorker    *recompute.Worker
	analysisStop      chan struct{}
	analysisDone      <-chan struct{}
	analysisEstimator estimation.Estimator
	// analysisUpdated observes each analysis-updated announcement (tests).
	analysisUpdated func()
	serviceMu       sync.Mutex
	window          desktopWindow
	startupMu       sync.Mutex
	startupControl  autostart.Controller
	closing         atomic.Bool
	collector       *ingest.Manager
	activityMu      sync.Mutex
	activitySource  ingest.Collector
	activityStarted bool
	activityClosed  bool
	activityError   string
	// powerLogSource reads Windows' power log; nil selects the build's
	// reader (ADR-0060). powerLogError is guarded by activityMu.
	powerLogSource activity.PowerLog
	powerLogReader periodicWorker
	powerLogError  string
	// storageCryptSource stands in for Windows file encryption in tests, and
	// storageEncryptionProblem is what applying the choice at start could
	// not do (ADR-0063).
	storageCryptSource       fileCrypt
	storageEncryptionProblem string
	computerNightsMu         sync.Mutex
	computerNights           cachedNights
	tray                     tray.Controller
	store                    *storage.Store
	storeErr                 error
	configDir                string
	calendarHTTPClient       calendarHTTPDoer
	backendHTTPMu            sync.Mutex
	backendHTTPClients       map[string]*http.Client // by the server's certificate
	backendSyncMu            sync.Mutex
	backendConfigMu          sync.RWMutex
	backendRunMu             sync.Mutex
	backendRunCancel         context.CancelFunc
	backendOutage            backendOutage
	// ownServerRunning is ZeitBoard's own server, started when first needed
	// (ADR-0089).
	ownServerMu      sync.Mutex
	ownServerRunning *local.Server
	lookedForServer  time.Time // guarded by backendSyncMu
	background       periodicWorker
	calendarWriter   periodicWorker
	// calendarSubscriber refreshes subscribed calendars every hour, through
	// calendarSubscriptionClient when one is set (ADR-0062).
	calendarSubscriber         periodicWorker
	calendarSubscriptionClient calendarHTTPDoer
	// calendarAccountsMu guards the one sign-in waiting for the browser and
	// the access tokens held for their hour, and calendarRefreshMu has
	// refreshes take turns (ADR-0064). calendarAccountEndpoints and
	// calendarAccountHTTP stand in for the providers in tests.
	calendarAccountsMu       sync.Mutex
	calendarRefreshMu        sync.Mutex
	calendarSignInCancel     context.CancelFunc
	calendarAccessTokens     map[string]calendaraccounts.Token
	calendarAccountEndpoints func(calendaraccounts.Provider) calendaraccounts.Endpoints
	calendarAccountHTTP      calendaraccounts.Doer
	// chatGPTSignInMu guards the one ChatGPT sign-in waiting for the browser
	// (ADR-0066).
	chatGPTSignInMu     sync.Mutex
	chatGPTSignInCancel context.CancelFunc
	chatGPTSignInPage   string
	// assistantMu guards the way to stop the message now being answered.
	assistantMu   sync.Mutex
	assistantStop context.CancelFunc
	// updateMu guards what is known of newer versions.
	updateMu     sync.Mutex
	updateLooker periodicWorker
	// restart has ZeitBoard start again once it has ended.
	restart atomic.Bool
	// saidItGoesOn is that the person was told once, in this run, that closing
	// the window did not end ZeitBoard. The window's lock guards it.
	saidItGoesOn bool
	// backupChosen is the backup its owner chose and has not opened yet.
	backupMu     sync.Mutex
	backupChosen *chosenBackup
	// sleepFile is the file its owner is looking at before bringing it in.
	sleepFileMu sync.Mutex
	sleepFile   *pendingSleepFile
	// accountActivityMu guards the export being previewed and the nights
	// worked out from the kept activity (ADR-0059).
	accountActivityMu      sync.Mutex
	accountActivityPending *pendingAccountActivity
	accountActivityNights  cachedNights
	nowFn                  func() time.Time
	reminderMu             sync.RWMutex
	reminderCancel         context.CancelFunc
	reminderDone           chan struct{}
	reminderRunning        bool
	reminderLastError      string
	localAgentMu           sync.RWMutex
	localAgent             *localagent.Endpoint
	localAgentErr          string
	appearanceMu           sync.RWMutex
	appearance             LocalAppearanceStateDTO
	appearanceRevision     uint64
	appearancePersisted    bool
	appearanceErr          string
	reachingMu             sync.RWMutex
	reaching               ReachingHoursDTO
	reachingRevision       uint64
	reachingErr            string
	// statusMu guards reporting a status and the owner's choices about it.
	statusMu       sync.Mutex
	statusSettings StatusSettingsDTO
	statusRevision uint64

	// paceMu guards how full the planner may make a day.
	paceMu sync.Mutex
	pace   PlanningPaceDTO

	// setupMu guards how far the setup has come. setupState stands in for its
	// file where there is no data folder.
	setupMu    sync.Mutex
	setupState *setupState
	// noticesMu guards the notes the owner closed.
	noticesMu       sync.Mutex
	closedNotices   []string
	noticesRevision uint64

	regionalMu       sync.RWMutex
	regional         RegionalSettingsDTO
	regionalRevision uint64
	regionalErr      string
	systemClock      civilfmt.Clock
}

type RefusalDTO struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type OverviewDTO struct {
	EstimateSource           string               `json:"estimateSource"`
	Status                   string               `json:"status"`
	Empty                    bool                 `json:"empty"`
	Refusal                  *RefusalDTO          `json:"refusal,omitempty"`
	CurrentEstimatedState    string               `json:"currentEstimatedState"`
	TimeSinceWake            string               `json:"timeSinceWake"`
	PredictedNextSleepWindow string               `json:"predictedNextSleepWindow"`
	DriftEstimate            string               `json:"driftEstimate"`
	Confidence               string               `json:"confidence"`
	ConfidenceReasons        []string             `json:"confidenceReasons"`
	NextUsefulTaskWindow     string               `json:"nextUsefulTaskWindow"`
	SharingStatus            string               `json:"sharingStatus"`
	MedicationEvents         []MedicationEventDTO `json:"medicationEvents"`
	FixtureMode              bool                 `json:"fixtureMode"`
	Disclaimer               string               `json:"disclaimer"`
	UpdatedLabel             string               `json:"updatedLabel"`

	// Freshness carries the shared policy's verdict on whether the
	// current-state claim above may be trusted. The desktop previously had no
	// such concept: "Likely awake" was the default whenever the newest stored
	// sleep interval did not contain now, so it survived indefinitely.
	Freshness FreshnessDTO `json:"freshness"`

	// Progress counts the way to an estimate while there is none: the nights
	// that count toward one, and how many it needs. After a gap or a jump they
	// are the nights since. It is absent once there is an estimate, and for a
	// refusal that more nights alone do not resolve.
	Progress *EstimateProgressDTO `json:"progress,omitempty"`

	// ForecastNote is what the owner should know about this forecast, as every
	// surface says it: that their last sleeps began far from the rhythm.
	ForecastNote string `json:"forecastNote,omitempty"`
}

type EstimateProgressDTO struct {
	Nights int `json:"nights"`
	Needed int `json:"needed"`
}

// FreshnessDTO mirrors core/freshness for the UI. It is the same verdict the
// server projection and the availability portal use.
type FreshnessDTO struct {
	State       string `json:"state"`
	Reason      string `json:"reason,omitempty"`
	Explanation string `json:"explanation"`
	AgeLabel    string `json:"ageLabel,omitempty"`
	Trusted     bool   `json:"trusted"`
}

type MedicationEventDTO struct {
	Medication     string `json:"medication"`
	CivilTime      string `json:"civilTime"`
	RelativeToWake string `json:"relativeToWake"`
}

type ProposalDTO struct {
	ID string `json:"id"`
	// TaskID is the task the time is for.
	TaskID string `json:"taskId"`
	Origin string `json:"origin"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	To     string `json:"to"`
	// StartAt and EndAt are the exact block, so a card can say "Tonight 9:30
	// – 10:00 PM" instead of repeating the full dated range.
	StartAt          string   `json:"startAt,omitempty"`
	EndAt            string   `json:"endAt,omitempty"`
	RhythmContext    string   `json:"rhythmContext"`
	Confidence       string   `json:"confidence"`
	ExplanationCodes []string `json:"explanationCodes"`
	ReasonLabels     []string `json:"reasonLabels"`
	CreatedLabel     string   `json:"createdLabel"`
	Decision         string   `json:"decision"`
	CanUndo          bool     `json:"canUndo"`
}

type UnplacedDTO struct {
	TaskID     string `json:"taskId"`
	Title      string `json:"title"`
	Reason     string `json:"reason"`
	ReasonCode string `json:"reasonCode"`
	NextAction string `json:"nextAction"`
}

type ProposalsDTO struct {
	TaskConflicts       []TaskConflictDTO        `json:"taskConflicts"`
	TaskConflictHistory []TaskConflictHistoryDTO `json:"taskConflictHistory"`
	Status              string                   `json:"status"`
	Refusal             *RefusalDTO              `json:"refusal,omitempty"`
	FixtureMode         bool                     `json:"fixtureMode"`
	Proposals           []ProposalDTO            `json:"proposals"`
	Unplaced            []UnplacedDTO            `json:"unplaced"`
}

type SleepEntryInput struct {
	StartLocal     string `json:"startLocal"`
	EndLocal       string `json:"endLocal"`
	ZoneID         string `json:"zoneId"`
	Classification string `json:"classification"`
}

type SleepCorrectionInput struct {
	ReviewToken    string `json:"reviewToken"`
	Excluded       bool   `json:"excluded"`
	ObservationID  string `json:"observationId"`
	StartLocal     string `json:"startLocal"`
	EndLocal       string `json:"endLocal"`
	ZoneID         string `json:"zoneId"`
	Classification string `json:"classification"`
}

type SleepSuppressInput struct {
	ReviewToken   string `json:"reviewToken"`
	ObservationID string `json:"observationId"`
}

type SleepDeleteInput struct {
	ObservationID string `json:"observationId"`
	Confirmation  string `json:"confirmation"`
}

type SleepDeleteAllInput struct {
	Confirmation string `json:"confirmation"`
}

type SleepEntriesDTO struct {
	Status  string          `json:"status"`
	Empty   bool            `json:"empty"`
	Message string          `json:"message"`
	Entries []SleepEntryDTO `json:"entries"`
}

type SleepDataExportDTO struct {
	FileName         string `json:"fileName"`
	JSON             string `json:"json"`
	GeneratedLabel   string `json:"generatedLabel"`
	ObservationCount int    `json:"observationCount"`
	CorrectionCount  int    `json:"correctionCount"`
}

type SleepDataExportSummaryDTO struct {
	FileName         string `json:"fileName"`
	GeneratedLabel   string `json:"generatedLabel"`
	ObservationCount int    `json:"observationCount"`
	CorrectionCount  int    `json:"correctionCount"`
	Preview          string `json:"preview"`
	PreviewTruncated bool   `json:"previewTruncated"`
	Saved            bool   `json:"saved"`
	Canceled         bool   `json:"canceled"`
}

type SleepEntryDTO struct {
	ReviewToken             string               `json:"reviewToken"`
	NeedsReview             bool                 `json:"needsReview"`
	SourceWindowLabel       string               `json:"sourceWindowLabel"`
	ActiveEdits             []SleepCorrectionDTO `json:"activeEdits"`
	CanUndo                 bool                 `json:"canUndo"`
	ObservationID           string               `json:"observationId"`
	StartLocal              string               `json:"startLocal"`
	EndLocal                string               `json:"endLocal"`
	StartLabel              string               `json:"startLabel"`
	EndLabel                string               `json:"endLabel"`
	ZoneID                  string               `json:"zoneId"`
	Classification          string               `json:"classification"`
	EffectiveStartLocal     string               `json:"effectiveStartLocal"`
	EffectiveEndLocal       string               `json:"effectiveEndLocal"`
	EffectiveStartLabel     string               `json:"effectiveStartLabel"`
	EffectiveEndLabel       string               `json:"effectiveEndLabel"`
	EffectiveClassification string               `json:"effectiveClassification"`
	DurationLabel           string               `json:"durationLabel"`
	Suppressed              bool                 `json:"suppressed"`
	SourceLabel             string               `json:"sourceLabel"`
	ProvenanceLabel         string               `json:"provenanceLabel"`
	History                 []SleepCorrectionDTO `json:"history"`
	// RemovedAtSource says the provider that reported the night has since
	// deleted it (ADR-0072). It is kept, and left out unless the owner's own
	// correction stands on it.
	RemovedAtSource bool `json:"removedAtSource"`
	// RecordedAway says in words how far from the home clock a night away
	// was recorded (ADR-0073). Empty for a night at home.
	RecordedAway string `json:"recordedAway,omitempty"`
}

type SleepCorrectionDTO struct {
	CorrectionID            string   `json:"correctionId"`
	SupersedesCorrectionIDs []string `json:"supersedesCorrectionIds,omitempty"`
	CreatedLabel            string   `json:"createdLabel"`
	Reason                  string   `json:"reason"`
	Summary                 string   `json:"summary"`
}

type localEstimateState struct {
	ComputedAt time.Time
	ChangedAt  time.Time
	Status     string
	Message    string
	Sessions   []domain.SleepSession
	Estimate   domain.PhaseEstimate
	Refusal    *estimation.EstimationRefusal
}

func NewApp() *App {
	store, encryptionProblem, err := openDesktopStore()
	app := newAppWithStore(store, err)
	app.storageEncryptionProblem = encryptionProblem
	if dir, dirErr := desktopDataDir(); dirErr == nil {
		app.configDir = dir
		if appearanceErr := app.loadAppearanceFromDisk(); appearanceErr != nil {
			app.appearanceErr = "Your display settings could not be read, so this window keeps the ones it has."
		}
		if reachingErr := app.loadReachingFromDisk(); reachingErr != nil {
			app.reachingErr = "Your list of people and places could not be read, so typical office hours are used."
		}
	} else if app.storeErr == nil {
		app.storeErr = dirErr
	}
	// The clock is put in use even without a data directory: it is then the
	// computer's own.
	app.startClock()
	// A choice another device made while this one was closed is in use from
	// the first window (ADR-0074).
	_, _ = app.followSharedSettings(context.Background())
	return app
}

func newAppWithStore(store *storage.Store, storeErr error) *App {
	return &App{
		window:             newDesktopWindow(),
		tray:               tray.New(panelIcon),
		store:              store,
		storeErr:           storeErr,
		calendarHTTPClient: newCalendarHTTPClient(),
		reaching:           defaultReachingHours(localZoneID()),
		regional:           defaultRegionalSettings(),
		nowFn:              time.Now,
		appearance:         defaultLocalAppearanceState(),
	}
}

func (a *App) currentTime() time.Time {
	if a.nowFn != nil {
		return a.nowFn()
	}
	return time.Now()
}

func (a *App) applicationContext() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

// openDesktopStore opens the local store, first bringing the data folder in
// line with the owner's choice to encrypt it (ADR-0063): Windows encrypts only
// a file nothing has open. What it could not do is returned to be shown, and
// the store opens either way.
func openDesktopStore() (*storage.Store, string, error) {
	dir, err := desktopDataDir()
	if err != nil {
		return nil, "", err
	}
	// The directory restriction is inherited by everything created inside it,
	// including the write-ahead log SQLite makes on the first write.
	if err := ensurePrivateDir(dir); err != nil {
		return nil, "", err
	}
	if err := finishRestore(dir); err != nil {
		return nil, "", errors.New("The backup could not be put in place. Close other programs that may be using ZeitBoard's folder, then open ZeitBoard again.")
	}
	problem := ""
	if err := applyStorageEncryption(dir, windowsFileCrypt{}); err != nil {
		problem = err.Error()
	}
	store, err := storage.Open(filepath.Join(dir, desktopDatabaseFile))
	return store, problem, err
}

func (a *App) startup(ctx context.Context) {
	a.serviceMu.Lock()
	defer a.serviceMu.Unlock()
	if a.closing.Load() {
		// An update asked us to quit before the toolkit could hear it.
		a.leave(ctx)
		return
	}
	a.ctx = ctx
	a.startLocalAnalysis()
	a.startActivityService(ctx)
	a.startPowerLogReader(ctx)
	a.startDesktopBackground(ctx, desktopBackgroundInterval)
	a.startCalendarWriter(ctx)
	a.startCalendarSubscriptions(ctx)
	a.startUpdateLooker(ctx)
	a.startLocalAgent(ctx)
	a.startDesktopTray(ctx)
}

func (a *App) shutdown(ctx context.Context) {
	a.closing.Store(true)
	a.serviceMu.Lock()
	defer a.serviceMu.Unlock()
	a.stopDesktopBackground()
	a.powerLogReader.stop()
	a.calendarWriter.stop()
	a.calendarSubscriber.stop()
	a.updateLooker.stop()
	a.stopMedicationReminderService()
	a.stopLocalAgent(ctx)
	a.stopLocalAnalysis()
	a.closeBackendHTTPClients()
	a.stopOwnServer()
	_ = a.tray.Stop()
	a.stopActivityService(ctx)
	if a.store != nil {
		_ = a.store.Close()
	}
}

func (a *App) AddSleepEntry(input SleepEntryInput) (SleepEntryDTO, error) {
	defer a.requestLocalAnalysis(recompute.ReasonEvidence)
	store, err := a.requireStore()
	if err != nil {
		return SleepEntryDTO{}, err
	}
	start, end, zoneID, classification, err := parseSleepInput(input)
	if err != nil {
		return SleepEntryDTO{}, err
	}
	now := time.Now().UTC()
	record := storage.SleepObservationRecord{
		ObservationID: newLocalID("obs_sleep"),
		Kind:          storage.SleepKindEpisode,
		StartAt:       start,
		EndAt:         end,
		ZoneID:        zoneID,
		Sleep:         storage.SleepObservationDetails{Classification: classification},
		Provenance: storage.SleepObservationProvenance{
			AcquisitionMethod: storage.ProvenanceAcquisitionManual,
			EvidenceStatus:    storage.ProvenanceEvidenceUserReported,
			RecordedAt:        now,
			SourceRecordID:    "desktop-manual",
		},
	}
	if err := store.AppendSleepObservation(a.applicationContext(), record); err != nil {
		return SleepEntryDTO{}, err
	}
	return a.sleepEntryByID(record.ObservationID)
}

func (a *App) ExportSleepData() (SleepDataExportDTO, error) {
	payload, err := a.sleepDataExportPayload(a.applicationContext())
	if err != nil {
		return SleepDataExportDTO{}, err
	}
	return SleepDataExportDTO{
		FileName:         payload.fileName,
		JSON:             string(payload.encoded),
		GeneratedLabel:   payload.generatedLabel,
		ObservationCount: payload.observationCount,
		CorrectionCount:  payload.correctionCount,
	}, nil
}

// SaveSleepDataExport keeps the unbounded contract payload on the Go side of
// the Wails bridge. The renderer receives only bounded display metadata.
func (a *App) SaveSleepDataExport() (SleepDataExportSummaryDTO, error) {
	payload, err := a.sleepDataExportPayload(a.applicationContext())
	if err != nil {
		return SleepDataExportSummaryDTO{}, err
	}
	preview, truncated := utf8Preview(payload.encoded, 512)
	summary := SleepDataExportSummaryDTO{
		FileName:         payload.fileName,
		GeneratedLabel:   payload.generatedLabel,
		ObservationCount: payload.observationCount,
		CorrectionCount:  payload.correctionCount,
		Preview:          preview,
		PreviewTruncated: truncated,
	}
	path, err := saveSleepDataDialog(a.applicationContext(), shell.SaveDialogOptions{
		Title:           "Export sleep data",
		DefaultFilename: payload.fileName,
		Filters: []shell.FileFilter{{
			DisplayName: "JSON files (*.json)",
			Pattern:     "*.json",
		}},
	})
	if err != nil {
		return SleepDataExportSummaryDTO{}, fmt.Errorf("select sleep export destination: %w", err)
	}
	if path == "" {
		summary.Canceled = true
		return summary, nil
	}
	if err := writePrivateFileAtomic(path, payload.encoded); err != nil {
		return SleepDataExportSummaryDTO{}, fmt.Errorf("write sleep export: %w", err)
	}
	summary.FileName = filepath.Base(path)
	summary.Saved = true
	return summary, nil
}

type sleepDataExportPayload struct {
	fileName         string
	encoded          []byte
	generatedLabel   string
	observationCount int
	correctionCount  int
}

func (a *App) sleepDataExportPayload(ctx context.Context) (sleepDataExportPayload, error) {
	store, err := a.requireStore()
	if err != nil {
		return sleepDataExportPayload{}, err
	}
	exported, err := store.ExportSleepData(ctx)
	if err != nil {
		return sleepDataExportPayload{}, err
	}
	encoded, err := json.MarshalIndent(exported, "", "  ")
	if err != nil {
		return sleepDataExportPayload{}, err
	}
	return sleepDataExportPayload{
		fileName:         "zeitboard-sleep-export-" + exported.GeneratedAt.Format("20060102-150405") + ".json",
		encoded:          encoded,
		generatedLabel:   displayClock().Format(exported.GeneratedAt.Local(), "Jan 2, 2006, 3:04 PM"),
		observationCount: len(exported.ObservationSet.Observations),
		correctionCount:  len(exported.CorrectionSet.Corrections),
	}, nil
}

func utf8Preview(value []byte, maxRunes int) (string, bool) {
	end := 0
	for count := 0; end < len(value) && count < maxRunes; count++ {
		_, size := utf8.DecodeRune(value[end:])
		end += size
	}
	return string(value[:end]), end < len(value)
}

// sleepErased follows an erasure: the forecast is worked out again without what
// is gone, and the server and other devices are told now, not at the next minute.
func (a *App) sleepErased() {
	a.requestLocalAnalysis(recompute.ReasonErasure)
	a.wakeDesktopBackground()
}

// DeleteSleepObservation erases one night for good. The views re-read their
// own pages.
func (a *App) DeleteSleepObservation(input SleepDeleteInput) error {
	defer a.sleepErased()
	if err := requireDeleteConfirmation(input.Confirmation); err != nil {
		return err
	}
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return store.DeleteSleepObservation(a.applicationContext(), input.ObservationID)
}

func (a *App) DeleteAllSleepData(input SleepDeleteAllInput) error {
	defer a.sleepErased()
	if err := requireDeleteConfirmation(input.Confirmation); err != nil {
		return err
	}
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	return store.DeleteAllSleepData(a.applicationContext())
}

func (a *App) CorrectSleepEntry(input SleepCorrectionInput) (SleepEntryDTO, error) {
	defer a.requestLocalAnalysis(recompute.ReasonEvidence)
	store, err := a.requireStore()
	if err != nil {
		return SleepEntryDTO{}, err
	}
	start, end, _, classification, err := parseSleepInput(SleepEntryInput{
		StartLocal:     input.StartLocal,
		EndLocal:       input.EndLocal,
		ZoneID:         input.ZoneID,
		Classification: input.Classification,
	})
	if err != nil {
		return SleepEntryDTO{}, err
	}
	review, err := store.SleepReview(a.applicationContext(), input.ObservationID)
	if err != nil {
		return SleepEntryDTO{}, err
	}
	if input.ReviewToken != review.Token() {
		return SleepEntryDTO{}, errors.New("This night changed meanwhile. Open it again before you save.")
	}
	if input.ZoneID != review.Observation.ZoneID {
		return SleepEntryDTO{}, errors.New("A correction has to be in the time zone the night was recorded in.")
	}
	record := storage.SleepCorrectionRecord{
		CorrectionID:            newLocalID("corr_sleep"),
		TargetObservationID:     input.ObservationID,
		SupersedesCorrectionIDs: review.CorrectionIDs(),
		BasedOnSourceRevision:   &review.SourceRevision,
		AcquisitionMethod:       storage.ProvenanceAcquisitionManual,
		CreatedAt:               time.Now().UTC(),
		Reason:                  storage.CorrectionReasonUserEdit,
		Changes: storage.SleepCorrectionChanges{
			StartAt:             &start,
			EndAt:               &end,
			SleepClassification: &classification,
			Excluded:            &input.Excluded,
		},
	}
	if err := store.AppendSleepCorrection(a.applicationContext(), record); err != nil {
		return SleepEntryDTO{}, err
	}
	return a.sleepEntryByID(input.ObservationID)
}

func (a *App) SuppressSleepEntry(input SleepSuppressInput) (SleepEntryDTO, error) {
	defer a.requestLocalAnalysis(recompute.ReasonEvidence)
	store, err := a.requireStore()
	if err != nil {
		return SleepEntryDTO{}, err
	}
	review, err := store.SleepReview(a.applicationContext(), input.ObservationID)
	if err != nil {
		return SleepEntryDTO{}, err
	}
	if input.ReviewToken != review.Token() || review.NeedsReview {
		return SleepEntryDTO{}, errors.New("This night has changes that disagree. Choose the times to keep before you leave it out.")
	}
	interval := review.Effective.Intervals[0].Interval
	start, end, classification := interval.Start.UTC, interval.End.UTC, string(review.Effective.EffectiveClassification())
	excluded := true
	record := storage.SleepCorrectionRecord{
		CorrectionID:            newLocalID("corr_sleep"),
		TargetObservationID:     input.ObservationID,
		SupersedesCorrectionIDs: review.CorrectionIDs(),
		BasedOnSourceRevision:   &review.SourceRevision,
		AcquisitionMethod:       storage.ProvenanceAcquisitionManual,
		CreatedAt:               time.Now().UTC(),
		Reason:                  storage.CorrectionReasonUserEdit,
		Changes: storage.SleepCorrectionChanges{
			StartAt:             &start,
			EndAt:               &end,
			SleepClassification: &classification,
			Excluded:            &excluded,
		},
	}
	if err := store.AppendSleepCorrection(a.applicationContext(), record); err != nil {
		return SleepEntryDTO{}, err
	}
	return a.sleepEntryByID(input.ObservationID)
}

func (a *App) GetOverview() (OverviewDTO, error) {
	ctx := a.applicationContext()
	now := a.currentTime().UTC()
	if overview, ok := a.serverOverview(ctx, now); ok {
		// The server's overview contract carries no freshness verdict, and
		// without one Home can never state what is happening now. The same
		// records are synced here, so their age is judged here.
		state, err := a.localEstimate(ctx, now)
		if err != nil {
			return OverviewDTO{}, err
		}
		overview.Freshness = freshnessDTO(assessFreshness(state, now))
		// Nor does it carry these two, which the same records also give here.
		if overview.Status == "estimated" {
			overview.ForecastNote = estimation.ForecastNote(state.Estimate)
		} else {
			overview.Progress = estimateProgress(state)
		}
		return overview, nil
	}
	return a.localOverview(ctx, now)
}

func (a *App) localOverview(ctx context.Context, now time.Time) (OverviewDTO, error) {
	state, err := a.localEstimate(ctx, now)
	if err != nil {
		return OverviewDTO{}, err
	}
	if state.Status != "estimated" {
		return overviewUnavailable(state, now), nil
	}
	latest, ok := latestPrincipalSession(state.Sessions)
	if !ok {
		return overviewUnavailable(localEstimateState{
			Status:  "refused",
			Message: nightsNeeded,
			Refusal: &estimation.EstimationRefusal{
				Code:            estimation.RefusalInsufficientData,
				Message:         nightsNeeded,
				MinimumEpisodes: estimation.DefaultConfig().MinimumEpisodes,
			},
		}, now), nil
	}
	interval := latest.Intervals[0].Interval
	lastWake := interval.End
	nextSleep := state.Estimate.PredictedSleepWindows[0].Interval

	// Decide whether a current-state claim is permitted at all before
	// composing one. The shared policy keys on the age of the evidence, not on
	// when the background snapshot was refreshed. Reassess at the reader's
	// actual instant so a screen never extends a freshness deadline.
	assessment := assessFreshness(state, now)

	currentState := map[string]string{
		presenceAwake: "Likely awake", presenceAsleep: "Likely asleep", presenceUnknown: "Unknown",
	}[presenceNow(latest, assessment, now)]
	timeSinceWake := "Not available"
	if interval.Contains(now) {
		timeSinceWake = "Your latest sleep is still going on"
	} else if now.After(lastWake.UTC) {
		timeSinceWake = formatDuration(now.Sub(lastWake.UTC))
	}
	currentAvailability := domain.AvailabilityWindow{
		ID:         "current-functional-window",
		Kind:       domain.AvailabilityFunctional,
		Interval:   domain.TimeRange{Start: domain.MustZonedInstant(now, state.Estimate.AsOf.ZoneID), End: nextSleep.Start},
		Confidence: state.Estimate.Confidence,
		EstimateID: state.Estimate.ID,
	}
	usefulWindow := "No suggested time"
	if currentAvailability.Interval.End.UTC.After(currentAvailability.Interval.Start.UTC) {
		task := domain.FlexibleTask{
			ID:                "local-flexible-task",
			Title:             "Flexible task",
			EstimatedDuration: 45 * time.Minute,
			Constraint:        domain.TaskConstraint{MinimumConfidence: domain.ConfidenceLow, RequiresApproval: true},
		}
		wakeAnchor := domain.WakeAnchor{
			ID:         "latest-wake",
			At:         lastWake,
			Confidence: state.Estimate.Confidence,
		}
		store, storeErr := a.requireStore()
		if storeErr != nil {
			return OverviewDTO{}, storeErr
		}
		fixedEvents, _, eventsErr := store.BusyDomainEvents(
			ctx, currentAvailability.Interval.Start.UTC,
			currentAvailability.Interval.End.UTC, state.Estimate.AsOf.ZoneID,
		)
		if eventsErr != nil {
			return OverviewDTO{}, eventsErr
		}
		proposal, proposalErr := (scheduling.Scheduler{}).Propose(scheduling.Request{
			Task: task, Availability: []domain.AvailabilityWindow{currentAvailability}, Events: fixedEvents, WakeAnchor: &wakeAnchor, Now: now,
		})
		if proposalErr == nil {
			usefulWindow = formatRange(proposal.Window)
		}
	}
	return OverviewDTO{
		EstimateSource:           "local",
		Status:                   "estimated",
		CurrentEstimatedState:    currentState,
		TimeSinceWake:            timeSinceWake,
		PredictedNextSleepWindow: formatRange(nextSleep),
		DriftEstimate:            estimation.DriftWords(state.Estimate.ObservedDriftPerCycle),
		Confidence:               string(state.Estimate.Confidence.Level),
		ConfidenceReasons:        state.Estimate.Confidence.Reasons,
		NextUsefulTaskWindow:     usefulWindow,
		SharingStatus:            "Not shared with anyone",
		MedicationEvents:         []MedicationEventDTO{},
		FixtureMode:              false,
		Disclaimer:               disclaimer,
		// The old label said "just now" on every screen load, which described
		// the recomputation rather than the data. The freshness block below
		// reports the age of the evidence, which is the useful fact.
		UpdatedLabel: analysisUpdatedLabel(state),
		Freshness:    freshnessDTO(assessment),
		ForecastNote: estimation.ForecastNote(state.Estimate),
	}, nil
}

// desktopFreshnessInputs gathers what the shared policy needs. The newest
// evidence is the recorded-at of the newest sleep interval, not its clock time:
// a record entered today about last week is fresh evidence, and the reverse is
// not.
// assessFreshness is the shared policy's verdict on this computer's sleep
// records at now. Synced records are the same on every device, so the verdict
// holds for a synced estimate as well as a local one.
func assessFreshness(state localEstimateState, now time.Time) freshness.Assessment {
	latest, _ := latestPrincipalSession(state.Sessions)
	var nextSleep domain.TimeRange
	if len(state.Estimate.PredictedSleepWindows) > 0 {
		nextSleep = state.Estimate.PredictedSleepWindows[0].Interval
	}
	return freshness.Default().Assess(desktopFreshnessInputs(state, latest, nextSleep, now))
}

func desktopFreshnessInputs(
	state localEstimateState,
	latest domain.SleepSession,
	nextSleep domain.TimeRange,
	now time.Time,
) freshness.Inputs {
	in := freshness.Inputs{Now: now, ExpectedSleepOnset: nextSleep.Start.UTC, ExpectedSleepEnd: nextSleep.End.UTC}
	for _, session := range state.Sessions {
		// A record the owner excluded says nothing about where they are now.
		// Counted here, excluding a bad recent record made an old forecast
		// read as current again.
		if session.Suppressed {
			continue
		}
		for _, interval := range session.Intervals {
			end := interval.Interval.End.UTC
			if end.After(in.LatestSleepEnd) {
				in.LatestSleepEnd = end
			}
			recorded := interval.EndEvidence.RecordedAt
			if session.CreatedAt.After(recorded) {
				recorded = session.CreatedAt
			}
			if recorded.IsZero() {
				recorded = end
			}
			if recorded.After(in.NewestEvidence) {
				in.NewestEvidence = recorded
			}
		}
	}
	if in.NewestEvidence.IsZero() && len(latest.Intervals) > 0 {
		in.NewestEvidence = latest.Intervals[0].Interval.End.UTC
	}
	return in
}

func freshnessDTO(assessment freshness.Assessment) FreshnessDTO {
	dto := FreshnessDTO{
		State:       string(assessment.State),
		Reason:      string(assessment.Reason),
		Explanation: assessment.Explanation,
		Trusted:     assessment.State == freshness.StateCurrent,
	}
	if assessment.HasEvidence {
		dto.AgeLabel = "Latest sleep recorded " + formatDuration(assessment.EvidenceAge) + " ago"
	}
	return dto
}

func (a *App) GetRhythm() (estimation.RhythmProjection, error) {
	ctx := a.applicationContext()
	now := a.currentTime().UTC().Truncate(time.Minute)
	if rhythm, ok := a.serverRhythm(ctx, now); ok {
		return rhythm, nil
	}
	return a.localRhythm(ctx, now)
}

func (a *App) localRhythm(ctx context.Context, now time.Time) (estimation.RhythmProjection, error) {
	state, err := a.localEstimate(ctx, now)
	if err != nil {
		return estimation.RhythmProjection{}, err
	}
	if state.Status != "estimated" {
		return rhythmWithoutEstimate(state, "local", state.Status, state.Refusal, state.Message, now), nil
	}
	projection, err := (estimation.RobustEstimator{Clock: displayClock()}).Project(ctx, state.Sessions, now)
	if err != nil {
		return estimation.RhythmProjection{}, err
	}
	projection.FixtureMode = false
	projection.Status = "estimated"
	projection.EstimateSource = "local"
	return projection, nil
}

type TaskInput struct {
	TaskID                    string `json:"taskId,omitempty"`
	Revision                  int    `json:"revision,omitempty"`
	Title                     string `json:"title"`
	DurationMinutes           int    `json:"durationMinutes"`
	EarliestStartLocal        string `json:"earliestStartLocal,omitempty"`
	LatestFinishLocal         string `json:"latestFinishLocal,omitempty"`
	EarliestStartAt           string `json:"earliestStartAt,omitempty"`
	LatestFinishAt            string `json:"latestFinishAt,omitempty"`
	ZoneID                    string `json:"zoneId,omitempty"`
	PreferredAfterWakeMinutes int    `json:"preferredAfterWakeMinutes,omitempty"`
	MinimumConfidence         string `json:"minimumConfidence,omitempty"`
	// OpenHours are the only hours it can be done in; absent, any time will do.
	OpenHours *TaskOpenHoursDTO `json:"openHours,omitempty"`
}

// TaskOpenHoursDTO is when the place or person a task needs is there: their
// zone, and their hours on each weekday.
type TaskOpenHoursDTO struct {
	ZoneID string                `json:"zoneId"`
	Hours  []ReachingDayHoursDTO `json:"hours"`
}

type TaskDTO struct {
	NeedsReview               bool   `json:"needsReview"`
	UpdatedAt                 string `json:"updatedAt"`
	TaskID                    string `json:"taskId"`
	Revision                  int    `json:"revision"`
	Title                     string `json:"title"`
	DurationMinutes           int    `json:"durationMinutes"`
	DurationLabel             string `json:"durationLabel"`
	Status                    string `json:"status"`
	WindowLabel               string `json:"windowLabel,omitempty"`
	AfterWakeLabel            string `json:"afterWakeLabel,omitempty"`
	CreatedLabel              string `json:"createdLabel"`
	EarliestStartAt           string `json:"earliestStartAt,omitempty"`
	LatestFinishAt            string `json:"latestFinishAt,omitempty"`
	PreferredAfterWakeMinutes int    `json:"preferredAfterWakeMinutes"`
	MinimumConfidence         string `json:"minimumConfidence"`
	// OpenHoursLabel says the open hours in words, as Home says a person's.
	OpenHours      *TaskOpenHoursDTO `json:"openHours,omitempty"`
	OpenHoursLabel string            `json:"openHoursLabel,omitempty"`
	// The block accepted for this version of the task, if any. An edit makes
	// it a placement of an older version, and it is no longer reported here.
	ScheduledStartAt string `json:"scheduledStartAt,omitempty"`
	ScheduledEndAt   string `json:"scheduledEndAt,omitempty"`
	ScheduledLabel   string `json:"scheduledLabel,omitempty"`
}

type TasksDTO struct {
	Status  string    `json:"status"`
	Message string    `json:"message,omitempty"`
	Tasks   []TaskDTO `json:"tasks"`
}

type TaskActionInput struct {
	TaskID   string `json:"taskId"`
	Revision int    `json:"revision"`
	Done     bool   `json:"done,omitempty"`
}

// AddTask stores a user-owned flexible task. Tasks are planning items the
// scheduler may propose windows for; every placement still requires approval.
func (a *App) AddTask(input TaskInput) (TasksDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return TasksDTO{}, err
	}
	record, err := taskRecordFromInput(input, newLocalID("task"), time.Now().UTC(), storage.TaskStatusOpen)
	if err != nil {
		return TasksDTO{}, err
	}
	if err := store.AddTask(a.applicationContext(), record); err != nil {
		return TasksDTO{}, err
	}
	return a.ListTasks()
}

func (a *App) ListTasks() (TasksDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return TasksDTO{Status: "unavailable", Message: "Your tasks could not be read. Restart ZeitBoard to try again.", Tasks: []TaskDTO{}}, nil
	}
	records, err := store.ListTasks(a.applicationContext())
	if err != nil {
		return TasksDTO{}, err
	}
	conflicts, err := store.TaskSyncConflictIDs(a.applicationContext())
	if err != nil {
		return TasksDTO{}, err
	}
	decisions, err := store.ActiveProposalDecisions(a.applicationContext())
	if err != nil {
		return TasksDTO{}, err
	}
	// Decisions come oldest first, so the last approval for a task wins, as it
	// does when the planner decides which tasks still need a time.
	accepted := make(map[string]storage.ProposalDecisionRecord)
	for _, decision := range decisions {
		if decision.Decision == storage.ProposalApproved {
			accepted[decision.TaskID] = decision
		}
	}
	tasks := make([]TaskDTO, 0, len(records))
	for _, record := range records {
		dto := taskDTO(record)
		dto.NeedsReview = conflicts[record.TaskID]
		if decision, ok := accepted[record.TaskID]; ok && decision.TaskRevision == effectiveTaskRevision(record) {
			start, startErr := domain.NewZonedInstant(decision.ProposalStartAt, decision.ZoneID)
			end, endErr := domain.NewZonedInstant(decision.ProposalEndAt, decision.ZoneID)
			if startErr == nil && endErr == nil {
				dto.ScheduledStartAt = start.UTC.Format(time.RFC3339)
				dto.ScheduledEndAt = end.UTC.Format(time.RFC3339)
				dto.ScheduledLabel = formatRange(domain.TimeRange{Start: start, End: end})
			}
		}
		tasks = append(tasks, dto)
	}
	return TasksDTO{Status: "ok", Tasks: tasks}, nil
}

// UpdateTask replaces an existing task's fields (status is preserved).
func (a *App) UpdateTask(input TaskInput) (TasksDTO, error) {
	if input.TaskID == "" {
		return TasksDTO{}, errors.New("taskId is required")
	}
	store, err := a.requireStore()
	if err != nil {
		return TasksDTO{}, err
	}
	existing, err := store.GetTask(a.applicationContext(), input.TaskID)
	if err != nil {
		return TasksDTO{}, err
	}
	if input.Revision != existing.Revision {
		return TasksDTO{}, storage.ErrTaskRevisionConflict
	}
	record, err := taskRecordFromInput(input, input.TaskID, existing.CreatedAt, existing.Status)
	if err != nil {
		return TasksDTO{}, err
	}
	record.Revision = input.Revision + 1
	record.UpdatedAt = time.Now().UTC()
	if err := store.UpdateTask(a.applicationContext(), record, input.Revision); err != nil {
		return TasksDTO{}, err
	}
	return a.ListTasks()
}

func (a *App) SetTaskDone(input TaskActionInput) (TasksDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return TasksDTO{}, err
	}
	status := storage.TaskStatusOpen
	if input.Done {
		status = storage.TaskStatusDone
	}
	if err := store.SetTaskStatus(a.applicationContext(), input.TaskID, status, input.Revision); err != nil {
		return TasksDTO{}, err
	}
	return a.ListTasks()
}

func (a *App) DeleteTask(input TaskActionInput) (TasksDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return TasksDTO{}, err
	}
	if err := store.DeleteTask(a.applicationContext(), input.TaskID, input.Revision); err != nil {
		return TasksDTO{}, err
	}
	return a.ListTasks()
}

func taskRecordFromInput(input TaskInput, taskID string, createdAt time.Time, status string) (storage.TaskRecord, error) {
	zoneID := strings.TrimSpace(input.ZoneID)
	if zoneID == "" {
		zoneID = localZoneID()
	}
	location, err := time.LoadLocation(zoneID)
	if err != nil {
		return storage.TaskRecord{}, fmt.Errorf("load time zone %q: %w", zoneID, err)
	}
	record := storage.TaskRecord{
		TaskID:            taskID,
		Title:             strings.TrimSpace(input.Title),
		DurationMinutes:   input.DurationMinutes,
		Status:            status,
		CreatedAt:         createdAt,
		MinimumConfidence: strings.TrimSpace(input.MinimumConfidence),
	}
	if input.EarliestStartLocal != "" || input.EarliestStartAt != "" {
		parsed, err := parseTaskConstraintTime(input.EarliestStartLocal, input.EarliestStartAt, location)
		if err != nil {
			return storage.TaskRecord{}, fmt.Errorf("earliest start: %w", err)
		}
		utc := parsed.UTC()
		record.EarliestStartAt = &utc
	}
	if input.LatestFinishLocal != "" || input.LatestFinishAt != "" {
		parsed, err := parseTaskConstraintTime(input.LatestFinishLocal, input.LatestFinishAt, location)
		if err != nil {
			return storage.TaskRecord{}, fmt.Errorf("latest finish: %w", err)
		}
		utc := parsed.UTC()
		record.LatestFinishAt = &utc
	}
	if input.PreferredAfterWakeMinutes > 0 {
		value := input.PreferredAfterWakeMinutes
		record.PreferredAfterWakeMinutes = &value
	}
	if input.OpenHours != nil {
		record.OpenHours = &domain.OpenHours{ZoneID: input.OpenHours.ZoneID, Days: openDays(input.OpenHours.Hours)}
		if err := record.OpenHours.Validate(); err != nil {
			return storage.TaskRecord{}, errors.New("Those opening hours cannot be used. Check them in Settings › Reaching people.")
		}
	}
	return record, nil
}

// Exact instants let an unchanged constraint survive travel, seconds precision,
// and the repeated hour at DST fallback. Edited wall times use the civil parser.
func parseTaskConstraintTime(local, instant string, location *time.Location) (time.Time, error) {
	if local != "" && instant != "" {
		return time.Time{}, errors.New("provide either a civil time or an exact instant, not both")
	}
	if instant != "" {
		return time.Parse(time.RFC3339Nano, instant)
	}
	return parseCivilTime(local, location)
}

func taskDTO(record storage.TaskRecord) TaskDTO {
	dto := TaskDTO{
		UpdatedAt:         record.UpdatedAt.UTC().Format(time.RFC3339Nano),
		TaskID:            record.TaskID,
		Title:             record.Title,
		DurationMinutes:   record.DurationMinutes,
		DurationLabel:     formatDuration(time.Duration(record.DurationMinutes) * time.Minute),
		Status:            record.Status,
		Revision:          record.Revision,
		CreatedLabel:      "Added " + record.CreatedAt.Local().Format("Jan 2"),
		MinimumConfidence: record.MinimumConfidence,
	}
	if record.EarliestStartAt != nil {
		dto.EarliestStartAt = record.EarliestStartAt.UTC().Format(time.RFC3339Nano)
	}
	if record.LatestFinishAt != nil {
		dto.LatestFinishAt = record.LatestFinishAt.UTC().Format(time.RFC3339Nano)
	}
	switch {
	case record.EarliestStartAt != nil && record.LatestFinishAt != nil:
		dto.WindowLabel = "Between " + displayClock().Format(record.EarliestStartAt.Local(), "Jan 2, 3:04 PM") +
			" and " + displayClock().Format(record.LatestFinishAt.Local(), "Jan 2, 3:04 PM")
	case record.EarliestStartAt != nil:
		dto.WindowLabel = "Not before " + displayClock().Format(record.EarliestStartAt.Local(), "Jan 2, 3:04 PM")
	case record.LatestFinishAt != nil:
		dto.WindowLabel = "Finish by " + displayClock().Format(record.LatestFinishAt.Local(), "Jan 2, 3:04 PM")
	}
	if record.PreferredAfterWakeMinutes != nil {
		dto.PreferredAfterWakeMinutes = *record.PreferredAfterWakeMinutes
		dto.AfterWakeLabel = fmt.Sprintf("At least %d min after waking", *record.PreferredAfterWakeMinutes)
	}
	if record.OpenHours != nil {
		dto.OpenHours = &TaskOpenHoursDTO{ZoneID: record.OpenHours.ZoneID, Hours: make([]ReachingDayHoursDTO, 0, len(record.OpenHours.Days))}
		for _, day := range record.OpenHours.Days {
			dto.OpenHours.Hours = append(dto.OpenHours.Hours, ReachingDayHoursDTO{Day: int(day.Day), StartLocal: day.StartLocal, EndLocal: day.EndLocal})
		}
		dto.OpenHoursLabel = openHoursPhrase(dto.OpenHours.Hours, dto.OpenHours.ZoneID)
	}
	return dto
}

func (a *App) requireStore() (*storage.Store, error) {
	if a.storeErr != nil {
		return nil, recordsClosed(a.storeErr)
	}
	if a.store == nil {
		return nil, errRecordsClosed
	}
	return a.store, nil
}

// errRecordsClosed is said where the records could not be opened and nothing
// more useful is known.
var errRecordsClosed = errors.New("ZeitBoard could not open its records. Restart it to try again.")

// recordsClosed is why the records could not be opened, for the owner. What
// the database said is kept inside it for whoever debugs it.
func recordsClosed(cause error) error {
	if words, ok := ownerSentence(cause.Error()); ok {
		return errors.New(words)
	}
	return closedRecords{cause}
}

type closedRecords struct{ cause error }

func (closedRecords) Error() string   { return errRecordsClosed.Error() }
func (e closedRecords) Unwrap() error { return e.cause }

// nightsNeeded is said where there is nothing to count yet.
const nightsNeeded = "ZeitBoard looks ahead once it has seven nights of main sleep."

// estimateProgress is how far the records have come toward a forecast: the
// nights that count, and how many one needs. It is nil when more nights alone
// would not bring one.
func estimateProgress(state localEstimateState) *EstimateProgressDTO {
	switch {
	case state.Status == "empty":
		return &EstimateProgressDTO{Needed: estimation.DefaultConfig().MinimumEpisodes}
	case state.Refusal != nil && state.Refusal.MinimumEpisodes > 0:
		return &EstimateProgressDTO{Nights: state.Refusal.Episodes, Needed: state.Refusal.MinimumEpisodes}
	}
	return nil
}

func overviewUnavailable(state localEstimateState, now time.Time) OverviewDTO {
	title := "No sleep recorded yet"
	message := state.Message
	if message == "" {
		message = nightsNeeded
	}
	if state.Status == "refused" {
		title = "No forecast yet"
	} else if state.Status == "unavailable" {
		title = "Your records could not be read"
	}
	return OverviewDTO{
		EstimateSource:           "local",
		Status:                   state.Status,
		Empty:                    state.Status == "empty",
		Refusal:                  refusalDTO(state.Refusal, message),
		CurrentEstimatedState:    title,
		TimeSinceWake:            "Not available",
		PredictedNextSleepWindow: "No forecast yet",
		DriftEstimate:            "No forecast yet",
		Confidence:               string(domain.ConfidenceLow),
		ConfidenceReasons:        []string{message},
		NextUsefulTaskWindow:     "No suggested time",
		SharingStatus:            "Not shared with anyone",
		MedicationEvents:         []MedicationEventDTO{},
		FixtureMode:              false,
		Disclaimer:               disclaimer,
		UpdatedLabel:             analysisUpdatedLabel(state),
		Progress:                 estimateProgress(state),
	}
}

// rhythmWithoutEstimate is the Rhythm screen while there is no forecast: why,
// and the recorded nights. They are the owner's own, and a forecast that cannot
// be made is no reason to hide them.
func rhythmWithoutEstimate(state localEstimateState, source, status string, refusal *estimation.EstimationRefusal, message string, now time.Time) estimation.RhythmProjection {
	if message == "" {
		message = nightsNeeded
	}
	localNow := now.In(locationOrUTC(localZoneID()))
	return estimation.RhythmProjection{
		FixtureMode:     false,
		EstimateSource:  source,
		Status:          status,
		Refusal:         refusal,
		ActogramSummary: message,
		ObservedRows:    (estimation.RobustEstimator{Clock: displayClock()}).RecordedRows(state.Sessions),
		ForecastRows:    []estimation.RhythmBand{},
		Now: estimation.RhythmNow{
			Label:     "now",
			Day:       localNow.Format("Jan 2"),
			CivilDate: localNow.Format("2006-01-02"),
			ZoneID:    localZoneID(),
			Hour:      localClockHour(localNow),
		},
		DriftTitle:      "How your sleep moves",
		SlopeLabel:      "Not enough nights yet",
		DriftConfidence: "Low",
		DriftSummary:    message,
		YMinHour:        0,
		YMaxHour:        24,
		DriftPoints:     []estimation.RhythmDriftPoint{},
	}
}

func refusalDTO(refusal *estimation.EstimationRefusal, fallback string) *RefusalDTO {
	if refusal == nil {
		if fallback == "" {
			return nil
		}
		return &RefusalDTO{Code: "estimate_unavailable", Message: fallback}
	}
	return &RefusalDTO{Code: string(refusal.Code), Message: refusal.Message}
}

func (a *App) sleepEntryByID(observationID string) (SleepEntryDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return SleepEntryDTO{}, err
	}
	review, err := store.SleepReview(a.applicationContext(), observationID)
	if err != nil {
		return SleepEntryDTO{}, err
	}
	return sleepEntryFromReview(review), nil
}

func sleepEntryFromReview(review sleepv1.ReviewContext) SleepEntryDTO {
	raw, _ := sleepv1.SessionFromObservation(review.Observation) // Review already validated the original.
	result := sleepEntryDTO(review.Observation, raw, review.Effective, review.Corrections, recordedNight(review))
	result.ReviewToken, result.NeedsReview = review.Token(), review.NeedsReview
	_, result.CanUndo = undoTarget(review)
	interval := review.Source.Intervals[0].Interval
	result.SourceWindowLabel = formatInstant(interval.Start) + " to " + formatInstant(interval.End)
	result.ActiveEdits = []SleepCorrectionDTO{}
	for _, correction := range review.ManualCorrections {
		result.ActiveEdits = append(result.ActiveEdits, correctionDTO(correction, review.Observation.ZoneID))
	}
	return result
}

func sleepEntryDTO(observation storage.SleepObservationRecord, rawSession, correctedSession domain.SleepSession, corrections []storage.SleepCorrectionRecord, recorded nightState) SleepEntryDTO {
	rawInterval := rawSession.Intervals[0].Interval
	effectiveInterval := correctedSession.Intervals[0].Interval
	sort.Slice(corrections, func(i, j int) bool {
		return newerCorrection(corrections[i], corrections[j])
	})
	history := make([]SleepCorrectionDTO, 0, len(corrections))
	for _, correction := range corrections {
		item := correctionDTO(correction, observation.ZoneID)
		if recorded.statedBy(correction.Changes) {
			// What undoing a night's first edit writes, said as what it does.
			item.Summary = "Restored the night as recorded"
		}
		history = append(history, item)
	}
	return SleepEntryDTO{
		ObservationID:           observation.ObservationID,
		StartLocal:              inputValue(rawInterval.Start),
		EndLocal:                inputValue(rawInterval.End),
		StartLabel:              formatInstant(rawInterval.Start),
		EndLabel:                formatInstant(rawInterval.End),
		ZoneID:                  observation.ZoneID,
		Classification:          observation.Sleep.Classification,
		EffectiveStartLocal:     inputValue(effectiveInterval.Start),
		EffectiveEndLocal:       inputValue(effectiveInterval.End),
		EffectiveStartLabel:     formatInstant(effectiveInterval.Start),
		EffectiveEndLabel:       formatInstant(effectiveInterval.End),
		EffectiveClassification: classificationFromSession(correctedSession),
		DurationLabel:           formatDuration(effectiveInterval.Duration()),
		Suppressed:              correctedSession.Suppressed,
		SourceLabel:             correctedSession.SourceLabel,
		ProvenanceLabel:         provenanceLabel(observation.Provenance),
		History:                 history,
		RemovedAtSource:         correctedSession.RemovedAtSource,
		RecordedAway:            recordedAway(observation),
	}
}

// recordedAway says how far from the home clock a night was recorded, from
// the clock the source put on it: "Recorded 6 hours ahead of home". The night
// itself is drawn on the home clock like every other.
func recordedAway(observation storage.SleepObservationRecord) string {
	offsets := observation.SourceOffset
	if offsets == nil {
		return ""
	}
	location := locationOrUTC(observation.ZoneID)
	_, homeStart := observation.StartAt.In(location).Zone()
	_, homeEnd := observation.EndAt.In(location).Zone()
	apart := time.Duration(offsets.StartSeconds-homeStart) * time.Second
	if apart == 0 {
		// The clock changed during the night; the end is where it differs.
		apart = time.Duration(offsets.EndSeconds-homeEnd) * time.Second
	}
	switch {
	case apart > 0:
		return "Recorded " + formatDuration(apart) + " ahead of home"
	case apart < 0:
		return "Recorded " + formatDuration(apart) + " behind home"
	}
	return ""
}

// newerCorrection orders a night's history, latest first. Two edits can carry
// the same time, as an edit and its undo do on a clock that ticks coarsely.
// The one that replaces the other is then the later, and failing that the
// order is fixed by id, so the history never reads differently between reads.
func newerCorrection(left, right storage.SleepCorrectionRecord) bool {
	if !left.CreatedAt.Equal(right.CreatedAt) {
		return left.CreatedAt.After(right.CreatedAt)
	}
	if slices.Contains(left.SupersedesCorrectionIDs, right.CorrectionID) {
		return true
	}
	if slices.Contains(right.SupersedesCorrectionIDs, left.CorrectionID) {
		return false
	}
	return left.CorrectionID > right.CorrectionID
}

func correctionDTO(correction storage.SleepCorrectionRecord, zoneID string) SleepCorrectionDTO {
	return SleepCorrectionDTO{
		CorrectionID:            correction.CorrectionID,
		SupersedesCorrectionIDs: correction.SupersedesCorrectionIDs,
		CreatedLabel:            displayClock().Format(correction.CreatedAt.In(locationOrUTC(zoneID)), "Jan 2, 3:04 PM"),
		Reason:                  strings.ReplaceAll(correction.Reason, "_", " "),
		Summary:                 correctionSummary(correction, zoneID),
	}
}

func correctionSummary(correction storage.SleepCorrectionRecord, zoneID string) string {
	// A provider's word that its record is gone, or back, is no edit.
	if sleepv1.IsSourcePresence(correction) {
		if *correction.Changes.Excluded {
			return "Removed in Health Connect"
		}
		return "Back in Health Connect"
	}
	changes := correction.Changes
	var parts []string
	location := locationOrUTC(zoneID)
	if changes.StartAt != nil {
		parts = append(parts, "fell asleep "+displayClock().Format(changes.StartAt.In(location), "Jan 2, 3:04 PM"))
	}
	if changes.EndAt != nil {
		parts = append(parts, "woke up "+displayClock().Format(changes.EndAt.In(location), "Jan 2, 3:04 PM"))
	}
	if changes.SleepClassification != nil {
		parts = append(parts, sleepKindWords(*changes.SleepClassification))
	}
	if changes.Excluded != nil && *changes.Excluded {
		parts = append(parts, "left out of the forecast")
	}
	if len(parts) == 0 {
		return "Nothing changed"
	}
	return strings.Join(parts, "; ")
}

func parseSleepInput(input SleepEntryInput) (time.Time, time.Time, string, string, error) {
	zoneID := strings.TrimSpace(input.ZoneID)
	if zoneID == "" {
		zoneID = localZoneID()
	}
	location, err := time.LoadLocation(zoneID)
	if err != nil {
		return time.Time{}, time.Time{}, "", "", errors.New("ZeitBoard does not know that time zone.")
	}
	classification := strings.TrimSpace(input.Classification)
	if classification == "" {
		classification = storage.SleepClassificationPrincipal
	}
	if !validInputClassification(classification) {
		return time.Time{}, time.Time{}, "", "", errors.New("classification must be principal, nap or unknown")
	}
	start, err := parseCivilTime(strings.TrimSpace(input.StartLocal), location)
	if err != nil {
		return time.Time{}, time.Time{}, "", "", fmt.Errorf("sleep start: %w", err)
	}
	end, err := parseCivilTime(strings.TrimSpace(input.EndLocal), location)
	if err != nil {
		return time.Time{}, time.Time{}, "", "", fmt.Errorf("wake time: %w", err)
	}
	if !end.After(start) {
		return time.Time{}, time.Time{}, "", "", errors.New("Waking has to come after falling asleep.")
	}
	return start.UTC(), end.UTC(), zoneID, classification, nil
}

// errSkippedTime is a clock time that never came, on the night the clocks went
// forward.
var errSkippedTime = errors.New("The clocks went forward and skipped that time. Choose another.")

func parseCivilTime(value string, location *time.Location) (time.Time, error) {
	if value == "" {
		return time.Time{}, errors.New("Choose a date and a time.")
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			resolved, resolveErr := domain.ResolveCivilTime(location, parsed.Year(), parsed.Month(), parsed.Day(), parsed.Hour(), parsed.Minute(), parsed.Second())
			if resolveErr != nil {
				return time.Time{}, errSkippedTime
			}
			return resolved.Time.Add(time.Duration(parsed.Nanosecond())), nil
		}
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		_, offset := parsed.Zone()
		_, actual := parsed.In(location).Zone()
		if offset != actual {
			return time.Time{}, errors.New("That time does not match its time zone. Choose it again.")
		}
		return parsed, nil
	}
	return time.Time{}, errors.New("Choose a date and a time.")
}

func validInputClassification(value string) bool {
	return sleepv1.ValidClassification(value)
}

func requireDeleteConfirmation(value string) error {
	if value != deleteConfirm {
		return errors.New("Type DELETE to confirm.")
	}
	return nil
}

// localPlanningAvailability is the time the scheduler and the assistant
// context may plan in: the stretches Home's outlook draws as awake, from now
// to the end of the forecast.
//
// It used to be the estimator's waking envelopes as they stand. Those overlap
// the sleep envelopes, so a task could be offered in hours the outlook draws
// as uncertain, and nothing asked how old the records were, so the planner
// went on suggesting times at full confidence days after Home had stopped
// saying anything about the present. Both rules are now the outlook's: no
// planning on evidence too old to say where the person is in their cycle, and
// none in a stretch that may be sleep.
func localPlanningAvailability(state localEstimateState, now time.Time) []domain.AvailabilityWindow {
	if !planningEvidenceIsCurrent(state, now) {
		return nil
	}
	var recorded []domain.TimeRange
	for _, session := range state.Sessions {
		if session.Suppressed {
			continue
		}
		for _, interval := range session.Intervals {
			if interval.Interval.End.UTC.After(now) {
				recorded = append(recorded, interval.Interval)
			}
		}
	}
	return outlook.ConfidentWaking(state.Estimate, recorded, now, outlook.ForecastEnd(state.Estimate))
}

// planningEvidenceIsCurrent reports whether the sleep records are recent
// enough to plan against, by the policy every other surface uses.
func planningEvidenceIsCurrent(state localEstimateState, now time.Time) bool {
	return assessFreshness(state, now).MayClaimCurrentState()
}

// unplacedForStaleEvidence says why nothing is suggested when the records are
// too old, and the one thing that brings suggestions back.
func unplacedForStaleEvidence(tasks []domain.FlexibleTask) []UnplacedDTO {
	result := make([]UnplacedDTO, 0, len(tasks))
	for _, task := range tasks {
		result = append(result, UnplacedDTO{
			TaskID:     string(task.ID),
			Title:      task.Title,
			Reason:     "Your newest sleep record is too old to plan against",
			ReasonCode: string(scheduling.ReasonEstimateUnavailable),
			NextAction: "Record your latest sleep, and suggested times return.",
		})
	}
	return result
}

const (
	presenceAwake   = "awake"
	presenceAsleep  = "asleep"
	presenceUnknown = "unknown"
)

// presenceNow is the claim Home makes about the present, which the assistant
// snapshot repeats: asleep while the latest recorded sleep covers now, awake
// after it, and unknown when the freshness policy will not support a claim.
func presenceNow(latest domain.SleepSession, assessment freshness.Assessment, now time.Time) string {
	switch {
	case !assessment.MayClaimCurrentState() || len(latest.Intervals) == 0:
		return presenceUnknown
	case latest.Intervals[0].Interval.Contains(now):
		return presenceAsleep
	default:
		return presenceAwake
	}
}

func latestPrincipalSession(sessions []domain.SleepSession) (domain.SleepSession, bool) {
	for i := len(sessions) - 1; i >= 0; i-- {
		if !sessions[i].IsPrincipalSleep() || len(sessions[i].Intervals) == 0 {
			continue
		}
		return sessions[i], true
	}
	return domain.SleepSession{}, false
}

// planningNextStep is what brings suggested times when there is no forecast to
// plan with. It says what the refusal says: asking someone with a month of
// nights on record to add seven sends them looking for a fault of their own.
func planningNextStep(state localEstimateState) string {
	more := "more nights"
	if progress := estimateProgress(state); progress != nil {
		if left := progress.Needed - progress.Nights; left == 1 {
			more = "one more night"
		} else {
			more = fmt.Sprintf("%d more nights", left)
		}
	}
	if state.Refusal == nil {
		if state.Status == "empty" {
			return "Record " + more + " of main sleep, and suggested times begin."
		}
		return "Suggested times return once your records can be read."
	}
	switch state.Refusal.Code {
	case estimation.RefusalInsufficientData:
		return "Record " + more + " of main sleep, and suggested times begin."
	case estimation.RefusalUnsettledRhythm:
		return "Nothing is missing. Keep recording: suggested times return within " + more + "."
	case estimation.RefusalAmbiguousCycleIndex:
		return "Add the nights missing from your log, or record " + more + ", and suggested times return."
	case estimation.RefusalConflictingObservations:
		return "Settle the two sleeps that disagree in your log, and suggested times return."
	default:
		return "Check your recent nights for a wrong date or time, and suggested times return."
	}
}

func unplacedForUnavailableEstimate(tasks []domain.FlexibleTask, state localEstimateState) []UnplacedDTO {
	result := make([]UnplacedDTO, 0, len(tasks))
	for _, task := range tasks {
		result = append(result, UnplacedDTO{
			TaskID:     string(task.ID),
			Title:      task.Title,
			Reason:     unplacedReasonLabel(scheduling.ReasonEstimateUnavailable),
			ReasonCode: string(scheduling.ReasonEstimateUnavailable),
			NextAction: planningNextStep(state),
		})
	}
	return result
}

func inputValue(value domain.ZonedInstant) string {
	local, err := value.InLocation()
	if err != nil {
		local = value.UTC
	}
	return local.Format(time.RFC3339Nano)
}

func formatInstant(value domain.ZonedInstant) string {
	local, err := value.InLocation()
	if err != nil {
		return value.UTC.Format(time.RFC3339)
	}
	return displayClock().Format(local, "Mon Jan 2, 3:04 PM MST")
}

func formatRange(value domain.TimeRange) string {
	return formatInstant(value.Start) + " to " + formatInstant(value.End)
}

func formatDuration(value time.Duration) string {
	if value < 0 {
		value = -value
	}
	hours := int(value.Hours())
	minutes := int(value.Minutes()) % 60
	unit := func(count int, one, many string) string {
		if count == 1 {
			return fmt.Sprintf("%d %s", count, one)
		}
		return fmt.Sprintf("%d %s", count, many)
	}
	switch {
	case hours == 0:
		return unit(minutes, "minute", "minutes")
	case minutes == 0:
		return unit(hours, "hour", "hours")
	default:
		return unit(hours, "hour", "hours") + " " + unit(minutes, "minute", "minutes")
	}
}

// rhythmContext says where a block sits in the person's day. Inside the waking
// stretch they are in now, that is time since they actually woke: the planning
// window for "now" begins at the planning snapshot, so measuring from its start
// told someone awake since morning that 4 PM was "30 minutes into" their day.
func rhythmContext(
	proposal scheduling.Proposal,
	availability []domain.AvailabilityWindow,
	wake *domain.WakeAnchor,
	planningNow time.Time,
) string {
	for _, window := range availability {
		if window.Interval.Contains(proposal.Window.Start.UTC) {
			if wake != nil && window.Interval.Contains(planningNow) && wake.At.UTC.Before(proposal.Window.Start.UTC) {
				return "about " + roundedDuration(proposal.Window.Start.UTC.Sub(wake.At.UTC)) + " after you woke"
			}
			offset := proposal.Window.Start.UTC.Sub(window.Interval.Start.UTC)
			if offset < 5*time.Minute {
				return "soon after you are likely to wake"
			}
			return "about " + roundedDuration(offset) + " after you are likely to wake"
		}
	}
	return "while you are likely to be awake"
}

// roundedDuration is a length as a person would say it of their day, to the
// half hour. The waking it is measured from is itself a range of hours, so
// "3 hours 43 minutes" claimed what nobody knows.
func roundedDuration(value time.Duration) string {
	if quarters := value.Round(15 * time.Minute); quarters < time.Hour {
		return formatDuration(max(quarters, 15*time.Minute))
	}
	halves := int(value.Round(30*time.Minute) / (30 * time.Minute))
	switch {
	case halves <= 2:
		return "an hour"
	case halves%2 == 1:
		return fmt.Sprintf("%d½ hours", halves/2)
	default:
		return fmt.Sprintf("%d hours", halves/2)
	}
}

// sleepKindWords names what kind of sleep a record is.
func sleepKindWords(classification string) string {
	switch classification {
	case storage.SleepClassificationPrincipal:
		return "main sleep"
	case storage.SleepClassificationNap:
		return "nap"
	default:
		return "not sure whether main sleep or nap"
	}
}

func confidenceTitle(level domain.ConfidenceLevel) string {
	switch level {
	case domain.ConfidenceHigh:
		return "High"
	case domain.ConfidenceMedium:
		return "Medium"
	default:
		return "Low"
	}
}

func reasonLabels(codes []string) []string {
	labels := make([]string, 0, len(codes))
	for _, code := range codes {
		switch code {
		case scheduling.CodeWithinPredictedWakingWindow:
			labels = append(labels, "You are likely to be awake")
		case scheduling.CodeAvoidsFixedEvent:
			labels = append(labels, "Clear of your calendar")
		case scheduling.CodeWithinTaskBounds:
			labels = append(labels, "Within the task's limits")
		case scheduling.CodeUncertaintyBufferApplied:
			labels = append(labels, "Not close to when you may be asleep")
		}
	}
	return labels
}

func unplacedReasonLabel(reason scheduling.UnplacedReason) string {
	switch reason {
	case scheduling.ReasonNoAvailableInterval:
		return "No free time fits inside its limits"
	case scheduling.ReasonOutsideForecastHorizon:
		return "It falls after the forecast ends"
	case scheduling.ReasonEstimateUnavailable:
		return "There is no forecast to plan with yet"
	case scheduling.ReasonDaysFull:
		return "The days ahead already hold as much as your pace allows"
	default:
		return "Its limits rule each other out"
	}
}

func classificationFromSession(session domain.SleepSession) string {
	return string(session.EffectiveClassification())
}

func provenanceLabel(provenance storage.SleepObservationProvenance) string {
	method := strings.ReplaceAll(provenance.AcquisitionMethod, "_", " ")
	status := strings.ReplaceAll(provenance.EvidenceStatus, "_", " ")
	return method + " / " + status
}

// zoneWords is "New York time" for a zone named after a place, and the zone's
// own name for one that is not.
func zoneWords(zoneID string) string {
	if slash := strings.LastIndex(zoneID, "/"); slash >= 0 {
		return strings.ReplaceAll(zoneID[slash+1:], "_", " ") + " time"
	}
	return zoneID
}

func locationOrUTC(zoneID string) *time.Location {
	location, err := time.LoadLocation(zoneID)
	if err != nil {
		return time.UTC
	}
	return location
}

func localClockHour(value time.Time) float64 {
	return float64(value.Hour()) + float64(value.Minute())/60 + float64(value.Second())/3600
}

func plural(count int, singular, pluralValue string) string {
	if count == 1 {
		return singular
	}
	return pluralValue
}

func newLocalID(prefix string) string {
	random := make([]byte, 8)
	if _, err := rand.Read(random); err == nil {
		return prefix + "_" + hex.EncodeToString(random)
	}
	return fmt.Sprintf("%s_%d", prefix, time.Now().UTC().UnixNano())
}
