package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"non24.app/core/tlstrust"
)

// standingServer runs the server's real program on this computer alone, with its
// pages for other people turned on, and gives its address and a code to join it.
func standingServer(t *testing.T) (address, code string) {
	t.Helper()
	dir := t.TempDir()
	program := filepath.Join(dir, "zeitboardd")
	if runtime.GOOS == "windows" {
		program += ".exe"
	}
	build := exec.CommandContext(t.Context(), "go", "build", "-o", program, "./cmd/zeitboardd") //nolint:gosec // The server of this very repository.
	build.Dir = filepath.Join("..", "server")
	if said, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the server does not build: %v\n%s", err, said)
	}
	free, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address = "https://" + free.Addr().String()
	config, err := json.Marshal(map[string]any{
		"listenAddress": free.Addr().String(), "dataDir": "data", "dataKeyFile": "key",
		"portal": map[string]any{"enabled": true, "publicOrigin": address},
	})
	_ = free.Close()
	if err != nil {
		t.Fatal(err)
	}
	configPath, shown := filepath.Join(dir, "config.json"), filepath.Join(dir, "shown")
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	for path, content := range map[string][]byte{configPath: config, filepath.Join(dir, "key"): []byte(key)} {
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(shown, 0o700); err != nil {
		t.Fatal(err)
	}
	keepRunning(t, exec.Command(program, "-config", configPath)) //nolint:gosec // As above.
	waitFor(t, "the server's first answer", func() bool {
		conn, err := net.Dial("tcp4", strings.TrimPrefix(address, "https://"))
		if err == nil {
			_ = conn.Close()
		}
		return err == nil
	})
	keepRunning(t, exec.Command(program, "pair", "-config", configPath, "-into", shown)) //nolint:gosec // As above.
	waitFor(t, "a code's coming", func() bool {
		words, err := os.ReadFile(filepath.Join(shown, "code.txt"))
		code, _, _ = strings.Cut(string(words), "\r\n")
		return err == nil && code != ""
	})
	return address, code
}

// keepRunning runs a program until the test ends.
func keepRunning(t *testing.T, program *exec.Cmd) {
	t.Helper()
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = program.Process.Kill()
		_ = program.Wait()
	})
}

// Everything the window asks of a server, asked of the real one. This reads an
// answer strictly, so one with a part it does not know is refused whole. When
// the server began to say its version, the assistant stopped working with every
// server, and both sides' own tests passed.
func TestTheWindowUnderstandsItsServer(t *testing.T) {
	address, code := standingServer(t)
	app := newServingApp(t)
	seedSleepEntries(t, app, 9)
	devices, err := app.JoinServer(JoinServerInput{Code: code, Address: address})
	if err != nil || devices.Server != "elsewhere" || devices.Problem != "" || len(devices.Devices) != 1 {
		t.Fatalf("joined, the devices are %+v, %v", devices, err)
	}
	if syncRecoveryPeer(t, app).PushedCount != 9 {
		t.Fatal("the nights did not arrive")
	}
	if overview, err := app.GetOverview(); err != nil || overview.EstimateSource != "synced" {
		t.Errorf("Home comes from %q, %v", overview.EstimateSource, err)
	}
	if rhythm, err := app.GetRhythm(); err != nil || rhythm.EstimateSource != "synced" {
		t.Errorf("Rhythm comes from %q, %v", rhythm.EstimateSource, err)
	}
	if proposals, err := app.GetBackendProposals(); err != nil || proposals.Status != "ok" {
		t.Errorf("suggestions: %+v, %v", proposals, err)
	}
	if status, err := app.GetAssistantStatus(); err != nil || !status.Enabled || status.Message != "" {
		t.Errorf("the assistant: %+v, %v", status, err)
	}
	if connection, err := app.GetAssistantConnection(); err != nil || !connection.Reachable || connection.Message != "" {
		t.Errorf("signing in: %+v, %v", connection, err)
	}
	if reply, err := app.SendAssistantMessage(AssistantMessageInput{Message: "Could you help me with a synthetic plan?"}); err != nil || !reply.Available {
		t.Errorf("a message: %+v, %v", reply, err)
	}
	sharingIsUnderstood(t, app, address)
	if status, err := app.GetBackendSyncStatus(); err != nil || status.LastError != "" {
		t.Errorf("afterwards the connection says %+v, %v", status, err)
	}
}

