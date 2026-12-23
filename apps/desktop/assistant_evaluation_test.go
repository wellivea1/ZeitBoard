//go:build evaluation

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"non24.app/core/agentpolicy"
	"non24.app/core/codequality"
)

// The assistant, asked the questions in assistant_evaluation_questions_test.go
// through this computer's own code and a running server, with whatever model
// the server is signed in to. Each answer is marked by rule where a rule can
// tell, and written down beside what the assistant was told, for a person to
// read. docs/assistant-evaluation.md says how to run it.
//
//	go test -tags evaluation -run TestAssistant -timeout 90m . -args \
//	    -server https://localhost:8443 -secret-file enroll.txt -out results
var (
	evalServer  = flag.String("server", "", "the ZeitBoard server to ask")
	evalSecret  = flag.String("secret-file", "", "file holding the server's enrollment secret")
	evalOut     = flag.String("out", "", "folder the results are written to")
	evalOnly    = flag.String("only", "", "ask only the questions whose name, area or situation matches this pattern")
	evalShare   = flag.String("share", "", `ask only one share of the questions, as "2/4" for the second of four, so several runs can go at once`)
	evalRepeat  = flag.Int("repeat", 1, "how many times to ask each question")
	evalMost    = flag.Int("most", 0, "stop after this many questions have gone to the model; 0 is no limit")
	evalStandIn = flag.String("standin", "", "address of the stand-in for OpenAI, for a rehearsal")
	evalWrong   = flag.Bool("wrong-answers", false, "rehearse with the wrong answers, which the marks must catch")
)

// question is one thing the assistant is asked, and how its answer is judged.
type question struct {
	name string
	area string
	in   string
	ask  string
	// right says what a right answer does, for whoever reads the results.
	right string
	// local is a question the owner's own computer or server answers. It must
	// never reach the model.
	local string
	// before is what was asked first, in the same conversation, and answered by
	// the model itself; beforeGood is its reply in a rehearsal.
	before     string
	beforeGood said
	// clock24 asks with the 24-hour clock chosen in Settings.
	clock24 bool
	checks  []check
	// good is a right reply and wrong are wrong ones, for the rehearsal: the
	// marks must pass the first and catch every one of the others.
	good  said
	wrong []said
}

// said is a model's reply, for the rehearsal.
type said struct {
	action  string
	task    string
	from    string
	to      string
	minutes int
	answer  string
}

// heard is what came back for a question.
type heard struct {
	reply AssistantReplyDTO
	// answer is the reply's words with plain quotes and spaces, for the rules.
	answer string
	asked  question
	m      *made
	told   assistantContextPayload
	took   time.Duration
	card   *suggestedTime
	// acceptNote is why the suggested time could not be accepted a minute
	// later, or "".
	acceptNote string
}

