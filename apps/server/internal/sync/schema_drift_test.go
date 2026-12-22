package syncmodel

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func TestPushValidatorAndSchemaDriftGuard(t *testing.T) {
	schema := loadSyncBatchSchema(t)
	cases := []struct {
		name  string
		body  string
		valid bool
	}{
		{
			name:  "valid observation push",
			body:  `{"schema_version":"v1","records":[{"recordId":"obs_sleep_01","kind":"observation","createdAt":"2026-03-05T12:40:00Z","payload":` + driftObservationPayload("obs_sleep_01") + `}]}`,
			valid: true,
		},
		{
			name:  "invalid action kind",
			body:  `{"schema_version":"v1","records":[{"recordId":"obs_sleep_01","kind":"delete","createdAt":"2026-03-05T12:40:00Z","payload":` + driftObservationPayload("obs_sleep_01") + `}]}`,
			valid: false,
		},
		{
			name:  "extra payload field",
			body:  `{"schema_version":"v1","records":[{"recordId":"obs_sleep_01","kind":"observation","createdAt":"2026-03-05T12:40:00Z","payload":` + string(bytes.ReplaceAll([]byte(driftObservationPayload("obs_sleep_01")), []byte(`"provenance":`), []byte(`"unexpected":"nope","provenance":`))) + `}]}`,
			valid: false,
		},
		{
			name:  "valid task revision push",
			body:  `{"schema_version":"v1","records":[{"recordId":"task_paperwork_01_r2","kind":"task","createdAt":"2026-03-05T12:40:00Z","payload":{"task_id":"task_paperwork_01","title":"File paperwork","duration_minutes":45,"status":"open","created_at":"2026-03-05T12:00:00Z","revision":2,"updated_at":"2026-03-05T12:02:00Z"}}]}`,
			valid: true,
		},
		{
			name:  "valid task with open hours",
			body:  `{"schema_version":"v1","records":[{"recordId":"task_clinic_01_r1","kind":"task","createdAt":"2026-03-05T12:40:00Z","payload":{"task_id":"task_clinic_01","title":"Synthetic call","duration_minutes":20,"status":"open","created_at":"2026-03-05T12:40:00Z","updated_at":"2026-03-05T12:40:00Z","revision":1,"open_hours":{"zone_id":"America/New_York","days":[{"day":2,"start_local":"09:00","end_local":"12:30"}]}}}]}`,
			valid: true,
		},
		{
			name:  "task whose open hours name no day",
			body:  `{"schema_version":"v1","records":[{"recordId":"task_clinic_01_r1","kind":"task","createdAt":"2026-03-05T12:40:00Z","payload":{"task_id":"task_clinic_01","title":"Synthetic call","duration_minutes":20,"status":"open","created_at":"2026-03-05T12:40:00Z","updated_at":"2026-03-05T12:40:00Z","revision":1,"open_hours":{"zone_id":"America/New_York","days":[]}}}]}`,
			valid: false,
		},
		{
			name:  "task whose open hours are not clock times",
			body:  `{"schema_version":"v1","records":[{"recordId":"task_clinic_01_r1","kind":"task","createdAt":"2026-03-05T12:40:00Z","payload":{"task_id":"task_clinic_01","title":"Synthetic call","duration_minutes":20,"status":"open","created_at":"2026-03-05T12:40:00Z","updated_at":"2026-03-05T12:40:00Z","revision":1,"open_hours":{"zone_id":"America/New_York","days":[{"day":2,"start_local":"9 AM","end_local":"12:30"}]}}}]}`,
			valid: false,
		},
		{
			name:  "valid event revision push",
			body:  `{"schema_version":"v1","records":[{"recordId":"event_dentist_01_r2","kind":"event","createdAt":"2026-10-27T12:40:00Z","payload":{"event_id":"event_dentist_01","title":"Synthetic dentist","start_at":"2026-10-29T19:00:00Z","end_at":"2026-10-29T20:00:00Z","zone_id":"America/New_York","revision":2,"created_at":"2026-10-27T12:00:00Z","updated_at":"2026-10-27T12:02:00Z"}}]}`,
			valid: true,
		},
		{
			name:  "event with a field the contract does not name",
			body:  `{"schema_version":"v1","records":[{"recordId":"event_dentist_01_r2","kind":"event","createdAt":"2026-10-27T12:40:00Z","payload":{"event_id":"event_dentist_01","location":"Synthetic clinic","title":"Synthetic dentist","start_at":"2026-10-29T19:00:00Z","end_at":"2026-10-29T20:00:00Z","zone_id":"America/New_York","revision":2,"created_at":"2026-10-27T12:00:00Z","updated_at":"2026-10-27T12:02:00Z"}}]}`,
			valid: false,
		},
		{
			name:  "event without a title",
			body:  `{"schema_version":"v1","records":[{"recordId":"event_dentist_01_r2","kind":"event","createdAt":"2026-10-27T12:40:00Z","payload":{"event_id":"event_dentist_01","start_at":"2026-10-29T19:00:00Z","end_at":"2026-10-29T20:00:00Z","zone_id":"America/New_York","revision":2,"created_at":"2026-10-27T12:00:00Z","updated_at":"2026-10-27T12:02:00Z"}}]}`,
			valid: false,
		},
		{
			name:  "valid medication revision push",
			body:  `{"schema_version":"v1","records":[{"recordId":"med_evening_01_r2","kind":"medication","createdAt":"2026-03-05T12:40:00Z","payload":{"medication_id":"med_evening_01","label":"Evening tablet","active":true,"schedule":{"kind":"fixed_clock","zone_id":"America/New_York","civil_times":["21:00"],"reminder_enabled":true},"created_at":"2026-03-01T12:00:00Z","revision":2,"updated_at":"2026-03-05T12:00:00Z"}}]}`,
			valid: true,
		},
		{
			name:  "medication schedule missing its zone",
			body:  `{"schema_version":"v1","records":[{"recordId":"med_evening_01_r2","kind":"medication","createdAt":"2026-03-05T12:40:00Z","payload":{"medication_id":"med_evening_01","label":"Evening tablet","active":true,"schedule":{"kind":"fixed_clock","civil_times":["21:00"],"reminder_enabled":true},"created_at":"2026-03-01T12:00:00Z","revision":2,"updated_at":"2026-03-05T12:00:00Z"}}]}`,
			valid: false,
		},
		{
			name:  "valid medication event push",
			body:  `{"schema_version":"v1","records":[{"recordId":"dose_evening_01","kind":"medication_event","createdAt":"2026-03-05T12:40:00Z","payload":{"event_id":"dose_evening_01","medication_id":"med_evening_01","dose_at":"2026-03-05T02:05:00Z","zone_id":"America/New_York","status":"taken","scheduled":true,"provenance":{"acquisition_method":"manual","evidence_status":"user_reported","recorded_at":"2026-03-05T02:06:00Z"}}}]}`,
			valid: true,
		},
		{
			name:  "medication event with an unknown status",
			body:  `{"schema_version":"v1","records":[{"recordId":"dose_evening_01","kind":"medication_event","createdAt":"2026-03-05T12:40:00Z","payload":{"event_id":"dose_evening_01","medication_id":"med_evening_01","dose_at":"2026-03-05T02:05:00Z","zone_id":"America/New_York","status":"maybe","scheduled":true,"provenance":{"acquisition_method":"manual","evidence_status":"user_reported","recorded_at":"2026-03-05T02:06:00Z"}}}]}`,
			valid: false,
		},
		{
			name:  "valid medication correction push",
			body:  `{"schema_version":"v1","records":[{"recordId":"medcor_evening_01","kind":"medication_correction","createdAt":"2026-03-05T12:40:00Z","payload":{"correction_id":"medcor_evening_01","target_event_id":"dose_evening_01","created_at":"2026-03-05T03:00:00Z","reason":"user_edit","changes":{"status":"skipped"}}}]}`,
			valid: true,
		},
		{
			name:  "medication correction that changes nothing",
			body:  `{"schema_version":"v1","records":[{"recordId":"medcor_evening_01","kind":"medication_correction","createdAt":"2026-03-05T12:40:00Z","payload":{"correction_id":"medcor_evening_01","target_event_id":"dose_evening_01","created_at":"2026-03-05T03:00:00Z","reason":"user_edit","changes":{}}}]}`,
			valid: false,
		},
		{
			name:  "valid context marker push",
			body:  `{"schema_version":"v1","records":[{"recordId":"marker_trip_01","kind":"context_marker","createdAt":"2026-03-05T12:40:00Z","payload":{"marker_id":"marker_trip_01","kind":"travel","start_at":"2026-03-04T12:00:00Z","zone_id":"Europe/Lisbon","provenance":{"acquisition_method":"manual","evidence_status":"user_reported","recorded_at":"2026-03-05T12:00:00Z"}}}]}`,
			valid: true,
		},
		{
			name:  "context marker of an unknown kind",
			body:  `{"schema_version":"v1","records":[{"recordId":"marker_trip_01","kind":"context_marker","createdAt":"2026-03-05T12:40:00Z","payload":{"marker_id":"marker_trip_01","kind":"holiday","start_at":"2026-03-04T12:00:00Z","zone_id":"Europe/Lisbon","provenance":{"acquisition_method":"manual","evidence_status":"user_reported","recorded_at":"2026-03-05T12:00:00Z"}}}]}`,
			valid: false,
		},
		{
			name:  "valid status push",
			body:  `{"schema_version":"v1","records":[{"recordId":"status_0a1b2c3d4e5f6071","kind":"status","createdAt":"2026-03-05T12:40:00Z","payload":{"status_id":"status_0a1b2c3d4e5f6071","status":"trying_to_sleep","reported_at":"2026-03-05T12:40:00Z","expires_at":"2026-03-05T22:40:00Z","shared":true}}]}`,
			valid: true,
		},
		{
			name:  "valid cleared status push",
			body:  `{"schema_version":"v1","records":[{"recordId":"status_1b2c3d4e5f607182","kind":"status","createdAt":"2026-03-05T12:40:00Z","payload":{"status_id":"status_1b2c3d4e5f607182","status":"cleared","reported_at":"2026-03-05T12:40:00Z","shared":false}}]}`,
			valid: true,
		},
		{
			name:  "status without an expiry",
			body:  `{"schema_version":"v1","records":[{"recordId":"status_2c3d4e5f60718293","kind":"status","createdAt":"2026-03-05T12:40:00Z","payload":{"status_id":"status_2c3d4e5f60718293","status":"awake","reported_at":"2026-03-05T12:40:00Z","shared":true}}]}`,
			valid: false,
		},
		{
			name:  "status of an unknown kind",
			body:  `{"schema_version":"v1","records":[{"recordId":"status_3d4e5f60718293a4","kind":"status","createdAt":"2026-03-05T12:40:00Z","payload":{"status_id":"status_3d4e5f60718293a4","status":"asleep","reported_at":"2026-03-05T12:40:00Z","expires_at":"2026-03-05T22:40:00Z","shared":true}}]}`,
			valid: false,
		},
		{
			name:  "cleared status with an expiry",
			body:  `{"schema_version":"v1","records":[{"recordId":"status_4e5f60718293a4b5","kind":"status","createdAt":"2026-03-05T12:40:00Z","payload":{"status_id":"status_4e5f60718293a4b5","status":"cleared","reported_at":"2026-03-05T12:40:00Z","expires_at":"2026-03-05T22:40:00Z","shared":false}}]}`,
			valid: false,
		},
		{
			name:  "valid clock setting push",
			body:  `{"schema_version":"v1","records":[{"recordId":"setting-0a1b2c3d4e5f60718293a4b5","kind":"setting","createdAt":"2026-03-05T12:40:00Z","payload":{"setting_id":"setting-0a1b2c3d4e5f60718293a4b5","name":"clock","value":"24","changed_at":"2026-03-05T12:40:00Z"}}]}`,
			valid: true,
		},
		{
			name:  "valid sharing setting push",
			body:  `{"schema_version":"v1","records":[{"recordId":"setting-0a1b2c3d4e5f60718293a4b5","kind":"setting","createdAt":"2026-03-05T12:40:00Z","payload":{"setting_id":"setting-0a1b2c3d4e5f60718293a4b5","name":"share_status_by_default","value":false,"changed_at":"2026-03-05T12:40:00Z"}}]}`,
			valid: true,
		},
		{
			name:  "a switch set to a word",
			body:  `{"schema_version":"v1","records":[{"recordId":"setting-0a1b2c3d4e5f60718293a4b5","kind":"setting","createdAt":"2026-03-05T12:40:00Z","payload":{"setting_id":"setting-0a1b2c3d4e5f60718293a4b5","name":"follow_sleep_taps","value":"on","changed_at":"2026-03-05T12:40:00Z"}}]}`,
			valid: false,
		},
		{
			name:  "a clock set to a switch",
			body:  `{"schema_version":"v1","records":[{"recordId":"setting-0a1b2c3d4e5f60718293a4b5","kind":"setting","createdAt":"2026-03-05T12:40:00Z","payload":{"setting_id":"setting-0a1b2c3d4e5f60718293a4b5","name":"clock","value":true,"changed_at":"2026-03-05T12:40:00Z"}}]}`,
			valid: false,
		},
		{
			name:  "a setting that stays on its device",
			body:  `{"schema_version":"v1","records":[{"recordId":"setting-0a1b2c3d4e5f60718293a4b5","kind":"setting","createdAt":"2026-03-05T12:40:00Z","payload":{"setting_id":"setting-0a1b2c3d4e5f60718293a4b5","name":"theme","value":"dark","changed_at":"2026-03-05T12:40:00Z"}}]}`,
			valid: false,
		},
		{
			name:  "a setting without its time",
			body:  `{"schema_version":"v1","records":[{"recordId":"setting-0a1b2c3d4e5f60718293a4b5","kind":"setting","createdAt":"2026-03-05T12:40:00Z","payload":{"setting_id":"setting-0a1b2c3d4e5f60718293a4b5","name":"clock","value":"12"}}]}`,
			valid: false,
		},
		{
			name:  "valid source report push",
			body:  `{"schema_version":"v1","records":[{"recordId":"srcrep-0a1b2c3d4e5f60718293a4b5","kind":"source_report","createdAt":"2026-03-05T12:40:00Z","payload":{"report_id":"srcrep-0a1b2c3d4e5f60718293a4b5","source":"health_connect","outcome":"read","reported_at":"2026-03-05T12:40:00Z","background_reads":true,"covered":{"start_at":"2026-02-03T12:40:00Z","end_at":"2026-03-05T12:40:00Z"},"held":0}}]}`,
			valid: true,
		},
		{
			name:  "valid source outage push",
			body:  `{"schema_version":"v1","records":[{"recordId":"srcrep-1b2c3d4e5f60718293a4b5c6","kind":"source_report","createdAt":"2026-03-05T12:40:00Z","payload":{"report_id":"srcrep-1b2c3d4e5f60718293a4b5c6","source":"health_connect","outcome":"permission_missing","reported_at":"2026-03-05T12:40:00Z","background_reads":false}}]}`,
			valid: true,
		},
		{
			name:  "source read without its window",
			body:  `{"schema_version":"v1","records":[{"recordId":"srcrep-2c3d4e5f60718293a4b5c6d7","kind":"source_report","createdAt":"2026-03-05T12:40:00Z","payload":{"report_id":"srcrep-2c3d4e5f60718293a4b5c6d7","source":"health_connect","outcome":"read","reported_at":"2026-03-05T12:40:00Z","background_reads":true,"held":0}}]}`,
			valid: false,
		},
		{
			name:  "source outage carrying a window",
			body:  `{"schema_version":"v1","records":[{"recordId":"srcrep-3d4e5f60718293a4b5c6d7e8","kind":"source_report","createdAt":"2026-03-05T12:40:00Z","payload":{"report_id":"srcrep-3d4e5f60718293a4b5c6d7e8","source":"health_connect","outcome":"read_failed","reported_at":"2026-03-05T12:40:00Z","background_reads":true,"covered":{"start_at":"2026-02-03T12:40:00Z","end_at":"2026-03-05T12:40:00Z"}}}]}`,
			valid: false,
		},
		{
			name:  "source report of another source",
			body:  `{"schema_version":"v1","records":[{"recordId":"srcrep-4e5f60718293a4b5c6d7e8f9","kind":"source_report","createdAt":"2026-03-05T12:40:00Z","payload":{"report_id":"srcrep-4e5f60718293a4b5c6d7e8f9","source":"fitbit_cloud","outcome":"unavailable","reported_at":"2026-03-05T12:40:00Z","background_reads":false}}]}`,
			valid: false,
		},
		{
			name:  "task without revision",
			body:  `{"schema_version":"v1","records":[{"recordId":"task_paperwork_01_r1","kind":"task","createdAt":"2026-03-05T12:40:00Z","payload":{"task_id":"task_paperwork_01","title":"File paperwork","duration_minutes":45,"status":"open","created_at":"2026-03-05T12:00:00Z","updated_at":"2026-03-05T12:02:00Z"}}]}`,
			valid: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			schemaErr := validateSchemaBytes(schema, []byte(tc.body))
			validatorErr := validatePushBytes([]byte(tc.body))
			if (schemaErr == nil) != tc.valid {
				t.Fatalf("schema valid=%v err=%v, want %v", schemaErr == nil, schemaErr, tc.valid)
			}
			if (validatorErr == nil) != tc.valid {
				t.Fatalf("validator valid=%v err=%v, want %v", validatorErr == nil, validatorErr, tc.valid)
			}
		})
	}
}

func loadSyncBatchSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	for _, name := range []string{
		"v1/common.schema.json",
		"v1/observation-set.schema.json",
		"v1/correction-set.schema.json",
		"v1/task-set.schema.json",
		"v1/rhythm-marker-set.schema.json",
		"v1/source-report-set.schema.json",
		"v1/sync-batch.schema.json",
		"v2/common.schema.json",
		"v2/medication-set.schema.json",
		"v2/medication-event-set.schema.json",
	} {
		data, err := os.ReadFile(filepath.Join(root, "contracts", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if err := compiler.AddResource("mem:///contracts/"+name, doc); err != nil {
			t.Fatal(err)
		}
	}
	schema, err := compiler.Compile("mem:///contracts/v1/sync-batch.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func validateSchemaBytes(schema *jsonschema.Schema, data []byte) error {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return err
	}
	return schema.Validate(doc)
}

func validatePushBytes(data []byte) error {
	var req PushRequest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return err
	}
	return ValidatePushRequest(&req)
}

func driftObservationPayload(id string) string {
	return `{"observation_id":"` + id + `","kind":"sleep_episode","start_at":"2026-03-05T04:30:00Z","end_at":"2026-03-05T12:30:00Z","zone_id":"America/New_York","sleep":{"classification":"principal"},"provenance":{"acquisition_method":"synthetic","evidence_status":"directly_observed","recorded_at":"2026-03-05T12:35:00Z","source_record_id":"synthetic-source"}}`
}
