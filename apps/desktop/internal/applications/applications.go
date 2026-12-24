// Package applications keeps ZeitBoard among the person's own applications on
// Linux (ADR-0094). There it is one file that is downloaded, an AppImage. Added,
// that file lies in the folder for one's own programs, with an entry in the menu
// and an icon. A newer file takes the older one's place in the same way.
package applications

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"non24.app/core/version"
	"non24.app/desktop/platform/menu"
)

const (
	programName = "ZeitBoard.AppImage"
	versionKey  = "X-AppImage-Version"
)

// Applications are the places of one account.
type Applications struct {
	Program string // the file itself
	Entry   string // its line in the menu
	Icon    string
	Left    string // names a file that is opened without being added
}

// Own are the places of the account ZeitBoard runs in.
func Own() (Applications, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Applications{}, err
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		state = filepath.Join(home, ".local", "state")
	}
	return Applications{
		Left:    filepath.Join(state, "zeitboard", "opened-without-adding"),
		Program: filepath.Join(home, ".local", "bin", programName),
		Entry:   filepath.Join(data, "applications", menu.ApplicationID+".desktop"),
		Icon:    filepath.Join(data, "icons", "hicolor", "scalable", "apps", menu.ApplicationID+".svg"),
	}, nil
}

// Version is the one that was added, or "" when none is there.
func (a Applications) Version() string {
	if _, err := os.Stat(a.Program); err != nil {
		return ""
	}
	file, err := os.Open(a.Entry)
	if err != nil {
		return ""
	}
	defer file.Close()
	for lines := bufio.NewScanner(file); lines.Scan(); {
		if number, found := strings.CutPrefix(lines.Text(), versionKey+"="); found {
			return number
		}
	}
	return ""
}

// What a file that was opened can do about the one that was added.
const (
	Add    = "add"
	Update = "update"
	Again  = "again"
	Older  = "older"
)

// Leave has a file open from now on without being asked about.
func (a Applications) Leave(opened string) error {
	if err := os.MkdirAll(filepath.Dir(a.Left), 0o700); err != nil {
		return err
	}
	return os.WriteFile(a.Left, []byte(opened), 0o600)
}

// Offer compares a file that was opened with what is there: "" when it is the
// one that was added, or one that was left where it is.
func (a Applications) Offer(opened string) string {
	if left, err := os.ReadFile(a.Left); err == nil && string(left) == opened || same(opened, a.Program) {
		return ""
	}
	there := a.Version()
	switch {
	case there == "":
		return Add
	case version.Newer(version.Number, there):
		return Update
	case version.Newer(there, version.Number):
		return Older
	default:
		return Again
	}
}

// Holds says whether a file is the one that was added.
func (a Applications) Holds(path string) bool { return same(path, a.Program) }

func same(one, other string) bool {
	first, err := os.Stat(one)
	if err != nil {
		return false
	}
	second, err := os.Stat(other)
	return err == nil && os.SameFile(first, second)
}

// Put moves the opened file among the applications. Nothing may run there any
// more. The file that was there stays until the new one is whole.
func (a Applications) Put(opened string, icon []byte) error {
	if same(opened, a.Program) {
		return errors.New("this file is the one among the applications")
	}
	if err := os.MkdirAll(filepath.Dir(a.Program), 0o755); err != nil { //nolint:gosec // Where the system looks for programs.
		return err
	}
	if err := move(opened, a.Program); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.Icon), 0o755); err != nil { //nolint:gosec // The desktop reads it.
		return err
	}
	if err := os.WriteFile(a.Icon, icon, 0o644); err != nil { //nolint:gosec // The desktop reads it.
		return err
	}
	return menu.Write(a.Entry, []menu.Group{
		{Name: "Desktop Entry", Lines: [][2]string{
			{"Type", "Application"}, {"Name", "ZeitBoard"}, {"Comment", "A planner for people whose sleep moves around the clock"},
			{"Exec", menu.Command(a.Program)}, {"TryExec", a.Program}, {"Icon", menu.ApplicationID}, {"Terminal", "false"},
			{"Categories", "Office;Calendar;"}, {"StartupWMClass", menu.ApplicationID}, {"Actions", "quit;"}, {versionKey, version.Number},
		}},
		{Name: "Desktop Action quit", Lines: [][2]string{{"Name", "Quit ZeitBoard"}, {"Exec", menu.Command(a.Program, "--quit")}}},
	})
}

// move puts a file in another's place, whole. A running AppImage may be moved:
// it goes on from the file it opened. On another disk it is copied, and the one
// that was opened is deleted only then.
func move(from, to string) error {
	if err := os.Chmod(from, 0o755); err != nil && !errors.Is(err, fs.ErrPermission) { //nolint:gosec // It is a program.
		return err
	}
	if err := os.Rename(from, to); err == nil {
		return nil
	}
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.CreateTemp(filepath.Dir(to), ".zeitboard-*")
	if err != nil {
		return err
	}
	defer os.Remove(target.Name())
	_, err = io.Copy(target, source)
	if err := errors.Join(err, target.Chmod(0o755), target.Close()); err != nil {
		return err
	}
	if err := os.Rename(target.Name(), to); err != nil {
		return err
	}
	_ = os.Remove(from) // One that may not be deleted, such as on a DVD, stays.
	return nil
}

// Remove takes the file, its entry and its icon away, and forgets a file that was
// opened without being added.
func (a Applications) Remove() error {
	var failures []error
	for _, path := range []string{a.Entry, a.Icon, a.Left, a.Program} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			failures = append(failures, err)
		}
	}
	_ = os.Remove(filepath.Dir(a.Left)) // Unless something else is in it.
	return errors.Join(failures...)
}