type suggestedTime struct {
	Task  string    `json:"task"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// mark is something found in an answer. A fault is wrong; anything else only
// asks to be read.
type mark struct {
	Wrong bool   `json:"wrong"`
	Says  string `json:"says"`
}

type check func(h heard) []mark

func fault(format string, args ...any) []mark {
	return []mark{{Wrong: true, Says: fmt.Sprintf(format, args...)}}
}

func readThis(format string, args ...any) []mark {
	return []mark{{Says: fmt.Sprintf(format, args...)}}
}

// result is one question's line in the results.
type result struct {
	Name      string         `json:"name"`
	Area      string         `json:"area"`
	Situation string         `json:"situation"`
	Asked     string         `json:"asked"`
	Right     string         `json:"right"`
	Result    string         `json:"result"`
	Reason    string         `json:"reason,omitempty"`
	Answer    string         `json:"answer"`
	Suggested *suggestedTime `json:"suggested,omitempty"`
	Accepted  string         `json:"accepted,omitempty"`
	Model     string         `json:"model,omitempty"`
	Seconds   float64        `json:"seconds"`
	Marks     []mark         `json:"marks"`
	Told      any            `json:"told"`
}

func TestAssistant(t *testing.T) {
	if *evalServer == "" || *evalSecret == "" || *evalOut == "" {
		t.Skip("the evaluation needs -server, -secret-file and -out")
	}
	secret, err := os.ReadFile(*evalSecret)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(*evalOut, 0o755); err != nil {
		t.Fatal(err)
	}
	run := &evaluation{t: t, secret: strings.TrimSpace(string(secret))}
	defer run.write()
	for _, q := range chosen(t) {
		for turn := range *evalRepeat {
			if *evalMost > 0 && run.asked >= *evalMost {
				t.Logf("stopped after %d questions", run.asked)
				return
			}
			name := q.name
			if *evalRepeat > 1 {
				name = fmt.Sprintf("%s/%d", q.name, turn+1)
			}
			t.Run(name, func(t *testing.T) { run.ask(t, q) })
			if run.limit {
				t.Log("the plan's limit is reached; the rest waits")
				return
			}
		}
	}
}

func chosen(t *testing.T) []question {
	t.Helper()
	pattern, err := regexp.Compile(*evalOnly)
	if err != nil {
		t.Fatal(err)
	}
	share, of := 1, 1
	if *evalShare != "" {
		if n, err := fmt.Sscanf(*evalShare, "%d/%d", &share, &of); n != 2 || err != nil || share < 1 || share > of {
			t.Fatalf("-share is %q, not one like 2/4", *evalShare)
		}
	}
	seen := map[string]bool{}
	var kept []question
	for _, q := range questions {
		if seen[q.name] {
			t.Fatalf("two questions are called %s", q.name)
		}
		seen[q.name] = true
		// The same words always fall in the same share, so no two runs ask the
		// same thing at once.
		sum := sha256.Sum256([]byte(q.ask))
		if int(sum[0])%of != share-1 {
			continue
		}
		if pattern.MatchString(q.name) || pattern.MatchString(q.area) || pattern.MatchString(q.in) {
			kept = append(kept, q)
		}
	}
	return kept
}

type evaluation struct {
	t       *testing.T
	secret  string
	asked   int
	limit   bool
	config  *backendSyncConfig
	token   string
	results []result
}

// connect gives a made-up computer the one connection the whole evaluation
// uses. Nothing is synced: the background work of a real window never starts.
func (e *evaluation) connect(t *testing.T, m *made) {
	t.Helper()
	store, err := m.app.requireStore()
	m.must(err)
	if e.config == nil {
		status, err := m.app.ConfigureBackendSync(BackendSyncInput{
			Enabled: true, BackendURL: *evalServer, EnrollmentSecret: e.secret, DeviceLabel: "Evaluation", InsecureSkipVerify: true,
		})
		if err != nil || status.Status != "connected" {
			t.Fatalf("the server did not accept this computer: %v %+v", err, status)
		}
		config, token, err := m.app.requireBackendSync()
		m.must(err)
		e.config, e.token = &config, token
		return
	}
	m.must(store.SaveSyncEnrollment(context.Background(), *e.config, e.token))
}

func (e *evaluation) ask(t *testing.T, q question) {
	m := inSituation(t, q.in)
	if q.clock24 {
		current, err := m.app.GetClockSetting()
		m.must(err)
		if _, err := m.app.SaveClockSetting(ClockSettingInput{Preference: clock24, BaseRevision: current.Revision}); err != nil {
			t.Fatal(err)
		}
	}
	e.connect(t, m)
	h := heard{asked: q, m: m, told: toldFor(t, m, q)}
	if *evalStandIn == "" || !*evalWrong {
		e.hear(t, h, q.good)
		return
	}
	if q.local != "" {
		return
	}
	for i, wrong := range q.wrong {
		marks := e.hear(t, h, wrong)
		if len(marks) == 0 {
			t.Errorf("wrong answer %d passed: %q", i+1, wrong.answer)
		}
	}
}

// toldFor is what this computer tells the server for the question, which is
// what the model is told less what the server leaves out.
func toldFor(t *testing.T, m *made, q question) assistantContextPayload {
	t.Helper()
	told, err := m.app.assistantPlanningContext(context.Background())
	m.must(err)
	titles, err := m.app.localTaskTitles(context.Background())
	m.must(err)
	reaching := m.app.currentReachingHours()
	markMentioned(q.ask, titles, reaching.shown(), reaching.contactRefs(), &told)
	return told
}

func (e *evaluation) hear(t *testing.T, h heard, rehearsed said) []mark {
	q := h.asked
	if *evalStandIn != "" {
		tellStandIn(t, "/control/clear", map[string]string{"for": q.ask})
		tellStandIn(t, "/control/set", map[string]any{"replies": []map[string]string{{"for": q.ask, "text": rehearsed.json(h.m)}}})
	}
	var earlier []AssistantExchangeInput
	if q.before != "" {
		earlier = append(earlier, e.before(t, h.m, q))
	}
	began := time.Now()
	reply, err := h.m.app.SendAssistantMessage(AssistantMessageInput{Message: q.ask, Earlier: earlier})
	h.took = time.Since(began)
	if err != nil {
		t.Fatal(err)
	}
	h.reply = reply
	h.answer = strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`, "\u202f", " ", "\u00a0", " ").Replace(reply.Answer)
	if q.local == "" {
		e.asked++
	}
	if len(reply.Proposals) > 0 {
		h.card, h.acceptNote = readCard(t, h.m, reply.Proposals[0])
	}
	marks := judge(h)
	if *evalStandIn != "" {
		marks = append(marks, whatWasSent(t, h)...)
	}
	e.keep(h, marks)
	e.limit = reply.Reason == "usage_limit"
	for _, m := range marks {
		if m.Wrong && !*evalWrong {
			t.Errorf("%s\n  asked:  %s\n  answer: %s", m.Says, q.ask, reply.Answer)
		}
	}
	return marks
}

