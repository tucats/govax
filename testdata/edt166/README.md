# edt166 — EDT's line mode, its start, and its files

The probe for `docs/planning/PHASE-166 - EDT plan and core.md`, subtask 1:
what VMS's EDT does when a session starts, in the line-mode commands
Phase 166 builds (TYPE and the implied TYPE, INSERT, EXIT, QUIT), with
the EDIT/EDT qualifiers, and what the files it writes are like. Its log
is the oracle for Phase 166's line mode (subtask 6) and the starting
point for Phase 167's.

Everything is typed by `edt166.script`, a terminal script
(`internal/termscript`) that `govax script --command` runs against the
simh VAX's console (Phase 165, Decision 12). The VAX permits one login,
so everything is at the console, as SYSTEM. The script makes its files
itself, with CREATE and CREATE/FDL, in `SYS$SYSDEVICE:[EDT166]`, which
it empties first; nothing is copied to the VAX.

| File | What it holds |
| ---- | ------------- |
| `edt166.script` | The cases, typed at the VAX by `govax script` |
| `edt166b.script` | The second run: the cases the first spoiled, and what it raised |
| `vax/edt166.capture` | The capture of the first run (2026-12-11): every byte the VAX sent, in termscript's notation, with each case's `NOTE` and each failed WAIT (`# FAILED at line N`) |
| `edt166c.script` | The third run: edt166b's B10, B11, and B12 again |
| `vax/edt166b.capture` | The capture of the second run (2026-12-11) |
| `vax/edt166c.capture` | The capture of the third run (2026-12-11), no failures |

## Running it

From the repository root, with the simh VAX's `.ini`:

```sh
govax script --command "vax <your simh .ini>" \
    --output edt166.out testdata/edt166/edt166.script
```

At the INTERACT, boot VMS, log in as SYSTEM, and press Ctrl/\ at the
`$ ` prompt. The script runs about ten minutes. Then copy `edt166.out`
to `testdata/edt166/vax/edt166.capture` (`*.out` is ignored by git).

The script pauses between keys (50 ms) and waits for EDT's `*` prompt
after each line-mode command and for DCL's `$ ` after each DCL command;
no command or text it types holds either. A line typed in INSERT's
insert state, which has no prompt, is followed by `WAIT QUIET`. Where
EDT may or may not start (a directory that isn't there, a wildcard,
`/NOCREATE`), the script waits for quiet and types QUIT, which ends EDT
if it started and is DCL's IVVERB if it didn't. A failed WAIT is
recorded in the capture and doesn't end the run.

## The cases

