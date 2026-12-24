package assistant

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"non24.app/core/agentactions"
	"non24.app/core/agentpolicy"
	"non24.app/core/civilfmt"
	"non24.app/core/domain"
	"non24.app/core/estimation"
	"non24.app/core/scheduling"
	"non24.app/server/internal/provider"
	"non24.app/server/internal/store"
)

const (
	ResultAnswerOnly = "answer_only"
	ResultUnknown    = "unknown"
	ResultRefused    = "refused_medical"
	ResultProposal   = "proposal_pending"

	// proposalTTL is how long a suggested time waits for the owner, and so how
	// soon one may start: a time that began while they read it could not be
	// accepted.
	proposalTTL = 15 * time.Minute
	// proposalStep starts a suggested time on a quarter of an hour, as the
	// planner's own are (ADR-0078).
	proposalStep = 15 * time.Minute

	// automaticReasoning is how hard a model is asked to think when the owner
	// has not chosen (ADR-0083).
	automaticReasoning = "low"
)

// errTaskNotFound is a proposal for a task the planning context does not hold.
var errTaskNotFound = errors.New("task not found")

// errTaskLength is a time shorter or longer than its task. An accepted time is
// the whole task (ADR-0067), so such a one could only be refused later.
type errTaskLength struct{ minutes int }

func (e errTaskLength) Error() string { return fmt.Sprintf("the task takes %d minutes", e.minutes) }

type Service struct {
	llm   provider.LLM
	store *store.Store
	now   func() time.Time
}

func New(llm provider.LLM, st *store.Store) *Service {
	if llm == nil {
		llm = provider.DisabledClient{}
	}
	return &Service{
		llm:   llm,
		store: st,
		now:   func() time.Time { return time.Now().UTC() },
	}
}

// Status is the provider's as it is now: a ChatGPT sign-in comes and goes
// while the server runs.
func (s *Service) Status() provider.Status {
	return s.llm.Status()
}

// HandleMessage answers one message of the owner's.
func (s *Service) HandleMessage(ctx context.Context, device store.Device, req MessageRequest) (MessageResponse, error) {
	if err := s.takeIn(&req); err != nil {
		return MessageResponse{}, err
	}
	// What was logged of a medicine is answered on the owner's computer, which
	// has the records. Neither that nor a medical decision is for a model.
	if agentpolicy.IsMedicalDecisionPrompt(req.Message) || agentpolicy.ContainsMedicalSubject(req.Message) {
		return s.answer(ResultRefused, "answer_only", agentpolicy.MedicalRefusal), nil
	}
	if err := validatePlanningContext(req.Context); err != nil {
		return MessageResponse{}, err
	}
	if len(req.Earlier) > maxEarlierExchanges {
		return MessageResponse{}, errors.New("too many earlier exchanges")
	}
	if status := s.llm.Status(); !status.Configured {
		if status.Problem != "" {
			return s.unavailable(status.Problem), nil
		}
		return s.answer(ResultAnswerOnly, "answer_only", localFallback(req.Message, status)), nil
	}

	action, err := s.callModel(ctx, req, false)
	if reason, ok := unavailableReason(err); ok {
		return s.unavailable(reason), nil
	}
	if err != nil {
		action, err = s.callModel(ctx, req, true)
	}
	if reason, ok := unavailableReason(err); ok {
		return s.unavailable(reason), nil
	}
	if err != nil {
		return s.answer(ResultUnknown, "answer_only", "I could not make sense of that, so nothing was suggested or changed. Try asking another way."), nil
	}
	return s.give(ctx, device, req, action)
}

// takeIn checks a request's message and fills in what it left out.
func (s *Service) takeIn(req *MessageRequest) error {
	if req.SchemaVersion != SchemaVersion {
		return errors.New("unsupported schema version")
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" || utf8.RuneCountInString(req.Message) > 2000 {
		return errors.New("message is required and must be bounded")
	}
	if req.Context.ZoneID == "" {
		req.Context.ZoneID = "UTC"
	}
	if req.Context.Now.IsZero() {
		req.Context.Now = s.now()
	}
	return nil
}

