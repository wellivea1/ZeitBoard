import { useId } from "react";
import type { SleepFile, SleepFileChoices, SleepOption, SleepPlace } from "../data/sleepFiles";
import type { SleepFileState } from "../state/useSleepFile";
import { localZone } from "../utils/civilTime";
import { ZoneSelect } from "./ZoneSelect";

// What a chosen file holds, before any of it is kept: how many nights, how
// ZeitBoard reads them, and what it has to be told.

const number = new Intl.NumberFormat("en-US");

const kinds: Record<Exclude<SleepFile["layout"], "table">, string> = {
  fitbit: "Fitbit sleep",
  google: "Google Health sleep",
  zeitboard: "ZeitBoard sleep",
};

function Counts({ file }: { file: SleepFile }) {
  const counts = [
    ["Nights", file.nights],
    ["Naps", file.naps],
    ["Here already", file.here],
    ["To bring in", file.new],
  ] as const;
  return (
    <dl className="file-counts">
      {counts.map(([name, count]) => (
        <div key={name}>
          <dt>{name}</dt>
          <dd>{number.format(count)}</dd>
        </div>
      ))}
    </dl>
  );
}

function Choice({
  label,
  value,
  options,
  onChange,
}: {
  label: string;
  value: string;
  options: SleepOption[];
  onChange: (value: string) => void;
}) {
  const id = useId();
  if (options.length === 0) return null;
  return (
    <div className="file-choice">
      <label htmlFor={id}>{label}</label>
      <select id={id} value={value} onChange={(event) => onChange(event.target.value)}>
        {options.map((option) => (
          <option key={option.id} value={option.id}>
            {option.label}
          </option>
        ))}
      </select>
    </div>
  );
}

