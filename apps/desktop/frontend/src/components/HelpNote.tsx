import { useEffect, useId, useRef, useState, type ReactNode } from "react";

/**
 * A "?" in a corner, and what it opens: a note beside what it is about, closed by
 * the same button, Escape, or a click anywhere else.
 */
export function HelpNote({ label, children }: { label: string; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const note = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const id = useId();
  useEffect(() => {
    if (!open) return;
    const onPointer = (event: PointerEvent) => {
      if (event.target instanceof Node && !note.current?.contains(event.target)) setOpen(false);
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      setOpen(false);
      button.current?.focus();
    };
    document.addEventListener("pointerdown", onPointer);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", onPointer);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);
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
