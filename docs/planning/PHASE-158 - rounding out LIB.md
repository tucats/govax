# Phase 158 — Rounding out LIB$

**Status:** planned 2026-12-09, from the author's request; reviewed by
the author the same day ("The review"): every recommendation taken.
Subtask 1's survey and probe round 1 done 2026-12-09, round 1 run on
VMS 7.1 the same day ("Round 1's results"); round 2 written and run the
same day ("Round 2's results"); round 3 written and run the same day
("Round 3's results"); round 4 written and run the same day ("Round
4's results"). Subtask 1 done 2026-12-09; subtasks 2 to 10 the same
day. **Done** 2026-12-09; "Where things stand" has what it left.

The author's request (2026-12-09): review which LIB$ routines govax still
lacks (LIB$FIND_IMAGE_SYMBOL, LIB$GET_LOGICAL, LIB$SET_LOGICAL were the
examples) and, if no existing phase covers them, plan one that rounds out
LIB$ support, at least as of VMS 7.1, the newest VMS a probe can run on
(the author's simh VAX).

## Where LIB$ stands (2026-12-09)

Phase 53's Part A mapped every LIB$ name in VMS 7.3's LIBRTL.EXE onto
Phases 53 to 61. Phases 53 to 59 are done. Phases 60 and 61 were never run
as phases; most of their routines were done elsewhere:

- **Phase 60** (trees and TPARSE): TPARSE and TABLE_PARSE were built in
  Phase 80's subtask 10 (VMS's FORRTL needed them). Only the trees remain:
  INSERT_TREE, LOOKUP_TREE, TRAVERSE_TREE.
- **Phase 61** (conditions, faults, and images): SIG_TO_STOP, FIXUP_FLT,
  INT_OVER, DEC_OVER, FLT_UNDER, and the review of the condition routines
  were built in Phase 83; LIB$INITIALIZE in Phase 113's subtask 6. What
  remains is DECODE_FAULT, SIM_TRAP, FIND_IMAGE_SYMBOL, and GET_OPCODE.

Phase 53 also listed a group of routines as "not planned" (DECnet node
names, DCE UIDs, GETQUI, GET_ACCNAM, CRFSHR). Some of its reasons no
longer hold: govax has a queue manager and `$GETQUI` (Phase 98), and
GET_ACCNAM was built after all (`protection.go`).

### The missing entries

`librtl.Missing()` and `librtl.MissingJSB()` list every entry of VMS 7.3's
LIBRTL.EXE and LIBRTL2.EXE transfer vectors that govax doesn't provide: a
call to one signals `GOVAX-E-NOTIMPL`. On 2026-12-09 there were 49: 28 LIB$
routines (one of them internal) and 21 of other facilities that share the
vector. "VSI" means the VSI OpenVMS RTL Library (LIB$) manual describes
the routine; "5.0" means the VMS 5.0 LIB$ manual does.

| Routine(s) | Described in | Notes |
| --- | --- | --- |
| INSERT_TREE, LOOKUP_TREE, TRAVERSE_TREE | 5.0, VSI | Phase 60's remainder. Calls back into the program (Phase 58's callbacks). |
| FIND_IMAGE_SYMBOL | 5.0, VSI | Phase 61's remainder. Activates a shareable image during a run. |
| DECODE_FAULT (LIBRTL2) | 5.0, VSI | Phase 61's remainder. Decodes a faulting instruction's operands for an action routine. |
| SIM_TRAP (LIBRTL2) | 5.0, VSI | Phase 61's remainder. Turns floating faults into the traps older processors gave. |
| GETQUI | 5.0, VSI | A jacket over `$GETQUI`, as GETJPI is over `$GETJPI`. Phase 53 left it out for want of a queue manager. |
| GET_ACCNAM_BY_CONTEXT | VSI | GET_ACCNAM's sibling, which govax has. |
| GET_HOSTNAME | VSI | The node's name (`SYI$_NODENAME` has it). |
| EXPAND_NODENAME, COMPRESS_NODENAME, COMPARE_NODENAME, FIT_NODENAME, BUILD_NODESPEC, TRIM_FULLNAME, GET_FULLNAME_OFFSET | VSI | DECnet node names and full names: string rules over a name, no network. |
| CVTDF, GET_OPCODE | neither | 7.x only. Phase 53 left them out for want of a description. |
| PARSE_NCB, ASCII_TO_UID, UID_TO_ASCII, COMPARE_UID | neither | DECnet network connect blocks and DCE UIDs. |
| VM_MALLOC_P, VM_FREE_P, VM_CALLOC_P, VM_REALLOC_P, VM_MALLOC_INIT_P | neither | Phase 59 kept them as stubs: their extra argument is undocumented. |
| `LIB$$GET_VM_POINTERS` | — | Internal to VMS; stays a stub. |
| OTS$CVTDP_R9, CVTFP_R9, CVTGP_R9, CVTHP_R9, CVTPD_R9, CVTPF_R9, CVTPG_R9, CVTPH_R9, CVTRDP_R9, CVTRFP_R9, CVTRGP_R9, CVTRHP_R9 (JSB) | 7.x | Packed decimal to and from floating, with and without rounding. The CPU's packed decimal and `vaxfloat` have the arithmetic. |
| OTS$DIV_PK_LONG, OTS$DIV_PKSHORT | 5.0 OTS$ manual | Packed decimal division. |
| FOR$CNV_OUT_I, _L, _O, _Z | — | FORTRAN's integer, logical, octal, and hex output conversions. |
| CVT$FTOF | — | 7.x's other floating conversion entry beside `CVT$CONVERT_FLOAT`, which govax has. |
| OTS$$CVT_MUL, OTS$$RET_A_CVT_TAB_R1 | — | Internal to the RTL. |

### Routines VMS 7.3 doesn't have

LIBRTL.EXE's transfer vector is VMS 7.3's (`vmsdef.ImageSymbols`), and
`Routine.Offset` panics for a name that isn't in it. So a routine newer
than 7.3 has no place in it today. The VSI manual describes 36 routines
VMS 7.3's LIBRTL lacks. All but one are Alpha or Itanium routines: the
`_64` forms, the IEEE S and T routines (EMODS, POLYT, CVTS_*,
MULTS_DELTA_TIME), the quadword queue routines (INSQHIQ, ...),
LOCK_IMAGE and UNLOCK_IMAGE, and GET_UIB_INFO. The exception is
**LIB$GET_LOGICAL**, a jacket over `$TRNLNM` that later OpenVMS added. It
would be a govax extension (D.5).

**LIB$SET_LOGICAL** and **LIB$DELETE_LOGICAL** are already in govax
(Phase 57). Phase 130 also named `LIB$CVT_TIME` as missing, but no VMS
LIBRTL has a routine by that name; it was a manual example's error.

### VMS 7.1 against 7.3

Probes run on VMS 7.1; the transfer vector is 7.3's. Some of the routines
above may have arrived in 7.2 or 7.3 (the node and full name routines and
GET_ACCNAM_BY_CONTEXT are likely). A routine 7.1 has is built and probed.
A routine only 7.3 has is built from the VSI manual and marked unconfirmed
(CLAUDE.md, "Clean-room barrier"). Subtask 1's probe settles which is
which.

### A documentation gap

USERS-GUIDE.md's Appendix B lists the routines govax provides, but it
omits `LIB$TPARSE` and `LIB$TABLE_PARSE` (Phase 80). Subtask 10 fixes that
along with the new routines.

## Proposed decisions

- **D.1 One phase for the rest.** This phase takes over Phase 60's trees
  and Phase 61's four routines, as Phases 80 and 83 took the rest of
  those phases. Phases 60 and 61 are closed with a note in place, "the
  rest moved to Phase 158", and PLAN.md's index says the same.
- **D.2 Tiers.** The routines are built in order of how much they unlock
  and how surely their interfaces can be settled:
  - **Tier A**, the manuals describe them and 7.1 has them:
    FIND_IMAGE_SYMBOL, the trees, GETQUI, DECODE_FAULT, SIM_TRAP.
  - **Tier B**, the VSI manual describes them: GET_ACCNAM_BY_CONTEXT,
    GET_HOSTNAME, and the node and full name routines.
  - **Tier C**, no description at hand: CVTDF, GET_OPCODE, PARSE_NCB, the
    UID routines, and the VM_*_P forms. Built only if subtask 1's probe
    settles an interface from VMS's behavior (inputs and outputs only,
    never its code); otherwise they stay stubs, listed in this doc and
    Appendix B.
  - **Tier D**, the other facilities in the vector: the OTS$ packed
    decimal conversions and division, FOR$CNV_OUT_*, CVT$FTOF. The
    internal `$$` entries stay stubs.
