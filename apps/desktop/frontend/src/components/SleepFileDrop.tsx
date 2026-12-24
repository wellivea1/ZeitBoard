import { useState } from "react";
import { openSetupPage } from "../data/setup";
import { sleepFileDropId } from "../data/sleepFiles";

/** Where a file of nights is dropped, just as it came, or chosen. */
export function SleepFileDrop({
  busy,
  error,
  onChoose,
}: {
  busy: boolean;
  error: string;
  onChoose: () => void;
}) {
  return (
    <>
      <div className="file-drop" id={sleepFileDropId} data-file-drop-target="">
        <p>Drop a file here, just as it came</p>
        <button className="button primary" type="button" disabled={busy} onClick={onChoose}>
          {busy ? "Reading it…" : "Choose a file"}
        </button>
      </div>
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
    </>
  );
}

/** Where nights are kept already, and how each of them gets here. */
export function NightSources({ onType }: { onType: () => void }) {
  const [problem, setProblem] = useState("");
  const takeout = () =>
    void openSetupPage("takeout").catch((reason: unknown) =>
      setProblem(reason instanceof Error ? reason.message : "The page could not be opened."),
    );
  return (
    <ul className="night-sources">
      <li>
        <strong>Google Health or Fitbit</strong>
        <small>
          Ask Google for your data. A ZIP comes by email, after some hours or days.
          {problem && ` ${problem}`}
        </small>
        <span className="row-words">
          <button type="button" onClick={takeout}>
            Open Google Takeout
          </button>
        </span>
      </li>
      <li>
        <strong>Another app, or a spreadsheet</strong>
        <small>Any CSV file with a start and an end for each night</small>
      </li>
      <li>
        <strong>Paper</strong>
        <small>Type in the nights you have written down</small>
        <span className="row-words">
          <button type="button" onClick={onType}>
            Type nights in
          </button>
        </span>
      </li>
    </ul>
  );
}
