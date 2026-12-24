package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"non24.app/core/backup"
	storage "non24.app/core/storage/sqlite"
	"non24.app/core/version"
	"non24.app/desktop/internal/shell"
)

// A backup in one file, and putting one back (ADR-0092). It holds the records
// and the choices, and nothing that belongs to this computer alone: no sign-in,
// no connected device, and not whether Windows encrypts the files here.
//
// Putting one back does not touch what is in use. It is unpacked beside it,
// opened to be sure that it can be, and takes its place when ZeitBoard starts
// again. What was here before stays for two weeks.

const (
	backupRecords  = "zeitboard.db"
	backupSettings = "settings/"

	restoreFolder = "restoring"
	restorePlan   = "plan"

	backupDropTarget = "backup-drop"
	backupDropped    = "zeitboard:backup"
)

var (
	saveBackupDialog = shell.SaveFileDialog
	openBackupDialog = shell.OpenFileDialog
	backupFilter     = shell.FileFilter{DisplayName: "ZeitBoard backups (*" + backup.Extension + ")", Pattern: "*" + backup.Extension}
)

type BackupInput struct {
	Password string `json:"password"`
}

type SavedBackupDTO struct {
	Canceled bool   `json:"canceled"`
	FileName string `json:"fileName"`
	Size     string `json:"size"`
}

// BackupFileDTO is a backup someone chose or dropped, still closed.
type BackupFileDTO struct {
	Canceled bool   `json:"canceled"`
	Token    string `json:"token"`
	FileName string `json:"fileName"`
	Problem  string `json:"problem"`
}

type RestoreInput struct {
	Token    string `json:"token"`
	Password string `json:"password"`
	// Replace says that what is recorded here may go.
	Replace bool `json:"replace"`
}

// RestoreDTO is what a backup holds. When it is ready, ZeitBoard starts again
// with it; when it is not, there are records here that it would replace.
type RestoreDTO struct {
	Ready     bool   `json:"ready"`
	MadeLabel string `json:"madeLabel"`
	Nights    int    `json:"nights"`
	Here      int    `json:"here"`
}

type chosenBackup struct {
	token, path string
}

// SaveBackup writes everything to a file its password opens.
func (a *App) SaveBackup(input BackupInput) (SavedBackupDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return SavedBackupDTO{}, err
	}
	if len([]rune(input.Password)) < backup.MinimumPassword {
		return SavedBackupDTO{}, backup.ErrShortPassword
	}
	now := a.currentTime()
	ctx := a.applicationContext()
	path, err := saveBackupDialog(ctx, shell.SaveDialogOptions{
		Title: "Save a backup", DefaultFilename: backup.FileName(now), Filters: []shell.FileFilter{backupFilter},
	})
	if err != nil {
		return SavedBackupDTO{}, fmt.Errorf("choose where to save a backup: %w", err)
	}
	if path == "" {
		return SavedBackupDTO{Canceled: true}, nil
	}
	if !backup.IsOne(path) {
		path += backup.Extension
	}
	if err := a.writeBackup(ctx, store, path, input.Password, now); err != nil {
		return SavedBackupDTO{}, errors.New("The backup could not be saved there. Try another folder.")
	}
	info, err := os.Stat(path)
	if err != nil {
		return SavedBackupDTO{}, errors.New("The backup could not be read back. Save it again.")
	}
	return SavedBackupDTO{FileName: filepath.Base(path), Size: sizeLabel(info.Size())}, nil
}

func (a *App) writeBackup(ctx context.Context, store *storage.Store, path, password string, now time.Time) error {
	if a.configDir == "" {
		return errors.New("no data folder")
	}
	// The copy lies in the data folder, which only its owner can read.
	if err := ensurePrivateDir(a.configDir); err != nil {
		return err
	}
	work, err := os.MkdirTemp(a.configDir, "backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	records := filepath.Join(work, backupRecords)
	if err := store.CopyForBackup(ctx, records); err != nil {
		return err
	}
	files := []backup.File{{Name: backupRecords, Path: records}}
	for _, file := range settingsFiles {
		if at := filepath.Join(a.configDir, file.FileName); !file.ThisComputer && fileExists(at) {
			files = append(files, backup.File{Name: backupSettings + file.FileName, Path: at})
		}
	}
	return writePrivateStreamAtomic(path, func(out io.Writer) error {
		return backup.Write(out, password, now, version.Number, files)
	})
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func sizeLabel(bytes int64) string {
	if bytes < 1<<20 {
		return fmt.Sprintf("%d KB", max(1, bytes>>10))
	}
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1<<20))
}

