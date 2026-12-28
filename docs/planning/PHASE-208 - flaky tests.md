# Phase 208 — Flaky tests

**Status:** done 2026-12-27. "Where things stand", at the end, has what
was found and what is left.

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
| 4b | webline `TestWeb180Oracle`, `TestWeb180bOracle` | The dialog's shortened retry time runs out before the test types (**test**) |
| 5 | multitest `TestGet190Oracle` (G18+G19) | An echo lost: a queued CR LF of the line editor's. The likeliest to be **govax** (it was the **test**: the echo fell between two cases of the capture, where the record's reader dropped it) |
| 6 | multitest `TestGet190bOracle` | A prompt counted with the wrong case: when a capture says "waiting for input" (**test**: subtask 5's cause, output a case owes falling on either side of the next case's start) |
| 7 | multitest `TestScriptTerminalWaitInput` | The same question, asked too early (**test**: asked too late, after the procedure had finished) |
| 8 | cmd/govax `TestProbeRunGovax` | No `MOUNT/SYSTEM` in either capture (**test**: the echo was there, split over two of the capture's lines) |
| 9 | cmd/govax `TestConsoleTerminalKeys` | A prompt that never came after Ctrl/C or Ctrl/Y (**govax**: a Ctrl/C typed after RUN's Return and before the image began was echoed and then forgotten; at a session's terminal, Ctrl/Y too) |
| 10 | multitest `TestMNT193Oracle` | A batch job seen before it reaches its wait (**govax**: the job was in its wait; the idle loop's retry had made it computable for a moment, and SHOW SYSTEM showed that) |
| 11 | console `TestControlY_image`, `TestSubprocessControlY_noControl` | A Ctrl/Y typed on a timer (**test**: it was; the key is typed when the image says it has begun) |
| 12 | webline `TestBrowserPasteCopy`, `TestBrowserPage` | The page asked too late whether it is pasting (**test**); a paste begun as the page connects loses its beginning (**govax**, the page's); Chrome slow to start (**harness**) |
| 13 | corevms `TestIdleHost_timer`, `TestIdleHost_wakeUp`; browsertest `TestCDPLost` | Bounds on the host's clock (**test**); `TestCDPLost` an inherited connection (subtask 3's, presumed) |
| 14 | dclshr `TestTypeSelection` | A run across midnight (**test**: its two systems keep different time, minutes apart by the test's end, and any run in the day's last minutes put a midnight between them) |
| 15a | webline `TestBrowserKeypad` (new, found by the close-out's full run) | A key held by the test's clock (**test**: it was, and the host's count was taken before the host had read everything) |
| 15b | sshline `TestCloseLeavesSessions`, `TestKeepAlive` (again), and two the stress found, `TestServeAfterClose` and `TestSSHLogin` | A session closed by `Close` in the moment after its shell began (**govax**); a listener asked about by dialing it, a ticker's intervals, a session's end told before its output was read (**test**, each) |
| 15c | multitest `TestShutdownInCommand` (new, found by the close-out's second full run) | A line asked whether it had hung up in the moment after its output drained (**govax**, the order; no one but a test could see it) |
| 15d | cmd/govax `TestHeadless` (new, found by the close-out's run with the race detector) | A second SIGTERM that killed a govax whose shutdown had finished (**govax**: it had stopped catching the signals before it exited) |
| 15e | multitest under the race detector: its browser tests, `TestRunScriptCases` (new) | A data race in the test support, the system reached through the console's current DCL from a second goroutine (**harness**); two capture notes wanted on adjacent lines (**test**) |
| 15 | Close-out: full runs under load on macOS and in `tools/dockertest`; FLAKY-TESTS.md and the documents (done 2026-12-27) | |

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

### Subtask 4b: webline `TestWeb180Oracle`, `TestWeb180bOracle` (done 2026-12-27)

**Verdict: test**, the oracle's use of the host's clock.

*The failures.* Where VMS's record has a prompt still waiting, govax
wrote "Error reading command input / Timeout period expired": cases
P0C, D02, K02, U0Y on the list.

*Tried.* The whole package in each copy, 6 copies at a time (each copy
runs a dozen Chromes, so the host is starved): 19 copies of 40 failed,
among them `TestWeb180Oracle` at P0C and D02 and `TestWeb180bOracle` at
B03 with the list's messages, and the browser's oracles
(`TestBrowserWeb180Oracle`, `TestBrowserConn177Oracle`) the same way.

*Cause.* The oracle types a record's pieces one after another at a
dialog whose LGI_RETRY_TMO it had shortened to 2 s, so that the prompts
VMS let time out do so within the test. A prompt's time runs from the
prompt, whatever is typed. A case types up to seven pieces at one
prompt, each a round trip through several goroutines (and, in the
browser's oracles, through Chrome); on a starved host the pieces took
over 2 s, and the dialog rightly timed out. The dialog was correct each
time: `internal/logindialog` takes the time as an argument and has no
clock of its own.

*Fix.* The dialog's clock at a web line can be given
(`webline.Config.Clock`; the host's when nil), and the oracle gives its
own, which stands still. Where the record says VMS's prompt timed out
(the piece's output has "Timeout period expired"), or that its dialog
had ended by the next piece, the oracle waits until the server's dialog
has had every key typed and waits for more (`oracle.settle`, by the
line's `KeysReceived` and `DialogReading`), and then moves the clock on
by LGI_RETRY_TMO. A prompt now times out where VMS's did and nowhere
else, however slow the host. The oracles are quicker for it: 6 s where
`TestWeb180Oracle` took 11 s, since no time is waited out.

*A second fault, the helper's.* With the first fixed, one copy of the
next 40 hung until the stress's limit, in the oracle's `waitFor`. It
started a timer for its limit and then worked out a deadline from the
clock, a moment later than the timer. Woken by the timer in that
moment, it found its deadline not yet come and waited again, with
nothing left to wake it. The moment is nanoseconds unless the goroutine
is put aside between the two statements, which a starved host does. The
limit's end is now a flag the timer sets under the lock. No other code
in govax waits on a condition with a time limit this way (corevms's
condition waits have no limits).

*Found beside them, in the same runs.*

- `TestBrowserReconnect` (not on the list): "the page's error: network:
  Failed to load resource: net::ERR_CONNECTION_REFUSED (.../icon.svg)".
  The browser fetches the page's icon when it pleases, and the test
  closes its server as soon as the page is connected; a fetch after the
  Close is refused, and the test reported it as the page's error. That
  one refusal is now passed over there.
- The browser tests' fake host wrapped its listener in a recording one
  before the server saw it, so the server couldn't make it `forksafe`'s.
  It is wrapped beneath now: `cut`, which closes connections to play a
  lost network, mustn't have a Chrome holding them (subtask 3).

### Subtasks 5 and 6: multitest `TestGet190Oracle`, `TestGet190bOracle` (done 2026-12-27)

**Verdict: test**, both, with one cause. The terminal driver loses
nothing.

*The failures.* `TestGet190Oracle`, cases G18+G19, the same every time:
govax had `$ C\b \bD\r%DCL-W-ABVERB` where VMS's record has
`$ C\b \bD\r\n\r%DCL-W-ABVERB`, the echo of a Return missing.
`TestGet190bOracle`: V34 began `IL V11` where VMS's has
`\r\x00$ IL V11`, and V27 and V36 the like, a prompt at the end of one
case in place of the start of the next.

*What Phase 190 had found.* The driver had queued the echo (the
carriage return a finished line owes was written, and it is owed only
after that echo), and the queue, its drain, Ctrl/O, and the capture's
writer each keep every byte. All true, and read again here: the driver
is one goroutine's work under one lock, the drain writes its chunks in
order, and nothing else writes to the line.

*Cause.* The bytes were in the capture. The oracle didn't read them.

G18 types `AB`, Ctrl/U, `C`, DELETE, `D`, Return at a `$GET` that
Ctrl/U ends: the rest is typed ahead for DCL. The script's keys go 50
ms apart (SET KEYDELAY), so by the Return, DCL's prompt is long there,
and the case's last statement, a wait for the prompt, is met at once.
The case ends and the next begins, in microseconds, while the Return's
echo is still on its way: it was queued when the key was typed, and a
goroutine of its own carries it to the line. On a quiet host that
goroutine is there first and the echo is G18's. On a busy one it can
come a moment later:

- after G19's first keys: G19's (where VMS's slow line put it, with
  everything else DCL wrote for the line);
- between G18's END CASE and G19's CASE, two statements with nothing
  between them: no case's. `termscript`'s record reader dropped what no
  case held;
- between G19's CASE and its first keys: G19's `Lead`, which the oracle
  left out.

The oracle already compared G18 and G19 as one, for the first of these.
The other two lost the bytes. The window is a few statements wide,
which is why it took a full run's load, and why it was always G18, the
one case of the probe that ends with keys still unechoed.

get190b's is the same with more room. Many of its cases end with a
Return typed ahead for DCL (a read-verify field ends at its last
character, and the Return that follows is DCL's): DCL echoes it and
prompts again. The second prompt needs the machine to run, so at govax
it usually comes after the next case's first keys, as at VMS; on a busy
host the script's goroutine is late and the prompt comes first, into
the case before. The oracle had left out one CR LF at either end of a
case, for the echo; the prompt it couldn't mend.

*Reproduced*, with a temporary pause of 30 ms before each case's CASE
statement is written (and the echo held back 5 ms in the drain):
`TestGet190Oracle` failed with everything G18 owed gone, and
`TestGet190bOracle` failed in V22, V27, and V34 with the list's very
messages.

*Fix.* Two parts, both in `internal/termscript`'s record reader.

- Nothing owed is dropped. What a capture has straight after a case's
  END CASE is the case's `After`, and what it has straight after a CASE
  statement the case's `Early` (`RecordCase`).
- `Record.Settled` gives each case's output with what a case owes
  counted with that case, wherever it fell: its `After`, and, when the
  next case's CASE statement is the capture's next line, that case's
  `Early` and what its first piece has before the echo of the line it
  typed. Where the output falls is a matter of timing; what was written
  is not, and that is what an oracle compares. `TestSettled` holds it
  over eight records that differ only in where the owed output fell.

Both oracles take their cases from `Settled`. `TestGet190Oracle` no
longer joins G18 and G19, and `TestGet190bOracle` no longer leaves out
a CR LF at a case's ends: each case is compared whole. With the
temporary pauses still in, both passed; without them, both passed.

*Rule 4.* Thirteen more oracles in `internal/multitest` gathered a
case's output the same way (its pieces, nothing before them): ans199,
bck196, bck201, dev192, drv198, inc202, mag202, mnt191, ms203, read189,
rms200, rms200b, tp197. None has failed this way, but any of their
cases that leaves a key typed ahead could. They take `Settled` too, and
the whole package passes (202 s). SCRIPTING.md's "Oracles" says to.

*A first rule that was too broad.* `Settled` first moved everything a
capture had between two cases, and all of a case's `Lead`, to the case
before. Three tape oracles failed at once (ans199, drv198, rms200):
VMS's records have the simh console's lines there ("sim> ATTACH ..."),
written when a statement between two cases loads a reel, and those are
no case's, which the oracles had relied on. So only output with no
statement between it and the case's edge is owed; what follows any
other line of the capture stays where it was. The ten oracles that
passed either way are the reason to run them all.

*Not this.* The entry's other messages ("a $GET took 31902 hundredths
of a second, VMS's 264", reads that timed out before their keys were
typed) were found on 2026-12-24 to be the host asleep, or its display:
the probe's reads are timed on the host's clock, and a host that stops
the test's timers fails them. That is the host's, and
`caffeinate -disu` is the answer on an unattended one.

### Subtask 7: multitest `TestScriptTerminalWaitInput` (done 2026-12-27)

**Verdict: test.**

*The failure.* "WaitingForInput held while LOOP.COM was writing".

*Tried.* The test alone, 80 copies with one processor each
(`tools/flake -procs 1 -hog 8`): 74 failed with the message, in a
quarter of a second each.

*Cause.* The script waits until it has seen the tenth of LOOP.COM's
thousand lines and then asks the terminal whether the session waits
for input, expecting no. The thousand lines take the machine a few
hundredths of a second. The script's goroutine, kept waiting that long
(always, with one processor; now and then on a busy host), asks after
the procedure and the command typed ahead are done and DCL is at its
prompt: yes is then the right answer, and the test called it wrong.

*Fix.* The test takes the terminal's output just after it asks. A yes
is wrong only if that output hasn't the procedure's last line yet, for
then the procedure was still writing when the question was asked; with
the last line there, the answer shows nothing and is logged. Checked
against the fault: with `WaitingForInput` made to say yes always, the
test fails ("the output had got to ... LINE 10"). 80 copies on one
processor and 200 under stalls passed.

### Subtask 8: cmd/govax `TestProbeRunGovax` (done 2026-12-27)

**Verdict: test.**

*The failure.* "keep true: 0 mounts, want 1" (and "keep false"): the
test counts the lines of the two probes' captures that begin
`| MOUNT/SYSTEM`, the echo of the command that mounts the shared
exchange volume, and found none, though both probes passed.

*Tried.* The test alone, 400 copies beside 54 spinning goroutines: 7
failed, either way round. With the capture in the message:

    # copier.probe:2.1 TYPE "MOUNT/SYSTEM/NOASSIST DUA1: PROBES"
    : M
    # copier.probe:2.2 DCL_CHECKED "the exchange volume can't be mounted on DUA1:"
    | OUNT/SYSTEM/NOASSIST DUA1: PROBES
    | <CR>%MOUNT-I-MOUNTED, PROBES mounted on _BABYGRAND$DUA1:

*Cause.* A capture breaks its lines where the script's statements are
noted. The statement after the mount's TYPE is a procedure's call,
noted as soon as it begins; a WAIT is noted where it is met, which is
why most captures don't do this. On a quiet host the call is noted
before any of the echo has come. On a busy one the first character had
come, and the echo was two lines of the capture, neither beginning
`| MOUNT/SYSTEM`. The mount was made once, as it should be.

*Fix.* The test counts the command in what the sessions were sent
(`termscript.DecodeCapture`, which joins the lines again), and its
message has the captures. 600 copies under the same load passed.

*Looked at.* The other tests that look for a typed line's echo in a
capture's text (cmd/govax's `TestScriptRun`, multitest's script tests)
type it before a WAIT, which is noted after the echo: their lines don't
split.

### Subtask 9: cmd/govax `TestConsoleTerminalKeys` (done 2026-12-27)

**Verdict: govax.** An interrupt key the terminal had echoed was
dropped, and the image it was typed at ran on. Under load a person at
the terminal can meet it: the window is from the Return of the command
to the image's first instruction, which a busy host stretches.

*The failure.* "govax never wrote \"$ \"" after 30 s. FLAKY-TESTS.md
said "at its HALF/Interrupt step", read from output cut short; the log
of 2026-12-08 shows the step: `RUN LOOP`, then Ctrl/C, `Interrupt`
echoed, and no prompt (the test's line 141). The Ctrl/Y step before it,
the same but for the key, had passed.

*Tried.* The test alone and with its package, 800 copies under hogs and
stalls: none failed. A loop of some 50,000 Ctrl/C and Ctrl/Y keys typed
at a looping image: no key lost. Then the timing was made by hand: the
test types its key as soon as it has seen the echo of `RUN LOOP`, so on
a slow host the key can arrive before the image has begun. `RUN LOOP`,
Return, and Ctrl/C typed in one write: `Interrupt` echoed, the image
looped for ever, every time.

*Cause.* Single-user govax's console gives a Ctrl/C or Ctrl/Y typed
when no prompt's read is armed to the engine at once
(`consoleKeyRoute`), where it waits for the next `Step`. But a run that
begins forgets a pending Ctrl/C (`Engine.BeginRun`), a rule made so
that a Ctrl/C typed while nothing ran wouldn't stop the next command,
and it took this key for one of those. A Ctrl/Y is kept there, which is
why only the Ctrl/C step ever hung.

*Fix.* The route knows what `BeginRun` can't: the key was typed after
the command's line had ended. It gives the key to the engine *held*
(`Engine.HoldAttentionKey`); `BeginRun` keeps a held key, and the run's
first `Step` stops for it, after which it is a pending key like any
other. A key still pending when the next prompt's read is armed is
forgotten there, as before, so nothing reaches past its command.

*Looked at (rule 4): the same key at a session's terminal.* Worse: both
keys were lost. A session's key goes to its DCL
(`sessionAttention`), which, with no image running yet, only notes it
(`interrupted`); and reading the command's line cleared the note, since
a key typed at the prompt has done all it does when the line is read.
The key typed after the Return, noted before DCL had read the line, was
cleared with it. And a key noted after the line was read but before the
image was marked active was cleared when the command ended, the image
never told. Now `noteInterrupt` marks a key typed when the driver had no
read armed (`Terminal.KeyAtRead`) and the line was typed but not read
(`Environment.TerminalLineTyped`, new); reading the line keeps a marked
key; and an image that begins with a key noted has its Ctrl/Y AST
queued at once (`yieldImage`). A WAIT typed with a key ends at once, and
a procedure is at its Ctrl/Y level, by the paths that were there.

*Looked at: a RUN typed at the Ctrl/Y level.* With an image paused, a
RUN ends the paused image, runs it down, and then runs (a chained
command). At a session, the Ctrl/Y level's loop cleared the note before
and after each command; it keeps a marked key for a command that leaves
the level to run an image. At the console, the engine's held key would
have stopped the rundown, or been forgotten with the key that paused
the image (`FinishInterrupt`); DCL takes it from the engine with the
command (`Engine.TakeHeldAttention`, `chainedCommand.key`) and holds it
again when the command begins.

A RUN typed at a procedure's Ctrl/Y level runs after the procedures
have stopped (`afterStop`); the held key goes with it the same way.
Both tests below type one there, over a procedure's WAIT and over a
procedure's image.

*Tests.* cmd/govax's `TestConsoleKeyBeforeImage` (a real terminal: the
Return and the key in one write, for Ctrl/C and Ctrl/Y, at command
level 0 and at the Ctrl/Y level of an image and of a procedure, a
WAIT, and a key at the prompt not reaching the next command);
multitest's `TestSessionKeyBeforeCommand` (a session: the same); cpu's
`TestEngineBeginRunKeepsHeldAttention` and
`TestEngineTakeHeldAttention`. Each of the first two failed before its
fix. 300 copies of the console's two tests and 200 of the session's
under hogs passed, and the suites of cpu, dclshell, machine, debugger,
corevms, console, multitest, sshline, webline, and cmd/govax.

### Subtask 10: multitest `TestMNT193Oracle` (done 2026-12-27)

**Verdict: govax.** A process that waits was shown as computable, to
SHOW SYSTEM, `JPI$_STATE`, and `F$GETJPI("STATE")`. A display fault:
the process waited correctly throughout.

*The failure.* Case G03: a batch job calls `$MOUNT` for a volume that
isn't there, the operators are asked, and the script, at the operator's
terminal, waits for the request, sleeps 3 s, and types SHOW
SYSTEM/BATCH. VMS's record has the job in LEF; govax's had COM, in five
full runs.

*The guess was wrong.* "Seen before it reaches its wait": but the job
posts its request and enters its wait in one call of the service
(`mountrtl`'s `mount`, `Environment.WaitFor`), with no instruction
between. By the time the request can be read, the job waits.

*Tried.* The case alone (a `Selection` of G03: 6.5 s, where the whole
probe takes 175 s), 120 copies beside 24 spinning goroutines: all LEF.

*Cause.* An idle system makes every waiting process try its wait
again, up to 20 times a second (`retryWaiters`): each is made
computable, runs its service's XFC once, and waits again. The scheduler
has no other name for "about to try again" than COM. Between the retry
and the process's turn, it is COM to anyone who looks; and the one who
looks is the user whose line was typed in that moment, whose process,
woken with a terminal's boost, runs first. On a quiet host that moment
is microseconds in each 50 ms. On a busy one the machine's goroutine
can lose the processor in it. With a 30 ms pause put after the retry,
the job was COM in 3 runs of 4.

*Fix.* A retry is govax's device, not an event; on VMS the process
would be waiting still. A retried process remembers the wait it was in
(`Environment.retried`) until it has the CPU (`Schedule`'s choice, or
its service run again), and is shown in that wait meanwhile
(`shownState`: SHOW SYSTEM and the debugger's SHOW PROCESS through
`processState`, `JPI$_STATE` through `schedulingState`). The scheduler
itself is as it was. With the same pause, 6 runs of 6 were LEF.

*Test.* corevms's `TestWaits_retryShownWaiting`, which fails with the
note left out. The suites of corevms, console, multitest (the oracle
among them), dclshell, sshline, webline, and cmd/govax passed.

*Looked at.* What else reads the scheduler's state: the pager's choice
of whose pages to take first (`reclaim.go`), which ranks a computable
process above a waiting one. A retried process is ranked computable for
its moment; left, since the retries only come when nothing is
computable and so nothing is paging. A wait with no test of its own
(`over` nil) is computable at every scheduling call by design, and is
shown so.

### Subtask 11: console `TestControlY_image`, `TestSubprocessControlY_noControl` (done 2026-12-27)

**Verdict: test**, as suspected: a Ctrl/Y typed by the clock.

*The failures.* `TestControlY_image`: "ON CONTROL_Y: output \"\" ...;
want \"done\\n\"". `TestSubprocessControlY_noControl`: failed after
20.3 s, its message not kept; 20 s is the limit of its watch for Ctrl/Y
being disabled.

*Tried.* `TestControlY_image` types its key 20 ms after it dispatches
the procedure. 500 copies under hogs and stalls passed. With the key
typed before the dispatch, the recorded message came, every time: the
key is there before the procedure's `ON CONTROL_Y` is established, and
DCL, rightly, reads the Ctrl/Y level, finds the input's end, and exits
the procedure. The subprocess tests share one helper (`subControlY`),
which types its key 100 ms after SPAWN is dispatched. 100 copies of the
five tests with each copy stalled up to 300 ms, again and again: 1
failed, `TestSubprocessControlY_nested`, with "%GOVAX-I-ATTENTION,
execution interrupted" and nothing else: the key had come while process
1 was still in SPAWN, which a Ctrl/Y ends, rightly. `_noControl`'s 20 s
is the same key arriving before the subprocess's `SET NOCONTROL=Y`: its
procedure ends at the Ctrl/Y level, and Ctrl/Y is never seen disabled.

*Cause.* A key meant for "while the image runs" was typed at a time
when, on a quiet host, the image runs. On a busy one the command hadn't
got there, and govax did what it should with a key typed where it was.

*Fix.* The image says when (`cue_test.go`): the tests' images write a
line as they begin (`cuedSpinSource`), the console's output is a
`cueBuffer`, which another goroutine may wait on, and the key is typed
when the line has been written (`typeCtrlYOnCue`). The WAIT test's
procedure writes the line before its WAIT; a key between the two is at
the Ctrl/Y level all the same. A command that ends without the cue is
an error. `scheduledConsoleOn` takes the output. The cue's lines are
taken out before the output is compared, so what the tests expect is
unchanged, and so is what they test: each expected output has the
Ctrl/Y level's prompt or the ON CONTROL_Y's line, which only a key
taken gives. 500 copies of the six tests, stalled and on one processor
beside hogs, passed (1 of 100 had failed).

*Looked at (rule 4): the console tests' other keys from goroutines.*
`typeDuring` (`controlyzero_test.go`) types a Ctrl/Y 20 ms after a RUN
or GO at command level 0: a Ctrl/Y pending when a run begins is kept
(`BeginRun`), so an early key stops the image as it begins, with the
same result; left. `runControlY`, the login tests, `TestExecute`'s, and
the AST tests type on a cue or until done already.
`TestLibraryWaitCtrlC` typed a Ctrl/C 300 ms after LIBRARY was
dispatched, "once the command is waiting": an early one would have been
forgotten as the wait's run began, and the wait lasted its 30 s. It now
holds the key, as the front ends do (subtask 9), and passes with the
key typed before the command too.

*A fault of govax's on the way.* That test's key is the piped
console's (`cmd/govax/attention.go`: input from a pipe, or a one-shot
command, its Ctrl/C a SIGINT), which gave the engine its Ctrl/C unheld:
subtask 9's fault in the other front end. A Ctrl/C that came after a
command had begun and before its program had was forgotten. It holds
the key now; a key left from the last command is forgotten before the
next, as before (`forgetKeys`).
`TestAttentionStdin_filtersCtrlCAndCallsAttention` holds it to that.

### Subtask 12: webline `TestBrowserPasteCopy`, `TestBrowserPage` (done 2026-12-27)

Three failures with three causes, one in each class but the host's.

**"a paste of 1,000 bytes was sent at once". Verdict: test.** The test
pasted in one call of the browser and asked `govaxTerminal.pasting()`
in the next, to see that a long paste is sent over a while. A paste of
1,010 bytes takes eight pieces, 16 ms apart: about 120 ms. On a starved
host the second call came after that, the paste was over, and the test
called a paced paste an unpaced one. The paste and the question are now
one script in the page (`pagePasting`), so nothing can come between
them.

**"it didn't come: 882 bytes of the paste". Verdict: govax**, a fault of
the page's, small and real.

*Tried.* The test's message was made to say which bytes were missing.
882 is 1,010 less 128: one whole piece of the paste, and the first. The
server's reader and `Line.deliver` were read and lose nothing.

*Cause.* The page sends nothing until its socket is open
(`Connection.send`), and a paste is sent in pieces over a while. A
paste begun while the page was still connecting had its first pieces
dropped and its later ones sent: the host got a text without its
beginning. The test's host hands a session over when the *server* has
the connection, which is before the page knows its socket is open; on a
starved host the page's paste came in that gap. A person can do the
same by pasting just after the Return that logs in again, or on a slow
network.

*Fix.* A paste made while the page isn't connected is not sent at all
(`main.js`'s `pasteText`), as keys typed then are not: nothing is
better than a text without its beginning, which a program would read
as whole. The test now makes the case: it ends the session, and in
one script presses Return (which connects again) and pastes, and
expects no paste and a new connection that gets the Return and what is
typed afterwards and nothing else. That part fails on the old page
("connecting, pasting true"). The test's host also now waits for the
page's first message, its size, before it hands a session to a test,
so no test types before the page can send. USERS-GUIDE.md's paragraph
on paste says it.

**"Chrome didn't open its DevTools port in 30s". Verdict: harness.**

*Tried.* The whole package in each copy, 6 at a time, starts some 80
Chromes at once: 6 copies of 40 failed this way in one burst, some with
nothing from Chrome yet, others with Chrome's "DevTools listening on
ws://..." line already written. Ninety Chromes started at once from one
test (temporary): the slowest took 11 s, and in 36 of 90 the file
`DevToolsActivePort`, which `browsertest` waited for, came over 0.2 s
after that line, 5 s after in one.

*Cause.* Chrome says where its port is twice, on its standard error and
then in a file, and on a busy host the file lags. The harness read only
the file, and gave a start 30 s.

*Fix.* `browsertest` takes the port from whichever comes first
(`devToolsListening`, held by `TestDevToolsListening`), and gives a
start 2 minutes: the limit is there to end a wait for a Chrome that
will never start. After it, 40 copies of the whole package passed, one
of them taking 81 s where the others take 45. Eight copies at a time
(some hundred Chromes at once) is past what the harness is built for:
one copy of 48 failed there with "Page.navigate: no answer in 30s". A
full run of govax's tests starts a third as many, and that limit was
left as it is.

*`TestChromeClose`.* Its "Chrome didn't end when asked, and was killed"
(seen once in subtask 3's stress) is the same kind. `Close` gives a
Chrome 10 s to end and then kills it, and says so with `ErrKilled`,
which every other test logs and passes over. This test called it a
failure. It now holds what `Close` promises either way: Chrome gone,
the profile removed, a second `Close` harmless.

### Subtask 13: corevms `TestIdleHost_timer`, `TestIdleHost_wakeUp`; browsertest `TestCDPLost` (done 2026-12-27)

**The idle tests. Verdict: test.**

*The failures.* "idle took 124.192625ms, want about the timer's 20 ms"
and "idle took 123.517291ms, want the wake-up to end its wait well
before 50ms", in one full run.

*Tried.* The two tests, 300 copies, 18 at a time beside 36 spinning
goroutines, each copy stopped for 60 ms now and then: 9 failed, all
`TestIdleHost_timer`, with 54 to 74 ms.

*Cause.* Both tests time one call of `idle` on the host's clock and
want it under `idleWaitLimit`, 50 ms: that is how they tell a wait the
wake-up or the timer ended from one that ran its limit. A test's
goroutine left waiting to run for 50 ms measures the same. `idle` did
nothing wrong: its wait is a `select` on the wake-up and a timer, and
both were ready long before the goroutine ran.

*A first fix that tested nothing.* The first rewrite judged by
`IdleRetries` in place of the clock: a wait that runs its limit makes
the waiters retry. Checked by taking the wake-up out of the test, it
still passed: at its limit `idle` looks at the waits again, finds the
one the test had ended, and returns it with no retry. Nothing but the
clock tells the two apart. (The lesson is on FLAKY-TESTS.md's list: a
test made proof against load is run once against the fault it is there
to catch.)

*Fix.* The clock still judges, but only a round the host didn't hold
back: a round that takes the limit or longer shows nothing and is run
again, up to 20 times (`idleRounds`). A wait that nothing ends takes
the limit every round, and the test fails after a second; a host would
have to hold back 20 rounds in a row to fail a sound `idle`. The lower
bound (never before the timer) fails at once, since no host makes a
wait early. Checked both ways: with the wake-up taken out of the test,
and with the timer taken out of `idleHost`'s wait, each test fails in
1.04 s; 1,500 copies under the same stalls passed.

**`TestCDPLost`. Presumed fixed by subtask 3**, and not reproduced.
"the call took 6.866458583s to fail" where the fake DevTools server had
closed the connection at once: the right error, late by about as long
as a Chrome lives in the tests beside it. That is subtask 3's mark, a
connection the server accepted while a Chrome was being started, held
open by the Chrome until it ended. The fake server's listener has been
`forksafe`'s since then. The entry stays open in FLAKY-TESTS.md until
full runs have gone without it.

### Subtask 14: dclshr `TestTypeSelection` (done 2026-12-27)

**Verdict: test.** Not a run across midnight by bad luck: any run that
began in the last four minutes or so of a day failed.

*The failure.* "TYPE [...]*.TXT/SINCE:" and "TYPE
[...]*.TXT/MODIFIED/SINCE=TODAY": TYPE.EXE typed nothing where Go's
TYPE typed the three files, in a run at 23:59 on 2026-12-20.

*The test.* Two systems, one whose TYPE is TYPE.EXE and one whose TYPE
is the Go handler, are given the same files and the same 37 commands,
and each command's output is compared between them.

*Cause.* The two systems keep different time. A test's system counts
its instructions into system time (`cpu.Engine.SystemTime`: a
millisecond a tick of instructions, from the host's time when the
engine was made). Running TYPE.EXE is instructions; the Go handler is
none. Measured: after 20 TYPE commands the first system's clock was
117 s ahead of the host's, about 6 s a command, and the second's was
where it began. By the end of the list the first is some four minutes
ahead. In a run that begins in the day's last minutes, the first
system passes midnight partway down the list and the second doesn't:
its files, made "yesterday", are not since TODAY. The recorded failure
has it: only the commands that ask about TODAY, from the seventeenth
on, at 23:59.

*Reproduced* by moving each system's own clock to 23:58:30: the test
failed at `/MODIFIED/SINCE=TODAY`.

*Fix.* Both systems run on one clock of the test's own
(`selectionClock`: noon of a day of its own, moving with the host's
time), which dates the files they make too. No midnight comes in the
test, whatever the host's time.

*Not a fault of govax's.* That the instruction-count clock runs ahead
of the host's is its design (deterministic timers); an interactive
govax and every multiuser system run on the host's clock.

*Looked at (rule 4).* dclshr's other pairs of systems (`host_test.go`:
TOMORROW and YESTERDAY against host files) choose the same on either
side of a midnight, by their commands. A test of one system that makes
files and asks `/SINCE` at once has a midnight's window too, but of
the emulated time between the two, milliseconds, since a volume's
files are dated by the system's clock (`rms/volclock.go`, 2026-12-23):
left, as the hazard every test with a date in it has.

### Subtask 15a: webline `TestBrowserKeypad` (done 2026-12-27)

**Verdict: test.** Found by the close-out's full run on macOS, which
ran beside the Linux run in Docker.

*The failure.* "KP5 held under DECARM's reset sent \"555\""
(`browser_test.go:1182`), once. Under `tools/flake -stall 400ms -every
150ms`, 11 of 80 copies failed, each with the check before it: "KP5
held 0.8 seconds sent 2 5's". With 36 hogs and no stalls, none of 60.

*The test.* The on-screen keypad's key repeats while it is held: after
half a second, then every 50 ms, unless the host has reset DECARM. The
test pressed KP5, slept 0.8 s, released it, slept 0.1 s, and counted
the 5's the fake host had: three at least. It took the host's count as
the start of the next part, reset DECARM, did the same again, and
wanted one 5.

*Cause.* Both counts were taken by the test's clock. The page's
repeats are the page's timers: a page kept from the processor repeats
late, so 0.8 s of the test's time held two 5's (the first message).
And a 5 leaves the page, crosses the WebSocket, and is read by
webline's goroutine before the fake host has it: 0.1 s after the
release, the host hadn't read them all, and the 5's that came later
were counted with the second hold's one (the second message).

*Reproduced* with the fake host's reads made a quarter second late:
the old test failed with both messages at once ("2 5's", then
"5555").

*Fix.* The test judges by events. The first hold lasts until the host
has three 5's. The second, which must show that nothing repeats, is
held for 0.8 s of the page's own time, in one script: the page's
timers run in the order they come due, so the key's first repeat, due
at half a second, has had its turn when the script's timer has. Before
each count the test waits until the host has every byte the page says
it has sent (the test hook's `sent().end`).

*Checked.* With the same late reads the new test passes. With the
page's keypad changed to repeat under DECARM's reset it fails ("sent
\"5555555\""), so it still tests what it did. 80 copies under the
stalls that failed 11: none failed.

*Looked at (rule 4).* webline's other sleeps in browser tests: the
two of 150 ms in `TestBrowserFrame` come before a check that a bell
rang again (waited for) and one that a silenced bell didn't (a late
page can only pass it); the oracle's 50 ms after a case's bytes
(`pageConn.collect`) gathers what follows them, and the cases it
feeds are compared settled. Left.

### Subtask 15b: sshline's four (done 2026-12-27)

The two sshline entries still open, and two more that the stress of the
whole package brought (`tools/flake -run . -n 120 -p 12 -hog 24`), each
with a cause of its own.

**`TestCloseLeavesSessions`. Verdict: govax**, a small fault.

*The failure.* "read \"\", want \"still here\" in it": after the
server's `Close`, a session already logged in was closed too.

*Cause.* `Close` closes the connections not yet logged in, which the
server keeps a list of. A session's "shell" request was answered
first, and the connection taken off the list after. A client told
that its shell had begun could then call it a session, and the test
did: its `Close`, coming between the two steps, found the connection
on the list. At a real shutdown the same order closed, without a word,
a session that had just begun.

*Reproduced* with a pause between the two steps: the recorded message.

*Fix.* The connection is taken off the list, and its deadline
cleared, before the request is answered. A `Close` that comes first
closes the connection, and the client's request fails: it was never
told that it had a session.

**`TestServeAfterClose`. Verdict: test** (and a fact of the host's).

*The failure.* "the listener is still open after a Serve that came
after Close", 2 of 60 copies. The test (subtask 3b's) dialed the
listener's address after `Serve` had closed it, and the dial got
through.

*Cause.* The listener was closed. But this package's tests run in
child processes, and a process that starts another forks: for a
moment the child holds a copy of every socket of the parent's, the
listener's too, until it becomes its program and the copies close.
While a copy lives the host goes on taking connections at the port,
and resets them when the copy closes.

*Reproduced* outside govax: a program that listens, closes the
listener, and dials its address, 20,000 times. Alone, no dial got
through. With eight goroutines starting `/usr/bin/true`, 5,347 did,
each then reset at its first read.

*Fix.* The test asks the listener itself (`Accept` gives
`net.ErrClosed`), and fails, with a timeout, when `Serve` is made to
leave the listener open.

*What it means for govax.* Nothing wrong: a connection made in that
moment is reset and never served. Subtask 3's fault was the other
side of the same fork, an accepted connection that stayed open in the
child for the child's life; a listener's socket is marked
close-on-exec under Go's fork lock when it is made, so the child's
copy lives only until its exec.

**`TestKeepAlive` (again). Verdict: test.**

*The failure.* "a client that answers was hung up", one copy of 120
(and one of 17 in subtask 3).

*Cause.* The 2026-12-19 fix gave the client three intervals of 200 ms
to answer in. The question and its answer cross the test's proxy,
from goroutine to goroutine, and on a host this busy the answer came
later than that. `keepAlive`'s count was read again for a fault and has
none: a tick and an answer ready together can count one interval
missed, never three.

*Reproduced* with the proxy passing everything 350 ms late each way:
the recorded message. At 250 ms it passes, so the answer was more
than half a second in coming.

*Fix.* The count is tested without the host's clock. A test's
`Config` can give the keep-alive its intervals' ends on a channel
(`keepAliveTicks`) and be told of each answer (`keepAliveAnswered`).
The test ends six intervals, each when the answer before it has come;
freezes the proxy; and ends four more: the one that asks, two with
the client still kept (the channel has no buffer, so the keep-alive
was there to take each), and the third, which hangs up. Changed to
hang up one interval sooner or later, `keepAlive` fails it. The
server's real ticker is still run by `TestSSHIdleAndKeepAlive` (100
ms intervals, three of them), which has the old test's exposure and
hasn't failed since its own fix; left.

*What it means for govax.* A deployment's intervals are 30 s, three
of them: a client is hung up after a minute and a half without an
answer, which no load here approaches.

**`TestSSHLogin`. Verdict: test**, its helper's.

*The failure.* "no LOGOUT report", with the session's text ending at
the prompt LOGOUT was typed at, not even its echo.

*Cause.* The test's SSH client had two goroutines: one copied the
session's output into a buffer, and one waited for the session's end
(`sess.Wait`) and told the test. The server writes LOGOUT's report
and closes the channel; the second goroutine told of the end while
the first, kept waiting, hadn't copied the report. Every test that
reads the text after the end had the same exposure
(`TestSSHExpiredPassword`, the milestone).

*Reproduced* with the copy made 150 ms late: the recorded message.

*Fix.* The end is told when the copying goroutine has finished, which
it does at the channel's end. Nothing of govax's: the report was
written, and in order.

*Looked at (rule 4).* webline's test client reads its messages and
the close on one goroutine, in order. sshline's server tests read
inline (`readUntil`). cmd/govax's `TestMultiuserListens` dials a port
after govax itself has exited, which leaves no child of the test's
holding it.

*Checked.* 180 copies of the whole package under the same stress:
none failed. golangci-lint clean.

### Subtask 15c: multitest `TestShutdownInCommand` (done 2026-12-27)

**Verdict: govax**, an order in the terminal driver that only a test
could see.

*The failure.* "ALICE: deleted true, line hung up false"
(`shutdown_test.go:183`), in `TestSystemMode`'s run of the package, in
the second macOS full run of the close-out (after 15a and 15b), which
ran beside the Linux run.

*The test.* A shutdown is asked for while ALICE's image computes. The
test reads her transcript, which must have the shutdown's notice, and
then wants her process deleted and her line hung up.

*Cause.* A session's terminal is closed when its process is deleted,
and its line is hung up once the output still queued has been sent, by
the goroutine that sends it (`drain`, `outq.go`). That goroutine said
the queue had drained, and hung the line up after. A virtual line's
`Output`, which the transcript is, waits for the drain: so the test
had the notice, asked about the line at once, and on a busy host
asked before the goroutine's next step. A console line that is given
back (Phase 185) was already ended before the drain said it was done,
for this reason; a line hung up wasn't.

*Reproduced* with a pause between the two steps: the recorded
message, and the same from `TestMilestone` ("DAVE: deleted true, line
hung up false").

*Fix.* One order for both ends of a line: hung up or given back, and
then the drain is done. `TestOutput_endedBeforeDrained` (corevms)
holds it with a line whose hang-up waits to be let go on: the output
isn't called drained meanwhile, and once it is the line has hung up.
With the old order the test fails on both counts.

*What it meant for govax.* Nothing a user could meet. govax's own end
waits for the console's line to hang up (`hostKeyLine.awaitHangUp`)
and for the listeners' connections to end (`listener.wait`), not for
the drain. The harm was to whoever trusted "the output has drained"
to mean "the session's line is finished": the tests.

*Checked.* With the pause put back in the new order, the shutdown,
LOGOUT, milestone, and console-return tests pass. The suites of
corevms, multitest, console, dclshell, sshline, webline, consoledialog,
and cmd/govax pass. 150 copies of the shutdown and LOGOUT tests under
hogs and stalls: none failed.

### Subtask 15d: cmd/govax `TestHeadless`, and the race detector (done 2026-12-27)

After the third pair of full runs passed, fourteen packages were run
with the race detector (`go test -race`): corevms, sshline, webline,
websocket, breakin, forksafe, hostlock, logindialog, consoledialog,
cpu, dclshell, ttline, hostpty, and cmd/govax. It reported no data
race in any of them. One test failed, by the detector's slowness and
not by a race.

**Verdict: govax.**

*The failure.* `TestHeadless`: "govax ended with signal: terminated",
with govax's log complete, "the system is down" its last line.

*The test.* A headless multiuser govax is sent SIGTERM twice, 20 ms
apart, "as a wrapper that forwards a signal to its process group
delivers it", and must shut down once and exit with status 0.

*Cause.* `catchShutdownSignals` takes a second signal that comes
within a second of the first as the first again. But its catching
ended when the shutdown did (`defer stopSignals()`), which gave the
signals back their default effect while govax still had its exit to
make: the listeners' close, the deferred calls, and in a multiuser
govax with a console, the host's terminal to put back as it was
found. A headless system with no one logged in shuts down in a few
milliseconds, so the second signal could come in that stretch and
kill the process. A service manager or a script then saw a govax
killed by a signal where it had shut down in order, and at a console
the terminal could be left in raw mode. The race detector made the
stretch long; a busy host can too.

*Reproduced* with a pause after the catching stopped: `TestHeadless`
failed 3 runs of 3, with the recorded message.

*Fix.* A govax process keeps the signals caught until it exits
(`signalsKeptToExit`, which `main` sets; a test that calls `run` in
its own process still gives them back). Once govax has ended what the
signals ask for, the first again within a second is ignored as
before, and any other signal forces the exit, as a second signal does
during a shutdown: nothing is left to ask for, and whoever sends it
wants the process gone. `TestSignalsKeptToExit` holds both, signaling
the test process itself; with the pause put back, `TestHeadless`
passes.

*Looked at (rule 4).* `installKeySignals` (the piped console's Ctrl/C
and Ctrl/Y as SIGINT and SIGQUIT) and `catchStops` (`govax script
--command` and `govax probe`) stop catching the same way when their
work is done. The first's signals come from a person's keys, not from
a wrapper, twice. The second has the same stretch after a script's
end, a short one (the capture is written before); left, and listed
below.

### Subtask 15e: multitest under the race detector (done 2026-12-27)

After the fourth pair of full runs passed, multitest, the package
whose tests have several users at once, was run with the race
detector (`go test -race`, 7 to 8 minutes).

**The browser tests. Verdict: harness.**

*The failure.* Every test that drives a system through a browser
(`TestBrowserScript`, the `TestBrowserEDT...` oracles,
`TestBrowserFit184`, `TestBrowserScriptCorpus`) failed with "WARNING:
DATA RACE", 8,683 reports of one race: a read in `multitest.Web.Reading`
against a write in dclshell's `useShell`.

*Cause.* Those tests run the machine on one goroutine
(`RunInBackground`) and the browser's script on another, which asks
`Web.Reading` whether govax waits for a key. `Reading` asked the
system whether it was idle, and reached the system as
`w.sys.C.RTL.System`. `RTL` there is the console's current DCL's (the
`Shell` embedded in the interpreter), and the machine's goroutine
changes which DCL is current each time a subprocess runs a command.
Every DCL of one system has the same `System`, so the answer was never
wrong; the read of the pointer was unlocked all the same.

*Fix.* `Web` keeps the `corevms.System` it was started with, and asks
that (`Idle` is locked).

*Nothing of govax's.* The interpreter's current DCL is the machine
goroutine's own, by design; cmd/govax's other goroutines (the
listeners, the signals) are given the `System` when they start, and
its package passes under the detector, its child govax processes
built with it too.

**`TestRunScriptCases`. Verdict: test.**

*The failure.* The capture lacked `"# 5 CASE C01 \"one\" skipped\n# 1
SETUP\n"`: it had the two notes with the prompt's `: <NUL>$<SP>`
between them.

*Cause.* Subtask 8's: the test wanted two of the capture's notes on
adjacent lines, and a session's output is written between notes
whenever it arrives. Under the detector the prompt arrived there.

*Fix.* The test looks at the capture's notes alone.

**`TestSetPasswordRules`**, in `TestSystemMode`'s run, ran out its
budget of a minute ("the budget of 1m0s passed with scripts left") in
the first of the two runs under the detector, and finished within it
in the second. It hashes passwords again and again, which the
detector makes several times slower. Left: the budget is honest for
the build the tests are meant for.

*Checked.* multitest under the detector again: passed, in 434 s, no
data race reported.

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
- **2026-12-27, subtask 4b.** The web oracles reproduced with the whole
  package six times over, and given a clock of their own; a hang in the
  oracle's timed wait found and fixed on the way.
- **2026-12-27, subtask 12.** `TestBrowserPasteCopy`: the test asked in
  two calls what is one moment; and the page sent a paste begun while
  connecting without its beginning, which it no longer sends at all.
  Chrome's start: `browsertest` reads the port from either place Chrome
  gives it and waits 2 minutes. Committed with 4b, since both changed
  `browser_test.go`.
- **2026-12-27, subtask 13.** The idle tests: rounds the host held back
  are run again. A first rewrite, by counting retries, passed with the
  fault put in, and was thrown away. `TestCDPLost` stays presumed fixed.
- **2026-12-27, subtasks 5 and 6.** The two `$GET` oracles: one cause,
  the test's. Output a case owes (the echo of keys typed ahead, DCL's
  next prompt) falls on either side of the next case's start, or between
  the two, where the record's reader dropped it. `Record.Settled`;
  fifteen oracles take their cases from it. Reproduced with a pause
  before each CASE statement.
- **2026-12-27, subtask 7.** `TestScriptTerminalWaitInput`: the test
  asked its question after the procedure had finished, on a host that
  kept its goroutine waiting. It now judges the answer by the output
  taken with it.
- **2026-12-27, subtask 8.** `TestProbeRunGovax`: the mount's echo split
  over two of the capture's lines by the next statement's note; the
  test counts it in what the session was sent.
- **2026-12-27, subtask 9.** `TestConsoleTerminalKeys`: a fault of
  govax's. A Ctrl/C typed after RUN's Return and before the image began
  was echoed, then forgotten as the run began; the same key at a
  session's terminal, and Ctrl/Y there, were lost in DCL's own notes.
  Not reproduced by load, but by typing the Return and the key
  together. Fixed in the engine (a held key), in a session's DCL, and
  for a RUN typed at the Ctrl/Y level.
- **2026-12-27, subtask 10.** `TestMNT193Oracle`'s G03: a fault of
  govax's, in what it shows. The batch job was in its wait; the idle
  loop's retry makes each waiter computable for a moment, and SHOW
  SYSTEM, run by a user whose line came in that moment, showed COM. A
  retried process is now shown in its wait until it has the CPU.
  Reproduced with a pause after the retry, not by load.
- **2026-12-27, subtask 11.** The console's Ctrl/Y tests: the tests'
  fault, a key typed by the clock, which on a busy host came before the
  procedure's ON CONTROL_Y or while process 1 was still in SPAWN. The
  images now say when they have begun, and the key is typed then.
  `TestLibraryWaitCtrlC`'s key is held; and the piped console holds its
  Ctrl/C, subtask 9's fault in the other front end.
- **2026-12-27, subtask 14.** `TestTypeSelection`: the test's fault.
  Its two systems count instructions into time, and the one that runs
  TYPE.EXE gains about 6 s a command on the other: four minutes by the
  test's end, so any run in a day's last minutes had a midnight between
  them. Both now run on one clock of the test's own.
- **2026-12-27, subtask 15, the full runs.** At commit 4353227b5, both
  at once, each the other's load. Linux in Docker (`tools/dockertest/run.sh
  -c`): all 133 packages passed. macOS (`go test -count=1 ./...` under
  `caffeinate`): one failure, webline's `TestBrowserKeypad`, a test not
  on the list.
- **2026-12-27, subtask 15a.** `TestBrowserKeypad`: the test's fault,
  a key held and a count taken by the test's clock. Reproduced by
  stalls and by late reads at the fake host; the test now waits for
  what it counts.
- **2026-12-27, subtask 15b.** sshline's open entries, and two more
  the stress brought. `TestCloseLeavesSessions`: a fault of govax's, a
  session's shell answered before its connection left the pending
  list. `TestServeAfterClose`: a dial can't tell that a listener is
  closed while the process forks. `TestKeepAlive`: its count is now
  tested with ticks the test makes. `TestSSHLogin`: its helper told of
  the session's end before its output was read.
- **2026-12-27, subtask 15, the second full runs.** After 15a and 15b
  (commit c36f5bbce), both at once. Linux in Docker: all 133 packages
  passed. macOS: one failure, multitest's `TestShutdownInCommand` in
  `TestSystemMode`, a test not on the list.
- **2026-12-27, subtask 15c.** `TestShutdownInCommand`: the terminal's
  output goroutine said the queue had drained before it hung the line
  up, and the test asked between the two. The line is ended first.
- **2026-12-27, subtask 15, the third full runs.** After 15c (commit
  aecbd8ad3), both at once again. macOS: all 133 packages passed
  (multitest in 278 s, console in 242 s). Linux in Docker: all 133
  passed.
- **2026-12-27, subtask 15d.** Fourteen packages under the race
  detector: no data race. `TestHeadless` failed there: govax stopped
  catching SIGTERM when its shutdown was done, and a second one killed
  it before it had exited. It keeps the signals caught to its exit.
- **2026-12-27, subtask 15, the fourth full runs.** After 15d (commit
  303088b55), both at once again. macOS: all 133 packages passed (multitest in 221 s, console in 243 s). Linux in Docker: all 133 passed. Two pairs of full runs in a row have passed.
- **2026-12-27, subtask 15e.** multitest under the race detector: one
  data race, the test support's (`Web.Reading`), and
  `TestRunScriptCases`, which wanted two notes adjacent. Both fixed;
  the package passes there with no race reported.

## Where things stand

Done 2026-12-27. Every entry that was open in FLAKY-TESTS.md when the
phase began has a cause and a fix but one, and so have the nine tests
that the phase's own stress, full runs, and runs under the race
detector added.

**The question the phase asked: does govax misbehave under load?** In
ten places it did, each an order of two steps that a busy host could
come between. None was data read and written without a lock: the
race detector, run over fifteen packages (15d, 15e), reported one
race, and that in the test support.

| Fault | Where | Subtask |
| --- | --- | --- |
| A lost web line told its login dialog before it marked itself hung up, and the dialog ended it as refused | webline | 2 |
| A connection in the middle of its upgrade when the server closed was cut off, not told of the shutdown | webline | 2b |
| On macOS a child process could inherit a connection as it was accepted, and hold it open for its life (SECURITY.md, S1-17; `internal/forksafe`) | sshline, webline | 3 |
| `Serve` after `Close` left its listener open | sshline | 3b |
| Ctrl/C typed after RUN's Return and before the image began was echoed and forgotten; at a session's terminal Ctrl/Y too; the piped console's Ctrl/C | cpu, dclshell, cmd/govax | 9, 11 |
| A process in a wait was shown computable (SHOW SYSTEM, `JPI$_STATE`) in the moment the idle loop retried it | corevms | 10 |
| A paste begun as the page connected was sent without its beginning | the web page | 12 |
| A session's "shell" request was answered before its connection left the pending list, so a `Close` just then closed it | sshline | 15b |
| A closed terminal's output was called drained before its line was hung up (seen only by tests) | corevms | 15c |
| govax stopped catching SIGTERM and SIGHUP before it exited, and the same signal delivered twice could kill it after a clean shutdown | cmd/govax | 15d |

The rest were the tests': a key typed, a hold timed, or a question
asked by the host's clock (4a, 4b, 7, 11, 12, 13, 15a, 15b); a capture
read by where its case boundaries or its lines fell (5, 6, 8, 15e); two systems' two
clocks (14); a dial taken as proof that a listener was closed (15b).
Two were the harness's: Chrome's start (12), and the browser tests'
unlocked way to the system (15e). None was the host's alone.

**What stress showed that full runs didn't.** `tools/flake` with the
whole package in each copy (`-run .`) brought failures no full run had:
four of the nine new tests; the close-out's full runs, each beside a
Linux run in Docker, brought two more, and the race detector's
slowness two. Stalls (`-stall`) brought the timer races that load
alone didn't, and a temporary sleep at the suspected point settled each
cause. The patterns are FLAKY-TESTS.md's "Working a flake".

**Left.**

- **browsertest `TestCDPLost`**: presumed fixed by subtask 3 (its fake
  server's listener is `forksafe`'s), never reproduced. FLAKY-TESTS.md's
  one open entry, until full runs have gone without it.
- **"Page.navigate: no answer in 30s"**: one copy of 48 of webline's
  browser tests at `-p 8`, a headless Chrome given no processor
  (subtask 12). Not seen in a full run.
- **sshline `TestSSHIdleAndKeepAlive`** runs the server's real
  keep-alive ticker at 100 ms, three intervals to answer in: the
  exposure `TestKeepAlive` had (15b). It hasn't failed since its
  2026-12-12 fix, in several hundred copies of the package here.
- **`catchStops`** (`govax script --command`, `govax probe`) stops
  catching its signals when the script's run is over, as govax's
  shutdown signals did (15d): a signal delivered twice could kill the
  process between then and its exit, after the capture is written.
- **The race detector hasn't been run over console**, the longest
  suite, nor over the compilers and utilities, which run on one
  goroutine. Under it, multitest's `TestSetPasswordRules` can run out
  its budget of a minute (15e).
- **console's `typeDuring`** (`controlyzero_test.go`) still types a
  Ctrl/Y 20 ms after a RUN: by analysis either order gives the same
  result (subtask 11).
- A full run that fails a test that passes alone still goes in
  FLAKY-TESTS.md with its message, as before.
