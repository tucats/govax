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
| 3 | sshline `TestLoginGrace`, `TestPendingLimits` | A connection the server should close, still open after 5 s |
| 4 | webline `TestWeb180Oracle`, `TestWeb180bOracle`; multitest `TestConsoleDialogStop` | The dialog's shortened retry time runs out before the test types |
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

### Subtask 2: `TestHalfOpenFlood` (not started; a lead from reading only)

Nothing here has been reproduced or fixed yet.

- `internal/webline/line.go`, `Line.lost()`: it sets `ended` and calls
  `signal()` before `l.hung.Swap(true)`. `signal()` wakes the login
  dialog's `ReadKeys`, which returns `ErrHungUp`.
- `internal/webline/server.go`, `session()`: on the dialog's error it asks
  `line.HungUp()`, and calls `line.refuse("")` if that is false. A dialog
  that runs between the two steps of `lost()` therefore ends the line as
  "refused": the page is sent `{"state":"refused"}` and close code 1008,
  and the connection stays open for up to `closeGrace` (2 s). The test
  reads that message where it expects the connection's end.
- It would make the fault govax's, not the test's. To confirm: a temporary
  sleep in `lost()` between `signal()` and `hung.Swap`. If it holds, the
  likely fix is to mark the line hung up before waking the dialog, with a
  test that forces the order. Then look for the same order in
  `internal/sshline/line.go`'s `lost()` (rule 4).

### Noticed in passing

- `internal/sshline/server.go`: `Serve` after `Close` returns
  `net.ErrClosed`, though its comment says nil after Close. webline's
  `Serve` had the same fault, fixed 2026-12-19 (`TestCertificateOwnRemade`
  in FLAKY-TESTS.md).

## Progress log

- **2026-12-27, subtask 1.** The survey: every open entry's test read
  beside the code it tests, the suspicions tabled above. `tools/flake`
  written; it builds and passes `go vet`, but hasn't been run on a test
  yet. A baseline full run was started and hadn't finished at this entry.
