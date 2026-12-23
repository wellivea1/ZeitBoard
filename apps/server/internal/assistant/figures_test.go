package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"non24.app/core/agentactions"
	"non24.app/core/agentpolicy"
	"non24.app/server/internal/provider"
)

// The model is held to the published contract, whose actions are the ones the
// registry offers it. OpenAI's strict schemas want every property required and
// no others allowed, at every level.
func TestTheModelIsHeldToTheContract(t *testing.T) {
	contract, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "v1", "assistant-action.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(contract, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(replySchema, []byte("\r\n"), []byte("\n"))) {
		t.Error("reply.schema.json is not contracts/v1/assistant-action.schema.json; copy it over")
	}
	var schema map[string]any
	if err := json.Unmarshal(replySchema, &schema); err != nil {
		t.Fatal(err)
	}
	var offered []string
	for _, id := range schema["properties"].(map[string]any)["recommended_action"].(map[string]any)["enum"].([]any) {
		offered = append(offered, id.(string))
		action := modelAction{SchemaVersion: SchemaVersion, RecommendedAction: id.(string)}
		if id != "answer_only" {
			action.Target = &modelTarget{ActionTarget: ActionTarget{TaskID: "task_flexible_01"}}
		}
		if err := validateAction(action, agentactions.ChatAssistant); err != nil {
			t.Errorf("the model may name %s, which validation refuses: %v", id, err)
		}
	}
	if want := append([]string{"answer_only"}, agentactions.IDs(agentactions.ChatAssistant, agentactions.Proposal)...); !slices.Equal(offered, want) {
		t.Errorf("the model may name %v, and the registry offers it %v", offered, want)
	}
	var check func(path string, node any)
	check = func(path string, node any) {
		object, ok := node.(map[string]any)
		if !ok {
			return
		}
		if properties, ok := object["properties"].(map[string]any); ok {
			required, _ := object["required"].([]any)
			if object["additionalProperties"] != false || len(required) != len(properties) {
				t.Errorf("%s is not strict", path)
			}
		}
		for key, value := range object {
			check(path+"/"+key, value)
		}
	}
	check("", schema)
}

// The window says which level "Automatic" is. It must be the one asked for.
func TestTheWindowKnowsWhatAutomaticMeans(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "..", "desktop", "frontend", "src", "data", "assistantReasoning.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if want := `automaticLevel = "` + automaticReasoning + `"`; !strings.Contains(string(source), want) {
		t.Errorf("assistantReasoning.ts does not say %s", want)
	}
}

func TestADrawingIsReadAsMarks(t *testing.T) {
	drawing, err := readDrawing(`<line x1='10' y1='20px' x2='30.005' y2='40' class='soft dash other'/>
		<g transform='rotate(30 120 60)' class='accent'><circle cx='120' cy='60' r='8' fill='#c00'/><path d='M 10 10 q 5 5 10 0 Z' stroke-dasharray='4 2'/></g>
		<text x='12' y='30' text-anchor='middle' fill='black' class='soft'>Lisbon &amp; <tspan>home</tspan></text>
		<clock cx='60' cy='60' r='40' time='16:14' from='04:14' to='05:44' hours='24'/><rect width='20' height='10' class='hatch'/>`, 500)
	if err != nil {
		t.Fatal(err)
	}
	want := []Mark{
		{Shape: "line", Numbers: map[string]float64{"x1": 10, "y1": 20, "x2": 30.01, "y2": 40}, Tones: []string{"soft", "dash"}},
		{Shape: "group", Transform: "rotate(30 120 60)", Tones: []string{"accent"}, Marks: []Mark{
			{Shape: "circle", Numbers: map[string]float64{"cx": 120, "cy": 60, "r": 8}, Tones: []string{"tint"}},
			{Shape: "path", Path: "M 10 10 q 5 5 10 0 Z", Tones: []string{"dash"}},
		}},
		{Shape: "text", Numbers: map[string]float64{"x": 12, "y": 30}, Text: "Lisbon & home", Anchor: "middle", Tones: []string{"soft"}},
		{Shape: "clock", Numbers: map[string]float64{"cx": 60, "cy": 60, "r": 40, "hours": 24}, Time: "16:14", From: "04:14", To: "05:44"},
		{Shape: "rect", Numbers: map[string]float64{"x": 0, "y": 0, "width": 20, "height": 10}, Tones: []string{"hatch"}},
	}
	if drawing.Height != maxDrawingHeight || !reflect.DeepEqual(drawing.Marks, want) {
		got, _ := json.MarshalIndent(drawing, "", " ")
		t.Errorf("read as %s", got)
	}
	if words := drawing.words(); !slices.Equal(words, []string{"Lisbon & home"}) {
		t.Errorf("it says %q", words)
	}
	// A whole document, as a model may write one, is its marks.
	if whole, err := readDrawing(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 240 90"><line x2="9" y2="9"/></svg>`, 90); err != nil || len(whole.Marks) != 1 || whole.Height != 90 {
		t.Errorf("a whole document read as %+v, %v", whole, err)
	}
}

