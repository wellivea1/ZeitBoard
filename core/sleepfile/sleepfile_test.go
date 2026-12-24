package sleepfile

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"non24.app/core/domain"
	"non24.app/core/sleepv1"
)

func file(t *testing.T, name, contents string) string {
	t.Helper()
	at := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(at, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return at
}

func archive(t *testing.T, files map[string]string) string {
	t.Helper()
	at := filepath.Join(t.TempDir(), "takeout-20260305-001.zip")
	out, err := os.Create(at)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	writer := zip.NewWriter(out)
	for name, contents := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return at
}

func read(t *testing.T, from ...string) File {
	t.Helper()
	found, err := Read(from...)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func sleeps(t *testing.T, found File, home string, places ...Place) []sleepv1.Observation {
	t.Helper()
	result, err := found.Sleeps(home, places)
	if err != nil {
		t.Fatal(err)
	}
	for _, sleep := range result {
		sleep.ObservationID = "obs_checked"
		if err := sleepv1.ValidateObservation(sleep); err != nil {
			t.Fatalf("%v: %v", sleep, err)
		}
	}
	return result
}

func at(t *testing.T, text string) time.Time {
	t.Helper()
	moment, err := time.Parse(time.RFC3339, text)
	if err != nil {
		t.Fatal(err)
	}
	return moment
}

func wantSleep(t *testing.T, sleep sleepv1.Observation, start, end, kind string) {
	t.Helper()
	if !sleep.StartAt.Equal(at(t, start)) || !sleep.EndAt.Equal(at(t, end)) || sleep.Sleep.Classification != kind {
		t.Fatalf("got %s to %s, %s; want %s to %s, %s", sleep.StartAt, sleep.EndAt, sleep.Sleep.Classification, start, end, kind)
	}
}

const fitbitMonth = `[{
  "logId" : 40000000001, "dateOfSleep" : "2026-03-05",
  "startTime" : "2026-03-04T23:41:30.000", "endTime" : "2026-03-05T07:55:00.000",
  "duration" : 29610000, "minutesAsleep" : 430, "timeInBed" : 493, "type" : "stages",
  "levels" : { "summary" : { "deep" : { "count" : 3, "minutes" : 80 } }, "data" : [ { "dateTime" : "2026-03-04T23:41:30.000", "level" : "light", "seconds" : 600 } ] },
  "mainSleep" : true
},{
  "logId" : 40000000002, "dateOfSleep" : "2026-03-05",
  "startTime" : "2026-03-05T15:00:00.000", "endTime" : "2026-03-05T16:10:00.000",
  "duration" : 4200000, "type" : "classic", "mainSleep" : false
},{
  "logId" : 40000000003, "dateOfSleep" : "2026-03-06",
  "startTime" : "2026-03-06T13:00:00.000", "endTime" : "2026-03-06T20:30:00.000",
  "duration" : 27000000, "type" : "stages", "mainSleep" : false
}]`

func TestReadsAFitbitExportJustAsItCame(t *testing.T) {
	from := archive(t, map[string]string{
		"Takeout/Fitbit/Global Export Data/sleep-2026-03-05.json": fitbitMonth,
		// The next month's file begins with a night the last one ended with.
		"Takeout/Fitbit/Global Export Data/sleep-2026-04-04.json": strings.Replace(fitbitMonth, "40000000002", "40000000009", 1),
		"Takeout/Fitbit/Global Export Data/steps-2026-03-05.json": `[{"dateTime":"03/05/26 00:00:00","value":"0"}]`,
		"Takeout/Google Photos/sleep.jpg":                         "\xff\xd8\xff",
	})
	found := read(t, from)
	if found.Layout != LayoutFitbit || found.Name != "takeout-20260305-001.zip" || !found.NeedsZone() || len(found.Unread) != 0 {
		t.Fatalf("read as %+v", found)
	}
	result := sleeps(t, found, "America/New_York")
	if len(result) != 3 {
		t.Fatalf("%d sleeps, want 3: what two files both hold is one", len(result))
	}
	wantSleep(t, result[0], "2026-03-04T23:41:30-05:00", "2026-03-05T07:55:00-05:00", "principal")
	wantSleep(t, result[1], "2026-03-05T15:00:00-05:00", "2026-03-05T16:10:00-05:00", "nap")
	// Fitbit calls the second sleep of a day no main sleep, however long it was.
	wantSleep(t, result[2], "2026-03-06T13:00:00-05:00", "2026-03-06T20:30:00-05:00", "principal")
	if result[0].Provenance.EvidenceStatus != sleepv1.EvidenceDirectlyObserved || result[0].SourceOffset != nil {
		t.Fatalf("a watch recorded it at home: %+v", result[0])
	}
}

func TestReadsAnUnpackedExportAndSingleFilesOfIt(t *testing.T) {
	folder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(folder, "Fitbit", "Global Export Data"), 0o700); err != nil {
		t.Fatal(err)
	}
	single := filepath.Join(folder, "Fitbit", "Global Export Data", "sleep-2026-03-05.json")
	if err := os.WriteFile(single, []byte(fitbitMonth), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, from := range [][]string{{folder}, {single}, {single, folder}} {
		if found := read(t, from...); len(found.Nights) != 3 {
			t.Fatalf("%d nights in %v, want 3", len(found.Nights), from)
		}
	}
	if found := read(t, file(t, "renamed.json", fitbitMonth)); len(found.Nights) != 3 {
		t.Fatal("a renamed file was not recognised by what is in it")
	}
}

const googleSleeps = `sleep_id,sleep_type,minutes_in_sleep_period,minutes_asleep,minutes_awake,sleep_start,start_utc_offset,sleep_end,end_utc_offset,data_source
40000000001,stages,493,430,63,2026-03-05T04:41:30Z,-05:00,2026-03-05T12:55:00Z,-05:00,FITBIT
40000000011,stages,480,440,40,2026-06-10T14:00:00Z,+09:00,2026-06-10T22:00:00Z,+09:00,FITBIT
40000000012,classic,60,55,5,2026-06-11T05:00:00Z,-14400s,2026-06-11T06:00:00Z,-14400s,FITBIT
40000000013,stages,60,55,5,,,2026-06-12T06:00:00Z,-04:00,FITBIT
`

func TestReadsGooglesTablesWithTheirTimeZones(t *testing.T) {
	found := read(t, archive(t, map[string]string{
		"Takeout/Google Health/Google Data/Health Fitness Data/UserSleeps_2026-03-05":      googleSleeps,
		"Takeout/Google Health/Google Data/Health Fitness Data/UserSleepStages_2026-03-05": "sleep_id,sleep_stage_type\n1,DEEP\n",
		"Takeout/Google Health/Global Export Data/sleep-2026-03-05.json":                   fitbitMonth,
	}))
	if len(found.Unread) != 1 || found.Unread[0].Where != "UserSleeps_2026-03-05, line 5" {
		t.Fatalf("unread: %+v", found.Unread)
	}
	result := sleeps(t, found, "America/New_York")
	if len(result) != 5 {
		t.Fatalf("%d sleeps, want 5: the first is in both layouts", len(result))
	}
	wantSleep(t, result[0], "2026-03-05T04:41:30Z", "2026-03-05T12:55:00Z", "principal")
	if away := result[3].SourceOffset; away == nil || away.StartSeconds != 9*3600 || away.EndSeconds != 9*3600 {
		t.Fatalf("a night in Japan lost its clock: %+v", result[3])
	}
	if result[4].SourceOffset != nil || result[4].Sleep.Classification != "nap" {
		t.Fatalf("a nap at home: %+v", result[4])
	}
}

func TestReadsFitbitsOwnTable(t *testing.T) {
	month := "Sleep\r\nStart Time,End Time,Minutes Asleep,Minutes Awake,Number of Awakenings,Time in Bed,Minutes REM Sleep,Minutes Light Sleep,Minutes Deep Sleep\r\n" +
		"\"2023-03-04 11:41PM\",\"2023-03-05 7:55AM\",\"430\",\"63\",\"30\",\"493\",\"90\",\"260\",\"80\"\r\n" +
		"\"2023-03-05 3:00PM\",\"2023-03-05 4:10PM\",\"60\",\"10\",\"1\",\"70\",\"N/A\",\"N/A\",\"N/A\"\r\n\r\n"
	found := read(t, file(t, "Fitbit Sleep Data 03-01-2023 to 03-31-2023.csv", month))
	result := sleeps(t, found, "America/New_York")
	if len(result) != 2 || found.Layout != LayoutFitbit {
		t.Fatalf("read as %+v", found)
	}
	wantSleep(t, result[0], "2023-03-04T23:41:00-05:00", "2023-03-05T07:55:00-05:00", "principal")
	wantSleep(t, result[1], "2023-03-05T15:00:00-05:00", "2023-03-05T16:10:00-05:00", "nap")
}

func TestReadsWhatZeitBoardWroteAsItStood(t *testing.T) {
	night := func(id, start, end, more string) string {
		return fmt.Sprintf(`{"observation_id":%q,"kind":"sleep_episode","start_at":%q,"end_at":%q,"zone_id":"America/New_York","sleep":{"classification":"principal"},
			"provenance":{"acquisition_method":"manual","evidence_status":"user_reported","recorded_at":%q}%s}`, id, start, end, end, more)
	}
	nights := strings.Join([]string{
		night("obs_one", "2026-03-05T04:00:00Z", "2026-03-05T12:00:00Z", ""),
		night("obs_two", "2026-03-06T05:00:00Z", "2026-03-06T13:00:00Z", ""),
		night("obs_three", "2026-03-07T06:00:00Z", "2026-03-07T14:00:00Z", `,"source_offset":{"start_seconds":32400,"end_seconds":32400}`),
		`{"observation_id":"obs_strange","kind":"other"}`,
	}, ",")
	corrections := `{"correction_id":"cor_one","target_observation_id":"obs_one","created_at":"2026-03-05T13:00:00Z","reason":"user_edit","changes":{"start_at":"2026-03-05T04:30:00Z"}},
		{"correction_id":"cor_two","target_observation_id":"obs_two","created_at":"2026-03-06T14:00:00Z","reason":"user_edit","changes":{"excluded":true}}`
	exported := `{"schema_version":"v1","generated_at":"2026-03-08T00:00:00Z","observation_set":{"schema_version":"v1","generated_at":"2026-03-08T00:00:00Z","observations":[` + nights + `]},
		"correction_set":{"schema_version":"v1","generated_at":"2026-03-08T00:00:00Z","corrections":[` + corrections + `]}}`
	found := read(t, file(t, "zeitboard-sleep-export.json", exported))
	if found.NeedsZone() || len(found.Unread) != 1 {
		t.Fatalf("read as %+v", found)
	}
	result := sleeps(t, found, "America/New_York")
	if len(result) != 2 {
		t.Fatalf("%d nights, want 2: one was left out", len(result))
	}
	wantSleep(t, result[0], "2026-03-05T04:30:00Z", "2026-03-05T12:00:00Z", "principal")
	if away := result[1].SourceOffset; away == nil || away.StartSeconds != 32400 {
		t.Fatalf("a night away lost its clock: %+v", result[1])
	}
	plain := `{"schema_version":"v1","generated_at":"2026-03-08T00:00:00Z","observations":[` + nights + `]}`
	if found := read(t, file(t, "nights.json", plain)); len(found.Nights) != 3 {
		t.Fatalf("%d nights in a plain list, want 3", len(found.Nights))
	}
}

func TestSaysWhyAFileCannotBeRead(t *testing.T) {
	for name, test := range map[string]struct {
		from string
		want error
	}{
		"photographs":     {archive(t, map[string]string{"photos/1.jpg": "\xff\xd8"}), ErrNoSleep},
		"an empty file":   {file(t, "empty.csv", "\n"), ErrNoSleep},
		"a picture":       {file(t, "night.csv", "\x89PNG\r\n\x1a\n\x00\x00"), ErrNoSleep},
		"other JSON":      {file(t, "settings.json", `{"theme":"dark"}`), ErrNoSleep},
		"a word document": {file(t, "sleep.xlsx", "PK\x03\x04rest"), ErrSpreadsheet},
		"words":           {file(t, "notes.txt", "Slept badly.\nTired, again.\n"), ErrNoSleep},
		"another list":    {file(t, "sleep-2026-03-05.json", `[{"dateTime":"03/05/26 00:00:00","value":"0"}]`), errOtherLayout},
	} {
		if _, err := Read(test.from); !errors.Is(err, test.want) {
			t.Errorf("%s: %v, want %v", name, err, test.want)
		}
	}
	for name, from := range map[string]string{
		"half a ZIP": file(t, "takeout.zip", "PK\x03\x04half"),
		"nothing":    filepath.Join(t.TempDir(), "gone.zip"),
	} {
		if _, err := Read(from); err == nil || !strings.HasSuffix(err.Error(), ".") {
			t.Errorf("%s: %v, want a sentence", name, err)
		}
	}
}

func TestKeepsTheRestOfABrokenFile(t *testing.T) {
	cut := fitbitMonth[:strings.LastIndex(fitbitMonth, `"logId"`)+20]
	strange := `[{"logId":1,"startTime":"2026-03-04T23:00:00.000","endTime":"2026-03-05T07:00:00.000"},{"logId":2,"startTime":5},{"logId":3,"startTime":"yesterday","endTime":"today"},
		{"logId":4,"startTime":"2026-03-07T07:00:00.000","endTime":"2026-03-06T23:00:00.000"},{"logId":5,"startTime":"2026-03-07T07:00:00.000","endTime":"2026-03-09T23:00:00.000"}]`
	if found := read(t, file(t, "sleep-2026-03-05.json", cut)); len(found.Nights) != 2 || len(found.Unread) != 1 {
		t.Fatalf("read as %+v", found)
	}
	found := read(t, file(t, "sleep-2026-03-05.json", strange))
	if len(found.Nights) != 1 || len(found.Unread) != 4 {
		t.Fatalf("read as %+v", found)
	}
	for _, unread := range found.Unread {
		if unread.Where == "" || !strings.HasSuffix(unread.Why, ".") {
			t.Fatalf("not a sentence: %+v", unread)
		}
	}
}

func TestAnHourThatComesTwiceIsSettledByHowLongTheSleepLasted(t *testing.T) {
	// On 1 November 2026 New York shows 1:30 twice.
	wall := func(text string) Moment {
		value, err := time.Parse("2006-01-02 15:04", text)
		if err != nil {
			t.Fatal(err)
		}
		return Moment{Wall: value}
	}
	night := Night{Start: wall("2026-11-01 01:30"), End: wall("2026-11-01 09:00")}
	for _, test := range []struct {
		lasted time.Duration
		start  string
	}{
		{8*time.Hour + 30*time.Minute, "2026-11-01T01:30:00-04:00"},
		{7*time.Hour + 30*time.Minute, "2026-11-01T01:30:00-05:00"},
		{0, "2026-11-01T01:30:00-04:00"},
	} {
		night.Lasted = test.lasted
		result := sleeps(t, File{Nights: []Night{night}}, "America/New_York")
		wantSleep(t, result[0], test.start, "2026-11-01T09:00:00-05:00", "principal")
	}
	// And on 8 March 2:30 does not come at all.
	skipped := Night{Start: wall("2026-03-08 02:30"), End: wall("2026-03-08 10:00")}
	result := sleeps(t, File{Nights: []Night{skipped}}, "America/New_York")
	wantSleep(t, result[0], "2026-03-08T03:30:00-04:00", "2026-03-08T10:00:00-04:00", "principal")
}

func TestNightsElsewhereAreReadOnThatClock(t *testing.T) {
	found := read(t, file(t, "sleep-2026-03-05.json", fitbitMonth))
	result := sleeps(t, found, "America/New_York", Place{Zone: "America/Chicago"}, Place{Zone: "Asia/Tokyo", From: "2026-03-06", Through: "2026-03-06"})
	wantSleep(t, result[0], "2026-03-04T23:41:30-06:00", "2026-03-05T07:55:00-06:00", "principal")
	wantSleep(t, result[2], "2026-03-06T13:00:00+09:00", "2026-03-06T20:30:00+09:00", "principal")
	if away := result[0].SourceOffset; away == nil || away.StartSeconds != -6*3600 || result[0].ZoneID != "America/New_York" {
		t.Fatalf("a night in Chicago is kept in New York's zone, on Chicago's clock: %+v", result[0])
	}
	for _, wrong := range []Place{{Zone: "Mars/Olympus"}, {Zone: "Asia/Tokyo", From: "2026-03-05"}, {Zone: "Asia/Tokyo", From: "2026-03-05", Through: "2026-03-01"}} {
		if _, err := found.Sleeps("America/New_York", []Place{wrong}); err == nil || !strings.HasSuffix(err.Error(), ".") {
			t.Fatalf("%+v: %v, want a sentence", wrong, err)
		}
	}
}

func TestLeavesOutWhatIsHereAlready(t *testing.T) {
	found := read(t, file(t, "sleep-2026-03-05.json", fitbitMonth))
	result := sleeps(t, found, "America/New_York")
	here := func(start, end string) domain.TimeRange {
		from, err := domain.NewZonedInstant(at(t, start), "America/New_York")
		if err != nil {
			t.Fatal(err)
		}
		to, err := domain.NewZonedInstant(at(t, end), "America/New_York")
		if err != nil {
			t.Fatal(err)
		}
		return domain.TimeRange{Start: from, End: to}
	}
	missing := Missing(result, []domain.TimeRange{
		here("2026-03-06T13:20:00-05:00", "2026-03-06T20:00:00-05:00"), // the phone's idea of the third
		here("2026-03-05T07:30:00-05:00", "2026-03-05T09:30:00-05:00"), // another sleep that touches the first
	})
	if len(missing) != 2 || !missing[0].StartAt.Equal(result[0].StartAt) || !missing[1].StartAt.Equal(result[1].StartAt) {
		t.Fatalf("missing %+v", missing)
	}
	if again := Missing(result, nil); len(again) != 3 {
		t.Fatalf("%d missing from nothing, want 3", len(again))
	}
}

func TestReadsNightsCopiedFromPaper(t *testing.T) {
	found := FromTyped([]TypedNight{{"2026-03-05", "23:40", "07:55"}, {"2026-03-07", "00:10", "08:05"}, {"2026-03-07", "15:00", "15:40"}, {"2026-03-08", "", "09:00"}})
	if len(found.Unread) != 1 || found.Unread[0].Where != "line 4" {
		t.Fatalf("unread %+v", found.Unread)
	}
	result := sleeps(t, found, "America/New_York", Place{Zone: "America/Chicago"})
	if len(result) != 3 || result[0].Provenance.EvidenceStatus != sleepv1.EvidenceUserReported {
		t.Fatalf("read as %+v", result)
	}
	wantSleep(t, result[0], "2026-03-05T23:40:00-06:00", "2026-03-06T07:55:00-06:00", "principal")
	wantSleep(t, result[1], "2026-03-07T00:10:00-06:00", "2026-03-07T08:05:00-06:00", "principal")
	wantSleep(t, result[2], "2026-03-07T15:00:00-06:00", "2026-03-07T15:40:00-06:00", "nap")
}
