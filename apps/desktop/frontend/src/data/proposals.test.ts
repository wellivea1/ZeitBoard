import { describe, expect, it } from "vitest";

import { loadProposals, normalizeProposals, proposalsFixture } from "./proposals";

const backendProposals = {
  taskConflicts: [],
  taskConflictHistory: [],
  fixtureMode: false,
  status: "estimated",
  proposals: [
    {
      id: "proposal-task-email",
      origin: "scheduler",
      kind: "Place",
      title: "Email the clinic",
      to: "Mon Jun 15, 9:30 AM to 10:00 AM",
      rhythmContext: "at the start of a predicted waking window",
      confidence: "High",
      explanationCodes: ["within_predicted_waking_window", "avoids_fixed_event"],
      reasonLabels: ["In a predicted waking window", "Avoids a fixed event"],
      createdLabel: "Proposed by Scheduler",
      expiresLabel: "valid for the current estimate",
    },
  ],
  unplaced: [
    {
      title: "Call accountant before noon",
      reason: "No open window fits before its limits",
      reasonCode: "no_available_interval",
      nextAction: "Keep manual until the next estimate refresh.",
    },
  ],
};

describe("loadProposals", () => {
  it("normalizes the scheduler's proposals and unplaced list", async () => {
    const result = await loadProposals({
      go: { main: { App: { GetProposals: async () => backendProposals } } },
    });

    expect(result.source).toBe("local");
    expect(result.data.proposals).toHaveLength(1);
    expect(result.data.proposals[0]?.kind).toBe("Place");
    expect(result.data.proposals[0]?.confidence).toBe("High");
    expect(result.data.proposals[0]?.explanationCodes).toContain("avoids_fixed_event");
    expect(result.data.unplaced[0]?.reasonCode).toBe("no_available_interval");
  });

  it("falls back when the Wails binding is unavailable", async () => {
    await expect(loadProposals({})).resolves.toEqual({
      data: proposalsFixture,
      source: "fixture",
    });
  });

  it("keeps fixture proposals labeled as sample data", async () => {
    const result = await loadProposals({
      go: {
        main: {
          App: { GetProposals: async () => ({ ...backendProposals, fixtureMode: true }) },
        },
      },
    });

    expect(result.source).toBe("fixture");
  });

  it("surfaces a local service failure instead of relabeling fixtures as live data", async () => {
    await expect(
      loadProposals({
        go: { svc: { App: { GetProposals: async () => Promise.reject(new Error("nope")) } } },
      }),
    ).rejects.toThrow("nope");
  });

  it("rejects a proposal with no explanation codes (contract requires at least one)", () => {
    const broken = {
      ...backendProposals,
      proposals: [{ ...backendProposals.proposals[0], explanationCodes: [] }],
    };
    expect(normalizeProposals(broken)).toBeUndefined();
  });

  it("rejects an off-enum origin", () => {
    const broken = {
      ...backendProposals,
      proposals: [{ ...backendProposals.proposals[0], origin: "hacker" }],
    };
    expect(normalizeProposals(broken)).toBeUndefined();
  });

  it("accepts a valid empty plan", () => {
    expect(
      normalizeProposals({
        taskConflicts: [],
        taskConflictHistory: [],
        fixtureMode: true,
        status: "estimated",
        proposals: [],
        unplaced: [],
      }),
    ).toEqual({
      taskConflicts: [],
      taskConflictHistory: [],
      fixtureMode: true,
      status: "estimated",
      proposals: [],
      unplaced: [],
    });
  });

  it("accepts estimate-unavailable unplaced tasks from the local app", () => {
    expect(
      normalizeProposals({
        taskConflicts: [],
        taskConflictHistory: [],
        fixtureMode: false,
        status: "empty",
        refusal: { code: "estimate_unavailable", message: "Add sleep entries." },
        proposals: [],
        unplaced: [
          {
            title: "Email the clinic",
            reason: "There is no forecast to plan with yet",
            reasonCode: "estimate_unavailable",
            nextAction: "Record 3 more nights of main sleep, and suggested times begin.",
          },
        ],
      }),
    ).toMatchObject({
      fixtureMode: false,
      status: "empty",
      refusal: { code: "estimate_unavailable" },
      proposals: [],
      unplaced: [{ reasonCode: "estimate_unavailable" }],
    });
  });
});
