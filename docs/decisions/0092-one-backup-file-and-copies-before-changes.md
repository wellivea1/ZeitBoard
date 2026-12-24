# ADR 0092: One backup file, and copies before the records change

- Status: accepted
- Date: 2026-12-23
- Builds on [ADR-0013](0013-desktop-local-data.md), [ADR-0089](0089-zeitboard-brings-its-own-server.md)

## Context

Without a server on another computer, everything recorded was lost with the computer: ZeitBoard had an
export of sleep, and nothing that put anything back. After the first release records also have to outlive
new versions, which until now could change how they are kept without a word.

## Decision

1. **A backup is one file that a password opens.** It is saved from Settings › Your data, wherever the
   person says. ZeitBoard makes none by itself.
2. **Its format is made of open ones**: an [age](https://age-encryption.org/v1) file with a password, and
   in it a ZIP with the database and the settings. [`backup-format.md`](../backup-format.md) says what is
   where, so that another program can read it. The password has at least eight characters and is asked for
   twice; nobody can open the file without it.
3. **It holds no sign-in**: not the connection to a server, nor the ones to calendar accounts, nor
   ChatGPT's, which the server keeps. Calendar addresses are in it. What belongs to one computer alone is
   not: how far its setup came, and whether Windows encrypts its files.
4. **Putting one back never touches what is in use.** It is unpacked beside it and opened, which shows that
   it can be and how many nights it holds. If there are nights here already, that is said, and they are
   replaced only on a second press. ZeitBoard then starts again, and moves the files into place before it
   opens any. A plan written before the first move lets a start that was cut off be finished by the next.
5. **The records say which format they are in.** A ZeitBoard that finds an older one saves a copy before it
   changes anything, and does not go on if it cannot. One that finds a newer one leaves it alone and says
   so.
6. **What was there before stays for two weeks**, in `copies/` beside the records, private like them. It
   goes at once when anything is deleted for good, so that a deleted night is not in a copy.
7. **A server's databases do as in 5 and 6** (`core/storage/format`): its records, and those of its pages for
   other people. It is often older or newer than the ZeitBoard that speaks to it.

## Consequences

- Moving to another computer is a file and a password, or the code of the old one while it still runs.
- After putting one back, the phone, other computers and ChatGPT are connected again. The server inside this
  ZeitBoard starts anew, for it holds a copy of the records that are gone.
- Forgetting the password loses the backup. Setup and Settings say so before it is chosen.
- From the first release on, a change to the format raises `schemaVersion` and needs a test that opens
  records of the version before.
