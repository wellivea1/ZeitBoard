import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { setWindowClock, windowClock } from "../../utils/windowClock";
import { ClockSettings } from "./ClockSettings";

interface Saved {
  preference: string;
  baseRevision: number;
}

function install(app: Record<string, unknown>) {
  (globalThis as unknown as { go?: unknown }).go = { main: { App: app } };
}

function stub(system: "12" | "24" = "12") {
  const saves: Saved[] = [];
  install({
    GetClockSetting: async () => ({
      preference: "system",
      clock: system,
      system,
      revision: 1,
      conflict: false,
    }),
    SaveClockSetting: async (input: unknown) => {
      const sent = input as Saved;
      saves.push(sent);
      const clock = sent.preference === "system" ? system : sent.preference;
      return {
        preference: sent.preference,
        clock,
        system,
        revision: sent.baseRevision + 1,
        conflict: false,
      };
    },
  });
  return saves;
}

afterEach(() => {
  delete (globalThis as unknown as { go?: unknown }).go;
  setWindowClock("12");
});

describe("ClockSettings", () => {
  // Each choice shows the same afternoon on its own clock.
  it("shows each clock as the time it writes, with Windows' own marked", async () => {
    stub("24");
    render(<ClockSettings />);
    expect(await screen.findByLabelText("Clock")).toHaveDisplayValue("As Windows does, 15:40");
    expect(screen.getByRole("option", { name: "12-hour, 3:40 PM" })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "24-hour, 15:40" })).toBeInTheDocument();
  });

  // Where there is no regional format to follow, the first choice offered to
  // follow Windows anyway.
  it.each([
    ["darwin", "ZeitBoard's default, 3:40 PM"],
    ["linux", "As your desktop does, 3:40 PM"],
  ])("names what is followed on %s", async (platform, shown) => {
    install({
      GetClockSetting: async () => ({
        preference: "system",
        clock: "12",
        system: "12",
        platform,
        revision: 1,
        conflict: false,
      }),
    });
    render(<ClockSettings />);
    expect(await screen.findByLabelText("Clock")).toHaveDisplayValue(shown);
    expect(screen.queryByText(/Windows/)).toBeNull();
  });

  // The browser's clock once stood in for a desktop that did not answer, and
  // offered "As Windows does" on any system.
  it("says the setting could not be read rather than stand in for it", async () => {
    install({
      GetClockSetting: async () => {
        throw new Error("not ready");
      },
    });
    render(<ClockSettings />);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The clock setting could not be read.",
    );
    expect(screen.queryByLabelText("Clock")).toBeNull();
  });

  // Outside the desktop the clock is the browser's, and was offered as
  // Windows' on any system.
  it("names the browser's clock as the browser's outside the desktop", async () => {
    render(<ClockSettings />);
    expect(await screen.findByLabelText("Clock")).toHaveDisplayValue(/^As this browser does/);
    expect(screen.queryByText(/Windows/)).toBeNull();
  });

  it("saves a choice and puts it in use at once", async () => {
    const saves = stub("12");
    render(<ClockSettings />);
    fireEvent.change(await screen.findByLabelText("Clock"), { target: { value: "24" } });
    await waitFor(() => expect(saves).toEqual([{ preference: "24", baseRevision: 1 }]));
    await waitFor(() => expect(windowClock()).toBe("24"));
    expect(screen.getByLabelText("Clock")).toHaveValue("24");
  });

  it("says when another edit won", async () => {
    install({
      GetClockSetting: async () => ({
        preference: "system",
        clock: "12",
        system: "12",
        revision: 1,
        conflict: false,
      }),
      SaveClockSetting: async () => ({
        preference: "12",
        clock: "12",
        system: "12",
        revision: 4,
        conflict: true,
      }),
    });
    render(<ClockSettings />);
    fireEvent.change(await screen.findByLabelText("Clock"), { target: { value: "24" } });
    expect(await screen.findByText(/yours was not/)).toBeVisible();
    expect(screen.getByLabelText("Clock")).toHaveValue("12");
  });
});
