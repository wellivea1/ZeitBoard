package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"non24.app/core/domain"
	"non24.app/core/estimation"
	"non24.app/core/outlook"
)

// Plan › Weeks ahead (ADR-0079): which days, over the next six weeks, someone
// with a drifting rhythm is likely to be awake while a place is open. A clinic
// offers Tuesday the 13th, and that can only be answered by carrying the rhythm
// forward, which nobody can do in their head.

const (
	weeksAheadDays   = 42
	weeksAheadCycles = 45
	// Less likely waking time than this in the hours asked about is not worth
	// planning on.
	weeksAheadLeast = time.Hour
)

type WeeksAheadInput struct {
	// HoursID names the person or place whose hours to fit; empty is any
	// time of day.
	HoursID string `json:"hoursId"`
}

type WeeksAheadDTO struct {
	// Status is "available", or "unavailable" with the message that says why.
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
	// Choices are whose hours can be fitted, and HoursID the one in use.
	Choices []WeeksAheadHoursDTO `json:"choices"`
	HoursID string               `json:"hoursId"`
	// Summary is the answer in a sentence or two, Reach how far the forecast
	// goes and why it stops, and Basis what the ranges rest on.
	Summary string              `json:"summary,omitempty"`
	Reach   string              `json:"reach,omitempty"`
	Basis   string              `json:"basis,omitempty"`
	Days    []WeeksAheadDayDTO  `json:"days"`
	Booked  []WeeksAheadBookDTO `json:"booked"`
}

type WeeksAheadHoursDTO struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Words string `json:"words"`
}

// WeeksAheadDayDTO is one civil day: its sleep and its open hours as places on
// a clock of 24 hours, and what it comes to.
type WeeksAheadDayDTO struct {
	CivilDate string `json:"civilDate"`
	Weekday   int    `json:"weekday"`
	// Bands are the stretches that are not likely waking time.
	Bands []WeeksAheadBandDTO `json:"bands"`
	Open  []WeeksAheadSpanDTO `json:"open"`
	// Fit is what the hours asked about come to: "awake" when at least half of
	// them are likely waking time, "part" when an hour or more is, "unsure" or
	// "asleep" when less is, and "closed". AwakeLabel is the longest likely
	// waking stretch in them.
	Fit        string              `json:"fit"`
	AwakeLabel string              `json:"awakeLabel,omitempty"`
	Events     []WeeksAheadSpanDTO `json:"events"`
}

type WeeksAheadSpanDTO struct {
	FromHour float64 `json:"fromHour"`
	ToHour   float64 `json:"toHour"`
	Title    string  `json:"title,omitempty"`
}

type WeeksAheadBandDTO struct {
	FromHour float64 `json:"fromHour"`
	ToHour   float64 `json:"toHour"`
	// Kind is "asleep", or "uncertain" where it could go either way.
	Kind string `json:"kind"`
}

// WeeksAheadBookDTO is something already in the calendar, and how it sits.
type WeeksAheadBookDTO struct {
	Title   string `json:"title"`
	StartAt string `json:"startAt"`
	EndAt   string `json:"endAt"`
	Fit     string `json:"fit"`
}

func (a *App) GetWeeksAhead(input WeeksAheadInput) (WeeksAheadDTO, error) {
	ctx := a.applicationContext()
	now := a.currentTime().UTC().Truncate(time.Minute)
	view := WeeksAheadDTO{Status: "unavailable", Choices: []WeeksAheadHoursDTO{}, Days: []WeeksAheadDayDTO{}, Booked: []WeeksAheadBookDTO{}}
	hours := a.weeksAheadHours(input.HoursID, &view)
	state, err := a.localEstimate(ctx, now)
	if err != nil {
		return WeeksAheadDTO{}, err
	}
	if state.Status != "estimated" {
		view.Message = nightsNeeded
		if state.Refusal != nil {
			view.Message = state.Refusal.Message
		}
		return view, nil
	}
	if !planningEvidenceIsCurrent(state, now) {
		view.Message = "Your newest sleep record is too old to look ahead from. Record your latest sleep, and the weeks ahead return."
		return view, nil
	}
	estimate, basis, err := (estimation.RobustEstimator{}).EstimateAhead(ctx, state.Sessions, now, weeksAheadCycles)
	if err != nil {
		view.Message = "The weeks ahead could not be worked out from your records."
		return view, nil
	}
	view.Status = "available"
	if err := a.fillWeeksAhead(ctx, &view, estimate, state, hours, now); err != nil {
		return WeeksAheadDTO{}, err
	}
	view.Summary = weeksAheadSummary(view, estimate.ObservedDriftPerCycle)
	view.Reach, view.Basis = weeksAheadReach(view, estimate, basis)
	return view, nil
}

