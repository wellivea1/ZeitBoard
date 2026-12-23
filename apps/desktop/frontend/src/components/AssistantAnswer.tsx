import { Fragment, useState, type ReactNode } from "react";
import { answerBlocks, placedFigure, tableRule, type AnswerBlock } from "../data/answerBlocks";
import type { AssistantFigure } from "../data/assistantFigures";
import { calendarDataChangedEvent } from "../data/calendar";
import { decisionButton, decisionLabel, decisionState } from "../data/decisionWords";
import { sleepDataChangedEvent } from "../data/sleepDataEvents";
import { loadTasks, type Task } from "../data/tasks";
import { useApprovals, type DecidedProposal, type ProposalDecision } from "../state/approvals";
import { useLoaded } from "../state/useLoaded";
import { blockWording } from "../utils/relativeTime";
import { Icon } from "./Icon";
import { InkDrawing } from "./InkDrawing";
import { DayStrips } from "./WeeksAhead";

// An assistant's answer: its words set out as a page is, and what it shows drawn
// by this window. The words are read as Markdown, never as HTML. A model may shape
// an answer as it likes; what is not Markdown it uses here stays as written.

const marked =
  /(\*\*[^*\n]+\*\*|\*(?=[^\s*])[^*\n]*[^\s*]\*|`[^`\n]+`|\[(?:task|event|contact)_[a-z0-9_-]+\])/;

/**
 * A name as it reads after the words before it. A model that writes
 * "call [task_1a2b]" cannot know that the task is named "Call the pharmacy".
 */
function nameAfter(before: string, name: string) {
  const [first = "", ...more] = name.split(" ");
  const said = /(\S+) $/.exec(before)?.[1] ?? "";
  return more.length > 0 && said.toLowerCase() === first.toLowerCase() ? more.join(" ") : name;
}

/** A line's words, with bold and italics set and each id in brackets given its name. */
function words(text: string, names: Record<string, string>): ReactNode[] {
  return text.split(marked).map((part, index, parts) => {
    if (index % 2 === 0) return <Fragment key={index}>{part}</Fragment>;
    if (part.startsWith("**")) {
      return <strong key={index}>{words(part.slice(2, -2), names)}</strong>;
    }
    if (part.startsWith("*")) return <em key={index}>{words(part.slice(1, -1), names)}</em>;
    if (part.startsWith("`")) return <Fragment key={index}>{part.slice(1, -1)}</Fragment>;
    return (
      <em className="answer-name" key={index}>
        {nameAfter(parts[index - 1] ?? "", names[part.slice(1, -1)] ?? "something in your plan")}
      </em>
    );
  });
}

function AnswerTable({ lines, names }: { lines: string[]; names: Record<string, string> }) {
  const rows = lines
    .filter((line) => !tableRule.test(line))
    .map((line) => line.replace(/^\s*\||\|\s*$/g, "").split("|"));
  // A second line of dashes makes the first a heading, as Markdown has it.
  const headed = lines.length > 1 && tableRule.test(lines[1]!);
  const cells = (row: string[], Cell: "th" | "td") =>
    row.map((cell, index) => <Cell key={index}>{words(cell.trim(), names)}</Cell>);
  return (
    <table className="answer-table">
      {headed && (
        <thead>
          <tr>{cells(rows[0]!, "th")}</tr>
        </thead>
      )}
      <tbody>
        {rows.slice(headed ? 1 : 0).map((row, index) => (
          <tr key={index}>{cells(row, "td")}</tr>
        ))}
      </tbody>
    </table>
  );
}

function AnswerBlock({
  block,
  names,
  figure,
}: {
  block: AnswerBlock;
  names: Record<string, string>;
  /** The figure a line puts here, if there is one of that number. */
  figure: (number: number) => ReactNode;
}) {
  const [first = ""] = block.lines;
  switch (block.kind) {
    case "figure":
      return figure(Number(placedFigure.exec(first)?.[1]));
    case "table":
      return <AnswerTable lines={block.lines} names={names} />;
    case "heading":
      return <h4>{words(first, names)}</h4>;
    case "text":
      return (
        <p>
          {block.lines.map((line, place) => (
            <Fragment key={place}>
              {place > 0 && <br />}
              {words(line, names)}
            </Fragment>
          ))}
        </p>
      );
    default: {
      const List = block.kind === "bullets" ? "ul" : "ol";
      return (
        <List>
          {block.lines.map((line, place) => (
            <li key={place}>{words(line, names)}</li>
          ))}
        </List>
      );
    }
  }
}

