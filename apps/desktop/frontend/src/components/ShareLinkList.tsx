import { SharePreview } from "./SharePreview";
import { ConfirmDelete } from "./ConfirmDelete";
import { useState } from "react";
import { ShareLinkShown } from "./ShareLinkShown";
import type { ShareLinksData, ShareStatusLevel } from "../data/sharing";

// Revoking and deleting are deliberately not one click apart. Revocation stops
// the link working and keeps its access history readable; deletion removes the
// record that the link existed at all, and asks for the link's id back first.

export function ShareLinkList({
  data,
  busy,
  onRevoke,
  onErase,
  onUpdate,
}: {
  data: ShareLinksData;
  busy: boolean;
  onRevoke: (profileId: string) => void;
  onErase: (profileId: string, confirmation: string) => void;
  /** Changes what a link shows; absent where that cannot be done. */
  onUpdate?: (input: {
    profileId: string;
    wakingWindows: boolean;
    skippedDoses: boolean;
    reportedStatus: ShareStatusLevel;
  }) => void;
}) {
  const [changing, setChanging] = useState<string | null>(null);
  const [erasing, setErasing] = useState<string | null>(null);
  const [previewing, setPreviewing] = useState<string | null>(null);

  // The state header already says that nothing is shared, and why.
  if (data.status !== "ok" || data.links.length === 0) return null;

  return (
    <ul className="sharing-link-list">
      {data.links.map((link) => (
        <li key={link.profileId} data-state={link.state}>
          <div className="sharing-link-head">
            <strong>{link.label}</strong>
            <span className="sharing-link-state" data-state={link.state}>
              {link.stateLabel}
            </span>
          </div>
          <p className="sharing-link-grants">{link.grantSummary}</p>
          <p className="sharing-link-dates">
            {link.createdLabel}
            {link.expiresLabel ? ` · ${link.expiresLabel}` : ""}
          </p>

          {link.access.length > 0 && (
            <ul className="sharing-link-access">
              {link.access.map((entry) => (
                <li key={entry.event}>
                  {entry.label}: {entry.count}
                  {entry.lastLabel ? ` (${entry.lastLabel})` : ""}
                </li>
              ))}
            </ul>
          )}

          <div className="sharing-link-actions">
            <button
              className="button secondary compact"
              type="button"
              aria-expanded={previewing === link.profileId}
              aria-label={`${previewing === link.profileId ? "Hide" : "Preview"} what ${link.label} sees`}
              onClick={() => setPreviewing(previewing === link.profileId ? null : link.profileId)}
            >
              {previewing === link.profileId ? "Hide preview" : "Preview"}
            </button>
            {link.state === "active" && onUpdate && (
              <button
                className="button secondary compact"
                type="button"
                disabled={busy}
                aria-expanded={changing === link.profileId}
                aria-label={`Change what ${link.label} sees`}
                onClick={() => setChanging(changing === link.profileId ? null : link.profileId)}
              >
                Change what it shows
              </button>
            )}
            {link.state === "active" && (
              <button
                className="button secondary compact"
                type="button"
                disabled={busy}
                onClick={() => onRevoke(link.profileId)}
              >
                Revoke
              </button>
            )}
            <button
              className="button secondary compact danger-outline"
              type="button"
              disabled={busy}
              onClick={() => setErasing(erasing === link.profileId ? null : link.profileId)}
            >
              Delete record
            </button>
          </div>

          {changing === link.profileId && onUpdate && (
            <ShareLinkShown
              link={link}
              busy={busy}
              onSave={(shown) => {
                onUpdate({ profileId: link.profileId, ...shown });
                setChanging(null);
              }}
              onCancel={() => setChanging(null)}
            />
          )}

          {previewing === link.profileId && (
            <SharePreview profileId={link.profileId} label={link.label} />
          )}

          {erasing === link.profileId && (
            <ConfirmDelete
              question={`Delete the record of ${link.label}?`}
              action="Delete record"
              busy={busy}
              onConfirm={() => {
                onErase(link.profileId, link.profileId);
                setErasing(null);
              }}
              onCancel={() => setErasing(null)}
            >
              <p>
                This removes the record that the link existed, including its access history.
                Revoking is enough to stop it working.
              </p>
            </ConfirmDelete>
          )}
        </li>
      ))}
    </ul>
  );
}
