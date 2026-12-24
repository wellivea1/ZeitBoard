//go:build server

package main

// A build for a browser is for working on ZeitBoard. Its server stays on this
// computer.
func init() { containOwnServer = true }