// give answers with a model's reply: screened, resolved, and with its figures.
//
// The screen is keyed on what the ANSWER says rather than on what the prompt
// looked like. The previous form gated this on the prompt containing a medical
// subject, which made it unreachable: such prompts had already returned, so an
// unsolicited dosing recommendation from a harmless-looking prompt had nothing to
// catch it. A hard medication directive is refused unconditionally; softer
// decision language only counts when the answer is itself about medication or
// treatment, so ordinary scheduling replies are not falsely refused. What a
// drawing says is read with the answer: a label can tell someone to take
// something as well as a sentence can.
func (s *Service) give(ctx context.Context, device store.Device, req MessageRequest, action modelAction) (MessageResponse, error) {
	figures, shown := drawable(req.Context, action.Show)
	said := action.Answer + "\n" + figureWords(figures)
	if agentpolicy.ContainsMedicationDirective(said) ||
		(agentpolicy.ContainsMedicalSubject(said) && agentpolicy.IsUnsafeMedicalAnswer(said)) {
		return s.answer(ResultRefused, "answer_only", agentpolicy.MedicalRefusal), nil
	}
	response, err := s.resolveAction(ctx, device, req, action, len(figures) > 0)
	if err != nil || response.Answer != action.Answer || len(figures) == 0 {
		// Figures belong to the model's answer, not to one the server gives
		// instead.
		return response, err
	}
	if response.Result == ResultProposal {
		// The suggested time has a card of its own, with the task on it. A list
		// of that one task would only say it again.
		figures = slices.DeleteFunc(figures, func(figure Figure) bool {
			return figure.Kind == "tasks" && slices.Equal(figure.TaskIDs, []string{action.Target.TaskID})
		})
	}
	response.Figures = figures
	if response.Shown, err = json.Marshal(shown); err != nil {
		return MessageResponse{}, err
	}
	return response, nil
}

func (s *Service) callModel(ctx context.Context, req MessageRequest, compact bool) (modelAction, error) {
	redacted, err := buildRedactedContext(req.Context, compact)
	if err != nil {
		return modelAction{}, err
	}
	request := provider.Request{
		System:  assistantSystemPrompt(s.llm.Status(), req.WordsOnly, timesFor(req.Context).clock),
		User:    req.Message,
		Context: redacted,
		Schema:  replySchema,
		// What to ask for when the owner leaves the level to ZeitBoard.
		Reasoning: automaticReasoning,
	}
	if !compact {
		request.Earlier = s.earlierTurns(ctx, req)
	}
	resp, err := s.llm.Complete(ctx, request)
	if err != nil {
		return modelAction{}, err
	}
	action, err := parseModelAction(resp.Text)
	action.Answer = withNames(action.Answer, req.Context)
	if req.WordsOnly {
		action.Show = nil
	}
	return action, err
}

// maxEarlierExchanges is how much of a conversation goes with a message: enough
// for "the longer one" and "what about Friday instead?".
const maxEarlierExchanges = 3

// earlierTurns are the exchanges before this message as the model had them: its
// own replies as the actions they were, with the task and the time it suggested.
// One about a medicine is left out, question and answer, since no model was
// asked it.
func (s *Service) earlierTurns(ctx context.Context, req MessageRequest) []provider.Turn {
	var turns []provider.Turn
	for _, exchange := range req.Earlier {
		asked, answered := strings.TrimSpace(exchange.Asked), strings.TrimSpace(exchange.Answered)
		if asked == "" || answered == "" && len(exchange.Shown) == 0 || utf8.RuneCountInString(asked) > 2000 || utf8.RuneCountInString(answered) > 2000 ||
			answered == agentpolicy.MedicalRefusal || agentpolicy.IsMedicalDecisionPrompt(asked) || agentpolicy.ContainsMedicalSubject(asked) {
			continue
		}
		action := modelAction{SchemaVersion: SchemaVersion, RecommendedAction: "answer_only", Show: append([]modelFigure{}, readShown(exchange.Shown)...), Answer: answered}
		if suggested, ok := s.suggestedBefore(ctx, exchange.ProposalID); ok {
			action.RecommendedAction, action.Target = suggested.ActionID, suggested.target(timesFor(req.Context))
		}
		reply, err := json.Marshal(action)
		if err != nil {
			continue
		}
		turns = append(turns, provider.Turn{User: asked, Assistant: string(reply)})
	}
	return turns
}

