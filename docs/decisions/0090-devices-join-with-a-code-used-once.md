# ADR 0090: Devices join with a code used once

- Status: accepted
- Date: 2026-12-23
- Supersedes [ADR-0055](0055-clients-trust-the-owners-certificate.md) and the enrolment secret in
  [ADR-0009](0009-backend-sync-design.md) and [ADR-0045](0045-desktop-enrollment-and-restore-reconciliation.md)
- To be reviewed for security before it is relied on

## Context

Connecting a device took an address, a secret and, for a server's own certificate, a file and a
64-digit fingerprint to compare. The secret never expired, and wrong tries were not limited. Few would
compare the fingerprint, and "Do not check the certificate" was one tick away.

## Decision

1. **A device that is in asks for a code**, `POST /v1/pairings`, and shows it as a QR Code and as
   sixteen characters. The new device spends it on `POST /v1/devices` and gets a token of its own.
   `zeitboardd pair` makes the first one for a server on its own.
2. **The code is half secret, half check.** Forty random bits, and forty bits of an HMAC-SHA256 of the
   server's certificate under them, in an alphabet without look-alikes. The new device works out the
   check for the certificate it is shown, and only then sends the code. A machine in between has another
   certificate, and learns nothing, not even that there was a code.
3. **It works once, for ten minutes.** Five wrong codes from one address are refused for ten minutes.
   The server keeps a digest, in its database, so that a copy of the database lets nobody in and
   another process can make a code for a running server.
4. **From then on that one certificate is trusted, whole, at whatever address.** It names nobody and is
   good for a hundred years, because devices compare it and never ask what it is for. A server whose
   public name the system vouches for is known by that name instead, so its renewals and a proxy in
   front of it keep working.
5. **Nothing is typed that is already known.** The QR Code holds the computer's addresses. A typed code
   is looked for on this computer and its networks: the device asks everyone, by broadcast on the three
   ports, and a server answers with its port and a random name. The answer to joining brings the
   computer's name and the home time zone.
6. **A server that moved is looked for** by that random name and its certificate, when it no longer
   answers where it was.
7. **The enrolment secret, the certificate forms and "Do not check the certificate" are gone**, from the
   server, the desktop, the phone and the connector. Contracts change in place until the first release
   ([ADR-0039](0039-pre-release-contracts-and-streamlining.md)).
8. **Devices are rows in Settings › Devices**: what each is, when it was last in step, and Remove.

## Consequences

- An earlier connection by secret has to be made again with a code. A configuration that still names
  `enrollmentSecretFile` is refused, and the message names it.
- Eighty bits fit a QR Code of 29 squares, which an old camera reads across a desk, and sixteen
  characters that can be typed.
- Guessing the secret half means one in a million million, with five tries every ten minutes.
- The broadcast is a small protocol of our own rather than mDNS. Android's and Windows' own discovery
  differ, need a library or a permission, and would announce a name; this says a port and a random
  number, only when asked, and only on networks that are answered.
- Anyone who can see the screen, or photograph the QR Code, can join within ten minutes. The device then
  appears in the list, with Remove beside it.
