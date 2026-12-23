# ADR 0087: The mark is a weave, and the name holds its i

- Status: accepted
- Date: 2026-12-23
- Chosen by the owner on 2026-12-23 from a panel of drawings: a rounded weave for the mark, and an upright
  name with an arc over its i.

## Context

ZeitBoard had no mark of its own. The computer app's icon was the W that Wails gives every new project, its
tray had Windows' general one, and the phone had a blue square with a ring. The name was typed in the app's
italic, which the owner was unsure of.

## Decision

1. **The mark is a piece of twill.** The days run across, and the threads of the week run down. A day goes over
   two threads and starts one thread further along than the day below it, as sleep does in a rhythm longer than
   24 hours. The newest day is on top, in red. Weavers call this slope a Z.
2. **The name is drawn, and upright.** An arc over a dot is music's sign for holding a note longer than it is
   written. Here it is over the i of Zeit, which is time. The letters are Newsreader's.
3. **One description draws every icon.** `scripts/make-icons.mjs` holds the weave's shape and writes the files
   for Windows, the tray, the phone and `docs/brand`. `npm run lint` fails when one no longer matches.
4. **Small sizes have drawings of their own.** Up to 24 pixels there are three days and three threads, so that a
   thread stays wide enough to see. Each size for Windows is drawn on whole pixels, and the name has sturdier
   letters for a heading.
5. **The icon is on navy** (`#1B2740`), which shows on a light and on a dark taskbar and does not glare at
   night. On a page the mark takes the theme's own colours.

## Consequences

- Windows takes an icon only as pixels, so `appicon.png` and `icon.ico` are kept beside the vectors they are
  drawn from. Everything else is a vector.
- There is no moon and no clock in it. This sleep does not follow the night, and a 24-hour clock is the very
  thing it does not follow.
- A mark that looked like another company's was dropped wherever one was noticed, and so was a lone, heavy Z,
  which can be read as a symbol of war. No trademark register has been searched.
- The pages people open from a share link show no mark, as before.
