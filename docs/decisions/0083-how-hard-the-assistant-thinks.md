# ADR 0083: How hard the assistant thinks

- Status: accepted
- Date: 2026-12-23
- Builds on [ADR-0066](0066-the-assistant-through-the-owners-chatgpt-plan.md) and
  [ADR-0082](0082-an-assistant-that-shows-as-well-as-says.md).
- Asked for by the owner on 2026-12-23: "What reasoning level does it choose? We should expose this
  setting. Evaluate whether it should be one set reasoning level or should it depend on the task", with
  "tested recommendations that are viewable when clicking a corner '?' button in settings and chat".

## Context

ZeitBoard asked for no level, so each model ran at OpenAI's default. GPT-6.2-Sol reported that it had
run at `medium`. OpenAI's plan documentation does not say whether an app may choose a level. It may:
`low`, `medium`, `high`, `xhigh` and `max` were accepted, and `ultra`, which the model list also
offers, was refused.

A level could follow the task. Nothing in ZeitBoard but the chat asks a model: the forecast, the
planner, reminders and notifications are all worked out by its own code. That leaves the kind of
question.

## Measured

Twenty-nine questions for each pair, every answer read against the facts it was given: twenty to be
answered and nine to be shown something. `high` was asked the hardest six of the twenty and the nine,
`max` the six.

| Model and level | Answers right | Figures right | Middle time | Longest |
|---|---:|---:|---:|---:|
| GPT-6.2-Sol, low | 20 of 20 | 9 of 9 | 5 s | 11 s |
| GPT-6.2-Sol, medium | 20 of 20 | 9 of 9 | 5 s | 11 s |
| GPT-6.2-Sol, high | 6 of 6 | 9 of 9 | 10 s | 15 s |
| GPT-6.2-Sol, max | 6 of 6 | not asked | 67 s | 192 s |
| GPT-6.3-Astra, low | 20 of 20 | 9 of 9 | 6 s | 15 s |
| GPT-6.1 Terra, low | 20 of 20 | 9 of 9 | 3 s | 36 s |
| GPT-6-Luna, medium | 15 of 20 | 8 of 9 | 3 s | 8 s |
| GPT-6-Luna, low | 14 of 20 | 7 of 9 | 3 s | 10 s |

At `low`, GPT-6.2-Sol hardly thinks before it answers: 54 tokens of thinking over 73 questions. What a
question here needs is in the facts that go with it.

## Decision

1. **One level, chosen by the owner**, beside the model in Settings › Sync and under the message box.
   It is one setting in two places, kept on the server with the model, so it holds on every computer.
2. **"Automatic" is `low`.** GPT-6.2-Sol did no better at any higher level, and is as quick at this one
   as at any. A level does not make up for a model either: GPT-6-Luna got one more of each right at
   `medium` and still got days and times wrong. The choice reads "Automatic (Low)", so that nobody has to
   guess what it is.
3. **It does not depend on the question.** The hardest questions, several limits at once or hours to add
   up, went as well at `low` as at `max`, and the figures as well as at `high`. A rule that chose a level
   from the question would add a guess for nothing that could be measured.
4. **The levels offered are the chosen model's**, from ChatGPT's list, without those a request may not
   name. Changing the model keeps the level if the new one has it, and goes back to Automatic if not.
   A level refused later is left out and the question asked again.
5. **An answer may take as long as its level needs**: a minute, two at `xhigh` and five at `max`. After
   eight seconds the panel says that it is still thinking. **Stop** ends it, and OpenAI is no longer
   asked.
6. **A "?" says what testing found**, in the corner of the panel and of the settings card: the model and
   level in use first, then every pair tested, with answers and figures counted apart. A pair that was
   not tested is said not to be. The numbers are in `assistantAdvice.ts`, and change when the
   evaluation is run again.

## Consequences

- The advice ages. It gives its date, and new models have no line until they are tested.
- A provider reached with an API key keeps its own default. Choosing a level is offered only where
  ChatGPT's list says which there are.
