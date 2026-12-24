package main

import (
	"context"
	"embed"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"non24.app/desktop/internal/datafolder"
	"non24.app/desktop/platform/menu"
	"non24.app/desktop/platform/program"
	"non24.app/desktop/platform/sandbox"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if answered, err := answerCommandLine(os.Args[1:]); answered {
		if err != nil {
			os.Exit(1)
		}
		return
	}
	program.KeepUnpacked()
	waitForPrevious(os.Args[1:])
	sandbox.Prepare()
	if adding := newAdding(os.Args[1:]); adding != nil {
		adding.show()
		return
	}
	desktop := NewApp()
	desktop.window.startHidden = launchedInBackground(os.Args[1:])

	app := application.New(application.Options{
		Name:        "ZeitBoard",
		Description: "A planner for people whose sleep moves around the clock",
		Icon:        appIcon,
		Services:    []application.Service{application.NewService(desktop)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets), DisableLogging: true},
		// The toolkit logs every call with what it was given and what it
		// answered: nights, doses and notes. None of that belongs in a log.
		Logger:       slog.New(slog.DiscardHandler),
		ErrorHandler: sayWhyNoWindow,
		// Closing the window hides it while there is an icon to bring it back;
		// beforeClose decides, and quits by itself when there is none.
		Windows:        windowsOptions(),
		Linux:          application.LinuxOptions{DisableQuitOnLastWindowClosed: true, ApplicationID: menu.ApplicationID},
		SingleInstance: desktop.singleInstance(),
		Server:         developmentServer(),
	})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "ZeitBoard",
		Width:            1180,
		Height:           760,
		MinWidth:         900,
		MinHeight:        620,
		Hidden:           desktop.window.startHidden,
		BackgroundColour: windowBackground(desktop.appearance.Theme, app.Env.IsDarkMode()),
		URL:              "/",
		EnableFileDrop:   true,
	})
	desktop.window.mu.Lock()
	desktop.window.actions = windowActions{
		show: func(context.Context) { window.UnMinimise(); window.Show(); window.Focus() },
		hide: func(context.Context) { window.Hide() },
		quit: func(context.Context) { app.Quit() },
	}
	desktop.window.mu.Unlock()
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		desktop.onDomReady(desktop.applicationContext())
	})
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		if target := event.Context().DropTargetDetails(); target != nil {
			go desktop.filesDropped(target.ElementID, event.Context().DroppedFiles())
		}
	})
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if desktop.beforeClose(desktop.applicationContext()) {
			event.Cancel()
			return
		}
		desktop.leave(desktop.applicationContext())
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
	if desktop.restart.Load() {
		startNext()
	}
}

// filesDropped hands files dropped on the window to the part they fell on.
func (a *App) filesDropped(target string, paths []string) {
	if len(paths) == 0 {
		return
	}
	switch target {
	case sleepFileDropTarget:
		a.sleepFilesDropped(paths)
	case backupDropTarget:
		a.backupsDropped(paths)
	}
}

// ServiceStartup and ServiceShutdown are called by the toolkit around the
// life of the window. Neither can be called from it.
func (a *App) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	a.startup(ctx)
	return nil
}

func (a *App) ServiceShutdown() error {
	a.shutdown(context.Background())
	return nil
}

func windowsOptions() application.WindowsOptions {
	options := application.WindowsOptions{DisableQuitOnLastWindowClosed: true}
	if folders, err := webViewFolders(runtime.GOOS); err == nil && len(folders) > 0 {
		options.WebviewUserDataPath = folders[0]
	}
	return options
}

// webViewFolders are where the web view keeps its cache, and what the window
// itself remembers, such as how wide a pane is. No records are in them. On
// Windows we choose the folder; on Linux WebKit makes two, called after the
// application.
func webViewFolders(goos string) ([]string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	if goos == "linux" {
		records, err := datafolder.Beside(menu.ApplicationID)
		return []string{filepath.Join(cache, menu.ApplicationID), records}, err
	}
	if os.Getenv(datafolder.Env) != "" {
		folder, err := desktopDataDir()
		return []string{filepath.Join(folder, "webview")}, err
	}
	return []string{filepath.Join(cache, "ZeitBoard", "webview")}, nil
}

// singleInstance has a second start bring this window forward instead. Two
// copies on different data folders are two programs, and may both run.
func (a *App) singleInstance() *application.SingleInstanceOptions {
	dir, err := desktopDataDir()
	if err != nil {
		return nil
	}
	return &application.SingleInstanceOptions{
		UniqueID:               desktopInstanceID(dir),
		OnSecondInstanceLaunch: func(data application.SecondInstanceData) { a.onSecondInstance(data.Args) },
	}
}

// windowBackground is the page's own colour before the page is there, so that
// opening ZeitBoard at night is not a white flash.
func windowBackground(theme string, systemDark bool) application.RGBA {
	switch theme {
	case "light":
		return application.NewRGB(0xF2, 0xEE, 0xE5)
	case "dark":
		return application.NewRGB(0x15, 0x16, 0x19)
	case "black", "amber", "contrast":
		return application.NewRGB(0, 0, 0)
	}
	if systemDark {
		return application.NewRGB(0x15, 0x16, 0x19)
	}
	return application.NewRGB(0xF2, 0xEE, 0xE5)
}
