package backup

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
)

const password = "a password for a test"

var madeAt = time.Date(2026, 12, 23, 22, 10, 0, 0, time.UTC)

func made(t *testing.T, contents map[string]string) []byte {
	t.Helper()
	dir := t.TempDir()
	var files []File
	for name, text := range contents {
		path := filepath.Join(dir, strings.ReplaceAll(name, "/", "-"))
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, File{Name: name, Path: path})
	}
	var out bytes.Buffer
	if err := Write(&out, password, madeAt, "0.1.0", files); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func open(data []byte, password string) (*Backup, error) {
	return Open(bytes.NewReader(data), int64(len(data)), password)
}

func TestABackupComesBackAsItWas(t *testing.T) {
	records := strings.Repeat("nights ", 50_000)
	data := made(t, map[string]string{"zeitboard.db": records, "settings/clock.json": `{"clock":"24"}`})
	if bytes.Contains(data, []byte("nights")) || bytes.Contains(data, []byte("clock.json")) {
		t.Fatal("the backup can be read without its password")
	}
	backup, err := open(data, password)
	if err != nil {
		t.Fatal(err)
	}
	if !backup.About.MadeAt.Equal(madeAt) || backup.About.MadeBy != "0.1.0" || !backup.Has("settings/clock.json") || backup.Has("../clock.json") {
		t.Fatalf("read as %+v", backup)
	}
	to := filepath.Join(t.TempDir(), "zeitboard.db")
	if err := backup.Extract("zeitboard.db", to); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(to); err != nil || string(got) != records {
		t.Fatalf("%d bytes came back, %v", len(got), err)
	}
	if err := backup.Extract("zeitboard.db", to); err == nil {
		t.Fatal("a file that was there was written over")
	}
}

func TestSaysWhyABackupDoesNotOpen(t *testing.T) {
	data := made(t, map[string]string{"zeitboard.db": strings.Repeat("nights ", 50_000)})
	if _, err := open(data, "another password"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("another password: %v", err)
	}
	if _, err := open(data, ""); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("no password: %v", err)
	}
	if _, err := open([]byte("PK\x03\x04 some other file"), password); !errors.Is(err, ErrNotABackup) {
		t.Fatalf("another file: %v", err)
	}
	if _, err := open(data[:len(data)-200], password); err == nil {
		t.Fatal("half a backup opened")
	}
	// One byte in the middle of the records, which only reading them finds.
	damaged := bytes.Clone(data)
	damaged[len(damaged)/2] ^= 1
	if backup, err := open(damaged, password); err == nil {
		if err := backup.Extract("zeitboard.db", filepath.Join(t.TempDir(), "x")); !errors.Is(err, ErrDamaged) {
			t.Fatalf("a changed byte: %v", err)
		}
	}
	if err := Write(io.Discard, "short", madeAt, "0.1.0", nil); !errors.Is(err, ErrShortPassword) {
		t.Fatalf("a short password: %v", err)
	}
}

func TestABackupOfANewerFormatIsNotTouched(t *testing.T) {
	for about, want := range map[string]error{
		`{"format":"zeitboard-backup","format_version":2}`: ErrNewer,
		`{"format":"another","format_version":1}`:          ErrNotABackup,
		`not json`: ErrNotABackup,
	} {
		var out bytes.Buffer
		recipient, err := age.NewScryptRecipient(password)
		if err != nil {
			t.Fatal(err)
		}
		recipient.SetWorkFactor(10)
		sealed, err := age.Encrypt(&out, recipient)
		if err != nil {
			t.Fatal(err)
		}
		archive := zip.NewWriter(sealed)
		entry, err := archive.Create(aboutName)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = entry.Write([]byte(about))
		if err := errors.Join(archive.Close(), sealed.Close()); err != nil {
			t.Fatal(err)
		}
		if _, err := open(out.Bytes(), password); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", about, err, want)
		}
	}
}

func TestABackupIsNamedByItsDay(t *testing.T) {
	if name := FileName(madeAt); name != "ZeitBoard 2026-12-23.zeitboard" || !IsOne(name) || IsOne("nights.zip") {
		t.Fatalf("named %q", name)
	}
}
