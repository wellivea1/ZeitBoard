//go:build !windows

package firewall

import "context"

// Most desktops let such ports through, and there is no one way to ask those
// that do not. The window says what to do when a phone cannot connect.
func open(string) bool                  { return true }
func ask(context.Context, string) error { return nil }
func allow(string) error                { return nil }
func forget(string) error               { return nil }

func askToForget(context.Context, string) error { return nil }
