package medication

import (
	"strings"
	"time"
)

// Where a dose falls beside sleep, in words. The desktop writes them, and the
// server passes on to the assistant only what these can say, so both take them
// from here: a sentence reworded on one side alone was dropped by the other.
const (
	NoWakingBefore      = "No waking recorded before it"
	DuringRecordedSleep = "During recorded sleep"
	NoSleepToCompare    = "No sleep to compare with"
	DuringLikelySleep   = "During likely sleep"

	afterWaking       = " after waking"
	beforeNextSleep   = " before the next sleep"
	beforeLikelySleep = " before likely sleep"
)

// AfterWaking is "4 h 10 min after waking".
func AfterWaking(since time.Duration, format func(time.Duration) string) string {
	return format(since) + afterWaking
}

// BeforeNextSleep is "2 h before the next sleep", one that was recorded.
func BeforeNextSleep(until time.Duration, format func(time.Duration) string) string {
	return format(until) + beforeNextSleep
}

// BeforeLikelySleep is "2 h before likely sleep", one the forecast expects.
func BeforeLikelySleep(until time.Duration, format func(time.Duration) string) string {
	return format(until) + beforeLikelySleep
}

// ValidWakeRelation reports whether text is one of the relations to waking,
// with a length isDuration accepts.
func ValidWakeRelation(text string, isDuration func(string) bool) bool {
	return text == "" || text == NoWakingBefore || text == DuringRecordedSleep || hasLength(text, isDuration, afterWaking)
}

// ValidSleepRelation reports the same of the relations to the sleep after it.
func ValidSleepRelation(text string, isDuration func(string) bool) bool {
	return text == "" || text == NoSleepToCompare || text == DuringRecordedSleep || text == DuringLikelySleep ||
		hasLength(text, isDuration, beforeNextSleep, beforeLikelySleep)
}

func hasLength(text string, isDuration func(string) bool, suffixes ...string) bool {
	for _, suffix := range suffixes {
		if length, found := strings.CutSuffix(text, suffix); found && isDuration(length) {
			return true
		}
	}
	return false
}
