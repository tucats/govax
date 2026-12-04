# Phase 131 — the PL/I optimizer

**Status:** done 2026-12-01. Subtask 1, the survey (Part A), was written
and reviewed by the author on 2026-12-01. Planned 2026-11-29. Needs
Phase 130. Part of the PL/I program laid out in `PHASE-119 - PLI
support.md` (Decisions 8, 20).

## Goal

`/OPTIMIZE`, with the passes FORTRAN's optimizer (PHASE-84) showed to pay
off, adapted to PL/I's IR and to what PL/I programs do most:

- constant forwarding and dead code, unreachable blocks;
- local common subexpressions, loop-invariant motion (with PL/I's
  aliasing: BASED and DEFINED variables, parameters by reference,
  EXTERNAL data, and ON-units that may read any variable of their
  establishing block);
- register allocation for loop variables, frame addresses, and static
  links (an outer frame's FP loaded once per routine);
- loop forms (`AOBLEQ`, `SOBGTR`, `ACBL`) and rotated loops;
- packed decimal temporaries reused, string moves of known short length
  as moves of a longword or quadword;
- `macgen`'s peephole and branch passes, shared with FORTRAN.

## Non-goals

- Inter-procedural optimization.

## What exists

- `internal/fortran/opt` as the model (its analyses: graphs, dominators,
  loops, places and conflicts, liveness); `internal/macgen`'s code
  passes.

## What must be created

- `internal/pli/opt`: the analyses for PL/I's IR and the passes; every
  corpus program run both ways (`optimizerModes`), its gains logged.

## What must be carried forward

- Every corpus program prints the same both ways; `/OPTIMIZE` the
  default once that holds (the review's question 7).

## Design notes

- **ON-units constrain motion**: a variable an ON-unit of the block may
  read (any variable of the establishing block and its parents) must be
  in memory at any point a condition can be raised; the optimizer treats
  a statement that can raise one as a use of those variables.

## Open questions

- Which of FORTRAN's analyses move to a shared package and which are
  copied (decided in the survey, with FORTRAN's output unchanged).
  *(The survey's Decision 3 proposes an answer.)*

## Where things stand

Done: everything in the goal above, with `/OPTIMIZE` the PLI command's
default since the corpus, the module programs, and the kernels all print
the same both ways. The kernels against the survey's hand versions:

| Kernel | Without | With | Change | Survey's hand version |
|---|---:|---:|---:|---:|
| `matmul` | 931,817 | 400,088 | −57.1% | −68.8% |
| `sieve` | 2,657,575 | 678,323 | −74.5% | −76.5% |
| `interest` | 82,669 | 37,767 | −54.3% | −51.4% |
| `textk` | 485,581 | 328,382 | −32.4% | −38.3% |
| `nested` | 406,204 | 237,839 | −41.4% | −57.1% |
| `recurse` (corpus) | 418,761 | 267,767 | −36.1% | −31.3% (FIB alone) |

All 127 programs together, with GOVAX$PLIRTL's tuning: 6,136,472
instructions before the phase, 5,890,613 without `/OPTIMIZE` after it,
2,753,001 with it.

Left for later, and logged where found:

- **Not done:**
  - B's column in `matmul` walked by a stepped address (the hand
    version's `(R3)` plus 160); strength reduction leaves longword
    elements to the indexed mode.
  - The static link in a register: nested routines walk it from the
    frame, so it stays a frame slot, and a routine like `nested`'s FILL
    reloads it at each up-level reference.
  - A function's value used straight from R0, rather than through the
    caller's `MOVQ R0,$Tn`.
  - Sharing registers between slots whose lives don't overlap.
  - Folding constant operations (`3*5`) in the IR.
- **GOVAX$PLIRTL's PUT path** is per call (subtask 11): a statement's
  IO_BEGIN, an IO_PUT per item, IO_END, each tens of instructions.
  Cutting that needs a different interface.
- **Our choices, unconfirmed, there being no VAX-11 PL/I here:**
  - a parameter may alias anything (answer 1);
  - ON-units see the latest values (Decision 5, IBM's ORDER);
  - an AST's variable is safe only if its address goes out (answer 3);
  - two raises of one expression may be one (Decision 6).

  PLI-MANUAL.md's chapter 15 tells a programmer these.
- **Real MACRO hasn't assembled `/OPTIMIZE`'s output.** The bounds are
  held to govax's MACRO (`TestBoundsHold`), as FORTRAN's were until Phase
  86's VMS round. Phase 133's milestone program is to be run both ways
  (answer 6).

# Part A — the survey (2026-12-01)

Reviewed by the author on 2026-12-01. Their answers follow the questions
below. One of them adds a subtask the survey had recommended against.

## Summary

- **The corpus can't measure an optimizer**, as with FORTRAN. It spends 58%
  of its instructions in GOVAX$PLIRTL, opening and closing SYSPRINT and
  running PUT. Of its own code, 84% is in two programs. It stays the
  correctness test. Gains are measured on five new kernels
  (`testdata/opt131/kernels`).
- **Hand-applied, the proposed changes cut the kernels' instructions by
  51% to 77%** (`matmul` −69%, `sieve` −76%, `interest` −51%, `textk` −38%,
  `nested` −57%). Rewriting one function of the corpus's `recurse` cut
  that program by 31%. Every rewritten program printed what the original
  printed.
- **PL/I's code differs from FORTRAN's in three ways that matter:**
  - Every DO tests at its top, so **loop rotation** comes first. It is
    worth 22% of `matmul` alone. `macgen`'s branch and peephole passes, as
    they are, gain 0% to 9%.
  - A large share of the gain is in **how lowering writes PL/I's own
    forms**: a whole bit array assigned bit by bit, BIT(1) tests by EXTZV,
    one-character comparisons by CMPC3, `S = S || C` through a temporary,
    and a pointer's member reached through an index register. None of
    these is a pass over the IR.
  - **Procedure linkage** costs more than FORTRAN's. Each routine copies
    its parameters' addresses and its static link into its frame, and a
    function's value goes through two frame slots on its way to R0.
- **Aliasing follows the manual: a parameter may share storage with
  anything the caller can name.** That rules out some motion, but none
  of the kernels' large gains depended on it.

## How it was measured

This uses Phase 84's method and its hook (`testdata/opt84/measure/measure.patch`,
which still applies) in a scratch worktree. The hook counts every
instruction by PC and buckets each count by image: the main image ("own
code"), GOVAX$PLIRTL, S0, or P1. Data references are `--stats`' memory
counts. Every run includes about 118,000 data reads of image activation,
which `activate`, a program of 2,880 instructions, shows. Each kernel and
hand-edited program was compiled, assembled, linked, and run by govax with
paging off. What it printed was compared with the original's and, for the
kernels, with values computed outside govax. `testdata/opt131/README.md`
lists the files.

Two switches were added to the scratch worktree only (`measure/survey.patch`):

- one runs `macgen.Peephole` and `macgen.Branches`, the FORTRAN
  compiler's instruction passes, over the PL/I code as it is today;
- one writes GOVAX$PLIRTL's link map, so that RTL PCs can be named.

## Where the instructions go

**The corpus** (119 programs in `testdata/pli`, every one printing its
`.out`):

| | Instructions | Share |
|---|---:|---:|
| All programs | 1,544,364 | |
| Own code | 639,625 | 41.4% |
| GOVAX$PLIRTL | 888,605 | 57.5% |
| `recurse` alone (own code) | 415,107 | 64.9% of own code |
| `arrays` alone (own code) | 120,694 | 18.9% of own code |
| All but those two: own code | 103,824 of 998,392 | 10.4% |

- **Own code by opcode:** `MOVL` 29.7%, `MOVQ` 8.2%, `CMPL` 7.5%, `PUSHAB`
  7.3%, `BRW` 7.0%, `BLSS` 6.6%, `CALLS` 5.6%.
- **`recurse`** is FIB(20)'s 21,891 calls, each running about 19
  instructions. Most of them handle the linkage, not the arithmetic.
- **`arrays`** is one loop that assigns 20,000 elements, at 6 instructions
  each.

**GOVAX$PLIRTL in the corpus**, by routine (from the link map):

| Work | Routines | Share of RTL |
|---|---|---:|
| OPEN and CLOSE's ENVIRONMENT handling | `PLIG$$ENV_CLOSE`, `_PREPARE`, `_MERGE`, `PLIG$$IMPLICIT_OPEN` | 34.9% |
| PUT, per statement and item | `PLIG$PUT_END`, `PLIG$$PUT_EDIT`, `PLIG$IO_PUT`, `PLIG$$EDIT_NUMBER`, `PLIG$IO_BEGIN`, `PLIG$$WRITE_LINE`, `PLIG$IO_END`, `PLIG$$NEW_LINE`, `PLIG$$FLUSH_LINE` | 37.1% |
| The condition handler | `PLIG$HANDLER`, `WALK_FRAMES` | 6.5% |
| ALLOCATE and FREE (`heap`) | `PLIG$ALLOCATE`, `PLIG$FREE` | 2.7% |

These are per-statement costs, not loops. SYSPRINT's implicit open and its
close at the end cost about 2,600 instructions per program (question 5).

**Statically**, the corpus's MACRO has these counts:

- 1,275 `BRW`s, 887 of them (70%) directly after a conditional branch;
- 184 static links stored on entry and 123 parameter addresses copied into
  the frame;
- 144 function values stored by `MOVQ R0`;
- 434 `MOVL #n,R0`s.

**The kernels** (`testdata/opt131/kernels`), nearly all in their own code:

| Kernel | What it is | Total | Largest opcodes |
|---|---|---:|---|
| `matmul` | 40×40 FIXED BINARY(31) product | 932,791 | `ADDL2` 35%, `MULL3` 35%: subscripts |
| `sieve` | BIT(1) sieve, ten times | 2,658,549 | `BRW` 21%, `CMPL` 13%, `ADDL2` 13%, `TSTL` 10% |
| `interest` | FIXED DECIMAL(11,2), 200 × 24 | 84,195 | `MOVL` 24%, `MULL2` 24%, `ADDP6` 12% |
| `textk` | SUBSTR, one-character tests, `\|\|` | 486,555 | `CMPC3` 19%, `BRW` 12%, `BNEQ` 10% |
| `nested` | Static links, a function, a based list | 407,178 | `MOVL` 36%, `ADDL2` 10%, `BRW` 9% |

## What the generated code wastes

The patterns, each seen in the kernels' hot code:

1. **Loops test at the top.** A DO is a test, its body, and a jump back.
   Each trip runs `CMPL`, a branch around a `BRW`, and a `BRW` back. FORTRAN's
   DO was already at the bottom. `matmul`'s inner loop runs 14 instructions
   a trip, 4 of them the loop's own.
2. **Subscripts recomputed.** `matmul`'s `C(I,J) = C(I,J) + A(I,K)*B(K,J)`
   computes C's subscript twice and `I*40` three times. `interest` computes
   `I*6` three times for one statement. A FIXED DECIMAL element is
   indexed in bytes, since packed operands are byte-context, so each needs
   its own `MULL2 #6`.
3. **Every variable in memory**, as in FORTRAN: loop variables, sums, a
   pointer walking a list.
4. **A whole bit array assigned bit by bit.** `FLAGS = '1'B` is a loop of 7
   instructions per bit: `MULL3 #1` of the bit number, `EXTZV` of the
   constant, `INSV`. That is 21.6% of `sieve`, where one `MOVC5` and an
   `INSV` for the last byte would do.
5. **BIT(1) tests by `EXTZV`, `TSTL`, and a branch**, where one `BBS` or `BBC`
   would do. Storing a constant bit at a constant position is `INSV`, where
   `BISB2` or `BICB2` would do.
6. **One-character comparisons by `CMPC3 #1`** against a datum, where
   `CMPB` takes the character as a literal. `CMPC3` is 19% of `textk`, and it
   changes R0 to R3.
7. **`S = S || C` through a temporary.** S is copied out, C appended, and
   the result copied back, with a length check. When the target is the
   concatenation's first operand, `C` can be stored at `S`'s end and its
   length incremented: 5 instructions in place of 12, two of them
   `MOVC3`s.
8. **A pointer's member through an index.** `Q->NEXT` is `MOVL Q,$T5`,
   `MOVL #4,R0`, `MOVAB @$T5[R0],R0`, `MOVL (R0),Q`. With Q in a register it
   is `MOVL 4(R6),R6`.
9. **`SUBSTR(S, I, 1)`** goes through a temporary and a `MOVAB`, where it
   could be `MOVB S-1(FP)[R0]`.
10. **Linkage:**
    - Each routine copies its parameter addresses from AP into its frame
      (`MOVL 4(AP),FIB.N(FP)`) and then reads `@FIB.N(FP)`, where
      `@4(AP)` would do.
    - It stores its static link whether or not anything uses it.
    - A function's value goes into `$RESULT`, then `MOVQ $RESULT,R0`, and
      the caller takes it with `MOVQ R0,$Tn` before using it, even when
      the value is a longword.
    - A dummy argument is computed into one temporary and copied into
      another before its address is pushed.
11. **The static link reloaded at each use.** `nested`'s FILL loads
    `$LINK(FP)` into a register 6 times on each trip of its J loop.
12. **Constants not folded in tests.** For example, `MOD(I*7, 13)` checks
    the divisor with `TSTL #13`.
13. **A BY loop tests the step's sign every trip.** `DO K = I+P TO 8190 BY
    P` spends 5 of its 8 instructions per trip testing against the limit
    both ways.
    `ACBL` does that test itself, by the step's sign, and adds the step.

Some of the plan's guesses don't apply. **Packed temporaries** are
already one per statement and given back (`$P2`, `$P3`). No kernel showed
a **short string move** that a `MOVL` or `MOVQ` could replace, other than
the one-character cases above. Unreachable code is rare, as in FORTRAN.

## What the passes can gain

Hand-applied, then assembled, linked, and run. Each program printed what
the original printed. These numbers are upper estimates of what real passes
will gain.

**`macgen`'s passes as they are**, run over the PL/I code with no other
change:

| Program | Before | After | Change |
|---|---:|---:|---:|
| `matmul` | 932,791 | 931,108 | −0.2% |
| `sieve` | 2,658,549 | 2,426,629 | −8.7% |
| `interest` | 84,195 | 84,168 | −0.0% |
| `textk` | 486,555 | 444,155 | −8.7% |
| `nested` | 407,178 | 401,274 | −1.4% |
| `recurse` (corpus) | 419,735 | 405,170 | −3.5% |

The branch pass turns `BLEQ body; BRW out` into `BGTR out`, which saves
bytes. But the conditional branch was taken on every trip, so the `BRW`
never ran. Until loops are rotated, the gain is small.

**`matmul`, stage by stage (cumulative):**

| Stage | Instructions | | Data reads | Data writes |
|---|---:|---:|---:|---:|
| As generated | 932,791 | | 984,954 | 152,093 |
| Rotated loops closed by `AOBLEQ` (memory) | 730,906 | −21.6% | 917,662 | 152,089 |
| Local CSE | 538,906 | −42.2% | 725,660 | 142,144 |
| Invariants moved out, to memory cells | 476,546 | −48.9% | 728,900 | 143,784 |
| Registers: I, J, K, `I*40`, the sum of `C(I,J)` | 415,749 | −55.4% | 267,389 | 12,473 |
| B's column walked by a stepped address | 290,949 | −68.8% | 267,389 | 12,473 |

The inner loop ends as four instructions: `MULL3 (R2)+,(R3),R0`, `ADDL2
#160,R3`, `ADDL2 R0,R6`, `SOBGTR R9`.

**All the changes together:**

| Program | Before | After | Change | Data reads before → after |
|---|---:|---:|---:|---|
| `sieve` | 2,658,549 | 624,941 | −76.5% | 2.03M → 0.35M |
| `interest` | 84,195 | 40,896 | −51.4% | 0.36M → 0.33M |
| `textk`: lowering only (patterns 5–7, 9) | 486,555 | 339,755 | −30.2% | 0.96M → 0.33M |
| `textk`: and registers, rotation | 486,555 | 300,157 | −38.3% | 0.96M → 0.17M |
| `nested` | 407,178 | 174,776 | −57.1% | 0.52M → 0.34M |
| `recurse`, FIB alone rewritten | 419,735 | 288,392 | −31.3% | 0.58M → 0.49M |

- **`sieve`**: the fill by `MOVC5` and `INSV`, `BBC` on the flag, `ACBL`
  closing the BY loop, registers for I, K, PRIME, and COUNT, and the outer
  loops rotated. The inner loop is `INSV` and `ACBL`, 2 instructions in
  place of 8.
- **`interest`**: rotation, and I's two byte offsets in registers stepped by
  6 and 4. The loop is the 4 packed instructions and 3 more, in place of
  16.
- **`nested`**:
  - LARGER uses `@4(AP)` and `@8(AP)` and returns in R0, with no frame and
    no link: 4 instructions in place of 9 or 10.
  - The caller adds R0 straight into SUM, held in a register.
  - FILL holds its static link and J in registers.
  - The list walk is `ADDL2 (R6),R9`, `MOVL 4(R6),R6`, `BNEQ`.
- **FIB**: no static link (neither FIB nor anything it calls reaches up),
  `@4(AP)`, the first result in R6, the value returned in R0. The program's
  count fell by 131,343, 6 for each of FIB's 21,891 calls.

**One case the aliasing rule costs.** FILL's `TABLE(K) = TABLE(K) + J`, in
a loop, must load K again after each store. K is a parameter, and TABLE's
elements are passed by reference elsewhere in the program, so K could be
one of them. The hand version reloads it, so the numbers above already
pay this cost.

## The pass list, confirmed and reordered

| Pass | Plan's place | Evidence | Proposal |
|---|:--:|---|---|
| Loop rotation, and `macgen`'s branch and peephole passes with it | 7th and last | `matmul` 22 points; every DO tests at its top | **First**, with the instruction passes, which help little without it |
| PL/I's forms in lowering (patterns 4–9, 12) | partly ("string moves") | `sieve` 22 points from the fill alone; `textk` 30 points | **Add**, as a subtask of its own, before the analyses |
| Linkage (pattern 10) | not listed | FIB 6 fewer per call; `recurse` 31% | **Add**, after forwarding, which it needs |
| Forwarding and dead code | 4th | Copies through temporaries, `TSTL #13`, `MOVL #64,N` then `MOVL N,$E1` | Keep |
| Local CSE | 5th | `matmul` 21 points; `interest`'s offsets | Keep |
| Loop-invariant motion | 5th | `matmul` 7 points in memory, more with registers | Keep |
| Registers, static links among them | 6th | `matmul` 7 points and 63% of its reads; `nested`, `textk` | Keep |
| Strength reduction, `ACBL` for BY | 7th | `matmul`'s B 13 points; `interest`'s packed offsets; `sieve`'s BY loop | Keep, last. Packed and character arrays always have a stride that isn't the indexed mode's scale |
| Packed temporaries reused | goal | Already one per statement | **Drop** |
| Short string moves as `MOVL`/`MOVQ` | goal | None seen beyond one character | Fold into the lowering subtask, small |
| Global CSE, PRE, inter-procedural | non-goal | None needed | Leave out |

## Decisions

1. **Analyses work from the control flow graph**, as Phase 84's Decision 1.
   PL/I has more entries than the first block. An ENTRY statement's prologue
   is one. An exported block (`Block.Exported`, the target of a non-local
   GOTO or of a LABEL value used by a nested routine) is another: it is
   reached by an unwind, so no register value lives into it. A GOTO to a
   LABEL variable may go to any block whose label is used as a value in the
   routine, as FORTRAN's assigned GO TO does.
2. **Register cells, not virtual registers; R6 to R11 are the
   allocator's.** This is Phase 84's Decisions 2 and 3. The packed decimal
   and character instructions change only R0 to R5, so a value in R6 or
   above survives them. A routine's static link is a candidate like any
   other value. An outer frame two levels up gets its own candidate.
3. **What is shared with FORTRAN** (the phase's open question):
   - `macgen`'s instruction passes, which are shared already.
   - The graph algorithms: dominators, natural loops from retreating edges,
     and liveness over bit sets. They move into a leaf package
     (`internal/flow`), generic over the node type. FORTRAN's `opt` uses it
     with its output unchanged: its golden files, both-ways corpus, and
     DUNGEON's game.
   - Places, effects, forwarding, CSE, invariants, and registers are
     written anew for PL/I's IR, following FORTRAN's pattern.
     `internal/fortran/opt`'s 11,000 lines take `*ir.Block` and `*ir.Mem`
     throughout. PL/I's IR has statements FORTRAN's lacks: Decimal and
     Shift, three-address Float, Insert at a bit offset, Move with
     padding, and varying lengths. A common interface over both would cost
     more than it saves.
4. **What may change a place.** Two places conflict by their real extents,
   as Phase 84's Decision 7. The rules:
   - **Address-taken.** A variable is address-taken if it is named by
     ADDR, passed by reference to anything, the base of a DEFINED
     variable, or in an AREA. A callee can take ADDR of its parameter, so
     passing by reference is enough. Address-taken is for the whole
     routine, and for good.
   - **A parameter may share storage with anything the caller can name.**
     That includes another parameter, an up-level variable, STATIC or
     EXTERNAL data, based storage, or an address-taken variable. The
     manual says of a parameter that it "denotes the same storage as the
     written variable reference" (13.1.8.2), and it never forbids
     changing it under two names. Only assignment forbids overlap, for
     strings, arrays, and structures (12.1). A parameter never overlaps
     this activation's own AUTOMATIC variables that aren't address-taken.
   - **Based references.** A based reference (`P->X`, or X BASED(P)) can
     reach address-taken, STATIC, EXTERNAL, and allocated storage, and
     parameters. It never reaches this activation's AUTOMATIC variables
     that aren't address-taken. Types don't separate places: VAX PL/I
     lets a based variable of any type lie over any storage, and programs
     do this. Two references through the same pointer at different
     constant offsets are apart, as with FORTRAN's pointers.
   - **DEFINED and UNION.** A DEFINED variable is a place in its base: at
     its offset when that is constant, otherwise the whole base. UNION
     members overlap by offset, as EQUIVALENCE does in FORTRAN.
   - **Calls.** Any call may read or change STATIC and EXTERNAL data, an
     address-taken variable, based storage, or a parameter. An up-level
     variable is in that set too, unless question 2's summary says the
     callee can't reach it.
5. **ON-units see the latest values** (the design note, made exact).
   VAX-11 PL/I has no ORDER or REORDER option. This decision takes IBM's
   ORDER rule: an ON-unit entered for a condition sees the most recently
   assigned value of every variable it can reach.
   - **The ON-visible set.** A variable is ON-visible if an ON-unit in the
     compilation names it, or names it through an internal procedure it
     calls, transitively. Anything a call may change (Decision 4) is also
     ON-visible.
   - **Where it applies.** At every call, and at every statement that can
     raise a condition, each ON-visible variable is current in memory. A
     statement that can raise is any division, packed operation,
     conversion, store that can overflow, or floating operation, and any
     I/O or SIGNAL. Such a statement is never moved across an assignment
     to an ON-visible variable.
   - **Effect on the kernels.** Of the corpus's programs, 32 have ON
     statements, but none of the kernels does. A kernel's variables,
     named by no ON-unit, can be held in registers through its loops.
6. **Faults aren't moved onto paths that had none**, as Phase 84's
   Decision 8.
   - **Never hoisted onto a new path:** a division (ZERODIVIDE), a packed
     operation (FIXEDOVERFLOW: the DV bit is set), a narrowing store
     (CVTLW), a conversion, and a floating operation. They are hoisted
     only from blocks that run on every trip.
   - **May move freely:** integer adds and multiplies of subscripts and
     addresses, which are within bounds sema has checked or which /CHECK
     tests.
   - **CSE may merge two identical operations that can raise.** IBM's
     manual says the same under optimization: "conditions for the same
     expression that appear multiple times can be raised only once."
7. **Lowering's new forms are written under /OPTIMIZE only**, so that
   `/NOOPTIMIZE`'s output and every golden file stay as they are. This is
   Phase 84's answer 4 (question 4).
8. **Measuring stays out of the engine** (Phase 84's Decision 11):
   - The both-ways test logs `Engine.InstructionCount` for each program.
   - The kernels join the harness with `.out` files from the calculation
     outside govax.
   - Per-PC detail stays in `testdata/opt131/measure`.
9. **The MACRO file stays readable** (Phase 84's Decision 12). A register
   cell's register goes in the storage map, and a moved instruction keeps
   its source line's comment.

The 1980 User's Manual's sample of compiler statistics lists the real
compiler's optimizer phases: "live analysis", "reorder invariants",
"eliminate redundancy", "eliminate assignments", "register allocation",
"peephole optimization", and "branch jump resolution". These are the
passes above, but for rotation, lowering's forms, and linkage, which the
real compiler's code generator may have done itself.

## Questions for the author

1. **Parameters that alias.** The manual makes a parameter the argument's
   own storage and never forbids changing it under two names, so Decision
   4 assumes a parameter may overlap anything the caller can name. That is
   unlike FORTRAN's rule, which Phase 84 followed. **Recommended:** follow
   the manual, with no qualifier. The cost is reloads like FILL's K, which
   didn't change the kernels' gains much. A FORTRAN-like rule would make
   correct PL/I programs print something different under /OPTIMIZE.
2. **Up-level effects of internal procedures.** In PL/I's usual style, the
   main procedure's variables are shared with internal procedures that
   reach them through the static link. Without knowing what a callee
   reaches, every call of an internal procedure must put all of its
   ancestors' variables in memory and reload them afterward. A summary per
   compilation would fix that: which up-level variables each internal
   procedure reads and writes, through what it calls, transitively. The
   phase's non-goal is inter-procedural optimization. **Recommended:**
   allow the summary. It moves no code between procedures; it only says
   what a call may touch, as FORTRAN's analysis knows of a COMMON block.
   `nested` needs it to keep SUM in a register across LARGER's calls.
3. **ASTs, and no VOLATILE.** VAX-11 PL/I has no VOLATILE or ABNORMAL. A
   variable that an AST routine sets, polled by a loop with no call
   (`DO WHILE(^DONE); END;`), would become an endless loop if the read
   were hoisted. **Recommended:** never hold address-taken, STATIC,
   EXTERNAL, or based storage, or a parameter, in a register, and never
   move its read out of a loop or across a back edge. An AST can reach
   only such storage. Local CSE within a statement is still allowed.
   Nearly all the kernels' gains are in AUTOMATIC variables that aren't
   address-taken, so this costs little.
4. **Lowering's forms only under /OPTIMIZE** (Decision 7). **Recommended:**
   yes, as FORTRAN's one-character forms were. The other choice is to make
   them unconditional, since they are simply better code, and accept that
   many golden files change once.
5. **GOVAX$PLIRTL's OPEN, CLOSE, and PUT paths.** They are 72% of the RTL's
   instructions in the corpus, about 2,600 for SYSPRINT alone in each
   program. No compiler pass touches them. **Recommended:** not in this
   phase; log them for a study in PERFORMANCE.md. You chose otherwise for
   FTNRTL in Phase 84 (its answer 3). If you'd like the same here, it
   would be a subtask before the close-out.
6. **The default.** The plan makes /OPTIMIZE the default once every corpus
   program prints the same both ways. PL/I has no DUNGEON until Phase 133's
   milestone. **Recommended:** switch at this phase's close-out if the
   corpus, the modules, and the kernels pass both ways. Phase 133's
   milestone program is then also run both ways.
7. **/OPTIMIZE's options.** The 1983 manual shows `/OPTIMIZE=(option,...)`,
   for example `/OPTIMIZE=NOPEEPHOLE`, and leaves the list to a User's
   Guide we don't have. **Recommended:** `/[NO]OPTIMIZE` only, in this
   phase. Phase 132 (usability) decides on option keywords.

## The author's answers (2026-12-01)

1. **Parameters that alias:** as recommended. A parameter may overlap
   anything the caller can name, with no qualifier.
2. **Up-level effects of internal procedures:** as recommended. The
   per-compilation summary is allowed.
3. **ASTs, and no VOLATILE:** as recommended. Storage an AST could reach is
   never held in a register nor read out of a loop.
4. **Lowering's forms only under /OPTIMIZE:** as recommended.
5. **GOVAX$PLIRTL's OPEN, CLOSE, and PUT paths:** **in this phase**,
   against the recommendation. They are tuned by hand in a subtask of their
   own (subtask 11), as FTNRTL's were in Phase 84.
6. **The default:** as recommended. /OPTIMIZE becomes the default at the
   close-out if the corpus, the modules, and the kernels pass both ways.
   Phase 133's milestone program is also run both ways.
7. **/OPTIMIZE's options:** /OPTIMIZE is a plain on-or-off qualifier,
   `/[NO]OPTIMIZE`, with no option keywords.

The survey's decisions drew no objection, and stand.

## Subtasks (revised by the survey and the review)

1. **Survey** (done 2026-12-01): this Part A.
2. **The pass framework** (done 2026-12-01): `internal/pli/opt`, `/[NO]OPTIMIZE` and
   `--optimize`, `ir.Check` after each pass, the corpus and modules both
   ways with their counts logged, and the kernels in the harness with
   their `.out` files.
3. **Rotated loops and the instruction passes** (done 2026-12-01): DO loops tested at the
   bottom (`AOBLEQ`, `SOBGTR` on counts in memory), and `macgen.Peephole`
   and `macgen.Branches` on PL/I's code.
4. **PL/I's forms in lowering** (done 2026-12-01) (patterns 4–9 and 12):
   - a whole bit array filled by `MOVC5`;
   - BIT(1) tests by `BBS`/`BBC`, and constant bits by `BISB2`/`BICB2`;
   - one-character comparisons by `CMPB`, and short moves by
     `MOVB`/`MOVW`/`MOVL`;
   - `S = S || x` appended in place;
   - a pointer's member at a constant offset;
   - `SUBSTR(s, i, 1)` as one byte;
   - constant tests folded.
5. **The analyses** (done 2026-12-01): `internal/flow` shared with FORTRAN (its output
   unchanged), PL/I's graph with every entry, loops, places, and effects
   (Decisions 4 and 5, and question 2's summary).
6. **Forwarding and dead code** (done 2026-12-01).
7. **Linkage** (done 2026-12-01): parameters through AP, the static link only where used,
   a function's value in R0, dummy arguments computed in place.
8. **Common subexpressions and loop invariants** (done 2026-12-01).
9. **Register allocation** (done 2026-12-01), static links included.
10. **Loop forms** (done 2026-12-01): strength reduction for packed and character strides,
    `ACBL` for BY loops, `AOBLEQ` on limits.
11. **GOVAX$PLIRTL's paths** (done 2026-12-01) (the author's answer 5): OPEN's and CLOSE's
    ENVIRONMENT handling (`PLIG$$ENV_PREPARE`, `_MERGE`, `_CLOSE`,
    `PLIG$$IMPLICIT_OPEN`) and PUT's per-statement and per-item paths,
    tuned by hand as the corpus measures them, held to the existing
    oracles. No new entry points, so GSMATCH stays as it is.
12. **Close-out** (done 2026-12-01): the gains against this survey's
    tables, `/OPTIMIZE` the default, PLI-INTERNALS.md's section, PLI-MANUAL.md's.

## Superseded: the provisional subtasks (2026-11-29)

1. Survey. 2. The pass framework. 3. Analyses. 4. Forwarding and dead
code. 5. Common subexpressions and loop invariants. 6. Register
allocation. 7. Loop forms and decimal and string strength reduction.
8. Close-out.

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-12-01:** Subtask 1, the survey, written as Part A for the author's
  review. The corpus and five new kernels (`testdata/opt131/kernels`) were
  measured with Phase 84's per-PC hook, which still applies. Hand-written
  versions (`testdata/opt131/hand`) were assembled, linked, and run, each
  printing what its original printed. GOVAX$PLIRTL's share was named
  routine by routine from a link map made in the scratch worktree.
  `macgen`'s two instruction passes were tried on PL/I's code as it is:
  `Code.Check` held, and every program printed the same. There is no
  separate subtask for them, since they gain little until loops are
  rotated.
- **2026-12-01:** The author's review: answers 1–4 and 6 as recommended.
  GOVAX$PLIRTL's OPEN, CLOSE, and PUT paths are added to this phase as
  subtask 11, against the recommendation (the close-out is now 12).
  /OPTIMIZE is a plain on-or-off qualifier.
- **2026-12-01:** Subtask 2, the pass framework.
  - **The package.** `internal/pli/opt` holds two lists, both empty for
    now: `Passes` over the IR, each followed by `ir.Check`, and
    `CodePasses` over a routine's `macgen.Code`, each followed by
    `Code.Check`. A failure is a panic naming the pass, which the driver
    reports as COMPILERBUG.
  - **How the option reaches it.** `/[NO]OPTIMIZE` (grammar id 3407) and
    `govax pli --optimize`/`--no-optimize` set `pli.Options.Optimize`,
    which is off by default until the close-out (answer 6).
    `lowerProgram` runs `opt.Optimize` after lowering's checks.
    `codegen.Generate` takes `codegen.Options`: `Improve`, the instruction
    passes as a function value, and `Optimize`, for the forms only
    /OPTIMIZE may choose (Decision 7). Only /OPTIMIZE's MACRO file says
    anything of it, in a header line naming the passes.
  - **The harness.** `TestPLIPrograms` and `TestPLIModules` run
    everything both ways, each way on a console of its own.
    - Every program's two outputs must match each other and its `.out`.
    - `go test -v` logs the gain per program.
    - The whole PL/I corpus, both ways and in both paging modes, runs in
      about a second.
  - **The kernels.** They join the harness from
    `testdata/opt131/kernels`, with `.out` files holding the values
    computed outside govax. The survey's `ledger` kernel is now
    `interest`, since the corpus has a `ledger.pli` and the harness names
    programs by file name.
  - **Docs.** HELP PLI, PLI-MANUAL.md, and MANUAL.md's synopsis now describe
    `/OPTIMIZE` and the flags.
- **2026-12-01:** Subtask 3, rotated loops and the instruction passes.
  - **`internal/flow`** is the graph, its dominators, and its natural
    loops, generic over the node type (Decision 3), with its own tests.
    I built it here rather than in subtask 5 because rotation needs loops.
    FORTRAN's `opt` moves onto it in subtask 5.
  - **PL/I's graph** (`opt/graph.go`) has every way in from Decision 1:
    the first block, ENTRY prologues, exported blocks, and LABEL-valued
    blocks nothing else reaches. A `JumpVia` goes to every LABEL-valued
    block.
  - **`Rotate`** is FORTRAN's pass, plus one step FORTRAN left undone: the
    way in gets a copy of the test (`ir.CloneCond`, of longword
    comparisons and And, Or, and Not of them) in place of a jump to it.
    Without the copy, the jump in lands between the step and the test, and
    `macgen.Branches` can't join them into `AOBLEQ`.
  - **The code generator now tells the instruction passes** what they
    need to know:
    - which operands are whole frame slots (`Code.Variables`, in the
      frame by offset);
    - that a parameter's `@SYM(FP)` may overlap anything (Decision 4);
    - which labels nested routines reach (`Code.Outside`, exported blocks).
  - **Two fixes in `macgen`:**
    - An `.ENTRY` in the list (a PL/I ENTRY statement's) is a way in, so
      the sweep of code after a jump keeps it.
    - A `.WORD` line of several values (PL/I's CASEL tables, four to a
      line) is bounded at a word each, and the sweep sees every label it
      names. Before that fix, `gotos` lost two of its CASEL targets.
    - FORTRAN's corpus and tests pass unchanged.
  - **`TestBoundsHold`** in `internal/pli/opt` holds `Code.Bound` to MACRO
    for every corpus program and kernel, both ways: 228 compilations,
    72,612 instructions.
  - **Gains** (instructions, `go test -v`): `matmul` −21.8% (the survey's
    hand version was −21.6%), `sieve` −32.9%, `interest` −18.6%, `textk`
    −16.8%, `nested` −14.2%, `arrays` −47.7%, `recurse` −3.5%.
- **2026-12-01:** Subtask 4, PL/I's forms. All of them apply only under
  /OPTIMIZE (Decision 7). /NOOPTIMIZE's golden files are unchanged.
  - **Lowering** (`ir.LowerWith`, `ir.Options.Optimize`):
    - `fillBits`: a whole packed bit array given a value whose every bit
      is the same becomes a new `Fill` statement (MOVC5 with nothing to
      copy) and one INSV for the last bits. `sieve`'s `FLAGS = '1'B` was
      57,337 instructions a pass and is now two.
    - `appendInPlace`: `S = S || x` stores x where S ends and lengthens S.
      For an x of known length, that is a When: a short move if it fits,
      otherwise as many characters as there is room for. x is computed
      first, and the append writes only past S's characters, so an x that
      reads S (`S = S || S`) is right.
  - **The code generator** (`codegen/optforms.go`):
    - one-bit tests as BBS/BBC (macgen now knows them as branches with
      opposites), and constant bits stored as BISB2/BICB2;
    - one-character comparisons as CMPB, a constant's character as an
      immediate;
    - one-character moves as one indexed MOVB (`SUBSTR(L, I, 1)`);
    - a based member at a constant offset as `4(Rn)`;
    - comparisons of two constants settled when compiling (MOD by a
      constant's `TSTL #13`).
  - **Already there.** Short moves of known length (MOVQ, MOVL, MOVW,
    MOVB) were already the code generator's, so nothing more was needed.
  - **Tests.** `optforms.pli` joins the corpus. It tests the forms' edges:
    - appends cut at the maximum, `S = S || S`, a VARYING x, a SUBSTR;
    - 13 bits filled;
    - '111'B, which fills, and '1'B, which pads to '100'B and doesn't;
    - one-bit tests both ways, character comparisons, MOD's signs, and
      based members.

    Its output was worked by hand and passed as written.
    `TestOptimizeForms` holds each form to /OPTIMIZE's code and keeps it
    out of /NOOPTIMIZE's.
  - **Gains** so far: `sieve` −51.3%, `textk` −27.5%, `nested` −19.3%,
    `matmul` −21.8%, `interest` −18.6%, `arrays` −47.7%, `recurse` −4.0%.
- **2026-12-01:** Subtask 5, the analyses.
  - **FORTRAN on `internal/flow`.** FORTRAN's `opt` now uses it: `Graph`
    wraps `flow.Graph[*ir.Block]` with its Routine, `Loop` and `Edge` are
    flow's, and `graph.go` keeps only what is FORTRAN's (successors with
    assigned GO TO's targets; the entries, from ENTRY, VFEs, and
    unreached assigned blocks). Its tests pass unchanged.
    - **Output check.** Every FORTRAN corpus program, Fortran 90 program,
      and Phase 84 kernel that compiles alone (236) was compiled
      `/OPTIMIZE` by the previous commit's govax and by this one. The
      MACRO was byte-identical but for the header's date and path.
  - **PL/I's places** (`places.go`):
    - a frame slot (this routine's or an outer block's) or a Static, and
      its bytes;
    - constant data, which nothing writes;
    - Anywhere, through an address, which reaches only what an address
      can (`Reachable`).

    UNION and DEFINED need nothing more, since lowering puts them in
    their base's slot at their offsets. Two places through one pointer
    are apart where their constant offsets are.
  - **Effects and the Summary** (`effects.go`, answer 2):
    - the outer slots each routine reaches, through what it calls and the
      ON-units it establishes, to their end;
    - which routines call one the compilation doesn't have;
    - the slots reached by routines whose address goes out (ON-units,
      ENTRY values), which any call may touch, since any callee may raise
      a condition (Decision 5's ON-visible set);
    - the address-taken slots.
  - **A refinement the tests forced.** PUT LIST's descriptors give every
    item's address to GOVAX$PLIRTL, so every variable a program writes
    out was address-taken, and so out of reach of every pass. An address
    that goes only to PLIG$ routines, directly or in a descriptor passed
    only to them, is now `rtl`: those calls touch it, and nothing else
    does. GOVAX$PLIRTL keeps such an address only within one statement's
    calls (GET STRING's target) and never where the program can read it.
    An address that goes anywhere else, to a user procedure or a system
    service, or into a variable by ADDR, is `taken`, and that is answer
    3's escaping storage.
  - **What can raise** (`Effects.Raises`, Decision 5): calls, packed and
    floating operations, conversions, longword arithmetic other than the
    bit operations, and narrowing conversions.
  - **Passes** now get the routine's `Storage`, with the Summary found
    afresh before each pass.
  - **Tests.** `TestSummary` covers a nested program's reaches,
    ON-visibility, and escape. `TestConflicts` covers UNION members,
    based members, and taken slots. `TestRaises`, and
    `TestAnalysesOnCorpus` on 115 programs (299 routines, 226 loops).
- **2026-12-01:** Subtask 6, forwarding and dead code (`forward.go`,
  `deadcode.go`, and `rewrite.go`, a rewriter of what a statement reads).
  - **The steps:**
    - constants and copies forwarded within a block, killed by any write,
      call, or raise that could change them;
    - a place reached through a pointer copied into a temporary, reached
      through the pointer's own slot;
    - a slot of this frame stored once with a constant, forwarded across
      blocks wherever the store dominates;
    - branches on constants made jumps, and unreachable blocks taken out;
    - a longword temporary read once given its value there;
    - dead stores into temporaries taken out, unless computing the value
      can raise.

    Rotate runs first, so the test it copies onto a loop's way in is
    settled. With a constant limit that test goes entirely.
  - **Three bugs the corpus found, one of them a runaway test:**
    - `nonlocal` looped forever. The static link and an ON-unit's argument
      list are read from the frame by nested routines and by
      GOVAX$PLIRTL's condition handler, not by the routine's statements,
      so their stores looked dead. Those slots, the ON-unit table, and
      anything a nested routine reaches are never temporaries now.
    - Also from `nonlocal`: a value that reads a register (R1, the static
      link at entry) was moved past a call. It no longer moves.
    - `refer` and four others went wrong: the address of a place reached
      through a pointer (`MOVAB @$T4[R0]`) reads the pointer's slot, which
      the rewriter didn't see, so the pointer's store looked dead.
  - **The harness runs under a timeout now** (`go test -timeout 240s`,
    and a 300-second wall-clock cap), after the runaway. A survey-style
    sweep with `govax -i 20000000` per program found the culprit without
    waiting on the harness.
  - **Tests.** `TestForward` (the pass's example, ending in `AOBLEQ #64`
    with no test on the way in) and `TestForwardKeepsFrameLinks`.
  - **Gains:** `nested` −24.2%, `recurse` −10.2%, `matmul` −22.2%; the
    others as before.
- **2026-12-01:** Subtask 7, linkage (`linkage.go`).
  - **Parameters through AP.** A parameter slot that holds only the copy
    of its argument's address becomes the argument list's longword
    (`ir.Slot.Arg`, written `@4(AP)`), and the copy goes. The copy stays
    where a nested routine reads the parameter through the static link,
    or where an ENTRY statement makes another argument list.
  - **The static link** is saved and passed only to routines that need
    it: one that reads it (other than to pass it on to a routine that
    doesn't need one), one whose link a nested routine walks, and every
    ON-unit. This is found for the whole program in the Summary
    (`needsLink`).
  - **A longword function's value** stored just before a RETURN is the
    RETURN's value, computed into R0. The slot's other longword was never
    written, so a caller sees the same value. Forward runs again
    afterward.
  - **Results.** FIB is now as the survey's hand version had it, but for
    the result temporaries the caller still stores (MOVQ R0,$Tn), which
    registers may take. `recurse` −36.0% (the survey's hand FIB, −31.3%),
    `nested` −36.5%.
  - **Tests.** `TestLinkage`: FIB through AP with no link and its value in
    R0; a parameter a nested routine reads keeps its copy; a link a
    nested routine walks is kept. The corpus passed both ways first
    time, under the timeout.
- **2026-12-01:** Subtask 8, common subexpressions and loop invariants
  (`cse.go`, `invariant.go`).
  - **Which values.** Both work on longword FIXED BINARY operations of
    constants and loads of the routine's own slots, including the
    argument list's. What may change such a value is forward.go's rule:
    a store, a call that may touch it, or for an ON-visible slot,
    anything that can raise.
  - **CSE** takes the largest value a block computes twice with nothing
    between changing it, then repeats.
  - **Invariant motion** hoists into a new preheader block on the edges
    into the loop, innermost loops first.
    - A computation that can raise moves only from a block that runs on
      every trip, and only if the loop has no calls and writes nothing
      ON-visible (Decisions 5 and 6).
    - Forward runs between two rounds of invariant motion, so that a
      hoisted computation's leftover copy goes and what read it can move
      too.
  - **A bug the corpus found** (`funcs`, `evaluate`, and five others): a
    conversion to a word (CVTLW) had been given a longword temporary. Only
    longword values are taken now.
  - **Tests.** `optloops.pli` joins the corpus, its output worked by hand:
    - a zero-trip loop with a division by zero, which must not divide;
    - an invariant that a called nested procedure changes;
    - two subscripts with a store between them;
    - an ON-unit, entered from a loop, that reads the loop's variable.

    Unit tests: `TestCommonSubexpressions` and `TestLoopInvariants` (a
    division in a block not run on every trip stays).
  - **Gains.** `matmul` −42.8% (the survey's hand version reached −48.9%
    at this stage; its remaining instructions are loads of the temporaries
    into index registers, which registers take). `interest` is unchanged:
    its subscripts' `I*6` is the code generator's scaling of a packed
    element's index, which strength reduction (subtask 10) is for.
- **2026-12-01:** Subtask 9, register allocation (`registers.go`).
  - **Register cells.** A register cell is a slot with `ir.Slot.Register`
    (R6 to R11), held for the routine's whole run. The code generator
    writes it as `Rn`, and a pointer through it as `(Rn)` or `4(Rn)`. An
    index it holds is used in place (`[Rn]`), and the entry mask names it.
    The routine's `Registers` list puts it in the storage map, "kept in a
    register" (Decision 9).
  - **Candidates** are the routine's own four-byte slots that are read and
    written only as whole longwords (or as a pointer). Excluded:
    - slots whose address goes anywhere (answer 3);
    - ON-visible slots, and slots a nested routine reaches;
    - the link, argument-list, and ON-unit table slots.

    Weights are 8 for each enclosing loop, and the top six get registers.
  - **rtl slots.** A slot whose address goes only to GOVAX$PLIRTL (a PUT
    item) is a cell too. Its frame slot stays as its home: it is written
    from the register before each statement that calls a PLIG$ routine,
    and read back after unless the routine only reads (the stream output
    entries) or the statement stores into the cell itself.
  - **The static link** in a register is left for later. Nested routines
    walk it from the frame, so it stays a frame slot.
  - **Three bugs the corpus found:**
    - `heap` and 13 others: the reload after `PLIG$ALLOCATE` undid the
      call's own store of its result into the cell.
    - `oncode`: a PLIG$ call inside a branch's condition (`IF
      LENGTH(ONFILE()) = 0`) can't be synced around, so such homes stay
      in memory.
    - `evaluate`: a FINISH ON-unit that reads an outer variable only by
      passing its address to PUT wasn't counted as reaching it, so the
      variable became a cell the ON-unit couldn't see. Taking an outer
      slot's address now counts as reaching it (`walker.outerAddress`),
      which also fixes the Summary for the passes before.
  - **Tests.** `TestRegisters`: loop variables in cells, AOBLEQ on a
    register, a PUT item's home written first, an ON-unit's variable kept
    in memory.
  - **Gains:** `matmul` −57.0% (reads −68%), `arrays` −63.5%, `nested`
    −41.3%, `textk` −32.3%, `sieve` −51.3% (reads −83%; its instructions
    wait on the BY loop's form, subtask 10).
- **2026-12-01:** Subtask 10, loop forms.
  - **ACBL.** A BY loop of a variable step ends with `I = I + STEP` and
    lowering's `inRange` test, `(STEP >= 0 & I <= LIMIT) | (STEP < 0 & I
    >= LIMIT)`, which is exactly what ACBL does. The code generator writes
    the pair as one ACBL under /OPTIMIZE (`optforms.go`), round a BRW the
    branch pass takes out.
    - For that, the step and the test must end one block. `joinTest`
      (`rotate.go`) joins the rotated test to the latch before it when the
      latch is its only way in.
    - `sieve`'s inner loop is now INSV and ACBL, as in the survey's hand
      version: −74.4% (the survey's −76.5%).
  - **Strength reduction** (`strength.go`):
    - **Where.** A loop's induction variable is a slot the loop changes
      only by adding a constant once. A packed operand's or character
      string's place indexed by it, scaled by more than 1, is indexed
      instead by a temporary: set to I times the scale on the way in,
      stepped just before I is. Longword elements are left alone, since
      the indexed mode scales them.
    - **Safety.** Like invariant motion, it applies only to loops with no
      call and no ON-visible store.
    - **Result.** `interest` −53.3% (the survey's −51.4%): its three
      `MULL2 #6` per trip are one `ADDL2 #6,R7`.
  - **Two cost fixes in registers.go**, after the corpus showed small
    losses (`heap` +6.3%, `loops` +3.4%, a dozen others under 1%):
    - a slot used in no loop gets no register, since a register operand
      in place of a frame operand saves no instruction;
    - a PUT item's register must outweigh its home's copies four to one;
    - its home is written once per run of PLIG$ calls, not before each.

    No program is now slower with /OPTIMIZE.
  - **AOBLEQ on limits** was already the branch pass's, once loops were
    rotated (subtask 3) and their variables in registers.
  - **Tests.** `optby.pli` joins the corpus, worked by hand:
    - BY loops of variable steps up and down, and making no trips either
      way, each leaving the variable where PL/I leaves it;
    - packed and character elements stepped by 2 and by −1.

    Unit tests: `TestACBL` and `TestStrengthReduction`.
- **2026-12-01:** Subtask 11, GOVAX$PLIRTL's paths.
  - **Method.** Measured as the survey did, with the per-PC hook in a
    scratch worktree, RTL PCs named by a link map and the hot offsets
    found in MACRO listings of the modules.
  - **Where the time was.** The OPEN and CLOSE costs were loops over all
    53 ENVIRONMENT options for every file. The PUT path is per call: its
    routines run straight through once per statement and item, with no
    loop to speak of but the digit copy below. That leaves it as it is.
  - **The changes** (no new entry points, so GSMATCH stays as it was):
    - `PLIG$$ENV_MERGE` returns at once when no option is given (most
      files, and SYSPRINT's implicit opening), since no range, conflict,
      or attribute check can then fail.
    - `PLIG$$ENV_PREPARE` finds the given options by FFS over
      FCB_ENVGIVEN rather than testing all 53.
    - `PLIG$$ENV_CLOSE` walks a list of the four FAB CLOSE options
      (`CLOSE_CODES`) rather than the whole table, and none when nothing
      was given, since no CLOSE option is on by default.
    - `FIXED_TEXT` (`PLIRTL_EDIT`, every F-format and LIST number) skips
      leading zeros with SKPC and copies digits with MOVC3, in place of
      byte loops.
    - The condition handler's MAP search tests the masked value for the
      table's end, one instruction less per entry.
  - **Result.** The corpus's 127 programs, without /OPTIMIZE (the RTL is
    the same both ways), went from 6,136,472 instructions to 5,890,613
    (−4.0%), about 28% of what the survey measured in GOVAX$PLIRTL. All of
    the corpus, the modules, the variants, and the RTL's own tests pass.
- **2026-12-01:** Subtask 12, the close-out.
  - **The default.** `/OPTIMIZE` is the PLI command's default, set unless
    `/NOOPTIMIZE` is given, as FORTRAN's is. The whole test suite passes
    with it (`go test ./...`), and no PL/I test runs over 30 seconds
    (`tools/testtimes`, 361 tests).
  - **Docs:**
    - HELP PLI and PLI-MANUAL.md's chapter 3 give the default;
    - PLI-MANUAL.md's chapter 15 says what `/OPTIMIZE` does and what it doesn't
      change;
    - PLI-INTERNALS.md's chapter 15 is the optimizer, pass by pass;
    - PERFORMANCE.md has GOVAX$PLIRTL's study;
    - CLAUDE.md names `internal/pli/opt` and `internal/flow`.
  - **"Where things stand"** above has the gains against the survey's
    hand versions, and what is left.
