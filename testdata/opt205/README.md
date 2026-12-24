# testdata/opt205: Phase 205's kernels and profiler

What `docs/planning/PHASE-205 - PLI performance.md` measures with.

- `kernels/` are ten small PL/I programs, each spending its instructions
  in a kind of code `testdata/opt131/kernels` doesn't have (the phase
  doc's Part A lists them). `TestPLIPrograms` runs them with the corpus,
  compiled both ways, and logs what `/OPTIMIZE` gains (`go test -v`).
- `model.py` computes what each must print, by independent means
  (Python's integers, fractions, and decimals): run it with `python3
  model.py`. The `.out` files hold those values as PUT writes them.
- `measure/survey205_test.go.txt` profiles PCALC on fcalc's scripts and
  names the routines, PCALC's and PLIGRTL's, from link maps. It needs, in
  a scratch clone, Phase 84's hook (`testdata/opt84/measure/measure.patch`)
  and a hook in `internal/link`'s `Link`, `SurveyHook func([]string)`,
  given each image's full map (`img.Map(MapOptions{Full: true})`).
  Rename it to `.go` in `internal/console` and run `TestSurvey205` with
  `SURVEY_OUT` naming a directory.
