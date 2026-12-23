import { fireEvent, render, screen, within } from "@testing-library/react";
import { expect, it } from "vitest";
import { testedChoices } from "../data/assistantAdvice";
import { AssistantAdvice } from "./AssistantAdvice";

const open = (model: string | undefined, reasoning?: string) => {
  render(<AssistantAdvice model={model} reasoning={reasoning} />);
  fireEvent.click(screen.getByRole("button", { name: "Choosing a model and a level" }));
};

it("begins with the model and level in use", () => {
  open("gpt-6.1-terra");
  expect(screen.getByText("You use GPT-6.1 Terra, Low, ZeitBoard's own pick.")).toBeInTheDocument();
  expect(screen.getByText(/It got everything right, figures too/)).toBeInTheDocument();
  const rows = within(screen.getByRole("table")).getAllByRole("row");
  expect(rows).toHaveLength(testedChoices.length + 1);
  expect(rows.filter((row) => row.hasAttribute("data-yours"))).toHaveLength(1);
});

it("says so when that was not tested", () => {
  open("gpt-6-luna", "xhigh");
  expect(screen.getByText("What you have chosen has not been tested.")).toBeInTheDocument();
});

// A level asked fewer questions says how many, so that six of six is not read as
// twenty of twenty.
it("shows how many questions each was asked", () => {
  open("gpt-6.2-sol", "max");
  const mine = screen.getByRole("row", { name: /GPT-6.2-Sol, Max/ });
  expect(mine).toHaveTextContent("6 of 6not asked67 s");
  expect(screen.getByRole("row", { name: /GPT-6-Luna, Low/ })).toHaveTextContent("14 of 207 of 9");
});
