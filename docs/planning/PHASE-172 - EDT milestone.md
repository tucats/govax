# Phase 172 — EDT: the milestone and close-out

**Status:** done 2026-12-12 (subtasks 1 to 11), and with it the EDT program.

This phase is part of the EDT program (Phases 166 to 172). The program's
plan, survey, and decisions are in
[Phase 166](PHASE-166%20-%20EDT%20plan%20and%20core.md); this doc
refines that plan's entry for Phase 172. Where the two differ, this doc
wins, and its progress log says why. The program's "Rules for every
commit" apply to every subtask here. Be sure to consult the
[Style Guide](docs/planning/STYLE-GUIDE.md) when writing the user-facing
documentation.

Subtask 1 is a survey. It takes the program as it stands, gathers every
earlier phase's "Where things stand", and rewrites the subtasks before
any other work starts.

## Goal

The program's milestone (Phase 166, Goal) is met and shown, the
remaining differences from VMS are either fixed or listed, and the
documents describe EDT for its users and its developers.

## Part A — The survey (subtask 1, 2026-12-12)

The program stands at the end of Phase 171, with Phase 173 (profile
roots) done in between. Every EDT oracle passes
(`TestEDT166Oracle` to `TestEDT171Oracle`), each case of the probes
matching VMS 7.1 or listed with its reason. The survey gathered the
earlier phases' "Where things stand", DEVIATIONS.md's six EDT entries,
and the author's requests for this phase, and settled each item below.

### A.1 The earlier phases' follow-ups

| Item | Where from | Decision |
| ---- | ---------- | -------- |
| The piped console (`govax console < file`): EDT's first output starts with stray CRs | 166 | **Not EDT's** (subtask 3): the `\r\n\r` is the kernel's start, after `Kernel initialized`, with or without EDT; console tests rely on it. No change |
| DCL's prompt without VMS's CR LF before it | 166 (DEVIATIONS.md) | **A deviation** of DCL's, kept: every DCL oracle would move. Not EDT's |
| SET PROMPT kept and shown, line mode still prompting `*` | 167 | **Done here** for LINE, INSERT, INSERTN, QUERY, and HCCHANGE (subtask 3), from the manual's rules (A.3); KEYPAD's and NOKEYPAD's stay kept and shown (the manual: "not recommended", the screen "confused" by them). The probe (subtask 5) checks the bytes |
| Ctrl/C in a long TYPE stops after the line, VMS's in the middle of one | 167 | **A deviation**, kept (an image's output is cut by the driver; a Go command's lines are whole) |
| The unconfirmed rules of 166 to 171 | DEVIATIONS.md | **The probe round** (subtask 5) takes the ones a short script can settle (A.4); the rest stay listed |
| The window's rule beyond five lines, C07's `-L` | 169 | Probe round: a few cases (A.4) |
| SHOW BUFFER's read-ahead on the screen (44 lines for a window of 22) | 169 | Probe round (A.4) |
| The driver's Cancel and Interrupt notices' CR or CR LF | 169 | Probe round (A.4); a fix is the driver's, so only if the rule is plain |
| VMS's line mode prompt after Ctrl/Z as LF `*` with no CR (the driver's column count) | 170, 171 | **A deviation**, kept: it is VMS's driver counting escape sequences as columns, which govax's driver doesn't copy |
| iTerm2 and an SSH client's keypad codes | 170 | **The author's hands-on check** (subtask 11) |
| USERS-GUIDE.md's keyboard recipe (F1 to F4, the top row mapped in the terminal program) | 165 | **Subtask 8** |
| RETURN at `Command:` and `Search for:` is `^M`; only ENTER (or a keypad key) ends the prompt; ENTER's mapping `\033OM` | 171 (the author) | **Subtask 8** |
| A bare EDIT runs EDT | 166, Decision 14 | **Subtask 7** |

### A.2 The oracles' lists

Run again on 2026-12-12, all six oracles pass. Two cases their lists
give as differing now match VMS, and nothing caught it, because a
listed case that matches isn't checked:

