package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"non24.app/core/domain"
	medicationcore "non24.app/core/medication"
	storage "non24.app/core/storage/sqlite"
)

const medicationInteractionDisclaimer = "ZeitBoard records what you enter. It does not check medication interactions; ask a pharmacist or clinician."

type MedicationInput struct {
	Label         string `json:"label"`
	Form          string `json:"form"`
	StrengthLabel string `json:"strengthLabel"`
	StartedLocal  string `json:"startedLocal"`
	StartedZoneID string `json:"startedZoneId"`
}

type MedicationUpdateInput struct {
	MedicationID  string `json:"medicationId"`
	Revision      int    `json:"revision"`
	Label         string `json:"label"`
	Form          string `json:"form"`
	StrengthLabel string `json:"strengthLabel"`
	Active        bool   `json:"active"`
	StartedLocal  string `json:"startedLocal"`
	StartedZoneID string `json:"startedZoneId"`
}

type MedicationScheduleInput struct {
	MedicationID    string   `json:"medicationId"`
	Revision        int      `json:"revision"`
	Kind            string   `json:"kind"`
	ZoneID          string   `json:"zoneId"`
	CivilTimes      []string `json:"civilTimes"`
	DaysOn          int      `json:"daysOn"`
	DaysOff         int      `json:"daysOff"`
	CycleStartedOn  string   `json:"cycleStartedOn"`
	ReminderEnabled bool     `json:"reminderEnabled"`
	ClinicianRule   string   `json:"clinicianRule"`
}

type MedicationEventInput struct {
	MedicationID string `json:"medicationId"`
	DoseLocal    string `json:"doseLocal"`
	ZoneID       string `json:"zoneId"`
	Status       string `json:"status"`
	Scheduled    bool   `json:"scheduled"`
	Note         string `json:"note"`
}

type MedicationEventCorrectionInput struct {
	EventID   string `json:"eventId"`
	DoseLocal string `json:"doseLocal"`
	ZoneID    string `json:"zoneId"`
	Status    string `json:"status"`
	Scheduled bool   `json:"scheduled"`
	Note      string `json:"note"`
	Excluded  bool   `json:"excluded"`
}

type MedicationDeleteInput struct {
	MedicationID string `json:"medicationId"`
	Confirmation string `json:"confirmation"`
}

type MedicationEventDeleteInput struct {
	EventID      string `json:"eventId"`
	Confirmation string `json:"confirmation"`
}

type MedicationDTO struct {
	MedicationID             string                 `json:"medicationId"`
	Label                    string                 `json:"label"`
	Form                     string                 `json:"form,omitempty"`
	StrengthLabel            string                 `json:"strengthLabel,omitempty"`
	DetailLabel              string                 `json:"detailLabel"`
	ClinicianRule            string                 `json:"clinicianRule,omitempty"`
	ClinicianRuleAttribution string                 `json:"clinicianRuleAttribution,omitempty"`
	Active                   bool                   `json:"active"`
	Revision                 int                    `json:"revision"`
	ScheduleKind             string                 `json:"scheduleKind"`
	Schedule                 *MedicationScheduleDTO `json:"schedule,omitempty"`
	CreatedLabel             string                 `json:"createdLabel"`
	EventCount               int                    `json:"eventCount"`
	StartedAt                string                 `json:"startedAt,omitempty"`
	StartedLocal             string                 `json:"startedLocal,omitempty"`
	StartedZoneID            string                 `json:"startedZoneId,omitempty"`
	StartedLabel             string                 `json:"startedLabel,omitempty"`
	// LastDose is the newest dose recorded for it, for "Last taken today at
	// 8:02 AM". The whole history is read a page at a time.
	LastDose *MedicationLogDTO `json:"lastDose,omitempty"`
}

type MedicationScheduleDTO struct {
	Kind            string                        `json:"kind"`
	ZoneID          string                        `json:"zoneId,omitempty"`
	CivilTimes      []string                      `json:"civilTimes"`
	DaysOn          int                           `json:"daysOn,omitempty"`
	DaysOff         int                           `json:"daysOff,omitempty"`
	CycleStartedOn  string                        `json:"cycleStartedOn,omitempty"`
	ReminderEnabled bool                          `json:"reminderEnabled"`
	Summary         string                        `json:"summary"`
	Forecast        MedicationScheduleForecastDTO `json:"forecast"`
}

type MedicationScheduleForecastDTO struct {
	Status              string                            `json:"status"`
	Message             string                            `json:"message"`
	CoveredCount        int                               `json:"coveredCount"`
	CollisionCount      int                               `json:"collisionCount"`
	OutsideHorizonCount int                               `json:"outsideHorizonCount"`
	CoverageEndsAt      string                            `json:"coverageEndsAt,omitempty"`
	CoverageLabel       string                            `json:"coverageLabel,omitempty"`
	Occurrences         []MedicationScheduleOccurrenceDTO `json:"occurrences"`
	Gaps                []MedicationScheduleGapDTO        `json:"gaps"`
}

