package main

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"non24.app/core/domain"
	"non24.app/core/estimation"
)

// What this window makes of an assistant's answer. A model never learns a name:
// it writes an id where one belongs, and picks which days or tasks to show. The
// names, the forecast and the calendar are filled in here, from this computer's
// own records.

// AssistantFigureDTO is something drawn under an answer.
type AssistantFigureDTO struct {
	// Kind is "days", "tasks" or "drawing".
	Kind string `json:"kind"`
	// Number is what a line of the answer calls it, "[show 1]", to put it there.
	Number int `json:"number"`
	// Days are a "days" figure's, and HoursLabel what is outlined on each.
	Days       []WeeksAheadDayDTO `json:"days,omitempty"`
	HoursLabel string             `json:"hoursLabel,omitempty"`
	// TaskIDs are a "tasks" figure's. The window reads the tasks themselves, so
	// that a time accepted under the answer shows as accepted.
	TaskIDs []string `json:"taskIds,omitempty"`
	// Drawing is a "drawing" figure's marks, which the window checks and inks,
	// and Caption what it shows.
	Drawing json.RawMessage `json:"drawing,omitempty"`
	Caption string          `json:"caption,omitempty"`
}

// assistantFigure is a figure as the server passes it on.
type assistantFigure struct {
	Kind     string          `json:"kind"`
	Number   int             `json:"number"`
	FirstDay string          `json:"first_day"`
	LastDay  string          `json:"last_day"`
	HoursOf  string          `json:"hours_of"`
	From     string          `json:"from"`
	To       string          `json:"to"`
	TaskIDs  []string        `json:"task_ids"`
	Drawing  json.RawMessage `json:"drawing"`
	Caption  string          `json:"caption"`
}

var assistantRef = regexp.MustCompile(`\[((task|event|contact)_[a-z0-9_-]+)\]`)

// unnamed is what an id reads as when this computer has no name for it.
var unnamed = map[string]string{"task": "a task", "event": "an event", "contact": "someone"}

// assistantNames are the names of what a message's facts were about, by id.
type assistantNames struct {
	names  map[string]string
	events map[string]string // when each event is, in words
}

func (a *App) assistantNames(planning assistantContextPayload, titles map[string]string, reaching ReachingHoursDTO) assistantNames {
	known := assistantNames{names: map[string]string{}, events: map[string]string{}}
	for _, task := range planning.Tasks {
		known.names[task.TaskID] = titles[task.TaskID]
	}
	clock := displayClock()
	for _, event := range planning.FixedEvents {
		known.names[event.EventID] = event.title
		start, end := event.StartAt.In(locationOrUTC(event.ZoneID)), event.EndAt.In(locationOrUTC(event.ZoneID))
		known.events[event.EventID] = "the event on " + clock.Format(start, "Mon Jan 2 from 3:04 PM") + " to " + clock.Time(end)
	}
	refs := reaching.contactRefs()
	for _, person := range reaching.shown() {
		known.names[refs[person.ID]] = person.Label
	}
	return known
}

// in are the names an answer needs: each id it writes, and what it is called.
func (n assistantNames) in(answer string) map[string]string {
	used := map[string]string{}
	for _, found := range assistantRef.FindAllStringSubmatch(answer, -1) {
		used[found[1]] = n.names[found[1]]
		if used[found[1]] == "" {
			used[found[1]] = unnamed[found[2]]
		}
	}
	return used
}

// said is an answer as it goes back with the next message. Events are numbered
// anew for each, so one is given by its time.
func (n assistantNames) said(answer string) string {
	return assistantRef.ReplaceAllStringFunc(answer, func(written string) string {
		if when := n.events[strings.Trim(written, "[]")]; when != "" {
			return when
		}
		return written
	})
}

// answerMarks are what sets out an answer in the window and not in a line of plain
// text: where a figure goes, bold, and the marks that begin a heading or an item.
var answerMarks = regexp.MustCompile(`(?m)\[show \d+\]|\*\*|^\s*(?:[-*•]|#{1,6})\s+`)

// plainAnswer is an answer for a line of plain text: names in place of ids, and
// without the marks that set out a longer one.
func plainAnswer(answer string, names map[string]string) string {
	return strings.Join(strings.Fields(answerMarks.ReplaceAllString(withNamesIn(answer, names), "")), " ")
}

// withNamesIn is an answer with a name in place of each id it writes.
func withNamesIn(answer string, names map[string]string) string {
	var filled strings.Builder
	rest := 0
	for _, at := range assistantRef.FindAllStringSubmatchIndex(answer, -1) {
		name := names[answer[at[2]:at[3]]]
		if name == "" {
			name = unnamed[answer[at[4]:at[5]]]
		}
		before := answer[rest:at[0]]
		filled.WriteString(before + nameAfter(before, name))
		rest = at[1]
	}
	filled.WriteString(answer[rest:])
	return filled.String()
}

