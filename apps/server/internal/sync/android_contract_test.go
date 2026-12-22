package syncmodel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"non24.app/core/domain"
	"non24.app/core/sleepv1"
)

func TestSharedAndroidFixtureValidatesAndReplaysWithoutHumanConfirmation(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", "v1", "sync-android-source-revision.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pulled PullResponse
	if err := json.Unmarshal(data, &pulled); err != nil {
		t.Fatal(err)
	}
	request := PushRequest{SchemaVersion: pulled.SchemaVersion}
	for _, envelope := range pulled.Records {
		request.Records = append(request.Records, PushRecord{RecordID: envelope.RecordID, Kind: envelope.Kind, CreatedAt: envelope.CreatedAt, Payload: envelope.Payload})
	}
	if err := ValidatePushRequest(&request); err != nil {
		t.Fatal(err)
	}
	observation, err := sleepv1.DecodeObservation(request.Records[0].Payload)
	if err != nil {
		t.Fatal(err)
	}
	correction, err := sleepv1.DecodeCorrection(request.Records[1].Payload)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := sleepv1.Fold([]sleepv1.Observation{observation}, []sleepv1.Correction{correction})
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].Intervals[0].StartEvidence.Status != domain.StatusObserved ||
		!sessions[0].Intervals[0].Interval.Start.UTC.Equal(time.Date(2026, 9, 2, 2, 2, 0, 0, time.UTC)) {
		t.Fatal("Android revision duplicated sleep, lost the corrected instant, or invented human confirmation")
	}
}

// The Android companion builds these payloads by hand in Kotlin, in
// apps/android/.../data/SyncContract.kt. Nothing in the Go build imports that
// file, so the two can drift silently — and did: the first end-to-end push was
// rejected because the Kotlin used an acquisition method that is not in the
// server's closed enum, and no unit test on either side could see it.
//
// These fixtures are copied from what the Kotlin emits. If a change here makes
// them fail, the Kotlin has to change with it.

const androidObservationPayload = `{"observation_id":"hc-6735800bfc6c2f403e72d700",` +
	`"kind":"sleep_episode","start_at":"2026-08-04T04:00:00Z","end_at":"2026-08-04T12:00:00Z",` +
	`"zone_id":"America/New_York","sleep":{"classification":"principal"},` +
	`"provenance":{"acquisition_method":"health_connect","evidence_status":"directly_observed",` +
	`"recorded_at":"2026-08-04T12:05:00Z","source_record_id":"episode-1"}}`

const androidCorrectionPayload = `{"correction_id":"cor-c5f66660febe533547745cd3",` +
	`"target_observation_id":"hc-6735800bfc6c2f403e72d700",` +
	`"created_at":"2026-08-04T13:00:00Z","reason":"source_conflict",` +
	`"acquisition_method":"health_connect",` +
	`"changes":{"start_at":"2026-08-04T04:30:00Z","end_at":"2026-08-04T12:00:00Z"}}`

// The phone's source reports (ADR-0054), as SyncContractTest pins them.
const androidSourceReadPayload = `{"report_id":"srcrep-b660e86eecf313b7b6062447","source":"health_connect","outcome":"read",` +
	`"reported_at":"2026-09-01T12:00:00Z","background_reads":true,` +
	`"covered":{"start_at":"2026-08-02T12:00:00Z","end_at":"2026-09-01T12:00:00Z"},"held":1}`

const androidSourceMissingPayload = `{"report_id":"srcrep-e838fda25037eedb0f2f0072","source":"health_connect",` +
	`"outcome":"permission_missing","reported_at":"2026-09-01T18:00:00Z","background_reads":false}`

