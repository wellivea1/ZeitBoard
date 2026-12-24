package main

import (
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"non24.app/desktop/platform/program"
)

// Starting again, after a backup was put back. The new ZeitBoard waits for this
// one to end: two of them never have the records open.

const (
	// afterFlag names the process a start waits for.
	afterFlag = "--after="

	restartPause    = 900 * time.Millisecond // for the window to say so
	previousPatient = 20 * time.Second
)

// startAgain ends ZeitBoard and starts it anew.
func (a *App) startAgain() {
	a.restart.Store(true)
	go func() {
		time.Sleep(restartPause)
		a.leave(a.applicationContext())
	}()
}

// startNext starts the ZeitBoard that follows this one, once this one has let go
// of everything.
func startNext() {
	path, err := program.Path()
	if err != nil {
		log.Print(err)
		return
	}
	startProgram(path, afterFlag+strconv.Itoa(os.Getpid()))
}

// startProgram starts a ZeitBoard that goes on without this one.
func startProgram(path string, args ...string) {
	next := exec.Command(path, args...)
	next.Dir, next.Env = program.WorkingDir(), program.Environment()
	if err := next.Start(); err != nil {
		log.Print(err)
	}
}

// waitForPrevious waits until the process named in the arguments has ended.
func waitForPrevious(args []string) {
	for _, arg := range args {
		if id, named := strings.CutPrefix(arg, afterFlag); named {
			if pid, err := strconv.Atoi(id); err == nil && pid > 0 {
				waitForEnd(pid, previousPatient)
			}
		}
	}
}
