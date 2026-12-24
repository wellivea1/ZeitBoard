//go:build !windows

package main

import "errors"

func asAdministrator() error {
	return errors.New("Showing a code needs an administrator. Put sudo in front, and try again.")
}

func terminalDraws() func() { return func() {} }