type MedicationScheduleOccurrenceDTO struct {
	At         string `json:"at"`
	CivilDate  string `json:"civilDate"`
	CivilTime  string `json:"civilTime"`
	CivilLabel string `json:"civilLabel"`
	Status     string `json:"status"`
	Context    string `json:"context"`
	Confidence string `json:"confidence"`
	Ambiguous  bool   `json:"ambiguous"`
	DSTNote    string `json:"dstNote,omitempty"`
}

type MedicationScheduleGapDTO struct {
	CivilDate  string `json:"civilDate"`
	CivilTime  string `json:"civilTime"`
	CivilLabel string `json:"civilLabel"`
	Message    string `json:"message"`
}

type MedicationLogDTO struct {
	EventID         string `json:"eventId"`
	MedicationID    string `json:"medicationId"`
	MedicationLabel string `json:"medicationLabel"`
	// DoseAt is the instant; DoseLocal and CivilTime are the civil time in the
	// dose's own zone, which may not be this computer's.
	DoseAt            string `json:"doseAt"`
	DoseLocal         string `json:"doseLocal"`
	CivilTime         string `json:"civilTime"`
	ZoneID            string `json:"zoneId"`
	Status            string `json:"status"`
	Scheduled         bool   `json:"scheduled"`
	Note              string `json:"note,omitempty"`
	RecordedLabel     string `json:"recordedLabel"`
	WakeRelation      string `json:"wakeRelation"`
	SleepRelation     string `json:"sleepRelation"`
	SleepRelationKind string `json:"sleepRelationKind"`
	Confidence        string `json:"confidence"`
	Excluded          bool   `json:"excluded"`
	CorrectionCount   int    `json:"correctionCount"`
}

type MedicationsDTO struct {
	Status                string          `json:"status"`
	Empty                 bool            `json:"empty"`
	Message               string          `json:"message"`
	EstimateStatus        string          `json:"estimateStatus"`
	EstimateMessage       string          `json:"estimateMessage"`
	Medications           []MedicationDTO `json:"medications"`
	FixtureMode           bool            `json:"fixtureMode"`
	Disclaimer            string          `json:"disclaimer"`
	InteractionDisclaimer string          `json:"interactionDisclaimer"`
	ReminderStatus        string          `json:"reminderStatus"`
	ReminderMessage       string          `json:"reminderMessage"`
	UpdatedLabel          string          `json:"updatedLabel"`
}

type MedicationExportDTO struct {
	FileName        string `json:"fileName"`
	JSON            string `json:"json"`
	GeneratedAt     string `json:"generatedAt"`
	GeneratedLabel  string `json:"generatedLabel"`
	MedicationCount int    `json:"medicationCount"`
	EventCount      int    `json:"eventCount"`
}

func (a *App) GetMedications() (MedicationsDTO, error) {
	return a.medicationsAt(a.currentTime().UTC().Truncate(time.Second))
}

func (a *App) AddMedication(input MedicationInput) (MedicationsDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return MedicationsDTO{}, err
	}
	now := a.currentTime().UTC().Truncate(time.Second)
	startedAt, startedZoneID, err := medicationStartedValues(input.StartedLocal, input.StartedZoneID, now)
	if err != nil {
		return MedicationsDTO{}, err
	}
	record := storage.MedicationRecord{
		MedicationID:  newLocalID("med"),
		Label:         strings.TrimSpace(input.Label),
		Form:          strings.TrimSpace(input.Form),
		StrengthLabel: strings.TrimSpace(input.StrengthLabel),
		StartedAt:     startedAt,
		StartedZoneID: startedZoneID,
		Active:        true,
		CreatedAt:     now,
		Revision:      1,
		UpdatedAt:     now,
	}
	if err := store.CreateMedication(a.applicationContext(), record); err != nil {
		return MedicationsDTO{}, err
	}
	return a.medicationsAt(now)
}

func (a *App) UpdateMedication(input MedicationUpdateInput) (MedicationsDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return MedicationsDTO{}, err
	}
	ctx := a.applicationContext()
	current, err := store.MedicationByID(ctx, strings.TrimSpace(input.MedicationID))
	if err != nil {
		return MedicationsDTO{}, err
	}
	if current.Revision != input.Revision {
		return MedicationsDTO{}, storage.ErrMedicationRevisionConflict
	}
	now := a.currentTime().UTC().Truncate(time.Second)
	startedAt, startedZoneID, err := medicationStartedValues(input.StartedLocal, input.StartedZoneID, now)
	if err != nil {
		return MedicationsDTO{}, err
	}
	if now.Before(current.UpdatedAt) {
		now = current.UpdatedAt
	}
	current.Label = strings.TrimSpace(input.Label)
	current.Form = strings.TrimSpace(input.Form)
	current.StrengthLabel = strings.TrimSpace(input.StrengthLabel)
	current.StartedAt = startedAt
	current.StartedZoneID = startedZoneID
	current.Active = input.Active
	current.Revision++
	current.UpdatedAt = now
	if err := store.UpdateMedication(ctx, current, input.Revision); err != nil {
		return MedicationsDTO{}, err
	}
	return a.medicationsAt(now)
}

