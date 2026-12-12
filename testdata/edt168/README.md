# edt168 — EDT's nokeypad commands, in hardcopy change mode

The probe for `docs/planning/PHASE-168 - EDT nokeypad commands.md`,
subtask 1: what VMS's EDT does with each command of the manual's Part IV
(the nokeypad language). It runs in hardcopy change mode (SET TERMINAL
HCPY, then CHANGE), where EDT prints the current line with the cursor's
character in brackets at a `C*` prompt. That lets a log of lines show
where the cursor is after every command. Its logs are the oracle for
Phase 168 (subtask 9). Phases 166 and 167's probes, `testdata/edt166` and
`testdata/edt167`, are the oracle for line mode.

Everything is typed by two terminal scripts (`internal/termscript`),
which `govax script --command` runs against the simh VAX's console (Phase
165, Decision 12) as SYSTEM. The scripts make their files themselves
with CREATE and a small command procedure, in `SYS$SYSDEVICE:[EDT168]`.
The first script empties that directory. Nothing is copied to the VAX.

| File | What it holds |
| ---- | ------------- |
| `edt168.script` | The first half: into and out of hardcopy change mode, every entity's movement, the command line's parser |
| `vax/edt168.capture` | The first half's capture (2026-12-11) |
| `edt168b.script` | The second half: the verbs (D and undelete, I, R, ASC, `^c`, DATE, case, select ranges, CUT, APPEND, PASTE, KS, S, SN, the tab commands, FILL, EXT) |
| `edt168c.script` | A short third part: what the first two left open (the B and E entities' directions, the cursor across modes, CUT, APPEND, and PASTE's line numbers, KS, `^` alone, HELP, the line shown under SET TEXT, SET SCREEN, and EIGHTBIT) |
| `vax/edt168b.capture` | The second half's capture (2026-12-11) |
| `vax/edt168c.capture` | The third part's capture (2026-12-11) |
| `edt168d.script` | A short fourth part: what the third left open (CUTW and DW from inside a word, KS after a paste ending in a break, the numbers of a split line and of a PASTE at `[EOB]`, `^` past anything typed, HELP left with the space bar, R) |

## Running it

From the repository root, with the simh VAX's `.ini`, run the first
half and then the second:

```sh
govax script --command "vax <your simh .ini>" \
    --output edt168.out testdata/edt168/edt168.script
govax script --command "vax <your simh .ini>" \
    --output edt168b.out testdata/edt168/edt168b.script
govax script --command "vax <your simh .ini>" \
    --output edt168c.out testdata/edt168/edt168c.script
govax script --command "vax <your simh .ini>" \
    --output edt168d.out testdata/edt168/edt168d.script
```

The later scripts use the files the first made,
and each sets the directory itself, so VMS may be booted again between
them.

At each INTERACT, boot VMS (or, the second time, find it at DCL), log in
as SYSTEM, and press Ctrl/\ at the `$ ` prompt. Then copy each `.out` to
`testdata/edt168/vax/` as `edt168.capture`, `edt168b.capture`,
`edt168c.capture`, and `edt168d.capture`. Git
ignores `*.out`.

## Waits and safety keys

- **Waits.** EDT's line-mode prompt is matched by `<CR>*` and DCL's by
  `<NUL>$ `, as in Phases 166 and 167. Hardcopy change mode's prompt is
  SET PROMPT's HCCHANGE default, `<CR><LF>C*`. EDT ends each line with
  LF and then CR, so the prompt arrives as LF, CR, `C*` and is matched
  by `<CR>C*`. (The first try waited for `<LF>C*` and timed out at every
  prompt.) No file holds `C*`.
- **Unknown answers.** The insert state (I and R), the prompt form
  (`?'text'`), XLATE, and any command whose answer isn't known are
  followed by `WAIT QUIET`.
- **Every session** starts on a file's version 1 with SET TERMINAL HCPY
  and CHANGE, and ends with the nokeypad QUIT, so every case begins from
  the same text.
- **Not knowing which mode EDT is in.** EX would be EXIT if EDT were in
  line mode, so EX is never typed unless EDT is known to be in change
  mode. Where the mode isn't known (after a CHANGE that may fail, and
  after Ctrl/Z at `C*`), the script types CHANGE first. In line mode
  CHANGE enters change mode; in change mode it is an error. Either way
  EDT is then in change mode, and EX returns it to line mode safely.
- **Failed waits.** A failed WAIT is recorded in the capture and
  doesn't end the run.

## The files

| File | Made by | What it holds |
| ---- | ------- | ------------- |
| `LIST.TXT` | CREATE (S02) | Six lines of different lengths, the fifth empty |
| `CASE.TXT` | CREATE (S02) | The manual's case examples: "Maynard, MA", "albuquerque", "The United States of America", mixed case |
| `TABS.TXT` | CREATE (S02) | The manual's four "This is the ... line of text." lines |
| `TEXT.TXT` | `MKTEXT.COM` (S02) | Sentences ending in `.`, `!`, `?`, with one and two blanks after; punctuation and hyphens; paragraphs split by an empty line, a line of three blanks, and two empty lines; a tab; "Mr. Smith"; a form feed alone on a line; a second page |

