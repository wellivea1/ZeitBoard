package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	MaxSleepImportBytes = 8 * 1024 * 1024
	MaxSleepImportRows  = 20_000

	SleepImportStatusReady     = "ready"
	SleepImportStatusDuplicate = "duplicate"
	SleepImportStatusInvalid   = "invalid"
	SleepImportStatusImported  = "imported"
)

var sleepImportCSVColumns = []string{
	"observation_id",
	"kind",
	"start_at",
	"end_at",
	"zone_id",
	"sleep_classification",
	"acquisition_method",
	"evidence_status",
	"recorded_at",
	"source_record_id",
}

type SleepImportInput struct {
	FileName string
	Contents string
}

type SleepImportRow struct {
	RowNumber    int
	Observation  SleepObservationRecord
	Status       string
	Errors       []string
	StatusDetail string
}

type SleepImportReport struct {
	FileName      string
	Format        string
	DryRun        bool
	TotalRows     int
	ReadyRows     int
	DuplicateRows int
	InvalidRows   int
	ImportedRows  int
	CanImport     bool
	Errors        []string
	Rows          []SleepImportRow
	Message       string
}

type sleepImportDocument struct {
	fileName string
	format   string
	errors   []string
	rows     []SleepImportRow
}

type sleepImportJSONEnvelope struct {
	SchemaVersion *string            `json:"schema_version"`
	GeneratedAt   *time.Time         `json:"generated_at"`
	Observations  *[]json.RawMessage `json:"observations"`
}

type sleepImportJSONObservation struct {
	ObservationID string                     `json:"observation_id"`
	Kind          string                     `json:"kind"`
	StartAt       time.Time                  `json:"start_at"`
	EndAt         time.Time                  `json:"end_at"`
	ZoneID        string                     `json:"zone_id"`
	Sleep         *SleepObservationDetails   `json:"sleep"`
	Provenance    SleepObservationProvenance `json:"provenance"`
}

type sleepImportQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *Store) PreviewSleepImport(ctx context.Context, input SleepImportInput) (SleepImportReport, error) {
	document := parseSleepImport(input)
	return s.classifySleepImport(ctx, s.db, document, true)
}

func (s *Store) ImportSleepObservations(ctx context.Context, input SleepImportInput) (SleepImportReport, error) {
	document := parseSleepImport(input)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SleepImportReport{}, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	report, err := s.classifySleepImport(ctx, tx, document, false)
	if err != nil {
		return SleepImportReport{}, err
	}
	if !report.CanImport {
		return report, nil
	}
	for index := range report.Rows {
		row := &report.Rows[index]
		if row.Status != SleepImportStatusReady {
			continue
		}
		if err := appendImportedSleepObservation(ctx, tx, row.Observation); err != nil {
			return SleepImportReport{}, fmt.Errorf("import row %d: %w", row.RowNumber, err)
		}
		row.Status = SleepImportStatusImported
		row.StatusDetail = "Imported"
		report.ImportedRows++
	}
	if err := tx.Commit(); err != nil {
		return SleepImportReport{}, err
	}
	committed = true
	report.ReadyRows = 0
	report.CanImport = false
	report.Message = fmt.Sprintf(
		"Imported %d. %d %s already here.",
		report.ImportedRows,
		report.DuplicateRows,
		pluralImport(report.DuplicateRows, "was", "were"),
	)
	return report, nil
}

func parseSleepImport(input SleepImportInput) sleepImportDocument {
	document := sleepImportDocument{fileName: strings.TrimSpace(input.FileName)}
	if document.fileName == "" {
		document.fileName = "sleep-import"
	}
	if len([]byte(input.Contents)) > MaxSleepImportBytes {
		document.errors = append(document.errors, fmt.Sprintf("file exceeds the %d MiB import limit", MaxSleepImportBytes/(1024*1024)))
		return document
	}
	if strings.TrimSpace(input.Contents) == "" {
		document.errors = append(document.errors, "file is empty")
		return document
	}

	switch strings.ToLower(filepath.Ext(document.fileName)) {
	case ".json":
		document.format = "json"
		parseSleepImportJSON(input.Contents, &document)
	case ".csv":
		document.format = "csv"
		parseSleepImportCSV(input.Contents, &document)
	default:
		document.errors = append(document.errors, "Choose a file ending in .json or .csv.")
	}
	return document
}

