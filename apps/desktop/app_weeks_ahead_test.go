package main

import (
	"strings"
	"testing"
	"time"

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
	if !strings.HasPrefix(view.Basis, "Checked against your own nights:") {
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
// can speak for, how near forecasts came at that distance, and what lies past it.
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
		{estimation.AheadBasis{Either: ranges(7)}, "There are too few of your nights yet to check the forecast against, so the ranges are cautious. They narrow as you record more."},
		{estimation.AheadBasis{Either: ranges(7), MeasuredCycles: 7, Held: "four times in five"}, "Checked against your own nights: forecasts made 7 days ahead were within about 6 hours, four times in five."},
		{estimation.AheadBasis{Either: ranges(30), MeasuredCycles: 16, Held: "nine times in ten"}, "Checked against your own nights: forecasts made 17 days ahead were within about 12 hours, nine times in ten. Past that the ranges are cautious, and narrow as you record more."},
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
