import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { normalizeWeeksAhead } from "../data/weeksAhead";
import { WeeksAhead } from "./WeeksAhead";

const choice = {
  id: "contact-1",
  name: "The dentist",
  words: "Monday to Friday, 9:00 AM to 5:00 PM",
};
const office = [{ fromHour: 9, toHour: 17 }];
const view = {
  status: "available",
  choices: [choice],
  hoursId: "contact-1",
  summary:
    "You are likely to be awake for most of the time they are open from Mon, Jan 4 to Fri, Jan 8.",
  reach: "Past Tue, Jan 26 the forecast cannot say which hours you will be awake.",
  basis: "Checked against your own nights.",
  days: [
    {
      civilDate: "2027-01-04",
      weekday: 1,
      bands: [{ fromHour: 0, toHour: 7, kind: "asleep" }],
      open: office,
      events: [],
      fit: "awake",
      awakeLabel: "9:00 AM – 5:00 PM",
    },
    {
      civilDate: "2027-01-05",
      weekday: 2,
      bands: [{ fromHour: 8, toHour: 15, kind: "asleep" }],
      open: office,
      events: [{ fromHour: 10, toHour: 11, title: "Haircut" }],
      fit: "asleep",
    },
    { civilDate: "2027-01-09", weekday: 6, bands: [], open: [], events: [], fit: "closed" },
  ],
  booked: [
    {
      title: "Haircut",
      startAt: "2027-01-05T15:00:00Z",
      endAt: "2027-01-05T16:00:00Z",
      fit: "asleep",
    },
  ],
};

function serve(GetWeeksAhead: unknown) {
  (globalThis as { go?: unknown }).go = { main: { App: { GetWeeksAhead } } };
}

afterEach(() => {
  delete (globalThis as { go?: unknown }).go;
});

describe("the weeks ahead", () => {
  it("answers in words, day by day, and says what is booked in likely sleep", async () => {
    serve(async () => view);
    render(<WeeksAhead />);
    expect(await screen.findByText(view.summary)).toBeVisible();
    const days = within(screen.getByRole("list", { name: /Each day/ })).getAllByRole("listitem");
    expect(days.map((day) => day.textContent)).toEqual([
      expect.stringMatching(/^January .*4.*9:00 AM – 5:00 PM$/),
      expect.stringMatching(/5.*Likely asleep$/),
      expect.stringMatching(/9.*Closed$/),
    ]);
    expect(screen.getByText("Haircut").closest("li")).toHaveTextContent(
      /You are likely to be asleep then\.$/,
    );
    expect(screen.getByText(view.reach)).toBeVisible();
    expect(screen.getByText(view.basis)).toBeVisible();
  });

  it("fits other hours when they are chosen", async () => {
    const GetWeeksAhead = vi.fn(async (input: { hoursId: string }) => ({
      ...view,
      hoursId: input.hoursId || "contact-1",
    }));
    serve(GetWeeksAhead);
    render(<WeeksAhead />);
    const hours = await screen.findByLabelText("Hours to fit");
    expect(hours).toHaveValue("contact-1");
    fireEvent.change(hours, { target: { value: "any" } });
    await waitFor(() => expect(screen.getByLabelText("Hours to fit")).toHaveValue("any"));
    expect(GetWeeksAhead).toHaveBeenLastCalledWith({ hoursId: "any" });
  });

  it("says why when there is nothing to look ahead from", async () => {
    const message = "ZeitBoard looks ahead once it has seven nights of main sleep.";
    serve(async () => ({ ...view, status: "unavailable", message, days: [], booked: [] }));
    render(<WeeksAhead />);
    expect(await screen.findByText(message)).toBeVisible();
  });

  it("does not draw days with one missing", () => {
    expect(normalizeWeeksAhead(view)?.days).toHaveLength(3);
    const broken = {
      ...view,
      days: [...view.days, { civilDate: "soon", weekday: 1, fit: "awake" }],
    };
    expect(normalizeWeeksAhead(broken)).toBeUndefined();
  });
});
