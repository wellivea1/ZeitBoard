//go:build evaluation

package main

import (
	"flag"
	"fmt"
	"testing"
	"time"

	storage "non24.app/core/storage/sqlite"
)

var evalProfile = flag.String("profile", "", "an empty data folder to fill with a made-up person's records, up to now")

// TestMakeProfile fills a data folder for the running window: the person the
// window's part of the evaluation is done as. ZEITBOARD_DATA_DIR then names it.
// Like the situations, nothing in it is anyone's.
func TestMakeProfile(t *testing.T) {
	if *evalProfile == "" {
		t.Skip("making a profile needs -profile")
	}
	t.Setenv("ZEITBOARD_DATA_DIR", *evalProfile)
	store, _, err := openDesktopStore()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	home, err := time.LoadLocation(newYork)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(home).Truncate(time.Minute)
	app := newAppWithStore(store, nil)
	app.configDir = *evalProfile
	app.nowFn = func() time.Time { return now }
	systemZone = func() string { return newYork }
	m := &made{t: t, app: app, now: now, home: home}
	kept, err := store.ListTasks(t.Context())
	m.must(err)
	if len(kept) > 0 {
		t.Fatal("that folder already holds a profile")
	}

	m.nights(60, now.Add(-3*time.Hour), 24*time.Hour+35*time.Minute)
	weekdays := []int{1, 2, 3, 4, 5}
	m.task("Paperwork", 90, TaskInput{})
	m.task("Groceries", 45, TaskInput{})
	m.task("Tax return", 120, TaskInput{LatestFinishLocal: m.on(3, "23:30").Format("2006-01-02T15:04")})
	m.task("Read the lease", 40, TaskInput{})
	m.task("Fix the kitchen tap", 60, TaskInput{})
	m.task("Call the pharmacy", 15, TaskInput{OpenHours: &TaskOpenHoursDTO{ZoneID: newYork, Hours: weekdayHours("09:00", "18:00", weekdays...)}})
	m.task("Call the insurance company", 25, TaskInput{OpenHours: &TaskOpenHoursDTO{ZoneID: newYork, Hours: weekdayHours("09:00", "17:00", weekdays...)}})
	m.event("Dentist", m.on(1, "10:00"), 30)
	m.event("Choir practice", m.on(1, "18:00"), 90)
	m.event("Call with Priya", m.on(2, "16:00"), 60)
	m.event("Theatre", m.on(10, "19:00"), 150)
	m.people(
		ReachingContactDTO{Label: "Pharmacy", ZoneID: newYork, Hours: weekdayHours("09:00", "18:00", 1, 2, 3, 4, 5, 6)},
		ReachingContactDTO{Label: "Mum", ZoneID: "Europe/London", Hours: everyDay("10:00", "21:00")},
	)
	evening := m.medication("Melatonin")
	m.schedule(evening, "21:00")
	for day := -10; day < 0; day++ {
		if day != -6 {
			m.dose(evening, m.on(day, fmt.Sprintf("21:%02d", 5+(day+10)*3)))
		}
	}
	m.dose(m.medication("Vitamin D"), m.on(-1, "14:00"))
	m.disruption(storage.RhythmMarkerTravel, m.on(-21, "09:00"), m.on(-18, "20:00"), "Conference in Denver")
	m.disruption(storage.RhythmMarkerIllness, m.on(-8, "12:00"), m.on(-7, "12:00"), "Bad cold")
	m.accept("Fix the kitchen tap")
	t.Logf("60 nights to %s, 7 tasks and 4 events are in %s", now.Add(-3*time.Hour).Format("Mon Jan 2, 3:04 PM"), *evalProfile)
}
