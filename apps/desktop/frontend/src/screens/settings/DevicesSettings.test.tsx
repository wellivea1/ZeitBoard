import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { DevicesSettings } from "./DevicesSettings";

const thisComputer = { id: "device_1", name: "HOME-PC", kind: "computer", thisComputer: true };
const phone = {
  id: "device_2",
  name: "Pixel 10",
  kind: "phone",
  thisComputer: false,
  lastSeenAt: "2026-12-23T14:47:00Z",
};
const alone = {
  server: "none",
  serverName: "",
  appOnly: false,
  devices: [{ ...thisComputer, id: "" }],
  unanswered: false,
  blocked: false,
};
const together = {
  ...alone,
  server: "here",
  serverName: "HOME-PC",
  devices: [thisComputer, phone],
};
const elsewhere = { ...together, server: "elsewhere", serverName: "SHELF" };
const inStep = { enabled: true, status: "connected", lastSyncAt: "2026-12-23T14:50:00Z" };
const shape = "M0 0h7v1h-7zM14 0h1v1h-1z";
const code = (id: string, minutes: number, extra = {}) => ({
  id,
  code: "K7QM 2XPD 9RTA VHC4",
  qrCode: { size: 29, path: shape },
  expiresAt: new Date(Date.now() + minutes * 60_000).toISOString(),
  state: "waiting",
  ...extra,
});

function app<T extends Record<string, (input?: unknown) => Promise<unknown>>>(methods: T) {
  const all = {
    GetDevices: vi.fn(async () => alone),
    GetBackendSyncStatus: vi.fn(async () => ({ enabled: false, status: "off" })),
    ClosePairing: vi.fn(async () => null),
    ...methods,
  };
  (globalThis as { go?: unknown }).go = { main: { App: all } };
  return all;
}

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  vi.setSystemTime(new Date("2026-12-23T14:51:00Z"));
});
afterEach(() => {
  vi.useRealTimers();
  delete (globalThis as { go?: unknown }).go;
});

it("lists this computer first, and how long since each device was in step", async () => {
  const old = {
    ...phone,
    id: "device_3",
    name: "Laptop",
    kind: "computer",
    lastSeenAt: "2026-11-02T14:47:00Z",
  };
  app({ GetDevices: async () => ({ ...together, devices: [thisComputer, phone, old] }) });
  render(<DevicesSettings />);
  expect(await screen.findByText("Pixel 10")).toBeVisible();
  expect(
    screen.getByText("This computer. It keeps the others in step while ZeitBoard runs."),
  ).toBeVisible();
  expect(screen.getByText("In step 4 minutes ago")).toBeVisible();
  expect(screen.getByText("Not in touch since November 2")).toBeVisible();
});

it("shows a QR Code or a code to type, until the phone comes", async () => {
  let state: unknown = code("pairing_1", 10, { code: "" });
  const methods = app({
    OpenPairing: vi.fn(async () => code("pairing_1", 10)),
    GetPairing: vi.fn(async () => state),
  });
  render(<DevicesSettings />);
  fireEvent.click(await screen.findByRole("button", { name: "Show the QR Code" }));
  const drawn = await screen.findByRole("img", { name: "QR Code that connects the device" });
  expect(drawn.querySelector("path")).toHaveAttribute("d", shape);
  expect(screen.queryByText("K7QM 2XPD 9RTA VHC4")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Type a code instead" }));
  expect(screen.getByText("K7QM 2XPD 9RTA VHC4")).toBeVisible();

  state = { id: "pairing_1", state: "connected", device: phone };
  methods.GetDevices.mockResolvedValue(together as never);
  await act(() => vi.advanceTimersByTimeAsync(1600));
  expect(await screen.findByText("Pixel 10 is connected.")).toBeVisible();
  // It is in the list without opening the page again.
  expect(await screen.findByText("In step 4 minutes ago")).toBeVisible();
});

it("renews its code before the end, and still takes the one before", async () => {
  const states: Record<string, unknown> = {};
  let made = 0;
  const methods = app({
    OpenPairing: vi.fn(async () => {
      made += 1;
      const next = code(`pairing_${made}`, 10);
      states[next.id] = next;
      return next;
    }),
    GetPairing: vi.fn(async (input: unknown) => states[(input as { id: string }).id]),
  });
  const { unmount } = render(<DevicesSettings />);
  fireEvent.click(await screen.findByRole("button", { name: "Show the QR Code" }));
  await screen.findByRole("img", { name: "QR Code that connects the device" });
  await act(() => vi.advanceTimersByTimeAsync(8.2 * 60_000));
  expect(methods.OpenPairing).toHaveBeenCalledTimes(1);
  await act(() => vi.advanceTimersByTimeAsync(0.5 * 60_000));
  expect(methods.OpenPairing).toHaveBeenCalledTimes(2);
  // A phone that read the first one a moment ago is not turned away.
  states.pairing_1 = { id: "pairing_1", state: "connected", device: phone };
  await act(() => vi.advanceTimersByTimeAsync(1600));
  expect(await screen.findByText("Pixel 10 is connected.")).toBeVisible();
  // Leaving ends what nobody used.
  unmount();
  await waitFor(() => expect(methods.ClosePairing).toHaveBeenCalledWith({ id: "pairing_2" }));
  expect(methods.ClosePairing).not.toHaveBeenCalledWith({ id: "pairing_1" });
});

// Linux' firewalls cannot be asked, so the owner is given the words.
it("gives the command that lets a phone past a firewall", async () => {
  const command = "sudo ufw allow 47115";
  const writeText = vi.fn(async () => undefined);
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText } });
  app({
    OpenPairing: async () => ({ ...code("pairing_1", 10), letIn: command }),
    GetPairing: async () => code("pairing_1", 10),
  });
  render(<DevicesSettings />);
  fireEvent.click(await screen.findByRole("button", { name: "Show the QR Code" }));
  expect(await screen.findByText(command)).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "Copy" }));
  expect(await screen.findByRole("button", { name: "Copied" })).toBeVisible();
  expect(writeText).toHaveBeenCalledWith(command);
});

