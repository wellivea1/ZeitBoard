package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// assistantAnswering is a connected computer whose server gives one answer. It
// also gives back what the server was sent.
func assistantAnswering(t *testing.T, app *App, answer func() string) *[]byte {
	t.Helper()
	sent := new([]byte)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"schema_version":"v1","deviceId":"device_desktop","token":"answers-token"}`))
		case "/v1/assistant/message":
			*sent, _ = io.ReadAll(r.Body)
			if words := answer(); words != "" {
				_, _ = w.Write([]byte(words))
				return
			}
			<-r.Context().Done()
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	configureBackendForTest(t, app, server.URL)
	return sent
}

// A model names tasks, events and people by id and picks which days to show.
// The names and the days are this computer's.
func TestAnAnswerIsFilledInHere(t *testing.T) {
	app := newTestApp(t)
	seedDrift(t, app, 40, func(int) time.Duration { return 0 })
	list, err := app.AddTask(TaskInput{Title: "Tax return", DurationMinutes: 120})
	if err != nil {
		t.Fatal(err)
	}
	taskID := list.Tasks[0].TaskID
	home := loadLocationOrUTC(localZoneID())
	today := app.currentTime().In(home)
	evening := time.Date(today.Year(), today.Month(), today.Day()+1, 18, 0, 0, 0, home)
	if _, err := app.AddOwnerEvent(OwnerEventInput{Title: "Choir practice", StartLocal: evening.Format("2006-01-02T15:04"), EndLocal: evening.Add(time.Hour).Format("2006-01-02T15:04"), ZoneID: home.String()}); err != nil {
		t.Fatal(err)
	}
	planning, err := app.assistantPlanningContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	event := planning.FixedEvents[len(planning.FixedEvents)-1].EventID
	answer := "[" + taskID + "] fits before [" + event + "], or ask [contact_01]. [task_gone] is not here."
	sent := assistantAnswering(t, app, func() string {
		body, _ := json.Marshal(map[string]any{
			"schema_version": "v1", "backend": map[string]any{"configured": true, "provider": "chatgpt", "reasoning": "high"},
			"result": "answer_only", "action": "answer_only", "answer": answer, "proposals": []any{},
			"figures": []any{
				map[string]any{"kind": "days", "first_day": today.Format(time.DateOnly), "last_day": today.AddDate(0, 0, 2).Format(time.DateOnly), "hours_of": "contact_01"},
				map[string]any{"kind": "tasks", "task_ids": []string{taskID}},
				map[string]any{"kind": "drawing", "caption": "A moon", "drawing": map[string]any{"height": 60, "marks": []any{map[string]any{"shape": "circle"}}}},
				map[string]any{"kind": "days", "first_day": "2099-01-01", "last_day": "2099-01-02"},
			},
			"shown": []any{map[string]any{"kind": "tasks"}},
		})
		return string(body)
	})
	reply, err := app.SendAssistantMessage(AssistantMessageInput{
		Message: "When is choir?", WordsOnly: true,
		Earlier: []AssistantExchangeInput{{Asked: "Hello", Answered: "Hello.", Shown: `[{"kind":"tasks"}]`}, {Asked: "And?", Answered: "Yes.", Shown: `not json`}},
	})
	if err != nil {
		t.Fatal(err)
	}
	person := app.currentReachingHours().Contacts[0].Label
	if reply.Answer != answer || reply.Reasoning != "high" || len(reply.Names) != 4 ||
		reply.Names[taskID] != "Tax return" || reply.Names[event] != "Choir practice" || reply.Names["contact_01"] != person || reply.Names["task_gone"] != "a task" {
		t.Errorf("answered %q with the names %v", reply.Answer, reply.Names)
	}
	// Events are numbered anew for every message, so one goes back by its time.
	if want := "before the event on " + displayClock().Format(evening, "Mon Jan 2 from 3:04 PM") + " to "; !strings.Contains(reply.Said, want) || !strings.Contains(reply.Said, "["+taskID+"]") || strings.Contains(reply.Said, "Choir") {
		t.Errorf("goes back as %q", reply.Said)
	}
	if reply.Shown != `[{"kind":"tasks"}]` {
		t.Errorf("shown goes back as %q", reply.Shown)
	}
	if len(reply.Figures) != 3 {
		t.Fatalf("figures %+v", reply.Figures)
	}
	days := reply.Figures[0]
	if len(days.Days) != 3 || days.HoursLabel != "When "+person+" can be reached" || days.Days[1].CivilDate != today.AddDate(0, 0, 1).Format(time.DateOnly) {
		t.Errorf("days %+v", days)
	}
	if events := days.Days[1].Events; len(events) != 1 || events[0].Title != "Choir practice" || events[0].FromHour != 18 {
		t.Errorf("tomorrow holds %+v", events)
	}
	if reply.Figures[1].TaskIDs[0] != taskID || reply.Figures[2].Caption != "A moon" || !strings.Contains(string(reply.Figures[2].Drawing), `"circle"`) {
		t.Errorf("figures %+v", reply.Figures[1:])
	}
	var request struct {
		WordsOnly bool `json:"words_only"`
		Earlier   []struct {
			Shown json.RawMessage `json:"shown"`
		} `json:"earlier"`
	}
	if err := json.Unmarshal(*sent, &request); err != nil {
		t.Fatal(err)
	}
	if !request.WordsOnly || len(request.Earlier) != 2 || string(request.Earlier[0].Shown) != `[{"kind":"tasks"}]` || request.Earlier[1].Shown != nil {
		t.Errorf("sent %s", *sent)
	}
	for _, private := range []string{"Choir practice", "Tax return", person} {
		if strings.Contains(string(*sent), private) {
			t.Errorf("the server was sent %q", private)
		}
	}
}

func TestHoursOfOnesOwnAreOutlinedOnEveryDay(t *testing.T) {
	hours, label := figureHours(assistantFigure{From: "09:00", To: "17:00"}, ReachingHoursDTO{}, defaultZoneID)
	if hours == nil || len(hours.Days) != 7 || label != "9:00 AM to 5:00 PM" {
		t.Errorf("outlined %+v as %q", hours, label)
	}
	for _, asked := range []assistantFigure{{}, {From: "09:00"}, {From: "9", To: "17"}, {HoursOf: "contact_07"}} {
		if hours, label := figureHours(asked, ReachingHoursDTO{}, defaultZoneID); hours != nil || label != "" {
			t.Errorf("%+v outlined %+v as %q", asked, hours, label)
		}
	}
}

// A model asked to think as hard as it can may take minutes, and the owner may
// not want to wait.
func TestAnAnswerCanBeStopped(t *testing.T) {
	app := newTestApp(t)
	seedOneSleepEntry(t, app)
	app.StopAssistantMessage() // with nothing being answered, nothing to stop
	started := make(chan struct{})
	assistantAnswering(t, app, func() string {
		close(started)
		return ""
	})
	go func() {
		<-started
		app.StopAssistantMessage()
	}()
	reply, err := app.SendAssistantMessage(AssistantMessageInput{Message: "Think hard about Thursday"})
	if err != nil || reply.Result != "stopped" || reply.Answer != "Stopped. Nothing was changed." {
		t.Fatalf("answered %+v, %v", reply, err)
	}
	if status, err := app.GetBackendSyncStatus(); err != nil || status.Status != "connected" {
		t.Errorf("stopping reads as trouble with the server: %+v, %v", status, err)
	}
}

// Under a suggested time in Plan an answer is one line of plain words.
// "Call [task_b]" was read as "call Call the pharmacy".
func TestATasksFirstWordIsNotSaidTwice(t *testing.T) {
	names := map[string]string{"task_b": "Call the pharmacy", "task_c": "Groceries"}
	for written, want := range map[string]string{
		"You could call [task_b] first.":            "You could call the pharmacy first.",
		"[task_b] fits, and so does [task_c].":      "Call the pharmacy fits, and so does Groceries.",
		"Groceries [task_c]; make a call: [task_b]": "Groceries Groceries; make a call: Call the pharmacy",
	} {
		if got := withNamesIn(written, names); got != want {
			t.Errorf("%q reads %q, want %q", written, got, want)
		}
	}
}

func TestAnAnswerReadsAsOneLineInPlan(t *testing.T) {
	got := plainAnswer("How about **[task_a]** first? [show 1]\n\n### Why\n- It fits before [event_002]\n- [contact_01] is up", map[string]string{"task_a": "Tax return"})
	if want := "How about Tax return first? Why It fits before an event someone is up"; got != want {
		t.Errorf("reads %q, want %q", got, want)
	}
}
