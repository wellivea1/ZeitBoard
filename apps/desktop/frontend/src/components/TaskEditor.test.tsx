import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Task } from "../data/tasks";
import { PlanningPaceControl } from "./PlanningPaceControl";
import { TaskEditor } from "./TaskEditor";

const weekday = (day: number) => ({ day, startLocal: "09:00", endLocal: "17:00" });
const pharmacy = { zoneId: "America/New_York", hours: [1, 2, 3, 4, 5].map(weekday) };

function serve(methods: Record<string, unknown>) {
  (globalThis as { go?: unknown }).go = { main: { App: methods } };
}

const reaching = async () => ({
  state: { contacts: [{ id: "contact-1", label: "The pharmacy", off: false, ...pharmacy }] },
  phrases: { "contact-1": "Monday to Friday, 9:00 AM to 5:00 PM" },
  revision: 1,
  conflict: false,
});

const task: Task = {
  needsReview: false,
  updatedAt: "2026-12-22T12:00:00Z",
  taskId: "task_1",
  revision: 1,
  title: "Call the clinic",
  durationMinutes: 20,
  durationLabel: "20 minutes",
  status: "open",
  createdLabel: "Added Dec 22",
  preferredAfterWakeMinutes: 0,
  minimumConfidence: "",
  editable: true,
};

afterEach(() => {
  delete (globalThis as { go?: unknown }).go;
});

describe("when a task can be done", () => {
  it("offers the hours of the people already set up, and says them", async () => {
    serve({ GetReachingHours: reaching });
    const onSave = vi.fn();
    render(<TaskEditor task={null} busy={false} error="" onSave={onSave} onCancel={vi.fn()} />);
    fireEvent.change(screen.getByLabelText("Task"), { target: { value: "Refill the order" } });
    const hours = screen.getByLabelText("Can be done");
    expect(hours).toHaveValue("");
    fireEvent.change(
      await screen.findByRole("option", { name: "During: The pharmacy" }).then(() => hours),
      {
        target: { value: "contact-1" },
      },
    );
    expect(screen.getByText(/Monday to Friday, 9:00 AM to 5:00 PM/)).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Add task" }));
    expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ openHours: pharmacy }));

    // Taken off again, the task can be done at any hour.
    fireEvent.change(hours, { target: { value: "" } });
    fireEvent.click(screen.getByRole("button", { name: "Add task" }));
    expect(onSave.mock.lastCall?.[0]).not.toHaveProperty("openHours");
  });

  it("keeps the hours a task has when the person is no longer on the list", async () => {
    serve({ GetReachingHours: reaching });
    const onSave = vi.fn();
    const openHours = { zoneId: "America/New_York", hours: [weekday(2)] };
    render(
      <TaskEditor
        task={{ ...task, openHours, openHoursLabel: "Tuesday, 9:00 AM to 5:00 PM" }}
        busy={false}
        error=""
        onSave={onSave}
        onCancel={vi.fn()}
      />,
    );
    await screen.findByRole("option", { name: "During: The pharmacy" });
    expect(screen.getByLabelText("Can be done")).toHaveValue("kept");
    expect(screen.getByText(/Tuesday, 9:00 AM to 5:00 PM/)).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));
    expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ openHours }));
  });
});

describe("the planner's pace", () => {
  it("says what each pace means and keeps the one chosen", async () => {
    const SavePlanningPace = vi.fn(async (input: { pace: string }) => ({
      pace: input.pace,
      revision: 4,
    }));
    serve({ GetPlanningPace: async () => ({ pace: "steady", revision: 3 }), SavePlanningPace });
    render(<PlanningPaceControl />);
    const pace = await screen.findByLabelText("Pace");
    expect(screen.getByRole("option", { selected: true })).toHaveTextContent(
      "Steady: up to 6 hours a day, 15 minutes apart",
    );
    fireEvent.change(pace, { target: { value: "gentle" } });
    await waitFor(() => expect(pace).toHaveValue("gentle"));
    expect(SavePlanningPace).toHaveBeenCalledWith({ pace: "gentle", baseRevision: 3 });
    expect(screen.getByRole("option", { selected: true })).toHaveTextContent(/half an hour apart/);
  });

  it("is not shown where there is no planner", async () => {
    serve({ GetPlanningPace: async () => ({ pace: "frantic", revision: 1 }) });
    const { container } = render(<PlanningPaceControl />);
    await waitFor(() => expect(container).toBeEmptyDOMElement());
  });
});
