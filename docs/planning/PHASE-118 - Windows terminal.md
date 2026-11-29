# Phase 118 — the terminal on Windows

**Status:** planned 2026-11-29 (subtask 1, the survey and this plan);
the plan reviewed and accepted by the author the same day, with the
answers in "The review"; done 2026-11-29. Work is on the `readline`
branch. This document was the development plan and is now the
implementation record: the progress log, and at the end "Where things
stand".

## Goal

govax's command line works on a Windows console as well as it does on
macOS and Linux:

- the keys typed are echoed as they are typed, at every prompt, from the
  first;
- line editing and history recall work (the arrow keys);
- the VMS control keys (CTRL/C, CTRL/Y, CTRL/Z) mean what they mean on
  the other hosts;
- the other processes run while a command line is typed (Phase 51,
  subtask 4), as they already do on the other hosts.

The work also decides whether govax stays on `github.com/chzyer/readline`
or moves to a maintained fork such as `github.com/ergochat/readline`.

## Part A — the survey (2026-11-29)

### A.1 The symptom

The author's report: on Windows, the first time govax runs, nothing typed
at the first prompt is echoed until the line is entered. Then it happens
again from time to time while govax runs.

### A.2 How govax reads the terminal

`cmd/govax/attention.go` describes the design. One goroutine, the
**pump**, reads the real terminal for as long as the process runs. It
handles the control keys and passes the bytes on through a channel. Both
readers read from that channel: readline (through `promptReader`, which
`readline.Config.Stdin` is set to) and a program's terminal reads
(`Console.In`). This keeps a single real reader of the terminal, so a
CTRL/C is noticed even while a program computes and reads nothing.

readline switches the terminal mode itself. `Config.FuncMakeRaw` and
`FuncExitRaw` are `attentionStdin.rawMode`, which wraps
`readline.RawMode`. The terminal is raw only while readline reads a line.
The rest of the time it is in its ordinary ("cooked") mode, where the
host's terminal driver echoes and edits a program's input line.

On macOS and Linux (`terminal_unix.go`), the pump never holds a read
open across a mode change. `terminalInput` waits with `select(2)`, which
consumes nothing, and reads only what select reported. In canonical mode
select doesn't report a partial line, and a mode change applies to the
next read. `vmsTerminalMode` also gives the cooked mode VMS's keys, so
CTRL/Y raises SIGQUIT and CTRL/Z ends the line.

On every other host (`terminal_other.go`, which Windows uses),
`vmsTerminalMode` returns `ok == false`. The pump then reads `os.Stdin`
directly, and `vmsMode` is false. That has three consequences:

1. **The pump's read is a blocking `ReadConsoleW`.** Go's `os.Stdin.Read`
   on a console handle calls `ReadConsoleW` (internal/poll's
   `readConsole`). Right after each line, the pump starts its next read
   at once, so a read is nearly always pending.
2. **readline's Windows input is bypassed.** On Windows, readline's
   default input is its `RawReader` (`std_windows.go`,
   `rawreader_windows.go`). It reads key events with `ReadConsoleInputW`
   and turns the arrow keys into readline's own characters. govax's
   `Config.Stdin` replaces it, so readline gets only what `ReadConsoleW`
   returns.
3. **No VMS keys outside the prompt, and no lending.** With `vmsMode`
   false, `readCommandLine` reads synchronously. The other processes
   don't run while a line is typed, and `lendTerminal` has nothing to
   pause.

### A.3 What goes wrong

The pump's `ReadConsoleW` starts while the console is cooked: line input
and echo are on. Then readline's `MakeRaw` clears `ENABLE_LINE_INPUT`,
`ENABLE_ECHO_INPUT`, and `ENABLE_PROCESSED_INPUT` under it. The pending
read keeps its line-mode behavior and returns only at Return, but the
echo is now off. readline gets no keys, so it echoes none, and the
console doesn't echo them either. At Return the whole line arrives at
once and readline shows it. That is the first-prompt symptom.

