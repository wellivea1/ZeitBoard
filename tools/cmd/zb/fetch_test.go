package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnlyTheVeryFileThatWasPinnedIsUsed(t *testing.T) {
	asked, content := 0, "the compiler"
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		_, _ = w.Write([]byte(content))
	}))
	defer elsewhere.Close()
	here := &tool{root: t.TempDir()}
	// The sum of "the compiler".
	wanted := fetched{name: "compiler.exe", address: elsewhere.URL, sha256: "8f8ddf5ba31ed2ea08d2cfd9d0e7e4f5b5b4cf2dd6f0c37a4e7a0a3f8a5fbb11"}
	if _, err := here.fetch(wanted); err == nil || !strings.Contains(err.Error(), "its SHA-256 is ") {
		t.Fatalf("another file was taken: %v", err)
	} else {
		wanted.sha256 = strings.Split(err.Error(), "its SHA-256 is ")[1]
	}
	if left, _ := filepath.Glob(filepath.Join(here.root, ".tools", "*")); len(left) != 0 {
		t.Fatalf("the refused file stays: %v", left)
	}
	path, err := here.fetch(wanted)
	if err != nil {
		t.Fatal(err)
	}
	asked = 0
	if again, err := here.fetch(wanted); err != nil || again != path || asked != 0 {
		t.Fatalf("it was fetched again: %v, %v", asked, err)
	}
	// One that changed on the disk since is not used either.
	if err := os.WriteFile(path, []byte("another"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := here.fetch(wanted); err != nil || asked != 1 {
		t.Fatalf("a changed file is used: %v, %v", asked, err)
	}
}
