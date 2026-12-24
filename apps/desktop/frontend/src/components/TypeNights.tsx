import { useId, useState } from "react";
import { addCivilDays } from "../data/calendar";
import { notifySleepDataChanged } from "../data/sleepDataEvents";
import { keepTypedNights, type TypedNight, type TypedNights } from "../data/sleepFiles";
import { localZone } from "../utils/civilTime";
import { ZoneSelect } from "./ZoneSelect";

// Nights copied from paper: a line each, and the next line is there as soon as
// one is full, already on the next day.

const blank = (date = ""): TypedNight => ({ date, asleep: "", awake: "" });
const full = (night: TypedNight) => Boolean(night.date && night.asleep && night.awake);
const started = (night: TypedNight) => Boolean(night.asleep || night.awake);
const minutes = (time: string) => Number(time.slice(0, 2)) * 60 + Number(time.slice(3, 5));

function lengthWords(night: TypedNight) {
  if (!full(night)) return "";
  const length = (minutes(night.awake) - minutes(night.asleep) + 1440) % 1440 || 1440;
  const hours = Math.floor(length / 60);
  return [hours > 0 ? `${hours} hr` : "", length % 60 > 0 ? `${length % 60} min` : ""]
    .filter(Boolean)
    .join(" ");
}

const nightsWord = (count: number) => (count === 1 ? "night" : "nights");

function keptWords({ kept, here }: TypedNights) {
  const hereWords = `${here} ${here === 1 ? "was" : "were"} here already.`;
  if (kept === 0) return `Nothing new: ${hereWords}`;
  return `${kept} ${nightsWord(kept)} kept.${here > 0 ? ` ${hereWords}` : ""}`;
}

export function TypeNights({
  onKept,
  onClose,
}: {
  onKept: (words: string) => void;
  onClose: () => void;
}) {
  const id = useId();
  const [zone, setZone] = useState(localZone);
  const [nights, setNights] = useState<TypedNight[]>([blank()]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const ready = nights.filter(full);
  const unfinished = nights.some((night) => started(night) && !full(night));

  const change = (index: number, part: Partial<TypedNight>) =>
    setNights((current) => {
      const next = current.map((night, at) => (at === index ? { ...night, ...part } : night));
      const last = next[next.length - 1];
      return last && full(last) ? [...next, blank(addCivilDays(last.date, 1))] : next;
    });

  const keep = () => {
    if (unfinished) {
      setError("One line is not finished. Fill it in, or empty it.");
      return;
    }
    setBusy(true);
    setError("");
    void keepTypedNights(zone, ready).then(
      (result) => {
        notifySleepDataChanged();
        onKept(keptWords(result));
      },
      (reason: unknown) => {
        setBusy(false);
        setError(
          reason instanceof Error ? reason.message : "The nights could not be kept. Try again.",
        );
      },
    );
  };

  return (
    <form
      className="type-nights"
      aria-label="Nights from paper"
      onSubmit={(event) => {
        event.preventDefault();
        if (ready.length > 0 && !busy) keep();
      }}
    >
      <div className="file-choice">
        <label htmlFor={`${id}-zone`}>Time zone</label>
        <ZoneSelect id={`${id}-zone`} value={zone} disabled={busy} onChange={setZone} />
      </div>
      <table>
        <thead>
          <tr>
            <th scope="col">Day you fell asleep</th>
            <th scope="col">Fell asleep</th>
            <th scope="col">Woke up</th>
            <th scope="col">
              <span className="sr-only">Length</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {nights.map((night, index) => (
            <tr key={index}>
              <td>
                <input
                  type="date"
                  aria-label={`Day you fell asleep, line ${index + 1}`}
                  value={night.date}
                  disabled={busy}
                  onChange={(event) => change(index, { date: event.target.value })}
                />
              </td>
              <td>
                <input
                  type="time"
                  aria-label={`Fell asleep, line ${index + 1}`}
                  value={night.asleep}
                  disabled={busy}
                  onChange={(event) => change(index, { asleep: event.target.value })}
                />
              </td>
              <td>
                <input
                  type="time"
                  aria-label={`Woke up, line ${index + 1}`}
                  value={night.awake}
                  disabled={busy}
                  onChange={(event) => change(index, { awake: event.target.value })}
                />
              </td>
              <td>{lengthWords(night)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <div className="file-found-end">
        <button className="button primary" type="submit" disabled={busy || ready.length === 0}>
          {busy
            ? "Keeping them…"
            : ready.length === 0
              ? "Keep these nights"
              : `Keep ${ready.length} ${nightsWord(ready.length)}`}
        </button>
        <span className="row-words">
          <button type="button" data-quiet disabled={busy} onClick={onClose}>
            Cancel
          </button>
        </span>
      </div>
    </form>
  );
}
