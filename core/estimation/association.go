package estimation

import (
	"fmt"
	"math"
	"time"

	"non24.app/core/domain"
)

const (
	TemporalAssociationAvailable       = "available"
	TemporalAssociationInsufficient    = "insufficient_data"
	TemporalAssociationAmbiguousCycles = "ambiguous_cycle_index"
	TemporalAssociationUnsupported     = "unsupported_input"

	temporalAssociationMinimumEpisodes = 5
	temporalAssociationMaximumEpisodes = 14
)

// TemporalAssociation is a descriptive split of observed sleep-onset drift
// around a user-recorded event. It deliberately carries no effect estimate or
// causal conclusion.
type TemporalAssociation struct {
	Status      string
	Message     string
	StartedAt   time.Time
	WindowStart time.Time
	WindowEnd   time.Time
	Before      DriftSegment
	After       DriftSegment
}

type DriftSegment struct {
	EpisodeCount int
	FromAt       time.Time
	ToAt         time.Time
	Drift        time.Duration
	Confidence   domain.InferenceConfidence
}

// DescribeTemporalAssociation fits the same robust sleep-onset trajectory used
// by the estimator on each side of a recorded start. Five usable episodes are
// required on each side, and at most fourteen are used per side. The result is
// observational context only.
func DescribeTemporalAssociation(sessions []domain.SleepSession, startedAt time.Time) TemporalAssociation {
	result := TemporalAssociation{
		Status:    TemporalAssociationUnsupported,
		Message:   "This medication has no start to compare around.",
		StartedAt: startedAt.UTC(),
	}
	if startedAt.IsZero() {
		return result
	}
	episodes, err := selectEpisodes(sessions, 0)
	if err != nil {
		result.Message = "The recorded nights cannot be compared."
		return result
	}
	before := make([]domain.SleepSession, 0, len(episodes))
	after := make([]domain.SleepSession, 0, len(episodes))
	for _, episode := range episodes {
		if episode.Intervals[0].Interval.Start.UTC.Before(startedAt.UTC()) {
			before = append(before, episode)
		} else {
			after = append(after, episode)
		}
	}
	if len(before) > temporalAssociationMaximumEpisodes {
		before = before[len(before)-temporalAssociationMaximumEpisodes:]
	}
	if len(after) > temporalAssociationMaximumEpisodes {
		after = after[:temporalAssociationMaximumEpisodes]
	}
	result.Before.EpisodeCount = len(before)
	result.After.EpisodeCount = len(after)
	if len(before) > 0 {
		result.WindowStart = before[0].Intervals[0].Interval.Start.UTC
	}
	if len(after) > 0 {
		result.WindowEnd = after[len(after)-1].Intervals[0].Interval.Start.UTC
	}
	if len(before) < temporalAssociationMinimumEpisodes || len(after) < temporalAssociationMinimumEpisodes {
		result.Status = TemporalAssociationInsufficient
		result.Message = "Comparing before and after takes five nights of main sleep on each side of the start."
		return result
	}
	result.Before, err = describeDriftSegment(before)
	if err != nil {
		result.Status = TemporalAssociationAmbiguousCycles
		result.Message = "Too many nights are missing around the start to compare before and after."
		return result
	}
	result.After, err = describeDriftSegment(after)
	if err != nil {
		result.Status = TemporalAssociationAmbiguousCycles
		result.Message = "Too many nights are missing around the start to compare before and after."
		return result
	}
	result.Status = TemporalAssociationAvailable
	result.Message = "This is how sleep onset moved before the start and after it. That one came after the other does not show that the medication caused it."
	return result
}

func describeDriftSegment(episodes []domain.SleepSession) (DriftSegment, error) {
	indices, err := cycleIndices(episodes)
	if err != nil {
		return DriftSegment{}, err
	}
	base := episodes[0].Intervals[0].Interval.Start.UTC
	x := make([]float64, len(episodes))
	y := make([]float64, len(episodes))
	for i, episode := range episodes {
		x[i] = float64(indices[i])
		y[i] = episode.Intervals[0].Interval.Start.UTC.Sub(base).Hours()
	}
	periodHours := theilSenSlope(x, y)
	period := hoursDuration(periodHours)
	config := DefaultConfig()
	if period < config.MinimumPeriod || period > config.MaximumPeriod {
		return DriftSegment{}, &EstimationRefusal{Code: RefusalUnsupportedInput, Message: "descriptive segment is outside the validated cycle-length range"}
	}
	intercepts := make([]float64, len(x))
	for i := range x {
		intercepts[i] = y[i] - periodHours*x[i]
	}
	intercept := median(intercepts)
	residuals := make([]float64, len(x))
	for i := range x {
		residuals[i] = math.Abs(y[i] - (intercept + periodHours*x[i]))
	}
	residualMAD := median(residuals)
	return DriftSegment{
		EpisodeCount: len(episodes),
		FromAt:       episodes[0].Intervals[0].Interval.Start.UTC,
		ToAt:         episodes[len(episodes)-1].Intervals[0].Interval.Start.UTC,
		Drift:        period - 24*time.Hour,
		Confidence:   lineConfidence(episodes, residualMAD, segmentedSlopeChange(x, y)),
	}, nil
}

// lineConfidence is how well nights keep to a straight line.
func lineConfidence(episodes []domain.SleepSession, residualMADHours, slopeChangeHours float64) domain.InferenceConfidence {
	confirmed := 0
	for _, episode := range episodes {
		interval := episode.Intervals[0]
		if interval.StartEvidence.Status == domain.StatusUserConfirmed {
			confirmed++
		}
	}
	reasons := []string{fmt.Sprintf("%d nights of main sleep are used", len(episodes))}
	if confirmed > 0 {
		reasons = append(reasons, fmt.Sprintf("you entered or confirmed %d of them", confirmed))
	}
	reasons = append(reasons, fmt.Sprintf("they fall within about %d minutes of a steady rhythm", int(hoursDuration(residualMADHours).Round(5*time.Minute)/time.Minute)))
	level := domain.ConfidenceLow
	if len(episodes) >= 12 && residualMADHours <= 0.5 {
		level = domain.ConfidenceHigh
	} else if len(episodes) >= 8 && residualMADHours <= 1.5 {
		level = domain.ConfidenceMedium
	}
	if !math.IsNaN(slopeChangeHours) && slopeChangeHours >= 0.5 {
		level = domain.ConfidenceLow
		reasons = append(reasons, fmt.Sprintf("your rhythm has changed speed by about %d minutes a day", int(hoursDuration(slopeChangeHours).Round(5*time.Minute)/time.Minute)))
	} else if !math.IsNaN(slopeChangeHours) && slopeChangeHours >= 0.25 && level == domain.ConfidenceHigh {
		level = domain.ConfidenceMedium
		reasons = append(reasons, "your rhythm has changed speed a little")
	}
	return domain.InferenceConfidence{Level: level, Reasons: reasons}
}

func segmentedSlopeChange(x, y []float64) float64 {
	if len(x) < 10 {
		return math.NaN()
	}
	middle := len(x) / 2
	left := theilSenSlope(x[:middle], y[:middle])
	right := theilSenSlope(x[middle:], y[middle:])
	return math.Abs(right - left)
}
