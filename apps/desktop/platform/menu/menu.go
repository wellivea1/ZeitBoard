// Package menu writes the small files a desktop on Linux reads to list a program
// among its applications, or to start it at sign-in: the Desktop Entry
// specification.
package menu

import (
	"os"
	"path/filepath"
	"strings"
)

// ApplicationID ties ZeitBoard's window, its entry in the menu and its icon
// together.
const ApplicationID = "io.github.wellivea1.ZeitBoard"

// Group is one part of such a file.
type Group struct {
	Name  string
	Lines [][2]string
}

// Command is a program with its arguments, as an entry has to state it.
func Command(program string, args ...string) string {
	words := make([]string, 0, 1+len(args))
	for _, word := range append([]string{program}, args...) {
		words = append(words, quoted(word))
	}
	return strings.Join(words, " ")
}

// quoted follows the specification's rules one after another: first those of a
// quoted argument, then those of any text in the file.
func quoted(word string) string {
	if word != "" && !strings.ContainsAny(word, " \t\n\"'\\><~|&;$*?#()`%") {
		return word
	}
	word = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`).Replace(word)
	return `"` + strings.NewReplacer(`\`, `\\`, `%`, `%%`).Replace(word) + `"`
}

// Write puts an entry in place, whole.
func Write(path string, groups []Group) error {
	var text strings.Builder
	for i, group := range groups {
		if i > 0 {
			text.WriteString("\n")
		}
		text.WriteString("[" + group.Name + "]\n")
		for _, line := range group.Lines {
			text.WriteString(line[0] + "=" + line[1] + "\n")
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // A folder every desktop has.
		return err
	}
	temporary := path + ".new"
	if err := os.WriteFile(temporary, []byte(text.String()), 0o644); err != nil { //nolint:gosec // The desktop reads it.
		return err
	}
	return os.Rename(temporary, path)
}
