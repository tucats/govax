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
    next read (`cueReader`, `controlyzero_test.go`). One Ctrl/Y on a
    timer races.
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
  - Where only the host's clock can tell (a wait ended before its
    limit), the clock judges the rounds the host didn't hold back: a
    round at or past the limit is run again, and the fault, which makes
    every round late, fails them all (`idleRounds`).

## Open

| Test | Failure | Seen | Notes |
| --- | --- | --- | --- |
| `internal/multitest` `TestGet190bOracle` (in `TestSystemMode`) | case V34: govax's capture began `IL V11` where VMS's has `\r\x00$ IL V11`: the prompt before the case's first line counted with the case before; again in Phase 197 subtask 4's full run, cases V27 (the prompt missing from its start) and V36 (an extra prompt at its end, the same prompt counted with the case before) | 2026-12-20 ×2 | Phase 196 subtask 11's full multitest run, beside a `TestConsoleDialogStop` failure. `TestSystemMode` passed alone. The second time it passed alone (167 s). |
| `internal/multitest` `TestGet190Oracle` | cases G18+G19: govax wrote `C\b \bD\r%DCL-W-ABVERB` where VMS has `D\r\n\r%DCL`: the echo of a Return typed ahead to DCL lost | 2026-12-17 ×2, 2026-12-20 ×3 (Phase 196 subtasks 3, 8, and 16, full multitest runs: G18+G19 differing each time, and in subtask 3 an earlier failure whose message wasn't kept; passed alone after subtasks 8's and 16's), 2026-12-22 (Phase 202 subtask 20's full run, in `TestSystemMode`; passed alone, 143 s), 2026-12-24 (Phase 205 subtask 4's full run, alone and in `TestSystemMode`, and twice more alone: `a $GET took 31902 hundredths of a second, VMS's 264` and the like in G02, G04, G08, G10, G11, G12, G15, G21, and G11's read timed out before its line was typed; this time the cause was found: the host was idle and went to sleep while the test waited on its real-time reads, `go test` reporting 140 s of test in 9 and 14 minutes of wall clock; passed, 144 s, under `caffeinate -i`, which keeps the host awake; again that day in Phase 205 subtask 6(e)'s full run, under `caffeinate -i`, with the three test groups running at once on a 10-core host (the usual one has 18) and its load average at 11 to 15: first `go test ./internal/multitest` wrote nothing for 21 minutes, its test processes idle, and was stopped; run again at once, with the load still high, it failed alone and in `TestSystemMode` in 206 s: `G01: a $GET took 806 hundredths of a second, VMS's 296`, G11's and G05's reads timed out (`STS=%X000181B0`) before their lines were typed; it passed alone on a quiet host, 258 s; and again in Phase 205 subtask 9's full run, alone and in `TestSystemMode`, the 10-core host's load average near 7 with its own backup and indexing at work after the measurements: `"G> " not seen within 20 seconds` in one, `G25: a $GET took 92994 hundredths of a second, VMS's 801` and six more like it in the other; both passed alone, 143 s and 211 s. Two more full runs of the package that evening failed the same way or stalled, its test processes idle for minutes, the second under `caffeinate -i`: with the host's display asleep its timers ran many times late (an 8-second read took 91 s). The package passed whole, 303 s, under `caffeinate -disu`, which keeps the display awake too: the way to run it on an unattended host) | Phase 190 subtask 9, its first and fourth rounds. The carriage return a finished line owes is written; only the editor's queued `\r\n` is lost. Looked for and not found (Phase 190's doc, "Where things stand": a next look would log the driven line's writes and the capture's events with times until it fails). |
| `internal/multitest` `TestMNT193Oracle` (in `TestSystemMode`, and on 2026-12-27 in both modes) | case G03: SHOW SYSTEM/BATCH shows the batch job's state COM where VMS's record has LEF | 2026-12-19, 2026-12-21, 2026-12-22, 2026-12-26, 2026-12-27 | The job is caught before it reaches its operator-assisted mount wait. `TestSystemMode` passed alone. |
| `internal/console` `TestControlY_image` | "ON CONTROL_Y: output \"\", level 0, image active false; want \"done\\n\", 0, false" (`controlyimage_test.go:98`) | 2026-12-25 | Phase 205 subtask 13's full run, the console suite and the other packages together on the 10-core host. Passed alone. Its Ctrl/Y is typed from a goroutine 20 ms after the procedure is dispatched; under load that is before the procedure's `ON CONTROL_Y` is established, so DCL takes the key with nothing to run. The same timer race as `TestWait`'s and `TestControlY_levelZero`'s (under "Fixed"): the cure is a key typed on a cue, not a timer. |
| `internal/console` `TestSubprocessControlY_noControl` | failed after 20.3 s; only the FAIL line was kept | 2026-12-19 | Passed alone ×3 in 1.6 s. Likely another Ctrl/Y timer race (see the patterns above). |
| `cmd/govax` `TestProbeRunGovax` | "keep true: 0 mounts, want 1" (`probe_test.go:530`): with `--keep-connected`, neither probe's capture showed the shared exchange's `MOUNT/SYSTEM` | 2026-12-19, 2026-12-20, 2026-12-21 | A macOS full run after the 2026-12-19 Linux fixes (under "Fixed"). Passed alone ×20. On 2026-12-20, "keep false: 0 mounts, want 1" (`probe_test.go:607`), the other half of the loop, in a run of eight packages at once (multitest's 206 s among them); passed alone and in three runs of the package. Again "keep true: 0 mounts, want 1" (`probe_test.go:607`) in Phase 200 subtask 9f's full run (2026-12-21); passed alone and with its package. |
| `internal/dclshr` `TestTypeSelection` | "TYPE [...]*.TXT/SINCE:" and "TYPE [...]*.TXT/MODIFIED/SINCE=TODAY:": TYPE.EXE typed nothing where Go's TYPE typed the three files (`selection_test.go:100`) | 2026-12-20 23:59 | A run across midnight (Phase 200 subtask 7): the files were made before 00:00 and one of the two systems read TODAY after it. Passed alone at 00:00:05. The two TYPEs may read the day from different clocks (the VAX's and the host's); a fix would make the files' dates and TODAY one clock's, or keep the test off midnight. Since 2026-12-23 a volume's file dates are the system's clock (`rms/volclock.go`), the first half of that fix; open until a run across midnight passes. |
| `internal/browsertest` `TestCDPLost` | "the call took 6.866458583s to fail" (`cdp_test.go:365`; the bound is 5 s) | 2026-12-23 | The file-dates change's full run. Passed alone ×3 in 0.00 s. A wall-clock bound under the suite's load. **Presumed fixed 2026-12-27** (Phase 208 subtask 3): its fake server's listener is `forksafe`'s, so a Chrome started beside it can't inherit the connection the test waits to see closed. Not reproduced, so it stays here until full runs have gone without it. |
| `internal/multitest` `TestScriptTerminalWaitInput` | "WaitingForInput held while LOOP.COM was writing" (`scriptterm_test.go:117`) | 2026-12-13 | Phase 175 subtask 11. Passed alone ×3 and with its package. |
| `cmd/govax` `TestConsoleTerminalKeys` | "govax never wrote \"$ \"" after 30 s, at its HALF/Interrupt step | 2026-12-13 | Phase 175 subtask 4. Passed alone in 1.7 s. |
| `internal/sshline` `TestCloseLeavesSessions` | "read \"\", want \"still here\" in it" (`server_test.go:577`), after 0.13 s | 2026-12-27 | One of 60 copies of the whole package under `tools/flake` (Phase 208 subtask 3), before `forksafe`; none in 200 copies after. Never seen in a full run. Cause not known. |
| `internal/sshline` `TestKeepAlive` (again) | "a client that answers was hung up" (`server_test.go:709`), after 1.19 s | 2026-12-27 | One of 17 copies of the whole package under `tools/flake`, before `forksafe`; none in 200 after. Its 2026-12-19 fix (under "Fixed") gave it 600 ms to answer. |

## Fixed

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
  12).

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
