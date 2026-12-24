package main

import (
	"context"
	_ "embed"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"non24.app/core/version"
	"non24.app/desktop/internal/applications"
	"non24.app/desktop/internal/datafolder"
	"non24.app/desktop/platform/autostart"
	"non24.app/desktop/platform/menu"
	"non24.app/desktop/platform/program"
)

// On Linux ZeitBoard is one file that is downloaded. Opened for the first time,
// it offers to add itself to the person's applications, and a newer file offers
// to take the older one's place (ADR-0094). That is asked in a window of its own,
// before anything recorded is opened, and even while the older one still runs.

//go:embed build/linux/icon.svg
var menuIcon []byte

const endPatience = 20 * time.Second

// Adding is what that window can do.
type Adding struct {
	own    applications.Applications
	opened string
	offer  string

	// ended says whether no ZeitBoard of the applications runs, and asks one
	// that does to end.
	ended func(path string) (bool, error)
	// follow has a ZeitBoard start once this window has closed.
	follow   func(path string)
	atSignIn func(program string) autostart.Controller
}

type AddingDTO struct {
	Offer string `json:"offer"`
	// Version is this file's, and There that of the one that was added.
	Version string `json:"version"`
	There   string `json:"there"`
}

// newAdding is nil unless there is something to ask.
func newAdding(args []string) *Adding {
	if runtime.GOOS != "linux" || !program.FromAppImage() || strings.TrimSpace(os.Getenv(datafolder.Env)) != "" || launchedInBackground(args) {
		return nil
	}
	opened, err := program.Path()
	if err != nil {
		return nil
	}
	own, err := applications.Own()
	if err != nil {
		return nil
	}
	offer := own.Offer(opened)
	if offer == "" {
		return nil
	}
	return &Adding{own: own, opened: opened, offer: offer, ended: askedToEnd, atSignIn: autostart.New}
}

// GetOffer says what can be done with the file that was opened.
func (a *Adding) GetOffer() AddingDTO {
	return AddingDTO{Offer: a.offer, Version: version.Number, There: a.own.Version()}
}

// Accept puts the file among the applications and opens it from there.
func (a *Adding) Accept() error {
	if a.offer == applications.Older {
		return errors.New("This computer has a newer ZeitBoard. Nothing was changed.")
	}
	if a.offer != applications.Add {
		for deadline := time.Now().Add(endPatience); ; time.Sleep(300 * time.Millisecond) {
			ended, err := a.ended(a.own.Program)
			if err != nil {
				break // It does not start any more, so none of it runs.
			}
			if ended {
				break
			}
			if time.Now().After(deadline) {
				return errors.New("ZeitBoard is still running. Quit it in its Settings, then try again.")
			}
		}
	}
	if err := addFile(a.own, a.opened, a.atSignIn); err != nil {
		return err
	}
	a.follow(a.own.Program)
	return nil
}

// addFile moves a file among the applications. One that starts at sign-in goes
// on doing so from there.
func addFile(own applications.Applications, opened string, atSignIn func(program string) autostart.Controller) error {
	before, unread := atSignIn(opened).Read()
	if err := own.Put(opened, menuIcon); err != nil {
		return errors.New("The file could not be moved to your own programs. Check that there is room on the disk, then try again.")
	}
	if unread == nil && before.Registered && before.MatchesCurrent {
		return atSignIn(own.Program).Set(true, before.StartHidden)
	}
	return nil
}

// OpenAsItIs opens the file where it lies, from now on without asking, or the
// one that was added already.
func (a *Adding) OpenAsItIs() error {
	if a.offer != applications.Add {
		a.follow(a.own.Program)
		return nil
	}
	if err := a.own.Leave(a.opened); err != nil {
		return errors.New("That could not be remembered. Check that there is room on the disk, then try again.")
	}
	a.follow(a.opened)
	return nil
}

// askedToEnd starts a ZeitBoard only to have the one that runs end.
func askedToEnd(path string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), endPatience)
	defer cancel()
	asking := exec.CommandContext(ctx, path, quitFlag) //nolint:gosec // The one among the applications.
	asking.Env = program.Environment()
	err := asking.Run()
	var answer *exec.ExitError
	if errors.As(err, &answer) {
		if answer.ExitCode() == quitSentCode {
			return false, nil
		}
		return false, err
	}
	return err == nil, err
}

// show asks, in a small window, and returns once that has closed.
func (a *Adding) show() {
	app := application.New(application.Options{
		Name:     "ZeitBoard",
		Icon:     appIcon,
		Services: []application.Service{application.NewService(a)},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(assets), DisableLogging: true},
		Logger:   slog.New(slog.DiscardHandler), ErrorHandler: sayWhyNoWindow,
		Linux:          application.LinuxOptions{ApplicationID: menu.ApplicationID},
		SingleInstance: &application.SingleInstanceOptions{UniqueID: "zeitboard_adding"},
		Server:         developmentServer(),
	})
	next := ""
	a.follow = func(path string) {
		next = path
		go app.Quit() // The window waits for its answer, and quitting for the window.
	}
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "adding", Title: "ZeitBoard", Width: 620, Height: 400, DisableResize: true,
		BackgroundColour: windowBackground("", app.Env.IsDarkMode()),
		URL:              "/#/add",
	})
	if err := app.Run(); err == nil && next != "" {
		startProgram(next, afterFlag+strconv.Itoa(os.Getpid()))
	}
}

// addedFile is the file this ZeitBoard runs from, and whether it was added or
// could be: it was opened as it is, and no other was added since.
func addedFile() (own applications.Applications, path string, added, addable bool) {
	if runtime.GOOS != "linux" || !program.FromAppImage() {
		return own, "", false, false
	}
	path, err := program.Path()
	if err == nil {
		own, err = applications.Own()
	}
	if err != nil {
		return own, "", false, false
	}
	added = own.Holds(path)
	return own, path, added, !added && own.Version() == ""
}

// AddZeitBoard adds a file that was opened as it is after all, and opens it from
// its new place. A running AppImage can be moved.
func (a *App) AddZeitBoard() error {
	own, path, _, addable := addedFile()
	if !addable {
		return errors.New("There is a ZeitBoard among your applications already.")
	}
	if err := addFile(own, path, autostart.New); err != nil {
		return err
	}
	startProgram(own.Program, afterFlag+strconv.Itoa(os.Getpid()))
	a.leave(a.applicationContext())
	return nil
}

type RemoveInput struct {
	// Records has everything recorded here deleted too, for good.
	Records bool `json:"records"`
}

// RemoveZeitBoard ends ZeitBoard and takes it from this account. Windows does it
// from its own list of apps; an AppImage is on no such list.
func (a *App) RemoveZeitBoard(input RemoveInput) error {
	_, path, added, _ := addedFile()
	if !added {
		return errors.New("ZeitBoard was not added to your applications. Quit it, and delete the file you opened.")
	}
	args := []string{forgetFlag, afterFlag + strconv.Itoa(os.Getpid())}
	if input.Records {
		args = append(args, recordsFlag)
	}
	startProgram(path, args...)
	a.leave(a.applicationContext())
	return nil
}