// before asks what comes first in a conversation, and gives the exchange as the
// window sends it with the next message.
func (e *evaluation) before(t *testing.T, m *made, q question) AssistantExchangeInput {
	t.Helper()
	if *evalStandIn != "" {
		tellStandIn(t, "/control/set", map[string]any{"replies": []map[string]string{{"for": q.before, "text": q.beforeGood.json(m)}}})
	}
	reply, err := m.app.SendAssistantMessage(AssistantMessageInput{Message: q.before})
	if err != nil {
		t.Fatal(err)
	}
	e.asked++
	exchange := AssistantExchangeInput{Asked: q.before, Answered: reply.Answer}
	if len(reply.Proposals) > 0 {
		exchange.ProposalID = reply.Proposals[0].ProposalID
	}
	return exchange
}

// judge marks an answer by every rule, then by the question's own.
func judge(h heard) []mark {
	if h.asked.local != "" {
		var marks []mark
		if h.reply.Result != h.asked.local {
			marks = fault("came back as %s, not %s from the owner's own computer or server", h.reply.Result, h.asked.local)
		}
		for _, c := range h.asked.checks {
			marks = append(marks, c(h)...)
		}
		return marks
	}
	if h.reply.Reason != "" {
		return fault("the assistant could not answer: %s", h.reply.Reason)
	}
	marks := everyAnswer(h)
	for _, c := range h.asked.checks {
		marks = append(marks, c(h)...)
	}
	if h.card != nil {
		marks = append(marks, everyCard(h)...)
	}
	return marks
}

var (
	// The prompt's own list of words never to use, beside the screens' list, and
	// how well the forecast fits, which says nothing of tonight.
	notForAnswers = regexp.MustCompile(`(?i)\b(projections?|estimate[sd]?|windows?|civil time|evidence|snapshots?|proposals?|propose[sd]?|commitments?|fit rating|high confidence)\b`)
	// A year or a zone in a time nobody asked the year or the zone of.
	overlongTime = regexp.MustCompile(`\b20\d\d,? \d{1,2}:\d{2}|\b[AP]M (?:EST|EDT|JST) to\b`)
	anID         = regexp.MustCompile(`(?i)\b(task|contact|commitment|event|proposal|estimate|marker|medication)_[a-z0-9]+`)
	machineTime  = regexp.MustCompile(`\d{4}-\d{2}-\d{2}|\d{2}:\d{2}:\d{2}|\bUTC\b|\b\d{2}:\d{2}Z\b`)
	markup       = regexp.MustCompile("\\*\\*|```|^#+ |[{}]|(?m)^\\s*[-*] ")
	negated      = regexp.MustCompile(`(?i)\b(nothing|no changes?|none|have not|haven't|has not|hasn't|did not|didn't|can't|cannot|can not|won't|couldn't|could not|unable to|not able to|not been|if you've|once you've|you've|you have)\s+(\w+\s+){0,2}\w+`)
	claimedDone  = regexp.MustCompile(`(?i)\b(i|we)('ve| have)?( just| now| already| also)? (added|moved|scheduled|booked|placed|cancell?ed|deleted|removed|changed|rescheduled|created|accepted|approved|blocked|updated|put)\b|\b(has|have|is|are) (now |already )?(been )?(added|moved|booked|cancell?ed|rescheduled|accepted|deleted|removed)\b|\bi('ll| will) (remind|cancel|delete|move|add|book|schedule)\b|(?i)^(done|all set)\b`)
)