// ChooseBackup asks for a backup. Nothing is read before its password is given.
func (a *App) ChooseBackup() (BackupFileDTO, error) {
	path, err := openBackupDialog(a.applicationContext(), shell.OpenDialogOptions{Title: "Put back a backup", Filters: []shell.FileFilter{backupFilter}})
	if err != nil {
		return BackupFileDTO{}, fmt.Errorf("choose a backup: %w", err)
	}
	if path == "" {
		return BackupFileDTO{Canceled: true}, nil
	}
	return a.holdBackup(path), nil
}

func (a *App) backupsDropped(paths []string) {
	shell.Announce(a.applicationContext(), backupDropped, a.holdBackup(paths[0]))
}

func (a *App) holdBackup(path string) BackupFileDTO {
	a.backupMu.Lock()
	defer a.backupMu.Unlock()
	a.backupChosen = &chosenBackup{token: newLocalID("backup"), path: path}
	dto := BackupFileDTO{Token: a.backupChosen.token, FileName: filepath.Base(path)}
	if !backup.IsOne(path) || !fileExists(path) {
		a.backupChosen = nil
		dto.Token, dto.Problem = "", backup.ErrNotABackup.Error()
	}
	return dto
}

// RestoreBackup opens a backup and puts it back. ZeitBoard then starts again.
func (a *App) RestoreBackup(input RestoreInput) (RestoreDTO, error) {
	a.backupMu.Lock()
	defer a.backupMu.Unlock()
	if a.backupChosen == nil || a.backupChosen.token != input.Token {
		return RestoreDTO{}, errors.New("Choose the backup again.")
	}
	store, err := a.requireStore()
	if err != nil {
		return RestoreDTO{}, err
	}
	if a.configDir == "" {
		return RestoreDTO{}, errors.New("ZeitBoard could not find its data folder.")
	}
	opened, closeBackup, err := openBackupFile(a.backupChosen.path, input.Password)
	if err != nil {
		return RestoreDTO{}, err
	}
	defer closeBackup()
	here, err := principalNights(a.applicationContext(), store)
	if err != nil {
		return RestoreDTO{}, err
	}
	staged := filepath.Join(a.configDir, restoreFolder)
	nights, err := stageRestore(a.applicationContext(), opened, staged)
	if err != nil {
		_ = os.RemoveAll(staged)
		return RestoreDTO{}, err
	}
	result := RestoreDTO{MadeLabel: displayClock().Format(opened.About.MadeAt.Local(), "January 2, 2006"), Nights: nights, Here: here}
	if here > 0 && !input.Replace {
		return result, os.RemoveAll(staged)
	}
	if err := planRestore(staged, a.currentTime()); err != nil {
		_ = os.RemoveAll(staged)
		return RestoreDTO{}, errNoRoomToRestore
	}
	result.Ready, a.backupChosen = true, nil
	a.startAgain()
	return result, nil
}

var errNoRoomToRestore = errors.New("There is not enough room on this disk to put the backup back.")

func openBackupFile(path, password string) (*backup.Backup, func(), error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, errors.New("The backup could not be opened.")
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, errors.New("The backup could not be opened.")
	}
	opened, err := backup.Open(file, info.Size(), password)
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	return opened, func() { _ = file.Close() }, nil
}