func parseSleepImportJSON(contents string, document *sleepImportDocument) {
	var envelope sleepImportJSONEnvelope
	if err := decodeSingleJSONString(contents, &envelope); err != nil {
		document.errors = append(document.errors, "This is not JSON ZeitBoard can read: "+err.Error())
		return
	}
	if envelope.SchemaVersion == nil {
		document.errors = append(document.errors, "The file has no \"schema_version\".")
	}
	if envelope.GeneratedAt == nil {
		document.errors = append(document.errors, "The file has no \"generated_at\".")
	}
	if envelope.Observations == nil {
		document.errors = append(document.errors, "The file has no \"observations\".")
	}
	if len(document.errors) > 0 {
		return
	}
	if *envelope.SchemaVersion != "v1" {
		document.errors = append(document.errors, "The file's \"schema_version\" has to be v1.")
	}
	if envelope.GeneratedAt.IsZero() {
		document.errors = append(document.errors, "The file's \"generated_at\" has to be a full time, like 2026-12-22T09:30:00Z.")
	}
	observations := *envelope.Observations
	if len(observations) > MaxSleepImportRows {
		document.errors = append(document.errors, fmt.Sprintf("The file has more than %d nights, the most ZeitBoard imports at once.", MaxSleepImportRows))
		return
	}

	for index, raw := range observations {
		row := SleepImportRow{RowNumber: index + 1, Status: SleepImportStatusReady, Errors: []string{}}
		var value sleepImportJSONObservation
		if err := decodeSingleJSON(raw, &value); err != nil {
			row.Errors = append(row.Errors, "This night could not be read: "+err.Error())
		} else {
			row.Observation = SleepObservationRecord{
				ObservationID: value.ObservationID,
				Kind:          value.Kind,
				StartAt:       value.StartAt,
				EndAt:         value.EndAt,
				ZoneID:        value.ZoneID,
				Provenance:    value.Provenance,
			}
			if value.Sleep == nil {
				row.Errors = append(row.Errors, "This row is not a sleep. Only sleep can be imported here.")
			} else {
				row.Observation.Sleep = *value.Sleep
			}
			row.Errors = append(row.Errors, validateImportedSleepObservation(row.Observation)...)
		}
		if len(row.Errors) > 0 {
			row.Status = SleepImportStatusInvalid
		}
		document.rows = append(document.rows, row)
	}
}

func parseSleepImportCSV(contents string, document *sleepImportDocument) {
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(contents, "\ufeff")))
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if errors.Is(err, io.EOF) {
		document.errors = append(document.errors, "The file has no header row.")
		return
	}
	if err != nil {
		document.errors = append(document.errors, "The header row could not be read: "+err.Error())
		return
	}
	columns, headerErrors := sleepImportColumnMap(header)
	if len(headerErrors) > 0 {
		document.errors = append(document.errors, headerErrors...)
		return
	}

	rowNumber := 1
	for {
		record, readErr := reader.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		rowNumber++
		row := SleepImportRow{RowNumber: rowNumber, Status: SleepImportStatusReady, Errors: []string{}}
		if readErr != nil {
			row.Status = SleepImportStatusInvalid
			row.Errors = append(row.Errors, "This row could not be read: "+readErr.Error())
			document.rows = append(document.rows, row)
			break
		}
		if len(record) != len(header) {
			row.Errors = append(row.Errors, fmt.Sprintf("This row has %d columns, and the header has %d.", len(record), len(header)))
		} else {
			row.Observation, row.Errors = sleepObservationFromCSV(record, columns)
		}
		if len(row.Errors) > 0 {
			row.Status = SleepImportStatusInvalid
		}
		if len(document.rows) >= MaxSleepImportRows {
			document.errors = append(document.errors, fmt.Sprintf("The file has more than %d rows, the most ZeitBoard imports at once.", MaxSleepImportRows))
			document.rows = nil
			return
		}
		document.rows = append(document.rows, row)
	}
}

