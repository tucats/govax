# Phase 114 — FORTRAN CONVERT=

**Status:** planned 2026-11-22, by the author's answer 5 at the review of the errata survey
(`PHASE-113 - Fortran errata.md`, A.1.1 and "The author's answers"). Subtask 1, the survey,
done 2026-11-29 (Part A, below), accepted by the author the same day with every
recommendation ("The author's answers"); subtask 2, the probe's VMS run, done the same day
(A.8, "What the probe settled"); subtask 3, `CVT$CONVERT_FLOAT`, done the same day;
subtask 4, part F on VMS's FORRTL over govax's routine, done the same day (A.9); subtask 5,
FTNRTL, done the same day; subtask 6, direct and keyed I/O, done the same day (A.10);
subtask 7, programs end to end and the manuals, done the same day; subtask 8, the
close-out with a VMS round, done the same day. **Phase 114 is done** (2026-11-29); "Where things
stand", at the end, is its follow-up list. Needed Phases 81 and 113.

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
- ~~A keyed READ's key is converted too.~~ *Wrong, a misreading of the rehearsal's order;
  VMS's run (A.8) shows the key's value isn't converted: KEY=65536 found the record written
  with key 256 under BIG_ENDIAN.*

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
3. **Direct and keyed I/O** convert the same way, being the same item path. A keyed READ's
   key value is given to RMS as the program holds it, unconverted (A.8, corrected from the
   survey's reading of the rehearsal).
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

### A.8 What the probe settled (subtask 2, 2026-11-29)

VMS 7.1 on the simh VAX 8600 ran `testdata/for114` whole (`vax/for114-vax.txt`, `for114.log`,
`def_cvt.obj`). Part C is `CVT$CONVERT_FLOAT`'s requirement row by row, and subtask 3's oracle
will compare every row; what follows are the rules the rows show.

**Definitions.** `$CVTDEF` exists (`defined.txt`, 88 names): the type codes are A.2's (F 0, D
1, G 2, H 3, IEEE S 4, T 5, IBM long 6, IBM short 7, CRAY 8, IEEE X 9), with
`CVT$K_BIG_ENDIAN_IEEE_S`, `_T`, `_X` (10 to 12) and `CVT$K_CRAY_SINGLE` (8) defined too; the
options are `CVT$M_ROUND_TO_NEAREST` 1, `TRUNCATE` (= `ROUND_TO_ZERO`) 2, `ROUND_TO_POS` 4,
`ROUND_TO_NEG` 8, `VAX_ROUNDING` (= `BIASED_ROUNDING`) ^X10, `BIG_ENDIAN` ^X20,
`ERR_UNDERFLOW` ^X40, and `CVT$FTOF`'s further options and result bits (`FORCE_`, `ALLOW_`,
`RESULT_`). The `CVT$_` conditions are facility 1530 (^X5FA), `CVT$_NORMAL` ^X5FA8009 to
`CVT$_UNDERFLOW` ^X5FA805A (`messages.txt`), with the texts now in `vmsdef/cvtmessages.go`.
`CVT$_INPCONERR` and `OUTCONERR` were never returned.

