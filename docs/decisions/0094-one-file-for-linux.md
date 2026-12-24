# ADR 0094: One file for GNU/Linux, which adds itself to the applications

- Status: accepted
- Date: 2026-12-24
- Builds on [ADR-0088](0088-wails-3-behind-one-package.md), [ADR-0089](0089-zeitboard-brings-its-own-server.md),
  [ADR-0093](0093-one-setup-file-and-a-server-as-a-service.md)

## Context

The desktop had only ever run on Windows. Every distribution of Linux has its own packages and its own
versions of the web view, and there is one of us. The setup on Windows is one file that asks for no
administrator, and Linux should ask for no more.

## Decision

1. **People download one file, `ZeitBoard-x86_64.AppImage`**, with GTK 4, WebKitGTK 6 and everything else it
   needs inside, under their own licences. It is built on the oldest system it is for, Ubuntu 24.04, and
   runs there, on Debian 13, on Fedora 40, and on what came after them.
2. **Opened for the first time, it offers to add itself to the applications**: the file moves to
   `~/.local/bin`, with an entry in the menu and an icon. It asks in a small window of its own, before
   anything recorded is opened. "Open it without adding it" is remembered for that file, and Settings can add
   it later.
3. **A newer file offers to take the older one's place, and an older one opens the newer.** The one that runs
   is asked to end first, as on Windows. ZeitBoard says that there is a newer version, and fetches nothing by
   itself.
4. **Settings › This computer removes it**, with the records or without, since no list of apps on Linux
   would.
5. **The icon stands beside the clock where the desktop has a place for one.** GNOME has none without an
   extension. There ZeitBoard goes on when its window closes, says so once, and comes back when it is opened
   again. The menu entry has "Quit ZeitBoard" as well.
6. **The web view keeps its sandbox where the system allows one.** WebKitGTK 6 ends the whole program where it
   cannot make it: where bubblewrap or xdg-dbus-proxy is missing, as in Debian's KDE, and on Ubuntu since
   23.10, which lets no unknown program make one. ZeitBoard tries before it opens a window, and goes without
   there. The window shows only ZeitBoard's own pages, which load nothing from anywhere.
7. **The unpacked file stays until the web view's own processes have ended.** The AppImage's starter puts it
   away as soon as ZeitBoard ends, and they crashed on a program that was gone, every time. A process that
   does nothing else holds it a few seconds longer.
8. **Nothing else takes our libraries for its own.** A browser that ZeitBoard opens gets the computer's own
   environment back.
9. **The data lies in `~/.local/share/zeitboard`**, not among the settings in `~/.config`, because it is what
   somebody has recorded.
10. **A firewall is named, not changed.** There is no one way to ask one on Linux. Where ufw or firewalld may
    keep a phone out, the command that lets it in is shown under the QR Code.
11. **Recording when the computer is in use, and encrypting the files, stay on Windows.** Where they are not
    possible, the window does not mention them.

## Consequences

- Every change builds the file and adds, updates and removes it for real, on a screen without a person
  (`tools/internal/trysetup`). GitHub's Ubuntu forbids the sandbox, so point 6 is tried there each time.
- The first trials found points 6 and 7, a graphics library that some desktops lack, and rows of the window
  that kept their old height in this web view.
- The file is about 85 MB. It needs glibc 2.38 or later, which no supported system lacks.
- Somebody has to try it on a real computer with GNOME and with KDE before it is offered for download: the
  trials have no graphics card, no Wayland and no sleep mode.
- Packages for each distribution and Flathub can follow if people ask.
