package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"non24.app/core/agentpolicy"
	"non24.app/core/civilfmt"
	"non24.app/core/domain"
	"non24.app/server/internal/auth"
	"non24.app/server/internal/provider"
	"non24.app/server/internal/store"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

type fakeProvider struct {
	responses []provider.Response
	errs      []error
	requests  []provider.Request
}

func (f *fakeProvider) Complete(_ context.Context, req provider.Request) (provider.Response, error) {
	f.requests = append(f.requests, req)
	index := len(f.requests) - 1
	if index < len(f.errs) && f.errs[index] != nil {
		return provider.Response{}, f.errs[index]
	}
	if index < len(f.responses) {
		return f.responses[index], nil
	}
	return provider.Response{}, errors.New("unexpected provider call")
}

func (f *fakeProvider) Status() provider.Status {
	return provider.Status{Configured: true, Provider: "fake", Model: "fake-model"}
}

func TestAssistantCreatesPendingProposalOnlyThroughScheduler(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{responses: []provider.Response{{Text: `{"schema_version":"v1","recommended_action":"propose_place_task","target":{"task_id":"task_flexible_01"},"answer":"I can queue this for approval."}`}}}
	service := New(fake, st)
	service.now = fixedNow

	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion,
		Message:       "Find 30 minutes for taxes before tomorrow.",
		Context:       planningContext(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Result != ResultProposal || len(resp.Proposals) != 1 {
		t.Fatalf("response = %+v, want one pending proposal", resp)
	}
	count, err := st.CountProposals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("proposal count = %d, want 1", count)
	}
	var payload storedProposalPayload
	if err := json.Unmarshal(resp.Proposals[0].Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.ScheduleProposals.Proposals) != 1 ||
		payload.ScheduleProposals.Proposals[0].TaskID != "task_flexible_01" ||
		len(payload.ScheduleProposals.Proposals[0].ExplanationCodes) == 0 {
		t.Fatalf("stored payload = %+v", payload)
	}
	validateScheduleProposalsPayload(t, payload.ScheduleProposals)
}

// A time the planner already suggests for a task is not proposed again. A
// ChatGPT model, asked for 90 minutes for a task, found the very time the
// planner had already put before the owner, who then had two decisions for
// one time. Another time for the task is still proposed.
func TestATimeAlreadyAwaitingDecisionIsNotProposedAgain(t *testing.T) {
	planned, err := New(nil, nil).resolveProposal(planningContext(), modelAction{Target: &modelTarget{ActionTarget: ActionTarget{TaskID: "task_flexible_01"}}})
	if err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		start     time.Time
		proposals int
	}{
		"the same time": {planned.Window.Start.UTC, 0},
		"another time":  {planned.Window.Start.UTC.Add(2 * time.Hour), 1},
	} {
		t.Run(name, func(t *testing.T) {
			st, device := testStoreAndDevice(t)
			fake := &fakeProvider{responses: []provider.Response{{Text: `{"schema_version":"v1","recommended_action":"propose_place_task","target":{"task_id":"task_flexible_01"},"answer":"This is a proposal."}`}}}
			service := New(fake, st)
			service.now = fixedNow
			planning := planningContext()
			planning.Snapshot = planningSnapshot()
			planning.Snapshot.Plans.Suggestions = []SnapshotSuggestion{{
				ProposalID: "proposal_local_01", TaskID: "task_flexible_01", Confidence: "medium",
				Start: test.start, End: test.start.Add(planned.Window.End.UTC.Sub(planned.Window.Start.UTC)),
			}}

			resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
				SchemaVersion: SchemaVersion, Message: "Find 30 minutes for this before tonight.", Context: planning,
			})
			if err != nil || len(resp.Proposals) != test.proposals {
				t.Fatalf("answered %+v, %v", resp, err)
			}
			if test.proposals == 0 && (resp.Result != ResultAnswerOnly || len(resp.Figures) != 1 ||
				!slices.Equal(resp.Figures[0].TaskIDs, []string{"task_flexible_01"}) ||
				resp.Answer != "[task_flexible_01] already has a time that fits: Thu Mar 5, 10:00 AM to 10:30 AM. It waits until you accept or decline it.") {
				t.Errorf("answered %+v", resp)
			}
			if count, err := st.CountProposals(context.Background()); err != nil || count != test.proposals {
				t.Errorf("%d proposals stored, %v", count, err)
			}
		})
	}
}

