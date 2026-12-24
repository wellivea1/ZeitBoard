//go:build !windows

package main

import (
	"fmt"
	"os"
)

func webViewMissing() bool { return false }

func tellWithoutWindow(words string) { fmt.Fprintln(os.Stderr, words) }