After each command it is a race. When the pump's next read starts while
readline still has the console raw, the read works key by key, and the
next prompt behaves. When it starts after `FuncExitRaw` has put the
console back in cooked mode, the next prompt fails the same way. That is
the "from time to time".

The same race also gives a running program's read the wrong mode at
times. And even when the mode is right, `ReadConsoleW` in raw mode
returns nothing for the arrow, Home, End, and Delete keys: a console
gives those as escape sequences only with
`ENABLE_VIRTUAL_TERMINAL_INPUT`, which nothing sets. So history recall
and cursor movement can't work on Windows today either.

None of this is a fault in chzyer/readline. It comes from govax's single
reader, which readline's design permits but which, on Windows, needs a
reader that never leaves a console read pending.

### A.4 Would another readline fix it?

**`github.com/ergochat/readline` (v0.1.3).** It is a maintained fork of
chzyer's. It has every hook govax uses: `Config.Stdin`, `FuncMakeRaw`,
`FuncExitRaw`, `FuncIsTerminal`, `Listener`, `FuncFilterInputRune`,
`InterruptPrompt`, `Instance.Stdout`, and `ResetHistory`. `SaveHistory`
becomes `SaveToHistory`. On Windows it drops the `RawReader`: it turns on
`ENABLE_VIRTUAL_TERMINAL_INPUT` and `_PROCESSING` (Windows 10 1607 and
later) and reads plain bytes. Its `makeRaw` still changes the console
mode under whoever is reading. With govax supplying `Stdin`, the pending
`ReadConsoleW` would be just as stuck. **Switching alone doesn't fix the
bug.** What ergochat has that's worth copying is the VT input mode.

**Command history in the system container.** The author noted that this
might favor ergochat. It doesn't depend on the library: since Phase 42,
govax has kept the history files itself (`history.go`, `modeHistories`).
readline keeps only an in-memory history, which govax fills. Moving the
files onto the system volume through RMS is govax's own change, with
either library. (A.6, question 3.)

