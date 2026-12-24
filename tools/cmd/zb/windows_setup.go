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
	return t.compileSetup()
}

func (t *tool) compileSetup() error {
	version, err := t.version()
	if err != nil {
		return err
	}
	compiler, err := t.inno()
	if err != nil {
		return err
	}
	place := t.in("installer/windows")
	for _, script := range []string{"server.iss", "zeitboard.iss"} {
		if err := place.run(compiler, "/Q", "/DVersion="+version, script); err != nil {
			return err
		}
	}
	fmt.Println("Made", filepath.Join("dist", "ZeitBoard-Setup.exe"))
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
