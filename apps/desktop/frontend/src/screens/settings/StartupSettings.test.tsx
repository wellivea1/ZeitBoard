import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { StartupSettings } from "./StartupSettings";

const initial = {
  available: true,
  registered: false,
  matchesCurrent: false,
  startHidden: false,
  trayAvailable: true,
  message: "",
};
function install(app: Record<string, unknown>) {
  (globalThis as unknown as { go?: unknown }).go = { main: { App: app } };
}
afterEach(() => {
  delete (globalThis as unknown as { go?: unknown }).go;
});

it("only saves startup after the owner chooses and submits it", async () => {
  const save = vi.fn(async (input: { enabled: boolean; startHidden: boolean }) => ({
    ...initial,
    registered: input.enabled,
    matchesCurrent: input.enabled,
    startHidden: input.startHidden,
  }));
  install({ GetStartupSettings: async () => initial, SetStartupSettings: save });
  render(<StartupSettings />);
  await screen.findByText("Off");
  expect(save).not.toHaveBeenCalled();
  fireEvent.click(screen.getByLabelText("Start ZeitBoard when I sign in"));
  expect(save).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await screen.findByText("On");
  expect(save).toHaveBeenCalledWith({ enabled: true, startHidden: true });
  expect(screen.getByRole("status")).toHaveTextContent("Saved. ZeitBoard starts when you sign in.");
});

it("allows explicit quit when the tray is unavailable and prevents hiding", async () => {
  const quit = vi.fn(async () => undefined);
  install({
    GetStartupSettings: async () => ({ ...initial, trayAvailable: false }),
    QuitApp: quit,
  });
  render(<StartupSettings />);
  await screen.findByText(/could not put its icon beside the clock/);
  // Not also told, beside it, that closing hides the window in the tray.
  expect(screen.queryByText(/leaves ZeitBoard running beside the clock/)).toBeNull();
  expect(screen.getByRole("button", { name: "Hide the window" })).toBeDisabled();
  fireEvent.click(screen.getByRole("button", { name: "Quit ZeitBoard" }));
  await waitFor(() => expect(quit).toHaveBeenCalledOnce());
});

// Settings spoke of Windows on every system, and offered a switch that could
// never be saved where ZeitBoard does not register itself.
it("says what starts ZeitBoard where it cannot start itself", async () => {
  const message =
    "ZeitBoard does not add itself to a Mac's login items. To open it when you sign in, add it in System Settings › General › Login Items.";
  install({ GetStartupSettings: async () => ({ ...initial, available: false, message }) });
  render(<StartupSettings />);
  await screen.findByText(message);
  expect(screen.getByText("Not offered here")).toBeInTheDocument();
  expect(screen.getAllByText(message)).toHaveLength(1);
  expect(screen.queryByLabelText("Start ZeitBoard when I sign in")).toBeNull();
  expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  expect(screen.queryByText(/Windows/)).toBeNull();
});

it("does not disguise missing startup services as an off registration", async () => {
  render(<StartupSettings />);
  await screen.findByText(/ZeitBoard app, not in a preview/);
  // Nor is a tray claimed, or denied, before it is known whether there is one.
  expect(screen.queryByText(/leaves ZeitBoard running beside the clock/)).toBeNull();
  expect(screen.queryByText(/could not put its icon beside the clock/)).toBeNull();
  expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  install({ GetStartupSettings: async () => initial });
  fireEvent.click(screen.getByRole("button", { name: "Check again" }));
  await screen.findByText("Off");
  expect(screen.getByRole("button", { name: "Save" })).toBeEnabled();
});
