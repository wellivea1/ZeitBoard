package service

import (
	"os"
	"path/filepath"
	"testing"

	"non24.app/server/internal/config"
	"non24.app/server/internal/provider"
)

func TestTheFilesMadeAreAllAServerNeeds(t *testing.T) {
	root := t.TempDir()
	if err := makeFiles(root); err != nil {
		t.Fatal(err)
	}
	made, err := config.Load(filepath.Join(root, configName))
	if err != nil {
		t.Fatal(err)
	}
	if len(made.DataKey) != 32 || made.DataDir != filepath.Join(root, dataName) || made.ListenAddress != ":47115" ||
		made.Assistant.Provider != string(provider.ChatGPT) || made.Portal.Enabled {
		t.Fatalf("made %+v", made)
	}
	// Set up again, it keeps the key the records are locked with, and what its
	// owner changed.
	changed := []byte(`{"dataDir":"data","dataKeyFile":"secrets/data-key.txt","listenAddress":"127.0.0.1:9000"}`)
	if err := os.WriteFile(filepath.Join(root, configName), changed, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := makeFiles(root); err != nil {
		t.Fatal(err)
	}
	again, err := config.Load(filepath.Join(root, configName))
	if err != nil || string(again.DataKey) != string(made.DataKey) || again.ListenAddress != "127.0.0.1:9000" {
		t.Fatalf("again %+v, %v", again, err)
	}
}
