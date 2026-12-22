package scheduling

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"non24.app/core/domain"
)

func TestOpenHoursSchedulingSubtractsFixedEventWithoutMovingIt(t *testing.T) {
	zone := "America/New_York"
	location, _ := time.LoadLocation(zone)
	day := time.Date(2026, 6, 15, 0, 0, 0, 0, location)
	availability := window(day.Add(8*time.Hour), day.Add(18*time.Hour), zone, domain.ConfidenceHigh)
	event := domain.CalendarEvent{
		ID: "fixed-1", Title: "Appointment", Fixed: true,
		Interval: rangeAt(day.Add(9*time.Hour), day.Add(10*time.Hour+30*time.Minute), zone),
	}
	original := event
	task := domain.FlexibleTask{
		ID: "task-1", Title: "Paperwork", EstimatedDuration: 90 * time.Minute,
		Constraint: domain.TaskConstraint{
			OpenHours:         officeWeek(zone),
			MinimumConfidence: domain.ConfidenceMedium, RequiresApproval: true,
		},
	}
	proposal, err := (Scheduler{}).Propose(Request{Task: task, Availability: []domain.AvailabilityWindow{availability}, Events: []domain.CalendarEvent{event}, Now: day})
	if err != nil {
		t.Fatal(err)
	}
	wantStart := day.Add(10*time.Hour + 30*time.Minute).UTC()
	if !proposal.Window.Start.UTC.Equal(wantStart) {
		t.Fatalf("start = %v, want %v", proposal.Window.Start.UTC, wantStart)
	}
	if !reflect.DeepEqual(event, original) {
		t.Fatal("fixed event was mutated")
	}
}

// officeWeek is open Monday to Friday, nine to five.
func officeWeek(zone string) *domain.OpenHours {
	hours := &domain.OpenHours{ZoneID: zone}
	for day := time.Monday; day <= time.Friday; day++ {
		hours.Days = append(hours.Days, domain.OpenDay{Day: day, StartLocal: "09:00", EndLocal: "17:00"})
	}
	return hours
}

// A call to an office was suggested for ten at night, and one with "business
// hours" could land on a Saturday.
func TestATaskWaitsForItsOpenHours(t *testing.T) {
	zone := "America/New_York"
	location, _ := time.LoadLocation(zone)
	friday := time.Date(2026, 12, 25, 0, 0, 0, 0, location)
	task := domain.FlexibleTask{ID: "call", EstimatedDuration: 20 * time.Minute, Constraint: domain.TaskConstraint{OpenHours: officeWeek(zone)}}
	propose := func(windows ...domain.AvailabilityWindow) (Proposal, error) {
		return (Scheduler{}).Propose(Request{Task: task, Availability: windows, Now: friday})
	}
	evening := window(friday.Add(18*time.Hour), friday.Add(32*time.Hour), zone, domain.ConfidenceMedium)
	saturday := window(friday.Add(34*time.Hour), friday.Add(48*time.Hour), zone, domain.ConfidenceMedium)
	if proposal, err := propose(evening, saturday); !errors.Is(err, ErrNoReliableWindow) {
		t.Errorf("a call to a closed office was put at %s, %v", proposal.Window.Start.UTC.In(location), err)
	}
	monday := window(friday.Add(3*24*time.Hour+7*time.Hour), friday.Add(3*24*time.Hour+20*time.Hour), zone, domain.ConfidenceMedium)
	proposal, err := propose(evening, saturday, monday)
	if err != nil {
		t.Fatal(err)
	}
	if got := proposal.Window.Start.UTC.In(location).Format("Mon 15:04"); got != "Mon 09:00" {
		t.Errorf("the call is at %s, want when they open on Monday", got)
	}
}

