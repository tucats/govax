# testdata/opt131: Phase 131's survey measurements

What `docs/planning/PHASE-131 - PLI optimizer.md`, Part A, measured with, kept
so its numbers can be made again. `go test` runs `kernels/` (below);
nothing else here.

- `kernels/` are five small compute programs. The corpus in `testdata/pli`
  spends 58% of its instructions in GOVAX$PLIRTL, and 84% of what is left in
  two programs, so it can't show what an optimizer gains. These spend
  almost all of theirs in their own loops:
  - `matmul`: a 40 by 40 FIXED BINARY(31) matrix product;
  - `sieve`: the sieve of Eratosthenes over a BIT(1) array, ten times;
  - `interest`: FIXED DECIMAL balances and interest, 200 accounts by 24
    months;
  - `textk`: a line scanned a character at a time by SUBSTR, and a VARYING
    string built by `||`;
  - `nested`: internal procedures reaching their parent's variables through
    the static link, a function of two parameters, a linked list of based
    structures.

  Each prints integers or decimal values only. What they print was
  computed outside govax (in Python, the decimal one with truncation to
  cents as PL/I's assignment does), and govax's run printed the same; the
  `.out` files hold those values as PUT writes them. `TestPLIPrograms` runs
  them with the corpus, compiled both ways, and logs what `/OPTIMIZE`
  gains (`go test -v`). `interest` was `ledger` during the survey (the
  corpus has a `ledger` of its own), so `hand/finterest.mar`'s module is
  still LEDGER.
- `hand/` is generated MACRO (after `macgen`'s peephole and branch passes)
  with the hot code rewritten by hand, as the proposed passes would
  rewrite it: `m1loop` to `m5step` are `matmul` after each stage in turn;
  `t1lower` and `t2reg` are `textk` after the lowering changes and then
  registers; `fsieve`, `finterest`, and `fnested` are those kernels after all
  of them; `frecurse` is the corpus's `recurse` with only its FIB function
  rewritten. Each printed what the original printed.
- `measure/` is the measuring code:
  - `testdata/opt84/measure/measure.patch` (Phase 84's) adds the
    per-instruction hook to `Engine.Step`; it still applies.
  - `survey.patch` adds two switches: `SURVEY_PEEP` runs `macgen.Peephole`
    and `macgen.Branches` over each PL/I routine's code (the passes the
    FORTRAN compiler already uses), and `SURVEY_MAP` makes the RTL build
    write GOVAX$PLIRTL's link map, so that RTL PCs can be named.
  - `survey131_test.go.txt` is the test that uses them. In a scratch
    worktree with both patches applied, rename it to `.go` in
    `internal/console` and run `TestSurvey131` with `SURVEY_OUT` (a
    directory) and `SURVEY_DIRS` (directories of `.pli` files), or
    `TestSurvey131Hand` with `SURVEY_HAND` (directories of `.mar` files).
    For the RTL's map, run `go test ./internal/plirtl/...` with
    `SURVEY_MAP` set to a directory.
