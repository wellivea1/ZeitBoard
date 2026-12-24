//go:build windows

package tray

import (
	"errors"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	wmDestroy       = 0x0002
	wmClose         = 0x0010
	wmCommand       = 0x0111
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmTray          = 0x8001

	nimAdd     = 0x00000000
	nimModify  = 0x00000001
	nimDelete  = 0x00000002
	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010
	niifInfo   = 0x00000001

	mfString       = 0x00000000
	tpmRightButton = 0x0002
	tpmNonotify    = 0x0080
	tpmReturnCmd   = 0x0100

	idiApplication = 32512
	// The build puts the program's own icon under this number.
	idiProgram    = 3
	imageIcon     = 1
	loadShared    = 0x8000
	smallIconWide = 49
	smallIconHigh = 50

	idShow = 1001
	idQuit = 1002
)

var (
	user32                    = syscall.NewLazyDLL("user32.dll")
	shell32                   = syscall.NewLazyDLL("shell32.dll")
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procRegisterClassEx       = user32.NewProc("RegisterClassExW")
	procCreateWindowEx        = user32.NewProc("CreateWindowExW")
	procDefWindowProc         = user32.NewProc("DefWindowProcW")
	procDestroyWindow         = user32.NewProc("DestroyWindow")
	procGetMessage            = user32.NewProc("GetMessageW")
	procTranslateMessage      = user32.NewProc("TranslateMessage")
	procDispatchMessage       = user32.NewProc("DispatchMessageW")
	procPostMessage           = user32.NewProc("PostMessageW")
	procPostQuitMessage       = user32.NewProc("PostQuitMessage")
	procLoadIcon              = user32.NewProc("LoadIconW")
	procLoadImage             = user32.NewProc("LoadImageW")
	procGetSystemMetrics      = user32.NewProc("GetSystemMetrics")
	procLoadCursor            = user32.NewProc("LoadCursorW")
	procCreatePopupMenu       = user32.NewProc("CreatePopupMenu")
	procAppendMenu            = user32.NewProc("AppendMenuW")
	procTrackPopupMenu        = user32.NewProc("TrackPopupMenu")
	procSetForeground         = user32.NewProc("SetForegroundWindow")
	procGetCursorPos          = user32.NewProc("GetCursorPos")
	procDestroyMenu           = user32.NewProc("DestroyMenu")
	procShellNotifyIcon       = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandle       = kernel32.NewProc("GetModuleHandleW")
	procRegisterWindowMessage = user32.NewProc("RegisterWindowMessageW")
)

type point struct{ X, Y int32 }

type message struct {
	HWnd    uintptr
	Message uint32
	_       uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type windowClassEx struct {
	Size        uint32
	Style       uint32
	WindowProc  uintptr
	ClassExtra  int32
	WindowExtra int32
	Instance    uintptr
	Icon        uintptr
	Cursor      uintptr
	Background  uintptr
	MenuName    *uint16
	ClassName   *uint16
	SmallIcon   uintptr
}

type notifyIconData struct {
	Size           uint32
	Window         uintptr
	ID             uint32
	Flags          uint32
	Callback       uint32
	Icon           uintptr
	Tip            [128]uint16
	State          uint32
	StateMask      uint32
	Info           [256]uint16
	TimeoutVersion uint32
	InfoTitle      [64]uint16
	InfoFlags      uint32
	GUID           [16]byte
	BalloonIcon    uintptr
}

type windowsController struct {
	mu             sync.Mutex
	window         uintptr
	callbacks      Callbacks
	ready          chan error
	done           chan struct{}
	icon           uintptr
	taskbarCreated uint32
}

func newPlatformController([]byte) Controller {
	return &windowsController{}
}

func (controller *windowsController) Start(callbacks Callbacks) error {
	controller.mu.Lock()
	if controller.done != nil {
		controller.mu.Unlock()
		return nil
	}
	controller.callbacks = callbacks
	controller.ready = make(chan error, 1)
	controller.done = make(chan struct{})
	controller.mu.Unlock()
	go controller.run()
	return <-controller.ready
}

func (controller *windowsController) Stop() error {
	controller.mu.Lock()
	window := controller.window
	done := controller.done
	controller.mu.Unlock()
	if window != 0 {
		procPostMessage.Call(window, wmClose, 0, 0)
	}
	if done != nil {
		<-done
	}
	return nil
}

func (controller *windowsController) Notify(title, message string) error {
	if strings.TrimSpace(title) == "" || strings.TrimSpace(message) == "" {
		return errors.New("notification title and message are required")
	}
	controller.mu.Lock()
	defer controller.mu.Unlock()
	if controller.window == 0 {
		return ErrNotificationsUnavailable
	}
	data := notifyIconData{
		Size:      uint32(unsafe.Sizeof(notifyIconData{})),
		Window:    controller.window,
		ID:        1,
		Flags:     nifInfo,
		InfoFlags: niifInfo,
	}
	if err := copyUTF16Truncated(data.InfoTitle[:], title); err != nil {
		return err
	}
	if err := copyUTF16Truncated(data.Info[:], message); err != nil {
		return err
	}
	if result, _, callErr := procShellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&data))); result == 0 {
		return errors.New("show Windows notification: " + callErr.Error())
	}
	return nil
}

