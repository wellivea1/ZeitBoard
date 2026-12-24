// Package format looks after a database of ZeitBoard's from one version to the
// next. It counts the ways its records have been kept, saves a copy before that
// changes, and leaves alone what a newer version made.
package format

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"non24.app/core/platform/privatefile"
)

const (
	copiesFolder = "copies"
	// Kept is how long a copy stays: long enough to notice that something is
	// wrong, and no longer, for it holds everything.
	Kept = 14 * 24 * time.Hour
)

// What opening records of another version ends with, for the owner.
var (
	ErrNewer  = errors.New("These records were made by a newer ZeitBoard, and this one could damage them. Install the newest version.")
	ErrNoRoom = errors.New("ZeitBoard saves a copy of your records before it changes how they are kept, and could not. Free some space on this disk, then open it again.")
)

// File is a database that has been opened.
type File struct {
	DB   *sql.DB
	Path string // "" or ":memory:" for one that is on no disk
	// Version counts the ways its records have been kept. It goes up with every
	// change that an older ZeitBoard could not read or would undo.
	Version int
	// Restricted gives each copy rights of its own, for this account alone.
	// Without it a copy has those of the folder it is in.
	Restricted bool
}

// Private makes an empty database file, if there is none, that no other account
// can read, and SQLite gives its journals the same rights. Where rights are not
// said by a file's mode, on Windows, those of its folder hold.
func Private(path string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	for _, each := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Chmod(each, 0o600); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// CopiesDir is where copies of the records in a folder are kept.
func CopiesDir(dir string) string { return filepath.Join(dir, copiesFolder) }

// Copies is where this one's are kept, or "".
func (f File) Copies() string {
	if f.Path == "" || f.Path == ":memory:" {
		return ""
	}
	return CopiesDir(filepath.Dir(f.Path))
}

// Ready looks at which version kept the records, and saves a copy of those of an
// older one. Only then may anything about them be changed.
func (f File) Ready(ctx context.Context) error {
	version, err := f.version(ctx)
	if err != nil {
		return err
	}
	if version > f.Version {
		return ErrNewer
	}
	var tables int
	if err := f.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'`).Scan(&tables); err != nil {
		return err
	}
	dir := f.Copies()
	if version == f.Version || tables == 0 || dir == "" {
		return nil
	}
	name := fmt.Sprintf("%s-before-format-%d-%s.db", strings.TrimSuffix(filepath.Base(f.Path), ".db"), f.Version, time.Now().Format("2006-01-02-150405"))
	err = os.MkdirAll(dir, 0o700)
	if err == nil && f.Restricted {
		err = privatefile.RestrictDir(dir)
	}
	if err == nil {
		err = f.CopyTo(ctx, filepath.Join(dir, name))
	}
	if err != nil {
		return ErrNoRoom
	}
	return nil
}

func (f File) version(ctx context.Context) (version int, err error) {
	err = f.DB.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version)
	return version, err
}

// Done notes that the records are kept as this version does.
func (f File) Done(ctx context.Context) error {
	version, err := f.version(ctx)
	if err != nil || version == f.Version {
		return err
	}
	_, err = f.DB.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, f.Version))
	return err
}

// CopyTo writes everything to a new database, whole or not at all.
func (f File) CopyTo(ctx context.Context, path string) error {
	if _, err := os.Stat(path); err == nil {
		return os.ErrExist
	}
	_, err := f.DB.ExecContext(ctx, `VACUUM INTO ?`, path)
	if err == nil {
		err = os.Chmod(path, 0o600)
	}
	if err == nil && f.Restricted {
		err = privatefile.Restrict(path)
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

// DropOldCopies removes the copies that have stayed long enough.
func (f File) DropOldCopies(now time.Time) {
	dir := f.Copies()
	if dir == "" {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && now.Sub(info.ModTime()) > Kept {
			_ = os.RemoveAll(filepath.Join(dir, entry.Name()))
		}
	}
	_ = os.Remove(dir) // Only if it is empty.
}

// DropCopies follows everything that is deleted for good, so that it is in no
// copy either.
func (f File) DropCopies() error {
	dir := f.Copies()
	if dir == "" {
		return nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("delete copies of the records: %w", err)
	}
	return nil
}