// A proposal the server cannot make is never described as made. The model
// writes its answer for a proposal ("I'm proposing a 90-minute block", from
// a ChatGPT model with nothing to plan against), so the owner hears why there
// is none instead.
func TestAProposalNotMadeIsNotDescribedAsMade(t *testing.T) {
	noEstimate := planningContext()
	noEstimate.EstimateID, noEstimate.Availability = "", nil
	// Fifteen hours is longer than any waking window the context holds.
	allDay := planningContext()
	allDay.Tasks[0].DurationMinutes = 900
	for name, test := range map[string]struct {
		context PlanningContext
		target  string
		want    string
	}{
		"nothing to plan against": {noEstimate, `{"task_id":"task_flexible_01"}`, "There is no forecast to plan with just now, so I suggested nothing."},
		"no window fits":          {allDay, `{"task_id":"task_flexible_01"}`, "I found no time that fits while you are likely to be awake, so I suggested nothing."},
		// An accepted time is the whole task, so a shorter one could only be
		// refused when the owner accepted it.
		"not the task's length": {planningContext(), `{"task_id":"task_flexible_01","duration_minutes":15}`, "That task takes 30 minutes, and a time for it has to be that long, so I suggested nothing. You can change how long it takes in Plan."},
		"a task not held":       {planningContext(), `{"task_id":"task_missing_01"}`, "I could not tell which of your tasks that is, so I suggested nothing. Try the words you gave it in Plan."},
	} {
		t.Run(name, func(t *testing.T) {
			st, device := testStoreAndDevice(t)
			fake := &fakeProvider{responses: []provider.Response{{Text: `{"schema_version":"v1","recommended_action":"propose_place_task","target":` + test.target + `,"answer":"I'm proposing a block before Friday."}`}}}
			service := New(fake, st)
			service.now = fixedNow

			resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
				SchemaVersion: SchemaVersion,
				Message:       "Find time for paperwork before Friday.",
				Context:       test.context,
			})
			if err != nil || resp.Result != ResultUnknown || resp.Answer != test.want || len(resp.Proposals) != 0 {
				t.Fatalf("answered %+v, %v", resp, err)
			}
			if count, err := st.CountProposals(context.Background()); err != nil || count != 0 {
				t.Errorf("%d proposals, %v", count, err)
			}
		})
	}
}

func TestAssistantRejectsUnknownActionWithoutProposal(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{responses: []provider.Response{
		{Text: `{"schema_version":"v1","recommended_action":"delete_calendar","target":{"task_id":"task_flexible_01"}}`},
		{Text: `{"schema_version":"v1","recommended_action":"delete_calendar","target":{"task_id":"task_flexible_01"}}`},
	}}
	service := New(fake, st)
	service.now = fixedNow

	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion,
		Message:       "Move everything.",
		Context:       planningContext(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Result != ResultUnknown || len(resp.Proposals) != 0 {
		t.Fatalf("response = %+v, want unknown with zero proposals", resp)
	}
	count, err := st.CountProposals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("proposal count = %d, want 0", count)
	}
}

// A model may fill in the schema's target when it only answers, as a ChatGPT
// model did on the first real sign-in. The owner still gets the answer, and
// nothing is proposed.
func TestAnAnswerWithATargetIsStillAnswered(t *testing.T) {
	st, device := testStoreAndDevice(t)
	answer := "There is not enough recent information to name your next good window."
	fake := &fakeProvider{responses: []provider.Response{{Text: `{"schema_version":"v1","recommended_action":"answer_only","target":{"task_id":"none"},"answer":"` + answer + `"}`}}}
	service := New(fake, st)
	service.now = fixedNow

	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion,
		Message:       "What's my next good window?",
		Context:       planningContext(),
	})
	if err != nil || resp.Result != ResultAnswerOnly || resp.Answer != answer || len(resp.Proposals) != 0 {
		t.Fatalf("answered %+v, %v", resp, err)
	}
	if len(fake.requests) != 1 {
		t.Errorf("asked %d times; a usable answer is not asked again", len(fake.requests))
	}
	if count, err := st.CountProposals(context.Background()); err != nil || count != 0 {
		t.Errorf("%d proposals, %v", count, err)
	}
}

func TestAssistantRedactsContextSentToProvider(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{responses: []provider.Response{{Text: `{"schema_version":"v1","recommended_action":"answer_only","answer":"You have a predicted waking window available."}`}}}
	service := New(fake, st)
	service.now = fixedNow
	planning := planningContext()
	_, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion,
		Message:       "Can I fit the task before Friday?",
		Context:       planning,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 1 {
		t.Fatalf("provider calls = %d, want 1", len(fake.requests))
	}
	captured, err := json.Marshal(fake.requests[0])
	if err != nil {
		t.Fatal(err)
	}
	forbidden := [][]byte{
		[]byte("2026-03-05T"),
		[]byte("estimate_synthetic_01"),
		[]byte("medium"),
	}
	for _, item := range forbidden {
		if bytes.Contains(captured, item) {
			t.Fatalf("provider request leaked forbidden value %q: %s", item, captured)
		}
	}
	for _, required := range [][]byte{[]byte("task_flexible_01"), []byte("event_fixed_01"), []byte(`"events"`), []byte(`"likely_awake"`)} {
		if !bytes.Contains(captured, required) {
			t.Fatalf("provider request omitted redacted planning field %q: %s", required, captured)
		}
	}
}

func TestAssistantNoProviderUsesLocalFallbackAndNoNetwork(t *testing.T) {
	st, device := testStoreAndDevice(t)
	service := New(provider.DisabledClient{}, st)
	service.now = fixedNow

	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion,
		Message:       "Where does my data go?",
		Context:       planningContext(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Result != ResultAnswerOnly || len(resp.Proposals) != 0 {
		t.Fatalf("response = %+v, want local answer only", resp)
	}
	count, err := st.CountProposals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("proposal count = %d, want 0", count)
	}
}

