// An assistant's answer as the blocks a page is set out in. It is read as Markdown;
// what is not Markdown used here stays as written.

const bullet = /^\s*[-*•]\s+/;
const numbered = /^\s*\d{1,2}[.)]\s+/;
const heading = /^\s*#{1,6}\s+/;
const tableRow = /^\s*\|.*\|\s*$/;
/** The line of dashes under a table's heading. */
export const tableRule = /^\s*\|[\s:|-]+\|\s*$/;
/** A line that says where a figure goes. */
export const placedFigure = /^\s*\[show (\d+)\]\s*$/i;

type Kind = "text" | "bullets" | "numbers" | "heading" | "table" | "figure";
export type AnswerBlock = { kind: Kind; lines: string[] };

function kindOf(line: string): Kind {
  if (placedFigure.test(line)) return "figure";
  if (tableRow.test(line)) return "table";
  if (heading.test(line)) return "heading";
  if (bullet.test(line)) return "bullets";
  return numbered.test(line) ? "numbers" : "text";
}

const bare: Partial<Record<Kind, RegExp>> = { bullets: bullet, numbers: numbered, heading };

/** The answer's paragraphs, lists, tables and places for figures, in order. */
export function answerBlocks(answer: string): AnswerBlock[] {
  const blocks: AnswerBlock[] = [];
  let open: AnswerBlock | undefined;
  // Some models put a figure at the end of a sentence. It goes after it.
  const lines = answer.replace(/[ \t]*(\[show \d+\])[ \t]*/gi, "\n$1\n").split(/\r?\n/);
  for (const line of lines) {
    if (!line.trim()) {
      // A blank line between two items does not end their list.
      if (open?.kind !== "bullets" && open?.kind !== "numbers") open = undefined;
      continue;
    }
    const kind = kindOf(line);
    // A line set in under an item belongs to it.
    if (kind === "text" && (open?.kind === "bullets" || open?.kind === "numbers")) {
      if (/^\s{2,}/.test(line)) {
        open.lines[open.lines.length - 1] += ` ${line.trim()}`;
        continue;
      }
    }
    if (open?.kind !== kind || kind === "heading" || kind === "figure") {
      open = { kind, lines: [] };
      blocks.push(open);
    }
    const without = bare[kind];
    open.lines.push(without ? line.replace(without, "") : line.trim());
  }
  return blocks;
}
