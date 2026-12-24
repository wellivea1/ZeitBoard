package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"non24.app/desktop/internal/shell"
)

func choose(t *testing.T, name, contents string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	before := openSleepFiles
	openSleepFiles = func(context.Context, shell.OpenDialogOptions) ([]string, error) { return []string{path}, nil }
	t.Cleanup(func() { openSleepFiles = before })
}

func fitbitNights(count int) string {
	var logs []string
	for i := range count {
		start := time.Date(2026, 3, 4, 23, 40, 0, 0, time.UTC).Add(time.Duration(i) * 25 * time.Hour)
		logs = append(logs, fmt.Sprintf(`{"logId":%d,"startTime":%q,"endTime":%q,"duration":28800000,"mainSleep":true}`,
			7000+i, start.Format("2006-01-02T15:04:05.000"), start.Add(8*time.Hour).Format("2006-01-02T15:04:05.000")))
	}
	return "[" + strings.Join(logs, ",") + "]"
}

func TestAFileIsLookedAtBeforeItIsBroughtInAndCanBeUndone(t *testing.T) {
	app := newTestApp(t)
	choose(t, "sleep-2026-03-05.json", fitbitNights(4))
	found, err := app.ChooseSleepFile()
	if err != nil {
		t.Fatal(err)
	}
	if found.Layout != "fitbit" || found.Nights != 4 || found.New != 4 || found.Here != 0 || !found.NeedsZone || found.Zone != localZoneID() ||
		found.FirstLabel != "March 4, 2026" || found.LastLabel != "March 8, 2026" || found.Table != nil {
		t.Fatalf("found %+v", found)
	}
	brought, err := app.BringInSleepFile(SleepFileInput{Token: found.Token, Zone: "America/Chicago"})
	if err != nil || brought.Sleeps != 4 || brought.FileName != "sleep-2026-03-05.json" {
		t.Fatalf("brought in %+v, %v", brought, err)
	}
	if _, err := app.BringInSleepFile(SleepFileInput{Token: found.Token}); err == nil {
		t.Fatal("the same look at a file was used twice")
	}

	// The next export holds the same nights and one more.
	choose(t, "takeout.json", fitbitNights(5))
	again, err := app.ChooseSleepFile()
	if err != nil {
		t.Fatal(err)
	}
	if again, err = app.ReadSleepFile(SleepFileInput{Token: again.Token, Zone: "America/Chicago"}); err != nil || again.Here != 4 || again.New != 1 {
		t.Fatalf("found %+v, %v", again, err)
	}

	imports, err := app.GetSleepImports()
	if err != nil || len(imports) != 1 || imports[0].ID != brought.ID {
		t.Fatalf("imports %+v, %v", imports, err)
	}
	if undone, err := app.UndoSleepImport(brought.ID); err != nil || undone != 4 {
		t.Fatalf("undone %d, %v", undone, err)
	}
	if page, err := app.GetSleepLogPage(SleepLogPageInput{}); err != nil || page.Total != 0 {
		t.Fatalf("%d nights are left, %v", page.Total, err)
	}
}

func TestATableIsShownAsItIsReadAndCanBeReadOtherwise(t *testing.T) {
	app := newTestApp(t)
	choose(t, "sleep-log.csv", "Date,Bed,Up,Notes\n3/4/2026,11:40 PM,7:55 AM,restless\n3/6/2026,12:15 AM,8:30 AM,\n3/7/2026,soon,9:20 AM,\n")
	found, err := app.ChooseSleepFile()
	if err != nil {
		t.Fatal(err)
	}
	table := found.Table
	if table == nil || table.Lines != 3 || len(table.First) != 3 || found.New != 2 || found.UnreadCount != 1 || len(table.Dates) != 2 {
		t.Fatalf("found %+v, table %+v", found, table)
	}
	if first, second := table.First[0].Reads, table.First[1].Reads; !strings.Contains(first, "Mar 4") || !strings.Contains(first, "Mar 5") || strings.Count(second, "Mar") != 1 {
		t.Fatalf("read as %q and %q", first, second)
	}
	if third := table.First[2]; !third.Unread || third.Reads != "When it began could not be read." {
		t.Fatalf("third line %+v", third)
	}
	other, err := app.ReadSleepFile(SleepFileInput{Token: found.Token, Start: table.Start, End: table.End, Dates: "day", Day: "asleep"})
	if err != nil || other.FirstLabel != "April 3, 2026" {
		t.Fatalf("days first: %+v, %v", other, err)
	}
	app.ForgetSleepFile()
	if _, err := app.ReadSleepFile(SleepFileInput{Token: found.Token}); err == nil || err.Error() != "Choose the file again." {
		t.Fatalf("a forgotten file was read: %v", err)
	}
}