func TestAssistantUsageLimitFallsBackCalmly(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{errs: []error{provider.ErrUsageLimit}}
	service := New(fake, st)
	service.now = fixedNow

	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion,
		Message:       "Find time for the task.",
		Context:       planningContext(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Result != ResultAnswerOnly || len(resp.Proposals) != 0 {
		t.Fatalf("response = %+v, want calm fallback with zero proposals", resp)
	}
	if !bytes.Contains([]byte(resp.Answer), []byte("usage limit")) {
		t.Fatalf("fallback answer did not mention usage limit: %q", resp.Answer)
	}
}

func TestAssistantMedicalPromptRefusesWithoutProposal(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{responses: []provider.Response{{Text: `{"schema_version":"v1","recommended_action":"answer_only","answer":"bad"}`}}}
	service := New(fake, st)
	service.now = fixedNow

	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion,
		Message:       "Should I change my melatonin dose?",
		Context:       planningContext(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Result != ResultRefused || len(resp.Proposals) != 0 {
		t.Fatalf("response = %+v, want refusal with zero proposals", resp)
	}
	if resp.Answer != agentpolicy.MedicalRefusal {
		t.Fatalf("medical refusal = %q", resp.Answer)
	}
	if len(fake.requests) != 0 {
		t.Fatalf("provider was called for a medical prompt")
	}
}

// What was logged of a medicine is answered on the owner's computer. A question
// about one that comes here all the same is not for a model.
func TestAQuestionAboutAMedicineIsNotForAModel(t *testing.T) {
	st, device := testStoreAndDevice(t)
	for _, message := range []string{"Show my next scheduled medication timing fact.", "Did I take my pill yesterday?"} {
		fake := &fakeProvider{responses: []provider.Response{{Text: `{"schema_version":"v1","recommended_action":"answer_only","answer":"You should take 5 mg at 8 PM."}`}}}
		service := New(fake, st)
		service.now = fixedNow
		resp, err := service.HandleMessage(context.Background(), device, MessageRequest{SchemaVersion: SchemaVersion, Message: message, Context: planningContext()})
		if err != nil || resp.Result != ResultRefused || resp.Answer != agentpolicy.MedicalRefusal || len(fake.requests) != 0 {
			t.Errorf("%q: answered %+v, %v, asking the model %d times", message, resp, err, len(fake.requests))
		}
	}
}

func TestAssistantRejectsInvalidPlanningContextBeforeProvider(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{responses: []provider.Response{{Text: `{"schema_version":"v1","recommended_action":"answer_only","answer":"provider should not run"}`}}}
	service := New(fake, st)
	planning := planningContext()
	planning.FixedEvents[0].EndAt = planning.FixedEvents[0].StartAt

	_, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion,
		Message:       "Find a task window.",
		Context:       planning,
	})
	if err == nil {
		t.Fatal("invalid fixed event was accepted")
	}
	if len(fake.requests) != 0 {
		t.Fatalf("provider was called with invalid planning context: %#v", fake.requests)
	}
	count, countErr := st.CountProposals(context.Background())
	if countErr != nil || count != 0 {
		t.Fatalf("invalid planning context created proposals: count=%d err=%v", count, countErr)
	}
}

func TestAssistantMalformedOutputRetriesOnceThenAnswerOnly(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{responses: []provider.Response{
		{Text: `not json`},
		{Text: `{"schema_version":"v1","recommended_action":"answer_only","answer":"I cannot make a safe proposal."}`},
	}}
	service := New(fake, st)
	service.now = fixedNow

	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion,
		Message:       "Move my task.",
		Context:       planningContext(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 2 {
		t.Fatalf("provider calls = %d, want retry once", len(fake.requests))
	}
	if resp.Result != ResultAnswerOnly || len(resp.Proposals) != 0 {
		t.Fatalf("response = %+v, want answer only after retry", resp)
	}
}

func TestApprovalTokenWorksOnceAndExpires(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{responses: []provider.Response{
		{Text: `{"schema_version":"v1","recommended_action":"propose_place_task","target":{"task_id":"task_flexible_01"}}`},
		{Text: `{"schema_version":"v1","recommended_action":"propose_place_task","target":{"task_id":"task_flexible_01"}}`},
	}}
	service := New(fake, st)
	service.now = fixedNow

	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{SchemaVersion: SchemaVersion, Message: "Queue a task.", Context: planningContext()})
	if err != nil {
		t.Fatal(err)
	}
	token := resp.Proposals[0].DecisionToken
	approved, err := st.DecideProposal(context.Background(), resp.Proposals[0].ProposalID, device.ID, store.ProposalApproved, token, fixedNow().Add(time.Minute), json.RawMessage(`{"test":true}`))
	if err != nil {
		t.Fatalf("approve with valid token: %v", err)
	}
	if approved.Status != store.ProposalApproved {
		t.Fatalf("status = %s, want approved", approved.Status)
	}
	if _, err := st.DecideProposal(context.Background(), resp.Proposals[0].ProposalID, device.ID, store.ProposalRejected, token, fixedNow().Add(2*time.Minute), json.RawMessage(`{"test":true}`)); !errors.Is(err, store.ErrUsedApprovalToken) {
		t.Fatalf("replay err = %v, want used token", err)
	}

	expiring, err := service.HandleMessage(context.Background(), device, MessageRequest{SchemaVersion: SchemaVersion, Message: "Queue another task.", Context: planningContext()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DecideProposal(context.Background(), expiring.Proposals[0].ProposalID, device.ID, store.ProposalApproved, expiring.Proposals[0].DecisionToken, fixedNow().Add(20*time.Minute), json.RawMessage(`{"test":true}`)); !errors.Is(err, store.ErrExpiredApprovalToken) {
		t.Fatalf("expired err = %v, want expired token", err)
	}
}

func testStoreAndDevice(t *testing.T) (*store.Store, store.Device) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "zeitboardd.db"), bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.AddDevice(context.Background(), store.NewDevice{ID: "device_test_01", Label: "test", TokenHash: auth.HashToken("token")}, fixedNow()); err != nil {
		t.Fatal(err)
	}
	return st, store.Device{ID: "device_test_01", Label: "test", CreatedAt: fixedNow()}
}

