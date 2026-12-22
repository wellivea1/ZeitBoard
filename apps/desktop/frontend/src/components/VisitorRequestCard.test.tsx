import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defaultSlot, type VisitorRequest } from "../data/visitorRequests";
import type { VisitorSlot } from "../state/visitorRequests";
import { VisitorRequestCard } from "./VisitorRequestCard";

const decide = vi.fn();
let draft: VisitorSlot | undefined;
vi.mock("../state/visitorRequests", () => ({
  useVisitorRequests: () => ({
    data: { status: "ok" },
    busyId: null,
    drafts: draft ? { "visitor-1": draft } : {},
    setDraft: vi.fn(),
    decide,
  }),
}));
vi.mock("../state/approvalQueue", () => ({ useApprovalQueue: () => ({ now: Date.now() }) }));
vi.mock("./VisitorThread", () => ({ VisitorThread: () => null }));

// Tuesday evening. Sam asks for 7 to 9 the next morning, inside a sleep that
// is likely from 11:15 PM to 9:45 AM.
const now = new Date(2026, 11, 22, 18, 0);
const at = (day: number, hour: number, minute = 0) =>
  new Date(2026, 11, day, hour, minute).toISOString();

const request: VisitorRequest = {
  status: "pending",
  expiresAt: at(29, 18),
  proposalId: "visitor-1",
  linkLabel: "Friends",
  handle: "Sam",
  windowLabel: "Wed Dec 23, 7:00 AM to 9:00 AM",
  windowStartAt: at(23, 7),
  windowEndAt: at(23, 9),
  durationMinutes: 30,
  sleepWindows: [{ startAt: at(22, 23, 14), endAt: at(23, 9, 44) }],
  clashes: [],
  createdLabel: "Asked Dec 22",
  expiresLabel: "expires Dec 29",
  approvalDisclosure: "If you accept, they see the exact time you pick.",
  decisionToken: "token",
  messages: [],
  canMessage: false,
};

beforeEach(() => vi.useFakeTimers({ now, toFake: ["Date"] }));
afterEach(() => {
  vi.useRealTimers();
  draft = undefined;
  decide.mockReset();
});

describe("a time request", () => {
  it("says when the time falls in likely sleep, and still lets the owner answer", () => {
    render(<VisitorRequestCard request={request} />);
    expect(screen.getByRole("status")).toHaveTextContent(
      "You may be asleep then: sleep is likely between 11:15 PM and 9:45 AM tonight. None of the time they asked for is clear of it.",
    );
    fireEvent.click(screen.getByRole("button", { name: /Accept/ }));
    expect(decide).toHaveBeenCalledWith(request, "approved", defaultSlot(request));
  });

  it("starts from the first time the owner is likely awake and free", () => {
    const later: VisitorRequest = {
      ...request,
      windowEndAt: at(23, 13),
      suggestedStartAt: at(23, 9, 45),
      suggestedEndAt: at(23, 10, 15),
    };
    render(<VisitorRequestCard request={later} />);
    expect(screen.getByLabelText("Starts")).toHaveValue("2026-12-23T09:45");
    expect(screen.getByLabelText("Ends")).toHaveValue("2026-12-23T10:15");
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("names what is already in the calendar then", () => {
    draft = { start: "2026-12-23T11:00", end: "2026-12-23T11:30" };
    render(
      <VisitorRequestCard
        request={{
          ...request,
          windowEndAt: at(23, 13),
          suggestedStartAt: at(23, 9, 45),
          suggestedEndAt: at(23, 10, 15),
          clashes: [{ title: "Dentist", startAt: at(23, 11), endAt: at(23, 12) }],
        }}
      />,
    );
    expect(screen.getByRole("status")).toHaveTextContent(
      "You already have Dentist between 11:00 AM and 12:00 PM tomorrow.",
    );
  });

  it("says so when there is no forecast to check it against", () => {
    const note = "There is no forecast just now to check this time against.";
    render(<VisitorRequestCard request={{ ...request, sleepWindows: [], forecastNote: note }} />);
    expect(screen.getByRole("note")).toHaveTextContent(note);
  });
});
