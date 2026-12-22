package estimation

import (
	"context"
	"errors"
	"math"
	"sort"
	"time"

	"non24.app/core/domain"
)

// BacktestReport answers the question the rest of the app cannot: is the estimate
// any good? It walks the observation history forward, refits at each step, predicts
// the next sleep onset, and scores the prediction against what actually happened,
// reporting error, forecast-window hit-rate, and whether the confidence levels are
// calibrated. It is a measurement of the core engine, not a new estimate.
type BacktestReport struct {
	Evaluations         int                 `json:"evaluations"`
	Refusals            int                 `json:"refusals"`
	MedianAbsErrorHours float64             `json:"medianAbsErrorHours"`
	MeanAbsErrorHours   float64             `json:"meanAbsErrorHours"`
	P90AbsErrorHours    float64             `json:"p90AbsErrorHours"`
	HitRate             float64             `json:"hitRate"`
	Calibration         []CalibrationBucket `json:"calibration"`
	Points              []BacktestPoint     `json:"-"`
	RefusalPoints       []BacktestRefusal   `json:"-"`
}

// CalibrationBucket groups evaluations by the confidence the estimator reported, so
// a miscalibrated model (e.g. "high" confidence with large error) is visible.
type CalibrationBucket struct {
	Level               domain.ConfidenceLevel `json:"level"`
	Count               int                    `json:"count"`
	HitRate             float64                `json:"hitRate"`
	MedianAbsErrorHours float64                `json:"medianAbsErrorHours"`
}

// BacktestPoint is one walk-forward evaluation (detail; not serialized to the UI).
type BacktestPoint struct {
	EpisodesUsed     int
	HorizonCycles    int
	PredictedOnset   time.Time
	ActualOnset      time.Time
	AbsErrorHours    float64
	WithinWindow     bool
	WindowStart      time.Time
	WindowEnd        time.Time
	WindowWidthHours float64
	Confidence       domain.ConfidenceLevel
}

type BacktestRefusal struct {
	EpisodesAvailable int
	ActualOnset       time.Time
	Code              RefusalCode
	Message           string
}

