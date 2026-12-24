package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	calendarcore "non24.app/core/calendar"
	"non24.app/core/estimation"
	"non24.app/core/pairing"
	"non24.app/core/qrcode"
	storage "non24.app/core/storage/sqlite"
	"non24.app/core/version"
)

// Setting ZeitBoard up. Until it is finished, Home is the page that does it: one
// row for each part, in any order, and any of them left out. Afterwards what was
// left out stays on one line under Home. The window words each part; this says
// how each stands, and keeps what was skipped.

const (
	setupFileName = "setup.json"
	setupSchema   = "setup-v1"

	setupStepServer    = "server"
	setupStepPhone     = "phone"
	setupStepNights    = "nights"
	setupStepCalendar  = "calendar"
	setupStepAssistant = "assistant"
	setupStepComputer  = "computer"
	setupStepReaching  = "reaching"

	// setupLookTimeout bounds asking a server elsewhere about the phone and the
	// assistant: the page does not wait for a computer that is off.
	setupLookTimeout = 2 * time.Second
)

// setupPages are the pages the setup may open in the browser, and no others.
var setupPages = map[string]string{
	"phone-app":        version.ReleasesPage + "/latest",
	"takeout":          "https://takeout.google.com/",
	"google-calendar":  "https://calendar.google.com/calendar/r/settings",
	"outlook-calendar": "https://outlook.live.com/calendar/0/options/calendar/SharedCalendars",
	"icloud-calendar":  "https://www.icloud.com/calendar/",
}

// setupState is the file's state.
type setupState struct {
	Finished bool     `json:"finished"`
	Skipped  []string `json:"skipped"`
}

type SetupDTO struct {
	// Open is Home being the setup.
	Open bool `json:"open"`
	// AppOnly is a ZeitBoard set up to have its server on another computer.
	AppOnly bool           `json:"appOnly"`
	Steps   []SetupStepDTO `json:"steps"`
}

// SetupStepDTO is one part and how it stands.
type SetupStepDTO struct {
	ID      string `json:"id"`
	Done    bool   `json:"done"`
	Skipped bool   `json:"skipped"`
	// Unavailable is a part this computer cannot do, such as starting with a
	// system that offers no way to.
	Unavailable bool   `json:"unavailable"`
	Summary     string `json:"summary"`
}

type SetupStepInput struct {
	Step string `json:"step"`
}

type SetupPageInput struct {
	Page string `json:"page"`
}

// PhoneAppDTO is where the phone gets the app, for its camera.
type PhoneAppDTO struct {
	Address string         `json:"address"`
	QRCode  qrcode.Drawing `json:"qrCode"`
}

func setupStore(path string) localSettingsStore[setupState] {
	return localSettingsStore[setupState]{
		Path: path, Schema: setupSchema, Name: "setup",
		Validate: func(state setupState) error {
			for _, step := range state.Skipped {
				if !setupStepKnown(step) {
					return errors.New("not a part of the setup")
				}
			}
			return nil
		},
	}
}

func setupStepKnown(step string) bool {
	return slices.Contains([]string{setupStepServer, setupStepPhone, setupStepNights, setupStepCalendar, setupStepAssistant, setupStepComputer, setupStepReaching}, step)
}

// GetSetup says how far the setup has come.
func (a *App) GetSetup() (SetupDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return SetupDTO{}, err
	}
	a.setupMu.Lock()
	state, _, err := a.setupStateLocked(store)
	a.setupMu.Unlock()
	if err != nil {
		return SetupDTO{}, err
	}
	return a.setupDTO(store, state)
}

// SkipSetupStep leaves a part for later.
func (a *App) SkipSetupStep(input SetupStepInput) (SetupDTO, error) {
	if !setupStepKnown(input.Step) {
		return SetupDTO{}, errors.New("That is not a part of the setup.")
	}
	return a.changeSetup(func(state *setupState) {
		if !slices.Contains(state.Skipped, input.Step) {
			state.Skipped = append(state.Skipped, input.Step)
		}
	})
}

// FinishSetup gives Home back to the nights ahead.
func (a *App) FinishSetup() (SetupDTO, error) {
	return a.changeSetup(func(state *setupState) { state.Finished = true })
}