// suggestedBefore reads a suggestion made earlier in the conversation.
func (s *Service) suggestedBefore(ctx context.Context, proposalID string) (storedProposalPayload, bool) {
	var payload storedProposalPayload
	if !contextIdentifierPattern.MatchString(proposalID) {
		return payload, false
	}
	record, err := s.store.ProposalByID(ctx, proposalID)
	if err != nil || json.Unmarshal(record.Payload, &payload) != nil {
		return payload, false
	}
	return payload, len(payload.ScheduleProposals.Proposals) == 1 && agentactions.IsScheduleProposal(payload.ActionID, agentactions.ChatAssistant)
}

// target is the time suggested, as a model names one: on the owner's own clock.
func (p storedProposalPayload) target(times ownerTimes) *modelTarget {
	proposal := p.ScheduleProposals.Proposals[0]
	start := times.local(proposal.StartAt)
	return &modelTarget{ActionTarget: ActionTarget{TaskID: proposal.TaskID}, StartAt: &start}
}

func parseModelAction(text string) (modelAction, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 64*1024 {
		return modelAction{}, errors.New("empty or oversized model output")
	}
	start := strings.IndexByte(text, '{')
	end := strings.LastIndexByte(text, '}')
	if start < 0 || end < start {
		return modelAction{}, errors.New("model output is not JSON")
	}
	var action modelAction
	dec := json.NewDecoder(strings.NewReader(text[start : end+1]))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&action); err != nil {
		return modelAction{}, err
	}
	// The schema shows a target, and a model may fill it in when it only
	// answers ({"task_id":"none"} from a ChatGPT model, for one). An answer
	// acts on nothing, so its target is dropped rather than its answer lost.
	if action.RecommendedAction == "answer_only" {
		action.Target = nil
	}
	if err := validateAction(action, agentactions.ChatAssistant); err != nil {
		return modelAction{}, err
	}
	action.Answer = safeAnswer(action.Answer)
	return action, nil
}

// validateAction accepts an answer, or a schedule proposal the surfaces it came
// from may make (the action registry decides which) with a valid target. The
// server resolves only schedule proposals; a dose or a new task waits on the
// owner's computer.
func validateAction(action modelAction, surfaces agentactions.Surface) error {
	if utf8.RuneCountInString(action.Answer) > 2000 {
		return errors.New("assistant answer is too long")
	}
	if action.SchemaVersion != SchemaVersion {
		return errors.New("unsupported action schema version")
	}
	switch {
	case action.RecommendedAction == "answer_only":
		if action.Target != nil {
			return errors.New("answer_only must not include a target")
		}
	case agentactions.IsScheduleProposal(action.RecommendedAction, surfaces):
		if action.Target == nil {
			return errors.New("proposal action requires a task target")
		}
		if err := action.Target.Validate(); err != nil {
			return fmt.Errorf("proposal target is invalid: %w", err)
		}
	default:
		return errors.New("unknown recommended action")
	}
	return nil
}

