# edt170 — EDT's keypad mode at 24 × 80

The probe for `docs/planning/PHASE-170 - EDT keypad mode.md`, subtask 1:
what VMS's EDT does in keypad mode (CHANGE with SET KEYPAD, the default)
at a VT100. That covers each preset key's function and definition, GOLD
and its repeat counts, the prompts, Ctrl/K's dialogue, keys that DEFINE
KEY defines, and the HELP key's screens (their layout, not their text).
After each key, or each short group of keys, the script takes a picture
of the screen (`SCREEN`): the 24 rows, the cursor, the modes, and the
reverse-video runs. Those pictures are the oracle for Phase 170. The
capture also holds every byte EDT sent.

Earlier probes are the oracle for the other modes. `testdata/edt166`
and `testdata/edt167` cover line mode, `testdata/edt168` hardcopy change
mode, and `testdata/edt169` nokeypad mode on the screen, whose layout,
scrolling, and ways in and out keypad mode shares.

Everything is typed by four terminal scripts (`internal/termscript`).
`govax script --command` runs them against the simh VAX's console as
SYSTEM (Phase 165, Decision 12). The scripts make their files
themselves, with CREATE and a small command procedure, in
`SYS$SYSDEVICE:[EDT170]`. The first script empties that directory first.
Nothing is copied to the VAX.

| File | What it holds |
| ---- | ------------- |
| `edt170.script` | The first part: SHOW KEY for every preset key, DEFINE KEY's refusals, the moving keys, the deleting and undeleting keys, typed text and the inserting keys, SPECINS, SET WRAP as text is typed |
| `edt170b.script` | The second part: the select range and its keys, CHNGCASE's chart, GOLD's repeat counts and GOLD minus, SET NOREPEAT, FIND, FNDNXT, SUBS, COMMAND |
| `edt170c.script` | The third part: Ctrl/K, keys DEFINE KEY defined in use, HELP, the tab keys, refreshing, Ctrl/C, keys with no definition, Ctrl/T, GOLD Z. Its run stopped in K03 (see below) |
| `edt170d.script` | The fourth part: what the third's run lost, with no Ctrl/E |

The captures go in `vax/` once the author has run the scripts.

## Running it

From the repository root, with the simh VAX's `.ini`, run them in
order:

```sh
govax script --command "vax <your simh .ini>" \
    --output edt170.out testdata/edt170/edt170.script
govax script --command "vax <your simh .ini>" \
    --output edt170b.out testdata/edt170/edt170b.script
govax script --command "vax <your simh .ini>" \
    --output edt170c.out testdata/edt170/edt170c.script
govax script --command "vax <your simh .ini>" \
    --output edt170d.out testdata/edt170/edt170d.script
```

At each INTERACT, boot VMS (or find it at DCL), log in as SYSTEM, and
press Ctrl/\ at the `$ ` prompt. Then copy each `.out` to
`testdata/edt170/vax/` as `edt170.capture`, `edt170b.capture`,
`edt170c.capture`, and `edt170d.capture`. Git ignores `*.out`. The later scripts use the files
the first made, and each sets the directory itself, so VMS may be booted
again between them.

Each script takes about a quarter of an hour: keypad mode has no prompt
to wait for, so each step waits a second for the screen to be quiet.

## Waits and safety keys

- **Waits.** EDT's line-mode prompt is matched by `<CR>*`, and DCL's by
  `<NUL>$ `, as in Phases 166 to 169. Keypad mode has no prompt: SET
  PROMPT KEYPAD's default is empty. So each key typed there is followed
  by `WAIT QUIET 1` (a second with nothing sent) and then a `SCREEN`.
  CHANGE gets `WAIT QUIET 2`.
- **Keys.** The keypad's keys are named as termscript names a VT100's
  (`PF1` is GOLD, `KP7` PAGE, `KPCOMMA` DEL C, `KPMINUS` DEL W,
  `KPPERIOD` SELECT, `ENTER`). EDT puts the keypad in application mode,
  so they send `ESC O` sequences. Text typed into the buffer, a GOLD
  count's digits, and a prompt's answer are sent with `SEND`, which
  types no RETURN.
