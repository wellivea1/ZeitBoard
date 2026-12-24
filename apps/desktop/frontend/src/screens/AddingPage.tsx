import { useEffect, useState } from "react";
import { Wordmark } from "../components/Wordmark";
import { acceptOffer, loadOffer, openAsItIs, type AddingOffer } from "../data/adding";

/** What is asked, in the words the Windows setup file has for the same. */
function words({ offer, version, there }: AddingOffer) {
  switch (offer) {
    case "add":
      return {
        heading: "Add ZeitBoard to your applications?",
        text: "The file you downloaded moves to the folder for your own programs, and ZeitBoard appears in the menu. It needs no password.",
        accept: "Add it",
        other: "Open it without adding it",
      };
    case "update":
      return {
        heading: `Update ZeitBoard to ${version}`,
        text: `This computer has ${there}. ZeitBoard closes, updates and opens again. Everything you have recorded stays.`,
        accept: "Update",
        other: `Open ${there}`,
      };
    case "again":
      return {
        heading: `ZeitBoard ${version} is already here`,
        text: "Add it again if something is wrong with it. Everything you have recorded stays.",
        accept: "Add it again",
        other: "Open ZeitBoard",
      };
    case "older":
      return {
        heading: "This computer has a newer ZeitBoard",
        text: `It has ${there}. This file is ${version}.`,
        accept: "",
        other: `Open ${there}`,
      };
  }
}

/** The one page of a ZeitBoard that is not among the applications yet. */
export function AddingPage() {
  const [offer, setOffer] = useState<AddingOffer>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const failed = (reason: unknown) => {
    setBusy(false);
    setError(reason instanceof Error ? reason.message : "That did not finish. Try again.");
  };
  useEffect(() => {
    loadOffer().then(setOffer, failed);
  }, []);
  // The window closes by itself when it worked.
  const run = (work: () => Promise<unknown>) => {
    setBusy(true);
    setError("");
    work().catch(failed);
  };

  const said = offer && words(offer);
  return (
    <main className="adding-page">
      <span className="wordmark" role="img" aria-label="ZeitBoard">
        <Wordmark />
      </span>
      {said && (
        <>
          <h1>{said.heading}</h1>
          <p>{said.text}</p>
        </>
      )}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      {said && (
        <footer>
          <button
            className={said.accept ? "button ghost" : "button primary"}
            data-quiet={said.accept ? true : undefined}
            type="button"
            disabled={busy}
            onClick={() => run(openAsItIs)}
          >
            {said.other}
          </button>
          {said.accept && (
            <button
              className="button primary"
              type="button"
              disabled={busy}
              onClick={() => run(acceptOffer)}
            >
              {busy ? "One moment…" : said.accept}
            </button>
          )}
        </footer>
      )}
    </main>
  );
}
