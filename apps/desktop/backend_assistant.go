package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	calendarcore "non24.app/core/calendar"
	"non24.app/core/civilfmt"
	"non24.app/core/domain"
	"non24.app/core/outlook"
	"non24.app/core/pairing"
	storage "non24.app/core/storage/sqlite"
)

const (
	maxBackendAssistantTasks        = 100
	maxBackendAssistantAvailability = 128
	maxBackendAssistantFixedEvents  = 256
)

// Assistant bindings (roadmap slice 8): the desktop chat surface over the M2
// propose-only endpoints. The desktop builds a REDACTED planning context —
// task ids, durations, and bounds, and the assistant snapshot's planning view
// (ADR-0049); never titles or any sleep record — and the server resolves
// model output into pending proposals (ADR-0010).
// There is no apply path here: deciding a proposal goes through the same
// one-use-token queue endpoint as everywhere else.

type AssistantStatusDTO struct {
	Enabled    bool   `json:"enabled"`
	Configured bool   `json:"configured"`
	Provider   string `json:"provider,omitempty"`
	Model      string `json:"model,omitempty"`
	// Reasoning is how hard the owner asked the model to think, or nothing when
	// that is left to ZeitBoard.
	Reasoning string `json:"reasoning,omitempty"`
	// Auth is "chatgpt_plan" when the owner's ChatGPT plan pays for the
	// answers (ADR-0066), and Problem what a sign-in still needs.
	Auth    string `json:"auth,omitempty"`
	Problem string `json:"problem,omitempty"`
	Message string `json:"message,omitempty"`
}

type AssistantMessageInput struct {
	Message string `json:"message"`
	// Earlier are the last few exchanges still on screen, oldest first.
	Earlier []AssistantExchangeInput `json:"earlier"`
	// WordsOnly is an owner who wants no figures under an answer.
	WordsOnly bool `json:"wordsOnly"`
}

// AssistantExchangeInput is one exchange: what the owner wrote, the answer, and
// the time suggested with it, if there was one.
type AssistantExchangeInput struct {
	Asked      string `json:"asked"`
	Answered   string `json:"answered"`
	ProposalID string `json:"proposalId"`
	// Shown is what the reply gave to send back with it.
	Shown string `json:"shown"`
}

type AssistantReplyDTO struct {
	Available bool `json:"available"`
	// Local is an answer from this computer's own records, which no server and
	// no model was asked for.
	Local  bool   `json:"local,omitempty"`
	Result string `json:"result"`
	// Answer has an id in brackets where a name belongs, and Names what each is
	// called.
	Answer string            `json:"answer"`
	Names  map[string]string `json:"names,omitempty"`
	// Figures are drawn under the answer.
	Figures []AssistantFigureDTO `json:"figures,omitempty"`
	// Said and Shown are the answer and its figures as they go back with the
	// next message: without a name.
	Said       string `json:"said,omitempty"`
	Shown      string `json:"shown,omitempty"`
	Configured bool   `json:"configured"`
	Provider   string `json:"provider,omitempty"`
	Model      string `json:"model,omitempty"`
	Reasoning  string `json:"reasoning,omitempty"`
	Auth       string `json:"auth,omitempty"`
	// Reason says why the provider gave no answer, when the owner can act on
	// it: the plan's limit, a sign-in to renew.
	Reason    string               `json:"reason,omitempty"`
	Proposals []BackendProposalDTO `json:"proposals"`
}

// assistantBackendStatus is the provider as the server discloses it.
type assistantBackendStatus struct {
	Configured bool   `json:"configured"`
	Provider   string `json:"provider"`
	Model      string `json:"model,omitempty"`
	Reasoning  string `json:"reasoning,omitempty"`
	Auth       string `json:"auth,omitempty"`
	Problem    string `json:"problem,omitempty"`
}

type assistantStatusResponse struct {
	SchemaVersion string                 `json:"schema_version"`
	Server        pairing.ServerSelf     `json:"server"`
	Assistant     assistantBackendStatus `json:"assistant"`
}

type assistantMessageRequest struct {
	SchemaVersion string                  `json:"schema_version"`
	Message       string                  `json:"message"`
	Earlier       []assistantExchange     `json:"earlier,omitempty"`
	WordsOnly     bool                    `json:"words_only,omitempty"`
	Context       assistantContextPayload `json:"context"`
}

