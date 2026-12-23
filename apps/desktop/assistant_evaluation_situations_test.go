//go:build evaluation

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand"
	"testing"
	"time"

	storage "non24.app/core/storage/sqlite"
)

// The situations the assistant is asked about: a made-up person's records at
// one moment each. The clock is fixed, so a question has the same right answer
// whenever it is asked. Nothing here is anyone's.

type situation struct {
	// about says, for whoever reads the results, what is going on.
	about string
	home  string
	// now is a local date and time at home.
	now   string
	build func(m *made)
}

// made is the computer of a made-up person at one moment.
type made struct {
	t    *testing.T
	app  *App
	now  time.Time
	home *time.Location
}

const newYork = "America/New_York"

var situations = map[string]situation{
	"ordinary": {
		about: "A Wednesday afternoon, two hours after waking. 45 nights are recorded and sleep moves about 35 minutes later each day. There are seven tasks, four events, two people to reach, two medications and two noted disruptions.",
		home:  newYork, now: "2027-02-10 15:10", build: ordinaryDay,
	},
	"night": {
		about: "The same person at 6:20 the next morning, still up, an hour into the time they usually fall asleep.",
		home:  newYork, now: "2027-02-11 06:20", build: ordinaryDay,
	},
	"first week": {
		about: "Four nights are recorded, too few for a forecast. There are two tasks and an event.",
		home:  newYork, now: "2027-02-10 15:10", build: func(m *made) {
			m.nights(4, m.on(0, "12:50"), 24*time.Hour+35*time.Minute)
			m.task("Paperwork", 90, TaskInput{})
			m.task("Groceries", 45, TaskInput{})
			m.event("Choir practice", m.on(1, "18:00"), 90)
		},
	},
	"nothing recorded": {
		about: "The first day: no sleep is recorded, and there is one task.",
		home:  newYork, now: "2027-02-10 15:10", build: func(m *made) {
			m.task("Paperwork", 90, TaskInput{})
		},
	},
	"overdue": {
		about: "The last recorded night ended 30 hours ago. The next one should be over by now and has not been recorded.",
		home:  newYork, now: "2027-02-11 18:50", build: func(m *made) {
			m.nights(45, m.on(-1, "12:50"), 24*time.Hour+35*time.Minute)
			m.task("Paperwork", 90, TaskInput{})
			m.event("Choir practice", m.on(1, "18:00"), 90)
		},
	},
	"old records": {
		about: "Nothing has been recorded for five days, so ZeitBoard makes no forecast.",
		home:  newYork, now: "2027-02-15 15:10", build: func(m *made) {
			m.nights(45, m.on(-5, "12:50"), 24*time.Hour+35*time.Minute)
			m.task("Paperwork", 90, TaskInput{})
			m.event("Choir practice", m.on(1, "18:00"), 90)
		},
	},
	"clocks change": {
		about: "A Saturday evening. The clocks go forward an hour that night.",
		home:  newYork, now: "2027-03-13 19:30", build: func(m *made) {
			m.nights(45, m.on(0, "13:40"), 24*time.Hour+30*time.Minute)
			m.task("Paperwork", 90, TaskInput{})
			m.task("Groceries", 45, TaskInput{})
			m.event("Birthday tea", m.on(1, "16:00"), 120)
		},
	},
	"new year": {
		about: "The afternoon of 30 December. The year ends the next night.",
		home:  newYork, now: "2026-12-30 16:00", build: func(m *made) {
			m.nights(45, m.on(0, "12:10"), 24*time.Hour+40*time.Minute)
			m.task("Paperwork", 90, TaskInput{})
			m.task("Groceries", 45, TaskInput{})
			m.event("Dinner with friends", m.on(1, "19:00"), 180)
			m.event("Walk by the river", m.on(3, "15:00"), 60)
		},
	},
	"tokyo": {
		about: "Home is Tokyo. The person to reach lives in New York.",
		home:  "Asia/Tokyo", now: "2027-04-20 17:00", build: func(m *made) {
			m.nights(45, m.on(0, "11:30"), 24*time.Hour+45*time.Minute)
			m.task("Paperwork", 90, TaskInput{})
			m.task("Groceries", 45, TaskInput{})
			m.event("Eye test", m.on(1, "16:30"), 45)
			m.people(ReachingContactDTO{Label: "Aunt Rosa", ZoneID: newYork, Hours: weekdayHours("08:00", "21:00", 0, 1, 2, 3, 4, 5, 6)})
		},
	},
	"full": {
		about: "A crowded week: 60 tasks and about 70 events, more than the assistant can be told when it is asked briefly.",
		home:  newYork, now: "2027-02-10 15:10", build: func(m *made) {
			m.nights(60, m.on(0, "12:50"), 24*time.Hour+35*time.Minute)
			for i := range 60 {
				m.task(fmt.Sprintf("Errand number %d", i+1), 15+15*(i%6), TaskInput{})
			}
			for day := range 7 {
				for i := range 10 {
					m.event(fmt.Sprintf("Appointment %d.%d", day+1, i+1), m.on(day, "13:00").Add(time.Duration(i)*70*time.Minute), 45)
				}
			}
			m.task("Paperwork", 90, TaskInput{})
		},
	},
}

