import { useState, type FormEvent } from "react";
import { loadReachingHours, sameHours, type OpenHours } from "../data/reachingHours";
import type { Task, TaskInput } from "../data/tasks";
import { useLoaded } from "../state/useLoaded";
import { localZone, zoneWords } from "../utils/civilTime";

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
  const [start, setStart] = useState(civilInput(task?.earliestStartAt));
  const [finish, setFinish] = useState(civilInput(task?.latestFinishAt));
  const [afterWake, setAfterWake] = useState(task?.preferredAfterWakeMinutes ?? 0);
  const [openHours, setOpenHours] = useState(task?.openHours);
  const choices = useHoursChoices(task);
  const chosen = openHours && choices.find((choice) => sameHours(choice.hours, openHours));
  const zone = localZone();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    onSave({
      ...(task ? { taskId: task.taskId, revision: task.revision } : {}),
      title: title.trim(),
      durationMinutes: duration,
      zoneId: zone,
      // Preserve an unchanged instant exactly, even in a repeated DST hour.
      ...(start && start === civilInput(task?.earliestStartAt)
        ? { earliestStartAt: task?.earliestStartAt }
        : { earliestStartLocal: start }),
      ...(finish && finish === civilInput(task?.latestFinishAt)
        ? { latestFinishAt: task?.latestFinishAt }
        : { latestFinishLocal: finish }),
      preferredAfterWakeMinutes: afterWake,
      minimumConfidence: task?.minimumConfidence ?? "",
      ...(openHours ? { openHours } : {}),
    });
  };

  return (
    <section className="task-editor" aria-labelledby="task-editor-title">
      <h2 id="task-editor-title">{task ? "Edit task" : "Add a task"}</h2>
      <form onSubmit={submit} className="sleep-entry-fields sheet">
        <label>
          Task
          <input
            name="title"
            autoFocus={Boolean(task)}
            value={title}
            maxLength={120}
            required
            disabled={busy}
            onChange={(event) => setTitle(event.target.value)}
          />
        </label>
        <label>
          Minutes
          <input
            type="number"
            min={5}
            max={720}
            step={1}
            value={duration}
            required
            disabled={busy}
            onChange={(event) => setDuration(Number(event.target.value))}
          />
        </label>
        <label className="task-hours">
          Can be done
          <select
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
        </label>
        {chosen && (
          <p className="sleep-entry-hint task-hours-words">
            {chosen.words}. <a href="#/settings/reaching">Change or add hours</a>
          </p>
        )}
        <details className="task-timing fold" open={task ? true : undefined}>
          <summary>Dates and limits (optional)</summary>
          <p>In {zoneWords(zone)}. Leave these blank to let ZeitBoard choose.</p>
          <div className="sleep-entry-fields">
            <label>
              Not before
              <input
                type="datetime-local"
                value={start}
                disabled={busy}
                onChange={(event) => setStart(event.target.value)}
              />
            </label>
            <label>
              Finish by
              <input
                type="datetime-local"
                value={finish}
                min={start || undefined}
                disabled={busy}
                onChange={(event) => setFinish(event.target.value)}
              />
            </label>
            <label>
              Minutes after waking
              <input
                type="number"
                min={0}
                max={1440}
                step={1}
                value={afterWake}
                disabled={busy}
                onChange={(event) => setAfterWake(Number(event.target.value))}
              />
            </label>
          </div>
        </details>
        {error && (
          <p className="task-feedback" role="alert">
            {error}
          </p>
        )}
        <div className="page-actions task-editor-actions">
          <button className="button primary" type="submit" disabled={busy || !title.trim()}>
            {busy ? "Saving…" : task ? "Save changes" : "Add task"}
          </button>
          {task && (
            <button className="button secondary" type="button" disabled={busy} onClick={onCancel}>
              Cancel edit
            </button>
          )}
        </div>
      </form>
    </section>
  );
}
