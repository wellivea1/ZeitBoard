package syncmodel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"

	"non24.app/core/domain"
	"non24.app/core/markers"
	"non24.app/core/medication"
	"non24.app/core/ownerevents"
	"non24.app/core/presence"
	"non24.app/core/sharedsetting"
	"non24.app/core/sleepv1"
	"non24.app/core/sources"
)

var identifierPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{2,63}$`)

// Pushable reports whether a device may push records of a kind. Tombstones
// are minted only by the server's erase endpoint.
func Pushable(kind Kind) bool {
	switch kind {
	case KindObservation, KindCorrection, KindTask, KindPlacement, KindEvent,
		KindMedication, KindMedicationEvent, KindMedicationCorrection, KindContextMarker, KindSourceReport, KindStatus, KindSetting:
		return true
	default:
		return false
	}
}

func ValidatePushRequest(req *PushRequest) error {
	if req.SchemaVersion != SchemaVersion {
		return errors.New("unsupported schema version")
	}
	if len(req.Records) == 0 {
		return errors.New("at least one record is required")
	}
	if len(req.Records) > MaxRecordsPerPush {
		return errors.New("too many records")
	}

	seen := map[string]struct{}{}
	for i := range req.Records {
		record := &req.Records[i]
		if err := validateIdentifier(record.RecordID, "recordId"); err != nil {
			return err
		}
		if _, ok := seen[record.RecordID]; ok {
			return fmt.Errorf("duplicate recordId %q", record.RecordID)
		}
		seen[record.RecordID] = struct{}{}
		if !Pushable(record.Kind) {
			return errors.New("unsupported record kind")
		}
		if record.CreatedAt.IsZero() {
			return errors.New("createdAt is required")
		}
		record.CreatedAt = record.CreatedAt.UTC()
		if len(record.Payload) == 0 {
			return errors.New("payload is required")
		}
		if len(record.Payload) > MaxPayloadBytes {
			return errors.New("payload is too large")
		}
		compact, err := compactJSON(record.Payload)
		if err != nil {
			return errors.New("payload must be valid JSON")
		}
		record.Payload = compact
		if err := validatePayload(record.Kind, record.RecordID, record.Payload); err != nil {
			return err
		}
	}
	return nil
}

// ValidateEraseRequest bounds and validates an erase request. Erasure is
// intentionally push-shaped only: clients name record ids; the server mints
// the tombstones.
func ValidateEraseRequest(req *EraseRequest) error {
	if req.SchemaVersion != SchemaVersion {
		return errors.New("unsupported schema version")
	}
	if len(req.RecordIDs) == 0 {
		return errors.New("at least one record id is required")
	}
	if len(req.RecordIDs) > MaxRecordsPerPush {
		return errors.New("too many record ids")
	}
	seen := map[string]struct{}{}
	for _, id := range req.RecordIDs {
		if err := validateIdentifier(id, "record_id"); err != nil {
			return err
		}
		if _, ok := seen[id]; ok {
			return fmt.Errorf("duplicate record_id %q", id)
		}
		seen[id] = struct{}{}
	}
	return nil
}

func validatePayload(kind Kind, recordID string, payload json.RawMessage) error {
	switch kind {
	case KindObservation:
		return validateObservation(recordID, payload)
	case KindCorrection:
		return validateCorrection(recordID, payload)
	case KindTask:
		return validateTask(recordID, payload)
	case KindPlacement:
		return validatePlacement(recordID, payload)
	case KindEvent:
		return validateEvent(recordID, payload)
	case KindMedication:
		return validateMedication(recordID, payload)
	case KindMedicationEvent:
		return validateMedicationEvent(recordID, payload)
	case KindMedicationCorrection:
		return validateMedicationCorrection(recordID, payload)
	case KindContextMarker:
		return validateContextMarker(recordID, payload)
	case KindSourceReport:
		return validateSourceReport(recordID, payload)
	case KindStatus:
		return validateStatus(recordID, payload)
	case KindSetting:
		return validateSetting(recordID, payload)
	default:
		return errors.New("unsupported record kind")
	}
}

// validateEvent accepts one revision of an event under the id its revision
// names. The desktop's store validates events with the same code.
func validateEvent(recordID string, payload json.RawMessage) error {
	var record ownerevents.Record
	if err := decodeStrict(payload, &record); err != nil {
		return errors.New("invalid event payload")
	}
	if err := record.Validate(); err != nil {
		return fmt.Errorf("invalid event: %w", err)
	}
	if recordID != ownerevents.RecordID(record.EventID, record.Revision) {
		return errors.New("an event's recordId must be <event_id>_r<revision>")
	}
	return nil
}

// The medication and marker records are validated by the same code that
// validates them in the desktop's store (core/medication, core/markers), so
// the two cannot disagree about what a valid record is.

func validateMedication(recordID string, payload json.RawMessage) error {
	var record medication.Record
	if err := decodeStrict(payload, &record); err != nil {
		return errors.New("invalid medication payload")
	}
	if err := record.Validate(); err != nil {
		return fmt.Errorf("invalid medication: %w", err)
	}
	if recordID != MedicationRevisionID(record.MedicationID, record.Revision) {
		return errors.New("recordId must be medication_id plus _r<revision>")
	}
	return nil
}

// MedicationRevisionID is the record id of one medication revision.
func MedicationRevisionID(medicationID string, revision int) string {
	return fmt.Sprintf("%s_r%d", medicationID, revision)
}

func validateMedicationEvent(recordID string, payload json.RawMessage) error {
	var record medication.EventRecord
	if err := decodeStrict(payload, &record); err != nil {
		return errors.New("invalid medication event payload")
	}
	if err := record.Validate(); err != nil {
		return fmt.Errorf("invalid medication event: %w", err)
	}
	if record.EventID != recordID {
		return errors.New("event_id must match recordId")
	}
	return nil
}

func validateMedicationCorrection(recordID string, payload json.RawMessage) error {
	var record medication.CorrectionRecord
	if err := decodeStrict(payload, &record); err != nil {
		return errors.New("invalid medication correction payload")
	}
	if err := record.Validate(); err != nil {
		return fmt.Errorf("invalid medication correction: %w", err)
	}
	if record.CorrectionID != recordID {
		return errors.New("correction_id must match recordId")
	}
	return nil
}

func validateContextMarker(recordID string, payload json.RawMessage) error {
	var record markers.Record
	if err := decodeStrict(payload, &record); err != nil {
		return errors.New("invalid context marker payload")
	}
	if err := record.Validate(); err != nil {
		return fmt.Errorf("invalid context marker: %w", err)
	}
	if record.MarkerID != recordID {
		return errors.New("marker_id must match recordId")
	}
	return nil
}

// validateStatus accepts a reported status under its own id. The desktop's
// store validates reports with the same code.
func validateStatus(recordID string, payload json.RawMessage) error {
	var report presence.Report
	if err := decodeStrict(payload, &report); err != nil {
		return errors.New("invalid status payload")
	}
	if err := report.Validate(); err != nil {
		return fmt.Errorf("invalid status: %w", err)
	}
	if report.StatusID != recordID {
		return errors.New("status_id must match recordId")
	}
	return nil
}

// validateSetting accepts one choice the owner made, under its own id. The
// desktop's store validates settings with the same code.
func validateSetting(recordID string, payload json.RawMessage) error {
	var record sharedsetting.Record
	if err := decodeStrict(payload, &record); err != nil {
		return errors.New("invalid setting payload")
	}
	if err := record.Validate(); err != nil {
		return fmt.Errorf("invalid setting: %w", err)
	}
	if record.SettingID != recordID {
		return errors.New("setting_id must match recordId")
	}
	return nil
}

func validateSourceReport(recordID string, payload json.RawMessage) error {
	var report sources.Report
	if err := decodeStrict(payload, &report); err != nil {
		return errors.New("invalid source report payload")
	}
	if err := report.Validate(); err != nil {
		return fmt.Errorf("invalid source report: %w", err)
	}
	if report.ReportID != recordID {
		return errors.New("report_id must match recordId")
	}
	return nil
}

type placementPayload struct {
	PlacementID string    `json:"placement_id"`
	TaskID      string    `json:"task_id"`
	StartAt     time.Time `json:"start_at"`
	EndAt       time.Time `json:"end_at"`
	ZoneID      string    `json:"zone_id"`
	CreatedAt   time.Time `json:"created_at"`
}

// validatePlacement mirrors sync-batch.schema.json#/$defs/placementPayload: an
// accepted time names its task and a real interval of at most a day, in a
// real zone, and its record id is its own id (ADR-0047).
func validatePlacement(recordID string, payload json.RawMessage) error {
	var placement placementPayload
	if err := decodeStrict(payload, &placement); err != nil {
		return errors.New("invalid placement payload")
	}
	if placement.PlacementID != recordID {
		return errors.New("placement_id must match recordId")
	}
	if err := validateIdentifier(placement.TaskID, "task_id"); err != nil {
		return err
	}
	if placement.StartAt.IsZero() || placement.CreatedAt.IsZero() || !placement.EndAt.After(placement.StartAt) ||
		placement.EndAt.Sub(placement.StartAt) > 24*time.Hour {
		return errors.New("placement must be an interval of at most a day")
	}
	if _, err := domain.NewZonedInstant(placement.StartAt, placement.ZoneID); err != nil {
		return errors.New("placement zone_id must be an IANA zone")
	}
	return nil
}

type taskPayload struct {
	TaskID                    string            `json:"task_id"`
	Title                     string            `json:"title"`
	DurationMinutes           int               `json:"duration_minutes"`
	Status                    string            `json:"status"`
	CreatedAt                 time.Time         `json:"created_at"`
	EarliestStartAt           time.Time         `json:"earliest_start_at,omitempty"`
	LatestFinishAt            time.Time         `json:"latest_finish_at,omitempty"`
	PreferredAfterWakeMinutes int               `json:"preferred_after_wake_minutes,omitempty"`
	MinimumConfidence         string            `json:"minimum_confidence,omitempty"`
	OpenHours                 *domain.OpenHours `json:"open_hours,omitempty"`
	Revision                  int               `json:"revision"`
	UpdatedAt                 time.Time         `json:"updated_at"`
}

// validateTask mirrors task-set.schema.json#/$defs/task plus the sync-only
// requirements (revision, updated_at) and the revision-record id convention.
func validateTask(recordID string, payload json.RawMessage) error {
	var task taskPayload
	if err := decodeStrict(payload, &task); err != nil {
		return errors.New("invalid task payload")
	}
	if err := validateIdentifier(task.TaskID, "task_id"); err != nil {
		return err
	}
	if task.Revision < 1 {
		return errors.New("task revision must be at least 1")
	}
	if recordID != fmt.Sprintf("%s_r%d", task.TaskID, task.Revision) {
		return errors.New("recordId must be task_id plus _r<revision>")
	}
	if task.Title == "" || len(task.Title) > 120 {
		return errors.New("task title must be 1-120 characters")
	}
	if task.DurationMinutes < 5 || task.DurationMinutes > 720 {
		return errors.New("task duration_minutes must be between 5 and 720")
	}
	if !oneOf(task.Status, "open", "done") {
		return errors.New("task status must be open or done")
	}
	if task.CreatedAt.IsZero() || task.UpdatedAt.IsZero() {
		return errors.New("task created_at and updated_at are required")
	}
	if task.PreferredAfterWakeMinutes < 0 || task.PreferredAfterWakeMinutes > 1440 {
		return errors.New("task preferred_after_wake_minutes must be between 0 and 1440")
	}
	if task.MinimumConfidence != "" && !oneOf(task.MinimumConfidence, "low", "medium", "high") {
		return errors.New("task minimum_confidence must be low, medium, or high")
	}
	if !task.EarliestStartAt.IsZero() && !task.LatestFinishAt.IsZero() &&
		!task.LatestFinishAt.After(task.EarliestStartAt) {
		return errors.New("task latest_finish_at must be after earliest_start_at")
	}
	if task.OpenHours != nil {
		return task.OpenHours.Validate()
	}
	return nil
}

func compactJSON(data []byte) (json.RawMessage, error) {
	var buf bytes.Buffer
	if err := json.Compact(&buf, data); err != nil {
		return nil, err
	}
	return append(json.RawMessage(nil), buf.Bytes()...), nil
}

type observationPayload struct {
	ObservationID string           `json:"observation_id"`
	Kind          string           `json:"kind"`
	StartAt       time.Time        `json:"start_at"`
	EndAt         time.Time        `json:"end_at"`
	ZoneID        string           `json:"zone_id"`
	Sleep         *sleepPayload    `json:"sleep,omitempty"`
	Activity      *activityPayload `json:"activity,omitempty"`
	Provenance    provenance       `json:"provenance"`
	// SourceOffset is a sleep's own clock (ADR-0073); sleepv1 checks it.
	SourceOffset json.RawMessage `json:"source_offset,omitempty"`
}

type sleepPayload struct {
	Classification string `json:"classification"`
}

type activityPayload struct {
	Level string `json:"level"`
}

type provenance struct {
	AcquisitionMethod string    `json:"acquisition_method"`
	EvidenceStatus    string    `json:"evidence_status"`
	RecordedAt        time.Time `json:"recorded_at"`
	SourceRecordID    string    `json:"source_record_id,omitempty"`
}

func validateObservation(recordID string, payload json.RawMessage) error {
	var obs observationPayload
	if err := decodeStrict(payload, &obs); err != nil {
		return errors.New("invalid observation payload")
	}
	if obs.ObservationID != recordID {
		return errors.New("recordId must match observation_id")
	}
	if err := validateIdentifier(obs.ObservationID, "observation_id"); err != nil {
		return err
	}
	if obs.Kind == sleepv1.KindEpisode {
		observation, err := sleepv1.DecodeObservation(payload)
		if err != nil {
			return err
		}
		if observation.ObservationID != recordID {
			return errors.New("recordId must match observation_id")
		}
		return nil
	}
	if obs.StartAt.IsZero() || obs.EndAt.IsZero() {
		return errors.New("observation start_at and end_at are required")
	}
	start, err := domain.NewZonedInstant(obs.StartAt, obs.ZoneID)
	if err != nil {
		return fmt.Errorf("observation start_at: %w", err)
	}
	end, err := domain.NewZonedInstant(obs.EndAt, obs.ZoneID)
	if err != nil {
		return fmt.Errorf("observation end_at: %w", err)
	}
	if err := (domain.TimeRange{Start: start, End: end}).Validate(); err != nil {
		return fmt.Errorf("observation interval: %w", err)
	}
	switch obs.Kind {
	case "activity_interval":
		if obs.Activity == nil || obs.Sleep != nil || obs.SourceOffset != nil {
			return errors.New("activity_interval requires activity and forbids sleep")
		}
		if !oneOf(obs.Activity.Level, "idle", "active", "unknown") {
			return errors.New("invalid activity level")
		}
	default:
		return errors.New("invalid observation kind")
	}
	if !oneOf(obs.Provenance.AcquisitionMethod, "manual", "health_connect", "os_activity", "file_import", "synthetic") {
		return errors.New("invalid acquisition method")
	}
	if !oneOf(obs.Provenance.EvidenceStatus, "directly_observed", "user_reported", "inferred") {
		return errors.New("invalid evidence status")
	}
	if obs.Provenance.RecordedAt.IsZero() {
		return errors.New("provenance recorded_at is required")
	}
	if len(obs.Provenance.SourceRecordID) > 128 {
		return errors.New("source_record_id is too long")
	}
	return nil
}

func validateCorrection(recordID string, payload json.RawMessage) error {
	correction, err := sleepv1.DecodeCorrection(payload)
	if err != nil {
		return err
	}
	if correction.CorrectionID != recordID {
		return errors.New("recordId must match correction_id")
	}
	return nil
}

func decodeStrict(data []byte, target any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("multiple JSON values are not allowed")
	}
	return nil
}

func validateIdentifier(value, field string) error {
	if !identifierPattern.MatchString(value) {
		return fmt.Errorf("%s is invalid", field)
	}
	return nil
}

func oneOf(value string, allowed ...string) bool {
	for _, item := range allowed {
		if value == item {
			return true
		}
	}
	return false
}
