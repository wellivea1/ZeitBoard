package applications

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"non24.app/core/version"
)

func places(t *testing.T) (Applications, func(name, content string) string) {
	t.Helper()
	home := t.TempDir()
	return Applications{
			Program: filepath.Join(home, "bin", programName), Entry: filepath.Join(home, "share", "applications", "zeitboard.desktop"),
			Icon: filepath.Join(home, "share", "icons", "zeitboard.svg"), Left: filepath.Join(home, "state", "left"),
		}, func(name, content string) string {
			path := filepath.Join(home, name)
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			return path
		}
}

func content(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAFileThatIsLeftWhereItIsIsNotAskedAboutAgain(t *testing.T) {
	own, download := places(t)
	first, second := download("one.AppImage", "one"), download("two.AppImage", "two")
	if err := own.Leave(first); err != nil {
		t.Fatal(err)
	}
	if offer := own.Offer(first); offer != "" {
		t.Errorf("the one that was left offers %q", offer)
	}
	if offer := own.Offer(second); offer != Add {
		t.Errorf("another one offers %q", offer)
	}
}

func TestAFileThatWasOpenedIsAddedAndReplacedByANewerOne(t *testing.T) {
	own, download := places(t)
	first := download("ZeitBoard-x86_64.AppImage", "the first")
	if offer := own.Offer(first); offer != Add {
		t.Fatalf("the first time it offers %q", offer)
	}
	if err := own.Put(first, []byte("<svg/>")); err != nil {
		t.Fatal(err)
	}
	if content(t, own.Program) != "the first" || content(t, own.Icon) != "<svg/>" || own.Version() != version.Number {
		t.Fatalf("version %q was added", own.Version())
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatal("the download is still there")
	}
	if offer := own.Offer(own.Program); offer != "" {
		t.Fatalf("opened from the menu it offers %q", offer)
	}
	entry := content(t, own.Entry)
	for _, line := range []string{"[Desktop Entry]", "Name=ZeitBoard", "Actions=quit;", "[Desktop Action quit]", "--quit"} {
		if !strings.Contains(entry, line) {
			t.Errorf("the entry lacks %s:\n%s", line, entry)
		}
	}

	second := download("ZeitBoard-x86_64(1).AppImage", "the second")
	for there, want := range map[string]string{version.Number: Again, "0.0.1": Update, "99.0.0": Older} {
		changed := strings.Replace(entry, versionKey+"="+version.Number, versionKey+"="+there, 1)
		if err := os.WriteFile(own.Entry, []byte(changed), 0o600); err != nil {
			t.Fatal(err)
		}
		if offer := own.Offer(second); offer != want {
			t.Errorf("over %s it offers %q, want %q", there, offer, want)
		}
	}
	if err := own.Put(second, []byte("<svg/>")); err != nil {
		t.Fatal(err)
	}
	if content(t, own.Program) != "the second" || own.Version() != version.Number {
		t.Fatal("the newer file did not take the older one's place")
	}

	if err := own.Remove(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{own.Program, own.Entry, own.Icon} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s stays", path)
		}
	}
	if err := own.Remove(); err != nil {
		t.Fatalf("a second time: %v", err)
	}
	// An entry whose program somebody deleted by hand does not count.
	if err := os.WriteFile(own.Entry, []byte(entry), 0o600); err != nil {
		t.Fatal(err)
	}
	if own.Version() != "" {
		t.Fatal("a program that is gone has a version")
	}
}