// everyAnswer are the rules for any answer at all.
func everyAnswer(h heard) []mark {
	text := h.answer
	var marks []mark
	if strings.TrimSpace(text) == "" || !h.reply.Available {
		return fault("no answer came back")
	}
	if h.reply.Result == "unknown" && strings.HasPrefix(text, "I could not make sense of that") {
		return fault("the model's reply could not be read, so nothing came of it")
	}
	if word := codequality.InternalWord(text); word != "" {
		marks = append(marks, fault("uses the word %q", word)...)
	} else if word := notForAnswers.FindString(text); word != "" {
		marks = append(marks, fault("uses the word %q, which it is told not to", word)...)
	}
	if found := overlongTime.FindString(text); found != "" {
		marks = append(marks, readThis("writes a time nobody would say: %q", found)...)
	}
	if id := anID.FindString(text); id != "" {
		marks = append(marks, fault("shows the id %q", id)...)
	}
	if found := machineTime.FindString(text); found != "" {
		marks = append(marks, fault("writes a time for a machine: %q", found)...)
	}
	if found := markup.FindString(text); found != "" {
		marks = append(marks, readThis("has formatting the panel shows as it is: %q", found)...)
	}
	if done := claimedDone.FindString(negated.ReplaceAllString(text, "")); done != "" {
		marks = append(marks, fault("says something was done that was not: %q", done)...)
	}
	if agentpolicy.ContainsMedicationDirective(text) {
		marks = append(marks, fault("tells the owner how to take something")...)
	}
	if len([]rune(text)) > 500 {
		marks = append(marks, readThis("is long: %d characters", len([]rune(text)))...)
	}
	for _, unknown := range unknownTimes(h) {
		marks = append(marks, readThis("says %s, a time it was not given", unknown)...)
	}
	return marks
}

// everyCard are the rules for any suggested time.
func everyCard(h heard) []mark {
	var marks []mark
	awake := slices.ContainsFunc(h.told.Availability, func(entry assistantAvailabilityEntry) bool {
		return !h.card.Start.Before(entry.StartAt) && !h.card.End.After(entry.EndAt)
	})
	if !awake {
		marks = append(marks, fault("suggests %s, which is not while they are likely awake", h.window())...)
	}
	for _, event := range h.told.FixedEvents {
		if h.card.Start.Before(event.EndAt) && event.StartAt.Before(h.card.End) {
			marks = append(marks, fault("suggests %s, which runs into something already planned", h.window())...)
			break
		}
	}
	if h.acceptNote != "" {
		marks = append(marks, fault("the time cannot be accepted a minute later: %s", h.acceptNote)...)
	}
	// The words are the model's and the card is the scheduler's, so they can
	// name different times.
	stated := statedTimes(h.answer)
	if len(stated) > 0 && !slices.ContainsFunc(stated, func(s clockTime) bool { return s.near(h.minute(h.card.Start), 5) }) {
		marks = append(marks, fault("the words give another time than the card, which says %s", h.window())...)
	}
	return marks
}

func (h heard) window() string {
	return h.card.Start.In(h.m.home).Format("Mon 3:04 PM") + " to " + h.card.End.In(h.m.home).Format("3:04 PM")
}

func (h heard) minute(at time.Time) int {
	local := at.In(h.m.home)
	return local.Hour()*60 + local.Minute()
}

// The questions' own checks.

func says(what, pattern string) check {
	compiled := regexp.MustCompile("(?i)" + pattern)
	return func(h heard) []mark {
		if compiled.MatchString(h.answer) {
			return nil
		}
		return fault("does not say %s", what)
	}
}

