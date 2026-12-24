# Privacy

> **Architecture: connected, self-hosted, BYOK**
> ([ADR-0007](decisions/0007-connected-cloud-architecture.md) +
> [ADR-0008](decisions/0008-self-hostable-backend-byok-llm.md)). The backend is **entirely
> self-hostable** (the project operates no service and collects no telemetry); the user's data syncs
> to _their own_ instance, and the assistant LLM is **bring-your-own-key**. The Milestone 1 sync
> path, Milestone 2 BYOK assistant backend, Milestone 3 server-side read projections, and the
> Milestone 4 local MCP connector are implemented, and so is packaging for Claude (ADR-0061). Not
> legal advice.

## Commitments

- **Self-hostable, user-controlled.** The backend is entirely self-hostable; the project
  runs no service and collects no telemetry. The operator of an instance controls the
  data and is its data controller.
- **Bring-your-own LLM.** The assistant uses the user's own provider key (OpenCode Zen /
  OpenRouter / OpenAI / Anthropic, modeled on OpenCode), the user's own ChatGPT plan through a
  sign-in (ADR-0066, below), or a model the user runs themselves behind an OpenAI-compatible
  endpoint, in which case the context stays on their machines. The project ships no keys; only
  minimized, redacted context is sent, to the provider the user chose and discloses — that
  provider relationship and its terms are the user's. Context crosses a network only over HTTPS.
- No advertising, data brokerage, or third-party tracking SDKs.
- User-controlled acquisition, correction, export, sharing, and deletion.
- Data minimization at collection, storage, logging, projection, and testing.
- Encryption in transit (TLS) and at rest on the instance; BYOK credentials in a secret
  store, never logged.
- Explicit consent and least privilege for every platform permission and data source.
- **Legal scope: US / North Carolina** — honest representations (NC UDAP) and
  breach-notification awareness (NC Identity Theft Protection Act) for instance
  operators. Compliance outside the US/NC is the user's responsibility.

## Collection defaults

The desktop runs on the user's manually entered sleep data and shows an honest
empty state until entries exist; synthetic data appears only in clearly labeled
sample mode. Local sleep-file import reads only the JSON or CSV the user
explicitly selects; it does not scan arbitrary folders or upload the file.
Calendar import likewise reads only an owner-selected ICS file, an explicitly
entered CalDAV collection, or a calendar's private address that the owner pastes
(ADR-0062). Importing is read-only, bounded, and device-side. A private address is
a secret: anyone holding it can read that calendar. ZeitBoard keeps it in the
owner-protected local database, shows only its host, sends it only to its own
provider over HTTPS, never syncs, exports or logs it, and erases it with the
calendar. It is read every hour while ZeitBoard runs. A Google or Microsoft
account is read only after the owner signs in to it in their own browser,
through an app the owner registers with the provider (ADR-0064): ZeitBoard ships
no credentials of its own and no service sits between the owner and the
provider. It asks only to read calendars. The refresh token, and the client ID
and secret it was issued to, are kept in the owner-protected local database,
sent only to that provider, never shown, synced, exported or logged, and erased
with the account, which Google is then asked to revoke. Access tokens are held
in memory only. Calendars brought in from an account are read every hour while
ZeitBoard runs. The
import password is used for one request and cleared; it is never persisted.
Stored collection endpoints are sanitized to exclude credentials and query
secrets. Writing accepted times to a CalDAV calendar is off unless the owner
turns it on for one imported calendar (ADR-0053). Its sign-in is then kept in
the owner-protected local database, unencrypted, like the backend credential.
It is sent only to that calendar's own origin, never synced or exported, and
erased when writing stops or the calendar is removed. Writing to a calendar
from a Google or Microsoft account (ADR-0065) is off in the same way. Turning
it on asks the account, in the owner's browser, to allow adding events, on
calendars the owner owns for Google. That permission then rides on the
account's kept sign-in until the account is removed. Either way the calendar's
provider receives each accepted time's task name, time and any location or
notes, and ZeitBoard writes and removes only its own events.
Medication data is created only from labels, optional form/strength and
clinician-rule text, optional owner-recorded start markers, schedules, and
taken/skipped events the owner explicitly enters. The app does not query a drug
database, infer a schedule from a name or history, move a scheduled time, or
send medication text anywhere except, with sync on, the owner's own server.
Desktop medication
notifications are off by default. Enabling them for an explicit clock schedule
allows the local operating-system notification surface to display the
owner-entered label at those times, including forecasted sleep overlaps.
Windows activity and Health Connect collection are disabled until
the user enables them through a visible permission flow, and backend sync is
opt-in and off by default. The application does not collect keystrokes, typed
content, screenshots, browser history, active-window titles, clipboard data,
precise location, or unrelated files.

