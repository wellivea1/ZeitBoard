package estimation

import (
	"context"
	"fmt"
	"math"
	"time"

	"non24.app/core/domain"
)

// Weeks ahead (ADR-0079). Home and the planner look seven cycles ahead, where
// each hour matters. Booking a dentist asks a coarser question, further off:
// which week. The rhythm that carries the forecast through this week carries it
// through the next few as well, only less surely, and how much less differs
// from one person to the next.
//
// So the distance is measured on the person's own records. From each night they
// have, the forecast that would have been made then is made again and held
// against the nights that followed. A steady rhythm earns weeks of forecast; one
// that wanders earns days, and is told so.
const (
	// aheadCoverage is the share of those forecasts the range has to hold, as
	// the first week's windows did when they were measured (ADR-0022).
	aheadCoverage = 0.85
	// aheadLookBack is how many of the latest nights are looked back from.
	aheadLookBack = 180
	// aheadSpans is how many times over a distance has to fit in the records
	// before they can speak for it. Forecasts made on neighbouring nights are
	// wrong together, so many nights are not many trials.
	aheadSpans = 3
	// aheadLeastAwake is the least time between two forecast sleeps that is
	// worth saying. Once the ranges have grown over nearly the whole day, the
	// slivers left between them are where the range is wrong, not where the
	// person is awake, and the forecast has said what it can.
	aheadLeastAwake = 6 * time.Hour
)

// AheadBasis is what the ranges past the first week rest on.
type AheadBasis struct {
	// MeasuredCycles is how many cycles ahead the person's own records speak
	// for. Past it the range is the first week's, carried on.
	MeasuredCycles int
	// Either is how far each cycle's sleep may begin from its middle, either
	// way, by cycle: Either[0] is the next one. It ends where the forecast
	// does.
	Either []time.Duration
}

// EstimateAhead is the estimate with its windows carried on for as many cycles
// as say anything, up to the number given. The first ones are the estimate's
// own, to the nanosecond.
func (e RobustEstimator) EstimateAhead(ctx context.Context, sessions []domain.SleepSession, asOf time.Time, cycles int) (domain.PhaseEstimate, AheadBasis, error) {
	_, estimate, model, err := e.estimateWithFit(ctx, sessions, asOf)
	if err != nil {
		return domain.PhaseEstimate{}, AheadBasis{}, err
	}
	config, err := normalizedConfig(e.Config)
	if err != nil {
		return domain.PhaseEstimate{}, AheadBasis{}, err
	}
	every, err := mainSleeps(sessions)
	if err != nil {
		return domain.PhaseEstimate{}, AheadBasis{}, err
	}
	basis := AheadBasis{}
	measured := measuredReach(oneOnsetPerCycle(every), config, cycles)
	zoneID := estimate.AsOf.ZoneID
	least := time.Duration(0)
	for horizon := 1; horizon <= cycles; horizon++ {
		either := forecastUncertainty(model.onset, config, horizon)
		if horizon <= config.ForecastCycles {
			least = either
			basis.Either = append(basis.Either, either)
			continue
		}
		if horizon <= len(measured) {
			// Never surer than the last day of the first week.
			least = max(least, measured[horizon-1])
			either = least
		} else {
			// Carried on from wherever the records stopped speaking, as steeply
			// as the first week widens.
			step := forecastUncertainty(model.onset, config, horizon) - forecastUncertainty(model.onset, config, horizon-1)
			least += step
			either = least
		}
		sleep, wake := forecastWithin(model, config, horizon, zoneID, either)
		last := estimate.PredictedSleepWindows[len(estimate.PredictedSleepWindows)-1].Interval
		if sleep.Start.UTC.Sub(last.End.UTC) < aheadLeastAwake {
			break
		}
		basis.Either = append(basis.Either, either)
		basis.MeasuredCycles = min(horizon, len(measured))
		estimate.PredictedSleepWindows = append(estimate.PredictedSleepWindows, domain.AvailabilityWindow{
			ID: domain.AvailabilityWindowID(fmt.Sprintf("%s-sleep-%d", estimate.ID, horizon)), Kind: domain.AvailabilityPredictedSleep,
			Interval: sleep, Confidence: model.confidence, EstimateID: estimate.ID,
		})
		estimate.PredictedWakingWindows = append(estimate.PredictedWakingWindows, domain.AvailabilityWindow{
			ID: domain.AvailabilityWindowID(fmt.Sprintf("%s-wake-%d", estimate.ID, horizon)), Kind: domain.AvailabilityPredictedWake,
			Interval: wake, Confidence: model.confidence, EstimateID: estimate.ID,
		})
	}
	return estimate, basis, nil
}

// measuredReach is how far off this person's forecasts have been at each
// distance, as far as their records can say: the size that held four in five.
func measuredReach(episodes []domain.SleepSession, config Config, furthest int) []time.Duration {
	errors := make([][]float64, furthest)
	first := max(config.MinimumEpisodes, len(episodes)-aheadLookBack)
	for made := first; made < len(episodes); made++ {
		window := boundedEpisodeWindow(episodes[:made], config.MaximumEpisodes)
		model, err := fitOrderedEpisodes(window, window, config)
		if err != nil {
			continue
		}
		// Each later night is counted from the one before it, so a forecast
		// that has gone wrong is held against the right night all the same.
		cycle := model.onset.lastIndex
		for next := made; next < len(episodes); next++ {
			gap := sleepStart(episodes[next]).Sub(sleepStart(episodes[next-1]))
			if gap <= 0 || !countable(gap, model.period) {
				break
			}
			cycle += wholeCycles(gap, model.period)
			horizon := cycle - model.onset.lastIndex
			if horizon > furthest {
				break
			}
			off := math.Abs(sleepStart(episodes[next]).Sub(model.onset.onsetAt(cycle)).Hours())
			errors[horizon-1] = append(errors[horizon-1], off)
		}
	}
	reach := make([]time.Duration, 0, furthest)
	for index, seen := range errors {
		if (index+1)*aheadSpans > len(episodes)-config.MinimumEpisodes || len(seen) < config.MinimumEpisodes {
			break
		}
		reach = append(reach, hoursDuration(percentile(seen, 100*aheadCoverage)))
	}
	return reach
}
