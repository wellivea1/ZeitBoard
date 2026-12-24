//go:build !windows && !linux

package regional

// Elsewhere there is no regional format ZeitBoard reads, so the clock stays
// the one ZeitBoard has always written until the person chooses another.
func platformTwentyFourHour() bool { return false }
