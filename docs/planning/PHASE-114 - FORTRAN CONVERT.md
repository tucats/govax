# Phase 114 — FORTRAN CONVERT=

**Status:** planned 2026-11-22, by the author's answer 5 at the review of the errata survey
(`PHASE-113 - Fortran errata.md`, A.1.1 and "The author's answers"). Subtask 1, the survey,
done 2026-11-29 (Part A, below), accepted by the author the same day with every
recommendation ("The author's answers"); subtask 2, the probe's VMS run, is next, its
fixtures ready (`testdata/for114`). Needs
Phases 81 and 113.

## Goal

OPEN's `CONVERT=` other than `'NATIVE'`, today FOR's NOTIMP when the OPEN is done
(`internal/ftnrtl/mar/ftn_open.mar`; MANUAL.md's 14.7): FTNRTL converting unformatted
records' numbers between the VAX's formats and the others VAX FORTRAN names, on reading and
writing, in sequential, direct, and keyed I/O; the compiler's checks of the keyword, and
INQUIRE's answer.

## Sources

The VAX FORTRAN Language Reference Manual (1988) and the HP Fortran manual for the
keywords; VMS 7.1's FORRTL.EXE, run as a black box (Phase 80's survey's rule), for what
each conversion writes, through a probe like `testdata/for81`'s. Since the survey, also the
VSI LIB$ manual's CVT$ chapter (`CVT$CONVERT_FLOAT`), usable as DIGITAL's manuals are
(CLAUDE.md's second exception), since FORRTL turned out to do its conversions by calling it.

## Open questions (for subtask 1)

1. Which conversions V5.0's FORRTL has (the HP manual lists more than VAX FORTRAN had), and
   which this phase does. *Answered in A.2: VMS 7.1's FORRTL has all nine of the HP
   manual's names; the proposal (A.5, question 1) is all of them.*
2. IEEE's values the VAX can't hold (infinities, NaNs, denormals, numbers past F's range):
   what FORRTL does with each, on reading and on writing. *Asked of VMS by the probe's part C
   (what `CVT$CONVERT_FLOAT` returns for each) and part F (what FORRTL does with the
   failure); A.4.*
3. Whether `vaxfloat` holds the conversions, as for the CPU's, or FTNRTL's MACRO does them.
   *Answered by A.2: neither alone. FORRTL calls LIBRTL's `CVT$CONVERT_FLOAT`; govax's is
   proposed in Go over new formats in `vaxfloat`, and FTNRTL calls it as FORRTL does
   (Decision 1).*

## Part A: the survey (subtask 1, 2026-11-29)

### A.1 What the manuals say

The 1988 *VAX FORTRAN Language Reference Manual* has no CONVERT=. The HP Fortran manual
(`VMS-FORTRAN-LANGUAGE.txt`, 12.6.9 for OPEN, 12.5.7 for INQUIRE) has nine values, each a
byte order for integers and a format for each size of real:

| CONVERT= | Integers | REAL\*4, COMPLEX\*8 | REAL\*8, COMPLEX\*16 | REAL\*16 |
| -------- | -------- | ------------------- | -------------------- | -------- |
| `LITTLE_ENDIAN` | little-endian | IEEE S | IEEE T | IEEE X |
| `BIG_ENDIAN` | big-endian | IEEE S | IEEE T | IEEE X |
| `CRAY` | big-endian | (none given) | CRAY | (none given) |
| `IBM` | big-endian | IBM short | IBM long | (none given) |
| `FDX` | little-endian | VAX F | VAX D | IEEE X |
| `FGX` | little-endian | VAX F | VAX G | IEEE X |
| `VAXD` | little-endian | VAX F | VAX D | VAX H |
| `VAXG` | little-endian | VAX F | VAX G | VAX H |
| `NATIVE` | none: the default | | | |

INTEGER\*1 is the same in every order. Reading converts the file's form to the program's,
and "if a converted nonnative value is outside the range of the native data type, a run-time
message appears." INQUIRE's CONVERT= answers the name in effect, or `UNKNOWN` for a unit not
connected for unformatted transfer. The precedence, highest first: an OpenVMS logical name,
OPEN's CONVERT=, OPTIONS/CONVERT, the `/CONVERT` qualifier (the last two whole programs; the
first two a unit). The logical name's form is in the HP *User Manual*, which isn't here.

### A.2 What FORRTL does, found over govax (2026-11-29)

VMS 7.1's FORRTL.EXE (on the local system disk, `testdata/disks/rq0-ra92.dsk`) has the image
idents `FORRTL` and `VMS V6-002`; its text holds the nine names, in the order of OPEN's codes
(Phase 81: 0 none, 1 LITTLE_ENDIAN, 2 BIG_ENDIAN, 3 CRAY, 4 IBM, 5 VAXD, 6 VAXG, 7 FDX, 8 FGX,
9 NATIVE), the strings `LNM$DCL_LOGICAL` and `FOR$CONVERT!3ZL` (an `$FAO` control: the logical
name `FOR$CONVERTnnn`, the unit in three digits), and among its entries `FOR$IO_X_DA` (an array
item) beside the scalar ones. A MACRO program called it over govax (scratch programs, not
kept), and the first call govax couldn't answer was `CVT$CONVERT_FLOAT`, LIBRTL's documented
floating-point conversion routine (`%GOVAX-E-NOTIMPL`, then FOR$_FLOCONFAI, "floating point
conversion failed," with SS$_UNSUPPORTED as its secondary). A stand-in for the routine in
govax's LIBRTL that only logged its arguments (not kept) showed the rest:

- **The call.** `CVT$CONVERT_FLOAT(in, in_type, out, out_type, options)`, five arguments,
  `in` and `out` the same address: on a WRITE a copy of the item in FORRTL's own storage, on
  a READ the program's variable itself, after the bytes are moved into it. A COMPLEX item is
  two calls, a part each.
- **The type codes,** in the manual's table's order but for IEEE X, which is last (added
  later, it seems): 0 F, 1 D, 2 G, 3 H, 4 IEEE S, 5 IEEE T, 6 IBM long, 7 IBM short, 8
  CRAY, 9 IEEE X. `$CVTDEF`'s names (`CVT$K_VAX_F` and the rest) are for the probe's
  `def_cvt.mar` to confirm.
- **The options:** 0 for LITTLE_ENDIAN, VAXD, VAXG, FDX, and FGX; `^X20` for BIG_ENDIAN, CRAY,
  and IBM, presumably `CVT$M_BIG_ENDIAN` (the manual gives no values).
- **What is converted, by item and CONVERT=** (a dash is no call, the bytes written as the
  program holds them):

  | CONVERT= | REAL\*4 | REAL\*8 (D) | REAL\*8 (G) | REAL\*16 | INTEGER\*2, \*4, LOGICAL\*2, \*4 |
  | -------- | ------- | ----------- | ----------- | -------- | -------------------------------- |
  | LITTLE_ENDIAN | F→S | D→T | G→T | H→X | — |
  | BIG_ENDIAN | F→S `^X20` | D→T `^X20` | G→T `^X20` | H→X `^X20` | bytes reversed |
  | CRAY | — | D→CRAY `^X20` | G→CRAY `^X20` | — | bytes reversed |
  | IBM | F→IBM short `^X20` | D→IBM long `^X20` | G→IBM long `^X20` | — | bytes reversed |
  | VAXD | — | — | G→D | — | — |
  | VAXG | — | D→G | — | — | — |
  | FDX | — | — | G→D | H→X | — |
  | FGX | — | D→G | — | H→X | — |

  Reading is the same pairs the other way. INTEGER\*1, LOGICAL\*1, and text are never
  changed. So REAL\*4 and REAL\*16 under CRAY, and REAL\*16 under IBM, go as they are, with
  no message: what the HP manual leaves out FORRTL doesn't refuse.
- **Arrays:** `FOR$IO_X_DA` takes a class A descriptor and converts each element in turn.
- **The logical name:** `FOR$CONVERT010` defined as `LITTLE_ENDIAN` turned a unit OPENed with
  CONVERT='BIG_ENDIAN' into a little-endian one: the name wins, as the HP manual says.
- **A keyed READ's key** is converted too: under BIG_ENDIAN, records whose integer keys were
  written as 1, 256, and -1 (so RMS holds them byte-reversed) were found by `FOR$READ_KU` with
  the values 256 and 1, and not by their reversed forms (the probe's F7, rehearsed over govax).

### A.3 Where govax stands

- **The compiler** takes CONVERT= with VMS's texts and codes (`sema/fileio.go`'s
  `convertChoices`, Phase 81's subtask 11); INQUIRE's CONVERT= is a text answer (code 48).
  There is no `/CONVERT` qualifier and no OPTIONS/CONVERT.
- **FTNRTL** takes code 27 at OPEN and refuses all but 0 and 9 with FOR$_NOTIMP
  (`ftn_open.mar`'s `NOT_YET`); INQUIRE answers `NATIVE` for an unformatted unit and `UNKNOWN`
  for a formatted one (`ftn_inquire.mar`). Its unformatted items all go through
  `FTN$$UNF_ITEM` (`ftn_unformatted.mar`), reached from `FTN$IO_ITEM` for sequential, direct,
  keyed, and REWRITE statements alike, with the item's descriptor (`ftn_statement.mar`): each
  item's DTYPE is there, a whole array is one class A descriptor, a section one class NCA
  descriptor walked element by element (`ITEM_NCA`). A RECORD or derived-type item is its
  bytes, as for FORRTL, which can't know its fields either.
- **LIBRTL:** `CVT$CONVERT_FLOAT` and `CVT$FTOF` are among VMS 7.1's entries
  (`vmsdef.ImageSymbols`) and are NOTIMPL stubs (`librtl/missing.go`). `vmsdef` has no `CVT$`
  symbols or messages; `FOR$_FLOCONFAI` (FOR number 95) is in `vmsdef/formessages.go`.
- **`vaxfloat`** has the four VAX formats as exact values (`Unpack`, `Pack`, rounding once to
  a destination), but no IEEE, IBM, or CRAY format.

### A.4 The probe (`testdata/for114`)

Written by `testdata/for114/gen.go`, its README describing the output and the run; the
exchange volume is made (`testdata/disks/for114-exchange.dsk`). It was rehearsed on govax over
VMS's FORRTL from the local system disk: it assembles, links, and runs to its end, every
`CVT$CONVERT_FLOAT` call NOTIMPL. Three programs:

- **`for114.mar` part C:** 1,321 calls of `CVT$CONVERT_FLOAT` from a table. Every pair FORRTL
  uses, each way, with the options it passes and the other byte order; on each VAX format's
  decimals, its limits, reserved operands, dirty zeros, and the ties each output's rounding
  meets (T's 53 bits, CRAY's 48, IBM's hexadecimal digits); on each foreign format's limits,
  denormals, infinities, NaNs, minus zero, and IBM's and CRAY's unnormalized and out-of-range
  forms; the VAX pairs FORRTL doesn't use; each option bit alone and together on rows that
  round, overflow, and underflow; bad type codes, a missing options argument, output in place.
  Each row prints its input's bytes, R0, and the output's bytes; each status seen gets its
  `$GETMSG` text. This is `CVT$CONVERT_FLOAT`'s requirement, routine by row.
- **`for114.mar` part F:** 80 FORRTL cases (sections F1 to F8 in the README): every item type
  under every CONVERT=, written and read back; each format's values written; each foreign
  format's values read; failures among good items (what FORRTL signals, at what severity,
  what lands in the variable, what is written, ERRSNS); `FOR$CONVERTnnn`'s values and
  precedence, its effect on INQUIRE and on a unit opened by its first WRITE; direct access;
  the indexed file's keys; a formatted unit.
- **`for114m.mar` and `def_cvt.mar`:** the `CVT$_` condition values and texts, and `$CVTDEF`'s
  names and values (decoded by `decode.go` into `defined.txt`, as Phase 88's were).

### A.5 Proposed decisions

1. **The conversions are LIBRTL's `CVT$CONVERT_FLOAT`,** written in Go
   (`internal/librtl/cvt.go`), over new formats in `vaxfloat`: IEEE S, T, and X (with their
   denormals, infinities, and NaNs), IBM short and long, and CRAY, each packed and unpacked
   exactly and rounded once as the options say. It is held to part C row by row, so it is
   VMS 7.1's routine, usable by any program (as MTHRTL is, Phase 77's direction), not only by
   FTNRTL. `CVT$K_` and `CVT$M_` go into `vmsdef` (and a `$CVTDEF` macro), the `CVT$_`
   messages beside the other facilities'.
2. **FTNRTL converts as FORRTL does:** the unit's conversion fixed at its OPEN (or its
   implicit open), from `FOR$CONVERTnnn` if defined, else CONVERT=, kept in the unit's block;
   `FTN$$UNF_ITEM` converts each item by its DTYPE by A.2's table, a WRITE's into the record
   after moving it, a READ's in the variable after moving it, calling `CVT$CONVERT_FLOAT`
   with FORRTL's codes and options; integers reversed in MACRO; complex a part at a time; a
   class A or NCA array an element at a time. A failure is FOR$_FLOCONFAI as part F shows
   it. RECORD and derived-type items stay bytes.
3. **Direct and keyed I/O** convert the same way, being the same item path, and a keyed READ
   converts its integer key's value by the unit's byte order, as F7 shows.
4. **INQUIRE** answers the unit's conversion, the logical name's if that set it.
5. **The compiler** needs nothing for CONVERT=, which it already takes (unless question 2's
   answer adds `/CONVERT`).
6. **Tests:** a part C oracle (the program run on govax, every row held to VMS's), part F run
   on VMS's FORRTL over govax's `CVT$CONVERT_FLOAT` (as `TestFor88Oracle` runs for88), part F
   on FTNRTL (a `for114f.mar` passing the `FOR$` calls on to FTNRTL, as for88's), and FORTRAN
   programs in `testdata/fortran` (and a Fortran 90 one with kinds) writing and reading
   converted files, in every optimizer and paging mode.

### A.6 Questions for the author

1. **Which conversions.** VMS 7.1's FORRTL has all nine; once `CVT$CONVERT_FLOAT` exists, each
   is a row of A.2's table. **Recommended: all nine,** as FORRTL does them (with REAL\*4 and
   REAL\*16 under CRAY, and REAL\*16 under IBM, unconverted as FORRTL leaves them).
2. **`/CONVERT` and OPTIONS/CONVERT** (the HP manual's program-wide defaults). VAX FORTRAN
   V5.0 had neither, and nothing seen of FORRTL shows how a compiler would tell it a default
   (FORRTL has no such entry; OPEN's code is per statement); FTNRTL would need a convention
   of our own for implicitly opened units. **Recommended: leave them out;** the logical names
   give any unit a conversion without recompiling.
3. **`CVT$FTOF`,** VSI's later interface to the same conversions, is in VMS 7.1's LIBRTL too.
   FORRTL doesn't call it. **Recommended: leave it NOTIMPL** for now; it would be a thin layer
   over Decision 1's engine if a program wants it.
4. **The VMS run:** part C and F settle what the probe can't over govax (each status, what an
   unrepresentable value becomes, FLOCONFAI's severity and what's left in the variable).
   **Proposed:** the author runs `testdata/for114` (its README's three steps) before subtask 3.

### The author's answers (2026-11-29)

The author concurred with every recommendation of A.6, and A.5's decisions stand:

1. **All nine conversions,** as FORRTL does them, REAL\*4 and REAL\*16 under CRAY and REAL\*16
   under IBM left unconverted as FORRTL leaves them.
2. **No `/CONVERT` and no OPTIONS/CONVERT;** the `FOR$CONVERTnnn` logical names give a unit
   its conversion without recompiling.
3. **`CVT$FTOF` stays NOTIMPL.**
4. **The probe runs on VMS before the implementation:** subtask 2.

### A.7 Proposed subtasks

- **2.** The VMS run of the probe; `defined.txt`; `vmsdef`'s `CVT$` symbols, messages, and the
  `$CVTDEF` macro; the findings written up here ("What the probe settled").
- **3.** `vaxfloat`'s foreign formats and LIBRTL's `CVT$CONVERT_FLOAT`, held to part C.
- **4.** Part F on VMS's FORRTL over govax's routine (`TestFor114Oracle`): `CVT$CONVERT_FLOAT` as
  FORRTL uses it.
- **5.** FTNRTL: the unit's conversion (OPEN, `FOR$CONVERTnnn`, INQUIRE) and sequential
  unformatted items, held to part F (`TestFor114OnFTNRTL`).
- **6.** Direct and keyed I/O, the key's value.
- **7.** FORTRAN programs end to end; MANUAL.md's 14.7 and its table, HELP FORTRAN,
  FORTRAN-INTERNALS.md, Appendix B's `CVT$CONVERT_FLOAT`.
- **8.** The close-out.

## Subtasks

1. **The survey**, with the probe written and rehearsed (done 2026-11-29): Part A and
   `testdata/for114`.
2. **The probe's VMS run**: `testdata/for114` on VMS 7.1 (its README's three steps, the
   author's), then `defined.txt`, `vmsdef`'s `CVT$` symbols and messages and a `$CVTDEF`
   macro, and the findings written up here ("What the probe settled").
3. `vaxfloat`'s foreign formats and LIBRTL's `CVT$CONVERT_FLOAT`, held to part C.
4. Part F on VMS's FORRTL over govax's routine (`TestFor114Oracle`).
5. FTNRTL: the unit's conversion (OPEN, `FOR$CONVERTnnn`, INQUIRE) and sequential
   unformatted items, held to part F (`TestFor114OnFTNRTL`).
6. Direct and keyed I/O, the key's value.
7. FORTRAN programs end to end; MANUAL.md's 14.7 and its table, HELP FORTRAN,
   FORTRAN-INTERNALS.md, Appendix B's `CVT$CONVERT_FLOAT`.
8. The close-out.

## Progress log

- **2026-11-22:** Planned at the review of Phase 113's survey (then Phase 112's), the author's
  answer 5: `CONVERT=` a phase of its own.
- **2026-11-29, subtask 1, the survey.** Part A. Over govax, VMS 7.1's FORRTL (V6-002) showed
  that it converts each floating item by calling LIBRTL's `CVT$CONVERT_FLOAT`, with the type
  codes and options in A.2, reverses integers itself, converts arrays element by element and
  a keyed READ's key, and takes `FOR$CONVERTnnn` over OPEN's CONVERT=; found with a logging
  stand-in for the routine in govax's LIBRTL, removed after. The probe, `testdata/for114`
  (1,321 calls of the routine, 80 FORRTL cases, the `CVT$_` messages, `$CVTDEF`), rehearsed on
  govax; its exchange volume is made. Six proposed decisions and four questions (A.5, A.6),
  and a subtask list (A.7).
- **2026-11-29, the review.** The author accepted Part A with every recommendation (all nine
  conversions; no `/CONVERT` or OPTIONS/CONVERT; `CVT$FTOF` left NOTIMPL; the VMS run first),
  recorded in "The author's answers"; A.7's subtasks are now the list. Subtask 1 done.
  Subtask 2 waits on the VAX run of `testdata/for114`, whose exchange volume is made.