func TestAPlanLeavesBreaksAndEndsBeforeTheDayIsFull(t *testing.T) {
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	at := func(hour, minute int) time.Time { return day.Add(time.Duration(hour*60+minute) * time.Minute) }
	windows := []domain.AvailabilityWindow{
		window(at(9, 44), at(23, 0), "UTC", domain.ConfidenceMedium),
		window(at(34, 30), at(47, 0), "UTC", domain.ConfidenceMedium),
	}
	dentist := domain.CalendarEvent{ID: "dentist", Fixed: true, Interval: rangeAt(at(12, 0), at(13, 0), "UTC")}

	var planned []domain.TimeRange
	var got []string
	for _, minutes := range []int{60, 45, 90, 90, 30, 90} {
		proposal, err := (Scheduler{}).Propose(Request{
			Task:         domain.FlexibleTask{ID: "task", EstimatedDuration: time.Duration(minutes) * time.Minute},
			Availability: windows, Events: []domain.CalendarEvent{dentist}, Now: day,
			Reserved: planned, Planned: planned, Break: 15 * time.Minute, DayLimit: 5 * time.Hour, Step: 15 * time.Minute,
		})
		if err != nil {
			t.Fatal(err)
		}
		planned = append(planned, proposal.Window)
		got = append(got, proposal.Window.Start.UTC.Format("2 15:04")+"-"+proposal.Window.End.UTC.Format("15:04"))
	}
	// Round times, a quarter of an hour free around each other and around the
	// dentist, and on to the next day once five hours are planned in one.
	want := []string{"23 09:45-10:45", "23 11:00-11:45", "23 13:15-14:45", "23 15:00-16:30", "24 10:30-11:00", "24 11:15-12:45"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("plan = %v\nwant   %v", got, want)
	}
}

func TestATaskThatOnlyFitsInFullDaysSaysSo(t *testing.T) {
	day := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	request := Request{
		Task:         domain.FlexibleTask{ID: "task", EstimatedDuration: time.Hour},
		Availability: []domain.AvailabilityWindow{window(day, day.Add(12*time.Hour), "UTC", domain.ConfidenceMedium)},
		Planned:      []domain.TimeRange{rangeAt(day, day.Add(4*time.Hour), "UTC")}, Now: day, DayLimit: 4 * time.Hour,
	}
	_, err := (Scheduler{}).Propose(request)
	if !errors.Is(err, ErrDaysFull) || ClassifyUnplaced(err) != ReasonDaysFull {
		t.Errorf("error = %v, want the days to be full", err)
	}
	// One long task is still possible in a day that holds no other.
	request.Planned, request.Task.EstimatedDuration = nil, 6*time.Hour
	if _, err := (Scheduler{}).Propose(request); err != nil {
		t.Errorf("a task longer than the limit has nowhere to go: %v", err)
	}
}

