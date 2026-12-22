package estimation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"non24.app/core/civilfmt"
	"non24.app/core/domain"
)

func TestProjectDerivesDriftFromTheEngine(t *testing.T) {
	// A clean free-running 25h rhythm: onset should drift +60 min per cycle.
	sessions := syntheticSessions(12, time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC), 25*time.Hour, 8*time.Hour, "UTC")
	projection, err := (RobustEstimator{}).Project(context.Background(), sessions, time.Date(2026, 1, 13, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}

	if got := projection.SlopeLabel; got != "about 60 minutes later each day" {
		t.Fatalf("slope label = %q", got)
	}
	if len(projection.DriftPoints) != 12 {
		t.Fatalf("drift points = %d", len(projection.DriftPoints))
	}
	if len(projection.ObservedRows) != 12 {
		t.Fatalf("observed rows = %d", len(projection.ObservedRows))
	}

	// Newest row first (top-down read), matching the design.
	if projection.ObservedRows[0].Day != "Jan 12" {
		t.Fatalf("newest observed row day = %q", projection.ObservedRows[0].Day)
	}
	if projection.ObservedRows[0].CivilDate != "2026-01-12" || projection.ObservedRows[0].ZoneID != "UTC" {
		t.Fatalf("newest observed row civil anchor = %q %q", projection.ObservedRows[0].CivilDate, projection.ObservedRows[0].ZoneID)
	}
	if projection.DriftPoints[0].CivilDate != "2026-01-01" || projection.DriftPoints[0].ZoneID != "UTC" {
		t.Fatalf("first drift point civil anchor = %q %q", projection.DriftPoints[0].CivilDate, projection.DriftPoints[0].ZoneID)
	}
	if projection.Now.CivilDate != "2026-01-13" || projection.Now.ZoneID != "UTC" {
		t.Fatalf("now civil anchor = %q %q", projection.Now.CivilDate, projection.Now.ZoneID)
	}

	// Unwrapped fit must be monotone with a positive slope and stay continuous
	// across midnight (no 24h jumps), and the band must be non-degenerate.
	for i, point := range projection.DriftPoints {
		if point.BandHighHour <= point.BandLowHour {
			t.Fatalf("point %d band not positive: %v..%v", i, point.BandLowHour, point.BandHighHour)
		}
		if i > 0 {
			step := point.FitHour - projection.DriftPoints[i-1].FitHour
			if step <= 0 || step > 12 {
				t.Fatalf("fit not continuous/increasing at %d: step %v", i, step)
			}
		}
	}
	if projection.YMaxHour <= projection.YMinHour {
		t.Fatalf("y-range collapsed: %v..%v", projection.YMinHour, projection.YMaxHour)
	}

	// Forecast comes from the engine's widening windows.
	if len(projection.ForecastRows) != 7 {
		t.Fatalf("forecast rows = %d", len(projection.ForecastRows))
	}
	first := projection.ForecastRows[0].DurationHours
	last := projection.ForecastRows[len(projection.ForecastRows)-1].DurationHours
	if last < first {
		t.Fatalf("forecast windows should widen: first %v, last %v", first, last)
	}
}

// The estimate can rest on the nights since a gap whose cycles cannot be
// counted. Drawing it counted every night's cycles again, across that gap, and
// stopped the Rhythm page, the clinical report and the server's rhythm route
// with an index out of range until the gap left the window.
func TestAChartIsDrawnFromTheNightsSinceAGap(t *testing.T) {
	before := rhythmWithout(10, longCycle)
	start := before[len(before)-1].Intervals[0].Interval.Start.UTC.Add(longCycle + 13*time.Hour)
	since := syntheticSessions(8, start, longCycle, 8*time.Hour, "UTC")
	for index := range since {
		since[index].ID = domain.SleepSessionID(fmt.Sprintf("since-%02d", index))
	}
	sessions := append(before, since...)
	asOf := sessions[len(sessions)-1].Intervals[0].Interval.End.UTC

	projection, err := (RobustEstimator{}).Project(context.Background(), sessions, asOf)
	if err != nil {
		t.Fatal(err)
	}
	if projection.SlopeLabel != "about 180 minutes later each day" {
		t.Errorf("slope label = %q, want the 27-hour rhythm's", projection.SlopeLabel)
	}
	if len(projection.DriftPoints) != len(since) || projection.DriftPoints[0].ID != "drift-since-00" {
		t.Errorf("the drift line has %d points from %q, want the %d nights since the gap",
			len(projection.DriftPoints), projection.DriftPoints[0].ID, len(since))
	}
	for _, point := range projection.DriftPoints {
		if point.OnsetHour != point.FitHour {
			t.Errorf("night %s sits at %v, off the line at %v", point.ID, point.OnsetHour, point.FitHour)
		}
	}
	// The nights before the gap are still recorded nights, and are still drawn.
	if len(projection.ObservedRows) != len(sessions) {
		t.Errorf("the actogram shows %d of %d recorded nights", len(projection.ObservedRows), len(sessions))
	}
}

