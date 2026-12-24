# Verification record

Most recent local verification: Windows 11 on 2026-09-08.

## 2026-09-08 product quality pass

- `npm run check:web`: formatting, ESLint/UI standards, TypeScript, 397 desktop tests in 54 files, 6
  trusted-view tests in 2 files, and both production builds pass. Three existing Fast Refresh export
  warnings remain; no lint errors.
- `go test ./core/... ./apps/desktop/... ./apps/server/...` passes. Desktop tests were rerun after
  the task DTO and civil-time fixes and pass, including exact constraint round-trips across
  DST/travel, stale revisions, invalid mixed timestamp representations and nonexistent civil times.
- `go vet ./core/... ./apps/desktop/... ./apps/server/...` passes.
- `scripts/dev.ps1 -Action check -Component contracts`: all 29 versioned fixtures, standalone tools
  tests/vet and schema validation pass.
- `scripts/dev.ps1 -Action check -Component android`: unit tests and lint pass. This is not a new
  real-device or wearable collection trial.
- `scripts/dev.ps1 -Action build -Component desktop`: native Windows/amd64 production build succeeds
  at `apps/desktop/build/bin/ZeitBoard.exe`.
- Clean production browser smoke: Home and all ten remaining route/tab destinations open with no
  render failures or console warnings/errors.
- Desktop and 390px viewport review: all eleven route/tab destinations stay within document width.
  Calendar/chart content retains its internal scroll. Settings and the assistant remain usable at
  narrow width.
- An ignored, synthetic bridge harness verifies task editing/save, visible narrow task actions,
  service failure withholding and successful Home recovery. It does not read or change a personal
  database or call a provider. Temporary hot-reload errors during source replacement were excluded
  from the clean production smoke; they are not counted as a passing runtime test.
- `git diff --check` passes. Test/build artifacts and the review harness remain ignored. The
  installed desktop and personal data store were not replaced.

The review and limitations are in
[`product-quality-review-2026-09-08.md`](product-quality-review-2026-09-08.md). Earlier verification
records below are historical, not the current test count.

## 2026-07-22 passing checks

- Frontend formatting, ESLint, and repository UI standards. The UI guard passed
  with 16 screen modules and 10 component stylesheets.
- Frontend TypeScript and production builds for the desktop and trusted-view
  workspaces.
- Frontend tests: 30 desktop test files with 213 tests, plus 2 trusted-view test
  files with 6 tests.
- `scripts/dev.ps1 -Action check -Component desktop`: desktop production build.
- `scripts/dev.ps1 -Action check -Component core`: Go formatting, tests, and vet
  for `core` and `apps/desktop`, including the Windows tray package.
- `scripts/dev.ps1 -Action build -Component core`: Go builds for `core` and
  `apps/desktop`.
- `scripts/dev.ps1 -Action check -Component server`: server formatting, tests,
  and vet, including the server/MCP projection privacy allowlist.
- `scripts/dev.ps1 -Action check -Component contracts`: deterministic drift
  check for 26 v1 fixtures plus 3 v2 fixtures, tools tests/vet, and schema
  validation.
- Native Wails production build at `apps/desktop/build/bin/ZeitBoard.exe`.
- Android `testDebugUnitTest`, `lintDebug`, and `assembleDebug`; U-G changes no
  Android source.
- Browser QA of the medication clinician-report workflow at 1440 x 900 and
  390 x 844: no page-level horizontal overflow, no console warnings or errors,
  and the dense chart, tables, controls, and explicit internal chart scrolling
  remained usable. Changing report controls invalidated export until a fresh
  preview was generated, and export stayed disabled until the exact `EXPORT`
  confirmation was entered.
- Sleep erasure regression: suppression remains exportable and excluded from
  effective reads; hard deletion removes observation/correction rows and the
  unique payload marker from the compacted SQLite database and WAL.
- Medication evidence regression: exclusion remains an append-only correction
  and stored evidence remains countable/exportable; event erasure removes the
  selected event and correction chain without deleting its definition, while
  medication erasure removes the definition and all dependent evidence. Both
  paths remove unique payload markers from the compacted SQLite database and
  WAL.
- Medication schedule regression: strict as-needed/fixed/cycling validation,
  explicit IANA zones, civil cycle boundaries, DST gaps, first repeated-time
  occurrence, and real estimator-horizon collision counts pass. Reminder tests
  verify explicit opt-in, claim-before-notify, durable at-most-once behavior,
  no retry after notification failure, inactive-definition pause, private-label
  control-character normalization, immutable claims, and erasure cascade.
- Medication clinician-report regression: local civil range and DST handling,
  observed and inferred sleep layers, opt-in forecast and private fields,
  pseudonymized medication labels, explicit taken/skipped adherence only,
  rhythm-context annotations, selected-range drift, and robust descriptive
  before/after medication-start association all pass. Export requires the exact
  confirmation phrase and emits canonical, script-free standalone HTML with a
  restrictive CSP, complete chart text alternative, mandatory redactions, and
  no IANA zone identifier. A transient renderer pass also exercised the full
  standalone document outside the desktop response adapter.
- Rhythm-context regression: the four non-diagnostic marker kinds and manual,
  user-reported provenance are schema-closed; SQLite rows are immutable; local
  civil inputs reject future times and DST gaps while selecting the first
  repeated-time occurrence; and adding a marker leaves the estimator projection
  unchanged under an exact deep comparison. Contract-shaped export passes,
  trusted-view contracts reject markers and private notes, actogram joins reject
  a marker whose explicit zone does not match the row clock, and hard erasure
  removes a unique private note from both the compacted database and WAL.
- Calendar ownership regression: bounded ICS/CalDAV preview and import,
  recurrence/DST parsing, immutable imported rows, and source erasure all pass.
  Erasure removes private labels, titles, locations, notes, and saved endpoints
  from both the compacted SQLite database and WAL. Text-free scheduler
  projection, task/sleep/event stale-decision refusal, app-owned approval
  materialization, rejection, undo, and import-free ICS export also pass.

The check wrapper itself was also corrected: native Go, npm, Wails, contract,
and Gradle failures now propagate as a non-zero script result.

## Real-history import and estimator gate

Only aggregate results are recorded here. Raw exports, converted observations,
the validation SQLite databases, rendered charts, and detailed refusal points
remain private and ignored.

The finalized digital source conversion accounted for every source row:

| Stage                                                                | Count |
| -------------------------------------------------------------------- | ----: |
| Finalized Fitbit files read                                          |    35 |
| Source rows read                                                     |   923 |
| Exact overlapping rows                                               |   105 |
| Rows outside 2021-2023                                               |    80 |
| Included observations                                                |   738 |
| Included observations under 3h, classified as nap                    |     1 |
| Matching superseded files excluded (`Old` / `Incomplete` / `weekly`) |    26 |

Against a fresh ignored database, preview reported 738 ready, 0 duplicate,
and 0 invalid rows. Commit imported all 738 atomically. A second preview
reported 0 ready, 738 exact duplicates, and 0 invalid rows. The digital
history covers late October 2021 through December 2023.

The five original handwritten-chart pages were source-reviewed without OCR.
Their 241 labeled day rows use the Sleep Diary report's 18:00-to-18:00 layout.
Grid-aligned five-minute boundary estimates were visually checked on full-page
overlays. The date-complete review ledger contains 243 explicit statuses: 223
`confirmed_sleep` entries and 20 `confirmed_no_observation` entries. There are
two more statuses than chart rows because two rows contain two sleep episodes;
`confirmed_no_observation` means that a row was checked and contains no new
episode start, not that the owner did not sleep.

Eight chart episodes overlap finalized Fitbit records and were reserved for a
source-accuracy check. Across their 16 start/end boundaries, absolute chart
error versus Fitbit was 23.2 minutes mean, 10.0 minutes median, 55.5 minutes
P90, and 127 minutes maximum. The primary benchmark therefore uses 215 chart
episodes from before Fitbit begins and retains the eight overlap episodes only
for calibration. Its 232 chart rows produce a 234-status ledger: 215 confirmed
sleep entries and 19 explicitly checked rows without a new episode. Conversion
reported all 234 rows, wrote 215 observations, and silently skipped none.

The combined import used 738 Fitbit observations plus those 215 non-overlapping
chart observations. On a fresh ignored database, the source previews reported
738 and 215 ready with zero invalid rows. Their commits appended all 953
observations atomically; repeat previews reported 738 and 215 exact duplicates
with zero ready or invalid rows. The measured conversion used one owner-selected
zone; no travel-zone inference was applied.

The combined backtest used 952 principal episodes; the remaining observation
was the reported Fitbit nap. With the seven-episode minimum, all 945 eligible
holdouts were accounted for as 809 evaluations plus 136 typed refusals
(coverage 0.856). Every refusal was `ambiguous_cycle_index`.

| Candidate  | Scale | Evaluations | Refusals | Coverage | Median error | Mean error | P90 error | Hit rate | Mean window |
| ---------- | ----: | ----------: | -------: | -------: | -----------: | ---------: | --------: | -------: | ----------: |
| Baseline   |  1.00 |         809 |      136 |    0.856 |       1.71 h |     2.40 h |    5.41 h |     0.78 |     14.71 h |
| Tighten-75 |  0.75 |         809 |      136 |    0.856 |       1.71 h |     2.40 h |    5.41 h |     0.72 |     13.31 h |
| Tighten-50 |  0.50 |         809 |      136 |    0.856 |       1.71 h |     2.40 h |    5.41 h |     0.66 |     11.91 h |

Baseline confidence calibration:

| Confidence | Evaluations | Hit rate | Median error |
| ---------- | ----------: | -------: | -----------: |
| High       |          28 |     0.61 |       1.23 h |
| Medium     |         386 |     0.81 |       1.42 h |
| Low        |         395 |     0.77 |       2.19 h |

Measured decision: keep the production uncertainty scale at 1.00. Tighten-75
reduced mean width by 1.40h but lost 6 percentage points of hit rate;
Tighten-50 reduced width by 2.80h but lost 12 points. Point error did not
improve. The chart-inclusive baseline also improves on the digital-only run's
1.77h median, 2.50h mean, and 5.65h P90 errors while preserving its 0.78 hit
rate. A sensitivity run that allowed the eight lower-precision chart overlaps
to merge into Fitbit changed only median error, from 1.71h to 1.70h at displayed
precision; the decision is unchanged. The low-versus-medium error delta and
the high bucket's lower hit rate justify testing an explicit confidence-window
calibration or misfit candidate next, but no such signal ships without a
positive delta against this combined baseline.

## Visual verification

- Reviewed unavailable and populated Rhythm Context states at 1440x900 and
  390x844 in Paper, Dark, and High contrast. The ruled entry/ledger layout stays
  within the page, all four marker kinds remain shape-distinct, exact date/zone
  matches are duplicated across both actogram plots, the forecast remains off by
  default, and the screen-reader table reports the same context. The export
  control discloses that owner export includes private notes. Typed `DELETE`
  enables the permanent-erasure action only after the explicit copy distinguishes
  physical deletion from observation suppression. Runtime console review
  reported no warnings or errors; the temporary contract-shaped preview was
  removed and appearance and viewport overrides were reset.
- Reviewed the real Medications workspace with unavailable-service and populated
  bridge states at 1440x900 and 390x844. Definition setup, compact quick log,
  observed/predicted/unavailable timing context, correction, exclusion, typed
  hard-erasure controls, the user-authored schedule editor, reminder disclosure,
  neutral feasibility counts, and DST gap copy remained legible and contained.
  At 1440x900 the 1425px document had no off-viewport elements; at 390x844 the
  document remained within its 375px layout viewport while the 720px occurrence
  table scrolled only inside its named 315px region. Runtime console review
  reported no warnings or errors, and the viewport override was reset.
- Reviewed the real-calendar replacement at 1440x900 in the browser fixture:
  source administration remains a compact rail, forecast ranges remain
  background bands, fixed events use rectangular overlap lanes, exact event
  details open in the inspector, and the document has no horizontal overflow.
- Repeated Calendar at 390x844. The primary board precedes source
  administration, date controls collapse to two compact rows, the 620px civil
  board scrolls inside its column, and the document remains within the 375px
  layout viewport. Runtime console review reported no warnings or errors.

- Manually reviewed Overview and Rhythm at 1440x900 in Paper, Dark, Pitch black,
  Amber, and High contrast, with reduced stimulation both off and on. Appearance
  was restored to Auto with reduced stimulation off after the matrix.
- Reviewed the U-E time probes on Overview, actogram, drift, and Calendar at
  1440x900. The actogram second plot resolved to the following civil day,
  forecast positions stayed explicitly predicted, drift reported observed and
  fitted onsets, and edge chips remained inside their tracks.
- Repeated probe and containment checks with a 390x844 viewport override in
  High contrast + reduced stimulation. Overview and Calendar did not widen the
  page; the actogram retained internal horizontal scrolling while the document
  stayed at viewport width; the drift screen-reader table remained semantic
  without contributing its intrinsic column width to page overflow.
- Pointer movement, chart scrolling, and route changes left at most one probe
  visible. Runtime console review reported no warnings or errors. Paper, Amber,
  and High contrast probe chips were visually reviewed; theme contrast tests
  cover all five presets. Appearance and viewport overrides were reset.
- Overview measured approximately 693px high (77% of the viewport) with one
  primary surface and no nested generic panels or metric cards.
- Rhythm's actogram measured approximately 568px high and stayed within the
  desktop viewport.
- Overview had no page-level horizontal overflow at 900x900 or 390x844. The
  navigation rail scrolls internally at narrow widths as designed.
- The 390x844 Rhythm pass exposed chart overflow propagating to the page. The
  final CSS paint-contains that overflow at `.actogram-panel` while preserving
  horizontal scrolling in `.actogram-chart`; hidden screen-reader tables use
  fixed layout so added columns cannot widen the page. The UI standards check
  guards these rules and the readable 760px double-plot width.
- Reviewed the U-F Data Sources and Sharing remediation at the native 1280x720
  viewport and 390x844 in Paper, system Dark, Amber, and High contrast. Data
  Sources leads with a two-column provenance ledger and fits source status plus
  both input paths above the native fold. Sharing reports that no link exists,
  marks all relationship rows `Example only`, and uses no avatar or profile
  card. Both routes use one ruled workspace, contain zero generic `.panel`
  descendants, and reported zero page-level horizontal overflow. At 390 px the
  ledgers collapse to label/value rows; the eight route icons remain reachable
  while their internal scrollbar is visually suppressed. An exact 1440x900
  metric pass also found no overflowing main-content descendants. Appearance
  was restored to Auto and the viewport override was reset.
- Installed the rebuilt debug APK on `Pixel_10_Pro_XL_API_36_1` and reviewed
  Status, Correct, Medication, and Settings in portrait. The generic section
  `Panel` is absent; rules and headings separate content without reducing the
  44/48 dp control targets. Rotated the same AVD to landscape for the large-width
  Settings check. Accessibility bounds proved the content column was 2040
  physical pixels (680 dp at 480 dpi) after correcting the modifier order;
  before that fix it incorrectly filled the 2992 px screen. Portrait was
  restored. Logcat contained no app crash or ANR, and no text or control clipped.
- Reviewed U-G's shared proposal surfaces at 1440x900 and 390x844 in system
  Dark, Paper, and High contrast. Approvals rows measured 144/143 px at desktop
  width and 220/217 px at narrow width; the first Tasks proposal measured 299
  px instead of the prior 431 px. The narrow appearance picker measured 347 px
  instead of 821 px. Both widths retained zero page-level horizontal overflow,
  every icon-only route link retained an accessible name, and the browser
  console reported no warnings or errors. Auto appearance and the browser
  viewport were restored after review.
- Reinstalled the current debug APK after U-G and repeated the four portrait
  routes plus Settings in landscape on `Pixel_10_Pro_XL_API_36_1`. The app
  process remained live, portrait rotation was restored, and logcat contained
  only emulator/graphics compatibility warnings rather than an app exception,
  crash, or ANR.

## Previously verified artifacts

Verified on Windows 11 on 2026-06-15 and 2026-06-16:

- Pinned local Node.js and Wails setup, Go modules, Java/Gradle detection, npm
  installation, and deterministic fixture generation.
- Native Wails production build at `apps/desktop/build/bin/ZeitBoard.exe` and a
  hidden Windows launch health check.
- Android debug APK at
  `apps/android/app/build/outputs/apk/debug/app-debug.apk`.
- Desktop overview and trusted-view browser screenshots in `docs/screenshots/`.

## Desktop-local agent endpoint (ADR-0028)

Verified on Windows 11 on 2026-07-26, after the Phase 4 review:

- Full suites green: gofmt clean; `core` 10, `apps/desktop` 4, `apps/server` 7 package groups pass
  `go vet` and `go test`; 29 contract fixtures verified and validated; 222 desktop frontend tests;
  TypeScript typecheck; ESLint plus the UI-standards check; 33 installer library tests.
- **Endpoint gates** (`internal/localagent`): non-loopback callers, absent or invalid bearer tokens,
  and requests carrying an `Origin` header - including a present-but-empty one - are refused.
  `Header.Get` cannot distinguish an empty header from an absent one, so the check tests for
  presence.
- **Descriptor ACL**: a Windows-only test asserts the published descriptor has a _protected_ DACL
  with exactly one entry, for the current user. `os.Chmod(0600)` alone does not achieve this on
  Windows, which is why the explicit DACL exists.
- **Medical safety**: the post-provider screen is reachable. A benign prompt whose model answer
  smuggles a dosing directive is refused, while an ordinary scheduling answer using "you
  should"/"take the 3 PM slot" is not. Decision questions about an unknown medication name ("how
  much Hetlioz should I take?") refuse via the phrasing rule; ordinary planning ("when should I take
  my lunch break?") does not.
- **Publish transaction**: a half-published install (pending marker present, or a declared component
  missing) fails validation closed; completing clears the marker only after every declared artifact
  validates. A test asserts the transaction is actually invoked by `install.ps1` and `update.ps1`.

