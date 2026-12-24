# Installing, updating and removing

How ZeitBoard gets onto a computer, stays current and leaves again. Why it is so is in
[ADR-0093](decisions/0093-one-setup-file-and-a-server-as-a-service.md); what a person sees is in
[`setup-plan.md`](setup-plan.md).

## On Windows

People download one file, `ZeitBoard-Setup.exe`. What it does depends on what it finds:

| On the computer | The file offers |
| --- | --- |
| Nothing | ZeitBoard with its server, only the app, or only the server |
| An older ZeitBoard | To update it. A server set up here is updated after it |
| An older server alone | To update it |
| The same version | To install it again |
| A newer one | Nothing. It says so |

### What goes where

| | ZeitBoard, or only the app | Only the server |
| --- | --- | --- |
| Asks for an administrator | No | Yes, once |
| Program | `%LOCALAPPDATA%\Programs\ZeitBoard` | `%ProgramFiles%\ZeitBoard Server` |
| Records | `%APPDATA%\ZeitBoard` | `%ProgramData%\ZeitBoard` |
| Cache of the web view | `%LOCALAPPDATA%\ZeitBoard` | None |
| Runs | When it is opened, or at sign-in if chosen in Settings | Whenever the computer does, as the service `ZeitBoardServer` |
| Firewall | A rule once a phone or computer is to connect. Windows asks | A rule from the start |
| Start menu | ZeitBoard | ZeitBoard's server, which shows a new code |

Both are in Windows' own list of apps, and are removed there.

### An update

1. The new program is unpacked to a temporary folder and started with `--check`. If it does not start on
   this computer, nothing is changed.
2. If ZeitBoard runs, it is asked to close (`--quit`), and closes as it would by hand. After twenty seconds
   the person is asked to end it. The part for assistants, which another program may be using, is set aside
   under another name until that program ends.
3. The files are replaced, and ZeitBoard opens again.
4. If the new version keeps the records differently, it saves a copy of them first
   ([ADR-0092](decisions/0092-one-backup-file-and-copies-before-changes.md)).

Cut off half way, the records are untouched. Running the file again puts the program right.

### Removing

ZeitBoard is asked to close, and then run once more with `--forget`: it takes away starting at sign-in, the
firewall's rules, for which Windows asks, and the cache. With the tick for the records it deletes those too.
The server's removal runs `zeitboardd remove`.

### Without its window

For scripts and for administrators:

```
ZeitBoard-Setup.exe /VERYSILENT [/RUNS=both|app|server] [/TASKS=desktop]
```

It ends with 0 when it is done, and with something else when nothing was changed. `/LOG=FILE` writes a log.
The uninstaller, `uninstall\unins000.exe` in the program's folder, takes `/VERYSILENT` and
`/RECORDS=delete`.

## The server on Linux

`zeitboardd` is one file. Run as root:

| Command | What it does |
| --- | --- |
| `zeitboardd setup` | Copies itself to `/usr/local/bin`, makes the account `zeitboard`, its keys and its folder `/var/lib/zeitboard`, and a systemd unit that starts with the computer |
| `zeitboardd pair` | Shows a QR Code and a code in the terminal, until a device has used them |
| `zeitboardd remove` | Stops it and takes the unit away. The records stay; `--delete-records` deletes them |

Running `setup` with a newer file updates the server.

## Making the files

| Command | Makes |
| --- | --- |
| `go -C tools run ./cmd/zb build setup` | `dist/ZeitBoard-Setup.exe`, on Windows |
| `… build server` | `apps/server/bin/zeitboardd` |
| `… build android` | The phone app, for trying |
| `… build notices` | `dist/Third-party notices.txt`, the licences of everything built in |

- `installer/windows/zeitboard.iss` is the setup file, `server.iss` the part for only a server, and
  `look.iss` what both show. Their logos are drawn by `scripts/make-icons.mjs`.
- The compiler, Inno Setup 6.7.4, is fetched to `.tools/` by its SHA-256 and unpacked there. It is not
  installed on the computer.
- The version is one number, in `core/version`. `zb version 0.2.0` changes it.

## How it is checked

`tools/internal/trysetup` installs, starts, updates and removes the real file, in all three choices, and
looks at what is left. It changes the computer, so it runs only where `ZEITBOARD_TRY_SETUP` names the folder
with the files: on the runners of the automatic checks, with every change, or in a Windows Sandbox.

What that cannot show, and a person has to, is in [`release-checks.md`](release-checks.md).
