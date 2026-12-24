import { useState, type ReactNode } from "react";
import { QuickLogBar } from "../../components/QuickLogBar";
import { JoinServer } from "../../components/JoinServer";
import { notifyDevicesChanged, serveFromHere } from "../../data/devices";
import {
  finishSetup,
  loadSetup,
  skipSetupStep,
  type Setup,
  type SetupStep,
  type SetupStepId,
} from "../../data/setup";
import type { OverviewData } from "../../data/overview";
import { AlreadyUse } from "./AlreadyUse";
import { SetupAssistant } from "./SetupAssistant";
import { SetupCalendar } from "./SetupCalendar";
import { SetupComputer } from "./SetupComputer";
import { SetupFigure } from "./SetupFigure";
import { SetupNights } from "./SetupNights";
import { SetupPhone } from "./SetupPhone";
import { SetupRow } from "./SetupRow";

// Home until ZeitBoard is set up: one row for each part, in any order, one of
// them open, and the nights filling in beside them.

const parts: Record<Exclude<SetupStepId, "reaching">, { title: string; about: string }> = {
  server: { title: "Your ZeitBoard server", about: "Keeps this computer and your phone in step" },
  phone: {
    title: "Your Android phone",
    about: "Reads your nights from a watch or sleep app, and shows the forecast",
  },
  nights: {
    title: "Nights you already have",
    about: "From Google Health, Fitbit, a spreadsheet or paper",
  },
  calendar: {
    title: "Your calendar",
    about: "Suggested times then keep clear of your events",
  },
  assistant: {
    title: "The assistant",
    about: "Answers questions and suggests times, on your ChatGPT plan",
  },
  computer: { title: "This computer", about: "Starting by itself, and new versions" },
};

type RowStep = SetupStep & { id: keyof typeof parts };

const rowsOf = (setup: Setup) =>
  setup.steps.filter((step): step is RowStep => step.id !== "reaching");

const waiting = (step: SetupStep) => !step.done && !step.skipped;

/** The next part to do after one, then any other that is left, then Finish. */
function following(setup: Setup, after?: SetupStepId): SetupStepId | undefined {
  const rows = rowsOf(setup);
  const from = rows.findIndex((step) => step.id === after) + 1;
  const next = [...rows.slice(from), ...rows].find((step) => step.id !== after && waiting(step));
  return next?.id ?? rows[rows.length - 1]?.id;
}

export function SetupPage({
  setup,
  overview,
  onChange,
}: {
  setup: Setup;
  overview: OverviewData;
  onChange: (setup: Setup) => void;
}) {
  const [open, setOpen] = useState<SetupStepId | undefined>(() => following(setup));
  const [moved, setMoved] = useState(false);
  const [already, setAlready] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const change = (work: () => Promise<Setup | null>, then: (next: Setup) => void) => {
    setBusy(true);
    setError("");
    void work().then(
      (next) => {
        setBusy(false);
        if (!next) return;
        onChange(next);
        then(next);
      },
      (reason: unknown) => {
        setBusy(false);
        setError(reason instanceof Error ? reason.message : "That did not finish. Try again.");
      },
    );
  };
  const go = (step: SetupStepId | undefined) => {
    setMoved(true);
    setOpen(step);
  };
  const doneWith = (step: SetupStepId) => () =>
    change(loadSetup, (next) => go(following(next, step)));
  const skip = (step: SetupStepId) =>
    change(
      () => skipSetupStep(step),
      (next) => go(following(next, step)),
    );
  const finish = () => change(finishSetup, () => undefined);

  const bodies: Record<keyof typeof parts, () => ReactNode> = {
    server: () => (
      <>
        <p>Its setup ended with a code. Type it here.</p>
        <JoinServer
          help="On that computer, the Start menu shows a new code any time."
          onJoined={() => {
            notifyDevicesChanged();
            doneWith("server")();
          }}
        />
      </>
    ),
    phone: () => <SetupPhone onConnected={doneWith("phone")} />,
    nights: () => <SetupNights onDone={doneWith("nights")} />,
    calendar: () => <SetupCalendar onDone={doneWith("calendar")} />,
    assistant: () => <SetupAssistant onDone={doneWith("assistant")} />,
    computer: () => <SetupComputer busy={busy} onFinish={finish} />,
  };

  const words = (step: RowStep) => {
    if (step.id === "server" && !step.done) {
      return (
        <button
          type="button"
          data-quiet
          disabled={busy}
          onClick={() =>
            change(
              async () => {
                await serveFromHere();
                notifyDevicesChanged();
                return loadSetup();
              },
              (next) => go(following(next)),
            )
          }
        >
          Use this computer instead
        </button>
      );
    }
    if (open === step.id) {
      if (step.id === "computer") return null;
      return step.done ? (
        <button type="button" data-quiet onClick={() => go(following(setup, step.id))}>
          Done
        </button>
      ) : (
        <button type="button" data-quiet disabled={busy} onClick={() => skip(step.id)}>
          Skip
        </button>
      );
    }
    return (
      <button
        type="button"
        data-quiet={step.done || undefined}
        aria-label={`${step.done ? "Change" : "Set up"}: ${parts[step.id].title}`}
        onClick={() => go(step.id)}
      >
        {step.done ? "Change" : "Set up"}
      </button>
    );
  };

  return (
    <div className="setup-page">
      <header>
        <h1>{already ? "You already use ZeitBoard" : "Set up ZeitBoard"}</h1>
        <span className="row-words">
          <button type="button" data-quiet onClick={() => setAlready(!already)}>
            {already ? "Back to setting up" : "I already use ZeitBoard"}
          </button>
        </span>
      </header>
      {already ? (
        <AlreadyUse
          onJoined={() => {
            setAlready(false);
            change(loadSetup, (next) => go(following(next)));
          }}
        />
      ) : (
        <div className="setup-columns">
          <div>
            <ol className="setup-rows">
              {rowsOf(setup).map((step, index) => (
                <SetupRow
                  key={step.id}
                  number={index + 1}
                  title={parts[step.id].title}
                  about={step.done && step.summary ? step.summary : parts[step.id].about}
                  done={step.done}
                  open={open === step.id}
                  moved={moved}
                  words={words(step)}
                >
                  {bodies[step.id]()}
                </SetupRow>
              ))}
            </ol>
            {error && (
              <p className="form-error" role="alert">
                {error}
              </p>
            )}
          </div>
          <aside>
            <SetupFigure overview={overview} />
            <section className="setup-record" aria-label="Record">
              <span className="section-kicker">Tonight</span>
              <QuickLogBar />
            </section>
          </aside>
        </div>
      )}
    </div>
  );
}
