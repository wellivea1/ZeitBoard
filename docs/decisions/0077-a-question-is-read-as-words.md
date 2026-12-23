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

## Update, 2026-12-23: what a rehearsal of 64 questions found

`docs/assistant-evaluation.md` asks the assistant the same questions each time. Rehearsing it against
a stand-in found these, which no model could have made up for:

- **A long title is meant as much as a short one.** "Find a time for my call" marked "Call the
  pharmacy" and not "Call the insurance company", because half of the first title's words were said
  and only a third of the second's. A task is now marked when no other title holds more of the words
  said, and a third of its own were, or as many as in the closest title.
- **The calendar does not wait for a forecast.** In the first week, and with old records, the
  assistant was told of no events, so "Do I have anything on Thursday?" could only be answered "no".
  The computer now always gives what is planned for the next eight days, and the model is told that it
  sees seven and is to say so of a later day.
- **Times are written on the clock the owner chose**, 12-hour or 24-hour, with the weekday. The
  computer sends which (`clock`), and the server's own sentences follow it too.
- **It knows where messages go.** Asked who can read the chat, a model that was not told would guess.
  It is now told that messages go to the owner's own server and from there to the service by name.
- **"Take it with care" is not advice about a medicine.** The screen on answers held "take it with"
  and threw the answer away. It now wants food, water or the like after it. ZeitBoard says "take it
  with care" itself, of a forecast on old records.