func TestProjectReportsEarlierDriftSign(t *testing.T) {
	sessions := syntheticSessions(12, time.Date(2026, 2, 1, 6, 0, 0, 0, time.UTC), 23*time.Hour, 8*time.Hour, "UTC")
	projection, err := (RobustEstimator{}).Project(context.Background(), sessions, time.Date(2026, 2, 13, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if got := projection.SlopeLabel; got != "about 60 minutes earlier each day" {
		t.Fatalf("slope label = %q", got)
	}
	if projection.DriftConfidence != "High" && projection.DriftConfidence != "Medium" && projection.DriftConfidence != "Low" {
		t.Fatalf("unexpected confidence label %q", projection.DriftConfidence)
	}
}

func TestProjectClassifiesEpisodeKindsFromEvidence(t *testing.T) {
	sessions := syntheticSessions(12, time.Date(2026, 3, 1, 2, 0, 0, 0, time.UTC), 25*time.Hour, 8*time.Hour, "UTC")
	sessions[3].Intervals[0].StartEvidence.Status = domain.StatusInferred
	sessions[5].Intervals[0].StartEvidence.CorrectionIDs = []domain.CorrectionID{"correction-1"}

	projection, err := (RobustEstimator{}).Project(context.Background(), sessions, time.Date(2026, 3, 14, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}

	var sawInferred, sawCorrected bool
	for _, row := range projection.ObservedRows {
		switch row.Kind {
		case "inferred":
			sawInferred = true
			if row.Confidence != "Low" {
				t.Fatalf("inferred row confidence = %q", row.Confidence)
			}
		case "corrected":
			sawCorrected = true
			if row.Confidence != "Medium" {
				t.Fatalf("corrected row confidence = %q", row.Confidence)
			}
		}
	}
	if !sawInferred || !sawCorrected {
		t.Fatalf("expected inferred and corrected rows; inferred=%v corrected=%v", sawInferred, sawCorrected)
	}
}

func TestProjectPassesThroughRefusal(t *testing.T) {
	_, err := (RobustEstimator{}).Project(context.Background(), syntheticSessions(3, time.Now().UTC(), 24*time.Hour, 8*time.Hour, "UTC"), time.Now().UTC())
	var refusal *EstimationRefusal
	if !errors.As(err, &refusal) || refusal.Code != RefusalInsufficientData {
		t.Fatalf("error = %#v", err)
	}
}

// The projection's labels are written on the clock its caller reads, and the
// zero clock is the twelve-hour one a caller that cannot know gets (ADR-0057).
func TestProjectWritesItsLabelsOnTheCallersClock(t *testing.T) {
	sessions := syntheticSessions(12, time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC), 25*time.Hour, 8*time.Hour, "UTC")
	asOf := time.Date(2026, 1, 13, 18, 0, 0, 0, time.UTC)
	twelve, err := (RobustEstimator{}).Project(context.Background(), sessions, asOf)
	if err != nil {
		t.Fatal(err)
	}
	twentyFour, err := (RobustEstimator{Clock: civilfmt.TwentyFourHour}).Project(context.Background(), sessions, asOf)
	if err != nil {
		t.Fatal(err)
	}
	// The first night began at 14:00 on January 1.
	oldest := len(twelve.ObservedRows) - 1
	if got := twelve.ObservedRows[oldest].StartLabel; got != "Jan 1, 2:00 PM" {
		t.Errorf("twelve-hour start = %q", got)
	}
	if got := twentyFour.ObservedRows[oldest].StartLabel; got != "Jan 1, 14:00" {
		t.Errorf("twenty-four-hour start = %q", got)
	}
	if got := twentyFour.DriftPoints[0].OnsetLabel; got != "14:00" {
		t.Errorf("twenty-four-hour onset = %q", got)
	}
	for _, row := range twentyFour.ForecastRows {
		if strings.Contains(row.StartLabel, "M ") || strings.HasSuffix(row.WakeLabel, "M at the latest") {
			t.Errorf("forecast row on a twelve-hour clock: %q, %q", row.StartLabel, row.WakeLabel)
		}
	}
}
