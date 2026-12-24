import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { BackendSyncStatus } from "../data/backendSync";
import { DataSourceStatusPanel } from "./DataSourceStatusPanel";

const lastSync = new Date();
lastSync.setHours(14, 51, 0, 0);
const sync = {
  enabled: true,
  status: "connected",
  pushedCount: 3,
  pulledCount: 2,
  lastSyncAt: lastSync.toISOString(),
} as BackendSyncStatus;

describe("DataSourceStatusPanel", () => {
  // Found in the running app: the row read "last Last in step Sep 27, 2:51 PM".
  it("says when sync last ran, once, as the app says times", () => {
    const { unmount } = render(<DataSourceStatusPanel syncStatus={sync} />);
    expect(screen.getByText("Last in step today at 2:51 PM")).toBeVisible();
    unmount();
    render(<DataSourceStatusPanel syncStatus={{ ...sync, lastSyncAt: undefined }} />);
    expect(screen.getByText("Not in step yet")).toBeVisible();
  });

  it("counts sleep records only once it has read them", () => {
    const { rerender } = render(<DataSourceStatusPanel />);
    expect(screen.queryByRole("heading", { name: "Sleep records" })).toBeNull();

    rerender(
      <DataSourceStatusPanel
        sleepSources={{
          status: "empty",
          message: "No sleep recorded yet.",
          total: 0,
          correctedCount: 0,
          suppressedCount: 0,
          sources: [],
          overlapCount: 0,
          overlaps: [],
        }}
      />,
    );
    expect(
      screen.getByRole("heading", { name: "Sleep records" }).closest("article"),
    ).toHaveTextContent("Empty");
  });

  it("says what the phone found when it last read Health Connect", () => {
    const since = new Date();
    since.setHours(9, 5, 0, 0);
    render(
      <DataSourceStatusPanel
        sourceStatuses={[
          {
            source: "health_connect",
            outcome: "permission_missing",
            reportedAt: since.toISOString(),
            since: since.toISOString(),
            backgroundReads: false,
            held: 0,
          },
        ]}
      />,
    );
    const row = screen
      .getByRole("heading", { name: "Health Connect on your phone" })
      .closest("article");
    expect(row).toHaveTextContent("Not allowed");
    expect(row).toHaveTextContent(
      "The phone has not been allowed to read sleep since today at 9:05 AM. Allow it in ZeitBoard on the phone.",
    );
  });

  // Desktop activity is said in the words Settings uses, rather than the fixed
  // "Not connected" the row once read, and is left out until it is known.
  it("says whether this computer records its own activity", () => {
    const activity = {
      enabled: false,
      running: false,
      supported: true,
      zoneId: "UTC",
      recordCount: 0,
      lastError: "",
      powerLog: { supported: true, enabled: false, entries: 0, sinceLabel: "", lastError: "" },
    };
    const row = () => screen.getByRole("heading", { name: "Desktop activity" }).closest("article");
    const { rerender } = render(<DataSourceStatusPanel />);
    expect(screen.queryByRole("heading", { name: "Desktop activity" })).toBeNull();

    rerender(<DataSourceStatusPanel activity={activity} />);
    expect(row()).toHaveTextContent(/Off$/);
    expect(screen.getByRole("link", { name: "Turn it on" })).toHaveAttribute(
      "href",
      "#/settings/computer",
    );

    // Records kept are counted whatever the state, as Settings counts them.
    rerender(<DataSourceStatusPanel activity={{ ...activity, recordCount: 2140 }} />);
    expect(row()).toHaveTextContent("Turn it on 2140 records kept.");

    const running = { ...activity, enabled: true, running: true, recordCount: 1 };
    rerender(
      <DataSourceStatusPanel
        activity={{ ...running, powerLog: { ...activity.powerLog, enabled: true } }}
      />,
    );
    expect(row()).toHaveTextContent("1 record kept.");
    expect(row()).toHaveTextContent(/On$/);

    // Reading Windows' log is not claimed while it fails.
    rerender(
      <DataSourceStatusPanel
        activity={{
          ...running,
          powerLog: { ...activity.powerLog, enabled: true, lastError: "Could not be read." },
        }}
      />,
    );
    expect(row()).toHaveTextContent("Windows' log could not be read.");
    expect(row()).not.toHaveTextContent("Sleep and wake are read");

    // The reason already says what to do, and is not told twice.
    const reason =
      "Recording this computer's activity stopped, because it could not be saved. Turn it off and on again to retry.";
    rerender(
      <DataSourceStatusPanel
        activity={{ ...activity, enabled: true, recordCount: 6, lastError: reason }}
      />,
    );
    expect(row()).toHaveTextContent(`${reason} 6 records kept. See Settings.`);
    expect(row()).toHaveTextContent(/It has stopped$/);

    // Where it was never possible, as on Linux, it is no source to list.
    rerender(<DataSourceStatusPanel activity={{ ...activity, supported: false }} />);
    expect(screen.queryByText("Desktop activity")).toBeNull();
    rerender(
      <DataSourceStatusPanel activity={{ ...activity, supported: false, recordCount: 6 }} />,
    );
    expect(row()).toHaveTextContent("This system cannot record it. 6 records kept.");
    expect(row()).toHaveTextContent("Not possible here");

    // Left on where it cannot run, as in a data folder brought from Windows: no
    // retry could start it, so the row says to turn it off.
    rerender(
      <DataSourceStatusPanel
        activity={{
          ...activity,
          supported: false,
          enabled: true,
          lastError: "Activity collection is unavailable on this platform.",
        }}
      />,
    );
    expect(row()).toHaveTextContent("This system cannot record it. Turn it off in Settings.");
    expect(row()).not.toHaveTextContent("Retry");

    // A read that failed says so, rather than leave the last answer standing.
    rerender(<DataSourceStatusPanel activity={null} />);
    expect(row()).toHaveTextContent("Its status could not be read.");
    expect(row()).toHaveTextContent("Not possible here");
  });

  it("points to the nights with more than one record", () => {
    const sources = {
      status: "ready" as const,
      message: "3 local sleep entries stored on this device.",
      total: 3,
      correctedCount: 0,
      suppressedCount: 1,
      sources: [
        {
          source: "Manual sleep log",
          provenance: "manual / user reported",
          total: 3,
          corrected: 0,
          suppressed: 1,
        },
      ],
      overlapCount: 2,
      overlaps: [],
    };
    const { rerender } = render(<DataSourceStatusPanel sleepSources={sources} />);
    // A night left out is said the way the rest of the app says it.
    expect(screen.getByText("3 records · 1 left out")).toBeVisible();
    expect(screen.getByText(/2 nights have more than one record\./)).toBeVisible();
    expect(screen.getByRole("link", { name: "See how they are combined" })).toHaveAttribute(
      "href",
      "#/rhythm/sources",
    );

    rerender(<DataSourceStatusPanel sleepSources={{ ...sources, overlapCount: 0 }} />);
    expect(screen.queryByText(/more than one record/)).toBeNull();
  });
});
