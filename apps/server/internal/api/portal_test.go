package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"non24.app/core/recompute"
	"non24.app/server/internal/analysis"
	"non24.app/server/internal/portal"
	"non24.app/server/internal/portalbridge"
	"non24.app/server/internal/readmodel"
	"non24.app/server/internal/store"
)

var portalTestNow = time.Date(2026, 3, 5, 12, 0, 0, 0, time.UTC)

// TestSharingRoutesAbsentWithoutPortal keeps the owner surface off too. A
// daemon with the portal disabled exposes no sharing endpoints at all.
func TestSharingRoutesAbsentWithoutPortal(t *testing.T) {
	h := newTestHarness(t)
	token := h.registerDevice(t, "desktop")

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/v1/portal/profiles"},
		{http.MethodPost, "/v1/portal/profiles"},
		{http.MethodGet, "/v1/portal/profiles/abc/preview"},
		{http.MethodPost, "/v1/portal/profiles/abc/revoke"},
		{http.MethodPost, "/v1/portal/profiles/abc/erase"},
	}
	for _, route := range routes {
		status, body := h.request(t, route.method, route.path, token, "{}")
		if status != http.StatusNotFound {
			t.Errorf("%s %s status = %d body = %s, want 404 when the portal is disabled",
				route.method, route.path, status, body)
		}
	}
}

func newPortalHarness(t *testing.T) (*testHarness, *portal.Store) {
	t.Helper()
	portalStore, err := portal.Open(filepath.Join(t.TempDir(), "portal.db"), bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatalf("open portal store: %v", err)
	}
	t.Cleanup(func() { _ = portalStore.Close() })

	harness := newTestHarness(t, func(s *Server) {
		materializer := portalbridge.Materializer{
			Sleep:    readmodel.SleepReader{Store: s.store},
			Profiles: portalStore,
			Sink:     portalStore,
			Now:      func() time.Time { return portalTestNow },
		}
		// A real orchestrator on a fixed clock rather than a stub: publishing
		// goes through exactly one path in production, and a test that skipped
		// it would not exercise the one that ships. The worker's loop is not
		// started, so every run here is the synchronous one the handler makes.
		WithPortal(PortalConfig{
			Store:        portalStore,
			PublicOrigin: "https://share.example.test",
			Materializer: materializer,
			Requests: &portalbridge.RequestBridge{
				Portal:  portalStore,
				Private: s.store,
				Now:     func() time.Time { return portalTestNow },
			},
			Recompute: &recompute.Worker{
				Orchestrator: recompute.Orchestrator{
					Analysis: analysis.Portal{Materializer: materializer},
					Journal:  store.RecomputeJournal{Store: s.store},
				},
				Now: func() time.Time { return portalTestNow },
			},
		})(s)
	})
	return harness, portalStore
}

