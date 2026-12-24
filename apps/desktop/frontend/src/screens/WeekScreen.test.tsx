import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ProposalRecord } from "../data/proposals";
import { WeekScreen } from "./WeekScreen";

const decide = vi.fn();
let pending: ProposalRecord[] = [];

vi.mock("../state/approvals", () => ({
  useApprovals: () => ({ pending, busyProposalId: null, decide }),
}));

function suggestion(id: string, title: string, offsetHours?: number): ProposalRecord {
  const start = offsetHours === undefined ? undefined : Date.now() + offsetHours * 3_600_000;
  return {
    id,
    origin: "scheduler",
    kind: "Place",
    title,
    to: "Later today",
    rhythmContext: "about 4 hr after wake",
    confidence: "Medium",
    explanationCodes: [],
    reasonLabels: ["In a likely-awake window"],
    createdLabel: "Proposed by Scheduler",
    decision: "pending",
    canUndo: false,
    ...(start === undefined
      ? {}
      : {
          startAt: new Date(start).toISOString(),
          endAt: new Date(start + 90 * 60_000).toISOString(),
        }),
  };
}

beforeEach(() => {
  decide.mockReset();
  pending = [];
  window.localStorage.clear();
  delete (globalThis as { go?: unknown }).go;
});

describe("Plan › Week", () => {
  it("lays four days side by side and opens an event's details", async () => {
    const { container } = render(<WeekScreen />);
    expect(await screen.findByRole("region", { name: "Days with sleep and plans" })).toBeVisible();
    expect(container.querySelectorAll(".week-day-head")).toHaveLength(4);
    expect(container.querySelector(".week-day-head[data-today] em")).toHaveTextContent("Today");

    fireEvent.click(screen.getByRole("button", { name: /^Sample fixed event,/ }));
    const details = screen.getByRole("region", { name: "Selected event" });
    expect(within(details).getByRole("heading", { name: "Sample fixed event" })).toBeVisible();
    expect(within(details).getByText("From your calendar")).toBeVisible();

    fireEvent.click(screen.getByText(/List these events/));
    expect(screen.getByRole("table")).toBeVisible();
  });

  it("clears the previous dates while a different range loads and if it fails", async () => {
    render(<WeekScreen />);
    fireEvent.click(await screen.findByRole("button", { name: /^Sample fixed event,/ }));
    let fail!: (reason: Error) => void;
    const GetCalendar = () => new Promise((_resolve, reject) => (fail = reject));
    (globalThis as { go?: unknown }).go = { main: { App: { GetCalendar } } };
    fireEvent.click(screen.getByRole("button", { name: "The 4 days after" }));
    expect(screen.queryByRole("region", { name: "Days with sleep and plans" })).toBeNull();
    expect(screen.queryByRole("region", { name: "Selected event" })).toBeNull();
    expect(screen.getByText(/Reading the calendar/)).toBeVisible();
    fail(new Error("Calendar unavailable."));
    expect(await screen.findByRole("alert")).toHaveTextContent("Calendar unavailable.");
    expect(screen.queryByText(/Sample fixed event/)).toBeNull();
  });

  it("offers no way to add an event in the read-only preview", async () => {
    const { container } = render(<WeekScreen />);
    await screen.findByRole("region", { name: "Days with sleep and plans" });
    expect(screen.queryByRole("button", { name: "Add an event" })).toBeNull();
    fireEvent.click(container.querySelector(".week-day")!, { clientY: 400 });
    expect(screen.queryByRole("heading", { name: "Add an event" })).toBeNull();
  });

  it("adds an event from the toolbar or from an empty part of a day", async () => {
    const zoneId = Intl.DateTimeFormat().resolvedOptions().timeZone;
    const GetCalendar = vi.fn(async (query: { startCivilDate: string; days: number }) => {
      const first = new Date(`${query.startCivilDate}T00:00:00Z`);
      const days = Array.from({ length: query.days }, (_unused, index) => {
        const day = new Date(first);
        day.setUTCDate(first.getUTCDate() + index);
        const civilDate = day.toISOString().slice(0, 10);
        return { civilDate, label: civilDate, isToday: index === 0, events: [], predictions: [] };
      });
      return {
        status: "empty",
        message: "No calendar events in this range.",
        fixtureMode: false,
        zoneId,
        startCivilDate: days[0]!.civilDate,
        endCivilDate: days[days.length - 1]!.civilDate,
        updatedLabel: "Updated just now",
        sources: [],
        days,
        warnings: [],
      };
    });
    const AddOwnerEvent = vi.fn(
      async (input: { title: string; startLocal: string; endLocal: string; zoneId: string }) => ({
        ...input,
        eventId: "event_synthetic",
        revision: 1,
        startLabel: "Start",
        endLabel: "End",
      }),
    );
    (globalThis as { go?: unknown }).go = { main: { App: { GetCalendar, AddOwnerEvent } } };

    const { container } = render(<WeekScreen />);
    await screen.findByRole("region", { name: "Days with sleep and plans" });

    // A click on an empty part of a day starts an event there, to the half hour.
    const firstDay = container.querySelector(".week-day")!;
    fireEvent.click(firstDay, { clientY: 610 });
    expect(screen.getByRole("heading", { name: "Add an event" })).toBeVisible();
    const day = GetCalendar.mock.calls[0]![0].startCivilDate;
    expect(screen.getByLabelText("Starts")).toHaveValue(`${day}T15:30`);
    expect(screen.getByLabelText("Ends")).toHaveValue(`${day}T16:30`);
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("heading", { name: "Add an event" })).toBeNull();

    // The toolbar opens the same form, which is how a keyboard reaches it.
    fireEvent.click(screen.getByRole("button", { name: "Add an event" }));
    fireEvent.change(screen.getByLabelText("What it is"), {
      target: { value: "Dentist (synthetic)" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add event" }));
    expect(await screen.findByText("Added Dentist (synthetic).")).toBeVisible();
    expect(AddOwnerEvent.mock.calls[0]![0]).toMatchObject({ title: "Dentist (synthetic)", zoneId });
    // The board reads the calendar again, where the event now is.
    await waitFor(() => expect(GetCalendar.mock.calls.length).toBeGreaterThan(1));
  });

  it("decides a suggestion on the board, and sends one with no time to Tasks", async () => {
    pending = [suggestion("p1", "Deep work", 1), suggestion("p2", "Call the bank")];
    render(<WeekScreen />);

    fireEvent.click(
      await screen.findByRole("button", { name: "Accept the suggested time for Deep work" }),
    );
    expect(decide).toHaveBeenCalledWith("p1", "approved");

    // Opening it shows why it was suggested, with the same two answers.
    fireEvent.click(screen.getByRole("button", { name: /^Deep work, suggested for/ }));
    const details = screen.getByRole("region", { name: "Selected suggestion" });
    expect(within(details).getByText(/In a likely-awake window/)).toBeVisible();
    fireEvent.click(within(details).getByRole("button", { name: "Decline" }));
    expect(decide).toHaveBeenLastCalledWith("p1", "rejected");

    expect(screen.getByText(/One suggestion has no exact time yet/)).toBeVisible();
    expect(screen.getByRole("link", { name: "decide it in Tasks" })).toHaveAttribute(
      "href",
      "#/plan/tasks",
    );
  });

  it("offers a suggestion across midnight once, and opens it from either day", async () => {
    // Only the clock is fixed, so Testing Library's waits keep running.
    vi.useFakeTimers({ toFake: ["Date"] });
    try {
      // Noon in UTC is the same date almost everywhere; the sample calendar
      // is drawn in UTC, where this suggestion crosses midnight.
      vi.setSystemTime(new Date("2026-09-24T12:00:00Z"));
      pending = [
        {
          ...suggestion("p1", "Deep work"),
          startAt: "2026-09-24T23:30:00.000Z",
          endAt: "2026-09-25T01:00:00.000Z",
        },
      ];
      const { container } = render(<WeekScreen />);

      expect(
        await screen.findAllByRole("button", { name: "Accept the suggested time for Deep work" }),
      ).toHaveLength(1);
      expect(screen.getAllByRole("button", { name: /^Deep work, suggested for/ })).toHaveLength(1);

      // Each day is a group named by its date, so a block is heard with its day.
      const today = screen.getByRole("group", { name: /, today$/ });
      expect(
        within(today).getByRole("button", { name: "Accept the suggested time for Deep work" }),
      ).toBeVisible();
      // The forecast bands say what they are and when, not only in paint.
      expect(
        [...container.querySelectorAll(".week-band .sr-only")].map((node) => node.textContent),
      ).toContainEqual(expect.stringMatching(/^Likely asleep, .+ to .+/));

      // The half hour after midnight is drawn in the next day, without controls.
      const rest = container.querySelector(".week-block[data-continued]");
      expect(rest).toHaveTextContent("Deep work");
      expect(rest?.querySelector("button")).toBeNull();
      fireEvent.click(rest!);
      expect(screen.getByRole("region", { name: "Selected suggestion" })).toBeVisible();
    } finally {
      vi.useRealTimers();
    }
  });

  it("remembers how many days to show and steps by that many", async () => {
    const { container } = render(<WeekScreen />);
    await screen.findByRole("region", { name: "Days with sleep and plans" });
    const title = () => screen.getByRole("heading", { level: 2 }).textContent;
    const before = title();

    fireEvent.click(screen.getByRole("button", { name: "Week" }));
    await waitFor(() => expect(container.querySelectorAll(".week-day-head")).toHaveLength(7));
    expect(window.localStorage.getItem("zeitboard.week.days")).toBe("7");

    fireEvent.click(screen.getByRole("button", { name: "The 7 days after" }));
    expect(title()).not.toBe(before);
    fireEvent.click(screen.getByRole("button", { name: "Today" }));
    expect(container.querySelector(".week-day-head[data-today]")).not.toBeNull();
  });

  // The nights drawn are those of the days shown, so stepping on reads again.
  it("reads the nights again for the next days", async () => {
    const starts: string[] = [];
    (globalThis as { go?: unknown }).go = {
      main: {
        App: {
          GetSleepEntriesBetween: async ({ startAt }: { startAt: string }) => {
            starts.push(startAt);
            return { status: "empty", empty: true, message: "No nights here.", entries: [] };
          },
        },
      },
    };
    render(<WeekScreen />);
    await waitFor(() => expect(starts).toHaveLength(1));

    fireEvent.click(await screen.findByRole("button", { name: "The 4 days after" }));
    await waitFor(() => expect(starts).toHaveLength(2));
    expect(Date.parse(starts[1]!) - Date.parse(starts[0]!)).toBe(4 * 86_400_000);
  });
});
