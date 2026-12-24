import { loadLicences } from "../../data/updates";
import { useLoaded } from "../../state/useLoaded";

/** What others made that is in ZeitBoard, with its licences, as the build gathered them. */
export function Licences() {
  const { data: text } = useLoaded(loadLicences, {
    fallback: (reason) =>
      reason instanceof Error ? reason.message : "The licences could not be read.",
  });
  return (
    // Reached with Tab, so that the arrow keys can read down it.
    <pre className="licences-text" role="region" aria-label="Licences" tabIndex={0}>
      {text ?? "Reading…"}
    </pre>
  );
}