func sleepImportColumnMap(header []string) (map[string]int, []string) {
	columns := make(map[string]int, len(header))
	var problems []string
	allowed := make(map[string]struct{}, len(sleepImportCSVColumns))
	for _, name := range sleepImportCSVColumns {
		allowed[name] = struct{}{}
	}
	for index, raw := range header {
		name := strings.TrimSpace(raw)
		if name == "" {
			problems = append(problems, fmt.Sprintf("Column %d has no name.", index+1))
			continue
		}
		if name != raw {
			problems = append(problems, fmt.Sprintf("Column %d has spaces around its name.", index+1))
			continue
		}
		if _, exists := columns[name]; exists {
			problems = append(problems, fmt.Sprintf("The header names %q twice.", name))
			continue
		}
		if _, exists := allowed[name]; !exists {
			problems = append(problems, fmt.Sprintf("ZeitBoard does not know the column %q.", name))
			continue
		}
		columns[name] = index
	}
	for _, required := range sleepImportCSVColumns {
		if _, exists := columns[required]; !exists {
			problems = append(problems, fmt.Sprintf("The header is missing %q.", required))
		}
	}
	return columns, problems
}

func sleepObservationFromCSV(record []string, columns map[string]int) (SleepObservationRecord, []string) {
	value := func(name string) string { return record[columns[name]] }
	start, startErr := time.Parse(time.RFC3339, value("start_at"))
	end, endErr := time.Parse(time.RFC3339, value("end_at"))
	recorded, recordedErr := time.Parse(time.RFC3339, value("recorded_at"))
	var problems []string
	if startErr != nil {
		problems = append(problems, "start_at has to be a full time, like 2026-12-22T01:30:00-05:00.")
	}
	if endErr != nil {
		problems = append(problems, "end_at has to be a full time, like 2026-12-22T09:30:00-05:00.")
	}
	if recordedErr != nil {
		problems = append(problems, "recorded_at has to be a full time, like 2026-12-22T09:30:00-05:00.")
	}
	recordValue := SleepObservationRecord{
		ObservationID: value("observation_id"),
		Kind:          value("kind"),
		StartAt:       start,
		EndAt:         end,
		ZoneID:        value("zone_id"),
		Sleep: SleepObservationDetails{
			Classification: value("sleep_classification"),
		},
		Provenance: SleepObservationProvenance{
			AcquisitionMethod: value("acquisition_method"),
			EvidenceStatus:    value("evidence_status"),
			RecordedAt:        recorded,
			SourceRecordID:    value("source_record_id"),
		},
	}
	problems = append(problems, validateImportedSleepObservation(recordValue)...)
	return recordValue, uniqueStrings(problems)
}

func validateImportedSleepObservation(record SleepObservationRecord) []string {
	var problems []string
	if err := validateSleepObservation(record); err != nil {
		problems = append(problems, err.Error())
	}
	if record.Provenance.AcquisitionMethod != ProvenanceAcquisitionFileImport {
		problems = append(problems, "acquisition_method has to be file_import.")
	}
	sourceRecordID := record.Provenance.SourceRecordID
	if strings.TrimSpace(sourceRecordID) == "" {
		problems = append(problems, "Every night needs a source_record_id of its own, so that importing it twice adds it once.")
	} else if sourceRecordID != strings.TrimSpace(sourceRecordID) {
		problems = append(problems, "source_record_id has spaces around it.")
	} else if len([]byte(sourceRecordID)) > 128 {
		problems = append(problems, "source_record_id is longer than 128 characters.")
	}
	if record.Sleep.Classification == SleepClassificationUnknown {
		problems = append(problems, "Say whether each sleep is \"principal\", the main sleep, or \"nap\".")
	}
	return uniqueStrings(problems)
}

