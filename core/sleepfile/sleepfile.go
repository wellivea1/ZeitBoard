// Package sleepfile finds nights in the files people already have: what Google
// and Fitbit export, just as it came, any table with a start and an end, and
// ZeitBoard's own. It opens only the files that hold sleep, reads what it can,
// and lists what it could not rather than stopping at it.
package sleepfile

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Layout is what kind of file it is, as far as anyone has to know.
type Layout string

const (
	LayoutZeitBoard Layout = "zeitboard"
	LayoutFitbit    Layout = "fitbit" // without time zones, as Fitbit always wrote them
	LayoutGoogle    Layout = "google" // Google Health's newer tables, with them
	LayoutTable     Layout = "table"  // any other, whose columns someone has to name
	LayoutTyped     Layout = "typed"  // no file: copied from paper
)

const (
	// maxNights is more than fifty years of them.
	maxNights = 20_000
	// maxFileBytes bounds one file of sleep. A month of Fitbit's is two million
	// characters, most of them about stages.
	maxFileBytes = 64 << 20
	maxFiles     = 2_000
)

// What reading a file can end with, as sentences for the person.
var (
	ErrNoSleep     = errors.New("This file holds no sleep that ZeitBoard can read.")
	ErrTooLarge    = errors.New("This file is too large to be a list of sleep.")
	ErrSpreadsheet = errors.New("Save the spreadsheet as CSV first: in Excel or Google Sheets, that is in the File menu.")
)

// File is what was found.
type File struct {
	Name   string
	Layout Layout
	Nights []Night
	Unread []Unread
	// Table is set for a table, whose columns someone may have to choose.
	Table *Table
}

// NeedsZone says whether the times are only a clock on a wall, so that someone
// has to say where it hung.
func (f File) NeedsZone() bool {
	for _, night := range f.Nights {
		if night.Start.Offset == nil {
			return true
		}
	}
	return false
}

// Unread is something in the file that could not be used.
type Unread struct {
	Where string // "sleep-2026-03-05.json, 4" or "line 12"
	Why   string // a sentence
}

// Moment is a time as the file has it: a clock on a wall and, when the file says
// so, how far that clock is from UTC.
type Moment struct {
	Wall   time.Time // read as if in UTC
	Offset *int      // seconds east
}

// Night is one sleep in the file.
type Night struct {
	Where      string
	Start, End Moment
	// Lasted settles which of two hours is meant when the clocks went back.
	// Zero when the file does not say.
	Lasted time.Duration
	Nap    bool
	source string // what makes it the same night in another file
}

var (
	fitbitJSON = regexp.MustCompile(`(?i)^sleep-\d{4}-\d{2}-\d{2}\.json$`)
	fitbitCSV  = regexp.MustCompile(`(?i)^fitbit sleep data.*\.csv$`)
	googleCSV  = regexp.MustCompile(`(?i)^usersleeps?_.*$`)
)

// Read opens files, ZIPs as they came, or folders someone unpacked one into. A
// large export comes in several parts, and only some of them hold sleep.
func Read(from ...string) (File, error) {
	if len(from) == 0 {
		return File{}, ErrNoSleep
	}
	found := File{Name: filepath.Base(from[0])}
	if len(from) > 1 {
		found.Name = fmt.Sprintf("%d files", len(from))
	}
	var firstProblem error
	for _, name := range from {
		if err := found.open(name); err != nil && firstProblem == nil {
			firstProblem = err
		}
	}
	if found.Table != nil && len(from) > 1 {
		return File{}, errOneTable
	}
	if found.Table == nil && len(found.Nights) == 0 && firstProblem != nil {
		return File{}, firstProblem
	}
	return found, found.finish()
}

func (f *File) open(from string) error {
	info, err := os.Stat(from)
	if err != nil {
		return errors.New("The file could not be opened.")
	}
	if info.IsDir() {
		return f.readTree(os.DirFS(from))
	}
	file, err := os.Open(from)
	if err != nil {
		return errors.New("The file could not be opened.")
	}
	defer file.Close()
	if strings.EqualFold(filepath.Ext(from), ".zip") {
		archive, err := zip.NewReader(file, info.Size())
		if err != nil {
			return errors.New("The ZIP is not complete. Download it again.")
		}
		return f.readTree(archive)
	}
	return f.readOne(filepath.Base(from), file, info.Size())
}

