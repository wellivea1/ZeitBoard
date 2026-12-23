package estimation

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"non24.app/core/civilfmt"
	"non24.app/core/domain"
)

// RhythmProjection is a presentation-ready, but engine-derived, view of the
// estimator's output: the line through the latest nights, its band, and the
// widening forecast that Estimate gives, mapped onto civil clock time for the
// Rhythm actogram and drift charts. It exists so the visualizer reflects the
// real estimation engine instead of a hand-authored fixture that could drift
// from the math.
type RhythmProjection struct {
	FixtureMode    bool               `json:"fixtureMode"`
	EstimateSource string             `json:"estimateSource,omitempty"`
	Status         string             `json:"status,omitempty"`
	Refusal        *EstimationRefusal `json:"refusal,omitempty"`

	ActogramSummary string       `json:"actogramSummary"`
	ObservedRows    []RhythmBand `json:"observedRows"`
	ForecastRows    []RhythmBand `json:"forecastRows"`
	Now             RhythmNow    `json:"now"`

	DriftTitle      string             `json:"driftTitle"`
	SlopeLabel      string             `json:"slopeLabel"`
	DriftConfidence string             `json:"driftConfidence"`
	DriftSummary    string             `json:"driftSummary"`
	YMinHour        float64            `json:"yMinHour"`
	YMaxHour        float64            `json:"yMaxHour"`
	DriftPoints     []RhythmDriftPoint `json:"driftPoints"`
}

// RhythmBand is one sleep interval (observed or forecast) placed on the
// 0-24h actogram track. CivilDate/ZoneID keep hover-time arithmetic anchored
// to structured civil data; StartHour/DurationHours place the visual band.
type RhythmBand struct {
	ID            string  `json:"id"`
	Day           string  `json:"day"`
	CivilDate     string  `json:"civilDate"`
	ZoneID        string  `json:"zoneId"`
	StartHour     float64 `json:"startHour"`
	DurationHours float64 `json:"durationHours"`
	Kind          string  `json:"kind"`
	StartLabel    string  `json:"startLabel"`
	WakeLabel     string  `json:"wakeLabel"`
	DurationLabel string  `json:"durationLabel"`
	Source        string  `json:"source"`
	Confidence    string  `json:"confidence"`
}

// RhythmDriftPoint is one episode on the sleep-onset drift chart. The Hour
// fields are unwrapped (they may run below 0 or above 24) so the free-running
// trend stays a readable line across midnight; OnsetLabel carries the civil
// clock time for the screen-reader table.
type RhythmDriftPoint struct {
	ID           string  `json:"id"`
	Day          string  `json:"day"`
	CivilDate    string  `json:"civilDate"`
	ZoneID       string  `json:"zoneId"`
	OnsetHour    float64 `json:"onsetHour"`
	FitHour      float64 `json:"fitHour"`
	BandLowHour  float64 `json:"bandLowHour"`
	BandHighHour float64 `json:"bandHighHour"`
	OnsetLabel   string  `json:"onsetLabel"`
	Source       string  `json:"source"`
	Confidence   string  `json:"confidence"`
}

type RhythmNow struct {
	Label     string  `json:"label"`
	Day       string  `json:"day"`
	CivilDate string  `json:"civilDate"`
	ZoneID    string  `json:"zoneId"`
	Hour      float64 `json:"hour"`
}

