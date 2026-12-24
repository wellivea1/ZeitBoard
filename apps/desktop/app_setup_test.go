package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"non24.app/core/pairing"
	storage "non24.app/core/storage/sqlite"
	"non24.app/core/version"
	"non24.app/desktop/platform/autostart"
)

func setupNow(t *testing.T, app *App) (SetupDTO, map[string]SetupStepDTO) {
	t.Helper()
	setup, err := app.GetSetup()
	if err != nil {
		t.Fatal(err)
	}
	steps := map[string]SetupStepDTO{}
	for _, step := range setup.Steps {
		steps[step.ID] = step
	}
	return setup, steps
}

func phoneNight(id string, end time.Time) storage.SleepObservationRecord {
	return storage.SleepObservationRecord{
		ObservationID: id, Kind: storage.SleepKindEpisode, StartAt: end.Add(-8 * time.Hour), EndAt: end, ZoneID: defaultZoneID,
		Sleep: storage.SleepObservationDetails{Classification: storage.SleepClassificationPrincipal},
		Provenance: storage.SleepObservationProvenance{
			AcquisitionMethod: storage.ProvenanceAcquisitionHealthConnect, EvidenceStatus: storage.ProvenanceEvidenceDirectlyObserved,
			RecordedAt: end, SourceRecordID: "synthetic-" + id,
		},
	}
}

// Each part is done by doing it, and by nothing else: the working week a new
// install starts with is a placeholder, and an empty profile has no phone, no
// calendar and no login entry.
func TestEachPartOfTheSetupIsDoneByDoingIt(t *testing.T) {
	app := newTestApp(t)
	app.startupControl = &fakeAutostart{value: autostart.Registration{Available: true}}
	setup, steps := setupNow(t, app)
	if !setup.Open || setup.AppOnly || len(steps) != 6 {
		t.Fatalf("a new ZeitBoard's setup is %+v", setup)
	}
	for id, step := range steps {
		if step.Done || step.Skipped || step.Summary != "" {
			t.Errorf("%s stands as %+v before anything was done", id, step)
		}
	}

	ctx := context.Background()
	if err := app.store.AppendSleepObservation(ctx, phoneNight("hc-1b2c3d4e5f60718293a4b5c6", time.Now().UTC().Truncate(time.Minute).Add(-6*time.Hour))); err != nil {
		t.Fatal(err)
	}
	choose(t, "sleep-2026-03-05.json", fitbitNights(3))
	found, err := app.ChooseSleepFile()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.BringInSleepFile(SleepFileInput{Token: found.Token}); err != nil {
		t.Fatal(err)
	}
	saveReaching(t, app, app.currentReachingHours().Contacts...)
	start := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Hour)
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//ZeitBoard Test//EN\r\n" +
		"BEGIN:VEVENT\r\nUID:setup@synthetic.example\r\nDTSTAMP:20260101T000000Z\r\n" +
		"DTSTART:" + start.Format("20060102T150405Z") + "\r\n" +
		"DTEND:" + start.Add(time.Hour).Format("20060102T150405Z") + "\r\n" +
		"SUMMARY:Synthetic appointment\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	if _, err := app.ImportCalendarFile(CalendarFileInput{FileName: "synthetic.ics", Contents: ics, ZoneID: defaultZoneID}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SetStartupSettings(StartupSettingsInput{Enabled: true, StartHidden: true}); err != nil {
		t.Fatal(err)
	}

	setup, steps = setupNow(t, app)
	want := map[string]string{
		setupStepPhone: "Connected", setupStepNights: "3 nights from sleep-2026-03-05.json", setupStepCalendar: "1 calendar",
		setupStepComputer: "Starts when you sign in", setupStepReaching: "",
	}
	for id, summary := range want {
		if !steps[id].Done || steps[id].Summary != summary {
			t.Errorf("%s stands as %+v after doing it, want %q", id, steps[id], summary)
		}
	}
	if steps[setupStepAssistant].Done || !setup.Open {
		t.Errorf("nobody signed in or finished: %+v", setup)
	}
}

