<!--
  Before publishing, with the files of this very draft:
  - go through docs/release-checks.md, sections 2 and 3;
  - take ZeitBoard-x86_64.AppImage out unless it passed on real computers;
  - say below what is new, and delete this.
-->

## What is new

…

## Which file

| | |
| --- | --- |
| **Windows 10 and 11** | `ZeitBoard-Setup.exe` |
| **GNU/Linux**, from Ubuntu 24.04, Debian 13 or Fedora 40 on | `ZeitBoard-x86_64.AppImage`. Let it run as a program, and open it |
| **Android 8 and later** | `ZeitBoard.apk`. ZeitBoard on your computer shows a QR Code that downloads it |
| **Only the server, on Linux** | `zeitboardd-linux-x86_64`, or `zeitboardd-linux-arm64` for a Raspberry Pi. See [self-hosting](https://github.com/wellivea1/ZeitBoard/blob/main/docs/self-hosting.md) |

An update goes over what is there, and everything you have recorded stays.

`SHA256SUMS` has the checksum of each file. `gh attestation verify FILE --repo wellivea1/ZeitBoard` says which
commit it was made from.
