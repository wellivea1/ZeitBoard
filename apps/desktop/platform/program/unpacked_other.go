//go:build !linux

package program

// KeepUnpacked matters only for an AppImage.
func KeepUnpacked() {}