**Others** (`peterh/liner`, `x/term`'s `Terminal`, `bubbletea`) give up
`FuncMakeRaw` or the injected reader, or both. govax would have to rework
the pump and the prompt's redraw (`promptOutput`) around them, and they
have the same Windows question.

**Conclusion:** the fix belongs in govax's Windows terminal layer. The
library is a separate, optional decision (A.5, Decision 5).

### A.5 The fix

Give Windows a terminal layer of its own, `terminal_windows.go`, which
does for the console what `terminal_unix.go` does for a tty. The rule is
that the pump never holds a console read open, and the console mode
never changes under a read.

1. **One console mode for the whole session.** At startup,
   `vmsTerminalMode` saves the console's input and output modes and sets
   them once: line input, echo, and processed input off;
   `ENABLE_VIRTUAL_TERMINAL_PROCESSING` on for the output. Nothing
   changes the mode again until govax ends (restore) or a host program
   borrows the terminal (`hostMode` puts the saved modes back, and
   `back` sets govax's again).
2. **Key events, not `ReadConsoleW`.** `terminalInput` waits with
   `WaitForSingleObject` on the input handle, which consumes nothing,
   the way select does on Unix. Under its lock it then reads only the
   events `GetNumberOfConsoleInputEvents` reports, with
   `ReadConsoleInputW`. It translates key-down events into bytes: the
   character as UTF-8, surrogate pairs joined, the repeat count honored,
   and the arrow, Home, End, and Delete keys as the escape sequences a
   VT terminal sends. Every other event is dropped. A read never blocks
   on an event that gives no bytes. `pause` and `resume` work as on
   Unix, so EDIT's editor gets the keys.
3. **govax does the line discipline.** The console is never cooked, so
   the editing and echo the tty driver does for a program's read on Unix
   must happen in govax. A portable `linediscipline.go`, with unit tests
   on every host, takes the translated bytes while no prompt is reading
   (`atPrompt` false). It echoes them, handles DEL/Backspace and CTRL/U,
   and on Return passes the line on with a newline. CTRL/Z ends the line
   without one, and on an empty line gives a zero-byte read with
   `io.EOF`. Those are exactly the reads the pump already turns into
   VMS's CTRL/Z on Unix, so `attentionStdin.pump` doesn't change. CTRL/C
   and CTRL/Y pass straight through at once, and the pump treats them as
   keys (`ctrlC`, `ctrlY(true)`) where Unix gets signals. At a prompt the
   discipline passes every byte through untouched, and a partial line
   typed ahead is handed over as raw bytes, as a Unix tty does when
   readline switches it to raw mode. `terminalEcho` (SET
   TERMINAL/NOECHO) turns the discipline's echo off.
4. **readline's raw switch only marks the prompt.** On Windows,
   `rawMode`'s enter and exit set `atPrompt` and don't touch the console.
   readline's default `RawMode` (on `GetStdin`) is never called.
5. **`vmsMode` becomes true on Windows.** That gives Windows the same
   paths as Unix: the other processes run while a line is typed
   (`readCommandLine`), `confirmEnd` asks, and the terminal can be lent.

The library stays chzyer/readline v1.5.1 for this phase. Its Windows
`ANSIWriter`, readline's default `Stdout`, keeps working. With VT
processing on, the console handles the escape sequences itself in any
case.

### A.6 Questions for the author

1. **Windows versions.** Is Windows 10 1607 or later (for
   `ENABLE_VIRTUAL_TERMINAL_PROCESSING`) an acceptable minimum? The plan
   reads key events, so input doesn't need VT, but the redraw is cleaner
   with VT output. Older consoles would fall back to readline's
   `ANSIWriter`.
2. **Testing.** I can cross-compile and vet for Windows (`GOOS=windows`)
   and unit-test the discipline and the key translation here. The
   console API itself has to be tried on a real Windows machine. Will you
   run the subtasks' checklists there, in Windows Terminal and the old
   conhost window?
3. **History in the system volume.** Should the prompt histories move
   from `~/.govax` onto the system volume (through RMS, so they show as
   VMS files), as part of this phase or later? It doesn't depend on the
   library.
4. **ergochat.** Move to ergochat/readline at the end of this phase (it's
   maintained, and the change is small, A.4), or stay on chzyer's until
   something needs a change?

### The review (2026-11-29)

The author's answers to A.6:

1. Windows 10 1607 or later is an acceptable minimum.
2. The author will run each subtask's checklist on a Windows VM, which
   pulls the `readline` branch.
3. The prompt histories move onto the system volume in this phase.
4. govax moves to ergochat/readline, since the cost is small and it is
   maintained. That is done first (subtask 2), so the Windows layer is
   written against the library it will keep.

A finding of subtask 2 bears on the Windows layer: at each prompt,
ergochat writes the cursor position query (`ESC[6n`) once the terminal
is raw, and waits with no time limit for the reply (`CSI row;col R`) on
its input. govax's reply comes back through the pump, while `atPrompt`
is true. The Windows console must therefore put the reply in the input
buffer, where `terminalInput` reads it. Conhost does this with VT output
on, but whether the reply shows up as key events to `ReadConsoleInputW`
without `ENABLE_VIRTUAL_TERMINAL_INPUT` is one of subtask 5's checklist
items. If it doesn't, the console runs with VT input on, and the key
translation takes characters as they come, translating only the keys
that arrive without one.

## Part B — decisions

1. The root cause is govax's pump holding a `ReadConsoleW` across console
   mode changes. The fix is in `cmd/govax`'s Windows terminal layer, not
   in a readline swap.
2. On Windows, the console is set to one mode for the session, and is
   read by key events through a wait that consumes nothing.
3. A program's line editing and echo on Windows are govax's own
   (`linediscipline.go`), portable and unit-tested. The pump's contract
   (the reads a cooked tty gives) doesn't change.
4. Windows gets the VMS keys and `vmsMode`. `terminal_other.go` remains
   for the hosts that are neither Unix nor Windows.
5. govax uses `github.com/ergochat/readline` (the review's answer 4).
   Raw mode is govax's own switch (`rawTerminal`). On Unix it keeps
   output processing on, as both readlines' own raw modes do; x/term's
   `MakeRaw` turns it off.
6. The prompt histories are files on the system volume (the review's
   answer 3).

## Part C — subtasks

1. The survey and this plan. *(done 2026-11-29)*
2. github.com/ergochat/readline in place of chzyer's: the module, govax's
   own raw switch (`rawTerminal`), `SaveToHistory`, the prompt set by a
   configuration govax keeps (`promptKeys.setPrompt`), a test's script
   never a terminal. *(done 2026-11-29)*
3. `linediscipline.go` and its tests: cooked editing and echo, CTRL/Z,
   CTRL/C and CTRL/Y passed through, type-ahead handed over at a prompt,
   echo off. Portable, run on every host. *(done 2026-11-29)*
4. `terminal_windows.go`: the console modes (`vmsTerminalMode`,
   `hostMode`), `terminalInput` over `WaitForSingleObject` and
   `ReadConsoleInputW` with the key translation (the translation in a
   portable file with tests), `terminalEcho`, `rawTerminal` marking only
   the prompt. `terminal_other.go` narrowed to the hosts that are
   neither. `GOOS=windows go vet ./...` clean. *(done 2026-11-29)*
5. `attention.go` and `main.go`: CTRL/C and CTRL/Y as keys outside the
   prompt, and `vmsMode` on Windows. The author's Windows checklist: echo
   at the first and every prompt, arrows and history, the cursor query's
   reply (the review), CTRL/C at a prompt and in a running program,
   CTRL/Y, CTRL/Z at the prompt and in INQUIRE, SET TERMINAL/NOECHO,
   SPAWN/NOWAIT output while typing, EDIT's host editor; in Windows
   Terminal and in a conhost window. *(done 2026-11-29)*
6. The prompt histories on govax's volumes, read and written through
   RMS: each account's in its SYS$LOGIN, the host files when there is no
   volume to write, SYSTEM's seeded once from the host files (the
   author's answers, below); only with `vax.console.history` true, the
   host files otherwise. *(done 2026-11-29)*
7. The close-out: MANUAL.md (the hosts, the keys on Windows, where the
   history is), HELP KEYS, VAX-VMS-INTERNALS.md's console section,
   PLAN.md. *(done 2026-11-29)*

## Progress log

- **2026-11-29 — subtask 1.** Read `attention.go`, `terminal_unix.go`,
  `terminal_other.go`, `promptout.go`, `history.go`, and `main.go`'s
  readline setup, and readline v1.5.1's Windows files. Found the cause
  (A.3). Read ergochat/readline v0.1.3's Config and Windows code (A.4).
  Wrote this plan.
- **2026-11-29 — the review.** The author accepted the plan with the
  answers above, and chose ergochat. The subtasks were renumbered:
  ergochat first, history on the system volume added (6).
- **2026-11-29 — subtask 2, ergochat.** `go.mod` takes
  `github.com/ergochat/readline` v0.1.3 in place of
  `github.com/chzyer/readline` v1.5.1. ergochat doesn't export its raw
  mode handler, so `rawTerminal` is govax's own: on Unix
  (`terminal_unix.go`) cfmakeraw's flags with output processing kept on,
  and elsewhere (`terminal_other.go`) x/term's `MakeRaw` for now.
  `attentionStdin.rawMode` takes the terminal's descriptor. The other
  API differences: `CharEOT` for chzyer's `CharDelete`, `Listener` a plain
  func, `SaveToHistory`, `NewFromConfig`. One behavior difference
  mattered: ergochat's `SetPrompt` installs a copy of the configuration,
  so after the first prompt `promptKeys.filter`'s `InterruptPrompt` went
  to a stale copy, and CTRL/Z echoed `*Interrupt*`. `promptKeys.setPrompt`
  now makes the copy, keeps it, and installs it (`confirmEnd` too).
  `TestPromptKeysFollowSetPrompt` holds that. With injected input
  (tests), `FuncIsTerminal` is false, so readline never puts a real
  terminal raw or queries the cursor because the test process's own
  stderr is a terminal. Tried at a pseudo-terminal on macOS, the driver
  answering the cursor query: echo as typed, the up arrow's recall,
  CTRL/C's `*Interrupt*`, CTRL/Z's `*Exit*`, INQUIRE's cooked read,
  CTRL/Y ending govax, and a SPAWN/NOWAIT procedure's output written
  above the line being typed, which is then redrawn. `go test
  ./cmd/govax` passes; `GOOS=windows` and `linux` vet are clean.
- **2026-11-29 — subtask 3, the line discipline.** `linediscipline.go`'s
  `lineDiscipline` reads keys from a source and gives the pump the reads
  a cooked Unix terminal gives: a line and a newline at Return (echoed as
  CR LF), the text alone for CTRL/Z after text, nothing with `io.EOF` for
  CTRL/Z on an empty line, and CTRL/C and CTRL/Y each a read of its own,
  dropping the line typed so far, as a Unix interrupt does. DEL and
  Backspace erase a character (a whole UTF-8 sequence), and CTRL/U the
  line. Printable bytes are echoed, a byte at a time, so UTF-8 comes out
  whole. `setEcho` is SET TERMINAL/NOECHO's switch, which leaves Return's
  new line, as ECHONL does. At a prompt every byte goes to readline as it
  comes, and a line half typed is handed over first. A source `Read` that
  returns nothing and no error makes the discipline look at the prompt
  again, which is how subtask 4's console reader will hand type-ahead
  over the moment the prompt begins, rather than at the next key.
  Choices, unconfirmed against VMS (whose terminal driver ends a read at
  an escape sequence when the program asks for that): an escape sequence
  typed during a program's read (`ESC [` or `ESC O` and up to the final
  byte) is dropped, since the line has no cursor to move; other control
  characters are kept and not echoed, and erasing one echoes nothing; a
  tab, or a character two columns wide, is erased as one column.
  `linediscipline_test.go` has 14 tests, among them
  `TestLineDiscipline_underThePump`, the discipline as the pump's input,
  giving the same VMS keys as `TestAttentionStdin_ctrlZ`. All pass under
  `-race`; `GOOS=windows go vet` is clean. Nothing uses the discipline
  yet: subtask 4 puts it on the Windows console.
- **2026-11-29 — subtask 4, the console layer.** `consolekeys.go`
  (portable) is `keyTranslator`: a console's key events as a Unix
  terminal's bytes. A key's character becomes UTF-8, a surrogate pair
  joined, as many times as it repeated. Backspace becomes DEL, as a Unix
  terminal sends it; CTRL/H stays 0x08. Alt puts ESC before the character,
  but AltGr (right Alt and left CTRL together) doesn't, and the character
  an Alt+number-pad code makes comes on Alt's release. The arrow and
  editing keys become their VT sequences, unless the console's VT input
  is on: then the console has already put the sequence in the buffer as
  characters, and the key event with no character is dropped rather than
  sent twice. ergochat turns VT input on itself for an interactive
  terminal (`ansi.EnableANSI`), so the translator asks the console's mode
  at each read. `TestKeyTranslator` has 21 cases, among them the cursor
  report passing through.
  `terminal_windows.go`: `vmsTerminalMode` saves the console's input and
  output modes and sets them once (`govaxInputMode`: no line input, echo,
  CTRL/C processing, mouse or window events; VT input if the console
  takes it; VT processing on the output if it is a console). `hostMode`
  puts the saved modes back for a host program and returns what sets
  govax's again. `terminalInput` waits with `WaitForMultipleObjects` on
  the input handle and an auto-reset event (`wake`), and only then, under
  its lock, reads the events `GetNumberOfConsoleInputEvents` reports with
  `ReadConsoleInputW` (from kernel32, which `x/sys/windows` lacks), so it
  never waits inside a read. A read that makes no bytes (releases, shift
  keys, mouse events) goes back to waiting. `pause` and `resume` are the
  Unix reader's. `GOVAX_KEYTRACE=file` logs each event and its bytes, for
  diagnosing a console that sends keys differently. `rawTerminal` does
  nothing on Windows; `terminalEcho` stays nil until subtask 5 gives the
  console the discipline. `terminal_other.go` now covers only hosts that
  are neither Unix nor Windows.
  `terminal_windows_test.go` plays the keyboard on a real console
  (`WriteConsoleInputW` into CONIN$) and skips without one:
  `TestConsoleKeys`, `TestConsoleWake`, `TestConsolePause` (a paused
  reader takes nothing from the buffer), and `TestConsoleUnderDiscipline`
  (cooked reads, and a half-typed line reaching the prompt on `wake`).
  They can only run on Windows, from a console window: `go test
  ./cmd/govax -run Console -v`. Here, `GOOS=windows` vet, lint, and the
  test binary's build are clean, and so are macOS, Linux, and FreeBSD
  vet.
  Until subtask 5, `main.go` gives the pump `terminalInput` without the
  discipline, so on Windows a program's read isn't echoed yet. The prompt
  should already work.
- **2026-11-29 — subtask 4 on Windows.** The author ran `go test
  ./cmd/govax -run Console -v` on the Windows VM (Windows 10.0.26300, from
  a `cmd.exe` window): all four console tests pass.
- **2026-11-29 — subtask 5, the code.** Each host's `consoleInput` says
  how the pump reads the terminal, as a `consoleSetup`. On Unix it is
  `terminalInput` itself, with `terminalEcho`. On Windows it is the line
  discipline over `terminalInput`, with the discipline's `setEcho` for SET
  TERMINAL/NOECHO, and a `bind` that ties it to the pump: the discipline
  reads the pump's `atPrompt`; `attentionStdin.onPrompt` is the reader's
  `wake`, called when a prompt begins (`setPrompt`), so a half-typed line
  goes to readline at once; and `keysAsBytes` makes CTRL/Y outside a
  prompt the key (`ctrlY`), as SIGQUIT is on Unix. CTRL/C outside a prompt
  was already the key wherever it comes as a byte. From a pipe a CTRL/Y
  byte stays data. `vmsMode` is now true on Windows, so the other
  processes run while a line is typed, and the console can be lent.
  `TestAttentionStdin_ctrlYAsKey` and `TestAttentionStdin_onPrompt` cover
  the pump's side. macOS was retried at a pseudo-terminal, unchanged.
  Waiting for the author's Windows checklist (below).

- **2026-11-29 — the checklist's first run.** On the Windows VM, items
  1 to 6 and 11 (EDIT) worked. Item 7 found two bugs. (1) After a CTRL/C
  during `WAIT`, two `*Exit*`s: on the Windows console the line
  discipline hands the pump CTRL/C as a read of its own, `\x03`, with no
  newline, and the pump took such a read for a line ended by CTRL/Z (a
  Unix cooked read's meaning) and sent two CTRL/Zs. On Unix a CTRL/C
  outside a prompt is SIGINT, never a read. Now
  `attentionStdin.keyOutsidePrompt` names the bytes the pump takes as keys
  outside a prompt, and a read ending in one isn't a CTRL/Z's
  (`TestAttentionStdin_keyReadIsNoCtrlZ`, which gives the two CTRL/Zs
  without the fix). (2) After that, WAIT no longer waited: older than this
  phase, and on every host (the author saw it on macOS too). A CTRL/C at
  level 0 stayed pending in the engine until the next machine run
  (`Engine.BeginRun` forgets it), and a WAIT with nothing else to run
  started none, but ends at a CTRL/C pending, so every later WAIT ended at
  once. The command loop now forgets a CTRL/C left from the last command
  before running the next (`attentionStdin.forgetCtrlC`, over the new
  `Engine.ForgetCtrlC`, which `BeginRun` uses too), keeping a CTRL/Y,
  which ends govax (`TestAttentionStdin_forgetCtrlC`). At macOS's
  pseudo-terminal the second WAIT now waits. `go test ./...` passes.

- **2026-11-29 — the checklist's second run; subtask 5 done.** With item
  7's fixes, the author ran all twelve items on the Windows VM in VS
  Code's terminal, a conhost window, and `cmd.exe`: every one worked.

- **2026-11-29 — subtask 6, the decisions.** The author's answers to the
  questions the subtask left open. (1) Each account's histories are in
  its own login directory, SYS$LOGIN, beside LOGIN.COM, not one directory
  of the system volume: for an account ADDUSER.COM made, that is usually
  the work volume. (2) Where there is no volume to write to, the host
  files in `~/.govax`, as before. (3) SYSTEM's histories are seeded once
  from the host files; other accounts start empty, and the host files
  are left in place.
- **2026-11-29 — subtask 6, the histories on volumes.** `history.go`'s
  `modeHistories` now keeps the modes' lines in a `historyStore`:
  `hostHistory`, the old files, or `historyvol.go`'s `volumeHistory`,
  `SYS$LOGIN:GOVAX$HISTORY_DCL.DAT`, `_DEBUG.DAT`, and `_ASM.DAT`, text
  files of a line per command. They are made with protection
  S:RWED,O:RWED,G,W (`CreateRecordFileAs`, `WholeProtection`), since
  commands can hold what others shouldn't see; each command is one record
  added through `OpenDCLFile`'s append and `Put`, so the file keeps its
  version; a file past 500 lines is cut back when first read in a session
  (`RewriteRecordFile`), as the host files were. `historyStoreFor` picks
  the store after login: the volume if `SYS$LOGIN:` locates on one, else
  the host files. A write the volume refuses (a read-only system volume
  held by another session, a full volume) sends the rest of the session's
  history to the host files. A mode with no file starts, for SYSTEM only,
  with its host file's lines. A scripted session keeps no history unless
  a test asks (`historyHostFile`), so the tests' volumes don't change.
  `TestHistoryOnVolume` (a system volume of its own: the seed, three
  sessions, the debugger's file apart, the owner and protection by
  DIRECTORY/SECURITY, the host file untouched) and
  `TestHistoryWithoutVolume`. MANUAL.md's paragraph on the line editor
  says where the history is. Not tried: the read-only fallback, which a
  test would need two sessions holding one system volume for; its code
  is the same refusal path a full volume takes.

- **2026-11-29 — subtask 6, by configuration.** At the author's direction
  the volume histories are opt-in: the configuration key
  `vax.console.history`, when true, keeps them in the account's login
  directory as above; false or unset (the default) keeps the host files
  in `~/.govax`, as govax always did, so no file of govax's own appears
  in a user's directory unasked. `historyStoreFor` takes the setting
  (`onVolume`); the key is in `audit.go`'s list and HELP CONFIGURATION
  KEYS; MANUAL.md describes both. `TestHistoryOnHostByDefault`: with a
  system volume and the key unset, the host file takes the commands and
  no history file is made in SYS$LOGIN. The volume tests set the key.

- **2026-11-29 — subtask 7, the close-out.** HELP KEYS: the editing keys
  while a program reads (DEL, Backspace, Ctrl/U), the keys the same on
  every host, GOVAX_KEYTRACE, and the prompts' recall and where it is
  kept. MANUAL.md: the control keys section (the editing keys, Windows
  10 1607 or later, GOVAX_KEYTRACE), and the console's configuration
  table (`vax.console.history`, and `vax.console.exit`, which wasn't
  there). VAX-VMS-INTERNALS.md's 8.8: the Windows console's layer.
  PLAN.md: the index row and a section. The phase is done.

### Windows checklist (subtask 5)

Build with `go build -o govax.exe ./cmd/govax`, then run `govax.exe` in
each of: VS Code's terminal, Windows Terminal, and a plain `cmd.exe`
window (conhost). In each, check:

1. The first prompt: characters echo as they are typed. Type a few
   commands (`SHOW TIME`, `SHOW DEFAULT`): every prompt echoes.
2. Editing: Left, Right, Home, End, Backspace, and Delete within a line.
   Up and Down recall earlier commands.
3. CTRL/C at a prompt with text typed: `*Interrupt*`, and a fresh prompt.
4. CTRL/Z at an empty prompt: `*Exit*`, and govax goes on.
5. A program's read: `INQUIRE X "Name"`, type a name with a Backspace in
   it, Return; then `WRITE SYS$OUTPUT X` shows it as edited. Again, with
   CTRL/U to erase the line and retype.
6. CTRL/Z at INQUIRE's prompt: `*Exit*`.
7. CTRL/C during a long command (`WAIT 0:0:10`): `*Interrupt*`, back to
   the prompt.
8. `SET TERMINAL/NOECHO`, then `INQUIRE X "Secret"`: nothing typed shows;
   `SET TERMINAL/ECHO` puts the echo back.
9. Other processes while typing: `SPAWN/NOWAIT @T.COM`, where T.COM holds
   `$ WAIT 0:0:3` and `$ WRITE SYS$OUTPUT "FROM SUBPROCESS"`; start typing
   a command at once. The subprocess's line appears above the prompt, and
   the line typed so far is redrawn under it.
10. Type ahead: during `WAIT 0:0:3`, type `SHOW TIME` without Return.
    When the prompt comes back, the text is there to finish.
11. EDIT of a file (a host editor): the editor gets the keys, and govax's
    prompt works after it ends.
12. CTRL/Y: govax ends, and the window's own prompt works normally
    afterwards (typing echoes, line editing works).

If keys misbehave, run again with `set GOVAX_KEYTRACE=C:\temp\keys.txt`
first: the file logs every key event the console sent and the bytes govax
made of it.

## Where things stand

govax's command line works on Windows as it does on macOS and Linux:
echo from the first prompt, line editing and recall, the VMS control
keys at a prompt and during a program, a program's own line editing, the
other processes running while a line is typed, and a host editor
borrowing the console. The author's checklist passed in VS Code's
terminal, conhost, and `cmd.exe` on Windows 10.0.26300. govax uses
`github.com/ergochat/readline`, and can keep the prompt histories on the
account's volume (`vax.console.history`).

Left for later, or not tried:

- **Windows Terminal itself** wasn't named in the checklist runs (on
  Windows 11, `cmd.exe` opens in it by default), nor a Windows older
  than 10's 1607: there ergochat refuses to start (it can't turn on VT
  processing), and govax stops with its severe READLINE error,
  "Initializing readline".
- **The cursor position query**: ergochat asks for the cursor's position
  at each prompt and waits for the reply with no time limit. A terminal
  that never answers (a dumb terminal, some editors' shell buffers) would
  hang at the prompt. Every terminal tried answers. If one doesn't, a
  `FuncIsTerminal` that says no for it, or a change to ergochat, would be
  the fix.
- **The line discipline's choices**, unconfirmed against VMS (whose
  terminal driver can end a read at an escape sequence): an escape
  sequence typed during a program's read is dropped; other control
  characters are kept and not echoed; a tab, or a character two columns
  wide, is erased as one column.
- **The history's read-only fallback** (a second session holding the
  system volume read-only) isn't exercised by a test; it takes the same
  path as a full volume's refused write. Turning `vax.console.history`
  off copies nothing back to the host files.
- **Hosts that are neither Unix nor Windows** (FreeBSD and the rest)
  still have `terminal_other.go`: no VMS keys outside a prompt, as
  before.
- **The WAIT fix** (a CTRL/C left pending) is on this branch only. Main
  has the bug until the branch is merged.
