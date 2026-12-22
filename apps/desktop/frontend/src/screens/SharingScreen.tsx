import { useState } from "react";
import { Loading } from "../components/Loading";
import { useLoaded } from "../state/useLoaded";
import { Notice } from "../components/Notice";
import { Icon } from "../components/Icon";
import { PageHeader } from "../components/AppShell";
import { ShareLinkForm } from "../components/ShareLinkForm";
import { ShareLinkList } from "../components/ShareLinkList";
import { StatusChoices } from "../components/StatusChoices";
import {
  createShareLink,
  eraseShareLink,
  loadShareLinks,
  revokeShareLink,
  shareLinksUnavailable,
  updateShareLink,
  type CreatedShareLink,
  type CreateShareLinkInput,
  type ShareLinksData,
} from "../data/sharing";

// Sharing talks to the owner's own server (roadmap slice 12a). Until this slice
// the screen said "link creation and recipient access are not connected in this
// build" while the instance had shipped create/list/revoke/erase months
// earlier: honest about the user's experience, wrong about the system, and the
// wrong way round of the two.

function stateFacts(data: ShareLinksData) {
  const active = data.links.filter((link) => link.state === "active").length;
  const runsOn =
    data.status === "ok"
      ? "Your own server"
      : data.status === "unavailable"
        ? "Shared pages are off"
        : data.status === "off"
          ? "No server yet"
          : "Not reachable just now";
  return [
    { label: "What shows", value: "Only what you tick" },
    {
      label: "Working links",
      value: data.status === "ok" ? String(active) : "Unknown",
    },
    { label: "Runs on", value: runsOn },
  ];
}

function headline(data: ShareLinksData) {
  if (data.status !== "ok") return "Nothing is being shared";
  const active = data.links.filter((link) => link.state === "active").length;
  if (active === 0) return "Nothing is being shared";
  return active === 1 ? "One link is working right now" : `${active} links are working right now`;
}

export function SharingScreen() {
  const { data: loaded, set: setData } = useLoaded(loadShareLinks);
  const data = loaded ?? shareLinksUnavailable;
  const [created, setCreated] = useState<CreatedShareLink | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const submit = async (input: CreateShareLinkInput) => {
    setBusy(true);
    setError("");
    try {
      const result = await createShareLink(input);
      setData(result.links);
      if (result.status === "ok") setCreated(result);
      else setError(result.message ?? "The link could not be created.");
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "The link could not be created.");
    } finally {
      setBusy(false);
    }
  };

  const run = async (action: () => Promise<ShareLinksData>) => {
    setBusy(true);
    setError("");
    try {
      const result = await action();
      setData(result);
      if (result.status === "error") setError(result.message ?? "That did not work.");
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "That did not work.");
    } finally {
      setBusy(false);
    }
  };

  const connected = data.status === "ok";

  return (
    <>
      <PageHeader
        title="Sharing"
        actions={
          loaded && (
            <div className="status-cluster">
              <span
                className="sync-dot"
                data-mode={connected ? "synced" : "fixture"}
                aria-hidden="true"
              />
              <span>{connected ? "Your own server" : "Not connected"}</span>
            </div>
          )
        }
      />

      {loaded === undefined ? (
        <Loading />
      ) : (
        <section className="sharing-workspace" aria-label="Share links">
          <header className="sharing-state">
            <div className="sharing-state-copy">
              <Icon name="shield" />
              <div>
                <h2>{headline(data)}</h2>
                {data.status !== "ok" && (
                  <p>
                    {data.message ??
                      "Sharing runs on your own server, and this computer is not connected to one yet."}
                  </p>
                )}
                {data.status === "off" && (
                  <a className="button secondary compact" href="#/settings/sync">
                    Set up sync
                  </a>
                )}
              </div>
            </div>
            <dl className="sharing-state-facts">
              {stateFacts(data).map((fact) => (
                <div key={fact.label}>
                  <dt>{fact.label}</dt>
                  <dd>{fact.value}</dd>
                </div>
              ))}
            </dl>
          </header>

          <section className="sharing-template-section" aria-labelledby="sharing-links-title">
            <div className="sharing-section-heading">
              <h2 id="sharing-links-title">Links you have made</h2>
            </div>

            {error && (
              <p className="form-error" role="alert">
                {error}
              </p>
            )}

            <ShareLinkList
              data={data}
              busy={busy}
              onRevoke={(profileId) => void run(() => revokeShareLink(profileId))}
              onErase={(profileId, confirmation) =>
                void run(() => eraseShareLink(profileId, confirmation))
              }
              onUpdate={(input) => void run(() => updateShareLink(input))}
            />

            <ShareLinkForm
              data={data}
              busy={busy}
              created={created}
              onDismissCreated={() => setCreated(null)}
              onSubmit={(input) => void submit(input)}
            />

            <StatusChoices />
          </section>

          {/* The rules hold for every link, so they are a note to read once and
            close. What never goes into a link is not: it stays in view beside
            the form that makes one. */}
          <aside className="sharing-guardrails" aria-label="How sharing works">
            <Notice id="sharing.how">
              <ol>
                <li>
                  Every link needs a passcode and an expiry; there are no open or permanent links.
                </li>
                <li>A link shows only what you tick when you make it.</li>
                <li>
                  Revoking stops a link at once. Deleting also removes the record that it existed.
                </li>
                <li>If something goes wrong, the page shows nothing rather than your data.</li>
              </ol>
            </Notice>
            <div className="sharing-private-boundary sheet">
              <strong>Never on a link</strong>
              <span>
                Which medications you take, diagnoses, what you do on this computer, where you are,
                what your calendar says, and your notes.
              </span>
            </div>
          </aside>
        </section>
      )}
    </>
  );
}
