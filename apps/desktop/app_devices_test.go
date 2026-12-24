package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"non24.app/core/pairing"
	storage "non24.app/core/storage/sqlite"
)

// newServingApp is a ZeitBoard whose own server is stopped with the test.
func newServingApp(t *testing.T) *App {
	t.Helper()
	app := newTestApp(t)
	t.Cleanup(app.stopOwnServer)
	return app
}

func openPairingForTest(t *testing.T, app *App) PairingDTO {
	t.Helper()
	made, err := app.OpenPairing()
	if err != nil || made.State != "waiting" || made.Blocked {
		t.Fatalf("a code came as %+v, %v", made, err)
	}
	return made
}

// joinLike connects a device to app's own server as a phone or another
// computer does.
func joinLike(t *testing.T, app *App, kind string) pairing.Connection {
	t.Helper()
	made := openPairingForTest(t, app)
	link, err := pairing.ParseLink(made.Code)
	if err != nil {
		t.Fatal(err)
	}
	server, err := app.ownServer()
	if err != nil {
		t.Fatal(err)
	}
	link.Hosts, link.Port, err = splitAddress(server.URL())
	if err != nil {
		t.Fatal(err)
	}
	joined, err := pairing.Join(t.Context(), link, pairing.Device{Label: "Pixel 10", Kind: kind})
	if err != nil {
		t.Fatal(err)
	}
	return joined
}

func splitAddress(address string) ([]string, int, error) {
	host, port, err := pairing.ParseAddress(address)
	return []string{host}, port, err
}

// Until something needs a server, nothing listens and nothing is made.
func TestNothingRunsUntilADeviceIsConnected(t *testing.T) {
	app := newServingApp(t)
	seedOneSleepEntry(t, app)
	for _, look := range []func() error{
		func() error { _, err := app.GetOverview(); return err },
		func() error { _, err := app.SyncNow(); return err },
		func() error { _, err := app.GetAssistantConnection(); return err },
		func() error { _, err := app.GetBackendShareLinks(); return err },
	} {
		if err := look(); err != nil {
			t.Fatal(err)
		}
	}
	devices, err := app.GetDevices()
	if err != nil || devices.Server != "none" || len(devices.Devices) != 1 || !devices.Devices[0].ThisComputer || devices.Devices[0].Name != computerName() {
		t.Fatalf("the devices are %+v, %v", devices, err)
	}
	dir, err := app.ownServerDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); app.ownServerRunning != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a server was made that nothing asked for: %v", err)
	}
}

// Adding a phone starts ZeitBoard's own server, connects this computer to it,
// and shows a code. The phone gets what is recorded here, and the home zone.
func TestAddingAPhoneNeedsNothingTyped(t *testing.T) {
	app := newServingApp(t)
	seedOneSleepEntry(t, app)
	made := openPairingForTest(t, app)
	if !regexp.MustCompile(`^([0-9A-HJKMNP-TV-Z]{4} ){3}[0-9A-HJKMNP-TV-Z]{4}$`).MatchString(made.Code) || made.QRCode.Size == 0 || !strings.HasPrefix(made.QRCode.Path, "M0 0h7") {
		t.Fatalf("the code is %q, drawn %d wide", made.Code, made.QRCode.Size)
	}
	if ends, err := time.Parse(time.RFC3339, made.ExpiresAt); err != nil || time.Until(ends) < 9*time.Minute {
		t.Fatalf("it ends %s", made.ExpiresAt)
	}
	phone := joinLike(t, app, pairing.KindPhone)
	if phone.ServerName != computerName() || phone.HomeZoneID != defaultZoneID {
		t.Fatalf("the phone was told %+v", phone)
	}
	if status := syncRecoveryPeer(t, app); !status.Here || status.PushedCount != 1 {
		t.Fatalf("in step as %+v", status)
	}
	devices, err := app.GetDevices()
	if err != nil || devices.Server != "here" || len(devices.Devices) != 2 || !devices.Devices[0].ThisComputer || devices.Problem != "" {
		t.Fatalf("the devices are %+v, %v", devices, err)
	}
	if shown := devices.Devices[1]; shown.Name != "Pixel 10" || shown.Kind != "phone" || shown.LastSeenAt == "" {
		t.Fatalf("the phone is listed as %+v", shown)
	}
	// What this computer shows is worked out here, not asked of itself.
	overview, err := app.GetOverview()
	if err != nil || overview.EstimateSource != "local" {
		t.Fatalf("Home comes from %q, %v", overview.EstimateSource, err)
	}
	if devices, err = app.RenameDevice(DeviceInput{ID: devices.Devices[0].ID, Name: "  Home  PC "}); err != nil || devices.Devices[0].Name != "Home PC" || devices.ServerName != "Home PC" {
		t.Fatalf("renamed: %+v, %v", devices, err)
	}
	if devices, err = app.RemoveDevice(DeviceInput{ID: devices.Devices[1].ID}); err != nil || len(devices.Devices) != 1 {
		t.Fatalf("removed: %+v, %v", devices, err)
	}
}

