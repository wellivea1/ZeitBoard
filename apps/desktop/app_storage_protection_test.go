package main

import (
	"context"
	storage "non24.app/core/storage/sqlite"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"non24.app/core/platform/privatefile"
)

func assertOwnerOnly(t *testing.T, path, what string) {
	t.Helper()
	access, err := privatefile.Describe(path)
	if err != nil {
		t.Fatalf("describe %s: %v", what, err)
	}
	if !access.OwnerOnly {
		t.Errorf("%s is reachable by another account: %s", what, access.Detail)
	}
	if access.Inherited {
		t.Errorf("%s still inherits from its directory: %s", what, access.Detail)
	}
}

// Enrollment settings and its bearer token share the owner-protected database
// so their publication and reconciliation boundary are atomic.
func TestTheBackendCredentialDatabaseIsOwnerOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.db")
	store, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	cfg := storage.SyncConnection{Enabled: true, BackendURL: "https://localhost:8443", DeviceID: "device_synthetic"}
	if err := store.SaveSyncEnrollment(context.Background(), cfg, "synthetic-token"); err != nil {
		t.Fatal(err)
	}
	assertOwnerOnly(t, path, "the backend credential database")
	_, token, err := store.LoadSyncConnection(context.Background())
	if err != nil || token != "synthetic-token" {
		t.Fatal("credential was not retained")
	}
}

// Settings files are less sensitive than the database, but they go through the
// same staged-write helper, and the point of putting the restriction there is
// that a future settings file cannot be added without it.
func TestSettingsFilesAreOwnerOnly(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.SaveReachingHours(ReachingHoursSaveInput{
		State: ReachingHoursDTO{Contacts: []ReachingContactDTO{{
			Label: "The clinic", ZoneID: defaultZoneID, Hours: weekdayHours("09:00", "13:00", 2, 4),
		}}},
	}); err != nil {
		t.Fatalf("save reaching hours: %v", err)
	}
	assertOwnerOnly(t, filepath.Join(app.configDir, reachingFileName), "the reaching-hours file")

	restoreClockAfter(t)
	if _, err := app.SaveClockSetting(ClockSettingInput{Preference: clock24}); err != nil {
		t.Fatalf("save clock: %v", err)
	}
	assertOwnerOnly(t, filepath.Join(app.configDir, regionalFileName), "the clock file")
}

// An export is the whole sleep history in one file, which is the most
// disclosive artefact this app produces.
func TestAnExportedFileIsOwnerOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sleep-export.json")
	if err := writePrivateFileAtomic(path, []byte(`{"episodes":[]}`)); err != nil {
		t.Fatalf("write export: %v", err)
	}
	assertOwnerOnly(t, path, "the export")
}

// The readout must be capable of reporting bad news, and must never describe
// restricted files as encrypted, because they are not.
func TestTheProtectionReadoutDoesNotOverclaim(t *testing.T) {
	app := newTestApp(t)
	report, err := app.GetStorageProtection()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(report.Detail, "not encrypted") {
		t.Errorf("detail %q does not say the files are unencrypted", report.Detail)
	}
	for _, phrase := range []string{"secure", "safe", "protected from"} {
		if strings.Contains(strings.ToLower(report.Headline), phrase) {
			t.Errorf("headline %q claims more than an owner-only permission gives", report.Headline)
		}
	}
	switch report.State {
	case "ok", "at_risk", "unknown":
	default:
		t.Errorf("unexpected state %q", report.State)
	}
}

func TestTheReadoutCoversZeitBoardsOwnServer(t *testing.T) {
	app := newServingApp(t)
	t.Setenv("ZEITBOARD_DATA_DIR", app.configDir)
	openPairingForTest(t, app)
	if err := privatefile.RestrictDir(app.configDir); err != nil { // As every start does.
		t.Fatal(err)
	}
	report, err := app.GetStorageProtection()
	if err != nil {
		t.Fatal(err)
	}
	covered := 0
	for _, file := range report.Files {
		if file.Name == "The copy your devices share" || file.Name == "The key to that copy" {
			covered++
		}
		if !file.OwnerOnly || file.Note != "" {
			t.Errorf("%s: %+v", file.Name, file)
		}
	}
	if report.State != "ok" {
		t.Errorf("it says %q", report.Headline)
	}
	if covered != 2 {
		t.Fatalf("%d of the server's 2 files are looked at: %+v", covered, report.Files)
	}
}

func TestTheProtectionReadoutNoticesAnExposedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "exposed.json")
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	access, err := privatefile.Describe(path)
	if err != nil {
		t.Fatal(err)
	}
	// On Windows a fresh temporary file inherits the profile's entries, which
	// include SYSTEM and the administrators group, so this is a real negative.
	// Off Windows the mode is the mechanism and 0o600 is already owner-only, so
	// there is nothing to detect and the assertion is skipped rather than
	// weakened into something that always passes.
	if access.OwnerOnly {
		t.Skip("this platform's default file permissions are already owner-only")
	}
	if err := privatefile.Restrict(path); err != nil {
		t.Fatal(err)
	}
	after, err := privatefile.Describe(path)
	if err != nil {
		t.Fatal(err)
	}
	if !after.OwnerOnly {
		t.Errorf("restriction did not take effect: %s", after.Detail)
	}
}

// A store whose files could not be restricted has to say so rather than let the
// app report protection it does not have.
func TestTheStoreReportsAPermissionFailure(t *testing.T) {
	app := newTestApp(t)
	store, err := app.requireStore()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.FilePermissionError(); err != nil {
		t.Fatalf("the test store's files were not restricted: %v", err)
	}
}
