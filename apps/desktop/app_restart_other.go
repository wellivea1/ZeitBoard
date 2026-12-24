//go:build !windows

package main

import (
	"errors"
	"syscall"
	"time"
)

func waitForEnd(pid int, patience time.Duration) {
	for end := time.Now().Add(patience); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
	}
}
