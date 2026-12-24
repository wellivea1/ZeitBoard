# ADR 0089: ZeitBoard brings its own server

- Status: accepted
- Date: 2026-12-23
- Agreed by the owner on 2026-12-23, with the choice of what runs on each computer
- Changes [ADR-0008](0008-self-hostable-backend-byok-llm.md) (where the server runs) and
  [ADR-0066](0066-the-assistant-through-the-owners-chatgpt-plan.md) (what turns the sign-in on)

## Context

A phone, a second computer and the assistant on a ChatGPT plan all need a server. Until now that
meant a separate installation, from an administrator's PowerShell, with keys, a certificate and an
address arranged by hand. Most people have one computer and one phone, and should need none of it.

## Decision

1. **The same server, inside the program.** `apps/server/local` starts what `zeitboardd` runs, in the
   desktop's own process, with a folder of its own (`server/` in ZeitBoard's data folder) and a data
   key and certificate it makes there. It adds 1.5 MB.
2. **It starts when something first needs it:** a phone, a second computer or the ChatGPT sign-in.
   Until then nothing listens and nothing is made. From then on it runs while ZeitBoard runs.
3. **The desktop speaks to it as to any server**, over the same device API and with a token of its own.
   A separate server can take over later by the same path. What the desktop shows is still worked out
   from its own records, which are the same.
4. **It answers this computer only, until another device needs it.** While a code is being shown, and
   for as long as a device from elsewhere is connected, it answers the network too, but only a network
   on which a device was connected before. A network is known by its router, whose number is kept only
   as a keyed digest. On any other, such as a café's, it drops every connection before saying a word;
   Settings › Devices then offers to answer there too.
5. **One port of three, 47115 to 47117**, kept once chosen. Windows is asked once, through ZeitBoard
   itself, to let the local subnet reach that program on those ports, on every kind of network, because
   Windows 11 calls new ones public. The rule is read back rather than remembered.
6. **ChatGPT is offered, and off.** For this server the click that signs in takes the place of the
   configuration that ADR-0066 asks for. A separate server still has to name it.
7. **The public pages are never part of it.** Share links have to open for someone else while this
   computer is off, so they stay with a separate server, behind their own gate.
8. **What runs where is a choice.** The app with its server is the usual one. Only the app never starts
   a server and asks for the code of one elsewhere; Settings › Devices can change that. Only the server
   is `zeitboardd` on its own.
9. **Moving to a separate server** brings along what the phone sent, and then removes the folder: a
   second copy would only grow old. The phone and the ChatGPT sign-in are connected again there.

## Consequences

- Connecting a phone needs nothing typed, and nothing from an administrator but one Yes to Windows.
- When the computer is off or asleep the phone keeps what it records and catches up later.
- The server stops with ZeitBoard. A second process would survive a crash of the first, but would have
  to be started, watched and stopped, and people who quit ZeitBoard expect it to be gone.
- A folder that is lost, in a restored backup for instance, is made anew by the next sync, and the
  desktop connects itself again. Other devices have to be connected again.
- Tests run the real server, with its real store and API, and never leave the computer they run on.
