package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"non24.app/core/domain"
	"non24.app/core/platform/privatefile"

	_ "modernc.org/sqlite"
)

type Store struct {
	db   *sql.DB
	path string

	// restrictErr records whether the database files actually carry the
	// owner-only permissions this project claims for them.
	restrictErr error
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db, path: path}
	if err := store.prepare(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	if dir := store.copiesDir(); dir != "" {
		dropOldCopies(dir, time.Now())
	}
	// Every recorded sleep is in this file. Restricting it after migration is
	// deliberate: WAL mode creates the -wal and -shm companions on the first
	// write, and they hold the same content as the database itself, so they
	// have to be covered too. A failure here is not fatal — the store still
	// works — but it is reported, because a permission this project claims and
	// did not get is exactly the thing docs/privacy.md must not assert.
	store.restrictErr = store.restrictFiles()
	return store, nil
}

// restrictFiles limits the database and its companions to the current user.
// It is safe to call repeatedly; callers do after a checkpoint, because SQLite
// recreates the companions.
func (s *Store) restrictFiles() error {
	if s.path == "" || s.path == ":memory:" || strings.HasPrefix(s.path, "file::memory:") {
		return nil
	}
	return privatefile.RestrictExisting(s.path, s.path+"-wal", s.path+"-shm", s.path+"-journal")
}

// FilePermissionError reports a failure to restrict the database files, or nil
// when they carry the intended permissions.
func (s *Store) FilePermissionError() error { return s.restrictErr }

func (s *Store) Close() error { return s.db.Close() }

