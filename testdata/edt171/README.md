# edt171 — EDT's startup files, macros, journal, and HELP

The probe for `docs/planning/PHASE-171 - EDT startup macros journal
help.md`, subtask 1: what VMS's EDT does with its startup files (the
search order, `/COMMAND`, the logical names EDTSYS and EDTINI, SET
COMMAND, SHOW COMMAND, SET VERIFY), with macros (DEFINE MACRO, running
one, CLEAR), with its journal (its name, when it is kept or deleted,
`/RECOVER`), and what line mode's HELP looks like. The sessions are in
line mode, but for a few cases in keypad and nokeypad mode, which take
pictures of the screen (`SCREEN`). The capture holds every byte EDT
sent.

Earlier probes are the oracle for what this one passes through:
`testdata/edt166` and `testdata/edt167` for line mode (edt166's C03,
C04, B05, and B11 saw the journal's name and that QUIT/SAVE, three
Ctrl/Z, and Ctrl/Y keep it; edt167's G02 saw SET COMMAND, SET HELP, and
SHOW HELP at the prompt), `testdata/edt169` and `testdata/edt170` for the
screen modes.

Everything is typed by four terminal scripts (`internal/termscript`).
`govax script --command` runs them against the simh VAX's console as
SYSTEM (Phase 165, Decision 12). The scripts make their files
themselves, with CREATE, in `SYS$SYSDEVICE:[EDT171]` and its
subdirectories `[.SUB]` and `[.LIB]`. The first script empties them
first. Nothing is copied to the VAX, and nothing is written outside
`[EDT171]`.

| File | What it holds |
| ---- | ------------- |
| `edt171.script` | The first part: the startup files and the macros |
| `edt171b.script` | The second part: the journal and `/RECOVER` |
| `edt171c.script` | The third part: HELP, SET HELP, SHOW HELP |
| `edt171d.script` | The fourth part, run second: what the first part's run lost or raised (M09, M10, M11, C15, C16) |

The captures go in `vax/` once the author has run the scripts.

## Running it

From the repository root, with the simh VAX's `.ini`, run them in
this order (the fourth part was written after the first part's run, and
goes second):

```sh
govax script --command "vax <your simh .ini>" \
    --output edt171.out testdata/edt171/edt171.script
govax script --command "vax <your simh .ini>" \
    --output edt171d.out testdata/edt171/edt171d.script
govax script --command "vax <your simh .ini>" \
    --output edt171b.out testdata/edt171/edt171b.script
govax script --command "vax <your simh .ini>" \
    --output edt171c.out testdata/edt171/edt171c.script
```

At each INTERACT, boot VMS (or find it at DCL), log in as SYSTEM, and
press Ctrl/\ at the `$ ` prompt. Then copy each `.out` to
`testdata/edt171/vax/` as `edt171.capture`, `edt171d.capture`,
`edt171b.capture`, and `edt171c.capture`. Git ignores `*.out`. The later scripts use the files
the first made, and each sets the directory itself, so VMS may be booted
again between them.

## Waits and safety keys

- **Waits.** EDT's line-mode prompt is matched by `<CR>*`, and DCL's by
  `<NUL>$ `, as in Phases 166 to 170. Keypad mode has no prompt, so a key
  there is followed by `WAIT QUIET` and a `SCREEN`. HELP may prompt for
  a topic or pause after a page, so each HELP is followed by `WAIT
  QUIET 3`, a `SCREEN`, and a RETURN, which ends a prompt, goes on from
  a pause, or at the `*` prompt shows the next line, harmless there.