- **D.3 FIND_IMAGE_SYMBOL activates an image during a run.** It uses
  RUN's image activator (`machine.ImageProcess`'s `imageLoad` and
  `imageFixup`) to map a shareable image the process hasn't loaded into
  free P0 space. The image joins the process's ICB list, so SHOW IMAGES,
  the debugger, and traceback see it. It is found by RUN's and LINK's own
  rule (`rms`'s shareable image search; Phase 68), and the symbol's value
  comes from the image's global symbol table. An image govax stands for
  in Go (LIBRTL, HFSRTL, ...) gives its stub's address. A second call for
  an image already loaded only looks the symbol up. Errors are signaled
  as the manual says. The survey settles whether an image loaded this
  way runs its LIB$INITIALIZE routines, and how the 7.x flags argument
  (mixed case) behaves.
- **D.4 Probes on VMS 7.1**, written as `ttprobe.py` scripts
  (`testdata/lib158/`). Each oracle test replays the probe's `vax/`
  output, as `lib53` to `lib59` do.
- **D.5 LIB$GET_LOGICAL as a govax extension** (a question for the
  review). It would be appended past the end of 7.3's transfer vector, as
  VMS appends new routines, so existing offsets and GSMATCH stay
  compatible. `vmsdef` would carry the entry as govax's own
  (`govaxdefs.go`), and LINK would resolve it like any other LIBRTL name.
  A program that calls it links and runs on govax, but not on VMS 7.x.
  Appendix B marks it as govax-only. The alternative is to leave it out:
  `$TRNLNM` does the same work.

## Questions for the review

1. **D.1**: fold Phases 60 and 61's remainders in here and close those
   phases? (Recommended.)
2. **D.5, LIB$GET_LOGICAL**: add it as a govax-only entry past 7.3's
   vector, or leave it out? (Recommended: add it. It's small and was
   asked for, and a later program that calls it runs unchanged.)
3. **Tier D** (the OTS$, FOR$, and CVT$ entries): in this phase, or a
   phase of their own? (Recommended: here, as the last subtasks. They
   finish LIBRTL's vector, and the arithmetic already exists in `cpu` and
   `vaxfloat`.)
4. **Tier C**: build what the probe settles and leave the rest as stubs,
   or leave Tier C out entirely? (Recommended: probe them, and build what
   the probe settles.)

## The review (2026-12-09)

The author took all four recommendations:

1. **D.1** taken: this phase takes Phase 60's trees and Phase 61's
   DECODE_FAULT, SIM_TRAP, FIND_IMAGE_SYMBOL, and GET_OPCODE. Both phases
   are closed, with a note in place.
2. **D.5** taken: LIB$GET_LOGICAL is added as a govax-only entry past
   7.3's transfer vector (subtask 7).
3. **Tier D** is in this phase, as its last subtasks (subtask 9).
4. **Tier C** is probed, and what the probe settles is built (subtask 8).

## Survey (2026-12-09, subtask 1)

Sources: the VMS 5.0 LIB$ manual (its OCR text, `rtl-library-lib-manual.txt`;
"5.0" below), the VSI OpenVMS LIB$ manual (its text; "VSI"), the VMS 5.0
OTS$ manual (`AA-LA73A-TE`, read through `pdftotext`), and the VAX-11 2.0
Run-Time Library Reference (`AA-D036B-TE`, 1980). What a manual leaves
open is a probe case (S.11), and what no probe can settle is marked
unconfirmed where it's built.

### S.1 LIB$FIND_IMAGE_SYMBOL (5.0 LIB-160, VSI)

- **Arguments**: `filename, symbol, symbol-value [,image-name] [,flags]`.
  The 5.0 manual has four; `flags` is 7.x's (bit 4,
  LIB$M_FIS_MIXEDCASE: don't uppercase the symbol; bits 0 to 3 reserved).
  Whether 7.1 takes five is case B07.
- **The file name** is a name only: any of `: [ < ; .` gives SS$_IVLOGNAM.
  `image-name` is the default file specification, `SYS$SHARE:.EXE` when
  omitted. A logical name may stand for the file.
- **One activation per name**, kept in "an in-memory database" keyed by
  the file name exactly as given, so a lexically different name for the
  same file activates a second copy. Nothing is ever removed. Every image
  goes into P0 space and must be position independent.
- **The value**: a relocatable symbol's value is its offset plus the
  image's base address. A constant's value isn't relocated (case B10).
- **Errors are signaled and returned in R0**. The listed conditions are
  object format errors (LIB$_EOMWARN and its kin, which govax's images
  can't give), LIB$_INSVIRMEM, SS$_IVLOGNAM, and (5.0) "any condition
  values returned by LIB$INSERT_TREE" and by RMS. A symbol the image
  hasn't isn't listed. The INSERT_TREE line suggests the database is a
  tree, so LIB$_KEYNOTFOU is likely (case B02).
- **ASTs** are disabled while it runs and re-enabled on return if they
  were enabled before.
- **Open, for the probe**: an image already active through RUN (LIBRTL
  itself, case B01), a second call (B11), a second copy (B12, B13), and
  whether an image it activates runs its LIB$INITIALIZE routines (B16,
  B17). Phase 113's probe showed that RUN runs a shareable image's.
- **govax today**: RUN's activator (`machine.ImageProcess`'s `ActivateImage`,
  `imageLoad`, `imageFixup`, `setImageProtection`) activates the main
  image and its dependencies at once. `FindShareableImage`
  (`machine/shareable.go`) is Phase 68's search, which RUN and LINK
  share. FIND_IMAGE_SYMBOL needs one more image activated mid-run, with
  its own dependencies, into free P0 space (D.6).

### S.2 The trees (5.0 LIB-237, 265, 459, and section 2.7.5; VSI)

- **The node header** is 10 bytes: a left link, a right link (longwords),
  and a balance word; the program's data follows. The 5.0 manual's BLISS
  example names them `NODE$L_LEFT`, `NODE$L_RIGHT`, `NODE$W_BAL`. Whether
  the links are addresses (VSI's C example says `void*`) or
  self-relative, and how the balance word encodes -1, 0, and +1, are
  probe cases. A program can read both, so they must match.
- **INSERT_TREE** `treehead, symbol, flags, user-compare-routine,
  user-allocation-procedure, new-node [,user-data]`. The tree head is a
  longword, 0 when the tree is empty. The compare routine is called as
  `compare(symbol, node [,user-data])`, with `symbol` and `user-data`
  passed by the mechanisms INSERT_TREE was given, and returns a negative,
  zero, or positive value. It is called for every node but the first in
  the tree. Allocation is `alloc(symbol, new-node [,user-data])`, called
  once the place is found. Flags bit 0 allows duplicates. Without it, a
  key already present returns LIB$_KEYALRINS with the existing node in
  `new-node`. A failed allocation returns the allocator's status (the
  manual lists LIB$_INSVIRMEM).
- **LOOKUP_TREE** `treehead, symbol, user-compare-routine, new-node`
  returns LIB$_NORMAL or LIB$_KEYNOTFOU. It has no user data, so how many
  arguments the compare routine gets is a probe case.
- **TRAVERSE_TREE** `treehead, user-action-procedure [,user-data-address]`
  calls `action(node, user-data)` for each node in order, and stops with
  the first failure an action returns.
- **The balancing** is "balanced binary tree" (AVL). A program that
  dumps its tree sees the shape, so govax's insertions must rotate as
  VMS's do. The probe dumps every node after a run of inserts in a
  shuffled, an ascending, and a descending order.

### S.3 LIB$GETQUI (5.0, VSI)

`function-code [,item-code] [,search-number] [,search-name] [,search-flags]
[,resultant-value] [,resultant-string] [,resultant-length]`: one item a
call, through `$GETQUIW` with an event flag from LIB$GET_EF. The context
is kept between calls, as `$GETQUI`'s is. It has the same shape as
LIB$GETJPI, which govax has (a numeric item's value and its string form;
LIB$_STRTRU; LIB$_INVARG when a string-only item has no
`resultant-string`). It formats a few items specially: AFTER_TIME and
SUBMISSION_TIME (a quadword and a date string), CHARACTERISTICS (an
octaword and a comma-separated list of numbers), and UIC (a formatted
string). govax's `$GETQUI` is Phase 98's (`corevms/getqui.go`). The probe
shows the string forms against 7.1's queues.

### S.4 LIB$GET_ACCNAM_BY_CONTEXT (VSI)

`contxt, accnam`: the access name table (32 quadword descriptors) of the
object class a `$GET_SECURITY`/`$SET_SECURITY` context names. It returns
the same tables LIB$GET_ACCNAM does (`protection.go`), found through
govax's security contexts (`corevms/getsecurity.go`). An invalid context
returns an error status.

### S.5 LIB$GET_HOSTNAME and the node name routines (VSI)

- **GET_HOSTNAME** `hostname [,resultant-length] [,flags]`: the node
  name, from `$GETSYI` (`SYI$_NODENAME`, which govax has), else
  SYS$NODE_FULLNAME or SYS$NODE (executive mode), else LIB$_NOHOSNAM.
  With flags 0 it gives the network form. With flags 1 it gives the
  parsable form: quoted if it holds special characters, and ending in `::`.
- **EXPAND_NODENAME, COMPRESS_NODENAME, COMPARE_NODENAME, FIT_NODENAME,
  TRIM_FULLNAME, GET_FULLNAME_OFFSET** ask "the underlying network
  directory services". govax has no network. In a DECnet (Phase IV)
  environment, the manual says, a DECnet-Plus full name gives
  LIB$_INVARG. govax behaves as a Phase IV system with no name service.
  What a Phase IV name expands to (itself, uppercased?) is a probe case,
  if 7.1 has the routines. Otherwise govax's choice is logged unconfirmed.
- **BUILD_NODESPEC** `primary-nodename, nodespec [,acs]
  [,secondary-nodename] [,nodespec-length]` is pure string work: quote
  the primary name if it holds special characters (doubling its quotes),
  then append the access control string, `::`, and the secondary name.
  It fails with LIB$_NODTOOLNG past 1024 characters.

### S.6 LIB$DECODE_FAULT (5.0 LIB-86 to 103, VSI; LIBRTL2)

Called from a handler with the signal and mechanism arrays, an action
routine, an optional user argument, and optional extra instruction
definitions. It handles ACCVIO, BREAK, FLTDIV_F, FLTOVF_F, FLTUND_F,
OPCCUS, OPCDEC, ROPRAND, and TBIT, and returns SS$_RESIGNAL for anything
else. It unwinds to the faulting frame and decodes the instruction's
operands. Unless the fault was ACCVIO or ROPRAND, it checks operand
access and floating reserved operands first and signals those itself.
Then it calls the action routine with 13 arguments: opcode, instr-PC, PSL,
registers (R0 to R15 after operand evaluation), operand-count,
operand-types (the access and type codes the manual tabulates,
`LIB$K_DCFACC_*`, `LIB$K_DCFTYP_*`), read and write operand locations,
signal-arguments, signal-procedure, context, user argument, and the
original registers. Afterwards it restores the registers and PSL and
continues; LIB$_RESTART restarts the instruction. FPD set means no
operand decoding. CASEx leaves R15 at the displacement table. The T bit
sets TP. govax's CPU raises floating faults (arithmetic types 8 to 10,
`cpu/fpu.go`), as later VAXes do, so the _F conditions are what a handler
sees. FIXUP_FLT (`librtl/fixupflt.go`) already decodes a faulting
instruction's operands with `internal/disasm`.

### S.7 LIB$SIM_TRAP (5.0 LIB-374, VSI; LIBRTL2)

A handler, or called from one: it turns FLTOVF_F, FLTUND_F, and FLTDIV_F
into the traps FLTOVF, FLTUND, and FLTDIV. It simulates the instruction
"up to the point where a fault should be signaled", then signals the trap
from the instruction's own context, with the PC after it. Anything else
returns SS$_RESIGNAL. What the destination holds after the simulated
instruction, and the condition codes, are probe cases.

### S.8 Tier C: routines no manual at hand describes

CVTDF (LIBRTL offset 0x370) and GET_OPCODE (0x418) sit early in the
vector, so they are old routines that were never documented. PARSE_NCB
(DECnet network connect blocks), ASCII_TO_UID, UID_TO_ASCII, COMPARE_UID
(DCE UIDs), and the VM_*_P forms are 7.x. A probe can only try calls and
watch what comes back, never read the code. So one is built only if the
census shows 7.1 has it *and* a probe's calls make its interface plain.
The rest stay stubs, listed in Appendix B.

### S.9 Tier D: the OTS$, FOR$, and CVT$ entries

- **FOR$CNV_OUT_I, _L, _O, _Z** (the 2.0 RTL manual, section 3.4.2):
  entry points kept "for compatibility with previous releases", each
  `(value, out-str)` with the value by immediate value, standing for
  OTS$CVT_L_TI, _TL, _TO, and _TZ (which govax has) with their defaults.
- **OTS$DIV_PK_LONG and OTS$DIV_PK_SHORT** (5.0 OTS-42 to 49; 7.3's
  vector also names the second `OTS$DIV_PKSHORT`, at the same offset):
  `dividend, divisor, divisor-precision, quotient, quotient-precision,
  precision-data, scale-data`, the precisions and data by value (words),
  for divisions DIVP's 31 digits can't hold. A zero divisor signals
  SS$_FLTDIV. The arithmetic is the CPU's packed decimal (`internal/cpu`).
