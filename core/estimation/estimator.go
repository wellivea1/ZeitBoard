package estimation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"sort"
	"time"

	"non24.app/core/civilfmt"
	"non24.app/core/domain"
)

// AlgorithmVersion names the way the forecast is made. The first three drew a
// line through the last three weeks and read the next sleeps off it. This one
// counts on from the last sleep at the person's own pace, with ranges measured
// on their own nights (pace.go, replay.go). The line still says how the sleep
// has been moving, and breaks.go still says what an odd night did to it.
const AlgorithmVersion = "own-pace/v4"

type RefusalCode string

const (
	RefusalInsufficientData RefusalCode = "insufficient_data"
	// RefusalAmbiguousCycleIndex is a gap long enough to hide nights that were
	// not recorded, and too long or too odd to say how many.
	RefusalAmbiguousCycleIndex RefusalCode = "ambiguous_cycle_index"
	// RefusalUnsettledRhythm is a jump between two nights with no room for
	// another between them: nothing is missing, and there is not yet enough of
	// a steady rhythm on either side to forecast from.
	RefusalUnsettledRhythm         RefusalCode = "unsettled_rhythm"
	RefusalConflictingObservations RefusalCode = "conflicting_observations"
	RefusalUnsupportedInput        RefusalCode = "unsupported_input"
)

// EstimationRefusal is why there is no forecast. The message is shown to the
// person whose records these are, so it is a sentence in their words.
type EstimationRefusal struct {
	Code    RefusalCode `json:"code"`
	Message string      `json:"message"`
	// The nights that count toward a forecast, and how many one needs, so a
	// reader can show the way to one. With ambiguous_cycle_index and
	// unsettled_rhythm they are the nights since the gap or the jump.
	Episodes        int `json:"episodes,omitempty"`
	MinimumEpisodes int `json:"minimum_episodes,omitempty"`
}

func (r *EstimationRefusal) Error() string { return r.Message }

type Config struct {
	MinimumEpisodes int
	MaximumEpisodes int
	ForecastCycles  int
	MinimumPeriod   time.Duration
	MaximumPeriod   time.Duration
	BaseUncertainty time.Duration
	// UncertaintyScale changes forecast bounds without changing the fitted
	// rhythm. Production uses 1; other values exist for measured candidates.
	UncertaintyScale float64
}

func DefaultConfig() Config {
	return Config{
		MinimumEpisodes:  7,
		MaximumEpisodes:  21,
		ForecastCycles:   7,
		MinimumPeriod:    20 * time.Hour,
		MaximumPeriod:    30 * time.Hour,
		BaseUncertainty:  30 * time.Minute,
		UncertaintyScale: 1,
	}
}

type Estimator interface {
	Estimate(context.Context, []domain.SleepSession, time.Time) (domain.PhaseEstimate, error)
}

type RobustEstimator struct {
	Config Config

	// Clock is the clock the rhythm projection's labels are written on
	// (ADR-0057). The zero value is the twelve-hour clock, for a caller that
	// does not know its reader.
	Clock civilfmt.Clock
}

func (e RobustEstimator) Estimate(ctx context.Context, sessions []domain.SleepSession, asOf time.Time) (domain.PhaseEstimate, error) {
	read, err := e.read(ctx, sessions, configWithDefaults(e.Config).ForecastCycles)
	if err != nil {
		return domain.PhaseEstimate{}, err
	}
	return read.estimate(asOf)
}

// reading is one reading of the records: the nights, the line through the latest
// of them, and the sleeps to come. The estimate, the weeks ahead and the charts
// are all drawn from it, so none of them can say something the others do not.
type reading struct {
	config Config
	// recent are the latest nights, as many as the line is drawn through, and
	// used how many nights the forecast rests on.
	recent []domain.SleepSession
	used   []domain.SleepSession
	model  fittedEpisodeModel
	coming comingSleeps
}

func (e RobustEstimator) read(ctx context.Context, sessions []domain.SleepSession, cycles int) (reading, error) {
	select {
	case <-ctx.Done():
		return reading{}, ctx.Err()
	default:
	}
	config, err := normalizedConfig(e.Config)
	if err != nil {
		return reading{}, err
	}
	every, err := mainSleeps(sessions)
	if err != nil {
		return reading{}, err
	}
	return readNights(oneOnsetPerCycle(every), every, config, cycles, nil)
}

