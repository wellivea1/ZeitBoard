package main

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// asAdministrator shows the code in a window with the rights to make one:
// Windows asks first.
func asAdministrator() error {
	if windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("The server's records could not be opened.")
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(program)
	if err != nil {
		return err
	}
	arguments, _ := windows.UTF16PtrFromString("pair")
	if err := windows.ShellExecute(0, verb, file, arguments, nil, windows.SW_SHOWNORMAL); err != nil {
		return errors.New("Showing a code needs an administrator, and Windows was told No.")
	}
	return nil
}

// terminalDraws lets the console draw a QR Code, and gives what puts it back.
func terminalDraws() func() {
	const utf8 = 65001
	console := windows.Handle(os.Stdout.Fd())
	var mode uint32
	if windows.GetConsoleMode(console, &mode) != nil {
		return func() {} // Not a console.
	}
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	setPage, page := kernel.NewProc("SetConsoleOutputCP"), kernel.NewProc("GetConsoleOutputCP")
	before, _, _ := page.Call()
	_, _, _ = setPage.Call(utf8)
	_ = windows.SetConsoleMode(console, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
	return func() {
		_, _, _ = setPage.Call(before)
		_ = windows.SetConsoleMode(console, mode)
	}
}
