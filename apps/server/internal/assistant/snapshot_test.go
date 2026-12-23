package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"non24.app/server/internal/provider"
)

func intPointer(value int) *int { return &value }

// planningSnapshot is the chat view of a synthetic day around fixedNow. Its
// sentences are canaries: none of them may reach a model.
func planningSnapshot() *SnapshotContext {
	at := func(hour, minute int) time.Time { return time.Date(2026, 3, 5, hour, minute, 0, 0, time.UTC) }
	return &SnapshotContext{
		SchemaVersion: "v1", ZoneID: "America/New_York", Now: fixedNow(),
		Rhythm: SnapshotRhythm{
			Status: "estimated", Freshness: "current", Presence: "awake",
			FreshnessExplanation: "CANARY freshness explanation",
			SleepOnset:           &SnapshotRange{Start: at(23, 0), End: at(23, 45)},
			Wake:                 &SnapshotRange{Start: at(23, 45).Add(8 * time.Hour), End: at(23, 45).Add(9 * time.Hour)},
			CycleMinutes:         intPointer(1490), DriftMinutesPerCycle: intPointer(50), TypicalSleepMinutes: intPointer(480),
			FitRating: "medium", FitReasons: []string{"CANARY fit reason"},
		},
		Plans: SnapshotPlans{
			Status:   "available",
			Segments: []SnapshotSegment{{Presence: "awake", Start: at(14, 0), End: at(23, 0)}},
			ReachableHours: []SnapshotReachable{
				{Contact: "contact_01", Start: at(14, 0), End: at(22, 0), Status: "reachable",
					Reachable: []SnapshotRange{{Start: at(14, 0), End: at(22, 0)}}},
				{Contact: "CANARY-not-a-contact", Start: at(15, 0), End: at(16, 0), Status: "unreachable"},
			},
			Commitments: []SnapshotCommitment{
				{Ref: "commitment_01", Start: at(16, 0), End: at(17, 0), Conflict: "none"},
				{Ref: "commitment_02", Start: at(18, 0), End: at(18, 30), Conflict: "none", TaskID: "task_accepted_01"},
				{Ref: "CANARY-not-a-ref", Start: at(19, 0), End: at(19, 30), Conflict: "none"},
			},
			Suggestions: []SnapshotSuggestion{{ProposalID: "proposal_pending_01", TaskID: "task_flexible_01",
				Start: at(20, 0), End: at(20, 30), Confidence: "medium", Reasons: []string{"within_task_bounds"}}},
			Unplaced: []SnapshotUnplaced{{TaskID: "task_unplaced_01", Reason: "no_available_interval"}},
		},
		NeedsYou:      SnapshotNeedsYou{Suggestions: 1, TaskConflicts: 1},
		PrivateFields: "CANARY private fields sentence",
		Disclaimer:    "CANARY disclaimer sentence",
	}
}

func TestAssistantSnapshotReachesTheModelAsEnumsIdsAndCivilTime(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{responses: []provider.Response{{Text: `{"schema_version":"v1","recommended_action":"answer_only","answer":"You are likely awake until about 11 PM."}`}}}
	service := New(fake, st)
	service.now = fixedNow
	planning := planningContext()
	planning.Snapshot = planningSnapshot()
	planning.Tasks[0].NeedsReview = true
	if _, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion, Message: "When should I do the paperwork?", Context: planning,
	}); err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 1 {
		t.Fatalf("provider calls = %d", len(fake.requests))
	}
	captured, err := json.Marshal(fake.requests[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		`"snapshot"`, `"presence":"awake"`, `"freshness":"current"`, `"sleep_likely_begins"`, `"waking_likely"`,
		`"later_each_day_minutes":50`, `"timeline"`, `"people"`, `"person":"contact_01"`,
		`"suggested_time":"Thu Mar 5, 3:00 PM to 3:30 PM"`, `"task_conflicts":1`, `"needs_review":true`, `Thu Mar 5, 6:00 PM to 6:45 PM`,
	} {
		if !bytes.Contains(captured, []byte(required)) {
			t.Fatalf("model context omitted %s: %s", required, captured)
		}
	}
	// How well the forecast fits is no promise about tonight, and a model read
	// it as one.
	for _, unwanted := range []string{"CANARY", "2026-03-05T", "fit_rating", "confidence", "proposal_pending_01"} {
		if bytes.Contains(captured, []byte(unwanted)) {
			t.Fatalf("model context carried %q: %s", unwanted, captured)
		}
	}
}

