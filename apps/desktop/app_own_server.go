package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"non24.app/core/pairing"
	"non24.app/core/storage/format"
	"non24.app/server/local"
)

// ZeitBoard's own server (ADR-0089): the same server as a standing one, inside
// this program. It starts when something first needs a server, and from then on
// with ZeitBoard. The desktop speaks to it as to any other.

// containOwnServer keeps it to this computer, for tests and for a build made to
// be looked at in a browser: the firewall would ask about every new program.
var containOwnServer bool

const (
	ownServerStopTimeout = 3 * time.Second
	ownServerFolder      = "server"
)

var errAppOnly = errors.New("Connect this computer to your ZeitBoard server first, under Settings › Devices.")

// ownServerDir is beside the app's own records, and moves with them.
func (a *App) ownServerDir() (string, error) {
	if a.configDir == "" {
		return "", errors.New("ZeitBoard could not find its data folder.")
	}
	return filepath.Join(a.configDir, ownServerFolder), nil
}

// ownServer is the server inside this ZeitBoard, started if it is not running.
func (a *App) ownServer() (*local.Server, error) {
	a.ownServerMu.Lock()
	defer a.ownServerMu.Unlock()
	if a.ownServerRunning != nil {
		return a.ownServerRunning, nil
	}
	if a.closing.Load() {
		return nil, errors.New("ZeitBoard is closing.")
	}
	dir, err := a.ownServerDir()
	if err != nil {
		return nil, err
	}
	server, err := local.Start(a.applicationContext(), local.Options{Dir: dir, Contained: containOwnServer})
	if errors.Is(err, local.ErrPortsTaken) {
		return nil, errors.New("Your devices cannot reach this computer, because another program uses ZeitBoard's ports, 47115 to 47117. Close that program, or restart the computer.")
	}
	for _, said := range []error{format.ErrNewer, format.ErrNoRoom} {
		if errors.Is(err, said) {
			return nil, said
		}
	}
	if err != nil {
		return nil, errors.New("The part of ZeitBoard that keeps your devices in step did not start. Restart ZeitBoard. Your records on this computer are not affected.")
	}
	a.ownServerRunning = server
	return server, nil
}

func (a *App) stopOwnServer() {
	a.ownServerMu.Lock()
	defer a.ownServerMu.Unlock()
	if a.ownServerRunning == nil {
		return
	}
	// A phone in the middle of something gets a moment to finish.
	ctx, cancel := context.WithTimeout(context.Background(), ownServerStopTimeout)
	defer cancel()
	_ = a.ownServerRunning.Close(ctx)
	a.ownServerRunning = nil
}

// dropOwnServer ends it for good, after another server has taken over: the
// devices it knew join that one, and a second copy of the records would only
// grow old.
func (a *App) dropOwnServer() error {
	a.stopOwnServer()
	dir, err := a.ownServerDir()
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

func computerName() string {
	if name, err := os.Hostname(); err == nil && name != "" {
		return name
	}
	return "This computer"
}

// ensureServer makes sure there is a server to speak to, starting ZeitBoard's
// own when there is none.
func (a *App) ensureServer() error {
	cfg, _, err := a.requireBackendSync()
	if err == nil || !errors.Is(err, errBackendSyncOff) {
		return err
	}
	if a.appOnly(cfg) {
		return errAppOnly
	}
	return a.changeServer(func(ctx context.Context) (backendSyncConfig, string, error) {
		return a.joinOwnServer(ctx, computerName())
	})
}

func (a *App) joinOwnServer(ctx context.Context, name string) (backendSyncConfig, string, error) {
	server, err := a.ownServer()
	if err != nil {
		return backendSyncConfig{}, "", err
	}
	made, err := server.Connect(ctx, name)
	if err != nil {
		return backendSyncConfig{}, "", errors.New("This computer could not be connected to its own server. Restart ZeitBoard and try again.")
	}
	return connectionConfig(made, true), made.Token, nil
}

func connectionConfig(made pairing.Connection, here bool) backendSyncConfig {
	return backendSyncConfig{
		Enabled: true, Here: here, BackendURL: made.URL, DeviceID: made.DeviceID,
		ServerID: made.ServerID, ServerName: made.ServerName, ServerCertificate: made.Certificate,
	}
}

// changeServer replaces the connection by the one that join makes. Until that
// one is kept, the earlier one stands.
func (a *App) changeServer(join func(context.Context) (backendSyncConfig, string, error)) error {
	a.cancelBackendRun()
	a.backendSyncMu.Lock()
	defer a.wakeDesktopBackground()
	defer a.backendSyncMu.Unlock()
	if a.closing.Load() {
		return errors.New("ZeitBoard is closing. Open it again to change this.")
	}
	store, err := a.requireStore()
	if err != nil {
		return err
	}
	ctx := a.applicationContext()
	earlier, _, err := store.LoadSyncConnection(ctx)
	if err != nil {
		return errors.New("The connection to your server could not be read.")
	}
	cfg, token, err := join(ctx)
	if err != nil {
		return err
	}
	cfg.Runs = earlier.Runs
	a.backendConfigMu.Lock()
	defer a.backendConfigMu.Unlock()
	if err := store.SaveSyncEnrollment(ctx, cfg, token); err != nil {
		return errors.New("The new connection could not be saved. The earlier one is unchanged.")
	}
	a.backendOutage.clear()
	return nil
}

// mendConnection puts right what a failed sync can put right by itself, and
// says whether trying again is worth it. The caller holds backendSyncMu.
func (a *App) mendConnection(ctx context.Context, cfg backendSyncConfig, failure error) bool {
	store, err := a.requireStore()
	if err != nil {
		return false
	}
	var refused backendHTTPError
	switch {
	case cfg.Here && errors.As(failure, &refused) && refused.StatusCode == http.StatusUnauthorized:
		// Its folder was made anew, for instance after a restored backup.
		made, token, err := a.joinOwnServer(ctx, computerName())
		if err != nil {
			return false
		}
		a.backendConfigMu.Lock()
		defer a.backendConfigMu.Unlock()
		return store.SaveSyncEnrollment(ctx, made, token) == nil
	case !cfg.Here && errors.Is(failure, errBackendUnreachable) && cfg.ServerID != "":
		// The router may have given the server another address. Away from home
		// there is nothing to find, so it is looked for only now and then.
		now := a.currentTime()
		if now.Sub(a.lookedForServer) < lookForServerEvery {
			return false
		}
		a.lookedForServer = now
		moved, err := findServerAgain(ctx, pairing.Connection{ServerID: cfg.ServerID, Certificate: cfg.ServerCertificate})
		if err != nil || moved == cfg.BackendURL {
			return false
		}
		cfg.BackendURL = moved
		a.backendConfigMu.Lock()
		defer a.backendConfigMu.Unlock()
		return a.saveBackendSyncConfig(cfg) == nil
	}
	return false
}

const lookForServerEvery = 10 * time.Minute

// findServerAgain asks the network; tests answer for it.
var findServerAgain = func(ctx context.Context, joined pairing.Connection) (string, error) { return joined.Refind(ctx) }
