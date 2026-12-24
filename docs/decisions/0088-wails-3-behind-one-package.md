# ADR 0088: Wails 3, behind one package

- Status: accepted
- Date: 2026-12-23
- Changes [ADR-0001](0001-monorepo-and-runtime-stack.md), which chose Wails 2

## Context

The setup plan ([`setup-plan.md`](../setup-plan.md)) needs a desktop for GNU/Linux, one file to
install, and the same behaviour on both systems. Wails 2 has no icon beside the clock and no start at
sign-in on Linux, and no way to make an AppImage. Wails 3 has been stable since 2026-10-26.

The move had to be small enough to trust. Ten files of the desktop called the toolkit directly, and
its types reached into their tests.

## Decision

1. **Wails 3.1.0**, pinned. 3.2.0 came out on the day of this decision, so it waits.
2. **One package calls it.** `apps/desktop/internal/shell` holds the file dialogs, the browser and the
   announcements to the window. `main.go` makes the application and its window. Nothing else in the
   desktop names Wails, so the next move changes those two places.
3. **The window finds the app through one module.** `desktopRuntime.ts` loads the toolkit's script from
   the program itself, so the two are never of different versions, and offers the same two things as
   before: methods by name, and announcements. A browser preview has no such script and shows sample
   data.
4. **ZeitBoard keeps its own icon beside the clock and its own start at sign-in** on Windows. The
   toolkit has both, but does not say whether the icon is really there, and closing the window hides it
   only when it is. Linux gets its own versions of the same two packages.
5. **The toolkit logs nothing.** It would log every call with its arguments and its answer: nights,
   doses and notes.
6. **No Wails command.** `go -C tools run ./cmd/zb` builds the program with Go and npm alone, and gives
   it its icon, manifest and version.
7. **The real app in a browser**, for working on it, is a build with the `server` tag. No build that
   anyone installs has it.

## Consequences

- All 318 desktop tests and 823 window tests pass on it, and the real window hides, comes back, starts
  hidden and quits as before.
- **Quitting no longer returns at once.** Wails 3 waits for shutdown, and shutdown waits for the icon's
  own thread. A quit from the icon's menu hung until it stopped waiting for the toolkit. A test holds
  that now.
- **The page's own colour is there before the page**, so opening ZeitBoard at night is not a white
  flash.
- The program's size is unchanged (22 MB), and the desktop needs 19 fewer indirect dependencies (16, from 35).
- The desktop compiles for Linux from Windows, without a C compiler (`-tags purego`). What ships for
  Linux is built on Linux.
