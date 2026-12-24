package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"non24.app/core/version"
	"non24.app/desktop/internal/applications"
	"non24.app/desktop/platform/autostart"
)

func addingFor(t *testing.T, offer string) (*Adding, *[]string) {
	t.Helper()
	home := t.TempDir()
	followed := &[]string{}
	adding := &Adding{
		own: applications.Applications{
			Program: filepath.Join(home, "bin", "ZeitBoard.AppImage"), Entry: filepath.Join(home, "zeitboard.desktop"),
			Icon: filepath.Join(home, "zeitboard.svg"), Left: filepath.Join(home, "left"),
		},
		opened: filepath.Join(home, "download.AppImage"), offer: offer,
		ended:  func(string) (bool, error) { t.Fatal("it asked one to end that is not there"); return false, nil },
		follow: func(path string) { *followed = append(*followed, path) },
	}
	signIn := map[string]*fakeAutostart{}
	adding.atSignIn = func(program string) autostart.Controller {
		if signIn[program] == nil {
			signIn[program] = &fakeAutostart{value: autostart.Registration{Available: true}}
		}
		return signIn[program]
	}
	write(t, adding.opened, "this version")
	return adding, followed
}

func TestTheFileIsAddedAndOpenedFromThere(t *testing.T) {
	adding, followed := addingFor(t, applications.Add)
	if offer := adding.GetOffer(); offer.Offer != applications.Add || offer.Version != version.Number || offer.There != "" {
		t.Fatalf("it offers %+v", offer)
	}
	if err := adding.Accept(); err != nil {
		t.Fatal(err)
	}
	if readFile(t, adding.own.Program) != "this version" || len(*followed) != 1 || (*followed)[0] != adding.own.Program {
		t.Fatalf("then %q opens", *followed)
	}
}

// Opened as it is for a while, and set to start at sign-in, it does so from its
// new place.
func TestStartingAtSignInFollowsTheFile(t *testing.T) {
	adding, _ := addingFor(t, applications.Add)
	if err := adding.atSignIn(adding.opened).Set(true, true); err != nil {
		t.Fatal(err)
	}
	if err := adding.Accept(); err != nil {
		t.Fatal(err)
	}
	if now, err := adding.atSignIn(adding.own.Program).Read(); err != nil || !now.Registered || !now.StartHidden {
		t.Fatalf("at sign-in: %+v, %v", now, err)
	}
	other, _ := addingFor(t, applications.Add)
	if err := other.Accept(); err != nil {
		t.Fatal(err)
	}
	if now, err := other.atSignIn(other.own.Program).Read(); err != nil || now.Registered {
		t.Fatalf("without being asked to: %+v, %v", now, err)
	}
}

func TestTheFileCanBeOpenedWithoutAddingIt(t *testing.T) {
	adding, followed := addingFor(t, applications.Add)
	if err := adding.OpenAsItIs(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(adding.own.Program); !os.IsNotExist(err) || len(*followed) != 1 || (*followed)[0] != adding.opened {
		t.Fatalf("it was added all the same, or %q opens", *followed)
	}
	if offer := adding.own.Offer(adding.opened); offer != "" {
		t.Fatalf("the next time it offers %q", offer)
	}
}

// The older one is asked to end, and only then replaced.
func TestANewerFileWaitsForTheOneThatRuns(t *testing.T) {
	adding, followed := addingFor(t, applications.Update)
	write(t, adding.own.Program, "the version before")
	asked := 0
	adding.ended = func(path string) (bool, error) {
		if path != adding.own.Program || readFile(t, path) != "the version before" {
			t.Fatal("it was replaced while it ran")
		}
		asked++
		return asked == 3, nil
	}
	if err := adding.Accept(); err != nil {
		t.Fatal(err)
	}
	if asked != 3 || readFile(t, adding.own.Program) != "this version" || len(*followed) != 1 {
		t.Fatalf("asked %d times, then %q opens", asked, *followed)
	}

	// One that is damaged and does not start is replaced all the same.
	broken, _ := addingFor(t, applications.Again)
	write(t, broken.own.Program, "damaged")
	broken.ended = func(string) (bool, error) { return false, errors.New("exec format error") }
	if err := broken.Accept(); err != nil || readFile(t, broken.own.Program) != "this version" {
		t.Fatalf("a damaged one stays: %v", err)
	}
}

func TestAnOlderFileOpensTheNewerOne(t *testing.T) {
	adding, followed := addingFor(t, applications.Older)
	write(t, adding.own.Program, "a later version")
	if err := adding.Accept(); err == nil {
		t.Fatal("an older file went in over a newer one")
	}
	if err := adding.OpenAsItIs(); err != nil || readFile(t, adding.own.Program) != "a later version" || (*followed)[0] != adding.own.Program {
		t.Fatalf("then %q opens, %v", *followed, err)
	}
}