func (a *App) UpdateMedicationSchedule(input MedicationScheduleInput) (MedicationsDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return MedicationsDTO{}, err
	}
	ctx := a.applicationContext()
	current, err := store.MedicationByID(ctx, strings.TrimSpace(input.MedicationID))
	if err != nil {
		return MedicationsDTO{}, err
	}
	if current.Revision != input.Revision {
		return MedicationsDTO{}, storage.ErrMedicationRevisionConflict
	}
	schedule, clinicianRule, err := medicationScheduleValues(input)
	if err != nil {
		return MedicationsDTO{}, err
	}
	now := a.currentTime().UTC().Truncate(time.Second)
	if now.Before(current.UpdatedAt) {
		now = current.UpdatedAt
	}
	current.Schedule = schedule
	current.ClinicianRule = clinicianRule
	current.Revision++
	current.UpdatedAt = now
	if err := store.UpdateMedication(ctx, current, input.Revision); err != nil {
		return MedicationsDTO{}, err
	}
	return a.medicationsAt(now)
}

func medicationScheduleValues(input MedicationScheduleInput) (*storage.MedicationSchedule, string, error) {
	kind := strings.TrimSpace(input.Kind)
	clinicianRule := strings.TrimSpace(input.ClinicianRule)
	civilTimes := make([]string, len(input.CivilTimes))
	for index, civilTime := range input.CivilTimes {
		civilTimes[index] = strings.TrimSpace(civilTime)
	}
	if kind == "none" {
		if strings.TrimSpace(input.ZoneID) != "" || len(civilTimes) != 0 || input.DaysOn != 0 || input.DaysOff != 0 || strings.TrimSpace(input.CycleStartedOn) != "" || input.ReminderEnabled {
			return nil, "", errors.New("remove the times, cycle and reminder with the schedule")
		}
		if len(clinicianRule) > 500 {
			return nil, "", errors.New("Keep the clinician's instructions to 500 characters.")
		}
		return nil, clinicianRule, nil
	}
	schedule := &storage.MedicationSchedule{
		Kind:            kind,
		ZoneID:          strings.TrimSpace(input.ZoneID),
		CivilTimes:      civilTimes,
		DaysOn:          input.DaysOn,
		DaysOff:         input.DaysOff,
		CycleStartedOn:  strings.TrimSpace(input.CycleStartedOn),
		ReminderEnabled: input.ReminderEnabled,
	}
	if err := schedule.Validate(); err != nil {
		return nil, "", err
	}
	if len(clinicianRule) > 500 {
		return nil, "", errors.New("Keep the clinician's instructions to 500 characters.")
	}
	return schedule, clinicianRule, nil
}

func (a *App) LogMedicationEvent(input MedicationEventInput) (MedicationsDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return MedicationsDTO{}, err
	}
	now := a.currentTime().UTC().Truncate(time.Second)
	doseAt, zoneID, status, note, err := medicationEventValues(input.DoseLocal, input.ZoneID, input.Status, input.Note, now)
	if err != nil {
		return MedicationsDTO{}, err
	}
	record := storage.MedicationEventRecord{
		EventID:      newLocalID("dose"),
		MedicationID: strings.TrimSpace(input.MedicationID),
		DoseAt:       doseAt,
		ZoneID:       zoneID,
		Status:       status,
		Scheduled:    input.Scheduled,
		Note:         note,
		Provenance: storage.SleepObservationProvenance{
			AcquisitionMethod: storage.ProvenanceAcquisitionManual,
			EvidenceStatus:    storage.ProvenanceEvidenceUserReported,
			RecordedAt:        now,
		},
	}
	if err := store.AppendMedicationEvent(a.applicationContext(), record); err != nil {
		return MedicationsDTO{}, err
	}
	return a.medicationsAt(now)
}

func (a *App) CorrectMedicationEvent(input MedicationEventCorrectionInput) (MedicationsDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return MedicationsDTO{}, err
	}
	ctx := a.applicationContext()
	now := a.currentTime().UTC().Truncate(time.Second)
	doseAt, zoneID, status, note, err := medicationEventValues(input.DoseLocal, input.ZoneID, input.Status, input.Note, now)
	if err != nil {
		return MedicationsDTO{}, err
	}
	effective, err := store.EffectiveMedicationEvents(ctx)
	if err != nil {
		return MedicationsDTO{}, err
	}
	var target *storage.EffectiveMedicationEvent
	for index := range effective {
		if effective[index].Event.EventID == strings.TrimSpace(input.EventID) {
			target = &effective[index]
			break
		}
	}
	if target == nil {
		return MedicationsDTO{}, storage.ErrMedicationEventNotFound
	}
	changes := storage.MedicationEventCorrectionChanges{}
	if !target.Event.DoseAt.Equal(doseAt) {
		changes.DoseAt = &doseAt
	}
	if target.Event.ZoneID != zoneID {
		changes.ZoneID = &zoneID
	}
	if target.Event.Status != status {
		changes.Status = &status
	}
	if target.Event.Scheduled != input.Scheduled {
		changes.Scheduled = &input.Scheduled
	}
	if target.Event.Note != note {
		changes.Note = &note
	}
	if target.Excluded != input.Excluded {
		changes.Excluded = &input.Excluded
	}
	if changes == (storage.MedicationEventCorrectionChanges{}) {
		return MedicationsDTO{}, errors.New("Nothing was changed.")
	}
	if !now.After(target.Event.Provenance.RecordedAt) {
		now = target.Event.Provenance.RecordedAt.Add(time.Nanosecond)
	}
	latest, err := store.LatestMedicationEventCorrectionID(ctx, target.Event.EventID)
	if err != nil {
		return MedicationsDTO{}, err
	}
	if len(target.Corrections) > 0 && !now.After(target.Corrections[len(target.Corrections)-1].CreatedAt) {
		now = target.Corrections[len(target.Corrections)-1].CreatedAt.Add(time.Nanosecond)
	}
	record := storage.MedicationEventCorrectionRecord{
		CorrectionID:           newLocalID("medcorr"),
		TargetEventID:          target.Event.EventID,
		SupersedesCorrectionID: latest,
		CreatedAt:              now,
		Reason:                 storage.MedicationCorrectionUserEdit,
		Changes:                changes,
	}
	if err := store.AppendMedicationEventCorrection(ctx, record); err != nil {
		return MedicationsDTO{}, err
	}
	return a.medicationsAt(now)
}

