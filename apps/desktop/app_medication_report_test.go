package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"non24.app/core/domain"
	"non24.app/core/estimation"
	storage "non24.app/core/storage/sqlite"
)

func TestMedicationClinicianReportUsesRealRecordsAndEnforcesRedaction(t *testing.T) {
	app := newTestApp(t)
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	app.nowFn = func() time.Time { return now }
	startedAt := time.Date(2026, 7, 1, 18, 0, 0, 0, time.UTC)
	seedAssociationSleep(t, app, startedAt)

	created, err := app.AddMedication(MedicationInput{
		Label:         "Private & clinical label",
		Form:          "tablet",
		StrengthLabel: "private strength",
		StartedLocal:  startedAt.Format("2006-01-02T15:04"),
		StartedZoneID: "UTC",
	})
	if err != nil {
		t.Fatal(err)
	}
	medication := created.Medications[0]
	if medication.StartedAt != startedAt.Format(time.RFC3339) || medication.StartedLocal != "2026-07-01T18:00" || medication.StartedZoneID != "UTC" {
		t.Fatalf("start marker projection = %#v", medication)
	}

	for _, input := range []MedicationEventInput{
		{MedicationID: medication.MedicationID, DoseLocal: "2026-07-01T20:00", ZoneID: "UTC", Status: storage.MedicationEventTaken, Scheduled: true, Note: "<private taken note>"},
		{MedicationID: medication.MedicationID, DoseLocal: "2026-07-02T20:10", ZoneID: "UTC", Status: storage.MedicationEventSkipped, Scheduled: true, Note: "private skipped note"},
		{MedicationID: medication.MedicationID, DoseLocal: "2026-07-03T20:20", ZoneID: "UTC", Status: storage.MedicationEventTaken, Scheduled: false, Note: "private as-needed note"},
	} {
		if _, err := app.LogMedicationEvent(input); err != nil {
			t.Fatal(err)
		}
	}
	_, err = app.LogMedicationEvent(MedicationEventInput{
		MedicationID: medication.MedicationID,
		DoseLocal:    "2026-07-04T20:30",
		ZoneID:       "UTC",
		Status:       storage.MedicationEventTaken,
		Scheduled:    true,
		Note:         "private excluded note",
	})
	if err != nil {
		t.Fatal(err)
	}
	excludedEvent := doseHistory(t, app)[0]
	if _, err := app.CorrectMedicationEvent(MedicationEventCorrectionInput{
		EventID: excludedEvent.EventID, DoseLocal: excludedEvent.DoseLocal, ZoneID: excludedEvent.ZoneID,
		Status: excludedEvent.Status, Scheduled: excludedEvent.Scheduled, Note: excludedEvent.Note, Excluded: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.AddRhythmMarker(RhythmMarkerInput{
		Kind: storage.RhythmMarkerForcedSchedule, StartLocal: "2026-07-01T19:00", EndLocal: "2026-07-02T03:00", ZoneID: "UTC", Note: "private light intervention context",
	}); err != nil {
		t.Fatal(err)
	}

	input := MedicationClinicalReportInput{
		RangeMode: "custom", FromDate: "2026-06-24", ToDate: "2026-07-09", ZoneID: "UTC", DayStartHour: 18,
		IncludeMedication: true, IncludeRhythmContext: true,
	}
	report, err := app.GetMedicationClinicianReport(input)
	if err != nil {
		t.Fatal(err)
	}
	if report.Status != "partial" || report.Summary.CalendarRows != 16 || report.Summary.MedicationEvents != 3 || report.Summary.NoDataRows != 3 {
		t.Fatalf("report summary = %#v", report.Summary)
	}
	if report.Summary.RecordedScheduled != 2 || report.Summary.RecordedTaken != 1 || report.Summary.RecordedSkipped != 1 || report.Summary.ExcludedEvents != 1 {
		t.Fatalf("recorded adherence counts = %#v", report.Summary)
	}
	if len(report.Adherence) != 1 || report.Adherence[0].MedicationLabel != "Medication 1" || !strings.Contains(report.Adherence[0].Summary, "A dose nobody recorded is not counted as missed") {
		t.Fatalf("adherence summary = %#v", report.Adherence)
	}
	if len(report.Associations) != 1 || report.Associations[0].Status != "available" || len(report.Associations[0].Context) != 1 {
		t.Fatalf("association = %#v", report.Associations)
	}
	if !strings.Contains(report.Associations[0].Message, "does not show that the medication caused it") || report.Associations[0].Context[0].Note != "" {
		t.Fatalf("association boundary = %#v", report.Associations[0])
	}
	if !reportLegendHas(report.Actogram.Legend, "medication_taken") || !reportLegendHas(report.Actogram.Legend, "medication_skipped") || !reportLegendHas(report.Actogram.Legend, "medication_start") || !reportLegendHas(report.Actogram.Legend, "context_forced_schedule") || reportLegendHas(report.Actogram.Legend, "forecast") {
		t.Fatalf("report legend = %#v", report.Actogram.Legend)
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), `"zoneId"`) {
		t.Fatal("redacted report retained an IANA location identifier")
	}
	for _, private := range []string{"Private & clinical label", "private strength", "private taken note", "private skipped note", "private light intervention context"} {
		if strings.Contains(string(encoded), private) {
			t.Fatalf("redacted report leaked %q", private)
		}
	}
	if _, err := app.ExportMedicationClinicianReport(MedicationClinicalReportExportInput{Report: input, Confirmation: "export"}); err == nil {
		t.Fatal("clinician export accepted the wrong confirmation")
	}
	exported, err := app.ExportMedicationClinicianReport(MedicationClinicalReportExportInput{Report: input, Confirmation: "EXPORT"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(exported.FileName, ".html") || !strings.Contains(exported.HTML, "@page") || !strings.Contains(exported.HTML, "default-src 'none'") || !strings.Contains(exported.HTML, `class="drift-band"`) || strings.Contains(exported.HTML, "<script") {
		t.Fatalf("printable export boundary was not preserved: %q", exported.FileName)
	}
	if strings.TrimSpace(exported.HTML) != exported.HTML {
		t.Fatal("printable export was not returned as a canonical HTML document")
	}
	if !strings.Contains(exported.HTML, "The chart as text, one day to a row") ||
		!strings.Contains(exported.HTML, "Clinician&#39;s instructions") {
		t.Fatal("printable export omitted its full chart alternative or mandatory redaction")
	}
	for _, private := range []string{"Private & clinical label", "private taken note", "private light intervention context"} {
		if strings.Contains(exported.HTML, private) {
			t.Fatalf("redacted HTML leaked %q", private)
		}
	}

	input.IncludeMedicationLabels = true
	input.IncludeMedicationNotes = true
	input.IncludeRhythmContextNotes = true
	privateExport, err := app.ExportMedicationClinicianReport(MedicationClinicalReportExportInput{Report: input, Confirmation: "EXPORT"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(privateExport.HTML, "Private &amp; clinical label") || !strings.Contains(privateExport.HTML, "&lt;private taken note&gt;") || !strings.Contains(privateExport.HTML, "private light intervention context") {
		t.Fatal("explicitly included private report fields were missing or not HTML-escaped")
	}
}

// Found by using the app: a report made at 3 PM called that day "none
// recorded", though its row, from 6 PM on, had not begun.
func TestAReportDoesNotCallTonightADayWithoutRecords(t *testing.T) {
	app := newTestApp(t)
	app.nowFn = func() time.Time { return time.Date(2026, 7, 3, 15, 0, 0, 0, time.UTC) }
	if _, err := app.AddSleepEntry(SleepEntryInput{StartLocal: "2026-07-01T22:00", EndLocal: "2026-07-02T06:00", ZoneID: "UTC", Classification: storage.SleepClassificationPrincipal}); err != nil {
		t.Fatal(err)
	}
	report, err := app.GetMedicationClinicianReport(MedicationClinicalReportInput{RangeMode: "custom", FromDate: "2026-07-01", ToDate: "2026-07-03", ZoneID: "UTC", DayStartHour: 18})
	if err != nil {
		t.Fatal(err)
	}
	rows := report.Actogram.Rows
	if len(rows) != 3 || rows[0].NoData || !rows[1].NoData || rows[2].NoData {
		t.Fatalf("days without records = %v, %v, %v; want only the second", rows[0].NoData, rows[1].NoData, rows[2].NoData)
	}
	if report.Summary.NoDataRows != 1 || report.Message != "1 of 3 days has no recorded sleep, and is shown empty." {
		t.Fatalf("counted %d and said %q", report.Summary.NoDataRows, report.Message)
	}
	html, err := renderMedicationClinicalReportHTML(report)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(html, ">none recorded<") != 1 || strings.Count(html, "<td>No recorded sleep</td>") != 1 || strings.Count(html, "<td>Not yet</td>") != 1 {
		t.Fatal("the printed report does not tell a day without records from one still to come")
	}
}

// The printed key drew naps like nights and every dose in one colour, so a
// clinician could not tell a dose taken from one skipped.
func TestThePrintedKeyDrawsEachMarkAsTheChartDoes(t *testing.T) {
	kinds := []string{"sleep_observed", "sleep_inferred", "sleep_nap", "forecast", "medication_taken", "medication_skipped", "medication_start", "context_travel"}
	var report MedicationClinicalReportDTO
	for _, kind := range kinds {
		report.Actogram.Legend = append(report.Actogram.Legend, MedicationClinicalLegendDTO{Kind: kind, Label: "Key to " + kind})
	}
	report.Actogram.Rows = []MedicationClinicalActogramRowDTO{{CivilDate: "2026-07-01", DayLabel: "01 Wed", MonthLabel: "July 2026"}}
	html, err := renderMedicationClinicalReportHTML(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range kinds {
		drawn := `<line class="annotation ` + kind + `"`
		if kind == "forecast" || strings.HasPrefix(kind, "sleep_") {
			drawn = `<rect class="` + kind + `"`
		}
		key := strings.Index(html, "Key to "+kind)
		if key < 0 || !strings.Contains(html[max(0, key-200):key], drawn) {
			t.Errorf("the key to %s is not drawn as it is in the chart", kind)
		}
		if !strings.Contains(html, "."+kind+" {") && !strings.Contains(html, "."+kind+",") {
			t.Errorf("%s has no style of its own", kind)
		}
	}
}

func TestMedicationClinicianReportSixPMAnchorKeepsOvernightSleepOnOneRow(t *testing.T) {
	app := newTestApp(t)
	app.nowFn = func() time.Time { return time.Date(2026, 7, 5, 12, 0, 0, 0, time.UTC) }
	if _, err := app.AddSleepEntry(SleepEntryInput{StartLocal: "2026-07-01T22:00", EndLocal: "2026-07-02T06:00", ZoneID: "UTC", Classification: storage.SleepClassificationPrincipal}); err != nil {
		t.Fatal(err)
	}
	report, err := app.GetMedicationClinicianReport(MedicationClinicalReportInput{RangeMode: "custom", FromDate: "2026-07-01", ToDate: "2026-07-02", ZoneID: "UTC", DayStartHour: 18})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Actogram.Rows[0].Sleep) != 1 || len(report.Actogram.Rows[1].Sleep) != 0 {
		t.Fatalf("overnight sleep split across clinical rows: %#v", report.Actogram.Rows)
	}
	segment := report.Actogram.Rows[0].Sleep[0]
	if segment.StartPercent != 16.67 || segment.WidthPercent != 33.33 {
		t.Fatalf("overnight civil placement = %#v", segment)
	}
}

func TestMedicationClinicianReportDoublePlotShowsEachDayThenTheNext(t *testing.T) {
	app := newTestApp(t)
	app.nowFn = func() time.Time { return time.Date(2026, 7, 5, 12, 0, 0, 0, time.UTC) }
	// A rhythm running an hour later each day.
	for _, night := range [][2]string{
		{"2026-07-01T22:00", "2026-07-02T06:00"},
		{"2026-07-02T23:00", "2026-07-03T07:00"},
		{"2026-07-04T00:00", "2026-07-04T08:00"},
	} {
		if _, err := app.AddSleepEntry(SleepEntryInput{StartLocal: night[0], EndLocal: night[1], ZoneID: "UTC", Classification: storage.SleepClassificationPrincipal}); err != nil {
			t.Fatal(err)
		}
	}
	input := MedicationClinicalReportInput{RangeMode: "custom", FromDate: "2026-07-01", ToDate: "2026-07-03", ZoneID: "UTC", DayStartHour: 18}
	single, err := app.GetMedicationClinicianReport(input)
	if err != nil {
		t.Fatal(err)
	}
	input.Orientation = "48h"
	double, err := app.GetMedicationClinicianReport(input)
	if err != nil {
		t.Fatal(err)
	}
	if single.Actogram.Orientation != "24h" || double.Actogram.Orientation != "48h" || double.Range.Orientation != "48h" {
		t.Fatalf("orientation = %q / %q", single.Actogram.Orientation, double.Actogram.Orientation)
	}
	// The same days and counts; only the drawing changes.
	if double.Summary != single.Summary || len(double.Actogram.Rows) != len(single.Actogram.Rows) {
		t.Fatalf("summary changed: %#v vs %#v", double.Summary, single.Summary)
	}
	if got := double.Actogram.AxisLabels; len(got) != 9 || got[0] != got[4] || got[4] != got[8] {
		t.Fatalf("axis = %v", got)
	}
	for index, row := range double.Actogram.Rows {
		own, repeated := []MedicationClinicalSleepSegmentDTO{}, []MedicationClinicalSleepSegmentDTO{}
		for _, segment := range row.Sleep {
			if segment.Repeat {
				repeated = append(repeated, segment)
			} else {
				own = append(own, segment)
			}
		}
		// The left half is the row's own day at half scale...
		if len(own) != len(single.Actogram.Rows[index].Sleep) {
			t.Fatalf("row %d own segments = %#v", index, own)
		}
		for i, segment := range own {
			want := single.Actogram.Rows[index].Sleep[i]
			if segment.StartPercent != roundReportPercent(want.StartPercent/2) || segment.WidthPercent != roundReportPercent(want.WidthPercent/2) {
				t.Fatalf("row %d left half = %#v, from %#v", index, segment, want)
			}
		}
		// ...and the right half repeats the next row, except past the range.
		wantRepeated := 0
		if index+1 < len(single.Actogram.Rows) {
			wantRepeated = len(single.Actogram.Rows[index+1].Sleep)
		}
		if len(repeated) != wantRepeated {
			t.Fatalf("row %d repeated %d segments, want %d", index, len(repeated), wantRepeated)
		}
		for _, segment := range repeated {
			if segment.StartPercent < 50 || segment.StartPercent+segment.WidthPercent > 100.01 {
				t.Fatalf("row %d right half = %#v", index, segment)
			}
		}
	}

	// The export draws the double plot and describes each night once.
	html, err := renderMedicationClinicalReportHTML(double)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `class="track double"`) || !strings.Contains(html, ", and shows two days") {
		t.Fatal("export does not draw the double plot")
	}
	// Nine hours on the axis, each over its rule: midnight a quarter of a day in.
	// Bars, marks and hours are all placed in shares of the row, as the rules
	// are. On a scale of their own they were squeezed into the middle of a wide
	// page, and the rules marked the wrong hours.
	if strings.Count(html, "<text x=") != 9 || strings.Contains(html, `viewBox="0 0 240`) ||
		!strings.Contains(html, `<text x="12.5%" y="7pt" text-anchor="middle">12 AM</text>`) || !strings.Contains(html, `<text x="50%" y="7pt" text-anchor="middle">6 PM</text>`) {
		t.Fatal("export axis labels are not placed on their hours")
	}
	table := html[strings.Index(html, "<table"):]
	if n := strings.Count(table, "Jul 2, 11:00 PM UTC to"); n != 1 {
		t.Fatalf("text alternative lists the second night %d times", n)
	}

	input.Orientation = "72h"
	if _, err := app.GetMedicationClinicianReport(input); err == nil {
		t.Fatal("accepted an unsupported orientation")
	}
}

func TestMedicationClinicianReportDriftUsesOnlySelectedRange(t *testing.T) {
	app := newTestApp(t)
	app.nowFn = func() time.Time { return time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC) }
	for _, series := range []struct {
		start  time.Time
		drift  time.Duration
		prefix string
	}{
		{start: time.Date(2026, 6, 1, 22, 0, 0, 0, time.UTC), drift: 30 * time.Minute, prefix: "June"},
		{start: time.Date(2026, 7, 1, 22, 0, 0, 0, time.UTC), drift: 50 * time.Minute, prefix: "July"},
	} {
		for index := 0; index < 7; index++ {
			start := series.start.Add(time.Duration(index) * (24*time.Hour + series.drift))
			if _, err := app.AddSleepEntry(SleepEntryInput{
				StartLocal: start.Format("2006-01-02T15:04"),
				EndLocal:   start.Add(8 * time.Hour).Format("2006-01-02T15:04"),
				ZoneID:     "UTC", Classification: storage.SleepClassificationPrincipal,
			}); err != nil {
				t.Fatalf("seed %s range: %v", series.prefix, err)
			}
		}
	}

	report, err := app.GetMedicationClinicianReport(MedicationClinicalReportInput{
		RangeMode: "custom", FromDate: "2026-06-01", ToDate: "2026-06-12", ZoneID: "UTC", DayStartHour: 18,
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Drift.Status != "estimated" || !strings.Contains(report.Drift.SlopeLabel, "30 minutes later") || len(report.Drift.Points) != 7 {
		t.Fatalf("selected-range drift = %#v", report.Drift)
	}
	for _, point := range report.Drift.Points {
		if point.CivilDate < "2026-06-01" || point.CivilDate > "2026-06-12" {
			t.Fatalf("out-of-range drift point = %#v", point)
		}
	}
}

func TestMedicationClinicianReportAssociationDoesNotReadBeyondSelectedRange(t *testing.T) {
	app := newTestApp(t)
	app.nowFn = func() time.Time { return time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC) }
	startedAt := time.Date(2026, 7, 1, 18, 0, 0, 0, time.UTC)
	seedAssociationSleep(t, app, startedAt)
	if _, err := app.AddMedication(MedicationInput{
		Label: "Range boundary", StartedLocal: "2026-07-01T18:00", StartedZoneID: "UTC",
	}); err != nil {
		t.Fatal(err)
	}
	for _, marker := range []RhythmMarkerInput{
		{Kind: storage.RhythmMarkerIllness, StartLocal: "2026-06-28T19:00", ZoneID: "UTC", Note: "outside selected range"},
		{Kind: storage.RhythmMarkerDisruption, StartLocal: "2026-07-01T19:00", ZoneID: "UTC", Note: "inside selected range"},
	} {
		if _, err := app.AddRhythmMarker(marker); err != nil {
			t.Fatal(err)
		}
	}

	report, err := app.GetMedicationClinicianReport(MedicationClinicalReportInput{
		RangeMode: "custom", FromDate: "2026-06-29", ToDate: "2026-07-03", ZoneID: "UTC", DayStartHour: 18,
		IncludeMedication: true, IncludeRhythmContext: true, IncludeRhythmContextNotes: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Associations) != 1 {
		t.Fatalf("associations = %#v", report.Associations)
	}
	association := report.Associations[0]
	if association.Status != estimation.TemporalAssociationInsufficient || association.Before.EpisodeCount >= 5 || association.After.EpisodeCount >= 5 {
		t.Fatalf("range-limited association = %#v", association)
	}
	if len(association.Context) != 1 || association.Context[0].Note != "inside selected range" {
		t.Fatalf("range-limited context = %#v", association.Context)
	}
}

func TestMedicationClinicianReportCivilRowsHonorDSTLength(t *testing.T) {
	for _, test := range []struct {
		name string
		date string
		want time.Duration
	}{
		{name: "spring forward", date: "2026-03-07", want: 23 * time.Hour},
		{name: "fall back", date: "2026-10-31", want: 25 * time.Hour},
	} {
		t.Run(test.name, func(t *testing.T) {
			reportRange, err := resolveMedicationReportRange(MedicationClinicalReportInput{
				RangeMode: "custom", FromDate: test.date, ToDate: test.date,
				ZoneID: "America/New_York", DayStartHour: 18,
			}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), nil, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := reportRange.endAt.Sub(reportRange.startAt); got != test.want {
				t.Fatalf("civil row duration = %v, want %v", got, test.want)
			}
		})
	}
}

func TestMedicationReportOverlappingRowsUseDSTBoundaries(t *testing.T) {
	starts := []time.Time{
		time.Date(2026, 3, 7, 23, 0, 0, 0, time.UTC),
		time.Date(2026, 3, 8, 22, 0, 0, 0, time.UTC),
		time.Date(2026, 3, 9, 22, 0, 0, 0, time.UTC),
		time.Date(2026, 3, 10, 22, 0, 0, 0, time.UTC),
	}
	tests := []struct {
		name                string
		start, end          time.Time
		wantFirst, wantLast int
	}{
		{name: "clipped at report start", start: starts[0].Add(-time.Hour), end: starts[0].Add(time.Hour), wantFirst: 0, wantLast: 1},
		{name: "crosses short DST row", start: starts[0].Add(22 * time.Hour), end: starts[1].Add(time.Hour), wantFirst: 0, wantLast: 2},
		{name: "ends at row boundary", start: starts[0].Add(time.Hour), end: starts[1], wantFirst: 0, wantLast: 1},
		{name: "outside before report", start: starts[0].Add(-2 * time.Hour), end: starts[0].Add(-time.Hour)},
		{name: "outside after report", start: starts[3], end: starts[3].Add(time.Hour)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			first, last := medicationReportOverlappingRows(starts, test.start, test.end)
			if first != test.wantFirst || last != test.wantLast {
				t.Fatalf("indexes = [%d,%d), want [%d,%d)", first, last, test.wantFirst, test.wantLast)
			}
		})
	}
}

func seedAssociationSleep(t *testing.T, app *App, startedAt time.Time) {
	t.Helper()
	beforeStart := startedAt.Add(-6 * (24*time.Hour + 50*time.Minute))
	for _, series := range []struct {
		start  time.Time
		count  int
		period time.Duration
	}{
		{start: beforeStart, count: 6, period: 24*time.Hour + 50*time.Minute},
		{start: startedAt, count: 6, period: 24*time.Hour + 10*time.Minute},
	} {
		for index := 0; index < series.count; index++ {
			start := series.start.Add(time.Duration(index) * series.period)
			if _, err := app.AddSleepEntry(SleepEntryInput{
				StartLocal: start.Format("2006-01-02T15:04"), EndLocal: start.Add(8 * time.Hour).Format("2006-01-02T15:04"),
				ZoneID: "UTC", Classification: storage.SleepClassificationPrincipal,
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func reportLegendHas(legend []MedicationClinicalLegendDTO, kind string) bool {
	for _, item := range legend {
		if item.Kind == kind {
			return true
		}
	}
	return false
}

func TestMedicationStartedValuesRejectFutureAndIncompletePairs(t *testing.T) {
	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	if _, _, err := medicationStartedValues("2026-06-01T08:00", "", now); err == nil {
		t.Fatal("incomplete start pair was accepted")
	}
	if _, _, err := medicationStartedValues("2026-07-02T08:00", "UTC", now); err == nil {
		t.Fatal("future start was accepted")
	}
	started, zoneID, err := medicationStartedValues("2026-06-01T08:00", "UTC", now)
	if err != nil || started == nil || zoneID != "UTC" || !started.Equal(time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("valid start = %v, %q, %v", started, zoneID, err)
	}
	if _, err := domain.NewZonedInstant(*started, zoneID); err != nil {
		t.Fatal(err)
	}
}
