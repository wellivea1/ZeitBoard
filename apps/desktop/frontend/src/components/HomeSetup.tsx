import type { OverviewData } from "../data/overview";
import { explainRefusal, type NextStep as Way } from "../data/estimateStatus";

// Home before the first forecast. The estimator needs a week of main sleep, so
// this page counts the nights so far and lists the ways to add more, each
// going straight to where it is done. When the records exist but still give
// no forecast, it says why in plain words and what would change that.

const ways: Way[] = [
  {
    title: "Record from tonight",
    body: "Use the two buttons above when you next go to sleep and when you wake.",
  },
  {
    title: "Add nights you remember",
    body: "Enter each with the times you fell asleep and woke.",
    link: { href: "#/log/sleep/add", label: "Add a past night" },
  },
  {
    title: "Import what you have",
    body: "A JSON or CSV file in ZeitBoard's format, or a paper chart copied into its template.",
    link: { href: "#/data-sources", label: "Import a file" },
  },
  {
    title: "Sync from your phone",
    body: "The Android app can record sleep and read it from your watch. Nights reach this computer through your own server.",
    link: { href: "#/settings/sync", label: "Set up sync" },
  },
];

function NightsTally({ nights, needed }: { nights: number; needed: number }) {
  return (
    <figure className="nights-tally">
      <ol aria-hidden="true">
        {Array.from({ length: needed }, (_, index) => (
          <li key={index} data-recorded={index < nights || undefined} />
        ))}
      </ol>
      <figcaption>
        <strong>
          {nights} of {needed} nights.
        </strong>{" "}
        A night counts when it is your main sleep and lasts three hours or more.
      </figcaption>
    </figure>
  );
}

function WayEntry({ way, index }: { way: Way; index: number }) {
  return (
    <li className="home-way">
      <span className="home-way-number" aria-hidden="true">
        {index + 1}
      </span>
      <h3>{way.title}</h3>
      <p>{way.body}</p>
      {way.link && (
        <a className="home-more" href={way.link.href}>
          {way.link.label}
        </a>
      )}
    </li>
  );
}

export function HomeSetup({ overview }: { overview: OverviewData }) {
  const { progress, refusal } = overview;
  // More nights resolve a shortage, so the page counts them. Anything else has
  // a cause worth saying, and its own sentence carries the count.
  const blocked =
    overview.status === "refused" && refusal && refusal.code !== "insufficient_data"
      ? explainRefusal(refusal)
      : undefined;

  return (
    <section className="home-setup" aria-labelledby="home-setup-title">
      <header className="outlook-head">
        <h2 id="home-setup-title">
          <span className="figure-number">Fig. 1</span>{" "}
          {blocked ? "Why there is no forecast" : "Nights so far"}
        </h2>
      </header>
      {progress && !blocked && <NightsTally nights={progress.nights} needed={progress.needed} />}
      {blocked && (
        <div className="home-setup-blocked sheet">
          <p>{blocked.sentence}</p>
          <a className="home-more" href="#/rhythm">
            See your recorded nights
          </a>
        </div>
      )}
      <h2 className="section-title">{blocked ? "What would help" : "Ways to add nights"}</h2>
      <ol className="home-ways">
        {(blocked ? [blocked.next] : ways).map((way, index) => (
          <WayEntry key={way.title} way={way} index={index} />
        ))}
      </ol>
    </section>
  );
}
