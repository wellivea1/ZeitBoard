import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { normalizeReportedStatus } from "../data/status";
import { StatusBar } from "./StatusBar";

const nothing = {
  status: "ok",
  reported: "",
  shared: false,
  delivery: "this_computer",
  settings: { shareByDefault: false, followSleepTaps: false },
  settingsRevision: 0,
};
const standing = {
  ...nothing,
  reported: "trying_to_sleep",
  reportedLabel: "Trying to sleep",
  reportedAt: "2026-11-14T03:00:00Z",
  expiresAt: "2026-11-14T13:00:00Z",
  untilLabel: "Sat 1:00 PM",
  delivery: "waiting",
};

function install(app: Record<string, unknown>) {
  (globalThis as { go?: unknown }).go = { main: { App: app } };
}

const open = async () => fireEvent.click(await screen.findByRole("button", { name: /^Status: / }));

afterEach(() => {
  delete (globalThis as { go?: unknown }).go;
});

describe("the status the owner reports", () => {
  it("is not offered where it cannot be kept", () => {
    const { container } = render(<StatusBar />);
    expect(container).toBeEmptyDOMElement();
  });

  it("is one line, which opens what can be said and closes on Escape", async () => {
    install({ GetReportedStatus: async () => nothing });
    render(<StatusBar />);
    const line = await screen.findByRole("button", { name: "Status: Not set" });
    expect(line).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("button", { name: "Awake" })).toBeNull();

    fireEvent.click(line);
    expect(screen.getByRole("group", { name: "Set your status" })).toBeVisible();
    fireEvent.keyDown(document, { key: "Escape" });
    expect(screen.queryByRole("group", { name: "Set your status" })).toBeNull();
    expect(line).toHaveFocus();
  });

  it("reports a status kept to the owner's devices unless they tick otherwise", async () => {
    const ReportStatus = vi.fn(async () => standing);
    install({ GetReportedStatus: async () => nothing, ReportStatus });
    render(<StatusBar />);
    await open();

    expect(screen.getByLabelText("Show it on my share links")).not.toBeChecked();
    fireEvent.click(screen.getByRole("button", { name: "Trying to sleep" }));

    await waitFor(() =>
      expect(ReportStatus).toHaveBeenCalledWith({
        status: "trying_to_sleep",
        minutes: 0,
        shared: false,
      }),
    );
    // Said, the choices close and the line says what stands.
    const line = await screen.findByRole("button", { name: "Status: Trying to sleep" });
    expect(screen.queryByRole("group", { name: "Set your status" })).toBeNull();
    const said = screen.getByRole("status");
    expect(said).toHaveTextContent("Until Sat 1:00 PM.");
    expect(said).not.toHaveTextContent("share links");
    // That it has not got there is said, not assumed.
    expect(said).toHaveTextContent("It has not reached your server yet.");
    fireEvent.click(line);
    expect(screen.getByRole("button", { name: "Trying to sleep" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
  });

  it("shares one report when ticked, and takes a report back", async () => {
    const ReportStatus = vi.fn(async () => ({ ...standing, shared: true, delivery: "server" }));
    const ClearReportedStatus = vi.fn(async () => nothing);
    install({ GetReportedStatus: async () => nothing, ReportStatus, ClearReportedStatus });
    render(<StatusBar />);
    await open();

    expect(screen.queryByRole("button", { name: "Clear" })).toBeNull();
    fireEvent.click(screen.getByLabelText("Show it on my share links"));
    // And for how long, where the usual length is wrong for this one.
    const lasting = screen.getByLabelText("Lasts");
    expect(lasting).toHaveValue("0");
    fireEvent.change(lasting, { target: { value: "60" } });
    fireEvent.click(screen.getByRole("button", { name: "Do not disturb" }));
    await waitFor(() =>
      expect(ReportStatus).toHaveBeenCalledWith({
        status: "do_not_disturb",
        minutes: 60,
        shared: true,
      }),
    );
    await waitFor(() =>
      expect(screen.getByRole("status")).toHaveTextContent("Your share links may show it."),
    );
    // Opened again, both say how the one that stands was made.
    await open();
    expect(screen.getByLabelText("Lasts")).toHaveDisplayValue("until Sat 1:00 PM");
    expect(screen.getByLabelText("Show it on my share links")).toBeChecked();

    fireEvent.click(screen.getByRole("button", { name: "Clear" }));
    await waitFor(() => expect(ClearReportedStatus).toHaveBeenCalled());
    expect(await screen.findByRole("button", { name: "Status: Not set" })).toBeVisible();
    expect(screen.getByRole("status")).toBeEmptyDOMElement();
    // They were for that report, and the next starts from the usual ones.
    await open();
    expect(screen.getByLabelText("Lasts")).toHaveValue("0");
    expect(screen.getByLabelText("Show it on my share links")).not.toBeChecked();
  });

  // Taking the tick off changed only the next report, and links went on showing
  // the one that stood.
  it("changes the status that stands there and then, with the choices left open", async () => {
    const shown = { ...standing, shared: true, delivery: "server" };
    const ShareReportedStatus = vi.fn(async (shared: boolean) => ({ ...shown, shared }));
    const ReportStatus = vi.fn(async () => ({ ...standing, untilLabel: "Sat 4:00 AM" }));
    install({ GetReportedStatus: async () => shown, ShareReportedStatus, ReportStatus });
    render(<StatusBar />);
    await open();

    const tick = screen.getByLabelText("Show it on my share links");
    expect(tick).toBeChecked();
    fireEvent.click(tick);
    await waitFor(() => expect(tick).not.toBeChecked());
    expect(ShareReportedStatus).toHaveBeenCalledWith(false);
    expect(ReportStatus).not.toHaveBeenCalled();
    expect(screen.getByRole("status")).not.toHaveTextContent("share links");

    // A length counts from now, and leaves who may see it alone.
    const lasting = screen.getByLabelText("Lasts");
    fireEvent.change(lasting, { target: { value: "60" } });
    await waitFor(() => expect(lasting).toHaveDisplayValue("until Sat 4:00 AM"));
    expect(ReportStatus).toHaveBeenCalledWith({
      status: "trying_to_sleep",
      minutes: 60,
      shared: false,
    });
    expect(screen.getByRole("group", { name: "Set your status" })).toBeVisible();
  });

  it("says why a report was not kept, and leaves the choices open", async () => {
    install({
      GetReportedStatus: async () => nothing,
      ReportStatus: async () => {
        throw "ZeitBoard could not open your records.";
      },
    });
    render(<StatusBar />);
    await open();
    fireEvent.click(screen.getByRole("button", { name: "Awake" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "ZeitBoard could not open your records.",
    );
    expect(screen.getByRole("button", { name: "Awake" })).toBeEnabled();
  });
});

describe("reading a status from the desktop", () => {
  it("refuses a standing status that does not say when it lapses", () => {
    expect(normalizeReportedStatus(standing)).toMatchObject({ reported: "trying_to_sleep" });
    expect(normalizeReportedStatus({ ...standing, untilLabel: "" })).toBeUndefined();
    expect(normalizeReportedStatus({ ...standing, reported: "asleep" })).toBeUndefined();
    expect(normalizeReportedStatus({ ...nothing, delivery: "somewhere" })).toBeUndefined();
  });
});
