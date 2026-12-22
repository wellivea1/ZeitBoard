package main

import (
	"fmt"
	"testing"
	"time"

	storage "non24.app/core/storage/sqlite"
)

func suggestedTimes(t *testing.T, app *App) (ProposalsDTO, []ProposalDTO) {
	t.Helper()
	proposals, err := app.GetProposals()
	if err != nil {
		t.Fatal(err)
	}
	var pending []ProposalDTO
	for _, proposal := range proposals.Proposals {
		if proposal.Decision == "pending" {
			pending = append(pending, proposal)
		}
	}
	return proposals, pending
}

func proposalTimes(t *testing.T, proposal ProposalDTO) (time.Time, time.Time) {
	t.Helper()
	start, startErr := time.Parse(time.RFC3339, proposal.StartAt)
	end, endErr := time.Parse(time.RFC3339, proposal.EndAt)
	if startErr != nil || endErr != nil {
		t.Fatalf("proposal times %q to %q", proposal.StartAt, proposal.EndAt)
	}
	return start, end
}

// Seven tasks used to fill one waking day from its first hour to its last with
// nothing between them.
func TestSuggestionsLeaveBreaksAndSpreadOverDays(t *testing.T) {
	app := newTestApp(t)
	seedDrift(t, app, 20, func(int) time.Duration { return 0 })
	for index, minutes := range []int{60, 90, 120, 45, 90, 60, 90} {
		if _, err := app.AddTask(TaskInput{Title: fmt.Sprintf("Task %d", index+1), DurationMinutes: minutes}); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		pace     string
		breaks   time.Duration
		dayLimit time.Duration
	}{{"steady", 15 * time.Minute, 6 * time.Hour}, {"gentle", 30 * time.Minute, 4 * time.Hour}, {"full", 0, 24 * time.Hour}} {
		current, err := app.GetPlanningPace()
		if err != nil {
			t.Fatal(err)
		}
		if test.pace != current.Pace {
			if current, err = app.SavePlanningPace(PlanningPaceInput{Pace: test.pace, BaseRevision: current.Revision}); err != nil || current.Pace != test.pace {
				t.Fatalf("pace = %+v, %v", current, err)
			}
		}
		proposals, pending := suggestedTimes(t, app)
		if len(pending) != 7 {
			t.Fatalf("%s: %d of 7 tasks have a time: %+v", test.pace, len(pending), proposals.Unplaced)
		}
		perStretch := map[int]time.Duration{}
		stretch, last := 0, time.Time{}
		for _, proposal := range pending {
			start, end := proposalTimes(t, proposal)
			if start.Minute()%15 != 0 {
				t.Errorf("%s: a suggestion starts at %s, not on a quarter hour", test.pace, start.Format("15:04"))
			}
			if !last.IsZero() {
				if gap := start.Sub(last); gap < test.breaks {
					t.Errorf("%s: %s between two suggestions", test.pace, gap)
				} else if gap > 6*time.Hour {
					stretch++
				}
			}
			perStretch[stretch] += end.Sub(start)
			last = end
		}
		for index, total := range perStretch {
			if total > test.dayLimit {
				t.Errorf("%s: waking day %d holds %s of tasks", test.pace, index+1, total)
			}
		}
		if test.pace != "full" && len(perStretch) < 2 {
			t.Errorf("%s: more than nine hours of tasks were put in one waking day", test.pace)
		}
	}
}

// Accepting a suggestion must not bring another task into the day it leaves.
func TestAcceptedTimesCountTowardAFullDay(t *testing.T) {
	app := newTestApp(t)
	seedDrift(t, app, 20, func(int) time.Duration { return 0 })
	for index := range 6 {
		if _, err := app.AddTask(TaskInput{Title: fmt.Sprintf("Task %d", index+1), DurationMinutes: 90}); err != nil {
			t.Fatal(err)
		}
	}
	_, before := suggestedTimes(t, app)
	if len(before) != 6 {
		t.Fatalf("%d suggestions", len(before))
	}
	if _, err := app.DecideLocalProposal(LocalProposalDecisionInput{ProposalID: before[0].ID, Decision: storage.ProposalApproved}); err != nil {
		t.Fatal(err)
	}
	_, after := suggestedTimes(t, app)
	if len(after) != 5 {
		t.Fatalf("%d suggestions after accepting one", len(after))
	}
	for index, proposal := range after {
		if proposal.StartAt != before[index+1].StartAt {
			t.Errorf("accepting one moved %s from %s to %s", proposal.Title, before[index+1].StartAt, proposal.StartAt)
		}
	}
}

