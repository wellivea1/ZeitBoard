package estimation

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	"non24.app/core/domain"
)

const drifting = 25*time.Hour + 24*time.Minute

// nightsAt makes one eight-hour sleep for each start, in order.
func nightsAt(starts ...time.Time) []domain.SleepSession {
	sessions := make([]domain.SleepSession, 0, len(starts))
	for index, start := range starts {
		night := syntheticSessions(1, start, drifting, 8*time.Hour, "UTC")[0]
		night.ID = domain.SleepSessionID(fmt.Sprintf("night-%02d", index))
		sessions = append(sessions, night)
	}
	return sessions
}

// driftingStarts are the starts of a steady rhythm, each moved by what move
// says for its cycle.
func driftingStarts(cycles int, move func(cycle int) time.Duration) []time.Time {
	first := time.Date(2026, 3, 1, 22, 0, 0, 0, time.UTC)
	starts := make([]time.Time, cycles)
	for cycle := range starts {
		starts[cycle] = first.Add(time.Duration(cycle)*drifting + move(cycle))
	}
	return starts
}

func after(night int, by time.Duration) func(int) time.Duration {
	return func(cycle int) time.Duration {
		if cycle >= night {
			return by
		}
		return 0
	}
}

func only(night int, by time.Duration) func(int) time.Duration {
	return func(cycle int) time.Duration {
		if cycle == night {
			return by
		}
		return 0
	}
}

func onsetRange(estimate domain.PhaseEstimate) (earliest, latest time.Time) {
	centre := estimate.CharacteristicSleepStart.UTC.Add(estimate.ObservedCycleLength)
	earliest = estimate.PredictedSleepWindows[0].Interval.Start.UTC
	return earliest, centre.Add(centre.Sub(earliest))
}

// One night ten hours late, with every night on record, used to stop the
// forecast for about a week.
func TestOneLateNightDoesNotTakeTheForecastAway(t *testing.T) {
	const late = 14
	starts := driftingStarts(24, only(late, 10*time.Hour))
	for recorded := late + 1; recorded <= len(starts); recorded++ {
		sessions := nightsAt(starts[:recorded]...)
		estimate, err := estimateAfter(t, sessions)
		if err != nil {
			t.Fatalf("%d nights after the late one there is no forecast: %v", recorded-late-1, err)
		}
		wantPeriod(t, estimate, drifting)
		if recorded == late+1 {
			continue
		}
		// The rhythm carried on the next night, and so does the forecast.
		if estimate.Shift != nil {
			t.Errorf("%d nights later the forecast still allows for a move: %+v", recorded-late-1, estimate.Shift)
		}
		next := starts[recorded-1].Add(drifting)
		earliest, latest := onsetRange(estimate)
		if next.Before(earliest) || next.After(latest) || latest.Sub(earliest) > 3*time.Hour {
			t.Errorf("%d nights later sleep is forecast from %s to %s; the rhythm's own time is %s", recorded-late-1, earliest, latest, next)
		}
		if rows := (RobustEstimator{}).RecordedRows(sessions); len(rows) != min(recorded, 21) {
			t.Errorf("%d nights later %d of the %d nights in the window are drawn", recorded-late-1, len(rows), min(recorded, 21))
		}
		for _, id := range estimate.InputSessionIDs {
			if id == domain.SleepSessionID(fmt.Sprintf("night-%02d", late)) && recorded < late+8 {
				t.Errorf("the late night is part of the fit %d nights later", recorded-late-1)
			}
		}
	}
}

// Right after a late night nothing says yet whether it moved the rhythm, so the
// forecast reaches from the old time to the new one and says it is unsure.
func TestTheForecastAfterALateNightAllowsForBoth(t *testing.T) {
	const late = 14
	by := 10 * time.Hour
	starts := driftingStarts(late+1, after(late, by))
	estimate, err := estimateAfter(t, nightsAt(starts...))
	if err != nil {
		t.Fatal(err)
	}
	if estimate.Shift == nil || estimate.Shift.Nights != 1 || estimate.Shift.Offset != by {
		t.Fatalf("shift = %+v, want one night ten hours later", estimate.Shift)
	}
	if estimate.Confidence.Level != domain.ConfidenceLow {
		t.Errorf("confidence is %s the night the rhythm broke", estimate.Confidence.Level)
	}
	stayed := starts[late].Add(drifting - by)
	moved := starts[late].Add(drifting)
	earliest, latest := onsetRange(estimate)
	if stayed.Before(earliest) || moved.After(latest) {
		t.Errorf("sleep is forecast from %s to %s; want room for %s and for %s", earliest, latest, stayed, moved)
	}
	// It does not claim a sleep before the one just recorded can have ended.
	if woke := starts[late].Add(8 * time.Hour); earliest.Before(woke) {
		t.Errorf("the next sleep may begin at %s, before this one ends at %s", earliest, woke)
	}
	if note := ForecastNote(estimate); note != "Your last sleep began about 10 hours later than your rhythm. It is too soon to say whether your rhythm moved with it, so these times allow for both." {
		t.Errorf("note = %q", note)
	}
}