func (a *App) changeSetup(change func(*setupState)) (SetupDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return SetupDTO{}, err
	}
	a.setupMu.Lock()
	state, revision, err := a.setupStateLocked(store)
	if err == nil {
		change(&state)
		err = a.saveSetupLocked(state, revision+1)
	}
	a.setupMu.Unlock()
	if err != nil {
		return SetupDTO{}, err
	}
	return a.setupDTO(store, state)
}

// setupStateLocked reads the state. The first time there is none, a ZeitBoard
// that already holds a week of nights, or is connected to others, was set up
// before this page existed.
func (a *App) setupStateLocked(store *storage.Store) (setupState, uint64, error) {
	if a.configDir == "" {
		if a.setupState == nil {
			a.setupState = &setupState{}
		}
		return *a.setupState, 0, nil
	}
	state, revision, found, _, err := setupStore(filepath.Join(a.configDir, setupFileName)).read()
	if found && err == nil {
		return state, revision, nil
	}
	inUse, err := a.setUpBefore(store)
	if err != nil {
		return setupState{}, 0, err
	}
	state = setupState{Finished: inUse, Skipped: []string{}}
	return state, 1, a.saveSetupLocked(state, 1)
}

func (a *App) saveSetupLocked(state setupState, revision uint64) error {
	if a.configDir == "" {
		a.setupState = &state
		return nil
	}
	if err := setupStore(filepath.Join(a.configDir, setupFileName)).write(state, revision); err != nil {
		return errors.New("How far the setup has come could not be saved. Try again.")
	}
	return nil
}

func (a *App) setUpBefore(store *storage.Store) (bool, error) {
	ctx := a.applicationContext()
	cfg, _, err := store.LoadSyncConnection(ctx)
	if err != nil {
		return false, err
	}
	nights, err := principalNights(ctx, store)
	if err != nil {
		return false, err
	}
	return cfg.Enabled || nights >= estimation.DefaultConfig().MinimumEpisodes, nil
}

func (a *App) setupDTO(store *storage.Store, state setupState) (SetupDTO, error) {
	ctx, cancel := context.WithTimeout(a.applicationContext(), setupLookTimeout)
	defer cancel()
	cfg, _, err := store.LoadSyncConnection(a.applicationContext())
	if err != nil {
		return SetupDTO{}, err
	}
	dto := SetupDTO{Open: !state.Finished, AppOnly: a.appOnly(cfg)}
	add := func(id string, done bool, summary string) {
		dto.Steps = append(dto.Steps, SetupStepDTO{ID: id, Done: done, Skipped: !done && slices.Contains(state.Skipped, id), Summary: summary})
	}
	devices, err := a.devicesWithin(ctx)
	if err != nil {
		return SetupDTO{}, err
	}
	if dto.AppOnly {
		server := connectedTo(cfg)
		if devices.Problem != "" {
			// Then nothing below knows of the phones and the assistant there.
			server += ". " + devices.Problem
		}
		add(setupStepServer, cfg.Enabled, server)
	}
	phone, err := a.phoneSummary(devices, store)
	if err != nil {
		return SetupDTO{}, err
	}
	add(setupStepPhone, phone != "", phone)
	nights, err := a.nightsSummary(store)
	if err != nil {
		return SetupDTO{}, err
	}
	add(setupStepNights, nights != "", nights)
	calendars, err := store.ListCalendarSources(a.applicationContext())
	if err != nil {
		return SetupDTO{}, err
	}
	if own := ownCalendarCount(calendars); own > 0 {
		add(setupStepCalendar, true, countOf(own, "calendar", "calendars"))
	} else {
		add(setupStepCalendar, false, "")
	}
	account := a.assistantSummary(ctx)
	add(setupStepAssistant, account != "", account)
	startup, err := a.GetStartupSettings()
	if err == nil && startup.Registered && startup.MatchesCurrent {
		add(setupStepComputer, true, "Starts when you sign in")
	} else {
		add(setupStepComputer, false, "")
		dto.Steps[len(dto.Steps)-1].Unavailable = err != nil || !startup.Available
	}
	// The list counts once it has been saved: the working week a new install
	// starts with is a placeholder, not a choice.
	a.reachingMu.RLock()
	reaching := a.reachingRevision > 0
	a.reachingMu.RUnlock()
	add(setupStepReaching, reaching, "")
	return dto, nil
}