// Quarter hours are the clock's, in zones that are not whole hours from UTC.
func TestARoundStartIsRoundOnTheOwnersClock(t *testing.T) {
	zone := "Asia/Kathmandu"
	location, _ := time.LoadLocation(zone)
	start := time.Date(2026, 12, 23, 9, 52, 0, 0, location)
	proposal, err := (Scheduler{}).Propose(Request{
		Task:         domain.FlexibleTask{ID: "task", EstimatedDuration: time.Hour},
		Availability: []domain.AvailabilityWindow{window(start, start.Add(8*time.Hour), zone, domain.ConfidenceMedium)},
		Now:          start, Step: 30 * time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := proposal.Window.Start.UTC.In(location).Format("15:04"); got != "10:00" {
		t.Errorf("starts at %s, want 10:00", got)
	}
}

func TestLowConfidenceAvailabilityProducesNoProposal(t *testing.T) {
	now := time.Now().UTC()
	task := domain.FlexibleTask{
		ID: "task", EstimatedDuration: time.Hour,
		Constraint: domain.TaskConstraint{MinimumConfidence: domain.ConfidenceHigh},
	}
	_, err := (Scheduler{}).Propose(Request{
		Task:         task,
		Availability: []domain.AvailabilityWindow{window(now, now.Add(4*time.Hour), "UTC", domain.ConfidenceLow)},
		Now:          now,
	})
	if !errors.Is(err, ErrNoReliableWindow) {
		t.Fatalf("error = %v", err)
	}
	if got := ClassifyUnplaced(err); got != ReasonNoAvailableInterval {
		t.Fatalf("unplaced reason = %q", got)
	}
}

func TestProposalReportsEnforcedExplanationCodes(t *testing.T) {
	zone := "America/New_York"
	location, _ := time.LoadLocation(zone)
	day := time.Date(2026, 6, 15, 0, 0, 0, 0, location)
	availability := window(day.Add(8*time.Hour), day.Add(18*time.Hour), zone, domain.ConfidenceHigh)
	event := domain.CalendarEvent{
		ID: "fixed-1", Title: "Appointment", Fixed: true,
		Interval: rangeAt(day.Add(9*time.Hour), day.Add(10*time.Hour+30*time.Minute), zone),
	}
	task := domain.FlexibleTask{
		ID: "task-1", Title: "Paperwork", EstimatedDuration: 90 * time.Minute,
		Constraint: domain.TaskConstraint{
			OpenHours:         officeWeek(zone),
			MinimumConfidence: domain.ConfidenceMedium, RequiresApproval: true,
		},
	}
	proposal, err := (Scheduler{}).Propose(Request{Task: task, Availability: []domain.AvailabilityWindow{availability}, Events: []domain.CalendarEvent{event}, Now: day})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{CodeWithinPredictedWakingWindow, CodeAvoidsFixedEvent, CodeWithinTaskBounds}
	if !reflect.DeepEqual(proposal.ExplanationCodes, want) {
		t.Fatalf("explanation codes = %v, want %v", proposal.ExplanationCodes, want)
	}
	for _, code := range proposal.ExplanationCodes {
		if code == CodeUncertaintyBufferApplied {
			t.Fatal("engine must not claim an uncertainty buffer it does not apply")
		}
	}
}

func TestProposalWithoutBoundsStillReportsAtLeastOneCode(t *testing.T) {
	now := time.Now().UTC()
	task := domain.FlexibleTask{ID: "t", EstimatedDuration: time.Hour, Constraint: domain.TaskConstraint{MinimumConfidence: domain.ConfidenceLow}}
	free := domain.AvailabilityWindow{
		ID: "free", Kind: domain.AvailabilityFree,
		Interval:   rangeAt(now, now.Add(4*time.Hour), "UTC"),
		Confidence: domain.InferenceConfidence{Level: domain.ConfidenceMedium},
	}
	proposal, err := (Scheduler{}).Propose(Request{Task: task, Availability: []domain.AvailabilityWindow{free}, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(proposal.ExplanationCodes) < 1 {
		t.Fatal("contract requires at least one explanation code")
	}
}

func window(start, end time.Time, zone string, confidence domain.ConfidenceLevel) domain.AvailabilityWindow {
	return domain.AvailabilityWindow{
		ID: "window", Kind: domain.AvailabilityPredictedWake,
		Interval:   rangeAt(start, end, zone),
		Confidence: domain.InferenceConfidence{Level: confidence},
		EstimateID: "estimate",
	}
}

func rangeAt(start, end time.Time, zone string) domain.TimeRange {
	return domain.TimeRange{Start: domain.MustZonedInstant(start, zone), End: domain.MustZonedInstant(end, zone)}
}

// Reserved time is somebody else's suggestion in the same plan. It must push
// the next task along, and it must not be described as a fixed event, because
// nothing fixed was avoided.
func TestReservedTimeIsBusyButNotAFixedEvent(t *testing.T) {
	zone := "America/New_York"
	location, _ := time.LoadLocation(zone)
	day := time.Date(2026, 9, 24, 0, 0, 0, 0, location)
	availability := window(day.Add(10*time.Hour), day.Add(18*time.Hour), zone, domain.ConfidenceMedium)
	task := domain.FlexibleTask{ID: "task", EstimatedDuration: 30 * time.Minute}

	proposal, err := (Scheduler{}).Propose(Request{
		Task:         task,
		Availability: []domain.AvailabilityWindow{availability},
		Reserved:     []domain.TimeRange{rangeAt(day.Add(10*time.Hour), day.Add(11*time.Hour), zone)},
		Now:          day,
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := day.Add(11 * time.Hour).UTC(); !proposal.Window.Start.UTC.Equal(want) {
		t.Fatalf("start = %v, want %v after the reserved hour", proposal.Window.Start.UTC, want)
	}
	for _, code := range proposal.ExplanationCodes {
		if code == CodeAvoidsFixedEvent {
			t.Fatal("avoiding another suggestion was reported as avoiding a fixed event")
		}
	}
}