- `edt168b X01`, "DEFK's key read ... until Phase 169's key reads":
  Phase 169 made it match (that phase's log says so).
- `edt169b K01`, "keypad mode (Phase 170)": Phase 170 made it match.

Subtask 2 takes them off, makes each oracle fail when a case its
"theirs" lists names matches VMS (as the pending lists already do), and
rewords the reasons that still name a phase as the one to come. The
rest of the lists are reasons that stay: the VAX's own setup, DUMP's
layout and the files' allocation, the batch log the oracle's system has
no queue manager for, HELP's text in govax's words (Decision 11), and
the deviations above.

### A.3 SET PROMPT, from the manual

The manual's SET PROMPT (EDT–197): the prompt types can't be
shortened; the default prompts are `<CR><LF>*` (LINE),
`<CR><LF>` and twelve `x`s, the line number's columns (INSERT),
`<CR><LF>` (INSERTN, under SET NONUMBERS), `<CR><LF>?` (QUERY),
`<CR><LF>C*` (HCCHANGE), and empty strings for KEYPAD and NOKEYPAD; "if a
`<CR><LF>` pair is not included in the new string for any prompt that
has those characters in the default prompt, these characters will be
inserted at the beginning of the new string"; and "the insert prompt is
modified if the line numbers near the point of insertion become large".

govax's line mode writes each default as its lead (CR) and the rest, so
the rule taken (unconfirmed until the probe's P01): a prompt's string
with a leading CR LF is written as the lead and the string after the
pair; one without is written the same way, the pair being inserted
(the same bytes). The insert prompt's twelve columns stay the line
number's, whatever INSERT's string; only a string that differs from the
default replaces them. KEYPAD and NOKEYPAD are kept and shown, not used
(their use "not recommended": DEVIATIONS.md).

### A.4 The probe round

`testdata/edt172/edt172p.script`, for the author's run on the simh VAX,
takes these unconfirmed rules, each a case:

- P01: SET PROMPT LINE, INSERT, INSERTN, QUERY, and HCCHANGE, with and
  without a leading `<CR><LF>` (A.3).
- P02: INSERT's numbers past 0.01, and between 2.1 and 2.11; numbers
  after a line with more places than the step (166).
- P03: a range moved or copied into itself (166); `+n` at a range's end
  (`TYPE 2 THRU +2` from line 4: from the current line or the range's
  first, 167); BEFORE at the first line with DELETE (167).
- P04: SET SEARCH's and SET TERMINAL's shortest forms; SET PROMPT's
  names shortened (167).
- P05: `^M` in a search string at FIND's prompt (170, F01); a string
  cancelled with Ctrl/U at FIND's prompt kept or not (170).
- P06: GOLD and RESET inside a longer definition (170, K02); a
  character typed while a definition waits (170).
- P07: SHOW BUFFER on the screen in a buffer of 200 lines, after the
  window moves in steps (169's read-ahead).
- P08: the window's rule: BR, then `-L` and `+L` near the window's
  ends, a wrapped line's `-L` (169, C07).
- P09: `!` comments at the prompt (171); CLEAR of a buffer that is a
  macro (171); CHANGE in a macro (171).
- P10: Ctrl/C at an empty key read and with a line typed, on the screen
  (169's Cancel notice).
- F01, in a script of its own, `edt172f.script` (added after the
  milestone's run, subtask 10, once `edt172p.script` was already running
  on the VAX): form feeds written to a /NOFORM terminal, at a page of 24 and of 10 and under /FORM: how many
  line feeds VMS's terminal driver writes for each, alone in a record, at
  a record's start, two in a row, and inside a written line. Not EDT's:
  the milestone's L01 showed it (TYPE of PRINT's file).

The answers are folded in by subtask 10: a rule VMS shows differently is
fixed, a rule it confirms comes off DEVIATIONS.md.

### A.5 The milestone, as the plan states it

1. **Keypad session at 24 × 80, matched to VMS.** `edt172.script` is
   new: one session using every keypad function, GOLD counts, a select
   range cut and pasted, FIND and FNDNXT, SUBS, a Ctrl/K definition,
   GOLD COMMAND, and EXIT, a SCREEN after each step. It is run against
   govax by multitest's `TestEDT172Milestone` and against the simh VAX
   by the author; subtask 10 holds govax's pictures to VMS's.
2. **The same at 132 × 50 and 100 × 30.** `edt172s.script`: the same
   keys at each size, with `EXPECT SCREEN` and `EXPECT CURSOR` lines
   worked out by hand from Phase 169's Decision 12 (the window the page
   less two rows, SET CURSOR's thirds, the command and message rows the
   last two), not copied from a run. govax only.
3. **A line-mode session of every Part III command.** The probes
   edt166 and edt167 already hold every Part III command to VMS's
   output line for line (A.2's few exceptions, each with its reason);
   `edt172.script`'s second case, L01, is one session using them all
   on one file, for VMS's output and the oracle.
4. **Recovery after a hang-up.** A keypad session over the journal,
   hung up partway, recovered with `EDIT/EDT/RECOVER`, the rest typed,
   EXIT; the file compared with the same session's run uninterrupted
   (subtask 6).
5. **Two users editing over SSH, a third not held up.** An
   `internal/sshline` test: two SSH sessions in EDT's keypad mode
   typing, a third running DCL commands, whose replies come within a
   bound (subtask 6).
6. **The author's comfort at a real terminal**: subtask 11.

### A.6 Placing the EDT chapter

USERS-GUIDE.md has EDT as a subsection of section 6's EDIT (about 650
lines, under `#### EDIT`, `##### EDT`, and six `######` headings). The
plan asks for a chapter: it becomes section 13, "The EDT editor",
between the debugger and the internals, which become 14 and 15. Seven
references in the guide name sections 13 and 14, and no other document
links to them by number; each is renumbered. EDIT's entry in section 6
keeps the command's format and qualifiers and points to section 13.

## Part B — Decisions

1. **The probe round is one more script** (A.4), not a rerun of the old
   ones on the VAX: the old captures are VMS's answers already, and the
   oracles replay them against the finished EDT (A.2).
2. **The milestone's VMS run is one capture**, `edt172.script` (the
   keypad session K01 and the line-mode session L01), so the author runs
   two scripts in all (with `edt172p.script`).
3. **SET PROMPT** as A.3.
4. **The chapter** as A.6.
5. **Milestone 5 runs over real SSH** (`internal/sshline`'s test
   client), not multitest's lines, since the milestone says SSH; the
   bound for the third user is generous (5 s a command, in the host's
   time, so that a loaded host running the whole suite doesn't fail it),
   the point being that EDT's waits don't hold the CPU.

## Subtasks

1. **The survey** (A, B). (done 2026-12-12)
2. **The oracles' lists** (A.2): the stale entries off, each oracle
   failing when a listed case matches, the reasons reworded. (done 2026-12-12)
3. **Fixes the survey found**: the piped console's stray CRs; SET
   PROMPT for line mode, the insert state, `/QUERY`, and hardcopy change
   mode (A.3). (done 2026-12-12)
4. **The milestone scripts** (`testdata/edt172`): `edt172.script` (K01
   and L01) with its README, run against govax by
   `TestEDT172Milestone`; `edt172s.script` at 132 × 50 and 100 × 30 with
   hand-worked screens, held by `TestEDT172Sizes`. (done 2026-12-12)
5. **The probe of the unconfirmed rules**: `edt172p.script` (A.4), tried
   against govax, ready for the simh VAX. (done 2026-12-12)
6. **Recovery and concurrency** (milestones 4 and 5). (done 2026-12-12)
7. **EDT as the default editor** (Phase 166, Decision 14): the default
   of `vax.editor.default` becomes `EDT`; its help, SHOW EDITOR,
   USERS-GUIDE.md, and the tests that relied on a bare EDIT running the
   host editor change with it. (done 2026-12-12)
8. **USERS-GUIDE.md's EDT chapter** (A.6): the modes, the commands, the
   keypad with the Mac's keyboard recipe and ENTER's mapping, RETURN at a
   prompt, the sizes, the journal, and EDIT's two editors side by side.
   HELP EDIT updated. (done 2026-12-12)
9. **The developers' documents**: VAX-VMS-INTERNALS.md (how a Go
   utility reads a terminal key by key), DEVIATIONS.md's EDT entries
   gathered, PLAN.md's summary of the program, CLAUDE.md's map.
   (done 2026-12-12)
10. **The VMS runs folded in** (needs the author's two runs on the simh
    VAX): `TestEDT172Milestone` compared with `vax/edt172.capture`,
    `edt172p`'s answers fixed or confirmed, DEVIATIONS.md brought up to
    date. (done 2026-12-12)
11. **The author's hands-on check**: real files edited at a real
    terminal, at more than one size, in Terminal.app, iTerm2, and an SSH
    client; the results logged. (done 2026-12-12)

## Where things stand

The phase is done, and with it the EDT program (Phases 166 to 172): EDT
is govax's default editor, held to VMS 7.1 by seven probes' captures,
the milestone's sessions matching VMS's screen for screen. The
follow-ups, each in DEVIATIONS.md's Phase 172 entry:

- **The form feed at a /NOFORM terminal**: VMS's driver writes line
  feeds with one CR among them (`edt172f.script`'s F01 has the counts);
  no rule found, so govax's driver still sends the form feed. Not EDT's.
- **SHOW BUFFER's read-ahead on the screen** (P07's counts) and **the
  driver's Cancel notice**, CR or CR LF first (P05, P10): no rule found.
- The phases' rules no probe reached stay listed as unconfirmed in
  their entries (Phases 166 to 171); a VT52's change mode and the
  LK201's extra keys are out of scope (Phase 170).

## Progress log

### 2026-12-11

- Planned with the program (Phase 166's doc).
- After the author's review of Phase 166: subtask 7, the change of
  `vax.editor.default`'s default to `EDT`.

### 2026-12-12

- Subtask 1, the survey (Part A): the follow-ups of Phases 165 to 171
  gathered and each settled (A.1); the six oracles run again, all
  passing, two of their "theirs" entries found stale (A.2); SET PROMPT
  read in the manual (A.3); the probe round's cases chosen (A.4); the
  milestone restated as scripts and tests (A.5); the chapter's place
  (A.6). Subtasks rewritten as 1 to 11. The piped console's stray CRs reproduced: `\r\n\r` before
  EDT's first line.
- Subtask 2, the oracles' lists: `staleText` and `stalePictures`
  (`edt166oracle_test.go`) fail an oracle for each case, or picture, its
  list gives as differing for a reason that now matches VMS, as the
  pending lists already did. They found five: the two A.2 named
  (`edt168b X01`, `edt169b K01`) and edt168's S03, S04, and S05, "the
  VAX's own setup", which match now (the reason, a directory left from
  an earlier run, was the first run's alone). All five are off the lists; the lists' comments no
  longer speak of a later phase.
- Subtask 3, the survey's fixes. **The piped console**: the stray
  `\r\n\r` comes after `Kernel initialized` whatever the input, EDT
  or not (`printf 'SHOW TIME\n' | govax console` shows it too); it is
  the kernel's start, and `internal/console`'s tests cut their output at
  it. Not EDT's, so nothing changed. **SET PROMPT** (A.3): `prompt` in
  `settings.go` gives the prompt a read writes after its CR, the string
  less a leading CR LF; line mode (LINE), the insert state (INSERT,
  INSERTN), `/QUERY` (QUERY), and hardcopy change mode (HCCHANGE) read
  with it. `TestSetPromptUsed`. EDTHELP.HLB's SET PROMPT says so. The
  manual settles one of Phase 167's unconfirmed rules: the prompt
  types can't be abbreviated, as govax had them. DEVIATIONS.md has a
  Phase 172 entry for the rules chosen.
- Subtask 4, the milestone scripts (`testdata/edt172`, its README).
  `edt172.script`: S01 and S02 make SORT.FOR (44 lines of FORTRAN, a
  form feed at line 26) with a DCL procedure; K01 is the keypad session
  (every keypad function but the tab keys, GOLD 10 LINE and GOLD 35
  SPECINS, a line cut and pasted, a word cut and SUBS'd, FIND and FNDNXT,
  Ctrl/K defining Ctrl/B, GOLD COMMAND's `S/LIST/ITEMS/ WHOLE`, HELP,
  EXIT), a picture after each step; L01 is a line mode session with
  every Part III command but HELP and CHANGE (the other probes hold
  those). `TestEDT172Milestone` types it at govax and checks the four
  files the sessions leave. I followed each through the keys by hand:
  the FIND for LIST found line 1's "list" first (a GENERAL search), so
  ITEMS went there, and APPEND moved line 1 into PASTE, both as EDT
  should; the rest is as the keys say. The details the earlier probes
  settled (FILL's numbering and trailing blank, TAB ADJUST's tabs) are
  taken as govax gives them. Once `vax/edt172.capture` is there, the
  test holds K01's pictures and the rest's text to VMS.
  `edt172s.script`: K01's keys at 132 × 50 and 100 × 30, with 45
  `EXPECT` lines worked out from Phase 169's Decision 12 (its header
  says how); `TestEDT172Sizes`. The run caught one slip in my working
  (BOTTOM after the CUT: the lines had moved up one), fixed in the
  script, not in govax. The first draft of L01 called a macro while its
  own buffer was current, so its `TYPE 1` reset the macro's place and it
  ran forever: Phase 171's unconfirmed rule (a macro reads on from its
  buffer's current line) at work, not a fault; the script now calls it
  from MAIN.
- Subtask 5, the probe (`edt172p.script`, A.4's ten cases and S01,
  which makes SHORT.TXT and a BIG.TXT of 200 lines, its line 100 over
  300 characters). `TestEDT172Probe` types it at govax: no failed wait,
  and govax's answers read as its rules say (P02's numbers 1.91 after
  1.9, 1.991 after 1.99, 2.25 after 2.15 with a step of 1; P09's CLEAR
  of a macro's buffer ending the macro; SET SEARCH's `E` refused as
  ambiguous). With `vax/edt172p.capture` the test compares each case,
  S01 to P04 and P09 by their text, the screen cases by their pictures.