// Backtest evaluates the estimator against its own observation history by
// walk-forward validation: for each prefix of the principal sleep episodes it
// refits, predicts the onset of the next actual episode, and scores it.
func (e RobustEstimator) Backtest(ctx context.Context, sessions []domain.SleepSession) (BacktestReport, error) {
	config := configWithDefaults(e.Config)
	// Use the full principal-episode history (no recency cap) as the timeline.
	every, err := mainSleeps(sessions)
	if err != nil {
		return BacktestReport{}, err
	}
	full := oneOnsetPerCycle(every)
	if len(full) <= config.MinimumEpisodes {
		return BacktestReport{}, &EstimationRefusal{
			Code:    RefusalInsufficientData,
			Message: "not enough principal sleep episodes to hold any out for validation",
		}
	}
	normalized, configErr := normalizedConfig(config)
	report := BacktestReport{}
	var errors []float64
	hits := 0
	buckets := map[domain.ConfidenceLevel]*bucketAccumulator{}

	for k := config.MinimumEpisodes; k < len(full); k++ {
		select {
		case <-ctx.Done():
			return BacktestReport{}, ctx.Err()
		default:
		}
		actual := full[k].Intervals[0].Interval.Start.UTC
		if configErr != nil {
			if appendBacktestRefusal(&report, k, actual, configErr) {
				continue
			}
			return BacktestReport{}, configErr
		}
		modelEpisodes := boundedEpisodeWindow(full[:k], normalized.MaximumEpisodes)
		known := every[:sort.Search(len(every), func(i int) bool { return !sleepStart(every[i]).Before(actual) })]
		model, perr := fitOrderedEpisodes(modelEpisodes, known, normalized)
		if perr != nil {
			if appendBacktestRefusal(&report, k, actual, perr) {
				continue
			}
			return BacktestReport{}, perr
		}

		lastModelOnset := modelEpisodes[len(modelEpisodes)-1].Intervals[0].Interval.Start.UTC
		lastModelZone := modelEpisodes[len(modelEpisodes)-1].Intervals[0].Interval.Start.ZoneID
		horizon, herr := model.cyclesAhead(lastModelOnset, actual)
		if herr != nil {
			if appendBacktestRefusal(&report, k, actual, herr) {
				continue
			}
			return BacktestReport{}, herr
		}
		predicted := model.onset.onsetAt(model.onset.lastIndex + horizon)
		absError := math.Abs(predicted.Sub(actual).Hours())
		within := false
		var windowStart, windowEnd time.Time
		var windowWidth float64
		if horizon >= 1 && horizon <= normalized.ForecastCycles {
			window, _ := forecastIntervals(model, normalized, horizon, lastModelZone)
			within = window.Contains(actual)
			windowStart = window.Start.UTC
			windowEnd = window.End.UTC
			windowWidth = window.Duration().Hours()
		}
		level := model.confidence.Level

		report.Points = append(report.Points, BacktestPoint{
			EpisodesUsed:     k,
			HorizonCycles:    horizon,
			PredictedOnset:   predicted,
			ActualOnset:      actual,
			AbsErrorHours:    round2(absError),
			WithinWindow:     within,
			WindowStart:      windowStart,
			WindowEnd:        windowEnd,
			WindowWidthHours: round2(windowWidth),
			Confidence:       level,
		})
		errors = append(errors, absError)
		if within {
			hits++
		}
		acc := buckets[level]
		if acc == nil {
			acc = &bucketAccumulator{}
			buckets[level] = acc
		}
		acc.errors = append(acc.errors, absError)
		if within {
			acc.hits++
		}
	}

	report.Evaluations = len(errors)
	if report.Evaluations == 0 {
		return BacktestReport{}, &EstimationRefusal{
			Code:    RefusalInsufficientData,
			Message: "no prefix produced an evaluable prediction",
		}
	}
	report.MedianAbsErrorHours = round2(median(errors))
	report.MeanAbsErrorHours = round2(mean(errors))
	report.P90AbsErrorHours = round2(percentile(errors, 90))
	report.HitRate = round2(float64(hits) / float64(report.Evaluations))

	// Report buckets high -> low so a reader sees the supposedly strongest first.
	for _, level := range []domain.ConfidenceLevel{domain.ConfidenceHigh, domain.ConfidenceMedium, domain.ConfidenceLow} {
		acc := buckets[level]
		if acc == nil || len(acc.errors) == 0 {
			continue
		}
		report.Calibration = append(report.Calibration, CalibrationBucket{
			Level:               level,
			Count:               len(acc.errors),
			HitRate:             round2(float64(acc.hits) / float64(len(acc.errors))),
			MedianAbsErrorHours: round2(median(acc.errors)),
		})
	}
	return report, nil
}

type bucketAccumulator struct {
	errors []float64
	hits   int
}

func appendBacktestRefusal(report *BacktestReport, episodes int, actual time.Time, err error) bool {
	var refusal *EstimationRefusal
	if !errors.As(err, &refusal) {
		return false
	}
	report.Refusals++
	report.RefusalPoints = append(report.RefusalPoints, BacktestRefusal{
		EpisodesAvailable: episodes,
		ActualOnset:       actual,
		Code:              refusal.Code,
		Message:           refusal.Message,
	})
	return true
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return math.NaN()
	}
	var sum float64
	for _, value := range values {
		sum += value
	}
	return sum / float64(len(values))
}

func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return math.NaN()
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	rank := int(math.Ceil(p/100*float64(len(sorted)))) - 1
	if rank < 0 {
		rank = 0
	}
	if rank >= len(sorted) {
		rank = len(sorted) - 1
	}
	return sorted[rank]
}
