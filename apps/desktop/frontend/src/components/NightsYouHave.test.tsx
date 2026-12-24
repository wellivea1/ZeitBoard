import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { NightsYouHave } from "./NightsYouHave";

const fitbit = {
  token: "file_1",
  fileName: "takeout-20261223-001.zip",
  layout: "fitbit",
  firstLabel: "March 4, 2023",
  lastLabel: "December 22, 2026",
  nights: 1130,
  naps: 74,
  here: 31,
  new: 1173,
  needsZone: true,
  zone: "America/New_York",
  unread: [],
  unreadCount: 0,
};
const table = {
  ...fitbit,
  fileName: "sleep-log.csv",
  layout: "table",
  nights: 2,
  naps: 0,
  here: 0,
  new: 2,
  unread: [{ where: "line 4", why: "When it ended could not be read." }],
  unreadCount: 1,
  table: {
    lines: 3,
    header: ["Date", "Bed", "Up", "Notes"],
    first: [
      {
        cells: ["3/4/2026", "11:40 PM", "7:55 AM", "restless"],
        reads: "Mar 4, 11:40 PM to Mar 5, 7:55 AM",
        unread: false,
      },
      {
        cells: ["3/5/2026", "1:00 AM", "nine", ""],
        reads: "When it ended could not be read.",
        unread: true,
      },
    ],
    starts: [
      { id: "0+1", label: "Date and Bed" },
      { id: "0+2", label: "Date and Up" },
    ],
    ends: [
      { id: "1 next", label: "Bed" },
      { id: "2 next", label: "Up" },
    ],
    dates: [
      { id: "month", label: "Month, day, year" },
      { id: "day", label: "Day, month, year" },
    ],
    days: [],
    start: "0+1",
    end: "2 next",
    order: "month",
    day: "asleep",
  },
};

function install(methods: Record<string, unknown>) {
  vi.stubGlobal("go", { main: { App: { GetSleepImports: async () => [], ...methods } } });
}

afterEach(() => vi.unstubAllGlobals());

