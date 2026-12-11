# Phase 165 — terminal scripts

**Status:** planned 2026-12-11, from the author's request below. Part A
(the survey), Part B (decisions), and Part C (subtasks) written
2026-12-11, and confirmed by the author as written the same day
(including the decisions marked **(to confirm)**). Subtasks 2 to 13
done 2026-12-11: **the phase is done.**
"Where things stand", after the progress log, is the follow-up list.

The author's request (2026-12-11): a future phase will write EDIT/EDT,
VMS's text editor, which runs as a full-screen editor on a VT100. To
prepare for it, add tools that script and check a session with a lot of
output, VT100 escape sequences included, much as the simh probes are
scripted today. They are to be:

- a command-line option, `--script FILE`, with `--script-output FILE`
  naming where the capture goes (by default, the script's name with the
  type `.out`);
- a script that people can read, in a simple grammar, with comments,
  text to send, text to wait for, timeouts, and messages to the operator
  watching the script run;
- available to Go tests as well as on the command line, so that the
  same feature can drive the editor's screen in the EDT phase, and any
  other time it helps to drive govax as if from the keyboard;
- a capture of all the output, with escape sequences and control
  characters escaped so that a person can read it, unless there is a
  strong reason not to.

The feature should grow in the EDT phase as that phase finds needs. It
is meant both as a testing tool for development and as a tool for
users' own checks and automation. The doc should explain how the tool
works in enough detail to guide later developers.

The author added (2026-12-11): a VT100 manual may be fetched into the
VMS documents folder so that it is always available. A.1 lists what was
fetched.

## Goal

`govax --script DEMO.script` boots govax as usual, gives the console a
virtual VT100 instead of the host's terminal, and types the script at
it. The script waits for the output it expects, with timeouts, and tells
the operator what is happening. Every byte the session sends is written
to `DEMO.out`, the capture, in a readable notation that loses nothing.
The capture also records where each step of the script took place, and
can include a picture of the screen.
govax exits with status 0 when every wait and check in the script was
met, and 1 otherwise, so a shell script or a CI job can use the result.

The same engine is a Go package. A test can run a script's text against
any driven terminal that `internal/multitest` provides (the console's
line, or a user's TTA line). It can also call the engine's steps
directly from Go, read the screen model, and compare the capture with a
file. Under the engine is a VT100 screen model, `internal/vtscreen`,
which applies the session's output to a 24 × 80 grid of cells as a real
VT100 does. With it, a script can wait for text on the *screen*, not
only in the byte stream. A full-screen editor draws its text in pieces
at cursor positions, so its output seldom contains the text a script
would look for as one run of bytes.

## Part A — the survey (2026-12-11)

### A.1 The references

- **DEC's *VT100 User Guide*** (EK-VT100-UG-002, January 1979), from
  bitsavers (`https://www.bitsavers.org/pdf/dec/terminal/vt100/`), and
  vt100.net's transcription of the third edition (EK-VT100-UG-003,
  `https://vt100.net/docs/vt100-ug/`). Fetched 2026-12-11 with the
  author's leave into `~/Documents/Technical Doc/VMS/`:
  - `EK-VT100-UG-002_VT100_User_Guide_Jan79.pdf`, the scanned guide;
  - `VT100_User_Guide_EK-VT100-UG-003_vt100net.txt`, the transcription
    of every chapter and appendix as plain text, each section headed by
    its URL. It can be searched with grep, for example
    `grep -n "DECSTBM"`;
  - `EK-VT100-RC_002_VT100_Programming_Reference_Card_1982.pdf` and its
    `.txt`, the programming reference card.

  Chapter 3, "Programmer Information", is the screen model's
  specification. It covers the control characters a VT100 acts on and
  the ones it ignores, the ANSI and VT52 modes, every escape and control
  sequence with its defaults (cursor movement, CUP/HVP, ED/EL, DECSTBM
  and scrolling, IND/RI/NEL, SGR, DECSC/DECRC, SM/RM with DECCKM,
  DECCOLM, DECSCNM, DECOM, DECAWM, DECARM, DECINLM, LNM, and the tab
  stops), the character sets (SCS, G0/G1, SO/SI, and the special
  graphics set's line drawing), double-width and double-height lines,
  and the reports a VT100 sends back (DA, DSR/CPR, DECREPTPARM). Table
  3-6 and the cursor-key and keypad tables give the codes each key
  sends in each mode. Those codes are the basis for the script's `KEY`
  names.
- ***OpenVMS EDT Reference Manual*** (`OVMS_EDT_REF.pdf`, already in
  the folder). It shows what EDT expects of the terminal. Keypad mode
  uses the numeric keypad and the PF keys (figure 1-1, the VT100
  keypad; GOLD is PF1). The arrow keys count as part of the keypad.
  EDT can use 132 columns (SET SCREEN, with the VT100's advanced video
  option) and has SET TERMINAL commands. The EDT phase will survey the
  manual properly. This phase only needs to cover what a full-screen
  VT100 program does: application keypad and cursor-key modes, a
  scrolling region, cursor addressing, erasing, reverse video and bold,
  and 132 columns.
- ***OpenVMS I/O User's Reference Manual***, the terminal driver
  chapter, already used by Phase 143. Its relevant parts here are
  escape-sequence read terminators, `TT$M_ESCAPE`, and the
  characteristics SET TERMINAL/INQUIRE sets from a VT100's DA reply.
- **Phase 143's probe driver**, `testdata/tt143/ttprobe.py`. It is the
  model for this phase: a script of `CASE`, `SEND`, `WAIT`, `WAITOR`,
  `WAITRE`, `SENDF`, and `SLEEP` lines, typed at simh's console on a
  host pseudo-terminal, with every byte logged between `#### ...` marker
  lines. Phase 150's probe (`testdata/opr150`) reused it. Its lessons:
  - `WAIT` should match only output received *after* the last match, or
    an old prompt satisfies the next wait;
  - `WAITRE` with groups, `{1}` in `SENDF`, was needed to answer
    OPCOM's request numbers;
  - keys should be typed with a gap between them, and an escape
    sequence as one key, so each key's echo follows it in the log;
  - a timeout should stop the script at that point and say so in the
    log, not hang.

  Its log is raw bytes, which is exact but hard to read. Compare the
  readable notation in Decision 4.

### A.2 What govax has

- **Driven terminals** (Phase 143, `internal/corevms/driven.go`). govax
  is the terminal driver for a *driven* line: each key goes to the
  line's Terminal as it is typed, and govax echoes and edits as VMS's
  driver does. A `DrivenVirtualLine` is a driven line with no host
  behind it. `Feed(keys)` types at it, `Output()` is everything it has
  been sent once the Terminal's output queue has drained, and
  `HangUp()` ends it. `Terminal.ReadArmed()` reports that a read is
  waiting for keys, with its prompt written.
- **The console on a driven line** (Phase 152). At a host terminal,
  cmd/govax makes the terminal process 1's line (`hostKeyLine`,
  `drivenconsole.go`), and process 1's reading loop is
  `console.RunDriven`. `multitest.Options.DrivenConsole` does the same
  with a `DrivenVirtualLine` (`vt100`, 80 × 24). `RunConsole` types a
  list of `ConsoleStep{After, Keys}` at it from a second goroutine,
  waiting for each `After` text (polling every millisecond), and hangs
  the line up when the time budget runs out. This is a small scripting
  engine already, without a grammar, a capture, or a screen.
- **multitest's Lines** (Phase 144). A `Line` logs a user in on a TTA
  unit, and `Type`, `Press`, `TypeWhen`, and `KeysWhen` give it a
  script. `Run` types a Line's next step only when its terminal has a
  read armed and no process wants the CPU. That makes a run
  *deterministic*: a command's output is complete before the next
  command is typed, however the host schedules goroutines. A script
  tool needs the same "the session is waiting for input" test, or its
  captures will vary from run to run.
- **`internal/hostpty`** (Phase 147), a host program on a host
  pseudo-terminal (macOS, Linux). It is what a script needs to drive
  simh in place of govax (Part B, Decision 12).
- **cmd/govax** reads its options with gopackages' `cli` (`grammar.go`).
  The options `--user`, `--profile`, `--system-file`, `--mount`,
  `--time-limit`, and `--multiuser` decide what boots. `run` (main.go)
  chooses the console's input: a driven host terminal, a test's reader,
  or a pipe (`attentionStdin`). A script becomes a fourth choice, a
  driven *virtual* line. The interactive console's clock defaults to the
  host's (`defaultHardwareClock`). No option is named `--script` today.
- **No screen model.** Nothing in govax interprets VT100 output. Tests
  of SHOW TERMINAL, Phase 143's oracle, and the SSH EDIT tests compare
  bytes or text.

### A.3 What a full-screen program's output looks like