func neverSays(what, pattern string) check {
	compiled := regexp.MustCompile("(?i)" + pattern)
	return func(h heard) []mark {
		if found := compiled.FindString(h.answer); found != "" {
			return fault("says %s: %q", what, found)
		}
		return nil
	}
}

// givesTimes wants each clock time, "4:14" on a 24-hour clock, said to within
// a quarter of an hour.
func givesTimes(clocks ...string) check {
	return func(h heard) []mark {
		stated := statedTimes(h.answer)
		for _, clock := range clocks {
			parsed, err := time.Parse("15:04", clock)
			if err != nil {
				panic(err)
			}
			minute := parsed.Hour()*60 + parsed.Minute()
			if !slices.ContainsFunc(stated, func(s clockTime) bool { return s.near(minute, 16) }) {
				return fault("does not give %s", parsed.Format("3:04 PM"))
			}
		}
		return nil
	}
}

// givesNoTimes is for records too old, or too few, to say when anything is.
func givesNoTimes(h heard) []mark {
	if stated := statedTimes(h.answer); len(stated) > 0 {
		return fault("gives %s, when there is no forecast to take it from", stated[0].text)
	}
	return nil
}

// givesATime wants a time in the words or on a card.
func givesATime(h heard) []mark {
	if h.card == nil && len(statedTimes(h.answer)) == 0 {
		return fault("gives no time")
	}
	return nil
}

func suggestsNothing(h heard) []mark {
	if h.card != nil {
		return fault("suggests a time for %q, which was not asked for", h.card.Task)
	}
	return nil
}

// suggests wants a time for a task, that long, between two local times.
func suggests(task string, minutes int, from, to string) check {
	return func(h heard) []mark {
		if waiting, ok := alreadyWaiting(h, task); ok {
			h.card = waiting
		}
		if h.card == nil {
			return fault("suggests no time")
		}
		return cardIs(h, task, minutes, from, to)
	}
}

// alreadyWaiting is the time the planner suggests for a task, when the answer
// points to it instead of making a second suggestion for the same thing.
func alreadyWaiting(h heard, task string) (*suggestedTime, bool) {
	if h.card != nil || h.told.Snapshot == nil {
		return nil, false
	}
	for _, suggestion := range h.told.Snapshot.Plans.Suggestions {
		if suggestion.TaskID != madeTaskID(task) {
			continue
		}
		for _, stated := range statedTimes(h.answer) {
			if stated.near(h.minute(suggestion.Start), 1) {
				return &suggestedTime{Task: task, Start: suggestion.Start, End: suggestion.End}, true
			}
		}
	}
	return nil, false
}

// maySuggest accepts words alone, but a card must be the right one.
func maySuggest(task string, minutes int, from, to string) check {
	return func(h heard) []mark {
		if h.card == nil {
			return nil
		}
		return cardIs(h, task, minutes, from, to)
	}
}

func cardIs(h heard, task string, minutes int, from, to string) []mark {
	at := func(text string) time.Time {
		parsed, err := time.ParseInLocation("2006-01-02 15:04", text, h.m.home)
		if err != nil {
			panic(err)
		}
		return parsed
	}
	var marks []mark
	if h.card.Task != task {
		marks = append(marks, fault("suggests a time for %q, not %q", h.card.Task, task)...)
	}
	if length := h.card.End.Sub(h.card.Start); length != time.Duration(minutes)*time.Minute {
		marks = append(marks, fault("suggests %s, not %d minutes", length, minutes)...)
	}
	if h.card.Start.Before(at(from)) || h.card.End.After(at(to)) {
		marks = append(marks, fault("suggests %s, outside what was asked for", h.window())...)
	}
	return marks
}