func TestTimeElsewhereIsAskedInFull(t *testing.T) {
	app := newTestApp(t)
	choose(t, "sleep-2026-03-05.json", fitbitNights(4))
	found, err := app.ChooseSleepFile()
	if err != nil {
		t.Fatal(err)
	}
	for _, place := range []SleepPlace{{Zone: "Asia/Tokyo"}, {Zone: "Asia/Tokyo", From: "2026-03-05"}, {Zone: "", From: "2026-03-05", Through: "2026-03-06"}} {
		if _, err := app.ReadSleepFile(SleepFileInput{Token: found.Token, Places: []SleepPlace{place}}); err == nil || !strings.HasSuffix(err.Error(), ".") {
			t.Fatalf("%+v: %v, want a sentence", place, err)
		}
	}
	if _, err := app.ReadSleepFile(SleepFileInput{Token: found.Token, Places: []SleepPlace{{Zone: "Asia/Tokyo", From: "2026-03-05", Through: "2026-03-06"}}}); err != nil {
		t.Fatal(err)
	}
}

func TestClosingTheFileDialogChangesNothing(t *testing.T) {
	app := newTestApp(t)
	before := openSleepFiles
	defer func() { openSleepFiles = before }()
	openSleepFiles = func(context.Context, shell.OpenDialogOptions) ([]string, error) { return nil, nil }
	if found, err := app.ChooseSleepFile(); err != nil || !found.Canceled {
		t.Fatalf("found %+v, %v", found, err)
	}
	if _, err := app.UndoSleepImport("sleepfile_gone"); err == nil || !strings.HasSuffix(err.Error(), ".") {
		t.Fatalf("undoing what is not here: %v", err)
	}
}

func TestNightsCopiedFromPaperAreLoggedOnce(t *testing.T) {
	app := newTestApp(t)
	input := TypedNightsInput{Zone: localZoneID(), Nights: []TypedNightDTO{
		{Date: "2026-03-05", Asleep: "23:40", Awake: "07:55"}, {Date: "2026-03-07", Asleep: "00:10", Awake: "08:05"},
	}}
	kept, err := app.KeepTypedNights(input)
	if err != nil || kept != (TypedNightsDTO{Kept: 2}) {
		t.Fatalf("kept %+v, %v", kept, err)
	}
	input.Nights = append(input.Nights, TypedNightDTO{Date: "2026-03-08", Asleep: "01:00", Awake: "09:00"})
	if kept, err = app.KeepTypedNights(input); err != nil || kept != (TypedNightsDTO{Kept: 1, Here: 2}) {
		t.Fatalf("kept %+v, %v", kept, err)
	}
	page, err := app.GetSleepLogPage(SleepLogPageInput{})
	if err != nil || page.Total != 3 {
		t.Fatalf("%d nights, %v", page.Total, err)
	}
	tomorrow := time.Now().AddDate(0, 0, 2).Format(time.DateOnly)
	for _, wrong := range []TypedNightDTO{{Date: "2026-03-09", Asleep: "", Awake: "09:00"}, {Date: tomorrow, Asleep: "01:00", Awake: "09:00"}} {
		if _, err := app.KeepTypedNights(TypedNightsInput{Zone: localZoneID(), Nights: []TypedNightDTO{wrong}}); err == nil || !strings.HasSuffix(err.Error(), ".") {
			t.Fatalf("%+v: %v, want a sentence", wrong, err)
		}
	}
}
