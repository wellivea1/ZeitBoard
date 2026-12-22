package domain

import (
	"strings"
	"testing"
	"time"
)

func officeWeek(zone string) OpenHours {
	hours := OpenHours{ZoneID: zone}
	for day := time.Monday; day <= time.Friday; day++ {
		hours.Days = append(hours.Days, OpenDay{Day: day, StartLocal: "09:00", EndLocal: "17:00"})
	}
	return hours
}

func openWords(t *testing.T, hours OpenHours, from, to time.Time) string {
	t.Helper()
	stretches, err := hours.Between(from, to)
	if err != nil {
		t.Fatal(err)
	}
	location, _ := time.LoadLocation(hours.ZoneID)
	var words []string
	for _, stretch := range stretches {
		words = append(words, stretch.Start.UTC.In(location).Format("Mon 15:04")+"-"+stretch.End.UTC.In(location).Format("Mon 15:04"))
	}
	return strings.Join(words, ", ")
}

func TestOpenHoursAreClosedAtTheWeekend(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	friday := time.Date(2026, 12, 25, 16, 0, 0, 0, zone)
	got := openWords(t, officeWeek("America/New_York"), friday, friday.AddDate(0, 0, 4))
	if want := "Fri 16:00-Fri 17:00, Mon 09:00-Mon 17:00, Tue 09:00-Tue 16:00"; got != want {
		t.Errorf("open %s\nwant %s", got, want)
	}
}

func TestOpenHoursCanCrossMidnightOrNeverClose(t *testing.T) {
	night := OpenHours{ZoneID: "UTC", Days: []OpenDay{{Day: time.Saturday, StartLocal: "22:00", EndLocal: "02:00"}}}
	sunday := time.Date(2026, 12, 27, 0, 30, 0, 0, time.UTC)
	if got := openWords(t, night, sunday, sunday.Add(6*time.Hour)); got != "Sun 00:30-Sun 02:00" {
		t.Errorf("a night that opened yesterday reads as %q", got)
	}
	always := OpenHours{ZoneID: "UTC", Days: []OpenDay{{Day: time.Sunday, StartLocal: "00:00", EndLocal: "00:00"}}}
	if got := openWords(t, always, sunday, sunday.Add(48*time.Hour)); got != "Sun 00:30-Mon 00:00" {
		t.Errorf("a day that never closes reads as %q", got)
	}
}

// The place moves with its clock when the clocks change.
func TestOpenHoursFollowTheClockOnTheWall(t *testing.T) {
	hours := OpenHours{ZoneID: "America/New_York", Days: []OpenDay{{Day: time.Sunday, StartLocal: "09:00", EndLocal: "17:00"}}}
	stretches, err := hours.Between(time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC), time.Date(2026, 3, 9, 0, 0, 0, 0, time.UTC))
	if err != nil || len(stretches) != 1 {
		t.Fatalf("stretches = %v, %v", stretches, err)
	}
	if want := time.Date(2026, 3, 8, 13, 0, 0, 0, time.UTC); !stretches[0].Start.UTC.Equal(want) {
		t.Errorf("opens at %s on the day the clocks change, want %s", stretches[0].Start.UTC, want)
	}
}

func TestOpenHoursThatCannotBeReadAreRefused(t *testing.T) {
	good := officeWeek("Europe/London")
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*OpenHours){
		"no zone":        func(h *OpenHours) { h.ZoneID = "" },
		"unknown zone":   func(h *OpenHours) { h.ZoneID = "Mars/Olympus" },
		"no day":         func(h *OpenHours) { h.Days = nil },
		"a day twice":    func(h *OpenHours) { h.Days = append(h.Days, h.Days[0]) },
		"no such day":    func(h *OpenHours) { h.Days = []OpenDay{{Day: 7, StartLocal: "09:00", EndLocal: "17:00"}} },
		"no such time":   func(h *OpenHours) { h.Days = []OpenDay{{Day: 1, StartLocal: "24:00", EndLocal: "17:00"}} },
		"a time in full": func(h *OpenHours) { h.Days = []OpenDay{{Day: 1, StartLocal: "9:00 AM", EndLocal: "17:00"}} },
	} {
		hours := officeWeek("Europe/London")
		change(&hours)
		if hours.Validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
