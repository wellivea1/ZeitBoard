package assistant

import (
	"regexp"
	"slices"
	"time"
)

// The desktop's assistant snapshot (ADR-0049, contracts/v1/assistant-
// snapshot.schema.json) in the planning view the chat sends: what the owner is
// doing now, when sleep and waking are likely, the next three days, and what
// awaits their decision. These types hold only that view, and requests are
// decoded strictly, so a snapshot carrying a sleep, task, medication, marker
// or sync section is refused before anything reaches a model. Of what is
// accepted, only enums, counts, opaque ids and civil-time ranges reach the
// model; the snapshot's sentences (refusal messages, fit reasons, freshness
// explanations) stay out.

type SnapshotContext struct {
	SchemaVersion string           `json:"schema_version"`
	ZoneID        string           `json:"zone_id"`
	Now           time.Time        `json:"now"`
	Rhythm        SnapshotRhythm   `json:"rhythm"`
	Plans         SnapshotPlans    `json:"plans"`
	NeedsYou      SnapshotNeedsYou `json:"needs_you"`
	PrivateFields string           `json:"private_fields"`
	Disclaimer    string           `json:"disclaimer"`
}

type SnapshotRange struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type SnapshotRefusal struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type SnapshotRhythm struct {
	Status               string           `json:"status"`
	Refusal              *SnapshotRefusal `json:"refusal,omitempty"`
	Freshness            string           `json:"freshness"`
	FreshnessReason      string           `json:"freshness_reason,omitempty"`
	FreshnessExplanation string           `json:"freshness_explanation,omitempty"`
	Presence             string           `json:"presence"`
	SleepOnset           *SnapshotRange   `json:"sleep_onset,omitempty"`
	Wake                 *SnapshotRange   `json:"wake,omitempty"`
	CycleMinutes         *int             `json:"cycle_minutes,omitempty"`
	DriftMinutesPerCycle *int             `json:"drift_minutes_per_cycle,omitempty"`
	TypicalSleepMinutes  *int             `json:"typical_sleep_minutes,omitempty"`
	FitRating            string           `json:"fit_rating,omitempty"`
	FitReasons           []string         `json:"fit_reasons"`
}

type SnapshotPlans struct {
	Status         string               `json:"status"`
	Horizon        *SnapshotRange       `json:"horizon,omitempty"`
	Segments       []SnapshotSegment    `json:"segments"`
	ReachableHours []SnapshotReachable  `json:"reachable_hours"`
	Commitments    []SnapshotCommitment `json:"commitments"`
	Suggestions    []SnapshotSuggestion `json:"suggestions"`
	Unplaced       []SnapshotUnplaced   `json:"unplaced"`
	Truncated      bool                 `json:"truncated"`
}

type SnapshotSegment struct {
	Presence string    `json:"presence"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Observed bool      `json:"observed"`
}

// SnapshotReachable is one window when someone the owner needs is available.
// Contact names that someone by place in the owner's list (ADR-0056); a
// snapshot from before there was a list has none.
type SnapshotReachable struct {
	Contact   string          `json:"contact,omitempty"`
	Start     time.Time       `json:"start"`
	End       time.Time       `json:"end"`
	Status    string          `json:"status"`
	Reachable []SnapshotRange `json:"reachable"`
	Possible  []SnapshotRange `json:"possible"`
}

type SnapshotCommitment struct {
	Ref      string    `json:"ref"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	AllDay   bool      `json:"all_day"`
	Conflict string    `json:"conflict"`
	TaskID   string    `json:"task_id,omitempty"`
}

type SnapshotSuggestion struct {
	ProposalID string    `json:"proposal_id"`
	TaskID     string    `json:"task_id"`
	Start      time.Time `json:"start"`
	End        time.Time `json:"end"`
	Confidence string    `json:"confidence"`
	Reasons    []string  `json:"reasons"`
}

type SnapshotUnplaced struct {
	TaskID string `json:"task_id"`
	Reason string `json:"reason"`
}

type SnapshotNeedsYou struct {
	Suggestions   int `json:"suggestions"`
	TaskConflicts int `json:"task_conflicts"`
}

// What the model reads of the snapshot.

type redactedSnapshot struct {
	Rhythm       redactedRhythm       `json:"rhythm"`
	Timeline     []redactedSegment    `json:"timeline,omitempty"`
	People       []redactedPerson     `json:"people,omitempty"`
	Suggested    []redactedSuggestion `json:"suggested_times_waiting,omitempty"`
	WithoutATime []redactedUnplaced   `json:"tasks_without_a_time,omitempty"`
	NeedsYou     SnapshotNeedsYou     `json:"needs_you"`
}