A screen editor seldom sends a line of text followed by CR LF. A typical
redraw sends cursor positioning (`ESC [ row ; col H`), text, an erase to
the end of the line (`ESC [ K`), a change of scrolling region
(`ESC [ top ; bottom r`), and attribute changes (`ESC [ 7 m` … `ESC [ m`)
around a status line. When a script waits for `[EOB]`, the byte stream
may contain it whole, or may contain `[EO`, a cursor move, and `B]`. To
know what is on row 24, a model of the screen is needed. Waiting for an
exact byte sequence after each key is brittle: it ties a test to one way
of drawing a screen that could be drawn equally well in another.

The keys go the other way. On a VT100, the arrow keys send `ESC [ A`
in cursor-key mode and `ESC O A` in application mode (DECCKM). The
keypad sends digits in numeric mode and `ESC O p` … `ESC O y`,
`ESC O M` (ENTER), and the others in application mode
(DECKPAM/DECKPNM). EDT turns on application keypad mode. A script that
says `KEY DOWN` should therefore send what a VT100 in the screen's
present mode would send. The screen model knows the mode.

A program can also ask the terminal about itself: DA (`ESC [ c`, or
`ESC Z` as VT52 identify) and DSR (`ESC [ 5 n`, `ESC [ 6 n`, a cursor
position report). SET TERMINAL/INQUIRE uses DA. A virtual VT100 should
answer as a VT100 does, or such a program waits for a reply that never
comes.

### A.4 Where govax may differ from a real terminal

- The virtual terminal is a VT100 with the advanced video option, and
  answers DA with `ESC [ ? 1 ; 2 c`. It has no VT52 mode beyond what
  the screen model needs to follow DECANM (Decision 7). It has no bell,
  no smooth scrolling (DECSCLM is noted and has no effect), and no
  LEDs (DECLL is noted).
- Typing has no physical timing. Keys go in at once, or with a fixed
  gap, as the script says.

### A.5 Messages to be added

govax's own facility, as the style guide's "Message texts" says:

- `%GOVAX-F-SCRIPTSYNTAX, syntax error in script !AS at line !UL`, with
  a REASON line saying what was wrong.
- `%GOVAX-E-SCRIPTFAIL, script !AS failed at line !UL`, with a REASON
  line, for example `-GOVAX-I-REASON, "[EOB]" not seen within 30
  seconds`.
- `%GOVAX-F-SCRIPTOPT, --script cannot be used with !AS`, for
  `--multiuser` and a one-shot command.
- `%GOVAX-I-SCRIPTEND, script !AS ended, !UL failure!%S`, written to the
  operator when the script ends.

## Part B — decisions

**1. Two new packages, both leaves.** `internal/vtscreen` is the VT100
screen model and the key encoder. It imports nothing of govax.
`internal/termscript` holds the notation, the grammar, and the engine,
and imports only `vtscreen`. Neither package knows anything of the
console, corevms, or the machine. The engine reaches a session through
an interface (Decision 8), and cmd/govax and multitest supply its
implementations. That keeps both packages' tests fast. It also lets the
same engine drive simh on a pseudo-terminal later (Decision 12).

**2. The script's grammar.** A script is a text file, one statement on
each line. By convention its type is `.script`.

```
script     = { line } ;
line       = [ statement ] [ comment ] newline ;
comment    = "!" { any character } ;          (outside a string)
statement  = keyword { argument } ;
argument   = string | number | word ;
string     = '"' { character | '""' } '"' ;   (in the key notation, Decision 4)
number     = digits [ "." digits ] ;          (seconds, unless said otherwise)
word       = a keyword, a key name, a qualifier word such as TIMEOUT or ROW
```

Comments begin with `!`, as in DCL, so that a script reads like the
command procedures around it. A blank line does nothing. Keywords and
words are case-blind and are not abbreviated (abbreviations can come
later if they are wanted). A doubled quote, `""`, stands for a quote
within a string. The whole script is parsed before govax boots. A
syntax error stops govax with SCRIPTSYNTAX and the line number, and
nothing is run.

The statements (version 1):

