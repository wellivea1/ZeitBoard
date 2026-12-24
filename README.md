<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/logo-on-dark.svg">
    <img alt="ZeitBoard" src="docs/brand/logo.svg" width="460">
  </picture>
</h1>

<p align="center">
  <strong>A planner for people whose sleep moves around the clock</strong><br>
  Windows · Linux · Android
</p>

<p align="center">
  <a href="#what-it-tells-you">What it tells you</a> &nbsp;·&nbsp;
  <a href="#get-started">Get started</a> &nbsp;·&nbsp;
  <a href="#your-records-stay-with-you">Your records</a> &nbsp;·&nbsp;
  <a href="#questions">Questions</a> &nbsp;·&nbsp;
  <a href="#find-out-more">Find out more</a>
</p>

<br>

> *“Are you free on Thursday the 14th, around two?”*

With Non-24 (non-24-hour sleep-wake disorder), that is hard to answer. Sleep comes a little later every day, until it
has gone all the way round the clock. On the 14th, two in the afternoon may be the middle of your night.

**Fig. 1** &nbsp;*One week, with sleep an hour later each day*

```text
     8 PM    12 AM   4 AM    8 AM    12 PM
Mon  ······████████████████··················
Tue  ········████████████████················
Wed  ··········████████████████··············
Thu  ············████████████████············
Fri  ·············//▄▄▄▄▄▄▄▄▄▄▄▄▄▄//·········
Sat  ··············////▄▄▄▄▄▄▄▄▄▄▄▄////······
Sun  ···············//////▄▄▄▄▄▄▄▄▄▄//////···

     ██ slept      ▄▄ likely asleep
     // could go either way
```

ZeitBoard learns from your nights how your sleep moves, and shows when you will likely be awake: today, this week and in
the weeks ahead. Where it cannot tell, it says so. It plans around the sleep you have, and does not try to move you to
a 24-hour day.

**Fig. 2** &nbsp;*One morning on the computer and on the phone. The person is invented.*

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/home-dark.png">
  <img alt="ZeitBoard on a computer and on a phone. Both say that sleep is likely to begin between 3:40 and 5:15 PM today. The computer draws the next three days with tasks and events, the phone a dial of the last seven nights and the next 24 hours." src="docs/screenshots/home-light.png">
</picture>

## What it tells you

| You wonder | ZeitBoard |
| :--- | :--- |
| **When will I sleep today?** | *Home* says it in a sentence, with the next three days drawn under it. |
| **When can I see the dentist?** | *Weeks ahead* holds their opening hours against your likely waking hours, up to six weeks out. |
| **When do I get this done?** | Say how long it takes. It finds a time when you are likely awake and your calendar is free, and you <kbd>Accept</kbd> or <kbd>Decline</kbd>. |
| **Can I still ring Maya?** | Give people and places their hours, and see which of them you are awake for. |
| **Did I take it?** | Mark a dose <kbd>Taken</kbd> or <kbd>Skipped</kbd>, with a reminder if you want one. |
| **What do I show my doctor?** | *Log › Medications* makes a report to print: your nights as an actogram, the chart that sleep clinics use, with your doses beside them. |

**Fig. 3** &nbsp;*Weeks ahead, for a pharmacy open from nine to five. Hatched hours could go either way.*

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/weeks-ahead-dark.png">
    <img alt="Thirty days, one under the other. Likely sleep is a blue band that runs down and to the right, with hatched hours on both sides that grow wider. Boxes mark a pharmacy's opening hours, and beside each day stands which of them are likely waking hours." src="docs/screenshots/weeks-ahead-light.png" width="660">
  </picture>
</p>

- **Two buttons do the recording:** <kbd>I am going to sleep</kbd> and <kbd>I woke up</kbd>, on the computer and on the
  phone. A watch or sleep app can do it for you, through Android's Health Connect.
- **It goes easy on your eyes:** dark, pitch black, and amber for amber glasses. One setting turns the night look on before
  you are likely to sleep, whatever the sun is doing.
- **An assistant, if you want one.** Ask “What's my next good window?” and it answers in words, tables and small
  drawings. What it suggests waits for your yes.

## Get started

