package service

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestAServicesAccountIsTheOneWindowsMakes(t *testing.T) {
	// Every Windows has this one.
	if account := serviceAccount("TrustedInstaller"); account != "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464" {
		t.Fatalf("TrustedInstaller is %s", account)
	}
	if _, err := windows.StringToSid(serviceAccount(Name)); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyAProgramThatAdministratorsPutThereIsRun(t *testing.T) {
	files, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := onlyAdministratorsChange(files + `\ZeitBoard Server\zeitboardd.exe`); err != nil {
		t.Errorf("Program Files: %v", err)
	}
	for _, path := range []string{t.TempDir() + `\zeitboardd.exe`, files + ` of someone\zeitboardd.exe`, files + `\..\zeitboardd.exe`} {
		if err := onlyAdministratorsChange(path); err == nil {
			t.Errorf("%s would be run", path)
		}
	}
}

func TestAFolderOfSomeoneElsesIsNotUsed(t *testing.T) {
	if windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("everything an administrator makes is an administrator's")
	}
	folder := t.TempDir()
	if ownedByAdministrators(folder) {
		t.Fatal("a folder of mine is taken for an administrator's")
	}
	if err := ownFolder(folder); err != ErrForeignFolder { //nolint:errorlint // It is returned as it is.
		t.Fatalf("used it, %v", err)
	}
}
