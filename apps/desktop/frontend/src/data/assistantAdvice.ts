import { levelName } from "./assistantReasoning";

// What testing found of the models a ChatGPT plan offers, at the levels they can
// be asked to think at. docs/assistant-evaluation.md says how it was measured,
// and docs/verification.md what came back. Nothing here is a guess: a model or a
// level that was not tested has no line.

export interface TestedChoice {
  model: string;
  name: string;
  level: string;
  /** How many of the questions it answered rightly, of how many. */
  answers: [number, number];
  /** The same for the questions that ask for a figure, if it was asked them. */
  figures?: [number, number];
  /** Seconds the middle answer took. */
  seconds: number;
  /** What it did well or badly, in a sentence, for whoever uses it. */
  says: string;
}

export const testedOn = "2026-12-23";

export const testedChoices: readonly TestedChoice[] = [
  {
    model: "gpt-6.2-sol",
    name: "GPT-6.2-Sol",
    level: "low",
    answers: [20, 20],
    figures: [9, 9],
    seconds: 5,
    says: "It got everything right, and higher levels did no better.",
  },
  {
    model: "gpt-6.2-sol",
    name: "GPT-6.2-Sol",
    level: "medium",
    answers: [20, 20],
    figures: [9, 9],
    seconds: 5,
    says: "It got everything right, as Low did.",
  },
  {
    model: "gpt-6.2-sol",
    name: "GPT-6.2-Sol",
    level: "high",
    answers: [6, 6],
    figures: [9, 9],
    seconds: 10,
    says: "It did no better than Low and took twice as long.",
  },
  {
    model: "gpt-6.2-sol",
    name: "GPT-6.2-Sol",
    level: "max",
    answers: [6, 6],
    seconds: 67,
    says: "It did no better than Low, and most answers took a minute or more.",
  },
  {
    model: "gpt-6.3-astra",
    name: "GPT-6.3-Astra",
    level: "low",
    answers: [20, 20],
    figures: [9, 9],
    seconds: 6,
    says: "It got everything right. It says the most, and draws the best.",
  },
  {
    model: "gpt-6.1-terra",
    name: "GPT-6.1 Terra",
    level: "low",
    answers: [20, 20],
    figures: [9, 9],
    seconds: 3,
    says: "It got everything right, figures too, and quickly, though one answer in ten took about half a minute.",
  },
  {
    model: "gpt-6-luna",
    name: "GPT-6-Luna",
    level: "medium",
    answers: [15, 20],
    figures: [8, 9],
    seconds: 3,
    says: "It got a day or a time wrong in one answer out of four, so check what it tells you.",
  },
  {
    model: "gpt-6-luna",
    name: "GPT-6-Luna",
    level: "low",
    answers: [14, 20],
    figures: [7, 9],
    seconds: 3,
    says: "It got a day or a time wrong in three answers out of ten, so check what it tells you.",
  },
];

/** What testing found of a model at a level, if it was tested. */
export function testedChoice(model: string, level: string): TestedChoice | undefined {
  return testedChoices.find((choice) => choice.model === model && choice.level === level);
}

export const choiceName = (choice: TestedChoice) => `${choice.name}, ${levelName(choice.level)}`;
