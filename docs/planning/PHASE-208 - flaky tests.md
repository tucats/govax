# Phase 208 — Flaky tests

**Status:** begun 2026-12-27. Under way.

## Goal

Find out why each test in `FLAKY-TESTS.md`'s "Open" table fails in a loaded
run and passes alone, one test at a time, and fix it where the cause is.

The question that matters most is whether the fault is in govax: whether,
on a busy host, govax itself behaves wrongly or at random because something
isn't locked or put in order. A flaky test is the only report of such a
defect we are likely to get. So each entry's verdict says which of these it
was:

- **govax** — the program can do the wrong thing under load.
- **harness** — the test support (`multitest`, `termscript`'s terminals,
  `browsertest`) misjudges when something has happened.
- **test** — the test assumes a time or an order that nothing promises.
- **host** — the host stopped or starved the run (sleep, no processor).

## Rules

1. One test at a time: reproduce it, find the cause, fix it, and hold it
   under the stress that brought the failure. One commit a test, or a group
   of tests with one cause.
2. No fix without a cause. A longer timeout is a fix only when the log here
   says why the old one could honestly run out.
3. A failure that can't be reproduced isn't closed by its absence. It stays
   open, with what was ruled out and what to log next time.
4. A cause found in one place is looked for in the others like it (the web
   line and the SSH line, the two login dialogs).
5. The author's default profile is never used. The tests make roots of
   their own; anything run by hand uses a scratch `HOME`.

## Method

`tools/flake` runs one test many times under stress:

    go run ./tools/flake -run '^TestName$' -n 200 -p 36 ./internal/webline

More copies than processors (`-p`) give load; `-stall 300ms` stops each copy
and its children at random (SIGSTOP), as a host with no processor to give
does; `-procs 1` or `2` narrows the scheduler, which changes the order that
goroutines run in; `-race` builds with the race detector. It keeps every
failure's output. Where stress doesn't bring the failure, a temporary sleep
at the suspected point does (FLAKY-TESTS.md, "Working a flake").

A fix is held by the same command that failed before it, and by a test that
forces the order when the cause is an order in govax.

## The suspects

Grouped by the cause suspected from reading the code, before any was
reproduced; the "Findings" below replace the guess.

