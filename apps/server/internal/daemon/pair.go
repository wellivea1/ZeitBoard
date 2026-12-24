package daemon

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"non24.app/core/pairing"
	"non24.app/server/internal/api"
	"non24.app/server/internal/config"
	"non24.app/server/internal/store"
)

// ErrCodeEnded is a code that ran out before a device used it.
var ErrCodeEnded = errors.New("nobody used the code within ten minutes")

// Waiting is a code shown at a standing server for one new device. It is made
// beside the running server, through the records both of them open.
type Waiting struct {
	// Name is this computer's, for people.
	Name      string
	Link      pairing.Link
	ExpiresAt time.Time

	id string
	st *store.Store
}

// OpenPairing makes a code for the server that runs with this configuration.
func OpenPairing(ctx context.Context, configPath string) (*Waiting, error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	// Without the certificate's key, which only the server's own account reads.
	certificate, err := cfg.Certificate()
	if err != nil {
		return nil, err
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, DatabaseName), cfg.DataKey)
	if err != nil {
		return nil, err
	}
	waiting := &Waiting{st: st}
	host, err := newStanding(ctx, cfg, st, certificate)
	if err == nil {
		var made store.Pairing
		// Nobody here knows the home time zone. A new device uses its own.
		waiting.Name = host.Self().Name
		made, waiting.Link, err = api.MakeCode(ctx, st, host, "", time.Now())
		waiting.id, waiting.ExpiresAt = made.ID, made.ExpiresAt
	}
	if err != nil {
		return nil, errors.Join(err, st.Close())
	}
	return waiting, nil
}

// Device waits for the one that uses the code, and gives its name.
func (w *Waiting) Device(ctx context.Context) (string, error) {
	look := time.NewTicker(time.Second)
	defer look.Stop()
	for {
		kept, err := w.st.Pairing(ctx, w.id)
		if err != nil {
			return "", err
		}
		if kept.DeviceID != "" {
			return w.st.DeviceLabel(ctx, kept.DeviceID)
		}
		if !kept.ExpiresAt.After(time.Now()) {
			return "", ErrCodeEnded
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-look.C:
		}
	}
}

// Close ends the code if nobody used it.
func (w *Waiting) Close() error {
	return errors.Join(w.st.RemovePairing(context.Background(), w.id), w.st.Close())
}
