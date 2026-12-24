import { useState } from "react";
import { Loading } from "../components/Loading";
import { useLoaded } from "../state/useLoaded";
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

  return (
    <>
      <PageHeader title="Sharing" />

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
                  <p>{data.message ?? "Share links need a ZeitBoard server of your own."}</p>
                )}
                {data.status === "off" && (
                  <a className="button secondary compact" href="#/settings/devices">
                    Connect a server
                  </a>
                )}
              </div>
            </div>
          </header>

          <section className="sharing-template-section" aria-labelledby="sharing-links-title">
            <h2 id="sharing-links-title" className="sr-only">
              Links you have made
            </h2>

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
        </section>
      )}
    </>
  );
}
