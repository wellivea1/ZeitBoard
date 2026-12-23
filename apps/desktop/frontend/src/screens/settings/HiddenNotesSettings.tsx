import { noticeCatalog, showNotice, useHiddenNotices } from "../../state/notices";

// The one place closed notes come back from, and nothing until one is closed.
export function HiddenNotesSettings() {
  const hidden = useHiddenNotices();
  if (hidden.length === 0) return null;
  return (
    <section className="settings-section" aria-labelledby="hidden-notes-title">
      <div>
        <h2 id="hidden-notes-title">Hidden notes</h2>
      </div>
      <ul className="hidden-notes">
        {hidden.map((id) => (
          <li key={id}>
            <span>
              <strong>{noticeCatalog[id].title}</strong>
              <small>{noticeCatalog[id].where}</small>
            </span>
            <button className="button ghost" type="button" onClick={() => showNotice(id)}>
              Show again
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}
