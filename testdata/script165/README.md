# script165 — terminal scripts

Fixtures for Phase 165's terminal scripts
(`docs/planning/PHASE-165 - terminal scripts.md`): scripts in
`internal/termscript`'s grammar and the captures they are expected to
make. Expected captures use the type `.capture`, since `*.out` is ignored
by git.

Every expected capture here was worked out by hand from the capture's
rules (the phase doc's Decision 4) and govax's known output, then compared
with a run; none was copied from a run unchecked.

## compare.capture

The console's dialog in `internal/multitest`'s `TestCompareCaptureFile`:
two commands at the driven console's `$` prompt, one between `CAPTURE
OFF` and `CAPTURE ON`, then LOGOUT. Worked by hand:

- the capture opens with the script's start, then the console's boot
  output (multitest's `%SYSTEM-S-INIT, Kernel initialized`, an empty
  line, and the prompt, written `<CR>$ `), which WAIT INPUT on line 2 is
  noted after, since a WAIT is noted where it was met;
- each TYPE's echo and output follow it, `|` lines for those the
  session ended with CR LF, and the prompt `$ ` on a `:` line, its
  trailing space written `<SP>`;
- the left-out command's 41 bytes are `WRITE SYS$OUTPUT "LEFT OUT"`
  (27), CR LF, `LEFT OUT` (8), CR LF, and `$ ` (2);
- the console's LOGOUT writes only its echo before the session ends.