func TestTheSetupIsPickedUpWhereItWasLeft(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.SkipSetupStep(SetupStepInput{Step: setupStepPhone}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SkipSetupStep(SetupStepInput{Step: "theme"}); err == nil || !strings.HasSuffix(err.Error(), ".") {
		t.Fatalf("something that is no part was skipped: %v", err)
	}
	// A week of nights from a file does not end a setup that has begun.
	choose(t, "sleep-2026-03-05.json", fitbitNights(9))
	found, err := app.ChooseSleepFile()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.BringInSleepFile(SleepFileInput{Token: found.Token}); err != nil {
		t.Fatal(err)
	}
	setup, steps := setupNow(t, app)
	if !setup.Open || !steps[setupStepPhone].Skipped || steps[setupStepCalendar].Skipped {
		t.Fatalf("setup is %+v", setup)
	}
	if finished, err := app.FinishSetup(); err != nil || finished.Open {
		t.Fatalf("finished as %+v, %v", finished, err)
	}
	if setup, steps = setupNow(t, app); setup.Open || !steps[setupStepPhone].Skipped {
		t.Fatalf("setup is %+v", setup)
	}
}

func TestAZeitBoardInUseIsNotSetUpAgain(t *testing.T) {
	app := newTestApp(t)
	first := time.Now().UTC().Truncate(time.Minute).Add(-10 * 25 * time.Hour)
	for i := range 7 {
		if err := app.store.AppendSleepObservation(context.Background(), phoneNight("hc-night-"+string(rune('a'+i)), first.Add(time.Duration(i)*25*time.Hour))); err != nil {
			t.Fatal(err)
		}
	}
	if setup, _ := setupNow(t, app); setup.Open {
		t.Fatal("a ZeitBoard with a week of nights was asked to set itself up")
	}
	if _, err := os.Stat(filepath.Join(app.configDir, setupFileName)); err != nil {
		t.Fatalf("that was not kept: %v", err)
	}
}

func TestAppOnlyBeginsWithItsServer(t *testing.T) {
	app := newTestApp(t)
	previous := chosenAtInstall
	chosenAtInstall = func() string { return runsApp }
	defer func() { chosenAtInstall = previous }()
	setup, _ := setupNow(t, app)
	if !setup.AppOnly || setup.Steps[0].ID != setupStepServer || setup.Steps[0].Done {
		t.Fatalf("setup is %+v", setup)
	}
}

// With its server away, a phone that is connected there cannot be seen. The row
// of the server says why, so that nobody connects the phone a second time.
func TestAServerThatDoesNotAnswerIsSaid(t *testing.T) {
	previous := chosenAtInstall
	chosenAtInstall = func() string { return runsApp }
	t.Cleanup(func() { chosenAtInstall = previous })
	home, laptop := newServingApp(t), newServingApp(t)
	if _, err := home.UseThisComputer(); err != nil {
		t.Fatal(err)
	}
	made := openPairingForTest(t, home)
	server, err := home.ownServer()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := laptop.JoinServer(JoinServerInput{Code: made.Code, Address: server.URL()}); err != nil {
		t.Fatal(err)
	}
	joinLike(t, home, pairing.KindPhone)
	if _, steps := setupNow(t, laptop); steps[setupStepServer].Summary != "Connected to "+computerName() || !steps[setupStepPhone].Done {
		t.Fatalf("with its server: %+v", steps)
	}
	home.stopOwnServer()
	_, steps := setupNow(t, laptop)
	if row := steps[setupStepServer]; !row.Done || !strings.HasPrefix(row.Summary, "Connected to "+computerName()+". ") {
		t.Fatalf("without it: %+v", row)
	}
}

// A login entry that points at another installation does not start this one, and
// where there is none to make, that is said.
func TestStartingWithTheSystemIsThisCopysOwn(t *testing.T) {
	app := newTestApp(t)
	app.startupControl = &fakeAutostart{value: autostart.Registration{Available: true, Registered: true}}
	if _, steps := setupNow(t, app); steps[setupStepComputer].Done {
		t.Error("an entry for another executable counts as starting with the system")
	}
	app.startupControl = &fakeAutostart{value: autostart.Registration{Available: false}}
	if _, steps := setupNow(t, app); !steps[setupStepComputer].Unavailable || steps[setupStepComputer].Done {
		t.Errorf("a part this computer cannot do is offered: %+v", steps)
	}
}

func TestTheSetupOpensOnlyItsOwnPages(t *testing.T) {
	app := newTestApp(t)
	var opened []string
	before := openInBrowser
	openInBrowser = func(_ context.Context, address string) { opened = append(opened, address) }
	defer func() { openInBrowser = before }()
	for page := range setupPages {
		if err := app.OpenSetupPage(SetupPageInput{Page: page}); err != nil {
			t.Fatal(err)
		}
	}
	if err := app.OpenSetupPage(SetupPageInput{Page: "https://example.test/"}); err == nil || len(opened) != len(setupPages) {
		t.Fatalf("opened %v, %v", opened, err)
	}
	for _, address := range opened {
		if !strings.HasPrefix(address, "https://") {
			t.Errorf("%s is not a secure address", address)
		}
	}
	phone, err := app.GetPhoneApp()
	if err != nil || phone.Address != version.PhoneApp || phone.QRCode.Size < 21 || phone.QRCode.Path == "" {
		t.Fatalf("the phone's app: %+v, %v", phone, err)
	}
}

func TestNumbersAreGrouped(t *testing.T) {
	for value, want := range map[int]string{0: "0", 999: "999", 1204: "1,204", 1234567: "1,234,567"} {
		if got := groupedNumber(value); got != want {
			t.Errorf("%d is written %s, want %s", value, got, want)
		}
	}
}