Not verified here: the end-to-end voice path through a real MCP client, which
needs a running desktop app and a GUI session. `scripts/smoke-local-mcp.ps1`
covers it manually and was confirmed to fail closed when the bridge is absent.
(It first completed a real session on 2026-09-27; see "The voice-client path
survives restarts".)

## Architecture and performance hardening

Verified on Windows 11 on 2026-07-27 against the disposition ledger in
[`architecture-performance-review-2026-07-27.md`](architecture-performance-review-2026-07-27.md):

- `go test` and `go vet` pass for every core, server, and desktop package. The
  isolated tools module also passes both commands. The desktop application,
  local MCP companion, server MCP companion, and server daemon compile.
- Contract validation passes, and fixture regeneration verifies the exact set
  of 29 synthetic files from the shared manifest.
- Desktop frontend: 38 files / 243 tests pass. Trusted-view prototype: 2 files /
  6 tests pass. Both TypeScript checks, ESLint, the 19-screen UI architecture
  guard, formatting, and production Vite builds pass. Bundle output contains
  separate route, assistant, and clinician-report chunks.
- Android JVM tests were forced to rerun. `lintDebug` and `assembleDebug` pass.
  `connectedDebugAndroidTest --rerun-tasks` ran 4 tests successfully on the
  requested `Pixel_10_Pro_XL_API_36_1` API 36 AVD.
- The freshly installed APK was visually checked on Status, Correct sleep, and
  Medication event after navigation transitions settled. The screens retain
  the ruled desktop-aligned hierarchy, compact fields/actions, minimum touch
  targets, and no generic bubble-panel treatment or clipping.
- Installer policy, transaction, rollback, no-op update, ACL marker, and static
  wiring coverage reports 45 passed and 0 failed. All modified PowerShell files
  also pass the language parser.
- Focused proposal store/API tests cover active-first stable pagination,
  high-water exclusion of concurrent inserts, opaque snapshot cursor
  round-trips/tamper rejection, joined one-use nonces, and cross-device
  decisions.
- One-iteration benchmarks on the Ryzen 5 6600U verify linearized backtesting:
  100 episodes 1.6 ms, 1,000 episodes 42.6 ms, 10,000 episodes 164.3 ms, and
  20,000 episodes 291.8 ms. These are local diagnostic measurements, not
  release latency guarantees.
- `git diff --check` is clean. `git fsck --full` reports no missing or corrupt
  objects; its dangling blobs are ordinary unreachable edit objects from the
  interrupted work session.

The connected suite validates Android persistence and process-recreation
behavior but does not seed real Health Connect provider records. Paging,
source-offset, duplicate-revision, permission-loss, DST gap/overlap, and
last-good-snapshot behavior are covered by adapter/repository tests.

## Availability portal foundation (ADR-0029)

Verified 2026-07-31 for slice P5-a. The portal is not exposed: every check
below runs against a loopback test server or an in-process handler.

**Projection firewall.** The canary suite plants distinctive values in six
private fields — device label, observation ID, source record ID, task title,
correction ID, and the owner's private share label — then drives the portal
with real materialized data derived from twelve principal sleep episodes. No
canary appears in any public response body, in any response header, or in the
portal database file bytes, including the write-ahead log. The database check
reads raw file bytes rather than querying, so an unexpected column would still
fail it. The materializer's output is asserted separately: it carries no canary
and no `confidence`, `explanation`, or `estimateId` field.

**Structural boundary.** A test parses the `portal` package's own imports and
fails if it ever imports `store`, `readmodel`, `assistant`, `api`,
`portalbridge`, `provider`, `estimation`, or `domain`. The boundary is
therefore enforced by the dependency graph, not by review.

**Public DTO.** The availability response carries exactly `version`, `windows`,
`generatedAt`, `horizonEnd`, `status`, and each window exactly `startAt`,
`endAt`, `zoneId`. Both the presence of every required key and the absence of
any other are asserted.

**Honesty budget.** Every rendered state — empty, refused, insufficient,
available, and stale — carries the measured uncertainty qualifier and the
not-medical notice. A refusal's rendered text is asserted free of "sleep",
"episode", "record", "refus", "ambiguous", "cycle", and "estimator", so a typed
estimator refusal never reaches a visitor as a reason. Windows render in civil
time with the zone stated, and no RFC3339 instant appears in a visible label.
The freshness ladder is exercised at 30 minutes (fresh), 7 hours (stale, shown
with a caution), and 25 hours (withheld, no current-state claim, no windows).
The JSON path applies the same 24-hour cut, so a JSON consumer cannot present
an "awake now" the page would have withheld.

**Enumeration and revocation.** Unknown, expired, and revoked links produce
byte-identical 410 responses. Revoking a profile ends existing sessions
immediately and deletes the materialized snapshot. A session issued for one
link returns 401 on another.

**Passcode and CSRF.** A wrong passcode returns 401 and arms an exponential
per profile-and-source backoff; the immediately following attempt is throttled
with `Retry-After` even when the passcode is correct, and succeeds once the
backoff elapses. There is no global lockout. The Fetch-Metadata matrix covers
nine cases: `Sec-Fetch-Site: same-origin` succeeds with no Origin, with a
matching Origin, and with `Origin: null` — the shape a real browser sends under
`Referrer-Policy: no-referrer`; `cross-site`, `same-site`, and `none` are
refused even with a spoofed matching Origin; a matching Origin alone succeeds
as the pre-Fetch-Metadata fallback; and neither header, or a mismatched Origin
alongside same-origin metadata, is refused.

**Headers and page content.** Every response — page, availability, stylesheet,
and generic failure — carries `default-src 'none'`, `frame-ancestors 'none'`,
`style-src 'self'`, `script-src 'self'`, `connect-src 'self'`, `img-src 'self'`,
`Cache-Control: no-store, max-age=0`, `Referrer-Policy: no-referrer`,
`nosniff`, and a noindex robots tag. The rendered page is asserted to contain
no `<script`, no `<style`, no inline `style="` attribute, and no absolute URL,
so nothing in it can reach a third party or violate its own CSP. The session
cookie is asserted `Secure`, `HttpOnly`, `SameSite=Strict`, `Path=/`, with no
Domain attribute, and its expiry never outlives link expiry.

**Maintenance.** The hourly sweep the daemon runs is exercised directly: a live
session survives it, an expired one does not, and access rows older than the
30-day retention window are deleted while recent rows remain. The synchronizer
CSRF token minted with every session round-trips and rejects wrong values; P5-a
has no session-authenticated mutation to spend it on, and the test exists so it
does not rot before P5-b needs it.

**Limits and audit.** The read limit admits 120 requests per source per hour,
refuses the 121st with `Retry-After`, and restores the budget when the window
rolls over. `RecordAccess` rejects any event outside the closed enum. Audit-key
rotation changes the identifier for the same address and deletes rows past the
retention window. IPv6 addresses inside one /64 collapse to a single identifier
while a different /64 does not, so per-source limits cannot be evaded by
address rotation within a prefix.

**Off by default.** With the portal disabled, `mountPortal` leaves `/p/`
entirely to the private handler — there is no portal route to probe — and the
owner's four sharing routes return 404. A config that never mentions the portal
loads with it disabled; an enabled portal without `publicOrigin` fails to load;
non-loopback `http` origins, origins carrying a path, query, fragment, or
credentials, and non-http schemes are all rejected.

**Owner surface.** Create, list, revoke, and erase round-trip. The issued link
resolves once and stops resolving after revocation. The private label is
readable through the owner API, is absent from the portal store's own profile
listing, and is gone after erase. Weak passcodes and lifetimes past the 90-day
cap are refused. All four routes require device authentication.

**Browser verification.** The rendered page was driven in a real browser across
five states (awake now, not awake, stale, out of date, refused). Two defects
were found and fixed that the Go suite could not see: an `Origin`-only CSRF
gate refused every genuine login, because `Referrer-Policy: no-referrer` makes
browsers send `Origin: null` on same-origin form posts; and the state card's
`background` shorthand reset the card's own background colour, letting the page
canvas show through. A CSS-generated "now" badge was also replaced with real
markup so assistive technology announces it.

Measured suite results: `internal/portal` and `internal/portalbridge` pass, as
do `api`, `config`, `daemon`, `store`, `readmodel`, `sync`, `assistant`, and
`mcp`. `gofmt` and `go vet` are clean across the server module.

Not yet verified, and gating exposure: an independent security review
(exposure-gate item 6), acceptance suites run on a Linux server build, and the
operator TLS/reverse-proxy runbook with log-token redaction (item 3). Requests,
messaging, and the live SSE layer are P5-b through P5-d and do not exist.

## Visitor time requests (ADR-0030)

Verified 2026-07-31 for slice P5-b, all against loopback servers and
in-process handlers. The portal remains unexposed.

**Round trip.** A request submitted through the public form is stored, reaches
the owner's queue as a proposal with origin `visitor`, is decided with a
one-use token, and the decision appears on the visitor's status page with the
exact block the owner chose. The proposal payload carries the visitor's handle
and message, because judging a request requires them.

**Honest queued state.** With the bridge unable to file the request — no
enrolled device — the pump reports failure, the request stays `queued`, and
the visitor is shown "saved and on its way", never "sent". Once a device
exists the same request goes through without resubmission.

**Idempotency.** Four consecutive pumps over one request produce exactly one
proposal, which is the failure that actually occurs: the private commit
succeeds and the acknowledgement is lost. `ApplyDecision` is idempotent in the
other direction too — three replays of the same approval are a no-op, and a
later contradicting decision does not overwrite a settled one.

**Exact-slot rule.** Approval is refused with a typed error for a block before
the window, after it, straddling its end, of the wrong duration when one was
requested, empty, or inverted; a block inside the window with the exact
requested length is accepted. Over the API the same cases are 400, and the
approved block reaches the visitor unchanged.

**One-use tokens and route guards.** A replayed decision token is refused on
the visitor route. The generic `/v1/proposals/{id}/decision` returns 409 for a
visitor proposal, so the slot and delivery obligations cannot be skipped by
choosing the other endpoint. `DecideVisitorProposal` refuses a non-visitor
proposal. `place_visitor_request` is absent from the assistant action
registry, so an agent cannot mint a proposal that appears to come from an
outside person.

**Requester isolation.** A visitor holding the shared link and passcode but no
requester cookie sees the recovery-code form, not another visitor's request,
and none of that request's text appears in the response. A wrong secret and an
unknown request id produce identical status and body. Exchanging the correct
secret yields a request-scoped cookie that renders the author's own request.

**Validation.** Rejected with typed errors: end before start, a window already
started, a window over eight hours, durations below 15 or above 480 minutes,
a duration longer than its window, an unknown zone, and handle or message past
their rune caps. Control characters are stripped and newlines and tabs folded
without mangling the text. A window past the forecast horizon is accepted,
flagged, and rendered with the explicit infeasibility warning — owner decision
3, no product cap on how far ahead someone may ask.

**Caps and revocation.** The per-session daily cap admits five requests and
explains the sixth refusal. Revoking a link closes its open requests rather
than deleting them, so a visitor is not left watching a status that never
moves. A declined request's rendered text is asserted free of "asleep",
"sleep", "busy", "calendar", "conflict", "medication", and "because".

**Browser verification.** The whole visitor path was driven in a real browser:
passcode gate, dashboard, request form, submission, the one-time recovery
code, and the status page. The requester secret appears only after the `#` in
the continue link, never in the path or query. The "now" badge, moved from a
CSS pseudo-element into markup during P5-a, is confirmed present in the
accessibility tree.

**A P5-a defect this slice exposed.** ADR-0029 stored only a hash of the
synchronizer token, which a server-rendered form can never embed — the
mechanism could not have worked. CSRF tokens are now derived from the session
value under a server-held key, so the plaintext is recoverable on every render
while staying unguessable. The test asserts derivability, verification, and
rejection of the session value itself.

Measured suite results: `portal`, `portalbridge`, `api`, `config`, `daemon`,
`store`, `readmodel`, `sync`, `assistant`, and `mcp` pass; `gofmt` and
`go vet` are clean; Linux and Windows server builds succeed.

**Owner surface.** The desktop lists open visitor requests, renders the link
label, window, visitor text, beyond-horizon note, and approval disclosure, and
sends a chosen block only when approving — a decline carries none, because
there is nothing to reveal. `parseVisitorSlot` refuses an empty, unparsable,
inverted, or zero-length block and normalizes to UTC before the value leaves
the desktop. Normalization refuses a record missing the approval disclosure or
the picker bounds rather than rendering a silently incomplete card, and one
malformed request rejects the whole payload.

**A regression this slice caught.** P5-b's 409 guard on the generic decision
route meant a visitor request appearing in the desktop's synced-proposals list
would have rendered an Approve button that could not work. Visitor proposals
are now filtered out of that list, with a test asserting it, and the
duplicated action id is pinned by a test because the desktop cannot import the
server module.

Not implemented, and therefore not verified: messaging threads (P5-c) and the
SSE live layer and audit UI (P5-d). The exposure gate is unchanged and unmet.

## Evidence freshness, activity, and shadow inference (ADR-0031)

Verified 2026-08-04 for the first P7 slices.

**Freshness.** `core/freshness` covers fresh, aging, and withheld bands; no evidence distinguished
from old evidence; the unrecorded-expected-sleep case that a pure age threshold cannot catch; a
two-hour-late onset _not_ withholding, which checks the grace period against ADR-0022's measured
5.41 h P90 error; configured-but-silent sources withholding while no configured source does not;
clock-skew evidence clamped rather than producing a negative age; an unconfigured policy falling
back to the defaults; and every explanation asserted free of medication, dose, task, calendar, and
diagnosis vocabulary so the same strings stay safe on the public surface.

**The two defects it closes.** A desktop test seeds a fittable rhythm whose
newest record is four days old and asserts the current state is withheld rather
than "Likely awake", with a counterpart at two hours asserting a plain claim
still appears. A portalbridge test seeds a rhythm whose newest episode ended
three days ago and asserts the snapshot is not published as available — the case
where `generatedAt` was refreshed by an unrelated task push while the sleep
evidence was stale.

**Activity.** The state machine covers startup; an hour of ordinary work producing no records at
all; idle backdated to when input stopped rather than to the poll that noticed; the return to use
carrying the full idle duration; a clock jump becoming suspend/resume; an ordinary 90-second poll
gap _not_ becoming one; lock taking precedence over idle; a source asserting nothing moving nothing;
shutdown recorded once; and the encoded payload asserted against a four-key allowlist with no key
suggesting content capture. An unknown state fails to encode.

**Inference.** Quiet desktop time becoming a candidate with non-zero boundary
uncertainty; an evening and a weekend away both refused with a typed code; no
evidence refused distinctly; wearable agreement tightening the boundaries;
disagreement recorded rather than discarded; the correction prompt naming the
disagreement without exposing internal source ids; a shutdown not opening a
quiet interval; and suspend counting as quiet.

Measured: `gofmt` and `go vet` clean across core, desktop, and server including a
Windows-target vet of core; all Go suites pass; Linux and Windows server builds
succeed; 29 contract fixtures verify; `npm run check:web` passes.

Not verified because not built: background collection across a hidden window,
persistence of candidates, the correction prompt, Android sync, the recompute
orchestrator, and the 48–72 hour operational view. ADR-0031 lists these
explicitly rather than leaving them implied.

## Shadow inference validation gate (ADR-0031)

Measured 2026-08-04 on the seeded synthetic suite. ADR-0031 requires a
documented positive validation decision before an inferred episode may reach
production planning. This is that measurement, and the decision is **no**.

Ten scenarios, each a generated rhythm plus generated desktop activity around
it. Candidates are matched to truth by greatest overlap; bias is the signed
median, which distinguishes a correctable offset from noise.

| Scenario                | Truth | Cand | Cover | Onset med | Onset P90 |  Wake med |  Wake P90 | Onset bias |  Wake bias | False |
| ----------------------- | ----: | ---: | ----: | --------: | --------: | --------: | --------: | ---------: | ---------: | ----: |
| stable rhythm           |    21 |   21 |  1.00 |       44m |       57m |       30m |       51m |       −44m |       +30m |     0 |
| free-running tau 24.8   |    18 |   18 |  1.00 |       43m |     1h02m |       23m |       41m |       −49m |       +23m |     0 |
| forced wake             |    18 |   16 |  0.89 |       37m |     1h05m |       29m |       44m |       −38m |       +29m |     0 |
| fragmented sleep        |    18 |   18 |  1.00 |       36m |       59m |       23m |       38m |       −38m |       +23m |     0 |
| naps                    |    18 |   18 |  1.00 |       33m |       55m |       24m |       42m |       −35m |       +24m |     0 |
| quiet wake              |    18 |   18 |  1.00 |       43m |     1h02m | **1h58m** | **2h16m** |       −49m | **+1h58m** |     0 |
| long wind-down          |    18 |   18 |  1.00 | **2h03m** | **2h22m** |       23m |       41m | **−2h09m** |       +23m |     0 |
| machine used mid-sleep  |    18 |   20 |  1.00 |       49m |     1h03m |       23m |       45m |       −43m |       +18m |     0 |
| machine off some nights |    18 |   15 |  0.83 |       49m |     1h02m |       18m |       41m |       −49m |       +18m |     0 |
| suspend instead of idle |    18 |   18 |  1.00 |       43m |     1h02m |       23m |       41m |       −49m |       +23m |     0 |

Against the pilot targets (onset median ≤45 m, wake median ≤30 m, boundary P90
≤90 m, coverage ≥0.85, zero false positives): **5 of 10 scenarios pass.**

**Decision: inferred episodes do not enter production estimation.** They remain
shadow-only.

**What the numbers say.** Three results matter more than the pass count.

_The error is systematic, not noisy._ Onset bias is −33 to −49 minutes and wake bias +18 to +30
minutes across every well-behaved scenario. Desktop inactivity brackets sleep by construction:
someone stops using the machine before falling asleep and touches it again after waking. That is a
correctable offset rather than an accuracy ceiling, which is a much better position than an unbiased
error of the same size.

_Behaviour dominates the algorithm._ The two scenarios that fail badly fail on the user's habits,
not on the inference rules. A two-hour gap before touching the machine after waking produces a 1h58m
wake error; a two-hour wind-down produces a 2h03m onset error. No refinement of the interval logic
recovers information the machine never had. This is the strongest argument for Android sync: a
wearable observes sleep directly and does not depend on whether someone opened a laptop.

_Nothing was invented, but one episode can be reported as two._ Zero false positives in every
scenario, including the ones with missing evidence, and coverage degrades honestly — 0.83 with four
nights of no data, 0.89 under forced wake. The mid-sleep-use scenario is subtler: it does **not**
lose coverage, it produces 20 candidates for 18 episodes. Splitting an eight-hour sleep leaves two
four-hour halves, both above the three-hour minimum, so each becomes a candidate and one real night
is counted twice. For a drift estimator that indexes by cycle this is worse than a miss — a missing
night widens uncertainty, an extra episode shifts the fit. Merging adjacent candidates separated by
a short waking gap is the obvious remedy and is deliberately not written against synthetic data.

**The calibration trap, stated so it is not walked into.** The measured bias is
close to the `StopUsingBefore` and `ResumeUsingAfter` values used to generate
the activity. Shifting candidate boundaries by that bias would improve every
number here and would be measuring the generator's own parameters back. Bias
correction must be fitted on live data where the user's real habits are unknown,
against user-confirmed boundaries, and it must be re-measured before it changes
anything a person sees.

**What would change the decision.** Boundary correction fitted on live pilot
data; a second independent source, most plausibly Health Connect sleep via
Android sync; and a correction prompt that lets the user resolve the conflicts
the candidates already record. Until then the pilot's Stage 1 — shadow
collection with no planning effect — is exactly the right posture.

## Android sleep synchronisation (ADR-0032)

Verified 2026-08-06.

**Unit tests** (60 Android tests pass, plus lint and a debug APK): the mapping
produces one observation on first sight and nothing on an unchanged second
pass; a revised source record becomes a correction targeting the original with
a superseding chain, not a second observation; ids satisfy the server's
identifier rule even for a source name full of characters the rule forbids, and
the source name does not appear in the id; an episode whose offset disagrees
with the home zone is held with a typed reason rather than guessed; the offset
check follows daylight saving, so the same zone in January and August are
treated differently; a missing revision falls back to the episode end; and
quoting holds for a hostile source record id, which is the one caller-controlled
string reaching the wire verbatim.

**Repository tests**: local-only is a supported state rather than an error; a
failed push keeps the queue, reports it, preserves the previous success time,
and recovers without the user resubmitting; repeated enqueues of unchanged
episodes add nothing; pushes batch within the wire limit; changing server clears
the queue; disabling forgets the queue and the token; travelling episodes are
counted as held; and a fresh repository over the same durable outbox reports the
queued work, as after a process death.

**End to end**, against a real `zeitboardd` with the app installed on a Pixel
emulator: enrollment issued a device token; a push of Android-shaped records was
accepted (2 of 2); an identical replay was accepted with **0** new records,
confirming idempotency at the server as well as the source; and a twelve-episode
history produced `status: estimated` with a drift of **+50 minutes per observed
sleep cycle** — the rhythm that was generated. Health Connect sleep can now
reach the estimator with no manual transcription, which is the P7 acceptance
line for this slice.

**A defect only that run could find.** The Kotlin sent
`acquisition_method: "device_sensor"`, outside the server's closed enum, and the
first push was rejected as an invalid batch. Both sides' unit tests passed
throughout: the Kotlin asserted its own output and the Go asserted its own
input, and nothing compared them. `android_contract_test.go` now pins the exact
Android payload as a Go-side fixture, including a case asserting the bad enum
value is refused.

Not covered: a physical device, a real wearable writing to Health Connect,
background/periodic sync scheduling, and pull — this slice pushes only.

## The recompute orchestrator (ADR-0033)

Verified 2026-08-06.

**Decision logic** (`core/recompute`, `core/freshness`): a burst of fifty
requests collapses to one run; a steady one-per-second trickle still runs rather
than postponing itself indefinitely; the minimum interval floors the rate a
chatty device can impose; failures back off geometrically to a ceiling and keep
the work pending; an expiry fires with nobody asking; and the next-wake instant
is exactly the next deadline and never in the past.

The input fingerprint is order-independent and does not move on its own, changes
when an episode's recorded-at changes (which is what the freshness policy reads),
changes when a session is suppressed, changes when a consumer is added, and
cannot collide across entry boundaries — entries are length-prefixed, without
which `["ab","c"]` and `["a","bc"]` hash identically.

`freshness.NextChange` is checked by walking the clock forward a minute at a time
across four input shapes and asserting the state never changes before the
predicted instant. The guarantee is deliberately one-sided: early is a wasted
recomputation, late is a stale claim left standing. One further test runs at
nanosecond resolution, because the unrecorded-sleep rule is a strict comparison
and a wake scheduled for the exact deadline would have found nothing changed.

**Orchestration**: an unchanged projection keeps its original stamp; changed
content takes a new one; inputs reverting from A to B and back to A still
republish, which a naive "skip if this fingerprint has been seen" would not; a
failed apply is recorded as failed and does not become the last completed run; a
run left open by a dead process is closed out and its work redone. An import test
asserts the package reaches no provider, assistant, network, or subprocess.

**Journal** (`apps/server/internal/store`): runs round-trip with both
fingerprints and their times; a begun run is not a completed one; a failure keeps
its fingerprints through the re-seal that stores the message; the interrupted
sweep is idempotent; the table stays bounded at 200 rows and pruning never
removes the row the orchestrator reads. Fingerprints do not appear in the
database file, the WAL, or the shared-memory file.

**End to end**, against a live `zeitboardd` with the portal enabled:

| Step | Result |
| --- | --- |
| Twelve single-record pushes | One recomputation — `absorbed 11 further request(s)` |
| Availability with no request driving it | Published, seven windows, `status: available` |
| Unrelated task push (accepted, cursor 13) | `generatedAt` **unmoved** |
| Daemon restart | Reconciled to the same content, no restamp |
| Erasing all twelve records | `status: refused`, zero windows |

The first two rows and the third were re-run against a rebuilt daemon after the
scheduling fix below, with the twelve pushes issued in parallel rather than in
sequence. The recomputation landed 30 seconds after the burst rather than 3,
which is the minimum interval measuring from the link-creation run — the floor
working, not a delay.

The third row is the ADR-0031 defect finally closed. That ADR found that pushing a task refreshed
the portal's freshness signal while the sleep evidence underneath was days old; it corrected the
_status_ and left the stamp moving. The page's 6-hour and 24-hour age rules now measure the
evidence.

Not covered by the live run: the freshness-expiry wake, because observing it in a
real daemon means waiting hours for a real threshold. It is covered by the
quiet-day walk in `apps/server/internal/analysis` — which withholds availability
with nothing pushed, nothing opened and nobody asking — and by a worker test that
runs the real goroutine and timer against a result that expires in 60 ms.

Also not covered: the desktop, which recomputes on screen load and is unchanged.
The background guarantee lives in the daemon.

**A defect only the running worker could find.** Forty requests fired against a live worker while
its startup run was still finishing, and every one was lost: the completion cleared the pending
flag, including requests that arrived after the run had already read its inputs. The unit tests
passed throughout, because they drove the schedule one call at a time and never overlapped a run
with a request. The flag is now cleared when a run _begins_, and two tests pin it — one for the
mid-run request, one asserting that asking again during a _failed_ run does not pull the retry
forward through the backoff.

The worker's locking is reviewed rather than race-detected: this toolchain has
CGO disabled, so `go test -race` cannot run (see environment limitations). The
mitigation is structural — all scheduling state is a plain struct with no timer
and no goroutine of its own, touched only under one mutex, and every decision it
makes is tested by calling it directly rather than by waiting.

## The 48–72 hour operational view (ADR-0034)

Verified 2026-08-08.

Historical routing evidence: ADR-0046 removes the pre-release route aliases and
their lint requirement on 2026-09-21. The current five destinations and tab routes
remain the supported navigation contract.

**Arithmetic** (`core/outlook`): the timeline covers the horizon with no gaps and
no unmerged neighbours; every predicted boundary carries an uncertain stretch and
those stretches widen with forecast distance; the current period reads awake
rather than unknown and ends at the earliest plausible onset; a recorded episode
overrides the forecast and is marked observed; office windows keep reachable and
possible separate and never claim more than their own span; Saturday and Sunday
are skipped; a commitment inside predicted sleep is named as such; tasks are
placed only in confidently awake segments; an unplaceable task reports a reason
instead of vanishing; stale evidence withholds the entire view; a refusal keeps
the estimator's own typed code; the horizon clamps to 48–96 hours; and the sweep
survives a daylight-saving transition — absolute instants for the timeline, civil
clock for the office day.

The core view carries event **ids** and no text. A test plants "Oncology
follow-up", "Ward 4" and "referral letter" in an event and asserts none of them
reaches the outlook; the desktop joins titles back locally.

**The product claim, checked.** A seeded 40-day generator is walked through a
fortnight of drift, building the view once per day. Office hours come out
reachable on some days and unreachable on others. Both assertions matter: a view
that reported no reachable time all fortnight would be broken, and one that
reported the same answer every day would not be tracking the drift the whole
product is about.

**Desktop binding**, against a real store: an available view with layout offsets
that tile the horizon exactly; all three presence states present; withholding on
four-day-old evidence with a reason; refusal with no history; office windows
labelled reachable / partial / unreachable with "partial" never advertising a
time to ring; day marks 24 hours apart; and no estimator internals
(`algorithmVersion`, `inputSessionIds`, `characteristicSleepStart`) in the DTO.

**Rendered panel**, checked in the running app: thirteen contiguous bands across
a 72-hour strip, day marks at 24-hour intervals, legend swatches matching the
band fills including the hatch, office icons coloured by status, no console
errors, no horizontal page overflow. Adjacent band luminance contrast is
1.14–1.37, which is why the uncertain band is hatched rather than solid: the
three state colours are separated by hue, not by lightness, and three solid
blocks would be hard to tell apart in greyscale, in the amber-glasses theme, or
for a reader with a colour vision deficiency.

Not measured: whether the view changes what the user does. Every check above
establishes that the software does what it claims. Whether more calls get made
inside office hours is the pilot question below.

## Navigation consolidation (UI slice U-H)

Verified 2026-08-08.

**Structure**: five primary destinations (`Home · Plan · Rhythm · Log ·
Sharing`) and a separate utility group (`Data Sources · Settings`). The counts
and the separation are enforced by `scripts/lint-ui-standards.mjs`, along with
Plan and Log composing the screens they absorbed rather than copying them, and
every legacy hash still redirecting.

**Routing** (`readRouteFromHash`): unknown paths fall back to Home; a screen and its tab are read
from the address; an unrecognised second segment falls back to the first tab; `#/overview`,
`#/timeline`, `#/calendar`, `#/tasks`, `#/approvals` and `#/medications` all land on the right
screen _and_ the right tab (`#/approvals`, and `#/plan/approvals`, on Plan › Tasks, where decisions
now are); the utility destinations stay addressable.

**Tabs** (`ScreenTabs`): one tab stop for the whole group; arrow keys move and
wrap; Home and End jump to the ends; other keys are ignored; the pending count
renders only when non-zero.

**Behaviour that moved kept its tests.** The sleep-log paging test followed the
panel out of Data Sources; the marker-ownership test — that an authoritative
mutation result is not immediately re-fetched — followed the markers from Rhythm
to Log. 295 frontend tests pass.

**In the running app**: all five destinations and both utilities render; every
legacy hash resolves to the expected `<h1>` and selected tab; the pending count
appears on Plan and on the Approvals tab; a tabbed screen has exactly one
`<h1>`; and there is no horizontal page overflow.

**A defect the running app found and no test did.** Hiding `.sidebar-footer` at
the 700px breakpoint had always been harmless because Data Sources was a primary
destination. Moving it to the utility group stranded it, and Settings with it,
on any narrow window. Fixed by keeping the footer and laying the group out
horizontally — both links reachable at 375px with 44×44 targets — and pinned by
a lint rule that was checked to fail before it was checked to pass.

## Home surface spacing (2026-08-08)

A measured pass over the Home screen after the operational view and the
navigation consolidation landed. Eight defects, all found by reading geometry
out of the running app rather than by looking at it; the table is in
[`ui-refactor-plan.md`](ui-refactor-plan.md) §11.

The headline: **the page had two left edges**. Every section on the surface
carries a full-bleed rule, so the rules aligned and the content did not — the
outlook's content sat 1px from the surface edge against 25px for everything
else, and above it the status header and cycle strip sat at 29px against the
facts' 25px. The surface is now one content column at every width: `--space-6`
wide, `--space-5` narrow, measured as a single distinct left edge across all
seven sections at both 1120px and 375px.

Also measured and fixed: a third of the facts row was blank (359px of 1076px)
because the outlook had taken over the third tile and left a hard three-column
grid; the timeline's day labels never rendered at all, clipped by the track's
own overflow; three-part section headings collapsed onto one 15px line; the
legend's summary sentence sat 608px from the swatches it describes; two adjacent
rules in different greys met between the facts and the outlook; and the evidence
row wrapped to 124px because five children were in a four-column grid.

**Guard**: `scripts/lint-ui-standards.mjs` fails if a Home surface stylesheet
insets a section by `--space-7` — the exact shape of the two-left-edges defect.
Checked to fail before it was checked to pass. Two DOM assertions cover the
markup fixes: the day labels render outside the clipped track, and no list in
the outlook carries a leading icon the others lack.

Not covered: nothing here is a layout _test_. jsdom does not lay out, so the geometry above was
measured in a real browser and the durable guards are the lint rule and the two structural
assertions.

## Reported UI defects (2026-08-08)

Four reports from the built app, each reproduced and measured before it was
changed; the detail is in [`ui-refactor-plan.md`](ui-refactor-plan.md) §12.

- **Section rules were invisible.** Measured at 1.09–1.17:1 against the surface
  in every theme but High contrast. `--divider` and `--line` are now ≥1.4:1
  against both `paper` and `canvas` in all five presets, asserted by
  `contrast.test.ts` (89 assertions, up from 74).
- **The actogram panel reserved 540px and 560px** — two numbers in two files —
  for 419px of content, leaving empty surface that read as a solid block.
  Both reservations removed; measured empty space below the content is now 0.
- **`overflow-x: hidden` had made the panel a scroll container**, because with a
  visible `overflow-y` the used value becomes `auto`. A 15px scrollbar was
  painting over the confidence label of every row. `clip` fixes it; the existing
  lint rule now pins `clip` rather than `hidden`. No scroll containers remain on
  the Rhythm route.
- **The assistant toggle overlapped page headers** by 16px vertically in the
  same horizontal band. The header reserves the corner; a lint rule requires it.

**Overlap sweep.** A pairwise detector over every visible leaf text node, across
ten routes, at 760 / 885 / 1045 / 1120px and root font sizes 16 / 20 / 24px.
One real defect: the Sharing relationship table declared a 524px minimum inside
a 439px column and painted 61px over the list beside it between ~980 and 1100px.
Fixed. All sweeps are now clean.

The detector's first run reported six overlaps on Home that were phantoms: a
closed `<details>` still returns a non-zero client rect in Chrome even though
its content is not painted. It filters on `checkVisibility()` now. Recorded
because the first result looked like a defect and was not one.

## Owner-side share links (roadmap slice 12a)

Verified 2026-08-08.

The Sharing screen stopped claiming that link creation is unbuilt. It lists the
owner's real links from the instance, creates them with a required passcode and
expiry, and revokes or erases them. `off` (backend sync not configured) and
`unavailable` (the instance is reachable and its portal is switched off) are
distinct answers with different remedies, and the screen says which.

**Desktop unit tests**: the duplicated passcode and lifetime limits are pinned
against the server's; validation refuses a nameless link, a short passcode, a
missing or over-long expiry, and a link that grants nothing, each with a
sentence a person can act on; sharing reads as `off` rather than broken without
sync; erasure requires the link id typed back and offers revocation instead;
database words become plain ones (`active` → "Working now"); an unnamed link
still renders.

**Adapter tests**: a status outside the closed set is rejected; a link missing its identity is
rejected; an unreadable grant flag reads as _withheld_ rather than granted; and a payload whose link
list is missing is treated as no payload — defaulting it to empty would render "nothing is being
shared" over an instance that is in fact sharing, which is the one direction this screen must never
be wrong in.

**Screen tests**: the stale claim and the example rows are gone; `off` and
`unavailable` are distinguished; the disclosure renders above the create button
(exposure gate item 7); a new link says plainly that it cannot be shown again;
erasure needs the id and revocation does not; and the message grant is labelled
"not delivered yet" because threads are P5-c.

**Live round trip** against a real `zeitboardd` with the portal enabled —
enrolling through `ConfigureBackendSync` rather than a hand-built config, so the
exported methods take the path the app takes. Create, list, revoke and erase all
round-trip, with the private label preserved, the grants preserved, and the
state actually changing rather than the call merely returning 200.

**Two defects only that run could find**, both invisible to either side's unit
tests because each side asserted its own fixture:

1. The desktop's shared HTTP client decodes with `DisallowUnknownFields`, and
   the response structs omitted `schema_version`. **Every** create and list
   failed as "invalid JSON response".
2. The server's erase route revoked the link, cleared its audit and deleted its
   private label — and left the profile row. An "erased" link stayed in the
   owner's list, revoked and nameless, while the handler's own comment said it
   erased the record that the link existed. `portal.Store.DeleteProfile` now
   removes it; every dependent row cascades, because the schema had declared
   `ON DELETE CASCADE` on that key all along. `TestSharingLifecycle` asserts it,
   and was checked to fail before the fix.

A third, smaller one came from the tests rather than the app: the first live
test hand-built a sync config instead of enrolling, so `RevokeBackendShareLink`
returned `off` without doing anything and the test blamed the server.

## One-tap sleep logging (roadmap slice 15)

Verified 2026-08-09 on Windows 11, commit at the tip of the slice branch.

`core/quicklog` holds the decision and is tested on its own: the plausible pair
records, and each implausible one returns its own question rather than a
recorded night. Its bounds are not new numbers — `MinimumEpisode` is
`core/estimation`'s floor and `MaximumEpisode` is `core/inference`'s ceiling, so
a pair the estimator would reject can never enter the log through this path.

Ten Go tests in `apps/desktop/app_quicklog_test.go` cover the bindings end to
end against a real store, and all pass:

- two taps produce one entry, and the first tap alone produces none — the
  parked onset is an intent, and the append-only log gets nothing until the
  episode has both ends;
- waking with nothing marked asks instead of guessing;
- 30 minutes, 18 hours, and 26 hours each return their own question and record
  nothing, while the unfinished sleep survives the question so answering it does
  not require remembering when you went to bed;
- confirming records the times the person chose, and refuses a backwards pair;
- a second sleep tap replaces the first;
- discarding leaves nothing behind;
- `DeleteAllSleepData` takes the unfinished sleep with it. Without this,
  "delete all my sleep data" leaves a parked onset that writes a fresh row on
  the next tap.

Twenty-two frontend tests cover the adapter and the bar. The adapter's outcome
set is closed and asserted closed: an outcome this build cannot render is
rejected rather than shown as a success, because the gap between "recorded" and
"needs an answer" is a night in the log or a night lost. Two UI-standards lint
rules were added and each was checked to fail before it passed — one pins the
taps to Home, one pins the prediction label, and the second was strengthened
after the first version passed against a CSS class name instead of visible text.

**One defect found in the browser preview, not by reasoning.** The confirm
form's fields were uncontrolled. When one question replaced another React reused
the same input element, so the field showed the previous question's time
(`07:10`) while the `value` attribute carried the app's actual suggestion
(`23:20`) — a time belonging to a different question, in front of someone about
to record it as fact. The fields are controlled now. The regression test was
first written around a discard-and-reopen sequence, which unmounts the form and
therefore passed against the broken build; it was rewritten to replace one
question with another while the form stays mounted, and then confirmed to fail
against the uncontrolled version.

A second, smaller one from the same session: the pending block and the transient
notice both explained what to do next, so the same instruction appeared twice.
The notice now renders only when there is no pending block to read.

Checked in the preview at 1120px, 820px light, and 375px mobile: no overlap, no
horizontal scroll, and the prediction label legible in every one.

**What this does not establish.** A tap is a self-report, not an observation.
This lowers the cost of recording a night; it does not make nights arrive
without the user, and it does not move the release blocker on manual entry.

## Configurable reaching hours (roadmap slice 16)

Verified 2026-08-09 on Windows 11.

The 48-72 hour view assumed Monday to Friday, 09:00 to 17:00, in the user's own
zone. Everything below tests the schedules that assumption could not express.

`core/outlook` gained four tests, each checked to fail against the previous
implementation before it passed:

- a service with equal open and close times covers the whole horizon, and loses none of the
  confidently awake time to a gap;
- an overnight schedule produces windows that cross midnight and are still eight hours long, rather
  than being silently dropped — the old code skipped any window whose close was not after its open,
  so a night desk produced _no_ way to reach anyone at all;
- a window that opened last night and has not closed is reported, clamped to now. The day walk now
  starts a civil day early for this; yesterday's ordinary daytime window still drops out because it
  closed before now, and a separate test pins that;
- no open days means no windows. This one was found by a desktop test rather than by reading the
  code: `officeWindows` substituted its Monday-to-Friday default whenever `Days` was empty, so
  switching reaching hours _off_ produced three reaching windows. A wholly unset `OfficeHours` still
  takes the default, and a test pins that too, because that is how every caller who does not care
  about reaching hours asks for the ordinary case.

Ten Go tests cover the desktop bindings: the default schedule, a saved schedule
arriving at the outlook, a disabled schedule producing no open days, four
invalid schedules refused with distinguishable messages, the revision guard
rejecting a stale edit without overwriting what is stored, the summary wording
across five shapes, a foreign zone being named while the reader's own is not
repeated at them, and a saved schedule surviving a restart with its revision
intact.

Twenty-two frontend tests cover the adapter and the panel, including that a missing `enabled` flag
reads as _off_ — showing reaching windows nobody asked for is the failure being removed — and that a
conflict is never reported as a save.

Three UI-standards lint rules were added and each was checked to fail before it
passed: neither `outlook.ts` nor `reachingHours.ts` may hard-code a working week,
the panel must read and write the real stored schedule and must say the hours
belong to the other party, and Settings must expose the panel.

Checked in the browser preview against a stubbed bridge: the stored schedule
loads into the form, an overnight pair explains itself rather than looking like
a typo, saving reports what happened, and switching the section off makes the
day checkboxes and presets genuinely inert (`:disabled` matches and a click
changes nothing) rather than merely dimmed. No horizontal overflow and no
overlapping blocks at 966px. Screenshots were not captured — the preview pane
was not compositing frames in this session — so the visual checks above are
measured from the DOM and computed styles rather than from an image.

The durable settings-file machinery was extracted from the appearance file into
a generic store and appearance was moved onto it. The existing appearance
revision-conflict, persistence and backup-recovery test passes unchanged, which
is what makes the extraction safe to claim.

**What this does not establish.** One schedule, and the same hours on every selected day. Someone
who must reach a clinic on Tuesday mornings _and_ an employer on weekday afternoons can express only
one of them. (Lifted 2026-10-11: see "Several people to reach, each on their own hours" below.)

## Local file protection (roadmap slice 17, ADR-0035)

Verified 2026-08-10 on Windows 11.

`privacy.md` said at-rest encryption was required locally as well as on the
instance. The local half was never true, and the fallback it leaned on — file
permissions restricted to the owner — was not true either on the only platform
this app ships on. Measured before the fix, on a development machine, the real
`%APPDATA%\ZeitBoard` directory granted access to five trustees including
`SYSTEM` and `BUILTIN\Administrators`, with inheritance enabled. The `0o600`
mode argument every private file was created with sets the read-only attribute
on Windows and leaves the DACL alone.

`core/platform/privatefile` now applies a protected, single-grant DACL (the file
mode elsewhere) and exposes `Describe`, which reads the permission back. Every
assertion below is against what the operating system reports, not against a nil
error — a test that only checks `os.Chmod` succeeded is a test that passes while
the file is exposed, which is how the previous claim survived.

Seven package tests: an unrestricted file becomes owner-only and stops inheriting; the operation is
idempotent and does not alter content; companions that do not exist are skipped without being
created; a file written into a restricted directory afterwards is private by inheritance; describing
an absent file fails rather than reporting protection. One test asserts `Describe` reports an
_unprotected_ file as unprotected, so none of the others can pass vacuously.

Two storage tests: opening the store leaves the database, the write-ahead log
and the shared-memory file all owner-only and non-inheriting, with nothing in the
test re-applying the restriction — what is under test is that opening was enough.
Checked to fail before the fix, and the failure output is the concrete defect:
`zeitboard.db is reachable by another account: entries=[... S-1-5-18
S-1-5-32-544 ...] protected=false`. An in-memory store reports no permission
failure for a file that does not exist.

Seven desktop tests: the backend bearer token, the sync configuration, the
settings files and an export are each owner-only, the token still reads back
correctly afterwards, the store reports its own permission result, and the
readout shown to the user never describes a restricted file as encrypted. The
token and configuration tests were checked to fail with the restriction removed.

Nine frontend tests on the adapter, including that a missing `ownerOnly` flag reads as _not_
protected — an unknown permission is not a good one — and that the detail line always carries "not
encrypted".

**What this does not establish, and says so on the screen.** The local database
is not encrypted. This protects against another account on the same computer and
against a careless copy of the profile directory. It does not protect against a
stolen disk read from another operating system, or against any program running
as this user. ADR-0035 records why whole-database encryption is not shipped: the
CGo-free driver offers no VFS or serialize hook, and SQLCipher requires CGO.

## What this record does not measure

Added 2026-08-04 after an applicability/utility/automaticity review
([`automaticity-review-2026-08-04.md`](automaticity-review-2026-08-04.md)).

Everything above establishes that the software does what it claims. None of it
establishes that the user does less work or decides better, and the distinction
matters for a product whose premise is reducing burden. Three gaps are recorded
here so they are not mistaken for passing checks:

- **Passive coverage is unmeasured.** Both halves of this note are now out of date in the sentence
  and still true in substance: the desktop collector records real transitions (P7-3) and the Android
  companion syncs (ADR-0032), but nothing measures what fraction of principal sleep episodes arrive
  without the user typing them. The collector also only runs while ZeitBoard is running. Measuring
  coverage needs a pilot over weeks, not a test run.
- **Current-state freshness now has software checks.** ADR-0031 introduced the shared evidence
  freshness policy; the September desktop recovery pass also verifies unavailable/stale read
  handling and automatic refresh. These checks do not measure real-world stale-output incidents or
  passive coverage.
- **Confidence calibration is measured and unresolved.** ADR-0022 recorded the buckets inverted
  (High 0.61 against Medium 0.81). The portal withholds the label on that evidence; the desktop
  still renders it. That is a known, measured inconsistency, not an untested area.

The pilot metric framework — passive coverage, boundary error, forecast utility
by horizon, task and calendar utility, and resource cost — is defined in the
review ledger. It belongs in a dated pilot report rather than in CI, because it
measures a person's experience over weeks and cannot be asserted by a test run.
Resource baselines should be captured **before** the collector and recompute
orchestrator land, or their cost can only be guessed afterwards.

## Environment limitations

- Emulator semantics and screenshots were reviewed, but a full manual TalkBack
  traversal with spoken-output verification was not performed. Periodic real
  TalkBack and desktop screen-reader participant walkthroughs remain roadmap
  work; automated roles and minimum target sizes do not substitute for them.
- The installed Go toolchain has CGO disabled, so `go test -race` is unavailable.


## Android automatic upload increment — 2026-09-08

- 83 passing Android unit tests cover pending/offline source revision chains, nanosecond precision,
  failed/canonical re-enrollment, bounded batches/retries, cancellation, permissions and sample-mode
  gates, JSON/acknowledgment/redirect/response limits, failed preference durability and the shared
  Go/Kotlin wire fixture.
- Android `check` and `assembleDebug` pass. A disposable Android 16 / API 36.1 emulator passed all
  eight instrumentation tests, including schema 1→4 and 3→4 migration, SQLite reopen/revision
  preservation, interrupted server-switch generation recovery, and native HTTP
  enrollment/upload/provider revision/ restart against a disposable Go API through loopback
  `adb reverse`.
- The installed enrollment and connected Settings screens were inspected at 1080×2400. The secret is
  masked and clears after confirmed enrollment; the screen distinguishes connected-with-no-upload,
  queued/held counts, background consent and unavailable estimate/task downloads. Sample mode
  remains labeled.
- Go core/desktop/server tests and vet pass; added core tests preserve provider provenance and
  refuse unresolved source/user correction conflicts. Affected API/store tests verify that a later
  correction cannot retain erased timestamps.
- The generated shared Android wire fixture validates under the correction and sync schemas and
  replays as one observed sleep episode. Contract generation, tools tests/vet and schema validation
  cover 30 deterministic fixture files.

Local logs: `.tools/completion-android-final.log`, `.tools/completion-android-final-check.log`,
`.tools/completion-go.log`, `.tools/completion-go-sync.log`, `.tools/completion-erasure.log`,
`.tools/completion-go-vet.log`, `.tools/completion-contracts.log`; visual evidence:
`.tools/completion-settings.png`. All use synthetic/disposable data.

This does not verify production certificate installation, a wearable's ongoing delivery, OEM
background/battery behavior, Android pull/remote erasure, cached estimates or task downloads, a
real-device pilot or independent portal review. Those remained open after that increment; the
companion increment below adds software evidence for pull/erasure, cached estimates and tasks.

## Android companion increment — 2026-09-08

- 88 Android unit tests pass, including strict v2 forecast/refusal parsing, bounded expiry,
  synthetic provenance, typed UTC/DST instants, task constraints, cursor validation and all
  preceding upload/permission/durability checks.
- Android `check`, `assembleDebug` and `assembleDebugAndroidTest` pass. Native SQLite/HTTP
  instrumentation runs explicitly on disposable `emulator-5580`, Android 16 / API 36.1, against a
  loopback Go API with synthetic records. The 16 tests cover schema 1→5 and 3→5, source revision
  nanoseconds, reopened task revisions, atomic invalid-page rollback, remote erasure, suppression
  across Health Connect re-import/re-enrollment, conflicting equal provider revisions,
  restored-server replay, and correct handling of task-shaped observation IDs. Actual HTTP
  enrollment/push/pull returns a Go estimate and task revisions; erasure removes the downloaded task
  and affected local Health Connect rows.
- Go core/server/desktop tests and vet pass. Added coverage checks private companion auth, typed
  refusal/windows/cache expiry, effective erasure, correction-target backfill on older encrypted
  databases, and preservation of a provider endpoint beneath a manual overlay. All 32 generated
  contract fixtures, tools tests/vet and schema validation pass.
- Native Settings, Status and Tasks were inspected at 1080×2400 using a separate empty loopback
  server seeded only with explicitly synthetic observations and a synthetic task. Enrollment
  switches to My data; the phone downloads without Health Connect permission. Status visibly marks
  server sample forecasts, confidence, snapshot age and zones. Tasks shows duration, revision,
  civil-time constraints and the desktop editing handoff. The visual pass removed an empty
  local-sleep panel when synced sleep is already available. With the disposable server stopped, a
  manual sync retained the downloaded task and original download timestamp and showed a retryable
  connection error. The cached forecast also survived force-stop and relaunch while the server was
  offline.

The initial native run caught a `secure_delete` pragma call that Android rejected through `execSQL`;
the query-based fix passes actual SQLite instrumentation. Local logs:
`.tools/companion-android-final.log`, `.tools/companion-instrumentation.log`,
`.tools/companion-go-final.log`, `.tools/companion-contracts.log`; screenshots:
`.tools/companion-status.png`, `.tools/companion-tasks.png`, `.tools/companion-settings.png`.
Offline evidence: `.tools/companion-offline.png` and `.tools/companion-restart.xml`.

These checks do not qualify Android-authored manual
correction/medication sync, wearable/OEM delivery, production TLS, private pilot outcomes,
clean-machine release behavior or independent portal exposure review. C1–C8 remain open as specified
in `completion-plan.md`.

## Pre-release simplification — 2026-09-08

Owner clarification removes prototype backward compatibility from acceptance;
there are no packaged releases or deployed consumers. ADR-0039 records the current
contract/storage policy. Historical migration results above remain a work log,
not a supported-version matrix.

- Go core/server/desktop suites pass. Desktop acknowledgment tests retain pending
  records on wrong versions, missing fields, negative cursors and trailing JSON.
  Sleep and task batching now run through one shared loop. Current erasure tests
  still verify deletion of dependent corrections and rejection of later revisions.
- Android `check` and debug app/test APK builds pass with 88 unit tests. All 15
  native Android 16 instrumentation tests pass against a disposable Go API. Fresh
  schema completeness and non-destructive refusal of an obsolete development
  database replace old migration fixtures. Current reopen, source revisions,
  enrollment generations, remote erasure, tasks and restored-server replay remain.
- All 29 maintained contract fixtures validate. Removed the three unused v1
  medication fixtures and the unreleased duplicate sync/export contract work;
  provenance and current medication consent/zone fields remain tested.
- Desktop/web formatting, type checking, lint and production builds pass; all
  403 web tests pass (397 desktop and six trusted-prototype tests). Lint retains
  three existing Fast Refresh export warnings and has no errors.

Evidence: `.tools/streamline-go.log`, `.tools/streamline-go-vet.log`,
`.tools/streamline-android.log`, `.tools/streamline-instrumentation.log`,
`.tools/streamline-contracts.log`, `.tools/streamline-desktop.log`.

## Connected correction review — 2026-09-08

ADR-0040 adds reviewed source revision / concurrent manual heads to the single
current correction contract, the private server review endpoint and Android and
desktop resolution flows. The following checks passed with synthetic data:

- Go core, desktop and server tests; `go vet` across all three modules. Regression
  tests cover stale forms, concurrent heads, later-save/older-source refusal,
  reviewed resolution, immutable evidence, erasure, DST repetition and nanoseconds.
- Root desktop check: lint (three existing Fast Refresh warnings), UI standards,
  typecheck, 397 desktop + 6 trusted-web tests, and both frontend production builds.
- Contract generator/check: 30 maintained fixtures, including the private v1
  sleep-review fixture consumed by Android; all versioned schemas validate.
- Android check / debug APK / instrumentation APK: 92 unit tests, lint and builds.
- Disposable Android 16 emulator: 16 instrumentation tests pass against the actual
  disposable Go HTTP API. The new path saves a manual correction, reopens SQLite
  with its queue intact, synchronizes full-precision endpoints/classification/
  exclusion, rejects a stale review, resolves two manual heads and clears open and
  durable review context on erasure.
- Native visual interaction: enrolled a disposable server, selected a downloaded
  source and saved a correction through the actual form. The check found and fixed
  misleading stale-review text after the phone's own successful save. The Android
  layout retains reachable controls and the five primary destinations.

Logs: `.tools/manual-review-{go,go-vet,desktop,contracts,android,instrumentation}.log`.
The screenshot `.tools/manual-review-screen.png` contains synthetic data only.
No real wearable/OEM battery, production TLS, private pilot, independent portal
review or signing qualification is claimed. Local-only correction handoff on later
enrollment and desktop lifecycle checks remain the next C1 work.

## Pre-enrollment correction handoff — 2026-09-08

- Android `check assembleDebug assembleDebugAndroidTest` passes: 92 JVM tests,
  lint and both APKs. No Go or web runtime code changed in this increment.
- 21 disposable Android 16 instrumentation tests pass against the actual Go API.
  Added coverage includes pre-enrollment save/reopen, source aging out of the
  provider snapshot, unseen newer source/manual edits, explicit resolution,
  stable parent references and exact instants, clock regression, held-page progress,
  home-zone reconsideration, missing-source restoration, erasure and fixture exclusion.
- The test harness erases each case's remote records. An old synthetic observation
  previously made a later forecast fixture correctly refuse an ambiguous cycle gap;
  this was a fixture-isolation failure, not grounds to relax the estimator gate.
- Logs: `.tools/local-handoff-android.log` and
  `.tools/local-handoff-instrumentation.log`. No real-device, pilot, production TLS
  or package/signing evidence is inferred from these checks.
- Read-only desktop audit found that the app's activity sink remains memory-only
  and collection starts without a saved consent setting. Durable, permission-gated
  background integration must precede its lifecycle acceptance (completion plan C1).


## Desktop consent and background sync — 2026-09-08

ADR-0042 closes the memory-only/unconditional-collection finding above.

- All Go core, desktop and server tests plus `go vet` pass. New tests exercise
  default-off sampling, persisted grant/revocation, restart with repeated clock
  values, final shutdown, atomic transition batches, source-scoped export/erasure,
  task revision reopen and refusal of unsupported development columns without
  backfills. Poll gaps retain inferred provenance and unknown confidence.
- Focused Go race checks for collection and background lifecycle pass. Actual
  disposable TLS HTTP tests cover a failed exchange retaining its outbox, automatic
  retry without a mounted view, restart without re-upload, cancellation on disable,
  stale-error rejection and refusal to forward enrollment secrets on redirects.
- Desktop web checks pass: formatting, lint/UI standards, types, 400 desktop and
  six trusted-web tests, and both production builds. Three existing Fast Refresh
  warnings remain. New settings tests cover explicit consent, confirmed erasure,
  stopped/error retry and absent/malformed bridge recovery.
- A local browser preview was inspected for activity settings layout, reachable
  named controls and honest service-unavailable state. It used synthetic preview
  data; collection was not enabled on the owner's desktop profile.
- The Windows Wails production build passes using an isolated
  `ZEITBOARD_DATA_DIR` for binding generation. This is a build check, not a
  published installer or native suspend/resume qualification.

Logs: `.tools/desktop-activity-go.log`, `.tools/desktop-activity-vet.log` and
`.tools/desktop-activity-build.log`. Configured login startup, background estimate
refresh, desktop restore reconciliation and native lifecycle qualification remain
open under C1; the full completion goal remains active.


## Desktop login and recoverable windows — 2026-09-08

ADR-0043 adds explicit login/start-to-tray controls and distinguishes normal
window close from explicit quit. No owner startup registration was enabled.

- Desktop Go tests and vet pass. Tests cover either DOM/tray initialization order,
  hidden-launch fallback, lost tray, explicit quit, a pending manual second launch,
  profile identity, unchanged activity/sync consent and failed startup writes.
- Focused race checks pass for the new lifecycle, Windows tray and autostart
  packages. A disposable non-Run registry key verifies quoted commands, hidden
  and visible modes, moved-executable detection and source-scoped removal. The
  tray test dispatches synthetic Explorer restart messages through the real
  adapter handler with an injected icon publisher; it does not restart Explorer.
- All 45 installer tests pass. The installer now passes the app's current
  `--background` flag and recognizes both supported modes during removal.
- Web checks pass: 403 desktop plus six trusted-web tests, formatting,
  lint/UI standards, type checks and both production builds. Three pre-existing
  Fast Refresh warnings remain. The new component tests cover explicit save,
  unavailable-service recovery and quitting without a tray.
- Browser preview verifies the layout and named startup controls; oversized
  checkboxes found visually were corrected without shrinking the clickable rows.
- Windows Wails production build passes with an isolated data directory during
  binding generation. No real login/suspend/resume or clean-machine installer
  qualification is inferred from a successful build.

Evidence: `.tools/desktop-startup-{go,vet,race,web,installer,build}.log`.
Background estimate projection refresh and desktop enrollment/restore remain
software work. Native lifecycle, pilot and C1–C8 operational gates remain open.

## Desktop background analysis — 2026-09-08

ADR-0044 connects actual desktop readers to the expiring, evidence-guarded
background snapshot. The server and desktop share `core/recompute.Worker`.

- All Go core, desktop and server tests and vet pass. New coverage includes
  background expiry without a mounted view, reuse without a foreground estimator
  call, reopen, unchanged content-change time, correction invalidation, clock
  regression, erasure during computation, corrupt derived data and bounded,
  sanitized journal recovery after restart.
- Race suites pass for `core/recompute`, desktop SQLite, desktop services,
  server analysis and the daemon. Tests verify that journal recovery cannot
  interrupt an active foreground publication, close cancels and joins readers,
  duplicate start returns the active completion signal, and synchronous refresh
  moves a sleeping worker's deadline forward. Expiry preempts burst throttling;
  heartbeat cannot bypass failed-refresh backoff.
- Canonical web checks pass: formatting, lint/UI standards, types, 405 desktop
  and six trusted-web tests, and both production builds. Three existing Fast
  Refresh warnings remain. The new native-event bridge tests cover dispatch to
  existing evidence listeners, disposal and browser-preview absence of Wails.
- Windows Wails production build passes with an isolated `ZEITBOARD_DATA_DIR`
  during binding generation. Android, public contracts and installer code are
  unchanged in this increment; their prior recorded qualification remains.

Evidence: `.tools/desktop-analysis-{go,vet,race,web,build}.log`. The full goal
remains active. Desktop enrollment/restore reconciliation is the next C1 software
step; native login/suspend/resume, supported hardware, the private pilot and
independent portal/release qualification are not established by these tests.

## Desktop enrollment and restore reconciliation — 2026-09-21

ADR-0045 replaces separate desktop config/token publication with atomic SQLite
enrollment and adds durable reconciliation, suppression and deferred corrections.

- All Go core, desktop and server tests and vet pass. Storage regressions cover
  failed enrollment commit/reopen, stale status after disable, incomplete versus
  complete download reconciliation, corrections across pages, erased-source
  suppression, deletion before upload acknowledgment and preservation of unsent
  task edits. The API rejects a cursor ahead of restored history.
- Race suites pass for desktop SQLite, desktop services, server store and API.
  Stateful TLS tests verify a failed switch retaining the old credential/cursor,
  successful switching and returning to an earlier server, rollback detected
  before upload, replay of missing accepted records, suppression after a later
  server restore, and a 501-record download including this device's envelopes.
- `TestDesktopSyncAgainstDisposableDaemon` passes against the actual Go daemon
  over loopback TLS with an isolated server directory and synthetic records. A
  second local profile restores data using the same credential, exchanges a
  correction, receives erasure and stays erased after re-enrollment. The test
  cleans remote payloads; the qualification daemon was stopped after the run.
  Routine suites skip this opt-in test unless its disposable-server variables
  are configured.
- Canonical web checks pass: formatting, lint/UI standards, type checks, 405
  desktop plus six trusted-web tests, and both production builds. Three existing
  Fast Refresh warnings remain. Settings shows pending deletion and missing-source
  counts and explains failed switches, re-enrollment and server-change scope.
- Android check/lint passes with 93 JVM tests. The new test verifies that a pull
  HTTP 409 maps to the existing restore/re-enrollment instruction, rather than an
  upload conflict. The debug APK builds successfully. The earlier 21 native
  instrumentation cases were not rerun for this error-mapping change.
- Windows Wails production build passes with an isolated `ZEITBOARD_DATA_DIR`
  during binding generation. A missing initial value for the new frontend status
  fields was corrected after the first build caught it; final web/build checks
  pass. No owner profile or startup registration was modified.

Evidence: `.tools/desktop-reconcile-{go,vet,race,http,live,web,build,android,android-build}.log`.
Native login/hide/suspend/resume/quit and resource/pilot measurements remain open.
Task conflict resolution needs C2's reviewed editing flow; this increment proves
preservation/refusal, not that the conflict UI is finished. The full C1–C8 goal
remains active.


## Unified review queue and exact request times — 2026-09-21

ADR-0046 connects queue counts and request decisions across Home, Plan, Calendar and
Approvals. Full Go core/desktop/server tests and vet passed; worker, SQLite, desktop,
server store and API race suites passed. Canonical web formatting, lint, types,
**410 tests (404 desktop + 6 trusted prototype)** and production builds passed. The
count replaces 12 obsolete route-alias tests with current queue/time regression
coverage; three existing Fast Refresh lint warnings remain. Windows Wails production
build passed with an isolated profile.

Focused evidence includes:

- Storage and authenticated TLS API pages with older visitor requests behind 105
  assistant proposals, authoritative totals, consumed/expired nonces and scope-bound
  cursors. Subsecond checks align queue expiry and token rejection at the boundary.
- Desktop TLS decoding of the real visitor response fields, always-present terminal
  pagination, exact repeated-hour UTC submission, and a confirmed POST followed by a
  failing GET without losing the decision acknowledgment.
- Shared provider tests for mixed totals beyond loaded pages, transient errors,
  disable, request drafts across remounts, synchronous double-click refusal,
  non-advancing cursors, expiry wakes, and initial StrictMode remount recovery.
- Civil-time tests for New York gaps/folds, Lord Howe half-hour transitions, invalid
  dates and explicitly selected instants. Planning-anchor reads leave the live
  analysis cache, worker deadline and journal unchanged.
- Browser inspection of the actual React screens with disposable synthetic bridge
  fixtures: approval count and history/undo, distinct source filters, full-width
  request controls and disclosure, explicit UTC offsets, a selected repeated-hour
  occurrence surviving the switch to Calendar, and approval reducing the shared
  count. The temporary fixture and local preview server were removed/stopped.

Logs: `.tools/approval-queue-{web,go,vet,race,build,focused-go,focused-web,api}.log`;
final expiry checks are in `approval-queue-go-expiry.log` and
`approval-queue-race-expiry.log`. These are local verification artifacts. No actual
external CalDAV write-back, production visitor exchange, native lifecycle, wearable
pilot or release qualification is claimed. C2 and the overall completion goal remain
open as described in the completion plan.


## UI streamlining pass — 2026-09-24

The design record is `ui-refactor-plan.md` §13. Full Go core, desktop, server and
contracts checks passed, as did canonical web formatting, lint, types, **435 tests
(429 desktop + 6 trusted prototype)**, the production web builds, and
`lint-ui-standards.mjs`. The three existing Fast Refresh lint warnings remain.

Verified in the real app (`wails dev` against a disposable synthetic profile,
driven from a browser):

- **Plan › Tasks.** Adding a task placed its suggestion under "Needs your decision",
  and the Plan badge and queue count rose together. Accepting it showed the undo
  toast, removed it from the queue, and put "Tonight 5:30 – 5:50 PM" on the task
  row. Undo from history returned the suggestion and cleared the row.
- **Plan › Calendar.** The board spans the page; the rhythm reads asleep, uncertain
  and awake like Home's outlook. Today shows the waking stretch under way from a
  now line to the night's onset band.
- **Data Sources.** Calendars are listed with kind and range; the placements
  calendar reads "Times you accept in Plan". "Add a calendar" opens the import card.
- **Log.** Sleep: quick buttons, the folded past-night form, one line per night,
  and the edit form and delete confirmation laid out without overflow.
  Medications: one tap recorded "taken" now, the history count rose, and the row
  read "last taken today 4:15 PM". Context: markers first, the form folded.
- **Rhythm, Sharing, Settings.** No page-level Refresh or explanatory banner;
  Settings tabs open by address (`#/settings/sync`, `#/settings/computer`); the
  sync status list no longer wraps a letter at a time.
- **Home at 3 AM** inside a predicted sleep: "Likely waking · Today 7:15 – 10:10 AM"
  replaced a "Next sleep" panel that showed only a waking window.

New regression tests, each checked to fail before its fix: accepted time on a
task (Go and web), today's waking stretch on the calendar, the placements
calendar's range, three-state calendar bands, the task list following a decision,
one-tap dose recording, the in-sleep waking panel, and the restored legacy
routes.

Not verified here: the Android companion, a Windows production build of this
branch, and a full screen-reader pass of the new layouts. Operational
qualification is unchanged.

## Almanac redesign — 2026-09-25

The design record is `ui-refactor-plan.md` §14. Canonical web formatting, lint,
types, **452 tests (446 desktop + 6 trusted prototype)**, the production web
builds and `lint-ui-standards.mjs` passed, the last now forbidding side stripes
and pills in every stylesheet. The three existing Fast Refresh lint warnings
remain. The Android `gradlew check` passed, including lint and the unit tests,
with new tests for the dial's three states, its sentence and its centre.

Verified in the real app (`wails dev` against a disposable synthetic profile,
driven from a browser at 737px and 1280px, in the Paper and Ink themes):

- **Home.** The lead sentence with its meta line, Record beside it, Fig. 1, and
  the three columns. With the records stale, the sentence gives the freshness
  explanation and stops. Before this fix it went on to print a sleep window
  that had already begun. The figure says what brings it back without repeating
  the reason. The diary still lists the calendar's events.
- **Masthead.** One line at desktop widths; the date drops under 1180px, and
  under 980px the utility links and the five destinations take a line each.
- **Plan › Week.** Four days by default; Day and Week, the steps and Today move
  as labelled. Recorded, likely-asleep and uncertain bands; events, a dashed
  suggestion accepted from the board and opened for its reasons; a narrow
  column keeps a block's words and moves its decision under the board. The
  stale-estimate note shows when Home withholds its figure.
- **Tasks, Log, Rhythm, Sharing, Data Sources, Settings and the assistant.**
  Set in the new language with no stripes, pills or card boxes left.

Verified on the Android emulator (`ZeitBoard_Completion_Test`, sample mode):
the dial draws tonight's onset band, the night and the morning's wake band,
three recorded nights and the hand. The centre reads "AWAKE 1 h 37 m since
07:20". The sentence reads "Sleep is likely to begin between 23:55 and 01:25
tonight, and you will probably wake between 07:35 and 09:25 tomorrow." Two
defects were found this way and fixed. The sentence was cutting the wake band
at the dial's 24-hour edge. The sample data was fixed in June, which left the
dial empty.

The test AVD's app database came from an older development schema and failed
with "no such column: newer.sequence". Clearing the synthetic app data fixed it.
The current schema has the column.

Not verified here: a Windows production build of this branch, a full
screen-reader pass of the new layouts, and the Android dial against a live
server's forecasts. Operational qualification is unchanged.

### Fonts and notes, same day

Newsreader and Public Sans are bundled (OFL, with their license texts). In the
running app `document.fonts` reported both faces loaded, with the Latin
Extended subsets left unloaded until needed. On the emulator the dial's figure
and sentence are set in Newsreader and the labels in Public Sans.

The second pass was checked screen by screen in the running app, in the Ink
theme at 695px. Home's note closed with its ×, was listed in Settings ›
Display as "What the forecast is · Home", and came back with Show again. The
conflict versions read as two framed choices. The past-night form and the
settings groups sit on sheets. The notes on Log, Rhythm, Data Sources and
Sharing each show once with an ×. New tests cover closing a note, remembering
it across a reload, and showing one or all again (449 desktop + 6 prototype
tests); the Android `gradlew check` passed.

## First-run setup — 2026-09-25

Checked in the running app against an empty, disposable profile (`wails dev`
with a throwaway `APPDATA`), in the Ink theme at desktop width and the Paper
theme at 700px:

- **Empty.** Home read "Nothing is recorded yet. ZeitBoard looks ahead once it
  has 7 nights." Fig. 1 showed seven empty discs, then the four ways in.
- **The past-night link.** "Add a past night" opened Log › Sleep with the form
  unfolded and its first field focused.
- **Three nights, added with that form.** Home read "You have recorded 3 of the
  7 nights ZeitBoard needs before it can look ahead." Three discs were filled.
- **Seven nights.** Four more nights produced an estimate, and Home became the
  almanac page with its forecast.

The filled discs first used the Week board's recorded-sleep wash, which was
too faint in the Ink theme. They now use the figure's asleep tone.

Tests cover the estimator's count (short sleeps are not counted), the
overview's progress field for empty and refused states, the normaliser
rejecting an unsound count, each lead sentence, the setup page's links and
tally, the plain-words refusal for a cycle gap, and the past-night address. The
desktop and core Go suites and the canonical web checks pass (456 desktop + 6
prototype tests).

## Clinical double plot — 2026-09-25

In the running app (disposable profile, eight days with seven recorded
nights), Log › Medications › Build report, with "Each row" set to "A day and
the next", drew nine rows: each night stepped later down the page, the right
half repeated the next row across an inked midline, and the first and last rows
read "No data" on their own halves. The nine axis hours sat over their rules.
The running service's export of the same range carried the double-plot rules,
nine axis labels and "double plot, 48 hours a row" in its header.

Tests cover the doubled rows against the 24-hour report (unchanged counts, own
halves at half scale, repeats only from the next row, none past the range), an
unsupported orientation, the export's axis positions and its text alternative
naming each night once, the preview normaliser counting repeats once and
accepting a day with no sleep beside a repeated night, and the form sending the
orientation. The desktop Go suite and the canonical web checks pass (460
desktop + 6 prototype tests).

The blank sleep log, rendered from the running app's own module, filled one
landscape page: a month and a time zone to write in, one line of instructions,
31 rows of 24 hours from 6 PM, and a notes column. Tests pin its hours, rows,
heavier midnight and noon rules, the absence of scripts and network references,
and its content-security policy.

## The Week board without sight — 2026-09-25

In the running app (disposable profile with an estimate), the Week board's
accessibility tree named each day column ("Saturday, September 26") and
gave its bands as time ranges: "Sleep may begin, 6:15 AM to 7:45 AM",
"Likely asleep, 7:45 AM to 2:00 PM", "Waking likely, 2:00 PM to 4:00 PM",
and today's "Recorded · 8 hours, 6:00 AM to 2:00 PM". Tests pin the clock
wording (midnight and noon named), the spoken dates, a suggestion's buttons
found inside today's group, and the bands' spoken ranges (462 desktop + 6
prototype tests). Not verified here: NVDA or Narrator reading the board.

## Android at night — 2026-09-25

On the test AVD (sample data), with `cmd uimode night yes`, the Now screen drew
the Ink page: cream type, light-blue sleep arcs, amber hatching, the rust hand,
and light status-bar icons. Settings showed dark fields with hairline edges and
no light patches. With `night no`, Paper returned unchanged, with dark
status-bar icons. `gradlew check assembleDebug` passed, including the new
palette contrast test (both themes, text at 4.5:1 and the dial's marks at 3:1).
The emulator's own System UI stalled once while switching modes under software
rendering; ZeitBoard kept drawing.

At 320dp (`wm density 540` on the 1080px panel) Now, Plan, Log, Doses and
Settings fitted without clipping once the tab bar gave "Settings" room; before,
it broke as "SETTING / S".

## Printing the clinician report — 2026-09-26

In the running desktop app (`wails dev`, disposable profile), Log ›
Medications › Build report › Print or save…, with EXPORT typed, then "Print or
save as PDF", opened WebView2's print dialog on the report: "Sleep and
medication context report", five sheets, with the printer list offering the
PDF destination. Cancel returned to the report. The first attempt found the
report's buttons disabled after a minute: the analysis worker had announced
an unchanged result as an update. A test now shows three unchanged minutes
announced once and a changed result announced again (it fails without the
fix). The export's field and three buttons also squeezed into three-line
stacks at 1180px; they now keep one line, moving under the text when needed.
Desktop Go suite and canonical web checks pass (464 desktop + 6 prototype
tests).

## Accessibility audit of every screen — 2026-09-26

No screen reader is installed here (NVDA would need downloading), so the
running app was audited with a script over its DOM on all fourteen screens,
each Settings tab, and the open assistant panel. The script looks for controls
with no accessible name, fields with no label, duplicate IDs, skipped heading
levels, focusable elements inside `aria-hidden` and positive tab order. It
found none. Planted faults of each kind were all reported, so the empty
result is meaningful. A pass with NVDA or Narrator remains to be done; this
checks structure, not how it sounds.

## Plans on the Android dial — 2026-09-26

On the test AVD in sample mode, the dial drew the two sample accepted times as
ink arcs just inside the forecast ring, and the legend gained "Plans". Tests
cover every link in the path: the contract's placement example validates; the
server accepts a placement and rejects another record's id, a reversed or
day-long interval, an unknown zone and a title; the desktop builds the payload
from an accepted block with no title, stops sending it once acknowledged,
queues its erasure when the block is deleted (and ignores an acknowledgment
that arrives after), confirms it when pulled back, and settles its tombstone
without touching the block; the companion parses placements and their
tombstones, titles them from open tasks only, and cuts them to the dial's day.
Core, desktop and server Go suites, the contract checks and the Android
`gradlew check` pass. Not verified here: a placement travelling end to end
through a live server to a phone.

## The portal in the Almanac — 2026-09-26

The real portal handler was served locally with synthetic snapshots (a
throwaway harness, not committed). In the browser pane: the passcode page, the
availability page in Paper at desktop width (a sentence lead, Fig. 1 with
today's band from now and an accent now-line, the windows as entries with an
accent "now", a solid "Ask for a time"), the stale page in Ink at 375px (the
freshness line in the accent, windows across midnight split between rows) and
the request form. The axis's last label wrapped at first; it no longer does.
Tests pin the figure's geometry (nothing before now, a window across midnight
split, shading past the estimate, the legend's key only when needed) and the
font route (only the bundled files, typed as fonts and cacheable, with
`font-src 'self'`); the existing suite still proves there is no inline style,
script or third-party reference on the page. Server Go suite passes.

## Consistency pass — 2026-09-26

The real app (`wails dev`) was driven in the browser pane against a disposable
profile under `.cache/dev-profile`, seeded through its own methods with 42
synthetic drifting nights, three tasks, a synthetic ICS calendar and one
medication. Checked after the changes: Rhythm opens on "Reading your
records…" and draws its charts; the drift chart has round points, dates under
their points and whole-hour labels on their gridlines; Rhythm tabs change the
address; medication records delete through the shared confirmation; the
Settings › Sync checkbox and status labels lay out correctly. Web checks:
format, lint (no errors), typecheck, 469 tests (new: `useLoaded`, route and
refusal cases), production build; desktop Go tests pass.

## Recipient preview and the day in progress — 2026-09-26

A disposable instance (`.cache/zbsrv`, loopback, runtime self-signed TLS, portal
on) was enrolled from the real desktop app, which pushed 42 synthetic nights.
A link created from the desktop previewed on the Sharing screen with the
portal's page; its markup carried no link, script or handler. Before the fix
the page read "Likely not awake right now" at 7:55 AM with the owner awake
since 6:15; after it, "Likely awake right now" with today's window running to
10:45 PM. Tests: portal preview rendering (page without document, inert
request button, dead links preview as unavailable), the owner route (no visit
recorded, private label absent, 404 for an unknown link), the desktop method
(off without sync, refuses a preview for another link), the sanitizer
(scripts, handlers, styles, links, fetching CSS removed) and the Sharing screen
flow; server, desktop Go and web suites pass.

## Live availability page — 2026-09-26

The real portal handler was served locally with synthetic snapshots (a
throwaway harness that republished every 45 seconds; not committed). In the
browser pane, after entering the passcode, the page opened its event stream
and loaded only its own script; when the harness published a new estimate
the page re-read itself and changed from "Likely awake right now" to "Likely
not awake right now" with the new window, without reloading (a marker set on
the window survived). Tests: a publish reaches an open stream with only a
version and freshness; a third stream on one session is refused with 429;
revocation sends `gone`; a stream needs a session; the page states its next
change and keeps a `noscript` reload; an in-place refresh is not counted as a
visit; the script is served from the portal with no remote reach; the page's
only script is its own file. Suites pass with the race detector.

## Request threads end to end — 2026-09-26

Against the disposable local instance, with a link created from the real
desktop app granting requests and messages, a scripted visitor (the browser pane
refuses the instance's self-signed certificate) entered the passcode, asked for
a time, exchanged its one-time code for the request cookie and wrote a two-line
message; the status page showed it under "You". The desktop app listed the
request with its thread, and the owner's reply appeared on the visitor's page as
"They wrote". Tests: the thread store (grant, closing on the answer, per-thread
limit with the owner exempt, validation, retention and erasure, sealing bound to
thread and author), the visitor route (authorship, synchronizer token,
escaping, the no-thread link), the owner routes (list, reply, closed after the
decision, erase, unknown request), the desktop methods and the Approvals card
(reply, delete through the shared confirmation).

## Notices about time requests — 2026-09-26

Server: a visitor's request, a message written before the request reached the
owner's queue, and the owner's decision each became exactly one event (replays
added none), the message's notice pointed at its request, the feed carried
none of the request text, message text, handle or link label (canaries), a
caught-up device read nothing new, `after=latest` returned the head, and the
route refused a negative cursor and a request without a device token. Android
(JVM): the feed parser refuses unknown kinds, a missing cursor, another schema
and a negative cursor; an answer in the same page suppresses the notices for
its request and retires a shown one, and expired events are skipped; the
notifier starts at the head, then shows what follows, keeps its place after a
failed read, clears place and notices on reset, and does nothing without a
server. Android unit tests, lint and the debug build pass; server suites pass.
The device run on an emulator is still to be recorded.

## Medication and marker sync between computers — 2026-09-26

Server: each new kind has valid and invalid cases checked against both the JSON
Schema and the Go validator; erasing a definition removed its revisions, doses
and corrections and left a medication whose id merely begins the same
untouched; later uploads for it were refused; erasing a dose removed its
corrections. Desktop store: upload order (definition, dose, correction) and
paging; the highest revision wins and a replayed older one is skipped; an edit
made while another computer changed a different field rebases to one revision
holding both, with the rebase rules pinned separately (the same field, a
cleared field, an invalid combination, an identical edit, no base); doses and
corrections that arrive before their definition wait and apply when it arrives;
two computers' first corrections of one dose both apply; a deletion queues its
erasures, including an upload acknowledged after it, and refuses later records;
tombstones from another device erase without queueing again, including a
kindless one routed by what the device holds; markers upload, download, refuse
a conflicting copy and erase; a new server receives what it does not hold.
Breaking the rebase or the suppression check makes these tests fail. End to
end, two desktops on one stateful peer exchanged a definition, a dose and a
marker; a correction made on one changed the other's clinician report;
concurrent edits converged on one revision carrying both changes; deletions
travelled both ways with nothing left pending. The core, server and desktop Go
suites and the web tests (477), types and formatting pass.

## One assistant snapshot — 2026-09-27

The test day is synthetic: ten nights, an imported appointment carrying a private title and
location, a task whose suggestion was accepted and one still awaiting a decision, a scheduled
medication with a dose note, and a travel marker with a note.

The local agent's `get_snapshot`:

- validated against `assistant-snapshot.schema.json`;
- contained none of the private canaries (titles, location, the imported entry's own id, labels,
  notes);
- said "awake" exactly as the overview did, with awake-for rounded to five minutes;
- gave the onset and wake ranges the outlook computes;
- listed the appointment and the accepted time, the latter carrying its task id;
- gave the pending suggestion under the same proposal id as the planner, and counted it under
  needs-you.

With nothing recorded, the snapshot still validated and stated an empty rhythm, an unknown presence
and a refused plan.

The chat request now carries exactly the planning view's sections, with no sleep section and no
awake-for. On the server:

- the model context gained the snapshot's rhythm, timeline, reachable hours, commitments, decisions
  awaiting the owner, unplaced tasks and needs-review flags, all as civil times;
- no snapshot sentence reached the model, and no raw instant either;
- unreadable values were dropped or read as the least trusting value;
- a withheld estimate stated no presence;
- a chat snapshot carrying a sleep, medication, marker, task or sync section failed strict
  decoding.

The Home lead's sentences are unchanged now that the lead reads the desktop's ranges.

In the running desktop (disposable profile, synced, records about 17 hours old), an MCP client
listed `get_snapshot` second and received every section (5.7 KB). It stated a stale estimate: no
presence, and Home's own explanation. That exposed a defect: Home's synced overview said "cannot
confirm how recent the underlying records are". It now carries this computer's verdict ("The
newest sleep record is about 17 hours old…"), matching the snapshot. A test pins it and fails when
the fix is removed. The core, server and desktop Go suites, the web tests, types, formatting and
lint pass.

## The companion reads medication records — 2026-09-27

JVM:

- the contracts' own schema-validated fixtures parse as the pulled records the desktop uploads: a
  medication definition revision, a dose, a dose correction and a context marker;
- tombstones naming each of the four kinds validate;
- a page carrying every kind parses in order;
- refused: another revision's id, an unknown schedule kind, an unknown dose status, a field the
  contract does not carry, a correction that changes nothing, an unknown marker kind, and a tombstone
  naming a kind that does not sync.

Instrumented, on the `ZeitBoard_Completion_Test` emulator (8 replica tests): a medication, its dose,
the dose's correction and a marker were all kept, and a medication tombstone left only the marker.
Android unit tests, lint and the debug build pass.

## Doses on the phone — 2026-09-27

JVM:

- a tap produces one valid `medication_event`: now, truncated to the second, in the home zone,
  user-reported, and never marked scheduled, since adherence counts only explicit marks
  (ADR-0027), as on the desktop;
- an unknown status is refused;
- corrections apply in creation order, and an exclusion hides the dose;
- the words match the design ("Usually 10:00 PM", "Usually 10:00 PM New York time" when the phone
  is elsewhere, "Last taken yesterday at 10:05 PM", "…, uploading");
- the repository queues exactly one dose for a listed medication and none for one no longer on the
  list.

Instrumented, on the emulator (9 replica tests): a downloaded dose appears as its correction left it,
a tap on the phone becomes the latest dose and is marked pending, and a medication tombstone removes
the medication and the queued tap.

## Medications and doses across devices, recorded run — 2026-09-27

The server was a disposable local harness: one synthetic store and API, served over HTTP on the
phone's loopback (through `adb reverse`) and over self-signed HTTPS for the desktop. The phone was
the `ZeitBoard_Completion_Test` emulator.

The opt-in integration test `aDoseTappedOnThePhoneReachesTheComputer`:

- a second device uploaded a medication definition;
- the phone's real repository listed it, recorded a dose and uploaded it;
- the other device downloaded that dose under the phone's event id.

Then the real apps:

- The desktop (disposable dev profile) enrolled with the harness and uploaded its medication.
- The phone enrolled through Settings. Its Doses screen listed both medications with their usual
  time and latest dose.
- A Taken tap for Melatonin showed "Last taken today at 00:46".
- The desktop's next sync pulled the tap into Medications, both the quick doses and the history
  ("Taken · Melatonin · Sun Sep 27, 12:46 AM EDT … inside a predicted sleep window"). It also
  reached the clinician report, aliased as "Medication 1" and not counted as scheduled.

The run found four things:

- the phone's Settings still said medication events never upload (corrected);
- "UTC time" should read "UTC" (now fixed);
- two desktop phrases state another zone's times as if they were local (a schedule in UTC, a dose
  recorded in UTC);
- the desktop's "Local private data" label no longer holds with sync.

The desktop fixes follow separately.

## One registry of agent actions — 2026-09-27

`core/agentactions` tests:

- every action is complete and unique;
- every proposal is named `propose_…`, has a card title and says a human must approve it;
- no action is named for approving, applying, accepting or deciding;
- direct actions are offered only on the local endpoint;
- the task target's rules refuse each invalid field;
- the action enums of `assistant-action`, `direct-proposal-request` and `proposal-response` equal
  the registry. Removing the chat assistant from one proposal made two enum checks fail.

Each surface is tested against the registry:

- the server connector and the local endpoint list exactly its actions, under its titles and
  descriptions;
- the local endpoint shows proposals only while a backend can take them, and charges exactly the
  registered proposals to the propose budget;
- every action the model's schema prompt names passes the assistant's validation, and every
  proposal offered to the chat assistant is named in the prompt.

The core, server and desktop Go suites and the contract fixture check pass.

## An agent proposes a dose — 2026-09-27

Store (`core/storage/sqlite`, synthetic medication):

- a proposed dose records nothing until it is recorded;
- once recorded, it is one medication event: manual, user-reported, not scheduled, recorded at
  the decision, under the dose's own time and zone, and it is queued to upload;
- a recorded proposal cannot be recorded again or discarded;
- a discarded or lapsed proposal records nothing, and a lapsed one cannot be recorded;
- an unknown medication or an inactive one is refused;
- the twenty-first waiting proposal is refused until others lapse;
- history older than thirty days is pruned;
- erasing the medication erases its proposals. Removing the cascade made that test fail.

Desktop (`propose_log_dose` through the local endpoint's dispatch):

- the result carries the proposal id and no label;
- the snapshot counts one waiting dose, then none once it is recorded;
- the queue re-attaches the label for the screen;
- recording produces the dose in Medications, not marked scheduled;
- refused, with "No dose was proposed", and queued nothing:
  - a label given as the id, an unknown id, or a dose amount as the status;
  - a future dose, or one over a week old;
  - a note, a scheduled mark, or no target.

Server: a `propose_log_dose` sent to the direct proposal endpoint, even with a task target, is
refused and stores nothing. The registry's tests hold dose proposals to the local endpoint.

Web:

- the queue counts a proposed dose with the other sources and shows it in Plan;
- Accept sends `record`, refreshes medication views, and moves the dose to the history;
- normalizers refuse malformed queues;
- the event bridge refreshes the queue when an agent proposes.

In the running desktop (disposable dev profile), an MCP client called the local endpoint:

- `propose_log_dose` was listed;
- a medication label passed as the id was refused;
- a proposal for a synthetic medication was queued, and the snapshot counted it.

Home listed it first under "Waiting on you" (4): "A dose your assistant asked to record, taken
today at 5:36 AM". Plan showed the same dose as a card: "Assistant proposal · Record dose",
"Nothing is recorded until you accept · lapses tomorrow at 5:36 AM". Accept dropped the count to
3, moved the dose to the history, and Home's doses column read "Last taken today at 5:36 AM".

The core, server and desktop Go suites, the contract fixture check and the full web check pass.

## The desktop names its own time zone — 2026-09-27

- On this Windows computer, Windows' ICU named `America/New_York`, and the named zone keeps the
  computer's clock offset. A test checks that offset on every machine it runs on.
- Go's placeholder "Local", an empty name and an unknown zone are refused.
- The calendar importer still maps Windows zone names, now through `core/timezones`, and its
  tests pass.
- The desktop's tests pin their computer to New York and pass. The package vets for Linux and
  macOS as well.
- The core and desktop Go suites pass.

## The voice-client path survives restarts — 2026-09-27

Bridge tests, against real endpoint handlers:

- after thirty idle minutes, the next call opens a new session and runs once;
- after the app restarts on a new port with a new token, the next call reaches the new app;
- a call that failed after reaching the app (HTTP 500) is not retried;
- input that starts with a byte-order mark is read;
- `RunBridge` started before the app answers "ZeitBoard is not running". It then serves once the
  app starts, answers again while the app is stopped, and carries on after the app restarts,
  without exiting.

Removing the retry made three of these tests fail.

The real smoke, with a freshly built bridge against the running desktop (disposable dev
profile), passed every check:

- 14 tools, none deciding;
- facts, with the rhythm estimated;
- the refusal;
- a proposed dose waiting for the owner;
- after the app was stopped and started again during the run, the same bridge session carried on.

The dose it proposed appeared on Home. Declining it there dropped "Waiting on you" from 4 to 3,
and recorded nothing: Melatonin still read "Last taken today at 12:46 AM".

The first real run found the byte-order mark: PowerShell wrote EF BB BF before the first message,
and the bridge answered a parse error.

## The server's connector and a configured model — 2026-09-27

Tests:

- Provider:
  - a hosted provider without a key stays off;
  - `openai_compatible` needs an endpoint and a model, but no key;
  - endpoints are accepted over HTTPS, or plain HTTP to `127.0.0.1`, `::1` or `localhost`;
  - endpoints are refused over plain HTTP to a LAN address or a named host, over another scheme,
    with credentials, or as a relative URL;
  - a keyless server gets no `Authorization` header, and a keyed one gets the bearer key;
  - the request asks for a JSON object.
- Connector:
  - a propose result and the proposal list carry no `decisionToken`, while the proposal is
    pending;
  - input starting with a byte-order mark is read;
  - the registry test still holds the tool list.

The real smoke used a disposable `zeitboardd` with `openai_compatible` pointed at a local Ollama
serving `qwen2.5:0.5b`. The connector device was enrolled like any device. The run passed:

- 8 tools, none deciding;
- facts, with the provider reported as `openai_compatible/qwen2.5:0.5b`;
- proposals listed with no approval tokens;
- a proposal waiting for the owner;
- the assistant refused the dosing question;
- after the server was stopped and started mid-run, the same connector session carried on.

The planning question reached the model, but its replies were unusable, and the server said so
("unknown", no proposal). Sent the server's exact prompt three times, the 0.5B model:

- left out `schema_version`;
- copied the enum text as the action;
- filled the target with invented values such as `default_start_time`.

The server's strict parsing refused all three, as it should. A model that follows the action
schema needs a larger download, which was not made. The contract fixture check and the server
suite pass.

## An agent proposes a task — 2026-09-27

Registry: a new task's title must be 1 to 120 characters on one line, and it takes 5 to 720
minutes. Also refused: an empty bound, a latest finish already past, and bounds too close for
the task. The desktop-only subjects are held to the local endpoint.

Store (`local_agent_proposals`, synthetic records):

- a proposed task adds nothing until approved;
- approved, it is an open task at revision 1 with the proposal's title, trimmed, and its length
  and bounds, created at the decision;
- a task the store would refuse is refused as a proposal;
- doses and tasks share the limit of twenty waiting;
- erasing a medication erases its dose proposals and keeps task proposals;
- the dose checks carried over unchanged: approval, rejection, lapse and pruning.

Desktop, through the endpoint's dispatch:

- the task waits and the snapshot counts it;
- accepting adds it, and it appears in Plan's task list;
- refused, with "Nothing was proposed": no title, a two-line or 121-character title, a 2-minute
  task, a past finish, a task id, notes, and no duration.

Web: the queue counts a dose and a task, and shows both.

- Accepting the dose sends `approved` and refreshes medication views.
- Declining the task sends `rejected` and refreshes nothing.
- Both then appear in the history.
- Normalizers refuse a proposal with both kinds or neither.

In the running desktop (disposable dev profile), an MCP client:

- found `propose_add_task` listed;
- was refused a two-line title;
- proposed "Call the pharmacy", 15 minutes, by three days on, and the snapshot counted it.

Home listed it first under "Waiting on you" (4): "A task your assistant asked to add, 15 minutes,
by Wednesday at 10:08 AM". Accepting it added the task, and Home at once showed the planner's
suggestion for it: "Call the pharmacy — A suggested time, Today 11:00 – 11:15 AM".

The core, server and desktop Go suites, the contract fixture check and the full web check pass
(485 web tests).

## A time request reaches a phone while the desktop is closed — 2026-09-27

The C6 device run, all with synthetic data and disposable stores:

1. **Server.** The real `zeitboardd` with its portal enabled, on a fresh data directory. A
   development-only loopback proxy on `127.0.0.1:18790` let the emulator (through `adb reverse`)
   and a browser visitor reach its self-signed HTTPS over plain loopback HTTP. The portal's
   public origin was set to the proxy's.
2. **Owner's desktop.**
   - Its disposable profile was enrolled with the server; its first sync re-uploaded its records
     to the new server, as ADR-0045 intends.
   - In Sharing it created a link for "Sam" with all three permissions and a synthetic passcode.
   - The desktop was then quit: no ZeitBoard desktop process, and its dev server down.
3. **Phone.**
   - The companion (`ZeitBoard_Completion_Test` emulator) was enrolled in Settings with the
     server's address and enrollment secret.
   - "Tell me when someone asks for a time" was turned on, and Android's notification permission
     was allowed. Its first check ran at once and set its starting point.
4. **Visitor.** In a browser, the link and passcode opened the portal. It said availability was
   not being shared: the owner's newest sleep record was about 27 hours old, so the estimate was
   withheld. The visitor asked for "Tomorrow, 2:00 PM to 6:00 PM, for 30 minutes", with a name
   and a note. The portal confirmed the request and said the date was beyond what an estimate
   could check.
5. **Notice.**
   - Forcing the periodic job early did nothing: WorkManager refuses to run periodic work before
     its time.
   - On its natural tick, at 10:35:33, the notice worker ran and succeeded, and the phone showed
     "ZeitBoard · Time request — Someone asked for a time. Answer it in ZeitBoard on your
     computer."
   - The notification record: channel `time_requests`, visibility private with a public version
     for the lock screen, auto-cancel, and a tag naming the visitor request.
   - It named no one and carried neither the note nor the window.

About 14 minutes passed between the request and the notice, within the documented 15-minute
cadence. Retiring the notice once the request is answered elsewhere was not re-run here; its tests
and the 2026-09-26 record cover it.

On the same phone: the Now screen's "PERMISSION" key broke as "PERMISSIO / N". After the fix it
reads on one line, and Settings' "HELD ON DEVICE" wraps between words.

The earlier note about content drawing under the status bar did not reproduce: scrolled content
passes under the opaque header.

During the run the disposable server's enrollment secret was shown once in a local tool log. It
was rotated afterwards.

## Suggested times decided together — 2026-09-27

Desktop, with three synthetic tasks planned at a fixed time:

- One at a time, the second acceptance from the same review fails as stale: the first changed
  the calendar the second was planned against.
- The three decided together are three approvals, with three app-owned blocks and nothing left
  pending. Each decision record carries its own suggestion's title, start, calendar hash and
  reasons.
- A calendar import between the review and the decision makes the batch fail as stale. No block
  and no decision is recorded.
- Two declined together write no block.
- Refused: an empty batch, the same suggestion twice, and an unknown decision.

The existing single-decision tests pass through the shared path.

Web:

- The queue offers "Review 2 suggestions together".
- With one suggestion left out, "Accept 1 suggested time" sends exactly the other one, as
  `approved`. The count drops and the left-out suggestion returns as its own card.
- A stale batch shows "Something changed since you reviewed these, so none was decided. Review
  them again." and the count is unchanged.

In the running desktop (disposable dev profile), Plan showed "Review 4 suggestions together". The
review listed Email Dr. Okafor, Call the pharmacy, Taxes focus block and Grocery run back to back,
each with its time and reasons. With Grocery run left out, "Accept 3 suggested times" recorded
three decisions: "Accepted 3 suggested times. Undo". The count fell from 5 to 2, and Grocery run
returned as its own card at the same time.

The decision history listed an Undo for each of the three. Undoing Taxes focus block brought only
that suggestion back.

The run found that each checkbox's accessible name ran the row together ("Email Dr.
OkaforToday 11:00 – 11:30 AMIn…"). It now reads "Taxes focus block, Today 11:45 AM – 1:15 PM".

Running the desktop suite also found a flaky test from the agent-proposal work. Two proposals
made in the same second were listed in the order of their random ids, and the test assumed one
order. Ties now list the last made first, and the test finds each proposal by id. Six repeated
runs, and five of the order-sensitive tests, pass.

The core and desktop Go suites and the full web check pass.

## Accepted times written to a CalDAV calendar — 2026-09-27

Store, against SQLite:

- Nothing is queued while writing is off.
- An ICS file, or a calendar that is not there, cannot be the target.
- Turning writing on queues only the accepted times that have not ended.
- Refreshing the calendar keeps writing on.
- A time undone before it was written leaves nothing to do.
- Undoing a written time queues its removal with the ETag it was written at.
- A time undone while its write was in flight is removed once the write lands.
- Conflicts are never retried on their own.
- A failed write waits for its retry time, unless "Try again now".
- Stopping, or removing the calendar, erases the sign-in and every tracked write.

Desktop, against an in-memory CalDAV server that enforces If-None-Match and If-Match:

- A wrong sign-in is refused, and writing stays off.
- A sign-in that may only read is refused.
- Three accepted times are written, and the status never carries the password.
- A refresh recognises the three as ZeitBoard's own and imports none of them.
- Undoing removes one.
- An event the owner edited is left in the calendar, and "Remove it anyway" removes it.
- A lost answer is adopted: the earlier write is kept, not rewritten, and later removed at its
  own ETag.
- Someone else's event at ZeitBoard's name is left alone, and cannot be removed from ZeitBoard.
- A one-off 503 retries after a minute, or at once on "Try again now".
- A PUT that a 301 turned into a GET is reported as moved, not written.
- Only resources directly in the collection are ever removed, and weak ETags are dropped.

Three mutations each fail a test: removing without If-Match, adopting any UID, and trusting a
redirected write. The web tests cover the offer on CalDAV rows only, the refused and accepted
sign-in, settling a conflict, trying again, the writer's announcement, and stopping only after the
confirmation. The Wails bridge test covers string rejections.

In the running desktop (disposable dev profile), with a loopback CalDAV server holding one of the
owner's own events ("Dentist"):

1. Importing the calendar, which held only Dentist, imported that one event.
2. A wrong sign-in showed "Your calendar did not accept this sign-in." The right one turned
   writing on.
3. Accepting two suggestions together wrote both in the same second (two PUTs, 201).
4. A refresh read "Imported 1 event, 1 busy. 2 were ZeitBoard's own accepted times, already on
   the board."
5. Undoing Grocery run removed it (DELETE, 204).
6. With Taxes focus block edited in the calendar, its undo was refused (DELETE, 412). Data Sources
   listed it as "Today 3:30 PM · It was changed in your calendar after ZeitBoard wrote it.",
   with "Remove it anyway" and "Keep it in the calendar".
7. "Remove it anyway" removed it (DELETE without If-Match, 204). Dentist was never touched.
8. "Stop writing" asked first, then turned writing off. The database held no sign-in and no
   tracked writes.

The core and desktop Go suites, the full web check and the UI standards check pass.

## Sleep history read a page at a time — 2026-09-27

Store:

- Seven nights read three at a time come newest first with the total. The last page holds the
  seventh, and a page past the end holds none.
- A week's range finds a night recorded inside it, and one a correction moved into it. It leaves
  out one a correction moved away, and one recorded outside it.

Desktop:

- Sixty nights read as a page of fifty and a page of ten, meeting without a gap. A page asked for
  past the end reads as the last.
- A week reads only the nights it touches. A backward range, one longer than 45 days, and one
  that is not RFC 3339 are refused.
- Source counts:
  - five nights, one excluded and one reclassified, count as five, two corrected and one
    excluded;
  - the newest corrected night is the one the inspector shows;
  - two imported nights, one observed and one reported, count as two sources.

Web:

- The log pages through the desktop, and the loaded-data hook reads again for a new page without
  a flash of loading, dropping a late answer for the old page.
- Data Sources does not claim "None yet" before the counts arrive.
- Rhythm's inspector shows a night's newest change.
- The sync row reads "last synced Sep 27, 2:51 PM" once.

In the running desktop (disposable dev profile), with 42 imported and 9 added synthetic nights:

1. Log read "Entries 1-50 of 51". "Next entries" showed only 5 January 2025, "Entries 51-51
   of 51".
2. Deleting that night returned the log to one page of 50, newest first.
3. Rhythm › Sources counted 42 imported and 8 manual nights. After two edits to one night, it
   showed the second edit, matching the effective interval.
4. Data Sources listed "8 records · manual / user reported · 1 corrected".
5. The Week board for 23–26 September drew seven recorded bands. The first was a night that began
   the evening before the first day shown.

The core and desktop Go suites and the full web check pass.

## Dose history read a page at a time — 2026-09-27

Desktop:

- Fifty-five doses of two medications, an hour apart, read as a page of 50 and a page of 5,
  newest first, meeting without a gap. A page past the end reads as the last.
- Each medication carries its own newest dose. A skipped dose logged in New York at 00:46 is
  newer than a taken dose logged in UTC at 04:41, and is the one carried.
- The existing medication, agent-proposal, report and sync tests now read doses from the history
  page. The newest dose on the medication equals the history's first.
- Deleting the only dose clears it from both.

Web:

- The history reads a page at a time through the desktop, and re-reads when medication data
  changes.
- The quick taps word the dose they are given.
- The data reader requires a medication's newest dose to be its own, and present exactly when it
  has doses.
- The Medications screen's correction and deletion flow runs against a desktop serving the
  history page.

In the running desktop (disposable dev profile), with 50 synthetic doses added to 5:

1. The medications read carried no dose list, and each medication had its newest dose.
2. Log › Medications read "55 stored", "Events 1-50 of 55". "Next events" showed the five oldest,
   newest first.
3. One tap on "Melatonin taken now" changed its line to "Last taken tonight at 8:10 PM", and the
   history to "56 stored".
4. Home's taps read the same.

The desktop Go suite and the full web check pass.

## Upgrades from earlier builds — 2026-09-27

Schema comparison of every table, index and trigger, with whitespace folded, between each earlier
build and the current one:

| Store | From | Added | Changed | Removed |
|---|---|---|---|---|
| Desktop | 2026-09-08 (465c26e) | 34 | 0 | 2, dropped by medication sync |
| Desktop | 2026-09-21 (7a423d7) | 22 | 0 | 2, the same |
| Desktop | 2026-09-25 (39d4823) | 15 | 0 | 2, the same |
| Desktop | 2026-09-26 (b888d54) | 7 | 0 | 0 |
| Desktop | 2026-09-27 (7714397) | 5 | 0 | 0 |
| Server sync | 2026-09-08 (465c26e) | 5 | 0 | 0 |
| Server portal | 2026-09-08 (465c26e) | 3 | 0 | 0 |

Standing tests:

- `core/storage/sqlite`: `testdata/upgrade-from-2026-09-08.sql` was written by that build's own
  store, with synthetic records. It opens with exactly a new database's schema. Both nights, the
  corrected start, the task, the medication, its skipped dose with one correction, the marker and
  the imported calendar all read back, and a new night appends.
- `apps/server/internal/store` and `apps/server/internal/portal`: each 8 September schema opens
  with exactly a new database's schema.
- A column default changed in the current desktop schema without a migration fails the test, and
  names the table.

## An unreachable server is not waited on again — 2026-09-27

Desktop, against a server that drops each request without answering, as a machine that is off
does:

- The first overview falls back to the local estimate and marks the outage.
- While it is down, nothing asks the server again: the next overview, the rhythm, the synced
  proposals, the visitor requests and the share links.
- Sync still tries.
- Once the server answers a sync, even with an error status, the next overview is the server's.
- After the two-minute hold a read asks again by itself.
- The hold lasts exactly two minutes, and an answer ends it.

Removing the check from the backend client makes the test fail, asking the server again while it
is down. Twenty repeated runs, and three runs of the backend suite, pass.

Web:

- With the synced sources unreachable and the owner's suggestions listed, the queue shows one
  calm status line naming the server, and no alert.
- Sharing's list words each reason it has no links to show.

In the running desktop (disposable dev profile, its server off), Plan's queue read "Could not
reach ZeitBoard's server. Anything waiting there appears here once it answers." in the queue's
muted style, above the two suggestions.

## Calendars refresh from their row — 2026-09-27

- Desktop, against the in-memory CalDAV server:
  - A calendar without a kept sign-in is refused a one-step refresh.
  - With writing on and one accepted time written, the owner adds an event in their own calendar
    app. Refresh then imports that event and recognises ZeitBoard's own.
- Web:
  - Refresh on the calendar written to refreshes at once and says what came back.
  - Refresh on any other calendar opens the form titled for it, with its address and name, and
    makes no request.
- In the running desktop (disposable dev profile, loopback CalDAV server):
  - With writing off, Refresh on "Owner calendar" opened "Refresh Owner calendar" on the CalDAV
    tab. The address and name were filled in, the cursor was in the username, and the password was
    empty.
  - With writing on, Refresh read "Owner calendar: Imported 1 event, 1 busy." without asking for a
    sign-in.

## Every screen as a screen reader meets it — 2026-10-08

`apps/desktop/frontend/src/accessibility.test.tsx` renders each of the sixteen screens and tabs.
It checks that every control (button, link, field, tab, switch and so on) has an accessible name,
that no id repeats, and that each page has exactly one top heading. All sixteen pass. Removing the
name from the notice's close button fails the six screens that show a notice. The check is
structural; the pass with real assistive technology is still the owner's step (C7).

## A night's last edit is undone in one click — 2026-10-08

- Desktop:
  - A night without edits offers no undo, and an undo request for it is refused.
  - After two edits, Undo brings back the first edit, with three corrections in the history.
    Undoing again restores the night as recorded and not excluded. Its newest history line reads
    "Restored the night as recorded", no further undo is offered, and an undo from the stale review
    is refused.
  - Undoing an exclusion includes the night again.
  - A Health Connect night whose start the provider revised: undoing the owner's edit returns to
    the revised start. Taking the unrevised observation as the baseline fails this test.
- Web:
  - Only the night with an edit to take back shows Undo. It sends that night's id and review token,
    says "Edit undone. It stays in the night's history.", and the row loses Undo once the log is
    read again. Showing Undo on every night fails the test.
  - The adapter reads a missing flag as nothing to undo.
- In the running desktop (disposable dev profile), on a night edited twice on Sep 27:
  - Undo moved it from 11:45 PM back to 11:30 PM.
  - A second Undo restored 11:00 PM to 7:00 AM. The "Corrected" tag and Undo went away, and the
    history's newest line read "Restored the night as recorded".

## A server test that expired with its fixture — 2026-10-08

From 2026-10-05, `TestABurstOfPushesPublishesOnce` failed every run. The test is not flaky. It
runs the real recompute worker, which had no clock of its own and read the real time. The
fixture's share link expires sixty days after the fixture's fixed instant, on 2026-10-05. After
that date the worker found no link to publish to, so the startup pass never published. The worker
now runs on the fixture's clock, advancing in real time, because its timers are real. The test
passes, and so does the rest of the server suite. The other fixed-clock tests already give the
code under test their own clock.

## Nights recorded more than once are listed — 2026-10-08

- Core: of five sessions, two describe one night and are merged. The other three are not merged:
  one is excluded, one is unclassified, and one is the next night. `Overlaps` names exactly the
  two merged records, earliest first, and the night between them.
- Desktop:
  - Two logs of one night, 30 minutes apart at the start and 10 at the end, are listed once. Both
    records are shown, earliest first, with the middle start. Excluding one empties the list.
  - With 23 such nights, twenty are listed, newest first, and all 23 are counted.
- Web:
  - Each record and the estimator's night are drawn on the night's own scale. The estimator's
    night is marked apart.
  - Exclude sends that record's id and review token, and announces the change to the other views.
  - A list cut short says so.
  - The adapter refuses an overlap of one record, and a count below the list's length.
  - Data Sources links to the list only when some night has more than one record.
- In the running desktop (disposable dev profile, two synthetic logs added over imported nights):
  - Sep 24 read "Starts 32 minutes apart, ends 8 minutes apart", and Sep 22 read "Starts 2 hours
    4 minutes apart, ends 2 hours 17 minutes apart". The Sep 22 bars visibly disagreed.
  - Exclude on Sep 22's log removed that night from the list and said Undo is in the sleep log.
  - Undo on that row in Log › Sleep brought the night back to the list.

## Sources say what they covered — 2026-10-11

- Contracts:
  - Every report outcome validates.
  - The schema refuses a read without its window or held count, an outage with either, another
    source, and any extra field such as a sleep time.
  - The sync batch carries a report.
- Core: validation refuses each malformed report. A status gives:
  - since when its outcome has held;
  - how far the newest read reaches, and what it held;
  - the device that reported last, among several.
- Server: pushes of reports validate, and the drift guard holds the schema and validator to the
  same verdicts. The exact bytes the companion emits validate too.
- Desktop store:
  - Reports arrive once and refuse an altered copy.
  - Erasure removes a report, and an erased report is not kept again.
  - Deleting all sleep data removes the reports and queues their erasure.
  - The upgrade test still passes.
- Desktop app:
  - A page of reports runs through the real envelope validation and decoding into a status with
    the newest record's end.
  - The snapshot with a source validates against its contract and carries no time of sleep.
- Window:
  - Each outcome is worded on Data Sources.
  - The likely cause follows the age only when the estimate is not current.
  - "since" and "after" take the moment without "on".
- Companion (JVM tests, lint and debug build):
  - Each check produces its outcome, and only reads state a window.
  - An unchanged check is not reported again within six hours. It is reported again after six
    hours, and a failure is reported at once.
  - Nothing is reported without enrollment or in sample mode.
  - What the phone sends, it accepts back.
- In the running desktop (disposable dev profile, synthetic reports added to its store and removed
  after):
  - Data Sources showed "Health Connect on your phone", "Permission off", since 8:26 AM, and where
    to allow it.
  - Home's lead read: "The newest sleep record is 3 days old, so the current state is not shown. An
    out-of-date answer is worse than none. The phone has not been allowed to read Health Connect
    since today at 8:26 AM."
  - After a newer read report, the lead read: "… The phone read Health Connect today at 9:07 AM and
    found no sleep in the last 30 days. 2 nights are held on the phone: their time zone differs
    from home."

## Clients trust the owner's server by its certificate — 2026-10-11

- Core:
  - The system's roots alone refuse a self-signed server. The server's own certificate admits it,
    and admits no other server.
  - Only certificates are accepted: a private key, text after the chain, an unreadable payload and
    an oversized file are each refused.
  - A DER certificate reads as PEM.
  - The fingerprint is the certificate's SHA-256.
- Daemon: the localhost certificate is kept. It is reused while good for more than a month and
  replaced within a month of its end, a damaged file is replaced, and the file holds the
  certificate in use.
- MCP connector:
  - A self-signed server is reached by its own certificate and refused without it.
  - Skipping verification works for 127.0.0.1 and is refused for a remote host, naming the
    certificate setting.
  - A missing file, a key or a directory leaves the connector unconfigured.
- Desktop:
  - Enrolling with a self-signed server fails without its certificate and refuses a key offered
    as one.
  - With the certificate, enrollment succeeds. The status gives the certificate's fingerprint and
    PEM, and the connection keeps it.
  - The chooser reads PEM and DER, returns cancel as cancel, and refuses a key.
  - The client cache keeps strict, skipping and pinned clients apart.
- Window: choosing a certificate shows its name, expiry and full fingerprint, and enabling sync
  sends it. Removed, it is not sent.
- Real daemon, run twice on the disposable development configuration:
  - Both starts logged the same kept certificate (SHA-256 08:5F:3B:…:13:F4).
  - `curl --cacert` with that file and verification on got 200 both times.
  - Without the file, the connection was refused (curl exit 60).

## The phone trusts the owner's server by its certificate — 2026-10-11

Companion JVM tests, lint, the debug build and the instrumentation compile all pass (125 tests).
They use two synthetic self-signed certificates for one name, made with openssl; only their public
halves are kept.

- A chosen PEM is described with the fingerprint openssl prints. DER reads the same, and so does
  the bounded reader.
- A key, junk, an empty file and an oversized file are refused.
- The trust manager accepts the owner's certificate and refuses the other with the same name.
- An HTTPS connection to a server given with a certificate uses that certificate's socket factory.
  One without a certificate keeps the system default.
- Enrollment already uses the certificate. The enrollment keeps it, and the status describes it.
  Enrolling again without one stops trusting it.
- On the test emulator, with the debug build:
  - Settings › Your server showed the empty Server certificate row.
  - "Choose certificate" opened the system's file picker, and the synthetic certificate was picked
    from Downloads. The row then read "zeitboard.home.test, until Sep 17, 2126", with the
    fingerprint openssl prints. The fingerprint first wrapped mid-byte, so it is now shown on both
    clients as two lines of sixteen bytes, and named whole for screen readers.
  - Remove returned the row to its empty state. The file was deleted from the emulator afterwards.

## The clinical chart saves as an image — 2026-10-11

- Layout:
  - The observed night sits a sixth of the way in, a third of the track long.
  - Taken, started, skipped (dashed) and context marks each keep the printed page's colour at their
    own positions.
  - Month headings, "no data", the axis labels, the report's boundary and the generated line are
    drawn.
  - A double plot gets its firm middle rule.
  - A range of 1,520 days keeps the newest 1,500 and says so.
- Painting: every shape is replayed once onto white paper at the scale asked, and no dash is left
  set.
- Report screen:
  - "Save chart as PNG" waits for the typed EXPORT.
  - It regenerates the report from the service and saves no HTML file.
  - It announces the saved file name. Where no image can be made, it says so.
- In the running desktop (disposable dev profile), the image was drawn from the real report of
  Aug 15 to Sep 27 (44 rows) and viewed in the window:
  - It came out as a 2560 × 2276 PNG of 371 KB.
  - The sleep bars drift later each day and wrap around the clinical day.
  - The dose marks, the dashed forecast band over the two days without data, and the legend all
    show.
  - The boundary text is legible at actual size.

  The download itself was not clicked, so that no file was written to the owner's Downloads.

## Several people to reach, each on their own hours — 2026-10-11

ADR-0056. Verified on Windows 11.

- `core/outlook`, four new tests:
  - no schedules means no reaching windows;
  - each day keeps its own hours;
  - several schedules each produce their windows, earliest first, each carrying its schedule's id;
  - a day listed twice is refused.

  The existing tests moved to the list form unchanged in what they assert.
- Desktop, thirteen Go tests:
  - The default list is one person on the working week.
  - Each person reaches the outlook with their own hours and comes back as their own row, in list
    order.
  - Someone switched off keeps their hours and has no row. An empty list means no rows.
  - Someone with no window in the three days keeps an empty row.
  - Ten invalid lists are refused, each with a message that says what is wrong: six people, no
    name, two people with one name, an unknown zone, a clock that is not a clock, a weekday that
    does not exist, a day listed twice, someone shown with no day, a malformed id, a shared id.
  - A save trims names, takes a missing zone as the owner's, orders days, and gives only a new
    person an id. A stale edit loses to what is stored.
  - The summary reads seven week shapes in week order, and a foreign zone is named.
  - The list survives a restart.
  - The old schedule carries over as one person, whether it was on or off, and the old file is
    removed. If the old file outlived the move, the list wins.
- The assistant snapshot names each window's person by place in the list (`contact_02` when the
  first person is off). A canary label never appears, and the snapshot still validates against the
  contract.
- Server: the model receives `"contact":"contact_01"`. A malformed ref drops the window. A window
  with no ref, from a desktop built before the list, is kept.
- Web: 19 adapter tests, 11 for the editor, and four new ones for Home's figure and its adapter.
  They cover parsing, the editing helpers, the day bars across midnight, adding up to five,
  removing, moving up, switching off, conflict and failure, one row per person, and an empty row.
- In the running desktop (disposable dev profile, synthetic data):
  - A synthetic v1 file (The clinic, Tuesday and Thursday 9 AM to 1 PM, New York) was carried over
    at start. `reaching.json` held it at revision 4, and the old file was gone.
  - A new person started on weekday hours. For My sister (Europe/Berlin), closing Monday to Friday
    and opening Saturday then Sunday copied Saturday's 6 to 10 PM to Sunday.
  - The clinic's Friday 10 PM to 2 AM read "next day". Its bar ended Friday, and a lighter carried
    bar opened Saturday.
  - Fifteen synthetic nights were added so that a forecast could be drawn. Home then drew a row for
    "The clinic" and one for "My sister". The clinic's row showed Tuesday 9 AM to 1 PM. The
    sister's Berlin evening showed as 2:42 PM (now) to 4:00 PM, New York time. Hovering her name
    read "My sister: you set Saturday and Sunday, 6:00 PM to 10:00 PM (Europe/Berlin time)."
  - With her hours moved to Thursday, beyond the three days, her row stayed, empty. The text
    alternative read "My sister is not available in the days shown."
  - Switched off, she left Home, her Thursday hours stayed stored, and her week dimmed in Settings.
  - A cleared name was refused with "Give each person a name, so Home can tell them apart."
  - Two layout defects were found there and fixed. The generic settings label rule stacked each
    checkbox over its day's name, and "next day" wrapped. At 600 px wide, the bars move under their
    days and nothing overflows.

**What this does not establish.** The assistant sees people only as `contact_01` and so on, so it
can say "the first person on your list" but not "the clinic". Five people is a limit of Home's
figure. The phone does not show reaching hours, as before.

## More to set up after the first forecast — 2026-10-11

- Desktop, three Go tests:
  - In a new profile, no step is done.
  - Each step is done by doing it: a night from Health Connect, saving the list of people, adding
    a calendar, and a login entry for this copy.
  - A login entry for another copy is not done.
  - Away from Windows the login step is not offered.
- Web, nine tests:
  - The adapter keeps each known step once, in the desktop's order, and treats an absent flag as
    not done.
  - It offers no steps outside the desktop or when the read fails.
  - Every step has a title, a sentence and a link.
  - The note counts the steps done and marks them. A done step drops its sentence and offers
    "Change".
  - The note goes once every step is done and shows nothing outside the desktop.
  - Closed, it stays closed after a remount.
- In the running desktop (disposable dev profile):
  - The note stood under the figure with "2 of 4 done". The saved list of people and the
    profile's calendar were marked done; the phone and Windows steps kept their explanation and
    link.
  - Closing it removed it from Home, and Settings › Display listed "More you can set up" under
    Home.
  - "Show again" brought it back.

## Times on the reader's clock — 2026-10-11

ADR-0057. Verified on Windows 11, whose regional format here writes "h:mm tt", the 12-hour clock.

- `core/civilfmt`:
  - It writes only a layout's time of day on the chosen clock and leaves the rest alone.
  - The zero clock is the twelve-hour one.
  - Hours and stored "HH:MM" times are written on either clock.
- Core's rhythm projection writes its labels on the caller's clock, and on the twelve-hour clock
  when given none.
- The guard test walks core and the desktop and passed with no direct twelve-hour layout left. A
  file added with one failed it.
- The Windows reader treats a capital H as the 24-hour clock and ignores quoted text. Ten patterns
  are tested, among them United States, United Kingdom, Korean and Canadian French.
- Desktop, five Go tests:
  - The clock follows the computer until one is chosen.
  - Labels move with it, here the reaching summary's "09:00 to 13:00".
  - A choice survives a restart.
  - An unknown clock is refused.
  - A stale edit loses.

  The settings file is owner-only like the others.
- Web:
  - The shared formatter writes ranges, times, axis hours and gutter labels on both clocks, with no
    day period to repeat on the 24-hour one.
  - The adapter, the remembered window clock and the Settings control are tested.
  - The rhythm chart's hover readout, which was 24-hour regardless, now follows the clock.
  - The UI lint failed on a probe file with `${hour} PM` and with "AM" in quotes, then passed on the
    real tree.
- The phone writes the review screen's snapshot time and "Last upload" on its own clock. A unit
  test covers both clocks.
- In the running desktop (disposable dev profile):
  - Settings › Display showed three choices, "3:40 PM" (As Windows does, selected), "3:40 PM" and
    "15:40".
  - Choosing 24-hour stored it and put it in use without a restart.
  - Home then read "before 22:40 tonight … between 03:05 and 06:55 tomorrow". The figure's text
    read "Sun 22:41 to 03:04 on Mon, Oct 12", and the reaching row "09:00 to 13:00; Friday, 22:00
    to 02:00 the next day". The diary read 17:00.
  - Rhythm's records read "Oct 10, 22:30". Plan read "Tomorrow 03:04 – 03:49" and "Finish by Oct
    2, 18:00".
  - The week board's gutter read 03:00 to 21:00, with bands spoken as "22:41 to 24:00".
  - Setting it back to "As Windows does" returned the 12-hour clock.
- A layout defect found on the same page and fixed: a rule from the old two-column settings
  layout put each settings row in a second grid column. On windows wider than 800 px, that
  squeezed the appearance presets into a 190 px strip. They now fill the section, three to a row.

## No stretch shorter than a minute — 2026-10-11

Seen in the running desktop: Home's figure listed "Likely awake, Sun 7:19 PM to 7:19 PM, lasting 0
minutes". The window asks for the outlook at a whole minute, but the forecast's boundaries carry
seconds, so a boundary twenty seconds after now left a twenty-second stretch.

The outlook now puts its boundaries on the minute before it classifies the stretches between them,
and clamps them to the horizon so the timeline still starts at now and ends at the horizon. A test
moves the first predicted sleep to twenty seconds after now. It failed with a 20-second first
segment, and now passes with no stretch under a minute and no gap. The other outlook tests, and
the desktop and server suites, pass unchanged.

## A share link can show the doses logged as skipped — 2026-10-11

ADR-0058, medication plan slice M-F.

- `core/medication`:
  - The correction fold moved here from the desktop's store, which now calls it.
  - Corrections apply in the order they were made, whatever order they arrive in, and the record
    itself is untouched.
  - A correction that would leave a dose invalid is refused.
  - The store's medication tests pass unchanged.
- The server reads doses through that fold. A skip corrected to taken reads as taken, and an
  exclusion stays with its dose. Server code may now read dose records but still not medication
  definitions.
- The recompute inputs take other records. A new dose changes the fingerprint, in any order, and
  cannot collide with a link key of the same text.
- The portal store:
  - The grant is stored and read back.
  - The column is added by one migration path, so an upgraded database matches a new one (the
    upgrade test).
  - A snapshot written before doses existed still reads.
  - A snapshot cannot carry doses to a link that does not share them.
- The visitor page and its JSON:
  - A link with the grant lists the doses logged as skipped in the last 72 hours, newest first, as
    "Today" and "Yesterday" in the zone they were logged in. A future dose and one older than 72
    hours are left out.
  - Each dose in the JSON carries only `at` and `zoneId`.
  - With none, the page says "None in the last three days" and the JSON holds an empty list.
  - Doses show while the forecast is refused.
  - An open page refreshes when a dose leaves it.
  - The notice says the page shows doses logged as skipped and is not medical advice.
  - A link without the grant has no section, no key and the original notice.
- The materializer, against a store seeded with canaries:
  - A medication's name and ID and a dose's note and ID never appear in any public response, its
    headers or the portal database file.
  - Of four doses (skipped, taken, skipped then corrected to taken, and skipped four days ago),
    only the first reaches the link, by time and zone.
  - A link without the grant gets nothing beside one that has it.
  - With no such link, the doses are not read at all.
- The desktop:
  - The Sharing form says what the grant reveals before it can be ticked, and sends the choice.
  - The link's summary names it.
  - A link that shows only skipped doses is accepted.
- In a browser against a local portal harness with synthetic data:
  - A link with both grants showed the waking windows and then "Doses logged as skipped" with
    Today and Yesterday at 7:52 PM, set as the same ruled list as the windows, with the note that
    an unlogged dose is not shown.
  - The footer's "It is not medical information" was then untrue for such a page. It now reads that
    the page shows, by its owner's choice, when they logged a dose as skipped, and is not medical
    advice.

## Years of rhythm from a Google export — 2026-10-12

ADR-0059. Go tests in `core/takeout`, `core/inference`, `core/storage/sqlite` and the desktop;
component and data tests in the window; then the running desktop with a disposable profile and a
synthetic export.

- The reader:
  - A Takeout .zip gives up each minute with activity, across products and folder names in any
    language, once per minute. Browser history beside it is skipped.
  - One My Activity file is read on its own.
  - Every title, link, place and channel in the test files is a canary, and none comes back.
  - An entry without a time, dated before 2000, or dated more than a day after reading counts as
    unusable.
  - An export made as web pages is refused with how to export JSON, as a .zip or as one page.
  - A file that is not My Activity is refused, and a list cut short is an error.
  - An entry past 1 MiB is not held whole, and the list reads as damaged.
  - A fuzz test feeds arbitrary bytes to the reader. About two million inputs gave no panic and
    only ordered, unique minutes.
- Suggested nights: a gap of three hours or more between moments of activity is a quiet interval
  with its own source kind, and becomes a candidate under ADR-0031's rules.
- The store:
  - A second export overlapping the first adds only the minutes not kept, and each import records
    what it read.
  - Many minutes go in across statements in one transaction.
  - Unsorted, repeated, future or unattributed minutes are refused, and keep nothing.
  - Removal leaves no minute, no import and no free page.
  - The upgrade test still finds an earlier database upgraded to the current schema.
- The desktop, with a synthetic export whose searches stop half an hour before each night and
  resume twenty minutes after it:
  - The preview keeps nothing, and the search text never reaches it.
  - Keeping finds 12 nights. The 6 recorded nights inside the export's span are matched, and "began
    30 minutes before your recorded sleep and ended 20 minutes after your recorded wake".
  - A spent preview cannot be kept again.
  - Keeping leaves the planning fingerprint unchanged.
  - Removal needs REMOVE and leaves nothing.
  - An HTML export says how to export JSON, and a closed dialog is no choice.
  - Nights are cut at midnight where the reader is, through the November clock change.
- The window:
  - Data Sources says what is read before a file is chosen.
  - The preview's counts and sentence come before "Keep these times".
  - The kept activity links to its nights, and removal goes through the REMOVE confirmation.
  - Outside the desktop app, the button is disabled and says why.
  - Rhythm › Sources shows nothing until activity is imported. Then it shows the figure, the
    agreement and the note that suggestions go nowhere else.
  - The figure's double plot, its date labels over weeks, months and years, and its span switch
    are tested as arithmetic.
- In the running desktop, with a disposable profile and a synthetic export of 40,169 entries over
  20 months:
  - The profile already held the synthetic recorded nights from earlier checks.
  - The Data Sources panel matched the sleep import above it.
  - After keeping, it read "38,799 minutes with activity, from Feb 10, 2025 to Oct 10, 2026".
  - Rhythm › Sources opened on the last twelve weeks as an actogram. The suggested nights slanted
    later each day, and from August 23 the recorded nights sat inside them.
  - "All 20 months" drew every day at 960px, and the drift read as slanting bands.
  - The agreement read "56 of 56 nights you recorded while this activity was kept had a suggestion
    beside them", with medians of 38 minutes before and 28 after.
  - Both read in the light and the dark theme.
  - Removing with REMOVE emptied it.
  - The export was put into the profile through the store, not through the native dialog.

## This computer between runs — 2026-10-12

ADR-0060. Go tests in `core/platform/activity`, `core/inference`, `core/storage/sqlite` and the
desktop; component and data tests in the window; then the running desktop with a disposable profile
and synthetic records.

- The reader:
  - The query names the six entries by provider and number after a given time.
  - A rendered entry gives up its time and record number. The computer's name, the account and
    the event data in the test entry are canaries and do not come back.
  - Any other provider, number or a damaged time is not read.
  - On Windows, the real System log answers the query in order with only those states, and a limit
    of one gives one. The test prints nothing it reads.
  - The same entry read twice is the same observation, kept with observed status and no unknown
    confidence.
- The inference:
  - A logged shutdown is quiet until the computer starts, but ZeitBoard quitting is not.
  - An inferred and a logged sleep of the same night are one stretch.
  - A wake of a few minutes with no sign of use leaves the night whole. One someone used ends it.
- The store: a record read twice is kept once, activity reads back in time order, and the span of
  what was read is counted per algorithm.
- The desktop, with a synthetic log:
  - The choice is refused while desktop activity is off.
  - Without the choice, the log is not read.
  - With it, the first read goes back as far as the log does, and the next asks from an hour
    before the newest entry kept and keeps only what is new.
  - With desktop activity off, the choice stays but nothing is read.
  - A failed read says so and keeps the choice.
  - Erasing activity erases what was read and turns the reading off.
  - Ten logged nights suggested ten. Three recorded nights inside them all matched, with "began 30
    minutes before your recorded sleep and ended 20 minutes after your recorded wake".
- The window:
  - Settings › This computer says what the choice reads before it is made, and waits for desktop
    activity to be on.
  - After reading, it shows how many times were read and from when.
  - Rhythm › Sources switches between Google activity and this computer, each with its own words
    and link. It says when this computer has not suggested a night yet.
- In the running desktop, with desktop activity off and synthetic records:
  - The profile held synthetic recorded nights, 322 synthetic power entries over 138 nights, a
    shutdown every ninth night and a timer wake every sixth, and the synthetic Google export
    again.
  - Rhythm › Sources read "Nights your activity suggests" with both sources.
  - "This computer" drew 138 nights over 142 days, the recorded nights inside them, and "57 of 57".
  - The timer wakes split no night.
  - Settings › This computer showed the new card beside the consent card: "Reading: Off", "322
    times, from May 23, 2026", and "Turn on desktop activity first."
  - Nothing from this computer's real log was put into the profile.

## ZeitBoard packaged for Claude — 2026-10-12

ADR-0061. Go tests in `core/agentskill` and the desktop; component tests in the window.

- The skill:
  - Its frontmatter keeps to what Claude accepts. The name is lowercase, at most 64 characters,
    and avoids the reserved words. The description has no tags and stays under 1,024 characters.
  - The body stays well under the length a skill's instructions should take.
  - It quotes `agentpolicy.MedicalRefusal` word for word.
  - It explains every registered action and names no approval or apply tool.
- The packages:
  - The extension holds the installed connector byte for byte, the app's icon, and a manifest.
    - The manifest has every field MCP Bundle 0.3 requires.
    - Its version is the connector's, which is the product's.
    - It is a binary server whose entry point is in the bundle, with a command beside it.
    - It asks for no settings.
    - Its tools are exactly the endpoint's, each described, with none that approves or applies.
  - Without the connector installed beside ZeitBoard, no extension is written, and the message
    says to reinstall.
  - The skill is one folder holding `SKILL.md` exactly as ZeitBoard keeps it.
  - A closed dialog saves nothing.
  - The skill names exactly the tools the connector serves.
- The window:
  - The card says where the data goes before either file is saved.
  - Each save says what to do with the file.
  - A closed dialog says nothing, and a failure says why.
  - Outside the desktop app, the buttons are disabled with the reason.

## Calendars by their private address — 2026-10-12

ADR-0062. Go tests in `core/storage/sqlite` and the desktop; component tests in the window.

- The store:
  - A subscribed calendar keeps its address beside its copy, and the source's endpoint stays empty
    as a file's does.
  - A refresh replaces the copy, and clears the failure.
  - A failure keeps the copy and records when and why.
  - Removing the calendar erases the address.
  - Plain HTTP, credentials, fragments, relative addresses and CalDAV sources are refused, and
    nothing is recorded for a calendar nobody subscribed to.
  - The upgrade test still finds an earlier database upgraded to the current schema.
- The desktop, against a local server holding a synthetic calendar at an address with a canary
  secret:
  - A preview keeps nothing, and subscribing keeps the calendar under its name.
  - The source names its host, with when it was read.
  - The hourly pass picks up an added event.
  - A 503 keeps the three events and says "answered HTTP 503" on the row.
  - Removing it erases the address, and the next pass fetches nothing.
  - The canary appears in no calendar the window reads, and in no error.
  - `webcal://` is read as HTTPS. Plain HTTP and credentials are refused.
  - A redirect may change host on HTTPS, but not drop to HTTP.
- The window:
  - The Private address tab says what is kept and why before anything is fetched, and needs a
    preview before Subscribe.
  - A subscribed row shows "Subscribed", its host and when it was read, and a failure as a caution
    with the copy kept.
  - Its Refresh fetches at once rather than opening the form.
- In the running desktop, against a loopback server holding a synthetic calendar:
  - The Private address tab previewed two events.
  - Subscribing added "Synthetic work · Subscribed", read from 127.0.0.1 at 5:20 AM and every
    hour.
  - The address's private path appeared nowhere the window reads.
  - With the server stopped, Refresh said "127.0.0.1 could not be reached. The copy read 5:20 AM is
    kept."
  - Removing it with REMOVE took it off the list.

## The local files encrypted by Windows — 2026-10-12

ADR-0063. Go tests in the desktop and `platform/efs`; component and data tests in the window.

- The decision logic, with a stand-in for Windows:
  - Without a saved choice nothing is touched, even a file already encrypted.
  - Chosen, the folder is encrypted before its four files, and a second start does nothing.
  - Turned off, the files are decrypted before the folder.
  - A file in use is reported as "1 of ZeitBoard's 5 files could not be encrypted", and stays
    pending.
  - Where Windows cannot encrypt, the choice is refused, and a choice saved elsewhere says why it
    was not carried out.
  - From Settings, the folder is marked at once and the readout says the rest is pending. It says
    "encrypted by Windows" only after every file is, and then marks the database.
  - Opening the store with no saved choice reports nothing.
- On Windows:
  - Asking whether a file can be encrypted runs here and changes nothing.
  - The round trip runs in CI (`ZEITBOARD_TEST_EFS`, desktop job only), never here, because it makes
    a key in the account running it. A folder and a file are encrypted, a file made later in the
    folder is encrypted, this account still reads the contents, and both are decrypted again.
- The window:
  - The panel says what could lose the files before "Encrypt with Windows".
  - After choosing, it says when it happens.
  - It names each encrypted file and says when all are encrypted.
  - Where Windows cannot encrypt, it points to device encryption or BitLocker instead.
  - Encryption fields default to none, and an impossible count reads as none.

## Google and Microsoft calendars through the owner's registration — 2026-10-12

ADR-0064. Go tests in `core/calendar`, `core/storage/sqlite`, `internal/calendaraccounts` and the
desktop; data and component tests in the window. Every provider is a local stand-in; nothing
reaches Google or Microsoft.

- The provider package:
  - PKCE's challenge matches RFC 7636's own example.
  - Against a stand-in Google, sign-in asks for offline access and read-only scope, the code
    trades for tokens with the client secret, a refresh keeps the refresh token Google did not
    rotate, and calendars and events are read across pages.
  - All-day events are dated in the calendar's zone, also on a page that leaves the zone out.
    Cancelled events are left out, and free time does not block.
  - Against a stand-in Microsoft, times come in UTC, a rotated refresh token is returned, and a
    next page on another host is refused.
  - A refused code says why without its body; a refused refresh reads as an ended sign-in.
  - Revoking reports what the provider answered, and nothing is revoked without an address.
  - The loopback receiver gives Google `127.0.0.1` and Microsoft `localhost` at the same port. It
    answers a wrong state and keeps waiting, takes the right one, and ends on a refusal or a cancel.
- The store:
  - An account keeps its calendars. A failed refresh keeps the copy, and a rotated token replaces
    the old one.
  - An ended sign-in is recorded, and signing in again clears it.
  - Removing one calendar leaves the account. Removing the account takes its calendars, and the
    token is gone from the database file and its write-ahead log.
  - A calendar for no account, a CalDAV source, a missing provider ID and malformed accounts are
    refused.
- The core: an account's events are kept like a file's, with stable IDs, "Busy" for untitled
  events, repeats and events outside the span left out, the event's own zone kept, and a long
  calendar name shortened.
- The desktop, against a synthetic provider and a scripted browser:
  - Google: signing in lists the main calendar first. A preview keeps nothing, bringing it in
    shows it under its name with the account, and the hourly pass picks up an added event.
  - Microsoft: the account is named by its default calendar's owner, not a shared calendar's.
    The rotated refresh token is the one kept.
  - When the grant is withdrawn, the hourly pass keeps the event and says the sign-in ended. The
    account offers signing in again, which restores it with the kept registration.
  - Removal needs REMOVE, erases the account and its calendars, and revokes Google's grant with
    the current token. Microsoft's confirmation says where to withdraw it.
  - A second sign-in is refused while one waits, a cancelled one says so, and a refusal in the
    browser gives the provider's reason. A bad provider, a missing client ID or a missing Google
    secret is refused.
  - No credential appears in anything returned to the window. The race detector passes.
- The window:
  - Signing in needs a client ID, and for Google the secret. The secret is cleared once signed
    in, and signing in to another account then waits behind a button.
  - Each calendar is previewed before "Bring in", then reads "Brought in · read every hour".
  - Microsoft needs no secret, and its steps give the `http://localhost` redirect.
  - While the browser is open the form waits and can cancel. A cancelled sign-in keeps what was
    typed.
  - An ended sign-in shows its reason with "Sign in again", and removing an account asks for
    REMOVE and says what became of its access.
  - A calendar from an account names the account, says how its last reading went, and refreshes
    at once from its row.
- Seen in the browser pane, with the real components and synthetic accounts on a stand-in bridge:
  - Accounts read "Google account · Signed in Oct 9, 2026 · 1 calendar brought in".
  - An ended sign-in's reason wraps in full beside "Sign in again".
  - The calendars open under their account, with the preview right below them.
  - The waiting form greys everything else.
  - The running desktop's own window could not be driven: the browser pane blocks Wails'
    `ipc.js`, and the shared desktop takes no input.

## Accepted times written to Google and Microsoft calendars — 2026-10-12

ADR-0065. Go tests in `internal/calendaraccounts`, `core/storage/sqlite` and the desktop;
component and data tests in the window. Every provider is a local stand-in.

- The provider package, against synthetic Google and Microsoft calendars:
  - Google takes events only on a calendar the owner owns. An accepted time is written under
    its derived ID with its zone and transparency.
  - A retried create finds the first rather than posting again.
  - An event already at that ID without this time's mark is a conflict.
  - Read back, the event carries ZeitBoard's UID.
  - A changed event is not removed. A removal under another time's name is refused, and an
    event already gone counts as removed.
  - Microsoft takes events only on a calendar the owner can edit. An accepted time carries
    ZeitBoard's UID as transaction ID, in UTC, with immutable IDs.
  - A retried create finds the first by transaction ID. A changed change key leaves the event,
    and another time's event is refused.
  - Writing asks Google for `calendar.events.owned`. A granted scope is read as writing only
    when it allows adding events.
- The store: an account calendar takes the write target with no sign-in of its own, names its
  account and calendar, and goes, with its queued writes, when the account is removed. Anything
  else is refused.
- The desktop, with a synthetic provider and a scripted browser:
  - Google: turning writing on asks for `calendar.events.owned` and nothing broader. The status
    names Google and no username. Three accepted times are written with their marks.
  - Refreshing recognises all three as ZeitBoard's own. Undo removes one.
  - A changed event waits as a conflict until "Remove it anyway".
  - Removing the account stops writing and leaves what was written.
  - Microsoft: after the hour passes, the refresh must ask for writing again. An accepted time
    that landed with its answer lost is not written twice. An ended sign-in leaves the removal
    waiting with "has ended" and a retry time.
  - An unticked permission, a sign-in to another account (not kept), a shared calendar and a
    missing calendar each turn nothing on, saying why.
  - The race detector passes.
- The window:
  - An account calendar offers "Write accepted times here" with no sign-in to type. The offer
    says Google asks, in the browser, only to add events to calendars the owner owns.
  - "Allow writing" waits and can cancel. Allowed, it shows the status.
  - Stopping says the account stays signed in for reading.
  - Removing an account that is written to says writing stops.
- Seen in the browser pane, with the real components on a stand-in bridge: the offer, the waiting
  line, the status with a conflict and its two choices, and the stop wording.

## Calendar accounts after review — 2026-10-15

The fixes to the code review of ADR-0064's change. Go tests in `core/calendar`,
`internal/calendaraccounts` and the desktop; a component test in the window.

- Core: an all-day event given as dates at midnight UTC is kept from midnight to midnight in
  America/New_York, the calendar's zone, whatever zone the provider named.
- The provider package:
  - Google's all-day dates come as dates. Microsoft's events name no zone.
  - Graph's all-day midnight, stated in UTC, in New York or in Berlin, is read as the same date.
  - ZeitBoard's mark, or its UID as iCalUID, iCalUId or transaction ID, names an event by that UID.
    Google's own UIDs do not.
  - A 401 is told from a 404, and an answer names its host alone.
  - A request on a cancelled context reports the cancellation.
  - What a grant lets ZeitBoard read is read for both providers.
- The desktop:
  - With one of two Microsoft calendars deleted at the provider, an hourly pass refreshes once. The
    other calendar is read, the deleted one's row says "answered HTTP 404", and the account stays
    signed in.
  - After a rotation, a copy of the account read before it refreshes without being refused.
  - A Google sign-in that leaves reading unticked keeps nothing and says why.
  - An owner address too long to keep names the account "Google account". The main calendar's
    owner names a Microsoft account.
  - Cancelled, out of time, unreachable and refused sign-ins are each worded as such.
- The window:
  - A failure that finds the sign-in ended reads the accounts again, and the row offers "Sign in
    again".
  - Signing in again waits on that row, with the form for a new account closed and disabled.
    Cancelling says so and reads the accounts again.

## Writing to accounts after review — 2026-10-15

The fixes to the code review of ADR-0065's change. Go tests in `internal/calendaraccounts` and the
desktop (also under `-race`); component and data tests in the window. The stand-ins now behave as
the providers do: Google keeps a removed event as cancelled under its ID and answers 410 for it,
and Graph drops a create that repeats a transaction ID.

- The provider package:
  - A Google create's body asks for no reminders.
  - A time accepted a minute later is written under a new ID and shown. Accepted again under the
    removed event's own ID, the event is put back with a new version, not taken for written.
  - "Remove it anyway" refuses an event under another time's mark and removes this time's own.
  - A first Microsoft create reads no calendar view, and its body carries the transaction ID with
    the acceptance and no reminder. A retry reads the view and finds the first, with one post.
  - A time accepted again after an undo is a new post.
  - With the view paged one event at a time, a retry finds its earlier attempt on a later page.
- The desktop:
  - Undone and accepted again with the app's clock standing still, an accepted time is in the
    Google calendar again, with no problems.
  - A pass cancelled while the account's access is refreshed leaves every due write at no attempts
    and no detail.
  - With writing on, the source says the account lets ZeitBoard add events.
  - A read-only sign-in from the form, to the account written to, is refused, and the kept sign-in
    still writes.
  - With writing stopped, signing in again does not ask to add events.
  - "e.g." starts a sentence with a capital; host names and IP addresses keep their spelling.
  - The Microsoft write test pre-writes its landed event with the acceptance's transaction ID, and
    no second event is written.
- The window: an account that already allows writing says so, turns writing on with "Checking
  that ZeitBoard can add events to Owner…" and no Cancel, then shows the status.

## Writing to accounts after a second review — 2026-10-15

The fixes to the second review of ADR-0065's change. Go tests in the store,
`internal/calendaraccounts` and the desktop; component and data tests in the window. The Graph
stand-in can stop dropping a repeated transaction ID. The third review below replaced this
round's tests of putting a Google event back, and of Cancel in the window.

- The store:
  - A time accepted again while its earlier acceptance is being removed is queued to be written
    once the removal is done.
  - Undone again before the removal settles, nothing more is queued. A time the owner left out of
    the calendar is not queued again.
  - Run with the trigger switched off, the desktop's test of the same thing fails: the time
    accepted again is never written.
- The provider package:
  - A time with no approval is not written.
  - A Google event is written under an ID from its time and approval, and a retry with the same
    approval finds it, with one post.
  - A removal sent to another time's event, at that event's own version, leaves it.
  - Accepted again under a new approval, a Google time is a new event the owner sees.
  - A first Microsoft create reads the calendar view once. With Graph no longer dropping repeats,
    a second create finds the first and posts nothing.
  - With the view paged one event at a time, a create finds its earlier attempt on a later page.
- The desktop:
  - An accepted time undone and accepted again is written under a new name. Undone and accepted
    again before the writer runs, one pass removes the old event and writes the new one, three
    events written in all and one shown.
  - A pass that quits while the account's access is refreshed reaches the refresh, writes nothing,
    and leaves every due write waiting with no attempts and no detail.
  - Refused a sign-in that would take adding events away, the form is told to use “Sign in again”,
    and “Sign in again” is told to allow adding events when Google asks. The kept sign-in still
    writes both times.
  - Stopping writing returns a status that is off.

## Writing to accounts after a third review — 2026-10-16

The fixes to the third review of ADR-0065's change. Go tests in the store,
`internal/calendaraccounts` and the desktop; component tests in the window. The Google stand-in
can store a create and answer as though it failed, as a lost answer would. It can also hold the
check that a calendar takes events until the app gives up on it.

- The store:
  - Keeping a changed event for a time accepted again leaves the time written, at the event's
    address and the version ZeitBoard wrote.
  - A create that lands for an acceptance no longer in force turns the write waiting for the new
    acceptance into the removal of what landed, at its address and version. Once that is removed,
    the new acceptance is queued afresh.
- The provider package:
  - ZeitBoard's own Google event, written in an earlier time of writing and removed, is put back
    with a new version, marked with this time. Removed by the owner after this time wrote it, a
    retry keeps it removed, takes it as written, and undoing it later is no failure.
  - A Google create's body carries the time of writing.
  - In a time holding more events than ZeitBoard reads, a Microsoft create goes ahead after the
    pages it reads, and Graph's check of the transaction ID keeps it from writing twice.
- The desktop:
  - Turning writing on, cancelled while ZeitBoard checks the calendar with no browser asked, says
    "Turning writing on was cancelled." and leaves writing off. A sign-in meanwhile is refused as
    one already under way. Afterwards, writing turns on.
  - With every create's answer lost and the owner removing one event, a retry keeps that removal
    and counts all three times as written. Writing stopped, the owner clearing the calendar, and
    writing turned on again a minute later, all three are put back with no second post, though
    the first attempt to put them back is refused. With one name for every time of writing, this
    test fails.
  - A time no approval records waits for the owner as a conflict.
- The window: turning writing on for an account's calendar offers Cancel at once, and cancelling
  shows "Turning writing on was cancelled."

The fifth review's fixes: in the store, a conflict and a failure recorded for the create of an
acceptance undone meanwhile leave the write waiting for the new acceptance as it was, with no
attempt and no detail. The window's test reads "Turning writing on. If your browser asks, allow
ZeitBoard to add events." with Cancel.

The sixth review's fixes, in the store: what a pass carried for a time of writing since replaced,
by turning writing on again, is neither written, refused nor delayed. That pass finds no more to
carry, and it reads writing as no longer on, while the new time of writing reads as on. A create
that met a conflict goes with its time's undo, and the time accepted again is queued afresh.

The fourth review's fixes are covered by the same tests: the time of writing by the tests of
putting an event back above, and keeping a changed event by the store's test of it, now in one
transaction. A cancel that lands just after a refresh, and a wait for the browser that runs out,
are not timed in tests. Each is one statement: what a refresh answers is kept with a context no
cancel reaches, and the five minutes apply to the wait for the browser alone.

## The server's credentials helpers have tests of their own — 2026-10-15

`apps/server/internal/auth` was covered only through the API's tests. Its own tests, with
synthetic values only, now check:

- A device ID is `device_` and 24 hex digits, and 64 drawn in a row are all different.
- A device token is 43 URL-safe characters that decode to 32 bytes, and 64 are all different.
- A token is kept as its SHA-256: the same token gives the same hash, another a different one.
- Only `Bearer` and a token give a token. Surrounding spaces are dropped, and a token of only
  spaces, another scheme, a bare token or a leading space give none.
- The enrollment secret matches only itself. One differing in case, longer or shorter does not,
  and an empty secret matches nothing, even another empty one.

Statement coverage of the package is 88.9%; what remains is the system's random source failing.

## An undone time's unconfirmed create is looked for — 2026-10-16

Go tests in the store, `internal/calendaraccounts` and the desktop. The CalDAV and Microsoft
stand-ins can store a create and answer as though it failed, as the Google one already could.

- The store:
  - A time undone before its create was confirmed leaves a removal with no address. It records
    what to look for, with the time the event was written for, and is gone once done, taking that
    record with it.
  - A create that lands for an acceptance undone meanwhile gives that removal its address and
    version. A conflict or failure for it changes nothing.
  - What is found waits for the owner as a conflict, at the address and version found. Removing it
    anyway queues its removal there, whatever its version.
- The provider package, for Google and Microsoft: with nothing written, the lookup finds nothing.
  With the create landed, it finds the event, at its address and version, and changes nothing.
  Under the name, another's Google event is not found. In a Microsoft time with more events than
  ZeitBoard reads, the lookup reads every page it may, then gives up.
- The desktop, for CalDAV, Google and Microsoft: an accepted time whose create landed with its
  answer lost, undone before a retry, waits for the owner as a removal. The problem says
  ZeitBoard may have added it and cannot tell whether it changed. Removed anyway, it leaves the
  calendar, with no problems left. With the trigger switched off, these tests fail.

## A setup-guide test that passed by luck — 2026-10-16

The setup guide's "closes for good" clicked the note's × as soon as it found it, then checked at
once that the note was gone. React can show the note a moment before it subscribes to being
closed, so the check failed on a CI run that changed nothing it tested. The test now waits for the
note to go. Eight runs of the file in a row pass, and the full window suite passes.

## Encryption named for each system — 2026-10-18

The owner kept Windows' file encryption and asked that ZeitBoard keep working elsewhere. Go tests
in the desktop and component tests in the window:

- Windows, macOS and Linux are named windows, macos and linux. A refusal to encrypt names Windows
  only on Windows, and the status of the files says which system they are on.
- Without file encryption on Windows, Settings still points to BitLocker and device encryption.
  On a Mac it points to FileVault, in System Settings › Privacy & Security. On Linux it points to
  encrypting the whole disk. On neither does it speak of Windows or offer to encrypt with it.
- The desktop module vets clean for Linux and macOS as well as Windows.

## Day labels kept inside Home's figure — 2026-10-18

Seen in the running desktop: the label of Fig. 1's last day, which began two and a half hours
before the strip's end, ran past the window's edge, and Home scrolled sideways. A day beginning
just after now would have run its label into "Now" the same way.

Each label now has its own stretch of the axis: "Now" what is left of today, and each day its hours
to the next tick or the strip's end. A label its stretch cannot hold is left off whole, and the
tick still marks its day. A component test checks that each stretch ends where the next begins,
and the last at the strip's end. In the running window, Home is no wider than the window, the last
day's label is left off and the others stay where they were. With the first day moved to just
after now, "Now" gives way and the day's label hangs from its tick.

## Week's time of now — 2026-10-18

Seen in the running desktop: at 2:43 the time of now in Plan › Week sat over "3 AM", which showed
half of itself from behind it. The time of now was also written on the twelve-hour clock whatever
the window's clock: "3:43" among "15:00" and "18:00".

An hour within half the two labels' height of now, 17 pixels, is now left off, and the time of now
is written on the window's clock. Component tests for the board check both, and fail without the
change. In the running window at 2:45, the gutter shows "2:45" with no "3 AM" behind it. On the
24-hour clock it shows "03:00" in place of the hour, and the clock was then set back.

## Rhythm's actogram as a true double plot — 2026-10-18

Seen in the running desktop: each row of Rhythm's actogram was a sleep, and its right half the
same sleep moved a day on, while the time probe, as ui-refactor-plan.md §7 requires, called that
half the next day. With the forecast shown, the observed rows ran newest first and the forecast
rows oldest first under them, so the now line sat between the oldest night and tomorrow.

The actogram now has a row for each civil day, holding the 48 hours from its midnight. A sleep is
drawn whole, named and focusable on the row of the day it began, and faded where the rows either
side repeat it. Rows still run newest first, and the days to come sit above today, under no line
but the now line. A day with nothing in its 48 hours has no row, and a dashed rule marks the jump.
Context markers follow the same rule. The probe says "predicted" only for a time after now.

Tests of the layout check the next day on the right, the end of last night on today's row, the
days to come above today with the now line between, the days left out with the rule, and markers
on their day and the day before. The probe tests cover the following day, the newest-first order
and "predicted" after now. In the running window, with 22 synthetic nights and the forecast shown,
Oct 24 is at the top, the now line is between Oct 19 and today, and the drift runs as one slant
through both.

## Settings say what each system offers — 2026-10-18

Seen in the running desktop:

- **Login startup.** Settings › This computer spoke of Windows on every system: "Starting with
  Windows", and "check Windows Settings → Apps → Startup". Where ZeitBoard cannot register itself,
  it offered a switch and a save that could never work. Now the intro says "Starting at sign-in".
  Where startup is unavailable, the card says what can start ZeitBoard instead, with no switch.
  On a Mac that is Login Items in System Settings, elsewhere the desktop's startup applications,
  and for a data profile of its own the existing reason. A Go test checks each system's words, and
  a component test the card. The desktop vets clean for macOS and Linux.
- **What the estimator sees.** Rhythm › Sources said "All entries feed the estimate" when none was
  excluded. The estimate reads only the 21 latest main sleeps, so it now says "None excluded from
  the estimate".
- **The clock.** Settings › Display offered "As Windows does" on every system, though only
  Windows has a regional format the desktop reads. Elsewhere that choice is the twelve-hour clock
  ZeitBoard has always written, and is now named "ZeitBoard's default". The desktop sends its
  system with the clock setting; a Go test checks it, and component tests check the wording for
  macOS and Linux. A stored clock that cannot be read no longer says "Windows' own is in use"
  away from Windows, where it is ZeitBoard's default.
- **Medication reminders.** The opt-in read "Show this label through Windows". It now reads "as a
  desktop notification". Where notifications cannot be shown, the medication screen's reminder line
  says so: once a reminder is on, and since 2026-10-23 before any is.
- **The tray.** Where there is no tray, "While ZeitBoard is running" said both that closing the
  window hides it in the tray and that closing it quits. Now it says only the second.

## Data Sources says what is true — 2026-10-18

Found reading Data Sources while checking other systems:

- **Calendars in this computer's zone.** The screen read calendars in New York's zone whatever
  the computer's was, and handed that zone on to every calendar added there. The desktop places an
  added file's floating times in it, so away from New York they landed hours out. The screen now
  uses this computer's zone, as Home and Plan always have.
- **Desktop activity.** The row read "Not connected · Off" whatever Settings said. It now says
  what Settings › This computer says: off until turned on there, running with how many records
  (and whether sleep and wake are read from Windows), stopped with the reason, or unavailable on
  a system that cannot record it. Until the status is read, the row is left out, as the sync row
  is.
- **Activity away from Windows.** Only Windows records desktop activity, yet elsewhere the card
  offered a time zone and an Enable button that could never work, and promised reading sleep and
  wake from Windows. It now says ZeitBoard cannot record desktop activity on this system, and
  mentions Windows' log only where it can be read.

Component tests cover each, and the screen's run as a computer in London. All four new tests fail
without the change.

## What the review of Data Sources and Settings found — 2026-10-23

An automated review of PR #97 had its bug-finding reviewers stopped by usage limits, then resumed.
Three of the five reported. PR #98 fixes every finding they made:

- **A row that went stale.** The desktop activity row was read once per visit, so it could say
  "Running" after collection had stopped. Hiding the window keeps the screen mounted. It is now
  read again on focus, on showing and each minute, like the other statements about the present.
- **A retry that could never work.** Collection left on where it cannot run, as in a data folder
  brought from Windows, read "Stopped… Retry in Settings", and Settings offered Retry, which the
  desktop always refuses there. It is now "Unavailable" on both screens, and only turning it off
  is offered.
- **Promises a system cannot keep.** The activity intro said "Off unless you turn it on" where it
  cannot be turned on. "When it runs" promised a tray Quit where there may be no tray. And
  "While ZeitBoard is running" spoke of the tray before it was known whether there was one. Each
  now holds on every system. Without a tray, the card says that quitting stops what was turned on.
- **Counts and claims about Windows' log.** The row called every record a poll of when the computer
  was active, idle or locked, though the count includes what was read from Windows' log. It also
  said that log was read while reading it failed. The count is now simply records kept, said in
  every state as Settings says it, and the log is mentioned as read only when it was.
- **Advice twice.** A stopped collector's reason already says to retry, and the row no longer
  repeats it.
- **A stand-in clock.** When the desktop did not answer, Settings › Display showed the browser's
  clock as "As Windows does" on any system. It now says the setting could not be read.
- **Reminders.** Before any reminder was on, the medication screen did not say that notifications
  cannot be shown here. Its reminder line now says so, and keeps the "disabled" status the window
  requires while none is on.
- **The date twice.** Found in the same sweep of the accessibility tree: each actogram band was
  named "Sleep interval: Oct 17, Oct 17, 5:27 PM…", the day said before a start that carries it.

Eight component tests and a Go test cover these. The eight fail against the code before the fix.

The reviewers of cross-file effects and of language pitfalls, stopped again by usage limits, then
reported as well. PR #98 fixes what they found:

- **A zone no formatter accepts.** Where ICU cannot name the host's zone, the window's Intl
  reports "Etc/Unknown". Data Sources, Home and Plan then failed to open, because formatting a date
  in it throws. The computer's zone is now UTC in that case, as the desktop's own is.
- **A failed read.** Once the desktop activity row had been read, a later read that failed left the
  last answer standing. It now says its status could not be read.
- **One zone for a calendar.** A calendar added from Data Sources was placed in the window's zone,
  but each refresh is placed in the desktop's, and the two can differ. All-day events could then
  move hours on the first refresh. The window now sends no zone, so the desktop places floating
  times in the zone its refreshes use.
- **The browser's clock.** Outside the desktop, the clock the browser preview offered as "As
  Windows does" is now "As this browser does".

Each has a test that fails against the code before the fix.

The review's last four findings are fixed by the change after:

- **A removed calendar brought back.** Data Sources reads its calendars again whenever one is
  added or removed. Two reads in flight could answer out of order, and the older, landing last,
  brought back a calendar removed in between. Only the newest read now lands, and none lands once
  the screen is left. Its test fails against the code before the fix.
- **Reading Windows' log.** Every read of desktop activity's status spans what was read from
  Windows' log, and Data Sources reads it each minute. Finding those records meant parsing the
  evidence of every observation the desktop had kept. An index on the algorithm now answers alone.
  A test reads SQLite's query plan, and fails without the index. Building the index parses every
  evidence already kept, and one SQLite cannot parse would keep the whole database from opening
  were that failure fatal. No build writes such evidence, but a damaged file could hold it, so the
  build is not fatal: only a span that meets it fails. Tests open a database kept before the index,
  and one holding damaged evidence, which fails against a fatal build.
- **A start with no test.** Nothing tested the desktop's start when the stored clock cannot be
  read. A test now saves the 24-hour clock, damages every copy of the file and starts again. The
  system's clock is in use, and Settings says the stored one could not be read.
- **The plan against itself.** The completion plan's record of the running app said Data Sources
  had defects, then a line later that it had none. It filed the clock and the reminder wording
  under Settings › This computer. Each is now under its own screen.

## Every screen's names, headings and landmarks — 2026-10-23

The running window was swept in the built-in browser pane, which draws the same Chromium
accessibility tree WebView2 gives a screen reader. Sixteen screens were swept, from Home to every
settings tab. Each has one `h1`, one `main` and the two navigation landmarks, and no heading level
is skipped. No focusable control lacks an accessible name, no image lacks alternative text, and no
drawing is left unlabeled. The browser's own tree confirmed the names on the two busiest screens,
Plan › Week and Rhythm.

## Narrator through the running window — 2026-10-23

The owner chose the pass on 2026-10-18 and allowed control of the window and Narrator on 2026-10-23.
Narrator ran over the development window, on a throwaway data folder of synthetic nights. The
window was driven by keyboard alone: Tab, Shift+Tab, arrow keys, and Enter only on links the log
had confirmed. A UI Automation listener logged every focus change inside that window and nowhere
else: the name, role and state Narrator reads. Screenshots show Narrator's focus box on each stop.
Narrator was then turned off.

- **Settings › Display.** The appearance presets and the clock are each one stop, a radio group
  that says which is chosen. The two switches say whether they are on.
- **Home.** Following a link puts focus on the new screen's `main`, so the screen is announced. The
  order follows the page:
  - "How this is worked out";
  - "I am going to sleep" and "I woke up";
  - "Full rhythm" and "Log sleep";
  - the setup links;
  - each note's close button, which says Settings lists hidden notes;
  - "Accept" and "Decline" for each suggestion, named with its task.
- **Rhythm.** The tab list is one stop and says which tab is chosen. "Show forecast" says it is off.
  Each actogram band is a graphic, named in full: "Sleep interval: Oct 17, 5:27 PM to Oct 18, 1:27
  AM, 8 hr 0 min, Imported sleep". Shift+Tab retraces the same path.
- **Log › Sleep.** Recording a night, the core task, is reachable and named. "Add a past night" is
  a disclosure that says it is collapsed. Each night's Edit, Exclude and Delete carry the night in
  their names, as in "Exclude Sat, Oct 17, 5:27 PM – 1:27 AM from estimates".
- **The assistant** is a toggle button that says whether it is open.

Two things to know:

- Narrator's scan mode keeps the arrow keys in web content, so they do not move between tabs while
  it is on. Tab reaches the chosen tab, and the arrows work there with scan mode off.
- Tab and button names drawn in capitals by CSS reach Narrator in capitals ("ACTOGRAM"). The
  browser's own tree keeps their written case.

What Narrator spoke was not recorded as text. The log holds what UI Automation gave it, which is
what it reads.

## One way to read from the desktop — 2026-10-23

The calendar race the review found had a kind, and a search for it found four more. Each was a
loader of its own that read again on events and guarded only against leaving the screen, so two
reads in flight could land out of order:

- Home's diary and doses, where an older read landing last could drop a dose just logged there;
- Plan › Week's nights, doses and the estimate's age;
- the status of writing accepted times to a calendar;
- Data Sources' calendars, which PR #99 had fixed with a counter of their own.

Each now reads through `useLoaded`, the hook views share for reading from the desktop. It runs one
read at a time and keeps only the newest answer, and a value a change returned outlasts a read that
started before it. Its own tests cover each of these. Every other loader that reads again on events
was checked, and each coalesces its reads or numbers them. Moving the views found two more things:

- **Lists claimed before they were read.** Data Sources said "No calendars yet" while still
  reading them, and both of its lists went on saying there were none when the read failed. Home's
  diary said "Nothing is fixed in the next three days" and its doses "No medications listed" in the
  same two cases, beside a column that already said "Checking…". Log › Context said the desktop
  service was unavailable until its first read answered. Plan's decision history said "No decisions
  yet", under a count of 0, before every source had answered. Each now says nothing, or that it is
  checking, until it has read, and says when it could not read.
- **Views that went stale with time.** Home's diary starts today and runs 72 hours ahead, but was
  read only when a record or a calendar changed, so after midnight it missed the last day of its
  span. Plan › Week's note that the estimate is old was read only when sleep was recorded. Both are
  now read again as time passes, as the rest of Home is.

The race test now shows that the outdated answer is never drawn, and it fails against the code
before PR #99. The tests of lists not yet read, and of reads that failed, fail against the code
before the change: two for Data Sources, two for Home's columns, one for Context and one for the
decision history. A new Week test steps to the next days and finds their nights read.

## The phone's accessibility tree — 2026-10-23

TalkBack is not on the test emulator, and installing it is a download. What TalkBack reads is the
accessibility tree, so a new instrumented test, `ScreenAccessibilityTest`, walks that tree on each
of the companion's five destinations. It opens each with the click TalkBack's double tap sends and
reads it a page at a time, as TalkBack scrolls, since what is scrolled out of view is not in the
tree. The sweep found:

- **No headings.** Not one heading was marked anywhere in the companion, so TalkBack could not move
  from section to section as a screen reader does through the desktop's. Each screen's title and
  section titles are headings now:
  - Now: Latest sleep, Health Connect;
  - Plan: Tasks;
  - Log: Correct sleep;
  - Doses: Medication event;
  - Settings: Settings, Data source, Your server, Display, Privacy.
- **Capitals.** Section titles, the destination bar, the keys of each record's rows and the date
  at the top are drawn in capitals, and reached TalkBack so, as in "FRI 23 OCT". Each is now given
  as written, and the date in full, "Friday 23 October".
- **The dial's centre twice.** The dial carries a description that already says what its centre
  does, but the centre's three lines were nodes of their own beside it, read again in capitals. The
  dial is now one stop.
- **Labels twice.** Each text field's label, drawn in capitals above it, was a node of its own
  before the field, which carries the same name. It is read once now, as the field.
- **"Fixture".** Settings' data source choice was read, and shown, as "Fixture", a word for the
  code, under a banner that says "Sample data". It now says "Sample data", as do three sentences
  that said "fixture". The permissions rationale no longer calls a forecast downloaded from the
  owner's server a future one.

Every control on every page has a name, and the test fails if one does not. Every target is at
least 48 by 48dp, and the test fails below the design's smallest, 44dp. Before the change, the test
ran against the app installed from 2026-10-11 and failed: Now had no heading. It ran in sample mode
on the emulator (Android 16), with the app installed over its data. It needs Android 14 or later,
because without a screen reader on, Compose sends no change events and the tree must be read afresh
(`UiAutomation.clearCache`). CI has no emulator, so it runs by hand:

```
adb shell am instrument -w -e class org.non24.planner.ScreenAccessibilityTest org.non24.planner.test/androidx.test.runner.AndroidJUnitRunner
```

TalkBack itself, on the emulator or the owner's phone, is still to do.

## TalkBack through the companion — 2026-10-23

TalkBack needed no download after all: TalkBack 16 comes with the owner's Google Play emulator
(Android 16). The pass ran there read-only, so nothing it did was kept, and the companion started
in sample mode. TalkBack's own log, set to verbose in its developer settings, recorded what it
spoke. It does not take `adb shell input swipe` as a gesture, so its swipe to the next item was
sent as real touchscreen events through the emulator console. Every destination was read from top
to bottom, then the screens that changed were read again more slowly, so that each stop was spoken
in full.

What it read well:

- headings, announced as such;
- words drawn in capitals, read as written, and the date in full, "Friday 23 October";
- the destination bar, "Plan, Tab, 2 of 5", and which one is selected;
- the data source choice, "Selected, Sample data, Radio button, 1 of 2";
- a disabled button, "Connect and sync, Button, disabled";
- a filled field with its name, "2026-10-22 23:10:00 -04:00, Edit box, Sleep time". The phone
  sweep's change to field labels holds.

What it found, now fixed:

- **The forecast twice.** The dial's description held the forecast's sentence, and TalkBack read it
  again straight after, from the line under the dial. The description leaves it out now.
- **The key in four stops.** "Likely asleep", "Cannot say", "Plans" and "Now" were a stop each. The
  key is one now: "Key: Likely asleep, Cannot say, Plans, Now".
- **Rows in halves.** Each row of a record was two stops, its key and then its value. It is one now:
  "Sleep: Thu, Oct 22 23:10 EDT".
- **Switches named twice.** A switch's title was read, then the switch with the same name. The
  whole row is the switch now, read once with its state, "On, 24-hour time, Use 24-hour labels for
  displayed times, Switch", and the row is the target.
- **"fixture-contract-v1".** Sample mode named its estimate in the code's words under the dial. It
  says "sample-v1" now.

The phone sweep now also fails on a field that holds a value but carries no name beyond it, which
TalkBack would read as a bare value. The whole instrumented suite passed on the same emulator, 25
tests.

## The companion's lint — 2026-10-23

Android lint passed with ten warnings and two hints. Two warnings remain, both asking for SDK 37,
which is a download. The rest:

- **The outbox's transactions** use KTX's `transaction` block. One page of corrections asked
  whether more were left after marking itself kept. Inside the block that question would come
  before the mark, so a failure to ask would roll the page back. It is asked after the commit now,
  which keeps the page as before.
- **A preferences write that fails** is rolled back with KTX's `edit`. The write itself cannot use
  it, because KTX's `edit` drops the result of `commit` that decides the rollback; lint is told so
  beside it.
- **The trust manager** is a delegate, not a trust-all: every chain goes to the platform's own
  managers, the system's roots first and then the owner's certificate. Lint is told so beside it.
- **Compose conventions.** The dial takes its modifier first among its optional parameters, and
  two counters hold primitive state.

The whole instrumented suite passed on the emulator, 25 tests, the outbox's queueing, batching,
enqueueing and acknowledging among them. The five tests against a disposable server skip
themselves without one. `DurablePreferencesTest` fails a write and finds the rollback.

## The assistant on a ChatGPT plan, the server's side — 2026-10-24

ADR-0066's server half, checked against a synthetic OpenAI (`internal/chatgpt/chatgpttest`). It
plays the issuer, with discovery, a published RS256 key, a token endpoint that rotates refresh
tokens and refuses a reused one, and revocation. It also plays the API, with a model catalog and
streamed responses. Nothing reached OpenAI.

- **Signing in.**
  - A first sign-in registers a client and names ZeitBoard and the server's host, a version 4
    `urn:uuid:`.
  - It keeps a connection that shares the plan, with the plan's first listed model.
  - A later sign-in reuses the registration and the host, and the connection survives the server
    starting again.
  - The refresh token, email and subject are not in the database or its write-ahead log as granted.
- **What a sign-in refuses:**
  - a state not waiting, one already used, and one past ten minutes;
  - the placeholder client, a malformed one, and any redirect but `http://127.0.0.1:<port>/auth/callback`;
  - ID tokens from another issuer, for another audience or party, with another nonce, expired, from
    the future, without a subject, signed with another key, or naming an unpublished key.
  - A stray answer leaves the waiting sign-in to finish, once.
- **Refreshing.** Eight requests at once, each wanting a fresh token, made one refresh. The rotated
  token is the one kept.
- **Ending.**
  - **A spent refresh token** ends the sign-in and keeps the account. Signing in again hints at it,
    refuses another account and accepts the same one.
  - **A sign-in without plan usage** is revoked at once, and the next one asks for consent anew.
  - **Disconnecting** revokes the token held and forgets the account.
  - **A refused access token** is renewed once and the request sent again.
- **Problems.** Thirteen failed answers each became their problem, from HTTP errors and from
  failures inside the stream, and none repeats ChatGPT's text:
  - the plan's limit, and its `v2` alias;
  - not eligible, and the client not enabled;
  - not answering, a server error and a stream cut short;
  - an unsupported parameter, a model gone and an incomplete response;
  - plan scope withdrawn.
- **The assistant.**
  - Each reason is answered at once, with one model call and no proposal.
  - A provider not yet set up is not called, and says what it needs.
  - An API key's usage limit gives the same reason.
- **The device API.**
  - A device signed in, listed models without the hidden one, chose a model and refused an unlisted
    one. It asked the assistant through the plan, met the plan's limit as `usage_limit`, and
    disconnected.
  - No answer carried a token or the account's subject. A stray answer is a 409, never a 401 or 403.
  - A server naming a provider offers no sign-in, and its routes do not exist.
- **The portal** may not import the `chatgpt` package.

`go vet`, `gofmt` and the whole server suite passed. The `chatgpt` package also passed under the
race detector.

## The assistant on a ChatGPT plan, the computer's side — 2026-10-24

ADR-0066's computer half was checked against a stand-in server and a scripted browser. Nothing
reached OpenAI, and no browser was opened.

- **The loopback receiver.**
  - These were turned away, and none ended the wait: another path; the hosts `localhost` and
    `attacker.example` against `127.0.0.1`; another state; a state or a code given twice; a
    missing code.
  - The sign-in's own answer was then taken.
  - A refusal ended the wait with its code, kept to what reads as one.
  - A cancelled wait ended as cancelled. It passed under the race detector.
- **The bindings.**
  - A sign-in returned to `http://127.0.0.1:<port>/auth/callback`, and handed the server the state,
    the code and the client ID, and nothing else.
  - A refusal in the browser said nothing changed and reached no server.
  - A plan not shared was said as such.
  - A `file:` sign-in address was refused before any browser opened.
  - A second sign-in was refused while one waited, and Cancel stopped the wait.
  - With sync off, nothing was asked. A server from before the sign-in offers none. A disconnection
    ChatGPT did not confirm says so.
  - Only ChatGPT's usage page and OpenAI's help open, never an address passed in.
  - A reply carried what pays for it and why it did not answer.
- **The window, in tests.**
  - The card says what is sent before signing in, waits for the browser with a Cancel, and says once
    that the plan now pays, then never again.
  - It hands the focus to the card after that welcome.
  - It chooses a model, opens the usage page, and disconnects, saying when ChatGPT did not confirm.
  - It offers Sign in again to an ended sign-in.
  - It says what stands in the way when there is nothing to sign in to.
  - The rail names the plan, offers Manage usage by the composer, and answers a usage limit and an
    ended sign-in with what to do. It reads the status again when the sign-in changes in Settings.
- **The window, looked at.** The card, its waiting state, the welcome and the rail were shown in
  the browser pane over a synthetic bridge.
  - The welcome's heading had taken the settings section's capitals, so it now draws over the whole
    window.
  - Its focus fell to the page after "Got it", so it now goes to the card's heading.
  - A stale empty list of models no longer flashes on a new connection.

`npm run check:web` passed, with 668 tests and both builds. So did the desktop's `go vet` and
`gofmt`, and its whole Go suite.

## One loopback receiver for both sign-ins — 2026-10-24

The calendar accounts' sign-in (ADR-0064) now takes the browser's answer through the receiver the
ChatGPT sign-in brought (ADR-0066).

- **What it turns away, without ending the wait:**
  - another path;
  - a Host header naming another site, as from a page that rebinds its own name to loopback;
  - a parameter given twice.
- **What it takes.** A localhost receiver answers by 127.0.0.1, localhost and `[::1]`. It still
  refuses a foreign host.
- **The calendar's own tests passed unchanged**: the sign-in for Google and for Microsoft, a
  refusal in the browser, cancelling, and the redirect by localhost for Microsoft. Its receiver
  test now also turns away another path and a rebound name.
- The desktop's `go vet`, `gofmt` and whole Go suite passed. The receivers also passed under the
  race detector.

## A review of the ChatGPT sign-in — 2026-10-24

ADR-0066 was read again end to end; the completion plan lists what was covered. Each fix has a test:

- **A server from before the sign-in** answers the status route with 404. The desktop now gives
  it its own message: the server is from before signing in to ChatGPT, so update it. The card no
  longer says such a server names a provider. A Go test and a window test check this.
- **An API key's usage limit** leaves no empty row in the rail where the plan's Manage usage
  would be. A rail test checks that nothing is offered and no row is drawn.

`npm run check:web` passed, with 669 tests and both builds, and so did the desktop's whole Go suite.

## The whole application measured again — 2026-10-24

The method and numbers are in `code-quality-review-2026-10-24.md`.

- **Coverage.**
  - Each Go module was measured with `go test -coverpkg=./... -coverprofile`, and the packages
    carrying the most risk with `go test -cover`.
  - The window was measured with `npm run coverage`.
  - Every number held or rose. The server's `provider` package was the exception, at 56.1%, until
    `hosted_test.go`. That test checks the OpenAI and Anthropic clients against a local stand-in:
    what they ask, how they read an answer, that an answer without text is refused, and how a
    usage limit, a context too large and a server failure read, without the provider's text. The
    package is at 80.6% now.
- **Complexity.** A standard-library scan of every non-test Go function, counting decisions as
  gocyclo does, found 15 over 24 and 3 over 40.
  - The sync pull's page, the ChatGPT sign-in's finish and the assistant's planning context were
    split, behaviour unchanged.
  - Core's sync suites and the store under the race detector passed. So did the desktop's sync,
    assistant and redaction tests, and the `chatgpt` package under the race detector.
  - 12 are over 24 and 2 over 40 now.
- **Dependencies.**
  - `npm audit` lists twelve advisories, up from nine. The new three are Vite's `launch-editor`,
    zod and the coverage package.
  - `npm ls zod` shows it comes only through the React hooks lint plugin. Nothing in the app imports
    it, and the built bundle holds none of them.
- No TODO, FIXME, XXX or HACK marker was found in the source.

`gofmt`, `go vet` and every Go test passed in core, the server and the desktop. The window's 669
tests passed.

## Every Go function within the window's limits — 2026-10-24

- **What was split.** The twelve Go functions left over complexity 24, and `Store.initialize` at 340
  lines, were split. The method and the result are in `code-quality-review-2026-10-24.md`.
- **Tests after each split:**
  - the package's own tests;
  - its callers: the desktop's calendar, sync and history tests, and the server's assistant, API and
    store tests;
  - in the end, every test in core, the server and the desktop.

  All passed.
- **The guard.** `core/codequality` checks its counting against a sample worked out by hand, with
  complexity 10 counted by its branches, closure included. It reports a 302-line function and one
  of complexity 49, and leaves test files and test data out.
- **What each module measured:**
  - core: 759 functions;
  - the server: 601;
  - the desktop: 827.

  The most complex is 24 and the longest 168 lines, within the limits of 24 and 300.

## The ChatGPT sign-in after an automated review — 2026-10-24

An automated reviewer raised ten findings on PR #105. Each fix that changes behaviour has a test
against the synthetic OpenAI:

- **A context too long for the model** (400, `context_length_exceeded`) reads as `too_large`. The
  provider reports it as a context too large, and the assistant asks a second time and uses that
  answer.
- **A refresh that withdraws the plan** leaves no live token: the stand-in finds none still in force.
  The sign-in reads as ended for the plan, and the next sign-in asks `prompt=consent`.
- **Plan scope withdrawn, in a 403 or inside the stream**, ends the sign-in either way, and the next
  sign-in asks for consent. `subscription_sharing_invalid_user` in a failed stream ends the sign-in
  without asking for consent.
- **A refresh that keeps its refresh token**: two refreshes leave the sign-in connected, with the
  same token in force.
- **Offered only when the configuration names `chatgpt`**: unset, `disabled`, `local` and every
  other provider name offer no sign-in.
- **The sign-in routes' two minutes** have no test that waits that long. The window is set where
  the assistant message's is, and the desktop's 130 seconds outlast it.

The server's whole suite, `go vet` and `gofmt` passed. So did the desktop's sign-in tests and the
window's card tests, with the new wording for a server that does not offer the sign-in.

## The ChatGPT sign-in's computer half after an automated review — 2026-10-24

An automated reviewer raised ten findings on PR #106. One was already fixed by the server's
review. The rest are fixed and checked:

- **Cancel after the browser answered.** A stand-in server held the hand-off while Cancel was
  clicked. The sign-in still finished, connected.
- **The browser page** answers "ZeitBoard has the answer and finishes signing in", and never "signed
  in".
- **Failures read as sentences.**
  - A known problem gets its sentence.
  - An unknown one reads "ChatGPT could not do that. Try again."
  - A server error reads "Your server could not finish that. Try again."
  - A 404 says how to offer the sign-in.
  - None shows the server's JSON.
- **A store that cannot be read** is said as it is, not as sync turned off.
- **The rail** kept "ChatGPT · choose a model" through a reply that did not say it. It offers no
  example prompts before signing in.
- **The card** said "Signing in did not finish." for a sign-in that came back unconnected, showing
  neither the success line nor the welcome.

The desktop's Go suite, the loopback receiver's tests and the window's tests passed.

## The assistant on a real ChatGPT plan — 2026-10-25

The checks of `release-checks.md` section 6, run with the owner's own ChatGPT account. The server
ran on a throwaway data directory with `assistant.provider` set to `chatgpt`. The desktop ran
`wails dev` on a throwaway profile, enrolled with that server. The owner signed in; the rest was
driven from the window.

| Step | Result |
|---|---|
| 1. Sign in | **Passed.** OpenAI's discovery document met every check the server makes: its issuer, endpoints on the issuer's origin, S256 and RS256. The card showed the account and GPT-6.1-Sol, the first of eight models the plan lists. "You're using your ChatGPT plan." was shown once and stayed dismissed after a reload |
| 2. Ask "What's my next good window?" | **Passed after the fixes below.** The rail's header says "ChatGPT plan" and its composer "Using your ChatGPT plan · Manage usage". The owner saw the use on ChatGPT's usage page |
| 3. Restart the server and ask again | **Passed.** The access token is held in memory only, so each of four restarts renewed the sign-in from the kept refresh token. The next question was answered with no new sign-in, and the sealed setting was rewritten at each renewal, keeping the rotated token |
| 4. Disconnect | **Passed in ZeitBoard.** The card said "Disconnected. ZeitBoard holds no access to your ChatGPT account.", which it says only when OpenAI confirms the token withdrawn, and offered the sign-in again. Whether ChatGPT's settings still list ZeitBoard waits on the owner's look |
| 5. Refuse the plan | Not run; it is optional |

Choosing GPT-5.6-Luna and Daybreak Blue from the card worked, and each answered. The model was set
back to GPT-6.1-Sol before disconnecting.

The real model found three faults that every stand-in had passed. Each is fixed, with a test:

- **An answer with a target.** Asked only a question, GPT-6.1-Sol filled the schema's target with
  `{"task_id":"none"}`. The strict check refused the whole reply twice, and the owner read "I could
  not turn that into a safe schedule action." An answer acts on nothing, so its target is now
  dropped. The prompt now says a target belongs only with a proposal.
- **"Records getting old" with nothing recorded.** The policy told the model to say the records
  are getting old whenever freshness is not current, so it said so of an empty history. The policy
  now says what each freshness reason means. A test keeps every reason the snapshot can carry
  explained. The answer became "I can't identify your next good window yet because no sleep is
  recorded."
- **A proposal described as made when none was.** Asked for 90 minutes for a task with no estimate
  to plan against, the model wrote "I'm proposing a 90-minute paperwork block…". That reached the
  owner, though the server made no proposal. A proposal the server cannot make is now explained in
  the server's own words: there is no current estimate to plan against, no reliable window fits,
  or no task matches.

The server's whole suite, `go vet` and `gofmt` passed.

## A real proposal, end to end — 2026-10-25

The same instance, signed in again, with 21 synthetic nights imported into the throwaway profile:
a rhythm drifting 30 minutes a day, ending at 2 PM. Home estimated sleep between 5:45 and 7:15 AM
and waking between 1:30 and 3:30 PM, with a drift of +30 minutes per cycle. A synthetic task,
"Paperwork", took 90 minutes.

Asked "Find 90 minutes for paperwork before Friday", GPT-6.1-Sol proposed tonight, 6:30 to
8:00 PM. The server resolved it into a pending proposal with a card in the rail. Asked for
"tomorrow evening instead", it proposed Monday at the same hours, and approving it recorded the
decision. Declining an earlier proposal recorded that too.

The run found four faults. Three are fixed here:

- **The Plan page named a task by its id**, as `Place task "task_555ca22008a4590d"`, while the
  rail named it "Paperwork". Both now name a proposal's task the same way: by the title kept on
  this computer, or by the action alone for a task this computer does not hold.
- **One time, two decisions.** The model proposed the very time the planner already suggested,
  so the owner had two decisions for one time. The server now answers that a time that fits is
  already waiting for the owner's decision, and makes no second proposal. Another time for the
  same task is still proposed.
- **The rail's reasons ran together**: "In a predicted waking windowWithin the task's time
  bounds". They read apart now, with " · " between them, as on every other card.

The fourth is larger. **Approving an assistant proposal wrote nothing.** The server recorded the
approval, but no code on any device turned it into the task's accepted time. ADR-0046 had kept
the queue honest about this: backend approvals do not claim a calendar block. So "Paperwork" kept
no time, and the planner went on suggesting one. The next change addresses it.

The server's and the desktop's Go suites, `go vet`, `gofmt` and the whole web check passed.

## An approved proposal becomes the task's time — 2026-10-25

ADR-0067, checked against the same instance and GPT-6.1-Sol.

Asked "Find 90 minutes for paperwork tomorrow evening", the model proposed "Move task "Paperwork"",
Monday 7:00 to 8:30 PM. Approving it from the rail had these effects:
- The card said "approved". In the throwaway profile's database, one decision
  `decision_assistant_…` was approved for that time, with its app-owned block.
- Plan said "Nothing is waiting for you", and the task read "Tomorrow 7:00 – 8:30 PM · 1 hour 30
  minutes". The planner no longer suggested a time.
- Decision history listed it once: "Approved · Paperwork · Assistant · Approved Oct 25, 6:44 PM
  EDT", with Undo.

Undo removed the block, and the planner suggested tonight again.

The tests:

- **Server.** A device reads one proposal, without a decision token. A missing proposal is not
  found, and a read without enrollment is refused.
- **Store.**
  - An approval replaces the task's accepted time in one transaction.
  - A replacement naming a time that is no longer the task's changes nothing.
  - The replaced proposal reads as undone.
- **Desktop.**
  - Approving writes the time, and the planner then suggests no other.
  - An approval takes the place of the task's time, even one overlapping it.
  - A time that has begun, or is not the task's length, is not approved, and the server is not
    asked. The owner reads why: "Not approved. That time lasts 30 minutes, but File paperwork
    takes 1 hour."
  - After an undo, the server's record reads as undone here.
  - Declining still shows the decision protocol alone.
- **Window.**
  - A refused approval says why on its card, and the card can still be decided.
  - The history lists an approved assistant proposal once, as the assistant's, with Undo, and says
    "undone" once it is undone here.
  - Approving reads the planner's list again.

The server's, the desktop's and the store's Go suites, `go vet`, `gofmt` and the whole web check
passed.

## Corrections with clock-time pickers — 2026-10-28

Recommendation 1 of the ease-of-use review, on the computer. A night's correction opens with the
same date-and-time pickers as "Add a past night", at the night's clock times in its own zone. It
no longer opens with `2026-10-25T14:00:00-04:00` in a text box.

How the times are sent:
- A time left untouched goes back exactly as stored, to the second.
- A changed time goes with the offset of the occurrence meant.
- In the hour that repeats when the clocks go back, the form asks "Which 1:30 AM?". It offers
  "The first, UTC−04:00" and "The second, UTC−05:00", and saves nothing until one is chosen.
- A time skipped when the clocks go forward is refused: "2:30 AM did not happen that day in New
  York time: the clocks went forward."

Each form says why it was not saved beside itself. One shared line once put a correction's error
under the form for adding a night.

Checked in the running app:
- Saturday's synthetic wake time, moved from 1:15 to 12:45 PM with the picker, read "5:30 AM –
  12:45 PM · CORRECTED · first recorded … 1:15 PM EDT".
- A wake time of 1:30 AM on Nov 1 offered both occurrences.
- Saving without choosing said "Choose which 1:30 AM you mean." inside that form.

The window's tests cover each case. The whole web check passed: 682 and 6 tests, format, lint,
types and builds.

## One reading of the records — 2026-11-13

Two reviews, one in the running app and one by an outside reviewer reading the code, are recorded
in [`usability-review-2026-11-13.md`](usability-review-2026-11-13.md) with each finding's
disposition. The decisions are ADR-0069.

**The estimator, measured.** The aggregate backtest was run before and after on one validation
database rebuilt from the owner's stored observation sets (953 observations; the database and its
per-night detail stay private under `.cache/`):

