// Package winres gives a Windows program its icon, its manifest and the
// version Windows shows in its properties. It writes them as an object file
// that the Go linker picks up by its name.
package winres

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

// Program is what a Windows program says about itself.
type Program struct {
	Name        string // "ZeitBoard"
	File        string // "ZeitBoard.exe"
	Description string
	Version     string // "0.1.0"
	Icon        string // path of the .ico
	Manifest    string // path of the .manifest
}

// iconID is the number the desktop and its toolkit look for the program's own
// icon under.
const iconID = winres.ID(3)

// Write puts the object file in the program's package folder and returns its
// path. The caller removes it once the program is built.
func Write(folder, arch string, program Program) (string, error) {
	architectures := map[string]winres.Arch{"amd64": winres.ArchAMD64, "arm64": winres.ArchARM64}
	target, known := architectures[arch]
	if !known {
		return "", fmt.Errorf("no Windows build for %s", arch)
	}
	set := &winres.ResourceSet{}
	iconFile, err := os.Open(program.Icon)
	if err != nil {
		return "", err
	}
	defer iconFile.Close()
	icon, err := winres.LoadICO(iconFile)
	if err != nil {
		return "", fmt.Errorf("%s: %w", program.Icon, err)
	}
	if err := set.SetIcon(iconID, icon); err != nil {
		return "", err
	}
	manifest, err := os.ReadFile(program.Manifest)
	if err != nil {
		return "", err
	}
	if err := set.Set(winres.RT_MANIFEST, winres.ID(1), winres.LCIDNeutral, manifest); err != nil {
		return "", err
	}
	info := version.Info{}
	info.SetFileVersion(program.Version)
	info.SetProductVersion(program.Version)
	for key, value := range map[string]string{
		version.ProductName: program.Name, version.FileDescription: program.Description,
		version.OriginalFilename: program.File, version.CompanyName: "ZeitBoard contributors",
		version.LegalCopyright: "MIT License. Copyright 2026 ZeitBoard contributors",
	} {
		if err := info.Set(version.LangDefault, key, value); err != nil {
			return "", err
		}
	}
	set.SetVersionInfo(info)
	path := filepath.Join(folder, "zeitboard_windows_"+arch+".syso")
	out, err := os.Create(path)
	if err != nil {
		return "", err
	}
	if err := set.WriteObject(out, target); err != nil {
		out.Close()
		return "", err
	}
	return path, out.Close()
}
