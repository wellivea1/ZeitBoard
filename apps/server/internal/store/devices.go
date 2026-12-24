package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	ErrDeviceNotFound  = errors.New("device not found")
	ErrPairingNotFound = errors.New("pairing not found")
	// ErrPairingSpent is a code that was never made here, was used, or ran out.
	// Which of the three it was is nobody's business but the owner's.
	ErrPairingSpent = errors.New("the code does not work")
	ErrTooManyCodes = errors.New("too many codes are open")
)

// maxOpenPairings bounds the codes that work at one time. A page that shows a
// code has two at the most, while it renews one.
const maxOpenPairings = 20

type Device struct {
	ID         string     `json:"deviceId"`
	Label      string     `json:"label"`
	Kind       string     `json:"kind,omitempty"` // computer, phone or connector
	Here       bool       `json:"here"`           // runs on the server's own computer
	CreatedAt  time.Time  `json:"createdAt"`
	LastSeenAt *time.Time `json:"lastSeenAt,omitempty"`
	RevokedAt  *time.Time `json:"revokedAt,omitempty"`
}

// NewDevice is a device to be let in.
type NewDevice struct {
	ID        string
	Label     string
	Kind      string
	Here      bool
	TokenHash []byte
}

// Pairing is a code made for one new device (ADR-0090). The code itself is kept
// only as a digest, so a copy of the database lets nobody in. It is kept in the
// database, and not in memory, so that `zeitboardd pair` can make one for a
// server that is running.
type Pairing struct {
	ID        string
	HomeZone  string
	ExpiresAt time.Time
	DeviceID  string // the device that used it
}

// AddDevice lets in a device that needs no code: the ZeitBoard this server is
// part of.
func (s *Store) AddDevice(ctx context.Context, device NewDevice, at time.Time) error {
	return s.inTransaction(ctx, func(tx *sql.Tx) error { return addDevice(ctx, tx, device, at) })
}

func addDevice(ctx context.Context, tx *sql.Tx, device NewDevice, at time.Time) error {
	if device.ID == "" || len(device.TokenHash) != sha256.Size {
		return errors.New("device id and token hash are required")
	}
	created := at.UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx, `INSERT INTO devices(id, label, token_hash, created_at) VALUES(?, ?, ?, ?)`,
		device.ID, device.Label, device.TokenHash, created); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO device_details(device_id, kind, is_here, last_seen_at) VALUES(?, ?, ?, ?)`,
		device.ID, device.Kind, device.Here, created)
	return err
}

func (s *Store) inTransaction(ctx context.Context, do func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := do(tx); err != nil {
		return err
	}
	return tx.Commit()
}

const deviceColumns = `SELECT d.id, d.label, COALESCE(m.kind, ''), COALESCE(m.is_here, 0), d.created_at,
	COALESCE(m.last_seen_at, ''), d.revoked_at FROM devices d LEFT JOIN device_details m ON m.device_id = d.id`

func scanDevice(scan func(...any) error) (Device, error) {
	var device Device
	var created, seen, revoked string
	if err := scan(&device.ID, &device.Label, &device.Kind, &device.Here, &created, &seen, &revoked); err != nil {
		return Device{}, err
	}
	at, err := storedTime(created)
	if err != nil {
		return Device{}, err
	}
	device.CreatedAt = *at
	if device.LastSeenAt, err = storedTime(seen); err != nil {
		return Device{}, err
	}
	device.RevokedAt, err = storedTime(revoked)
	return device, err
}

// storedTime reads a time as it is kept, where nothing means never.
func storedTime(text string) (*time.Time, error) {
	if text == "" {
		return nil, nil
	}
	at, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return nil, err
	}
	at = at.UTC()
	return &at, nil
}

func (s *Store) FindDeviceByTokenHash(ctx context.Context, tokenHash []byte) (Device, error) {
	device, err := scanDevice(s.db.QueryRowContext(ctx, deviceColumns+` WHERE d.token_hash = ? AND d.revoked_at = ''`, tokenHash).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Device{}, ErrDeviceNotFound
	}
	return device, err
}

func (s *Store) ListDevices(ctx context.Context) ([]Device, error) {
	rows, err := s.db.QueryContext(ctx, deviceColumns+` ORDER BY d.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var devices []Device
	for rows.Next() {
		device, err := scanDevice(rows.Scan)
		if err != nil {
			return nil, err
		}
		devices = append(devices, device)
	}
	return devices, rows.Err()
}

// DeviceLabel is what a connected device is called.
func (s *Store) DeviceLabel(ctx context.Context, id string) (string, error) {
	var label string
	err := s.db.QueryRowContext(ctx, `SELECT label FROM devices WHERE id = ? AND revoked_at = ''`, id).Scan(&label)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrDeviceNotFound
	}
	return label, err
}

