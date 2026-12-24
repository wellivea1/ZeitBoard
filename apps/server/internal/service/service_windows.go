package service

import (
	"context"
	"crypto/sha1" //nolint:gosec // How Windows itself makes a service's account number.
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"non24.app/core/platform/firewall"
)

const (
	// Name is what Windows calls the service.
	Name = "ZeitBoardServer"

	shownName = "ZeitBoard server"
	about     = "Keeps your phone and computers in step. It answers devices on your own network that you connected."

	notAdministrator = "Setting the server up needs an administrator. Open a terminal with \"Run as administrator\", then try again."

	startPatience = 60 * time.Second
	stopPatience  = 40 * time.Second
)

func root() string {
	base, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	if err != nil {
		base = os.Getenv("ProgramData")
	}
	return filepath.Join(base, "ZeitBoard")
}

func setup(ctx context.Context) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return ErrNotAdministrator
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	if err := onlyAdministratorsChange(program); err != nil {
		return err
	}
	manager, err := mgr.Connect()
	if err != nil {
		return failed("reach Windows' services", err)
	}
	defer manager.Disconnect()
	// The one that runs is stopped before anything it uses is changed.
	if running, err := manager.OpenService(Name); err == nil {
		err := stop(ctx, running)
		running.Close()
		if err != nil {
			return err
		}
	}
	folder := root()
	if err := ownFolder(folder); err != nil {
		return err
	}
	if err := makeFiles(folder); err != nil {
		return failed("write the server's files", err)
	}
	if err := usable(folder); err != nil {
		return err
	}
	kept, err := register(manager, program, folder)
	if err != nil {
		return err
	}
	defer kept.Close()
	if err := firewall.Allow(program); err != nil {
		return failed("let devices through the firewall", err)
	}
	return start(ctx, kept)
}

// onlyAdministratorsChange refuses a program that lies where anyone could put
// another in its place, for Windows would run that one instead.
func onlyAdministratorsChange(program string) error {
	for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX86, windows.FOLDERID_ProgramFilesX64} {
		if path, err := windows.KnownFolderPath(folder, 0); err == nil && within(path, program) {
			return nil
		}
	}
	return errors.New("Put zeitboardd.exe in a folder of its own in Program Files, and set it up from there.")
}