func TestSharingLifecycle(t *testing.T) {
	h, portalStore := newPortalHarness(t)
	token := h.registerDevice(t, "desktop")

	status, data := h.request(t, http.MethodPost, "/v1/portal/profiles", token,
		`{"label":"Mum","passcode":"long-enough-passcode","expiresInDays":30,"grants":{"wakingWindows":true,"allowRequests":false,"allowMessages":false}}`)
	if status != http.StatusCreated {
		t.Fatalf("create status = %d body = %s", status, data)
	}
	var created createPortalProfileResponse
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	if !strings.HasPrefix(created.LinkURL, "https://share.example.test/p/") {
		t.Errorf("link url = %q, want the configured public origin", created.LinkURL)
	}
	for _, phrase := range []string{"an hour or two", "not a screenshot"} {
		if !strings.Contains(created.Disclosure, phrase) {
			t.Errorf("disclosure does not mention %q: %q", phrase, created.Disclosure)
		}
	}

	linkToken := strings.TrimPrefix(created.LinkURL, "https://share.example.test/p/")
	if _, err := portalStore.ResolveLink(t.Context(), linkToken, portalTestNow); err != nil {
		t.Fatalf("issued link does not resolve: %v", err)
	}

	status, data = h.request(t, http.MethodGet, "/v1/portal/profiles", token, "")
	if status != http.StatusOK {
		t.Fatalf("list status = %d body = %s", status, data)
	}
	var list portalProfileListResponse
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Profiles) != 1 {
		t.Fatalf("profile count = %d, want 1", len(list.Profiles))
	}
	if list.Profiles[0].Label != "Mum" {
		t.Errorf("label = %q, want Mum", list.Profiles[0].Label)
	}
	if list.Profiles[0].State != "active" {
		t.Errorf("state = %q, want active", list.Profiles[0].State)
	}

	status, data = h.request(t, http.MethodPost, "/v1/portal/profiles/"+created.ProfileID+"/revoke", token, "{}")
	if status != http.StatusOK {
		t.Fatalf("revoke status = %d body = %s", status, data)
	}
	if _, err := portalStore.ResolveLink(t.Context(), linkToken, portalTestNow); err == nil {
		t.Error("link still resolves after revocation")
	}

	status, data = h.request(t, http.MethodPost, "/v1/portal/profiles/"+created.ProfileID+"/erase", token, "{}")
	if status != http.StatusOK {
		t.Fatalf("erase status = %d body = %s", status, data)
	}
	label, err := h.st.PortalLabel(t.Context(), created.ProfileID)
	if err != nil {
		t.Fatalf("read label: %v", err)
	}
	if label != "" {
		t.Errorf("private label survived erasure: %q", label)
	}

	// And the profile itself. Erasure used to revoke the link, clear its audit
	// and drop its label while leaving the row, so an "erased" link stayed in
	// the owner's list, revoked and nameless — which is not what erasing a
	// record means, and not what the handler said it did.
	profiles, err := portalStore.ListProfiles(t.Context(), portalTestNow)
	if err != nil {
		t.Fatalf("list portal profiles: %v", err)
	}
	for _, profile := range profiles {
		if profile.ID == created.ProfileID {
			t.Error("the erased share profile is still stored")
		}
	}
}

// TestSharingPreviewShowsTheRecipientsPageWithoutAVisit is portal-design
// section 10: the owner sees exactly the recipient's page, from the portal's
// template and the link's own projection, and checking it is not recorded as
// a visit.
func TestSharingPreviewShowsTheRecipientsPageWithoutAVisit(t *testing.T) {
	h, portalStore := newPortalHarness(t)
	token := h.registerDevice(t, "desktop")

	status, data := h.request(t, http.MethodPost, "/v1/portal/profiles", token,
		`{"label":"Mum","passcode":"long-enough-passcode","expiresInDays":30,"grants":{"wakingWindows":true,"allowRequests":true,"allowMessages":false}}`)
	if status != http.StatusCreated {
		t.Fatalf("create status = %d body = %s", status, data)
	}
	var created createPortalProfileResponse
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	status, data = h.request(t, http.MethodGet, "/v1/portal/profiles/"+created.ProfileID+"/preview", token, "")
	if status != http.StatusOK {
		t.Fatalf("preview status = %d body = %s", status, data)
	}
	var preview portalPreviewResponse
	if err := json.Unmarshal(data, &preview); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if preview.State != "active" || !strings.Contains(preview.HTML, `class="masthead"`) {
		t.Fatalf("preview = %+v", preview)
	}
	if strings.Contains(preview.HTML, "Mum") {
		t.Error("the owner's private label reached the recipient's page")
	}
	if strings.Contains(preview.HTML, strings.TrimPrefix(created.LinkURL, "https://share.example.test")) {
		t.Error("the preview carries the live link")
	}
	summaries, err := portalStore.SummarizeAccess(t.Context(), created.ProfileID, portalTestNow.Add(-time.Hour))
	if err != nil {
		t.Fatalf("summarize access: %v", err)
	}
	if len(summaries) != 0 {
		t.Errorf("previewing was recorded as a visit: %+v", summaries)
	}

	// A revoked link previews as the page its recipient now gets.
	if status, data := h.request(t, http.MethodPost, "/v1/portal/profiles/"+created.ProfileID+"/revoke", token, "{}"); status != http.StatusOK {
		t.Fatalf("revoke status = %d body = %s", status, data)
	}
	status, data = h.request(t, http.MethodGet, "/v1/portal/profiles/"+created.ProfileID+"/preview", token, "")
	if status != http.StatusOK {
		t.Fatalf("revoked preview status = %d body = %s", status, data)
	}
	if err := json.Unmarshal(data, &preview); err != nil {
		t.Fatalf("decode revoked preview: %v", err)
	}
	if preview.State != "revoked" || !strings.Contains(preview.HTML, "This link is no longer available.") {
		t.Errorf("revoked preview = %+v", preview)
	}

	if status, _ := h.request(t, http.MethodGet, "/v1/portal/profiles/prof_missing/preview", token, ""); status != http.StatusNotFound {
		t.Errorf("missing profile preview status = %d, want 404", status)
	}
}

