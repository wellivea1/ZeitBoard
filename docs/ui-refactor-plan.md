# UI refactor plan: density, identity, and the theme manager

> Planning and implementation record. Complements `ui-ux-design.md` (which remains the master
> interaction spec); this plan revises the *visual system* and adds a theme
> architecture. Visual-first remains the constitution: accessibility features
> are added where they cost nothing visually (ADR-0005 stance).

## 1. Review findings (measured, 2026-07)

Screenshots reviewed: Overview, Tasks, Rhythm (light + dark), 1440×900.
Stylesheet audited quantitatively. The critique "generic flat card dashboard"
was confirmed by numbers, not taste. These are baseline findings from before
the structural follow-up described in section 5:

1. **Card soup.** `.panel` (paper bg + 1px border + 11px radius + shadow) is
   used **48×** across screens — every kind of content, from a one-line
   notice to the actogram, gets the identical floating tile. Nothing looks
   like anything in particular; hierarchy is conveyed only by position.
2. **Wasted space.** At 1440×900 the Overview fills ≈55% of the viewport and
   the bottom half is empty canvas; the three metric tiles each hold one
   label + one line inside ≥112px of card. The page header alone consumes
   ~110px (80px min-height + 30px margin) before any data. On Rhythm — the
   app's reason to exist — the actogram gets roughly a quarter of the
   screen and floats in dead space.