it("has Windows ask first, and says what a No means", async () => {
  let open = false;
  const answers = [
    () => Promise.reject("Windows was told No, so your phone cannot reach this computer."),
    async () => {
      open = true;
      return null;
    },
  ];
  app({
    OpenPairing: async () => (open ? code("pairing_1", 10) : { state: "ended", blocked: true }),
    GetPairing: async () => code("pairing_1", 10),
    AllowDevices: async () => answers.shift()?.(),
  });
  render(<DevicesSettings />);
  fireEvent.click(await screen.findByRole("button", { name: "Show the QR Code" }));
  expect(await screen.findByRole("heading", { name: "Windows asks you once" })).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "Ask Windows" }));
  expect(
    await screen.findByRole("heading", { name: "Windows is keeping your phone out" }),
  ).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "Ask Windows again" }));
  expect(
    await screen.findByRole("img", { name: "QR Code that connects the device" }),
  ).toBeVisible();
});

it("removes a device only after saying what that does", async () => {
  const remove = vi.fn(async () => ({ ...together, devices: [thisComputer] }));
  const methods = app({ GetDevices: vi.fn(async () => together), RemoveDevice: remove });
  render(<DevicesSettings />);
  fireEvent.click(await screen.findByRole("button", { name: "Remove" }));
  expect(
    screen.getByText("Pixel 10 keeps what it has, and is no longer kept in step."),
  ).toBeVisible();
  expect(remove).not.toHaveBeenCalled();
  methods.GetDevices.mockResolvedValue({ ...together, devices: [thisComputer] } as never);
  fireEvent.click(screen.getByRole("button", { name: "Remove Pixel 10" }));
  await waitFor(() => expect(screen.queryByText("Pixel 10")).toBeNull());
  expect(remove).toHaveBeenCalledWith({ id: "device_2", name: "" });
});

it("renames this computer", async () => {
  const rename = vi.fn(async () => ({
    ...together,
    devices: [{ ...thisComputer, name: "Study" }, phone],
  }));
  const methods = app({ GetDevices: vi.fn(async () => together), RenameDevice: rename });
  render(<DevicesSettings />);
  fireEvent.click(await screen.findByRole("button", { name: "Rename" }));
  const field = screen.getByLabelText("A name for this computer");
  expect(field).toHaveValue("HOME-PC");
  methods.GetDevices.mockResolvedValue({
    ...together,
    devices: [{ ...thisComputer, name: "Study" }, phone],
  } as never);
  fireEvent.change(field, { target: { value: "Study" } });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  expect(await screen.findByText("Study")).toBeVisible();
  expect(rename).toHaveBeenCalledWith({ id: "device_1", name: "Study" });
});