| Statement | What it does |
| --------- | ------------ |
| `SEND "keys"` | Types the keys, in the key notation: `SEND "Y<CR>"`, `SEND "<^Z>"` |
| `TYPE "text"` | Types the text and a carriage return, as a line is typed at a prompt |
| `KEY name[*n] ...` | Types named keys, as a VT100 in the screen's present modes sends them: `KEY PF1 KP7`, `KEY DOWN*5`, `KEY CTRL/Z` (Decision 6) |
| `WAIT "text" [TIMEOUT secs]` | Waits until the text appears in the output (Decision 3) |
| `WAIT MATCH "regexp" [TIMEOUT secs]` | Waits for a match of a Go regular expression over the output, and keeps its groups as `<$1>` to `<$9>` for later strings (ttprobe's WAITRE and SENDF) |
| `WAIT SCREEN "text" [ROW n] [TIMEOUT secs]` | Waits until the text is on the screen, on row n if given |
| `WAIT INPUT [TIMEOUT secs]` | Waits until the session is waiting for keys: a read armed, the output drained, the machine idle (Decision 9) |
| `WAIT QUIET secs [TIMEOUT secs]` | Waits until nothing has been sent for secs (for a terminal where WAIT INPUT can't be known, Decision 12) |
| `WAIT END [TIMEOUT secs]` | Waits until the session ends: the user logged out, the line hung up |
| `EXPECT SCREEN "text" [ROW n]` | Checks, without waiting, that the text is on the screen (or row n) |
| `EXPECT CURSOR row col` | Checks the cursor's position (1-based, as the VT100 counts) |
| `EXPECT "text"` | Checks, without waiting, that the output since keys were last typed contains the text |
| `SCREEN` | Writes a picture of the screen into the capture (Decision 5) |
| `SAY "text"` | Shows the text to the operator, and notes it in the capture |
| `NOTE "text"` | Notes the text in the capture only |
| `PAUSE "text"` | Shows the text and waits for the operator to press Return. A run with no operator (a test, or input that isn't a terminal) only notes it |
| `SLEEP secs` | Waits for that much host time |
| `CAPTURE OFF`, `CAPTURE ON` | Leaves the output between them out of the capture (a boot's banner, for example); a note marks the gap |
| `SET TIMEOUT secs` | The default timeout of every WAIT after it (initially 30 seconds) |
| `SET KEYDELAY ms` | The gap between two keys a statement types (initially 0: all at once; an escape sequence is always one key) |
| `SET FAILURE STOP` / `CONTINUE` | Whether a failed WAIT or EXPECT ends the script (initially STOP). Either way the run's status is a failure |
| `HANGUP` | Hangs up the line, as a modem's drop would |
| `EXIT` | Ends the script here |

There is no control flow (IF, loops, variables) beyond the
`<$n>` groups. A script that needs it is better written as a Go test
using the same engine (Decision 10). This can be reconsidered in the
EDT phase. **(to confirm)**

**3. What a WAIT matches.** The engine keeps a *mark* in the output: the
later of the end of the last WAIT's match and the point where keys were
last typed. `WAIT "text"` and `WAIT MATCH` look only at output after the
mark, so an old prompt or an earlier echo of the same text cannot
satisfy a new wait. A match moves the mark to its end. Text is matched
against the bytes as sent. The string's notation is decoded first, so
`WAIT "<ESC>[7m"` waits for that sequence. `WAIT SCREEN` and `EXPECT
SCREEN` look at the screen as it stands, which has no mark. When a WAIT
times out, the failure is written to the capture and to the operator
with the statement's line, and then Decision 11 applies.

**4. The key notation, and the capture.** One notation is used both for
strings in a script and for output in the capture. Output can then be
copied from a capture into a script.

- Printable ASCII (space to `~`) stands for itself, except `<`, which
  is written `<LT>`.
- Each other byte is written as a name in angle brackets: the C0
  controls by their ASCII names (`<NUL>` `<SOH>` … `<BEL>` `<BS>`
  `<HT>` `<LF>` `<VT>` `<FF>` `<CR>` `<SO>` `<SI>` … `<ESC>` … `<US>`),
  `<DEL>`, `<CSI>` and `<SS3>` for 0x9B and 0x8F, and `<xHH>` for any
  other byte from 0x80 up.
- In a script, `<^A>` to `<^Z>`, `<^[>`, and the like are also accepted
  for the control characters (`<^Z>` is Ctrl/Z), as are `<xHH>` for any
  byte and `<$1>` to `<$9>` for the last WAIT MATCH's groups. The
  capture always writes the ASCII names.
- An escape sequence is not given a name of its own. It is `<ESC>` and
  the characters after it, for example `<ESC>[24;1H`. The sequence
  stays exact, and a reader learns to read it as on a VT100's reference
  card. Its meaning on the screen is what SCREEN shows.

**The capture's lines.** A full-screen program's output has few line
ends, so the capture adds its own breaks and records which breaks are
real. Each line of the capture starts with a tag and a space:

| Tag | The line is |
| --- | ----------- |
| `\|` | output, which the session ended with CR LF (the CR LF is not shown) |
| `:` | output, broken by the capture with no bytes between this line and the next. The capture breaks before an escape sequence that moves the cursor or erases (CUP, HVP, CUU–CUB, ED, EL, DECSTBM, IND, RI, NEL, DECSC, DECRC), after a lone `<LF>`, at 120 columns of notation, and where a script event comes |
| `#` | a script event: the statement and its line number, a SAY or NOTE, a failure, the screen's picture, the start and end |

A space at the very end of an output line is written `<SP>`, so that an
editor that strips trailing blanks cannot change the capture. With these
rules the capture loses nothing. `termscript.DecodeCapture` returns the
exact bytes, and the notation's tests check this in both directions,
fuzzing included. A *raw* capture therefore isn't needed. The Go API
keeps the raw bytes for a test that wants them. **(to confirm: the tags'
characters, and breaking before cursor movement)**

An example, a DIRECTORY at the prompt:

```
# 4 WAIT INPUT
: $<SP>
# 5 TYPE "DIRECTORY *.COM"
| DIRECTORY *.COM
|
| Directory SYS$SYSROOT:[SYSMGR]
|
| LOGIN.COM;1         SYSTARTUP_VMS.COM;1
|
| Total of 2 files.
: $<SP>
# 6 WAIT INPUT
```

And part of an editor's redraw:

```
: <ESC>[1;24r
: <ESC>[24;1H<ESC>[7m Buffer: MAIN<ESC>[m
: <ESC>[K
: <ESC>[1;1HThe first line of the file
```

A script event is placed exactly where it happened in the output
stream. *(Changed in subtask 7: a WAIT is noted where it was met, after
the output up to the end of its match, or after all the output taken; see
the log.)* When keys are typed while output is still arriving, the `#`
line falls in the middle of that output. A capture is the same from run
to run only if the script waits with WAIT INPUT (or WAIT END) before
each event that matters (Decision 9). The user's guide will say so.

**5. The screen's picture.** `SCREEN` (and the failure of a `WAIT
SCREEN` or `EXPECT SCREEN`) writes the screen into the capture as `#`
lines:

```
# SCREEN 80x24, cursor 3,1, keypad application, cursor keys application
#    1 |The first line of the file                                       ...|
#    2 |[EOB]                                                            ...|
#  ...
#   24 | Buffer: MAIN                                                    ...|
#      reverse: row 24, columns 1-80
```

Each row is shown in full between bars, so its trailing blanks can be
seen. The special graphics set's line drawing is shown as Unicode box
characters. Attributes (bold, underline, blink, reverse) are listed as
runs under the rows. Double-width rows are marked. The picture is for
people: it is not decoded, and tests read the screen through the API.

**6. Named keys.** `KEY` takes the VT100 keyboard's names, with the
codes the VT100 User Guide gives for each mode:

- RETURN, LINEFEED, TAB, BACKSPACE, DELETE, ESCAPE, SPACE, and BREAK
  (a line break, where the Terminal has one; otherwise refused);
- CTRL/A to CTRL/Z, CTRL/[, CTRL/\, CTRL/], CTRL/^, and CTRL/_;
- UP, DOWN, RIGHT, and LEFT, which send `ESC [ x` or `ESC O x` by the
  screen's DECCKM;
- PF1 to PF4, KP0 to KP9, KPMINUS, KPCOMMA, KPPERIOD, and ENTER, which
  send digits, `-`, `,`, `.`, and CR, or `ESC O x`, by DECKPAM/DECKPNM.
  PF1 to PF4 always send `ESC O P` to `ESC O S`. In VT52 mode every key
  sends its VT52 code;
- `*n` repeats a key n times: `KEY DOWN*5`.

The LK201's keys (FIND, INSERT, REMOVE, SELECT, PREV, NEXT, F6 to F20,
HELP, DO), which a VT220 sends as `ESC [ n ~`, are included too, since
EDT has meanings for them, although the virtual terminal is a VT100.
EDT's own names (GOLD for PF1, and the rest) belong to the EDT phase.

**7. The screen model's scope** (`internal/vtscreen`). It covers the
VT100 as Chapter 3 describes it, in ANSI mode:

- the control characters (BS, HT, LF, VT, FF, CR, SO, SI, CAN, SUB,
  ESC; NUL and DEL ignored; BEL counted);
- CUU, CUD, CUF, CUB, CUP, HVP, IND, RI, NEL, DECSC, DECRC, HTS, TBC,
  ED, EL, DECSTBM (with scrolling within the region), SGR (bold,
  underline, blink, reverse), SM/RM (LNM), DECSET/DECRST (DECCKM,
  DECANM, DECCOLM, DECSCNM, DECOM, DECAWM, DECARM, DECINLM), DECKPAM,
  DECKPNM, DECALN, RIS, SCS with the special graphics set, and
  DECDHL/DECDWL/DECSWL;
- the replies: DA (`ESC [ ? 1 ; 2 c`), DECID (`ESC Z`), DSR 5
  (`ESC [ 0 n`), and DSR 6 (CPR). The engine types each reply into the
  line as the terminal's own keys, as a real VT100 does. It doesn't
  appear among the script's events, but the capture notes it;
- VT52 mode only as far as DECANM's switch and the VT52 cursor and
  keypad codes, since EDT supports VT52s;
- 132 columns (DECCOLM clears the screen, as on a VT100).

Its behavior follows the User Guide, and the tests' expected screens
are worked out by hand from it, never copied from a run. Where the
guide leaves a point open (for example, the pending-wrap state at the
last column, which a VT100 has and the guide describes only briefly),
the choice is logged as unconfirmed in the progress log. The ESC [ 18 t
family, ISO 6429 sequences beyond the VT100's, and colour are out of
scope.

**8. The engine's interface to a session.**

```go
// A Terminal is the far end of a session the engine types at.
type Terminal interface {
	Feed(keys []byte)          // type keys at the line
	Output() []byte            // everything the line has been sent so far
	Changed() <-chan struct{}  // signals that Output may have grown or the state changed
	WaitingForInput() bool     // a read armed, output drained, machine idle (false if unknown)
	Ended() bool               // the session is over
	HangUp()
}
```

`termscript.Session` holds the state: the mark, the groups, the screen
model fed from `Output`, the capture writer, and the settings. Each
statement is one of its methods: `Send`, `Type`, `Key`, `Wait`,
`WaitMatch`, `WaitScreen`, `WaitInput`, `WaitQuiet`, `WaitEnd`,
`ExpectScreen`, `ExpectCursor`, `Screen`, `Say`, `Note`, `Pause`,
`Sleep`, and `Capture`. `Script.Run` is a loop that calls those methods
in turn. The command line and Go tests therefore use the same code, and
a Go test can call the methods directly. `Changed` replaces
`RunConsole`'s polling every millisecond. A `VirtualLine` already has a
condition variable for its changes.

**9. "The session is waiting for input"** is what `WAIT INPUT` tests,
and it is what makes a capture repeatable. It holds when the line's
Terminal has a read armed (`Terminal.ReadArmed`), its output queue has
drained, and no process wants the CPU. multitest's Run uses the same
test before typing. cmd/govax's console runs `RunDriven` on its own
goroutine, so the idle half of the test needs a signal from the machine
that the engine can read safely from another goroutine. Subtask 6 finds
it, or adds it, in the place where the system loop already decides to
wait for host events. A Terminal that can't know this (a host
pseudo-terminal, Decision 12) always answers false, and its scripts use
`WAIT QUIET` or text.

**10. Go tests.** multitest gets `(*System).RunScript(src string)
*termscript.Result` for the console's line (Options.DrivenConsole) and
`(*Line).RunScript` for a user's line, both with the same deterministic
pacing as Run. It also gets `(*System).Drive(func(*termscript.Session)
error)`, where a test calls the steps itself:

```go
func TestShowTerminalScripted(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true})
	r := s.RunScript(`
		WAIT INPUT
		TYPE "SHOW TERMINAL"
		WAIT "Device_Type: VT100"
		WAIT INPUT
		TYPE "LOGOUT"
		WAIT END
	`)

	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}
}
```

A `Result` holds the failures (each with its line and reason), the
capture's text, the raw output, and the final screen. `termscript` adds
`CompareCapture(t, got, wantFile)`, which reports the first differing
line with its neighbours. An expected capture in `testdata/` follows
the repository's rule for oracles: it is worked out or checked by hand,
or comes from VMS, never copied from a govax run unchecked. Because
`*.out` is gitignored, committed expected captures use the type
`.capture`.

**11. The command line.** `--script FILE` runs the script, and
`--script-output FILE` names the capture (by default FILE with its type
replaced by `.out`, or `.out` added if it has none). Both are ordinary
host paths.

- The console's line is a `DrivenVirtualLine` (`vt100`, 80 × 24) in
  place of the host terminal. Its key handlers are bound as `bind` binds
  hostKeyLine's, and process 1's loop is `RunDriven`, so the session
  is the one a person at a terminal gets: the same login, the same
  `--user`, the same clock default (the host's).
- The script starts when the console starts. The capture holds
  everything from the boot's first byte (use `CAPTURE OFF` to leave
  some out).
- **The operator's view.** When standard output is a terminal, the
  session's output is copied to it unchanged, so the operator watches
  the session, full-screen drawing and all, on a real terminal. SAY and
  PAUSE texts, and failures, are written to standard error, each on a
  line of its own. When standard output isn't a terminal (a pipe, a CI
  log), the session's output isn't copied. Only the SAY texts, the
  failures, and the closing SCRIPTEND line are written. Standard input
  is not given to the session. At a terminal it is raw, and Ctrl/C
  stops the script (noted in the capture as stopped by the operator),
  and Return answers a PAUSE.
- **The end.** When the script ends with the session still running,
  govax hangs the line up, which ends the session as a modem's drop
  would, and dismounts the volumes as at any end. When the session ends
  before the script does, the next statement that needs it fails.
- **Exit status.** 0 when nothing failed, and 1 when a WAIT or EXPECT
  failed, the operator stopped the script, or the session ended early.
  A syntax error exits with 1 before booting. `--time-limit` still
  bounds the programs the session runs.
- `--script` with `--multiuser` or a one-shot command is refused with
  SCRIPTOPT. Scripting a multiuser system's logins is a later candidate
  (from the command line, since multitest already does it for tests).
- `--script` and `--script-output` go into the CLI's options and
  `USERS-GUIDE.md`'s command-line chapter. They are not configuration
  keys, so `configKeys` is unchanged.

**12. A host program as the terminal.** `termscript` gets a Terminal
over `internal/hostpty`. The command `govax script --command "vax
vax.ini" FILE` runs a script against any program on a host
pseudo-terminal, simh included, with the same notation, capture, and
screen. WAIT INPUT isn't available there. This is the last subtask
(13): it lets the EDT phase run one script against VMS's EDT on simh
and govax's EDT on govax and compare the two screens. The author's
memory note "scripted simh probes whenever practical" points the same
way. If the EDT phase needs it sooner, it can be brought forward. **(to
confirm: in this phase, or the EDT phase's first subtask)**

**13. Documentation.** A user's chapter goes in `USERS-GUIDE.md`
("Scripted sessions"): the options, the grammar, the notation, the
capture's tags, the key names, determinism and WAIT INPUT, and two
worked examples whose output was run on govax. The developer's view
goes in `termscript`'s and `vtscreen`'s `doc.go` files: how a byte
travels from the line to the capture and the screen, how a key name
becomes bytes, how to add a statement (a method on Session, a row in
the parser's table, a test, the user's guide), and how to add an
escape sequence to the screen model. CLAUDE.md's architecture map gets
both packages.

## Part C — subtasks

1. **The survey and plan** (this doc; done 2026-12-11), with the VT100
   references fetched into the VMS documents folder.
2. **The key notation** (`termscript/notation.go`) (done 2026-12-11). Encode and decode
   strings in the script's form; write output in the capture's form,
   with its tags, its breaks, and `<SP>`; decode a capture back to
   bytes. Tests: a table of cases worked by hand, every byte value,
   the round trip, and a fuzz test of `DecodeCapture(Encode(b)) == b`.
3. **The screen model** (`internal/vtscreen`) (done 2026-12-11). The parser (a state
   machine for ESC and CSI sequences, with parameters, intermediates,
   and private markers), the grid of cells with attributes and
   character sets, the modes, the scrolling region, the tab stops, and
   the replies. Each sequence's tests are worked from Chapter 3's text,
   citing the section. Add the picture's rendering (Decision 5).
4. **The key encoder** (`vtscreen/keys.go`) (done 2026-12-11). The names in Decision 6
   with their codes in each mode, from the guide's tables, with a test
   for each name in each mode.
5. **The grammar and the interpreter** (`termscript`) (done 2026-12-11). The parser
   (statements as a table: keyword, argument shapes, method), its
   errors with line numbers and the SCRIPTSYNTAX text, `Session` and
   its methods over the Terminal interface, the mark, the groups, the
   timeouts, SET FAILURE, CAPTURE OFF/ON, and `Result`. Tested against
   a fake Terminal that plays back canned output on cue, so the tests
   run in milliseconds and need no machine.
6. **Waiting for input** (done 2026-12-11). The idle signal of Decision 9, safe from
   another goroutine, and a Terminal implementation over a
   `DrivenVirtualLine` and its Terminal (in `console` or `corevms`, to
   be chosen in the subtask, so that cmd/govax and multitest share it).
   Tested by a console test that types at a prompt while a program is
   still writing, and checks that `WAIT INPUT` holds only after the
   output ends.
7. **multitest's API** (done 2026-12-11): `RunScript`, `Line.RunScript`, `Drive`,
   `CompareCapture`, and RunConsole rewritten over the engine if that
   proves simpler. Each gets its tests, one of them in system mode
   (`TestSystemMode`).
8. **The command line** (done 2026-12-11): `--script` and `--script-output`, the virtual
   console line in `run`, the operator's view (output copied when
   standard output is a terminal, SAY and failures on standard error,
   Ctrl/C, PAUSE), the end and the exit status, the refusals, and the
   messages (A.5). Tested end to end in `cmd/govax` with a script
   against a scratch system volume.
9. **A full-screen check before EDT exists** (done 2026-12-11). A small MACRO program in
   `testdata/script165` draws a screen with the sequences EDT uses
   (scrolling region, cursor addressing, reverse video, application
   keypad) and echoes the keypad keys it reads with `$QIO`. A script
   drives it with `KEY`, and checks the screen with `EXPECT SCREEN` and
   `EXPECT CURSOR`. The expected screens are worked out by hand. This
   is the end-to-end test of the screen model, the key encoder, and the
   engine together, and it is where gaps in the terminal driver
   (escape-sequence terminators, no-echo reads) show up before EDT
   needs them. A gap found there is fixed in this phase.
10. **The examples** (done 2026-12-11): `testdata/script165/` gets a README and two
    scripts for users (a DCL session, and the full-screen program),
    with their expected captures (`.capture`), checked line by line by
    hand.
11. **Documentation** (Decision 13; done 2026-12-11): USERS-GUIDE.md's chapter, the two
    doc.go files, CLAUDE.md's map, and PLAN.md's summary.
12. **The author's hands-on check** (done 2026-12-11; the checklist and its results are in the log). A checklist for the author: run an
    example at a real terminal and watch it, press Ctrl/C partway, answer
    a PAUSE, pipe the run to a file and check the exit status, and
    open a capture in an editor. The results go in the log.
13. **A host program as the terminal** (Decision 12; done 2026-12-11, its run against simh in subtask 12's results): `govax script
    --command`, over `internal/hostpty`; checked by running
    `testdata/tt143`'s keys from a script against simh, and comparing
    with `vax/tt143.raw` by `DecodeCapture`.

## Progress log

### 2026-12-11

- Planned from the author's request. The survey read ttprobe.py and its
  two probes, multitest's Lines and `RunConsole`, the driven terminal
  and `ReadArmed`, cmd/govax's console setup, `hostpty`, and the EDT
  Reference Manual's chapter 1. With the author's leave, DEC's *VT100
  User Guide* (EK-VT100-UG-002, scanned, from bitsavers), vt100.net's
  transcription of its third edition (as plain text), and the VT100
  Programming Reference Card (PDF and text) were fetched into
  `~/Documents/Technical Doc/VMS/` (A.1).
- The author confirmed Part B as written, the three decisions marked
  (to confirm) included: no control flow (2), the capture's tags and
  breaks (4), and the simh terminal as this phase's last subtask (12).
- **Subtask 2, the key notation.** `internal/termscript` begun, as a
  leaf with no imports from govax: `doc.go` (the notation and the
  capture, for a reader new to both), `notation.go`, and `capture.go`.
  - `EncodeString` and `DecodeString` (and `CheckString`, which accepts
    any `<$1>` to `<$9>` so a script can be checked before the run). A
    bad name is a `NotationError` with its offset and a reason in the
    style of a REASON line, for subtask 5's SCRIPTSYNTAX.
  - `CaptureWriter` takes output in pieces of any size and holds a CR
    until it knows whether an LF follows, and an escape sequence until
    its final character says whether it moves the cursor. `Event`
    writes `#` lines exactly where they come, ending the line in
    progress (with a pending CR written as `<CR>`, and an unfinished
    sequence as it stands). `DecodeCapture` gives back the bytes.
  - Escape sequences are recognized by ANSI X3.64's forms as the VT100
    User Guide's chapter 3 gives them. A control sequence is ESC `[` or
    the 8-bit CSI, parameters 0x30–0x3F, intermediates 0x20–0x2F, and a
    final 0x40–0x7E. An escape sequence is ESC, intermediates, and a
    final 0x30–0x7E. Any other byte in the middle (BS, CAN, a second
    ESC) ends the sequence unfinished: the capture writes what it had as
    plain notation and takes the byte afresh. The VT100 itself executes
    a control character inside a sequence and carries on. That
    difference doesn't matter to the capture, which only decides where
    to break a line and loses nothing either way. The screen model
    (subtask 3) follows the guide.
  - Choices the decision didn't spell out: `<^a>` (lowercase) is
    accepted as `<^A>`; `<^?>` is DEL; `<SP>` is accepted anywhere in a
    string; DECALN (`ESC # 8`) doesn't break a line, since its
    intermediate makes it a different sequence from DECRC (`ESC 8`); an
    empty `|` line is the tag alone, so a capture has no trailing
    blanks anywhere.
  - Tests: every byte's token, strings both ways, the errors and their
    offsets, 13 capture cases worked by hand (the phase doc's two
    examples among them), each run whole and a byte at a time and
    decoded back, the width break, and `DecodeCapture`'s refusals. Two
    fuzz tests: the string round trip, and the capture's round trip with
    the output cut into writes and events at the fuzzer's points (4.7
    million inputs in a minute, none failing), checking also that no
    line ends in a blank.

- **Subtask 3, the screen model.** `internal/vtscreen`, a leaf:
  `doc.go`, `charset.go` (SCS's sets and table 3-9 as Unicode
  characters), `screen.go` (the grid, the cursor, the modes, scrolling,
  erasing, and the API), `parse.go` (the state machine and each
  sequence), and `picture.go` (Decision 5's picture).
  - The API counts lines and columns from 1, as the guide does:
    `Write`, `TakeReplies`, `Size`, `Cursor`, `Modes`, `Margins`,
    `LEDs`, `Bells`, `LineSize`, `Cell`, `Row`, `Text`, `Contains`, and
    `Picture`. A cell holds the character as shown, so the special
    graphics set's corners read as `┌` and the UK set's "#" as `£`, and
    `WAIT SCREEN` compares plain strings.
  - Choices the guide leaves open, all **unconfirmed** (no probe; a
    real VT100 or a VT100 emulator's documentation could settle them):
    1. The power-up state, which on a VT100 comes from SET-UP: ANSI
       mode, autowrap on, auto repeat on, jump scrolling, a dark screen,
       new line mode off, and a tab stop every eight columns (9, 17,
       ...), as a VMS user's VT100 was usually set.
    2. Autowrap. The guide says only that the 81st character goes to the
       next line. The model writes the 80th in the last column and keeps
       the cursor there with a wrap pending, so the 81st wraps (scrolling
       on the bottom margin). Any cursor movement or control character
       that moves the cursor cancels the pending wrap, and so does
       resetting DECAWM.
    3. CUU and CUD stop at a margin of the scrolling region when they
       would cross it, and at the screen's edge from beyond the region.
       An LF on the last line, below the region, does nothing.
    4. A DECSTBM whose top isn't above its bottom is ignored completely,
       and the cursor doesn't go home.
    5. DECCOLM clears the screen, resets the margins, and homes the
       cursor every time it is received, even at the same width. The
       guide's DECCOLM entry gives only the width.
    6. DECRC with nothing saved: home, with the power-up rendition and
       character sets.
    7. CAN and SUB show the error character (the checkerboard) whether
       or not a sequence was in progress. That is table 3-10's literal
       reading ("It also causes the error character to be displayed").
    8. SCS's alternate ROM sets (1 and 2) are taken as the standard set
       and the special graphics set.
    9. DECTST (`ESC [ 2 ; Ps y`) resets the terminal, whatever the
       tests. DECALN fills the screen and changes nothing else.
    10. Beyond the VT100: the 8-bit CSI, IND, NEL, HTS, and RI act as
        their ESC forms, other C1 controls are ignored, and 0xA0–0xFF
        are shown as Latin-1 (DEC's later terminals' multinational set,
        nearly). A real VT100 has 7-bit sets only.
    11. Moving up or down onto a double-width or double-height line puts
        a cursor past its right margin at the margin, as DECDWL itself
        does. The fuzz test found that the guide is silent here; its
        input is kept in `testdata/fuzz/FuzzScreen` as a seed.
    12. The answers: DA and DECID give `ESC [ ? 1 ; 2 c` (AVO), DSR 5
        gives "ready", and DECREPTPARM reports no parity, 8 bits, 9600
        baud each way, multiplier 16, no STP switches. The VT52 identify
        answer is the guide's `ESC / Z`.
    13. A parameter is capped at 16383. A control sequence with an
        intermediate, a colon, a marker other than "?", or a marker after
        a parameter is read to its end and ignored, as is any sequence a
        VT100 doesn't have.
  - Tests (22 functions): power-up, autowrap with and without DECAWM,
    the control characters, scrolling and the region, the cursor
    movements and their stops, origin mode with CPR, ED and EL, the tab
    stops, SGR, the character sets, DECSC/DECRC, the replies, the modes,
    DECCOLM, embedded controls (CAN, SUB, a second ESC), the ignored
    sequences, the line sizes, DECALN and RIS, DECLL, VT52 mode, the
    8-bit bytes, and the picture. Each test's expected screen was worked
    out by hand from chapter 3. Four of those hand workings were wrong
    the first time (the expected text, not the model); all were found by
    checking each case again before the first run. To show the tests can
    fail, two deliberate breaks of the model (the tab stops, and CUU's
    limit) were each caught by the tests expected. `FuzzScreen` checks
    that no input panics, puts the cursor off the screen or past its
    line's width, or breaks the margins: about two minutes without a
    failure after the fix in item 11.

- **Subtask 4, the key encoder.** `vtscreen/keys.go`: `KeyCode(name,
  modes)`, `(*Screen).Key(name)` with the screen's present modes,
  `IsKey`, `KeyNames` (86 names, for the parser and the user's guide),
  and `ParseKeyRepeat` for KEY's `*n`. Names are case-blind. BREAK gives
  `ErrBreak`, since it is a line condition, not a character; a name that
  isn't a key gives a `KeyError`. The codes are tables 3-4 to 3-8.
  Choices, **unconfirmed**:
  1. The DECCKM entry says cursor key mode "is only effective when the
     terminal is in keypad application mode" and ANSI mode. The encoder
     follows that literally: DECCKM without DECKPAM still sends
     `ESC [ x`. EDT sets both, so the EDT phase isn't affected; a probe
     on a real VT100 could settle it (later DEC terminals make DECCKM
     independent of the keypad).
  2. ENTER in numeric keypad mode is "same as RETURN key", so it sends
     CR LF in new line mode as RETURN does.
  3. CTRL/SPACE and CTRL/@ send NUL; CTRL/~ and CTRL/^ send RS; CTRL/?
     and CTRL/_ send US (table 3-5 gives `~` and `?`, the VT100's own
     keys; `^` and `_` are ASCII's pairing, which Decision 6 names).
  4. The LK201's keys send ESC [ n ~ in every mode, VT52 mode included,
     although a VT220 in VT52 mode sends nothing for them.
  5. NO SCROLL, which sends XOFF and XON in turn, isn't a key name; a
     script types CTRL/S and CTRL/Q.

  Tests (9 functions): each name in each mode it depends on (table 3-4
  in five modes; table 3-6 in VT52, reset, DECCKM without DECKPAM, and
  set; tables 3-7 and 3-8 in all four combinations; PF1 to PF4; every
  CTRL key in both cases; the LK201 keys in three modes), the refusals,
  the name list, a Screen's Key following the modes its output sets,
  and the repeat count. Making DECCKM count without DECKPAM failed the
  tests expected.

- **Subtask 5, the grammar and the interpreter.** `termscript`:
  `terminal.go` (Decision 8's `Terminal`, and `Breaker` for a line with
  a BREAK), `script.go` (the lexer, the statement table, `Parse`,
  `SyntaxError`, `Keywords`), and `session.go` (`Session`, its methods,
  `Options`, `Operator`, `Failure`, `Result`, and `Script.Run`).
  - The statement table has a row per statement: its words, its
    positional arguments (string, regular expression, number, count, key
    names), its qualifiers (TIMEOUT, ROW), and a function calling the
    Session method. Parse picks the row matching the most leading words.
    A line that starts a statement but doesn't finish it says what may
    follow (`SET FAILURE must be followed by CONTINUE or STOP`). A
    `SyntaxError`'s text is SCRIPTSYNTAX's, and its `Reason` the REASON
    line; cmd/govax (subtask 8) writes them as messages, since the
    package imports nothing of govax's message machinery.
  - The engine takes output a byte at a time into the screen and the
    capture, so a reply to DA or DSR is typed at the line, and noted in
    the capture (`# the terminal answers <ESC>[?1;2c`), right after the
    request. Each statement is noted as `# line text`, the text as
    written. A method a Go test calls directly describes itself, with no
    line. A WAIT waits on `Changed`, looking again every 10 ms
    (`PollInterval`) in case a Terminal misses a signal.
  - Choices the decisions left open: a stop by the operator is a Failure
    ("stopped by the operator") as well as `Result.Stopped`, so
    SCRIPTEND's count and the exit status need no special case; `WAIT
    QUIET` counts from the later of the last output and the last keys
    typed, so keys whose echo hasn't come yet don't count as quiet;
    `WAIT SCREEN` doesn't fail early when the session ends (the screen
    still stands), while `WAIT "text"`, `WAIT MATCH`, and `WAIT INPUT`
    do; a key delay types an escape sequence whole, and also the
    keypad's `ESC O x`, `SS3 x`, and VT52 `ESC ? x`, which the
    capture's escape-sequence rule alone would cut after the `O`;
    `TYPE`'s RETURN is the screen's RETURN key (CR LF in new line mode);
    `KEY` looks up each key's modes before the statement types any of
    them, so a mode the program sets in answer to one key affects the
    next statement's keys, not the same statement's; KEY's `*n` is
    capped at 1000 and a ROW or cursor position at 1000, to catch slips.
  - Tests (18 functions, all on a fake Terminal that plays canned output
    on cue, in about 0.2 s): every statement parsed, 33 syntax errors
    with their reasons, CR LF line ends, the keyword list; a dialog's
    whole capture worked by hand and decoded back; the mark (an old
    prompt not satisfying a wait, matches moving the mark); WAIT MATCH's
    groups in a later SEND; timeouts with SET FAILURE CONTINUE and STOP;
    WAIT SCREEN over text drawn in pieces, EXPECT SCREEN, EXPECT CURSOR,
    and a failure's picture; KEY following the modes the program's
    output set; BREAK with and without a Breaker; DA and CPR replies;
    CAPTURE OFF and ON; the session's end; SAY, PAUSE, and the
    operator's stop; WAIT QUIET; the key delay; and direct calls. Run
    five times under the race detector without a failure. Not setting
    the mark when keys are typed failed TestWaitMark, as expected.

- **Subtask 6, waiting for input.** The Terminal goes in `corevms`
  (`scriptterm.go`, `ScriptTerminal`), which cmd/govax and multitest
  both import. It has termscript's Terminal methods without importing
  termscript, so corevms gains no import; multitest's test asserts that
  it satisfies the interface.
  - **The idle signal.** The machine's waits for the host come down to
    three places in corevms: `idleWait` (the idle loop on the host's
    clock, process 1's prompt through `HostIdle`, the system loop, and a
    frozen read), `hostWait` (a wait for the host's time on the
    instruction-count clock), and `waitForTerminalInput` (a wait for a
    key on that clock). Each now calls `markIdle`, which sets an atomic
    flag for the wait's length and calls an optional notification.
    `System.Idle` reads the flag from any goroutine, and
    `SetIdleNotify` sets the notification. The flag can be false for a
    moment between two of the idle loop's waits, which only delays a
    WAIT INPUT by a poll. It is never true while a process runs. Waits
    that aren't idle (a command's offloaded host work, DCL's WAIT
    command, a write waiting for its queue) go through `HostIdle` with
    a wait function of their own, not `idleWait`, so they aren't marked.
    A wait inside `cpu.Engine.IdleUntil` (a timer due on the
    instruction-count clock) isn't marked either; a program reading
    the terminal with a timer pending on that clock would only be seen
    as waiting between timers. Noted for the EDT phase.
  - `WaitingForInput` is `Terminal.ReadArmed`, the new
    `Terminal.OutputDrained` (queue empty, drain not running, no write
    held for a read; it doesn't wait as `DrivenVirtualLine.Output`
    does), and `System.Idle`, all three.
  - `Output` is the new `VirtualLine.OutputBytes`, the line's own slice
    without a copy and without waiting for the queue to drain, so a long
    burst of output doesn't hold up a script's timeouts.
    `VirtualLine.SetNotify` is called after each write to the line and
    at its hang-up. `Changed` is a channel the line's notification, the
    idle notification, `SetTerminal`, and `End` close. `End` is for the
    console, whose reading loop returns at LOGOUT without the line
    hanging up.
  - Test (`multitest/scriptterm_test.go`): on the driven console, a
    command procedure writes 1000 lines, and a second command is typed
    ahead once the tenth line has come. `WaitingForInput` is false
    while the procedure writes. When WAIT INPUT holds, the output ends
    with the second command's output and the prompt, and hasn't grown
    200 ms later. With `ReadArmed` alone in place of the three
    conditions, the test failed in 2 of 10 runs, the prompt not yet
    sent. With them, it passed 20 times in a row and 3 times under the
    race detector. corevms's, multitest's, dclshell's, and console's suites pass.

- **Subtask 7, multitest's API** (`multitest/script.go`).
  - `System.RunScript(src)` and `System.Drive(steps)` drive the console's
    line (Options.DrivenConsole): the console's reading loop runs on the
    test's goroutine, the script on its own, as under cmd/govax. A script
    that ends with the session going hangs the line up, which ends the
    loop, as `--script` will. `Line.RunScript` and `Line.Drive` drive a
    user's line while the machine runs on the test's goroutine: by
    lending process 1's CPU and waiting in `HostIdle` with `IdleWait`
    (marked idle) when every process waits, or with the system loop
    (`RunUntil`) in system mode. They leave the session as the script
    leaves it, so a second script can go on from the first
    (`TestLineScriptsInTurn`). The other Lines' scripts are typed
    meanwhile as Run types them. The System's budget hangs the line up
    if a script stalls. A syntax error fails the test. An error a Drive
    function returns that isn't the Session's own becomes a failure,
    through the new `Session.Fail`, which a Go test can also call for
    its own checks.
  - `CompareCapture` is in two parts: `termscript.CompareCapture(got,
    want)`, which returns an error naming the first line that differs
    and showing three lines on each side, and imports no `testing`, so
    govax's binary carries none; and `multitest.CompareCapture(t, got,
    wantFile)`, which reads the file and fails the test.
    `GOVAX_SHOW_CAPTURE=1` logs the whole capture, for a person checking
    a new expected capture by hand. corevms's `TestNoUncheckedHostAccess`
    lists its read of the file as test support.
  - `RunConsole` isn't rewritten over the engine: its tests pass as they
    are, and rewriting it would gain nothing.
  - **Two fixes to the engine, found by the first captures of a real
    session.** (1) A WAIT was noted where it began. After a TYPE, the
    echo comes back on the driver's drain goroutine, so the note fell
    before or after it as the host ran its goroutines, and the capture
    varied from run to run even with WAIT INPUT before each command. A
    WAIT is now noted where it was met: after the output up to the end
    of its match (WAIT "text", WAIT MATCH) or after all the output taken
    (the others). The engine now takes output into the screen at once
    and writes it into the capture only up to where the next note goes
    (`flushTo`); a reply's note waits with its offset until the capture
    reaches it. With WAIT INPUT before each command, the whole capture is
    the same from run to run. Decision 4 is marked. (2) WAIT INPUT
    looked at `WaitingForInput` after taking the output, so output that
    drained in between was missing from the capture before the note and
    from the screen. When a wait is met, the output is now taken again.
    Also, `Script.Run` writes its first event before taking any output, so
    a capture always opens with it, and `ScriptTerminal.End` waits for
    the terminal's queue to drain, so the console's echo of LOGOUT is on
    the line before WAIT END is met.
  - Tests (`multitest/script_test.go`): Decision 10's SHOW TERMINAL
    example at the console; a script ending with the session going (the
    line hung up, the failed WAIT in the Result); a Line's script with
    LOGOUT; two scripts in turn on one Line; Drive reading the screen
    model after DCL draws with cursor addressing (row 5, column 10) and
    `ExpectCursor`; and `TestCompareCaptureFile`, a console dialog with
    CAPTURE OFF/ON compared with `testdata/script165/compare.capture`.
    That capture was worked by hand before the first run, and matched
    once the two fixes were made (its README shows the working). A
    changed line is caught. The Line tests run in system mode too
    (`TestSystemMode`, and 5 runs with `GOVAX_MULTITEST_SYSTEM=1`). The
    script tests passed 30 runs in a row and 2 under the race detector.
    multitest's, termscript's, and corevms's suites pass.

- **Subtask 8, the command line** (`cmd/govax/script.go`).
  - `govax --script FILE [--script-output FILE]` boots as usual, but
    with the console on a virtual VT100 (`corevms.DrivenVirtualLine`)
    and a terminal output over it, so the capture holds every byte from
    the boot's first. The capture is `FILE` with its type replaced by
    `.out` unless `--script-output` names one (`TestDefaultCaptureName`).
    The script is parsed before anything boots; the `ScriptTerminal` is
    attached once the console has booted, just before the reading loop
    runs, and the script runs on a goroutine of its own.
  - The operator: when standard output is a terminal, the session's
    output is copied to it unchanged, SAY, PAUSE, and the failures go to
    standard error, standard input is raw, Ctrl/C stops the script (an
    operator stop, a failure), and Return answers a PAUSE. Otherwise only
    the SAY texts, the failures, and SCRIPTEND go to standard output.
  - The messages (A.5): `%GOVAX-F-SCRIPTSYNTAX` with its reason,
    `%GOVAX-E-SCRIPTFAIL` for each failure, `%GOVAX-F-SCRIPTOPT` for
    `--script` with `--multiuser` or with a command or a subcommand,
    and `%GOVAX-I-SCRIPTEND, script NAME ended, N failures`. A script
    that can't be read, and `--script-output` without `--script`, are
    refused with govax's usual option errors. The exit status is 0 when
    nothing failed and 1 otherwise. USERS-GUIDE.md's global options and
    exit statuses list them.
  - One engine fix: WAIT SCREEN waited out its timeout after the
    session ended; it now fails as soon as the session ends, as the
    other waits do.
  - Tests (`cmd/govax/script_test.go`), against a scratch system volume:
    a script that runs and its capture and messages; one that fails (exit
    status 1, SCRIPTFAIL); one ending with the session going; a syntax
    error before the boot; and the refusals.

- **Subtask 9, the full-screen check** (`testdata/script165/keypad.mar`,
  `keypad.script`, multitest's `TestKeypadScript`).
  - KEYPAD.MAR sets the cursor keys and the keypad to application mode
    (`ESC [?1h`, `ESC =`), clears the screen, writes a title on line 1
    and a reverse-video status line on line 24, sets the scrolling region
    to lines 2 to 23, and homes the cursor in it. It reads one key at a
    time with `IO$_READVBLK!IO$M_NOECHO!IO$M_ESCAPE`, so an escape
    sequence ends the read and is the data, and writes `KEY c` for the
    sequence's last character (`KEY ^x` for a control character), with
    CR LF. PF4 resets the modes and the region and exits.
  - keypad.script assembles, links, and runs it at the driven console,
    then sends single keys (keypad 7, Up, Ctrl/Z, ENTER), the twelve
    keypad keys in one KEY (filling the region to line 17), six more to
    scroll the region (the title and status line untouched), keypad 5
    three times with a repeat count, and PF4, checking each screen with
    EXPECT SCREEN and EXPECT CURSOR, every expectation worked out by hand
    before the first run (the README shows the working). The screen at
    the end is in the capture by SCREEN.
  - No gap in the terminal driver showed up: the no-echo escape reads,
    the application-mode sequences, and the scrolling region all
    matched the hand working on the first run that reached them. That
    first run stopped earlier, at MACRO's own errors in the program
    (ALIGNXCEED, from a PSECT aligned to less than a .ALIGN in it, and
    BRDESTRANG, two byte branches out of range), which the capture showed
    in full; the program was fixed, not the tools. A wrong expected
    cursor fails the test at its line ("the cursor is at 23,1, not
    22,1").

- **Subtask 10, the examples** (`testdata/script165/session.script`,
  `fullscreen.script`, their `.capture` files, and cmd/govax's
  `TestScriptExamples`).
  - `session.script`: a DCL session (a symbol, F$LENGTH, line recall
    with Up and editing with Delete, WAIT MATCH and `<$1>`, an unknown
    command). `fullscreen.script`: KEYPAD from host files (`MACRO
    "./keypad.mar"`, LINK, RUN), four keys, SCREEN, and PF4. Both
    begin with CAPTURE OFF and turn the capture on at DCL's first
    prompt, leaving out the boot, which changes with govax's version
    and the date.
  - Both captures were worked out by hand before the first run, from
    the capture's rules, ttline's echo table (Up's `<STX><CR>`, then the
    row erased and the line rewritten; Delete's BS SPACE BS), and
    KEYPAD.MAR's bytes. The README shows the working. Each matched its
    first run but for the count of bytes left out, which can't be worked
    out by hand. That count is the one line `TestScriptExamples` reads as
    any count; the test runs each example as the README says to, from a
    copy of the directory by the script's name, against a scratch system
    volume. A changed line is caught.
  - **One fix to the engine.** CAPTURE OFF took the output first, as
    every statement does, so as a script's first statement under
    `--script`, where the script starts while the console boots, it let
    in however much of the boot had come by then. It now leaves out all
    output not yet taken. After a WAIT INPUT that changes nothing.
    termscript's `TestCaptureOffFirst` fails without the fix.

- **Subtask 11, the documentation.**
  - USERS-GUIDE.md's "Scripted sessions" is a section of chapter 3, the
    command line, after "Line editing", not a chapter of its own: a new
    chapter would renumber chapters 12 to 14 and the links to them. It
    covers running a script (the capture, the operator's view, Ctrl/C
    and PAUSE, the messages, the exit status), the statements' table,
    the key notation, the key names, the capture's tags, captures that
    repeat (WAIT INPUT, and CAPTURE OFF first to leave out the boot), and
    a full-screen program with SCREEN's picture. Its examples are the two
    in `testdata/script165`, quoted from the captures they make, and the
    failure messages are cmd/govax's tests'. `--script`'s row in the
    global options links to it.
  - termscript's doc.go gained a byte's way from the line to the capture
    (Pump, the screen, the capture written behind up to the next event),
    waiting (the mark, WAIT INPUT's three conditions, the output taken
    again once a wait is met), the Terminals, and adding a statement.
    vtscreen's gained how a key name becomes bytes and adding a key, and
    adding an escape sequence (parse.go's dispatch, screen.go, a
    hand-worked test, termscript's `movesCursor`).
  - CLAUDE.md: both packages in the map (under testing support, beside
    multitest), and Phase 165 in the overview, in progress. PLAN.md: the
    phase's summary.

- **Subtask 13, a host program as the terminal.**
  - `termscript.HostTerminal` (`host.go`), over `internal/hostpty`: the
    program's output read on a goroutine of its own, Changed closed at
    each piece and at the end, Ended once the master reports the end and
    the program has been waited for, HangUp as hostpty's (SIGHUP to the
    group, SIGKILL after 5 seconds). termscript now imports hostpty, a
    leaf, besides vtscreen. `WaitingForInput` is always false, and a
    new optional interface, `InputKnower`, lets it say so: WAIT INPUT
    fails at once on such a terminal ("this terminal can't tell when
    the session waits for input: wait for text, or use WAIT QUIET"),
    not at its timeout.
  - **INTERACT, a statement Decision 2 didn't have** (confirmed by the author 2026-12-11).
    `INTERACT "text"` hands the operator the keyboard: their keys go to
    the session, Ctrl/C included, until Ctrl/\, as ttprobe passed keys
    through before its Ctrl/\. Without it a script against simh can't
    be run at all: someone has to attach the disks at `sim>`, boot, and
    type a password, which a committed script mustn't hold. The keys
    aren't in the capture, their echo is, and the handing back is noted.
    The mark moves to where the output stands then. With no one at a
    keyboard (a test, a pipe), it is a failure. The engine asks an
    optional `Interactor` on the Operator; cmd/govax's reads stdin raw
    as before, and forwards keys while INTERACT holds. This is the one
    change to the grammar in the phase; if the author would rather not
    have it, the simh run needs another way to log in.
  - `govax script --command CMD [--output FILE] SCRIPT`
    (`cmd/govax/hostscript.go`): the program run by `/bin/sh -c` on an
    80 × 24 pseudo-terminal; govax doesn't boot. It shares `--script`'s
    loading, operator, end, and messages (`loadScript`, split from
    `prepareScript`; `startWith`). SIGINT, SIGTERM, and SIGHUP stop the
    script, which hangs the program up rather than leaving it running.
    Refused on Windows.
  - `testdata/script165/tt143.script`, Phase 143's DCL cases converted
    by termscript's `TestTT143Script` (which fails if the file isn't the
    conversion), and `TestTT143Compare`, which holds a capture of it
    against simh (`GOVAX_TT143_CAPTURE`) to `vax/tt143.raw` case by case,
    each case from its latest run in the log, NULs dropped and CR/LF
    runs made one. `TestTT143CompareSelf` checks the splitting and
    decoding against the log itself. The run against simh itself is the
    author's (subtask 12): it needs their VAX and their login.
  - Tests: `TestHostTerminal` (a prompt, a typed line echoed by the
    pseudo-terminal, the screen's rows, WAIT INPUT refused, WAIT QUIET,
    the end), `TestHostTerminalHangUp`, `TestInteract` (the keys fed and
    not captured, the mark after it, and the failure with no operator),
    and cmd/govax's `TestHostScript_runs` (its capture worked by hand
    before the run, and matched), `_fails`, and `_refusals`. 20 runs in a
    row, and 5 under the race detector, pass.
  - USERS-GUIDE.md: the subcommand's row, INTERACT in the statements'
    table, and "Scripting a host program".

- **Subtask 12, the author's checklist** (written 2026-12-11; the results
  go here when the author has run it). Build govax from this commit
  (`go build -o govax ./cmd/govax`), copy `testdata/script165` to a
  scratch directory, and work there:
  1. **Watch a run.** At a Terminal window of 80 × 24 or more, run
     `govax --script fullscreen.script`. Expected: the boot and the
     session shown as they happen, KEYPAD's screen (title on line 1,
     `PF4 TO EXIT` in reverse video on line 24), the keys' lines
     appearing, and the two SAY texts on lines of their own; at the end
     `%GOVAX-I-SCRIPTEND, script fullscreen.script ended, 0 failures`,
     your shell's prompt on a clean line, and `echo $?` gives 0. Look
     for anything garbled: a SAY line breaking into the screen, the
     terminal left in application keypad mode or raw afterwards.
  2. **Compare the capture.** `diff fullscreen.capture fullscreen.out`
     should show only the `# N bytes of output left out` line. Open
     `fullscreen.out` in your editor: is it readable, do the `|`, `:`,
     and `#` lines make sense, and does SCREEN's picture line up?
  3. **Ctrl/C partway.** Run `govax --script session.script` and press
     Ctrl/C during it (it is quick: add `SLEEP 5` after line 11 in your
     copy to give yourself time). Expected: the script stops, a
     `%GOVAX-E-SCRIPTFAIL ... stopped by the operator` message, govax
     ends, the terminal is sane (`stty -a` unchanged, echo on), exit
     status 1, and the capture ends with the failure and the script's end.
  4. **PAUSE.** In your copy of session.script, add `PAUSE "Look at the
     screen"` after line 16. Run it: the text appears with "(press
     Return to go on)", the script waits until you press Return, and
     goes on. Then run it with no one to answer, `govax --script
     session.script < /dev/null | cat`: the PAUSE is only noted (the
     text shown, no wait), and, standard output being a pipe, the
     session's own output isn't copied, only the messages.
  5. **A failure, logged.** In your copy, change line 15's text to `"4
     letters in VAX"` and run `govax --script session.script > run.log;
     echo $?`. Expected: status 1; run.log has SCRIPTFAIL for line 15
     with `-GOVAX-I-REASON, "4 letters in VAX" not seen within 30
     seconds` (after 30 seconds) and SCRIPTEND with 1 failure.
  6. **simh (subtask 13's check).** As testdata/script165/tt143.script's
     opening comment says: `govax script --command "vax <your .ini>"
     --output tt143.out testdata/script165/tt143.script`; at the
     INTERACT, attach the exchange volume, boot, log in, MOUNT, run
     TT143.COM, and press Ctrl/\ at the `$ ` prompt. The script runs
     about 5 minutes. Then `GOVAX_TT143_CAPTURE=$PWD/tt143.out go test
     -run TestTT143Compare -v ./internal/termscript` and send me its
     output (the cases that differ, if any). Also note whether INTERACT
     felt workable: your keys reaching simh, Ctrl/E reaching simh, and
     the handing back.
  7. **The Mac keypad (for the keyboard mapping's survey).** In
     Terminal.app (and iTerm2, if you use it), run `printf '\033='; cat
     -v`, press Clear, `=`, `/`, `*`, 7, `-`, `+`, ENTER, `.`, and 0 on
     the keypad, then Ctrl/C and `printf '\033>'`. Send me what `cat -v`
     showed for each key (for example `^[Ow` for 7). Then the same
     without the first `printf` (numeric mode). That answers whether
     govax can tell the keypad's keys from the main keyboard's, which
     decides how a mapping could work.

- **The author's checklist, first results** (2026-12-11). Steps 1 to 5
  ran as the checklist says. Step 6: the INTERACT went well (simh
  booted, the login, MOUNT, and TT143.COM typed by the author, the
  keyboard handed back with Ctrl/\). The script then stopped at D02's
  last WAIT, `"$ "` not seen in 60 seconds, after cases S00 to D01. Three
  things, all in the conversion and the comparison, none in the engine:
  1. **D02 depends on timing.** VMS finished the TYPE, output off,
     during the probe's `SLEEP 1`, and wrote the prompt before the
     second Ctrl/O. ttprobe's WAIT would still have seen that `$ `:
     it moves its mark only at a match. termscript's mark also moves
     when keys are typed (Decision 3), so its WAIT didn't. Decision 3
     stays; the conversion now has `SET FAILURE CONTINUE`, so one such
     case doesn't end the run, and D02 is among the cases reported, not
     failed (`tt143Varies`).
  2. **The cases' boundaries were shifted.** ttprobe waited its 50 ms
     key gap after a SEND's last key too, and SET KEYDELAY has no gap
     after the last key. So a WAIT `"$ "` met early (on the `$ ` of a
     recall's echo, say) let the next case's NOTE come before the case's
     last output, and 32 of 37 cases began with the case before's tail.
     The conversion now puts `SLEEP 0.05` after each SEND.
  3. **The comparison had a bug.** Output before the first case (the
     boot and the login) was counted in S00. Fixed, and
     `TestTT143CompareSelf` now has such output.
  With the cases joined, the first run's S00 to C08 and D01's start are
  VMS's own bytes, 5422 of them, up to where D01's Ctrl/O took effect,
  mid-line in output VMS writes as fast as it can, which is timing too:
  D01 joins `tt143Varies`. Step 6 is to run again with the new script.
- **Step 6 again** (2026-12-11). The whole script ran, and the comparison
  found 41 of the 44 cases the same as VMS's, byte for byte. The three
  that differ are all timing: D01 and D02 (how far into LONG.TXT Ctrl/O
  took effect; govax echoes `Output off` in reverse video as VMS does,
  only at another line) and E01 (Ctrl/T's clock). The one failure was
  D02's last WAIT again: govax types LONG.TXT in less than the
  second between the two Ctrl/Os, so the prompt always comes first and
  the WAIT, looking past the second Ctrl/O, waits its 60 seconds. The
  conversion now ends D02 with `WAIT QUIET 2 TIMEOUT 60` (`tt143Quiet`),
  which serves either order.
- **Step 7, the keypad, and the phase's end** (2026-12-11). With four
  entries added in Terminal.app's Settings, Profiles, Keyboard (Clear,
  `=`, `/`, `*` on the keypad, each Send Text `\033OP` to `\033OS`),
  `printf '\033='; cat -v` showed `^[OP^[OQ^[OR^[OS`: Terminal.app's key
  mapping does tell the keypad's keys apart, so a Mac's keypad can be
  a whole VT100 keypad with no govax code; the main keyboard's `=`,
  `/`, `*` still sent `=/*` with the mapping in place. The author's decisions: keep
  INTERACT; the keypad recipe goes in the EDT phase's USERS-GUIDE.md
  work, where the keypad first matters. Subtask 12 done, and the phase
  with it.

## Where things stand

**Keyboard mapping** (the author's request, 2026-12-11; surveyed the
same day, checklist step 7). A Mac's extended keyboard has no PF1 to
PF4, but its keypad has Clear, `=`, `/`, and `*` where the VT100 has
them, and `+` where it has comma. govax never sees a key, only the bytes
the host's terminal program sends, so the survey asked what Terminal.app
sends, after `ESC =` (application keypad mode), with `cat -v`:

| Mac key | Terminal.app sends | The VT100 key with that code |
| ------- | ------------------ | ---------------------------- |
| keypad 0 to 9, `-`, `.`, ENTER | `ESC O p` to `ESC O y`, `ESC O m`, `ESC O n`, `ESC O M` | the same keys |
| keypad `+` | `ESC O l` | keypad comma (xterm sends `ESC O k`) |
| keypad Clear | nothing | — |
| keypad `=`, `/`, `*` | `=`, `/`, `*`, as the main keyboard's | — |
| F1 to F4 | `ESC O P` to `ESC O S` | PF1 to PF4 |

So the keypad's lower four rows already act as a VT100's, and F1 to F4
are PF1 to PF4. The top row can't be mapped in govax: Clear sends
nothing, and `=`, `/`, `*` are the main keyboard's bytes, which govax
can't tell apart or translate without breaking those characters. It has
to be mapped in the terminal program: Terminal.app has a key-mapping
feature (Settings, Profiles, Keyboard) that tells the keypad's keys
from the main keyboard's (the author's test, 2026-12-11: the four mapped
keys sent `ESC O P` to `ESC O S`); iTerm2's does too. The result: **no
govax code**, only a recipe in USERS-GUIDE.md (F1 to F4 as PF1 to PF4;
the top row mapped in the terminal program to `ESC O P` to `ESC O S`),
**written in the EDT phase** (the author's decision). The mapping
leaves the main keyboard's `=`, `/`, `*` alone: with it in place they
still sent `=/*` (the author's test, 2026-12-11).

Candidates noted for later (the decisions marked (to confirm) were
confirmed as written):

- scripting a multiuser system's logins from the command line;
- terminal sizes and types other than a VT100 at 80 × 24, set from the
  script;
- control flow in scripts, if the EDT phase finds Go tests too heavy
  for what it needs;
- EDT's key names (GOLD and the rest), in the EDT phase;
- under `--script`, the engine is attached to the System and the
  terminal once the console has booted; an INITIALIZE/MEMORY later in
  the session makes new ones that it isn't told of, so WAIT INPUT would
  stop being met (the scripts so far never do that).
