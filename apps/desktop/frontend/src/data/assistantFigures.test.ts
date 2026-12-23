import { describe, expect, it } from "vitest";
import { normalizeFigures } from "./assistantFigures";

const day = {
  civilDate: "2027-02-10",
  weekday: 3,
  bands: [{ fromHour: 4, toHour: 12, kind: "asleep" }],
  open: [],
  events: [{ fromHour: 18, toHour: 19.5, title: "Choir practice" }],
  fit: "awake",
};

describe("figures under an answer", () => {
  it("reads days, tasks and drawings", () => {
    expect(
      normalizeFigures([
        { kind: "days", number: 1, days: [day], hoursLabel: "9:00 to 17:00" },
        { kind: "tasks", number: 2, taskIds: ["task_01", 4, ""] },
        {
          kind: "drawing",
          number: 3,
          caption: "Two clocks",
          drawing: {
            height: 90,
            marks: [
              {
                shape: "clock",
                numbers: { cx: 40, cy: 40, r: 30, hours: 12 },
                time: "15:10",
                from: "soon",
              },
              {
                shape: "group",
                transform: "rotate(30 10 10)",
                tones: ["soft", "shiny"],
                marks: [{ shape: "path", path: "M0 0 L9 9" }],
              },
            ],
          },
        },
      ]),
    ).toEqual([
      { kind: "days", number: 1, days: [day], hoursLabel: "9:00 to 17:00" },
      { kind: "tasks", number: 2, taskIds: ["task_01"] },
      {
        kind: "drawing",
        number: 3,
        height: 90,
        caption: "Two clocks",
        marks: [
          {
            shape: "clock",
            numbers: { cx: 40, cy: 40, r: 30, hours: 12 },
            time: "15:10",
            tones: [],
          },
          {
            shape: "group",
            transform: "rotate(30 10 10)",
            tones: ["soft"],
            marks: [{ shape: "path", path: "M0 0 L9 9", numbers: {}, tones: [] }],
          },
        ],
      },
    ]);
  });

  // The server reads a model's markup into marks. What it passes on is checked
  // again here, so that nothing but shapes, numbers and paths is ever drawn.
  it("leaves out what cannot be drawn", () => {
    const drawn = (...marks: unknown[]) =>
      normalizeFigures([{ kind: "drawing", caption: "x", drawing: { height: 90, marks } }]);
    for (const mark of [
      { shape: "script", text: "alert(1)" },
      { shape: "image", numbers: { x: 0, y: 0, width: 9, height: 9 } },
      { shape: "path", path: "M0 0 url(#x)" },
      { shape: "circle", numbers: { cx: 1, cy: 1 } },
      { shape: "circle", numbers: { cx: 1, cy: 1, r: Number.NaN } },
      { shape: "line", numbers: { x1: 0, y1: 0, x2: 1e9, y2: 0 } },
      { shape: "text", numbers: { x: 0, y: 0 } },
      { shape: "group", marks: [] },
      "circle",
      null,
    ]) {
      expect(drawn(mark)).toEqual([]);
    }
    expect(
      drawn({ shape: "line", numbers: { x1: 0, y1: 0, x2: 9, y2: 9 }, transform: "matrix(1)" }),
    ).toMatchObject([{ marks: [{ shape: "line" }] }]);
    expect(normalizeFigures([{ kind: "days", days: [day, { civilDate: "soon" }] }])).toEqual([]);
    expect(normalizeFigures([{ kind: "tasks", taskIds: [] }, { kind: "video" }, 7])).toEqual([]);
    expect(normalizeFigures("days")).toEqual([]);
  });
});