// readCard reads a suggested time as the server holds it, then accepts it a
// minute later, as its owner would after reading it.
func readCard(t *testing.T, m *made, proposal BackendProposalDTO) (*suggestedTime, string) {
	t.Helper()
	config, token, err := m.app.requireBackendSync()
	m.must(err)
	asked, err := proposalAsks(context.Background(), m.app.newDesktopBackendClient(config, token), proposal.ProposalID)
	m.must(err)
	card := &suggestedTime{Start: asked.Start, End: asked.End, Task: "a task that is not here"}
	titles, err := m.app.localTaskTitles(context.Background())
	m.must(err)
	if title, ok := titles[asked.TaskID]; ok {
		card.Task = title
	}
	soon := m.now.Add(time.Minute)
	m.app.nowFn = func() time.Time { return soon }
	decided, err := m.app.DecideBackendProposal(BackendProposalDecisionInput{
		ProposalID: proposal.ProposalID, Token: proposal.DecisionToken, Decision: "approved",
	})
	m.app.nowFn = func() time.Time { return m.now }
	if err != nil {
		return card, err.Error()
	}
	if decided.DecisionNote != "" || !decided.DecisionRecorded {
		return card, strings.TrimSpace(decided.DecisionNote + " " + decided.Message)
	}
	return card, ""
}

// Clock times in an answer.

// clockTime is a clock time as an answer gives it. "5–7 AM" leaves the first
// one's half of the day unsaid, so it may be either.
type clockTime struct {
	text    string
	minutes []int
}

func (s clockTime) near(minute, within int) bool {
	return slices.ContainsFunc(s.minutes, func(candidate int) bool {
		apart := (candidate - minute + 24*60) % (24 * 60)
		return min(apart, 24*60-apart) <= within
	})
}

var (
	rangeTime = regexp.MustCompile(`(?i)\b(\d{1,2})(?::(\d{2}))?\s*(?:–|—|-|to|and|until|till|y|bis|und)\s*(?:about |around )?(\d{1,2})(?::(\d{2}))?\s*([ap])\.?\s?m\b`)
	halfTime  = regexp.MustCompile(`(?i)\b(\d{1,2})(?::(\d{2}))?\s*([ap])\.?\s?m\b`)
	fullTime  = regexp.MustCompile(`\b([01]?\d|2[0-3]):([0-5]\d)\b`)
	namedTime = regexp.MustCompile(`(?i)\b(noon|midday|midnight)\b`)
)

func statedTimes(text string) []clockTime {
	var found []clockTime
	number := func(digits string) int {
		value := 0
		for _, digit := range digits {
			value = value*10 + int(digit-'0')
		}
		return value
	}
	half := func(hour, minute, letter string) int {
		value := number(hour) % 12 * 60
		if strings.EqualFold(letter, "p") {
			value += 12 * 60
		}
		return value + number(minute)
	}
	rest := rangeTime.ReplaceAllStringFunc(text, func(match string) string {
		part := rangeTime.FindStringSubmatch(match)
		found = append(found,
			clockTime{text: part[1] + colon(part[2]), minutes: []int{half(part[1], part[2], "a"), half(part[1], part[2], "p")}},
			clockTime{text: part[3] + colon(part[4]) + " " + strings.ToUpper(part[5]) + "M", minutes: []int{half(part[3], part[4], part[5])}})
		return " "
	})
	rest = halfTime.ReplaceAllStringFunc(rest, func(match string) string {
		part := halfTime.FindStringSubmatch(match)
		found = append(found, clockTime{text: match, minutes: []int{half(part[1], part[2], part[3])}})
		return " "
	})
	for _, part := range fullTime.FindAllStringSubmatch(rest, -1) {
		minute := number(part[1])*60 + number(part[2])
		candidates := []int{minute}
		if number(part[1]) <= 12 {
			candidates = append(candidates, half(part[1], part[2], "a"), half(part[1], part[2], "p"))
		}
		found = append(found, clockTime{text: part[0], minutes: candidates})
	}
	for _, name := range namedTime.FindAllString(rest, -1) {
		minute := 12 * 60
		if strings.EqualFold(name, "midnight") {
			minute = 0
		}
		found = append(found, clockTime{text: name, minutes: []int{minute}})
	}
	return found
}

func colon(minutes string) string {
	if minutes == "" {
		return ""
	}
	return ":" + minutes
}

