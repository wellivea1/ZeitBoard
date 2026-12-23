package estimation

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"non24.app/core/domain"
)

// life is a made-up rhythm. The place of its sleep wanders by walk hours from
// night to night, and each sleep begins within jitter hours of it.
type life struct {
	name         string
	period       float64
	walk, jitter float64
	// hold slows the pace of sleep that begins near eleven at night by so many
	// hours a day, and hurries that of sleep that begins near eleven in the day.
	hold float64
	// changes is the night the period becomes later, or zero for never.
	changes int
	later   float64
}

var lives = []life{
	{name: "steady", period: 25.2, walk: 0.1, jitter: 0.3},
	{name: "a changeable bedtime", period: 24.6, walk: 0.1, jitter: 0.9},
	{name: "ordinary", period: 25.0, walk: 0.4, jitter: 0.7},
	{name: "wandering", period: 25.5, walk: 1.0, jitter: 0.8},
	{name: "held by the night", period: 25.5, walk: 0.9, jitter: 0.6, hold: 0.9},
	{name: "coming loose", period: 24, walk: 0.15, jitter: 0.5, changes: 60, later: 25.2},
	{name: "taking hold", period: 25.2, walk: 0.15, jitter: 0.5, changes: 60, later: 24},
}

func (l life) nights(seed int64, count int) []domain.SleepSession {
	random := rand.New(rand.NewSource(seed))
	at := random.Float64() * 24
	base := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	sessions := make([]domain.SleepSession, count)
	for night := range sessions {
		start := base.Add(hoursDuration(at + random.NormFloat64()*l.jitter))
		sessions[night] = syntheticSessions(1, start, 24*time.Hour, hoursDuration(max(4, 8+random.NormFloat64()*0.8)), "UTC")[0]
		sessions[night].ID = domain.SleepSessionID(fmt.Sprintf("%d-%03d", seed, night))
		period := l.period
		if l.changes > 0 && night >= l.changes {
			period = l.later
		}
		at += period + random.NormFloat64()*l.walk - l.hold*math.Cos((at-23)*math.Pi/12)
	}
	return sessions
}

// A forecast is worth showing if it comes nearer than counting on would: the
// time of the last sleep, moved by as much as the last ten nights moved in a
// day. The line that was drawn through three weeks did not, on real nights.
//
// And a range is worth reading if sleep begins and ends inside it as often as
// it says. The formula it came from held barely more than half the time.
func TestTheForecastBeatsCountingOnAndKeepsItsWord(t *testing.T) {
	const sleepers, recorded = 12, 110
	for _, life := range lives {
		t.Run(life.name, func(t *testing.T) {
			t.Parallel()
			ahead := []int{1, 3, 7}
			forecast, counted := map[int][]float64{}, map[int][]float64{}
			held, woke, said := 0.0, 0.0, 0.0
			for seed := range int64(sleepers) {
				nights := life.nights(seed, recorded)
				report, err := (RobustEstimator{}).Backtest(context.Background(), nights)
				if err != nil {
					t.Fatal(err)
				}
				for _, distance := range report.Distances {
					held += distance.HitRate * float64(distance.Count)
					woke += distance.WakeHitRate * float64(distance.Count)
					said += float64(distance.Count)
					if slices.Contains(ahead, distance.SleepsAhead) {
						forecast[distance.SleepsAhead] = append(forecast[distance.SleepsAhead], distance.MedianAbsErrorHours)
					}
				}
				for _, sleeps := range ahead {
					var off []float64
					for night := 10; night+sleeps < recorded; night++ {
						last := sleepStart(nights[night])
						day := last.Sub(sleepStart(nights[night-10])) / 10
						off = append(off, sleepStart(nights[night+sleeps]).Sub(last.Add(day*time.Duration(sleeps))).Abs().Hours())
					}
					counted[sleeps] = append(counted[sleeps], median(off))
				}
			}
			for _, sleeps := range ahead {
				ours, simple := mean(forecast[sleeps]), mean(counted[sleeps])
				t.Logf("%d sleeps ahead: off by %.2f h typically, counting on %.2f h", sleeps, ours, simple)
				if ours > 1.03*simple { // for a rhythm that only wanders there is little to add
					t.Errorf("%d sleeps ahead the forecast is off by %.2f h and counting on from the last sleep by %.2f h", sleeps, ours, simple)
				}
			}
			t.Logf("began when likely %.0f%%, ended %.0f%%", 100*held/said, 100*woke/said)
			least := 0.78
			if life.changes > 0 {
				least = 0.7 // no record says that a rhythm is about to change
			}
			if held/said < least || woke/said < least {
				t.Errorf("sleep began when it was likely to %.0f%% of the time and ended so %.0f%%; the ranges promise four times in five", 100*held/said, 100*woke/said)
			}
		})
	}
}

