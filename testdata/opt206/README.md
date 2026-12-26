# testdata/opt206: Phase 206's kernels and profiler

What `docs/planning/PHASE-206 - FORTRAN performance.md` measures with.

- `kernels/` are eleven small FORTRAN programs (the eleventh, `elemloop`,
  written for subtask 10, after the phase's survey), some in fixed form (`.for`)
  and some in free form (`.f90`), each spending its instructions in a kind
  of code `testdata/opt84/kernels` doesn't have (the phase doc's Part A
  lists them). `TestFortranPrograms` runs them with the corpus, compiled
  both ways, and logs what `/OPTIMIZE` gains (`go test -v`).
- `model.py` computes what each must print, by independent means
  (Python's integers, exact fractions, and decimals of 60 digits): run it
  with `python3 model.py`. The `.out` files hold those values as the
  programs' FORMAT statements lay them out. The floating kernels use only
  values that are exact in every VAX format, or print a value cut to a
  whole number that the model shows is far from the next one.
- `measure/` is what measures, kept out of the tree's own code (Phase
  84's Decision 11). It goes in a scratch clone of the repository:
  - `testdata/opt205/measure/measure205.patch` (`git apply`), Phase 205's:
    a per-instruction hook in `internal/cpu`, a hook in `internal/link`
    that gives each image's full map, and `internal/vm`'s counters
    changed to count only a program's own data references, each once.
    `internal/link/survey.go`, which the patch's hook needs, is
    `package link; var SurveyHook func([]string); var SurveyMap []string`,
    and `testdata/opt205/measure/savedcheck.go.txt` goes in as
    `internal/cpu/savedcheck.go`.
  - `survey206_test.go.txt` (as `internal/console/survey206_test.go`):
    `TestSurvey206` builds FCALC, runs its scripts, and writes into
    `SURVEY_OUT` the instructions by routine and opcode (`fcalc.prof`),
    the data references by routine and opcode (`fcalc.refs`), and the
    calls by caller and callee (`fcalc.calls`). `SURVEY_OP="MOVC3 CALLS"`
    adds `fcalc.ops`, each instruction of those opcodes with the times it
    ran and its references; `SURVEY_ROUTINE` adds `fcalc.detail`, every
    instruction of the routines named.
  - `dump_test.go.txt` (as `internal/fcalc/build/dump_test.go`) writes
    FCALC's MACRO files into `DUMP_OUT`; `kdump_test.go.txt` (as
    `internal/fortran/kdump_test.go`) the MACRO of the files `KDUMP_SRC`
    names into `KDUMP_OUT`.
  - `commonvalues.go.txt` is not a measuring aid but a pass that was
    measured: subtask 9's "common values across blocks", which the phase
    built and did not adopt (the phase doc's log says why). Its first
    lines say how to put it back to measure it again.
  - `measure.sh.txt` is the script the phase runs after each change: it
    copies the compiler's packages from the repository into the clone,
    runs the kernels, the corpora, and FCALC there, and prints each
    against the baseline's run (`$S/meas/base`) through `compare.py.txt`.
    The phase doc's tables are its output. A corpus program's references
    are the lowest of its runs, since the first RUN on each of the test's
    consoles pays for setting up.