func TestAForecastNoteSaysWhichWayAndForHowLong(t *testing.T) {
	note := func(offset time.Duration, nights int) string {
		return ForecastNote(domain.PhaseEstimate{Shift: &domain.RhythmShift{Offset: offset, Nights: nights}})
	}
	for _, want := range []struct {
		got, note string
	}{
		{note(-9*time.Hour, 2), "Your last 2 sleeps began about 9 hours earlier than your rhythm before. These times are moving with them, and still allow for your rhythm going back."},
		{note(11*time.Hour+40*time.Minute, 4), "Your last 4 sleeps began about 12 hours later than your rhythm before. The forecast is following them."},
		{ForecastNote(domain.PhaseEstimate{}), ""},
	} {
		if want.got != want.note {
			t.Errorf("note = %q\nwant   %q", want.got, want.note)
		}
	}
}

// Each night at the new times makes it likelier that the rhythm moved.
func TestTheDoubtHalvesWithEachNightAtTheNewTimes(t *testing.T) {
	for _, by := range []time.Duration{10 * time.Hour, -9 * time.Hour, 12 * time.Hour} {
		const moved = 14
		starts := driftingStarts(moved+6, after(moved, by))
		var width time.Duration
		for nights := 1; nights <= 6; nights++ {
			sessions := nightsAt(starts[:moved+nights]...)
			estimate, err := estimateAfter(t, sessions)
			if err != nil {
				t.Fatalf("moved by %s, %d nights on: %v", by, nights, err)
			}
			if estimate.Shift == nil || estimate.Shift.Nights != nights {
				t.Fatalf("moved by %s, %d nights on: shift = %+v", by, nights, estimate.Shift)
			}
			earliest, latest := onsetRange(estimate)
			next := starts[moved+nights-1].Add(drifting)
			if next.Before(earliest) || next.After(latest) {
				t.Errorf("moved by %s, %d nights on: %s is outside %s to %s", by, nights, next, earliest, latest)
			}
			if nights > 1 && latest.Sub(earliest) >= width {
				t.Errorf("moved by %s, %d nights on: the range is %s, no narrower than the night before", by, nights, latest.Sub(earliest))
			}
			width = latest.Sub(earliest)
		}
		if width > 3*time.Hour {
			t.Errorf("moved by %s: after six nights the range is still %s wide", by, width)
		}
	}
}

// Ten days with no records leave a gap too long to count. The first night after
// it says where in the cycle the person is, and the nights before how long a
// cycle is.
func TestAForecastReturnsWithTheFirstNightAfterALongGap(t *testing.T) {
	starts := driftingStarts(24, func(int) time.Duration { return 0 })
	recorded := append(append([]time.Time{}, starts[:12]...), starts[22])
	estimate, err := estimateAfter(t, nightsAt(recorded...))
	if err != nil {
		t.Fatalf("no forecast on the first night after the gap: %v", err)
	}
	earliest, latest := onsetRange(estimate)
	if next := starts[23]; next.Before(earliest) || next.After(latest) {
		t.Errorf("sleep is forecast from %s to %s; the next one began at %s", earliest, latest, next)
	}
}

// Sleep that keeps no rhythm is not given one because a few nights line up.
func TestScatteredSleepIsRarelyGivenARhythm(t *testing.T) {
	forecasts, asked := 0, 200
	for seed := range asked {
		random := rand.New(rand.NewSource(int64(seed)))
		starts := driftingStarts(21, func(int) time.Duration {
			return time.Duration(random.Float64()*20-10) * time.Hour
		})
		if estimate, err := estimateAfter(t, nightsAt(starts...)); err == nil && (estimate.Shift != nil || len(estimate.InputSessionIDs) < 7) {
			forecasts++
		}
	}
	if forecasts > asked/5 {
		t.Errorf("%d of %d scattered records were given a forecast across a break", forecasts, asked)
	}
}

