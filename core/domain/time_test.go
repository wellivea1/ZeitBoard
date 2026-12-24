package domain

import (
	"testing"
	"time"
)

func TestZonedInstantPreservesUTCThroughDSTTransition(t *testing.T) {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	before := time.Date(2026, 3, 8, 1, 30, 0, 0, location)
	after := before.Add(2 * time.Hour)
	start := MustZonedInstant(before, location.String())
	end := MustZonedInstant(after, location.String())

	if got := end.UTC.Sub(start.UTC); got != 2*time.Hour {
		t.Fatalf("elapsed time = %v, want 2h", got)
	}
	if start.UTC.Location() != time.UTC || end.UTC.Location() != time.UTC {
		t.Fatal("stored instants must be UTC")
	}
}

func TestTimeRangeSpansMidnightWithoutCivilDayAssumption(t *testing.T) {
	location, _ := time.LoadLocation("America/New_York")
	start := MustZonedInstant(time.Date(2026, 6, 15, 23, 30, 0, 0, location), location.String())
	end := MustZonedInstant(time.Date(2026, 6, 16, 8, 0, 0, 0, location), location.String())
	rangeValue := TimeRange{Start: start, End: end}
	if err := rangeValue.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := rangeValue.Duration(); got != 8*time.Hour+30*time.Minute {
		t.Fatalf("duration = %v", got)
	}
}

func TestResolveCivilTimeRejectsGapAndUsesFirstRepeatedInstant(t *testing.T) {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveCivilTime(location, 2026, time.March, 8, 2, 30, 0); err == nil {
		t.Fatal("nonexistent spring-forward wall time was accepted")
	}
	repeated, err := ResolveCivilTime(location, 2026, time.November, 1, 1, 30, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !repeated.Ambiguous {
		t.Fatal("fall-back wall time was not marked ambiguous")
	}
	if got := repeated.Time.UTC(); !got.Equal(time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC)) {
		t.Fatalf("repeated wall time = %v, want first occurrence at 05:30Z", got)
	}
}

func TestZonedInstantUsesTheRequestedZoneAndItsOffsetAtThatInstant(t *testing.T) {
	for _, zone := range []string{"America/New_York", "Europe/London", "Asia/Kathmandu", "UTC"} {
		t.Run(zone, func(t *testing.T) {
			t.Parallel()
			loc, err := time.LoadLocation(zone)
			if err != nil {
				t.Fatal(err)
			}
			for _, month := range []time.Month{time.January, time.July, time.November} {
				instant := time.Date(2026, month, 1, 5, 30, 0, 0, time.UTC)
				got, err := (ZonedInstant{UTC: instant, ZoneID: zone}).InLocation()
				if err != nil || got.Location().String() != zone || got.Format(time.RFC3339) != instant.In(loc).Format(time.RFC3339) {
					t.Fatalf("in %s: %v, %v", zone, got, err)
				}
			}
		})
	}
	for _, invalid := range []ZonedInstant{{ZoneID: "America/New_York"}, {UTC: time.Now()}, {UTC: time.Now(), ZoneID: "Unknown/Zone"}} {
		if _, err := invalid.InLocation(); err == nil {
			t.Errorf("accepted invalid instant %+v", invalid)
		}
	}
}
