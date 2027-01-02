# Flaky tests: the suspects and the causes found

Tests that have failed under the full suite's load (`go test ./...`) and
passed when run alone. This is the list to work through when we run them
to ground. Each entry says when the test failed, what it said, how often
it came back, and what is known of the cause. An open entry stays open
until a fix holds; a fixed one moves to "Fixed", with its cause and fix,
so the lessons stay with it.

When a full run fails a test that passes alone, add it here (or add the
date to its entry) before moving on, with the failure's message: a later
look needs the message more than anything.

## Working a flake

- **Find the real message and date first.** Past failures are in Claude
  Code's session transcripts for this project
  (`~/.claude/projects/<this project>/*.jsonl`: the Bash results'
  `--- FAIL:` lines, with timestamps). This host's `grep` is ugrep, so a
  short Python script reads them more reliably.
- **`tools/flake`** runs one test many times under load and stalls
  (tools/README.md; Phase 208's doc has the method and what each test
  took).
- **Reproduce with stalls, not load.** Plain CPU load rarely lands in a
  50 ms window. Stop and continue the test binary (`kill -STOP`,
  `kill -CONT`), or put a temporary sleep at the suspected point.
- **A console test spinning at 100% CPU:** `ps` names the subtest in the
  child's `-test.run`; `kill -QUIT` the child for its goroutines' stacks.
- **The patterns the fixes so far share** (each under "Fixed" below):
  - A test that sets a package variable (`dclcmd.BuildVersion`, ...)
    runs in a process of its own (`testproc.Isolate`).
  - A test that needs a SPAWN/NOWAIT subprocess to reach a point waits
    for it with `lendUntil` (`internal/console/dcllend_test.go`), not a
    level-0 `Dispatch`'s 50 ms lend.
  - A test waits on the event it means (a queue empty, a job ended), not
    on a host file that appears before the event.
  - A Ctrl/Y that must land during a command is typed again and again
    until a marker host file appears (`typeCtrlYUntil`,
    `dclcontroly_test.go`); one meant for a read is typed until DCL's
    next read (`cueReader`, `controlyzero_test.go`); one meant for an
    image is typed when the image has written a line saying it has
    begun (`typeCtrlYOnCue`, `cue_test.go`). One Ctrl/Y on a timer
    races.
  - An order in govax that load can't be made to hit is forced with a
    temporary sleep between its two steps, and then held by a test that
    watches for the state between them (`TestLostLineIsHungUp`).
  - A test that waits for the other end to close a connection, in a
    package that starts child processes, makes its listener with
    `forksafe.Listener` (the servers' `Serve` do it themselves). A close
    seen exactly as late as some child lives (`sleep 5`, a Chrome) is a
    descriptor the child inherited.
  - A failure that needs the package's other tests in the same process
    doesn't come when the test is stressed alone: `tools/flake -run .`.
  - A test that waits for output "from here on" takes "here" before it
    types the key that brings the output, not after.
  - A test of something that times out gives it a clock of the test's
    own and moves it where the timeout is meant, in place of a short
    timeout on the host's clock that a slow host can outlast.
  - A wait with a limit ends on a flag its timer sets, not on a deadline
    compared with the clock after the timer was started.
  - A timing allowance (a keep-alive, a CPU time bound) has room for a
    goroutine stalled tens of milliseconds.
  - Two calls of the browser are not one moment: what must be seen
    together (a paste, and that the page is pasting) is asked in one
    script.
  - The server has a connection before the page knows that its socket
    is open. A browser test types when the page can send (its first
    message has come), not when the server has the line.
  - A failure's message says what would tell its causes apart (which
    bytes, how many, the same up to where), before the next failure.
  - A test made proof against load is run once against the fault it is
    there to catch (the wake-up taken out, the timer ignored): a
    rewrite that can no longer fail passes every stress.
  - A test that asks "is it still busy?" takes, with the answer, what
    shows whether it was (the output so far): a goroutine kept waiting
    asks after the work is done. `tools/flake -procs 1` brings such a
    test down at once.
  - A test that looks for output in a capture looks in what the
    session was sent (`termscript.DecodeCapture`, a record's pieces),
    not in the capture's lines: a statement noted at once (a
    procedure's call) can split a line that a quiet host leaves whole.
  - An oracle compares what was written, not where a capture's case
    boundary fell in it: a case's output comes from the record's
    `Settled` (SCRIPTING.md, "Oracles"). A case that ends with keys
    typed ahead owes output that lands on either side of the next
    case's start, as the host's load has it.
  - A fix that changes how many tests read their data is run over all
    of them, not the two that failed: the first `Settled` broke three
    tape oracles that the two never touched.
  - Where only the host's clock can tell (a wait ended before its
    limit), the clock judges the rounds the host didn't hold back: a
    round at or past the limit is run again, and the fault, which makes
    every round late, fails them all (`idleRounds`).
  - A test that types a key the moment it sees a command's echo types
    it, on a slow host, before the command has started. If the test
    then hangs, the question is what govax does with a key typed
    there, and typing the Return and the key together answers it at
    once (`TestConsoleKeyBeforeImage`).
  - A dial doesn't tell whether a listener is closed, in a process
    that starts others: until a forked child becomes its program it
    holds the listener's socket, and the host takes the connection.
    Ask the listener (`Accept` gives `net.ErrClosed`).
  - A count of intervals (a keep-alive's, a retry's) is tested with
    intervals the test ends itself, each when what it waits for has
    come, not with short ones of the host's clock.
  - A session's end and its last output come to a test by two
    goroutines. The end is told when the output has all been read.
  - A key held, or anything else a page does over time, is held by
    the page's clock in one script, or until its effect is seen; and
    what the host has is counted when the host has everything the
    page says it sent (`govaxTerminal.sent().end`).
  - A test's goroutine that watches a system while the machine runs
    on another (`RunInBackground`) takes what it needs (the
    `corevms.System`) before the run starts, and asks only what is
    locked or atomic. `go test -race` on the package tells.
  - Two systems in one test keep two clocks, and a test's system
    counts its instructions into time: the one that runs more gains on
    the other, by minutes. A test that compares two systems on
    anything dated gives both one clock (`selectionClock`); a test
    that asks about TODAY at all can take a clock of its own
    (`System.Clock`).
  - A big probe's one failing case is run alone (a
    `termscript.Selection`), seconds in place of minutes, before any
    stress.