Rhythm context markers are created only when the owner explicitly enters one
of four self-report categories, a retrospective/current civil time, and an
optional private note. The app does not infer markers from sleep, medication,
calendar, activity, location, or text.

Activity collection, when enabled, records only the minimum coarse state needed
by the product boundary. It must not retain application names or content.

Concretely, the desktop collector records a closed set of eight behavioural
states — startup, active, idle, locked, unlocked, suspended, resumed, shutdown
— each with a time and how long the previous state lasted. That is the whole
recorded shape; there is no field for an application, a window title, a
document, a URL, or a keystroke, and a test asserts the encoded payload
carries no key suggesting one. It answers "was this machine in use", never
"what was it used for".

It reads that state through two narrow system calls: time since last input, which cannot expose what
the input was, and whether the interactive desktop is locked. It does not hook input, capture the
screen, read the foreground window, or sample at a rate that could reconstruct activity within a
session — an ordinary hour of work produces no records at all. Suspend and resume are _inferred_
from wall-clock gaps rather than observed, and the collector does not claim a power-event capability
it does not have.

With desktop activity on, a second choice reads Windows' own log of when the computer went to sleep,
woke, shut down and started (ADR-0060). It is off by default. ZeitBoard asks the System log for six
entries by provider and number, and of each keeps the time and the log's record number. Nothing else
in the log is asked for, and nothing else in an entry is read. It reads as far back as Windows keeps
them, which includes times ZeitBoard was closed or not yet installed. The times are kept, exported
and erased with the other activity records, and erasing them turns the reading off. Like those
records, they stay on this computer and change no forecast or plan. The nights they suggest appear
only in Rhythm › Sources, beside the recorded ones.

The desktop now persists its explicit default-off activity grant and time zone
in SQLite. Settings shows whether the collector is running, stopped or failing,
and how many records are retained. Activity records remain local; they are not
part of the sleep/task sync payload and do not currently change forecasts or
planning. The owner can export them to a private JSON file, turn collection off
without erasing them, or erase them and disable collection together. Export files
contain exact transition timestamps. Poll-gap suspend/resume records are marked
inferred, with unknown confidence, because a paused process or clock adjustment
can also explain the gap. See [ADR-0042](decisions/0042-desktop-consent-and-background-sync.md).

Google activity is read only from an export the owner chooses: a Takeout .zip
or a My Activity .json file (ADR-0059). ZeitBoard never signs in to Google. As
the file is read, each entry gives up only the minute it happened. What was
searched, watched or visited, the product, links and places are passed over and
never stored, logged or shown. Beside the minutes, ZeitBoard keeps how many
entries each import read and when. The minutes stay in the local database. They
are in no sync payload, share link, snapshot or agent projection, and one action
in Data Sources erases them and compacts the database. Gaps in them appear only
in Rhythm › Sources, as suggested nights beside the recorded ones; they do not
change forecasts or planning.

Enrolled desktop sync runs from the app context at startup and about every minute,
including while the window is hidden. It uses the existing sleep/task payloads.
Disable cancels in-flight synchronization; quit stops the background worker.
It does not install a system service or enable login startup automatically.
The separate Startup setting registers only the current user's executable with
Windows; it leaves all data-source and sync grants unchanged. The registry entry
is authoritative, and the app does not recreate it automatically after removal.
An explicit quit stops background work even when close-to-tray is available.

With sync on, the companion also sends a short report after it checks Health
Connect (ADR-0054). Each report says whether it read, may not read, found Health
Connect unavailable, or failed. It also gives when the check happened, whether
the phone reads in the background and how many records it held back for their
time zone. A report holds no sleep time. Reports go only to the owner's own
server, where they are encrypted at rest like every record. They tell the
desktop why records stopped, and they are not an estimate input. An assistant
connected to the desktop sees the same outcome and check times, never a time
of sleep. Deleting all sleep data on the desktop erases the reports kept there
and asks the server to erase them too.