// readNights reads main sleeps, one to a cycle; every holds them all, before one
// was chosen for each. past, when there is one, has walked the same nights
// before, and saves making their forecasts again.
func readNights(nights, every []domain.SleepSession, config Config, cycles int, past *replay) (reading, error) {
	recent := boundedEpisodeWindow(nights, config.MaximumEpisodes)
	model, err := fitOrderedEpisodes(recent, every, config)
	if err != nil {
		return reading{}, err
	}
	used := nightsBehind(nights, model)
	result := reading{config: config, recent: recent, used: boundedEpisodeWindow(used, paceNights), model: model}
	if past != nil && sameNights(used, nights) {
		past.through(len(nights) - 1)
		result.coming = past.coming(model, sleepStart(nights[0]))
	} else {
		result.coming = forecastSleeps(used, model, config, cycles)
	}
	return result, nil
}

func sameNights(left, right []domain.SleepSession) bool {
	return slices.EqualFunc(left, right, func(a, b domain.SleepSession) bool { return a.ID == b.ID })
}

func configWithDefaults(config Config) Config {
	if config.MinimumEpisodes == 0 {
		return DefaultConfig()
	}
	return config
}

func normalizedConfig(config Config) (Config, error) {
	config = configWithDefaults(config)
	if config.UncertaintyScale == 0 {
		config.UncertaintyScale = 1
	}
	if config.UncertaintyScale <= 0 {
		return Config{}, &EstimationRefusal{Code: RefusalUnsupportedInput, Message: "The forecast was asked for with a range below zero."}
	}
	return config, nil
}

// onsetFit is a straight line through sleep starts, one for each cycle.
type onsetFit struct {
	base        time.Time
	slope       float64
	intercept   float64
	lastIndex   int
	residualMAD float64
	// shiftUncertainty is how many hours more either way a forecast allows
	// when the newest sleeps may or may not have moved the rhythm.
	shiftUncertainty float64
}

// fitIndexedOnsets fits sleep starts whose cycles have been counted.
func fitIndexedOnsets(episodes []domain.SleepSession, indices []int) onsetFit {
	base := episodes[0].Intervals[0].Interval.Start.UTC
	x := make([]float64, len(episodes))
	y := make([]float64, len(episodes))
	for i, episode := range episodes {
		x[i] = float64(indices[i])
		y[i] = episode.Intervals[0].Interval.Start.UTC.Sub(base).Hours()
	}
	slope := theilSenSlope(x, y)
	intercepts := make([]float64, len(x))
	for i := range x {
		intercepts[i] = y[i] - slope*x[i]
	}
	intercept := median(intercepts)
	residuals := make([]float64, len(x))
	for i := range x {
		residuals[i] = math.Abs(y[i] - (intercept + slope*x[i]))
	}
	return onsetFit{
		base:        base,
		slope:       slope,
		intercept:   intercept,
		lastIndex:   indices[len(indices)-1],
		residualMAD: median(residuals),
	}
}

func (f onsetFit) onsetAt(index int) time.Time {
	return f.base.Add(hoursDuration(f.intercept + f.slope*float64(index)))
}

