package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"non24.app/core/mcptest"
	"non24.app/server/internal/daemon"
	"non24.app/server/internal/mcp"
)

const asConnector = "ZEITBOARD_TEST_AS_CONNECTOR"

// The tests start this very program again, as the connector.
func TestMain(m *testing.M) {
	if os.Getenv(asConnector) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

type server struct {
	config, address string
	stop            chan struct{}
	done            chan error
}

func newServer(t *testing.T) *server {
	t.Helper()
	dir := t.TempDir()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	made := &server{config: filepath.Join(dir, "config.json"), address: listener.Addr().String()}
	_ = listener.Close()
	config, err := json.Marshal(map[string]string{"listenAddress": made.address, "dataDir": "data", "dataKeyFile": "key"})
	if err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string][]byte{
		filepath.Join(dir, "key"): []byte(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))), made.config: config,
	} {
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	made.start(t)
	t.Cleanup(func() { made.end(t) })
	return made
}

func (s *server) start(t *testing.T) {
	t.Helper()
	s.stop, s.done = make(chan struct{}), make(chan error, 1)
	go func() { s.done <- daemon.Serve(s.config, s.stop) }()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if conn, err := net.Dial("tcp4", s.address); err == nil {
			_ = conn.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the server does not answer")
		}
	}
}

func (s *server) end(t *testing.T) {
	t.Helper()
	close(s.stop)
	if err := <-s.done; err != nil {
		t.Error(err)
	}
}

// An assistant joins with a code, reads, suggests and never decides, and its
// session carries on when the server is started again.
func TestAnAssistantUsesTheServer(t *testing.T) {
	running := newServer(t)
	waiting, err := daemon.OpenPairing(t.Context(), running.config)
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	env := []string{asConnector + "=1", mcp.EnvConnectionFile + "=" + filepath.Join(t.TempDir(), "connection.json"), mcp.EnvTotalCallBudget + "=200"}
	connect := exec.Command(program, append(append([]string{"connect"}, strings.Fields(waiting.Link.Code.Grouped())...), running.address)...)
	connect.Env = append(os.Environ(), env...)
	if said, err := connect.CombinedOutput(); err != nil || !strings.Contains(string(said), "Connected to "+waiting.Name) {
		t.Fatalf("connecting said %q, %v", said, err)
	}
	if err := waiting.Close(); err != nil {
		t.Fatal(err)
	}

	assistant := mcptest.Start(t, program, env...)
	assistant.Offers("get_status", "get_overview", "get_rhythm", "list_proposals", "propose_place_task")
	for _, facts := range []string{"get_status", "get_overview", "get_rhythm"} {
		assistant.Use(facts, nil, nil)
	}
	now := time.Now().UTC()
	at := func(hours int) string { return now.Add(time.Duration(hours) * time.Hour).Format(time.RFC3339) }
	type proposals struct {
		Result    string `json:"result"`
		Proposals []struct {
			ID     string `json:"proposalId"`
			Status string `json:"status"`
		} `json:"proposals"`
	}
	var suggested, listed proposals
	assistant.Use("propose_place_task", map[string]any{
		"target": map[string]any{"task_id": "task_smoke_check"},
		"context": map[string]any{
			"zone_id": "UTC", "now": at(0),
			"tasks":        []any{map[string]any{"task_id": "task_smoke_check", "duration_minutes": 30, "minimum_confidence": "low"}},
			"availability": []any{map[string]any{"kind": "predicted_wake", "start_at": at(1), "end_at": at(9), "zone_id": "UTC", "confidence": "medium"}},
		},
	}, &suggested)
	if suggested.Result != "proposal_pending" || len(suggested.Proposals) != 1 || suggested.Proposals[0].Status != "pending" {
		t.Fatalf("a suggestion does not wait for the owner: %+v", suggested)
	}
	assistant.Use("list_proposals", nil, &listed)
	if len(listed.Proposals) != 1 || listed.Proposals[0].ID != suggested.Proposals[0].ID {
		t.Fatalf("it is not listed: %+v", listed)
	}

	running.end(t)
	if assistant.Try("get_status", nil, nil) {
		t.Fatal("a server that is off answers")
	}
	running.start(t)
	assistant.Use("get_overview", nil, nil)
}
