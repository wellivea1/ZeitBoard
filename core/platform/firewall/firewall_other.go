//go:build !windows && !linux

package firewall

import "context"

func open(string) bool                            { return true }
func ask(context.Context, string) error           { return nil }
func allow(string) error                          { return nil }
func forget(string) error                         { return nil }
func askToForget(context.Context, string) error   { return nil }
func letIn(context.Context, int, []string) string { return "" }
