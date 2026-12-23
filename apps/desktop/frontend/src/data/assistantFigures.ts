import { normalizeDayAhead, type DayAhead } from "./weeksAhead";

// What is drawn under an assistant's answer. A model picks a figure and says
// what goes in it; the days and the tasks are this computer's own. A drawing is
// a model's, and comes as marks: shapes, numbers and paths, read by the server
// and read again here, never as markup.

export const tones = ["soft", "accent", "bold", "dash", "tint", "hatch", "solid", "paper"] as const;
export type Tone = (typeof tones)[number];

export interface Mark {
  shape: "line" | "path" | "polyline" | "polygon" | "rect" | "circle" | "ellipse";
  numbers: Record<string, number>;
  path?: string;
  points?: string;
  transform?: string;
  tones: Tone[];
}

export interface TextMark {
  shape: "text";
  numbers: Record<string, number>;
  text: string;
  anchor?: "middle" | "end";
  transform?: string;
  tones: Tone[];
}

export interface ClockMark {
  shape: "clock";
  numbers: Record<string, number>;
  /** The hands, and the span marked on the dial, each as "16:14". */
  time?: string;
  from?: string;
  to?: string;
  transform?: string;
  tones: Tone[];
}

export interface GroupMark {
  shape: "group";
  marks: DrawnMark[];
  transform?: string;
  tones: Tone[];
}

export type DrawnMark = Mark | TextMark | ClockMark | GroupMark;

interface Numbered {
  /** Its place in the reply: a line "[show 1]" of the answer puts the first there. */
  number: number;
}

export type AssistantFigure = Numbered &
  (
    | { kind: "days"; days: DayAhead[]; hoursLabel?: string }
    | { kind: "tasks"; taskIds: string[] }
    | { kind: "drawing"; height: number; marks: DrawnMark[]; caption: string }
  );

type UnknownRecord = Record<string, unknown>;

const isRecord = (value: unknown): value is UnknownRecord =>
  typeof value === "object" && value !== null && !Array.isArray(value);

const str = (value: unknown) => (typeof value === "string" && value.length > 0 ? value : undefined);

/** The numbers each shape cannot be drawn without. */
const needed: Record<string, readonly string[]> = {
  line: ["x1", "y1", "x2", "y2"],
  rect: ["x", "y", "width", "height"],
  circle: ["cx", "cy", "r"],
  ellipse: ["cx", "cy", "rx", "ry"],
  text: ["x", "y"],
  clock: ["cx", "cy", "r", "hours"],
};

const pathData = /^\s*[Mm][MmLlHhVvCcSsQqTtAaZz0-9eE.,+\-\s]*$/;
const pointList = /^[0-9eE.,+\-\s]+$/;
const transformList =
  /^\s*(?:(?:translate|rotate|scale)\(\s*-?[0-9.]+(?:[\s,]+-?[0-9.]+){0,2}\s*\)[\s,]*)+$/;
const clockTime = /^\d{1,2}:\d{2}$/;

function numbersOf(shape: string, value: unknown): Record<string, number> | undefined {
  const given = isRecord(value) ? value : {};
  const numbers: Record<string, number> = {};
  for (const name of needed[shape] ?? []) {
    const number = given[name];
    if (typeof number !== "number" || !Number.isFinite(number) || Math.abs(number) > 1000) {
      return undefined;
    }
    numbers[name] = number;
  }
  return numbers;
}

function markOf(value: unknown, depth: number): DrawnMark | undefined {
  if (!isRecord(value) || depth > 10) return undefined;
  const shape = str(value.shape);
  const transform = str(value.transform);
  const common = {
    tones: tones.filter((tone) => Array.isArray(value.tones) && value.tones.includes(tone)),
    ...(transform && transformList.test(transform) ? { transform } : {}),
  };
  if (shape === "group") {
    const marks = marksOf(value.marks, depth + 1);
    return marks.length > 0 ? { shape, marks, ...common } : undefined;
  }
  if (shape === "path") {
    const path = str(value.path);
    return path && pathData.test(path) ? { shape, path, numbers: {}, ...common } : undefined;
  }
  if (shape === "polyline" || shape === "polygon") {
    const points = str(value.points);
    return points && pointList.test(points) ? { shape, points, numbers: {}, ...common } : undefined;
  }
  if (!shape || !needed[shape]) return undefined;
  const numbers = numbersOf(shape, value.numbers);
  if (!numbers) return undefined;
  if (shape === "text") {
    const text = str(value.text);
    const anchor = value.anchor === "middle" || value.anchor === "end" ? value.anchor : undefined;
    return text ? { shape, numbers, text, ...(anchor ? { anchor } : {}), ...common } : undefined;
  }
  if (shape === "clock") {
    const at = (name: "time" | "from" | "to") => {
      const time = str(value[name]);
      return time && clockTime.test(time) ? { [name]: time } : {};
    };
    return { shape, numbers, ...at("time"), ...at("from"), ...at("to"), ...common };
  }
  return { shape: shape as Mark["shape"], numbers, ...common };
}

function marksOf(value: unknown, depth: number): DrawnMark[] {
  return Array.isArray(value)
    ? value.flatMap((item: unknown) => {
        const mark = markOf(item, depth);
        return mark ? [mark] : [];
      })
    : [];
}

function figureOf(value: unknown): AssistantFigure | undefined {
  if (!isRecord(value)) return undefined;
  const number = typeof value.number === "number" ? value.number : 0;
  switch (value.kind) {
    case "days": {
      const days = Array.isArray(value.days) ? value.days.map(normalizeDayAhead) : [];
      const read = days.filter((day): day is DayAhead => day !== undefined);
      const hoursLabel = str(value.hoursLabel);
      // A day that cannot be read would leave a gap that looks like a day off.
      return read.length > 0 && read.length === days.length
        ? { kind: "days", number, days: read, ...(hoursLabel ? { hoursLabel } : {}) }
        : undefined;
    }
    case "tasks": {
      const taskIds = Array.isArray(value.taskIds)
        ? value.taskIds.filter((id): id is string => typeof id === "string" && id.length > 0)
        : [];
      return taskIds.length > 0 ? { kind: "tasks", number, taskIds } : undefined;
    }
    case "drawing": {
      const drawing = isRecord(value.drawing) ? value.drawing : {};
      const marks = marksOf(drawing.marks, 0);
      const { height } = drawing;
      return marks.length > 0 && typeof height === "number" && height >= 40 && height <= 360
        ? { kind: "drawing", number, height, marks, caption: str(value.caption) ?? "A drawing" }
        : undefined;
    }
    default:
      return undefined;
  }
}

/** The figures that can be drawn. One that cannot is left out, and the answer stands. */
export function normalizeFigures(value: unknown): AssistantFigure[] {
  return Array.isArray(value)
    ? value.flatMap((item: unknown) => {
        const figure = figureOf(item);
        return figure ? [figure] : [];
      })
    : [];
}