## Open

| Test | Failure | Seen | Notes |
| --- | --- | --- | --- |
| `internal/browsertest` `TestCDPLost` | "the call took 6.866458583s to fail" (`cdp_test.go:365`; the bound is 5 s) | 2026-12-23 | The file-dates change's full run. Passed alone ×3 in 0.00 s. A wall-clock bound under the suite's load. **Presumed fixed 2026-12-27** (Phase 208 subtask 3): its fake server's listener is `forksafe`'s, so a Chrome started beside it can't inherit the connection the test waits to see closed. Not reproduced, so it stays here until full runs have gone without it. |
| `internal/console` `TestSpawnHostNoWait` | "SPAWN waited: \"late\\nGOVAX-E-HOSTCMD, host command sh -c ... failed\\n-GOVAX-I-REASON, exit status 2\\n\"" (`spawnhost_test.go:144`) | 2026-12-29 | Phase 212 subtask 1's full run (the console package took 165 s under the load, 70 s alone). Passed alone ×3. The host command sleeps 0.2 s, and the test expects two SPAWN commands to return before it ends: a wall-clock bound under the suite's load, the test's own. |
| `internal/multitest` `TestSystemMode` / `TestBrowserEDT167Oracle` | "govaxTerminal is not defined", after Chrome's `net::ERR_NETWORK_CHANGED (http://127.0.0.1:62061/bytelog.js)` | 2026-12-30 | Phase 213 subtask 2's full run. Passed alone in 27 s. Chrome dropped the load of one of the page's modules, so the page never made its test hook: Chrome reports a change of the host's network interfaces to every request in flight, loopback ones too. The host's, not govax's, unless it comes again; a browser test's `Open` could load the page again when a module fails this way. |
| `internal/webline` `TestConn177Oracle` | "conn177 case C04, piece 10 (TYPE \"C177Q7ZK3W\"): the login as C177 wrote \"\", VMS \"\\r\\n\"" (`oracle_test.go:145`) | 2026-12-30 | Phase 214 subtask 4's full run (the webline package took 20 s). Passed alone ×5 in 1 s. The piece is the password typed at the login dialog, and what the line wrote was read before the dialog's line end came: the oracle's reading of a piece's output against the dialog's writes, not looked into yet. `TestWeb180Oracle`'s fix (under "Fixed") gave those oracles a clock of their own, and this one may want the same. |
| `internal/console` `TestCPUTime_subprocessHostProgram` | "the job was charged 177 ms of 590.51475ms, want next to none" (`cputime_test.go:298`; the bound is 100 ms) | 2026-12-30 | Phase 214 subtask 9's full run (the console package took 154 s). Passed alone ×3 in 1.3 s. The job runs `SPAWN/HOST sleep 0.4`, which took 590 ms under the load, and the job's own CPU time is held to a fixed 100 ms: a wall-clock bound under the suite's load, the test's own, unless the charge includes time that the process waited for the host. Not looked into. |
| `internal/webline` `TestKeepAlive` | "the answering browser was taken to be lost" (`line_test.go:399`; 200 ms intervals, 600 ms to answer) | 2027-01-01 | The date masks' check: two whole suites at once, at other dates (the host's load over 60). Passed alone in under 1 s. The answering goroutine stalled past the 600 ms: a wall-clock bound under load, the test's own. |
| `internal/dclcmd` `TestOffloadHostProgramKills` | "the program ran 9.976125667s, the grace being 2s" (`hostprogram_test.go:90`; the bound is the grace and 5 s) | 2027-01-01 | The same two suites at once. Passed alone in 2 s. A wall-clock bound under load, the test's own. |
| `internal/termscript` `TestWaitQuiet` | "quiet after 61.28375ms", "raw \"\"" (`session_test.go:509`) | 2027-01-01 | The date masks' last check, two whole suites at once again. Passed alone ×20. The fake terminal's output, due at 20 ms, came after the 60 ms of quiet the test waits for: a wall-clock bound under load, the test's own. |

