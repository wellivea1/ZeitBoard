//go:build !windows && !linux

package local

// routers knows none here, so a network is answered only while it is asked for.
func routers() map[int]string { return nil }
