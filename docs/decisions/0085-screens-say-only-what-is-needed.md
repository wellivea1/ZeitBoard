# ADR 0085: Screens say only what is needed

- Status: accepted
- Date: 2026-12-23
- Builds on [ADR-0081](0081-screens-speak-to-the-person-reading.md),
  [ADR-0082](0082-an-assistant-that-shows-as-well-as-says.md) and
  [ADR-0083](0083-how-hard-the-assistant-thinks.md).
- Asked for by the owner on 2026-12-23: "The assistant UI is getting too busy", and "Remove excess
  prose leaking into/flooding the UI like 'It suggests, and you decide.' wherever you see it in the
  app."

## Context

ADR-0081 settled which words a screen uses, and not how many. Pages opened on a sentence about
themselves. Ten notes explained the page they stood on. Hints repeated the label above them, and
every suggestion said that the person was likely to be awake and free, which is what makes it a
suggestion.

The assistant's panel had seven bands around a conversation: a header with a state, tabs, a link to
the decisions, the message box, the level, the plan, and a disclaimer. At the size the window opens
at, it lay over the page and covered its buttons.

## Decision

1. **A sentence stays if the reader needs it to act or to choose.** It says something they cannot
   see, what went wrong, or, before a choice, what that choice sends, shares or deletes. One that
   repeats a label, says what a page is for, explains how ZeitBoard works or reassures is left out.
2. **What someone may want once is behind a "?" or a fold, on the thing it explains**: how the
   forecast is made, what testing found of the models, how to bring in a paper chart or Google's
   export.
3. **What is true of every row is said on none.** The reasons under a suggested time are in the Week
   board's inspector. A row says what differs: the task, the time, and where it falls in the day.
4. **The assistant's panel is its name, the conversation and one box.** One menu in the box holds
   the levels, the test results, and "Using ChatGPT plan" with Manage usage, as OpenAI's own example
   has it. The Suggestions tab and the Decisions link are gone: Plan holds the same queue. A
   suggested time is one row with Accept and Decline. What the assistant still needs is a link where
   the menu would be.
5. **The panel stands beside the page from 1080 pixels**, which is less than the window opens at.
6. **Every field and tick box has one look**, set once. Pages that set none showed the browser's
   own.

What is said before a choice stays: before signing in to ChatGPT, making a share link, recording
activity, writing to a calendar, encrypting the files, and deleting anything.

## Consequences

- One closable note is left, Home's list of what else to set up. Settings lists hidden notes only
  when there are some.
- "ZeitBoard does not check doses, or medications against each other" is said where a medication is
  added. On the phone, that it is not a medical device is under Settings › Privacy.
- A suggestion from the server carries its instants, so the window can say "Tomorrow 8:00 – 8:40
  PM".
- No test can tell a needed sentence from one that is not. Reading the screens is the check, as it
  is for ADR-0081's wording.
