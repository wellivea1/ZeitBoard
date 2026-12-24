// Package shell is the desktop's one door to its window toolkit, Wails 3: file
// dialogs, the browser, announcements to the window, and the window itself.
// Everything else in the desktop is plain Go, so another toolkit, or a new
// version of this one, changes this package and main.go alone (ADR-0088).
package shell

import (
	"context"
	"errors"
	"os/exec"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"non24.app/desktop/platform/program"
)

// FileFilter is one kind of file a dialog offers, as "*.zip;*.json".
type FileFilter struct {
	DisplayName string
	Pattern     string
}

// OpenDialogOptions says what choosing a file is for.
type OpenDialogOptions struct {
	Title   string
	Filters []FileFilter
}

// SaveDialogOptions says what is being saved, and the name it is offered under.
type SaveDialogOptions struct {
	Title           string
	DefaultFilename string
	Filters         []FileFilter
}

var errNoWindow = errors.New("the window is not open")

// standInChoice and standInPlace answer for the file dialogs in a build made for
// a browser, which has none.
var (
	standInChoice func() []string
	standInPlace  func(name string) string
)

// OpenFileDialog asks for a file. No path and no error means that the person
// changed their mind.
func OpenFileDialog(_ context.Context, options OpenDialogOptions) (string, error) {
	if standInChoice != nil {
		return strings.Join(standInChoice(), ""), nil
	}
	dialog, err := openDialog(options)
	if err != nil {
		return "", err
	}
	defer program.FromHome()()
	return chosen(dialog.PromptForSingleSelection())
}

// OpenFilesDialog asks for one file or several that belong together, as a large
// export comes. No paths and no error means that the person changed their mind.
func OpenFilesDialog(_ context.Context, options OpenDialogOptions) ([]string, error) {
	if standInChoice != nil {
		return standInChoice(), nil
	}
	dialog, err := openDialog(options)
	if err != nil {
		return nil, err
	}
	defer program.FromHome()()
	paths, err := dialog.PromptForMultipleSelection()
	if _, err := chosen("", err); err != nil {
		return nil, err
	}
	return paths, nil
}

func openDialog(options OpenDialogOptions) (*application.OpenFileDialogStruct, error) {
	app := application.Get()
	if app == nil {
		return nil, errNoWindow
	}
	dialog := app.Dialog.OpenFile().SetTitle(options.Title).CanChooseFiles(true)
	for _, filter := range options.Filters {
		dialog.AddFilter(filter.DisplayName, filter.Pattern)
	}
	if window := app.Window.Current(); window != nil {
		dialog.AttachToWindow(window)
	}
	return dialog, nil
}

// SaveFileDialog asks where to save. No path and no error means that the
// person changed their mind.
func SaveFileDialog(_ context.Context, options SaveDialogOptions) (string, error) {
	if standInPlace != nil {
		return standInPlace(options.DefaultFilename), nil
	}
	app := application.Get()
	if app == nil {
		return "", errNoWindow
	}
	filters := make([]application.FileFilter, 0, len(options.Filters))
	for _, filter := range options.Filters {
		filters = append(filters, application.FileFilter{DisplayName: filter.DisplayName, Pattern: filter.Pattern})
	}
	defer program.FromHome()()
	return chosen(app.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title: options.Title, Filename: options.DefaultFilename, Filters: filters,
		CanCreateDirectories: true, Window: app.Window.Current(),
	}).PromptForSingleSelection())
}

// chosen reads a dialog's answer. Windows reports a closed dialog as a failure
// of its own; it is only an empty answer.
func chosen(path string, err error) (string, error) {
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "cancelled by user") {
		return "", nil
	}
	return path, err
}

// OpenBrowser opens an address in the person's own browser.
func OpenBrowser(_ context.Context, address string) {
	if program.FromAppImage() && openFromAppImage(address) == nil {
		return
	}
	if app := application.Get(); app != nil {
		_ = app.Browser.OpenURL(address)
	}
}

// openFromAppImage asks the desktop itself, without what the AppImage sets for
// ZeitBoard. With our libraries in its environment a browser may not start.
func openFromAppImage(address string) error {
	if !strings.HasPrefix(address, "https://") {
		return errors.New("not a page")
	}
	open := exec.Command("xdg-open", address) //nolint:gosec // One argument, and not a file.
	open.Env, open.Dir = program.Environment(), program.WorkingDir()
	if err := open.Start(); err != nil {
		return err
	}
	go func() { _ = open.Wait() }()
	return nil
}

// Announce tells the window something. It is not told before there is one.
func Announce(_ context.Context, name string, data ...any) {
	if app := application.Get(); app != nil {
		app.Event.Emit(name, data...)
	}
}
