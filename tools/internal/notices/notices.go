// Package notices gathers the licences of what others made and ZeitBoard ships,
// which most of them ask to be passed on with it.
package notices

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Work is something of someone else's, with the text of its licence.
type Work struct {
	Name, Version, Licence string
}

func (w Work) title() string { return strings.TrimSpace(w.Name + " " + w.Version) }

var licenceFile = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice|unlicense)([.-].*)?$`)

// From reads a work's licence out of its folder. One without any is an error: it
// may not be passed on until someone has looked.
func From(name, version, folder string) (Work, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return Work{}, err
	}
	var texts []string
	for _, entry := range entries {
		if entry.IsDir() || !licenceFile.MatchString(entry.Name()) {
			continue
		}
		text, err := os.ReadFile(filepath.Join(folder, entry.Name()))
		if err != nil {
			return Work{}, err
		}
		texts = append(texts, plain(string(text)))
	}
	if len(texts) == 0 {
		return Work{}, fmt.Errorf("%s %s has no licence in %s", name, version, folder)
	}
	return Work{Name: name, Version: version, Licence: strings.Join(texts, "\n\n")}, nil
}

func plain(text string) string {
	text = strings.TrimPrefix(text, "\ufeff")
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
}

// Modules reads the lines "path version folder", tab-separated, that go list
// prints for the packages of a program: a module's as often as it has packages.
func Modules(listed string) ([]Work, error) {
	var works []Work
	seen := map[string]bool{}
	for _, line := range strings.Split(listed, "\n") {
		line = strings.TrimSpace(line)
		fields := strings.Split(line, "\t")
		if len(fields) != 3 || seen[line] || strings.HasPrefix(fields[0], "non24.app/") {
			continue
		}
		seen[line] = true
		work, err := From(fields[0], strings.TrimPrefix(fields[1], "v"), fields[2])
		if err != nil {
			return nil, err
		}
		works = append(works, work)
	}
	return works, nil
}

// Text puts the works together, those under the very same licence once.
func Text(works []Work) string {
	under := map[string][]string{}
	for _, work := range works {
		if titles := under[work.Licence]; !slices.Contains(titles, work.title()) {
			under[work.Licence] = append(titles, work.title())
		}
	}
	type entry struct{ titles, licence string }
	var entries []entry
	for licence, titles := range under {
		slices.Sort(titles)
		entries = append(entries, entry{strings.Join(titles, "\n"), licence})
	}
	slices.SortFunc(entries, func(one, other entry) int {
		return strings.Compare(strings.ToLower(one.titles), strings.ToLower(other.titles))
	})
	var text strings.Builder
	text.WriteString("ZeitBoard is made with the work of others. These are their licences.\n")
	for _, one := range entries {
		fmt.Fprintf(&text, "\n%s\n%s\n\n%s\n", strings.Repeat("=", 78), one.titles, one.licence)
	}
	return text.String()
}