func TestSnapshotSanitizingDropsWhatAModelMustNotRead(t *testing.T) {
	snapshot := planningSnapshot()
	snapshot.Rhythm.Presence = "CANARY presence"
	snapshot.Rhythm.Status = "CANARY status"
	snapshot.Rhythm.DriftMinutesPerCycle = intPointer(99999)
	snapshot.Plans.Suggestions[0].TaskID = "CANARY task"
	snapshot.Plans.Unplaced[0].Reason = "CANARY reason"
	snapshot.Plans.Segments = append(snapshot.Plans.Segments, SnapshotSegment{
		Presence: "awake", Start: fixedNow().Add(30 * 24 * time.Hour), End: fixedNow().Add(31 * 24 * time.Hour),
	})
	out := sanitizeSnapshot(snapshot, nil, fixedNow(), ownerTimes{zoneID: "America/New_York"}, false)
	encoded, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "CANARY") {
		t.Fatalf("sanitized snapshot kept unreadable text: %s", encoded)
	}
	if out.Rhythm.Presence != "unknown" || out.Rhythm.Status != "unavailable" || out.Rhythm.LaterEachDayMinutes != nil ||
		len(out.Timeline) != 1 || len(out.People) != 1 {
		t.Fatalf("sanitized snapshot = %s", encoded)
	}

	// A desktop from before the list of people names nobody, and its windows
	// still count.
	older := planningSnapshot()
	older.Plans.ReachableHours = older.Plans.ReachableHours[:1]
	older.Plans.ReachableHours[0].Contact = ""
	if got := sanitizeSnapshot(older, nil, fixedNow(), ownerTimes{zoneID: "America/New_York"}, false); len(got.People) != 1 ||
		got.People[0].Person != "" {
		t.Fatalf("a window naming nobody became %+v", got.People)
	}

	// An estimate that is not current states no current state, whatever the
	// snapshot says — as Home's lead does.
	for _, freshness := range []string{"stale", "withheld"} {
		untrusted := planningSnapshot()
		untrusted.Rhythm.Freshness = freshness
		if got := sanitizeSnapshot(untrusted, nil, fixedNow(), ownerTimes{zoneID: "America/New_York"}, false); got.Rhythm.Presence != "unknown" {
			t.Fatalf("%s estimate kept presence %q", freshness, got.Rhythm.Presence)
		}
	}
	if sanitizeSnapshot(nil, nil, fixedNow(), ownerTimes{zoneID: "UTC"}, false) != nil {
		t.Fatal("no snapshot became one")
	}
	compact := sanitizeSnapshot(planningSnapshot(), nil, fixedNow(), ownerTimes{zoneID: "America/New_York"}, true)
	if len(compact.People) > 2 {
		t.Fatalf("compact snapshot kept too much: %+v", compact)
	}
}