## Fixed

- **`internal/multitest` `TestDrivenConsoleKeys`** (no message: its
  child spun at 100% of a CPU for 4 min 40 s until it was sent SIGQUIT,
  the main goroutine in `RunConsole` → `console.RunDriven` → `Dispatch`;
  2026-12-28, Phase 209 subtask 5's full run of eleven packages; passed
  alone, in three more runs of the package, and in 7,650 copies under
  `tools/flake`'s hogs and stalls). **A fault of govax's.** The test
  types `RUN LOOP`, and its Ctrl/Y as soon as the line's echo is seen.
  At a driven console a Ctrl/Y typed after a command's line has ended
  is held for the command's image (`consoleKeyRoute`, on the line's
  goroutine). But DCL forgot "a key left from the last command" only
  after its prompt's read was armed, on its own goroutine, and a line
  and a Ctrl/Y that both came between the arming and the forgetting
  lost the Ctrl/Y: the image ran on, for good. Load alone, and stalls
  of the whole process, don't open that window; the script's
  goroutine must run twice while DCL's is kept off a processor.
  Forced with a 20 ms sleep between the two steps, the test stalled
  every time. Fixed: the forgetting comes before the read is armed
  (`beginPrompt`), under a lock the route takes too, and the route
  tells a key typed before the prompt's line ended (the driver's
  alone) from one typed after (held) by the driver's count of lines
  read (`Terminal.LinesRead`), which changes under the lock the key is
  handled under. With the sleep left at the old place the test passes;
  it now also types a line and its Ctrl/Y together. Second question,
  open: the script's deadline hangs the console's line up, which
  doesn't stop an image that process 1 runs, so a stall of this kind
  lasts until the test binary's own timeout.

