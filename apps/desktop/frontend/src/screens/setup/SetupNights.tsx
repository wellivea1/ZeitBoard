import { useState } from "react";
import { NightSources, SleepFileDrop } from "../../components/SleepFileDrop";
import { SleepFileFound } from "../../components/SleepFileFound";
import { SleepImportList } from "../../components/SleepImportList";
import { TypeNights } from "../../components/TypeNights";
import { useSleepFile } from "../../state/useSleepFile";

/** Nights kept elsewhere: a file as it came, or typed in from paper. */
export function SetupNights({ onDone }: { onDone: () => void }) {
  const state = useSleepFile(onDone);
  const [typing, setTyping] = useState(false);
  if (state.file) return <SleepFileFound state={state} />;
  if (typing) return <TypeNights onKept={onDone} onClose={() => setTyping(false)} />;
  return (
    <>
      <SleepFileDrop busy={state.busy} error={state.error} onChoose={state.choose} />
      <SleepImportList title="Files brought in" />
      <NightSources onType={() => setTyping(true)} />
    </>
  );
}
