# Setting ZeitBoard up: the plan

Agreed 2026-12-23: the owner asked for all of it, with a choice of what runs on each computer, and
with an MIT licence. The screens are sketched on the owner's canvas "ZeitBoard setup flow"; this
document says what they need underneath, in what order to build it, and what has to hold before the
first release.

**Where it stands, 2026-12-24.** Phases A to D are built, and so are the Linux desktop and the release build.
Installing, updating and removing are tried by machine on a clean Windows and a clean Linux. What is left
needs people: the [real-life tests](#real-life-tests), a real computer with Linux, and what
[only the owner can decide](#before-the-first-release).

## What setting up should be

- **One file to run.** It installs the app, and the app brings its own server.
- **Nothing typed that a computer already knows.** No address, secret, certificate or time zone.
- **A forecast in the first sitting**, for anyone whose phone or export already holds a week of
  nights.
- **It can stop at any point.** Every step can be skipped, taken in any order and picked up days
  later. Someone doing this tired, at 4 AM, loses nothing by closing the window.
- **Nothing is on until it is asked for**, as everywhere in ZeitBoard. What a step sends, and where,
  is said before it is taken.

Measured in the tests below: from the download to a forecast in 15 minutes or less, with a phone that
holds a month of nights; one question from Windows; no terminal.

## The flow

| Step | The person | ZeitBoard, by itself |
| --- | --- | --- |
| Get it | Downloads one file | |
| Install | Presses Install, or first picks only the app or only the server | Installs for that account, without an administrator, and opens |
| 1. Android phone | Scans a QR Code to get the app, answers Windows once, scans a second QR Code | Starts its server, makes its keys and certificate, connects the phone, reads its nights |
| 2. Nights already held | Drops a file in, as it came | Recognises it, asks for the time zone if the file has none, shows the counts first |
| 3. Calendar | Pastes the calendar's private address | Reads it every hour |
| 4. Assistant | Signs in to ChatGPT in the browser | Holds the sign-in on this computer |
| 5. This computer | Ticks two boxes, or neither | Starts at sign-in; asks GitHub about new versions |

Home is this page until it is finished. Each step is one row and one of them is open, as everywhere
in the app (ADR-0086). Beside them the nights fill in as they arrive, and the forecast appears with the
seventh. What was skipped stays on one line under Home, as now.

The sleep steps come first because nothing else shows anything without nights. The assistant comes
fourth and not first: a planner that opened by asking for a ChatGPT account would say the wrong thing
about where the records live.

## What is in the way today

| | Today | Change | Phase |
| --- | --- | --- | --- |
| 1 | Installing means Git, a clone, and a script that builds the app from source with Go, Node and Wails | One setup file, built and tested automatically | A |
| 2 | The phone, the assistant and a second computer all need a separate server, installed from an administrator's PowerShell | The server runs inside ZeitBoard | A |
| 3 | A phone can reach that server only once a certificate, its key, a network address and a firewall rule have been arranged by hand | ZeitBoard makes the certificate and asks Windows once | B |
| 4 | Connecting takes a typed address, a secret and, for the server's own certificate, a file and a 64-digit fingerprint to compare | A QR Code to scan, or sixteen characters to type | B |
| 5 | The enrolment secret never expires, and the server does not limit wrong tries | Each code works once, for ten minutes, and five wrong tries end it | B |
| 6 | ChatGPT is offered only if the server's configuration names it | Offered in setup, off until signed in | A |
| 7 | The app says ChatGPT needs Plus or Pro. OpenAI's pages name Go, Plus, Pro and Business | Say what OpenAI says | C |
| 8 | A new phone opens on sample data that looks like someone's sleep | It opens on what to do first; sample data is a choice | B |
| 9 | The phone reads 30 days of nights, even when it holds years | Ask Health Connect for past data too | C |
| 10 | The window imports only ZeitBoard's own formats, up to 8 MB. The Fitbit converter is a command-line tool | Google and Fitbit exports as they came, and any table with a start and an end | C |
| 11 | One unreadable row stops a whole import, and an import cannot be taken back as one | Bring in what reads, list the rest, undo the import whole | C |
| 12 | Without a server, everything recorded is lost with the computer: the app has no backup or restore | One backup file with a password, restored on the first run | D |
| 13 | Nothing in the app shows its version, or that a newer one exists | A version in Settings; an update that is asked for | D |
| 14 | Only Windows: the icon beside the clock, notices, starting at sign-in and many sentences | See GNU/Linux | A, E |
| 15 | The repository has no licence, so nobody else has permission to use, change or pass on the app | The MIT licence, chosen by the owner on 2026-12-23 | A |

## What changes

### One program, one setup file

`ZeitBoard-Setup.exe` is made with [Inno Setup](https://jrsoftware.org/ishelp/). It installs for one
account in `%LOCALAPPDATA%\Programs\ZeitBoard`, where the scripts put it, so it takes over an
installation they made. It asks one thing (a desktop shortcut), closes and reopens ZeitBoard when it
updates, and removes it from Windows' own list of apps.

**What runs on this computer** is the one other choice, because the server and the app need not share
a computer. The one program holds both, so the choice decides what is switched on, not what is copied,
and Settings can change the first two later.

| Choice | What it does |
| --- | --- |
| ZeitBoard, with its server | The usual one. This computer keeps the phone and other computers in step |
| Only the app | Starts by asking for the code of the server on another computer. It never starts a server |
| Only the server | For a computer that is always on. It has no window and runs before anyone signs in, so it is a Windows service in `Program Files`, and Windows asks for an administrator. Setup ends by showing its code and QR Code; the Start menu shows a new one any time |

Inno rather than the toolkit's own NSIS installer because it follows Windows' dark mode and can carry
the app's paper and name. Writing our own was turned down: replacing files in use, removing cleanly and
not looking like malware are solved problems there and would be ours to solve again.

The same file updates and repairs. The new program says first whether it starts on this computer, and only
then is the old one let go.

### The server inside the program

Tried in a throwaway copy on 2026-12-23: the server ran inside a desktop program and answered after
69 ms, the program joined it with nothing typed, the ChatGPT sign-in was on offer, and another
certificate was turned away. It adds 1.5 MB to the program (22.1 to 23.6 MB), which packs to 7.4 MB.

- **It starts when first needed**, by a phone, a second computer or the ChatGPT sign-in. Until then
  nothing listens and nothing is made.
- **It makes its own** database, data key and certificate, in ZeitBoard's data folder, restricted to
  the owner's account like the rest.
- **It answers this computer only** until a device is connected; then that network too, on a port it
  picks once and keeps. On a network where no device was ever connected, such as a café's, it neither
  answers nor announces itself until asked to.
- **The desktop speaks to it as to any server**, through the same device API. There is one path to
  test, and a separate server can take over later.
- **The public portal is never part of it.** That stays with a separate server, behind its own gate.
- **It runs while ZeitBoard runs**, with the window closed too. When the computer is off or asleep the
  phone keeps what it records and catches up later.

It shares one process with the app. A second process would survive a crash of the first, but would have
to be started, watched and stopped, and people who quit ZeitBoard expect it to be gone.

`zeitboardd` stays for a computer that only serves, and gets three commands, the same on Windows and
Linux: `setup` makes the keys and the service, `pair` shows a QR Code in the terminal, and `remove`
takes the service away again.

### Connecting by QR Code or a typed code

A device that is already in asks for a code: `POST /v1/pairings`. The new device spends it on
`POST /v1/devices`. The enrolment secret, the certificate forms and "Do not check the certificate" all
go, and contracts change in place, as they may until the first release (ADR-0039).

- **The code** is sixteen characters without look-alikes: a random 40-bit secret, then 40 bits that
  bind it to the server's certificate (an HMAC of the certificate under the secret). It works once, for
  ten minutes; five wrong tries end it. The page renews it quietly, so nobody races a clock.
- **The QR Code** holds the same, with the computer's port and addresses.
- **Typing instead of scanning** needs no address: the phone finds the computer on the network, works
  out the check for the certificate it was shown, and sends the secret only if they agree. A machine
  in between learns nothing.
- **From then on** the phone trusts that one certificate, at whatever address. A server whose
  certificate the system already trusts is checked by its name instead, so renewals keep working.
- **When the router hands out a new address**, the phone tries the ones it knows, then asks the network. The
  computer answers with a port and a random number, and nothing about the person. It announces nothing by
  itself.
- **The answer** brings the home time zone, the clock and the computer's name, so none is typed.

Windows is asked once, when the first phone is connected, to let ZeitBoard answer on its ports from the
local subnet only. It has to cover networks that Windows calls public, because Windows 11 calls new
ones that by default. If the answer was No, the row says so and offers to ask again.

Settings › Sync becomes Settings › Devices, one row for each, with Remove. The assistant gets a tab of
its own.

This needs a security review before it is relied on, and its own section in `threat-model.md`.

### Nights from other places

- **Google Health and Fitbit.** Read from Google's ZIP as it came, opening only the sleep files. Two
  layouts are described: `Global Export Data/sleep-*.json`, and a newer one with `UserSleeps_*` tables.
  Neither description is Google's own, so both have to be confirmed on a real recent export.
- **Fitbit's own CSV**, a month at a time, as fitbit.com gave it.
- **Any other table.** The person says which columns hold the start and the end, and sees the first
  rows as ZeitBoard reads them.
- **Time zones.** Exports often leave them out, so the window asks, and takes days spent elsewhere. An
  hour that came twice, when the clocks went back, is settled by how long the sleep lasted.
- **The same night twice.** What the phone already sent stays out, so both can be used.
- **Paper.** Typed in, a line for each night.

Decided in [ADR-0091](decisions/0091-files-of-nights-as-they-come.md).

Garmin's, Oura's and Apple's own exports are not read in the first release. Their nights come through
Health Connect, or as a table.

### ChatGPT, calendars and help

- **ChatGPT.** The built-in server offers the sign-in; the click turns it on. ADR-0066 changes in one
  place: for the built-in server, the click replaces the configuration.
- **Calendars.** Setup uses the private address (ADR-0062), with the steps for Google, Outlook and
  iCloud and a button to the right page. Signing in to a Google or Microsoft account still needs an app
  the owner registers, so it stays in Data Sources.
- **Help from the assistant.** Once signed in, it can be asked about the open step. It is told which
  step is open and what ZeitBoard last said there, from a fixed list, and no records. It cannot press
  anything. This comes after the first round of tests, which show where people get stuck.

### The phone

- **First screen:** connect to my computer, use it without one, or look around with sample data.
- **Scanning** uses the camera only while it is open, with a library that needs no Google service.
- **Health Connect** is asked once for sleep, past data and reading in the background. The first read
  takes everything; later ones the last 30 days.
- **No nights there?** The phone names the watch apps it finds and what to turn on in them.
- **Not reachable?** It says since when, what is waiting, and what to check.
- **A newer version** is learned from the computer, so the phone asks nobody. The computer asks GitHub
  once a day if that was ticked, and says nothing about itself, not even its version.

Health Connect is part of Android 14 and later, an app from Google Play on 9 to 13, and missing on 8,
where nights are recorded by hand. When the app targets Android 17's rules, reaching a computer on the
local network will need a permission of its own.

### Backup, moving and removing

- **Save a backup** in Settings › Your data: one file, protected by a password, in a published format
  another program can open. It holds the records, choices and calendar addresses, but no sign-ins and
  no connected devices.
- **Put it back** on the first run or in Settings, or join a computer that is still there by its code.
- **Before a version changes how records are kept**, it saves a copy first.
- Decided in [ADR-0092](decisions/0092-one-backup-file-and-copies-before-changes.md).
- **Removing** keeps the records unless the box is ticked, and takes away the start-up entry and the
  firewall rule.

### GNU/Linux

The core and the server were already built and tested on Linux with every change; the desktop had never run
there. It does now, and [ADR-0094](decisions/0094-one-file-for-linux.md) says how. What it lacked:

| Missing then | How it got there |
| --- | --- |
| Icon beside the clock, notices, starting at sign-in | Wails 3 has all three on both systems. Wails 2.12, which ZeitBoard uses now, has only the notices |
| One file to run | Wails 3 builds an AppImage that carries its web view with it. On its first run ZeitBoard offers to add itself to the applications |
| Updating | A newer file offers to take the older one's place, as the setup file does on Windows |
| 12- or 24-hour clock | Read from the locale |
| Data folder | `~/.local/share/zeitboard`, not `~/.config` |
| Words | "Start with Windows" and the like say what the system is |
| Recording computer use, encrypting files | Not offered at first. Settings already points to disk encryption |

- **Wails 3** became stable on 2026-10-26. The desktop moved to it first, on Windows, so that everything
  after it is tested on what will ship ([ADR-0088](decisions/0088-wails-3-behind-one-package.md)). It
  keeps its own code for the icon and for starting at sign-in, because Wails does not say whether the
  icon is really there; Linux gets the same two in its own way.
- **GNOME shows no icon** without an extension. There, closing the window leaves ZeitBoard running and
  opening it again brings the window back; setup says so.
- **Firewalls** are usually off or open for such ports on a desktop. Where one is not, the phone's row
  shows the one command that lets it in.
- **Aimed at** Ubuntu 24.04, Debian 13 and Fedora 40 or later, on GNOME and KDE. Packages for each and
  Flathub can follow if people ask.

Windows and Android go first, with the Linux server. The Linux desktop is made and tried by machine with every
change, and is offered for download once it has passed the same tests on a real computer.

### The scripts

All twelve PowerShell files go (5,128 lines), and so do the shell copies of three of them.

| Files | Replaced by |
| --- | --- |
| `installer/install`, `update`, `uninstall`, `_zb.common` | The setup file, and Windows' own list of apps |
| `installer/install-server` | The server inside ZeitBoard, or "Only the server" in the setup file; `zeitboardd setup` on Linux |
| `installer/build-android` | The release build, and Gradle's own command for developers |
| `installer/test-installer` | A check that installs, starts, updates and removes the real setup file on a clean Windows |
| `dev`, `setup`, `validate-contracts` | One Go command in `tools`, the same on every system |
| `smoke-backend-mcp`, `smoke-local-mcp` | Go tests |

Each goes in the change that replaces it, never before. `install-update-design.md` and sections 2 and 3
of `release-checks.md` are rewritten with them.

## Order of work

Each phase lands on its own and leaves the app working.

| Phase | Work | Done when |
| --- | --- | --- |
| **A. One program** | MIT licence; move to Wails 3; server inside; the choice of what runs; setup file and AppImage built and tried on clean machines with every change; scripts removed | One file takes a clean Windows 11 to a running ZeitBoard, and ChatGPT can be signed in to, with no terminal |
| **B. Connecting** | Pairing; Windows' question; finding the computer again; the phone's first screens; Settings › Devices | A phone connects by the QR Code and by the typed code, and finds the computer after its address changes. An app and a server on two computers work the same way |
| **C. The first run** | The page of five rows; exports and tables; Health Connect's past data; calendar steps | Test 1 below passes |
| **D. Keeping it** | Backup and restore; versions and updates; removing | A move to another computer loses nothing |
| **E. Real life** | The tests below, twice; the assistant's help; the Linux desktop on a real computer | Every test passes on the same build |
| **F. Release** | The owner's decisions; signing; the download page; notes | The gate below holds |

New decision records: the server inside the app (changing ADR-0008 and 0066), pairing (superseding parts
of ADR-0045 and 0055), the setup file without scripts, and Wails 3.

## Real-life tests

Because ZeitBoard installs for one account, a new Windows account on the owner's computer is a clean
start without a second machine. Test 1 also has to pass on a Windows that has never seen a developer's
tools. Someone who has not seen ZeitBoard before should take tests 1 and 2, and the owner should take
one of them at a bad hour.

| | Situation | Passes when |
| --- | --- | --- |
| 1 | New Windows account, phone with a month of nights | A forecast within 15 minutes, no help, nothing typed but the ChatGPT sign-in |
| 2 | No Android phone; a Google or Fitbit export | The same, from the file alone |
| 3 | No records at all | It is clear what to do tonight |
| 4 | Stopped halfway, computer restarted | It goes on where it was |
| 5 | Windows answered No; wrong network; camera refused | The row says why, and one press puts it right |
| 6 | Phone away for a day; new address from the router; computer asleep | The phone catches up by itself |
| 7 | ChatGPT: cancelled, no plan, limit reached, signed out | Each says what to do, and nothing else is affected |
| 8 | Update over an older version; power cut in the middle | Records untouched; the old or the new version runs |
| 9 | Move to another computer with a backup, then connect the phone | Nothing lost, nothing doubled |
| 10 | Remove, with and without the records | Nothing left behind that was not said |
| 11 | At night, largest text, keyboard only, once with Narrator | Every step can be done |
| 12 | Two weeks of ordinary use | New nights arrive every day without anyone opening anything |
| 13 | Only the server on one computer, only the app on another, then the phone | The three keep in step, and the server is back after a restart with nobody signed in |

For each: the minutes taken, every place someone stopped, every word they misread. The owner's own
records are saved before their copy is updated, and nothing from the tests goes into the repository.

## Before the first release

**What must hold:** every test above has passed twice on the same build. The release files are built
from a tag, with their checksums. `privacy.md`, `threat-model.md` and `self-hosting.md` describe what
ships. After the release the formats no longer change in place.

**What only the owner can decide or do:**

1. ~~**A licence.**~~ MIT, chosen 2026-12-23. OpenAI's offer to use a person's ChatGPT plan is for
   open-source and locally run apps, and free signing asks for an open-source licence too.
2. **The phone app's permanent name.** `org.non24.planner` cannot change once people have installed it.
   It should be a name the owner controls.
3. **The Android signing key**, with two safe copies. Without it no update can ever be installed.
4. **Google's developer verification.** Certified Android phones are starting to refuse apps from
   unverified developers. It began on 2026-09-30 in four countries, for the larger app stores; the rest
   of the world follows from 2027, with no date given for the United States. After that, installing an
   unverified app takes a one-day wait. A full account costs $25 and needs an identity document. A free
   one covers up to 50 phones that agree one by one.
5. **Signing for Windows.** It is needed: trying the setup file on a new Windows 11 showed that Smart App
   Control, which can be on there, refuses unsigned programs outright and makes no exception for one.
   Microsoft's Artifact Signing costs about $10 a month, takes individuals in the United States and Canada,
   and shows their legal name. SignPath signs open-source projects for nothing, in its own name, but only once
   they have released. An unsigned first release would reach only people whose computers have Smart App Control
   off, and would still be warned about. The warning about a new program stays until enough people have run it,
   signed or not, so the download page says what to press.
6. **The public download page**, and whether the sign-in button may carry the ChatGPT mark.
7. **Who else tests it**, and whether there is a Linux computer to test on.

## Risks

- **Wails 3 is two months old.** Its Linux side in particular: the trials found two ways in which an AppImage
  made with it did not start or crashed on closing (ADR-0094).
- **Antivirus programs distrust new, unsigned programs.** Each release candidate is checked with
  Windows' own scanner, and reported to Microsoft if it is flagged.
- **Google is changing its exports.** The reader has to say which layout it met, and refuse one it does
  not know rather than guess.
- **Some phones stop apps in the background.** Test 12 is there to find that out.

## Not in this plan

Reaching the computer from outside the home ([`future-relay-design.md`](future-relay-design.md)), an
iPhone app, macOS, the app stores, and signing in to Google or Microsoft calendars without the owner's
own registration.

## Sources

Read on 2026-12-23:

- Inno Setup: [wizard styles](https://jrsoftware.org/ishelp/topic_setup_wizardstyle.htm),
  [installing without an administrator](https://jrsoftware.org/ishelp/topic_setup_privilegesrequired.htm),
  [closing running programs](https://jrsoftware.org/ishelp/topic_setup_closeapplications.htm)
- Wails: [version 3.0.0](https://github.com/wailsapp/wails/releases/tag/v3.0.0) and its
  [documentation](https://github.com/wailsapp/wails/tree/master/docs/mpress/content)
- Microsoft: [signing options](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/code-signing-options),
  [SmartScreen's reputation](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/smartscreen-reputation);
  [Smart App Control](https://learn.microsoft.com/windows/apps/develop/smart-app-control/code-signing-for-smart-app-control);
  SignPath Foundation: [terms](https://signpath.org/terms)
- Google: [developer verification](https://developer.android.com/developer-verification),
  [local network permission](https://developer.android.com/privacy-and-security/local-network-permission),
  [reading Health Connect](https://developer.android.com/health-and-fitness/health-connect)
- OpenAI: [sign-in for open-source and local apps](https://developers.openai.com/siwc/token-sharing-open-source),
  [who can use it](https://learn.chatgpt.com/docs/sign-in-with-chatgpt)
- The layouts of Google's exports, from a [viewer's notes](https://github.com/ckaerospace/fitbit-export-viewer)
  and a [guide](https://trackersync.app/guides/fitbit-sleep-data-export)
