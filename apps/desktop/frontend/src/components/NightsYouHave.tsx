import { useState } from "react";
import { hasSleepFiles, type SleepImport } from "../data/sleepFiles";
import { downloadBlankSleepLog } from "../data/blankSleepLog";
import { useSleepFile } from "../state/useSleepFile";
import { NightSources, SleepFileDrop } from "./SleepFileDrop";
import { SleepFileFound } from "./SleepFileFound";
import { SleepImportList } from "./SleepImportList";
import { TypeNights } from "./TypeNights";

const number = new Intl.NumberFormat("en-US");

const broughtWords = ({ sleeps, fileName }: SleepImport) =>
  `${number.format(sleeps)} ${sleeps === 1 ? "night" : "nights"} brought in from ${fileName}.`;

/** Nights kept elsewhere, brought in from a file or typed in from paper. */
export function NightsYouHave() {
  const [said, setSaid] = useState("");
  const [typing, setTyping] = useState(false);
  const state = useSleepFile((brought) => setSaid(broughtWords(brought)));
  return (
    <section className="nights-you-have" aria-labelledby="nights-you-have-title">
      <div className="data-source-section-heading">
        <h2 id="nights-you-have-title">Nights you already have</h2>
        <button className="button secondary compact" type="button" onClick={downloadBlankSleepLog}>
          Print a blank sleep log
        </button>
      </div>
      {!hasSleepFiles() ? (
        <p className="calendar-source-empty">Bringing in files works in the ZeitBoard app.</p>
      ) : state.file ? (
        <SleepFileFound state={state} />
      ) : typing ? (
        <TypeNights
          onKept={(words) => {
            setSaid(words);
            setTyping(false);
          }}
          onClose={() => setTyping(false)}
        />
      ) : (
        <>
          <SleepFileDrop busy={state.busy} error={state.error} onChoose={state.choose} />
          <p className="form-status" role="status">
            {said}
          </p>
          <SleepImportList title="Files brought in" />
          <NightSources
            onType={() => {
              setSaid("");
              setTyping(true);
            }}
          />
        </>
      )}
    </section>
  );
}
