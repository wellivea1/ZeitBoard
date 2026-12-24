// Package fixtures deterministically generates the synthetic phase-one
// contract fixtures. It is the Go replacement for the former
// scripts/generate-testdata.py and produces byte-identical output, so the
// checked-in testdata/v1 files remain the source of truth.
package fixtures

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"
)

var (
	zoneID      = "America/New_York"
	baseStart   = time.Date(2026, 3, 5, 4, 30, 0, 0, time.UTC)
	generatedAt = time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)
	cycle       = 24*time.Hour + 50*time.Minute
	durations   = []int{480, 470, 490, 475, 485, 480, 465, 495, 480, 475}
	notice      = "Estimated windows are uncertain and are not medical advice."
)

// ManifestEntry is the authoritative mapping from a generated fixture to its
// contract version and validating schema.
type ManifestEntry struct {
	Version string
	Name    string
	Schema  string
}

// GeneratedPath returns the repository-relative path owned by this entry.
func (entry ManifestEntry) GeneratedPath() string {
	return path.Join("testdata", entry.Version, entry.Name)
}

// File is a generated fixture and its manifest metadata.
type File struct {
	ManifestEntry
	Data []byte
}

type fixtureID string

type fixtureSpec struct {
	id fixtureID
	ManifestEntry
}

var fixtureManifest = []fixtureSpec{
	{"v1/observations", ManifestEntry{Version: "v1", Name: "observations.json", Schema: "observation-set.schema.json"}},
	{"v1/corrections", ManifestEntry{Version: "v1", Name: "corrections.json", Schema: "correction-set.schema.json"}},
	{"v1/sleep-review", ManifestEntry{Version: "v1", Name: "sleep-review.json", Schema: "sleep-review.schema.json"}},
	{"v1/sleep-data-export", ManifestEntry{Version: "v1", Name: "sleep-data-export.json", Schema: "sleep-data-export.schema.json"}},
	{"v1/sync-batch", ManifestEntry{Version: "v1", Name: "sync-batch.json", Schema: "sync-batch.schema.json"}},
	{"v1/sync-android-source-revision", ManifestEntry{Version: "v1", Name: "sync-android-source-revision.json", Schema: "sync-batch.schema.json"}},
	{"v1/sync-android-tapped-sleep", ManifestEntry{Version: "v1", Name: "sync-android-tapped-sleep.json", Schema: "sync-batch.schema.json"}},
	{"v1/sync-android-source-presence", ManifestEntry{Version: "v1", Name: "sync-android-source-presence.json", Schema: "sync-batch.schema.json"}},
	{"v1/sync-erase", ManifestEntry{Version: "v1", Name: "sync-erase.json", Schema: "sync-erase.schema.json"}},
	{"v1/task-set", ManifestEntry{Version: "v1", Name: "task-set.json", Schema: "task-set.schema.json"}},
	{"v1/calendar-event-set", ManifestEntry{Version: "v1", Name: "calendar-event-set.json", Schema: "calendar-event-set.schema.json"}},
	{"v1/rhythm-marker-set", ManifestEntry{Version: "v1", Name: "rhythm-marker-set.json", Schema: "rhythm-marker-set.schema.json"}},
	{"v1/source-report-set", ManifestEntry{Version: "v1", Name: "source-report-set.json", Schema: "source-report-set.schema.json"}},
	{"v1/clinical-chart-request", ManifestEntry{Version: "v1", Name: "clinical-chart-request.json", Schema: "clinical-chart-request.schema.json"}},
	{"v1/assistant-action", ManifestEntry{Version: "v1", Name: "assistant-action.json", Schema: "assistant-action.schema.json"}},
	{"v1/direct-proposal-request", ManifestEntry{Version: "v1", Name: "direct-proposal-request.json", Schema: "direct-proposal-request.schema.json"}},
	{"v1/phase-estimate", ManifestEntry{Version: "v1", Name: "phase-estimate.json", Schema: "phase-estimate.schema.json"}},
	{"v1/phase-estimate-refused", ManifestEntry{Version: "v1", Name: "phase-estimate-refused.json", Schema: "phase-estimate.schema.json"}},
	{"v1/schedule-request", ManifestEntry{Version: "v1", Name: "schedule-request.json", Schema: "schedule-request.schema.json"}},
	{"v1/schedule-proposals", ManifestEntry{Version: "v1", Name: "schedule-proposals.json", Schema: "schedule-proposals.schema.json"}},
	{"v1/proposal-response", ManifestEntry{Version: "v1", Name: "proposal-response.json", Schema: "proposal-response.schema.json"}},
	{"v1/share-profile-default-deny", ManifestEntry{Version: "v1", Name: "share-profile-default-deny.json", Schema: "share-profile.schema.json"}},
	{"v1/share-profile-allowlisted", ManifestEntry{Version: "v1", Name: "share-profile-allowlisted.json", Schema: "share-profile.schema.json"}},
	{"v1/trusted-view-default-deny", ManifestEntry{Version: "v1", Name: "trusted-view-default-deny.json", Schema: "trusted-view.schema.json"}},
	{"v1/trusted-view", ManifestEntry{Version: "v1", Name: "trusted-view.json", Schema: "trusted-view.schema.json"}},
	{"v1/overview", ManifestEntry{Version: "v1", Name: "overview.json", Schema: "overview.schema.json"}},
	{"v1/rhythm", ManifestEntry{Version: "v1", Name: "rhythm.json", Schema: "rhythm.schema.json"}},
	{"v1/accuracy", ManifestEntry{Version: "v1", Name: "accuracy.json", Schema: "accuracy.schema.json"}},
	{"v2/medication-set", ManifestEntry{Version: "v2", Name: "medication-set.json", Schema: "medication-set.schema.json"}},
	{"v2/medication-event-set", ManifestEntry{Version: "v2", Name: "medication-event-set.json", Schema: "medication-event-set.schema.json"}},
	{"v2/medication-data-export", ManifestEntry{Version: "v2", Name: "medication-data-export.json", Schema: "medication-data-export.schema.json"}},
	{"v2/companion", ManifestEntry{Version: "v2", Name: "companion.json", Schema: "companion.schema.json"}},
	{"v2/companion-moved", ManifestEntry{Version: "v2", Name: "companion-moved.json", Schema: "companion.schema.json"}},
	{"v2/companion-refused", ManifestEntry{Version: "v2", Name: "companion-refused.json", Schema: "companion.schema.json"}},
}