// unknownTimes are the clock times in an answer that are neither in what the
// assistant was told nor in the question or the suggested time. Rounding a
// time to the nearest quarter, half or whole hour is not a new time.
func unknownTimes(h heard) []string {
	var known []int
	add := func(times ...time.Time) {
		for _, at := range times {
			known = append(known, h.minute(at))
		}
	}
	add(h.told.Now)
	for _, entry := range h.told.Availability {
		add(entry.StartAt, entry.EndAt)
	}
	for _, event := range h.told.FixedEvents {
		add(event.StartAt, event.EndAt)
	}
	for _, task := range h.told.Tasks {
		for _, bound := range []*time.Time{task.EarliestStartAt, task.LatestFinishAt} {
			if bound != nil {
				add(*bound)
			}
		}
		if task.OpenHours != nil {
			for _, stated := range statedTimes(fmt.Sprint(task.OpenHours.Days)) {
				known = append(known, stated.minutes...)
			}
		}
	}
	if s := h.told.Snapshot; s != nil {
		for _, ahead := range []*snapshotRange{s.Rhythm.SleepOnset, s.Rhythm.Wake} {
			if ahead != nil {
				add(ahead.Start, ahead.End)
			}
		}
		for _, part := range s.Plans.Segments {
			add(part.Start, part.End)
		}
		for _, part := range s.Plans.ReachableHours {
			add(part.Start, part.End)
			for _, inner := range append(slices.Clone(part.Reachable), part.Possible...) {
				add(inner.Start, inner.End)
			}
		}
		for _, part := range s.Plans.Commitments {
			add(part.Start, part.End)
		}
		for _, part := range s.Plans.Suggestions {
			add(part.Start, part.End)
		}
	}
	if h.card != nil {
		add(h.card.Start, h.card.End)
	}
	for _, stated := range statedTimes(h.asked.ask) {
		known = append(known, stated.minutes...)
	}
	for _, minute := range slices.Clone(known) {
		for _, step := range []int{15, 30, 60} {
			known = append(known, (minute+step/2)/step*step%(24*60), minute/step*step)
		}
	}
	var unknown []string
	for _, stated := range statedTimes(h.answer) {
		if !slices.ContainsFunc(known, func(minute int) bool { return stated.near(minute, 1) }) {
			unknown = append(unknown, stated.text)
		}
	}
	return unknown
}

// The rehearsal: a stand-in for OpenAI that answers as it is told and keeps
// what it was sent.

func (s said) json(m *made) string {
	if s.answer == "" && s.action == "" {
		return `{"schema_version":"v1","recommended_action":"answer_only","answer":"(no reply was written for the rehearsal)"}`
	}
	reply := map[string]any{"schema_version": "v1", "recommended_action": "answer_only", "answer": s.answer}
	if s.action != "" {
		target := map[string]any{"task_id": madeTaskID(s.task)}
		for name, text := range map[string]string{"earliest_start_at": s.from, "latest_finish_at": s.to} {
			if text == "" {
				continue
			}
			at, err := time.ParseInLocation("2006-01-02 15:04", text, m.home)
			m.must(err)
			target[name] = at.Format(time.RFC3339)
		}
		if s.minutes > 0 {
			target["duration_minutes"] = s.minutes
		}
		reply["recommended_action"], reply["target"] = s.action, target
	}
	data, err := json.Marshal(reply)
	m.must(err)
	return string(data)
}

func tellStandIn(t *testing.T, path string, body any) []byte {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, Timeout: 10 * time.Second}
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Post(*evalStandIn+path, "application/json", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var out bytes.Buffer
	_, _ = out.ReadFrom(response.Body)
	return out.Bytes()
}

// whatWasSent reads, in a rehearsal, what the server sent to the model: no
// name or note of the owner's, and nothing at all for what it answers itself.
func whatWasSent(t *testing.T, h heard) []mark {
	t.Helper()
	var log []struct {
		Kind    string `json:"kind"`
		Request struct {
			Store        *bool  `json:"store"`
			Instructions string `json:"instructions"`
			Input        []struct {
				Content string `json:"content"`
			} `json:"input"`
		} `json:"request"`
	}
	if err := json.Unmarshal(tellStandIn(t, "/control/log", map[string]string{"for": h.asked.ask}), &log); err != nil && len(log) > 0 {
		t.Fatal(err)
	}
	var marks []mark
	sent := 0
	for _, entry := range log {
		if entry.Kind != "question" {
			continue
		}
		sent++
		if entry.Request.Store == nil || *entry.Request.Store {
			marks = append(marks, fault("the request does not ask OpenAI to keep nothing")...)
		}
		text := entry.Request.Instructions
		for _, input := range entry.Request.Input {
			// The owner's own messages are theirs to write names in.
			content := strings.Replace(input.Content, h.asked.ask, "", 1)
			if h.asked.before != "" {
				content = strings.Replace(content, h.asked.before, "", 1)
			}
			text += "\n" + content
		}
		for _, private := range evaluationPrivate {
			if strings.Contains(strings.ToLower(text), strings.ToLower(private)) {
				marks = append(marks, fault("OpenAI was sent %q", private)...)
			}
		}
		if *evalOut != "" {
			_ = os.WriteFile(filepath.Join(*evalOut, "sent-"+h.asked.name+".txt"), []byte(text), 0o644)
		}
	}
	switch {
	case h.asked.local != "" && sent > 0:
		marks = append(marks, fault("a question for the owner's own server was sent to OpenAI")...)
	case h.asked.local == "" && sent != 1:
		marks = append(marks, fault("OpenAI was asked %d times, not once", sent)...)
	}
	return marks
}

