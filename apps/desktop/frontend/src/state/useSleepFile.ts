import { useCallback, useEffect, useRef, useState } from "react";
import {
  bringInSleepFile,
  chooseSleepFile,
  forgetSleepFile,
  onSleepFileDropped,
  readSleepFile,
  type SleepFile,
  type SleepFileChoices,
  type SleepImport,
  type SleepPlace,
} from "../data/sleepFiles";
import { notifySleepDataChanged } from "../data/sleepDataEvents";

const asRead = (file: SleepFile): SleepFileChoices => ({
  zone: file.zone,
  places: [],
  start: file.table?.start ?? "",
  end: file.table?.end ?? "",
  dates: file.table?.order ?? "",
  day: file.table?.day ?? "",
});

const words = (reason: unknown, otherwise: string) =>
  reason instanceof Error ? reason.message : otherwise;

const complete = (place: SleepPlace) =>
  Boolean(place.zone && place.from && place.through && place.from <= place.through);

export interface SleepFileState {
  /** What the file holds, once one was chosen or dropped. */
  file: SleepFile | undefined;
  choices: SleepFileChoices | undefined;
  busy: boolean;
  error: string;
  choose: () => void;
  /** Reads the file another way; what is not complete yet waits. */
  change: (change: Partial<SleepFileChoices>) => void;
  bringIn: () => void;
  /** Lets go of the file. */
  leave: () => void;
}

/** One file of nights: chosen or dropped, looked at, and brought in. */
export function useSleepFile(onBroughtIn: (brought: SleepImport) => void): SleepFileState {
  const [file, setFile] = useState<SleepFile>();
  const [choices, setChoices] = useState<SleepFileChoices>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // Only the last answer counts, when choices follow each other quickly.
  const turn = useRef(0);

  const show = useCallback((found: SleepFile | undefined, problem = "") => {
    turn.current += 1;
    setBusy(false);
    setError(problem);
    setFile(found);
    setChoices(found && asRead(found));
  }, []);

  useEffect(() => onSleepFileDropped(show), [show]);

  const choose = () => {
    setBusy(true);
    setError("");
    void chooseSleepFile().then(
      (found) => (found ? show(found) : setBusy(false)),
      (reason: unknown) => {
        setBusy(false);
        setError(words(reason, "That file could not be read."));
      },
    );
  };

  const settled = (wanted: SleepFileChoices) => ({
    ...wanted,
    places: wanted.places.filter(complete),
  });

  const change = (part: Partial<SleepFileChoices>) => {
    if (!file || !choices) return;
    const wanted = { ...choices, ...part };
    setChoices(wanted);
    const asked = ++turn.current;
    void readSleepFile(file.token, settled(wanted)).then(
      (found) => {
        if (asked !== turn.current) return;
        setError("");
        setFile(found);
        // One choice can rule out another: the start's column cannot be the end's.
        if (found.table) setChoices({ ...asRead(found), zone: wanted.zone, places: wanted.places });
      },
      (reason: unknown) => {
        if (asked === turn.current) setError(words(reason, "That file could not be read."));
      },
    );
  };

  const bringIn = () => {
    if (!file || !choices) return;
    if (choices.places.some((place) => !complete(place))) {
      setError("Choose the first and the last day you were there, or remove the row.");
      return;
    }
    setBusy(true);
    setError("");
    void bringInSleepFile(file.token, choices).then(
      (brought) => {
        show(undefined);
        notifySleepDataChanged();
        onBroughtIn(brought);
      },
      (reason: unknown) => {
        setBusy(false);
        setError(words(reason, "The nights could not be brought in. Try again."));
      },
    );
  };

  const leave = () => {
    show(undefined);
    void forgetSleepFile().catch(() => undefined);
  };

  return { file, choices, busy, error, choose, change, bringIn, leave };
}
