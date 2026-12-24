package sleepfile

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// How people write dates, times and lengths in a table.

var (
	weekday   = regexp.MustCompile(`(?i)^(?:mon|tue|wed|thu|fri|sat|sun)[a-z]*\.?,?\s+`)
	yearFirst = regexp.MustCompile(`^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})(?:\D|$)`)
	numbers   = regexp.MustCompile(`^(\d{1,2})([-/.])\s?(\d{1,2})[-/.]\s?(\d{4}|\d{2})(?:\D|$)`)
	dayNamed  = regexp.MustCompile(`(?i)^(\d{1,2})(?:st|nd|rd|th)?\.?[-\s]+([a-z]{3,9})\.?,?[-\s]+(\d{4}|\d{2})(?:\D|$)`)
	monthName = regexp.MustCompile(`(?i)^([a-z]{3,9})\.?\s+(\d{1,2})(?:st|nd|rd|th)?,?\s+(\d{4})(?:\D|$)`)

	halfDay = regexp.MustCompile(`(?i)^(\d{1,2})(?:[:.](\d{2}))?(?::(\d{2}))?\s*([ap])\.?\s?m\b\.?`)
	fullDay = regexp.MustCompile(`(?i)^(\d{1,2})[:h](\d{2})(?::(\d{2})(?:[.,]\d+)?)?(?:\D|$)`)
	offset  = regexp.MustCompile(`^(?:Z|UTC|GMT|[+-]\d{2}:?\d{2})$`)

	bareNumber = regexp.MustCompile(`^\d+(?:[.,]\d+)?$`)
	spelled    = regexp.MustCompile(`(?i)^(?:(\d+)\s*h(?:ou)?(?:rs?)?\.?)?\s*(?:(\d+)\s*m(?:in)?(?:ute)?s?\.?)?$`)
	clockLong  = regexp.MustCompile(`^(\d{1,2}):(\d{2})(?::\d{2})?$`)
)

// numericDate gives the first two numbers of a date written as 3/5/2026, whose
// order nothing says.
func numericDate(text string) (first, second int, open bool) {
	found := numbers.FindStringSubmatch(weekday.ReplaceAllString(text, ""))
	if found == nil {
		return 0, 0, false
	}
	first, _ = strconv.Atoi(found[1])
	second, _ = strconv.Atoi(found[3])
	return first, second, true
}

// readDate reads a date at the front of a text, and gives what follows it.
func readDate(text, order string) (date time.Time, rest string, ok bool) {
	text = weekday.ReplaceAllString(strings.TrimSpace(text), "")
	number := func(s string) int { n, _ := strconv.Atoi(s); return n }
	year := func(s string) int {
		if len(s) == 2 {
			return 2000 + number(s)
		}
		return number(s)
	}
	var y, m, d int
	var whole string
	if found := yearFirst.FindStringSubmatch(text); found != nil {
		y, m, d, whole = number(found[1]), number(found[2]), number(found[3]), found[0]
	} else if found := numbers.FindStringSubmatch(text); found != nil {
		y, m, d, whole = year(found[4]), number(found[1]), number(found[3]), found[0]
		if order == dayFirst {
			m, d = d, m
		}
	} else if found := dayNamed.FindStringSubmatch(text); found != nil {
		y, m, d, whole = year(found[3]), monthNumber(found[2]), number(found[1]), found[0]
	} else if found := monthName.FindStringSubmatch(text); found != nil {
		y, m, d, whole = number(found[3]), monthNumber(found[1]), number(found[2]), found[0]
	} else {
		return time.Time{}, "", false
	}
	date = time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if m < 1 || m > 12 || date.Day() != d || y < 1950 || y > 2200 {
		return time.Time{}, "", false
	}
	// The pattern took one character more, to be sure that the year had ended.
	if last := whole[len(whole)-1]; last < '0' || last > '9' {
		whole = whole[:len(whole)-1]
	}
	return date, text[len(whole):], true
}

func monthNumber(name string) int {
	name = strings.ToLower(name)
	for month := time.January; month <= time.December; month++ {
		full := strings.ToLower(month.String())
		if name == full || name == full[:3] || name == "sept" && month == time.September {
			return int(month)
		}
	}
	return 0
}

// readClock reads a time of day at the front of a text, and gives what follows.
func readClock(text string) (since time.Duration, rest string, ok bool) {
	text = strings.TrimSpace(text)
	found, half := halfDay.FindStringSubmatch(text), true
	if found == nil {
		found, half = fullDay.FindStringSubmatch(text), false
	}
	if found == nil {
		return 0, "", false
	}
	hour, _ := strconv.Atoi(found[1])
	minute, _ := strconv.Atoi("0" + found[2])
	second, _ := strconv.Atoi("0" + found[3])
	whole := found[0]
	if half {
		if hour < 1 || hour > 12 {
			return 0, "", false
		}
		hour %= 12
		if strings.EqualFold(found[4], "p") {
			hour += 12
		}
	} else if last := whole[len(whole)-1]; last < '0' || last > '9' {
		whole = whole[:len(whole)-1]
	}
	if hour > 23 || minute > 59 || second > 59 {
		return 0, "", false
	}
	since = time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute + time.Duration(second)*time.Second
	return since, strings.TrimSpace(text[len(whole):]), true
}

func isClock(text string) bool {
	_, rest, ok := readClock(text)
	return ok && rest == ""
}

func isDate(text, order string) bool {
	_, rest, ok := readDate(text, order)
	return ok && strings.TrimSpace(rest) == ""
}

