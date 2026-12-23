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

it("says the plan pays, and offers its usage page, in the message box's menu", async () => {
  const openPage = vi.fn(async () => undefined);
  install({ GetAssistantStatus: async () => planStatus, OpenAssistantPage: openPage });
  render(<AssistantRail open onClose={() => undefined} />);
  // A model whose levels could not be read still has its plan to show.
  const button = await screen.findByRole("button", { name: "ChatGPT plan" });
  expect(screen.queryByText(/Using ChatGPT plan/)).toBeNull();
  fireEvent.click(button);
  fireEvent.click(screen.getByRole("menuitem", { name: "Using ChatGPT plan Manage usage" }));
  expect(openPage).toHaveBeenCalledWith({ page: "usage" });
  expect(screen.queryByRole("menu")).toBeNull();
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
  fireEvent.click(screen.getByRole("button", { name: "Manage usage" }));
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

const reasoningModel = {
  slug: "synthetic-fast",
  displayName: "Synthetic Fast",
  reasoning: ["low", "xhigh"],
};

it("chooses how hard the model thinks from the message box's menu", async () => {
  let status = { ...planStatus, reasoning: undefined as string | undefined };
  const choose = vi.fn(async (input: { model: string; reasoning: string }) => {
    status = { ...status, reasoning: input.reasoning };
    return { reachable: true, offered: true, state: "connected", ...input };
  });
  install({
    GetAssistantStatus: async () => status,
    ListAssistantModels: async () => [reasoningModel],
    ChooseAssistantModel: choose,
  });
  render(<AssistantRail open onClose={() => undefined} />);
  const button = await screen.findByRole("button", { name: "Reasoning: Automatic" });
  fireEvent.click(button);
  const levels = screen.getAllByRole("menuitemradio");
  expect(levels.map((level) => level.textContent?.trim())).toEqual([
    "Automatic Low",
    "Low",
    "Extra high",
  ]);
  // The one in use is where the keys begin, and they go round.
  expect(levels[0]).toHaveFocus();
  expect(levels[0]).toBeChecked();
  const menu = screen.getByRole("menu");
  fireEvent.keyDown(menu, { key: "ArrowUp" });
  expect(screen.getByRole("menuitem", { name: /Manage usage/ })).toHaveFocus();
  fireEvent.keyDown(menu, { key: "Home" });
  expect(levels[0]).toHaveFocus();
  // Escape chooses nothing, and gives the button its focus back.
  fireEvent.keyDown(menu, { key: "Escape" });
  expect(screen.queryByRole("menu")).toBeNull();
  expect(button).toHaveFocus();
  expect(choose).not.toHaveBeenCalled();
  fireEvent.click(button);
  fireEvent.click(screen.getByRole("menuitemradio", { name: "Extra high" }));
  expect(await screen.findByRole("button", { name: "Reasoning: Extra high" })).toBeVisible();
  expect(choose).toHaveBeenCalledWith({ model: "synthetic-fast", reasoning: "xhigh" });
});

it("keeps its menu to itself until it is opened, and closes it for a click elsewhere", async () => {
  install({
    GetAssistantStatus: async () => planStatus,
    ListAssistantModels: async () => [reasoningModel],
    ChooseAssistantModel: async () => {
      throw new Error("no");
    },
  });
  render(<AssistantRail open onClose={() => undefined} />);
  const button = await screen.findByRole("button", { name: "Reasoning: Automatic" });
  fireEvent.click(button);
  fireEvent.pointerDown(document.body);
  expect(screen.queryByRole("menu")).toBeNull();
  fireEvent.click(button);
  fireEvent.click(screen.getByRole("menuitemradio", { name: "Low" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("The level could not be changed.");
});

it("shows what testing found in place of the chat, and goes back to it", async () => {
  install({
    GetAssistantStatus: async () => ({ ...planStatus, model: "gpt-6.2-sol" }),
    ListAssistantModels: async () => [{ ...reasoningModel, slug: "gpt-6.2-sol" }],
  });
  render(<AssistantRail open onClose={() => undefined} />);
  const composer = await screen.findByRole("textbox", { name: "Message the assistant" });
  fireEvent.change(composer, { target: { value: "Half a question" } });
  fireEvent.click(await screen.findByRole("button", { name: "Reasoning: Automatic" }));
  fireEvent.click(screen.getByRole("menuitem", { name: "Help choosing" }));
  expect(screen.getByRole("region", { name: "Choosing a model and a level" })).toBeVisible();
  expect(screen.getByText(/^You use GPT-6.2-Sol, Low/)).toBeVisible();
  const back = screen.getByRole("button", { name: "Back to the chat" });
  expect(back).toHaveFocus();
  fireEvent.click(back);
  expect(screen.getByRole("textbox", { name: "Message the assistant" })).toHaveValue(
    "Half a question",
  );
});

// The card it replaces said "Thu Dec 24, 8:00 PM to 8:40 PM EST" and three
// reasons that are true of every suggestion.
it("puts a suggested time on one row, worded as the rest of the window words it", async () => {
  const at = (hours: number, minutes: number) => {
    const time = new Date();
    time.setDate(time.getDate() + 1);
    time.setHours(hours, minutes, 0, 0);
    return time.toISOString();
  };
  install({
    GetAssistantStatus: async () => planStatus,
    SendAssistantMessage: async () => ({
      ...reply("", "Tomorrow at noon fits."),
      result: "proposal_pending",
      proposals: [
        {
          proposalId: "proposal_01",
          action: "propose_move_task",
          status: "pending",
          title: "Read the lease",
          window: "the time in full",
          startAt: at(12, 0),
          endAt: at(12, 40),
          confidence: "Medium",
          reasonLabels: ["You are likely to be awake"],
          createdLabel: "Suggested",
          expiresLabel: "expires",
          expiresAt: "2099-01-01T00:00:00Z",
          decisionToken: "one-use-token",
        },
      ],
    }),
  });
  render(<AssistantRail open onClose={() => undefined} />);
  const composer = await screen.findByRole("textbox", { name: "Message the assistant" });
  fireEvent.change(composer, { target: { value: "Move the lease to tomorrow" } });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  const row = (await screen.findByText("Read the lease")).closest("li");
  expect(row).toHaveTextContent("Read the leaseTomorrow 12:00 – 12:40 PMAcceptDecline");
  expect(screen.queryByText("You are likely to be awake")).toBeNull();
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
  expect(await screen.findByRole("link", { name: "Sign in to ChatGPT" })).toHaveAttribute(
    "href",
    "#/settings/sync",
  );
  expect(screen.queryByRole("button", { name: "ChatGPT plan" })).toBeNull();
  // Examples are offered only where they can be answered.
  expect(screen.queryByRole("button", { name: "When is my next free stretch?" })).toBeNull();
});

// Without a server there is nothing to write to.
it("offers no message box until a server is connected", async () => {
  install({
    GetAssistantStatus: async () => ({
      enabled: false,
      configured: false,
      message: "The assistant runs on your own server. Connect it under Settings › Sync to start.",
    }),
  });
  render(<AssistantRail open onClose={() => undefined} />);
  expect(await screen.findByRole("link", { name: "Settings › Sync" })).toHaveAttribute(
    "href",
    "#/settings/sync",
  );
  expect(screen.queryByRole("textbox")).toBeNull();
});

// A reply does not say what a sign-in still needs, so the box keeps it.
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
  expect(await screen.findByRole("link", { name: "Choose a model" })).toBeVisible();
  fireEvent.change(screen.getByRole("textbox", { name: "Message the assistant" }), {
    target: { value: "Find 90 minutes for paperwork" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  expect(
    await screen.findByText("Choose a model for the assistant under Settings › Sync."),
  ).toBeVisible();
  expect(screen.getByRole("link", { name: "Choose a model" })).toBeVisible();
});

it("reads the status again when the sign-in changes in Settings", async () => {
  let status: Record<string, unknown> = {
    ...planStatus,
    configured: false,
    problem: "sign_in_needed",
  };
  install({ GetAssistantStatus: async () => status });
  render(<AssistantRail open onClose={() => undefined} />);
  await screen.findByRole("link", { name: "Sign in to ChatGPT" });
  status = planStatus;
  window.dispatchEvent(new Event("zeitboard:assistant-connection-changed"));
  expect(await screen.findByRole("button", { name: "ChatGPT plan" })).toBeVisible();
});
