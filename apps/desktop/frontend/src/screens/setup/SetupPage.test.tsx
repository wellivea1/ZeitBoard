import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { overviewUnavailable } from "../../data/overview";
import { normalizeSetup, type Setup, type SetupStepId } from "../../data/setup";
import { SetupPage } from "./SetupPage";

interface Stand {
  id: SetupStepId;
  done?: boolean;
  skipped?: boolean;
  summary?: string;
}

const five: Stand[] = [
  { id: "phone" },
  { id: "nights" },
  { id: "calendar" },
  { id: "assistant" },
  { id: "computer" },
  { id: "reaching" },
];
const answer = (steps: Stand[], more: object = {}) => ({
  open: true,
  appOnly: false,
  steps: steps.map((step) => ({
    done: false,
    skipped: false,
    unavailable: false,
    summary: "",
    ...step,
  })),
  ...more,
});
const read = (value: unknown) => {
  const setup = normalizeSetup(value);
  if (!setup) throw new Error("not a setup");
  return setup;
};

const drawing = { size: 21, path: "M0 0h7v1h-7z" };
const startup = {
  available: true,
  registered: false,
  matchesCurrent: false,
  startHidden: true,
  trayAvailable: true,
  goesOn: true,
  message: "",
};

function install(methods: Record<string, unknown>) {
  vi.stubGlobal("go", {
    main: {
      App: {
        GetPhoneApp: async () => ({ address: "https://example.test/", qrCode: drawing }),
        GetStartupSettings: async () => startup,
        GetSleepImports: async () => [],
        ...methods,
      },
    },
  });
}

function Page({ first, onChange }: { first: unknown; onChange?: (setup: Setup) => void }) {
  const [setup, setSetup] = useState(() => read(first));
  return (
    <SetupPage
      setup={setup}
      overview={{ ...overviewUnavailable, status: "empty", progress: { nights: 2, needed: 7 } }}
      onChange={(next) => {
        setSetup(next);
        onChange?.(next);
      }}
    />
  );
}

const rows = () => screen.getAllByRole("listitem").filter((row) => row.matches(".setup-row"));
const opened = () => rows().filter((row) => row.matches("[data-open]"));

beforeEach(() => window.localStorage.setItem("zeitboard.assistant.chatgptWelcomed", "true"));
afterEach(() => vi.unstubAllGlobals());