// estimate is the reading as every screen, the planner and the server take it.
func (r reading) estimate(asOf time.Time) (domain.PhaseEstimate, error) {
	model := r.model
	newest := model.episodes[len(model.episodes)-1]
	zoneID := newest.Intervals[0].Interval.Start.ZoneID
	characteristic, err := domain.NewZonedInstant(model.onset.onsetAt(model.onset.lastIndex), zoneID)
	if err != nil {
		return domain.PhaseEstimate{}, err
	}
	asOfInstant, err := domain.NewZonedInstant(asOf.UTC(), zoneID)
	if err != nil {
		return domain.PhaseEstimate{}, err
	}
	estimate := domain.PhaseEstimate{
		ID:                       estimateID(r.used, asOf),
		AsOf:                     asOfInstant,
		CharacteristicSleepStart: characteristic,
		ObservedCycleLength:      model.period,
		ObservedDriftPerCycle:    model.period - 24*time.Hour,
		TypicalSleepDuration:     r.coming.usual,
		Confidence:               r.confidence(),
		Shift:                    model.shift,
		AlgorithmVersion:         AlgorithmVersion,
		CreatedAt:                time.Now().UTC(),
	}
	for _, night := range r.used {
		estimate.InputSessionIDs = append(estimate.InputSessionIDs, night.ID)
	}
	for index := range r.coming.sleeps {
		sleep, waking := r.coming.windows(index, zoneID)
		number := index + 1
		sleep.ID = domain.AvailabilityWindowID(fmt.Sprintf("%s-sleep-%d", estimate.ID, number))
		waking.ID = domain.AvailabilityWindowID(fmt.Sprintf("%s-wake-%d", estimate.ID, number))
		for _, window := range []*domain.AvailabilityWindow{&sleep, &waking} {
			window.Confidence, window.EstimateID = estimate.Confidence, estimate.ID
		}
		estimate.PredictedSleepWindows = append(estimate.PredictedSleepWindows, sleep)
		estimate.PredictedWakingWindows = append(estimate.PredictedWakingWindows, waking)
	}
	return estimate, nil
}

type fittedEpisodeModel struct {
	onset  onsetFit
	period time.Duration
	// most is the most a forecast from this fit may be trusted, where an odd
	// night says less than usual, and because says why.
	most    domain.ConfidenceLevel
	because string
	// episodes are the nights the fit rests on: all it was offered, or those
	// since the last gap the cycles could not be counted across. indices are
	// their cycle numbers, as the fit counted them.
	episodes []domain.SleepSession
	indices  []int
	// shift, before and movedFrom are set when the newest sleeps sit apart
	// from the rhythm: how far, the fit of the nights before them, and the
	// index in episodes of the first that moved.
	shift     *domain.RhythmShift
	before    *onsetFit
	movedFrom int
}

// fittedOnset is where the fit puts the start of the night at index i.
func (m fittedEpisodeModel) fittedOnset(i int) time.Time {
	if m.before != nil && i < m.movedFrom {
		return m.before.onsetAt(m.indices[i])
	}
	return m.onset.onsetAt(m.indices[i])
}

func fitOrderedEpisodes(episodes, every []domain.SleepSession, config Config) (fittedEpisodeModel, error) {
	if len(episodes) < config.MinimumEpisodes {
		return fittedEpisodeModel{}, &EstimationRefusal{
			Code:            RefusalInsufficientData,
			Message:         fmt.Sprintf("ZeitBoard needs %d nights of main sleep to look ahead, and has %d so far.", config.MinimumEpisodes, len(episodes)),
			Episodes:        len(episodes),
			MinimumEpisodes: config.MinimumEpisodes,
		}
	}
	// Nights go unrecorded, and a gap can be too long or too odd to say how
	// many cycles passed in it. That used to refuse the whole estimate until
	// the gap left the fitting window, about three weeks later. The nights
	// since the gap are a record of the rhythm in their own right, so once
	// there are enough of them they are fitted alone.
	offered := episodes
	counted, err := countCycles(episodes)
	if err != nil {
		return fittedEpisodeModel{}, err
	}
	if counted.uncountedAt > 0 {
		since := episodes[counted.uncountedAt:]
		if len(since) < config.MinimumEpisodes {
			if model, ok := fitAcrossBreak(contenders(episodes, every), counted, config); ok {
				return model, nil
			}
			return fittedEpisodeModel{}, refuseGap(counted.uncountedGap, counted.period, len(since), config.MinimumEpisodes)
		}
		whole := counted
		episodes = since
		if counted, err = countCycles(episodes); err != nil {
			return fittedEpisodeModel{}, err
		}
		if counted.uncountedAt > 0 {
			// The nights since the gap read differently on their own.
			if model, ok := fitAcrossBreak(contenders(offered, every), whole, config); ok {
				return model, nil
			}
			return fittedEpisodeModel{}, refuseGap(counted.uncountedGap, counted.period, len(episodes)-counted.uncountedAt, config.MinimumEpisodes)
		}
	}
	fit := fitIndexedOnsets(episodes, counted.indices)
	period := hoursDuration(fit.slope)
	if period < config.MinimumPeriod || period > config.MaximumPeriod {
		return fittedEpisodeModel{}, &EstimationRefusal{
			Code: RefusalUnsupportedInput,
			Message: fmt.Sprintf("By your recent nights, your day is %.1f hours long. ZeitBoard has only been checked for days of %.0f to %.0f hours.",
				period.Hours(), config.MinimumPeriod.Hours(), config.MaximumPeriod.Hours()),
		}
	}
	return fittedEpisodeModel{onset: fit, period: period, most: domain.ConfidenceHigh, episodes: episodes, indices: counted.indices}, nil
}