// Project derives the Rhythm visualization from the same sessions and fit the
// estimator uses. It returns the estimator's refusal unchanged when the data
// is insufficient or out of range, so the UI can show an honest refusal rather
// than an invented chart.
func (e RobustEstimator) Project(ctx context.Context, sessions []domain.SleepSession, asOf time.Time) (RhythmProjection, error) {
	read, err := e.read(ctx, sessions, configWithDefaults(e.Config).ForecastCycles)
	if err != nil {
		return RhythmProjection{}, err
	}
	estimate, err := read.estimate(asOf)
	if err != nil {
		return RhythmProjection{}, err
	}
	// The drift line is the line through the latest nights. It can leave out
	// some that were recorded: the actogram below shows them all.
	recorded, model := read.recent, read.model
	episodes, fit := model.episodes, model.onset
	// Robust 1-sigma band (1.4826 * MAD), floored so it stays visible.
	bandHours := math.Max(0.5, 1.4826*fit.residualMAD)

	// Unwrap the fit's clock-hour series by continuity, then place each onset
	// nearest its fit, so the drift line reads across midnight.
	fitPlot := make([]float64, len(episodes))
	onsetPlot := make([]float64, len(episodes))
	yMin := math.Inf(1)
	yMax := math.Inf(-1)
	driftPoints := make([]RhythmDriftPoint, len(episodes))
	for i, episode := range episodes {
		onset := episode.Intervals[0].Interval.Start
		pointZoneID := onset.ZoneID
		fitInstant, ferr := domain.NewZonedInstant(model.fittedOnset(i), pointZoneID)
		if ferr != nil {
			return RhythmProjection{}, ferr
		}
		fitClock := clockHour(mustLocal(fitInstant))
		onsetClock := clockHour(mustLocal(onset))
		if i == 0 {
			fitPlot[i] = fitClock
		} else {
			fitPlot[i] = nearest(fitClock, fitPlot[i-1])
		}
		onsetPlot[i] = nearest(onsetClock, fitPlot[i])
		low := fitPlot[i] - bandHours
		high := fitPlot[i] + bandHours
		yMin = math.Min(yMin, math.Min(onsetPlot[i], low))
		yMax = math.Max(yMax, math.Max(onsetPlot[i], high))
		_, conf := episodeKind(episode)
		driftPoints[i] = RhythmDriftPoint{
			ID:           "drift-" + string(episode.ID),
			Day:          mustLocal(onset).Format("Jan 2"),
			CivilDate:    mustLocal(onset).Format("2006-01-02"),
			ZoneID:       pointZoneID,
			OnsetHour:    round2(onsetPlot[i]),
			FitHour:      round2(fitPlot[i]),
			BandLowHour:  round2(low),
			BandHighHour: round2(high),
			OnsetLabel:   e.Clock.Time(mustLocal(onset)),
			Source:       sourceLabel(episode),
			Confidence:   conf,
		}
	}

	observed := recordedRows(sessions, sleepStart(recorded[0]), e.Clock)

	// Forecast rows from the engine's widening predicted sleep windows.
	forecast := make([]RhythmBand, 0, len(estimate.PredictedSleepWindows))
	for i, window := range estimate.PredictedSleepWindows {
		start := mustLocal(window.Interval.Start)
		end := mustLocal(window.Interval.End)
		forecast = append(forecast, RhythmBand{
			ID:            fmt.Sprintf("forecast-%d", i+1),
			Day:           start.Format("Jan 2"),
			CivilDate:     start.Format("2006-01-02"),
			ZoneID:        window.Interval.Start.ZoneID,
			StartHour:     round2(clockHour(start)),
			DurationHours: round2(window.Interval.Duration().Hours()),
			Kind:          "forecast",
			StartLabel:    e.Clock.Format(start, "Jan 2, 3:04 PM") + " at the earliest",
			WakeLabel:     e.Clock.Format(end, "Jan 2, 3:04 PM") + " at the latest",
			DurationLabel: durationLabel(window.Interval.Duration()) + " range",
			Source:        forecastSource(i),
			Confidence:    confidenceLabel(window.Confidence.Level),
		})
	}

	nowLocal := mustLocal(estimate.AsOf)
	confLabel := confidenceLabel(estimate.Confidence.Level)

	return RhythmProjection{
		FixtureMode:     false,
		Status:          "estimated",
		ActogramSummary: "Your recorded sleep, one row to a day and each row two days wide, then the forecast. Its bands widen as it gets less sure.",
		ObservedRows:    observed,
		ForecastRows:    forecast,
		Now: RhythmNow{
			Label:     "now",
			Day:       nowLocal.Format("Jan 2"),
			CivilDate: nowLocal.Format("2006-01-02"),
			ZoneID:    estimate.AsOf.ZoneID,
			Hour:      round2(clockHour(nowLocal)),
		},
		DriftTitle:      "How your sleep moves",
		SlopeLabel:      DriftWords(estimate.ObservedDriftPerCycle),
		DriftConfidence: confLabel,
		DriftSummary:    "Your sleep starts " + DriftWords(estimate.ObservedDriftPerCycle) + ".",
		YMinHour:        round2(yMin - 0.5),
		YMaxHour:        round2(yMax + 0.5),
		DriftPoints:     driftPoints,
	}, nil
}

// RecordedRows are the sleeps an actogram draws when there is no estimate to
// draw with them: the recorded nights are the person's own, and a forecast that
// cannot be made is no reason to hide them. They reach as far back as an
// estimate would have read.
func (e RobustEstimator) RecordedRows(sessions []domain.SleepSession) []RhythmBand {
	starts := make([]time.Time, 0, len(sessions))
	for _, session := range sessions {
		if session.IsPrincipalSleep() && len(session.Intervals) > 0 {
			starts = append(starts, sleepStart(session))
		}
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i].After(starts[j]) })
	var since time.Time
	if maximum := configWithDefaults(e.Config).MaximumEpisodes; maximum > 0 && len(starts) > maximum {
		since = starts[maximum-1]
	}
	return recordedRows(sessions, since, e.Clock)
}