| | Forecasts | Refusals | Coverage | Median error | Mean error | P90 error | Hit rate | Mean window |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `theil-sen-sleep-start/v1` | 809 | 136 | 0.856 | 1.71 h | 2.40 h | 5.41 h | 0.78 | 14.71 h |
| `/v2`: cycles counted in the rhythm's own period, gaps left behind | 909 | 36 | 0.962 | 1.71 h | 2.38 h | 5.36 h | 0.80 | 14.68 h |
| `/v2`: and one sleep start for each cycle | 921 | 21 | 0.978 | 1.72 h | 2.38 h | 5.33 h | 0.80 | 14.68 h |

The first row reproduces the baseline recorded above for ADR-0022. Every remaining refusal is
`ambiguous_cycle_index`.

How to read these, since the outside review found them easy to misread:
- **Coverage** is the share of held-out nights the model gave a forecast for. It is not the share
  of nights captured without typing.
- **Hit rate** counts a night whose start fell anywhere in the predicted *sleep window*, which
  includes the expected sleep itself. It is not the accuracy of a narrow onset range, and says
  nothing about whether an "awake now" claim was right.
- **Mean window** is the width of that whole sleep window, not of the uncertainty about its start.

**Tests added**, each named for what it holds:
- `core/estimation/cycles_test.go`: two missing nights and a six-cycle gap in a 27-hour rhythm, a
  gap that cannot be counted (refused with "4 of the 7 nights", then fitted from the seven nights
  since), the day as the fallback, and a long nap that is not a cycle.