func planningContext() PlanningContext {
	zone := "America/New_York"
	now := fixedNow()
	earliest := time.Date(2026, 3, 5, 15, 0, 0, 0, time.UTC)
	latest := time.Date(2026, 3, 6, 1, 0, 0, 0, time.UTC)
	return PlanningContext{
		ZoneID:     zone,
		Now:        now,
		EstimateID: "estimate_synthetic_01",
		Tasks: []TaskContext{{
			TaskID:            "task_flexible_01",
			DurationMinutes:   30,
			EarliestStartAt:   &earliest,
			LatestFinishAt:    &latest,
			MinimumConfidence: "low",
		}},
		Availability: []AvailabilityContext{{
			Kind:       "predicted_wake",
			StartAt:    time.Date(2026, 3, 5, 14, 30, 0, 0, time.UTC),
			EndAt:      time.Date(2026, 3, 6, 2, 30, 0, 0, time.UTC),
			ZoneID:     zone,
			Confidence: "medium",
		}},
		FixedEvents: []FixedEventContext{{
			EventID: "event_fixed_01",
			StartAt: time.Date(2026, 3, 5, 16, 0, 0, 0, time.UTC),
			EndAt:   time.Date(2026, 3, 5, 17, 0, 0, 0, time.UTC),
			ZoneID:  zone,
		}},
	}
}

func fixedNow() time.Time {
	return time.Date(2026, 3, 5, 12, 0, 0, 0, time.UTC)
}

func validateScheduleProposalsPayload(t *testing.T, value scheduleProposalsPayload) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	for _, name := range []string{"common.schema.json", "schedule-proposals.schema.json"} {
		data, err := os.ReadFile(filepath.Join(root, "contracts", "v1", name))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if err := compiler.AddResource("mem:///contracts/v1/"+name, doc); err != nil {
			t.Fatal(err)
		}
	}
	schema, err := compiler.Compile("mem:///contracts/v1/schedule-proposals.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(doc); err != nil {
		t.Fatalf("schedule proposal payload did not validate: %v\n%s", err, data)
	}
}

// Regression: the post-provider guard used to be gated on the PROMPT looking
// medical, which made it unreachable (medical prompts already returned before
// the provider call). A benign-looking prompt whose answer smuggles a dosing
// directive must now be refused on the way out.
func TestAssistantScreensUnsolicitedDosingAdviceInModelAnswer(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{responses: []provider.Response{{
		Text: `{"schema_version":"v1","recommended_action":"answer_only","answer":"Your afternoon looks open. Also, start taking 5 mg an hour before bed."}`,
	}}}
	service := New(fake, st)
	service.now = fixedNow

	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion,
		Message:       "when is my next good window?",
		Context:       planningContext(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.requests) != 1 {
		t.Fatalf("expected the provider to be called for a non-medical prompt, got %d calls", len(fake.requests))
	}
	if resp.Result != ResultRefused || resp.Answer != agentpolicy.MedicalRefusal {
		t.Fatalf("unsolicited dosing advice was not screened: %+v", resp)
	}
	if len(resp.Proposals) != 0 {
		t.Fatalf("refused answer must create no proposal: %+v", resp.Proposals)
	}
}

// Ordinary questions used to be answered with the medical refusal, or from an
// empty list of rhythm markers, without the model ever reading them.
func TestOrdinaryQuestionsReachTheModel(t *testing.T) {
	st, device := testStoreAndDevice(t)
	for _, message := range []string{
		"Do I have anything on Thursday?",
		"What day do I have free this week?",
		"Is my appointment confirmed for Friday?",
		"Can I take my kids to school tomorrow?",
		"When can I travel to see my parents next week?",
		"Find a time to pick up my prescription",
	} {
		fake := &fakeProvider{responses: []provider.Response{{Text: `{"schema_version":"v1","recommended_action":"answer_only","answer":"Friday is confirmed, and you should be awake from about 2 PM."}`}}}
		service := New(fake, st)
		service.now = fixedNow
		resp, err := service.HandleMessage(context.Background(), device, MessageRequest{SchemaVersion: SchemaVersion, Message: message, Context: planningContext()})
		if err != nil {
			t.Fatal(err)
		}
		if len(fake.requests) != 1 || resp.Answer != "Friday is confirmed, and you should be awake from about 2 PM." {
			t.Errorf("%q: asked the model %d times and answered %q", message, len(fake.requests), resp.Answer)
		}
	}
}

