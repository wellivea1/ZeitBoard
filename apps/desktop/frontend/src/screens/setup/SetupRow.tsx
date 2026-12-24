import { useEffect, useRef, type ReactNode } from "react";

/**
 * One part of the setup: what it is, how it stands, and what can be done about
 * it. What it holds opens under it.
 */
export function SetupRow({
  number,
  title,
  about,
  done,
  open,
  moved,
  words,
  children,
}: {
  number: number;
  title: string;
  /** What it is for, or how it stands once it is done. */
  about: string;
  done: boolean;
  open: boolean;
  /** Opened by finishing the row before it, so the keyboard goes along. */
  moved: boolean;
  words: ReactNode;
  children: ReactNode;
}) {
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (open && moved) heading.current?.focus();
  }, [open, moved]);
  return (
    <li className="setup-row" data-open={open || undefined}>
      <span className="setup-mark" aria-hidden="true">
        {done ? (
          <svg viewBox="0 0 16 16">
            <path d="M2.5 8.6l3.6 3.7 7.4-8.6" />
          </svg>
        ) : (
          number
        )}
      </span>
      <h2 ref={heading} tabIndex={-1}>
        {title}
        {done && <span className="sr-only">, done</span>}
      </h2>
      <span className="row-words">{words}</span>
      {!open && <p>{about}</p>}
      {open && <div className="setup-body">{children}</div>}
    </li>
  );
}
