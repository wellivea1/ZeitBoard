package sqlite

import (
	"context"
	"database/sql"
	"os"

	"non24.app/core/storage/format"
)

// schemaVersion counts the ways the records have been kept. It goes up with every
// change that an older ZeitBoard could not read or would undo, and then a copy is
// saved before the change is made.
const schemaVersion = 1

// What opening records of another version ends with, for the owner.
var (
	ErrNewerRecords = format.ErrNewer
	ErrNoRoomToCopy = format.ErrNoRoom
)

// CopiesDir is where copies of the records in a folder are kept.
func CopiesDir(dir string) string { return format.CopiesDir(dir) }

func (s *Store) file() format.File {
	return format.File{DB: s.db, Path: s.path, Version: schemaVersion, Restricted: true}
}

// CopyForBackup writes the records to a new database without what belongs to
// this computer alone: its connection, and its sign-ins to calendars. A calendar
// that needed one is kept, and says that it needs it again.
func (s *Store) CopyForBackup(ctx context.Context, path string) error {
	if err := s.file().CopyTo(ctx, path); err != nil {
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