func (a *App) DeleteMedication(input MedicationDeleteInput) (MedicationsDTO, error) {
	defer a.wakeDesktopBackground() // gone from the server and other devices too, at once
	if err := requireDeleteConfirmation(input.Confirmation); err != nil {
		return MedicationsDTO{}, err
	}
	store, err := a.requireStore()
	if err != nil {
		return MedicationsDTO{}, err
	}
	if err := store.DeleteMedication(a.applicationContext(), strings.TrimSpace(input.MedicationID)); err != nil {
		return MedicationsDTO{}, err
	}
	return a.GetMedications()
}

func (a *App) DeleteMedicationEvent(input MedicationEventDeleteInput) (MedicationsDTO, error) {
	defer a.wakeDesktopBackground() // gone from the server and other devices too, at once
	if err := requireDeleteConfirmation(input.Confirmation); err != nil {
		return MedicationsDTO{}, err
	}
	store, err := a.requireStore()
	if err != nil {
		return MedicationsDTO{}, err
	}
	if err := store.DeleteMedicationEvent(a.applicationContext(), strings.TrimSpace(input.EventID)); err != nil {
		return MedicationsDTO{}, err
	}
	return a.GetMedications()
}

func (a *App) ExportMedicationData() (MedicationExportDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return MedicationExportDTO{}, err
	}
	now := a.currentTime().UTC().Truncate(time.Second)
	exported, err := store.ExportMedicationData(a.applicationContext(), now)
	if err != nil {
		return MedicationExportDTO{}, err
	}
	encoded, err := json.MarshalIndent(exported, "", "  ")
	if err != nil {
		return MedicationExportDTO{}, err
	}
	encoded = append(encoded, '\n')
	return MedicationExportDTO{
		FileName:        "zeitboard-medication-data-v2-" + now.Format("20060102") + ".json",
		JSON:            string(encoded),
		GeneratedAt:     now.Format(time.RFC3339),
		GeneratedLabel:  displayClock().Format(now.Local(), "Jan 2, 2006, 3:04 PM"),
		MedicationCount: len(exported.MedicationSet.Medications),
		EventCount:      len(exported.EventSet.Events),
	}, nil
}

func (a *App) medicationsAt(now time.Time) (MedicationsDTO, error) {
	return a.medicationsAtContext(a.applicationContext(), now)
}

func (a *App) medicationsAtContext(ctx context.Context, now time.Time) (MedicationsDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return MedicationsDTO{}, err
	}
	if ctx == nil {
		ctx = a.applicationContext()
	}
	medications, err := store.ListMedications(ctx)
	if err != nil {
		return MedicationsDTO{}, err
	}
	effective, err := store.EffectiveMedicationEvents(ctx)
	if err != nil {
		return MedicationsDTO{}, err
	}
	state, err := a.localEstimate(ctx, now)
	if err != nil {
		return MedicationsDTO{}, err
	}
	eventCounts := make(map[string]int, len(medications))
	lastDoses := make(map[string]storage.EffectiveMedicationEvent, len(medications))
	for _, item := range effective {
		// Oldest first, so the last seen is the newest.
		eventCounts[item.Event.MedicationID]++
		lastDoses[item.Event.MedicationID] = item
	}
	projection := newMedicationProjection(medications, state)
	medicationDTOs := make([]MedicationDTO, 0, len(medications))
	for _, record := range medications {
		item, err := medicationDTO(record, eventCounts[record.MedicationID], state, now)
		if err != nil {
			return MedicationsDTO{}, fmt.Errorf("project medication %s: %w", record.MedicationID, err)
		}
		if last, found := lastDoses[record.MedicationID]; found {
			dose, err := projection.dose(last)
			if err != nil {
				return MedicationsDTO{}, err
			}
			item.LastDose = &dose
		}
		medicationDTOs = append(medicationDTOs, item)
	}
	sort.SliceStable(medicationDTOs, func(i, j int) bool {
		if medicationDTOs[i].Active != medicationDTOs[j].Active {
			return medicationDTOs[i].Active
		}
		return strings.ToLower(medicationDTOs[i].Label) < strings.ToLower(medicationDTOs[j].Label)
	})
	estimateMessage := state.Message
	if state.Status == "estimated" {
		estimateMessage = "Doses are shown beside your sleep and the forecast."
	} else if estimateMessage == "" {
		estimateMessage = "There is no forecast just now. Your doses are all here."
	}
	status := "ready"
	message := fmt.Sprintf("%d %s and %d recorded %s.",
		len(medications), plural(len(medications), "medication", "medications"),
		len(effective), plural(len(effective), "dose", "doses"),
	)
	if len(medications) == 0 {
		status = "empty"
		message = "No medications yet. Add one to record doses of it."
	}
	reminderStatus, reminderMessage := a.medicationReminderStatus(medications)
	return MedicationsDTO{
		Status:                status,
		Empty:                 len(medications) == 0,
		Message:               message,
		EstimateStatus:        state.Status,
		EstimateMessage:       estimateMessage,
		Medications:           medicationDTOs,
		FixtureMode:           false,
		Disclaimer:            "These are the times you entered and recorded. They are not medical advice.",
		InteractionDisclaimer: medicationInteractionDisclaimer,
		ReminderStatus:        reminderStatus,
		ReminderMessage:       reminderMessage,
		UpdatedLabel:          displayClock().Format(now.Local(), "Updated Jan 2, 3:04 PM"),
	}, nil
}