// redactedRhythm leaves out how well the forecast fits the records. It has not
// ranked forecasts reliably, and a model took "high" for a promise about
// tonight.
type redactedRhythm struct {
	Status              string `json:"status"`
	Presence            string `json:"presence"`
	Freshness           string `json:"freshness"`
	FreshnessReason     string `json:"freshness_reason,omitempty"`
	SleepLikelyBegins   string `json:"sleep_likely_begins,omitempty"`
	WakingLikely        string `json:"waking_likely,omitempty"`
	LaterEachDayMinutes *int   `json:"later_each_day_minutes,omitempty"`
	UsualSleepMinutes   *int   `json:"usual_sleep_minutes,omitempty"`
}

type redactedSegment struct {
	Presence string `json:"presence"`
	When     string `json:"when"`
}

type redactedPerson struct {
	Person           string   `json:"person,omitempty"`
	CanBeReached     string   `json:"can_be_reached"`
	OwnerLikelyAwake []string `json:"owner_likely_awake,omitempty"`
	OwnerMayBeAwake  []string `json:"owner_may_be_awake,omitempty"`
	Mentioned        bool     `json:"mentioned,omitempty"`
}

type redactedSuggestion struct {
	TaskID string `json:"task_id"`
	When   string `json:"when"`
}

type redactedUnplaced struct {
	TaskID string `json:"task_id"`
	Reason string `json:"reason"`
}

var contactRefPattern = regexp.MustCompile(`^contact_[0-9]{2}$`)

const (
	maxSnapshotSegments    = 48
	maxSnapshotReachable   = 24
	maxSnapshotSuggestions = 32
	maxSnapshotUnplaced    = 32
	maxSnapshotCount       = 1000
)

// sanitizeSnapshot keeps what the model may read: allowlisted values, ranges
// that make sense near now, and ids in the identifier format. Anything else is
// dropped rather than passed on. mentioned are the people the owner's message
// names, by their place in the list.
func sanitizeSnapshot(input *SnapshotContext, mentioned []string, now time.Time, times ownerTimes, compact bool) *redactedSnapshot {
	if input == nil {
		return nil
	}
	keep := snapshotSanitizer{now: now, times: times, compact: compact}
	plans := input.Plans
	return &redactedSnapshot{
		Rhythm: keep.rhythm(input.Rhythm),
		NeedsYou: SnapshotNeedsYou{
			Suggestions:   boundedCount(input.NeedsYou.Suggestions),
			TaskConflicts: boundedCount(input.NeedsYou.TaskConflicts),
		},
		Timeline:     keep.timeline(plans.Segments),
		People:       keep.people(plans.ReachableHours, mentioned),
		Suggested:    keep.suggestions(plans.Suggestions),
		WithoutATime: keep.unplaced(plans.Unplaced),
	}
}

// snapshotSanitizer keeps each part of a snapshot that the model may read,
// near now and in the owner's zone, fewer of each when compact.
type snapshotSanitizer struct {
	now     time.Time
	times   ownerTimes
	compact bool
}

// limit is how many of a kind are kept: full, or small when compact.
func (k snapshotSanitizer) limit(full, small int) int {
	if k.compact {
		return small
	}
	return full
}

// window states a range in civil time, when it is a range at all and lies
// within two days before now and eight days after.
func (k snapshotSanitizer) window(value SnapshotRange) (string, bool) {
	if !value.End.After(value.Start) || value.Start.Before(k.now.Add(-48*time.Hour)) || value.End.After(k.now.Add(8*24*time.Hour)) {
		return "", false
	}
	return k.times.span(value.Start, value.End), true
}

func boundedValue(value *int, low, high int) *int {
	if value == nil || *value < low || *value > high {
		return nil
	}
	copied := *value
	return &copied
}

// freshnessReasons are why a snapshot's freshness may not be current. The
// model's policy says what each one means for the owner.
var freshnessReasons = []string{"no_evidence", "evidence_aging", "evidence_stale", "sleep_record_due", "expected_sleep_unrecorded", "no_sources_reporting"}

