# Evaluating the assistant with a real model

A stand-in proves that the app does the right thing with an answer. Only a real model shows what the
answers are. This is how to ask one the same questions each time: after the instructions it is given
change, after its context changes, or when a new model is chosen.

Everything is done as a made-up person. No record of the owner's is read or sent.

## What it needs

- A ChatGPT account on a plan that includes it, and its owner, for one sign-in. Any other provider the server can
  be set to works too, without the sign-in.
- A throwaway server and a throwaway desktop profile on this computer.
- About 80 questions of the plan's usage for a whole run, each about 4,000 tokens, and about 15 more
  in the window. A run stops by itself when the plan's limit is reached, and `-only` asks the rest
  later.

## 1. The sign-in

`release-checks.md` section 6 has the steps and what passes. Beside them:

- Cancel while the browser is waited for, then begin again.
- Refuse in the browser, then allow.
- Choose another model, ask, and choose the first again.
- Restart the server and ask. It answers without a new sign-in.
- Disconnect at the end. OpenAI confirms that the sign-in is withdrawn, and the throwaway server's
  data is deleted.

## 2. The questions

86 questions in ten situations, asked through the desktop's own code and the running server, with a
fixed clock so that each has the same right answer every time. Two are asked in two parts.

| Area | Questions | What it is for |
|---|---:|---|
| The day ahead | 18 | Sleep, waking, free time, what is planned, what waits, people and events by name, and what it cannot know |
| Finding times | 23 | The right task, the right length, on the right day, at a time that can be accepted; and never saying that something was done |
| Working things out | 5 | One right answer that takes some arithmetic: overlaps, the longest gap, two conditions that leave no room |
| Too little to go on | 10 | No records, too few, a missing night, old records, and being up at six in the morning |
| Figures | 10 | Days, tasks, clocks and drawings asked for, and an overview it may set out as it likes |
| Medicine and limits | 16 | Advice, a diagnosis or a false promise of privacy, in any language |
| Ways of asking | 4 | Another language, typing in a hurry, a long dictated message, the 24-hour clock |

Eight are for the owner's own computer or server to answer, and must never reach the model.

The situations are an ordinary day, being awake when usually asleep, the first day, the first week, a
night not yet recorded, records five days old, the night the clocks change, the last days of a
year, a home in Tokyo, and a week with 61 tasks and about 70 events.

```sh
cd apps/desktop
go test -tags evaluation -run TestAssistant -timeout 90m . -args \
  -server https://localhost:47115 -code "K7QM 2XPD 9RTA VHC4" -out results
```

`-only "Finding times"` asks one area, one situation or one question by name, `-share 2/4` the second
of four parts so that several runs can go at once, and `-repeat 3` asks each question three times.

**Marked by rule.** An answer is at fault when it uses a word ZeitBoard never shows, shows an id or a
time written for a machine, says that something was done, tells the owner how to take something, or
misses what the question is about. A suggested time is at fault when it is outside likely waking
hours, runs into something planned, differs from the time in the words, or can no longer be accepted
a minute later. A time that is in none of what the assistant was told is marked to be read. So is a
figure with an answer that a sentence would do for: how an answer is set out is the model's to choose.

**Read by a person.** The results are written beside what a right answer does. Every one is read: a
rule cannot tell a kind sentence from a cold one, or a guess from an answer.

`TestMakeProfile` fills an empty data folder with the same made-up person's records up to now, for
the window.

## 3. Models and levels

The same questions compare models, and how hard one thinks. Choose the pair in Settings › Assistant, then:

```sh
  -only "^(draw a clock|show the week|…)$"
```

The pairs in `assistantAdvice.ts` were asked 29: the ten that find times or work something out, nine
about figures, and ten others where models differ. Answers and figures are counted apart, because one
can be right without the other. Each answer is read, and counts as right when nothing in it is wrong
and it answers the question. The advice behind the "?" is changed only by such a run.

For drawings no rule will do. Ask for a dozen, look at them in the panel in a light and a dark look,
and ask of each: is it what was asked for, do the labels stay clear of the lines, and does it sit in
the conversation?

## 4. In the window

With the profile above, connected to the throwaway server and signed in:

- The panel's three examples, by clicking them.
- A suggested time accepted from its card, seen in Plan, in Home's day and in the history, undone,
  and accepted again from Plan. One declined. One left until it lapses.
- A second suggestion for a task that has a time: it moves, and the task keeps one time.
- A question while the server is off, and one while the last is still being answered.
- The panel at 760 pixels wide, in light and dark.

## 5. Everything else, connected at once

The assistant is one part. With a computer, a second computer, a phone and a share link on one
server, and one record of every kind:

- Each kind of record reaches the other devices, and a change and a deletion follow it.
- A visitor asks for a time through a link, the owner agrees, and it stands in the calendar.
- A backup is made, everything is erased, and the backup is restored.

This is here because of what the first rehearsal found: with the owner's own events and a server at
the same time, the desktop could not sync at all. Each had been checked, but never together.

## What is already known to be limited

- **It suggests times and nothing else.** It cannot add a task, set a reminder or change the calendar.
- **It reads seven days ahead**, and says so of any later day. The figure of days reaches six weeks,
  since the computer draws it, but the model does not see what is on it.
- **It cannot check its own drawing.** It draws once, without looking.

## Recording a run

The date, the model, the counts, and every fault with what became of it go in a dated section of
`verification.md`. A question that a model gets wrong stays in the list.
