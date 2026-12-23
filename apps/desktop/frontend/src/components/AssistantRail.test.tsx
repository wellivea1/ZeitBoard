import type { ReactNode } from "react";
import { fireEvent, render as renderInto, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { AgentProposalsProvider } from "../state/agentProposals";
import { ApprovalQueueProvider } from "../state/approvalQueue";
import { ApprovalsProvider } from "../state/approvals";
import { BackendProposalsProvider } from "../state/backendProposals";
import { VisitorRequestsProvider } from "../state/visitorRequests";
import { AssistantRail } from "./AssistantRail";

function Providers({ children }: { children: ReactNode }) {
  return (
    <ApprovalsProvider>
      <BackendProposalsProvider>
        <VisitorRequestsProvider>
          <AgentProposalsProvider>
            <ApprovalQueueProvider>{children}</ApprovalQueueProvider>
          </AgentProposalsProvider>
        </VisitorRequestsProvider>
      </BackendProposalsProvider>
    </ApprovalsProvider>
  );
}

const render = (ui: ReactNode) => renderInto(<Providers>{ui}</Providers>);

// The rail over a synthetic desktop whose assistant runs on the owner's
// ChatGPT plan (ADR-0066).

const planStatus = {
  enabled: true,
  configured: true,
  provider: "chatgpt",
  model: "synthetic-fast",
  auth: "chatgpt_plan",
};

function install(app: Record<string, unknown>) {
  (globalThis as unknown as { go?: unknown }).go = { main: { App: app } };
}

afterEach(() => {
  delete (globalThis as unknown as { go?: unknown }).go;
});

function reply(reason: string, answer: string) {
  return {
    available: true,
    result: "answer_only",
    answer,
    configured: true,
    provider: "chatgpt",
    auth: "chatgpt_plan",
    reason,
    proposals: [],
  };
}

it("says the plan pays, and offers its usage page by the composer", async () => {
  const openPage = vi.fn(async () => undefined);
  install({ GetAssistantStatus: async () => planStatus, OpenAssistantPage: openPage });
  render(<AssistantRail open onClose={() => undefined} />);
  expect(await screen.findByText("ChatGPT plan")).toBeVisible();
  expect(screen.getByText(/Using your ChatGPT plan/)).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "Manage usage" }));
  expect(openPage).toHaveBeenCalledWith({ page: "usage" });
});

