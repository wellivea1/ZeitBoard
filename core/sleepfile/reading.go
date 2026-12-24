package sleepfile

import (
	"strconv"
	"strings"
	"time"
)

// reading is one way to read a table's lines.
type reading struct {
	order, day    string
	columns       []column
	start, end    field
	zone, napping int
}

// field is where one end of a night is written.
type field struct {
	date  int // -1 when the clock's column holds the date too, or none is given
	clock int
	next  bool // only a time of day: the next one after the start
	long  bool // how long it lasted, instead
}

const (
	blankLine   = "blank"
	unreadStart = "When it began could not be read."
	unreadEnd   = "When it ended could not be read."
)

func fieldOf(id string) (field, bool) {
	name, manner, _ := strings.Cut(id, " ")
	found := field{date: -1, next: manner == "next", long: manner == "long"}
	if date, clock, both := strings.Cut(name, "+"); both {
		first, err := strconv.Atoi(date)
		if err != nil {
			return field{}, false
		}
		found.date, name = first, clock
	}
	clock, err := strconv.Atoi(name)
	found.clock = clock
	return found, err == nil
}

func clockColumn(id string) int {
	found, _ := fieldOf(id)
	return found.clock
}

func sameColumn(one, other string) bool {
	return one != "" && other != "" && clockColumn(one) == clockColumn(other)
}

func (t *Table) reading(choice Choice) (reading, bool) {
	start, startOK := fieldOf(choice.Start)
	end, endOK := fieldOf(choice.End)
	if !startOK || !endOK || start.clock == end.clock {
		return reading{}, false
	}
	found := reading{order: choice.Dates, day: choice.Day, columns: t.columns, start: start, end: end, zone: -1, napping: -1}
	for i, column := range t.columns {
		switch {
		case column.kind == holdsZone && found.zone < 0:
			found.zone = i
		case column.kind == holdsNap && found.napping < 0:
			found.napping = i
		}
	}
	return found, true
}

// night reads one line. Why is a sentence when it cannot be read, or blankLine
// when nobody wrote a sleep there.
func (r reading) night(cells []string) (night Night, why string) {
	if cell(cells, r.start.clock) == "" && cell(cells, r.end.clock) == "" {
		return Night{}, blankLine
	}
	var ok bool
	if r.end.next && r.start.date >= 0 && r.day != dayAsleep {
		night, why = r.byItsEnd(cells)
	} else if night.Start, ok = r.moment(cells, r.start); !ok {
		why = unreadStart
	} else if night.End, ok = r.ending(cells, night.Start); !ok {
		why = unreadEnd
	}
	if why != "" {
		return Night{}, why
	}
	if zone, ok := zoneNamed(cell(cells, r.zone)); ok && night.Start.Offset == nil {
		night.Start.Offset, night.End.Offset = offsetIn(zone, night.Start.Wall), offsetIn(zone, night.End.Wall)
	}
	if night.Start.Offset == nil || night.End.Offset == nil {
		night.Start.Offset, night.End.Offset = nil, nil
	}
	night.Nap = r.isNap(cells, night)
	return night, ""
}

// moment reads one end that has its own date.
func (r reading) moment(cells []string, from field) (Moment, bool) {
	if from.date < 0 {
		return readMoment(cell(cells, from.clock), r.order)
	}
	date, _, dateOK := readDate(cell(cells, from.date), r.order)
	since, rest, clockOK := readClock(cell(cells, from.clock))
	return Moment{Wall: date.Add(since)}, dateOK && clockOK && rest == ""
}

func (r reading) ending(cells []string, start Moment) (Moment, bool) {
	text := cell(cells, r.end.clock)
	switch {
	case r.end.long:
		lasted, ok := readLength(text, r.columns[r.end.clock].unit)
		return Moment{Wall: start.Wall.Add(lasted), Offset: start.Offset}, ok
	case r.end.next:
		since, rest, ok := readClock(text)
		end := start.Wall.Truncate(24 * time.Hour).Add(since)
		if !end.After(start.Wall) {
			end = end.Add(24 * time.Hour)
		}
		return Moment{Wall: end, Offset: start.Offset}, ok && rest == ""
	}
	return r.moment(cells, r.end)
}

// byItsEnd reads a line whose one date is of the day the person woke up, or of
// the one before it: falling asleep is then the last such time before waking.
func (r reading) byItsEnd(cells []string) (Night, string) {
	date, _, ok := readDate(cell(cells, r.start.date), r.order)
	if !ok {
		return Night{}, unreadStart
	}
	if r.day == dayEvening {
		date = date.Add(24 * time.Hour)
	}
	asleep, rest, ok := readClock(cell(cells, r.start.clock))
	if !ok || rest != "" {
		return Night{}, unreadStart
	}
	awake, rest, ok := readClock(cell(cells, r.end.clock))
	if !ok || rest != "" {
		return Night{}, unreadEnd
	}
	start, end := date.Add(asleep), date.Add(awake)
	if !start.Before(end) {
		start = start.Add(-24 * time.Hour)
	}
	return Night{Start: Moment{Wall: start}, End: Moment{Wall: end}}, ""
}

// isNap takes the table's word, and otherwise how long it was.
func (r reading) isNap(cells []string, night Night) bool {
	switch text := strings.ToLower(cell(cells, r.napping)); text {
	case "":
		return night.End.Wall.Sub(night.Start.Wall) < shortSleep
	case "no", "false", "0", "n":
		return false
	case "yes", "true", "1", "y", "x":
		return true
	default:
		return strings.Contains(text, "nap")
	}
}

func offsetIn(zone *time.Location, wall time.Time) *int {
	_, seconds := readings(wall, zone)[0].Zone()
	return &seconds
}
