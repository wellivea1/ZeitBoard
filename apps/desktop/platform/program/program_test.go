package program

import (
	"os"
	"slices"
	"testing"
)

func TestAnAppImageIsStartedByItsOwnFile(t *testing.T) {
	const image, unpacked = "/home/me/ZeitBoard.AppImage", "/tmp/.mount_ZeitBo1"
	for running, want := range map[string]string{
		unpacked + "/usr/bin/ZeitBoard": image,
		// Built by hand, and started from the terminal of another AppImage.
		"/home/me/zeitboard/ZeitBoard": "/home/me/zeitboard/ZeitBoard",
		unpacked + "2/ZeitBoard":       unpacked + "2/ZeitBoard",
	} {
		if got := startedWith(running, image, unpacked); got != want {
			t.Errorf("%s is started with %s, want %s", running, got, want)
		}
	}
	own, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Path(); err != nil || got != own || FromAppImage() {
		t.Fatalf("this test is started with %s, %v", got, err)
	}
}

func TestOtherProgramsGetTheComputersOwnEnvironment(t *testing.T) {
	const unpacked = "/tmp/.mount_ZeitBo1"
	got := without([]string{
		"HOME=/home/me", "APPIMAGE=/home/me/ZeitBoard.AppImage", "APPDIR=" + unpacked, "OWD=/home/me",
		"PATH=" + unpacked + "/usr/bin:/usr/local/bin:/usr/bin",
		"LD_LIBRARY_PATH=" + unpacked + "/usr/lib:" + unpacked + "/usr/lib64",
		"GTK_PATH=" + unpacked + "/usr/lib/gtk-4.0", "EMPTY=",
		"XDG_DATA_DIRS=" + unpacked + "/usr/share:/usr/share",
	}, unpacked)
	if want := []string{"HOME=/home/me", "PATH=/usr/local/bin:/usr/bin", "EMPTY=", "XDG_DATA_DIRS=/usr/share"}; !slices.Equal(got, want) {
		t.Fatalf("they get %q", got)
	}
	// Going without a sandbox is for ZeitBoard's own pages, not for a browser.
	if got := without([]string{"HOME=/home/me", NoSandboxEnv + "=1", "OWD=/srv"}, ""); !slices.Equal(got, []string{"HOME=/home/me", "OWD=/srv"}) {
		t.Fatalf("outside an AppImage they get %q", got)
	}
}