This evidence is one input to sleep inference and is not a sleep record on its
own. Inferred sleep is marked as such, never overwrites a raw observation, and
does not reach planning until a documented validation decision allows it.

## Local storage

Private data lives in the local SQLite database and syncs to the user's
self-hosted instance. Database files, write-ahead logs, exports, and backups must
be treated as sensitive.

**On the instance**, payloads are encrypted at rest with operator-held
AES-256-GCM keys, and TLS in transit is required. That is built and tested.

**On this computer, the files are restricted to your account and are not
encrypted.** The database, its write-ahead log, the backend token, the settings
files and any export carry a permission that names only the account that created
them — enforced with a real DACL on Windows and the file mode elsewhere, and read
back and asserted rather than assumed. That stops another account on the same
machine and a careless copy of the profile directory. It does not stop anyone who
can read the disk from another operating system, and it does not stop a program
running as you. Settings → Your data reports which files were checked and says
this in the same words.

**Windows can encrypt them, by your choice (ADR-0063).** Where Windows offers file
encryption (Pro, Enterprise and Education), Settings → Your data can have it
encrypt ZeitBoard's folder and every file in it, with a key Windows keeps in your
account. Other accounts, administrators and other operating systems then see only
noise; programs running as you still read the files. It takes effect when ZeitBoard
next starts, because Windows encrypts only files nothing has open. Each file's state
is read back from Windows. Settings says first that, without a backup of the key
Windows offers to make, a password reset by an administrator or a lost account
leaves the files unreadable. Exports saved elsewhere are not encrypted.

**A backup is encrypted by its password (ADR-0092).** Settings → Your data saves everything recorded and
chosen in one file, where you say. It holds no sign-in. Without the password nobody can open it, so a
forgotten one loses it. ZeitBoard makes no backup by itself.

**Copies.** Before a new version changes how the records are kept, and when a backup takes their place,
ZeitBoard keeps what was there for two weeks in `copies/` in its folder, restricted to your account like the
rest. Deleting anything for good deletes those copies at once. A server does the same in its own folder.

**New versions.** Nothing is asked of anyone until you press "Look for a newer one" or tick "Tell me about new
versions". ZeitBoard then asks GitHub for its newest release, once a day at most. The request says neither who
you are nor which version you have; GitHub sees the address it comes from, as any site does. The phone learns
of a newer version from your computer and asks nobody.

This section previously said at-rest encryption was required locally as well as on the instance.
That was never true of the local store, and the sentence was worse than a gap, because a reader
would have concluded their sleep history was encrypted when it was not. Encryption inside the
database itself, with a key ZeitBoard holds, does not exist yet.
[`ADR-0035`](decisions/0035-local-file-protection.md) records why and what it would take. Windows'
file encryption (ADR-0063) covers the files by choice in the meantime.

Android exposes opt-in self-hosted sleep sync and separately opt-in background refresh. READ_SLEEP
permits foreground collection; READ_HEALTH_DATA_IN_BACKGROUND is separately requested where
supported. Background import also requires enrollment, the automatic-refresh setting and real-data
mode. Queued foreground uploads may finish while closed. Disconnect cancels jobs and forgets the
local token/queue and downloaded cache, retaining phone-authored observations; server erasure and
device revocation are separate actions. Corrections made in the connected Android review upload
with explicit source-review context. Enrollment also includes saved local corrections and their
original source evidence, including records outside the recent import snapshot. Further Health
Connect reads still require permission. Sample corrections are excluded; medication events remain
local. Android downloads raw sleep/task records, private editing context and a typed, expiring Go forecast into
app-private storage. It applies server tombstones atomically and retains metadata-only suppression
for erased Health Connect sources across re-enrollment, preventing re-import. See
[ADR-0038](decisions/0038-android-companion-cache-and-erasure.md).
The authenticated review endpoint does not expand portal or agent projections. Erasure clears
cached and open review context; see [ADR-0040](decisions/0040-sleep-correction-review-context.md).

Deletion removes local derived data and source records according to the user's explicit request,
subject to a clear confirmation flow. When backend sync is enabled, erasure propagates: the
self-hosted instance hard-deletes its synced copy and mints a metadata-only tombstone (record id
plus original kind when known, no health content) so enrolled desktop and Android clients erase
their copies on the next completed pull. An erased record cannot be re-pushed, and a new provider
correction targeting an erased observation is also rejected (ADR-0017/0038). Retained corrections
targeting the erased observation are also hard-deleted and tombstoned. A device that never pulls
again retains its local copy until it does. Export must be an intentional action and should identify
whether it contains private data or only a minimized projection. Task deletion applies to the
logical task: the instance erases every retained immutable revision and rejects all later revisions,
including revisions that were not present when deletion was requested.