// movedBy is how much later the next sleep is forecast once the last one is
// changed, over many made-up lives.
func movedBy(t *testing.T, life life, change func(*domain.SleepSession)) float64 {
	t.Helper()
	var moved []float64
	for seed := range int64(12) {
		nights := life.nights(seed, 80)
		before := nextBegins(t, nights)
		last := nights[len(nights)-1]
		last.Intervals = slices.Clone(last.Intervals)
		change(&last)
		nights[len(nights)-1] = last
		moved = append(moved, nextBegins(t, nights).Sub(before).Hours())
	}
	return median(moved)
}

func nextBegins(t *testing.T, nights []domain.SleepSession) time.Time {
	t.Helper()
	estimate, err := estimateAfter(t, nights)
	if err != nil {
		t.Fatal(err)
	}
	begins := estimate.PredictedSleepWindows[0].Begins
	return begins.Start.UTC.Add(begins.Duration() / 2)
}

func moveSleep(session *domain.SleepSession, start, end time.Duration) {
	interval := &session.Intervals[0].Interval
	interval.Start = domain.MustZonedInstant(interval.Start.UTC.Add(start), interval.Start.ZoneID)
	interval.End = domain.MustZonedInstant(interval.End.UTC.Add(end), interval.End.ZoneID)
}

func TestALateNightMovesAWanderingRhythmMoreThanASteadyOne(t *testing.T) {
	late := func(session *domain.SleepSession) { moveSleep(session, 150*time.Minute, 150*time.Minute) }
	wandering := movedBy(t, life{period: 25.4, walk: 1.2, jitter: 0.3}, late)
	steady := movedBy(t, life{period: 24.6, walk: 0.05, jitter: 0.9}, late)
	if wandering < 1.6 || wandering > 2.8 {
		t.Errorf("a sleep two and a half hours late moves a wandering rhythm's next by %.1f h, want most of it", wandering)
	}
	if steady < 0 || steady > 0.9 {
		t.Errorf("a sleep two and a half hours late moves a steady rhythm's next by %.1f h, want little of it", steady)
	}
}

func TestALongSleepMovesTheNextOne(t *testing.T) {
	wandering := life{period: 25.4, walk: 1.2, jitter: 0.3}
	longer := movedBy(t, wandering, func(session *domain.SleepSession) { moveSleep(session, 0, 2*time.Hour) })
	if longer < 0.5 || longer > 1.3 {
		t.Errorf("after two hours' more sleep the next is forecast %.1f h later, want about one", longer)
	}
	// A record left running all day says little more than one of three hours.
	forgotten := movedBy(t, wandering, func(session *domain.SleepSession) { moveSleep(session, 0, 9*time.Hour) })
	if forgotten > 2 {
		t.Errorf("a sleep recorded nine hours too long moves the next by %.1f h", forgotten)
	}
}

func TestThePaceIsSlowerWhereTheNightHoldsIt(t *testing.T) {
	config := DefaultConfig()
	paces := func(life life) (atNight, byDay float64) {
		var nights, days []float64
		for seed := range int64(8) {
			pace := learnPace(pacedNights(life.nights(seed, 200)))
			from := func(clock float64) float64 {
				at := clock - pace.clock
				begins, _ := pace.startingAt(at).ahead(1, config)
				return begins[0] - at - 24
			}
			nights, days = append(nights, from(23)), append(days, from(11))
		}
		return mean(nights), mean(days)
	}
	night, day := paces(life{period: 25.5, walk: 0.9, jitter: 0.6, hold: 0.9})
	if night > 1.1 || day < 1.9 {
		t.Errorf("sleep held by the night moves %.1f h a day from eleven at night and %.1f h from eleven in the day; it was made to move 0.6 and 2.4", night, day)
	}
	night, day = paces(life{period: 25.5, walk: 0.9, jitter: 0.6})
	if math.Abs(night-day) > 0.4 {
		t.Errorf("sleep the hour has no say in moves %.1f h a day from eleven at night and %.1f h from eleven in the day", night, day)
	}
}