// "Call the dentist" was suggested for ten at night.
func TestATaskWithOpenHoursIsOnlySuggestedInThem(t *testing.T) {
	app := newTestApp(t)
	seedDrift(t, app, 20, func(int) time.Duration { return 0 })
	hours := &TaskOpenHoursDTO{ZoneID: defaultZoneID}
	for day := 1; day <= 5; day++ {
		hours.Hours = append(hours.Hours, ReachingDayHoursDTO{Day: day, StartLocal: "09:00", EndLocal: "17:00"})
	}
	tasks, err := app.AddTask(TaskInput{Title: "Call the dentist", DurationMinutes: 20, OpenHours: hours})
	if err != nil {
		t.Fatal(err)
	}
	if label := tasks.Tasks[0].OpenHoursLabel; label != "Monday to Friday, 9:00 AM to 5:00 PM" {
		t.Errorf("label = %q", label)
	}
	location, err := time.LoadLocation(defaultZoneID)
	if err != nil {
		t.Fatal(err)
	}
	proposals, pending := suggestedTimes(t, app)
	switch {
	case len(pending) == 1:
		start, end := proposalTimes(t, pending[0])
		start, end = start.In(location), end.In(location)
		if start.Weekday() == time.Saturday || start.Weekday() == time.Sunday || start.Hour() < 9 || end.Hour() > 17 || (end.Hour() == 17 && end.Minute() > 0) {
			t.Errorf("suggested %s to %s", start.Format("Mon 15:04"), end.Format("15:04"))
		}
	case len(proposals.Unplaced) == 1:
		// The rhythm may be asleep through every office hour this week.
		if proposals.Unplaced[0].NextAction == "" {
			t.Errorf("unplaced = %+v", proposals.Unplaced[0])
		}
	default:
		t.Fatalf("proposals = %+v", proposals)
	}

	// Saved with other hours, or none, it keeps what the form sent.
	task := tasks.Tasks[0]
	updated, err := app.UpdateTask(TaskInput{TaskID: task.TaskID, Revision: task.Revision, Title: task.Title, DurationMinutes: 20})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Tasks[0].OpenHours != nil || updated.Tasks[0].OpenHoursLabel != "" {
		t.Errorf("hours the owner took off are still there: %+v", updated.Tasks[0].OpenHours)
	}
	if _, err := app.AddTask(TaskInput{Title: "Nowhere", DurationMinutes: 20, OpenHours: &TaskOpenHoursDTO{ZoneID: defaultZoneID}}); err == nil {
		t.Error("a place that never opens was accepted")
	}
}

func TestADeadlineIsMetEvenInAFullDay(t *testing.T) {
	app := newTestApp(t)
	seedDrift(t, app, 20, func(int) time.Duration { return 0 })
	state, err := app.localEstimate(app.applicationContext(), app.currentTime().UTC())
	if err != nil {
		t.Fatal(err)
	}
	awake := localPlanningAvailability(state, app.currentTime().UTC())
	if len(awake) == 0 {
		t.Fatal("no waking time to plan in")
	}
	by := awake[0].Interval.End.UTC.Format(time.RFC3339Nano)
	for index := range 5 {
		if _, err := app.AddTask(TaskInput{Title: fmt.Sprintf("Due today %d", index+1), DurationMinutes: 90, LatestFinishAt: by}); err != nil {
			t.Fatal(err)
		}
	}
	proposals, pending := suggestedTimes(t, app)
	if awake[0].Interval.Duration() > 9*time.Hour && len(pending) != 5 {
		t.Errorf("%d of 5 tasks due today have a time: %+v", len(pending), proposals.Unplaced)
	}
}

func TestThePaceIsKeptAndAStaleChangeLoses(t *testing.T) {
	app := newTestApp(t)
	first, err := app.SavePlanningPace(PlanningPaceInput{Pace: "gentle"})
	if err != nil || first.Revision != 1 {
		t.Fatalf("saved %+v, %v", first, err)
	}
	if stale, err := app.SavePlanningPace(PlanningPaceInput{Pace: "full"}); err != nil || stale.Pace != "gentle" {
		t.Errorf("a change made on an old view gave %+v, %v", stale, err)
	}
	if _, err := app.SavePlanningPace(PlanningPaceInput{Pace: "frantic", BaseRevision: 1}); err == nil {
		t.Error("an unknown pace was accepted")
	}
	if kept, _ := app.GetPlanningPace(); kept.Pace != "gentle" {
		t.Errorf("kept %+v", kept)
	}
}
