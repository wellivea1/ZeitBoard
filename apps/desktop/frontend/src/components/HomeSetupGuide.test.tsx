import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import type { SetupStep, SetupStepId } from "../data/setup";
import { HomeSetupGuide } from "./HomeSetupGuide";

const step = (id: SetupStepId, stands: Partial<SetupStep> = {}): SetupStep => ({
  id,
  done: false,
  skipped: false,
  unavailable: false,
  summary: "",
  ...stands,
});

beforeEach(() => {
  window.localStorage.clear();
});

describe("HomeSetupGuide", () => {
  it("links to each part still to do, and to nothing this computer cannot", () => {
    render(
      <HomeSetupGuide
        steps={[
          step("server"),
          step("phone", { skipped: true }),
          step("nights"),
          step("calendar"),
          step("assistant", { done: true }),
          step("computer", { unavailable: true }),
          step("reaching"),
        ]}
      />,
    );
    const note = screen.getByRole("complementary", { name: "More you can set up" });
    expect(
      within(note)
        .getAllByRole("link")
        .map((link) => [link.textContent, link.getAttribute("href")]),
    ).toEqual([
      ["Your Android phone", "#/settings/devices"],
      ["Your calendar", "#/data-sources"],
      ["Who you need to reach", "#/settings/reaching"],
    ]);
  });

  it("goes by itself once every part is done, and says nothing without the app", () => {
    const { container, rerender } = render(
      <HomeSetupGuide steps={[step("phone", { done: true })]} />,
    );
    expect(container).toBeEmptyDOMElement();
    rerender(<HomeSetupGuide steps={[]} />);
    expect(container).toBeEmptyDOMElement();
  });

  // Closed, it stays closed, and Settings › Display can show it again.
  it("closes for good", async () => {
    const steps = [step("calendar")];
    const { unmount } = render(<HomeSetupGuide steps={steps} />);
    fireEvent.click(
      await screen.findByRole("button", { name: "Hide the note “More you can set up”" }),
    );
    // The note can be found a moment before it listens for being closed; it
    // then reads that it was, and goes.
    await waitFor(() => expect(screen.queryByRole("complementary")).toBeNull());
    unmount();
    const { container } = render(<HomeSetupGuide steps={steps} />);
    expect(container).toBeEmptyDOMElement();
    expect(window.localStorage.getItem("zeitboard.notices.hidden")).toContain("home.setup");
  });
});