> [!NOTE]
> **There is no release yet.** ZeitBoard works, and its setup is tried on clean test computers with every change. Until
> the release, anyone signed in to GitHub can take the Windows and Linux files from the latest
> [automatic checks](https://github.com/wellivea1/ZeitBoard/actions/workflows/ci.yml). The phone app
> [has to be built](docs/development.md).

<!-- At the first release: take the note above out, and link the file names below to
     https://github.com/wellivea1/ZeitBoard/releases/latest/download/NAME -->

**1. Open one file.**

| On | use | and it |
| :--- | :--- | :--- |
| **Windows** 10 and 11 | `ZeitBoard-Setup.exe` | installs for you alone, without an administrator |
| **Linux**: Ubuntu 24.04, Debian 13, Fedora 40, and later | `ZeitBoard-x86_64.AppImage` | offers to add itself to your applications |
| **Android** 8 and later | the QR Code that ZeitBoard shows on the computer | downloads the app |

<details>
<summary>I have a computer that is always on</summary>
<br>

ZeitBoard brings its own server, which keeps your phone in step for as long as ZeitBoard runs. The server can also live
on a computer of its own, and the app on another: the Windows file asks what to install. A small Linux box or a
Raspberry Pi will do as well. See [A server of your own](docs/self-hosting.md).

</details>

**2. Go down the five rows on *Home*.** Any of them can wait.

| Row | What you do |
| :--- | :--- |
| **Your Android phone** | Scan one QR Code to get the app, and a second one to connect it. |
| **Nights you already have** | Drop in the file you got from Google or Fitbit, just as it came, or any table that says when you slept and woke. Nights on paper can be typed in. |
| **Your calendar** | Paste its private address. ZeitBoard says where Google, Outlook and iCloud keep it. |
| **The assistant** | Sign in to ChatGPT in your browser. |
| **This computer** | Let ZeitBoard start by itself, and tell you about new versions. |

**3. Let it learn.** The forecast appears with your seventh night. If your phone or a file has that many, it is there at
once.

## Your records stay with you

There is no account to make, and we run no service. Your records lie in a folder on your computer, and what leaves it is
for you to turn on:

| With | this leaves your computer | for |
| :--- | :--- | :--- |
| **your phone** | Nights, tasks, doses and the forecast, encrypted | the phone, over your own network |
| **a calendar** | Nothing. If you let ZeitBoard write to it, the tasks you accept and their times | the calendar's provider |
| **the assistant** | Your question, with times and lengths from your plan. No names, notes, doses or sleep records | OpenAI, on your ChatGPT plan |
| **news of new versions** | A question once a day, which says nothing about you | GitHub |

> [!TIP]
> **Settings › Your data** saves everything you have recorded in one file with a password. It is your backup, and the
> way to another computer.

## Before you rely on it

> [!IMPORTANT]
> ZeitBoard is not a medical device. It does not diagnose or treat anything, and gives no advice on medication, light,
> melatonin, food or exercise. It knows when you slept, not what your body clock says.

**“Likely” means four times in five.** ZeitBoard goes back over your own nights to see how far off its forecasts would
have been, and makes its ranges as wide as that takes.

**Where it stands:**

- [x] Forecast, planning, calendars, doses, assistant and backup
- [x] Setup on Windows and Linux, tried on clean test computers
- [ ] Setup by people who have never seen ZeitBoard, with real phones and a real Linux desktop
- [ ] An outside review of how devices join, and of the links that show others when you are likely awake. Those links
      stay off until then
- [ ] The first release

## Questions

<details>
<summary><b>What if my sleep moves earlier, or has no pattern at all?</b></summary>
<br>

ZeitBoard follows sleep in either direction. When nights are too far from your usual rhythm to look ahead from, it says
so, and how many more it needs, instead of guessing.

</details>

<details>
<summary><b>How good are the forecasts?</b></summary>
<br>

They have been measured on one person's real nights so far. Half of the time the next sleep began within about an hour
of what was forecast, and of the hours called likely waking time over the next three days, 98 in 100 were. Yours will
differ, so ZeitBoard measures itself on your own nights too, and *Weeks ahead* tells you the result.
[The numbers](docs/decisions/0084-a-forecast-at-the-persons-own-pace.md#measured-on-the-owners-nights) and
[how to repeat this](docs/owner-history-validation.md) with your own.

</details>

<details>
<summary><b>Do I need a phone, or ChatGPT?</b></summary>
<br>

Neither. The computer does everything by itself. The phone saves you the recording, and also works alone, as a log
without a forecast. The assistant needs a ChatGPT plan (Go, Plus, Pro or Business), or
[another provider](docs/self-hosting.md) on a server of your own.

</details>

<details>
<summary><b>Can I use it with a keyboard or a screen reader?</b></summary>
<br>

It is built for both: every control has a name, and every chart can be read out. Nobody who is blind has tried it yet,
though many people with Non-24 are. If something gets in your way, please
[say so](https://github.com/wellivea1/ZeitBoard/issues), and leave your health details out: everyone can read it there.
[More on accessibility](docs/accessibility.md).

</details>

<details>
<summary><b>Is there an app for the iPhone or the Mac?</b></summary>
<br>

Not in this version.

</details>

<details>
<summary><b>How do I get rid of it?</b></summary>
<br>

On Windows under Settings › Apps, like any other app. On Linux in ZeitBoard, under Settings › This computer. Your records
stay unless you tick the box that deletes them too.

</details>

## Find out more

| To | read |
| :--- | :--- |
| **use it** | [Installing, updating and removing](docs/install-update-design.md) · [A server of your own](docs/self-hosting.md) · [Accessibility](docs/accessibility.md) |
| **trust it** | [Privacy](docs/privacy.md) · [What could go wrong, and what is done about it](docs/threat-model.md) · [The format of a backup](docs/backup-format.md) |
| **change it** | [Development](docs/development.md) · [Architecture](docs/architecture.md) · [Conventions](AGENTS.md) · [Why things are as they are](docs/decisions) |
| **follow it** | [What is left before the release](docs/release-checks.md) · [What was tried, and how it went](docs/verification.md) · [Roadmap](docs/roadmap.md) |

## The mark

<table>
  <tr>
    <td width="130" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/brand/mark-on-dark.svg">
        <img alt="ZeitBoard's mark: rounded threads woven into a slope, the newest one red" src="docs/brand/mark.svg" width="96">
      </picture>
    </td>
    <td>
      It is a piece of twill, the weave of denim, and it is Fig. 1 again with the newest day on top, in red. Each day goes
      over two threads, and starts one thread further along than the day below it.<br><br>
      <em>Zeit</em> is German for time. The arc over its <em>i</em> is the sign in music for holding a note longer than
      it is written.
    </td>
  </tr>
</table>

---

ZeitBoard is free, under the [MIT licence](LICENSE).
