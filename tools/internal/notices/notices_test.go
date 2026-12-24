package notices

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	path := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(path, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestTheSameLicenceIsGivenOnce(t *testing.T) {
	shared := map[string]string{"LICENSE": "Be kind.\r\n", "README.md": "not a licence"}
	list := strings.Join([]string{
		"example.org/one\tv1.2.0\t" + folder(t, shared),
		"example.org/two\tv0.3.0\t" + folder(t, shared),
		"non24.app/core\t\t" + t.TempDir(),
		"example.org/three\tv1.0.0\t" + folder(t, map[string]string{"COPYING.txt": "Share alike.", "NOTICE": "Made by Three."}),
	}, "\r\n")
	works, err := Modules(list)
	if err != nil {
		t.Fatal(err)
	}
	text := Text(works)
	if strings.Count(text, "Be kind.") != 1 || !strings.Contains(text, "example.org/one 1.2.0\nexample.org/two 0.3.0\n\nBe kind.\n") {
		t.Errorf("a shared licence is not given once:\n%s", text)
	}
	if !strings.Contains(text, "Share alike.\n\nMade by Three.") || strings.Contains(text, "not a licence") || strings.Contains(text, "non24.app") {
		t.Errorf("the text is\n%s", text)
	}
}

func TestSomethingWithoutALicenceIsNotPassedOn(t *testing.T) {
	if _, err := Modules("example.org/none\tv1.0.0\t" + folder(t, map[string]string{"main.go": "package main"})); err == nil {
		t.Fatal("it went unnoticed")
	}
}