func androidBatch(t *testing.T) *PushRequest {
	t.Helper()
	return &PushRequest{
		SchemaVersion: SchemaVersion,
		Records: []PushRecord{
			{
				RecordID:  "hc-6735800bfc6c2f403e72d700",
				Kind:      KindObservation,
				CreatedAt: time.Date(2026, 8, 4, 12, 10, 0, 0, time.UTC),
				Payload:   json.RawMessage(androidObservationPayload),
			},
			{
				RecordID:  "cor-c5f66660febe533547745cd3",
				Kind:      KindCorrection,
				CreatedAt: time.Date(2026, 8, 4, 13, 10, 0, 0, time.UTC),
				Payload:   json.RawMessage(androidCorrectionPayload),
			},
			{
				RecordID:  "srcrep-b660e86eecf313b7b6062447",
				Kind:      KindSourceReport,
				CreatedAt: time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC),
				Payload:   json.RawMessage(androidSourceReadPayload),
			},
			{
				RecordID:  "srcrep-e838fda25037eedb0f2f0072",
				Kind:      KindSourceReport,
				CreatedAt: time.Date(2026, 9, 1, 18, 0, 0, 0, time.UTC),
				Payload:   json.RawMessage(androidSourceMissingPayload),
			},
		},
	}
}

// TestAndroidSyncPayloadsValidate is the cross-language guard.
func TestAndroidSyncPayloadsValidate(t *testing.T) {
	request := androidBatch(t)
	if err := ValidatePushRequest(request); err != nil {
		t.Fatalf("the Android companion's payload shape is no longer accepted: %v", err)
	}
}

// TestAndroidRecordIdsMatchTheIdentifierRule pins the id shape the Kotlin
// derives by hashing. A longer hash prefix or a different separator would push
// these past the pattern.
func TestAndroidRecordIdsMatchTheIdentifierRule(t *testing.T) {
	for _, id := range []string{
		"hc-6735800bfc6c2f403e72d700",
		"cor-c5f66660febe533547745cd3",
		"srcrep-b660e86eecf313b7b6062447",
	} {
		if !identifierPattern.MatchString(id) {
			t.Errorf("Android id %q does not satisfy the server identifier rule", id)
		}
	}
}

// TestAndroidAcquisitionMethodIsInTheClosedEnum names the exact defect the
// end-to-end run caught, so a future rename fails here rather than at a device
// pushing into a real instance.
func TestAndroidAcquisitionMethodIsInTheClosedEnum(t *testing.T) {
	if !strings.Contains(androidObservationPayload, `"acquisition_method":"health_connect"`) {
		t.Fatal("the Android fixture no longer claims health_connect provenance")
	}

	broken := strings.Replace(
		androidObservationPayload,
		`"acquisition_method":"health_connect"`,
		`"acquisition_method":"device_sensor"`,
		1,
	)
	request := androidBatch(t)
	request.Records = request.Records[:1]
	request.Records[0].Payload = json.RawMessage(broken)

	if err := ValidatePushRequest(request); err == nil {
		t.Fatal("an acquisition method outside the closed enum was accepted")
	}
}

// A night and a nap recorded with the phone's two buttons (ADR-0080): the
// owner's own word, so it stands without a review, and the nap away from home
// keeps the clock it was slept on. SleepTapsTest makes the same bytes.
func TestSharedAndroidTappedSleepValidatesAndFolds(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", "v1", "sync-android-tapped-sleep.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pulled PullResponse
	if err := json.Unmarshal(data, &pulled); err != nil {
		t.Fatal(err)
	}
	request := PushRequest{SchemaVersion: pulled.SchemaVersion}
	observations := make([]sleepv1.Observation, 0, len(pulled.Records))
	for _, envelope := range pulled.Records {
		request.Records = append(request.Records, PushRecord{RecordID: envelope.RecordID, Kind: envelope.Kind, CreatedAt: envelope.CreatedAt, Payload: envelope.Payload})
		observation, err := sleepv1.DecodeObservation(envelope.Payload)
		if err != nil {
			t.Fatal(err)
		}
		observations = append(observations, observation)
	}
	if err := ValidatePushRequest(&request); err != nil {
		t.Fatal(err)
	}
	sessions, err := sleepv1.Fold(observations, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sleeps, want a night and a nap", len(sessions))
	}
	night, nap := sessions[0], sessions[1]
	if !night.IsPrincipalSleep() || night.SourceClock != nil || night.Intervals[0].StartEvidence.Status != domain.StatusUserConfirmed {
		t.Fatalf("the night is not the owner's own report at home: %+v", night)
	}
	if nap.IsPrincipalSleep() || nap.SourceClock == nil || nap.SourceClock.StartOffsetSeconds != 3600 {
		t.Fatalf("the nap away counts as a night or lost its clock: %+v", nap)
	}
}

