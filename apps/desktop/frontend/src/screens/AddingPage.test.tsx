import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { AddingPage } from "./AddingPage";

const root = globalThis as { go?: unknown };
afterEach(() => {
  cleanup();
  delete root.go;
});

function opened(offer: string, there: string) {
  const methods = {
    GetOffer: async () => ({ offer, version: "0.2.0", there }),
    Accept: vi.fn(async () => undefined),
    OpenAsItIs: vi.fn(async () => undefined),
  };
  root.go = { main: { Adding: methods } };
  render(<AddingPage />);
  return methods;
}

it.each([
  ["add", "", "Add ZeitBoard to your applications?", "Add it", "Open it without adding it"],
  ["update", "0.1.0", "Update ZeitBoard to 0.2.0", "Update", "Open 0.1.0"],
  ["again", "0.2.0", "ZeitBoard 0.2.0 is already here", "Add it again", "Open ZeitBoard"],
])("offers to %s", async (offer, there, heading, accept, other) => {
  const methods = opened(offer, there);
  expect(await screen.findByRole("heading", { name: heading })).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: accept }));
  expect(methods.Accept).toHaveBeenCalledOnce();
  cleanup();
  render(<AddingPage />);
  fireEvent.click(await screen.findByRole("button", { name: other }));
  expect(methods.OpenAsItIs).toHaveBeenCalledOnce();
});

it("does not offer to put an older file over a newer one", async () => {
  opened("older", "0.3.0");
  expect(await screen.findByText("It has 0.3.0. This file is 0.2.0.")).toBeVisible();
  expect(screen.getAllByRole("button")).toHaveLength(1);
  expect(screen.getByRole("button", { name: "Open 0.3.0" })).toBeVisible();
});

it("says what went wrong and lets it be tried again", async () => {
  const methods = opened("update", "0.1.0");
  methods.Accept.mockRejectedValueOnce(
    "ZeitBoard is still running. Quit it in its Settings, then try again.",
  );
  fireEvent.click(await screen.findByRole("button", { name: "Update" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("still running");
  expect(screen.getByRole("button", { name: "Update" })).toBeEnabled();
});