func TestACodeComesWithTheWayPastAFirewall(t *testing.T) {
	previous := letDevicesIn
	t.Cleanup(func() { letDevicesIn = previous })
	letDevicesIn = func(_ context.Context, port int, _ []string) string { return fmt.Sprintf("let in %d", port) }
	app := newServingApp(t)
	made := openPairingForTest(t, app)
	server, err := app.ownServer()
	if err != nil {
		t.Fatal(err)
	}
	_, port, err := splitAddress(server.URL())
	if err != nil || made.LetIn != fmt.Sprintf("let in %d", port) {
		t.Fatalf("the server answers on port %d, and the command is %q, %v", port, made.LetIn, err)
	}
}

func TestThePageThatShowsACodeSeesWhoCame(t *testing.T) {
	app := newServingApp(t)
	made := openPairingForTest(t, app)
	link, err := pairing.ParseLink(made.Code)
	if err != nil {
		t.Fatal(err)
	}
	if waiting, err := app.GetPairing(PairingInput{ID: made.ID}); err != nil || waiting.State != "waiting" || waiting.Code != "" {
		t.Fatalf("still waiting: %+v, %v", waiting, err)
	}
	server, err := app.ownServer()
	if err != nil {
		t.Fatal(err)
	}
	if link.Hosts, link.Port, err = splitAddress(server.URL()); err != nil {
		t.Fatal(err)
	}
	if _, err := pairing.Join(t.Context(), link, pairing.Device{Label: "Pixel 10", Kind: pairing.KindPhone}); err != nil {
		t.Fatal(err)
	}
	if came, err := app.GetPairing(PairingInput{ID: made.ID}); err != nil || came.State != "connected" || came.Device == nil || came.Device.Name != "Pixel 10" {
		t.Fatalf("after the phone came: %+v, %v", came, err)
	}
	unused := openPairingForTest(t, app)
	if err := app.ClosePairing(PairingInput{ID: unused.ID}); err != nil {
		t.Fatal(err)
	}
	if gone, err := app.GetPairing(PairingInput{ID: unused.ID}); err != nil || gone.State != "ended" {
		t.Fatalf("after closing: %+v, %v", gone, err)
	}
}