func medicationDTO(record storage.MedicationRecord, eventCount int, state localEstimateState, now time.Time) (MedicationDTO, error) {
	detailParts := make([]string, 0, 2)
	if record.Form != "" {
		detailParts = append(detailParts, record.Form)
	}
	if record.StrengthLabel != "" {
		detailParts = append(detailParts, record.StrengthLabel)
	}
	detail := strings.Join(detailParts, " · ")
	if detail == "" {
		detail = "No form or strength noted"
	}
	scheduleKind := "none"
	var scheduleDTO *MedicationScheduleDTO
	if record.Schedule != nil {
		scheduleKind = record.Schedule.Kind
		projected, err := medicationScheduleDTO(*record.Schedule, state, now)
		if err != nil {
			return MedicationDTO{}, err
		}
		scheduleDTO = &projected
	}
	attribution := ""
	if record.ClinicianRule != "" {
		attribution = "Your clinician's instructions, as you entered them"
	}
	startedAt := ""
	startedLocal := ""
	startedLabel := ""
	if record.StartedAt != nil {
		location, err := time.LoadLocation(record.StartedZoneID)
		if err != nil {
			return MedicationDTO{}, fmt.Errorf("load medication start time zone %q: %w", record.StartedZoneID, err)
		}
		local := record.StartedAt.In(location)
		startedAt = record.StartedAt.UTC().Format(time.RFC3339)
		startedLocal = local.Format("2006-01-02T15:04")
		startedLabel = displayClock().Format(local, "Jan 2, 2006, 3:04 PM MST")
	}
	return MedicationDTO{
		MedicationID:             record.MedicationID,
		Label:                    record.Label,
		Form:                     record.Form,
		StrengthLabel:            record.StrengthLabel,
		DetailLabel:              detail,
		ClinicianRule:            record.ClinicianRule,
		ClinicianRuleAttribution: attribution,
		Active:                   record.Active,
		Revision:                 record.Revision,
		ScheduleKind:             scheduleKind,
		Schedule:                 scheduleDTO,
		CreatedLabel:             "Added " + record.CreatedAt.Local().Format("Jan 2, 2006"),
		EventCount:               eventCount,
		StartedAt:                startedAt,
		StartedLocal:             startedLocal,
		StartedZoneID:            record.StartedZoneID,
		StartedLabel:             startedLabel,
	}, nil
}

func medicationStartedValues(rawLocal, rawZoneID string, now time.Time) (*time.Time, string, error) {
	startedLocal := strings.TrimSpace(rawLocal)
	zoneID := strings.TrimSpace(rawZoneID)
	if startedLocal == "" && zoneID == "" {
		return nil, "", nil
	}
	if startedLocal == "" || zoneID == "" {
		return nil, "", errors.New("Choose a date, a time and a time zone for the start.")
	}
	location, err := time.LoadLocation(zoneID)
	if err != nil {
		return nil, "", fmt.Errorf("load medication start time zone %q: %w", zoneID, err)
	}
	startedAt, err := resolveRhythmMarkerCivil(startedLocal, location)
	if err != nil {
		return nil, "", fmt.Errorf("medication start: %w", err)
	}
	if startedAt.UTC().After(now.UTC().Add(5 * time.Minute)) {
		return nil, "", errors.New("The start cannot be in the future.")
	}
	startedUTC := startedAt.UTC()
	return &startedUTC, zoneID, nil
}