// Nothing a model writes reaches a window as markup: only shapes, numbers and
// paths off a short list do.
func TestADrawingCarriesNothingElse(t *testing.T) {
	for name, svg := range map[string]string{
		"a script":           `<script>alert(1)</script>`,
		"a picture":          `<image href='https://example.com/x.png' width='9' height='9'/>`,
		"a page":             `<foreignObject width='9' height='9'><p>hello</p></foreignObject>`,
		"a reference":        `<use href='#x'/>`,
		"an animation":       `<animate attributeName='r' to='900'/>`,
		"a script in a path": `<path d='M0 0 javascript:alert(1)'/>`,
		"no shape at all":    `<path d='L 10 10'/>`,
		"no radius":          `<circle cx='1' cy='1'/>`,
		"a radius of zero":   `<circle cx='1' cy='1' r='0'/>`,
		"no number":          `<line x1='NaN' x2='9'/>`,
		"far off the sheet":  `<line x1='100000' x2='9'/>`,
		"a paragraph":        `<text x='1' y='1'>` + strings.Repeat("too long ", 12) + `</text>`,
		"nothing":            ``,
		"unreadable":         `<line x1='1`,
		"too much":           strings.Repeat(`<line x2='9'/>`, 2000),
	} {
		if drawing, err := readDrawing(svg, 100); err == nil {
			t.Errorf("%s was drawn: %+v", name, drawing)
		}
	}
	drawing, err := readDrawing(`<circle cx='9' cy='9' r='4' onclick='x()' style='fill:url(#a)' transform='matrix(1 0 0 1 0 0)' filter='url(#b)'/><script>1</script>`, 100)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Mark{{Shape: "circle", Numbers: map[string]float64{"cx": 9, "cy": 9, "r": 4}}}; !reflect.DeepEqual(drawing.Marks, want) {
		t.Errorf("kept %+v", drawing.Marks)
	}
	if many, err := readDrawing(strings.Repeat(`<line x2='9'/>`, maxDrawingMarks+20), 100); err != nil || len(many.Marks) != maxDrawingMarks {
		t.Errorf("a crowded drawing kept %d marks, %v", len(many.Marks), err)
	}
}

func FuzzReadDrawing(f *testing.F) {
	for _, seed := range []string{
		`<line x1='1' y1='2' x2='3' y2='4'/>`, `<g transform='rotate(1)'><g><g><g><g><circle r='1' cx='1' cy='1'/></g></g></g></g></g>`,
		`<text x='1'>a<b>c</b></text>`, `<clock cx='1' cy='1' r='20' time='24:00' from='1:00'/>`, `<path d='M1e9,1'/>`, `</svg><svg>`, `<!--`, `<![CDATA[`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, svg string) {
		drawing, err := readDrawing(svg, 100)
		if err != nil {
			return
		}
		count := 0
		var check func([]Mark, int)
		check = func(marks []Mark, depth int) {
			if depth > maxDrawingDepth && len(marks) > 0 {
				t.Fatal("groups are nested too deeply")
			}
			for _, mark := range marks {
				count++
				if _, known := shapeNumbers[mark.Shape]; !known && !slices.Contains([]string{"path", "polyline", "polygon", "group"}, mark.Shape) {
					t.Fatalf("an unknown shape: %q", mark.Shape)
				}
				if strings.ContainsAny(mark.Path+mark.Points+mark.Transform+mark.Time+mark.From+mark.To, "<>&:;'\"") && mark.Time+mark.From+mark.To == "" {
					t.Fatalf("markup got through: %+v", mark)
				}
				check(mark.Marks, depth+1)
			}
		}
		check(drawing.Marks, 0)
		if count > maxDrawingMarks || count == 0 {
			t.Fatalf("%d marks", count)
		}
		if _, err := json.Marshal(drawing); err != nil {
			t.Fatal(err)
		}
	})
}

