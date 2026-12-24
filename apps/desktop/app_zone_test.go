package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"testing"
)

// defaultZoneID is where the tests' computer is: they state civil times in
// New York whatever zone the machine running them is in.
const defaultZoneID = "America/New_York"

func TestMain(m *testing.M) {
	bridgeIfAsked()
	systemZone = func() string { return defaultZoneID }
	containOwnServer = true // The firewall is not asked about a test.
	home, err := anAccountOfItsOwn()
	if err != nil {
		log.Fatal(err)
	}
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}

// anAccountOfItsOwn gives the tests a home folder. On Linux ZeitBoard lies in the
// real one itself, with its entry in the menu, and a test of removing it would.
func anAccountOfItsOwn() (string, error) {
	// Go goes on building where it did, for the test that builds the server.
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	home, err := os.MkdirTemp("", "zeitboard-tests-")
	if err != nil {
		return "", err
	}
	for name, folder := range map[string]string{"GOCACHE": filepath.Join(cache, "go-build"), "GOPATH": filepath.Join(user, "go")} {
		if os.Getenv(name) == "" {
			err = errors.Join(err, os.Setenv(name, folder))
		}
	}
	for name, folder := range map[string]string{
		"HOME": "", "XDG_CACHE_HOME": ".cache", "XDG_CONFIG_HOME": ".config", "XDG_DATA_HOME": ".local/share", "XDG_STATE_HOME": ".local/state",
	} {
		err = errors.Join(err, os.Setenv(name, filepath.Join(home, folder)))
	}
	return home, err
}