func within(folder, path string) bool {
	relative, err := filepath.Rel(folder, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, `..\`) && !filepath.IsAbs(relative)
}

// serviceAccount is the account Windows makes for a service, by its name alone.
func serviceAccount(name string) string {
	var bytes []byte
	for _, unit := range utf16.Encode([]rune(strings.ToUpper(name))) {
		bytes = binary.LittleEndian.AppendUint16(bytes, unit)
	}
	sum := sha1.Sum(bytes) //nolint:gosec // See the import.
	account := "S-1-5-80"
	for i := 0; i < len(sum); i += 4 {
		account += fmt.Sprintf("-%d", binary.LittleEndian.Uint32(sum[i:]))
	}
	return account
}

// ownFolder makes the folder, or takes one that administrators made. Anyone may
// make folders where this one goes, so one of somebody else's is not used: they
// would own what is written into it.
func ownFolder(folder string) error {
	made := false
	if err := os.Mkdir(folder, 0o700); err == nil {
		made = true
	} else if !errors.Is(err, os.ErrExist) {
		return failed("make the server's folder", err)
	}
	info, err := os.Lstat(folder)
	if err != nil {
		return failed("look at the server's folder", err)
	}
	if !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return ErrForeignFolder
	}
	if !made && !ownedByAdministrators(folder) {
		return ErrForeignFolder
	}
	// The system and administrators, and the service itself, which may write but
	// not change who else can.
	access := "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1301bf;;;" + serviceAccount(Name) + ")"
	descriptor, err := windows.SecurityDescriptorFromString("O:BA" + access)
	if err != nil {
		return err
	}
	owner, _, err := descriptor.Owner()
	if err != nil {
		return err
	}
	list, _, err := descriptor.DACL()
	if err != nil {
		return err
	}
	const parts = windows.OWNER_SECURITY_INFORMATION | windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION
	if err := windows.SetNamedSecurityInfo(folder, windows.SE_FILE_OBJECT, parts, owner, nil, list, nil); err != nil {
		return failed("restrict the server's folder", err)
	}
	return nil
}

func ownedByAdministrators(folder string) bool {
	descriptor, err := windows.GetNamedSecurityInfo(folder, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := descriptor.Owner()
	if err != nil || owner == nil {
		return false
	}
	return owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) || owner.IsWellKnown(windows.WinLocalSystemSid)
}

func register(manager *mgr.Mgr, program, folder string) (*mgr.Service, error) {
	arguments := []string{"-config", filepath.Join(folder, configName), "-service-name", Name, "-log", filepath.Join(folder, "logs", "zeitboardd.log")}
	settings := mgr.Config{
		ServiceType: windows.SERVICE_WIN32_OWN_PROCESS, StartType: mgr.StartAutomatic, ErrorControl: mgr.ErrorNormal,
		DisplayName: shownName, Description: about, SidType: windows.SERVICE_SID_TYPE_UNRESTRICTED,
		ServiceStartName: `NT SERVICE\` + Name,
	}
	kept, err := manager.OpenService(Name)
	if err == nil {
		settings.BinaryPathName = commandLine(program, arguments)
		err = kept.UpdateConfig(settings)
	} else {
		kept, err = manager.CreateService(Name, program, settings, arguments...)
	}
	if err != nil {
		if kept != nil {
			kept.Close()
		}
		return nil, failed("have Windows run the server", err)
	}
	// It is there when it is needed, also after something went wrong.
	again := func(after time.Duration) mgr.RecoveryAction {
		return mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: after}
	}
	if err := kept.SetRecoveryActions([]mgr.RecoveryAction{again(5 * time.Second), again(time.Minute), again(5 * time.Minute)}, 24*60*60); err != nil {
		kept.Close()
		return nil, failed("have Windows start the server again after a failure", err)
	}
	return kept, nil
}

func commandLine(program string, arguments []string) string {
	line := windows.EscapeArg(program)
	for _, argument := range arguments {
		line += " " + windows.EscapeArg(argument)
	}
	return line
}

func start(ctx context.Context, service *mgr.Service) error {
	if err := service.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return failed("start the server", err)
	}
	if err := waitFor(ctx, service, svc.Running, startPatience); err != nil {
		return errors.New("The server did not start. Its log is " + filepath.Join(root(), "logs", "zeitboardd.log") + ".")
	}
	return nil
}

func stop(ctx context.Context, service *mgr.Service) error {
	if _, err := service.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
		return failed("stop the server", err)
	}
	if err := waitFor(ctx, service, svc.Stopped, stopPatience); err != nil {
		return errors.New("The server did not stop. Restart this computer, then try again.")
	}
	return nil
}

func waitFor(ctx context.Context, service *mgr.Service, wanted svc.State, patience time.Duration) error {
	for deadline := time.Now().Add(patience); ; {
		status, err := service.Query()
		if err != nil {
			return err
		}
		if status.State == wanted {
			return nil
		}
		if time.Now().After(deadline) || wanted == svc.Running && status.State == svc.Stopped {
			return errors.New("the service is in another state")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func remove(ctx context.Context, records bool) error {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return ErrNotAdministrator
	}
	manager, err := mgr.Connect()
	if err != nil {
		return failed("reach Windows' services", err)
	}
	defer manager.Disconnect()
	kept, err := manager.OpenService(Name)
	found := err == nil
	if found {
		defer kept.Close()
		if err := stop(ctx, kept); err != nil {
			return err
		}
		if err := kept.Delete(); err != nil {
			return failed("take the server away from Windows", err)
		}
	}
	if program, err := os.Executable(); err == nil {
		_ = firewall.Forget(program) // There may be no rule.
	}
	if records {
		folder := root()
		if _, err := os.Lstat(folder); err == nil && ownedByAdministrators(folder) {
			if err := os.RemoveAll(folder); err != nil {
				return failed("delete the server's records", err)
			}
			return nil
		}
	}
	if !found {
		return ErrNotSetUp
	}
	return nil
}

func actAsServer() error { return nil }
