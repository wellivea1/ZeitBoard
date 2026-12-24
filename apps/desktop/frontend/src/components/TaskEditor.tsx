import { useState, type FormEvent } from "react";
import { loadReachingHours, sameHours, type OpenHours } from "../data/reachingHours";
import type { Task, TaskInput } from "../data/tasks";
import { useLoaded } from "../state/useLoaded";
import { localZone } from "../utils/civilTime";

function civilInput(instant?: string): string {
  if (!instant) return "";
  const date = new Date(instant);
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

// Where a task needs someone else to be there, it can only be done in their
// hours. They are chosen from the people and places already set up, and the
// task keeps a copy, so it still says when once the list changes.
interface HoursChoice {
  id: string;
  name: string;
  words: string;
  hours: OpenHours;
}

function useHoursChoices(task: Task | null): HoursChoice[] {
  const { data } = useLoaded(loadReachingHours);
  const choices = (data?.state.contacts ?? []).flatMap((contact): HoursChoice[] => {
    const words = data?.phrases[contact.id];
    return words
      ? [
          {
            id: contact.id,
            name: contact.label,
            words,
            hours: { zoneId: contact.zoneId, hours: contact.hours },
          },
        ]
      : [];
  });
  const kept = task?.openHours;
  if (kept && !choices.some((choice) => sameHours(choice.hours, kept))) {
    choices.push({
      id: "kept",
      name: "The hours it has now",
      words: task.openHoursLabel ?? "",
      hours: kept,
    });
  }
  return choices;
}

interface Limits {
  start: string;
  finish: string;
  afterWake: number;
}

function limitsOf(task: Task | null): Limits {
  return {
    start: civilInput(task?.earliestStartAt),
    finish: civilInput(task?.latestFinishAt),
    afterWake: task?.preferredAfterWakeMinutes ?? 0,
  };
}

/** The limits to save. An unchanged instant is kept exactly, even in a repeated DST hour. */
function limitsInput({ start, finish, afterWake }: Limits, task: Task | null) {
  const before = limitsOf(task);
  return {
    ...(start && start === before.start
      ? { earliestStartAt: task?.earliestStartAt }
      : { earliestStartLocal: start }),
    ...(finish && finish === before.finish
      ? { latestFinishAt: task?.latestFinishAt }
      : { latestFinishLocal: finish }),
    preferredAfterWakeMinutes: afterWake,
  };
}

function TaskLimits({
  limits,
  disabled,
  onChange,
}: {
  limits: Limits;
  disabled: boolean;
  onChange: (limits: Limits) => void;
}) {
  return (
    <div className="task-limits">
      <label>
        Not before
        <input
          type="datetime-local"
          value={limits.start}
          disabled={disabled}
          onChange={(event) => onChange({ ...limits, start: event.target.value })}
        />
      </label>
      <label>
        Finish by
        <input
          type="datetime-local"
          value={limits.finish}
          min={limits.start || undefined}
          disabled={disabled}
          onChange={(event) => onChange({ ...limits, finish: event.target.value })}
        />
      </label>
      <label>
        Minutes after waking
        <input
          type="number"
          min={0}
          max={1440}
          step={1}
          value={limits.afterWake}
          disabled={disabled}
          onChange={(event) => onChange({ ...limits, afterWake: Number(event.target.value) })}
        />
      </label>
    </div>
  );
}

export function TaskEditor({
  task,
  busy,
  error,
  onSave,
  onCancel,
}: {
  task: Task | null;
  busy: boolean;
  error: string;
  onSave: (input: TaskInput) => void;
  onCancel: () => void;
}) {
  const [title, setTitle] = useState(task?.title ?? "");
  const [duration, setDuration] = useState(task?.durationMinutes ?? 45);
  const [limits, setLimits] = useState(() => limitsOf(task));
  const [openHours, setOpenHours] = useState(task?.openHours);
  const [limitsOpen, setLimitsOpen] = useState(Boolean(task));
  const choices = useHoursChoices(task);
  const chosen = openHours && choices.find((choice) => sameHours(choice.hours, openHours));
  const submit = (event: FormEvent) => {
    event.preventDefault();
    onSave({
      ...(task ? { taskId: task.taskId, revision: task.revision } : {}),
      title: title.trim(),
      durationMinutes: duration,
      zoneId: localZone(),
      ...limitsInput(limits, task),
      minimumConfidence: task?.minimumConfidence ?? "",
      ...(openHours ? { openHours } : {}),
    });
  };

  const limited = Boolean(limits.start || limits.finish || limits.afterWake > 0);
  return (
    <section className="task-editor" aria-labelledby="task-editor-title">
      <h2 id="task-editor-title" className={task ? undefined : "sr-only"}>
        {task ? "Edit task" : "Add a task"}
      </h2>
      <form onSubmit={submit}>
        <div className="task-line">
          <input
            name="title"
            aria-label="Task"
            placeholder="Add a task"
            autoFocus={Boolean(task)}
            value={title}
            maxLength={120}
            required
            disabled={busy}
            onChange={(event) => setTitle(event.target.value)}
          />
          <span className="task-minutes">
            <input
              type="number"
              aria-label="Minutes"
              min={5}
              max={720}
              step={1}
              value={duration}
              required
              disabled={busy}
              onChange={(event) => setDuration(Number(event.target.value))}
            />
            <span aria-hidden="true">min</span>
          </span>
          <select
            aria-label="Can be done"
            value={chosen?.id ?? ""}
            disabled={busy}
            onChange={(event) =>
              setOpenHours(choices.find((choice) => choice.id === event.target.value)?.hours)
            }
          >
            <option value="">Any time I am awake</option>
            {choices.map((choice) => (
              <option key={choice.id} value={choice.id}>
                {choice.id === "kept" ? choice.name : `During: ${choice.name}`}
              </option>
            ))}
          </select>
          <button
            type="button"
            aria-label={limited ? "Dates and limits, set" : "Dates and limits"}
            aria-expanded={limitsOpen}
            onClick={() => setLimitsOpen(!limitsOpen)}
          >
            {limited ? "Dates set" : "Dates"}
          </button>
          <button
            type="submit"
            aria-label={task ? "Save changes" : "Add task"}
            disabled={busy || !title.trim()}
          >
            {busy ? "Saving…" : task ? "Save" : "Add"}
          </button>
        </div>
        {chosen && (
          <p className="task-hours-words">
            {chosen.words}. <a href="#/settings/reaching">Change or add hours</a>
          </p>
        )}
        {limitsOpen && <TaskLimits limits={limits} disabled={busy} onChange={setLimits} />}
        {error && (
          <p className="task-feedback" role="alert">
            {error}
          </p>
        )}
        {task && (
          <button className="text-link" type="button" disabled={busy} onClick={onCancel}>
            Cancel
          </button>
        )}
      </form>
    </section>
  );
}
