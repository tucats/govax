# PCALC, fcalc in PL/I

The PL/I program's milestone (`docs/planning/PHASE-133 - PLI milestone.md`;
Part A is its survey): fcalc, the Fortran 90 calculator (`testdata/fcalc`),
rewritten in VAX-11 PL/I as PCALC. Its sources are in `internal/pcalc/src`,
compiled in the order `compiles.txt` gives, each `/G_FLOAT`.

PCALC runs fcalc's own scripts: `internal/console`'s `TestPcalcMilestone`
runs every `testdata/fcalc/name.in` on PCALC and holds what it prints to
fcalc's `name.out`, with fcalc's name mapped where PCALC prints its own (the
`pcalc> ` prompt at a line's start, the `%PCALC-` and `-PCALC-` messages, and
the headings of the files SAVE and LOG write; echoed lines and the files'
type, `.fcalc`, stay fcalc's). `basics` and `errors` are held to their
`.file.out`, fcalc's transcript of the script read from a file: those two
type lines longer than the 133 characters FTNRTL reads at a terminal, and
GOVAX$PLIRTL reads a line whole wherever it comes from. The files the scripts
write are held to `testdata/fcalc/expected`, mapped, and fcalc's
`oneshot.com` runs PCALC when the logical name `CALC$IMAGE` names it
(`DEFINE CALC$IMAGE PCALC.EXE`). A line whose numbers may come out otherwise
(arithmetic done in another order) is listed, with its reason, in
`pcalcDifferences`; the list is empty: every number PCALC prints is fcalc's,
digit for digit. PCALC's transcript is laid out as fcalc's at a terminal: the
line after a prompt goes on in the prompt's line, its first record as long as
any other (132 characters), as a terminal shows fcalc's READ ending the
prompt's record and the line starting one of its own.

Before PCALC can run a script, its files are held to fcalc's modules by
twin drivers (`TestPcalcModules`): `drivers/name.f90` uses fcalc's modules and
`drivers/name.pli` PCALC's files, each doing the same operations on the same
values (computed from whole numbers by the same operations, so the same bits),
and the two must print the same lines, the name mapped as above. A driver's
`name.dat`, if it has one, is copied beside it as `NAME.DAT` for both to read.

`TestPcalcMilestone` builds PCALC as fcalc's milestone builds fcalc: /OPTIMIZE
and /NOOPTIMIZE, each with paging off and on, and with paging off /CHECK=ALL
and /NOOPTIMIZE/DEBUG=ALL, each running every script.

This directory holds what can't be shared:

| Directory | What it holds |
|---|---|
| `prompt` | `prompt.pli`, how PCALC prompts, reads a line, and shows it, on GOVAX$PLIRTL's rules: the line shown after the prompt, on the prompt's line (a record READ leaves it open, at the terminal as from a procedure), the first record after a prompt holding 125 characters, the next 132, and lines over 199, or over what the READ's variable holds (the ERROR condition), too long. `prompt.in` is typed at the terminal, `prompt.com` gives the same lines as data lines, and both must print `prompt.out`, worked from those rules (`TestPcalcPrompt`). |
| `digits` | `digfor.f90` and `digpli.pli` compute the same 300 values by the same G_floating operations and write them, FORTRAN by ES at 12, 15, 16, and 17 significant digits and F40.6 and F40.12, PL/I by E and F formats at the same: `TestPcalcDigits` holds GOVAX$PLIRTL's digits to FTNRTL's, number by number, since fcalc shows a value by ES and SAVE's shortest round trip tries 15, 16, and 17 digits. |
| `drivers` | the twin drivers: `values` runs every operator, comparison, and value function between each pair of twelve values (ordinary, complex, huge, tiny, zero), every SET FORMAT at four SET DIGITS, every SET BASE, and the messages' procedures (FAIL, REPORT with and without the line shown, ALSO, warnings, SAY_PART's long line in 132-character records); `arrays` makes arrays from elements (a scalar from one, an overflow from one too large), copies and releases them (the count in use), and shows them (columns lined up, a tiny part beside a large one as zero, a row too wide for a line in groups, LIST's long line); `symbols` sets variables in an order that makes the tree deep, replaces, finds, and removes them (a leaf, an entry of one child, entries of two), lists and visits them by a callback, asks for the constants, defines, redefines, finds, removes, lists, and visits functions, and counts what is left once every table is cleared; `funcs` calls every built-in function on twenty values, the angle functions in each angle mode, the two-argument functions on pairs, and the list functions on lists, 2,414 calls read from `funcs.dat` by both twins (written with them by `genfuncs.py`), then the factorial and the table's questions (`rand` only where it fails: MTH$RANDOM's numbers aren't FTNRTL's); `parse` tokenizes and parses 57 lines of every token, operator, precedence, range, based number, and error, printing each token's value to 17 digits and each tree and its copy, and the nodes left in use (both written by `genparse.py` from one list of lines, so the two can't drift); `matrix` runs every matrix function, the matrix product, the solves (`\` and `/`), and the powers, 182 calls on matrices of whole numbers, fractions, complex numbers, and parts outside the safe band (1E150, 1E-150), and every error they give, shown to 15 digits so a last bit that differs shows, then the arrays left in use: the calls, each a line of `matrix.dat` naming the operation and its arguments' lines of value places, written by `genmatrix.py` (the two drivers are written by hand); `eval` runs the evaluator on the commands of `eval.dat`, a line each, its fields separated by `|`: 179 expressions evaluated (every operator on scalars and arrays, matrix literals of parts and their mismatches, AND and OR left unevaluated, built-ins mapped over arrays and given lists, IF's arm alone, indexes of every kind and their errors), variables set, functions defined and called (recursive, too deep, an undefined name inside, an error reported at the call), elements assigned, an expression evaluated with a name standing for a value, and built-in names asked about, each error reported with its line and column; then the arrays and nodes left in use, none; `numeric` runs the numerical commands on the lines of `numeric.dat` as the main program gives them a line: SOLVE by the secant method from a point (real and complex roots) and Brent's from a bracket, INTEGRATE (smooth, singular at an end, kinked, jumping, complex, zero, and failing integrands, at 12 digits, and once at 15, where its tolerance can't be met and it cuts the interval into all 200 pieces), DIFF, and ROOTS, with every reading error, and LET, DEF, SHOW, and DIGITS lines setting a variable, defining a function, showing a value, and setting the digits; `plot` runs TABLE and PLOT on the lines of `plot.dat` the same way: tables with FOR (steps given and not, a point's error by name) and of vectors, graphs with FOR, of vectors against their index and VERSUS another (sizes, a Y range, the axes, marks covering marks, points with no value), and every error; `state` runs the lines of `state.dat`, the driver's own commands: each setting as SAVE writes it, FILE_NAME of names with and without types and directories, SAVE of every kind of value (the fewest digits that read back, a literal or zeros() and pieces of rows) read back with its heading's time masked, files of commands run line by line (one too long, one missing) and nested (one already running), and LOG begun in an empty file (the twins share a volume), appended to, and closed twice. |
| `pcalcd.com`, `pcalcd.dbg` | PCALC under the debugger, fcalc's `fcalcd.com` made PCALC's: built `/NOOPTIMIZE/DEBUG=ALL` and linked `/DEBUG`, run on `fact(3)` with DBG$INPUT naming `pcalcd.dbg`, which breaks at each level of the user's function's recursion (PCEVAL's `CALL_USER`), walks the expression trees through chains of pointers (`FN->FUNCTION_ENTRY.BODY->NODE.KID->NODE.OP`, a NEXT that is null), reads the caller's frame through `F->FRAME` and PCEVAL's `CALLS`, declared outside every procedure, and shows the calls, logging itself. `internal/console`'s `TestPcalcDebugger` holds the session's log to `pcalcd.dlg` and the procedure's to `pcalcd.out`, SHOW CALLS's numbers, the MACRO line under a break, and its PL/I line number masked (`PCALCD_WRITE=1` writes them again; as fcalc's were, they were written by a run and each line checked by hand against the program's state). The echoed `pcalc> fact(3)` comes after the session: a PL/I stream line is written when it ends, and PCALC leaves the echo open after its prompt. |