// Two computers keep in step through the server of one of them, by its real
// API and store: a correction made on one and a deletion on the other.
func TestTwoComputersStayInStep(t *testing.T) {
	home, laptop := newServingApp(t), newServingApp(t)
	seedOneSleepEntry(t, home)
	made := openPairingForTest(t, home)
	server, err := home.ownServer()
	if err != nil {
		t.Fatal(err)
	}
	syncRecoveryPeer(t, home)
	devices, err := laptop.JoinServer(JoinServerInput{Code: strings.ToLower(made.Code), Address: server.URL()})
	if err != nil || devices.Server != "elsewhere" || devices.ServerName != computerName() || len(devices.Devices) != 2 {
		t.Fatalf("the laptop sees %+v, %v", devices, err)
	}
	if syncRecoveryPeer(t, laptop).PulledCount < 1 {
		t.Fatal("the laptop did not get the night")
	}
	ctx := context.Background()
	sources, err := laptop.store.ListSleepObservations(ctx)
	if err != nil || len(sources) != 1 {
		t.Fatalf("the laptop has %d nights, %v", len(sources), err)
	}
	end := sources[0].EndAt.Add(-time.Minute)
	correction := storage.SleepCorrectionRecord{CorrectionID: newLocalID("cor_synthetic"), TargetObservationID: sources[0].ObservationID, CreatedAt: time.Now().UTC(), Reason: storage.CorrectionReasonUserEdit, Changes: storage.SleepCorrectionChanges{EndAt: &end}}
	if err := laptop.store.AppendSleepCorrection(ctx, correction); err != nil {
		t.Fatal(err)
	}
	syncRecoveryPeer(t, laptop)
	syncRecoveryPeer(t, home)
	if corrections, err := home.store.ListSleepCorrections(ctx); err != nil || len(corrections) != 1 {
		t.Fatalf("the correction did not arrive: %d, %v", len(corrections), err)
	}
	if err := home.store.DeleteSleepObservation(ctx, sources[0].ObservationID); err != nil {
		t.Fatal(err)
	}
	syncRecoveryPeer(t, home)
	syncRecoveryPeer(t, laptop)
	if remaining, err := laptop.store.ListSleepObservations(ctx); err != nil || len(remaining) != 0 {
		t.Fatalf("the deleted night is still on the laptop: %d, %v", len(remaining), err)
	}
	// Leaving ends the connection on both sides, and joining again does not
	// bring back what was deleted.
	if devices, err = laptop.LeaveServer(); err != nil || devices.Server != "none" {
		t.Fatalf("after leaving: %+v, %v", devices, err)
	}
	if devices, err = home.GetDevices(); err != nil || len(devices.Devices) != 1 {
		t.Fatalf("the laptop is still listed: %+v, %v", devices, err)
	}
	made = openPairingForTest(t, home)
	if _, err := laptop.JoinServer(JoinServerInput{Code: made.Code, Address: server.URL()}); err != nil {
		t.Fatal(err)
	}
	syncRecoveryPeer(t, laptop)
	if remaining, err := laptop.store.ListSleepObservations(ctx); err != nil || len(remaining) != 0 {
		t.Fatalf("joining again brought back %d deleted nights, %v", len(remaining), err)
	}
}

// Moving to a server of its own brings everything along, what the phone sent
// included, and leaves no second copy behind.
func TestMovingToAnotherServerLeavesNothingBehind(t *testing.T) {
	app, other := newServingApp(t), newServingApp(t)
	phone := joinLike(t, app, pairing.KindPhone)
	seedOneSleepEntry(t, app)
	sendNightLikeAPhone(t, app, phone)
	made := openPairingForTest(t, other)
	server, err := other.ownServer()
	if err != nil {
		t.Fatal(err)
	}
	own := openPairingForTest(t, app)
	if _, err := app.JoinServer(JoinServerInput{Code: own.Code}); err == nil || !strings.Contains(err.Error(), "this computer's own code") {
		t.Fatalf("its own code gave %v", err)
	}
	devices, err := app.JoinServer(JoinServerInput{Code: made.Code, Address: server.URL()})
	if err != nil || devices.Server != "elsewhere" {
		t.Fatalf("after moving: %+v, %v", devices, err)
	}
	dir, err := app.ownServerDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) || app.ownServerRunning != nil {
		t.Fatalf("the earlier server is still there: %v", err)
	}
	syncRecoveryPeer(t, app)
	syncRecoveryPeer(t, other)
	if nights, err := other.store.ListSleepObservations(context.Background()); err != nil || len(nights) != 2 {
		t.Fatalf("%d of 2 nights came along, %v", len(nights), err)
	}
}

// sendNightLikeAPhone uploads one night with the phone's own token.
func sendNightLikeAPhone(t *testing.T, app *App, phone pairing.Connection) {
	t.Helper()
	source := newTestApp(t)
	location, _ := time.LoadLocation(defaultZoneID)
	start := time.Date(2026, 3, 9, 23, 0, 0, 0, location)
	if _, err := source.AddSleepEntry(SleepEntryInput{StartLocal: start.Format("2006-01-02T15:04"), EndLocal: start.Add(7 * time.Hour).Format("2006-01-02T15:04"), ZoneID: defaultZoneID}); err != nil {
		t.Fatal(err)
	}
	pending, err := source.store.PendingSleepSyncRecords(t.Context(), 10)
	if err != nil || len(pending) != 1 {
		t.Fatal(err)
	}
	record := syncPushRecord{RecordID: pending[0].RecordID, Kind: pending[0].Kind, CreatedAt: pending[0].CreatedAt.UTC(), Payload: pending[0].Payload}
	client := app.newDesktopBackendClient(backendSyncConfig{BackendURL: phone.URL, ServerCertificate: phone.Certificate}, phone.Token)
	var answer syncPushResponse
	if err := client.postJSON(t.Context(), "/v1/sync/push", syncPushRequest{SchemaVersion: "v1", Records: []syncPushRecord{record}}, &answer); err != nil || answer.Accepted != 1 {
		t.Fatalf("the phone's night: %+v, %v", answer, err)
	}
}