// nameAfter is a name as it reads after the words before it. A model that writes
// "call [task_1a2b]" cannot know that the task is named "Call the pharmacy".
func nameAfter(before, name string) string {
	first, more, several := strings.Cut(name, " ")
	said := strings.Fields(before)
	if several && len(said) > 0 && strings.HasSuffix(before, " ") && strings.EqualFold(said[len(said)-1], first) {
		return more
	}
	return name
}

// assistantFigures fills in what a model asked to be shown. A figure this
// computer has nothing for is left out.
func (a *App) assistantFigures(ctx context.Context, asked []assistantFigure, reaching ReachingHoursDTO, now time.Time) ([]AssistantFigureDTO, error) {
	var figures []AssistantFigureDTO
	for _, item := range asked {
		switch item.Kind {
		case "days":
			figure, ok, err := a.assistantDays(ctx, item, reaching, now)
			if err != nil {
				return nil, err
			}
			if ok {
				figures = append(figures, figure)
			}
		case "tasks":
			if len(item.TaskIDs) > 0 {
				figures = append(figures, AssistantFigureDTO{Kind: item.Kind, Number: item.Number, TaskIDs: item.TaskIDs})
			}
		case "drawing":
			if len(item.Drawing) > 0 {
				figures = append(figures, AssistantFigureDTO{Kind: item.Kind, Number: item.Number, Drawing: item.Drawing, Caption: item.Caption})
			}
		}
	}
	return figures, nil
}

// assistantDays are the days a model asked to show, as Plan › Weeks ahead draws
// them.
func (a *App) assistantDays(ctx context.Context, asked assistantFigure, reaching ReachingHoursDTO, now time.Time) (AssistantFigureDTO, bool, error) {
	figure := AssistantFigureDTO{Kind: asked.Kind, Number: asked.Number}
	state, err := a.localEstimate(ctx, now)
	if err != nil {
		return figure, false, err
	}
	if state.Status != "estimated" || !planningEvidenceIsCurrent(state, now) {
		return figure, false, nil
	}
	estimate, _, err := (estimation.RobustEstimator{}).EstimateAhead(ctx, state.Sessions, now, weeksAheadCycles)
	if err != nil {
		return figure, false, nil
	}
	var hours *domain.OpenHours
	hours, figure.HoursLabel = figureHours(asked, reaching, estimate.AsOf.ZoneID)
	days, err := a.daysAhead(ctx, estimate, state, hours, now)
	if err != nil {
		return figure, false, err
	}
	for _, day := range days {
		if day.CivilDate >= asked.FirstDay && day.CivilDate <= asked.LastDay {
			figure.Days = append(figure.Days, day)
		}
	}
	return figure, len(figure.Days) > 0, nil
}

// figureHours are the hours to outline on each day, and what they are.
func figureHours(asked assistantFigure, reaching ReachingHoursDTO, zoneID string) (*domain.OpenHours, string) {
	refs := reaching.contactRefs()
	for _, person := range reaching.shown() {
		if refs[person.ID] == asked.HoursOf && len(person.Hours) > 0 {
			return &domain.OpenHours{ZoneID: zoneOr(person.ZoneID, zoneID), Days: openDays(person.Hours)}, "When " + person.Label + " can be reached"
		}
	}
	if asked.From == "" || asked.To == "" {
		return nil, ""
	}
	hours := domain.OpenHours{ZoneID: zoneID}
	for day := time.Sunday; day <= time.Saturday; day++ {
		hours.Days = append(hours.Days, domain.OpenDay{Day: day, StartLocal: asked.From, EndLocal: asked.To})
	}
	if hours.Validate() != nil {
		return nil, ""
	}
	return &hours, displayClock().Civil(asked.From) + " to " + displayClock().Civil(asked.To)
}

// beginAssistantMessage holds the way to stop the message now being answered: at
// its highest level a model may think for minutes.
func (a *App) beginAssistantMessage() (context.Context, func()) {
	ctx, cancel := context.WithCancel(a.applicationContext())
	a.assistantMu.Lock()
	defer a.assistantMu.Unlock()
	a.assistantStop = cancel
	return ctx, func() {
		a.assistantMu.Lock()
		a.assistantStop = nil
		a.assistantMu.Unlock()
		cancel()
	}
}

// StopAssistantMessage stops the message now being answered. The server stops
// asking its model, and nothing is suggested.
func (a *App) StopAssistantMessage() {
	a.assistantMu.Lock()
	defer a.assistantMu.Unlock()
	if a.assistantStop != nil {
		a.assistantStop()
	}
}

// stoppedReply answers a message the owner stopped.
func stoppedReply(err error) (AssistantReplyDTO, bool) {
	if !errors.Is(err, context.Canceled) {
		return AssistantReplyDTO{}, false
	}
	return AssistantReplyDTO{Available: true, Result: "stopped", Answer: "Stopped. Nothing was changed.", Proposals: []BackendProposalDTO{}}, true
}