**Arguments.** Five are required: with four (no options) the routine returns `CVT$_INVOPT` and
writes nothing. A type past 9, the big-endian codes 10 to 12 among them, is `INVINPTYP` or
`INVOUTTYP`, nothing written. Options of ^X80 and up, or two rounding bits (1, 2, 4, 8, ^X10)
together, are `INVOPT`, nothing written; `ERR_UNDERFLOW` combines with a rounding bit. The
output may be the input (FORRTL's way). The same type in and out is a copy.

**Byte order.** `BIG_ENDIAN` reverses an IEEE input and an IEEE output (S to S under it copies
the bytes unchanged). IBM and CRAY are big-endian always, read and written, whatever the
option; VAX formats are the VAX's.

**Rounding**, by default: to nearest, ties to even, for an IEEE, IBM, or CRAY output; VAX
rounding, ties away from zero, for a VAX output (D to G rounds 1+2^-53 to 1+2^-52 where D to T
gives 1.0), as the VSI manual says of the defaults. `TRUNCATE` is toward zero, `ROUND_TO_POS`
and `_NEG` toward each infinity, `VAX_ROUNDING` ties away from zero, on any output.

**Special inputs.**

| Input | Status | Output |
| ----- | ------ | ------ |
| VAX reserved operand (sign set, exponent 0) | `INVVAL` | the output's invalid form (below) |
| VAX dirty zero (exponent 0, sign clear) | `NORMAL` | 0 |
| IEEE ±0 | `NORMAL` | 0 (a VAX output has no minus zero) |
| IEEE ±infinity | `POSINF`, `NEGINF` | the invalid form |
| IEEE NaN, quiet or signaling, either sign | `INVVAL` | the invalid form |
| IBM unnormalized (first hex digit 0), or fraction 0 with an exponent | `INVVAL` | the invalid form |
| IBM -0 (sign alone) | `NORMAL` | 0 |
| CRAY unnormalized (fraction's top bit 0), fraction 0 with an exponent, or exponent ≥ ^X6000 or < ^X2000 | `INVVAL` | the invalid form |
| CRAY -0 | `NORMAL` | 0 |

The invalid forms: a VAX output's reserved operand (^X8000 in its first word, the rest 0); IEEE S
^X7FBFFFFF, T ^X7FF7FFFFFFFFFFFF, X exponent ^X7FFF with all fraction bits but the top
(signaling NaNs with every other bit set); IBM ^XFF000000(00000000); CRAY ^X6000000000000000.

**Range.** A value too large is `OVERFLOW`: to a VAX output the reserved operand, but the
largest value of its sign when the rounding goes toward zero (`TRUNCATE`, or `ROUND_TO_NEG` for
a positive value); to IBM the largest IBM value of its sign (IBM has no reserved form). A value
too small is 0 with `NORMAL`, or with `UNDERFLOW` under `ERR_UNDERFLOW`. IEEE denormals are
outputs as well as inputs: a VAX value below IEEE's normal range becomes a denormal, rounded
(F's least, 2^-128, is S's ^X00200000; G's and H's least are T and X denormals).

**FORRTL (part F).**

- F1 is A.2's table on VMS: REAL\*4 and REAL\*16 unconverted under CRAY and REAL\*16 under IBM;
  INTEGER\*2, \*4 and LOGICAL\*2, \*4 reversed for BIG_ENDIAN, CRAY, and IBM, arrays of them too;
  bytes and text untouched; an array through `FOR$IO_X_DA` element by element; everything read
  back as written but the precision a format loses.
- **Any status but success is fatal:** FOR$_FLOCONFAI signaled with severity F (^X1882FC, 11
  arguments), and the statement ends. A WRITE writes no record (the next WRITE's record is
  there, F4's E2 and E3); a READ has used its record (the next READ is ENDDURREA). ERRSNS gives
  95, RMS status and value 0, the unit, and the condition. An overflow to IBM fails too, though
  the routine wrote IBM's largest value; an underflow is success, so a quiet 0. Every record of
  F2 and F3 held a value that fails, so each failed whole: the routine's rows in part C, not
  F2 and F3, are the per-value answers.
- **Not shown,** since the probe printed a READ's items only after a statement that wasn't
  unwound: FLOCONFAI's other arguments, and what a failing READ leaves in its items. Over govax
  only the routine will be govax's once subtask 3 is done, so subtask 4's run of part F on VMS's
  FORRTL over govax finds them, as FORRTL's own behavior. *(Found by subtask 4, A.9.)*
- **`FOR$CONVERTnnn`:** a name of the nine, in any case, trailing blanks allowed. Any other
  value (`JUNK`, `2`, `BIG`, a leading blank) makes the OPEN fail with FOR$_KEYVALERR
  (^X18816C, returned to an OPEN with ERR=; a later WRITE's implicit open signals it), even
  with a good CONVERT=. It is read when the unit is opened: a definition after the OPEN does
  nothing; `FOR$CONVERT10` (two digits) is ignored; a unit opened by its first WRITE takes
  `FOR$CONVERT011`. It wins over OPEN's CONVERT= either way (`NATIVE` over BIG_ENDIAN). INQUIRE
  answers the conversion in effect, `UNKNOWN` for a formatted unit whatever the name says.
- **Direct access** converts the same way; an unwritten record reads as zeros.
- **A keyed READ's key value is not converted** (correcting A.2): records written under
  BIG_ENDIAN with keys 1, 256, -1 lie in RMS's order of the reversed bytes (-1, 256, 1), and
  KEY=65536 and KEY=16777216 find 256's and 1's records while KEY=256 and KEY=1 are ATTACCNON.
- **A formatted unit** with CONVERT= writes text as always; INQUIRE answers `UNKNOWN`.

(Three of part C's titles misname their cases: the F rows "IBM tie" are a quarter and three
quarters of IBM's last place, not ties; the D and G ties are the true ones.)

### A.9 FORRTL over govax's routine (subtask 4, 2026-11-29)

`TestFor114Oracle` runs FOR114 (both parts) on VMS's FORRTL from the local system disk over
govax's `CVT$CONVERT_FLOAT`: every one of part C's 1,321 rows and part F's 80 cases is VMS's,
but for LIB$SET_LOGICAL's status in F5, which showed a Phase 57 rule wrong. VMS returned
SS$_NORMAL for a new name in LNM$PROCESS, where govax returned SS$_SUPERSEDE for every success
with no table given. testdata/lib57's log, which had set that rule, was the second run in one
login, so its process names were the first run's (the job and group names, deassigned between
runs, had come back SS$_NORMAL). LIB$SET_LOGICAL now returns `$CRELNM`'s status, and
`lib57RunHistory` turns the log's twelve first-run SUPERSEDEs into SS$_NORMAL.

The probe never printed what A.8 left open, so `for114x.mar` (by hand) has FORRTL fail five
statements under a handler that prints every longword of the signal array; its run over govax is
kept as `vax/for114x-forrtl.txt`, held by `TestFor114XOracle`, FORRTL's behavior for subtask 5:

- **FLOCONFAI's signal array** is 11 longwords: the condition (^X1882FC), 3 (its FAO count), the
  unit, the address of the file's name (a descriptor, as for ENDDURREA), the user PC; then RMS's
  STS and STV, both 0 (where ENDDURREA has RMS$_EOF and its STV); then `CVT$CONVERT_FLOAT`'s
  status (`CVT$_POSINF`, `INVVAL`, `OVERFLOW`, ...) and 0, its FAO count; then the PC and PSL.
  `$PUTMSG` shows it as `%FOR-F-FLOCONFAI`, the unit-and-file line, and `-CVT-E-...`: the zero
  RMS status adds no line.
- **A failing READ's items:** the items before the failing one hold their converted values; the
  failing one holds what the routine wrote (F's reserved operand for an infinity or NaN read into
  F); the items after it are untouched. A COMPLEX whose imaginary part fails keeps its converted
  real part.
- **A failing WRITE** writes no record: reading the file back is ENDDURREA.
- **The user PC** was 0 for a WRITE's failure and for a READ whose failing item was a second
  F item, and the item call's return address for a READ failing at its first item and at a
  COMPLEX's imaginary part. Unconfirmed: whether VMS gives the same, or govax's shim frames
  change how FORRTL finds it.

### A.10 Direct and keyed I/O, round 2 (subtask 6, 2026-11-29)

Part F's F6 and F7 showed direct and keyed statements converting by the same item path,
and FTNRTL already matched them at subtask 5. What they left out is `for114d.mar`, round 2,
written by `gen.go` beside the probe and run, like FOR114X, on VMS's FORRTL over govax (its
`CVT$CONVERT_FLOAT` part C's), kept as `vax/for114d-forrtl.txt` and held by
`TestFor114DOracle`; `TestFor114DOnFTNRTL` holds FTNRTL to it case by case. Its 15 cases,
by section, and what FORRTL did:

- **D1, DEFINE FILE and `FOR$CONVERTnnn`.** A unit DEFINE FILE describes takes the name's
  conversion when its first direct statement opens the file, even if the name was defined
  after the DEFINE FILE (#1), and INQUIRE answers it (#0, #3); a READ first converts too (#3).
  A bad value is FOR$_KEYVALERR at that statement, the file not reached (#2). The unit stays
  described after it, but its next direct statement is FOR$_INCRECLEN (number 37), the file
  still not reached, and INQUIRE answers `UNKNOWN` (#4): as if the description had lost its
  record length. A DEFINE FILE of records of no length is FOR$_INCRECLEN at every direct
  statement (#5; Phase 81 had it failing "at the open", unnamed). A CLOSE of a unit only
  described ends the description, so an OPEN may follow (#6), where FTNRTL had kept it and
  given FOR$_DUPFILSPE.
- **D2, relative files.** A direct WRITE and READ convert as on a sequential file (#7; IBM's
  bytes in the record); a direct WRITE that fails writes no record, its number ATTACCNON
  after, and the next WRITE works (#8).
- **D3, REWRITE.** A REWRITE after a direct READ converts its items, on a relative file (#9)
  and a sequential FIX one (#11); after a keyed READ on an indexed file (#12), the key's bytes
  as the program converts them, and a REWRITE changing the key is FOR's REWRITE error with
  RMS$_CHG (#12). A REWRITE that fails (FLOCONFAI) leaves the record as it was, and the unit
  still at it: a second REWRITE changes it (#10). On an indexed file the next sequential READ
  is the record after (#13).
- **D4, a keyed READ that fails** (FLOCONFAI on the record's infinity) leaves the unit after
  that record: a sequential READ gets the next (#14).

FTNRTL now does D1 as FORRTL does: `FTN$$UNIT_DEFINED` calls `FTN$$OPEN_CONVERT` before the
file is reached, KEYVALERR clearing the description's length, and a length of 0 is
FOR$_INCRECLEN; FTN$CLOSE of a unit not open ends its description. D2 to D4 FTNRTL matched
as it stood. Unconfirmed: how FORRTL comes to INCRECLEN after KEYVALERR (govax clears the
length, which gives the same answers), and whether an RMS failure of a described unit's open
does the same (no case had one; govax keeps the description whole, as before).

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
2. **The probe's VMS run** (done 2026-11-29): `testdata/for114` on VMS 7.1, then
   `defined.txt` and `messages.txt`, `vmsdef`'s `CVT$` symbols, library symbols, and messages,
   the `$CVTDEF` macro, and A.8, "What the probe settled".
3. `vaxfloat`'s foreign formats and LIBRTL's `CVT$CONVERT_FLOAT`, held to part C (done
   2026-11-29).
4. Part F on VMS's FORRTL over govax's routine (`TestFor114Oracle`) (done 2026-11-29).
5. FTNRTL: the unit's conversion (OPEN, `FOR$CONVERTnnn`, INQUIRE) and sequential
   unformatted items, held to part F (`TestFor114OnFTNRTL`) (done 2026-11-29).
6. Direct and keyed I/O (the key's value unconverted, A.8) (done 2026-11-29): round 2,
   `for114d.mar` (A.10).
7. FORTRAN programs end to end; MANUAL.md's 14.7 and its table, HELP FORTRAN,
   FORTRAN-INTERNALS.md, Appendix B's `CVT$CONVERT_FLOAT` (done 2026-11-29).
8. The close-out, with a VMS round: `testdata/ftn86` and `testdata/f90r` run again on the
   simh VAX (the author's offer, 2026-11-29), for CONVERT, USEROPEN, and TYPEIO (done
   2026-11-29).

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
- **2026-11-29, subtask 2, the probe's VMS run.** VMS 7.1 ran `testdata/for114` whole (`vax/`).
  `decode.go` now writes `messages.txt` (the `CVT$_` values from FOR114M's lines) beside
  `defined.txt`; `internal/vmsdef/gen`'s `-into library` applies to a `-values` list too, so
  `$CVTDEF`'s 88 names went into `Symbols` and the 11 `CVT$_` values into `LibrarySymbols`
  (LINK finds them as VMS's did, in STARLET.OLB); `vmsdef/cvtmessages.go` has their texts,
  held to the log by `TestCVTMessagesAsVMS`; mkdefs makes `$CVTDEF` from `defined.txt`, held
  to VMS's object by `internal/asm`'s `TestDefinitionProbeObjects`. A.8 is what the run
  settled: the routine's arguments, byte order, rounding (ties to even for IEEE, IBM, and CRAY,
  away from zero for VAX outputs), special inputs, and range; FORRTL's fatal FLOCONFAI on any
  failure, `FOR$CONVERTnnn`'s rules (a bad value KEYVALERR), and a keyed READ's key left
  unconverted, correcting A.2 and Decision 3.
- **2026-11-29, subtask 3, `CVT$CONVERT_FLOAT`.** `vaxfloat` has the foreign formats
  (`foreign.go`: IEEE S, T, and X, IBM short and long, CRAY, each a `Foreign` whose bytes are
  in order of significance; `UnpackForeign`, with `ErrNotANumber`, `ErrPosInfinity`, and
  `ErrNegInfinity` for what isn't a number; `PackForeign`, `ForeignLargest`, `ForeignInfinity`)
  and rounding to any format in any of math/big's modes (`grid.go`: every format a grid of
  0.ddd times radix^E, IBM's radix 16, IEEE's with denormals; `RoundMode`, `PackMode`,
  `Largest` for the VAX's). LIBRTL's routine is `librtl/cvt.go` (code 273): `convertFloat` is
  A.8's rules on bytes (the argument count, types, and options checked first, nothing written
  for a refused one; the same type a copy; the byte order; the default rounding by the output;
  the invalid forms; overflow's reserved operand, largest value, or IBM's largest), and
  `cvtConvertFloat` the shim, the types and options by value as FORRTL passes them.
  `TestCVTConvertFloatAsVMS` holds it to all 1,321 rows of VMS's part C, status and bytes, every
  one the same (it reads the arguments from `for114.mar` and the input's bytes from VMS's log);
  `vaxfloat`'s `foreign_test.go` holds IEEE S and T to Go's `float32` and `float64`. Left
  unconfirmed, no row deciding them: the order of the argument checks past the count (input
  type, output type, options); ROUND_TO_NEAREST on a VAX output (half to even, as on the
  others); an IEEE output's overflow (the IEEE standard's: an infinity, or the largest value
  toward zero) and CRAY's (its largest), neither reachable from a VAX value; ERR_UNDERFLOW
  reported only for a result of zero, not for a denormal one; and a value just below a VAX
  format's least that rounds up to it is kept (rounded to the precision first, then the range
  checked, as `vaxfloat.Round` does).
- **2026-11-29, subtask 4, part F on FORRTL over govax.** `TestFor114Oracle`
  (`internal/console/for114_test.go`) runs FOR114 on VMS's FORRTL from a local volume over govax's
  `CVT$CONVERT_FLOAT`; both parts match VMS's run case for case. The one difference found,
  LIB$SET_LOGICAL's SS$_SUPERSEDE for a new name, was a Phase 57 rule read from a second run's log;
  LIB$SET_LOGICAL now returns `$CRELNM`'s status (`librtl/logical.go`), `lib57RunHistory` takes the
  first run's SUPERSEDEs out of VMS's lib57 log, and Phase 57's doc and DEVIATIONS-RESOLVED.md are
  marked. `for114x.mar` and `TestFor114XOracle` (A.9) settle what A.8 left open: FLOCONFAI's 11
  longwords, a failing READ's items, a failing WRITE's missing record; the user PC is logged
  unconfirmed.
- **2026-11-29, subtask 5, FTNRTL.** The unit's block has `UB_CONVERT` (FTN_UNITS, `UB_ASV+46`),
  OPEN's code, 0 for none. FTN_OPEN's `FTN$$OPEN_CONVERT` reads `FOR$CONVERTnnn` through
  `$TRNLNM` in LNM$DCL_LOGICAL and matches its value against CONVERT='s nine texts by OPEN's own
  rule (`CHOICE`: any case, trailing blanks allowed); FTN$OPEN calls it before the file is reached,
  a bad value KEYVALERR, and so does FTN_UNITS's `FTN$$UNIT_OPEN` for a unit its first statement
  opens. FOR$_NOTIMP for CONVERT= is gone. FTN_INQUIRE answers the unit's conversion for an
  unformatted unit. FTN_UNFORMATTED's `FTN$$UNF_ITEM` sends an item on a unit with a conversion to
  `CONVERT_ITEM`: `KINDS` sorts the descriptor's type (bytes, a word or longword integer or logical,
  a floating format, a complex), `FLOATS` is A.2's table (the file's CVT$ type, or none), a WRITE
  converts a copy of each part before it goes into the record, a READ converts each part in the
  variable after it's moved there, integers are reversed for the three big-endian conversions, an
  array goes element by element; a failure is FLOCONFAI with severity F (`FLOCONFAI_F`, VMS's
  ^X1882FC where `$FORDEF`'s is E) and `CVT$CONVERT_FLOAT`'s status as FTN$IO_END's second
  condition (`CTX_REASON`, which BACKSPACE's failures already used). The moves that were
  `FTN$$UNF_ITEM`'s loops are now the subroutines `READ_BYTES` and `WRITE_BYTES`. No vector entry
  changed, so GSMATCH stays 1,33. `TestFor114OnFTNRTL` (`internal/console/for114_test.go`) links the
  probe with for88's `for88f.mar` and a new `for114f.mar` (the item routines and FOR$ERRSNS) and
  holds all of both parts to VMS's run: every case is VMS's, F6's direct and F7's keyed cases
  among them (the same item path; a keyed READ's key goes to RMS as the program holds it).
  `TestFor114XOnFTNRTL` holds FOR114X to its FORRTL run with addresses masked: the signal array,
  the failing READ's items, the failing WRITE's missing record. `testdata/fortran/useropen.for`'s
  CONVERT='VAXG' now opens (0, where it was NOTIMP's 2), so `TestFTN86Oracle` lists USEROPEN
  among `ftn86VMSDifferences` until the next VMS round, and `nof90.sum` has its new comments.
  MANUAL.md's 14.6 and 14.7 no longer call CONVERT= missing (subtask 7 is the full account).
  Left unconfirmed: the user PC of FLOCONFAI is always the failing item call's return address,
  where FORRTL's over govax was sometimes 0 (A.9); `FOR$CONVERTnnn` is read, and a bad value
  refused, for a formatted unit too, where VMS's run showed only a good value on one (#74); a
  unit DEFINE FILE describes doesn't read the name yet (`FTN$$UNIT_DEFINED`), subtask 6's.
- **2026-11-29, subtask 6, direct and keyed I/O.** Part F's F6 and F7 already matched, so the
  subtask is round 2 (A.10): `gen.go` writes `for114d.mar` (15 cases: DEFINE FILE with
  `FOR$CONVERTnnn`, relative files, REWRITE on relative, FIX, and indexed files, failing direct
  WRITEs, REWRITEs, and keyed READs), run on VMS's FORRTL over govax and kept as
  `vax/for114d-forrtl.txt` (`TestFor114DOracle`); `program()` leaves part C out of a program with
  no rows, and `for114.mar` is unchanged. testdata/for88's `for88f.mar` passes FOR$DEF_FILE on.
  `TestFor114DOnFTNRTL` holds FTNRTL to it: D1 needed `FTN$$UNIT_DEFINED` to take
  `FOR$CONVERTnnn` (KEYVALERR leaving the description with records of no length), a length of 0
  to be FOR$_INCRECLEN (Phase 81's "fails at the open", now named), and FTN$CLOSE of a unit only
  described to end the description; D2 to D4 matched as they stood. No vector entry changed, so
  GSMATCH stays 1,33. The full test suite passes.
- **2026-11-29, subtask 7, programs end to end and the manuals.** `testdata/fortran/convert.for`
  writes REAL 1.5, DOUBLE PRECISION 1.5, and INTEGER 1 under each of the nine conversions and
  reads each record back as bytes through a unit with none and as values through one with the
  same; every kind of item (INTEGER\*2 and \*4, LOGICAL\*2, BYTE, an INTEGER\*2 array, text,
  COMPLEX, REAL\*8, REAL\*16) in BIG_ENDIAN records; 0.1 through IBM's hexadecimal digits;
  `FOR$CONVERTnnn` over OPEN's CONVERT= for an OPENed unit and one opened by its first WRITE, with
  INQUIRE's answers and KEYVALERR for a bad value; an IEEE infinity read and F's reserved operand
  written (FLOCONFAI, the earlier item converted, the record used, no record written); a
  /G_FLOATING unit's REAL\*8 written as D under VAXD and 1D300 too big for IBM; direct access
  under CRAY; an indexed file's key found by its reversed bytes. Every byte in `convert.out`
  was worked by hand and govax printed the same. `testdata/fortran90/convert.f90` is the same
  with kinds (INTEGER(1), (2), default, REAL(4), (8)) under BIG_ENDIAN and LITTLE_ENDIAN, on a
  direct file whose RECL= is INQUIRE (IOLENGTH=)'s, a section, an allocatable array, a derived
  type's object (read back only: its bytes are unconverted, as FORRTL's RECORDs, where gfortran
  converts each component), and BACKSPACE; gfortran prints the same, built `-std=gnu`
  (`compare.py`'s new `GNU90`), and `TestStandardF90Witness` lists its four CONVERT= extensions.
  Both programs run in every optimizer, recursive, and paging mode. Writing `convert.f90` found
  a bug of Phase 105's: a structure constructor as an unformatted output item
  (`WRITE (2) PAIR(3, 4.5D0)`) was a descriptor of the record's length over a constant holding
  only its first component, `ir`'s `item` making every constant a number; a record's constant is
  now described in its bytes and a constructor's value in its temporary, as assignment had them
  (`typeio.f90` writes both kinds). MANUAL.md's 14.7 has a row for `/CONVERT` and OPTIONS/CONVERT
  (left out) and a choice for CONVERT='s unconfirmed rules; Appendix B has `CVT$CONVERT_FLOAT`;
  HELP FORTRAN's Language topic describes CONVERT= and `FOR$CONVERTnnn`; FORTRAN-INTERNALS.md's
  section 39 is the phase. `testdata/ftn86`'s and `testdata/f90r`'s procedures are regenerated
  with both programs (`ftn86AwaitingVMS`, `f90rAwaitingVMS`), and `TYPEIO` is among
  `f90rVMSDifferences` for its new line; the author offered a VAX run, which subtask 8 is to
  include: those two rounds again, for CONVERT, USEROPEN, and TYPEIO. The full test suite passes.
- **2026-11-29, subtask 8, the close-out.** The author ran `testdata/ftn86`'s round 7 (with
  DUNGEON, since FTN_UNFORMATTED's moves changed) and `testdata/f90r`'s round 4 on VMS 7.1, on
  volumes govax made after both procedures were rehearsed (`TestFTN86Procedure`,
  `TestF90RProcedure`). They are now the logs the oracles read (round 6 and round 3 moved to
  `vax/round6` and `vax/round3`; DUNGEON's log `testdata/disks/ftn86d.log`, its round 7 beside it),
  and gen.go's copy-outs name rounds 8 and 5. VMS's MACRO and LINK built FTNRTL and every program
  with no message, `TestFTN86Objects` holds FTNRTL's objects to the new sources, and DUNGEON's
  digests are VMS's. CONVERT printed govax's output in all six builds (FTN86's three, F90R's
  three), so both awaiting lists are empty; USEROPEN (CONVERT='VAXG' opening), STRMATH (Phase
  113's 13a), and TYPEIO (subtask 7's constructors) now match and are out of the difference
  lists, and so is OPTFORWARDR, whose never-assigned function value happened to match (it reads
  whatever its frame cell held, and may differ again). RECURAST's WAITED, F in all three builds
  even at Phase 113's 200 ms, turned out a bug of the program: SPIN's `SPINS` was left to
  IMPLICIT, REAL there and INTEGER in the main program, so the main program tested an
  F_floating count's bits as a longword, true or false by where the count stopped (govax's
  instruction clock always stopped at the same count). Every unit of `recurast.for` now declares
  `/AST/`'s types as the main program does; its output on govax is unchanged, and it stays among
  `ftn86VMSDifferences` until the next round runs it. FORTRAN-INTERNALS.md's section 39 has "On
  a real VAX"; Phase 113's "Where things stand" has its round marked resolved.

## Where things stand

Phase 114 is done: OPEN's `CONVERT=` takes all nine values VMS's FORRTL takes (`LITTLE_ENDIAN`,
`BIG_ENDIAN`, `CRAY`, `IBM`, `VAXD`, `VAXG`, `FDX`, `FGX`, `NATIVE`), `FOR$CONVERTnnn` over it,
INQUIRE's answer, in sequential, direct, and keyed unformatted I/O, through LIBRTL's
`CVT$CONVERT_FLOAT` as FORRTL converts; the routine is held to 1,321 rows of VMS's run, FTNRTL to
FORRTL's cases in two rounds, and both FORTRAN programs ran on VMS 7.1 as on govax. What it left:

- **Left out by the author's choice** (the review): the compiler's `/CONVERT` qualifier and
  OPTIONS/CONVERT; `CVT$FTOF`, NOTIMPL (MANUAL.md's 14.7 has both).
- **Unconfirmed, no case deciding them** (the log, subtasks 3, 5, and 6): `CVT$CONVERT_FLOAT`'s
  order of argument checks past the count, ROUND_TO_NEAREST on a VAX output, an IEEE or CRAY
  output's overflow (unreachable from a VAX value), ERR_UNDERFLOW only for a zero result, and a
  value just below a VAX format's least kept; FLOCONFAI's user PC always the failing item call's
  return address (FORRTL's was sometimes 0); `FOR$CONVERTnnn` read, and a bad value refused, for
  a formatted unit too; how FORRTL comes to INCRECLEN after KEYVALERR on a described unit, and an
  RMS failure of such a unit's open.
- **For a next VMS round**: RECURAST as now declared (`ftn86VMSDifferences`); OPTFORWARDR, out of
  the list since round 7, may differ again, since it reads whatever its frame cell holds.