// DeviceSeen keeps when a device last asked for something.
func (s *Store) DeviceSeen(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE device_details SET last_seen_at = ? WHERE device_id = ?`, at.UTC().Format(time.RFC3339Nano), id)
	return err
}

// RenameDevice gives a connected device another name.
func (s *Store) RenameDevice(ctx context.Context, id, label string) error {
	return s.changeDevice(ctx, `UPDATE devices SET label = ? WHERE id = ? AND revoked_at = ''`, label, id)
}

func (s *Store) RevokeDevice(ctx context.Context, id string, revokedAt time.Time) error {
	return s.changeDevice(ctx, `UPDATE devices SET revoked_at = ? WHERE id = ? AND revoked_at = ''`, revokedAt.UTC().Format(time.RFC3339Nano), id)
}

func (s *Store) changeDevice(ctx context.Context, statement string, args ...any) error {
	result, err := s.db.ExecContext(ctx, statement, args...)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrDeviceNotFound
	}
	return nil
}

// Awaits says whether anyone but this computer may want to reach the server: a
// device elsewhere is connected, or a code is open for one until the time given.
func (s *Store) Awaits(ctx context.Context, now time.Time) (elsewhere bool, open time.Time, err error) {
	var latest string
	if err := s.db.QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM devices d LEFT JOIN device_details m ON m.device_id = d.id WHERE d.revoked_at = '' AND COALESCE(m.is_here, 0) = 0),
		COALESCE((SELECT MAX(expires_at) FROM pairings WHERE device_id = '' AND expires_at > ?), '')`, storedSecond(now)).Scan(&elsewhere, &latest); err != nil {
		return false, time.Time{}, err
	}
	until, err := storedTime(latest)
	if err != nil || until == nil {
		return elsewhere, time.Time{}, err
	}
	return elsewhere, *until, nil
}

// storedSecond writes a time so that later sorts after earlier, which fractions
// of a second would break.
func storedSecond(at time.Time) string { return at.UTC().Truncate(time.Second).Format(time.RFC3339) }

// AddPairing keeps a new code, and forgets those that ran out a day ago.
func (s *Store) AddPairing(ctx context.Context, pairing Pairing, digest []byte, now time.Time) error {
	if pairing.ID == "" || len(digest) != sha256.Size || !pairing.ExpiresAt.After(now) {
		return errors.New("a pairing needs an id, a digest and an end")
	}
	return s.inTransaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM pairings WHERE expires_at < ?`, storedSecond(now.Add(-24*time.Hour))); err != nil {
			return err
		}
		var open int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM pairings WHERE device_id = '' AND expires_at > ?`, storedSecond(now)).Scan(&open); err != nil {
			return err
		}
		if open >= maxOpenPairings {
			return ErrTooManyCodes
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO pairings(id, digest, home_zone, expires_at) VALUES(?, ?, ?, ?)`,
			pairing.ID, digest, pairing.HomeZone, storedSecond(pairing.ExpiresAt))
		return err
	})
}

// UsePairing spends a code on one device. Both happen or neither does, so a
// code can never let in two.
func (s *Store) UsePairing(ctx context.Context, digest []byte, device NewDevice, now time.Time) (Pairing, error) {
	var pairing Pairing
	err := s.inTransaction(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `UPDATE pairings SET device_id = ? WHERE digest = ? AND device_id = '' AND expires_at > ? RETURNING id, home_zone`,
			device.ID, digest, storedSecond(now)).Scan(&pairing.ID, &pairing.HomeZone); errors.Is(err, sql.ErrNoRows) {
			return ErrPairingSpent
		} else if err != nil {
			return err
		}
		return addDevice(ctx, tx, device, now)
	})
	if err != nil && !errors.Is(err, ErrPairingSpent) {
		return Pairing{}, fmt.Errorf("use pairing: %w", err)
	}
	return pairing, err
}

func (s *Store) Pairing(ctx context.Context, id string) (Pairing, error) {
	pairing := Pairing{ID: id}
	var expires string
	err := s.db.QueryRowContext(ctx, `SELECT home_zone, expires_at, device_id FROM pairings WHERE id = ?`, id).Scan(&pairing.HomeZone, &expires, &pairing.DeviceID)
	if errors.Is(err, sql.ErrNoRows) {
		return Pairing{}, ErrPairingNotFound
	}
	if err != nil {
		return Pairing{}, err
	}
	pairing.ExpiresAt, err = time.Parse(time.RFC3339, expires)
	return pairing, err
}

// RemovePairing ends a code that nobody used. One that was used stays, so that
// the page that showed it can still say who came.
func (s *Store) RemovePairing(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM pairings WHERE id = ? AND device_id = ''`, id)
	return err
}
