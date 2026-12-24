package firewall

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Most desktops on Linux let devices through, and there is no one way to ask
// those that do not. Where one may keep them out, the person is given the command.
func open(string) bool                          { return true }
func ask(context.Context, string) error         { return nil }
func allow(string) error                        { return nil }
func forget(string) error                       { return nil }
func askToForget(context.Context, string) error { return nil }

const (
	ufwSettings = "/etc/ufw/ufw.conf"
	firewalld   = "firewall-cmd"
	patience    = 3 * time.Second

	// firewalld runs, but does not talk to this account.
	mayNotBeAsked = 253
)

func letIn(ctx context.Context, port int, environment []string) string {
	return commandFor(port, ufwSettings, func() (string, int) {
		ctx, cancel := context.WithTimeout(ctx, patience)
		defer cancel()
		asked := exec.CommandContext(ctx, firewalld, "--list-all")
		asked.Env = environment
		said, err := asked.Output()
		var ended *exec.ExitError
		if errors.As(err, &ended) {
			return "", ended.ExitCode()
		} else if err != nil {
			return "", -1 // It is not there.
		}
		return string(said), 0
	})
}

func commandFor(port int, ufwSettings string, firewalldSays func() (zone string, code int)) string {
	// Whether ufw is on can be read by everyone, and what it lets through by nobody.
	if settings, err := os.ReadFile(ufwSettings); err == nil {
		for _, line := range strings.Split(string(settings), "\n") {
			if strings.EqualFold(strings.TrimSpace(line), "ENABLED=yes") {
				return fmt.Sprintf("sudo ufw allow %d", port)
			}
		}
	}
	if zone, code := firewalldSays(); code == mayNotBeAsked || code == 0 && !letsThrough(zone, port) {
		return fmt.Sprintf("sudo firewall-cmd --add-port=%d/tcp --add-port=%d/udp && sudo firewall-cmd --runtime-to-permanent", port, port)
	}
	return ""
}

// letsThrough reads firewalld's own description of a zone. Asked about one port
// it says No, even where a range has it, as Fedora's desktops do:
//
//	target: default
//	ports: 1025-65535/udp 1025-65535/tcp
func letsThrough(zone string, port int) bool {
	for _, line := range strings.Split(zone, "\n") {
		switch name, value, _ := strings.Cut(strings.TrimSpace(line), ":"); name {
		case "target":
			if strings.TrimSpace(value) == "ACCEPT" {
				return true
			}
		case "ports":
			for _, listed := range strings.Fields(value) {
				ports, kind, _ := strings.Cut(listed, "/")
				first, last, ranged := strings.Cut(ports, "-")
				if !ranged {
					last = first
				}
				from, errFrom := strconv.Atoi(first)
				to, errTo := strconv.Atoi(last)
				if kind == "tcp" && errFrom == nil && errTo == nil && from <= port && port <= to {
					return true
				}
			}
		}
	}
	return false
}
