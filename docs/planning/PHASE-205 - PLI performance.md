# Phase 205 — PL/I performance

**Status:** in progress. Planned 2026-12-24, at the author's request. Needs
Phase 131 (the PL/I optimizer), whose decisions stand here unless a
decision below says otherwise. No PL/I compiler on VMS is available to
compare with, so govax is measured against itself.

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

See the progress log. This section is written at the close-out.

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
3. **Regrouping never adds a condition.** FIXEDOVERFLOW is raised by any
   intermediate that overflows, so `(X + 1) + 2` may become `X + 3`, which
   overflows exactly when it did, but `(X - 5) + Y` may not become `(X +
   Y) - 5`, whose first sum may overflow when nothing did before. The
   second kind is done only where the operands' ranges prove that no
   intermediate can overflow (constants, FIXED BINARY(15) loads, MOD by a
   constant, DO variables with constant limits), or in a subscript, as
   Phase 131's Decision 6 has it. A regrouping may remove an overflow of
   an intermediate whose final value fits. Floating and decimal
   expressions aren't regrouped, since rounding and truncation make the
   grouping part of the answer; their constant operations are folded only
   where the result is exact.
4. **Live ranges, not variables, get registers.** A variable's uses are
   split into webs, each web a candidate of its own, colored by an
   interference graph over R0 to R11. What an instruction changes (R0 to
   R5 for `MOVC3`, R0 and R1 for `CALLS`) interferes with what is live
   across it, and the code generator's own temporaries take what is free
   at each statement.
5. **A register must earn its save.** Each of R2 to R11 in the entry mask
   is a write and a read on every call, which matters more than anything
   else in a small procedure. The allocator weighs it.
6. **A program compiled both ways at random** (`TestPLIOptimizerRandom`)
   joins the corpus as a test: a generator writes programs of the shapes
   the passes work on, each run with and without `/OPTIMIZE`, and the two
   must print the same. The corpus alone can't cover the interactions of
   this many passes.
7. **`/DEBUG` with `/OPTIMIZE`**: the debugger's table can say one register
   for a variable. A variable with several webs is given its register only
   if they all got the same one; otherwise the table says its frame slot,
   as for a variable the optimizer took out.
8. **The images written in PL/I** (PCALC, TYPE, WHAT, MOUNT, and
   DISMOUNT) are rebuilt with each subtask that changes the compiler's
   code, so that the tree is always consistent.

# Subtasks

1. **Survey**: the kernels, the baseline, this Part A. (done 2026-12-24)
2. **Random programs both ways**: the generator and its test, first, so
   that every later pass is held to it. (done 2026-12-24)
3. **Instruction selection**: indexed modes on any base register, tests
   the condition codes make needless, `BLBS`/`BLBC`, floating zeros and
   short literals, no empty frames.
4. **Expressions**: regrouping and folding with ranges, identities, MOD's
   forms, constants in subscripts moved into displacements.
5. **What a call can reach**: confined slots, and parameters' points-to
   sets.
6. **Words widened**: FIXED BINARY(15) and (7) variables kept as
   longwords.
7. **Common values across blocks**, addresses and the static link among
   them.
8. **The register allocator**: webs, coloring, floating values and pairs,
   R0 to R5, the cost of saves.
9. **Loops**: induction variables of any linear subscript, element
   addresses as invariants.
10. **Linkage**: FLOAT and BIT values returned in registers; small
    internal procedures expanded in line, if the measurements still call
    for it.
11. **PLIGRTL**: the string routines' loops and the stream output path.
12. **Close-out**: the final table, the manuals, PLAN.md.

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