// weeksAheadHours are the hours asked about, or nil for any time of day. With
// nobody chosen yet it is the first person on the list.
func (a *App) weeksAheadHours(id string, view *WeeksAheadDTO) *domain.OpenHours {
	contacts := a.currentReachingHours().Contacts
	var chosen *ReachingContactDTO
	for index := range contacts {
		contact := &contacts[index]
		if len(contact.Hours) == 0 {
			continue
		}
		view.Choices = append(view.Choices, WeeksAheadHoursDTO{ID: contact.ID, Name: contact.Label, Words: openHoursPhrase(contact.Hours, contact.ZoneID)})
		if contact.ID == id || (id == "" && chosen == nil) {
			chosen = contact
		}
	}
	if chosen == nil || id == "any" {
		view.HoursID = "any"
		return nil
	}
	view.HoursID = chosen.ID
	return &domain.OpenHours{ZoneID: chosen.ZoneID, Days: openDays(chosen.Hours)}
}

// weeksAheadSpan is today, and where the forecast stops: past its last sleep
// nothing is known, and nothing drawn there would read as waking time.
func weeksAheadSpan(estimate domain.PhaseEstimate, now time.Time) (today, end time.Time) {
	location := locationOrUTC(estimate.AsOf.ZoneID)
	local := now.In(location)
	today = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
	end = estimate.PredictedSleepWindows[len(estimate.PredictedSleepWindows)-1].Interval.Start.UTC
	if limit := today.AddDate(0, 0, weeksAheadDays).UTC(); end.After(limit) {
		end = limit
	}
	return today, end
}

// daysAhead lays the forecast on civil days, from today to the last day it says
// anything about, with the hours asked about, or nil for any time of day.
func (a *App) daysAhead(ctx context.Context, estimate domain.PhaseEstimate, state localEstimateState, hours *domain.OpenHours, now time.Time) ([]WeeksAheadDayDTO, error) {
	today, end := weeksAheadSpan(estimate, now)
	segments := outlook.Timeline(estimate, recordedAfter(state.Sessions, now), now, end)
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	events, err := store.CalendarEvents(ctx, now, end)
	if err != nil {
		return nil, err
	}
	var days []WeeksAheadDayDTO
	for offset := 0; ; offset++ {
		from, to := today.AddDate(0, 0, offset), today.AddDate(0, 0, offset+1)
		if to.UTC().After(end) {
			break // A day it only half reaches is left out.
		}
		open := []domain.TimeRange{{Start: domain.ZonedInstant{UTC: from.UTC()}, End: domain.ZonedInstant{UTC: to.UTC()}}}
		if hours != nil {
			if open, err = hours.Between(from.UTC(), to.UTC()); err != nil {
				return nil, err
			}
		}
		day := weeksAheadDay(from, segments, open, hours == nil, now)
		for _, event := range events {
			if event.EndAt.After(from) && event.StartAt.Before(to) && !event.AllDay {
				day.Events = append(day.Events, hourSpan(from, to, event.StartAt, event.EndAt, event.Title))
			}
		}
		days = append(days, day)
	}
	return days, nil
}

// fillWeeksAhead adds the days, and what is already in the calendar past the
// first week.
func (a *App) fillWeeksAhead(ctx context.Context, view *WeeksAheadDTO, estimate domain.PhaseEstimate, state localEstimateState, hours *domain.OpenHours, now time.Time) error {
	days, err := a.daysAhead(ctx, estimate, state, hours, now)
	if err != nil {
		return err
	}
	view.Days = append(view.Days, days...)
	today, end := weeksAheadSpan(estimate, now)
	segments := outlook.Timeline(estimate, recordedAfter(state.Sessions, now), now, end)
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	events, err := store.CalendarEvents(ctx, now, end)
	if err != nil {
		return err
	}
	for _, event := range events {
		// The first week is Home's and the Week's to show.
		if event.AllDay || !event.Busy || event.StartAt.Before(today.AddDate(0, 0, 7)) {
			continue
		}
		fit := fitOf(segments, []domain.TimeRange{{Start: domain.ZonedInstant{UTC: event.StartAt.UTC()}, End: domain.ZonedInstant{UTC: event.EndAt.UTC()}}})
		view.Booked = append(view.Booked, WeeksAheadBookDTO{
			Title: event.Title, StartAt: event.StartAt.UTC().Format(time.RFC3339), EndAt: event.EndAt.UTC().Format(time.RFC3339), Fit: fit.kindFor(event.EndAt.Sub(event.StartAt)),
		})
	}
	return nil
}

