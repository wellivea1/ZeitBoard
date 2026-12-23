# ADR 0082: An assistant that shows as well as says

- Status: accepted
- Date: 2026-12-23
- Builds on [ADR-0010](0010-assistant-backend-byok.md),
  [ADR-0066](0066-the-assistant-through-the-owners-chatgpt-plan.md),
  [ADR-0077](0077-a-question-is-read-as-words.md) and [ADR-0079](0079-weeks-ahead.md).
- Asked for by the owner on 2026-12-23, watching a real model answer: "we need to make the assistant
  more than pure text", "ideally the model should be able to draw simple illustrations (for example,
  a clockface) when helpful", then "improve drawing quality and how it fits within the chat flow" and
  "make sure not to add rules that are too deterministic as to limit response flexibility".

## Context

A real model was asked 64 questions. It got the facts right and was hard to talk to. It forgot its
own question ("Which call?", "The longer one", "Do you mean the 2-hour task?"). It could not say
which event or person was meant, since it sees no names, and called tasks by their length. Dose
questions got "Medication 2 has set times". Longer answers were a block of text.

ChatGPT itself answers some questions with an interface made for the question. OpenAI
[describes how](https://openai.com/index/how-we-built-intelligent-ui/): the model writes markup and
JavaScript, a server compiles it, and a sandbox on the device runs it. It does not offer this to other
apps, and running a model's code beside health records is more than ZeitBoard should allow.

## Decision

1. **The last three exchanges go along with a message, for an hour.** Refusals, failures, what this
   computer answered itself, and anything about a medicine stay out. The server rebuilds the model's
   replies as it wrote them, with the time it suggested.
2. **A name is written here.** The model writes an id where a name belongs ("[task_1a2b] is suggested
   for 8 PM") and the owner's computer puts the name there. What goes back with the next message is
   the ids again. Events and people are matched with the owner's words as tasks are (ADR-0077).
3. **What was logged is answered here.** Questions about doses and noted disruptions are answered from
   this computer's records, by name, and nothing is sent.
4. **The model shapes the answer.** It writes Markdown, and the window sets out paragraphs, lists,
   tables, headings, bold and italics. It may add figures in any number and mix, and put each where it
   belongs with a line "[show 1]". A sentence is still an answer.
5. **There are three figures.**

   | Figure | The model says | ZeitBoard fills in |
   |---|---|---|
   | Days | from which day to which, and whose hours or which to outline | sleep, events and their names, as Plan › Weeks ahead draws them |
   | Tasks | which tasks | names and times, with buttons to accept, decline and undo |
   | Drawing | shapes, in SVG | ink, line, tone, type, size and place |

6. **A rule stops what is unsafe or untrue, and nothing else.** An answer is refused when it tells the
   owner how to take or change a medicine, labels in a drawing included. Its words are put right in one
   case, when they offer another time than the card beside them. How an answer looks, how long it is
   and what it shows are the model's to choose, guided by its instructions. An earlier version of this
   work allowed two figures, one of a kind, always under the words, and struck out list lines that a
   figure repeated. The answers were better without it.
7. **OpenAI holds the model to the shape of a reply**: `assistant-action.schema.json`, in the strict
   subset of JSON Schema. It is what to do, what to show and what to say, in that order, so that the
   words follow from the figure.
8. **A drawing is read, not run.** The server reads the model's SVG into marks from a short list:
   lines, curves, a few shapes, labels, groups, and a clock face whose hands ZeitBoard places. The
   window checks the marks again and draws them. No markup, address, style or script of a model's gets
   that far.
9. **ZeitBoard holds the pen.** Every line has one of two widths. Tones have names (soft, accent,
   bold, dash, tint, hatch, solid, paper) and take their colours from the look in use, so a drawing is
   right in all five. `paper` hides what is behind a shape, without which a cat on a bed is a tangle.
10. **A figure sits in the text.** A drawing is cropped to its ink. A small one stands beside the words
    and a wide one under them, with a line's room and no box.
11. **The owner can have words only.** Settings › Sync has the switch. Off, the model is told so and
    nothing it shows is passed on.
12. **What is known of a task is told in one place.** Its accepted time, its suggested time or why it
    has none stood in three lists joined by id, and a smaller model said that a task in the calendar
    had no time.
13. **The model may name when a task should begin** (`start_at`), where it was only able to give limits
    and got the earliest time inside them. The planner still says whether that time fits: likely awake,
    free, within the task's own limits. If it does not, the owner is told why in the server's words.
14. **A suggestion that already waits is shown, not described.** Asked for a time that the planner has
    suggested and the owner has not decided on, the answer has that task with its buttons.

## Considered

- **Running the model's code**, as OpenAI does. The most flexible, and the least fit for this app.
- **A fixed set of cards and no drawing.** Safe and plain. It cannot draw what nobody thought of,
  which is what was asked for.
- **Drawing in JSON shapes.** It says the same as the SVG in more words, and models know SVG.

## Consequences

- The shape and the instructions for figures add about 1,000 tokens to every question.
- A drawing is as good as the model's. `assistant-evaluation.md` measures figures apart from answers,
  and [ADR-0083](0083-how-hard-the-assistant-thinks.md) says what was found.
- Other providers are shown the shape instead of being held to it. A figure they get wrong is left
  out, and the answer stands without it.
- The phone has no assistant, so none of this is on it.
