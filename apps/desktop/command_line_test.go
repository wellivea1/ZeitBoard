package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestTheSetupFilesChoiceIsReadBesideTheProgram(t *testing.T) {
	folder := t.TempDir()
	if runs := installedAs(folder); runs != runsBoth {
		t.Fatalf("without a word it runs %q", runs)
	}
	for contents, want := range map[string]string{`{"runs":"app"}`: runsApp, `{"runs":"both"}`: runsBoth, `{"runs":"server"}`: runsBoth, `half`: runsBoth} {
		write(t, filepath.Join(folder, installedName), contents)
		if runs := installedAs(folder); runs != want {
			t.Errorf("%s runs %q, want %q", contents, runs, want)
		}
	}
}

func TestRemovingDeletesTheRecordsOnlyWhenAskedTo(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("ZEITBOARD_DATA_DIR", folder)
	records := filepath.Join(folder, "zeitboard.db")
	write(t, records, "nights")
	pages, err := webViewFolders(runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range pages {
		write(t, filepath.Join(page, "cache"), "a page")
	}
	// Of a program that Windows was never told anything about.
	program := filepath.Join(t.TempDir(), "ZeitBoard.exe")
	if err := forgetThisProgram(program, false); err != nil {
		t.Fatal(err)
	}
	if readFile(t, records) != "nights" {
		t.Fatal("the records went")
	}
	for _, page := range pages {
		if _, err := os.Stat(page); !os.IsNotExist(err) {
			t.Fatalf("the web view's folder stays: %v", err)
		}
	}
	if err := forgetThisProgram(program, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatalf("the records stay: %v", err)
	}
}

func TestAnUpdateHasTheRunningZeitBoardEnd(t *testing.T) {
	app := newTestApp(t)
	ended := make(chan struct{})
	shown := false
	app.window.actions = windowActions{
		show: func(context.Context) { shown = true }, hide: func(context.Context) {},
		quit: func(context.Context) { close(ended) },
	}
	app.ctx = context.Background()
	app.window.ready = true
	app.onSecondInstance([]string{"ZeitBoard.exe", quitFlag})
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("it goes on")
	}
	if shown || !app.closing.Load() {
		t.Fatal("it came forward instead of ending")
	}
}

func TestAnyOtherWordOpensTheWindow(t *testing.T) {
	for _, args := range [][]string{nil, {"--background"}, {"--after=1"}} {
		if answered, err := answerCommandLine(args); answered || err != nil {
			t.Errorf("%v was answered without a window, %v", args, err)
		}
	}
}
