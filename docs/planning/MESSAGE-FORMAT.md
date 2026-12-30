# The message section format

A clean-room specification of what the VMS Message utility writes: the
message section, the pointer section, the vector that leads to them in
an image, and the object module that carries them to the linker.
govax's MESSAGE command writes these bytes, and govax's image activator
and `$GETMSG` read them.

## 0. Where this comes from

No manual gives this format. It was worked out on 2026-12-30 from files
that the VMS 7.1 MESSAGE (`Message T02-12`) and LINK (`V11-39`) made
from govax's own message sources, in the two probes of Phase 214:

- `testdata/msg214/vax`: object modules, ANALYZE/OBJECT's reports of
  them, listings, images, maps, and ANALYZE/IMAGE's reports.
- `testdata/msg214b/vax`: more images, and a capture of what the
  message services answer about them.

No VMS source, no VMS definition file, and no message file that VMS
supplies was read. DIGITAL's *VAX/VMS Internals and Data Structures*
(section 30.2, "System Message File Services") describes how `$GETMSG`
searches, and is cited where it explains a field.

**What "observed" means.** Every statement below was checked against
the bytes of the probe's files. The sections observed have 1 to 300
messages and one or two facilities. A field that had one value in
every file is described by that value, and its meaning is marked as
not known. **Unconfirmed** marks a rule that govax follows and the
probe did not exercise.

All numbers are little-endian. A *counted string* is one byte with the
length, then that many bytes of text. Offsets are from the first byte
of the structure that the table describes.

## 1. Summary

A message source compiles into one **message section**. The section
holds the messages of every facility in the source, sorted by their
values, with an index for a binary search and a table of the facility
names.

In an object module the section is a program section of its own,
`MSG$SECTION`. Three more program sections make a **vector** ahead of
it. LINK gathers them into one image section, flagged `ISD$V_VECTOR`,
that looks like this:

    +--------------------------+  the image section's first byte
    | vector header, 16 bytes  |
    +--------------------------+
    | offset to section 1      |  one longword for each module,
    | offset to section 2      |  in the order they were linked
    | ...                      |
    +--------------------------+
    | 0                        |
    +--------------------------+
    | section 1                |
    | section 2                |
    | ...                      |
    +--------------------------+

A **pointer section** takes a message section's place when the source
was compiled with `/FILE_NAME`. It holds the file specification of a
message file and no messages.

A **message file** is a shareable image that LINK made from message
object modules alone. Its only image section is the one above.

## 2. The message section

| Part | Where | Section 2.n |
| ---- | ----- | ----------- |
| Header | Offset 0, 40 bytes | 2.1 |
| Index blocks | Offset 40 | 2.2 |
| Message records | After the last index block | 2.3 |
| Facility table | After the last record | 2.4 |

The section ends with the facility table. It is not padded: MA's
section is 197 bytes.

### 2.1 The header

| Offset | Size | Value |
| ------ | ---- | ----- |
| 0 | byte | The kind of section: 0, messages. (1 is a pointer section, section 3.) |
| 1 | byte | 0 |
| 2 | word | 1234 (`%X04D2`) in every section |
| 4 | long | The section's size in bytes |
| 8 | long | The offset of the first index block: 40 |
| 12 | long | The offset of the facility table |
| 16 | long | The offset of the first message record |
| 20 | 20 bytes | 0 |

Whether the kind is a byte or a word is not known. The word at 2 is
taken as the mark of a section: govax's reader refuses bytes without
it.

### 2.2 The index

An index block is:

| Offset | Size | Value |
| ------ | ---- | ----- |
| 0 | word | The block's size in bytes, these 8 included |
| 2 | word | 123 (`%X007B`) in every block |
| 4 | long | 0 |
| 8 | 8 bytes each | The entries |

An entry is two longwords: a **code** and an **offset** from the
section's first byte.

The code is a message's condition value with the severity (bits 0 to
2) and the control bits (28 to 31) clear. A section does not store a
message's severity anywhere. `$GETMSG` takes the severity from the
value that it is asked about (case G03 of msg214b: one message answers
all eight severities).

A block holds 63 entries at most, which makes it 512 bytes. Entries
are in ascending order of their codes, as unsigned numbers.

**A section of 63 messages or fewer** has one block. Each entry's
offset is that of its message record, and is even.

**A larger section** has a root block at offset 40 and leaf blocks
after it. ML's 300 messages make a root of 5 entries and 5 leaves, of
63, 63, 63, 63, and 48 entries. A root entry's code is the last
(highest) code of its leaf, and its offset is the leaf's offset plus 1.
The odd offset is what tells a block's entry from a record's.

    0028  30 00 7B 00 00 00 00 00      root: 48 bytes, 5 entries
    0030  F8 81 F1 0B 59 00 00 00      up to 0BF181F8: block at 0058
    0038  F0 83 F1 0B 59 02 00 00      up to 0BF183F0: block at 0258
    ...
    0058  00 02 7B 00 00 00 00 00      leaf: 512 bytes, 63 entries
    0060  08 80 F1 0B E0 09 00 00      0BF18008: record at 09E0
    ...

