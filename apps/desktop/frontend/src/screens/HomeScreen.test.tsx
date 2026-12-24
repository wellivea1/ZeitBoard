import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { HomeScreen } from "./HomeScreen";
import { overviewUnavailable } from "../data/overview";

vi.mock("../state/approvalQueue", () => ({
  useApprovalQueue: () => ({
    pendingCount: 0,
    ready: true,
    incomplete: false,
    breakdown: { suggestions: 0, conflicts: 0, assistant: 0, requests: 0 },
  }),
}));
vi.mock("../state/agentProposals", () => ({
  useAgentProposals: () => ({ data: { pending: [] }, busyProposalId: null, decide: vi.fn() }),
}));
vi.mock("../state/approvals", () => ({
  useApprovals: () => ({ pending: [], busyProposalId: null, decide: vi.fn() }),
}));
afterEach(() => {
  delete (globalThis as { go?: unknown }).go;
});

describe("Home data recovery", () => {
  it("does not flash a sample forecast while the desktop loads, and offers retry on failure", async () => {
    let reject: (reason: Error) => void = () => {};
    const GetOverview = vi
      .fn()
      .mockImplementationOnce(
        () =>
          new Promise((_, no) => {
            reject = no;
          }),
      )
      .mockResolvedValue({
        ...overviewUnavailable,
        status: "empty",
        empty: true,
        state: "No sleep recorded yet",
      });
    (globalThis as { go?: unknown }).go = { main: { App: { GetOverview } } };
    render(<HomeScreen />);
    expect(screen.queryByText("Sample data")).toBeNull();
    expect(screen.queryByText(/You have been awake/)).toBeNull();
    expect(screen.getByText("Reading your records…")).toBeVisible();
    reject(new Error("synthetic service failure"));
    expect(await screen.findByText(/could not be read just now/)).toBeVisible();
    expect(screen.getByRole("heading", { name: "Your rhythm is not available yet" })).toBeVisible();
    expect(screen.queryByRole("heading", { name: "Ways to add nights" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("heading", { name: "Ways to add nights" })).toBeVisible();
    expect(screen.getByRole("link", { name: "Bring in nights" })).toHaveAttribute(
      "href",
      "#/data-sources",
    );
    await waitFor(() => expect(GetOverview).toHaveBeenCalledTimes(2));
  });
});

describe("Home after a sleep far from the rhythm", () => {
  it("says why the forecast is wider, under the sentence it explains", async () => {
    const note =
      "Your last sleep began about 10 hours later than your rhythm. It is too soon to say whether your rhythm moved with it, so these times allow for both.";
    const overview = (freshness: Record<string, unknown>) => ({
      status: "estimated",
      currentEstimatedState: "Likely awake",
      timeSinceWake: "3 hours 0 minutes",
      predictedNextSleepWindow: "Tonight",
      driftEstimate: "+84 minutes per observed sleep cycle",
      confidence: "low",
      confidenceReasons: [],
      nextUsefulTaskWindow: "None",
      sharingStatus: "No active trusted view; local data only",
      fixtureMode: false,
      empty: false,
      forecastNote: note,
      freshness,
    });
    const serve = (freshness: Record<string, unknown>) => {
      (globalThis as { go?: unknown }).go = {
        main: { App: { GetOverview: async () => overview(freshness) } },
      };
    };
    serve({ state: "current", explanation: "Recent.", ageLabel: "3 hours ago", trusted: true });
    const { unmount } = render(<HomeScreen />);
    expect(await screen.findByText(note)).toBeVisible();
    unmount();

    // Records too old to speak for now have their own sentence.
    serve({ state: "stale", explanation: "A record is due.", ageLabel: "", trusted: false });
    render(<HomeScreen />);
    expect(await screen.findByText(/A record is due/)).toBeVisible();
    expect(screen.queryByText(note)).toBeNull();
  });
});

describe("Home before the first forecast", () => {
  function serve(overview: Record<string, unknown>) {
    (globalThis as { go?: unknown }).go = {
      main: {
        App: {
          GetOverview: async () => ({
            currentEstimatedState: "No forecast yet",
            timeSinceWake: "Not available",
            predictedNextSleepWindow: "No forecast yet",
            driftEstimate: "No forecast yet",
            confidence: "low",
            confidenceReasons: [],
            nextUsefulTaskWindow: "No reliable proposal",
            sharingStatus: "No active trusted view; local data only",
            fixtureMode: false,
            empty: false,
            ...overview,
          }),
          GetQuickLogState: async () => ({ status: "ok", pending: false, pendingStale: false }),
        },
      },
    };
  }

  it("counts the nights so far and goes straight to each way of adding more", async () => {
    serve({
      status: "refused",
      refusal: { code: "insufficient_data", message: "need 7; found 3" },
      progress: { nights: 3, needed: 7 },
    });
    const { container } = render(<HomeScreen />);

    expect(
      await screen.findByText(
        "You have recorded 3 of the 7 nights ZeitBoard needs before it can look ahead.",
      ),
    ).toBeVisible();
    expect(screen.getByRole("heading", { name: "Fig. 1 Nights so far" })).toBeVisible();
    expect(container.querySelectorAll(".nights-tally li")).toHaveLength(7);
    expect(container.querySelectorAll(".nights-tally li[data-recorded]")).toHaveLength(3);
    expect(screen.getByText(/Main sleeps of three hours or more count/)).toBeVisible();

    const links = screen
      .getAllByRole("link")
      .map((link) => [link.textContent, link.getAttribute("href")]);
    expect(links).toEqual(
      expect.arrayContaining([
        ["Add a past night", "#/log/sleep/add"],
        ["Bring in nights", "#/data-sources"],
        ["Connect your phone", "#/settings/devices"],
      ]),
    );
    // The recording buttons are the first way, and they are on the page.
    expect(screen.getByRole("button", { name: /going to sleep/ })).toBeVisible();
  });

  it("says why records give no forecast, and sends no one after nights that are not missing", async () => {
    const message =
      "Two recent sleeps began about 36 hours apart, which is too far from your usual rhythm to look ahead from. 3 of the 7 nights needed are recorded since.";
    serve({
      status: "refused",
      refusal: { code: "unsettled_rhythm", message },
      progress: { nights: 3, needed: 7 },
    });
    const { container } = render(<HomeScreen />);

    expect(await screen.findByText("There is no forecast just now.")).toBeVisible();
    expect(screen.getByRole("heading", { name: "Fig. 1 Why there is no forecast" })).toBeVisible();
    expect(screen.getByText(message)).toBeVisible();
    expect(screen.getByText(/returns as your nights settle/)).toBeVisible();
    // Its sentence carries the count, and the recorded nights are one step away.
    expect(container.querySelector(".nights-tally")).toBeNull();
    expect(screen.getByRole("link", { name: "See your recorded nights" })).toHaveAttribute(
      "href",
      "#/rhythm",
    );
    expect(screen.queryByRole("link", { name: "Add a past night" })).toBeNull();
    expect(screen.queryByRole("link", { name: "Set up sync" })).toBeNull();
  });

  it("offers to fill a gap that can hide nights", async () => {
    serve({
      status: "refused",
      refusal: {
        code: "ambiguous_cycle_index",
        message:
          "Two recorded nights are about 14 days apart, and how many sleeps came between them cannot be told. 4 of the 7 nights needed are recorded since.",
      },
    });
    render(<HomeScreen />);
    expect(await screen.findByText(/about 14 days apart/)).toBeVisible();
    expect(screen.getByRole("link", { name: "Add a past night" })).toHaveAttribute(
      "href",
      "#/log/sleep/add",
    );
  });
});
