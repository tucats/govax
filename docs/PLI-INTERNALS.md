# Inside govax's PL/I

This is a guided tour of govax's PL/I compiler and its run-time library,
GOVAX$PLIRTL, for someone who wants to know how they work, or to write a
compiler of their own for the VAX under VMS. No knowledge of compiler
writing is assumed: each section explains the idea first, then shows how
govax does it, with a small PL/I example followed through. It is written
with the compiler, a phase at a time
(`docs/planning/PHASE-119 - PLI support.md` lays out the program; its
Part B holds the decisions this tour refers to). The user's side is the
[govax PL/I User's Manual](PLI.md). The FORTRAN compiler has a tour of its
own, [Inside govax's FORTRAN](FORTRAN-INTERNALS.md); the two compilers
share their shape, and this tour points to the FORTRAN one where a
mechanism is the same.

> **Status (2026-11-29).** Planned; no code yet. Sections 1 and 2 describe
> the design. Each later section is written by the phase that builds what
> it describes.

## Contents

1. [What a compiler does](#1-what-a-compiler-does)
2. [The shape of govax's PL/I](#2-the-shape-of-govaxs-pli)
3. Source text and `%INCLUDE` (Phase 119)
4. One program through every pass (Phase 120)
5. Declarations, scope, and storage (Phase 121)
6. The preprocessor (Phase 122)
7. Arithmetic and packed decimal (Phase 123)
8. Strings, bits, and pictures (Phase 124)
9. Blocks, frames, and calls (Phase 125)
10. Based storage and areas (Phase 126)
11. Conditions and ON-units (Phase 127)
12. Stream I/O and GOVAX$PLIRTL's files (Phase 128)
13. Record I/O and ENVIRONMENT (Phase 129)
14. PL/I and VMS (Phase 130)
15. The optimizer (Phase 131)
16. Listings and the debugger (Phase 132)
17. A whole program: PCALC (Phase 133)
18. A map of the source (Phase 134)

## 1. What a compiler does

A compiler turns a program written for people into one written for a
machine. It doesn't do it in one step: it works in **passes**, each
reading what the one before it made and handing on something a little
closer to the machine. govax's PL/I compiler has these:

```text
 METRIC.PLI
     |
     v
 source text ----- the file's lines become one stream of characters,
     |             each remembering its file, line, and column; comments
     |             are removed; %INCLUDE pulls in other files
     v
 preprocessor ---- PL/I's compile-time language runs: %DECLARE, %IF,
     |             %DO, %PROCEDURE, %REPLACE rewrite the program's text
     v
 lexer ----------- characters become tokens: names, numbers, strings,
     |             operators, punctuation
     v
 parser ---------- tokens become a tree of statements and expressions
     |             (the "syntax tree"), following PL/I's grammar
     v
 semantic analysis  every name is found in its block, every declaration
     |             is completed by PL/I's defaults, every operation is
     |             given its type, and storage is laid out
     v
 lowering -------- the tree becomes simple steps in "basic blocks"
     |             (the IR): conversions, string moves, and run-time
     |             library calls made explicit
     v
 optimizer ------- (optional) the steps are improved
     v
 code generator -- the steps become VAX instructions, written as
     |             MACRO-32 source text
     v
 METRIC.MAR  --MACRO-->  METRIC.OBJ  --LINK-->  METRIC.EXE
```

The passes up to semantic analysis are the **front end**: they know PL/I
but not the VAX. Lowering and code generation are the **back end**: they
know the VAX, and not PL/I's syntax. The IR (intermediate
representation) between them is their contract.

## 2. The shape of govax's PL/I

Each pass is a Go package under `internal/pli`, with a `doc.go` that
explains it with an example: `source`, `prep`, `lex`, `ast`, `parse`,
`sema`, `ir`, `opt`, and `codegen`, with `diag` for messages and
`internal/pli` itself the driver that runs them in order. The compiler
knows nothing of govax's machine or files; the PLI command
(`internal/dclcmd/pli.go`) reads the source and writes the MACRO file, so
each pass is tested on programs held in memory.

The MACRO writer and the instruction list the code generator fills are
shared with the FORTRAN compiler, in `internal/macgen`, because they know
nothing of either language: MACRO's column layout and line length, and
the work of choosing short or long branches, which MACRO checks but won't
do for you.

GOVAX$PLIRTL, the run-time library, is MACRO-32 source in `internal/plirtl`,
assembled and linked by govax's own MACRO and LINK into a shareable image
that is built into govax and copied to the system volume, as FORTRAN's
FTNRTL is. The compiled program calls it for the work too large to write
in line each time: stream I/O, files, conversions between strings and
numbers, ON-unit dispatch, and storage areas.

Three things make PL/I's back end different from FORTRAN's, and later
sections explain each:

- **Blocks and frames.** Every PL/I procedure is recursive, and its
  variables are AUTOMATIC by default: a new set for each call, in the
  call's stack frame. A procedure inside another reaches its parent's
  variables through a **static link**, the parent frame's address.
- **The VAX's business instructions.** PL/I's FIXED DECIMAL is the VAX's
  packed decimal, computed by instructions like `ADDP4` and `MULP`, and
  PL/I's pictures are formatted by `EDITPC`, an instruction designed for
  exactly that.
- **ON-units.** PL/I's `ON ZERODIVIDE ...` is built on VMS's condition
  handlers: a block with ON statements has GOVAX$PLIRTL's handler in its
  frame, which finds and runs the right ON-unit when VMS signals a
  condition.
