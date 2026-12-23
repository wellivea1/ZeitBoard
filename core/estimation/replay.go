package estimation

import (
	"math"
	"time"

	"non24.app/core/domain"
)

// How wide a forecast's ranges are (ADR-0084).
//
// "Sleep is likely to begin between nine and one" is a promise about how often
// it does. It used to come from a formula, and on two years of real nights sleep
// began inside such a range just over half the time. The ranges are therefore
// measured. From each of a person's latest nights the forecast that would have
// been made that day is made again, out of the nights before it alone, and held
// against the nights that followed. The range at each distance is the one that
// would have held four times in five.
//
// The first nights have few forecasts behind them, so what the pace takes its
// own misses to be counts for a while, with something added for what a short
// record cannot know.
const (
	// likelyShare is how often a range has to hold for ZeitBoard to say "likely".
	// Past the first week it grows to farShare over the second: a day booked that
	// far ahead is wrong long before anyone can see that it is.
	likelyShare = 0.8
	farShare    = 0.9
	likelyWords = "four times in five"
	farWords    = "nine times in ten"
	// lookBack is how many of the latest nights are forecast from again.
	lookBack = 120
	// ownWord is for how many past forecasts the pace's own word counts, and
	// ownCaution what is added to it.
	ownWord    = 15
	ownCaution = 1.25
	// leastSpanSpread is the least a sleep's length is taken to vary, in hours.
	leastSpanSpread = 0.25
	// forecastsToSay is how many past forecasts it takes to tell a person how
	// near theirs come.
	forecastsToSay = 10
)

// replay forecasts from each night in turn and keeps how far off it was.
type replay struct {
	nights []pacedNight
	config Config
	cycles int
	// from is the first night a forecast is made from, and made the forecasts,
	// one to a night from there.
	from int
	made []paceForecast
	// missed is how far off the forecasts were, by cycles ahead and in the order
	// the nights came.
	missed [][]pastMiss
}

// paceForecast is where the pace alone puts each coming sleep, and how far off
// it takes that to be.
type paceForecast struct {
	begins, ends           []float64
	beginSpread, endSpread []float64
}

// pastMiss is how many hours a forecast made on one night was off.
type pastMiss struct {
	made       int
	begin, end float64
}

func newReplay(nights []pacedNight, config Config, cycles, from int) *replay {
	return &replay{nights: nights, config: config, cycles: cycles, from: max(config.MinimumEpisodes-1, from), missed: make([][]pastMiss, cycles)}
}

// through brings the replay up to a night: it holds the earlier forecasts
// against each night on the way, and makes a forecast from each.
func (r *replay) through(night int) {
	for at := r.from + len(r.made); at <= night; at++ {
		r.hold(at)
		r.made = append(r.made, forecastFrom(r.nights[:at+1], r.config, r.cycles))
	}
}

// hold measures the forecasts already made against a night that has come.
func (r *replay) hold(night int) {
	came := r.nights[night]
	for made := night - 1; made >= r.from; made-- {
		cycles := came.index - r.nights[made].index
		if r.nights[made].run != came.run || cycles > r.cycles {
			return
		}
		forecast := r.made[made-r.from]
		r.missed[cycles-1] = append(r.missed[cycles-1], pastMiss{
			made:  made,
			begin: math.Abs(came.start - forecast.begins[cycles-1]),
			end:   math.Abs(came.start + came.span - forecast.ends[cycles-1]),
		})
	}
}

// forecastFrom is the pace's forecast from the last of the nights given.
func forecastFrom(nights []pacedNight, config Config, cycles int) paceForecast {
	return paceAhead(learnPace(nights), nights, config, cycles)
}

func paceAhead(pace pace, nights []pacedNight, config Config, cycles int) paceForecast {
	begins, spread := pace.ahead(cycles, config)
	forecast := paceForecast{begins: begins, beginSpread: spread, ends: make([]float64, cycles), endSpread: make([]float64, cycles)}
	varies := spanSpread(nights, pace.usual)
	for cycle := range begins {
		forecast.ends[cycle] = begins[cycle] + pace.usual
		forecast.endSpread[cycle] = math.Hypot(spread[cycle], varies)
	}
	return forecast
}

// spanSpread is how much the length of a sleep varies about the usual.
func spanSpread(nights []pacedNight, usual float64) float64 {
	nights = nights[max(0, len(nights)-usualNights):]
	off := make([]float64, len(nights))
	for i, night := range nights {
		off[i] = math.Abs(night.span - usual)
	}
	return max(leastSpanSpread, 1.4826*median(off))
}

// sleepAhead is one coming sleep: where it is expected to begin and end, and how
// far either way of that it is likely to.
type sleepAhead struct {
	begins, ends             time.Time
	beginsWithin, endsWithin time.Duration
	// checked is how many past forecasts this far ahead the ranges rest on.
	checked int
}

func (s sleepAhead) beginning(zoneID string) domain.TimeRange {
	return about(s.begins, s.beginsWithin, zoneID)
}

func (s sleepAhead) ending(zoneID string) domain.TimeRange {
	return about(s.ends, s.endsWithin, zoneID)
}

// about is a time give or take so much, to the minute it is read to.
func about(middle time.Time, either time.Duration, zoneID string) domain.TimeRange {
	start, _ := domain.NewZonedInstant(middle.Add(-either).Round(time.Minute), zoneID)
	end, _ := domain.NewZonedInstant(middle.Add(either).Round(time.Minute), zoneID)
	return domain.TimeRange{Start: start, End: end}
}

