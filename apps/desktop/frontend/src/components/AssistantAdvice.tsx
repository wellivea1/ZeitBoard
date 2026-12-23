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
        <strong>What you have chosen has not been tested.</strong> It may do as well as these, or
        not.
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

/**
 * The "?" of the assistant, in its panel and in Settings: which model and level
 * did well when tested, for whoever would rather not find out by trying.
 */
export function AssistantAdvice({
  model,
  reasoning,
}: {
  model: string | undefined;
  /** The level chosen, or nothing when ZeitBoard picks. */
  reasoning: string | undefined;
}) {
  const yours = model ? testedChoice(model, reasoning || automaticLevel) : undefined;
  return (
    <HelpNote label="Choosing a model and a level">
      <h2>Choosing a model and a level</h2>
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
        A level is how hard the model thinks first. Higher ones take longer and use more of your
        plan. On these questions they were no better, so go up only for a question it got wrong.
      </p>
      <p>
        Figures are the day strips, task lists and drawings in an answer. All of these models can
        make them. For answers in words only, turn them off in{" "}
        <a href="#/settings/sync">Settings › Sync</a>.
      </p>
      <p className="help-source">
        Tested on {testedDay} with questions about made-up days, and every answer was read. High and
        Max were asked only the hardest six.
      </p>
    </HelpNote>
  );
}
