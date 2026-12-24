package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"non24.app/core/backup"
	storage "non24.app/core/storage/sqlite"
	"non24.app/desktop/internal/shell"
)

const backupPassword = "a password for a test"

func savedBackup(t *testing.T, app *App) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mine")
	before := saveBackupDialog
	saveBackupDialog = func(_ context.Context, options shell.SaveDialogOptions) (string, error) {
		if !backup.IsOne(options.DefaultFilename) {
			t.Errorf("offered as %q", options.DefaultFilename)
		}
		return path, nil
	}
	defer func() { saveBackupDialog = before }()
	saved, err := app.SaveBackup(BackupInput{Password: backupPassword})
	if err != nil || saved.FileName != "mine.zeitboard" || saved.Size == "" {
		t.Fatalf("saved %+v, %v", saved, err)
	}
	return path + backup.Extension
}

func chooseBackup(t *testing.T, app *App, path string) string {
	t.Helper()
	before := openBackupDialog
	openBackupDialog = func(context.Context, shell.OpenDialogOptions) (string, error) { return path, nil }
	defer func() { openBackupDialog = before }()
	chosen, err := app.ChooseBackup()
	if err != nil || chosen.Problem != "" || chosen.Token == "" {
		t.Fatalf("chose %+v, %v", chosen, err)
	}
	return chosen.Token
}

// withNights has a data folder of its own, a week of nights and a choice made.
func withNights(t *testing.T, id string, count int) *App {
	t.Helper()
	app := newTestApp(t)
	if err := ensurePrivateDir(app.configDir); err != nil {
		t.Fatal(err)
	}
	store, err := storage.Open(filepath.Join(app.configDir, desktopDatabaseFile))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	_ = app.store.Close()
	app.store = store
	first := time.Now().UTC().Truncate(time.Minute).Add(-time.Duration(count+2) * 25 * time.Hour)
	for i := range count {
		if err := app.store.AppendSleepObservation(context.Background(), phoneNight(id+string(rune('a'+i)), first.Add(time.Duration(i)*25*time.Hour))); err != nil {
			t.Fatal(err)
		}
	}
	return app
}