The instance also keeps a small operational record of when analysis last ran
(ADR-0033). Each entry holds a digest of the inputs and of what was published,
plus times, a reason from a closed set, and any failure message. The digests are
encrypted with everything else in that database: they are one-way, but a digest
still answers "did they sleep at 04:12 on Tuesday?" for anyone willing to guess,
and the reason the file is encrypted at rest is that a copy of it answers
nothing. The table is capped at 200 entries and is not an audit trail; it holds
no observation payload, no window, and no share-link label.

Imported sleep observations use the same local table, export path, correction
layer, sync path, and erasure controls as manual observations. Conversion tools
request mode `0600`, require explicit overwrite, and still rely on an
owner-controlled directory ACL on Windows. Preview reports may show row
timestamps in the local UI; logs and committed verification retain counts and
aggregate metrics only.

Imported calendar snapshots remain private local records. Their titles,
locations, and notes are available to the desktop Calendar UI but are excluded
from scheduling requests, backend sync, trusted views, MCP tools, and LLM
context. The scheduler receives only opaque event identifiers and UTC
intervals. Removing an imported source requires typed confirmation, cascades
through its events, checkpoints the WAL, and vacuums the local database.
Imported events cannot be edited or suppressed in place. Approval creates a
separately owned ZeitBoard block; rejection creates no event; undo removes only
that app-owned block. Calendar export contains app-owned placements only and
never copies imported text. With writing on, each accepted time also goes to
the owner's CalDAV calendar as ZeitBoard's own event: the task's title, the
time, and opaque task and suggestion ids. Whoever hosts that calendar can read
them, which the offer says before it asks for a sign-in. ZeitBoard writes and
removes only events it named, and never one the owner has changed since.

Medication definitions, optional start markers, schedules, raw events and
corrections are stored in local SQLite. When the owner turns sync on, they
also travel to the owner's own server as encrypted records (ADR-0048), so a
dose logged on one device appears in the history and clinician report of the
others. The server stores them encrypted at rest and reads none of them:
estimation, projections, the portal, the assistant and MCP never decrypt
them. Derived wake/sleep relationships are recomputed and are not included in
the medication export. Reminder claims contain only an opaque occurrence ID,
medication ID, and scheduled/claimed UTC instants; they are inserted before
delivery to prevent duplicate prompts, stay on the computer that delivered the
reminder, and are excluded from export and sync. Exclusion appends a
correction and retains the raw evidence; typed `DELETE` erasure removes an
event and its corrections, or a definition and all dependent events,
corrections, schedules, and reminder claims, then checkpoints and vacuums
SQLite. With sync on, the same erasure is queued for the server, which erases
the synced copies, tells every other device to erase its copy, and refuses a
later upload of the erased records from a device that was offline. Medication
labels, clinician rules, and notes are excluded from trusted views,
MCP/assistant context, telemetry, and logs.
Erasing the SQLite record cannot retract a reminder label already delivered to
Windows notification history; the opt-in disclosure treats that OS-managed
copy as outside ZeitBoard's erasure boundary.

The M-C clinician report is generated entirely in the desktop process. Go
applies redaction before returning either preview data or standalone HTML:
diagnosis, calendar/location information, and clinician-entered medication
guidance are always omitted; medication labels/forms/strengths are aliases by
default; medication notes and marker notes require separate opt-ins. Export
requires typed `EXPORT`, has an offline content-security policy and no scripts
or external assets, and makes no network request. The chart can also be saved
alone as a PNG, after the same confirmation. The image is drawn in the window
from the same redacted report, carries the report's interpretation boundary,
and is made without any network request. Once the owner saves or shares
an explicitly generated file, that copy is outside ZeitBoard's storage,
revocation, and erasure boundary.

Rhythm context markers and their notes are stored in local SQLite and, with
sync on, travel to the owner's own server as encrypted records like medication
records, with the same erasure path (ADR-0048). They are excluded from
estimation, scheduling, reminders, trusted views, telemetry, and logs; MCP and
assistant context carry a marker's kind and dates, never its note. The owner
may deliberately export
the strict v1 marker set, which includes private notes. Individual erasure
requires typed `DELETE`, then checkpoints the WAL and vacuums SQLite; tests
assert that a unique private-note marker no longer exists in either file.

