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
// any good? It walks the observation history forward, forecasts from each night
// out of the nights before it alone, and scores the forecast against what
// actually happened: how far off it was, how often sleep began inside the range
// it gave, and whether the confidence levels mean anything. It is a measurement
// of the core engine, not a new estimate.
type BacktestReport struct {
	Evaluations         int     `json:"evaluations"`
	Refusals            int     `json:"refusals"`
	MedianAbsErrorHours float64 `json:"medianAbsErrorHours"`
	MeanAbsErrorHours   float64 `json:"meanAbsErrorHours"`
	P90AbsErrorHours    float64 `json:"p90AbsErrorHours"`
	// HitRate is the share of sleeps that began when the forecast said they were
	// likely to. Until the fourth version it was the share that began anywhere in
	// the forecast sleep, some fifteen hours wide, which flattered it.
	HitRate       float64             `json:"hitRate"`
	Calibration   []CalibrationBucket `json:"calibration"`
	Points        []BacktestPoint     `json:"-"`
	RefusalPoints []BacktestRefusal   `json:"-"`
	// Distances is the same by how many sleeps ahead the forecast was made.
	Distances []BacktestDistance `json:"-"`
}

// BacktestDistance scores the forecasts made so many sleeps ahead.
type BacktestDistance struct {
	SleepsAhead int
	Count       int
	// HitRate and WakeHitRate are the shares that began and ended when they were
	// said to be likely to, and MedianWidthHours the usual width of the first.
	HitRate             float64
	WakeHitRate         float64
	MedianAbsErrorHours float64
	P90AbsErrorHours    float64
	MedianWidthHours    float64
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
// walk-forward validation: from each night on it forecasts out of the nights so
// far, exactly as Estimate would have that morning, and scores what followed.
func (e RobustEstimator) Backtest(ctx context.Context, sessions []domain.SleepSession) (BacktestReport, error) {
	config, err := normalizedConfig(e.Config)
	if err != nil {
		return BacktestReport{}, err
	}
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
	report := BacktestReport{}
	var errors []float64
	hits := 0
	buckets := map[domain.ConfidenceLevel]*bucketAccumulator{}
	past := newReplay(pacedNights(full), config, config.ForecastCycles+1, 0)
	said := make([]comingSleeps, len(full))
	distances := make([]distanceAccumulator, config.ForecastCycles)

	for k := config.MinimumEpisodes; k < len(full); k++ {
		select {
		case <-ctx.Done():
			return BacktestReport{}, ctx.Err()
		default:
		}
		actual := sleepStart(full[k])
		known := every[:sort.Search(len(every), func(i int) bool { return !sleepStart(every[i]).Before(actual) })]
		read, rerr := readNights(full[:k], known, config, config.ForecastCycles, past)
		horizon := 0
		if rerr == nil {
			said[k-1] = read.coming
			horizon, rerr = read.model.cyclesAhead(sleepStart(read.model.episodes[len(read.model.episodes)-1]), actual)
		}
		holdDistances(distances, past.nights, said, k, actual, actual.Add(sleepSpan(full[k])))
		if rerr != nil {
			if appendBacktestRefusal(&report, k, actual, rerr) {
				continue
			}
			return BacktestReport{}, rerr
		}
		// A sleep further off than the forecast reaches is held against its end.
		sleep := read.coming.sleeps[min(horizon, len(read.coming.sleeps))-1]
		absError := math.Abs(sleep.begins.Sub(actual).Hours())
		window := sleep.beginning(full[k-1].Intervals[0].Interval.Start.ZoneID)
		within := horizon <= len(read.coming.sleeps) && absError <= sleep.beginsWithin.Hours()
		level := read.confidence().Level

		report.Points = append(report.Points, BacktestPoint{
			EpisodesUsed:     k,
			HorizonCycles:    horizon,
			PredictedOnset:   sleep.begins,
			ActualOnset:      actual,
			AbsErrorHours:    round2(absError),
			WithinWindow:     within,
			WindowStart:      window.Start.UTC,
			WindowEnd:        window.End.UTC,
			WindowWidthHours: round2(window.Duration().Hours()),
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
	report.Distances = distanceReport(distances)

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

type distanceAccumulator struct {
	errors, widths []float64
	began, ended   int
}

// holdDistances holds the forecasts made on the nights before one against it.
func holdDistances(distances []distanceAccumulator, nights []pacedNight, said []comingSleeps, night int, began, ended time.Time) {
	for made := night - 1; made >= 0 && nights[made].run == nights[night].run; made-- {
		ahead := nights[night].index - nights[made].index
		if ahead > len(distances) {
			return
		}
		if len(said[made].sleeps) < ahead {
			continue
		}
		sleep, distance := said[made].sleeps[ahead-1], &distances[ahead-1]
		off := began.Sub(sleep.begins).Abs()
		distance.errors = append(distance.errors, off.Hours())
		distance.widths = append(distance.widths, 2*sleep.beginsWithin.Hours())
		if off <= sleep.beginsWithin {
			distance.began++
		}
		if ended.Sub(sleep.ends).Abs() <= sleep.endsWithin {
			distance.ended++
		}
	}
}

func distanceReport(distances []distanceAccumulator) []BacktestDistance {
	var report []BacktestDistance
	for index, distance := range distances {
		count := len(distance.errors)
		if count == 0 {
			continue
		}
		report = append(report, BacktestDistance{
			SleepsAhead:         index + 1,
			Count:               count,
			HitRate:             round2(float64(distance.began) / float64(count)),
			WakeHitRate:         round2(float64(distance.ended) / float64(count)),
			MedianAbsErrorHours: round2(median(distance.errors)),
			P90AbsErrorHours:    round2(percentile(distance.errors, 90)),
			MedianWidthHours:    round2(median(distance.widths)),
		})
	}
	return report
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
