package estimation

import (
	"math"
	"time"

	"non24.app/core/domain"
)

// How the next sleeps are forecast (ADR-0084).
//
// A line through the last three weeks is a good forecast for a rhythm that
// keeps to a line. On more than two years of real nights it was not: it missed
// the next sleep by close to two hours, where "the same time as last night"
// missed it by an hour and a half. Four things in those nights say more than the
// line does, and this file is made of them.
//
//   - A rhythm can wander. When a sleep begins two hours late the next one is
//     mostly late as well, so the forecast starts from the last sleep and not
//     from where a line would have put it. How much of a surprise stays is a
//     person's own: nearly all of it for some, hardly any for a clock that
//     keeps its time under a changeable bedtime.
//   - The middle of a sleep says more than its start. After a long sleep the
//     next one begins later too.
//   - The pace depends on the hour. Sleep that begins late in the evening may
//     move on by much less in a day than sleep that begins at noon, as light and
//     the day's habits hold the one and hurry the other.
//   - The pace changes: slowly as a rule, and now and then all at once, when a
//     rhythm that held for months comes loose or takes hold again.
//
// Each way a rhythm may be is followed through the nights, and the forecasts
// are averaged by how well each explains them. With few nights that is the
// middle of the road, and the nights decide as they come in.
const (
	// paceNights is how many of the latest nights the pace is learned from, and
	// recentNights how many say how long a day is when a gap is counted.
	paceNights   = 365
	recentNights = 21
	// middleShare is how far into a sleep the point is that it is known by, and
	// middleReach how many hours longer or shorter than usual still count.
	middleShare = 0.5
	middleReach = 3.0
	// usualNights is how many nights say how long a sleep usually lasts.
	usualNights = 60

	// How many nights it takes to be half sure that the hour matters. The pace
	// itself is held to a day only so much, which a week outweighs.
	hourDoubt = 30
	paceDoubt = 0.02
	// What a night's surprise is taken to be, in hours, before there are nights
	// to say, and for how many nights that counts.
	expectedMiss   = 1.5
	expectedNights = 4
	// A night further off than this many usual surprises counts for less in the
	// pace, so one flight or one mistaken entry does not teach a rhythm.
	oddNight = 2.0
)

var (
	// surpriseStays are the shares of a night's surprise that may stay with the
	// rhythm, from a steady clock to a wandering one.
	surpriseStays = [...]float64{0.1, 0.3, 0.6, 1}
	// paceMoves is how much the pace may change from a night to the next, in
	// surprises: slowly, or as it does when a rhythm comes loose. odds are how
	// likely each is taken to be before the nights have their say.
	paceMoves = [...]struct{ by, odds float64 }{{0.02, 1}, {0.15, 0.125}}
)

// pacedNight is a main sleep as the pace is read from it, in hours.
type pacedNight struct {
	start float64 // since the first night's start
	span  float64 // how long it lasted
	clock float64 // the time on the clock when it began
	// cycles is how many cycles it began after the night before, and zero when
	// that cannot be told.
	cycles int
	// index numbers its cycle within run, the nights that can be counted
	// from one another.
	index, run int
}

// pacedNights reads main sleeps, one to a cycle and in order.
func pacedNights(episodes []domain.SleepSession) []pacedNight {
	if len(episodes) == 0 {
		return nil
	}
	nights := make([]pacedNight, len(episodes))
	first := sleepStart(episodes[0])
	for i, episode := range episodes {
		nights[i] = pacedNight{
			start: sleepStart(episode).Sub(first).Hours(),
			span:  sleepSpan(episode).Hours(),
			clock: clockHour(mustLocal(episode.Intervals[0].Interval.Start)),
		}
	}
	// Each gap is counted against the three weeks before it, as a fit made that
	// day would count it: a day may be an hour longer one year than the next.
	gaps := make([]time.Duration, 0, len(nights))
	for i := 1; i < len(nights); i++ {
		gap := hoursDuration(nights[i].start - nights[i-1].start)
		gaps = append(gaps, gap)
		period, _ := referencePeriod(gaps[max(0, len(gaps)-recentNights):])
		nights[i].index, nights[i].run = nights[i-1].index, nights[i-1].run
		if gap > 0 && countable(gap, period) {
			nights[i].cycles = wholeCycles(gap, period)
			nights[i].index += nights[i].cycles
			continue
		}
		nights[i].run++
	}
	return nights
}

// pace is how one person's sleep moves on from their latest night.
type pace struct {
	usual float64 // how long a sleep usually lasts
	clock float64 // what to add to a time in hours to have the hour of the day
	ways  []paceWay
}

