package menu

import (
	"os"
	"path/filepath"
	"testing"
)

func TestACommandSurvivesAnyPath(t *testing.T) {
	for want, words := range map[string][]string{
		"/home/me/.local/bin/ZeitBoard.AppImage --background": {"/home/me/.local/bin/ZeitBoard.AppImage", "--background"},
		`"/home/me/My Apps/ZeitBoard.AppImage" --quit`:        {"/home/me/My Apps/ZeitBoard.AppImage", "--quit"},
		`"/home/me/100%% \\$HOME \\"new\\"/Z"`:                {`/home/me/100% $HOME "new"/Z`},
		`"/home/me/back\\\\slash"`:                            {`/home/me/back\slash`},
	} {
		if got := Command(words[0], words[1:]...); got != want {
			t.Errorf("%q is written %s, want %s", words, got, want)
		}
	}
}

func TestAnEntryIsWrittenWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "applications", "zeitboard.desktop")
	for range 2 { // The second time over the first.
		if err := Write(path, []Group{
			{Name: "Desktop Entry", Lines: [][2]string{{"Type", "Application"}, {"Name", "ZeitBoard"}}},
			{Name: "Desktop Action quit", Lines: [][2]string{{"Name", "Quit ZeitBoard"}}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	text, err := os.ReadFile(path)
	if err != nil || string(text) != "[Desktop Entry]\nType=Application\nName=ZeitBoard\n\n[Desktop Action quit]\nName=Quit ZeitBoard\n" {
		t.Fatalf("written as %q, %v", text, err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*")); len(left) != 1 {
		t.Fatalf("something is left beside it: %v", left)
	}
}
