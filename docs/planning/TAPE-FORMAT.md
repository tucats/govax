# The simh tape image format (`.tap`)

A clean-room specification of the tape image files that simh reads and
writes, written so govax can share tape images with the author's simh
VAX without anyone on the govax side reading simh's source.

## 0. How this document came about, and how to use it

**Provenance.** This document was written on 2026-12-20 by the "dirty"
side of a Chinese wall. That side read simh's tape library and device
code (`sim_tape.c` and `sim_tape.h`, the TQ, TS, and TU controllers, the
attach code in `scp.c`, byte order in `sim_fio.c`), and simh's own design
note *SIMH Magtape Representation and Handling* (Bob Supnik, 2006,
revised 2017). The simh tree was `~/Projects/simh` at commit `47b7ddab`
(2026-09-08). No simh code was copied. Everything below describes
behavior and layout in its own words. simh is MIT-licensed open source,
so the wall exists to keep govax's code original, not to protect any
secret.

**The clean side** (whoever writes govax's tape support) works from this
document and from experiments: running simh, and VMS on simh, and looking
at the files they produce. Do not open simh's source. If this document
leaves something open, settle it by experiment (write a `.tap` with
govax, attach it in simh with `-V -L`, and see what simh says) and log
the answer in the phase doc.

**Normative words.** "Must" and "must not" mark what a file has to obey
for simh to read it as intended. "simh does X" records observed or
documented simh behavior that govax may copy or improve on. **Notes to
the clean side** are marked as such. They are advice, not part of the
format.

**Start with Appendix C.** It gathers on one page the points the clean
side most needs to carry into govax's design, each linked to the section
with the detail.

**Terms.** *Object*: one item in the file: a data record, a tape mark,
an end-of-medium marker, or an erase-gap marker. *Record* or *block*:
one data record, which is what one tape write produces. Tape people say
"block", and VMS's tape driver says "record" or "block" depending on the
layer. *Metadatum* or *marker*: a 4-byte little-endian word that is not
part of a record's data. *Position*: a byte offset in the file. *BOT*,
*EOT*, *EOM*: beginning of tape, end of tape (the warning area near the
physical end), end of medium (no more recorded data).

---

## 1. One-screen summary

```
A .tap file is a byte stream.  Offset 0 is BOT.  End of file is end of medium.
All words are 32-bit LITTLE-endian, regardless of host.

Objects, back to back, no alignment beyond what is shown:

  Data record:  [len:u32] [data: len bytes] [pad: 0 or 1 byte] [len:u32]
                  pad = 1 byte (value undefined, write 0) when len is odd
                  the two len words must be identical
                  len bit 31     = "record has an error" flag
                  len bits 30:24 = must be 0
                  len bits 23:0  = byte count, 1..16,777,215 (never 0)

  Tape mark:            0x00000000
  End of medium:        0xFFFFFFFF   (forward reading stops here; position
                                      stays before it)
  Erase gap:            0xFFFFFFFE   (repeated; skipped when read)
  Half-gap (forward):   0xFFFEFFFF   (a gap cut in half by an odd record)
  Half-gap (reverse):   0xFFFF0000..0xFFFF00FF, 0xFFFF8000..0xFFFF80FF
  Reserved:             all other 0xFF000000..0xFFFFFFFD

A minimal tape: one 80-byte record, then two tape marks, 96 bytes in all:
  50 00 00 00 | 80 bytes | 50 00 00 00 | 00 00 00 00 | 00 00 00 00
```

What VMS on simh's VAX will put in a file, as far as the controller code
shows: data records (at most 65,536 bytes each on these controllers),
tape marks, and sometimes one end-of-medium marker. Gaps can appear only
in images made by other simulators (in practice, HP ones). Error flags
appear only in images made on purpose.

---

## 2. The container

- **A plain host file.** There is no file header, magic number, trailer,
  or embedded density, label, or capacity. simh can't tell a SIMH-format
  image from any other format by looking at it. The user names the
  format when attaching (§10), and SIMH is the default. The `.tap`
  extension is a convention only. simh doesn't check it.
- **Byte order.** Every multi-byte metadatum is little-endian on every
  host. simh's file layer byte-swaps on big-endian hosts. Record data is
  a byte string and is never swapped.
- **Offset 0 is BOT.** The first object starts at offset 0.
- **End of file is end of medium.** Reading past the last object, or
  meeting a partial (fewer than 4 bytes) metadatum at the end of the
  file, is the same as meeting an end-of-medium marker (§5).
- **Size.** There is no inherent size limit. Positions are 64-bit file
  offsets in simh builds with large-file support, which is the normal
  build. A simulated drive's "capacity" is a separate soft limit kept
  outside the file (§8).
- **An empty file** (0 bytes) is a valid, blank tape. Reading it gives
  end of medium at once.

---

## 3. Objects

The file is a sequence of objects with no gaps between them. The decoder
reads one 32-bit word at the current position and classifies it:

| Word (as u32)              | Meaning                                   | Size of object |
|----------------------------|-------------------------------------------|----------------|
| `0x00000000`               | tape mark                                 | 4 bytes        |
| `0xFFFFFFFF`               | end of medium (EOM) marker                | 4 bytes, see §5 |
| `0xFFFFFFFE`               | erase gap marker                          | 4 bytes        |
| `0xFFFEFFFF`               | half-gap, as seen reading forward         | see §6         |
| `0xFFFF0000`–`0xFFFF00FF`  | half-gap, as seen reading in reverse      | see §6         |
| `0xFFFF8000`–`0xFFFF80FF`  | half-gap, as seen reading in reverse      | see §6         |
| other `0xFF000000`–`0xFFFFFFFD` | reserved: never write these          | —              |
| bits 30:24 zero, bits 23:0 nonzero | data record length word (leading) | 8 + len + (len odd ? 1 : 0) |
| anything else              | invalid (corrupt image)                   | —              |

Because a record's length word must have bits 30:24 zero, a length word
can never be mistaken for a marker. Every marker has bits 30:24 all ones,
or is exactly zero.

### 3.1 Data records

```
offset  size          content
0       4             length word L (little-endian)
4       n             data bytes, n = L & 0x00FFFFFF
4+n     n odd ? 1 : 0 pad byte (undefined; write 0)
4+n+p   4             length word L again (must equal the first, bit for bit)
```

Total object size: `8 + n + (n & 1)`, which is always even.

- **The length word:**
  - **bit 31, the error flag.** 1 means the record was recorded with an
    error. Its data is present and readable, but a read reports a data
    error (§7.1).
  - **bits 30:24** must be zero.
  - **bits 23:0** hold the exact byte count `n`, which must be nonzero.
    The format's maximum is 16,777,215.
- **The trailing length word** repeats the leading one exactly, error
  flag included, so the record can be read backward. A forward reader
  checks that the two words match and calls a mismatch an invalid record
  (§7.1). A reverse reader takes the trailing word as authority and
  doesn't check the leading one.
- **The pad byte.** Data is padded to an even size, but the length word
  holds the exact, possibly odd, count. simh writes as the pad byte
  whatever byte follows the data in the caller's buffer, so readers must
  ignore its value.
  **Note to the clean side:** govax should always write 0.
- **No zero-length records.** A zero length word is a tape mark. simh
  treats a request to write zero bytes as a successful no-op that writes
  nothing.
- **Practical maximum for VMS.** The VAX tape controllers in simh read
  at most 65,536 bytes per record. A longer record reads as "invalid
  record length" (§9). VMS itself never writes blocks over 65,535 bytes.
- **Alignment.** Records begin wherever the previous object ended. Since
  every object's size is even, objects always start on even offsets in a
  well-formed image. They are not 4-aligned in general: a record with
  n = 5 occupies 14 bytes.

### 3.2 Tape marks

A single word `0x00000000`. It is the file separator, and in tape terms
it is "end of file" (EOF on tape, not to be confused with the end of the
host file). Reading one reports "tape mark", and the position moves past
it in either direction. Two consecutive tape marks are the conventional
*logical end of tape* (LEOT): the end of recorded data. That convention
belongs to the operating systems, not to this format. The format has no
special double-tape-mark object. simh does use the convention in one
optional positioning mode (§7.4).

### 3.3 End-of-medium marker

A single word `0xFFFFFFFF`. It marks the end of recorded data as if the
file ended there. Anything after it is unreachable to forward reads. It
is written by the "erase to end of tape" operation (§7.3). See §5 for
how it differs from the physical end of the file.

### 3.4 Erase gaps

Runs of `0xFFFFFFFE` words stand for a stretch of erased tape. They are
written only by the erase-gap and erase-record operations, and only in
SIMH format. Readers skip them transparently. §6 covers their full rules,
including the half-gap words.

---

## 4. Worked examples (hex dumps)

**4.1 Two records and a double tape mark.** Record 1 is 80 bytes, record
2 is the 3 bytes `41 42 43`:

```
0000: 50 00 00 00                      leading length 80
0004: <80 data bytes>
0054: 50 00 00 00                      trailing length 80
0058: 03 00 00 00                      leading length 3
005C: 41 42 43 00                      3 data bytes + pad byte (0)
0060: 03 00 00 00                      trailing length 3
0064: 00 00 00 00                      tape mark
0068: 00 00 00 00                      tape mark
006C: (end of file = end of medium)
```

**4.2 A record flagged as bad.** 512 bytes with the error flag set:

```
00 02 00 80 | 512 data bytes | 00 02 00 80
```

**4.3 A tape explicitly erased after one record.** An 8-byte record,
then an EOM marker. Any bytes after the marker are stale and ignored:

```
08 00 00 00 | 8 data bytes | 08 00 00 00 | FF FF FF FF | (stale bytes ...)
```

**4.4 simh's own self-test image layout.** This shows what a simh-made
file can contain. In order:

- file 1: records, a tape mark, then a run of gap markers
- file 2: records, a tape mark
- a final tape mark
- an EOM marker `FF FF FF FF`
- a lone garbage word `19 00 00 00`

simh reads this cleanly up to the EOM marker. The garbage after the
marker is deliberately unreachable.

---

## 5. End of medium, and where the data ends

There are three different "ends":

1. **Physical end of file.** The host file has no more bytes, or fewer
   than 4 remain. Reads report *end of medium*.
2. **EOM marker (`0xFFFFFFFF`).** Behaves exactly like the physical end
   of file for forward reads, and also for erase-gap logic (§6), but
   leaves the rest of the file in place.
3. **Logical end of tape** (two tape marks). An operating-system
   convention. To the format these are just two tape marks, and reading
   past them continues normally into whatever follows.

**Position at EOM.** A forward read that meets EOM, whether physical or
a marker, does not move: the position stays *before* the marker or at
the end of the file. This is reported as "position not updated" (§7.5).
The exception is a forward read that first skipped one or more gap
markers and then met EOM. The position then moves past the gap, to just
before the marker or EOF.

**simh never truncates.** No simh tape operation shortens the host file,
except the AWS format's writes (an appendix format). When a record is
written in the middle of an existing image, the old bytes after the new
object stay in the file:

- If the new object ends exactly where an old object ended, the old
  objects after it are still well-formed and readable. For example, a
  label rewritten with one of the same length.
- If not, the next forward read lands in the middle of old data. It
  usually sees an implausible length word, or leading and trailing words
  that don't match, and reports an invalid record. That is simh's
  equivalent of reading the garbled zone after a rewrite on real tape.
- The operating system protects itself by writing tape marks after its
  last file and never reading past its logical end. The "erase" operation
  writes an EOM marker for the same purpose.

**simh's "end of tape data" bookmark.** Besides the file, simh keeps an
in-memory high-water mark for each attached unit, the position past
which a read reports EOM:

- At attach, it scans the whole image (§10.2) and sets the mark to where
  the scan stopped. That is the end of the last good object: just before
  the first EOM marker, the end of file, or the first invalid object.
- Each write that ends beyond the mark moves the mark there.
- A forward read that meets EOM at once sets the mark to the current
  position.

The practical upshot: after attach, simh treats the first malformed spot
in an image as the end of medium, not as an error to report on every
read.

**Note to the clean side: truncate or not?** govax has two options.

- **(a) Do as simh does.** Write in place and leave the tail. Images stay
  byte-identical to simh's when both do the same sequence.
- **(b) Truncate the file after the last object written.** This is
  closer to real tape, where nothing past the last write is readable, and
  leaves a file that is always well-formed. simh reads such a file fine,
  since its end of file is end of medium.

  The catch is that the two differ when software deliberately reads past
  what it just wrote. VMS doesn't do that in normal use; confirm it with
  a probe. A middle way: truncate only when a write lands before the
  current end and the tail would no longer be well-formed.

Whatever you choose, record it in the phase doc.

---

## 6. Erase gaps in full

Only the SIMH format supports gaps. In E11 format, gap writes are
accepted and do nothing. None of the VAX controllers in simh (TQ, TS,
TU) ever write gaps: the TQ's "erase gap" command is accepted and does
nothing to the file. So a VMS-written image never contains gap markers.
A govax reader still has to skip them, since images from other sources
(HP simulators, hand-made test images) may contain them.

### 6.1 Representation

A gap of G bytes is written as G/4 words of `0xFFFFFFFE`. If G is
2 mod 4, a half-gap word is written first (§6.3). G is always even.

### 6.2 Reading through gaps

Reading forward or in reverse, gap markers are skipped one word at a
time until something else turns up. The position advances past each one.
If what follows is:

- **a record:** the record is read normally, and the position change
  includes the skipped gap.
- **a tape mark:** reported as a tape mark, position past it.
- **an EOM marker or the end of file (forward):** reported as end of
  medium, with the position after the gap (§5).
- **BOT (reverse):** reported as BOT, with the position at 0.

**Runaway detection.** If the simulated drive has had a recording
density set, a gap longer than 25 feet at that density counts as a
runaway tape and stops the operation. That is 25 × 12 × bpi bytes: for
example, 480,000 bytes at 1600 bpi. Hitting EOM or end of file while
inside a gap also counts as runaway. If no density is set, gaps of any
length are skipped silently. None of the VAX controllers set a density,
so on simh's VAX gaps are always transparent.

### 6.3 Half-gaps: gaps cut by odd-sized overwrites

A gap is a run of 4-byte words, but records are only 2-aligned (§3.1). A
record written over the beginning of a gap may end halfway through a gap
word. To keep the image readable, the gap word value was chosen so that
a half of it is still recognizable.

*Forward case.* Suppose a gap starts at offset G. A record with n = 5 is
written at G and occupies G … G+13. Bytes G+14 and G+15 are the last two
bytes of an old gap word `FE FF FF FF`, so they are `FF FF`. A forward
reader at G+14 reads `FF FF FE FF`, which is `0xFFFEFFFF`, the forward
half-gap word. On seeing it, the reader backs up 2 bytes from where the
word ended (net +2 from where it started) and goes on reading whole gap
words from G+16.

*Reverse case.* A reverse reader coming back through that gap reaches
the 4 bytes G+12 … G+15. These are the two high bytes of the record's
trailing length word, then `FF FF`. The two high bytes are bits 23:16
(any value) and bits 31:24 (`00`, or `80` with the error flag). So the
word reads as `0xFFFF00xx` or `0xFFFF80xx`. This is why bits 30:24 of a
length must be zero: it makes this pattern unambiguous. On seeing a word
in either range, the reverse reader moves forward 2 bytes (net −2 from
where it started) and goes on. The next 4 bytes back are the record's
trailing length word.

*Odd-sized gap.* When a gap's size is 2 mod 4, the writer first writes
the half-gap word `0xFFFEFFFF` at the gap's start. It then backs up 2
bytes and writes whole `0xFFFFFFFE` words, so the gap begins `FF FF` and
then whole words follow. Forward, the first word reads `0xFFFEFFFF`, and
the reader resyncs by 2. In reverse, the last 4 bytes read are the end
of whatever came before plus `FF FF`:

- a tape mark before it reads `0xFFFF0000`;
- a record's trailing length before it reads `0xFFFF00xx` or
  `0xFFFF80xx`;
- an earlier gap word before it reads `0xFFFFFFFF`.

So a reverse reader treats `0xFFFFFFFF` as a half-gap too. That is safe
only because the position never goes beyond a real EOM marker, so a
reverse reader never meets one.

*Known limitation.* simh's writer can produce an invalid image when an
overwrite leaves exactly 2 bytes of gap. simh accepts that, as it
accepts that a record overwriting another record produces garbage.

### 6.4 Writing gaps (erase-forward rules)

These rules matter only if govax ever writes gaps. It probably shouldn't
need to (Note in §11).

- **The size requested:**
  - *erase gap*: a length in tenths of an inch, which needs a density;
    bytes = tenths × bpi / 10.
  - *erase record forward*: n + 8 bytes, which erases an n-byte record
    in place.
  - *erase record forward with n = 0*: erases a single 4-byte marker.
- **Starting at the current position, simh walks the existing objects**
  to give them to the gap, until the requested size is used up:
  - An EOM marker or the end of file takes all the rest. The gap may
    extend the file.
  - A tape mark or gap word takes 4 bytes. A forward half-gap word takes
    2.
  - A length word whose record would run past the end of file is treated
    as an overwritten tape and takes all the rest.
  - **A data record:**
    - *the record is too small for what's left of the request:* if its
      total size is less than the bytes still needed plus 10 (the
      smallest legal record, 2 data bytes and two length words), the
      whole record goes to the gap.
    - *otherwise:* the record is *truncated from the front*. New
      length words, for the remaining data length, are written at the
      gap's end and at the record's old trailing position, keeping the
      error flag. The record keeps its tail bytes as its data.
  - A request for exactly one marker (4 bytes) succeeds only if the
    position is on a tape mark, an EOM marker, or a gap word. Otherwise
    it fails as "invalid record length", with the position unchanged.
- The gap is then written as in §6.1, starting at the original position,
  and the position moves to the end of the gap.
- **Erase reverse:**
  - For a single marker: a tape mark just before the position is
    replaced by a gap word. An existing gap word is left as it is. A
    record there is an error.
  - For a record: only an exact overlay of the record just before the
    position is allowed (requested size = that record's n + 8). It is
    erased as above, and the position moves to the start of the gap.

---

## 7. Operations: what each one does to the file and the position

This is the behavioral model simh implements over the format. govax's
own tape driver will have its own model, built to give VMS's driver
what it expects, but the file-level effects should match these so
images interchange. Statuses are simh's names: OK, TAPE MARK, BOT, EOM,
INVALID RECORD, RECORD ERROR, I/O ERROR, WRITE PROTECTED, UNATTACHED,
RUNAWAY, and LEOT.

### 7.1 Read forward

1. If the position is at or past simh's end-of-data mark (§5), the read
   reports EOM; the position doesn't change.
2. Read words, skipping gap words (§6.2).
3. On a **tape mark**: TAPE MARK, position past it.
4. On **EOM or the end of file**: EOM, with the position as in §5.
5. On a **length word**:
   1. Take n from bits 23:0 and find the trailing word at
      `pos + 4 + n + (n & 1)`.
   2. If that word doesn't equal the leading word bit for bit (or can't
      be read): INVALID RECORD, position not updated.
   3. If n is larger than the caller's buffer: INVALID RECORD, position
      not updated. A record isn't truncated.
   4. Otherwise deliver the n data bytes and move the position past the
      trailing word. If the error flag is set, the status is RECORD
      ERROR, but the data is delivered and the position moves.
6. On a host read failure: I/O ERROR, position not updated.

### 7.2 Read reverse

1. If the position is at BOT, the read reports BOT. For SIMH format,
   BOT means position < 4.
2. Read words backward (the word ending at the position), skipping gap
   words and handling reverse half-gaps (§6.3). If this backs into BOT:
   BOT, position 0.
3. On a **tape mark**: TAPE MARK, position before it.
4. On a **length word** (the trailing one): take n and move the position
   to the record's leading word.
   - If n is larger than the buffer: INVALID RECORD, but the position
     has already moved to the record's start.
   - Otherwise deliver the data in normal (forward) byte order. The
     caller reverses it if it is emulating a reverse-reading drive.
   - The error flag gives RECORD ERROR, as in 7.1.
   - The leading word isn't checked.

### 7.3 Writes

All writes fail with WRITE PROTECTED if the unit is write-locked, and
the position stays put.

- **Write record.** At the current position, write: leading length, the
  data, a pad byte if n is odd, trailing length. The position moves past
  the record. A length of 0 is a no-op. A caller may pass a length with
  the error flag set, and it is written as given. Bytes after the new
  record are left as they were (§5).
- **Write tape mark.** Writes `00 00 00 00` at the position and moves
  past it.
- **Erase to end of medium ("write EOM").** Writes `FF FF FF FF` at the
  position. The position does *not* move, so the next forward read
  reports EOM. It also sets "position not updated". The file isn't
  truncated. A variant does the same and then rewinds.
- **Write gap / erase record.** See §6.4. SIMH format only.

### 7.4 Spacing and positioning

- **Space records forward or reverse, n times.** Works like read, but
  doesn't move data. Each step stops early on a tape mark (status TAPE
  MARK, position past it in the direction of travel), on EOM, on BOT, or
  on an error. Spacing over a record with the error flag set is *not*
  an error: only reads report the flag. The count skipped is returned.
