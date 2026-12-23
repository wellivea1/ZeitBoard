package main

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"non24.app/core/estimation"
	storage "non24.app/core/storage/sqlite"
	"non24.app/core/tlstrust"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type closeTrackingTransport struct {
	closed *int
}

func (t closeTrackingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, http.ErrServerClosed
}

func (t closeTrackingTransport) CloseIdleConnections() { (*t.closed)++ }

func TestBackendSyncOffMakesNoNetworkCalls(t *testing.T) {
	app := newTestApp(t)
	calls := 0
	previousClient := newBackendHTTPClient
	newBackendHTTPClient = func(backendTrust) *http.Client {
		return &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				calls++
				return nil, http.ErrServerClosed
			}),
		}
	}
	t.Cleanup(func() { newBackendHTTPClient = previousClient })

	overview, err := app.GetOverview()
	if err != nil {
		t.Fatal(err)
	}
	if overview.EstimateSource != "local" || overview.Status != "empty" {
		t.Fatalf("sync-off overview should stay local empty, got %#v", overview)
	}
	status, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if status.Enabled || status.Status != "off" {
		t.Fatalf("sync-off status = %#v", status)
	}
	if calls != 0 {
		t.Fatalf("sync off made %d network calls", calls)
	}
}

func TestBackendHTTPClientsAreReusedAndClosed(t *testing.T) {
	app := newTestApp(t)
	previousClient := newBackendHTTPClient
	created := 0
	closed := 0
	newBackendHTTPClient = func(backendTrust) *http.Client {
		created++
		return &http.Client{Transport: closeTrackingTransport{closed: &closed}}
	}
	t.Cleanup(func() {
		app.closeBackendHTTPClients()
		newBackendHTTPClient = previousClient
	})

	strict := app.backendHTTPClient(backendTrust{})
	if again := app.backendHTTPClient(backendTrust{}); again != strict {
		t.Fatal("strict backend HTTP client was not reused")
	}
	insecure := app.backendHTTPClient(backendTrust{insecureSkipVerify: true})
	pinned := app.backendHTTPClient(backendTrust{certificatePEM: "synthetic certificate"})
	if insecure == strict || pinned == strict || pinned == insecure || created != 3 {
		t.Fatalf("backend client pools = strict %p insecure %p pinned %p created %d", strict, insecure, pinned, created)
	}

	app.closeBackendHTTPClients()
	if closed != 3 {
		t.Fatalf("closed idle transports = %d, want 3", closed)
	}
	if replacement := app.backendHTTPClient(backendTrust{}); replacement == strict || created != 4 {
		t.Fatalf("client cache was not reset after close: replacement %p created %d", replacement, created)
	}
}

func TestConfigureBackendSyncStoresTokenOutsideConfig(t *testing.T) {
	const token = "device-token-secret"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/devices" || r.Method != http.MethodPost {
			t.Fatalf("unexpected enrollment request %s %s", r.Method, r.URL.Path)
		}
		var req registerDeviceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.EnrollmentSecret != "enroll-secret" || req.Label != "desktop-test" {
			t.Fatalf("unexpected enrollment body: %#v", req)
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(registerDeviceResponse{
			SchemaVersion: "v1",
			DeviceID:      "device_desktop",
			Token:         token,
		})
	}))
	defer server.Close()
	app := newTestApp(t)

	status, err := app.ConfigureBackendSync(BackendSyncInput{
		Enabled:            true,
		BackendURL:         server.URL,
		EnrollmentSecret:   "enroll-secret",
		DeviceLabel:        "desktop-test",
		InsecureSkipVerify: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !status.Enabled || status.Status != "connected" || status.DeviceID != "device_desktop" {
		t.Fatalf("unexpected configured status: %#v", status)
	}
	config, savedToken, err := app.store.LoadSyncConnection(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), token) {
		t.Fatal("token leaked into serializable settings")
	}
	if savedToken != token {
		t.Fatal("backend token was not stored atomically with enrollment")
	}
	if strings.Contains(status.LastError, token) {
		t.Fatal("backend token leaked into sync status")
	}
}

// A server with its own certificate is reached with verification on, by the
// certificate the owner chose, rather than by skipping it (ADR-0055).
func TestAServerIsTrustedByTheCertificateTheOwnerChose(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(registerDeviceResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "synthetic-device-token"})
	}))
	defer server.Close()
	certificate := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
	input := BackendSyncInput{Enabled: true, BackendURL: server.URL, EnrollmentSecret: "synthetic-secret"}

	app := newTestApp(t)
	if _, err := app.ConfigureBackendSync(input); err == nil {
		t.Fatal("a self-signed server was enrolled without its certificate or skipping verification")
	}
	refused := input
	refused.ServerCertificate = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("synthetic")}))
	if _, err := app.ConfigureBackendSync(refused); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("a private key was taken for a certificate: %v", err)
	}

	input.ServerCertificate = certificate
	status, err := app.ConfigureBackendSync(input)
	if err != nil {
		t.Fatalf("the server's own certificate was not trusted: %v", err)
	}
	if status.ServerCertificate == nil || status.ServerCertificate.Fingerprint != tlstrust.Fingerprint(server.Certificate()) ||
		status.ServerCertificate.PEM != certificate || status.InsecureSkipVerify {
		t.Fatalf("status = %+v", status.ServerCertificate)
	}
	saved, _, err := app.store.LoadSyncConnection(context.Background())
	if err != nil || saved.ServerCertificate != certificate {
		t.Fatalf("the chosen certificate was not kept: %v", err)
	}
}