### A night Health Connect no longer has (ADR-0072)

When a sleep session the phone synced is no longer in Health Connect, the phone tells the owner's
server so, and so again if it comes back. The word carries which record and when the phone found
it, and nothing else: no reason, and no times. The record is kept and left out of estimates, so
nothing is erased by it; erasing a night is still the owner's own act.

### A night recorded away from home (ADR-0073)

A night recorded while the phone's clock was on another time zone syncs with that clock's UTC
offset at each end. An offset says roughly how far from home the owner slept. It goes to the
owner's own server and devices with the night, appears in their own sleep log ("Recorded 6 hours
ahead of home") and their own export, and no share link, visitor or assistant is sent it. A night
with no clock recorded at all stays on the phone.

## Logging

Logs may contain component names, error categories, counts, durations, and
opaque correlation IDs. They must not contain observation payloads, medication
labels or notes, rhythm-marker kinds or notes, health details, calendar
content, tokens, exact behavioral timestamps, or raw
trusted-view URLs. Debug logging does not relax this rule.

## Sharing

Sharing is default-deny. Every field is separately allowlisted, profiles expire,
and revoked or expired profiles produce no view. Projection code constructs the
trusted DTO field by field and never serializes the private model. Server-side overview,
rhythm, and accuracy projections are authenticated read DTOs built from the decrypted
sync store and omit raw sync payloads, source record IDs, notes, medication names, and
tokens. Rhythm markers are not a grantable field and the strict trusted-view
schema rejects them. The phase-one trusted website is static, synthetic, and
makes no network request.

### Availability portal (implemented, off by default, not exposed)

The portal is off by default and is not exposed. When an operator turns it on
and the user creates a link, this is what a recipient can and cannot see.

A recipient with the link **and** its passcode sees broad windows when the user
is likely awake, when that estimate was last refreshed, and how far ahead it
runs. They see nothing else: no sleep record, no medication, no task, no
calendar text, no note, no marker, and no confidence label. Confidence is
withheld on purpose — ADR-0022 measured the buckets inverted on real history,
so a published label would mislead. Every view carries the measured uncertainty
in plain language, and an estimate more than a day old is withheld rather than
shown.

Windows are rendered in the user's own time zone, which the page states. That
discloses the user's zone to anyone holding the link; it is unavoidable if the
times are to mean anything.

Sharing a live projection is observable over time: a recipient who checks
repeatedly can watch the user's rhythm drift. That is inherent to the feature,
is disclosed when a link is created, and is a reason to share deliberately.

The portal keeps its own database. It holds hashed link tokens, hashed passcodes, the materialized
windows, sessions, rate-limit counters, and a coarse access log. Public request handlers have no
route to the private database at all. It holds no health data, with one exception the owner must
choose per link: a link with the skipped-doses grant (ADR-0058) carries the times of doses logged
as skipped in the last three days. It never carries which medication, a note, or any dose that was
taken or not logged. Whoever has such a link learns that the owner takes a medication on a schedule,
and the Sharing screen says so before the grant can be ticked. The user's own name for a link —
"Mum", a clinician — is stored encrypted in the _private_ database and never reaches the portal.

Abuse limits need to tell visitors apart, so the portal stores a keyed hash of
a normalized network address and discards the address itself. This is
pseudonymous, not anonymous: several people behind one router share an
identifier, and one person moving between networks gets several. Rotating the
key makes old identifiers unlinkable and deletes access rows past the retention
window. The Sharing screen shows counts and a last-access time, not a browsing
trail.

Links expire (90 days at most), can be revoked at any moment, and revocation is
immediate: existing sessions stop working and the shared windows are deleted
from the portal database. Open requests are closed rather than deleted, so
nobody is left watching a status that never moves. What a recipient already
saw, screenshotted, or remembers cannot be recalled.

### A status the owner reports (ADR-0070)

The owner can say they are awake, trying to sleep, or not to be disturbed. A report is their own
word about now. It is not a sleep record, the estimator never reads it, and it always ends: each
one lapses at a time it carries, at most 24 hours after it was made, and can be cleared sooner.

