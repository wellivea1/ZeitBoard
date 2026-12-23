import { noticeCatalog, showNotice, useHiddenNotices } from "../../state/notices";
import { SettingRow, SettingsGroup } from "./SettingRow";

// The one place closed notes come back from, and nothing until one is closed.
export function HiddenNotesSettings() {
  const hidden = useHiddenNotices();
  if (hidden.length === 0) return null;
  return (
    <SettingsGroup title="Hidden notes">
      {hidden.map((id) => (
        <SettingRow title={noticeCatalog[id].title} about={noticeCatalog[id].where} key={id}>
          <span className="row-words">
            <button type="button" data-quiet onClick={() => showNotice(id)}>
              Show again
            </button>
          </span>
        </SettingRow>
      ))}
    </SettingsGroup>
  );
}