describe("SetupPage", () => {
  it("is five rows with the first open, and counts the nights beside them", async () => {
    install({});
    render(<Page first={answer(five)} />);
    expect(rows()).toHaveLength(5);
    expect(opened()).toHaveLength(1);
    expect(opened()[0]).toHaveTextContent("Put the app on your phone");
    expect(
      await screen.findByRole("img", { name: "QR Code that opens the download on your phone" }),
    ).toBeVisible();
    expect(screen.getByText("2 of 7 nights.")).toBeVisible();
    expect(screen.getByRole("region", { name: "Record" })).toBeInTheDocument();
  });

  it("goes on to the next row when one is skipped, and takes any order", async () => {
    const skip = vi.fn(async () =>
      answer(five.map((step) => (step.id === "phone" ? { ...step, skipped: true } : step))),
    );
    install({ SkipSetupStep: skip });
    render(<Page first={answer(five)} />);
    fireEvent.click(screen.getByRole("button", { name: "Skip" }));
    await waitFor(() => expect(opened()[0]).toHaveTextContent("Drop a file here"));
    expect(skip).toHaveBeenCalledWith({ step: "phone" });
    await waitFor(() =>
      expect(screen.getByRole("heading", { name: "Nights you already have" })).toHaveFocus(),
    );
    fireEvent.click(screen.getByRole("button", { name: "Set up: Your calendar" }));
    expect(opened()).toHaveLength(1);
    expect(opened()[0]).toHaveTextContent("Integrate calendar");
  });

  it("opens where it was left: past what is done, and last at Finish", () => {
    install({});
    const { unmount } = render(
      <Page
        first={answer([
          { id: "phone", done: true, summary: "Pixel 10, connected" },
          { id: "nights", skipped: true },
          { id: "calendar" },
          { id: "assistant" },
          { id: "computer" },
        ])}
      />,
    );
    expect(opened()[0]).toHaveTextContent("Your calendar");
    expect(rows()[0]).toHaveTextContent("Pixel 10, connected");
    expect(within(rows()[0]!).getByRole("button", { name: /^Change/ })).toBeVisible();
    unmount();
    render(<Page first={answer(five.map((step) => ({ ...step, skipped: true })))} />);
    expect(opened()[0]).toHaveTextContent("Finish");
  });

  it("reads a calendar from its address, and goes on", async () => {
    const report = {
      sourceId: "calendar_1",
      label: "Family",
      kind: "ics",
      readOnly: true,
      imported: true,
      eventCount: 3,
      busyCount: 2,
      allDayCount: 1,
      coverageStartAt: "2026-12-01T00:00:00Z",
      coverageEndAt: "2027-06-01T00:00:00Z",
      coverageLabel: "December to June",
      previewTruncated: true,
      events: [],
      message: "3 events.",
    };
    const subscribe = vi.fn(async (): Promise<unknown> => {
      throw "That address opens a web page, not a calendar. The address of a calendar usually ends in .ics.";
    });
    const done = five.map((step) =>
      step.id === "calendar" ? { ...step, done: true, summary: "1 calendar" } : step,
    );
    const open = vi.fn(async () => undefined);
    install({
      SubscribeCalendar: subscribe,
      GetSetup: async () => answer(done),
      OpenSetupPage: open,
    });
    render(<Page first={answer(five)} />);
    fireEvent.click(screen.getByRole("button", { name: "Set up: Your calendar" }));
    fireEvent.click(screen.getByRole("button", { name: "Open it" }));
    expect(open).toHaveBeenCalledWith({ page: "google-calendar" });
    fireEvent.change(screen.getByLabelText("Secret address"), {
      target: { value: " https://calendar.google.com/calendar/ical/x/basic.ics " },
    });
    fireEvent.click(screen.getByRole("button", { name: "Read it" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("opens a web page");
    subscribe.mockResolvedValue(report);
    fireEvent.click(screen.getByRole("button", { name: "Read it" }));
    await waitFor(() => expect(rows()[2]).toHaveTextContent("1 calendar"));
    expect(subscribe).toHaveBeenLastCalledWith({
      address: "https://calendar.google.com/calendar/ical/x/basic.ics",
      label: "",
    });
    expect(opened()[0]).toHaveTextContent("Continue with ChatGPT");
  });

  it("says what OpenAI is sent, and waits for the browser", async () => {
    let finish: (value: unknown) => void = () => undefined;
    const again = vi.fn(async () => undefined);
    const signedIn = five.map((step) =>
      step.id === "assistant"
        ? { ...step, done: true, summary: "Signed in as you@example.com" }
        : step,
    );
    install({
      ConnectChatGPT: () => new Promise((resolve) => (finish = resolve)),
      ReopenChatGPTSignIn: again,
      GetSetup: async () => answer(signedIn),
    });
    render(<Page first={answer(five)} />);
    fireEvent.click(screen.getByRole("button", { name: "Set up: The assistant" }));
    expect(screen.getByText("It is never sent")).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Continue with ChatGPT" }));
    expect(screen.getByText("Sign in to ChatGPT in your browser")).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Open the page again" }));
    expect(again).toHaveBeenCalled();
    finish({ reachable: true, offered: true, state: "connected", email: "you@example.com" });
    await waitFor(() => expect(rows()[3]).toHaveTextContent("Signed in as you@example.com"));
  });

  it("finishes, with nothing on that was not ticked", async () => {
    const finish = vi.fn(async () => answer(five, { open: false }));
    const save = vi.fn(async () => ({ ...startup, registered: true, matchesCurrent: true }));
    const changed = vi.fn();
    install({ FinishSetup: finish, SetStartupSettings: save });
    render(<Page first={answer(five)} onChange={changed} />);
    fireEvent.click(screen.getByRole("button", { name: "Set up: This computer" }));
    const start = await screen.findByRole("checkbox", { name: "Start ZeitBoard when I sign in" });
    expect(start).not.toBeChecked();
    fireEvent.click(screen.getByRole("button", { name: "Finish" }));
    await waitFor(() =>
      expect(changed).toHaveBeenCalledWith(expect.objectContaining({ open: false })),
    );
    expect(save).not.toHaveBeenCalled();
  });

  it("begins with the server where only the app was installed", async () => {
    const here = vi.fn(async () => ({ server: "none", devices: [] }));
    install({ UseThisComputer: here, GetSetup: async () => answer(five) });
    render(<Page first={answer([{ id: "server" }, ...five], { appOnly: true })} />);
    expect(opened()[0]).toHaveTextContent("Its setup ended with a code");
    expect(rows()).toHaveLength(6);
    fireEvent.click(screen.getByRole("button", { name: "Use this computer instead" }));
    await waitFor(() => expect(rows()).toHaveLength(5));
    expect(opened()[0]).toHaveTextContent("Put the app on your phone");
  });

  it("lets someone who already uses ZeitBoard join by a code", async () => {
    const join = vi.fn(async () => ({ server: "elsewhere", serverName: "Study", devices: [] }));
    install({ JoinServer: join, GetSetup: async () => answer(five) });
    render(<Page first={answer(five)} />);
    fireEvent.click(screen.getByRole("button", { name: "I already use ZeitBoard" }));
    expect(screen.getByRole("heading", { name: "You already use ZeitBoard" })).toBeVisible();
    fireEvent.change(screen.getByLabelText("Code"), { target: { value: "K7QM 2XPD 9RTA VHC4" } });
    fireEvent.click(screen.getByRole("button", { name: "Join" }));
    expect(await screen.findByRole("heading", { name: "Set up ZeitBoard" })).toBeVisible();
    expect(join).toHaveBeenCalled();
  });
});

describe("normalizeSetup", () => {
  it("leaves out a part it has no words for, and refuses what is no setup", () => {
    const setup = normalizeSetup(answer([...five, { id: "theme" as SetupStepId }]));
    expect(setup?.steps).toHaveLength(6);
    expect(normalizeSetup(null)).toBeUndefined();
    expect(normalizeSetup({ steps: ["phone"] })).toBeUndefined();
  });
});
