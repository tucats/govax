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
  - `measure.sh.txt` is the script the phase ran after each change: it
    copies the compiler's and the traceback's packages from the
    repository into the clone, runs the kernels, the corpus, and PCALC
    there, and prints each against the baseline's run (`$S/meas/base`):
    the phase doc's tables are its output.
  - `lowest.py.txt` gives the kernels' and the corpus's totals from
    several runs of `measure.sh`, each program at its lowest count. The
    first RUN on each of the test's consoles makes 13,136 writes of its
    own (setting up, not the program's), and which program is first in
    its shard changes whenever the corpus grows; `DUMMY=1 measure.sh
    NAME` runs with one more program in front of all, so that every
    program has a run in which it isn't first. The phase doc's last
    table is `lowest.py` over runs with and without it, of both
    compilers.
  - `savedcheck.go.txt` (as `internal/cpu/savedcheck.go`) checks the
    calling standard as programs run: with `SAVED_CHECK` set, every
    `CALLS` and `CALLG` is remembered with R2 to R11, and at its `RET`
    they must be what they were. `Engine.Step` calls it beside the
    patch's hook (`if savedCheck { e.savedStep(e.instructionPC, dec) }`),
    and a test reports what `cpu.SavedReport()` gives after a run. The
    allocator keeps variables in R2 to R5 across calls from subtask
    6(b) on, which is only right if every routine called gives them
    back; this is how that was checked over the kernels, the corpus,
    and PCALC.