func connectedTo(cfg backendSyncConfig) string {
	switch {
	case !cfg.Enabled:
		return ""
	case cfg.ServerName == "":
		return "Connected"
	default:
		return "Connected to " + cfg.ServerName
	}
}

// phoneSummary names the phones that are connected, or is empty. A phone also
// counts once it has sent a night, for a server that cannot be asked just now.
func (a *App) phoneSummary(devices DevicesDTO, store *storage.Store) (string, error) {
	var phones []string
	for _, device := range devices.Devices {
		if device.Kind == pairing.KindPhone {
			phones = append(phones, device.Name)
		}
	}
	night, err := store.NewestSleepEndFrom(a.applicationContext(), storage.ProvenanceAcquisitionHealthConnect)
	if err != nil {
		return "", err
	}
	summary := strings.Join(phones, " and ")
	if len(phones) > 2 {
		summary = countOf(len(phones), "phone", "phones")
	}
	switch {
	case summary != "" && night.IsZero():
		return summary + ", connected. No nights yet.", nil
	case summary != "":
		return summary + ", connected", nil
	case !night.IsZero():
		return "Connected", nil
	default:
		return "", nil
	}
}

// nightsSummary says what was brought in from files or logged, or is empty.
func (a *App) nightsSummary(store *storage.Store) (string, error) {
	ctx := a.applicationContext()
	imports, err := store.SleepImports(ctx)
	if err != nil {
		return "", err
	}
	if len(imports) > 0 {
		sleeps := 0
		for _, one := range imports {
			sleeps += one.Sleeps
		}
		from := imports[0].FileName
		if len(imports) > 1 {
			from = countOf(len(imports), "file", "files")
		}
		return fmt.Sprintf("%s from %s", countOf(sleeps, "night", "nights"), from), nil
	}
	logged, err := store.NewestSleepEndFrom(ctx, storage.ProvenanceAcquisitionManual)
	if err != nil || logged.IsZero() {
		return "", err
	}
	return "Logged in ZeitBoard", nil
}

func (a *App) assistantSummary(ctx context.Context) string {
	connection := a.assistantConnection(ctx)
	if connection.State != "connected" {
		return ""
	}
	if connection.Email == "" {
		return "Signed in"
	}
	return "Signed in as " + connection.Email
}

func countOf(count int, one, many string) string {
	return groupedNumber(count) + " " + plural(count, one, many)
}

// groupedNumber writes 1,204.
func groupedNumber(value int) string {
	digits := fmt.Sprint(value)
	for at := len(digits) - 3; at > 0; at -= 3 {
		digits = digits[:at] + "," + digits[at:]
	}
	return digits
}

// ownCalendarCount counts the calendars the owner connected. ZeitBoard's own,
// the times accepted in Plan and the events added there, are not one: the
// review of 2026-10-28 found "Your calendar" ticked by accepting a time.
func ownCalendarCount(sources []storage.CalendarSourceRecord) int {
	count := 0
	for _, source := range sources {
		if source.Kind != calendarcore.SourceZeitBoard {
			count++
		}
	}
	return count
}

// GetPhoneApp is where the phone's app is downloaded, as an address and as a QR
// Code for the phone's camera.
func (a *App) GetPhoneApp() (PhoneAppDTO, error) {
	address := setupPages["phone-app"]
	drawing, err := qrcode.Draw(address)
	if err != nil {
		return PhoneAppDTO{}, err
	}
	return PhoneAppDTO{Address: address, QRCode: drawing}, nil
}

// OpenSetupPage opens one of the setup's pages in the browser.
func (a *App) OpenSetupPage(input SetupPageInput) error {
	address, ok := setupPages[input.Page]
	if !ok {
		return errors.New("That page is not one ZeitBoard opens.")
	}
	openInBrowser(a.applicationContext(), address)
	return nil
}