- **Every session** opens a file's version 1 and, unless the case is
  about another way out, ends with Ctrl/Z and line mode's QUIT. So every
  case begins from the same text. The one file written is SAVE.TXT, by
  P01's WRITE, and no later case reads it.
- **Unknown answers.** Where a key's effect isn't known, the keys after
  it are chosen to be safe either way. After a prompt that might still
  be open, Ctrl/U (which cancels a prompt, a GOLD count, or Ctrl/K) or
  Ctrl/W (a refresh, which also ends "Press return to continue") is
  typed, and each has its own picture. Neither is typed after the case
  for the key in question has taken its picture. Ctrl/O, Ctrl/Q,
  Ctrl/S, and Ctrl/Y are never typed in keypad mode, since the terminal
  driver acts on them.
- **Ctrl/E is simh's.** It is simh's WRU character, the key that stops
  the simulation, so it never reaches VMS. edt170c's K03 typed it at
  Ctrl/K's prompt (script line 271): simh stopped and gave its `sim>`
  prompt, every key after it went to simh, and the QUIT typed after the
  next failed wait ended simh, leaving the host's terminal in EDT's
  modes (keypad application, scrolling region 1 to 22). Its capture is
  kept as run. K03's pictures up to that key are good; the rest of the
  script's 184 failures are that one stop. `edt170d.script` runs what was
  lost with no Ctrl/E: K04 is K03 from that key on, Ctrl/A (preset `TC.`)
  being the preset control key redefined, and T01 uses GOLD E (also
  `TI.`). VMS was halted without a shutdown, so boot it again before the
  fourth part. Its S05 deletes any journal the stopped session left
  (SHORT.JOU).
