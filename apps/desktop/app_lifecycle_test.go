package main

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"non24.app/desktop/platform/autostart"
	"non24.app/desktop/platform/tray"
)

func lifecycleApp(t *testing.T) (*App, *atomic.Int32, *atomic.Int32, *atomic.Int32) {
	t.Helper()
	a := newTestApp(t)
	show, hide, quit := &atomic.Int32{}, &atomic.Int32{}, &atomic.Int32{}
	a.window.actions = windowActions{show: func(context.Context) { show.Add(1) }, hide: func(context.Context) { hide.Add(1) }, quit: func(context.Context) { quit.Add(1) }}
	return a, show, hide, quit
}

// waitFor gives something that happens on its own time a few seconds to happen.
func waitFor(t *testing.T, what string, happened func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !happened(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s did not happen", what)
		}
	}
}

func TestHiddenLaunchRecoversWhenTrayUnavailableInEitherStartupOrder(t *testing.T) {
	for _, domFirst := range []bool{false, true} {
		a, show, _, _ := lifecycleApp(t)
		a.window.startHidden = true
		if domFirst {
			a.onDomReady(context.Background())
			a.setTrayAvailable(false)
		} else {
			a.setTrayAvailable(false)
			a.onDomReady(context.Background())
		}
		if show.Load() != 1 {
			t.Fatal("hidden launch was stranded or shown twice")
		}
		if a.beforeClose(context.Background()) {
			t.Fatal("tray failure prevented closing")
		}
		if err := a.HideWindow(); err == nil {
			t.Fatal("hid without a recovery surface")
		}
	}
}

func TestCloseHidesButExplicitQuitAndTrayLossDoNot(t *testing.T) {
	a, show, hide, quit := lifecycleApp(t)
	a.window.startHidden = true
	a.setTrayAvailable(true)
	a.onDomReady(context.Background())
	if show.Load() != 0 {
		t.Fatal("background launch opened a window despite usable tray")
	}
	if !a.beforeClose(context.Background()) || hide.Load() != 1 || a.closing.Load() {
		t.Fatal("ordinary close stopped the process")
	}
	a.setTrayAvailable(false)
	if show.Load() != 1 {
		t.Fatal("lost tray did not reveal the window")
	}
	a.setTrayAvailable(true)
	a.QuitApp()
	waitFor(t, "quitting", func() bool { return quit.Load() == 1 })
	if a.beforeClose(context.Background()) || !a.closing.Load() {
		t.Fatal("explicit quit was intercepted as hide")
	}
}

// The toolkit's quit waits for shutdown, and shutdown for the icon's thread. A
// quit chosen from the icon's menu runs on that thread, so if it waited for the
// toolkit, ZeitBoard would hang there for good, as the first trial of Wails 3 did.
func TestQuittingFromTheIconDoesNotWaitForTheToolkit(t *testing.T) {
	a, _, _, _ := lifecycleApp(t)
	icon := &menuTray{}
	a.tray = icon
	iconFree, quitDone := make(chan struct{}), make(chan struct{})
	a.window.actions.quit = func(context.Context) { <-iconFree; close(quitDone) }
	a.startDesktopTray(context.Background())
	t.Cleanup(a.stopMedicationReminderService)
	icon.callbacks.Quit()
	if !a.closing.Load() {
		t.Fatal("the quit was not noted")
	}
	close(iconFree)
	select {
	case <-quitDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the toolkit was never asked to quit")
	}
}

type menuTray struct{ callbacks tray.Callbacks }

func (m *menuTray) Start(callbacks tray.Callbacks) error { m.callbacks = callbacks; return nil }
func (m *menuTray) Notify(string, string) error          { return nil }
func (m *menuTray) Stop() error                          { return nil }

func TestSecondLaunchReopensExistingWindowWithoutInterruptingBackgroundLaunch(t *testing.T) {
	a, show, _, _ := lifecycleApp(t)
	a.window.startHidden = true
	a.setTrayAvailable(true)
	a.onSecondInstance([]string{"--background"})
	a.onSecondInstance([]string{})
	if show.Load() != 0 {
		t.Fatal("show happened before webview readiness")
	}
	a.onDomReady(context.Background())
	if show.Load() != 1 {
		t.Fatal("manual second launch was dropped")
	}
	a.onSecondInstance([]string{"--background"})
	if show.Load() != 1 {
		t.Fatal("background launch interrupted the window")
	}
	a.onSecondInstance(nil)
	if show.Load() != 2 {
		t.Fatal("manual launch did not reopen")
	}
	first := filepath.Join(t.TempDir(), "first")
	if desktopInstanceID(first) == desktopInstanceID(first+"-other") {
		t.Fatal("isolated profiles share an instance")
	}
}

type fakeAutostart struct {
	value   autostart.Registration
	writes  int
	failure bool
}

func (f *fakeAutostart) Read() (autostart.Registration, error) { return f.value, nil }
func (f *fakeAutostart) Set(enabled, hidden bool) error {
	if f.failure {
		return errors.New("synthetic denied registry write")
	}
	f.writes++
	f.value = autostart.Registration{Available: true, Registered: enabled, MatchesCurrent: enabled, StartHidden: hidden}
	return nil
}

func TestLoginStartupIsExplicitAndDoesNotGrantCollectionOrSync(t *testing.T) {
	a, _, _, _ := lifecycleApp(t)
	fake := &fakeAutostart{value: autostart.Registration{Available: true}}
	a.startupControl = fake
	if s, err := a.GetStartupSettings(); err != nil || s.Registered || fake.writes != 0 {
		t.Fatalf("implicit startup write: %#v %v", s, err)
	}
	if s, err := a.SetStartupSettings(StartupSettingsInput{Enabled: true, StartHidden: true}); err != nil || !s.Registered || fake.writes != 1 {
		t.Fatalf("explicit startup: %#v %v", s, err)
	}
	activity, err := a.GetActivityCollection()
	if err != nil || activity.Enabled {
		t.Fatal("startup granted activity consent")
	}
	sync, err := a.GetBackendSyncStatus()
	if err != nil || sync.Enabled {
		t.Fatal("startup enrolled a backend")
	}
	fake.failure = true
	if _, err := a.SetStartupSettings(StartupSettingsInput{}); err == nil {
		t.Fatal("failed write reported success")
	}
	if s, err := a.GetStartupSettings(); err != nil || !s.Registered {
		t.Fatal("failed write forgot durable registration")
	}
}

// Away from Windows nothing registers ZeitBoard at sign-in, so Settings says
// what does on that system rather than offer a switch that cannot work.
func TestEachSystemIsToldWhatStartsZeitBoardAtSignIn(t *testing.T) {
	a, _, _, _ := lifecycleApp(t)
	a.startupControl = &fakeAutostart{}
	if s, err := a.GetStartupSettings(); err != nil || s.Available || s.Message != noLoginStartup(runtime.GOOS) {
		t.Fatalf("startup where it cannot register: %#v %v", s, err)
	}
	for goos, want := range map[string]string{"darwin": "Login Items", "linux": "startup applications"} {
		if message := noLoginStartup(goos); !strings.Contains(message, want) || strings.Contains(message, "Windows") {
			t.Errorf("%s is told %q", goos, message)
		}
	}
}