Who sees a report is set at three points, and each starts private:

- **Each link** shows nothing, or only "Not a good time right now" while the owner is trying to
  sleep or has asked not to be disturbed, or the status and how long ago it was said. New links
  show nothing, and what a link shows can be changed later without making a new link.
- **Each report** says whether links may show it. One that does not never reaches a page.
- **Each device** keeps whether new reports are shared by default. It is off until turned on,
  and the choice travels to the owner's other devices, where the newest one made stands
  (ADR-0074).

An agent the owner connects to the computer's own endpoint can read the status that stands and
propose one. A proposal waits for the owner like a proposed dose, and cannot say who sees the
report. The status is not part of what the chat assistant's provider is sent.

A report syncs to the owner's server like any other record, so their other devices show it. Each
device and the server erase a report seven days after it was made. A visitor who has seen a
status cannot be made to forget it; a link at the middle level never shows them one.

### Choices that travel between devices (ADR-0074)

Three choices go from one of the owner's devices to the others: whether a status may show on
share links by default, whether the computer's sleep buttons also report one, and the clock. Each
change is a small record of which choice, its value and when it was made. It goes to the owner's
own server, encrypted like their records, and to their other devices, and nowhere else: no link,
visitor or assistant reads it. Both devices say beside the switch that the other follows it.
Every other choice stays on the device it was made on.

### Asking for a time

When a link allows it, a recipient can ask for a window that suits them and
optionally give a name and a short note. That text is theirs, and it is
private: encrypted in the portal database, encrypted again inside the owner's
copy, shown to the owner because judging a request requires it, and never
placed in the availability page, the shared projection, an access-log row, or
a notification title. The product does not claim it never accepts names — it
accepts them and protects them.

Until the request has actually reached the owner's queue it is shown as
"saved and on its way", never as sent. Claiming delivery the visitor cannot
verify would be a small lie with real consequences for someone waiting.

Approving a request tells the requester the exact time chosen. That is
necessary to meet, and the owner is told so before choosing. Declining tells
them only that the time did not work — never a reason, because any reason
would disclose sleep, calendar, or health.

Anyone who creates a request receives a one-time code proving they wrote it.
Holding the shared link and its passcode is not enough to read someone else's
request: several people can hold the same link and still cannot see each
other's asks.

## The assistant on the owner's ChatGPT plan (ADR-0066)

The owner can sign the assistant in to their ChatGPT plan, in the setup or from Settings › Assistant.
ZeitBoard's own server offers it; a server on its own offers it when its configuration says so. Requests
then count against the plan, not an API key.

- **What is sent** is the same minimized, redacted planning context as with any provider. It holds
  the message itself, windows, durations, counts and opaque ids. It marks the tasks, events and people
  whose names share words with the message (ADR-0077, ADR-0082). Times are written on the clock the
  owner chose. It never holds titles, notes, labels, doses, disruptions or sleep records.
- **Names stay on the owner's computer.** The model writes an id where a name belongs, and the
  computer puts the name there.
- **The last three exchanges** go along with a new message, for an hour, so that "the longer one"
  makes sense. They are kept in the open window and nowhere else, and go back with ids, not names.
- **Questions about medication and disruptions.** What was logged is answered on the owner's
  computer, from its own records, and nothing is sent. What to take, change or avoid is refused by the
  owner's server. No provider is asked either way.
- **Whom it is tied to.** The requests reach OpenAI tied to the owner's ChatGPT account, not to an
  API organisation. ZeitBoard asks OpenAI to keep none of them (`store: false`).
  - OpenAI's Sign in with ChatGPT documentation states no retention or training terms for these
    requests. It points to OpenAI's policies, and ZeitBoard cannot check what OpenAI does.
  - The relationship and its terms are the owner's with OpenAI. Settings says so before the owner
    signs in.
- **What ZeitBoard does not get.** The sign-in gives ZeitBoard no access to the owner's ChatGPT
  conversations, and ZeitBoard asks for none.
- **What the server keeps.** The server keeps the refresh token, the account's email (to show which
  account is connected) and its subject identifier, encrypted with the data key. Access tokens are
  held in memory only.
  - None of it reaches a device, a log, the connector or the portal.
  - Devices see whether the assistant is connected, the email and the model.
- **Disconnecting.** Settings › Assistant asks OpenAI to withdraw the grant and forgets the account. If
  OpenAI does not confirm, Settings says to remove ZeitBoard in ChatGPT's settings too.
