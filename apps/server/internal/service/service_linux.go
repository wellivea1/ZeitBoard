package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// Name is what systemd calls the unit, and the account it runs as.
	Name = "zeitboardd"

	notAdministrator = "Setting the server up needs an administrator. Put sudo in front, and try again."

	account     = "zeitboard"
	programPath = "/usr/local/bin/zeitboardd"
	unitPath    = "/etc/systemd/system/zeitboardd.service"
	dataRoot    = "/var/lib/zeitboard"
)

func root() string { return dataRoot }

// unit gives the server its own folder and the network, and nothing else.
const unit = `[Unit]
Description=ZeitBoard server: keeps your phone and computers in step
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=` + programPath + ` -config ` + dataRoot + `/` + configName + `
User=` + account + `
Group=` + account + `
StateDirectory=zeitboard
StateDirectoryMode=0700
UMask=0077
Restart=on-failure
RestartSec=5
CapabilityBoundingSet=
NoNewPrivileges=yes
LockPersonality=yes
PrivateDevices=yes
PrivateTmp=yes
ProtectClock=yes
ProtectControlGroups=yes
ProtectHome=yes
ProtectHostname=yes
ProtectKernelLogs=yes
ProtectKernelModules=yes
ProtectKernelTunables=yes
ProtectSystem=strict
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
SystemCallArchitectures=native

[Install]
WantedBy=multi-user.target
`

func setup(ctx context.Context) error {
	if os.Geteuid() != 0 {
		return ErrNotAdministrator
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return ErrUnsupported
	}
	if err := placeProgram(); err != nil {
		return failed("put the program in "+filepath.Dir(programPath), err)
	}
	if err := makeAccount(ctx); err != nil {
		return err
	}
	if err := os.MkdirAll(dataRoot, 0o700); err != nil {
		return failed("make the server's folder", err)
	}
	if err := makeFiles(dataRoot); err != nil {
		return failed("write the server's files", err)
	}
	if err := usable(dataRoot); err != nil {
		return err
	}
	if err := giveTo(account, dataRoot); err != nil {
		return failed("give the server its folder", err)
	}
	if err := os.WriteFile(unitPath, []byte(unit), 0o644); err != nil { //nolint:gosec // Everyone may read a unit.
		return failed("write the unit", err)
	}
	for _, arguments := range [][]string{{"daemon-reload"}, {"enable", Name}, {"restart", Name}} {
		if err := run(ctx, "systemctl", arguments...); err != nil {
			return failed("have systemd run the server", err)
		}
	}
	// It is running once it stays so for a moment.
	time.Sleep(2 * time.Second)
	if err := run(ctx, "systemctl", "is-active", "--quiet", Name); err != nil {
		return errors.New("The server did not start. \"journalctl -u " + Name + "\" says why.")
	}
	return nil
}

// placeProgram copies this program to where the unit starts it, where only an
// administrator can change it.
func placeProgram() error {
	here, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(here); err == nil {
		here = resolved
	}
	if here == programPath {
		return nil
	}
	from, err := os.Open(here)
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := os.CreateTemp(filepath.Dir(programPath), ".zeitboardd-*")
	if err != nil {
		return err
	}
	defer os.Remove(to.Name())
	if _, err := io.Copy(to, from); err != nil {
		_ = to.Close()
		return err
	}
	if err := errors.Join(to.Chmod(0o755), to.Close()); err != nil {
		return err
	}
	return os.Rename(to.Name(), programPath)
}

func makeAccount(ctx context.Context) error {
	if _, err := user.Lookup(account); err == nil {
		return nil
	}
	if err := run(ctx, "useradd", "--system", "--user-group", "--no-create-home", "--home-dir", dataRoot, "--shell", "/usr/sbin/nologin", account); err != nil {
		return failed("make an account for the server", err)
	}
	return nil
}

func numbers(name string) (uid, gid int, err error) {
	found, err := user.Lookup(name)
	if err != nil {
		return 0, 0, err
	}
	uid, uidErr := strconv.Atoi(found.Uid)
	gid, gidErr := strconv.Atoi(found.Gid)
	return uid, gid, errors.Join(uidErr, gidErr)
}

func actAsServer() error {
	if os.Geteuid() != 0 {
		return nil
	}
	uid, gid, err := numbers(account)
	if err != nil {
		return err
	}
	if err := syscall.Setgroups(nil); err != nil {
		return err
	}
	if err := syscall.Setgid(gid); err != nil {
		return err
	}
	return syscall.Setuid(uid)
}

func giveTo(name, folder string) error {
	uid, gid, err := numbers(name)
	if err != nil {
		return err
	}
	return filepath.WalkDir(folder, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(path, uid, gid)
	})
}

func remove(ctx context.Context, records bool) error {
	if os.Geteuid() != 0 {
		return ErrNotAdministrator
	}
	_, err := os.Stat(unitPath)
	found := err == nil
	if found {
		if err := run(ctx, "systemctl", "disable", "--now", Name); err != nil {
			return failed("stop the server", err)
		}
		if err := os.Remove(unitPath); err != nil {
			return failed("take the unit away", err)
		}
		if err := run(ctx, "systemctl", "daemon-reload"); err != nil {
			return failed("tell systemd", err)
		}
		_ = os.Remove(programPath)
	}
	if records {
		if err := os.RemoveAll(dataRoot); err != nil {
			return failed("delete the server's records", err)
		}
		if _, err := user.Lookup(account); err == nil {
			_ = run(ctx, "userdel", account)
		}
		return nil
	}
	if !found {
		return ErrNotSetUp
	}
	return nil
}

func run(ctx context.Context, name string, arguments ...string) error {
	command := exec.CommandContext(ctx, name, arguments...)
	command.Env = append(os.Environ(), "LC_ALL=C")
	var said bytes.Buffer
	command.Stdout, command.Stderr = &said, &said
	if err := command.Run(); err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(arguments, " "), err, strings.TrimSpace(said.String()))
	}
	return nil
}