func selectEpisodes(sessions []domain.SleepSession, maximum int) ([]domain.SleepSession, error) {
	every, err := mainSleeps(sessions)
	if err != nil {
		return nil, err
	}
	return boundedEpisodeWindow(oneOnsetPerCycle(every), maximum), nil
}

// mainSleeps are the main sleeps of three hours or more, in order.
func mainSleeps(sessions []domain.SleepSession) ([]domain.SleepSession, error) {
	var episodes []domain.SleepSession
	for _, session := range sessions {
		if !session.IsPrincipalSleep() {
			continue
		}
		if len(session.Intervals) == 0 {
			continue
		}
		if err := session.Intervals[0].Interval.Validate(); err != nil {
			return nil, &EstimationRefusal{Code: RefusalUnsupportedInput, Message: "One recorded sleep has a start or an end that cannot be read."}
		}
		if sleepSpan(session) < 3*time.Hour {
			continue
		}
		episodes = append(episodes, session)
	}
	sort.Slice(episodes, func(i, j int) bool {
		return episodes[i].Intervals[0].Interval.Start.UTC.Before(episodes[j].Intervals[0].Interval.Start.UTC)
	})
	return episodes, nil
}

// oneOnsetPerCycle keeps one sleep start for each cycle. Two sleeps that begin
// within less than the shortest cycle of each other cannot both open a cycle:
// one of them is a long nap or the second half of a broken night, whatever it
// was labelled. A wearable labels neither, and every session it reports
// arrives as main sleep, so a three-hour nap used to read as a cycle of twelve
// hours and stop the estimate. The longer of the two is taken as the cycle's
// sleep; the other stays in the record and out of the fit.
func oneOnsetPerCycle(ordered []domain.SleepSession) []domain.SleepSession {
	kept := make([]domain.SleepSession, 0, len(ordered))
	for _, episode := range ordered {
		if len(kept) == 0 {
			kept = append(kept, episode)
			continue
		}
		last := kept[len(kept)-1].Intervals[0].Interval
		next := episode.Intervals[0].Interval
		// Two records of the same start are a record imported twice, not two
		// sleeps. They are left for the count to refuse.
		if gap := next.Start.UTC.Sub(last.Start.UTC); gap <= 0 || gap >= singleCycleMinimum {
			kept = append(kept, episode)
			continue
		}
		if sleepSpan(episode) > sleepSpan(kept[len(kept)-1]) {
			kept[len(kept)-1] = episode
		}
	}
	return kept
}

// sleepSpan is how long a sleep lasted, from its start to the end of its last
// piece. A night recorded in pieces ends when the last piece does, and that is
// the time a forecast of waking needs. Reading the first piece alone made a
// night of eight and a half hours in two pieces a sleep of four.
func sleepSpan(session domain.SleepSession) time.Duration {
	start := session.Intervals[0].Interval.Start.UTC
	end := session.Intervals[0].Interval.End.UTC
	for _, piece := range session.Intervals[1:] {
		if piece.Interval.End.UTC.After(end) {
			end = piece.Interval.End.UTC
		}
	}
	return end.Sub(start)
}

func boundedEpisodeWindow(episodes []domain.SleepSession, maximum int) []domain.SleepSession {
	if maximum > 0 && len(episodes) > maximum {
		return episodes[len(episodes)-maximum:]
	}
	return episodes
}