- **Space files forward or reverse, n times.** Space records until a
  tape mark, n times.
  - *Forward*: stops with EOM at the end of data.
  - *Reverse*: stops with BOT. The count of files skipped is returned.
- **Forward file spacing with LEOT detection** (an optional mode the TQ
  uses when TMSCP asks for it). Before starting, simh checks whether the
  object just behind the position is a tape mark. While spacing, if it
  passes a tape mark immediately after another one (no records between),
  it backs up over the second one and stops with status LEOT. So the
  position ends between the two marks, and that file isn't counted.
- **Rewind.** Position 0.
- **"Objects" positioning** (TMSCP's object count). Counts records and
  tape marks alike as objects.

### 7.5 "Position not updated" and the retry idiom

When a forward operation fails without being able to work out a record's
extent, simh leaves the position where it was and sets a "position not
updated" flag. This happens on an invalid record, a host I/O error, or
EOM at once. If the next operation is *space record reverse*, simh skips
that one backspace, because the tape is already at the start of the
failing record. It then clears the flag. This mimics a real drive's
"read, error, backspace, retry" recovery on drives that have no
"position lost" status.

simh's design note gives the full matrix:

| Operation              | Tape mark       | EOM / end of file                    | Write locked | Data error |
|------------------------|-----------------|--------------------------------------|--------------|------------|
| read forward           | error, PU       | error ("bad tape"), PNU              | ok           | error, PNU |
| read reverse           | error, PU       | n/a                                  | ok           | error, PNU |
| write                  | n/a             | n/a                                  | error, PNU   | error, PNU |
| space records forward  | error, PU       | error, PNU                           | ok           | error, PNU |
| space records reverse  | ok              | n/a                                  | ok           | error, PNU if the length word was bad, else PU |
| space files forward    | error, PU       | error, PNU                           | ok           | error, PNU |
| space files reverse    | ok              | n/a                                  | ok           | error, PNU if the length word was bad, else PU |
| write tape mark, erase, write gap | n/a  | n/a                                  | error, PNU   | error, PNU |

PU = position updated, PNU = position not updated. An unattached unit is
"not ready", PNU, for every operation. Runaway (density set) is an
error, PU.

Intelligent controllers report "position lost" instead of relying on
this. On a data error, an invalid record, or EOM, the TQ (TMSCP) marks
the unit position-lost (§9).

---

## 8. Drive state that lives outside the file

None of these are in the image. Each is a property of the simulated drive
or of the attach.

- **Capacity / EOT.** Each unit has a capacity in bytes of *file
  position*, metadata included. If it is nonzero and the position is at
  or past it, the drive is at EOT.
  - Writes keep working past EOT. The controller reports the EOT
    condition to the operating system, which then ends the volume and
    starts the next one. So capacity is how a multi-volume BACKUP gets
    triggered on simh.
  - Defaults: the TQ's TU81 has 180 MiB (180 × 2^20 = 188,743,680 bytes).
    A TK50 has 94 MiB, a TK70 300 MiB.
  - `SET MUAn CAPACITY=m` sets m × 10^6 bytes. Note the different unit
    from the defaults. 0 means unlimited.
- **Write lock.** `ATTACH -R` or `SET <unit> LOCKED`. A file that can't
  be opened read-write is attached read-only automatically, with a
  message.
- **Density.** Used only for gap runaway detection and gap sizing (§6).
  It isn't recorded in the file. The VAX controllers don't set it.
- **Format.** SIMH, E11, and the others in the appendix. Chosen at
  attach or with `SET <unit> FORMAT=`.

---

## 9. How simh's VAX tape controllers use the format

The author's simh is a VAX 8600, which has three tape controllers.

| VMS device | simh device | Hardware | Notes |
|------------|-------------|----------|-------|
| MUA0:–MUA3: | TQ | TMSCP controller. On a UNIBUS VAX like the 8600 the default drive type is **TU81** (9-track, 180 MiB), which VMS shows as "TU81". `SET TQ TK50` etc. change it. | The usual choice. |
| MSA0: | TS | TS11 | Single unit. |
| MTA0:–… | TU | TM03 Massbus formatter, TE16/TU45/TU77 | |

What these controllers do to the file, which is what VMS's operations
become:

- **Write.** One VMS write of n bytes becomes one SIMH data record of n
  bytes. Records are never merged or split.
- **Write tape mark.** One tape mark.
- **TMSCP "erase" (TQ).** An EOM marker at the current position, then a
  rewind. **TMSCP "erase gap".** Nothing in the file.
- **Reads** ask for at most **65,536 bytes**. A longer record fails as
  invalid (on the TQ, "format error" plus position lost).
- **Read results:**
  - A record with the error flag set fails as a drive or data error on
    the TQ, which marks position lost. *Observed otherwise:* on simh
    V4.0-0 (git commit 47b7ddab), VMS's read of such a record stopped
    the simulator with an internal I/O error, as the forward space below
    does (drv198's second run, 2026-12-20; `testdata/simh/tqflag`). A tape mark gives TMSCP's
    "tape mark" status.
  - EOM gives TMSCP's data error, plus position lost. On a 9-track drive
    that is how "no more data" looks.
  - BOT gives TMSCP's BOT status.
- **Write past capacity.** Succeeds, with EOT reported (§8). On the TQ,
  every command's end packet carries TMSCP's EOT flag while the position
  is at or past capacity. A write or tape mark that ends there also
  raises a serious exception.
- **TMSCP position-with-LEOT-detection.** Uses the double-tape-mark rule
  (§7.4).
- **Rewind and unload.** Position 0. An unload also detaches, on the TS.
- **Spacing forward from the end of the file.** Observed, not read
  from any source: simh V4.0-0 (git commit 47b7ddab) stops the whole
  simulator when a forward space starts at the end of the file and no
  EOM marker is there. The console shows `%SIM-ERROR: Unexpected
  internal error while processing event for TQ0 which returned 66 - I/O
  error`, then `sim>`. VMS's command never completes. drv198's first
  run met it with a SKIPRECORD issued after the two tape marks that end
  the data of a reel VMS wrote (2026-12-20). A *read* there is safe. It
  returns position lost, as EOM does. This is simh's defect, not the
  format's, and govax needn't copy it. A probe on simh must not space
  forward past a reel's last tape mark. `testdata/simh/tqeof` has a
  program that reproduces it, and a report for simh's developers.

**Inference.** Nothing in these controllers writes gap markers or sets
the error flag. So an image VMS wrote on simh's VAX contains only data
records, tape marks, and possibly one EOM marker. Bytes after the last
tape marks may be stale (§5).

---

## 10. Operating simh with tape images

### 10.1 ATTACH

`ATTACH [switches] MUA0 file`:

| Switch | Effect |
|--------|--------|
| (none) | Open read-write. Create an empty file if missing. Fall back to read-only if it can't be written. |
| `-R` | Read-only. The unit is write-locked. |
| `-E` | The file must already exist. |
| `-N` | Create a new, empty file, replacing any existing one. |
| `-F fmt` | Image format: `SIMH` (the default), `E11`, `TPC`, `P7B`, `AWS`, `TAR`, `ANSI-VMS`, `ANSI-RSX11`, `ANSI-RT11`, `ANSI-RSTS`, `ANSI-VAR`, `FIXED`, `DOS11`. TPC, TAR, the ANSI-* formats, FIXED, and DOS11 are always read-only. |
| `-B n` | Record size: for TAR and FIXED images, and the block size of ANSI-VMS, -RSX11, and -VAR images. Between 14 and 65,535. |
| `-V` | After the attach scan, summarize the image: total data bytes, record count, tape mark count, and any unexpected status. |
| `-L` | List record sizes and counts, and gaps. |
| `-D` | Trace the structure while scanning. |
| `-X file` | Export: convert the attached image, of any format, to a new SIMH-format file. |
| `-Q` | Quiet. |

Detach with `DETACH MUA0`.

### 10.2 The attach scan

At every attach, simh reads the whole image from BOT:

1. Each object is read forward, then read back in reverse, then spaced
   over forward. simh checks that the three agree on status, length, data,
   and position.
2. It stops at EOM or the first failure. There it sets its end-of-data
   bookmark (§5) and rewinds.
3. It prints `MUA0: Tape Image 'file' scanned as SIMH format`, plus
   details if the scan ended on anything other than a clean EOM or `-V`
   or `-L` was given. Examples: `After processing N bytes of tape data
   ...`, `Read Tape Record Returned Unexpected Status: ...`,
   `N bytes of unexamined data remain in the tape image file`.
4. If there are more distinct record sizes than twice the number of tape
   marks, simh warns that the format may be wrong.

The attach still succeeds after any of these messages.

**Note to the clean side.** `ATTACH -V -L MUA0 file` on simh is the
handiest oracle for "is govax's image well-formed?". A good image gives
"scanned as SIMH format", no "Unexpected Status" line, and no "remain"
line, except a stale tail after an EOM marker. Byte for byte, the
reverse reads and forward reads must agree.

### 10.3 Sharing a file between simh and govax

- simh keeps the file open while attached and writes through buffered
  host I/O. Writes reach the file at a flush, which happens when the
  simulator stops (Ctrl/E to the `sim>` prompt), at a unit reset, or at
  DETACH. So **detach in simh, or at least stop the simulator, before
  govax reads a tape that simh wrote.** Don't attach a file in simh
  while govax has it open.
- simh does no file locking. A collision isn't detected.
- simh's attach scan runs once at attach. If govax changes the file while
  simh has it attached, simh's end-of-data bookmark is stale. Re-attach.
- The image carries no drive type, density, or capacity. Attach the same
  file to MUA0: (TU81) or MSA0: and VMS sees the same records.

### 10.4 Making test images without VMS

- `ATTACH MUA0 -FX ANSI-VMS out.tap file1,file2,...` builds, in memory,
  an ANSI-labeled tape holding those host files, and writes it to
  `out.tap` as a SIMH image. VMS can MOUNT the result (`MOUNT MUA0:
  SIMH` for the volume label `SIMH`) and COPY from it. It is a quick
  source of fixtures. The structure is simh's construction (Appendix B),
  not VMS's own output, so treat it as a convenience and get the real
  layouts from VMS.
- `ATTACH MUA0 -X out.tap in.tap` re-exports an existing image. This
  normalizes it: gaps dropped, stale tail dropped. It stops at the first
  record carrying the error flag.

---

## 11. Notes to the clean side (design advice, not format)

1. **Support SIMH format first, and probably only.** It is simh's default
   and what VMS on simh writes. Reading E11 costs a few lines (Appendix
   A), and the other formats are not needed for the goals stated
   (sharing tapes with simh's VMS).
2. **Read robustly, write conservatively.**
   - *Reading:* skip gap words and both kinds of half-gap. Check the
     trailing length on forward reads. Treat a partial word at the end
     of file as EOM. Treat any length word with bits 30:24 nonzero, or
     whose record runs past the end of file, as invalid.
   - *Writing:* never write gaps, reserved markers, or zero-length
     records. Always zero the pad byte. Keep records at 65,535 bytes or
     less.
3. **Decide the tail policy (§5) and the EOM-marker policy.** For
   example, should "erase" or VMS's INITIALIZE write an EOM marker, as
   simh's TQ does on TMSCP erase, or truncate? Write the decision down.
4. **Model the position as a byte offset**, as simh does. Then govax's
   position after any sequence of operations matches simh's, which helps
   when comparing probe runs.
5. **BOT is "position < 4"**, in practice position 0, since objects
   start on even offsets.
6. **Capacity and EOT** are govax's to choose. To match simh's TU81 by
   default, use 188,743,680 bytes of file position, metadata included,
   with EOT reported after the write that crosses it (§8). That is what
   makes VMS BACKUP ask for the next volume. Multi-volume tapes are one
   file per volume.
7. **Error-flagged records** give a cheap way to test VMS's
   parity-error paths. Set bit 31 in both length words.
8. **Byte order.** Use `encoding/binary.LittleEndian` for every
   metadatum. Never swap data bytes.
9. **Test vectors to build:**
   - **Basic:** the hex examples in §4. An empty file. A file of just
     one tape mark. Odd-length records (1, 3, 79, 81 bytes) to check the
     pad byte and reverse reading. A 65,535-byte record and a
     65,536-byte one: the second must be refused by the read buffer, as
     simh's TQ refuses it.
   - **Errors:** an error-flagged record. A file whose trailing length
     doesn't match. A file that ends in the middle of a record.
   - **End of data:** a file with an EOM marker followed by garbage.
   - **Gaps:** a gap run before a record, a gap at BOT read in reverse,
     and the half-gap cases of §6.3, laid out exactly as the byte
     diagrams there show.
10. **The round trip with simh** is the acceptance test:
    1. govax writes an image. `ATTACH -V -L` in simh scans it clean, and
       VMS on simh reads it.
    2. VMS on simh writes an image. govax reads every record, and its
       record-size list matches simh's `-L` listing.

    The later phases (ANSI labels, VMS's directory on tape, BACKUP save
    sets on tape) build on that.
11. **What the format doesn't say** is everything above records and tape
    marks. That covers:
    - the labels (VOL1, HDR1–HDR4, EOF1–EOF4, EOV1–EOV4);
    - how many tape marks end a file, a volume, or a multi-volume set;
    - how RMS lays out records in blocks (fixed, variable with ASCII
      record control words, spanned);
    - how BACKUP blocks its save set on tape.

    All of it comes from VMS's output on simh (probes), DIGITAL's
    manuals, and the ANSI standard for labeled tape (ANSI X3.27). Don't
    take it from Appendix B, which is only what simh *generates* for
    its synthetic tapes.

---

## Appendix A. simh's other image formats

These are for recognizing or converting images. None is needed for
sharing tapes with VMS on simh.

- **E11 (from the Ersatz-11 emulator).** The same as SIMH format except
  that **odd-length records are not padded.** The trailing length
  follows the last data byte directly, and objects may start on odd
  offsets. Same markers, but gap writes do nothing. A SIMH reader handed
  an E11 file with an odd-length record goes wrong at once: its trailing
  length check fails. Since nothing in the file says which format it is,
  the user has to say. **Caution:** an E11 file with only even-length
  records is byte-identical to a SIMH file.
- **TPC.** Each record is a 16-bit little-endian length, then the data
  padded to even, with *no trailing length*. 0 is a tape mark. `0xFFFF`
  at the end of file is end of medium. simh treats TPC as read-only. To
  read in reverse, it builds an index of record offsets at attach. That
  scan wants a double tape mark somewhere, and rejects files without
  one.
- **P7B (Paul Pierce's 7-track format).** A plain byte stream, one byte
  per tape character:
  - bit 7: start of record;
  - bit 6: parity;
  - bits 5:0: the data.

  A record runs from a byte with bit 7 set up to the next such byte. A
  record whose characters all have data-plus-parity equal to `0x0F` is a
  tape mark, written as the single byte `0x8F`. There is no end-of-medium
  marker.
- **AWS (IBM/Hercules virtual tape).** Each block has a 6-byte header of
  three 16-bit little-endian words:
  - the length of the block that follows;
  - the length of the previous block;
  - a flags word: simh accepts only `0x00A0` (a complete data record)
    and `0x0040` (a tape mark).

  The header is followed by the data. simh writes a trailing tape-mark
  header after the last record and truncates the file there. This is the
  one format where simh truncates.
- **TAR.** A host file presented as fixed-size records (default 10,240
  bytes; must be a multiple of 512), the last one possibly short, then a
  tape mark, then end of medium. Read-only.
- **FIXED, DOS11, and the ANSI-\* formats.** These aren't image files.
  They are tapes simh builds *in memory* from host files at attach,
  always read-only. They can be exported to a SIMH image with `-X`.
  - FIXED: a file as fixed records, text lines blank-padded,
    optionally converted to EBCDIC.
  - DOS11: DOS-11 14-byte headers with RAD-50 names, then 512-byte
    blocks.
  - ANSI-\*: see Appendix B.

## Appendix B. What simh's synthetic "ANSI-VMS" tape contains (informative only)

This describes simh's own generator, so a govax developer can recognize
a fixture made with §10.4. It is **not** a statement of what VMS writes.
Confirm every detail against VMS output before relying on it.

- **Object sequence:**
  - `VOL1` (80 bytes);
  - then, for each file: `HDR1`, `HDR2`, `HDR3`, and `HDR4` only if the
    name is longer than 17 characters (each label one 80-byte record);
    a tape mark; the data blocks; a tape mark; the same labels renamed
    `EOF1` to `EOF4`; a tape mark;
  - after the last file, two more tape marks.

  So the tape ends with three tape marks in a row, counting the one after
  the last file's EOF labels.
- **Labels:**
  - Labels are 80-byte ASCII records, blank-padded.
  - The volume label is "SIMH", standard level `3` in VOL1.
  - HDR1's system code is `DECFILE11A`. File sequence numbers count from
    `0001`. The generation number is `0001` and the version `00`.
  - Dates are written `cyyddd`: `c` is blank for 19xx and `0` for 20xx,
    `yy` the year, `ddd` the day of the year.
  - The block count is in EOF1.
- **Blocks:** 2,048 bytes by default (`-B`).
  - Text files are format `D`: variable records, each with a 4-digit
    ASCII length that counts itself. A block's unused tail is filled with
    `^`. HDR2's carriage control is blank, meaning carriage return
    implied.
  - Binary files are format `F` with 512-byte records and carriage
    control `M`. The last record is zero-padded.
- **HDR3** holds 64 hexadecimal digits of RMS file attributes, from fixed
  templates with the record size patched in. Learn their real encoding
  from VMS-written tapes, not from this.

## Appendix C. Key points for the clean side

These are the facts and open decisions most likely to shape govax's tape
design. Each points to the section with the detail.

1. **simh never shortens an image file.** A write in the middle of a
   tape leaves the old bytes after it in place. If the new object
   doesn't end on an old object's boundary, those bytes are garbage to a
   forward read. simh copes by scanning the image when it is attached
   and treating the first malformed spot (or the first end-of-medium
   marker) as the end of data (§5, §10.2). **Decision for govax:** write
   in place as simh does, or truncate after the last object written,
   which is closer to real tape and always leaves a well-formed file
   that simh reads correctly. Record the choice in the phase doc (§5,
   §11 item 3).

2. **What VMS on simh's VAX actually writes.** Only data records, tape
   marks, and possibly one end-of-medium marker (`FF FF FF FF`, from the
   TQ's TMSCP "erase" command, which also rewinds). One VMS write is one
   record, never merged or split. The controllers read at most 65,536
   bytes per record. Nothing in them writes erase gaps or sets the
   error flag (§9). govax must still *read* gaps and half-gaps, because
   images from elsewhere can contain them (§6), but needn't write them.

3. **Capacity is a soft limit, measured in file bytes.** On the author's
   VAX 8600, MUA0:–MUA3: are TU81s with a capacity of 180 MiB
   (188,743,680 bytes) of file position, metadata included. Writes past
   it still succeed. While the position is at or past capacity the TQ
   reports EOT to VMS, which is what makes VMS end the volume and BACKUP
   ask for the next one. Multi-volume tapes are one file per volume.
   `SET MUAn CAPACITY=m` counts m × 10^6 bytes, a different unit from
   the defaults, and 0 means unlimited (§8, §9, §11 item 6).

4. **Sharing a file with simh.** simh keeps the file open while it is
   attached and buffers its writes until the simulator stops, the unit
   is reset, or the file is detached. It does no file locking. So detach
   the tape in simh, or at least stop the simulator, before govax reads
   a tape simh wrote, and never have both open at once. simh scans an
   image only when it attaches it, so re-attach in simh after govax
   changes the file (§10.3).

5. **simh as a test oracle.** `ATTACH -V -L MUA0 file` scans a
   govax-written image: it reads every object forward and in reverse,
   checks that they agree, and lists the record sizes and counts. A
   clean result says "scanned as SIMH format", with no "Unexpected
   Status" line and no "remain" line (§10.2). The acceptance test is a
   round trip: govax writes an image that simh scans clean and VMS reads,
   and govax reads every record of an image VMS wrote (§11 item 10).

6. **Fixtures without VMS.** `ATTACH MUA0 -FX ANSI-VMS out.tap
   file1,file2,...` makes a SIMH image of an ANSI-labeled tape holding
   those host files (volume label `SIMH`), which VMS can mount and copy
   from. Its labels and blocking are simh's invention, not VMS's output.
   Use it for convenience only, and take real layouts from VMS (§10.4,
   Appendix B).

7. **Nothing in the file names its format.** There is no header or magic
   number. simh assumes SIMH format unless told otherwise. A SIMH image
   and an E11 image are byte-identical unless a record has an odd
   length: SIMH pads odd records to even, E11 doesn't (§2, Appendix A).
   govax should assume SIMH and treat a trailing-length mismatch as a
   corrupt record, not guess another format.

8. **Above the format is the probes' job.** The format knows only
   records, tape marks, end-of-medium markers, and gaps. ANSI labels,
   how many tape marks end a file or a volume, RMS's record blocking,
   how a tape "directory" works, and BACKUP's save-set layout on tape
   all come from VMS's output on simh, DIGITAL's manuals, and the ANSI
   labeled-tape standard. They don't come from this document or from
   simh's generator (§11 item 11).
