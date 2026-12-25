# Phase 205 — PL/I performance

**Status:** done 2026-12-25. Planned 2026-12-24, at the author's
request; closed that day with subtasks 1 to 4, 6 (but its step (c)), 8's
held elements, 9, and 10's string routines done; reopened 2026-12-25, at
the author's request, to finish what "Where things stand" then listed
(subtasks 12 to 21). Needs Phase 131 (the PL/I optimizer), whose
decisions stand here unless a decision below says otherwise. No PL/I
compiler on VMS is available to compare with, so govax is measured
against itself.

## Goal

The largest overall gain in the speed of compiled PL/I programs that
`/OPTIMIZE` can give, in this order:

1. **Fewer memory references:** more values in registers (words, floating
   values, addresses, and the static link, as well as longwords), and
   registers shared among values whose lives don't overlap.
2. **Fewer instructions:** constant parts of expressions regrouped and
   folded, common values computed once across blocks, better addressing
   modes, shorter instruction sequences.
3. **A faster PLIGRTL**, where programs spend their time in it.

`/NOOPTIMIZE`'s code doesn't change.

## Non-goals

- Changing what a correct program prints, or which conditions it raises.
- The FORTRAN compiler. What is added to `internal/macgen` is a pass of its
  own, which FORTRAN may adopt later.
- Modelling a real VAX's instruction timing.

## Where things stand

Closed 2026-12-25, every subtask done. Against the compiler as Phase
131 left it, with `/OPTIMIZE` both times (instructions, references):

| | Before | After | Change |
|---|---|---|---|
| The 17 kernels | 8,473,689, 12,271,987 | 7,173,124, 9,893,623 | -15.3%, -19.4% |
| The corpus, 159 programs | 1,510,193, 4,077,973 | 1,464,575, 3,674,752 | -3.0%, -9.9% |
| PCALC's session | 74,393,117, 185,443,272 | 60,954,594, 83,892,447 | -18.1%, -54.8% |

(At the first close, 2026-12-24: the kernels -13.4% and -14.3%, the
corpus -3.0% and -4.2%, PCALC -16.4% and -53.6%.) The progress log has
each subtask's share. The corpus's references here are each program's
lowest of several runs, which leaves out what a test console's first
RUN costs (the progress log's last entry); the log's earlier figures
for the corpus have it in, on both sides, and are right to within a
point.

Looked at and not done, each with its reason in the progress log:

- **Calls between modules** aren't expanded (1.19 million of PCALC's
  2.2 million calls): the compiler sees one module at a time.
- **A string or an array given by descriptor to a procedure that
  confines it** is still taken to be reachable from anywhere (subtask
  13). Neither could be in a register; what is lost is an element of
  such an array held through a loop (`elements.go` wants the array's
  address not taken).
- **What a PLIGRTL call touches, for the passes before the allocator**
  (`Storage.CallTouches`), is still decided by the routine's name alone:
  subtask 20's rule, a stream statement's calls reach only what that
  statement was given, is the allocator's. And a statement whose calls
  are spread over several blocks (an item with a loop or a test in it,
  a GET LIST of several items) is taken the old way there too.
- **An array walked by a stepped address** (subtask 15): with the
  subscript in a register an indexed operand is one reference and no
  instruction more.
- **PLIGRTL's clears and copies at a file's opening** (subtask 18):
  fewer references by the count as a loop of quadwords, and slower by
  any clock.
- **Two smaller ideas, not tried.** A constant argument of a procedure
  that only reads its parameter could be the address of a constant
  instead of a temporary stored at each call. A descriptor is built by
  copying a twelve-byte prototype and then storing the address; the
  two constant longwords as immediate operands would be two references
  fewer and no instruction more, a gain by the count that a VAX would
  hardly see.

Left for the author, as found:

- **A VMS round with today's compiler.** `TestPLI137Oracle` holds govax's
  log to VMS 7.1's of Phase 137's round 3, code addresses and all. The
  `/NOOPTIMIZE` builds still match to the last address. `/OPTIMIZE`'s code
  is no longer what VMS assembled then, so those builds are compared
  without their code addresses (the messages' PCs and the tracebacks' last
  two columns). Real MACRO hasn't assembled this phase's forms (among
  them subtask 19's local labels beside a `CASEL`'s table). A round 4
  (`testdata/pli137/README.md`) would settle both.
- **What a call expanded in line can't hide** (subtask 9). A handler
  that reads the mechanism array's depth sees a condition raised in an
  expanded procedure one frame nearer. A program that uses ONARGSLIST, or
  calls LIB$ESTABLISH or LIB$REVERT, is compiled with nothing expanded;
  a handler in another module (MACRO's or FORTRAN's, established around
  a PL/I routine) still sees the difference; PLI-MANUAL.md's chapter 15
  says so. There is no qualifier to turn expansion off by itself
  (`/NOOPTIMIZE` turns everything off): a `/OPTIMIZE=NOINLINE`, if the
  author wants one, is a small change.
- **PLIGRTL's GOTO to a label of the condition's own block, on VMS**
  (subtask 9's first bug). For an exception the handler's change of the
  signal array's PC is by the Internals book; for a condition signaled
  by a call of LIB$SIGNAL in that block, PLIGRTL replaces the return
  address in LIB$SIGNAL's frame, which rests on LIB$SIGNAL returning by
  a RET through its own frame when a handler continues. govax's does;
  VMS's is unconfirmed. A case for round 4 (`testdata/pli/ongoto.pli` is
  the program).
