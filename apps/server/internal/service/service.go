// Package service sets a server up on a computer that only serves, so that it
// runs whenever the computer does, and takes it away again (ADR-0093): a Windows
// service, or a unit of systemd. Both run as an account of their own that can
// reach the server's folder and nothing else of anyone's.
package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	serverconfig "non24.app/server/internal/config"
	"non24.app/server/internal/provider"
)

// What setting up can end with, as sentences for the person.
var (
	ErrNotAdministrator = errors.New(notAdministrator)
	ErrUnsupported      = errors.New("On this system the server cannot be set up to start by itself. docs/self-hosting.md says how to run it.")
	ErrForeignFolder    = errors.New("Another program or person made the folder for the server's records. Rename or delete it, then set the server up again.")
	ErrNotSetUp         = errors.New("There is no ZeitBoard server on this computer.")
)

const (
	configName = "config.json"
	dataName   = "data"
	keyName    = "secrets/data-key.txt"
)

// Root is where a server that was set up keeps everything.
func Root() string { return root() }

// ConfigPath is the configuration of a server that was set up here, or "" when
// none was.
func ConfigPath() string {
	path := filepath.Join(root(), configName)
	// Without the rights to look, it still has to be tried.
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	return path
}

// Setup makes the server's folder and keys if there are none, has the system run
// it from now on, and starts it. Again, it updates the one that is there.
func Setup(ctx context.Context) error { return setup(ctx) }

// Remove stops the server and takes away what Setup gave the system. The records
// stay unless they are to go too.
func Remove(ctx context.Context, records bool) error { return remove(ctx, records) }

// ActAsServer gives up an administrator's rights for those of the server, to work
// on its records beside it: files made on the way are then the server's own.
// Windows gives what is made in the folder to the server by itself.
func ActAsServer() error { return actAsServer() }

// makeFiles writes what a server needs to start, and leaves what is there.
func makeFiles(root string) error {
	for _, folder := range []string{dataName, filepath.Dir(keyName), "logs"} {
		if err := os.MkdirAll(filepath.Join(root, folder), 0o700); err != nil {
			return err
		}
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	if err := writeOnce(filepath.Join(root, keyName), []byte(base64.StdEncoding.EncodeToString(key)+"\n")); err != nil {
		return err
	}
	config, err := json.MarshalIndent(map[string]any{
		"dataDir": dataName, "dataKeyFile": keyName,
		// Signing in to ChatGPT is offered, and off until someone does.
		"assistant": map[string]string{"provider": string(provider.ChatGPT)},
	}, "", "  ")
	if err != nil {
		return err
	}
	return writeOnce(filepath.Join(root, configName), append(config, '\n'))
}

// usable says whether the server can start with the configuration in its folder,
// which may be of an earlier version, or changed by hand.
func usable(root string) error {
	if _, err := serverconfig.Load(filepath.Join(root, configName)); err != nil {
		return fmt.Errorf("The server cannot use the configuration in %s: %w. docs/self-hosting.md says what may be in it.", root, err)
	}
	return nil
}

func writeOnce(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func failed(what string, err error) error {
	return fmt.Errorf("%s: %w", what, err)
}