- Subtask 6, recovery and concurrency. **Milestone 4**: multitest's
  `TestEDT172Recover` types a keypad session on SORT.FOR's first 18
  lines (GOLD 3 LINE, two lines cut and pasted at the end, a line typed
  at the top, FIND, DEL L, DEL EOL and text, GOLD COMMAND's
  `S/LIST/ITEMS/ WHOLE`, Ctrl/W) once whole under `/NOJOURNAL`, EXIT to
  WHOLE.FOR; then the first half again, the line hung up, and
  `EDIT/EDT/RECOVER` replaying the journal before the second half is
  typed, EXIT to RECOVERED.FOR. The two files are the same, the keys'
  work is in them, and EXIT deleted the journal. **Milestone 5**:
  sshline's `TestSSHTwoEditors`: ALICE and BOB, SSH clients, in EDT's
  keypad mode, and CAROL at DCL; five rounds, each sending a line of
  text, LINE, and Ctrl/W to both editors and a `WRITE SYS$OUTPUT` to
  CAROL at once. CAROL's reply came in well under the bound each
  round (the whole test takes under a second), and each editor's EXIT
  wrote the file its keys make. Ctrl/W is there because the screen
  draws a typed character at a time, so the words show whole only in a
  row drawn whole. My first expectation of the files missed that text
  typed at `[EOB]` is a line of its own (edt170's I01), so RETURN there
  leaves an empty line: govax was right, the expectation is fixed.
- Subtask 7, EDT the default editor: `dclcmd`'s `defaultEditor` is
  `EditorEDT`, so a bare EDIT runs EDT and WHAT and `$GETJPI` show
  `EDT` for it (`imagname_test.go`). HELP EDIT, HELP SET EDITOR (its
  third example now `SET EDITOR/DEFAULT=HOST`), HELP CONFIGURATION KEYS,
  and USERS-GUIDE.md's key table, EDIT entry, and host-program section
  say so; the tests of the host editor (`internal/console/edit_test.go`,
  multitest's `host_test.go`, sshline's `edit_test.go` and
  `security_test.go`) give `EDIT/HOST`, and `TestEditChoosesEditor`
  checks EDT by default and the host editor's IVQUAL once SET
  EDITOR/DEFAULT=HOST chose it. **A fact for the author**: Decision 14
  calls EDT "VMS's default", but the DCL Dictionary's EDIT/TPU (DCLI-222)
  says EVE (TPU) is the OpenVMS default editor; a VMS user gets EDT from
  a bare EDIT through `EDIT :== EDIT/EDT`, which the User's Manual shows.
  The change is made as decided (EDT is the VMS editor govax has); the
  guide says "as on VMS when `EDIT` is defined as `EDIT/EDT`".
  `TestWhat159ImageTableOracle` now checks the probe's EDIT/EDT (EDT,
  installed, as VMS 7.1 ran it) and passes over its EDIT/TPU, which
  govax hasn't: parsed without `/TPU`, it is a bare EDIT, now EDT.