// TestSharingLabelStaysOutOfPortalStore is the split-store invariant at the
// owner boundary: the recipient's name is the owner's data, not the portal's.
func TestSharingLabelStaysOutOfPortalStore(t *testing.T) {
	h, portalStore := newPortalHarness(t)
	token := h.registerDevice(t, "desktop")

	status, data := h.request(t, http.MethodPost, "/v1/portal/profiles", token,
		`{"label":"Dr Alvarez neurology","passcode":"long-enough-passcode","expiresInDays":7,"grants":{"wakingWindows":true,"allowRequests":false,"allowMessages":false}}`)
	if status != http.StatusCreated {
		t.Fatalf("create status = %d body = %s", status, data)
	}
	var created createPortalProfileResponse
	if err := json.Unmarshal(data, &created); err != nil {
		t.Fatal(err)
	}

	profiles, err := portalStore.ListProfiles(t.Context(), portalTestNow)
	if err != nil {
		t.Fatalf("list portal profiles: %v", err)
	}
	encoded, err := json.Marshal(profiles)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, []byte("Alvarez")) {
		t.Error("the private share label reached the portal store")
	}
	if created.ProfileID == "" {
		t.Error("no profile id was returned")
	}
}

func TestSharingRejectsWeakPasscode(t *testing.T) {
	h, _ := newPortalHarness(t)
	token := h.registerDevice(t, "desktop")

	status, _ := h.request(t, http.MethodPost, "/v1/portal/profiles", token,
		`{"label":"Short","passcode":"abc","expiresInDays":30,"grants":{"wakingWindows":true,"allowRequests":false,"allowMessages":false}}`)
	if status != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 for a short passcode", status)
	}
}

func TestSharingRejectsOverlongLifetime(t *testing.T) {
	h, _ := newPortalHarness(t)
	token := h.registerDevice(t, "desktop")

	status, _ := h.request(t, http.MethodPost, "/v1/portal/profiles", token,
		`{"label":"Forever","passcode":"long-enough-passcode","expiresInDays":400,"grants":{"wakingWindows":true,"allowRequests":false,"allowMessages":false}}`)
	if status != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 for a lifetime past the 90-day cap", status)
	}
}

func TestSharingRequiresDeviceAuth(t *testing.T) {
	h, _ := newPortalHarness(t)
	status, _ := h.request(t, http.MethodGet, "/v1/portal/profiles", "", "")
	if status != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 without a device token", status)
	}
}

// visitorRequestFixture creates a link that accepts requests, submits one
// directly through the portal store, and pumps it into the owner's queue.
func visitorRequestFixture(t *testing.T, h *testHarness, portalStore *portal.Store) visitorRequestDTO {
	t.Helper()
	ctx := t.Context()
	profileID, _ := portal.NewProfileID()
	linkToken, _ := portal.NewLinkToken()
	if err := portalStore.CreateProfile(ctx, portal.CreateProfileInput{
		ProfileID: profileID,
		Token:     linkToken,
		Passcode:  "long-enough-passcode",
		Grants:    portal.Grants{WakingWindows: true, AllowRequests: true},
		CreatedAt: portalTestNow,
		ExpiresAt: portalTestNow.Add(30 * 24 * time.Hour),
	}); err != nil {
		t.Fatalf("create profile: %v", err)
	}
	profile, err := portalStore.ResolveLink(ctx, linkToken, portalTestNow)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	session, err := portalStore.CreateSession(ctx, profile, portalTestNow)
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	if _, err := portalStore.CreateRequest(ctx, profile, session.Session, portal.RequestInput{
		WindowStart:     portalTestNow.Add(30 * time.Hour),
		WindowEnd:       portalTestNow.Add(34 * time.Hour),
		ZoneID:          "UTC",
		DurationMinutes: 60,
		Handle:          "Sam",
		Message:         "coffee?",
	}, false, portalTestNow); err != nil {
		t.Fatalf("create request: %v", err)
	}

	// The device must exist before the pump: a visitor has no device of their
	// own, so the proposal is filed against an enrolled one.
	token := h.registerDevice(t, "desktop")
	bridge := portalbridge.RequestBridge{Portal: portalStore, Private: h.st, Now: func() time.Time { return portalTestNow }}
	if err := bridge.Pump(ctx); err != nil {
		t.Fatalf("pump: %v", err)
	}

	status, data := h.request(t, http.MethodGet, "/v1/portal/requests", token, "")
	if status != http.StatusOK {
		t.Fatalf("list status = %d body = %s", status, data)
	}
	var listed visitorRequestListResponse
	if err := json.Unmarshal(data, &listed); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(listed.Requests) != 1 {
		t.Fatalf("visitor request count = %d, want 1", len(listed.Requests))
	}
	return listed.Requests[0]
}