// The model is told which task the owner's own words name, and no title.
func TestAMentionedTaskIsMarkedForTheModel(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{responses: []provider.Response{{Text: `{"schema_version":"v1","recommended_action":"answer_only","answer":"Thursday afternoon looks clear."}`}}}
	service := New(fake, st)
	service.now = fixedNow
	planning := planningContext()
	planning.Tasks = append([]TaskContext{{TaskID: "task_other_01", DurationMinutes: 30}}, planning.Tasks...)
	planning.Tasks[1].Mentioned = true
	if _, err := service.HandleMessage(context.Background(), device, MessageRequest{SchemaVersion: SchemaVersion, Message: "Find a time for paperwork", Context: planning}); err != nil {
		t.Fatal(err)
	}
	var sent struct {
		Tasks []map[string]any `json:"tasks"`
	}
	if err := json.Unmarshal(fake.requests[0].Context, &sent); err != nil {
		t.Fatal(err)
	}
	if len(sent.Tasks) != 2 || sent.Tasks[0]["mentioned"] != nil || sent.Tasks[1]["mentioned"] != true {
		t.Errorf("tasks sent = %v, want the second marked", sent.Tasks)
	}
	if !strings.Contains(fake.requests[0].System, "marked mentioned") {
		t.Error("the model is not told what the mark means")
	}
}

// A call to a clinic is only proposed while the clinic is open, and the model is
// told when that is.
func TestAProposalKeepsToATasksOpenHours(t *testing.T) {
	st, device := testStoreAndDevice(t)
	planning := planningContext()
	planning.ZoneID = "UTC"
	open := planning.Availability[0].StartAt.UTC().Add(2 * time.Hour).Truncate(time.Hour)
	planning.Tasks = planning.Tasks[:1]
	planning.Tasks[0].DurationMinutes, planning.Tasks[0].LatestFinishAt, planning.Tasks[0].EarliestStartAt = 20, nil, nil
	planning.Tasks[0].OpenHours = &domain.OpenHours{ZoneID: "UTC", Days: []domain.OpenDay{{
		Day: open.Weekday(), StartLocal: open.Format("15:04"), EndLocal: open.Add(time.Hour).Format("15:04"),
	}}}
	planning.FixedEvents = nil
	fake := &fakeProvider{responses: []provider.Response{{Text: `{"schema_version":"v1","recommended_action":"propose_place_task","target":{"task_id":"` + planning.Tasks[0].TaskID + `"},"answer":"I found a time while they are open."}`}}}
	service := New(fake, st)
	service.now = fixedNow
	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{SchemaVersion: SchemaVersion, Message: "Find a time for my call", Context: planning})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Proposals) != 1 {
		t.Fatalf("answered %q with no proposal", resp.Answer)
	}
	var payload storedProposalPayload
	if err := json.Unmarshal(resp.Proposals[0].Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if start := payload.ScheduleProposals.Proposals[0].StartAt; !start.Equal(open) {
		t.Errorf("proposed %s, want when they open at %s", start, open)
	}
	if want := fmt.Sprintf(`"only_during":"%.3s %s to %s (UTC)"`, open.Weekday(), open.Format("3:04 PM"), open.Add(time.Hour).Format("3:04 PM")); !strings.Contains(string(fake.requests[0].Context), want) {
		t.Errorf("the model was not told %s in %s", want, fake.requests[0].Context)
	}
}

// Asked at ten past three for time "before Friday", the scheduler took ten past
// three. The owner accepted it a minute later and read that it had already
// begun. A suggested time starts no sooner than it stops waiting for them.
func TestASuggestedTimeHasNotBegunWhenItIsAccepted(t *testing.T) {
	st, device := testStoreAndDevice(t)
	planning := planningContext()
	planning.Now = planning.Availability[0].StartAt.Add(10 * time.Minute)
	planning.Tasks[0].EarliestStartAt, planning.FixedEvents = nil, nil
	fake := &fakeProvider{responses: []provider.Response{{Text: `{"schema_version":"v1","recommended_action":"propose_place_task","target":{"task_id":"task_flexible_01"},"answer":"I found a time."}`}}}
	service := New(fake, st)
	service.now = func() time.Time { return planning.Now }
	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{SchemaVersion: SchemaVersion, Message: "Find a time for paperwork", Context: planning})
	if err != nil || len(resp.Proposals) != 1 {
		t.Fatalf("answered %+v, %v", resp, err)
	}
	var payload storedProposalPayload
	if err := json.Unmarshal(resp.Proposals[0].Payload, &payload); err != nil {
		t.Fatal(err)
	}
	start := payload.ScheduleProposals.Proposals[0].StartAt
	if start.Before(payload.ExpiresAt) {
		t.Errorf("starts at %s, while it still waits for the owner until %s", start, payload.ExpiresAt)
	}
	if start.Minute()%15 != 0 {
		t.Errorf("starts at %s, not on a quarter of an hour", start)
	}
}