// localSchema is every table and index the store keeps, created if missing,
// with the pragmas each connection runs under. A change that is not additive
// fails the upgrade tests, and then needs its own migration.
var localSchema = []string{
	`PRAGMA foreign_keys = ON`,
	`PRAGMA secure_delete = ON`,
	`PRAGMA journal_mode = WAL`,
	`PRAGMA busy_timeout = 5000`,
	`CREATE TABLE IF NOT EXISTS source_observations (
		id TEXT PRIMARY KEY,
		source_id TEXT NOT NULL,
		external_id TEXT NOT NULL DEFAULT '',
		kind TEXT NOT NULL,
		observed_utc TEXT NOT NULL,
		zone_id TEXT NOT NULL,
		recorded_at TEXT NOT NULL,
		evidence_json BLOB NOT NULL,
		payload_json BLOB NOT NULL
	)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_source_external
		ON source_observations(source_id, external_id) WHERE external_id <> ''`,
	`CREATE INDEX IF NOT EXISTS idx_source_observations_source ON source_observations(source_id)`,
	`CREATE TABLE IF NOT EXISTS source_collection_preferences (
		source_id TEXT PRIMARY KEY,
		enabled INTEGER NOT NULL CHECK(enabled IN (0, 1)),
		zone_id TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS manual_corrections (
		id TEXT PRIMARY KEY,
		target_id TEXT NOT NULL,
		created_at TEXT NOT NULL,
		correction_json BLOB NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS phase_estimates (
		id TEXT PRIMARY KEY,
		created_at TEXT NOT NULL,
		estimate_json BLOB NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS medication_events (
		id TEXT PRIMARY KEY,
		taken_at TEXT NOT NULL,
		event_json BLOB NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS share_profiles (
		id TEXT PRIMARY KEY,
		created_at TEXT NOT NULL,
		profile_json BLOB NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS local_sleep_observations (
		observation_id TEXT PRIMARY KEY,
		kind TEXT NOT NULL,
		start_at TEXT NOT NULL,
		end_at TEXT NOT NULL,
		zone_id TEXT NOT NULL,
		classification TEXT NOT NULL,
		acquisition_method TEXT NOT NULL,
		evidence_status TEXT NOT NULL,
		recorded_at TEXT NOT NULL,
		source_record_id TEXT NOT NULL DEFAULT '',
		payload_json BLOB NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_local_sleep_observations_start
		ON local_sleep_observations(start_at)`,
	// One-tap logging parks an onset here between the two taps. It is an
	// intent, not an observation: appending at the first tap would put a
	// row in the append-only log whose end had not happened yet. At most
	// one exists, so the id is fixed.
	`CREATE TABLE IF NOT EXISTS local_sleep_pending (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		started_at TEXT NOT NULL,
		zone_id TEXT NOT NULL,
		marked_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS local_sleep_corrections (
		correction_id TEXT PRIMARY KEY,
		target_observation_id TEXT NOT NULL,
		created_at TEXT NOT NULL,
		reason TEXT NOT NULL,
		changes_json BLOB NOT NULL,
		payload_json BLOB NOT NULL,
		FOREIGN KEY(target_observation_id) REFERENCES local_sleep_observations(observation_id)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_local_sleep_corrections_target
		ON local_sleep_corrections(target_observation_id, created_at)`,
	`CREATE TABLE IF NOT EXISTS local_sync_state (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS local_sleep_sync_records (
		record_id TEXT PRIMARY KEY,
		kind TEXT NOT NULL,
		payload_hash TEXT NOT NULL,
		pushed_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS local_sleep_erasures (
		record_id TEXT PRIMARY KEY,
		erased_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS local_tasks (
		task_id TEXT PRIMARY KEY,
		status TEXT NOT NULL,
		revision INTEGER NOT NULL DEFAULT 1 CHECK(revision >= 1),
		created_at TEXT NOT NULL,
		payload_json BLOB NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS local_task_sync_records (
		record_id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		pushed_at TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS local_medications (
		medication_id TEXT PRIMARY KEY,
		active INTEGER NOT NULL CHECK(active IN (0, 1)),
		revision INTEGER NOT NULL CHECK(revision >= 1),
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		payload_json BLOB NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_local_medications_active
		ON local_medications(active, updated_at)`,
	`CREATE TABLE IF NOT EXISTS local_medication_events (
		event_id TEXT PRIMARY KEY,
		medication_id TEXT NOT NULL,
		dose_at TEXT NOT NULL,
		status TEXT NOT NULL CHECK(status IN ('taken', 'skipped')),
		scheduled INTEGER NOT NULL CHECK(scheduled IN (0, 1)),
		recorded_at TEXT NOT NULL,
		payload_json BLOB NOT NULL,
		FOREIGN KEY(medication_id) REFERENCES local_medications(medication_id) ON DELETE CASCADE
	)`,
	`CREATE INDEX IF NOT EXISTS idx_local_medication_events_dose
		ON local_medication_events(dose_at, event_id)`,
	`CREATE TRIGGER IF NOT EXISTS trg_local_medication_events_immutable
		BEFORE UPDATE ON local_medication_events
		BEGIN
			SELECT RAISE(ABORT, 'medication events are immutable');
		END`,
	`CREATE TABLE IF NOT EXISTS local_medication_event_corrections (
		correction_id TEXT PRIMARY KEY,
		target_event_id TEXT NOT NULL,
		supersedes_correction_id TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL,
		reason TEXT NOT NULL CHECK(reason IN ('user_edit', 'duplicate', 'invalid_time')),
		changes_json BLOB NOT NULL,
		payload_json BLOB NOT NULL,
		FOREIGN KEY(target_event_id) REFERENCES local_medication_events(event_id) ON DELETE CASCADE
	)`,
	`CREATE INDEX IF NOT EXISTS idx_local_medication_corrections_target
		ON local_medication_event_corrections(target_event_id, created_at, correction_id)`,
	`CREATE TRIGGER IF NOT EXISTS trg_local_medication_corrections_immutable
		BEFORE UPDATE ON local_medication_event_corrections
		BEGIN
			SELECT RAISE(ABORT, 'medication event corrections are immutable');
		END`,
	`CREATE TABLE IF NOT EXISTS local_medication_reminder_claims (
		occurrence_id TEXT PRIMARY KEY,
		medication_id TEXT NOT NULL,
		scheduled_at TEXT NOT NULL,
		claimed_at TEXT NOT NULL,
		FOREIGN KEY(medication_id) REFERENCES local_medications(medication_id) ON DELETE CASCADE
	)`,
	`CREATE INDEX IF NOT EXISTS idx_local_medication_reminder_claims_medication
		ON local_medication_reminder_claims(medication_id, scheduled_at)`,
	`CREATE TRIGGER IF NOT EXISTS trg_local_medication_reminder_claims_immutable
		BEFORE UPDATE ON local_medication_reminder_claims
		BEGIN
			SELECT RAISE(ABORT, 'medication reminder claims are immutable');
		END`,
	`CREATE TABLE IF NOT EXISTS local_rhythm_markers (
		marker_id TEXT PRIMARY KEY,
		kind TEXT NOT NULL CHECK(kind IN ('travel', 'illness', 'disruption', 'forced_schedule')),
		start_at TEXT NOT NULL,
		end_at TEXT NOT NULL DEFAULT '',
		zone_id TEXT NOT NULL,
		recorded_at TEXT NOT NULL,
		payload_json BLOB NOT NULL,
		CHECK(end_at = '' OR end_at > start_at)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_local_rhythm_markers_start
		ON local_rhythm_markers(start_at, marker_id)`,
	`CREATE TRIGGER IF NOT EXISTS trg_local_rhythm_markers_immutable
		BEFORE UPDATE ON local_rhythm_markers
		BEGIN
			SELECT RAISE(ABORT, 'rhythm markers are immutable');
		END`,
	// What a phone found when it checked a source (ADR-0054), kept as sent.
	`CREATE TABLE IF NOT EXISTS local_source_reports (
		report_id TEXT PRIMARY KEY,
		device_id TEXT NOT NULL,
		source TEXT NOT NULL,
		outcome TEXT NOT NULL CHECK(outcome IN ('read', 'permission_missing', 'unavailable', 'read_failed')),
		reported_at TEXT NOT NULL,
		payload_json BLOB NOT NULL
	)`,
	// Statuses the owner reported (ADR-0070), kept as reported.
	`CREATE TABLE IF NOT EXISTS local_status_reports (
		status_id TEXT PRIMARY KEY,
		status TEXT NOT NULL CHECK(status IN ('awake', 'trying_to_sleep', 'do_not_disturb', 'cleared')),
		reported_at TEXT NOT NULL,
		payload_json BLOB NOT NULL
	)`,
	`CREATE TRIGGER IF NOT EXISTS trg_local_status_reports_immutable
		BEFORE UPDATE ON local_status_reports
		BEGIN
			SELECT RAISE(ABORT, 'status reports are immutable');
		END`,
	// Choices that travel between the owner's devices (ADR-0074), kept as made.
	`CREATE TABLE IF NOT EXISTS local_setting_records (
		setting_id TEXT PRIMARY KEY,
		name TEXT NOT NULL CHECK(name IN ('share_status_by_default', 'follow_sleep_taps', 'clock')),
		changed_at TEXT NOT NULL,
		payload_json BLOB NOT NULL
	)`,
	`CREATE TRIGGER IF NOT EXISTS trg_local_setting_records_immutable
		BEFORE UPDATE ON local_setting_records
		BEGIN
			SELECT RAISE(ABORT, 'setting records are immutable');
		END`,
	`CREATE TRIGGER IF NOT EXISTS trg_local_source_reports_immutable
		BEFORE UPDATE ON local_source_reports
		BEGIN
			SELECT RAISE(ABORT, 'source reports are immutable');
		END`,
	`CREATE TABLE IF NOT EXISTS local_calendar_sources (
		source_id TEXT PRIMARY KEY,
		label TEXT NOT NULL,
		kind TEXT NOT NULL CHECK(kind IN ('ics', 'caldav', 'zeitboard')),
		read_only INTEGER NOT NULL CHECK(read_only IN (0, 1)),
		coverage_start_at TEXT NOT NULL,
		coverage_end_at TEXT NOT NULL,
		last_imported_at TEXT NOT NULL,
		endpoint TEXT NOT NULL DEFAULT '',
		CHECK(
			(kind IN ('ics', 'caldav') AND read_only = 1) OR
			(kind = 'zeitboard' AND read_only = 0)
		)
	)`,
	`CREATE TABLE IF NOT EXISTS local_calendar_events (
		event_id TEXT PRIMARY KEY,
		source_id TEXT NOT NULL,
		source_record_id TEXT NOT NULL,
		title TEXT NOT NULL,
		start_at TEXT NOT NULL,
		end_at TEXT NOT NULL,
		zone_id TEXT NOT NULL,
		all_day INTEGER NOT NULL CHECK(all_day IN (0, 1)),
		busy INTEGER NOT NULL CHECK(busy IN (0, 1)),
		ownership TEXT NOT NULL CHECK(ownership IN ('imported', 'app_owned')),
		created_at TEXT NOT NULL,
		location TEXT NOT NULL DEFAULT '',
		notes TEXT NOT NULL DEFAULT '',
		task_id TEXT NOT NULL DEFAULT '',
		task_revision INTEGER NOT NULL DEFAULT 0,
		proposal_id TEXT NOT NULL DEFAULT '',
		FOREIGN KEY(source_id) REFERENCES local_calendar_sources(source_id) ON DELETE CASCADE,
		UNIQUE(source_id, source_record_id),
		CHECK(end_at >= start_at),
		CHECK(busy = 0 OR end_at > start_at),
		CHECK(
			(ownership = 'imported' AND task_id = '' AND task_revision = 0 AND proposal_id = '') OR
			(ownership = 'app_owned' AND task_id <> '' AND task_revision >= 1 AND proposal_id <> '')
		)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_local_calendar_events_interval
		ON local_calendar_events(start_at, end_at)`,
	`CREATE INDEX IF NOT EXISTS idx_local_calendar_events_busy
		ON local_calendar_events(busy, start_at, end_at)`,
	`CREATE TRIGGER IF NOT EXISTS trg_local_calendar_imported_immutable
		BEFORE UPDATE ON local_calendar_events
		WHEN OLD.ownership = 'imported'
		BEGIN
			SELECT RAISE(ABORT, 'imported calendar events are immutable');
		END`,
	`CREATE TABLE IF NOT EXISTS local_proposal_decisions (
		decision_id TEXT PRIMARY KEY,
		proposal_id TEXT NOT NULL,
		task_id TEXT NOT NULL,
		task_revision INTEGER NOT NULL,
		estimate_id TEXT NOT NULL,
		proposal_title TEXT NOT NULL,
		proposal_start_at TEXT NOT NULL,
		proposal_end_at TEXT NOT NULL,
		zone_id TEXT NOT NULL,
		confidence TEXT NOT NULL CHECK(confidence IN ('low', 'medium', 'high')),
		explanation_codes_json BLOB NOT NULL,
		decision TEXT NOT NULL CHECK(decision IN ('approved', 'rejected', 'undone')),
		decided_at TEXT NOT NULL,
		supersedes_decision_id TEXT NOT NULL DEFAULT '',
		event_id TEXT NOT NULL DEFAULT '',
		snapshot_start_at TEXT NOT NULL,
		snapshot_end_at TEXT NOT NULL,
		event_snapshot_hash TEXT NOT NULL,
		sleep_snapshot_hash TEXT NOT NULL DEFAULT '',
		CHECK(snapshot_end_at > snapshot_start_at),
		CHECK(proposal_end_at > proposal_start_at),
		CHECK(
			(decision = 'approved' AND event_id <> '' AND supersedes_decision_id = '') OR
			(decision = 'rejected' AND event_id = '' AND supersedes_decision_id = '') OR
			(decision = 'undone' AND supersedes_decision_id <> '')
		)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_local_proposal_decisions_proposal
		ON local_proposal_decisions(proposal_id, decided_at, decision_id)`,
}