// paceWay is the pace if so much of each surprise stays and the pace moves so
// much. Variances are in squares of one night's surprise.
type paceWay struct {
	weight       float64 // how likely the nights make it
	stays, moves float64
	miss         float64 // the variance of a surprise, in square hours

	// at is where the latest sleep sits, as a start, and speed how much later
	// the next begins than a day after it, before the hour has its say. unsure,
	// tied and unsettled are their variances and what they share.
	at, speed               float64
	unsure, tied, unsettled float64
	// hours are the two sides of the day's say, and doubt how far they are from
	// settled. follows and pulls are how at and speed would move with them.
	hours          [2]float64
	doubt          [2][2]float64
	follows, pulls [2]float64
}

// hourTerms are the slow and the fast side of the day at a time on the clock.
func hourTerms(clock float64) [2]float64 {
	sin, cos := math.Sincos(clock * math.Pi / 12)
	return [2]float64{cos, sin}
}

// paceStep is the step from one night to the next: how much further than whole
// days it went, how many cycles it was, and the hour it was made from.
type paceStep struct {
	moved  float64
	cycles float64
	terms  [2]float64
	begins bool // a new run, which nothing before it says the place of
}

// learnPace reads the pace from the nights given, the last of which is the
// night the forecast starts from. There must be at least one.
func learnPace(nights []pacedNight) pace {
	nights = nights[max(0, len(nights)-paceNights):]
	last := nights[len(nights)-1]
	usual := usualSpan(nights)
	middle := func(night pacedNight) float64 {
		return middleShare * min(middleReach, max(-middleReach, night.span-usual))
	}
	steps := make([]paceStep, 0, len(nights))
	for i := 1; i < len(nights); i++ {
		if nights[i].cycles == 0 {
			steps = append(steps, paceStep{begins: true})
			continue
		}
		from, cycles := nights[i-1], float64(nights[i].cycles)
		terms := hourTerms(from.clock + middle(from))
		steps = append(steps, paceStep{
			moved:  nights[i].start + middle(nights[i]) - from.start - middle(from) - 24*cycles,
			cycles: cycles, terms: [2]float64{terms[0] * cycles, terms[1] * cycles},
		})
	}

	result := pace{usual: usual, clock: last.clock - last.start, ways: make([]paceWay, 0, len(surpriseStays)*len(paceMoves))}
	fit := paceFit{steps: steps, rows: make([][3]float64, 0, len(steps)), sizes: make([]float64, len(steps)), weights: make([]float64, len(steps))}
	best := math.Inf(-1)
	for _, stays := range surpriseStays {
		for _, moves := range paceMoves {
			way, evidence := fit.way(stays, moves.by)
			way.at += last.start + middle(last)
			way.weight = evidence + math.Log(moves.odds)
			best = max(best, way.weight)
			result.ways = append(result.ways, way)
		}
	}
	sum := 0.0
	for i := range result.ways {
		result.ways[i].weight = math.Exp(result.ways[i].weight - best)
		sum += result.ways[i].weight
	}
	for i := range result.ways {
		result.ways[i].weight /= sum
	}
	return result
}

// paceFit holds what fitting each way needs, so that they share it.
type paceFit struct {
	steps          []paceStep
	rows           [][3]float64 // each surprise, and what it would be for each side of the day
	sizes, weights []float64
}

// way follows the place and the pace of the sleep from night to night, by a
// Kalman filter, and fits the hour's say to what surprises are left. Places are
// counted from the latest sleep. It also gives the logarithm of how likely the
// nights are this way, up to a number that is the same for every way.
func (f *paceFit) way(stays, moves float64) (paceWay, float64) {
	steps, wanders, rests := stays*stays, moves*moves, 1-stays
	way := paceWay{stays: stays, moves: moves, unsure: rests, unsettled: 1 / paceDoubt}
	// lag is how far the followed place is behind the sleep, and speed its pace:
	// without the hour's say, and then what each side of the day adds to them.
	var lag, speed [3]float64
	f.rows = f.rows[:0]
	spreads := 0.0
	for _, step := range f.steps {
		if step.begins {
			// Where the sleep is now is known only from itself. The pace goes on.
			lag, way.unsure, way.tied = [3]float64{}, rests, 0
			continue
		}
		cycles := step.cycles
		way.unsure += cycles*(2*way.tied+cycles*way.unsettled) + steps*cycles
		way.tied += cycles * way.unsettled
		way.unsettled += wanders * cycles
		size := way.unsure + rests
		follows, pulls := way.unsure/size, way.tied/size
		moved := [3]float64{step.moved, -step.terms[0], -step.terms[1]}
		scale := 1 / math.Sqrt(size)
		var row [3]float64
		for column := range lag {
			off := lag[column] + moved[column] - cycles*speed[column]
			row[column] = off * scale
			lag[column] = off * (1 - follows)
			speed[column] += pulls * off
		}
		f.rows = append(f.rows, row)
		spreads += math.Log(size)
		way.unsettled -= pulls * way.tied
		way.tied *= 1 - follows
		way.unsure *= 1 - follows
	}

	// The hour's say is the one that leaves the smallest surprises, held near
	// nothing until the nights say otherwise.
	weights, sizes := f.weights[:len(f.rows)], f.sizes[:len(f.rows)]
	for i := range weights {
		weights[i] = 1
	}
	settled, total := 0.0, 0.0
	for round := 0; ; round++ {
		way.hours, way.doubt, settled = solveHours(f.rows, weights)
		for i, row := range f.rows {
			sizes[i] = math.Abs(row[0] + way.hours[0]*row[1] + way.hours[1]*row[2])
		}
		if round == 2 {
			break
		}
		most := oddNight * max(0.1, 1.4826*median(sizes))
		for i, size := range sizes {
			weights[i] = 1
			if size > most {
				weights[i] = most / size
			}
		}
	}
	for i, size := range sizes {
		total += weights[i] * size * size
	}
	total += hourDoubt * (way.hours[0]*way.hours[0] + way.hours[1]*way.hours[1])
	free := float64(max(1, len(f.rows)-1))
	way.miss = (total + expectedNights*expectedMiss*expectedMiss) / (free + expectedNights)
	way.at, way.speed = -lag[0], speed[0]
	for side, say := range way.hours {
		way.follows[side], way.pulls[side] = -lag[side+1], speed[side+1]
		way.at += say * way.follows[side]
		way.speed += say * way.pulls[side]
	}
	return way, -0.5 * (free*math.Log(max(total, 1e-9)) + spreads + settled)
}

