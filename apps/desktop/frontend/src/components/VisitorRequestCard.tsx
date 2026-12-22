import { decisionButton, requestDecisionLabel } from "../data/decisionWords";
import { defaultSlot, type VisitorRequest } from "../data/visitorRequests";
import { useVisitorRequests } from "../state/visitorRequests";
import { VisitorThread } from "./VisitorThread";
import { useApprovalQueue } from "../state/approvalQueue";
import { reviewIsPending } from "../data/reviewQueue";
import { civilCandidates, localZone, selectedCivilInstant, zoneWords } from "../utils/civilTime";
import { sleepWindowOver } from "../utils/ownerEventForm";
import { likelySleepNote, rangeInSentence } from "../utils/relativeTime";

// What the chosen block runs into. It is said beside the pickers and does not
// stop an answer: the owner may have reasons, but should not find out later.
function BlockWarnings({
  request,
  startAt,
  endAt,
}: {
  request: VisitorRequest;
  startAt: string;
  endAt: string;
}) {
  if (!startAt || !endAt) return null;
  const now = new Date();
  const sleep = sleepWindowOver(request.sleepWindows, startAt, endAt);
  const clash = request.clashes.find(
    (event) =>
      Date.parse(event.startAt) < Date.parse(endAt) &&
      Date.parse(event.endAt) > Date.parse(startAt),
  );
  if (!sleep && !clash) return null;
  return (
    <div className="visitor-warnings" role="status">
      {sleep && (
        <p>
          {likelySleepNote(new Date(sleep.startAt), new Date(sleep.endAt), now)}
          {!request.suggestedStartAt && " None of the time they asked for is clear of it."}
        </p>
      )}
      {clash && (
        <p>
          You already have {clash.title ?? "an event"}{" "}
          {rangeInSentence(new Date(clash.startAt), new Date(clash.endAt), now)}.
        </p>
      )}
    </div>
  );
}

export function VisitorRequestCard({ request }: { request: VisitorRequest }) {
  const queue = useVisitorRequests();

  const { now } = useApprovalQueue();

  const slot = queue.drafts[request.proposalId] ?? defaultSlot(request);

  const startAt = selectedCivilInstant(slot.start, slot.startAt);

  const endAt = selectedCivilInstant(slot.end, slot.endAt);

  const valid =
    Boolean(startAt && endAt) &&
    Date.parse(endAt) > Date.parse(startAt) &&
    Date.parse(startAt) >= Date.parse(request.windowStartAt) &&
    Date.parse(endAt) <= Date.parse(request.windowEndAt);

  const busy =
    queue.busyId !== null || queue.data.status !== "ok" || !reviewIsPending(request, now);

  return (
    <article className="proposal-card" data-origin="visitor">
      <div className="proposal-heading">
        <p>Time request · {request.linkLabel}</p>
        <h3>
          {request.handle ? `${request.handle} asked for a time` : "Someone asked for a time"}
        </h3>
      </div>

      <p className="proposal-change">
        <strong>{request.windowLabel}</strong>
        {request.durationLabel && <small>For {request.durationLabel}.</small>}
      </p>

      {request.message && <p className="visitor-message">“{request.message}”</p>}

      <VisitorThread request={request} />

      {request.forecastNote && (
        <p className="diff-note" role="note">
          {request.forecastNote}
        </p>
      )}

      <p className="proposal-meta">
        Pick the time to offer them, in {zoneWords(localZone())}.
        {request.suggestedStartAt &&
          " It starts at the first time you are likely awake and have nothing planned."}
      </p>

      <div className="visitor-slot">
        {(["start", "end"] as const).map((field) => {
          const id = `visitor-${field}-${request.proposalId}`;

          const candidates = civilCandidates(slot[field]);

          const selected = field === "start" ? startAt : endAt;

          return (
            <div className="visitor-slot-field" key={field}>
              <label htmlFor={id}>{field === "start" ? "Starts" : "Ends"}</label>

              <input
                id={id}
                type="datetime-local"
                value={slot[field]}
                disabled={busy}
                onChange={(event) =>
                  queue.setDraft(request, {
                    [field]: event.target.value,
                    [`${field}At`]: undefined,
                  })
                }
              />

              {candidates.length > 1 && (
                <>
                  <label htmlFor={`${id}-occurrence`}>
                    {field === "start" ? "Which start" : "Which end"}
                  </label>
                  <select
                    id={`${id}-occurrence`}
                    value={selected}
                    disabled={busy}
                    onChange={(event) =>
                      queue.setDraft(request, { [`${field}At`]: event.target.value })
                    }
                  >
                    <option value="">The clock shows this time twice. Choose one</option>
                    {candidates.map((candidate) => (
                      <option key={candidate.instant} value={candidate.instant}>
                        {candidate.label}
                      </option>
                    ))}
                  </select>
                </>
              )}

              {slot[field] && candidates.length === 0 && (
                <small role="alert">
                  The clocks skip this time in {zoneWords(localZone())}. Choose another.
                </small>
              )}
            </div>
          );
        })}
      </div>

      {!valid && (
        <p className="diff-note">
          Pick an end after the start, inside the time they asked for. Where the clock shows a time
          twice, say which you mean.
        </p>
      )}

      {valid && <BlockWarnings request={request} startAt={startAt} endAt={endAt} />}

      <p className="proposal-disclosure">{request.approvalDisclosure}</p>

      <p className="proposal-meta">
        {request.createdLabel} · {request.expiresLabel}
      </p>

      <div className="approval-actions">
        <button
          className="button primary"
          type="button"
          disabled={busy || !valid}
          aria-label={requestDecisionLabel("approved", request.handle)}
          onClick={() => void queue.decide(request, "approved", slot)}
        >
          {queue.busyId === request.proposalId ? "Recording…" : decisionButton("approved")}
        </button>
        <button
          className="button secondary"
          type="button"
          disabled={busy}
          aria-label={requestDecisionLabel("rejected", request.handle)}
          onClick={() => void queue.decide(request, "rejected", slot)}
        >
          {decisionButton("rejected")}
        </button>
      </div>
    </article>
  );
}
