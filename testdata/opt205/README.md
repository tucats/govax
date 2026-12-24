# testdata/opt205: Phase 205's kernels and profiler

What `docs/planning/PHASE-205 - PLI performance.md` measures with.

- `kernels/` are ten small PL/I programs, each spending its instructions
  in a kind of code `testdata/opt131/kernels` doesn't have (the phase
  doc's Part A lists them). `TestPLIPrograms` runs them with the corpus,
  compiled both ways, and logs what `/OPTIMIZE` gains (`go test -v`).
- `model.py` computes what each must print, by independent means
  (Python's integers, fractions, and decimals): run it with `python3
  model.py`. The `.out` files hold those values as PUT writes them.
- `measure/` is what measures, kept out of the tree's own code (Phase 131's
  Decision 8). It goes in a scratch clone of the repository:
  - `measure205.patch` (`git apply`): Phase 84's per-instruction hook in
    `internal/cpu`, a hook in `internal/link` that gives each image's full
    map, and `internal/vm`'s counters changed to count only a program's
    own data references, each once: no page table entry's read on a
    translation miss, and a value that crosses a page counted as one
    access, since both depend on where code and data happen to lie.
    `internal/link/survey.go`, which the patch's hook needs, is
    `package link; var SurveyHook func([]string); var SurveyMap []string`.
  - `survey205_test.go.txt` (as `internal/console/survey205_test.go`):
    `TestSurvey205` builds PCALC, runs fcalc's scripts, and writes into
    `SURVEY_OUT` the instructions by routine and opcode (`pcalc.prof`),
    the data references by routine and opcode (`pcalc.refs`), and the
    calls by caller and callee (`pcalc.calls`).
  - `dump_test.go.txt` (as `internal/pcalc/build/dump_test.go`) writes
    PCALC's MACRO files into `DUMP_OUT`; `kdump_test.go.txt` (as
    `internal/pli/kdump_test.go`) the MACRO of the files `KDUMP_SRC`
    names into `KDUMP_OUT`.