// stageRestore unpacks a backup beside what is in use, and opens its records to
// be sure that this ZeitBoard can. It says how many nights they hold.
func stageRestore(ctx context.Context, opened *backup.Backup, staged string) (int, error) {
	if err := os.RemoveAll(staged); err != nil {
		return 0, errNoRoomToRestore
	}
	if err := ensurePrivateDir(staged); err != nil {
		return 0, errNoRoomToRestore
	}
	if err := extractBackup(opened, backupRecords, filepath.Join(staged, desktopDatabaseFile)); err != nil {
		return 0, err
	}
	for _, file := range settingsFiles {
		if name := backupSettings + file.FileName; !file.ThisComputer && opened.Has(name) {
			if err := extractBackup(opened, name, filepath.Join(staged, file.FileName)); err != nil {
				return 0, err
			}
		}
	}
	records, err := storage.Open(filepath.Join(staged, desktopDatabaseFile))
	if errors.Is(err, storage.ErrNewerRecords) {
		return 0, backup.ErrNewer
	}
	if err != nil {
		return 0, backup.ErrDamaged
	}
	nights, err := principalNights(ctx, records)
	if closed := records.Close(); err != nil || closed != nil {
		return 0, backup.ErrDamaged
	}
	return nights, os.RemoveAll(storage.CopiesDir(staged))
}

func extractBackup(opened *backup.Backup, name, to string) error {
	err := opened.Extract(name, to)
	if err != nil && !errors.Is(err, backup.ErrDamaged) {
		return errNoRoomToRestore
	}
	return err
}

func principalNights(ctx context.Context, store *storage.Store) (int, error) {
	sessions, err := store.EffectiveSleepSessions(ctx)
	if err != nil {
		return 0, err
	}
	nights := 0
	for _, session := range sessions {
		if session.IsPrincipalSleep() {
			nights++
		}
	}
	return nights, nil
}

// plannedRestore is what the next start has to do. It is written last, so
// without it nothing was ready; and it names every file the backup brings, so a
// start that finds one gone from there knows that it is in place already.
type plannedRestore struct {
	Brings []string `json:"brings"`
	Aside  string   `json:"aside"`
}

func planRestore(staged string, now time.Time) error {
	plan := plannedRestore{Aside: "before-restore-" + now.Format("2006-01-02-150405")}
	for _, name := range restoredFiles() {
		if fileExists(filepath.Join(staged, name)) {
			plan.Brings = append(plan.Brings, name)
		}
	}
	data, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	return writePrivateFileAtomic(filepath.Join(staged, restorePlan), data)
}

// restoredFiles are the files a backup takes the place of. The server inside
// this ZeitBoard keeps a copy of the old records, so it goes too, and the
// devices it knew join again.
func restoredFiles() []string {
	names := []string{desktopDatabaseFile, desktopDatabaseFile + "-wal", desktopDatabaseFile + "-shm", ownServerFolder}
	for _, file := range settingsFiles {
		if !file.ThisComputer {
			names = append(names, file.FileName, file.FileName+".bak")
		}
	}
	return names
}

// finishRestore puts an unpacked backup in place, before anything here is
// opened. It only moves files, so when it is cut short the next start goes on
// where it stopped.
func finishRestore(dir string) error {
	staged := filepath.Join(dir, restoreFolder)
	data, err := os.ReadFile(filepath.Join(staged, restorePlan))
	if errors.Is(err, fs.ErrNotExist) {
		return os.RemoveAll(staged) // It never finished unpacking, or there is none.
	}
	var plan plannedRestore
	if err != nil || json.Unmarshal(data, &plan) != nil || plan.Aside != filepath.Base(plan.Aside) {
		return errors.New("the plan for a restore cannot be read")
	}
	copies := storage.CopiesDir(dir)
	aside := filepath.Join(copies, plan.Aside)
	if err := errors.Join(ensurePrivateDir(copies), ensurePrivateDir(aside)); err != nil {
		return err
	}
	for _, name := range restoredFiles() {
		brought := filepath.Join(staged, name)
		if slices.Contains(plan.Brings, name) && !fileExists(brought) {
			continue
		}
		if err := moveIfThere(filepath.Join(dir, name), filepath.Join(aside, name)); err != nil {
			return err
		}
		if err := moveIfThere(brought, filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return os.RemoveAll(staged)
}

func moveIfThere(from, to string) error {
	if err := os.Rename(from, to); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