// What the person is told depends on whether a night can be missing at all.
func TestARefusalSaysWhetherNightsCanBeMissing(t *testing.T) {
	refused := func(starts []time.Time) *EstimationRefusal {
		t.Helper()
		_, err := estimateAfter(t, nightsAt(starts...))
		var refusal *EstimationRefusal
		if !errors.As(err, &refusal) {
			t.Fatalf("got %v, want a refusal", err)
		}
		return refusal
	}

	// Five nights, a jump of ten hours, and four more: nothing is missing, and
	// neither side is long enough to be a rhythm.
	jump := refused(driftingStarts(9, after(5, 10*time.Hour)))
	if jump.Code != RefusalUnsettledRhythm || jump.Episodes != 4 || jump.MinimumEpisodes != 7 {
		t.Errorf("a jump with nothing missing was refused as %+v", jump)
	}
	if !strings.Contains(jump.Message, "about 35 hours apart") || !strings.Contains(jump.Message, "4 of the 7 nights") {
		t.Errorf("message = %q", jump.Message)
	}

	// Five nights, twelve days without a record, and four more.
	starts := driftingStarts(21, func(int) time.Duration { return 0 })
	gap := refused(append(append([]time.Time{}, starts[:5]...), starts[17:]...))
	if gap.Code != RefusalAmbiguousCycleIndex || gap.Episodes != 4 {
		t.Errorf("a gap that can hide nights was refused as %+v", gap)
	}
	if !strings.Contains(gap.Message, "about 14 days apart") {
		t.Errorf("message = %q", gap.Message)
	}

	// Two records of one start are a disagreement, not a rhythm.
	if same := refused(append(starts[:8:8], starts[7])); same.Code != RefusalConflictingObservations {
		t.Errorf("two sleeps with one start were refused as %+v", same)
	}
}

// The drift chart steps where the rhythm moved, and the actogram keeps the odd
// night: it was slept, whatever the fit made of it.
func TestAChartShowsTheMoveAndEveryNight(t *testing.T) {
	const moved = 14
	sessions := nightsAt(driftingStarts(moved+3, after(moved, 10*time.Hour))...)
	asOf := sessions[len(sessions)-1].Intervals[0].Interval.End.UTC
	projection, err := (RobustEstimator{}).Project(context.Background(), sessions, asOf)
	if err != nil {
		t.Fatal(err)
	}
	if len(projection.ObservedRows) != len(sessions) || len(projection.DriftPoints) != len(sessions) {
		t.Fatalf("%d rows and %d points for %d nights", len(projection.ObservedRows), len(projection.DriftPoints), len(sessions))
	}
	step := projection.DriftPoints[moved].FitHour - projection.DriftPoints[moved-1].FitHour
	if step < 6 {
		t.Errorf("the line moves %.1f hours at the break, want most of the ten", step)
	}

	late := nightsAt(driftingStarts(20, only(12, 10*time.Hour))...)
	projection, err = (RobustEstimator{}).Project(context.Background(), late, late[len(late)-1].Intervals[0].Interval.End.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if len(projection.ObservedRows) != len(late) {
		t.Errorf("the actogram shows %d of %d recorded nights", len(projection.ObservedRows), len(late))
	}
}

func TestRecordedRowsNeedNoEstimate(t *testing.T) {
	sessions := nightsAt(driftingStarts(3, func(int) time.Duration { return 0 })...)
	nap := syntheticSessions(1, sessions[1].Intervals[0].Interval.End.UTC.Add(6*time.Hour), drifting, 90*time.Minute, "UTC")[0]
	nap.ID, nap.Classification = "nap", domain.SleepClassificationNap
	excluded := syntheticSessions(1, sessions[2].Intervals[0].Interval.End.UTC.Add(4*time.Hour), drifting, 4*time.Hour, "UTC")[0]
	excluded.ID, excluded.Suppressed = "excluded", true
	// A night slept in two pieces is drawn as two.
	first := sessions[0].Intervals[0]
	second := first
	second.Interval.Start = domain.MustZonedInstant(first.Interval.End.UTC.Add(time.Hour), "UTC")
	second.Interval.End = domain.MustZonedInstant(first.Interval.End.UTC.Add(3*time.Hour), "UTC")
	sessions[0].Intervals = append(sessions[0].Intervals, second)

	rows := (RobustEstimator{}).RecordedRows(append(sessions, nap, excluded))
	var ids []string
	for _, row := range rows {
		ids = append(ids, row.ID+":"+row.Kind)
	}
	want := "sleep-night-02:observed sleep-nap:nap sleep-night-01:observed sleep-night-00:observed sleep-night-00-2:observed"
	if got := strings.Join(ids, " "); got != want {
		t.Errorf("rows = %s\nwant   %s", got, want)
	}
}
