package main

import (
	"context"
	"sort"
	"strings"
	"time"
	"unicode"

	"non24.app/core/domain"
	"non24.app/core/outlook"
	"non24.app/core/ownerevents"
)

// Time requests and the owner's own day (ADR-0076). Before the owner answers,
// each request is held against the forecast and the calendar, so a promise is
// not made in the middle of likely sleep without a word. Once they accept, the
// agreed time is kept as an event of theirs: it is on the week and on Home, it
// syncs, and the planner works around it.

// RequestSpanDTO is a stretch of time over the one a visitor asked for: a
// predicted sleep, or an event already in the calendar, which has a title.
type RequestSpanDTO struct {
	Title   string `json:"title,omitempty"`
	StartAt string `json:"startAt"`
	EndAt   string `json:"endAt"`
}

// The shortest stretch worth suggesting when a visitor named no length.
const shortestAgreedBlock = 15 * time.Minute

// checkRequests holds every open request against the forecast and the calendar.
func (a *App) checkRequests(ctx context.Context, records []backendVisitorRequestRecord, requests []BackendVisitorRequestDTO) {
	now := a.currentTime().UTC()
	open := make([]int, 0, len(records))
	for i, record := range records {
		if record.Status == "pending" && record.ExpiresAt.After(now) && record.WindowEndAt.After(now) {
			open = append(open, i)
		}
	}
	if len(open) == 0 {
		return
	}
	state, err := a.localEstimate(ctx, now)
	if err != nil {
		state = localEstimateState{}
	}
	awake := []domain.AvailabilityWindow(nil)
	hasForecast := state.Status == "estimated" && planningEvidenceIsCurrent(state, now)
	if hasForecast {
		awake = localPlanningAvailability(state, now)
	}
	store, storeErr := a.requireStore()
	for _, i := range open {
		record, request := records[i], &requests[i]
		start, end := record.WindowStartAt.UTC(), record.WindowEndAt.UTC()
		if start.Before(now) {
			start = now
		}
		var busy []domain.TimeRange
		if storeErr == nil {
			events, eventsErr := store.CalendarEvents(ctx, start, end)
			if eventsErr == nil {
				for _, event := range events {
					if !event.Busy || !event.EndAt.After(event.StartAt) {
						continue
					}
					request.Clashes = append(request.Clashes, spanDTO(event.Title, event.StartAt, event.EndAt))
					busy = append(busy, domain.TimeRange{Start: domain.ZonedInstant{UTC: event.StartAt.UTC()}, End: domain.ZonedInstant{UTC: event.EndAt.UTC()}})
				}
			}
		}
		switch {
		case !hasForecast:
			request.ForecastNote = "There is no forecast just now to check this time against."
		case !start.Before(outlook.ForecastEnd(state.Estimate)):
			request.ForecastNote = "This is further ahead than the forecast reaches, so it cannot be checked against your sleep."
		default:
			request.ForecastNote = ""
			for _, sleep := range state.Estimate.PredictedSleepWindows {
				if sleep.Interval.Start.UTC.Before(end) && sleep.Interval.End.UTC.After(start) {
					request.SleepWindows = append(request.SleepWindows, spanDTO("", sleep.Interval.Start.UTC, sleep.Interval.End.UTC))
				}
			}
			if from, to, ok := clearBlock(start, end, awake, busy, time.Duration(record.DurationMinutes)*time.Minute); ok {
				request.SuggestedStartAt = from.Format(time.RFC3339Nano)
				request.SuggestedEndAt = to.Format(time.RFC3339Nano)
			}
		}
	}
}

func spanDTO(title string, start, end time.Time) RequestSpanDTO {
	return RequestSpanDTO{Title: title, StartAt: start.UTC().Format(time.RFC3339Nano), EndAt: end.UTC().Format(time.RFC3339Nano)}
}

// clearBlock is the first time within [start, end) the owner is likely awake
// and free, on a quarter of an hour where one fits: as long as was asked for,
// or the whole of the stretch when no length was.
func clearBlock(start, end time.Time, awake []domain.AvailabilityWindow, busy []domain.TimeRange, length time.Duration) (time.Time, time.Time, bool) {
	needed := length
	if needed <= 0 {
		needed = shortestAgreedBlock
	}
	sort.Slice(busy, func(i, j int) bool { return busy[i].Start.UTC.Before(busy[j].Start.UTC) })
	for _, window := range awake {
		from, until := later(window.Interval.Start.UTC, start), earlier(window.Interval.End.UTC, end)
		for i := 0; from.Before(until); i++ {
			// The stretch up to the next event, then what is left after it.
			stop, resume := until, until
			if i < len(busy) {
				if !busy[i].End.UTC.After(from) {
					continue
				}
				stop, resume = earlier(until, busy[i].Start.UTC), later(from, busy[i].End.UTC)
			}
			if rounded := from.Add(shortestAgreedBlock - 1).Truncate(shortestAgreedBlock); !rounded.Add(needed).After(stop) {
				from = rounded
			}
			if !from.Add(needed).After(stop) {
				if length > 0 {
					return from, from.Add(length), true
				}
				return from, stop, true
			}
			from = resume
		}
	}
	return time.Time{}, time.Time{}, false
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// keepAgreedTime adds an accepted time to the owner's own events. The event's
// id follows from the request's, so accepting on one computer and reading the
// answer on another make one event, and one the owner deleted stays deleted.
func (a *App) keepAgreedTime(ctx context.Context, proposalID, who string, start, end time.Time) error {
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	now := a.currentTime().UTC()
	record := ownerevents.Record{
		EventID: "event_" + proposalID, Title: agreedTitle(who), StartAt: start.UTC(), EndAt: end.UTC(),
		ZoneID: localZoneID(), Revision: 1, CreatedAt: now, UpdatedAt: now,
	}
	added, err := store.KeepOwnerEvent(ctx, record)
	if err != nil {
		return err
	}
	if added {
		a.wakeDesktopBackground()
	}
	return nil
}

// keepAgreedTimes keeps the times still ahead that were accepted anywhere: on
// another computer, or here when the event could not be written at once.
func (a *App) keepAgreedTimes(ctx context.Context, records []backendVisitorRequestRecord) {
	now := a.currentTime().UTC()
	for _, record := range records {
		if record.Status != "approved" || record.DecidedStartAt == nil || record.DecidedEndAt == nil || !record.DecidedEndAt.After(now) {
			continue
		}
		// It is read again with the next list, so a failure is only a delay.
		_ = a.keepAgreedTime(ctx, record.ProposalID, whoAsked(record.Handle, record.Label), *record.DecidedStartAt, *record.DecidedEndAt)
	}
}

// whoAsked is the visitor's name for themself, or else the owner's name for
// the link they came by.
func whoAsked(handle, label string) string {
	if name := strings.TrimSpace(handle); name != "" {
		return name
	}
	return strings.TrimSpace(label)
}

// agreedTitle names the event. A visitor's name is their own text, so it is
// kept to one line of a title's length.
func agreedTitle(who string) string {
	who = strings.Join(strings.FieldsFunc(who, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }), " ")
	if who == "" {
		return "A time you agreed to"
	}
	const prefix = "Time with "
	if runes := []rune(who); len(runes) > ownerevents.MaxTitleRunes-len(prefix) {
		who = strings.TrimSpace(string(runes[:ownerevents.MaxTitleRunes-len(prefix)]))
	}
	return prefix + who
}
