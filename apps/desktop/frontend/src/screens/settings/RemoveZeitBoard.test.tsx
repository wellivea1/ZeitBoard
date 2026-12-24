import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { RemoveZeitBoard } from "./RemoveZeitBoard";

const root = globalThis as { go?: unknown };
afterEach(() => {
  cleanup();
  delete root.go;
});

function removing() {
  const remove = vi.fn(async () => undefined);
  root.go = { main: { App: { RemoveZeitBoard: remove } } };
  render(<RemoveZeitBoard />);
  fireEvent.click(screen.getByRole("button", { name: "Remove" }));
  return remove;
}

it("keeps the records unless told otherwise", () => {
  const remove = removing();
  expect(screen.getByText(/Otherwise it stays/)).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "Remove ZeitBoard" }));
  expect(remove).toHaveBeenCalledWith({ records: false });
});

it("deletes the records only after the word is typed", () => {
  const remove = removing();
  fireEvent.click(
    screen.getByRole("checkbox", { name: "Delete everything I have recorded as well" }),
  );
  const button = screen.getByRole("button", { name: "Remove and delete" });
  expect(button).toBeDisabled();
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "DELETE" } });
  fireEvent.click(button);
  expect(remove).toHaveBeenCalledWith({ records: true });
});

it("forgets the tick when it is not gone through with", () => {
  removing();
  fireEvent.click(screen.getByRole("checkbox"));
  fireEvent.click(screen.getByRole("button", { name: "Keep it" }));
  fireEvent.click(screen.getByRole("button", { name: "Remove" }));
  expect(screen.getByRole("checkbox")).not.toBeChecked();
});
