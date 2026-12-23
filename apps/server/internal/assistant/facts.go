package assistant

import (
	"fmt"
	"strings"
	"time"

	"non24.app/core/agentpolicy"
	"non24.app/core/civilfmt"
)

// factualHealthAnswer is deliberately template-based. Medication and marker
// facts never need a provider-generated sentence, so this path cannot turn
// neutral records into dosing advice or causal claims.
func factualHealthAnswer(message string, input PlanningContext) string {
	sections := make([]string, 0, 2)
	if agentpolicy.ContainsMedicationFactSubject(message) {
		sections = append(sections, medicationFactAnswer(input.MedicationFacts, timesFor(input).clock))
	}
	if agentpolicy.ContainsMarkerSubject(message) {
		sections = append(sections, markerFactAnswer(input.Markers))
	}
	return strings.Join(sections, " ")
}

func medicationFactAnswer(input []MedicationFactContext, clock civilfmt.Clock) string {
	facts := sanitizedMedicationFacts(input, maxContextMedications)
	if len(facts) == 0 {
		return "I have no doses or set times of yours to go by. A dose nobody logged is not counted as missed."
	}
	items := make([]string, 0, min(len(facts), 3))
	for index, fact := range facts {
		if index == 3 {
			break
		}
		said := []string{fmt.Sprintf("Medication %d %s, and you have logged %s of it.", index+1, scheduleWords(fact.ScheduleKind), countWords(fact.LoggedEventCount, "dose"))}
		if fact.NextScheduled != "" {
			said = append(said, "The next time you set is "+plainTime(fact.NextScheduled, clock)+".")
		}
		if fact.ScheduledOccurrenceCount > 0 {
			said = append(said, fmt.Sprintf("Of the next %s, %d would come while you are likely to be asleep.", countWords(fact.ScheduledOccurrenceCount, "dose"), fact.CollisionCount))
		}
		if fact.LastLoggedStatus != "" {
			latest := "You logged the latest one as " + fact.LastLoggedStatus
			for _, relation := range []string{fact.LastWakeRelation, fact.LastSleepRelation} {
				if relation != "" {
					latest += ", " + lowerFirst(relation)
				}
			}
			said = append(said, latest+".")
		}
		items = append(items, strings.Join(said, " "))
	}
	truncated := ""
	if len(facts) > len(items) {
		truncated = fmt.Sprintf(" %s more on your list.", countWords(len(facts)-len(items), "medication"))
	}
	return strings.Join(items, " ") + truncated + " This is what you set and logged, not advice about taking anything."
}

func markerFactAnswer(input []RhythmMarkerFactContext) string {
	facts := sanitizedMarkerFacts(input, maxContextMarkers)
	if len(facts) == 0 {
		return "You have noted no disruptions: no travel, illness, broken sleep or having to be up."
	}
	items := make([]string, 0, min(len(facts), 4))
	for index, fact := range facts {
		if index == 4 {
			break
		}
		dateRange := plainDate(fact.CivilStartDate)
		if fact.CivilEndDate != "" && fact.CivilEndDate != fact.CivilStartDate {
			dateRange += " to " + plainDate(fact.CivilEndDate)
		}
		items = append(items, disruptionWords(fact.Kind)+", "+dateRange)
	}
	truncated := ""
	if len(facts) > len(items) {
		truncated = fmt.Sprintf(" There are %d more.", len(facts)-len(items))
	}
	return "You noted " + strings.Join(items, "; ") + "." + truncated + " They do not change the forecast, and do not show what caused what."
}

// plainDate is "Mar 1" for "2026-03-01".
func plainDate(date string) string {
	if day, err := time.Parse(time.DateOnly, date); err == nil {
		return day.Format("Jan 2")
	}
	return date
}

// plainTime is "Fri Mar 6 at 8:00 PM, New York time" for the context's
// "2026-03-06 20:00 America/New_York", on the clock the owner reads.
func plainTime(text string, clock civilfmt.Clock) string {
	date, rest, _ := strings.Cut(text, " ")
	timeOfDay, zone, _ := strings.Cut(rest, " ")
	day, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return text
	}
	words := day.Format("Mon Jan 2") + " at " + clock.Civil(timeOfDay)
	if slash := strings.LastIndex(zone, "/"); slash >= 0 {
		words += ", " + strings.ReplaceAll(zone[slash+1:], "_", " ") + " time"
	}
	return words
}

func scheduleWords(kind string) string {
	switch kind {
	case "as_needed":
		return "is taken as needed"
	case "fixed_clock":
		return "has set times"
	case "cycling":
		return "is taken on some days and not others"
	default:
		return "has no set times"
	}
}

func disruptionWords(kind string) string {
	switch kind {
	case "disruption":
		return "broken sleep"
	case "forced_schedule":
		return "having to be up"
	default:
		return kind
	}
}

func countWords(count int, noun string) string {
	if count != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", count, noun)
}

func lowerFirst(text string) string {
	return strings.ToLower(text[:1]) + text[1:]
}