type assistantExchange struct {
	Asked      string          `json:"asked"`
	Answered   string          `json:"answered"`
	ProposalID string          `json:"proposal_id,omitempty"`
	Shown      json.RawMessage `json:"shown,omitempty"`
}

// maxAssistantExchanges is how many earlier exchanges the server accepts.
const maxAssistantExchanges = 3

type assistantContextPayload struct {
	ZoneID string    `json:"zone_id"`
	Now    time.Time `json:"now"`
	// Clock is the clock this window writes times on, "12" or "24".
	Clock        string                       `json:"clock"`
	EstimateID   string                       `json:"estimate_id,omitempty"`
	Tasks        []assistantTaskContext       `json:"tasks,omitempty"`
	Availability []assistantAvailabilityEntry `json:"availability,omitempty"`
	FixedEvents  []assistantFixedEventContext `json:"fixed_events,omitempty"`
	// MentionedPeople are those the message names, by their place in the list.
	MentionedPeople []string           `json:"mentioned_people,omitempty"`
	Snapshot        *assistantSnapshot `json:"snapshot,omitempty"`
}

type assistantTaskContext struct {
	TaskID                    string     `json:"task_id"`
	DurationMinutes           int        `json:"duration_minutes"`
	EarliestStartAt           *time.Time `json:"earliest_start_at,omitempty"`
	LatestFinishAt            *time.Time `json:"latest_finish_at,omitempty"`
	PreferredAfterWakeMinutes *int       `json:"preferred_after_wake_minutes,omitempty"`
	MinimumConfidence         string     `json:"minimum_confidence,omitempty"`
	NeedsReview               bool       `json:"needs_review,omitempty"`
	// Mentioned is whether the owner's message shares words with the title.
	Mentioned bool `json:"mentioned,omitempty"`
	// OpenHours are the only hours it can be done in.
	OpenHours *domain.OpenHours `json:"open_hours,omitempty"`
}

type assistantAvailabilityEntry struct {
	Kind       string    `json:"kind"`
	StartAt    time.Time `json:"start_at"`
	EndAt      time.Time `json:"end_at"`
	ZoneID     string    `json:"zone_id"`
	Confidence string    `json:"confidence"`
}

type assistantFixedEventContext struct {
	EventID string `json:"event_id"`
	// TaskID is the task whose accepted time it is, if it is one's.
	TaskID  string    `json:"task_id,omitempty"`
	StartAt time.Time `json:"start_at"`
	EndAt   time.Time `json:"end_at"`
	ZoneID  string    `json:"zone_id"`
	// Mentioned is whether the owner's message shares words with the title.
	Mentioned bool `json:"mentioned,omitempty"`

	title string // stays here
}

type assistantMessageResponse struct {
	SchemaVersion string                     `json:"schema_version"`
	Backend       assistantBackendStatus     `json:"backend"`
	Result        string                     `json:"result"`
	Action        string                     `json:"action"`
	Answer        string                     `json:"answer"`
	Reason        string                     `json:"reason,omitempty"`
	Proposals     []assistantProposalSummary `json:"proposals"`
	Figures       []assistantFigure          `json:"figures"`
	Shown         json.RawMessage            `json:"shown"`
}

type assistantProposalSummary struct {
	ProposalID    string          `json:"proposalId"`
	Status        string          `json:"status"`
	DecisionToken string          `json:"decisionToken,omitempty"`
	Payload       json.RawMessage `json:"payload"`
}

// assistantNotStarted is what ZeitBoard's own server says before anyone signs
// in, without starting it to ask.
var assistantNotStarted = AssistantStatusDTO{Enabled: true, Provider: "chatgpt", Auth: "chatgpt_plan", Problem: "sign_in_needed"}

const assistantNotStartedAnswer = "The assistant is not signed in to ChatGPT. Sign in under Settings › Assistant."