/** One task under an answer: its name, its time, and the decision it waits for. */
function TaskRow({
  task,
  suggestion,
  decided,
  busy,
  onDecide,
  onUndo,
}: {
  task: Task;
  suggestion: DecidedProposal | undefined;
  /** What was decided on this row, and can be undone here. */
  decided: { id: string; decision: ProposalDecision } | undefined;
  busy: boolean;
  onDecide: (suggestion: DecidedProposal, decision: ProposalDecision) => void;
  onUndo: (id: string) => void;
}) {
  const placed = suggestion
    ? { ...suggestion, label: suggestion.to }
    : task.status === "open"
      ? task.scheduled
      : undefined;
  const time = placed ? blockWording(placed.startAt, placed.endAt, placed.label) : "";
  const state = suggestion ? "suggested" : task.status === "done" ? "done" : "";
  return (
    <li>
      <span className="answer-task">
        <strong>{task.title}</strong>
        <small>{[time, state].filter(Boolean).join(" · ") || "No time yet"}</small>
      </span>
      {suggestion ? (
        <span className="answer-decide">
          <button
            className="week-decide"
            data-decision="accept"
            type="button"
            disabled={busy}
            title={decisionButton("approved")}
            aria-label={decisionLabel("approved", task.title)}
            onClick={() => onDecide(suggestion, "approved")}
          >
            <Icon name="check" />
          </button>
          <button
            className="week-decide"
            type="button"
            disabled={busy}
            title={decisionButton("rejected")}
            aria-label={decisionLabel("rejected", task.title)}
            onClick={() => onDecide(suggestion, "rejected")}
          >
            <Icon name="close" />
          </button>
        </span>
      ) : (
        decided && (
          <span className="answer-decided">
            {decisionState(decided.decision)}
            <button
              className="answer-undo"
              type="button"
              disabled={busy}
              aria-label={`Undo your answer on ${task.title}`}
              onClick={() => onUndo(decided.id)}
            >
              Undo
            </button>
          </span>
        )
      )}
    </li>
  );
}

/**
 * Tasks by name, read again as they change, so that a time accepted here, on
 * Home or in Plan reads the same in all three.
 */
function TaskFigure({ taskIds }: { taskIds: string[] }) {
  const { data } = useLoaded(() => loadTasks(), {
    events: [calendarDataChangedEvent, sleepDataChangedEvent],
  });
  const { pending, decided, decide, undo, busyProposalId, ready } = useApprovals();
  const [answered, setAnswered] = useState<Record<string, string>>({});
  if (!data) return null;
  const tasks = taskIds.flatMap((id) => data.tasks.filter((task) => task.taskId === id));
  if (tasks.length === 0) return null;
  return (
    <ul className="answer-figure answer-tasks">
      {tasks.map((task) => {
        const last = decided.find((item) => item.id === answered[task.taskId] && item.canUndo);
        return (
          <TaskRow
            task={task}
            suggestion={pending.find((item) => item.taskId === task.taskId)}
            decided={
              last && last.status !== "pending" ? { id: last.id, decision: last.status } : undefined
            }
            busy={!ready || busyProposalId !== null}
            onDecide={(suggestion, decision) => {
              setAnswered((before) => ({ ...before, [task.taskId]: suggestion.id }));
              decide(suggestion.id, decision);
            }}
            onUndo={undo}
            key={task.taskId}
          />
        );
      })}
    </ul>
  );
}

function Figure({ figure, loose = false }: { figure: AssistantFigure; loose?: boolean }) {
  switch (figure.kind) {
    case "days":
      return (
        <div className="answer-figure">
          <DayStrips days={figure.days} hoursLabel={figure.hoursLabel} compact />
        </div>
      );
    case "tasks":
      return <TaskFigure taskIds={figure.taskIds} />;
    case "drawing":
      return (
        <InkDrawing
          height={figure.height}
          marks={figure.marks}
          caption={figure.caption}
          loose={loose}
        />
      );
  }
}

export function AssistantAnswer({
  text,
  names = {},
  figures = [],
}: {
  text: string;
  names?: Record<string, string>;
  figures?: AssistantFigure[];
}) {
  const blocks = answerBlocks(text);
  const placed = new Set(
    blocks.flatMap((block) =>
      block.kind === "figure" ? [Number(placedFigure.exec(block.lines[0]!)?.[1])] : [],
    ),
  );
  const loose = figures.filter((figure) => !placed.has(figure.number));
  return (
    <>
      {/* A drawing the model gave no place comes first, so that the words can run
          beside a small one. The stylesheet sets a wide one under them. */}
      {loose.map(
        (figure, index) =>
          figure.kind === "drawing" && <Figure figure={figure} loose key={`drawing${index}`} />,
      )}
      {blocks.map((block, index) => (
        <AnswerBlock
          block={block}
          names={names}
          figure={(number) => {
            const figure = figures.find((item) => item.number === number);
            return figure ? <Figure figure={figure} /> : null;
          }}
          key={index}
        />
      ))}
      {loose.map(
        (figure, index) =>
          figure.kind !== "drawing" && <Figure figure={figure} key={`figure${index}`} />,
      )}
    </>
  );
}