func sharingIsUnderstood(t *testing.T, app *App, address string) {
	t.Helper()
	const passcode = "synthetic-passcode"
	made, err := app.CreateBackendShareLink(CreateShareLinkInput{Label: "A synthetic friend", Passcode: passcode, ExpiresInDays: 7,
		Grants: ShareGrantsDTO{WakingWindows: true, AllowRequests: true, AllowMessages: true, ReportedStatus: shareStatusNone}})
	if err != nil || made.Status != "ok" || made.Links.Status != "ok" || len(made.Links.Links) != 1 || !strings.HasPrefix(made.LinkURL, address+"/p/") {
		t.Fatalf("a link: %+v, %v", made, err)
	}
	link := made.Links.Links[0].ProfileID
	if page, err := app.PreviewBackendShareLink(ShareLinkActionInput{ProfileID: link}); err != nil || page.Status != "ok" {
		t.Errorf("its preview: %+v, %v", page.Message, err)
	}
	if links, err := app.UpdateBackendShareLink(ShareLinkGrantsInput{ProfileID: link, WakingWindows: true, SkippedDoses: true, ReportedStatus: shareStatusNone}); err != nil || links.Status != "ok" || !links.Links[0].Grants.SkippedDoses {
		t.Errorf("showing more: %+v, %v", links, err)
	}

	askForATime(t, app, made.LinkURL, address, passcode)
	requests, err := app.GetBackendVisitorRequests()
	if err != nil || requests.Status != "ok" || len(requests.Requests) != 1 {
		t.Fatalf("the requests: %+v, %v", requests, err)
	}
	asked := requests.Requests[0]
	if requests, err = app.ReplyToBackendVisitorRequest(VisitorMessageInput{ProposalID: asked.ProposalID, Message: "A synthetic answer"}); err != nil || requests.Status != "ok" || len(requests.Requests[0].Messages) == 0 {
		t.Errorf("an answer in words: %+v, %v", requests, err)
	}
	decided, err := app.DecideBackendVisitorRequest(DecideBackendVisitorRequestInput{ProposalID: asked.ProposalID, Decision: "approved", Token: asked.DecisionToken,
		StartAt: asked.WindowStartAt, EndAt: asked.WindowEndAt, Who: "A synthetic friend"})
	if err != nil || decided.Status != "ok" || !decided.DecisionRecorded || decided.DecisionNote != "" || decided.Requests[0].DecidedLabel == "" {
		t.Errorf("a yes: %+v, %v", decided, err)
	}
	if requests, err = app.EraseBackendVisitorThread(VisitorMessageInput{ProposalID: asked.ProposalID}); err != nil || requests.Status != "ok" {
		t.Errorf("without its messages: %+v, %v", requests, err)
	}

	if links, err := app.RevokeBackendShareLink(ShareLinkActionInput{ProfileID: link}); err != nil || links.Status != "ok" || links.Links[0].State != "revoked" {
		t.Errorf("revoked: %+v, %v", links, err)
	}
	if links, err := app.EraseBackendShareLink(ShareLinkActionInput{ProfileID: link, Confirmation: link}); err != nil || links.Status != "ok" || len(links.Links) != 0 {
		t.Errorf("deleted: %+v, %v", links, err)
	}
}

// askForATime opens a link as the person it was sent to does, in a browser of
// their own, and asks for an hour tomorrow.
func askForATime(t *testing.T, app *App, link, address, passcode string) {
	t.Helper()
	cfg, _, err := app.store.LoadSyncConnection(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	trusted, err := tlstrust.Config(cfg.ServerCertificate)
	if err != nil {
		t.Fatal(err)
	}
	cookies, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := &http.Client{Jar: cookies, Timeout: 20 * time.Second, Transport: &http.Transport{TLSClientConfig: trusted}}
	defer browser.CloseIdleConnections()
	open := func(method, to string, form url.Values) string {
		t.Helper()
		request, err := http.NewRequestWithContext(t.Context(), method, to, strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.Header.Set("Origin", address)
		response, err := browser.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		page, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("%s gives %d, %v\n%s", request.URL.Path, response.StatusCode, err, page)
		}
		return string(page)
	}
	open(http.MethodPost, link+"/session", url.Values{"passcode": {passcode}})
	form := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(open(http.MethodGet, link+"/requests", nil))
	if form == nil {
		t.Fatal("there is no form to ask with")
	}
	start := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Hour)
	sent := open(http.MethodPost, link+"/requests", url.Values{
		"csrf": {form[1]}, "zone_id": {"UTC"}, "handle": {"Sam"}, "message": {"A synthetic question"}, "duration_minutes": {"60"},
		"window_start": {start.Format("2006-01-02T15:04")}, "window_end": {start.Add(time.Hour).Format("2006-01-02T15:04")},
	})
	if !strings.Contains(sent, "Request sent") {
		t.Fatalf("the request was not taken:\n%s", sent)
	}
}