func medicationScheduleDTO(schedule storage.MedicationSchedule, state localEstimateState, now time.Time) (MedicationScheduleDTO, error) {
	location, err := time.LoadLocation(schedule.ZoneID)
	if schedule.Kind == storage.MedicationScheduleAsNeeded {
		location = time.UTC
		err = nil
	}
	if err != nil {
		return MedicationScheduleDTO{}, err
	}
	through := now.In(location).AddDate(0, 0, 14)
	expansion, err := medicationcore.ExpandSchedule(schedule, now, through)
	if err != nil {
		return MedicationScheduleDTO{}, err
	}
	var estimate *domain.PhaseEstimate
	if state.Status == "estimated" {
		estimate = &state.Estimate
	}
	forecast, err := medicationcore.AnalyzeCollisions(expansion, estimate, now)
	if err != nil {
		return MedicationScheduleDTO{}, err
	}
	occurrences := make([]MedicationScheduleOccurrenceDTO, 0, len(forecast.Assessments))
	for _, assessment := range forecast.Assessments {
		contextLabel := "After the forecast ends"
		switch assessment.Status {
		case medicationcore.OccurrenceInsidePredictedSleep:
			contextLabel = "You are likely to be asleep"
		case medicationcore.OccurrenceOutsidePredictedSleep:
			contextLabel = "Outside your likely sleep"
		}
		dstNote := ""
		if assessment.Occurrence.Ambiguous {
			dstNote = "The clocks go back and this time comes twice. The first one is used."
		}
		occurrences = append(occurrences, MedicationScheduleOccurrenceDTO{
			At:         assessment.Occurrence.At.UTC.Format(time.RFC3339),
			CivilDate:  assessment.Occurrence.CivilDate,
			CivilTime:  assessment.Occurrence.CivilTime,
			CivilLabel: displayClock().Format(assessment.Occurrence.At.UTC.In(location), "Mon Jan 2, 3:04 PM MST"),
			Status:     assessment.Status,
			Context:    contextLabel,
			Confidence: medicationForecastConfidence(assessment.Confidence),
			Ambiguous:  assessment.Occurrence.Ambiguous,
			DSTNote:    dstNote,
		})
	}
	gaps := make([]MedicationScheduleGapDTO, 0, len(forecast.Gaps))
	for _, gap := range forecast.Gaps {
		gaps = append(gaps, MedicationScheduleGapDTO{
			CivilDate:  gap.CivilDate,
			CivilTime:  gap.CivilTime,
			CivilLabel: medicationGapCivilLabel(gap, schedule.ZoneID),
			Message:    "The clocks go forward and skip this time, so there is no dose at it that day.",
		})
	}
	projectedForecast := MedicationScheduleForecastDTO{
		Status:              forecast.Status,
		Message:             medicationForecastMessage(forecast, len(occurrences), len(gaps)),
		CoveredCount:        forecast.CoveredCount,
		CollisionCount:      forecast.CollisionCount,
		OutsideHorizonCount: forecast.OutsideHorizonCount,
		Occurrences:         occurrences,
		Gaps:                gaps,
	}
	if forecast.CoverageEndsAt != nil {
		projectedForecast.CoverageEndsAt = forecast.CoverageEndsAt.UTC().Format(time.RFC3339)
		projectedForecast.CoverageLabel = displayClock().Format(forecast.CoverageEndsAt.In(location), "Jan 2, 3:04 PM MST")
	}
	return MedicationScheduleDTO{
		Kind:            schedule.Kind,
		ZoneID:          schedule.ZoneID,
		CivilTimes:      append([]string{}, schedule.CivilTimes...),
		DaysOn:          schedule.DaysOn,
		DaysOff:         schedule.DaysOff,
		CycleStartedOn:  schedule.CycleStartedOn,
		ReminderEnabled: schedule.ReminderEnabled,
		Summary:         medicationScheduleSummary(schedule),
		Forecast:        projectedForecast,
	}, nil
}

func medicationScheduleSummary(schedule storage.MedicationSchedule) string {
	switch schedule.Kind {
	case storage.MedicationScheduleAsNeeded:
		return "As needed"
	case storage.MedicationScheduleFixedClock:
		return setTimes(schedule.CivilTimes) + ", " + zoneWords(schedule.ZoneID)
	case storage.MedicationScheduleCycling:
		return fmt.Sprintf("%d days on, %d days off, at %s, %s", schedule.DaysOn, schedule.DaysOff, setTimes(schedule.CivilTimes), zoneWords(schedule.ZoneID))
	default:
		return "No times set"
	}
}

// setTimes writes the times of a schedule on the clock the owner chose.
func setTimes(civilTimes []string) string {
	written := make([]string, 0, len(civilTimes))
	for _, civil := range civilTimes {
		written = append(written, displayClock().Civil(civil))
	}
	return strings.Join(written, ", ")
}