// readMoment reads a date and a time in one cell, and a zone if it has one.
func readMoment(text, order string) (Moment, bool) {
	date, rest, ok := readDate(text, order)
	if !ok {
		return Moment{}, false
	}
	since, rest, ok := readClock(strings.TrimLeft(rest, " ,T\t"))
	if !ok || rest != "" && !offset.MatchString(rest) {
		return Moment{}, false
	}
	moment := Moment{Wall: date.Add(since)}
	if rest != "" {
		seconds := 0
		if rest != "GMT" {
			seconds, _ = offsetSeconds(rest)
		}
		moment.Offset = &seconds
	}
	return moment, true
}

// readLength reads how long something lasted: "7:45", "7h 45m", or a number of
// hours or minutes, as the column's name says.
func readLength(text string, unit time.Duration) (time.Duration, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, false
	}
	if bareNumber.MatchString(text) {
		value, err := strconv.ParseFloat(strings.Replace(text, ",", ".", 1), 64)
		if err != nil {
			return 0, false
		}
		if unit == 0 {
			unit = time.Hour
			if value > 24 {
				unit = time.Minute
			}
		}
		return time.Duration(value * float64(unit)).Round(time.Minute), true
	}
	if found := clockLong.FindStringSubmatch(text); found != nil {
		hours, _ := strconv.Atoi(found[1])
		minutes, _ := strconv.Atoi(found[2])
		return time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute, minutes < 60
	}
	if found := spelled.FindStringSubmatch(text); found != nil && found[1]+found[2] != "" {
		hours, _ := strconv.Atoi("0" + found[1])
		minutes, _ := strconv.Atoi("0" + found[2])
		return time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute, true
	}
	return 0, false
}

// kind is what a column holds.
type kind int

const (
	holdsOther kind = iota
	holdsMoment
	holdsDate
	holdsTime
	holdsLength
	holdsZone
	holdsNap
)

type column struct {
	kind kind
	unit time.Duration // of a length written as a bare number, when known
}

var (
	lengthWords = []string{"duration", "length", "hours", "hrs", "minutes", "mins", "total", "slept", "long"}
	startWords  = []string{"start", "asleep", "fell", "begin", "began", "onset", "from", "bed", "sleep"}
	endWords    = []string{"end", "woke", "wake", "awake", "up", "finish", "stop", "to", "rise", "rose", "out"}
	napWords    = []string{"nap", "kind", "type", "classification", "class", "category"}
)

// hasWord finds a word in a column's name, also at the front of a longer one:
// "Bedtime", "Wake-up", "sleep_start".
func hasWord(name, word string) bool {
	for _, part := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r < 'a' || r > 'z' }) {
		if part == word || len(word) > 2 && strings.HasPrefix(part, word) {
			return true
		}
	}
	return false
}

func hasAnyWord(name string, words []string) bool {
	for _, word := range words {
		if hasWord(name, word) {
			return true
		}
	}
	return false
}

// describeColumn looks at what most of a column's cells are.
func describeColumn(name string, rows []tableRow, index int) column {
	filled, midnights, naps := 0, 0, 0
	counts := map[kind]int{}
	for _, row := range rows {
		text := cell(row.cells, index)
		if text == "" {
			continue
		}
		if filled++; filled > 200 {
			break
		}
		if strings.Contains(strings.ToLower(text), "nap") {
			naps++
		}
		counts[cellKind(text)]++
		if moment, ok := anyMoment(text); ok && moment.Wall.Equal(moment.Wall.Truncate(24*time.Hour)) {
			midnights++
		}
	}
	filled = min(filled, 200)
	most := func(of ...kind) bool {
		count := 0
		for _, one := range of {
			count += counts[one]
		}
		return filled > 0 && count*5 >= filled*3
	}
	switch {
	case hasAnyWord(name, napWords) && (naps > 0 || hasWord(name, "nap")):
		return column{kind: holdsNap}
	case most(holdsMoment) && midnights == counts[holdsMoment] && filled > 1:
		return column{kind: holdsDate} // A spreadsheet's date, with a time nobody entered.
	case most(holdsMoment):
		return column{kind: holdsMoment}
	case most(holdsDate):
		return column{kind: holdsDate}
	case most(holdsZone):
		return column{kind: holdsZone}
	case hasAnyWord(name, lengthWords) && most(holdsTime, holdsLength):
		return column{kind: holdsLength, unit: lengthUnit(name)}
	case most(holdsTime):
		return column{kind: holdsTime}
	}
	return column{}
}

func lengthUnit(name string) time.Duration {
	switch {
	case hasWord(name, "minutes") || hasWord(name, "mins") || hasWord(name, "min"):
		return time.Minute
	case hasWord(name, "hours") || hasWord(name, "hrs") || hasWord(name, "hour"):
		return time.Hour
	}
	return 0
}

func anyMoment(text string) (Moment, bool) {
	if moment, ok := readMoment(text, monthFirst); ok {
		return moment, true
	}
	return readMoment(text, dayFirst)
}

func cellKind(text string) kind {
	if _, ok := anyMoment(text); ok {
		return holdsMoment
	}
	if isDate(text, monthFirst) || isDate(text, dayFirst) {
		return holdsDate
	}
	if isClock(text) {
		return holdsTime
	}
	if _, ok := readLength(text, 0); ok {
		return holdsLength
	}
	if _, ok := zoneNamed(text); ok {
		return holdsZone
	}
	return holdsOther
}

// zoneNamed reads a time zone's name, such as "Europe/Prague".
func zoneNamed(text string) (*time.Location, bool) {
	if !strings.Contains(text, "/") && text != "UTC" {
		return nil, false
	}
	zone, err := time.LoadLocation(text)
	return zone, err == nil
}
