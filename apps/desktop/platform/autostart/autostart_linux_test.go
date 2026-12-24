package autostart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheEntryNamesTheProgramAndIsFoundAgain(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", folder)
	program := filepath.Join(folder, "my programs", "ZeitBoard.AppImage")
	entry := New(program)
	reads := func(what string, want Registration) {
		t.Helper()
		if got, err := entry.Read(); err != nil || got != want {
			t.Errorf("%s: %+v, %v", what, got, err)
		}
	}
	reads("at first", Registration{Available: true})
	for _, hidden := range []bool{true, false} {
		if err := entry.Set(true, hidden); err != nil {
			t.Fatal(err)
		}
		reads("turned on", Registration{Available: true, Registered: true, MatchesCurrent: true, StartHidden: hidden})
	}
	if got, err := New(filepath.Join(folder, "another.AppImage")).Read(); err != nil || !got.Registered || got.MatchesCurrent {
		t.Errorf("to another copy it is %+v, %v", got, err)
	}

	// Desktops turn an entry off without deleting it.
	path := entry.(entryController).path
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, off := range []string{strings.Replace(string(written), "enabled=true", "enabled=false", 1), string(written) + "Hidden=true\n"} {
		if err := os.WriteFile(path, []byte(off), 0o600); err != nil {
			t.Fatal(err)
		}
		reads("turned off in the desktop's settings", Registration{Available: true})
	}
	for range 2 {
		if err := entry.Set(false, false); err != nil {
			t.Fatal(err)
		}
	}
	reads("turned off", Registration{Available: true})
	if err := New("ZeitBoard").Set(true, true); err == nil {
		t.Error("a program without a folder can start at sign-in")
	}
}