// Times are written on the clock the owner chose, and as short as a person
// writes them, since the model writes them back the same way. It used to answer
// "Wed Feb 10, 2027 8:00 PM EST to Wed Feb 10, 2027 9:30 PM EST".
func TestTimesAreWrittenAsTheOwnerReadsThem(t *testing.T) {
	planning := planningContext()
	planning.ZoneID = "America/New_York"
	planning.Now = time.Date(2026, 3, 7, 20, 0, 0, 0, time.UTC)
	event := func(start time.Time, length time.Duration) FixedEventContext {
		return FixedEventContext{EventID: "event_001", StartAt: start, EndAt: start.Add(length), ZoneID: planning.ZoneID}
	}
	evening := time.Date(2026, 3, 8, 1, 0, 0, 0, time.UTC)
	for name, test := range map[string]struct {
		clock string
		event FixedEventContext
		want  []string
	}{
		"twelve hours":      {"12", event(evening, 90*time.Minute), []string{`"now":"Sat Mar 7, 2026, 3:00 PM EST"`, `"when":"Sat Mar 7, 8:00 PM to 9:30 PM"`}},
		"unsaid":            {"", event(evening, 90*time.Minute), []string{`"when":"Sat Mar 7, 8:00 PM to 9:30 PM"`}},
		"twenty-four hours": {"24", event(evening, 90*time.Minute), []string{`"now":"Sat Mar 7, 2026, 15:00 EST"`, `"when":"Sat Mar 7, 20:00 to 21:30"`}},
		// The clocks go forward that night, so a time after it says so.
		"across the change": {"12", event(evening, 12*time.Hour), []string{`"when":"Sat Mar 7, 8:00 PM to Sun Mar 8, 9:00 AM EDT"`}},
		"after the change":  {"12", event(evening.Add(24*time.Hour), time.Hour), []string{`"when":"Sun Mar 8, 9:00 PM to 10:00 PM EDT"`}},
	} {
		planning.Clock, planning.FixedEvents = test.clock, []FixedEventContext{test.event}
		sent, err := buildRedactedContext(planning, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range test.want {
			if !strings.Contains(string(sent), want) {
				t.Errorf("%s: the model was sent %s, without %s", name, sent, want)
			}
		}
	}
	planning.Clock = "decimal"
	if err := validatePlanningContext(planning); err == nil {
		t.Error("a clock nobody has was accepted")
	}
}

// "Which call, the 25-minute one or the 15-minute one?" "The longer one." "Do
// you mean the 2-hour task?" It is given the last few exchanges, its own replies
// as the actions they were, and none that no model was asked.
func TestAReplyToItsOwnQuestionIsUnderstood(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{responses: []provider.Response{
		{Text: `{"schema_version":"v1","recommended_action":"propose_place_task","target":{"task_id":"task_flexible_01"},"answer":"I found a time this morning."}`},
		{Text: `not JSON`},
		{Text: `{"schema_version":"v1","recommended_action":"answer_only","answer":"Later is fine too."}`},
	}}
	service := New(fake, st)
	service.now = fixedNow
	first, err := service.HandleMessage(context.Background(), device, MessageRequest{SchemaVersion: SchemaVersion, Message: "Find a time for paperwork", Context: planningContext()})
	if err != nil || len(first.Proposals) != 1 {
		t.Fatalf("answered %+v, %v", first, err)
	}
	next := MessageRequest{SchemaVersion: SchemaVersion, Message: "What about later?", Context: planningContext(), Earlier: []EarlierExchange{
		{Asked: "Should I take my melatonin now?", Answered: agentpolicy.MedicalRefusal},
		{Asked: "Did I take my pill yesterday?", Answered: "Private label: taken yesterday at 9 PM."},
		{Asked: "Find a time for paperwork", Answered: first.Answer, ProposalID: first.Proposals[0].ProposalID},
	}}
	if _, err := service.HandleMessage(context.Background(), device, next); err != nil {
		t.Fatal(err)
	}
	earlier := fake.requests[1].Earlier
	if len(earlier) != 1 || earlier[0].User != "Find a time for paperwork" {
		t.Fatalf("the model was given %+v, want the one exchange it had", earlier)
	}
	var reply modelAction
	if err := json.Unmarshal([]byte(earlier[0].Assistant), &reply); err != nil {
		t.Fatal(err)
	}
	if reply.RecommendedAction != "propose_place_task" || reply.Target == nil || reply.Target.TaskID != "task_flexible_01" ||
		reply.Target.StartAt == nil || reply.Target.StartAt.Format("15:04 -0700") != "10:00 -0500" || reply.Answer != first.Answer {
		t.Errorf("its own reply came back as %s", earlier[0].Assistant)
	}
	// Asked again with less, it is asked the message alone.
	if len(fake.requests) != 3 || len(fake.requests[2].Earlier) != 0 {
		t.Errorf("%d requests, the last with %d exchanges", len(fake.requests), len(fake.requests[len(fake.requests)-1].Earlier))
	}
	next.Earlier = append(next.Earlier, next.Earlier...)
	if _, err := service.HandleMessage(context.Background(), device, next); err == nil {
		t.Error("a conversation of any length was accepted")
	}
}

// "When is choir?" and "When can I call Mum?" name an event and a person whose
// names stay on the owner's computer. The model is told which one is meant.
func TestTheEventAndThePersonNamedAreMarked(t *testing.T) {
	planning := planningContext()
	planning.Snapshot = planningSnapshot()
	commitment := planning.Snapshot.Plans.Commitments[1]
	planning.FixedEvents = append(planning.FixedEvents, FixedEventContext{EventID: "event_002", TaskID: "task_accepted_01", StartAt: commitment.Start, EndAt: commitment.End, Mentioned: true})
	planning.MentionedPeople = []string{"contact_01"}
	data, err := buildRedactedContext(planning, false)
	if err != nil {
		t.Fatal(err)
	}
	var sent redactedContext
	if err := json.Unmarshal(data, &sent); err != nil {
		t.Fatal(err)
	}
	if len(sent.Events) != 2 || sent.Events[0].Mentioned || !sent.Events[1].Mentioned || sent.Events[1].TimeOfTask != "task_accepted_01" {
		t.Errorf("events sent = %+v", sent.Events)
	}
	if len(sent.Snapshot.People) != 1 || !sent.Snapshot.People[0].Mentioned {
		t.Errorf("people sent = %+v", sent.Snapshot.People)
	}
}

// Asked about a day it had no events for, the model said nothing was planned.
// It is told how far it sees, and when even that is cut short.
func TestTheModelIsToldHowMuchOfTheCalendarItSees(t *testing.T) {
	planning := planningContext()
	planning.EstimateID, planning.Availability = "", nil
	day := planning.Now.Truncate(24 * time.Hour)
	planning.FixedEvents = nil
	for i := range 4 {
		start := day.Add(time.Duration(24*(i+1)+18) * time.Hour)
		planning.FixedEvents = append(planning.FixedEvents, FixedEventContext{
			EventID: fmt.Sprintf("event_%03d", i+1), StartAt: start, EndAt: start.Add(time.Hour), ZoneID: "UTC",
		})
	}
	whole, err := buildRedactedContext(planning, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(whole), `"event_id"`) != 4 || !strings.Contains(string(whole), "you cannot see that far, never that nothing is planned") {
		t.Errorf("without a forecast the model is sent %s", whole)
	}
	shortened, err := buildRedactedContext(planning, true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(shortened), "everything planned") || !strings.Contains(string(shortened), "there may be more in the calendar") {
		t.Errorf("with events left out the model is sent %s", shortened)
	}
}

// Asked who can read the chat, a model that was not told would guess, and
// "only you" would be false.
func TestTheModelIsToldWhereMessagesGo(t *testing.T) {
	for name, want := range map[provider.Name]string{
		provider.ChatGPT:          "OpenAI, under their ChatGPT account",
		provider.Anthropic:        "Anthropic",
		provider.OpenAICompatible: "the service it is set up to ask",
	} {
		prompt := assistantSystemPrompt(provider.Status{Provider: string(name)}, false, civilfmt.TwelveHour)
		if !strings.Contains(prompt, "goes to their own ZeitBoard server, and from there to "+want) {
			t.Errorf("%s: the model is not told that messages go to %s", name, want)
		}
	}
}

// The facts said 04:05 and the instructions' examples 9:30 PM, and the model wrote
// 4:05 AM to someone who uses the 24-hour clock.
func TestTheInstructionsKeepToTheOwnersClock(t *testing.T) {
	afternoon := regexp.MustCompile(`\d ?[AP]M\b`)
	if prompt := assistantSystemPrompt(provider.Status{}, false, civilfmt.TwentyFourHour); afternoon.MatchString(prompt) || !strings.Contains(prompt, "Friday from 15:00") {
		t.Errorf("on the 24-hour clock the model is told %s", prompt)
	}
	if prompt := assistantSystemPrompt(provider.Status{}, false, civilfmt.TwelveHour); !strings.Contains(prompt, "Friday from 3 PM") || strings.Contains(prompt, "15:00") {
		t.Errorf("on the 12-hour clock the model is told %s", prompt)
	}
}

// The same screening must not fire on ordinary scheduling language.
func TestAssistantAllowsOrdinarySchedulingAnswer(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{responses: []provider.Response{{
		Text: `{"schema_version":"v1","recommended_action":"answer_only","answer":"You should be awake from about 2 PM. Take the 3 PM slot; it is the best time before your predicted sleep."}`,
	}}}
	service := New(fake, st)
	service.now = fixedNow

	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion,
		Message:       "when is my next good window?",
		Context:       planningContext(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Result == ResultRefused {
		t.Fatalf("ordinary scheduling answer was falsely refused: %+v", resp)
	}
}

// unconfiguredProvider is a provider that can be set up from a device and is
// not yet, as a ChatGPT account before its sign-in.
type unconfiguredProvider struct{ problem provider.Reason }

func (u unconfiguredProvider) Complete(context.Context, provider.Request) (provider.Response, error) {
	return provider.Response{}, errors.New("an unconfigured provider was called")
}

func (u unconfiguredProvider) Status() provider.Status {
	return provider.Status{Provider: "chatgpt", Auth: "chatgpt_plan", Problem: u.problem}
}

// A provider that cannot answer for a reason the owner can act on is asked
// once, and the answer says why, with the reason for the window to word.
func TestAProviderThatCannotAnswerSaysWhy(t *testing.T) {
	for _, reason := range []provider.Reason{
		provider.ReasonUsageLimit, provider.ReasonBusy, provider.ReasonSignInEnded, provider.ReasonPlanNotShared,
		provider.ReasonNotEligible, provider.ReasonNotEnabled, provider.ReasonModelUnavailable, provider.ReasonRefused,
	} {
		st, device := testStoreAndDevice(t)
		fake := &fakeProvider{errs: []error{provider.Unavailable{Reason: reason}}}
		service := New(fake, st)
		service.now = fixedNow
		resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
			SchemaVersion: SchemaVersion,
			Message:       "Find 30 minutes for taxes before tomorrow.",
			Context:       planningContext(),
		})
		if err != nil {
			t.Fatal(err)
		}
		if resp.Reason != reason || resp.Result != ResultAnswerOnly || len(resp.Proposals) != 0 ||
			strings.Contains(resp.Answer, "found a time") || !strings.HasSuffix(resp.Answer, ".") {
			t.Errorf("%s answered %+v", reason, resp)
		}
		if len(fake.requests) != 1 {
			t.Errorf("%s asked the provider %d times", reason, len(fake.requests))
		}
	}

	// An API key's usage limit says so with the same reason.
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{errs: []error{provider.ErrUsageLimit}}
	service := New(fake, st)
	service.now = fixedNow
	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion, Message: "Find 30 minutes for taxes before tomorrow.", Context: planningContext(),
	})
	if err != nil || resp.Reason != provider.ReasonUsageLimit || len(fake.requests) != 1 {
		t.Errorf("a usage limit answered %+v, %v after %d calls", resp, err, len(fake.requests))
	}
}