// The phone's word that a provider removed a record, and put it back, on a
// night recorded on another clock (ADR-0072, ADR-0073). SyncContractTest emits
// the same bytes.
func TestSharedAndroidPresenceFixtureValidatesAndFolds(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "testdata", "v1", "sync-android-source-presence.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pulled PullResponse
	if err := json.Unmarshal(data, &pulled); err != nil {
		t.Fatal(err)
	}
	request := PushRequest{SchemaVersion: pulled.SchemaVersion}
	for _, envelope := range pulled.Records {
		request.Records = append(request.Records, PushRecord{RecordID: envelope.RecordID, Kind: envelope.Kind, CreatedAt: envelope.CreatedAt, Payload: envelope.Payload})
	}
	if err := ValidatePushRequest(&request); err != nil {
		t.Fatal(err)
	}
	observation, err := sleepv1.DecodeObservation(request.Records[0].Payload)
	if err != nil {
		t.Fatal(err)
	}
	removed, err := sleepv1.DecodeCorrection(request.Records[1].Payload)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := sleepv1.DecodeCorrection(request.Records[2].Payload)
	if err != nil {
		t.Fatal(err)
	}

	gone, err := sleepv1.Fold([]sleepv1.Observation{observation}, []sleepv1.Correction{removed})
	if err != nil {
		t.Fatal(err)
	}
	if !gone[0].RemovedAtSource || !gone[0].Suppressed {
		t.Fatal("a removed record still counts")
	}
	back, err := sleepv1.Fold([]sleepv1.Observation{observation}, []sleepv1.Correction{removed, restored})
	if err != nil {
		t.Fatal(err)
	}
	night := back[0]
	if night.RemovedAtSource || night.Suppressed || !night.IsPrincipalSleep() {
		t.Fatal("a restored record is still left out")
	}
	if night.SourceClock == nil || night.SourceClock.StartOffsetSeconds != 7200 || night.Intervals[0].Interval.Start.ZoneID != "America/New_York" {
		t.Fatalf("the night away lost its clock or its zone: %+v", night.SourceClock)
	}

	// The server refuses what the contract does.
	for name, payload := range map[string]string{
		"a person removing it": strings.Replace(string(request.Records[1].Payload), `"health_connect"`, `"manual"`, 1),
		"removed but counted":  strings.Replace(string(request.Records[1].Payload), `true`, `false`, 1),
		"one end of a clock":   strings.Replace(string(request.Records[0].Payload), `"end_seconds":7200,`, ``, 1),
		"the zone's own clock": strings.Replace(strings.Replace(string(request.Records[0].Payload), `"end_seconds":7200`, `"end_seconds":-14400`, 1), `"start_seconds":7200`, `"start_seconds":-14400`, 1),
	} {
		index := 1
		if strings.Contains(name, "clock") {
			index = 0
		}
		if payload == string(request.Records[index].Payload) {
			t.Fatalf("%s: the fixture did not change", name)
		}
		bad := PushRequest{SchemaVersion: pulled.SchemaVersion, Records: []PushRecord{request.Records[index]}}
		bad.Records[0].Payload = json.RawMessage(payload)
		if err := ValidatePushRequest(&bad); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
