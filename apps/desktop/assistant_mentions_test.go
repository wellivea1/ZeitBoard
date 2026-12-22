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
	}
	for message, want := range map[string]string{
		"Find 90 minutes for paperwork before Friday": "task_e",
		"When can I do my grocery shopping?":          "task_b",
		"Move the tax return to tomorrow evening":     "task_c",
		"when should i ring the PHARMACY":             "task_a",
		"Can I fix the tap tonight?":                  "task_d",
		"Is there time for the slides on Sunday?":     "task_g",
		// Either call may be the one meant, so both are marked.
		"Find 20 minutes for my call": "task_a task_f",
		// Nothing here names a task.
		"What's my next good window?":                 "",
		"Find two hours tomorrow for one of my tasks": "",
		"When am I likely to fall asleep tonight?":    "",
	} {
		tasks := []assistantTaskContext{}
		for _, id := range []string{"task_a", "task_b", "task_c", "task_d", "task_e", "task_f", "task_g"} {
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