// HandleDirectProposal creates a pending proposal an agent asked for through
// either MCP endpoint; both relay here.
func (s *Service) HandleDirectProposal(ctx context.Context, device store.Device, req DirectProposalRequest) (MessageResponse, error) {
	if req.SchemaVersion != SchemaVersion {
		return MessageResponse{}, errors.New("unsupported schema version")
	}
	if !agentactions.IsScheduleProposal(req.RecommendedAction, agentactions.AnyMCP) {
		return MessageResponse{}, errors.New("direct proposal requires a propose action")
	}
	action := modelAction{
		SchemaVersion:     req.SchemaVersion,
		RecommendedAction: req.RecommendedAction,
	}
	if req.Target != nil {
		action.Target = &modelTarget{ActionTarget: *req.Target}
	}
	if err := validateAction(action, agentactions.AnyMCP); err != nil {
		return MessageResponse{}, err
	}
	if req.Context.ZoneID == "" {
		req.Context.ZoneID = "UTC"
	}
	if req.Context.Now.IsZero() {
		req.Context.Now = s.now()
	}
	if err := validatePlanningContext(req.Context); err != nil {
		return MessageResponse{}, err
	}
	return s.createPendingProposal(ctx, device, req.Context, action, "agent")
}

// resolveAction does what a reply asks for. One that shows something may say
// nothing: asked for a drawing, a model may give just that.
func (s *Service) resolveAction(ctx context.Context, device store.Device, req MessageRequest, action modelAction, shows bool) (MessageResponse, error) {
	if action.RecommendedAction == "answer_only" {
		answer := action.Answer
		if answer == "" && !shows {
			answer = "I have no answer to that."
		}
		return s.answer(ResultAnswerOnly, "answer_only", answer), nil
	}
	proposal, err := s.resolveProposal(req.Context, action)
	if err != nil {
		// The model wrote its answer for a proposal, and none was made, so the
		// owner hears why in the server's words rather than the model's.
		return s.answer(ResultUnknown, action.RecommendedAction, unresolvedAnswer(req.Context, err)), nil
	}
	if awaitsDecision(req.Context.Snapshot, proposal) {
		// A second decision for a time the owner is already deciding on
		// would only repeat it.
		return s.alreadyWaiting(req, proposal), nil
	}
	if contradicts(action.Answer, proposal, req.Context) {
		// The words are the model's and the time is the scheduler's. One said
		// "tomorrow from 8 to 9:30 PM" beside a card for that same afternoon.
		action.Answer = "I suggest " + timesFor(req.Context).span(proposal.Window.Start.UTC, proposal.Window.End.UTC) +
			" for [" + string(proposal.TaskID) + "]. It waits until you accept or decline it."
	}
	return s.storePendingProposal(ctx, device, action, proposal, "assistant")
}

// alreadyWaiting shows the suggestion the owner is still deciding on, with its
// buttons beside it unless they want words only.
func (s *Service) alreadyWaiting(req MessageRequest, proposal scheduling.Proposal) MessageResponse {
	taskID := string(proposal.TaskID)
	response := s.answer(ResultAnswerOnly, "answer_only", "["+taskID+"] already has a time that fits: "+
		timesFor(req.Context).span(proposal.Window.Start.UTC, proposal.Window.End.UTC)+". It waits until you accept or decline it.")
	if !req.WordsOnly {
		response.Figures = []Figure{{Kind: "tasks", Number: 1, TaskIDs: []string{taskID}}}
	}
	return response
}

// contradicts reports whether a model's words offer another time than the one
// suggested: a stretch as long as the task, somewhere else. Any other words about
// a time are its own to choose.
func contradicts(answer string, proposal scheduling.Proposal, input PlanningContext) bool {
	start := timesFor(input).local(proposal.Window.Start.UTC)
	minute, length := start.Hour()*60+start.Minute(), int(proposal.Window.Duration().Minutes())
	stated := civilfmt.StatedTimes(answer)
	return slices.ContainsFunc(stated, func(at civilfmt.Stated) bool { return at.Lasts(length) }) &&
		!slices.ContainsFunc(stated, func(at civilfmt.Stated) bool { return at.Near(minute, 5) })
}

// awaitsDecision reports whether the owner's planner already suggests this
// proposal's time: the same task, in the same minutes.
func awaitsDecision(snapshot *SnapshotContext, proposal scheduling.Proposal) bool {
	if snapshot == nil {
		return false
	}
	start := proposal.Window.Start.UTC.Truncate(time.Minute)
	end := proposal.Window.End.UTC.Truncate(time.Minute)
	for _, suggestion := range snapshot.Plans.Suggestions {
		if suggestion.TaskID == string(proposal.TaskID) &&
			suggestion.Start.Truncate(time.Minute).Equal(start) && suggestion.End.Truncate(time.Minute).Equal(end) {
			return true
		}
	}
	return false
}