// recordedRows are the main sleeps and naps that began at since or later,
// newest first. Each piece of a broken night is drawn where it was slept, and a
// sleep the fit left out is drawn like any other.
func recordedRows(sessions []domain.SleepSession, since time.Time, clock civilfmt.Clock) []RhythmBand {
	recorded := make([]domain.SleepSession, 0, len(sessions))
	for _, session := range sessions {
		if session.Suppressed || len(session.Intervals) == 0 || sleepStart(session).Before(since) {
			continue
		}
		recorded = append(recorded, session)
	}
	sort.SliceStable(recorded, func(i, j int) bool { return sleepStart(recorded[i]).After(sleepStart(recorded[j])) })
	rows := make([]RhythmBand, 0, len(recorded))
	for _, session := range recorded {
		for piece := range session.Intervals {
			if session.Intervals[piece].Interval.Validate() == nil {
				rows = append(rows, observedBand(session, piece, clock))
			}
		}
	}
	return rows
}

// observedBand is one recorded piece of a sleep; a night slept in one piece has
// only the first.
func observedBand(episode domain.SleepSession, piece int, clock civilfmt.Clock) RhythmBand {
	interval := episode.Intervals[piece].Interval
	id := "sleep-" + string(episode.ID)
	if piece > 0 {
		id = fmt.Sprintf("%s-%d", id, piece+1)
	}
	start := mustLocal(interval.Start)
	end := mustLocal(interval.End)
	kind, conf := episodeKind(episode)
	return RhythmBand{
		ID:            id,
		Day:           start.Format("Jan 2"),
		CivilDate:     start.Format("2006-01-02"),
		ZoneID:        interval.Start.ZoneID,
		StartHour:     round2(clockHour(start)),
		DurationHours: round2(interval.Duration().Hours()),
		Kind:          kind,
		StartLabel:    clock.Format(start, "Jan 2, 3:04 PM"),
		WakeLabel:     clock.Format(end, "Jan 2, 3:04 PM"),
		DurationLabel: durationLabel(interval.Duration()),
		Source:        sourceLabel(episode),
		Confidence:    conf,
	}
}

// episodeKind classifies a sleep episode for the actogram legend and the band
// confidence, from its recorded evidence (not from invented styling).
func episodeKind(episode domain.SleepSession) (kind string, confidence string) {
	if episode.IsNapSleep() {
		return "nap", "Low"
	}
	if !episode.IsPrincipalSleep() {
		return "inferred", "Low"
	}
	start := episode.Intervals[0].StartEvidence
	end := episode.Intervals[0].EndEvidence
	if len(start.CorrectionIDs) > 0 || len(end.CorrectionIDs) > 0 {
		return "corrected", "Medium"
	}
	switch start.Status {
	case domain.StatusInferred:
		return "inferred", "Low"
	default:
		return "observed", "High"
	}
}

func sourceLabel(episode domain.SleepSession) string {
	if episode.SourceLabel != "" {
		return episode.SourceLabel
	}
	switch episode.Intervals[0].StartEvidence.Acquisition {
	case domain.AcquisitionImported:
		return "Imported"
	case domain.AcquisitionCollected:
		return "Device activity"
	default:
		return "Logged by you"
	}
}

func confidenceLabel(level domain.ConfidenceLevel) string {
	switch level {
	case domain.ConfidenceHigh:
		return "High"
	case domain.ConfidenceMedium:
		return "Medium"
	default:
		return "Low"
	}
}

// DriftWords is how a rhythm moves, as people with Non-24 say it: by how much
// sleep starts later, or earlier, from one day to the next.
func DriftWords(perCycle time.Duration) string {
	minutes := int(math.Round(perCycle.Minutes()))
	direction := "later"
	if minutes < 0 {
		minutes, direction = -minutes, "earlier"
	}
	switch minutes {
	case 0:
		return "about the same time each day"
	case 1:
		return "about 1 minute " + direction + " each day"
	default:
		return fmt.Sprintf("about %d minutes %s each day", minutes, direction)
	}
}

func mustLocal(instant domain.ZonedInstant) time.Time {
	local, err := instant.InLocation()
	if err != nil {
		return instant.UTC
	}
	return local
}

func clockHour(t time.Time) float64 {
	return float64(t.Hour()) + float64(t.Minute())/60 + float64(t.Second())/3600
}

// nearest shifts value by whole days so it lands within +/-12h of ref, keeping
// a clock-hour series continuous across midnight.
func nearest(value, ref float64) float64 {
	for value-ref > 12 {
		value -= 24
	}
	for value-ref < -12 {
		value += 24
	}
	return value
}

func round2(value float64) float64 {
	return math.Round(value*100) / 100
}

func durationLabel(d time.Duration) string {
	if d < 0 {
		d = -d
	}
	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	if hours == 0 {
		return fmt.Sprintf("%d min", minutes)
	}
	return fmt.Sprintf("%d hr %d min", hours, minutes)
}

// forecastSource says how far ahead a forecast sleep is, counted in sleeps.
func forecastSource(index int) string {
	if index == 0 {
		return "Forecast, your next sleep"
	}
	return fmt.Sprintf("Forecast, %d sleeps ahead", index+1)
}
