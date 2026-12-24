package main

import (
	"debug/elf"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// The toolkit's own builder makes the AppImage. It knows how to have WebKit find
// its parts inside one. What it would download itself is fetched here first, by
// checksum.
const (
	wailsBuilder  = "github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0"
	applicationID = "io.github.wellivea1.ZeitBoard"
	appImageName  = "ZeitBoard-x86_64.AppImage"
)

// openedByName is a library that GTK opens by its name, so that no list of what
// the program needs has it. Debian brings it with some desktops, not with XFCE's
// or LXQt's, and without it no window opens.
const openedByName = "libGLESv2.so.2"

var (
	linuxDeploy = fetched{
		name:    "linuxdeploy-x86_64.AppImage",
		address: "https://github.com/linuxdeploy/linuxdeploy/releases/download/1-alpha-20251107-1/linuxdeploy-x86_64.AppImage",
		sha256:  "c20cd71e3a4e3b80c3483cef793cda3f4e990aca14014d23c544ca3ce1270b4d",
	}
	appImageRuntime = fetched{
		name:    "appimage-runtime-x86_64",
		address: "https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64",
		sha256:  "2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d",
	}
)

const appImageEntry = `[Desktop Entry]
Type=Application
Name=ZeitBoard
Comment=A planner for people whose sleep moves around the clock
Exec=ZeitBoard
Icon=` + applicationID + `
Terminal=false
Categories=Office;Calendar;
StartupWMClass=` + applicationID + `
`

// buildAppImage makes the one file people download for Linux, with the web view
// and everything else it needs inside. It runs on the system it was built on and
// on later ones, so releases are built on the oldest one ZeitBoard is for.
func (t *tool) buildAppImage() error {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return errors.New("the AppImage is made on Linux, on a 64-bit PC")
	}
	if err := t.buildDesktop(true); err != nil {
		return err
	}
	return t.packAppImage()
}