// recordedAfter is recorded sleep that has not ended by now.
func recordedAfter(sessions []domain.SleepSession, now time.Time) []domain.TimeRange {
	var recorded []domain.TimeRange
	for _, session := range sessions {
		if session.Suppressed {
			continue
		}
		for _, interval := range session.Intervals {
			if interval.Interval.End.UTC.After(now) {
				recorded = append(recorded, interval.Interval)
			}
		}
	}
	return recorded
}

func weeksAheadDay(from time.Time, segments []outlook.Segment, open []domain.TimeRange, anyTime bool, now time.Time) WeeksAheadDayDTO {
	to := from.AddDate(0, 0, 1)
	day := WeeksAheadDayDTO{
		CivilDate: from.Format(time.DateOnly), Weekday: int(from.Weekday()),
		Bands: []WeeksAheadBandDTO{}, Open: []WeeksAheadSpanDTO{}, Events: []WeeksAheadSpanDTO{},
	}
	for _, segment := range segments {
		if segment.Presence == outlook.PresenceAwake || !segment.Interval.End.UTC.After(from) || !segment.Interval.Start.UTC.Before(to) {
			continue
		}
		kind := "uncertain"
		if segment.Presence == outlook.PresenceAsleep {
			kind = "asleep"
		}
		span := hourSpan(from, to, segment.Interval.Start.UTC, segment.Interval.End.UTC, "")
		day.Bands = append(day.Bands, WeeksAheadBandDTO{FromHour: span.FromHour, ToHour: span.ToHour, Kind: kind})
	}
	if !anyTime {
		for _, stretch := range open {
			day.Open = append(day.Open, hourSpan(from, to, stretch.Start.UTC, stretch.End.UTC, ""))
		}
	}
	// What is left of today is what counts today.
	ahead := make([]domain.TimeRange, 0, len(open))
	for _, stretch := range open {
		if stretch.Start.UTC.Before(now) {
			stretch.Start = domain.ZonedInstant{UTC: now}
		}
		if stretch.End.UTC.After(stretch.Start.UTC) {
			ahead = append(ahead, stretch)
		}
	}
	if len(ahead) == 0 {
		day.Fit = "closed"
		return day
	}
	fit := fitOf(segments, ahead)
	day.Fit = fit.kindFor(weeksAheadLeast)
	if day.Fit == "awake" {
		if !anyTime && 2*fit.awake < fit.all {
			day.Fit = "part"
		}
		start, end := roundedInside(fit.longest, from.Location())
		switch {
		case start.Equal(from) && end.Equal(to):
			day.AwakeLabel = "All day"
		case !end.After(start): // a few minutes of today are no time to offer
			day.Fit = "closed"
		default:
			day.AwakeLabel = displayClock().Time(start) + " – " + displayClock().Time(end)
		}
	}
	return day
}

// hourSpan places a stretch on a civil day's clock, clipped to it. The clock is
// the wall's, so a day of 23 or 25 hours still runs from midnight to midnight.
func hourSpan(from, to, start, end time.Time, title string) WeeksAheadSpanDTO {
	hour := func(value time.Time) float64 {
		if !value.After(from) {
			return 0
		}
		if !value.Before(to) {
			return 24
		}
		local := value.In(from.Location())
		return float64(local.Hour()) + float64(local.Minute())/60
	}
	return WeeksAheadSpanDTO{FromHour: hour(start), ToHour: hour(end), Title: title}
}

// fit is how a set of hours sits on the forecast.
type fit struct {
	awake, asleep, all time.Duration
	longest            domain.TimeRange
}

func fitOf(segments []outlook.Segment, hours []domain.TimeRange) fit {
	var result fit
	for _, stretch := range hours {
		result.all += stretch.End.UTC.Sub(stretch.Start.UTC)
		for _, segment := range segments {
			start, end := later(segment.Interval.Start.UTC, stretch.Start.UTC), earlier(segment.Interval.End.UTC, stretch.End.UTC)
			if !end.After(start) {
				continue
			}
			switch length := end.Sub(start); segment.Presence {
			case outlook.PresenceAwake:
				result.awake += length
				if length > result.longest.Duration() {
					result.longest = domain.TimeRange{Start: domain.ZonedInstant{UTC: start}, End: domain.ZonedInstant{UTC: end}}
				}
			case outlook.PresenceAsleep:
				result.asleep += length
			}
		}
	}
	return result
}