it("answers a reply that could not be given with what to do about it", async () => {
  const openPage = vi.fn(async () => undefined);
  const answers = [
    reply("usage_limit", "The assistant's service hit its usage limit."),
    reply("sign_in_ended", "The assistant's ChatGPT sign-in has ended."),
  ];
  install({
    GetAssistantStatus: async () => planStatus,
    OpenAssistantPage: openPage,
    SendAssistantMessage: async () => answers.shift(),
  });
  render(<AssistantRail open onClose={() => undefined} />);
  const composer = await screen.findByRole("textbox", { name: "Message the assistant" });

  fireEvent.change(composer, { target: { value: "Find 90 minutes for paperwork" } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  expect(await screen.findByText("The assistant's service hit its usage limit.")).toBeVisible();
  const usage = screen.getAllByRole("button", { name: "Manage usage" });
  // One beside the reply, one by the composer.
  expect(usage).toHaveLength(2);
  fireEvent.click(usage[0]!);
  expect(openPage).toHaveBeenCalledWith({ page: "usage" });

  fireEvent.change(composer, { target: { value: "Try again" } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  expect(await screen.findByText("The assistant's ChatGPT sign-in has ended.")).toBeVisible();
  expect(screen.getByRole("link", { name: "Sign in under Settings" })).toHaveAttribute(
    "href",
    "#/settings/sync",
  );
});

// "Which call do you mean?" "The longer one." Without what came before, the
// assistant asked what was meant by its own question.
it("sends the last exchanges the model had with a new message, and no others", async () => {
  const said = (answer: string, more = {}) => ({
    available: true,
    result: "answer_only",
    answer,
    configured: true,
    provider: "chatgpt",
    auth: "chatgpt_plan",
    proposals: [],
    ...more,
  });
  const answers = [
    said("Hello."),
    said("Which call do you mean, the 25-minute one or the 15-minute one?"),
    said("Melatonin: taken yesterday at 9:32 PM.", { local: true }),
    said("I can't help with medical decisions.", { result: "refused_medical" }),
    reply("busy", "The assistant's service is not answering right now."),
    said("Tomorrow from 2:15 PM is free."),
    said("Friday is free too."),
    said("Done with that."),
  ];
  const send = vi.fn(async () => answers.shift());
  install({ GetAssistantStatus: async () => planStatus, SendAssistantMessage: send });
  render(<AssistantRail open onClose={() => undefined} />);
  const composer = await screen.findByRole("textbox", { name: "Message the assistant" });
  const ask = async (message: string, answer: string) => {
    fireEvent.change(composer, { target: { value: message } });
    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    expect(await screen.findByText(answer)).toBeVisible();
  };
  await ask("hi", "Hello.");
  await ask(
    "Find a time for my call",
    "Which call do you mean, the 25-minute one or the 15-minute one?",
  );
  await ask("Did I take my melatonin?", "Melatonin: taken yesterday at 9:32 PM.");
  await ask("Should I take more?", "I can't help with medical decisions.");
  await ask("Hello?", "The assistant's service is not answering right now.");
  await ask("The longer one", "Tomorrow from 2:15 PM is free.");
  expect(send).toHaveBeenLastCalledWith({
    message: "The longer one",
    earlier: [
      { asked: "hi", answered: "Hello." },
      {
        asked: "Find a time for my call",
        answered: "Which call do you mean, the 25-minute one or the 15-minute one?",
      },
    ],
    wordsOnly: false,
  });
  await ask("And Friday?", "Friday is free too.");
  await ask("Thanks", "Done with that.");
  const last = send.mock.lastCall as unknown as [{ earlier: { asked: string }[] }];
  expect(last[0].earlier.map((exchange) => exchange.asked)).toEqual([
    "Find a time for my call",
    "The longer one",
    "And Friday?",
  ]);
  // An answer from this computer says nothing of the plan.
  expect(screen.getByText("ChatGPT plan")).toBeVisible();
});

// The model wrote ids where names belong. What goes back to it does too, and what
// it drew goes along.
it("shows names, and reminds the model without them", async () => {
  const drawing = { height: 60, marks: [{ shape: "circle", numbers: { cx: 9, cy: 9, r: 4 } }] };
  const answers = [
    {
      ...reply("", "[task_01] is before [event_002]."),
      names: { task_01: "Tax return", event_002: "Choir practice" },
      said: "[task_01] is before the event on Thu Feb 11 from 6:00 PM to 7:30 PM.",
      shown: '[{"kind":"drawing"}]',
      figures: [{ kind: "drawing", drawing, caption: "A moon" }],
    },
    reply("", "You're welcome."),
  ];
  const send = vi.fn(async () => answers.shift());
  install({ GetAssistantStatus: async () => planStatus, SendAssistantMessage: send });
  render(<AssistantRail open onClose={() => undefined} />);
  const composer = await screen.findByRole("textbox", { name: "Message the assistant" });
  fireEvent.change(composer, { target: { value: "What's first? Draw the moon too." } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  expect(await screen.findByText("Choir practice")).toBeVisible();
  expect(screen.getByText("Tax return").closest("p")).toHaveTextContent(
    "Tax return is before Choir practice.",
  );
  expect(screen.getByRole("img", { name: "A moon" })).toBeVisible();
  fireEvent.change(composer, { target: { value: "Thanks" } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  await screen.findByText("You're welcome.");
  expect(send).toHaveBeenLastCalledWith({
    message: "Thanks",
    earlier: [
      {
        asked: "What's first? Draw the moon too.",
        answered: "[task_01] is before the event on Thu Feb 11 from 6:00 PM to 7:30 PM.",
        shown: '[{"kind":"drawing"}]',
      },
    ],
    wordsOnly: false,
  });
});

// At its highest level a model may think for minutes.
it("can stop an answer, and forgets that it was asked", async () => {
  let finish: (value: unknown) => void = () => undefined;
  const send = vi.fn(() => new Promise((resolve) => (finish = resolve)));
  const stop = vi.fn(async () =>
    finish({ ...reply("", "Stopped. Nothing was changed."), result: "stopped" }),
  );
  install({
    GetAssistantStatus: async () => planStatus,
    SendAssistantMessage: send,
    StopAssistantMessage: stop,
  });
  render(<AssistantRail open onClose={() => undefined} />);
  const composer = await screen.findByRole("textbox", { name: "Message the assistant" });
  fireEvent.change(composer, { target: { value: "Think hard" } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  // The next message can be written meanwhile, and not sent.
  fireEvent.change(composer, { target: { value: "Never mind" } });
  fireEvent.keyDown(composer, { key: "Enter" });
  expect(send).toHaveBeenCalledTimes(1);
  fireEvent.click(await screen.findByRole("button", { name: "Stop" }));
  expect(await screen.findByText("Stopped. Nothing was changed.")).toBeVisible();
  expect(stop).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  await waitFor(() =>
    expect(send).toHaveBeenLastCalledWith({ message: "Never mind", earlier: [], wordsOnly: false }),
  );
});

it("chooses how hard the model thinks beside the message box", async () => {
  let status = { ...planStatus, reasoning: undefined as string | undefined };
  const choose = vi.fn(async (input: { model: string; reasoning: string }) => {
    status = { ...status, reasoning: input.reasoning };
    return { reachable: true, offered: true, state: "connected", ...input };
  });
  install({
    GetAssistantStatus: async () => status,
    ListAssistantModels: async () => [
      { slug: "synthetic-fast", displayName: "Synthetic Fast", reasoning: ["low", "xhigh"] },
    ],
    ChooseAssistantModel: choose,
  });
  render(<AssistantRail open onClose={() => undefined} />);
  const level = await screen.findByRole("combobox", { name: "Reasoning" });
  expect(level).toHaveValue("");
  expect(screen.getAllByRole("option").map((option) => option.textContent)).toEqual([
    "Automatic (Low)",
    "Low",
    "Extra high",
  ]);
  fireEvent.change(level, { target: { value: "xhigh" } });
  await waitFor(() => expect(level).toHaveValue("xhigh"));
  expect(choose).toHaveBeenCalledWith({ model: "synthetic-fast", reasoning: "xhigh" });
});

// An API key's limit is the operator's to raise: nothing is offered, and
// no empty row is left where an action would be.
it("offers nothing for a limit the owner's plan does not set", async () => {
  install({
    GetAssistantStatus: async () => ({ enabled: true, configured: true, provider: "anthropic" }),
    SendAssistantMessage: async () => ({
      ...reply("usage_limit", "The assistant's service hit its usage limit."),
      provider: "anthropic",
      auth: undefined,
    }),
  });
  const { container } = render(<AssistantRail open onClose={() => undefined} />);
  const composer = await screen.findByRole("textbox", { name: "Message the assistant" });
  fireEvent.change(composer, { target: { value: "Find 90 minutes for paperwork" } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  expect(await screen.findByText("The assistant's service hit its usage limit.")).toBeVisible();
  expect(screen.queryByRole("button", { name: "Manage usage" })).toBeNull();
  expect(container.querySelector(".assistant-reason-actions")).toBeNull();
});

it("points an assistant not yet signed in to Settings › Sync", async () => {
  install({
    GetAssistantStatus: async () => ({
      ...planStatus,
      configured: false,
      problem: "sign_in_needed",
    }),
  });
  render(<AssistantRail open onClose={() => undefined} />);
  expect(await screen.findByText("ChatGPT · not signed in")).toBeVisible();
  expect(screen.getByRole("link", { name: "Settings › Sync" })).toHaveAttribute(
    "href",
    "#/settings/sync",
  );
  expect(screen.queryByText(/Using your ChatGPT plan/)).toBeNull();
  // Examples are offered only where they can be answered.
  expect(screen.queryByRole("button", { name: "When is my next free stretch?" })).toBeNull();
});

// A reply does not say what a sign-in still needs, so the header keeps it.
it("keeps saying what the sign-in needs after a reply", async () => {
  install({
    GetAssistantStatus: async () => ({ ...planStatus, configured: false, problem: "model_needed" }),
    SendAssistantMessage: async () => ({
      available: true,
      result: "answer_only",
      answer: "Choose a model for the assistant under Settings › Sync.",
      configured: false,
      provider: "chatgpt",
      auth: "chatgpt_plan",
      proposals: [],
    }),
  });
  render(<AssistantRail open onClose={() => undefined} />);
  expect(await screen.findByText("ChatGPT · choose a model")).toBeVisible();
  fireEvent.change(screen.getByRole("textbox", { name: "Message the assistant" }), {
    target: { value: "Find 90 minutes for paperwork" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  expect(
    await screen.findByText("Choose a model for the assistant under Settings › Sync."),
  ).toBeVisible();
  expect(screen.getByText("ChatGPT · choose a model")).toBeVisible();
});

it("reads the status again when the sign-in changes in Settings", async () => {
  let status: Record<string, unknown> = {
    ...planStatus,
    configured: false,
    problem: "sign_in_needed",
  };
  install({ GetAssistantStatus: async () => status });
  render(<AssistantRail open onClose={() => undefined} />);
  await screen.findByText("ChatGPT · not signed in");
  status = planStatus;
  window.dispatchEvent(new Event("zeitboard:assistant-connection-changed"));
  await waitFor(() => expect(screen.getByText("ChatGPT plan")).toBeVisible());
});
