package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func fileSleeps(count int, first time.Time) []SleepObservationRecord {
	var sleeps []SleepObservationRecord
	for i := range count {
		start := first.Add(time.Duration(i) * 25 * time.Hour)
		sleep := testSleepObservation("", start, start.Add(8*time.Hour))
		sleep.Provenance.AcquisitionMethod = ProvenanceAcquisitionFileImport
		sleep.Provenance.EvidenceStatus = ProvenanceEvidenceDirectlyObserved
		sleep.Provenance.SourceRecordID = "file-" + start.Format("20060102")
		sleeps = append(sleeps, sleep)
	}
	return sleeps
}

func TestAFilesSleepComesInAndGoesAsAWhole(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "sleep.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	first := time.Date(2026, 3, 1, 4, 0, 0, 0, time.UTC)
	own := testSleepObservation("obs_own", first.Add(-24*time.Hour), first.Add(-16*time.Hour))
	if err := store.AppendSleepObservation(ctx, own); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	brought, err := store.BringInSleep(ctx, "takeout-20261223-001.zip", fileSleeps(3, first), at)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.BringInSleep(ctx, "sleep-log.csv", fileSleeps(2, first.Add(30*24*time.Hour)), at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	imports, err := store.SleepImports(ctx)
	if err != nil || len(imports) != 2 || imports[0].FileName != "sleep-log.csv" || imports[1].ID != brought.ID || imports[1].Sleeps != 3 || !imports[1].ImportedAt.Equal(at) {
		t.Fatalf("imports = %+v, %v", imports, err)
	}

	// The owner corrects one night, and the server has had them all.
	nights, err := store.ListSleepObservations(ctx)
	if err != nil || len(nights) != 6 {
		t.Fatalf("%d nights, %v", len(nights), err)
	}
	var fromFile SleepObservationRecord
	for _, night := range nights {
		if night.Provenance.SourceRecordID == "file-20260301" {
			fromFile = night
		}
	}
	later := fromFile.StartAt.Add(20 * time.Minute)
	if err := store.AppendSleepCorrection(ctx, SleepCorrectionRecord{
		CorrectionID: "cor_file", TargetObservationID: fromFile.ObservationID, CreatedAt: at.Add(time.Hour),
		Reason: CorrectionReasonUserEdit, Changes: SleepCorrectionChanges{StartAt: &later},
	}); err != nil {
		t.Fatal(err)
	}

	undone, err := store.UndoSleepImport(ctx, brought.ID)
	if err != nil || undone != 3 {
		t.Fatalf("undone %d, %v", undone, err)
	}
	if nights, err = store.ListSleepObservations(ctx); err != nil || len(nights) != 3 {
		t.Fatalf("%d nights are left, %v", len(nights), err)
	}
	erased, err := store.PendingSyncErasures(ctx)
	if err != nil || len(erased) != 4 {
		t.Fatalf("to erase elsewhere: %v, %v", erased, err)
	}
	if _, err := store.UndoSleepImport(ctx, brought.ID); !errors.Is(err, ErrSleepImportMissing) {
		t.Fatalf("undone twice: %v", err)
	}
	if imports, err = store.SleepImports(ctx); err != nil || len(imports) != 1 {
		t.Fatalf("imports = %+v, %v", imports, err)
	}

	// The same file can come in again.
	if again, err := store.BringInSleep(ctx, "takeout-20261223-001.zip", fileSleeps(3, first), at); err != nil || again.Sleeps != 3 {
		t.Fatalf("again = %+v, %v", again, err)
	}
}

func TestAFilesNameGoesWithTheLastOfItsNights(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "sleep.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	named := func() (count int) {
		if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM local_sleep_imports`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	if _, err := store.BringInSleep(ctx, "private name.csv", fileSleeps(2, time.Date(2026, 3, 1, 4, 0, 0, 0, time.UTC)), time.Now()); err != nil {
		t.Fatal(err)
	}
	nights, err := store.ListSleepObservations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteSleepObservation(ctx, nights[0].ObservationID); err != nil || named() != 1 {
		t.Fatalf("%d names after one night, %v", named(), err)
	}
	if err := store.DeleteAllSleepData(ctx); err != nil || named() != 0 {
		t.Fatalf("%d names after all of them, %v", named(), err)
	}
}

func TestAFileWithOneWrongNightBringsInNone(t *testing.T) {
	ctx := context.Background()
	store, err := Open(filepath.Join(t.TempDir(), "sleep.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	sleeps := fileSleeps(2, time.Date(2026, 3, 1, 4, 0, 0, 0, time.UTC))
	sleeps[1].EndAt = sleeps[1].StartAt
	if _, err := store.BringInSleep(ctx, "log.csv", sleeps, time.Now()); err == nil {
		t.Fatal("a night of no length came in")
	}
	if _, err := store.BringInSleep(ctx, "log.csv", nil, time.Now()); err == nil {
		t.Fatal("a file with nothing new came in")
	}
	if nights, err := store.ListSleepObservations(ctx); err != nil || len(nights) != 0 {
		t.Fatalf("%d nights, %v", len(nights), err)
	}
	if imports, err := store.SleepImports(ctx); err != nil || len(imports) != 0 {
		t.Fatalf("imports = %+v, %v", imports, err)
	}
}
