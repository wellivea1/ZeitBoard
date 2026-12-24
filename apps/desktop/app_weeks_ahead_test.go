package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	calendarcore "non24.app/core/calendar"
	"non24.app/core/domain"
	"non24.app/core/estimation"
	"non24.app/core/outlook"
)

// A rhythm of 25 hours 24 minutes goes round the clock in about seventeen days,
// so within six weeks office hours are kept, lost and kept again.
func TestWeeksAheadSaysWhichDaysFitOfficeHours(t *testing.T) {
	app := newTestApp(t)
	seedDrift(t, app, 60, func(int) time.Duration { return 0 })
	location, err := time.LoadLocation(defaultZoneID)
	if err != nil {
		t.Fatal(err)
	}
	// Something booked three weeks out, in the middle of a night then.
	view, err := app.GetWeeksAhead(WeeksAheadInput{})
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != "available" || len(view.Choices) != 1 || view.HoursID != view.Choices[0].ID {
		t.Fatalf("view = %q, choices %+v, hours %q", view.Status, view.Choices, view.HoursID)
	}
	if len(view.Days) < 14 || len(view.Days) > weeksAheadDays {
		t.Fatalf("%d days", len(view.Days))
	}
	if view.Days[0].CivilDate != time.Now().In(location).Format(time.DateOnly) {
		t.Errorf("starts on %s, not today", view.Days[0].CivilDate)
	}
	seen := map[string]int{}
	for index, day := range view.Days {
		seen[day.Fit]++
		weekend := day.Weekday == 0 || day.Weekday == 6
		if weekend != (len(day.Open) == 0) || (weekend && day.Fit != "closed") {
			t.Errorf("%s, weekday %d, is open %v and %q", day.CivilDate, day.Weekday, day.Open, day.Fit)
		}
		if (day.Fit == "awake" || day.Fit == "part") != (day.AwakeLabel != "") {
			t.Errorf("%s is %q with the label %q", day.CivilDate, day.Fit, day.AwakeLabel)
		}
		if index > 0 && len(day.Bands) == 0 {
			t.Errorf("%s has no sleep on it", day.CivilDate)
		}
		for _, band := range day.Bands {
			if band.FromHour < 0 || band.ToHour > 24 || band.ToHour <= band.FromHour {
				t.Errorf("%s: band %+v", day.CivilDate, band)
			}
		}
	}
	if seen["awake"] == 0 || seen["asleep"]+seen["unsure"]+seen["part"] == 0 {
		t.Errorf("a rhythm that goes round the clock gives %v", seen)
	}
	if !strings.HasPrefix(view.Summary, "You are likely to be awake for most of the time they are open (Monday to Friday, 9:00 AM to 5:00 PM) ") {
		t.Errorf("summary = %q", view.Summary)
	}
	if !strings.HasPrefix(view.Basis, "On your own nights, forecasts made ") {
		t.Errorf("basis = %q", view.Basis)
	}

	// An event is judged where it falls: in a stretch that is likely sleep, and
	// in one that is likely waking.
	asleepAt, awakeAt := time.Time{}, time.Time{}
	for _, day := range view.Days[8:] {
		from, _ := time.ParseInLocation(time.DateOnly, day.CivilDate, location)
		for _, band := range day.Bands {
			if band.Kind == "asleep" && band.ToHour-band.FromHour >= 2 && asleepAt.IsZero() {
				asleepAt = from.Add(time.Duration((band.FromHour + 0.5) * float64(time.Hour))).Truncate(time.Minute)
			}
		}
		if day.Fit == "awake" && awakeAt.IsZero() {
			start, _, _ := strings.Cut(day.AwakeLabel, " – ")
			clock, err := time.Parse("3:04 PM", start)
			if err != nil {
				t.Fatalf("label %q", day.AwakeLabel)
			}
			awakeAt = from.Add(time.Duration(clock.Hour())*time.Hour + time.Duration(clock.Minute())*time.Minute)
		}
	}
	for title, at := range map[string]time.Time{"asleep": asleepAt, "awake": awakeAt} {
		if at.IsZero() {
			t.Fatalf("no day to put an event on that is %s", title)
		}
		if _, err := app.AddOwnerEvent(OwnerEventInput{Title: title, StartLocal: at.Format(time.RFC3339Nano), EndLocal: at.Add(time.Hour).Format(time.RFC3339Nano), ZoneID: defaultZoneID}); err != nil {
			t.Fatal(err)
		}
	}
	if view, err = app.GetWeeksAhead(WeeksAheadInput{}); err != nil {
		t.Fatal(err)
	}
	if len(view.Booked) != 2 {
		t.Fatalf("booked = %+v", view.Booked)
	}
	for _, booked := range view.Booked {
		if booked.Fit != booked.Title {
			t.Errorf("an event put where they are likely %s reads as %q", booked.Title, booked.Fit)
		}
	}

	anyTime, err := app.GetWeeksAhead(WeeksAheadInput{HoursID: "any"})
	if err != nil {
		t.Fatal(err)
	}
	if anyTime.HoursID != "any" || anyTime.Summary != "Your likely waking hours move about 85 minutes later each day." {
		t.Errorf("any time of day: %q, %q", anyTime.HoursID, anyTime.Summary)
	}
}

