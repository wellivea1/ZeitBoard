package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	storage "non24.app/core/storage/sqlite"
)

// "Did I take my melatonin yesterday?" is asked of the records on this computer
// and answered by name. The server used to answer that "Medication 2 has set
// times, and you have logged 9 doses of it", twice "during recorded sleep".
func TestQuestionsAboutRecordsAreAnsweredHereByName(t *testing.T) {
	app := newTestApp(t)
	home, err := time.LoadLocation(defaultZoneID)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 23, 14, 0, 0, 0, home)
	app.nowFn = func() time.Time { return now }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ids := map[string]string{}
	for _, label := range []string{"Melatonin", "Vitamin D"} {
		list, err := app.AddMedication(MedicationInput{Label: label})
		must(err)
		for _, medication := range list.Medications {
			ids[medication.Label] = medication.MedicationID
		}
	}
	log := func(label, when, status string) {
		t.Helper()
		_, err := app.LogMedicationEvent(MedicationEventInput{MedicationID: ids[label], DoseLocal: when, ZoneID: defaultZoneID, Status: status})
		must(err)
	}
	log("Melatonin", "2026-12-03T21:05", storage.MedicationEventTaken)
	log("Melatonin", "2026-12-20T21:26", storage.MedicationEventTaken)
	log("Melatonin", "2026-12-21T21:29", storage.MedicationEventSkipped)
	log("Melatonin", "2026-12-22T21:32", storage.MedicationEventTaken)
	log("Vitamin D", "2026-12-21T14:00", storage.MedicationEventTaken)
	_, err = app.AddRhythmMarker(RhythmMarkerInput{Kind: storage.RhythmMarkerIllness, StartLocal: "2026-12-15T09:00", EndLocal: "2026-12-16T09:00", ZoneID: defaultZoneID, Note: "Bad cold"})
	must(err)
	asked := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/devices" {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"schema_version":"v1","deviceId":"device_desktop","token":"records-token"}`))
			return
		}
		asked++
		http.NotFound(w, r)
	}))
	defer server.Close()
	configureBackendForTest(t, app, server.URL)

	for question, want := range map[string]string{
		"Did I take my melatonin yesterday?":  "You logged Melatonin as taken yesterday at 9:32 PM.",
		"Did I take my pills yesterday?":      "You logged Melatonin as taken yesterday at 9:32 PM. Nothing is logged for Vitamin D that day.",
		"Did I take my pill today?":           "Nothing is logged for today. A dose you did not log is not counted as missed. The latest logged for Melatonin: taken yesterday at 9:32 PM, skipped Monday at 9:29 PM, taken Sunday at 9:26 PM. The latest logged for Vitamin D: taken Monday at 2:00 PM.",
		"Did I take my melatonin last night?": "The latest logged for Melatonin: taken yesterday at 9:32 PM, skipped Monday at 9:29 PM, taken Sunday at 9:26 PM.",
		"When did I last take my vitamin D?":  "The latest logged for Vitamin D: taken Monday at 2:00 PM.",
		"Which illness did I note?":           "You noted illness from Dec 15 to Dec 16 (Bad cold). Noted disruptions do not change the forecast.",
	} {
		reply, err := app.SendAssistantMessage(AssistantMessageInput{Message: question})
		must(err)
		if !reply.Available || !reply.Local || reply.Answer != want {
			t.Errorf("%q\n got %q\nwant %q", question, reply.Answer, want)
		}
	}
	if asked != 0 {
		t.Errorf("the server was asked %d times about records on this computer", asked)
	}
	// What to take, and when, is not a question about records.
	if answer, ok, err := app.answerFromRecords("Should I take my melatonin now?"); ok || err != nil {
		t.Errorf("a medical decision was answered from the records: %q, %v", answer, err)
	}
	if answer, ok, err := app.answerFromRecords("When is my next free stretch?"); ok || err != nil {
		t.Errorf("an ordinary question was answered from the records: %q, %v", answer, err)
	}
	if !strings.Contains(func() string { a, _, _ := app.answerFromRecords("Did I log my doses this week?"); return a }(), "Vitamin D") {
		t.Error("a question naming no medication leaves one out")
	}
}
