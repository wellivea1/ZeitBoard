package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"non24.app/desktop/platform/autostart"
	"non24.app/desktop/platform/program"
	"non24.app/desktop/platform/tray"
)

// Window state is separate from worker lifetime. Tray callbacks and DOM-ready
// can arrive on different goroutines; neither may strand a hidden first launch.
type desktopWindow struct {
	mu              sync.Mutex
	ctx             context.Context
	ready           bool
	trayInitialized bool
	trayAvailable   bool
	startHidden     bool
	showPending     bool
	// reopens is a system where opening ZeitBoard again brings a hidden window
	// back without the icon beside the clock: from the applications menu on
	// Linux, whose usual desktop shows no such icons.
	reopens bool
	actions windowActions
}

// canHide says whether a hidden window can be brought back.
func (w *desktopWindow) canHide() bool { return w.trayAvailable || w.reopens }

type windowActions struct {
	show func(context.Context)
	hide func(context.Context)
	quit func(context.Context)
}

// newDesktopWindow has nothing to show or hide until main gives it the window.
func newDesktopWindow() desktopWindow {
	nothing := func(context.Context) {}
	return desktopWindow{reopens: runtime.GOOS == "linux", actions: windowActions{show: nothing, hide: nothing, quit: nothing}}
}

func launchedInBackground(args []string) bool {
	for _, arg := range args {
		if arg == "--background" {
			return true
		}
	}
	return false
}

func desktopInstanceID(dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	digest := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(dir))))
	return "zeitboard_" + hex.EncodeToString(digest[:16])
}

func (a *App) onDomReady(ctx context.Context) {
	a.window.mu.Lock()
	a.window.ctx, a.window.ready = ctx, true
	show := a.window.showPending || (a.window.startHidden && a.window.trayInitialized && !a.window.canHide())
	a.window.showPending = false
	a.window.mu.Unlock()
	if show {
		a.window.actions.show(ctx)
	}
}

func (a *App) showDesktopWindow() {
	a.window.mu.Lock()
	ctx, ready := a.window.ctx, a.window.ready
	if !ready {
		a.window.showPending = true
	}
	a.window.mu.Unlock()
	if ready {
		a.window.actions.show(ctx)
	}
}

func (a *App) setTrayAvailable(available bool) {
	a.window.mu.Lock()
	changed := !a.window.trayInitialized || a.window.trayAvailable != available
	a.window.trayInitialized, a.window.trayAvailable = true, available
	ctx, stranded := a.window.ctx, a.window.ready && !a.window.canHide()
	a.window.mu.Unlock()
	if changed && stranded && !a.closing.Load() {
		a.window.actions.show(ctx)
	}
}

func (a *App) startDesktopTray(ctx context.Context) {
	err := a.tray.Start(tray.Callbacks{
		Show:                a.showDesktopWindow,
		Quit:                func() { a.leave(ctx) },
		AvailabilityChanged: a.setTrayAvailable,
	})
	if err != nil {
		a.setTrayAvailable(false)
		a.setMedicationReminderError(systemName() + " is not showing ZeitBoard's notifications, so reminders will not appear.")
	} else {
		a.startMedicationReminderService(ctx)
	}
}

// leave ends ZeitBoard. The toolkit's quit returns only once shutdown has, and
// shutdown waits for the icon's own thread, which is often the one asking. So
// nobody who asks waits for it.
func (a *App) leave(ctx context.Context) {
	a.closing.Store(true)
	go a.window.actions.quit(ctx)
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a.closing.Load() {
		return false
	}
	a.window.mu.Lock()
	canHide, unseen := a.window.ready && a.window.canHide(), !a.window.trayAvailable && !a.saidItGoesOn
	a.saidItGoesOn = a.saidItGoesOn || unseen
	a.window.mu.Unlock()
	if canHide {
		a.window.actions.hide(ctx)
		if unseen {
			// Nothing on the screen shows it any more.
			_ = a.tray.Notify("ZeitBoard is still running", "It goes on for your phone and for reminders. Open it again to see it, or quit it in Settings.")
		}
		return true
	}
	a.closing.Store(true)
	return false
}

func (a *App) HideWindow() error {
	a.window.mu.Lock()
	ctx, canHide := a.window.ctx, a.window.ready && a.window.canHide()
	a.window.mu.Unlock()
	if !canHide {
		return errors.New("ZeitBoard could not put its icon beside the clock. Keep the window open, or quit ZeitBoard.")
	}
	a.window.actions.hide(ctx)
	return nil
}

