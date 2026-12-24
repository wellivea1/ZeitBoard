import { ConfirmDelete } from "./ConfirmDelete";
import { useState, type FormEvent } from "react";
import {
  rhythmMarkerDeleteConfirmation,
  rhythmMarkerKindLabels,
  type RhythmMarkerInput,
  type RhythmMarkerKind,
  type RhythmMarkersData,
} from "../data/rhythmMarkers";
import { RhythmMarkerGlyph } from "./RhythmMarkerGlyph";
import { localZone, zoneWords } from "../utils/civilTime";
import { markerRange } from "../utils/markerWording";

function localInputNow() {
  const now = new Date();
  return new Date(now.getTime() - now.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
}

const markerKinds = Object.keys(rhythmMarkerKindLabels) as RhythmMarkerKind[];

export function RhythmMarkersPanel({
  data,
  busy,
  exporting,
  error,
  announcement,
  onAdd,
  onDelete,
  onExport,
}: {
  data: RhythmMarkersData;
  busy: boolean;
  exporting: boolean;
  error: string;
  announcement: string;
  onAdd: (input: RhythmMarkerInput) => Promise<void>;
  onDelete: (markerId: string, confirmation: string) => Promise<void>;
  onExport: () => void;
}) {
  const available = data.status !== "unavailable";
  const [kind, setKind] = useState<RhythmMarkerKind>("travel");
  const [startLocal, setStartLocal] = useState(localInputNow);
  const [endLocal, setEndLocal] = useState("");
  const [zoneId, setZoneId] = useState(localZone);
  const [note, setNote] = useState("");
  const [eraseID, setEraseID] = useState("");

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!available || busy || !startLocal || !zoneId.trim()) return;
    void onAdd({
      kind,
      startLocal,
      endLocal,
      zoneId: zoneId.trim(),
      note: note.trim(),
    }).then(
      () => {
        setStartLocal(localInputNow());
        setEndLocal("");
        setNote("");
      },
      () => undefined,
    );
  };

  const erase = (markerId: string) => {
    if (busy) return;
    void onDelete(markerId, rhythmMarkerDeleteConfirmation).then(
      () => setEraseID(""),
      () => undefined,
    );
  };

  return (
    <section className="rhythm-marker-workspace" aria-label="Disruptions">
      <details className="rhythm-marker-add fold">
        <summary>Note a disruption</summary>
        <form className="sleep-entry-fields" onSubmit={submit}>
          <label>
            What it was
            <select
              value={kind}
              disabled={!available || busy}
              onChange={(event) => setKind(event.target.value as RhythmMarkerKind)}
            >
              {markerKinds.map((markerKind) => (
                <option value={markerKind} key={markerKind}>
                  {rhythmMarkerKindLabels[markerKind]}
                </option>
              ))}
            </select>
          </label>
          <label>
            Started
            <input
              type="datetime-local"
              value={startLocal}
              disabled={!available || busy}
              onChange={(event) => setStartLocal(event.target.value)}
            />
          </label>
          <label>
            Ended (optional)
            <input
              type="datetime-local"
              value={endLocal}
              disabled={!available || busy}
              onChange={(event) => setEndLocal(event.target.value)}
            />
          </label>
          <label>
            Time zone
            <input
              value={zoneId}
              disabled={!available || busy}
              spellCheck="false"
              onChange={(event) => setZoneId(event.target.value)}
            />
          </label>
          <label className="rhythm-marker-note">
            Private note (optional)
            <input
              value={note}
              maxLength={500}
              disabled={!available || busy}
              onChange={(event) => setNote(event.target.value)}
            />
          </label>
          <p className="sleep-entry-hint">The forecast does not use these.</p>
          <div className="sleep-entry-submit">
            <button className="button primary" type="submit" disabled={!available || busy}>
              {busy ? "Saving…" : "Add"}
            </button>
          </div>
        </form>
      </details>
      <p className="form-error" role="alert">
        {error}
      </p>

      <div className="plan-section-head">
        <h2>Noted so far</h2>
        <span className="plan-section-tools">
          <button
            className="text-link"
            type="button"
            disabled={!available || exporting || data.markers.length === 0}
            onClick={onExport}
          >
            {exporting ? "Exporting…" : "Export, with your notes"}
          </button>
        </span>
      </div>
      {data.markers.length === 0 && (
        <p className="plan-empty">{available ? "Nothing noted yet." : data.message}</p>
      )}
      <ul className="rhythm-marker-list" aria-label="Recorded disruptions">
        {data.markers.map((marker) => (
          <li key={marker.markerId}>
            <strong>
              <RhythmMarkerGlyph kind={marker.kind} label={marker.kindLabel} />
              {marker.kindLabel}
            </strong>
            <span title={marker.rangeLabel}>
              {markerRange(marker)}
              {marker.zoneId !== localZone() && `, ${zoneWords(marker.zoneId)}`}
            </span>
            <em>{marker.note}</em>
            <span className="row-words">
              <button
                type="button"
                data-quiet
                disabled={busy}
                aria-expanded={eraseID === marker.markerId}
                aria-label={`Delete ${marker.kindLabel}, ${marker.rangeLabel}`}
                onClick={() => setEraseID(eraseID === marker.markerId ? "" : marker.markerId)}
              >
                Delete
              </button>
            </span>
            {eraseID === marker.markerId && (
              <ConfirmDelete
                question="Delete this for good?"
                action="Delete"
                busy={busy}
                onConfirm={() => erase(marker.markerId)}
                onCancel={() => setEraseID("")}
              >
                <p>Its note is deleted with it. This cannot be undone.</p>
              </ConfirmDelete>
            )}
          </li>
        ))}
      </ul>
      <p className="sr-only" aria-live="polite">
        {announcement}
      </p>
    </section>
  );
}
