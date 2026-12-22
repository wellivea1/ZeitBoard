package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"non24.app/core/domain"
	"non24.app/core/estimation"
	"non24.app/core/scheduling"
)

// seedDrift records nights of a rhythm of 25 hours 24 minutes, the newest
// ending three hours ago. moved says how much later than the rhythm each
// began, by how many nights before the newest it was.
func seedDrift(t *testing.T, app *App, nights int, moved func(nightsAgo int) time.Duration) {
	t.Helper()
	location, err := time.LoadLocation(defaultZoneID)
	if err != nil {
		t.Fatal(err)
	}
	newest := time.Now().Truncate(time.Minute).Add(-11 * time.Hour)
	for ago := nights - 1; ago >= 0; ago-- {
		start := newest.Add(-time.Duration(ago)*(25*time.Hour+24*time.Minute) + moved(ago) - moved(0))
		if _, err := app.AddSleepEntry(SleepEntryInput{
			StartLocal:     start.In(location).Format(time.RFC3339Nano),
			EndLocal:       start.Add(8 * time.Hour).In(location).Format(time.RFC3339Nano),
			ZoneID:         defaultZoneID,
			Classification: string(domain.SleepClassificationPrincipal),
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// Thirty nights on record and one of them ten hours late used to leave Home
// without a forecast, Rhythm without a night, and every task told to "add at
// least seven" sleeps.
func TestALateNightKeepsTheForecastTheNightsAndThePlan(t *testing.T) {
	app := newTestApp(t)
	seedDrift(t, app, 30, func(ago int) time.Duration {
		if ago == 2 {
			return 10 * time.Hour
		}
		return 0
	})
	if _, err := app.AddTask(TaskInput{Title: "Call the pharmacy", DurationMinutes: 30}); err != nil {
		t.Fatal(err)
	}

	overview, err := app.GetOverview()
	if err != nil {
		t.Fatal(err)
	}
	if overview.Status != "estimated" || overview.ForecastNote != "" {
		t.Errorf("two nights after a late one, status %q and note %q; want an ordinary forecast", overview.Status, overview.ForecastNote)
	}
	rhythm, err := app.GetRhythm()
	if err != nil {
		t.Fatal(err)
	}
	if rhythm.Status != "estimated" || len(rhythm.ObservedRows) < 21 {
		t.Errorf("rhythm %q shows %d nights, want the forecast and at least the 21 it read", rhythm.Status, len(rhythm.ObservedRows))
	}
	proposals, err := app.GetProposals()
	if err != nil {
		t.Fatal(err)
	}
	if len(proposals.Proposals) != 1 || len(proposals.Unplaced) != 0 {
		t.Errorf("the task was not given a time: %+v", proposals.Unplaced)
	}
}

func TestTheForecastSaysWhenTheLastSleepMoved(t *testing.T) {
	app := newTestApp(t)
	seedDrift(t, app, 20, func(ago int) time.Duration {
		if ago == 0 {
			return 10 * time.Hour
		}
		return 0
	})
	overview, err := app.GetOverview()
	if err != nil {
		t.Fatal(err)
	}
	if overview.Status != "estimated" || !strings.HasPrefix(overview.ForecastNote, "Your last sleep began about 10 hours later than your rhythm.") {
		t.Errorf("status %q, note %q", overview.Status, overview.ForecastNote)
	}
}

// When there is truly no rhythm to forecast from, the nights are still shown
// and nobody is sent to look for ones that are not missing.
func TestWithoutAForecastTheNightsAndTheTrueReasonAreShown(t *testing.T) {
	app := newTestApp(t)
	seedDrift(t, app, 9, func(ago int) time.Duration {
		if ago < 4 {
			return 10 * time.Hour
		}
		return 0
	})
	if _, err := app.AddTask(TaskInput{Title: "Call the pharmacy", DurationMinutes: 30}); err != nil {
		t.Fatal(err)
	}

	overview, err := app.GetOverview()
	if err != nil {
		t.Fatal(err)
	}
	if overview.Status != "refused" || overview.Refusal == nil || overview.Refusal.Code != string(estimation.RefusalUnsettledRhythm) {
		t.Fatalf("overview = %+v", overview.Refusal)
	}
	if overview.Progress == nil || overview.Progress.Nights != 4 || overview.Progress.Needed != 7 {
		t.Errorf("progress = %+v, want 4 of 7 nights since the jump", overview.Progress)
	}

	rhythm, err := app.GetRhythm()
	if err != nil {
		t.Fatal(err)
	}
	if len(rhythm.ObservedRows) != 9 || len(rhythm.ForecastRows) != 0 {
		t.Errorf("rhythm draws %d recorded nights and %d forecast ones, want all 9 and none", len(rhythm.ObservedRows), len(rhythm.ForecastRows))
	}

	proposals, err := app.GetProposals()
	if err != nil {
		t.Fatal(err)
	}
	if len(proposals.Unplaced) != 1 || proposals.Unplaced[0].NextAction != "Nothing is missing. Keep recording: suggested times return within 3 more nights." {
		t.Errorf("unplaced = %+v", proposals.Unplaced)
	}
}

func TestPlanningNextStepFitsTheReason(t *testing.T) {
	step := func(code estimation.RefusalCode, nights, needed int) string {
		return planningNextStep(localEstimateState{Status: "refused", Refusal: &estimation.EstimationRefusal{Code: code, Episodes: nights, MinimumEpisodes: needed}})
	}
	got := []string{
		planningNextStep(localEstimateState{Status: "empty"}),
		step(estimation.RefusalInsufficientData, 6, 7),
		step(estimation.RefusalAmbiguousCycleIndex, 2, 7),
		step(estimation.RefusalConflictingObservations, 0, 0),
		step(estimation.RefusalUnsupportedInput, 0, 0),
		planningNextStep(localEstimateState{Status: "unavailable"}),
	}
	want := []string{
		"Record 7 more nights of main sleep, and suggested times begin.",
		"Record one more night of main sleep, and suggested times begin.",
		"Add the nights missing from your log, or record 5 more nights, and suggested times return.",
		"Settle the two sleeps that disagree in your log, and suggested times return.",
		"Check your recent nights for a wrong date or time, and suggested times return.",
		"Suggested times return once your records can be read.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if label := unplacedReasonLabel(scheduling.ReasonEstimateUnavailable); label != "There is no forecast to plan with yet" {
		t.Errorf("label = %q", label)
	}
}
