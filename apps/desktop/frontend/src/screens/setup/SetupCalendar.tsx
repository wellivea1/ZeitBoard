import { useId, useState } from "react";
import {
  importCalendarFile,
  notifyCalendarDataChanged,
  subscribeCalendar,
  type CalendarImportReport,
} from "../../data/calendar";
import { openSetupPage, type SetupPage } from "../../data/setup";

// A calendar by the address its provider keeps for other programs (ADR-0062),
// with the way there for the three most people have.

type Provider = "google" | "outlook" | "icloud" | "other" | "file";

const maxFileBytes = 8 << 20;

const providers: Record<
  Exclude<Provider, "file">,
  {
    name: string;
    page?: SetupPage;
    steps: string[];
    label: string;
    placeholder: string;
  }
> = {
  google: {
    name: "Google",
    page: "google-calendar",
    steps: [
      "Open Google Calendar's settings, and choose your calendar on the left.",
      "Under Integrate calendar, copy the Secret address in iCal format.",
      "Paste it here.",
    ],
    label: "Secret address",
    placeholder: "https://calendar.google.com/calendar/ical/",
  },
  outlook: {
    name: "Outlook",
    page: "outlook-calendar",
    steps: [
      "Open Outlook's settings for shared calendars.",
      "Under Publish a calendar, choose your calendar and all its details, then Publish.",
      "Copy the ICS link, and paste it here.",
    ],
    label: "ICS link",
    placeholder: "https://outlook.live.com/owa/calendar/",
  },
  icloud: {
    name: "iCloud",
    page: "icloud-calendar",
    steps: [
      "Open iCloud's calendar, point at your calendar on the left, and open its information.",
      "Turn on Public Calendar, then choose Copy.",
      "Paste the link here.",
    ],
    label: "Link",
    placeholder: "webcal://",
  },
  other: {
    name: "Another",
    steps: ["Look for a private address or a subscription link. It usually ends in .ics."],
    label: "Address",
    placeholder: "https://",
  },
};

const failed = (reason: unknown) =>
  reason instanceof Error ? reason.message : "The calendar could not be read. Try again.";

export function SetupCalendar({ onDone }: { onDone: () => void }) {
  const id = useId();
  const [chosen, setChosen] = useState<Provider>("google");
  const [address, setAddress] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const provider = chosen === "file" ? undefined : providers[chosen];

  const read = (work: Promise<CalendarImportReport>) => {
    setBusy(true);
    setError("");
    void work.then(
      () => {
        notifyCalendarDataChanged();
        onDone();
      },
      (reason: unknown) => {
        setBusy(false);
        setError(failed(reason));
      },
    );
  };
  const readFile = async (file: File) => {
    if (file.size > maxFileBytes) throw new Error("That file is larger than 8 MB.");
    return importCalendarFile({ fileName: file.name, contents: await file.text() });
  };

  return (
    <form
      className="setup-calendar"
      aria-label="Your calendar"
      onSubmit={(event) => {
        event.preventDefault();
        if (address.trim() && !busy)
          read(subscribeCalendar({ address: address.trim(), label: "" }));
      }}
    >
      <fieldset className="setup-choices">
        <legend className="sr-only">Where the calendar is</legend>
        {(["google", "outlook", "icloud", "other", "file"] as const).map((one) => (
          <label key={one}>
            <input
              type="radio"
              name={`${id}-where`}
              checked={chosen === one}
              disabled={busy}
              onChange={() => {
                setChosen(one);
                setError("");
              }}
            />
            {one === "file" ? "A file" : providers[one].name}
          </label>
        ))}
      </fieldset>
      {provider ? (
        <>
          <ol className="setup-steps">
            {provider.steps.map((step, index) => (
              <li key={step}>
                <span>{step}</span>
                {index === 0 && provider.page && (
                  <span className="row-words">
                    <button
                      type="button"
                      onClick={() => {
                        const page = provider.page;
                        if (page)
                          void openSetupPage(page).catch((reason: unknown) =>
                            setError(failed(reason)),
                          );
                      }}
                    >
                      Open it
                    </button>
                  </span>
                )}
              </li>
            ))}
          </ol>
          <div className="setup-address">
            <label htmlFor={`${id}-address`}>{provider.label}</label>
            <input
              id={`${id}-address`}
              type="url"
              value={address}
              placeholder={provider.placeholder}
              autoComplete="off"
              spellCheck={false}
              disabled={busy}
              aria-describedby={`${id}-kept`}
              onChange={(event) => setAddress(event.target.value)}
            />
            <button className="button primary" type="submit" disabled={busy || !address.trim()}>
              {busy ? "Reading it…" : "Read it"}
            </button>
          </div>
          <small id={`${id}-kept`}>
            ZeitBoard reads it every hour and never changes it. The address stays on this computer.
            Keep it to yourself: anyone who has it can read that calendar.
          </small>
        </>
      ) : (
        <div className="setup-address">
          <label htmlFor={`${id}-file`}>A calendar file, ending in .ics</label>
          <input
            id={`${id}-file`}
            type="file"
            accept=".ics,text/calendar"
            disabled={busy}
            aria-describedby={`${id}-copy`}
            onChange={(event) => {
              const file = event.target.files?.[0];
              event.target.value = "";
              if (file) read(readFile(file));
            }}
          />
          <small id={`${id}-copy`}>
            It is read once. Later changes in that calendar do not come.
          </small>
        </div>
      )}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
    </form>
  );
}