func TestVisitorRequestListCarriesOwnerContextAndDisclosure(t *testing.T) {
	h, portalStore := newPortalHarness(t)
	entry := visitorRequestFixture(t, h, portalStore)

	if entry.Handle != "Sam" || entry.Message != "coffee?" {
		t.Errorf("the owner cannot see what was asked: %+v", entry)
	}
	if entry.DecisionToken == "" {
		t.Error("no one-use decision token was issued")
	}
	// The owner must be told what approving reveals before choosing.
	for _, phrase := range []string{"exact time", "never why"} {
		if !strings.Contains(entry.Disclosure, phrase) {
			t.Errorf("disclosure does not mention %q: %q", phrase, entry.Disclosure)
		}
	}
}

func TestVisitorRequestCannotBeDecidedByTheGenericRoute(t *testing.T) {
	h, portalStore := newPortalHarness(t)
	entry := visitorRequestFixture(t, h, portalStore)
	token := h.registerDevice(t, "desktop2")

	body := fmt.Sprintf(`{"decision":"approved","token":%q}`, entry.DecisionToken)
	status, data := h.request(t, http.MethodPost, "/v1/proposals/"+entry.ProposalID+"/decision", token, body)
	if status != http.StatusConflict {
		t.Fatalf("status = %d body = %s, want 409 so the slot rules cannot be skipped", status, data)
	}
}

func TestVisitorRequestApprovalRoundTrip(t *testing.T) {
	h, portalStore := newPortalHarness(t)
	entry := visitorRequestFixture(t, h, portalStore)
	token := h.registerDevice(t, "desktop2")

	outside := fmt.Sprintf(`{"decision":"approved","token":%q,"startAt":%q,"endAt":%q}`,
		entry.DecisionToken,
		portalTestNow.Add(40*time.Hour).Format(time.RFC3339),
		portalTestNow.Add(41*time.Hour).Format(time.RFC3339))
	if status, _ := h.request(t, http.MethodPost, "/v1/portal/requests/"+entry.ProposalID+"/decision", token, outside); status != http.StatusBadRequest {
		t.Errorf("a slot outside the window returned %d, want 400", status)
	}

	inside := fmt.Sprintf(`{"decision":"approved","token":%q,"startAt":%q,"endAt":%q}`,
		entry.DecisionToken,
		portalTestNow.Add(31*time.Hour).Format(time.RFC3339),
		portalTestNow.Add(32*time.Hour).Format(time.RFC3339))
	status, data := h.request(t, http.MethodPost, "/v1/portal/requests/"+entry.ProposalID+"/decision", token, inside)
	if status != http.StatusOK {
		t.Fatalf("approval status = %d body = %s", status, data)
	}

	// The decision must already have reached the visitor's view.
	ids, err := portalStore.ListRequestsForProfile(t.Context(), entry.ProfileID)
	if err != nil || len(ids) != 1 {
		t.Fatalf("list requests: %v", err)
	}
	request, err := portalStore.ReadRequest(t.Context(), entry.ProfileID, ids[0])
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if request.Status != portal.RequestApproved {
		t.Errorf("visitor-visible status = %q, want approved", request.Status)
	}
	if !request.DecidedStart.Equal(portalTestNow.Add(31 * time.Hour).UTC()) {
		t.Errorf("the visitor was told %v, not the chosen block", request.DecidedStart)
	}

	// The token is one-use, on this route too.
	if status, _ := h.request(t, http.MethodPost, "/v1/portal/requests/"+entry.ProposalID+"/decision", token, inside); status != http.StatusConflict {
		t.Errorf("replayed decision returned %d, want 409", status)
	}
}