func (s *Store) classifySleepImport(ctx context.Context, queryer sleepImportQueryer, document sleepImportDocument, dryRun bool) (SleepImportReport, error) {
	report := SleepImportReport{
		FileName: document.fileName,
		Format:   document.format,
		DryRun:   dryRun,
		Errors:   append([]string(nil), document.errors...),
		Rows:     cloneSleepImportRows(document.rows),
	}
	if len(report.Errors) > 0 {
		for index := range report.Rows {
			row := &report.Rows[index]
			if row.Status != SleepImportStatusInvalid {
				row.Status = SleepImportStatusInvalid
				row.StatusDetail = "Not read, because of the problem with the file"
			}
		}
		report.TotalRows = len(report.Rows)
		report.InvalidRows = countSleepImportRows(report.Rows, SleepImportStatusInvalid)
		report.Message = "This file could not be read, so nothing is imported."
		return report, nil
	}

	existingBySource, existingByObservation, err := loadExistingSleepImports(ctx, queryer, report.Rows)
	if err != nil {
		return SleepImportReport{}, err
	}
	batchBySource := map[string]int{}
	batchByObservation := map[string]int{}
	for index := range report.Rows {
		row := &report.Rows[index]
		if row.Status == SleepImportStatusInvalid {
			continue
		}
		observation := row.Observation
		sourceID := observation.Provenance.SourceRecordID
		if previousIndex, exists := batchBySource[sourceID]; exists {
			previous := &report.Rows[previousIndex]
			if sameImportedSleepPayload(previous.Observation, observation) {
				row.Status = SleepImportStatusDuplicate
				row.StatusDetail = fmt.Sprintf("The same as row %d", previous.RowNumber)
			} else {
				markSleepImportConflict(previous, fmt.Sprintf("Row %d has the same source_record_id with different times.", row.RowNumber))
				markSleepImportConflict(row, fmt.Sprintf("Row %d has the same source_record_id with different times.", previous.RowNumber))
			}
			continue
		}
		if previousIndex, exists := batchByObservation[observation.ObservationID]; exists {
			previous := &report.Rows[previousIndex]
			markSleepImportConflict(previous, fmt.Sprintf("Row %d has the same observation_id.", row.RowNumber))
			markSleepImportConflict(row, fmt.Sprintf("Row %d has the same observation_id.", previous.RowNumber))
			continue
		}
		if existing, exists := existingBySource[sourceID]; exists {
			if sameImportedSleepPayload(existing, observation) {
				row.Status = SleepImportStatusDuplicate
				row.StatusDetail = "Already imported"
			} else {
				markSleepImportConflict(row, "A night with this source_record_id is already imported, with different times.")
			}
			continue
		}
		if _, exists := existingByObservation[observation.ObservationID]; exists {
			markSleepImportConflict(row, "Another night already has this observation_id.")
			continue
		}
		batchBySource[sourceID] = index
		batchByObservation[observation.ObservationID] = index
		row.StatusDetail = "Ready to import"
	}

	report.TotalRows = len(report.Rows)
	report.ReadyRows = countSleepImportRows(report.Rows, SleepImportStatusReady)
	report.DuplicateRows = countSleepImportRows(report.Rows, SleepImportStatusDuplicate)
	report.InvalidRows = countSleepImportRows(report.Rows, SleepImportStatusInvalid)
	report.CanImport = report.ReadyRows > 0 && report.InvalidRows == 0
	switch {
	case report.InvalidRows > 0:
		report.Message = fmt.Sprintf("%d %s fixing before anything is imported.", report.InvalidRows, pluralImport(report.InvalidRows, "row needs", "rows need"))
	case report.ReadyRows == 0 && report.DuplicateRows > 0:
		report.Message = fmt.Sprintf("Nothing new here. All %d %s already imported.", report.DuplicateRows, pluralImport(report.DuplicateRows, "row is", "rows are"))
	case report.ReadyRows == 0:
		report.Message = "There is no sleep in this file."
	default:
		report.Message = fmt.Sprintf(
			"%d %s ready to import. %d %s already here.",
			report.ReadyRows,
			pluralImport(report.ReadyRows, "is", "are"),
			report.DuplicateRows,
			pluralImport(report.DuplicateRows, "is", "are"),
		)
	}
	return report, nil
}