func medicationForecastMessage(forecast medicationcore.CollisionForecast, occurrenceCount, gapCount int) string {
	var message string
	switch forecast.Status {
	case medicationcore.ForecastNotApplicable:
		message = "Taken as needed, so there are no set times to compare."
	case medicationcore.ForecastCollision:
		message = fmt.Sprintf("%d of the next %d doses %s when you are likely to be asleep.", forecast.CollisionCount, forecast.CoveredCount, plural(forecast.CollisionCount, "falls", "fall"))
	case medicationcore.ForecastNoOverlap:
		message = fmt.Sprintf("None of the next %d %s when you are likely to be asleep.", forecast.CoveredCount, plural(forecast.CoveredCount, "dose falls", "doses falls"))
	default:
		if occurrenceCount == 0 && gapCount == 0 {
			message = "No doses are set for the next 14 days."
		} else if occurrenceCount == 0 {
			message = "The clocks go forward and skip the only time set. Your set times are unchanged."
		} else if forecast.OutsideHorizonCount > 0 {
			message = "The forecast does not reach these doses yet."
		} else {
			message = "There is no forecast to compare these times with just now."
		}
	}
	if forecast.OutsideHorizonCount > 0 && forecast.CoveredCount > 0 {
		message += fmt.Sprintf(" %d later %s after the forecast ends.", forecast.OutsideHorizonCount, plural(forecast.OutsideHorizonCount, "dose comes", "doses come"))
	}
	return message
}

func medicationForecastConfidence(confidence domain.InferenceConfidence) string {
	if confidence.Level == domain.ConfidenceUnknown {
		return "Unknown"
	}
	return confidenceTitle(confidence.Level)
}

func medicationGapCivilLabel(gap medicationcore.ScheduleGap, zoneID string) string {
	date, err := time.Parse(time.DateOnly, gap.CivilDate)
	if err != nil {
		return gap.CivilDate + " " + gap.CivilTime + " " + zoneID
	}
	return date.Format("Mon Jan 2") + ", " + gap.CivilTime + " " + zoneID
}

func medicationEventDTO(
	item storage.EffectiveMedicationEvent,
	label string,
	state localEstimateState,
	sleepIndex medicationSleepIndex,
	anchors []domain.WakeAnchor,
	latestWake *domain.WakeAnchor,
) MedicationLogDTO {
	event := item.Event
	instant := domain.MustZonedInstant(event.DoseAt, event.ZoneID)
	var estimate *domain.PhaseEstimate
	if state.Status == "estimated" && latestWake != nil && !event.DoseAt.Before(latestWake.At.UTC) {
		estimate = &state.Estimate
	}
	relative := medicationcore.ResolveRelativeTiming(instant, anchors, estimate)
	wakeRelation := medicationcore.NoWakingBefore
	sleepRelation := medicationcore.NoSleepToCompare
	sleepRelationKind := "unavailable"
	confidence := confidenceTitle(relative.Confidence.Level)
	if confidence == "Low" && relative.Confidence.Level == domain.ConfidenceUnknown {
		confidence = "Unknown"
	}
	if interval, found := sleepIndex.containing(event.DoseAt); found {
		wakeRelation = medicationcore.DuringRecordedSleep
		sleepRelation = medicationcore.DuringRecordedSleep
		sleepRelationKind = "observed"
		confidence = confidenceTitle(medicationEvidenceConfidence(interval.StartEvidence).Level)
	} else {
		if relative.TimeSinceWake != nil {
			wakeRelation = medicationcore.AfterWaking(*relative.TimeSinceWake, compactMedicationDuration)
		}
		if nextSleep, found := sleepIndex.next(event.DoseAt); found {
			sleepRelation = medicationcore.BeforeNextSleep(nextSleep.Interval.Start.UTC.Sub(event.DoseAt), compactMedicationDuration)
			sleepRelationKind = "observed"
			confidence = confidenceTitle(medicationEvidenceConfidence(nextSleep.StartEvidence).Level)
		} else if estimate != nil {
			if predictedSleepContains(*estimate, event.DoseAt) {
				sleepRelation = medicationcore.DuringLikelySleep
				sleepRelationKind = "predicted"
				confidence = confidenceTitle(estimate.Confidence.Level)
			} else if relative.TimeBeforePredictedSleep != nil {
				sleepRelation = medicationcore.BeforeLikelySleep(*relative.TimeBeforePredictedSleep, compactMedicationDuration)
				sleepRelationKind = "predicted"
				confidence = confidenceTitle(estimate.Confidence.Level)
			}
		}
	}
	local, err := instant.InLocation()
	if err != nil {
		local = event.DoseAt.UTC()
	}
	return MedicationLogDTO{
		EventID:           event.EventID,
		MedicationID:      event.MedicationID,
		MedicationLabel:   label,
		DoseAt:            event.DoseAt.UTC().Format(time.RFC3339),
		DoseLocal:         local.Format("2006-01-02T15:04"),
		CivilTime:         displayClock().Format(local, "Mon Jan 2, 3:04 PM MST"),
		ZoneID:            event.ZoneID,
		Status:            event.Status,
		Scheduled:         event.Scheduled,
		Note:              event.Note,
		RecordedLabel:     "Recorded " + displayClock().Format(event.Provenance.RecordedAt.Local(), "Jan 2, 3:04 PM"),
		WakeRelation:      wakeRelation,
		SleepRelation:     sleepRelation,
		SleepRelationKind: sleepRelationKind,
		Confidence:        confidence,
		Excluded:          item.Excluded,
		CorrectionCount:   len(item.Corrections),
	}
}

