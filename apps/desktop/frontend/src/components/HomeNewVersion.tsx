import { hideUpdate, loadUpdate, openUpdatePage, updateChangedEvent } from "../data/updates";
import { useLoaded } from "../state/useLoaded";

/** One line under Home when there is a newer ZeitBoard, until it is hidden. */
export function HomeNewVersion() {
  const { data: update } = useLoaded(loadUpdate, {
    events: [updateChangedEvent],
    fallback: () => null,
  });
  if (!update?.newest || update.hidden) return null;
  return (
    <p className="home-new-version">
      ZeitBoard {update.newest} is out.
      <span className="row-words">
        <button type="button" onClick={() => void openUpdatePage().catch(() => undefined)}>
          Open the download
        </button>
        <button type="button" data-quiet onClick={() => void hideUpdate().catch(() => undefined)}>
          Hide
        </button>
      </span>
    </p>
  );
}