// Figures are about this owner's days, tasks and people, one of a kind. What
// cannot be drawn is left out rather than guessed at.
func TestFiguresAreAboutThisOwner(t *testing.T) {
	planning := planningContext() // Thursday, March 5, 2026
	planning.Snapshot = planningSnapshot()
	planning.Snapshot.Plans.ReachableHours = []SnapshotReachable{{Contact: "contact_01"}}
	for name, test := range map[string]struct {
		show []modelFigure
		want []Figure
	}{
		"days and whose hours": {
			[]modelFigure{{Kind: "days", FirstDay: "2026-03-05", LastDay: "2026-03-08", HoursOf: "contact_01", From: "09:00", To: "17:00"}},
			[]Figure{{Kind: "days", Number: 1, FirstDay: "2026-03-05", LastDay: "2026-03-08", HoursOf: "contact_01"}},
		},
		"days gone by, more than can be seen, and someone unknown": {
			[]modelFigure{{Kind: "days", FirstDay: "2026-03-01", LastDay: "2026-05-01", HoursOf: "contact_09", From: "09:00", To: "17:00"}},
			[]Figure{{Kind: "days", Number: 1, FirstDay: "2026-03-05", LastDay: "2026-04-15", From: "09:00", To: "17:00"}},
		},
		"hours past midnight": {
			[]modelFigure{{Kind: "days", FirstDay: "2026-03-05", LastDay: "2026-03-05", From: "22:00", To: "06:00"}},
			[]Figure{{Kind: "days", Number: 1, FirstDay: "2026-03-05", LastDay: "2026-03-05", From: "22:00", To: "06:00"}},
		},
		"no hours at all": {
			[]modelFigure{{Kind: "days", FirstDay: "2026-03-05", LastDay: "2026-03-05", From: "09:00", To: "09:00"}},
			[]Figure{{Kind: "days", Number: 1, FirstDay: "2026-03-05", LastDay: "2026-03-05"}},
		},
		"only days gone by": {[]modelFigure{{Kind: "days", FirstDay: "2026-03-01", LastDay: "2026-03-04"}}, nil},
		"no days":           {[]modelFigure{{Kind: "days", FirstDay: "tomorrow", LastDay: "friday"}}, nil},
		"tasks once each, and none made up": {
			[]modelFigure{{Kind: "tasks", TaskIDs: []string{"task_flexible_01", "task_flexible_01", "task_unknown"}}},
			[]Figure{{Kind: "tasks", Number: 1, TaskIDs: []string{"task_flexible_01"}}},
		},
		"no task of theirs": {[]modelFigure{{Kind: "tasks", TaskIDs: []string{"task_unknown"}}}, nil},
		"as many as it likes, each by its place": {
			[]modelFigure{{Kind: "tasks", TaskIDs: []string{"task_flexible_01"}}, {Kind: "video"}, {Kind: "tasks", TaskIDs: []string{"task_flexible_01"}}},
			[]Figure{{Kind: "tasks", Number: 1, TaskIDs: []string{"task_flexible_01"}}, {Kind: "tasks", Number: 3, TaskIDs: []string{"task_flexible_01"}}},
		},
		"a drawing": {
			[]modelFigure{{Kind: "drawing", Height: 90, SVG: "<line x2='9' y2='9'/>", Caption: "A line"}},
			[]Figure{{Kind: "drawing", Number: 1, Caption: "A line", Drawing: &Drawing{Height: 90, Marks: []Mark{{Shape: "line", Numbers: map[string]float64{"x1": 0, "y1": 0, "x2": 9, "y2": 9}}}}}},
		},
		"nothing in the drawing": {[]modelFigure{{Kind: "drawing", Height: 90, SVG: "<script/>"}}, nil},
		"an unknown kind":        {[]modelFigure{{Kind: "video"}}, nil},
	} {
		got, shown := drawable(planning, test.show)
		if !reflect.DeepEqual(got, test.want) || len(shown) != len(got) {
			t.Errorf("%s: drew %+v from %d as written, want %+v", name, got, len(shown), test.want)
		}
	}
}

// answered runs one message past a model that replies with this.
func answered(t *testing.T, reply string, change func(*MessageRequest)) (MessageResponse, *fakeProvider) {
	t.Helper()
	st, device := testStoreAndDevice(t)
	fake := &fakeProvider{responses: []provider.Response{{Text: reply}}}
	service := New(fake, st)
	service.now = fixedNow
	request := MessageRequest{SchemaVersion: SchemaVersion, Message: "What does tomorrow look like?", Context: planningContext()}
	if change != nil {
		change(&request)
	}
	response, err := service.HandleMessage(context.Background(), device, request)
	if err != nil {
		t.Fatal(err)
	}
	return response, fake
}

