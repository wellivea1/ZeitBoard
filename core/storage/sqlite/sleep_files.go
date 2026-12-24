package sqlite

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Sleep brought in from files. Each file's nights are kept together, so that
// bringing one in can be undone as a whole.

var sleepFilesSchema = []string{
	// Two computers can bring in the same file before they next sync, so a
	// record's name in a file is no longer required to be here once only.
	`DROP INDEX IF EXISTS idx_local_sleep_import_source_record`,
	`CREATE TABLE IF NOT EXISTS local_sleep_imports (
		import_id TEXT PRIMARY KEY,
		file_name TEXT NOT NULL,
		imported_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS local_sleep_import_members (
		observation_id TEXT PRIMARY KEY,
		import_id TEXT NOT NULL REFERENCES local_sleep_imports(import_id),
		FOREIGN KEY(observation_id) REFERENCES local_sleep_observations(observation_id) ON DELETE CASCADE
	)`,
	`CREATE INDEX IF NOT EXISTS idx_local_sleep_import_members_import
		ON local_sleep_import_members(import_id)`,
	// A file's name goes with the last of its nights.
	`CREATE TRIGGER IF NOT EXISTS trg_local_sleep_import_emptied
		AFTER DELETE ON local_sleep_import_members
		WHEN NOT EXISTS (SELECT 1 FROM local_sleep_import_members WHERE import_id = OLD.import_id)
		BEGIN
			DELETE FROM local_sleep_imports WHERE import_id = OLD.import_id;
		END`,
}

func (s *Store) initializeSleepFiles(ctx context.Context) error {
	for _, statement := range sleepFilesSchema {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("migrate sleep files: %w", err)
		}
	}
	return nil
}

// SleepImport is one file whose sleep was brought in, and how much of it is
// still here.
type SleepImport struct {
	ID         string
	FileName   string
	ImportedAt time.Time
	Sleeps     int
}

// ErrSleepImportMissing is an import whose nights are all gone already.
var ErrSleepImportMissing = errors.New("Its nights are no longer here.")

// BringInSleep keeps the sleep of one file, all of it or none. Every record gets
// a name of its own here: one that was erased can never return under its old
// name, and a file may be brought in again after it was undone.
func (s *Store) BringInSleep(ctx context.Context, fileName string, sleeps []SleepObservationRecord, at time.Time) (SleepImport, error) {
	if len(sleeps) == 0 {
		return SleepImport{}, errors.New("There is no new sleep in this file.")
	}
	id, err := newRecordName("sleepfile")
	if err != nil {
		return SleepImport{}, err
	}
	brought := SleepImport{ID: id, FileName: strings.TrimSpace(fileName), ImportedAt: at.UTC(), Sleeps: len(sleeps)}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SleepImport{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO local_sleep_imports(import_id, file_name, imported_at) VALUES(?, ?, ?)`,
		brought.ID, brought.FileName, formatSQLiteTime(brought.ImportedAt)); err != nil {
		return SleepImport{}, err
	}
	for _, sleep := range sleeps {
		if sleep.Provenance.AcquisitionMethod != ProvenanceAcquisitionFileImport {
			return SleepImport{}, errors.New("sleep from a file must say so")
		}
		if sleep.ObservationID, err = newRecordName("obs"); err != nil {
			return SleepImport{}, err
		}
		if err := insertSleepObservation(ctx, tx, sleep); err != nil {
			return SleepImport{}, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO local_sleep_import_members(observation_id, import_id) VALUES(?, ?)`,
			sleep.ObservationID, brought.ID); err != nil {
			return SleepImport{}, err
		}
	}
	return brought, tx.Commit()
}

func newRecordName(prefix string) (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return prefix + "_" + hex.EncodeToString(random[:]), nil
}

// SleepImports lists the files brought in on this computer, the newest first.
func (s *Store) SleepImports(ctx context.Context) ([]SleepImport, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.import_id, i.file_name, i.imported_at, COUNT(m.observation_id)
		FROM local_sleep_imports i JOIN local_sleep_import_members m ON m.import_id = i.import_id
		GROUP BY i.import_id ORDER BY i.imported_at DESC, i.import_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var imports []SleepImport
	for rows.Next() {
		var one SleepImport
		var importedAt string
		if err := rows.Scan(&one.ID, &one.FileName, &importedAt, &one.Sleeps); err != nil {
			return nil, err
		}
		if one.ImportedAt, err = time.Parse(time.RFC3339Nano, importedAt); err != nil {
			return nil, fmt.Errorf("stored imported_at: %w", err)
		}
		imports = append(imports, one)
	}
	return imports, rows.Err()
}

// UndoSleepImport deletes every night a file brought in, here and, with the next
// sync, everywhere else. It says how many there still were.
func (s *Store) UndoSleepImport(ctx context.Context, importID string) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	const members = `(SELECT observation_id FROM local_sleep_import_members WHERE import_id = ?)`
	erasedAt := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO local_sleep_erasures(record_id, erased_at)
		SELECT observation_id, ? FROM local_sleep_observations WHERE observation_id IN `+members+`
		UNION ALL SELECT correction_id, ? FROM local_sleep_corrections WHERE target_observation_id IN `+members,
		erasedAt, importID, erasedAt, importID); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM local_sleep_sync_records
		WHERE record_id IN `+members+`
			OR record_id IN (SELECT correction_id FROM local_sleep_corrections WHERE target_observation_id IN `+members+`)`,
		importID, importID); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM local_sleep_corrections WHERE target_observation_id IN `+members, importID); err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM local_sleep_observations WHERE observation_id IN `+members, importID)
	if err != nil {
		return 0, err
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if deleted == 0 {
		return 0, ErrSleepImportMissing
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int(deleted), s.compactDeletedData(ctx)
}