/** Which columns hold the nights, and the first lines as they are now read. */
function Columns({
  file,
  choices,
  onChange,
}: {
  file: SleepFile;
  choices: SleepFileChoices;
  onChange: (change: Partial<SleepFileChoices>) => void;
}) {
  const table = file.table;
  if (!table) return null;
  const used = new Set(`${choices.start} ${choices.end}`.match(/\d+/g)?.map(Number));
  return (
    <>
      <div className="file-choices">
        <Choice
          label="Fell asleep"
          value={choices.start}
          options={table.starts}
          onChange={(start) => onChange({ start })}
        />
        <Choice
          label="Woke up"
          value={choices.end}
          options={table.ends}
          onChange={(end) => onChange({ end })}
        />
        <Choice
          label="Dates are written"
          value={choices.dates}
          options={table.dates}
          onChange={(dates) => onChange({ dates })}
        />
        <Choice
          label="The date is"
          value={choices.day}
          options={table.days}
          onChange={(day) => onChange({ day })}
        />
      </div>
      <div className="file-lines">
        <table>
          <thead>
            <tr>
              {table.header.map((name, index) => (
                <th key={index} scope="col" data-used={used.has(index) || undefined}>
                  {name || `Column ${index + 1}`}
                </th>
              ))}
              <th scope="col">ZeitBoard reads</th>
            </tr>
          </thead>
          <tbody>
            {table.first.map((line, row) => (
              <tr key={row}>
                {line.cells.map((cell, index) => (
                  <td key={index} data-used={used.has(index) || undefined}>
                    {cell}
                  </td>
                ))}
                <td data-unread={line.unread || undefined}>{line.reads}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}

function PlaceRow({
  place,
  onChange,
  onRemove,
}: {
  place: SleepPlace;
  onChange: (place: SleepPlace) => void;
  onRemove: () => void;
}) {
  const id = useId();
  return (
    <div className="file-choices file-place" role="group" aria-label="Time spent elsewhere">
      <div className="file-choice">
        <label htmlFor={`${id}-from`}>First day there</label>
        <input
          id={`${id}-from`}
          type="date"
          value={place.from}
          onChange={(event) => onChange({ ...place, from: event.target.value })}
        />
      </div>
      <div className="file-choice">
        <label htmlFor={`${id}-through`}>Last day there</label>
        <input
          id={`${id}-through`}
          type="date"
          min={place.from || undefined}
          value={place.through}
          onChange={(event) => onChange({ ...place, through: event.target.value })}
        />
      </div>
      <div className="file-choice">
        <label htmlFor={`${id}-zone`}>Time zone</label>
        <ZoneSelect
          id={`${id}-zone`}
          value={place.zone}
          onChange={(zone) => onChange({ ...place, zone })}
        />
      </div>
      <span className="row-words">
        <button type="button" data-quiet onClick={onRemove}>
          Remove
        </button>
      </span>
    </div>
  );
}

/** Where the nights were, for a file that does not say. */
function Zone({
  file,
  choices,
  onChange,
}: {
  file: SleepFile;
  choices: SleepFileChoices;
  onChange: (change: Partial<SleepFileChoices>) => void;
}) {
  const id = useId();
  const { places } = choices;
  const replace = (index: number, place: SleepPlace) =>
    onChange({ places: places.map((known, at) => (at === index ? place : known)) });
  return (
    <div className="file-zone">
      <p>
        {file.layout === "fitbit" ? "Fitbit" : "The file"} leaves out the time zone. Where were you?
      </p>
      <div className="file-choices">
        <div className="file-choice">
          <label htmlFor={id}>Time zone</label>
          <ZoneSelect id={id} value={choices.zone} onChange={(zone) => onChange({ zone })} />
        </div>
        <span className="row-words">
          <button
            type="button"
            onClick={() =>
              onChange({ places: [...places, { zone: localZone(), from: "", through: "" }] })
            }
          >
            {places.length === 0 ? "I was elsewhere for part of it" : "And somewhere else"}
          </button>
        </span>
      </div>
      {places.map((place, index) => (
        <PlaceRow
          key={index}
          place={place}
          onChange={(next) => replace(index, next)}
          onRemove={() => onChange({ places: places.filter((_, at) => at !== index) })}
        />
      ))}
    </div>
  );
}

function Unread({ file }: { file: SleepFile }) {
  if (file.unreadCount === 0) return null;
  const more = file.unreadCount - file.unread.length;
  return (
    <details className="settings-more fold">
      <summary>
        {file.unreadCount === 1
          ? "One entry could not be read"
          : `${number.format(file.unreadCount)} entries could not be read`}
      </summary>
      <ul className="file-unread">
        {file.unread.map((entry) => (
          <li key={`${entry.where} ${entry.why}`}>
            {entry.where}. {entry.why}
          </li>
        ))}
        {more > 0 && <li>And {number.format(more)} more.</li>}
      </ul>
    </details>
  );
}

export function SleepFileFound({ state }: { state: SleepFileState }) {
  const { file, choices, busy, error } = state;
  if (!file || !choices) return null;
  const { table } = file;
  const span =
    file.firstLabel === file.lastLabel
      ? file.firstLabel
      : `${file.firstLabel} to ${file.lastLabel}`;
  return (
    <div className="file-found">
      <header>
        <h3>
          {file.layout === "table"
            ? "Which columns hold your sleep?"
            : `${kinds[file.layout]}, ${span}`}
        </h3>
        <small>
          From {file.fileName}
          {table
            ? `, ${number.format(table.lines)} ${table.lines === 1 ? "line" : "lines"}.${table.lines > table.first.length ? " These are the first three." : ""}`
            : /\.zip$/i.test(file.fileName)
              ? ". Nothing else in it is read."
              : "."}
        </small>
      </header>
      <Columns file={file} choices={choices} onChange={state.change} />
      <Counts file={file} />
      {file.needsZone && <Zone file={file} choices={choices} onChange={state.change} />}
      <Unread file={file} />
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <div className="file-found-end">
        <button
          className="button primary"
          type="button"
          disabled={busy || file.new === 0}
          onClick={state.bringIn}
        >
          {file.new === 0
            ? "Nothing new to bring in"
            : busy
              ? "Bringing them in…"
              : "Bring them in"}
        </button>
        <span className="row-words">
          <button type="button" data-quiet disabled={busy} onClick={state.leave}>
            Choose another file
          </button>
        </span>
      </div>
    </div>
  );
}
