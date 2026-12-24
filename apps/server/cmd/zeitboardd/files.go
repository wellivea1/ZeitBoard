package main

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

// replaceFile puts a whole file in place, so that whoever reads it never finds
// half of one.
func replaceFile(path string, data []byte) error {
	temporary := path + ".new"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// whileThere ends when a folder does: whoever reads its files has gone.
func whileThere(parent context.Context, folder string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	go func() {
		look := time.NewTicker(time.Second)
		defer look.Stop()
		for {
			if _, err := os.Stat(filepath.Clean(folder)); err != nil {
				cancel()
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-look.C:
			}
		}
	}()
	return ctx, cancel
}