`MKTEXT.COM` makes the tab and the form feed with DCL's bit-field
assignment (`T[0,8] = 9`), so the terminal never has to send them. It
was run on govax, and TEXT.TXT's records were as intended (a DUMP/RECORD
at the end of S02 shows them on VMS too).

## The cases

`edt168.script`:

| Case | What it shows |
| ---- | ------------- |
| S01, S02 | The terminal (VT100, 80 × 24), the directory, the files |
| E01 | Into hardcopy change mode and out: SHOW TERMINAL and SHOW MODE after SET TERMINAL HCPY; CHANGE alone, with a line number, a string, END, a buffer (new, then MAIN), nokeypad commands after `;` (with and without a range, no blank before `;`); the cursor and the line shown on entering; EX and the current line after it; CHANGE with a line or string that isn't there and with a qualifier; `C` and `CHA` |
| E02 | Ctrl/Z at `C*`; SET NOKEYPAD and CHANGE; SHOW PROMPT HCCHANGE; EXT with line commands (SHOW, TYPE, FIND, several with `;`, `CHANGE ;2C` at the end), EXT alone, EXT with a bad command, lowercase; QUIT `/SAVE` |
| E03 | EDIT/EDT on an LA36: EDT's terminal type, SHOW SCREEN, and CHANGE going to hardcopy change mode by itself |
| M01 | C, L, BL, EL, NL with counts and signs: across line terminators, at the buffer's top and `[EOB]`, an empty line, counts past the ends |
| M02 | V: the column kept across short and empty lines, `[EOB]`; ADV, BACK, a sign that overrides the direction for one command, `"string"BACK` and `ADV` |
| M03 | W, BW, EW over punctuation, hyphens, a tab, and line ends, both ways; from inside a word; SET WORD NODELIMITER; SET ENTITY WORD |
| M04 | SEN, BSEN, ESEN with `.`, `!`, `?`, two blanks, "Mr. Smith", a sentence over two lines; SET ENTITY SENTENCE |
| M05 | PAR, BPAR, EPAR with an empty line, a line of blanks, and two empty lines; SET PARAGRAPH WPS; SET ENTITY PARAGRAPH |
| M06 | PAGE, BPAGE, EPAGE at a form feed; SET ENTITY PAGE |
| M07 | BR, ER (with a count); strings both ways, in single quotes, `""` for the search string again, not found; SET SEARCH EXACT, END, BEGIN; a count before a string; commands after a string; a string not closed, with a leading blank, with a doubled quote |
| P01 | The command line: several commands with and without blanks, signs (`+-`, `--`), counts (0, leading zeros, 32767, 32768, 99999), repeats (nested, with blanks, unbalanced, empty, signed), the final `.`, `;`, lowercase, unknown words, `=` and buffers where none is taken, a verb with no entity, a count alone, `S` and `SN` with no search string |
| P02 | The prompt form `?'text'` (an entity, a count's entity, a verb's entity, nothing typed, double quotes); GOLD and RESET typed as commands |

`edt168b.script`:

| Case | What it shows |
| ---- | ------------- |
| S03 | The terminal and the directory (VMS may have been booted again since the first half) |
| D01 | D with each entity (C both ways, W, BW, EW, L, EL, BL, NL, a string both ways, SEN, PAR, ER, BR), the cursor after each, the buffer after; D in an empty buffer |
| U01 | UNDC, UNDW, UNDL with nothing deleted; after a forward and a backward delete (the cursor after each); counts; a line terminator in each buffer (DC at a line's end, DW at a line's end, DEL, DBL) |
| I01 | I's one-line form (`^Z` to end it; a leading blank; empty; `^M` inside; a repeat and a count; commands after it), I alone with the text on the next line ending in `^Z`, and with Ctrl/Z (back to line mode at `C*`, then CHANGE); `^c` (letters, `[`, `?`, lowercase, `^` alone); ASC (none, 7, 13, 32, 65, 255, 256, a repeat); DATE in a line and at its end |
| R01 | R's one-line form with W, L, a string, and `-3C`, and an empty replacement; R alone with the text on the next line, and with Ctrl/Z; R's effect on the delete buffers |
| C01 | CHGC, CHGL, CHGU with entities, counts, and signs; DUPC, DLWC, DMOV over moves, a string search |
| C02 | CHGCSR, CHGLSR, CHGUSR with no select range: CHNGCASE's chart (on the search string after a search, with CLSS, forward and backward with and without a count, SET SEARCH END) |
| S01 | SEL, DESEL, TGSEL; a second SEL; SR with no range; EXT TYPE SELECT with a range of whole lines and none; a range set backward; SSEL with a string, `""`, a sign, not found, none, unclosed, a blank before; SEL inside a line command |
| B01 | CUT and PASTE (lines, words, counts); CUT, APPEND, PASTE with a named buffer; PASTE of a buffer not there, with a blank before `=`, of the current buffer; PASTEKS both ways; KS alone; a line terminator cut alone; a partial line appended; CUT into the current buffer; SHOW BUFFER after each |
| B02 | S with both strings, counts, signs, not found; SN; `S///`, either string left out, S alone; other delimiters (`*`, `!`, a letter, a digit), not closed; after CLSS; SUBS's definition `CUTSR=DELETE PASTEKS""` |
| T01 | TAB, TC, TD, TI, TADJ under SET NOTAB and SET TAB 4; TC at a column that is a multiple and one that isn't; SHOW TAB's level; TADJ's level and entity counts and signs; TD past zero |
| F01 | FILL with L, a count, PAR, SEN, SR without and with a range, W and C; SET WRAP 30 |
| X01 | BELL, DEFK, HELP, REF, TOP, SHL, SHR, KS, CLSS in hardcopy change mode; XLATE at a terminal |
| X02 | The directory (no file EDT wrote) |