// unresolvedAnswer says why a proposal the model asked for was not made.
func unresolvedAnswer(input PlanningContext, err error) string {
	var length errTaskLength
	switch {
	case errors.As(err, &length):
		return "That task takes " + countWords(length.minutes, "minute") + ", and a time for it has to be that long, so I suggested nothing. You can change how long it takes in Plan."
	case errors.Is(err, errTaskNotFound):
		return "I could not tell which of your tasks that is, so I suggested nothing. Try the words you gave it in Plan."
	case errors.Is(err, scheduling.ErrNoReliableWindow) && len(input.Availability) == 0:
		return noForecast(input.Snapshot)
	case errors.Is(err, scheduling.ErrNoReliableWindow):
		return "I found no time that fits while you are likely to be awake, so I suggested nothing."
	default:
		return "I could not find a time for that, so I suggested nothing."
	}
}

// noForecast says why no time can be found: there is nothing to forecast from, or
// not yet enough, or it is too old.
func noForecast(snapshot *SnapshotContext) string {
	nights := fmt.Sprintf("It needs at least %d nights of sleep records", estimation.DefaultConfig().MinimumEpisodes)
	status := ""
	if snapshot != nil {
		status = snapshot.Rhythm.Status
	}
	switch status {
	case "empty":
		return "No sleep is recorded yet, so there is no forecast to find a time with. " + nights + "."
	case "refused":
		return "There is no forecast to find a time with yet. " + nights + ", and they cannot be too uneven."
	case "estimated":
		return "Your newest sleep record is too old to find a time from. Record your latest sleep, and ask again."
	default:
		return "There is no forecast to plan with just now, so I suggested nothing."
	}
}

func (s *Service) createPendingProposal(ctx context.Context, device store.Device, input PlanningContext, action modelAction, source string) (MessageResponse, error) {
	proposal, err := s.resolveProposal(input, action)
	if err != nil {
		return MessageResponse{}, err
	}
	return s.storePendingProposal(ctx, device, action, proposal, source)
}