func (a *App) QuitApp() {
	a.window.mu.Lock()
	ctx, ready := a.window.ctx, a.window.ready
	a.window.mu.Unlock()
	if ready {
		a.leave(ctx)
	}
}

// onSecondInstance hears of another start, and of the setup file asking this one
// to end.
func (a *App) onSecondInstance(args []string) {
	switch {
	case slices.Contains(args, quitFlag):
		// The single-instance listener starts before the window and its
		// actions exist. Let startup handle a quit that arrives that early.
		a.serviceMu.Lock()
		defer a.serviceMu.Unlock()
		if a.ctx == nil {
			a.closing.Store(true)
			return
		}
		a.leave(a.ctx)
	case !launchedInBackground(args):
		a.showDesktopWindow()
	}
}

type StartupSettingsInput struct {
	Enabled     bool `json:"enabled"`
	StartHidden bool `json:"startHidden"`
}

type StartupSettingsDTO struct {
	Available      bool `json:"available"`
	Registered     bool `json:"registered"`
	MatchesCurrent bool `json:"matchesCurrent"`
	StartHidden    bool `json:"startHidden"`
	TrayAvailable  bool `json:"trayAvailable"`
	// GoesOn is that closing the window leaves ZeitBoard running.
	GoesOn bool `json:"goesOn"`
	// Message says why it is not available, when it is not.
	Message string `json:"message"`
}

func (a *App) startupControllerLocked() (autostart.Controller, error) {
	if a.startupControl != nil {
		return a.startupControl, nil
	}
	if strings.TrimSpace(os.Getenv("ZEITBOARD_DATA_DIR")) != "" {
		return nil, errors.New("Not offered while ZeitBoard uses a separate data folder.")
	}
	path, err := program.Path()
	if err != nil {
		return nil, errors.New("ZeitBoard could not find its own program file.")
	}
	a.startupControl = autostart.New(path)
	return a.startupControl, nil
}

func (a *App) startupSettingsLocked() (StartupSettingsDTO, error) {
	a.window.mu.Lock()
	result := StartupSettingsDTO{TrayAvailable: a.window.trayAvailable, GoesOn: a.window.canHide()}
	a.window.mu.Unlock()
	controller, err := a.startupControllerLocked()
	if err != nil {
		result.Message = err.Error()
		return result, nil
	}
	registration, err := controller.Read()
	if err != nil {
		return result, errors.New(systemName() + " did not say whether ZeitBoard starts when you sign in.")
	}
	result.Available, result.Registered, result.MatchesCurrent, result.StartHidden = registration.Available, registration.Registered, registration.MatchesCurrent, registration.StartHidden
	if !result.Available {
		result.Message = noLoginStartup(runtime.GOOS)
	}
	return result, nil
}

// noLoginStartup says what starts ZeitBoard at sign-in where it cannot register
// itself.
func noLoginStartup(goos string) string {
	if goos == "darwin" {
		return "ZeitBoard does not add itself to a Mac's login items. To open it when you sign in, add it in System Settings › General › Login Items."
	}
	return "ZeitBoard cannot start by itself on this computer."
}

// systemName is what a sentence calls the system that does something, or did not.
func systemName() string { return systemNameOf(runtime.GOOS) }

func systemNameOf(goos string) string {
	switch goos {
	case "windows":
		return "Windows"
	case "darwin":
		return "Your Mac"
	default:
		return "Your desktop"
	}
}

func (a *App) GetStartupSettings() (StartupSettingsDTO, error) {
	a.startupMu.Lock()
	defer a.startupMu.Unlock()
	return a.startupSettingsLocked()
}

func (a *App) SetStartupSettings(input StartupSettingsInput) (StartupSettingsDTO, error) {
	a.startupMu.Lock()
	defer a.startupMu.Unlock()
	if a.closing.Load() {
		return StartupSettingsDTO{}, errors.New("ZeitBoard is closing. Open it again to change this.")
	}
	controller, err := a.startupControllerLocked()
	if err != nil {
		return StartupSettingsDTO{}, err
	}
	if err := controller.Set(input.Enabled, input.StartHidden); err != nil {
		return StartupSettingsDTO{}, errors.New("That could not be changed. Check that ZeitBoard is installed, and not run from a temporary folder.")
	}
	return a.startupSettingsLocked()
}