// sleeps are the coming sleeps as forecast from a night, with the ranges the
// forecasts of the nights before it turned out to need. No range is narrower
// than the one for the sleep before it. extra is added to each, for a doubt the
// past forecasts did not have.
func (r *replay) sleeps(forecast paceForecast, night int, first time.Time, extra float64) []sleepAhead {
	sleeps := make([]sleepAhead, r.cycles)
	least := r.config.BaseUncertainty.Hours()
	begin, end := least, least
	for cycle := range sleeps {
		begins := make([]float64, 0, lookBack+ownWord)
		ends := make([]float64, 0, lookBack+ownWord)
		past := r.missed[cycle]
		for i := len(past) - 1; i >= 0 && past[i].made >= night-lookBack; i-- {
			begins = append(begins, past[i].begin)
			ends = append(ends, past[i].end)
		}
		checked := len(begins)
		for _, share := range ownMisses {
			begins = append(begins, share*forecast.beginSpread[cycle])
			ends = append(ends, share*forecast.endSpread[cycle])
		}
		share := likelyShare
		if past := cycle + 1 - r.config.ForecastCycles; past > 0 {
			// A calm month looks the furthest ahead and is the least like the one
			// after it. Past the first week no range is narrower than the pace's own.
			share += (farShare - likelyShare) * min(1, float64(past)/float64(r.config.ForecastCycles))
			own := math.Sqrt2 * math.Erfinv(share)
			begin = max(begin, own*forecast.beginSpread[cycle])
			end = max(end, own*forecast.endSpread[cycle])
		}
		begin = max(begin, percentile(begins, 100*share))
		end = max(end, percentile(ends, 100*share))
		sleeps[cycle] = sleepAhead{
			begins:       first.Add(hoursDuration(forecast.begins[cycle])),
			ends:         first.Add(hoursDuration(forecast.ends[cycle])),
			beginsWithin: hoursDuration(r.config.UncertaintyScale * (begin + extra)),
			endsWithin:   hoursDuration(r.config.UncertaintyScale * (end + extra)),
			checked:      checked,
		}
	}
	return sleeps
}

// ownMisses are misses as evenly spread as chance would have them, for a spread
// of one, with the caution already in them.
var ownMisses = func() [ownWord]float64 {
	var misses [ownWord]float64
	for i := range misses {
		misses[i] = ownCaution * math.Sqrt2 * math.Erfinv((float64(i)+0.5)/ownWord)
	}
	return misses
}()

// comingSleeps are the sleeps ahead of a person, and how long one usually lasts.
type comingSleeps struct {
	usual  time.Duration
	sleeps []sleepAhead
	// after is the sleep that follows the last of them. It says when the waking
	// time before it ends, and nothing else is said of it.
	after sleepAhead
}

// forecastSleeps forecasts from the last of the nights a fit rests on.
func forecastSleeps(episodes []domain.SleepSession, model fittedEpisodeModel, config Config, cycles int) comingSleeps {
	nights := pacedNights(episodes)
	last := len(nights) - 1
	past := newReplay(nights, config, cycles+1, last-lookBack)
	past.through(last)
	return past.coming(model, sleepStart(episodes[0]))
}

// coming is the forecast from the last night the replay was brought to.
func (r *replay) coming(model fittedEpisodeModel, first time.Time) comingSleeps {
	night := r.from + len(r.made) - 1
	forecast, extra := r.made[len(r.made)-1], 0.0
	if model.shift != nil {
		// The newest sleeps are far from the rhythm before them, and whether it
		// moved with them is not known. The pace is the same either way; the
		// place it goes on from lies between the two, and the range reaches both.
		nights := r.nights[:night+1]
		place := model.onset.onsetAt(model.onset.lastIndex).Sub(first).Hours()
		forecast = paceAhead(learnPace(nights).startingAt(place), nights, r.config, r.cycles)
		extra = model.onset.shiftUncertainty
	}
	sleeps := r.sleeps(forecast, night, first, extra)
	return comingSleeps{
		usual:  hoursDuration(forecast.ends[0] - forecast.begins[0]),
		sleeps: sleeps[:len(sleeps)-1],
		after:  sleeps[len(sleeps)-1],
	}
}

// nightsBehind are the nights a forecast from a fit rests on: every night on
// record before the fit's, and then the fit's own, without the odd ones it set
// aside.
func nightsBehind(episodes []domain.SleepSession, model fittedEpisodeModel) []domain.SleepSession {
	first := sleepStart(model.episodes[0])
	nights := make([]domain.SleepSession, 0, len(episodes))
	for _, episode := range episodes {
		if !sleepStart(episode).Before(first) {
			break
		}
		nights = append(nights, episode)
	}
	return append(nights, model.episodes...)
}

// windows are the forecast sleep with the given number and the waking time
// after it. Each reaches from the earliest it is likely to begin to the latest
// it is likely to end, so the two share the hours that could go either way.
func (c comingSleeps) windows(index int, zoneID string) (sleep, waking domain.AvailabilityWindow) {
	next := c.after
	if index+1 < len(c.sleeps) {
		next = c.sleeps[index+1]
	}
	begins, ends, again := c.sleeps[index].beginning(zoneID), c.sleeps[index].ending(zoneID), next.beginning(zoneID)
	return domain.AvailabilityWindow{
			Kind:     domain.AvailabilityPredictedSleep,
			Interval: domain.TimeRange{Start: begins.Start, End: ends.End},
			Begins:   &begins, Ends: &ends,
			Explanation: "Likely sleep. The range widens the further ahead it is.",
		}, domain.AvailabilityWindow{
			Kind:     domain.AvailabilityPredictedWake,
			Interval: domain.TimeRange{Start: ends.Start, End: again.End},
			Begins:   &ends, Ends: &again,
			Explanation: "Likely awake, leaving out the hours that could go either way.",
		}
}