func (controller *windowsController) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(controller.done)
	defer func() {
		controller.mu.Lock()
		controller.window = 0
		controller.mu.Unlock()
		if controller.callbacks.AvailabilityChanged != nil {
			controller.callbacks.AvailabilityChanged(false)
		}
	}()
	taskbarName, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	taskbarMessage, _, _ := procRegisterWindowMessage.Call(uintptr(unsafe.Pointer(taskbarName)))
	if taskbarMessage == 0 {
		controller.ready <- errors.New("Windows tray recovery messages are unavailable")
		return
	}
	controller.taskbarCreated = uint32(taskbarMessage)

	instance, _, _ := procGetModuleHandle.Call(0)
	className, _ := syscall.UTF16PtrFromString("Non24PlannerTrayWindow")
	windowProc := syscall.NewCallback(controller.windowProc)
	icon := trayIcon(instance)
	controller.icon = icon
	cursor, _, _ := procLoadCursor.Call(0, 32512)
	class := windowClassEx{
		Size: uint32(unsafe.Sizeof(windowClassEx{})), WindowProc: windowProc,
		Instance: instance, Icon: icon, Cursor: cursor, ClassName: className, SmallIcon: icon,
	}
	if atom, _, callErr := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		controller.ready <- errors.New("register Windows tray class: " + callErr.Error())
		return
	}
	window, _, callErr := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(className)), 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if window == 0 {
		controller.ready <- errors.New("create Windows tray window: " + callErr.Error())
		return
	}
	controller.mu.Lock()
	controller.window = window
	controller.mu.Unlock()

	if err := addWindowsTrayIcon(window, icon); err != nil {
		controller.ready <- err
		procDestroyWindow.Call(window)
		return
	}
	if controller.callbacks.AvailabilityChanged != nil {
		controller.callbacks.AvailabilityChanged(true)
	}
	controller.ready <- nil

	var msg message
	for {
		result, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
	data := notifyIconData{Size: uint32(unsafe.Sizeof(notifyIconData{})), Window: window, ID: 1}
	procShellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&data)))
}

// trayIcon is ZeitBoard's own icon, drawn for the size the tray has. A copy
// run from source has none and shows the one Windows gives any program.
func trayIcon(instance uintptr) uintptr {
	wide, _, _ := procGetSystemMetrics.Call(smallIconWide)
	high, _, _ := procGetSystemMetrics.Call(smallIconHigh)
	if icon, _, _ := procLoadImage.Call(instance, idiProgram, imageIcon, wide, high, loadShared); icon != 0 {
		return icon
	}
	icon, _, _ := procLoadIcon.Call(0, idiApplication)
	return icon
}

var addWindowsTrayIcon = func(window, icon uintptr) error {
	data := notifyIconData{Size: uint32(unsafe.Sizeof(notifyIconData{})), Window: window, ID: 1, Flags: nifMessage | nifIcon | nifTip, Callback: wmTray, Icon: icon}
	copy(data.Tip[:], syscall.StringToUTF16("ZeitBoard - double-click to open"))
	if result, _, err := procShellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&data))); result == 0 {
		return errors.New("add Windows tray icon: " + err.Error())
	}
	return nil
}

func (controller *windowsController) windowProc(window uintptr, message uint32, wParam, lParam uintptr) uintptr {
	if controller.taskbarCreated != 0 && message == controller.taskbarCreated {
		err := addWindowsTrayIcon(window, controller.icon)
		if controller.callbacks.AvailabilityChanged != nil {
			controller.callbacks.AvailabilityChanged(err == nil)
		}
		return 0
	}
	switch message {
	case wmTray:
		switch uint32(lParam) {
		case wmLButtonDblClk:
			if controller.callbacks.Show != nil {
				controller.callbacks.Show()
			}
		case wmRButtonUp:
			controller.showMenu(window)
		}
		return 0
	case wmCommand:
		switch uint32(wParam & 0xffff) {
		case idShow:
			if controller.callbacks.Show != nil {
				controller.callbacks.Show()
			}
		case idQuit:
			if controller.callbacks.Quit != nil {
				controller.callbacks.Quit()
			}
		}
		return 0
	case wmClose:
		procDestroyWindow.Call(window)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	result, _, _ := procDefWindowProc.Call(window, uintptr(message), wParam, lParam)
	return result
}

func (controller *windowsController) showMenu(window uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	show, _ := syscall.UTF16PtrFromString("Open ZeitBoard")
	quit, _ := syscall.UTF16PtrFromString("Quit")
	procAppendMenu.Call(menu, mfString, idShow, uintptr(unsafe.Pointer(show)))
	procAppendMenu.Call(menu, mfString, idQuit, uintptr(unsafe.Pointer(quit)))
	var cursor point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor)))
	procSetForeground.Call(window)
	command, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmNonotify|tpmReturnCmd, uintptr(cursor.X), uintptr(cursor.Y), 0, window, 0)
	if command != 0 {
		procPostMessage.Call(window, wmCommand, command, 0)
	}
}

func copyUTF16Truncated(destination []uint16, value string) error {
	if len(destination) == 0 {
		return errors.New("notification text buffer is empty")
	}
	clear(destination)
	if strings.ContainsRune(value, '\x00') {
		return errors.New("notification text contains a null character")
	}
	encoded := utf16.Encode([]rune(value))
	limit := len(destination) - 1
	if len(encoded) > limit {
		encoded = encoded[:limit]
		if len(encoded) > 0 && encoded[len(encoded)-1] >= 0xd800 && encoded[len(encoded)-1] <= 0xdbff {
			encoded = encoded[:len(encoded)-1]
		}
	}
	copy(destination, encoded)
	return nil
}