// GetAssistantStatus reports whether the assistant surface is usable and which
// provider the backend discloses. It makes no network call when sync is off.
func (a *App) GetAssistantStatus() (AssistantStatusDTO, error) {
	cfg, token, err := a.requireBackendSync()
	if err != nil {
		if errors.Is(err, errBackendSyncOff) {
			if a.appOnly(cfg) {
				return AssistantStatusDTO{Enabled: false, Message: errAppOnly.Error()}, nil
			}
			return assistantNotStarted, nil
		}
		return AssistantStatusDTO{Enabled: false, Message: serverErrorWords(err)}, nil
	}
	client := a.newPassiveBackendClient(cfg, token)
	var response assistantStatusResponse
	if err := client.getJSON(a.applicationContext(), "/v1/status", &response); err != nil {
		return AssistantStatusDTO{Enabled: false, Message: serverErrorWords(err)}, nil
	}
	return AssistantStatusDTO{
		Enabled:    true,
		Configured: response.Assistant.Configured,
		Provider:   response.Assistant.Provider,
		Model:      response.Assistant.Model,
		Reasoning:  response.Assistant.Reasoning,
		Auth:       response.Assistant.Auth,
		Problem:    response.Assistant.Problem,
	}, nil
}

// SendAssistantMessage forwards one chat message with redacted local context
// and maps the propose-only response for the rail.
func (a *App) SendAssistantMessage(input AssistantMessageInput) (AssistantReplyDTO, error) {
	message := strings.TrimSpace(input.Message)
	if message == "" {
		return AssistantReplyDTO{}, errors.New("Write a message first.")
	}
	if utf8.RuneCountInString(message) > 2000 {
		return AssistantReplyDTO{}, errors.New("Keep the message to 2,000 characters.")
	}
	cfg, token, err := a.requireBackendSync()
	if err != nil {
		answer, reason := serverErrorWords(err), ""
		if errors.Is(err, errBackendSyncOff) {
			answer, reason = assistantNotStartedAnswer, assistantNotStarted.Problem
			if a.appOnly(cfg) {
				answer, reason = errAppOnly.Error(), ""
			}
		}
		return AssistantReplyDTO{Available: false, Result: "unavailable", Reason: reason, Answer: answer, Proposals: []BackendProposalDTO{}}, nil
	}

	if answer, ok, err := a.answerFromRecords(message); ok || err != nil {
		return AssistantReplyDTO{Available: true, Local: true, Result: "answer_only", Answer: answer, Proposals: []BackendProposalDTO{}}, err
	}

	ctx, done := a.beginAssistantMessage()
	defer done()
	planning, err := a.assistantPlanningContext(ctx)
	if err != nil {
		return AssistantReplyDTO{}, err
	}
	titles, _ := a.localTaskTitles(ctx)
	reaching := a.currentReachingHours()
	markMentioned(message, titles, reaching.shown(), reaching.contactRefs(), &planning)
	client := a.newDesktopBackendClient(cfg, token).patient(assistantMessageTimeout)
	var response assistantMessageResponse
	request := assistantMessageRequest{SchemaVersion: "v1", Message: message, WordsOnly: input.WordsOnly, Context: planning}
	for _, exchange := range input.Earlier[max(0, len(input.Earlier)-maxAssistantExchanges):] {
		earlier := assistantExchange{Asked: exchange.Asked, Answered: exchange.Answered, ProposalID: exchange.ProposalID}
		if json.Valid([]byte(exchange.Shown)) {
			earlier.Shown = json.RawMessage(exchange.Shown)
		}
		request.Earlier = append(request.Earlier, earlier)
	}
	if err := client.postJSON(ctx, "/v1/assistant/message", request, &response); err != nil {
		if stopped, ok := stoppedReply(err); ok {
			return stopped, nil
		}
		a.recordBackendSyncError(cfg, err)
		return AssistantReplyDTO{Available: false, Result: "unavailable", Answer: serverErrorWords(err), Proposals: []BackendProposalDTO{}}, nil
	}

	names := a.assistantNames(planning, titles, reaching)
	figures, err := a.assistantFigures(ctx, response.Figures, reaching, planning.Now)
	if err != nil {
		return AssistantReplyDTO{}, err
	}
	reply := AssistantReplyDTO{
		Available:  true,
		Result:     response.Result,
		Answer:     response.Answer,
		Names:      names.in(response.Answer),
		Figures:    figures,
		Said:       names.said(response.Answer),
		Shown:      string(response.Shown),
		Configured: response.Backend.Configured,
		Provider:   response.Backend.Provider,
		Model:      response.Backend.Model,
		Reasoning:  response.Backend.Reasoning,
		Auth:       response.Backend.Auth,
		Reason:     response.Reason,
		Proposals:  []BackendProposalDTO{},
	}
	for _, summary := range response.Proposals {
		reply.Proposals = append(reply.Proposals, assistantProposalDTO(summary, titles))
	}
	return reply, nil
}

