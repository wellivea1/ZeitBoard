package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"non24.app/core/pairing"
	"non24.app/server/internal/store"
)

type testHost struct {
	joined  []netip.Addr
	changed int
	closed  bool
}

func (h *testHost) Self() pairing.ServerSelf {
	return pairing.ServerSelf{ID: "00112233aabbccdd", Name: "SHELF", Version: "0.1.0"}
}
func (h *testHost) Certificate() []byte { return []byte("synthetic certificate") }
func (h *testHost) Expect(context.Context) (int, []string, error) {
	if h.closed {
		return 0, nil, errors.New("synthetic: no network")
	}
	return 47115, []string{"192.168.1.24"}, nil
}
func (h *testHost) Joined(from netip.Addr) { h.joined = append(h.joined, from) }
func (h *testHost) Changed()               { h.changed++ }

type registeredDevice struct {
	DeviceID string
	Token    string
}

func (h *testHarness) registerDevice(t *testing.T, label string) string {
	t.Helper()
	return h.registerDeviceFull(t, label).Token
}

// registerDeviceFull connects a device as the first one of a server does: with
// a code made at the server itself.
func (h *testHarness) registerDeviceFull(t *testing.T, label string) registeredDevice {
	t.Helper()
	_, link, err := MakeCode(t.Context(), h.st, h.host, "America/New_York", time.Date(2026, 3, 5, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	status, data := h.join(t, string(link.Code), label, "computer")
	if status != http.StatusCreated {
		t.Fatalf("join status = %d body = %s", status, data)
	}
	var response pairing.JoinResponse
	if err := json.Unmarshal(data, &response); err != nil {
		t.Fatal(err)
	}
	if response.DeviceID == "" || response.Token == "" {
		t.Fatalf("join response has no token: %+v", response)
	}
	return registeredDevice{DeviceID: response.DeviceID, Token: response.Token}
}

func (h *testHarness) join(t *testing.T, code, label, kind string) (int, []byte) {
	t.Helper()
	body, err := json.Marshal(pairing.JoinRequest{Code: code, Label: label, Kind: kind})
	if err != nil {
		t.Fatal(err)
	}
	return h.request(t, http.MethodPost, "/v1/devices", "", string(body))
}

func (h *testHarness) openPairing(t *testing.T, token string) pairingResponse {
	t.Helper()
	status, body := h.request(t, http.MethodPost, "/v1/pairings", token, `{"homeZoneId":"Europe/Berlin"}`)
	var made pairingResponse
	if err := json.Unmarshal(body, &made); err != nil || status != http.StatusCreated {
		t.Fatalf("opening a pairing gave %d %s", status, body)
	}
	return made
}

func (h *testHarness) pairingState(t *testing.T, token, id string) pairingResponse {
	t.Helper()
	status, body := h.request(t, http.MethodGet, "/v1/pairings/"+id, token, "")
	var kept pairingResponse
	if err := json.Unmarshal(body, &kept); err != nil || status != http.StatusOK {
		t.Fatalf("reading a pairing gave %d %s", status, body)
	}
	return kept
}

func TestADeviceJoinsWithACodeThatWorksOnce(t *testing.T) {
	h := newTestHarness(t)
	computer := h.registerDeviceFull(t, "desktop")
	made := h.openPairing(t, computer.Token)
	link, err := pairing.ParseLink(made.Link)
	if err != nil || made.State != "waiting" || link.Port != 47115 || link.Hosts[0] != "192.168.1.24" ||
		made.Code != link.Code.Grouped() || !made.ExpiresAt.Equal(time.Date(2026, 3, 5, 12, 10, 0, 0, time.UTC)) {
		t.Fatalf("the code came as %+v, %v", made, err)
	}
	if state := h.pairingState(t, computer.Token, made.PairingID); state.State != "waiting" || state.Code != "" || state.Link != "" {
		t.Fatalf("a kept pairing shows %+v", state)
	}
	status, body := h.join(t, made.Code, "  Pixel   10 ", "phone")
	var joined pairing.JoinResponse
	if err := json.Unmarshal(body, &joined); err != nil || status != http.StatusCreated {
		t.Fatalf("joining gave %d %s", status, body)
	}
	if joined.HomeZoneID != "Europe/Berlin" || joined.Server != h.host.Self() {
		t.Fatalf("the phone was told %+v", joined)
	}
	if status, _ := h.request(t, http.MethodGet, "/v1/status", joined.Token, ""); status != http.StatusOK {
		t.Fatalf("the phone's token gave %d", status)
	}
	state := h.pairingState(t, computer.Token, made.PairingID)
	if state.State != "connected" || state.Device == nil || state.Device.Label != "Pixel 10" || state.Device.Kind != "phone" {
		t.Fatalf("the page that showed the code sees %+v", state)
	}
	if status, body := h.join(t, made.Code, "Another phone", "phone"); status != http.StatusForbidden {
		t.Fatalf("a used code gave %d %s", status, body)
	}
	if len(h.host.joined) != 2 || !h.host.joined[1].IsLoopback() || h.host.changed == 0 {
		t.Fatalf("the host heard %+v", h.host)
	}
}

func TestACodeEndsWhenItIsClosedOrRunsOut(t *testing.T) {
	h := newTestHarness(t)
	computer := h.registerDeviceFull(t, "desktop")
	closed := h.openPairing(t, computer.Token)
	if status, _ := h.request(t, http.MethodDelete, "/v1/pairings/"+closed.PairingID, computer.Token, ""); status != http.StatusNoContent {
		t.Fatalf("closing gave %d", status)
	}
	if status, _ := h.join(t, closed.Code, "Phone", "phone"); status != http.StatusForbidden {
		t.Fatalf("a closed code gave %d", status)
	}
	if status, _ := h.request(t, http.MethodGet, "/v1/pairings/"+closed.PairingID, computer.Token, ""); status != http.StatusNotFound {
		t.Fatalf("a closed code reads as %d", status)
	}
	// Made eleven minutes before the harness's clock.
	old, link, err := MakeCode(t.Context(), h.st, h.host, "", time.Date(2026, 3, 5, 11, 49, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := h.join(t, string(link.Code), "Phone", "phone"); status != http.StatusForbidden {
		t.Fatalf("a code that ran out gave %d", status)
	}
	if state := h.pairingState(t, computer.Token, old.ID); state.State != "ended" {
		t.Fatalf("a code that ran out reads as %+v", state)
	}
}

func TestWrongCodesAreStoppedAfterFive(t *testing.T) {
	h := newTestHarness(t)
	computer := h.registerDeviceFull(t, "desktop")
	made := h.openPairing(t, computer.Token)
	for i, code := range []string{"0000000000000000", "not a code", "", "ZZZZZZZZZZZZZZZZ", "0000 0000 0000 0001"} {
		if status, body := h.join(t, code, "Phone", "phone"); status != http.StatusForbidden {
			t.Fatalf("wrong code %d gave %d %s", i+1, status, body)
		}
	}
	if status, _ := h.join(t, made.Code, "Phone", "phone"); status != http.StatusTooManyRequests {
		t.Fatalf("after five wrong codes a right one gave %d", status)
	}
	// Someone else on the network is not held up by it, nor is this one for long.
	var tries wrongTries
	now, here, there := time.Now(), netip.MustParseAddr("192.168.1.7"), netip.MustParseAddr("192.168.1.8")
	for range mostWrongTries {
		tries.add(here, now)
	}
	if tries.allowed(here, now) || !tries.allowed(there, now) || !tries.allowed(here, now.Add(pairing.Lifetime)) {
		t.Fatal("the wrong device is held up, or for the wrong time")
	}
}

func TestJoiningAsksForANameAndAKind(t *testing.T) {
	h := newTestHarness(t)
	computer := h.registerDeviceFull(t, "desktop")
	made := h.openPairing(t, computer.Token)
	for _, bad := range []struct{ label, kind string }{{"", "phone"}, {"   ", "phone"}, {strings.Repeat("a", 81), "phone"}, {"Phone", ""}, {"Phone", "toaster"}} {
		if status, _ := h.join(t, made.Code, bad.label, bad.kind); status != http.StatusBadRequest {
			t.Errorf("%q as %q gave %d", bad.label, bad.kind, status)
		}
	}
	if status, _ := h.join(t, made.Code, "Phone", "phone"); status != http.StatusCreated {
		t.Fatalf("the code was spent on a device without a name: %d", status)
	}
}

func TestOnlyADeviceThatIsInMakesCodes(t *testing.T) {
	h := newTestHarness(t)
	if status, _ := h.request(t, http.MethodPost, "/v1/pairings", "", `{"homeZoneId":""}`); status != http.StatusUnauthorized {
		t.Fatalf("a stranger asking for a code got %d", status)
	}
	token := h.registerDevice(t, "desktop")
	if status, _ := h.request(t, http.MethodPost, "/v1/pairings", token, `{"homeZoneId":"Nowhere/Here"}`); status != http.StatusBadRequest {
		t.Fatalf("an unknown time zone gave %d", status)
	}
	h.host.closed = true
	if status, _ := h.request(t, http.MethodPost, "/v1/pairings", token, `{"homeZoneId":""}`); status != http.StatusServiceUnavailable {
		t.Fatalf("a server that nobody can reach gave %d", status)
	}
	if elsewhere, open, err := h.st.Awaits(t.Context(), time.Date(2026, 3, 5, 12, 0, 0, 0, time.UTC)); err != nil || elsewhere || !open.IsZero() {
		t.Fatalf("a code nobody was shown stays open: %v %v %v", elsewhere, open, err)
	}
	h.host.closed = false
	for range 20 {
		h.openPairing(t, token)
	}
	if status, _ := h.request(t, http.MethodPost, "/v1/pairings", token, `{"homeZoneId":""}`); status != http.StatusTooManyRequests {
		t.Fatalf("a twenty-first open code gave %d", status)
	}
}

func TestDevicesAreListedRenamedAndRemoved(t *testing.T) {
	h := newTestHarness(t)
	first, second := h.registerDeviceFull(t, "desktop"), h.registerDeviceFull(t, "phone")
	if status, body := h.request(t, http.MethodPut, "/v1/devices/"+first.DeviceID, second.Token, `{"label":" Home  PC "}`); status != http.StatusOK {
		t.Fatalf("renaming gave %d %s", status, body)
	}
	if status, _ := h.request(t, http.MethodPut, "/v1/devices/"+first.DeviceID, second.Token, `{"label":"  "}`); status != http.StatusBadRequest {
		t.Fatalf("no name gave %d", status)
	}
	status, body := h.request(t, http.MethodGet, "/v1/devices", first.Token, "")
	var list struct {
		Server  pairing.ServerSelf `json:"server"`
		Devices []store.Device     `json:"devices"`
	}
	if err := json.Unmarshal(body, &list); err != nil || status != http.StatusOK || len(list.Devices) != 2 {
		t.Fatalf("the list gave %d %s", status, body)
	}
	if got := list.Devices[0]; got.Label != "Home PC" || got.Kind != "computer" || !got.Here || got.LastSeenAt == nil || list.Server.Name != "SHELF" {
		t.Fatalf("the list shows %+v on %+v", got, list.Server)
	}
	if status, body = h.request(t, http.MethodPost, "/v1/devices/"+second.DeviceID+"/revoke", first.Token, ""); status != http.StatusOK {
		t.Fatalf("removing gave %d %s", status, body)
	}
	if status, _ = h.request(t, http.MethodGet, "/v1/status", second.Token, ""); status != http.StatusUnauthorized {
		t.Fatalf("a removed device's token gave %d", status)
	}
	if status, _ = h.request(t, http.MethodPost, "/v1/devices/"+second.DeviceID+"/revoke", first.Token, ""); status != http.StatusNotFound {
		t.Fatalf("removing it again gave %d", status)
	}
	if status, _ = h.request(t, http.MethodPut, "/v1/devices/"+second.DeviceID, first.Token, `{"label":"Back"}`); status != http.StatusNotFound {
		t.Fatalf("renaming a removed device gave %d", status)
	}
}