- **CVT$FTOF** is in the VSI LIB$ manual's CVT$ reference section, beside
  CVT$CONVERT_FLOAT: `input_value, input_type_code, output_value,
  output_type_code, options`. The type codes and options are passed by
  value, and the return is a bit mask, not a condition value: CVT$K_NORMAL,
  CVT$M_INVALID_INPUT_TYPE, ..., with the RESULT_ conditions reported only
  under CVT$M_REPORT_ALL. It has the same formats as CVT$CONVERT_FLOAT,
  which govax has, so it is Tier D. The census shows whether 7.1 has it
  (it is 7.3's last vector entry, at 0xC00). If 7.1 lacks it, it is built
  from the VSI manual and marked unconfirmed.
- **OTS$CVTDP_R9, CVTFP, CVTGP, CVTHP, CVTPD, CVTPF, CVTPG, CVTPH,
  CVTRDP, CVTRFP, CVTRGP, CVTRHP** (JSB): neither Compaq's 7.3 OTS$
  manual (AA-PV6HD-TK, April 2001) nor VSI's current OTS$ manual
  describes them. In 7.3's vector, six of them share an entry with
  COBOL's `COB$CVTxP_R9` names (0x958 to 0x9A0): they are compiler
  support routines whose register interface was never published. They
  are Tier C, and since no call can be made without knowing which
  registers hold what, they stay stubs.
- **OTS$$CVT_MUL, OTS$$RET_A_CVT_TAB_R1, LIB$$GET_VM_POINTERS**: internal,
  stay stubs.

### S.10 LIB$GET_LOGICAL (VSI; D.5)

`logical-name [,resultant-string] [,resultant-length] [,table-name]
[,max-index] [,index] [,acmode] [,flags]`, a jacket over `$TRNLNM`:
LNM$FILE_DEV by default, `max-index` -1 when there are no equivalence
names, `acmode` by reference (a byte), flags bit 0 LNM$M_CASE_BLIND.
7.3's LIBRTL vector ends at 0xC00 (CVT$FTOF), so the entry goes at
0xC08, the next free slot (D.10).

### S.11 The probe

**Round 1** is `testdata/lib158` (LIB158, with L158S and L158I), written
2026-12-09 and checked on govax: it assembles, links, and runs, every call
reaching govax's NOTIMPL stub. Its census asks LIB$FIND_IMAGE_SYMBOL for
all 322 universal symbols of 7.3's LIBRTL and LIBRTL2, and two names 7.3
lacks. Each found symbol's offset is printed from a reference symbol,
which shows which entries 7.1 has and whether they sit where 7.3's do.
Cases B01 to B18 are S.1's open questions.

**Round 2** (written 2026-12-09) settles the trees' header and
balancing, GETQUI's string forms, GET_HOSTNAME and the node name
routines, GET_ACCNAM_BY_CONTEXT, DECODE_FAULT's action routine
arguments, SIM_TRAP's results, OTS$DIV_PK_*, CVT$FTOF, FOR$CNV_OUT_*,
and Tier C calls (round 1 found 7.1 has them all). It also finishes
FIND_IMAGE_SYMBOL: the string in LIB$_ACTIMAGE's message (V.3), the
argument an activated image's LIB$INITIALIZE routine gets (V.10), and
whether an image activated as another's dependency is the copy
FIND_IMAGE_SYMBOL gives. It is seven programs sharing L158M's macros
and L158U's handler (`testdata/lib158/README.md`, "Round 2"), each with
its own output file, so a call that hangs or kills its image loses only
its own program; the node name routines run last. Three choices in it
are guesses the run will settle:

- DECODE_FAULT's user-procedure is passed as an entry mask's address,
  which the 5.0 manual allows ("bound procedure value or procedure
  entry mask"). The signal procedure is called in the manual's format
  order (flag, context, signal-arguments; D22, D23) and in its Fortran
  example's (flag, signal-arguments, context; D24), with the context
  passed as the action routine got it, as the example does.
- CVT$FTOF's options are passed by value, as its argument table says;
  C29 passes an address instead, as the prose says ("the address of a
  longword bit mask").
- LIB158X's argument lists for the Tier C routines.

**Round 3** (written 2026-12-09) asks what round 2 left open (the
progress log's "round 2's results"). It runs each case in an image of
its own, under a 30-second watchdog (L158V), so a crash or a hang costs
one case. It has five programs:

- LIB158E: DECODE_FAULT's cases, with D01 run in three forms of the
  action routine. The forms are a ZEM descriptor, a BPV descriptor, and
  round 2's entry mask address; the VSI manual says "by descriptor,
  procedure descriptor" (V.18). The other cases run in the first form
  that reaches the action routine. It also has T09.
- LIB158O: P11 with other precision-data values, every DIV_PK_SHORT
  case, CVT$FTOF, and FOR$CNV_OUT.
- LIB158G: GETQUI's queue and job functions without the search-number.
- LIB158A: PARSE_NCB, BUILD_NODESPEC, and the node names with real
  quotation marks, and $GETMSG of 0x03B08492.
- LIB158I: V.21's argument against a main image's routine's first
  argument, each as an offset from its own image's LIB$INITIALIZE.

LIB158C.COM also asks two DCL questions that writing it raised (the
log's "round 3 written").

**Round 4** (written 2026-12-09) asks what round 3 left open (the log's
"round 3's results"), in the same way, with three programs:

- LIB158K: DIV_PK_LONG's precision-data from 30 to 65534 and from -1 to
  ^X80000000, each quotient's digits saying what power of ten was used
  (V.30). DIV_PK_SHORT's time: the same quotients from small and large
  data, each case's CPU time printed, the last under a 120-second
  watchdog (V.31).
- LIB158H: TRANSLATE_QUEUE without search-flags, and DISPLAY_JOB after
  a wildcard DISPLAY_QUEUE, reading the job's items with
  QUI$M_SEARCH_FREEZE_CONTEXT (V.34).
- LIB158Y: PARSE_NCB with two, three, and five arguments, strings too
  short and dynamic, and blocks with optional data, an object number, a
  node address, and an account (V.36).

LIB158R4.COM also asks whether a CALL of a label that isn't there ends
a subroutine with SET NOON (D3) and a procedure with SET NOON (D4).

## Round 1's results (VMS 7.1, 2026-12-09)

The author ran round 1 on the simh VAX (OpenVMS VAX V7.1, a VAX 8600).
`vax/lib158.raw` is the session, and `vax/lib158-vax.txt` is LIB158's
output. What it shows:

- **V.1 The census.** 7.1's LIBRTL.EXE and LIBRTL2.EXE have every one of
  7.3's 322 universal symbols, each at exactly 7.3's offset from its
  image's reference symbol. Only the two names 7.3 also lacks
  (LIB$GET_LOGICAL, LIB$CVT_TIME) are missing. So **no remaining routine
  is 7.3-only**: every one, Tier B and Tier C included, can be probed on
  7.1, and nothing need be built from the VSI manual alone.
  LIB$GET_LOGICAL stays govax's own (D.10).
- **V.2 A symbol the image hasn't** (B02, B14) gives LIB$_KEYNOTFOU, both
  signaled and returned, at *error* severity: 0x001582FA. The definition
  `LIB$_KEYNOTFOU` (0x001582FC) is severe. The signal has no FAO
  arguments.
- **V.3 An image that isn't there** (B03) gives LIB$_ACTIMAGE
  (0x001512BA, "error activating image !AS") with one FAO argument, a
  string, then RMS$_FNF. Which string (the name as given, or the file
  specification) is a round 2 case.
- **V.4 Punctuation in the file name** (B04 `:`, B05 `.`) gives
  SS$_IVLOGNAM, signaled without arguments.
- **V.5 Case.** A lowercase symbol is found (B06). 7.1 accepts the fifth
  argument and honors LIB$M_FIS_MIXEDCASE: with it, `lib$get_vm` and
  `shr_add` aren't found (B07, B18).
- **V.6 An image already active.** LIBRTL, activated by RUN, isn't
  activated again: the value is the address `G^LIB$GET_VM` gives (B01).
- **V.7 Values.** A relocatable symbol's value is the image's base plus its
  offset: SHR_ADD is callable (3+4 gives 7), and SHR_DATA lies 0x200
  past SHR_ADD (B09; govax's LINK must lay out L158S as VMS's does for
  the oracle to match). A universal constant is not relocated: SHR_ABS is
  0x2A (B10).
- **V.8 The database.** A second call returns the same value (B11). The
  key is the file name *uppercased*: `l158s` finds the same copy, and
  setting its SHR_DATA through one name shows through the other (B12).
  The manual's "lexically different" holds only for a different name:
  L158LOG, a logical name for the same file, activates a second copy, its
  data 0x400 further on and still 12345 (B13).
- **V.9 The argument count isn't checked.** With two arguments (B15) the
  call succeeds, writing through the address left in the third slot of
  the argument list.
- **V.10 LIB$INITIALIZE.** An image that FIND_IMAGE_SYMBOL activates runs
  its LIB$INITIALIZE routines during the activation, once (B16, B17). The
  routine gets **one** argument, where RUN's gets more (Phase 113). What
  the argument is, is a round 2 case.
- **V.11 The VAX runs DECnet-Plus**, unlicensed ("TPCONS: No valid DECnet
  License", `NET$STARTUP`, node `LOCAL:.SIMVAX`). The node name routines'
  round 2 cases run in that environment, not a Phase IV one, so D.9 is
  revisited with their results.

## Round 2's results (VMS 7.1, 2026-12-09)

The author ran round 2 on the same VAX. `vax/lib158b.raw` is the session
and `vax/lib158x-vax.txt` is each program's output. Five programs ran to
the end. LIB158D crashed in its first DECODE_FAULT case (D01) with an
access violation it couldn't handle, which ended the image. LIB158P hung
in P12, the first OTS$DIV_PK_SHORT case, and was interrupted. Its
CVT$FTOF and FOR$CNV_OUT cases didn't run, and neither did LIB158D's
T09 or D02 to D24. The author ran LIB158F, X, and N by hand after that.
What it shows:

- **V.12 The trees** (LIB158T) are textbook AVL trees. Every shape the
  dumps show is what AVL insertion with single and double rotations
  gives: the ascending and descending runs, the right-left and left-right
  cases (S02 to S05), and S01's fifteen keys. The balance word is the
  right subtree's height less the left's: -1 is left-heavy. The tree
  head moves to the new root after a rotation. INSERT_TREE returns
  LIB$_NORMAL (0x00158001), not SS$_NORMAL.
  - Calls. The compare routine gets 3 arguments from INSERT_TREE (key,
    node, user data) and 2 from LOOKUP_TREE (key, node). The allocate
    routine gets 3 (key, the cell for the new node's address, user
    data), and TRAVERSE_TREE's action routine 2 (node, user data). With
    INSERT_TREE's user data left off (six arguments, T03), the callbacks
    get 0 for it. TRAVERSE_TREE without its third argument (V02)
    passes 0 too.
  - A key already there with flags 0 (T01) returns LIB$_KEYALRINS
    (0x00158021), sets new-node to the existing node, and doesn't call
    the allocate routine. With flag 1 (T02) the duplicate is inserted
    to the left of the node it equals: in the left subtree, as the
    rightmost node there.
  - LOOKUP_TREE of a key not there (L02, L03) returns LIB$_KEYNOTFOU at
    its defined severity (0x001582FC, unlike FIND_IMAGE_SYMBOL's, V.2),
    and doesn't write the node cell.
  - An allocate routine that fails (T04, ^X1230) makes INSERT_TREE
    return LIB$_INSVIRMEM (0x00158214), not the routine's status. The
    tree is unchanged.
  - An action routine that fails (V03) stops the traversal, which
    returns the routine's status. The traversal is in order, a
    duplicate before the node it equals. An empty tree (V04) gives
    LIB$_NORMAL and no calls.
  - Nothing is signaled.
- **V.13 GETQUI's queue and job functions** all failed: DISPLAY_QUEUE and
  TRANSLATE_QUEUE gave JBC$_INVITMCOD (0x00048064), and DISPLAY_JOB then
  JBC$_NOQUECTX (0x000481BA), with nothing written. The queue was there
  (`SHOW QUEUE/FULL` in the log). LIB158Q's QUI macro passes all eight
  arguments, the search-number as the address of a 0. The likeliest
  reading is that LIB$GETQUI sends QUI$_SEARCH_NUMBER whenever the
  argument is present, and $GETQUI refuses that item for a queue
  function. Round 3 calls them without it.
- **V.14 GETQUI's characteristic functions** worked, with the same
  argument list: DISPLAY_CHARACTERISTIC of L158_C1 for
  CHARACTERISTIC_NUMBER (Q20) writes 23 to resultant-value *and* "23"
  to resultant-string (length 2). For number 42 and CHARACTERISTIC_NAME
  (Q21) it writes "L158_C2" (length 7) and leaves resultant-value alone.
  CANCEL_OPERATION (Q13 and the set-up calls) returns 1, writes 0 to
  resultant-value and "0" to the string, length 1. With only its
  function argument (Q22) it returns 1.
- **V.15 LIB$GET_HOSTNAME** on that VAX, which has no IP stack, returns
  LIB$_NOHOSNAM (0x00158474) with no flags or flags 0, writing nothing.
  With flag 1 it returns 1 and an empty string. Flags 2 is LIB$_INVARG.
  Nothing is signaled. A third argument of 0 is no different from
  none.
- **V.16 LIB$GET_ACCNAM_BY_CONTEXT** returns the access names table of the
  object class of a `$GET_SECURITY` context. For a file the names are
  READ, WRITE, EXECUTE, DELETE, CONTROL, and the table is the very one
  `LIB$GET_ACCNAM` gives for class FILE (A03: the same address); for a
  device it is READ, WRITE, PHYSICAL, LOGICAL, CONTROL. A context of
  12345 is SS$_BADCONTEXT (0x2324), one of 0 SS$_NOCLASS (0x24DC), and
  one argument LIB$_WRONUMARG (0x0015835C), each returned, not signaled.
- **V.17 LIB$SIM_TRAP** (T01 to T08, T10, T11) turns a floating fault into
  the matching trap, as the manual says, and settles what "simulates the
  trap" stores:
  - The fault (SS$_FLTDIV_F 0x4BC, FLTOVF_F 0x4B4, FLTUND_F 0x4C4) is
    resignaled as the trap (SS$_FLTDIV 0x494, FLTOVF 0x48C, FLTUND
    0x49C), three longwords, the PC now the next instruction's. The
    handler that called SIM_TRAP sees the trap. When the handler
    continues, the program goes on after the instruction.
  - The destination gets the reserved operand: ^X8000 in its first word,
    0 in the rest, whether memory (DIVF3, DIVD3, DIVG3, DIVH3) or a
    register (DIVF2 to R6). The condition codes are N and Z set, V and C
    clear. For an underflow with FU set (T04) the destination is 0 and
    only Z is set.
  - Other registers are as they were at the fault.
  - A condition that isn't a floating fault is SS$_RESIGNAL (0x918),
    returned: an access violation (T08), a condition that isn't a fault
    at all (T10), and an integer divide by zero (T11, a trap already).
- **V.18 LIB$DECODE_FAULT** (D01) crashed the image. With its
  user-procedure argument the address of an entry mask (the 5.0
  manual's "procedure entry mask"), it raised an access violation at a
  garbage address (FEA3EDAC, reason 5) that no handler caught, then an
  OPCDEC fault at a PC in the stack. The garbage address fits
  DECODE_FAULT reading the argument as a descriptor's address (the
  manual's Fortran example passes the routine `%DESCR`) and using what
  it took for the descriptor's pointer. Round 3 passes a bound procedure
  value descriptor.
- **V.19 OTS$DIV_PK_LONG** (P01 to P11) divides packed decimal: the
  quotient is dividend × 10^data / divisor, truncated toward zero, stored
  in the quotient's precision.
  - Its sign is negative when the operands' signs differ, and a negative
    zero (P09) gives a positive 0.
  - P01 and P08 show scale-data doesn't change the result.
  - A quotient too long for its precision (P06) signals SS$_DECOVF
    (0x4A4) and stores its low digits.
  - A zero divisor (P07) signals SS$_FLTDIV (0x494) and stores nothing.
  - P11 (1000 / 3, data -1, precision 10) is unexplained. It stored 333
    and signaled SS$_DECOVF, where 33 and no overflow were expected.
    Round 3 tries more data values.
  - P12 (OTS$DIV_PK_SHORT, 1 / 7, a one-digit divisor) didn't return in
    three minutes of CPU time.
- **V.20 LIB$FIND_IMAGE_SYMBOL's message** (F01, F02). LIB$_ACTIMAGE's
  string is the expanded file specification, with the version's `;` but
  no number: `SIMVAX$DUA0:[L158B]L158NONE.EXE;` for `SYS$DISK:[].EXE`,
  and `SIMVAX$DUA0:[SYS0.SYSCOMMON.][SYSLIB]L158NONE.EXE;` with the
  default SYS$SHARE. The signal is LIB$_ACTIMAGE, 1, the string's
  descriptor, then RMS$_FNF with no STV: four longwords.
- **V.21 LIB$INITIALIZE's argument** (F03). L158J's routine got one
  argument, which points 0x655 bytes into L158J, inside the
  LIB$INITIALIZE module's code. govax's LINK puts that module at 0x600, so
  the argument is likely 0x55 into the module. What it points to is an
  entry mask, ^X4000 (IV set, no registers saved), followed by
  `MOVL L^...(PC),R12` and a branch: so the argument is a procedure.
  Phase 113 found a shareable image's routine gets one argument under RUN
  too. The likeliest reading is that the argument is the init coroutine,
  as a main image's routines get in their first argument. Round 3
  confirms by comparing it with a main image's first argument.
- **V.22 Dependencies are shared** (F04 to F07). FIND_IMAGE_SYMBOL of an
  image linked against L158S (L158K) activates L158S along with it.
  K_CALL, through L158S's SHR_ADD, gives 7 for 3 and 4. L158K's
  SHR_DATA is the very cell a later FIND_IMAGE_SYMBOL of L158S
  returns, holding 12345.
- **V.23 The Tier C routines** (LIB158X), as far as the guessed argument
  lists reached:
  - **LIB$CVTDF** (D_floating, F_floating), both by reference, converts
    with rounding: D 1.0 is F ^X4080, and a D value half an F unit past
    1.0 rounds up to ^X14080. It returns -1 (^XFFFFFFFF) in R0 when it
    succeeds. A reserved operand returns SS$_ROPRAND (0x454), writing
    nothing. Fewer than two arguments return SS$_ACCVIO. Nothing is
    signaled.
  - **LIB$GET_OPCODE** returns in R0 the byte at the address its first
    argument holds (by value: MOVL's ^XD0 at OPCINS, X06). Passing a
    cell holding the address (X07) returned that cell's first byte. A
    second argument isn't written. The manual's purpose (the opcode a
    breakpoint replaced) needs the debugger's breakpoint table, which a
    program alone can't show.
  - **LIB$UID_TO_ASCII** (uid, string) writes the 16-byte UID as
    `04030201-0605-0807-090A-0B0C0D0E0F10`. The first longword and two
    words are shown as numbers, and the last eight bytes in memory
    order. The digits are uppercase and the string is blank-padded. A
    third argument isn't written (X11). Into 32 characters (X22) it
    truncates and returns LIB$_STRTRU.
  - **LIB$ASCII_TO_UID** (string, uid) is the inverse, in either case.
    The all-zero string gives a zero UID. Text that isn't a UID is
    LIB$_BADFORMAT (0x00158464), returned, and the UID isn't written.
  - **LIB$COMPARE_UID** (uid1, uid2, result) writes 0 for equal and -1
    when uid1 is less (X19, X20). With two arguments (X16 to X18) it
    writes through the empty third slot: SS$_ACCVIO, signaled.
  - **SYS$CREATE_UID** works on 7.1.
  - **LIB$PARSE_NCB** returned LIB$_SYNTAXERR (0x00158284) for every
    case, but the cases were wrong. In MACRO-32, `""` inside a string is
    two strings put together, not a quotation mark, so `NODE::""TASK=FOO""`
    was `NODE::TASK=FOO`. govax's assembler does the same. Even `FOO`
    alone was a syntax error, so the right argument list is still open.
  - **LIB$VM_MALLOC_P** (size) returns the block's address in R0, like the
    C library's `malloc`. A second argument is ignored: with a zone
    first (X45) the zone's address was taken as the size. VM_FREE_P,
    VM_CALLOC_P (count, size), and VM_REALLOC_P (address, size) follow
    the same model. VM_MALLOC_INIT_P returns 0x01E18001. The _P heap is
    not LIB$VM_MALLOC's: its blocks lie 64 KB apart (X41, X48).
- **V.24 The node name routines run under DECnet-Plus** (LIB158N).
  - The host's own name is known in either form. EXPAND_NODENAME gives
    `LOCAL:.SIMVAX` for SIMVAX, simvax, and `local:.simvax`, and
    COMPRESS_NODENAME gives SIMVAX for each. Every other name, valid
    Phase IV name or not, is the name service's condition 0x03B08492
    (to be named in round 3), returned.
  - GET_FULLNAME_OFFSET returns 1 and offset 0 for every name.
  - FIT_NODENAME expands a known name before fitting it. At width 4,
    SIMVAX becomes `LOCA` with LIB$_STRTRU; at 20 it is SIMVAX. Any other
    name is truncated to the width, with LIB$_STRTRU when it was cut.
  - TRIM_FULLNAME truncates the text as given, case kept.
  - COMPARE_NODENAME returns 0 in its result for SIMVAX against simvax
    or `LOCAL:.SIMVAX`, and the name service's condition for an unknown
    name.
  - An empty name is LIB$_INVARG everywhere.
  - BUILD_NODESPEC appends `::`, quotes a name with a blank (`"a b"::`),
    puts the access control string in as given between the name and
    `::`, and the secondary string after it. An empty name is
    LIB$_INVARG. Without resultant-length the string is blank-padded.
  - D.9's Phase IV model is not what 7.1 does here.

## Round 3's results (VMS 7.1, 2026-12-09)

The author ran round 3 on the same VAX. `vax/lib158c.raw` is the
session, and `vax/lib158x-vax.txt` is each program's output (E, O, G,
A, I). It ran to the end. Running one case in each image worked: three
DECODE_FAULT cases crashed, and five DIV_PK_SHORT cases timed out, and
each lost only itself. One crashed image took about a minute to run
down, which looked like a hang. A crash's report went both to the
terminal and to the .OUT file, since SYS$OUTPUT and SYS$ERROR were
different files.

- **V.25 DECODE_FAULT's action routine is passed by descriptor**, as the
  VSI manual says. A descriptor of type ZEM (form 1) or BPV (form 2)
  reaches the action routine. Through a BPV, R1 holds the bound
  procedure value's environment at the routine's entry. Round 2's bare
  entry mask address (form 0) crashes: an access violation in system
  space, then a reserved opcode on the stack (V.18's crash). D02 to D24
  ran in form 1.
- **V.26 The action routine's 13 arguments** (D01 to D21):
  - Opcode, by reference: a two-byte opcode is a word, ^X67FD for
    DIVH3.
  - Instruction PC: the faulting instruction's.
  - PSL, by reference: the fault's. FU shows in D08, T and TP in D21.
  - Registers: 16 longwords. R0 to R11 are as at the fault, and AP, FP,
    and SP are the faulting routine's. R15 is the address past the
    instruction, and an autoincrement shows already done (D03: R7 went
    from ^X200 to ^X204).
  - Operand count, then the operand types: a longword each, the data
    type times 8 plus the access. The access is 1 read, 2 modify, and 3
    write; the data type is 3 L, 6 F, 7 D, and 9 H. So F read is 49, F
    write 51, F modify 50, L read 25, L write 27, D read 57, and H read
    73.
  - Read locations: a memory operand's address. A register or literal
    operand's points to a copy of the value outside the program's data
    and the registers array.
  - Write locations: a memory operand's address. A register operand's
    points to its longword in the registers array.
  - Signal arguments: a copy of the signal array, not the one the
    handler passed, with the same condition. Then the signal
    procedure, a context (nonzero), and the user argument (0 if
    DECODE_FAULT got three arguments, D06). Last, the original
    registers, before operand evaluation: R7 is still ^X200 in D03.
- **V.27 What the action routine's status does:**
  - SS$_CONTINUE goes on after the instruction. What the routine wrote
    through the write locations stays, register operands included (R6
    in D02 and D11), and R15 can be changed (D19 continued at a CASEL
    target the routine set).
  - LIB$_RESTART runs the instruction again: D04's divisor, made 2.0,
    gave 0.5. After a trace fault with T and TP cleared (D21), INCL ran
    once more.
  - SS$_RESIGNAL passes the condition on to the next handler (D05). The
    faulting routine's handler isn't called again, and DECODE_FAULT
    doesn't return to its caller: it unwound the frames first, as the
    manual says ("call after stack unwind").
  - The signal procedure is called (flag, context, signal-arguments)
    (D22, D23). With flag 1 it signals the condition as a fault, its PC
    at the instruction; with flag 0 as a trap, its PC past it. The
    faulting routine's handler sees it. The Fortran example's order,
    (flag, signal-arguments, context) (D24), crashes.
- **V.28 What DECODE_FAULT handles.** It called the action routine for
  FLTDIV_F, FLTOVF_F, FLTUND_F, ACCVIO (D11, D19), ROPRAND (D12), BPT
  (D14: no operands, R15 past the BPT), and TBIT (D21). It returns
  SS$_RESIGNAL, without calling the routine, for a reserved opcode it
  can't decode (D13, opcode ^X57), an integer trap (D16), a condition
  of the program's own (D17), and a signal array that is no fault
  (D18). Instruction definitions replace the built-in ones (D15:
  DIVF3 as RL, RL, WL gave L types). One with an access code of 7 (D20)
  crashed the image.
- **V.29 LIB$SIM_TRAP as a routine's own handler** (T09) works on VMS:
  the trap it signals passes back through it (a trap now, so
  SS$_RESIGNAL) to the next handler, which got SS$_FLTDIV. govax's
  NOTIMPL stub loops here (round 2's log entry).
- **V.30 OTS$DIV_PK_LONG's precision-data is a signed longword**: -1
  (^XFFFFFFFF, P26) divides by 10, so 1000/3 gives 33. Data 0, 1, and 2
  give 333, 3333, and 33333 (P18, P19, P21). Round 2's P11 passed
  ^XFFFF, which is 65535, not -1. A data that large (P11, P20, P23)
  signals SS$_DECOVF and stores the quotient unscaled: 333, and 1018
  for P23. A quotient too long for its precision (P22, 333 into 2
  digits) stores its low digits, 33, and signals SS$_DECOVF. Where
  between 31 (round 2's P10, fine) and 65534 data turns to overflow is
  open.
- **V.31 OTS$DIV_PK_SHORT** gave 333 for 1000/3, data 0 (P24), and
  signaled SS$_FLTDIV for a zero divisor (P15). Every case whose
  quotient has more than three digits ran over 30 seconds: P12, P13,
  P14, P17, and P25 (1/7 with data 6, which is 142857). That fits
  division by repeated subtraction, its time growing with the quotient.
- **V.32 CVT$FTOF** (C01 to C31) returns a status mask in R0, the CVT$M_
  bits of `$CVTDEF`, not a condition: 0 for success.
  - Errors: INVALID_INPUT_TYPE (1, C21), INVALID_OUTPUT_TYPE (2, C22),
    and INVALID_OPTION (4). The last comes for an unknown bit (C23), two
    rounding modes (C24), and an address passed for the options (C29).
    So the options are by value, as the argument table says, and the
    output isn't written.
  - Without REPORT_ALL the mask is 0 even for a result that isn't exact
    (C10). With it: INEXACT ^X800, OVERFLOW ^X200, UNDERFLOW ^X400,
    INVALID ^X100, INFINITE 8, and DENORMALIZED ^X10.
  - Rounding to a VAX format by default (options 0, or only four
    arguments) is VAX rounding, a tie away from zero (C02, C30).
    ROUND_TO_NEAREST breaks a tie to even (C04); ZERO, POS, and NEG
    round as named (C03, C05, C06); BIASED_ROUNDING is VAX rounding
    (C07).
  - Out of range: to a VAX format, an infinity or a value too large
    saturates to the format's largest (C10, C11, C14), with OVERFLOW
    and INEXACT. To IEEE it gives infinity, with INFINITE as well
    (C15), or the largest finite number with FORCE_INF_TO_MAX_FLOAT
    (C16). A value too small to F gives 0 with UNDERFLOW and INEXACT
    (C17). A value that is an IEEE S denormal is stored as one (C18:
    ^X00080000, DENORMALIZED), or as 0 with FORCE_DENORM_TO_ZERO and
    INEXACT (C19).
  - Invalid: a NaN to F gives the reserved operand ^X8000, INVALID
    (C12), or 0 with FORCE_INVALID_TO_ZERO and no bit (C13). F's
    reserved operand to IEEE S gives the NaN ^X7FFFFFFF, INVALID (C20).
  - The other formats: big-endian IEEE T, bytes 3F F0 00 ... (C25).
    IBM_LONG (6) is four bytes, 41 10 00 00 (C26). CRAY is eight, 40 01
    80 00 ... (C27). IEEE X 1.0 has ^X3FFF in its high word (C28).
    Exact conversions (C01, C08, C09, C31) give 0.
- **V.33 FOR$CNV_OUT_I, _L, _O, _Z** (F01 to F10) right-justify in the
  output string. A value that doesn't fit fills it with asterisks and
  returns OTS$_OUTCONERR (^X178034), not signaled: F02 (123456789 in
  4), F07 (-1 in octal, 11 digits, in 8). FOR$CNV_OUT_L writes T or F
  by the value's low bit (2 is F), and FOR$CNV_OUT_Z writes -1 as
  FFFFFFFF.
- **V.34 GETQUI's queue functions work without the search-number**
  (V.13's reading). DISPLAY_QUEUE gives each item, the number also
  as decimal text: JOB_LIMIT 3, BASE_PRIORITY 3, QUEUE_STATUS ^X1000
  (stopped), QUEUE_FLAGS ^X20401. CHARACTERISTICS is a 128-bit mask in
  resultant-value (bits 23 and 42) and "23,42" as text. The search-number
  given (G10) is JBC$_INVITMCOD again. DISPLAY_CHARACTERISTIC works
  without it too (G22).
  - A string item into 3 characters is LIB$_STRTRU, "L15" (G07). A
    string item with no resultant-string is LIB$_INVARG (G08). A queue
    that isn't there is JBC$_NOSUCHQUE (G09). Leaving search-flags out
    too changes nothing (G23).
  - A wildcard DISPLAY_QUEUE keeps its context from one call to the
    next: the second gave JBC$_NOMOREQUE (G20, G21).
  - Every DISPLAY_JOB still gave JBC$_NOQUECTX, after a DISPLAY_QUEUE
    without the wildcard flag. Whether one after a wildcard
    DISPLAY_QUEUE works is open.
  - TRANSLATE_QUEUE still gave JBC$_INVITMCOD (G01), perhaps for the
    search-flags it was passed.
- **V.35 The node name routines with quotation marks** (LIB158A,
  case 1):
  - EXPAND_NODENAME and COMPRESS_NODENAME know the host's name in one
    more form, `.SIMVAX`. Any name with a quotation mark, an access
    control string, or `::` is IPC-E-BCKTRNSFAIL, 0x03B08492, "failure
    on the back translate address request" (case 2, and
    `F$MESSAGE`).
  - FIT_NODENAME compresses a known name and leaves any other as it
    is. TRIM_FULLNAME truncates the text.
  - BUILD_NODESPEC quotes a name holding a quotation mark, a blank, or
    `::`, doubling each quotation mark inside: `"Q""Q"::`, `"a""b
    c"::`, `"""a b"""::`, `"SIMVAX::"::`. Round 2's `DEC:.FOO` wasn't
    quoted. It puts an access control string in as given:
    `SIMVAX"USER PW"::OTHER`.
- **V.36 LIB$PARSE_NCB** (cases 3 to 8) writes an item list into its
  second argument's string, not text: for `NODE::"TASK=FOO"`, a word
  length (header included), a word code (^X0B the node, ^X0D the task
  or object name), then the name, for each part. `"0=FOO"` gives the
  same as `"TASK=FOO"`, and the access control string isn't in the
  list. Optional data (`/1234`) and a block without a node are
  LIB$_SYNTAXERR. With one argument it reads through the missing
  second: SS$_ACCVIO. The other three strings weren't written, so what
  arguments 3 to 5 are is open.
- **V.37 LIB$INITIALIZE's one argument is the init coroutine.**
  LIB158I's own routine (a main image's, six arguments) and L158L's
  (one argument) both got a first argument 0x55 past their image's
  LIB$INITIALIZE entry, at an entry mask of ^X4000. On govax the main
  image's is 0x51 past it, at a mask of ^X000C: govax's LIB$INITIALIZE
  module is laid out differently, which only a probe like this sees.
- **V.38 Two DCL answers** (the session's log). A subroutine *may* CALL
  a label outside it: L158D1's CALL L158D1B reached it, with $STATUS
  %X10010001. govax refuses with DCL-W-USCALL. A CALLed level doesn't
  inherit SET NOON: L158D2 ended at its error, and $STATUS was the
  error, %X10018292. govax does the same.

## Round 4's results (VMS 7.1, 2026-12-09)

The author ran round 4 on the same VAX. `vax/lib158r4.raw` is the
session, and `vax/lib158x-vax.txt` is each program's output (K, H, Y).
It ran to the end: no image crashed, and eight DIV_PK_SHORT cases timed
out.

- **V.39 OTS$DIV_PK_LONG's precision-data.** The quotient is right for
  data from -30 to 31 (K01, K02, K17 to K19), and below -30 it is 0
  (K20 to K22). Past 31 (K03 to K16, 32 to 65534) it signals
  SS$_DECOVF, and the quotient stored is 10**30/7, the quotient for data
  30, the same for every one of them. Round 3's overflowing cases, whose
  quotients had precision 10, stored the quotient for data 0 instead
  (P11, P20, P23). Both fit a routine that stores the unscaled quotient
  first, then scales it at most 30 digits at a time, storing each step
  that fits and signaling SS$_DECOVF at the first that doesn't: 1/7 into
  31 digits fits at 30 and not at 60 or at 32; 1000/3 into 10 digits
  doesn't fit at 30. A negative data value acts by its low byte, as
  ASHP's shift count does: -32768 and ^X80000000 (low byte 0) leave the
  quotient unscaled with no error (K23, K25), and -65535 (low byte 1)
  overflows 10**30 by one digit and signals SS$_DECOVF, leaving it
  unscaled (K24).
- **V.40 OTS$DIV_PK_SHORT doesn't end when precision-data isn't 0.**
  Data 0 is quick whatever the quotient: 9/3 and 1000000/3 (333333) took
  no measurable CPU time (S01, S09). Every case with data from 1 to 6
  ran past its watchdog, even 1/7 with data 1, whose quotient is 1 (S02
  to S08, S10), and S11 ran past 120 seconds. Round 3's P15 (zero
  divisor, data 6) signaled SS$_FLTDIV, so the divisor is checked before
  the loop that doesn't end.
- **V.41 LIB$GETQUI's job functions and TRANSLATE_QUEUE.**
  - TRANSLATE_QUEUE works with search-flags left out (H01: QUEUE_NAME
    "L158$BATCH"). With search-flags given, even as 0, it is
    JBC$_INVITMCOD (H02), as is an item other than QUEUE_NAME (H03).
    So LIB$GETQUI sends QUI$_SEARCH_FLAGS whenever the argument is
    present, as it does the search-number (V.34), and $GETQUI refuses it
    for TRANSLATE_QUEUE.
  - DISPLAY_JOB works after a wildcard DISPLAY_QUEUE (H04, H12, H14,
    H15), with search-flags 0, ALL_JOBS, or none. FREEZE_CONTEXT keeps
    the same job (H05 to H10), and the next call without it is
    JBC$_NOMOREJOB (H11). After a DISPLAY_QUEUE without the wildcard
    flag, even with FREEZE_CONTEXT, it is JBC$_NOQUECTX (H13).
  - The job's items: AFTER_TIME and SUBMISSION_TIME are the quadword in
    resultant-value and the time as `$ASCTIM` gives it, 23 characters,
    the day padded with a blank (" 1-JAN-2030 10:00:00.00"). UIC is the
    longword (^X00010004) and its name, "[SYSTEM]". USERNAME is text
    only. JOB_STATUS is QUI$M_JOB_HOLDING (4) and "4"; ENTRY_NUMBER 1
    and "1".
- **V.42 LIB$PARSE_NCB's arguments.** The third argument is a word that
  gets the item list's length: 15 for `NODE::"TASK=FOO"` (Y02). With
  only two arguments it writes the list and then writes the length
  through the missing third, an access violation at 0 (Y01). A fourth
  and fifth argument are left alone (Y03). An item that doesn't fit the
  string isn't written: in 8 bytes, only the node's item (Y04). A
  dynamic string isn't allocated; it is written through its pointer, 0
  (Y05). A node address is a node like any other ("1.2", Y09), and an
  account is dropped with the rest of the access control string (Y10).
  Optional data in either form (Y06, Y07), an object number (`17=`,
  Y08), and an object name (`FOO=`, Y11) are LIB$_SYNTAXERR: only
  `TASK=` and `0=` are taken.
- **V.43 Two DCL answers.** A CALL of a label that isn't there ends the
  subroutine with SET NOON in effect, its $STATUS %X10038148
  (DCL-W-USCALL, message inhibited) (D3). In a procedure with SET NOON
  it ends the procedure (D4). govax does both the same, the same
  $STATUS included.

## Decisions from the survey

- **D.6 FIND_IMAGE_SYMBOL** activates through RUN's activator: a new
  `ImageProcess` method loads one shareable image and its dependencies
  not yet active, fixes them up, and protects them, appending to the ICB
  list. The database is a map from the file name exactly as given to the
  ICB. A symbol comes from the image's global symbol table, which LINK's
  `link.ReadShareableImage` already parses. For an image govax
  stands for in Go, the value is the entry's stub address, from
  `vmsdef.ImageSymbols` and the shim's base. Round 1 settled the rest
  (V.2 to V.10): the database is keyed by the file name uppercased, and an
  image already active (RUN's) is reused. A missing symbol is
  LIB$_KEYNOTFOU at error severity, a missing image LIB$_ACTIMAGE over
  RMS's condition, and punctuation SS$_IVLOGNAM, each signaled and
  returned. The argument count isn't checked. An activated image's
  LIB$INITIALIZE routines run once, during activation, with one argument:
  the init coroutine's address, as a main image's routine gets first
  (V.21, V.37).
- **D.7 The trees** are written in Go over Phase 58's callbacks. The
  balancing is the textbook AVL insertion, and round 2's dumps hold it to
  VMS's shapes. Round 2 settled the rest (V.12): the callbacks' argument
  counts, 0 for user data left off, duplicates to the left,
  KEYALRINS, KEYNOTFOU, and INSVIRMEM returned, an action routine's
  failure returned, LIB$_NORMAL for success. The links are addresses
  (V.12's dumps). INSERT_TREE writes the new node's header itself
  (unconfirmed: VMS's probe cleared it in its allocation routine).
- **D.8 GETQUI** reuses LIB$GETJPI's item formatting, with the items
  S.3 lists formatted specially. Per V.14, a numeric item also fills
  resultant-string with its decimal text, and CANCEL_OPERATION writes 0
  and "0". The search-number and search-flags are sent only when present
  (V.34, V.41): the queue functions refuse the search-number, and
  TRANSLATE_QUEUE refuses search-flags, with JBC$_INVITMCOD. A wildcard
  DISPLAY_QUEUE keeps its context between calls, and DISPLAY_JOB needs
  it; string items follow LIB$GETJPI's STRTRU and INVARG rules. A time
  item is the quadword and `$ASCTIM`'s text, a UIC the longword and its
  name.
- **D.9 The node name routines** treat govax as a DECnet Phase IV node
  with no name service. A valid Phase IV name (one to six letters and
  digits, at least one a letter) is its own full name, uppercased;
  anything else is LIB$_INVARG. Round 2 confirms this if 7.1 has the
  routines; otherwise it's logged as unconfirmed. *Round 2 (V.24) showed
  7.1 under DECnet-Plus instead: only the host's own name is known, as
  `LOCAL:.name`, and any other name is the name service's error. The
  author chose 7.1's model (question 3): govax answers as a DECnet-Plus
  node `LOCAL:.` plus SCSNODE, which only knows itself.* Round 3 (V.35)
  adds the forms: `.name` is known too, any name with a quotation mark,
  access control string, or `::` is the name service's error, and
  BUILD_NODESPEC quotes a name holding a quotation mark, a blank, or
  `::`, doubling the quotation marks inside.
- **D.11 LIB$SIM_TRAP** (V.17): a floating fault is resignaled as its
  trap with the next instruction's PC; the destination gets the reserved
  operand (0 for an underflow with FU), the condition codes set to match;
  anything else is SS$_RESIGNAL, returned. govax's CPU raises faults as
  7.1's VAX does, so the shim does real work. Established as a routine's
  own handler (V.29), the trap it signals passes through it again and
  is resignaled, reaching the next handler.
- **D.12 OTS$DIV_PK_LONG** (V.19, V.30): dividend × 10^data / divisor,
  truncated, scale-data ignored; SS$_DECOVF signaled with the low digits
  stored; SS$_FLTDIV signaled for a zero divisor. The data is a signed
  longword. Round 4 (V.39) gives the rule govax follows: store the
  unscaled quotient (its low digits and SS$_DECOVF if it doesn't fit);
  for positive data, scale it 30 digits at a time up to the data,
  storing each step that fits and signaling SS$_DECOVF, the last stored
  quotient left, at the first that doesn't; for negative data, shift it
  by the data's low byte as a signed count, and signal SS$_DECOVF,
  leaving it unscaled, if that doesn't fit. That a scaling step under 30
  digits that overflows leaves the quotient before it, not its low
  digits, is unconfirmed. **OTS$DIV_PK_SHORT** (V.31, V.40) gives the
  same quotient for data 0 and the same zero-divisor error. For any
  other data VMS 7.1 never returns; govax returns the quotient the
  manual defines, dividend × 10^data / divisor, as for data 0, since a
  call that never ends is no behavior a program can use. (A deliberate
  difference from VMS.)
- **D.13 Tier C, settled** (V.23): LIB$CVTDF, GET_OPCODE (the byte at
  the address; govax's debugger, when it plants a breakpoint, can answer
  the replaced opcode), the three UID routines with SYS$CREATE_UID, and
  the VM_*_P family as a heap of its own with C's argument lists. They
  are built in subtask 8. LIB$PARSE_NCB (V.36) writes an item list of
  the node (code ^X0B) and the task or object name (^X0D) into its
  second argument, a fixed string, and its length into the third, a
  word, which it needs (V.42). It takes only `TASK=` and `0=`; optional
  data, an object number or name, or no node is LIB$_SYNTAXERR. An item
  that doesn't fit the string is left out; govax then returns
  LIB$_STRTRU (unconfirmed: VMS's status was hidden by the access
  violation).
- **D.14 FIND_IMAGE_SYMBOL's details** (V.20 to V.22): LIB$_ACTIMAGE's
  string is the expanded file specification ending in `;`; an image's
  dependencies are activated with it and shared with later calls.
- **D.15 DECODE_FAULT** (V.25 to V.28): the action routine comes by
  descriptor and is called through it (R1 the environment for a BPV),
  after the frames up to the handler are unwound, with V.26's 13
  arguments. The operand types and locations come from the opcode
  table (`internal/disasm`'s, or the instruction definitions given); a
  register or literal operand is read from a copy, and a register
  operand written into the registers array, which is loaded back when
  the routine returns SS$_CONTINUE or LIB$_RESTART. The signal
  procedure takes (flag, context, signal-arguments). A condition that
  isn't an instruction fault or trap, or an opcode it can't decode, is
  SS$_RESIGNAL without a call. A bad access code in an instruction
  definition is govax's choice: LIB$_INVARG, returned (VMS crashed).
- **D.16 CVT$FTOF** (V.32): a status mask in R0, the CVT$M_ bits,
  options by value, through `vaxfloat` (which has the IEEE, IBM, and
  CRAY forms). VAX rounding by default; the exception bits only with
  REPORT_ALL; VAX targets saturate, IEEE targets go to infinity.
- **D.17 FOR$CNV_OUT_I, _L, _O, _Z** (V.33): right-justified, asterisks
  and OTS$_OUTCONERR returned when the value doesn't fit.
- **D.10 LIB$GET_LOGICAL** is the one govax-only LIBRTL entry, at 0xC08.
  `vmsdef` keeps it in `govaxdefs.go`, beside the generated table, so
  regenerating from 7.3's files doesn't lose it. LINK and the shim
  table resolve it like any other entry. `TestRoutinesMatchLIBRTL` grows
  a check that no 7.3 entry moved.

## Questions for the author (subtask 1)

1. **The VSI OTS$ manual.** May VSI's public *OpenVMS RTL General Purpose
   (OTS$) Manual* be used as its LIB$ manual is? *Yes (the author,
   2026-12-09); CLAUDE.md's clean-room exceptions name it. Neither it nor
   Compaq's 7.3 edition describes the packed conversions (S.9).*
2. **One simh session or two.** Round 1 is ready to run now. Should round
   2 be written first, so that one session runs both? *Round 1 runs now
   (the author, 2026-12-09); round 2 follows.*
3. **Which DECnet the node name routines model.** govax has no network.
   7.1 on the simh VAX runs DECnet-Plus (V.24): the host's own name
   expands to `LOCAL:.SIMVAX`, and every other name is the name
   service's error. D.9 proposed a Phase IV node with no name service,
   where any valid Phase IV name stands for itself. The recommendation is
   to follow 7.1 (DECnet-Plus, the node `LOCAL:.` plus SCSNODE, only the
   host known), since that is what the probe can hold govax to. *7.1's
   model (the author, 2026-12-09); D.9 records it.*

## Subtasks

1. **Survey and probe plan** (done 2026-12-09). Read the 5.0 and VSI manuals' entries for
   every Tier A and B routine, and for the OTS$ 5.0 manual's packed
   decimal routines. List VMS 7.1's LIBRTL.EXE and LIBRTL2.EXE universal
   symbols with a probe, a MACRO program that calls FIND_IMAGE_SYMBOL for
   each candidate name (which also probes FIND_IMAGE_SYMBOL), to see
   which of the 49 entries 7.1 has. Write each routine's decisions here.
   *(Survey, decisions D.6 to D.10, and probe round 1 done and run on
   VMS 2026-12-09; round 2 written and run 2026-12-09, D.11 to D.14
   from it; round 3 written and run 2026-12-09, D.15 to D.17 from it.
   Round 4 written and run 2026-12-09.)*
2. **The trees** (done 2026-12-09): INSERT_TREE, LOOKUP_TREE, TRAVERSE_TREE, over Phase 58's
   callbacks; the node layout is the manual's, since the program reads it.
3. **FIND_IMAGE_SYMBOL** (D.3; done 2026-12-09): activation during a run, the ICB list,
   errors, and govax's Go images; its effect on SHOW IMAGES and the
   debugger; VAX-VMS-INTERNALS.md's section on image activation.
4. **GETQUI and GET_ACCNAM_BY_CONTEXT** (done 2026-12-09): jackets over `$GETQUI` and the
   object class tables GET_ACCNAM uses. The queue manager's
   characteristics (DEFINE/CHARACTERISTIC, DELETE/CHARACTERISTIC,
   INITIALIZE/QUEUE/CHARACTERISTICS), which round 2 asks about.
5. **GET_HOSTNAME and the node and full name routines** (done 2026-12-09).
6. **DECODE_FAULT and SIM_TRAP** (LIBRTL2; done 2026-12-09): the faulting instruction's
   operands through `internal/disasm`, as FIXUP_FLT finds them.
7. **LIB$GET_LOGICAL** (D.5; done 2026-12-09), if the review keeps it: the extension
   entry, LINK's resolution of it, and a test that a govax-only entry
   doesn't move any 7.3 offset.
8. **Tier C** routines the probe settled (done 2026-12-09).
9. **Tier D**: the OTS$ packed decimal conversions (JSB) and division,
   FOR$CNV_OUT_*, CVT$FTOF (done 2026-12-09; the JSB conversions stay
   stubs, as the author's answers decided).
10. **The program and close-out**: `testdata/lib158/`, its console test,
    the VMS run and oracle; USERS-GUIDE.md's Appendix B (the new routines,
    TPARSE and TABLE_PARSE, and the routines still stubbed); HELP if a
    topic lists routines; PLAN.md's summary; DEVIATIONS.md for what stays
    unconfirmed (done 2026-12-09).

## Progress log

### 2026-12-09 — planned

The review of what LIBRTL lacks, from `librtl.Missing()` and
`MissingJSB()` against VMS 7.3's transfer vector and the VSI manual's
routine list ("Where LIB$ stands"). Phases 60 and 61 were still marked
planned, though most of their routines were done in Phases 80, 83, and
113. This phase is proposed to take what remains.

### 2026-12-09 — the review, and subtask 1's survey

The author took all four recommendations ("The review"). Phases 60 and
61 are closed with notes in place, and PLAN.md's index says so.

The survey (S.1 to S.10) read each remaining routine's entry in the 5.0
and VSI LIB$ manuals, the 5.0 OTS$ manual, and the 2.0 RTL manual.
FOR$CNV_OUT_* and OTS$DIV_PK_* turned out to be documented, so they
leave Tier C. The OTS$ packed conversions and CVT$FTOF have no manual at
hand (question 1). govax's CPU raises floating *faults*, so SIM_TRAP and
DECODE_FAULT have real work to do. Decisions D.6 to D.10 follow from the
survey.

Probe round 1, `testdata/lib158`: LIB158 (the census and FIND_IMAGE_SYMBOL
cases B01 to B18), the name table `l158n.mar` written by `gen.go` from
`vmsdef.ImageSymbols`, the shareable images L158S and L158I, LIB158.COM,
the ttprobe script, and the exchange and extract scripts. On govax it
assembles, links (L158S and L158I as shareable images), and runs to the
end, each call stopping at the NOTIMPL stub and caught by the program's
handler. LIB158.COM was run on govax with the exchange volume standing
in for SYS$SYSDEVICE.

### 2026-12-09 — the author's answers

The VSI OTS$ manual may be used (CLAUDE.md's exceptions now name it), and
the author is running round 1 now. Neither VSI's OTS$ manual
(docs.vmssoftware.com) nor Compaq's 7.3 edition (AA-PV6HD-TK), found on
a public mirror, describes the OTS$CVTxP_R9 family. They are COBOL's
compiler support entries (six are aliases of `COB$CVTxP_R9`), so they
stay stubs. CVT$FTOF turned out to be in the VSI LIB$ manual (its CVT$
section), so it moves to Tier D (S.9).

### 2026-12-09 — round 1's results

The author ran round 1 on VMS 7.1 (`testdata/lib158/vax`). V.1 to V.11
record what it showed. The census is the headline: 7.1 has all 322 of
7.3's LIBRTL and LIBRTL2 symbols, at the same offsets, so the whole phase
can be held to 7.1. FIND_IMAGE_SYMBOL's open rules are settled except two
details that round 2 adds (V.3, V.10). The node name routines will be
probed under DECnet-Plus (V.11).

### 2026-12-09 — round 2 written

Round 2 is seven programs in `testdata/lib158` (S.11; the README's
"Round 2"): LIB158T (the trees), LIB158Q (GETQUI, GET_HOSTNAME,
GET_ACCNAM_BY_CONTEXT), LIB158D (SIM_TRAP and DECODE_FAULT), LIB158P
(OTS$DIV_PK_*, CVT$FTOF, FOR$CNV_OUT_*), LIB158X (Tier C), LIB158F
(FIND_IMAGE_SYMBOL's V.3 and V.10, with the shareable images L158J and
L158K), and LIB158N (the node name routines, last). LIB158B.COM builds
them, sets up and takes down LIB158Q's queue, and runs each to its own
.OUT file; `lib158b.script`, `exchangeb.cmd`, and `extractb.cmd` are the
session and the volume. On govax every program assembles, links, and
runs, each call reaching its NOTIMPL stub and caught; LIB158B.COM ran on
govax with the exchange volume standing in for SYS$SYSDEVICE.

Writing it found three things in govax:

- **A shim established as a condition handler looped when it signaled.**
  LIB158D's T09 makes LIB$SIM_TRAP the faulting routine's handler, as the
  manual allows. govax's stub signaled NOTIMPL, and the search for that
  began at the frame above the stub's, the faulting routine's, whose
  handler is the stub: so the stub was called for its own condition
  until the stack ran out, and the image ended with a silent ACCVIO.
  `corevms`'s `signal` now begins the search at the shim's own frame
  when the dispatcher called it (its saved PC is SYS$SRCHANDLER's), so
  the frames the first search looked at are passed over, as for a
  handler that calls LIB$SIGNAL (`TestSrchandler_shimHandlerSignals`).
  The real LIB$SIM_TRAP (subtask 6) is such a shim. T09 still loops on
  govax until then, in the unwind: the stub, frame A's handler, is
  called with SS$_UNWIND and signals again. It runs last in LIB158D.
- **`SYS$CREATE_UID` is a NOTIMPL stub.** LIB158X calls it for a UID
  to show UID_TO_ASCII's form. If subtask 8 builds the UID routines, it
  needs $CREATE_UID too.
- **DCL lacks DEFINE/CHARACTERISTIC, DELETE/CHARACTERISTIC, and
  INITIALIZE/QUEUE's /CHARACTERISTICS** (VMS 7.1 has all three). The
  queue manager has no characteristics, so GETQUI's
  DISPLAY_CHARACTERISTIC and QUI$_CHARACTERISTICS (Q06, Q20, Q21) can't
  be replayed until it does: subtask 4 adds them.

### 2026-12-09 — round 2's results

The author ran round 2 on VMS 7.1 (`testdata/lib158/vax`), and V.12 to
V.24 record what it showed. Five of the seven programs ran to the end.
LIB158D crashed in its first DECODE_FAULT case (V.18), and LIB158P hung
in its first DIV_PK_SHORT case (V.19). The author stopped the procedure
(Ctrl/Y, EXIT) and ran LIB158F, X, and N by hand. Settled: the trees
(D.7), SIM_TRAP (D.11), DIV_PK_LONG (D.12), GET_ACCNAM_BY_CONTEXT, the
GETQUI characteristic functions, GET_HOSTNAME without an IP stack,
FIND_IMAGE_SYMBOL's message and dependencies (D.14), and most of Tier C
(D.13). The node name routines answered as DECnet-Plus does, not as D.9
modeled (question 3).

Two lessons for the probes:

- MACRO-32's `""` inside a quoted string joins two strings; it is not a
  quotation mark. LIB158X's network connect blocks and LIB158N's quoted
  names lost their quotes. A string with a quotation mark needs another
  delimiter (`.ASCID /NODE::"TASK=FOO"/`).
- One image per program still lost a program's remaining cases to one
  bad call. Round 3 runs each risky call in its own image, under a
  timer that ends a hung call.

Round 3 is to cover:

- DECODE_FAULT with a bound procedure value descriptor, and SIM_TRAP
  established as the handler itself (T09).
- DIV_PK_LONG with more data values (P11), DIV_PK_SHORT (P12 to P17),
  CVT$FTOF (C01 to C31), and FOR$CNV_OUT (F01 to F10).
- GETQUI's queue and job functions without the search-number.
- PARSE_NCB, BUILD_NODESPEC, and the node names with real quotation
  marks, and the name service's condition 0x03B08492 named by $GETMSG.
- V.21's argument, against a main image's LIB$INITIALIZE routine's
  first argument.

### 2026-12-09 — question 3 answered; round 3 written

The author chose 7.1's DECnet-Plus model for the node name routines
(question 3, D.9).

Round 3 is in `testdata/lib158` (S.11; the README's "Round 3"): the
programs LIB158E, LIB158O, LIB158G, LIB158A, and LIB158I. L158V runs
one case in each image, under a watchdog. L158L is a shareable image
for LIB158I, and LIB158C.COM with its script and volume runs it all, about
110 images. On govax every program assembles, links, and runs, each
call reaching its NOTIMPL stub. T09, which still loops on govax, is
ended by the watchdog after 30 seconds. LIB158C.COM ran on govax with
the exchange volume standing in for SYS$SYSDEVICE.

Writing it found these:

- **A subroutine starts with ON ERROR THEN EXIT.** The first dry run's
  RUNPART subroutine quit without saving T09's output: the watchdog's
  status is fatal, and the caller's SET NOON doesn't reach a CALLed
  level. The DCL Dictionary says an ON action "applies only within the
  command procedure in which the command is executed" (ON), and govax
  applies that to a CALLed level too. RUNPART now sets NOON itself, since a crashed
  case on VMS would have lost its output the same way. LIB158C.COM's
  D2 checks that CALL is like @ here.
- **govax refuses a CALL from inside a subroutine to a label outside
  it** (DCL-W-USCALL). The DCL Dictionary says labels "are valid only
  for the subroutine level in which they are defined" (CALL), which
  doesn't settle it. LIB158C.COM now has no nested CALL, and its D1
  asks VMS. govax also leaves the subroutine at that warning, though
  NOON is set there; D1 shows whether VMS does too.
- LIB158E's DCASE set ACTMODE after PREP read it. That worked in round 2
  only because an earlier case had already set it. In an image of its
  own, a DECODE_FAULT case using a SIM_TRAP faulter would have had
  H_ST for its handler. It is set first now.
- LIB158G's item codes are 7.3's (`vmsdef`), all checked, so round 2's
  JBC$_INVITMCOD isn't a wrong item code.

### 2026-12-09 — round 3's results

The author ran round 3 on VMS 7.1 (`testdata/lib158/vax`), and V.25 to
V.38 record what it showed. Running one case in each image worked: the
three crashes and five timeouts each lost only their own case, and the
procedure ran to the end. Settled: DECODE_FAULT (D.15), the rest of
SIM_TRAP (D.11), DIV_PK_LONG's data and DIV_PK_SHORT (D.12), CVT$FTOF
(D.16), FOR$CNV_OUT (D.17), GETQUI's search-number (D.8), the node
names with quotation marks (D.9), and LIB$INITIALIZE's argument (D.6).
Subtask 1 is done but for a small round 4.

Two notes on probing:

- A crash's report went to the .OUT file as well as the terminal, since
  SYS$OUTPUT and SYS$ERROR differed. The README said only the terminal.
- A crashed image took about a minute to run down, long enough to look
  like a hang.

The DCL questions (V.38): VMS lets a subroutine CALL a label outside it,
so govax's DCL-W-USCALL there is a bug, fixed in the next commit. A
CALLed level not inheriting SET NOON, as govax does, is confirmed.

Round 4, if the author wants it, is small:

- TRANSLATE_QUEUE with search-flags left out, and DISPLAY_JOB after a
  wildcard DISPLAY_QUEUE.
- DIV_PK_LONG with data from 32 to 65534, to find where it turns to
  overflow, and DIV_PK_SHORT with one- and two-digit quotients.
- PARSE_NCB's arguments 3 to 5, and its item list for a longer block.

### 2026-12-09 — a CALL out of a subroutine

A CALL whose label isn't in the subroutine's lines now searches the
level that called it, and so on out to the first level that isn't a
CALL's (`dclshell`'s `callTarget`; `TestCallOutward`), as VMS 7.1's D1
showed (V.38). The outer level's search starts where that level is,
after its CALL, so a label behind it is found only if that level has
read past it (unconfirmed). HELP CALL and USERS-GUIDE.md say a
subroutine can call one outside it. Whether VMS also leaves a
subroutine at DCL-W-USCALL with NOON set, as govax does, is still
open.

### 2026-12-09 — round 4 written

The author asked for round 4. It is in `testdata/lib158` (S.11; the
README's "Round 4"): the programs LIB158K, LIB158H, and LIB158Y, run
by LIB158R4.COM with its script and volume, about 50 images. L158V
now takes the watchdog's seconds as a second number after the case
(`R4 36 120`), 30 if there is none, and its timeout line says how many;
round 3's programs run as before. On govax every program assembles,
links, and runs, each call reaching its NOTIMPL stub, and a looping
case was ended after 3 seconds when given 3 and after 30 by default.
LIB158R4.COM ran on govax with the exchange volume standing in for
SYS$SYSDEVICE. On govax, D3's subroutine ends at DCL-W-USCALL with
NOON set, and so does D4's procedure.

### 2026-12-09 — round 4's results; subtask 1 done

The author ran round 4 on VMS 7.1 (`testdata/lib158/vax`), and V.39 to
V.43 record what it showed. Settled: DIV_PK_LONG's out-of-range data
(D.12), GETQUI's job functions and TRANSLATE_QUEUE (D.8), and
PARSE_NCB's arguments (D.13). DIV_PK_SHORT doesn't return on VMS 7.1
when precision-data isn't 0; govax will return the manual's quotient
instead, a deliberate difference (D.12). The DCL answers (V.43) match
govax as it is.

That ends subtask 1: every routine the phase builds has its decisions
(D.6 to D.17), and what no probe settled is marked unconfirmed where it
is decided. Subtask 2, the trees, is next.

### 2026-12-09 — subtask 2: the trees

LIB$INSERT_TREE, LIB$LOOKUP_TREE, and LIB$TRAVERSE_TREE are in
`internal/librtl/tree.go`, registered as routines that call back
(codes 274 to 276). The nodes stay in the program's memory, read and
written as the search goes, so a program that reads its tree sees what
VMS's routines leave. `TestLib158TreesOracle` (in `librtl`) builds round
2's LIB158T as LIB158B.COM did and holds its output to VMS 7.1's line
for line: every shape after each insertion, the rotations, duplicates,
the errors, lookups, and traversals. It passed on the first run.

USERS-GUIDE.md's example of a routine govax lacks named
LIB$INSERT_TREE; it names SYS$GETLUI now, since by the end of this
phase few LIBRTL entries will be missing.

### 2026-12-09 — subtask 3: LIB$FIND_IMAGE_SYMBOL

LIB$FIND_IMAGE_SYMBOL is `internal/librtl/fis.go` (code 277, registered
as a routine that calls back), over an activator the console installs,
`corevms.System.FindImageSymbol` (`internal/machine/imagesymbol.go`),
as D.3 and D.6 planned:

- The image is RUN's activation of one more shareable image: `loadImage`
  at P0's high-water mark with the images it needs that aren't active,
  then `imageFixup` and `setImageProtection` for the new ones, which join
  the ICB list. Both loaders work: TestLib158FindImageSymbolOracle runs
  with paging off (copying) and TestLib158FindImageSymbolPagingOracle,
  isolated, with it on (mapping).
- `image-name` is the default file specification for that image alone
  (`rms.ImageLocator.Default`, through `ImageProcess.defaults`); the
  images it needs are found with SYS$SHARE:.EXE as always.
- The database is `ImageProcess.found`, keyed by the file name
  uppercased, and goes with the ICB list at the next activation. An image
  RUN activated, or one activated as another's dependency, is found on
  the ICB list by name (V.6, V.22).
- A symbol comes from the image's GST, read with
  `link.ReadShareableImage` the first time one is asked for (the ICB now
  keeps where its file was found, `ICB.source`). An image govax stands
  for gives the address a G^ reference resolves to: the shim stub, or the
  NOTIMPL stub of a routine govax lacks, or the entry in a vector the
  link placed.
- The new images' initialization routines (IHA$L_INISHR) run before the
  routine returns, through `Environment.Callback`, each with one
  argument, its list (the routine, then 0) on the stack, as RUN's driver
  calls a shareable image's; govax's LIB$INITIALIZE passes the init
  coroutine on (V.37).

The oracle builds LIB158 (round 1) and LIB158F (round 2) as LIB158.COM
and LIB158B.COM did and holds both to VMS 7.1's output: every B and F
case matched on the first run. Evened out first: the signal's stack
descriptor address (B03, F01, F02), the device and root in
LIB$_ACTIMAGE's string (`_DUA0:[SYSTEM.]` for `SIMVAX$DUA0:[SYS0.SYSCOMMON.]`),
F03's offset of the init coroutine into govax's own LIB$INITIALIZE
(V.37), and the census's offsets. The census finds exactly the names
VMS 7.1 finds, but LIBRTL's routines are stubs, not a transfer vector,
so the distances between them aren't VMS's: D.6's choice (B01, G^'s
address, matches instead). The test also checks the ICB list after
LIB158F: L158J, L158K, L158S, as SHOW IMAGES lists them, each with its
traceback table for the debugger.

Unconfirmed, govax's choices where no probe looked:

- The order of the initialization routines when one call activates
  several images: the order they were activated, the image named first
  and its dependencies after it, as RUN's driver calls them.
- An initialization routine runs with ASTs as the program left them
  (the manual says the routine disables them while it runs).
- LIB$_ACTIMAGE's string for a failure other than a missing file (an
  ident mismatch, a damaged header): the file name as given.
- A universal constant of an image govax stands for (LIBRTL's LIB$_
  condition values) isn't found: `vmsdef.ImageSymbols` doesn't record
  which image defines a constant.
- A failed activation takes its images off the ICB list but leaves
  their pages until the next image's activation deletes P0.

VAX-VMS-INTERNALS.md's 11.10 has a paragraph on an image activated
during a run. Its 11.11 bullet on initialization routines said govax's
LINK builds no LIB$INITIALIZE, untrue since Phase 113; it now says how
govax's differs from VMS's, and a new bullet says a run-time library has
no transfer vector in memory. Appendix B is subtask 10's.

### 2026-12-09 — subtask 4: GETQUI, GET_ACCNAM_BY_CONTEXT, and characteristics

The queue manager has characteristics now, as round 2's set-up needed:

- `internal/jobqueue` (`characteristics.go`) keeps the names
  DEFINE/CHARACTERISTIC gives numbers 0 to 127, in order of name, and a
  queue's characteristics as numbers (`Queue.Characteristics`), which
  `Check` holds to the rules.
- `corevms` (`characteristics.go`) defines and deletes them (OPER, the
  manager running here), lists them, and turns /CHARACTERISTICS's values
  into numbers. `$SNDJBC` has DEFINE_CHARACTERISTIC and
  DELETE_CHARACTERISTIC, and the queue functions take
  CHARACTERISTIC_NAME, CHARACTERISTIC_NUMBER, and NO_CHARACTERISTICS.
  `$GETQUI` has DISPLAY_CHARACTERISTIC (by name, wildcards, or number)
  and a queue's QUI$_CHARACTERISTICS, 16 bytes. F$GETQUI writes it
  "23,42", as LIB$GETQUI does (`FormCharacteristics`), and takes a
  number as DISPLAY_CHARACTERISTIC's object-id.
- DCL: DEFINE/CHARACTERISTIC, DELETE/CHARACTERISTIC[/LOG], SHOW
  QUEUE/CHARACTERISTICS, and /[NO]CHARACTERISTICS on INITIALIZE/QUEUE,
  START/QUEUE, and SET QUEUE. SHOW QUEUE/FULL shows `/CHAR=(23,42)` after
  /BASE_PRIORITY, as VMS 7.1's log did, and DELETE/CHARACTERISTIC of one
  not defined is the log's SEARCHFAIL with JBC-E-NOSUCHCHAR.
  `TestQueueCharacteristics` (console) holds them to the log and to the
  choices below.

`$GETQUI` follows VMS 7.1 where the probe found govax differed:

- A DISPLAY_QUEUE of one queue by its name keeps no queue context, with
  FREEZE_CONTEXT or without (G11 to G19, H13: DISPLAY_JOB is
  JBC$_NOQUECTX after it). Phase 98's own unit test had walked a queue's
  jobs after one; it now uses the wildcard flag, as VMS needs.
- SEARCH_NUMBER to DISPLAY_QUEUE, and SEARCH_FLAGS or an output item but
  QUEUE_NAME to TRANSLATE_QUEUE, are JBC$_INVITMCOD
  (`quiItemsRefused`).

LIB$GETQUI (`librtl/getqui.go`, code 278) asks `corevms`'s `QueueItem`,
which does the request in the caller's access mode's context and gives
the item's bytes and form. It sends the search arguments only when
given (D.8), writes a numeric item's value zero-extended to a longword
(whole when longer: a time's quadword, CHARACTERISTICS's 16 bytes) and
its text through LIB$GETJPI's `itemResult`, and returns $GETQUI's
refusal unsignaled with nothing written.

LIB$GET_ACCNAM_BY_CONTEXT (code 279) finds the class of a
`$GET_SECURITY` context (`Environment.SecurityContextAccess`) and
returns LIB$GET_ACCNAM's table for it. LIB$GET_ACCNAM now has a table
for every class `$GET_SECURITY` knows, not only FILE, each made the
first time the image asks and the same address after, so A03's
comparison holds. The DEVICE class's access names were READ, WRITE,
LOGICAL, PHYSICAL, CONTROL; VMS 7.1 gave PHYSICAL before LOGICAL (A05),
as RWPL has them, and `$GET_SECURITY`'s ACCESS_NAMES now does too.

The JBC messages for the new conditions were missing from
`vmsdef/jbcmessages.go`: NOSUCHCHAR is the log's text; REFERENCED,
INVITMCOD, INVCHANAM, NOMORECHAR, NOQUECTX, DUPCHARNAME, and DUPCHARNUM
are worded like the others, unconfirmed. `TestLibrtlMissingRoutine` used
LIB$GETQUI as its missing routine; it uses LIB$$GET_VM_POINTERS, which
stays a stub.

`TestLib158GetquiOracle` (librtl) builds LIB158Q, LIB158G, and LIB158H,
sets up each one's queue as LIB158B.COM, LIB158C.COM, and LIB158R4.COM
did (each in a queue database of its own, so its job is entry 1, as each
of VMS's was), runs G and H a case an image through L158V, and holds all
three to VMS 7.1's output: every case matched once the two `$GETQUI`
rules above were in. Evened out: H10's submission time, and LIB158Q's
LIB$GET_HOSTNAME lines (subtask 5's). The A cases (GET_ACCNAM_BY_CONTEXT)
are LIB158Q's.

USERS-GUIDE.md's batch section, HELP (DEFINE, DELETE, INITIALIZE, SET,
START, SHOW QUEUE, and F$GETQUI), and VAX-VMS-INTERNALS.md's queue
database paragraph are updated.

Unconfirmed, govax's choices where no probe looked:

- Refusals: JBC$_INVCHANAM for a bad name, JBC$_DUPCHARNAME and
  DUPCHARNUM for a name or number defined otherwise (the same name and
  number again changes nothing), JBC$_REFERENCED for deleting one a
  queue has; DEFINE/CHARACTERISTIC's number out of range is QUEMAN's
  INVQUAVAL, as a queue qualifier's is. A /CHARACTERISTICS name not
  defined is JBC$_NOSUCHCHAR.
- A name in /CHARACTERISTICS is translated through logical names first,
  as the DCL Dictionary's DEFINE/CHARACTERISTIC example shows.
- SHOW QUEUE/CHARACTERISTICS's column widths; DELETE/CHARACTERISTIC/LOG's
  message (DELETE-I-DELETED).
- $SNDJBC's characteristic items in one request are the queue's new set,
  as /CHARACTERISTICS is.
- A non-wildcard DISPLAY_QUEUE leaves a context a wildcard search made as
  it was (the probe's came after a cancel).
- $GETQUI's other functions refuse no other items: only the ones VMS
  7.1 refused are refused.
- DISPLAY_CHARACTERISTIC takes the name when both a name and a number
  are given (Q20 sent both), the number with no name.
- LIB$GETQUI's item code 0 for a function other than CANCEL_OPERATION
  writes 0 and "0", as CANCEL_OPERATION's did.
- A job has no characteristics (SUBMIT/CHARACTERISTICS isn't kept), so
  its QUI$_CHARACTERISTICS is 16 zero bytes, and no job waits for a
  queue's.
- LIB$GET_ACCNAM takes a class name as `$GET_SECURITY` does
  (abbreviations allowed).

### 2026-12-09 — subtask 5: GET_HOSTNAME and the node name routines

`librtl/nodename.go` has LIB$GET_HOSTNAME, EXPAND_NODENAME,
COMPRESS_NODENAME, GET_FULLNAME_OFFSET, FIT_NODENAME, TRIM_FULLNAME,
COMPARE_NODENAME, and BUILD_NODESPEC (codes 280 to 287), on D.9's model
as the author chose it (question 3): govax is a DECnet-Plus node whose
name service knows only the node itself. Its full name is `LOCAL:.` and
SCSNODE (`System.NodeName`), and the names known are SCSNODE,
`LOCAL:.`SCSNODE, and `.`SCSNODE, in any case. Every other name is
IPC-E-BCKTRNSFAIL, returned; `vmsdef` has the condition
(`IPCBckTrnsFail`) and its text as $GETMSG gave it (M01), so F$MESSAGE
and $GETMSG know it. The rules, each from V.24 and V.35:

- EXPAND_NODENAME gives the full name and COMPRESS_NODENAME SCSNODE for
  a known name.
- GET_FULLNAME_OFFSET is 0 for any name.
- FIT_NODENAME gives a known name's short form if it fits the width,
  else its full name cut to the width (VMS 7.1's `LOCA` at 4); any
  other name as given, cut. A cut is LIB$_STRTRU. The width is the
  buffer's length when it's omitted.
- TRIM_FULLNAME cuts the text as given.
- COMPARE_NODENAME expands both names: an unknown one is the name
  service's error even compared with itself; two known ones are the same
  node (0). The result is 1 until then, a failure's included.
- BUILD_NODESPEC quotes a primary name with a quotation mark, a blank,
  or `::`, doubling its quotation marks, then appends the access control
  string as given, `::`, and the secondary name.
- An empty name is LIB$_INVARG everywhere.

LIB$GET_HOSTNAME asks the TCP/IP stack, which govax hasn't, any more
than the probe's VAX had (V.15): LIB$_NOHOSNAM with flags 0 or none, an
empty name and SS$_NORMAL with flags 1, LIB$_INVARG with any other flag.

`TestLib158NodeNameOracle` (librtl) names the node SIMVAX, builds LIB158N
and LIB158A, and holds LIB158N and LIB158A's cases 0 to 2 to VMS 7.1's
output: every line matched on the first run. `TestLib158GetquiOracle`
now holds LIB158Q's GET_HOSTNAME lines too.

Unconfirmed, govax's choices where no probe looked:

- A missing output argument is LIB$_INVARG, and too few or too many
  arguments LIB$_WRONUMARG.
- A width of 0 given to FIT_NODENAME or TRIM_FULLNAME is the buffer's
  length, as an omitted one is.
- BUILD_NODESPEC quotes only for a quotation mark, a blank, or `::`; the
  probe tried no other special character. LIB$_NODTOOLNG is for a
  quoted primary name past 1024 characters, the VSI manual's limit.
- A known name in FIT_NODENAME whose short form doesn't fit is the
  full name cut, as 7.1's was at width 4; the probe tried only widths 4
  and 20, so whether VMS trims smarter at another width is open.

### 2026-12-09 — subtask 6: DECODE_FAULT and SIM_TRAP

Both are LIBRTL2 routines a condition handler calls (or, for SIM_TRAP,
establishes), and neither returns to it when it can act: the handler's
frames go, and the program resumes, the search goes on, or a new
condition is signaled from the frame the fault happened in. corevms has
that now as `FaultContext` (`faultcontext.go`), built on
`ConditionRegisters`, which also records the dispatcher's FP from the
handler's call frame. Its three ways out are `Resume` (end the
condition, go on in the faulting frame at a given PC with given
registers and PSL), `Resignal` (go on with the search past the handler,
as SS$_RESIGNAL would), and `Signal` (end the condition and dispatch
another from the faulting frame). Each first drops the dispatches
started inside the handler and abandons any routine that calls back
whose frames are being taken away, except the one asking.

LIB$SIM_TRAP (`librtl/simtrap.go`, D.11): the destination is the last
operand written (a floating one if there is one), found by working the
specifiers through again on a copy of the registers (`faultops.go`,
shared with DECODE_FAULT), its autoincrements made. It gets ^X8000 then
zeros with N and Z set, or zero with Z set for FLTUND_F, and the trap is
signaled with the PC past the instruction. As the faulting routine's own
handler it is called again with the trap and resignals it (T09).

LIB$DECODE_FAULT (`librtl/decodefault.go`, D.15), a routine that calls
back: it lays out a block below SP with the opcode, PC, PSL (TP set when
T is), the registers after and before the specifiers, the operand
count, types, read and write locations, copies of register and literal
operands, a copy of the signal array, the signal procedure's stub, and
the context, and calls the action routine through its descriptor (R1
the environment for a BPV). The signal procedure is a shim with no place
in LIBRTL2's transfer vector (code 910); the action routine gets the
address of its stub in the block, and the context is the block's
context longword, which the signal procedure finds by value or by
reference. `disasm.DisassembleWith` decodes an opcode by the program's
instruction-definitions. The instruction table holds the reserved
opcodes as RSVD_xx so the engine can fault on them; DECODE_FAULT treats
them as undecodable (D13).

`TestLib158FaultOracle` (librtl) holds LIB158D's SIM_TRAP cases and
LIB158E's to VMS 7.1's output; it skips the three cases VMS crashed on
and checks govax's answers to them instead: an access violation for an
entry mask taken as a descriptor (case 1), LIB$_INVARG returned for an
access code of 7 (D20), and LIB$_INVARG from the signal procedure for a
context it doesn't know (D24). The first run found two bugs of mine:
the block's registers read back one longword early, which sent the
program to its stack, and RSVD_57 decoded. With those fixed every line
matched. VAX-VMS-INTERNALS.md describes the fault context.

Unconfirmed, govax's choices where no probe looked:

- SIM_TRAP's destination for an instruction with two results (EMODx)
  is its last floating one.
- A resignal from the action routine (SS$_RESIGNAL) keeps the
  instruction's PC in the signal array: the manual lists PC among what
  the routine may change without saying from which array.
- A status other than SS$_CONTINUE, LIB$_RESTART, and SS$_RESIGNAL acts
  as a handler's would: success continues, failure resignals.
- AP, FP, and SP in the registers array are ignored on the way out.
- An immediate operand's read location is a copy, as a literal's is.
- The access and reserved-operand checks: an access violation's reason
  mask is the probe's, with the write bit for a write; a deferred
  operand whose pointer can't be read is an access violation.
- DECODE_FAULT with fewer than three arguments is LIB$_WRONUMARG, as is
  the signal procedure with fewer than three.

### 2026-12-09 — subtask 7: LIB$GET_LOGICAL

`vmsdef.GovaxImageSymbols` (`govaxdefs.go`) holds govax's own entry
points in VMS's shareable images, LIB$GET_LOGICAL at LIBRTL 0xC08 the
only one. They are merged into `ImageSymbols` when the package loads,
each given the order after its image's last symbol (so LINK still orders
the fixup cells by VMS's order, not falling back to names), and an init
check refuses a name VMS has. gen writes `ImageSymbols` back through
`WithoutGovaxImageSymbols`, so regenerating from 7.3's files neither
loses the entry nor writes it into `images_generated.go`; the round-trip
test does the same. `TestGovaxImageSymbolsAppended` (vmsdef) checks each
entry is past every VMS entry of its image, quadword-aligned, and last
in order, and `TestRoutinesMatchLIBRTL` that CVT$FTOF is still 7.3's last
LIBRTL entry at 0xC00 and that every govax entry is past it and has a
routine (D.10).

The routine (`librtl/logical.go`, code 290) is a jacket over
corevms's new `TranslateLogical`, $TRNLNM's lookup with $TRNLNM's
table-access check and acmode byte. It takes the VSI manual's eight
arguments, LNM$FILE_DEV by default, flags bit 0 as LNM$M_CASE_BLIND, and
returns SS$_ACCVIO for an argument it can't read or write, as the
logical-name routines do. `TestLibGetLogical` covers the arguments;
`TestLibGetLogicalLinks` has a MACRO program link to it with G^ and run.
LIB158's census in `TestLib158FindImageSymbolOracle` now finds
LIB$GET_LOGICAL, which VMS 7.1's didn't: its line is held to being found.

Unconfirmed, as no VMS at hand has the routine: an index past the last
equivalence string gives an empty string (as $TRNLNM's), flags bits
other than 0 are ignored, nine or more arguments are LIB$_WRONUMARG, and
a missing logical-name is LIB$_INVARG. A system whose SYS$SHARE has VMS's
own LIBRTL.EXE links against that file's symbols, which haven't the
entry.

### 2026-12-09 — subtask 8: the Tier C routines

D.13's routines are built, codes 291 to 301:

- **LIB$CVTDF** and **LIB$GET_OPCODE** (`librtl/oldentries.go`). CVTDF
  rounds through `vaxfloat` and returns -1; a reserved operand is
  SS$_ROPRAND and fewer than two arguments SS$_ACCVIO, returned. govax's
  debugger never writes a BPT into a program's code, so GET_OPCODE's byte
  is always the program's own opcode.
- **SYS$CREATE_UID** (`corevms/uid.go`), with `$CREATE_UID_S`,
  `$CREATE_UID`, and `$CREATE_UID_G` in govax's system macros
  (`internal/bootdata/files/starlet.mar`), and the three UID routines
  (`librtl/uid.go`). A UID's text is DCE's: the first longword and two
  words as numbers, the last eight bytes in order. COMPARE_UID compares
  the text, which orders the numbers by value.
- **LIB$PARSE_NCB** (`librtl/parsencb.go`): the item list of a node
  (^X0B) and a task (^X0D), each item's length counting its 4-byte
  header; only `TASK=` and `0=`; the output string written as a fixed
  string through its pointer, read before its length (A01's access
  violation at 4); the length word required.
- **The VM_*_P family** (`librtl/vmmalloc.go`) over a second C heap:
  corevms's `cHeap` became `cHeaps`, indexed by `CHeap`
  (`CHeapMalloc`, `CHeapMallocP`), with `CAllocateIn`, `CFreeIn`, and
  `CSizeIn`. The four routines share `cFree`, `cCalloc`, and `cRealloc`
  with LIB$VM_FREE, CALLOC, and REALLOC. VM_MALLOC_INIT_P returns 7.1's
  ^X01E18001.

`TestLib158TierCOracle` holds LIB158X and LIB158Y to VMS 7.1's output,
line for line, the VM cases' addresses masked and held instead to VMS's
pattern (a freed block is the next given, and LIB$VM_MALLOC's isn't the
_P heap's). `TestLib158NodeNameOracle` now runs all of LIB158A, its
PARSE_NCB cases A01 to A06 included. All three matched the first time
they ran. The unit tests (`tierc_test.go`, `corevms/uid_test.go`) cover
what the probes didn't reach.

Unconfirmed, as the probes didn't try them:

- CVTDF: an argument it can't read or write is SS$_ACCVIO, returned;
  D's largest values, which round past F's, are SS$_FLTOVF, returned,
  with nothing stored.
- GET_OPCODE: an address it can't read is SS$_ACCVIO, signaled.
- $CREATE_UID's UIDs are random (RFC 4122's version 4), not VMS's
  time-based ones; a program can't tell, only that each is new.
- COMPARE_UID writes 1 when the first UID is the greater.
- ASCII_TO_UID ignores trailing blanks, so a padded UID_TO_ASCII string
  reads back.
- PARSE_NCB: TASK in either case; a node is any characters but a
  quotation mark or colon; `TASK=` with no name is LIB$_SYNTAXERR; an
  item that doesn't fit is left out with every item after it, the
  length is of what was written, and the status is LIB$_STRTRU.
- The _P heap's blocks aren't LIB$VM_MALLOC's: LIB$VM_FREE refuses one
  (returns 0), as LIB$VM_FREE_P refuses one of LIB$VM_MALLOC's.
- What VM_MALLOC_INIT_P's ^X01E18001 means.

### 2026-12-09 — subtask 9: Tier D

The OTS$CVTxP_R9 family stays as missing-routine stubs: no manual
describes their register interfaces (the author's answers, above). The
rest of Tier D is built, codes 302 to 308:

- **OTS$DIV_PK_LONG and OTS$DIV_PK_SHORT** (`librtl/divpk.go`), D.12's
  rule over `cpu.ReadPacked` and `cpu.WritePacked`: the unscaled
  quotient stored first, a positive precision-data scaled 30 digits at
  a time, each step computed from the dividend, a negative one shifting
  by its low byte. Both leave R0 0. SS$_DECOVF and SS$_FLTDIV are
  signaled with `SignalFailure`, their signal arrays the condition
  alone, as VMS's were. OTS$DIV_PK_SHORT is OTS$DIV_PK_LONG's rule
  without scale-data, so for any precision-data it returns the quotient
  the manual defines where VMS 7.1's never returns (D.12's deliberate
  difference). Its alias OTS$DIV_PKSHORT shares its entry, which the
  shim fills.
- **FOR$CNV_OUT_I, _L, _O, _Z** (`librtl/forcnvout.go`): the value by
  immediate value, the text right-justified through OTS$CVT_L_Tx's
  `storeRightJustified`.
- **CVT$FTOF** (`librtl/cvtftof.go`) over CVT$CONVERT_FLOAT's types and
  `vaxfloat`: the mask, the 13 type codes, the options by value, the
  FORCE options, VAX outputs saturating, IEEE ones going to infinity.
  VMS 7.1 wrote IBM short's 4 bytes for code 6, which `$CVTDEF` calls
  CVT$K_IBM_LONG (C26), so govax's table has the two IBM codes the
  other way round from `$CVTDEF`'s, as 7.1's evidently has.

`TestLib158TierDOracle` holds LIB158P, LIB158O, and LIB158K to VMS 7.1's
output, line for line, without the OTS$DIV_PK_SHORT cases VMS never
returned from (govax's quotients for five of them are checked instead)
and with LIB158K's CPU times masked: the test's govax counts each
instruction as a millisecond of CPU time (QUANTUM 1), so the ~110
instructions a case and its printing take show as 11, where VMS showed 0.
Every compared line matched the first time. `tierd_test.go` covers the
choices the probe didn't reach.

Unconfirmed, as the probes didn't try them:

- DIV_PK: a scaling step of fewer than 30 digits that doesn't fit
  leaves the quotient before it; a precision past 31 is SS$_ROPRAND,
  signaled; a continued SS$_DECOVF or SS$_FLTDIV returns 0; an
  ill-formed packed string's nibbles are taken as they are, as the
  decimal instructions take them.
- FTOF: code 7 is IBM long (8 bytes); with more than one bad argument
  the mask has each one's bit; an infinity to IEEE is RESULT_INFINITE,
  or the largest value and RESULT_INEXACT with FORCE_INF_TO_MAX_FLOAT;
  an infinity or an overflow to IBM or CRAY is the largest value; an
  IEEE NaN in is the canonical ^X7FFF...F out, its payload dropped; an
  inexact IEEE denormal is also RESULT_UNDERFLOW; an overflow to a VAX
  format saturates whatever the rounding; an overflow to IEEE rounding
  toward zero is the largest value, as IEEE's rule has it; the IBM
  unnormalized and CRAY range options are taken but change nothing; a
  FORCE option that doesn't apply to the output isn't an error.

### 2026-12-09 — subtask 10: close-out

The probes were run on VMS 7.1 in rounds 1 to 4, and every program is
replayed by an oracle test in `internal/librtl` (the README's "The oracle
tests" table): `TestLib158FindImageSymbolOracle` (and its paging twin),
`...TreesOracle`, `...GetquiOracle`, `...NodeNameOracle`,
`...FaultOracle`, `...TierCOracle`, and `...TierDOracle`. Each builds
the programs with MACRO and LINK and runs them on a whole govax
(`consoletest.System`), so they are the console tests this subtask
names; none was added to the slow console suite.

USERS-GUIDE.md's Appendix B now says that every entry of 7.3's LIBRTL
and LIBRTL2 is provided but 15 (the OTS$CVTxP_R9 JSB routines and three
`$$` entries), and lists this phase's routines, LIB$TPARSE and
LIB$TABLE_PARSE, and the OTS$ and FOR$ entries, which it hadn't. It
notes LIB$GET_LOGICAL as govax's own and OTS$DIV_PK_SHORT's deliberate
difference. Appendix A has `$CREATE_UID` (subtask 8). No HELP topic
lists the routines, so HELP is unchanged. PLAN.md has the summary, and
DEVIATIONS.md an entry, "LIBRTL's last routines beside VMS 7.1's".

## Where things stand

- **The OTS$CVTxP_R9 JSB routines** stay missing-routine stubs: no
  manual describes which registers hold what, and a probe can't call
  them without knowing. A later phase could take them up if a COBOL
  manual of the time turns up.
- **Unconfirmed choices** are listed in each subtask's log. The ones a
  fifth probe round could settle: LIB$PARSE_NCB's status and length
  when an item doesn't fit (with a length argument this time);
  LIB$COMPARE_UID's result when the first UID is the greater;
  CVT$FTOF's code 7, its infinities to IEEE, and an inexact denormal;
  OTS$DIV_PK_LONG with a scaling step under 30 digits that overflows;
  LIB$CVTDF of D's largest values; and the _P heap's blocks given to
  LIB$VM_FREE.
- **No hands-on checks** are needed: every routine is reached by a
  program the oracles run.