func TestConfigureBackendSyncWrongSecretFailsClosed(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "invalid enrollment secret", http.StatusForbidden)
	}))
	defer server.Close()
	app := newTestApp(t)

	status, err := app.ConfigureBackendSync(BackendSyncInput{
		Enabled:            true,
		BackendURL:         server.URL,
		EnrollmentSecret:   "wrong-secret",
		InsecureSkipVerify: true,
	})
	if err == nil {
		t.Fatal("wrong enrollment secret should fail")
	}
	if status.Enabled || status.Status != "off" {
		t.Fatalf("failed enrollment should not enable sync: %#v", status)
	}
	_, savedToken, err := app.store.LoadSyncConnection(context.Background())
	if err != nil || savedToken != "" {
		t.Fatal("failed enrollment persisted a credential")
	}

}

func TestConfigureBackendSyncRejectsInsecureRemoteTLS(t *testing.T) {
	app := newTestApp(t)

	_, err := app.ConfigureBackendSync(BackendSyncInput{
		Enabled:            true,
		BackendURL:         "https://example.com",
		EnrollmentSecret:   "enroll-secret",
		InsecureSkipVerify: true,
	})
	if err == nil || !strings.Contains(err.Error(), "on this computer can go without") {
		t.Fatalf("expected localhost-only TLS bypass error, got %v", err)
	}
}