- **Usage limits.** When a limit is reached, ZeitBoard says so and links to ChatGPT's usage
  settings. It never guesses when the limit resets.

## Agent connectors

There are two, and neither can approve or apply anything.

**Backend connector.** A stateless adapter over the self-hosted backend API. It holds only
the backend URL and a device token, exposes read projections and propose-only tools, and
stores no health data. It has no approval/apply tool and cannot consume approval tokens;
human approval remains in the backend's existing one-use decision endpoint. Missing or
unreachable backend configuration exposes no tools.

**Desktop-local endpoint (ADR-0028).** The desktop app serves its own MCP endpoint on
loopback while it runs, so an agent on the same machine can read state and change
appearance without the backend. It exposes allowlisted read projections, one direct
display action (`set_appearance`, reversible and non-health per ADR-0021),
propose-only scheduling tools that require an enrolled backend, and `propose_log_dose`,
`propose_add_task` (ADR-0051) and `propose_report_status` (ADR-0070). It has no approve/apply
tool either.

A proposed dose names a medication by its opaque id, taken or skipped, and optionally when. It
carries no label, note or amount. A proposed task carries the title the owner spoke, its length
and optional bounds; titles are never read back to an agent. Both stay on this computer: they are
never synced or exported, they lapse after a day, and erasing a medication erases its dose
proposals. Only the owner's Accept turns one into a record, the same record the owner's own entry
would make.

Both the local endpoint and the chat assistant read one **assistant snapshot** (ADR-0049). It
is the owner's day as Home states it, built from the same computations as the screens:

- whether the estimate may describe now, and what the owner is doing;
- when sleep and waking are likely;
- reachable hours;
- commitments and whether they fall in predicted sleep;
- accepted times, suggestions awaiting a decision, and tasks that could not be placed.

It carries no title, label, note, location, clinician text or raw record. It carries no exact
time of recorded evidence either: sleep is stated as "awake for about so long" and as last
night's date and length. The local endpoint returns all of it as `get_snapshot`. The chat
assistant sends its server only the planning view. The model reads enums, counts, opaque ids and
civil-time ranges from it, never a sleep record, medication or marker. The server refuses a chat
snapshot that carries any of those sections.

What the local endpoint may return includes **medication timing facts and rhythm context markers**
drawn from local records - for example how long after waking a dose was logged, or that a travel
marker exists on a date. These are the same projections the local UI shows, never raw records: no
clinician notes, no free-text medication notes, and no observation payloads. Medication _labels_ are
the user's own private text and stay on the device; they are not sent to any LLM provider by this
path, because the endpoint answers from local records without calling one. Requests that ask for a
medical decision return the standard refusal instead of an answer.

Access to the endpoint requires a bearer token held in a descriptor file that is
restricted to the current user (an explicit owner-only DACL on Windows, mode 0600
elsewhere). Any process already running as the user can read that file; the endpoint is a
user-level boundary, not a sandbox.

**Packaged for Claude (ADR-0061).** Settings › This computer writes two files where the owner
chooses. One is a Claude Desktop extension holding the installed local connector. The other is a
skill that tells Claude how to use it. Neither holds a record, a password or a token. With them
added, what the connector returns, the projections above, goes to the model Claude uses. That model
runs in Anthropic's cloud, under the owner's Anthropic account and its terms. Settings says so
beside the two files before either is saved. The skill is guidance only: the budgets, the refusal
and the proposals that wait for the owner are enforced by ZeitBoard, not by the skill. ChatGPT,
and Claude on the web and phones, take remote servers only, and ZeitBoard offers none.

## Development data

Fixtures, tests, screenshots, demos, and static assets contain synthetic data
only. The `tools/` fixture generator is deterministic and checks trusted-view
fixtures for forbidden private keys. Real exports, nights copied
from charts, validation databases, detailed backtest points, and chart
renders must never be committed, attached to issues, or used in CI. Aggregate
backtest metrics may be committed when they contain no raw timestamps or
identifiers.

## Product claims

The product presents estimated sleep-wake phase, predicted sleep and waking
windows, and confidence/uncertainty. Calendar overlays show scheduling
constraints; they do not make those estimates more physiologically exact. The
product does not claim exact circadian phase or DLMO and does not provide
diagnosis, treatment, or behavioral recommendations.