// assistantPlanningContext builds the redacted context: zone, now, estimate
// id, availability windows, task ids with bounds, and the assistant
// snapshot's planning view — what Home says about now, the night ahead, the
// next three days and what awaits the owner. Titles never leave the device; the
// message's own words are matched with them here (assistant_mentions.go), and
// the rail re-attaches them locally for display. Nothing here is about health:
// what was logged or noted is answered on this computer (assistant_records.go).
func (a *App) assistantPlanningContext(ctx context.Context) (assistantContextPayload, error) {
	now := a.currentTime().UTC().Truncate(time.Minute)
	payload := assistantContextPayload{ZoneID: localZoneID(), Now: now, Clock: clock12}
	if displayClock() == civilfmt.TwentyFourHour {
		payload.Clock = clock24
	}
	store, err := a.requireStore()
	if err != nil {
		return payload, err
	}
	snapshot, err := a.assistantSnapshot(ctx, now)
	if err != nil {
		return payload, err
	}
	planningView := snapshot.forChat()
	payload.Snapshot = &planningView
	state, err := a.localEstimate(ctx, now)
	if err != nil {
		return payload, err
	}
	if state.Status == "estimated" {
		addPlanningWindows(state, now, &payload)
		if onset, ok := outlook.OnsetUnderWay(state.Estimate, now); ok && payload.Snapshot.Rhythm.SleepOnset == nil && planningEvidenceIsCurrent(state, now) {
			clock := snapshotClock{location: loadLocationOrUTC(payload.ZoneID)}
			begins := clock.span(onset)
			payload.Snapshot.Rhythm.SleepOnset = &begins
		}
	}
	if err := addPlannedEvents(ctx, store, &payload); err != nil {
		return payload, err
	}
	if payload.Tasks, err = assistantTasks(ctx, store); err != nil {
		return payload, err
	}
	return payload, nil
}

// addPlanningWindows adds an estimate's zone and id, and its availability
// windows.
func addPlanningWindows(state localEstimateState, now time.Time, payload *assistantContextPayload) {
	if zoneID := strings.TrimSpace(state.Estimate.AsOf.ZoneID); zoneID != "" {
		payload.ZoneID = zoneID
	}
	payload.EstimateID = string(state.Estimate.ID)
	availability := localPlanningAvailability(state, now)
	if len(availability) > maxBackendAssistantAvailability {
		availability = availability[:maxBackendAssistantAvailability]
	}
	for _, window := range availability {
		payload.Availability = append(payload.Availability, assistantAvailabilityEntry{
			Kind:       string(window.Kind),
			StartAt:    window.Interval.Start.UTC,
			EndAt:      window.Interval.End.UTC,
			ZoneID:     zoneOr(window.Interval.Start.ZoneID, payload.ZoneID),
			Confidence: string(window.Confidence.Level),
		})
	}
}

// assistantCalendarAhead is how far ahead the assistant is told what is
// planned. The server tells its model that it sees seven days.
const assistantCalendarAhead = 8 * 24 * time.Hour

// addPlannedEvents adds what is planned in the coming days, each named only by
// its place. It does not wait for a forecast: in the first week, or with old
// records, "Do I have anything on Thursday?" was answered "no".
func addPlannedEvents(ctx context.Context, store *storage.Store, payload *assistantContextPayload) error {
	end := payload.Now.Add(assistantCalendarAhead)
	for _, window := range payload.Availability {
		if window.EndAt.After(end) {
			end = window.EndAt
		}
	}
	fixedEvents, _, err := store.BusyDomainEvents(ctx, payload.Now, end, payload.ZoneID)
	if err != nil {
		return err
	}
	if len(fixedEvents) > maxBackendAssistantFixedEvents {
		fixedEvents = fixedEvents[:maxBackendAssistantFixedEvents]
	}
	titled, err := store.CalendarEvents(ctx, payload.Now, end)
	if err != nil {
		return err
	}
	titles, tasks := make(map[string]string, len(titled)), map[string]string{}
	for _, event := range titled {
		titles[event.EventID] = event.Title
		if event.Ownership == calendarcore.OwnershipAppOwned {
			tasks[event.EventID] = event.TaskID
		}
	}
	for index, event := range fixedEvents {
		payload.FixedEvents = append(payload.FixedEvents, assistantFixedEventContext{
			EventID: fmt.Sprintf("event_%03d", index+1),
			TaskID:  tasks[string(event.ID)],
			StartAt: event.Interval.Start.UTC,
			EndAt:   event.Interval.End.UTC,
			ZoneID:  zoneOr(event.Interval.Start.ZoneID, payload.ZoneID),
			title:   titles[string(event.ID)],
		})
	}
	return nil
}