// kindFor names the fit for something that takes so long: awake when a likely
// waking stretch holds it, asleep when most of the hours are likely sleep, and
// unsure in between. Hours shorter than that, as the end of today's can be, are
// judged whole.
func (f fit) kindFor(needed time.Duration) string {
	switch {
	case f.all > 0 && f.longest.Duration() >= min(needed, f.all):
		return "awake"
	case 2*f.asleep >= f.all:
		return "asleep"
	default:
		return "unsure"
	}
}

// roundedInside is a stretch narrowed to quarter hours, so a label does not
// give a forecast to the minute.
func roundedInside(stretch domain.TimeRange, location *time.Location) (time.Time, time.Time) {
	const step = 15 * time.Minute
	start, end := stretch.Start.UTC.In(location), stretch.End.UTC.In(location)
	if over := time.Duration(start.Minute()%15)*time.Minute + time.Duration(start.Second())*time.Second; over > 0 {
		start = start.Add(step - over)
	}
	end = end.Add(-time.Duration(end.Minute()%15)*time.Minute - time.Duration(end.Second())*time.Second)
	return start, end
}

// weeksAheadSummary is the answer: the runs of days that fit, or for any time of
// day, how the waking hours move.
func weeksAheadSummary(view WeeksAheadDTO, drift time.Duration) string {
	open := ""
	for _, choice := range view.Choices {
		if choice.ID == view.HoursID {
			open = choice.Words
		}
	}
	if open == "" {
		minutes := int(drift.Round(5 * time.Minute).Minutes())
		switch {
		case minutes == 0:
			return "Your likely waking hours stay at about the same time each day."
		case minutes < 0:
			return fmt.Sprintf("Your likely waking hours move about %d minutes earlier each day.", -minutes)
		default:
			return fmt.Sprintf("Your likely waking hours move about %d minutes later each day.", minutes)
		}
	}
	runs := goodRuns(view.Days)
	if len(runs) == 0 {
		return "On none of these days are you likely to be awake for most of the time they are open (" + open + ")."
	}
	phrases := make([]string, 0, len(runs))
	for _, run := range runs[:min(len(runs), 3)] {
		if run[0] == run[1] {
			phrases = append(phrases, "on "+civilDayWords(run[0]))
			continue
		}
		phrases = append(phrases, "from "+civilDayWords(run[0])+" to "+civilDayWords(run[1]))
	}
	return "You are likely to be awake for most of the time they are open (" + open + ") " + strings.Join(phrases, ", and again ") + "."
}

// goodRuns are the first and last days of each run that fits.
func goodRuns(days []WeeksAheadDayDTO) [][2]string {
	var runs [][2]string
	running := false
	for _, day := range days {
		switch day.Fit {
		case "awake":
			if !running {
				runs = append(runs, [2]string{day.CivilDate, day.CivilDate})
				running = true
			}
			runs[len(runs)-1][1] = day.CivilDate
		case "closed":
			// A weekend does not end a good stretch of weekdays.
		default:
			running = false
		}
	}
	return runs
}

// weeksAheadReach says how far the forecast goes and what its ranges rest on.
func weeksAheadReach(view WeeksAheadDTO, estimate domain.PhaseEstimate, basis estimation.AheadBasis) (reach, rests string) {
	if len(view.Days) < weeksAheadDays && len(view.Days) > 0 {
		reach = "Past " + civilDayWords(view.Days[len(view.Days)-1].CivilDate) + " the forecast cannot say which hours you will be awake."
	}
	if basis.MeasuredCycles < 2 {
		return reach, "There are too few of your nights yet to check the forecast against, so the ranges are cautious. They narrow as you record more."
	}
	either := basis.Either[basis.MeasuredCycles-1]
	days := int(time.Duration(basis.MeasuredCycles) * estimate.ObservedCycleLength / (24 * time.Hour))
	rests = fmt.Sprintf("Checked against your own nights: forecasts made %d days ahead were within about %s, %s.", days, hoursInWords(either), basis.Held)
	if basis.MeasuredCycles < len(basis.Either) {
		rests += " Past that the ranges are cautious, and narrow as you record more."
	}
	return reach, rests
}

// hoursInWords is a time to the nearest hour.
func hoursInWords(span time.Duration) string {
	if hours := int(span.Round(time.Hour) / time.Hour); hours > 1 {
		return fmt.Sprintf("%d hours", hours)
	}
	return "an hour"
}

// civilDayWords is a civil date as "Thu, Jan 8".
func civilDayWords(civilDate string) string {
	day, err := time.Parse(time.DateOnly, civilDate)
	if err != nil {
		return civilDate
	}
	return day.Format("Mon, Jan 2")
}
