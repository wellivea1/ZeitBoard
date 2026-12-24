import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { CalendarEventSegment } from "../data/calendar";
import { EventInspector } from "./WeekDetails";

const event = {
  segmentId: "event_1_20260708",
  eventId: "event_1",
  title: "Library",
  startAt: "2026-07-08T19:00:00Z",
  endAt: "2026-07-08T20:00:00Z",
  ownership: "owner",
  sourceLabel: "Calendar",
  startLabel: "3 PM",
  endLabel: "4 PM",
} as CalendarEventSegment;

const stored = {
  ...event,
  zoneId: "America/New_York",
  startLocal: "2026-07-08T15:00:00-04:00",
  endLocal: "2026-07-08T16:00:00-04:00",
  revision: 2,
};

function inspect(get: () => Promise<typeof stored>) {
  const remove = vi.fn(async () => undefined);
  (globalThis as { go?: unknown }).go = {
    main: { App: { GetOwnerEvent: get, DeleteOwnerEvent: remove } },
  };
  const actions = { onClose: vi.fn(), onChange: vi.fn(), onDeleted: vi.fn() };
  const { rerender } = render(<EventInspector event={event} {...actions} />);
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  return {
    remove,
    select: (next: CalendarEventSegment) => rerender(<EventInspector event={next} {...actions} />),
  };
}

afterEach(() => {
  delete (globalThis as { go?: unknown }).go;
});

it("does not transfer a delete confirmation to a different appointment", async () => {
  const { select, remove } = inspect(async () => stored);
  await screen.findByRole("button", { name: "Delete event" });
  select({ ...event, eventId: "event_2", segmentId: "event_2_20260708", title: "Museum" });
  expect(screen.queryByRole("button", { name: "Delete event" })).toBeNull();
  expect(screen.getByRole("button", { name: "Delete" })).toBeVisible();
  expect(remove).not.toHaveBeenCalled();
});

it("sends the revision the owner confirmed even if another device edited the event", async () => {
  let revision = 2;
  const { remove } = inspect(async () => ({ ...stored, revision }));
  const confirm = await screen.findByRole("button", { name: "Delete event" });
  revision++;
  fireEvent.click(confirm);
  await waitFor(() => expect(remove).toHaveBeenCalledWith({ eventId: "event_1", revision: 2 }));
});

it("asks for a fresh review if the event changed before confirmation", async () => {
  const { remove } = inspect(async () => ({ ...stored, title: "Updated appointment" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(/changed/);
  expect(screen.queryByRole("button", { name: "Delete event" })).toBeNull();
  expect(remove).not.toHaveBeenCalled();
});
