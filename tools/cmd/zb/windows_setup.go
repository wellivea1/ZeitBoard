package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// buildSetup makes ZeitBoard-Setup.exe, the one file people download for
// Windows. The setup of a computer that only serves is inside it.
func (t *tool) buildSetup() error {
	if runtime.GOOS != "windows" {
		return errors.New("the setup file is made on Windows")
	}
	if err := each(func() error { return t.buildDesktop(true) }, t.buildServer, t.buildNotices); err != nil {
		return err
	}
	programs := []string{"apps/desktop/build/bin/ZeitBoard.exe", "apps/desktop/build/bin/zeitboard-local-mcp.exe", "apps/server/bin/zeitboardd.exe"}
	for i, program := range programs {
		programs[i] = filepath.Join(t.root, filepath.FromSlash(program))
	}
	if err := t.sign(programs...); err != nil {
		return err
	}
	version, err := t.version()
	if err != nil {
		return err
	}
	return t.compileSetup(version, "dist")
}

// buildLaterSetup makes the same file again, calling itself a far later one, so
// that an update can be tried.
func (t *tool) buildLaterSetup() error {
	return t.compileSetup("99.0.0", filepath.Join("dist", "later"))
}

func (t *tool) compileSetup(version, folder string) error {
	compiler, err := t.inno()
	if err != nil {
		return err
	}
	place := t.in("installer/windows")
	options := append([]string{"/Q", "/DVersion=" + version}, signedBy(signer())...)
	// The second carries what the first makes.
	if err := place.run(compiler, append(options, "server.iss")...); err != nil {
		return err
	}
	if err := place.run(compiler, append(options, "/O"+filepath.Join(t.root, folder), "zeitboard.iss")...); err != nil {
		return err
	}
	fmt.Println("Made", filepath.Join(folder, "ZeitBoard-Setup.exe"))
	return nil
}

// inno unpacks the compiler under .tools. In its portable form it writes nothing
// anywhere else.
func (t *tool) inno() (string, error) {
	folder := filepath.Join(t.root, ".tools", "inno-6.7.4")
	compiler := filepath.Join(folder, "ISCC.exe")
	if _, err := os.Stat(compiler); err == nil {
		return compiler, nil
	}
	installer, err := t.fetch(innoSetup)
	if err != nil {
		return "", err
	}
	if err := t.in(".").run(installer, "/PORTABLE=1", "/CURRENTUSER", "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/DIR="+folder); err != nil {
		return "", err
	}
	if _, err := os.Stat(compiler); err != nil {
		return "", errors.New("Inno Setup did not unpack")
	}
	return compiler, nil
}
