import { useId, useRef, useState, type ReactNode } from "react";
import { useDismiss } from "../state/useDismiss";

/**
 * A "?" in a corner, and what it opens: a note beside what it is about, closed by
 * the same button, Escape, or a click anywhere else.
 */
export function HelpNote({ label, children }: { label: string; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const note = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const id = useId();
  useDismiss(open, note, button, () => setOpen(false));
  return (
    <div className="help-note" ref={note}>
      <button
        className="help-mark"
        type="button"
        ref={button}
        title={label}
        aria-label={label}
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        onClick={() => setOpen(!open)}
      >
        ?
      </button>
      {open && (
        <div className="help-panel" id={id} role="region" aria-label={label}>
          {children}
        </div>
      )}
    </div>
  );
}
