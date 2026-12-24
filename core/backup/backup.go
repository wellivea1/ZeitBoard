// Package backup keeps ZeitBoard's records in one file that a password opens,
// and reads them back (ADR-0092).
//
// The format is made of open ones, so that another program can read it: an age
// file (age-encryption.org/v1) with a password, and in it a ZIP. "age -d" gives
// the ZIP; docs/backup-format.md says what is in that.
package backup

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"filippo.io/age"
)

// Extension is how a backup's name ends.
const Extension = ".zeitboard"

const (
	formatName    = "zeitboard-backup"
	formatVersion = 1
	aboutName     = "about.json"

	maxAboutBytes = 64 << 10
	maxFileBytes  = 16 << 30
	maxFiles      = 64

	// MinimumPassword is short enough to remember. The file is slow to try
	// passwords on, but whoever has it can try for years.
	MinimumPassword = 8
)

// What opening a backup can end with, as sentences for the person.
var (
	ErrNotABackup    = errors.New("This is not a ZeitBoard backup.")
	ErrWrongPassword = errors.New("That password does not open this backup.")
	ErrDamaged       = errors.New("This backup is damaged, and cannot be used. Try another copy of it.")
	ErrNewer         = errors.New("This backup was made by a newer ZeitBoard. Install the newest version to use it.")
	ErrShortPassword = fmt.Errorf("Choose a password of at least %d characters.", MinimumPassword)
)

// About says what a backup is and when it was made.
type About struct {
	Format        string    `json:"format"`
	FormatVersion int       `json:"format_version"`
	MadeAt        time.Time `json:"made_at"`
	// MadeBy is the version of ZeitBoard that made it.
	MadeBy string `json:"made_by"`
}

// File is one file to keep: its name in the backup, and where it is now.
type File struct {
	Name, Path string
}

// Write keeps files under a password.
func Write(out io.Writer, password string, madeAt time.Time, madeBy string, files []File) error {
	if len([]rune(password)) < MinimumPassword {
		return ErrShortPassword
	}
	recipient, err := age.NewScryptRecipient(password)
	if err != nil {
		return err
	}
	sealed, err := age.Encrypt(out, recipient)
	if err != nil {
		return err
	}
	archive := zip.NewWriter(sealed)
	about, err := json.MarshalIndent(About{Format: formatName, FormatVersion: formatVersion, MadeAt: madeAt.UTC(), MadeBy: madeBy}, "", "  ")
	if err != nil {
		return err
	}
	entry, err := archive.CreateHeader(&zip.FileHeader{Name: aboutName, Method: zip.Deflate, Modified: madeAt.UTC()})
	if err != nil {
		return err
	}
	if _, err := entry.Write(append(about, '\n')); err != nil {
		return err
	}
	for _, file := range files {
		if err := add(archive, file, madeAt); err != nil {
			return err
		}
	}
	if err := archive.Close(); err != nil {
		return err
	}
	return sealed.Close()
}

func add(archive *zip.Writer, file File, madeAt time.Time) error {
	from, err := os.Open(file.Path)
	if err != nil {
		return err
	}
	defer from.Close()
	entry, err := archive.CreateHeader(&zip.FileHeader{Name: file.Name, Method: zip.Deflate, Modified: madeAt.UTC()})
	if err != nil {
		return err
	}
	_, err = io.Copy(entry, from)
	return err
}

// Backup is one that its password has opened.
type Backup struct {
	About About
	files map[string]*zip.File
}

// Open reads what a backup is. Nothing in it is trusted to say where it goes:
// files come out one at a time, by names the caller knows.
func Open(from io.ReaderAt, size int64, password string) (*Backup, error) {
	identity, err := age.NewScryptIdentity(password)
	if err != nil {
		return nil, ErrWrongPassword
	}
	plain, plainSize, err := age.DecryptReaderAt(from, size, identity)
	var wrong *age.NoIdentityMatchError
	switch {
	case errors.As(err, &wrong):
		return nil, ErrWrongPassword
	case err != nil:
		return nil, ErrNotABackup
	}
	archive, err := zip.NewReader(plain, plainSize)
	if err != nil {
		return nil, ErrDamaged
	}
	if len(archive.File) > maxFiles {
		return nil, ErrNotABackup
	}
	opened := &Backup{files: map[string]*zip.File{}}
	for _, file := range archive.File {
		opened.files[file.Name] = file
	}
	if err := opened.readAbout(); err != nil {
		return nil, err
	}
	return opened, nil
}

func (b *Backup) readAbout() error {
	file, found := b.files[aboutName]
	if !found {
		return ErrNotABackup
	}
	entry, err := file.Open()
	if err != nil {
		return ErrDamaged
	}
	defer entry.Close()
	if err := json.NewDecoder(io.LimitReader(entry, maxAboutBytes)).Decode(&b.About); err != nil || b.About.Format != formatName {
		return ErrNotABackup
	}
	if b.About.FormatVersion > formatVersion {
		return ErrNewer
	}
	return nil
}

// Has says whether a file is in the backup.
func (b *Backup) Has(name string) bool {
	_, found := b.files[name]
	return found
}

// Extract writes one file out, to a path that must not exist yet.
func (b *Backup) Extract(name, to string) error {
	file, found := b.files[name]
	if !found {
		return ErrDamaged
	}
	entry, err := file.Open()
	if err != nil {
		return ErrDamaged
	}
	defer entry.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	read := &marked{from: io.LimitReader(entry, maxFileBytes+1)}
	written, err := io.Copy(out, read)
	if closed := out.Close(); err == nil {
		err = closed
	}
	switch {
	case read.failed || written > maxFileBytes:
		return ErrDamaged
	default:
		return err
	}
}

// marked tells a backup that cannot be read from a disk that is full.
type marked struct {
	from   io.Reader
	failed bool
}

func (m *marked) Read(into []byte) (int, error) {
	n, err := m.from.Read(into)
	m.failed = m.failed || err != nil && !errors.Is(err, io.EOF)
	return n, err
}

// FileName is what a backup made on a day is called.
func FileName(madeAt time.Time) string {
	return "ZeitBoard " + madeAt.Format(time.DateOnly) + Extension
}

// IsOne says whether a file is named like a backup.
func IsOne(name string) bool { return strings.HasSuffix(strings.ToLower(name), Extension) }