func TestWeeksAheadIsWithheldAsHomeIs(t *testing.T) {
	app := newTestApp(t)
	view, err := app.GetWeeksAhead(WeeksAheadInput{})
	if err != nil || view.Status != "unavailable" || view.Message != nightsNeeded {
		t.Errorf("with nothing recorded: %q %q, %v", view.Status, view.Message, err)
	}
	stale := newTestApp(t)
	seedSleepEntriesEndingAt(t, stale, 20, 5*24*time.Hour)
	view, err = stale.GetWeeksAhead(WeeksAheadInput{})
	if err != nil || view.Status != "unavailable" || !strings.Contains(view.Message, "too old") {
		t.Errorf("on old records: %q %q, %v", view.Status, view.Message, err)
	}
}

// What the ranges rest on is said as it was found: how far ahead these nights
// can speak for, and how near forecasts came at that distance.
func TestWeeksAheadSaysWhatItsRangesRestOn(t *testing.T) {
	estimate := domain.PhaseEstimate{ObservedCycleLength: 25*time.Hour + 30*time.Minute}
	ranges := func(cycles int) []time.Duration {
		either := make([]time.Duration, cycles)
		for index := range either {
			either[index] = time.Duration(index+3) * 40 * time.Minute
		}
		return either
	}
	for _, example := range []struct {
		basis estimation.AheadBasis
		want  string
	}{
		{estimation.AheadBasis{Either: ranges(7)}, "The ranges are cautious, and narrow as you record more nights."},
		{estimation.AheadBasis{Either: ranges(7), MeasuredCycles: 7, Held: "four times in five"}, "On your own nights, forecasts made 7 days ahead were within about 6 hours, four times in five."},
		{estimation.AheadBasis{Either: ranges(30), MeasuredCycles: 16, Held: "nine times in ten"}, "On your own nights, forecasts made 17 days ahead were within about 12 hours, nine times in ten."},
	} {
		if _, rests := weeksAheadReach(WeeksAheadDTO{}, estimate, example.basis); rests != example.want {
			t.Errorf("%d cycles, %d measured:\n%q\nwant %q", len(example.basis.Either), example.basis.MeasuredCycles, rests, example.want)
		}
	}
	if _, rests := weeksAheadReach(WeeksAheadDTO{}, estimate, estimation.AheadBasis{Either: []time.Duration{50 * time.Minute, 70 * time.Minute}, MeasuredCycles: 2, Held: "four times in five"}); !strings.Contains(rests, "were within about an hour, ") {
		t.Errorf("a steady rhythm: %q", rests)
	}
}

// At ten past three, someone who can be rung until four can be rung for all that
// is left of it. The day's strip said that it could go either way, because fifty
// minutes are less than the hour it asks of a whole day.
func TestTheEndOfTodayIsJudgedByWhatIsLeft(t *testing.T) {
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	at := func(hour, minute int) domain.ZonedInstant {
		return domain.ZonedInstant{UTC: day.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute), ZoneID: "UTC"}
	}
	awake := []outlook.Segment{{Presence: outlook.PresenceAwake, Interval: domain.TimeRange{Start: at(1, 0), End: at(20, 0)}}}
	open := []domain.TimeRange{{Start: at(5, 0), End: at(16, 0)}}
	for _, example := range []struct {
		now        domain.ZonedInstant
		fit, label string
	}{
		{at(8, 0), "awake", "8:00 AM – 4:00 PM"},
		{at(15, 10), "awake", "3:15 PM – 4:00 PM"},
		{at(15, 55), "closed", ""},
		{at(16, 30), "closed", ""},
	} {
		if got := weeksAheadDay(day, awake, open, false, example.now.UTC); got.Fit != example.fit || got.AwakeLabel != example.label {
			t.Errorf("at %s the day is %q, %q; want %q, %q", example.now.UTC.Format("15:04"), got.Fit, got.AwakeLabel, example.fit, example.label)
		}
	}
}