`edt168c.script`:

| Case | What it shows |
| ---- | ------------- |
| S04 | The terminal and the directory |
| Y01 | Every entity from `A new pa[r]agraph` with ADV, `-`, BACK, and BACK with `+`, each one command line from the same place |
| Y02 | The B and E entities from line 4's start and from its terminator, the same four ways; W, EW, BW, SEN, PAR from a blank between sentences |
| Y03 | The cursor after EX and CHANGE, after line mode's TYPE and FIND, after EXT TYPE, SHOW, FIND, and INSERT, and after `=MAIN` and `=MAIN .` |
| Y04 | The line numbers in MAIN, PASTE, and NEW after each CUT, APPEND, and PASTE |
| Y05 | PASTE, PASTEKS forward and backward, and KS alone both ways on LIST.TXT's first line; PASTE with a count |
| Y06 | `^` alone (first, after C, after `^A`), HELP and `3HELP` (each followed by Return, as HELP may read a key), R alone, RW then I, XLATE alone and with text |
| Y07 | SET TEXT END in the line shown; code 252 and a tab under the cursor with EIGHTBIT and NOEIGHTBIT; a line of 83 characters at SET SCREEN 80 and 40 with the cursor near the break |

`edt168d.script`:

| Case | What it shows |
| ---- | ------------- |
| S05 | The terminal and the directory |
| Z01 | CUTW, DW, DEW, and `-CUTW` from inside a word, on a line from the file and on a pasted one, with the buffers after |
| Z02 | Y04's path again to its `BR 3C CUTW`, the move and the cut on separate lines |
| Z03 | PASTEKS and BACK PASTEKS of text ending in a break, and of a whole line; `PASTE KS` with a blank |
| Z04 | The line numbers after UNDL, UNDC, and UNDW split a line mid-way, and after PASTE at `[EOB]` and mid-line |
| Z05 | `^` at column 41, past anything typed before |
| Z06 | HELP, `3HELP`, and HELP then `A`, each left with the space bar; R, RW, `RWIabc^Z`, `3R`, `RIx^Z` |

## The run

The author ran `edt168.script` and `edt168b.script` on 2026-12-11 (VMS
7.1, EDT V3.12-03). What they show is the phase doc's "The probe's
run".

- **First tries.** The first try of each found a fault in the script:
  - the change-mode waits were `<LF>C*`, though EDT writes LF and then
    CR;
  - `edt168b.script` set no directory after VMS was booted again, and
    typed text after I and R alone, which start no insert state in
    hardcopy change mode.
- **The captures** are of the second tries. `edt168.capture` has no
  failed wait. `edt168b.capture` has one, at X01's DEFK, which read the
  next line's H as the key to define. That shifted the rest of X01 by
  one line, so each output there belongs to the command before.
- **The third part** ran the same day. `edt168c.capture` has four
  failed waits, all in Y06: HELP reads keys until the space bar, so the
  lines after it (Return, `3HELP`, `R`, `RW`, `RWIabc^Z`) were help
  keys until the blank in `EXT TYPE 1` ended it. The oracle leaves Y06
  out from HELP on.
- **The fourth part** ran on 2026-12-12. `edt168d.capture` has no
  failed wait: each HELP was left with the space bar.

## What the run changes on the VAX

The run makes `SYS$SYSDEVICE:[EDT168]` and its files, which the next run
empties. It leaves the terminal at VT100, 80 × 24 (E03 sets it to LA36
for a moment), with Ctrl/T and Ctrl/Y enabled.

## The oracle

Two tests replay the captures:

- `internal/edt`'s `TestProbeSessions` runs each case's EDT session
  through `Run` and compares every byte EDT writes, step by step.
- `internal/multitest`'s `TestEDT168Oracle` types the four scripts at
  govax's driven console and compares case by case: DCL, the files, and
  the terminal too. It leaves out DUMP and SET TERMINAL/DEVICE_TYPE
  steps, which aren't EDT's.

Both list the cases that differ, with the reasons: DEFK's key read
(X01), HELP's pages (Y06, Z06), and the setup cases. Y04 and Z04 show a
PASTE's last line at `[EOB]` with a number VMS left unset; both tests
put govax's number in its place and compare the rest.