// The server's folder can be lost, in a restored backup for instance. The next
// sync makes a new one and connects this computer again, without a word.
func TestALostServerFolderIsMadeAgain(t *testing.T) {
	app := newServingApp(t)
	seedOneSleepEntry(t, app)
	openPairingForTest(t, app)
	syncRecoveryPeer(t, app)
	app.stopOwnServer()
	dir, err := app.ownServerDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if status := syncRecoveryPeer(t, app); status.PushedCount != 1 || status.Status != "connected" {
		t.Fatalf("after losing its folder: %+v", status)
	}
}

func TestAServerThatMovedIsFoundAgain(t *testing.T) {
	app := newServingApp(t)
	peer := newRecoveryPeer(t)
	enrollRecoveryPeer(t, app, peer)
	cfg, token, err := app.store.LoadSyncConnection(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	right := cfg.BackendURL
	cfg.BackendURL, cfg.ServerID = "https://127.0.0.1:1", "00112233aabbccdd"
	if err := app.store.SaveSyncEnrollment(t.Context(), cfg, token); err != nil {
		t.Fatal(err)
	}
	looked := 0
	previous := findServerAgain
	t.Cleanup(func() { findServerAgain = previous })
	findServerAgain = func(_ context.Context, joined pairing.Connection) (string, error) {
		looked++
		if joined.ServerID != "00112233aabbccdd" || joined.Certificate != cfg.ServerCertificate {
			t.Errorf("looked for %+v", joined)
		}
		if looked == 1 {
			return right, nil
		}
		return "", pairing.ErrNotFound
	}
	if status := syncRecoveryPeer(t, app); status.Status != "connected" {
		t.Fatalf("the moved server was not followed: %+v", status)
	}
	// Gone altogether, it is looked for now and then, not with every sync.
	peer.server.Close()
	for range 3 {
		if status, err := app.SyncNow(); err != nil || status.LastError == "" {
			t.Fatalf("a server that is gone gave %+v, %v", status, err)
		}
	}
	if looked != 1 {
		t.Fatalf("looked %d times within ten minutes", looked)
	}
}

func TestOnlyTheAppStartsNoServer(t *testing.T) {
	previous := chosenAtInstall
	chosenAtInstall = func() string { return runsApp }
	t.Cleanup(func() { chosenAtInstall = previous })
	app := newServingApp(t)
	if devices, err := app.GetDevices(); err != nil || !devices.AppOnly {
		t.Fatalf("set up for only the app, it says %+v, %v", devices, err)
	}
	if _, err := app.OpenPairing(); err == nil || !strings.Contains(err.Error(), "Connect this computer to your ZeitBoard server first") {
		t.Fatalf("a code without a server gave %v", err)
	}
	if app.ownServerRunning != nil {
		t.Fatal("it started a server")
	}
	devices, err := app.UseThisComputer()
	if err != nil || devices.AppOnly {
		t.Fatalf("after choosing this computer: %+v, %v", devices, err)
	}
	openPairingForTest(t, app)
	if devices, err = app.GetDevices(); err != nil || devices.Server != "here" || devices.AppOnly {
		t.Fatalf("then: %+v, %v", devices, err)
	}
}

func TestSharingNeedsAServerOthersCanReach(t *testing.T) {
	app := newServingApp(t)
	openPairingForTest(t, app)
	links, err := app.GetBackendShareLinks()
	if err != nil || links.Status != "off" || !strings.Contains(links.Message, "Settings › Devices") {
		t.Fatalf("with ZeitBoard's own server, sharing says %+v, %v", links, err)
	}
	requests, err := app.GetBackendVisitorRequests()
	if err != nil || requests.Status != "off" {
		t.Fatalf("and requests %+v, %v", requests, err)
	}
}
