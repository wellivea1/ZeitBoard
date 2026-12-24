import {
  choiceName,
  testedChoice,
  testedChoices,
  testedOn,
  type TestedChoice,
} from "../data/assistantAdvice";
import { automaticLevel } from "../data/assistantReasoning";
import { appLocale } from "../utils/appLocale";
import { HelpNote } from "./HelpNote";

const share = (score?: [number, number]) => (score ? `${score[0]} of ${score[1]}` : "not asked");

const testedDay = new Date(`${testedOn}T12:00:00`).toLocaleDateString(appLocale, {
  month: "long",
  day: "numeric",
  year: "numeric",
});

function Yours({ choice, automatic }: { choice: TestedChoice | undefined; automatic: boolean }) {
  if (!choice) {
    return (
      <p>
        <strong>What you have chosen has not been tested.</strong>
      </p>
    );
  }
  return (
    <p>
      <strong>
        You use {choiceName(choice)}
        {automatic && ", ZeitBoard's own pick"}.
      </strong>{" "}
      {choice.says}
    </p>
  );
}

export const adviceTitle = "Choosing a model and a level";

/** Which model and level did well when tested, for whoever would rather not find out by trying. */
export function AdviceText({
  model,
  reasoning,
}: {
  model: string | undefined;
  /** The level chosen, or nothing when ZeitBoard picks. */
  reasoning: string | undefined;
}) {
  const yours = model ? testedChoice(model, reasoning || automaticLevel) : undefined;
  return (
    <>
      <h2>{adviceTitle}</h2>
      {model && <Yours choice={yours} automatic={!reasoning} />}
      <table>
        <thead>
          <tr>
            <th scope="col">Model and level</th>
            <th scope="col">Right</th>
            <th scope="col">Figures</th>
            <th scope="col">Time</th>
          </tr>
        </thead>
        <tbody>
          {testedChoices.map((choice) => (
            <tr key={choiceName(choice)} data-yours={choice === yours || undefined}>
              <th scope="row">{choiceName(choice)}</th>
              <td>{share(choice.answers)}</td>
              <td>{share(choice.figures)}</td>
              <td>{choice.seconds} s</td>
            </tr>
          ))}
        </tbody>
      </table>
      <p>
        Higher levels take longer and use more of your plan. Figures are the day strips, task lists
        and drawings in an answer. The model is chosen, and figures turned off, in{" "}
        <a href="#/settings/assistant">Settings › Assistant</a>.
      </p>
      <p className="help-source">Tested on {testedDay}, on made-up days.</p>
    </>
  );
}

/** The same behind a "?", beside the choice in Settings. */
export function AssistantAdvice(choice: {
  model: string | undefined;
  reasoning: string | undefined;
}) {
  return (
    <HelpNote label={adviceTitle}>
      <AdviceText {...choice} />
    </HelpNote>
  );
}
