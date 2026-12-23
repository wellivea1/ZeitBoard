import { useId, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import type { ClockMark, DrawnMark, Tone } from "../data/assistantFigures";
import { hourOfDay } from "../utils/relativeTime";

// A model's drawing, in this window's ink. The model says what to draw, on a
// sheet 240 wide; how that looks is decided here and in assistant-answers.css:
// one thin line, the ink of the theme in use, a few named tones, one size of
// type. So a drawing sits in the page as the type does, in every look.

const sheetWidth = 240;

const minutesOf = (clock: string) => {
  const [hour = 0, minute = 0] = clock.split(":").map(Number);
  return hour * 60 + minute;
};

const inkClass = (tones: readonly Tone[]) =>
  ["ink", ...tones.filter((tone) => tone !== "hatch").map((tone) => `ink-${tone}`)].join(" ");

const round = (value: number) => Math.round(value * 100) / 100;

/** A clock's measures, and the place of a time on it so far from the middle. */
function dial(mark: ClockMark) {
  const { cx = 0, cy = 0, r = 0 } = mark.numbers;
  const hours = mark.numbers.hours === 24 ? 24 : 12;
  const turn = hours * 60;
  const at = (minutes: number, radius: number): [number, number] => {
    const angle = ((minutes % turn) / turn) * 2 * Math.PI;
    return [round(cx + radius * Math.sin(angle)), round(cy - radius * Math.cos(angle))];
  };
  return { cx, cy, r, hours, turn, at };
}

/**
 * A clock's hours, in ink over everything else: a model may draw its own arcs
 * across a face, and they ran through the numbers.
 */
function ClockHours({ mark, tones }: { mark: ClockMark; tones: readonly Tone[] }) {
  const { r, hours, at } = dial(mark);
  if (r < 38) return null;
  const quarter = hours / 4;
  const spanned = mark.from && mark.to;
  return (
    <g className={inkClass(tones)} transform={mark.transform}>
      {[0, 1, 2, 3].map((step) => {
        // Inside the marked span when there is one, else nearer the rim, clear
        // of the hour hand. "6 AM" is wide for where 3 goes, so at the sides of
        // a 24-hour dial the hour is set from the rim inward.
        const beside = hours === 24 && step % 2 === 1;
        const reach = beside ? (spanned ? 0.68 : 0.84) : spanned ? 0.54 : 0.74;
        const [x, y] = at(step * quarter * 60, r * reach);
        const side = !beside ? "" : step === 1 ? " ink-label-ends" : " ink-label-starts";
        return (
          <text className={`ink-label${side}`} x={x} y={y} key={step}>
            {hours === 24 ? hourOfDay(step * quarter) : step * quarter || 12}
          </text>
        );
      })}
    </g>
  );
}

/**
 * An exact clock face: a ring, its hours, the hands at a time and a span marked
 * along the rim. On a dial of 24 hours midnight is at the top, and one hand goes
 * round once a day.
 */
function ClockFace({ mark, tones }: { mark: ClockMark; tones: readonly Tone[] }) {
  const { cx, cy, r, hours, turn, at } = dial(mark);
  const spoke = (minutes: number, from: number, to: number) => {
    const [x1, y1] = at(minutes, from);
    const [x2, y2] = at(minutes, to);
    return { x1, y1, x2, y2 };
  };
  const quarter = hours / 4;
  let span: ReactNode = null;
  if (mark.from && mark.to) {
    const start = minutesOf(mark.from);
    const length = (minutesOf(mark.to) - start + 24 * 60) % (24 * 60);
    const outer = r * 0.94;
    const inner = r * 0.72;
    if (length >= turn) {
      span = <circle className="ink-span" cx={cx} cy={cy} r={r * 0.83} strokeWidth={r * 0.22} />;
    } else if (length > 0) {
      const large = length > turn / 2 ? 1 : 0;
      const [a, b] = [at(start, outer), at(start + length, outer)];
      const [c, d] = [at(start + length, inner), at(start, inner)];
      span = (
        <path
          className="ink-sector"
          d={`M${a.join(" ")} A${outer} ${outer} 0 ${large} 1 ${b.join(" ")} L${c.join(" ")} A${inner} ${inner} 0 ${large} 0 ${d.join(" ")} Z`}
        />
      );
    }
  }
  return (
    <g className={inkClass(tones)} transform={mark.transform}>
      {span}
      <circle className="ink" cx={cx} cy={cy} r={r} />
      {Array.from({ length: hours }, (_, hour) => (
        <line
          className={hour % quarter === 0 ? "ink" : "ink ink-soft"}
          key={hour}
          {...spoke(hour * 60, hour % quarter === 0 ? r * 0.88 : r * 0.94, r)}
        />
      ))}
      {mark.time && (
        <>
          <line
            className="ink ink-bold"
            {...spoke(minutesOf(mark.time), 0, hours === 24 ? r * 0.84 : r * 0.5)}
          />
          {hours === 12 && (
            <line className="ink" {...spoke((minutesOf(mark.time) % 60) * 12, 0, r * 0.8)} />
          )}
          <circle className="ink ink-solid" cx={cx} cy={cy} r={1.6} />
        </>
      )}
    </g>
  );
}

function Marks({
  marks,
  within,
  hatch,
}: {
  marks: readonly DrawnMark[];
  /** The tones of the group around them, which a mark keeps. */
  within: readonly Tone[];
  hatch: string;
}) {
  // Labels last, a clock's hours among them, so that no line runs over one.
  const ordered = [
    ...marks.filter((mark) => mark.shape !== "text"),
    ...marks.filter((mark) => mark.shape === "text"),
  ];
  const tonesOf = (mark: DrawnMark) => [...new Set([...within, ...mark.tones])];
  const hours = marks.map(
    (mark, index) =>
      mark.shape === "clock" && (
        <ClockHours mark={mark} tones={tonesOf(mark)} key={`hours-${index}`} />
      ),
  );
  const drawn = ordered.map((mark, index) => {
    const tones = tonesOf(mark);
    const shared = {
      className: inkClass(tones),
      transform: mark.transform,
      ...(tones.includes("hatch") ? { style: { fill: `url(#${hatch})` } } : {}),
    };
    switch (mark.shape) {
      case "group":
        return (
          <g transform={mark.transform} key={index}>
            <Marks marks={mark.marks} within={tones} hatch={hatch} />
          </g>
        );
      case "clock":
        return <ClockFace mark={mark} tones={tones} key={index} />;
      case "text":
        return (
          <text
            {...shared}
            className={`${shared.className} ink-text`}
            x={mark.numbers.x}
            y={mark.numbers.y}
            textAnchor={mark.anchor}
            key={index}
          >
            {mark.text}
          </text>
        );
      case "path":
        return <path {...shared} d={mark.path} key={index} />;
      case "polyline":
        return <polyline {...shared} points={mark.points} key={index} />;
      case "polygon":
        return <polygon {...shared} points={mark.points} key={index} />;
      default: {
        const Shape = mark.shape;
        return <Shape {...shared} {...mark.numbers} key={index} />;
      }
    }
  });
  return [...drawn, ...hours];
}

interface Frame {
  x: number;
  y: number;
  width: number;
  height: number;
}

/** Room for the width of a line around what is drawn. */
const inkRoom = 2;

/** A drawing no wider than this stands beside the words; a wider one under them. */
const besideWords = 136;

/**
 * The part of the sheet that has ink on it. A model leaves margins it cannot see,
 * and they would read as gaps in the conversation. A line along the sheet's own
 * edge is where a scene runs out, not part of it, and is cut off.
 */
function inkFrame(drawn: SVGGElement, height: number): Frame {
  const box = drawn.getBBox();
  const from = (start: number) => (start <= 0.5 ? 0.8 : start - inkRoom);
  const to = (end: number, edge: number) => (end >= edge - 0.5 ? edge - 0.8 : end + inkRoom);
  const left = from(box.x);
  const top = from(box.y);
  return {
    x: round(left),
    y: round(top),
    width: round(to(box.x + box.width, sheetWidth) - left),
    height: round(to(box.y + box.height, height) - top),
  };
}

export function InkDrawing({
  height,
  marks,
  caption,
  loose = false,
}: {
  height: number;
  marks: readonly DrawnMark[];
  /** What it shows, for whoever does not see it. The answer's words do the rest. */
  caption: string;
  /** The model gave it no place of its own among the words. */
  loose?: boolean;
}) {
  const hatch = `hatch${useId().replace(/[^\w-]/g, "")}`;
  const drawn = useRef<SVGGElement>(null);
  const [frame, setFrame] = useState<Frame>({ x: 0, y: 0, width: sheetWidth, height });
  // Measured before it is painted, and again once the type has loaded, whose
  // letters may be wider than the ones they replace.
  useLayoutEffect(() => {
    const crop = () => {
      const ink = drawn.current;
      if (!ink || typeof ink.getBBox !== "function") return;
      const next = inkFrame(ink, height);
      if (next.width > 0 && next.height > 0) setFrame(next);
    };
    crop();
    let current = true;
    void document.fonts?.ready.then(() => {
      if (current) crop();
    });
    return () => {
      current = false;
    };
  }, [marks, height]);
  return (
    <svg
      className="answer-figure ink-drawing"
      data-beside={frame.width <= besideWords || undefined}
      data-loose={loose || undefined}
      viewBox={`${frame.x} ${frame.y} ${frame.width} ${frame.height}`}
      style={{ width: frame.width }}
      role="img"
      aria-label={caption}
    >
      <defs>
        <pattern
          id={hatch}
          width="5"
          height="5"
          patternUnits="userSpaceOnUse"
          patternTransform="rotate(45)"
        >
          <line className="ink-hatch-line" x1="0" y1="0" x2="0" y2="5" />
        </pattern>
      </defs>
      <g ref={drawn}>
        <Marks marks={marks} within={[]} hatch={hatch} />
      </g>
    </svg>
  );
}
