package estimation

import (
	"context"
	"math/rand"
	"reflect"
	"testing"
	"time"

	"non24.app/core/domain"
)

// sleeper makes nights of one rhythm whose period wanders by walk hours from
// night to night and whose sleeps begin within jitter hours of it.
func sleeper(seed int64, nights int, period, walk, jitter float64) []time.Time {
	random := rand.New(rand.NewSource(seed))
	at := time.Date(2026, 1, 5, 4, 0, 0, 0, time.UTC).Add(hoursDuration(random.Float64() * 24))
	starts := make([]time.Time, nights)
	for night := range starts {
		starts[night] = at.Add(hoursDuration(random.NormFloat64() * jitter))
		at = at.Add(hoursDuration(period + random.NormFloat64()*walk))
	}
	return starts
}

func ahead(t *testing.T, sessions []domain.SleepSession, cycles int) (domain.PhaseEstimate, AheadBasis) {
	t.Helper()
	asOf := sessions[len(sessions)-1].Intervals[0].Interval.End.UTC
	estimate, basis, err := RobustEstimator{}.EstimateAhead(context.Background(), sessions, asOf, cycles)
	if err != nil {
		t.Fatal(err)
	}
	reach := len(basis.Either)
	if len(estimate.PredictedSleepWindows) != reach || len(estimate.PredictedWakingWindows) != reach || reach < 7 || reach > cycles {
		t.Fatalf("%d sleep windows, %d waking ones and %d ranges for %d cycles", len(estimate.PredictedSleepWindows), len(estimate.PredictedWakingWindows), reach, cycles)
	}
	for index := 1; index < reach; index++ {
		if basis.Either[index] < basis.Either[index-1] {
			t.Fatalf("cycle %d is forecast more surely than cycle %d", index+1, index)
		}
	}
	return estimate, basis
}

func TestTheFirstWeekAheadIsTheEstimateItself(t *testing.T) {
	sessions := nightsAt(sleeper(1, 90, 25.3, 0.4, 0.7)...)
	asOf := sessions[len(sessions)-1].Intervals[0].Interval.End.UTC
	plain, err := RobustEstimator{}.Estimate(context.Background(), sessions, asOf)
	if err != nil {
		t.Fatal(err)
	}
	long, _ := ahead(t, sessions, 42)
	if !reflect.DeepEqual(long.PredictedSleepWindows[:7], plain.PredictedSleepWindows) || !reflect.DeepEqual(long.PredictedWakingWindows[:7], plain.PredictedWakingWindows) {
		t.Error("looking further ahead changed the first week")
	}
}

// How far the forecast reaches is the person's own: a steady rhythm keeps a
// narrow range for weeks, and one that wanders does not.
func TestTheRangeWeeksAheadIsMeasuredOnTheRecords(t *testing.T) {
	_, steady := ahead(t, nightsAt(sleeper(2, 200, 25.2, 0.1, 0.3)...), 42)
	_, wandering := ahead(t, nightsAt(sleeper(2, 200, 25.2, 0.9, 1.2)...), 42)
	if len(steady.Either) != 42 || steady.MeasuredCycles != 42 {
		t.Errorf("a steady rhythm of 200 nights is forecast for %d cycles, %d of them measured; want all 42", len(steady.Either), steady.MeasuredCycles)
	}
	if reach := len(wandering.Either); reach > 25 || wandering.MeasuredCycles != reach {
		t.Errorf("a wandering rhythm is forecast for %d cycles, %d of them measured; want it to stop within weeks", reach, wandering.MeasuredCycles)
	}

	// Three weeks of nights say nothing about how four weeks go, so the same
	// steady rhythm is forecast less far.
	_, short := ahead(t, nightsAt(sleeper(2, 24, 25.2, 0.1, 0.3)...), 42)
	if short.MeasuredCycles > 7 || len(short.Either) >= 28 {
		t.Errorf("24 nights were taken to speak for %d cycles and forecast %d", short.MeasuredCycles, len(short.Either))
	}
}

// The promise on the page: where it says someone is likely to be awake, they
// are, at every distance and for every kind of rhythm it was tried on.
func TestHoursCalledAwakeWeeksAheadMostlyAre(t *testing.T) {
	const recorded, cycles = 150, 42
	for _, kind := range []struct {
		name         string
		walk, jitter float64
	}{{"steady", 0.15, 0.4}, {"ordinary", 0.4, 0.8}, {"wandering", 0.8, 1.2}} {
		var said, wrong [6]float64
		for seed := range int64(40) {
			starts := sleeper(seed, recorded+cycles+8, 24.4+float64(seed%8)*0.3, kind.walk, kind.jitter)
			sessions := nightsAt(starts...)
			estimate, _ := ahead(t, sessions[:recorded], cycles)
			from := sessions[recorded-1].Intervals[0].Interval.End.UTC
			sleeping := 0
			for hour := 1; hour < 41*24; hour++ {
				at := from.Add(time.Duration(hour) * time.Hour)
				if end := estimate.PredictedSleepWindows[len(estimate.PredictedSleepWindows)-1].Interval.End.UTC; !at.Before(end) {
					break
				}
				if coveredBy(estimate.PredictedSleepWindows, at) || !coveredBy(estimate.PredictedWakingWindows, at) {
					continue
				}
				week := hour / (7 * 24)
				said[week]++
				for sleeping < len(starts)-1 && !starts[sleeping].Add(8*time.Hour).After(at) {
					sleeping++
				}
				if !at.Before(starts[sleeping]) {
					wrong[week]++
				}
			}
		}
		for week := range said {
			if said[week] < 200 {
				continue // too few hours are promised to judge
			}
			if share := wrong[week] / said[week]; share > 0.1 {
				t.Errorf("%s, week %d: %.0f%% of the hours called awake were slept through", kind.name, week+1, 100*share)
			}
			t.Logf("%-9s week %d: %5.1f h a day called awake, %4.1f%% of them wrong", kind.name, week+1, said[week]/40/7, 100*wrong[week]/said[week])
		}
	}
}

func coveredBy(windows []domain.AvailabilityWindow, at time.Time) bool {
	for _, window := range windows {
		if window.Interval.Contains(at) {
			return true
		}
	}
	return false
}