- **The debugger and `/OPTIMIZE`** (PLI-MANUAL.md's 15.3). Without
  `/DEBUG`, a variable may be in several registers in turn and its
  frame slot may not hold its value. With `/DEBUG` each declared
  variable kept in a register has one register for the whole of its
  routine, which the debugger is told; FLOAT variables stay in the
  frame, words keep their size, no element is held through a loop, and
  nothing is expanded in line. The debugger can still show a value the
  program hasn't stored yet. The author, 2026-12-25: on VMS too the
  custom is not to debug optimized code, and that much is acceptable;
  `/NOOPTIMIZE` is the build to debug.

# Part A — the survey (2026-12-24)

## The benchmarks

| Set | What it is |
|---|---|
| `testdata/opt131/kernels` | Phase 131's five kernels |
| `testdata/opt205/kernels` | ten new ones, for what those don't show (below) |
| `testdata/pli` | the corpus: the correctness test, and the cost of short programs |
| PCALC | 9,000 lines of PL/I, run on fcalc's scripts: the one realistic program |

The new kernels, with expected output from an independent model in Python
(`testdata/opt205/model.py`):

| Kernel | What it shows |
|---|---|
| `fmatrix` | FLOAT arrays as parameters, floating sums |
| `sorting` | FIXED BINARY(15) variables, STATIC data, recursion |
| `eightq` | recursion with up-level references and BIT(1) ALIGNED flags |
| `stencil` | subscripts that differ by constants |
| `hashtab` | based structures, chains of pointers, one-character tests |
| `tokens` | VARYING strings, INDEX, VERIFY, SUBSTR, SELECT |
| `payrec` | arrays of structures, FIXED DECIMAL |
| `reassoc` | constants scattered through integer expressions |
| `newton` | FLOAT BINARY(53) scalars |
| `editing` | PUT STRING and PUT EDIT: PLIGRTL's stream output |

`testdata/opt205/measure` has the profiler for PCALC, which names routines
from link maps; the kernels' is Phase 131's.

## The baseline

With `/OPTIMIZE`, as Phase 131 left it:

| Program | Instructions | Data reads | Data writes |
|---|---:|---:|---:|
| `matmul` | 400,167 | 314,680 | 73,733 |
| `sieve` | 678,363 | 350,084 | 164,589 |
| `interest` | 37,795 | 327,355 | 164,698 |
| `textk` | 328,484 | 259,423 | 43,227 |
| `nested` | 238,114 | 344,727 | 112,337 |
| `fmatrix` | 217,457 | 231,246 | 44,034 |
| `sorting` | 252,261 | 243,179 | 53,646 |
| `eightq` | 62,516 | 164,022 | 29,796 |
| `stencil` | 355,791 | 318,657 | 60,492 |
| `hashtab` | 188,541 | 256,675 | 40,935 |
| `tokens` | 129,288 | 193,161 | 127,042 |
| `payrec` | 46,948 | 202,059 | 60,813 |
| `reassoc` | 105,578 | 130,971 | 12,816 |
| `newton` | 32,516 | 155,867 | 25,288 |
| `editing` | 125,218 | 295,478 | 208,915 |
| PCALC, nine scripts | 74,393,117 | 116,359,889 | 82,229,127 |

Every program's reads include about 118,000 of image activation.

PCALC spends 89% of its instructions in compiled code, 11% in PLIGRTL.
Of its own code, `MOVL` is 14%, `PUSHAB` 9%, `MOVG` 7%, `CMPG` 6%, and
the linkage itself (`CALLS`, `SUBL2` for the frame, `RET`, and `MOVQ` of a
function's value) 17%. `editing` spends 90% in PLIGRTL.

## What the generated code wastes

1. **Constants aren't regrouped.** `Y = 1 + X + 2` is two `ADDL3`s;
   `T + 2 * X * 4 + X * 1 + 0` is six instructions.
2. **`MOD(X, 8)`** is `DIVL3`, `MULL2`, `SUBL3`, and up to five tests and
   branches, even where X can't be negative. For a power of two it is one
   `BICL3`.
3. **FIXED BINARY(15) never reaches a register.** `I = I + 1` is `CVTWL`,
   `ADDL3`, `CVTLW`, and a loop's test another `CVTWL` and `CMPL`.
4. **Floating values never reach a register.** `S = S + X(I) * Y(I)`
   writes a temporary and reads it back.
5. **An array parameter's element takes four instructions to reach:**
   `MULL3`, `ADDL2` of the origin, `MOVAB @4(AP)[R0],R0`, then `(R0)`.
6. **The static link is loaded at every up-level reference**, twice for
   `TRIED = TRIED + 1`, and an up-level element's address is made with a
   `MOVAB`, though the VAX indexes a displacement from any register.
7. **One register per variable for the whole routine**, six at most, and
   the registers a loop doesn't use go to waste. `stencil` keeps
   `$H9`, `$H11`, and `$H13` in memory beside registers idle in that loop.
8. **Common values only within a block.** `eightq` computes `R + COL`'s
   element four times on one path.
9. **A common value left in memory costs more than it saves:** `ADDL3
   H,J,$C3` then two `MOVL $C3,Rn`.
10. **Tests of what the condition codes already say:** `SUBL3 ...,R7`,
    `TSTL R7`. ABS reads its operand from memory twice.
11. **`J + 1` found in both a subscript and the loop's step** keeps the
    loop from closing with `AOBLEQ`.
12. **A FLOAT or BIT(1) function's value goes through the frame:** `MOVF
    S,$RESULT` then `MOVQ $RESULT,R0`; `INSV` for a bit.
13. **A frame is made even when nothing is left in it**, `SUBL2 #n,SP` on
    each of PCALC's 3.2 million calls.
14. **Constants read from memory** that an instruction can hold: 0.0 and
    the VAX's short floating literals (0.5, 1.0, 4.0).
15. **PLIGRTL's byte loops:** `PLIG$TRANSLATE` and `PLIG$VERIFY` are 5.5%
    of PCALC; the VAX has `MOVTC` and `SPANC`.

# Decisions

1. **What may move or be held** is as Phase 131's Decisions 4 to 6 and the
   author's answers there: a parameter may alias anything it can; ON-units
   see the latest values; storage an AST could reach is never held in a
   register nor read out of a loop.
2. **What an AST could reach is found more exactly.** Phase 131 takes any
   slot passed by reference to a procedure as escaping. A slot passed only
   to internal procedures of the compilation that only load and store
   through that parameter, or pass it on to others that do, can't be
   reached once the call returns: it is *confined*, and only those calls
   touch it. This keeps answer 3's rule and applies it with better
   knowledge.
3. **Regrouping neither adds nor removes a condition.** FIXEDOVERFLOW is
   raised by any intermediate that overflows, so `(X + 1) + 2` may become
   `X + 3`, which overflows exactly when it did (both constants push the
   same way, so the first sum fits whenever the second does). `(X + 5) -
   3` may not become `X + 2` unless X's range is known: for X near the
   largest longword the first form overflows and the second doesn't, and
   a program compiled both ways must raise the same conditions. A
   regrouping is done only where the regrouped form overflows for exactly
   the values the written form does, which the pass proves from the
   operands' ranges (constants, FIXED BINARY(15) loads, MOD by a constant,
   DO variables with constant limits), or in a subscript, which Phase
   131's Decision 6 lets move freely. Floating and decimal expressions
   aren't regrouped, since rounding and truncation make the grouping part
   of the answer; their constant operations are folded only where the
   result is exact.
4. **Live ranges, not variables, get registers.** A variable's uses are
   split into webs (each the stores and loads that can reach one another),
   each web a candidate of its own, colored by an interference graph over
   R0 to R11. What an instruction changes (R0 to R5 for `MOVC3`, R0 and
   R1 for `CALLS`) interferes with what is live across it. The code
   generator's own temporaries take what is free at each statement: the
   allocator tells it which of R0 to R5 hold values there, and it keeps
   to the rest, spilling a part of an expression to the frame when too
   few are left, as it always has past six. A value that must be in
   memory at some statements (one whose address a call is given) keeps
   its frame slot as its home, written before such a statement and read
   back after it, as Phase 131 does around PLIGRTL's calls. The allocator
   is built in steps, each measured: webs in R6 to R11; then R0 to R5;
   then FIXED BINARY(15) and (7) variables, kept as longwords; then
   floating values, D and G in pairs of registers; then addresses (a
   parameter's, the static link) read once from where they stay.
5. **A register must earn its save.** Each of R2 to R11 in the entry mask
   is a write and a read on every call, which matters more than anything
   else in a small procedure. The allocator weighs it.
6. **A program compiled both ways at random** (`TestPLIOptimizerRandom`)
   joins the corpus as a test: a generator writes programs of the shapes
   the passes work on, each run with and without `/OPTIMIZE`, and the two
   must print the same. The corpus alone can't cover the interactions of
   this many passes.
7. **`/DEBUG` with `/OPTIMIZE`**: the debugger's table can say one place
   for a variable, for as long as its routine runs, and the debugger may
   ask at any statement. So with `/DEBUG`'s symbols each variable the
   program declares is one web, live for the whole routine: one register,
   which nothing else is given, as before this phase. (First written
   otherwise: a variable in several registers was to be shown from its
   frame slot, which holds nothing. `TestPLIReach` showed what that looks
   like at the debugger, a variable in use reported as 0.) The compiler's
   temporaries keep their webs, and without `/DEBUG` so does everything:
   compiling with `/DEBUG` changes which registers hold what, not what
   the passes do. A slot the debugger finds another name's place through
   (the address past a member whose size is computed) keeps its frame
   copy written, wherever else its value is held. The author's word on
   it (2026-12-24): a debugger misled by optimized code is the custom on
   a real VAX too; mitigate it where that costs the optimizer nothing,
   and accept the rest. Nothing goes in line with `/DEBUG`'s symbols: the
   debugger steps by calls and names variables by their procedures.
8. **The images written in PL/I** (PCALC, TYPE, WHAT, MOUNT, and
   DISMOUNT) are rebuilt with each subtask that changes the compiler's
   code, so that the tree is always consistent.
9. **A memory reference is one read or write of data**, of any size,
   which is what govax's engine counts (`vm.Memory.Stats`): `@4(AP)` is
   two, `(R0)` one, a register or a constant in the instruction none. A
   `MOVC3` counts a read and a write for each byte, a `CALLS` and its
   `RET` twelve and two more for each register the entry mask saves. The
   instruction stream isn't counted, so a floating constant written as an
   immediate operand costs nothing where one in `$PDATA` costs a read.
   Passes are judged by references first, instructions second, as the
   author asked.
10. **Tracebacks keep their rows.** The corpus holds a traceback to a row
    for each active block, named as VAX-11 PL/I names it (`blktrace`,
    `deeptrace`), with `/OPTIMIZE` as without. A procedure put in line has
    no frame, so inlining (subtask 9) comes with a record of each inlined
    region in the traceback records, from which the traceback writes the
    rows the frames would have given. If that can't be made exact,
    nothing goes in line.
11. **The passes are written to be read** by someone who hasn't written a
    compiler (the author's request, 2026-12-24): each file opens with
    what the optimization is, a PL/I example with the code before and
    after, why it is safe and what it refuses, and its terms are defined
    where they're first used.

# The plan's review (2026-12-24)

The author changed the model the work runs under after subtask 2 and asked
for the plan to be reviewed before going on. What the review measured, and
what it changed:

- **Where PCALC's references go.** PCALC makes 3,366,506 calls in its
  74 million instructions, one every 22. A call and its return are at
  least twelve references, so calls are about a third of PCALC's 198
  million. Of the calls, 1,997,262 (59%) are of a procedure in the same
  compilation, 1,186,633 of one in another module, and 182,611 of the
  run-time libraries. The most called: COMPLEX_VALUE (264,825),
  SCALAR_QUANTITY (177,503), IS_ARRAY (147,720), R_ADD, R_MUL. So the
  cost of a call matters more than the first plan said: block moves that
  make an entry mask save R2 to R5 (`MOVC3 #20` in COMPLEX_VALUE and
  SCALAR_QUANTITY), values returned through the frame, registers saved
  that earn nothing, and, most of all, the calls themselves.
- **Inlining** would take out about a million of those calls. But a
  procedure in line has no frame, and the corpus tests a traceback's rows
  (Decision 10). So it moves to the end, with the record that keeps the
  rows, where it can't hold up or unsettle the passes the author asked
  for by name.
- **Regrouping** was allowed to remove an overflow; it no longer is
  (Decision 3). The measure of fidelity is the same program compiled
  without `/OPTIMIZE`, conditions included.
- **The allocator comes before the passes that feed it** (common values,
  loops), not after: a common value's temporary left in memory costs more
  than computing the value twice (Part A's 9), so those passes can only
  be judged once their temporaries can have registers. It is built in
  steps (Decision 4).
- **Reading reachable storage once in a statement.** The author's answer
  3 of Phase 131 lets a statement read storage an AST could reach once
  ("local CSE within a statement is still allowed"). Phase 131 never used
  it: its common values are of the routine's own slots. `ABS(X)` of a
  parameter reads X three times, through its address each time. Subtask 7
  uses the answer, within one source statement and never across a loop's
  back edge.
- **Lowering's tests inside statements** (`When`, a comparison's
  `Before`) hide control flow from every pass: ABS, MAX, MIN, and MOD
  are written with them. A new first step makes them blocks (subtask 3),
  so each pass sees all of a routine's paths.
- **The draft inliner** written before the review handled a parameter's
  address read as a value wrongly (it gave the argument's first longword).
  It was set aside, to be written again in its subtask.

# Subtasks

1. **Survey**: the kernels, the baseline, this Part A. (done 2026-12-24)
2. **Random programs both ways**: the generator and its test, first, so
   that every later pass is held to it. (done 2026-12-24)
3. **Blocks only, and the cheap forms**: lowering's inner tests made
   blocks; block moves that can't overlap done by `MOVQ` and `MOVL`; a
   BIT function's value returned in R0; floating zeros, short literals,
   and immediates; tests the condition codes make needless; `BLBS` and
   `BLBC`; an index on any base register. (done 2026-12-24)
4. **Expressions**: constants regrouped and folded with ranges,
   identities, MOD's forms, a subscript's constant part moved into the
   displacement. (done 2026-12-24)
5. **What a call can reach**: confined slots. (STATIC variables that no
   routine an AST could be reaches were to be held in registers too. They
   are dropped: the author's answer 3 of Phase 131 names STATIC storage
   among what is never held, and a STATIC variable of an external
   procedure outlives the call, so the next call's ON-units and callees
   see it. A recommendation for the author, not a subtask.) Done after
   the allocator, whose home-and-register form it needs.
6. **The register allocator**, in Decision 4's steps:
   - (a) webs colored over R6 to R11, a register's save weighed. (done
     2026-12-24)
   - (b) R0 to R5, with the code generator told which are busy. (done
     2026-12-24)
   - (c) FIXED BINARY(15) and (7) variables, kept as longwords.
   - (d) floating values, D and G in pairs. (done 2026-12-24)
   - (e) addresses: a parameter's, the static link. (done 2026-12-24,
     before (c) and (d): PCALC's small procedures are mostly uses of
     their parameters)
7. **Common values across blocks**, addresses among them, and reachable
   storage read once in a statement.
8. **Loops**: induction variables of any linear subscript, element
   addresses stepped. (Of this, only an element held in a register
   through its loop, done 2026-12-24: the progress log's last entry.)
9. **Inlining**: small procedures of the compilation and begin blocks,
   with the traceback's record of them (Decision 10). (done 2026-12-24)
10. **PLIGRTL**: the string routines' loops (done 2026-12-24) and the
    stream output path (not done: "Where things stand").
11. **Close-out**: the final table, the manuals, PLAN.md. (done
    2026-12-24, with subtasks 5, 6(c), 7, and 8 not done: "Where things
    stand")

The second round (2026-12-25; the author: "continue working on the
incomplete tasks in the 'where things stand' ... The goal is to try to
complete all optimizer tasks"). Each is one of that list's items:

12. **Words in registers** (subtask 6(c)), and with it **ranges that
    depend on the place**, which let a word's overflow checks go where a
    loop's test bounds the value. (done 2026-12-25)
13. **Confined slots** (subtask 5): a variable passed by reference to a
    procedure that isn't expanded, in a register between the calls.
    (done 2026-12-25)
14. **Common values across blocks** (subtask 7), a temporary's value
    computed into its variable, and which PLIGRTL calls touch a
    variable. (done 2026-12-25)
15. **Loops** (the rest of subtask 8): subscripts stepped with their
    loops, and an element written two ways taken for one. (done
    2026-12-25)
16. **Calls expanded that weren't:** a procedure that makes room on the
    stack within a statement. (done 2026-12-25)
17. **Strings that never change as TRANSLATE's and VERIFY's constants.**
    (done 2026-12-25)
18. **The stream output path** of PLIGRTL (subtask 10's other half).
    (done 2026-12-25)
19. **A `CASEL` whose targets are far.** (done 2026-12-25)
20. **Floating variables whose addresses are given away** (found
    2026-12-25): one printed, read by a GET, or passed to a procedure
    that confines it, in a register between those statements; and a
    PUT or GET statement taken to touch only what its own calls are
    given. (done 2026-12-25)
21. **Close-out again**: the final table, the manuals, PLAN.md. (done
    2026-12-25)

Found since the plan, each a subtask's size or less, done where it fits
(the author, 2026-12-24: "If you find additional optimization
opportunities not mentioned so far, feel free to add them"):

- **A whole variable assigned to another in pieces.** (done 2026-12-24)
  *Programming in
  VAX-11 PL/I* says of an assignment of one structure, array, or
  character-string variable to another that their storage "must not
  overlap" (its chapter on assignment; "unless the arrays are identical",
  it says of arrays once). Subtask 3 moves in `MOVQ`s and `MOVL`s only
  what it can prove apart; `Q.S = V` between two parameters is still
  `MOVC3 #20`, 40 references by Decision 9 and R2 to R5 saved by every
  call of the routine. SCALAR_QUANTITY, PCALC's costliest routine by
  references (9.5%), is that statement and three stores.
- **A value computed into a temporary and then assigned** (`$T4 =
  cvt($P1)`, `K = $T4`, each GET LIST item) computed into the variable.
- **Which PLIGRTL calls touch a variable.** Every PLIGRTL call is taken
  to read every variable any of them is given, and to store into each a
  GET could: a variable printed once is written to the frame before, and
  read back after, calls that never see it.

# Progress log

- **2026-12-24:** Planned. Subtask 1: ten kernels written, their expected
  values computed in Python before their output was compared, and all ten
  agreed. PCALC profiled by routine. The kernels join
  `TestPLIPrograms`.
- **2026-12-24, subtask 2:** `TestPLIOptimizerRandom`
  (`internal/console/plirandom_test.go`): programs of loops, subscripts,
  aliased parameters, up-level variables, ON-units, and GOTOs, a value's
  bound kept as it is written so nothing overflows but where it's meant
  to. 64 run in a plain `go test` (2 seconds); `GOVAX_PLI_RANDOM=1600` runs
  that many in 30. Phase 131's optimizer passes 1,600.
- **2026-12-24, the review** (above): the subtasks reordered, Decisions 3
  and 4 rewritten, Decisions 9 to 11 added.
- **2026-12-24, how it is measured.** govax's counters also count a page
  table entry's read on a translation miss, and count a quadword that
  crosses a page as eight reads, both of which change with where the code
  and data happen to lie, by more than a pass gains. The scratch clone
  that measures (Phase 84's hook, `testdata/opt205/measure`) leaves page
  table reads out and counts any access once. The baseline again, by
  that count: the seventeen kernels together 8,473,689 instructions and
  12,748,845 references; PCALC 74,393,117 and 193,331,530.
- **2026-12-24, subtask 3.** Each step against the baseline, kernels and
  PCALC (instructions, references):

  | Step | Kernels | PCALC |
  |---|---|---|
  | `flatten` (`opt/flatten.go`) and the addressing forms (`codegen`'s `placeOptimized`) | -4.1%, -1.6% | -0.2%, -0.1% |
  | facts carried across blocks (`forward.go`'s `forwardFacts`) | -6.7%, -4.7% | -0.5%, -0.7% |
  | `moves` (`opt/moves.go`), pieces and fills in `codegen` | -6.7%, -4.7% | +0.8%, -7.7% |
  | floating zeros and short literals; `tests` (`opt/tests.go`) | -7.3%, -4.9% | -2.0%, -11.5% |
  | a BIT function's value in R0 (`linkage.go`) | -7.3%, -4.9% | -3.0%, -12.8% |

  - **Flattening** alone moved nothing, as it should; it lost forwarding
    some constants, which a `When` used to sit beside in one block, so
    forwarding was made to work across blocks, by a dataflow over the
    graph. A copy is carried across a block only if what it copies could
    itself be in a register: `nested`'s loop limit, copied from a variable
    a nested procedure reads, would otherwise be read from memory on each
    trip.
  - **The addressing forms**: a place's base may be a displacement from
    any register, with an index on it, so an element of a parameter's
    array or of an outer block's is one operand (`fmatrix` -33%
    instructions, `eightq` -21%). A statement may now hold more registers
    at once than before (`ADDL3 T-4(R2)[R3],J(R4),T-4(R0)[R1]`), which
    costs a save of R2 to R4 in a small procedure: `recurse`'s references
    are up 0.7%. The static link loaded three times there is the
    allocator's to mend (subtask 6).
  - **Moves.** PCALC's values are structures of 20 and 32 bytes copied
    whole. `MOVC3` reads and writes a byte at a time and made COMPLEX_VALUE
    and SCALAR_QUANTITY, called 440,000 times, save R2 to R5. Up to 64
    bytes now go by `MOVQ` and `MOVL` where the two can't overlap, and a
    character constant is padded when compiling.
  - **`tests`** is PL/I's own instruction pass, between macgen's two,
    which FORTRAN shares and which are unchanged.
  - **Not done:** the status an internal procedure returns in R0, which no
    caller reads (an instruction a call); a floating constant with no
    short literal as an immediate (MACRO would have to convert the same
    decimal text to the same bits everywhere).
  - **Tests:** `TestFlatten`, `TestForwardAcrossBlocks`, `TestMoves`,
    `TestFloatLiterals`, `TestTests`; the corpus, modules, PCALC, and
    1,600 random programs both ways; `go test ./...`, which found
    `TestPLI137Oracle`'s addresses (Where things stand). The images
    written in PL/I are rebuilt.
- **2026-12-24, subtask 4.** Against the baseline: the kernels -10.2%
  instructions and -7.2% references (`stencil` -32.6% and -31.6%,
  `reassoc` -34.4% and -7.6%, `hashtab` -19.8% and -12.0%); the corpus
  -1.4% and -1.8%; PCALC -3.8% and -12.8%.
  - **`simplify`** (`opt/simplify.go`) folds constant operations, drops
    identities, and gathers a sum's or a product's constants. Each rule
    is marked exact (the new form overflows for exactly the old form's
    values) or by range (it first proves the operations it removes or
    adds can't overflow): Decision 3. A place's index is split freely
    into what varies and a constant, which goes into the displacement;
    `stencil`'s five subscripts of one element's neighbours are five
    displacements on one index. Tests that ranges settle become jumps.
  - **Ranges** (`opt/ranges.go`): an interval for each value, from
    constants, widths, bit fields, masks, and arithmetic, and for each
    variable from everything stored into it, worked out together with
    widening. They are of webs, not slots (below), and a web that may be
    read before it is stored has none.
  - **Webs** (`opt/webs.go`), a slot's separate lives, by reaching
    definitions and union-find. Lowering reuses one temporary for
    unrelated values, and a range over the slot said nothing: `MOD(K * 7,
    13)` kept its test for a negative remainder because the same slot had
    held a call's result. The pass that gives each web of a temporary its
    own slot (`Split`) is written and tested but not in the pass list:
    Phase 131's allocator gives a register to a slot for the whole
    routine, so eight webs want eight registers where one slot wanted one
    (`arrays` +20,000 instructions). It goes in with subtask 6's
    allocator, which is built on webs.
  - **MOD by a power of two** is a mask, in lowering; any other MOD of a
    value that can't be negative loses its correction, by ranges.
  - **A BY loop's step and test** are left whole though the step's range
    settles half the test: the code generator makes the whole shape one
    `ACBL` (`sieve` was +32% without this).
  - **Found on the way:**
    - Phase 131's common-subexpression pass chose between two
      computations of one size by their keys, which had the slots'
      addresses in the compiler's own memory (`%p`), so the same program
      could compile to different code from run to run
      (`TestCommonSubexpressionsSameEveryTime` had only constants'
      keys). The keys name a slot by its place now.
    - `ir.Check` held a string of a run-time length to its longest at a
      place without an index; as lowered such a place always had one.
      Only its start is checked.
    - The run-time library's reads of a slot are told from its stores
      (`Summary.rtlWritten`): a variable a PUT statement prints still
      holds only what the program stored.
  - **`TestGet190Oracle`** failed in the full run, and alone, on its
    reads' times: the host was going to sleep while the test waited
    (FLAKY-TESTS.md). Full runs are under `caffeinate -i` from here on.
  - **Tests:** `TestSimplifyConstants`, `TestSimplifySubscripts`,
    `TestSimplifyMod`, `TestRanges`, `TestWebs`, `TestSplit`; the corpus
    and 1,600 random programs both ways; `go test ./...`.
- **2026-12-24, subtask 6(a): live ranges colored, R6 to R11.** Against
  the baseline: the kernels -10.8% instructions and -7.8% references
  (`stencil` -36.3% and -48.8%, `reassoc` -34.4% and -22.7%, `hashtab`
  -24.2% and -17.4%, `sorting` -18.0% and -7.5%); the corpus -1.5% and
  -2.1%; PCALC -4.6% and -13.8% (70,943,622 instructions, 166,723,706
  references).
  - **`registers.go` is new.** A candidate slot's *webs* (subtask 4's)
    are what get registers. Liveness says which webs hold a wanted value
    at each statement; two that do at once *interfere* and need different
    registers; the registers are given by Chaitin's and Briggs's
    coloring (set aside the webs sure of a register, then the cheapest
    to leave out, and take them back last first). A copy between two
    webs is a hint to give both one register, which makes the copy
    nothing. A web live where an unwind comes in (a block a non-local
    GOTO reaches) is taken to be live everywhere. A slot PLIGRTL is
    given the address of keeps its frame slot as its home, written
    before a call that may read it and read back after one that may
    store it.
  - **A register earns its save** (Decision 5): each use in a register is
    weighed 2 (one reference saved), eight times that for each loop it
    is in, a home's store or load 3, and a register whose webs together
    save no more than 8 is given back. A statement's every read of a
    variable counts (first written, one per statement: four subscripts
    of J counted as one).
  - **`Split`** stays out of the pass list: the allocator works on webs
    itself.
  - **What the kernels say.** Most kernels' references hardly moved in
    this step, because Phase 131 already had their loops' variables in
    registers; `sieve`, `eightq`, `editing`, `tokens`, and `interest`
    are within 0.3% of the baseline's references. What is left in them
    is calls and their saves, array elements, floating values, and
    PLIGRTL. PCALC's two costliest routines by references are
    SCALAR_QUANTITY (15.9 million, about 80 a call) and EVALUATE_FRAME
    (15.2 million): the first is four statements, one a `MOVC3 #20`
    between two parameters. The subtasks' "found since the plan" list
    came of this.
  - **`/DEBUG`** (Decision 7, rewritten): `TestPLIReach` failed, the
    debugger reading a sized member's place from a register that held
    something else by then, and a variable in two registers from its
    frame slot, which held nothing. With `/DEBUG`'s symbols a declared
    variable is one web live everywhere (`webSet.join`,
    `ir.Program.DebugSymbols`), and a slot the debugger finds a place
    through keeps its frame copy written (`Summary.debugged`).
  - **Found on the way:**
    - **The code generator's count of registers was wrong three ways.**
      It keeps an expression within R0 to R5 by counting, before writing
      any code, how many registers the expression will hold at once, and
      computing a part into the frame first if that is over six. The
      count (Sethi and Ullman's) supposes an operand holds one register
      or none. (1) Subtask 3's operands with a base and an index in two
      registers (`T.X-4(R1)[R2]`) hold two: a statement of seven
      up-level array elements panicked, "out of registers". (2) From
      before this phase, a member through a pointer (`P->M`) holds a
      register the count left out: a balanced tree of 64 of them would
      have panicked. (3) From before this phase, a subscript nested
      seven deep in up-level arrays left its innermost part no registers
      at all, and the loop that spills until a value fits never ended:
      the compiler hung, with and without `/OPTIMIZE` (the phase's first
      commit does, on `TestRegistersFit`'s second program). `codegen/fit.go` is the
      accounting now, in one place: what an operand *holds* and the
      *peak* while it is made, each case following the function that
      writes the code; the old count is kept to order an operation's
      operands, so `/NOOPTIMIZE`'s code is the same instruction for
      instruction (the goldens and `TestPLI137Oracle` hold it); every
      statement asks for registers by how many are free
      (`routineGen.room`), not by a constant; a part left fewer than two
      is spilled whole (`sub`); and an instruction with several memory
      operands narrows each to one register where the later ones would
      be short (`at`, `single`). `codegen.VerifyRegisters`, which the
      tests set, checks every operand the code generator makes against
      the count. `TestRegistersFit` has the statements;
      `TestPLIOptimizerRandom` writes deep expressions now, two a
      program.
    - **A routine longer than 32,767 bytes didn't compile**, in PL/I or
      FORTRAN, with or without `/OPTIMIZE`: a `BRW` from one end of its
      longest loop or IF to the other doesn't reach, and MACRO said so
      (`BRANCHRANGE`, reported as COMPILERBUG). The random programs'
      deep expressions made one. `macgen.Far` makes a `JMP` of each `BRW`
      that might not reach, by the passes' upper bounds, in a routine
      over that length and no other, before `macgen.Branches`.
      `TestFar`, both code generators' `TestFarBranches`, and
      `TestFarBranchesOptimized`. A `CASEL`'s table is left (Where
      things stand).
    - `TestPLIOptimizerRandom` printed nothing of a compilation that
      failed (the command's error is only that it failed; its messages
      were in the buffer). It prints them.
  - **Tests:** `TestRegistersShared`, `TestRegistersEarnTheirSave`,
    `TestRegistersForTheDebugger`, and those above; the corpus and
    1,600 random programs both ways, every compilation with the
    register check on; `go test ./...` under `caffeinate -i`. The images
    written in PL/I are rebuilt.
- **2026-12-24, a whole variable assigned to another** (the subtasks'
  "found since the plan"). Against the baseline: PCALC -1.9% instructions
  and -30.0% references (135,301,491; it was -13.8%); the corpus -1.5%
  and -2.1%; the kernels unchanged.
  - Lowering marks the move of a structure assigned to a structure, an
    array's element to the other array's, and one fixed-length string
    variable to another (`ir.Move.Whole`), and the code generator copies
    one of up to 64 bytes in `MOVQ`s and `MOVL`s, as it does a move
    subtask 3 proved apart. The manual's rule is the license: such
    variables' storage "must not overlap", and pieces going up from the
    lowest address are right for the one overlap it allows, a variable
    assigned to itself. A string assigned an expression's value
    (`S = SUBSTR(S, 2)`) is still `MOVC3` or `MOVC5`.
  - PCALC's instructions rose (it was -4.6%): a `MOVC3 #20` is one
    instruction and its pieces three, with the addresses loaded first.
    By Decision 9 the references decide, and the routines that held a
    `MOVC3` no longer save R2 to R5 on every call: SCALAR_QUANTITY went
    from 15.9 million references to 5.4 million.
  - **Tests:** `TestMoves`, rewritten for the rule; the corpus and 1,600
    random programs both ways; `go test ./...`. The images written in
    PL/I are rebuilt.
- **2026-12-24, subtask 6(b): the scratch registers.** Against the
  baseline: the kernels -11.1% instructions and -8.3% references
  (`reassoc` -34.4% and -52.9%, `hashtab` -26.8% and -22.4%, `nested`
  -22.3% and -6.6%, `recurse` -5.6% and -3.7%, which had been +0.7%); the
  corpus -1.4% and -2.0%; PCALC -3.2% and -31.3% (72,035,690
  instructions, 132,862,465 references).
  - **Webs in R0 to R5.** R0 and R1 are never saved, so a value that
    isn't needed across a call lives there for nothing: a small
    function's variable is computed in R0 and returned where it is, with
    no frame traffic and an empty entry mask. R2 to R5 are as good as R6
    to R11, and free in a routine that saves them anyway.
  - **How the two share them** (`codegen/scratch.go`, and the
    allocator's "The scratch registers"). The allocator has the code
    generator write the routine once beforehand and say of each
    statement how many registers its own values need and which its
    instructions change by themselves (`codegen.Survey`; the code is
    thrown away), so no second description of the code generator's
    choices has to be kept true. A web busy at a statement can't have a
    register the statement changes; the webs in scratch registers and
    the statement's need must fit in the six; and since the code
    generator takes the lowest free register, a web that would push a
    statement's values up into a register the entry mask doesn't have is
    charged for it. The allocator leaves the code generator each
    statement's busy registers (`ir.Routine.Held`).
  - **A call's result stays in R0** when nothing else needs R0 before
    its use: `TSTL R0` after `CALLS`, with no move.
  - **Copies are coalesced** before coloring (Briggs's conservative
    test): the two webs of `X = T` are one, with both webs' constraints,
    where coloring alone often gave the first a register the second
    couldn't have.
  - **A function's longword value is received as a longword**
    (`lowercall.go`, under `/OPTIMIZE`): it was stored as the quadword of
    R0 and R1 in the frame and read back, once for each use.
  - **A slot is a register cell by `ir.Slot.InRegister`**, not by a
    register number that isn't 0, so that R0 can be one.
  - **Checks.** `codegen.VerifyRegisters` reads each statement's
    instructions back and panics at one that changes a register the
    allocator said must come through the statement (`ir.Hold.Kept`). And
    once, in the measuring clone (`testdata/opt205/measure`): every
    `CALLS` in the kernels, the corpus, and PCALC's run was remembered
    with R2 to R11 and compared at its `RET`. Nothing a compiled program
    calls, PLIGRTL's routines among them, gives back a changed register,
    but for the three routines that return a complex value in R0 to R3
    (`OTS$DIVCD_R3` and its kind), which the code generator already
    counts as changing R2 and R3.
  - **Found on the way:** a statement that assigns a LABEL value, or goes
    to one, kept the register it reached the value through for the rest
    of the routine, with or without `/OPTIMIZE`: the seventh such
    statement of a procedure found none left, and the compiler stopped
    ("out of registers"). They give it back (`TestLabelRegisters`).
    `codegen`'s golden `gotos.mar` changed with it: the statements after
    a label assignment use R0 where they used R1.
  - **Tests:** `TestRegistersScratch`, `TestLongResults`,
    `TestLabelRegisters`, the earlier allocator tests rewritten for free
    registers; `unwindreg` joins the corpus (a non-local GOTO back into a
    block with values in registers); the corpus and 1,600 random
    programs both ways; `go test ./...`. The images written in PL/I are
    rebuilt.
- **2026-12-24, how it is measured, again.** REAL_VALUE's code didn't
  change with subtask 6(e) and its references rose by one a call. The
  engine reads the instruction stream through a window on the current
  page, and each time execution enters another page the first read goes
  through the counted path: one "reference" for every call into, and
  return to, code on another page, about 8 million of PCALC's 193
  million, moving whenever a routine before it grows or shrinks. The
  measuring clone leaves those out too (`measure205.patch`, with a
  per-instruction listing of the routines `SURVEY_ROUTINE` names, which
  is how this was found). Everything measured again by the new count,
  against the baseline (instructions, references):

  | Step | Kernels | Corpus | PCALC |
  |---|---|---|---|
  | The baseline | 8,473,689, 12,271,987 | 1,510,193, 4,222,473 | 74,393,117, 185,443,272 |
  | 3, blocks and cheap forms | -7.3%, -5.0% | -0.9%, -1.9% | -3.0%, -12.7% |
  | 4, expressions | -10.2%, -7.3% | -1.4%, -1.9% | -3.8%, -12.7% |
  | 6(a), live ranges | -10.8%, -8.0% | -1.5%, -2.2% | -4.6%, -13.7% |
  | whole variables in pieces | -10.8%, -8.0% | -1.5%, -2.2% | -1.9%, -30.7% |
  | 6(b), scratch registers | -11.1%, -8.5% | -1.5%, -2.3% | -3.2%, -31.9% |
  | 6(e), addresses | -12.0%, -9.3% | -2.1%, -2.5% | -3.1%, -34.1% |
  | 6(d), floating values | -11.6%, -10.1% | -2.2%, -3.5% | -4.8%, -37.2% |
  | 9, calls expanded in line | -12.7%, -12.4% | -2.6%, -3.6% | -14.8%, -51.1% |
  | 10, string tables | -13.4%, -13.3% | -3.0%, -3.8% | -16.4%, -53.6% |
  | 8, elements held in loops | -13.4%, -14.3% | -3.0%, -4.2% | -16.4%, -53.6% |

  (The corpus is 159 programs now, `unwindreg` among them.) The earlier
  entries' figures are by the count of their day.
- **2026-12-24, subtask 6(e): addresses in registers.** PCALC is
  72,067,887 instructions and 122,137,590 references; `eightq` -53.0%
  and -32.9%, `fmatrix` -50.6% and -23.6%, `nested` -23.2% and -8.2%.
  - **A parameter's address** (`registers.go`'s "Addresses"). After
    Phase 131's linkage pass a parameter is the argument list's longword,
    and each use reads it and then what it points to. The web of those
    reads has no store; if it gets a register the allocator loads it at
    the routine's entry, and if not, nothing changes, which is why it is
    done in the allocator and not by a statement added beforehand. A
    parameter must be used three times, or in a loop: at two uses the
    load's instruction buys one reference, and PCALC came out worse on
    both counts (procedures that return early pay for loads they don't
    use).
  - **The static link** stays in a register, often R1, where it arrived.
    Its frame copy is written only where something reads it: a routine
    nested deeper that reaches past this one, an ON-unit's built-ins.
    The code generator reaches another frame through a register cell
    without copying it.
  - **The survey supposes likely webs are in registers**
    (`allocator.survey`): a store through a parameter needs a register
    for the address only if the address isn't in one, and the count
    taken before any register was given out charged the address's own
    register for pushing that need into R2.
  - **Webs live at the routine's entry interfere with each other.** They
    have no store to draw the interference at; two parameters' addresses
    were given one register (the corpus's `args` printed 10 for 6).
    Before this step such webs were only variables read before being
    set, whose values are whatever was there.
  - **Tests:** `TestRegistersAddresses`, `TestLinkage` for the link in
    R1; the corpus and 1,600 random programs both ways; the saved
    registers checked again over the kernels, the corpus, and PCALC;
    `go test ./...`. The images written in PL/I are rebuilt.
- **2026-12-24, subtask 6(d): floating values in registers.** Against
  the baseline: the kernels -11.6% instructions and -10.1% references
  (`newton` -12.9% and -85.5%, `fmatrix` -37.9% and -61.6%); the corpus
  -2.2% and -3.5%; PCALC -4.8% and -37.2% (70,846,586 instructions,
  116,373,274 references).
  - **A floating slot is a candidate** (`floatCandidates`) if every
    reference to it is a floating operand of its whole size and one
    format: FLOAT BINARY(24) in one register, FLOAT BINARY(53) in two
    side by side. A web has a width, and coloring asks everything of
    both registers (`units`): what a neighbor has, what is forbidden,
    what the statements' own values need, what the entry mask gains.
  - **Values that arrive in R0 and R1** stay there: a function's, a
    mathematical routine's, a power's. A function's own floating value
    is computed in R0 and R1 and returned with no move.
  - **A mathematical routine's arguments** are passed by reference, so a
    value given to one has its frame slot written before the call, as a
    PLIGRTL call's have; it is a candidate all the same (first written
    without: a loop's sum passed to SQRT once after the loop stayed in
    memory throughout).
  - **The pass's own copies are of bits** (`MOVL`, `MOVQ`), since a
    floating move faults on a variable never set. A floating value moved
    to its own register, which a coalesced copy is, is taken out only
    just after the floating instruction that made it (`tests.go`).
  - **With `/DEBUG`'s symbols** declared floating variables stay in the
    frame: the debugger's table knows longwords in registers.
  - **Tests:** `TestRegistersFloats`; the corpus and 1,600 random
    programs both ways; the saved registers checked again; `go test
    ./...` (the multiuser tests by themselves first, the host being a
    smaller one today). The images written in PL/I are rebuilt.
- **2026-12-24, subtask 9: calls expanded in line.** Against the
  baseline: the kernels -12.7% instructions and -12.4% references
  (`nested` -43.5% and -77.6%, `hashtab` -34.9% and -43.6%, `sorting`
  -22.9% and -16.3%, `stencil` -36.3% and -53.2%, `fmatrix` -51.5% and
  -70.9%); the corpus -2.6% and -3.6%; PCALC -14.8% and -51.1%
  (63,383,671 instructions, 90,628,128 references; its code 221,183
  bytes, from 161,279).
  - **The pass** (`opt/inline.go`, whose opening comment is the full
    account) works on the whole program, after rotate and flatten and
    before everything else, callees first. A call is replaced by a copy
    of the callee's blocks, its slots new slots of the caller's frame,
    its constants copied once for each caller. The entry code's save of
    the static link goes, every read of it the link the call passed
    (the caller's own frame pointer, where the caller is the block the
    callee is declared in: an outer block's variable is then the
    caller's own). Each RETURN is a jump to what followed the call, the
    function's value in the place the call wanted it, which stands for
    the callee's result slot unless an argument names it.
  - **A parameter becomes its argument** where the argument is a place
    that stays put (a variable, a temporary, a STATIC, an outer block's
    variable, the caller's own parameter passed on): then nothing takes
    the variable's address, and it can have a register. An element
    chosen by a subscript is found once into the parameter's slot, as a
    call finds it, since the callee may change the subscript. An
    external procedure of the same file keeps every parameter an
    address: the caller's declaration of it needn't agree with it.
  - **The copier works by reflection.** A copy that missed one field of
    one statement type would leave copied code storing into the
    callee's frame; by reflection every field is copied, of statement
    types not yet written too. It is also how the pass looks through
    code.
  - **Each expansion is checked** (`ir.Check`) and undone if it left
    the caller incorrect: tried again with every parameter an address
    and the value copied, then left a call. None of PCALC's 574 needed
    the second try.
  - **What is expanded:** a routine of 64 statements or fewer, at every
    call; an internal one of up to 600 at its only call, the original
    then taken out, as is any internal routine whose every call was
    expanded (45 of PCALC's). 40 was the first limit: 64 took PCALC from
    -47.0% of the baseline's references to -51.2%, with COMPLEX_VALUE,
    R_ADD, and R_DIV, called 400,000 times; 100 and 160 added 0.1 and
    0.9 points more for 5% and 14% more code. PCALC's procedures are
    external ones, several to a file, so the single-call rule finds
    little there.
  - **What isn't** (`examine`, `refusal`): the main procedure, ON-units,
    procedures with ENTRY or ON statements, with blocks of their own
    still called, that make room on the stack, that make or go through
    LABEL values or leave by a GOTO, or whose OPTIONS(UNDERFLOW) differs
    from the caller's; calls through ENTRY variables; a routine into
    itself. Nothing under `/DEBUG`. And nothing in a program that can
    see frames: one that uses ONARGSLIST (the corpus's `oncode` prints
    "depth 1: one call away from its establisher", which an expanded
    DIVIDE would make depth 0) or calls LIB$ESTABLISH or LIB$REVERT
    (`handlers`: a begin block's LIB$ESTABLISH, expanded, replaced the
    main procedure's own handler, and its ON-units stopped working).
  - **Tracebacks keep their rows** (Decision 10, made exact). Each copied
    block says whose code it is and for the call on which line
    (`ir.Block.Inline`, nested where a copy holds a copy); the code
    generator brackets each stretch with two comments
    (`dbgtable.InlineBegin`, `InlineEnd`); govax's MACRO writes each as
    a routine begin record of the kind for a routine entered without a
    call, named `NAME%INLINE%line` and `%ENDINLINE`
    (`asm/compilerline.go`); the debug symbol reader takes them back out
    of the routines and keeps the stretches (`dbgsym/inline.go`); and
    the traceback shows a PC in one as the callee's row at its own line
    and then a row for each call that was expanded, at the call's line,
    with the same PC (`TraceName.Callers`). `blktrace` and `deeptrace`
    print the same rows both ways. Source lines' text is still written
    once: a copied line's mark is only its number (`ir.Line.Inlined`).
    A reader that knows nothing of the records sees routines with odd
    names; VMS's own tools haven't been shown them (a case for round 4).
  - **Found on the way, four bugs,** fixing each of which the author's
    word of 2026-12-24 put in scope (two older than the phase, two of
    its own making).
    1. **PLIGRTL lost a GOTO out of an ON-unit to a label of the block
       the condition was raised in** (before this phase, with or
       without `/OPTIMIZE`):

           ON ZERODIVIDE GOTO RECOVER;
           I = 1 / N;
           PUT SKIP LIST('not reached');     /* was reached */
           RECOVER:

       PLIG$$UNWIND_TO asked `$UNWIND` for a depth of 0, and for that
       depth "no unwind occurs and $UNWIND returns a successful
       condition value" (the System Services manual), new PC or not:
       the handler returned and the program went on after the divide.
       The random programs' ON-units all end in such a GOTO, and both
       builds went wrong alike, so the comparison passed; `nonlocal`'s
       case falls into its label anyway. Expanding a begin block made
       its conditions the procedure's own, depth 0 where they had been
       depth 1, and the two builds parted. Now, at depth 0, PLIGRTL
       makes the condition go on at the label: an exception's PC in the
       signal array is the label, and a call of LIB$SIGNAL returns to it
       (`plirtl_condition.mar`'s HERE; "Where things stand" has what is
       unconfirmed). `testdata/pli/ongoto.pli` holds eight such GOTOs;
       before the fix it printed "not reached" six times.
    2. **The register allocator could leave a statement no register**
       (this phase's, subtask 6(e)'s survey): "codegen: out of
       registers", one random program in 1,600 once procedures were
       expanded. What a statement needs is asked with likely webs
       written as registers; a web that then got none (or got one and
       lost it for not earning its save) left the answer too low, and
       an answer of "none" let webs take all six scratch registers
       across the statement. `settle`, after the coloring, takes a
       scratch register back from the web that saves least wherever a
       statement touching such a web has fewer than two free
       (`TestRegistersSettle`, with the program). The message now names
       the statement.
    3. **Lowering uses one value node in several statements, and the
       register allocator rewrote one in place** (this phase's
       allocator met lowering's habit): ABS's operand is one node in
       the test, the negation, and the use, and rewriting the
       negation's read to the first life's register changed the use's
       read with it, which belonged to the second life. One random
       program in 4,800, and HEAD's compiler had it too. Every
       statement now gets value trees of its own before the passes run
       and again before the allocator (`opt/unshare.go`, `TestUnshare`).
    4. **An address read out of a descriptor wasn't known to be in
       use** (new with expansion; a PCALC module's test driver, PPARSE,
       printed a line short and then took an access violation). A
       function of a VARYING value is given a descriptor of the place
       for it, which the caller builds in its frame. The storage
       analysis counts an address put in a descriptor as taken only
       where the descriptor is handed to a call. Expanded, the function's
       code reads the address out of the caller's descriptor itself and
       stores through it, and with no call left the analysis took the
       place for private: a length read before the store was used after
       it. A descriptor the routine's own statements read, or whose
       address it keeps, now gives its addresses away as one passed to a
       call does (`effects.go`'s `read`, `Summarize`).
  - **The corpus is 161 programs:** `ongoto`, and `inlined`, fifteen
    ways an expanded call could differ from a call (an argument changed,
    an element chosen at the call, a parameter and its variable as one
    storage, parameters passed on, copies, functions of each kind,
    begin blocks left by RETURN, INITIAL at each call, recursion, an
    external procedure).
  - **Tests:** `TestInline`, `TestInlineArguments`, `TestInlineRefusals`,
    `TestInlineSizes`, `TestInlineKeepsWholeRoutines`, `TestInlineMarks`,
    `TestInlineDescriptors`, `TestCopier`; `TestPLIInlineRecords` (asm), `TestInlines` and
    `TestTraceNameInlined` (dbgsym), `TestTracebackDump_inlined`
    (corevms), `TestInlineMarks` (dbgtable); 4,800 random programs both
    ways; the saved registers checked again; `go test ./...` (the
    multiuser tests first, by themselves). PLIGRTL (no new entry) and
    the images written in PL/I are rebuilt.
- **2026-12-24, subtask 10: TRANSLATE's, SEARCH's, and VERIFY's
  tables.** Against the baseline: the kernels -13.4% and -13.3%
  (`tokens` -49.1% and -54.5%); the corpus -3.0% and -3.8%; PCALC -16.4%
  and -53.6% (62,226,879 instructions, 86,009,924 references).
  - **What they cost.** PLIGRTL does the three with `MOVTC`, `SCANC`,
    and `SPANC`, through a table of 256 bytes that it built at every
    call: TRANSLATE's by a loop of 512 instructions, before anything was
    translated.
  - **The table made when compiling** (`ir/lowerstringfns.go`). Where
    the arguments that decide it are character constants, lowering
    makes the table under `/OPTIMIZE`, by the functions' own definition
    (`internal/pli/strfn`), and calls one of three new entries with its
    address: `PLIG$TRANSLATE_T`, `PLIG$SEARCH_T`, `PLIG$VERIFY_T` (696 to
    712; GSMATCH 1,47). Each is the table instruction and little else.
  - **The routines' own tables** are filled a quadword at a time, with
    no loop: TRANSLATE's from a table of the 256 codes in order (34
    instructions for 512, 64 references for 256), SEARCH's and VERIFY's
    cleared by 32 `CLRQ`s where a `MOVC5` wrote 256 bytes (31
    instructions more, 224 references fewer: references come first,
    Decision 9).
  - **The position functions only read** (`onlyReads`): a variable
    given to INDEX, SEARCH, VERIFY, or TALLY isn't read back from its
    home afterwards.
  - **Tests:** `TestStringTables`; the corpus's string programs both
    ways; 1,600 random programs; `go test ./...`. PLIGRTL (three new
    entries) and the images written in PL/I are rebuilt; PLI-MANUAL.md's
    and PLI-INTERNALS.md's tables of the entries have them.
- **2026-12-24, subtask 8, in part: an element held through its loop**
  (after the close-out, there being room for one more; the documents are
  brought up to it). `matmul` is -47.4% of the baseline's references
  (it had been -1.2%), the kernels -13.4% instructions and -14.3%
  references; PCALC is unchanged.
  - **The pass** (`opt/elements.go`, "loop elements", before the
    register allocator). `C(I, J) = C(I, J) + A(I, K) * B(K, J)` reads
    and writes one element on every trip of the K loop. The element is
    loaded into a new temporary in a preheader, every access in the loop
    becomes the temporary's, and a block on each edge out of the loop
    stores it back; the allocator gives the temporary a register.
    Innermost loops first; what a loop leaves at its edges is an access
    for the loop around it.
  - **When:** every mention of the slot in the loop is one element,
    written one way, a longword or a floating value; the subscript's
    slots unchanged in the loop; nothing else in the loop able to touch
    the slot (`Storage.Touches`); the slot's address not taken, not
    reached by a nested routine, not ON-visible; an access on every
    trip; no block of the routine a non-local GOTO comes into. A
    floating element is moved by floating moves, so that its temporary
    can have a register, and so only where the loop reads it on every
    trip (the load would otherwise fault on an element never set, where
    the program wouldn't). Nothing under `/DEBUG`.
  - **Tests:** `TestLoopElements`, `TestLoopElementsRefusals`; the
    corpus's new `held.pli`, ten ways it could go wrong, each with the
    value the loop must leave; 4,800 random programs both ways; `go test
    ./...`. The images written in PL/I are rebuilt.
- **2026-12-25, subtask 12: words in registers, and ranges by place.**
  `sorting` is -47.2% instructions and -47.8% references of the baseline
  (it had been -22.9% and -16.3%); the kernels -14.1% and -14.8%; the
  corpus and PCALC are unchanged (PCALC's words are the lengths of
  VARYING strings, parameters, and members of structures, none of which
  is a variable of a frame).
  - **The pass** (`opt/words.go`, "words", the first after calls are
    expanded). A FIXED BINARY(15) or (7) variable that nothing but whole
    reads and stores touches gets a longword slot, which always holds
    the word's value sign-extended. A read is the longword. A store
    keeps its conversion to the word, so that FIXEDOVERFLOW is raised as
    before, and widens the result: `CVTLW x,R0`, `CVTWL R0,Rn`. From
    there the variable is a longword like any other: the register
    allocator, the range analysis, and the loop passes see it.
  - **When:** the allocator's own test of a longword (every use a whole
    read or store, the address not taken, not reached by a nested
    routine or an ON-unit), and besides: PLIGRTL doesn't store through
    its address (a GET's target would get a word, the upper half left
    stale); no path reads it before a statement assigns it (two bytes of
    storage are always a word's value, four needn't be; `unassigned`, a
    must-be-assigned analysis); and with `/DEBUG`, only the compiler's
    temporaries (a DEPOSIT would change the low word alone).
  - **Ranges by place** (`opt/flowranges.go`). The ranges of Phase 131
    and subtask 4 are one per web, everything stored into it, which says
    of a loop's counter only "1 or more". Now each block has a range for
    each variable at its top, an assignment changes it, and each way out
    of a test learns what the test says: in `DO I = 1 TO 500`'s body, I
    is 1 to 500. Found by rounds that widen, an end that keeps moving
    jumping to the next of the values the variable is compared with (its
    marks), then two rounds that narrow. A read's range is the web's and
    the place's both. `simplify` takes `cvt.L(cvt.W(x))` for `x` where
    x's range fits the word, so `I = I + 1` in a loop to a constant is
    `INCL` again, and with its test `AOBLEQ`.
  - **What else the ranges found:** tests a loop's bounds settle (`IF I
    > 50` in a loop to 10) go with their code; `stencil` -8.4% of its
    references and `reassoc` -18.2% since the last entry, from constants
    regrouped where a subscript's range now shows no overflow.
    `TestLoopInvariants`' guarded division was such a test, and now
    tests `I > 5`.
  - **Unconfirmed, and accepted:** after a FIXEDOVERFLOW at a store into
    a word, an ON-unit that leaves by GOTO finds the variable with its
    old value where `/NOOPTIMIZE` leaves the low 16 bits (the trap is
    taken at the check, before the widening). PL/I says the value is
    undefined; an ON-unit that returns finds the same value both ways
    (`words.pli` has that case). A variable an ON-unit reads isn't
    widened at all.
  - **Not done:** a word given to PUT LIST by name in a routine that
    also has a GET stays a word, because one descriptor slot serves both
    and the summary takes every address it held as stored through.
  - **Tests:** `TestWords`, `TestWordsRefusals`, `TestWordsDebug`,
    `TestWordsKeepOverflow`, `TestUnassigned`, `TestFlowRanges`,
    `TestFlowRangesEntries`, `TestFlowRangesSettle`, `TestMarks`; the
    corpus's new `words.pli`, sixteen cases; 4,800 random programs both
    ways; `go test ./...`. The images written in PL/I are rebuilt.
- **2026-12-25, subtask 13: confined slots** (Decision 2). `sorting` is
  -52.9% instructions and -61.8% references of the baseline; the
  kernels -14.3% and -15.0%; PCALC 50,000 references fewer of 86
  million, since nearly all its calls that pass a variable are of a
  procedure in another module, which may keep what it is given.
  - **The analysis** (`opt/confined.go`, part of the Summary, so found
    again before each pass). Argument n of a procedure of the
    compilation is confined if the procedure's code uses the address it
    is given only to load or store what it points to, to pass it on
    (itself, or the address of a part) to a procedure that confines that
    argument or to PLIGRTL, or to put it in a descriptor only PLIGRTL is
    given. The address's holder, the frame slot it is copied to at entry
    or the argument list's own slot after the linkage pass, must be
    nothing but that: stored once, never read as a value, not reached by
    a nested routine. The answers are found together, each as bad as the
    worst of where its argument is passed on, and say whether anything
    stores through the address or only reads. A procedure with ENTRY
    statements confines nothing.
  - **What a confined slot is.** Not taken: no pointer reaches it, and
    of all calls only those of the procedures it is given to touch it
    (`Storage.CallTouches`). The register allocator keeps its frame slot
    as its home, as it does for a slot PLIGRTL is given: written before
    a call that is passed its address, and read back after one that may
    store through it. Only the call statement that passes the address
    counts (every call of the procedure did at first, which tied all of
    a variable's lives into one).
  - **A call that doesn't return.** A procedure that stores through its
    parameter and then leaves by a GOTO to a label of the caller, or
    raises a condition whose ON-unit does, skips the read back. A life
    of a slot calls may store through that is live at such a label gets
    no register (`allocator.unwound`). The rule covers a GET's target
    too, where it was missing: no program was found that showed it,
    since a GET's value is stored by the statement's own code.
  - **Found by the random programs:** 8 of 4,800 printed a stale value.
    Two passes take a slot "stored once by the routine's statements" for
    one that never changes afterwards (`forward.go`'s constants across
    blocks, `strength.go`'s induction variables), and left out only a
    slot whose address is taken. A slot a procedure stores through is
    stored by no statement of the caller's. Both now leave out any slot
    a call may store through (`Summary.givenWritten`), which covers a
    slot PLIGRTL stores through as well, where the hole was already
    (none of PLIGRTL's routines the corpus uses stores a longword
    through an address the program then reads as a constant, so nothing
    showed it). `confined.pli` has the case.
  - **Found by the corpus:** `variants/checks.pli`, built with `/CHECK`,
    stores into a BIT(1) array of 8 at subscript 9 on purpose. Its I,
    passed to a procedure, used to stay out of the constants carried
    forward; confined, its 9 reached the bit position, and a constant
    position outside its variable is one `ir.Check` refuses
    (COMPILERBUG). A byte subscript had a guard for this
    (`simplify.go`'s `mem`); a bit position has one now
    (`rewrite.go`'s `keepBit`, `TestKeepBit`), for every pass.
  - **Words:** one a procedure only reads through is still widened
    (subtask 12); one a procedure may store through stays a word.
  - **Not done:** a floating variable given to a procedure stays in the
    frame (`floatCandidates` refuses any slot whose address is an
    operand), and so does a string or an array given by descriptor.
  - **Tests:** `TestConfined` (each rule, as lowered and after the
    linkage pass), `TestConfinedInRegisters`, `TestSummary` (I, given to
    two procedures that read it, no longer escapes; a variable given to
    an external procedure does); the corpus's new `confined.pli`,
    fourteen cases; 4,800 random programs both ways; `go test ./...`.
    The images written in PL/I are rebuilt.
- **2026-12-25, subtask 14: common values across blocks, and three
  smaller things.** The kernels are -14.5% instructions and -15.8%
  references of the baseline (`stacktests` -10.6% references, from
  -9.4%; `stencil` -39.1% instructions, from -36.3%; `payrec` -15.0%,
  from -9.6%); the corpus -3.2% and -4.3%; PCALC 52,000 instructions
  and 27,000 references fewer than after subtask 13.
  - **A pre-existing fault, found here** (Phase 131's, in every build
    since). `IF N ^= 0 & 100 / N > 3 & 100 / N < 9` divided by zero with
    `/OPTIMIZE` when N was 0: the right side of `&` is looked at only if
    the left side held, but the test is one terminator of one block, and
    `cse.go` computed the repeated `100 / N` once "before the statement
    of its first use", which every way through the test passes.
    `invariant.go` did the same with a guarded value a loop doesn't
    change, before the loop. `guardedValues` (`cse.go`) now says which
    values of a test are in the right-hand side of an `&` or an `|`: such
    a use may read a temporary the value was given earlier, and is never
    where the value is first computed; `invariant.go` leaves it;
    `elements.go` doesn't count an element such a test reads as read on
    every trip. `testdata/pli/guarded.pli`, nine cases, which the
    compiler of the commit before fails at its first.
  - **Common values across blocks** (`opt/commonvalues.go`, "common
    values", after `common subexpressions`). A value is available at a
    point if every path there computed it and nothing it reads changed
    since: found block by block, by rounds, everything supposed
    available but at the entries and taken away where a block shows
    otherwise. A value some use finds available gets a temporary `$Gn`;
    each computation of it reads the temporary where the value is
    available, and elsewhere computes it into the temporary first. No
    computation is added to a path or moved. A variable's own step (`I =
    I + 1`) keeps its shape, for `AOBLEQ` and the loop passes.
  - **Storage reached through an address, read once in a statement**
    (the review's reading of answer 3). In the same pass, with its own
    rule: such a value is lost at every source line's mark, block's top,
    call, possible condition, and store that might be into it. Measured
    on PCALC with two reads it traded two instructions for each
    reference saved (the address is in a register already, so a read
    is one reference); with reuse across the blocks of one statement it
    saved 79 references more for 7,000 instructions. So it is done only
    for three reads or more, within one block, which is rare:
    `TestReadOnce`.
  - **Which PLIGRTL calls touch a variable** (`descriptors.go`,
    `allocator.rtlTouches`). Every PLIGRTL call was taken to read every
    slot any of them is given, and to store into each unless it only
    reads. Now: a call that isn't stream I/O touches only what it is
    given, by an address or in a descriptor; what a descriptor holds at
    a call is read from the block's own statements (the prototype moved
    in, then the addresses assigned), since one descriptor slot serves
    statement after statement; a stream I/O call (`PLIG$IO_`...) is
    taken to touch whatever any stream I/O call is given, since they
    work together through a statement's state block; and a routine
    stores only through the arguments it may store through
    (`storesThrough`: the target alone, for the conversions of numbers).
    A variable printed once is no longer written to the frame before
    each string operation of a loop; a number converted to characters
    isn't taken to have been stored into, which makes it one whose
    ranges are known (`privateLongs`) and, if a word, a longword
    (subtask 12).
  - **A conversion's value stored into its variable** (`direct.go`, in
    `forward`). `$T4 = cvt($P1)`, `N = $T4`, each GET LIST item, is
    `CVTPL` into N. (CVTPL changes R0 to R3, so the temporary couldn't
    have a register.)
  - **Tried and taken out:** putting a common value back where it was
    used when its temporary got no register (Part A's 9). No temporary
    in PCALC, the corpus, or the kernels was in that state and in one
    block: the allocator gives such short lives a scratch register.
  - **Tests:** `TestCommonValues`, `TestCommonValuesRefusals`,
    `TestGuardedValues`, `TestGuardedValuesOf`, `TestReadOnce`,
    `TestDescriptorsHeld`, `TestRTLTouches`, `TestStoresThrough`,
    `TestStoreDirect`; two of `TestWordsRefusals`' cases, whose words
    were refused for the old reason (a shared descriptor), restated;
    `guarded.pli`; 4,800 random programs both ways; `go test ./...`.
    The images written in PL/I are rebuilt.
- **2026-12-25, subtask 15: loops.** `matmul` is -14.8% instructions of
  the baseline (it had been +0.4%), `fmatrix` -57.3% (from -51.5%); the
  kernels -15.3% instructions and -15.8% references. No reference is
  saved: the subscripts were in registers already.
  - **Subscripts stepped** (`strength.go`, "Any subscript with a
    multiplication in it"). The pass stepped a packed or character
    element's byte offset. Now also the largest part of any subscript
    that is a constant times the loop's variable plus values the loop
    doesn't change, if it multiplies: `B(K, J)`'s `K*40 + J` is a
    temporary set before the loop and stepped by 40 beside K's own
    step. `matmul`'s inner loop is five instructions (six; fourteen
    without `/OPTIMIZE`). Four such temporaries at most for a loop
    variable: each wants a register for the loop. Without a
    multiplication nothing is stepped (an addition for an addition, and
    a register).
  - **A subscript's arithmetic out of a loop from any block**
    (`invariant.go`, Phase 131's Decision 6, which lets "integer adds
    and multiplies of subscripts" move freely and which the pass hadn't
    used). `IF A(K) > 0 THEN C(I, J) = ...; ELSE C(I, J) = ...` computed
    `I*8 + J` in each arm on each trip, since neither arm runs on every
    trip; it is computed before the loop. A temporary only subscripts
    read counts as a subscript's arithmetic (`subscriptTemporaries`),
    since `cse.go` has put the value in one by then.
  - **An element written two ways** (`$H2` here, `$C1` there, for one
    subscript) is what subtask 14's common values and the item above
    take care of: the two are one temporary now. `elements.go` still
    wants an access in a block that runs on every trip, so the example
    above keeps C(I, J) in memory.
  - **Not done:** an array walked by a stepped address (`(Rn)+`). With
    the subscript in a register, `A-4(FP)[Rn]` is one reference and no
    instruction more than `(Rn)+` would be; `sieve`'s inner loop is one
    `INSV` and one `ACBL` and has nothing to give.
  - **Tests:** `TestSteppedSubscripts`, `TestSubscriptsLeaveLoops`; 4,800
    random programs both ways; `go test ./...`. The images written in
    PL/I are rebuilt.
- **2026-12-25, subtask 16: procedures that make room on the stack
  within a statement, expanded.** PCALC is 42,000 instructions and
  185,000 references fewer (-16.5% and -53.8% of the baseline), and
  6,144 bytes longer (227,327).
  - **The rule** (`inline.go`'s `stackBalanced`). A procedure with a
    `SaveSP`, `StackAlloc`, or `RestoreSP` was refused: "its RET is what
    gives that room back". That is true of room that lasts as long as
    the block (an array of computed bounds). Room a statement makes for
    a string of a length known only when the program runs (`A || B` of
    CHARACTER(*) parameters) is given back by the statement's own
    `RestoreSP`, and the copy in line gives it back the same. The check
    follows the routine's paths with whether room is outstanding and
    which slots hold a stack pointer saved while none was; every return
    must be reached with none outstanding.
  - **Tests:** `TestInlineStackRoom` (the statement's room expanded, the
    block's refused); `inlined.pli`'s new case, a procedure that joins
    two CHARACTER(*) strings, called 40,000 times in a loop, which would
    run the stack out if the copy kept 124 bytes a trip; 4,800 random
    programs both ways; `go test ./...`. The images written in PL/I are
    rebuilt.
- **2026-12-25, subtask 17: a STATIC string nothing changes, taken for
  a constant set.** PCALC is 1,184,000 instructions and 738,000
  references fewer: -18.1% and -54.2% of the baseline (PLIGRTL's share
  of its instructions 5.74 million, from 6.91).
  - **The step** (`opt/constsets.go`, "constant sets", on the whole
    program, after `flatten` and before calls are expanded). An INTERNAL
    STATIC variable with characters for its INITIAL value is constant if
    no statement of any routine stores into any part of it, and its
    address appears nowhere but as an argument of a PLIGRTL routine that
    can't store through that argument, or in a descriptor that goes only
    to such arguments. A call of `PLIG$TRANSLATE`, `PLIG$SEARCH`, or
    `PLIG$VERIFY` whose set is described, at the call, as the whole or a
    fixed part of such a variable becomes the routine's `_T` form, with
    the table lowering would have made of the constant; the statements
    that built the set's descriptor go.
  - **For this,** `descriptorsBuilt` (subtask 14's, made to say what a
    descriptor was built from: its prototype, every place, the building
    statements), and `storesThrough` knows that TRANSLATE stores only
    through its result.
  - **READONLY** is taken the same way (a store into one faults when it
    runs); PCALC's sets aren't declared so and needn't be.
  - **Tests:** `TestConstantSets`; `TestConstantSetsRefusals`, a variable
    assigned, a part of it assigned, read into, passed to a procedure,
    its address taken, assigned in a nested procedure, EXTERNAL;
    `namedsets.pli`, nine cases, six of them sets that change between
    two uses; 4,800 random programs both ways; `go test ./...`. The
    images written in PL/I are rebuilt.
- **2026-12-25, subtask 18: PLIGRTL's stream statements.** The corpus is
  -9.2% of the baseline's references (it had been -4.0%), for 0.3% more
  instructions (-3.0%); PCALC -54.8% (from -54.2%); the kernels -16.1%.
  - **What a statement paid before it did anything.** Every GET and PUT
    statement is `PLIG$IO_BEGIN`, a call an item, `PLIG$IO_END`.
    IO_BEGIN cleared its 96-byte state block with a `MOVC5`: 96
    references by Decision 9, and R2 to R5 in its entry mask, pushed and
    popped by every statement, since `MOVC5` changes them. And IO_BEGIN
    and IO_END each called `PLIG$$FIELD_FILE` to clear one longword.
  - **Now** the block is cleared by twelve `CLRQ`s, IO_BEGIN saves R3,
    R6, and R11, and the longword (`PLIG$$FIELD_FCB`, made global) is
    cleared where it is wanted. About 100 references fewer for each
    statement, and an instruction more.
  - **Left as it was:** the clears and copies at a file's opening (its
    control block, RMS's blocks from their prototypes, the ENVIRONMENT
    values: about 1,200 bytes, by `MOVC5` and `MOVC3`). A loop of
    quadwords would be 150 references and 300 instructions for each;
    that is fewer references by the count, and slower by any clock (a
    VAX's, and govax's, where `MOVC5` is one instruction). The count is
    the measure, not the goal. Nor was the interface changed (one call
    for a statement): what is left in a statement is its own work, a
    line's characters placed and a number edited.
  - **Tests:** the corpus both ways (every program's output is PLIGRTL's
    stream output); `go test ./...`. PLIGRTL is rebuilt (no entry added:
    GSMATCH stays 1,47), and the images written in PL/I.
- **2026-12-25, subtask 19: a `CASEL` whose targets are far.** No
  count changes: a correction of what assembles, in `/NOOPTIMIZE` too
  (the one change this phase makes there, and only to a program that
  didn't compile).
  - **What was wrong.** A GOTO to a label array's element, a SELECT of
    FORTRAN's, and a computed GO TO are a `CASEL` and a table of words,
    each the distance from the table to a target. `macgen.Far` already
    makes a `BRW` whose target is past a word's reach a `JMP`; a
    table's entry it left, and a routine with an element more than
    32,767 bytes from its table failed in MACRO ("value doesn't fit").
  - **Now** (`macgen/far.go`, "A CASEL's table") such an entry names a
    `JMP L^target` put right after the table and its default's branch,
    under a local label (`30000$` on, numbered within the routine: a
    local label is known between the routine's own labels, and the
    table's label and the code after the table are in one such
    stretch). One `JMP` for a target however many entries name it.
    Where the default is not a branch but the code that follows the
    table, a `BRW` around the `JMP`s goes first. The pass's rounds
    settle as before: a `JMP` added moves what follows it, which the
    next round measures.
  - **FORTRAN** runs the same pass, so its long routines gain the same.
  - **Tests:** macgen's `TestFarTable` (a short routine untouched; two
    lines of one table; one `JMP` for two entries; the default after
    the table; a second run changes nothing), codegen's `TestFarTable`
    and opt's `TestFarTableOptimized` (a label array across 2,500 and
    3,000 statements, assembled), and a program of that shape run both
    ways, which goes to each element in turn; `go test ./...`.
- **2026-12-25, subtask 20: floating variables whose addresses are
  given away, and stream statements taken one at a time.** The kernels
  are -19.4% of the baseline's references (they had been -16.1%), with
  the instructions as they were (-15.3%); the corpus and PCALC are
  unchanged to a tenth of a percent (-9.2%, -54.8%). `stacktests` is
  400,000 references fewer of 7.6 million.
  - **Found** reading a kernel's code for something else: `S = S + A(I)
    * 2` in a loop was `ADDD2 R0,S(FP)`, because the statement after the
    loop was `PUT LIST(S)`.
  - **A floating slot whose address is an operand** was refused a
    register outright (subtask 13's "not done"). One whose address goes
    only to PLIGRTL, or to procedures it is confined to, is a candidate
    now (`floatCandidates`, one condition): the allocator's keeping of a
    home, written before a call that reads it and read back after one
    that may store through it, never asked what kind of value the slot
    holds, and copies a floating home as bits.
  - **That alone gave nothing**, which is the second half. Every stream
    I/O call was taken to read every variable any stream I/O call of
    the routine is given (subtask 14 made every other PLIGRTL routine
    precise and left this family as it was, since its calls share a
    state block). A printed variable's life then ran through every PUT
    of its routine, with a store charged at each, and it rarely earned
    a register; a longword's too. But the state block is the only place
    PLIGRTL keeps a program's address between calls, and
    `PLIG$IO_BEGIN` clears it: a call can reach only what a call of its
    own statement was given. `allocator.ioGivenAt` reads that from a
    block (each call's first argument names its statement's state
    block): from a `PLIG$IO_BEGIN` on, each call is taken to touch what
    the statement's calls so far were given. A call whose statement
    began in another block (an item with a loop or a test in it) is
    taken the old way.
  - **Weighing** (`weigh`) charged a store for each call of a run that
    reads one home, where the code stores once before the first. It
    counts one now.
  - **What it doesn't do.** The other passes still ask what a PLIGRTL
    routine touches by its name alone (`Storage.CallTouches`), not by
    the statement, so a GET in a loop still stops a value given to
    another GET from being carried across it. And a variable given to a
    procedure on every trip of a loop with one use beside it stays in
    the frame, rightly: the store and the read back cost more than the
    register saves.
  - **Tests:** `TestIOGivenAt` (what each call of four statements is
    taken to have been given), `TestIOStatementsApart`,
    `TestFloatGiven` (each fails without its change); the corpus's new
    `floatgiven.pli`, twelve cases, the same with D_floating,
    G_floating, and without `/OPTIMIZE`; 4,800 random programs both
    ways; `go test ./...`. The images written in PL/I are rebuilt.
- **2026-12-25, subtask 21: closed.** Measured once more
  (`testdata/opt205/measure`): the table in "Where things stand". Since
  the first close, by subtask: words and ranges by place (12), confined
  slots (13, `sorting` -62% references), common values across blocks
  and a guarded value kept guarded, a bug older than this phase (14),
  subscripts stepped (15, `matmul` -15% instructions), procedures that
  make a statement's room on the stack expanded (16), a STATIC string
  nothing changes taken for a constant set (17, PCALC's sets), what a
  GET or PUT statement paid before it did anything (18, the corpus
  -9% references), a `CASEL`'s far targets (19), and floating variables
  whose addresses are given away, with stream statements taken one at a
  time (20, the kernels -19% references). PLI-MANUAL.md's chapter 15,
  PLI-INTERNALS.md's 15.6, PERFORMANCE.md's study, PLAN.md, and
  CLAUDE.md are brought up to date. Checked at the end: `go vet`, `go
  test ./...` (the console suite, multitest, and the other packages),
  7,200 random programs both ways (seeds 1 to 4,800 and 5,001 to
  7,400), the committed images' checks.
  - **How it is measured, a last time.** Two runs of one tree gave the
    corpus -9.2% and -9.5%, with every instruction count the same. The
    counters are the whole machine's from a RUN's start to its end, and
    the first RUN on each of the test's consoles (a shard of 16
    programs, each loader, each way of compiling) makes 13,136 writes
    that aren't the program's, setting up. Which program is first in
    its shard changes whenever a program is added to the corpus, as
    subtask 20's was between the two runs; a program this phase added
    isn't one of the 159 compared, so the cost came and went with the
    shards' edges. Nothing random, and nothing the compiler does. The
    baseline's numbers had it too: about nine programs' worth, 3% of
    the corpus's references. The table in "Where things stand" is each
    program's lowest count over several runs of each compiler, some
    with one more program in front of all so that every program has a
    run where it isn't first (`testdata/opt205/measure`:
    `lowest.py.txt`, and `DUMMY=1` of `measure.sh.txt`). The kernels'
    totals and PCALC's (which is counted by the instruction, in its own
    code only) don't change by it. The baseline compiler was run again
    for this from a scratch worktree of its commit, on today's corpus
    less the eight programs written since: one of them (`words.pli`)
    never ends there, with or without `/OPTIMIZE`, since it leaves an
    ON-unit by a GOTO to a label of the condition's own block, which
    the baseline's PLIGRTL loses (subtask 9's first bug).