**Unconfirmed:** a section of more than 3,969 messages (63 leaves) was
not made. govax's writer adds a level: the root's entries then name
blocks whose entries name leaves, and the blocks are laid out level by
level, the root first. govax's reader follows odd offsets to any
depth, and accepts a lower block only at a higher offset than the
block that names it.

### 2.3 A message record

| Offset | Size | Value |
| ------ | ---- | ----- |
| 0 | word | The record's size in bytes, this word and any padding included |
| 2 | 2 bytes | 0 |
| 4 | byte | 0 |
| 5 | byte | The FAO count (`/FAO_COUNT`) |
| 6 | byte | The user value (`/USER_VALUE`) |
| 7 | byte | 0 |
| 8 | byte | 0 |
| 9 | counted string | The identification |
| | counted string | The text |
| | byte | 0, when the record would otherwise have an odd size |

Bytes 4 to 7 are the four bytes that `$GETMSG` returns through its
OUTADR argument: the FAO count is OUTADR's second byte and the user
value its third (case G02). What bytes 2, 3, and 8 mean is not known.

The identification is the message's name without the facility's
prefix, or the name that `/IDENTIFICATION` gave. MESSAGE cuts a name
of more than 15 characters to 15 (E13). The symbol keeps its full
length.

The text is as the source has it, between its delimiters, with its
FAO directives.

Records are in ascending order of their codes, the order of the index.
The order of the source does not matter.

**A text of 256 bytes.** MESSAGE accepts one, writes all 256 bytes,
and writes a count byte of 0 (E06). A reader then sees an empty text
in a record with 256 bytes to spare. govax's writer does the same, so
that its output matches. govax's reader takes the count byte's word:
the text is empty.

    0048  20 00 00 00 00 00 00 00 00   32 bytes, no FAO, no user value
    0051  03 4F 4E 45                  "ONE"
    0055  11 74 68 65 20 66 ...        "the first message"
    0067  00                           padding

### 2.4 The facility table

| Offset | Size | Value |
| ------ | ---- | ----- |
| 0 | word | The size in bytes of the entries that follow |
| 2 | | The entries |

An entry is a word with the facility's number and a counted string
with its name. The number is bits 16 to 27 of the facility's codes, so
a facility that was defined without `/SYSTEM` has the customer bit:
facility 1001 is `%X0BE9`.

Entries are in ascending order of their numbers. A message that was
defined before any `.FACILITY` has facility 0 and no entry (E11).

    00BC  07 00                        7 bytes of entries
    00BE  E9 0B 04 4D 53 47 41         3049, "MSGA"

## 3. The pointer section

| Offset | Size | Value |
| ------ | ---- | ----- |
| 0 | byte | The kind of section: 1, a pointer |
| 1 | byte | 0 |
| 2 | word | 1234 |
| 4 | long | The section's size in bytes |
| 8 | counted string | The file specification, as `/FILE_NAME` gave it |

    0000  01 00 D2 04 19 00 00 00
    0008  10 50 52 4F 42 45 5F 44 ...  "PROBE_DIR:MAFILE"

`$GETMSG` opens the file when it first searches the section. A file
specification with a name only is looked for in SYS$MESSAGE, with the
type `.EXE` (case T03). A file that is not there is not an error: the
section has no messages (T02).

## 4. The vector

### 4.1 In an image

An image section with `ISD$V_VECTOR` (bit 17 of the descriptor's
flags) starts with these 16 bytes, the same in every file:

| Offset | Size | Value |
| ------ | ---- | ----- |
| 0 | long | 2 |
| 4 | long | 0 |
| 8 | long | 6 |
| 12 | 4 bytes | `01 01 16 65` |

The first longword is taken as the vector's type, 2 for messages. The
image activator also uses vectored sections for privileged shareable
images (the Internals book, chapter 21), which have another type.
govax's reader refuses any type but 2.

Bytes 14 and 15 are the instruction `JSB (R5)`. The longword at 8 is
their distance from itself. The Internals book (section 30.2.1.1)
describes the P1 vector of `JSB` instructions, one to each image's
message sections, that VMS's `$GETMSG` follows. govax does not execute
these bytes.

After the 16 bytes comes one longword for each section, then a
longword of 0. Each longword is **self-relative**: it holds the
address of its section minus its own address. The sections follow the
zero, one after another with no padding.

    0200  02 00 00 00 00 00 00 00 06 00 00 00 01 01 16 65
    0210  08 00 00 00                  section at 0210 + 8 = 0218
    0214  00 00 00 00                  the end of the list
    0218  00 00 D2 04 C5 00 00 00 ...  the section

