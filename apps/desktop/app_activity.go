package main

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"non24.app/core/ingest"
	"non24.app/core/platform/activity"
	storage "non24.app/core/storage/sqlite"
)

type ActivityCollectionInput struct {
	Enabled bool   `json:"enabled"`
	ZoneID  string `json:"zoneId"`
}

type ActivityCollectionDTO struct {
	Enabled     bool        `json:"enabled"`
	Running     bool        `json:"running"`
	Supported   bool        `json:"supported"`
	ZoneID      string      `json:"zoneId"`
	RecordCount int         `json:"recordCount"`
	LastError   string      `json:"lastError"`
	PowerLog    PowerLogDTO `json:"powerLog"`
}

type ActivityExportDTO struct {
	FileName    string `json:"fileName"`
	RecordCount int    `json:"recordCount"`
	Saved       bool   `json:"saved"`
}

var saveActivityDataDialog = runtime.SaveFileDialog

func (a *App) activityCollector(zone string) ingest.Collector {
	if a.activitySource != nil {
		return a.activitySource
	}
	return activity.SafeCollector{ZoneID: zone}
}

func (a *App) activityHealthLocked() ingest.ServiceHealth {
	if a.collector == nil {
		return ingest.ServiceHealth{CollectorIDs: []string{}}
	}
	result := a.collector.Health(a.applicationContext())
	if result.LastError != "" {
		result.LastError = "Recording this computer's activity stopped, because it could not be saved. Turn it off and on again to retry."
	}
	return result
}

func (a *App) startActivityService(ctx context.Context) {
	a.activityMu.Lock()
	defer a.activityMu.Unlock()
	a.activityStarted = true
	a.activityClosed = false
	a.reconcileActivityLocked(ctx)
}

func (a *App) stopActivityService(ctx context.Context) {
	a.activityMu.Lock()
	defer a.activityMu.Unlock()
	a.activityStarted = false
	a.activityClosed = true
	if a.collector != nil {
		_ = a.collector.Stop(ctx)
	}
}

func (a *App) reconcileActivityLocked(ctx context.Context) {
	if !a.activityStarted || a.activityClosed {
		return
	}
	store, err := a.requireStore()
	if err != nil {
		if a.collector != nil {
			_ = a.collector.Stop(ctx)
			a.collector = nil
		}
		a.activityError = "ZeitBoard could not open its records, so this computer's activity is not being recorded."
		return
	}
	pref, err := store.CollectionPreference(ctx, activity.SourceID)
	if err != nil {
		if a.collector != nil {
			_ = a.collector.Stop(ctx)
			a.collector = nil
		}
		a.activityError = "ZeitBoard could not read whether you allowed recording activity, so it is off."
		return
	}
	if !pref.Enabled {
		if a.collector != nil {
			_ = a.collector.Stop(ctx)
			a.collector = nil
		}
		return
	}
	capabilities, err := a.activityCollector(pref.ZoneID).Capabilities(ctx)
	if err != nil || (!capabilities.ActiveIdle && !capabilities.SessionState) {
		a.activityError = "ZeitBoard cannot tell when this computer is in use."
		return
	}
	a.activityError = ""
	if a.collector == nil {
		a.collector = ingest.NewManager(store, a.activityCollector(pref.ZoneID))
	}
	if err := a.collector.Start(ctx); err != nil {
		a.activityError = "Recording this computer's activity could not start."
	}
}

func (a *App) GetActivityCollection() (ActivityCollectionDTO, error) {
	a.activityMu.Lock()
	defer a.activityMu.Unlock()
	return a.activityStatusLocked()
}

func (a *App) activityStatusLocked() (ActivityCollectionDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return ActivityCollectionDTO{}, err
	}
	pref, err := store.CollectionPreference(a.applicationContext(), activity.SourceID)
	if err != nil {
		return ActivityCollectionDTO{}, errors.New("ZeitBoard could not read whether you allowed recording activity.")
	}
	if pref.ZoneID == "" {
		pref.ZoneID = localZoneID()
	}
	capabilities, err := a.activityCollector(pref.ZoneID).Capabilities(a.applicationContext())
	if err != nil {
		return ActivityCollectionDTO{}, errors.New("ZeitBoard could not tell what this computer can record.")
	}
	count, err := store.SourceObservationCount(a.applicationContext(), activity.SourceID)
	if err != nil {
		return ActivityCollectionDTO{}, errors.New("The recorded activity could not be read.")
	}
	health := a.activityHealthLocked()
	lastError := a.activityError
	if health.LastError != "" {
		lastError = health.LastError
	}
	return ActivityCollectionDTO{Enabled: pref.Enabled, Running: health.Running,
		Supported: capabilities.ActiveIdle || capabilities.SessionState, ZoneID: pref.ZoneID,
		RecordCount: count, LastError: lastError,
		PowerLog: a.powerLogStatusLocked(a.applicationContext(), store)}, nil
}

