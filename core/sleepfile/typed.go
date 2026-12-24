package sleepfile

import (
	"fmt"
	"time"
)

// TypedNight is a night copied from paper: the day someone fell asleep, as
// "2026-03-05", and the times of falling asleep and waking, as "23:40".
type TypedNight struct {
	Date, Asleep, Awake string
}

// FromTyped reads nights that were typed in, as it would a table of them.
func FromTyped(nights []TypedNight) File {
	read := File{Name: "Typed in", Layout: LayoutTyped}
	for i, typed := range nights {
		where := fmt.Sprintf("line %d", i+1)
		date, dateErr := time.Parse(time.DateOnly, typed.Date)
		asleep, asleepErr := time.Parse("15:04", typed.Asleep)
		awake, awakeErr := time.Parse("15:04", typed.Awake)
		if dateErr != nil || asleepErr != nil || awakeErr != nil {
			read.Unread = append(read.Unread, Unread{Where: where, Why: "It needs a day and both times."})
			continue
		}
		midnight := asleep.Truncate(24 * time.Hour)
		start, end := date.Add(asleep.Sub(midnight)), date.Add(awake.Sub(midnight))
		if !end.After(start) {
			end = end.Add(24 * time.Hour)
		}
		read.add(Night{Where: where, Start: Moment{Wall: start}, End: Moment{Wall: end}, Nap: end.Sub(start) < shortSleep,
			source: "typed|" + start.Format(time.RFC3339) + "|" + end.Format(time.RFC3339)})
	}
	return read
}