// The model reads why freshness is not current only as a reason code, so its
// policy says what each code means. Told to call every one of them "records
// getting old", a ChatGPT model said so of a history with nothing in it.
func TestTheModelIsToldWhatEachFreshnessReasonMeans(t *testing.T) {
	snapshot := planningSnapshot()
	snapshot.Rhythm.Freshness, snapshot.Rhythm.FreshnessReason = "withheld", "no_evidence"
	planning := planningContext()
	planning.Snapshot = snapshot
	encoded, err := buildRedactedContext(planning, false)
	if err != nil {
		t.Fatal(err)
	}
	var sent struct {
		Policy   []string `json:"policy"`
		Snapshot struct {
			Rhythm struct {
				FreshnessReason string `json:"freshness_reason"`
			} `json:"rhythm"`
		} `json:"snapshot"`
	}
	if err := json.Unmarshal(encoded, &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Snapshot.Rhythm.FreshnessReason != "no_evidence" {
		t.Fatalf("the model was sent reason %q", sent.Snapshot.Rhythm.FreshnessReason)
	}
	policy := strings.Join(sent.Policy, " ")
	for _, reason := range freshnessReasons {
		if !strings.Contains(policy, reason+":") && !strings.Contains(policy, reason+" or ") {
			t.Errorf("the policy does not say what %s means: %s", reason, policy)
		}
	}
	if !strings.Contains(policy, "no_evidence: no sleep is recorded yet") {
		t.Errorf("an empty history is not described as one: %s", policy)
	}
}

// The chat view has no sleep, task, medication, marker or sync section, so the
// server's strict decoding refuses a request that carries one before anything
// reaches a model.
func TestAChatSnapshotCannotCarryHealthOrSleepSections(t *testing.T) {
	for _, section := range []string{
		`"sleep":{"nights_on_record":3,"going_to_sleep_marked":false}`,
		`"medication":{"status":"ready","count":0,"truncated":false,"items":[]}`,
		`"markers":{"status":"ready","count":0,"truncated":false,"items":[]}`,
		`"tasks":{"count":0,"truncated":false,"items":[]}`,
		`"sync":{"enabled":false,"status":"off","pending_uploads":0,"pending_erasures":0,"waiting_records":0}`,
	} {
		body := `{"schema_version":"v1","message":"hi","context":{"zone_id":"UTC","now":"2026-03-05T12:00:00Z","snapshot":{` +
			`"schema_version":"v1","zone_id":"UTC","now":"2026-03-05T12:00:00Z",` + section + `}}}`
		decoder := json.NewDecoder(strings.NewReader(body))
		decoder.DisallowUnknownFields()
		var request MessageRequest
		if err := decoder.Decode(&request); err == nil {
			t.Fatalf("a chat snapshot carrying %s was accepted", section)
		}
	}
}

// The snapshot stops after three days. What runs up to its end was cut there, and
// a model took the cut for someone's closing time.
func TestAStretchCutByTheSnapshotsEndIsOpen(t *testing.T) {
	planning := planningContext()
	planning.Snapshot = planningSnapshot()
	end := planning.Snapshot.Plans.ReachableHours[0].End
	planning.Snapshot.Plans.Horizon = &SnapshotRange{Start: planning.Now, End: end}
	told, err := buildRedactedContext(planning, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"can_be_reached":"Thu Mar 5, 9:00 AM to 5:00 PM or later"`, `"when":"Thu Mar 5, 9:00 AM to 6:00 PM"`} {
		if !bytes.Contains(told, []byte(want)) {
			t.Errorf("the model was not told %s: %s", want, told)
		}
	}
}

// All there is to know of a task is in one place. With its time in another list,
// by its id, a model said that a task in the calendar had none.
func TestATaskSaysWhereItStands(t *testing.T) {
	planning := planningContext()
	planning.Snapshot = planningSnapshot()
	at := func(hour int) time.Time { return time.Date(2026, 3, 9, hour, 0, 0, 0, time.UTC) }
	planning.Tasks = nil
	for _, id := range []string{"task_planned", "task_flexible_01", "task_unplaced_01", "task_odd_reason", "task_plain"} {
		planning.Tasks = append(planning.Tasks, TaskContext{TaskID: id, DurationMinutes: 30})
	}
	// An accepted time days past the snapshot's three is still its task's.
	planning.FixedEvents = []FixedEventContext{{EventID: "event_001", TaskID: "task_planned", StartAt: at(20), EndAt: at(21), ZoneID: "America/New_York"}, {EventID: "event_002", StartAt: at(22), EndAt: at(23)}}
	planning.Snapshot.Plans.Unplaced = append(planning.Snapshot.Plans.Unplaced, SnapshotUnplaced{TaskID: "task_odd_reason", Reason: "CANARY"})
	encoded, err := buildRedactedContext(planning, false)
	if err != nil {
		t.Fatal(err)
	}
	var told struct {
		Tasks  []redactedTask  `json:"tasks"`
		Events []redactedEvent `json:"events"`
	}
	if err := json.Unmarshal(encoded, &told); err != nil {
		t.Fatal(err)
	}
	for index, want := range []redactedTask{
		{TaskID: "task_planned", TakesMinutes: 30, Planned: "Mon Mar 9, 4:00 PM to 5:00 PM EDT"},
		{TaskID: "task_flexible_01", TakesMinutes: 30, Suggested: "Thu Mar 5, 3:00 PM to 3:30 PM"},
		{TaskID: "task_unplaced_01", TakesMinutes: 30, NoTimeBecause: "no_available_interval"},
		{TaskID: "task_odd_reason", TakesMinutes: 30},
		{TaskID: "task_plain", TakesMinutes: 30},
	} {
		if told.Tasks[index] != want {
			t.Errorf("told %+v, want %+v", told.Tasks[index], want)
		}
	}
	if len(told.Events) != 2 || told.Events[0].TimeOfTask != "task_planned" || told.Events[1].TimeOfTask != "" {
		t.Errorf("events %+v", told.Events)
	}
}