- `core/ingest/sleep_test.go`: three reports merge to their middle in any order, a confirmed
  night keeps its times beside a wearable's, and sleeps that only touch stay separate.
- `core/outlook`: `ConfidentWaking` overlaps no sleep window.
- `apps/desktop/app_planning_agreement_test.go`: no suggestion on records Home withholds on, no
  suggestion inside a predicted sleep window, and an excluded night that does not make old
  records current.
- `apps/server/internal/portalbridge`: an excluded record does not restore availability, and
  shared windows leave out what may be sleep. Both excluded-record tests were run without their
  fix and failed.
- `apps/desktop/frontend/src/test/portalScript.test.ts` runs the shared page's own script: the
  claim is withdrawn once it has expired without an answer, a failed refresh is tried again in
  five seconds, a reconnecting stream starts the one-minute poll, a busy server is waited out,
  and a message part way written keeps its text and cursor.
- The window: the event form and its adapter, the calendar adapter reading an owner's event, the
  week's two ways to add one, and Home's sharing line.
- `TestHistoryOrdersEditsMadeInTheSameInstant`; the undo test it explains then passed 40 runs in
  a row.

**Checked in the running app**, on a throwaway profile with synthetic nights:
- An event added from the week appeared on the board and in Home's diary, marked "Falls entirely
  inside predicted sleep". Changing its end and deleting another both worked, and the calendar
  stayed readable throughout.
