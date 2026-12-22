import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import App from "./App";
import { AppearanceProvider } from "./theme/AppearanceProvider";

beforeEach(() => {
  window.location.hash = "#/home";
  localStorage.clear();
  document.documentElement.removeAttribute("data-theme");
  document.documentElement.removeAttribute("data-reduced");
  delete (globalThis as { go?: unknown }).go;
  const metaTheme =
    document.querySelector('meta[name="theme-color"]') ??
    document.head.appendChild(document.createElement("meta"));
  metaTheme.setAttribute("name", "theme-color");
  metaTheme.setAttribute("content", "#f3f0e9");
});

// The log reads a page at a time; these tests fit on one.
function onePage(log: { status: string; empty: boolean; message: string; entries: unknown[] }) {
  return { ...log, total: log.entries.length, page: 0, pageSize: 50 };
}

describe("desktop navigation", () => {
  // Each destination's screen loads on demand, which under a full parallel
  // run can take longer than the default second.
  it(
    "opens a new destination at its top with focus inside it, but not a tab",
    { timeout: 15_000 },
    async () => {
      window.location.hash = "#/plan/tasks";
      const scroll = vi.spyOn(window, "scrollTo");
      render(<App />);
      await screen.findByRole("heading", { level: 1, name: "Plan" }, { timeout: 5_000 });
      expect(scroll).not.toHaveBeenCalled();

      fireEvent.click(await screen.findByRole("tab", { name: "Week" }, { timeout: 5_000 }));
      await screen.findByRole("tab", { name: "Week", selected: true });
      expect(scroll).not.toHaveBeenCalled();

      window.location.hash = "#/rhythm";
      await screen.findByRole("heading", { level: 1, name: "Rhythm" }, { timeout: 5_000 });
      expect(scroll).toHaveBeenCalledWith(0, 0);
      expect(screen.getByRole("main")).toHaveFocus();
      scroll.mockRestore();
    },
  );

  it("skips to the active view without changing its route", async () => {
    window.location.hash = "#/plan/tasks";
    render(<App />);
    await screen.findByRole("heading", { level: 1, name: "Plan" });
    fireEvent.click(screen.getByRole("link", { name: "Skip to content" }));
    expect(window.location.hash).toBe("#/plan/tasks");
    expect(screen.getByRole("main")).toHaveFocus();
  });
  // Slice U-H: five primary destinations and a separate utility group. Eight
  // equal-weight entries was too much undifferentiated navigation for someone
  // operating under fatigue, and the count is the whole point of the change.
  it("offers five primary destinations and keeps utilities apart", () => {
    render(<App />);
    const navigation = screen.getByRole("navigation", { name: "Primary navigation" });

    expect(within(navigation).getAllByRole("link")).toHaveLength(5);
    for (const label of ["Home", "Plan", "Rhythm", "Log", "Sharing"]) {
      expect(navigation).toHaveTextContent(label);
    }
    // The pending count rides on Plan rather than on a destination that is
    // empty most of the time.
    expect(screen.getByRole("link", { name: "Plan, 2 pending" })).toBeVisible();

    const utilities = screen.getByRole("navigation", { name: "Settings and sources" });
    for (const label of ["Data Sources", "Settings"]) {
      expect(utilities).toHaveTextContent(label);
    }
    expect(screen.getByText("Sample data")).toBeVisible();
  });

  it("opens the tab named in the address", async () => {
    window.location.hash = "#/log/medications";
    render(<App />);
    expect(await screen.findByRole("heading", { level: 1, name: "Log" })).toBeVisible();
    expect(screen.getByRole("tab", { name: /Medications/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });

  // Home answers three questions once each: the current state, when the next
  // sleep is likely, and what needs you. It used to answer them several times
  // over across nine sections and two timelines.
  it("renders Home as an almanac page: a sentence, one figure and three columns", () => {
    const { container } = render(<App />);

    // The state is said in a sentence, not a status tile.
    expect(container.querySelector(".lead")?.textContent).toMatch(/awake|Sleep is likely/);
    expect(screen.getByRole("heading", { name: /The next three days/ })).toBeVisible();
    for (const title of [/^Waiting on you/, /^In the diary/, /^Doses and notes/]) {
      expect(screen.getByRole("heading", { name: title })).toBeVisible();
    }
    // One timeline: the 24-hour strip that restated it is gone, and so are
    // the metric cards and the status tile.
    expect(container.querySelectorAll(".outlook-timeline")).toHaveLength(1);
    expect(container.querySelector(".cycle-strip")).toBeNull();
    expect(container.querySelector(".metric-card")).toBeNull();
    // The event that lands in predicted sleep is marked on the figure.
    expect(container.querySelector('.outlook-event[title^="Sample appointment"]')).not.toBeNull();
  });

  // Decisions sit directly under the tasks they are about. They used to be a
  // separate Approvals tab, so a task was added on one tab and its time
  // accepted on another.
  it("shows each suggested time with explicit actions beside the tasks", async () => {
    window.location.hash = "#/plan/tasks";
    const { container } = render(<App />);

    expect(await screen.findByRole("tab", { name: /Tasks/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.queryByRole("tab", { name: /Approvals/ })).toBeNull();
    expect(screen.getByRole("heading", { name: /Needs your decision/ })).toBeVisible();
    expect(screen.getByText("Email Dr. Okafor")).toBeVisible();
    expect(screen.getAllByRole("button", { name: /^Accept the suggested time for/ })).toHaveLength(
      2,
    );
    expect(screen.getAllByRole("button", { name: /^Decline the suggested time for/ })).toHaveLength(
      2,
    );
    expect(container.querySelectorAll(".decision-queue .proposal-card")).toHaveLength(2);
    expect(container.querySelector(".proposal-stack > .panel")).toBeNull();
    // No filter chips: every origin is listed together.
    expect(screen.queryByRole("group", { name: "Filter approvals" })).toBeNull();
  });

  it("keeps suggestions and tasks without a safe time in one list", async () => {
    window.location.hash = "#/plan/tasks";
    const { container } = render(<App />);

    expect(await screen.findByText("Call service provider")).toBeVisible();
    expect(container.querySelector(".decision-queue .proposal-card")).not.toBeNull();
    expect(container.querySelector(".decision-queue .unplaced-list")).not.toBeNull();
  });

  it("approves a suggestion, updates the queue and badge, and supports undo", async () => {
    window.location.hash = "#/plan/tasks";
    render(<App />);

    // The count appears on the Plan destination, so it is visible from
    // anywhere, and on the Tasks tab once you are here.
    const navigation = () => screen.getByRole("navigation", { name: "Primary navigation" });
    const accepts = await screen.findAllByRole("button", {
      name: /^Accept the suggested time for/,
    });
    expect(accepts).toHaveLength(2);
    expect(within(navigation()).getByRole("link", { name: "Plan, 2 pending" })).toBeVisible();

    fireEvent.click(accepts[0] as HTMLElement);
    expect(screen.getAllByRole("button", { name: /^Accept the suggested time for/ })).toHaveLength(
      1,
    );
    expect(within(navigation()).getByRole("link", { name: "Plan, 1 pending" })).toBeVisible();

    fireEvent.click(screen.getByText(/Past decisions/));
    expect(screen.getByText("Email Dr. Okafor")).toBeVisible();
    expect(screen.getByText("accepted")).toBeVisible();

    // Named for what it undoes: the confirmation toast has its own Undo.
    fireEvent.click(screen.getByRole("button", { name: "Undo your answer on Email Dr. Okafor" }));
    expect(screen.getAllByRole("button", { name: /^Accept the suggested time for/ })).toHaveLength(
      2,
    );
  });

  it("says so plainly once every suggestion is decided", async () => {
    window.location.hash = "#/plan/tasks";
    render(<App />);

    fireEvent.click(
      (
        await screen.findAllByRole("button", { name: /^Accept the suggested time for/ })
      )[0] as HTMLElement,
    );
    fireEvent.click(
      screen.getAllByRole("button", { name: /^Decline the suggested time for/ })[0] as HTMLElement,
    );

    expect(screen.getByText(/Nothing is waiting for you/)).toBeVisible();
    expect(screen.queryByRole("button", { name: /^Accept the suggested time for/ })).toBeNull();
  });

  it("switches rhythm tabs between actogram and source review", async () => {
    window.location.hash = "#/rhythm";
    render(<App />);

    expect(await screen.findByRole("heading", { name: "Rhythm" })).toBeVisible();
    // Actogram is the default tab; correction/source review lives under Sources.
    expect(
      await screen.findByRole("heading", { name: "Your sleep, night by night" }),
    ).toBeVisible();
    expect(
      screen.getByText("Each forecast sleep is a range, and the range grows with distance."),
    ).toBeVisible();
    expect(screen.getByLabelText("Show forecast")).not.toBeChecked();
    expect(
      screen.queryByRole("img", {
        name: "Likely sleep: Jun 18, 11:21 PM at the earliest to Jun 19, 5:27 AM at the latest, 6 hr 6 min range, Forecast, 3 sleeps ahead",
      }),
    ).toBeNull();
    fireEvent.click(screen.getByLabelText("Show forecast"));
    expect(
      screen.getByRole("img", {
        name: "Likely sleep: Jun 18, 11:21 PM at the earliest to Jun 19, 5:27 AM at the latest, 6 hr 6 min range, Forecast, 3 sleeps ahead",
      }),
    ).toBeVisible();
    expect(screen.queryByRole("heading", { name: "What the forecast uses" })).toBeNull();

    fireEvent.click(screen.getByRole("tab", { name: "Sources" }));

    // The tab is part of the address, and Sources shows the log's own
    // composition even in the preview: there is no synthetic conflict showcase.
    expect(await screen.findByRole("heading", { name: "What the forecast uses" })).toBeVisible();
    expect(window.location.hash).toBe("#/rhythm/sources");
    expect(screen.queryByText("Wearable sleep overlaps desktop activity")).toBeNull();
    expect(screen.queryByText(/conflicting_observations/i)).toBeNull();
  });

  it("appends and permanently erases context through the real desktop bridge", async () => {
    window.location.hash = "#/rhythm";
    const marker = {
      markerId: "marker_local_01",
      kind: "travel",
      kindLabel: "Travel or a new time zone",
      startAt: "2026-07-22T13:00:00Z",
      zoneId: "America/New_York",
      civilDate: "2026-07-22",
      hour: 9,
      startLabel: "Jul 22, 2026, 9:00 AM",
      rangeLabel: "Jul 22, 2026, 9:00 AM onward",
      note: "Arrival context",
      recordedLabel: "Jul 22, 2026, 12:00 PM",
    };
    const empty = {
      status: "empty",
      empty: true,
      message: "No context markers yet.",
      markers: [],
      fixtureMode: false,
      updatedLabel: "Updated Jul 22, 12:00 PM",
    };
    const ready = {
      status: "ready",
      empty: false,
      message: "1 self-reported context marker. It does not establish cause.",
      markers: [marker],
      fixtureMode: false,
      updatedLabel: "Updated Jul 22, 12:00 PM",
    };
    let current: typeof empty | typeof ready = empty;
    const add = vi.fn(async () => {
      current = ready;
      return current;
    });
    const erase = vi.fn(async () => {
      current = empty;
      return current;
    });
    (globalThis as { go?: unknown }).go = {
      main: {
        App: {
          GetRhythmMarkers: async () => current,
          AddRhythmMarker: add,
          DeleteRhythmMarker: erase,
        },
      },
    };
    window.location.hash = "#/log/context";
    render(<App />);
    expect(await screen.findByText("Nothing noted yet")).toBeVisible();

    fireEvent.change(screen.getByLabelText("Started"), {
      target: { value: "2026-07-22T09:00" },
    });
    fireEvent.change(screen.getByLabelText("Time zone"), {
      target: { value: "America/New_York" },
    });
    fireEvent.change(screen.getByLabelText("Private note (optional)"), {
      target: { value: "Arrival context" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add" }));
    // In the recorded list, not the note field it was typed into.
    const recorded = screen.getByLabelText("Recorded disruptions");
    expect(await within(recorded).findByText("Arrival context")).toBeVisible();
    expect(add).toHaveBeenCalledWith(
      expect.objectContaining({
        kind: "travel",
        startLocal: "2026-07-22T09:00",
        zoneId: "America/New_York",
        note: "Arrival context",
      }),
    );

    fireEvent.click(screen.getByRole("button", { name: /^Delete Travel/ }));
    fireEvent.change(screen.getByLabelText("Type DELETE to confirm"), {
      target: { value: "DELETE" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    expect(await screen.findByText("Nothing noted yet")).toBeVisible();
    expect(erase).toHaveBeenCalledWith({ markerId: "marker_local_01", confirmation: "DELETE" });
  });

  it("drives the Sources tab from real local data instead of fixtures", async () => {
    window.location.hash = "#/rhythm";
    const correctedEntry = {
      observationId: "obs_sleep_01",
      startLocal: "2026-03-01T22:00",
      endLocal: "2026-03-02T06:00",
      startLabel: "Sun Mar 1, 10:00 PM EST",
      endLabel: "Mon Mar 2, 6:00 AM EST",
      zoneId: "America/New_York",
      classification: "principal",
      effectiveStartLocal: "2026-03-01T22:30",
      effectiveEndLocal: "2026-03-02T06:00",
      effectiveStartLabel: "Sun Mar 1, 10:30 PM EST",
      effectiveEndLabel: "Mon Mar 2, 6:00 AM EST",
      effectiveClassification: "principal",
      reviewToken: "synthetic-review-token",
      needsReview: false,
      sourceWindowLabel: "Synthetic source window",
      activeEdits: [],
      durationLabel: "7 hours 30 minutes",
      suppressed: false,
      sourceLabel: "Manual sleep log",
      provenanceLabel: "manual / user reported",
      // Newest first, as the desktop lists a night's history.
      history: [
        {
          correctionId: "corr_sleep_01",
          createdLabel: "Mar 2, 6:15 AM",
          reason: "user edit",
          summary: "start moved to Mar 1, 10:30 PM",
        },
        {
          correctionId: "corr_sleep_00",
          createdLabel: "Mar 2, 6:10 AM",
          reason: "user edit",
          summary: "start moved to Mar 1, 10:15 PM",
        },
      ],
    };
    const suppressedEntry = {
      ...correctedEntry,
      observationId: "obs_sleep_02",
      suppressed: true,
      history: [],
    };
    (globalThis as { go?: unknown }).go = {
      main: {
        App: {
          GetRhythm: async () => ({
            estimateSource: "local",
            fixtureMode: false,
            status: "refused",
            refusal: {
              code: "insufficient_data",
              message: "ZeitBoard needs 7 nights of main sleep to look ahead, and has 2 so far.",
            },
            observedRows: [
              {
                id: "sleep-one",
                day: "Jul 3",
                civilDate: "2026-07-03",
                zoneId: "America/New_York",
                startHour: 23,
                durationHours: 8,
                kind: "observed",
                startLabel: "Jul 3, 11:00 PM",
                wakeLabel: "Jul 4, 7:00 AM",
                durationLabel: "8 hr 0 min",
                source: "Manual sleep log",
                confidence: "High",
              },
            ],
            forecastRows: [],
            driftPoints: [],
            now: {
              day: "Jul 4",
              civilDate: "2026-07-04",
              zoneId: "America/New_York",
              hour: 12,
              label: "Now",
            },
            actogramSummary: "No chart yet",
            driftTitle: "How your sleep moves",
            slopeLabel: "n/a",
            driftConfidence: "Low",
            driftSummary: "Not enough usable sleep data.",
            yMinHour: 0,
            yMaxHour: 24,
          }),
          GetSleepSources: async () => ({
            status: "ready",
            message: "2 local sleep entries stored on this device.",
            total: 2,
            correctedCount: 1,
            suppressedCount: 1,
            sources: [
              {
                source: suppressedEntry.sourceLabel,
                provenance: suppressedEntry.provenanceLabel,
                total: 2,
                corrected: 1,
                suppressed: 1,
              },
            ],
            latestCorrected: correctedEntry,
          }),
        },
      },
    };
    render(<App />);

    await screen.findByText("Your records on this computer");
    // The refusal is explained in plain words; its code is never shown.
    expect(screen.getByRole("heading", { name: "No forecast just now" })).toBeVisible();
    expect(
      screen.getByText("ZeitBoard needs 7 nights of main sleep to look ahead, and has 2 so far."),
    ).toBeVisible();
    expect(screen.queryByText("insufficient_data")).toBeNull();
    // The nights recorded so far are drawn all the same, with nothing to
    // forecast from them.
    expect(screen.getByRole("img", { name: /Jul 3, 11:00 PM to Jul 4, 7:00 AM/ })).toBeVisible();
    expect(screen.queryByLabelText("Show forecast")).toBeNull();
    fireEvent.click(screen.getByRole("tab", { name: "Sources" }));

    // Real correction history drives the inspector; the fixture undo button is gone.
    expect(await screen.findByRole("heading", { name: "1 corrected night" })).toBeVisible();
    // The latest change, not the first one ever made.
    expect(screen.getByText("start moved to Mar 1, 10:30 PM")).toBeVisible();
    expect(screen.queryByText("start moved to Mar 1, 10:15 PM")).toBeNull();
    expect(screen.queryByRole("button", { name: "Undo correction" })).toBeNull();
    expect(screen.queryByText("Wearable sleep overlaps desktop activity")).toBeNull();

    // What each source holds, and how much of it was left out.
    expect(screen.getByRole("heading", { name: "What the forecast uses" })).toBeVisible();
    expect(screen.getByRole("heading", { name: "Manual sleep log" })).toBeVisible();
    expect(screen.getByText(/2 records, 1 corrected, 1 left out/, { selector: "p" })).toBeVisible();
  });

  it("renders the rhythm drift visualizer instead of a placeholder", async () => {
    window.location.hash = "#/rhythm";
    render(<App />);

    fireEvent.click(await screen.findByRole("tab", { name: "Drift" }));

    expect(await screen.findByRole("heading", { name: "How your sleep moves" })).toBeVisible();
    expect(screen.getAllByText("about 48 minutes later each day").length).toBeGreaterThan(0);
    expect(screen.getByText("Trend")).toBeVisible();
    expect(
      screen.getByText("The hours run on past midnight, so the trend stays one line."),
    ).toBeVisible();
    expect(
      screen.queryByText("The sleep-onset drift chart arrives with the sleep visualizer"),
    ).toBeNull();
  });

  it("opens the rhythm destination", async () => {
    window.location.hash = "#/rhythm";
    render(<App />);

    expect(await screen.findByRole("heading", { name: "Rhythm" })).toBeVisible();
  });

  it("validates manual sleep entry civil ranges", async () => {
    window.location.hash = "#/log/sleep";
    (globalThis as { go?: unknown }).go = {
      main: {
        App: {
          GetSleepLogPage: async () =>
            onePage({
              status: "empty",
              empty: true,
              message: "No sleep recorded yet.",
              entries: [],
            }),
        },
      },
    };
    render(<App />);

    fireEvent.change(await screen.findByLabelText("Fell asleep"), {
      target: { value: "2026-03-02T08:00" },
    });
    fireEvent.change(screen.getByLabelText("Woke up"), {
      target: { value: "2026-03-02T07:00" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save night" }));

    expect(screen.getByRole("alert")).toHaveTextContent("Waking has to come after falling asleep.");
  });

  it("submits a manual sleep entry through Wails and reloads the local log", async () => {
    window.location.hash = "#/log/sleep";
    const entry = {
      observationId: "obs_sleep_01",
      startLocal: "2026-03-01T22:00",
      endLocal: "2026-03-02T06:00",
      startLabel: "Sun Mar 1, 10:00 PM EST",
      endLabel: "Mon Mar 2, 6:00 AM EST",
      zoneId: "America/New_York",
      classification: "principal",
      effectiveStartLocal: "2026-03-01T22:00",
      effectiveEndLocal: "2026-03-02T06:00",
      effectiveStartLabel: "Sun Mar 1, 10:00 PM EST",
      effectiveEndLabel: "Mon Mar 2, 6:00 AM EST",
      effectiveClassification: "principal",
      reviewToken: "synthetic-review-token",
      needsReview: false,
      sourceWindowLabel: "Synthetic source window",
      activeEdits: [],
      durationLabel: "8 hours 0 minutes",
      suppressed: false,
      sourceLabel: "Manual sleep log",
      provenanceLabel: "manual / user reported",
      history: [],
    };
    let saved = false;
    const addSleep = vi.fn(async () => {
      saved = true;
      return entry;
    });
    (globalThis as { go?: unknown }).go = {
      main: {
        App: {
          GetSleepLogPage: async () =>
            onePage(
              saved
                ? {
                    status: "ready",
                    empty: false,
                    message: "1 local sleep entry stored on this device.",
                    entries: [entry],
                  }
                : {
                    status: "empty",
                    empty: true,
                    message: "No sleep recorded yet.",
                    entries: [],
                  },
            ),
          AddSleepEntry: addSleep,
          GetProposals: async () =>
            saved
              ? {
                  taskConflicts: [],
                  taskConflictHistory: [],
                  fixtureMode: false,
                  status: "estimated",
                  proposals: [
                    {
                      id: "proposal-local-entry",
                      origin: "scheduler",
                      kind: "Place",
                      title: "Local sleep data follow-up",
                      to: "Mon Mar 2, 10:00 AM to 10:30 AM",
                      rhythmContext: "at the start of a predicted waking window",
                      confidence: "High",
                      explanationCodes: ["within_predicted_waking_window"],
                      reasonLabels: ["In a predicted waking window"],
                      createdLabel: "Proposed by Scheduler from local sleep entries",
                      expiresAt: "2099-01-01T00:00:00Z",
                      expiresLabel: "valid for the current estimate",
                    },
                  ],
                  unplaced: [],
                }
              : {
                  taskConflicts: [],
                  taskConflictHistory: [],
                  fixtureMode: false,
                  status: "empty",
                  refusal: {
                    code: "estimate_unavailable",
                    message: "Add sleep entries.",
                  },
                  proposals: [],
                  unplaced: [
                    {
                      title: "Local sleep data follow-up",
                      reason: "There is no forecast to plan with yet",
                      reasonCode: "estimate_unavailable",
                      nextAction: "Add sleep entries.",
                    },
                  ],
                },
        },
      },
    };

    render(<App />);

    expect(await screen.findByRole("heading", { name: "No sleep recorded yet" })).toBeVisible();
    fireEvent.change(screen.getByLabelText("Fell asleep"), {
      target: { value: "2026-03-01T22:00" },
    });
    fireEvent.change(screen.getByLabelText("Woke up"), {
      target: { value: "2026-03-02T06:00" },
    });
    fireEvent.change(screen.getByLabelText("Time zone"), {
      target: { value: "America/New_York" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save night" }));

    expect(await screen.findByText("Night saved.")).toBeVisible();
    // Each time goes exact, with the offset it has in the night's zone.
    expect(addSleep).toHaveBeenCalledWith({
      startLocal: "2026-03-01T22:00:00-05:00",
      endLocal: "2026-03-02T06:00:00-05:00",
      zoneId: "America/New_York",
      classification: "principal",
    });
    expect(screen.getByText("Sun, Mar 1")).toBeVisible();
    expect(screen.getByText("10:00 PM – 6:00 AM")).toBeVisible();

    // Plan opens on Tasks, where a task without a usable estimate says why.
    fireEvent.click(screen.getByRole("link", { name: /^Plan/ }));
    expect(await screen.findByText("Local sleep data follow-up")).toBeVisible();
  });

  it("hard-deletes a sleep entry through the sleep log confirmation flow", async () => {
    window.location.hash = "#/log/sleep";
    const entry = {
      observationId: "obs_sleep_01",
      startLocal: "2026-03-01T22:00",
      endLocal: "2026-03-02T06:00",
      startLabel: "Sun Mar 1, 10:00 PM EST",
      endLabel: "Mon Mar 2, 6:00 AM EST",
      zoneId: "America/New_York",
      classification: "principal",
      effectiveStartLocal: "2026-03-01T22:00",
      effectiveEndLocal: "2026-03-02T06:00",
      effectiveStartLabel: "Sun Mar 1, 10:00 PM EST",
      effectiveEndLabel: "Mon Mar 2, 6:00 AM EST",
      effectiveClassification: "principal",
      reviewToken: "synthetic-review-token",
      needsReview: false,
      sourceWindowLabel: "Synthetic source window",
      activeEdits: [],
      durationLabel: "8 hours 0 minutes",
      suppressed: false,
      sourceLabel: "Manual sleep log",
      provenanceLabel: "manual / user reported",
      history: [
        {
          correctionId: "corr_sleep_01",
          createdLabel: "Mar 2, 6:15 AM",
          reason: "user edit",
          summary: "excluded from estimates",
        },
      ],
    };
    const empty = {
      status: "empty",
      empty: true,
      message: "No sleep recorded yet.",
      entries: [],
    };
    let deleted = false;
    const deleteSleep = vi.fn(async () => {
      deleted = true;
    });
    (globalThis as { go?: unknown }).go = {
      main: {
        App: {
          // The log reloads when sleep data changes, so the store is stateful.
          GetSleepLogPage: async () =>
            onePage(
              deleted
                ? empty
                : {
                    status: "ready",
                    empty: false,
                    message: "1 local sleep entry stored on this device.",
                    entries: [entry],
                  },
            ),
          DeleteSleepObservation: deleteSleep,
        },
      },
    };

    render(<App />);

    expect(await screen.findByText("Sun, Mar 1")).toBeVisible();
    // Excluding keeps the night; deleting is the separate, confirmed step.
    expect(
      screen.getByRole("button", {
        name: "Leave Sun, Mar 1, 10:00 PM – 6:00 AM out of the forecast",
      }),
    ).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Delete Sun, Mar 1, 10:00 PM – 6:00 AM" }));
    const eraseButton = screen.getByRole("button", { name: "Delete night" });
    expect(eraseButton).toBeDisabled();

    fireEvent.change(screen.getByLabelText("Type DELETE to confirm"), {
      target: { value: "DELETE" },
    });
    fireEvent.click(eraseButton);

    expect(await screen.findByText("Night deleted.")).toBeVisible();
    expect(deleteSleep).toHaveBeenCalledWith({
      observationId: "obs_sleep_01",
      confirmation: "DELETE",
    });
    expect(screen.getByRole("heading", { name: "No sleep recorded yet" })).toBeVisible();
  });

  it("preserves task form input when saving fails", async () => {
    window.location.hash = "#/plan/tasks";
    const addTask = vi.fn(async () => {
      throw new Error("Task storage is unavailable.");
    });
    (globalThis as { go?: unknown }).go = {
      main: {
        App: {
          ListTasks: async () => ({ status: "ok", tasks: [] }),
          GetProposals: async () => ({
            taskConflicts: [],
            taskConflictHistory: [],
            fixtureMode: false,
            status: "empty",
            proposals: [],
            unplaced: [],
          }),
          AddTask: addTask,
        },
      },
    };

    render(<App />);

    const taskInput = await screen.findByLabelText("Task");
    fireEvent.change(taskInput, { target: { value: "Call clinic" } });
    fireEvent.click(screen.getByRole("button", { name: "Add task" }));

    // Tasks and decisions share a screen, so this looks for the task error
    // itself rather than whichever alert happens to be first.
    const failure = await screen.findByText("Task storage is unavailable.");
    expect(failure.closest('[role="alert"]')).not.toBeNull();
    expect(taskInput).toHaveValue("Call clinic");
    expect(addTask).toHaveBeenCalledWith(
      expect.objectContaining({ title: "Call clinic", durationMinutes: 45 }),
    );
  });

  it("applies Settings appearance controls through the visible UI", async () => {
    window.location.hash = "#/settings";
    render(
      <AppearanceProvider>
        <App />
      </AppearanceProvider>,
    );

    const auto = await screen.findByRole("radio", { name: /Auto/ });
    const dark = screen.getByRole("radio", { name: /Dark/ });
    const paper = screen.getByRole("radio", { name: /Paper/ });
    const reduced = screen.getByRole("checkbox", { name: /Reduced stimulation/ });

    expect(auto).toBeChecked();
    expect(reduced).not.toBeChecked();

    fireEvent.click(dark);
    fireEvent.click(reduced);

    expect(document.documentElement).toHaveAttribute("data-theme", "dark");
    expect(document.documentElement).toHaveAttribute("data-reduced", "true");
    expect(document.querySelector('meta[name="theme-color"]')).toHaveAttribute(
      "content",
      "#161b19",
    );
    expect(localStorage.getItem("zeitboard-theme")).toBe("dark");
    expect(localStorage.getItem("zeitboard-reduced")).toBe("true");

    fireEvent.click(paper);

    expect(document.documentElement).toHaveAttribute("data-theme", "light");
    expect(document.querySelector('meta[name="theme-color"]')).toHaveAttribute(
      "content",
      "#f3f0e9",
    );
  });

  it("enables, syncs, and disables backend sync from Settings", async () => {
    window.location.hash = "#/settings/sync";
    const offStatus = {
      enabled: false,
      status: "off",
      backendUrl: "",
      deviceId: "",
      insecureSkipVerify: false,
      lastError: "",
      pendingPushCount: 0,
      pushedCount: 0,
      pulledCount: 0,
      cursor: 0,
    };
    const connectedStatus = {
      ...offStatus,
      enabled: true,
      status: "connected",
      backendUrl: "https://localhost:8443",
      deviceId: "device_desktop",
      insecureSkipVerify: true,
      pendingPushCount: 1,
    };
    const getStatus = vi.fn(async () => offStatus);
    const configure = vi.fn(async () => connectedStatus);
    const sync = vi.fn(async () => ({
      ...connectedStatus,
      pendingPushCount: 0,
      pushedCount: 1,
      pulledCount: 2,
      lastSyncAt: "2026-03-02T11:00:00Z",
    }));
    const disable = vi.fn(async () => offStatus);
    (globalThis as { go?: unknown }).go = {
      main: {
        App: {
          GetBackendSyncStatus: getStatus,
          ConfigureBackendSync: configure,
          SyncNow: sync,
          DisableBackendSync: disable,
        },
      },
    };

    render(
      <AppearanceProvider>
        <App />
      </AppearanceProvider>,
    );

    expect(await screen.findByRole("heading", { name: "Your server" })).toBeVisible();
    fireEvent.change(screen.getByLabelText("Server address"), {
      target: { value: "https://localhost:8443" },
    });
    fireEvent.change(screen.getByLabelText("Enrollment secret"), {
      target: { value: "enroll-secret" },
    });
    fireEvent.change(screen.getByLabelText("A name for this computer"), {
      target: { value: "Desktop test" },
    });
    fireEvent.click(screen.getByLabelText(/Do not check the certificate/));
    fireEvent.click(screen.getByRole("button", { name: "Connect" }));

    expect(await screen.findByText("Connected. Your records are being synced.")).toBeVisible();
    expect(configure).toHaveBeenCalledWith({
      enabled: true,
      backendUrl: "https://localhost:8443",
      enrollmentSecret: "enroll-secret",
      deviceLabel: "Desktop test",
      insecureSkipVerify: true,
      serverCertificate: "",
    });
    expect(screen.getByText("Connected")).toBeVisible();

    fireEvent.click(screen.getByRole("button", { name: "Sync now" }));
    expect(await screen.findByText("Up to date. Sent 1, received 2.")).toBeVisible();

    fireEvent.click(screen.getByRole("button", { name: "Turn off sync" }));
    expect(
      await screen.findByText("Sync is off. Everything stays on this computer."),
    ).toBeVisible();
    expect(disable).toHaveBeenCalled();
  });

  // ADR-0055: a server with its own certificate is trusted by it, with
  // verification on, and the owner sees the fingerprint they check it by.
  it("trusts a server by the certificate the owner chooses", async () => {
    window.location.hash = "#/settings/sync";
    const fingerprint = Array.from({ length: 32 }, (_, index) =>
      (index * 7).toString(16).padStart(2, "0").toUpperCase(),
    ).join(":");
    const certificate = {
      pem: ["-----BEGIN CERTIFICATE-----", "c3ludGhldGlj", "-----END CERTIFICATE-----", ""].join(
        "\n",
      ),
      fingerprint,
      subject: "zeitboard.home.test",
      expiresAt: "2027-10-11T12:00:00Z",
    };
    const offStatus = {
      enabled: false,
      status: "off",
      backendUrl: "",
      deviceId: "",
      insecureSkipVerify: false,
      lastError: "",
      pendingPushCount: 0,
      pushedCount: 0,
      pulledCount: 0,
      cursor: 0,
    };
    const choose = vi.fn(async () => certificate);
    const configure = vi.fn(async () => ({
      ...offStatus,
      enabled: true,
      status: "connected",
      backendUrl: "https://zeitboard.home.test:8765",
      deviceId: "device_desktop",
      serverCertificate: certificate,
    }));
    (globalThis as { go?: unknown }).go = {
      main: {
        App: {
          GetBackendSyncStatus: vi.fn(async () => offStatus),
          ChooseServerCertificate: choose,
          ConfigureBackendSync: configure,
        },
      },
    };

    render(
      <AppearanceProvider>
        <App />
      </AppearanceProvider>,
    );

    expect(
      await screen.findByText(/Needed only if your server made its own certificate/),
    ).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Choose certificate" }));
    // Shown in two lines of sixteen bytes, and named whole for a screen reader.
    const shown = await screen.findByLabelText(`SHA-256 fingerprint ${fingerprint}`);
    expect(shown).toHaveTextContent(fingerprint.split(":").slice(0, 16).join(":"));
    expect(shown).toHaveTextContent(fingerprint.split(":").slice(16).join(":"));
    expect(screen.getByText(/zeitboard\.home\.test, until/)).toBeVisible();

    fireEvent.change(screen.getByLabelText("Server address"), {
      target: { value: "https://zeitboard.home.test:8765" },
    });
    fireEvent.change(screen.getByLabelText("Enrollment secret"), {
      target: { value: "synthetic-secret" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Connect" }));
    expect(await screen.findByText("Connected. Your records are being synced.")).toBeVisible();
    expect(configure).toHaveBeenCalledWith(
      expect.objectContaining({ insecureSkipVerify: false, serverCertificate: certificate.pem }),
    );

    // Removed, it is no longer sent.
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    expect(screen.queryByLabelText(`SHA-256 fingerprint ${fingerprint}`)).toBeNull();
    fireEvent.change(screen.getByLabelText("Enrollment secret"), {
      target: { value: "synthetic-secret" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Connect" }));
    await waitFor(() => expect(configure).toHaveBeenCalledTimes(2));
    expect(configure).toHaveBeenLastCalledWith(expect.objectContaining({ serverCertificate: "" }));
  });

  it("exports and erases all local sleep data from Settings", async () => {
    window.location.hash = "#/settings/data";
    const exportSleep = vi.fn(async () => ({
      fileName: "zeitboard-sleep-export-20260302-060000.json",
      json: '{"schema_version":"v1","observation_set":{"observations":[]},"correction_set":{"corrections":[]}}',
      generatedLabel: "Mar 2, 2026, 6:00 AM",
      observationCount: 1,
      correctionCount: 1,
    }));
    const deleteAll = vi.fn(async () => ({
      status: "empty",
      empty: true,
      message: "No sleep recorded yet.",
      entries: [],
    }));
    (globalThis as { go?: unknown }).go = {
      main: {
        App: {
          ExportSleepData: exportSleep,
          DeleteAllSleepData: deleteAll,
        },
      },
    };

    render(
      <AppearanceProvider>
        <App />
      </AppearanceProvider>,
    );

    fireEvent.click(await screen.findByRole("button", { name: "Export sleep data" }));

    expect(await screen.findByText("Your sleep data is ready below.")).toBeVisible();
    expect(screen.getByLabelText("The start of the file")).toHaveTextContent(
      '{"schema_version":"v1","observation_set":{"observations":[]},"correction_set":{"corrections":[]}}',
    );
    expect(screen.getByText("zeitboard-sleep-export-20260302-060000.json")).toBeVisible();
    expect(screen.getByText("Mar 2, 2026, 6:00 AM")).toBeVisible();
    expect(screen.getByText("1 sleep, 1 correction")).toBeVisible();
    const eraseAll = screen.getByRole("button", { name: "Delete all sleep data" });
    expect(eraseAll).toBeDisabled();

    fireEvent.change(screen.getByLabelText(/Type DELETE to delete all sleep data/), {
      target: { value: "DELETE" },
    });
    fireEvent.click(eraseAll);

    expect(await screen.findByText("All the sleep on this computer is deleted.")).toBeVisible();
    expect(deleteAll).toHaveBeenCalledWith({ confirmation: "DELETE" });
  });
});

describe("assistant rail", () => {
  it("opens propose-only chat with honest offline state and disclaimer", async () => {
    render(<App />);

    const toggle = screen.getByRole("button", { name: "Assistant", pressed: false });
    fireEvent.click(toggle);

    expect(await screen.findByRole("complementary", { name: "Assistant" })).toBeVisible();
    expect(screen.getByText("It suggests, and you decide. Not medical advice.")).toBeVisible();
    // Browser preview has no desktop bridge: the rail says so and disables input.
    expect(
      await screen.findByText(
        "The assistant works in the ZeitBoard app, once your own server is connected.",
      ),
    ).toBeVisible();
    expect(screen.getByLabelText("Message the assistant")).toBeDisabled();
    expect(screen.getByText("Offline")).toBeVisible();

    fireEvent.click(screen.getByRole("button", { name: "Close assistant" }));
    expect(screen.queryByRole("complementary", { name: "Assistant" })).toBeNull();
  });

  it("sends a message and renders the propose-only action card with decisions", async () => {
    const decided = {
      pendingCount: 0,
      nextExpiryAt: "",
      pagination: { nextCursor: "", hasMore: false },
      status: "ok",
      proposals: [],
    };
    // The first approval is refused here: the time no longer fits.
    const decide = vi
      .fn()
      .mockResolvedValueOnce({
        ...decided,
        decisionNote: "Not accepted. That time has already begun.",
      })
      .mockResolvedValue(decided);
    (globalThis as { go?: unknown }).go = {
      main: {
        App: {
          GetAssistantStatus: async () => ({
            enabled: true,
            configured: true,
            provider: "anthropic",
            model: "claude-sonnet-5",
          }),
          GetBackendProposals: async () => ({
            pendingCount: 0,
            nextExpiryAt: "",
            pagination: { nextCursor: "", hasMore: false },
            status: "ok",
            proposals: [],
          }),
          SendAssistantMessage: async () => ({
            available: true,
            result: "proposal_pending",
            answer: "I found a window inside your predicted waking time.",
            configured: true,
            provider: "anthropic",
            proposals: [
              {
                proposalId: "proposal_srv_01",
                action: "propose_place_task",
                status: "pending",
                title: "Call clinic",
                window: "Thu Jul 10, 11:00 AM to 11:45 AM EDT",
                confidence: "Medium",
                reasonLabels: ["Fits the predicted waking window", "Within the task's time bounds"],
                createdLabel: "Proposed Jul 10, 8:00 AM",
                expiresAt: "2099-01-01T00:00:00Z",
                expiresLabel: "expires Jul 10, 8:15 AM",
                decisionToken: "one-use-token",
              },
            ],
          }),
          DecideBackendProposal: decide,
        },
      },
    };
    render(<App />);

    fireEvent.click(screen.getByRole("button", { name: "Assistant", pressed: false }));
    expect(await screen.findByText("Connected: anthropic")).toBeVisible();

    // Example chips appear on the empty state; clicking one sends it.
    fireEvent.click(await screen.findByRole("button", { name: "When is my next free stretch?" }));

    expect(
      await screen.findByText("I found a window inside your predicted waking time."),
    ).toBeVisible();
    expect(screen.getByText("Call clinic")).toBeVisible();
    expect(screen.getByText("Thu Jul 10, 11:00 AM to 11:45 AM EDT")).toBeVisible();
    // Reasons read apart, as they do on every other card.
    expect(
      screen.getByText("Fits the predicted waking window · Within the task's time bounds"),
    ).toBeVisible();
    expect(screen.getByRole("link", { name: "View in Plan" })).toBeVisible();

    // Accepting goes through the same one-use-token queue decision. A refused
    // one says why on its card, which stays to be decided.
    fireEvent.click(screen.getByRole("button", { name: "Accept" }));
    expect(await screen.findByText("Not accepted. That time has already begun.")).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Accept" }));
    await screen.findByText("accepted");
    expect(screen.queryByText("Not accepted. That time has already begun.")).toBeNull();
    expect(decide).toHaveBeenCalledWith({
      proposalId: "proposal_srv_01",
      decision: "approved",
      token: "one-use-token",
    });
  });
});