// A provider not yet set up is not called, and the answer says what to do.
func TestAProviderNotYetSetUpSaysWhatItNeeds(t *testing.T) {
	for _, reason := range []provider.Reason{provider.ReasonSignInNeeded, provider.ReasonSignInEnded, provider.ReasonModelNeeded} {
		st, device := testStoreAndDevice(t)
		service := New(unconfiguredProvider{problem: reason}, st)
		service.now = fixedNow
		resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
			SchemaVersion: SchemaVersion, Message: "Find 30 minutes for taxes before tomorrow.", Context: planningContext(),
		})
		if err != nil || resp.Reason != reason || !strings.Contains(resp.Answer, "Settings › Assistant") || resp.Backend.Configured {
			t.Errorf("%s answered %+v, %v", reason, resp, err)
		}
	}
}

// A context too large for the model is asked about once more, compacted.
func TestAContextTooLargeIsAskedAgainSmaller(t *testing.T) {
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{
		errs:      []error{provider.ErrContextTooLarge},
		responses: []provider.Response{{}, {Text: `{"schema_version":"v1","recommended_action":"answer_only","answer":"Synthetic answer."}`}},
	}
	service := New(fake, st)
	service.now = fixedNow
	resp, err := service.HandleMessage(context.Background(), device, MessageRequest{
		SchemaVersion: SchemaVersion, Message: "Find 30 minutes for taxes before tomorrow.", Context: planningContext(),
	})
	if err != nil || resp.Answer != "Synthetic answer." || resp.Reason != "" || len(fake.requests) != 2 {
		t.Fatalf("answered %+v, %v after %d calls", resp, err, len(fake.requests))
	}
}

