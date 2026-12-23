package main

import (
	"strings"
	"testing"
)

func TestTheOwnersWordsSayWhichTaskTheyMean(t *testing.T) {
	titles := map[string]string{
		"task_a": "Call the pharmacy",
		"task_b": "Groceries",
		"task_c": "Deep work: tax return",
		"task_d": "Fix the kitchen tap",
		"task_e": "Paperwork",
		"task_f": "Call the dentist",
		"task_g": "Prepare slides for Monday's quarterly review with the regional team",
		"task_h": "Call the insurance company",
	}
	for message, want := range map[string]string{
		"Find 90 minutes for paperwork before Friday": "task_e",
		"When can I do my grocery shopping?":          "task_b",
		"Move the tax return to tomorrow evening":     "task_c",
		"when should i ring the PHARMACY":             "task_a",
		"Can I fix the tap tonight?":                  "task_d",
		"Is there time for the slides on Sunday?":     "task_g",
		// Any of the calls may be the one meant, however long its title is.
		"Find 20 minutes for my call": "task_a task_f task_h",
		"Call the insurance people":   "task_h",
		// Two named at once are both meant.
		"Can I fit the paperwork and the tap in today?": "task_d task_e",
		// One word of a long title is not that task, when another is named.
		"I want to review the paperwork": "task_e",
		// Nothing here names a task.
		"What's my next good window?":                 "",
		"Find two hours tomorrow for one of my tasks": "",
		"When am I likely to fall asleep tonight?":    "",
	} {
		tasks := []assistantTaskContext{}
		for _, id := range []string{"task_a", "task_b", "task_c", "task_d", "task_e", "task_f", "task_g", "task_h"} {
			tasks = append(tasks, assistantTaskContext{TaskID: id})
		}
		markMentionedTasks(message, titles, tasks)
		var marked []string
		for i, task := range tasks {
			if task.Mentioned {
				marked = append(marked, task.TaskID)
				if i >= len(marked) {
					t.Errorf("%q: %s is marked but not first", message, task.TaskID)
				}
			}
		}
		if got := strings.Join(marked, " "); got != want {
			t.Errorf("%q names %q, want %q", message, got, want)
		}
	}
}