- The form said "This falls in a predicted sleep window, Today 11:02 AM – 8:17 PM. The event is
  kept as entered." as soon as the times were in.
- A new task was offered 8:17 to 8:47 PM, the minute Home's timeline turns from uncertain to
  likely awake.
- Home's lead stayed at the top of the page beside the Record column.

**Checks.** `gofmt`, `go vet` and every Go test in core, the server and the desktop; the contract
tools and the 31 regenerated fixtures; the Android unit tests and build; and the whole web check:
format, lint with no warnings, types, 710 and 6 tests.

**Not checked.** Nothing ran on a phone, a watch or the owner's server. The phone's dose fix was
compiled and read, not run on a device. No live share link was opened: the portal was checked
through its Go tests and its script's tests.

## What the two reviews left open — 2026-11-13

The items `usability-review-2026-11-13.md` listed as open, except those that need the owner's
decision or a device.

- **Home says a marked "going to sleep" back**, and does not call the owner awake meanwhile. The
  forecast is not moved by a tap; the sentence says it still runs from the last recorded night.
- **"Adjust the times" under "Recorded"** opens the night just logged with the correction pickers
  and saves a correction, so a late tap is put right where it was made.
- **Log › Medications** puts the list and an open "Add a medication" first when none is listed.
- **Type and navigation.** No text on Home is under 12px (it was 31 of about 60 elements), and at
  phone width the navigation wraps to three lines, where its last link was cut off.