The longwords are in link order, and `$GETMSG` searches the sections
in that order: when two modules define one value, the module that was
linked first answers (case G06).

The Internals book gives 41 as the greatest number of message sections
in an image. govax's reader stops at 41.

LINK also sets `ISD$V_PROTECT` (bit 18) on the image section. Message
sections make a read-only image section. Pointer sections make a
second one that is writable and copy-on-reference, with a vector of
its own, because their program sections are writable (section 5.2).

### 4.2 A message file

`LINK/SHAREABLE` of message object modules alone makes an image of
type shareable (`IHD$K_LIM`) with one image section, the vector's, at
virtual block 2. MAFILE.EXE is 3 blocks.

SET MESSAGE accepts such a file. It refuses with `SS$_IVSECIDCTL` a
program, an object module, a text file, and a shareable image whose
first image section is code (case M06). **Unconfirmed:** govax accepts
a shareable image whose first image section is a message vector,
whatever follows it.

## 5. The object module

### 5.1 The header and the symbols

The module header has the module's name and version (the phase doc's
log has the rules for the name) and a greatest record size of 2,048
bytes. The language processor's record is `Message T02-12`.

The program sections are one GSD record and the symbols are others. A
record of symbols is ended when the next symbol would take it past
2,048 bytes: ML's 301 symbols of 17 bytes each are records of 120,
120, and 61.

The first program section is `$ABS$`: byte alignment, flags `%X01C0`
(`EXE,RD,WRT`), allocation 0.

Each symbol is an absolute global definition in `$ABS$`, with a data
type of 0 and flags of `GSY$M_DEF` alone. Symbols are written in the
reverse of the order in which the source defined them. A facility's
`name$_FACILITY` counts as defined at its `.FACILITY`, so it comes
after the facility's messages:

    MSGA_THREE       0BE98018
    MSGA_TWO         0BE98012
    MSGA_ONE         0BE9800A
    MSGA$_FACILITY   00000BE9

`/NOSYMBOLS` leaves the symbols out. `/NOTEXT` leaves everything else
out: the module has `$ABS$` and the symbols.

### 5.2 The program sections

| Number | Name | Alignment | Flags | Allocation |
| ------ | ---- | --------- | ----- | ---------- |
| 1 | `MSG$SECTION` | byte | `%X0289`: `PIC,REL,RD,VEC` | The section's size |
| 2 | `MSG$AAAAAAAAAAA` | longword | `%X028D`: the same and `OVR` | 16 |
| 3 | `MSG$AAAAAAAAAAB` | longword | `%X0289` | 4 |
| 4 | `MSG$AAAAAAAAAAC` | longword | `%X028D` | 4 |

LINK orders program sections of like attributes by name, which puts
the three `MSG$A` sections ahead of `MSG$SECTION`. The overlaid first
and third are one copy however many modules there are: the 16 bytes
and the final zero. The second is concatenated: one longword a module.

A pointer module's sections are `MSGPTR$SECTION`, `MSGPTR$AAAAAAAA`,
`MSGPTR$AAAAAAAB`, and `MSGPTR$AAAAAAAC`, with the same alignments and
allocations. Their flags have `WRT` as well: `%X0389` and `%X038D`.

### 5.3 The text records

The TIR records hold, in this order:

1. Program section 2, offset 0: the 16 bytes of section 4.1, stored
   immediately.
2. Program section 3, offset 0: `STA_SB -1`, `STA_PB` section 1 offset
   0, `STO_PIRR`. The linker stores the self-relative longword.
3. Program section 4, offset 0: `STA_SB 0`, `STA_SB 4`, `STO_RB`. Four
   bytes of zero.
4. Program section 1, offset 0: the section's bytes, stored
   immediately in pieces of 128 bytes, the last one shorter.

Each location is set with `STA_PB` and `CTL_SETRB`. A TIR record is
ended when the next piece would take it past 2,048 bytes, and the next
record continues with no command between: ML's first record has the
first three steps and 15 pieces, and each record after it has 15. The
module ends with an end-of-module record of severity 0.

## 6. What govax's reader checks

A section comes from an image file that a user supplied, so the reader
(`internal/message/section`) trusts nothing in it:

- The header's size is at least the header and at most the bytes at
  hand. Every offset and every record lies within it.
- An index block's size is 8 plus a multiple of 8. A lower block is at
  a higher offset than the block that names it, so no chain of blocks
  can loop.
- The codes of the whole index ascend strictly. A section that fails
  this has no messages, since a binary search of it means nothing.
- A record's counted strings lie within the record.
- A vector lists 41 sections at most, each within the image section.

A section that fails a check is refused whole. Bytes that this
document marks as 0 or as not known are not checked, since a message
file from another VMS release may use them.
