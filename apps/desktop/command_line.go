package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"non24.app/core/platform/firewall"
	storage "non24.app/core/storage/sqlite"
	"non24.app/desktop/internal/applications"
	"non24.app/desktop/internal/localagent"
	"non24.app/desktop/platform/autostart"
	"non24.app/desktop/platform/program"
)

// What the setup file and Windows ask of the program without opening it, and
// what the setup file leaves beside it (ADR-0093).

const (
	// quitFlag has the ZeitBoard that runs end, for an update. Without one there
	// is nothing to do. It exits with quitSentCode if there is one.
	quitFlag     = "--quit"
	quitSentCode = 3
	// checkFlag says whether this program could start on this computer, before
	// the one it replaces is let go. It opens nothing of anyone's.
	checkFlag = "--check"
	// forgetFlag takes back what ZeitBoard told the system, when it is removed.
	// With recordsFlag it deletes everything recorded here too, for good.
	forgetFlag  = "--forget"
	recordsFlag = "--delete-records"

	// assistantFlag has it speak with an assistant's program over the standard
	// streams, as zeitboard-local-mcp does. That one lies inside the AppImage on
	// Linux, where nobody can name it.
	assistantFlag = "--assistant"

	installedName = "installed.json"

	forgetPatience = 3 * time.Minute
	// deletePatience covers the web view, which holds its files for a moment
	// after its window has gone.
	deletePatience = 15 * time.Second
)

// answerCommandLine does what a flag asks for, and says whether there was one.
func answerCommandLine(args []string) (answered bool, err error) {
	path, _ := program.Path()
	switch {
	case slices.Contains(args, firewall.AllowFlag):
		// Windows has just asked whether this may be done, and was told Yes: this
		// process has an administrator's rights, and gives them up by ending.
		return true, firewall.Allow(path)
	case slices.Contains(args, firewall.ForgetFlag):
		return true, firewall.Forget(path)
	case slices.Contains(args, quitFlag):
		// If one runs, the toolkit hands it these arguments and ends this
		// process here. See onSecondInstance.
		instance := (&App{}).singleInstance()
		if instance != nil {
			instance.ExitCode = quitSentCode
		}
		application.New(application.Options{Name: "ZeitBoard", SingleInstance: instance})
		return true, nil
	case slices.Contains(args, assistantFlag):
		return true, localagent.RunBridge(context.Background(), os.Stdin, os.Stdout, os.Stderr)
	case slices.Contains(args, checkFlag):
		return true, canStart()
	case slices.Contains(args, forgetFlag):
		waitForPrevious(args)
		return true, forgetThisProgram(path, slices.Contains(args, recordsFlag))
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

func forgetThisProgram(path string, records bool) error {
	entry := autostart.New(path)
	started, err := entry.Read()
	if err == nil && started.MatchesCurrent {
		err = entry.Set(false, false)
	}
	ctx, cancel := context.WithTimeout(context.Background(), forgetPatience)
	defer cancel()
	// Told No, the rule stays. It names a program that is gone, and does nothing.
	if asked := firewall.AskToForget(ctx, path); asked != nil && !errors.Is(asked, firewall.ErrRefused) {
		err = errors.Join(err, asked)
	}
	if runtime.GOOS == "linux" {
		// There it is ZeitBoard itself that adds and removes the file.
		own, found := applications.Own()
		if found == nil {
			found = own.Remove()
		}
		err = errors.Join(err, found)
	}
	if folders, found := webViewFolders(runtime.GOOS); found == nil {
		for _, folder := range folders {
			err = errors.Join(err, deleteFolder(folder))
			if parent := filepath.Dir(folder); filepath.Base(parent) == "ZeitBoard" {
				_ = os.Remove(parent) // Unless something else is in it.
			}
		}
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
	path, err := program.Path()
	if err != nil {
		return ""
	}
	return filepath.Dir(path)
}
