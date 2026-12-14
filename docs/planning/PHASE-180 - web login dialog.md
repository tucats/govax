# Phase 180 — The web terminal: the login dialog

**Status:** planned 2026-12-14; not started.

This phase is part of the web terminal program (Phases 179 to 184).
The program's plan, survey, and decisions are in
[Phase 179](PHASE-179%20-%20web%20terminal%20plan%20and%20server.md);
this doc refines that plan's entry for Phase 180. Where the two differ,
this doc wins, and its progress log says why. The program's "Rules for
every commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it, the manuals, and a
probe, and rewrites the subtasks before any other work starts.

## Goal

A browser's connection gets VMS's login dialog, run by govax in the
line (Decision 4): Return, SYS$ANNOUNCE, `Username: ` asked again while
empty, `Password: ` without echo, `User authorization failure` for a
wrong one, VMS's ends after too many tries or too long a wait. A good
password posts the login as SSH's does, and the session starts. The
dialog's bytes are VMS's. Break-in detection counts the browser's
failures and SSH's together (Decision 5). Off the loopback the server
speaks HTTPS (Decision 9). The server side is then complete: a Go
WebSocket client can do everything a browser will.

## What the dialog has

- **Starting**: which keys at an idle line start a login (Return, and
  perhaps Ctrl/C, Ctrl/Y; the probe), and what is written first.
- **Username**: echoed, edited by DEL, Ctrl/U, Ctrl/R (`ttline`),
  uppercased, trimmed; asked again when empty; its longest form;
  Ctrl/Z, Ctrl/C, Ctrl/Y at the prompt.
- **Password**: not echoed; what a wrong one writes; LGI_RETRY_LIM
  tries; LGI_RETRY_TMO between them; LGI_PWD_TMO for an unanswered
  prompt; what the terminal does when the dialog gives up.
- **The unit**: the login takes a `TTWn:` unit, numbered from 0, from
  the one pool `vax.multiuser.maxusers` limits (Decision 6, from Phase
  179; first planned as `TTBn:`, which the SSH pool's ninth unit takes).
- **Authentication** off the connection's goroutine's hot path, one
  Argon2id check at a time across both listeners, the decoy hash, the
  same reply and delay for every refusal (Phase 147's rules, moved
  with the database).
- **After**: VMS's inquiry (DA), answered by the far end; then
  PostLogin, and its refusals' texts (EXQUOTA, USEREXC, ACNTEXC,
  NOSLOT, shutting down) written to the line before it closes.

## Subtasks (as now seen)

1. **The survey and its probe** (`testdata/web180`, Phase 179's
   "Probes"), run through the author's simh connection with `govax
   probe`. Read the System Manager's Manual and the Security Guide on
   the dialog's parameters. Survey `sshline/breakin.go`, cmd/govax's
   `authenticator`, `ttline`, and conn177's record. Rewrite subtasks 2
   to 8.
2. **`internal/breakin`**: sshline's database and its rules moved to a
   leaf shared by both listeners, with the one-at-a-time check and the
   delay; sshline's tests kept passing unchanged; a test that SSH and
   web failures from one address count together.
3. **`internal/logindialog`**: the dialog over keys in and bytes out,
   with its timers, as a state machine a fake line drives; table tests
   from the probe.
4. **The web line's logins**: webline runs the dialog, then
   `Config.Login` (cmd/govax: `sys.PostLogin`); Phase 179's
   `NOTYET` goes; the events and alarms (Phase 150's OPCOM security
   alarms) for the web.
5. **HTTPS**: `vax.web.certificate`, `vax.web.key`, the self-signed
   certificate made on first use in the profile's root (mode 0600, its
   fingerprint at start), `vax.web.insecure`, `vax.web.origins`, and
   `vax.web.proxy` (the review kept it: a named proxy's
   `X-Forwarded-For` gives the client's address, Decision 5); audit
   entries and help.
6. **The oracle**: the probe's and conn177's dialog cases run against
   govax over a WebSocket (multitest), compared byte for byte.
7. **The security review of the server**: Decision 9's list checked by
   tests (a cross-site origin refused, framing headers, limits, a
   flood of half-open connections, oversized frames, slow clients,
   guessing across both listeners), recorded in this doc.
8. **Documents**: doc.go files, DEVIATIONS.md, CLAUDE.md's map.

## Where things stand

Not started.

## Progress log

### 2026-12-14

- Planned with the program (Phase 179's doc).