- **Sessions lost on purpose.** A session ends abnormally by Ctrl/Y and
  then DCL's EXIT, which runs the image down as a lost line would
  (edt166's B11: the journal is left). The scripts use EXIT rather than
  STOP after Ctrl/Y, since EXIT is harmless if EDT has already ended.
- **Unknown answers.** Where a case may end EDT or leave it in another
  state (a startup file with QUIT, SET MODE CHANGE, or a bare INSERT; a
  recovered journal that ends with QUIT/SAVE or three Ctrl/Z; `/RECOVER`
  with no journal), the script waits for quiet rather than for a prompt,
  then types what is harmless either way: Ctrl/Z (it ends the insert
  state and the screen modes, and at the `*` prompt shows the prompt
  again) and QUIT (at DCL only an unknown command).
- **Loops.** C14 is a startup file that names itself with SET COMMAND,
  and M08 a macro that calls itself. Each comes last in its script, with
  a long wait, Ctrl/C (M08), and Ctrl/Y and EXIT after, so a session
  that never ends costs only the directory listing after it.
- **SYS$LIBRARY.** C06 tries `SYS$LIBRARY:EDTSYS.EDT` by defining
  SYS$LIBRARY in the process as `SYS$SYSDEVICE:[EDT171.LIB]` for one
  EDIT at a time and deassigning it after. S01 lists the real
  `SYS$LIBRARY:EDTSYS.EDT` and `SYS$LOGIN:EDTINI.EDT`, which should not
  exist. If EDT doesn't take the process's SYS$LIBRARY, C06's sessions
  show it (no WRAP of 66 or 67), and the system file is a question for
  a later run.
- **Failed waits.** A failed WAIT is recorded in the capture and doesn't
  end the run.

## The first part's run (2026-12-12)

`vax/edt171.capture` has eleven failed waits, none of which lost a case
but M06 and M07:

- **C03** (lines 306, 308): a missing `/COMMAND` file ends EDT ("Command
  file does not exist", `%EDT-F-EDITORABO`), so the waits for `*` after
  it failed. A finding, not a fault.
- **M06 and M07** (852, 854): `INCLUDE MNH.MAC =MNH` makes MNH the
  current buffer, so MNH ran in its own buffer and edited itself; and
  after EXT's "Press return to continue" the `E` of `EX` was taken as
  the key to go on, leaving nokeypad mode. edt171d's M09 and M10 run
  them again with FIND =MAIN first and a RETURN after EXT.
- **C14** (860 to 865): a startup file naming itself loops with no
  limit, `SELF` shown about 58,000 times in 90 seconds (most of the
  capture's 61,000 lines), until Ctrl/Y and EXIT. A finding.
- **M08** (887): the macro that calls itself ended EDT at once, with no
  message, leaving a journal. edt171d's M11 runs it again for
  `$STATUS`.

## The fourth part's run (2026-12-12)

`vax/edt171d.capture` has one failed wait (line 122): after Ctrl/Z in
keypad mode VMS sends `<LF>*`, with no CR, as edt170's runs found, and
the next command went in anyway. Nothing was lost.

## The second part's run (2026-12-12)

`vax/edt171b.capture` has three failed waits (lines 89, 91, 93), all
J01's: the DIRECTORY and `@ATTR` typed at DCL after Ctrl/Y run an image,
which runs EDT down (edt166's C04), so J01's CONTINUE found no EDT and
the commands after it went to DCL. The same holds for the CONTINUE in
R01 and J03, where nothing was waiting on it. Only J01's question (the
journal's size as a session goes on) was lost.

## The files

`edt171.script`'s S02 makes them all but EDTINI.EDT, which C02 copies
from A.EDT and edt171b's R07 makes again. Each startup file sets SET
WRAP to its own number, so SHOW WRAP says which ran.

| File | What it holds |
| ---- | ------------- |
| `LETTER.TXT` | Four lines of a letter: `Dear Mr. Cortland,` ... `It should reach you by Friday.` |
| `A.EDT` | SET WRAP 60, SET TAB 5, `DEFINE KEY GOLD P AS "PAR."`, SHOW COMMAND |
| `B.EDT` | SET WRAP 61, SHOW COMMAND |
| `[.SUB]C.EDT` | SET WRAP 62, SHOW COMMAND |
| `VER.EDT` | SET VERIFY, a comment, a blank line, `set wrap 65` in lower case, SHOW WRAP, SHOW BUFFER, TYPE 1, SET NOVERIFY, SET TAB 4, SHOW TAB, SET VERIFY, SHOW COMMAND |
| `CHAIN.EDT` | SET VERIFY, SHOW COMMAND, SET COMMAND NOSUCH (missing), SET COMMAND CHAIN2, SHOW COMMAND, SET WRAP 50, SHOW WRAP, SHOW VERIFY: what follows a SET COMMAND |
| `CHAIN2.EDT` | SHOW COMMAND, SET TAB 3, SHOW VERIFY, SET NOVERIFY |
| `ERR.EDT` | SET WRAP 40, an unknown command, SET WRAP 999, TYPE 99, SET COMMAND with no file, SET TAB 6, SHOW TAB, SHOW WRAP: whether an error stops the file |
| `INS.EDT` | a one-line INSERT, a one-line REPLACE, SET WRAP 44, a bare INSERT and a line after it, SHOW WRAP |
| `MODE.EDT` | SET WRAP 70, SET MODE CHANGE, SET TAB 7 |
| `CHG.EDT` | SET WRAP 71, CHANGE, SET TAB 7 |
| `QUIT.EDT` | SET WRAP 72, QUIT, SET TAB 8 |
| `MEMO.EDT` | the manual's MEMO macro (DEFINE MACRO's Example 3), comments and all |
| `MNH.MAC` | the manual's MNH macro's one line, for INCLUDE |
| `[.LIB]EDTSYS.EDT` | SET WRAP 66, SHOW COMMAND |
| `[.LIB]EDTSYS2.EDT` | SET WRAP 67, SHOW COMMAND, SET COMMAND EDTINI.EDT, SHOW WRAP; C06 renames it EDTSYS.EDT |
| `SELF.EDT` | SHOW COMMAND, SET COMMAND SELF |
| `ATTR.COM` | edt167's: a file's ORG, RFM, RAT, MRS, LRL, FSZ, EOF (edt171b's S03) |
| `BLANK.EDT` | edt171d's: SET WRAP 73, two blank lines, SHOW WRAP |
| `BLANK2.EDT` | edt171d's: SET VERIFY, SET WRAP 74, a blank line, TYPE ., a blank line |
| `HELPPROC.COM` | EDIT/EDT with HELP from a procedure (edt171c's H08) |

## The cases

`edt171.script`:

| Case | What it does |
| ---- | ------------ |
| S01 | The terminal at 24 × 80, the directories emptied; EDTSYS, EDTINI, SYS$LIBRARY, SYS$HELP; the system's EDTSYS.EDT, EDTINI.EDT, and EDTHELP.HLB |
| S02 | The files |
| C01 | No startup file: SHOW COMMAND, WRAP, TAB |
| C02 | EDTINI.EDT in the default directory (A.EDT's copy); then `/NOCOMMAND` |
| C03 | `/COMMAND=B`, `=B.EDT`, `=[.SUB]C`, a full name with a version, `=NOSUCH` (and `$STATUS`), `/COMMAND` alone, `/COMMAND=B/NOCOMMAND` |
| C04 | The logical name EDTINI as `B`, as a full name, as a missing file (with EDTINI.EDT present) |
| C05 | The logical name EDTSYS as `B`, as a full name, as a missing file; EDTSYS and EDTINI both; `/COMMAND` with EDTSYS defined |
| C06 | `SYS$LIBRARY:EDTSYS.EDT` alone, then one that ends with SET COMMAND EDTINI.EDT; with EDTINI defined too |
| C07 | SET VERIFY (VER.EDT) on LETTER.TXT and on a new file |
| C08 | SET COMMAND: a missing file, a second file, back to the first; SET COMMAND and SHOW COMMAND at the prompt afterwards |
| C09 | Errors in a startup file, and `$STATUS` |
| C10 | INSERT and REPLACE in a startup file; a bare INSERT; on LETTER.TXT and on a new file |
| C11 | SET MODE CHANGE and CHANGE in a startup file (pictures of the screen) |
| C12 | QUIT in a startup file, `$STATUS`, and the journal |
| C13 | The manual's MEMO macro in a startup file, run |
| M01 | The manual's SINCY: the buffer by a multi-line INSERT, DEFINE MACRO, run; lower case, abbreviations, a word after it, and `;` after it |
| M02 | DEFINE MACRO before its buffer has text (the manual's FORM); an empty macro run; DEFINE MACRO again |
| M03 | A macro named TYPE: TYPE, TYPE 1, T 1, TY; CLEAR TYPE |
| M04 | A macro with an error midway; CLEAR of a macro's buffer, then the macro; DEFINE MACRO's names: MAIN, PASTE, `9X`, a long name, a word after, `=NEW2`, `DEFINE MAC` |
| M05 | A macro that goes to MAIN and calls another; a macro's buffer edited after DEFINE MACRO; a macro with a bare INSERT |
| M06 | INCLUDE MNH.MAC into a buffer and DEFINE MACRO (the manual's MNH); SET VERIFY while a macro runs |
| M07 | A macro from keypad mode's COMMAND (GOLD KP7) and from nokeypad mode's EXT |
| C14 | A startup file that names itself in SET COMMAND |
| M08 | A macro that calls itself |
| X01 | The directory and the logical names left |

`edt171d.script`:

| Case | What it does |
| ---- | ------------ |
| S05 | The terminal and the directory; the journals the first part left, then deleted; BLANK.EDT and BLANK2.EDT |
| M09 | M06 again from MAIN: INCLUDE MNH.MAC =MNH, DEFINE MACRO, FIND =MAIN, run, SET VERIFY, run |
| M10 | M07 again from MAIN: the macro from COMMAND, with SET VERIFY too; from EXT, with RETURN after |
| C15 | `%X00038090`'s message; a startup file's QUIT, `$STATUS` and the journal |
| C16 | Blank lines in a startup file, with and without SET VERIFY |
| M11 | M08 again: the macro that calls itself, then `$STATUS`, its message, and the journal |

`edt171b.script`:

| Case | What it does |
| ---- | ------------ |
| S03 | The terminal, the directory, old journals deleted; `[.SUB]OTHER.TXT`, `NOTYPE.`, ATTR.COM |
| C17 | `$STATUS` and the journal after a missing `/COMMAND` file and after a startup file's QUIT (added after edt171d's run: the first part's `%X00038090` was DCL's IVVERB, from the QUIT the script typed at DCL) |
| J01 | The journal while a session runs: DIRECTORY/SIZE and its attributes at the start and after a few commands; QUIT deletes it |
| J02 | EXIT deletes it; EXIT/SAVE, QUIT/SAVE, and three Ctrl/Z keep it, each a new version; a session with old versions there, ended by QUIT |
| J03 | The journal of a file in another directory, of a file with no type; `/JOURNAL=SAVE`, `=SAVE.XYZ`, `=[.SUB]`, `/JOURNAL` alone, `=.XJ` |
| J04 | `/NOJOURNAL`, `/READ_ONLY`, `/NOOUTPUT`; a session while a journal is already there, lost, and one ended by QUIT |
| J05 | A line-mode session (TYPE, INSERT, SUBSTITUTE, DELETE, a multi-line INSERT, SET, DEFINE KEY, RETURN, FIND, INSERT, FIND) lost; the journal's attributes and DUMP/RECORD |
| R01 | `/RECOVER` of J05's journal: what it shows as it replays, the settings it ends with, commands after it, the journal's size, EXIT and the file written |
| R02 | `/RECOVER` of a recovered session lost again |
| R03 | `/RECOVER` with no journal; with `/NOJOURNAL` and `/READ_ONLY`; `$STATUS` |
| R04 | `/RECOVER` without and with `/JOURNAL=MINE.XJ` for a journal under that name; another file's journal |
| R05 | `/RECOVER` of a journal QUIT/SAVE kept and of one three Ctrl/Z kept, with DUMP/RECORD of each |
| R06 | A keypad session (moves, typed text, KP1, DEL W, KP0, COMMAND's SET WRAP) lost and recovered: the screen after the replay, typing on, Ctrl/Z, EXIT |
| R07 | An EDTINI.EDT with SET WRAP and a one-line INSERT during a session, its recovery, and its recovery with `/NOCOMMAND` |
| R08 | `/RECOVER` after the input was replaced by a shorter file |
| X02 | The directory left |

`edt171c.script`:

| Case | What it does |
| ---- | ------------ |
| S04 | The terminal, the directory; LIBRARY/LIST of EDTHELP.HLB (its topics' names) |
| H01 | HELP alone |
| H02 | The manual's examples: JOURNAL, CHANGE HARDCOPY, DEFINE KEY VT100, RESEQUENCE /SEQUENCE, CHANGE SUBCOMMANDS, CHANGE SUBCOMMANDS TADJ, EXIT /SAVE |
| H03 | Topics with subtopics: CHANGE, DEFINE, SET, SHOW, KEYPAD |
| H04 | Abbreviations, lower case, `HELP S`, wildcards, topics and subtopics it lacks, `HELP/JOURNAL`, `HELP JOURNAL;TYPE 1` |
| H05 | SHOW HELP; SET HELP to DCL's HELPLIB and HELP there; SET HELP alone, to a missing file, EDTHELP, a full name with `;` |
| H06 | HELP from keypad mode's COMMAND (a topic, and HELP alone) and from nokeypad mode's EXT |
| H07 | The keypad's HELP key (PF2, then KP4, then the space bar) with DCL's HELPLIB as SET HELP's library |
| H08 | HELP from EDT in a command procedure |

## The oracle

`TestEDT171Oracle` in `internal/multitest` replays the four scripts in
the order they ran, each key typed when the terminal reads, and holds
each case to its capture, as Phases 166 to 170 do:

- The cases at DCL and line mode are held by their text. DUMP, SET
  TERMINAL, DIRECTORY/SIZE, and S01's listings of the system's own
  files aren't EDT's, so they are skipped.
- The cases on the screen (C11, M07, M10, R06, H06, H07) are held by
  their pictures.
- HELP's text in `edt171c.capture` is VMS's, and EDTHELP.HLB's text is
  govax's own (Phase 166's Decision 11). So the oracle compares only
  HELP's layout: where the names, the lists, the empty lines, and the
  prompts fall, with each run of text as a single mark.
- C14's run of SELF lines is cut to three.
- The console's EXIT at DCL's command level 0 is made to do nothing,
  as VMS's does, since the scripts type it after Ctrl/Y.

The cases that differ for a reason are listed in the test, with the
reason.