func nightsIn(t *testing.T, dir string) int {
	t.Helper()
	store, err := storage.Open(filepath.Join(dir, desktopDatabaseFile))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	nights, err := principalNights(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	return nights
}

func write(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}

func TestABackupMovesEverythingToAnotherComputer(t *testing.T) {
	from := withNights(t, "hc-from-", 8)
	write(t, filepath.Join(from.configDir, regionalFileName), `from the old computer`)
	write(t, filepath.Join(from.configDir, setupFileName), `the old computer's setup`)
	path := savedBackup(t, from)
	if left, _ := filepath.Glob(filepath.Join(from.configDir, "backup-*")); len(left) != 0 {
		t.Fatalf("an open copy was left behind: %v", left)
	}

	to := newTestApp(t)
	write(t, filepath.Join(to.configDir, setupFileName), `this computer's setup`)
	write(t, filepath.Join(to.configDir, ownServerFolder, "server.db"), `the server that was here`)
	token := chooseBackup(t, to, path)
	if _, err := to.RestoreBackup(RestoreInput{Token: token, Password: "another password"}); !errors.Is(err, backup.ErrWrongPassword) {
		t.Fatalf("another password: %v", err)
	}
	restored, err := to.RestoreBackup(RestoreInput{Token: token, Password: backupPassword})
	if err != nil || !restored.Ready || restored.Nights != 8 || restored.Here != 0 || restored.MadeLabel == "" {
		t.Fatalf("restored %+v, %v", restored, err)
	}
	if !to.restart.Load() {
		t.Fatal("ZeitBoard does not start again")
	}
	// What is in use was not touched: the next start does it.
	if err := to.store.Close(); err != nil {
		t.Fatal(err)
	}
	if nights := nightsIn(t, to.configDir); nights != 0 {
		t.Fatalf("%d nights are here before the start", nights)
	}
	if err := finishRestore(to.configDir); err != nil {
		t.Fatal(err)
	}
	if nights := nightsIn(t, to.configDir); nights != 8 {
		t.Fatalf("%d nights came, want 8", nights)
	}
	if got := readFile(t, filepath.Join(to.configDir, regionalFileName)); got != "from the old computer" {
		t.Fatalf("the clock's choice is %q", got)
	}
	if got := readFile(t, filepath.Join(to.configDir, setupFileName)); got != "this computer's setup" {
		t.Fatalf("this computer's setup is %q", got)
	}
	if _, err := os.Stat(filepath.Join(to.configDir, ownServerFolder)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the server with the old records is still here: %v", err)
	}
	if err := finishRestore(to.configDir); err != nil {
		t.Fatalf("a start with nothing to put back: %v", err)
	}
}

func TestRecordsHereAreReplacedOnlyWhenThatIsSaid(t *testing.T) {
	path := savedBackup(t, withNights(t, "hc-from-", 8))
	to := withNights(t, "hc-here-", 3)
	token := chooseBackup(t, to, path)
	asked, err := to.RestoreBackup(RestoreInput{Token: token, Password: backupPassword})
	if err != nil || asked.Ready || asked.Here != 3 || asked.Nights != 8 || to.restart.Load() {
		t.Fatalf("asked %+v, %v", asked, err)
	}
	if _, err := os.Stat(filepath.Join(to.configDir, restoreFolder)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the opened backup was left lying: %v", err)
	}
	if done, err := to.RestoreBackup(RestoreInput{Token: token, Password: backupPassword, Replace: true}); err != nil || !done.Ready {
		t.Fatalf("restored %+v, %v", done, err)
	}
	if err := to.store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := finishRestore(to.configDir); err != nil {
		t.Fatal(err)
	}
	kept, err := filepath.Glob(filepath.Join(storage.CopiesDir(to.configDir), "before-restore-*"))
	if err != nil || len(kept) != 1 {
		t.Fatalf("what was here is in %v, %v", kept, err)
	}
	if before, now := nightsIn(t, kept[0]), nightsIn(t, to.configDir); before != 3 || now != 8 {
		t.Fatalf("%d nights are kept and %d are here", before, now)
	}
}

// The power goes at every point of the swap in turn, and the next start still
// ends with the backup in place and what was here set aside.
func TestAPutBackCutShortIsFinishedByTheNextStart(t *testing.T) {
	names := restoredFiles()
	for stop := range names {
		dir := t.TempDir()
		staged := filepath.Join(dir, restoreFolder)
		for i, name := range names {
			if name == ownServerFolder {
				write(t, filepath.Join(dir, name, "server.db"), "old "+name)
				continue
			}
			if i%3 != 1 { // Some files are here and not in the backup.
				write(t, filepath.Join(staged, name), "new "+name)
			}
			write(t, filepath.Join(dir, name), "old "+name)
		}
		if err := planRestore(staged, time.Now()); err != nil {
			t.Fatal(err)
		}
		plan := readFile(t, filepath.Join(staged, restorePlan))
		// Something keeps the file at the stop from being moved, so that is
		// where the first try ends.
		blocked := filepath.Join(dir, "copies")
		held := filepath.Join(blocked, asideOf(t, plan), names[stop], "in-the-way")
		write(t, held, "")
		first := finishRestore(dir)
		if err := os.RemoveAll(filepath.Dir(held)); err != nil {
			t.Fatal(err)
		}
		if err := finishRestore(dir); err != nil {
			t.Fatalf("stopped at %s (%v), and then: %v", names[stop], first, err)
		}
		for i, name := range names {
			if name == ownServerFolder {
				continue
			}
			want := "new " + name
			if i%3 == 1 {
				want = ""
			}
			if got := readFile(t, filepath.Join(dir, name)); got != want {
				t.Errorf("stopped at %s: %s holds %q, want %q", names[stop], name, got, want)
			}
			if got := readFile(t, filepath.Join(blocked, asideOf(t, plan), name)); got != "old "+name {
				t.Errorf("stopped at %s: %q was set aside of %s", names[stop], got, name)
			}
		}
	}
}

func asideOf(t *testing.T, plan string) string {
	t.Helper()
	_, rest, found := strings.Cut(plan, `"aside":"`)
	name, _, ended := strings.Cut(rest, `"`)
	if !found || !ended {
		t.Fatalf("no folder in %s", plan)
	}
	return name
}

func TestABackupNeedsAPasswordAndIsABackup(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.SaveBackup(BackupInput{Password: "short"}); !errors.Is(err, backup.ErrShortPassword) {
		t.Fatalf("a short password: %v", err)
	}
	photo := filepath.Join(t.TempDir(), "photo.jpg")
	write(t, photo, "a photograph")
	if held := app.holdBackup(photo); held.Token != "" || held.Problem != backup.ErrNotABackup.Error() {
		t.Fatalf("a photograph: %+v", held)
	}
	renamed := filepath.Join(t.TempDir(), "photo.zeitboard")
	write(t, renamed, "a photograph")
	if _, err := app.RestoreBackup(RestoreInput{Token: app.holdBackup(renamed).Token, Password: backupPassword}); !errors.Is(err, backup.ErrNotABackup) {
		t.Fatalf("a renamed photograph: %v", err)
	}
	if _, err := app.RestoreBackup(RestoreInput{Token: "backup_gone", Password: backupPassword}); err == nil {
		t.Fatal("a backup nobody chose was put back")
	}
}
