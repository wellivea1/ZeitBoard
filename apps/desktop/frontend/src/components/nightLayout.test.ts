import { describe, expect, it } from "vitest";
import { nightPieces } from "./nightLayout";

// The bars in Log › Sleep, from midnight to midnight.
describe("where a night falls on the clock", () => {
  it("is one piece on one side of midnight, and two across it", () => {
    expect(nightPieces("2026-12-13T15:20:00-05:00", "2026-12-13T22:56:00-05:00")).toEqual([
      [920, 1376],
    ]);
    expect(nightPieces("2026-12-20T22:30:00-05:00", "2026-12-21T06:08:00-05:00")).toEqual([
      [0, 368],
      [1350, 1440],
    ]);
  });

  it("reads the night's own clock, whatever this computer's is", () => {
    expect(nightPieces("2026-03-01T22:00:00+09:00", "2026-03-02T06:00:00+09:00")).toEqual([
      [0, 360],
      [1320, 1440],
    ]);
  });

  it("draws nothing after midnight for a night that ends on it, and nothing it cannot read", () => {
    expect(nightPieces("2026-12-20T18:00", "2026-12-21T00:00")).toEqual([[1080, 1440]]);
    expect(nightPieces("2026-12-20T18:00", "2026-12-22T00:00")).toEqual([[0, 1440]]);
    expect(nightPieces("", "2026-12-22T00:00")).toEqual([]);
  });
});