| Subtask | Tests | Suspicion |
| --- | --- | --- |
| 2 | webline `TestHalfOpenFlood` | **govax**: a lost line tells its login dialog before it marks itself hung up, so the dialog can end the line as "refused" |
| 2b | webline `TestCloseServer` (new, found by subtask 2's stress) | **govax**: a connection whose upgrade isn't finished when the server closes is cut off, not told of the shutdown |
| 3 | sshline `TestLoginGrace`, `TestPendingLimits` | A connection the server should close, still open after 5 s (**govax**: found, S1-17) |
| 4a | multitest `TestConsoleDialogStop` | The dialog's retry time runs out before the test types (**test**: it looked for the prompt past where it was) |
| 4b | webline `TestWeb180Oracle`, `TestWeb180bOracle` | The dialog's shortened retry time runs out before the test types |
| 5 | multitest `TestGet190Oracle` (G18+G19) | An echo lost: a queued CR LF of the line editor's. The likeliest to be **govax** |
| 6 | multitest `TestGet190bOracle` | A prompt counted with the wrong case: when a capture says "waiting for input" |
| 7 | multitest `TestScriptTerminalWaitInput` | The same question, asked too early |
| 8 | cmd/govax `TestProbeRunGovax` | No `MOUNT/SYSTEM` in either capture |
| 9 | cmd/govax `TestConsoleTerminalKeys` | A prompt that never came after Ctrl/C or Ctrl/Y |
| 10 | multitest `TestMNT193Oracle` | A batch job seen before it reaches its wait |
| 11 | console `TestControlY_image`, `TestSubprocessControlY_noControl` | A Ctrl/Y typed on a timer |
| 12 | webline `TestBrowserPasteCopy`, `TestBrowserPage` | The page asked too late whether it is pasting; Chrome slow to start |
| 13 | corevms `TestIdleHost_timer`, `TestIdleHost_wakeUp`; browsertest `TestCDPLost` | Bounds on the host's clock |
| 14 | dclshr `TestTypeSelection` | A run across midnight |
| 15 | Close-out: full runs under load on macOS and in `tools/dockertest`; FLAKY-TESTS.md and the documents | |

Subtask 1 is this survey, the document, and `tools/flake` (done 2026-12-27).

## Findings

(One section a subtask, as it is done: what was tried, what was found,
the verdict, the fix, and what holds it.)

### Subtask 2: webline `TestHalfOpenFlood` (done 2026-12-27)

**Verdict: govax**, and a second cause that is the **test**'s.

*The failure.* "a half frame's connection wasn't closed"
(`security_test.go:77`): at LoginGrace the test reads each held
connection, expecting its end, and got a message.

*Tried.* 300 copies, 40 at a time, and 200 with stalls and two
processors each: no failure of this kind. The window is a few
instructions wide, so load alone rarely lands in it. A temporary 20 ms
sleep in `Line.lost`, between waking the dialog and marking the line hung
up, brought the failure every time, with the list's message.

*Cause.* `Line.lost` (the connection's end, seen by its reader) set
`ended`, woke the login dialog's `ReadKeys`, and only then set `hung`.
`ReadKeys` fails once `ended` is set, and `Server.session` then asks
`line.HungUp()` to tell a lost line from a dialog that ended by itself,
whose line it refuses. A dialog that ran between the two steps had its
lost line refused: the page was sent `{"state":"refused"}` and close code
1008, `lost` then found the line hung up already and returned without
closing the connection, and the connection stayed open until closeGrace
(2 s). (The write got through after the connection's deadline had
passed because `send` sets a new write deadline.)

*What it meant for a user.* A browser whose connection ended during the
login dialog (the login grace running out on an idle page, most often)
was told "refused" now and then where it is otherwise told nothing, and
its connection was held 2 s longer. Nothing was let in that shouldn't be,
and the pending place was given up either way.

*Fix.* `lost` marks the line hung up first, before `ended` is set and
before anything is woken (`internal/webline/line.go`).

*Held by.* `TestLostLineIsHungUp` (`line_test.go`): 2,000 lines, a
dialog reading without waiting while each is lost; when its read fails
the line must report that it has hung up. Against the old order it
failed in 7 runs of 7; with the fix it passes, as do 150 copies of it
and `TestHalfOpenFlood` with stalls, and 100 with the race detector.

*The same order elsewhere (rule 4).* `internal/sshline`'s `Line.lost`
sets `ended` before `hung` too, but nothing there reads `ended` except
`SetKeys`, and no dialog asks `HungUp` after a failed read: the SSH
package's own code does the login. No fault there.

*The second cause.* Under 40 copies at once the test failed another way
once in 150: "a WebSocket past MaxPending: <nil>, want 503"
(`security_test.go:60`), after 1.18 s. The test makes 34 connections and
then expects a 35th to be refused, with a LoginGrace of 500 ms; on a
loaded host the first held connections had passed the grace, and been
closed, before the last was made. The grace is now 2 s, and the 503
isn't judged when the host stalled the test past the grace. The test
takes 2 s where it took 0.5 s (it runs in parallel with the others).

*A lesson for `tools/flake`.* Tests that make many TCP connections use
up the host's ephemeral ports when hundreds of copies run within 30
seconds (macOS keeps a closed connection's port for twice its 15 s MSL):
"connect: can't assign requested address". That failure is the stress's
own. Run fewer copies of such a test, or wait half a minute between
rounds (`netstat -an -p tcp | grep -c TIME_WAIT` shows the count).

*Found by the way.* One copy in 400 failed `TestCloseServer`, a test not
on the list: subtask 2b.

### Subtask 2b: webline `TestCloseServer` (done 2026-12-27)

**Verdict: govax.** Not on the list: subtask 2's stress found it, one
copy in 400.

*The failure.* "the pending connection at Close: states "", close code
0" (`line_test.go:453`): a connection in its login dialog when the
server closed was cut off, where it is to be told "shutdown" with close
code 1001.

*Cause.* `Server.upgrade` admits a connection (it is in `pending` from
then), writes the upgrade's answer, and only afterwards records the
connection's line in `pendingLines`. `Server.Close` closed outright each
pending connection that had no line yet, "not yet a WebSocket: nothing
to tell it". But the browser may have the answer already: the test's
does, and has sent a key. With the server's goroutine stalled between
the answer and the record, Close cut the connection off, and the
shutdown notice that `upgrade` then sent (it does check for a Close that
came meanwhile) went to a closed connection. A temporary 50 ms sleep
before the record brought the failure every time.

*What it meant for a user.* A browser that connected at the instant
govax shut down showed a lost connection where it should say that the
system shut down. The window is microseconds on an idle host.

*Fix.* Close leaves such a connection to its upgrade, which tells the
line of the shutdown, and gives it a deadline of closeGrace (2 s), so
that a browser that won't take the answer can't hold the upgrade's
write, and the shutdown's `Wait`, for the login grace.
`upgrade`'s tail is now two steps, `upgradeLine` and `serveLine`
(`internal/webline/server.go`).

*Held by.* `TestCloseDuringUpgrade` (`line_test.go`) takes the server's
steps one at a time with Close between the answer and `serveLine`. It
fails against the old Close and passes with the fix; `TestCloseServer`
passes with the temporary sleep in place; 400 copies under load and 100
with the race detector pass.

### Subtask 3: sshline `TestLoginGrace`, `TestPendingLimits` (done 2026-12-27)

**Verdict: govax** (on macOS), by way of a gap in Go's own library.
The finding of the phase so far: SECURITY.md's S1-17.

*The failures.* Both tests connect, send nothing, and wait up to 5 s for
the server to close the connection: at the login grace (100 ms), or at
once for a connection past the pending limit. Both timed out.

*Tried, and what each showed.*

- A detector process beside a full run (`go test ./...`, load average
  55): it slept 10 ms again and again and was never more than 8 ms late
  in 24,000 tries. Load on this host doesn't stop a process for seconds,
  so the 5 s were not the host's.
- The host's power log against the failures' times: the display was on
  for the failures of 2026-12-20 and 2026-12-23. Not the sleeping
  display that stretched `TestGet190Oracle`'s timers.
- 400 copies of the two tests alone, 40 at a time: no failure.
- The whole package's tests in each copy, 12 copies at a time:
  `TestLoginGrace` failed in about 1 copy in 25. So the cause was in the
  process, among the package's other tests.
- Temporary prints in the server and the test: the server's handshake
  ended on time (after 108 ms, "i/o timeout") and it closed the
  connection, yet the client saw the end only at 5.4 s. The package's
  other tests start host programs, `sleep 5` and `sleep 30` among them.

*Cause.* A process that starts another gives the child a copy of each
descriptor it has open; those marked close-on-exec are closed when the
child's program starts, and Go marks every descriptor it makes. On Linux
the accepting call (`accept4`) makes the mark. macOS has no such call:
Go accepts, then marks, and takes no lock against a fork between the two
(`internal/poll/sys_cloexec.go`: "no use of ForkLock here"). A child
forked in that moment inherits the connection unmarked, and so does what
it starts. The server's close then closes only its own copy, and the
far end hears nothing until the child ends: 5 s for `sleep 5`.

A program of 60 lines proved it without govax: a listener that closes
each connection at once, four goroutines starting `sleep 2`, and clients
timing the close. Of 15,096 connections, 23 ended after 2.0 s, the
child's life.

*What it meant for a user.* On a multiuser govax on macOS, a host
program started as someone connected (an editor for EDIT, a print
queue's command) could inherit that person's SSH or web connection.
Their logout, or govax's refusal, then didn't close the connection
until the program ended, and the program held a descriptor of another
user's connection. Rare, since the moment is a few instructions, but a
busy host stretches it.

*Fix.* `internal/forksafe`, a new leaf: `forksafe.Listener(l)` returns a
listener whose Accept accepts and marks the connection while holding
`syscall.ForkLock` for reading, as Go does where it makes a socket. Go's
listener can't be waited on from outside (its raw connection has only
Control), so the wrapper waits on a copy of the listening descriptor and
makes each accepted descriptor a Go connection with `net.FileConn`. On
other systems it returns the listener unchanged. `sshline.Server.Serve`
and `webline.Server.Serve` wrap the listener they are given, so the
tests' servers are covered with govax's.

*Held by.* forksafe's `TestNoChildInherits` (connections closed at once
while `sleep 2` children are started: it failed 3 runs of 3 with Go's
own listener and passes with the wrapper), `TestAccept`,
`TestAcceptMany`, `TestAcceptClosed`. The whole sshline package, 12
copies at a time: 200 copies with no failure, where about 1 in 25
failed before.

*Who else had it (rule 4).*

- `TestPendingLimits` is the same wait on the same server: fixed with
  it. It wasn't seen in the stress, before or after.
- browsertest's `TestCDPLost` ("the call took 6.87 s to fail"): its fake
  server closes a connection and the client is to notice at once, in a
  package whose other tests start Chrome. The 6.87 s would be a Chrome's
  life. Its listener is wrapped now. Not reproduced (60 copies of the
  package without the wrapper), so it stays on the open list as
  presumed fixed.
- webline's tests that wait for a close beside its browser tests' Chrome
  are covered by `Serve`.
- The stress showed two failures of sshline tests once each before the
  fix, and none in the 200 copies after: `TestKeepAlive` ("a client that
  answers was hung up", on the fixed list from 2026-12-19) and
  `TestCloseLeavesSessions` ("read "", want "still here" in it"). They
  aren't explained by this cause, and are noted in FLAKY-TESTS.md.
- Nothing else in Go's library on macOS makes a descriptor in two steps
  without the lock: sockets and pipes take ForkLock, and files are
  opened with the mark.

*`tools/flake`.* Its lesson: a test alone in a process can't show a
fault that needs the package's other tests. `-run .` runs the package
whole in each copy. Its report now names the failed test and the
message above its FAIL line.

*Seen once under this stress and not chased:* browsertest's
`TestChromeClose`, "Chrome didn't end when asked, and was killed", with
8 copies of the package (some 30 Chromes) at once. The suite never runs
that many.

### Subtask 3b: sshline's `Serve` after `Close` (done 2026-12-27)

**Verdict: govax**, small. Noticed while reading for subtask 1; no test
had failed for it on macOS.

`sshline.Server.Serve` called after `Close` returned `net.ErrClosed`,
though its comment promises nil after Close, and it left the listener
open: Close never saw that listener, so nothing closed it. The tests'
helper reports any error from Serve, so a server closed before the
goroutine calling Serve had run would fail its test. webline's Serve had
the same fault and was fixed on 2026-12-19 after a Linux run
(`TestCertificateOwnRemade` in FLAKY-TESTS.md). Serve now closes the
listener and returns nil; `TestServeAfterClose` holds it.

### Subtask 4a: multitest `TestConsoleDialogStop` (done 2026-12-27)

**Verdict: test.**

*The failure.* "the budget of 1m0s passed: no "Username: "", the
console having written `Username: ` and then, when the dialog's time ran
out, "Error reading command input / Timeout period expired".

*Cause.* After the STOP the test typed a Return and then waited for
`Username: ` in the console's text from where the text stood, with the
position taken after the Return was typed:
`await(t, con, len(con.Text()), "Username: ")`. The console's dialog
answers on a goroutine of its own. When it had written its prompt before
the test's next statement ran, the test looked for the prompt beyond it
and waited out its budget. The timeout in the output was the dialog's
own, a consequence. It was not the dialog's timing, which the survey
suspected.

*Tried.* A temporary 300 ms sleep between the Return and the wait
brought the failure with the list's message; with the position taken
before the Return, the test passes with the sleep in place.

*Fix.* The position is taken before the Return is typed, as
`logInAtConsole` already did. No other test in the package takes it
after.

## Progress log

- **2026-12-27, subtask 1.** The survey: every open entry's test read
  beside the code it tests, the suspicions tabled above. `tools/flake`
  written; it builds and passes `go vet`, but hasn't been run on a test
  yet. A baseline full run was started and hadn't finished at this entry.
- **2026-12-27, the baseline.** `go test -count=1 ./...` under
  `caffeinate`, the host otherwise quiet (its load average reached 50):
  all 132 packages passed, multitest in 215 s and console in 150 s. One
  ordinary full run doesn't bring the failures.
- **2026-12-27, subtask 2.** `TestHalfOpenFlood`: a fault of govax's in
  `Line.lost`'s order, fixed, and the test's own short grace. The
  author's instruction from here: go from test to test, a commit each,
  and stop when the author is needed.
- **2026-12-27, subtask 2b.** `TestCloseServer`, found by the stress:
  a connection in the middle of its upgrade at Close was cut off. Fixed.
- **2026-12-27, subtask 3.** `TestLoginGrace` reproduced with the whole
  package in each copy, and run to ground: on macOS a child process
  could inherit a connection as it was accepted. `internal/forksafe`;
  SECURITY.md's S1-17.
- **2026-12-27, subtask 3b.** sshline's Serve after Close, as webline's.
- **2026-12-27, subtask 4a.** `TestConsoleDialogStop`: the test's own
  order, fixed. The web oracles (4b) are next.
