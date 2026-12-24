package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"non24.app/core/storage/format"
	syncmodel "non24.app/server/internal/sync"
)

func openAt(t *testing.T, path string) *Store {
	t.Helper()
	store, err := Open(path, bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func closed(t *testing.T, store *Store) {
	t.Helper()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
}

func copiesBeside(t *testing.T, path string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(format.CopiesDir(filepath.Dir(path)), "*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// The server's records are as anyone's own copy: saved before a new version
// changes how they are kept, and in no copy once they are deleted for good.
func TestTheServersRecordsAreCopiedBeforeTheirFormatChanges(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "zeitboardd.db")
	store := openAt(t, path)
	const device = "dev_synthetic"
	if err := store.AddDevice(ctx, NewDevice{ID: device, Label: "Synthetic phone", TokenHash: bytes.Repeat([]byte{1}, 32)}, time.Now()); err != nil {
		t.Fatal(err)
	}
	record := syncmodel.PushRecord{RecordID: "obs_synthetic", Kind: syncmodel.KindObservation, CreatedAt: time.Now().UTC(), Payload: []byte(`{}`)}
	if _, accepted, err := store.Append(ctx, device, []syncmodel.PushRecord{record}); err != nil || accepted != 1 {
		t.Fatalf("%d records were taken, %v", accepted, err)
	}
	if found := copiesBeside(t, path); len(found) != 0 {
		t.Fatalf("a new database was copied: %v", found)
	}
	if _, err := store.db.Exec(`PRAGMA user_version = 0`); err != nil {
		t.Fatal(err)
	}
	closed(t, store)

	store = openAt(t, path)
	if found := copiesBeside(t, path); len(found) != 1 {
		t.Fatalf("copies: %v", found)
	}
	closed(t, store)
	store = openAt(t, path)
	if found := copiesBeside(t, path); len(found) != 1 {
		t.Fatalf("opened again, there are %v", found)
	}
	if _, _, _, err := store.EraseSyncRecords(ctx, device, []string{"obs_synthetic"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if left := copiesBeside(t, path); len(left) != 0 {
		t.Fatalf("a deleted night is still in %v", left)
	}

	if _, err := store.db.Exec(`PRAGMA user_version = 99`); err != nil {
		t.Fatal(err)
	}
	closed(t, store)
	if _, err := Open(path, bytes.Repeat([]byte{7}, 32)); !errors.Is(err, format.ErrNewer) {
		t.Fatalf("opened a newer server's records: %v", err)
	}
}

func TestTheServersDatabaseIsOpenToNobodyElse(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there the folder's rights hold, which the setup file gives")
	}
	path := filepath.Join(t.TempDir(), "zeitboardd.db")
	if err := os.WriteFile(path, nil, 0o644); err != nil { //nolint:gosec // As an earlier version made it.
		t.Fatal(err)
	}
	defer closed(t, openAt(t, path))
	for _, name := range []string{path, path + "-wal", path + "-shm"} {
		if info, err := os.Stat(name); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v, %v", filepath.Base(name), info.Mode(), err)
		}
	}
}
