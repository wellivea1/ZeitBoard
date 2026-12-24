import type { SetupStep, SetupStepId } from "../data/setup";
import { Notice } from "./Notice";

// Home once ZeitBoard is set up: what was left out and would let it say more,
// on one line under the page that closes for good. A part goes as it is done,
// and the line with the last of them.

type Later = Exclude<SetupStepId, "server" | "nights">;

const later: Record<Later, { title: string; body: string; href: string }> = {
  phone: {
    title: "Your Android phone",
    body: "It reads your nights from a watch or sleep app.",
    href: "#/settings/devices",
  },
  reaching: {
    title: "Who you need to reach",
    body: "Home then shows when they are available while you are awake.",
    href: "#/settings/reaching",
  },
  calendar: {
    title: "Your calendar",
    body: "Suggested times then keep clear of your events.",
    href: "#/data-sources",
  },
  assistant: {
    title: "The assistant",
    body: "It answers questions and suggests times, on your ChatGPT plan.",
    href: "#/settings/assistant",
  },
  computer: {
    title: "Start when you sign in",
    body: "Reminders and your phone then carry on with the window closed.",
    href: "#/settings/computer",
  },
};

const isLater = (step: SetupStep): step is SetupStep & { id: Later } => step.id in later;

export function HomeSetupGuide({ steps }: { steps: SetupStep[] }) {
  const left = steps
    .filter(isLater)
    .filter((step) => !step.done && !step.unavailable)
    .map((step) => later[step.id]);
  if (left.length === 0) return null;
  return (
    <Notice id="home.setup" className="home-setup-guide">
      {left.map((part) => (
        <a href={part.href} title={part.body} key={part.title}>
          {part.title}
        </a>
      ))}
    </Notice>
  );
}
