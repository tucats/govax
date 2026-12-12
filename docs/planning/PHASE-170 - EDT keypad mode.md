# Phase 170 — EDT: keypad mode

**Status:** done 2026-12-12 (subtasks 1 to 11, and the author's
hands-on check at Terminal.app).

This phase is part of the EDT program (Phases 166 to 172). The program's
plan, survey, and decisions are in
[Phase 166](PHASE-166%20-%20EDT%20plan%20and%20core.md); this doc
refines that plan's entry for Phase 170. Where the two differ, this doc
wins, and its progress log says why. The program's "Rules for every
commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it, the manual, and a
probe, and rewrites the subtasks before any other work starts.

## Goal

CHANGE (with SET KEYPAD, the default) is EDT's keypad mode on a VT100:
the keypad of figure 1-1, the arrows, BACKSPACE, DELETE, LINEFEED, TAB,
RETURN, and the control keys of section 1.2, each with its preset
nokeypad definition (SHOW KEY shows them), GOLD for the alternate
functions and repeat counts, typed text inserted at the cursor (with
SET WRAP), and keys defined by DEFINE KEY and Ctrl/K. The VT52 keypad
and the LK201's extra keys are out of scope (the author).

## What keypad mode has (the manual, Part II)

- **The functions**: ADVANCE, APPEND, BACKSPACE, BACKUP, BOTTOM, CHAR,
  CHNGCASE (its chart), COMMAND, CUT, DEL C, DEL EOL, DELETE, DEL L,
  DEL W, DOWN, ENTER, EOL, FILL, FIND, FNDNXT, GOLD, HELP, LEFT, LINE,
  LINEFEED, OPEN LINE, PAGE, PASTE, REPLACE, RESET, RETURN, RIGHT,
  SECT, SELECT, SPECINS, SUBS, TAB, TOP, UND C, UND L, UND W, UP, WORD;
  Ctrl/A, C, D, E, F, K, L, M, R, T, U, W, X, Z and their GOLD forms.
- **GOLD**: alternate functions; GOLD digits as a repeat count (to
  32,767), GOLD minus for one reversed command; GOLD and a keyboard
  character as a definable key; SET NOREPEAT.
- **Definitions**: keypad keys by EDT's numbers (figure 1-4), CONTROL,
  GOLD CONTROL, GOLD character, [GOLD] DELETE; linked keys (BACKSPACE
  and Ctrl/H, TAB and Ctrl/I, LINEFEED and Ctrl/J, RETURN and Ctrl/M);
  keys that can't be defined; a definition without a final period
  waiting for the next key; Ctrl/U and RESET while defining.
- **Prompts**: "Search for:", "Command:", "Press the key you wish to
  define", "Now enter the definition terminated by ENTER", SPECINS's
  number at the foot; ADVANCE and BACKUP ending a FIND prompt.
- **HELP** (PF2): the keypad diagram and the control keys' list, then a
  key's help for each key pressed, the space bar to leave.

## Subtasks (as now seen)

Rewritten 2026-12-12 from the probe's run (Decisions 1 to 11).

1. **The survey and its probe** (`testdata/edt170`, keypad mode at
   24 × 80 on the simh VAX): each function's screen and cursor, the
   CHNGCASE chart's rows, GOLD counts and GOLD minus, SUBS's steps,
   Ctrl/K's dialogue, SHOW KEY's texts for the presets, SPECINS, the
   prompts, and the HELP screens' layout (not their text, Decision 11ddd).
   Rewrite subtasks 2 to 10. (done 2026-12-12)
2. **The key table** (Decision 2): K01's presets whole, the linked
   keys, GOLD letters in capitals, CONTROL C and Y kept, GOLD `!`, the
   NUL quote (the engine and SHOW KEY), SECT's scaling, `^M` as a line
   break; the VT100's keys decoded to EDT's. `TestEDT170Oracle` over
   the four scripts (moved here from subtask 3), holding K01 and K02 by
   their text, the keypad cases listed as pending. (done 2026-12-12)
3. **The keypad loop** (Decisions 1, 5, 7): CHANGE
   under SET KEYPAD at a VT100; a key read, decoded, and its definition
   run; typed text with SET WRAP; messages; auto-repeat's bytes; REF;
   Ctrl/C; leaving by Ctrl/Z, GOLD Z, and QUIT; SET NOKEYPAD and SET
   KEYPAD switching modes. (done 2026-12-12)
4. **GOLD, counts, and waiting definitions** (Decisions 3, 4): GOLD
   forms, the count on row 24 and its editing, minus, GOLD GOLD, SET
   NOREPEAT, counts on typed text, definitions without a period,
   RESET. (done 2026-12-12)
5. **Prompts and COMMAND** (Decisions 6, 7): `?'text'`, FIND's prompt
   and the keys that end it, GOLD S's two prompts, COMMAND's output. (done 2026-12-12)
6. **The select range** (Decision 8): SR's fallback to the search
   string, the messages, REPLACE and the DELETE buffer, SHOW BUFFER's
   counts. (done 2026-12-12)
7. **Ctrl/K** (Decision 10). (done 2026-12-12)
8. **The keypad HELP** (Decision 9): the diagram, the pages, and the
   keys between them. (done 2026-12-12)
9. **termscript's EDT key names**: GOLD and the functions by name
   (`KEY FNDNXT`, `KEY GOLD FIND`), so scripts read as the manual's
   examples do. (done 2026-12-12)
10. **The oracle held**: every picture VMS's, or listed with its
    reason. (done 2026-12-12)
11. **Documents and a hands-on check**: USERS-GUIDE.md's keypad section
    with the Mac's keyboard recipe (Phase 165's follow-up), doc.go,
    CLAUDE.md, and a checklist for the author at Terminal.app and
    iTerm2. (done 2026-12-12; the author's check at Terminal.app the
    same day)

## The survey (subtask 1, 2026-12-12)

### The manual

The *OpenVMS EDT Reference Manual*'s Part I sections 1.2 (keypad mode)
and 1.7 (defining keys) were read, and all of Part II, each keypad
function's page. So were Part III's DEFINE KEY, SHOW KEY, SET KEYPAD,
SET PROMPT, SET REPEAT, and SET WRAP, and Part IV's ADV, BACK, and DEFK.
The text was taken from `OVMS_EDT_REF.pdf` with `pdftotext`; the scratch
copy isn't kept. Below is what the manual says, and where it leaves gaps
or contradicts itself.