func (s *Service) storePendingProposal(ctx context.Context, device store.Device, action modelAction, proposal scheduling.Proposal, source string) (MessageResponse, error) {
	proposalID, err := newID("proposal")
	if err != nil {
		return MessageResponse{}, err
	}
	createdAt := s.now()
	expiresAt := createdAt.Add(proposalTTL)
	payload, err := json.Marshal(storedProposalPayload{
		ProposalID: proposalID,
		ActionID:   action.RecommendedAction,
		ScheduleProposals: scheduleProposalsPayload{
			SchemaVersion:    SchemaVersion,
			RequestID:        proposalID,
			GeneratedAt:      createdAt,
			AlgorithmVersion: "assistant-scheduler-v1",
			Proposals: []scheduleProposalPayload{{
				ProposalID:       proposalID,
				TaskID:           string(proposal.TaskID),
				StartAt:          proposal.Window.Start.UTC,
				EndAt:            proposal.Window.End.UTC,
				ZoneID:           proposal.Window.Start.ZoneID,
				Confidence:       confidenceFromDomain(proposal.Confidence),
				ExplanationCodes: proposal.ExplanationCodes,
			}},
			Unplaced: []unplacedPayload{},
		},
		Answer:    action.Answer,
		CreatedAt: createdAt,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return MessageResponse{}, err
	}
	audit, err := json.Marshal(map[string]string{"source": source, "event": "proposal_created"})
	if err != nil {
		return MessageResponse{}, err
	}
	record, err := s.store.CreateProposal(ctx, store.ProposalInput{
		ID:        proposalID,
		ActionID:  action.RecommendedAction,
		DeviceID:  device.ID,
		CreatedAt: createdAt,
		ExpiresAt: expiresAt,
		Payload:   payload,
		Audit:     audit,
	})
	if err != nil {
		return MessageResponse{}, err
	}
	answer := action.Answer
	if source != "assistant" {
		answer = "I found a time. It waits in Plan until you accept or decline it."
	} else if answer == "" {
		answer = "I found a time. It waits in Plan until you accept or decline it."
	}
	return MessageResponse{
		SchemaVersion: SchemaVersion,
		Backend:       s.llm.Status(),
		Result:        ResultProposal,
		Action:        action.RecommendedAction,
		Answer:        answer,
		Proposals: []ProposalSummary{{
			ProposalID:    record.ID,
			Status:        record.Status,
			DecisionToken: record.DecisionToken,
			Payload:       record.Payload,
		}},
	}, nil
}

func (s *Service) resolveProposal(input PlanningContext, action modelAction) (scheduling.Proposal, error) {
	task, ok := taskByID(input.Tasks, action.Target.TaskID)
	if !ok {
		return scheduling.Proposal{}, errTaskNotFound
	}
	if asked := action.Target.DurationMinutes; asked > 0 && asked != task.DurationMinutes {
		return scheduling.Proposal{}, errTaskLength{minutes: task.DurationMinutes}
	}
	if action.Target.EarliestStartAt != nil {
		task.EarliestStartAt = action.Target.EarliestStartAt
	}
	if action.Target.LatestFinishAt != nil {
		task.LatestFinishAt = action.Target.LatestFinishAt
	}
	if action.Target.PreferredAfterWakeMinutes != nil {
		task.PreferredAfterWakeMinutes = action.Target.PreferredAfterWakeMinutes
	}
	if start := action.Target.StartAt; start != nil {
		// The time the model has in mind, if it can be had. It may have a reason
		// the planner does not know, such as a pause after choir.
		wanted, end := task, start.Add(time.Duration(task.DurationMinutes)*time.Minute)
		if within(*start, end, task) {
			wanted.EarliestStartAt, wanted.LatestFinishAt = start, &end
			if proposal, err := proposeTime(input, wanted); err == nil {
				return proposal, nil
			}
		}
	}
	return proposeTime(input, task)
}

// within reports whether a stretch keeps to a task's own bounds, and to those the
// owner gave.
func within(start, end time.Time, task TaskContext) bool {
	return (task.EarliestStartAt == nil || !start.Before(*task.EarliestStartAt)) &&
		(task.LatestFinishAt == nil || !end.After(*task.LatestFinishAt))
}

// proposeTime finds a task the first time that fits: likely awake, clear of what
// is planned, and in its bounds.
func proposeTime(input PlanningContext, task TaskContext) (scheduling.Proposal, error) {
	domainTask, err := toDomainTask(task, input.ZoneID)
	if err != nil {
		return scheduling.Proposal{}, err
	}
	availability, err := toDomainAvailability(input.Availability, input.EstimateID, input.ZoneID)
	if err != nil {
		return scheduling.Proposal{}, err
	}
	events, err := toDomainEvents(input.FixedEvents, input.ZoneID)
	if err != nil {
		return scheduling.Proposal{}, err
	}
	return scheduling.Scheduler{}.Propose(scheduling.Request{
		Task:         domainTask,
		Availability: availability,
		Events:       events,
		Now:          input.Now.UTC().Add(proposalTTL),
		Step:         proposalStep,
	})
}

func (s *Service) answer(result, action, answer string) MessageResponse {
	return MessageResponse{
		SchemaVersion: SchemaVersion,
		Backend:       s.llm.Status(),
		Result:        result,
		Action:        action,
		Answer:        answer,
		Proposals:     []ProposalSummary{},
	}
}

// unavailable answers for a provider that cannot answer, saying why.
func (s *Service) unavailable(reason provider.Reason) MessageResponse {
	response := s.answer(ResultAnswerOnly, "answer_only", unavailableAnswers[reason])
	if response.Answer == "" {
		response.Answer = unavailableAnswers[provider.ReasonBusy]
	}
	response.Reason = reason
	return response
}

// unavailableReason reads why a provider could not answer, when retrying the
// same request would not help.
func unavailableReason(err error) (provider.Reason, bool) {
	var unavailable provider.Unavailable
	if errors.As(err, &unavailable) {
		return unavailable.Reason, true
	}
	if errors.Is(err, provider.ErrUsageLimit) {
		return provider.ReasonUsageLimit, true
	}
	return "", false
}

// unavailableAnswers word each reason for a window that does not know it.
var unavailableAnswers = map[provider.Reason]string{
	provider.ReasonUsageLimit:       "The assistant's service has reached its usage limit. Try again later.",
	provider.ReasonBusy:             "The assistant's service is not answering right now. Try again in a few minutes.",
	provider.ReasonSignInNeeded:     "The assistant is not signed in to ChatGPT. Sign in under Settings › Assistant.",
	provider.ReasonSignInEnded:      "The assistant's ChatGPT sign-in has ended. Sign in again under Settings › Assistant.",
	provider.ReasonPlanNotShared:    "ChatGPT did not share your plan with ZeitBoard. Sign in again under Settings › Assistant and allow it.",
	provider.ReasonNotEligible:      "This ChatGPT account has no plan the assistant can use. Go, Plus, Pro and Business have one.",
	provider.ReasonNotEnabled:       "OpenAI has not turned on plan usage for ZeitBoard's sign-in. Your server can use an API key instead.",
	provider.ReasonModelNeeded:      "Choose a model for the assistant under Settings › Assistant.",
	provider.ReasonModelUnavailable: "Your plan no longer offers the assistant's model. Choose another under Settings › Assistant.",
	provider.ReasonRefused:          "The assistant's service refused that.",
}

func countWords(count int, noun string) string {
	if count != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", count, noun)
}

func taskByID(tasks []TaskContext, id string) (TaskContext, bool) {
	for _, task := range tasks {
		if task.TaskID == id {
			return task, true
		}
	}
	return TaskContext{}, false
}

func toDomainTask(task TaskContext, zoneID string) (domain.FlexibleTask, error) {
	if task.TaskID == "" || task.DurationMinutes <= 0 {
		return domain.FlexibleTask{}, errors.New("task id and duration are required")
	}
	constraint := domain.TaskConstraint{
		OpenHours:              task.OpenHours,
		MinimumConfidence:      confidenceLevel(task.MinimumConfidence),
		AllowAutomaticMovement: false,
		RequiresApproval:       true,
	}
	if task.EarliestStartAt != nil {
		instant, err := domain.NewZonedInstant(*task.EarliestStartAt, zoneID)
		if err != nil {
			return domain.FlexibleTask{}, err
		}
		constraint.EarliestStart = &instant
	}
	if task.LatestFinishAt != nil {
		instant, err := domain.NewZonedInstant(*task.LatestFinishAt, zoneID)
		if err != nil {
			return domain.FlexibleTask{}, err
		}
		constraint.LatestFinish = &instant
	}
	if task.PreferredAfterWakeMinutes != nil {
		duration := time.Duration(*task.PreferredAfterWakeMinutes) * time.Minute
		constraint.PreferredAfterWake = &duration
	}
	return domain.FlexibleTask{
		ID:                domain.FlexibleTaskID(task.TaskID),
		Title:             "Flexible task",
		EstimatedDuration: time.Duration(task.DurationMinutes) * time.Minute,
		Constraint:        constraint,
	}, nil
}

func toDomainAvailability(values []AvailabilityContext, estimateID, fallbackZone string) ([]domain.AvailabilityWindow, error) {
	var result []domain.AvailabilityWindow
	for i, value := range values {
		zone := value.ZoneID
		if zone == "" {
			zone = fallbackZone
		}
		start, err := domain.NewZonedInstant(value.StartAt, zone)
		if err != nil {
			return nil, err
		}
		end, err := domain.NewZonedInstant(value.EndAt, zone)
		if err != nil {
			return nil, err
		}
		window := domain.TimeRange{Start: start, End: end}
		if err := window.Validate(); err != nil {
			return nil, err
		}
		result = append(result, domain.AvailabilityWindow{
			ID:         domain.AvailabilityWindowID(fmt.Sprintf("availability_%02d", i+1)),
			Kind:       availabilityKind(value.Kind),
			Interval:   window,
			Confidence: domain.InferenceConfidence{Level: confidenceLevel(value.Confidence), Reasons: []string{"assistant planning context"}},
			EstimateID: domain.PhaseEstimateID(estimateID),
		})
	}
	return result, nil
}

func toDomainEvents(values []FixedEventContext, fallbackZone string) ([]domain.CalendarEvent, error) {
	var result []domain.CalendarEvent
	for _, value := range values {
		zone := value.ZoneID
		if zone == "" {
			zone = fallbackZone
		}
		start, err := domain.NewZonedInstant(value.StartAt, zone)
		if err != nil {
			return nil, err
		}
		end, err := domain.NewZonedInstant(value.EndAt, zone)
		if err != nil {
			return nil, err
		}
		window := domain.TimeRange{Start: start, End: end}
		if err := window.Validate(); err != nil {
			return nil, err
		}
		result = append(result, domain.CalendarEvent{
			ID:       domain.CalendarEventID(value.EventID),
			Title:    "Fixed event",
			Interval: window,
			Fixed:    true,
		})
	}
	return result, nil
}

func availabilityKind(value string) domain.AvailabilityKind {
	switch value {
	case string(domain.AvailabilityFunctional):
		return domain.AvailabilityFunctional
	case string(domain.AvailabilityFree):
		return domain.AvailabilityFree
	default:
		return domain.AvailabilityPredictedWake
	}
}

func confidenceLevel(value string) domain.ConfidenceLevel {
	switch value {
	case string(domain.ConfidenceHigh):
		return domain.ConfidenceHigh
	case string(domain.ConfidenceLow):
		return domain.ConfidenceLow
	default:
		return domain.ConfidenceMedium
	}
}

func confidenceFromDomain(value domain.InferenceConfidence) confidencePayload {
	reasons := append([]string(nil), value.Reasons...)
	if len(reasons) == 0 {
		reasons = []string{"scheduler returned this confidence level"}
	}
	return confidencePayload{Level: string(value.Level), Reasons: reasons}
}

func newID(prefix string) (string, error) {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return prefix + "_" + hex.EncodeToString(raw[:]), nil
}

func localFallback(message string, status provider.Status) string {
	if strings.Contains(strings.ToLower(message), "where") && strings.Contains(strings.ToLower(message), "data") {
		return "No assistant service is set up, so this answer came from your own server and nothing was sent anywhere."
	}
	if status.Provider == "" || status.Provider == string(provider.Disabled) {
		return "No assistant is set up on your server yet."
	}
	return "The assistant's service is not available right now."
}

func safeAnswer(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	runes := []rune(value)
	if len(runes) > 2000 {
		value = string(runes[:2000])
	}
	replacements := map[string]string{
		"DLMO":             "estimated sleep timing",
		"dlmo":             "estimated sleep timing",
		"circadian phase":  "estimated sleep timing",
		"Circadian phase":  "estimated sleep timing",
		"exact phase":      "estimated sleep timing",
		"treatment advice": "planning help",
	}
	for old, replacement := range replacements {
		value = strings.ReplaceAll(value, old, replacement)
	}
	return value
}

func (r MessageResponse) MarshalJSON() ([]byte, error) {
	type alias MessageResponse
	if r.Proposals == nil {
		r.Proposals = []ProposalSummary{}
	}
	return json.Marshal(alias(r))
}

func redactionContainsForbidden(data []byte, forbidden ...string) bool {
	lower := bytes.ToLower(data)
	for _, item := range forbidden {
		if bytes.Contains(lower, bytes.ToLower([]byte(item))) {
			return true
		}
	}
	return false
}
