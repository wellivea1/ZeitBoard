import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { localZone } from "../../utils/civilTime";
import { ActivityCollectionSettings } from "./ActivityCollectionSettings";

const initial = {
  enabled: false,
  running: false,
  supported: true,
  zoneId: "UTC",
  recordCount: 4,
  lastError: "",
};
function install(app: Record<string, unknown>) {
  (globalThis as unknown as { go?: unknown }).go = { main: { App: app } };
}
afterEach(() => {
  delete (globalThis as unknown as { go?: unknown }).go;
});

const record = () => screen.getByLabelText("Record when this computer is in use");

it("records only once the owner ticks it, and lets them delete what was kept", async () => {
  const set = vi.fn(async (input: { enabled: boolean; zoneId: string }) => ({
    ...initial,
    ...input,
    running: input.enabled,
  }));
  const erase = vi.fn(async () => ({ ...initial, recordCount: 0 }));
  install({
    GetActivityCollection: async () => initial,
    SetActivityCollection: set,
    DeleteActivityData: erase,
  });
  render(<ActivityCollectionSettings />);
  // What it records, and that it stays here, is said beside the box.
  expect(record()).toHaveAccessibleDescription(/nothing else\. It never leaves this computer/);
  await waitFor(() => expect(record()).toBeEnabled());
  expect(record()).not.toBeChecked();
  expect(set).not.toHaveBeenCalled();
  fireEvent.click(record());
  await waitFor(() => expect(record()).toBeChecked());
  // On this computer's own clock.
  expect(set).toHaveBeenCalledWith({ enabled: true, zoneId: localZone() });

  fireEvent.click(screen.getByRole("button", { name: "Delete activity" }));
  const eraseButton = screen.getByRole("button", { name: "Delete it all" });
  expect(eraseButton).toBeDisabled();
  expect(erase).not.toHaveBeenCalled();
  fireEvent.change(screen.getByLabelText("Type DELETE to confirm"), {
    target: { value: "DELETE" },
  });
  fireEvent.click(eraseButton);
  await waitFor(() => expect(erase).toHaveBeenCalledWith("DELETE"));
  await waitFor(() => expect(record()).not.toBeChecked());
  expect(screen.getByText("Nothing yet")).toBeVisible();
  expect(screen.queryByRole("button", { name: "Delete activity" })).toBeNull();
});

it("says that it could not be read, rather than showing it off, and reads it again", async () => {
  render(<ActivityCollectionSettings />);
  await screen.findByText(/ZeitBoard app, not in a preview/);
  expect(screen.queryByRole("checkbox")).toBeNull();
  install({ GetActivityCollection: async () => ({ enabled: true }) });
  window.dispatchEvent(new Event("focus"));
  await screen.findByText(/Something went wrong inside ZeitBoard/);
  install({ GetActivityCollection: async () => initial });
  window.dispatchEvent(new Event("focus"));
  await waitFor(() => expect(record()).toBeEnabled());
  expect(screen.queryByRole("alert")).toBeNull();
});

it("shows a failed collector as stopped and requires an explicit retry", async () => {
  const failed = { ...initial, enabled: true, lastError: "Records could not be saved." };
  const set = vi.fn(async () => ({ ...failed, running: true, lastError: "" }));
  install({ GetActivityCollection: async () => failed, SetActivityCollection: set });
  render(<ActivityCollectionSettings />);
  await screen.findByText("It has stopped");
  expect(screen.getByText("Records could not be saved.")).toBeVisible();
  expect(set).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  await waitFor(() => expect(screen.queryByText("It has stopped")).toBeNull());
  expect(set).toHaveBeenCalledWith({ enabled: true, zoneId: localZone() });
});

// Away from Windows nothing records desktop activity. Where nothing ever did,
// there is nothing to say about it.
it("leaves out what this system cannot record", async () => {
  const read = vi.fn(async () => ({ ...initial, supported: false, recordCount: 0 }));
  install({ GetActivityCollection: read });
  const { container } = render(<ActivityCollectionSettings />);
  await waitFor(() => expect(read).toHaveBeenCalled());
  await waitFor(() => expect(container).toBeEmptyDOMElement());
});

it("says so where records came along from Windows", async () => {
  install({
    GetActivityCollection: async () => ({ ...initial, supported: false, recordCount: 6 }),
  });
  render(<ActivityCollectionSettings />);
  await screen.findByText("ZeitBoard cannot record this on this system");
  expect(screen.queryByRole("checkbox")).toBeNull();
  expect(screen.queryByRole("button", { name: "Stop recording" })).toBeNull();
  expect(screen.queryByText(/Windows/)).toBeNull();
});

// Left on where it cannot run, as in a data folder brought from Windows, it can
// only be turned off: Retry, which the desktop always refuses there, is gone.
it("offers only turning off collection left on where it cannot run", async () => {
  const off = vi.fn(async () => ({ ...initial, supported: false }));
  install({
    GetActivityCollection: async () => ({
      ...initial,
      supported: false,
      enabled: true,
      lastError: "Activity collection is unavailable on this platform.",
    }),
    SetActivityCollection: off,
  });
  render(<ActivityCollectionSettings />);
  await screen.findByText("ZeitBoard cannot record this on this system");
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Stop recording" }));
  await waitFor(() => expect(off).toHaveBeenCalledWith({ enabled: false, zoneId: "UTC" }));
});

// Reading Windows' log is a choice of its own: it says what it reads before it
// is made, and waits for desktop activity to be on.
it("offers to read sleep and wake from Windows once activity is on", async () => {
  const powerLog = { supported: true, enabled: false, entries: 0, sinceLabel: "", lastError: "" };
  const read = vi.fn(async () => ({
    ...initial,
    enabled: true,
    running: true,
    recordCount: 14,
    powerLog: { ...powerLog, enabled: true, entries: 10, sinceLabel: "Oct 1, 2026" },
  }));
  install({
    GetActivityCollection: async () => ({ ...initial, powerLog }),
    SetPowerLogReading: read,
  });
  const { unmount } = render(<ActivityCollectionSettings />);
  const log = await screen.findByLabelText("Read sleep and wake from Windows");
  expect(log).toHaveAccessibleDescription(
    /slept, woke, shut down and started, and nothing else\. Turn on the recording above first/,
  );
  expect(log).toBeDisabled();
  unmount();

  install({
    GetActivityCollection: async () => ({ ...initial, enabled: true, running: true, powerLog }),
    SetPowerLogReading: read,
  });
  render(<ActivityCollectionSettings />);
  fireEvent.click(await screen.findByLabelText("Read sleep and wake from Windows"));
  await screen.findByText("10 times, from Oct 1, 2026.");
  expect(read).toHaveBeenCalledWith({ enabled: true });
  expect(screen.getByLabelText("Read sleep and wake from Windows")).toBeChecked();
});
