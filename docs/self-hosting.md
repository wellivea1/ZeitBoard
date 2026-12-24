# Self-Hosting Runbook

ZeitBoard's server is a Go daemon that the user or their chosen operator runs for their
own devices. The project operates no hosted service and receives no telemetry.

## What The Server Stores

Milestone 1 stores an append-only sync log for the user's own observations and
corrections. Payload bytes are encrypted at rest with AES-256-GCM using an
operator-supplied 32-byte data key. SQLite metadata still includes record IDs, device
IDs, record kinds, sequence numbers, timestamps, token hashes, nonces, ciphertext, and
payload hashes, so the entire data directory should be treated as sensitive.

Trusted-view sharing remains separate: it uses default-deny projection DTOs and is not
the device-sync format.

## Configuration

The daemon accepts a JSON config file via `-config` or `ZEITBOARD_CONFIG`. Environment
variables override file values.

```json
{
  "listenAddress": "127.0.0.1:8765",
  "tlsCertPath": "",
  "tlsKeyPath": "",
  "dataDir": "data",
  "dataKeyFile": "secrets/data-key.txt",
  "enrollmentSecretFile": "secrets/enrollment-secret.txt",
  "assistant": {
    "provider": "disabled",
    "model": "",
    "apiKeyFile": "",
    "endpoint": ""
  },
  "portal": {
    "enabled": false,
    "publicOrigin": ""
  }
}
```

Keys:

