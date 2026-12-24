import type {
  MedicationDefinition,
  MedicationEventInput,
  MedicationEventStatus,
  MedicationLog,
} from "../data/medications";
import { localZone, zoneWords } from "../utils/civilTime";
import { clockTime, relativeDay } from "../utils/relativeTime";
import { sentence } from "../utils/words";

// One tap per dose. Recording "taken now" used to mean choosing the medication
// from a list, checking a time and a zone already filled in, and pressing a
// button named after a radio choice. The form is still there for another time
// or a note; this is the everyday case. Every record can be corrected or erased
// from the history.

function localInputNow() {
  const now = new Date();
  return new Date(now.getTime() - now.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

function lastEventWording(event: MedicationLog | undefined, now: Date) {
  if (!event) return "";
  // The instant, read on this computer's clock: a dose recorded in another
  // zone is still "today at 12:41 AM" here, not its own zone's 4:41 AM.
  const at = new Date(event.doseAt);
  const status = event.status === "taken" ? "last taken" : "last skipped";
  if (Number.isNaN(at.getTime())) return `${status} ${event.civilTime}`;
  const day = relativeDay(at, now);
  // "yesterday", but "Monday" and "Tue, Jul 21" keep their capitals.
  const phrase = ["Today", "Tonight", "Yesterday"].includes(day) ? day.toLowerCase() : day;
  return `${status} ${phrase} at ${clockTime(at)}`;
}

/** "10:00 PM" from a schedule's "22:00". */
function civilClock(value: string) {
  const [hour, minute] = value.split(":").map(Number);
  if (hour === undefined || minute === undefined || !Number.isFinite(hour + minute)) return value;
  return clockTime(new Date(2000, 0, 1, hour, minute));
}

function usualWording(medication: MedicationDefinition) {
  const schedule = medication.schedule;
  if (!schedule) return "";
  if (schedule.kind === "as_needed") return "as needed";
  const times = schedule.civilTimes.map(civilClock);
  if (times.length === 0) return schedule.summary;
  const list =
    times.length === 1 ? times[0] : `${times.slice(0, -1).join(", ")} and ${times.at(-1)}`;
  const cycle =
    schedule.kind === "cycling" && schedule.daysOn && schedule.daysOff
      ? `, ${schedule.daysOn} days on and ${schedule.daysOff} off`
      : "";
  // The schedule keeps its own zone; say so when this computer is elsewhere.
  const zone =
    schedule.zoneId && schedule.zoneId !== localZone() ? ` ${zoneWords(schedule.zoneId)}` : "";
  return `usually ${list}${zone}${cycle}`;
}

/** "Tablet, 5 mg · usually 10:00 PM · last taken yesterday at 10:05 PM" */
function doseWording(medication: MedicationDefinition, last: MedicationLog | undefined) {
  return sentence(
    [
      medication.detailLabel.replace(/ · /g, ", "),
      usualWording(medication),
      lastEventWording(last, new Date()),
    ]
      .filter(Boolean)
      .join(" · "),
  );
}

export function MedicationQuickTaps({
  medications,
  available,
  busy,
  onLog,
}: {
  medications: MedicationDefinition[];
  available: boolean;
  busy: boolean;
  onLog: (input: MedicationEventInput) => Promise<void>;
}) {
  const active = medications.filter((medication) => medication.active);
  if (active.length === 0) {
    return (
      <p className="plan-empty">
        {available
          ? "No medications yet."
          : "Doses are recorded in the ZeitBoard app, not in a preview."}
      </p>
    );
  }
  const record = (medication: MedicationDefinition, status: MedicationEventStatus) =>
    void onLog({
      medicationId: medication.medicationId,
      doseLocal: localInputNow(),
      zoneId: localZone(),
      status,
      scheduled: false,
      note: "",
    }).catch(() => undefined);

  return (
    <ul className="medication-taps">
      {active.map((medication) => {
        const details = doseWording(medication, medication.lastDose);
        return (
          <li key={medication.medicationId}>
            <div>
              <strong>{medication.label}</strong>
              {details && <small>{details}</small>}
            </div>
            <div className="row-words">
              <button
                type="button"
                disabled={!available || busy}
                aria-label={`Record ${medication.label} taken now`}
                onClick={() => record(medication, "taken")}
              >
                Taken
              </button>
              <button
                type="button"
                data-quiet
                disabled={!available || busy}
                aria-label={`Record ${medication.label} skipped now`}
                onClick={() => record(medication, "skipped")}
              >
                Skipped
              </button>
            </div>
          </li>
        );
      })}
    </ul>
  );
}