- Subtask 8, the chapter: USERS-GUIDE.md's EDT text moved from
  section 6's EDIT into a chapter of its own, "13. The EDT editor",
  between the debugger and the internals, now 14 and 15 (the contents,
  14.1 to 14.5, and the seven references to them renumbered). EDIT's
  entry keeps the command's formats, `/RECOVER` added, and points to the
  chapter. New in the chapter: "Starting and ending EDT" (the format,
  a table of the qualifiers, the files written, Ctrl/C and Ctrl/Y),
  "The keypad on a Mac" (the top row's mapping in Terminal.app and
  iTerm2, ENTER's `\033OM` for a keyboard with no keypad, and every
  keypad key's sequence), RETURN at a keypad prompt going into the
  answer as `^M`, "The size of the screen" (80 × 24, 100 × 30, and
  132 × 50 in a table, a resize taken at the next draw, SECT's scaling
  noted as govax's), and "EDT and the host editor" (SHOW EDITOR run at
  govax, the two compared in a table, VMS's EVE default and the
  `EDIT :== EDIT/EDT` symbol). The text that said EDT was "being built
  in stages" is gone. HELP EDIT's /EDT topic no longer says the screen
  isn't available: it names the modes, DEFINE KEY, DEFINE MACRO, and
  HELP, and its description gives the screen's size and the Mac's keys.
- Subtask 9, the developers' documents. VAX-VMS-INTERNALS.md's 8.5 has
  "A Go program at a driven terminal: EDT": the `CommandIO` a Go command
  gets, a line read, a key read (`ReadTerminalKey`, `ttline`'s
  `Params.Key`, the key as its bytes, the driver's keys, EDT's Ctrl/C
  echoed Cancel), `ErrWait` and the interpreter handing the CPU back,
  the unformatted screen, a host-edited console's line taken as keys,
  and the size measured at each draw; 8.9 notes that EDT is Go, not an
  image. DEVIATIONS.md's Phase 172 entry gathers the program's open
  items: SET PROMPT, SECT's scaling and the EDT default (both choices,
  kept), the deviations kept, and the probe round's cases P01 to P10
  with the entries each takes up; Phase 166's status names the probe.
  PLAN.md's index has rows 168 to 172, and its EDT section summaries of
  Phases 168 to 172 (172 in progress). CLAUDE.md: the phase's status,
  the milestone's tests in `internal/edt`'s entry, and EDT in
  USERS-GUIDE.md's description.
