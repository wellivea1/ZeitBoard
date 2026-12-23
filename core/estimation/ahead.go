package estimation

import (
	"context"
	"time"

	"non24.app/core/domain"
)

// Weeks ahead (ADR-0079). Home and the planner look seven cycles ahead, where
// each hour matters. Booking a dentist asks a coarser question, further off:
// which week. The rhythm that carries the forecast through this week carries it
// through the next few as well, only less surely, and how much less differs
// from one person to the next. Its ranges are measured on the person's own
// nights as the first week's are (replay.go), so a steady rhythm earns weeks of
// forecast and one that wanders earns days.
const (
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
	// for. Past it the range is what their pace would make it.
	MeasuredCycles int
	// Either is how far each cycle's sleep may begin from its middle, either
	// way, by cycle: Either[0] is the next one. It ends where the forecast
	// does.
	Either []time.Duration
	// Held is how often the range at that distance holds, in words.
	Held string
}

// EstimateAhead is the estimate with its windows carried on for as many cycles
// as say anything, up to the number given. The first ones are the estimate's
// own, to the nanosecond.
func (e RobustEstimator) EstimateAhead(ctx context.Context, sessions []domain.SleepSession, asOf time.Time, cycles int) (domain.PhaseEstimate, AheadBasis, error) {
	first := configWithDefaults(e.Config).ForecastCycles
	read, err := e.read(ctx, sessions, max(cycles, first))
	if err != nil {
		return domain.PhaseEstimate{}, AheadBasis{}, err
	}
	basis := AheadBasis{}
	for index, sleep := range read.coming.sleeps {
		if index >= first {
			before := read.coming.sleeps[index-1]
			awake := sleep.begins.Add(-sleep.beginsWithin).Sub(before.ends.Add(before.endsWithin))
			if awake < aheadLeastAwake {
				read.coming.after = sleep
				read.coming.sleeps = read.coming.sleeps[:index]
				break
			}
		}
		if distance := index + 1; sleep.checked >= read.config.MinimumEpisodes && distance*aheadSpans <= len(read.used)-read.config.MinimumEpisodes {
			basis.MeasuredCycles, basis.Held = distance, likelyWords
			if distance >= 2*first {
				basis.Held = farWords
			} else if distance > first {
				basis.Held = "more than " + likelyWords
			}
		}
		basis.Either = append(basis.Either, sleep.beginsWithin)
	}
	estimate, err := read.estimate(asOf)
	if err != nil {
		return domain.PhaseEstimate{}, AheadBasis{}, err
	}
	return estimate, basis, nil
}