- **The phone's correction forms** use the system's date and clock pickers, and list nights in
  words ("Thu, Nov 12, 11:17 AM to 6:47 PM"). `SleepTimeFieldTest` holds the times they write: an
  unchanged time goes back as stored, a picked time carries its day's offset, the hour that
  happens twice offers both, and a skipped clock time moves to the next that exists.
- **A sleep in pieces** lasts until its last piece ends. The aggregate backtest is unchanged: 921
  forecasts, 21 refusals.
- **`portal.trustedProxies`**, empty by default. Tests hold that a visitor's own header is
  ignored, that the proxy's entry is read from the right, and that two visitors behind one named
  proxy are limited apart.
- **Tests that failed only under load.** The local agent's bridge no longer reuses a connection
  from before the app restarted. Window tests that open a screen wait up to five seconds for it.

**Checks.** `gofmt`, `go vet` and every Go test in core, the server and the desktop; the Android
unit tests, lint and debug build; and the web check: format, lint with no warnings, types, builds,
713 and 6 tests, run while the desktop and server Go suites ran beside them.

**Checked on screen.** In the browser preview at 1280 and 375 pixels wide: Home, the week and the
navigation with the larger type. In the running app on the throwaway profile: the marked-sleep
sentence, "Adjust the times", and Medications with nothing listed.

