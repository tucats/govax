# Phase 125 — PL/I control flow and procedures

**Status:** done 2026-12-01. Subtask 1, the survey (Part A), written
2026-11-30 and accepted under the author's standing instruction ("The
review"); subtasks 2 to 11 done 2026-11-30 to 2026-12-01. Needs Phase
124. Part of the PL/I program laid out in `PHASE-119 - PLI support.md`
(Decisions 9, 10). "Where things stand", at the end, is the follow-up
list.

## Goal

Every control statement and the whole of PL/I's procedure model:

- **DO** in every form (the 1983 manual's 14.1): simple, WHILE, UNTIL,
  controlled with TO, BY, and REPEAT, WHILE and UNTIL together, and lists
  of specifications (`DO I = 1 TO 5, 10 TO 20 BY 2;`), the control
  variable of any arithmetic type; **LEAVE** (with a label);
- **SELECT** with and without an expression, WHEN lists, OTHERWISE;
- **GOTO** to label constants, label arrays (`GOTO L(K);`), and label
  variables, within a block;
- **BEGIN blocks** as routines (`outer.BEGIN$n`) with their own frames;
- **internal procedures** nested to any depth, reaching outer blocks'
  AUTOMATIC variables through the static link (Decision 10);
- **recursion**, every procedure;
- **parameters and arguments**: by reference, dummy arguments for
  mismatched types and expressions, `*` extents through descriptors
  (and, from Phase 124's review, AUTOMATIC CHARACTER and BIT lengths that
  are expressions, on the stack at block entry),
  structures and arrays as arguments, ENTRY declarations with parameter
  descriptors checked against calls;
- **functions**: RETURNS of every type, values in R0/R1 or through a
  hidden argument; **RETURN** with and without a value;
- **ENTRY statements** (alternate entry points), **entry constants and
  variables**, ENTRY values of nested procedures (address and frame);
- **calls to non-PL/I procedures**: VALUE, REFERENCE, the DESCRIPTOR
  built-in, ANY, OPTIONS(VARIABLE), omitted trailing arguments;
- **STOP**, and a main procedure's RETURN of a status.

## Non-goals

- GOTO out of a block (non-local GOTO): Phase 127, with unwinding.
- Calls to VMS services through govax's definition modules (Phase 130);
  hand-written ENTRY declarations work from this phase.

## What exists

- Phase 120's routine-per-block IR and frames; FORTRAN's descriptor and
  hidden-result code as models; Fortran 90's host association through a
  frame pointer (PHASE-103) as a model of the static link.

## What must be created

- sema's procedure model (parameters, argument matching, dummy argument
  rules, ENTRY and RETURNS checking), label and entry values;
- the IR's static links and up-level references, calls with R1 set,
  descriptor building for `*` parameters;
- the generator's CASEL tables for label arrays and SELECT on integers.

## What must be carried forward

- LABEL and ENTRY values are two longwords (address, frame) everywhere,
  so Phase 127's non-local GOTO and ON-units use them unchanged.
- The answer to an internal procedure passed to non-PL/I code (a thunk
  or a refusal), settled in the survey.