func (a *App) SetActivityCollection(input ActivityCollectionInput) (ActivityCollectionDTO, error) {
	a.activityMu.Lock()
	defer a.activityMu.Unlock()
	if a.activityClosed || a.closing.Load() {
		return ActivityCollectionDTO{}, errors.New("ZeitBoard is closing. Open it again to change this.")
	}
	if _, err := time.LoadLocation(input.ZoneID); err != nil || input.ZoneID == "" || input.ZoneID == "Local" {
		return ActivityCollectionDTO{}, errors.New("Choose a time zone, such as America/New_York.")
	}
	store, err := a.requireStore()
	if err != nil {
		return ActivityCollectionDTO{}, err
	}
	capabilities, err := a.activityCollector(input.ZoneID).Capabilities(a.applicationContext())
	if input.Enabled && (err != nil || (!capabilities.ActiveIdle && !capabilities.SessionState)) {
		return ActivityCollectionDTO{}, errors.New("ZeitBoard cannot tell when this computer is in use.")
	}
	// Persist consent before starting. Revocation is saved before joining the
	// current collector; its bounded final shutdown record describes the stop.
	if err := store.SetCollectionPreference(a.applicationContext(), activity.SourceID, storage.CollectionPreference{Enabled: input.Enabled, ZoneID: input.ZoneID}); err != nil {
		return ActivityCollectionDTO{}, errors.New("Your choice could not be saved, so nothing changed.")
	}
	if a.collector != nil {
		_ = a.collector.Stop(a.applicationContext())
		a.collector = nil
	}
	a.activityError = ""
	a.reconcileActivityLocked(a.applicationContext())
	if input.Enabled {
		// What Windows logged while collection was off is read now, if the
		// owner chose to read it.
		a.powerLogReader.nudge()
	}
	return a.activityStatusLocked()
}

func (a *App) DeleteActivityData(confirmation string) (ActivityCollectionDTO, error) {
	if confirmation != deleteConfirm {
		return ActivityCollectionDTO{}, errors.New("Type DELETE to confirm.")
	}
	a.activityMu.Lock()
	defer a.activityMu.Unlock()
	store, err := a.requireStore()
	if err != nil {
		return ActivityCollectionDTO{}, err
	}
	pref, err := store.CollectionPreference(a.applicationContext(), activity.SourceID)
	if err != nil {
		return ActivityCollectionDTO{}, err
	}
	pref.Enabled = false
	if pref.ZoneID == "" {
		pref.ZoneID = localZoneID()
	}
	if err := store.SetCollectionPreference(a.applicationContext(), activity.SourceID, pref); err != nil {
		return ActivityCollectionDTO{}, errors.New("Recording could not be turned off, so nothing was deleted.")
	}
	// Erasing starts over: the log is not read again until it is chosen again.
	if err := store.SetCollectionPreference(a.applicationContext(), activity.PowerLogSourceID, pref); err != nil {
		return ActivityCollectionDTO{}, errors.New("Reading Windows' log could not be turned off, so nothing was deleted.")
	}
	a.powerLogError = ""
	if a.collector != nil {
		_ = a.collector.Stop(a.applicationContext())
		a.collector = nil
	}
	if err := store.DeleteSourceObservations(a.applicationContext(), activity.SourceID); err != nil {
		return ActivityCollectionDTO{}, errors.New("Recording is off, but what was recorded could not be deleted. Try again.")
	}
	a.activityError = ""
	return a.activityStatusLocked()
}

func (a *App) SaveActivityDataExport() (ActivityExportDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return ActivityExportDTO{}, err
	}
	path, err := saveActivityDataDialog(a.applicationContext(), runtime.SaveDialogOptions{
		Title: "Export recorded activity", DefaultFilename: "zeitboard-activity.json", CanCreateDirectories: true,
		Filters: []runtime.FileFilter{{DisplayName: "JSON files (*.json)", Pattern: "*.json"}},
	})
	if err != nil {
		return ActivityExportDTO{}, errors.New("The place to save it could not be chosen.")
	}
	if path == "" {
		return ActivityExportDTO{}, nil
	}
	var count int
	err = writePrivateStreamAtomic(path, func(out io.Writer) error {
		var err error
		count, err = store.WriteSourceObservations(a.applicationContext(), activity.SourceID, out)
		return err
	})
	if err != nil {
		return ActivityExportDTO{}, errors.New("The activity could not be exported. Nothing was replaced.")
	}
	return ActivityExportDTO{FileName: filepath.Base(path), RecordCount: count, Saved: true}, nil
}