// Measure rendering the same forecast when changing the hours to fit.
func BenchmarkWeeksAheadCalendar(b *testing.B) {
	app := newTestApp(b)
	seedDrift(b, app, 60, func(int) time.Duration { return 0 })
	ctx := b.Context()
	now := app.currentTime().UTC().Truncate(time.Minute)
	state, err := app.localEstimate(ctx, now)
	if err != nil {
		b.Fatal(err)
	}
	estimate, _, err := (estimation.RobustEstimator{}).EstimateAhead(ctx, state.Sessions, now, weeksAheadCycles)
	if err != nil {
		b.Fatal(err)
	}
	hours := app.weeksAheadHours("", &WeeksAheadDTO{})
	b.ReportAllocs()
	for b.Loop() {
		view := WeeksAheadDTO{}
		if err := app.fillWeeksAhead(ctx, &view, estimate, state, hours, now); err != nil {
			b.Fatal(err)
		}
	}
}

func TestAheadCalendarSplitsAtTheViewersMidnight(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	friday := time.Date(2026, 3, 6, 0, 0, 0, 0, zone)
	saturday := friday.AddDate(0, 0, 1)
	c := aheadCalendar{today: friday, now: friday, end: friday.AddDate(0, 0, 4).Add(3 * time.Hour),
		events: []calendarcore.Event{
			{Title: "Overnight", StartAt: saturday.Add(-time.Hour), EndAt: saturday.Add(30 * time.Minute)},
			{Title: "Midnight", StartAt: saturday, EndAt: saturday},
			{Title: "All day", StartAt: friday, EndAt: saturday, AllDay: true},
		}}
	// London stays on GMT as New York changes its clocks on Sunday.
	hours := domain.OpenHours{ZoneID: "Europe/London", Days: []domain.OpenDay{
		{Day: time.Saturday, StartLocal: "04:00", EndLocal: "06:00"},
		{Day: time.Monday, StartLocal: "04:00", EndLocal: "06:00"},
	}}
	days, err := c.days(&hours)
	if err != nil || len(days) != 4 {
		t.Fatalf("got %d complete days, %v", len(days), err)
	}
	for i, want := range [][]WeeksAheadSpanDTO{
		{{FromHour: 23, ToHour: 24}}, {{FromHour: 0, ToHour: 1}}, {}, {{FromHour: 0, ToHour: 2}},
	} {
		if !slices.Equal(days[i].Open, want) {
			t.Errorf("day %d hours: %+v, want %+v", i, days[i].Open, want)
		}
	}
	if !slices.Equal(days[0].Events, []WeeksAheadSpanDTO{{FromHour: 23, ToHour: 24, Title: "Overnight"}}) ||
		!slices.Equal(days[1].Events, []WeeksAheadSpanDTO{{FromHour: 0, ToHour: 0.5, Title: "Overnight"}, {FromHour: 0, ToHour: 0.25, Title: "Midnight"}}) {
		t.Errorf("events across midnight: %+v / %+v", days[0].Events, days[1].Events)
	}
}

func TestWeeksAheadKeepsBothSidesOfTheRepeatedHour(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 11, 1, 0, 0, 0, 0, zone)
	// 01:45 EDT to 01:15 EST. A backwards span is dropped by the chart.
	start, end := day.Add(105*time.Minute), day.Add(135*time.Minute)
	c := aheadCalendar{today: day, now: day, end: day.AddDate(0, 0, 1),
		events:   []calendarcore.Event{{Title: "Late", StartAt: start, EndAt: end}},
		segments: []outlook.Segment{{Presence: outlook.PresenceAsleep, Interval: domain.TimeRange{Start: domain.ZonedInstant{UTC: start.UTC()}, End: domain.ZonedInstant{UTC: end.UTC()}}}},
	}
	days, err := c.days(nil)
	if err != nil || len(days) != 1 {
		t.Fatalf("days %+v, %v", days, err)
	}
	if !slices.Equal(days[0].Events, []WeeksAheadSpanDTO{{FromHour: 1.75, ToHour: 2, Title: "Late"}, {FromHour: 1, ToHour: 1.25, Title: "Late"}}) ||
		!slices.Equal(days[0].Bands, []WeeksAheadBandDTO{{FromHour: 1.75, ToHour: 2, Kind: "asleep"}, {FromHour: 1, ToHour: 1.25, Kind: "asleep"}}) {
		t.Errorf("repeated hour: %+v", days[0])
	}
}
