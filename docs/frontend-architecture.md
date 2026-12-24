# Desktop frontend architecture

Status: implemented and enforced as of 2026-07-19.

This document defines the maintainability boundary for the Wails React
frontend. The product and interaction rules remain in `ui-ux-design.md`; the
visual refactor decisions remain in `ui-refactor-plan.md`.

## Module boundaries

- `src/App.tsx` owns the application shell and route selection. It imports
  screen modules directly and does not contain screen implementations.
- `src/screens/*Screen.tsx` owns route-level orchestration. Each module exports
  exactly one screen and stays below 600 lines. Large screen-specific sections
  live in a subdirectory such as `src/screens/settings/`.
- `src/components/` owns reusable visual objects and charts. Proposal cards and
  rhythm visuals are shared instead of copied between screens.
- `src/data/` is the only UI layer that knows how to locate Wails methods. Each
  adapter validates and normalizes an unknown DTO before returning typed UI
  data. `wailsBridge.ts` owns method discovery and binding. The calendar adapter additionally reconciles source
  ownership, source metadata, interval semantics, unique segment identifiers,
  and consecutive civil dates before any local response renders. The
  medication adapter similarly reconciles unique definition/event IDs,
  references, private display labels, stored-event counts, civil timestamps,
  strict schedule shape, unique clock times, reminder-service state, occurrence
  status/count totals, estimator-horizon coverage, neutral context labels,
  export counts, and the no-fixture invariant. The clinician-report adapter
  additionally reconciles date order, row and adherence totals, exact-present
  legend kinds, drift bounds, mandatory redactions, canonical filenames, and
  the offline HTML policy before anything renders or downloads.
- `src/state/` owns state that genuinely spans routes. Small invalidation
  signals, such as sleep-data and calendar changes, remain explicit events
  rather than a second application store.
- `src/theme/` owns preset definitions, persistence, and root data attributes.
  Theme presets change semantic tokens; components do not branch on preset
  names.

Screens and components must not import generated Wails packages or read
`globalThis.go` directly. The Go service remains responsible for domain work
and for mapping private domain objects to explicit DTOs.

## Visual composition

The desktop uses one primary surface per screen. Rules, spacing, and type
establish hierarchy inside that surface. Cards are reserved for objects with
their own lifecycle, such as proposals, sleep entries, tasks, and chat action
cards.

Overview has an additional structural contract because it is the primary
fatigue-state screen:

1. one `overview-surface`, with no generic nested panels or metric cards;
2. a dominant current-state band;
3. a cycle strip derived from the same estimate source as Overview;
4. compact sleep/drift facts, a 72-hour operational outlook, evidence quality,
   conditional attention, and the trust boundary;
5. an honest empty/refusal state when no estimate exists.

The cycle strip visualizes the estimated waking span and predicted sleep. The
exact useful-task window remains text because the current Overview DTO exposes
it as a formatted label, not structured numeric bounds. The UI must not parse
that prose to manufacture chart precision.

Calendar has a route-specific ownership contract: source administration stays
in a compact rail at desktop widths while the civil-time board remains the
primary surface; below the tablet breakpoint the board precedes source
administration. Forecast windows are background bands, fixed events are
rectangular foreground blocks with overlap lanes, and exact event details are
available through an inspector and semantic table. The board owns its internal
horizontal scroll at narrow widths and may not widen the document.

Medications uses one ruled workspace rather than nested cards: quick logging
and the civil-time evidence ledger remain primary, while definition management
stays in a compact rail. Observed, predicted, and unavailable rhythm context
are text-qualified. Correction and permanent erasure are separate editors;
the latter cannot submit until the exact `DELETE` token is entered. Schedule
editing is a compact field grid in that rail. The feasibility surface uses a
ruled occurrence table with contained horizontal scrolling, neutral
inside/outside/out-of-horizon language, explicit DST-gap rows, and attributed
clinician text; it never turns forecast context into a warning bubble. The
collapsed clinician-report section expands into ruled controls and preview
rather than cards. Its paged clinical-day chart owns narrow-width scrolling,
exposes semantic tables, marks changed controls as stale, and disables export
until the exact preview settings have been regenerated.

