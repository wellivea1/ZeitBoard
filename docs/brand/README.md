# ZeitBoard's mark and name

Why they look as they do is in [ADR-0087](../decisions/0087-a-weave-and-a-held-i.md).

| File | For |
|---|---|
| `logo.svg`, `logo-on-dark.svg` | The mark and the name side by side |
| `logo-stacked.svg`, `logo-stacked-on-dark.svg` | The mark over the name |
| `icon.svg` | An app icon of 32 pixels or more |
| `icon-small.svg` | An app icon of 24 pixels or fewer |
| `mark.svg`, `mark-on-dark.svg` | The mark with no tile behind it |
| `mark-one-colour.svg` | Print and stamps in a single colour |
| `name.svg`, `name-on-dark.svg` | The name, taller than about 40 pixels |
| `name-small.svg`, `name-small-on-dark.svg` | The name in a heading |

- **Drawn by the script:** `icon`, `icon-small` and the three `mark` files, with the icons of both apps. Change the
  shape in `scripts/make-icons.mjs`, then run `node scripts/make-icons.mjs`. The `logo` files hold a copy of the
  mark and have to be changed with it.
- **Drawn once, by hand:** the name. Its letters are Newsreader's, turned into outlines, with the arc and the dot
  added. Newsreader is under the SIL Open Font License, which allows this.
- **Room around it:** leave at least the width of one thread, a quarter of the mark, on every side.
