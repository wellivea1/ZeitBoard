import { render, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import type { DrawnMark } from "../data/assistantFigures";
import { InkDrawing } from "./InkDrawing";

const draw = (...marks: DrawnMark[]) =>
  render(<InkDrawing height={100} marks={marks} caption="A drawing" />).container;

const attributes = (element: Element | null, ...names: string[]) =>
  names.map((name) => Number(element?.getAttribute(name)));

it("inks a model's marks in this window's own tones", () => {
  const container = draw(
    { shape: "text", numbers: { x: 5, y: 9 }, text: "Lisbon", tones: [] },
    {
      shape: "group",
      tones: ["soft"],
      transform: "rotate(30 10 10)",
      marks: [{ shape: "circle", numbers: { cx: 9, cy: 9, r: 4 }, tones: ["paper"] }],
    },
  );
  expect(screen.getByRole("img", { name: "A drawing" })).toBeInTheDocument();
  expect(container.querySelector("circle")).toHaveClass("ink", "ink-soft", "ink-paper");
  expect(container.querySelector("circle")?.parentElement).toHaveAttribute(
    "transform",
    "rotate(30 10 10)",
  );
  // A label comes after the lines that may run behind it.
  const inked = [...container.querySelectorAll("circle, text")].map((element) => element.tagName);
  expect(inked).toEqual(["circle", "text"]);
});

// A model places a clock and says the time. Where the hands point is worked out
// here, not guessed.
it("draws an exact clock face", () => {
  const container = draw({
    shape: "clock",
    numbers: { cx: 50, cy: 50, r: 40, hours: 12 },
    time: "15:30",
    from: "10:00",
    to: "14:00",
    tones: [],
  });
  const lines = [...container.querySelectorAll("line")].filter(
    (line) => line.getAttribute("x1") === "50" && line.getAttribute("y1") === "50",
  );
  // Half past three: the hour hand halfway from 3 to 4, the minute hand down.
  const [hour, minute] = lines.map((line) => attributes(line, "x2", "y2"));
  expect(hour![0]).toBeCloseTo(50 + 20 * Math.sin((105 * Math.PI) / 180), 1);
  expect(hour![1]).toBeCloseTo(50 - 20 * Math.cos((105 * Math.PI) / 180), 1);
  expect(minute).toEqual([50, 82]);
  // From ten to two is a third of the dial, so the short way round.
  expect(container.querySelector(".ink-sector")?.getAttribute("d")).toMatch(/ 0 0 1 /);
  expect([...container.querySelectorAll(".ink-label")].map((label) => label.textContent)).toEqual([
    "12",
    "3",
    "6",
    "9",
  ]);
});

it("goes round once a day on a dial of 24 hours", () => {
  const container = draw({
    shape: "clock",
    numbers: { cx: 50, cy: 50, r: 40, hours: 24 },
    time: "18:00",
    from: "20:00",
    to: "10:00",
    tones: [],
  });
  const hand = [...container.querySelectorAll("line")].find(
    (line) => line.getAttribute("x1") === "50" && line.getAttribute("y1") === "50",
  );
  const [x, y] = attributes(hand ?? null, "x2", "y2");
  expect(x).toBeLessThan(20);
  expect(y).toBeCloseTo(50, 1);
  // Fourteen hours are more than half of it: the long way round.
  expect(container.querySelector(".ink-sector")?.getAttribute("d")).toMatch(/ 0 1 1 /);
});

// A model drew its own arcs over a face, and they ran through the numbers.
it("writes a clock's hours over whatever is drawn on it", () => {
  const container = draw(
    { shape: "clock", numbers: { cx: 50, cy: 50, r: 40, hours: 24 }, tones: [] },
    { shape: "path", path: "M20 20 A40 40 0 0 1 80 20", tones: [], numbers: {} },
  );
  const inked = [...container.querySelectorAll("path, .ink-label")].map((mark) => mark.tagName);
  expect(inked).toEqual(["path", "text", "text", "text", "text"]);
});

// "6 PM" is wider than the 9 it stands for, and ran into the rim.
it("sets the hours at the sides of a 24-hour dial from the rim inward", () => {
  const container = draw({
    shape: "clock",
    numbers: { cx: 50, cy: 50, r: 40, hours: 24 },
    time: "15:10",
    tones: [],
  });
  const labels = [...container.querySelectorAll(".ink-label")];
  expect(labels.map((label) => label.getAttribute("class"))).toEqual([
    "ink-label",
    "ink-label ink-label-ends",
    "ink-label",
    "ink-label ink-label-starts",
  ]);
  expect(attributes(labels[1] ?? null, "x")[0]).toBeLessThan(90);
  expect(attributes(labels[3] ?? null, "x")[0]).toBeGreaterThan(10);
});
