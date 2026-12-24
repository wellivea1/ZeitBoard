package main

import (
	"errors"
	"fmt"
	"time"

	"non24.app/core/domain"
	"non24.app/core/recompute"
	"non24.app/core/sleepfile"
	storage "non24.app/core/storage/sqlite"
	"non24.app/desktop/internal/shell"
)

// Nights from files people already have. A file is read once, when it is chosen
// or dropped on the window, and held here while its owner looks at what was
// found; the window never sees the file or where it lies.

var openSleepFiles = shell.OpenFilesDialog

const (
	sleepFileDropTarget = "sleep-file-drop"
	sleepFileDropped    = "zeitboard:sleep-file"
	unreadShown         = 50
)

type SleepPlace struct {
	Zone    string `json:"zone"`
	From    string `json:"from"`
	Through string `json:"through"`
}

// SleepFileInput is how to read the file that was chosen. An empty choice takes
// ZeitBoard's guess.
type SleepFileInput struct {
	Token string `json:"token"`
	// Zone is where the nights were, for a file that does not say, and Places
	// the days spent elsewhere.
	Zone   string       `json:"zone"`
	Places []SleepPlace `json:"places"`
	Start  string       `json:"start"`
	End    string       `json:"end"`
	Dates  string       `json:"dates"`
	Day    string       `json:"day"`
}

// SleepFileDTO is what a file holds, before any of it is kept.
type SleepFileDTO struct {
	Token    string `json:"token"`
	Canceled bool   `json:"canceled"`
	FileName string `json:"fileName"`
	Layout   string `json:"layout"`
	// FirstLabel and LastLabel are the days of the first night and the last.
	FirstLabel string `json:"firstLabel"`
	LastLabel  string `json:"lastLabel"`
	Nights     int    `json:"nights"`
	Naps       int    `json:"naps"`
	Here       int    `json:"here"`
	New        int    `json:"new"`
	// NeedsZone says that the file leaves out the time zone.
	NeedsZone   bool             `json:"needsZone"`
	Zone        string           `json:"zone"`
	Table       *SleepTableDTO   `json:"table,omitempty"`
	Unread      []SleepUnreadDTO `json:"unread"`
	UnreadCount int              `json:"unreadCount"`
}

type SleepUnreadDTO struct {
	Where string `json:"where"`
	Why   string `json:"why"`
}

type SleepOptionDTO struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// SleepTableDTO is a table's first lines, how ZeitBoard reads them, and how else
// it could. A question with no options is not asked.
type SleepTableDTO struct {
	Lines  int                 `json:"lines"`
	Header []string            `json:"header"`
	First  []SleepTableLineDTO `json:"first"`
	Starts []SleepOptionDTO    `json:"starts"`
	Ends   []SleepOptionDTO    `json:"ends"`
	Dates  []SleepOptionDTO    `json:"dates"`
	Days   []SleepOptionDTO    `json:"days"`
	Start  string              `json:"start"`
	End    string              `json:"end"`
	Order  string              `json:"order"`
	Day    string              `json:"day"`
}

type SleepTableLineDTO struct {
	Cells  []string `json:"cells"`
	Reads  string   `json:"reads"`
	Unread bool     `json:"unread"`
}

// SleepImportDTO is a file whose nights are here.
type SleepImportDTO struct {
	ID       string `json:"id"`
	FileName string `json:"fileName"`
	AtLabel  string `json:"atLabel"`
	Sleeps   int    `json:"sleeps"`
}

type pendingSleepFile struct {
	token string
	file  sleepfile.File
}

