package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"non24.app/core/platform/privatefile"
)

// Copies of the records, for the two moments when they could be lost: a new
// version changing how they are kept, and a backup taking their place.

// schemaVersion counts the ways the records have been kept. It goes up with every
// change that an older ZeitBoard could not read or would undo, and then a copy is
// saved before the change is made.
const schemaVersion = 1

const (
	copiesFolder = "copies"
	// copiesKept is how long a copy stays: long enough to notice that something
	// is wrong, and no longer, for it holds everything.
	copiesKept = 14 * 24 * time.Hour
)

// What opening records of another version ends with, for the owner.
var (
	ErrNewerRecords = errors.New("These records were made by a newer ZeitBoard, and this one could damage them. Install the newest version.")
	ErrNoRoomToCopy = errors.New("ZeitBoard saves a copy of your records before it changes how they are kept, and could not. Free some space on this disk, then open it again.")
)

// CopiesDir is where copies of the records in a folder are kept.
func CopiesDir(dir string) string { return filepath.Join(dir, copiesFolder) }

func (s *Store) copiesDir() string {
	if s.path == "" || s.path == ":memory:" {
		return ""
	}
	return CopiesDir(filepath.Dir(s.path))
}

// readyToChange looks at which version kept the records, and saves a copy of
// those of an older one.
func (s *Store) readyToChange(ctx context.Context) error {
	var version, tables int
	if err := s.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version > schemaVersion {
		return ErrNewerRecords
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'`).Scan(&tables); err != nil {
		return err
	}
	dir := s.copiesDir()
	if version == schemaVersion || tables == 0 || dir == "" {
		return nil
	}
	name := fmt.Sprintf("before-format-%d-%s.db", schemaVersion, time.Now().Format("2006-01-02-150405"))
	err := os.MkdirAll(dir, 0o700)
	if err == nil {
		err = privatefile.RestrictDir(dir)
	}
	if err == nil {
		err = s.copyTo(ctx, filepath.Join(dir, name))
	}
	if err != nil {
		return ErrNoRoomToCopy
	}
	return nil
}

func (s *Store) changed(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion))
	return err
}

// copyTo writes everything to a new database, whole or not at all.
func (s *Store) copyTo(ctx context.Context, path string) error {
	if _, err := os.Stat(path); err == nil {
		return os.ErrExist
	}
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path)
	if err == nil {
		err = privatefile.Restrict(path)
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

// dropOldCopies removes the copies that have stayed long enough.
func dropOldCopies(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && now.Sub(info.ModTime()) > copiesKept {
			_ = os.RemoveAll(filepath.Join(dir, entry.Name()))
		}
	}
	_ = os.Remove(dir) // Only if it is empty.
}

// CopyForBackup writes the records to a new database without what belongs to
// this computer alone: its connection, and its sign-ins to calendars. A calendar
// that needed one is kept, and says that it needs it again.
func (s *Store) CopyForBackup(ctx context.Context, path string) error {
	if err := s.copyTo(ctx, path); err != nil {
		return err
	}
	if err := withoutSignIns(ctx, path); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func withoutSignIns(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, statement := range []string{
		`PRAGMA secure_delete = ON`,
		`PRAGMA journal_mode = DELETE`,
		`DELETE FROM local_sync_connection`,
		`DELETE FROM local_calendar_write_target`,
		`UPDATE local_calendar_accounts SET client_secret = '', refresh_token = '', 
			problem = 'Sign in to ' || label || ' again to keep reading its calendars.'`,
		`VACUUM`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return db.Close()
}
