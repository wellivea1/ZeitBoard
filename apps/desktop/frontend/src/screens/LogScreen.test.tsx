import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { LogScreen } from "./LogScreen";

const marker = {
  markerId: "marker_screen_01",
  kind: "travel",
  kindLabel: "Travel or a new time zone",
  startAt: "2026-07-22T13:00:00Z",
  endAt: "2026-07-22T15:00:00Z",
  zoneId: "America/New_York",
  civilDate: "2026-07-22",
  hour: 9,
  startLabel: "Jul 22, 2026, 9:00 AM",
  endLabel: "Jul 22, 2026, 11:00 AM",
  rangeLabel: "Jul 22, 2026, 9:00 AM to Jul 22, 2026, 11:00 AM",
  note: "Private travel context",
  recordedLabel: "Jul 22, 2026, 12:00 PM",
};

const markerResponse = {
  status: "ready",
  empty: false,
  message: "1 self-reported context marker. It does not establish cause.",
  markers: [marker],
  fixtureMode: false,
  updatedLabel: "Updated Jul 22, 12:00 PM",
};

afterEach(() => {
  delete (globalThis as { go?: unknown }).go;
});

// Context markers moved from Rhythm to Log in slice U-H: recording that you
// travelled or were ill is logging, and it belongs beside the sleep and dose
// records rather than beside the charts that interpret them. The ownership rule
// came with them.
describe("LogScreen marker ownership", () => {
  it("keeps an authoritative mutation result without immediately loading all markers again", async () => {
    const getMarkers = vi.fn(async () => structuredClone(markerResponse));
    const addMarker = vi.fn(async () => structuredClone(markerResponse));
    (globalThis as { go?: unknown }).go = {
      main: { App: { GetRhythmMarkers: getMarkers, AddRhythmMarker: addMarker } },
    };

    render(<LogScreen tab="context" onSelect={() => {}} />);
    expect(await screen.findByText("Private travel context")).toBeVisible();
    expect(getMarkers).toHaveBeenCalledTimes(1);

    fireEvent.change(screen.getByLabelText("What it was"), { target: { value: "illness" } });
    fireEvent.change(screen.getByLabelText("Started"), {
      target: { value: "2026-07-23T08:00" },
    });
    fireEvent.change(screen.getByLabelText("Time zone"), {
      target: { value: "America/New_York" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add" }));

    await waitFor(() => expect(addMarker).toHaveBeenCalledTimes(1));
    expect(getMarkers).toHaveBeenCalledTimes(1);
  });

  // Until the first read answered, Context said the desktop service was
  // unavailable, as Sharing once said to open the desktop app.
  it("reads the markers before saying anything of them", async () => {
    let answer!: (value: unknown) => void;
    (globalThis as { go?: unknown }).go = {
      main: { App: { GetRhythmMarkers: () => new Promise((resolve) => (answer = resolve)) } },
    };
    render(<LogScreen tab="context" onSelect={() => {}} />);
    const context = screen.getByRole("tabpanel");
    expect(context).toHaveTextContent("Reading your records…");
    expect(context).not.toHaveTextContent("Preview");

    answer(structuredClone(markerResponse));
    expect(await screen.findByText("Private travel context")).toBeVisible();
  });

  it("says why when the markers could not be read", async () => {
    (globalThis as { go?: unknown }).go = {
      main: {
        App: {
          GetRhythmMarkers: async () => {
            throw new Error("The marker store could not be opened.");
          },
        },
      },
    };
    render(<LogScreen tab="context" onSelect={() => {}} />);
    expect(await screen.findByText("The marker store could not be opened.")).toBeVisible();
    // A list that could not be read is not an empty one.
    expect(screen.queryByText("Nothing noted yet")).toBeNull();
  });
});
