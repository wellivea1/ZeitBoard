package firewall

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	policyKey = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy`
	ruleName  = "ZeitBoard"
	about     = "Lets your phone and other computers on this network reach the ZeitBoard server on this computer."
)

// letIn has nothing to add here: Windows is asked.
func letIn(context.Context, int, []string) string { return "" }

func open(program string) bool {
	if switchedOff() {
		return true
	}
	return opens(rules(), program)
}

// switchedOff is Windows' own firewall being off everywhere, as another
// company's program leaves it.
func switchedOff() bool {
	for _, profile := range []string{"StandardProfile", "PublicProfile", "DomainProfile"} {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, policyKey+`\`+profile, registry.QUERY_VALUE)
		if err != nil {
			return false
		}
		on, _, err := key.GetIntegerValue("EnableFirewall")
		key.Close()
		if err != nil || on != 0 {
			return false
		}
	}
	return true
}

// rules are the firewall's, as Windows keeps them: anyone may read them.
func rules() []string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, policyKey+`\FirewallRules`, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer key.Close()
	names, err := key.ReadValueNames(-1)
	if err != nil {
		return nil
	}
	found := make([]string, 0, len(names))
	for _, name := range names {
		if rule, _, err := key.GetStringValue(name); err == nil {
			found = append(found, rule)
		}
	}
	return found
}

// opens reads rules such as "v2.33|Action=Allow|Active=TRUE|Dir=In|Protocol=6|
// LPort2_10=47115-47117|RA4=LocalSubnet|App=C:\…\ZeitBoard.exe|Name=ZeitBoard|".
// One that blocks the program counts for more than one that allows it, as it
// does for Windows.
func opens(rules []string, program string) bool {
	allowed := false
	for _, rule := range rules {
		fields := map[string]string{}
		for _, field := range strings.Split(rule, "|") {
			if name, value, found := strings.Cut(field, "="); found {
				fields[name] = value
			}
		}
		if !strings.EqualFold(fields["App"], program) || fields["Dir"] != "In" || fields["Active"] != "TRUE" {
			continue
		}
		switch {
		case fields["Action"] == "Block":
			return false
		case fields["Action"] == "Allow" && (fields["Protocol"] == "6" || fields["Protocol"] == ""): // TCP, or everything
			allowed = true
		}
	}
	return allowed
}

func ask(ctx context.Context, program string) error {
	return elevated(ctx, program, AllowFlag, func() bool { return open(program) })
}

func askToForget(ctx context.Context, program string) error {
	gone := func() bool { return !named(rules(), program) }
	if gone() {
		return nil
	}
	return elevated(ctx, program, ForgetFlag, gone)
}

// named says whether any rule is about the program.
func named(rules []string, program string) bool {
	for _, rule := range rules {
		if strings.Contains(strings.ToLower(rule), strings.ToLower("|App="+program+"|")) {
			return true
		}
	}
	return false
}

// elevated starts the program with an administrator's rights, which Windows asks
// about, and waits until what it was started for is done.
func elevated(ctx context.Context, program, flag string, done func() bool) error {
	started := make(chan error, 1)
	go func() {
		// The shell asks its question on a thread that keeps to one place.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err == nil {
			defer windows.CoUninitialize()
		}
		verb, _ := windows.UTF16PtrFromString("runas")
		file, err := windows.UTF16PtrFromString(program)
		if err != nil {
			started <- err
			return
		}
		arguments, _ := windows.UTF16PtrFromString(flag)
		started <- windows.ShellExecute(0, verb, file, arguments, nil, windows.SW_HIDE)
	}()
	select {
	case err := <-started:
		if errors.Is(err, windows.ERROR_CANCELLED) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return ErrRefused
		}
		if err != nil {
			return err
		}
	case <-ctx.Done():
		return ctx.Err()
	}
	// The program with the rights is another one. What it did is seen, not told.
	look := time.NewTicker(200 * time.Millisecond)
	defer look.Stop()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); {
		if done() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-look.C:
		}
	}
	return errors.New("the firewall did not change")
}

func allow(program string) error {
	// Whatever was said about the program before goes first: a No that Windows
	// kept as a rule would win over this one.
	_ = forget(program)
	for _, protocol := range []string{"TCP", "UDP"} {
		if err := netsh("add", "rule", "name="+ruleName, "description="+about, "dir=in", "action=allow", "program="+program,
			"protocol="+protocol, fmt.Sprintf("localport=%d-%d", firstPort, lastPort), "remoteip=localsubnet", "profile=any", "enable=yes"); err != nil {
			return err
		}
	}
	return nil
}

func forget(program string) error {
	return netsh("delete", "rule", "name=all", "dir=in", "program="+program)
}

func netsh(arguments ...string) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	command := exec.Command(filepath.Join(system, "netsh.exe"), append([]string{"advfirewall", "firewall"}, arguments...)...)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("netsh: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
