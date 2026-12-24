package main

import (
	"path/filepath"
	"testing"
)

func TestTheLicencesAreShownAsTheyCame(t *testing.T) {
	previous := licencesFolder
	t.Cleanup(func() { licencesFolder = previous })
	folder := t.TempDir()
	licencesFolder = func() string { return folder }
	app := newTestApp(t)
	if app.GetUpdate().Licences {
		t.Fatal("a build without the text offers it")
	}
	if _, err := app.GetLicences(); err == nil {
		t.Fatal("text came from nowhere")
	}
	write(t, filepath.Join(folder, noticesFile), "ZeitBoard is made with the work of others.\r\n\r\nReact 19\r\n")
	text, err := app.GetLicences()
	if err != nil || text != "ZeitBoard is made with the work of others.\n\nReact 19\n" || !app.GetUpdate().Licences {
		t.Fatalf("%q, %v", text, err)
	}
	write(t, filepath.Join(folder, packagesFile), "libgtk-4-1=4.14\n")
	if text, err = app.GetLicences(); err != nil || text != "ZeitBoard is made with the work of others.\n\nReact 19\n\nlibgtk-4-1=4.14\n" {
		t.Fatalf("%q, %v", text, err)
	}
}
