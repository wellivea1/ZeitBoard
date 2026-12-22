package domain

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

// OpenHours is when somewhere can be reached: a clinic, a shop, someone at
// their desk. The hours are its own, on its own clock, and a day that is not
// listed is a day it is closed.
type OpenHours struct {
	ZoneID string    `json:"zone_id"`
	Days   []OpenDay `json:"days"`
}

// OpenDay is when it opens and closes on one weekday.
type OpenDay struct {
	// Day is the weekday it opens, Sunday 0 through Saturday 6. Hours that
	// cross midnight belong to the day they open.
	Day time.Weekday `json:"day"`

	// StartLocal and EndLocal are "HH:MM" on its own clock. A close at or
	// before the opening is on the following day, and equal times mean the
	// whole 24 hours, which is how a service that never closes is expressed.
	StartLocal string `json:"start_local"`
	EndLocal   string `json:"end_local"`
}

var civilClock = regexp.MustCompile(`^(?:[01][0-9]|2[0-3]):[0-5][0-9]$`)

// Validate accepts hours that can be read: a known zone, at least one day, each
// day once, and clock times.
func (h OpenHours) Validate() error {
	if _, err := time.LoadLocation(h.ZoneID); h.ZoneID == "" || err != nil {
		return errors.New("open hours need a time zone this computer knows")
	}
	if len(h.Days) == 0 {
		return errors.New("open hours need at least one day")
	}
	_, err := h.byDay()
	return err
}

type openingClock struct{ start, end time.Time }

func (h OpenHours) byDay() (map[time.Weekday]openingClock, error) {
	open := make(map[time.Weekday]openingClock, len(h.Days))
	for _, day := range h.Days {
		if day.Day < time.Sunday || day.Day > time.Saturday {
			return nil, errors.New("open hours name a day that is not a weekday")
		}
		if _, twice := open[day.Day]; twice {
			return nil, fmt.Errorf("open hours list %s twice", day.Day)
		}
		if !civilClock.MatchString(day.StartLocal) || !civilClock.MatchString(day.EndLocal) {
			return nil, fmt.Errorf("open hours for %s need clock times like 09:00", day.Day)
		}
		start, _ := time.Parse("15:04", day.StartLocal)
		end, _ := time.Parse("15:04", day.EndLocal)
		open[day.Day] = openingClock{start, end}
	}
	return open, nil
}

// Between gives the stretches it is open from one moment to another, in order
// and clipped to them.
func (h OpenHours) Between(from, to time.Time) ([]TimeRange, error) {
	location, err := time.LoadLocation(h.ZoneID)
	if err != nil {
		return nil, fmt.Errorf("open hours zone %q: %w", h.ZoneID, err)
	}
	open, err := h.byDay()
	if err != nil {
		return nil, err
	}
	stretches := make([]TimeRange, 0, 4)
	// A civil day early: hours that cross midnight belong to the day they
	// opened, so one that opened last night and is still open would otherwise
	// be missed.
	first, last := from.In(location), to.In(location)
	for offset := -1; ; offset++ {
		day := time.Date(first.Year(), first.Month(), first.Day()+offset, 0, 0, 0, 0, location)
		if day.After(last) {
			return stretches, nil
		}
		hours, isOpen := open[day.Weekday()]
		if !isOpen {
			continue
		}
		// Built on the civil date, so a clock change moves the opening with
		// the clock on the wall, as the place itself does.
		at := func(clock time.Time, days int) time.Time {
			return time.Date(day.Year(), day.Month(), day.Day()+days, clock.Hour(), clock.Minute(), 0, 0, location).UTC()
		}
		opens, closes := at(hours.start, 0), at(hours.end, 0)
		if !hours.end.After(hours.start) {
			closes = at(hours.end, 1)
		}
		if opens.Before(from) {
			opens = from.UTC()
		}
		if closes.After(to) {
			closes = to.UTC()
		}
		if !closes.After(opens) {
			continue
		}
		start, startErr := NewZonedInstant(opens, h.ZoneID)
		end, endErr := NewZonedInstant(closes, h.ZoneID)
		if startErr != nil || endErr != nil {
			continue
		}
		stretches = append(stretches, TimeRange{Start: start, End: end})
	}
}
