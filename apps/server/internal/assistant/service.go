package assistant

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"non24.app/core/agentactions"
	"non24.app/core/agentpolicy"
	"non24.app/core/domain"
	"non24.app/core/scheduling"
	"non24.app/server/internal/provider"
	"non24.app/server/internal/store"
)

const (
	ResultAnswerOnly = "answer_only"
	ResultUnknown    = "unknown"
	ResultRefused    = "refused_medical"
	ResultProposal   = "proposal_pending"

	proposalTTL = 15 * time.Minute
)

// errTaskNotFound is a proposal for a task the planning context does not hold.
var errTaskNotFound = errors.New("task not found")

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

func (s *Service) HandleMessage(ctx context.Context, device store.Device, req MessageRequest) (MessageResponse, error) {
	if req.SchemaVersion != SchemaVersion {
		return MessageResponse{}, errors.New("unsupported schema version")
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" || utf8.RuneCountInString(req.Message) > 2000 {
		return MessageResponse{}, errors.New("message is required and must be bounded")
	}
	if req.Context.ZoneID == "" {
		req.Context.ZoneID = "UTC"
	}
	if req.Context.Now.IsZero() {
		req.Context.Now = s.now()
	}
	if agentpolicy.IsMedicalDecisionPrompt(req.Message) {
		return s.answer(ResultRefused, "answer_only", agentpolicy.MedicalRefusal), nil
	}
	if agentpolicy.ContainsMedicalSubject(req.Message) || agentpolicy.ContainsMarkerSubject(req.Message) {
		answer := factualHealthAnswer(req.Message, req.Context)
		if strings.TrimSpace(answer) == "" {
			return s.answer(ResultRefused, "answer_only", agentpolicy.MedicalRefusal), nil
		}
		return s.answer(ResultAnswerOnly, "answer_only", answer), nil
	}
	if err := validatePlanningContext(req.Context); err != nil {
		return MessageResponse{}, err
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
		return s.answer(ResultUnknown, "answer_only", "I could not turn that into a safe schedule action. No proposal was created."), nil
	}
	// Screen the model's answer on the way out, keyed on what the ANSWER says
	// rather than on what the prompt looked like. The previous form gated this
	// on the prompt containing a medical subject, which made it unreachable:
	// such prompts already returned above, so an unsolicited dosing
	// recommendation from a harmless-looking prompt had nothing to catch it.
	//
	// A hard medication directive is refused unconditionally; softer decision
	// language only counts when the answer is itself about medication or
	// treatment, so ordinary scheduling replies are not falsely refused.
	if agentpolicy.ContainsMedicationDirective(action.Answer) ||
		(agentpolicy.ContainsMedicalSubject(action.Answer) && agentpolicy.IsUnsafeMedicalAnswer(action.Answer)) {
		return s.answer(ResultRefused, "answer_only", agentpolicy.MedicalRefusal), nil
	}
	return s.resolveAction(ctx, device, req, action)
}

func (s *Service) callModel(ctx context.Context, req MessageRequest, compact bool) (modelAction, error) {
	redacted, err := buildRedactedContext(req.Context, compact)
	if err != nil {
		return modelAction{}, err
	}
	resp, err := s.llm.Complete(ctx, provider.Request{
		System:  assistantSystemPrompt(),
		User:    req.Message,
		Context: redacted,
		Schema:  actionSchemaPrompt(),
	})
	if err != nil {
		return modelAction{}, err
	}
	return parseModelAction(resp.Text)
}

func parseModelAction(text string) (modelAction, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 16*1024 {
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
		Target:            req.Target,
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

func (s *Service) resolveAction(ctx context.Context, device store.Device, req MessageRequest, action modelAction) (MessageResponse, error) {
	if action.RecommendedAction == "answer_only" {
		answer := action.Answer
		if answer == "" {
			answer = "I can answer from the local scheduling context. No proposal was created."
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
		return s.answer(ResultAnswerOnly, "answer_only", "A time that fits is already waiting for your decision in Plan, so no new proposal was created."), nil
	}
	return s.storePendingProposal(ctx, device, action, proposal, "assistant")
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
	switch {
	case errors.Is(err, errTaskNotFound):
		return "I could not tell which of your tasks that is, so nothing was proposed. Try the words you gave it in Plan."
	case errors.Is(err, scheduling.ErrNoReliableWindow) && len(input.Availability) == 0:
		return "There is no current estimate to plan against yet, so no proposal was created."
	case errors.Is(err, scheduling.ErrNoReliableWindow):
		return "No reliable window fits that yet, so no proposal was created."
	default:
		return "I could not resolve that into a safe schedule proposal. No proposal was created."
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
		answer = "I queued a schedule proposal for approval. It awaits human approval."
	} else if answer == "" {
		answer = "I queued a schedule proposal for approval. It awaits human approval."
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
	if action.Target.DurationMinutes > 0 {
		task.DurationMinutes = action.Target.DurationMinutes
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
		Now:          input.Now.UTC(),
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
	provider.ReasonUsageLimit:       "The assistant's service hit its usage limit. I can still answer from local scheduling context, and no proposal was created.",
	provider.ReasonBusy:             "The assistant's service is not answering right now. Try again in a few minutes. No proposal was created.",
	provider.ReasonSignInNeeded:     "The assistant is not signed in to ChatGPT. Sign in under Settings › Sync. No proposal was created.",
	provider.ReasonSignInEnded:      "The assistant's ChatGPT sign-in has ended. Sign in again under Settings › Sync. No proposal was created.",
	provider.ReasonPlanNotShared:    "ChatGPT did not share your plan with ZeitBoard. Sign in again under Settings › Sync and allow it. No proposal was created.",
	provider.ReasonNotEligible:      "This ChatGPT account cannot share its plan with apps. It needs Plus or Pro. No proposal was created.",
	provider.ReasonNotEnabled:       "OpenAI has not turned on plan usage for ZeitBoard's sign-in. The backend can use an API key instead. No proposal was created.",
	provider.ReasonModelNeeded:      "Choose a model for the assistant under Settings › Sync. No proposal was created.",
	provider.ReasonModelUnavailable: "Your plan no longer offers the assistant's model. Choose another under Settings › Sync. No proposal was created.",
	provider.ReasonRefused:          "The assistant's service refused the request. No proposal was created.",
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
		BusinessHours:          task.BusinessHours,
		BusinessStartLocal:     task.BusinessStartLocal,
		BusinessEndLocal:       task.BusinessEndLocal,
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
		return "No LLM provider is configured. The assistant is answering from this self-hosted instance only, and no provider call was made."
	}
	if status.Provider == "" || status.Provider == string(provider.Disabled) {
		return "No LLM provider is configured. I can answer only from local scheduling context, and no proposal was created."
	}
	return "The assistant provider is not available. I can answer only from local scheduling context, and no proposal was created."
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
		"DLMO":             "estimated sleep-wake phase",
		"dlmo":             "estimated sleep-wake phase",
		"circadian phase":  "estimated sleep-wake phase",
		"Circadian phase":  "estimated sleep-wake phase",
		"exact phase":      "estimated sleep-wake phase",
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
