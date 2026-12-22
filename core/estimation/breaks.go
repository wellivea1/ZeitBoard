package estimation

import (
	"fmt"
	"math"
	"time"

	"non24.app/core/domain"
)

// One sleep can fall far from the rhythm: a night spent travelling or ill,
// work that could not be moved, an alarm. The gaps beside it are then no whole
// number of cycles, and the count stops there. That used to take the forecast
// away until seven more nights were recorded, although every night was on
// record and nothing was missing.
//
// The nights before still say how long a cycle is, and the nights since say
// where in it the person is now. This file puts the two together:
//
//   - When the rhythm resumes after the odd nights, they are set aside and the
//     rest are fitted as one record.
//   - When the newest sleeps keep the new times, the rhythm may have moved with
//     them or may still be where it was. The forecast covers both, and each
//     further night at the new times halves the doubt.
//
// It runs only where the fit would otherwise be refused, so a record that gave
// a forecast without it gives the same forecast with it.
const (
	// How near a whole number of cycles two nights must be, as a share of a
	// cycle, for the nights between them to be the exception. It is tighter
	// than cycleTolerance because the count itself is in question here.
	resumedTolerance = 0.16
	// How many nights in a row may be set aside. More than this is a stretch
	// of life on other hours, not an exception to the rhythm.
	maximumSetAside = 3
	// At least this many nights must keep the rhythm for each one set aside.
	steadyPerSetAside = 6
	// The widest spread of the steady nights about their line, in hours, that
	// still says where the rhythm was.
	steadySpreadHours = 2
	// How long the shorter of two sleeps in one cycle must be, as a share of
	// the usual sleep, to have been the night itself and not a nap.
	nightShareOfUsual = 0.6
)

// contenders are the nights a steady run is chosen from. Where two sleeps began
// within one cycle the longer was taken for it. Beside an odd night that can be
// the wrong one of the two: someone who slept ten hours late, and the next day
// at their usual time, began both within sixteen hours. The other is put back
// when it was long enough to have been the night itself.
func contenders(episodes, every []domain.SleepSession) []domain.SleepSession {
	spans := make([]float64, len(episodes))
	taken := make(map[domain.SleepSessionID]bool, len(episodes))
	for i, episode := range episodes {
		spans[i] = sleepSpan(episode).Hours()
		taken[episode.ID] = true
	}
	long := hoursDuration(median(spans) * nightShareOfUsual)
	result := make([]domain.SleepSession, 0, len(episodes))
	for _, session := range every {
		if sleepStart(session).Before(sleepStart(episodes[0])) {
			continue
		}
		if taken[session.ID] || sleepSpan(session) >= long {
			result = append(result, session)
		}
	}
	return result
}

// steadyRun is a run of nights that keep one rhythm, with the odd nights
// between them left out.
type steadyRun struct {
	// nights are indexes into the offered nights, and cycles their numbers.
	nights []int
	cycles []int
	last   int
}

// steadyNights finds the run of nights that keeps one rhythm and ends latest,
// and the longest of those. It gives nothing when no run is long enough to say
// what the rhythm is.
func steadyNights(episodes []domain.SleepSession, period time.Duration, minimum int) (steadyRun, bool) {
	length := make([]int, len(episodes))
	previous := make([]int, len(episodes))
	for i := range episodes {
		length[i], previous[i] = 1, -1
		for j := i - 1; j >= 0 && i-j-1 <= maximumSetAside; j-- {
			gap := sleepStart(episodes[i]).Sub(sleepStart(episodes[j]))
			if !countable(gap, period) || (i-j > 1 && offWholeCycles(gap, period) > resumedTolerance) {
				continue
			}
			if length[j]+1 > length[i] {
				length[i], previous[i] = length[j]+1, j
			}
		}
	}
	for end := len(episodes) - 1; end >= 0; end-- {
		if length[end] < minimum {
			continue
		}
		run := steadyRun{last: end}
		for i := end; i >= 0; i = previous[i] {
			run.nights = append([]int{i}, run.nights...)
		}
		if aside := end - run.nights[0] + 1 - len(run.nights); aside*steadyPerSetAside > len(run.nights) {
			continue
		}
		run.cycles = make([]int, len(run.nights))
		for i := 1; i < len(run.nights); i++ {
			gap := sleepStart(episodes[run.nights[i]]).Sub(sleepStart(episodes[run.nights[i-1]]))
			run.cycles[i] = run.cycles[i-1] + wholeCycles(gap, period)
		}
		return run, true
	}
	return steadyRun{}, false
}

