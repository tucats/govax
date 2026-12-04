# Phase 130 — PL/I and VMS: definitions, services, handlers, and interoperation

**Status:** done 2026-12-01; the probe's VAX run (subtask 8) was done
in Phase 135's probe round, 2026-12-02 (`testdata/pli135`'s P1). Needs Phases 126 and 129. Part of the PL/I program laid out in
`PHASE-119 - PLI support.md` (Decisions 10, 18).

## Goal

A PL/I program uses VMS as the User's Guide's Part III describes:

- **govax's definition modules** (`internal/pli/sysdef`), searched last
  by `%INCLUDE`: `$SSDEF`, `$RMSDEF`, `$IODEF`, `$JPIDEF`, `$DVIDEF`,
  `$SYIDEF`, `$LNMDEF`, `$PSLDEF`, `$STSDEF`, `$DSCDEF`, `$PLIDEF`, the
  `PLI_FILE_DISPLAY` structure, and a module per system service and
  common RTL routine (`SYS$ASSIGN`, `LIB$GET_INPUT`, ...) declaring it as
  an ENTRY with parameter descriptors, as the User's Guide's 15.3 and the
  1983 manual's Appendix B describe; built also as a `.TLB` on the system
  volume (`SYS$LIBRARY:PLIGSYSDEF.TLB`, a name of our own so VMS's
  PLISYSDEF never collides);
- **system services and RTL routines** called with their mechanisms
  (Appendix B's Tables B-1 and B-2), status values tested as the User's
  Guide's chapter 16 shows (`IF ^STATUS` on the low bit, `$VMS_STATUS`-
  style fields);
- **global symbols**: GLOBALREF VALUE constants (`SS$_NORMAL`) resolved by
  LINK from govax's symbol sources;
