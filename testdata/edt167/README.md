# edt167 — EDT's line mode, complete

The probe for `docs/planning/PHASE-167 - EDT line mode.md`, subtask 1:
what VMS's EDT does in every line-mode command of the manual's Part III
that Phase 166 didn't build, with their ranges, buffers, qualifiers,
messages, and reports, and the SET and SHOW commands. Its logs are the
oracle for Phase 167 (subtask 9). Phase 166's probe, `testdata/edt166`,
is the oracle for what it covered (the start, TYPE, INSERT, EXIT, QUIT,
the files EXIT writes), and its README has the bytes line mode writes.

Everything is typed by two terminal scripts (`internal/termscript`) that
`govax script --command` runs against the simh VAX's console (Phase 165,
Decision 12), as SYSTEM. The scripts make their files themselves, with
CREATE, small command procedures, CONVERT, and a batch job, in
`SYS$SYSDEVICE:[EDT167]`, which the first empties; nothing is copied to
the VAX.

| File | What it holds |
| ---- | ------------- |
| `edt167.script` | The first half: buffers, ranges, line numbers, COPY, MOVE, DELETE, REPLACE, FIND, `/QUERY`, `/DUPLICATE` |
| `edt167b.script` | The second half: search, SUBSTITUTE, NEXT, WRITE, INCLUDE, PRINT, RESEQUENCE, other files read, FILL, TAB ADJUST, SET and SHOW, DEFINE KEY, the display, the shortest forms |
| `edt167c.script` | A short third part: what the first run left open (VFC bytes by DUMP/BLOCK, MOVE into itself, LAST, RESEQUENCE with a zero, INCLUDE of a wildcard, FILL's numbers) |
| `vax/edt167.capture` | The first half's capture (2026-12-11) |
| `vax/edt167b.capture` | The second half's capture (2026-12-11) |
| `vax/edt167c.capture` | The third part's capture (2026-12-11) |

## Running it

From the repository root, with the simh VAX's `.ini`, the first half
and then the second:

```sh
govax script --command "vax <your simh .ini>" \
    --output edt167.out testdata/edt167/edt167.script
govax script --command "vax <your simh .ini>" \
    --output edt167b.out testdata/edt167/edt167b.script
govax script --command "vax <your simh .ini>" \
    --output edt167c.out testdata/edt167/edt167c.script
```

`edt167c.script` uses the files the first two left in the directory, so
it runs after them (it doesn't empty the directory).

At each INTERACT, boot VMS (or, the second time, find it at DCL), log in
as SYSTEM, and press Ctrl/\ at the `$ ` prompt. Then copy each `.out` to
`testdata/edt167/vax/` as `edt167.capture` and `edt167b.capture` (`*.out`
is ignored by git). The second half's V01 submits a batch job and waits
for it with SYNCHRONIZE, so SYS$BATCH must be running.

The waits are Phase 166's last: `<CR>*` for EDT's prompt and
`<NUL>$ ` for DCL's, which nothing else here meets. The insert state
and `/QUERY`'s prompt are waited for by `WAIT QUIET`. Where EDT's answer
isn't known, the script follows with a key that is harmless either way:
`Q`, which ends a `/QUERY` or is "Unrecognized command" at the prompt;
Ctrl/Z, which ends the insert state or a screen mode, or at the prompt
only shows the prompt again; an empty line after HELP, which ends a
help prompt or shows the next line. Each session starts on a file's
version 1 and ends with QUIT, so every case begins from the same text.
A failed WAIT is recorded in the capture and doesn't end the run.

## The files

| File | Made by | What it holds |
| ---- | ------- | ------------- |
| `LIST.TXT` | CREATE (S02) | Twelve lines, a calendar, lines 5 and 10 empty |
| `ATTR.COM` | CREATE (S02) | Writes a file's organization, record format and attributes, MRS, LRL, FSZ, EOF (edt166's) |
| `SUBST.TXT` | CREATE (T00) | The manual's SUBSTITUTE samples ("This is file A." to "E."), repeated words, numbers |
| `PARA.TXT` | CREATE (T00) | Two paragraphs for FILL: two blanks after a period, an indented line, a word longer than the width, a line of blanks, a tab |
| `SEARCH.TXT` | `MKSEARCH.COM` (T00) | fur, FUR, Fur, für, FÜR; eon, EON, eón; piece, Piece, pièce, Pièce; The, THE, the, tHE; a form feed; a line after it |
| `SPECIAL.TXT` | `MKSPECIAL.COM` (T00) | One line per character code (0, 1, 7, 8, 10, 11, 12, 13, 27, 31, 127, 128, 155, 159, 160, 164, 193, 215, 252, 253, 255) between "x" and "y"; tabs at three places; a 120-character line; "Mixed Case Text" |
| `JOB.LOG` | a batch job (V01) | A VFC file EDT didn't write: a batch log's print control |
| `STMLF.TXT`, `STMCR.TXT`, `STM.TXT` | CONVERT (V01) | PART.TXT's lines as stream-LF, stream-CR, and stream (CR LF) files |
| `WIDTH.TXT` | CREATE (X00) | For FILL: a line of exactly 40 characters, a period followed by two blanks near the 40th column, six one-word lines |

The 8-bit characters are made with DCL's bit-field assignment
(`C[0,8] = 252`), so the terminal never has to send them.

## The cases

`edt167.script`:

| Case | What it shows |
| ---- | ------------- |
| S01, S02 | The terminal (VT100, 80 × 24), the directory, LIST.TXT and ATTR.COM |
| B01 | SHOW BUFFER (MAIN's `*` while unread, the `=` mark, the order), FIND `=name` making a buffer, `BUFFER name`, `=MAIN .` and `FIND =MAIN .` returning to the line last current there, `=MAIN.` without a blank, names in lowercase, with digits, `_`, `$`, `-`, a long name, `=` alone |
| B02 | CLEAR: PASTE, a buffer, the current buffer (back to MAIN's line), MAIN, no name, a name that isn't there, `=name` and `BUFFER name` forms, two names |
| R01 | Range forms beyond Phase 166's: `FOR`, `#`, `AND`, commas, `ALL "string"` alone and after a range, `LAST`, `%LAST`, `ORIGINAL`, `SELECT` with no select range, `FOR 0`, `FOR 99`, `FOR` alone; the current line after each |
| R02 | Combinations (`"Calendar"+1`, `"Lunch"-1`, `BEGIN+2`, `END-1`, `3+2`, `6-1`, `. THRU +2`, `-2 THRU .`, strings at either end), `%` forms (WHOLE, BEFORE, REST, ALL, END), a string not found as a range's end, numbers too large or with too many places, `=PASTE WHOLE`, `=MAIN 2:3`, `THRU` without blanks, `THR`, `THROUGH`, `+` and `-` alone |
| N01 | The numbers `/DUPLICATE` gives: 150 lines between 4 and 5, then 3 lines between two of those, and again, until EDT runs out of places (two INSERTs at the end); Ctrl/C during a long TYPE ("Aborted by CTRL/C"); 1200 lines between 1 and 2; SHOW BUFFER |
| N02 | INSERT's numbers from a line with more places than the step (2.11, then before 3), between 2 and 2.01, and the insert state between 2 and 2.01 |
| C01 | COPY: its report, the line shown after it and the current line, `TO END`, `/DUPLICATE`, a range copied into itself, COPY with no `TO`, `TO` with no range, between buffers (made, moved to), `COPY TO =MAIN 1`, an empty buffer, `/DUPLICATE` of 0, 32768, and no value, two `TO`s, a range as the target, a line or string that isn't there |
| C02 | COPY `/QUERY`: the `?` prompt, Y, N, A, Q, lowercase, a bad answer, an empty answer, YES, Ctrl/Z, `/QUERY` with `/DUPLICATE` |
| M01 | MOVE: its report, to another buffer and back, `MOVE TO =PASTE`, a range moved into itself (three ways), `/QUERY`, MOVE with no `TO`, MOVE alone |
| D01 | DELETE: the current line, its report and the line shown after, a range, a string, `/QUERY` with Y, N, A, then Q, DELETE at `[EOB]`, `DELETE =buffer`, a string not found, WHOLE, an empty buffer |
| P01 | REPLACE: the one-line form, the insert state, nothing typed, `REPLACE =buffer 1;text`, with no range, at END, past the end |
| F01 | FIND: a line, strings forward and back, a string not found, END then INSERT, a number past the end, BEGIN, a range, FIND alone, buffers, `=MAIN .`, the same string twice, a qualifier |
| Z01 | The directory |

`edt167b.script`:

| Case | What it shows |
| ---- | ------------- |
| T00 | SUBST.TXT, PARA.TXT, MKSEARCH.COM and SEARCH.TXT, MKSPECIAL.COM and SPECIAL.TXT (DUMP of its first records) |
| H01 | SET SEARCH GENERAL, EXACT, WPS, CASE INSENSITIVE, DIACRITICAL INSENSITIVE, each with `TYPE ALL "..."` over SEARCH.TXT; BEGIN and END; BOUNDED at the form feed, forward and back; SHOW SEARCH after each; CI, DI, CASE, EX, two words at once, a bad word, none |
| U01 | SUBSTITUTE: the manual's samples (both strings, `///`, string-2 omitted, string-1 omitted, string-1 omitted with a string range), first match without a range and every match with one, "No substitutions", a count over WHOLE and the current line after, `/NOTYPE`, `/BRIEF`, `/BRIEF:4`, delimiters `* ! " 1 % _`, a string not closed, SUBSTITUTE alone, `/NOTYPE` with `/BRIEF`, SET SEARCH EXACT, another buffer |
| U02 | SUBSTITUTE `/QUERY`: Y, N, A over WHOLE; `/QUERY /BRIEF:6` with Q; several matches in one line |
| U03 | SUBSTITUTE NEXT and NEXT: both strings, none, `S NEXT`, `S N`, `N`, `///`, string-1 omitted, string-2 omitted (two ways), not found, delimiters, `SUBSTITUTENEXT`, a range |
| W01 | WRITE (a range, an empty buffer, no file, `/SEQUENCE:10:5`, `/SEQUENCE` with fractions, `:7`, past 65535, `:0:0`), INCLUDE (above the current line, into a buffer, a `/SEQUENCE` file, a file not there, a name or type left out, none, a directory not there, a wildcard), the files' attributes and records |
| W02 | RESEQUENCE: whole, `/SEQUENCE:100:10`, a range whose new numbers overlap the lines after, a range without `/SEQUENCE`, `/SEQUENCE:5`, `:0:0`, past 65535, another buffer, an empty one; the reports |
| W03 | PRINT: a buffer, a range, another buffer (staying), 130 lines (the form feeds), PRINT alone; the files' attributes and records |
| V01 | A batch log (VFC, print control) read, shown, and written; stream-LF, stream-CR, and stream files read and written; the attributes |
| L01 | FILL: SET WRAP 40, a range, WHOLE (paragraphs, the indented line, the blank lines), no range, SELECT, the screen's width (80, then 30), a word longer than SET WRAP 10, an empty buffer; the records of a filled file |
| A01 | TAB ADJUST: without SET TAB, with SET TAB 4, levels 1 to 5, a range with an empty line, SET NONUMBERS's view, negative counts past the margin, 0, no range, no count, `TAB 1 7`, `TA A`, `TAB ADJ`; SET TAB 0, SET NOTAB, SHOW TAB; the records (tabs or blanks) |
| G01 | SHOW of every parameter at a session's start (V3.12's texts, Phase 166's V01 having read them one command late), SHOW KEY of several keys, SHOW PROMPT of each type, SHOW alone, a bad word |
| G02 | SET of every parameter, then SHOW: CASE's flags in TYPE, CURSOR's bounds, ENTITY's four, FNF, HELP, KEYPAD, LINES and its effect on CURSOR, MODE, NUMBERS (TYPE and the insert state's prompt), PARAGRAPH, QUIET, REPEAT, SCREEN (TYPE at 40, the bounds 0, 133, 255, 256), TAB, TERMINAL's four groups, TEXT END and PAGE (TYPE END), TRUNCATE, VERIFY, WORD, WRAP's bounds; SET alone and a bad word |
| K01 | DEFINE KEY stored and shown by SHOW KEY: a keypad key, GOLD, CONTROL, CONTROL C and Y refused, GOLD 5, FUNCTION 24, key 22, a definition without quotes, no AS; DEFINE MACRO and DEFINE alone |
| Y01 | How SPECIAL.TXT's lines show: each control and 8-bit code under NOEIGHTBIT and EIGHTBIT, tabs, the 120-character line at SET SCREEN 40 with and without numbers, SET CASE's flags; SEARCH.TXT's form feed and 8-bit letters |
| Z01 | The shortest forms of the commands, each tried as `word /ZZZ` ("Unrecognized command" if it isn't one, another error if it is), with a harmless key after the words that might start the insert state, HELP, or a screen mode; `T3`, `TYPE3`, lowercase with blanks first, `;;`, a `;` at either end |
| Z02 | The shortest forms of `/BRIEF`, `/STAY`, `/DUPLICATE`, `/QUERY`, `/NOTYPE`, `/SEQUENCE`, and of SET and SHOW's words; `QUIT /ZZZ` |
| Z03 | The directory |

`edt167c.script`:

| Case | What it shows |
| ---- | ------------- |
| X00 | WIDTH.TXT |
| X01 | DUMP/BLOCK of the files WRITE `/SEQUENCE` wrote (SEQW, SEQX, SEQF, SEQI, SEQBIG, SEQZ, W2) and of the batch logs (JOB.LOG, JOBNEW.LOG): the VFC fields DUMP/RECORD hides |
| X02 | MOVE into its own range (to its first, middle, and last line, and the line after), MOVE `/QUERY` with Y, N, Y, Q and with A; the current line and the text after |
| X03 | LAST at the start, after a range, after FIND, after another buffer, after COPY; `LAST THRU 7` |
| X04 | RESEQUENCE `/SEQUENCE:0:0`, `:0:1`, `:1:0`, `:0.5:0.25` |
| X05 | INCLUDE `P*.TXT`, `*.TXT`, and `S*.TXT;*` into new buffers |
| X06 | FILL's numbers (SET WRAP 200, 20, and 30 over PARA.TXT), a line of exactly SET WRAP's width and one past it, two blanks after a period at the edge, one-word lines filled, SET WRAP 2 |
| X07 | The directory |

## The run

The author ran `edt167.script` and `edt167b.script` on 2026-12-11 (VMS
7.1, EDT V3.12-03); no wait failed. What they show is
`docs/planning/PHASE-167 - EDT line mode.md`'s "The probe's run". Two
cases asked less than they meant to: M01's moves into a range hit lines
whose numbers COPY had changed, and W01's DUMP/RECORD doesn't show a VFC
record's fixed part; `edt167c.script` asks again. The author ran it the
same day, with no failed wait; the phase doc's "The third part" has
what it shows.

## What the run changes on the VAX

`SYS$SYSDEVICE:[EDT167]` and its files, which the next run empties; a
batch job's entry, gone when it ends. The terminal is left at VT100,
80 × 24, with Ctrl/T and Ctrl/Y enabled.

## The oracle

`TestEDT167Oracle` (`internal/multitest/edt167oracle_test.go`) replays
the three scripts as `TestEDT166Oracle` replays edt166's, with the same
code (`runEDTOracle`): the scripts' keys typed at govax's console when
its terminal reads, the WAITs and SLEEPs dropped, and the captures split
at the `CASE` notes and compared case by case with the same
normalizations. Every case is held to VMS's but those listed in the
test's `edt167Theirs` with their reasons, which are reported without
failing: N01 (Ctrl/C in a long TYPE stops after the line being shown,
DEVIATIONS.md), and V01, Z03, and X07, which read a batch job's log, the
oracle's system running no queue manager (`TestEDT167Files` reads a log
instead). The test's `edt167Skip` names the steps not typed, with why:
DUMP and SET TERMINAL/DEVICE_TYPE in every case (not EDT's), SHOW
VERSION (govax's own) and SHOW HELP and SET HELP (SYS$HELP's translation) in G01,
G02, and Z02, and HELP in Z01 (its library is Phase 171's).
`GOVAX_EDT167_DUMP=dir` writes both sides of each case that differs.