- Subtask 10, the milestone's run: the author ran `edt172.script` on the
  simh VAX (VMS 7.1, EDT V3.12), `testdata/edt172/vax/edt172.capture`.
  `TestEDT172Milestone` holds govax to it, and every case is VMS's: the
  66 pictures of K01, the keypad session (the HELP key's diagram masked,
  its text govax's own), with no picture listed as differing, and S01,
  S02, and L01 by their text. One difference, not EDT's: L01's `TYPE
  SORT.LIS`, PRINT's file, which begins with a form feed. VMS's terminal
  driver wrote it to the /NOFORM VT100 as line feeds (the DCL Dictionary's
  SET TERMINAL /[NO]FORM: "translated into multiple line feeds"), where
  govax's driver sends the form feed. How many line feeds isn't in the
  manuals, and the one sample can't settle it, so a probe of its own,
  `edt172f.script`, asks (form feeds alone, at a record's start, two in a row, inside a line, at
  pages of 24 and 10, and under /FORM), and until its run L01's text is
  compared with govax's form feeds taken out (`edt172FormFeeds`, which
  fails once there are none to take out). DEVIATIONS.md lists it. The
  run also showed a wait of the script's own that was wrong: after
  Ctrl/Z, VMS's line mode prompt comes as LF and `*` with no CR (Phase
  170's known difference), so `WAIT "<CR>*"` timed out after 20 seconds
  and the script went on; that wait is now `WAIT "<LF>*"`, in
  `edt172p.script`'s two as well. The author had started
  `edt172p.script` before these changes, so the form feed's case went
  into `edt172f.script` rather than the probe, which stays as it runs
  (its two old waits cost 20 seconds each, nothing more).
  `TestEDT172FormFeeds` runs it at govax, and holds it to VMS once
  `vax/edt172f.capture` is there.
