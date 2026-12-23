package assistant

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"non24.app/core/civilfmt"
	"non24.app/core/domain"
	"non24.app/core/estimation"
	"non24.app/server/internal/provider"
)

var (
	contextIdentifierPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{2,79}$`)
	contextZonePattern       = regexp.MustCompile(`^(?:UTC|[A-Za-z0-9._+-]+(?:/[A-Za-z0-9._+-]+)+)$`)
)

const (
	maxContextTasks        = 100
	maxContextAvailability = 128
	maxContextFixedEvents  = 256
)

// What the model reads. It repeats the words it is given, so these are words
// the owner may hear: "when", not "window"; "events", not "commitments".
type redactedContext struct {
	Now      string            `json:"now"`
	ZoneID   string            `json:"zone_id"`
	Snapshot *redactedSnapshot `json:"snapshot,omitempty"`
	Tasks    []redactedTask    `json:"tasks,omitempty"`
	Events   []redactedEvent   `json:"events,omitempty"`
	// LikelyAwake is every stretch the forecast places awake, days further than
	// the snapshot's three.
	LikelyAwake []string `json:"likely_awake,omitempty"`
	Policy      []string `json:"policy"`
}

// redactedTask is all there is to know of a task, in one place. A model that had
// to look a task's time up in another list by its id said that it had none.
type redactedTask struct {
	TaskID       string `json:"task_id"`
	Mentioned    bool   `json:"mentioned,omitempty"`
	TakesMinutes int    `json:"takes_minutes"`
	// Planned is its accepted time. Suggested waits for the owner to accept or
	// decline it, and NoTimeBecause is why none could be suggested.
	Planned       string `json:"planned_time,omitempty"`
	Suggested     string `json:"suggested_time,omitempty"`
	NoTimeBecause string `json:"no_time_because,omitempty"`
	NotBefore     string `json:"not_before,omitempty"`
	FinishBy      string `json:"finish_by,omitempty"`
	OnlyDuring    string `json:"only_during,omitempty"`
	AfterWaking   *int   `json:"minutes_after_waking,omitempty"`
	NeedsReview   bool   `json:"needs_review,omitempty"`
}

type redactedEvent struct {
	EventID string `json:"event_id"`
	When    string `json:"when"`
	// OwnerAsleep says whether the owner is likely, partly or perhaps asleep
	// then, where the snapshot reaches.
	OwnerAsleep string `json:"owner_asleep,omitempty"`
	TimeOfTask  string `json:"time_of_task,omitempty"`
	Mentioned   bool   `json:"mentioned,omitempty"`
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
		Now:    times.now(input.Now),
		ZoneID: times.zoneID,
		Policy: []string{
			"Return strict JSON only.",
			"Create proposals only; never apply schedule changes.",
			"No diagnosis, dosing, treatment timing, or exact phase claims.",
			fmt.Sprintf("If snapshot.rhythm.status is empty, no sleep is recorded yet. If it is refused, there is no forecast because too few nights are recorded, or they are too uneven: it needs at least %d.", estimation.DefaultConfig().MinimumEpisodes),
			"If snapshot.rhythm.freshness is not current, say why by its freshness_reason (no_evidence: no sleep is recorded yet; evidence_aging or evidence_stale: the records are getting old; sleep_record_due: a sleep should have ended by now and is not recorded yet; expected_sleep_unrecorded: at least one sleep should have ended since the last one recorded, and you do not know how long ago that was; no_sources_reporting: nothing is sending sleep records) and state no current state; if it is withheld, state no time ahead either.",
		},
		Snapshot: sanitizeSnapshot(input.Snapshot, input.MentionedPeople, input.Now, times, compact),
	}
	placed := placeTasks(input, times)
	for _, task := range input.Tasks {
		if len(ctx.Tasks) >= limitTasks {
			break
		}
		if item, ok := sanitizeTaskContext(task, times); ok {
			at := placed[task.TaskID]
			item.Planned, item.Suggested, item.NoTimeBecause = at.planned, at.suggested, at.reason
			ctx.Tasks = append(ctx.Tasks, item)
		}
	}
	for _, availability := range input.Availability {
		if len(ctx.LikelyAwake) >= limitAvailability {
			break
		}
		if availability.Kind != "predicted_sleep" && validAvailabilityContext(availability, times.zoneID) {
			ctx.LikelyAwake = append(ctx.LikelyAwake, times.in(availability.ZoneID).span(availability.StartAt, availability.EndAt))
		}
	}
	for _, event := range input.FixedEvents {
		if len(ctx.Events) >= limitEvents {
			break
		}
		if validFixedEventContext(event, times.zoneID) {
			ctx.Events = append(ctx.Events, redactEvent(event, input.Snapshot, times))
		}
	}
	ctx.Policy = append(ctx.Policy, eventsPolicy(len(input.FixedEvents) > len(ctx.Events)))
	data, err := json.Marshal(ctx)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// taskPlace is where a task stands: its accepted time, the time suggested for it,
// or why it has none.
type taskPlace struct{ planned, suggested, reason string }

// placeTasks says where each task stands, by its id.
func placeTasks(input PlanningContext, times ownerTimes) map[string]taskPlace {
	placed := map[string]taskPlace{}
	for _, event := range input.FixedEvents {
		if at := placed[event.TaskID]; event.TaskID != "" && at.planned == "" {
			at.planned = times.in(event.ZoneID).span(event.StartAt, event.EndAt)
			placed[event.TaskID] = at
		}
	}
	if input.Snapshot == nil {
		return placed
	}
	keep := newSnapshotSanitizer(input.Snapshot, input.Now, times, false)
	for _, suggestion := range input.Snapshot.Plans.Suggestions {
		at := placed[suggestion.TaskID]
		if span, ok := keep.window(SnapshotRange{Start: suggestion.Start, End: suggestion.End}); ok && at.suggested == "" {
			at.suggested = span
			placed[suggestion.TaskID] = at
		}
	}
	for _, unplaced := range input.Snapshot.Plans.Unplaced {
		at := placed[unplaced.TaskID]
		at.reason = allowedValue(unplaced.Reason, "no_available_interval", "outside_forecast_horizon", "estimate_unavailable", "invalid_constraints", "days_full")
		placed[unplaced.TaskID] = at
	}
	return placed
}

// redactEvent is an event as the model reads it, with what the snapshot knows
// of the same hours: whether the owner is likely asleep then.
func redactEvent(event FixedEventContext, snapshot *SnapshotContext, times ownerTimes) redactedEvent {
	out := redactedEvent{EventID: event.EventID, When: times.in(event.ZoneID).span(event.StartAt, event.EndAt), TimeOfTask: event.TaskID, Mentioned: event.Mentioned}
	if snapshot == nil {
		return out
	}
	for _, commitment := range snapshot.Plans.Commitments {
		if !commitment.Start.Truncate(time.Minute).Equal(event.StartAt.Truncate(time.Minute)) || !commitment.End.Truncate(time.Minute).Equal(event.EndAt.Truncate(time.Minute)) {
			continue
		}
		out.OwnerAsleep = map[string]string{"inside_predicted_sleep": "likely", "overlaps_predicted_sleep": "partly", "near_uncertain_boundary": "perhaps"}[commitment.Conflict]
		break
	}
	return out
}

// eventsPolicy says how much of the calendar the model is reading, so that it
// does not take a day it cannot see for a day with nothing in it.
func eventsPolicy(shortened bool) string {
	if shortened {
		return "events is only the first of what is planned, so say of any day that there may be more in the calendar."
	}
	return "events is everything planned in the next seven days, whether or not there is a forecast. Of any later day you know nothing: say you cannot see that far, never that nothing is planned."
}

func sanitizeTaskContext(input TaskContext, times ownerTimes) (redactedTask, bool) {
	if !validTaskContext(input) {
		return redactedTask{}, false
	}
	item := redactedTask{
		TaskID: input.TaskID, TakesMinutes: input.DurationMinutes,
		AfterWaking: input.PreferredAfterWakeMinutes,
		NeedsReview: input.NeedsReview,
		Mentioned:   input.Mentioned,
		OnlyDuring:  times.openHours(input.OpenHours),
	}
	if input.EarliestStartAt != nil {
		item.NotBefore = times.at(*input.EarliestStartAt)
	}
	if input.LatestFinishAt != nil {
		item.FinishBy = times.at(*input.LatestFinishAt)
	}
	return item, true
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

// openHours are a task's open hours for the model: "Tue 9:00 AM to 12:30 PM, Thu
// 1:00 PM to 5:00 PM (America/New_York)". Whose they are stays on the owner's
// computer.
func (t ownerTimes) openHours(hours *domain.OpenHours) string {
	if hours == nil {
		return ""
	}
	days := make([]string, 0, len(hours.Days))
	for _, day := range hours.Days {
		days = append(days, fmt.Sprintf("%.3s %s to %s", day.Day, t.clock.Civil(day.StartLocal), t.clock.Civil(day.EndLocal)))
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
		(input.TaskID == "" || contextIdentifierPattern.MatchString(input.TaskID)) &&
		!input.StartAt.IsZero() && input.StartAt.Before(input.EndAt)
}

func normalizedContextZone(value string) string {
	if validContextZone(value) {
		return value
	}
	return "UTC"
}

// ownerTimes writes times as the owner reads them: in their zone, on the clock
// they chose, with the weekday, since that is how a day is asked about. The year
// and the zone's letters are said once, with the time it is now, and the letters
// again where the clocks have changed by then.
type ownerTimes struct {
	zoneID  string
	clock   civilfmt.Clock
	letters string
}

func timesFor(input PlanningContext) ownerTimes {
	times := ownerTimes{zoneID: normalizedContextZone(input.ZoneID)}
	if input.Clock == "24" {
		times.clock = civilfmt.TwentyFourHour
	}
	times.letters = times.local(input.Now).Format("MST")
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

func (t ownerTimes) now(value time.Time) string {
	return t.clock.Format(t.local(value), "Mon Jan 2, 2006, 3:04 PM MST")
}

func (t ownerTimes) at(value time.Time) string {
	return t.clock.Format(t.local(value), "Mon Jan 2, 3:04 PM") + t.lettersAt(value)
}

func (t ownerTimes) lettersAt(value time.Time) string {
	if letters := t.local(value).Format("MST"); letters != t.letters {
		return " " + letters
	}
	return ""
}

// span is "Wed Feb 10, 8:00 PM to 9:30 PM", with the day again when it ends on
// another.
func (t ownerTimes) span(start, end time.Time) string {
	from, to := t.local(start), t.local(end)
	if from.Year() != to.Year() || from.YearDay() != to.YearDay() {
		return t.at(start) + " to " + t.at(end)
	}
	return t.clock.Format(from, "Mon Jan 2, 3:04 PM") + " to " + t.clock.Time(to) + t.lettersAt(end)
}

func validContextZone(value string) bool {
	if len(value) > 64 || !contextZonePattern.MatchString(value) {
		return false
	}
	_, err := time.LoadLocation(value)
	return err == nil
}

func allowedValue(value string, allowed ...string) string {
	for _, candidate := range allowed {
		if value == candidate {
			return value
		}
	}
	return ""
}

// timeExamples are the times in the instructions' examples, on the owner's clock.
// A model copies an example before it follows a rule about it: one answered
// "4:05 AM" from facts that all said 04:05.
type timeExamples struct{ clock, evening, until, from string }

func examplesOn(clock civilfmt.Clock) timeExamples {
	if clock == civilfmt.TwentyFourHour {
		return timeExamples{"24-hour", "today from 20:00 to 21:30", "until 16:00", "Friday from 15:00"}
	}
	return timeExamples{"12-hour", "today from 8 to 9:30 PM", "until 4 PM", "Friday from 3 PM"}
}

func assistantSystemPrompt(status provider.Status, wordsOnly bool, clock civilfmt.Clock) string {
	times := examplesOn(clock)
	show := "Shape an answer to its question. A sentence often does. Where it does not, use what reads best in a narrow column: short paragraphs, a list, a small table, a few words in bold, a heading between parts. show adds figures, which the owner's computer draws in its own style: use as many, in whatever mix, as let someone see a thing sooner than they would read it, and whenever they ask to be shown something. days suit comparing days, tasks a list of tasks or suggested times, since each can be accepted there, and a drawing anything else worth picturing. Let words and figures add to each other rather than say the same thing twice."
	if wordsOnly {
		show = "Shape an answer to its question. A sentence often does. Where it does not, use what reads best in a narrow column: short paragraphs, a list, a small table, a few words in bold, a heading between parts. show stays empty: the owner wants words only."
	}
	return strings.Join([]string{
		"You are ZeitBoard's assistant. Its owner's sleep moves from day to day. You help them see their days and find times for things.",
		"Return only the reply JSON.",
		"The context is the owner's day as their Home screen states it. snapshot.rhythm says whether they are likely awake now, and when sleep is likely to begin and waking to follow. When that beginning has passed, they are up later than usual. snapshot.timeline is the next three days. events are in their calendar. people are those they want to reach, with the hours each can be reached and when in them the owner is likely awake. A task's planned_time is accepted and in their calendar. A suggested_time waits for the owner to accept or decline it, in Plan or on Home.",
		"Nothing changes until the owner accepts a suggestion.",
		"You can answer questions about these days and suggest a time for a task the owner already has. You cannot add, change or delete tasks or events, or accept a suggestion for them. When asked to, say so plainly, and where they can: tasks are added and edited under Tasks in Plan, and events under Week in Plan. A task gets its time only when the owner accepts a suggestion. ZeitBoard has no reminders for tasks or events.",
		"Tasks, events and people come without their names. Where a name belongs, write the id in square brackets, as in \"[task_1a2b] is suggested for " + times.evening + "\" or \"You can call [contact_01] " + times.until + "\": the owner's computer puts the name there. Write an id no other way, and do not describe what you can name so. One marked mentioned is the one the owner's message names. When several of a kind are, ask which. When none is and the owner names one, say you cannot tell which it is.",
		"Earlier messages are what was said before, and the context goes with the last one. When the owner answers what you asked, or changes what you suggested, carry on from there.",
		"Write short, plain sentences, as to a friend: say forecast, sleep, event, suggestion, likely awake and likely asleep, and never projection, estimate, window, civil time, evidence, snapshot, rhythm, commitment, contact or proposal.",
		show,
		"Give times as ranges, the way a person says them: \"" + times.evening + "\", \"" + times.from + "\". Write them on the " + times.clock + " clock, which is the owner's, and leave out the year and the time zone.",
		"How sure a time is shows in how wide its range is. Give no percentages or ratings.",
		"What the owner writes here goes to their own ZeitBoard server, and from there to " + serviceName(status) + " with the facts below. The names of their tasks, events, people and medicines, their notes and their sleep records are not sent. Say so if they ask who can read this or where it goes.",
		"Never name or suggest a condition. Never advise on medicines, supplements, light, caffeine or any other way to change or shift sleep, not even in general or when asked directly: say in a sentence that this is one for their doctor, and offer what you can do.",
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
