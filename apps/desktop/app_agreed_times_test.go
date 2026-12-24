package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"non24.app/core/domain"
	"non24.app/core/pairing"
)

// requestServer stands in for the owner's server with one time request, which
// it approves when asked, as the real one does.
type requestServer struct {
	mu                 sync.Mutex
	start, end         time.Time
	duration           int
	status             string
	agreedAt, agreedTo time.Time
	listFails          bool
}

func (s *requestServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch r.URL.Path {
	case "/v1/devices":
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(pairing.JoinResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "synthetic-token"})
	case "/v1/portal/requests":
		if s.listFails {
			http.Error(w, "synthetic outage", http.StatusServiceUnavailable)
			return
		}
		request := map[string]any{
			"proposalId": "visitor-0a1b", "profileId": "friends", "label": "Friends", "status": s.status,
			"windowStartAt": s.start, "windowEndAt": s.end, "zoneId": defaultZoneID, "durationMinutes": s.duration,
			"beyondHorizon": false, "handle": "Sam", "createdAt": s.start.Add(-24 * time.Hour), "expiresAt": time.Now().Add(72 * time.Hour),
			"disclosure": "They see the time.", "messages": []any{}, "canMessage": false,
		}
		if s.status == "pending" {
			request["decisionToken"] = "synthetic-decision"
		}
		if s.status == "approved" {
			request["decidedStartAt"], request["decidedEndAt"] = s.agreedAt, s.agreedTo
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"schema_version": "v1", "pendingCount": 1, "nextExpiryAt": "", "requests": []any{request},
			"pagination": map[string]any{"limit": 50, "hasMore": false, "nextCursor": ""},
		})
	case "/v1/portal/requests/visitor-0a1b/decision":
		var input struct {
			Decision string    `json:"decision"`
			StartAt  time.Time `json:"startAt"`
			EndAt    time.Time `json:"endAt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.status, s.agreedAt, s.agreedTo = input.Decision, input.StartAt, input.EndAt
		_, _ = w.Write([]byte(`{"schema_version":"v1"}`))
	default:
		http.NotFound(w, r)
	}
}

func appWithRequest(t *testing.T, server *requestServer) *App {
	t.Helper()
	app := newTestApp(t)
	backend := httptest.NewTLSServer(server)
	t.Cleanup(backend.Close)
	configureBackendForTest(t, app, backend.URL)
	return app
}

// ownEvents are the owner's events and the busy times the planner sees between
// two moments.
func agreedEvents(t *testing.T, app *App, from, to time.Time) []string {
	t.Helper()
	store, err := app.requireStore()
	if err != nil {
		t.Fatal(err)
	}
	events, err := store.CalendarEvents(context.Background(), from, to)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, event := range events {
		found = append(found, fmt.Sprintf("%s|%s|%t", event.Title, event.StartAt.UTC().Format(time.RFC3339), event.Busy))
	}
	return found
}

// Accepting a time request used to tell the visitor the time and keep it
// nowhere the owner could find it.
func TestAnAcceptedTimeRequestIsKeptAsAnEvent(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Hour).Add(30 * time.Hour)
	server := &requestServer{start: start, end: start.Add(2 * time.Hour), duration: 30, status: "pending"}
	app := appWithRequest(t, server)
	agreed := start.Add(45 * time.Minute)

	// The list cannot be read back at that moment, which must not lose it.
	server.listFails = true
	result, err := app.DecideBackendVisitorRequest(DecideBackendVisitorRequestInput{
		ProposalID: "visitor-0a1b", Decision: "approved", Token: "synthetic-decision", Who: "Sam",
		StartAt: agreed.Format(time.RFC3339Nano), EndAt: agreed.Add(30 * time.Minute).Format(time.RFC3339Nano),
	})
	if err != nil || !result.DecisionRecorded || result.DecisionNote != "" {
		t.Fatalf("decision = %+v, %v", result, err)
	}
	want := fmt.Sprintf("[Time with Sam|%s|true]", agreed.Format(time.RFC3339))
	if got := fmt.Sprint(agreedEvents(t, app, start, start.Add(2*time.Hour))); got != want {
		t.Fatalf("events = %s, want %s", got, want)
	}

	// Read back, it is the same event, and the history names the time agreed.
	server.listFails = false
	list, err := app.GetBackendVisitorRequests()
	if err != nil || len(list.Requests) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if label := list.Requests[0].DecidedLabel; label != civilWindow(agreed, agreed.Add(30*time.Minute), defaultZoneID) {
		t.Errorf("the history says %q was agreed", label)
	}
	if got := fmt.Sprint(agreedEvents(t, app, start, start.Add(2*time.Hour))); got != want {
		t.Errorf("after reading the answer back, events = %s", got)
	}

	// Deleted by the owner, it does not come back with the next list.
	if err := app.DeleteOwnerEvent(OwnerEventRefInput{EventID: "event_visitor-0a1b", Revision: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.GetBackendVisitorRequests(); err != nil {
		t.Fatal(err)
	}
	if got := agreedEvents(t, app, start, start.Add(2*time.Hour)); len(got) != 0 {
		t.Errorf("a deleted event came back: %v", got)
	}
}

func TestATimeAcceptedOnAnotherComputerIsKeptHere(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Hour).Add(30 * time.Hour)
	server := &requestServer{start: start, end: start.Add(2 * time.Hour), status: "approved", agreedAt: start, agreedTo: start.Add(time.Hour)}
	app := appWithRequest(t, server)
	if _, err := app.GetBackendVisitorRequests(); err != nil {
		t.Fatal(err)
	}
	if got := agreedEvents(t, app, start, start.Add(2*time.Hour)); len(got) != 1 || !strings.HasPrefix(got[0], "Time with Sam|") {
		t.Errorf("events = %v, want the time agreed elsewhere", got)
	}

	// One that is over is history, not a plan.
	past := time.Now().UTC().Add(-5 * time.Hour)
	server.start, server.end, server.agreedAt, server.agreedTo = past, past.Add(2*time.Hour), past, past.Add(time.Hour)
	other := appWithRequest(t, server)
	if _, err := other.GetBackendVisitorRequests(); err != nil {
		t.Fatal(err)
	}
	if got := agreedEvents(t, other, past, past.Add(2*time.Hour)); len(got) != 0 {
		t.Errorf("a time already past was added: %v", got)
	}
}

// A request is held against the forecast before the owner answers it.
func TestARequestSaysWhatItRunsInto(t *testing.T) {
	app := newTestApp(t)
	seedDrift(t, app, 20, func(int) time.Duration { return 0 })
	overview, err := app.localEstimate(context.Background(), time.Now().UTC())
	if err != nil || overview.Status != "estimated" {
		t.Fatalf("estimate = %q, %v", overview.Status, err)
	}
	sleep := overview.Estimate.PredictedSleepWindows[0].Interval
	centre := sleep.Start.UTC.Add(sleep.Duration() / 2)

	check := func(from, to time.Time, minutes int) BackendVisitorRequestDTO {
		t.Helper()
		records := []backendVisitorRequestRecord{{
			ProposalID: "visitor-0a1b", Status: "pending", WindowStartAt: from, WindowEndAt: to, ZoneID: defaultZoneID,
			DurationMinutes: minutes, ExpiresAt: to,
		}}
		requests := []BackendVisitorRequestDTO{backendVisitorRequestDTO(records[0])}
		app.checkRequests(context.Background(), records, requests)
		return requests[0]
	}

	inside := check(centre, centre.Add(time.Hour), 30)
	if len(inside.SleepWindows) != 1 || inside.SuggestedStartAt != "" || inside.ForecastNote != "" {
		t.Errorf("a time in the middle of the night: %+v", inside)
	}

	// Reaching past the night, it suggests the first time clear of it and of
	// what is already planned.
	awake := overview.Estimate.PredictedWakingWindows[0].Interval
	morning := sleep.End.UTC
	if _, err := app.AddOwnerEvent(OwnerEventInput{
		Title: "Dentist", StartLocal: morning.Format(time.RFC3339Nano), EndLocal: morning.Add(2 * time.Hour).Format(time.RFC3339Nano), ZoneID: "UTC",
	}); err != nil {
		t.Fatal(err)
	}
	across := check(centre, morning.Add(6*time.Hour), 30)
	from, err := time.Parse(time.RFC3339Nano, across.SuggestedStartAt)
	if err != nil {
		t.Fatalf("no time suggested in %+v", across)
	}
	if from.Before(morning.Add(2*time.Hour)) || !awake.Contains(from) || from.Minute()%15 != 0 {
		t.Errorf("suggested %s; the night ends at %s and the dentist two hours later", from, morning)
	}
	if len(across.Clashes) != 1 || across.Clashes[0].Title != "Dentist" {
		t.Errorf("clashes = %+v", across.Clashes)
	}

	if far := check(time.Now().Add(40*24*time.Hour), time.Now().Add(40*24*time.Hour+time.Hour), 30); !strings.Contains(far.ForecastNote, "further ahead than the forecast reaches") {
		t.Errorf("a date weeks ahead says %q", far.ForecastNote)
	}
	fresh := newTestApp(t)
	records := []backendVisitorRequestRecord{{Status: "pending", WindowStartAt: centre, WindowEndAt: centre.Add(time.Hour), ExpiresAt: centre.Add(time.Hour)}}
	requests := make([]BackendVisitorRequestDTO, 1)
	fresh.checkRequests(context.Background(), records, requests)
	if !strings.Contains(requests[0].ForecastNote, "no forecast just now") {
		t.Errorf("without a forecast it says %q", requests[0].ForecastNote)
	}
}

func TestClearBlockTakesTheFirstFreeStretch(t *testing.T) {
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	at := func(hour, minute int) time.Time {
		return day.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute)
	}
	span := func(from, to time.Time) domain.TimeRange {
		return domain.TimeRange{Start: domain.MustZonedInstant(from, "UTC"), End: domain.MustZonedInstant(to, "UTC")}
	}
	awake := []domain.AvailabilityWindow{{Interval: span(at(9, 44), at(23, 0))}}
	busy := []domain.TimeRange{span(at(12, 0), at(13, 0)), span(at(10, 0), at(11, 0))}
	for _, test := range []struct {
		name       string
		start, end time.Time
		length     time.Duration
		want       string
	}{
		{"waking first", at(7, 0), at(10, 0), 0, "9:45-10:00"},
		{"off the quarter hour when only that fits", at(7, 0), at(9, 59), 0, "9:44-9:59"},
		{"between two events", at(7, 0), at(15, 0), 45 * time.Minute, "11:00-11:45"},
		{"after both when long", at(7, 0), at(15, 0), 90 * time.Minute, "13:00-14:30"},
		{"the whole free stretch without a length", at(10, 30), at(12, 30), 0, "11:00-12:00"},
		{"nothing free", at(10, 0), at(11, 0), 30 * time.Minute, ""},
		{"asleep throughout", at(1, 0), at(8, 0), 30 * time.Minute, ""},
	} {
		got := ""
		if from, to, ok := clearBlock(test.start, test.end, awake, append([]domain.TimeRange{}, busy...), test.length); ok {
			got = from.Format("15:04") + "-" + to.Format("15:04")
			got = strings.TrimPrefix(got, "0")
			got = strings.Replace(got, "-0", "-", 1)
		}
		if got != test.want {
			t.Errorf("%s: %q, want %q", test.name, got, test.want)
		}
	}
}

func TestAnAgreedTimeIsNamedForWhoAsked(t *testing.T) {
	for who, want := range map[string]string{
		"Sam": "Time with Sam", "  Sam\n\tand Jo ": "Time with Sam and Jo", "": "A time you agreed to",
		strings.Repeat("é", 200): "Time with " + strings.Repeat("é", 110),
	} {
		if got := agreedTitle(who); got != want {
			t.Errorf("agreedTitle(%.12q) = %q, want %q", who, got, want)
		}
	}
	if got := whoAsked(" ", "Friends"); got != "Friends" {
		t.Errorf("without a name the link's is used, got %q", got)
	}
}
