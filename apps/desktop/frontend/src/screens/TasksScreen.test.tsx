import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from "vitest";
import { TasksScreen } from "./TasksScreen";
import { calendarDataChangedEvent } from "../data/calendar";

// These tests are about the task list and editor. The decision queue beside it
// has its own tests and needs the whole review-queue provider tree.
vi.mock("../components/DecisionQueue", () => ({
  DecisionQueue: () => null,
  DecisionHistory: () => null,
}));
const task = {
  needsReview: false,
  updatedAt: "2026-09-21T12:00:00Z",
  taskId: "task_synthetic",
  revision: 4,
  title: "File paperwork",
  durationMinutes: 30,
  durationLabel: "30 minutes",
  status: "open",
  createdLabel: "Added Sep 8",
  earliestStartAt: "2026-11-01T06:30:12Z",
  latestFinishAt: "2026-11-01T09:00:00Z",
  preferredAfterWakeMinutes: 90,
  minimumConfidence: "medium",
};
const list = { status: "ok", tasks: [task] };
const service = { ListTasks: vi.fn(), UpdateTask: vi.fn(), AddTask: vi.fn(), DeleteTask: vi.fn() };
beforeEach(() => {
  for (const method of Object.values(service)) method.mockReset().mockResolvedValue(list);
  (globalThis as { go?: unknown }).go = { main: { App: service } };
});
afterEach(() => {
  delete (globalThis as { go?: unknown }).go;
});

describe("task workflow", () => {
  it("edits a task without dropping deadlines, wake constraints, or its revision", async () => {
    render(<TasksScreen />);
    fireEvent.click(await screen.findByRole("button", { name: "Edit File paperwork" }));
    expect(screen.getByRole("textbox", { name: "Task" })).toHaveFocus();
    expect(screen.getByLabelText("Minutes after waking")).toHaveValue(90);
    fireEvent.change(screen.getByRole("textbox", { name: "Task" }), {
      target: { value: "Submit paperwork" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() =>
      expect(service.UpdateTask).toHaveBeenCalledWith(
        expect.objectContaining({
          taskId: task.taskId,
          revision: 4,
          title: "Submit paperwork",
          durationMinutes: 30,
          earliestStartAt: task.earliestStartAt,
          latestFinishAt: task.latestFinishAt,
          preferredAfterWakeMinutes: 90,
          minimumConfidence: "medium",
        }),
      ),
    );
    expect(service.AddTask).not.toHaveBeenCalled();
    await waitFor(() =>
      expect(screen.getByRole("status")).toHaveTextContent("Updated Submit paperwork"),
    );
  });

  it("requires a separate delete decision and offers keeping the task", async () => {
    service.DeleteTask.mockResolvedValue({ status: "ok", tasks: [] });
    render(<TasksScreen />);
    fireEvent.click(await screen.findByRole("button", { name: "Delete File paperwork" }));
    expect(service.DeleteTask).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Keep task" }));
    expect(screen.queryByText(/permanently/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Delete File paperwork" }));
    fireEvent.click(screen.getByRole("button", { name: "Delete task" }));
    await waitFor(() =>
      expect(service.DeleteTask).toHaveBeenCalledWith({ taskId: task.taskId, revision: 4 }),
    );
    expect(await screen.findByText(/No tasks yet/)).toBeVisible();
  });

  it("keeps a failed save editable and never announces an unavailable response as success", async () => {
    service.AddTask.mockResolvedValue({ status: "unavailable", tasks: [] });
    render(<TasksScreen />);
    await screen.findByRole("button", { name: "Edit File paperwork" });
    fireEvent.change(screen.getByRole("textbox", { name: "Task" }), {
      target: { value: "Draft a note" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Add task" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("could not be added");
    expect(screen.getByRole("textbox", { name: "Task" })).toHaveValue("Draft a note");
    expect(screen.getByRole("status")).not.toHaveTextContent("Added Draft a note");
  });

  it("refreshes after a service failure without presenting it as an empty list", async () => {
    service.ListTasks.mockRejectedValueOnce(new Error("synthetic unavailable"));
    render(<TasksScreen />);
    expect(await screen.findByText(/Your tasks could not be loaded/)).toBeVisible();
    expect(screen.queryByText(/No tasks yet/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("button", { name: "Edit File paperwork" })).toBeVisible();
  });
});

// The version choice is in the decision list directly above the task list, so
// the row points up to it rather than linking to another tab.
it("points conflicted tasks at their review and blocks edits or status changes", async () => {
  service.ListTasks.mockResolvedValue({ status: "ok", tasks: [{ ...task, needsReview: true }] });
  render(<TasksScreen />);
  expect(await screen.findByText("Choose a version above")).toBeVisible();
  expect(screen.getByRole("button", { name: "Edit File paperwork" })).toBeDisabled();
  expect(screen.getByRole("checkbox", { name: "Mark File paperwork done" })).toBeDisabled();
  expect(screen.getByRole("button", { name: "Delete File paperwork" })).toBeEnabled();
});

// Accepting or undoing a suggested time is a calendar change made elsewhere on
// the page, and the task row says when the task is scheduled.
it("shows an accepted time and follows it when a decision changes", async () => {
  // At noon: after midnight, half past nine is no longer tonight.
  vi.useFakeTimers({ toFake: ["Date"], now: new Date(2026, 6, 14, 12) });
  onTestFinished(() => void vi.useRealTimers());
  const start = new Date();
  start.setHours(21, 30, 0, 0);
  const end = new Date(start.getTime() + 20 * 60_000);
  service.ListTasks.mockResolvedValue({
    status: "ok",
    tasks: [
      {
        ...task,
        scheduledStartAt: start.toISOString(),
        scheduledEndAt: end.toISOString(),
        scheduledLabel: "Full label",
      },
    ],
  });
  render(<TasksScreen />);
  const scheduled = await screen.findByText(/^Tonight /);
  expect(scheduled).toHaveAttribute("title", "Full label");

  service.ListTasks.mockResolvedValue(list);
  window.dispatchEvent(new Event(calendarDataChangedEvent));
  await waitFor(() => expect(screen.queryByText(/^Tonight /)).toBeNull());
});