- **`internal/multitest` `TestRunScriptCases`** (capture lacks
  `"# 5 CASE C01 \"one\" skipped\n# 1 SETUP\n"`, with the prompt's `:
  <NUL>$<SP>` between the two notes; 2026-12-27, the package run with
  the race detector in Phase 208's close-out). The test's fault,
  subtask 8's again: it wanted two of the capture's notes on adjacent
  lines, and the session's output comes between notes when it comes.
  The test looks at the notes alone. Fixed 2026-12-27 (Phase 208
  subtask 15e).
- **`internal/multitest`'s browser tests under the race detector**
  (`TestBrowserScript`, the `TestBrowserEDT...` oracles,
  `TestBrowserFit184`, `TestBrowserScriptCorpus`: "WARNING: DATA
  RACE", a read in `multitest.Web.Reading` against a write in
  dclshell's `useShell`; 2026-12-27). The harness's fault: a browser
  test's goroutine reached the system through the console's current
  DCL (`C.RTL`) while the machine, on another goroutine, changed which
  DCL that is. `Web` keeps the system it was started with. Fixed
  2026-12-27 (Phase 208 subtask 15e).
- **`cmd/govax` `TestHeadless`** ("govax ended with signal:
  terminated", the log ending "the system is down",
  `headless_e2e_test.go:115`; 2026-12-27, the package run with the
  race detector in Phase 208's close-out). A fault of govax's: it
  stopped catching SIGTERM and SIGHUP when its shutdown was finished,
  with the listeners' close and the terminal's restoring still to
  come, and the test's second SIGTERM, 20 ms after the first, came
  then and killed it. The race detector only made that last stretch
  long enough to hit. A govax process now keeps the signals caught to
  its exit: the first again within a second is ignored, any other
  forces the exit. Forced with a pause after the catching stopped: 3
  runs of 3 failed. `TestSignalsKeptToExit` holds it. Fixed 2026-12-27
  (Phase 208 subtask 15d).
- **`internal/multitest` `TestShutdownInCommand`** ("ALICE: deleted
  true, line hung up false", `shutdown_test.go:183`, in
  `TestSystemMode`'s run; 2026-12-27, the second macOS full run of
  Phase 208's close-out). An order in govax's terminal driver, with no
  harm to a user in it: the goroutine that sends a closed terminal's
  last output said the output had drained and then hung the line up,
  and the test, which waits for the output (`Transcript`) and then
  asks, asked between the two. govax's own end waits for the hang-up
  itself. The line is now hung up before the drain says it is done, as
  a console line given back already was. Forced with a pause between
  the two steps: the recorded message, and `TestMilestone`'s too.
  `TestOutput_endedBeforeDrained` holds the order. Fixed 2026-12-27
  (Phase 208 subtask 15c).
- **`internal/sshline` `TestCloseLeavesSessions`** ("read \"\", want
  \"still here\" in it"; one of 60 copies of the whole package under
  `tools/flake`, 2026-12-27). A fault of govax's, a small one: the
  server answered a session's "shell" request before it took the
  connection off its list of pending ones, and a `Close` that came
  between the two closed a session whose client had been told it had
  begun. The connection is taken off the list first. Forced with a
  pause between the two steps: the recorded message. Fixed 2026-12-27
  (Phase 208 subtask 15b).
- **`internal/sshline` `TestServeAfterClose`** ("the listener is still
  open after a Serve that came after Close"; 2 of 60 copies of the
  whole package under `tools/flake`, 2026-12-27). The test's fault: it
  asked by dialing the address. A process that starts another has, for
  a moment, a forked child that holds a copy of every socket, the
  listener's too, and the host goes on taking connections at a
  listener the parent has closed until the child becomes its program
  (it then resets them). A program that only listens, closes, and
  dials gets through 5,347 times in 20,000 while eight goroutines
  start `/usr/bin/true`, and never without them. The test asks the
  listener: its `Accept` says closed. Fixed 2026-12-27 (Phase 208
  subtask 15b).
- **`internal/sshline` `TestKeepAlive` (again)** ("a client that
  answers was hung up"; one of 17 copies of the whole package under
  `tools/flake`, and one of 120, 2026-12-27). The test's fault, the
  one its 2026-12-19 fix left: a ticker's intervals, 200 ms and three
  of them to answer in, which a client's answer through the test's
  proxy outlasted on a host that busy (forced with the proxy 350 ms
  late each way; 250 ms passes). The test makes each interval's end
  itself (`Config.keepAliveTicks`) when the answer before it has come
  (`keepAliveAnswered`), and counts: six intervals answered, then the
  question, two unanswered with the client kept, and the third that
  hangs up. An off-by-one either way in the count fails it. Fixed
  2026-12-27 (Phase 208 subtask 15b).
- **`internal/sshline` `TestSSHLogin`** ("no LOGOUT report", the text
  ending at the prompt before LOGOUT's echo; one of 120 copies of the
  whole package under `tools/flake`, 2026-12-27). The test's fault, in
  its helper: the session's end (`sess.Wait`) was told to the test by
  one goroutine while another was still copying what the session wrote
  last. The end is told when the copying is done. Forced with the copy
  150 ms late. Fixed 2026-12-27 (Phase 208 subtask 15b).
- **`internal/webline` `TestBrowserKeypad`** ("KP5 held under DECARM's
  reset sent \"555\"", `browser_test.go:1182`; 2026-12-27, the macOS
  full run of Phase 208's close-out. Under `tools/flake -stall 400ms`,
  11 of 80 copies: "KP5 held 0.8 seconds sent 2 5's"). The test's
  fault: it held the on-screen key for 0.8 s of its own clock, waited
  0.1 s, and took what the host had as all the page had sent. On a
  busy host the page repeated late (two 5's, not three), and 5's of the
  first hold reached the host after the test had counted, so the second
  hold, which sends one, was charged with them. Reproduced with the
  host's reads a quarter second late: both messages. The first hold now
  lasts until three 5's have come; the second is 0.8 s of the page's
  own time, in one script; and each count waits until the host has
  every byte the page says it sent (`govaxTerminal.sent().end`). With
  the page made to repeat under DECARM's reset the test fails as it
  should. Fixed 2026-12-27 (Phase 208 subtask 15a).
- **`internal/dclshr` `TestTypeSelection`** ("TYPE [...]*.TXT/SINCE:"
  and "/MODIFIED/SINCE=TODAY": TYPE.EXE typed nothing where Go's TYPE
  typed the three files; 2026-12-20 23:59). The test's fault, and no
  accident of the hour: its two systems count instructions into system
  time, and the one that runs TYPE.EXE gains about 6 s a command on the
  other, four minutes by the test's end, so any run in a day's last
  minutes put a midnight between them. Both run on one clock of the
  test's own (`selectionClock`). Reproduced by moving the systems'
  clocks to 23:58:30. Fixed 2026-12-27 (Phase 208 subtask 14).
- **`internal/console` `TestControlY_image`** ("ON CONTROL_Y: output
  \"\" ...; want \"done\\n\""; 2026-12-25) **and
  `TestSubprocessControlY_noControl`** (failed after 20.3 s;
  2026-12-19). The tests' fault: a Ctrl/Y typed 20 ms, or 100 ms, after
  the command was dispatched, which on a busy host is before the
  procedure's `ON CONTROL_Y` or `SET NOCONTROL=Y`, or while process 1
  is still in SPAWN (`TestSubprocessControlY_nested`, 1 of 100 copies
  under `tools/flake -stall 300ms`). The images write a line as they
  begin, and the key is typed when it has been written
  (`cue_test.go`: `cuedSpinSource`, `cueBuffer`, `typeCtrlYOnCue`).
  Fixed 2026-12-27 (Phase 208 subtask 11).
- **`internal/multitest` `TestMNT193Oracle`** (case G03: SHOW
  SYSTEM/BATCH showed the batch job's state COM where VMS's record has
  LEF; 2026-12-19 to 2026-12-27, in either mode). govax's fault, in
  what it shows: the job was in its wait, but an idle system makes each
  waiting process computable for a moment, up to 20 times a second, to
  try its wait again (`retryWaiters`), and a user's SHOW SYSTEM run in
  that moment showed it. A retried process is shown in its wait until
  it has the CPU (`shownState`; corevms's
  `TestWaits_retryShownWaiting`). Load didn't reproduce it (120 copies
  of the case alone); a 30 ms pause after the retry did, 3 runs of 4.
  Fixed 2026-12-27 (Phase 208 subtask 10).
- **`cmd/govax` `TestConsoleTerminalKeys`** ("govax never wrote \"$ \""
  after 30 s, after `RUN LOOP` and Ctrl/C; 2026-12-08 and 2026-12-13;
  the row here said "at its HALF/Interrupt step", which was a
  misreading). govax's fault: the test types its Ctrl/C when it sees
  RUN's echo, and on a slow host that is before the image has begun; a
  run that begins forgot a pending Ctrl/C, so the key the terminal had
  echoed did nothing. A key typed after a command's Return is now held
  for the command (`Engine.HoldAttentionKey`), and a session's DCL keeps
  one too, where both keys had been lost. Load didn't reproduce it; the
  Return and the key typed together did, every time
  (`TestConsoleKeyBeforeImage`, multitest's
  `TestSessionKeyBeforeCommand`). Fixed 2026-12-27 (Phase 208 subtask
  9).
- **`cmd/govax` `TestProbeRunGovax`** ("keep true: 0 mounts, want 1",
  and "keep false"; 2026-12-19 to 2026-12-21). The test's fault: it
  counted the capture's lines that begin `| MOUNT/SYSTEM`, and on a
  busy host the note of the next statement fell after the echo's first
  character (`: M`, then `| OUNT/SYSTEM...`). It counts the command in
  what the session was sent (`termscript.DecodeCapture`). Reproduced
  with `tools/flake -hog 54` (7 of 400). Fixed 2026-12-27 (Phase 208
  subtask 8).

- **`internal/multitest` `TestScriptTerminalWaitInput`**
  ("WaitingForInput held while LOOP.COM was writing"; 2026-12-13). The
  test's fault: it asked whether the session waited for input once it
  had seen the procedure's tenth line, and a script goroutine kept
  waiting a few hundredths of a second asked after the procedure was
  done, when yes is right. The answer is now judged by the output taken
  just after it. Reproduced with `tools/flake -procs 1` (74 of 80).
  Fixed 2026-12-27 (Phase 208 subtask 7).

- **`internal/multitest` `TestGet190Oracle`** (cases G18+G19: govax
  had `C\b \bD\r%DCL-W-ABVERB` where VMS has `D\r\n\r%DCL`, the echo
  of a Return typed ahead to DCL missing; 2026-12-17 to 2026-12-24, in
  full runs) **and `TestGet190bOracle`** (V34 began `IL V11` where
  VMS's has `\r\x00$ IL V11`, and V27 and V36 the like: a prompt
  counted with the case before; 2026-12-20 ×2). The tests' fault, one
  cause: a case that leaves keys typed ahead ends with output still to
  come, which fell in the next case, in the case itself, or between
  the two, where the record's reader dropped it. Nothing was lost at
  the terminal. Fixed 2026-12-27 (Phase 208 subtasks 5 and 6):
  `termscript`'s `Record.Settled` counts what a case owes with that
  case wherever it fell, and fifteen oracles take their cases from it.
  Reproduced with a temporary pause before each CASE statement.
  `TestGet190Oracle`'s other messages on this list ("a $GET took 31902
  hundredths of a second, VMS's 264", reads timed out before their keys
  were typed, "G> " not seen within 20 seconds) were the host asleep,
  its display asleep, or a 10-core host at a load of 11 to 15 beside
  two other test groups: the probe's reads are timed on the host's
  clock. Run the package under `caffeinate -disu` on an unattended
  host; that part is the host's, and not fixed.

- **`internal/corevms` `TestIdleHost_timer`, `TestIdleHost_wakeUp`**
  ("idle took 124.192625ms, want about the timer's 20 ms"; "idle took
  123.517291ms, want the wake-up to end its wait well before 50ms";
  2026-12-20). The tests' fault: one call of `idle` timed on the host's
  clock against a bound of 50 ms, which a goroutine kept waiting to run
  fails as a wait nothing ended does. A round that takes the limit shows
  nothing and is run again, up to 20 times; a wait nothing ends fails
  them all. Reproduced with `tools/flake -stall 60ms -hog 36` (9 of
  300). Fixed 2026-12-27 (Phase 208 subtask 13).

- **`internal/webline` `TestBrowserPasteCopy`** ("a paste of 1,000
  bytes was sent at once"; "it didn't come: 882 bytes of the paste";
  2026-12-15 to 2026-12-21, the most frequent on the list). Two causes.
  The first message was the test's fault: it asked whether the page was
  pasting in a second call of the browser, after a paste of 120 ms was
  over on a slow host; the paste and the question are one script now.
  The second was the page's: a paste begun before the page's socket was
  open lost its first 128 bytes and sent the rest. A paste made while
  the page isn't connected is now not sent (`main.js`'s `pasteText`),
  and the test makes the case. Fixed 2026-12-27 (Phase 208 subtask 12).

- **`internal/webline` `TestBrowserPage`** ("Chrome didn't open its
  DevTools port in 30s"; 2026-12-15, and any browser test under
  `tools/flake -run . -p 6`). The harness's fault: Chrome writes its
  port's file seconds after it says the port is open on a busy host, and
  30 s is too little for a Chrome started among eighty. `browsertest`
  reads either and waits 2 minutes. Fixed 2026-12-27 (Phase 208 subtask
  12). Seen again 2026-12-28 (Phase 210 subtask 10's full run):
  `TestBrowserReconnect`, "starting the browser: Chrome didn't open its
  DevTools port in 2m0s:", with nothing of Chrome's output after the
  colon, in a `go test ./...` whose other 133 packages passed. Alone it
  passed in 0.9 s. Not run to ground: a Chrome that never starts in two
  minutes is not a slow one, so the next look is at what Chrome wrote
  and whether its process was alive.

- **`internal/webline` `TestWeb180Oracle`, `TestWeb180bOracle`** (govax
  wrote "Error reading command input / Timeout period expired" where
  VMS's record has a prompt waiting: cases P0C, D02, K02, U0Y;
  2026-12-14 to 2026-12-21). The test's fault: the oracle ran the dialog
  on the host's clock with LGI_RETRY_TMO shortened to 2 s, and a starved
  host took longer than that to type a case's pieces at one prompt.
  Fixed 2026-12-27 (Phase 208 subtask 4b): the dialog's clock is the
  oracle's own (`webline.Config.Clock`), moved only where the record
  says VMS timed out. Reproduced with `tools/flake -run . -p 6` on the
  whole package. The oracle's `waitFor` could also hang for good (a
  deadline worked out after its timer was started); fixed with it.

- **`internal/multitest` `TestConsoleDialogStop`** ("the budget of
  1m0s passed: no "Username: ""; 2026-12-15, 2026-12-20). The test's
  fault: it typed a Return and then took its place in the console's
  text, so a dialog that had answered already had its prompt before
  that place, and the wait never saw it. Fixed 2026-12-27 (Phase 208
  subtask 4a): the place is taken before the key is typed.

- **`internal/sshline` `TestLoginGrace`, `TestPendingLimits`** ("the
  connection wasn't closed by the server: ... i/o timeout" after 5 s;
  "the second connection read "", i/o timeout; want it closed at once";
  2026-12-06 to 2026-12-21). govax's fault on macOS, through Go's
  library: Go accepts a connection and marks it close-on-exec in two
  steps with no lock against a fork, so a child process started in
  between (the package's other tests run `sleep 5` and `sleep 30`)
  inherited the connection and kept it open until it ended, whatever the
  server closed. Fixed 2026-12-27 (Phase 208 subtask 3; SECURITY.md,
  S1-17): `internal/forksafe`'s listener, which both servers wrap theirs
  in. Reproduced only with the whole package in each copy
  (`tools/flake -run .`), about 1 copy in 25; none in 200 after.

- **`internal/webline` `TestCloseServer`** ("the pending connection at
  Close: states "", close code 0", `line_test.go:453`; 2026-12-27, one
  of 400 copies under `tools/flake`, never seen in a full run). govax's
  fault: `Server.Close` closed outright a connection that was admitted
  but whose line the server hadn't recorded yet, though the browser
  could already have the upgrade's answer. Fixed 2026-12-27 (Phase 208
  subtask 2b): Close leaves it to its upgrade, which tells it
  "shutdown"; `TestCloseDuringUpgrade` holds the order.

- **`internal/webline` `TestHalfOpenFlood`** ("a half frame's
  connection wasn't closed", `security_test.go:77`; 2026-12-27, Phase
  207's close-out). govax's fault: `Line.lost` told the login dialog
  that the connection had gone before it marked the line hung up, and
  the server, finding a failed dialog on a line not hung up, refused the
  line: the page was sent "refused" and the connection stayed open for
  closeGrace. Fixed 2026-12-27 (Phase 208 subtask 2): the line is marked
  hung up first; `TestLostLineIsHungUp` holds the order. The test's own
  LoginGrace of 500 ms, which 34 connections could outlast on a loaded
  host ("a WebSocket past MaxPending: <nil>, want 503"), is 2 s.

- **Four tests a Linux (Debian) run failed, 2026-12-19**, three of them
  timing that macOS's scheduling hid; each reproduced in
  `tools/dockertest` (Linux in a container) and then held 300 runs
  there. `cmd/govax` `TestMultiuserEndToEnd` ("the statistics have no
  \"    Null Process Time: \"", the output cut off mid-statistics):
  `exitStatus` waited for the process, not for the goroutine reading
  the pseudo-terminal, and the test then read what had come so far; it
  now waits for the reader too. `cmd/govax`
  `TestConsoleOneShotAtTerminal` ("govax ended (<nil>) before writing
  \"NAME=JOH\n\""): govax's own bug, a one-shot command's last lines
  still in the driven terminal's output queue (a goroutine sends it)
  when govax exited; `drivenConsole.close` waits for the queue
  (`corevms.Terminal.Settle`) before giving the terminal back.
  `internal/console` `TestLendWhileReading_alone` ("returned after
  46.1ms, before the line"): `awaitLine` set its 50 ms timer before
  taking the start time; it takes the start first. `internal/webline`
  `TestCertificateOwnRemade` ("Serve: use of closed network
  connection", about one run in six on Linux): the test's cleanup could
  Close the server before the goroutine calling Serve had run, and
  Serve then returned `net.ErrClosed`; a Serve after Close now closes
  its listener and returns nil, as its comment says.

- **`internal/sshline` `TestKeepAlive`** ("a client that answers was
  hung up", `server_test.go:693`; 2026-12-19, a full run on the author's
  Linux x86-64 box after the fixes above). With 50 ms keep-alives and
  KeepAliveMax 3 the client had 150 ms to answer, and a client or relay
  goroutine stalled longer was dropped: `TestSSHIdleAndKeepAlive`'s
  cause. Fixed the same day: 200 ms intervals (600 ms to answer) and a
  1 s wait; webline's `TestKeepAlive` (40 ms, 120 ms to answer) the same.
- **`internal/console` `TestLink_*`, `TestLinkShareable`,
  `TestLinkAgainstGovaxShareableImages`** (an image header differing at
  0xA8). Tests set `dclcmd.BuildVersion` while others linked. Fixed in
  c0b21bc9 (2026-12-02): a test that sets a package variable runs in a
  process of its own (`testproc.Isolate`).
- **`internal/console` `TestStopImage`, `TestSpawnCommand`** (the
  subprocess not far enough along). A level-0 `Dispatch` lends the CPU
  for at most 50 ms of host time (`promptLendLimit`), and a host stall
  ends it early. Fixed in 0618dd39 with `lendUntil`
  (`internal/console/dcllend_test.go`).
- **`internal/multitest` `TestSystemMode` / `TestShowSystemSessions`**
  ("the null process's time grew by N units across a WAIT of 0.3
  seconds"; N was 2,995,003 once). The test assumed the null process gets
  the whole wait, but DCL's instructions between setting WAIT's timer and
  waiting are charged to SYSTEM, and a host stall stretches them. Given a
  10 ms allowance 2026-12-06 (Phase 150 subtask 8).
- **`internal/sshline` `TestRunHostProgram`** (the test's timeout, in
  `readUntil`). Its first `readUntil` could take both lines ("TERM=..."
  and "24 80") in one read, and the helper keeps nothing past its
  target, so the second wait never ended. Fixed 2026-12-06 (Phase 150
  subtask 6). The other `readUntil` pairs in sshline wait on events
  triggered between them.
- **`internal/multitest` `TestPrintingMultiuser`** (its 60 s budget out
  on "Total of 1 file."). A print job's host copy appears before the job
  controller sees the command end and deletes /DELETE files, and the
  test's one DIRECTORY ran between. Fixed 2026-12-10 (108cfad1) with
  `TypeWhen` on SYS$PRINT empty in the queue database: a print test
  waits for the job, not the host file.
- **`internal/sshline` `TestSSHIdleAndKeepAlive`** (EOF at its first
  wait; twice 2026-12-12, Phase 172). Keep-alives every 20 ms with
  KeepAliveMax 2 dropped a client goroutine stalled about 40 ms. Fixed the
  same day: 100 ms keep-alives, KeepAliveMax 3, a 1 s wait.
- **`internal/console` `TestWait`** ("WAIT interrupted: <nil> after
  1m0s"; 2026-12-13, Phase 178 subtask 3). Its Ctrl/Y fired 50 ms after
  the procedure started, which under a stall was before the procedure
  reached `WAIT 00:01:00`, so the whole minute passed. Fixed 2026-12-15:
  `typeCtrlYUntil` (`dclcontroly_test.go`) types Ctrl/Y every 10 ms until
  a host file the procedure makes after WAIT exists, with 20 CONTINUE
  lines for early prompts; `TestWait_advancesClock` too.
- **`internal/console` `TestControlY_levelZero/CONTINUE`** (no message:
  the child spun at 100% CPU until the 25-minute timeout; 2026-12-15,
  Phase 184's close-out). Its two Ctrl/Ys were 50 ms apart on a timer;
  under load the second landed while DCL was still taking the first, so
  CONTINUE resumed the endless image for good. Fixed 2026-12-15: the
  test's `cueReader` (`controlyzero_test.go`) types each Ctrl/Y again
  and again until DCL's next read, under a lock (a key typed while DCL
  reads its Ctrl/Y level is dropped, so a cue at the read itself doesn't
  work).
