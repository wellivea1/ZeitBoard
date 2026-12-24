package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"non24.app/core/pairing"
)

// Before anyone signs in, the panel says to, and nothing is started to ask.
func TestTheAssistantBeforeAnyoneSignsIn(t *testing.T) {
	app := newTestApp(t)
	status, err := app.GetAssistantStatus()
	if err != nil {
		t.Fatal(err)
	}
	if !status.Enabled || status.Configured || status.Problem != "sign_in_needed" || app.ownServerRunning != nil {
		t.Fatalf("the panel is told %#v", status)
	}
	reply, err := app.SendAssistantMessage(AssistantMessageInput{Message: "when am I likely awake tomorrow?"})
	if err != nil {
		t.Fatal(err)
	}
	if reply.Available || reply.Result != "unavailable" || reply.Reason != "sign_in_needed" || reply.Answer == "" {
		t.Fatalf("it answered %#v", reply)
	}
}

func TestAssistantMessageSendsRedactedContextAndMapsProposals(t *testing.T) {
	app := newTestApp(t)
	seedSleepEntries(t, app, 12)
	const privateTitle = "Call Dr. Okafor about the private thing"
	list, err := app.AddTask(TaskInput{Title: privateTitle, DurationMinutes: 45})
	if err != nil {
		t.Fatal(err)
	}
	taskID := list.Tasks[0].TaskID

	var paths []string
	var assistantBody []byte
	payload := `{"proposal_id":"proposal_srv_01","action_id":"propose_place_task","schedule_proposals":{"schema_version":"v1","request_id":"req_01","generated_at":"2026-07-10T12:00:00Z","algorithm_version":"v1","proposals":[{"proposal_id":"sp_01","task_id":"` + taskID + `","start_at":"2026-07-10T15:00:00Z","end_at":"2026-07-10T15:45:00Z","zone_id":"UTC","confidence":{"level":"medium","reasons":[]},"explanation_codes":["within_predicted_waking_window"]}],"unplaced":[]},"created_at":"2026-07-10T12:00:00Z","expires_at":"2026-07-10T12:15:00Z"}`
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(pairing.JoinResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "assistant-token"})
		case "/v1/assistant/message":
			assistantBody, _ = io.ReadAll(r.Body)
			_, _ = w.Write([]byte(`{"schema_version":"v1","backend":{"configured":true,"provider":"anthropic","model":"claude-sonnet-5"},"result":"proposal_pending","action":"propose_place_task","answer":"I found a window inside your predicted waking time.","proposals":[{"proposalId":"proposal_srv_01","status":"pending","decisionToken":"one-use-token","payload":` + payload + `}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	configureBackendForTest(t, app, server.URL)

	reply, err := app.SendAssistantMessage(AssistantMessageInput{Message: "find 45 minutes for my call"})
	if err != nil {
		t.Fatal(err)
	}

	// Redaction: the request carries the task id and bounds, never the title
	// or any sleep record content.
	body := string(assistantBody)
	if strings.Contains(body, privateTitle) || strings.Contains(body, "Okafor") {
		t.Fatal("private task title leaked into the assistant request")
	}
	if strings.Contains(body, "\"title\"") || strings.Contains(body, "observation") {
		t.Fatalf("unexpected fields in assistant context: %s", body)
	}
	if !strings.Contains(body, taskID) || !strings.Contains(body, "\"availability\"") || !strings.Contains(body, "\"estimate_id\"") {
		t.Fatalf("assistant context missing redacted planning data: %s", body)
	}
	// The snapshot travels as its planning view only: no sleep section, no
	// time since the recorded wake, no tasks, medication, markers or sync.
	var sent struct {
		Context struct {
			Snapshot map[string]json.RawMessage `json:"snapshot"`
		} `json:"context"`
	}
	if err := json.Unmarshal(assistantBody, &sent); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(sent.Context.Snapshot))
	for key := range sent.Context.Snapshot {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if strings.Join(keys, " ") != "disclaimer needs_you now plans private_fields rhythm schema_version zone_id" ||
		strings.Contains(string(sent.Context.Snapshot["rhythm"]), "awake_for_minutes") {
		t.Fatalf("chat snapshot sections = %v, rhythm %s", keys, sent.Context.Snapshot["rhythm"])
	}

	// Mapping: provider disclosed, proposal carries token and the LOCAL title.
	if !reply.Available || reply.Result != "proposal_pending" || reply.Provider != "anthropic" || !reply.Configured {
		t.Fatalf("reply = %#v", reply)
	}
	if len(reply.Proposals) != 1 {
		t.Fatalf("proposals = %#v", reply.Proposals)
	}
	proposal := reply.Proposals[0]
	if proposal.DecisionToken != "one-use-token" || proposal.Status != "pending" {
		t.Fatalf("proposal = %#v", proposal)
	}
	if !strings.Contains(proposal.Title, privateTitle) {
		t.Fatalf("rail should show the local title, got %q", proposal.Title)
	}
	if proposal.Window == "" || proposal.Window == "Window unavailable" {
		t.Fatalf("proposal window missing: %#v", proposal)
	}

	// No-mutation surface: the assistant flow touched only enrollment and the
	// message endpoint — there is no path that applies schedule changes.
	for _, path := range paths {
		if path != "/v1/devices" && path != "/v1/assistant/message" {
			t.Fatalf("unexpected endpoint touched by assistant flow: %s", path)
		}
	}
}

func TestAssistantMedicalRefusalPassesThroughWithoutProposal(t *testing.T) {
	app := newTestApp(t)
	medications, err := app.AddMedication(MedicationInput{Label: "Private melatonin label"})
	if err != nil {
		t.Fatal(err)
	}
	medicationID := medications.Medications[0].MedicationID
	var assistantBody []byte
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(pairing.JoinResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "refusal-token"})
		case "/v1/assistant/message":
			assistantBody, _ = io.ReadAll(r.Body)
			_, _ = w.Write([]byte(`{"schema_version":"v1","backend":{"configured":false,"provider":"none"},"result":"refused_medical","action":"answer_only","answer":"I can't help with medical decisions like medication or dosing. I can show when you logged doses relative to your rhythm, or help you plan around appointments.","proposals":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	configureBackendForTest(t, app, server.URL)

	reply, err := app.SendAssistantMessage(AssistantMessageInput{Message: "when should I take melatonin?"})
	if err != nil {
		t.Fatal(err)
	}
	if reply.Result != "refused_medical" || len(reply.Proposals) != 0 {
		t.Fatalf("medical refusal must create no proposal: %#v", reply)
	}
	if strings.Contains(string(assistantBody), `"medication_facts"`) || strings.Contains(string(assistantBody), medicationID) {
		t.Fatalf("refused prompt sent unnecessary medication facts: %s", assistantBody)
	}
	if !strings.Contains(reply.Answer, "help you plan around appointments") {
		t.Fatalf("medical refusal was not passed through byte-completely: %q", reply.Answer)
	}
}

// In the first week there is no forecast, and the assistant was told of no
// events either. Asked "Do I have anything on Thursday?" it could only say no.
func TestTheAssistantIsToldWhatIsPlannedWithoutAForecast(t *testing.T) {
	for name, nights := range map[string]int{"nothing recorded": 0, "too few nights": 3, "with a forecast": 12} {
		t.Run(name, func(t *testing.T) {
			app := newTestApp(t)
			if nights > 0 {
				seedSleepEntries(t, app, nights)
			}
			home, err := time.LoadLocation(defaultZoneID)
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now().In(home).AddDate(0, 0, 6).Truncate(time.Hour)
			if _, err := app.AddOwnerEvent(OwnerEventInput{Title: "Choir practice", ZoneID: defaultZoneID,
				StartLocal: start.Format("2006-01-02T15:04"), EndLocal: start.Add(time.Hour).Format("2006-01-02T15:04")}); err != nil {
				t.Fatal(err)
			}
			told, err := app.assistantPlanningContext(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if len(told.FixedEvents) != 1 || !told.FixedEvents[0].StartAt.Equal(start) {
				t.Errorf("events told = %+v, want the one on %s", told.FixedEvents, start)
			}
		})
	}
}

// The assistant writes times as the window does, on the clock chosen in
// Settings.
func TestTheAssistantIsToldWhichClockTheOwnerReads(t *testing.T) {
	app := newTestApp(t)
	for _, chosen := range []string{clock24, clock12} {
		current, err := app.GetClockSetting()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := app.SaveClockSetting(ClockSettingInput{Preference: chosen, BaseRevision: current.Revision}); err != nil {
			t.Fatal(err)
		}
		told, err := app.assistantPlanningContext(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if told.Clock != chosen {
			t.Errorf("told the %q-hour clock, want %q", told.Clock, chosen)
		}
	}
}

func TestAppearanceClockIsHonest(t *testing.T) {
	app := newTestApp(t)
	clock, err := app.GetAppearanceClock()
	if err != nil {
		t.Fatal(err)
	}
	if clock.Status == "estimated" || clock.SleepStartAt != "" {
		t.Fatalf("empty store must not fabricate a clock: %#v", clock)
	}
	seedSleepEntries(t, app, 12)
	clock, err = app.GetAppearanceClock()
	if err != nil {
		t.Fatal(err)
	}
	if clock.Status != "estimated" || clock.SleepStartAt == "" || clock.WakeAt == "" {
		t.Fatalf("expected structured forecast times: %#v", clock)
	}
}
