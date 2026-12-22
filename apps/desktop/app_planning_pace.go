package main

import (
	"errors"
	"path/filepath"
	"time"

	"non24.app/core/domain"
	"non24.app/core/scheduling"
)

// How full the planner may make a day (ADR-0078). Suggestions used to run back
// to back from the first waking hour to the last, which is no plan for someone
// whose sleep is already hard. The owner picks one of three paces, each a break
// between tasks and a most for one waking stretch.

const (
	planningPaceFileName = "planning.json"
	planningPaceSchema   = "v1"
	defaultPlanningPace  = "steady"

	// suggestionStep starts suggestions on a round time. The forecast's edges
	// are not known to the minute, so 9:44 says more than anyone knows.
	suggestionStep = 15 * time.Minute
)

type planningPace struct {
	breaks   time.Duration
	dayLimit time.Duration
}

var planningPaces = map[string]planningPace{
	"gentle": {breaks: 30 * time.Minute, dayLimit: 4 * time.Hour},
	"steady": {breaks: 15 * time.Minute, dayLimit: 6 * time.Hour},
	"full":   {},
}

// PlanningPaceDTO is the pace in use, and its revision for a safe change.
type PlanningPaceDTO struct {
	Pace     string `json:"pace"`
	Revision uint64 `json:"revision"`
}

type PlanningPaceInput struct {
	Pace         string `json:"pace"`
	BaseRevision uint64 `json:"baseRevision"`
}

type planningPaceState struct {
	Pace string `json:"pace"`
}

func planningPaceStore(path string) localSettingsStore[planningPaceState] {
	return localSettingsStore[planningPaceState]{
		Path: path, Schema: planningPaceSchema, Name: "planning",
		Validate: func(state planningPaceState) error {
			if _, known := planningPaces[state.Pace]; !known {
				return errors.New("unknown pace")
			}
			return nil
		},
	}
}

func (a *App) GetPlanningPace() (PlanningPaceDTO, error) {
	a.paceMu.Lock()
	defer a.paceMu.Unlock()
	return a.planningPaceLocked(), nil
}

// SavePlanningPace keeps the pace. A stale base revision loses to what is
// stored, as the other settings files do.
func (a *App) SavePlanningPace(input PlanningPaceInput) (PlanningPaceDTO, error) {
	if _, known := planningPaces[input.Pace]; !known {
		return PlanningPaceDTO{}, errors.New("Choose one of the three paces.")
	}
	a.paceMu.Lock()
	defer a.paceMu.Unlock()
	current := a.planningPaceLocked()
	if input.BaseRevision != current.Revision {
		return current, nil
	}
	next := PlanningPaceDTO{Pace: input.Pace, Revision: current.Revision + 1}
	if a.configDir != "" {
		if err := planningPaceStore(filepath.Join(a.configDir, planningPaceFileName)).write(planningPaceState{Pace: next.Pace}, next.Revision); err != nil {
			return PlanningPaceDTO{}, errors.New("The pace could not be stored, so the previous one is still in use.")
		}
	} else {
		a.pace = next
	}
	return next, nil
}

func (a *App) planningPaceLocked() PlanningPaceDTO {
	fallback := PlanningPaceDTO{Pace: defaultPlanningPace}
	if a.configDir == "" {
		if a.pace.Pace == "" {
			return fallback
		}
		return a.pace
	}
	stored, revision, found, _, err := planningPaceStore(filepath.Join(a.configDir, planningPaceFileName)).read()
	if err != nil || !found {
		return fallback
	}
	return PlanningPaceDTO{Pace: stored.Pace, Revision: revision}
}

func (a *App) currentPlanningPace() planningPace {
	a.paceMu.Lock()
	defer a.paceMu.Unlock()
	return planningPaces[a.planningPaceLocked().Pace]
}

// proposeAtPace finds a time for a task at the owner's pace. A task that has to
// be finished by some time is planned even where the pace would leave it out,
// first in a fuller day and then without the break: a busy day is better than a
// missed deadline.
func proposeAtPace(request scheduling.Request, pace planningPace) (scheduling.Proposal, error) {
	request.Step, request.Break, request.DayLimit = suggestionStep, pace.breaks, pace.dayLimit
	proposal, err := (scheduling.Scheduler{}).Propose(request)
	if err == nil || !hasDeadline(request.Task) {
		return proposal, err
	}
	request.DayLimit = 0
	if fuller, fullerErr := (scheduling.Scheduler{}).Propose(request); fullerErr == nil {
		return fuller, nil
	}
	request.Break = 0
	if tight, tightErr := (scheduling.Scheduler{}).Propose(request); tightErr == nil {
		return tight, nil
	}
	return scheduling.Proposal{}, err
}

func hasDeadline(task domain.FlexibleTask) bool {
	return task.Constraint.Deadline != nil || task.Constraint.LatestFinish != nil
}
