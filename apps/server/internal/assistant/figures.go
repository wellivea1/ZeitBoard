package assistant

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
)

// What a model returns, and what of it is drawn under the answer.

// replySchema is the contract, contracts/v1/assistant-action.schema.json. Its
// properties are in the order a model writes them: it settles what it does and
// shows before it words the answer.
//
//go:embed reply.schema.json
var replySchema []byte

// These bound what a reply may hold, not what it should.
const (
	maxFigures     = 8
	maxFigureDays  = 42
	maxFigureTasks = 60
	// maxShownBytes bounds the figures of an earlier reply sent back.
	maxShownBytes = 32 * 1024
)

// Figure is something drawn under an answer. It says what to draw and never
// whose: names, and what the forecast and the calendar say, are the owner's
// computer's to fill in.
type Figure struct {
	Kind string `json:"kind"`
	// Number is its place in the reply, from 1. "[show 1]" on a line of the
	// answer's own puts it there; otherwise it comes with the whole.
	Number int `json:"number"`
	// FirstDay and LastDay are the days of a "days" figure, and HoursOf, or From
	// and To, the hours outlined on each.
	FirstDay string `json:"first_day,omitempty"`
	LastDay  string `json:"last_day,omitempty"`
	HoursOf  string `json:"hours_of,omitempty"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	// TaskIDs are the tasks of a "tasks" figure.
	TaskIDs []string `json:"task_ids,omitempty"`
	// Drawing is a "drawing" figure's, and Caption what it shows.
	Drawing *Drawing `json:"drawing,omitempty"`
	Caption string   `json:"caption,omitempty"`
}

// modelFigure is a figure as a model writes one.
type modelFigure struct {
	Kind     string   `json:"kind"`
	FirstDay string   `json:"first_day,omitempty"`
	LastDay  string   `json:"last_day,omitempty"`
	HoursOf  string   `json:"hours_of,omitempty"`
	From     string   `json:"from,omitempty"`
	To       string   `json:"to,omitempty"`
	TaskIDs  []string `json:"task_ids,omitempty"`
	Height   int      `json:"height,omitempty"`
	SVG      string   `json:"svg,omitempty"`
	Caption  string   `json:"caption,omitempty"`
}

// drawable keeps the figures that can be drawn for this owner now: of days the
// forecast may reach, and tasks and people they have. One that cannot is left
// out, and the answer stands without it. The second result is the same figures as
// the model wrote them, for its memory of what it said.
func drawable(input PlanningContext, show []modelFigure) ([]Figure, []modelFigure) {
	var kept []Figure
	var written []modelFigure
	for index, asked := range show[:min(len(show), maxFigures)] {
		if figure, ok := drawableFigure(input, asked); ok {
			figure.Number = index + 1
			kept, written = append(kept, figure), append(written, asked)
		}
	}
	return kept, written
}

func drawableFigure(input PlanningContext, asked modelFigure) (Figure, bool) {
	figure := Figure{Kind: asked.Kind}
	switch asked.Kind {
	case "days":
		first, last, ok := figureDays(input, asked)
		if !ok {
			return Figure{}, false
		}
		figure.FirstDay, figure.LastDay = first, last
		switch {
		case slices.Contains(peopleIn(input), asked.HoursOf):
			figure.HoursOf = asked.HoursOf
		case clockTimePattern.MatchString(asked.From) && clockTimePattern.MatchString(asked.To) && asked.From != asked.To:
			figure.From, figure.To = asked.From, asked.To
		}
		return figure, true
	case "tasks":
		for _, id := range asked.TaskIDs {
			if _, known := taskByID(input.Tasks, id); known && !slices.Contains(figure.TaskIDs, id) && len(figure.TaskIDs) < maxFigureTasks {
				figure.TaskIDs = append(figure.TaskIDs, id)
			}
		}
		return figure, len(figure.TaskIDs) > 0
	case "drawing":
		drawing, err := readDrawing(asked.SVG, asked.Height)
		if err != nil {
			return Figure{}, false
		}
		figure.Drawing, figure.Caption = drawing, safeAnswer(asked.Caption)
		return figure, true
	default:
		return Figure{}, false
	}
}

// figureDays are the first and last day to draw: from today, and no more than
// fit under an answer.
func figureDays(input PlanningContext, asked modelFigure) (first, last string, ok bool) {
	from, err := time.Parse(time.DateOnly, asked.FirstDay)
	if err != nil {
		return "", "", false
	}
	to, err := time.Parse(time.DateOnly, asked.LastDay)
	if err != nil {
		return "", "", false
	}
	today, _ := time.Parse(time.DateOnly, timesFor(input).local(input.Now).Format(time.DateOnly))
	if from.Before(today) {
		from = today
	}
	if limit := from.AddDate(0, 0, maxFigureDays-1); to.After(limit) {
		to = limit
	}
	return from.Format(time.DateOnly), to.Format(time.DateOnly), !to.Before(from)
}

// peopleIn are the people the owner wants to reach, by their place in the list.
func peopleIn(input PlanningContext) []string {
	var people []string
	if input.Snapshot != nil {
		for _, hours := range input.Snapshot.Plans.ReachableHours {
			if contactRefPattern.MatchString(hours.Contact) {
				people = append(people, hours.Contact)
			}
		}
	}
	return people
}

// figureWords are what the figures say in a model's own words.
func figureWords(figures []Figure) string {
	var said []string
	for _, figure := range figures {
		said = append(said, figure.Caption)
		if figure.Drawing != nil {
			said = append(said, figure.Drawing.words()...)
		}
	}
	return strings.Join(said, "\n")
}

// readShown reads the figures of an earlier reply as they come back with a new
// message.
func readShown(shown json.RawMessage) []modelFigure {
	var figures []modelFigure
	if len(shown) == 0 || len(shown) > maxShownBytes || json.Unmarshal(shown, &figures) != nil {
		return nil
	}
	return figures[:min(len(figures), maxFigures)]
}

// namedRef is an id a model wrote where a name belongs: in brackets, with or
// without room inside them, in code marks, or bare.
var namedRef = regexp.MustCompile("\\[\\s*" + refPattern + "\\s*\\]|" + refPattern)

const refPattern = "`?\\b((?:task|event|contact)_[a-z0-9_-]+)\\b`?"

// withNames leaves an answer naming only what the owner's computer can name:
// each id in brackets, and in place of one that is not in the context, what kind
// of thing it was.
func withNames(answer string, input PlanningContext) string {
	return namedRef.ReplaceAllStringFunc(answer, func(written string) string {
		found := namedRef.FindStringSubmatch(written)
		id := cmp.Or(found[1], found[2])
		switch kind, _, _ := strings.Cut(id, "_"); {
		case nameable(input, id):
			return "[" + id + "]"
		case kind == "contact":
			return "someone"
		case kind == "event":
			return "an event"
		default:
			return "a task"
		}
	})
}

func nameable(input PlanningContext, id string) bool {
	if _, known := taskByID(input.Tasks, id); known {
		return true
	}
	return slices.Contains(peopleIn(input), id) ||
		slices.ContainsFunc(input.FixedEvents, func(event FixedEventContext) bool { return event.EventID == id })
}
