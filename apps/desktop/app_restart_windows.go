package main

import (
	"time"

	"golang.org/x/sys/windows"
)

func waitForEnd(pid int, patience time.Duration) {
	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return // It has ended.
	}
	defer windows.CloseHandle(process)
	_, _ = windows.WaitForSingleObject(process, uint32(patience.Milliseconds()))
}