const sleepImportConflictQueryBatchSize = 400

func loadExistingSleepImports(
	ctx context.Context,
	queryer sleepImportQueryer,
	candidates []SleepImportRow,
) (map[string]SleepObservationRecord, map[string]SleepObservationRecord, error) {
	observationIDs := map[string]struct{}{}
	sourceIDs := map[string]struct{}{}
	for _, candidate := range candidates {
		if candidate.Status == SleepImportStatusInvalid {
			continue
		}
		observationIDs[candidate.Observation.ObservationID] = struct{}{}
		sourceIDs[candidate.Observation.Provenance.SourceRecordID] = struct{}{}
	}

	bySource := map[string]SleepObservationRecord{}
	byObservation := map[string]SleepObservationRecord{}
	seenObservation := map[string]struct{}{}
	visit := func(record SleepObservationRecord) error {
		if _, seen := seenObservation[record.ObservationID]; seen {
			return nil
		}
		seenObservation[record.ObservationID] = struct{}{}
		byObservation[record.ObservationID] = record
		if record.Provenance.AcquisitionMethod != ProvenanceAcquisitionFileImport || record.Provenance.SourceRecordID == "" {
			return nil
		}
		if existing, exists := bySource[record.Provenance.SourceRecordID]; exists && existing.ObservationID != record.ObservationID {
			return errors.New("Two nights already here came from the same record in a file. Delete one of them before importing.")
		}
		bySource[record.Provenance.SourceRecordID] = record
		return nil
	}

	if err := queryExistingSleepImportRows(ctx, queryer, "observation_id", sortedSleepImportKeys(observationIDs), visit); err != nil {
		return nil, nil, err
	}
	if err := queryExistingSleepImportRows(ctx, queryer, "source_record_id", sortedSleepImportKeys(sourceIDs), visit); err != nil {
		return nil, nil, err
	}
	return bySource, byObservation, nil
}

func sortedSleepImportKeys(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		if value != "" {
			result = append(result, value)
		}
	}
	sort.Strings(result)
	return result
}