- Subtask 11, the author's hands-on check (2026-12-12), all passed so
  far: a bare EDIT runs EDT, SHOW EDITOR shows `EDT (the default)`, and
  SET EDITOR/DEFAULT=HOST gives vi and IVQUAL for EDT's qualifiers; real
  files edited in keypad mode in Terminal.app, iTerm2, and an SSH client,
  F1 to F4 as PF1 to PF4, the keypad's top row mapped as chapter 13 says,
  and a key mapped to `\033OM` ending FIND's prompt, RETURN there shown
  as `^M`; the window, SET CURSOR, and SECT at 80 × 24, 100 × 30, and
  132 × 50, and a resize during a session taken at the next key; a keypad
  session lost by closing the window and recovered with `/RECOVER`. Still
  to come: several SSH sessions editing while a long-running process
  works (responsiveness), after the probe's run.
- Subtask 10, the probe's run: the author ran `edt172p.script` (started
  before its two Ctrl/Z waits were changed, so one wait timed out, as in
  the milestone's run) and `edt172f.script`; the captures are
  `vax/edt172p.capture` and `vax/edt172f.capture`. `TestEDT172Probe`
  held govax to them. VMS showed these rules differently, each fixed:
  - P01: SET PROMPT puts CR LF before a string without it, so SHOW
    PROMPT shows `<CR><LF>` first (the prompts' own bytes were as
    govax's); an unknown name in SET PROMPT is "Invalid value in SET
    command" (SHOW's stays "Invalid parameter for SET or SHOW").
  - P03: DELETE BEFORE at the first line is "No lines deleted", the
    first line shown (BEFORE there is no lines but for TYPE).
  - P04: SET SEARCH's fewest letters: G, E (END), EX, BE, BO, U, CA,
    DI; W and D refused (WP and DIA chosen as the shortest, untried).
    SET TERMINAL's words only whole: all ten shortenings tried refused.
  - P05: a RETURN in FIND's string (`^M`) matches a line's end, so
    `Bravo^MChar` found Bravo with Charlie on the next line
    (`findAcross`); after a Ctrl/C at a prompt the next key is thrown
    away with "Aborted by CTRL/C" and the bell (`abortAnswer`).
  - P06: a character typed while a definition waits runs the
    definition, then goes in.
  - P09: CLEAR PASTE (and MAIN) of a macro's buffer empties it and the
    macro stays, running nothing.
  Confirmed as govax had them: P02 (INSERT's numbers), P08 (the window's
  rule near its ends, C07's `-L`), and the rest of P03 (`+n` at a
  range's end, a range moved into itself), P04 (the prompt names
  whole), P05 (a Ctrl/U-cancelled string not kept), P06 (GOLD's
  "Invalid subcommand", RESET's "Invalid entity"), and P09 (`!`
  comments, CHANGE in a macro). No rule found, listed with reasons:
  P07's read-ahead, the Cancel notice of P05 and P10. The S01 setup's
  CREATE/DIRECTORY and DELETE are skipped (the directory was already on
  the VAX). F01 (`TestEDT172FormFeeds`): each form feed became `a` LFs,
  a CR, `b` LFs; at a page of 24, 0+3, 20+2, 20+3, 20+3 for the first
  TYPE, 16+4, 20+2, 20+3, 20+3 for the second, 20+1 for WRITE of a form
  feed, 20+2 for "X" FF "Y"; at a page of 10, 4+2, 4+4, 8+1, 8+1; under
  /FORM the form feed itself, as govax sends it. No rule of the page
  length and the lines written fits, so govax's driver is unchanged and
  F01 is listed as differing (with VMS's SET TERMINAL writing `ESC >`,
  DCL's). USERS-GUIDE.md (keypad prompts, definitions, CLEAR of a macro,
  SET TERMINAL and PROMPT) and EDTHELP.HLB's CLEAR and SET PROMPT follow
  the fixes; DEVIATIONS.md marks each item where it was written.
- Subtask 11, the last of the author's hands-on check (2026-12-12):
  PI.MAR computing 15,000 digits of pi in an endless loop at the
  console, while EDT ran in two SSH sessions of multiuser govax: each as
  responsive as without the loop. Passed; subtask 11 done, and the
  phase with it.
