package codequality

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const repository = "../../"

// shownFrom is where the words come from that the owner, or someone with a
// share link, reads.
var shownFrom = []string{
	"core",
	"apps/desktop",
	"apps/server/internal",
	"apps/android/app/src/main/java/org/non24/planner/ui",
	"apps/android/app/src/main/java/org/non24/planner/notices",
	"apps/android/app/src/main/res/values",
}

// readElsewhere is written for an assistant's model or for a terminal, where
// the project's own words are the right ones.
var readElsewhere = []string{
	"core/agentactions/",
	"apps/desktop/app_agent_proposals.go",
	"apps/desktop/app_assistant_snapshot.go",
	"apps/desktop/app_local_agent.go",
	"apps/desktop/app_local_agent_projections.go",
	"apps/desktop/cmd/",
	"apps/desktop/internal/localagent/http.go",
	"apps/desktop/internal/localagent/types.go",
	"apps/server/internal/assistant/context.go",
	"apps/server/internal/mcp/",
	"apps/server/internal/provider/",
}

func TestNoScreenShowsAnInternalWord(t *testing.T) {
	for _, from := range shownFrom {
		phrases, err := Phrases(filepath.Join(repository, from))
		if err != nil {
			t.Fatal(err)
		}
		if len(phrases) == 0 {
			t.Errorf("%s: no words were read, so this no longer checks it", from)
		}
		for _, phrase := range phrases {
			file := strings.TrimPrefix(phrase.File, repository)
			if word := InternalWord(phrase.Text); word != "" && !hasAnyPrefix(file, readElsewhere) {
				t.Errorf("%s:%d says %q to the person reading: %s", file, phrase.Line, word, phrase.Text)
			}
		}
	}
	// A file that moves must not take its exemption with it unnoticed.
	for _, path := range readElsewhere {
		if _, err := os.Stat(filepath.Join(repository, path)); err != nil {
			t.Errorf("%s is exempt but is not there: %v", path, err)
		}
	}
}

func hasAnyPrefix(text string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

// Each language's words are read as a person would meet them, and its code and
// comments are not.
func TestPhrasesReadsWhatEachLanguageShows(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"sample.go": "package sample\n\nimport \"errors\"\n\n// The projection is stale.\n" +
			"var errShown = errors.New(\"The night was \" + \"not saved.\")\n" +
			"var errLogged = errors.New(\"read projection: revision conflict\")\n" +
			"const query = \"SELECT revision FROM projections WHERE id = ?\"\n",
		"sample.tsx": "// A queued projection.\nconst [open, setOpen] = useState<string | null>(null);\n" +
			"const label = `Deleted ${revision.title} for good.`;\n" +
			"export const Row = () => (\n  <p className=\"revision-row wide\" title=\"Kept on this computer\">\n    Your last night{\" \"}\n  </p>\n);\n",
		"sample.kt":     "/* A revision. */\nval title = \"Your nights\"\nval key = \"revision_key\"\n",
		"sample.gohtml": "<style>.revision{}</style>\n<p aria-label=\"Likely awake\">{{.Revision}} Ask for a time.</p>\n",
		"ignored.md":    "The projection of a revision.\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	phrases, err := Phrases(dir)
	if err != nil {
		t.Fatal(err)
	}
	var read []string
	for _, phrase := range phrases {
		read = append(read, phrase.Text)
		if word := InternalWord(phrase.Text); word != "" {
			t.Errorf("read %q, with %q, from %s", phrase.Text, word, phrase.File)
		}
	}
	want := []string{
		"The night was not saved.",
		"Likely awake", "Ask for a time.",
		"Your nights",
		"Deleted … for good.", "Kept on this computer", "Your last night",
	}
	if strings.Join(read, "|") != strings.Join(want, "|") {
		t.Fatalf("read %q, want %q", read, want)
	}
}

func TestInternalWordKeepsTheNamesTheOwnerNeeds(t *testing.T) {
	for text, want := range map[string]string{
		"Your sleep moves about an hour later each day.":  "",
		"Type the enrollment secret your server printed.": "",
		"The file has no \"observations\".":               "",
		"Enrollment failed.":                              "Enrollment",
		"The projection revision is stale.":               "projection",
		"Nothing in the queue.":                           "queue",
	} {
		if got := InternalWord(text); got != want {
			t.Errorf("%q: found %q, want %q", text, got, want)
		}
	}
}
