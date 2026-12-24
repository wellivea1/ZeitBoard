// Package mcptest talks to a connector as an assistant's program does: over the
// standard streams of a process of its own. For tests of the real connectors.
package mcptest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	protocol = "2025-11-25"
	patience = 30 * time.Second
)

// Session is one assistant's conversation with a connector.
type Session struct {
	t      testing.TB
	in     io.WriteCloser
	lines  chan []byte
	last   int
	errors *log
}

type log struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *log) Write(data []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(data)
}

func (l *log) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

// Start runs a connector and greets it. It has to end by itself when the test
// closes its input.
func Start(t testing.TB, program string, env ...string) *Session {
	t.Helper()
	command := exec.Command(program) //nolint:gosec // The test names it.
	command.Env = append(os.Environ(), env...)
	session := &Session{t: t, lines: make(chan []byte), errors: &log{}}
	command.Stderr = session.errors
	out, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if session.in, err = command.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	read := make(chan struct{})
	go func() {
		defer close(read)
		defer close(session.lines)
		reader := bufio.NewReader(out)
		for {
			line, err := reader.ReadBytes('\n')
			if len(line) > 0 {
				session.lines <- line
			}
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		_ = session.in.Close()
		stuck := time.AfterFunc(patience, func() { _ = command.Process.Kill() })
		for range session.lines {
			t.Error("the connector said more than it was asked")
		}
		<-read
		if err := command.Wait(); err != nil {
			t.Errorf("the connector ended with %v: %s", err, session.errors)
		}
		if !stuck.Stop() {
			t.Error("the connector went on without its input")
		}
	})
	var greeted struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	session.ask("initialize", map[string]any{"protocolVersion": protocol, "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "zeitboard-test", "version": "1"}}, &greeted)
	if greeted.ProtocolVersion != protocol {
		t.Fatalf("it speaks MCP %q", greeted.ProtocolVersion)
	}
	session.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	return session
}

func (s *Session) send(message map[string]any) {
	s.t.Helper()
	data, err := json.Marshal(message)
	if err != nil {
		s.t.Fatal(err)
	}
	if _, err := s.in.Write(append(data, '\n')); err != nil {
		s.t.Fatalf("%v: %s", err, s.errors)
	}
}

func (s *Session) ask(method string, params, into any) {
	s.t.Helper()
	s.last++
	s.send(map[string]any{"jsonrpc": "2.0", "id": s.last, "method": method, "params": params})
	select {
	case line, open := <-s.lines:
		if !open {
			s.t.Fatalf("it ended without an answer to %s: %s", method, s.errors)
		}
		var answer struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(line, &answer); err != nil || answer.ID != s.last || len(answer.Error) > 0 {
			s.t.Fatalf("%s was answered with %s, %v", method, line, err)
		}
		if err := json.Unmarshal(answer.Result, into); err != nil {
			s.t.Fatalf("%s: %v", method, err)
		}
	case <-time.After(patience):
		s.t.Fatalf("no answer to %s: %s", method, s.errors)
	}
}

var decides = regexp.MustCompile(`approve|apply|decide|accept`)

// Offers holds the connector to its tools: those that have to be there, and none
// that decides anything for the owner.
func (s *Session) Offers(wanted ...string) {
	s.t.Helper()
	var listed struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	s.ask("tools/list", map[string]any{}, &listed)
	offered := map[string]bool{}
	for _, tool := range listed.Tools {
		offered[tool.Name] = true
		if decides.MatchString(tool.Name) {
			s.t.Errorf("%s decides for the owner", tool.Name)
		}
	}
	for _, name := range wanted {
		if !offered[name] {
			s.t.Errorf("there is no %s", name)
		}
	}
}

// Try uses a tool and says whether it worked. What it gives back must never
// carry what an approval is made with.
func (s *Session) Try(name string, arguments map[string]any, into any) bool {
	s.t.Helper()
	var result struct {
		IsError bool `json:"isError"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		Structured json.RawMessage `json:"structuredContent"`
	}
	if arguments == nil {
		arguments = map[string]any{}
	}
	s.ask("tools/call", map[string]any{"name": name, "arguments": arguments}, &result)
	for _, part := range result.Content {
		if strings.Contains(part.Text, "decisionToken") || strings.Contains(part.Text, "decision_token") {
			s.t.Fatalf("%s hands out an approval token", name)
		}
	}
	if result.IsError {
		if len(result.Content) > 0 {
			s.t.Logf("%s: %s", name, result.Content[0].Text)
		}
		return false
	}
	if into != nil {
		if err := json.Unmarshal(result.Structured, into); err != nil {
			s.t.Fatalf("%s gave %s: %v", name, result.Structured, err)
		}
	}
	return true
}

// Use is Try for a tool that has to work.
func (s *Session) Use(name string, arguments map[string]any, into any) {
	s.t.Helper()
	if !s.Try(name, arguments, into) {
		s.t.Fatalf("%s does not work", name)
	}
}