// Manifest returns a copy of the generated fixture registry in stable output
// order. Callers cannot mutate the package's authoritative registry.
func Manifest() []ManifestEntry {
	entries := make([]ManifestEntry, len(fixtureManifest))
	for i, spec := range fixtureManifest {
		entries[i] = spec.ManifestEntry
	}
	return entries
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func minutes(n int) time.Duration { return time.Duration(n) * time.Minute }

func boolPtr(b bool) *bool { return &b }

type provenance struct {
	AcquisitionMethod string `json:"acquisition_method"`
	EvidenceStatus    string `json:"evidence_status"`
	RecordedAt        string `json:"recorded_at"`
	SourceRecordID    string `json:"source_record_id"`
}

type sleepInfo struct {
	Classification string `json:"classification"`
}

type activityInfo struct {
	Level string `json:"level"`
}

type observation struct {
	ObservationID string        `json:"observation_id"`
	Kind          string        `json:"kind"`
	StartAt       string        `json:"start_at"`
	EndAt         string        `json:"end_at"`
	ZoneID        string        `json:"zone_id"`
	Sleep         *sleepInfo    `json:"sleep,omitempty"`
	Activity      *activityInfo `json:"activity,omitempty"`
	Provenance    provenance    `json:"provenance"`
}

type observationSet struct {
	SchemaVersion string        `json:"schema_version"`
	GeneratedAt   string        `json:"generated_at"`
	Observations  []observation `json:"observations"`
}

type correctionChanges struct {
	StartAt  string `json:"start_at,omitempty"`
	Excluded *bool  `json:"excluded,omitempty"`
}

type correction struct {
	CorrectionID        string            `json:"correction_id"`
	TargetObservationID string            `json:"target_observation_id"`
	CreatedAt           string            `json:"created_at"`
	Reason              string            `json:"reason"`
	Changes             correctionChanges `json:"changes"`
}

type correctionSet struct {
	SchemaVersion string       `json:"schema_version"`
	GeneratedAt   string       `json:"generated_at"`
	Corrections   []correction `json:"corrections"`
}

type sleepDataExport struct {
	SchemaVersion  string         `json:"schema_version"`
	GeneratedAt    string         `json:"generated_at"`
	ObservationSet observationSet `json:"observation_set"`
	CorrectionSet  correctionSet  `json:"correction_set"`
}

type syncRecord struct {
	Seq       int    `json:"seq"`
	RecordID  string `json:"recordId"`
	Kind      string `json:"kind"`
	DeviceID  string `json:"deviceId"`
	CreatedAt string `json:"createdAt"`
	Payload   any    `json:"payload"`
}

type syncBatch struct {
	SchemaVersion string       `json:"schema_version"`
	Cursor        int          `json:"cursor"`
	Records       []syncRecord `json:"records"`
}

// syncPlacementPayload is an accepted time for a task (ADR-0047).
type syncPlacementPayload struct {
	PlacementID string `json:"placement_id"`
	TaskID      string `json:"task_id"`
	StartAt     string `json:"start_at"`
	EndAt       string `json:"end_at"`
	ZoneID      string `json:"zone_id"`
	CreatedAt   string `json:"created_at"`
}

// syncEventPayload is one revision of an event the owner added (ADR-0068).
type syncEventPayload struct {
	EventID   string `json:"event_id"`
	Title     string `json:"title"`
	StartAt   string `json:"start_at"`
	EndAt     string `json:"end_at"`
	ZoneID    string `json:"zone_id"`
	Revision  int    `json:"revision"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type syncTombstonePayload struct {
	RecordID string `json:"record_id"`
}

type syncErase struct {
	SchemaVersion string   `json:"schema_version"`
	RecordIDs     []string `json:"record_ids"`
}

type taskSet struct {
	SchemaVersion string     `json:"schema_version"`
	GeneratedAt   string     `json:"generated_at"`
	Tasks         []taskItem `json:"tasks"`
}

type taskItem struct {
	TaskID                    string     `json:"task_id"`
	Title                     string     `json:"title"`
	DurationMinutes           int        `json:"duration_minutes"`
	Status                    string     `json:"status"`
	CreatedAt                 string     `json:"created_at"`
	EarliestStartAt           string     `json:"earliest_start_at,omitempty"`
	LatestFinishAt            string     `json:"latest_finish_at,omitempty"`
	PreferredAfterWakeMinutes int        `json:"preferred_after_wake_minutes,omitempty"`
	MinimumConfidence         string     `json:"minimum_confidence,omitempty"`
	OpenHours                 *openHours `json:"open_hours,omitempty"`
	Revision                  int        `json:"revision,omitempty"`
	UpdatedAt                 string     `json:"updated_at,omitempty"`
}

type openHours struct {
	ZoneID string    `json:"zone_id"`
	Days   []openDay `json:"days"`
}

type openDay struct {
	Day        int    `json:"day"`
	StartLocal string `json:"start_local"`
	EndLocal   string `json:"end_local"`
}

type calendarEventSet struct {
	SchemaVersion string           `json:"schema_version"`
	GeneratedAt   string           `json:"generated_at"`
	Sources       []calendarSource `json:"sources"`
	Events        []calendarEvent  `json:"events"`
}

type calendarSource struct {
	SourceID        string `json:"source_id"`
	Label           string `json:"label"`
	Kind            string `json:"kind"`
	ReadOnly        bool   `json:"read_only"`
	CoverageStartAt string `json:"coverage_start_at"`
	CoverageEndAt   string `json:"coverage_end_at"`
	LastImportedAt  string `json:"last_imported_at"`
}

type calendarEvent struct {
	EventID        string `json:"event_id"`
	SourceID       string `json:"source_id"`
	SourceRecordID string `json:"source_record_id"`
	Title          string `json:"title"`
	StartAt        string `json:"start_at"`
	EndAt          string `json:"end_at"`
	ZoneID         string `json:"zone_id"`
	AllDay         bool   `json:"all_day"`
	Busy           bool   `json:"busy"`
	Ownership      string `json:"ownership"`
	CreatedAt      string `json:"created_at"`
	Location       string `json:"location,omitempty"`
	Notes          string `json:"notes,omitempty"`
	TaskID         string `json:"task_id,omitempty"`
	TaskRevision   int    `json:"task_revision,omitempty"`
	ProposalID     string `json:"proposal_id,omitempty"`
}

type medicationSchedule struct {
	Kind            string   `json:"kind"`
	ZoneID          string   `json:"zone_id,omitempty"`
	CivilTimes      []string `json:"civil_times,omitempty"`
	DaysOn          int      `json:"days_on,omitempty"`
	DaysOff         int      `json:"days_off,omitempty"`
	CycleStartedOn  string   `json:"cycle_started_on,omitempty"`
	ReminderEnabled bool     `json:"reminder_enabled,omitempty"`
}

type medicationItem struct {
	MedicationID  string             `json:"medication_id"`
	Label         string             `json:"label"`
	Form          string             `json:"form,omitempty"`
	StrengthLabel string             `json:"strength_label,omitempty"`
	ClinicianRule string             `json:"clinician_rule,omitempty"`
	Active        bool               `json:"active"`
	Schedule      medicationSchedule `json:"schedule"`
	CreatedAt     string             `json:"created_at"`
	Revision      int                `json:"revision"`
	UpdatedAt     string             `json:"updated_at"`
}

type medicationSet struct {
	SchemaVersion string           `json:"schema_version"`
	GeneratedAt   string           `json:"generated_at"`
	Medications   []medicationItem `json:"medications"`
}

type medicationEventItem struct {
	EventID      string     `json:"event_id"`
	MedicationID string     `json:"medication_id"`
	DoseAt       string     `json:"dose_at"`
	ZoneID       string     `json:"zone_id"`
	Status       string     `json:"status"`
	Scheduled    bool       `json:"scheduled"`
	Note         string     `json:"note,omitempty"`
	Provenance   provenance `json:"provenance"`
}

type medicationEventChanges struct {
	Note string `json:"note,omitempty"`
}

type medicationEventCorrection struct {
	CorrectionID  string                 `json:"correction_id"`
	TargetEventID string                 `json:"target_event_id"`
	CreatedAt     string                 `json:"created_at"`
	Reason        string                 `json:"reason"`
	Changes       medicationEventChanges `json:"changes"`
}

type medicationEventSet struct {
	SchemaVersion string                      `json:"schema_version"`
	GeneratedAt   string                      `json:"generated_at"`
	Events        []medicationEventItem       `json:"events"`
	Corrections   []medicationEventCorrection `json:"corrections"`
}

type medicationDataExport struct {
	SchemaVersion string             `json:"schema_version"`
	GeneratedAt   string             `json:"generated_at"`
	MedicationSet medicationSet      `json:"medication_set"`
	EventSet      medicationEventSet `json:"event_set"`
}

type rhythmMarkerItem struct {
	MarkerID   string                 `json:"marker_id"`
	Kind       string                 `json:"kind"`
	StartAt    string                 `json:"start_at"`
	EndAt      string                 `json:"end_at,omitempty"`
	ZoneID     string                 `json:"zone_id"`
	Note       string                 `json:"note,omitempty"`
	Provenance rhythmMarkerProvenance `json:"provenance"`
}

type rhythmMarkerProvenance struct {
	AcquisitionMethod string `json:"acquisition_method"`
	EvidenceStatus    string `json:"evidence_status"`
	RecordedAt        string `json:"recorded_at"`
}

type rhythmMarkerSet struct {
	SchemaVersion string             `json:"schema_version"`
	GeneratedAt   string             `json:"generated_at"`
	Markers       []rhythmMarkerItem `json:"markers"`
}

// reportedStatus is a status the owner reported (ADR-0070).
type reportedStatus struct {
	StatusID   string `json:"status_id"`
	Status     string `json:"status"`
	ReportedAt string `json:"reported_at"`
	ExpiresAt  string `json:"expires_at,omitempty"`
	Shared     bool   `json:"shared"`
}

// sharedSetting is one choice the owner made, which their other devices
// follow (ADR-0074).
type sharedSetting struct {
	SettingID string `json:"setting_id"`
	Name      string `json:"name"`
	Value     any    `json:"value"`
	ChangedAt string `json:"changed_at"`
}

// sourceReport is what a device found when it checked a source (ADR-0054).
type sourceReport struct {
	ReportID        string              `json:"report_id"`
	Source          string              `json:"source"`
	Outcome         string              `json:"outcome"`
	ReportedAt      string              `json:"reported_at"`
	BackgroundReads bool                `json:"background_reads"`
	Covered         *sourceReportWindow `json:"covered,omitempty"`
	Held            *int                `json:"held,omitempty"`
}

type sourceReportWindow struct {
	StartAt string `json:"start_at"`
	EndAt   string `json:"end_at"`
}

type sourceReportSet struct {
	SchemaVersion string         `json:"schema_version"`
	GeneratedAt   string         `json:"generated_at"`
	Reports       []sourceReport `json:"reports"`
}

type clinicalChartRange struct {
	Mode string `json:"mode"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

type clinicalChartInclude struct {
	Forecast      bool `json:"forecast"`
	Medication    bool `json:"medication"`
	RhythmContext bool `json:"rhythm_context"`
}

type clinicalChartRequest struct {
	SchemaVersion string               `json:"schema_version"`
	Range         clinicalChartRange   `json:"range"`
	Orientation   string               `json:"orientation"`
	DayStartHour  int                  `json:"day_start_hour"`
	ZoneID        string               `json:"zone_id"`
	Include       clinicalChartInclude `json:"include"`
	Redactions    []string             `json:"redactions"`
}

type assistantActionTarget struct {
	TaskID                    string `json:"task_id"`
	EarliestStartAt           string `json:"earliest_start_at,omitempty"`
	LatestFinishAt            string `json:"latest_finish_at,omitempty"`
	DurationMinutes           int    `json:"duration_minutes,omitempty"`
	PreferredAfterWakeMinutes int    `json:"preferred_after_wake_minutes,omitempty"`
	ReminderID                string `json:"reminder_id,omitempty"`
}

// assistantAction is a model's reply, which has every property: one that does
// not apply is null.
type assistantAction struct {
	SchemaVersion     string           `json:"schema_version"`
	RecommendedAction string           `json:"recommended_action"`
	Target            assistantTarget  `json:"target"`
	Show              []map[string]any `json:"show"`
	Answer            string           `json:"answer"`
}

type assistantTarget struct {
	TaskID                    string  `json:"task_id"`
	StartAt                   *string `json:"start_at"`
	EarliestStartAt           string  `json:"earliest_start_at"`
	LatestFinishAt            string  `json:"latest_finish_at"`
	DurationMinutes           *int    `json:"duration_minutes"`
	PreferredAfterWakeMinutes int     `json:"preferred_after_wake_minutes"`
	ReminderID                *string `json:"reminder_id"`
}

type directTask struct {
	TaskID            string `json:"task_id"`
	DurationMinutes   int    `json:"duration_minutes"`
	EarliestStartAt   string `json:"earliest_start_at,omitempty"`
	LatestFinishAt    string `json:"latest_finish_at,omitempty"`
	MinimumConfidence string `json:"minimum_confidence,omitempty"`
}

type directAvailability struct {
	Kind       string `json:"kind"`
	StartAt    string `json:"start_at"`
	EndAt      string `json:"end_at"`
	ZoneID     string `json:"zone_id"`
	Confidence string `json:"confidence"`
}

type directFixedEvent struct {
	EventID string `json:"event_id"`
	StartAt string `json:"start_at"`
	EndAt   string `json:"end_at"`
	ZoneID  string `json:"zone_id"`
}

type directPlanningContext struct {
	ZoneID       string               `json:"zone_id"`
	Now          string               `json:"now"`
	EstimateID   string               `json:"estimate_id,omitempty"`
	Tasks        []directTask         `json:"tasks"`
	Availability []directAvailability `json:"availability"`
	FixedEvents  []directFixedEvent   `json:"fixed_events,omitempty"`
}

type directProposalRequest struct {
	SchemaVersion     string                `json:"schema_version"`
	RecommendedAction string                `json:"recommended_action"`
	Target            assistantActionTarget `json:"target"`
	Answer            string                `json:"answer,omitempty"`
	Context           directPlanningContext `json:"context"`
}

type support struct {
	ObservationCount   int    `json:"observation_count"`
	CycleCount         int    `json:"cycle_count"`
	FirstObservationAt string `json:"first_observation_at"`
	LastObservationAt  string `json:"last_observation_at"`
}

type confidence struct {
	Level   string   `json:"level"`
	Reasons []string `json:"reasons"`
}

type uncertainWindow struct {
	EarliestAt string `json:"earliest_at"`
	LatestAt   string `json:"latest_at"`
	ZoneID     string `json:"zone_id"`
}

type minimizedWindow struct {
	EarliestAt string `json:"earliest_at"`
	LatestAt   string `json:"latest_at"`
}

type forecast struct {
	CycleIndex            int             `json:"cycle_index"`
	PredictedSleepWindow  uncertainWindow `json:"predicted_sleep_window"`
	PredictedWakingWindow uncertainWindow `json:"predicted_waking_window"`
}

type phaseEstimate struct {
	SchemaVersion                      string     `json:"schema_version"`
	Status                             string     `json:"status"`
	GeneratedAt                        string     `json:"generated_at"`
	AlgorithmVersion                   string     `json:"algorithm_version"`
	EstimateID                         string     `json:"estimate_id"`
	ObservedSleepStartDriftMinPerCycle int        `json:"observed_sleep_start_drift_minutes_per_cycle"`
	MedianSleepDurationMinutes         int        `json:"median_sleep_duration_minutes"`
	Support                            support    `json:"support"`
	Confidence                         confidence `json:"confidence"`
	Forecasts                          []forecast `json:"forecasts"`
}

type refusal struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type phaseEstimateRefused struct {
	SchemaVersion    string  `json:"schema_version"`
	Status           string  `json:"status"`
	GeneratedAt      string  `json:"generated_at"`
	AlgorithmVersion string  `json:"algorithm_version"`
	Refusal          refusal `json:"refusal"`
}

type task struct {
	TaskID          string `json:"task_id"`
	DurationMinutes int    `json:"duration_minutes"`
	EarliestAt      string `json:"earliest_at"`
	LatestAt        string `json:"latest_at"`
	Preference      string `json:"preference"`
}

type fixedEvent struct {
	EventID string `json:"event_id"`
	StartAt string `json:"start_at"`
	EndAt   string `json:"end_at"`
}

type scheduleRequest struct {
	SchemaVersion string       `json:"schema_version"`
	RequestID     string       `json:"request_id"`
	CreatedAt     string       `json:"created_at"`
	ZoneID        string       `json:"zone_id"`
	EstimateID    string       `json:"estimate_id"`
	Tasks         []task       `json:"tasks"`
	FixedEvents   []fixedEvent `json:"fixed_events"`
}

type proposal struct {
	ProposalID       string     `json:"proposal_id"`
	TaskID           string     `json:"task_id"`
	StartAt          string     `json:"start_at"`
	EndAt            string     `json:"end_at"`
	ZoneID           string     `json:"zone_id"`
	Confidence       confidence `json:"confidence"`
	ExplanationCodes []string   `json:"explanation_codes"`
}

type unplaced struct {
	TaskID string `json:"task_id"`
	Reason string `json:"reason"`
}

type scheduleProposals struct {
	SchemaVersion    string     `json:"schema_version"`
	RequestID        string     `json:"request_id"`
	GeneratedAt      string     `json:"generated_at"`
	AlgorithmVersion string     `json:"algorithm_version"`
	Proposals        []proposal `json:"proposals"`
	Unplaced         []unplaced `json:"unplaced"`
}

type providerStatus struct {
	Configured bool   `json:"configured"`
	Provider   string `json:"provider"`
	Model      string `json:"model,omitempty"`
}

type storedProposal struct {
	ProposalID        string            `json:"proposal_id"`
	ActionID          string            `json:"action_id"`
	ScheduleProposals scheduleProposals `json:"schedule_proposals"`
	Answer            string            `json:"answer,omitempty"`
	CreatedAt         string            `json:"created_at"`
	ExpiresAt         string            `json:"expires_at"`
}

type proposalSummary struct {
	ProposalID    string         `json:"proposalId"`
	Status        string         `json:"status"`
	DecisionToken string         `json:"decisionToken"`
	Payload       storedProposal `json:"payload"`
}

type directProposalResponse struct {
	SchemaVersion string            `json:"schema_version"`
	Backend       providerStatus    `json:"backend"`
	Result        string            `json:"result"`
	Action        string            `json:"action"`
	Answer        string            `json:"answer"`
	Proposals     []proposalSummary `json:"proposals"`
}

type permissions struct {
	PredictedSleepWindow  bool `json:"predicted_sleep_window"`
	PredictedWakingWindow bool `json:"predicted_waking_window"`
	Confidence            bool `json:"confidence"`
	Availability          bool `json:"availability"`
}

type shareProfile struct {
	SchemaVersion string      `json:"schema_version"`
	ProfileID     string      `json:"profile_id"`
	State         string      `json:"state"`
	CreatedAt     string      `json:"created_at"`
	ExpiresAt     string      `json:"expires_at"`
	Permissions   permissions `json:"permissions"`
}

type trustedView struct {
	SchemaVersion         string           `json:"schema_version"`
	GeneratedAt           string           `json:"generated_at"`
	ExpiresAt             string           `json:"expires_at"`
	GrantedFields         []string         `json:"granted_fields"`
	PredictedSleepWindow  *minimizedWindow `json:"predicted_sleep_window,omitempty"`
	PredictedWakingWindow *minimizedWindow `json:"predicted_waking_window,omitempty"`
	Confidence            string           `json:"confidence,omitempty"`
	Notice                string           `json:"notice"`
}

type medicationEvent struct {
	Medication     string `json:"medication"`
	CivilTime      string `json:"civilTime"`
	RelativeToWake string `json:"relativeToWake"`
}

type overviewProjection struct {
	SchemaVersion            string            `json:"schema_version"`
	Status                   string            `json:"status"`
	Refusal                  *refusal          `json:"refusal,omitempty"`
	CurrentEstimatedState    string            `json:"currentEstimatedState,omitempty"`
	TimeSinceWake            string            `json:"timeSinceWake,omitempty"`
	PredictedNextSleepWindow string            `json:"predictedNextSleepWindow,omitempty"`
	DriftEstimate            string            `json:"driftEstimate,omitempty"`
	Confidence               string            `json:"confidence,omitempty"`
	ConfidenceReasons        []string          `json:"confidenceReasons,omitempty"`
	NextUsefulTaskWindow     string            `json:"nextUsefulTaskWindow,omitempty"`
	SharingStatus            string            `json:"sharingStatus,omitempty"`
	MedicationEvents         []medicationEvent `json:"medicationEvents"`
	FixtureMode              bool              `json:"fixtureMode"`
	Disclaimer               string            `json:"disclaimer"`
}

type rhythmBand struct {
	ID            string  `json:"id"`
	Day           string  `json:"day"`
	StartHour     float64 `json:"startHour"`
	DurationHours float64 `json:"durationHours"`
	Kind          string  `json:"kind"`
	StartLabel    string  `json:"startLabel"`
	WakeLabel     string  `json:"wakeLabel"`
	DurationLabel string  `json:"durationLabel"`
	Source        string  `json:"source"`
	Confidence    string  `json:"confidence"`
}

type rhythmNow struct {
	Label string  `json:"label"`
	Day   string  `json:"day"`
	Hour  float64 `json:"hour"`
}

type rhythmDriftPoint struct {
	ID           string  `json:"id"`
	Day          string  `json:"day"`
	OnsetHour    float64 `json:"onsetHour"`
	FitHour      float64 `json:"fitHour"`
	BandLowHour  float64 `json:"bandLowHour"`
	BandHighHour float64 `json:"bandHighHour"`
	OnsetLabel   string  `json:"onsetLabel"`
	Source       string  `json:"source"`
	Confidence   string  `json:"confidence"`
}

type rhythmProjectionBody struct {
	FixtureMode     bool               `json:"fixtureMode"`
	ActogramSummary string             `json:"actogramSummary"`
	ObservedRows    []rhythmBand       `json:"observedRows"`
	ForecastRows    []rhythmBand       `json:"forecastRows"`
	Now             rhythmNow          `json:"now"`
	DriftTitle      string             `json:"driftTitle"`
	SlopeLabel      string             `json:"slopeLabel"`
	DriftConfidence string             `json:"driftConfidence"`
	DriftSummary    string             `json:"driftSummary"`
	YMinHour        float64            `json:"yMinHour"`
	YMaxHour        float64            `json:"yMaxHour"`
	DriftPoints     []rhythmDriftPoint `json:"driftPoints"`
}

type rhythmProjection struct {
	SchemaVersion string                `json:"schema_version"`
	Status        string                `json:"status"`
	Refusal       *refusal              `json:"refusal,omitempty"`
	Projection    *rhythmProjectionBody `json:"projection,omitempty"`
}

type calibrationBucket struct {
	Level               string  `json:"level"`
	Count               int     `json:"count"`
	HitRate             float64 `json:"hitRate"`
	MedianAbsErrorHours float64 `json:"medianAbsErrorHours"`
}

type accuracyReport struct {
	Evaluations         int                 `json:"evaluations"`
	Refusals            int                 `json:"refusals"`
	MedianAbsErrorHours float64             `json:"medianAbsErrorHours"`
	MeanAbsErrorHours   float64             `json:"meanAbsErrorHours"`
	P90AbsErrorHours    float64             `json:"p90AbsErrorHours"`
	HitRate             float64             `json:"hitRate"`
	Calibration         []calibrationBucket `json:"calibration"`
}

type accuracyProjection struct {
	SchemaVersion string          `json:"schema_version"`
	Status        string          `json:"status"`
	Refusal       *refusal        `json:"refusal,omitempty"`
	Report        *accuracyReport `json:"report,omitempty"`
}

func uncertain(center time.Time, radius int) uncertainWindow {
	return uncertainWindow{
		EarliestAt: ts(center.Add(-minutes(radius))),
		LatestAt:   ts(center.Add(minutes(radius))),
		ZoneID:     zoneID,
	}
}

func minimized(center time.Time, radius int) *minimizedWindow {
	return &minimizedWindow{
		EarliestAt: ts(center.Add(-minutes(radius))),
		LatestAt:   ts(center.Add(minutes(radius))),
	}
}

// Build returns every fixture file with deterministic, encoded JSON in a
// stable order. It also enforces the same safety invariants the former Python
// generator did.
func Build() ([]File, error) {
	observations := make([]observation, 0, len(durations)+2)
	for i, d := range durations {
		start := baseStart.Add(time.Duration(i) * cycle)
		end := start.Add(minutes(d))
		observations = append(observations, observation{
			ObservationID: fmt.Sprintf("obs_sleep_%02d", i+1),
			Kind:          "sleep_episode",
			StartAt:       ts(start),
			EndAt:         ts(end),
			ZoneID:        zoneID,
			Sleep:         &sleepInfo{Classification: "principal"},
			Provenance: provenance{
				AcquisitionMethod: "synthetic",
				EvidenceStatus:    "directly_observed",
				RecordedAt:        ts(end.Add(minutes(5))),
				SourceRecordID:    fmt.Sprintf("synthetic-sleep-%02d", i+1),
			},
		})
	}

	napStart := baseStart.Add(6 * cycle).Add(13 * time.Hour)
	observations = append(observations, observation{
		ObservationID: "obs_sleep_nap_01",
		Kind:          "sleep_episode",
		StartAt:       ts(napStart),
		EndAt:         ts(napStart.Add(minutes(45))),
		ZoneID:        zoneID,
		Sleep:         &sleepInfo{Classification: "nap"},
		Provenance: provenance{
			AcquisitionMethod: "synthetic",
			EvidenceStatus:    "directly_observed",
			RecordedAt:        ts(napStart.Add(minutes(50))),
			SourceRecordID:    "synthetic-nap-01",
		},
	})

	activityStart := baseStart.Add(8 * cycle).Add(10 * time.Hour)
	observations = append(observations, observation{
		ObservationID: "obs_activity_01",
		Kind:          "activity_interval",
		StartAt:       ts(activityStart),
		EndAt:         ts(activityStart.Add(minutes(30))),
		ZoneID:        zoneID,
		Activity:      &activityInfo{Level: "active"},
		Provenance: provenance{
			AcquisitionMethod: "synthetic",
			EvidenceStatus:    "directly_observed",
			RecordedAt:        ts(activityStart.Add(minutes(35))),
			SourceRecordID:    "synthetic-activity-01",
		},
	})

	forecastSleep1 := baseStart.Add(10 * cycle)
	forecastSleep2 := baseStart.Add(11 * cycle)
	forecastWake1 := forecastSleep1.Add(minutes(480))
	forecastWake2 := forecastSleep2.Add(minutes(480))

	observationsFixture := observationSet{
		SchemaVersion: "v1",
		GeneratedAt:   ts(generatedAt),
		Observations:  observations,
	}

	correctionsFixture := correctionSet{
		SchemaVersion: "v1",
		GeneratedAt:   ts(generatedAt),
		Corrections: []correction{
			{
				CorrectionID:        "cor_sleep_04_start",
				TargetObservationID: "obs_sleep_04",
				CreatedAt:           "2026-03-08T08:25:00Z",
				Reason:              "user_edit",
				Changes:             correctionChanges{StartAt: "2026-03-08T07:10:00Z"},
			},
			{
				CorrectionID:        "cor_nap_excluded",
				TargetObservationID: "obs_sleep_nap_01",
				CreatedAt:           "2026-03-12T08:00:00Z",
				Reason:              "user_edit",
				Changes:             correctionChanges{Excluded: boolPtr(true)},
			},
		},
	}

	sleepDataExportFixture := sleepDataExport{
		SchemaVersion:  "v1",
		GeneratedAt:    ts(generatedAt),
		ObservationSet: observationsFixture,
		CorrectionSet:  correctionsFixture,
	}

	syncHeld := 0
	syncBatchFixture := syncBatch{
		SchemaVersion: "v1",
		Cursor:        6,
		Records: []syncRecord{
			{
				Seq:       1,
				RecordID:  observationsFixture.Observations[0].ObservationID,
				Kind:      "observation",
				DeviceID:  "device_desktop_01",
				CreatedAt: observationsFixture.Observations[0].Provenance.RecordedAt,
				Payload:   observationsFixture.Observations[0],
			},
			{
				Seq:       2,
				RecordID:  correctionsFixture.Corrections[0].CorrectionID,
				Kind:      "correction",
				DeviceID:  "device_android_01",
				CreatedAt: correctionsFixture.Corrections[0].CreatedAt,
				Payload:   correctionsFixture.Corrections[0],
			},
			{
				Seq:       3,
				RecordID:  "obs_sleep_erased_01",
				Kind:      "tombstone",
				DeviceID:  "device_desktop_01",
				CreatedAt: ts(generatedAt),
				Payload:   syncTombstonePayload{RecordID: "obs_sleep_erased_01"},
			},
			{
				Seq:       4,
				RecordID:  "task_flexible_01_r2",
				Kind:      "task",
				DeviceID:  "device_desktop_01",
				CreatedAt: ts(generatedAt),
				Payload: taskItem{
					TaskID:            "task_flexible_01",
					Title:             "Synthetic paperwork block (rescoped)",
					DurationMinutes:   60,
					Status:            "open",
					CreatedAt:         ts(generatedAt),
					MinimumConfidence: "low",
					Revision:          2,
					UpdatedAt:         ts(generatedAt),
				},
			},
			{
				Seq:       5,
				RecordID:  "event_placement_01",
				Kind:      "placement",
				DeviceID:  "device_desktop_01",
				CreatedAt: ts(generatedAt),
				Payload: syncPlacementPayload{
					PlacementID: "event_placement_01",
					TaskID:      "task_flexible_01",
					StartAt:     ts(generatedAt.Add(minutes(24 * 60))),
					EndAt:       ts(generatedAt.Add(minutes(24*60 + 60))),
					ZoneID:      "America/New_York",
					CreatedAt:   ts(generatedAt),
				},
			},
			{
				Seq:       6,
				RecordID:  "event_synthetic_dentist_r2",
				Kind:      "event",
				DeviceID:  "device_desktop_01",
				CreatedAt: ts(generatedAt),
				Payload: syncEventPayload{
					EventID:   "event_synthetic_dentist",
					Title:     "Synthetic dentist, moved",
					StartAt:   ts(generatedAt.Add(minutes(48 * 60))),
					EndAt:     ts(generatedAt.Add(minutes(48*60 + 45))),
					ZoneID:    "America/New_York",
					Revision:  2,
					CreatedAt: ts(generatedAt.Add(-time.Hour)),
					UpdatedAt: ts(generatedAt),
				},
			},
			{
				Seq:       7,
				RecordID:  "srcrep-5f60718293a4b5c6d7e8f90a",
				Kind:      "source_report",
				DeviceID:  "device_android_01",
				CreatedAt: ts(generatedAt),
				Payload: sourceReport{
					ReportID: "srcrep-5f60718293a4b5c6d7e8f90a", Source: "health_connect", Outcome: "read",
					ReportedAt: ts(generatedAt), BackgroundReads: true,
					Covered: &sourceReportWindow{StartAt: ts(generatedAt.Add(-30 * 24 * time.Hour)), EndAt: ts(generatedAt)},
					Held:    &syncHeld,
				},
			},
			{
				Seq:       8,
				RecordID:  "status_6071829304a5b6c7",
				Kind:      "status",
				DeviceID:  "device_android_01",
				CreatedAt: ts(generatedAt),
				Payload: reportedStatus{
					StatusID: "status_6071829304a5b6c7", Status: "trying_to_sleep",
					ReportedAt: ts(generatedAt), ExpiresAt: ts(generatedAt.Add(10 * time.Hour)), Shared: true,
				},
			},
			{
				Seq:       9,
				RecordID:  "setting-718293a4b5c6d7e8f90a1b2c",
				Kind:      "setting",
				DeviceID:  "device_desktop_01",
				CreatedAt: ts(generatedAt),
				Payload: sharedSetting{
					SettingID: "setting-718293a4b5c6d7e8f90a1b2c", Name: "clock", Value: "24", ChangedAt: ts(generatedAt),
				},
			},
		},
	}

	syncEraseFixture := syncErase{
		SchemaVersion: "v1",
		RecordIDs:     []string{"obs_sleep_erased_01", "corr_sleep_erased_01"},
	}

	taskSetFixture := taskSet{
		SchemaVersion: "v1",
		GeneratedAt:   ts(generatedAt),
		Tasks: []taskItem{
			{
				TaskID:            "task_flexible_01",
				Title:             "Synthetic paperwork block",
				DurationMinutes:   90,
				Status:            "open",
				CreatedAt:         ts(generatedAt),
				LatestFinishAt:    ts(forecastSleep2),
				MinimumConfidence: "low",
			},
			{
				TaskID:                    "task_flexible_02",
				Title:                     "Synthetic errand",
				DurationMinutes:           30,
				Status:                    "done",
				CreatedAt:                 ts(generatedAt),
				PreferredAfterWakeMinutes: 120,
			},
			{
				TaskID:          "task_flexible_03",
				Title:           "Synthetic call to a clinic",
				DurationMinutes: 20,
				Status:          "open",
				CreatedAt:       ts(generatedAt),
				OpenHours: &openHours{ZoneID: zoneID, Days: []openDay{
					{Day: 2, StartLocal: "09:00", EndLocal: "12:30"},
					{Day: 4, StartLocal: "13:00", EndLocal: "17:00"},
				}},
			},
		},
	}

	medicationEventSetFixture := medicationEventSet{
		SchemaVersion: "v2",
		GeneratedAt:   ts(generatedAt),
		Events: []medicationEventItem{
			{
				EventID:      "dose_synthetic_01",
				MedicationID: "med_synthetic_01",
				DoseAt:       ts(generatedAt.Add(-3 * time.Hour)),
				ZoneID:       zoneID,
				Status:       "taken",
				Scheduled:    false,
				Note:         "Synthetic local-only note",
				Provenance: provenance{
					AcquisitionMethod: "manual",
					EvidenceStatus:    "user_reported",
					RecordedAt:        ts(generatedAt.Add(-2 * time.Hour)),
					SourceRecordID:    "synthetic-dose-row-01",
				},
			},
		},
		Corrections: []medicationEventCorrection{
			{
				CorrectionID:  "medcorr_synthetic_01",
				TargetEventID: "dose_synthetic_01",
				CreatedAt:     ts(generatedAt.Add(-time.Hour)),
				Reason:        "user_edit",
				Changes:       medicationEventChanges{Note: "Corrected synthetic local-only note"},
			},
		},
	}
	// A phone's Health Connect checks over two days: a read, the permission
	// taken away, and a read again once it is back, with one record held.
	noneHeld, oneHeld := 0, 1
	sourceReportSetFixture := sourceReportSet{
		SchemaVersion: "v1",
		GeneratedAt:   ts(generatedAt),
		Reports: []sourceReport{
			{
				ReportID: "srcrep-0a1b2c3d4e5f60718293a4b5", Source: "health_connect", Outcome: "read",
				ReportedAt: "2026-03-13T09:00:00Z", BackgroundReads: true,
				Covered: &sourceReportWindow{StartAt: "2026-02-11T09:00:00Z", EndAt: "2026-03-13T09:00:00Z"},
				Held:    &noneHeld,
			},
			{
				ReportID: "srcrep-1b2c3d4e5f60718293a4b5c6", Source: "health_connect", Outcome: "permission_missing",
				ReportedAt: "2026-03-13T15:00:00Z", BackgroundReads: false,
			},
			{
				ReportID: "srcrep-2c3d4e5f60718293a4b5c6d7", Source: "health_connect", Outcome: "read",
				ReportedAt: "2026-03-14T08:30:00Z", BackgroundReads: true,
				Covered: &sourceReportWindow{StartAt: "2026-02-12T08:30:00Z", EndAt: "2026-03-14T08:30:00Z"},
				Held:    &oneHeld,
			},
			{
				ReportID: "srcrep-3d4e5f60718293a4b5c6d7e8", Source: "health_connect", Outcome: "read_failed",
				ReportedAt: "2026-03-14T09:30:00Z", BackgroundReads: true,
			},
			{
				ReportID: "srcrep-4e5f60718293a4b5c6d7e8f9", Source: "health_connect", Outcome: "unavailable",
				ReportedAt: "2026-03-14T10:30:00Z", BackgroundReads: false,
			},
		},
	}

	rhythmMarkerSetFixture := rhythmMarkerSet{
		SchemaVersion: "v1",
		GeneratedAt:   ts(generatedAt),
		Markers: []rhythmMarkerItem{
			{
				MarkerID: "marker_travel_01",
				Kind:     "travel",
				StartAt:  "2026-03-10T15:00:00Z",
				EndAt:    "2026-03-12T20:00:00Z",
				ZoneID:   zoneID,
				Note:     "Synthetic time-zone travel context",
				Provenance: rhythmMarkerProvenance{
					AcquisitionMethod: "manual",
					EvidenceStatus:    "user_reported",
					RecordedAt:        "2026-03-12T21:00:00Z",
				},
			},
			{
				MarkerID: "marker_illness_01",
				Kind:     "illness",
				StartAt:  "2026-03-13T12:00:00Z",
				EndAt:    "2026-03-14T12:00:00Z",
				ZoneID:   zoneID,
				Provenance: rhythmMarkerProvenance{
					AcquisitionMethod: "manual",
					EvidenceStatus:    "user_reported",
					RecordedAt:        "2026-03-14T13:00:00Z",
				},
			},
			{
				MarkerID: "marker_disruption_01",
				Kind:     "disruption",
				StartAt:  "2026-03-14T22:30:00Z",
				ZoneID:   zoneID,
				Note:     "Synthetic interrupted-sleep context",
				Provenance: rhythmMarkerProvenance{
					AcquisitionMethod: "manual",
					EvidenceStatus:    "user_reported",
					RecordedAt:        "2026-03-14T23:00:00Z",
				},
			},
			{
				MarkerID: "marker_forced_schedule_01",
				Kind:     "forced_schedule",
				StartAt:  "2026-03-14T23:30:00Z",
				EndAt:    "2026-03-15T00:00:00Z",
				ZoneID:   zoneID,
				Provenance: rhythmMarkerProvenance{
					AcquisitionMethod: "manual",
					EvidenceStatus:    "user_reported",
					RecordedAt:        "2026-03-15T00:00:00Z",
				},
			},
		},
	}
	clinicalChartRequestFixture := clinicalChartRequest{
		SchemaVersion: "v1",
		Range:         clinicalChartRange{Mode: "custom", From: "2026-03-01", To: "2026-03-31"},
		Orientation:   "24h",
		DayStartHour:  18,
		ZoneID:        zoneID,
		Include:       clinicalChartInclude{Forecast: false, Medication: true, RhythmContext: true},
		Redactions:    []string{"diagnosis", "location", "clinician_rule", "medication_labels", "medication_notes", "rhythm_context_notes"},
	}
	medicationSetFixture := medicationSet{
		SchemaVersion: "v2",
		GeneratedAt:   ts(generatedAt),
		Medications: []medicationItem{
			{
				MedicationID:  "med_synthetic_01",
				Label:         "Synthetic medication record",
				Form:          "tablet",
				StrengthLabel: "user-entered strength",
				ClinicianRule: "Synthetic clinician instruction entered verbatim by the user",
				Active:        true,
				Schedule: medicationSchedule{
					Kind:            "fixed_clock",
					ZoneID:          zoneID,
					CivilTimes:      []string{"09:00", "21:00"},
					ReminderEnabled: true,
				},
				CreatedAt: ts(generatedAt.Add(-14 * 24 * time.Hour)),
				Revision:  2,
				UpdatedAt: ts(generatedAt.Add(-time.Hour)),
			},
		},
	}
	medicationDataExportFixture := medicationDataExport{
		SchemaVersion: "v2",
		GeneratedAt:   ts(generatedAt),
		MedicationSet: medicationSetFixture,
		EventSet:      medicationEventSetFixture,
	}

	assistantActionFixture := assistantAction{
		SchemaVersion:     "v1",
		RecommendedAction: "propose_place_task",
		Target: assistantTarget{
			TaskID:                    "task_flexible_01",
			EarliestStartAt:           ts(forecastWake1.Add(minutes(30))),
			LatestFinishAt:            ts(forecastSleep2.Add(-2 * time.Hour)),
			PreferredAfterWakeMinutes: 90,
		},
		Show: []map[string]any{
			{"kind": "days", "first_day": forecastWake1.Format(time.DateOnly), "last_day": forecastSleep2.Format(time.DateOnly), "hours_of": nil, "from": "09:00", "to": "17:00"},
			{"kind": "drawing", "height": 110, "svg": "<clock cx='60' cy='55' r='50' time='16:14'/>", "caption": "Fourteen minutes past four"},
		},
		Answer: "I suggest [task_flexible_01] soon after you wake.",
	}

	directProposalRequestFixture := directProposalRequest{
		SchemaVersion:     "v1",
		RecommendedAction: "propose_place_task",
		Target:            assistantActionTarget{TaskID: "task_flexible_01"},
		Context: directPlanningContext{
			ZoneID:     zoneID,
			Now:        ts(generatedAt),
			EstimateID: "estimate_synthetic_01",
			Tasks: []directTask{
				{
					TaskID:            "task_flexible_01",
					DurationMinutes:   30,
					EarliestStartAt:   ts(forecastWake1.Add(minutes(30))),
					LatestFinishAt:    ts(forecastSleep2.Add(-2 * time.Hour)),
					MinimumConfidence: "low",
				},
			},
			Availability: []directAvailability{
				{
					Kind:       "predicted_wake",
					StartAt:    ts(forecastWake1),
					EndAt:      ts(forecastSleep2.Add(-1 * time.Hour)),
					ZoneID:     zoneID,
					Confidence: "medium",
				},
			},
			FixedEvents: []directFixedEvent{
				{
					EventID: "event_fixed_01",
					StartAt: ts(forecastWake1.Add(2 * time.Hour)),
					EndAt:   ts(forecastWake1.Add(3 * time.Hour)),
					ZoneID:  zoneID,
				},
			},
		},
	}

	estimateFixture := phaseEstimate{
		SchemaVersion:                      "v1",
		Status:                             "estimated",
		GeneratedAt:                        ts(generatedAt),
		AlgorithmVersion:                   "theil-sen-sleep-start-v1",
		EstimateID:                         "estimate_synthetic_01",
		ObservedSleepStartDriftMinPerCycle: 50,
		MedianSleepDurationMinutes:         480,
		Support: support{
			ObservationCount:   10,
			CycleCount:         10,
			FirstObservationAt: ts(baseStart),
			LastObservationAt:  ts(baseStart.Add(9 * cycle)),
		},
		Confidence: confidence{
			Level: "medium",
			Reasons: []string{
				"ten principal synthetic sleep episodes support the estimate",
				"forecast uncertainty widens with horizon",
			},
		},
		Forecasts: []forecast{
			{
				CycleIndex:            11,
				PredictedSleepWindow:  uncertain(forecastSleep1, 30),
				PredictedWakingWindow: uncertain(forecastWake1, 45),
			},
			{
				CycleIndex:            12,
				PredictedSleepWindow:  uncertain(forecastSleep2, 45),
				PredictedWakingWindow: uncertain(forecastWake2, 60),
			},
		},
	}

	refusedEstimateFixture := phaseEstimateRefused{
		SchemaVersion:    "v1",
		Status:           "refused",
		GeneratedAt:      ts(generatedAt),
		AlgorithmVersion: "theil-sen-sleep-start-v1",
		Refusal: refusal{
			Code:    "insufficient_data",
			Message: "Need at least seven usable principal sleep episodes; found three.",
		},
	}

	scheduleRequestFixture := scheduleRequest{
		SchemaVersion: "v1",
		RequestID:     "schedule_request_01",
		CreatedAt:     ts(generatedAt),
		ZoneID:        zoneID,
		EstimateID:    "estimate_synthetic_01",
		Tasks: []task{
			{
				TaskID:          "task_flexible_01",
				DurationMinutes: 30,
				EarliestAt:      ts(forecastWake1.Add(minutes(30))),
				LatestAt:        ts(forecastSleep2.Add(-2 * time.Hour)),
				Preference:      "predicted_waking_window",
			},
			{
				TaskID:          "task_flexible_02",
				DurationMinutes: 90,
				EarliestAt:      ts(forecastWake1),
				LatestAt:        ts(forecastWake1.Add(minutes(30))),
				Preference:      "any_available",
			},
		},
		FixedEvents: []fixedEvent{
			{
				EventID: "event_fixed_01",
				StartAt: ts(forecastWake1.Add(2 * time.Hour)),
				EndAt:   ts(forecastWake1.Add(3 * time.Hour)),
			},
		},
	}

	proposalStart := forecastWake1.Add(minutes(30))
	scheduleProposalsFixture := scheduleProposals{
		SchemaVersion:    "v1",
		RequestID:        "schedule_request_01",
		GeneratedAt:      ts(generatedAt),
		AlgorithmVersion: "deterministic-proposal-v1",
		Proposals: []proposal{
			{
				ProposalID: "proposal_task_01",
				TaskID:     "task_flexible_01",
				StartAt:    ts(proposalStart),
				EndAt:      ts(proposalStart.Add(minutes(30))),
				ZoneID:     zoneID,
				Confidence: confidence{
					Level:   "medium",
					Reasons: []string{"proposal uses an uncertain predicted waking window"},
				},
				ExplanationCodes: []string{
					"within_predicted_waking_window",
					"avoids_fixed_event",
					"within_task_bounds",
					"uncertainty_buffer_applied",
				},
			},
		},
		Unplaced: []unplaced{
			{TaskID: "task_flexible_02", Reason: "no_available_interval"},
		},
	}

	coverageStart := generatedAt.Add(-366 * 24 * time.Hour)
	coverageEnd := generatedAt.Add(732 * 24 * time.Hour)
	calendarEventSetFixture := calendarEventSet{
		SchemaVersion: "v1",
		GeneratedAt:   ts(generatedAt),
		Sources: []calendarSource{
			{
				SourceID:        "calendar_source_ics_01",
				Label:           "Synthetic commitments",
				Kind:            "ics",
				ReadOnly:        true,
				CoverageStartAt: ts(coverageStart),
				CoverageEndAt:   ts(coverageEnd),
				LastImportedAt:  ts(generatedAt),
			},
			{
				SourceID:        "calendar_source_zeitboard",
				Label:           "Times you accepted",
				Kind:            "zeitboard",
				ReadOnly:        false,
				CoverageStartAt: ts(coverageStart),
				CoverageEndAt:   ts(coverageEnd),
				LastImportedAt:  ts(generatedAt),
			},
		},
		Events: []calendarEvent{
			{
				EventID:        "calendar_event_imported_01",
				SourceID:       "calendar_source_ics_01",
				SourceRecordID: "fixture-event-01@zeitboard.local/20260315T190000Z",
				Title:          "Synthetic fixed commitment",
				StartAt:        ts(forecastWake1.Add(2 * time.Hour)),
				EndAt:          ts(forecastWake1.Add(3 * time.Hour)),
				ZoneID:         zoneID,
				AllDay:         false,
				Busy:           true,
				Ownership:      "imported",
				CreatedAt:      ts(generatedAt),
				Location:       "Synthetic location",
			},
			{
				EventID:        "calendar_event_owned_01",
				SourceID:       "calendar_source_zeitboard",
				SourceRecordID: "proposal_task_01",
				Title:          "Synthetic paperwork block",
				StartAt:        ts(proposalStart),
				EndAt:          ts(proposalStart.Add(minutes(30))),
				ZoneID:         zoneID,
				AllDay:         false,
				Busy:           true,
				Ownership:      "app_owned",
				CreatedAt:      ts(generatedAt),
				TaskID:         "task_flexible_01",
				TaskRevision:   1,
				ProposalID:     "proposal_task_01",
			},
		},
	}

	directProposalResponseFixture := directProposalResponse{
		SchemaVersion: "v1",
		Backend:       providerStatus{Configured: false, Provider: "disabled"},
		Result:        "proposal_pending",
		Action:        "propose_place_task",
		Answer:        "I queued a schedule proposal for approval. It awaits human approval.",
		Proposals: []proposalSummary{
			{
				ProposalID:    "proposal_task_01",
				Status:        "pending",
				DecisionToken: "fixture_decision_token_01",
				Payload: storedProposal{
					ProposalID:        "proposal_task_01",
					ActionID:          "propose_place_task",
					ScheduleProposals: scheduleProposalsFixture,
					CreatedAt:         ts(generatedAt),
					ExpiresAt:         ts(generatedAt.Add(15 * time.Minute)),
				},
			},
		},
	}

	shareProfileDefaultDeny := shareProfile{
		SchemaVersion: "v1",
		ProfileID:     "share_profile_deny_01",
		State:         "active",
		CreatedAt:     ts(generatedAt),
		ExpiresAt:     ts(generatedAt.Add(24 * time.Hour)),
		Permissions:   permissions{},
	}

	shareProfileAllowlisted := shareProfile{
		SchemaVersion: "v1",
		ProfileID:     "share_profile_allow_01",
		State:         "active",
		CreatedAt:     ts(generatedAt),
		ExpiresAt:     ts(generatedAt.Add(24 * time.Hour)),
		Permissions: permissions{
			PredictedSleepWindow:  true,
			PredictedWakingWindow: true,
			Confidence:            true,
			Availability:          false,
		},
	}

	trustedViewDefaultDeny := trustedView{
		SchemaVersion: "v1",
		GeneratedAt:   ts(generatedAt),
		ExpiresAt:     ts(generatedAt.Add(24 * time.Hour)),
		GrantedFields: []string{},
		Notice:        notice,
	}

	trustedViewFixture := trustedView{
		SchemaVersion: "v1",
		GeneratedAt:   ts(generatedAt),
		ExpiresAt:     ts(generatedAt.Add(24 * time.Hour)),
		GrantedFields: []string{
			"predicted_sleep_window",
			"predicted_waking_window",
			"confidence",
		},
		PredictedSleepWindow:  minimized(forecastSleep1, 30),
		PredictedWakingWindow: minimized(forecastWake1, 45),
		Confidence:            "medium",
		Notice:                notice,
	}

	overviewFixture := overviewProjection{
		SchemaVersion:            "v1",
		Status:                   "estimated",
		CurrentEstimatedState:    "Likely awake",
		TimeSinceWake:            "19 hours 30 minutes",
		PredictedNextSleepWindow: "Mar 15, 8:20 AM EDT to Mar 15, 5:35 PM EDT",
		DriftEstimate:            "+50 minutes per observed sleep cycle",
		Confidence:               "medium",
		ConfidenceReasons: []string{
			"10 usable principal sleep episodes",
			"robust residual spread about 0s",
		},
		NextUsefulTaskWindow: "Task sync is not configured yet.",
		SharingStatus:        "Server projection only; trusted sharing remains default-deny.",
		MedicationEvents:     []medicationEvent{},
		FixtureMode:          false,
		Disclaimer:           "The forecast is worked out from the sleep you recorded. It is not medical advice.",
	}

	rhythmFixture := rhythmProjection{
		SchemaVersion: "v1",
		Status:        "estimated",
		Projection: &rhythmProjectionBody{
			FixtureMode:     false,
			ActogramSummary: "Double-plotted actogram of synced sleep with widening predicted sleep windows, all derived from the server estimate.",
			ObservedRows: []rhythmBand{
				{
					ID:            "observed-1",
					Day:           "Mar 14",
					StartHour:     7.67,
					DurationHours: 8,
					Kind:          "observed",
					StartLabel:    "Mar 14, 7:40 AM",
					WakeLabel:     "Mar 14, 3:40 PM",
					DurationLabel: "8 hr 0 min",
					Source:        "Sample",
					Confidence:    "High",
				},
				{
					ID:            "observed-2",
					Day:           "Mar 13",
					StartHour:     6.83,
					DurationHours: 8,
					Kind:          "observed",
					StartLabel:    "Mar 13, 6:50 AM",
					WakeLabel:     "Mar 13, 2:50 PM",
					DurationLabel: "8 hr 0 min",
					Source:        "Sample",
					Confidence:    "High",
				},
			},
			ForecastRows: []rhythmBand{
				{
					ID:            "forecast-1",
					Day:           "Mar 15",
					StartHour:     8.33,
					DurationHours: 9.25,
					Kind:          "forecast",
					StartLabel:    "Mar 15, 8:20 AM at the earliest",
					WakeLabel:     "Mar 15, 5:35 PM at the latest",
					DurationLabel: "9 hr 15 min range",
					Source:        "Forecast, your next sleep",
					Confidence:    "Medium",
				},
				{
					ID:            "forecast-2",
					Day:           "Mar 16",
					StartHour:     9,
					DurationHours: 9.75,
					Kind:          "forecast",
					StartLabel:    "Mar 16, 9:00 AM at the earliest",
					WakeLabel:     "Mar 16, 6:45 PM at the latest",
					DurationLabel: "9 hr 45 min range",
					Source:        "Forecast, 2 sleeps ahead",
					Confidence:    "Medium",
				},
			},
			Now:             rhythmNow{Label: "now", Day: "Mar 15", Hour: 12},
			DriftTitle:      "Sleep-onset drift",
			SlopeLabel:      "+50 min per cycle",
			DriftConfidence: "Medium",
			DriftSummary:    "Sleep onset drifts later by about 50 minutes per observed sleep cycle with medium confidence.",
			YMinHour:        2.5,
			YMaxHour:        10.5,
			DriftPoints: []rhythmDriftPoint{
				{
					ID:           "drift-1",
					Day:          "Mar 5",
					OnsetHour:    4.5,
					FitHour:      4.5,
					BandLowHour:  4,
					BandHighHour: 5,
					OnsetLabel:   "4:30 AM",
					Source:       "Sample",
					Confidence:   "High",
				},
				{
					ID:           "drift-2",
					Day:          "Mar 6",
					OnsetHour:    5.33,
					FitHour:      5.33,
					BandLowHour:  4.83,
					BandHighHour: 5.83,
					OnsetLabel:   "5:20 AM",
					Source:       "Sample",
					Confidence:   "High",
				},
			},
		},
	}

	accuracyFixture := accuracyProjection{
		SchemaVersion: "v1",
		Status:        "estimated",
		Report: &accuracyReport{
			Evaluations:         3,
			Refusals:            0,
			MedianAbsErrorHours: 0,
			MeanAbsErrorHours:   0,
			P90AbsErrorHours:    0,
			HitRate:             1,
			Calibration: []calibrationBucket{
				{
					Level:               "medium",
					Count:               3,
					HitRate:             1,
					MedianAbsErrorHours: 0,
				},
			},
		},
	}

	if err := assertSafety(observationsFixture, trustedViewDefaultDeny, trustedViewFixture); err != nil {
		return nil, err
	}

	values := map[fixtureID]any{
		"v1/observations":                 observationsFixture,
		"v1/corrections":                  correctionsFixture,
		"v1/sleep-data-export":            sleepDataExportFixture,
		"v1/sync-batch":                   syncBatchFixture,
		"v1/sync-android-source-revision": androidSourceRevisionFixture(),
		"v1/sync-android-source-presence": androidSourcePresenceFixture(),
		"v1/sync-android-tapped-sleep":    androidTappedSleepFixture(),
		"v2/companion":                    companionFixture(false),
		"v1/sleep-review":                 sleepReviewFixture(),
		"v2/companion-moved":              movedCompanionFixture(),
		"v2/companion-refused":            companionFixture(true),
		"v1/sync-erase":                   syncEraseFixture,
		"v1/task-set":                     taskSetFixture,
		"v1/calendar-event-set":           calendarEventSetFixture,
		"v1/rhythm-marker-set":            rhythmMarkerSetFixture,
		"v1/source-report-set":            sourceReportSetFixture,
		"v1/clinical-chart-request":       clinicalChartRequestFixture,
		"v1/assistant-action":             assistantActionFixture,
		"v1/direct-proposal-request":      directProposalRequestFixture,
		"v1/phase-estimate":               estimateFixture,
		"v1/phase-estimate-refused":       refusedEstimateFixture,
		"v1/schedule-request":             scheduleRequestFixture,
		"v1/schedule-proposals":           scheduleProposalsFixture,
		"v1/proposal-response":            directProposalResponseFixture,
		"v1/share-profile-default-deny":   shareProfileDefaultDeny,
		"v1/share-profile-allowlisted":    shareProfileAllowlisted,
		"v1/trusted-view-default-deny":    trustedViewDefaultDeny,
		"v1/trusted-view":                 trustedViewFixture,
		"v1/overview":                     overviewFixture,
		"v1/rhythm":                       rhythmFixture,
		"v1/accuracy":                     accuracyFixture,
		"v2/medication-set":               medicationSetFixture,
		"v2/medication-event-set":         medicationEventSetFixture,
		"v2/medication-data-export":       medicationDataExportFixture,
	}
	return encodeFixtureManifest(fixtureManifest, values)
}

func encodeFixtureManifest(specs []fixtureSpec, values map[fixtureID]any) ([]File, error) {
	files := make([]File, 0, len(specs))
	seenIDs := make(map[fixtureID]struct{}, len(specs))
	seenPaths := make(map[string]struct{}, len(specs))
	for _, spec := range specs {
		if spec.id == "" || spec.Version == "" || spec.Name == "" || spec.Schema == "" {
			return nil, fmt.Errorf("fixture manifest contains incomplete entry for %q", spec.id)
		}
		if !validPathElement(spec.Version) || !validPathElement(spec.Name) || !validPathElement(spec.Schema) {
			return nil, fmt.Errorf("fixture manifest entry %q contains a non-base path component", spec.id)
		}
		if !strings.HasSuffix(spec.Name, ".json") || !strings.HasSuffix(spec.Schema, ".schema.json") {
			return nil, fmt.Errorf("fixture manifest entry %q has invalid fixture or schema suffix", spec.id)
		}
		if _, duplicate := seenIDs[spec.id]; duplicate {
			return nil, fmt.Errorf("fixture manifest contains duplicate id %q", spec.id)
		}
		seenIDs[spec.id] = struct{}{}
		generatedPath := spec.GeneratedPath()
		if _, duplicate := seenPaths[generatedPath]; duplicate {
			return nil, fmt.Errorf("fixture manifest contains duplicate generated path %q", generatedPath)
		}
		seenPaths[generatedPath] = struct{}{}

		value, ok := values[spec.id]
		if !ok {
			return nil, fmt.Errorf("fixture manifest entry %q has no generated value", spec.id)
		}
		data, err := encode(value)
		if err != nil {
			return nil, fmt.Errorf("encode %s: %w", generatedPath, err)
		}
		files = append(files, File{ManifestEntry: spec.ManifestEntry, Data: data})
	}

	var unexpected []string
	for id := range values {
		if _, ok := seenIDs[id]; !ok {
			unexpected = append(unexpected, string(id))
		}
	}
	if len(unexpected) > 0 {
		sort.Strings(unexpected)
		return nil, fmt.Errorf("generated fixture values are absent from the manifest: %v", unexpected)
	}
	return files, nil
}

func validPathElement(value string) bool {
	return value != "" && value != "." && value != ".." && !strings.ContainsAny(value, `/\`)
}

// encode matches the former Python json.dumps(indent=2) + "\n" output: two
// space indent, no HTML escaping, trailing newline.
func encode(value any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

var forbiddenTrustedKeys = map[string]struct{}{
	"calendar_text": {}, "diagnosis": {}, "location": {}, "medication": {},
	"notes": {}, "observation_id": {}, "profile_id": {}, "provenance": {},
	"raw_activity": {}, "zone_id": {},
}

func assertSafety(observations observationSet, trustedViews ...trustedView) error {
	for _, obs := range observations.Observations {
		if obs.Provenance.AcquisitionMethod != "synthetic" {
			return fmt.Errorf("observation %s is not synthetic", obs.ObservationID)
		}
	}
	for _, view := range trustedViews {
		data, err := json.Marshal(view)
		if err != nil {
			return err
		}
		var decoded any
		if err := json.Unmarshal(data, &decoded); err != nil {
			return err
		}
		if err := walkForbidden(decoded); err != nil {
			return err
		}
	}
	return nil
}

func walkForbidden(value any) error {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if _, bad := forbiddenTrustedKeys[key]; bad {
				return fmt.Errorf("trusted view contains forbidden key: %s", key)
			}
			if err := walkForbidden(child); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range v {
			if err := walkForbidden(child); err != nil {
				return err
			}
		}
	}
	return nil
}

// Android and Go tests consume this same synthetic wire fixture.
func androidSourceRevisionFixture() syncBatch {
	const observationID = "hc-18a9d62fc1ee92e8a9435e8e"
	const correctionID = "cor-5dde5096ea7a1d4f459dde8b"
	return syncBatch{SchemaVersion: "v1", Cursor: 2, Records: []syncRecord{
		{Seq: 1, RecordID: observationID, Kind: "observation", DeviceID: "device_android_synthetic", CreatedAt: "2026-09-02T11:01:00Z", Payload: map[string]any{
			"observation_id": observationID, "kind": "sleep_episode", "start_at": "2026-09-02T02:00:00Z", "end_at": "2026-09-02T10:00:00Z", "zone_id": "UTC",
			"sleep":      map[string]any{"classification": "principal"},
			"provenance": map[string]any{"acquisition_method": "health_connect", "evidence_status": "directly_observed", "recorded_at": "2026-09-02T11:00:00.123456789Z", "source_record_id": "sleep-1"},
		}},
		{Seq: 2, RecordID: correctionID, Kind: "correction", DeviceID: "device_android_synthetic", CreatedAt: "2026-09-02T11:02:00Z", Payload: map[string]any{
			"correction_id": correctionID, "target_observation_id": observationID, "created_at": "2026-09-02T11:00:00.123456790Z", "reason": "source_conflict", "acquisition_method": "health_connect",
			"changes": map[string]any{"start_at": "2026-09-02T02:02:00Z", "end_at": "2026-09-02T10:00:00Z"},
		}},
	}}
}

// A night recorded on another clock, which the provider then removed and
// put back (ADR-0072, ADR-0073). Android and Go tests consume this fixture too.
// androidTappedSleepFixture is a night recorded with the phone's two buttons at
// home, and a nap recorded on a clock away from it (ADR-0080).
func androidTappedSleepFixture() syncBatch {
	slept := func(seq int, id, start, end, classification, at string, offset map[string]any) syncRecord {
		payload := map[string]any{
			"observation_id": id, "kind": "sleep_episode", "start_at": start, "end_at": end, "zone_id": "America/New_York",
			"sleep":      map[string]any{"classification": classification},
			"provenance": map[string]any{"acquisition_method": "manual", "evidence_status": "user_reported", "recorded_at": at},
		}
		if offset != nil {
			payload["source_offset"] = offset
		}
		return syncRecord{Seq: seq, RecordID: id, Kind: "observation", DeviceID: "device_android_synthetic", CreatedAt: at, Payload: payload}
	}
	return syncBatch{SchemaVersion: "v1", Cursor: 2, Records: []syncRecord{
		slept(1, "sleep-0a1b2c3d4e5f60718293a4b5", "2026-12-22T06:20:00Z", "2026-12-22T14:05:00Z", "principal", "2026-12-22T14:05:00.250Z", nil),
		slept(2, "sleep-1b2c3d4e5f60718293a4b5c6", "2026-12-23T13:00:00Z", "2026-12-23T14:10:00Z", "nap", "2026-12-23T14:10:00Z", map[string]any{"start_seconds": 3600, "end_seconds": 3600}),
	}}
}

func androidSourcePresenceFixture() syncBatch {
	const observationID = "hc-90cd6e64cc7f8482c378e0dd"
	presence := func(seq int, id, at, reason string, removed bool) syncRecord {
		return syncRecord{Seq: seq, RecordID: id, Kind: "correction", DeviceID: "device_android_synthetic", CreatedAt: at, Payload: map[string]any{
			"correction_id": id, "target_observation_id": observationID, "created_at": at, "reason": reason, "acquisition_method": "health_connect",
			"changes": map[string]any{"excluded": removed},
		}}
	}
	return syncBatch{SchemaVersion: "v1", Cursor: 3, Records: []syncRecord{
		{Seq: 1, RecordID: observationID, Kind: "observation", DeviceID: "device_android_synthetic", CreatedAt: "2026-09-05T05:11:00Z", Payload: map[string]any{
			"observation_id": observationID, "kind": "sleep_episode", "start_at": "2026-09-04T21:00:00Z", "end_at": "2026-09-05T05:00:00Z", "zone_id": "America/New_York",
			"sleep":         map[string]any{"classification": "principal"},
			"provenance":    map[string]any{"acquisition_method": "health_connect", "evidence_status": "directly_observed", "recorded_at": "2026-09-05T05:10:00Z", "source_record_id": "sleep-away"},
			"source_offset": map[string]any{"start_seconds": 7200, "end_seconds": 7200},
		}},
		presence(2, "cor-d77ebd1eed7eac99ad73ecb0", "2026-09-06T12:00:00Z", "source_deleted", true),
		presence(3, "cor-7f285d0794ca0fabb80f1c6c", "2026-09-07T12:00:00Z", "source_restored", false),
	}}
}

func sleepReviewFixture() map[string]any {
	window := map[string]any{"start_at": "2026-03-05T04:30:00.123456789Z", "end_at": "2026-03-05T12:30:00.987654321Z", "zone_id": zoneID}
	return map[string]any{
		"schema_version": "v1", "source_cursor": 3, "generated_at": "2026-03-05T14:00:00Z",
		"observation_id": "obs_review", "source_revision": "2026-03-05T12:35:00Z",
		"source_window": window, "effective_window": window, "sleep_classification": "principal", "excluded": false, "removed_at_source": false, "needs_review": true,
		"manual_corrections": []any{
			map[string]any{"correction_id": "cor_review_1", "created_at": "2026-03-05T13:00:00Z", "changes": map[string]any{"start_at": "2026-03-05T04:10:00Z"}},
			map[string]any{"correction_id": "cor_review_2", "created_at": "2026-03-05T13:00:00Z", "changes": map[string]any{"start_at": "2026-03-05T04:20:00Z", "excluded": true}},
		},
	}
}

// movedCompanionFixture is a forecast after a sleep that began far from the
// rhythm: a wide first window, low confidence, and the note that says why.
func movedCompanionFixture() map[string]any {
	result := companionFixture(false)
	note := "Your last sleep began about 10 hours later than your rhythm. It is too soon to say whether your rhythm moved with it, so these times allow for both."
	result["note"] = note
	result["confidence"] = map[string]any{"level": "low", "reasons": []string{note}}
	result["forecasts"] = []any{map[string]any{
		"predicted_sleep_window":  map[string]any{"start_at": "2026-09-03T03:00:00Z", "end_at": "2026-09-03T23:00:00Z", "zone_id": "UTC"},
		"predicted_waking_window": map[string]any{"start_at": "2026-09-03T12:00:00Z", "end_at": "2026-09-04T15:00:00Z", "zone_id": "UTC"},
	}}
	result["waking_until"] = "2026-09-03T15:00:00Z"
	return result
}

func companionFixture(refused bool) map[string]any {
	result := map[string]any{
		"schema_version": "v2", "contains_synthetic_data": true, "source_cursor": 2, "generated_at": "2026-09-02T12:00:00Z", "valid_until": "2026-09-02T12:15:00Z",
		"algorithm_version": "own-pace/v4", "server_version": "0.1.0", "provenance": "self_hosted_synced_sleep", "status": "estimated",
		"freshness":  map[string]any{"state": "current", "reason": "", "explanation": "Based on recent synced sleep."},
		"confidence": map[string]any{"level": "medium", "reasons": []string{"Synthetic contract example with explicit uncertainty."}},
		"forecasts": []any{map[string]any{
			"predicted_sleep_window":  map[string]any{"start_at": "2026-09-03T03:00:00Z", "end_at": "2026-09-03T04:00:00Z", "zone_id": "UTC"},
			"predicted_waking_window": map[string]any{"start_at": "2026-09-03T12:00:00Z", "end_at": "2026-09-03T22:00:00Z", "zone_id": "UTC"},
		}},
		"sleep":        []any{map[string]any{"row_id": "sleep_synthetic", "start_at": "2026-09-02T02:02:00Z", "end_at": "2026-09-02T10:00:00Z", "zone_id": "UTC", "classification": "principal", "corrected": true}},
		"waking_until": "2026-09-03T03:30:00Z",
	}
	if refused {
		delete(result, "waking_until")
		result["status"] = "refused"
		message := "ZeitBoard needs 7 nights of main sleep to look ahead, and has 1 so far."
		result["refusal"] = map[string]any{"code": "insufficient_data", "message": message}
		result["freshness"] = map[string]any{"state": "withheld", "reason": "insufficient_data", "explanation": message}
		result["forecasts"] = []any{}
		delete(result, "confidence")
	}
	return result
}
