package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"non24.app/core/storage/format"
)

func openAt(t *testing.T, path string) *Store {
	t.Helper()
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func copiesIn(t *testing.T, dir string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(CopiesDir(dir), "*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// olderRecords is a database with one night in it, as if an earlier version had
// kept it.
func olderRecords(t *testing.T, path string, version string) {
	t.Helper()
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 3, 1, 4, 0, 0, 0, time.UTC)
	if err := store.AppendSleepObservation(context.Background(), testSleepObservation("obs_kept", start, start.Add(8*time.Hour))); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`PRAGMA user_version = ` + version); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestACopyIsSavedBeforeTheFormatChanges(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "zeitboard.db")
	olderRecords(t, path, "0")
	if found := copiesIn(t, dir); len(found) != 0 {
		t.Fatalf("a new database was copied: %v", found)
	}
	store := openAt(t, path)
	found := copiesIn(t, dir)
	if len(found) != 1 {
		t.Fatalf("copies: %v", found)
	}
	copied, err := sql.Open("sqlite", found[0])
	if err != nil {
		t.Fatal(err)
	}
	var nights int
	if err := copied.QueryRow(`SELECT COUNT(*) FROM local_sleep_observations`).Scan(&nights); err != nil || nights != 1 {
		t.Fatalf("the copy holds %d nights, %v", nights, err)
	}
	if err := copied.Close(); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openAt(t, path)
	if again := copiesIn(t, dir); len(again) != 1 {
		t.Fatalf("records of this version were copied too: %v", again)
	}

	// What is deleted for good is in no copy either.
	if err := store.DeleteSleepObservation(context.Background(), "obs_kept"); err != nil {
		t.Fatal(err)
	}
	if left := copiesIn(t, dir); len(left) != 0 {
		t.Fatalf("a deleted night is still in %v", left)
	}
}

func TestACopyGoesAfterTwoWeeks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "zeitboard.db")
	olderRecords(t, path, "0")
	if err := openAt(t, path).Close(); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-format.Kept - time.Hour)
	for _, copied := range copiesIn(t, dir) {
		if err := os.Chtimes(copied, old, old); err != nil {
			t.Fatal(err)
		}
	}
	openAt(t, path)
	if _, err := os.Stat(CopiesDir(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an old copy stayed: %v", err)
	}
}

func TestRecordsOfANewerVersionAreLeftAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "zeitboard.db")
	olderRecords(t, path, "99")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); !errors.Is(err, ErrNewerRecords) {
		t.Fatalf("opened newer records: %v", err)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("newer records were changed: %v", err)
	}
}

func TestACopyForABackupHoldsNoSignIn(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store := openAt(t, filepath.Join(dir, "zeitboard.db"))
	start := time.Date(2026, 3, 1, 4, 0, 0, 0, time.UTC)
	if err := store.AppendSleepObservation(ctx, testSleepObservation("obs_kept", start, start.Add(8*time.Hour))); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveSyncEnrollment(ctx, SyncConnection{Enabled: true, BackendURL: "https://127.0.0.1:47115", DeviceID: "device_1", ServerName: "Study"}, "canary-device-token"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, `INSERT INTO local_calendar_accounts(account_id, provider, label, client_id, client_secret, refresh_token, connected_at)
		VALUES('account_1', 'google', 'you@example.com', 'client', 'canary-client-secret', 'canary-refresh-token', '2026-03-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "copy.db")
	if err := store.CopyForBackup(ctx, to); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(to)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("canary")) || bytes.Contains(data, []byte("127.0.0.1:47115")) {
		t.Fatal("a sign-in is in the copy")
	}

	restored := openAt(t, to)
	if nights, err := restored.ListSleepObservations(ctx); err != nil || len(nights) != 1 {
		t.Fatalf("%d nights came back, %v", len(nights), err)
	}
	if connection, token, err := restored.LoadSyncConnection(ctx); err != nil || connection.Enabled || token != "" {
		t.Fatalf("a connection came back: %+v, %v", connection, err)
	}
	accounts, err := restored.CalendarAccounts(ctx)
	if err != nil || len(accounts) != 1 || accounts[0].Problem != "Sign in to you@example.com again to keep reading its calendars." {
		t.Fatalf("accounts %+v, %v", accounts, err)
	}
	// And nothing here changed.
	if _, token, err := store.LoadSyncConnection(ctx); err != nil || token != "canary-device-token" {
		t.Fatalf("this computer's own connection is %q, %v", token, err)
	}
	if err := store.CopyForBackup(ctx, to); err == nil {
		t.Fatal("a file that was there was written over")
	}
}