// fitAcrossBreak fits nights whose cycles cannot all be counted. It reports
// false when the records do not say enough, and the refusal then stands.
func fitAcrossBreak(episodes []domain.SleepSession, counted cycleCount, config Config) (fittedEpisodeModel, bool) {
	if !counted.measured {
		// The period is a guess of one day, which is no ground to judge
		// which nights are the odd ones.
		return fittedEpisodeModel{}, false
	}
	run, ok := steadyNights(episodes, counted.period, config.MinimumEpisodes)
	if !ok {
		return fittedEpisodeModel{}, false
	}
	steady := make([]domain.SleepSession, len(run.nights))
	for i, night := range run.nights {
		steady[i] = episodes[night]
	}
	fit := fitIndexedOnsets(steady, run.cycles)
	period := hoursDuration(fit.slope)
	if period < config.MinimumPeriod || period > config.MaximumPeriod || fit.residualMAD > steadySpreadHours {
		return fittedEpisodeModel{}, false
	}
	model := fittedEpisodeModel{
		onset:      fit,
		period:     period,
		confidence: assessConfidence(steady, fit.residualMAD, fit.slopeChange),
		episodes:   steady,
		indices:    run.cycles,
	}
	newest := episodes[run.last+1:]
	if len(newest) == 0 {
		aside := run.last - run.nights[0] + 1 - len(run.nights)
		reason := "one night far from the rhythm of the nights around it is left out"
		if aside > 1 {
			reason = fmt.Sprintf("%d nights far from the rhythm of the nights around them are left out", aside)
		}
		lowerConfidence(&model.confidence, domain.ConfidenceMedium, reason)
		return model, true
	}

	// The newest sleeps that agree with the last one. Nights between them and
	// the steady run that agree with neither are set aside too.
	from := len(newest) - 1
	for from > 0 && countable(sleepStart(newest[from]).Sub(sleepStart(newest[from-1])), period) {
		from--
	}
	moved := newest[from:]
	if from > maximumSetAside || !sleepStart(newest[0]).Before(sleepStart(steady[len(steady)-1]).Add(config.MaximumPeriod*time.Duration(config.MaximumEpisodes))) {
		return fittedEpisodeModel{}, false
	}

	// How far each sits from the rhythm before, measured on the same side as
	// the last one, and the middle of the latest three.
	offsets := make([]float64, len(moved))
	var lastOffset float64
	cycles := make([]int, len(moved))
	for i := len(moved) - 1; i >= 0; i-- {
		cycles[i], offsets[i] = fit.nearestCycle(sleepStart(moved[i]))
		if i == len(moved)-1 {
			lastOffset = offsets[i]
			continue
		}
		for offsets[i]-lastOffset > fit.slope/2 {
			offsets[i] -= fit.slope
			cycles[i]++
		}
		for offsets[i]-lastOffset < -fit.slope/2 {
			offsets[i] += fit.slope
			cycles[i]--
		}
	}
	latest := offsets[max(0, len(offsets)-3):]
	offset := median(latest)
	low, high := latest[0], latest[0]
	for _, value := range latest {
		low, high = math.Min(low, value), math.Max(high, value)
	}

	// Half the way there after one night, three quarters after two, and so on:
	// the centre moves toward the new times as the range about it narrows, and
	// the range always reaches both.
	doubt := math.Pow(0.5, float64(len(moved)))
	before := fit
	model.before, model.movedFrom = &before, len(steady)
	model.onset.intercept += offset * (1 - doubt)
	model.onset.lastIndex = cycles[len(cycles)-1]
	model.onset.shiftUncertainty = math.Abs(offset)*doubt + math.Max(0, (high-low)/2-1.4826*fit.residualMAD)
	model.episodes = append(append([]domain.SleepSession{}, steady...), moved...)
	model.indices = append(append([]int{}, run.cycles...), cycles...)
	model.shift = &domain.RhythmShift{Offset: hoursDuration(offset).Round(time.Minute), Nights: len(moved)}

	level := domain.ConfidenceLow
	if len(moved) >= 3 {
		level = domain.ConfidenceMedium
	}
	lowerConfidence(&model.confidence, level, shiftNote(*model.shift))
	return model, true
}

