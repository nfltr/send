# bench/many: a transfer of many files

`run.sh WORK N SIZE` makes N files of SIZE bytes (1,000 per directory)
under WORK, then sends them with the xfer engine, each end its own
process over a Unix socket (no relay, no TLS, one session), and prints
each end's wall time and peak RSS (`/usr/bin/time -l` on macOS, `-v` on
Linux). `BIN` names a built `bench/many` (to compare two builds).

## 2026-11-30, lane CATBIG (docs/manifest.md)

The lane's Mac (Apple silicon, 10 cores, APFS, shared with other lanes:
load 13 to 40), one run each. before: cc6462f (protocol 5); after:
f91e0ce (protocol 6). Wall time: the sender's, from its start (walking
and hashing the tree) to the answer; in brackets the receiver's, from
its dial to its commit.

| files | before | after |
|---|---|---|
| 90,000 x 100 B (12 MB manifest) | 32 s (24 s); send 140 MiB, receive 135 MiB | 32 s (24 s); send 150 MiB, receive 120 MiB |
| 1,000,000 x 100 B (158 MB manifest) | fails after 2m36s: the receiver `protocol error: frame 'M' of 158045063 bytes`, the sender `broken pipe`; send 956 MiB | 9m40s (7m11s); send 906 MiB, receive 972 MiB |
| 2,000,000 x 0 B (2,000 directories) | (fails as above) | 24m48s (18m41s); send 1,525 MiB, receive 1,021 MiB |

Peak RSS per file: at most about 1 KiB at either end (send 0.76 to
0.95 KiB, receive 0.52 to 0.97 KiB). The engine holds every entry in
memory at both ends, as before; the 16 MiB frame limit is what went.
