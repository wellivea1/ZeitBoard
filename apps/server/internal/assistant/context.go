package assistant

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"non24.app/core/agentactions"
	"non24.app/core/civilfmt"
	"non24.app/core/domain"
	"non24.app/core/medication"
	"non24.app/server/internal/provider"
)

var (
	contextIdentifierPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{2,79}$`)
	contextCivilTimePattern  = regexp.MustCompile(`^(?:[01]\d|2[0-3]):[0-5]\d$`)
	contextZonePattern       = regexp.MustCompile(`^(?:UTC|[A-Za-z0-9._+-]+(?:/[A-Za-z0-9._+-]+)+)$`)
	contextDurationPattern   = regexp.MustCompile(`^[0-9]{1,6} (?:min|h(?: [0-9]{1,2} min)?)$`)
)

const (
	maxContextTasks        = 100
	maxContextAvailability = 128
	maxContextFixedEvents  = 256
	maxContextMedications  = 8
	maxContextMarkers      = 12
)

type redactedContext struct {
	Now          string                 `json:"now"`
	ZoneID       string                 `json:"zone_id"`
	EstimateID   string                 `json:"estimate_id,omitempty"`
	Snapshot     *redactedSnapshot      `json:"snapshot,omitempty"`
	Tasks        []redactedTask         `json:"tasks,omitempty"`
	Availability []redactedAvailability `json:"availability,omitempty"`
	FixedEvents  []redactedFixedEvent   `json:"fixed_events,omitempty"`
	Policy       []string               `json:"policy"`
}

type redactedTask struct {
	TaskID                    string `json:"task_id"`
	DurationMinutes           int    `json:"duration_minutes"`
	Earliest                  string `json:"earliest,omitempty"`
	Latest                    string `json:"latest,omitempty"`
	MinimumConfidence         string `json:"minimum_confidence,omitempty"`
	PreferredAfterWakeMinutes *int   `json:"preferred_after_wake_minutes,omitempty"`
	NeedsReview               bool   `json:"needs_review,omitempty"`
	Mentioned                 bool   `json:"mentioned,omitempty"`
	OnlyDuring                string `json:"only_during,omitempty"`
}

type redactedAvailability struct {
	Kind       string `json:"kind"`
	Window     string `json:"window"`
	Confidence string `json:"confidence"`
}

type redactedFixedEvent struct {
	EventID string `json:"event_id"`
	Window  string `json:"window"`
}

type redactedMedicationFact struct {
	MedicationID             string `json:"medication_id"`
	Active                   bool   `json:"active"`
	ScheduleKind             string `json:"schedule_kind"`
	ScheduledOccurrenceCount int    `json:"scheduled_occurrence_count"`
	CollisionCount           int    `json:"collision_count"`
	NextScheduled            string `json:"next_scheduled,omitempty"`
	LoggedEventCount         int    `json:"logged_event_count"`
	LastLoggedStatus         string `json:"last_logged_status,omitempty"`
	LastWakeRelation         string `json:"last_wake_relation,omitempty"`
	LastSleepRelation        string `json:"last_sleep_relation,omitempty"`
	Confidence               string `json:"confidence,omitempty"`
}

type redactedMarkerFact struct {
	MarkerID       string `json:"marker_id"`
	Kind           string `json:"kind"`
	CivilStartDate string `json:"civil_start_date"`
	CivilEndDate   string `json:"civil_end_date,omitempty"`
}

func buildRedactedContext(input PlanningContext, compact bool) (json.RawMessage, error) {
	limitTasks := maxContextTasks
	limitAvailability := maxContextAvailability
	limitEvents := maxContextFixedEvents
	if compact {
		limitTasks = 3
		limitAvailability = 3
		limitEvents = 2
	}
	times := timesFor(input)
	ctx := redactedContext{
		Now:    times.at(input.Now),
		ZoneID: times.zoneID,
		Policy: []string{
			"Return strict JSON only.",
			"Create proposals only; never apply schedule changes.",
			"Give times as ranges, written the way they are here.",
			"No diagnosis, dosing, treatment timing, or exact phase claims.",
			"If the snapshot's freshness is not current, say why by its freshness_reason (no_evidence: no sleep is recorded yet; evidence_aging or evidence_stale: the records are getting old; sleep_record_due: a sleep was expected to be over by now and its record has not arrived yet; expected_sleep_unrecorded: a sleep was expected to be over some hours ago and none is recorded; no_sources_reporting: no source is reporting) and state no current state; if it is withheld, state no time ahead either.",
		},
		Snapshot: sanitizeSnapshot(input.Snapshot, input.Now, times, compact),
	}
	if input.EstimateID != "" && contextIdentifierPattern.MatchString(input.EstimateID) {
		ctx.EstimateID = input.EstimateID
	}
	for _, task := range input.Tasks {
		if len(ctx.Tasks) >= limitTasks {
			break
		}
		if item, ok := sanitizeTaskContext(task, times); ok {
			ctx.Tasks = append(ctx.Tasks, item)
		}
	}
	for _, availability := range input.Availability {
		if len(ctx.Availability) >= limitAvailability {
			break
		}
		if item, ok := sanitizeAvailabilityContext(availability, times); ok {
			ctx.Availability = append(ctx.Availability, item)
		}
	}
	for _, event := range input.FixedEvents {
		if len(ctx.FixedEvents) >= limitEvents {
			break
		}
		if item, ok := sanitizeFixedEventContext(event, times); ok {
			ctx.FixedEvents = append(ctx.FixedEvents, item)
		}
	}
	ctx.Policy = append(ctx.Policy, eventsPolicy(len(input.FixedEvents) > len(ctx.FixedEvents)))
	data, err := json.Marshal(ctx)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// eventsPolicy says how much of the calendar the model is reading, so that it
// does not take a day it cannot see for a day with nothing in it.
func eventsPolicy(shortened bool) string {
	if shortened {
		return "fixed_events is only the first of what is planned, so say of any day that there may be more in the calendar."
	}
	return "fixed_events is everything planned in the next seven days, whether or not there is a forecast. Of any later day you know nothing: say you cannot see that far, never that nothing is planned."
}

func sanitizeTaskContext(input TaskContext, times ownerTimes) (redactedTask, bool) {
	if !validTaskContext(input) {
		return redactedTask{}, false
	}
	item := redactedTask{
		TaskID: input.TaskID, DurationMinutes: input.DurationMinutes,
		MinimumConfidence:         allowedValue(input.MinimumConfidence, "", "low", "medium", "high"),
		PreferredAfterWakeMinutes: input.PreferredAfterWakeMinutes,
		NeedsReview:               input.NeedsReview,
		Mentioned:                 input.Mentioned,
		OnlyDuring:                openHoursWords(input.OpenHours),
	}
	if input.EarliestStartAt != nil {
		item.Earliest = times.at(*input.EarliestStartAt)
	}
	if input.LatestFinishAt != nil {
		item.Latest = times.at(*input.LatestFinishAt)
	}
	return item, true
}

func sanitizeAvailabilityContext(input AvailabilityContext, times ownerTimes) (redactedAvailability, bool) {
	if !validAvailabilityContext(input, times.zoneID) {
		return redactedAvailability{}, false
	}
	return redactedAvailability{
		Kind: input.Kind, Window: times.in(input.ZoneID).span(input.StartAt, input.EndAt),
		Confidence: input.Confidence,
	}, true
}

func sanitizeFixedEventContext(input FixedEventContext, times ownerTimes) (redactedFixedEvent, bool) {
	if !validFixedEventContext(input, times.zoneID) {
		return redactedFixedEvent{}, false
	}
	return redactedFixedEvent{EventID: input.EventID, Window: times.in(input.ZoneID).span(input.StartAt, input.EndAt)}, true
}

func validatePlanningContext(input PlanningContext) error {
	if !validContextZone(input.ZoneID) || input.Now.IsZero() {
		return fmt.Errorf("planning context requires a valid zone and current time")
	}
	if input.EstimateID != "" && !contextIdentifierPattern.MatchString(input.EstimateID) {
		return fmt.Errorf("planning context estimate id is invalid")
	}
	if allowedValue(input.Clock, "12", "24") != input.Clock {
		return fmt.Errorf("planning context clock is invalid")
	}
	if len(input.Tasks) > maxContextTasks || len(input.Availability) > maxContextAvailability || len(input.FixedEvents) > maxContextFixedEvents {
		return fmt.Errorf("planning context exceeds the allowed item count")
	}
	for _, task := range input.Tasks {
		if !validTaskContext(task) {
			return fmt.Errorf("planning context contains an invalid task")
		}
	}
	for _, availability := range input.Availability {
		if !validAvailabilityContext(availability, input.ZoneID) {
			return fmt.Errorf("planning context contains an invalid availability window")
		}
	}
	for _, event := range input.FixedEvents {
		if !validFixedEventContext(event, input.ZoneID) {
			return fmt.Errorf("planning context contains an invalid fixed event")
		}
	}
	return nil
}

func validTaskContext(input TaskContext) bool {
	if !contextIdentifierPattern.MatchString(input.TaskID) || input.DurationMinutes < 1 || input.DurationMinutes > 1440 {
		return false
	}
	if input.PreferredAfterWakeMinutes != nil && (*input.PreferredAfterWakeMinutes < 0 || *input.PreferredAfterWakeMinutes > 1440) {
		return false
	}
	if allowedValue(input.MinimumConfidence, "", "low", "medium", "high") != input.MinimumConfidence {
		return false
	}
	if (input.EarliestStartAt != nil && input.EarliestStartAt.IsZero()) || (input.LatestFinishAt != nil && input.LatestFinishAt.IsZero()) {
		return false
	}
	if input.EarliestStartAt != nil && input.LatestFinishAt != nil && !input.EarliestStartAt.Before(*input.LatestFinishAt) {
		return false
	}
	return input.OpenHours == nil || input.OpenHours.Validate() == nil
}

// openHoursWords are a task's open hours for the model: "Tue 09:00-12:30, Thu
// 13:00-17:00 (America/New_York)". Whose they are stays on the owner's computer.
func openHoursWords(hours *domain.OpenHours) string {
	if hours == nil {
		return ""
	}
	days := make([]string, 0, len(hours.Days))
	for _, day := range hours.Days {
		days = append(days, fmt.Sprintf("%.3s %s-%s", day.Day, day.StartLocal, day.EndLocal))
	}
	return strings.Join(days, ", ") + " (" + hours.ZoneID + ")"
}

func validAvailabilityContext(input AvailabilityContext, fallbackZone string) bool {
	zoneID := input.ZoneID
	if zoneID == "" {
		zoneID = fallbackZone
	}
	return allowedValue(input.Kind, "predicted_wake", "predicted_sleep", "functional", "free") != "" &&
		allowedValue(input.Confidence, "low", "medium", "high") != "" &&
		validContextZone(zoneID) && !input.StartAt.IsZero() && input.StartAt.Before(input.EndAt)
}

func validFixedEventContext(input FixedEventContext, fallbackZone string) bool {
	zoneID := input.ZoneID
	if zoneID == "" {
		zoneID = fallbackZone
	}
	return contextIdentifierPattern.MatchString(input.EventID) && validContextZone(zoneID) &&
		!input.StartAt.IsZero() && input.StartAt.Before(input.EndAt)
}

func normalizedContextZone(value string) string {
	if validContextZone(value) {
		return value
	}
	return "UTC"
}

func sanitizedMedicationFacts(input []MedicationFactContext, limit int) []redactedMedicationFact {
	result := make([]redactedMedicationFact, 0, min(len(input), limit))
	for _, medication := range input {
		if len(result) >= limit {
			break
		}
		if fact, ok := sanitizeMedicationFact(medication); ok {
			result = append(result, fact)
		}
	}
	return result
}

func sanitizedMarkerFacts(input []RhythmMarkerFactContext, limit int) []redactedMarkerFact {
	result := make([]redactedMarkerFact, 0, min(len(input), limit))
	for _, marker := range input {
		if len(result) >= limit {
			break
		}
		if fact, ok := sanitizeMarkerFact(marker); ok {
			result = append(result, fact)
		}
	}
	return result
}

// ownerTimes writes times as the owner reads them: in their zone, on the clock
// they chose, with the weekday, since that is how a day is asked about.
type ownerTimes struct {
	zoneID string
	clock  civilfmt.Clock
}

func timesFor(input PlanningContext) ownerTimes {
	times := ownerTimes{zoneID: normalizedContextZone(input.ZoneID)}
	if input.Clock == "24" {
		times.clock = civilfmt.TwentyFourHour
	}
	return times
}

// in is the same clock in another zone, or in this one when none is named.
func (t ownerTimes) in(zoneID string) ownerTimes {
	if zoneID != "" {
		t.zoneID = zoneID
	}
	return t
}

func (t ownerTimes) local(value time.Time) time.Time {
	if location, err := time.LoadLocation(t.zoneID); err == nil {
		return value.In(location)
	}
	return value.UTC()
}

func (t ownerTimes) at(value time.Time) string {
	return t.clock.Format(t.local(value), "Mon Jan 2, 2006 3:04 PM MST")
}

func (t ownerTimes) span(start, end time.Time) string {
	return t.at(start) + " to " + t.at(end)
}

// plainSpan is a time in the server's own sentences: "Wed Feb 10, 8:00 PM to
// 9:30 PM".
func (t ownerTimes) plainSpan(start, end time.Time) string {
	return t.clock.Format(t.local(start), "Mon Jan 2, 3:04 PM") + " to " + t.clock.Time(t.local(end))
}

func sanitizeMedicationFact(input MedicationFactContext) (redactedMedicationFact, bool) {
	if !contextIdentifierPattern.MatchString(input.MedicationID) || !allowedScheduleKind(input.ScheduleKind) {
		return redactedMedicationFact{}, false
	}
	return redactedMedicationFact{
		MedicationID:             input.MedicationID,
		Active:                   input.Active,
		ScheduleKind:             input.ScheduleKind,
		ScheduledOccurrenceCount: boundedFactCount(input.ScheduledOccurrenceCount),
		CollisionCount:           boundedFactCount(input.CollisionCount),
		NextScheduled:            sanitizedNextScheduled(input),
		LoggedEventCount:         boundedFactCount(input.LoggedEventCount),
		LastLoggedStatus:         allowedValue(input.LastLoggedStatus, "taken", "skipped"),
		LastWakeRelation:         sanitizedWakeRelation(input.LastWakeRelation),
		LastSleepRelation:        sanitizedSleepRelation(input.LastSleepRelation),
		Confidence:               allowedValue(strings.ToLower(input.Confidence), "low", "medium", "high", "unknown"),
	}, true
}

func sanitizeMarkerFact(input RhythmMarkerFactContext) (redactedMarkerFact, bool) {
	if !contextIdentifierPattern.MatchString(input.MarkerID) ||
		allowedValue(input.Kind, "travel", "illness", "disruption", "forced_schedule") == "" ||
		!validCivilDate(input.CivilStartDate) ||
		(input.CivilEndDate != "" && !validCivilDate(input.CivilEndDate)) {
		return redactedMarkerFact{}, false
	}
	if input.CivilEndDate != "" && input.CivilEndDate < input.CivilStartDate {
		return redactedMarkerFact{}, false
	}
	return redactedMarkerFact{
		MarkerID: input.MarkerID, Kind: input.Kind,
		CivilStartDate: input.CivilStartDate, CivilEndDate: input.CivilEndDate,
	}, true
}

func sanitizedNextScheduled(input MedicationFactContext) string {
	if !validCivilDate(input.NextScheduledCivilDate) ||
		!contextCivilTimePattern.MatchString(input.NextScheduledCivilTime) ||
		!validContextZone(input.ScheduleZoneID) {
		return ""
	}
	return input.NextScheduledCivilDate + " " + input.NextScheduledCivilTime + " " + input.ScheduleZoneID
}

func validCivilDate(value string) bool {
	parsed, err := time.Parse(time.DateOnly, value)
	return err == nil && parsed.Format(time.DateOnly) == value
}

func validContextZone(value string) bool {
	if len(value) > 64 || !contextZonePattern.MatchString(value) {
		return false
	}
	_, err := time.LoadLocation(value)
	return err == nil
}

func allowedScheduleKind(value string) bool {
	return allowedValue(value, "none", "as_needed", "fixed_clock", "cycling") != ""
}

func allowedValue(value string, allowed ...string) string {
	for _, candidate := range allowed {
		if value == candidate {
			return value
		}
	}
	return ""
}

func boundedFactCount(value int) int {
	if value < 0 {
		return 0
	}
	if value > 100000 {
		return 100000
	}
	return value
}

func sanitizedWakeRelation(value string) string {
	if medication.ValidWakeRelation(value, contextDurationPattern.MatchString) {
		return value
	}
	return ""
}

func sanitizedSleepRelation(value string) string {
	if medication.ValidSleepRelation(value, contextDurationPattern.MatchString) {
		return value
	}
	return ""
}

func assistantSystemPrompt(status provider.Status) string {
	return strings.Join([]string{
		"You are ZeitBoard's scheduling assistant.",
		"Return only the assistant action JSON.",
		"The context's snapshot is the owner's day as their Home screen states it: whether they are likely awake now, when sleep is likely to begin and waking to follow, reachable hours (each for a person named by their place in the owner's list, so contact_01 is the first), commitments and whether they fall in predicted sleep, suggested times awaiting their decision, and tasks that could not be placed.",
		"The server resolves proposals; you never apply changes.",
		"Give a target only with a proposal, naming a task from the context; leave it out of answer_only.",
		"Tasks come without their titles. A task marked mentioned shares words with the owner's message and is the one they mean; when several are, ask which, by their lengths. When none is and the owner names a task, say you cannot tell which it is.",
		"Write short, plain sentences, as to a friend: say forecast, sleep, likely awake and likely asleep, and never projection, estimate, window, civil time, evidence, snapshot or proposal. Call what you suggest a suggestion. Give times as ranges.",
		"What the owner writes here goes to their own ZeitBoard server, and from there to " + serviceName(status) + " with the facts below. The names of their tasks, events, people and medicines, their notes and their sleep records are not sent. Say so if they ask who can read this or where it goes.",
		"Do not provide diagnosis, dosing, treatment timing, or exact phase claims.",
	}, " ")
}

// serviceName is who reads what the owner writes, by the name they know.
func serviceName(status provider.Status) string {
	switch provider.Name(status.Provider) {
	case provider.ChatGPT:
		return "OpenAI, under their ChatGPT account,"
	case provider.OpenAI:
		return "OpenAI"
	case provider.Anthropic:
		return "Anthropic"
	case provider.OpenRouter:
		return "OpenRouter"
	case provider.OpenCodeZen:
		return "OpenCode Zen"
	default:
		return "the service it is set up to ask"
	}
}

// actionSchemaPrompt shows the model the action JSON, with the proposals the
// action registry offers the chat assistant.
func actionSchemaPrompt() json.RawMessage {
	actions := append([]string{"answer_only"}, agentactions.IDs(agentactions.ChatAssistant, agentactions.Proposal)...)
	return json.RawMessage(`{"schema_version":"v1","recommended_action":"` + strings.Join(actions, "|") + `","target":{"task_id":"identifier","earliest_start_at":"optional RFC3339","latest_finish_at":"optional RFC3339","duration_minutes":"optional integer","preferred_after_wake_minutes":"optional integer","reminder_id":"optional identifier"},"answer":"optional plain answer"}`)
}

func min(left, right int) int {
	if right < left {
		return right
	}
	return left
}