func (t *tool) packAppImage() error {
	if err := t.buildNotices(); err != nil {
		return err
	}
	deploy, err := t.fetch(linuxDeploy)
	if err != nil {
		return err
	}
	starter, err := t.fetch(appImageRuntime)
	if err != nil {
		return err
	}
	work := filepath.Join(t.root, ".tools", "appimage")
	if err := os.RemoveAll(work); err != nil {
		return err
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	entry := filepath.Join(work, applicationID+".desktop")
	if err := os.WriteFile(entry, []byte(appImageEntry), 0o644); err != nil {
		return err
	}
	icon := filepath.Join(work, applicationID+".svg")
	for from, to := range map[string]string{
		filepath.Join(t.root, "apps", "desktop", "build", "linux", "icon.svg"): icon,
		deploy: filepath.Join(work, filepath.Base(deploy)), // Where the builder looks for it.
	} {
		if err := copyFile(from, to); err != nil {
			return err
		}
	}
	here := t.in("tools", "GOWORK=off", "LDAI_RUNTIME_FILE="+starter)
	if err := here.run("go", "run", wailsBuilder, "generate", "appimage",
		"-binary", filepath.Join(t.root, "apps", "desktop", "build", "bin", "ZeitBoard"),
		"-icon", icon, "-desktopfile", entry, "-builddir", work, "-outputdir", work); err != nil {
		return err
	}
	unpacked := filepath.Join(work, "zeitboard-x86_64.AppDir")
	const connector = "zeitboard-local-mcp"
	if err := errors.Join(
		copyFile(filepath.Join(t.root, "apps", "desktop", "build", "bin", connector), filepath.Join(unpacked, "usr", "bin", connector)),
		copyFile(filepath.Join("/usr/lib/x86_64-linux-gnu", openedByName), filepath.Join(unpacked, "usr", "lib", openedByName)),
		t.addLicences(unpacked),
	); err != nil {
		return err
	}
	// Packed again with those. The first one only laid the folder out.
	packed := t.out(appImageName)
	if err := os.MkdirAll(filepath.Dir(packed), 0o755); err != nil {
		return err
	}
	if err := t.in(".", "LDAI_RUNTIME_FILE="+starter, "LDAI_OUTPUT="+packed, "NO_STRIP=1").run(deploy, "--appimage-extract-and-run", "--appdir", unpacked, "--output", "appimage"); err != nil {
		return err
	}
	if err := os.Chmod(packed, 0o755); err != nil {
		return err
	}
	fmt.Println("Made", filepath.Join("dist", appImageName))
	return nil
}

// addLicences puts our own licence and those of everything inside where Linux
// keeps such: the modules it is built from, and the system's own libraries, which
// are Debian's or Ubuntu's packages, unchanged but for where WebKit finds its
// parts.
func (t *tool) addLicences(unpacked string) error {
	documents := filepath.Join(unpacked, "usr", "share", "doc")
	own := filepath.Join(documents, "zeitboard")
	if err := os.MkdirAll(own, 0o755); err != nil {
		return err
	}
	if err := errors.Join(copyFile(filepath.Join(t.root, "LICENSE"), filepath.Join(own, "LICENSE")), copyFile(t.out(noticesName), filepath.Join(own, noticesName))); err != nil {
		return err
	}
	packages, err := t.packagesIn(filepath.Join(unpacked, "usr", "lib"), filepath.Join(unpacked, "usr", "share", "glib-2.0"))
	if err != nil {
		return err
	}
	list := "These packages of the system it was built on are inside, each under the licence in its own folder here.\nTheir sources are the system's: apt source PACKAGE=VERSION.\n\n"
	for _, name := range packages {
		bare, _, _ := strings.Cut(name, ":")
		target := filepath.Join(documents, bare)
		if err := os.MkdirAll(target, 0o755); err != nil {
			return err
		}
		if err := copyFile(filepath.Join("/usr/share/doc", bare, "copyright"), filepath.Join(target, "copyright")); err != nil {
			return fmt.Errorf("the licence of %s: %w", bare, err)
		}
		described, err := t.in(".").output("dpkg-query", "--show", "--showformat", "${Package}=${Version}", name)
		if err != nil {
			return err
		}
		list += described + "\n"
	}
	return os.WriteFile(filepath.Join(own, "System packages.txt"), []byte(list), 0o644)
}

// packagesIn finds which of the system's packages everything in the folders came
// from, but for the lists that are made while it is packed.
func (t *tool) packagesIn(folders ...string) ([]string, error) {
	var files []string
	ask := []string{"--search"}
	for _, folder := range folders {
		if err := filepath.WalkDir(folder, func(path string, entry os.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && filepath.Ext(path) != ".cache" && entry.Name() != "gschemas.compiled" {
				files, ask = append(files, path), append(ask, "*/"+entry.Name())
			}
			return err
		}); err != nil {
			return nil, err
		}
	}
	said, err := t.in(".").output("dpkg-query", ask...)
	if some := (*exec.ExitError)(nil); err != nil && !errors.As(err, &some) {
		return nil, err
	}
	// It ends that way when it knows only some of the names. ownersOf says which one it lacks.
	return ownersOf(files, said, markOf)
}

// ownersOf names the packages that the files are from, out of what dpkg-query says
// about files with those names. The name alone is not enough: a browser on the
// computer that builds it brings its own libvulkan.so.1.
func ownersOf(files []string, said string, mark func(path string) (string, error)) ([]string, error) {
	// "libgtk-4-1:amd64: /usr/lib/x86_64-linux-gnu/libgtk-4.so.1"
	type owned struct{ packages, path string }
	known := map[string][]owned{}
	for _, line := range strings.Split(said, "\n") {
		if packages, path, listed := strings.Cut(line, ": /"); listed && !strings.HasPrefix(line, "diversion ") {
			name := path[strings.LastIndex(path, "/")+1:]
			known[name] = append(known[name], owned{packages, "/" + path})
		}
	}
	var names []string
	for _, file := range files {
		inside, err := mark(file)
		if err != nil {
			return nil, err
		}
		from := slices.IndexFunc(known[filepath.Base(file)], func(each owned) bool {
			theirs, err := mark(each.path)
			return err == nil && theirs == inside
		})
		if from < 0 {
			return nil, fmt.Errorf("no package of the system has this %s", filepath.Base(file))
		}
		names = append(names, strings.Split(known[filepath.Base(file)][from].packages, ", ")...)
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// markOf tells a file from others of its name. For a program or library it is the
// number its linker gave it, which stays when the file is moved, stripped or told
// where to look for others. For anything else it is what the file holds.
func markOf(path string) (string, error) {
	file, err := elf.Open(path)
	if other := (*elf.FormatError)(nil); errors.As(err, &other) {
		data, err := os.ReadFile(path)
		return string(data), err
	}
	if err != nil {
		return "", err
	}
	defer file.Close()
	section := file.Section(".note.gnu.build-id")
	if section == nil {
		return "", fmt.Errorf("%s has no build ID", path)
	}
	note, err := section.Data()
	return string(note), err
}

func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, info.Mode().Perm())
}