| Setting | Environment variable | Required | Notes |
| --- | --- | --- | --- |
| `listenAddress` | `ZEITBOARD_LISTEN_ADDR` | No | Defaults to `127.0.0.1:8765`. |
| `tlsCertPath` | `ZEITBOARD_TLS_CERT` | For non-local binds | PEM certificate path. |
| `tlsKeyPath` | `ZEITBOARD_TLS_KEY` | For non-local binds | PEM private-key path. |
| `dataDir` | `ZEITBOARD_DATA_DIR` | No | Directory for `zeitboardd.db` and SQLite sidecar files. |
| `dataKeyFile` | `ZEITBOARD_DATA_KEY_FILE` | Yes, unless env key is set | File containing a 32-byte key encoded as base64, raw-url base64, hex, or raw 32 bytes. |
| n/a | `ZEITBOARD_DATA_KEY` | Yes, unless key file is set | The at-rest encryption key value. |
| `enrollmentSecretFile` | `ZEITBOARD_ENROLLMENT_SECRET_FILE` | Yes, unless env secret is set | File containing the device enrollment secret. |
| n/a | `ZEITBOARD_ENROLLMENT_SECRET` | Yes, unless secret file is set | Secret used only to enroll new devices. |
| `assistant.provider` | `ZEITBOARD_LLM_PROVIDER` | No | `disabled`, `chatgpt`, `openai`, `anthropic`, `openrouter`, `opencode_zen`, or `openai_compatible` (a server you run that speaks OpenAI's chat completions, such as Ollama or llama.cpp). Set to `chatgpt`, the owner may sign the assistant in to their ChatGPT plan from a device (ADR-0066); left unset or `disabled`, the assistant makes no network call. |
| `assistant.model` | `ZEITBOARD_LLM_MODEL` | Required when a provider is enabled, except `chatgpt` | Provider model name. With a ChatGPT sign-in, the model a new connection starts with; without it, the plan's first listed model. |
| `assistant.apiKeyFile` | `ZEITBOARD_LLM_API_KEY_FILE` | Required when provider key env is absent, except for `openai_compatible` | File containing the provider API key. |
| n/a | `ZEITBOARD_LLM_API_KEY` | Required when a provider is enabled and no key file is set, except for `openai_compatible` | Provider API key; never returned by status APIs. |
| `assistant.endpoint` | `ZEITBOARD_LLM_ENDPOINT` | Required for `opencode_zen` and `openai_compatible`, optional override otherwise | HTTPS, or plain HTTP only to this machine (`127.0.0.1`, `::1`, `localhost`): the assistant's context never crosses a network unencrypted. |
| `portal.enabled` | `ZEITBOARD_PORTAL_ENABLED` | No | Defaults to `false`. Read the availability-portal section below before changing it. |
| `portal.publicOrigin` | `ZEITBOARD_PORTAL_ORIGIN` | Required when the portal is enabled | Exact `scheme://host[:port]` visitors reach, e.g. `https://share.example.com`. Scheme and host only. |
| `portal.trustedProxies` | `ZEITBOARD_PORTAL_TRUSTED_PROXIES` | No | Addresses or CIDR ranges of your reverse proxies, e.g. `["127.0.0.1", "10.0.0.0/8"]` (comma-separated in the environment). Empty by default. See the portal section. |

Relative file and directory paths in a JSON config resolve from the directory
containing that config file. Relative paths supplied through environment
variables retain normal process-working-directory semantics; use absolute paths
for service deployments.

Do not commit key files, enrollment secrets, device tokens, provider keys, or real config
files.

## Generate Secrets

PowerShell:

```powershell
New-Item -ItemType Directory -Force secrets | Out-Null
$rng = [Security.Cryptography.RandomNumberGenerator]::Create()
try {
    $bytes = New-Object byte[] 32
    $rng.GetBytes($bytes)
    [Convert]::ToBase64String($bytes) | Set-Content -NoNewline -Encoding ASCII secrets\data-key.txt

    $enrollment = New-Object byte[] 32
    $rng.GetBytes($enrollment)
    [Convert]::ToBase64String($enrollment) | Set-Content -NoNewline -Encoding ASCII secrets\enrollment-secret.txt
}
finally {
    $rng.Dispose()
}
```

OpenSSL:

```bash
mkdir -p secrets
openssl rand -base64 32 > secrets/data-key.txt
openssl rand -base64 32 > secrets/enrollment-secret.txt
```

## TLS

For any non-local listen address, provide `tlsCertPath` and `tlsKeyPath`. Use normal
certificate rotation and host hardening for the machine running the daemon. The certificate
can come from a public authority, or from your own authority or a self-signed one (ADR-0055).
In the second case, give each client the certificate, PEM or DER, and it trusts your server
with verification on:

- **Desktop:** Settings › Sync › Server certificate. Check that the fingerprint it shows is
  your server's.
- **Phone:** choose the file under Server certificate when connecting the companion.
- **MCP connector:** set `ZEITBOARD_MCP_SERVER_CERTIFICATE_FILE` to the file.

For local development, binding to `127.0.0.1` or `localhost` without certificate paths uses a
self-signed localhost certificate. The daemon keeps it in `<dataDir>/tls/localhost-certificate.pem`
and reuses it until a month before it expires. At start it logs the path and the SHA-256
fingerprint. Give clients that file rather than skipping verification. Skipping verification
remains possible for localhost only.

## Run

From `apps/server`:

```powershell
go run ./cmd/zeitboardd -config .\config.local.json
```

or:

```bash
go run ./cmd/zeitboardd -config ./config.local.json
```

Health check:

```bash
curl --cacert data/tls/localhost-certificate.pem https://localhost:8765/healthz
```

Enroll a device:

```bash
curl --cacert data/tls/localhost-certificate.pem https://localhost:8765/v1/devices \
  -H 'Content-Type: application/json' \
  -d '{"enrollmentSecret":"<secret from operator>","label":"desktop"}'
```

The response contains a per-device bearer token. Store it in that device's local secret
storage. The server stores only a hash of the token.

## Native Windows Service

From the repository root, use an elevated Windows PowerShell prompt:

```powershell
.\scripts\installer\install-server.ps1
```

The installer defaults to `%PROGRAMDATA%\ZeitBoard`, stages the build before
service downtime, generates secrets only when absent, restricts the managed root
to SYSTEM and Administrators, validates the staged config before publication or
registration changes, and starts a delayed automatic service named
`ZeitBoardServer`. The daemon uses the native Windows SCM lifecycle: it reports
Running only after its listener is established and performs a bounded graceful
shutdown on Stop or system shutdown.

A custom `-InstallRoot` must be a dedicated service directory outside Desktop,
Documents, and Downloads, and it must not contain junctions or symbolic links;
the installer stops an owned existing service before its single reparse-point
safety walk. The protected SYSTEM/Administrators root DACL is inheritable by
new files and directories. Recursive ACL replacement is skipped only when the
root policy and the versioned marker proving an earlier descendant reset are
both current; an unsafe, unrelated, or reparse-containing root fails closed.

Loopback is the default. A non-loopback `-ListenAddress` requires both
`-TlsCertPath` and `-TlsKeyPath`. `-Firewall` creates a Private-profile inbound
rule tied to the managed daemon executable; the installer preserves same-named
rules that point elsewhere. Service logs rotate at 10 MiB with one `.1` backup.
TLS paths passed on the command line are normalized to absolute paths; relative
paths already stored in `config.json` resolve from that file's directory.
This command never enables the public availability portal. The portal exists in
the daemon but `portal.enabled` defaults to false, so a service installed this
way serves no `/p/` route until an operator changes that deliberately.

Rerunning the command upgrades an owned service and restores its prior files,
registration, and running/stopped state if publication or startup fails. It
refuses to modify a same-named service owned by another executable.

To remove the desktop installation and owned service registration while
preserving the server root:

```powershell
.\scripts\installer\uninstall.ps1 -RemoveServer
```

## Backups

Back up the data directory and the data key. Without the data key, encrypted payloads
cannot be recovered. Backups should be encrypted independently and stored separately
from the live host. SQLite sidecar files such as `-wal` and `-shm` are part of the data
directory and must be protected too.

## Assistant Provider Traffic

With `assistant.provider` set to `disabled`, assistant requests do not make provider
network calls. When the operator configures OpenAI, Anthropic, OpenRouter, or OpenCode
Zen, the daemon sends only the assistant's minimized redacted context to that provider
using the operator's key. Provider credentials are not returned by `/v1/status`, are not
placed in model context, and are not written to fixtures.

With `openai_compatible` pointed at a model you run yourself, the context never leaves your
machines. For example, with Ollama on the server host:

```text
ZEITBOARD_LLM_PROVIDER=openai_compatible
ZEITBOARD_LLM_MODEL=<a model you have pulled>
ZEITBOARD_LLM_ENDPOINT=http://127.0.0.1:11434/v1/chat/completions
```

The daemon asks the model for JSON. A small model will often answer with something the daemon
cannot use; the assistant then says so, and no proposal is created.

### The owner's ChatGPT plan

With `assistant.provider` set to `chatgpt`, the owner can sign the assistant in to their ChatGPT
Plus or Pro plan from Settings › Sync on their computer, with no API key (ADR-0066). The requests
then count against the plan.

```text
ZEITBOARD_LLM_PROVIDER=chatgpt
```

- **The server holds the sign-in.** It builds the address the computer opens in the browser, and
  trades the one-time code the browser brings back.
- **The refresh token** is kept encrypted with the data key, in the server's database, and rotated
  on every use. It never reaches a device, a log or a response.
- **What is sent.** The daemon sends OpenAI the same minimized, redacted context as for any provider.
  It asks OpenAI to keep none of it (`store: false`), and goes only to `auth.openai.com` and
  `api.openai.com`.
- **Where it can sign in from.** The daemon needs outbound HTTPS to those two hosts. The computer
  signing in needs a browser, and a free loopback port for the browser's return.

No other setting offers it. Left unset, or `disabled`, the assistant stays off the network, and
with `openai`, `anthropic` or any other provider set, that provider answers.

## Availability Portal

**Do not enable this yet.** `portal.enabled` defaults to `false`, and public
exposure is prohibited until every item in section 12 of
[`portal-design.md`](portal-design.md) passes — including an independent
security review, which has not happened. This section documents what exists so
an operator can evaluate it, not a green light to publish.

What is implemented ([ADR-0029](decisions/0029-availability-portal-foundation.md)
and [ADR-0030](decisions/0030-visitor-time-requests.md)): share links that show
broad likely-awake windows to someone holding the link and its passcode, and —
when the link grants it — visitor requests for a specific time that land in the
owner's approval queue and return a decision to the requester — and a page
that stays current while it is open, and — when the link grants it — a
short plain-text conversation about each request, open until the request is
answered and deleted two weeks after.
The owner decides requests in the desktop app's Approvals screen, which shows
the window asked for and a block picker bounded to it, and can preview each
link from the Sharing screen exactly as its recipient sees it.

When the portal is disabled the daemon never opens the portal database, never
constructs a public handler, and never registers the owner's sharing routes.
There is no `/p/` path to probe.

When enabled:

- A second database, `zeitboard-portal.db`, appears in the data directory. It
  holds hashed link tokens, hashed passcodes, the materialized windows,
  sessions, rate buckets, and a coarse access log — no health data. **Back it
  up with the same care as the main database**, and note it is encrypted with a
  key derived from the same `dataKeyFile`: losing that key loses both.
- `publicOrigin` must be the exact origin visitors reach. It is compared
  byte-for-byte against browser attestation on every state-changing request, so
  a mismatch between it and the reverse proxy's public URL breaks logins.
  Outside loopback it must be `https`.
- **Name your reverse proxy in `trustedProxies`.** Behind a proxy every request reaches the
  daemon from the proxy's own address, so without this every visitor shares one hourly
  allowance and two open pages can use it up. With it, a request from a named proxy is counted
  by the visitor address the proxy reports in `X-Forwarded-For`. The header is ignored from
  any other address, since a visitor could otherwise choose a new address for each request.
  Make sure the proxy sets or appends the header itself. Everything arriving through one
  proxy still shares a wider allowance, 20 times a visitor's.
- Terminate TLS at the edge and set HSTS there. The daemon serves the portal on
  the same listener as the device API.
- **Disable raw request-URI logging for `/p/`** in the reverse proxy. Link
  tokens live in the path; a proxy access log is otherwise a file full of
  working share links. The daemon itself does not log request paths.
- Public responses set `Cache-Control: no-store`. Do not add caching for `/p/`
  in the proxy.
- An open page holds an event stream at `/p/<token>/events`. Pass it through
  unbuffered and let it live for at least 30 minutes (nginx:
  `proxy_buffering off; proxy_read_timeout 35m;` for that location; Caddy
  flushes streams by itself). The daemon sends a heartbeat every 15 seconds,
  recycles each stream after 30 minutes, and marks responses
  `X-Accel-Buffering: no`. A page whose stream is refused or cut off asks once
  a minute instead; a page without script reloads every five minutes.

Links are created from the app, not from a config file. Each one requires a
passcode of at least six characters, expires within 90 days, is displayed
exactly once, and can be revoked at any time. Revocation is immediate: existing
sessions stop working, the shared windows are deleted from the portal database,
and open requests are closed rather than left waiting.

A visitor request is stored durably before it reaches the owner's queue and is
shown as "on its way" until the queue confirms it. If the daemon has no
enrolled device, requests accumulate in that honest queued state and are
delivered once one exists — nothing is lost and nobody is told otherwise. The
daemon retries delivery every minute in addition to pumping on each request and
decision.

## Notices about time requests

An Android phone enrolled with this server can tell its owner, while no
desktop window is open, that someone asked for a time, wrote about a request,
or that a request was answered elsewhere. It is off by default and turned on
per phone in the companion's Settings, which asks for Android's notification
permission.

How it works, and what it cannot do:

- The server keeps a feed of what happened and to which request — never what
  anyone wrote, never a link's name, never a time — for seven days
  (`GET /v1/notifications`, device-authenticated). The phone words each notice
  itself, and hides it on a locked screen.
- The phone asks the server itself, about every 15 minutes while it has a
  connection. Nothing goes through Google's or any other push service, so there
  is no third party to disclose; the cost is delay. Android runs periodic work
  no more often than every 15 minutes, battery optimisation can stretch that,
  and a force-stopped app checks again only once reopened.
- Each phone keeps its own place in the feed, starts at the newest event when
  notices are turned on (it is not told about the past week), and retires a
  notice once the request is answered on another device. Disconnecting clears
  its place and its notices.
- The optional "missed dose" signal for a trusted person (M-F in the
  medication plan) is not implemented; it needs its own grant and projection
  and stays out of this feed.

## Network And Telemetry

The project has no telemetry path. The daemon listens on the TLS address configured by
the operator. Outbound network calls occur only when the operator enables a BYOK
assistant provider; arbitrary web access is not exposed to the assistant path.

## Voice Via An MCP Client (Claude Desktop)

ZeitBoard ships no speech stack (ADR-0006): live voice comes from an MCP-capable
client driving a connector. There are two, and they answer different questions.

### Option A - desktop-local endpoint (works with the backend off)

The desktop app serves its own loopback MCP endpoint while it runs (ADR-0028).
Use this when you want voice control of *this machine's* ZeitBoard, including
appearance and night mode, without depending on the server.

1. `scripts\installer\install.ps1` publishes the bridge next to the app as
   `zeitboard-local-mcp.exe` - it is part of every install, not an option
   (`-WithMcp` controls the separate *backend* connector in Option B). To build
   it by hand instead: `go build ./cmd/zeitboard-local-mcp` in `apps/desktop`.
2. Register that binary in Claude Desktop's MCP configuration as a stdio server.
   It discovers the running app through a descriptor file in the desktop config
   directory, restricted to your user account - there is no port or token to
   copy by hand.
3. Use the client's voice mode. ZeitBoard and the client can start in either
   order. The connection survives ZeitBoard restarting and the endpoint dropping
   an idle session: the bridge finds the app again and carries on. While
   ZeitBoard is closed, requests get "ZeitBoard is not running" instead of the
   connection failing.

The endpoint binds `127.0.0.1` on an ephemeral port, requires a bearer token,
rejects any request carrying an `Origin` header, and exposes allowlisted read
projections plus one direct display action (`set_appearance`, per ADR-0021).
Scheduling requests are propose-only and need an enrolled backend. "I took my
evening tablet" becomes a proposed dose, and "remind me to call the pharmacy"
a proposed task; both wait on Home for you to accept (ADR-0051). There is no
approve or apply tool. Settings › This computer shows the
endpoint's address, and what an assistant can see.

`scripts\smoke-local-mcp.ps1` checks this path end to end against the
installed app:

- the tool list, facts and the medical refusal, read-only by default;
- `-ProposeDose` also proposes one dose, which you then decline on Home;
- `-Reconnect` waits while you restart ZeitBoard and checks that the session
  carries on.

### Option B - backend connector (works from any machine)

Use this when the agent should reach your instance rather than one desktop.

1. Build the connector: `go build ./cmd/zeitboard-mcp` (in `apps/server`).
2. Register it in Claude Desktop's MCP configuration as a stdio server, pointing it
   at your instance URL and a device token you enrolled for it (same enrollment flow
   as any device; revoke it like any device). If your server's certificate is your own,
   also set `ZEITBOARD_MCP_SERVER_CERTIFICATE_FILE` to it.
3. Use Claude Desktop's voice mode. The connector exposes only allowlisted read
   projections and propose-only actions with call budgets — there is no approve or
   apply tool (ADR-0012), so spoken requests end as pending proposals you approve in
   the app. The model never receives a proposal's approval token.

`scripts\smoke-backend-mcp.ps1 -BackendUrl <instance URL> -DeviceTokenFile <token file>`
checks this path against your instance (add `-ServerCertificateFile <file>` for your own
certificate):

- the tool list, facts, and proposals listed without tokens, read-only by default;
- `-Propose` also leaves one synthetic proposal for you to decline in Plan;
- `-Assistant` also asks the chat assistant a dosing question, which must be refused, and a
  planning question for your configured model;
- `-Reconnect` waits while you restart the server.

Either way, what the agent can see is the same redacted, speakable projection surface the UI
uses. Which *model* hears it is the client's configuration and the user's provider
relationship — the same BYOK posture as the in-app assistant.

### Packaged for Claude

Settings › This computer, under Other assistants, saves two files (ADR-0061):

- **The Claude Desktop extension** (`ZeitBoard.mcpb`) holds the installed `zeitboard-local-mcp.exe`
  and a manifest listing its tools. Open it to add ZeitBoard to Claude Desktop instead of editing
  the configuration by hand. Make it from ZeitBoard rather than accepting one from elsewhere: MCP
  bundles may be unsigned.
- **The skill** (`zeitboard-skill.zip`) tells Claude how to use the tools: read the snapshot first,
  speak in ranges, give ZeitBoard's medical answer, and propose rather than change. Add it to your
  skills in Claude's settings, or unpack it into Claude Code's skills folder
  (`%USERPROFILE%\.claude\skills`).

With them, what ZeitBoard's tools return goes to the model Claude uses, in Anthropic's cloud. A
client running a local model keeps it on the computer. ChatGPT, and Claude on the web and phones,
take remote MCP servers over HTTPS only; ZeitBoard does not expose one.
