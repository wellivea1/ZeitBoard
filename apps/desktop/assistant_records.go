package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"non24.app/core/agentpolicy"
	"non24.app/core/civilfmt"
	storage "non24.app/core/storage/sqlite"
)

// What was logged of a medicine, and which disruptions were noted, are asked of
// the records on this computer and answered here, by name. The question goes to
// no server and no model. The server used to answer from facts without names,
// so "Did I take my melatonin yesterday?" got "Medication 2 has set times, and
// you have logged 9 doses of it".

const (
	// answeredDoses is how many of a medication's latest doses an answer lists.
	answeredDoses = 3
	// answeredMedications bounds an answer that names no medication.
	answeredMedications = 4
	answeredDisruptions = 5
)

// answerFromRecords answers a question about doses or noted disruptions. It
// reports false for any other message, a request for a medical decision among
// them: those are refused where every other one is.
func (a *App) answerFromRecords(message string) (string, bool, error) {
	doses, disruptions := agentpolicy.ContainsMedicationFactSubject(message), agentpolicy.ContainsMarkerSubject(message)
	if agentpolicy.IsMedicalDecisionPrompt(message) || !doses && !disruptions {
		return "", false, nil
	}
	var said []string
	if doses {
		answer, err := a.dosesInWords(message)
		if err != nil {
			return "", false, err
		}
		said = append(said, answer)
	}
	if disruptions {
		answer, err := a.disruptionsInWords()
		if err != nil {
			return "", false, err
		}
		said = append(said, answer)
	}
	return strings.Join(said, " "), true, nil
}

// dosesInWords says what was logged of the medications the message names, or of
// those in use when it names none.
func (a *App) dosesInWords(message string) (string, error) {
	store, err := a.requireStore()
	if err != nil {
		return "", err
	}
	ctx := a.applicationContext()
	medications, err := store.ListMedications(ctx)
	if err != nil {
		return "", err
	}
	events, err := store.EffectiveMedicationEvents(ctx)
	if err != nil {
		return "", err
	}
	asked := medicationsAsked(message, medications)
	if len(asked) == 0 {
		return "You have no medications on your list.", nil
	}
	said := recordWords{now: a.currentTime(), home: loadLocationOrUTC(localZoneID()), clock: displayClock()}
	var sentences []string
	day, named := said.dayAsked(message)
	onDay := ""
	if named {
		onDay = said.dosesOn(day, asked, events)
	}
	if onDay != "" {
		sentences = append(sentences, onDay)
	} else {
		if named {
			sentences = append(sentences, "Nothing is logged for "+said.day(day)+". A dose you did not log is not counted as missed.")
		}
		for _, medication := range asked {
			sentences = append(sentences, said.latestDoses(medication, events))
		}
	}
	for _, medication := range asked {
		if next, ok := a.nextSetTime(medication); ok {
			sentences = append(sentences, medication.Label+" is next set for "+said.at(next)+".")
		}
	}
	return strings.Join(sentences, " "), nil
}

// medicationsAsked are those whose names the message shares words with, or the
// ones in use.
func medicationsAsked(message string, medications []storage.MedicationRecord) []storage.MedicationRecord {
	labels := make([]string, len(medications))
	for i, medication := range medications {
		labels[i] = medication.Label
	}
	var asked, inUse []storage.MedicationRecord
	for i, named := range namedIn(message, labels) {
		if named {
			asked = append(asked, medications[i])
		}
		if medications[i].Active {
			inUse = append(inUse, medications[i])
		}
	}
	if len(asked) == 0 {
		asked = inUse[:min(len(inUse), answeredMedications)]
	}
	slices.SortFunc(asked, func(x, y storage.MedicationRecord) int { return strings.Compare(x.Label, y.Label) })
	return asked
}

// nextSetTime is the next time the owner set for a medication, when it has set
// times.
func (a *App) nextSetTime(medication storage.MedicationRecord) (time.Time, bool) {
	list, err := a.GetMedications()
	if err != nil {
		return time.Time{}, false
	}
	index := slices.IndexFunc(list.Medications, func(dto MedicationDTO) bool { return dto.MedicationID == medication.MedicationID })
	if index < 0 || list.Medications[index].Schedule == nil || len(list.Medications[index].Schedule.Forecast.Occurrences) == 0 {
		return time.Time{}, false
	}
	next, err := time.Parse(time.RFC3339Nano, list.Medications[index].Schedule.Forecast.Occurrences[0].At)
	return next, err == nil
}