describe("NightsYouHave", () => {
  it("shows what a file holds before anything is kept, then brings it in", async () => {
    const bringIn = vi.fn(async () => ({
      id: "sleepfile_1",
      fileName: fitbit.fileName,
      atLabel: "December 23, 2026",
      sleeps: 1173,
    }));
    const read = vi.fn(async () => ({ ...fitbit, zone: "America/Chicago" }));
    install({
      ChooseSleepFile: async () => fitbit,
      ReadSleepFile: read,
      BringInSleepFile: bringIn,
    });
    render(<NightsYouHave />);
    fireEvent.click(screen.getByRole("button", { name: "Choose a file" }));

    expect(
      await screen.findByRole("heading", {
        name: "Fitbit sleep, March 4, 2023 to December 22, 2026",
      }),
    ).toBeVisible();
    expect(screen.getByText(/Nothing else in it is read/)).toBeVisible();
    expect(screen.getByText("1,173")).toBeVisible();
    expect(bringIn).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText("Time zone"), { target: { value: "America/Chicago" } });
    await waitFor(() => expect(read).toHaveBeenCalled());
    fireEvent.click(screen.getByRole("button", { name: "Bring them in" }));
    expect(
      await screen.findByText("1,173 nights brought in from takeout-20261223-001.zip."),
    ).toBeVisible();
    expect(bringIn).toHaveBeenCalledWith(
      expect.objectContaining({ token: "file_1", zone: "America/Chicago", places: [] }),
    );
  });

  it("asks for both days of a stay elsewhere before it goes on", async () => {
    const bringIn = vi.fn();
    const read = vi.fn(async () => fitbit);
    install({
      ChooseSleepFile: async () => fitbit,
      ReadSleepFile: read,
      BringInSleepFile: bringIn,
    });
    render(<NightsYouHave />);
    fireEvent.click(screen.getByRole("button", { name: "Choose a file" }));
    fireEvent.click(await screen.findByRole("button", { name: "I was elsewhere for part of it" }));
    await waitFor(() => expect(read).toHaveBeenCalled());
    fireEvent.click(screen.getByRole("button", { name: "Bring them in" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("the first and the last day");
    expect(bringIn).not.toHaveBeenCalled();

    const stay = screen.getByRole("group", { name: "Time spent elsewhere" });
    fireEvent.change(within(stay).getByLabelText("First day there"), {
      target: { value: "2026-03-01" },
    });
    fireEvent.change(within(stay).getByLabelText("Last day there"), {
      target: { value: "2026-03-09" },
    });
    await waitFor(() =>
      expect(read).toHaveBeenLastCalledWith(
        expect.objectContaining({
          places: [expect.objectContaining({ from: "2026-03-01", through: "2026-03-09" })],
        }),
      ),
    );
  });

  it("shows how a table is read, and reads it as it is told", async () => {
    const read = vi.fn(async () => table);
    install({ ChooseSleepFile: async () => table, ReadSleepFile: read });
    render(<NightsYouHave />);
    fireEvent.click(screen.getByRole("button", { name: "Choose a file" }));
    expect(
      await screen.findByRole("heading", { name: "Which columns hold your sleep?" }),
    ).toBeVisible();
    expect(screen.getByText("Mar 4, 11:40 PM to Mar 5, 7:55 AM")).toBeVisible();
    expect(screen.getByText("One entry could not be read")).toBeVisible();
    expect(screen.queryByLabelText("The date is")).toBeNull();
    fireEvent.change(screen.getByLabelText("Dates are written"), { target: { value: "day" } });
    await waitFor(() =>
      expect(read).toHaveBeenCalledWith(expect.objectContaining({ start: "0+1", dates: "day" })),
    );
  });

  it("says why a file could not be read, and offers another", async () => {
    install({
      ChooseSleepFile: async () => {
        throw "This file holds no sleep that ZeitBoard can read.";
      },
    });
    render(<NightsYouHave />);
    fireEvent.click(screen.getByRole("button", { name: "Choose a file" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("holds no sleep");
    expect(screen.getByRole("button", { name: "Choose a file" })).toBeEnabled();
  });

  it("takes a file back, after saying what goes", async () => {
    let here = [
      { id: "sleepfile_1", fileName: "takeout.zip", atLabel: "December 23, 2026", sleeps: 1173 },
    ];
    const undo = vi.fn(async () => {
      here = [];
      return 1173;
    });
    install({ ChooseSleepFile: vi.fn(), GetSleepImports: async () => here, UndoSleepImport: undo });
    render(<NightsYouHave />);
    fireEvent.click(await screen.findByRole("button", { name: "Undo" }));
    const ask = screen.getByRole("group", { name: "Undo takeout.zip" });
    expect(ask).toHaveTextContent("1,173 nights from this file are deleted");
    fireEvent.click(within(ask).getByRole("button", { name: "Delete them" }));
    await waitFor(() => expect(screen.queryByText("takeout.zip")).toBeNull());
    expect(undo).toHaveBeenCalledWith("sleepfile_1");
  });

  it("keeps nights typed in from paper, a line each", async () => {
    const keep = vi.fn(async () => ({ kept: 1, here: 1 }));
    install({ ChooseSleepFile: vi.fn(), KeepTypedNights: keep });
    render(<NightsYouHave />);
    fireEvent.click(screen.getByRole("button", { name: "Type nights in" }));
    const type = (name: string, value: string) =>
      fireEvent.change(screen.getByLabelText(name), { target: { value } });
    type("Day you fell asleep, line 1", "2026-03-05");
    type("Fell asleep, line 1", "23:40");
    type("Woke up, line 1", "07:55");
    expect(screen.getByText("8 hr 15 min")).toBeVisible();
    // The next line is there already, on the next day.
    expect(screen.getByLabelText("Day you fell asleep, line 2")).toHaveValue("2026-03-06");
    type("Fell asleep, line 2", "00:10");
    fireEvent.click(screen.getByRole("button", { name: "Keep 1 night" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("One line is not finished");
    type("Woke up, line 2", "08:05");
    fireEvent.click(screen.getByRole("button", { name: "Keep 2 nights" }));
    expect(await screen.findByText("1 night kept. 1 was here already.")).toBeVisible();
    expect(keep).toHaveBeenCalledWith(
      expect.objectContaining({
        nights: [
          { date: "2026-03-05", asleep: "23:40", awake: "07:55" },
          { date: "2026-03-06", asleep: "00:10", awake: "08:05" },
        ],
      }),
    );
  });
});