// A gap between two recorded sleep starts is a whole number of cycles, and
// how many depends on how long a cycle is. Counted against 24 hours, a rhythm
// of 27 lost its place whenever nights went unrecorded: two missing nights are
// 81 hours, which is three cycles of 27 and neither three nor four of 24, and
// six missing nights read as seven. The count is therefore made against the
// rhythm's own period, which the same records give.
const (
	// A gap this long can only be one cycle of a rhythm the estimator
	// supports, so such gaps say what the period is before any are counted.
	singleCycleMinimum = 16 * time.Hour
	singleCycleMaximum = 36 * time.Hour
	// Fewer single-cycle gaps than this say too little, and the day is used.
	singleCycleGapsNeeded = 3
	// How far a gap may sit from a whole number of cycles, as a share of one
	// cycle, and how many cycles a single gap may span.
	cycleTolerance   = 0.35
	maximumCycleStep = 7
)

type cycleCount struct {
	indices []int
	period  time.Duration
	// measured is whether the records gave the period, or it is only a day.
	measured bool
	// uncountedAt is the index of the first night after the latest gap whose
	// cycles could not be counted, or zero when every gap could be. The
	// indices are then not to be used across it.
	uncountedAt  int
	uncountedGap time.Duration
}

// countCycles numbers each sleep start by its cycle. The period is taken from
// the gaps that can only be one cycle, and every gap is counted against it.
//
// The period is not then refined from the counted starts and the gaps counted
// again. With few nights, one miscounted gap moves a fitted period far enough
// to make its own miscount look right, which is the mistake this exists to
// stop. The middle of the single-cycle gaps does not depend on any count.
func countCycles(episodes []domain.SleepSession) (cycleCount, error) {
	gaps := make([]time.Duration, 0, len(episodes))
	for i := 1; i < len(episodes); i++ {
		gap := episodes[i].Intervals[0].Interval.Start.UTC.Sub(episodes[i-1].Intervals[0].Interval.Start.UTC)
		if gap <= 0 {
			return cycleCount{}, refuseSameStart()
		}
		gaps = append(gaps, gap)
	}
	period, measured := referencePeriod(gaps)
	result := cycleCount{indices: make([]int, len(episodes)), period: period, measured: measured}
	for i, gap := range gaps {
		result.indices[i+1] = result.indices[i] + wholeCycles(gap, result.period)
		if !countable(gap, result.period) {
			result.uncountedAt, result.uncountedGap = i+1, gap
		}
	}
	return result, nil
}

// referencePeriod is the middle of the gaps that can only be one cycle, or a
// day when there are too few of them to say, and which of the two it is.
func referencePeriod(gaps []time.Duration) (time.Duration, bool) {
	var single []float64
	for _, gap := range gaps {
		if gap >= singleCycleMinimum && gap <= singleCycleMaximum {
			single = append(single, gap.Hours())
		}
	}
	if len(single) < singleCycleGapsNeeded {
		return 24 * time.Hour, false
	}
	return hoursDuration(median(single)), true
}

func wholeCycles(gap, period time.Duration) int {
	cycles := int(math.Round(gap.Hours() / period.Hours()))
	if cycles < 1 {
		return 1
	}
	return cycles
}

// countable reports whether a gap is near enough a whole number of cycles,
// and few enough of them, to be counted.
func countable(gap, period time.Duration) bool {
	ratio := gap.Hours() / period.Hours()
	cycles := wholeCycles(gap, period)
	return cycles <= maximumCycleStep && math.Abs(ratio-float64(cycles)) <= cycleTolerance
}

// refuseGap says why a gap stops the forecast, and how far the nights since it
// have come toward one. A gap with no room for a whole cycle hides no night:
// the sleeps on either side simply began too far apart. Asking for "the nights
// in between" then sends a person looking for something that is not there.
func refuseGap(gap, period time.Duration, since, needed int) *EstimationRefusal {
	refusal := &EstimationRefusal{Code: RefusalAmbiguousCycleIndex}
	if gap.Hours() < period.Hours()*(2-cycleTolerance) {
		refusal.Code = RefusalUnsettledRhythm
		refusal.Message = fmt.Sprintf("Two recent sleeps began %s apart, which is too far from your usual rhythm to look ahead from.", gapWords(gap))
	} else {
		refusal.Message = fmt.Sprintf("Two recorded nights are %s apart, and how many sleeps came between them cannot be told.", gapWords(gap))
	}
	if since < needed {
		refusal.Episodes, refusal.MinimumEpisodes = since, needed
		refusal.Message += fmt.Sprintf(" %d of the %d nights needed are recorded since.", since, needed)
	}
	return refusal
}