// cyclesAhead is how many cycles after the last fitted night a later sleep
// opened one. A forecast that allows for a move is scored by the cycle it was
// made for: measured from the odd night, the next sleep can sit at no whole
// number of cycles, which is the very case the forecast is for.
func (m fittedEpisodeModel) cyclesAhead(last, later time.Time) (int, error) {
	if m.shift == nil {
		return cycleStep(later.Sub(last), m.period)
	}
	cycle, _ := m.onset.nearestCycle(later)
	return max(1, cycle-m.onset.lastIndex), nil
}

// ForecastNote is what the owner should know about a forecast, in the words
// every surface shows: that their last sleeps began far from the rhythm before
// them, and what the forecast makes of it. It is empty for any other forecast.
func ForecastNote(estimate domain.PhaseEstimate) string {
	if estimate.Shift == nil {
		return ""
	}
	return shiftNote(*estimate.Shift)
}

func shiftNote(shift domain.RhythmShift) string {
	direction, hours := "later", shift.Offset.Hours()
	if hours < 0 {
		direction, hours = "earlier", -hours
	}
	if shift.Nights == 1 {
		return fmt.Sprintf("Your last sleep began about %.0f hours %s than your rhythm. It is too soon to say whether your rhythm moved with it, so these times allow for both.", hours, direction)
	}
	told := "These times are moving with them, and still allow for your rhythm going back."
	if shift.Nights >= 3 {
		told = "The forecast is following them."
	}
	return fmt.Sprintf("Your last %d sleeps began about %.0f hours %s than your rhythm before. %s", shift.Nights, hours, direction, told)
}

// lowerConfidence holds a level to at most the one given, and says why.
func lowerConfidence(confidence *domain.InferenceConfidence, most domain.ConfidenceLevel, reason string) {
	rank := map[domain.ConfidenceLevel]int{domain.ConfidenceLow: 0, domain.ConfidenceMedium: 1, domain.ConfidenceHigh: 2}
	if rank[confidence.Level] > rank[most] {
		confidence.Level = most
	}
	confidence.Reasons = append(confidence.Reasons, reason)
}

func sleepStart(session domain.SleepSession) time.Time {
	return session.Intervals[0].Interval.Start.UTC
}

// offWholeCycles is how far a gap sits from a whole number of cycles, as a
// share of one cycle.
func offWholeCycles(gap, period time.Duration) float64 {
	return math.Abs(gap.Hours()/period.Hours() - float64(wholeCycles(gap, period)))
}

// nearestCycle is the cycle whose fitted onset lies nearest a sleep start, and
// how many hours after that onset the sleep began; before it is negative.
func (f onsetFit) nearestCycle(onset time.Time) (int, float64) {
	hours := onset.Sub(f.base).Hours()
	index := int(math.Round((hours - f.intercept) / f.slope))
	return index, hours - (f.intercept + f.slope*float64(index))
}
