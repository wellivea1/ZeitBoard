# ADR 0077: A question is read as words, and a task is known by them

- Status: accepted
- Date: 2026-12-22
- Builds on [ADR-0006](0006-agent-accessible-interface.md) and
  [ADR-0010](0010-assistant-backend-byok.md).
- Asked for by the owner on 2026-12-22, after an evaluation in which 16 of 27 everyday questions
  never reached the assistant.

## Context

ZeitBoard gives no medical advice, so a question that asks for a medical decision is refused before
any model reads it. The rules looked for fragments of text anywhere in the message. "What day *do I
have* free?" matched the question "do I have a disorder?", and "confir*med* for Friday" matched
"med ". "Take" was read as a medicine unless one of twenty other words was near it, so nobody could
take their kids to school. "When can I travel?" was answered from the list of rhythm markers.

The panel's own example, "Find 90 minutes for paperwork before Friday", could not work either. Titles
stay on the owner's computer, so the model saw tasks by length alone and guessed.

## Decision

1. **Terms are matched as whole words.** "Do I have" is a request for a diagnosis only when a
   condition follows it.
2. **"Take" is judged by what is taken.** Trains, calls, classes, days off, people and things taken
   somewhere are ordinary. What is not plainly ordinary is refused: "it", "two before bed", "my" and a
   word the rules do not know. So a medicine nobody listed still fails closed, as before.
3. **Fetching a medicine is an errand.** Picking up a prescription, or a call to a doctor about one,
   is something to find time for. "Get off my meds" is not.
4. **Fact questions about doses keep working**, and more ways of asking are understood: "Did I take
   my pill today?" used to be refused.
5. **A marker question asks about records.** Travel and illness are ordinary words, so on their own
   they are not a question about markers.
6. **Answers are screened by the same rules** on the way out.
7. **The owner's words say which task they mean.** The computer compares the message with the titles
   and marks the tasks that share its words (`mentioned`). No title is sent: the mark says only
   something about words the model is already reading. When two tasks fit, both are marked and the
   model asks.
8. **The two lists of questions are part of the tests** (`everyday_test.go`): about 75 that must get
   through, and about 60 that must not. A question found on the wrong side is added there first.

## Consequences

- The rules are longer than a list of words, and they are still rules: some ordinary questions about
  "my" and an unusual thing are refused. That is the side to be wrong on.
- The refusal itself is unchanged, word for word, on every surface.