func TestReviewRoutesScopeBeforePagingAndRejectForeignCursors(t *testing.T) {
	h, _ := newPortalHarness(t)
	device := h.registerDeviceFull(t, "desktop")
	for i := 0; i < 3; i++ {
		_, err := h.st.CreateVisitorProposal(t.Context(), store.VisitorRequestInput{PortalRequestID: fmt.Sprintf("request-%d", i), ProfileID: "synthetic-family", DeviceID: device.DeviceID, WindowStart: portalTestNow.Add(time.Hour), WindowEnd: portalTestNow.Add(3 * time.Hour), ZoneID: "UTC", CreatedAt: portalTestNow, ExpiresAt: portalTestNow.Add(2 * time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 105; i++ {
		_, err := h.st.CreateProposal(t.Context(), store.ProposalInput{ID: fmt.Sprintf("assistant_%d", i), ActionID: "propose_place_task", DeviceID: device.DeviceID, CreatedAt: portalTestNow, ExpiresAt: portalTestNow.Add(time.Hour), Payload: json.RawMessage(`{"synthetic":true}`), Audit: json.RawMessage(`{"source":"test"}`)})
		if err != nil {
			t.Fatal(err)
		}
	}
	status, body := h.request(t, http.MethodGet, "/v1/portal/requests?limit=2", device.Token, "")
	var first visitorRequestListResponse
	if status != http.StatusOK || json.Unmarshal(body, &first) != nil {
		t.Fatal("visitor list failed")
	}
	if len(first.Requests) != 2 || first.PendingCount != 3 || !first.Pagination.HasMore || first.NextExpiryAt == "" {
		t.Fatalf("visitor scope/pagination/count incorrect: %+v", first)
	}
	status, body = h.request(t, http.MethodGet, "/v1/portal/requests?limit=2&cursor="+first.Pagination.NextCursor, device.Token, "")
	var second visitorRequestListResponse
	if status != http.StatusOK || json.Unmarshal(body, &second) != nil || len(second.Requests) != 1 || second.Pagination.HasMore || second.PendingCount != 3 {
		t.Fatal("visitor continuation failed")
	}
	status, body = h.request(t, http.MethodGet, "/v1/proposals?limit=2", device.Token, "")
	var backend proposalListResponse
	if status != http.StatusOK || json.Unmarshal(body, &backend) != nil || backend.PendingCount != 105 || len(backend.Proposals) != 2 {
		t.Fatal("backend scope/count failed")
	}
	for _, record := range backend.Proposals {
		if record.ActionID == store.ActionVisitorRequest {
			t.Fatal("visitor leaked to generic queue")
		}
	}
	for _, path := range []string{"/v1/proposals?cursor=" + first.Pagination.NextCursor, "/v1/portal/requests?cursor=" + backend.Pagination.NextCursor} {
		status, _ := h.request(t, http.MethodGet, path, device.Token, "")
		if status != http.StatusBadRequest {
			t.Fatalf("foreign cursor accepted: %d", status)
		}
	}
}

// TestOwnerReadsAndAnswersAVisitorThread is P5-c on the owner's side: the
// request list carries its thread, the owner replies into it while it is
// open, the thread closes with the decision, and the owner can erase it.
func TestOwnerReadsAndAnswersAVisitorThread(t *testing.T) {
	h, portalStore := newPortalHarness(t)
	ctx := t.Context()
	profileID, _ := portal.NewProfileID()
	linkToken, _ := portal.NewLinkToken()
	if err := portalStore.CreateProfile(ctx, portal.CreateProfileInput{
		ProfileID: profileID, Token: linkToken, Passcode: "long-enough-passcode",
		Grants:    portal.Grants{WakingWindows: true, AllowRequests: true, AllowMessages: true},
		CreatedAt: portalTestNow, ExpiresAt: portalTestNow.Add(30 * 24 * time.Hour),
	}); err != nil {
		t.Fatalf("create profile: %v", err)
	}
	profile, err := portalStore.ResolveLink(ctx, linkToken, portalTestNow)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	session, err := portalStore.CreateSession(ctx, profile, portalTestNow)
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	created, err := portalStore.CreateRequest(ctx, profile, session.Session, portal.RequestInput{
		WindowStart: portalTestNow.Add(30 * time.Hour), WindowEnd: portalTestNow.Add(34 * time.Hour), ZoneID: "UTC",
	}, false, portalTestNow)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if _, err := portalStore.AppendMessage(ctx, profile, created.Request.ID, portal.AuthorVisitor, "Is Tuesday possible?", portalTestNow); err != nil {
		t.Fatalf("visitor message: %v", err)
	}
	token := h.registerDevice(t, "desktop")
	bridge := portalbridge.RequestBridge{Portal: portalStore, Private: h.st, Now: func() time.Time { return portalTestNow }}
	if err := bridge.Pump(ctx); err != nil {
		t.Fatalf("pump: %v", err)
	}

	list := func() visitorRequestDTO {
		t.Helper()
		status, data := h.request(t, http.MethodGet, "/v1/portal/requests", token, "")
		if status != http.StatusOK {
			t.Fatalf("list status = %d body = %s", status, data)
		}
		var listed visitorRequestListResponse
		if err := json.Unmarshal(data, &listed); err != nil || len(listed.Requests) != 1 {
			t.Fatalf("decode list: %v (%d)", err, len(listed.Requests))
		}
		return listed.Requests[0]
	}
	entry := list()
	if !entry.CanMessage || len(entry.Messages) != 1 || entry.Messages[0].Body != "Is Tuesday possible?" || entry.Messages[0].Author != portal.AuthorVisitor {
		t.Fatalf("thread in the list = %+v (can message %v)", entry.Messages, entry.CanMessage)
	}

	path := "/v1/portal/requests/" + entry.ProposalID
	if status, data := h.request(t, http.MethodPost, path+"/messages", token, `{"message":"Tuesday at 3 works."}`); status != http.StatusOK {
		t.Fatalf("reply status = %d body = %s", status, data)
	}
	if status, _ := h.request(t, http.MethodPost, path+"/messages", token, `{"message":"   "}`); status != http.StatusBadRequest {
		t.Errorf("empty reply status = %d, want 400", status)
	}
	entry = list()
	if len(entry.Messages) != 2 || entry.Messages[1].Author != portal.AuthorOwner {
		t.Fatalf("thread after the reply = %+v", entry.Messages)
	}
	visible, err := portalStore.ListMessages(ctx, profile.ID, created.Request.ID)
	if err != nil || len(visible) != 2 || visible[1].Body != "Tuesday at 3 works." {
		t.Fatalf("the visitor's thread = %+v (%v)", visible, err)
	}

	if status, data := h.request(t, http.MethodPost, path+"/decision", token,
		fmt.Sprintf(`{"decision":"rejected","token":%q}`, entry.DecisionToken)); status != http.StatusOK {
		t.Fatalf("decline status = %d body = %s", status, data)
	}
	if err := bridge.Pump(ctx); err != nil {
		t.Fatalf("pump decision: %v", err)
	}
	entry = list()
	if entry.CanMessage || len(entry.Messages) != 2 {
		t.Errorf("after the answer: can message %v, %d messages; want closed and still readable", entry.CanMessage, len(entry.Messages))
	}
	if status, _ := h.request(t, http.MethodPost, path+"/messages", token, `{"message":"one more"}`); status != http.StatusConflict {
		t.Errorf("reply after the answer status = %d, want 409", status)
	}

	if status, data := h.request(t, http.MethodPost, path+"/erase-thread", token, "{}"); status != http.StatusOK {
		t.Fatalf("erase status = %d body = %s", status, data)
	}
	if entry = list(); len(entry.Messages) != 0 {
		t.Errorf("messages after erasure = %d", len(entry.Messages))
	}
	if status, _ := h.request(t, http.MethodPost, "/v1/portal/requests/not-a-request/messages", token, `{"message":"hi"}`); status != http.StatusNotFound {
		t.Errorf("reply to an unknown request status = %d, want 404", status)
	}
}