| Case | What it shows |
| ---- | ------------- |
| S01 | The terminal (VT100, 80 × 24), Ctrl/T and Ctrl/Y enabled; no EDTSYS, EDTINI, SYS$LIBRARY:EDTSYS.EDT, or EDTINI.EDT to change EDT's defaults; whether EDT.EXE is installed (for the image name WHAT shows); the symbol EDIT |
| S02 | The files: LETTER.TXT (six lines), LONG.TXT (a 100-character line, a tab), EMPTY.TXT (no records), and ATTR.COM, which writes a file's organization, record format and attributes, MRS, LRL, FSZ, and EOF |
| E01–E04 | A session's start: a file that exists, one that doesn't, one with no records, and no file named (DCL's prompt); QUIT, `$STATUS`, and that QUIT leaves no file |
| T01 | TYPE's forms: the current line, a number, THRU and `:`, a range backwards, WHOLE, REST, BEFORE, BEGIN, END, `+n`, `-n`, `.`, strings in both quotes and backwards, a string not found, /BRIEF, /STAY, numbers past the end, 0, a fraction that isn't a line, and the current line after each |
| T02 | The implied TYPE: Return, a number, a range, `+n`, `-n`, `%WHOLE`, `%BEGIN`, `%END`, Return past the end, WHOLE without `%`, a string, `=MAIN`, `=PASTE` |
| T03 | Abbreviations (T, TY, TYP, QUI), lowercase, two commands joined by `;`, a line longer than the screen, a tab |
| C01 | Commands EDT can't take: an unknown word, a range left open, an unknown qualifier, two ranges, a string left open, INSERT without `;`, the ambiguous `S`, a buffer that isn't there |
| C02 | Ctrl/C, Ctrl/T, and one Ctrl/Z at the `*` prompt |
| C03 | Ctrl/Y at the prompt, DCL's own commands meanwhile (the journal looked for with F$SEARCH), CONTINUE |
| C04 | Ctrl/Y, then a command that runs an image, ending EDT: `$STATUS`, and whether the journal is left |
| I01 | INSERT `;text` above the current line and above a line named, an empty line, the current line after |
| I02 | INSERT's insert state: three lines between 2 and 3, lines between 2.1 and 2.2 (twice), before line 1, after the last, twelve between two lines, an empty insert; EXIT's summary, `$STATUS`, the new version and its attributes |
| I03 | INSERT in a new file, EXIT, its attributes |
| X01 | EXIT of a file with no records, and of a new file with nothing in it |
| X02 | EXIT to a directory that isn't there (does EDT stay?), EXIT with a name only, with a type only |
| X03 | SHOW SUMMARY, SET NOSUMMARY, and EXIT without its summary |
| X04 | A file with no type; a directory that isn't there; a wildcard; a list |
| Q01 | /OUTPUT, and EXIT naming a file with /OUTPUT given |
| Q02 | /NOOUTPUT, and EXIT naming a file with it |
| Q03 | /READ_ONLY's EXIT; the journal while a session runs, with and without /READ_ONLY (Ctrl/Y, then DIRECTORY) |
| Q04 | /NOCREATE, a file that isn't there and one that is |
| Q05 | QUIT/SAVE and EXIT/SAVE, and /JOURNAL's name |
| N01 | EXIT /SEQUENCE:100:10: the file's attributes and records (DUMP), its lines' numbers when edited, a line inserted, EXIT /SEQUENCE keeping them, and EXIT without it |
| W01 | WRITE, WRITE /SEQUENCE, and WRITE of a range: the files' attributes |
| F01–F03 | Fixed-length records (20 bytes): EXIT keeps them, its records padded, and a line too long for one at EXIT; an indexed file |
| V01 | SHOW VERSION, FILES, BUFFER, TERMINAL, SCREEN, LINES, NUMBERS, MODE, KEYPAD, CURSOR, TEXT, FNF at a session's start |
| P01 | EDIT/EDT in a command procedure, its commands read from SYS$INPUT (the procedure), without and with SET VERIFY |
| Z01 | The directory at the end |

## The first run, and the second

The first run (VMS 7.1, EDT V3.12-03) had 11 failed WAITs, noted in its
capture where each happened. Four were EDT's own answers, which the
script hadn't expected: `QUI` isn't QUIT; EXIT with no file under
`/NOOUTPUT` or `/READ_ONLY` says "File specification required" and
stays; EXIT's `/SAVE` goes after its file. And SHOW BUFFER's `=MAIN
1*` met a `WAIT "*"`. The other failures are the commands typed while
the script was a prompt behind, each answered by EDT or DCL, so every
case's output is still there, if not always the session it meant:

- C01 ran in T03's session (LONG.TXT), not LETTER.TXT's;
- Q02's and Q03's `$STATUS` were typed to EDT; Q05's EXIT/SAVE and its
  DIRECTORY too, and N01's EXIT ran in Q05's session (the same file);
- F02's attributes and DUMP after the failed EXIT were typed to EDT;
- V01's outputs are each one command late (SHOW BUFFER's `*`);
- X04's and Q04's `$STATUS` are DCL's IVVERB, from the QUIT typed to
  make sure EDT had ended.

`edt166b.script` runs those again, waiting for `<CR>*` (EDT's prompt is
always a CR and `*`) and `<NUL>$ ` (DCL's), which no output here meets,
and adds: QUIT's and EXIT's shortest forms, three Ctrl/Z, Ctrl/Y then
STOP or EXIT, fixed records of exactly their size, the sequence
numbers' bytes, SHOW BUFFER before and after the file is read, Ctrl/C
in the insert state, and `$STATUS` after EDT ends at its start. It uses
the files the first run left, so it runs after it, the same way, its
capture copied to `vax/edt166b.capture`.

In the second run, Ctrl/C in INSERT's insert state (B10) didn't end
it, and the script, waiting for EDT's prompt, typed the rest of B10
and all of B12 and B11 as text, until the author ended the insert
state and QUIT by hand. Its B01 to B09 and B10's first half stand.
`edt166c.script` runs B10, B12, and B11 again, a Ctrl/Z after the
Ctrl/C either way (it ends the insert state, or at the prompt only
shows the prompt again).

## What the run changes on the VAX

`SYS$SYSDEVICE:[EDT166]` and its files, which the next run empties. The
terminal is left at VT100, 80 × 24, with Ctrl/T and Ctrl/Y enabled.

## The oracle

`TestEDT166Oracle` (`internal/multitest/edt166oracle_test.go`) types the
three scripts' keys at govax's console, in order, as one script: each
key when the terminal reads, the scripts' WAITs and SLEEPs dropped.
It splits govax's capture and VMS's at the `CASE` notes and compares
each case whole: NULs dropped, each run of CRs and LFs holding an LF made
one, and dates, file IDs, and Ctrl/T's line read as any. (Until Phase
177, which made govax write DCL's prompt as VMS does, a newline before
DCL's `$ ` was dropped too.) Line mode's own bytes are held exactly by
`internal/edt`'s tests and `TestEDTLineModeBytes`. The cases that differ
for want of a later phase (the journal), by design (SHOW VERSION), or
of what isn't EDT's (DUMP's layout, the VAX's setup) are listed in the
test's `edt166Theirs` with their reasons, and reported without failing.
`GOVAX_EDT166_DUMP=dir` writes both sides of each case that differs.
