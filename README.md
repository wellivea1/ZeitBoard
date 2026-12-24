# ZeitBoard

ZeitBoard is a local-first planner for people whose sleep-wake timing is free-running or highly irregular. It estimates an **observed sleep-wake rhythm** from user-controlled data, forecasts uncertain sleep and waking windows, and uses those forecasts to propose useful times for flexible tasks.

It is not a medical device, does not estimate DLMO or exact circadian phase, and does not recommend medication, light, melatonin, stimulant, hypnotic, meal, or exercise timing.

ZeitBoard is a separate project from the neighboring Zeitlog and Zeitdex workspaces. The shared `zeit` prefix is intentional branding, not shared code, history, or product scope.

## Repository layout

```text
apps/desktop                Desktop application (Go, Wails 3) and its React window
apps/android                Native Android Compose companion
apps/trusted-web-prototype  Static synthetic trusted-view prototype
apps/server                 The server: inside the desktop, or on a computer of its own
core                        Go domain, ingest, storage, estimation, and scheduling
contracts                   Versioned JSON Schemas
docs                        Product specifications, architecture, privacy, roadmap, and ADRs
installer                   The Windows setup file
scripts                     The icons, drawn from one description, and the window's rules
testdata                    Synthetic observations and projected sharing fixtures
tools                       The developer command, contract checks and trials of the setup file
```

## Current status

The planned functions are built and tested on synthetic data;
[docs/completion-plan.md](docs/completion-plan.md) records each one. That is not the same as
finished. Reviews in use still find defects in everyday tasks
([the latest](docs/usability-review-2026-11-13.md) lists what is open), and nothing here has been
through the private pilot or an independent review, which remain the acceptance gate.

- **Sleep and rhythm.** Manual nights and file imports keep raw records with append-only
  corrections, and a night's last edit is undone in one click. The Go estimator forecasts
  uncertain sleep and waking windows and refuses plainly when the evidence is thin. The clinical
  chart prints, saves as PDF, or saves as PNG.
- **Planning.** Real tasks get suggested times that stay clear of busy events and of the hours
  around predicted sleep, and none on records too old to plan against (ADR-0069). The owner can
  add an appointment as a fixed event (ADR-0068). Suggestions are
    reviewed and decided together, and each decision can be undone. The owner chooses how full a day
  may be, and a task can be kept to the hours a place is open (ADR-0078). Reaching hours can be set
  for several people, each on their own days. Weeks ahead shows the coming five weeks for booking
  things, with how far off such forecasts were on the owner's own nights (ADR-0079).

- **Calendars.** ZeitBoard reads ICS files, CalDAV, a calendar's private iCal address (read again
  every hour), and Google or Microsoft accounts signed in through an app the owner registers
  (ADR-0064). Accepted times can be written to one calendar, by CalDAV or in such an account. The
  writes use preconditions that never change the owner's own events, nor ZeitBoard's once the
  owner has changed them (ADR-0053, ADR-0065).
- **Medications.** Schedules, dose logging, opt-in reminders and a clinician context report are
  available. Missed-dose sharing is off by default per link.
- **Activity, in the shadow.** Opt-in desktop activity, Windows' power log and a Google Takeout
  export suggest nights beside the recorded ones. They do not change forecasts until a candidate
  passes the backtest gate (ADR-0031).
- **Your own server.** The self-hosted backend provides encrypted sync, server-side projections,
  passcode-protected availability links, time requests and notifications. The Android companion
  syncs Health Connect sleep, including nights recorded away from home and word of nights the
    source removed (ADR-0072, ADR-0073), shows forecasts, records a night with the same two buttons as
  the computer, ticks off tasks (ADR-0080), and records doses as taken or skipped. The owner can report a status (awake, trying to sleep, do not disturb) from the
  computer or the phone. It always ends, stays private unless the owner lets a link show it, and
  each link can show it in full, as "not a good time" only, or not at all (ADR-0070). Sharing
  that status by default and the clock follow the owner's newest choice on either device
  (ADR-0074), and the records count as current for as long as the forecast holds (ADR-0071).
- **Assistants.** The assistant and agents propose and never apply. The assistant uses the
  server's own provider key, or the owner's ChatGPT plan through a sign-in the server holds
  (ADR-0066). ZeitBoard also offers a local MCP connector, a Claude Desktop extension and a skill.
  Through the local connector an agent can propose a task, a dose or a status to report; each
  waits for the owner on Home.
- **This computer.** Local files are restricted to the owner's account. Windows can encrypt them
  by choice (ADR-0063). Everything can be exported or erased.
- Browser-only desktop preview data is synthetic and visibly labeled `Sample data`; it is not used
  by the running Wails desktop service.

## Install

There is no release yet. Until there is, make the files yourself, as below, or take those the automatic
checks keep with each change.

**Windows 10 and 11.** Run `ZeitBoard-Setup.exe`. It needs no administrator, and asks what runs on this computer:
ZeitBoard with its server, only the app, or only the server. ZeitBoard then guides through the rest: the phone,
the nights you already have, your calendar and the assistant.

**GNU/Linux**, from Ubuntu 24.04, Debian 13 or Fedora 40 on. Open `ZeitBoard-x86_64.AppImage`. It offers to add
itself to your applications, and guides through the same steps. Nobody has used it on a real computer yet, only
on test systems.

**Android 8 and later.** ZeitBoard on the computer shows a QR Code that opens the download, and another that
connects the phone.

**A server on a computer of its own**, on Windows or Linux: [`docs/self-hosting.md`](docs/self-hosting.md).

[`docs/install-update-design.md`](docs/install-update-design.md) says what goes where, how updates work and what
removing leaves.

## Build and test

You need Go 1.26 and Node.js 24, and a JDK for the phone app. The same command works on Windows and Linux:

```sh
go -C tools run ./cmd/zb setup
go -C tools run ./cmd/zb check
go -C tools run ./cmd/zb build setup       # on Windows
go -C tools run ./cmd/zb build appimage    # on Linux
```

[`docs/development.md`](docs/development.md) has the rest of it,
[`docs/architecture.md`](docs/architecture.md) and [`docs/frontend-architecture.md`](docs/frontend-architecture.md)
how it is built, and [`docs/roadmap.md`](docs/roadmap.md) what is left.