func refuseSameStart() *EstimationRefusal {
	return &EstimationRefusal{Code: RefusalConflictingObservations, Message: "Two recorded sleeps begin at the same time."}
}

// gapWords is a gap as a person would say it: hours up to two days, then days.
func gapWords(gap time.Duration) string {
	if gap < 60*time.Hour {
		return fmt.Sprintf("about %.0f hours", gap.Hours())
	}
	return fmt.Sprintf("about %.0f days", gap.Hours()/24)
}

// cycleIndices numbers each sleep start by its cycle, and refuses when any
// gap cannot be counted.
func cycleIndices(episodes []domain.SleepSession) ([]int, error) {
	counted, err := countCycles(episodes)
	if err != nil {
		return nil, err
	}
	if counted.uncountedAt > 0 {
		return nil, refuseGap(counted.uncountedGap, counted.period, 0, 0)
	}
	return counted.indices, nil
}

// cycleStep counts the cycles in one gap against a known period.
func cycleStep(delta, period time.Duration) (int, error) {
	if delta <= 0 {
		return 0, refuseSameStart()
	}
	if !countable(delta, period) {
		return 0, refuseGap(delta, period, 0, 0)
	}
	return wholeCycles(delta, period), nil
}

func theilSenSlope(x, y []float64) float64 {
	var slopes []float64
	for i := 0; i < len(x); i++ {
		for j := i + 1; j < len(x); j++ {
			if x[j] == x[i] {
				continue
			}
			slopes = append(slopes, (y[j]-y[i])/(x[j]-x[i]))
		}
	}
	return median(slopes)
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return math.NaN()
	}
	copyValues := append([]float64(nil), values...)
	sort.Float64s(copyValues)
	middle := len(copyValues) / 2
	if len(copyValues)%2 == 1 {
		return copyValues[middle]
	}
	return (copyValues[middle-1] + copyValues[middle]) / 2
}

func hoursDuration(hours float64) time.Duration {
	return time.Duration(math.Round(hours * float64(time.Hour)))
}

// confidence is how far to trust the forecast: how near the next sleep it has
// been coming, on this person's own nights.
func (r reading) confidence() domain.InferenceConfidence {
	confirmed := 0
	for _, night := range r.used {
		if night.Intervals[0].StartEvidence.Status == domain.StatusUserConfirmed {
			confirmed++
		}
	}
	next := r.coming.sleeps[0]
	reasons := []string{fmt.Sprintf("%d nights of main sleep are used", len(r.used))}
	if confirmed > 0 {
		reasons = append(reasons, fmt.Sprintf("you entered or confirmed %d of them", confirmed))
	}
	if next.checked >= forecastsToSay {
		reasons = append(reasons, fmt.Sprintf("sleep has begun within about %s of its forecast %s", durationLabel(next.beginsWithin.Round(5*time.Minute)), likelyWords))
	} else {
		reasons = append(reasons, "there are too few nights yet to check the forecast against")
	}
	level := domain.ConfidenceLow
	if len(r.used) >= 12 && next.beginsWithin <= time.Hour {
		level = domain.ConfidenceHigh
	} else if len(r.used) >= 8 && next.beginsWithin <= 2*time.Hour {
		level = domain.ConfidenceMedium
	}
	confidence := domain.InferenceConfidence{Level: level, Reasons: reasons}
	if r.model.because != "" {
		lowerConfidence(&confidence, r.model.most, r.model.because)
	}
	return confidence
}

func estimateID(episodes []domain.SleepSession, asOf time.Time) domain.PhaseEstimateID {
	hash := sha256.New()
	for _, episode := range episodes {
		_, _ = fmt.Fprintln(hash, episode.ID, episode.Intervals[0].Interval.Start.UTC.Format(time.RFC3339Nano))
	}
	_, _ = fmt.Fprintln(hash, asOf.UTC().Format(time.RFC3339Nano), AlgorithmVersion)
	return domain.PhaseEstimateID("phase-" + hex.EncodeToString(hash.Sum(nil))[:12])
}