3. **Accent monoculture.** `var(--sage*)` appears **54×**; the already-defined
   semantic hues are almost unused (asleep blue 2×, uncertain amber 3×,
   assistant purple 2×). One green does branding, buttons, focus, meters,
   chips, dots, and charts — so it stops meaning anything, and the page
   reads as "green everywhere" (the user's exact complaint).
4. **Hollow type scale.** 84 of ~113 font-size declarations are ≤13px
   (10px alone appears 31×), then the scale jumps to a 29–38px H1. There is
   no confident middle (15–22px) for data display; numbers that matter
   (drift, windows, confidence) render at label sizes.
5. **Token drift.** Six ad-hoc radii (3/4/6/8/9/11), pad values from 4 to
   48px with no scale, shadows on everything at equal elevation.

## 2. Refactor principles (de-vibecoding)

1. **One surface per screen; cards only for objects.** The screen itself is
   the surface; sections divide by rules and whitespace rhythm, not by
   floating tiles. Cards are reserved for things that *are* objects with
   lifecycle — a proposal, a sleep entry, an action card in chat. Shadows
   exist only at true overlay elevation (rail, dialogs, menus).
2. **Data-first density.** Kill the empty-tile pattern: a metric is a
   number+label row, not a card. Overview becomes a **status band** (phase
   state, time since wake, next windows — one dense strip) above a **large
   "today in your cycle" timeline**, with the trust-loop and quality rows
   compacted beneath. Fill-or-shrink rule: no container may be more than
   ~40% padding at rest.
3. **The actogram is the identity.** It is the one visual no other planner
   has — give it the hero budget everywhere it appears: full content width,
   taller day rows, the current cycle visually emphasized, and a compact
   "cycle strip" variant reused on Overview. Charts get vertical priority
   over chrome on every screen.

   The compact cycle strip shows the estimated waking span and predicted sleep.
   The exact useful-task window stays textual until the DTO exposes structured
   bounds; formatted prose is not parsed into a more precise chart claim.
4. **Semantic color, not brand color.** Sage retracts to two jobs: primary
   action and "awake" state. Sleep bands/forecasts move to the asleep blue
   family; uncertainty and caution live in amber; agent origin stays purple;
   reason chips and metadata go neutral (outline/ink). Rule of thumb: color
   answers "what state is this?", never "which app is this?".
5. **Type scale with a middle.** 11 / 13 / 15 base, 18 / 22 for data
   display (tabular numerals for times and durations), 28 for the page
   title (down from 38 — the H1 is not the content). Micro-caps labels
   (10px) survive only as table headers and kickers.
6. **Token discipline.** Radii: 4 (controls) / 8 (cards) / 12 (overlays).
   Spacing on a 4pt scale with named steps. Every component consumes tokens;
   no literal px colors/radii in component CSS.

## 3. Theme manager (the user-facing feature)

### Why this is a circadian feature, not a skin

Amber is a compatibility and accessibility preset for users who already
choose dark-amber eyewear or a blue-minimized display. It is **not** a
treatment recommendation. The AASM guideline makes population-specific,
mostly weak recommendations for selected circadian-disorder treatments and
does not establish amber lenses as standard N24SWD/DSWPD care
([guideline](https://pubmed.ncbi.nlm.nih.gov/26414986/)). Small randomized
amber-lens trials studied insomnia symptoms, not Non-24
([trial](https://pubmed.ncbi.nlm.nih.gov/29101797/)).

Lens transmission and display spectra vary by product. CSS cannot guarantee a
wavelength cutoff: it controls RGB subpixels, not emitted spectra. The preset
therefore makes the narrower engineering promise that its palette minimizes
the commanded blue channel and remains legible under a conservative simulated
dark-amber filter. Consequences for UI seen through many such lenses:

- Blue elements can become very dark; green may lose substantial luminance;
  white dims toward amber. Information must never depend on blue-vs-green.
- The highest through-lens contrast available is **bright amber/orange
  (≈590–610nm) on true black** — the classic amber terminal, which is why
  that aesthetic exists.

Define a simulated **through-lens luminance** heuristic for regression testing: `L' = 0.2126·R +
0.7152·(g·G) + 0.0722·(b·B)` with dark-amber transmission factors `g≈0.25,
b≈0.02`. This is not spectroscopy or clinical validation. The Amber preset
must hold **≥7:1 simulated through-lens contrast** for body
text and ≥3:1 for secondary text — automated in the existing contrast
regression test alongside the normal WCAG check (amber-on-black passes both:
#ffb000 on #000 is ≈11:1 unfiltered and ≈10:1 through-lens).

### Presets

| Preset | Base | Intent | Key rules |
|---|---|---|---|
| **Paper** | current light, refined per §2 | daytime default | unchanged semantics |
| **Dark** | current dark, refined | evening general | shadows off, borders carry structure |
| **Pitch black** | `#000` canvas, `#0a0a0a` surfaces | OLED, minimal photon flux, night logging | no shadows; hairline `#1c1c1c` dividers; desaturated ink `#d9dcd8`; accents dimmed one step |
| **Amber (glasses)** | `#000` canvas | compatibility for dark-amber eyewear; also a user-selectable blue-minimized display | long-wavelength-dominant RGB palette: text `#ffb000`, dim text `#b37c00`, action `#ff8c42`, danger `#ff5c33`; the token set minimizes the commanded blue channel, while confidence/status re-encode as luminance steps + the existing band *patterns* (solid/striped/dashed) |
| **High contrast** | dark-based | low-vision / prefers-contrast | pure `#fff` on `#000`, ≥7:1 everywhere, 2px focus rings, underlined links, patterns mandatory |

`Reduce stimulation` stays an orthogonal modifier (works with every preset),
as does the OS-follow Auto option. Existing `[data-theme]` token plumbing
extends from 2 values to 5 — the architecture already supports it; the work
is defining disciplined token sets, not re-plumbing.

### Rhythm-linked switching (circadian tie-in)

Opt-in rule, off by default: "switch to *Amber* starting N hours before my
predicted sleep onset; return to *Auto* after wake." This is the one theme
feature only ZeitBoard can do — the trigger is the estimator's forecast, so
it tracks the user's drift instead of a fixed clock. Honesty rules apply: if
the estimate is refused/empty, fall back to a fixed civil-time schedule (the
user sets it) and say so in Settings. Switching is a local, reversible
display action — it does **not** go through the approval queue (it is not a
schedule/health mutation; an ADR will record this boundary explicitly).

### Agentic surface

Theme state and the active rule become part of the agent-readable settings
projection ("amber mode is on until ~06:40 predicted wake"), and a voice
user may say "switch to amber mode" — allowlisted as a direct local display
action per the same ADR (reversible, non-health), with the audit line kept.
Everything else stays propose-only.

## 4. Slices

| Slice | Scope | Notes |
|---|---|---|
| **U-A Token consolidation** | radius/spacing/type-scale tokens; semantic color role reassignment (sage retracts; blue/amber/purple activate); dark-theme parity | pure refactor, contrast test must stay green |
| **U-B Density pass** | Overview status band + cycle strip; kill empty tiles; compact page headers; data-display type sizes; actogram hero budget on Rhythm | biggest visible payoff |
| **U-C Theme manager** | preset registry (5 presets + reduced modifier), Settings UI with live preview swatches, Pitch black + Amber + High contrast token sets, through-lens contrast test | ships the user-visible feature |
| **U-D Rhythm-linked switching + agent surface** | forecast-triggered preset rule with civil-time fallback; settings projection + allowlisted display action | needs the small ADR (direct-action boundary) |

Sequencing: U-A first (everything else builds on tokens), U-B and U-C can
interleave, U-D last. Each slice keeps the WCAG regression test green and
extends it (U-C adds the simulated dark-amber assertions; U-B adds a "no
container over 40% padding" review checklist item rather than an automated
rule).

## 5. Implementation audit (2026-07-18)

- **U-A delivered.** Shared spacing, radius, and type tokens now drive the
  reworked route styles; status colors have semantic jobs; obsolete Overview
  card rules were removed.
- **U-B delivered after structural remediation.** The initial pass changed
  CSS density but left the old metric-card composition in place. The follow-up
  rebuilt Overview as one surface with a dominant state band, source-matched
  cycle strip, three fact rows, confidence, conditional attention, and trust.
  Rhythm's actogram is a full-width visual rather than another generic panel.
- **U-C delivered.** Settings exposes Auto plus visual Paper, Dark, Pitch
  black, Amber, and High contrast choices with live swatches and an independent
  reduced-stimulation control. Token-level normal contrast, simulated
  dark-amber contrast, and blue-channel-limit checks cover the presets.
- **Architecture remediation delivered.** The former 2,512-line multi-screen
  module was split by route, reusable proposal/rhythm components were
  extracted, Wails lookup was centralized in the data layer, and repository
  lint now enforces those boundaries. See `frontend-architecture.md`.
- **U-D delivered (ADR-0021).** Rhythm-linked switching uses the structured
  forecast with an honest civil-time fallback. Appearance changes are direct,
  reversible local display actions; the agent-readable endpoint remains
  separately deferred as recorded by the ADR.

## 6. Acceptance

1. Overview at 1440×900 shows rhythm data above the fold occupying ≥70% of
   the content column; no tile is emptier than it is full.
2. Sage appears only as primary-action and awake-state color; sleep visuals
   are blue-family; a screenshot diff of Rhythm shows three distinguishable
   semantic hues plus neutrals.
3. All five presets pass the standard contrast regression; Amber and High
   contrast additionally pass the simulated through-lens assertion; Amber's
   computed token colors retain the existing blue-channel limit. No spectral
   cutoff or treatment effect is claimed from CSS values.
4. Pitch black emits no non-black canvas pixels at rest beyond hairlines and
   content ink.
5. Reduced stimulation composes with every preset; charts stay readable in
   all ten combinations (5 presets × reduced on/off) — screenshot matrix
   reviewed manually, patterns carry state everywhere hue cannot.

The structural acceptance check measured the 1440×900 Overview surface at
approximately 693px high (about 77% of the viewport) with one visible primary
container and no nested `.panel` or `.metric-card`. The Rhythm actogram measured
approximately 568px high at the same viewport with no generic panel above the
fold. Final verification commands and environment results are recorded in
`verification.md`.

## 7. Slice U-E (delivered 2026-07-22): chronological hover time probe

Every chronological surface answers "what exact time is under my cursor."
Hovering the actogram, the drift chart, the Overview cycle strip, or a
calendar timeline shows a **time probe**: a theme-token hairline at the
cursor's time position plus a small chip with the exact civil time in
tabular numerals (minute precision — the charts' native resolution).

### Interaction

- **Actogram (double plot):** cursor x maps through the row's 48 h scale;
  the chip reads `Sat Jul 18 · 03:24` — the *second* plot resolves to the
  next civil day, exactly as the double plot implies. Hovering a forecast
  row appends the qualifier `predicted`; the probe never turns a range into
  a point claim beyond the cursor position itself. (Since 2026-10-18 rows
  are days, holding both what happened and what is forecast, so the
  qualifier marks any time after now while the forecast is shown.)
- **Drift chart:** a vertical hairline snaps to the nearest cycle; the chip
  reads the cycle's date + observed onset (and fitted onset when they
  differ), e.g. `Jul 12 · onset 02:47 (fit 02:52)`.
- **Cycle strip / calendar:** same mapping at their own scales; the strip
  adds `~` before times inside predicted spans.
- The probe follows `pointermove`, disappears on leave, and renders on an
  overlay layer (no band re-render; CSS transform positioning only).
  Reduced stimulation keeps the hairline and chip but drops any transition.
- Touch (Android later): press-and-hold summons the probe; release hides.
- Keyboard/non-visual: the probe is a pointer affordance; exact values
  remain available in the existing sr-tables (per the visual-first stance,
  the probe adds precision for sighted users without becoming the only
  path). Focused-chart arrow-key stepping is a possible follow-up, not in
  scope.

### Data honesty requirement

The chip's time must come from **structured row data, never parsed labels**:
actogram/strip rows gain an ISO civil date (+ zone) in the DTO so
`timeAtCursor(x, row)` is arithmetic on real instants. Formatted prose is
not reverse-engineered (the §2.3 rule Codex's audit codified). Forecast
rows keep their `predicted` qualifier; zone is the row's own display zone.
The network-facing server/MCP projection remains an explicit allowlist rather
than serializing the full core presentation struct. It retains the ISO civil
date needed for chronology but excludes raw zone identifiers; synced clients
therefore do not invent a zone-dependent marker when that field is redacted.

### Acceptance

1. On each surface, a probe chip appears within one frame of hover and
   tracks the cursor at minute precision; values match the sr-table row for
   the same position.
2. Second-plot hours (24–48) resolve to the following civil day.
3. Forecast/predicted positions are qualified in the chip text.
4. Works in all five presets (chip uses paper/ink tokens; hairline uses the
   chart grid token) and under reduced stimulation (no motion).
5. No layout shift, no band re-render on pointermove (verified via React
   profiler or render counters in tests).

### Delivery evidence

- Core projection rows and the current-time marker carry validated ISO civil
  dates and row-specific IANA zones. Frontend normalization rejects missing or
  malformed local anchors; synced projections require civil dates while
  preserving the server/MCP zone redaction.
- Overview, actogram, drift, and calendar probes use one imperative overlay
  controller. CSS transforms move the hairline, activating one probe dismisses
  the prior probe, and React profiler tests show no pointer-move render.
- Actogram tests cover the 24–48 h following-day mapping and forecast
  qualification. Drift snaps to the nearest observed cycle and reports both
  observed and fitted onset when they differ.
- Runtime review covered 1440×900 and a 390×844 narrow override, edge chips,
  internal actogram scrolling, Paper, Dark, Pitch black, Amber, High contrast,
  and reduced stimulation. Paint containment and fixed-layout hidden tables
  prevent chart or screen-reader content from widening the narrow page.

## 8. Slice U-F (delivered 2026-07-22): residual ruled surfaces

The earlier `U-B delivered` label applied to Overview and the primary Rhythm
visuals, not to every route. U-F completed the residual structural remediation
identified by the follow-up audit:

- **Data Sources is source-first.** A two-column provenance ledger now precedes
  entry tools, reports current local/sync state, and points calendar ownership
  to the delivered Calendar workspace instead of calling it future work. Manual
  entry and contract import share one divided workspace; the sleep ledger stays
  ruled. There is no generic `.panel` wrapper in the route.
- **Sharing is honest and dense.** The route first says that no trusted view is
  being shared and that transport is not connected. Relationship templates are
  explicitly examples, not fake people or active links. A compact ledger and a
  guardrail column replace circular avatars and profile cards. Medication,
  diagnosis, raw activity, location, private calendar text, and rhythm-marker
  notes remain outside the trusted-link boundary.
- **Android sections are ruled, not card-wrapped.** Status, latest sleep,
  Health Connect, correction, medication, display, data-source, and privacy
  sections now use top/bottom rules with content-level spacing. The generic
  `Panel` composable is gone; primary actions retain the 48 dp Android target
  and other controls retain at least 44 dp. The large-width review also found
  and fixed the `fillMaxWidth().widthIn(...)` modifier ordering bug, so the
  intended 680 dp content cap now measures 2040 physical pixels at 480 dpi.
- **Narrow chrome is quiet.** Eight desktop route icons remain horizontally
  reachable below 700 px without exposing a browser scrollbar.

Repository UI lint now rejects a generic panel in Data Sources or Sharing,
rejects avatar/active-link presentation in the sharing preview, and rejects a
return of Android's generic `Panel` wrapper. Focused rendering tests verify
source-first ordering, truthful Calendar status, template semantics, and the
absence of the retired structures.

Runtime review covered the desktop routes at the native 1280x720 viewport and
390x844 in Paper, system Dark, Amber, and High contrast, with no page-level
horizontal overflow. An exact 1440x900 layout measurement also found no
overflowing main-content descendants. The named Pixel 10 Pro XL API 36.1
emulator covered all four routes in portrait and Settings at the large
landscape width after a fresh APK install; no app crash, ANR, clipping, or
obscured control was observed.

This closes the specifically recorded residual-surface slice. It does not claim
that deferred product capabilities are present: trusted-link transport,
Android sync and More destinations, tablet/fold two-pane navigation, and a
full TalkBack/screen-reader participant walkthrough remain separate roadmap
work.

## 9. Slice U-G (delivered 2026-07-22): proposal and compact-control density

A runtime follow-up found that U-F's residual-route closure did not cover two
shared desktop surfaces. Tasks nested a proposal card inside an approval card
and placed the related no-safe-window state in a separate card. Approvals
centered individually rounded proposal cards in an otherwise full-width queue.
At 390x844, the first Tasks proposal measured 431px high and the two Approvals
proposals measured 355px and 331px. The phone-width Settings appearance picker
also consumed 821px before any other setting. Finally, the icon-only narrow
navigation hid its text labels from the accessibility tree.

The follow-up applies the same one-surface rule to these shared components:

- Approvals is one bounded queue with ruled proposal rows. Origin retains a
  semantic edge color, confidence is written as text as well as a three-part
  meter, reasons are neutral inline facts rather than boxed chips, and actions
  occupy a dedicated column on wide screens or one compact row on narrow
  screens.
- Tasks keeps the current proposal and the related not-proposed explanation in
  one approval surface. Approvals renders no-safe-window tasks as a ruled
  title/reason/next-action ledger without adding punctuation to backend copy.
- The phone appearance selector uses a two-column compact preview grid while
  preserving every preset's hint and radio semantics. Its measured height is
  347px at the same narrow viewport.
- Every primary-navigation link now has an explicit accessible name even when
  its visible label is hidden; the Approvals name includes the current pending
  count. Native hover titles identify compact desktop-rail icons.

After the change, the first Tasks proposal measured 299px high, the two
Approvals rows measured 220px and 217px at 390x844, and the same rows measured
144px and 143px at 1440x900. Both viewports retained zero page-level horizontal
overflow. The named Pixel 10 Pro XL emulator was rebuilt and rechecked across
all four portrait routes plus large-width Settings; this slice changes no
Android source.

## 10. Slice U-H (delivered 2026-08-08): navigation consolidation

From the 2026-08-04 UI guideline review
([disposition](ui-guideline-review-2026-08-04.md), finding 6). The desktop
exposes eight equal-weight primary destinations plus Settings and the assistant
rail. That is too much undifferentiated navigation for someone operating under
fatigue, which is the condition the product is for.

Target shape: **Home, Plan, Rhythm, Log, Sharing**, with Data Sources, Reports,
Settings, Assistant, and Help in a utility group.

- **Plan** absorbs Calendar, Tasks, and Approvals as tabs. Approvals keeps a
  pending badge rather than a permanent destination — it is empty most of the
  time, and a destination that is usually empty trains people to skip it.
- **Log** absorbs sleep/wake, medication, context markers, and corrections.
- **Rhythm** keeps actogram, drift, and sources as tabs, with statistics behind
  a details disclosure.

**Inherited from ADR-0034 (2026-08-08).** The operational view landed on
Overview rather than as a ninth destination, precisely to avoid widening the
navigation this slice is meant to narrow. It replaced Overview's "useful task
window" tile, which it subsumes. When U-H lands, Overview becomes **Home** and
the view goes with it; it is the answer to "what is my day", not "what is
booked", so it does not belong under Plan.

Sequencing note: this is deliberately *not* bundled with a correctness change.
It touches every screen module, the UI-standards lint, and most of the frontend
suite, and mixing it with a behavioural fix would make both harder to review.

Not in scope: full user rearrangement of navigation, which the guideline also
advises against, and the pinnable secondary destination, which is declined until
this slice settles the shape.

### What shipped

**Five primary destinations, one utility group.** `Home · Plan · Rhythm · Log ·
Sharing` in the primary rail; `Data Sources · Settings` in a ruled utility group
in the sidebar footer; the assistant stays the existing toggle. The count is
enforced by the UI-standards lint, because nothing else stops a ninth
destination arriving one merge at a time.

**Plan** hosts Calendar, Tasks and Approvals as tabs, and carries the pending
count on the destination itself so it is visible from anywhere. Approvals is no
longer a permanent destination that is empty most of the time.

**Log** hosts Sleep, Medications and Context. The sleep log — entry form,
correction history, suppression, erasure — moved out of Data Sources into
`components/SleepLogPanel.tsx`, which also took a 593-line screen down to 68.
Context markers moved off Rhythm; their state moved to
`state/rhythmMarkers.ts`, so Rhythm can still *read* them for the actogram
overlay without owning the editing.

**Rhythm** kept Actogram, Drift and Sources and lost Context.

**One tablist, not three.** `components/ScreenTabs.tsx` carries the roving
tabindex and the arrow/Home/End handling that three hand-rolled copies would
have drifted on. Tabs are part of the address (`#/plan/tasks`, `#/log/context`),
so a reload or a bookmark lands where it did.

**Current routes only (2026-09-21).** Following the owner's pre-release direction,
ADR-0046 removes the six old destination aliases and their lint requirement. Use
`#/home`, `#/rhythm`, `#/plan/calendar`, `#/plan/tasks`, `#/plan/approvals`, and
`#/log/medications`; unknown routes fall back to Home.

**A screen inside a tab gives up its heading and keeps its controls.**
`PageHeader` gained a `panel` level: the tab already names the view and labels
the panel, so an `<h2>` repeating it is noise — but Calendar's date controls and
Medications' status cluster are not noise, and dropping the header outright
would have taken them.

### One defect this found

Hiding `.sidebar-footer` at the narrow breakpoint had always been harmless
because Data Sources was a primary destination. Moving it into the utility group
stranded it and Settings on any window under 700px. Caught in the running app
rather than by any test, fixed by keeping the footer and laying the utility
group out horizontally, and pinned by a lint rule that was checked to fail
before it was checked to pass.

### Not done

**Reports and Help are not in the utility group**, because neither exists as a
destination: the clinician report is a panel inside Medications, and there is no
help content to link to. Adding empty destinations to match a target list would
be the opposite of this slice.

**Statistics behind a details disclosure on Rhythm** is not done; the Sources
tab is unchanged apart from losing its neighbour.

---

## 11. Home surface spacing pass (2026-08-08)

A review of the delivered Home screen found eight spacing defects, all measured
in the running app rather than eyeballed. Six were introduced by the operational
view (§ADR-0034) or exposed by it; two predated both.

| # | Defect | Measured | Fix |
|---:|---|---|---|
| 1 | **Two left edges down the page.** Every section carries a full-bleed rule, so the rules lined up and the content did not. | The outlook's content sat 1px from the surface edge; everything else 25px | One content column: `--space-6` wide, `--space-5` narrow, everywhere |
| 2 | **A 4px stagger above it.** The status header and cycle strip were inset `--space-7`, the facts and evidence row `--space-6` | 29px vs 25px | Same content column; `--space-7` no longer appears in a Home padding |
| 3 | **A third of the facts row was blank.** The outlook took over the "useful task window" tile and left a hard three-column grid holding two, with the divider stopping two-thirds across | 359px of 1076px empty | `repeat(auto-fit, minmax(min(240px, 100%), 1fr))` |
| 4 | **The timeline's day labels never rendered.** They were positioned below the track, inside the `overflow: hidden` that keeps the bands square-cut | Label top == track bottom, clipped | Labels moved to an unclipped sibling axis |
| 5 | **Section headings ran together.** A baseline flex row put kicker, heading and description on one line: "REACHING PEOPLE Office hours Typical office hours, Monday to Friday…" | 15px tall for a three-part heading | Stacked, like every other section heading |
| 6 | **The legend summary was flung to the far end of the row** by `margin-inline-start: auto` | 608px between the swatches and the sentence about them | Its own line under the keys |
| 7 | **A double rule and a doubled list rule.** `.overview-facts` border-bottom met `.outlook` border-top in a different grey; the first `li` of each list added another under its heading | Two adjacent 1px lines, `rgb(37,45,42)` then `rgb(59,69,65)` | One rule each |
| 8 | **The evidence row wrapped.** Five children in a four-column grid put "Why this estimate?" on a row of its own | 124px for a 78px row | A fifth column |

Two related tidies came with them: the office list's status icon was the only
one of the three lists to have one, so three sibling lists started their text at
two different left edges — the status now colours the day label instead; and
`.overview-quality`'s 120px first column could not hold the words "Estimate
quality".

**Guard.** `scripts/lint-ui-standards.mjs` now fails if a Home surface
stylesheet insets a section by `--space-7`, which is the exact shape of defects
1 and 2. It was checked to fail before it was checked to pass.

---

## 12. Reported-defect pass (2026-08-08)

Four reports from using the built app, each reproduced and measured before it
was touched.

**Sections ran together.** Not a Home problem — a token problem. The section
rules were shipping at **1.09–1.17:1** against the surface they divide, in
*every* everyday theme; only the High-contrast preset had a visible rule. The
Home screen is one continuous surface split by those rules, so it showed there
first. `--divider` and `--line` are now ≥1.4:1 against both `paper` and
`canvas` in all five presets, and `contrast.test.ts` asserts that floor so a
future palette edit cannot make them vanish again.

**The Rhythm page was sometimes a block of solid colour.** The actogram panel
reserved `min-height: 540px` in `rhythm.css` and `560px` in `styles.css` — two
different numbers for one panel, in two files — while its content is 419px. The
remainder was empty surface. Both reservations are gone; the panel is as tall as
what is in it.

**The actogram had a scrollbar over its own labels.** `overflow-x: hidden` with
a visible `overflow-y` makes the used `overflow-y` **auto** (CSS Overflow 3
§3.3), so the panel had quietly become a scroll container and painted a 15px
scrollbar across the confidence label at the end of every row. `overflow-x:
clip` contains the same nested chart overflow with no such side effect. The
existing lint rule that pinned `hidden` now pins `clip`.

The chart also scrolled sideways: its row grid declared `min-width: 760px` while
its own columns needed `64 + 620 + 76 + 2×12 = 784px`, inside a 748px pane. The
declared minimum was never the real one. Columns reduced; both scrollbars gone.

**The assistant toggle sat on top of page content.** It is absolutely positioned
at the top-right of the content pane with no `z-index`, spanning y 22–54px,
which is exactly where every page header puts its status cluster and controls —
those start at 38px. The header now reserves the corner, and the lint requires
it to keep doing so.

### One report that did not reproduce

"Text overlaps at certain scales" was checked with a pairwise overlap detector
over every visible leaf text node, across all ten routes, at 760 / 885 / 1045 /
1120px and at root font sizes of 16 / 20 / 24px. **One** real overlap turned up:
the Sharing relationship table declared a 524px minimum inside a 439px column
and painted 61px over the guardrail list beside it, between roughly 980 and
1100px. Fixed by lowering the row minimums so the long cell wraps, and by
raising the stacking breakpoint to 1100px.

An earlier run of the same detector reported six overlaps on Home. They were
phantoms: a closed `<details>` still returns a non-zero `getBoundingClientRect()`
in Chrome even though `::details-content` is not painted. The detector now
filters on `checkVisibility()`. Worth recording because the first result looked
like a bug and was not one.


---

## 13. Streamlining pass (2026-09-24)

By this point every function the app needed was there, but using it meant
reading. A review of each screen in the running app, against a disposable
synthetic profile, found the same four patterns on almost every page:

1. **The routine act was the least visible thing on the page.** Log led with a
   four-field form. Recording a dose meant choosing from a list, checking a
   pre-filled time and zone, and pressing a button named after a radio choice.
   Accepting a new task's suggested time was on a different tab from the task.
2. **Prose stood in for hierarchy.** A kicker, a heading, a description and a
   paragraph of rules sat above most sections. Settings had nine sections on one
   page. The two medication safety notices took a panel each on every visit.
3. **Absolute timestamps where relative ones read at a glance.** "Thu Sep 24,
   5:30 PM EDT to Thu Sep 24, 5:50 PM EDT", where "Tonight 5:30 – 5:50 PM" says
   the same.
4. **Precision the model does not have.** High / Medium / Low appeared on every
   actogram row, table row and proposal card, though ADR-0022 measured the
   buckets inverted: "high" hit 61%, "medium" 81%.

| Screen | Before | After |
|---|---|---|
| Home | Status, a cycle strip, a facts grid and lists repeating the timeline | Three questions answered once: where you are now, when the next sleep is likely, what needs you. The outlook carries reachable hours and events as rows on one axis |
| Plan › Tasks | Tasks, Approvals and Calendar tabs; the first suggestion repeated under "Proposed times" | Add, decide, list, history on one page. Each task shows the time accepted for its current version |
| Plan › Calendar | The board beside a 272px column of import forms, clipped at ordinary widths; bands too faint to see | The board across the page with the outlook's three states, a now line, and the waking stretch under way. Calendars moved to Data Sources |
| Log › Sleep | Form first; three full-size buttons on every night | Quick buttons first; one line per night with quiet Edit / Exclude / Delete |
| Log › Medications | Two columns; two notice panels; a 14-row table with a "DST handling" column | One-tap Taken / Skipped for each medication; one column; one compact notice band; the schedule check folded |
| Log › Context | Form first, then a paragraph of rules | The markers first; the rules in one line |
| Rhythm | Description, banner and Refresh; "Imported sleep" on every bar; a confidence column | The chart |
| Data Sources | "Provenance", "contract-shaped JSON", "append-only transaction" | Connected, Calendars, Import |
| Sharing | Four guardrails always expanded; "Turn on backend sync in Settings" as text | "Set up sync" as a link; the guardrails as one line that opens; what never goes into a link stays visible |
| Settings | Nine sections on one page | Five tabs, each addressable (`#/settings/sync`) |

**What did not relax.** Charts keep their visual language, and Home and the
calendar now draw the same three states for the same hours. Every consent,
safety and privacy statement is still present; some now fold behind a one-line
summary that states the rule. Destructive actions keep typed confirmation. The
five primary destinations are unchanged, and the old addresses redirect again.

**Defects found by using the app.** Home listed every fixed event as "Untitled
event". The first night of the outlook had no onset band. The planner suggested
overlapping and already-started blocks (fixed under C2). Today's calendar row was
blank from now until the night's onset band. At 3 AM, Home offered only a waking
window under the title "Next sleep". The ZeitBoard placements calendar read "Dec
31, 1969 to Dec 31, 9999". A calendar "Remove" button had no style at all. The
task list did not follow an accept or undo made directly above it. The legacy
addresses documented in `verification.md` had stopped redirecting. Each fix has a
regression test that was checked to fail first.

**Guards.** `lint-ui-standards.mjs` requires Plan › Tasks to compose the
decision queue, forbids the old Approvals screen, requires Home's outlook, quick
log and needs-you surfaces, restores the legacy-route check, and still holds the
double plot to its 760px readability floor.

## 14. Almanac redesign (2026-09-25)

Every earlier pass changed spacing and wording and kept the look: cards inside
cards, a tinted pill around any word that was a state, and a coloured bar down
the left of almost every block. That look reads as generated, and adjusting it
never removed it. This pass replaces the visual layer instead.

Four directions were sketched against one synthetic moment (Thursday 4:10 PM):
**Ledger** (dense rows), **Dial** (the day as a 24-hour clock face), **Almanac**
(an editorial page led by a sentence) and **Week** (calendar-native). The owner
chose the Almanac for the desktop Home, the Dial for the Android home screen,
and the Week board for arranging a plan. All three are one design system laid
out three ways.

### The system

- **Paper and ink.** A warm paper (`--canvas #f2eee5`) and ink (`#221f1a`),
  hairlines in `--divider`, and one bright colour, the vermilion `--accent`,
  kept for now and for counts. The rhythm keeps its meaning colours: likely
  asleep in the sleep blue, the boundary the model cannot place hatched, likely
  awake left as paper. Ink, Black, Amber and High contrast are the same page at
  night; the contrast guard (`src/theme/contrast.test.ts`) still holds each pair.
  *(ADR-0086, 2026-12-23: the sleep blue is two, a strong one for sleep that
  happened and a faint one for the forecast.)*
- **Two faces, bundled.** Newsreader for reading and Public Sans for controls,
  both variable and under the SIL Open Font License, shipped with each app and
  never fetched. The desktop carries Latin and Latin Extended WOFF2 (about
  555 KB) and lets Newsreader's optical-size axis pick the display cut for large
  text. Android carries the TTFs (about 1.1 MB) and asks for the display cut in
  its display styles. Characters outside the bundled ranges fall back to the
  system serif and sans. *(ADR-0087, 2026-12-23: the heading's name is drawn, not
  typed, with the mark beside it.)*
- **No cards, pills, stripes or shadows.** Radii are 0. A section is a
  small-capital title over an ink rule; an entry is a serif title with a
  sentence under it; a state is a word in small capitals whose colour is the
  only emphasis; a count is an italic numeral in the accent. Buttons are
  square: framed in ink, solid for the primary, and an underlined word for
  actions inside a row.
- **Sheets, where text would float.** A note, a set of choices, a form that
  folds out, a group of settings and a message about the data stand on a
  sheet: flat paper with a hairline edge, square, never nested. Without them,
  that text sat loose on the page with nothing to read it against.
  *(ADR-0086: settings are rows, not sheets.)*
- **Notes close for good.** An explanation that is useful once is a note with an
  × in its corner. Closed notes are listed in Settings › Display, one place to
  show them again, singly or all at once; they are remembered on this computer.
  A consent disclosure, a warning before deleting, what a share link reveals
  and anything else a decision depends on is not a note and never hides.
  *(ADR-0085, 2026-12-23: nine of the ten notes explained the page they stood on
  and are gone. Home's list of what else to set up is the one left.)*

### Three layouts

| Surface | Layout |
|---|---|
| Desktop Home | A masthead replaces the sidebar. The page leads with a sentence ("You have been awake for about 8 hours. Sleep is likely to begin between 11:30 PM and 1:35 AM tonight…"), the Record buttons beside it. The next three days are Fig. 1. Three columns follow: *Waiting on you* (suggestions decided in place), *In the diary* (events, accepted times and doses by day, read from the calendar so they stay listed while the forecast is withheld) and *Doses and notes*. |
| Plan › Week | Replaces Plan › Calendar (old addresses redirect). Days are columns on one vertical clock, one, four or seven at a time. Recorded sleep is painted behind the past and the forecast from now on; past the last forecast band the page is shaded. Events are quiet filled blocks (solid ink until ADR-0086), accepted times framed in ink, suggestions dashed in the accent with their decision on the block, or opened under the board with their reasons. Doses are marked at their times. When the records are too old for Home to draw a forecast, the board says the bands come from the last estimate. |
| Android Now | The day as a 24-hour dial, midnight at the top: the next 24 hours as the outer ring, the last seven recorded nights stepping inwards, now as the accent hand. The centre says how long you have been awake only while the records are current; otherwise it gives the last recorded wake. The desktop's sentence sits under the dial. Tabs are words: Now, Plan, Log, Doses, Settings. |

The other desktop screens (Log, Rhythm, Sharing, Data Sources, Settings, the
assistant) are set in the same language. Their content and controls are
unchanged. The Android sample data is now drawn around the day the app is
opened, so a new install's dial shows a night ahead rather than an empty ring.

### A second pass: loose text and long explanations

Reviewed in the running app after the first pass, the page had text that
floated, with no ground or edge to read it against, and explanations repeated on
every visit. Nine explanations became notes (the forecast's basis on Home,
keeping one version of a task, medication logging, context markers, how
corrections work, calendars, importing, and how a share link works). Duplicates
went: the markers header now counts markers instead of restating the note, and
the Week board's stale warning is one sentence. The task-conflict versions
became framed choices, outlined in ink when chosen; forms that fold out, the
settings groups and the Week board's warnings sit on sheets; and every fold
uses one drawn triangle.

### Guards

`lint-ui-standards.mjs` now fails on a side border or inset shadow wider than
1.5px, a pseudo-element painted as a narrow full-height bar, and any pill radius,
in every stylesheet. It requires the assistant toggle in the masthead and keeps
the utility links reachable on a narrow window. The rules that assumed the
sidebar are gone.

### Not done

- ~~The Android dial has no plans ring.~~ Done 2026-09-26 (ADR-0047): accepted
  times sync as placement records, and the dial draws the next day's as a thin
  ink ring inside the forecast. Imported calendar events still stay on the
  desktop.
- ~~Android follows the Paper palette only.~~ Done 2026-09-25: Android follows
  the system into Ink, the desktop's dark theme. The screens' colour names read
  the palette in force, and the window, system bars and their icons switch with
  it, so there is no light flash at launch.
- The Week board does not move blocks by dragging. Accepting, declining and
  opening a suggestion work on the board; rescheduling still goes through Tasks.

### The availability portal joins the design, 2026-09-26

The visitor-facing portal was still in the style the owner rejected: rounded
cards, a coloured stripe down the status card with a gradient glow, a pill
badge and rounded green buttons in the system sans. It now follows the same
rules as the apps. A small-capital masthead reads "Availability" (no product,
no person). The status leads as a serif sentence with its freshness under it,
the stale case in the accent. Fig. 1 draws the likely waking windows as ink
bands on three days' rows with the present as an accent line and time past the
estimate shaded, and the windows follow as entries with "now" as a small-
capital word. Forms use small-capital labels, square fields and a solid
button; the accuracy qualifier and notice stand on a sheet. The page follows
the visitor's system into the Ink palette at night.

### One vocabulary and one loading state, 2026-09-26

A walk through every screen of the real app, against a disposable profile
with six weeks of synthetic nights, found the same act named differently and
the same state shown differently from screen to screen.

- **Deciding.** Home said Accept and Decline, Plan said Accept proposal and
  Reject proposal (in the other order), visitor requests said Accept this
  block. Every decision is now Accept then Decline, each button named for what
  it decides, and the announcement says Accepted or Declined
  (`data/decisionWords.ts`). The visitor card uses the same heading and
  actions as the others.
- **Deleting.** Six hand-built confirmations used Erase, Permanently erase,
  Erase record and Delete, with the typed word and the button order varying.
  One `ConfirmDelete` now asks the same way everywhere: a question, what is
  lost, the gentler option where there is one, "Type DELETE to confirm", then
  the action beside Keep it. A calendar asks for REMOVE and a share link for
  its id, in the same layout. Medication records say Edit and Delete like
  sleep nights, and every row's buttons are named for their record.
- **Loading.** Rhythm opened on "Your records could not be read" and "Rhythm
  unavailable", and the sleep log on "No sleep entries yet", until the first
  read returned; Sharing and file protection briefly said to open the desktop
  app. `useLoaded` gives every view one rule: until the first read settles the
  view says "Reading your records…", which is neither empty nor unavailable.
- **Rhythm.** The Sources tab's sample-only panels (raw codes such as
  CONFLICTING_OBSERVATIONS, action chips run together) are gone; the preview
  shows the same panel as the app. A refusal is explained where the chart would
  be, in the words Home uses, never as the estimator's code. Tabs are part of
  the address like Plan's and Log's. The drift chart's dates were laid in a
  fixed six-column grid, so six weeks stacked four deep; its hour labels were
  spread evenly but its gridlines were not; and its points were drawn as
  ellipses. Dates are now placed under their points (at most seven), hours are
  whole and level with their lines, and points are round.
- **Small things.** Legends are in sentence case with a real key for now;
  separators are the middle dot (medication details said "tablet - 0.5 mg");
  the Context tab no longer says it is empty twice or offers to export
  nothing; the assistant points to Settings › Sync, the name of the tab; the
  navigation no longer shifts between short and long pages; the self-signed
  TLS checkbox is a checkbox again.

## 15. Rows, and one meaning for a colour, 2026-12-23

The owner found the assistant too busy and the screens too full of prose, asked for sketches of what was weak,
and chose from them. What changed and why is in [ADR-0085](decisions/0085-screens-say-only-what-is-needed.md)
and [ADR-0086](decisions/0086-one-row-for-one-thing.md).

| Page       | Before                                    | Now                                          |
| ---------- | ----------------------------------------- | -------------------------------------------- |
| Every page | a title, a rule, a row of tabs, a rule    | the title and its tabs on one line           |
| Home       | seven controls for a status               | one line that opens them                     |
| Plan       | three lines and two buttons a suggestion  | one row, in the columns of the task list     |
| Log        | two lines and four buttons a night        | one row with a bar for when it fell          |
| Doses      | a table, edited at its foot               | rows under their day, edited where they are  |
| Settings   | boxes, each with its own Save             | rows, in force when ticked                   |
| Phone      | four full-width status buttons, no bars   | a row for each thing, and the log's bars     |

**Left open.** Both need more work, and the owner put them off: Home led by three figures (awake for, sleep
likely, wake likely) in place of its sentence, and Rhythm on one page without tabs. Three questions have no
answer yet: whether Data Sources belongs in Settings, whether small capitals suit tired eyes, and whether the
assistant's menu should choose the model too.