func (s *Store) prepare(ctx context.Context) error {
	if err := s.readyToChange(ctx); err != nil {
		return err
	}
	if err := s.initialize(ctx); err != nil {
		return err
	}
	return s.changed(ctx)
}

func (s *Store) initialize(ctx context.Context) error {
	for _, statement := range localSchema {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("migrate sqlite: %w", err)
		}
	}
	// Spans one algorithm's observations, such as those read from Windows'
	// power log, without parsing the evidence of every other one. It only
	// speeds a span, so failing to build it is not fatal: evidence SQLite
	// cannot parse, which no build writes but a damaged file could hold, would
	// otherwise keep the whole database from opening. Only a span that meets
	// it fails then, as before the index, and the next opening tries again.
	_, _ = s.db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_source_observations_algorithm
		ON source_observations(source_id, json_extract(evidence_json, '$.algorithm'), observed_utc)`)
	if err := s.initializeSleepFiles(ctx); err != nil {
		return err
	}
	if err := s.initializeSleepAnalysis(ctx); err != nil {
		return err
	}
	if err := s.initializeTaskConflicts(ctx); err != nil {
		return err
	}
	if err := s.initializeSyncConnection(ctx); err != nil {
		return err
	}
	if err := s.initializePlacementSync(ctx); err != nil {
		return err
	}
	if err := s.initializeMedicationSync(ctx); err != nil {
		return err
	}
	if err := s.initializeAgentProposals(ctx); err != nil {
		return err
	}
	if err := s.initializeCalendarWriteBack(ctx); err != nil {
		return err
	}
	if err := s.initializeAccountActivity(ctx); err != nil {
		return err
	}
	if err := s.initializeCalendarSubscriptions(ctx); err != nil {
		return err
	}
	if err := s.initializeCalendarAccounts(ctx); err != nil {
		return err
	}
	if err := s.initializeOwnerEvents(ctx); err != nil {
		return err
	}
	// Validate the current shape without rewriting development-era records.
	// Packaged-release upgrade guarantees begin with the first release.
	for _, query := range []string{
		`SELECT revision FROM local_tasks LIMIT 0`,
		`SELECT sleep_snapshot_hash FROM local_proposal_decisions LIMIT 0`,
	} {
		rows, err := s.db.QueryContext(ctx, query)
		if err != nil {
			return errors.New("These records were made by another version of ZeitBoard, and this one cannot read them. Nothing was changed.")
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) AppendObservation(ctx context.Context, observation domain.SourceObservation) error {
	return s.Append(ctx, []domain.SourceObservation{observation})
}

// Append commits a collector's transition batch together. A failed batch leaves
// neither a partial suspend/resume pair nor a partially recorded restart.
func (s *Store) Append(ctx context.Context, observations []domain.SourceObservation) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, observation := range observations {
		if err := appendObservation(ctx, tx, observation); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func appendObservation(ctx context.Context, tx *sql.Tx, observation domain.SourceObservation) error {
	if observation.ID == "" || observation.SourceID == "" {
		return errors.New("observation ID and source ID are required")
	}
	if err := observation.ObservedAt.Validate(); err != nil {
		return err
	}
	evidence, err := json.Marshal(observation.Evidence)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO source_observations(
		id, source_id, external_id, kind, observed_utc, zone_id, recorded_at, evidence_json, payload_json
	) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		observation.ID, observation.SourceID, observation.ExternalID, observation.Kind,
		observation.ObservedAt.UTC.Format(time.RFC3339Nano), observation.ObservedAt.ZoneID,
		observation.RecordedAt.UTC().Format(time.RFC3339Nano), evidence, []byte(observation.Payload),
	)
	return err
}

func (s *Store) AddCorrection(ctx context.Context, correction domain.ManualCorrection) error {
	encoded, err := json.Marshal(correction)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO manual_corrections(id, target_id, created_at, correction_json) VALUES(?, ?, ?, ?)`, correction.ID, correction.TargetID, correction.CreatedAt.UTC().Format(time.RFC3339Nano), encoded)
	return err
}

