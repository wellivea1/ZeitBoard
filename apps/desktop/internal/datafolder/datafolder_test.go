package datafolder

import (
	"path/filepath"
	"testing"
)

func TestTheRecordsLieWhereTheSystemKeepsSuch(t *testing.T) {
	home := t.TempDir()
	ask := func() (string, error) { return home, nil }
	other := t.TempDir()
	for configured, want := range map[string]string{
		"": filepath.Join(home, ".local", "share", "zeitboard"), "relative": filepath.Join(home, ".local", "share", "zeitboard"),
		other: filepath.Join(other, "zeitboard"),
	} {
		if got, err := onLinux(configured, ask); err != nil || got != want {
			t.Errorf("with %q it is %q, %v", configured, got, err)
		}
	}
	t.Setenv(Env, other)
	if got, err := Dir(); err != nil || got != other {
		t.Fatalf("another folder is %q, %v", got, err)
	}
	t.Setenv(Env, "somewhere")
	if _, err := Dir(); err == nil {
		t.Fatal("a folder that is nowhere in particular was taken")
	}
}