// usualSpan is how long a sleep usually lasts.
func usualSpan(nights []pacedNight) float64 {
	nights = nights[max(0, len(nights)-usualNights):]
	spans := make([]float64, len(nights))
	for i, night := range nights {
		spans[i] = night.span
	}
	return median(spans)
}

// ahead gives where each of the coming sleeps is expected to begin and how far
// off, as a standard deviation, the pace itself takes that to be. Times are in
// hours since the first night's start, and no cycle is shorter or longer than
// the estimator supports.
func (p pace) ahead(cycles int, config Config) (begins, spread []float64) {
	begins, spread = make([]float64, cycles), make([]float64, cycles)
	paths := make([][]float64, len(p.ways))
	shortest, longest := config.MinimumPeriod.Hours(), config.MaximumPeriod.Hours()
	for index, way := range p.ways {
		paths[index] = make([]float64, cycles)
		at, terms := way.at, way.follows
		for cycle := range begins {
			hour := hourTerms(p.clock + at)
			at += min(longest, max(shortest, 24+way.speed+hour[0]*way.hours[0]+hour[1]*way.hours[1]))
			for side := range terms {
				terms[side] += way.pulls[side] + hour[side]
			}
			paths[index][cycle] = at
			begins[cycle] += way.weight * at

			further := float64(cycle + 1)
			unsure := way.unsure + further*(2*way.tied+further*way.unsettled) + way.stays*way.stays*further + 1 - way.stays
			unsure += way.moves * way.moves * (further - 1) * further * (2*further - 1) / 6
			for i, row := range way.doubt {
				for j, value := range row {
					unsure += terms[i] * value * terms[j]
				}
			}
			spread[cycle] += way.weight * way.miss * unsure
		}
	}
	for cycle := range begins {
		for index, way := range p.ways {
			apart := paths[index][cycle] - begins[cycle]
			spread[cycle] += way.weight * apart * apart
		}
		spread[cycle] = math.Sqrt(spread[cycle])
	}
	return begins, spread
}

// startingAt is the pace carried on from another place than the latest sleep's.
func (p pace) startingAt(hours float64) pace {
	ways := append([]paceWay(nil), p.ways...)
	for i := range ways {
		ways[i].at = hours
	}
	p.ways = ways
	return p
}

// solveHours is the weighted least squares fit of what the two sides of the day
// take off each surprise. It also gives the inverse of the system it solved and
// the logarithm of its determinant.
func solveHours(rows [][3]float64, weights []float64) (hours [2]float64, inverse [2][2]float64, logDeterminant float64) {
	aa, ab, bb, a, b := float64(hourDoubt), 0.0, float64(hourDoubt), 0.0, 0.0
	for i, row := range rows {
		weight := weights[i]
		aa += weight * row[1] * row[1]
		ab += weight * row[1] * row[2]
		bb += weight * row[2] * row[2]
		a -= weight * row[1] * row[0]
		b -= weight * row[2] * row[0]
	}
	determinant := aa*bb - ab*ab
	inverse = [2][2]float64{{bb / determinant, -ab / determinant}, {-ab / determinant, aa / determinant}}
	for side := range hours {
		hours[side] = inverse[side][0]*a + inverse[side][1]*b
	}
	return hours, inverse, math.Log(determinant)
}
