<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/logo-on-dark.svg">
    <img alt="ZeitBoard" src="docs/brand/logo.svg" width="360">
  </picture>
</h1>

**ZeitBoard** is a sleep tracker and planner for people with non-24-hour sleep-wake disorder (Non-24).
It uses your sleep history to forecast when you’re likely to be awake, so you can plan appointments,
calls, and tasks around a changing sleep schedule.

ZeitBoard runs on Windows and Linux, with an optional Android companion app.
You can use the desktop app without an account.

**Pre-release** · [Try a test build](#getting-started) · [Build from source](docs/development.md) · [Report an issue](https://github.com/wellivea1/ZeitBoard/issues)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/home-dark.png">
  <img alt="The desktop and Android apps show the same forecast. Sleep is likely to begin between 3:40 and 5:15 p.m. The desktop suggests calling the pharmacy at 9 a.m." src="docs/screenshots/home-light.png">
</picture>

*The next three days on desktop and today’s forecast on Android. Both use sample data.*

## Features

- **Sleep forecasts.** See when you’re likely to be asleep or awake and where the forecast is uncertain.
- **Task scheduling.** Enter how long a task takes. ZeitBoard suggests times when you’re likely to be awake
  and your calendar is free. You choose which suggestions to accept.
- **Appointments and calls.** Compare your forecast with business hours or a friend’s availability.
- **Medication tracking.** Set reminders, log doses, and print a report showing your sleep and medication history together.
- **Optional assistant.** Ask questions about your schedule and review suggested changes before applying them.

### Planning ahead

In **Plan → Weeks ahead**, you can compare the same time on different days. In this example, the pharmacy
is open from 9 to 5 every weekday. At 10 a.m. on December 28, you’re likely to be awake. A week later,
10 a.m. falls in the uncertain part of the forecast. **Noon looks good on both Mondays.**

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/weeks-ahead-dark.png">
    <img alt="Likely waking hours overlap with pharmacy hours from 9 a.m. to 5 p.m. on December 28 and 11 a.m. to 5 p.m. on January 4. By January 11, the whole workday is uncertain." src="docs/screenshots/weeks-ahead-light.png" width="740">
  </picture>
</p>

*Each row is one day. Outlined boxes show pharmacy hours. Blue means likely asleep. Stripes mark uncertain times.*

## Getting started

ZeitBoard hasn’t had its first release yet. To try a desktop build, sign in to GitHub, open
[the checks for `main`](https://github.com/wellivea1/ZeitBoard/actions/workflows/ci.yml?query=branch%3Amain),
and select the latest successful run. Under **Artifacts**, download and unzip the archive for your system.

| Platform | Archive | Installation |
| --- | --- | --- |
| Windows 10 or 11 | `ZeitBoard-Setup` | Run `ZeitBoard-Setup.exe`. |
| Linux (x86-64) | `ZeitBoard-AppImage` | In the file’s properties, allow `ZeitBoard-x86_64.AppImage` to run as a program. Then open it. |

<details>
<summary><strong>Android setup</strong></summary>

Until the first release, [build and install the Android app from source](docs/development.md#everyday-commands).
The download QR code won’t work yet.

You can use the phone as a standalone sleep log. To see forecasts on your phone, open **Your Android phone**
on the computer and select **The app is on my phone**. On Android, choose **Connect to my computer** and
scan the pairing QR code.

</details>

### Your first forecast

- **Import your history.** On **Home**, open **Nights you already have** to import a Google Health or Fitbit
  export, upload a spreadsheet, or enter past sleep and wake times by hand.
- **Record as you go.** Tap **I am going to sleep** at bedtime and **I woke up** when you get up.
- **Use a watch or sleep app.** On Android, connect a compatible app through Health Connect.

ZeitBoard needs **at least seven nights of sleep** to make a forecast. Imported nights count.
After a long gap or a sudden change in your sleep pattern, it may need more recent records.

## Forecast accuracy

ZeitBoard uses your sleep history to estimate how much your sleep and wake times might vary.
The farther ahead you plan, the less certain the forecast usually becomes.

So far, we’ve tested the forecast using real sleep records from **one person**. The typical error in predicting
when they’d fall asleep was about an hour for the next sleep and just over two hours for the seventh. [See the results and limitations](docs/decisions/0084-a-forecast-at-the-persons-own-pace.md#measured-on-the-owners-nights).

ZeitBoard is a planning tool. It doesn’t measure your body clock directly, diagnose sleep disorders, or recommend treatment.

## Privacy

ZeitBoard stores your records on your computer. The project runs no cloud service and collects no telemetry.
You choose which connections to enable.

- **Device sync** uses the server built into the desktop app or [a server you run yourself](docs/self-hosting.md).
- **Calendars** are read-only by default. If you enable writing, your provider receives details of the tasks
  you accept, including their titles and scheduled times.
- **The assistant** can send your question, recent conversation, and selected details from your plan
  to your chosen provider. ZeitBoard doesn’t include your sleep or medication logs.
- **Update checks** contact GitHub.

To create a password-protected backup or move your records to another computer, open **Settings → Your data**.

## Help and development

- [Installation, updates, and removal](docs/install-update-design.md) · [Accessibility](docs/accessibility.md) · [Privacy](docs/privacy.md)
- [Development guide](docs/development.md) · [Architecture](docs/architecture.md) · [Design decisions](docs/decisions)
- [Test results](docs/verification.md) · [Release checklist](docs/release-checks.md) · [Roadmap](docs/roadmap.md)

To report a bug or request a feature, [open an issue](https://github.com/wellivea1/ZeitBoard/issues).
Issues are public, so please leave out personal health information.

ZeitBoard is free and open source under the [MIT License](LICENSE).
