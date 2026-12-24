package repo

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func found(t *testing.T, pattern string, paths ...string) map[string][]string {
	t.Helper()
	root, err := Root()
	if err != nil {
		t.Fatal(err)
	}
	expression, values := regexp.MustCompile(pattern), map[string][]string{}
	for _, wanted := range paths {
		matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(wanted)))
		if err != nil || len(matches) == 0 {
			t.Fatalf("there is no %s, %v", wanted, err)
		}
		for _, path := range matches {
			text, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, match := range expression.FindAllSubmatch(text, -1) {
				name, _ := filepath.Rel(root, path)
				values[string(match[1])] = append(values[string(match[1])], name)
			}
		}
	}
	return values
}

// People come to these files by addresses inside the apps, so a release has to
// hold them under those very names.
func TestTheReleaseHoldsWhatTheAppsLeadTo(t *testing.T) {
	released := found(t, `(?m)^\s+files/(\S+)`, ".github/workflows/release.yml")
	for where, pattern := range map[string]string{
		"core/version/release.go": `/download/([\w.-]+)"`,
		"apps/android/app/src/main/java/org/non24/planner/ui/NewerVersion.kt": `/download/v\$\w+/([\w.-]+)"`,
		"tools/cmd/zb/appimage.go":      `appImageName\s+= "([\w.-]+)"`,
		"tools/cmd/zb/windows_setup.go": `folder, "(ZeitBoard-[\w.-]+)"`,
	} {
		named := found(t, pattern, where)
		if len(named) == 0 {
			t.Errorf("%s names no file any more", where)
		}
		for name := range named {
			if len(released[name]) == 0 {
				t.Errorf("%s names %s, and a release has only %v", where, name, released)
			}
		}
	}
}

// What is stated in more than one file, because each has to name it, says the
// same everywhere.
func TestTheVersionsAgree(t *testing.T) {
	for what, values := range map[string]map[string][]string{
		"ZeitBoard": found(t, `(?m)^(?:const Number =|  "version":) "(\d+\.\d+\.\d+)"`,
			"core/version/version.go", "package.json", "apps/desktop/frontend/package.json", "apps/trusted-web-prototype/package.json"),
		"Go": found(t, `(?m)^(?:go |\s+go-version: ")(\d+\.\d+\.\d+)`,
			"go.work", "tools/go.work", "*/go.mod", "apps/*/go.mod", ".github/workflows/*.yml"),
		"Node.js": found(t, `(?m)^\s+node-version: "(\d+\.\d+\.\d+)"`, ".github/workflows/*.yml"),
	} {
		if len(values) != 1 {
			t.Errorf("%s has several versions: %v", what, values)
		}
	}
}
