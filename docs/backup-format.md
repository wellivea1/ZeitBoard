# The format of a backup

A backup, `ZeitBoard 2026-12-23.zeitboard`, can be read without ZeitBoard
([ADR-0092](decisions/0092-one-backup-file-and-copies-before-changes.md)).

1. The file is in the [age](https://age-encryption.org/v1) format, version 1, with a password (its
   "scrypt" recipient). `age -d backup.zeitboard > backup.zip` asks for the password.
2. What comes out is a ZIP:

| In it | What it is |
| --- | --- |
| `about.json` | `format` is `zeitboard-backup`; `format_version` is 1; `made_at` and `made_by` say when, and by which version |
| `zeitboard.db` | The records, an [SQLite](https://sqlite.org/fileformat.html) database |
| `settings/*.json` | Choices made in Settings, each in the file ZeitBoard keeps it in. One that was never made is missing |

The nights are in the table `local_sleep_observations`, one a row. `start_at` and `end_at` are times in
UTC, `zone_id` is the home time zone, and `payload_json` holds the whole record as
[`observation-set.schema.json`](../contracts/v1/observation-set.schema.json) describes it. Changes made to
them are in `local_sleep_corrections`. `PRAGMA user_version` is the format of the database, and goes up
when an older ZeitBoard could no longer read it.

A reader should refuse a `format_version` it does not know.
