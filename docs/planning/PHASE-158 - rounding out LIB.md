# Phase 158 — Rounding out LIB$

**Status:** planned 2026-12-09, from the author's request; the plan's
decisions await the author's review ("Questions for the review").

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

## Subtasks

1. **Survey and probe plan.** Read the 5.0 and VSI manuals' entries for
   every Tier A and B routine, and for the OTS$ 5.0 manual's packed
   decimal routines. List VMS 7.1's LIBRTL.EXE and LIBRTL2.EXE universal
   symbols with a probe, a MACRO program that calls FIND_IMAGE_SYMBOL for
   each candidate name (which also probes FIND_IMAGE_SYMBOL), to see
   which of the 49 entries 7.1 has. Write each routine's decisions here.
2. **The trees**: INSERT_TREE, LOOKUP_TREE, TRAVERSE_TREE, over Phase 58's
   callbacks; the node layout is the manual's, since the program reads it.
3. **FIND_IMAGE_SYMBOL** (D.3): activation during a run, the ICB list,
   errors, and govax's Go images; its effect on SHOW IMAGES and the
   debugger; VAX-VMS-INTERNALS.md's section on image activation.
4. **GETQUI and GET_ACCNAM_BY_CONTEXT**: jackets over `$GETQUI` and the
   object class tables GET_ACCNAM uses.
5. **GET_HOSTNAME and the node and full name routines.**
6. **DECODE_FAULT and SIM_TRAP** (LIBRTL2): the faulting instruction's
   operands through `internal/disasm`, as FIXUP_FLT finds them.
7. **LIB$GET_LOGICAL** (D.5), if the review keeps it: the extension
   entry, LINK's resolution of it, and a test that a govax-only entry
   doesn't move any 7.3 offset.
8. **Tier C** routines the probe settled.
9. **Tier D**: the OTS$ packed decimal conversions (JSB) and division,
   FOR$CNV_OUT_*, CVT$FTOF.
10. **The program and close-out**: `testdata/lib158/`, its console test,
    the VMS run and oracle; USERS-GUIDE.md's Appendix B (the new routines,
    TPARSE and TABLE_PARSE, and the routines still stubbed); HELP if a
    topic lists routines; PLAN.md's summary; DEVIATIONS.md for what stays
    unconfirmed.

## Progress log

### 2026-12-09 — planned

The review of what LIBRTL lacks, from `librtl.Missing()` and
`MissingJSB()` against VMS 7.3's transfer vector and the VSI manual's
routine list ("Where LIB$ stands"). Phases 60 and 61 were still marked
planned, though most of their routines were done in Phases 80, 83, and
113. This phase is proposed to take what remains.
