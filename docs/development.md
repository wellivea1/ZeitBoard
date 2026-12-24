# Development

One command does everything a developer needs, the same on Windows and Linux. From the repository:

```sh
go -C tools run ./cmd/zb
```

Without anything after it, it says what it can do.

## What you need

| | Version | For |
| --- | --- | --- |
| Go | 1.26. It fetches the exact version `go.work` names | Everything |
| Node.js | 24, with its npm | The window and the web checks |
| JDK | 17 to 21. Android Studio brings one | The phone app |
| GTK 4 and WebKitGTK 6.0, with their headers | As the system has them. On Ubuntu and Debian: `libgtk-4-dev libwebkitgtk-6.0-dev` | The desktop on Linux |

`zb setup` says which of them this computer has, and fetches what the lockfiles name. It installs no tool
itself and rewrites no lockfile.

## What is where

| Folder | Holds |
| --- | --- |
| `apps/desktop` | The desktop application (Go, Wails 3) and its React window |
| `apps/android` | The phone app (Kotlin, Compose) |
| `apps/server` | The server: inside the desktop, or on a computer of its own |
| `apps/trusted-web-prototype` | A static prototype of the page others see, on synthetic data |
| `core` | The Go domain: reading, storing, estimating and planning |
| `contracts` | Versioned JSON Schemas |
| `installer` | The Windows setup file |
| `scripts` | The icons, drawn from one description, and the window's rules |
| `testdata` | Synthetic observations and fixtures |
| `tools` | The developer command, contract checks and trials of the setup files |
| `docs` | What ZeitBoard should do, how it is built and why, with one page in [`decisions`](decisions) for each choice |

ZeitBoard shares the first half of its name with Zeitlog and Zeitdex, and nothing else: no code, no history and no
scope.

## Everyday commands

| `go -C tools run ./cmd/zb …` | |
| --- | --- |
| `setup` | Check the tools and fetch the dependencies |
| `check` | Format, lint, types, vet and every test. Name parts to check fewer: `contracts`, `core`, `server`, `desktop`, `web`, `android` |
| `test core` | The tests alone |
| `dev desktop` | The app, with the window's changes shown as you save them |
| `dev desktop --browser` | The same app at <http://127.0.0.1:34115> |
| `dev android` | Put the phone app on the connected phone or emulator |
| `build desktop server android` | The programs |
| `build setup` | `dist/ZeitBoard-Setup.exe`, on Windows |
| `build appimage` | `dist/ZeitBoard-x86_64.AppImage`, on Ubuntu 24.04. Built on a later system, it runs only there and later |
| `fixtures` | Write the synthetic fixtures again |
| `version 0.2.0` | Give everything that ships another version |

It ends with an error as soon as one of the tools it runs does, and runs the rest first.

## Running the real app without touching yours

`zb dev desktop` keeps its records in `.cache/dev-profile`. To run a built program on records of its own, set
`ZEITBOARD_DATA_DIR` to an empty folder. Two copies with different folders are two programs and run side by
side.

`npm run dev` alone shows the window with sample data. It has no connection to the app behind it, so it cannot
show a defect that only comes with real records.

In a browser there are no file dialogs. `ZEITBOARD_DEV_FILE` names the file they would open, and
`ZEITBOARD_DEV_SAVE` the folder they would save to.

## Fixtures and contracts

The contracts are JSON Schemas, and the fixtures synthetic. `zb check contracts` finds fixtures that no longer
match what generates them, holds every schema to its own rules and every fixture to its schema. Test and demo
data stay synthetic.

## The window's rules

`npm run check:web` runs the web part alone. Its lint includes `scripts/lint-ui-standards.mjs`, which holds the
window to [`frontend-architecture.md`](frontend-architecture.md): how long a module may be, one screen per
module, no direct calls to the toolkit, and what Home always shows. `scripts/make-icons.mjs` draws every icon
from one description; the lint says when a drawn file no longer matches it.

## Trying the setup file and the AppImage

`tools/internal/trysetup` installs, updates and removes the real files. It changes the computer it runs on, so it
does nothing unless `ZEITBOARD_TRY_SETUP` names the folder with the files. Run it in a Windows Sandbox:

1. `zb build setup later` makes the file, and one that calls itself version 99 to update with.
2. `go test -c -o trysetup.exe ./internal/trysetup`, in `tools`, makes the test a program.
3. Share both with the Sandbox, set `ZEITBOARD_TRY_SETUP` there, and run `trysetup.exe -test.v`.

A new Sandbox may have Smart App Control on, which refuses unsigned programs. Turn it off there, under
Windows Security.

On Linux, in `tools`, with `xvfb`, `openbox`, `xdotool` and `fuse3` installed:

```sh
ZEITBOARD_TRY_SETUP=$PWD/../dist xvfb-run -a -s "-screen 0 1280x860x24" dbus-run-session -- \
  sh -c 'openbox & go test -count=1 -v ./internal/trysetup'
```

The AppImage gets a home folder of its own there, so this one leaves your own ZeitBoard alone.

## The README's pictures

`docs/screenshots/home-*.png` and `weeks-ahead-*.png` are the real app, light and dark, with the records of an invented
person: the window 1000 pixels wide, from `zb dev desktop --browser`, and beside it the phone app on an emulator. Real
records never go into one, and neither does the computer's own name, which the phone shows in its Settings.

## Replaying a real history

`zeitboard-history` says how well a real sleep history would have been forecast, from the export files
themselves. Run it before any change to the estimator. Real files, databases and detailed results stay
outside the repository, or under its ignored `.cache/`. See
[`owner-history-validation.md`](owner-history-validation.md).