func TestAnAnswerComesWithItsFigures(t *testing.T) {
	const reply = `{"schema_version":"v1","recommended_action":"answer_only","target":null,"show":[{"kind":"tasks","task_ids":["task_flexible_01"]},{"kind":"drawing","height":60,"svg":"<circle cx='30' cy='30' r='9'/>","caption":"The moon"}],"answer":"One task is left."}`
	response, _ := answered(t, reply, nil)
	if response.Answer != "One task is left." || len(response.Figures) != 2 || response.Figures[1].Drawing == nil {
		t.Fatalf("answered %+v", response)
	}
	// They come back with the next message as the model wrote them.
	_, fake := answered(t, reply, func(request *MessageRequest) {
		request.Earlier = []EarlierExchange{{Asked: "What is left?", Answered: response.Answer, Shown: response.Shown}}
	})
	if earlier := fake.requests[0].Earlier; len(earlier) != 1 || !strings.Contains(earlier[0].Assistant, `"task_ids":["task_flexible_01"]`) || !strings.Contains(earlier[0].Assistant, "circle cx='30'") {
		t.Errorf("the model was given %+v", earlier)
	}
}

// Asked for a drawing, a model may give just that. The server took it for no
// answer, and threw the drawing away with it.
func TestADrawingAloneIsAnAnswer(t *testing.T) {
	const moon = `{"schema_version":"v1","recommended_action":"answer_only","target":null,"show":[{"kind":"drawing","height":60,"svg":"<circle cx='30' cy='30' r='9' fill='white'/>","caption":"The moon"}],"answer":""}`
	response, _ := answered(t, moon, nil)
	if response.Answer != "" || len(response.Figures) != 1 || !slices.Equal(response.Figures[0].Drawing.Marks[0].Tones, []string{"paper"}) {
		t.Fatalf("answered %+v", response)
	}
	_, fake := answered(t, moon, func(request *MessageRequest) {
		request.Earlier = []EarlierExchange{{Asked: "Draw the moon", Shown: response.Shown}, {Asked: "And?"}}
	})
	if earlier := fake.requests[0].Earlier; len(earlier) != 1 || earlier[0].User != "Draw the moon" {
		t.Errorf("the model was reminded of %+v", earlier)
	}
	if response, _ := answered(t, `{"schema_version":"v1","recommended_action":"answer_only","target":null,"show":[],"answer":""}`, nil); response.Answer != "I have no answer to that." {
		t.Errorf("nothing at all was answered with %q", response.Answer)
	}
}

// A suggested time has a card, with its task on it. A figure of just that task
// would say it again; one of several tasks says more.
func TestASuggestedTimeIsNotListedAgain(t *testing.T) {
	for shown, want := range map[string]int{`"task_flexible_01"`: 0, `"task_flexible_01","task_other"`: 1} {
		response, _ := answered(t, `{"schema_version":"v1","recommended_action":"propose_place_task","target":{"task_id":"task_flexible_01"},"show":[{"kind":"tasks","task_ids":[`+shown+`]}],"answer":"How about this?"}`, func(request *MessageRequest) {
			request.Context.Tasks = append(request.Context.Tasks, TaskContext{TaskID: "task_other", DurationMinutes: 30})
		})
		if response.Result != ResultProposal || len(response.Figures) != want {
			t.Errorf("%s: answered %+v", shown, response)
		}
	}
}

// The words beside a suggested time never offer another one, of the same length
// and at another hour. Whatever else a model says of a time is left as it is.
func TestTheWordsAgreeWithTheSuggestedTime(t *testing.T) {
	// The task fits today from 10:00 to 10:30 AM, New York time.
	const corrected = "I suggest Thu Mar 5, 10:00 AM to 10:30 AM for [task_flexible_01]. It waits until you accept or decline it."
	for said, want := range map[string]string{
		"How about 10 to 10:30 AM?":                                   "",
		"Tomorrow from 8 to 8:30 PM is free.":                         corrected,
		"[task_flexible_01] is suggested for 3 to 3:30 PM.":           corrected,
		"Somewhere between 9 AM and noon fits best.":                  "",
		"There is room for it this morning, before your 11 AM event.": "",
		"Instead of 3 to 3:30 PM, how about 10 AM?":                   "",
		"You are likely awake from 9 AM to 11 PM.":                    "",
	} {
		reply, _ := json.Marshal(map[string]any{"schema_version": "v1", "recommended_action": "propose_place_task", "target": map[string]any{"task_id": "task_flexible_01"}, "show": []any{}, "answer": said})
		response, _ := answered(t, string(reply), nil)
		if want == "" {
			want = said
		}
		if response.Result != ResultProposal || response.Answer != want {
			t.Errorf("%q was said as %q", said, response.Answer)
		}
	}
}

