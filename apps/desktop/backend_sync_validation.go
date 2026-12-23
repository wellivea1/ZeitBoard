package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	storage "non24.app/core/storage/sqlite"
)

func (p *syncPullResponse) UnmarshalJSON(data []byte) error {
	type response syncPullResponse
	var value response
	var required map[string]json.RawMessage
	if err := json.Unmarshal(data, &required); err != nil {
		return err
	}
	if len(required["cursor"]) == 0 || string(required["cursor"]) == "null" || len(required["records"]) == 0 || string(required["records"]) == "null" {
		return errors.New("incomplete sync pull response")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	*p = syncPullResponse(value)
	return nil
}

func (p *syncEraseResponse) UnmarshalJSON(data []byte) error {
	type response syncEraseResponse
	var value response
	var required map[string]json.RawMessage
	if err := json.Unmarshal(data, &required); err != nil {
		return err
	}
	for _, field := range []string{"cursor", "erased", "tombstones"} {
		if len(required[field]) == 0 || string(required[field]) == "null" {
			return errors.New("incomplete sync erasure response")
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	*p = syncEraseResponse(value)
	return nil
}

// Validate the complete envelope before advancing a cursor, including records
// originally written by this device. Restores must be able to recover those too.
func validatePullEnvelopePage(page syncPullResponse, since int64) error {
	if page.Cursor < since || len(page.Records) > storage.MaxSyncPullPageSize {
		return errServerUnreadable
	}
	last := since
	seen := map[string]bool{}
	for _, item := range page.Records {
		if item.Seq <= last || item.Seq > page.Cursor || item.RecordID == "" || item.DeviceID == "" || item.CreatedAt.IsZero() || seen[item.RecordID] {
			return errServerUnreadable
		}
		last = item.Seq
		seen[item.RecordID] = true
		if !envelopeNamesItself(item) {
			return errServerUnreadable
		}
	}
	if page.Cursor != last {
		return errServerUnreadable
	}
	return nil
}

// pulledKind is a kind of record this computer can download: where its payload
// names it, and how it is read. The check on a page and the reading of it use
// the one table, so a kind cannot be read and yet be refused. Events once were:
// with one on the server, no page could be downloaded at all.
type pulledKind struct {
	// idField is the payload field that holds the record's id, or with
	// revisions its owner's: a revision's record id is that plus _r<revision>.
	idField   string
	revisions bool
	read      func(syncEnvelope) (storage.SyncPullRecord, error)
}

// payloadInto reads a record's payload into the part of value that target
// points at.
func payloadInto[T storage.SyncPullRecord](target func(*T) any) func(syncEnvelope) (storage.SyncPullRecord, error) {
	return func(record syncEnvelope) (storage.SyncPullRecord, error) {
		var value T
		err := json.Unmarshal(record.Payload, target(&value))
		return value, err
	}
}

var pulledKinds = map[string]pulledKind{
	storage.SleepSyncKindObservation: {idField: "observation_id", read: payloadInto(func(v *storage.SyncPullObservation) any { return &v.Observation })},
	storage.SleepSyncKindCorrection:  {idField: "correction_id", read: payloadInto(func(v *storage.SyncPullCorrection) any { return &v.Correction })},
	"task":                           {idField: "task_id", revisions: true, read: payloadInto(func(v *storage.SyncPullTask) any { return &v.Task })},
	// This computer authored it; pulling it back confirms the upload.
	"placement": {idField: "placement_id", read: func(record syncEnvelope) (storage.SyncPullRecord, error) {
		return storage.SyncPullPlacement{PlacementID: record.RecordID}, nil
	}},
	storage.SyncKindOwnerEvent:           {idField: "event_id", revisions: true, read: payloadInto(func(v *storage.SyncPullOwnerEvent) any { return &v.Event })},
	storage.SyncKindMedication:           {idField: "medication_id", revisions: true, read: payloadInto(func(v *storage.SyncPullMedication) any { return &v.Medication })},
	storage.SyncKindMedicationEvent:      {idField: "event_id", read: payloadInto(func(v *storage.SyncPullMedicationEvent) any { return &v.Event })},
	storage.SyncKindMedicationCorrection: {idField: "correction_id", read: payloadInto(func(v *storage.SyncPullMedicationCorrection) any { return &v.Correction })},
	storage.SyncKindContextMarker:        {idField: "marker_id", read: payloadInto(func(v *storage.SyncPullMarker) any { return &v.Marker })},
	storage.SyncKindSourceReport: {idField: "report_id", read: func(record syncEnvelope) (storage.SyncPullRecord, error) {
		value := storage.SyncPullSourceReport{DeviceID: record.DeviceID}
		return value, json.Unmarshal(record.Payload, &value.Report)
	}},
	storage.SyncKindStatus:  {idField: "status_id", read: payloadInto(func(v *storage.SyncPullStatus) any { return &v.Report })},
	storage.SyncKindSetting: {idField: "setting_id", read: payloadInto(func(v *storage.SyncPullSetting) any { return &v.Record })},
	"tombstone":             {idField: "record_id", read: readTombstone},
}

func readTombstone(record syncEnvelope) (storage.SyncPullRecord, error) {
	var payload syncTombstonePayload
	if err := json.Unmarshal(record.Payload, &payload); err != nil {
		return nil, err
	}
	id := payload.RecordID
	if id == "" {
		id = record.RecordID
	}
	return storage.SyncPullTombstone{RecordID: id, RecordKind: payload.RecordKind}, nil
}

// envelopeNamesItself reports whether a record is of a kind ZeitBoard knows,
// and its payload names the record's own id.
func envelopeNamesItself(item syncEnvelope) bool {
	kind, known := pulledKinds[item.Kind]
	var fields map[string]json.RawMessage
	var id string
	if !known || json.Unmarshal(item.Payload, &fields) != nil || json.Unmarshal(fields[kind.idField], &id) != nil {
		return false
	}
	if !kind.revisions {
		return id == item.RecordID
	}
	var revision int
	return json.Unmarshal(fields["revision"], &revision) == nil && revision >= 1 && item.RecordID == fmt.Sprintf("%s_r%d", id, revision)
}
