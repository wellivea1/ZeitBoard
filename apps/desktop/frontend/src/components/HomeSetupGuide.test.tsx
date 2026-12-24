import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { HomeSetupGuide } from "./HomeSetupGuide";

function install(steps: { id: string; done: boolean }[]) {
  (globalThis as unknown as { go?: unknown }).go = {
    main: { App: { GetSetupGuide: async () => ({ steps }) } },
  };
}

beforeEach(() => {
  window.localStorage.clear();
});

afterEach(() => {
  delete (globalThis as unknown as { go?: unknown }).go;
});

describe("HomeSetupGuide", () => {
  it("links to each step still to do, and leaves out the ones that are done", async () => {
    install([
      { id: "phone", done: false },
      { id: "reaching", done: true },
      { id: "calendar", done: false },
      { id: "startup", done: false },
    ]);
    render(<HomeSetupGuide />);

    const note = await screen.findByRole("complementary", { name: "More you can set up" });
    expect(
      within(note)
        .getAllByRole("link")
        .map((link) => [link.textContent, link.getAttribute("href")]),
    ).toEqual([
      ["Nights from your phone", "#/settings/devices"],
      ["Your calendar", "#/data-sources"],
      ["Start with Windows", "#/settings/computer"],
    ]);
  });

  it("goes by itself once every step is done", async () => {
    install([
      { id: "phone", done: true },
      { id: "reaching", done: true },
    ]);
    const { container } = render(<HomeSetupGuide />);
    // Give the read time to land; the note must still not appear.
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(container).toBeEmptyDOMElement();
  });

  it("shows nothing outside the desktop app", async () => {
    const { container } = render(<HomeSetupGuide />);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(container).toBeEmptyDOMElement();
  });

  // Closed, it stays closed, and Settings › Display can show it again.
  it("closes for good", async () => {
    install([{ id: "calendar", done: false }]);
    const { unmount } = render(<HomeSetupGuide />);
    fireEvent.click(
      await screen.findByRole("button", { name: "Hide the note “More you can set up”" }),
    );
    // The note can be found a moment before it listens for being closed; it
    // then reads that it was, and goes.
    await waitFor(() => expect(screen.queryByRole("complementary")).toBeNull());
    unmount();

    const { container } = render(<HomeSetupGuide />);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(container).toBeEmptyDOMElement();
    expect(window.localStorage.getItem("zeitboard.notices.hidden")).toContain("home.setup");
  });
});
