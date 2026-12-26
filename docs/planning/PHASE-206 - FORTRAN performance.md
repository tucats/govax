# Phase 206 — FORTRAN performance

**Status:** done 2026-12-26 (subtasks 1 to 6, 10, 11, and 13; 7 and 12 in
part; 8 not done; 9 tried, measured, and not adopted: "Where things
stand"; subtasks 6, 9, and 10 were taken up after the close-out, at the
author's word). Planned 2026-12-25, at the author's request: do
for the FORTRAN compiler what Phase 205 did for PL/I, with that phase as
the template. Needs Phase 84 (the FORTRAN optimizer), whose decisions
stand here unless a decision below says otherwise. No FORTRAN compiler on
VMS is available to compare with, so govax is measured against itself.

## Goal

The largest overall gain in the speed of compiled FORTRAN programs that
`/OPTIMIZE` can give, in this order:

1. **Fewer memory references:** block moves that copy less or copy
   nothing, more values in registers, and registers that cost a routine
   less to save.
2. **Fewer instructions:** constant parts of expressions regrouped and
   folded, common values computed once, shorter instruction sequences,
   calls expanded in line.
3. **A faster FTNRTL**, where programs spend their time in it.

`/NOOPTIMIZE`'s code doesn't change.

## Non-goals

- Changing what a correct program prints, or which conditions it raises.
- The PL/I compiler. What the two compilers share (`internal/macgen`,
  `internal/flow`) changes only in ways PL/I's tests hold.
- Modelling a real VAX's instruction timing.

## Where things stand

Done 2026-12-26. Against the compiler as the phase found it
(instructions, references):

| | Before | After | |
|---|---:|---:|---:|
| The fifteen kernels, instructions | 16,532,837 | 15,003,586 | -9.2% |
| The fifteen kernels, references | 17,516,690 | 10,109,157 | -42.3% |
| The corpora, instructions | 52,025,501 | | -0.1% |
| The corpora, references | 71,730,071 | | -0.9% |
| FCALC, instructions | 73,353,651 | 64,556,899 | -12.0% |
| FCALC, references | 329,686,472 | 99,500,316 | -69.8% |
| FCALC.EXE, bytes | 262,655 | 298,495 | +13.6% |

(The corpora's programs changed in number as the phase added six, and a
first RUN's setup moves from one program to another with the shards, so
they are compared program by program and given as percentages.) By
kernel, references: `dtypes` -86.1%, `whet` -77.5%, `leaves` -73.9%,
`intmix` -57.5%, `chartext` -37.2%, `arrayops` -34.7%, `recurs` -6.4%,
`subs` -2.6%, `chains` -2.4%, and the rest (`matmul`, `sieve`, `textk`,
`dnewton`, `fmtio`, `stencil`) under 1%: Phase 84 had those. By
instructions the largest are `dtypes` -39.1%, `leaves` -33.8%, and
`intmix` -27.3%, the last of them subtask 6's. `whet` is subtask 10's (it
was -18.2%), and so is a sixteenth kernel written for it, `elemloop`,
which isn't in the table since the baseline never ran it: against the
compiler before that subtask, 47.8% fewer references and 2.9% more
instructions.

**What was done:** subtasks 1 to 6, 10, and 11 whole; of 7, a register
weighed against its save (with subtask 4); of 12, VERIFY's and SCAN's
table; 13.

**What wasn't, and why.** After subtask 11 FCALC's references are a third
`CALLS` and `RET`, nearly all of them calls from one module to another,
which a compiler that has one file's routines can't expand; none of the
subtasks below reaches those. Each is still worth doing for the kernels
it was written for.

- **6, expressions:** done after the close-out (the log's last entry).
  What it left: only longwords have ranges (not INTEGER\*2 or BYTE); a
  division by a power of two, or a multiplication by one, of a number
  that isn't negative could be a shift, which is the same number of
  instructions and references and so wasn't made; an arithmetic IF with
  one way ruled out keeps all three; the index of an array statement's
  own loop isn't marked as a DO variable's step is, so its range is
  unknown past a limit that isn't constant; and the ranges are used only
  by the pass that finds them (the allocator and `forward` could ask).
- **7, the rest:** *R0 to R5 for values no call crosses* was a mistake of
  the survey's: the calling standard has a routine preserve R2 to R11, so
  R2 to R5 cost an entry mask bit exactly as R6 to R11 do, and R0 and R1
  are the expressions'. Nothing to do. *A dummy argument's address
  outside loops:* real, and now the largest thing in FCALC's own code
  that isn't a call (`MOVL #1,R0` and `@Q(AP)[R0]` for each field of a
  record dummy, where `4(R6)` would do). The allocator's address
  candidates are per loop (`findAddresses`); one for the whole routine
  needs its conflicts worked out with the cell candidates'.
- **8, what a call can reach:** a local passed to a procedure of the file
  that only reads and stores through its dummy stays "taken for good"
  (Phase 84's Decision 7). Expansion took the commonest cases, since an
  expanded call passes nothing. Not started.
- **9, common values across blocks:** built after the close-out,
  measured four ways, and not adopted (the log's last entry). Made safe,
  it saves 0.03% of FCALC's instructions and nothing in the kernels;
  made bolder, it trades instructions for references in the two kernels
  it changes and upsets the allocator's choices in others. The pass as
  it was tried is `testdata/opt206/measure/commonvalues.go.txt`. What
  would change the answer: more registers for a loop than six, or an
  element whose subscript changes with the loop held through one
  iteration (a store and the reads after it in other blocks:
  `stencil`'s `N(I,J)`), which is a different pass.
- **10, an array element held in a register through its loop:** done
  after the close-out (the log's last entry). What it left: an element
  is held only where the loop's first iteration is sure to use it before
  any call, so a loop that begins with a call holds nothing; a REAL
  element that the loop only stores into isn't held (its load would be a
  floating move of what may be no number); an element read in a loop
  that stores into the same array by a subscript that changes
  (`A(I,J) = A(I,J) - A(I,K)*A(K,J)`, J the loop's) stays in memory,
  since the ranges of the two subscripts aren't compared; a store just
  before the loop isn't joined to the load (`S(J) = 0` and then
  `$E1 = S(J)`: a read that needn't be); and the loop pays two moves each
  time it starts, which a loop of one or two iterations doesn't earn
  back in instructions (`elemloop`'s 2.9%).
- **12, the rest:** a table made when compiling for a constant SET of
  VERIFY and SCAN (a new entry point; FCALC's sets are constants), and
  what a formatted I/O statement pays before it moves a character
  (`fmtio` is unchanged by the phase).

**Follow-ups found on the way:**

- **Expansion across files.** A module's file would have to carry its
  small procedures' code for the files that use the module. This is the
  one thing left that would move FCALC much.
- **A callee's record filled field by field** isn't expanded:
  `usedUnassigned` wants a variable assigned whole before any use, and a
  store to a field is a use of the rest. Following ranges of bytes would
  let such functions in.
- **Straight-line blocks aren't joined** after an expansion, so a logical
  function's value is still made 0 or -1 in one block and tested in the
  next (`CLRL`, `MNEGL`, `BLBC`, where the comparison's own branch would
  do). The blocks differ in their `Inline`, which is a block's; joining
  them wants that told by statement.
- **A VMS round** for the six corpus programs the phase added
  (`optlives`, `optcalls`, `optinline`, `optranges`, `optelem`, and Fortran 90's `optmoves`:
  `ftn86AwaitingVMS`, `f90rAwaitingVMS`), and to compare optimized
  builds' code addresses again, which the oracles now mask.
- **Question 5** below, for the author: `/DEBUG` with `/OPTIMIZE` expands
  no call.

# Part A — the survey (2026-12-25)

## The benchmarks

| Set | What it is |
|---|---|
| `testdata/opt84/kernels` | Phase 84's five kernels |
| `testdata/opt206/kernels` | ten new ones, for what those don't show (below), and `elemloop`, written for subtask 10 |
| `testdata/fortran`, `testdata/fortran90` | the corpora: the correctness test, and the cost of short programs |
| FCALC | 11,000 lines of Fortran 90 in sixteen modules, run on its nine scripts: the one realistic program |

The new kernels, with expected output from an independent model in Python
(`testdata/opt206/model.py`). Each matched its expected output on its
first run, compiled both ways:

| Kernel | What it shows |
|---|---|
| `dtypes` | derived-type values returned by small functions and assigned: FCALC's shape |
| `leaves` | small REAL\*8 functions that call nothing, their work in local variables |
| `stencil` | subscripts that differ by constants |
| `arrayops` | whole arrays, sections, WHERE, and the array functions |
| `chartext` | CHARACTER substrings, INDEX, comparisons, concatenation |
| `recurs` | RECURSIVE procedures, whose variables are in the frame |
| `chains` | pointers, chains of nodes, SELECT CASE |
| `intmix` | integers in straight lines and GO TO loops, constants scattered through expressions, MOD |
| `fmtio` | formatted records written and read in memory: FTNRTL's format interpreter |
| `dnewton` | REAL\*8 scalars in loops |

`testdata/opt206/measure` has what measures: Phase 205's patch for the
engine's counters, a profiler for FCALC that names routines from the
link map, and the script that compares a tree with the baseline.

## How it is measured

As Phase 205 settled it (its Decision 9 and its three "how it is
measured" entries). A **memory reference** is one read or write of data,
of any size: `@4(AP)` is two, `(R0)` one, a register or a constant in the
instruction none. A `MOVC3` counts a read and a write for each byte. A
`CALLS` and its `RET` are twelve, and two more for each register the
entry mask saves. The measuring clone leaves out what depends on where
code and data happen to lie (page table reads, a value that crosses a
page, the instruction stream). Passes are judged by references first and
instructions second.

A corpus program's references are the lowest of its runs (paging on and
off), because the first RUN on each of the test's consoles pays for
setting up.

## The baseline

With `/OPTIMIZE`, as Phase 84 left it (and Phases 85 to 114 extended it
to the whole of Fortran 90):

| Program | Instructions | References |
|---|---:|---:|
| `matmul` | 696,761 | 680,134 |
| `sieve` | 3,051,347 | 881,484 |
| `subs` | 1,857,010 | 1,663,766 |
| `whet` | 1,722,167 | 1,768,248 |
| `textk` | 249,126 | 123,739 |
| `arrayops` | 595,724 | 512,552 |
| `chains` | 692,266 | 574,787 |
| `chartext` | 588,144 | 1,182,844 |
| `dnewton` | 270,107 | 52,073 |
| `dtypes` | 601,941 | 3,222,909 |
| `fmtio` | 1,369,722 | 1,872,618 |
| `intmix` | 1,677,659 | 121,763 |
| `leaves` | 2,009,604 | 3,298,742 |
| `recurs` | 604,008 | 1,180,533 |
| `stencil` | 547,251 | 380,498 |
| The fifteen kernels | 16,532,837 | 17,516,690 |
| The corpora, 240 programs | 52,025,501 | 71,730,071 |
| FCALC, nine scripts | 73,353,651 | 329,686,472 |

FCALC spends 80% of its instructions in its own code and 19% in FTNRTL
(14.0 million). Its image is 262,655 bytes.

## Where FCALC's references go

FCALC makes 4.5 references for each instruction, where PCALC (the same
program in PL/I) made 2.5 before Phase 205. Two things account for
three quarters of them:

- **Block moves: 57%.** `MOVC3` makes 187 million of the 330 million
  references. FCALC's values are derived types, `VALUE` of 32 bytes and
  `QUANTITY` of 96, assigned whole: 705,000 moves of 96 bytes (192
  references each, 41% of all references) and 727,000 of 32 bytes (14%).
  Most are a function's value copied from the temporary the function
  built it in:

  ```
  ;   93      q = scalar_quantity(real_value(x))
          PUSHAG  @FCARRAYS.REAL_QUANTITY.X(AP)
          PUSHAB  FCARRAYS.REAL_QUANTITY.$T2
          CALLS   #2,G^FCVALUES.REAL_VALUE
          PUSHAB  FCARRAYS.REAL_QUANTITY.$T2
          PUSHAB  FCARRAYS.REAL_QUANTITY.$T1
          CALLS   #2,G^FCARRAYS.SCALAR_QUANTITY
          MOVC3   #96,FCARRAYS.REAL_QUANTITY.$T1,@FCARRAYS.REAL_QUANTITY.Q(AP)
  ```

  `SCALAR_QUANTITY` could have built its value in Q. And a routine with
  one `MOVC3` anywhere saves R2 to R5 on every call, since the
  instruction changes them.
- **Calls: 20%.** 3,394,189 calls in 73 million instructions, one every
  22, as in PCALC. A `CALLS` averages 11.2 references and a `RET` 9.0:
  the entry masks save 4.2 registers a call on average. Of FCALC's 337
  routines, 45 save all of R2 to R11 and another 87 save six or more.
  `R_ADD`, a leaf called 140,000 times, saves eight registers to hold
  three REAL\*8 values.

Of FCALC's own code, `MOVL` is 16% of the instructions, `MOVG` 10%,
`PUSHAB` 6%, and the linkage (`CALLS`, `RET`) 11%.

## What the generated code wastes

1. **A function's value of a derived type is built in a temporary and
   copied** (above), though the function reaches its value through an
   address it is given, which could be the target's.
2. **Records are moved a byte at a time.** `MOVC3 #32` is 64 references;
   four `MOVQ`s are 8.
3. **Every variable has a home in memory that is kept up**, by Phase 84's
   Decision 6 (VAX FORTRAN keeps a variable's value from one call to the
   next). But most locals are set before they are read on every path,
   and nothing outside the routine can reach them: the value such a
   variable has at RETURN is one nothing ever reads. `CLEAN`'s X and Y,
   `R_ADD`'s S, and `LEAVES`' locals are stored and read back each time.
4. **Registers that cost more than they save.** Each of R2 to R11 in an
   entry mask is a write and a read on every call. The allocator has only
   R6 to R11, which are always saved, and never R0 and R1, which cost
   nothing in a routine that calls nothing while the value is wanted.
5. **A local passed to any routine is in memory for good**, in every
   loop with a call (Decision 7's "address-taken is for the whole unit").
   `dtypes`' I is passed once, in a branch taken 6 times in 3,000, and is
   read from memory five times a trip; a DO loop whose variable is passed
   keeps its count as well.
6. **A call's value goes through a move:** `MOVL R0,R7` then `ADDL2
   R7,K`; a LOGICAL function's value is stored in memory and tested there
   (`MOVL R0,$T5`, `BLBC $T5`).
7. **A dummy argument's address is read at each use** outside a loop:
   `MOVL Q(AP),R0` three times in four statements of `SCALAR_QUANTITY`,
   and `MOVL #1,R0`, `MOVG @Z(AP)[R0],Y` for a constant subscript.
8. **Constants aren't regrouped.** `S + 1 + T + 2` is three additions;
   `2*T*4 + T*1 + 0` four instructions.
9. **`MOD(I, 8)`** is `DIVL3`, `MULL2`, `SUBL3` even where I can't be
   negative (a DO variable from 1); for a power of two it is one `BICL3`.
10. **Floating constants read from memory** that an instruction can hold:
    `MOVG $KF5,R0` for 0, where `CLRG R0` reads nothing; the VAX's short
    literals (0.5, 1.0, 100.0).
11. **Common values only within a block.**
12. **A stepped index copied before each use:** `MOVL R8,R7` then three
    uses of R7.
13. **Small procedures called for a few instructions' work.**
    `IS_REAL` is five instructions and costs twelve references to call;
    `REAL_VALUE`, `SCALAR_QUANTITY`, and `IS_ARRAY` are called 150,000 to
    280,000 times each from their own modules.
14. **FTNRTL's byte loops and per-statement work.** `FTN$VERIFY` is a
    loop of six instructions a character (1.45 million instructions of
    FCALC's run; the VAX has `SPANC`), and `fmtio` gains nothing from
    `/OPTIMIZE` because all its time is in the format interpreter.

# Decisions

1. **Phase 84's decisions stand** except as said here: its Decision 7
   (what may change a place), Decision 8 (faults aren't moved onto paths
   that had none), Decision 9 (ASTs and handlers: VOLATILE is how a
   program says a variable must be right at every moment), and its
   answer 1 (dummy arguments don't alias).
2. **A variable's value is kept from one call to the next only where a
   later call could read it.** Phase 84's Decision 6 keeps every
   variable's memory home up to date at RETURN, because VAX FORTRAN
   retains values. A later call reads the old value only if some path
   from an entry point reads the variable before storing it. Where no
   path does, and nothing else can reach the storage (its address isn't
   taken, it isn't in COMMON or a module, it shares storage with nothing,
   an internal procedure doesn't reach it, it has no initial value that a
   path reads, and it isn't VOLATILE), the value it has at RETURN is
   unobservable: such a variable is treated as the compiler's own cells
   are. A variable the program names in a SAVE or STATIC statement, or
   one of a unit with a SAVE of everything, is left as it was: the
   declaration asks for the storage (added in subtask 4, for a program
   that calls itself through a dummy procedure and counts on it). This is the rule `deadcode.go` already states ("a place live on
   entry is live at every exit"), applied to the program's variables. A
   debugger at the `.MAR` level sees it in the storage map, as it sees
   Phase 84's register cells.
3. **A function's value is built where it is assigned**, when the
   function can't see the target by another name: the target is a local
   of the caller that isn't among the call's arguments (by Decision 7's
   extents), isn't in COMMON or a module, isn't a pointer's target
   (TARGET) or VOLATILE, and isn't reached by an internal procedure; or
   it is the caller's own value, which the caller itself was given the
   address of. The function stores its value's parts as it computes them,
   so a caller that reads the target after a fault or an unwind out of
   the call finds it partly assigned, where `/NOOPTIMIZE` leaves it
   unchanged until the call returns. As with Phase 84's register cells,
   VOLATILE is how a program asks otherwise.
4. **A record moved whole is moved in pieces where the pieces can't
   differ from the whole.** `MOVC3` moves as though the source were read
   first, so pieces are right only where the two places are the same
   place or share nothing. The standard requires that of an assignment
   of one variable to another of the same type, and Decision 7's extents
   say when two places could partly overlap (EQUIVALENCE, a union's
   maps): those keep `MOVC3`. Up to 128 bytes go by `MOVQ`, `MOVL`,
   `MOVW`, and `MOVB`, low addresses first. The limit is a judgment: 96
   bytes are twelve `MOVQ`s for one `MOVC3`, 24 references for 192, and
   the routine no longer saves R2 to R5; past 128 the instructions cost
   more than the references they save by any clock.
5. **A register must earn its save** (Phase 205's Decision 5): each of R2
   to R11 in the entry mask is two references on every call. R0 and R1
   are free where no call and no instruction that changes them comes
   while the value is wanted.
6. **A program compiled both ways at random** (`TestFortranOptimizerRandom`)
   joins the corpora as a test, as Phase 205's Decision 6: a generator
   writes programs of the shapes the passes work on, each run with and
   without `/OPTIMIZE`, and the two must print the same.
7. **FCALC.EXE is rebuilt with each subtask that changes the compiler's
   code**, so that the tree is always consistent (`go generate
   ./internal/fcalc`; its `TestCommittedImage` holds the image to the
   sources).
8. **Each commit leaves the tree working** (the author's rule for this
   phase): a subtask is committed only when it is complete and its tests,
   the corpora both ways, and the random programs pass.
9. **The passes are written to be read** by someone who hasn't written a
   compiler, as Phase 205's Decision 11: each file opens with what the
   optimization is, a FORTRAN example with the code before and after, why
   it is safe and what it refuses, and its terms are defined where
   they're first used.
10. **Integer arithmetic may be regrouped freely** unless the unit is
    compiled `/CHECK=OVERFLOW`: FORTRAN's integer overflow isn't enabled
    otherwise (Phase 84's Decision 8), so `(X + 1) + 2` and `X + 3` are
    the same value for every X. With `/CHECK=OVERFLOW` only regroupings
    that overflow for exactly the same values are made. Floating
    expressions aren't regrouped: rounding makes the grouping part of the
    answer.
11. **Tracebacks keep their rows** when a call is expanded in line, by
    Phase 205's records (`dbgsym/inline.go`), or nothing is expanded.
    *(Added 2026-12-26, subtask 11.)* With `/DEBUG`'s symbols no call is
    expanded, as Phase 205's Decision 7 has it for PL/I: the debugger
    steps by calls, and a breakpoint at a routine must stop every call of
    it. This is the one thing `/DEBUG` changes in the code of a program
    compiled `/OPTIMIZE`; Phase 85's rule that it changes nothing
    (`TestDebugChangesNoCode`) is kept for everything else, by comparing
    with a compilation that expands nothing. (Tried the other way first,
    the calls expanded under `/DEBUG` too: the debugger's
    `TestFortranLoopRegister` then ran past its breakpoint at a routine
    whose only call was gone.) A question for the author, 5 below.

12. **A range that could pass either end of a longword is no range**
    *(added 2026-12-26, subtask 6)*. Integer overflow isn't trapped
    (Decision 10's premise), so a sum or a product that could overflow
    has wrapped, and programs rely on it (a random number generator's
    `SEED*1103515245 + 12345`). The one sum taken not to wrap is the
    step of a DO variable (`ir.Assign.Steps`): the language forbids its
    overflow, `do limits` already takes a program at its word there
    (FORTRAN-MANUAL.md's section 9, "A DO limit equal to the largest
    integer"), and without it a DO loop to a limit that isn't constant
    would say nothing of its variable.

## Questions for the author

The work goes on with the recommended answer to each; a different answer
changes the subtask named. **The author reviewed the first four on
2026-12-26 and agreed with the recommended answer to each.**

1. **Decision 2** (subtask 4) gives up a memory home that Phase 84
   promised for every variable. Nothing a conforming program can do reads
   it, but a person looking at `$LOCAL` in the debugger after a routine
   returns finds the old contents. **Recommended:** as decided; the
   storage map says which variables these are.
2. **Decision 3** (subtask 3): a target partly assigned if the function
   faults. **Recommended:** as decided.
3. **Decision 4's limit** of 128 bytes trades instructions for
   references: FCALC runs about 10% more instructions for about 45% fewer
   references. **Recommended:** as decided, by the measure the author set
   for Phase 205.
4. **A local given to a call** (subtask 8) is "taken for good" by Phase
   84's Decision 7, because a routine may keep an address
   (ASSOCIATEVARIABLE, an IOSB, an AST's argument). **Recommended:** keep
   that for routines the compiler can't see, and for a procedure of the
   same compilation that only reads and stores through its dummy
   argument (or passes it on to others that do), take the variable to be
   touched only during those calls, as Phase 205's Decision 2.

5. **`/DEBUG` with `/OPTIMIZE`** (subtask 11, asked 2026-12-26, after
   the author's review of the four above): calls aren't expanded in line
   with `/DEBUG`'s symbols, so a program debugged that way runs code that
   differs from its `/OPTIMIZE` build by those calls. The other choice
   keeps the code the same and has a breakpoint at a small routine never
   reached. **Recommended, and followed:** as Decision 11 says, by Phase
   205's precedent. One argument changes it (`opt.Optimize`'s `expand`).

# Subtasks

1. **Survey:** the kernels, the baseline, this Part A. (done 2026-12-25)
2. **Random programs both ways:** the generator and its test, first, so
   that every later pass is held to it. (done 2026-12-25)
3. **Block moves:** a function's value built where it is assigned; a
   record moved in pieces; entry masks that no longer save R2 to R5.
   (done 2026-12-25)
4. **Variables nothing reads after RETURN** (Decision 2): their stores
   dead, and registers for the whole routine; each of such a variable's
   separate lives a cell of its own; a register weighed against its save
   (the first step of subtask 7, needed here). (done 2026-12-25)
5. **The cheap forms:** a call's value used from R0, with lowering's
   temporaries split into their separate uses first; a floating zero
   returned without a read. (done 2026-12-26; a constant subscript of a
   dummy argument is subtask 7's, the address in a register)
6. **Expressions:** constants regrouped and folded, identities, MOD's
   forms, with ranges of values where a rule needs them. (done
   2026-12-26, after the close-out)
7. **Registers that earn their save:** a register's cost in the entry
   mask weighed against its uses; R0 to R5 for values that no call or
   string instruction crosses; a dummy argument's address outside loops.
   *(The first done 2026-12-25, with subtask 4; the second withdrawn, the
   third not done: "Where things stand".)*
8. **What a call can reach:** arguments confined to procedures of the
   compilation; an I/O statement taken to touch only what it is given.
   *(Not done.)*
9. **Common values across blocks.** *(Tried 2026-12-26, after the
   close-out, and not adopted: the log's last entry.)*
10. **Loops:** an array element held in a register through its loop.
    (done 2026-12-26, after the close-out)
11. **Calls expanded in line:** module procedures, internal procedures,
    and external procedures of the same file, with the traceback's record
    of them. (done 2026-12-26)
12. **FTNRTL:** VERIFY's and SCAN's loops, and what each formatted I/O
    statement pays before it moves a character. (VERIFY's and SCAN's
    table done 2026-12-26; the rest not done)
13. **Close-out:** the final table, FORTRAN-INTERNALS.md's section 41 (a
    section of the phase's own, as the later phases have, not section
    16), FORTRAN-MANUAL.md, PERFORMANCE.md, PLAN.md, CLAUDE.md. (done
    2026-12-26)

# Progress log

- **2026-12-25:** Planned. Subtask 1: ten kernels written, their expected
  values computed in Python before their output was compared, and all ten
  agreed on the first run, compiled both ways. FCALC profiled by routine
  and by instruction in a scratch clone with Phase 205's measuring patch.
  The kernels join `TestFortranPrograms`.
- **2026-12-25, subtask 2:** `TestFortranOptimizerRandom`
  (`internal/console/fortranrandom_test.go`): a module and a main program
  in free form, with module procedures that take arguments by reference,
  internal procedures that change the main program's variables by host
  association, a recursive function, derived types assigned whole and
  returned by functions (to variables, elements, and a function's own
  argument), arrays and overlapping sections, CHARACTER substrings that
  overlap, a pointer and its target, two arrays that share storage, and
  procedure variables that carry a value from one call to the next. A
  value's bound is kept as it is written, so nothing overflows, and the
  programs keep the standard's rules for arguments, which the optimizer
  relies on. 64 run in a plain `go test` (2 seconds); `GOVAX_FTN_RANDOM=800`
  runs that many in 13. Phase 84's optimizer passes 800; with one of its
  rules broken on purpose (a local whose address is taken, not reread
  after a call), 8 of 200 programs print something else.
  - **Found on the way, a bug older than the phase:** a variable named
    `L40` and a statement labeled 40 in one program unit were both the
    MACRO symbol `unit.L40`, and the program didn't assemble (COMPILERBUG),
    with or without `/OPTIMIZE`. The third random program had both. The
    label is `unit.L.40` where a variable or a dummy argument has its
    name (`codegen`'s `blockLabel`, `TestLabelNamedAsVariable`); no other
    program's code changes.
  - **`TestNoF90Unchanged`** holds every fixed-form source under
    `testdata` to a digest of what the compiler makes of it, each way of
    compiling (`internal/fortran/testdata/nof90.sum`). The new kernels'
    digests are added here (the plan's commit left them out, and the test
    failed until this one). Each later subtask that changes `/OPTIMIZE`'s
    code rewrites the file, and its `noopt` lines must not change.
- **2026-12-25, subtask 3: block moves.** Against the baseline
  (instructions, references): FCALC +1.0% and -59.8% (74,106,547 and
  132,668,520; its image 265,727 bytes, from 262,655); the kernels +0.5%
  and -13.3% (`dtypes` +4.9% and -59.9%, `chartext` +6.7% and -33.2%,
  `chains` +0.9% and -2.4%); the corpora unchanged in instructions and
  -0.1%.
  - **`results`** (`opt/results.go`, after `one character`). A call whose
    function returns through a hidden first argument (`ir.Call.Hidden`,
    which lowering now sets) and whose value is then copied from the
    temporary (a record's `CharMove`, a COMPLEX\*16's load and store) is
    given the target's address instead, and the copy goes, by Decision
    3's rules. A temporary serves many statements, so the pass first
    finds the temporaries that no block reads before a statement of that
    block has set them (`resultTemporaries`), and then looks ahead in the
    block from the copy to the temporary's next use. Decision 3 named
    only the caller's own value among dummy arguments; any dummy argument
    is taken, since by Phase 84's answer 1 no other name reaches what a
    dummy points at while the routine runs. An element is built in place
    only if finding it reads nothing a call may change (the address is
    found before the call now).
  - **`moves`** (`opt/moves.go`, after `dead code`, since `forward`
    makes lengths constants) marks a `CharMove` of one constant length,
    2 to 128 bytes, `Pieces` where the two places share nothing
    (`Conflict`), or where lowering marked it a whole record's assignment
    (`CharMove.Whole`) and the two are in one variable whose type has no
    union, or are plainly the same bytes. CHARACTER moves of a known
    length go the same way (`T = WORDS(J)`, 12 bytes: 4 references for
    24). The code generator's `movePieces` writes `MOVQ`s, then a `MOVL`,
    `MOVW`, and `MOVB` for what is left, a place with a subscript or
    behind a dummy argument having its address computed once.
  - **Decision 4, made exact.** First written as "the same offset, or
    offsets a record's length apart" for two places in one array. That
    is wrong for a union: `RA(I).S2 = RA(J).S1`, two fields laid over
    each other four bytes apart, are at offsets that say nothing once
    the subscripts are added. Two places in one variable with a
    subscript are taken for the same or separate records only if the
    variable's type has no union at any depth (`hasUnion`).
  - **What is left of FCALC's references:** calls are now 40% of them
    (`CALLS` 31.4 million, `RET` 21.7 million), `MOVL` 7.7%, `MOVG` 6.2%.
    The entry masks lost R2 to R5 where a `MOVC3` was the only reason
    for them: a `CALLS` averages 9.3 references, from 11.2.
  - **Tests:** `TestResults` (each of Decision 3's rules, as a call that
    builds in place or keeps its temporary), `TestResultsRecursive`,
    `TestResultsCode`, `TestMoves`, `TestMovesCode`; each of eleven guards
    was then broken on purpose, and each failed a test. The corpus's new
    `optmoves.f90`, worked by hand, which matched on its first run, all
    four ways: functions that read, while building their values, the
    variable assigned (an argument, a module's variable, a pointer's
    target, the host's variable, a recursive function's static variable),
    and moves that overlap in part (a union's fields, a string moved up
    over itself). 1,600 random programs both ways; `TestPassesOnCorpus`
    holds a second run to no change. FCALC.EXE is rebuilt, and
    `nof90.sum` rewritten: 352 digests change, none of them `noopt`.
  - **The VMS rounds' tests** (`go test ./...`, in a second worktree):
    - `TestF90RProcedure` wants every Fortran 90 corpus program in the
      round's procedure: `go run testdata/f90r/gen.go` adds `optmoves`,
      and `f90rAwaitingVMS` lists it for the next round. The generator
      still wrote MOUNT with the container as its second parameter,
      which Phase 191 changed in the files it writes but not in it; it
      writes `/CONTAINER` now. `testdata/ftn86/gen.go` has the same old
      form and wasn't run: left for whoever next adds a FORTRAN-77
      program.
    - `TestFTN86Oracle` holds govax's run to VMS's log, and `OPTFORWARDR`
      (`optforward` compiled `/RECURSIVE`) prints what the stack holds
      where a function's value was never set, which isn't what it held
      under the compiler whose code VMS ran. It joins
      `ftn86VMSDifferences`, as `OPTFLOWR` is there for the same reason.
  - **Found by that run, older than the phase:** Phase 205's kernels'
    expected outputs (`testdata/opt205/kernels/*.out`) were never
    committed, the repository ignoring `*.out`, so `TestPLIPrograms`
    failed in any fresh clone. They are committed, in a commit of their
    own.
- **2026-12-25, subtask 4: variables nothing reads after RETURN.**
  Against the baseline: the kernels -0.0% instructions and -15.9%
  references (`arrayops` -16.6%, `intmix` -14.8%, `leaves` -5.1%, `whet`
  -3.4%, `recurs` -3.0%; they were -13.3% after subtask 3); the corpora
  -0.0% and -0.4%; FCALC -0.0% and -60.3% (73,318,798 and 130,943,625;
  it was +1.0% and -59.8%).
  - **The rule** is one line of `findDying` (`deadcode.go`): a static
    scalar variable may die as a frame one may. What keeps a variable
    that a later call reads was there already, written for a function's
    value: a place live where the routine starts is live at every exit.
    A RECURSIVE unit's static variables stay out (every activation
    shares them), and so does a TARGET.
  - **Dead stores in turn.** With only the compiler's cells able to die,
    one sweep found every dead store. Now `K = J` goes and leaves `J = 5`
    with no reader, in another block, which the sweep's liveness (worked
    out before anything was removed) still showed as read. `DeadCode`
    goes round until a sweep removes nothing.
  - **A store nothing reads stays if its value reads something
    VOLATILE.** `J = W`, W VOLATILE and J never read, lost its read of W.
    Phase 84's rule (VOLATILE is never moved, merged, or removed) was
    kept before only because no variable's store could die.
  - **SAVE and STATIC are honored** (Decision 2, amended). The corpus's
    `automatic.for` has a function that calls itself through a dummy
    procedure, which section 6.2 forbids, to show that a STATIC variable
    is one variable for every activation ("Frames: 120 1"). In a
    register it was each activation's own, and the line read 120 120. A
    variable named in SAVE or STATIC, or any variable of a unit with a
    bare SAVE, keeps its storage up to date (`sema.Symbol.AsksStatic`,
    `sema.Unit.SaveAll`). An undeclared local in such a program is still
    each activation's own under `/OPTIMIZE`, as a constant carried across
    the call already was under Phase 84.
  - **`webs`** (`opt/webs.go`, the allocator's first step). Letting
    variables die made them candidates for a register for the whole
    routine, in place of one for a loop, and at first that was a loss:
    `dnewton` +38% references, `stencil` +7%. SUM, used in three loops,
    needed one pair of registers free through all three and got none,
    where each loop had given it one before. A variable's separate lives
    (webs: the stores that reach a common read, by reaching definitions
    and union-find) are now cells of their own, `$W1` and on, named for
    the variable in the storage map (`ir.Cell.Of`), each a candidate by
    itself. A variable that shares storage by EQUIVALENCE is left alone:
    `optchar.for` caught the first version giving a new cell to a life of
    an INTEGER that a CHARACTER variable overlays ("OVERLAP 66", for 65).
    The random programs now have such a pair too.
  - **A register must earn its save** (Decision 5; subtask 7's first
    step, done here because more cells now ask for registers). The old
    test was a candidate's gain of 3 or more. Now, after every candidate
    has its register, each register's candidates' gains are added (a
    REAL\*8's half to each of its two), and a register that gains no
    more than the two references of its save is given back, least
    useful first (`earnSaves`). A candidate also takes registers already
    in use before opening another. Tried first one candidate at a time
    (a candidate must gain more than the registers it opens cost), which
    turned away each of a variable's short lives though together they
    paid for the register: FCALC was 0.5 million references worse.
  - **Found by the random programs' first long run:** nothing in the
    optimizer; the generator itself wrote a line past column 132 (a
    subscript's subscripts, with no blank to break at), and bounds their
    depth now.
  - **Running `webs` earlier would do more**, and isn't done: with a
    variable's lives apart, `forward` carries a constant further (a
    second run of the passes on `optchar.for` showed it). The passes
    before the allocator read the program's variables by their names,
    and their tests do; left for subtask 6, which reworks expressions.
  - **Tests:** `TestVariablesKeepStores` (rewritten for the rule),
    `TestDeadStoresInTurn`, `TestDeadStoreOfVolatile`, `TestWebs`,
    `TestWebsChain`, `TestWebsJoined`, `TestWebsLeftAlone`,
    `TestRegistersEarnTheirSave`; three older tests restated
    (`TestConstantSubscript` and `TestRepeatedStore`, whose K now dies,
    and `TestWhatGetsARegister`'s assigned GO TO, whose I needs no home).
    The corpus's new `optlives.for`, worked by hand, which matched on its
    first run both ways: a counter, a value set on some calls only, one
    read through an ENTRY, one with an initial value, one in SAVE, one
    that shares storage, and variables with two lives. Compiled
    `/RECURSIVE` it reads its frame before setting it, on purpose, and is
    in `recursiveDifferences`. It joins the FORTRAN round's procedure
    (`go run testdata/ftn86/gen.go`, whose MOUNT lines are brought up to
    Phase 191's form, as the Fortran 90 round's were) and
    `ftn86AwaitingVMS`. 1,600 random programs both ways. Each of nine
    rules was then broken on purpose, and each failed a unit test (two
    had none at first: a RECURSIVE unit's static variable, and SAVE,
    which only the corpus caught; a tenth guard, for a TARGET, couldn't
    be reached, since a pointer made to point at a variable takes its
    address, and was taken out).
  - **`TestFTN86Oracle`** (`go test ./...`, in the second worktree)
    holds govax's run of the FORTRAN round to VMS's log, addresses and
    all, and `DIRECTIVES` and `DIALOG` print a PC in an error's message.
    The optimizer's code is no longer what VMS assembled, so a build
    compiled `/OPTIMIZE` (one whose program has an N build too) is now
    compared without its code addresses, as Phase 205 did for
    `TestPLI137Oracle`; the `/NOOPTIMIZE` builds still match to the last
    address. A VMS round with today's compiler would restore the rest.
- **2026-12-26, subtask 5: the cheap forms.** Against the baseline: the
  kernels -0.2% instructions and -17.0% references (`arrayops` -34.7%
  references, from -16.6%; `recurs` -2.9% and -6.4%; `leaves` -3.0% and
  -6.3%); the corpora -0.1% and -0.9%; FCALC -0.8% and -60.6% (72,764,890
  and 129,890,564).
  - **`call values`** (`opt/callvalues.go`, before `webs`). Of FCALC's
    2,772 calls, 572 moved an INTEGER or LOGICAL value out of R0 and 302
    a REAL\*8 one, and 314 of those moves were followed at once by the
    `BLBS` or `BLBC` that tested the value. Where a function's value has
    one reader, the statement right after the call, the call now stores
    it straight into the variable (`K = F(X)`: the call's Result is K),
    or the statement reads it from R0: a branch on it, on its opposite,
    on a comparison of it with a constant or a plain variable, the first
    test of an .AND. or .OR., an arithmetic IF, or an assignment to a
    plain variable of the value converted, added to, subtracted, or
    multiplied. `ir.CallValue`, which a subroutine's alternate return
    already used, has a type now (R0 and R1 hold a REAL\*8). The forms
    are the ones whose code reads R0 before it could take a register:
    the code generator takes R0 first.
  - **`temporaries`** (`opt/webs.go`'s `Temporaries`, the second pass,
    and again after `unreachable`). `call values` alone did little
    (`dtypes` not at all): lowering uses one temporary for a function's
    value in one statement and for an argument passed by reference, or
    an I/O list's item, in another, and a cell whose address is ever
    given away can't die or be followed. The webs analysis of subtask 4
    is taught that a call given a temporary's address reads it and
    stores into it, the same cell both times, and lowering's temporaries
    (`$Tn`) are split into their separate uses before any other pass
    looks at them. One that an I/O item's descriptor in `$PDATA` names is
    followed too (FTNRTL reads or stores an item during `FTN$IO_ITEM` and
    keeps nothing, by its source), every use through the descriptor
    staying in the cell the descriptor names. It runs again after
    `forward` has settled branches, which can part two uses (MAX's
    temporary, set twice with a test between that came out constant).
    `results` gains by it too, and now runs after it.
  - **A floating zero returned** is `CLRD R0` or `CLRG R0`, not a move
    from `$PDATA` (the code generator's `Return`; a constant reaches a
    RETURN only under `/OPTIMIZE`, and no `noopt` digest changes).
  - **Not done:** short floating literals were there already (`S^#0.5`);
    a move followed by a test is left out by the code generator already
    (Phase 84). A computed GO TO on a function's value keeps its
    temporary: the code generator's note for a `CASEL` on R0 says it is
    an alternate return's number.
  - **Tests:** `TestCallValues` (ten forms), `TestCallValuesKept` (seven
    uses that keep the temporary), `TestCallValuesCode`, `TestTemporaries`,
    `TestTemporariesJoined`, `TestTemporariesDescribed`; nine guards
    broken on purpose, each failing a test (a tenth, a count of the
    value's reads in an assignment, was implied by another and is gone).
    The corpus's new `optcalls.for`, worked by hand, which matched on its
    first run every way; it joins the FORTRAN round's procedure and
    `ftn86AwaitingVMS`. 1,600 random programs both ways.
- **2026-12-26, subtask 12, VERIFY's and SCAN's table:** the survey had
  `FTN$VERIFY` at 4.84 million of FCALC's references in 15,867 calls,
  about 305 a call, and called it a byte loop. It isn't one: it has used
  SPANC and SCANC since Phase 103. The references were its table of 256
  bytes on the stack, cleared at each call by `MOVC5 #0,(SP),#0,#256,(SP)`,
  which is 256 writes. The table is now pushed as 32 `CLRQ -(SP)`, 32
  writes, and the two entry masks no longer save R4 and R5, which only
  MOVC5 changed. No new entry, so FTNRTL's GSMATCH stays; FTNRTL.EXE is
  rebuilt. **Measured:** FCALC 73,240,900 instructions (31 more at each
  call: +0.7% on subtask 5's figure, -0.2% on the baseline) and
  126,272,888 references (-2.8% on subtask 5's, -61.7% on the baseline).
  A table made when compiling, for a constant SET, would save the rest
  (FCALC's sets are constants), at the price of a new entry and its
  vector; left for a later round, the call itself being most of what
  remains.
- **2026-12-26, subtask 11, calls expanded in line** (`opt/inline.go`,
  `Inline`, run by `Optimize` on a file's routines together, before the
  passes). After subtask 5, 42% of FCALC's references were CALLS and RET,
  and 2.0 of its 3.4 million calls were of a routine in the caller's own
  file.
  - **How.** The caller's block is split at the call, and a copy of each
    of the callee's blocks goes between the halves. A cell of the
    callee's becomes a new cell of the caller's (`$Xn.NAME` for the nth
    expansion; one of lowering's temporaries another `$Tn`, so that
    `temporaries` follows it); a constant gets a copy in the caller's
    `$PDATA`; a variable in a common block or a module becomes the
    caller's cell for the same bytes; each RETURN becomes a jump to the
    second half, after the function's value is stored where the call
    wanted it. A callee's own calls are expanded before it is copied.
  - **Dummy arguments.** An argument at a fixed address (a cell, a
    constant, the caller's own dummy or a field of its record dummy) is
    the dummy, at whatever offset the callee reached into it; a constant
    read whole is its value. An argument whose address takes computing,
    `A(J)` or a pointer's target, has the address computed once into a
    temporary, as the call would, whose cell says where it points
    (`ir.Cell.Points`, the allocator's own device), so the other passes
    know what a store through it may change. The copy's places are the
    caller's real ones: nothing leans on the rule that two dummies don't
    overlap.
  - **A callee's variables.** Decision 2 keeps a variable's value from
    call to call where a later call could read it, and a copy's variables
    are a different cell in each caller. So a callee is expanded only if
    each of its variables is assigned, whole, before any other use on
    every path from its entry (`usedUnassigned`, a must-analysis over the
    blocks), and none has SAVE, STATIC, DATA, or shares storage. A record
    or an array filled in piece by piece fails that test (FCALC's
    `MK`-style functions that build a small record field by field); a
    range-by-range test would let them in.
  - **A function's value** is assigned straight to the place the call
    named when that is a temporary or a plain variable of the caller's
    that nothing the callee does could read meanwhile (not in COMMON, not
    reached by an internal procedure, not VOLATILE or a TARGET, sharing
    storage with nothing, and no argument); otherwise through the
    callee's own cell, copied at each RETURN.
  - **Common blocks.** Each unit has its own record of a block
    (`sema.CommonBlock`), and the optimizer tells blocks apart by the
    record. A copy's cells name the record the caller's cells for that
    block name, so that two units' views of one block are one block in
    the caller (`TestInlineCommon`).
  - **What isn't expanded:** a callee over 48 statements and blocks; one
    with ENTRY, alternate returns, internal procedures, variable format
    expressions, RECURSIVE, AUTOMATIC variables; a dummy that is
    CHARACTER, assumed-shape, adjustable, OPTIONAL, a POINTER, a TARGET,
    VOLATILE, or a procedure; I/O statements and anything else with a
    descriptor or a block of FTNRTL's; room made on the stack; another
    `/CHECK` than the caller's; any call in a file that calls
    LIB$ESTABLISH or LIB$REVERT; a caller that has grown by 400. The
    compiler has only one file's routines, so FCALC's calls from one
    module to another (each module a file) stay calls: 2.6 million of
    them now, most of what is left.
  - **The limit.** FCALC's references by the size limit: 12, 121.2
    million; 20, 120.1; 28, 117.5; 40, 111.9; 48, 108.0; 64, 108.0. Its
    image grows all the way (279,039 bytes at 12, 316,415 at 48, 318,975
    at 64). 48 it is.
  - **Tracebacks** (Decision 11). A copied block says which expansion it
    is in (`ir.Block.Inline`, nested where the callee had expansions of
    its own); the code generator brackets each stretch with Phase 205's
    comments (now `; TBT$ INLINE`, for both compilers) and gives the
    callee's statements repeat marks (`;   12=`) in place of their source
    lines, which are elsewhere in the file; MACRO, which read both only
    for PL/I, reads them for FORTRAN (`asm/compilerline.go`). A traceback
    through two expanded calls shows three rows at one PC, each routine
    at its own line (`TestFortranTracebackExpanded`). With `/DEBUG`'s
    symbols nothing is expanded (the decision's addition, and question
    5).
  - **Found on the way:** the code generator can name a dummy
    argument's place only at a whole number of elements from its address
    (`@N(AP)[Rx]`); a callee reaching into the caller's dummy at another
    offset goes through the address in the argument list
    (`ir.ArgPointer`), as a record dummy's fields do. The corpus's
    `adjust` found it.
  - **Tests:** `inline_test.go`: `TestInline` (each kind of argument, a
    loop, a common block), `TestInlineRecords`, `TestInlineResult` and
    `TestInlineResult90`, `TestInlineRefused` (27 routines, each with its
    reason), `TestInlineCallKept`, `TestInlineCommon`,
    `TestInlineKeepsOrder`, `TestInlineConstantWritten`,
    `TestInlineVolatile`, `TestInlinePointer`, `TestInlineTemporaries`,
    `TestInlineGrowth`, `TestInlineMarks`, and `TestInlineOnCorpus` (254
    calls expanded in the corpus, every pass run after). 45 rules broken
    on purpose, each failing a test, after four that were found to be
    implied by others were taken out; two are kept though nothing can
    reach them today (a host's cell the caller can't name, a value of
    another type than its cell), because the copy would be wrong without
    them. The corpus's new `optinline.for`, worked by hand, which matched
    on its first run every way; it joins the FORTRAN round's procedure
    and `ftn86AwaitingVMS`. 1,600 random programs both ways.
  - **Measured** (against the baseline): kernels 15,633,301 instructions
    (-5.4%) and 11,358,715 references (-35.2%; `leaves` -73.5%, `dtypes`
    -80.3%); corpora -0.1% and -0.9%; FCALC 68,611,093 instructions
    (-6.5%) and 108,013,845 references (-67.2%), its calls 3.31 million
    to 2.60, its image 315,903 bytes (263,167 before this subtask,
    +20.0%).
- **2026-12-26, subtask 11 again: a record built in place through an
  expansion, and a mistake of subtask 4's found by it.**
  - **`results` before the expansion** (`opt.BeforeInline`). The busiest
    routine of FCALC after the first cut, `RELEASE`, showed a record of
    96 bytes built in a temporary and copied twice: `results` knows a
    function by its call, and ran after the calls were gone. It now runs
    on every routine before `Inline` as well, so the call passes the
    variable's address and the expansion stores straight into it.
    `temporaries` can't come along, though it comes before `results` in
    the list: it renames cells that a DO loop's record still names, so it
    must follow `do limits`, and `do limits` does better after the
    expansion, when a loop's variable is no longer passed to a call.
    (Tried with both first: 1,600 random programs found the stale
    record, a loop ending on another temporary's value, at once.)
    `TestInlineRecordInPlace`.
  - **An element store overwrites nothing else** (`Effects.Overwrites`,
    `effects.go`; liveness, `deadcode.go`). With that order the kernel
    `dtypes` printed a wrong total, compiled `/OPTIMIZE`. The cause was
    older: since subtask 4 a whole record variable can die, and liveness
    took any write whose place is the whole variable to overwrite it. But
    the place of `Q%MARK(I) = 0`, an element a subscript chooses, is "
    somewhere in Q", all of Q's bytes (`places.go`), and so are a
    substring's of a length not known when compiling. A store to
    `Q%ROWS` before such a statement was taken to have no reader and
    removed. **Programs compiled since subtask 4's commit could lose
    such a store**; nothing in the tree did (FCALC's code is the same
    with the correction, instruction for instruction). An effect now says
    which of its writes are sure to store every byte of their place, and
    only those end a place's life. `TestElementStoreKillsNothing`,
    `TestSubstringStoreKillsNothing`; and the random programs, which
    printed every record and so took every record's address, now each
    have a record whose values leave it only by a copy of the whole
    (`hd1`), with this pattern once in every program: with the old rule
    put back, the 64 of a plain `go test` fail.
  - **Measured** (against the baseline): kernels 15,541,703 instructions
    (-6.0%) and 11,172,093 references (-36.2%; `dtypes` -86.1%); corpora
    -0.1% and -0.9%; FCALC 64,587,280 instructions (-12.0%) and
    99,500,515 references (-69.8%), its image 299,007 bytes (13.6% over
    what it was before calls were expanded).
- **2026-12-26, subtask 13: the close-out.** The MACRO file's header
  names the expansion among the passes ("calls in line", first, when
  calls were expanded: `opt.Names`). FORTRAN-MANUAL.md's section 9 has
  the table's present figures and two new rows, `MEAN`'s code as it is
  now compiled (I in a register for the whole routine, with no home),
  when a variable keeps a place in memory, registers and their saves,
  records moved by quadwords and built in place, a function's value from
  R0, and calls expanded in line, with what a traceback and the debugger
  see of them; its traceback example was run again (OUTER is expanded in
  it now, and the rows' PCs show it). FORTRAN-INTERNALS.md has section
  41; PERFORMANCE.md the study; PLAN.md the row and the summary;
  CLAUDE.md the phase and `opt`'s shape. The subtasks not done are listed
  with their reasons in "Where things stand", one of them (R0 to R5) as a
  mistake of the survey's.
- **2026-12-26, subtask 6: expressions, by the ranges of values**
  (`opt/ranges.go`, the pass `ranges`, after `dead code`), taken up after
  the close-out at the author's word.
  - **What the survey's two items came to.** *Constants regrouped:*
    lowering's `arith` already gathers the constants of a sum (`S + 1 +
    T + 2` is `S + T + 3`: the survey read that wrong, or read code from
    before `linear`); what it didn't do is a product's, and `2*T*4` is
    now `T*8`, except under `/CHECK=OVERFLOW`. *MOD by a power of two:*
    the rest of the subtask.
  - **The analysis.** For each longword cell whose every change the
    routine's own statements show (each use the whole of it, its address
    never out, not in COMMON, not VOLATILE, not sharing storage), an
    interval at the start of each block: forward over the flow graph,
    assignments evaluated by interval arithmetic, each test narrowing
    what it tested on each way out, ways joined by the smallest interval
    that holds both. Loops are settled by widening, at the tops of loops
    only, and two passes of narrowing afterwards. Decision 12 is what an
    overflow means to it.
  - **What is made of it:** `MOD(X, M)` for a constant M is X where X is
    within M of zero, and X's low bits where M is a power of two and X
    isn't negative; `MOD(X, M) = 0` for a power of two is a test of X's
    low bits whatever its sign, and for 2 a `BLBC` or `BLBS` on X
    itself; a test the ranges settle is a jump (ABS, MIN, and MAX are
    tests in the IR), and an arithmetic IF whose value is surely
    negative, zero, or positive; a subscript check (`/CHECK=BOUNDS`) of
    a subscript surely within its dimension goes.
  - **The pass list's rule.** `TestPassesOnCorpus` holds the passes to
    changing nothing on a second run. `ranges` reads `forward`'s
    constants and leaves `forward` and `dead code` more to do (a test
    settled, a store nothing reads), so placed before them a second run
    found more ranges, and placed after them it left them work. It is
    after them, and when it has changed something it runs `forward`,
    `unreachable`, `temporaries`, and `dead code` again and then itself,
    up to four rounds.
  - **A mistake caught by its first test.** Widening was first done at
    any block whose intervals kept growing. A block inside a loop has
    what the loop's test left of the widened interval (`[1, 100]` of K
    after `IF (K .GT. 100) GO TO 20`), and widening that threw the
    test's work away: K + 3 could then overflow, and K's lower bound
    went with it. Widening is at the blocks a way comes back to
    (`findHeads`), and nowhere else.
  - **Tests:** `ranges_test.go`: `TestRangesMod`, `TestRangesParity`,
    `TestRangesLoop`, `TestRangesValues`, `TestRangesUnknown` (eight
    variables nothing may be known of), `TestRangesPartStore`,
    `TestRangesNotMod`, `TestRangesTests` (ten tests, what each says on
    the way taken), `TestRangesSettle`, `TestRangesSubscript`,
    `TestRangesProducts`. 44 rules broken on purpose, each failing a
    test; five checks no test could reach were taken out (a cell's kind,
    its type and size, COMMON, a constant's `Raw`, an entry block in
    `arrive`: each implied by another rule). The corpus's new
    `optranges.for`, its expected output from an independent model in
    Python, which matched on its first run every way; it joins the
    FORTRAN round's procedure and `ftn86AwaitingVMS`. The random
    programs' conditions now test parity and multiples of powers of two
    of numbers of both signs; 1,600 both ways.
  - **Measured** (against the baseline): `intmix` 1,219,531 instructions
    (-27.3%; it was -1.6%), its references as they were; the kernels
    15,103,586 instructions (-8.6%, from -6.0%) and 11,172,093
    references (-36.2%); the corpora -0.1% and -0.9%; FCALC 64,556,899
    instructions and 99,500,316 references (-12.0% and -69.8%: 30,000
    instructions fewer), its image 298,495 bytes. A MOD made a mask
    saves two instructions and no reference, and FCALC has few.
  - **DUNGEON's reads, and the manual's table.** `TestFortranDungeonBothWays`
    logged 3,444,819 reads where it had logged 3,241,669, with 3,736
    instructions fewer. The measuring build, which counts only data
    references, has the game's reads 23 fewer with the pass than without
    (2,672,781; 2,672,804): the 203,000 are the fetch window's refills,
    a loop having moved across a page's end, which the working tree's
    counts take in (`runCounts`'s comment). FORTRAN-MANUAL.md's table
    is headed "Data reads" and had the working tree's counts, so a move
    of that kind would have shown as a loss there; its column is now the
    measuring build's, for all six rows, and a sentence under it says
    what is counted. To bring the table up to date, run the kernels and
    `TestFortranDungeonBothWays` in the measuring build
    (`testdata/opt206/measure`).
  - **The whole suite** (131 packages) passed on a copy of the tree.
- **2026-12-26, subtask 10: an array element held through its loop**
  (after the close-out, at the author's word: "outstanding issue 9, with
  a particular focus on array elements held in registers"; the two
  subtasks share a line of "Where things stand", and this one is the
  focus named).
  - **What there was.** The allocator holds a variable in a register for
    a loop (Phase 84), a whole scalar only. `C(I,J) = C(I,J) + A(I,K)*B(K,J)`
    with K the inner loop's read and wrote C's element in memory on every
    iteration, and so did every accumulator that is an element:
    `S(J) = S(J) + G(I,J)`, `CNT(K) = CNT(K) + 1`, `TOT(3)`, a record's
    field. None of the fifteen kernels has the first form (Phase 84's
    `matmul` has I innermost), so a sixteenth was written, `elemloop`,
    its expected output from `model.py`: the matrix product with K
    innermost, in the program and through dummy arguments, sums and
    largest values by column, counts by bucket in loops of one to five
    iterations, elements of an array in COMMON, REAL\*8 sums.
  - **The pass,** `opt/elements.go`, `LoopElements`, after dead code and
    before ranges. For a loop and a place that isn't a whole scalar (an
    element by a subscript or a constant, a field, of a longword, word,
    byte, REAL, or REAL\*8): if the place's address is the same on every
    iteration, nothing else the loop names could be the same storage, no
    call in the loop could reach it, and the first iteration is sure to
    use it, then a temporary `$E1` is loaded from it in the block before
    the loop, every use in the loop is of the temporary, and a block on
    each edge out of the loop stores it back. The allocator gives a
    temporary a loop uses a register before anything else. It is Phase
    205's `pli/opt/elements.go` in what it does; what is FORTRAN's is
    places (`Conflict`), so a dummy argument's element, one in COMMON,
    an allocatable array's, and what a pointer points at are all held by
    the one rule.
  - **Why a pass, and not the allocator.** The allocator's own
    candidates for a loop cost nothing unless they win a register; a
    temporary made here is in memory if it loses, which costs the loop a
    read and a write each time it starts. Against that, an element
    candidate inside the allocator would have to be found before the
    array bases and stepped indexes that name the same places, and
    rewritten in the right order with them. A temporary that a loop uses
    on every iteration is the allocator's first choice, and no program of
    the corpora got slower.
  - **Where in the list.** First after loop invariants, so that an
    element's load and store could share a subscript that pass had put in
    a temporary. But forward then follows the new temporary on a second
    run of the list (a constant stored into the element reaches its
    uses), and `TestPassesOnCorpus` holds the list to changing nothing
    the second time. So it runs where ranges does, after dead code, and
    like ranges runs forward, unreachable, temporaries, and dead code
    again itself after a round that held something. Dead code then takes
    out the load of an element the loop stores before it reads.
  - **Two elements a constant apart.** A subscripted place is "somewhere
    in the array" to `Conflict`, so `A(J)` and `A(J+1)` conflicted, and so
    did the two halves of a COMPLEX element. Lowering writes each pair
    with one index and two offsets, and two such places a value's size
    apart are never one (`distinctElements`): both are held.
  - **Which loop.** The outermost loop that allows it, narrowed to the
    smallest loop inside that has every use (the allocator's
    `placeInLoops` rule), so the register is free in the rest of the
    outer loop. The load and store written for an inner loop are uses of
    the element in the outer one, and alone are no reason to hold it
    there too (`isElementCopy`).
  - **Decisions,** each following one already made: the load is a
    floating move for a floating element, so the loop must be sure to
    *read* it (invariant.go's Decision 8: a fault only where the program
    would have had one); storage that may be read-only, a dummy
    argument's or a pointer's target, must be sure to be *stored* into
    (the allocator's rule for a dummy argument's value); a handler that
    looks at an array in COMMON after a fault in the loop sees the
    element as it was when the loop began (Phase 84's Decision 9:
    VOLATILE says otherwise).
  - **Tests:** `elements_test.go`: `TestElementsHeld` (46 loops, what
    each holds), `TestElementsMore`, and one test each for the shape
    written, an element stored first, every way out, which loop, storage
    shared by EQUIVALENCE, `/CHECK=BOUNDS`, RECURSIVE, Fortran 90's
    places, pointers and TARGETs, descriptors, CHARACTER text, NOWRT
    common blocks, storage that isn't the program's, and
    `distinctElements`. `TestElementsAgreeWithEffects` asks, for every
    element a loop of the corpus could hold, that the uses the pass
    counted are all that `effects.go` says the loop's statements touch.
    37 rules broken on purpose: 36 fail a test. The one that doesn't is
    the check that the smaller loop an element is narrowed to allows it
    too; it follows from the outer loop's allowing it as far as can be
    seen, and is kept because it is the pass's own rule asked of the
    loop that is rewritten. Six checks no test could reach were taken
    out, each implied by another rule (a VOLATILE flag on the place, a
    register or located cell, a variable format expression's blocks, a
    call's value in a subscript, a CHARACTER or pointer dummy's own
    longword, and the comparison with `effects.go`, which became the
    test above). The corpus's new `optelem.for`, its expected output
    from an independent model in Python, matched on its first run every
    way; it joins the FORTRAN round's procedure and `ftn86AwaitingVMS`.
    The random programs' loops now step an element whose subscripts the
    loop doesn't change, with now and then a second element of the same
    array by a computed subscript: two programs in three hold an
    element; 2,400 both ways. Three cases of `TestInvariants` stored
    into an element with a fixed subscript, which is now held, so the
    subscript they watched for was no longer moved; each reads `K(1)`
    too now.
  - **Measured** (against the baseline; `elemloop` against the compiler
    before the subtask): `whet` 397,440 references (-77.5%; it was
    -18.2%) and 1,561,159 instructions (-9.3%, from -3.5%): Whetstone's
    `E1(1)` to `E1(4)` are in R6 to R9 through its loops. `elemloop`
    536,278 references from 1,028,243 (-47.8%), 1,337,604 instructions
    from 1,299,936 (+2.9%: the loads and stores of loops that run one to
    five times). The fifteen kernels 15,003,586 instructions (-9.2%) and
    10,109,157 references (-42.3%, from -36.2%). The corpora as they
    were (three programs hold an element, for 44 references). FCALC is
    unchanged to the instruction: its loops' elements are records of 32
    and 96 bytes, changed by calls.
- **2026-12-26, subtask 9: common values across blocks, tried and not
  adopted** (with subtask 10, at the author's word).
  - **What was built.** A pass on the textbook plan, as Phase 205's
    `pli/opt/commonvalues.go` is: for each value cse.go would take (an
    operation, an element, a dummy argument's value), which statements
    compute it; "available expressions" by block (a statement that
    computes a value makes it available, a store or call that may change
    what it reads takes it away, a block starts with what every block
    before it ends with, nothing at an entry); and for a value computed
    where it is already available from another block, a temporary `$G1`,
    made before each statement that computes the value where it isn't
    available and read by every other. Nothing is computed on a path
    that didn't compute it. The corpora and the kernels printed the same
    both ways in each form below; the random programs weren't run with
    it, and it has no tests of its own, which adopting it would have
    needed.
  - **What it measured,** against the tree after subtask 10. Four forms,
    each a correction of the one before:
    1. *After loop invariants, a temporary in a loop counted as in a
       register, costs by cse.go's `costOf`.* `subs` +32.4% instructions
       and -24.8% references, `textk` +16.1% and -16.2%, `elemloop`
       +1.2% and -6.6%; of the corpora, `solver` 10,029 references more
       and `sorter` 9,302. The bubble sort shows why:
       `IF (A(J) .GT. A(J+1))` and then the swap. The test was one
       `CMPF` of two elements; with both in temporaries it is two loads
       and a `CMPF`, on every iteration, to save two reads when the
       elements are swapped.
    2. *Costs counted as the allocator leaves a loop, and no temporary
       that costs an instruction.* `costOf` counts a subscript `J` as a
       load and a read, which in a loop it isn't, so a reuse looked as if
       it saved an instruction. With that right the sort and `textk` are
       left alone: the kernels -0.1% instructions and -0.3% references
       (`elemloop` -6.6% references). But `solver` still 6,021 references
       more: its temporaries, REAL\*8, got no registers, and a temporary
       in memory is a read at every use where the loop's own operands
       are in registers.
    3. *The allocator asked.* The pass had the allocator list its
       candidates and choose (changing nothing), and counted a temporary
       as in a register only where a loop had one to spare. That answer
       changes once webs has run, so a second run of the passes differed
       (`TestPassesOnCorpus`), and the pass moved to just before the
       allocator, with a rule for a value cse.go had already put in a
       temporary (read it from there). `elemloop` then -0.8%
       instructions and +5.8% references: sharing `I + $H7` took away
       one of the two uses of `$H7` (J\*60) in the inner loop, the
       allocator weighed J above it, and `$H7` was read from memory 60
       times for each time J is used. The allocator counts ten
       iterations a loop; this one has sixty. `sieve` (Fortran 90's)
       10,200 references more, `solver` 2,010; FCALC 21,901 instructions
       fewer (0.03%).
    4. *A register to spare beyond the one needed, and no reuse of a
       block's temporary in a loop.* The kernels unchanged to the
       instruction; FCALC 64,535,113 instructions (21,786 fewer, 0.03%)
       and 99,491,827 references (8,489 fewer), its image 512 bytes
       larger; `solver` 2,010 references more.
  - **Why it doesn't pay here,** where it did for PL/I. Phase 205's
    allocator colours every temporary's life over R0 to R11, and a
    shared value nearly always has a register. FORTRAN's has R6 to R11,
    given by weight to the loop's variables, bases, and stepped indexes
    first; a new temporary gets one only if one is left, and takes one
    from something else if its weight says so, rightly or not. The
    commonest case in a loop is a value in a test that the statement
    under the test uses again, which saves only when the test is true.
    And outside loops, where a temporary is in memory, a value has to be
    read in four blocks to earn its store. Phase 84's survey said the
    same of its corpus ("across blocks the survey found no case worth
    the machinery", cse.go), and this phase's Part A listed the waste
    without measuring it.
  - **Not adopted.** A pass of 1,000 lines that saves 0.03% where it is
    safe and loses where it isn't is a cost to every later change of the
    optimizer. The tree is as subtask 10 left it. The pass in its third
    form, the fullest, is `testdata/opt206/measure/commonvalues.go.txt`,
    with how to put it back.
  - **Worth keeping from it:**
    - `costInLoop` (in that file): what an expression costs in a loop
      once the allocator has run. cse.go decides what is worth a
      temporary in a loop with `costOf`, which counts every scalar as a
      read from memory; whether that makes it take values it shouldn't
      wasn't measured.
    - The allocator's weight of ten for each loop is a guess that a
      loop of sixty iterations makes wrong by six times. A DO loop with
      constant limits says how many it runs.
    - What cross-block sharing can't do, and `stencil` and the bubble
      sort want, is an element held through one iteration from its
      first use to its last, stores included (`N(I,J) = 0`, then
      `N(I,J) = 1` under a test, then `LIVE + N(I,J)`): subtask 10 for
      a subscript that changes with the loop.