**Not checked.** The phone's pickers were compiled, linted and unit-tested, not run on a device or
with TalkBack. The proxy setting was not run behind a real proxy.

## A reported status, and the phone on the emulator — 2026-11-15

What ADR-0070 decided, how it was run, and what the run found.

**Held by tests.**

- `core/presence`: a report must carry an end no more than 24 hours on; `cleared` shares nothing
  and has no end; the newest report stands, and a lapsed, cleared or future-dated one does not.
- The server: the `status` kind is validated against the contract, with five drift cases. A link
  with no grant publishes nothing; `contact` publishes "unavailable" for trying to sleep and do
  not disturb and nothing for awake; `full` publishes the status and when it was said; a report
  the owner kept private reaches no link; a cleared report takes the status off; a new report
  does not restamp an old forecast as fresh. A link's grants can be changed and the page follows.
- The computer: a report is kept, ordered after the newest it knows, uploaded and marked
  delivered; the sleep buttons report only when the owner chose that; settings saved against a
  stale revision lose.
- The window: `StatusBar` reports private unless ticked, shares one report when ticked, sends the
  chosen length, and says where a report has got to. `ShareLinkShown` changes what a link shows.
- The phone: a report made there is the record the server accepts; an out-of-contract status and
  a broken event are refused; an event and a status do not stop a download.
  `aQueuedReportOrStatusDoesNotStopTheQueueBeingRead` runs on a device and holds the upload fault
  below. `DialModelTest` holds the two new sentences.