// readTree looks through an export for the files that hold sleep. The rest is
// never opened.
func (f *File) readTree(tree fs.FS) error {
	var names []string
	err := fs.WalkDir(tree, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // A folder that does not open holds nothing to read.
		}
		base := path.Base(name)
		if !entry.IsDir() && (fitbitJSON.MatchString(base) || fitbitCSV.MatchString(base) || googleCSV.MatchString(base)) {
			names = append(names, name)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return ErrNoSleep
	}
	if len(names) > maxFiles {
		return ErrTooLarge
	}
	sort.Strings(names)
	for _, name := range names {
		file, err := tree.Open(name)
		if err != nil {
			f.Unread = append(f.Unread, Unread{Where: path.Base(name), Why: "This file could not be opened."})
			continue
		}
		size := int64(-1)
		if info, err := file.Stat(); err == nil {
			size = info.Size()
		}
		err = f.readOne(path.Base(name), file, size)
		file.Close()
		if err != nil {
			f.Unread = append(f.Unread, Unread{Where: path.Base(name), Why: err.Error()})
		}
	}
	return nil
}

// readOne reads a single file by its name and, chosen by itself, by what is in
// it: people rename things.
func (f *File) readOne(name string, from io.Reader, size int64) error {
	if size > maxFileBytes {
		return ErrTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(from, maxFileBytes+1))
	if err != nil {
		return errors.New("This file could not be read to its end.")
	}
	if len(data) > maxFileBytes {
		return ErrTooLarge
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	first := bytes.TrimSpace(data)
	switch {
	case len(first) == 0:
		return ErrNoSleep
	case bytes.HasPrefix(data, []byte("PK\x03\x04")), strings.EqualFold(filepath.Ext(name), ".xls"):
		return ErrSpreadsheet
	case fitbitJSON.MatchString(name) || first[0] == '[':
		return f.readFitbitJSON(name, data)
	case first[0] == '{':
		return f.readOwn(name, data)
	case fitbitCSV.MatchString(name) || isFitbitCSV(first):
		return f.readFitbitCSV(name, data)
	default:
		return f.readTable(name, data)
	}
}

// finish drops what came twice: the same night is often in two of an export's
// files.
func (f *File) finish() error {
	sort.SliceStable(f.Nights, func(i, j int) bool { return f.Nights[i].Start.Wall.Before(f.Nights[j].Start.Wall) })
	seen := map[string]bool{}
	kept := f.Nights[:0]
	for _, night := range f.Nights {
		if !seen[night.source] {
			seen[night.source] = true
			kept = append(kept, night)
		}
	}
	f.Nights = kept
	if len(f.Nights) > maxNights {
		return fmt.Errorf("The file has more than %d nights, the most ZeitBoard brings in at once.", maxNights)
	}
	if len(f.Nights) == 0 && len(f.Unread) == 0 && f.Table == nil {
		return ErrNoSleep
	}
	return nil
}

// add keeps a night whose times make one, or says why they do not.
func (f *File) add(night Night) {
	lasted := night.End.Wall.Sub(night.Start.Wall)
	if night.Start.Offset != nil && night.End.Offset != nil {
		lasted -= time.Duration(*night.End.Offset-*night.Start.Offset) * time.Second
	}
	switch {
	case lasted <= 0:
		f.Unread = append(f.Unread, Unread{Where: night.Where, Why: "It ends before it begins."})
	case lasted > 24*time.Hour:
		f.Unread = append(f.Unread, Unread{Where: night.Where, Why: "It is longer than a day."})
	default:
		f.Nights = append(f.Nights, night)
	}
}

// shortSleep is under which a sleep counts as a nap where a file does not say.
const shortSleep = 3 * time.Hour
