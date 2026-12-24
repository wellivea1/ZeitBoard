# ADR 0093: One setup file for Windows, and a server as a service

- Status: accepted
- Date: 2026-12-23
- Replaces the PowerShell scripts of `scripts/installer`
- Builds on [ADR-0089](0089-zeitboard-brings-its-own-server.md), [ADR-0090](0090-devices-join-with-a-code-used-once.md)

## Context

Installing ZeitBoard took Git, a clone and a script that built it from source. The server was a second
script, run by an administrator, with a certificate, an address and a firewall rule to arrange by hand. The
owner asked for one file, and for the server and the app to be able to live on different computers.

## Decision

1. **People download one file, `ZeitBoard-Setup.exe`.** It installs, updates, repairs and removes. It is
   made with [Inno Setup](https://jrsoftware.org/isinfo.php), which has solved replacing files in use,
   removing cleanly and following Windows' dark mode; we draw its one page.
2. **It asks what runs on the computer**: ZeitBoard with its server, only the app, or only the server. The
   program is the same in the first two, so the answer is one word in `installed.json` beside it, and
   Settings can change it later.
3. **The first two are for one account and need no administrator.** They go to
   `%LOCALAPPDATA%\Programs\ZeitBoard`.
4. **"Only the server" is a Windows service**, because it runs with nobody signed in. Its own setup is
   carried inside the one file and started with an administrator's rights, which Windows asks for. The
   program lies in `Program Files`, where only administrators can change what the service runs.
5. **`zeitboardd setup`, `pair` and `remove` do the work**, and the setup file only calls them. They are the
   same on Linux, where they make a systemd unit. Setting up again updates what is there.
6. **The service has an account of its own**, `NT SERVICE\ZeitBoardServer`, or `zeitboard` on Linux. It may
   write to its folder and to nothing else of anyone's. The key of its certificate is readable by that
   account alone: whoever shows a code beside it needs only the certificate itself.
7. **A server's certificate is replaced only where there is none, or none that works**, never because it
   could not be read. Every connected device knows that one certificate, and would be cut off.
8. **An update asks ZeitBoard to close, and opens it again.** The new program first says whether it starts
   on this computer (`--check`, which opens nothing of the owner's), so that the old one is let go only
   then. A setup file older than what is installed changes nothing, because older programs refuse newer
   records ([ADR-0092](0092-one-backup-file-and-copies-before-changes.md)).
9. **Removing takes back what Windows was told**: starting at sign-in, the firewall's rules, the service,
   and the web view's cache. The records stay unless "Delete everything I have recorded as well" is ticked.
10. **What else is needed is fetched by its checksum, or from its maker.** The build fetches the Inno Setup
    compiler with a SHA-256 written in the source. Where Windows is missing WebView2, setup fetches it from
    Microsoft.
11. **One Go command replaces the developer scripts**: `go -C tools run ./cmd/zb`, on every system.

## Consequences

- Every change is tried by installing, updating and removing the real file on a clean Windows
  (`tools/internal/trysetup`). The first time this was done it found four faults that no other test had,
  among them the one behind point 7.
- A signature is not optional for a release to others. Windows' Smart App Control, which can be on in a new
  Windows 11, refuses unsigned programs and makes no exception for one of them.
- A server set up by the old script is not taken over: its configuration names things that are gone.
  [`self-hosting.md`](../self-hosting.md) says how to replace it.
- The update needs the person to download the file. ZeitBoard says that there is a newer one, and fetches
  nothing by itself.
