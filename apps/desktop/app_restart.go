package main

import (
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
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
	program, err := os.Executable()
	if err != nil {
		log.Print(err)
		return
	}
	next := exec.Command(program, afterFlag+strconv.Itoa(os.Getpid()))
	next.Dir = mustWorkingDir()
	if err := next.Start(); err != nil {
		log.Print(err)
	}
}

func mustWorkingDir() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	return dir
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