// rhythm keeps the rhythm's allowlisted states and bounded numbers. An
// unreadable value reads as the least trusting one, and what is happening
// now is said only on current evidence, as Home says it.
func (k snapshotSanitizer) rhythm(rhythm SnapshotRhythm) redactedRhythm {
	out := redactedRhythm{
		Status:              allowedValue(rhythm.Status, "estimated", "empty", "refused", "unavailable"),
		Presence:            allowedValue(rhythm.Presence, "awake", "asleep", "unknown"),
		Freshness:           allowedValue(rhythm.Freshness, "current", "stale", "withheld"),
		FreshnessReason:     allowedValue(rhythm.FreshnessReason, freshnessReasons...),
		LaterEachDayMinutes: boundedValue(rhythm.DriftMinutesPerCycle, -1440, 1440),
		UsualSleepMinutes:   boundedValue(rhythm.TypicalSleepMinutes, 1, 1440),
	}
	if out.Status == "" {
		out.Status = "unavailable"
	}
	if out.Freshness == "" {
		out.Freshness = "withheld"
	}
	if out.Presence == "" || out.Freshness != "current" {
		out.Presence = "unknown"
	}
	if rhythm.SleepOnset != nil {
		out.SleepLikelyBegins, _ = k.window(*rhythm.SleepOnset)
	}
	if rhythm.Wake != nil {
		out.WakingLikely, _ = k.window(*rhythm.Wake)
	}
	return out
}

func (k snapshotSanitizer) timeline(segments []SnapshotSegment) []redactedSegment {
	var out []redactedSegment
	for _, segment := range segments {
		if len(out) == k.limit(maxSnapshotSegments, 6) {
			break
		}
		presence := allowedValue(segment.Presence, "awake", "asleep", "uncertain", "unknown")
		if span, ok := k.window(SnapshotRange{Start: segment.Start, End: segment.End}); ok && presence != "" {
			out = append(out, redactedSegment{Presence: presence, When: span})
		}
	}
	return out
}

// people keeps the hours each person can be reached, by their place in the
// owner's list.
func (k snapshotSanitizer) people(hours []SnapshotReachable, mentioned []string) []redactedPerson {
	var out []redactedPerson
	for _, reachable := range hours {
		if len(out) == k.limit(maxSnapshotReachable, 2) {
			break
		}
		span, ok := k.window(SnapshotRange{Start: reachable.Start, End: reachable.End})
		if !ok || (reachable.Contact != "" && !contactRefPattern.MatchString(reachable.Contact)) {
			continue
		}
		out = append(out, redactedPerson{
			Person: reachable.Contact, CanBeReached: span,
			OwnerLikelyAwake: k.windows(reachable.Reachable), OwnerMayBeAwake: k.windows(reachable.Possible),
			Mentioned: reachable.Contact != "" && slices.Contains(mentioned, reachable.Contact),
		})
	}
	return out
}

// windows states each range that window keeps.
func (k snapshotSanitizer) windows(ranges []SnapshotRange) []string {
	var out []string
	for _, part := range ranges {
		if text, ok := k.window(part); ok {
			out = append(out, text)
		}
	}
	return out
}

// suggestions keeps the suggested times awaiting the owner.
func (k snapshotSanitizer) suggestions(suggestions []SnapshotSuggestion) []redactedSuggestion {
	var out []redactedSuggestion
	for _, suggestion := range suggestions {
		if len(out) == k.limit(maxSnapshotSuggestions, 2) {
			break
		}
		span, ok := k.window(SnapshotRange{Start: suggestion.Start, End: suggestion.End})
		if ok && contextIdentifierPattern.MatchString(suggestion.TaskID) {
			out = append(out, redactedSuggestion{TaskID: suggestion.TaskID, When: span})
		}
	}
	return out
}

// unplaced keeps the tasks no time was found for, by id and reason.
func (k snapshotSanitizer) unplaced(unplaced []SnapshotUnplaced) []redactedUnplaced {
	var out []redactedUnplaced
	for _, item := range unplaced {
		if len(out) == k.limit(maxSnapshotUnplaced, 2) {
			break
		}
		reason := allowedValue(item.Reason, "no_available_interval", "outside_forecast_horizon", "estimate_unavailable", "invalid_constraints", "days_full")
		if reason == "" || !contextIdentifierPattern.MatchString(item.TaskID) {
			continue
		}
		out = append(out, redactedUnplaced{TaskID: item.TaskID, Reason: reason})
	}
	return out
}

func boundedCount(value int) int {
	switch {
	case value < 0:
		return 0
	case value > maxSnapshotCount:
		return maxSnapshotCount
	default:
		return value
	}
}