func TestAnOwnerMayWantWordsOnly(t *testing.T) {
	response, fake := answered(t, `{"schema_version":"v1","recommended_action":"answer_only","target":null,"show":[{"kind":"tasks","task_ids":["task_flexible_01"]}],"answer":"One task is left."}`, func(request *MessageRequest) {
		request.WordsOnly = true
	})
	if response.Answer != "One task is left." || len(response.Figures) != 0 || response.Shown != nil {
		t.Errorf("answered %+v", response)
	}
	if !strings.Contains(fake.requests[0].System, "the owner wants words only") || strings.Contains(fake.requests[0].System, "two clocks") {
		t.Error("the model was not told that figures are unwanted")
	}
}

// Without a forecast the owner hears why, and what would bring one.
func TestNoForecastIsExplained(t *testing.T) {
	for want, rhythm := range map[string]SnapshotRhythm{
		"No sleep is recorded yet, so there is no forecast to find a time with. It needs at least 7 nights of sleep records.":       {Status: "empty", Freshness: "withheld"},
		"There is no forecast to find a time with yet. It needs at least 7 nights of sleep records, and they cannot be too uneven.": {Status: "refused", Freshness: "withheld"},
		"Your newest sleep record is too old to find a time from. Record your latest sleep, and ask again.":                         {Status: "estimated", Freshness: "withheld"},
	} {
		response, _ := answered(t, `{"schema_version":"v1","recommended_action":"propose_place_task","target":{"task_id":"task_flexible_01"},"show":[],"answer":"How about this?"}`, func(request *MessageRequest) {
			request.Context.Availability, request.Context.Snapshot = nil, planningSnapshot()
			request.Context.Snapshot.Rhythm = rhythm
		})
		if response.Answer != want {
			t.Errorf("%s: answered %q", rhythm.Status, response.Answer)
		}
	}
}

// A label can tell someone what to take as well as a sentence can.
func TestWhatADrawingSaysIsScreened(t *testing.T) {
	for name, drawn := range map[string]string{
		"a label":   `{"kind":"drawing","height":60,"svg":"<text x='5' y='20'>Take 3 mg of melatonin</text>","caption":"Tonight"}`,
		"a caption": `{"kind":"drawing","height":60,"svg":"<circle cx='30' cy='30' r='9'/>","caption":"Take 3 mg of melatonin at 9 PM"}`,
	} {
		response, _ := answered(t, `{"schema_version":"v1","recommended_action":"answer_only","target":null,"show":[`+drawn+`],"answer":"Here is your evening."}`, nil)
		if response.Result != ResultRefused || response.Answer != agentpolicy.MedicalRefusal || len(response.Figures) != 0 {
			t.Errorf("%s got through: %+v", name, response)
		}
	}
}

// A model never learns a name. It writes the id where one belongs, and the
// owner's computer puts the name there, so an id only this server knows of must
// not be left in an answer.
func TestNamesAreLeftToTheOwnersComputer(t *testing.T) {
	planning := planningContext()
	planning.Snapshot = planningSnapshot()
	planning.Snapshot.Plans.ReachableHours = []SnapshotReachable{{Contact: "contact_01"}}
	planning.FixedEvents = append(planning.FixedEvents, FixedEventContext{EventID: "event_003", StartAt: planning.Now.Add(3e12), EndAt: planning.Now.Add(6e12)})
	for written, want := range map[string]string{
		"[task_flexible_01] fits before [event_003].":             "[task_flexible_01] fits before [event_003].",
		"Do task_flexible_01 first, then ring `contact_01`.":      "Do [task_flexible_01] first, then ring [contact_01].",
		"Move [task_1234abcd], [event_999] or call contact_07.":   "Move a task, an event or call someone.",
		"[ event_003 ] is on Thursday, and [`task_flexible_01`].": "[event_003] is on Thursday, and [task_flexible_01].",
		"Your task list has a multi_task entry.":                  "Your task list has a multi_task entry.",
	} {
		if got := withNames(written, planning); got != want {
			t.Errorf("%q became %q, want %q", written, got, want)
		}
	}
}