- A FIXED power of a small constant (PHASE-123's A.6, cases A and B) is
  written by sema as its products, the base's expression once per factor
  (`sema/power.go`'s `products`). Once a function reference can be an
  operand, `F(X)**3` must call F once: the products read one value held
  in a temporary.

## Design notes

- **The static link**: a nested block's caller puts the parent frame's
  FP in R1; the callee's entry code stores R1 in a frame cell; a
  reference `n` levels out loads the chain `n` times (or, under
  `/OPTIMIZE`, once per routine into a register).
- **Dummy arguments** are made when an argument is an expression, a
  constant, or of a type not identical to the parameter's descriptor; the
  manual's 13.1.8.2 lists when, and the compiler says so in a comment.
- **DO's iteration** follows 14.1.4: the TO and BY values are evaluated
  once, the test made by the sign of BY.

## Open questions

- An internal procedure as an AST or handler argument to a VMS service
  (needs a static link VMS can't supply).
- The precision of a DO's control variable increments when it is FIXED
  DECIMAL with a FLOAT BY.

## Subtasks

Revised by the survey (A.17, question 18) and accepted at its review.

1. **Survey** (done 2026-11-30; accepted, "The review"): chapters 13 and
   14, the User's Guide's chapter 14 and its messages, and the calling
   decisions, written as Part A.
2. **Every DO form and LEAVE** (done 2026-11-30): UNTIL, REPEAT, WHILE and UNTIL in a
   controlled DO, several specifications, an element as the control
   variable, LEAVE with and without a label.
3. **SELECT and GOTO** (done 2026-11-30): WHEN lists, OTHERWISE, the interim ERROR; GOTO to
   label constants, label arrays (CASEL), and label variables; LABEL
   values and their comparison.
4. **BEGIN blocks** (done 2026-12-01) as routines, with the static link, RETURN out of
   one, and up-level references (the IR's frame base).
5. **Internal procedures and static links** (done 2026-12-01): CALL and the link's walk,
   nested to any depth, recursion, STATIC and AUTOMATIC outer variables.
6. **Parameters, arguments, and dummy arguments** (done 2026-12-01; `*` arrays, `CHARACTER(*) VARYING`, and `BIT(*)` left, see the log): by reference,
   DUMMYARG, `*` extents by descriptor (class S, VS, A, UBS), arrays and
   structures, run-time extents of AUTOMATIC strings and arrays.
7. **Functions and RETURNS** (done 2026-12-01) of every type: R0/R1, the hidden argument,
   RETURNS(CHARACTER(*)) by a dynamic descriptor; the main procedure's
   status.
8. **ENTRY statements, entry constants and variables** (done 2026-12-01).
9. **Non-PL/I calls** (done 2026-12-01): VALUE, ANY, the DESCRIPTOR built-in,
   OPTIONS(VARIABLE), omitted trailing arguments; a MACRO routine and a
   FORTRAN routine compiled by govax's FORTRAN called, and calling back.
10. **End to end** (done 2026-12-01): recursive algorithms (a tree walk, Ackermann, Towers
    of Hanoi), nested procedures sharing variables.
11. **Close-out** (done 2026-12-01): PLI-INTERNALS.md's section on blocks, frames, and
    calls; PLI-MANUAL.md's chapter 7; HELP PLI's topic.

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-11-30:** Subtask 1, the survey, written as Part A: the 1983
  manual's chapter 13 (13.1's procedures, ENTRY, CALL, functions, RETURN,
  RETURNS, 13.1.8's parameters, arguments, matching, and dummy
  arguments; 13.2's external procedures, entry data, and the three
  mechanisms for non-PL/I calls) and chapter 14 (every DO form, BEGIN,
  END, SELECT, GOTO and label data, LEAVE, STOP); the User's Guide's
  chapter 14 (the call stack, argument lists, ANY's dummy arguments, the
  descriptor classes) and its messages (DUMMYARG, EMPTYARG, NOTSUBROUT,
  SUBROUT, NORETVAL, RETVAL, RETVALCVT, BADRETVAL, TOPOLOGY, INVSTARUSE,
  NONCONEXTN, CMPLXDOPE, RETANY, RETLENGTH, RETSTAR); PHASE-119's
  Decisions 9 and 10; what the parser, sema, and the IR already have.
  Found that the 1983 manual's DO has one specification and its SELECT no
  expression (both IBM's), that VAX-11 PL/I has no REFERENCE attribute
  (only VALUE, ANY, and the DESCRIPTOR built-in), and that a RETURN in a
  BEGIN block returns from the procedure around it.
- **2026-11-30:** The review: the author's standing instruction (given
  2026-11-30 while Phase 124 was under way) is to accept the survey's
  recommendations; every one of A.17's is accepted ("The review").
- **2026-11-30:** Subtask 2, every DO form and LEAVE. sema: `Do` has
  `Until`, `Var` as an expression (a Ref or an Elem), and `Specs`, each a
  `DoSpec` (start, limit, step, Test and Next for the general loop,
  WHILE, UNTIL, REPEAT); `doSpec` keeps the longword loop for a lone FIXED
  BINARY specification of integers with no WHILE, UNTIL, or REPEAT, and
  makes every other the general loop; REPEAT's start and value are
  converted to the variable's type (which with REPEAT may be any
  computational type). `Leave` names its DO; sema keeps the DO groups
  around a statement in its block (`dos`, emptied at each nested block)
  and reports BADLEAVE for a LEAVE outside one or naming a label not on
  one around it. The IR: each DO has an exit block (`exits`), where LEAVE
  jumps; `doWhile` tests WHILE before and UNTIL after; `longLoop` is the
  old longword loop; `generalDo` lays out each specification's init,
  test, WHILE, entry, UNTIL, and step around one body, a hidden longword
  saying which specification's UNTIL follows the body when there are
  several. Corpus: `doforms.pli` (both paging modes; it passed its first
  run); goldens `sema/testdata/doforms`, `ir/testdata/doforms`,
  `codegen/testdata/doforms`. PLI-MANUAL.md's chapter 7 begins (7.1).
- **2026-11-30:** Subtask 3, SELECT and GOTO. sema's `control.go`:
  `Select` (each WHEN's tests as bit-string tests, OTHERWISE, its absence
  noted), `Goto` (a label constant of the block, a label array's element
  by a constant subscript, which must label a statement (NOLABEL), or a
  computed one, or a LABEL variable or element; NOTLABEL for anything
  else; a GOTO out of the block NOTIMPL), `LabelConst` (a label of the
  block as a value, a label array's element with a constant subscript
  too; an outer block's NOTIMPL until the static link), and the
  `LabelValue` type, 8 bytes, with LABEL and VARIABLE in the subset;
  LABEL values convert only to LABEL (LABELUSE) and compare only with
  `=` and `^=`. A statement's subscripted label is named `PART(2)`. The
  IR's `lowercontrol.go`: every labeled statement starts a block
  (`labelBlock`); GOTO a constant is a jump, a label array's element a
  `Switch` (CASEL through a word table, elements that label nothing and
  subscripts outside going to PLIG$ERROR), a LABEL variable a `JumpVia`
  (its frame compared with FP, another's PLIG$ERROR, then JMP to its
  address); `SetLabel` stores a statement's address (MOVAB) and FP;
  `labelCond` compares both longwords; SELECT branches through each
  WHEN's tests to its action, and with no OTHERWISE calls PLIG$ERROR.
  GOVAX$PLIRTL's `PLIG$ERROR(code)` writes why (a `%PLIG-F-ERROR` line
  by LIB$PUT_OUTPUT) and ends the image with LIB$STOP of SS$_ABORT until
  Phase 127; GSMATCH 1,9. Corpus: `gotos.pli` (both paging modes),
  `selerr.pli`, both passing their first run; goldens
  `sema/testdata/gotos`, `ir/testdata/gotos`, `codegen/testdata/gotos`.
  PLI-MANUAL.md's 7.2 and 7.3.
- **2026-12-01:** Subtask 4, BEGIN blocks. sema: a begin block is a
  `Begin` statement where it stands (`nested` no longer NOTIMPL for one;
  an internal procedure still is), its block's END position kept. The
  IR: lowering shares a `lowering` (the program, the STATIC variables,
  every block's variables' slots); each routine joins the program before
  those nested in it, so an outer routine's slot symbols come first in
  the MACRO file; a nested routine (`nestedName`: `outer.BEGIN$n`, n its
  BEGIN's line) saves R1, its static link, in `$LINK` first; `begin` calls
  it with `Call.Link` = FP and, when it returns 1 (a RETURN in it; its END
  returns 0), returns too. Up-level references: `Mem.Frame` (the
  activation's FP, `frameOf` walking the links a Load per block), each
  `Slot` knowing its `Routine` (whose symbol it has), STATIC variables of
  nested blocks collected under their routines' names; a VARYING string's
  length word in another frame is copied to a temporary (Text.Len reads
  only plain places). The IR's `Register` value (R1, FP). Codegen:
  `framePlace` (`I(R1)`, `@I(R1)` deferred, an element's address made
  first), `memNeed` counting the frame's register, `direct`, `store` and
  `assign` through `place` for such places, `MOVL link,R1` before CALLS.
  Found while testing: a VARYING up-level string's length word (fixed
  above). Corpus: `begins.pli` (both paging modes); goldens
  `ir/testdata/begins`, `codegen/testdata/begins`; sema's `scope`,
  `statements`, and `notimpl` goldens now show begin blocks. PLI-MANUAL.md's
  7.4.
- **2026-12-01:** Subtask 5, internal procedures and static links.
  sema: an entry constant of an internal procedure knows its block
  (`Symbol.Proc`, set by `linkProcedures` before any statement is
  analyzed, so a CALL may come first); an internal procedure without
  parameters or RETURNS is no longer NOTIMPL (those are subtasks 6 and
  7); `callStmt` makes a `Call` of one with no arguments (a CALL of an
  external procedure or an entry variable stays NOTIMPL). The IR: each
  block's internal procedures are lowered once, right after its own
  routine is made (`ctx.routines` by block), so a procedure's routine
  comes after its parent's in the MACRO file; `callStmt` names the callee
  from its parent's routine (a sibling may not be lowered yet) and passes
  the link: FP when the callee is declared in the calling block, else the
  walked link to that block's activation. Found while testing: a call
  from a procedure to a sibling declared after it (fixed by naming the
  callee from its parent). Corpus: `procs.pli` (both paging modes);
  goldens `ir/testdata/procs`, `codegen/testdata/procs`. PLI-MANUAL.md's 7.5.
- **2026-12-01:** Subtask 6, parameters, arguments, and dummy arguments.
  The parser records the expressions written in parentheses of their own
  (`ast.File.Parenthesized`, a side table, so no other pass meets a new
  node). sema: a block's `Params` in order; a parameter's declaration now
  types it (arrays and structures laid out as any, a structure parameter
  with a `*` member NOTIMPL); `Type.Star` for a string whose length is
  known only when the program runs and whose storage has no length word:
  a `CHARACTER(*)` parameter, or an AUTOMATIC `CHARACTER(n)` with n an
  expression (`Symbol.Extent`, analyzed before the block's statements by
  `extents`); such a type is VARYING too for every typing rule, 8 bytes in
  the frame (address and length). `args.go`: `arguments` matches a call's
  written arguments to the parameters (EMPTYARG, ARGCOUNT), each by
  reference when a variable of the parameter's type (a fixed or `*`
  string for `CHARACTER(*)`, a bit string only on a byte), an array or
  structure only of its parameter's shape (TOPOLOGY), else a dummy, its
  conversion checked, a mismatched variable warned of (DUMMYARG) unless
  parenthesized. The IR: `Arg` (n(AP)); `Slot.Indirect`, a slot holding
  its variable's address (`varMem` makes the place deferred); each
  parameter's address copied at entry (`parameters`; a `CHARACTER(*)`'s
  class S descriptor's pointer and length), run-time extents laid out on
  the stack at entry (`runTimeExtents`), a `Star` string's text and stores
  by its slot's length; `arguments` passes addresses: a variable's place,
  a `CHARACTER(*)` argument's class S descriptor (a copy for anything but
  a fixed string), a dummy made by `storeHeld` into a temporary of the
  parameter's type. Codegen: `direct` excludes a deferred place with an
  offset, and `shortMove` makes such places' addresses in a register.
  Found while testing: a structure parameter was left unlaid out (fixed in
  `structures.go`); a structure parameter's member's MOVQ/MOVL pieces
  needed its address in a register. Left for later, NOTIMPL: arrays with
  `*` bounds (their element addressing needs bounds read from a class A
  descriptor, and AUTOMATIC arrays of computed bounds the same), and
  `CHARACTER(*) VARYING` and `BIT(*)` parameters; noted in "Where things
  stand". Corpus: `args.pli` (both paging modes, warnings in `args.msg`);
  goldens `sema/testdata/args`, `ir/testdata/args`, `codegen/testdata/args`.
  PLI-MANUAL.md's 7.6.
- **2026-12-01:** Subtask 7, functions and RETURNS. sema
  (`functions.go`): a procedure's RETURNS descriptor is typed when the
  tree is settled (`returnsOf`: RETANY, RETLENGTH, RETSTAR), giving the
  block `Returns`, `ResultBy` (how the value comes back: R0:R1, by
  reference, by a class VS descriptor, by a class D descriptor), and
  `Result`, the value's place inside the function, a symbol `$RESULT`
  that is a frame slot for a value in registers and otherwise a parameter
  reached through the hidden first argument (its other parameters' `Arg`s
  shift by one). A function reference to an internal procedure is a
  `FuncCall` (SUBROUT for a subroutine; its arguments matched as CALL's);
  CALL of a function is NOTSUBROUT. RETURN(e) converts e to the RETURNS
  type (RETVALCVT, BADRETVAL; NORETVAL, RETVAL) and stores it in the
  procedure's `$RESULT`, which a RETURN in a begin block reaches through
  the link; for `RETURNS(CHARACTER(*))` e is any character string. A
  `CHARACTER(*)` function's value is copied to the stack, so its
  reference needs `needStack`, as a computed-length COPY does. The
  power's products (`power.go`) wrap a base with a function reference in
  a `Shared` node, computed once into a temporary at its first place, so
  `F(X)**3` calls F once (`hasCall`). The main procedure's RETURNS must be
  of a type returned in R0 (NOTIMPL otherwise): its value is the image's
  exit status. The IR (`lowercall.go`): `funcCall` makes the call
  (`callee`, shared with CALL, names the routine and its link) and gives
  the value's place: an eight-byte temporary stored from R0:R1
  (`Call.Quad`, MOVQ), a temporary whose address is the hidden argument, a
  VARYING temporary passed by a class VS descriptor (`ClassVS`,
  `DtypeVT`), or, for `CHARACTER(*)`, an empty class D descriptor
  (`ClassD`) the function fills with STR$COPY_DX, its string then copied
  to the stack as a VARYING value and freed with STR$FREE1_DX. A function
  with its value in registers has an eight-byte `$RESULT` slot its RETURN
  loads (`Return.Result`, MOVQ to R0:R1, `returning`); a begin block's
  RETURN makes its caller return the same way. A function's END is
  `PLIG$ERROR(4)`. `FuncCall` and `Shared` are places to every value
  path (`placeOf` and the `long`, `valueAt`, `textOf`, `bitsOf`,
  `bitValue`, `dec`, `flt` dispatches). A PL/I program now calls LIBRTL's
  STR$ routines directly, which LINK finds in IMAGELIB. Found while
  testing: nothing new; the program worked once its own PRICE function
  stopped multiplying FIXED BINARY by a scaled decimal (MIXEDSCALE,
  rightly). Also fixed, in the batch oracle tests: their time mask left
  the blank a one-digit day is padded with ("job terminated at  1-DEC"),
  so they failed on the first nine days of a month. Corpus: `funcs.pli`
  (both paging modes; RETVALCVT in `funcs.msg`; `$STATUS` %X10000003 from
  the main procedure's RETURN); goldens `functions` in sema, ir, and
  codegen (sema's with every message). PLI-MANUAL.md's 7.7 and a chapter 17
  note.
- **2026-12-01:** Subtask 8, ENTRY statements and entry data. sema
  (`entries.go`): a `Signature` (parameters and RETURNS) is what a call is
  matched to; a procedure's block embeds its PROCEDURE statement's, each
  ENTRY statement an `EntryPoint` with its own (`entryPoints`, made when
  the block is built, its parameters declared in the procedure as the
  PROCEDURE statement's are; `linkProcedures`, now run once over the whole
  tree, links its label's entry constant). Every entry point of a function
  must return the procedure's RETURNS type and shares its `$RESULT`
  (another type is NOTIMPL: RETURN would have to convert by the entry
  used). A declared entry (`DECLARE X ENTRY(...) RETURNS(...)`, ENTRY and
  RETURNS now in the subset) gets a `Signature` from its descriptors
  (`declaredSig`: each a parameter symbol of its own; a structure's
  descriptor, ANY, VALUE, and `*` bounds NOTIMPL), and so does an ENTRY
  variable or an ENTRY parameter (a parameter declared ENTRY is made a
  variable). A call's `Callee` (`calleeOf`) is an internal procedure (or
  its entry point), an external one by its global name (a procedure of the
  compilation by its own signature, a declared one by its declaration's),
  or an entry value; CALL and function references share it. The ENTRY
  value (`EntryValue`, two longwords like LABEL's: `IsPair`), an
  `EntryConst` for an entry constant used as a value, = and ^= only
  (ENTRYUSE). A second external procedure, and one without OPTIONS(MAIN),
  are no longer NOTIMPL. The IR: an ENTRY statement is a block boundary
  (`entryTarget`); after the body each entry point gets a prologue among
  the routine's blocks (`entryPrologue`: the link saved, its result and
  parameters' addresses, run-time extents, AUTOMATIC INITIAL, a jump to
  the ENTRY statement), named `Routine.Entries`; every entry point's
  parameters have slots before the body (`paramSlot`). `SetEntry` makes
  an ENTRY value (MOVAB of the routine, the link or 0); `Call.Via` calls
  through one (the routine's address in a register, R1 from the value's
  second longword, `CALLS #n,(Rn)`). Codegen writes each entry point's
  `.ENTRY` with the routine's mask, and its frame, where its prologue's
  first block starts. Found while testing: nothing. Corpus:
  `entries.pli` (both paging modes); goldens `entries` in sema, ir, and
  codegen. PLI-MANUAL.md's 7.8.
- **2026-12-01:** Subtask 9, calls to non-PL/I procedures. sema: a
  declared entry's parameter carries how it is passed (`Symbol.Pass`:
  PL/I's way, VALUE, ANY VALUE, ANY); OPTIONS (now in the subset) gives a
  declared entry `Signature.Variable` (fewer or more arguments than
  descriptors, the last serving for extras; OPTVARIABLE with none). A
  typed VALUE must be FIXED BINARY(31), BIT(32) ALIGNED, or ENTRY
  (VALUEDESC); `valueArgument` converts to it, or for ANY VALUE by UG
  14.2's table (BADANYARG otherwise); `anyArgument` passes a variable by
  reference (a bit-string variable only ALIGNED: BADANYARG), a constant or
  an expression as a dummy of UG 14.3.3.2's type (`Argument.As`), and
  `DESCRIPTOR(x)` by descriptor (`ByDesc`; DESCUSE anywhere else; of an
  array, a structure, a picture, or a LABEL or ENTRY value NOTIMPL).
  NOLINK (A.17, question 13): every name resolved marks the blocks between
  the use and its declaring block as needing their static link
  (`upLevel`, `Block.UsesLink`), and an internal procedure's entry
  constant passed by value is checked once the whole program is analyzed
  (`checkLinks`). The IR (`lowercall.go`): `valueArg` (a longword: a
  FIXED BINARY(31) value, a BIT(32)'s bits through a dummy, an ENTRY
  value's first longword), `descriptorArg` (class S, VS for a VARYING
  variable, SD, UBS: the PUT items' descriptors), `dummy`. The modules
  harness (`TestPLIModules`) now builds `.for` files with FORTRAN and
  `.mar` files with MACRO. Found while testing: nothing; a PL/I
  procedure called back from govax's FORTRAN through an EXTERNAL dummy
  worked at once, as did FORTRAN's INTEGER and REAL functions' R0. Left:
  omitted arguments in the middle of a list (the parser doesn't read
  them; A.17, question 15). Corpus: `modules/mixed` (`mixed.pli`,
  `mixmac.mar`, `mixfor.for`, linked in two orders, both paging modes);
  goldens `foreign` in sema (every message), ir, and codegen. PLI-MANUAL.md's
  7.9 and a chapter 17 note.
- **2026-12-01:** Subtask 10, end to end: `recurse.pli`, a binary search
  tree kept in arrays (built by a recursive procedure that sets its
  caller's link through an array element passed by reference, walked in
  order, its depth a recursive function given MAX of two calls of
  itself), Ackermann's function to (3,3), the Towers of Hanoi (three
  disks' moves recorded through outer variables, ten disks' 1023
  counted), Fibonacci(20) and Euclid's GCD, a string reversed by a
  recursive RETURNS(CHARACTER(*)) function, and permutations made by a
  procedure nested in another, sharing its VARYING buffers, its packed
  BIT(1) array, and its CHARACTER(*) parameter. Its expected output was
  worked by hand; it ran right the first time, in both paging modes, so
  nothing was found to fix.
- **2026-12-01:** Subtask 11, the close-out: PLI-INTERNALS.md's section
  9 (blocks, frames, and calls: control flow, every block a routine and
  the static link, parameters and dummies, how a function's value comes
  back, entry points and entry values, calls to other languages, testing,
  what is left); PLI-MANUAL.md's chapter 7 finished (no longer "in progress");
  HELP PLI Procedures (helplib.hlb regenerated); PLAN.md's summary;
  "Where things stand" below. The full suite passed. Also fixed on the
  way, in its own commit: the batch oracle tests' time mask, which
  failed on the first nine days of a month.

# Part A — the survey (2026-11-30)

What PL/I's control flow and procedures must do, from the 1983 manual
(*Programming in VAX-11 PL/I*: 13.1–13.2, 14.1–14.9, cited by section)
and the 1980 User's Guide (**UG**: its chapter 14 and Appendix B's
messages), with IBM's *Enterprise PL/I Language Reference* only where
DIGITAL's is silent (**IBM**), PHASE-119's Decisions 9 and 10 (the
storage and calling model, already accepted), and what earlier phases
built. Choices the manuals leave to govax are *unconfirmed*.

## A.1 Where earlier phases left control flow and procedures

- **The parser reads it all**: every DO form, with a list of
  specifications (`ast.DoSpec`: start, TO, BY, REPEAT, WHILE, UNTIL),
  SELECT with WHEN lists and OTHERWISE, GOTO, LEAVE, CALL, RETURN with a
  value, ENTRY statements, BEGIN blocks, nested procedures with
  parameters and RETURNS, subscripted labels.
- **Sema compiles** a simple DO, DO WHILE, and a controlled DO of one
  specification (TO and BY, any arithmetic control variable), IF, RETURN
  without a value, STOP, and one external procedure with OPTIONS(MAIN)
  and no parameters. Scope (Phase 121) already declares every block's
  names, labels as label constants, PART(1): as a label array, and a
  procedure's name and ENTRY labels as entry constants of the block
  around it; LABEL and ENTRY variables are declared and laid out (two
  longwords each).
- **NOTIMPL until this phase**: DO UNTIL, REPEAT, WHILE or UNTIL in a
  controlled DO, several specifications, an element as the control
  variable; SELECT, GOTO, LEAVE, CALL, ENTRY; BEGIN blocks and internal
  procedures; a procedure with parameters, RETURNS, or RETURN with a
  value; a second external procedure in a compilation; a label or entry
  used as a value; a function reference.
- **The IR** lowers each block to a routine (`ir.Routine`) with its own
  frame of slots (`Slot`, FP-relative), and has the stack temporaries of
  Phase 124 (`Mem.Deferred`, a place reached through an address in a
  slot). It has no way yet to reach another activation's frame.

## A.2 DO in every form (14.1)

| Form | Meaning (14.1.2–14.1.5) |
|---|---|
| `DO;` | once |
| `DO WHILE (t);` | t before each iteration |
| `DO UNTIL (t);` | t after each iteration: the body runs at least once |
| `DO WHILE (t) UNTIL (u);` | both |
| `DO v = s TO e BY b;` | e and b evaluated once, at the start (14.1.4); the test by b's sign; BY alone runs without end; neither TO nor BY runs once |
| `... WHILE (t) UNTIL (u)` with a controlled DO | "the WHILE expression is evaluated before each iteration, including the first, but after assignment to the control variable. The UNTIL expression is evaluated after each iteration, including the first, but before assignment to the control variable" |
| `DO v = s REPEAT (r) [WHILE] [UNTIL];` | v of any scalar type; r assigned to v before each later iteration; without WHILE or UNTIL it ends only by LEAVE, GOTO, or a condition |

- **Several specifications** (`DO I = 1 TO 5, 10 TO 20 BY 2;`) are IBM's;
  14.1.4's syntax has one. The parser reads them, and the goal names
  them: the survey proposes them, each specification run in turn with
  the one body (a hidden index says which specification's next step
  follows the body), *unconfirmed* (A.17, question 1).
- **The control variable** "a reference to a variable" (14.1.4): an
  element too. Its subscripts are evaluated at each use, as written
  (*unconfirmed*: IBM evaluates them once; A.17, question 2).
- **LEAVE** (14.7): to the statement after the END of the innermost DO
  group, or of the labeled one; it must be in the same block, the label a
  constant (a subscripted one with a constant subscript), on a DO that
  contains the LEAVE. LEAVE is a jump to the group's exit block; the
  checks are sema's (BADLEAVE, govax's message).

## A.3 SELECT (14.5)

`SELECT; WHEN (e, ...) action; ... [OTHERWISE action;] END;` — each
WHEN's expressions are tested in order, a bit string true if any bit is
1; the first true one's action runs; none true runs OTHERWISE, and with
no OTHERWISE is the **ERROR condition**. The 1983 manual has no
`SELECT (expression);` form (IBM has); the parser doesn't read one, and
the survey proposes leaving it out (A.17, question 2's companion,
question 3). Until Phase 127, the unmatched SELECT's ERROR stops the
program through a new GOVAX$PLIRTL routine, `PLIG$ERROR(code)`, which
signals govax's interim status, *unconfirmed* (A.17, question 4); Phase
127 makes it PL/I's ERROR with its PLI$_ value. A WHEN's expressions
short-circuit (no later expression of the clause is evaluated), as
14.5 says.

## A.4 GOTO and label data (14.6)

- **Label constants**: a GOTO to one in the same block is a jump. A
  GOTO out of the block is nonlocal, Phase 127's (it must unwind):
  NOTIMPL here.
- **Label arrays** (14.6.1): `PART(1): ... PART(2): ...` with constant
  subscripts; `GOTO PART(I);` is a `CASEL` on I through a table of the
  element labels (a subscript with no label is ERROR, an element absent
  from the table jumping to the ERROR call).
- **Label variables** (14.6.2): `DECLARE L LABEL;` takes label values,
  two longwords, the statement's address and its block activation's FP
  (Decision 10). Assignment, `=` and `^=` (both longwords), GOTO through
  one: a jump to the address when the frame is the current block's;
  another frame is a nonlocal GOTO, which until Phase 127 stops the
  program through `PLIG$ERROR` (A.17, question 5). A label variable may be
  an array (`DECLARE PROCESS(5) LABEL VARIABLE`).
- A label on PROCEDURE, ENTRY, or FORMAT isn't a statement label; a
  label may not be declared in its block (Phase 121 checks both).

## A.5 BEGIN blocks (14.2)

A begin block is a block with its own AUTOMATIC storage: a routine of
its own (`outer.BEGIN$n`, Decision 9's names), called where it stands
with `CALLS #0` and its parent's FP in R1 (its static link), as an
internal procedure is. It ends at its END (back to the statement after
it), by a nonlocal GOTO (Phase 127), or by **RETURN**, which "returns
from the containing procedure" (13.1.6): the block's routine returns a
code in R0 (0 for its END, 1 for a RETURN), and the code after the CALLS
returns too when it is 1, from each enclosing begin block in turn; a
function's RETURN value is stored through the static link in the
procedure's result place first (A.17, question 6).

## A.6 Internal procedures and the static link (13.1, Decision 10)

- An internal procedure is a routine (`outer.inner`); its name is an
  entry constant of the block around it, callable there and in that
  block's nested blocks (scope already does this).
- **The static link**: the caller puts in R1 the FP of the activation of
  the block that textually contains the callee: from a block at depth d
  calling a procedure declared in the block at depth k−1 (the callee at
  depth k ≤ d+1), the link is the current FP walked up d−k+1 times. The
  callee's entry code stores R1 in a frame slot (`$LINK`).
- **Up-level references**: a variable of an outer block, n levels out,
  is at its slot's offset from that block's FP, found by loading the
  link n times. The IR's `Mem` gains a frame base (`Mem.Frame`, a value
  giving the FP to address from), so a place in another activation is
  `offset(Rn)` with Rn the walked link; STATIC variables need none. Each
  reference walks the chain (A.17, question 8); `/OPTIMIZE` (Phase 131)
  may keep links in registers.
- **Recursion**: every procedure is recursive (13.1.2: "you may invoke
  all procedures recursively; the compiler ignores the RECURSIVE
  option"), which frames already give.

## A.7 Parameters, arguments, and dummy arguments (13.1.8)

- **Parameters**: declared in the procedure (UNDCLPARM's rule:
  undeclared is FIXED BINARY(31), with a warning, as Phase 121 has it),
  not AUTOMATIC, STATIC, DEFINED, INITIAL, ... (Phase 121 checks), at
  most 253.
- **Where a parameter is**: the entry code copies each argument's address
  from the argument list into a frame slot, so a parameter is a place
  reached through that slot (`Mem.Deferred`), in the procedure's frame
  like any variable, which nested blocks reach through the static link
  (A.17, question 7). A parameter with `*` extents receives a descriptor
  (A.2 of Decision 10); its entry code copies the descriptor's pointer
  and length (or bounds) into slots, and its length is a value read from
  them.
- **Matching** (13.1.8.2): a written argument that is a variable of the
  parameter's exact type is passed by reference; one of another type is
  converted to a **dummy argument**, a temporary of the parameter's type,
  with the warning **DUMMYARG** (UG), which parentheses around the
  argument silence; a constant or an expression is always a dummy, with
  no warning. An array, structure, or area argument must match exactly
  (TOPOLOGY, UG) and is never a dummy. A `*` extent matches any; a
  constant extent only the same constant.
- **Counts**: exactly the parameters' (an internal procedure's from its
  PROCEDURE or ENTRY statement; an external one's from its ENTRY
  declaration's descriptors); EMPTYARG (UG) for arguments to an entry
  without parameters; govax's ARGCOUNT for any other mismatch.
- **Descriptors**: a CHARACTER(*) parameter is passed a class S
  descriptor (a VARYING one class VS), an unaligned bit string class
  UBS, an array with `*` bounds class A (the calling standard's array
  descriptor: element size, dimensions, multipliers, bounds). A
  structure with `*` extents in it is NOTIMPL (UG's CMPLXDOPE is the
  limit; A.17, question 11). *(Resolved in Phase 135: a dope vector of
  govax's.)*
- **Run-time extents** (Phase 124's review): an AUTOMATIC CHARACTER(N)
  or BIT(N), or an array with bounds that are expressions, is laid out at
  block entry: its extents evaluated, its storage made on the stack (A.8
  of Phase 124's `StackAlloc`), kept for the block's life, its place
  reached through a slot. NONCONEXTN (UG) for a STATIC one.

## A.8 Functions, RETURN, and RETURNS (13.1.5–13.1.7)

- A function is invoked by a function reference, a subroutine by CALL:
  NOTSUBROUT (CALL of a function) and SUBROUT (a subroutine as a
  function), both UG's; a function needs `()` even with no arguments
  (13.1.5).
- **RETURN(e)** converts e to the RETURNS type (RETVALCVT warns of an
  implicit conversion across families, as ASSIGNCVT does; BADRETVAL for
  an impossible one); a function's RETURN needs a value (NORETVAL), a
  subroutine's must have none (RETVAL); a function that reaches its END
  is ERROR (13.1.6), until Phase 127 `PLIG$ERROR`.
- **Where the value goes** (Decision 10): FIXED BINARY, F_ D_ and
  G_floating, BIT(n≤32) ALIGNED, POINTER and OFFSET in R0 or R0:R1;
  ENTRY and LABEL values (two longwords) in R0:R1; FIXED DECIMAL,
  H_floating, fixed CHARACTER(n), VARYING, BIT(n>32), and PICTURE through
  a hidden first argument, the address of a temporary of the RETURNS
  type the caller makes (by reference for fixed types, a class VS
  descriptor for VARYING); **RETURNS(CHARACTER(*))** through a class D
  (dynamic) descriptor the callee fills with LIBRTL's STR$COPY_DX and
  the caller frees with STR$FREE1_DX after copying it (A.17, question 9).
- RETURNS descriptors: scalars only (RETLENGTH), not ANY (RETANY), `*`
  only for CHARACTER without VARYING (RETSTAR), all UG's.
- **The main procedure's RETURN** of a value (13.1.6) is its image's exit
  status; STOP's is SS$_NORMAL (14.8: "no return value is obtainable").

## A.9 ENTRY statements and entry data (13.1.3, 13.2.1)

- **ENTRY statements**: each an entry point of its procedure, a `.ENTRY`
  routine of its own whose code makes the frame, copies its parameters,
  runs the block's AUTOMATIC INITIAL, and jumps to the statement after
  the ENTRY in the procedure's body; reached in sequence, an ENTRY does
  nothing. A parameter not on the entry used was invoked by is undefined
  (13.1.3), not checked. Not allowed in a begin block, ON-unit, SELECT,
  or iterative DO (the parser or sema says so).
- **Entry constants and variables**: an ENTRY value is two longwords,
  the routine's address and the activation it was taken in (the static
  link its call needs; 0 for an external procedure). `CALL E` through a
  variable loads R1 from the value's second longword. Assignment, `=`,
  `^=`; an entry variable's parameter descriptors are the ones its calls
  are checked against (13.2.1.2).
- **External procedures** need declaring with ENTRY and descriptors
  (13.2); a second external procedure in a compilation is now allowed,
  its name a global entry point.

## A.10 Calls to non-PL/I procedures (13.2.2, UG 14)

- **VALUE** in a parameter descriptor: by immediate value, for FIXED
  BINARY(31), BIT(32) ALIGNED, ENTRY, OFFSET, POINTER; **ANY VALUE** makes
  the dummy UG 14.2's table gives (FIXED BINARY or FIXED DECIMAL(p,0) to
  FIXED BINARY(31), a bit string to BIT(32) ALIGNED, ...).
- **By reference**: the default; **ANY** without VALUE accepts any
  variable, a constant or expression made a dummy by UG 14.3.3.2's table
  (unaligned bits to BIT ALIGNED, FIXED DECIMAL(p,0) to FIXED BINARY(31),
  VARYING to nonvarying, ...).
- **By descriptor**: as A.7, and the **DESCRIPTOR built-in** (19.2)
  forcing a descriptor for an ANY parameter.
- **OPTIONS(VARIABLE)**: fewer arguments than descriptors may be written;
  the argument list's count is the arguments written. Omitted *middle*
  arguments (`CALL X(A,,B)`) aren't in the manual and the parser doesn't
  read them: trailing ones only (A.17, question 15).
- **REFERENCE**, named in this phase's goal, isn't a VAX-11 PL/I
  attribute (the manual has VALUE, ANY, and DESCRIPTOR): dropped (A.17,
  question 16).
- **An internal procedure passed to non-PL/I code** (Decision 10's open
  question): its entry value's frame can't reach a routine VMS calls
  (an AST, a handler, a FORTRAN routine's callback), which knows nothing
  of R1. A thunk would need code made at run time in writable, executable
  memory; the survey proposes instead that an internal procedure making
  no up-level reference (needing no link) may be passed, and one that
  does is an error, govax's NOLINK, naming the outer variable (A.17,
  question 13).
- **FORTRAN** (PHASE-119's review, answer 5): a corpus program links a
  routine compiled by govax's FORTRAN, passing numbers by reference,
  CHARACTER by descriptor, and arrays (ANY and a count, as UG 14.3.3's
  example), and one called back from FORTRAN (an external PL/I procedure,
  which needs no link).

## A.11 What the IR and the code generator need

- `Mem.Frame`: a place in another activation's frame, addressed from a
  register the walked static link is loaded into.
- Calls with R1 set (`Call.Link`), CALLG with an argument list built in
  the frame for long lists, the hidden result argument, the R0:R1 result.
- `Jump` through a CASEL table (`Case`) for label arrays.
- Entry code per entry point: the frame, the link saved, parameters'
  addresses and descriptors copied, run-time extents laid out.
- A begin block's call and its RETURN code's test.

## A.12 Conditions, until Phase 127

Nonlocal GOTO is NOTIMPL. ERROR (an unmatched SELECT, a function's END,
a GOTO through a label of another activation, a label array's missing
element) stops the program through `PLIG$ERROR`.

## A.13 New messages

From the UG: DUMMYARG (W), EMPTYARG, NOTSUBROUT, SUBROUT, NORETVAL,
RETVAL, BADRETVAL, TOPOLOGY, INVSTARUSE, NONCONEXTN, CMPLXDOPE, RETANY,
RETLENGTH, RETSTAR (E), RETVALCVT (W). govax's own: ARGCOUNT (a count
mismatch), BADLEAVE (a LEAVE outside a DO, or naming a label not on one
around it in its block), NOLINK (an internal procedure needing its link
passed to non-PL/I code), NONLOCALGOTO stays NOTIMPL until Phase 127.

## A.14 Where the manuals disagree, or say less than it seems

- **RETURN in a begin block** returns from the procedure (13.1.6), not
  from the block: easy to get wrong.
- **UNTIL in a controlled DO** is tested *before* the control variable is
  stepped (14.1.4), so `DO I = 1 TO 10 UNTIL (I = 3)` ends with I = 3, not
  4.
- **DO with neither TO nor BY** runs once (14.1.4); with BY and no TO,
  for ever.
- **The 1983 manual's DO** has one specification, its SELECT no
  expression: IBM's forms (A.2, A.3).
- **ENTRY's parameters**: a parameter not on the entry invoked is
  undefined (13.1.3), and nothing checks it.

## A.15 What is carried forward

- LABEL and ENTRY values are two longwords everywhere (Decision 10), so
  Phase 127's nonlocal GOTO and ON-units use them unchanged.
- `F(X)**3` (PHASE-123's A.6 products) must call F once: the products
  read one value held in a temporary, now that a function reference can
  be an operand.

## A.16 What this phase leaves

Nonlocal GOTO (Phase 127), ON-units (127), files as arguments (128),
based and controlled parameters (126), VMS services through definition
modules (130).

## A.17 Questions for the review

1. **Several DO specifications** (IBM's): accepted, each in turn with
   one body?
2. **An element as the control variable**, its subscripts evaluated at
   each use?
3. **SELECT (expression)** (IBM's) left out, as the 1983 manual has it?
4. **ERROR until Phase 127** through a new `PLIG$ERROR(code)`?
5. **Label values** two longwords; GOTO through one of another
   activation stops the program until Phase 127?
6. **RETURN in a begin block**: the block's routine returns 1 in R0 and
   the caller returns in turn; a function's value stored through the link?
7. **Parameters' addresses copied to frame slots** at entry, reached
   through them (and up-level through the link)?
8. **Up-level references walk the link at each use** until /OPTIMIZE?
9. **Function values**: R0/R0:R1, the hidden first argument, and
   RETURNS(CHARACTER(*)) by a class D descriptor and STR$?
10. **DUMMYARG** for a mismatched variable argument, silenced by
    parentheses, none for constants and expressions?
11. **Arrays with `*` bounds** by class A descriptors; structures with
    `*` extents NOTIMPL?
12. **ENTRY statements** each a `.ENTRY` with its own prologue jumping
    into the shared body?
13. **No thunks**: an internal procedure needing its link may not be
    passed to non-PL/I code (NOLINK)?
14. **ENTRY values** two longwords, a call through one loading R1 from
    the second?
15. **Omitted arguments** only trailing, with OPTIONS(VARIABLE)?
16. **REFERENCE** dropped from the goal (not a VAX-11 PL/I attribute)?
17. **The FORTRAN test** in subtask 9, both directions?
18. **The subtasks** as revised (the list above)?

## The review (2026-11-30)

The author's standing instruction, given 2026-11-30 while Phase 124 was
being finished, is to accept the survey's recommendations for the next
phase: each of A.17's eighteen is accepted as proposed.

## Where things stand

The phase is done. Left for later, each where it belongs:

- **ERROR and non-local GOTO** are `PLIG$ERROR(code)` (a message and
  SS$_ABORT: no WHEN true, a GOTO through another activation's LABEL
  value, a label array's element that labels nothing, a function's END)
  until Phase 127 gives PL/I its conditions and ON-units (A.12).
  *(Resolved in Phase 127: PLI$_ERROR with PLI$_NOSELECT, LABELRANGE, or
  INCRETURN; non-local GOTO is PLIG$GOTO.)*
- **`*` extents**: arrays with `*` bounds (by class A descriptors, which
  AUTOMATIC arrays of computed bounds need too), `CHARACTER(*) VARYING`
  and `BIT(*)` parameters, and structures with `*` extents are NOTIMPL
  (A.7), as are structure descriptors in an ENTRY declaration.
  *(Resolved in Phase 130 for arrays with `*` bounds of scalars,
  `CHARACTER(*) VARYING`, and `BIT(*)` parameters; structures with `*`
  extents or bounds, and AUTOMATIC arrays of computed bounds, remain.)*
  *(Resolved in Phase 135, subtasks 4 to 6, for AUTOMATIC arrays of
  computed bounds and AUTOMATIC structures and structure parameters with
  `*` or computed extents; `BIT(*)` and `CHARACTER(*) VARYING` members
  remain.)*
- **An ENTRY statement whose RETURNS differs from its procedure's** is
  NOTIMPL: RETURN would have to convert to the type of the entry point
  the procedure was entered by (A.9).
- **A string of a computed length**, a `CHARACTER(*)` function's value
  among them, may be made only in an assignment, a PUT, or a RETURN;
  carried from Phase 124. *(Resolved in Phase 135, subtask 7, but for a
  declaration's extents and a DO's limits.)*
- **Omitted arguments in the middle of a list** (`CALL X(A,,B)`, which
  the User's Guide's 14.5.2 shows) aren't read by the parser (A.17,
  question 15); OPTIONS(VARIABLE) allows trailing ones. *(Resolved in
  Phase 130.)*
- **Interoperation with real VAX-11 PL/I object code** is not checked:
  the 1983 manual passes an unaligned BIT(n) by descriptor, where govax's
  PL/I procedures take a byte-aligned bit string by reference, and VAX
  PL/I's own ENTRY values and CHARACTER(n) function results may differ
  from govax's two longwords and hidden reference. Calls to MACRO and
  FORTRAN, and back, follow the calling standard and are tested.
- **Up-level references** walk the static link at each use; keeping an
  outer frame in a register is Phase 131's /OPTIMIZE (A.17, question 8).
- **POINTER and OFFSET VALUE parameters** and ADDR come with based data
  (Phase 126).
