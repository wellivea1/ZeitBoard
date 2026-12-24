import { useId, type ReactNode } from "react";

// A setting is a row: what it is, one line about it, and its control at the
// end. What a control records, sends or deletes is that one line, so it is read
// before the control is.

/** Settings of one kind, under their name. */
export function SettingsGroup({ title, children }: { title: string; children: ReactNode }) {
  const id = useId();
  return (
    <section className="settings-group" aria-labelledby={id}>
      <h2 id={id}>{title}</h2>
      {children}
    </section>
  );
}

interface FieldProps {
  id: string;
  "aria-describedby"?: string;
}

export function SettingRow({
  title,
  about,
  field,
  children,
}: {
  title: ReactNode;
  about?: ReactNode;
  /** The one field the row is for, which its title then names. */
  field?: (props: FieldProps) => ReactNode;
  /** Buttons and links, which name themselves. */
  children?: ReactNode;
}) {
  const id = useId();
  const aboutId = about ? `${id}-about` : undefined;
  return (
    <div className="setting-row">
      {field ? <label htmlFor={id}>{title}</label> : <strong>{title}</strong>}
      {about && <small id={aboutId}>{about}</small>}
      {(field || children) && (
        <span className="setting-control">
          {field?.({ id, "aria-describedby": aboutId })}
          {children}
        </span>
      )}
    </div>
  );
}

/** A setting that is on or off, in force as soon as it is ticked. */
export function SettingSwitch({
  title,
  about,
  checked,
  disabled,
  onChange,
}: {
  title: string;
  about?: ReactNode;
  checked: boolean;
  disabled?: boolean;
  onChange: (on: boolean) => void;
}) {
  return (
    <SettingRow
      title={title}
      about={about}
      field={(props) => (
        <input
          {...props}
          type="checkbox"
          checked={checked}
          disabled={disabled}
          onChange={(event) => onChange(event.target.checked)}
        />
      )}
    />
  );
}
