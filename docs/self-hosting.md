# A server of your own

Most people need none of this. ZeitBoard brings its own server, which keeps a phone and other computers in
step while ZeitBoard runs. A server on its own is for a computer that is always on: a small box, a home
server, a rented machine. It is the same program, `zeitboardd`, without a window.

The project runs no service for you and receives nothing from yours.

## Setting it up

### On Windows

Run `ZeitBoard-Setup.exe` and choose **Only the server**. Windows asks for an administrator once. It ends by
showing a QR Code and a code; the Start menu shows a new one any time, under **ZeitBoard's server**.

### On Linux

With systemd, as on Debian, Ubuntu and Fedora:

```sh
chmod +x zeitboardd-linux-*
sudo ./zeitboardd-linux-x86_64 setup    # on a Raspberry Pi, zeitboardd-linux-arm64
sudo zeitboardd pair
```

`setup` copies the program to `/usr/local/bin`, makes an account for it that can reach nothing of anyone
else's, and starts it with the computer. `pair` shows a QR Code and a code, and how to let devices through the
computer's firewall if there is one. It is TCP and UDP port 47115.

### By hand

On any other system, or to try it, run it in the foreground with a configuration:

```sh
zeitboardd run -config config.json
zeitboardd pair -config config.json
```

The smallest configuration names a folder and a key:

```json
{ "dataDir": "data", "dataKeyFile": "data-key.txt" }
```

Make the key with `openssl rand -base64 32 > data-key.txt`.

## Connecting your devices

- **Your phone** scans the QR Code, in ZeitBoard under **Connect to my computer**.
- **Another computer** installs ZeitBoard, chooses **Only the app**, and types the code.
- **An assistant's connector**: `zeitboard-mcp connect CODE`. See [Assistants](#assistants) below.

A code works once and for ten minutes; the next one follows by itself. Five wrong tries end it. On your own
network a device finds the server by asking for it, and knows it again by its certificate, whatever its
address becomes.

From another network the device needs a name or address that leads to the server. Give the server that name
as `publicAddress`, and the QR Code carries it. We suggest a private network of your own, such as WireGuard
or Tailscale, over opening a port to the internet.

## What it keeps, and where

| | Windows | Linux |
| --- | --- | --- |
| Program | `%ProgramFiles%\ZeitBoard Server` | `/usr/local/bin/zeitboardd` |
| Everything else | `%ProgramData%\ZeitBoard` | `/var/lib/zeitboard` |
| Runs as | `NT SERVICE\ZeitBoardServer` | `zeitboard` |
| Its log | `logs\zeitboardd.log` there | `journalctl -u zeitboardd` |

The records are encrypted with the data key, which lies in `secrets/` beside them. What a record is, when it
was made and by which device is readable without the key, so treat the whole folder as private.

## Configuration

`config.json` in that folder. `setup` writes it once and leaves it alone afterwards. Paths in it start from
its own folder. An environment variable, where there is one, wins over the file. Restart the server after a
change; `zeitboardd run -config FILE -check-config` says whether it can be read.