// ChooseSleepFile asks for a file, and says what is in it.
func (a *App) ChooseSleepFile() (SleepFileDTO, error) {
	paths, err := openSleepFiles(a.applicationContext(), shell.OpenDialogOptions{
		Title: "Nights you already have",
		Filters: []shell.FileFilter{
			{DisplayName: "Exports and tables (*.zip;*.csv;*.json;*.tsv;*.txt)", Pattern: "*.zip;*.csv;*.json;*.tsv;*.txt"},
			{DisplayName: "All files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return SleepFileDTO{}, fmt.Errorf("choose sleep files: %w", err)
	}
	if len(paths) == 0 {
		return SleepFileDTO{Canceled: true, Unread: []SleepUnreadDTO{}}, nil
	}
	return a.openSleepFile(paths)
}

// SleepFileDropDTO is what the window hears when files were dropped on it.
type SleepFileDropDTO struct {
	File    *SleepFileDTO `json:"file,omitempty"`
	Problem string        `json:"problem"`
}

func (a *App) sleepFilesDropped(paths []string) {
	found, err := a.openSleepFile(paths)
	if err != nil {
		shell.Announce(a.applicationContext(), sleepFileDropped, SleepFileDropDTO{Problem: err.Error()})
		return
	}
	shell.Announce(a.applicationContext(), sleepFileDropped, SleepFileDropDTO{File: &found})
}

func (a *App) openSleepFile(paths []string) (SleepFileDTO, error) {
	file, err := sleepfile.Read(paths...)
	if err != nil {
		return SleepFileDTO{}, err
	}
	pending := &pendingSleepFile{token: newLocalID("sleep_file"), file: file}
	a.sleepFileMu.Lock()
	defer a.sleepFileMu.Unlock()
	a.sleepFile = pending
	return a.sleepFileDTO(pending, SleepFileInput{Token: pending.token})
}

// ReadSleepFile reads the same file another way: other columns, another place.
func (a *App) ReadSleepFile(input SleepFileInput) (SleepFileDTO, error) {
	a.sleepFileMu.Lock()
	defer a.sleepFileMu.Unlock()
	pending, err := a.heldSleepFile(input)
	if err != nil {
		return SleepFileDTO{}, err
	}
	return a.sleepFileDTO(pending, input)
}

// BringInSleepFile keeps what the file holds that is not here yet.
func (a *App) BringInSleepFile(input SleepFileInput) (SleepImportDTO, error) {
	a.sleepFileMu.Lock()
	defer a.sleepFileMu.Unlock()
	pending, err := a.heldSleepFile(input)
	if err != nil {
		return SleepImportDTO{}, err
	}
	store, err := a.requireStore()
	if err != nil {
		return SleepImportDTO{}, err
	}
	sleeps, err := pending.sleeps(input)
	if err != nil {
		return SleepImportDTO{}, err
	}
	here, err := a.sleepHere()
	if err != nil {
		return SleepImportDTO{}, err
	}
	brought, err := store.BringInSleep(a.applicationContext(), pending.file.Name, sleepfile.Missing(sleeps, here), time.Now())
	if err != nil {
		return SleepImportDTO{}, err
	}
	a.sleepFile = nil
	a.requestLocalAnalysis(recompute.ReasonEvidence)
	return sleepImportDTO(brought), nil
}

// TypedNightDTO is one line copied from paper: the day someone fell asleep, and
// both times.
type TypedNightDTO struct {
	Date   string `json:"date"`
	Asleep string `json:"asleep"`
	Awake  string `json:"awake"`
}

type TypedNightsInput struct {
	Zone   string          `json:"zone"`
	Nights []TypedNightDTO `json:"nights"`
}

// TypedNightsDTO is how many were kept, and how many were here already.
type TypedNightsDTO struct {
	Kept int `json:"kept"`
	Here int `json:"here"`
}

// KeepTypedNights keeps nights copied from paper, all of them or none. Each is
// a night like any that is logged.
func (a *App) KeepTypedNights(input TypedNightsInput) (TypedNightsDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return TypedNightsDTO{}, err
	}
	typed := make([]sleepfile.TypedNight, 0, len(input.Nights))
	for _, night := range input.Nights {
		typed = append(typed, sleepfile.TypedNight{Date: night.Date, Asleep: night.Asleep, Awake: night.Awake})
	}
	read := sleepfile.FromTyped(typed)
	if len(read.Unread) > 0 {
		unread := read.Unread[0]
		return TypedNightsDTO{}, fmt.Errorf("Look at %s again. %s", unread.Where, unread.Why)
	}
	sleeps, err := read.Sleeps(localZoneID(), []sleepfile.Place{{Zone: input.Zone}})
	if err != nil {
		return TypedNightsDTO{}, err
	}
	now := a.currentTime().UTC()
	for i := range sleeps {
		if sleeps[i].EndAt.After(now) {
			return TypedNightsDTO{}, errors.New("One of these nights is still to come. Look at its day again.")
		}
		sleeps[i].ObservationID = newLocalID("obs_sleep")
		sleeps[i].Provenance = storage.SleepObservationProvenance{
			AcquisitionMethod: storage.ProvenanceAcquisitionManual, EvidenceStatus: storage.ProvenanceEvidenceUserReported,
			RecordedAt: now, SourceRecordID: "desktop-manual",
		}
	}
	here, err := a.sleepHere()
	if err != nil {
		return TypedNightsDTO{}, err
	}
	missing := sleepfile.Missing(sleeps, here)
	defer a.requestLocalAnalysis(recompute.ReasonEvidence)
	if err := store.AppendSleepObservations(a.applicationContext(), missing); err != nil {
		return TypedNightsDTO{}, err
	}
	return TypedNightsDTO{Kept: len(missing), Here: len(sleeps) - len(missing)}, nil
}

// ForgetSleepFile lets go of a file that was not brought in.
func (a *App) ForgetSleepFile() {
	a.sleepFileMu.Lock()
	defer a.sleepFileMu.Unlock()
	a.sleepFile = nil
}

// GetSleepImports lists the files brought in, the newest first.
func (a *App) GetSleepImports() ([]SleepImportDTO, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	imports, err := store.SleepImports(a.applicationContext())
	if err != nil {
		return nil, err
	}
	result := make([]SleepImportDTO, 0, len(imports))
	for _, one := range imports {
		result = append(result, sleepImportDTO(one))
	}
	return result, nil
}

// UndoSleepImport deletes the nights one file brought in, and says how many.
func (a *App) UndoSleepImport(id string) (int, error) {
	store, err := a.requireStore()
	if err != nil {
		return 0, err
	}
	defer a.requestLocalAnalysis(recompute.ReasonEvidence)
	return store.UndoSleepImport(a.applicationContext(), id)
}

func sleepImportDTO(one storage.SleepImport) SleepImportDTO {
	return SleepImportDTO{
		ID: one.ID, FileName: one.FileName, Sleeps: one.Sleeps,
		AtLabel: displayClock().Format(one.ImportedAt.Local(), "January 2, 2006"),
	}
}

// heldSleepFile is the file the window is asking about, read as it now asks. The
// caller holds sleepFileMu.
func (a *App) heldSleepFile(input SleepFileInput) (*pendingSleepFile, error) {
	if a.sleepFile == nil || a.sleepFile.token != input.Token {
		return nil, errors.New("Choose the file again.")
	}
	if a.sleepFile.file.Table != nil {
		choice := sleepfile.Choice{Start: input.Start, End: input.End, Dates: input.Dates, Day: input.Day}
		if err := a.sleepFile.file.Choose(choice); err != nil {
			return nil, err
		}
	}
	return a.sleepFile, nil
}

func (p *pendingSleepFile) sleeps(input SleepFileInput) ([]storage.SleepObservationRecord, error) {
	home := localZoneID()
	places := []sleepfile.Place{}
	if input.Zone != "" {
		places = append(places, sleepfile.Place{Zone: input.Zone})
	}
	for _, place := range input.Places {
		if place.From == "" && place.Through == "" {
			return nil, errors.New("Choose the first and the last day you were there.")
		}
		places = append(places, sleepfile.Place{Zone: place.Zone, From: place.From, Through: place.Through})
	}
	return p.file.Sleeps(home, places)
}

// sleepHere is every sleep already here: as it was recorded, and as its owner
// corrected it, for either is what a file may hold.
func (a *App) sleepHere() ([]domain.TimeRange, error) {
	store, err := a.requireStore()
	if err != nil {
		return nil, err
	}
	snapshot, err := store.ReadSleepSnapshot(a.applicationContext())
	if err != nil {
		return nil, err
	}
	var here []domain.TimeRange
	for _, sessions := range [][]domain.SleepSession{snapshot.RawSessions, snapshot.CorrectedSessions} {
		for _, session := range sessions {
			for _, interval := range session.Intervals {
				here = append(here, interval.Interval)
			}
		}
	}
	return here, nil
}

func (a *App) sleepFileDTO(pending *pendingSleepFile, input SleepFileInput) (SleepFileDTO, error) {
	file := pending.file
	sleeps, err := pending.sleeps(input)
	if err != nil {
		return SleepFileDTO{}, err
	}
	here, err := a.sleepHere()
	if err != nil {
		return SleepFileDTO{}, err
	}
	dto := SleepFileDTO{
		Token: pending.token, FileName: file.Name, Layout: string(file.Layout),
		New: len(sleepfile.Missing(sleeps, here)), NeedsZone: file.NeedsZone(), Zone: input.Zone,
		Unread: []SleepUnreadDTO{}, UnreadCount: len(file.Unread), Table: sleepTableDTO(file.Table),
	}
	if dto.Zone == "" {
		dto.Zone = localZoneID()
	}
	dto.Here = len(sleeps) - dto.New
	for _, sleep := range sleeps {
		if sleep.Sleep.Classification == storage.SleepClassificationNap {
			dto.Naps++
		} else {
			dto.Nights++
		}
	}
	if len(file.Nights) > 0 {
		dto.FirstLabel = file.Nights[0].Start.Wall.Format("January 2, 2006")
		dto.LastLabel = file.Nights[len(file.Nights)-1].Start.Wall.Format("January 2, 2006")
	}
	for i, unread := range file.Unread {
		if i == unreadShown {
			break
		}
		dto.Unread = append(dto.Unread, SleepUnreadDTO{Where: unread.Where, Why: unread.Why})
	}
	return dto, nil
}

func sleepTableDTO(table *sleepfile.Table) *SleepTableDTO {
	if table == nil {
		return nil
	}
	options := func(from []sleepfile.Option) []SleepOptionDTO {
		result := make([]SleepOptionDTO, 0, len(from))
		for _, option := range from {
			result = append(result, SleepOptionDTO{ID: option.ID, Label: option.Label})
		}
		return result
	}
	dto := &SleepTableDTO{
		Lines: table.Lines, Header: table.Header, First: []SleepTableLineDTO{},
		Starts: options(table.Starts), Ends: options(table.Ends), Dates: options(table.Dates), Days: options(table.Days),
		Start: table.Chosen.Start, End: table.Chosen.End, Order: table.Chosen.Dates, Day: table.Chosen.Day,
	}
	for _, line := range table.First {
		read := SleepTableLineDTO{Cells: line.Cells, Reads: line.Why, Unread: line.Night == nil}
		if line.Night != nil {
			read.Reads = wallRange(line.Night.Start.Wall, line.Night.End.Wall)
		}
		dto.First = append(dto.First, read)
	}
	return dto
}

// wallRange is "Dec 19, 11:40 PM to Dec 20, 7:55 AM", without the second date
// when it is the first.
func wallRange(start, end time.Time) string {
	layout := "Jan 2, 3:04 PM"
	if start.YearDay() == end.YearDay() {
		layout = "3:04 PM"
	}
	return displayClock().Format(start, "Jan 2, 3:04 PM") + " to " + displayClock().Format(end, layout)
}