it("joins a server of one's own by its code, with an address only when asked for", async () => {
  const join = vi.fn(async () => elsewhere);
  const methods = app({ GetDevices: vi.fn(async () => together), JoinServer: join });
  render(<DevicesSettings />);
  fireEvent.click(await screen.findByRole("button", { name: "Connect one" }));
  expect(
    screen.getByText(/Connect your phone again there, and sign in to ChatGPT again/),
  ).toBeVisible();
  const form = screen.getByRole("form", { name: "Your server's code" });
  const connect = within(form).getByRole("button", { name: "Connect" });
  fireEvent.change(within(form).getByLabelText("Code"), { target: { value: "m4tz 8whc 3kpd" } });
  expect(connect).toBeDisabled();
  fireEvent.change(within(form).getByLabelText("Code"), {
    target: { value: "m4tz-8whc-3kpd-6qxr" },
  });
  expect(connect).toBeEnabled();
  fireEvent.click(within(form).getByRole("button", { name: "It is not on this network" }));
  fireEvent.change(within(form).getByLabelText("Address"), {
    target: { value: "zeitboard.example.com" },
  });
  methods.GetDevices.mockResolvedValue(elsewhere as never);
  fireEvent.click(connect);
  expect(await screen.findByText("SHELF")).toBeVisible();
  expect(join).toHaveBeenCalledWith({
    code: "m4tz-8whc-3kpd-6qxr",
    address: "zeitboard.example.com",
  });
  expect(screen.queryByText("Without this computer")).toBeNull();
});

it("says how a server elsewhere stands, syncs and disconnects", async () => {
  const leave = vi.fn(async () => alone);
  const methods = app({
    GetDevices: vi.fn(async () => elsewhere),
    GetBackendSyncStatus: async () => ({ ...inStep, taskConflictCount: 2 }),
    SyncNow: async () => ({ ...inStep, pushedCount: 1, pulledCount: 2 }),
    LeaveServer: leave,
  });
  render(<DevicesSettings />);
  expect(
    await screen.findByText(/Keeps your devices in step\. This computer last was today at/),
  ).toBeVisible();
  expect(screen.getByText("2 tasks have two versions")).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "Sync now" }));
  expect(await screen.findByText("In step. Sent 1, received 2.")).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "Disconnect" }));
  expect(leave).not.toHaveBeenCalled();
  methods.GetDevices.mockResolvedValue(alone as never);
  fireEvent.click(screen.getByRole("button", { name: "Disconnect this computer" }));
  await waitFor(() => expect(screen.queryByText("SHELF")).toBeNull());
  expect(screen.getByText("Without this computer")).toBeVisible();
});

it("asks for the server's code first where only the app was set up", async () => {
  const here = vi.fn(async () => alone);
  const methods = app({
    GetDevices: vi.fn(async () => ({ ...alone, appOnly: true })),
    UseThisComputer: here,
  });
  render(<DevicesSettings />);
  expect(await screen.findByRole("heading", { name: "Your ZeitBoard server" })).toBeVisible();
  expect(screen.queryByRole("button", { name: "Show the QR Code" })).toBeNull();
  methods.GetDevices.mockResolvedValue(alone as never);
  fireEvent.click(screen.getByRole("button", { name: "Use this computer instead" }));
  expect(await screen.findByRole("button", { name: "Show the QR Code" })).toBeVisible();
});

it("offers to answer on a network where nothing was ever connected", async () => {
  const answer = vi.fn(async () => together);
  const methods = app({
    GetDevices: vi.fn(async () => ({ ...together, unanswered: true })),
    AnswerDevicesHere: answer,
  });
  render(<DevicesSettings />);
  const button = await screen.findByRole("button", { name: "Answer on this network too" });
  methods.GetDevices.mockResolvedValue(together as never);
  fireEvent.click(button);
  await waitFor(() =>
    expect(screen.queryByText("Your devices cannot reach this computer here")).toBeNull(),
  );
  expect(answer).toHaveBeenCalled();
});

it("says when Windows keeps the devices out, and asks it again", async () => {
  const allow = vi.fn(async () => {
    throw "Windows was told No, so your phone cannot reach this computer.";
  });
  const methods = app({
    GetDevices: vi.fn(async () => ({ ...together, blocked: true })),
    AllowDevices: allow,
  });
  render(<DevicesSettings />);
  expect(await screen.findByText("Windows is keeping your devices out")).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "Ask Windows again" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("told No");
  allow.mockResolvedValue(undefined as never);
  methods.GetDevices.mockResolvedValue(together as never);
  fireEvent.click(screen.getByRole("button", { name: "Ask Windows again" }));
  await waitFor(() => expect(screen.queryByText("Windows is keeping your devices out")).toBeNull());
});

it("shows only a QR Code that the app drew", async () => {
  app({
    OpenPairing: async () =>
      code("pairing_1", 10, { qrCode: { size: 29, path: 'M0 0"/><script>' } }),
    GetPairing: async () => code("pairing_1", 10),
  });
  const { container } = render(<DevicesSettings />);
  fireEvent.click(await screen.findByRole("button", { name: "Show the QR Code" }));
  await screen.findByText("Waiting for the device");
  expect(container.querySelector("path")?.getAttribute("d")).toBe("");
});