- `/v2/companion`: `waking_until` falls inside the next sleep's envelope, and a refusal has none.

**Run on the emulator** (`ZeitBoard_Completion_Test`, Android 16) against `zeitboardd` on this
computer, with twelve synthetic nights and one synthetic link:

- The phone enrolled, downloaded the nights and showed the forecast.
- "Trying to sleep" with sharing off: the server held it as not shared and the link's page showed
  no status.
- "Do not disturb" with sharing on: the page read "Reported: Do not disturb. They asked not to be
  disturbed just now." above the forecast. With the link set to `contact` it read "Not a good
  time right now"; set to nothing, it showed the forecast alone; set back to `full`, the status.
- "Clear my status": the page went back to the forecast within a few seconds.
- A wake time changed with the clock picker and saved: it uploaded, and the night reads
  "Corrected" in the list.
- A dose saved with the day and clock pickers.
- The 31 instrumented tests passed twice. The 5 that need a server's address were skipped.

**Found by the run and fixed.**

- A phone that had queued one source report could upload nothing: reading the queue looked for
  `provenance` in a record that has none.
- With the next sleep still ahead the phone said "This sleep is likely to end…" and drew the
  sleep starting at its earliest time. It now says "Sleep is likely to begin between 08:10 and
  09:40 today, and you will probably wake between 15:55 and 17:55 today."
- A report took up to half a minute to appear on the phone that made it.
- The date and time pickers were Material's lavender. They are paper and ink.
- "13 h 34 m ago" in the middle of the dial ran over the rings and the hand.

**Checked in the running computer app**, on the throwaway profile with sync off: Home's status
control reports, says "Sync is off, so it stays on this computer", honours a chosen length of one
hour, and clears; Sharing shows the two status choices, both off.

**Checks.** `gofmt`, `go vet` and every Go test in core, the server and the desktop; the contract
fixtures; the Android unit tests, lint and debug build; and the web check: format, lint, types,
builds and 722 and 6 tests.

**Not checked.** The window's "Change what it shows" was not used against a server in the running
app; its component test and the server's endpoint were, separately. The browser pane could not
take screenshots, so the computer's screens were read as text and styles, not looked at. Nothing
was run with TalkBack. The assistant cannot read or propose a status yet.

## What was left after the reported status — 2026-11-15

The items the entry above listed as not built or not checked, and the recommendations of
`settings-architecture-review-2026-11-15.md`.

**Held by tests.**

- **A status proposal.** The registry test holds that `propose_report_status` waits on the
  owner's computer and is offered to no model and no server. Its target takes a status and a
  length and nothing else. In the store, a proposed status is no report until it is approved, the
  general approval refuses it, approving twice changes nothing, and the accepted report waits to
  upload. On the computer, through the local endpoint's own dispatch: an agent reads "none",
  proposes, and nothing stands until the owner accepts; the accepted report is private while the
  owner's setting is off and shared once it is on, and the card says which beforehand; a proposed
  `cleared` takes the status back only when accepted; a proposal that names `shared` is refused.
- **An older proposal queue is made again**, since its table could not hold the new action.
- **The window** reads a proposed status, words it ("for 1 hour 30 minutes, kept to your own
  devices"), and refuses one out of the contract.
- **The phone** makes a report of the chosen length and refuses one over a day, under five
  minutes, or a length on taking a status back.
- **Settings files.** `TestEverySettingsFileIsInTheTable` reads the desktop package's source and
  fails for a `.json` file name the table does not list. The readout checks each file's last
  good copy.
- **Closed notices.** On the computer: the list survives a restart, an empty stored list is kept
  as the owner's choice to see every note, a stale save loses, and only note ids are stored. In
  the window: the desktop's list is taken at start, the window's is handed over only where the
  desktop has none, and a close is saved against the revision the desktop holds.

**Run in the computer app against a local server** (throwaway profile, synthetic link):

- The computer enrolled with the server and listed the link.
- "Change what it shows" set the link from the status to "only that it is not a good time". The
  list read "that it is not a good time, while you are trying to sleep or ask not to be
  disturbed".
- "Do not disturb", shared, from Home: "It has reached your server", and the link's page read
  "Reported: Not a good time right now" a few seconds later.
- A note closed on Home was stored by the desktop. With the window's storage cleared and the
  page reloaded, the note stayed closed.
- **A status proposed through the local endpoint itself**, over MCP with the token from the
  app's own `local-agent.json`. `get_reported_status` and `propose_report_status` were listed.
  The first read the status the phone had reported a minute before. The second queued a
  proposal, and Home showed "Trying to sleep: a status your assistant asked you to report, for
  1 hour 30 minutes, kept to your own devices". Accept made the report, standing for those 90
  minutes and kept private, and announced "Reported the status". A proposal that named
  `shared` was refused.

**Run on the emulator.** The phone showed "The next one lasts" with Usual, 1 h, 2 h, 4 h and 8 h. With 1 h chosen, "Trying to sleep" stood from 05:21 until 06:21 and reached the server, and the choice went back to Usual.

**Found on the way and fixed.** The new-link form said a link's name "stays on this device". It
is kept on the owner's server, encrypted, and every enrolled device lists it. The form now says
so. The first version of the status approval read the store from inside its own transaction and
waited on itself; the reports are read before the transaction opens.

**Checks.** `gofmt`, `go vet` and every Go test in core, the server and the desktop; the contract
fixtures; the Android unit tests, lint and debug build; and the web check: format, lint, types,
builds and 728 and 6 tests.

**Not checked.** The proposal was made by a script speaking MCP to the endpoint, not by an
assistant deciding to. The browser pane still could not take screenshots, so the computer's
screens were read as text. Nothing was run with TalkBack.


## Freshness, removed nights, nights away and choices that travel — 2026-11-17

The four items left open on 2026-11-15, each built to the rule the owner chose (ADR-0071 to
ADR-0074). Begun in one session and finished in another; the records below are of the code as
committed.

**Held by tests.**

- **Freshness follows the forecast** (ADR-0071). `core/freshness`: the records are current until
  the latest likely wake of the forecast sleep, a caution follows for six hours, then the state is
  withheld; sleep recorded since the forecast onset discharges it, and without a forecast the
  fixed hours stand. `NextChange` is never late and a run at the returned instant sees the change.
  The share page keeps a snapshot's own two instants and applies them itself, and a snapshot
  without them keeps the fixed hours. `TestA27HourDayIsSharedForAsLongAsItGoesAsForecast` walks a
  simulated 27-hour history through the materializer.
- **A night its source removed** (ADR-0072). In `core/sleepv1`, only a provider may say a record
  is gone or back, and only by leaving it out or counting it again; the word moves no source
  revision, so the owner's reviewed correction stays reviewed; the owner's correction counts a
  removed night again. The phone writes `testdata/v1/sync-android-source-presence.json` byte for
  byte and the server validates and folds it. On the phone, a source is said to be gone once, and
  only one this phone read and synced, that began a day or more inside a complete read's window;
  without a complete read nothing is judged. The phone's own stores list its synced reads with
  the provider's last word, and its list marks a night gone until it is back (instrumented). The
  computer's log marks a removed night, says how to count it again, and keeps it out of the
  estimate until the owner's correction counts it.
- **A night recorded away** (ADR-0073). The contract and the server refuse an offset with one end,
  an offset that is the zone's own, and one on an activity record. The phone sends a night away
  with its offsets and a night at home without, follows daylight saving, holds only a night with
  no clock, and looks again at a correction held under the old rule. The computer and the phone
  say "Recorded 6 hours ahead of home", or behind, by the end that differs.
- **Choices that travel** (ADR-0074). `core/sharedsetting` takes only the three choices and the
  values each can have, and settles two made in one instant the same way everywhere. The
  computer records a change before storing it, sends it once, follows a newer one from another
  device, ignores an older one, and dates its own after the one standing when its clock is
  behind; the store keeps, uploads, follows and erases them. The phone takes a newer choice made
  elsewhere, sends its own when newer, and sends it once. The server's drift tests refuse a
  switch set to a word, a clock set to a switch, a choice that stays on its device, and one with
  no time. The window reads the status choices and the clock again when a choice from the phone
  is followed.
- **The phone's review reader** accepts the server's `removed_at_source` and `source_offset`,
  which it had refused, and still refuses keys it does not know.

**Run end to end** on a throwaway server built from this tree, with synthetic records only. A
second synthetic device pushed a night recorded six hours ahead of home, a night its source then
removed, and a 24-hour clock chosen there.

- **The phone** (emulator, new build) synced and took the 24-hour clock, which it had never
  chosen itself. Its list marked the removed night "Removed at the source". Its review of the
  night away said "Recorded 6 hours ahead of home", read from the server's review. Its review of
  the removed night said that Health Connect no longer has it, that it is left out, and how to
  count it again. Choosing 12-hour on the phone uploaded at once.
- **The computer** (the real app, on a throwaway profile enrolled with that server) followed the
  phone's 12-hour clock in its first sync; the profile had no clock file before. Its log showed
  the night away with "Recorded 6 hours ahead of home", and the removed night marked, left out,
  with its note and with Exclude unavailable.
- **Sharing travelled back.** Ticking "Let links show what I report" on the computer's Sharing
  screen, which now says the phone follows it, turned the phone's switch on after its next sync.
- **The owner's correction counts a removed night again.** Editing it on the computer and
  unticking Exclude left it counting, with "It still counts, because your correction stands." The
  phone, after syncing, said its open review was out of date; reloaded, it said the same.

**Found on the way and fixed.** The phone's review reader refused the server's new
`removed_at_source` field, so every review on the phone would have failed. The store's erase-all
left status reports and source reports behind; only tests call it. The changed files had been
written with Windows line endings, which `gofmt` flagged; they are LF again, as `.gitattributes`
asks. The pull preparation and the night row each went over the complexity limits, and were
split.

## What an evaluation found, and plain words — 2026-12-22

An evaluation of the app for somebody with Non-24 led to ADR-0075 to ADR-0081. Everything below ran
on Windows from this tree, with synthetic records, throwaway profiles and a server on this computer.

**Automated, all passing.**

- Go: core, the server, the desktop and its tools, with `go vet` and `govulncheck` (no known
  vulnerability in any of the three modules). The desktop package has 305 tests.
- The window: 750 tests, lint, formatting, types and the production build.
- The phone: 161 unit tests, lint, and 30 tests on an emulator, which push a tapped night and a
  ticked task through a real server.
- The installer: 47 tests under Windows PowerShell 5.1 and PowerShell 7, and its dry runs.

**Seen in the running app**, dark and light, at 1280 and 760 pixels wide. At 760 none of its 17 pages
scrolls sideways.

- Every page of the window was read through with 91 recorded sleeps, six suggested tasks, a
  medication with doses and a noted disruption. A suggested time was accepted, and the message, the
  history and the calendar of accepted times named it by its task.
- A share link was made and opened with its passcode. The visitor's page gives times to the quarter
  hour and says nothing of why.
- The assistant answered through a stand-in model.
- The clinician's report was made with one and two days to a row, on screen and as the printed page.
- The phone's first screen at normal and the largest text.

**Found by looking, and fixed.** Tests had passed each of these.

- **The printed report's hours were wrong.** Its bars were drawn on a scale of their own, squeezed
  into the middle of the page, while the hour rules ran the full width behind them. A reader
  counting hours by the rules was hours out. Bars, marks, hours and rules now share one scale.
- **Its key did not match its chart.** Naps were keyed in the colour of nights, and a dose taken, a
  dose skipped and a disruption all as the same purple line.
- **A report made in the afternoon called that day "none recorded"**, though its row, from 6 PM on,
  had not begun.
- **Three sentences in Settings › Other assistants** still named "the desktop-local agent endpoint";
  the new wording check found them.
- The assistant's header ran off the window's edge and showed a provider's code name.
- What the assistant's page said is sent to OpenAI was wrong in the safe direction: a question it
  recognises as being about medication is answered by the owner's server and is not sent at all.

**Found by lint, and fixed.** The phone's new task list used `LocalDate.EPOCH`, which Android has only
from version 14. On an older phone, a task kept to a place's hours would have closed the app.

**Not tested.** A physical phone or watch, TalkBack or a screen reader by ear, the owner's own
history with ADR-0075 and ADR-0079, and a real ChatGPT model with the new wording. A clean-machine
install still waits, as before.

## Rehearsing the assistant's evaluation — 2026-12-23

The questions of [`assistant-evaluation.md`](assistant-evaluation.md) were asked through the desktop
and the server, with a stand-in for OpenAI on this computer that signs in a made-up account and keeps
every request. No real account and no real model was used, so what a model answers is still to be
seen.

**The marks were proved first.** Each of the 58 questions that reach a model was answered once rightly
and once or more wrongly, 75 wrong answers in all. The marks pass every right one and catch every
wrong one. The other six are answered by the owner's server, and the stand-in saw none of them. No
request held any of 23 private names and notes, and each asked for nothing to be kept.

**OpenAI's side, as published on this date.** Its discovery document meets every check the server
makes. Its instructions for signing in, refreshing, withdrawing, listing models and asking match what
the server sends.

**The sign-in, in the running window.** Cancelled, refused in the browser, allowed without the plan
and then with it, a model chosen, the server restarted (the sign-in was renewed, not repeated), the
sign-in ended by the issuer, and disconnected (the stand-in was asked to withdraw it). A usage limit
before an answer and in the middle of one, a busy service, a model that is gone, an answer cut off,
an answer that is not one, and an account that may not share its plan each say what to do. None of
the service's own text was shown or logged.

**Found, and fixed.** Every suite had passed each of these.

- **One event of the owner's own stopped the desktop's sync entirely** (ADR-0068). It came with the
  events themselves and reached `main` on 2026-12-22.
- **A time the assistant suggested could not be accepted** when it was the next free time, because it
  had begun by then (ADR-0078). So could one shorter than its task.
- **The assistant was told of no events without a forecast**, and could only say that a day was clear
  (ADR-0077).
- **"Take it with care" was taken for advice about a medicine**, and the answer was replaced by the
  medical refusal (ADR-0077).
- **"My call" meant only the call with the shortest title** (ADR-0077).
- **Times were written on the 12-hour clock** to an owner who chose the other (ADR-0077).
- **A sign-in that ended while Settings › Sync was open** still read "signed in" there, with no way to
  sign in again until the page was left.

**Checked with every kind of record at once.** Two desktops exchanged twelve kinds through the real
server. The phone's own reader took the same download. Nothing ran on a phone.

**Automated, all passing.** Core, the server, the desktop (308 tests) and its tools; the window (751
tests), lint, formatting and types.

## The assistant with a real model, and what it can show — 2026-12-23

The owner signed a throwaway server in to their own ChatGPT plan. The assistant was asked the
evaluation's questions as a made-up person, and every answer was read. No record of the owner's was
used. Then the assistant was changed, by what the answers showed and by what the owner asked for on
watching them (ADR-0082, ADR-0083), and asked again.

**The first answers.** GPT-6.2-Sol at OpenAI's default level, 64 questions, 3.1 seconds for the middle
one. Its facts, days and times were right, through the clock change, the year's end, Tokyo, Spanish,
typing errors and a long dictated message. Every suggested time could be accepted. Eleven faults were
found, and are fixed:

- It gave treatment advice on bright light. That is refused now, as medicines are.
- It forgot its own question, and could not tell which event or person was named.
- Dose questions got "Medication 2 has set times". This computer answers them, by name.
- Times were written as no one says them, and the fit rating was given as how sure it was.
- "A few hours ago" was said of records five days old, and in the first week it did not say that a
  forecast needs seven nights.
- It implied that it could set reminders.
- The panel's card still read "accepted" after an undo.
- The forecast's last waking stretch ran for about 16 hours, for the planner, the phone and visitors.

**Found while it was being built.**

- A drawing with no words was taken for no answer and thrown away: 6 of the first 15.
- "Until 3:10 PM" was said of someone who answers until four, because the facts stop after three days.
- A smaller model said that a task in the calendar had no time, which stood in another list.
- A smaller model's words offered tomorrow at 8 PM beside a card for that same afternoon.
- The server always took the earliest time that fits, against a later one the model had a reason for.

**Models and levels compared**, on the version just before the last: 29 questions for each pair, nine
of them about figures. An answer counts when nothing in it is wrong and it answers the question.

| Model and level | Answers right | Figures right | Middle time | Longest |
|---|---:|---:|---:|---:|
| GPT-6.2-Sol, low | 20 of 20 | 9 of 9 | 5 s | 11 s |
| GPT-6.2-Sol, medium | 20 of 20 | 9 of 9 | 5 s | 11 s |
| GPT-6.2-Sol, high | 6 of 6 | 9 of 9 | 10 s | 15 s |
| GPT-6.2-Sol, max | 6 of 6 | not asked | 67 s | 192 s |
| GPT-6.3-Astra, low | 20 of 20 | 9 of 9 | 6 s | 15 s |
| GPT-6.1 Terra, low | 20 of 20 | 9 of 9 | 3 s | 36 s |
| GPT-6-Luna, medium | 15 of 20 | 8 of 9 | 3 s | 8 s |
| GPT-6-Luna, low | 14 of 20 | 7 of 9 | 3 s | 10 s |

**The drawings.** Fifteen were asked for, looked at in the panel in a light and a dark look, and asked
for again after each change to the instructions. All fifteen of the last set can be told for what they
are, and no label runs into a line.

**The last run**, of all 86 questions, with GPT-6.2-Sol at `low`, the finished version and the forecast
of ADR-0084: 3.5 seconds for the middle one and 11 for the longest. 85 answers were right. The other told
someone who uses the 24-hour clock "between 4:05 and 5:55 AM": every fact said 04:05, and the examples in
the instructions "9:30 PM". The examples follow the owner's clock now. That question and ten more were
asked again after the last changes, and all eleven were right.

**In the window**, on the made-up profile:

- A clock of the day was drawn, and "Now the same for Friday" drew the next one.
- At `max` the panel said that higher levels take longer. Stop ended it, and nothing was changed.
- The level chosen in the panel was the one shown in Settings › Sync, and the other way round.
- With figures off, "Show me my next three days" was answered in headings and lists.
- Found and fixed there: the "?" of the panel opened below the screen; lines that a model drew over a
  clock ran through its hours; "6 PM" ran into the rim of a 24-hour dial; a day's strip judged what was
  left of today against the whole day; Plan offered "more suggestions (0 waiting)".

- Last, all sleep was deleted with the app's own button. The nights were gone here at once. The server
  held none of them after the next sync, only the markers that keep an old copy from coming back, and
  the shared page said that availability cannot be estimated. Until that sync Home said that no sleep
  was recorded beside how it had been moving, so a deletion is now sent when it is made.
- Disconnecting ended it: "ZeitBoard holds no access to your ChatGPT account."

About 750 questions of the owner's plan were used in all, the comparison included.

## The forecast on the owner's own nights — 2026-12-23

The owner pointed to their sleep history: Fitbit exports from October 2021 to April 2024 and
handwritten charts from the months before. It was read in place and never changed. The copies made to
work on stayed outside the repository, nothing of it went to the assistant or any service, and the
copies were deleted afterwards. The decision is
[ADR-0084](decisions/0084-a-forecast-at-the-persons-own-pace.md).

**Every morning was replayed** through the app's own code: what Home, the timeline and Weeks ahead
would have said from the nights before it, against what followed. The forecast then in use held its
ranges 56 to 64% of the time and missed the next sleep by more than "the same time as last night" did.
It was replaced, and the same mornings replayed again.

The aggregate backtest, on 1,030 sleeps from March 2021 to April 2024. The first two rows count a sleep
that began anywhere in the forecast sleep; the last only one that began in the range given for it:

| | Forecasts | Refusals | Coverage | Median error | Mean error | P90 error | Hit rate | Mean window |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `theil-sen-sleep-start/v2` | 1,005 | 15 | 0.985 | 1.74 h | 2.43 h | 5.47 h | 0.80 | 14.87 h |
| `/v3` (ADR-0075) | 1,015 | 5 | 0.995 | 1.74 h | 2.43 h | 5.48 h | 0.80 | 14.91 h |
| `own-pace/v4` (ADR-0084) | 1,015 | 5 | 0.995 | 0.97 h | 1.23 h | 2.53 h | 0.80 | 3.84 h |

And by how many sleeps ahead, with `own-pace/v4`:

| Sleeps ahead | Forecasts | Began when likely | Ended when likely | Median error | P90 error | Usual range |
|---:|---:|---:|---:|---:|---:|---:|
| 1 | 999 | 0.80 | 0.82 | 0.97 h | 2.51 h | 3.6 h |
| 2 | 996 | 0.80 | 0.81 | 1.33 h | 3.20 h | 4.8 h |
| 3 | 992 | 0.79 | 0.81 | 1.50 h | 3.81 h | 5.8 h |
| 4 | 989 | 0.79 | 0.80 | 1.70 h | 4.55 h | 6.6 h |
| 5 | 987 | 0.79 | 0.80 | 1.89 h | 5.24 h | 7.7 h |
| 6 | 985 | 0.80 | 0.79 | 2.11 h | 6.00 h | 8.5 h |
| 7 | 981 | 0.78 | 0.78 | 2.28 h | 6.93 h | 9.4 h |

**The filter behind it** was checked against a dense solution of the same equations on random steps,
with and without breaks in the record: the place, the pace, the hour's say and their variances agree to
eight decimal places.

**Tests added**, on made-up rhythms only: `core/estimation/pace_test.go` holds the forecast to coming at
least as near as counting on from the last sleep, and its ranges to what they say, for seven kinds of
rhythm. The backtest is compared, forecast by forecast, with an estimate asked for each morning.

**Not known.** This is one person's history. Whether other rhythms are forecast as well waits for other
people's nights.

## Fewer words, one menu, and one look for fields, 2026-12-23

The decision is [ADR-0085](decisions/0085-screens-say-only-what-is-needed.md). Every sentence the window
can show was listed from its source, about 700, with the phone's, and each was read against the rule.

- **Looked at in the running window**, on a made-up profile connected to a throwaway server and a stand-in
  for ChatGPT: each screen before and after, light and dark, and the panel empty, with its menu open, with
  its test results, and with day strips, tasks, a drawing and a suggested time in it.
- **Tests that held an old sentence** were changed one at a time. Those that held what is said before a
  choice still do, in fewer words.
- **A fault found on the way.** Once a server was connected, Rhythm lost its now line and said that every
  disruption was outside the days shown: the server leaves time zones out of the chart it sends, and the
  window places both by them. The desktop now fills them in from its own nights
  (`TestAChartFromTheServerIsInItsNightsTimeZones`).
- **Not checked:** the phone's screens were compiled and tested, and not looked at on a phone.

## Rows, one meaning for a colour, and settings at once, 2026-12-23

The decision is [ADR-0086](decisions/0086-one-row-for-one-thing.md). Its sketches were drawn from the screens
as they were and chosen by the owner.

- **Looked at in the running window**, on a made-up profile connected to a throwaway server: every page with
  what its rows open, light and dark; the Week board and the log in all five themes; and three pages at 900
  pixels wide. Requests of every kind were drawn from made-up answers, since the profile has few of them.
- **Looked at on an emulator**: the phone's Now and Log screens with a server's nights, light and dark, and at
  twice the text size, where the bars go under the hours.
- **Contrast** is held for the two sleep blues and the appointment's fill and edge in all five themes
  (`contrast.test.ts`).
- **Tests that held the old layout** were changed one at a time. Each still holds what it was for: what is said
  before a choice, the typed word before a deletion, and a state that cannot be read never shown as off.
- **A status can be taken off share links at once.** The tick for that, and how long a status lasts, were for
  the next one, as both apps said. Each now changes the status that stands
  (`TestSharingAStandingStatusStopsAtOnceAndKeepsItsEnd`, `BackendSyncRepositoryTest`).
- **Faults found on the way**, each with a test that fails without its fix:
  - a night that had changed before its correction was saved could not be corrected for up to a minute, because
    the log still held the old one (`SleepLogPanel.test.tsx`);
  - why a setting could not be changed was wiped by the next reading of it (`useSystemStatus.test.tsx`).
- **Not checked:** a real phone, a real ChatGPT sign-in, and a screen reader.

## A mark and a drawn name, 2026-12-23

The decision is [ADR-0087](decisions/0087-a-weave-and-a-held-i.md).

- **Looked at in the built Windows program**, on a made-up profile: the title bar, the heading, and the icon its tray
  holds, read back from the running program. Every size in `icon.ico` was read back from the file it was built into.
- **The heading** in all five themes, and at 940 and 480 pixels wide. The first build showed the name at a sixth of
  its size, because the rule for small icons reached it. No test sees that, so it has to be looked at.
- **Looked at on an emulator**: the launcher, and the top bar light, dark and at twice the text size, where the mark
  and the name keep their size so that the date has room. `ScreenAccessibilityTest` passes.
- **Drawn for a look, not seen on a device**: the launcher's one-colour icon and the status bar's.
- `npm run lint` compares the twelve icon files with `scripts/make-icons.mjs`, pixel by pixel where they are pixels.
- **Not checked:** a real phone, and any trademark register.

## Setting up, on clean computers, 2026-12-23 and 24

The plan is [`setup-plan.md`](setup-plan.md), and the decisions are ADR-0088 to 0094. Everything here was done on
systems made for it and thrown away afterwards, with made-up nights.

- **A clean Windows 11** (Windows Sandbox), with an ordinary account: ZeitBoard with its server, only the app and
  only the server were installed, updated while they ran (two to three seconds), refused an older file, and were
  removed with and without the records. The window was used by hand: the five rows, a table of nights chosen in
  Windows' dialog, a backup saved and put back, and the server found again at a new address.
- **A clean Fedora 45 and Debian 13**, without GTK, a web view or a sandbox, and Ubuntu 24.04 with a real panel
  (XFCE): the AppImage opened, added itself, was updated, and left nothing when it was removed with its records.
- **A phone** (an emulator, with a signed release build too) scanned the QR Code off the real window, on Windows and on
  Linux, and connected by a typed code and address to a server on its own. Its 6 tests against a real server pass on
  both, and the walk through every page as a screen reader sees it now includes the setup's.
- **By machine, with every change:** `tools/internal/trysetup` for the setup file, the AppImage and the Linux server.
  The release's steps were run by hand once, with made-up keys: a signed phone app, and signed Windows programs, setup
  files and uninstallers.
- **Tests:** the core, the server and the tools; 352 of the desktop, on Windows and on Linux; 860 of its window; 177 of
  the phone, and 30 on the emulator.
- **What only these trials found**, each fixed:
  - the assistant pane read "Your server sent something ZeitBoard could not read" with every connected server, since the
    server said its version. Both sides' own tests passed; `TestTheWindowUnderstandsItsServer` now asks the real one;
  - on Ubuntu, and wherever bubblewrap is missing, no window opened at all, and the web view crashed at each end
    (ADR-0094);
  - Smart App Control on a new Windows 11 refuses every unsigned program;
  - whoever showed a code beside a server as a service could not read its key, and would have been taken for a new
    server (ADR-0093);
  - Settings said in red that other accounts could open ZeitBoard's files, on every computer with a phone;
  - the phone's keyboard covered the button that connects;
  - rows kept their old height in a narrower page on Linux, and controls at the right edge lost part of their focus ring;
  - on GitHub, whose computers have browsers, the AppImage's list of licences named Microsoft Edge for a library that only
    has the same name there. Every file inside must now belong to a package, by what it holds and not by what it is
    called.
  - the AppImage could leave its mount behind after an update, even when ZeitBoard and the web view had ended.
    Starting with SIGTERM blocked reproduced this on Ubuntu. The test now does so on every run, and checks that
    opening the download without adding it also leaves no process behind.
- **Not checked:** a real phone, a real Linux desktop with GNOME, KDE or Wayland, sleep and wake, a real recent export
  from Google, the release workflow on GitHub itself, and a person who has not seen ZeitBoard before.
