# The manifest: no limit on the files (protocol version 6)

Lane CATBIG, 2026-11-30.

## The problem

Up to protocol version 5 the manifest (every entry's path, size, mode,
mtime and BLAKE3 root) is one control frame, at most 16 MiB: about 95,000
files at 30-character paths. A larger offer failed at both ends with
`protocol error: frame 'M' of N bytes`. The want (the receiver's runs it
holds, per file) is one frame too; a striped receive's want names every
file outside the session's set, so a receive of 1,000,000 files over 4
sessions fails there as well. `nfltr cat cp` uses this engine, so it had
the same limit; its earlier tar stream had none.

## The design: the manifest and the want go in as many frames as they take

Version 6 changes only how the manifest and the want are framed. Every
frame stays at most 16 MiB; nothing after the want changes (start, tree,
data, end, done, answer), and neither do the specs' actions (Resume,
Stripe, Commit, Offer, End model chunks, stages and commits, not frames).

- A manifest that fits one frame is version 5's manifest frame, byte for
  byte but the version number. A version 5 receiver takes it, and a
  version 6 receiver names its stage by the same digest as before.
- A larger manifest is a **head**: a manifest frame whose `more` is set
  and whose only entry is a refusal note (below). The receiver answers
  with a **go** frame (`G`, empty); the sender then sends **entries**
  frames (`N`), each up to 16 MiB of whole entries, every one but the
  last with `more` set. The go costs one round trip, only for a manifest
  larger than a frame. It is there so that an older receiver never sees
  an entries frame: it refuses on the head and its answer reaches the
  sender (below).
- The offer's digest (its stage's name, its intent record's key) is the
  SHA-256 of the frames' payloads in order; for one frame it is version
  5's. The intent record keeps the frames (`frames`, or `offer` for one
  frame, as version 5 wrote it, which is still read).
- The want, to a version 6 sender, is as many want frames as its parts
  take, each but the last `more`; the sender joins their parts. To a
  version 5 sender it is one frame, as before (such a sender's manifest
  is at most one frame, so its want fits one too).

Prior art: this is chunked framing as in HTTP/1.1 chunked transfer coding
(RFC 9112 section 7.1) and HTTP/2 CONTINUATION frames (RFC 9113 section
6.10): a header too large for one frame continues in further frames, the
last one marked. Nothing new is invented.

## Versions: what each end says

| sender | receiver | offer | what happens |
|---|---|---|---|
| 6 | 6 | any size | lands |
| 6 | 5 | fits one frame | lands, version 5 spoken |
| 6 | 5 | larger | the 5 receiver refuses the head before it opens a stage: `"nfltr-send protocol 6 offer, larger than one frame of protocol 5 - update this receiver": bad size`, and answers the sender with the same message (exit 4, refused, at the sender). Nothing is written on the receiver. |
| 5 | 6 | fits one frame | lands, version 5 spoken |
| 5 | 6 | larger (the 5 sender cannot) | the receiver says `a manifest of N bytes in one frame, more than 16777216: the sender is older than protocol version 6; update it` |

No end truncates: a receiver commits only after every file of the
manifest it read whole is verified, and a sender of a head sends every
entry before it reads the want.

## Memory

The engine holds the manifest's entries in memory at both ends, as it
did; what this change removes is the 16 MiB frame limit, not that. A
frame is built and parsed one at a time; the receiver keeps the frames'
bytes for its intent record, as version 5 kept the one frame's. The
bound is per entry, measured (`bench/many`, below): at most about 1 KiB
of peak RSS per file at either end, 1,000,000 files in under 1 GiB a
side and 2,000,000 empty files in 1.5 GiB (send) and 1.0 GiB (receive).
A manifest held on disk rather than in memory would bound it by a
constant; it is not done here (see "Left").

## Limits

Each receive bounds what one offer may ask the receiver to hold
(`Receiving.MaxEntries`, `MaxBytes`, `MaxManifest`; 0 takes the
default):

| limit | default | what it bounds |
|---|---|---|
| entries | 1,048,576 | the entries held in memory (about 1 KiB each, below) |
| bytes | 1 TiB | the files' bytes written to disk |
| manifest | 256 MiB | the manifest's frames held in memory |

An offer over one is refused before a stage is opened, and the answer
names the limit. A manifest over its limit is read to its last frame and
dropped, frame by frame, before the answer, so the sender, which reads
nothing while it sends its entries, gets it (`TestReceiverBoundsTheOffer`,
`TestReceiverRefusesAnOfferOverTheDefaultBytes`).

## Measured

[`bench/many/README.md`](../bench/many/README.md): each end its own
process over a Unix socket, before (cc6462f) and after, 90,000,
1,000,000 and 2,000,000 files: before, 1,000,000 failed on the frame;
after, every run landed.

## Dogfood

`nfltr cat cp` is the first user: nfltr's `TestCatParity` gains a cell
that copies a tree of more entries than one frame holds.

## Left

- The manifest on disk (memory bounded by a constant at both ends).
- Every session is sent every file's start, tree and end, also of files
  in another session's set (stated in receive.go before this change).