func (s *Store) SaveEstimate(ctx context.Context, estimate domain.PhaseEstimate) error {
	encoded, err := json.Marshal(estimate)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO phase_estimates(id, created_at, estimate_json) VALUES(?, ?, ?)`, estimate.ID, estimate.CreatedAt.UTC().Format(time.RFC3339Nano), encoded)
	return err
}

func (s *Store) SaveMedicationEvent(ctx context.Context, event domain.MedicationEvent) error {
	encoded, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO medication_events(id, taken_at, event_json) VALUES(?, ?, ?)`, event.ID, event.TakenAt.UTC.Format(time.RFC3339Nano), encoded)
	return err
}

func (s *Store) SaveShareProfile(ctx context.Context, profile domain.ShareProfile) error {
	encoded, err := json.Marshal(profile)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO share_profiles(id, created_at, profile_json) VALUES(?, ?, ?)`, profile.ID, profile.CreatedAt.UTC().Format(time.RFC3339Nano), encoded)
	return err
}

type ExportBundle struct {
	SchemaVersion    int                        `json:"schemaVersion"`
	ExportedAt       time.Time                  `json:"exportedAt"`
	Observations     []domain.SourceObservation `json:"observations"`
	Corrections      []domain.ManualCorrection  `json:"corrections"`
	Estimates        []domain.PhaseEstimate     `json:"estimates"`
	MedicationEvents []domain.MedicationEvent   `json:"medicationEvents"`
	ShareProfiles    []domain.ShareProfile      `json:"shareProfiles"`
}

func (s *Store) Export(ctx context.Context) (ExportBundle, error) {
	bundle := ExportBundle{SchemaVersion: 1, ExportedAt: time.Now().UTC()}
	rows, err := s.db.QueryContext(ctx, `SELECT id, source_id, external_id, kind, observed_utc, zone_id, recorded_at, evidence_json, payload_json FROM source_observations ORDER BY observed_utc`)
	if err != nil {
		return bundle, err
	}
	for rows.Next() {
		var observation domain.SourceObservation
		var observedUTC, recordedAt string
		var evidence, payload []byte
		if err := rows.Scan(&observation.ID, &observation.SourceID, &observation.ExternalID, &observation.Kind, &observedUTC, &observation.ObservedAt.ZoneID, &recordedAt, &evidence, &payload); err != nil {
			_ = rows.Close()
			return bundle, err
		}
		observation.ObservedAt.UTC, _ = time.Parse(time.RFC3339Nano, observedUTC)
		observation.RecordedAt, _ = time.Parse(time.RFC3339Nano, recordedAt)
		if err := json.Unmarshal(evidence, &observation.Evidence); err != nil {
			_ = rows.Close()
			return bundle, err
		}
		observation.Payload = append([]byte(nil), payload...)
		bundle.Observations = append(bundle.Observations, observation)
	}
	if err := rows.Close(); err != nil {
		return bundle, err
	}
	if err := s.readJSONRows(ctx, `SELECT correction_json FROM manual_corrections ORDER BY created_at`, func(value []byte) error {
		var item domain.ManualCorrection
		if err := json.Unmarshal(value, &item); err != nil {
			return err
		}
		bundle.Corrections = append(bundle.Corrections, item)
		return nil
	}); err != nil {
		return bundle, err
	}
	if err := s.readJSONRows(ctx, `SELECT estimate_json FROM phase_estimates ORDER BY created_at`, func(value []byte) error {
		var item domain.PhaseEstimate
		if err := json.Unmarshal(value, &item); err != nil {
			return err
		}
		bundle.Estimates = append(bundle.Estimates, item)
		return nil
	}); err != nil {
		return bundle, err
	}
	if err := s.readJSONRows(ctx, `SELECT event_json FROM medication_events ORDER BY taken_at`, func(value []byte) error {
		var item domain.MedicationEvent
		if err := json.Unmarshal(value, &item); err != nil {
			return err
		}
		bundle.MedicationEvents = append(bundle.MedicationEvents, item)
		return nil
	}); err != nil {
		return bundle, err
	}
	if err := s.readJSONRows(ctx, `SELECT profile_json FROM share_profiles ORDER BY created_at`, func(value []byte) error {
		var item domain.ShareProfile
		if err := json.Unmarshal(value, &item); err != nil {
			return err
		}
		bundle.ShareProfiles = append(bundle.ShareProfiles, item)
		return nil
	}); err != nil {
		return bundle, err
	}
	return bundle, nil
}

func (s *Store) readJSONRows(ctx context.Context, query string, visit func([]byte) error) error {
	return readJSONRows(ctx, s.db, query, visit)
}

func readJSONRows(ctx context.Context, queryer queryContext, query string, visit func([]byte) error, args ...any) error {
	rows, err := queryer.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var value []byte
		if err := rows.Scan(&value); err != nil {
			return err
		}
		if err := visit(value); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *Store) DeleteAll(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for _, table := range []string{"local_calendar_write_target", "local_calendar_writes", "local_placement_sync_records", "local_sync_connection", "local_sync_seen", "local_sync_deferred_corrections", "local_sleep_analysis", "local_recompute_runs", "source_collection_preferences", "source_observations", "manual_corrections", "phase_estimates", "medication_events", "share_profiles", "local_sleep_corrections", "local_sleep_observations", "local_medication_sync_records", "local_evidence_sync_records", "local_sync_deferred_medication", "local_medication_reminder_claims", "local_medication_event_corrections", "local_medication_events", "local_medications", "local_rhythm_markers", "local_proposal_decisions", "local_calendar_subscriptions", "local_calendar_account_calendars", "local_calendar_accounts", "local_calendar_events", "local_calendar_sources", "local_account_activity_minutes", "local_account_activity_imports",
		// The owner's events go as the rest of this computer's copy does; the
		// server keeps its own, as it keeps the nights.
		"local_owner_events", "local_owner_event_sync_records", "local_sync_erased_events",
		// So do the statuses, the checks of sources and the choices kept for
		// the owner's other devices.
		"local_status_reports", "local_source_reports", "local_setting_records"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.compactDeletedData(ctx)
}

// compactDeletedData follows everything that is deleted for good, so that it is
// gone from the file too, and from the copies of it.
func (s *Store) compactDeletedData(ctx context.Context) error {
	if dir := s.copiesDir(); dir != "" {
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("delete copies of the records: %w", err)
		}
	}
	if _, err := s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `VACUUM`)
	return err
}