// zoneOr is a zone as stated, or the fallback when none is.
func zoneOr(zoneID, fallback string) string {
	if zoneID = strings.TrimSpace(zoneID); zoneID != "" {
		return zoneID
	}
	return fallback
}

// assistantTasks are the open tasks by id, length and bounds: never a title.
func assistantTasks(ctx context.Context, store *storage.Store) ([]assistantTaskContext, error) {
	records, err := store.ListTasks(ctx)
	if err != nil {
		return nil, err
	}
	conflicts, err := store.TaskSyncConflictIDs(ctx)
	if err != nil {
		return nil, err
	}
	var tasks []assistantTaskContext
	for _, record := range records {
		if record.Status != storage.TaskStatusOpen {
			continue
		}
		if len(tasks) >= maxBackendAssistantTasks {
			break
		}
		tasks = append(tasks, assistantTaskContext{
			TaskID:                    record.TaskID,
			DurationMinutes:           record.DurationMinutes,
			EarliestStartAt:           record.EarliestStartAt,
			LatestFinishAt:            record.LatestFinishAt,
			PreferredAfterWakeMinutes: record.PreferredAfterWakeMinutes,
			MinimumConfidence:         record.MinimumConfidence,
			NeedsReview:               conflicts[record.TaskID],
			OpenHours:                 record.OpenHours,
		})
	}
	return tasks, nil
}

func (a *App) localTaskTitles(ctx context.Context) (map[string]string, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	records, err := store.ListTasks(ctx)
	if err != nil {
		return nil, err
	}
	titles := make(map[string]string, len(records))
	for _, record := range records {
		titles[record.TaskID] = record.Title
	}
	return titles, nil
}

// assistantProposalDTO maps a message-response proposal summary through the
// shared backend-proposal mapping, which names its task as the queue does.
func assistantProposalDTO(summary assistantProposalSummary, titles map[string]string) BackendProposalDTO {
	var meta struct {
		ActionID  string    `json:"action_id"`
		CreatedAt time.Time `json:"created_at"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	_ = json.Unmarshal(summary.Payload, &meta)
	return backendProposalDTO(backendProposalRecord{
		ProposalID:    summary.ProposalID,
		ActionID:      meta.ActionID,
		Status:        summary.Status,
		CreatedAt:     meta.CreatedAt,
		ExpiresAt:     meta.ExpiresAt,
		Payload:       summary.Payload,
		DecisionToken: summary.DecisionToken,
	}, titles)
}

// AppearanceClockDTO gives the appearance scheduler structured forecast
// times (ADR-0021): when predicted sleep begins and when the sleeper is
// predicted to wake. Display automation is a local, reversible action — it
// never goes through the approval queue.
type AppearanceClockDTO struct {
	Status       string `json:"status"`
	SleepStartAt string `json:"sleepStartAt,omitempty"`
	WakeAt       string `json:"wakeAt,omitempty"`
}

func (a *App) GetAppearanceClock() (AppearanceClockDTO, error) {
	now := a.currentTime().UTC()
	state, err := a.localEstimate(a.applicationContext(), now)
	if err != nil {
		return AppearanceClockDTO{}, err
	}
	if state.Status != "estimated" || len(state.Estimate.PredictedSleepWindows) == 0 {
		return AppearanceClockDTO{Status: state.Status}, nil
	}
	window := state.Estimate.PredictedSleepWindows[0].Interval
	return AppearanceClockDTO{
		Status:       "estimated",
		SleepStartAt: window.Start.UTC.Format(time.RFC3339),
		WakeAt:       window.End.UTC.Format(time.RFC3339),
	}, nil
}
