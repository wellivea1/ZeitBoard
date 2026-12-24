# What is left, and what each step needs

Every planned function is built, and the software of every milestone is done. What remains is
evidence and decisions, and they need things only the owner has: their own computer and phone, a
clean machine, the release signing key, a reviewer who did not write the portal, people for the
pilot, a ChatGPT account, and the owner's own decisions. Each step below says what it needs, what
to do, what passing looks like, and where the result is recorded. None of it is started without the
owner.

The completion plan's "Where the completion goal stands" keeps the overall picture; this is the
how. The real-life tests of setting ZeitBoard up are in [`setup-plan.md`](setup-plan.md#real-life-tests).

## 1. Sign-in, sleep and wake on the owner's computer (C1)

**Needs:** the owner's Windows computer, and their agreement that ZeitBoard may register itself to
start at sign-in (the `ZeitBoard` value in the current user's Run key, ADR-0043) and that the
computer may be put to sleep.

1. In Settings › This computer, under Starting and closing, tick **Start when I sign in**. **Start
   with the window hidden** is ticked with it, and no line says that another copy starts.
2. Tick **Record when this computer is in use** in the same tab, if it is not ticked already.
3. Sign out and sign in again. **Passes** if ZeitBoard starts in the tray with no window. Windows
   may delay startup apps; note how long it took. If it does not start, Windows Settings › Apps ›
   Startup says whether Windows disabled it.
4. Put the computer to sleep for at least fifteen minutes, then wake it. **Passes** if Data Sources
   says desktop activity is on again, Home's forecast is current rather than stale, and what
   **Export** saves (Settings › This computer, beside Recorded so far) shows the computer suspended
   and resumed at those times.
5. Close the window, then choose Quit from the tray. **Passes** if the window hid at the close, and
   a later export of the activity records shows a shutdown at the moment of quitting.
6. To undo, untick **Start when I sign in**.

**Record:** a dated section in `verification.md`; C1's native evidence is then done.

## 2. The setup file on a computer that is not a developer's (C8)

**Needs:** a Windows 11 computer or account that has never seen ZeitBoard, and its owner.

Installing, updating, removing and the server as a service are tried on a clean Windows with every change
(`tools/internal/trysetup`). What that cannot show is a person and a real network:

1. Take the file from where people will: the download page, in a browser. **Passes** if Windows lets it run.
   Unsigned, it does not where Smart App Control is on, and warns where it is not.
2. Go through tests 1 to 8 of [`setup-plan.md`](setup-plan.md#real-life-tests).
3. Choose **Only the server** on a computer that stays on, and connect a computer and a phone to it. Restart it.
   **Passes** if both catch up by themselves with nobody signed in there.
4. Update from one release to the next. **Passes** if ZeitBoard closes, opens again, and nothing recorded is
   missing.

**Linux.** The AppImage is offered for download only after this, on a real computer with GNOME and on one with
KDE, one of them Ubuntu:

1. Take the file from the download page and open it from the file manager. **Passes** if it opens and offers to
   add itself. Note what the desktop asks first.
2. Go through tests 1 to 8 of the same table.
3. Close the window. **Passes** if the icon stands beside the clock, or if ZeitBoard says that it goes on and
   opening it again brings the window back.
4. Tick **Start when I sign in**, sign out and in again, then put the computer to sleep and wake it. **Passes** if
   ZeitBoard is there without a window, and the phone reaches it.
5. Update it and remove it. **Passes** if the menu entry follows and goes.

**Record:** a dated section in `verification.md`.

## 3. The signatures (C8)

**Needs:** the owner. ZeitBoard never creates or chooses a key.

- **The phone app.** A keystore and its alias, made once and kept for good: Android accepts an update only with
  the same key. Keep two copies apart from each other. For the release build they go into the repository's
  environment `release`, as the secrets `ZEITBOARD_KEYSTORE_BASE64` (the file, from `base64 -w0`),
  `ZEITBOARD_KEYSTORE_PASS`, `ZEITBOARD_KEY_ALIAS` and `ZEITBOARD_KEY_PASS`; have the environment ask you each
  time. **Passes** if the release job's `apksigner verify` accepts the APK. The app's permanent name is decided
  before the first release, because it cannot change afterwards.
- **The Windows programs.** A certificate from a provider Windows trusts, with an RSA key, which is the only kind
  Smart App Control accepts. The build signs each of them, ZeitBoard, its helper, the server, both setup files and
  the uninstallers, with whatever program `ZEITBOARD_SIGN` names: it is given one file and signs it. For the release
  build that is a variable of the repository, and the steps the provider's program needs go before "Make it" in
  `ci.yml`. **Passes** if the setup file runs in a new Windows Sandbox, where Smart App Control is on.

**Record:** who holds the keys and where, but never a key or password, in `verification.md`.

## 4. An independent review of the portal (C5)

**Needs:** a reviewer who did not write the portal.

Give them `portal-design.md`, `threat-model.md`, `privacy.md`, the TLS and reverse-proxy runbook in
`self-hosting.md`, and the code with its tests: `apps/server/internal/portal`, the public side, and
`apps/server/internal/portalbridge`, which decides what the public side may see (its leak tests are
in `leak_test.go`). Their task is item 6 of the exposure gate in `portal-design.md` section 12: find
every high- and medium-severity issue, and see each resolved.

The portal stays off (`portal.enabled` is false) until the whole gate passes. Turning it on is then
the owner's decision, not part of the review.

**Record:** the findings and their resolutions in the completion plan, under C5.

## 5. The private pilot (C1, C8)

**Needs:** the owner's own phone and computer in daily use for 30 to 60 days, and anyone else the
owner chooses to include.

Measure what the completion plan's "What counts as finished" lists: passive coverage and manual
burden, sync latency, stale-output incidents, forecast error, coverage and width by horizon, task
acceptance and completion, and CPU, memory, battery and storage cost. A synthetic run cannot stand
in for any of it.

**Record:** a pilot report, from which the release decision follows.

## 6. The assistant on a real ChatGPT plan (ADR-0066)

**Needs:**
- the owner's ChatGPT account, on a plan that includes it: OpenAI names Go, Plus, Pro and Business;
- a computer that can reach `auth.openai.com` and `api.openai.com`.

Every other part of the sign-in was checked against a stand-in; only a real account shows OpenAI's
side.

1. In the setup, or in Settings › Assistant, choose **Continue with ChatGPT**, sign in in the browser, and
   allow ZeitBoard to use the plan. **Passes** if:
   - the row shows the account, and the one under it a model;
   - "You're using your ChatGPT plan." is shown once.
2. In the assistant rail, ask "What's my next good window?". **Passes** if:
   - it answers;
   - the menu in its message box names the plan;
   - ChatGPT's usage settings show the use.
3. Start ZeitBoard again and ask again. **Passes** if it answers without signing in again, so the
   refresh token was kept and renewed.
4. Choose **Disconnect**. **Passes** if:
   - the row offers **Continue with ChatGPT** again;
   - ChatGPT's settings no longer list ZeitBoard.
5. Optionally, sign in and refuse the plan when ChatGPT asks. **Passes** if the row says the plan
   was not shared, and nothing is kept.
6. Before disconnecting, ask the 86 questions of [`assistant-evaluation.md`](assistant-evaluation.md).
   **Passes** if every answer has been read and each fault has been fixed or written down there.

**Record:** a dated section in `verification.md`; then the ChatGPT row of the completion plan's
planned functions is done.

## 7. Three decisions

- **The development-tool advisories.** `npm audit` lists twelve as of 2026-10-24, up from nine,
  all in the tooling that builds, lints and tests the window. None ships in the app
  (`code-quality-review-2026-10-24.md`, Dependencies). Fixing them means downloading newer tooling.
  The owner either allows that, after which the web checks are run again, or accepts them as
  development-only.
- **The ChatGPT mark.** OpenAI's guidelines show the ChatGPT mark on its sign-in button. The mark
  is in OpenAI's DevKit (`assets/`), and adding it is a download. The owner either allows it, or
  the button keeps its words alone.
- **The release disposition.** Once the checks above are in, the owner records in the completion
  plan whether ZeitBoard is released, how, and to whom.
