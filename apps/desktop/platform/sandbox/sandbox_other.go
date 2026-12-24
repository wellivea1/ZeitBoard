//go:build !linux

// Package sandbox matters only on Linux. Elsewhere the web view sees to it.
package sandbox

// Prepare does nothing here.
func Prepare() {}