func (a *App) disruptionsInWords() (string, error) {
	store, err := a.requireStore()
	if err != nil {
		return "", err
	}
	records, err := store.ListRhythmMarkers(a.applicationContext())
	if err != nil {
		return "", err
	}
	if len(records) == 0 {
		return "You have noted no travel, illness, broken sleep or having to be up.", nil
	}
	slices.SortFunc(records, func(x, y storage.RhythmMarkerRecord) int { return y.StartAt.Compare(x.StartAt) })
	said := recordWords{now: a.currentTime(), home: loadLocationOrUTC(localZoneID()), clock: displayClock()}
	var items []string
	for _, record := range records[:min(len(records), answeredDisruptions)] {
		when := " on " + said.date(record.StartAt)
		if record.EndAt != nil && said.date(*record.EndAt) != said.date(record.StartAt) {
			when = " from " + said.date(record.StartAt) + " to " + said.date(*record.EndAt)
		}
		item := strings.ToLower(rhythmMarkerKindLabel(record.Kind)) + when
		if note := strings.TrimSpace(record.Note); note != "" {
			item += " (" + note + ")"
		}
		items = append(items, item)
	}
	answer := "You noted " + strings.Join(items, "; ") + "."
	if more := len(records) - len(items); more > 0 {
		answer += fmt.Sprintf(" There %s %d more on the Log page.", plural(more, "is", "are"), more)
	}
	return answer + " Noted disruptions do not change the forecast.", nil
}

// recordWords writes recorded times as a person says them.
type recordWords struct {
	now   time.Time
	home  *time.Location
	clock civilfmt.Clock
}

// dayAsked is the day a message asks about, when it is today or yesterday.
// "Last night" and "tonight" name none: a night may lie on either side of
// midnight, and the latest doses answer that without saying which.
func (w recordWords) dayAsked(message string) (time.Time, bool) {
	words := titleWord.FindAllString(strings.ToLower(message), -1)
	switch {
	case slices.Contains(words, "yesterday"):
		return w.now.In(w.home).AddDate(0, 0, -1), true
	case slices.Contains(words, "today"):
		return w.now.In(w.home), true
	default:
		return time.Time{}, false
	}
}

// dosesOn says what was logged on one day, and of which of the medications
// nothing was. It is empty when nothing was logged of any.
func (w recordWords) dosesOn(day time.Time, medications []storage.MedicationRecord, events []storage.EffectiveMedicationEvent) string {
	var logged, without []string
	for _, medication := range medications {
		before := len(logged)
		for _, item := range events {
			if !item.Excluded && item.Event.MedicationID == medication.MedicationID && w.sameDay(item.Event.DoseAt, day) {
				logged = append(logged, medication.Label+" as "+item.Event.Status+" "+w.at(item.Event.DoseAt))
			}
		}
		if len(logged) == before {
			without = append(without, medication.Label)
		}
	}
	if len(logged) == 0 {
		return ""
	}
	answer := "You logged " + strings.Join(logged, ", and ") + "."
	if len(without) > 0 {
		answer += " Nothing is logged for " + strings.Join(without, " or ") + " that day."
	}
	return answer
}

// latestDoses lists a medication's newest doses, newest first.
func (w recordWords) latestDoses(medication storage.MedicationRecord, events []storage.EffectiveMedicationEvent) string {
	var logged []string
	for index := len(events) - 1; index >= 0 && len(logged) < answeredDoses; index-- {
		if item := events[index]; !item.Excluded && item.Event.MedicationID == medication.MedicationID {
			logged = append(logged, item.Event.Status+" "+w.at(item.Event.DoseAt))
		}
	}
	if len(logged) == 0 {
		return "No dose of " + medication.Label + " is logged."
	}
	return "The latest logged for " + medication.Label + ": " + strings.Join(logged, ", ") + "."
}

func (w recordWords) sameDay(a, b time.Time) bool {
	return a.In(w.home).Format(time.DateOnly) == b.In(w.home).Format(time.DateOnly)
}

// at is "yesterday at 9:32 PM", "Sunday at 9:26 PM" or "Dec 3 at 9:05 PM".
func (w recordWords) at(value time.Time) string {
	return w.day(value) + " at " + w.clock.Time(value.In(w.home))
}

func (w recordWords) day(value time.Time) string {
	local, now := value.In(w.home), w.now.In(w.home)
	switch {
	case w.sameDay(local, now):
		return "today"
	case w.sameDay(local, now.AddDate(0, 0, -1)):
		return "yesterday"
	case w.sameDay(local, now.AddDate(0, 0, 1)):
		return "tomorrow"
	case local.After(now.AddDate(0, 0, -6)) && local.Before(now.AddDate(0, 0, 6)):
		return local.Format("Monday")
	default:
		return local.Format("Jan 2")
	}
}

func (w recordWords) date(value time.Time) string { return value.In(w.home).Format("Jan 2") }