func medicationEventValues(doseLocal, rawZoneID, rawStatus, rawNote string, now time.Time) (time.Time, string, string, string, error) {
	zoneID := strings.TrimSpace(rawZoneID)
	if zoneID == "" {
		zoneID = localZoneID()
	}
	location, err := time.LoadLocation(zoneID)
	if err != nil {
		return time.Time{}, "", "", "", fmt.Errorf("load time zone %q: %w", zoneID, err)
	}
	doseAt, err := parseCivilTime(strings.TrimSpace(doseLocal), location)
	if err != nil {
		return time.Time{}, "", "", "", fmt.Errorf("dose time: %w", err)
	}
	if doseAt.UTC().After(now.UTC().Add(5 * time.Minute)) {
		return time.Time{}, "", "", "", errors.New("A dose cannot be in the future.")
	}
	status := strings.TrimSpace(rawStatus)
	if status != storage.MedicationEventTaken && status != storage.MedicationEventSkipped {
		return time.Time{}, "", "", "", errors.New("medication event status must be taken or skipped")
	}
	note := strings.TrimSpace(rawNote)
	if len(note) > 500 {
		return time.Time{}, "", "", "", errors.New("Keep the note to 500 characters.")
	}
	return doseAt.UTC(), zoneID, status, note, nil
}

func medicationWakeAnchors(sessions []domain.SleepSession) []domain.WakeAnchor {
	anchors := make([]domain.WakeAnchor, 0, len(sessions))
	for _, session := range sessions {
		if !isPrincipalMedicationSleep(session) {
			continue
		}
		for index, interval := range session.Intervals {
			anchors = append(anchors, domain.WakeAnchor{
				ID:         fmt.Sprintf("%s-wake-%d", session.ID, index),
				At:         interval.Interval.End,
				Confidence: medicationEvidenceConfidence(interval.EndEvidence),
				Evidence:   interval.EndEvidence,
			})
		}
	}
	return anchors
}

func latestMedicationWake(anchors []domain.WakeAnchor) *domain.WakeAnchor {
	var latest *domain.WakeAnchor
	for index := range anchors {
		if latest == nil || anchors[index].At.UTC.After(latest.At.UTC) {
			latest = &anchors[index]
		}
	}
	return latest
}

func medicationEvidenceConfidence(evidence domain.Evidence) domain.InferenceConfidence {
	level := domain.ConfidenceMedium
	switch evidence.Status {
	case domain.StatusObserved:
		level = domain.ConfidenceHigh
	case domain.StatusInferred:
		level = domain.ConfidenceLow
	}
	return domain.InferenceConfidence{Level: level, Reasons: []string{"derived from recorded sleep evidence"}}
}

func isPrincipalMedicationSleep(session domain.SleepSession) bool {
	return session.IsPrincipalSleep()
}

type medicationSleepIndex struct {
	intervals []domain.SleepInterval
}

func newMedicationSleepIndex(sessions []domain.SleepSession) medicationSleepIndex {
	intervals := make([]domain.SleepInterval, 0, len(sessions))
	for _, session := range sessions {
		if !isPrincipalMedicationSleep(session) {
			continue
		}
		for _, interval := range session.Intervals {
			intervals = append(intervals, interval)
		}
	}
	sort.SliceStable(intervals, func(i, j int) bool {
		left := intervals[i].Interval.Start.UTC
		right := intervals[j].Interval.Start.UTC
		if left.Equal(right) {
			return intervals[i].Interval.End.UTC.Before(intervals[j].Interval.End.UTC)
		}
		return left.Before(right)
	})
	return medicationSleepIndex{intervals: intervals}
}

func (index medicationSleepIndex) insertionPoint(at time.Time) int {
	at = at.UTC()
	return sort.Search(len(index.intervals), func(i int) bool {
		return index.intervals[i].Interval.Start.UTC.After(at)
	})
}

func (index medicationSleepIndex) containing(at time.Time) (domain.SleepInterval, bool) {
	position := index.insertionPoint(at)
	if position == 0 {
		return domain.SleepInterval{}, false
	}
	candidate := index.intervals[position-1]
	if !candidate.Interval.Contains(at) {
		return domain.SleepInterval{}, false
	}
	return candidate, true
}

func (index medicationSleepIndex) next(at time.Time) (domain.SleepInterval, bool) {
	position := index.insertionPoint(at)
	if position >= len(index.intervals) {
		return domain.SleepInterval{}, false
	}
	return index.intervals[position], true
}

func predictedSleepContains(estimate domain.PhaseEstimate, at time.Time) bool {
	for _, window := range estimate.PredictedSleepWindows {
		if window.Interval.Contains(at) {
			return true
		}
	}
	return false
}

func compactMedicationDuration(value time.Duration) string {
	if value < 0 {
		value = -value
	}
	totalMinutes := int(value.Round(time.Minute).Minutes())
	hours := totalMinutes / 60
	minutes := totalMinutes % 60
	if hours == 0 {
		return fmt.Sprintf("%d min", minutes)
	}
	if minutes == 0 {
		return fmt.Sprintf("%d h", hours)
	}
	return fmt.Sprintf("%d h %d min", hours, minutes)
}
