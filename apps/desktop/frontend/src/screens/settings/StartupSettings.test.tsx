import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { StartupSettings } from "./StartupSettings";

const initial = {
  available: true,
  registered: false,
  matchesCurrent: false,
  startHidden: false,
  trayAvailable: true,
  goesOn: true,
  message: "",
};
function install(app: Record<string, unknown>) {
  (globalThis as unknown as { go?: unknown }).go = { main: { App: app } };
}
afterEach(() => {
  delete (globalThis as unknown as { go?: unknown }).go;
});

it("starts at sign-in once the owner ticks it, and never before", async () => {
  const save = vi.fn(async (input: { enabled: boolean; startHidden: boolean }) => ({
    ...initial,
    registered: input.enabled,
    matchesCurrent: input.enabled,
    startHidden: input.startHidden,
  }));
  install({ GetStartupSettings: async () => initial, SetStartupSettings: save });
  render(<StartupSettings />);
  const start = screen.getByLabelText("Start when I sign in");
  // Until it is known, it can be neither read as off nor changed.
  expect(start).toBeDisabled();
  await waitFor(() => expect(start).toBeEnabled());
  expect(save).not.toHaveBeenCalled();
  expect(screen.getByLabelText("Start with the window hidden")).toBeDisabled();

  fireEvent.click(start);
  await waitFor(() => expect(start).toBeChecked());
  expect(save).toHaveBeenLastCalledWith({ enabled: true, startHidden: true });

  const hidden = screen.getByLabelText("Start with the window hidden");
  fireEvent.click(hidden);
  await waitFor(() => expect(hidden).not.toBeChecked());
  expect(save).toHaveBeenLastCalledWith({ enabled: true, startHidden: false });
});

it("says when another copy starts, and offers this one instead", async () => {
  const save = vi.fn(async () => ({ ...initial, registered: true, matchesCurrent: true }));
  install({
    GetStartupSettings: async () => ({ ...initial, registered: true }),
    SetStartupSettings: save,
  });
  render(<StartupSettings />);
  await screen.findByText("Another copy of ZeitBoard starts now");
  fireEvent.click(screen.getByRole("button", { name: "Start this one instead" }));
  await waitFor(() =>
    expect(screen.queryByText("Another copy of ZeitBoard starts now")).toBeNull(),
  );
  expect(save).toHaveBeenCalledWith({ enabled: true, startHidden: true });
});

it("allows explicit quit when the tray is unavailable and does not offer hiding", async () => {
  const quit = vi.fn(async () => undefined);
  install({
    GetStartupSettings: async () => ({ ...initial, trayAvailable: false, goesOn: false }),
    QuitApp: quit,
  });
  render(<StartupSettings />);
  await screen.findByText(/could not put its icon beside the clock/);
  // Not also told, beside it, that closing hides the window in the tray.
  expect(screen.queryByText(/goes on beside the clock/)).toBeNull();
  expect(screen.queryByRole("button", { name: "Hide the window" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Quit ZeitBoard" }));
  await waitFor(() => expect(quit).toHaveBeenCalledOnce());
});

// The usual desktop on Linux shows no icon, and ZeitBoard goes on all the same.
it("says how the window comes back where there is no icon", async () => {
  install({
    GetStartupSettings: async () => ({ ...initial, trayAvailable: false, goesOn: true }),
  });
  render(<StartupSettings />);
  await screen.findByText("ZeitBoard goes on in the background. Open it again to see it");
  expect(screen.getByRole("button", { name: "Hide the window" })).toBeVisible();
  expect(screen.queryByText(/beside the clock/)).toBeNull();
});

// Settings spoke of Windows on every system, and offered a switch that could
// never be saved where ZeitBoard does not register itself.
it("says what starts ZeitBoard where it cannot start itself", async () => {
  const message =
    "ZeitBoard does not add itself to a Mac's login items. To open it when you sign in, add it in System Settings › General › Login Items.";
  install({ GetStartupSettings: async () => ({ ...initial, available: false, message }) });
  render(<StartupSettings />);
  await screen.findByText(message);
  expect(screen.getAllByText(message)).toHaveLength(1);
  expect(screen.queryByRole("checkbox")).toBeNull();
  expect(screen.queryByText(/Windows/)).toBeNull();
});

it("does not disguise missing startup services as an off registration", async () => {
  render(<StartupSettings />);
  await screen.findByText(/ZeitBoard app, not in a preview/);
  expect(screen.queryByRole("checkbox")).toBeNull();
  // Nor is a tray claimed, or denied, before it is known whether there is one.
  expect(screen.queryByText("Closing the window")).toBeNull();
  // It is read again by itself, as on coming back to the window.
  install({ GetStartupSettings: async () => initial });
  window.dispatchEvent(new Event("focus"));
  await waitFor(() => expect(screen.getByLabelText("Start when I sign in")).toBeEnabled());
  expect(screen.queryByRole("alert")).toBeNull();
});
