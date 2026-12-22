import { ConfirmDelete } from "./ConfirmDelete";
import { useState, type FormEvent } from "react";
import { Notice } from "./Notice";
import {
  rhythmMarkerDeleteConfirmation,
  rhythmMarkerKindLabels,
  type RhythmMarkerInput,
  type RhythmMarkerKind,
  type RhythmMarkersData,
} from "../data/rhythmMarkers";
import { RhythmMarkerGlyph } from "./RhythmMarkerGlyph";
import { localZone, zoneWords } from "../utils/civilTime";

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
    <section className="rhythm-marker-workspace" aria-labelledby="rhythm-marker-title">
      <header className="rhythm-marker-heading">
        <div>
          <h2 id="rhythm-marker-title">Disruptions</h2>
          {/* The note below says what markers do and the list says when there
              are none; the heading only counts them, or says why it cannot. */}
          {data.markers.length > 0 ? (
            <p>{data.markers.length} noted</p>
          ) : (
            data.status === "unavailable" && <p>{data.message}</p>
          )}
        </div>
        <div className="rhythm-marker-export">
          <button
            className="button ghost compact"
            type="button"
            disabled={!available || exporting || data.markers.length === 0}
            onClick={onExport}
          >
            {exporting ? "Exporting…" : "Export disruptions"}
          </button>
          <small>The file includes your notes.</small>
        </div>
      </header>

      <Notice id="markers.boundary">
        They are notes for you, and for a report if you make one. They do not change the forecast,
        and do not show what caused what. To correct one, delete it and add it again.
      </Notice>

      <div className="rhythm-marker-layout">
        <div className="rhythm-marker-ledger" aria-label="Recorded disruptions">
          {data.markers.length === 0 ? (
            <div className="rhythm-marker-empty">
              <strong>{available ? "Nothing noted yet" : "Preview"}</strong>
              <span>
                {available
                  ? "Note one when travel, illness, broken sleep or having to be up explains an unusual day."
                  : "A preview keeps none."}
              </span>
            </div>
          ) : (
            data.markers.map((marker) => (
              <article className="rhythm-marker-row" key={marker.markerId}>
                <div className="rhythm-marker-kind">
                  <RhythmMarkerGlyph kind={marker.kind} label={marker.kindLabel} />
                  <span>
                    <strong>{marker.kindLabel}</strong>
                    <small>Noted by you</small>
                  </span>
                </div>
                <div className="rhythm-marker-range">
                  <time dateTime={marker.startAt}>{marker.rangeLabel}</time>
                  <small>{zoneWords(marker.zoneId)}</small>
                </div>
                <p>{marker.note || "No note"}</p>
                <button
                  className="rhythm-marker-erase-link"
                  type="button"
                  disabled={busy}
                  aria-expanded={eraseID === marker.markerId}
                  aria-label={`Delete ${marker.kindLabel}, ${marker.rangeLabel}`}
                  onClick={() => setEraseID(marker.markerId)}
                >
                  Delete
                </button>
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
              </article>
            ))
          )}
        </div>
        <details className="rhythm-marker-add fold">
          <summary>Note a disruption</summary>
          <form className="rhythm-marker-entry" onSubmit={submit}>
            <label>
              <span>What it was</span>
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
              <span>Started</span>
              <input
                type="datetime-local"
                value={startLocal}
                disabled={!available || busy}
                onChange={(event) => setStartLocal(event.target.value)}
              />
            </label>
            <label>
              <span>Ended (optional)</span>
              <input
                type="datetime-local"
                value={endLocal}
                disabled={!available || busy}
                onChange={(event) => setEndLocal(event.target.value)}
              />
            </label>
            <label>
              <span>Time zone</span>
              <input
                value={zoneId}
                disabled={!available || busy}
                spellCheck="false"
                onChange={(event) => setZoneId(event.target.value)}
              />
            </label>
            <label className="rhythm-marker-note-field">
              <span>Private note (optional)</span>
              <textarea
                aria-label="Private note (optional)"
                value={note}
                maxLength={500}
                disabled={!available || busy}
                onChange={(event) => setNote(event.target.value)}
              />
              <small>{note.length}/500. Never shown on a share link.</small>
            </label>
            <button className="button primary" type="submit" disabled={!available || busy}>
              {busy ? "Saving…" : "Add"}
            </button>
          </form>
        </details>
      </div>

      <p className="form-error" role="alert">
        {error}
      </p>
      <p className="sr-only" aria-live="polite">
        {announcement}
      </p>
    </section>
  );
}