`styles.css` contains global tokens, resets, shell primitives, and established
shared components. Reworked route-specific composition lives in
`src/styles/*.css`. New component CSS uses spacing, radius, type, and color
tokens rather than raw colors or ad-hoc radii.

## Data and privacy semantics

- Sample fixtures are labeled `Sample data` and are never presented as local or
  synced output. They are used only when the desktop bridge is absent. Missing
  methods, invalid DTOs and failed reads in the desktop produce unavailable
  states with recovery actions; see ADR-0036.
- Overview and its cycle strip render together only when both DTOs are
  estimated and come from the same source.
- Suppressing a sleep entry appends an `excluded` correction. The immutable
  observation and correction history remain in export and sync history.
- Looking at a file of nights and bringing it in are separate calls. The app
  holds the file between them; the window has a token for it, never its path.
  What is brought in is worked out again then, so nights that arrived meanwhile
  are not doubled (ADR-0091).
- Home is the setup until that is finished (`src/screens/setup/`). Go keeps
  what was finished and skipped, and works out what is done from the records;
  the window words it.
- ICS and CalDAV preview/commit are likewise separate. CalDAV passwords are
  cleared after every request. Imported sources require typed `REMOVE`
  confirmation; the UI never presents imported events as editable or includes
  them in the app-owned export.
- Permanent deletion is a different binding and requires the exact `DELETE`
  token. It removes the observation, correction history, and local sync payload
  rows, then checkpoints the WAL and vacuums SQLite. IDs already sent to the
  backend remain only in the erasure outbox until tombstones propagate; no
  sleep payload remains there.
- Medication edits and exclusion append corrections to immutable raw events.
  Medication event/definition deletion uses separate `DELETE`-confirmed
  bindings and compacts the same local SQLite/WAL boundary. M-B schedule input
  is explicit, revision-checked intent; reminders require a separate opt-in and
  forecast labels never move a time. M-A through M-C have no browser fixture
  fallback, sync projection, assistant context, or interaction check. M-C
  report HTML is generated by Go only after typed confirmation; labels and
  notes are opt-in, mandatory redactions are visible, and no network fallback
  exists.
- Database erasure does not claim to remove copies held by external backups,
  filesystem snapshots, storage-device wear leveling, or a medication label
  already delivered to OS-managed notification history.

## Enforced standards

`npm run lint` runs ESLint and `scripts/lint-ui-standards.mjs`. The UI standards
check enforces:

- a 600-line ceiling for screen and component modules;
- one exported screen per `*Screen.tsx` module;
- no recreation of the former `SecondaryScreens.tsx` monolith;
- no direct Wails access from screens or components;
- the structural Overview contract;
- required design tokens and token-only colors/radii in route styles.

ESLint also limits complexity and nesting in UI modules. These checks are
architecture guards, not substitutes for tests or visual review.

## Review disposition

| Finding | Resolution |
|---|---|
| Nine screens shared a 2,512-line module | Split into one route module per screen; Settings sections and shared visuals extracted |
| The first U-B pass restyled cards but did not build the specified Overview | Rebuilt as a status band, cycle strip, fact rows, confidence, attention, and trust within one surface |
| Overview and Rhythm fixture labels contradicted each other | Consolidated the fixture values so state, wake duration, forecast, drift, and useful window agree |
| Seven adapters copied Wails method discovery | Centralized in `src/data/wailsBridge.ts` |
| UI architecture was convention only | Added ESLint limits and the repository-specific UI standards check |
| Theme selection was a text control | Replaced with a visual preset manager with previews and explicit selected state |
| Synthetic previews exposed enabled controls with no action | Removed the dead affordances; preview surfaces now remain visibly read-only |
| Calendar was a synthetic board with oversized card-like composition | Replaced it with validated real-source adapters, dense rules, background forecast bands, overlap lanes, explicit ownership controls, and contained narrow-width scrolling |
| Repository checks could hide native Go failures | One developer command, `tools/cmd/zb`, that ends with an error when any tool it runs does |

Rhythm-linked appearance switching is implemented under ADR-0021. The
agent-readable appearance action remains deferred until a desktop-local agent
surface exists. The U-E chronological hover probe is implemented with strict
local civil-date/zone normalization and an imperative, no-rerender overlay;
the network-facing server/MCP projection retains civil dates but deliberately
omits raw local zone identifiers.
