package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"non24.app/core/platform/firewall"
	storage "non24.app/core/storage/sqlite"
	"non24.app/desktop/platform/autostart"
)

// What the setup file and Windows ask of the program without opening it, and
// what the setup file leaves beside it (ADR-0093).

const (
	// quitFlag has the ZeitBoard that runs end, for an update. Without one there
	// is nothing to do.
	quitFlag = "--quit"
	// checkFlag says whether this program could start on this computer, before
	// the one it replaces is let go. It opens nothing of anyone's.
	checkFlag = "--check"
	// forgetFlag takes back what ZeitBoard told the system, when it is removed.
	// With recordsFlag it deletes everything recorded here too, for good.
	forgetFlag  = "--forget"
	recordsFlag = "--delete-records"

	installedName = "installed.json"

	forgetPatience = 3 * time.Minute
	// deletePatience covers the web view, which holds its files for a moment
	// after its window has gone.
	deletePatience = 15 * time.Second
)

// answerCommandLine does what a flag asks for, and says whether there was one.
func answerCommandLine(args []string) (answered bool, err error) {
	program, _ := os.Executable()
	switch {
	case slices.Contains(args, firewall.AllowFlag):
		// Windows has just asked whether this may be done, and was told Yes: this
		// process has an administrator's rights, and gives them up by ending.
		return true, firewall.Allow(program)
	case slices.Contains(args, firewall.ForgetFlag):
		return true, firewall.Forget(program)
	case slices.Contains(args, quitFlag):
		// If one runs, the toolkit hands it these arguments and ends this
		// process here. See onSecondInstance.
		application.New(application.Options{Name: "ZeitBoard", SingleInstance: (&App{}).singleInstance()})
		return true, nil
	case slices.Contains(args, checkFlag):
		return true, canStart()
	case slices.Contains(args, forgetFlag):
		return true, forgetThisProgram(program, slices.Contains(args, recordsFlag))
	}
	return false, nil
}

// canStart tries what every start needs: the window's files, and records.
func canStart() error {
	page, err := assets.ReadFile("frontend/dist/index.html")
	if err != nil || len(page) == 0 {
		return errors.New("the window's files are missing")
	}
	store, err := storage.Open(":memory:")
	if err != nil {
		return err
	}
	return store.Close()
}

func forgetThisProgram(program string, records bool) error {
	entry := autostart.New(program)
	started, err := entry.Read()
	if err == nil && started.MatchesCurrent {
		err = entry.Set(false, false)
	}
	ctx, cancel := context.WithTimeout(context.Background(), forgetPatience)
	defer cancel()
	// Told No, the rule stays. It names a program that is gone, and does nothing.
	if asked := firewall.AskToForget(ctx, program); asked != nil && !errors.Is(asked, firewall.ErrRefused) {
		err = errors.Join(err, asked)
	}
	if folder, found := webViewFolder(); found == nil {
		err = errors.Join(err, deleteFolder(folder))
		_ = os.Remove(filepath.Dir(folder)) // Unless something else is in it.
	}
	if records {
		folder, found := desktopDataDir()
		if found == nil {
			found = deleteFolder(folder)
		}
		err = errors.Join(err, found)
	}
	return err
}

// deleteFolder deletes a folder of ZeitBoard's own, and waits for whoever still
// holds something in it.
func deleteFolder(folder string) error {
	for deadline := time.Now().Add(deletePatience); ; time.Sleep(250 * time.Millisecond) {
		err := os.RemoveAll(folder)
		if err == nil || time.Now().After(deadline) {
			return err
		}
	}
}

// installedAs reads what the setup file was told runs on this computer.
func installedAs(folder string) string {
	data, err := os.ReadFile(filepath.Join(folder, installedName))
	var installed struct {
		Runs string `json:"runs"`
	}
	if err != nil || json.Unmarshal(data, &installed) != nil || installed.Runs != runsApp {
		return runsBoth
	}
	return runsApp
}

func programFolder() string {
	program, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(program)
}