- **PL/I procedures as handlers, AST routines, exit handlers, and
  callbacks** (LIB$ESTABLISH's interaction with ON-units, as the User's
  Guide's chapter 17 allows), `$DCLAST`, `$SETIMR`, `$DCLEXH`;
- **interoperation**: PL/I calling FORTRAN and MACRO and being called by
  them, sharing EXTERNAL data with COMMON blocks, character and array
  arguments by descriptor both ways;
- **a VMS probe** where a definition needs one (a structure's layout, an
  argument mechanism): a MACRO probe on the simh VAX, as earlier phases
  ran.

## Non-goals

- SORT's callable interface (govax has no SORT utility).
- `%DICTIONARY`.

## What exists

- FORTRAN's `internal/fortran/sysdef` and `mkforsysdef` as the model;
  `vmsdef` with every definition; the services, LIB$, and STR$ in Go.
- Much of the calling side, from Phases 125 and 126 (A.1).

## What must be created

- `internal/pli/sysdef`'s modules and its `.TLB`, `mkpligsysdef`, the
  system volume's copy;
- omitted arguments, and parameters with `*` extents (A.1's gaps);
- whatever services or RTL routines a test program finds missing
  (Decision 22).

## What must be carried forward

- The definition modules' form is our own (from `vmsdef`), so a
  definition VMS adds is a regeneration, not a hand edit.

## Design notes

- A service's ENTRY declaration gives each argument's mechanism: VALUE
  for by-value, a descriptor (`CHARACTER(*)`) for strings, ANY for
  buffers, and `OPTIONS(VARIABLE)` so trailing arguments may be omitted;
  RETURNS(FIXED BINARY(31)). (REFERENCE, which this note once named,
  isn't a VAX-11 PL/I attribute: Phase 125's A.10.)

## Open questions

- Whether VAX-11 PL/I's PLISYSDEF declared services with names like
  `SYS$ASSIGN` as module names (the User's Guide says so for SORT's;
  the survey confirms for services). *(Confirmed by the survey: the 1983
  manual's B.1 and the User's Guide's 19.1 name each service's module
  `SYS$name`; A.2.)*

## Subtasks

Revised by the survey (A.15, question 14) and accepted by the review.

1. **Survey** (done 2026-12-01): the User's Guide's chapters 14 to 17 and
   19 (with 18.1.3 and 20), the 1983 manual's Appendix B and 13.2, the VSI
   system services and LIB$ texts' form; govax's state; written as Part A.
2. **The constant and structure modules** (done 2026-12-01) (A.3, A.4): the families of
   `%REPLACE`s from `vmsdef` (the prefix table shared with FORTRAN),
   `$PLIDEF`, `$STSDEF`, `$CHFDEF`; `mkpligsysdef` and
   `SYS$LIBRARY:PLIGSYSDEF.TLB` on the system volume (A.7).
3. **Omitted arguments** (done 2026-12-01) (A.8): the parser's empty argument, sema's
   rule (OPTIONS(VARIABLE) only), a zero longword; the built-in
   abbreviations the manuals' examples use (`DIM`, ...).
4. **The service modules** (done 2026-12-01) (A.5): the signature table generated from
   the VSI text and checked against `starlet.mar`'s `_S` macros, the
   mapping to Tables B-1 and B-2, the overrides the manuals print; the
   manuals' examples (A.13) as corpus programs.
5. **The RTL routine modules** (done 2026-12-01) (A.6): LIB$ from the VSI LIB$ text, the
   same way; `LIB$GET_INPUT`, `LIB$PUT_OUTPUT`, and the condition
   routines in a test.
6. **Handlers, ASTs, exit handlers, callbacks** (done 2026-12-01) (A.10): PL/I procedures
   given to `$SETIMR`, `$DCLAST`, `$QIO`, `$DCLEXH`, LIB$ESTABLISH;
   signals from an AST routine; the ESTABLISH warning.
7. **Parameters with `*` extents** (done 2026-12-01) (A.11): arrays by class A descriptor,
   `CHARACTER(*) VARYING`, `BIT(*)`, from PL/I and from FORTRAN and
   MACRO, both ways.
8. **A VMS probe** (written and rehearsed 2026-12-01; the VAX run waits for the author) *(Resolved in Phase 135: run 2026-12-02.)* (A.12): a signal from an AST routine and a GOTO out
   of one, on the simh VAX in MACRO.
9. **End to end** (done 2026-12-01): a program using `$GETJPI`, `$TRNLNM`, timers and ASTs,
   LIB$ routines, and a FORTRAN library.
10. **Close-out** (done 2026-12-01): PLI-INTERNALS.md's section on VMS; PLI-MANUAL.md's chapter;
    HELP PLI's topic on the modules.

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-12-01:** Subtask 1, the survey, written as Part A: the 1983
  manual's Appendix B and 13.2, the User's Guide's chapters 14 to 17,
  18.1.3, 19 (System Services, which Part III's plan didn't name), and
  20's mailbox examples; the VSI system services and LIB$ texts' form.
  The User's Guide's scan lacks most even-numbered pages of these
  chapters (14-2, 14-4, 14-6, 14-8, 14-10, 14-12, 15-2, 15-4, 16-2,
  16-4, 17-2, 17-4 to 17-8, 19-4, 19-20, ...), among them 17-2, where
  LIB$ESTABLISH's relation to ON-units was, so A.10's rule is govax's.
  Answered the open question (A.2). Found by trying the compiler: the
  manuals' own calls with omitted arguments (`SYS$TRNLOG(A,B,C,,,,)`)
  don't parse, Phase 125 having read the manual as lacking them; arrays
  with `*` bounds, `CHARACTER(*) VARYING` and `BIT(*)` parameters, and
  `DIM` are NOTIMPL or unknown, and no later phase had them; `$STSDEF`'s
  structure, `CHARACTER(0)`, repeated identical `%REPLACE`s, and GLOBALREF
  FILE already work. The subtasks revised: omitted arguments, the RTL
  modules, and `*` extents are subtasks of their own (3, 5, 7), the
  probe narrowed to ASTs (8).
- **2026-12-01:** The review accepted every recommendation (questions 1
  to 14). Subtask 2 done: the family table (`DefinitionFamilies`) and the
  gathering of values (`DefinitionValues`, `DefinitionConstants`) moved
  from `internal/fortran/sysdef` to `vmsdef/defmodules.go`, FORTRAN's
  modules reading them unchanged. `internal/pli/sysdef` makes each family
  a module of `%REPLACE name BY value;` (signed decimal), and `$PLIDEF`
  from the `PLI$` names, which no family has, so FORTRAN gets no new
  module; the hand-written modules in `modules/` (`$stsdef.pli`, the User's
  Guide's 16.1 layout in govax's words; `$chfdef.pli`, the handler's three
  structures under VMS's names CHFDEF, CHFDEF1, CHFDEF2, with govax's
  CHF$ARG_COUNT for the argument count) follow a family's `%REPLACE`s,
  less any name the structures use, so `$CHFDEF`'s CHF$L_ offsets aren't
  replaced. `Library`, `mkpligsysdef`, `SYS$LIBRARY:PLIGSYSDEF.TLB` on the
  system volume (fixed time 2026-12-01), the built-in modules' file line
  `PLIGSYSDEF.TLB (built into govax)`. Tests: every module, and all 51
  together, compile without a message through the real compiler; counts;
  values (a negative one); `$CHFDEF`'s members at vmsdef's offsets; the
  library; a program using the names as the manuals do, its STATIC
  INITIAL from `$JPIDEF` checked in the MACRO. Corpus `stsdef.pli`
  (SYS$CLREF and SYS$SETEF's statuses, the fields). PLI-MANUAL.md's search list
  has its fourth place, HELP PLI and SYSTEM_VOLUME, MANUAL.md, and
  VAX-VMS-INTERNALS.md name the library. *Unconfirmed*: `$STSDEF`'s
  fields are the User's Guide's (STS$FAC_NO 11 bits beside
  STS$CUST_DEF), not VMS 7.3's (FAC_NO 12 bits, overlapping CUST_DEF).

- **2026-12-01:** Subtask 3 done. The parser reads an empty argument,
  before a comma or after one, as `ast.Omitted` (`X()` is still no
  arguments); sema's `arguments` makes it an `Argument` with `Omitted`
  set, allowed only for an OPTIONS(VARIABLE) entry (OMITTEDARG
  otherwise, naming the argument); anywhere else, a built-in's or a
  subscript, `expr` reports OMITTED. The IR puts `$0` in the list. The
  abbreviations: the 1983 manual's 19.2 gives BIN, DEC, and DIM (and
  ALLOCN and PTR, which govax had); CHAR, which IBM's PL/I has, isn't
  VAX-11 PL/I's. `builtinAliases` maps each to its built-in, whose name
  its messages use. Found while doing it: DIMENSION, HBOUND, and LBOUND
  weren't implemented at all (only named); `sema/bounds.go` now folds
  them for an array of constant bounds (BOUNDARRAY, BOUNDDIM), subtask 7
  to read a descriptor's. Tests: sema goldens `foreign` (omitted, OMITTEDARG,
  OMITTED) and `bounds`; codegen `foreign` (`PUSHL #0`); corpus
  `omitted.pli` (`SYS$ASCTIM(,TEXT,WHEN,)`, B.4.1's
  `SYS$TRNLOG(...,,,,)` answering SS$_NOTRAN, `SYS$SETIMR` with no AST,
  the bound built-ins of a `(-2:5, 3)` array). PLI-MANUAL.md's 5.4, 6.7, 7.9,
  and its differences.

- **2026-12-01:** Subtask 4 done. `internal/pli/sysdef/gen`, run by
  hand, reads VSI's two system services texts (each service's Format
  lines, several to a block for `$FAO`/`$FAOL`, continued lines joined,
  brackets nested or not, hyphenated names like `new-dir-addr`; the
  argument blocks up to the next Format, since an argument's own table
  may have a "Description" heading; a W service's blocks from its base,
  `$QIO`'s P2 to P6 from P1) and writes `services_generated.go`: 155
  services of govax's vector, each argument's name, usage, type, access,
  mechanism, optional, repeated, cut to govax's `$name_S` macro's count.
  `services.go` maps them by Tables B-1 and B-2 (`descriptorFor`) and
  writes each `SYS$name` module in the printed modules' form. Overrides:
  `$TRNLOG` as B.4.1 prints it; `$CRELOG`, `$DELLOG` (govax's macros'
  arguments) and `$CANWAK` (the VMS 5.0 manual), which VSI's text lacks;
  RMS's 28 services (the RMS manual's 8.1 and govax's `$OPEN` and the
  rest: control block ANY, ERR and SUC ENTRY VALUE; `$RENAME`'s new FAB;
  `$WAIT`'s RAB alone); `$SETIMR`'s and `$CANTIM`'s request ID FIXED
  BINARY(31) VALUE and `$CREMBX`'s protection mask BIT(32) ALIGNED VALUE,
  as UG 19-5 and 19-2 print them. The VMS 5.0 manual's other services
  aren't read: its scan's text is too noisy (`SVS$`, `SYS$BI NTI M`,
  brackets read as braces); the 88 left without a module are obsolete,
  internal, or Alpha's (`TestServiceCoverage` lists them). Departures
  from A.5, each from the manuals: **OPTIONS(VARIABLE) only where an
  argument may be omitted** (the printed `SYS$BINTIM`, `SYS$CLREF`,
  `SYS$WAITFR`, `SYS$DELMBX` lack it), so too few arguments to those is
  an error when compiling; **a printed module's descriptors are a
  prefix** of govax's, the arguments VMS added after (`$ASSIGN`'s and
  `$CREMBX`'s flags) following, since OPTIONS(VARIABLE) would otherwise
  pass a flags longword by the last, CHARACTER(*), descriptor; **only
  Table 19-3's includes** (`SYS$GETJPI` `$JPIDEF`, `SYS$CREPRC` `$PQLDEF`
  and `$PRVDEF`, `SYS$SETPRV` `$PRVDEF`, `$CRMPSC`/`$MGBLSC`/`$DGBLSC`
  `$SECDEF`, `SYS$SNDOPR` `$OPCDEF`), not A.5's govax additions: UG 19-6
  and 20-2 declare IO$ names GLOBALREF after `%INCLUDE SYS$QIO`, which a
  `$IODEF` there would turn into numbers; **a longword mask by
  reference is BIT(32) ALIGNED** (UG 14.3's `$READEF`). `$QIO`'s P1 to
  P6 ride on the AST parameter's ANY VALUE as UG 19-6 prints; `$FAO`'s
  P1 is ANY VALUE (UG 14.5.1). Found by the manuals' examples: **a VALUE
  descriptor of POINTER or OFFSET was VALUEDESC, and ANY VALUE refused a
  pointer** (A.8 thought both worked); UG 14.2's table gives both, and
  `$QIO`'s `ADDR(MESSAGE)` needs the second; fixed in sema
  (`valueType`, `valueArgument`). Tests: `services_test.go` (the table
  against the macros, a prefix, placeholder names like NULLARG and
  ARG12 alike; the printed modules and UG 14.3's `$READEF`; the whole
  `SYS$QIO` text; Table 19-3's includes; the manuals' calls through the
  modules; every service in the vector covered); every module still
  compiles alone and all together; sema and codegen goldens `foreign`.
  Corpus: `orion.pli` (B.4.1 as printed, before and after `$CRELOG`),
  `settimer.pli` (B.4.2 as printed, a one-second timer), `mailbox.pli`
  (UG 19-2, 19-3, 20-2), `argpass.pli` (UG chapter 14: `$READEF`,
  `$NUMTIM` by POINTER VALUE, Figure 14-7's built descriptor, `$FAO`,
  `$ASCTIM`). A.13's others: UG 19-9's TIMRE/TIMRB waits for subtask 9,
  19-6's CTRL/C AST for subtask 6; UG 15.1.2's two compilations are
  Phase 126's `modules/common`. PLI-MANUAL.md's 4.2 and 7.9.

- **2026-12-01:** Subtask 5 done. `gen` reads VSI's LIB$ text too and
  writes `routines_generated.go`: the 149 LIB$ routines of LIBRTL's
  table it documents (LIB$EMODH, LIB$POLYH, LIB$SYS_TRNLOG, LIB$TPARSE,
  and the LIB$VM_ C routines it doesn't), each with what it returns. The
  LIB$ text's own forms: a "Corresponding JSB Entry Point" or a note
  inside the Format block (a format now continues only on a line
  beginning with an argument, a bracket, or a comma), "Returned" for
  "Returns" or no heading at all (the return block is the first usage
  block before "Arguments"), a block missing its usage line or with
  blank values (the block reader takes the labels in order), a plural
  in the format and a singular in the block (`defaulted-fields`). The
  services' table didn't change. `routines.go` writes each module:
  RETURNS(FIXED BINARY(31)) for a condition value or longword,
  RETURNS(POINTER) for LIB$ESTABLISH's and LIB$REVERT's old handler,
  none for LIB$SIGNAL, LIB$STOP, LIB$MOVC3, LIB$MOVC5, LIB$INSV,
  LIB$CRC_TABLE. The mapping gained rows the LIB$ routines need (each
  applies to the services too, which none changed): a procedure by
  value is ENTRY VALUE (LIB$ESTABLISH's new handler); an address by
  value, or an argument named `...-address` by value, POINTER VALUE
  (LIB$EXTV's base address); an address by reference POINTER (LIB$GET_VM's
  base address); an array ANY; F_floating and D_floating by reference
  FLOAT BINARY(24) and (53) (LIB$WAIT's seconds), G and H ANY; a
  descriptor of anything but text ANY, for DESCRIPTOR(x); LIB$SYS_FAO's
  "unspecified" directive arguments ANY VALUE. Overrides where VSI's
  text is blank or garbled: seven LIB$ arguments read from their prose,
  LIB$EDIV's quotient and remainder (marked written by value),
  `$CLRCLUEVT`'s access mode and `$CREPRC`'s item list. Tests:
  `routines_test.go` (five modules' whole text, the calls a program
  makes); every module compiles alone and all together. Corpus
  `libcalls.pli` (LIB$GET_INPUT with `.in`, LIB$PUT_OUTPUT, LIB$SYS_FAO,
  LIB$CVT_DTB, LIB$EXTZV, LIB$GET_VM and LIB$FREE_VM, LIB$SIGNAL to an
  ON-unit, LIB$MATCH_COND). STR$, OTS$, MTH$ modules wait, as A.6 says.

- **2026-12-01:** Subtask 6 done. Tried first, everything A.10 names
  already worked through the new modules: AST routines from `$DCLAST`,
  `$SETIMR`, and a `$QIO` read (one taking `ADDR(COUNT)` as its AST
  parameter, so its by-reference parameter is COUNT), a signal at AST
  level taken by the main procedure's ON-unit (the handler search
  crosses the AST's frame), a LIB$ESTABLISH handler reading `$CHFDEF`'s
  CHFDEF1 and continuing or resignaling, and an exit handler whose
  block's routine longword comes from an ENTRY value through a based
  overlay, running before GOVAX$PLIRTL's own (its PUT is written). New:
  the **ESTABLISH warning** (`checkEstablish`, after every block's ON
  statements are counted): a call of LIB$ESTABLISH or LIB$REVERT in a
  block whose frame has a handler at 0(FP), which is a block with ON
  statements **or the main procedure** (PLIG$MAIN_HANDLER, PL/I's
  default handling, is always there; A.10 missed it). A block with only
  SIGNAL or REVERT has no handler of its own, so A.10's "ON, REVERT, or
  SIGNAL" became "ON, or the main procedure". *Unconfirmed* (UG 17-2 is
  missing). A GOTO out of an ON-unit run at AST level is the probe's
  question (subtask 8). Tests: sema golden `establish` (the main
  procedure, a block with ON, and neither); corpus `handlers.pli`.
  PLI-MANUAL.md's 9.9. (A mistake of mine worth noting: an F(1) format given 20
  prints 0, the field cut on the left as 17.3.1 says.)

- **2026-12-01:** Subtask 7, part 1: arrays with `*` bounds. sema: an
  Array's `Star` (bounds from a descriptor, no strides), given to a
  parameter or an ENTRY's descriptor of fixed-size scalar elements
  (`starArray`; arrays of structures, of unaligned bits, of `*`-length
  strings NOTIMPL); constant subscripts unchecked; an argument to one
  must be a whole connected array of as many dimensions and the
  element's type (TOPOLOGY), passed by a class A descriptor
  (`Argument.ArrayDesc`); a `*` array to a constant-bound parameter is
  TOPOLOGY; any other whole use (assignment, PUT, DESCRIPTOR) NOTIMPL
  (`aggregate` refuses one but where `aggregateStarOK` is asked for);
  DIMENSION, LBOUND, HBOUND of one a BuiltinCall (FnDimension, FnLbound,
  FnHbound). IR (`lowerstar.go`): the parameter's slot holds the first
  element's address (DSC$A_POINTER), so ANY by reference is FORTRAN's
  array; at entry the descriptor's address, A0, and each dimension's
  stride in elements, by rows, or by columns when DSC$V_FL_COLUMN is set
  (FORTRAN's `%DESCR`); an element is `@A0(FP)[index]`; the bounds are
  read from the descriptor (multipliers at 20, bounds after them); a
  caller's descriptor is a prototype (FL_COEFF and FL_BOUNDS, the
  multipliers and bounds) copied to the frame, its pointer and A0 (the
  address plus the virtual origin, computed, since it may be outside the
  array) set at the call; a `*` array passed on passes its own
  descriptor. Codegen writes the class A prototype. Found: a structure
  parameter with `*` bounds was laid out as if they were constants,
  silently; now NOTIMPL with the `*` extents. Tests: sema golden
  `stararrays` (passing, TOPOLOGY, NOTIMPL), `args` and `complete` lose
  their NOTIMPL; codegen golden `stararrays`; module program
  `modules/starargs` (PL/I to PL/I with bounds -2:3, the User's Guide's
  FTNARRAY as printed to FORTRAN's SUM, MACRO reading PL/I's descriptor,
  FORTRAN's `%DESCR` of `IA(2:3,4)` to SHOWPL by columns, MACRO's
  hand-built descriptor to SQUARES), both link orders. PLI-MANUAL.md's 7.6.
  (Mine: calling MACCALL, whose SQUARES PUTs, inside a PUT's list is
  recursive I/O, which govax rightly reports.)

- **2026-12-01:** Subtask 7, part 2: CHARACTER(*) VARYING parameters.
  `Type.Star` already meant "a run-time length, no length word" (a
  CHARACTER(*) parameter's type is Varying and Star), so a CHARACTER(*)
  VARYING parameter has a type of its own, `MaxStar` (VARYING, its
  length word present, its maximum its argument's): its slot holds the
  string's address and the class VS descriptor's DSC$W_MAXSTRLEN, as a
  CHARACTER(*)'s holds address and length. Every VARYING path that reads
  the current length works unchanged; those that need the maximum use
  `maxLength` (the type's, or the slot's): assignment (`storeText` cuts
  to it), the class VS descriptors made for DESCRIPTOR, READ INTO,
  KEYTO, and PUT STRING (`vsDescriptor`), SIZE (2 and the maximum). An
  argument: a VARYING variable of any maximum by reference (a class VS
  descriptor of it, its own maximum); any other character value a
  VARYING dummy on the stack, its maximum its length (`varyingDummy`).
  An array of CHARACTER(*) VARYING is NOTIMPL. Tests: sema golden
  `starvarying`, `args` loses its NOTIMPL; codegen golden `starvarying`;
  corpus `starvary.pli`. PLI-MANUAL.md's 7.6.

- **2026-12-01:** Subtask 7, part 3: BIT(*) parameters, which finishes
  the subtask. The type is a bit string of run-time length as
  CHARACTER(*)'s is (`starBits`: Varying and Star); the slot holds the
  class UBS descriptor's address, length in bits, and DSC$L_POS
  (twelve bytes), and the parameter's place has that position as its
  Bit (`varMem`), so a bit string anywhere in a byte can be passed by
  reference: a byte-aligned variable, a structure's member starting
  inside a byte, a packed array's element (Phase 125's A.7 named class
  UBS; the descriptor's position makes reference work where PL/I's own
  BIT(n) parameters need a byte). Its length is the slot's
  (`bitVariable`, for reading and assigning); every operation on it goes
  the long way, through GOVAX$PLIRTL's UBS routines (its Length is the
  most a bit string can be, so an operation's temporary takes 4 KB of the
  frame: correct, if roomy). Any other bit value is a dummy copy
  (`bitDummy`); SIZE is its bytes. An array of BIT(*) is NOTIMPL.
  Tests: sema golden `starbits`, `args` loses its last NOTIMPL; codegen
  golden `starbits`; corpus `starbits.pli`; `modules/starargs` gains
  MACRO reading the UBS and VS descriptors PL/I makes for BIT(*) and
  CHARACTER(*) VARYING arguments and calling a PL/I BIT(*) function
  with a UBS descriptor of four bits from a byte's bit 4. (Mine: a
  format's X(1) after the last data item doesn't run, as PLI-MANUAL.md's 10.6
  says.) PLI-MANUAL.md's 7.6; Phase 125's follow-up marked.

- **2026-12-01:** Subtask 8, the probe, written and rehearsed on govax
  (`testdata/pli130`: `pli130.mar`, `pli130.com`, `exchange.cmd`,
  `copyout.cmd`, README; the exchange volume built, gitignored). Test 1:
  a handler in MAIN's frame, an AST that signals with LIB$SIGNAL and
  goes on; test 2: a handler in DRIVER's frame unwinding out of an AST to
  RESUME in MAIN, then a third AST declared. govax's answers: the
  handler is called across the AST (depth 2), the AST goes on after
  SS$_CONTINUE, the unwind reaches RESUME, and **after the unwind the AST
  stays active, so the third AST is never delivered**, even after
  `$SETAST(1)`. For PL/I that means a GOTO out of an ON-unit run at AST
  level leaves ASTs blocked for the rest of the image on govax: the VAX
  run says whether VMS does the same (it may: nothing returns through
  the AST's exit), and if not, the unwind is to clear the AST's active
  state. Found by the rehearsal, in the probe: `$UNWIND` given the
  mechanism array's depth unwinds to the establisher, not its caller
  (VSI's text: a depth counts from the signaler; none given is the
  establisher's caller), so the probe gives none. `TestPLI130Probe`
  runs it on govax: until `vax/pli130-vax.txt` exists, held to the
  manual-settled lines' prefixes (the depths and the third AST left
  open); after, line for line.

- **2026-12-01:** Subtask 9 done: `modules/vmsinfo`, every service and
  routine declared by govax's modules: SYS$GETJPIW's item list (JPI$_PID
  and JPI$_USERNAME) held to LIB$GETJPI's answers; process logical names
  made by SYS$CRELNM's item list and by LIB$SET_LOGICAL, read back by
  SYS$TRNLNM's, deleted by LIB$DELETE_LOGICAL and SYS$DELLNM (then
  SS$_NOLOGNAM); a SYS$SETIMR AST routine waking the program from
  SYS$HIBER with SYS$WAKE; LIB$SYS_FAO; FSTATS and FCOUNT, FORTRAN, from
  an object library; around it the User's Guide's 19-9 TIMRB and TIMRE
  (`timer.pli`, a procedure of two ENTRY points with SYS$GETJPI's STATIC
  item list of `$JPIDEF` codes), writing what holds of the numbers on
  every run rather than the numbers. The harness gained `library.txt`
  (object libraries made by LIBRARY/CREATE before the links). Found:
  **FOR$SECNDS**, which UG 19-9 calls and A.1 thought FTNRTL had, isn't
  there: govax's FTNRTL names its entries FTN$ (FTN$SECNDS), never VMS
  FORRTL's FOR$; the program calls FTN$SECNDS, and whether FTNRTL should
  also answer to FOR$ names a PL/I (or MACRO) program may call is left
  for the author. Nothing else was missing. (Mine: of 3.5, 1.25, 8,
  2.75, 6.5, 2, two are above the mean of 4, not three.)

- **2026-12-01:** Subtask 10, the close-out: PLI-MANUAL.md's chapter 12
  (the modules, services, LIB$ routines, procedures VMS calls, FORTRAN
  and MACRO; its LIBRARY/EXTRACT example run on govax against a fresh
  system volume), PLI-INTERNALS.md's section 14, HELP PLI's VMS topic
  (the help library regenerated), and DEVIATIONS.md's entry for an
  unwound AST staying active, open until the probe has run.

## Where things stand

The phase is done but for the probe's run on the VAX
(`testdata/pli130/README.md`'s steps), which settles DEVIATIONS.md's
entry on an AST unwound by a handler; `TestPLI130Probe` then holds
govax to VMS's lines. Left, the follow-up list:

- **The probe's VAX run**, and if VMS delivers an AST after an unwind out
  of one, the unwind's clearing the AST's active state. *(Resolved in
  Phase 135, subtask 13: VMS delivers it, and govax's unwind now ends the
  AST.)*
- **FOR$ names in FTNRTL?** The User's Guide's 19-9 calls VMS FORRTL's
  `FOR$SECNDS`; govax's FTNRTL has `FTN$SECNDS` only (its naming rule).
  Whether FTNRTL should also answer to the FOR$ names a PL/I or MACRO
  program may call is the author's to decide. *(Resolved in Phase 135:
  no aliases; PLI-MANUAL.md's 12.5 gives the FTN$ names, subtask 16.)*
- **`*` extents still NOTIMPL**: arrays with `*` bounds of structures,
  of unaligned bit strings, and of `*`-length strings; arrays of
  CHARACTER(*) VARYING or BIT(*); structures with `*` extents or bounds;
  a `*` array assigned or written whole, or given to DESCRIPTOR; AUTOMATIC
  arrays of computed bounds (Phase 125's list). *(Resolved in Phase 135,
  subtasks 4 to 6, but for arrays of unaligned bit strings, `*` members of
  BIT(*) or CHARACTER(*) VARYING, and arrays of CHARACTER(*) VARYING or
  BIT(*): PLI-INTERNALS.md's 19.13.)*
- **A BIT(*) value's operation temporaries** take 4 KB of the frame, the
  most a bit string can be; a run-time-sized room would do.
- **STR$, OTS$, and MTH$ modules** (A.6), and the services only the VMS
  5.0 manual documents (its scanned text is too noisy to generate from).
- *Unconfirmed*: `$STSDEF`'s fields are the User's Guide's; the
  ESTABLISH warning's rule (the User's Guide's page 17-2 is missing);
  `$CRELOG`, `$DELLOG`, and `$CANTIM`'s descriptors are govax's.

# Part A — the survey (2026-12-01)

What a PL/I program needs to use VMS, from the 1983 manual
(*Programming in VAX-11 PL/I*: Appendix B, 13.2.2; cited by section) and
the 1980 *VAX-11 PL/I User's Guide* (UG: chapters 14 to 17, 18.1.3, 19,
20), with the *VSI OpenVMS System Services Reference* and *RTL Library
(LIB$)* texts for the services' and routines' arguments, and the VMS 5.0
*System Services Reference Manual* for the services VSI no longer
documents. Where the 1983 manual and the UG differ, the 1983 manual wins
(PHASE-119). The UG's scan lacks most even-numbered pages here (the log
lists them); what they held is inferred and marked. VMS's PLISYSDEF.TLB
is neither on the local disk nor copied: every module here is govax's
text, written from what the manuals say the modules contain.

## A.1 Where govax stands

What Phases 125 to 129 built that this phase stands on:

- **Calls to non-PL/I procedures** (Phase 125's A.10, the corpus's
  `modules/mixed`): VALUE and ANY VALUE with UG 14.2's dummies, ANY by
  reference with 14.3.3.2's, `CHARACTER(*)` by class S descriptor, the
  DESCRIPTOR built-in, OPTIONS(VARIABLE) with fewer arguments than
  descriptors (the list's count is what's written, so a service checks
  it, `corevms/argcount.go`, and answers SS$_INSFARG as VMS does), ENTRY
  VALUE for a callback (an external procedure, or an internal one making
  no up-level reference; otherwise NOLINK). FORTRAN functions and
  subroutines called both ways.
- **Global symbols** (Phase 126, `modules/common`): GLOBALDEF (with a
  psect), GLOBALREF, VALUE, READONLY; a GLOBALREF VALUE constant becomes
  an `.EXTRN` only if used. LINK resolves any of VMS's constants
  (`SS$_`, `RMS$_`, `IO$_`, `JPI$_`, ..., some 7,400 names) from
  STARLET.OLB's definition modules (`vmsdef.LibrarySymbols`), and govax's own
  (`GovaxSymbols`), so `DECLARE IO$_READVBLK GLOBALREF FIXED BINARY(31)
  VALUE` links today. EXTERNAL data shared with FORTRAN COMMON and MACRO
  psects (UG 18.1.3) is tested. GLOBALREF FILE compiles.
- **Conditions** (Phase 127): a block with ON statements puts
  PLIG$HANDLER at its `0(FP)`; VAXCONDITION(value), ONCODE, ONARGSLIST,
  the main procedure's default handling; GOVAX$PLIRTL declares exit
  handlers of its own (FINISH, and closing files: `plirtl_condition.mar`,
  `plirtl_file.mar`).
- **`%INCLUDE module;`** (Phase 129, `dclcmd/includelib.go`): `/LIBRARY`,
  `PLI$LIBRARY`, `SYS$LIBRARY:PLISYSDEF.TLB`, then
  `internal/pli/sysdef`'s embedded modules, of which there is one,
  `PLI_FILE_DISPLAY`.
- **`%REPLACE`** (Phase 122) of a name by a signed number, a string, or
  a bit string; the same name replaced again by the same value is
  accepted, which modules that include a common module need (A.5).
- **LIBRTL** has nearly every LIB$ routine a program reaches for
  (`GET_INPUT`, `PUT_OUTPUT`, `GETJPI`, `GETSYI`, `GETDVI`, `WAIT`,
  `DATE_TIME`, `SPAWN`, the symbol and logical name routines,
  `FIND_FILE`, `SYS_FAO`, `ESTABLISH`, `SIGNAL`, the timers, ...); of
  those tried only `LIB$FIND_IMAGE_SYMBOL` and `LIB$CVT_TIME` are
  missing. FTNRTL has `FOR$SECNDS` (UG 19-9 calls it).

**Gaps found by compiling the manuals' examples:**

- **Omitted arguments.** `SYS$TRNLOG(CYGDES,NAMELEN,NAMEDES,,,,)`
  (B.4.1), `SYS$GETJPI(,,,JPI_LIST,,,)` (UG 19-9), and
  `SYS$ASCTIM(,TIME_STRING,,)` (UG 14.5.2) fail to parse: "an expression
  is expected here, not ,". Phase 125 read the manual as lacking them
  (its A.10); B.2.3 and UG 14.5.2 have them.
- **`*` extents.** UG 14.3.3's `FTNARRAY: PROCEDURE(X); DECLARE X(*)
  FLOAT;` is NOTIMPL ("an array parameter with * bounds"), as are
  `CHARACTER(*) VARYING` and `BIT(*)` parameters (Phase 125's follow-up
  list); no later phase plans them, and this phase's goal names arrays
  by descriptor both ways.
- **`DIM`**, the abbreviation of DIMENSION the same example uses, is
  unknown (Phase 126's follow-up: the built-ins' abbreviations).

## A.2 What the manuals say the modules are (B.1, B.2.4, UG 16.1, 19.1, 19.3)

- **A module per service, named `SYS$name`** (B.1, UG 19.1): "The text
  module names have the form SYS$name"; `%INCLUDE SYS$TRNLOG;` declares
  the service "as an external entry constant ... including the
  appropriate parameter descriptor", every service "external entries
  that return FIXED BINARY(31)" (B.1), declared "with OPTIONS
  (VARIABLE)" (B.2.3). This answers the open question. B.4 and UG 19.4
  print the text of eleven such modules (A.13): a lowercase DECLARE, one
  descriptor per line with a comment naming the argument.
- **A service's module includes the definition modules its arguments
  need** (UG 19.3): SYS$CREPRC includes `$PQLDEF` and `$PRVDEF`; Table
  19-3 lists `$ACCDEF`, `$JBCMSGDEF`, `$JPIDEF`, `$OPCDEF`, `$PQLDEF`,
  `$PRVDEF`, `$PSLDEF`, `$SECDEF`, `$SMRDEF` with the services that
  include them (SYS$GETJPI includes `$JPIDEF`; SYS$SETPRV `$PRVDEF`;
  SYS$CRMPSC, SYS$MGBLSC, SYS$DGBLSC `$SECDEF`; ...). The table's second
  page (19-4) is missing, so its list may be longer.
- **Definition modules are `%REPLACE`s** (UG 19.3): "For symbolic names
  that are not defined as VAX/VMS global symbols, VAX-11 PL/I provides
  text modules ... All symbolic definitions in these modules are defined
  using %REPLACE statements. Thus, they are treated as constant
  identifiers rather than as variable references. The names of the text
  modules, and the names and values of the symbols defined in each, are
  the same as the MACRO definitions in the system macro library,
  STARLET.MLB." UG 19-9 uses one: `CODE FIXED BIN(15) INIT(JPI$_BUFIO)`
  in a STATIC structure, after `%include $JPIDEF;`.
- **Status values are global symbols the program declares** (B.2.4, B.3,
  UG 15.3, 16.3): `DECLARE SS$_WASSET GLOBALREF FIXED BINARY(31) VALUE;`
  in every example; B.2.4 declares `IO$_READVBLK` and `IO$M_TIMED` the
  same way.
- **`$STSDEF`** (UG 16.1 prints it whole; B.3): `STS$VALUE FIXED
  BINARY(31)` and the structure `STS$FIELDS BASED(ADDR(STS$VALUE))`:
  `STS$SEVERITY` (`STS$SUCCESS BIT(1)`, `STS$REST BIT(2)`), `STS$MSG`
  (`STS$MSG_NO BIT(12)`, `STS$FAC_SP BIT(1)`), `STS$FAC` (`STS$FAC_NO
  BIT(11)`, `STS$CUST_DEF BIT(1)`), `STS$CONTROL` (`STS$INHIB_MSG
  BIT(1)`, `STS$RESERVED BIT(3)`), `STS$FILLER CHARACTER(0)`. A program
  writes `STS$VALUE = SYS$SETEF(4); IF ^STS$SUCCESS THEN ...`. Compiled
  by govax as printed (tried).
- **The library** (B.2): `LIBRARY/EXTRACT=SYS$TRNLOG/OUTPUT=...
  SYS$LIBRARY:PLISYSDEF/TEXT` shows a module, so the modules are a text
  library a user can read.

## A.3 The constant modules

**Recommendation: every constant module is `%REPLACE`s, generated from
`vmsdef`, `$SSDEF` and `$RMSDEF` among them.** UG 19.3 says so of the
modules it names, and says their names and contents are STARLET.MLB's,
which has `$SSDEF` and `$RMSDEF`. Two things decide it beyond the text:

- **STATIC INITIAL takes only constants** (1983 11.1.5: "If the
  initialized variable is STATIC, only constants and references to the
  NULL built-in function are allowed"), so UG 19-9's `INIT(JPI$_BUFIO)`
  works only if `JPI$_BUFIO` is a `%REPLACE`d constant, not a GLOBALREF
  VALUE variable.
- **One form for every module** means a program never wonders which
  kind a name is.

The cost: a program that includes `$SSDEF` must not also declare one of
its names GLOBALREF, since the declaration's name would be replaced by a
number (`DECLARE 1 GLOBALREF ...`, a syntax error). The manuals'
examples never include `$SSDEF`: they declare the few names they test,
which keeps working. PLI-MANUAL.md says to do one or the other.

**The values** are written as signed decimal numbers (a mask with bit 31
set as a negative number, so it converts to FIXED BINARY(31) unchanged).
A `%REPLACE`d integer is FIXED DECIMAL(p,0); assigned, compared, or
passed to a FIXED BINARY(31) VALUE or ANY VALUE parameter it converts
(UG 14.2's dummies), so `IO$_SETMODE+IO$M_CTRLCAST` (UG 19-6) works.

**The families** are FORTRAN's (`internal/fortran/sysdef`'s `families`:
49 modules, a name in the module of its longest matching prefix, so no
name is in two): `$SSDEF`, `$RMSDEF`, `$IODEF`, `$JPIDEF`, `$DVIDEF`,
`$SYIDEF`, `$LNMDEF`, `$PSLDEF`, `$DSCDEF`, `$PRVDEF`, `$PQLDEF`,
`$SECDEF`, `$ACCDEF`, `$JBCMSGDEF`, `$OPCDEF`, `$FABDEF`, `$RABDEF`,
`$NAMDEF`, `$XABDEF`, `$LIBDEF`, `$STRDEF`, `$OTSDEF`, `$MTHDEF`, and the
rest, `govaxdefs.go`'s names included. **The table moves to one place
both compilers read** (recommended: `vmsdef`, as `DefinitionModules`,
with the value gathering FORTRAN's `allValues` does), so a family added
reaches both. Plus PL/I's own:

- **`$PLIDEF`**: the `PLI$_` values (`vmsdef/plimessages.go`, Phase
  127's probe), as `%REPLACE`s like the rest.
- **`$SMRDEF`** (Table 19-3) has no family in `vmsdef`; left out until a
  program needs it (it is the print symbiont's, which govax doesn't
  have).

**FORTRAN's special modules don't carry over**: `$SYSSRVNAM` is the
service modules' job (A.5), `$FORIOSDEF` is FORTRAN's.

## A.4 The structure modules

Written by hand, embedded as `PLI_FILE_DISPLAY` is:

- **`$STSDEF`**: as UG 16.1 prints it (A.2), in govax's own text and
  comments.
- **`$CHFDEF`**: the handler's arguments as PL/I structures (FORTRAN's
  `$CHFDEF` has the same three, from the calling standard): the signal
  array (`CHF$L_SIG_ARGS`, `CHF$L_SIG_NAME`, `CHF$L_SIG_ARG1`), the
  mechanism array (`CHF$L_MCH_ARGS`, `_FRAME`, `_DEPTH`, `_SAVR0`,
  `_SAVR1`), and the argument list (`CHF$L_SIGARGLST`, `CHF$L_MCHARGLST`),
  each BASED so a handler declares its parameters with them (A.10), with
  the `CHF$` constants as `%REPLACE`s. *Unconfirmed*: the names of the
  structures, which no PL/I manual prints.
- **`PLI_FILE_DISPLAY`**: as Phase 129 made it.

## A.5 The service modules (B.1, B.2, Tables B-1 and B-2, UG 19)

**Which services:** each service in govax's P1 vector (`vmsdef`'s 312
entries, less the data cells, the spare and second-half entries
`$SYSSRVNAM` already leaves out) that a manual documents: about 300.

**Where each service's arguments come from:** a table, generated and
committed, not typed by hand:

- **The VSI text** (`VSI-system-services-1.txt`, `-2.txt`, usable as
  DIGITAL's manuals are) gives each service's format line (`SYS$ASSIGN
  devnam ,chan ,[acmode] ,[mbxnam] ,[flags]`) and, for each argument,
  its OpenVMS usage, type, access, and mechanism, in a fixed layout a
  generator reads (about 300 services). A generator in
  `internal/pli/sysdef/gen`, run by hand as `vmsdef/gen` is, reads the
  local text and writes `services_generated.go`: name, arguments
  (name, usage, type, access, mechanism, optional), nothing of the
  manual's prose.
- **govax's `starlet.mar`** (written from the manuals and real MACRO's
  output) has a `$name_S` macro for about 110 services, with each
  argument's name and order. A test holds the table to them: same names, same
  order, same count. VSI's later arguments that VMS 7.3 lacks (where a
  macro has fewer) are cut to the macro's.
- **The VMS 5.0 *System Services Reference Manual*** for what VSI
  dropped: `$TRNLOG`, `$CRELOG`, `$DELLOG` (B.4.1 uses `$TRNLOG`),
  typed as overrides with a source note.
- **Overrides** where the manuals print a module (A.13): the printed
  descriptors win, and are the generator's golden test.

**The mapping** (Tables B-1 and B-2, with B.2.1's rules; *govax* where
VSI's usage needs a row the tables don't have):

| VSI mechanism, type, access | Descriptor |
|---|---|
| by value: longword, word, byte (efn, chan, acmode, func, flags, ...) | `FIXED BINARY(31) VALUE` |
| by value: `mask_longword` | `BIT(32) ALIGNED VALUE` |
| by value: `user_arg` (an AST parameter) | `ANY VALUE` |
| by reference: `procedure` (astadr, a handler) | `ENTRY VALUE` |
| by descriptor: a character string, in or out | `CHARACTER(*)` |
| by reference, written: word (a length, a channel) | `FIXED BINARY(15)` |
| by reference, written: byte (an access mode, a table number) | `FIXED BINARY(7)` |
| by reference: longword (a PID, a count) | `FIXED BINARY(31)` |
| by reference: quadword time, `mask_quadword` | `BIT(64) ALIGNED` |
| by reference: two-longword array (inadr, retadr) | `(2) FIXED BINARY(31)` |
| by reference: anything else (IOSB, item list, buffer, desblk) | `ANY` |

Every module: `DECLARE SYS$name EXTERNAL ENTRY (...) OPTIONS(VARIABLE)
RETURNS(FIXED BINARY(31));`, a comment per descriptor naming the
argument as the format line does, and the `%INCLUDE`s of A.2's Table
19-3 (and, *govax*, the module of each family an argument's codes come
from: SYS$QIO `$IODEF`, SYS$GETDVI `$DVIDEF`, SYS$GETSYI `$SYIDEF`,
SYS$TRNLNM and SYS$CRELNM `$LNMDEF`). A service with no arguments
(`$HIBER`) is `ENTRY RETURNS(FIXED BINARY(31))`.

**$QIO and $QIOW** follow the manuals' text (UG 19-6, 20-2): six
descriptors, the last `ANY VALUE`, which OPTIONS(VARIABLE) uses for P1
to P6 (UG 14.5.1), so `ADDR(MESSAGE), LENGTH(MESSAGE)` pass as values.
**$FAO** as UG 14.5.1: `CHARACTER(*), FIXED BINARY(15), CHARACTER(*),
ANY VALUE`. Any other service with trailing P1-style arguments is cut
the same way (*govax*).

## A.6 The RTL routine modules (govax's)

The manuals say nothing of modules for RTL routines; PHASE-119's
Decision 18 adds them, as FORTRAN's FORSYSDEF does not. **Recommended:
one module per LIB$ routine LIBRTL provides that the VSI LIB$ text
documents** (the same format, arguments, and a `Returns` block), made by
the same generator and mapping, with:

- **RETURNS** from the `Returns` block: `cond_value` and longwords
  `FIXED BINARY(31)`; none (LIB$SIGNAL, LIB$STOP) no RETURNS, so the
  routine is CALLed; a procedure value (LIB$ESTABLISH's old handler)
  `POINTER` (*govax*: an ENTRY value is two longwords in govax, so
  RETURNS(ENTRY) can't hold R0 alone).
- **by reference, read**: LIB$'s inputs are mostly by reference, so
  `FIXED BINARY(31)` without VALUE, and a constant argument becomes a
  dummy (UG 14.3).
- **Optional arguments**: OPTIONS(VARIABLE), as services; LIB$ treats a
  zero address as an omitted argument.

STR$, OTS$, and MTH$ modules wait for a program that wants them (their
manuals here are PDFs, not texts, and a PL/I program has built-ins for
most of what they do).

## A.7 The library file

- **`SYS$LIBRARY:PLIGSYSDEF.TLB`** on the system volume, made at volume
  build from the modules as FORSYSDEF.TLB is (`internal/sysvol`,
  `files.go`), so `LIBRARY/LIST` and `LIBRARY/EXTRACT` show them (B.2's
  example). Not PLISYSDEF.TLB, so a copy of VMS's put in SYS$LIBRARY is
  never overwritten; the search's third place stays `PLISYSDEF.TLB`, and
  the fourth, the built-in modules, says `PLIGSYSDEF.TLB (built into
  govax)` in a listing's file line (`includelib.go`'s `builtinSpec`).
- **`mkpligsysdef`**, as `mkforsysdef`: writes the library to a host
  file.
- **Generated on first use**, as FORTRAN's (`sync.OnceValue`): most
  compilations include nothing.

## A.8 Calling services and routines (B.2, B.3, UG 14, 16)

- **Omitted arguments** (B.2.3, UG 14.5.2): an argument left empty
  between commas, or before the closing parenthesis after a comma
  (`(A,,B)`, `(A,,)`, `(,,,L,,,)`), puts a zero longword in the list,
  whatever its descriptor. **Recommended rule**: allowed only in a call
  to an entry declared OPTIONS(VARIABLE) (UG 14.5.2: "there can be no
  optional parameters to a PL/I procedure"; B.2.3: the services "are all
  declared with OPTIONS (VARIABLE) to allow this"); elsewhere an error,
  govax's OMITTEDARG. The parser makes an `ast.Omitted` node; sema
  checks the rule; the IR puts `$0` in the list.
- **Too few arguments**: the list holds what's written, so a service
  answers SS$_INSFARG (B.2.3's "returns the value associated with the
  status code SS$_INSFARGS"); already so.
- **Status tests**: `$STSDEF` (A.4); a main procedure's RETURN of a
  status shows DCL's message (Phase 125).
- **Pointers for by-reference arguments** (UG 14.3.4): `POINTER VALUE`
  descriptors and `ADDR(...)`, already supported.
- **A structure as a descriptor** (UG 14.4.1's Figure 14-7): a
  `(FIXED BINARY(31), POINTER)` structure passed by reference, already
  supported.

## A.9 Global symbols (UG 15)

Nothing new to build (A.1). One disagreement to settle: UG 15.2.2
initializes a STATIC variable with a GLOBALDEF VALUE one in the same
DECLARE (`ABC FIXED STATIC INIT(TEMP)`); govax refuses it (INITLOCAL),
by the 1983 manual's 11.1.5 ("only constants" for STATIC, and no
variable "declared in the same block"). **Recommended: keep the 1983
rule** (PHASE-119: the later manual wins), noting the example in PLI-MANUAL.md's
differences.

## A.10 Handlers, ASTs, exit handlers, callbacks (UG 17, 19.4)

- **AST routines** (B.4.2.2, UG 19-5, 19-6, 19-9): a PL/I procedure
  passed by ENTRY VALUE as `astadr`. VMS calls it with five arguments,
  the first the AST parameter by value; a PL/I parameter is by
  reference, so a program passes `ADDR(X)` as the parameter and the
  procedure's first parameter is then `X` (UG 19-6's `ADDR(C_INTERRUPT)`
  does this). Nothing new in the compiler; tests: `$SETIMR` with an AST,
  `$DCLAST`, `$QIO` with an AST, a CTRL/C AST (`IO$M_CTRLCAST`,
  `corevms/ctrlast.go`) if the console test can type CTRL/C.
- **A signal from an AST routine** (UG 19-6 to 19-8: the AST signals
  VAXCONDITION(C_INTERRUPT), and the main procedure's ON-unit takes it):
  VMS's handler search goes from the AST routine's frame through the
  frames it interrupted, so an ON-unit of the interrupted program runs,
  at AST level. govax's search in `corevms/condition.go` follows saved
  FPs; whether it crosses `NextAST`'s frame as VMS's crosses its AST
  dispatcher's is the probe's question (A.12), and a GOTO out of such an
  ON-unit (an unwind out of an AST) the second.
- **Condition handlers by LIB$ESTABLISH** (UG 17.1): a PL/I function
  `H: PROCEDURE(SIGARGS, MECHARGS) RETURNS(FIXED BINARY(31))`, its
  parameters declared with `$CHFDEF`'s structures, returning
  `SS$_RESIGNAL` or `SS$_CONTINUE`; `$UNWIND` callable. **A block that
  has ON-units and also calls LIB$ESTABLISH** loses one or the other,
  since both use the frame's `0(FP)` (a block's entry stores
  PLIG$HANDLER there; LIB$ESTABLISH replaces it). UG 17.1's rule is on
  the missing page 17-2. **Recommended**: a warning, govax's ESTABLISH
  ("LIB$ESTABLISH in a block with ON statements replaces its ON-units'
  handler"), when one block both executes ON, REVERT, or SIGNAL and calls
  LIB$ESTABLISH or LIB$REVERT, and PLI-MANUAL.md's advice to establish a
  handler in a block of its own. *Unconfirmed.*
- **Exit handlers** (`$DCLEXH`): the exit handler block holds the
  routine's address in a longword, and a PL/I ENTRY value is two
  longwords (address, frame), so an ENTRY member can't be that
  longword. **Recommended**: PLI-MANUAL.md documents that an ENTRY value's
  first longword is the routine's address, and the corpus program fills
  the block's POINTER member from an ENTRY variable through a BASED
  overlay (`1 E BASED(ADDR(EV)), 2 ADDRESS POINTER, 2 FRAME POINTER`).
  No new built-in. The handler runs among GOVAX$PLIRTL's own (FINISH,
  closing files) in VMS's last-declared-first order; a test shows a PUT
  in a user's handler declared after the first PUT appearing.
- **Callbacks** from FORTRAN and MACRO: done (Phase 125).
- **Reentrancy**: an AST routine that does stream I/O on a file the
  interrupted code is in the middle of is as unpredictable as on VMS;
  PLI-MANUAL.md says so, nothing guards it.

## A.11 Interoperation (UG 14.3.3, 14.4, 18.1.3)

What's done (A.1) covers PL/I calling FORTRAN and MACRO, being called
back, and EXTERNAL data. What's missing is **parameters with `*`
extents**, which the goal's "array arguments by descriptor both ways"
needs and no other phase plans:

- **`(*)` bounds**: an array parameter receives a class A descriptor
  (the calling standard's array descriptor: DSC$K_CLASS_A, with the
  multipliers and bounds blocks); `DIM`, `HBOUND`, `LBOUND` read it;
  subscripts use its multipliers. A PL/I caller makes one for any array
  argument to such a parameter; FORTRAN passes one with `%DESCR`, MACRO
  by hand.
- **`CHARACTER(*) VARYING`**: a class VS descriptor; **`BIT(*)`**: a
  class SB (unaligned) or S descriptor of bits, as Phase 125's A.7
  proposed.
- **Structures with `*` extents** and AUTOMATIC arrays of computed
  bounds stay on Phase 125's list (no example needs them).

UG 14.3.3's FTNARRAY (a PL/I `X(*)` passed to FORTRAN's SUM by ANY with
`DIM(X,1)`) is the subtask's first test.

## A.12 The VMS probe

There is no VAX-11 PL/I to run, and the services' arguments are in the
manuals, so the probe is about VMS's condition handling around ASTs,
which A.10's AST examples depend on. A MACRO program on the simh VAX
(`testdata/pli130`):

1. A handler established by the main routine; `$DCLAST` of a routine
   that signals a condition with LIB$SIGNAL: is the main routine's
   handler called, what are the mechanism array's depth and frame, and
   does the AST routine continue when the handler returns SS$_CONTINUE?
2. The same handler `$UNWIND`ing to the main routine's caller-side frame
   (as a PL/I GOTO out of an ON-unit would): does the program go on, and
   is a second `$DCLAST` delivered afterwards (or are ASTs left blocked,
   the AST still active)?

govax's behavior is then held to it (`TestPLI130Oracle`, or an existing
condition oracle extended).

## A.13 The examples to hold it to

Each is a corpus program (the system service ones with output that
doesn't depend on the time or the process):

- **B.4.1 ORION / UG 19-1**: SYS$TRNLOG of an undefined name, then a
  defined one (the corpus defines CYGNUS). Its module's text is A.5's
  golden test.
- **B.4.2.1 GETBINTIM / UG 19-4**: SYS$BINTIM, the result BIT(64)
  ALIGNED returned.
- **B.4.2.2 SET_TIMER / UG 19-5**: SYS$CLREF, SYS$SETIMR with an omitted
  AST, SYS$WAITFR; "Timer up!".
- **UG 19-2, 19-3**: SYS$CREMBX and SYS$DELMBX, with omitted arguments.
- **UG 19-9 TIMRE/TIMRB**: SYS$GETJPI with an item list in a STATIC
  structure initialized from `$JPIDEF`, FOR$SECNDS from FTNRTL; output
  checked for its form, not its numbers.
- **UG 20-2**: an asynchronous mailbox read with SYS$QIO and `IO_STATUS`.
- **UG 16.3 and B.3**: SYS$SETEF and SS$_WASSET.
- **UG 14.3, 14.3.4, 14.4.1, 14.4.3, 14.5.1, 14.5.2**: SYS$READEF by
  reference and by `POINTER VALUE`, SYS$SETPRN by descriptor and by a
  descriptor structure, the DESCRIPTOR built-in, SYS$FAO with extra
  arguments, SYS$ASCTIM with omitted ones.
- **UG 15.1.2**: ABC and XYZ sharing UNIQUE_VALUE by GLOBALDEF and
  GLOBALREF (two compilations).
- **UG 19-6 to 19-8**: the CTRL/C AST signaling VAXCONDITION, if the
  console's tests can send CTRL/C to a running image; otherwise a
  `$DCLAST` stands in for the keystroke.

**What the manuals' examples get wrong**, to follow the rest of the
manual instead: UG 15.2.2's STATIC INITIAL from a VALUE variable (A.9);
UG 19-2's `MAX_LENGTH` passed where `MAILLENGTH` is declared (as the
scan reads), and
`PROT_MASK BIT(16)` given to a `BIT(32) ALIGNED VALUE` descriptor
(converted on the right, as PL/I's bit conversions do: the corpus
program says what mask results).

## A.14 New pieces

- **Parser**: `ast.Omitted` for an empty argument.
- **sema**: OMITTEDARG; the ESTABLISH warning; `*` extents for arrays,
  VARYING strings, and bit strings; the built-ins' abbreviations the
  examples use.
- **IR/codegen**: a zero longword for an omitted argument; class A, VS,
  and SB descriptors for `*` parameters, and reading them.
- **`vmsdef`**: `DefinitionModules`, the family table and its values,
  FORTRAN's sysdef reading it (its goldens unchanged, Decision 22).
- **`internal/pli/sysdef`**: the constant modules (generated), the
  structure modules (embedded), the service and LIB$ modules (from
  `services_generated.go` and `routines_generated.go`, written by
  `sysdef/gen` from the VSI texts), `Library`, `mkpligsysdef`.
- **`internal/sysvol`**: `PLIGSYSDEF.TLB`.
- **Tests**: the generator's output against the printed modules (A.13)
  and `starlet.mar`'s macros; sema and IR goldens; the corpus programs of
  A.13; the probe's oracle; `TestCommittedImage`-style checks don't
  apply (nothing in an RTL changes unless a program finds a gap).

## A.15 Questions for the review

1. **`%REPLACE` for every constant module**, `$SSDEF` and `$RMSDEF`
   included (A.3), so STATIC INITIAL can use them, at the cost that a
   program including `$SSDEF` can't also declare its names GLOBALREF?
2. **The family table moved to `vmsdef`** and shared by FORTRAN and PL/I
   (A.3)?
3. **`$CHFDEF` as BASED structures** with names of govax's choosing
   (A.4)?
4. **Service signatures generated from the VSI text**, held to
   `starlet.mar`'s argument lists, with the VMS 5.0 manual for `$TRNLOG`,
   `$CRELOG`, `$DELLOG` and the manuals' printed modules as overrides
   (A.5)?
5. **The mapping table** of A.5, its *govax* rows (`user_arg` as ANY
   VALUE, a procedure as ENTRY VALUE, buffers as ANY)?
6. **$QIO's P1 to P6** by the last descriptor, ANY VALUE, as the manuals
   print (A.5)?
7. **LIB$ modules** for every LIB$ routine LIBRTL has that VSI
   documents, and none yet for STR$, OTS$, MTH$ (A.6)? A procedure value
   returned as POINTER?
8. **`PLIGSYSDEF.TLB`** as the file's name on the system volume and in
   the built-in modules' file line (A.7)?
9. **Omitted arguments** only with OPTIONS(VARIABLE), elsewhere
   OMITTEDARG (A.8)?
10. **UG 15.2.2's example** refused, the 1983 rule kept (A.9)?
11. **The ESTABLISH warning** for a block with ON statements that calls
    LIB$ESTABLISH (A.10)?
12. **Exit handler blocks** built from an ENTRY value's documented first
    longword, no new built-in (A.10)?
13. **`*` extents** (arrays, VARYING, bit strings) taken into this phase
    as subtask 7 (A.11)?
14. **The subtasks** as revised (the list above), the probe narrowed to
    ASTs (A.12)?

## The review (2026-12-01)

The author accepted every recommendation: questions 1 to 14 as
proposed.