- **The keypad** (figures 1-1 and 1-4). Each key has a primary function
  and, after GOLD, an alternate one. EDT numbers the keys for DEFINE
  KEY and SHOW KEY:

  | Key | Number | Primary | With GOLD |
  | --- | ------ | ------- | --------- |
  | PF1 | 20 | GOLD | |
  | PF2 | 10 | HELP | |
  | PF3 | 11 | FNDNXT | FIND |
  | PF4 | 17 | DEL L | UND L |
  | 7 | 7 | PAGE | COMMAND |
  | 8 | 8 | SECT | FILL |
  | 9 | 9 | APPEND | REPLACE |
  | minus | 18 | DEL W | UND W |
  | 4 | 4 | ADVANCE | BOTTOM |
  | 5 | 5 | BACKUP | TOP |
  | 6 | 6 | CUT | PASTE |
  | comma | 19 | DEL C | UND C |
  | 1 | 1 | WORD | CHNGCASE |
  | 2 | 2 | EOL | DEL EOL |
  | 3 | 3 | CHAR | SPECINS |
  | 0 | 0 | LINE | OPEN LINE |
  | period | 16 | SELECT | RESET |
  | ENTER | 21 | ENTER | SUBS |
  | UP, DOWN, RIGHT, LEFT | 12, 13, 14, 15 | the arrows | |

  The keyboard's BACKSPACE, DELETE, LINEFEED, and TAB have keypad
  functions too. So do the control keys A, D, E, R, T, U, W, and Z
  (each with a GOLD form), and C, K, L, M (F is the VT52's FILL).
- **The definitions the manual gives**, in nokeypad commands: PAGE
  `PAGETOP.`, SECT `16L.`, FIND `^@?'Search for: '^@.`, SELECT `SEL.`,
  RESET `RESET`, GOLD `GOLD`, ENTER `.`, SUBS `CUTSR=DELETE PASTEKS""`,
  FILL `FILLSR`, DEL EOL `D+EL`, DELETE `D-C.` (SHOW KEY's example has
  `D-C`), LINEFEED `DBW.`, BACKSPACE `BL.`, OPEN LINE `^M-C`, RETURN
  `^M`, DOWN `+V.`, UP `-V.`, RIGHT `+C.`, LEFT `-C`, Ctrl/A `TC.`,
  Ctrl/L `^L.`, Ctrl/M `^M.`, Ctrl/U `DBL.`, and Prev Screen
  `(-16L).`. Phase 167's probe (G01) gave `7`, `GOLD 7` (`EXT
  ?'Command: '.`), `16`, `GOLD 16`, `21`, CONTROL A, DELETE, and
  FUNCTION 24. The periods the manual leaves off some of these
  (LEFT, OPEN LINE, RETURN, SUBS, FILL) may be misprints. K01 reads
  every preset from SHOW KEY.
- **The functions** (Part II), with what each page adds to the
  nokeypad command it stands for:
  - ADVANCE and BACKUP set the direction. RESET sets ADVANCE too,
    cancels the select range, and sets "the default DMOV state".
  - CHAR, WORD, EOL, LINE, PAGE, and SECT move in the direction. EOL
    already at a line's end goes to the next or previous one's. LINE
    backward goes to the line's start, or the previous one's. SECT is
    16 lines, the cursor to the line's start (Phase 169's Decision 12
    scales it).
  - BACKSPACE goes to the line's start, or the previous line's start
    if already there. BOTTOM and TOP go to the buffer's ends.
  - The arrows ignore the direction. UP and DOWN keep a vertical
    column across short lines, which any other key cancels.
  - DEL C, DELETE, DEL W, LINEFEED, DEL L, DEL EOL, and Ctrl/U delete
    into the character, word, and line buffers. UND C, UND W, and UND L
    put the cursor on the inserted text after DEL C, DEL W, DEL L, and
    DEL EOL, and after it after DELETE, LINEFEED, and Ctrl/U. A line
    terminator in a delete buffer is a CR, made a terminator again
    when undeleted.
  - DEL EOL on a terminator deletes it and the next line's text. Ctrl/U
    at a line's start deletes the line above. Ctrl/X always does what
    Ctrl/U does, whatever its definition.
  - RETURN inserts a terminator, the cursor staying on its character.
    OPEN LINE inserts one and puts the cursor on it. Ctrl/M is
    RETURN's linked key, but its page says it inserts a CR character
    (`<CR>`), not a terminator. The probe settles which.
  - TAB moves the text right to the next 8-column stop, or with SET
    TAB at column 1 to the indentation level. Ctrl/A sets the level
    from the cursor's column (an error unless a multiple of SET TAB),
    Ctrl/D and Ctrl/E lower and raise it, and Ctrl/T (GOLD T, or with
    GOLD minus to the left) indents a select range of whole lines. The
    tab keys work only under SET TAB.
  - Ctrl/L inserts a form feed. Ctrl/R, Ctrl/W, GOLD R, and GOLD W
    refresh. Ctrl/Z and GOLD Z go to line mode.
  - SELECT starts a select range, shown in reverse video. CUT, APPEND,
    PASTE, REPLACE (the old text to a DELETE buffer, which SHOW BUFFER
    lists), and FILL use it.
  - CHNGCASE's chart: a select range's letters; the search string's
    letters when the cursor is on it (SET SEARCH BEGIN) or just after
    it (END), the cursor moving to its other end; otherwise one letter,
    forward on the cursor's (the cursor moving right), backward the one
    before it (the cursor staying on it); with a count of 2 or more,
    that many letters, the cursor after them forward, on the first
    backward.
  - SUBS replaces the search string at the cursor with the PASTE
    buffer and finds the next. Off the string it is "No select range
    active", and with none further "String was not found".
  - SPECINS: GOLD, the character's decimal code on the main keyboard
    (shown at the foot of the screen, DELETE editing it), then GOLD and
    SPECINS. The most is 255, and SET NOREPEAT disables it.
- **GOLD** is like a shift key. GOLD and main-keyboard digits are a
  repeat count (to 32,767) for the next key. GOLD minus reverses the
  direction for one function, with or without a count (GOLD `-` 2 GOLD
  CHNGCASE). GOLD and a typed character repeats it (GOLD 6 0 `.` is 60
  dots). SET NOREPEAT turns counts off. GOLD and any keyboard character
  but the digits and minus can be defined.
- **Definitions** (1.7, DEFINE KEY, SHOW KEY, Ctrl/K).
  - Five kinds of key can be defined: keypad keys, CONTROL and GOLD
    CONTROL characters, GOLD characters, DELETE and GOLD DELETE, and the
    LK201's FUNCTION keys.
  - CONTROL C, O, P, Q, S, X, Y, and `[` can't be defined, nor GOLD
    digits or GOLD minus. The quote characters `!`, `%`, `'`, `"` are
    quoted in DEFINE KEY.
  - BACKSPACE, TAB, LINEFEED, and RETURN are CONTROL H, I, J, and M,
    and are defined as them.
  - A definition is nokeypad commands. A final period runs it at once
    (the period is ENTER's definition). Without one it waits for
    RETURN, ENTER, or another key whose definition ends with a period
    (key 8 as `+D` then WORD deletes a word).
  - GOLD and RESET are whole definitions, never part of a longer one.
    A key defined as GOLD can't be redefined by Ctrl/K.
  - A count repeats only a definition's first command, unless the
    commands are in parentheses. EXT can't be repeated.
  - `?'text'` in a definition prompts and reads the answer (`?'Command:
    '`, the manual's two-prompt S).
  - "If a keypad key whose definition starts with ADV [or BACK] is used
    to process a prompt", the rest of its definition runs too.
- **Ctrl/K** prompts "Press the key you wish to define", reads a key or
  a GOLD sequence, then prompts "Now enter the definition terminated by
  ENTER". The manual also prints it "... and press ENTER" and "Enter
  the definition terminated by ENTER", with and without a period: the
  probe settles the text. Keypad keys pressed while the definition is
  typed put their definitions in it. RESET clears the line, Ctrl/U
  cancels the dialogue, and DELETE and Ctrl/U can't be typed into it.
- **The prompts.** FIND's "Search for:" and COMMAND's "Command:" are at
  the screen's foot.
  - ENTER ends either. ADVANCE and BACKUP end FIND's, setting the
    direction. DELETE edits, and Ctrl/U cancels, the search string
    staying as it was. RETURN puts a terminator (`^M`) in a search
    string.
  - COMMAND runs a line-mode command, and `;` separates several. Its
    output of several lines ends "Press return to continue" (SHOW
    BUFFER). WRITE's example shows its summary under the `Command:`
    line.
- **HELP** (PF2) shows the keypad's diagram and the control keys' list.
  A key pressed shows its help, both of its functions for a keypad key,
  and a character shows its GOLD form's. The space bar leaves, the
  screen redrawn as it was. Phase 168's Y06 and Z06 saw it in hardcopy
  change mode.
- **Ctrl/C** stops a long operation ("Aborted by CTRL/C") or is "CTRL/C
  ignored", and can't be redefined. Ctrl/T is EDT's only when DCL's SET
  NOCONTROL=T is in effect, and GOLD T always.
- **SET WRAP** in keypad mode breaks a line at a word boundary as text
  is typed past the wrap column. A line with no blanks isn't broken, nor
  is text inserted inside a line without blanks. The wrapped part is a
  line of its own. (Nokeypad's insert state breaks once at its end,
  Phase 169's Decision 7.)
- **SET KEYPAD** (the default) makes CHANGE keypad mode. COMMAND's SET
  NOKEYPAD goes to nokeypad mode directly, and nokeypad's EXT SET
  KEYPAD back. SET PROMPT KEYPAD's default is empty.
- **What the manual doesn't say.**
  - Where the prompts and the count go on the screen, and how they are
    drawn.
  - What an undefined key does, or GOLD and a key with no GOLD
    definition.
  - Whether a count is shown for every key or only SPECINS's.
  - How a definition waiting for the next key shows.
  - What a count over 32,767 or a SPECINS code over 255 gives.
  - What keys other than ENTER, ADVANCE, and BACKUP do at a prompt.
  - What GOLD GOLD is.
  - Ctrl/C's effect in keypad mode.
  - What one line of COMMAND's output looks like.
  - The HELP screens' layout at 80 columns.

### The code (Phases 166 to 169)

- **CHANGE** (`change.go`) at a VT100 under SET KEYPAD is still
  "Unrecognized command". The screen is ready for keypad mode:
  `screen.enter(true)` writes `ESC =` (the application keypad) for
  `ESC >`, as edt169's K01 showed.
- **The screen loop** (`screenmode.go`) is nokeypad's. It reads keys
  (`screenKey`, `keyLength` assembling `ESC [` and `ESC O` sequences),
  echoes the command line, and has the arrows (`arrowCommands`), the
  insert state, `showOutput`'s "Press return to continue", Ctrl/C,
  Ctrl/Y, and the ways out. Any other escape sequence (a keypad key's)
  is ignored there. Keypad mode is a second loop over the same screen:
  a key read, looked up, and its definition run by the nokeypad engine,
  with typed text inserted as the insert state does.
- **The engine** (`nokeypad.go`, `nkrun.go`, `verbs.go`, `select.go`,
  `tabs.go`) has every verb a preset uses: the moves and entities, D
  and UND, CUT, APPEND, PASTE, R, SEL, DESEL, TGSEL, KS, SN, S, the case
  verbs and DMOV, DUPC, DLWC, TC, TD, TI, TADJ, FILL, ASC, `^c`, EXT, EX,
  REF, TOP, SHL, SHR, BELL, HELP, DEFK. A key's definition is a
  nokeypad command line, so a definition with a period runs as a line
  does now.
  - GOLD, RESET, and `?'text'` are refused at `C*`, as VMS refuses
    them (Phase 168's P02). In a definition they are to be read:
    `?'text'` as a prompt whose answer is put in the line, and GOLD and
    RESET as whole definitions.
  - Strings are quoted only by `'` and `"`. If FIND's preset `^@...^@`
    is a NUL used as a quote (K01 shows), the reader needs it too.
  - DEFK says "Press the key you wish to define" and then "That key is
    not definable" for every key, and HELP shows line mode's HELP
    message for each key.
  - Nothing keeps a definition waiting for the next key, a count, or
    GOLD.
- **Keys** (`keys.go`): DEFINE KEY and SHOW KEY keep definitions by
  name (`7`, `GOLD 7`, `CONTROL A`, `GOLD X`, `DELETE`, `FUNCTION 24`),
  with nine presets (`defaultKeys`). CONTROL C and CONTROL Y are taken
  and dropped, as Phase 167's probe saw. A hardcopy terminal has no
  presets (Phase 168's Decision 8). Nothing maps a VT100 key to its
  number, and the linked keys aren't linked.
- **Settings** (`settings.go`): `Keypad` (default on), `Repeat`,
  `AutoRepeat`, `Wrap`, and the KEYPAD prompt (empty) are kept and
  shown. Nothing reads `Repeat` or `AutoRepeat` yet. K01 of edt169
  showed DOWN sent between `ESC [?8l` and `ESC [?8h`, auto-repeat off
  around the move.
- **SECT's scaling** (Phase 169's Decision 12, `nL.` with n = 16 ×
  window lines / 22) is for this phase's key table.
- **termscript and vtscreen** name the VT100's keypad keys (`PF1` to
  `PF4`, `KP0` to `KP9`, `KPMINUS`, `KPCOMMA`, `KPPERIOD`, `ENTER`), sent
  by the keypad's mode, so the probe can type them. EDT's own names
  (GOLD, FNDNXT) are subtask 8's.

### The probe

The probe is `testdata/edt170`. Its README lists the cases and the
files. Three scripts run one after the other, and the first makes every
file. `edt170.script` has S01, S02, K01, K02, M01 to M03, D01, I01,
I02, and X01 (1169 statements, 182 screens). `edt170b.script` has S03,
R01, R02, C01, G01, F01, F02, P01, and X02 (622 statements, 173
screens). `edt170c.script` has S04, K03, E01, H01, T01, Z01 to Z03, and
X03 (703 statements, 197 screens). All three parse. MKFILES.COM is
edt169's, which made NUM.TXT and PAGES.TXT as intended. Keypad mode has
no prompt, so each key is followed by WAIT QUIET 1 and a SCREEN. The
run is to settle these questions, for subtasks 2 to 10:

1. **The presets** (K01): every key's definition as SHOW KEY gives it,
   for the key table (subtask 2). That includes which have periods,
   FIND's `^@`, the arrows', RETURN's, and the GOLD forms of the
   control keys.
2. **DEFINE KEY's rules** (K02): the keys refused and how, RESET and
   GOLD as definitions and inside longer ones, the linked keys, a GOLD
   letter's case, quoting, and key 20 (GOLD itself).
3. **Each function's screen and cursor** (M01 to M03, D01, I01, R01,
   R02, T01, Z01): the moves in both directions and at the ends, the
   vertical column, the deletes and where UND puts the cursor, RETURN,
   OPEN LINE, Ctrl/M, TAB, the select range's keys, FILL, the tab keys,
   and the messages each gives.
4. **CHNGCASE's chart** (C01), row by row.
5. **GOLD** (G01): the count at the foot, DELETE and Ctrl/U in it, a
   count with each kind of key and with typed text, GOLD minus, GOLD
   GOLD, a count over 32,767, a count before COMMAND, GOLD and an
   undefined character, SET NOREPEAT.
6. **SPECINS** (I01, G01): the number shown, codes 13, 252, and 300.
7. **Typed text and SET WRAP** (I01, I02): insertion at the cursor,
   past column 80, and SET WRAP's breaks as text is typed.
8. **The prompts** (F01, F02, P01): where "Search for:" and "Command:"
   go, their editing, what ends them (ENTER, ADVANCE, BACKUP, RETURN,
   another key, an arrow), Ctrl/U, an empty answer, SUBS's steps, and
   COMMAND's output of one line, of several, and of an error. Also SET
   NOKEYPAD and QUIT from COMMAND.
9. **Ctrl/K** (K03): its prompts' texts and rows, keypad keys and
   RESET in the definition, cancelling, the keys it refuses, a linked
   key, RETURN in a definition, a definition with no period.
10. **Definitions in use** (E01): a pending definition, counts with
    and without parentheses, `?'text'` prompts, a second GOLD, RESET, a
    key with ADV ending FIND's prompt, GOLD itself redefined.
11. **HELP** (H01): the diagram's and the pages' layout, the keys that
    move between them, leaving, and the screen afterwards.
12. **The rest** (Z01 to Z03): Ctrl/R, Ctrl/W, GOLD R and W, undefined
    control keys, GOLD `*`, ENTER alone, Ctrl/C, auto-repeat's bytes,
    Ctrl/T under SET CONTROL=T, and GOLD Z.

The phase waits for the run before rewriting subtasks 2 to 10.

## The probe's run (2026-12-12)

### The first part: `edt170.capture`

The author ran `edt170.script` on the simh VAX (VMS 7.1, EDT V3.12-03).
The capture is `testdata/edt170/vax/edt170.capture`. Its three failed
waits (lines 1017, 1140, 1196) lost nothing: each was the `<CR>*`
after Ctrl/Z, which came as `LF *` with no CR, and the QUIT typed after
the timeout worked (see "Leaving" below). Rows and columns are counted
from 1, as the pictures count them.

- **The presets** (K01). SHOW KEY gives, for the keypad:

  | Key | Definition | With GOLD |
  | --- | ---------- | --------- |
  | 0 LINE | `L.` | `(^M-C).` |
  | 1 WORD | `W.` | `CHGCSR.` |
  | 2 EOL | `EL.` | `D+EL.` |
  | 3 CHAR | `C.` | `ASC.` |
  | 4 ADVANCE | `ADV.` | `ER.` |
  | 5 BACKUP | `BACK.` | `BR.` |
  | 6 CUT | `CUTSR.` | `PASTE.` |
  | 7 PAGE | `PAGETOP.` | `EXT ?'Command: '.` |
  | 8 SECT | `(16L).` | `FILLSR.` |
  | 9 APPEND | `APPENDSR.` | `CUTSR=DELETE PASTE.` |
  | 10 HELP | `HELP.` | `HELP.` |
  | 11 FNDNXT | `"".` | `^@?'Search for: '^@.` |
  | 12 UP | `-V.` | No definition |
  | 13 DOWN | `+V.` | No definition |
  | 14 RIGHT | `+C.` | No definition |
  | 15 LEFT | `-C.` | No definition |
  | 16 SELECT | `SEL.` | `RESET` |
  | 17 DEL L | `D+NL.` | `UNDL.` |
  | 18 DEL W | `DEW.` | `UNDW.` |
  | 19 DEL C | `D+C.` | `UNDC.` |
  | 20 GOLD | `GOLD` | `GOLD` |
  | 21 ENTER | `.` | `(CUTSR=DELETE PASTEKS"").` |

  - Every definition but GOLD and RESET ends with a period; the
    manual's LEFT, OPEN LINE, SUBS, and FILL without one were misprints.
    SECT and SUBS are in parentheses, for counts. FNDNXT is the empty
    string, a search for the last one. SPECINS is `ASC.`, a count being
    its code. TOP and BOTTOM are BR and ER.
  - Key 22 is "That key is not definable", the caret past the
    command's end.
  - CONTROL: A `TC.`, D `TD.`, E `TI.`, H `BL.`, I `TAB.`, J `DBW.`, K
    `DEFK.`, L `^L.`, M `^M.`, R `REF.`, T `TADJSR.`, U `DBL.`, W
    `REF.`, Z `EX.`. The rest (B, C, F, G, N to Q, S, V to Y) have none.
  - GOLD and a letter: A, D, E, R, T, U, W, Z as their CONTROL forms,
    the rest none. GOLD `a` is GOLD A: the letter's case doesn't
    count. No GOLD CONTROL key, no GOLD and punctuation, no GOLD
    DELETE. DELETE is `D-C.`.
  - FUNCTION (the LK201's, out of scope): 1 FIND, 2 `PASTE.`, 3
    `CUTSR.`, 4 `SEL.`, 5 `(-16L).`, 6 `(+16L).`, 24 `BL.`, 25 `DBW.`,
    28 `HELP.`, 29 `.`.
  - SHOW KEYPAD `keypad`, REPEAT `repeat`, AUTOREPEAT `autorepeat`,
    PROMPT KEYPAD empty, WRAP `nowrap`, SEARCH `general begin
    unbounded`.
  - FIND's `^@` is two printing characters in SHOW KEY's line. Whether
    the definition holds a NUL that SHOW KEY shows so, or a caret and
    an at sign, the capture can't tell. edt170b's F01 shows how FIND
    behaves, which is what matters.
- **DEFINE KEY refuses none of the manual's keys** (K02). CONTROL C, O,
  P, Q, S, X, Y, and `[`, GOLD `-`, and GOLD CONTROL C and Y are all
  taken, and SHOW KEY shows each definition. (govax drops CONTROL C and
  Y, Phase 167's choice, unconfirmed then.) Whether such a key can be
  pressed is the terminal driver's matter. Also:
  - RESET and GOLD are taken inside a longer definition (`SEL RESET`,
    `W GOLD`) and shown as given. An empty definition is taken and shown
    as an empty line.
  - GOLD `!` unquoted is "That key is not definable", the caret under
    the `!`, in DEFINE KEY and SHOW KEY alike. GOLD `"!"` is the key
    `!`.
  - Key 20 (GOLD) and GOLD 20 can be defined. The linked keys are kept
    under their CONTROL names (CONTROL H, I, J, M).
- **Moves** (M01 to M03). Each matched the manual:
  - WORD, CHAR, EOL, and LINE go by the direction. EOL backward goes to
    the previous line's end, and LINE backward to the line's start,
    then the previous one's. BACKSPACE goes to the line's start, or the
    previous line's start if already there.
  - RIGHT on a terminator goes to the next line's start. LEFT at a
    start goes to the previous terminator.
  - DOWN and UP keep column 20 across a 9-character line (the cursor on
    its terminator) and an empty one, back to 20 on a long line. A LEFT
    between them reset the column to the cursor's.
  - CHAR or WORD at `[EOB]`: BEL and "Advance past bottom of buffer"
    on row 24 in reverse video, the cursor kept. BACKUP CHAR or LINE at
    the top: "Backup past top of buffer". The next key clears rows 23
    and 24 (`ESC [23H ESC [J`).
  - SECT went 1, 17, 33, 49 (each on row 15), then to `[EOB]` with
    "Advance past bottom of buffer", as nokeypad's D past the end did.
    Backward it went 61, 45, 29, 13 (row 8), then to the top with
    "Backup past top of buffer". The window follows Phase 169's rule.
  - PAGE (PAGETOP) put line 12's form feed at the window's top, the
    cursor after it (1,5). Line 40's form feed went to row 15: TOP
    didn't move it, too few lines following. Then `[EOB]`, with no
    message. Backward: line 40, line 12 (at the top), then the buffer's
    start, again with no message.
  - FILL with no select range: "No select range active".
- **Deletes** (D01). Each matched the manual:
  - DEL C, DEL W, and DEL L keep the cursor where it was. DELETE and
    LINEFEED leave it where the text closed up.
  - UND C, UND W, and UND L put the cursor on the restored text after
    DEL C, DEL W, DEL L, and DEL EOL, and after it after DELETE,
    LINEFEED, and Ctrl/U.
  - DEL W on a line's last word leaves the terminator. LINEFEED on a
    blank deletes the word before it, leaving two blanks. LINEFEED at a
    word's start deletes the word before and its blank. LINEFEED at a
    line's start joins the line to the one before, and UND W splits it
    again.
  - DEL EOL on a terminator joined the next line, here an empty one.
    UND L restored only the terminator.
  - Ctrl/U inside a line deleted to its start. At a line's start it
    deleted the line above. Ctrl/X did what Ctrl/U does.
- **Typed text and the inserting keys** (I01).
  - Text goes in at the cursor, and the rest of the line is rewritten
    after each key.
  - RETURN inside a line splits it, the cursor on the moved character.
    At a line's start RETURN makes an empty line above. At a line's end
    it makes one below, with the cursor on it.
  - DELETE at a line's start joins it to the line before.
  - OPEN LINE inside a line splits it with the cursor on the new
    terminator. At a line's start it makes an empty line with the
    cursor on it.
  - TAB with SET NOTAB inserts a tab, on an empty line and before a
    line's text alike.
  - Ctrl/L inserts a form feed, `<FF>`.
  - **Ctrl/M (`^M.`) splits the line** as RETURN does, though its page
    says it inserts a CR. So `^M` in a definition is a line break (as
    OPEN LINE's `(^M-C).` needs). govax's `^c` inserts a CR byte for
    `^M`, which this changes. What `^M` does typed at hardcopy change
    mode's `C*` is unconfirmed.
  - Text typed at `[EOB]` makes a line before it. Text typed past column
    80 shows the diamond in column 80, the cursor there.
- **GOLD and SPECINS** (I01).
  - GOLD sends `ESC [?8l` (auto-repeat off) and draws nothing.
  - Each digit after GOLD is echoed on row 24 from column 1, in
    reverse video, with the terminal's cursor after it. DELETE erases
    the last digit.
  - A second GOLD draws nothing. Then CHAR, as SPECINS, inserted the
    code (13 as `<CR>`, 252 as `<u">`), cleared rows 23 and 24, and put
    the cursor after the character. A code of 300 is BEL and "Invalid
    character code".
  - GOLD 12 and CHAR (no second GOLD) moved the cursor 12 characters:
    the count is shown for any key.
- **SET WRAP in keypad mode** (I02, SET WRAP 30). A character typed in
  a column past the wrap column breaks the line, as the typing goes:
  - The break is after the last blank before the cursor, and the text
    after the break goes to a new line with the cursor. The blank stays
    on the first line.
  - `aaa ... ggg ` then `hhh`: the `h` in column 31 moved `hhh` to the
    next line (cursor 8,4). Line 7 kept 30 columns (`ggg h` and `hh`
    were in 29 and 30).
  - 40 letters with no blank weren't broken. A blank typed in column 41
    broke after itself, the next letters starting a new line.
  - Inside a line, `QQQ` and ` RR ` typed from column 10 didn't break
    it, though the line grew past 30, because the cursor stayed before
    column 30. Typed on, the `S` that reached column 31 broke the line
    after `RR `, the rest of the old line going with it.
  - So the rule is the cursor's column, not the line's length. It
    differs from nokeypad's insert state, which breaks once at the
    insert's end (Phase 169's Decision 7).
- **Auto-repeat.** Each keypad key and arrow is drawn between `ESC
  [?8l` and `ESC [?8h`, as edt169's K01 showed. Control keys (BACKSPACE,
  Ctrl/U) and typed text aren't.
- **Leaving.** Ctrl/Z sends `ESC >` and leaves as EX does, line mode's
  prompt on row 24. Its CR is missing after some keys (I01's last
  DELETE, a long typed line, I02's typing): `LF *` rather than `LF CR
  *`. That is the terminal driver dropping the prompt's CR when it
  believes the cursor is in column 1, by its own count of what was
  written, which escape sequences confuse (unconfirmed, as Phase 169's
  Cancel notices were). The screen is the same either way.

### The second part: `edt170b.capture`

The author ran `edt170b.script` next: `testdata/edt170/vax/edt170b.capture`,
with no failed waits. Every case ended in QUIT, so X02's directory
holds the files MKFILES.COM made and P01's SAVE.TXT.

- **The select range** (R01).
  - SELECT draws nothing. The range is drawn in reverse video as the
    cursor moves, the text only, not the terminators. EDT leaves the
    terminal in reverse video between keys while a range is active, so
    a message given then is reverse too.
  - SELECT with a range active: BEL and "Select range is already
    active". RESET (GOLD SELECT) ends the range, redrawing its text
    plain.
  - CUT takes the range to PASTE, the cursor where the range began.
    PASTE puts PASTE's text in before the cursor, the cursor after it
    (two lines pasted at a line's start left the cursor on the old
    line's start). APPEND adds the range to PASTE's end.
  - CUT and APPEND with no range and no search string: BEL and "No
    select range active".
- **REPLACE and FILL** (R02).
  - REPLACE (`CUTSR=DELETE PASTE.`) cut a selected line to the buffer
    DELETE and put PASTE's `The ` in its place, the cursor after it.
  - SHOW BUFFER then listed ` DELETE 2       lines`, `=MAIN   10
    lines`, ` PASTE  1       lines`. DELETE held one whole line (`Short
    one` and its terminator) and was counted as two: a buffer's text
    ending in a terminator counts the empty line after it. PASTE's `The
    ` was one. Pasting such a text puts in no empty line (R01's PASTE).
    The order, newest first and then MAIN and PASTE, is govax's
    already; the count is to be checked against govax's.
  - FILL of a four-line range under SET NOWRAP joined it into lines up
    to 77 characters (the next word would have reached 88), the cursor
    after the range, at `[EOB]`.
- **CHNGCASE** (C01). Its chart held:
  - With no range, it inverts the character at the cursor going
    forward (`M` to `m`, the cursor one on), or the one before it going
    backward (a blank, so nothing showed, the cursor one back).
  - On a range it inverts each letter (`maynard,` to `MAYNARD,`), the
    cursor staying at the range's end, the range ended.
  - GOLD 3 inverts three characters going forward (` MA` to ` ma`, the
    cursor three on); under BACKUP, the three before the cursor, the
    cursor three back.
  - With no range and the cursor on the search string, the string is
    the range. Under SET SEARCH BEGIN (the cursor at the string's
    start) `back` became `BACK`, the cursor after it. Under SET SEARCH
    END (the cursor after the string's end, FNDNXT having left it
    there), `back` became `BACK` and the cursor went to the string's
    start. So the cursor goes to the string's other end.
  - GOLD `-2` (the main keyboard's minus) inverted the two characters
    before the cursor, the cursor two back: a minus in a count reverses
    the direction for that key.
- **Repeat counts** (G01, on NUM.TXT).
  - GOLD and digits: each digit on row 24 from column 1 in reverse
    video. DELETE erases the last digit. The count goes to the next key
    not a digit: GOLD 5 LINE went five lines, GOLD 10 DOWN ten.
  - GOLD `-` LINE went back one line, GOLD `-3` LINE three. The
    direction after it was still ADVANCE.
  - Ctrl/U after a count cancels it, clearing row 24, and deletes
    nothing.
  - GOLD GOLD is GOLD: GOLD GOLD 7 gave COMMAND's prompt.
  - A count of 40000: BEL and "Numeric value illegal", the key not
    done.
  - GOLD 3 GOLD 7 (COMMAND with a count): the prompt once, and SHOW KEY
    7's line once.
  - GOLD and a letter with no definition (`x`), and GOLD UP: nothing,
    no BEL.
  - A count with a typed character inserts it that many times: GOLD 60
    `.` put in 60 periods (the line then past column 80, the diamond in
    column 80). GOLD 4 `ab` put in `aaaab`: the count is for the first
    character only.
  - GOLD 3 RETURN made three line breaks, the cursor on the third's
    new line.
  - GOLD 3 DEL L deleted three lines' worth, the cursor kept. UND L
    then restored only the last of them, the cursor on its start: each
    repetition's delete replaces the last.
  - Under SET NOREPEAT, GOLD and a digit is BEL, the digit lost (GOLD 5
    then LINE went a line; GOLD `65` gave BEL, then `5` typed as text).
    GOLD SPECINS with no count inserted a NUL, shown `^@`. SHOW REPEAT
    gave `norepeat`.
- **FIND and FNDNXT** (F01, on WORDS.TXT).
  - FNDNXT with no search string yet moved to line 1's end: the empty
    string, found at the line's end (as B02's SUBS found it).
  - SUBS (GOLD ENTER) with no search string: BEL and "No select range
    active".
  - FIND (GOLD FNDNXT) writes `Search for: ` on row 23 in reverse video,
    the typed string echoed after it in reverse. DELETE erases a
    character (BS, `ESC [K`).
  - ENTER ends the prompt and searches in the present direction. ADVANCE
    and BACKUP end it, set the direction, and search that way (`LINE`
    with BACKUP went back from column 62 to 45 on line 7, then `line`
    with ADVANCE forward again). The search ignored case (SET SEARCH
    GENERAL) and starts past the cursor.
  - Another key ends the prompt and searches in the present direction,
    and isn't done: `the` ended by DOWN found `the` on line 9, the cursor
    there and not a line below. (WORD ending `dog` couldn't show it: the
    string wasn't found.)
  - Found, row 23 is cleared. Not found: BEL and "String was not found"
    on row 24, the cursor kept, and row 23 kept until the next key.
  - Ctrl/U cancels the prompt, rows 23 and 24 cleared. After `xyz` not
    found, `ab` cancelled, FNDNXT gave "String was not found", so the
    search string was no longer `line`: a string not found is kept as the
    search string. Whether `ab` was kept too the run can't tell (both
    were missing past the cursor).
  - RETURN is a character in the string, echoed `^M`. `MA^M`, searched
    forward from line 7, wasn't found, but `MA` is only on line 2, so
    whether `^M` matches a line's end the run can't tell (unconfirmed).
  - An empty answer keeps the search string: ENTER at once found the
    next `the` (9,18), and FNDNXT the one after (10,1).
  - Ctrl/U outside a prompt is DBL, as the first part found.
- **SUBS** (F02).
  - With the cursor on the search string (`languge`) and `language` in
    PASTE, GOLD ENTER replaced it and went to the next (8,32): the
    string cut to DELETE, PASTE put in, KS back onto PASTE's last
    character, then `""`.
  - The second GOLD ENTER replaced the last one and gave BEL and
    "String was not found", the cursor on the replacement's last
    character (8,39). A third: "No select range active", since the
    cursor wasn't on the string.
  - FIND `line` then CHAR (the cursor inside the string, one past its
    start) and GOLD ENTER: "No select range active". So "on the search
    string" means where the search left the cursor, its start under SET
    SEARCH BEGIN.
- **COMMAND** (P01, on SHORT.TXT). GOLD 7 is `EXT ?'Command: '.`, and it
  behaves so:
  - `Command: ` on row 23 in reverse video, auto-repeat on while typing
    (`ESC [?8h`), the text echoed in reverse.
  - ENTER ends it. RETURN is a character, echoed `^M`: `TYPE 2^M` then
    ENTER was "Unexpected characters after end of command".
  - Ctrl/U cancels it, rows 23 and 24 cleared.
  - An error's caret counts the `EXT ` before the command (as M03's EXT
    did): `XYZ` had five blanks before the caret, `TYPE 2^M` eleven.
  - One line of output (SHOW KEY 7's `PAGETOP.`, WRITE's
    `SYS$SYSDEVICE:[EDT170]SAVE.TXT;1 6 lines`): the scrolling region
    set to the whole screen, the line on row 24 in reverse video, the
    command left on row 23, the region set back, and the cursor back in
    the text. The next key clears rows 23 and 24.
  - More than one line (SHOW BUFFER's two or three, an error's caret
    and message): the whole screen scrolls up as each line goes on row
    24, then `Press return to continue ` in reverse video, the cursor
    after it. Then RETURN or Ctrl/W (the key isn't done) clears the
    screen and redraws it, the window as before, with no setup
    sequence.
  - Ctrl/W after one line of output clears rows 23 and 24 and refreshes
    with the whole setup sequence, as CHANGE's entry writes.
  - An empty command is line mode's: the next line, typed on row 24
    (`    2       Bravo`), the cursor going to it.
  - SET NOKEYPAD: `ESC >`, the screen redrawn, and nokeypad mode goes
    on there (`2L` typed and run). Its `EXT SET KEYPAD` came back:
    `ESC =`, the screen redrawn, keypad mode again.
  - CHANGE at the prompt did nothing: no message, rows 23 and 24
    cleared. (govax's CHANGE under SET KEYPAD is "Unrecognized command"
    until this phase.)
  - QUIT left EDT at once: `ESC >`, the region reset, and DCL's prompt,
    with no `*` line.

### The third and fourth parts: `edt170c.capture`, `edt170d.capture`

`edt170c.script`'s run stopped in K03, at its Ctrl/E (simh's WRU
character, script line 271). Its pictures before that key are good; the
rest of its 184 failures are that one stop. `edt170d.script` ran what
was lost: K04 (K03 from the Ctrl/E on, Ctrl/A for it), then E01, H01,
T01 (GOLD E for Ctrl/E), and Z01 to Z03. Its three failed waits are the
missing CR after Ctrl/Z again. S05's directory showed the SHORT.JOU the
stop left, which it deleted; X04's shows the files as made.

- **Ctrl/K** (K03, K04).
  - `Press the key you wish to define` on row 23 in reverse video, the
    cursor after it. The key pressed: `Now enter the definition
    terminated by ENTER` in its place, the cursor after it. The
    definition is echoed on row 24 in reverse video. ENTER ends it,
    rows 23 and 24 cleared; Ctrl/U cancels it at either prompt.
  - Typed in the definition: characters as themselves; a control key
    as `^` and its letter, and kept as that character (Ctrl/Z's `^Z`
    in `IDr. ^Z.`, RETURN's `^M`); DELETE erases the last character. A
    keypad key puts in its definition without the period (WORD `W`,
    then DEL L `D+NL`, making `WD+NL`, no blank between). RESET (GOLD
    SELECT) empties the definition so far.
  - Keys taken as the key to define: Ctrl/P, GOLD D, Ctrl/N, DELETE,
    GOLD 7, GOLD DELETE, HELP, Ctrl/K itself, GOLD `-`, GOLD `x`,
    BACKSPACE (kept as CONTROL H: Ctrl/H then did `EL.`), Ctrl/B, Ctrl/A
    (a preset's key), Ctrl/F, ENTER, Ctrl/G. A main keyboard character
    alone (`x`) or GOLD and a digit (GOLD `5`, a count's start) is BEL
    and "That key is not definable" on row 24, the prompt left on row 23
    until the next key, which is then a key as usual.
  - In use: Ctrl/P `2C.` moved two. GOLD D `IDr. ^Z.` put in `Dr. `.
    Ctrl/N `?'Nokeypad command: '.` prompted on row 23, and `3C` moved
    three. SHOW KEY gave each as typed (`2C.`, `EL.`, `?'Nokeypad
    command: '.`).
  - A definition with no period waits: Ctrl/B `+D` drew nothing, and
    WORD then deleted the line's terminator (`+DW`, the cursor on it).
    Ctrl/F `W^M` drew nothing; COMMAND then prompted, and its answer's
    ENTER gave "Invalid subcommand", the cursor a word on and SHOW KEY
    not run: the prompt's answer goes in before anything runs, then `W`
    ran and the CR was no command.
  - Ctrl/A as `ZZZ.`: BEL and "Invalid subcommand". Ctrl/G, its
    definition cancelled by Ctrl/U, then did nothing at all.
- **Keys DEFINE KEY defined** (E01, on WORDS.TXT).
  - GOLD P `2DL.` deleted two lines. Key 8 `+D` waited, and WORD made it
    `+DW`.
  - Ctrl/V `(+V D-C I|^Z).` put `|` for the line's last character a
    line down. GOLD 3 Ctrl/V did it three times: the count goes before
    the definition, `3(...)`.
  - GOLD 3 Ctrl/B `W D+C.` went three words and deleted one character:
    the count is put before the text, `3W D+C`, so it is W's alone.
  - GOLD S `S/?'Find: '/?' Substitute: '/.`: `Find: ` on row 23, then,
    after ENTER, ` Substitute: ` after the first answer on the same row;
    `line` and `paragraph` made the substitution, rows 23 and 24 then
    cleared.
  - DEL L defined as `GOLD` was GOLD: it and PAGE gave COMMAND's prompt.
    GOLD DEL L was still UND L (the GOLD form is its own key), putting
    back the last line `2DL` had deleted.
  - Ctrl/G `RESET` ended a select range, redrawing its text plain.
  - GOLD 3 `?'Enter nokeypad command: '.` prompted; `2W` went two
    words.
  - At FIND's prompt Ctrl/N was a character (`^N`), not ended the
    prompt. The redefined DEL L (GOLD) then ended it: "String was not
    found" for `line^N`, the key not done, so PAGE that followed was
    PAGE ("Advance past bottom of buffer" at `[EOB]`) and COMMAND's text
    went into the buffer as typed.
- **HELP** (H01).
  - HELP (PF2) clears the screen, the region the whole page, and draws
    the diagram: the arrows' four boxes on rows 1 to 6 (columns 1 to 37)
    and the keypad's on rows 1 to 21 (columns 44 to 80), in the VT100's
    line drawing set; each box's three label rows, the upper function on
    the first or second and the GOLD function on the third, GOLD's in
    reverse video. Rows 7 to 18 list the control keys (DELETE,
    LINEFEED, BACKSPACE, CTRL/A, D, E, K, R, T, U, W, Z), each name in
    columns 1 to 12 and its function from column 13. Rows 20 and 21 are
    `Press a key for help on that key.` and `To exit, press the
    spacebar.`, in bold. The cursor ends at 24,1.
  - A key pressed clears the screen and shows its page: its name, ` - `,
    and the key in parentheses on row 2 in reverse video (`PAGE - (7)`,
    `GOLD - (PF1)`, `TAB COMPUTE - (CTRL/A)`, `UP-ARROW`, `ENTER`,
    `DELETE`); a blank row; the text; for a keypad key with a GOLD
    function, two blank rows and the GOLD function's own title and text
    (`COMMAND - (GOLD 7)`, `SUBS - (GOLD ENTER)`); two blank rows; then
    `To return to the keypad diagram, press the return key`, `To exit
    from HELP, press the spacebar`, `For help on any other keypad key,
    press the key`, the cursor after the last. A character shows its
    GOLD form's page (`A` gave `TAB COMPUTE - (GOLD A)`).
  - RETURN draws the diagram again; ENTER and DELETE show their pages;
    the space bar leaves, the screen drawn again as it was. GOLD HELP is
    HELP.
  - The pages' text is VMS's help (Phase 166's Decision 11 has govax
    write its own); the layout is what matters here.
- **The tab keys** (T01, on OUTLINE.TXT).
  - Ctrl/A under SET NOTAB did nothing, with no message. Under SET TAB
    4, Ctrl/A at column 5 set the level to 1, at column 6 gave BEL and
    "Could not align tabs with cursor".
  - TAB at a line's start indented it to the level (four columns at
    level 1, eight after GOLD E), none at level 0 (two Ctrl/D from 2).
    SHOW TAB: `tab size 4; tab level 1`.
  - Ctrl/T over two whole lines added a level to each, GOLD `-` Ctrl/T
    took one off, GOLD 2 Ctrl/T added two, and GOLD T is Ctrl/T. A
    range ending inside a line adjusted that line too, the cursor going
    to the next line's start. TAB inside a line's indentation put in a
    tab, to column 9.
- **Other keys** (Z01).
  - Ctrl/R, Ctrl/W, GOLD R, and GOLD W each drew the whole screen
    again, from the setup sequence on.
  - Ctrl/B, Ctrl/N, Ctrl/V, and Ctrl/F with no definition, GOLD `*`,
    GOLD Ctrl/B, and ENTER alone did nothing and wrote nothing (GOLD's
    keys only their auto-repeat bytes).
  - Ctrl/C: the driver's ` Cancel ` notice; the next key (LINE) was not
    done, EDT drew the screen again and gave BEL and "CTRL/C ignored",
    as in nokeypad mode (Phase 169).
  - Under SET NOAUTOREPEAT, DOWN was sent with no `ESC [?8l` and `ESC
    [?8h`, and COMMAND's prompt had none either.
- **Ctrl/T with DCL's SET CONTROL=T** (Z02): the driver's status line
  (`SIMVAX::SYSTEM 09:51:09 EDT CPU=... PF=... IO=... MEM=...`), written
  over the screen; EDT drew nothing after it until Ctrl/W.
- **GOLD Z** (Z03) is EX: `ESC >`, the region the whole page, line
  mode's prompt on row 24. SHOW MODE then gave `Line`.

## Decisions

1. **Keypad mode is a second loop over Phase 169's screen**
   (`keypadmode.go`). It reads a key at a time, decodes the VT100's
   bytes to EDT's key, and runs the key's definition, a nokeypad
   command string, through the engine (`nkLine`). Typed text goes in at
   the cursor. The screen, its window rules, the select range's
   reverse video, and the command and message rows are Phase 169's.
   Only the pictures are VMS's, not the bytes (Phase 169's Decision 9),
   but the auto-repeat bytes around a keypad key are written, as VMS's
   EDT writes them (they matter to a real terminal).
2. **The key table** (`keys.go`) is K01's, whole: the keypad, the
   arrows, ENTER, DELETE, every CONTROL key and GOLD letter with a
   definition, and the FUNCTION keys, by name as DEFINE KEY names them.
   BACKSPACE, TAB, LINEFEED, and RETURN are CONTROL H, I, J, and M. A
   GOLD letter is kept in capitals. CONTROL C and Y are kept like any
   other (K02). GOLD `!` unquoted is "That key is not definable"; GOLD
   `"!"` is the key `!`. SECT's `(16L).` scales with the window (Phase
   169's Decision 12). FIND's quote is a NUL, which SHOW KEY shows as
   `^@`, and the engine takes a NUL as a quote. The LK201's FUNCTION
   keys are kept and shown, but no VT100 key sends them.
3. **Running a definition.** A definition ending in a period runs
   at once, with what waits before it: a definition with no period
   waits, and the next key's definition is put after it (`+D` then `W`
   is `+DW`). A count is put before the key's definition, as typed
   (`3`, `-`, `-3`): `3W D+C` is W's count alone, `3(...)` the group's.
   Its prompts (`?'text'`) are asked, in order, before any of it runs.
   GOLD alone and RESET alone are keypad words: GOLD shifts the next
   key, and RESET ends the select range, a waiting definition, and a
   count. Inside a longer definition GOLD and RESET are kept and shown,
   but running them is "Invalid subcommand" (unconfirmed: K02 showed
   them taken, not used).
4. **GOLD and counts.** GOLD's next key is its GOLD form; a GOLD form
   with no definition does nothing. After GOLD, digits and a minus make
   a count (under SET REPEAT), echoed on row 24 from column 1 in
   reverse video. DELETE erases its last character, Ctrl/U cancels it.
   The count goes to the next key that isn't a digit, unshifted, unless
   it is GOLD, which shifts the key after it (GOLD 3 GOLD 7). GOLD GOLD
   is GOLD. Under SET NOREPEAT, GOLD and a digit is BEL, the digit
   lost. A count on a typed character puts it in that many times (the
   first character only). Over 32,767, the engine's "Numeric value
   illegal".
5. **Typed text** goes in at the cursor. SET WRAP breaks as a character
   is typed past the wrap column (the first part's I02), not at an
   insert's end as nokeypad's insert state does.
6. **Prompts.** `?'text'` writes its text on row 23 in reverse video,
   after any earlier prompt's answer on that row; the answer is echoed
   after it. A character or control key typed goes in the answer, a
   control key shown `^x`; DELETE erases; Ctrl/U cancels the key. ENTER
   ends the answer. So does any keypad key or arrow, which is then not
   done; ADVANCE and BACKUP (keys 4 and 5) also set the direction for
   the search, as `"x"ADV` and `"x"BACK` do (unconfirmed for a key
   defined as ADV, which E01 couldn't show). The answer goes into the
   definition in the prompt's place. Row 23 is cleared when the key's
   commands run, unless they end in an error: then it stays, with the
   message on row 24.
7. **COMMAND's output** is Phase 169's for EXT, with `Command: ` and
   the answer as the command row: one line on row 24, more scrolled
   with "Press return to continue". Its caret counts the `EXT `.
   CHANGE there does nothing. SET NOKEYPAD there goes to nokeypad mode,
   whose EXT SET KEYPAD comes back, each drawing the screen again.
8. **The select range's fallback.** SR with no select range is the
   search string when the cursor is where the last search left it (its
   start under SET SEARCH BEGIN, its end under END), for every verb
   that takes SR: CHGCSR as Phase 168's chart, and CUTSR (SUBS) as F02
   showed; the rest unconfirmed. Otherwise "No select range active".
9. **HELP** draws VMS's diagram and the pages' layout (H01). The
   diagram's labels are the keys' function names. The control keys'
   list and the pages' text are govax's own words, written from the
   manual (Phase 166's Decision 11): the oracle lists H01's pictures as
   differing for that reason. *(Revised in subtask 8: the oracle masks
   what govax writes in its own words, the list's columns and a page's
   text, and compares the rest: the diagram, the titles, the foot.)*
10. **Ctrl/K** is DEFK (Decision 3's rules for the keys), its two
    prompts, and the definition typed on row 24 (K03, K04).
11. **The oracle** is `TestEDT170Oracle` over the four scripts, as
    `TestEDT169Oracle` holds edt169's: each picture held to VMS's, the
    pictures that differ for a reason listed with it. edt170c's cases
    from the Ctrl/E on have no pictures.

## Where things stand

The phase is done: every case of the probe matches VMS or differs only
where a reason is listed (`TestEDT170Oracle`), the documents are
written, and the author's hands-on check at Terminal.app passed
(2026-12-12, the progress log). iTerm2 and an SSH client weren't
reported on; their keypad codes are a terminal program's, not
govax's, and Phase 172's milestone can take them. The checklist, as
run:

**The author's checklist** (Terminal.app first, then iTerm2):

1. Build govax (`go build ./cmd/govax`), start it, and log in. Make a
   file of a few lines (`CREATE MEMO.TXT`, some lines, Ctrl/Z), then
   `EDIT/EDT MEMO.TXT` and `CHANGE`. The screen should be the file with
   `[EOB]` under it, the cursor on the first line.
2. **The keypad's lower rows** with no mapping: KP0 (LINE) moves down a
   line, KP1 (WORD) a word, KP3 (CHAR) a character, KP2 (EOL) to the
   line's end, KP5 (BACKUP) then KP0 goes up, KP4 (ADVANCE) down again.
   The arrows move. Keypad `+` deletes a character (DEL C), keypad `-`
   to the next word (DEL W). Note any key that types a digit instead.
3. **F1 to F4** as PF1 to PF4. macOS may take F1 to F4 for brightness
   and the like: if so, hold fn, or turn on "Use F1, F2, etc. keys as
   standard function keys" in the Keyboard settings. PF2 (F2) should
   draw the keypad diagram in boxes; note if the boxes show as letters
   (`lqqk`) instead of lines. The space bar goes back.
4. **The top row's mapping** (USERS-GUIDE.md's keypad section): map
   keypad Clear, `=`, `/`, `*` to `\033OP` to `\033OS`, and check they
   are GOLD, HELP, FNDNXT, and DEL L, and that the main keyboard's `=`,
   `/`, `*` still type themselves into the text.
5. **GOLD and a count**: PF1, `3`, then KP0. `3` shows at the bottom
   left in reverse while you type it; the cursor goes down three lines.
6. **FIND**: PF1 PF3, type a word that is in the file, ENTER. The
   cursor goes to it; PF3 finds the next.
7. **Select, cut, paste**: KP `.` (SELECT), KP1 twice (the words go
   reverse), KP6 (CUT), move elsewhere, PF1 KP6 (PASTE).
8. **COMMAND**: PF1 KP7, `SHOW KEY 7`, ENTER: `PAGETOP.` at the
   bottom. Any key clears it.
9. **Ctrl/K**: Ctrl/K, Ctrl/B, `2C.`, ENTER; then Ctrl/B moves two
   characters.
10. **HELP's pages**: PF2, KP7 (PAGE's page with COMMAND's under it),
    RETURN (the diagram), `a` (GOLD A's page), space (the text again).
11. **Holding a key**: hold DOWN, then KP1: each should repeat as the
    keyboard repeats (EDT turns auto-repeat off around each key's work
    and back on after, as VMS's does; note if holding stops repeating).
12. **Typing**: type a few words and RETURN; DELETE erases; `EXT SET
    WRAP 20` by COMMAND, then type a long line, which breaks as you go.
13. Ctrl/Z to line mode, `EXIT`. Then steps 2 to 12 again in iTerm2
    (its mapping under Keys, Key Mappings, Send Escape Sequence `OP` to
    `OS`), and, if convenient, from an SSH client.

The open items below are rules no probe case reached; govax's choices
are logged as unconfirmed (DEVIATIONS.md's Phase 170 entry), for a
later probe round (Phase 172) to settle.

Open, and logged as unconfirmed where a subtask chooses:

- Whether `^M` in a search string matches a line's end (F01).
- Whether a string cancelled at FIND's prompt is kept (F01).
- SHOW BUFFER's count of a buffer ending in a terminator, against
  govax's (R02). *(Settled in subtask 5: R02 matches VMS.)*
- What GOLD and RESET do inside a longer definition (K02 showed them
  taken; govax's "Invalid subcommand", subtask 4), and a key defined as
  ADV ending FIND's prompt (E01; govax's sets the direction, subtask 5).
- Typed text while a definition waits (govax's goes in, the definition
  still waiting; subtask 4).
- Ctrl/C at a prompt (govax's cancels the key, as Ctrl/U does), and the
  prompts after one a keypad key ended (govax's are asked; subtask 5).

## Progress log

### 2026-12-11

- Planned with the program (Phase 166's doc).

### 2026-12-12

- Subtask 1 begun.
  - Read the EDT Reference Manual's keypad pages: Part I's 1.2 and 1.7,
    all of Part II, Part III's DEFINE KEY, SHOW KEY, SET KEYPAD, SET
    PROMPT, SET REPEAT, and SET WRAP, and Part IV's ADV, BACK, and DEFK
    (the text by `pdftotext`; the scratch copy isn't kept).
  - Surveyed `internal/edt` as Phase 169 left it (CHANGE, the screen
    loop, the engine, keys.go, the settings) and termscript's and
    vtscreen's keypad key names.
  - Wrote "The survey" and the probe `testdata/edt170`: `edt170.script`
    (11 cases), `edt170b.script` (9), and `edt170c.script` (9), with its
    README. All three parse.
  - Waiting for the author's run on the simh VAX.
- The author ran `edt170.script`: `vax/edt170.capture`, three failed
  waits, all the CR missing from line mode's prompt after Ctrl/Z, which
  cost nothing. Read it and wrote "The first part": every preset's
  definition, DEFINE KEY refusing none of the manual's keys (govax's
  dropping of CONTROL C and Y to go), GOLD `!` unquoted refused, the
  moves, deletes, and undeletes as the manual has them, Ctrl/M as a
  line break, the GOLD count on row 24, SPECINS, and SET WRAP breaking
  as text is typed past the wrap column.
- The author ran `edt170b.script`: `vax/edt170b.capture`, no failed
  waits. Read it and wrote "The second part": the select range drawn
  in reverse, REPLACE and the DELETE buffer, CHNGCASE's chart with the
  search string as its range (the cursor to the string's other end),
  repeat counts (a minus sign, Ctrl/U, GOLD GOLD, 40000, a count on
  typed text and on DEL L, SET NOREPEAT), FIND's prompt and what ends
  it, SUBS, and COMMAND as EXT with one line of output on row 24 and
  more scrolled with "Press return to continue".
- The author ran `edt170c.script`: `vax/edt170c.capture`, 184 failed
  waits, all from one stop. K03 typed Ctrl/E at Ctrl/K's prompt (script
  line 271). Ctrl/E is simh's WRU character: simh stopped the VAX and
  gave `sim>`, the keys after went to simh, and the QUIT after the next
  failed wait ended simh, leaving the host's terminal in EDT's modes.
  K03's pictures before the key are good. Wrote `edt170d.script` (K04,
  K03 from that key on with Ctrl/A for Ctrl/E; E01, H01, T01 with GOLD
  E for Ctrl/E, Z01 to Z03; 487 statements, 128 screens; it parses) and
  the README's note on Ctrl/E. The capture is kept as run.
- The author ran `edt170d.script`: `vax/edt170d.capture`, three failed
  waits (the CR after Ctrl/Z). Read it and edt170c's K03 before its
  stop, and wrote "The third and fourth parts": Ctrl/K's dialogue,
  definitions waiting and with counts, prompts in definitions, HELP's
  diagram and pages, the tab keys, refreshes, undefined keys, Ctrl/C,
  Ctrl/T, and GOLD Z. Wrote the decisions and rewrote subtasks 2 to 11
  (the oracle comes with the loop, so later subtasks are measured by
  it). Subtask 1 done.
- Subtask 2. The key table (`keys.go`) is K01's whole, with FIND's
  NULs, SECT's scaled count (`keyDefinition`, `sectDefinition`), and
  SHOW KEY showing a control character as `^x`. `keyName` takes CONTROL
  and `@ [ \ ] ^ _`, GOLD and a quoted character, and refuses an
  unquoted `!`; DEFINE KEY keeps CONTROL C and Y. The engine reads a NUL
  as a quote (`atQuote`), and `^M` is a line break. `keypad.go` decodes
  a VT100's keys to EDT's names (`decodeKey`, `goldName`). Tests:
  `keys_test.go`. `TestEDT170Oracle` (multitest) types the four
  scripts, edt170c's to its Ctrl/E and then an empty SHORT.JOU made for
  S05; K01 and K02 match VMS by their text, S02's DIRECTORY/SIZE and
  SET TERMINAL's sequence are left out (not EDT's), and the keypad
  cases are pending. It takes 19 seconds.
- Subtask 3. The keypad loop (`keypadmode.go`): `screenMode` runs
  CHANGE's commands, then `keypadLoop` or `nokeypadLoop` as SET KEYPAD
  has it, switching between them (ESC = or ESC >) when a command
  changes it. A key is read, decoded, and its definition run through
  `screenLine` as a nokeypad command line is; a typed character goes
  into the text, SET WRAP breaking the line at the last blank before
  the cursor once its width passes the wrap column; auto-repeat's
  bytes (ESC [ ? 8 l, ESC [ ? 8 h) go around a keypad key's work;
  after Ctrl/C the next key is thrown away with "CTRL/C ignored".
  The loop's first GOLD and counts are in (`kpState`): GOLD and a
  digit or minus starts a count shown on row 24 in reverse, DELETE and
  Ctrl/U edit it, SET NOREPEAT rings the bell; a definition without a
  period waits for the next key's; RESET deselects and forgets them.
  CHANGE at a VT100 is no longer refused under SET KEYPAD. The engine
  reads a count before a signed entity (`10+V`, G01's GOLD 10 DOWN).
  `TestEDT170Oracle` now takes 3.6 seconds: M01 to M03, D01, R01, Z03,
  and G01 to its COMMAND match VMS; I01, I02, Z01, and Z02 do but for
  pictures listed with their reasons (the CR missing from VMS's line
  mode prompt after Ctrl/Z, the driver's Cancel notice, and its Ctrl/T
  line, a DEVIATIONS.md entry at the phase's end); the rest are
  pending on the subtask that finishes each (prompts and COMMAND are
  most of them).
- Subtask 5, taken before subtask 4: G01's and E01's count and waiting
  cases reach COMMAND and `?'text'` early, so the oracle couldn't
  measure subtask 4 without prompts. `prompts.go`: a definition's
  `?'text'` prompts (`promptAt`, `askPrompts`, `readAnswer`) are asked
  in turn before any of it runs, each on the command row in reverse
  after the earlier answers, the answer echoed with a control key as
  `^x`; DELETE erases, Ctrl/U cancels the key, ENTER ends the answer,
  and any other keypad key or arrow ends it without being done, a key
  whose definition is ADV or BACK setting the direction first.
  Auto-repeat goes back on while an answer is typed. The command row
  (the prompts and answers) is what `screenLine` shows with an error or
  a line of output, so COMMAND is Phase 169's EXT on the screen.
  Unconfirmed: Ctrl/C at a prompt cancels the key as Ctrl/U does, and
  prompts after one a keypad key ended are still asked.
  - With no search string at all, `""` finds the empty string at the
    cursor's line's end, as S already did (F01's FNDNXT first thing).
  - UND (C, W, L) settles the window as if the cursor were at the end
    of the text put back, then puts the cursor back at its start
    (`afterPut`): G01's UND L after GOLD 3 DEL L had VMS's window a row
    further up.
  - `TestEDT170Oracle` now fails a pending case that matches VMS.
    Matching now: R02, C01, F01, P01, X02, S04, S05, T01, and G01
    whole; E01 and Z01 but for listed pictures (E01's QUIT, the CR
    missing again). Pending: F02 (SR's fallback, subtask 6), K03 and
    K04 (Ctrl/K, subtask 7), H01 (HELP, subtask 8).
- Subtask 4. G01 and E01 match VMS whole with subtask 3's `kpState`
  and subtask 5's prompts, so it is the rest of Decisions 3 and 4,
  held by `keypadmode_test.go`'s `TestKeypadDefinitions`: GOLD inside
  a longer definition is "Invalid subcommand" after the commands before
  it ran (unconfirmed); a character typed while a definition waits goes
  in, the definition still waiting (unconfirmed); RESET forgets a
  waiting definition; Ctrl/U cancels a count, clearing row 24; GOLD
  `-` goes back one, the direction kept.
- Subtask 6. SR with no select range is the search string when the
  cursor is where the last search left it (`foundAtCursor`, Decision
  8), in `verbRange` for every verb that takes SR and in CHNGCASE's
  chart, which now shares it; the string, once taken, is no longer
  found. F02 (SUBS, its second giving "String was not found" and its
  third "No select range active") matches VMS. R01 and R02 (REPLACE,
  the DELETE buffer, SHOW BUFFER's counts) matched already.
  `TestSRSearchString` holds D SR (unconfirmed), under BEGIN and END.
  Pending now: K03 and K04 (Ctrl/K) and H01 (HELP).
- Subtask 7. DEFK on the screen is Ctrl/K's dialogue (`defk.go`,
  `defkScreen`): "Press the key you wish to define" on row 23, the key
  read (GOLD by a key whose definition is GOLD; a character alone or
  GOLD and a digit "That key is not definable", the request left on
  row 23 by the screen's `errRow`), then "Now enter the definition
  terminated by ENTER", the definition echoed on row 24, the cursor
  there from the first key (`frame` puts it at column 1 of an empty
  message row being typed on); a keypad key's definition goes in
  without its period, RESET empties it, DELETE erases, Ctrl/U cancels
  at either request, ENTER ends it. Hardcopy change mode keeps Phase
  168's DEFK. The engine ends I's text at a Ctrl/Z character as well as
  at `^Z` typed (K03's `IDr. ` and Ctrl/Z). Unconfirmed: ENTER after
  GOLD, GOLD DELETE, and GOLD and a character in the definition (govax:
  GOLD ENTER's definition goes in, the others the character), and
  Ctrl/C at either request (cancels). K03 and K04 match VMS
  (`TestDEFK` in `keypadmode_test.go`); only H01 is pending.
- Subtask 8. HELP on the screen (`keypadhelp.go`, `keypadHelp`): the
  diagram, VMS's layout and renditions in the line drawing set (SO and
  SI, G1 being the set since the screen's setup), the control keys'
  list in govax's words; a key's page (`helpPageOf`): its function and
  label in reverse on row 2, its text, a keypad key's GOLD function's
  title and text, and VMS's three lines at the foot, the cursor after
  them; a character shows its GOLD form's page; RETURN the diagram, the
  space bar the screen again. After HELP the scrolling region stays the
  whole page until a scroll needs the window's (`lazyRegion`: VMS's
  pictures after the space bar have none). The pages' text is govax's,
  from the manual's descriptions; the control keys' titles other than
  TAB COMPUTE are the manual's names (unconfirmed), as are the labels
  of the minus, comma, and period keys. HELP in hardcopy change mode
  is still line mode's message. `TestEDT170Oracle` masks H01's
  pictures (`edt170HelpMask`): the diagram's list columns, and a page
  but for its title row and whether VMS's foot ends it, the cursor
  after; H01 matches. `TestHelpPageTitles`, `TestKeypadHelp`. The
  pending list is empty.
- Subtask 9. termscript's `SET KEYNAMES EDT` (and `VT100`, the
  default): KEY then takes EDT's keypad functions by name
  (`edtkeys.go`): the unshifted ones their keys (`FNDNXT` PF3), the GOLD
  ones PF1 and their key (`FIND` PF1 PF3, `COMMAND` PF1 KP7), names the
  manual writes with a blank hyphenated (`DEL-L`, `OPEN-LINE`). It is a
  mode because FIND, HELP, and SELECT are also the LK201's keys, which
  vtscreen's encoder (a VT100's keyboard) keeps; an EDT name under
  VT100 fails with "SET KEYNAMES EDT first". `GOLD PAGE` works either
  way under EDT (GOLD is PF1). USERS-GUIDE.md's statement table has
  it. `TestEDTKeyNames`; `TestKeywords` and `TestParseErrors` updated.
- Subtask 10. `TestEDT170Oracle` holds all four captures: every case
  matches VMS, but for pictures listed in `edt170Theirs` with their
  reasons (the CR missing from VMS's line mode prompt after Ctrl/Z, the
  driver's Cancel notice and its Ctrl/T line) and H01's own words
  masked; `edt170Pending` is empty, and a pending case that matches
  fails the test. It runs in about a second. DEVIATIONS.md's Phase 170
  entry has the differences and the rules chosen; Phase 169's bullets
  on DEFK's and HELP's rows and on SET KEYPAD are marked resolved. The
  EDT packages, termscript, vtscreen, multitest, dclcmd, cmd/govax, and
  the console suite pass.
- Subtask 11. USERS-GUIDE.md's EDT section: the intro (keypad mode the
  default at a VT100), DEFK and HELP, and a "Keypad mode" part with the
  diagram (govax's HELP screen), typing, GOLD and counts, FIND (a
  screen from govax), the select range, COMMAND, key definitions and
  Ctrl/K, and the Mac's keyboard recipe (F1 to F4; the keypad's top row
  mapped in Terminal.app or iTerm2), Phase 165's follow-up. `doc.go`
  has keypad mode's files, and the code's comments no longer say
  "Phase 170's"; `readKey`'s screen branch, which nothing reached once
  DEFK and HELP had their screens, is gone. CLAUDE.md and PLAN.md have
  the phase done (PLAN.md's 168 marked done too). "Where things stand"
  has the author's checklist, which is the phase's one open item.
- The author's hands-on check at Terminal.app, with its keypad mapping
  (Clear, `=`, `/`, `*` sending `ESC O P` to `ESC O S`): the mapping
  still works under EDT; F1 to F4 work as PF1 to PF4; HELP's diagram
  draws with the line-drawing glyphs; holding a key repeats (the
  auto-repeat bytes around a key's work leave the keyboard's repeat
  working). Phase done.
