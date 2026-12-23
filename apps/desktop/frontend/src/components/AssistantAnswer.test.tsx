import { fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { answerBlocks } from "../data/answerBlocks";
import type { AssistantFigure } from "../data/assistantFigures";
import { ApprovalsProvider } from "../state/approvals";
import { AssistantAnswer } from "./AssistantAnswer";

afterEach(() => {
  delete (globalThis as unknown as { go?: unknown }).go;
});

const show = (text: string, more: Omit<Parameters<typeof AssistantAnswer>[0], "text"> = {}) =>
  render(
    <ApprovalsProvider>
      <AssistantAnswer text={text} {...more} />
    </ApprovalsProvider>,
  ).container;

it("sets out paragraphs, lists and bold words", () => {
  const container = show(
    "You have **two** things:\n- **Today:** the tap\n\n- Tomorrow: the lease\n  after lunch\n\nNothing clashes.\n1. First\n2) Second",
  );
  expect([...container.children].map((element) => element.tagName)).toEqual(["P", "UL", "P", "OL"]);
  expect([...container.querySelectorAll("li")].map((item) => item.textContent)).toEqual([
    "Today: the tap",
    "Tomorrow: the lease after lunch",
    "First",
    "Second",
  ]);
  expect([...container.querySelectorAll("strong")].map((bold) => bold.textContent)).toEqual([
    "two",
    "Today:",
  ]);
});

it("sets out headings, tables and italics", () => {
  const container = show(
    "### This week\nIt gets *later*.\n\n| Day | Awake from |\n|---|:--|\n| **Thu** | [event_003] |\n| Fri | 3 PM |",
    { names: { event_003: "Choir" } },
  );
  expect([...container.children].map((element) => element.tagName)).toEqual(["H4", "P", "TABLE"]);
  expect(container.querySelector("em")).toHaveTextContent("later");
  expect([...container.querySelectorAll("th")].map((cell) => cell.textContent)).toEqual([
    "Day",
    "Awake from",
  ]);
  expect([...container.querySelectorAll("td")].map((cell) => cell.textContent)).toEqual([
    "Thu",
    "Choir",
    "Fri",
    "3 PM",
  ]);
});

it("never reads an answer as HTML", () => {
  const container = show('<img src=x onerror="alert(1)"> [a link](https://example.com) 2 * 3 * 4');
  expect(container.querySelector("img, a, em, strong")).toBeNull();
  expect(container).toHaveTextContent(
    '<img src=x onerror="alert(1)"> [a link](https://example.com) 2 * 3 * 4',
  );
  expect(answerBlocks("")).toEqual([]);
});

// The model puts a figure where it belongs, or leaves it to stand with the whole.
it("puts figures where the answer says", () => {
  const drawing = (number: number, caption: string): AssistantFigure => ({
    kind: "drawing",
    number,
    height: 60,
    caption,
    marks: [{ shape: "circle", numbers: { cx: 9, cy: 9, r: 4 }, tones: [] }],
  });
  const container = show("Now: [show 2]\nThen:\n[show 7]", {
    figures: [drawing(1, "With the whole"), drawing(2, "In its place")],
  });
  expect(
    [...container.children].map(
      (element) => element.getAttribute("aria-label") ?? element.textContent,
    ),
  ).toEqual(["With the whole", "Now:", "In its place", "Then:"]);
});

// "Call [task_b]" was read as "call Call the pharmacy".
it("does not say a task's first word twice", () => {
  const container = show("You could call [task_b] first. [task_b] is short.", {
    names: { task_b: "Call the pharmacy" },
  });
  expect(container).toHaveTextContent(
    "You could call the pharmacy first. Call the pharmacy is short.",
  );
});

it("puts this computer's names where the model wrote ids", () => {
  const container = show("**[task_01]** fits before [event_003], unlike [task_99].", {
    names: { task_01: "Tax return", event_003: "Choir practice" },
  });
  expect(container).toHaveTextContent(
    "Tax return fits before Choir practice, unlike something in your plan.",
  );
  expect(container.querySelector("strong .answer-name")).toHaveTextContent("Tax return");
});

const task = (taskId: string, title: string, more = {}) => ({
  taskId,
  title,
  revision: 1,
  durationMinutes: 45,
  durationLabel: "45 minutes",
  status: "open",
  createdLabel: "Added today",
  updatedAt: "2027-02-10T12:00:00Z",
  needsReview: false,
  preferredAfterWakeMinutes: 0,
  minimumConfidence: "",
  ...more,
});

const suggested = (decision: string) => ({
  id: "proposal_1",
  taskId: "task_01",
  origin: "scheduler",
  kind: "Place",
  title: "Tax return",
  to: "Thu Feb 11, 2:00 PM to 4:00 PM",
  startAt: "2027-02-11T19:00:00Z",
  endAt: "2027-02-11T21:00:00Z",
  rhythmContext: "after you wake",
  confidence: "Medium",
  explanationCodes: ["inside_likely_wake"],
  reasonLabels: ["You are likely to be awake"],
  createdLabel: "Suggested",
  expiresLabel: "Later",
  decision,
  canUndo: decision !== "pending",
});

// A time can be accepted where it is asked about, and taken back there.
it("lists tasks with their times, to accept and undo in place", async () => {
  let decision = "pending";
  const decide = vi.fn(async (input: { decision: string }) => {
    decision = input.decision;
    return { proposalId: "proposal_1", decision, message: "Saved." };
  });
  (globalThis as unknown as { go?: unknown }).go = {
    main: {
      App: {
        ListTasks: async () => ({
          status: "ok",
          tasks: [task("task_01", "Tax return"), task("task_02", "Groceries")],
        }),
        GetProposals: async () => ({
          status: "estimated",
          fixtureMode: false,
          taskConflicts: [],
          taskConflictHistory: [],
          proposals: [suggested(decision)],
          unplaced: [],
        }),
        DecideLocalProposal: decide,
        UndoLocalProposalDecision: async () => {
          decision = "pending";
          return { proposalId: "proposal_1", decision: "undone", message: "Undone." };
        },
      },
    },
  };
  show("Two tasks.", {
    figures: [{ kind: "tasks", number: 1, taskIds: ["task_01", "task_02", "gone"] }],
  });
  const rows = await screen.findAllByRole("listitem");
  expect(rows).toHaveLength(2);
  expect(within(rows[1]!).getByText("No time yet")).toBeInTheDocument();
  fireEvent.click(
    await screen.findByRole("button", { name: "Accept the suggested time for Tax return" }),
  );
  fireEvent.click(await screen.findByRole("button", { name: "Undo your answer on Tax return" }));
  expect(decide).toHaveBeenCalledTimes(1);
  expect(
    await screen.findByRole("button", { name: "Decline the suggested time for Tax return" }),
  ).toBeInTheDocument();
});

it("draws days with what is outlined on them", () => {
  const container = show("Afternoons are best.", {
    figures: [
      {
        kind: "days",
        number: 1,
        hoursLabel: "When Mum can be reached",
        days: [
          {
            civilDate: "2027-02-11",
            weekday: 4,
            bands: [{ kind: "asleep", fromHour: 5, toHour: 12 }],
            open: [{ fromHour: 5, toHour: 16 }],
            events: [],
            fit: "part",
            awakeLabel: "2:15 PM – 4:00 PM",
          },
        ],
      },
    ],
  });
  expect(container).toHaveTextContent("When Mum can be reached");
  // The words beside the strip are there for whoever does not see it.
  expect(screen.getByRole("listitem")).toHaveTextContent("2:15 PM – 4:00 PM");
  expect(container).not.toHaveTextContent("In your calendar");
});