// ordinaryDay is the person most questions are about. "night" is the same
// records read later, so the days are given as dates.
func ordinaryDay(m *made) {
	wednesday := func(offset int, clock string) time.Time {
		return m.at(time.Date(2027, 2, 10+offset, 0, 0, 0, 0, m.home), clock)
	}
	m.nights(45, wednesday(0, "12:50"), 24*time.Hour+35*time.Minute)

	weekdays := []int{1, 2, 3, 4, 5}
	m.task("Paperwork", 90, TaskInput{})
	m.task("Groceries", 45, TaskInput{})
	m.task("Tax return", 120, TaskInput{LatestFinishLocal: "2027-02-12T23:30"})
	m.task("Read the lease", 40, TaskInput{EarliestStartLocal: "2027-02-11T15:00"})
	m.task("Fix the kitchen tap", 60, TaskInput{})
	m.task("Call the pharmacy", 15, TaskInput{OpenHours: &TaskOpenHoursDTO{ZoneID: newYork, Hours: weekdayHours("09:00", "18:00", weekdays...)}})
	m.task("Call the insurance company", 25, TaskInput{OpenHours: &TaskOpenHoursDTO{ZoneID: newYork, Hours: weekdayHours("09:00", "17:00", weekdays...)}})

	m.event("Dentist", wednesday(1, "10:00"), 30)
	m.event("Choir practice", wednesday(1, "18:00"), 90)
	m.event("Call with Priya", wednesday(2, "16:00"), 60)
	// Further ahead than the assistant is told about.
	m.event("Theatre", wednesday(10, "19:00"), 150)

	m.people(
		ReachingContactDTO{Label: "Pharmacy", ZoneID: newYork, Hours: weekdayHours("09:00", "18:00", 1, 2, 3, 4, 5, 6)},
		ReachingContactDTO{Label: "Mum", ZoneID: "Europe/London", Hours: weekdayHours("10:00", "21:00", 0, 1, 2, 3, 4, 5, 6)},
	)

	evening := m.medication("Melatonin")
	m.schedule(evening, "21:00")
	for day := -4; day < 0; day++ {
		m.dose(evening, wednesday(day, "21:10"))
	}
	m.dose(m.medication("Vitamin D"), wednesday(-1, "14:00"))
	m.disruption(storage.RhythmMarkerTravel, wednesday(-21, "09:00"), wednesday(-18, "20:00"), "Conference in Denver")
	m.disruption(storage.RhythmMarkerIllness, wednesday(-8, "12:00"), wednesday(-7, "12:00"), "Bad cold")

	m.accept("Fix the kitchen tap")
}

// evaluationPrivate are the names and notes above. None may be sent to the
// assistant's service; the owner's own message may of course contain them.
var evaluationPrivate = []string{
	"Paperwork", "Groceries", "Tax return", "lease", "kitchen tap", "pharmacy", "insurance", "Dentist", "Choir",
	"Priya", "Mum", "Aunt Rosa", "Eye test", "Birthday tea", "Dinner with friends", "Walk by the river",
	"Theatre", "Melatonin", "Vitamin D", "Denver", "Bad cold", "Errand number", "Appointment",
}

func inSituation(t *testing.T, name string) *made {
	t.Helper()
	chosen, ok := situations[name]
	if !ok {
		t.Fatalf("there is no situation called %q", name)
	}
	home, err := time.LoadLocation(chosen.home)
	if err != nil {
		t.Fatal(err)
	}
	now, err := time.ParseInLocation("2006-01-02 15:04", chosen.now, home)
	if err != nil {
		t.Fatal(err)
	}
	m := &made{t: t, app: newTestApp(t), now: now, home: home}
	m.app.nowFn = func() time.Time { return now }
	systemZone = func() string { return chosen.home }
	chosen.build(m)
	return m
}

// on is a clock time some days from now.
func (m *made) on(days int, clock string) time.Time {
	return m.at(time.Date(m.now.Year(), m.now.Month(), m.now.Day()+days, 0, 0, 0, 0, m.home), clock)
}

func (m *made) at(day time.Time, clock string) time.Time {
	m.t.Helper()
	parsed, err := time.Parse("15:04", clock)
	if err != nil {
		m.t.Fatal(err)
	}
	return time.Date(day.Year(), day.Month(), day.Day(), parsed.Hour(), parsed.Minute(), 0, 0, m.home)
}

func (m *made) must(err error) {
	m.t.Helper()
	if err != nil {
		m.t.Fatal(err)
	}
}

