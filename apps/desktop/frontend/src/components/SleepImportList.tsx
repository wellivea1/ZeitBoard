import { useState } from "react";
import { loadSleepImports, undoSleepImport, type SleepImport } from "../data/sleepFiles";
import { notifySleepDataChanged, sleepDataChangedEvent } from "../data/sleepDataEvents";
import { useLoaded } from "../state/useLoaded";

const number = new Intl.NumberFormat("en-US");
const nights = (count: number) => `${number.format(count)} ${count === 1 ? "night" : "nights"}`;

function ImportRow({ one, onUndone }: { one: SleepImport; onUndone: () => void }) {
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const undo = () => {
    setBusy(true);
    setError("");
    void undoSleepImport(one.id).then(onUndone, (reason: unknown) => {
      setBusy(false);
      setError(reason instanceof Error ? reason.message : "That did not finish. Try again.");
    });
  };
  return (
    <li>
      <strong>{one.fileName}</strong>
      <small>
        {nights(one.sleeps)}, brought in on {one.atLabel}
      </small>
      <span className="row-words">
        <button
          type="button"
          data-quiet
          aria-expanded={asking}
          disabled={busy}
          onClick={() => setAsking(!asking)}
        >
          Undo
        </button>
      </span>
      {asking && (
        <div className="night-source-ask" role="group" aria-label={`Undo ${one.fileName}`}>
          <span>
            {nights(one.sleeps)} from this file {one.sleeps === 1 ? "is" : "are"} deleted, with any
            changes you made to them. The file itself is not touched.
          </span>
          <button className="button primary compact" type="button" disabled={busy} onClick={undo}>
            {busy ? "Deleting…" : "Delete them"}
          </button>
          <button
            className="button ghost compact"
            type="button"
            disabled={busy}
            onClick={() => setAsking(false)}
          >
            Keep them
          </button>
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
        </div>
      )}
    </li>
  );
}

/** The files brought in on this computer, each of which can be taken back. */
export function SleepImportList({ title }: { title: string }) {
  const { data, reload } = useLoaded(loadSleepImports, {
    events: [sleepDataChangedEvent],
    fallback: () => [],
  });
  if (!data || data.length === 0) return null;
  return (
    <ul className="night-sources" aria-label={title}>
      {data.map((one) => (
        <ImportRow
          key={one.id}
          one={one}
          onUndone={() => {
            reload();
            notifySleepDataChanged();
          }}
        />
      ))}
    </ul>
  );
}
