package sandbox

import (
	"os"
	"path/filepath"
	"testing"
)

func TestASandboxIsOnlyExpectedWhereOneCanBeMade(t *testing.T) {
	written := func(name, script string, mode os.FileMode) string {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	proxy := written("proxy", "exit 0", 0o700)
	for name, trial := range map[string]struct {
		bubblewrap, messages string
		want                 bool
	}{
		"it can be made":      {written("bwrap", "exit 0", 0o700), proxy, true},
		"the system forbids":  {written("bwrap", "echo 'bwrap: setting up uid map: Permission denied' >&2; exit 1", 0o700), proxy, false},
		"nothing to make it":  {filepath.Join(t.TempDir(), "bwrap"), proxy, false},
		"nothing passes on":   {written("bwrap", "exit 0", 0o700), filepath.Join(t.TempDir(), "proxy"), false},
		"that does not start": {written("bwrap", "exit 0", 0o700), written("proxy", "exit 0", 0o600), false},
	} {
		if got := possible(trial.bubblewrap, trial.messages); got != trial.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