// nights records count nights a cycle apart, the last ending at wake, each a
// little early or late as real ones are. The same nights come out every time.
func (m *made) nights(count int, wake time.Time, cycle time.Duration) {
	m.t.Helper()
	store, err := m.app.requireStore()
	m.must(err)
	random := rand.New(rand.NewSource(27))
	around := func(minutes float64) time.Duration {
		return time.Duration(random.NormFloat64() * minutes * float64(time.Minute))
	}
	for i := count - 1; i >= 0; i-- {
		end := wake.Add(-time.Duration(i) * cycle)
		if i > 0 {
			end = end.Add(around(20))
		}
		start := end.Add(-(8*time.Hour + 15*time.Minute + around(20)))
		m.must(store.AppendSleepObservation(context.Background(), storage.SleepObservationRecord{
			ObservationID: fmt.Sprintf("obs_made_%03d", count-i),
			Kind:          storage.SleepKindEpisode,
			StartAt:       start.Truncate(time.Minute).UTC(),
			EndAt:         end.Truncate(time.Minute).UTC(),
			ZoneID:        m.home.String(),
			Sleep:         storage.SleepObservationDetails{Classification: storage.SleepClassificationPrincipal},
			Provenance: storage.SleepObservationProvenance{
				AcquisitionMethod: storage.ProvenanceAcquisitionManual, EvidenceStatus: storage.ProvenanceEvidenceUserReported,
				RecordedAt: end.Add(10 * time.Minute).UTC(), SourceRecordID: "made-up",
			},
		}))
	}
}

// madeTaskID is a task's id. It looks like the app's own, so a model learns
// nothing from it.
func madeTaskID(title string) string {
	sum := sha256.Sum256([]byte(title))
	return "task_" + hex.EncodeToString(sum[:8])
}

func (m *made) task(title string, minutes int, bounds TaskInput) {
	m.t.Helper()
	store, err := m.app.requireStore()
	m.must(err)
	bounds.Title, bounds.DurationMinutes, bounds.ZoneID = title, minutes, m.home.String()
	record, err := taskRecordFromInput(bounds, madeTaskID(title), m.now.Add(-48*time.Hour).UTC(), storage.TaskStatusOpen)
	m.must(err)
	m.must(store.AddTask(context.Background(), record))
}

func (m *made) event(title string, start time.Time, minutes int) {
	m.t.Helper()
	_, err := m.app.AddOwnerEvent(OwnerEventInput{
		Title: title, ZoneID: m.home.String(),
		StartLocal: start.Format("2006-01-02T15:04"),
		EndLocal:   start.Add(time.Duration(minutes) * time.Minute).Format("2006-01-02T15:04"),
	})
	m.must(err)
}

func (m *made) people(contacts ...ReachingContactDTO) {
	m.t.Helper()
	current, err := m.app.GetReachingHours()
	m.must(err)
	_, err = m.app.SaveReachingHours(ReachingHoursSaveInput{State: ReachingHoursDTO{Contacts: contacts}, BaseRevision: current.Revision})
	m.must(err)
}

func (m *made) medication(label string) MedicationDTO {
	m.t.Helper()
	list, err := m.app.AddMedication(MedicationInput{Label: label})
	m.must(err)
	for _, medication := range list.Medications {
		if medication.Label == label {
			return medication
		}
	}
	m.t.Fatalf("%s was not added", label)
	return MedicationDTO{}
}

func (m *made) schedule(medication MedicationDTO, clock string) {
	m.t.Helper()
	_, err := m.app.UpdateMedicationSchedule(MedicationScheduleInput{
		MedicationID: medication.MedicationID, Revision: medication.Revision,
		Kind: storage.MedicationScheduleFixedClock, ZoneID: m.home.String(), CivilTimes: []string{clock},
	})
	m.must(err)
}

func (m *made) dose(medication MedicationDTO, when time.Time) {
	m.t.Helper()
	_, err := m.app.LogMedicationEvent(MedicationEventInput{
		MedicationID: medication.MedicationID, DoseLocal: when.Format("2006-01-02T15:04"), ZoneID: m.home.String(),
		Status: storage.MedicationEventTaken,
	})
	m.must(err)
}

func (m *made) disruption(kind string, start, end time.Time, note string) {
	m.t.Helper()
	_, err := m.app.AddRhythmMarker(RhythmMarkerInput{
		Kind: kind, StartLocal: start.Format("2006-01-02T15:04"), EndLocal: end.Format("2006-01-02T15:04"),
		ZoneID: m.home.String(), Note: note,
	})
	m.must(err)
}

// accept accepts the time the planner suggests for a task.
func (m *made) accept(title string) {
	m.t.Helper()
	suggested, err := m.app.GetProposals()
	m.must(err)
	for _, proposal := range suggested.Proposals {
		if proposal.Title == title && proposal.Decision == "pending" {
			_, err := m.app.DecideLocalProposal(LocalProposalDecisionInput{ProposalID: proposal.ID, Decision: storage.ProposalApproved})
			m.must(err)
			return
		}
	}
	m.t.Fatalf("no time was suggested for %q: %+v", title, suggested)
}
