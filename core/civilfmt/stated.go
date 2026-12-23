package civilfmt

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Reading clock times back out of a sentence, as "from 8 to 9:30 PM", "5–7 AM",
// "20:00" or "noon" give them.

const day = 24 * 60

// Stated is a clock time as a text gives it, in minutes past midnight. The first
// of "5–7 AM" leaves its half of the day unsaid, so it may be either.
type Stated struct {
	Text    string
	minutes []int
	// until is the end of the range it begins, when it begins one.
	until []int
}

// Near reports whether it may be a minute of the day, or no more than within
// minutes from it.
func (s Stated) Near(minute, within int) bool {
	return slices.ContainsFunc(s.minutes, func(candidate int) bool {
		apart := (candidate - minute + day) % day
		return min(apart, day-apart) <= within
	})
}

// Lasts reports whether it begins a range just so many minutes long.
func (s Stated) Lasts(minutes int) bool {
	return slices.ContainsFunc(s.minutes, func(from int) bool {
		return slices.ContainsFunc(s.until, func(to int) bool { return (to-from+day)%day == minutes })
	})
}

// Minutes are what it may be, in minutes past midnight.
func (s Stated) Minutes() []int { return slices.Clone(s.minutes) }

var (
	statedRange = regexp.MustCompile(`(?i)\b(\d{1,2})(?::(\d{2}))?\s*(?:([ap])\.?\s?m\.?\s*)?(?:–|—|-|to|and|until|till|y|bis|und)\s*(?:about |around )?(\d{1,2})(?::(\d{2}))?\s*([ap])\.?\s?m\b`)
	statedHalf  = regexp.MustCompile(`(?i)\b(\d{1,2})(?::(\d{2}))?\s*([ap])\.?\s?m\b`)
	statedFull  = regexp.MustCompile(`\b([01]?\d|2[0-3]):([0-5]\d)\b`)
	statedName  = regexp.MustCompile(`(?i)\b(noon|midday|midnight)\b`)
)

// StatedTimes are the clock times in a text.
func StatedTimes(text string) []Stated {
	var found []Stated
	rest := statedRange.ReplaceAllStringFunc(text, func(match string) string {
		part := statedRange.FindStringSubmatch(match)
		first := []int{halfDay(part[1], part[2], part[3])}
		if part[3] == "" {
			first = []int{halfDay(part[1], part[2], "a"), halfDay(part[1], part[2], "p")}
		}
		last := []int{halfDay(part[4], part[5], part[6])}
		found = append(found,
			Stated{Text: written(part[1], part[2], part[3]), minutes: first, until: last},
			Stated{Text: written(part[4], part[5], part[6]), minutes: last})
		return " "
	})
	rest = statedHalf.ReplaceAllStringFunc(rest, func(match string) string {
		part := statedHalf.FindStringSubmatch(match)
		found = append(found, Stated{Text: match, minutes: []int{halfDay(part[1], part[2], part[3])}})
		return " "
	})
	for _, part := range statedFull.FindAllStringSubmatch(rest, -1) {
		hour, _ := strconv.Atoi(part[1])
		minute, _ := strconv.Atoi(part[2])
		candidates := []int{hour*60 + minute}
		if hour <= 12 {
			candidates = append(candidates, halfDay(part[1], part[2], "a"), halfDay(part[1], part[2], "p"))
		}
		found = append(found, Stated{Text: part[0], minutes: candidates})
	}
	for _, name := range statedName.FindAllString(rest, -1) {
		minute := 12 * 60
		if strings.EqualFold(name, "midnight") {
			minute = 0
		}
		found = append(found, Stated{Text: name, minutes: []int{minute}})
	}
	return found
}

// halfDay is a time on the twelve-hour clock, in minutes past midnight.
func halfDay(hour, minute, half string) int {
	hours, _ := strconv.Atoi(hour)
	minutes, _ := strconv.Atoi(minute)
	minutes += hours % 12 * 60
	if strings.EqualFold(half, "p") {
		minutes += 12 * 60
	}
	return minutes
}

func written(hour, minute, half string) string {
	if minute != "" {
		hour += ":" + minute
	}
	if half != "" {
		hour += " " + strings.ToUpper(half) + "M"
	}
	return hour
}