- **Failed waits.** A failed WAIT is recorded in the capture and
  doesn't end the run. The risk of one is greatest at the end of P01
  (if COMMAND's SET NOKEYPAD doesn't switch modes at once) and in Z03 (if
  GOLD Z doesn't leave keypad mode). Each comes last in its script, so a
  failure there loses only the directory listing after it.

## The files

| File | Made by | What it holds |
| ---- | ------- | ------------- |
| `SHORT.TXT` | CREATE (S02) | edt169's SHORT.TXT: six lines of different lengths, the fifth empty |
| `WORDS.TXT` | CREATE | 13 lines for words, case, and searches: `The quick brown fox ...`; `Maynard, MA and Acton, MA` (MA at the end, for a search with RETURN); `back backspace backup BACK`; `Short one`, `Short two`; an empty line; a line of 67 characters with `line` twice; `Code, is a languge that needs languge typo fixes.` (for SUBS); the manual's four lines for FILL; `Last line.` |
| `OUTLINE.TXT` | CREATE | The manual's outline for the tab keys: `I. Main Topic`, `A. Major Subtopic`, `B. Major Subtopic`, `1. Minor Subtopic`, `2. Minor Subtopic`, `II. Second Main Topic` |
| `NUM.TXT` | `MKFILES.COM` (S02) | edt169's: 60 lines, `Line nn of NUM.TXT, a numbered line`, but each seventh is only `Line nn` |
| `PAGES.TXT` | `MKFILES.COM` | edt169's: 50 lines, `Page text nn`, but lines 12 and 40 are a form feed alone |

`MKFILES.COM` is the part of edt169's that makes NUM.TXT and PAGES.TXT,
unchanged.

## The cases

`edt170.script`:

| Case | What it shows |
| ---- | ------------- |
| S01, S02 | The terminal (VT100, 80 × 24, Ctrl/Y on, Ctrl/T off), the directory, the files |
| K01 | In line mode, SHOW KEY for keypad keys 0 to 22 (22 is no key), GOLD 0 to 21, CONTROL A to Z, GOLD CONTROL A to Z, GOLD A to Z, GOLD with a small letter and with `*`, `.`, `[`, `]`, `/`, `-`, `"!"`, GOLD CONTROL `[` and `]`, DELETE, GOLD DELETE, FUNCTION 1 to 40; SHOW KEYPAD, REPEAT, AUTOREPEAT, PROMPT KEYPAD, WRAP, SEARCH |
| K02 | DEFINE KEY for the keys the manual says can't be defined (CONTROL C, O, P, Q, S, X, Y, `[`; GOLD `-`; GOLD CONTROL C and Y), GOLD 5 (keypad 5, which can), the linked CONTROL H, I, J, M, a definition of RESET, of GOLD, RESET and GOLD inside a longer one, an empty one, GOLD with a small letter, GOLD `!` with and without quotes, key 20 (GOLD itself) and GOLD 20; SHOW KEY after each |
| M01 | WORD, CHAR, EOL, LINE, BACKSPACE forward, then under BACKUP; RIGHT at a line's end, LEFT at its start; DOWN and UP keeping column 20 across short and empty lines, and the column reset by another key; BOTTOM, TOP; CHAR and WORD at `[EOB]`, CHAR and LINE backward at the top |
| M02 | SECT forward to the end and back to the top; FILL with no select range |
| M03 | PAGE forward through both form feeds to `[EOB]`, then back |
| D01 | DEL C and UND C, DELETE and UND C (where the cursor lands each time); DEL W at a word's start, inside one, and on a line's last word; LINEFEED inside a word, at a word's start, on a blank, at a line's start; UND W; then, in a second session, DEL L inside and at the start of a line, DEL EOL inside a line and on its terminator, Ctrl/U inside a line and at its start, Ctrl/X; UND L after each |
| I01 | Typed text; RETURN inside a line, at its start, at its end; DELETE back across a line's start; OPEN LINE inside a line and at its start; TAB with SET NOTAB; Ctrl/L; Ctrl/M; SPECINS with the number shown and edited by DELETE (13, 252, 300), a count with CHAR; text at `[EOB]`; a line typed past column 80 |
| I02 | SET WRAP 30: text typed at `[EOB]` up to and past column 30, a blank after the column, a word of 40 letters, and text typed inside a line with and without blanks |
| X01 | The directory |

`edt170b.script`:

| Case | What it shows |
| ---- | ------------- |
| S03 | The terminal and the directory |
| R01 | SELECT, WORD, SELECT again, RESET; SELECT over two lines and CUT; PASTE; SELECT and APPEND; PASTE of both; CUT and APPEND with no select range |
| R02 | REPLACE; SELECT over four lines and FILL; SHOW BUFFER (the DELETE buffer) through COMMAND |
| C01 | CHNGCASE on a letter forward and under BACKUP; on a select range; with GOLD 3 both ways; on the search string at its start (SET SEARCH BEGIN) and after it (SET SEARCH END); GOLD minus 2 |
| G01 | GOLD and a count, the count shown and edited; with LINE, DOWN, a typed `.`, RETURN, typed letters; GOLD minus, alone and with a count; Ctrl/U after a count; GOLD GOLD; a count of 40000; a count before COMMAND; GOLD and `x` (no definition), GOLD UP; a count with DEL L, then UND L; SET NOREPEAT, then GOLD and digits, and SPECINS; SHOW REPEAT; SET REPEAT |
| F01 | FNDNXT and SUBS with no search string; FIND's prompt, typed, ENTER; FNDNXT both ways; ADVANCE and BACKUP ending the prompt; a string not found; DELETE and Ctrl/U at the prompt; RETURN in the string; WORD and DOWN at the prompt; an empty string |
| F02 | SUBS as the manual's example has it: the replacement typed, selected with GOLD 8 LEFT, cut; SUBS three times; SUBS with the cursor off the search string |
| P01 | COMMAND: its prompt; SHOW BUFFER's lines and "Press return to continue"; one line of output; RETURN at the prompt; an error; Ctrl/U; WRITE's summary; an empty command; SET NOKEYPAD, a nokeypad command, EXT SET KEYPAD; CHANGE; QUIT |
| X02 | The directory |

`edt170c.script`:

| Case | What it shows |
| ---- | ------------- |
| S04 | The terminal and the directory |
| K03 | Ctrl/K: its two prompts; Ctrl/P defined as `2C.` and used; GOLD D as the manual's `IDr. ^Z.` with Ctrl/Z pressed in the definition; Ctrl/N with keypad keys and DELETE pressed in the definition, RESET clearing it, then the manual's prompt definition; Ctrl/K then DELETE, GOLD 7, GOLD DELETE, HELP, Ctrl/K, GOLD 5, GOLD `-`, GOLD `x`, and `x`, each cancelled by Ctrl/U; BACKSPACE defined and Ctrl/H used; a definition with no period; one that fails; RETURN in a definition; ENTER as the key; Ctrl/U in the definition; SHOW KEY after several |
| E01 | DEFINE KEY in line mode, then in keypad mode: GOLD P as `2DL.`; key 8 as `+D` (waiting for the next key); Ctrl/V as `(+V D-C I\|^Z).` alone and with GOLD 3; Ctrl/B as `W D+C.` with GOLD 3 (no parentheses); GOLD S as the manual's two-prompt substitute; PF4 as a second GOLD; Ctrl/G as RESET; GOLD 3 as a prompt; Ctrl/N as `ADV BR.` ending FIND's prompt; key 20 redefined through COMMAND, then PF1 pressed |
| H01 | HELP: the diagram; the pages for keypad 7, GOLD, Ctrl/A, `A`, and UP; RETURN, ENTER, and DELETE there; the space bar leaving; GOLD HELP |
| T01 | Ctrl/A under SET NOTAB; SET TAB 4; Ctrl/A at column 5 and column 6; TAB at a line's start, after Ctrl/E, after two Ctrl/D, after GOLD E; SHOW TAB; Ctrl/T on two whole lines, with GOLD minus, with GOLD 2, GOLD T, on part of a line; TAB inside a line |
| Z01 | Ctrl/R, Ctrl/W, GOLD R, GOLD W; Ctrl/B, Ctrl/N, Ctrl/V, Ctrl/F with no definition; GOLD `*`, GOLD Ctrl/B; ENTER alone; a typed `~`; Ctrl/C and the key after it; SET NOAUTOREPEAT and DOWN (the bytes around the move), SET AUTOREPEAT and DOWN |
| Z02 | Ctrl/T with DCL's SET CONTROL=T |
| Z03 | GOLD Z out of keypad mode; SHOW MODE |
| X03 | The directory |

The run of `edt170c.script` stopped at K03's Ctrl/E, so its cases from
there on have no pictures. They are in `edt170d.script`:

| Case | What it shows |
| ---- | ------------- |
| S05 | The terminal and the directory; any journal deleted |
| K04 | K03 from its Ctrl/E on: Ctrl/A (a preset control key) defined through Ctrl/K as `ZZZ.`, a definition that fails, and used; Ctrl/F defined with RETURN in it; ENTER as the key; Ctrl/U in the definition; Ctrl/G defined, Ctrl/U, Ctrl/G used; SHOW KEY after one |
| E01, H01, Z01 to Z03 | As in `edt170c.script` |
| T01 | As in `edt170c.script`, GOLD E (`TI.`) in place of Ctrl/E |
| X04 | The directory |

## What the run changes on the VAX

The run makes `SYS$SYSDEVICE:[EDT170]` and its files, which the next run
empties. It leaves the terminal at VT100, 80 × 24, with Ctrl/Y enabled
and Ctrl/T disabled.

## The oracle

Written in subtask 9, from the captures: the pictures compared case by
case, as `TestEDT169Oracle` compares edt169's.
