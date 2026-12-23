import { calendarDataChangedEvent } from "../data/calendar";
import { loadSetupGuide, setupStepWords } from "../data/setupGuide";
import { sleepDataChangedEvent } from "../data/sleepDataEvents";
import { useLoaded } from "../state/useLoaded";
import { Notice } from "./Notice";

// Home after the first forecast: what is not yet set up and would let it say
// more, on one line under the page that closes for good. A step goes as it is
// done, and the line with the last of them.

export function HomeSetupGuide() {
  const { data } = useLoaded(loadSetupGuide, {
    events: [sleepDataChangedEvent, calendarDataChangedEvent],
    fallback: () => [],
  });
  const left = (data ?? []).filter((step) => !step.done).map((step) => setupStepWords[step.id]);
  if (left.length === 0) return null;
  return (
    <Notice id="home.setup" className="home-setup-guide">
      {left.map((step) => (
        <a href={step.href} title={step.body} key={step.title}>
          {step.title}
        </a>
      ))}
    </Notice>
  );
}
