package main

import (
	"strings"
	"testing"
)

func TestTheOwnersWordsSayWhatTheyMean(t *testing.T) {
	names := []string{
		"Call the pharmacy", "Groceries", "Deep work: tax return", "Fix the kitchen tap", "Paperwork", "Call the dentist",
		"Prepare slides for Monday's quarterly review with the regional team", "Call the insurance company",
		// Events and people beside the tasks.
		"Choir practice", "Call with Priya", "Mum", "Dr. Osei",
	}
	for message, want := range map[string]string{
		"Find 90 minutes for paperwork before Friday": "Paperwork",
		"When can I do my grocery shopping?":          "Groceries",
		"Move the tax return to tomorrow evening":     "Deep work: tax return",
		"when should i ring the PHARMACY":             "Call the pharmacy",
		"Can I fix the tap tonight?":                  "Fix the kitchen tap",
		"Is there time for the slides on Sunday?":     "Prepare slides for Monday's quarterly review with the regional team",
		// Any of the calls may be the one meant, however long its title is.
		"Find 20 minutes for my call": "Call the pharmacy, Call the dentist, Call the insurance company, Call with Priya",
		// With someone named, "call" is what to do and not what is meant.
		"Call the insurance people":      "Call the insurance company",
		"When can I call Mum?":           "Mum",
		"When is my call with Priya?":    "Call with Priya",
		"Can I see Dr. Osei on Tuesday?": "Dr. Osei",
		"When is choir?":                 "Choir practice",
		// Two named at once are both meant.
		"Can I fit the paperwork and the tap in today?": "Fix the kitchen tap, Paperwork",
		// One word of a long title is not that task, when another is named.
		"I want to review the paperwork": "Paperwork",
		// Nothing here names anything.
		"What's my next good window?":                 "",
		"Find two hours tomorrow for one of my tasks": "",
		"When am I likely to fall asleep tonight?":    "",
	} {
		var marked []string
		for i, named := range namedIn(message, names) {
			if named {
				marked = append(marked, names[i])
			}
		}
		if got := strings.Join(marked, ", "); got != want {
			t.Errorf("%q names %q, want %q", message, got, want)
		}
	}
}

// What is named goes along as a mark, and the name itself never does.
func TestWhatTheMessageNamesIsMarkedAndNotSent(t *testing.T) {
	people := []ReachingContactDTO{{ID: "contact-a", Label: "Pharmacy"}, {ID: "contact-b", Label: "Mum"}}
	payload := assistantContextPayload{
		Tasks:       []assistantTaskContext{{TaskID: "task_a"}, {TaskID: "task_b"}},
		FixedEvents: []assistantFixedEventContext{{EventID: "event_001", title: "Dentist"}, {EventID: "event_002", title: "Choir practice"}},
	}
	titles := map[string]string{"task_a": "Groceries", "task_b": "Paperwork"}
	refs := map[string]string{"contact-a": "contact_01", "contact-b": "contact_02"}
	markMentioned("Can I do the paperwork after choir and before I ring Mum?", titles, people, refs, &payload)
	if payload.Tasks[0].TaskID != "task_b" || !payload.Tasks[0].Mentioned || payload.Tasks[1].Mentioned {
		t.Errorf("tasks = %+v, want the paperwork marked and first", payload.Tasks)
	}
	if payload.FixedEvents[0].Mentioned || !payload.FixedEvents[1].Mentioned {
		t.Errorf("events = %+v, want choir marked", payload.FixedEvents)
	}
	if strings.Join(payload.MentionedPeople, " ") != "contact_02" {
		t.Errorf("people = %v, want Mum's place in the list", payload.MentionedPeople)
	}
	if sent := string(mustJSON(t, payload)); strings.Contains(sent, "Choir") || strings.Contains(sent, "Mum") || strings.Contains(sent, "Paperwork") {
		t.Errorf("a name was sent: %s", sent)
	}
}