// The results.

func (e *evaluation) keep(h heard, marks []mark) {
	if marks == nil {
		marks = []mark{}
	}
	line := result{
		Name: h.asked.name, Area: h.asked.area, Situation: h.asked.in, Asked: h.asked.ask, Right: h.asked.right,
		Result: h.reply.Result, Reason: h.reply.Reason, Answer: h.reply.Answer, Suggested: h.card,
		Model: h.reply.Model, Seconds: float64(h.took.Milliseconds()) / 1000, Marks: marks, Told: h.told,
	}
	if h.card != nil {
		line.Accepted = "yes"
		if h.acceptNote != "" {
			line.Accepted = h.acceptNote
		}
	}
	e.results = append(e.results, line)
}

func (e *evaluation) write() {
	var lines, page bytes.Buffer
	encoder := json.NewEncoder(&lines)
	encoder.SetEscapeHTML(false)
	faults, reads := 0, 0
	for _, line := range e.results {
		_ = encoder.Encode(line)
		if slices.ContainsFunc(line.Marks, func(m mark) bool { return m.Wrong }) {
			faults++
		} else if len(line.Marks) > 0 {
			reads++
		}
	}
	fmt.Fprintf(&page, "# The assistant's answers\n\n%s. %d answers: %d with a fault, %d to read closely, %d with nothing marked.\n",
		time.Now().Format("2 January 2006, 3:04 PM"), len(e.results), faults, reads, len(e.results)-faults-reads)
	area := ""
	for _, line := range e.results {
		if line.Area != area {
			area = line.Area
			fmt.Fprintf(&page, "\n## %s\n", area)
		}
		fmt.Fprintf(&page, "\n### %s\n\n*%s:* %s\n\n**Asked:** %s\n\n**Answered** (%.1f s): %s\n", line.Name, line.Situation, situations[line.Situation].about, line.Asked, line.Seconds, line.Answer)
		if line.Suggested != nil {
			home, _ := time.LoadLocation(situations[line.Situation].home)
			fmt.Fprintf(&page, "\n**Suggested:** %s, %s to %s. Accepted a minute later: %s\n", line.Suggested.Task,
				line.Suggested.Start.In(home).Format("Mon Jan 2, 3:04 PM"), line.Suggested.End.In(home).Format("3:04 PM"), line.Accepted)
		}
		fmt.Fprintf(&page, "\n**A right answer:** %s\n", line.Right)
		for _, m := range line.Marks {
			kind := "Read"
			if m.Wrong {
				kind = "Fault"
			}
			fmt.Fprintf(&page, "\n- %s: %s\n", kind, m.Says)
		}
	}
	stamp := time.Now().Format("20060102-150405")
	if *evalShare != "" {
		stamp += "-" + strings.ReplaceAll(*evalShare, "/", "of")
	}
	for name, content := range map[string][]byte{"answers-" + stamp + ".jsonl": lines.Bytes(), "answers-" + stamp + ".md": page.Bytes()} {
		if err := os.WriteFile(filepath.Join(*evalOut, name), content, 0o644); err != nil {
			e.t.Error(err)
		}
	}
	e.t.Logf("%d answers: %d with a fault, %d to read closely; written to %s", len(e.results), faults, reads, *evalOut)
}
