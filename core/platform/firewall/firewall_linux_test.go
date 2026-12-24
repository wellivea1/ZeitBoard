package firewall

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAFirewallThatMayKeepDevicesOutIsNamed(t *testing.T) {
	ufw := func(settings string) string {
		path := filepath.Join(t.TempDir(), "ufw.conf")
		if err := os.WriteFile(path, []byte(settings), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	none := filepath.Join(t.TempDir(), "ufw.conf")
	zone := func(target, ports string) string {
		return "FedoraWorkstation (default, active)\n  target: " + target + "\n  services: dhcpv6-client ssh\n  ports: " + ports + "\n  source-ports: \n"
	}
	const lets = "sudo firewall-cmd --add-port=47115/tcp"
	for name, trial := range map[string]struct {
		ufw  string
		zone string
		code int
		want string
	}{
		"nothing there":                {none, "", -1, ""},
		"ufw off":                      {ufw("# /etc/ufw/ufw.conf\nENABLED=no\nLOGLEVEL=low\n"), "", -1, ""},
		"ufw on":                       {ufw("# /etc/ufw/ufw.conf\nENABLED=yes\nLOGLEVEL=low\n"), "", -1, "sudo ufw allow 47115"},
		"firewalld lets a range in":    {none, zone("default", "1025-65535/udp 1025-65535/tcp"), 0, ""},
		"firewalld lets the port in":   {none, zone("default", "8080/tcp 47115/tcp"), 0, ""},
		"firewalld lets everything in": {none, zone("ACCEPT", ""), 0, ""},
		"firewalld lets others in":     {none, zone("default", "8080/tcp 47115/udp 50000-50010/tcp"), 0, lets},
		"firewalld lets nothing in":    {none, zone("default", ""), 0, lets},
		"firewalld will not say":       {none, "", mayNotBeAsked, lets},
		"firewalld is off":             {none, "", 252, ""},
	} {
		got := commandFor(47115, trial.ufw, func() (string, int) { return trial.zone, trial.code })
		if (got == "") != (trial.want == "") || !strings.HasPrefix(got, trial.want) {
			t.Errorf("%s gives %q", name, got)
		}
	}
}