// A treatment that held for two months stops working. Within two weeks the
// forecast goes with the new pace, and it says it is less sure on the way.
func TestAPaceThatChangesIsFollowed(t *testing.T) {
	loose := life{period: 24, walk: 0.15, jitter: 0.5, changes: 60, later: 25.2}
	var next, week []float64
	surer := 0
	for seed := range int64(16) {
		nights := loose.nights(seed, 90)
		before, err := estimateAfter(t, nights[:58])
		if err != nil {
			t.Fatal(err)
		}
		during, err := estimateAfter(t, nights[:66])
		if err != nil {
			t.Fatal(err)
		}
		if during.PredictedSleepWindows[0].Begins.Duration() <= before.PredictedSleepWindows[0].Begins.Duration() {
			surer++
		}
		for recorded := 74; recorded <= 80; recorded++ {
			estimate, err := estimateAfter(t, nights[:recorded])
			if err != nil {
				t.Fatal(err)
			}
			off := func(sleeps int) float64 {
				begins := estimate.PredictedSleepWindows[sleeps-1].Begins
				return begins.Start.UTC.Add(begins.Duration() / 2).Sub(sleepStart(nights[recorded+sleeps-1])).Abs().Hours()
			}
			next, week = append(next, off(1)), append(week, off(7))
		}
	}
	if typical := median(next); typical > 0.8 {
		t.Errorf("two weeks after the pace changed the next sleep is off by %.1f h", typical)
	}
	if typical := median(week); typical > 2 {
		t.Errorf("two weeks after the pace changed the seventh sleep ahead is off by %.1f h", typical)
	}
	if surer > 3 {
		t.Errorf("in %d of 16 lives the range was no wider while the pace was changing", surer)
	}
}

// Home, the planner and a shared page read the windows by their edges, so the
// edges have to meet: a waking time begins when the sleep before it ends, ends
// when the next begins, and no range narrows with distance.
func TestForecastWindowsMeetToTheMinute(t *testing.T) {
	estimate, err := estimateAfter(t, life{period: 25.5, walk: 0.9, jitter: 0.6, hold: 0.9}.nights(3, 90))
	if err != nil {
		t.Fatal(err)
	}
	for index, sleep := range estimate.PredictedSleepWindows {
		waking := estimate.PredictedWakingWindows[index]
		if sleep.Interval.Start != sleep.Begins.Start || sleep.Interval.End != sleep.Ends.End || waking.Interval.Start != sleep.Ends.Start || waking.Interval.End != waking.Ends.End || *waking.Begins != *sleep.Ends {
			t.Errorf("sleep %d does not meet the waking time after it", index+1)
		}
		for _, at := range []domain.ZonedInstant{sleep.Begins.Start, sleep.Begins.End, sleep.Ends.Start, sleep.Ends.End} {
			if !at.UTC.Equal(at.UTC.Truncate(time.Minute)) {
				t.Errorf("sleep %d has a time off the minute: %s", index+1, at.UTC)
			}
		}
		if index == 0 {
			continue
		}
		before := estimate.PredictedSleepWindows[index-1]
		if *estimate.PredictedWakingWindows[index-1].Ends != *sleep.Begins {
			t.Errorf("the waking time before sleep %d does not end when it begins", index+1)
		}
		if sleep.Begins.Duration() < before.Begins.Duration()-time.Minute || sleep.Ends.Duration() < before.Ends.Duration()-time.Minute {
			t.Errorf("sleep %d is forecast more surely than the one before it", index+1)
		}
	}
}

func TestTheForecastSaysHowNearItComes(t *testing.T) {
	reasons := func(life life, recorded int) (domain.ConfidenceLevel, string) {
		estimate, err := estimateAfter(t, life.nights(5, recorded))
		if err != nil {
			t.Fatal(err)
		}
		return estimate.Confidence.Level, strings.Join(estimate.Confidence.Reasons, "; ")
	}
	if level, said := reasons(lives[0], 90); level != domain.ConfidenceHigh || !strings.Contains(said, "90 nights of main sleep are used") || !strings.Contains(said, "sleep has begun within about ") {
		t.Errorf("ninety steady nights: %s, %q", level, said)
	}
	if level, said := reasons(lives[3], 90); level == domain.ConfidenceHigh {
		t.Errorf("ninety wandering nights: %s, %q", level, said)
	}
	if level, said := reasons(lives[0], 9); level == domain.ConfidenceHigh || !strings.Contains(said, "too few nights yet to check the forecast against") {
		t.Errorf("nine nights: %s, %q", level, said)
	}
}
