package assistant

import (
	"encoding/json"
	"time"

	"non24.app/core/agentactions"
	"non24.app/core/domain"
	"non24.app/server/internal/provider"
	"non24.app/server/internal/store"
)

const SchemaVersion = "v1"

type MessageRequest struct {
	SchemaVersion string `json:"schema_version"`
	Message       string `json:"message"`
	// Earlier are the last few exchanges still on the owner's screen, oldest
	// first, so that an answer to the assistant's own question makes sense.
	Earlier []EarlierExchange `json:"earlier,omitempty"`
	// WordsOnly is an owner who wants no figures under an answer.
	WordsOnly bool            `json:"words_only,omitempty"`
	Context   PlanningContext `json:"context"`
}

// EarlierExchange is something the owner asked, what the assistant answered, and
// the time it suggested with it, if it did.
type EarlierExchange struct {
	Asked      string `json:"asked"`
	Answered   string `json:"answered"`
	ProposalID string `json:"proposal_id,omitempty"`
	// Shown are the figures drawn with the answer, as MessageResponse gave them.
	Shown json.RawMessage `json:"shown,omitempty"`
}

type PlanningContext struct {
	ZoneID string    `json:"zone_id"`
	Now    time.Time `json:"now"`
	// Clock is the clock the owner reads times on: "24", or "12" or nothing for
	// the twelve-hour one.
	Clock        string                `json:"clock,omitempty"`
	EstimateID   string                `json:"estimate_id,omitempty"`
	Tasks        []TaskContext         `json:"tasks,omitempty"`
	Availability []AvailabilityContext `json:"availability,omitempty"`
	// FixedEvents are everything planned in the next seven days at least,
	// with a forecast or without one.
	FixedEvents []FixedEventContext `json:"fixed_events,omitempty"`
	// MentionedPeople are those the owner's message names, by their place in
	// the owner's list as the snapshot gives it. Their names stay on the
	// owner's computer.
	MentionedPeople []string `json:"mentioned_people,omitempty"`
	// Snapshot is the desktop's assistant snapshot in its planning view
	// (ADR-0049): now, the night ahead, the next three days and what awaits
	// the owner. It never carries a sleep record or health context.
	Snapshot *SnapshotContext `json:"snapshot,omitempty"`
}

type TaskContext struct {
	TaskID                    string     `json:"task_id"`
	DurationMinutes           int        `json:"duration_minutes"`
	EarliestStartAt           *time.Time `json:"earliest_start_at,omitempty"`
	LatestFinishAt            *time.Time `json:"latest_finish_at,omitempty"`
	PreferredAfterWakeMinutes *int       `json:"preferred_after_wake_minutes,omitempty"`
	MinimumConfidence         string     `json:"minimum_confidence,omitempty"`
	NeedsReview               bool       `json:"needs_review,omitempty"`
	// Mentioned is whether the owner's message shares words with the task's
	// title, which stays on their computer.
	Mentioned bool `json:"mentioned,omitempty"`
	// OpenHours are the only hours it can be done in.
	OpenHours *domain.OpenHours `json:"open_hours,omitempty"`
}

type AvailabilityContext struct {
	Kind       string    `json:"kind"`
	StartAt    time.Time `json:"start_at"`
	EndAt      time.Time `json:"end_at"`
	ZoneID     string    `json:"zone_id"`
	Confidence string    `json:"confidence"`
}

type FixedEventContext struct {
	EventID string `json:"event_id"`
	// TaskID is the task whose accepted time it is, if it is one's.
	TaskID  string    `json:"task_id,omitempty"`
	StartAt time.Time `json:"start_at"`
	EndAt   time.Time `json:"end_at"`
	ZoneID  string    `json:"zone_id"`
	// Mentioned is whether the owner's message shares words with its title,
	// which stays on their computer.
	Mentioned bool `json:"mentioned,omitempty"`
}

type MessageResponse struct {
	SchemaVersion string          `json:"schema_version"`
	Backend       provider.Status `json:"backend"`
	Result        string          `json:"result"`
	Action        string          `json:"action"`
	Answer        string          `json:"answer"`
	// Reason says why the provider gave no answer, when the owner can act
	// on it: a usage limit, a sign-in to renew. The answer says so too.
	Reason    provider.Reason   `json:"reason,omitempty"`
	Proposals []ProposalSummary `json:"proposals"`
	// Figures are drawn under the answer. Shown is the same as the model wrote
	// them, to come back with the next message.
	Figures []Figure        `json:"figures,omitempty"`
	Shown   json.RawMessage `json:"shown,omitempty"`
}

type ProposalSummary struct {
	ProposalID    string               `json:"proposalId"`
	Status        store.ProposalStatus `json:"status"`
	DecisionToken string               `json:"decisionToken,omitempty"`
	Payload       json.RawMessage      `json:"payload"`
}

type DirectProposalRequest struct {
	SchemaVersion     string          `json:"schema_version"`
	RecommendedAction string          `json:"recommended_action"`
	Target            *ActionTarget   `json:"target,omitempty"`
	Context           PlanningContext `json:"context"`
}

type modelAction struct {
	SchemaVersion     string        `json:"schema_version"`
	RecommendedAction string        `json:"recommended_action"`
	Target            *modelTarget  `json:"target"`
	Show              []modelFigure `json:"show"`
	Answer            string        `json:"answer"`
}

// modelTarget is what the chat's model names: a task and its bounds, as every
// proposal does, and the start it has in mind.
type modelTarget struct {
	ActionTarget
	StartAt *time.Time `json:"start_at"`
}

// ActionTarget is what every task proposal names, on every surface.
type ActionTarget = agentactions.TaskTarget

type storedProposalPayload struct {
	ProposalID        string                   `json:"proposal_id"`
	ActionID          string                   `json:"action_id"`
	ScheduleProposals scheduleProposalsPayload `json:"schedule_proposals"`
	Answer            string                   `json:"answer,omitempty"`
	CreatedAt         time.Time                `json:"created_at"`
	ExpiresAt         time.Time                `json:"expires_at"`
}

type scheduleProposalsPayload struct {
	SchemaVersion    string                    `json:"schema_version"`
	RequestID        string                    `json:"request_id"`
	GeneratedAt      time.Time                 `json:"generated_at"`
	AlgorithmVersion string                    `json:"algorithm_version"`
	Proposals        []scheduleProposalPayload `json:"proposals"`
	Unplaced         []unplacedPayload         `json:"unplaced"`
}

type scheduleProposalPayload struct {
	ProposalID       string            `json:"proposal_id"`
	TaskID           string            `json:"task_id"`
	StartAt          time.Time         `json:"start_at"`
	EndAt            time.Time         `json:"end_at"`
	ZoneID           string            `json:"zone_id"`
	Confidence       confidencePayload `json:"confidence"`
	ExplanationCodes []string          `json:"explanation_codes"`
}

type unplacedPayload struct {
	TaskID string `json:"task_id"`
	Reason string `json:"reason"`
}

type confidencePayload struct {
	Level   string   `json:"level"`
	Reasons []string `json:"reasons"`
}
