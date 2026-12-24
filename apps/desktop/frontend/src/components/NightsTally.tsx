import type { ReactNode } from "react";

/** How many of the nights a forecast needs are here, as discs that fill. */
export function NightsTally({
  nights,
  needed,
  children,
}: {
  nights: number;
  needed: number;
  children: ReactNode;
}) {
  return (
    <div className="nights-tally">
      <ol aria-hidden="true">
        {Array.from({ length: needed }, (_, index) => (
          <li key={index} data-recorded={index < nights || undefined} />
        ))}
      </ol>
      <p>
        <strong>
          {nights} of {needed} nights.
        </strong>{" "}
        {children}
      </p>
    </div>
  );
}