func queryExistingSleepImportRows(
	ctx context.Context,
	queryer sleepImportQueryer,
	field string,
	values []string,
	visit func(SleepObservationRecord) error,
) error {
	for offset := 0; offset < len(values); offset += sleepImportConflictQueryBatchSize {
		end := offset + sleepImportConflictQueryBatchSize
		if end > len(values) {
			end = len(values)
		}
		batch := values[offset:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(batch)), ",")
		args := make([]any, 0, len(batch)+1)
		var where string
		switch field {
		case "observation_id":
			where = "observation_id IN (" + placeholders + ")"
		case "source_record_id":
			where = "acquisition_method = ? AND source_record_id IN (" + placeholders + ")"
			args = append(args, ProvenanceAcquisitionFileImport)
		default:
			return fmt.Errorf("unsupported sleep import conflict field %q", field)
		}
		for _, value := range batch {
			args = append(args, value)
		}
		rows, err := queryer.QueryContext(ctx, `SELECT
			observation_id, kind, start_at, end_at, zone_id, classification,
			acquisition_method, evidence_status, recorded_at, source_record_id
			FROM local_sleep_observations
			WHERE `+where+`
			ORDER BY observation_id`, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			record, scanErr := scanSleepImportConflictRow(rows)
			if scanErr != nil {
				_ = rows.Close()
				return scanErr
			}
			if visitErr := visit(record); visitErr != nil {
				_ = rows.Close()
				return visitErr
			}
		}
		rowErr := rows.Err()
		closeErr := rows.Close()
		if rowErr != nil {
			return rowErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func scanSleepImportConflictRow(rows *sql.Rows) (SleepObservationRecord, error) {
	var record SleepObservationRecord
	var startAt, endAt, recordedAt string
	if err := rows.Scan(
		&record.ObservationID, &record.Kind, &startAt, &endAt, &record.ZoneID,
		&record.Sleep.Classification, &record.Provenance.AcquisitionMethod,
		&record.Provenance.EvidenceStatus, &recordedAt, &record.Provenance.SourceRecordID,
	); err != nil {
		return SleepObservationRecord{}, err
	}
	var err error
	if record.StartAt, err = time.Parse(time.RFC3339Nano, startAt); err != nil {
		return SleepObservationRecord{}, fmt.Errorf("stored sleep start_at: %w", err)
	}
	if record.EndAt, err = time.Parse(time.RFC3339Nano, endAt); err != nil {
		return SleepObservationRecord{}, fmt.Errorf("stored sleep end_at: %w", err)
	}
	if record.Provenance.RecordedAt, err = time.Parse(time.RFC3339Nano, recordedAt); err != nil {
		return SleepObservationRecord{}, fmt.Errorf("stored sleep recorded_at: %w", err)
	}
	return record, nil
}

func appendImportedSleepObservation(ctx context.Context, tx *sql.Tx, record SleepObservationRecord) error {
	if len(validateImportedSleepObservation(record)) > 0 {
		return errors.New("validated import row became invalid")
	}
	record.StartAt = record.StartAt.UTC()
	record.EndAt = record.EndAt.UTC()
	record.Provenance.RecordedAt = record.Provenance.RecordedAt.UTC()
	encoded, err := json.Marshal(record)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO local_sleep_observations(
		observation_id, kind, start_at, end_at, zone_id, classification,
		acquisition_method, evidence_status, recorded_at, source_record_id, payload_json
	) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		record.ObservationID, record.Kind, formatSQLiteTime(record.StartAt), formatSQLiteTime(record.EndAt),
		record.ZoneID, record.Sleep.Classification, record.Provenance.AcquisitionMethod,
		record.Provenance.EvidenceStatus, formatSQLiteTime(record.Provenance.RecordedAt),
		record.Provenance.SourceRecordID, encoded,
	)
	return err
}

func decodeSingleJSONString(data string, target any) error {
	return decodeSingleJSONReader(strings.NewReader(data), target)
}

func decodeSingleJSON(data []byte, target any) error {
	return decodeSingleJSONReader(bytes.NewReader(data), target)
}

func decodeSingleJSONReader(reader io.Reader, target any) error {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values are not allowed")
		}
		return err
	}
	return nil
}

func sameImportedSleepPayload(left, right SleepObservationRecord) bool {
	return left.Kind == right.Kind &&
		left.StartAt.UTC().Equal(right.StartAt.UTC()) &&
		left.EndAt.UTC().Equal(right.EndAt.UTC()) &&
		left.ZoneID == right.ZoneID &&
		left.Sleep.Classification == right.Sleep.Classification &&
		left.Provenance.AcquisitionMethod == right.Provenance.AcquisitionMethod &&
		left.Provenance.EvidenceStatus == right.Provenance.EvidenceStatus &&
		left.Provenance.RecordedAt.UTC().Equal(right.Provenance.RecordedAt.UTC())
}

func markSleepImportConflict(row *SleepImportRow, problem string) {
	row.Status = SleepImportStatusInvalid
	row.StatusDetail = "Clashes with another record"
	row.Errors = uniqueStrings(append(row.Errors, problem))
}

func cloneSleepImportRows(rows []SleepImportRow) []SleepImportRow {
	result := make([]SleepImportRow, len(rows))
	for index, row := range rows {
		result[index] = row
		result[index].Errors = append([]string(nil), row.Errors...)
	}
	return result
}

func countSleepImportRows(rows []SleepImportRow, status string) int {
	count := 0
	for _, row := range rows {
		if row.Status == status {
			count++
		}
	}
	return count
}

func uniqueStrings(values []string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func pluralImport(count int, singular, plural string) string {
	if count == 1 {
		return singular
	}
	return plural
}
