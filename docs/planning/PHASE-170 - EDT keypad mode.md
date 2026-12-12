# Phase 170 — EDT: keypad mode

**Status:** planned 2026-12-11; subtask 1 begun 2026-12-12 (the survey
written and the probe's scripts ready; waiting for the author's run).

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

1. **The survey and its probe** (`testdata/edt170`, keypad mode at
   24 × 80 on the simh VAX): each function's screen and cursor, the
   CHNGCASE chart's rows, GOLD counts and GOLD minus, SUBS's steps,
   Ctrl/K's dialogue, SHOW KEY's texts for the presets, SPECINS, the
   prompts, and the HELP screens' layout (not their text, Decision 11).
   Rewrite subtasks 2 to 10.
2. **The key table**: keys by name and number, the presets as nokeypad
   strings, the linked keys, the keys that can't be defined.
3. **GOLD and the pending command**: the alternate functions, repeat
   counts, GOLD minus, typed text, and the definition that waits for
   the next key.
4. **The functions' special cases** that a nokeypad string alone does
   not give (the CHNGCASE chart, ENTER, RESET, the vertical column),
   each against the probe's screens.
5. **Definitions**: DEFINE KEY, Ctrl/K's dialogue, DEFK, SHOW KEY.
6. **Prompts**: FIND, COMMAND (line-mode commands from keypad mode, with
   "Press return to continue"), SPECINS.
7. **The keypad HELP**: the diagram for the terminal's width, the key
   help screens (text from Phase 171's library; until then, the
   manual's one-line function list).
8. **termscript's EDT key names**: GOLD, the functions by name (`KEY
   FNDNXT`, `KEY GOLD FIND`), a GOLD count, so scripts read as the
   manual's examples do.
9. **The oracle**: `edt170`'s scripts against govax, screen for screen.
10. **Documents and a hands-on check**: USERS-GUIDE.md's keypad section
    with the Mac's keyboard recipe (Phase 165's follow-up), doc.go, and
    a checklist for the author at Terminal.app and iTerm2.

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

## Where things stand

Subtask 1 is under way: the survey is written and `testdata/edt170`'s
three scripts are ready for the author to run on the simh VAX. Their
captures go in `testdata/edt170/vax/`; reading them finishes the
subtask.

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
