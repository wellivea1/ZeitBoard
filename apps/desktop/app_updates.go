package main

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"time"

	"non24.app/core/version"
)

// Which version this is, and whether there is a newer one. ZeitBoard asks GitHub
// when it is told to, or once a day when that was ticked. It downloads nothing by
// itself: the newer version is had from the release's own page.

const (
	updatesFileName = "updates.json"
	updatesSchema   = "updates-v1"

	updateFoundAnnouncement = "zeitboard:update-found"
	updateEvery             = 24 * time.Hour
	updateLookInterval      = time.Hour
)

var releasesHTTP version.Doer = &http.Client{Timeout: 30 * time.Second}

type updateState struct {
	Daily   bool      `json:"daily"`
	Newest  string    `json:"newest"`
	AskedAt time.Time `json:"askedAt"`
	// Hidden is a version its owner does not want to hear about again.
	Hidden string `json:"hidden"`
}

// UpdateDTO is this version, and the newest one ZeitBoard knows of.
type UpdateDTO struct {
	Version string `json:"version"`
	Daily   bool   `json:"daily"`
	// Newest is set when it is newer than this one.
	Newest string `json:"newest"`
	// Asked says that GitHub was asked at least once.
	Asked bool `json:"asked"`
	// Hidden says that its owner has hidden the word of it.
	Hidden bool `json:"hidden"`
	// Removable says that ZeitBoard removes itself, on a system whose own list
	// of apps does not hold it.
	Removable bool `json:"removable"`
	// Addable says that it can still be added to the applications.
	Addable bool `json:"addable"`
	// Licences says that the text for GetLicences came with this ZeitBoard. A
	// developer's build has none.
	Licences bool `json:"licences"`
}

type UpdateInput struct {
	Daily bool `json:"daily"`
}

func updatesStore(path string) localSettingsStore[updateState] {
	return localSettingsStore[updateState]{
		Path: path, Schema: updatesSchema, Name: "updates",
		Validate: func(updateState) error { return nil },
	}
}

func (a *App) GetUpdate() UpdateDTO {
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	state, _ := a.updateStateLocked()
	return updateDTO(state)
}

func updateDTO(state updateState) UpdateDTO {
	_, _, added, addable := addedFile()
	dto := UpdateDTO{Version: version.Number, Daily: state.Daily, Asked: !state.AskedAt.IsZero(), Removable: added, Addable: addable, Licences: hasLicences(licencesFolder())}
	if version.Newer(state.Newest, version.Number) {
		dto.Newest, dto.Hidden = state.Newest, state.Hidden == state.Newest
	}
	return dto
}

func (a *App) updateStateLocked() (updateState, uint64) {
	if a.configDir == "" {
		return updateState{}, 0
	}
	state, revision, found, _, err := updatesStore(filepath.Join(a.configDir, updatesFileName)).read()
	if err != nil || !found {
		return updateState{}, revision
	}
	return state, revision
}

func (a *App) changeUpdates(change func(*updateState)) (UpdateDTO, error) {
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	state, revision := a.updateStateLocked()
	change(&state)
	if a.configDir == "" {
		return updateDTO(state), nil
	}
	if err := updatesStore(filepath.Join(a.configDir, updatesFileName)).write(state, revision+1); err != nil {
		return UpdateDTO{}, errors.New("That could not be saved. Try again.")
	}
	return updateDTO(state), nil
}

// SetDailyUpdates has ZeitBoard ask once a day, or no longer. It asks at once
// when it is turned on.
func (a *App) SetDailyUpdates(input UpdateInput) (UpdateDTO, error) {
	dto, err := a.changeUpdates(func(state *updateState) { state.Daily = input.Daily })
	if err == nil && input.Daily {
		a.updateLooker.nudge()
	}
	return dto, err
}

// LookForUpdate asks GitHub now.
func (a *App) LookForUpdate() (UpdateDTO, error) {
	newest, err := version.Latest(a.applicationContext(), releasesHTTP)
	if err != nil {
		return UpdateDTO{}, err
	}
	return a.changeUpdates(func(state *updateState) { state.Newest, state.AskedAt = newest, a.currentTime().UTC() })
}

// HideUpdate stops Home from naming the version found; the next one is named
// again.
func (a *App) HideUpdate() (UpdateDTO, error) {
	return a.changeUpdates(func(state *updateState) { state.Hidden = state.Newest })
}

// OpenUpdatePage opens the page the newer version is downloaded from.
func (a *App) OpenUpdatePage() {
	openInBrowser(a.applicationContext(), version.Page(a.GetUpdate().Newest))
}

func (a *App) startUpdateLooker(parent context.Context) {
	a.updateLooker.start(parent, updateLookInterval, a.lookForUpdateDaily)
}

func (a *App) lookForUpdateDaily(ctx context.Context) {
	a.updateMu.Lock()
	state, _ := a.updateStateLocked()
	a.updateMu.Unlock()
	if !state.Daily || a.currentTime().Sub(state.AskedAt).Abs() < updateEvery || ctx.Err() != nil {
		return
	}
	if found, err := a.LookForUpdate(); err == nil && found.Newest != "" {
		a.announce(updateFoundAnnouncement)
	}
}
