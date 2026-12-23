import { Loading } from "../../components/Loading";
import { Fragment, useEffect, useState } from "react";
import {
  MAX_REACHING_CONTACTS,
  loadReachingHours,
  newReachingContact,
  reachingHoursUnavailable,
  saveReachingHours,
  timeZones,
  type ReachingContact,
  type ReachingHoursEnvelope,
} from "../../data/reachingHours";
import { sentence } from "../../utils/words";
import { ReachingContactEditor } from "./ReachingContactEditor";
import { SettingRow, SettingsGroup } from "./SettingRow";

// The hours belong to whoever the person needs to reach, not to them. Everything
// on this panel is worded that way, because the difference is the whole point:
// a drifting rhythm makes "when is the clinic open, and will I be awake" a
// different question every day. The list is edited as a whole and saved once,
// so Discard puts back exactly what Home is using.

export function ReachingHoursSettings() {
  const [envelope, setEnvelope] = useState<ReachingHoursEnvelope>(reachingHoursUnavailable);
  const [draft, setDraft] = useState<ReachingContact[]>([]);
  // Whose hours are open to change, each under their own row.
  const [editing, setEditing] = useState<ReadonlySet<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [zones] = useState(timeZones);
  // The form waits for the saved list: editing a placeholder that the first
  // read then replaces would lose the edit.
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    let current = true;
    void loadReachingHours().then((result) => {
      if (!current) return;
      setEnvelope(result);
      setDraft(result.state.contacts);
      setLoaded(true);
    });
    return () => {
      current = false;
    };
  }, []);

  const toggle = (id: string) =>
    setEditing((current) => {
      const next = new Set(current);
      if (!next.delete(id)) next.add(id);
      return next;
    });
  const edit = (change: (contacts: ReachingContact[]) => ReachingContact[]) => {
    setDraft(change);
    setMessage("");
  };
  const replace = (contact: ReachingContact) =>
    edit((contacts) => contacts.map((known) => (known.id === contact.id ? contact : known)));
  const moveUp = (index: number) =>
    edit((contacts) => {
      const moved = [...contacts];
      const [person] = moved.splice(index, 1);
      if (person) moved.splice(index - 1, 0, person);
      return moved;
    });
  const remove = (id: string) => edit((contacts) => contacts.filter((known) => known.id !== id));
  const add = () => {
    const person = newReachingContact(zones[0] ?? "UTC");
    edit((contacts) => [...contacts, person]);
    toggle(person.id);
  };

  const submit = async () => {
    setBusy(true);
    setError("");
    try {
      const saved = await saveReachingHours({ contacts: draft }, envelope.revision);
      setEnvelope(saved);
      setDraft(saved.state.contacts);
      setEditing(new Set());
      setMessage(
        saved.conflict
          ? "The list was changed elsewhere, so that version was kept and your edit was not applied."
          : "Saved.",
      );
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "The list could not be saved.");
    } finally {
      setBusy(false);
    }
  };

  const full = draft.length >= MAX_REACHING_CONTACTS;
  const stored = new Map(envelope.state.contacts.map((contact) => [contact.id, contact]));
  const changed = JSON.stringify(draft) !== JSON.stringify(envelope.state.contacts);
  // Their hours in words, which the desktop writes for what is saved.
  const about = (contact: ReachingContact) =>
    JSON.stringify(contact) === JSON.stringify(stored.get(contact.id))
      ? sentence(
          [envelope.phrases[contact.id], contact.off && "not shown on Home"]
            .filter(Boolean)
            .join(", "),
        )
      : "Not saved yet";

  return (
    <SettingsGroup title="Other people's hours">
      {!loaded ? (
        <Loading />
      ) : (
        <>
          {draft.length === 0 && <p className="plan-empty">Nobody yet</p>}
          {draft.map((contact, index) => {
            const name = contact.label.trim() || `Person ${index + 1}`;
            const open = editing.has(contact.id);
            return (
              <Fragment key={contact.id}>
                <SettingRow title={name} about={about(contact)}>
                  <span className="row-words">
                    <button
                      type="button"
                      data-quiet
                      aria-label={`Edit ${name}`}
                      aria-expanded={open}
                      onClick={() => toggle(contact.id)}
                    >
                      Edit
                    </button>
                    {index > 0 && (
                      <button
                        type="button"
                        data-quiet
                        aria-label={`Move ${name} up`}
                        onClick={() => moveUp(index)}
                      >
                        Move up
                      </button>
                    )}
                    <button
                      type="button"
                      data-quiet
                      aria-label={`Remove ${name}`}
                      onClick={() => remove(contact.id)}
                    >
                      Remove
                    </button>
                  </span>
                </SettingRow>
                {open && (
                  <ReachingContactEditor
                    contact={contact}
                    position={index + 1}
                    zones={zones}
                    onChange={replace}
                  />
                )}
              </Fragment>
            );
          })}
          <div className="setting-submit">
            {changed && (
              <>
                <button
                  className="button primary"
                  type="button"
                  disabled={busy}
                  onClick={() => void submit()}
                >
                  Save these hours
                </button>
                <button
                  className="button ghost"
                  type="button"
                  disabled={busy}
                  onClick={() => {
                    setDraft(envelope.state.contacts);
                    setEditing(new Set());
                    setMessage("");
                    setError("");
                  }}
                >
                  Discard changes
                </button>
              </>
            )}
            <button
              className={changed ? "button ghost" : "button secondary compact"}
              type="button"
              disabled={full}
              onClick={add}
            >
              Add someone
            </button>
            {full && (
              <small>
                Home has room for {MAX_REACHING_CONTACTS} people. Remove someone to add another.
              </small>
            )}
          </div>
          {message && (
            <p className="form-status" role="status">
              {message}
            </p>
          )}
          {(error || envelope.message) && (
            <p className="form-error" role="alert">
              {error || envelope.message}
            </p>
          )}
        </>
      )}
    </SettingsGroup>
  );
}
