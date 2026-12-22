package main

import (
	"strings"
	"testing"
	"time"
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