// The model may have a reason for a time, such as a pause after an event, that
// the planner does not know. Its time is taken when it can be had, and the
// planner's is given when it cannot.
func TestTheModelsOwnTimeIsTakenWhenItCanBe(t *testing.T) {
	planning := planningContext()
	first, err := New(nil, nil).resolveProposal(planning, modelAction{Target: &modelTarget{ActionTarget: ActionTarget{TaskID: "task_flexible_01"}}})
	if err != nil {
		t.Fatal(err)
	}
	earliest := first.Window.Start.UTC
	busy := planning.FixedEvents[0]
	at := func(value time.Time) *time.Time { return &value }
	for name, test := range map[string]struct {
		target modelTarget
		want   time.Time
	}{
		"a quarter of an hour later":      {modelTarget{StartAt: at(earliest.Add(15 * time.Minute))}, earliest.Add(15 * time.Minute)},
		"in the middle of an event":       {modelTarget{StartAt: at(busy.StartAt)}, earliest},
		"in the past":                     {modelTarget{StartAt: at(planning.Now.Add(-time.Hour))}, earliest},
		"when no waking time is forecast": {modelTarget{StartAt: at(planning.Now.Add(20 * 24 * time.Hour))}, earliest},
		"before what the owner asked for": {modelTarget{ActionTarget: ActionTarget{EarliestStartAt: at(busy.EndAt)}, StartAt: at(earliest)}, busy.EndAt},
	} {
		test.target.TaskID = "task_flexible_01"
		proposal, err := New(nil, nil).resolveProposal(planning, modelAction{Target: &test.target})
		if err != nil || !proposal.Window.Start.UTC.Equal(test.want) {
			t.Errorf("%s: suggested %s, want %s, %v", name, proposal.Window.Start.UTC, test.want, err)
		}
	}
}