| Setting | Environment variable | What it is |
| --- | --- | --- |
| `listenAddress` | `ZEITBOARD_LISTEN_ADDR` | Where it answers. `:47115` unless you say otherwise: every address of the computer |
| `publicAddress` | `ZEITBOARD_PUBLIC_ADDRESS` | The name or address devices reach it by, if that is not the computer's own |
| `tlsCertPath`, `tlsKeyPath` | `ZEITBOARD_TLS_CERT`, `ZEITBOARD_TLS_KEY` | A certificate from elsewhere, as PEM files. Without one it makes its own |
| `dataDir` | `ZEITBOARD_DATA_DIR` | The folder with the records |
| `dataKeyFile` | `ZEITBOARD_DATA_KEY_FILE` | A file with the key, 32 bytes as base64 or hex |
| | `ZEITBOARD_DATA_KEY` | The key itself, instead of a file |
| `assistant.provider` | `ZEITBOARD_LLM_PROVIDER` | `disabled`, `chatgpt`, `openai`, `anthropic`, `openrouter`, `opencode_zen`, or `openai_compatible` for a model you run yourself |
| `assistant.model` | `ZEITBOARD_LLM_MODEL` | The model's name. With `chatgpt`, the one a new sign-in starts with |
| `assistant.apiKeyFile` | `ZEITBOARD_LLM_API_KEY_FILE` | A file with the provider's key, which `chatgpt` and `openai_compatible` do without |
| | `ZEITBOARD_LLM_API_KEY` | The key itself, instead of a file |
| `assistant.endpoint` | `ZEITBOARD_LLM_ENDPOINT` | Needed for `opencode_zen` and `openai_compatible`. HTTPS, or plain HTTP to this computer alone |
| `portal.enabled` | `ZEITBOARD_PORTAL_ENABLED` | Off. Read [The availability portal](#the-availability-portal) first |
| `portal.publicOrigin` | `ZEITBOARD_PORTAL_ORIGIN` | Exactly what visitors' browsers show, as `https://share.example.com` |
| `portal.trustedProxies` | `ZEITBOARD_PORTAL_TRUSTED_PROXIES` | Your reverse proxies, as addresses or ranges |

Do not put key files, provider keys or a real configuration into a repository.

## Certificates

The server makes a certificate of its own, once, and keeps it in `tls/` among its records. The code a device
joins with is bound to it, so nothing has to be compared or copied, and from then on the device trusts that
certificate and no other. Every device would have to join again if it were replaced, so back it up with the
rest.

A certificate from a public authority works too: name it as above. Devices then check the name, as a browser
does, and renewing it changes nothing for them. That is the way behind a reverse proxy, with
`publicAddress` as the name.

## Updating

Run a newer `ZeitBoard-Setup.exe`, or `sudo ./zeitboardd setup` with the newer program. The server stops for a
moment. Devices connect again by themselves.

**A server that the old script `install-server.ps1` set up** is not taken over: its configuration names an
enrolment secret that no longer exists. Stop its service, rename `%ProgramData%\ZeitBoard`, and set the server
up anew. Then connect your computer and phone with a code. Your computer holds every record, and sends them
to the new server.

## Backups

Back up the whole folder while the server is stopped, the key and `tls/` included. Without the key the
records cannot be read. Your computer holds the same records, and saves them as one file with a password
under Settings › Your data; that is the simpler backup.

## Removing it

On Windows, from the list of apps. On Linux, `sudo zeitboardd remove`. The records stay, unless you tick the box
or add `--delete-records`.

## What the assistant sends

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

With `assistant.provider` set to `chatgpt`, which `setup` writes, the owner can sign the assistant in to
their ChatGPT plan from Settings › Assistant on their computer, with no API key (ADR-0066). The
requests then count against the plan. Until someone signs in, the assistant stays off the network.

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

## The availability portal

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
The owner decides requests in the desktop app, which shows the window asked
for and a block picker bounded to it, and can preview each link from the
Sharing screen exactly as its recipient sees it.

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

An Android phone connected to this server can tell its owner, while no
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

## Network and telemetry

There is no telemetry. The server answers where its configuration says. It connects outwards only for the
assistant, once a provider is set and, for ChatGPT, someone has signed in. It has no way to fetch pages for the
assistant.

## Assistants

ZeitBoard has no speech of its own (ADR-0006): talking to it comes from an assistant's program that speaks
MCP, such as Claude Desktop. There are two connectors, for two situations.

### On the computer with ZeitBoard

The app answers assistants on the same computer while it runs (ADR-0028), with no server needed. This is the
one for controlling *this* ZeitBoard, its colours included.

1. Settings › This computer, under Other assistants, saves an extension for Claude Desktop that holds the
   connector. Opening that file is all there is to do.
2. For another program, name the connector as a stdio server in its MCP configuration. On Windows that is
   `%LOCALAPPDATA%\Programs\ZeitBoard\zeitboard-local-mcp.exe`. On Linux it is ZeitBoard's own file,
   `~/.local/bin/ZeitBoard.AppImage`, with the argument `--assistant`. It finds ZeitBoard through a file only
   your account can read. There is no port or token to copy.
3. Either may start first. The session goes on when ZeitBoard is started again; until then the assistant
   hears that ZeitBoard is not running.

It answers on `127.0.0.1` alone, asks for a token, and refuses anything that comes from a web page. It offers a
fixed list of things to read and one that acts, changing the colours (ADR-0021). The rest is suggested: "I took
my evening tablet" becomes a dose that waits on Home, "remind me to call the pharmacy" a task (ADR-0051).
Nothing in it approves or applies.

### On another computer

`zeitboard-mcp` reaches your server from anywhere. It is built from `apps/server` with
`go build ./cmd/zeitboard-mcp`.

1. `zeitboard-mcp connect CODE`, with a code from `zeitboardd pair` or from Settings › Devices. Add the
   server's address after the code if it is on another network.
2. Name the program, without anything after it, as a stdio server in the assistant's MCP configuration.

It reads a fixed list of things and suggests; it has no tool that approves (ADR-0012), and the model never sees
what an approval is made with. It is listed under Settings › Devices, and is removed there like any device.

What an assistant may see is the same in both: the redacted view the app itself shows. Which *model* hears it is
between you and that program.

### Packaged for Claude

Settings › This computer, under Other assistants, saves two files (ADR-0061):

- **The Claude Desktop extension** (`ZeitBoard.mcpb`) holds the connector and a manifest listing its
  tools. Open it to add ZeitBoard to Claude Desktop instead of editing the configuration by hand. Make
  it from ZeitBoard rather than accepting one from elsewhere: MCP bundles may be unsigned.
- **The skill** (`zeitboard-skill.zip`) tells Claude how to use the tools: read the snapshot first,
  speak in ranges, give ZeitBoard's medical answer, and propose rather than change. Add it to your
  skills in Claude's settings, or unpack it into Claude Code's skills folder
  (`.claude/skills` in your home folder).

With them, what ZeitBoard's tools return goes to the model Claude uses, in Anthropic's cloud. A
client running a local model keeps it on the computer. ChatGPT, and Claude on the web and phones,
take remote MCP servers over HTTPS only; ZeitBoard does not expose one.
