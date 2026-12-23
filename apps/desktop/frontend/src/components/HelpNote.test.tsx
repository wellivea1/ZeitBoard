import { fireEvent, render, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { HelpNote } from "./HelpNote";

it("opens beside its button, and closes with it, Escape or a click elsewhere", () => {
  render(
    <>
      <HelpNote label="Choosing a level">
        <p>Low is enough.</p>
      </HelpNote>
      <p>Elsewhere</p>
    </>,
  );
  const button = screen.getByRole("button", { name: "Choosing a level" });
  const note = () => screen.queryByRole("region", { name: "Choosing a level" });
  expect(note()).toBeNull();
  fireEvent.click(button);
  expect(note()).toHaveTextContent("Low is enough.");
  expect(button).toHaveAttribute("aria-expanded", "true");
  fireEvent.click(button);
  expect(note()).toBeNull();
  fireEvent.click(button);
  fireEvent.keyDown(document, { key: "Escape" });
  expect(note()).toBeNull();
  expect(button).toHaveFocus();
  fireEvent.click(button);
  fireEvent.pointerDown(screen.getByText("Low is enough."));
  expect(note()).not.toBeNull();
  fireEvent.pointerDown(screen.getByText("Elsewhere"));
  expect(note()).toBeNull();
});