func TestSyncNowPushesLocalRecordsOnceAndUsesBearerToken(t *testing.T) {
	const token = "push-token-secret"
	app := newTestApp(t)
	seedOneSleepEntry(t, app)
	pushes := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(registerDeviceResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: token})
		case "/v1/sync/push":
			pushes++
			if r.Header.Get("Authorization") != "Bearer "+token {
				t.Fatalf("missing bearer token: %q", r.Header.Get("Authorization"))
			}
			var req syncPushRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			encoded, _ := json.Marshal(req)
			if strings.Contains(string(encoded), token) {
				t.Fatal("token leaked into sync push body")
			}
			if len(req.Records) != 1 || req.Records[0].Kind != storage.SleepSyncKindObservation {
				t.Fatalf("unexpected pushed records: %#v", req.Records)
			}
			_ = json.NewEncoder(w).Encode(syncPushResponse{SchemaVersion: "v1", Cursor: int64(pushes), Accepted: len(req.Records)})
		case "/v1/sync/pull":
			writePullFixture(t, w, r, syncPullResponse{SchemaVersion: "v1", Cursor: 1, Records: []syncEnvelope{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	configureBackendForTest(t, app, server.URL)
	first, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != "connected" || first.PushedCount != 1 || first.PendingPushCount != 0 {
		t.Fatalf("unexpected first sync status: %#v", first)
	}
	second, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if second.Status != "connected" || second.PushedCount != 0 || pushes != 1 {
		t.Fatalf("second sync should be idempotent, status=%#v pushes=%d", second, pushes)
	}
}

func TestSyncNowSurfacesPushConflictWithoutCrashing(t *testing.T) {
	app := newTestApp(t)
	seedOneSleepEntry(t, app)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(registerDeviceResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "conflict-token"})
		case "/v1/sync/pull":
			writePullFixture(t, w, r, syncPullResponse{})
		case "/v1/sync/push":
			http.Error(w, "record id conflict", http.StatusConflict)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	configureBackendForTest(t, app, server.URL)
	status, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if status.Status != "error" || !strings.Contains(status.LastError, "changed on your server meanwhile") || status.PendingPushCount != 1 {
		t.Fatalf("conflict should be surfaced as sync status error: %#v", status)
	}
}

func TestSyncNowRecoversOwnAndRemoteRecordsWithoutEchoUploads(t *testing.T) {
	app := newTestApp(t)
	start := time.Date(2026, 3, 10, 5, 0, 0, 0, time.UTC)
	remoteObservation := testSyncObservation("obs_sleep_10", start)
	ownObservation := testSyncObservation("obs_sleep_11", start.Add(25*time.Hour))
	remoteCorrection := storage.SleepCorrectionRecord{
		CorrectionID:        "corr_sleep_10",
		TargetObservationID: remoteObservation.ObservationID,
		CreatedAt:           start.Add(9 * time.Hour),
		Reason:              storage.CorrectionReasonUserEdit,
		Changes:             storage.SleepCorrectionChanges{EndAt: timePtr(start.Add(8*time.Hour + 20*time.Minute))},
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(registerDeviceResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "pull-token"})
		case "/v1/sync/pull":
			writePullFixture(t, w, r, syncPullResponse{
				SchemaVersion: "v1",
				Cursor:        10,
				Records: []syncEnvelope{
					{Seq: 1, RecordID: remoteCorrection.CorrectionID, Kind: storage.SleepSyncKindCorrection, DeviceID: "phone_device", CreatedAt: remoteCorrection.CreatedAt, Payload: mustJSON(t, remoteCorrection)},
					{Seq: 2, RecordID: remoteObservation.ObservationID, Kind: storage.SleepSyncKindObservation, DeviceID: "phone_device", CreatedAt: remoteObservation.Provenance.RecordedAt, Payload: mustJSON(t, remoteObservation)},
					{Seq: 3, RecordID: ownObservation.ObservationID, Kind: storage.SleepSyncKindObservation, DeviceID: "device_desktop", CreatedAt: ownObservation.Provenance.RecordedAt, Payload: mustJSON(t, ownObservation)},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	configureBackendForTest(t, app, server.URL)
	first, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != "connected" || first.PulledCount != 3 || first.Cursor != 3 {
		t.Fatalf("unexpected first pull status: %#v", first)
	}
	store, err := app.requireStore()
	if err != nil {
		t.Fatal(err)
	}
	observations, err := store.ListSleepObservations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	corrections, err := store.ListSleepCorrections(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(observations) != 2 || observations[0].ObservationID != remoteObservation.ObservationID || len(corrections) != 1 {
		t.Fatalf("pulled records not inserted/deduped as expected: observations=%#v corrections=%#v", observations, corrections)
	}
	second, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if second.PulledCount != 0 {
		t.Fatalf("second pull should dedupe existing remote records: %#v", second)
	}
}

func TestPullRetainsOrphanCorrectionAndReportsWaitingForSource(t *testing.T) {
	app := newTestApp(t)
	start := time.Date(2026, 3, 12, 4, 0, 0, 0, time.UTC)
	// A correction whose target observation is absent everywhere (e.g. the user
	// hard-erased the observation locally): a permanent orphan for this device.
	orphanCorrection := storage.SleepCorrectionRecord{
		CorrectionID:        "corr_orphan_01",
		TargetObservationID: "obs_erased_01",
		CreatedAt:           start.Add(10 * time.Hour),
		Reason:              storage.CorrectionReasonUserEdit,
		Changes:             storage.SleepCorrectionChanges{EndAt: timePtr(start.Add(8 * time.Hour))},
	}
	liveObservation := testSyncObservation("obs_live_01", start)
	pulls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(registerDeviceResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "orphan-token"})
		case "/v1/sync/pull":
			pulls++
			if r.URL.Query().Get("since") != "0" && pulls > 1 {
				writePullFixture(t, w, r, syncPullResponse{SchemaVersion: "v1", Cursor: 7, Records: []syncEnvelope{}})
				return
			}
			writePullFixture(t, w, r, syncPullResponse{
				SchemaVersion: "v1",
				Cursor:        7,
				Records: []syncEnvelope{
					{Seq: 6, RecordID: liveObservation.ObservationID, Kind: storage.SleepSyncKindObservation, DeviceID: "phone_device", CreatedAt: liveObservation.Provenance.RecordedAt, Payload: mustJSON(t, liveObservation)},
					{Seq: 7, RecordID: orphanCorrection.CorrectionID, Kind: storage.SleepSyncKindCorrection, DeviceID: "phone_device", CreatedAt: orphanCorrection.CreatedAt, Payload: mustJSON(t, orphanCorrection)},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	configureBackendForTest(t, app, server.URL)
	status, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if status.Status != "error" || !strings.Contains(status.LastError, "waits for the rest of it") {
		t.Fatalf("orphan correction must remain visible as waiting: %#v", status)
	}
	if status.PulledCount != 1 || status.SkippedCount != 1 {
		t.Fatalf("expected 1 pulled + 1 skipped, got %#v", status)
	}
	if status.Cursor != 7 {
		t.Fatalf("cursor must advance past the orphan, got %d", status.Cursor)
	}
	// A second sync starts after the orphan and stays healthy (not wedged).
	second, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if second.Status != "error" || second.SkippedCount != 0 || second.Cursor != 7 {
		t.Fatalf("second sync should be clean: %#v", second)
	}
}

func TestBackendProposalsListAndCrossDeviceDecision(t *testing.T) {
	app := newTestApp(t)
	// The server knows the task by its id alone; its title stays here.
	tasks, err := app.AddTask(TaskInput{Title: "File taxes", DurationMinutes: 90})
	if err != nil {
		t.Fatal(err)
	}
	payload := mustJSON(t, map[string]any{
		"proposal_id": "proposal_abc123def456",
		"action_id":   "propose_place_task",
		"schedule_proposals": map[string]any{
			"schema_version":    "v1",
			"request_id":        "proposal_abc123def456",
			"generated_at":      "2026-03-12T10:00:00Z",
			"algorithm_version": "assistant-scheduler-v1",
			"proposals": []map[string]any{{
				"proposal_id": "proposal_abc123def456",
				"task_id":     tasks.Tasks[0].TaskID,
				"start_at":    "2026-03-12T15:00:00Z",
				"end_at":      "2026-03-12T16:30:00Z",
				"zone_id":     "America/New_York",
				"confidence":  map[string]any{"level": "medium", "reasons": []string{"scheduler"}},
				"explanation_codes": []string{
					"within_predicted_waking_window",
				},
			}},
			"unplaced": []any{},
		},
		"answer": "Queued for approval.",
	})
	var decisions []map[string]string
	var cursors []string
	decided := ""
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(registerDeviceResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "proposal-token"})
		case r.URL.Path == "/v1/proposals" && r.Method == http.MethodGet:
			cursors = append(cursors, r.URL.Query().Get("cursor"))
			record := map[string]any{
				"proposalId": "proposal_abc123def456",
				"actionId":   "propose_place_task",
				"deviceId":   "device_agent",
				"status":     "pending",
				"createdAt":  "2026-03-12T10:00:00Z",
				"updatedAt":  "2026-03-12T10:00:00Z",
				"expiresAt":  "2026-03-12T10:15:00Z",
				"payload":    json.RawMessage(payload),
			}
			if decided != "" {
				record["status"] = decided
			} else {
				record["decisionToken"] = "one-use-token"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"schema_version": "v1",
				"proposals":      []any{record},
				"pagination":     map[string]any{"limit": 50, "hasMore": true, "nextCursor": "opaque-next-page"},
			})
		case strings.HasSuffix(r.URL.Path, "/decision") && r.Method == http.MethodPost:
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			decisions = append(decisions, body)
			decided = body["decision"]
			_ = json.NewEncoder(w).Encode(map[string]any{"schema_version": "v1"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	configureBackendForTest(t, app, server.URL)
	list, err := app.GetBackendProposals()
	if err != nil {
		t.Fatal(err)
	}
	if list.Status != "ok" || len(list.Proposals) != 1 {
		t.Fatalf("unexpected proposal list: %#v", list)
	}
	if list.Pagination.Limit != 50 || !list.Pagination.HasMore || list.Pagination.NextCursor != "opaque-next-page" {
		t.Fatalf("proposal pagination metadata was not retained: %#v", list.Pagination)
	}
	nextPage, err := app.GetBackendProposalPage(BackendProposalPageInput{Cursor: list.Pagination.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if nextPage.Status != "ok" || len(nextPage.Proposals) != 1 {
		t.Fatalf("unexpected next proposal page: %#v", nextPage)
	}
	if len(cursors) != 2 || cursors[0] != "" || cursors[1] != "opaque-next-page" {
		t.Fatalf("proposal cursors = %#v", cursors)
	}
	proposal := list.Proposals[0]
	if proposal.Status != "pending" || proposal.DecisionToken != "one-use-token" {
		t.Fatalf("pending proposal should carry the decision token: %#v", proposal)
	}
	if proposal.Title != "File taxes" || proposal.Confidence != "Medium" {
		t.Fatalf("proposal should be humanized from the payload and named by the task's title: %#v", proposal)
	}
	if len(proposal.ReasonLabels) == 0 {
		t.Fatalf("proposal should carry reason labels: %#v", proposal)
	}

	// Declining needs nothing of this computer, so it shows the protocol
	// alone; approving writes a time, which backend_proposal_accept_test.go
	// covers.
	refreshed, err := app.DecideBackendProposal(BackendProposalDecisionInput{
		ProposalID: proposal.ProposalID,
		Decision:   "rejected",
		Token:      proposal.DecisionToken,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(decisions) != 1 || decisions[0]["decision"] != "rejected" || decisions[0]["token"] != "one-use-token" {
		t.Fatalf("decision endpoint payload = %#v", decisions)
	}
	if refreshed.Status != "ok" || len(refreshed.Proposals) != 1 || refreshed.Proposals[0].Status != "rejected" {
		t.Fatalf("refreshed list should show the decision: %#v", refreshed)
	}

	if _, err := app.DecideBackendProposal(BackendProposalDecisionInput{ProposalID: "x", Decision: "applied", Token: "t"}); err == nil {
		t.Fatal("invalid decision verbs must be rejected")
	}
	if _, err := app.GetBackendProposalPage(BackendProposalPageInput{}); err == nil {
		t.Fatal("empty proposal cursor must be rejected")
	}
}

func TestBackendProposalsOffWhenSyncDisabled(t *testing.T) {
	app := newTestApp(t)
	calls := 0
	previousClient := newBackendHTTPClient
	newBackendHTTPClient = func(backendTrust) *http.Client {
		return &http.Client{
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				calls++
				return nil, http.ErrServerClosed
			}),
		}
	}
	t.Cleanup(func() { newBackendHTTPClient = previousClient })

	list, err := app.GetBackendProposals()
	if err != nil {
		t.Fatal(err)
	}
	if list.Status != "off" || len(list.Proposals) != 0 || calls != 0 {
		t.Fatalf("sync-off proposals should be an offline no-op: %#v calls=%d", list, calls)
	}
}

func TestLocalHardDeletePropagatesErasureToBackend(t *testing.T) {
	app := newTestApp(t)
	var eraseRequests []syncEraseRequest
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(registerDeviceResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "erase-token"})
		case "/v1/sync/push":
			var req syncPushRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(syncPushResponse{SchemaVersion: "v1", Cursor: int64(len(req.Records)), Accepted: len(req.Records)})
		case "/v1/sync/erase":
			var req syncEraseRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			eraseRequests = append(eraseRequests, req)
			_ = json.NewEncoder(w).Encode(syncEraseResponse{SchemaVersion: "v1", Erased: len(req.RecordIDs), Tombstones: len(req.RecordIDs), Cursor: 5})
		case "/v1/sync/pull":
			writePullFixture(t, w, r, syncPullResponse{SchemaVersion: "v1", Cursor: 5, Records: []syncEnvelope{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	configureBackendForTest(t, app, server.URL)

	// Enter a real sleep episode and push it.
	added, err := app.AddSleepEntry(SleepEntryInput{
		StartLocal:     "2026-04-02T02:00",
		EndLocal:       "2026-04-02T10:00",
		ZoneID:         "UTC",
		Classification: "principal",
	})
	if err != nil {
		t.Fatal(err)
	}
	first, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if first.PushedCount != 1 || first.ErasuresPushed != 0 {
		t.Fatalf("first sync = %#v, want 1 pushed and no erasures", first)
	}

	// Hard-delete locally, then sync: the erasure must reach the backend.
	if err := app.DeleteSleepObservation(SleepDeleteInput{ObservationID: added.ObservationID, Confirmation: "DELETE"}); err != nil {
		t.Fatal(err)
	}
	second, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if second.ErasuresPushed != 1 || second.LastError != "" {
		t.Fatalf("second sync = %#v, want 1 erasure pushed", second)
	}
	if len(eraseRequests) != 1 || len(eraseRequests[0].RecordIDs) != 1 || eraseRequests[0].RecordIDs[0] != added.ObservationID {
		t.Fatalf("erase requests = %#v", eraseRequests)
	}
	// The outbox is cleared: a third sync sends nothing.
	third, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if third.ErasuresPushed != 0 || len(eraseRequests) != 1 {
		t.Fatalf("third sync should push no erasures: %#v (requests %d)", third, len(eraseRequests))
	}
}

func TestPulledTombstoneErasesLocalCopy(t *testing.T) {
	app := newTestApp(t)
	start := time.Date(2026, 4, 5, 3, 0, 0, 0, time.UTC)
	remoteObservation := testSyncObservation("obs_remote_01", start)
	tombstonePayload := mustJSON(t, syncTombstonePayload{RecordID: remoteObservation.ObservationID})
	phase := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(registerDeviceResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "tombstone-token"})
		case "/v1/sync/pull":
			if phase == 0 {
				writePullFixture(t, w, r, syncPullResponse{SchemaVersion: "v1", Cursor: 1, Records: []syncEnvelope{
					{Seq: 1, RecordID: remoteObservation.ObservationID, Kind: storage.SleepSyncKindObservation, DeviceID: "phone_device", CreatedAt: remoteObservation.Provenance.RecordedAt, Payload: mustJSON(t, remoteObservation)},
				}})
				return
			}
			writePullFixture(t, w, r, syncPullResponse{SchemaVersion: "v1", Cursor: 2, Records: []syncEnvelope{
				{Seq: 2, RecordID: remoteObservation.ObservationID, Kind: "tombstone", DeviceID: "phone_device", CreatedAt: start.Add(20 * time.Hour), Payload: tombstonePayload},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	configureBackendForTest(t, app, server.URL)

	// First sync inserts the remote record.
	first, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if first.PulledCount != 1 {
		t.Fatalf("first sync should insert the remote record: %#v", first)
	}
	store, err := app.requireStore()
	if err != nil {
		t.Fatal(err)
	}
	observations, err := store.ListSleepObservations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(observations) != 1 {
		t.Fatalf("expected the remote observation locally, got %d", len(observations))
	}

	// Second sync pulls the tombstone: the local copy is erased, and no
	// outbound erasure is re-enqueued (no loop).
	phase = 1
	second, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if second.TombstonesApplied != 1 || second.LastError != "" {
		t.Fatalf("second sync = %#v, want 1 tombstone applied", second)
	}
	observations, err = store.ListSleepObservations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(observations) != 0 {
		t.Fatalf("tombstone should erase the local copy, got %d observations", len(observations))
	}
	pending, err := store.PendingSyncErasures(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("tombstone application must not enqueue outbound erasures: %v", pending)
	}
}

func TestSyncedOverviewAndRhythmUseServerEstimateAndFallbackLocal(t *testing.T) {
	app := newTestApp(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(registerDeviceResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "projection-token"})
		case "/v1/overview":
			_ = json.NewEncoder(w).Encode(serverOverviewResponse{
				SchemaVersion:            "v1",
				Status:                   "estimated",
				CurrentEstimatedState:    "Likely awake from server",
				TimeSinceWake:            "5 hours",
				PredictedNextSleepWindow: "Tonight",
				DriftEstimate:            "+45 minutes per observed sleep cycle",
				Confidence:               "medium",
				ConfidenceReasons:        []string{"server estimate"},
				NextUsefulTaskWindow:     "Later today",
				SharingStatus:            "Server projection only",
				MedicationEvents:         []MedicationEventDTO{},
				FixtureMode:              false,
				Disclaimer:               disclaimer,
			})
		case "/v1/rhythm":
			_ = json.NewEncoder(w).Encode(serverRhythmResponse{
				SchemaVersion: "v1",
				Status:        "estimated",
				Projection: serverRhythmProjection(
					"Synced server actogram",
				),
			})
		default:
			http.NotFound(w, r)
		}
	}))

	configureBackendForTest(t, app, server.URL)
	overview, err := app.GetOverview()
	if err != nil {
		t.Fatal(err)
	}
	if overview.EstimateSource != "synced" || overview.CurrentEstimatedState != "Likely awake from server" {
		t.Fatalf("overview should come from server estimate: %#v", overview)
	}
	rhythm, err := app.GetRhythm()
	if err != nil {
		t.Fatal(err)
	}
	if rhythm.EstimateSource != "synced" || rhythm.ActogramSummary != "Synced server actogram" {
		t.Fatalf("rhythm should come from server estimate: %#v", rhythm)
	}

	server.Close()
	fallback, err := app.GetOverview()
	if err != nil {
		t.Fatal(err)
	}
	if fallback.EstimateSource != "local" || fallback.FixtureMode {
		t.Fatalf("unavailable backend should fall back to local estimate state: %#v", fallback)
	}
}

// The server leaves time zones out of the chart it sends. The window places now
// and the owner's disruptions by them, so once a server was connected the chart
// lost its now line and said that every disruption was outside the days shown.
func TestAChartFromTheServerIsInItsNightsTimeZones(t *testing.T) {
	app := newTestApp(t)
	seedSleepEntries(t, app, 20)
	here, err := app.GetRhythm()
	if err != nil || here.Status != "estimated" || here.Now.ZoneID == "" {
		t.Fatalf("this computer's own chart: %q in %q, %v", here.Status, here.Now.ZoneID, err)
	}
	sent := here
	sent.Now.ZoneID = ""
	sent.ObservedRows = slices.Clone(here.ObservedRows)
	for index := range sent.ObservedRows {
		sent.ObservedRows[index].ZoneID = ""
	}
	sent.ForecastRows = slices.Clone(here.ForecastRows)
	for index := range sent.ForecastRows {
		sent.ForecastRows[index].ZoneID = ""
	}
	sent.DriftPoints = slices.Clone(here.DriftPoints)
	for index := range sent.DriftPoints {
		sent.DriftPoints[index].ZoneID = ""
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(registerDeviceResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "projection-token"})
		case "/v1/rhythm":
			_ = json.NewEncoder(w).Encode(serverRhythmResponse{SchemaVersion: "v1", Status: "estimated", Projection: &sent})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	configureBackendForTest(t, app, server.URL)
	synced, err := app.GetRhythm()
	if err != nil || synced.EstimateSource != "synced" {
		t.Fatalf("the server's chart: %q, %v", synced.EstimateSource, err)
	}
	synced.EstimateSource = here.EstimateSource
	if !reflect.DeepEqual(synced, here) {
		t.Errorf("a chart by way of the server differs from this computer's own:\n%+v\n%+v", synced, here)
	}
}

func configureBackendForTest(t *testing.T, app *App, backendURL string) BackendSyncStatusDTO {
	t.Helper()
	status, err := app.ConfigureBackendSync(BackendSyncInput{
		Enabled:            true,
		BackendURL:         backendURL,
		EnrollmentSecret:   "enroll-secret",
		DeviceLabel:        "desktop-test",
		InsecureSkipVerify: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if status.Status != "connected" {
		t.Fatalf("backend sync did not connect: %#v", status)
	}
	return status
}

func seedOneSleepEntry(t *testing.T, app *App) {
	t.Helper()
	location, _ := time.LoadLocation(defaultZoneID)
	start := time.Date(2026, 3, 7, 22, 0, 0, 0, location)
	if _, err := app.AddSleepEntry(SleepEntryInput{
		StartLocal:     start.Format("2006-01-02T15:04"),
		EndLocal:       start.Add(8 * time.Hour).Format("2006-01-02T15:04"),
		ZoneID:         defaultZoneID,
		Classification: storage.SleepClassificationPrincipal,
	}); err != nil {
		t.Fatal(err)
	}
}

func testSyncObservation(id string, start time.Time) storage.SleepObservationRecord {
	return storage.SleepObservationRecord{
		ObservationID: id,
		Kind:          storage.SleepKindEpisode,
		StartAt:       start,
		EndAt:         start.Add(8 * time.Hour),
		ZoneID:        defaultZoneID,
		Sleep:         storage.SleepObservationDetails{Classification: storage.SleepClassificationPrincipal},
		Provenance: storage.SleepObservationProvenance{
			AcquisitionMethod: storage.ProvenanceAcquisitionManual,
			EvidenceStatus:    storage.ProvenanceEvidenceUserReported,
			RecordedAt:        start.Add(8*time.Hour + 5*time.Minute),
			SourceRecordID:    "remote-manual",
		},
	}
}

func serverRhythmProjection(summary string) *estimation.RhythmProjection {
	return &estimation.RhythmProjection{
		FixtureMode:     false,
		Status:          "estimated",
		ActogramSummary: summary,
		ObservedRows:    []estimation.RhythmBand{},
		ForecastRows:    []estimation.RhythmBand{},
		Now: estimation.RhythmNow{
			Label:     "now",
			Day:       "Mar 7",
			CivilDate: "2026-03-07",
			Hour:      12,
		},
		DriftTitle:      "Sleep-onset drift",
		SlopeLabel:      "+45 min per cycle",
		DriftConfidence: "Low",
		DriftSummary:    "Server estimate.",
		YMinHour:        0,
		YMaxHour:        24,
		DriftPoints:     []estimation.RhythmDriftPoint{},
	}
}

// A proposal for a task this computer does not hold names no task. The Plan
// page once showed "task_555ca22008a4590d" as the title of an assistant
// proposal, while the rail named the same task by its title.
func TestAProposalForATaskNotHeldHereNamesNoTask(t *testing.T) {
	record := backendProposalRecord{
		ActionID: "propose_place_task",
		Payload: mustJSON(t, map[string]any{"schedule_proposals": map[string]any{"proposals": []map[string]any{{
			"task_id": "task_555ca22008a4590d", "zone_id": "America/New_York",
			"start_at": "2026-10-25T22:30:00Z", "end_at": "2026-10-26T00:00:00Z",
		}}}}),
	}
	dto := backendProposalDTO(record, map[string]string{"task_other_01": "File taxes"})
	if dto.Title != "A task that is not on this computer" {
		t.Errorf("titled %q", dto.Title)
	}
	// The window words the time by these: "Tomorrow 6:30 – 8:00 PM".
	if dto.StartAt != "2026-10-25T22:30:00Z" || dto.EndAt != "2026-10-26T00:00:00Z" {
		t.Errorf("from %q to %q", dto.StartAt, dto.EndAt)
	}
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func timePtr(value time.Time) *time.Time {
	return &value
}

func TestTaskEditsPushRevisionsAndDeletePropagatesErasure(t *testing.T) {
	app := newTestApp(t)
	var pushedTaskIDs []string
	var eraseRequests []syncEraseRequest
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(registerDeviceResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "task-token"})
		case "/v1/sync/push":
			var req syncPushRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			for _, record := range req.Records {
				if record.Kind == "task" {
					pushedTaskIDs = append(pushedTaskIDs, record.RecordID)
				}
			}
			_ = json.NewEncoder(w).Encode(syncPushResponse{SchemaVersion: "v1", Cursor: 1, Accepted: len(req.Records)})
		case "/v1/sync/erase":
			var req syncEraseRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			eraseRequests = append(eraseRequests, req)
			_ = json.NewEncoder(w).Encode(syncEraseResponse{SchemaVersion: "v1", Erased: len(req.RecordIDs), Tombstones: len(req.RecordIDs), Cursor: 2})
		case "/v1/sync/pull":
			writePullFixture(t, w, r, syncPullResponse{SchemaVersion: "v1", Cursor: 2, Records: []syncEnvelope{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	configureBackendForTest(t, app, server.URL)

	// Add + sync: revision 1 is pushed once.
	list, err := app.AddTask(TaskInput{Title: "File paperwork", DurationMinutes: 45})
	if err != nil {
		t.Fatal(err)
	}
	taskID := list.Tasks[0].TaskID
	if _, err := app.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if len(pushedTaskIDs) != 1 || pushedTaskIDs[0] != taskID+"_r1" {
		t.Fatalf("pushed task records = %v", pushedTaskIDs)
	}
	// Idempotent: a second sync pushes nothing new.
	if _, err := app.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if len(pushedTaskIDs) != 1 {
		t.Fatalf("unchanged task re-pushed: %v", pushedTaskIDs)
	}

	// Edit + sync: exactly the new revision goes out.
	list, err = app.UpdateTask(TaskInput{TaskID: taskID, Revision: list.Tasks[0].Revision, Title: "File paperwork (rescoped)", DurationMinutes: 30})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if len(pushedTaskIDs) != 2 || pushedTaskIDs[1] != taskID+"_r2" {
		t.Fatalf("pushed task records after edit = %v", pushedTaskIDs)
	}

	// Delete + sync: both pushed revisions are erased server-side.
	list, err = app.DeleteTask(TaskActionInput{TaskID: taskID, Revision: list.Tasks[0].Revision})
	if err != nil {
		t.Fatal(err)
	}
	status, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if status.ErasuresPushed != 2 || status.LastError != "" {
		t.Fatalf("delete sync = %#v, want 2 erasures", status)
	}
	if len(eraseRequests) != 1 || len(eraseRequests[0].RecordIDs) != 2 {
		t.Fatalf("erase requests = %#v", eraseRequests)
	}
}

func TestPulledTaskRevisionsApplyLWWAndTombstoneDeletes(t *testing.T) {
	app := newTestApp(t)
	created := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	remote := storage.TaskRecord{
		TaskID: "phone_task", Title: "Call clinic", DurationMinutes: 20,
		Status: storage.TaskStatusOpen, CreatedAt: created, Revision: 2, UpdatedAt: created.Add(time.Hour),
	}
	stale := remote
	stale.Revision = 1
	stale.Title = "Old title"
	tombstonePayload := mustJSON(t, syncTombstonePayload{RecordID: "phone_task_r2", RecordKind: "task"})
	phase := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(registerDeviceResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "task-pull-token"})
		case "/v1/sync/pull":
			if phase == 0 {
				writePullFixture(t, w, r, syncPullResponse{SchemaVersion: "v1", Cursor: 2, Records: []syncEnvelope{
					{Seq: 1, RecordID: "phone_task_r2", Kind: "task", DeviceID: "phone_device", CreatedAt: remote.UpdatedAt, Payload: mustJSON(t, remote)},
					{Seq: 2, RecordID: "phone_task_r1", Kind: "task", DeviceID: "phone_device", CreatedAt: created, Payload: mustJSON(t, stale)},
				}})
				return
			}
			writePullFixture(t, w, r, syncPullResponse{SchemaVersion: "v1", Cursor: 3, Records: []syncEnvelope{
				{Seq: 3, RecordID: "phone_task_r2", Kind: "tombstone", DeviceID: "phone_device", CreatedAt: created.Add(2 * time.Hour), Payload: tombstonePayload},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	configureBackendForTest(t, app, server.URL)

	// Pull both revisions: LWW keeps revision 2; the stale one is skipped.
	first, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if first.PulledCount != 1 || first.SkippedCount != 1 {
		t.Fatalf("first sync = %#v, want 1 applied + 1 stale skipped", first)
	}
	list, err := app.ListTasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tasks) != 1 || list.Tasks[0].Title != "Call clinic" {
		t.Fatalf("tasks after pull = %#v", list.Tasks)
	}
	// The pulled task is not pushed back.
	store, err := app.requireStore()
	if err != nil {
		t.Fatal(err)
	}
	unpushed, err := store.UnpushedTaskSyncRecords(context.Background())
	if err != nil || len(unpushed) != 0 {
		t.Fatalf("pulled task queued for re-push: %+v %v", unpushed, err)
	}

	// Pull the tombstone: the task disappears, nothing is re-enqueued.
	phase = 1
	second, err := app.SyncNow()
	if err != nil {
		t.Fatal(err)
	}
	if second.TombstonesApplied != 1 || second.LastError != "" {
		t.Fatalf("second sync = %#v, want 1 tombstone applied", second)
	}
	list, err = app.ListTasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tasks) != 0 {
		t.Fatalf("tombstoned task still present: %#v", list.Tasks)
	}
	pending, err := store.PendingSyncErasures(context.Background())
	if err != nil || len(pending) != 0 {
		t.Fatalf("tombstone application must not enqueue erasures: %v %v", pending, err)
	}
}

// Found by comparing the assistant snapshot with Home: with sync on, Home's
// overview comes from the server, whose contract has no freshness verdict, so
// Home read every synced estimate as "cannot confirm how recent" and never
// said what was happening now, however fresh the records.
func TestSyncedOverviewCarriesThisComputersFreshnessVerdict(t *testing.T) {
	app := newTestApp(t)
	seedSleepEntriesEndingAt(t, app, 10, 2*time.Hour)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/devices":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(registerDeviceResponse{SchemaVersion: "v1", DeviceID: "device_desktop", Token: "projection-token"})
		case "/v1/overview":
			_ = json.NewEncoder(w).Encode(serverOverviewResponse{SchemaVersion: "v1", Status: "estimated",
				CurrentEstimatedState: "Likely awake", TimeSinceWake: "2 hours", MedicationEvents: []MedicationEventDTO{}, Disclaimer: disclaimer})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	configureBackendForTest(t, app, server.URL)
	overview, err := app.GetOverview()
	if err != nil {
		t.Fatal(err)
	}
	if overview.EstimateSource != "synced" || overview.Freshness.State != "current" || !overview.Freshness.Trusted {
		t.Fatalf("synced overview freshness = %+v (source %s)", overview.Freshness, overview.EstimateSource)
	}
}
