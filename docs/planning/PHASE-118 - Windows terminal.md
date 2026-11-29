# Phase 118 — the terminal on Windows

**Status:** subtask 1, the survey and this plan, 2026-11-29; waiting for
the author's review. Work is on the `readline` branch.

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

## Part B — decisions (proposed)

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
5. The readline library is decided after the fix works (question 4).

## Part C — subtasks

1. The survey and this plan. *(done 2026-11-29)*
2. `linediscipline.go` and its tests: cooked editing and echo, CTRL/Z,
   CTRL/C and CTRL/Y passed through, type-ahead handed over at a prompt,
   echo off. Portable, run on every host.
3. `terminal_windows.go`: the console modes (`vmsTerminalMode`,
   `hostMode`), `terminalInput` over `WaitForSingleObject` and
   `ReadConsoleInputW` with the key translation (the translation in a
   portable file with tests), `terminalEcho`. `terminal_other.go`
   narrowed to non-Windows hosts. `GOOS=windows go vet ./...` clean.
4. `attention.go` and `main.go`: the raw switch marking only the prompt
   on Windows, CTRL/C and CTRL/Y as keys outside the prompt, `vmsMode`
   on Windows. The author's Windows checklist: echo at the first and
   every prompt, arrows and history, CTRL/C at a prompt and in a running
   program, CTRL/Y, CTRL/Z at the prompt and in INQUIRE, SET
   TERMINAL/NOECHO, SPAWN/NOWAIT output while typing, EDIT's host
   editor.
5. Optional, by the author's answers: the library change (question 4),
   history on the system volume (question 3).
6. The close-out: MANUAL.md (the hosts, the keys on Windows), HELP KEYS,
   VAX-VMS-INTERNALS.md's console section if it describes the pump,
   PLAN.md.

## Progress log

- **2026-11-29 — subtask 1.** Read `attention.go`, `terminal_unix.go`,
  `terminal_other.go`, `promptout.go`, `history.go`, and `main.go`'s
  readline setup, and readline v1.5.1's Windows files. Found the cause
  (A.3). Read ergochat/readline v0.1.3's Config and Windows code (A.4).
  Wrote this plan.
