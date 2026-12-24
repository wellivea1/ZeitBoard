import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { HiddenNotesSettings } from "../screens/settings/HiddenNotesSettings";
import { noticeCatalog, showAllNotices } from "../state/notices";
import { Notice } from "./Notice";

beforeEach(() => {
  window.localStorage.clear();
  showAllNotices();
});

function page() {
  return render(
    <>
      <Notice id="home.setup">What is left to set up.</Notice>
      <HiddenNotesSettings />
    </>,
  );
}

describe("dismissible notes", () => {
  it("closes with its ×, stays closed, and comes back from Settings", () => {
    const { unmount } = page();
    expect(screen.getByRole("complementary", { name: "More you can set up" })).toBeVisible();
    // Settings says nothing of hidden notes while there are none.
    expect(screen.queryByRole("heading", { name: "Hidden notes" })).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Hide the note “More you can set up”" }));
    expect(screen.queryByText("What is left to set up.")).toBeNull();
    const list = screen.getByRole("region", { name: "Hidden notes" });
    expect(within(list).getByText("More you can set up")).toBeVisible();
    expect(within(list).getByText("Home")).toBeVisible();

    // Remembered across a reload of the page.
    unmount();
    page();
    expect(screen.queryByText("What is left to set up.")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Show again" }));
    expect(screen.getByText("What is left to set up.")).toBeVisible();
    expect(screen.queryByRole("heading", { name: "Hidden notes" })).toBeNull();
  });

  it("names every note in the catalogue with a title and a place", () => {
    for (const entry of Object.values(noticeCatalog)) {
      expect(entry.title.length).toBeGreaterThan(3);
      expect(entry.where.length).toBeGreaterThan(3);
    }
  });
});
