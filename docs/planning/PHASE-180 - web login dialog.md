# Phase 180 — The web terminal: the login dialog

**Status:** done 2026-12-14.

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

## The survey (subtask 1, 2026-12-14)

### S.1 What is recorded of VMS's dialog

`testdata/conn177`'s C04 logged out and in twice at the simh VAX's
console, OPA0:. In the capture's notation (`|` a line ending CR LF, `:`
a line as it ends):

```text
: <BEL><LF>                                    Return at no dialog
|
|         Welcome to OpenVMS (TM) VAX Operating System, Version V7.1   <SP>
|
: <CR>Username:<SP>
| C177                                         echoed, then CR LF
: <CR>Password:<SP>
|                                              nothing echoed; CR LF
| %LICENSE-I-NOLICENSE, no license is active for this software product
| %LOGIN-S-LOGOPRCON, login allowed from OPA0:
:         Welcome to OpenVMS (TM) VAX Operating System, Version V7.1<CR><ESC>[c
: <ESC>7
: <ESC>[255;255H<ESC>[6n
| <ESC>8<ESC>>
: <NUL>$<SP>
```

So: Return at an idle terminal is answered with a bell and a line feed;
then the announcement between blank lines (the text before `Username:`
is SYS$ANNOUNCE's, if the site defined it, which the probe's S00
shows); `Username: ` and `Password: ` each after a lone CR; the
password not echoed, its Return a CR LF. After the password, LOGIN's
messages (the license and OPA0: lines are an unlicensed console's), the
welcome (SYS$WELCOME), the last-login lines, and then the terminal
inquiries: DA (`ESC [ c`), and the cursor sent to 255,255 and asked
where it is (CPR), VMS 7.1's way of learning the screen's size, with
the cursor saved and restored around it, and the keypad set numeric.
Nothing else of the dialog is recorded: no empty username, no failure,
no control key, no timeout.

### S.2 What the manuals say

The Guide to System Security (VAX 6.0):

- **Retries are a dialup line's** (5.7.6, 3.5.4): LGI_RETRY_LIM tries
  (3 by default) with at most LGI_RETRY_TMO seconds (20) between them;
  "users lose the connection only if they fail to specify a valid
  password in three tries or if they spend more than 20 seconds between
  two of their tries", and "if your login fails and you have attempts
  remaining, press the Return key and try again". A hardwired terminal
  has no limit: every failure ends that dialog, and Return starts
  another. *(The probe found otherwise: VMS 7.1's console has the same
  retries, and ends the dialog after the third failure; only the
  hang-up is a dialup line's.)*
- **The failures' texts** (3.5, table): `User authorization failure`
  for a wrong username or password, an expired account or password, and
  an evasion in force (so that the guesser can't tell); `Not authorized
  to log in from this source` for a login class the account is denied;
  `Not authorized to log in at this time` for its hours.
- **Break-in detection** (5.7.9): only wrong passwords count, by source,
  a terminal and a valid username (LGI_BRK_TERM 1, the default), or a
  remote node and username; usernames that don't exist "never trigger
  break-in detection", counted per terminal for alarms only. *(The
  probe found them counted against the terminal, which became an
  intruder past LGI_BRK_LIM.)* The
  window, LGI_BRK_TMO, grows by itself with each failure; past
  LGI_BRK_LIM, evasion for LGI_HID_TIM times 1 to 1.5. sshline's
  `breakin.go` has these rules, with one deliberate difference: a
  network listener counts unknown usernames toward evasion of the whole
  address, since a network guesser tries lists of names.
- **LGI_PWD_TMO**: the guide names it only for the system password
  (3.2.1), "a limited amount of time for the entire login" (3.2.2). The
  probe's T01 and T02 settle where it applies.

### S.3 What govax has

- **sshline's break-in code** (`breakin.go`: the database; `server.go`'s
  `check`: refused at once in evasion, one `Authenticate` at a time
  through the `checking` channel, the verdict counted, `FailureDelay`
  before any refusal's reply, events and alarms). It moves whole: the
  database and `check` are listener-neutral but for the username's and
  address's types. `AuthResult` and `AlarmKind` move with it.
- **cmd/govax's `authenticator`**: `uaf.Load` afresh at each try, then
  `corevms.CheckRemoteLogin` (decoy hash for an unknown user, the
  password's Argon2id check, DISUSER, expiry). Used as it is.
- **The LGI parameters**: `vax.sysgen.lgi_brk_lim`, `lgi_brk_tmo`,
  `lgi_hid_tim`, `lgi_retry_lim` (`machine/sysgen.go`, F$GETSYI's
  items, HELP CONFIGURATION KEYS). LGI_RETRY_TMO and LGI_PWD_TMO don't
  exist yet.
- **The announcement**: `System.Announcement()` (SYS$ANNOUNCE's
  translation, kept fresh by DCL's loop: `dclshell/announce.go`), which
  SSH's banner already shows.
- **The welcome after login** is DCL's (`dclsession.go`), written when
  the session starts, for every remote login alike. The dialog ends at
  the password's CR LF.
- **No inquiry**: govax's terminal driver sends no DA or CPR at login
  (`corevms/termchars.go`): the line knows its window's size, and a
  login lays a VT100's answer of that size over the unit's
  characteristics. The web line knows its size from the page.
- **ttline**: the username's echo and editing (DEL, Ctrl/U, Ctrl/R,
  ...), as DCL's reads have them; `Params` turn recall off and set the
  length.
- **webline's hook**: `Config.Dialog(line)` returns the username;
  `Line.ReadKeys(timeout)` and `UnreadKeys`, `Line.Write`. The real
  dialog needs the password checked inside it, so `Config` changes
  (S.5, Decision 6).
- **The SSH host key** (`sshline.LoadHostKey`: made on first use in the
  root, mode 0600, its fingerprint at start) is the model for the web
  certificate.
- **Alarms**: `sys.PostSecurityAlarm(event, username, address)`, OPCOM's
  security alarms (Phase 150), for evasions and refusals under one.

### S.4 The probe

`testdata/web180` (its README has the cases): written and checked
(`govax probe --check`, 867 statements); its run is the author's,
through the simh connection, about 15 minutes. The unlicensed VMS
allows logins only at OPA0:, so every case is at a hardwired terminal:
it records the dialog's bytes, editing, failures, control keys, long
and odd usernames, which keys start a dialog, and the timeouts, but not
a remote line's retries. W180 has one wrong password and the other
failures are NOBODY180's, so no evasion can begin.

### S.5 Decisions (govax's choices where neither a manual nor the probe
can settle them; each logged in DEVIATIONS.md at the phase's end)

1. **A web line is a remote line** (S.2). It has the dialup rules:
   after `User authorization failure`, the line waits for Return again,
   up to LGI_RETRY_LIM failures, then hangs up; more than LGI_RETRY_TMO
   seconds waiting for that Return hangs up too. SSH's retries already
   are LGI_RETRY_LIM's.
2. **Before the first Return**, the connection waits Phase 179's
   `LoginGrace` (60 s) and is closed with nothing written: VMS's
   terminal would wait for ever, but a pending connection holds one of
   ten places. Phase 183's page opens a new connection at the next
   Return.
3. **No inquiry after the password** (S.3): the dialog ends at the
   password's CR LF; the welcome is DCL's, as for SSH. The oracle leaves
   out the inquiry's sequences and the unlicensed console's lines.
4. **One break-in database** (Phase 179's Decision 5): `internal/breakin`,
   made once by cmd/govax and given to both listeners; the web's source
   is the client's address and the username, as SSH's.
5. **LGI_PWD_TMO and LGI_RETRY_TMO** become sysgen parameters,
   `vax.sysgen.lgi_pwd_tmo` and `vax.sysgen.lgi_retry_tmo`, with VMS's
   defaults (30 and 20 seconds, the guide's for the second; the probe's
   S00 shows both), F$GETSYI's items, and HELP's text.
6. **webline's `Config`**: `Dialog` gives way to the dialog run by
   webline itself, over `internal/logindialog`, given
   `Authenticate` (cmd/govax's authenticator), the shared break-in
   `Checker`, the announcement, and the timings. A test can still give
   its own dialog function (Phase 179's system test keeps working).

7. **Every end of a dialog without a login hangs up a web line**:
   LGI_RETRY_LIM failures, a timeout, Ctrl/Z, a failure's wait left
   LGI_RETRY_TMO seconds (VMS's dialup line; the console goes back to
   no dialog, where a web line would hold its place for nothing).
8. **The username's reader is logindialog's own**, not ttline's: ttline
   has no hardcopy echo, and the dialog needs only printable keys, DEL,
   Ctrl/U, Ctrl/R, Return, and Ctrl/Z. Other control keys are dropped
   (unconfirmed: VMS's read may end on them). The line takes at most 255
   characters, more dropped (unconfirmed).
9. **No LOGIN qualifiers**: every `/` after the username is VMS's
   "Unrecognized qualifier" (VMS takes `/CLI`, `/COMMAND`, `/DISK`, and
   others, which govax's sessions don't). `Truncation` is written for a
   username longer than 32 characters, UAF's field (unconfirmed: the
   records have 26 without it and 70 with it).
10. **Ctrl/C, Ctrl/Y, Ctrl/Z at `Password:`** count through the Checker
    as a check of an empty password, which fails, so that they count
    as VMS's do without a second path into the database. With no
    announcement, the start is `\a\n\r\n\rUsername: ` (unconfirmed:
    the simh VAX defines one).

### S.6 The dialog, as VMS 7.1 runs it (web180, web180b)

The two probes' records (their READMEs), as the rules
`internal/logindialog` follows. `\r` is CR, `\n` LF, `\a` BEL.

- **Starting.** Return, Ctrl/C, Ctrl/Y, or Ctrl/Z with no dialog:
  `\a\n`, then `\r\n` + SYS$ANNOUNCE's text + `\r\n` when it is
  defined, then `\r\n\rUsername: `. Any other key is dropped.
- **Username.** Each printable key echoed as typed; Return echoes
  `\r\n`. The editing is a hardcopy terminal's: DEL echoes `\` and the
  character erased when no erasure is open, else the character; the
  next key that echoes anything else (a character, Ctrl/U, Ctrl/R,
  Return) first closes the erasure with `\`. Ctrl/U is `\r\n` and the
  prompt again; Ctrl/R is `\r\n`, the prompt, and the line. Ctrl/C and
  Ctrl/Y do nothing. Ctrl/Z echoes `*EXIT*\r\n`, writes `\rError reading
  command input\r\nEnd of file detected\r`, and ends the dialog, not a
  failure. The answer is trimmed of blanks and uppercased; empty, the
  prompt is asked again (`\rUsername: `). A `/` starts a qualifier:
  `\rUnrecognized qualifier - check validity, spelling, and
  placement\r\n \BOGUS\\r\n` and the prompt again, not a failure.
  70 characters were echoed whole, and gave `\rTruncation\r\n` before
  `Password: `, written then without its CR.
- **Password.** Nothing echoed; Return echoes `\r\n`. Ctrl/C, Ctrl/Y,
  and Ctrl/Z end it as a failure (`\r\n` first); after Ctrl/Z the
  dialog ends.
- **A failure** (a wrong password, a username with no account):
  `User authorization failure\r`, then the line waits for Return;
  other keys are dropped; Return gives `\n\rUsername: `. The third
  failure (LGI_RETRY_LIM) ends the dialog. A wait left unanswered ends
  it silently.
- **Timeouts.** `Username:` and `Password:` left LGI_RETRY_TMO seconds
  (not LGI_PWD_TMO, which times neither) write `\r\nError reading
  command input\r\nTimeout period expired\r` and end the dialog, not a
  failure.
- **Break-in detection** counts every failure at `Password:`: wrong
  passwords against the terminal and username, a DISUSER account's
  right one too, unknown usernames against the terminal alone (which
  can become an intruder); not timeouts, Ctrl/Z at `Username:`, or a
  qualifier. Each failure moves a suspect's expiration on by
  LGI_BRK_TMO (breakin's database already does).

Decisions 7 to 10 (S.5) are govax's where the records stop.

## Subtasks

1. **The survey and its probe** (above). The survey of the code, the
   manuals, and conn177's record; `testdata/web180` written and checked;
   the subtasks rewritten. The probe's run is the author's (before
   subtask 4). (done 2026-12-14)
2. **`internal/breakin`**: sshline's database and `check` moved to a
   leaf, `Checker` (evasion, one check at a time, the delay, events,
   alarms) shared by both listeners; sshline's tests passing unchanged;
   a test that failures through two users of one Checker count
   together; cmd/govax makes one Checker. LGI_PWD_TMO and LGI_RETRY_TMO
   as sysgen parameters (Decision 5). (done 2026-12-14)
3. **HTTPS**: `vax.web.certificate`, `vax.web.key`, the self-signed
   certificate made on first use in the profile's root (mode 0600, its
   SHA-256 fingerprint at start), `vax.web.insecure`, `vax.web.hosts`
   and `vax.web.origins`, `vax.web.proxy` and `X-Forwarded-For`
   (Phase 179's Decision 5); a non-loopback address allowed with TLS;
   `Strict-Transport-Security`; the CSP's `wss:`; audit entries and
   help; tests with a TLS client. (done 2026-12-14)
4. **`internal/logindialog`**, after the probe's run: the dialog as a
   state machine over keys in, bytes out, and a clock, with ttline for
   the username; table tests from web180's record. (done 2026-12-14)
5. **The web line's logins**: webline runs the dialog, authenticates
   through the Checker, retries and hangs up as Decision 1 says, then
   `Config.Login`; NOTYET goes; the events and alarms; the system test
   through the real dialog. (done 2026-12-14)
6. **The oracle**: web180's and conn177's dialog cases run against
   govax over a WebSocket (multitest), compared byte for byte but for
   Decision 3's differences. (done 2026-12-14)
7. **The security review of the server**: Phase 179's Decision 9 list
   checked by tests (a cross-site origin refused, framing headers,
   limits, a flood of half-open connections, oversized frames, slow
   clients, guessing across both listeners), recorded in this doc. (done 2026-12-14)
8. **Documents**: doc.go files, DEVIATIONS.md, CLAUDE.md's map,
   USERS-GUIDE.md's "The web server" no longer unfinished (but for the
   page, Phase 183's), HELP. (done 2026-12-14)

## The security review (subtask 7, 2026-12-14)

Phase 179's Decision 9, and this phase's list, each item with what holds
it (tests in `internal/webline` but where named).

| Item | What holds it |
| ---- | ------------- |
| Passwords in the clear: HTTPS off the loopback, plain HTTP there only with `vax.web.insecure` and a warning | cmd/govax's `TestWebSecurity`, `TestWebListeningInsecure`; `TestHTTPS`, `TestTerminalOverTLS` |
| The key file: 0600, refused if others may read it | `TestCertificateKeyMode` |
| Cross-site WebSocket hijacking: only the server's own origin and `vax.web.origins` | `TestUpgradeRefusals`, `TestOrigins`; an http origin at the TLS server, `TestTerminalOverTLS` |
| No cookies, sessions, or tokens | By construction: nothing in webline sets a cookie, and each WebSocket logs itself in |
| Headers: the policy, no framing, nosniff, no referrer, HSTS under TLS for a host name, no version in Server | `TestPage`, `TestHTTPS` |
| Proxies' headers believed only from `vax.web.proxy` | `TestProxy` |
| Only GET and HEAD of the page's files and the upgrade | `TestPage` (404, 405) |
| Limits before login: the grace, MaxPending, per address; HTTP's header timeout and size | `TestPendingLimits`, `TestPendingAndGrace`, `TestCloseServer`; `TestHalfOpenFlood` (30 requests never finished and the pending places held by half frames: the page still served, the next upgrade 503, the half frames closed at the grace) |
| Oversized frames and messages | websocket's `TestMalformed`; `TestMessageTooBig` (1009 before any key) |
| Slow clients | `TestSlowReader` (below) |
| Guessing: one Checker for both listeners, evasion refusing the right password, the same reply and delay for every refusal | breakin's `TestListenersCountTogether`, `TestDelay`, `TestRefusedCounts`; `TestGuessingAcrossListeners` (failures at SSH's Checker and the web dialog making one evasion, the right password then "User authorization failure" at the web, refused at the other listener, another address unaffected); the oracles (an unknown username and a wrong password answered alike) |
| The password never echoed nor kept | logindialog's tests; `TestWebLogin` (not in the output); the dialog clears its buffer after a check and at a timeout |
| net/http and crypto/tls in webline alone | `TestOnlyImporter` |

**Found and fixed: a browser that stops reading.** After the login a
connection had no deadline, so a client that kept its connection open
but read nothing filled the network's buffers and held the line's write
for ever, the frame writer's lock with it: the keep-alive's ping and the
close frame of a hang-up waited behind it, so the session never ended,
and a shutdown hanging the line up would wait too. Every write to a
browser now has a deadline, the keep-alive's own limit
(KeepAliveInterval times KeepAliveMax, 90 seconds by default), and a
write that fails closes the connection, which its reader sees as the
line's loss (`Line.send`). `TestSlowReader` fails without it (HangUp
waits) and passes with it.

## Where things stand

The phase is done (2026-12-14). Both probes have run (web180's and
web180b's READMEs, "What VMS answered"; S.6 has the rules). A web line
gets VMS's login dialog (`internal/logindialog`), its tries checked by
the one break-in Checker both listeners share (`internal/breakin`),
held to the probes' records byte for byte by webline's oracles; the
security review's items are tests. Until Phase 183's page, only a
program speaking the web terminal's WebSocket logs in; the next phase
is 181. DEVIATIONS.md's "[Phase 180] The web terminal's login dialog"
lists where govax's dialog differs from VMS's.

Follow-ups: sshline under a client that stops reading (its channel's
writes wait on SSH's window, as the web line's waited on TCP's; not
looked at here) *(Resolved in Phase 184: a hang-up waits on neither
line's client)*; Server.Close sends no close frame to a connection
still pending *(Resolved in Phase 183: it is told "shutdown", 1001)*; govax keeps no count of an account's login failures, so
a login after one isn't told "N failures since last successful login"
(web180's D03). *(Resolved in Phase 184: the count is kept and told.)*

## Progress log

### 2026-12-14

- Planned with the program (Phase 179's doc).
- Subtask 1, the survey (S.1 to S.5): conn177's dialog read byte by
  byte; the Guide to System Security found to give retries only to
  dialup lines, so the simh VAX's console (the only line its unlicensed
  VMS allows) can't record a web line's retries, and Decision 1 gives
  a web line the dialup rules; govax's code for the move of break-in
  detection, the announcement, the inquiry it doesn't send, ttline,
  and webline's hook. `testdata/web180` written (17 cases at OPA0:,
  with W180's one wrong password and NOBODY180's failures, so that no
  evasion can begin) and checked with `govax probe --check`. The
  subtasks rewritten: HTTPS moved before the dialog, which waits for
  the probe's record.
- Subtask 2, `internal/breakin`: sshline's database (`database.go`)
  and its `check` (now `Checker.Check`: evasion refused unlooked-at,
  one Authenticate at a time, the failure counted, the delay before a
  refusal, the events and alarms with the same texts) moved to a leaf
  (`TestLeaf`). sshline keeps its names as aliases (`AuthResult`,
  `BreakIn`, `AlarmKind`, the constants) and gains `Config.Checker`;
  without one it makes its own from its old fields, so its server-level
  tests pass unchanged; the database's tests moved with it. A test of
  two listeners' goroutines sharing one Checker: their failures make
  one evasion, which then refuses the right password without checking
  it, while another address goes on. cmd/govax's `newChecker` makes the
  one Checker (the authenticator, the LGI_ parameters, the events, and
  OPCOM's alarms) in `runMultiuser` and `runHeadless`, before either
  listener. `vax.sysgen.lgi_retry_tmo` (20) and `lgi_pwd_tmo` (30):
  `Sysgen.LGIRetryTmo` and `LGIPwdTmo`, F$GETSYI's `LGI_RETRY_TMO` and
  `LGI_PWD_TMO`, HELP CONFIGURATION KEYS, USERS-GUIDE.md's table.
- Subtask 3, HTTPS. webline's `certificate.go`: `LoadCertificate`
  reads the operator's certificate and key (PEM), or, for govax's own,
  makes a self-signed one (ECDSA P-256, 825 days, Apple's longest for a
  certificate a user trusts; server authentication; the names given)
  through files renamed into place, the key 0600 and refused if others
  may read it; govax's own (its organization "govax") is made again 30
  days before its end or when it doesn't name a host now served. The
  fingerprint is SHA-256 in colon-separated pairs, as browsers show it.
  The server: `Config.Certificate` makes it speak TLS 1.2 or later,
  HTTP/1.1 only (HTTP/2 left out of ALPN: a WebSocket's upgrade is
  HTTP/1.1's, which curl's and openssl's checks confirmed by hand);
  `Strict-Transport-Security` for a host name only (an IP address is
  ignored by browsers; localhost would bind the user's other servers);
  the policy's `wss:`. `Config.Proxies`: from a named proxy,
  X-Forwarded-For's last address not a proxy's is the client (for the
  limits and, in subtask 5, break-in detection), and X-Forwarded-Proto
  the scheme (for the origin check and the policy); from anywhere else
  both are ignored. cmd/govax's `webtls.go`: `vax.web.certificate` and
  `vax.web.key` (both or neither, checked before boot),
  `vax.web.insecure`, `vax.web.hosts`, `vax.web.origins`,
  `vax.web.proxy`, with validators and HELP; HTTPS off the loopback
  unless insecure, and wherever the operator names a certificate;
  the Host list is this computer's name (and its first part), the
  listening name, and `vax.web.hosts`, which govax's certificate also
  names. Phase 179's loopback refusal is gone. At start,
  `%GOVAX-I-CERTMADE`, the `https://` URL (naming the host as given:
  a listener at 0.0.0.0 reports itself as `[::]`), and
  `-GOVAX-I-CERTIFICATE`'s fingerprint; plain HTTP off the loopback
  warns (`%GOVAX-W-INSECURE`). Run by hand from a scratch home at
  0.0.0.0:18443: the certificate made, the page over TLS 1.3 with its
  headers and `wss:`, no ALPN for h2, the key 0600, a clean SIGTERM.
  The operator's certificate isn't among `config copy`'s system files:
  two profiles may serve one certificate. USERS-GUIDE.md's "The web
  server" no longer says loopback only, and has the keys' table.
- The probe's first run stopped in S00: `[180,1]` isn't a UIC (its
  group is octal, and 180 has an 8), and AUTHORIZE, run with the
  default directory the probe's, found no SYSUAF.DAT there and asked
  whether to make one. conn177 had set the default to SYS$SYSTEM first.
  Nothing was made on the VAX. W180 is now [173,1], and S00 and
  CLEANUP set the default to SYS$SYSTEM before AUTHORIZE.
- The second run stopped at D01: W180 had DISUSER, copied by AUTHORIZE
  ADD from the DEFAULT account; conn177 had cleared it (`/FLAGS=
  NODISUSER`), and web180 hadn't. S00 now clears it and shows the
  account. What the run did record: LGI_PWD_TMO 30 and LGI_RETRY_TMO
  20 (the defaults Decision 5 took), SYS$ANNOUNCE is defined on the
  simh VAX (the welcome before `Username:`), and SYS$WELCOME isn't.
  Also, from the author's SHOW INTRUSION after it: W180's logins, with
  the right password but DISUSER, were counted as break-in failures
  (TERM_USER, `_OPA0:W180`, count 2; AUTHORIZE's Login Fails 2).
  govax's `CheckRemoteLogin` calls a DISUSER account `Refused`, which
  isn't counted (subtask 5 to decide; unconfirmed whether VMS counts
  every refusal or only a disabled account's).
- The author found that when simh ended while the probe had handed
  them the keyboard, they had to press Ctrl/\ before Ctrl/C could stop
  the run. Fixed: termscript's hand-over ends by itself when the
  session does, telling an `InteractEnder` (cmd/govax's operator takes
  the keyboard back and says so); `TestInteractSessionEnds`;
  SCRIPTING.md's INTERACT.
- The probe's third run passed all 19 cases (web180's README, "What VMS
  answered"). What it changes: a failure waits for Return and asks
  again, after LGI_RETRY_LIM failures the dialog ends, at the console
  too (the guide gives retries to dialup lines alone), so Decision 1's
  retries are VMS's at every terminal, and only its hang-up is a remote
  line's. The username's editing is a hardcopy terminal's (DEL echoes
  `\X`, Ctrl/R closes the erasure with `\`, Ctrl/U is CR LF and the
  prompt), which ttline doesn't have. Ctrl/C and Ctrl/Y at
  `Username:` do nothing; at `Password:` they fail it. Ctrl/Z ends the
  dialog (at `Username:` with `*EXIT*` and "Error reading command
  input", "End of file detected"; at `Password:` as a failure). Return,
  Ctrl/C, Ctrl/Y, and Ctrl/Z each start a dialog; a letter doesn't. A
  qualifier after the username is DCL's "Unrecognized qualifier", asked
  again. An unanswered prompt ends the dialog ("Error reading command
  input", "Timeout period expired") 10 to 20 seconds after it, not
  LGI_PWD_TMO's 30. Break-in detection counted the unknown usernames
  against the terminal (an intruder at nine), not the timeout, the
  Ctrl/Z at `Username:`, or the qualifier. A good login after a failure
  is told `1 failure since last successful login`, which govax, keeping
  no count of an account's failures, doesn't say (a follow-up).
- `testdata/web180b`, a follow-up probe, written and checked (764
  statements): LGI_PWD_TMO and LGI_RETRY_TMO set apart (12 and 45) so
  that each unanswered wait's length names its parameter, the failure's
  wait for Return timed, letters typed during it, the hardcopy
  erasure's end (a letter, Ctrl/U, Return after DEL), and a username of
  70 characters.

- web180b ran: 7 cases, all passed. LGI_RETRY_TMO, not LGI_PWD_TMO,
  times `Username:` and `Password:` (45 seconds with LGI_PWD_TMO 12);
  a failure's wait for Return ends silently (by 90 seconds); keys
  during it are dropped; the hardcopy erasure closes with `\` before the
  next key that echoes; 70 characters give `Truncation`. Its suspect's
  expiration moved on by LGI_BRK_TMO at each failure, as breakin's
  database does. S.6 written from both records, and Decisions 7 to 10
  for what they leave open.
- Subtask 4, `internal/logindialog`: a leaf (`TestLeaf`), the dialog as
  a state machine (`Dialog`: `Key`, `Tick`, `Start`, `Verdict`, each
  given the time; `Deadline` says when to tick), returning `Step`s (the
  bytes to write, a `Check` for the caller, `LoggedIn` with the
  type-ahead, `Ended` and why). The username's editor is its own
  (`hardcopy.go`, Decision 8). S.6's rules, with LGI_RETRY_LIM and
  LGI_RETRY_TMO as `Config`'s; keys typed during a check are held for
  the session after a login and dropped after a failure (unconfirmed);
  Ctrl/R at `Password:` writes the prompt again, as ttline does with no
  echo (unconfirmed). Its tests are web180's and web180b's cases, each
  output the bytes VMS wrote.
- Subtask 5, the web line's logins. webline's `dialog.go` runs
  logindialog at each line: keys from `ReadKeys`, each read waiting no
  longer than the dialog's deadline, then `Tick`; each `Check` through
  `Config.Checker` (with none, nothing logs in), the keys after the
  password's Return and those typed during the check given to the
  dialog, which hands them back as type-ahead after a login
  (`UnreadKeys`) and drops them after a failure. A dialog's end without
  a login hangs up (`refuse`, close 1008, Decision 7). Until the first
  key that starts it, LoginGrace bounds the connection (Decision 2);
  once begun, `maxDialog` (5 minutes, govax's choice: an empty username
  asks again for ever, and a pending connection holds a place). Config
  gains `Checker`, `Announcement`, `RetryLimit`, `RetryTimeout`;
  `Dialog` stays, for a test; NOTYET is gone. cmd/govax gives the web
  listener the Checker SSH's uses, SYS$ANNOUNCE, LGI_RETRY_LIM, and
  LGI_RETRY_TMO. breakin's Checker now counts `Refused` (DISUSER, an
  expired account, no password) against the pair, as VMS counted a
  DISUSER account's logins (`TestRefusedCounts`); its doc says what
  web180 found of unknown usernames. LGI_PWD_TMO's help, USERS-GUIDE.md
  row, and Sysgen comment no longer say it times the dialog (web180b):
  F$GETSYI reports it, nothing else uses it. webline's system test logs
  in through the real dialog and a Checker over the system's
  authorization file (passwords set as sshline's test sets them):
  type-ahead after the password reaching DCL, the password never
  echoed, three wrong passwords hanging up, a good login after. The
  NOTYET tests became `TestDialogWithoutChecker` and the TLS test's
  dialog. Run by hand: a headless govax from a scratch home with
  `--webserver`, a raw WebSocket client in Python: the opening, a
  failure and its retry, a qualifier, the hardcopy erasure, byte for
  byte S.6's; the Checker's events in the log; a clean SIGTERM.
- Subtask 6, the oracle: webline's `oracle_test.go`, not multitest's
  (the dialog's bytes are webline's alone; the session after it, which
  a whole system would add, is out of the comparison by Decision 3).
  `TestWeb180Oracle`, `TestWeb180bOracle`, and `TestConn177Oracle` read
  each capture (`termscript.ReadRecord`) and replay its pieces at a
  server with the dialog: each piece's keys typed (a KEY's control key,
  TYPE PASSWORD's stand-in), govax's answer held to VMS's bytes after
  them. A login's piece is held to its first CR LF, and the session's
  pieces after it passed over to the record's "logged out at"; where
  the record starts a new dialog after one ended, govax's line must have
  hung up (or does once LGI_RETRY_TMO runs out), and a new connection
  goes on (Decision 7). The records' timings aren't replayed:
  LGI_RETRY_TMO is 2 seconds, so that the unanswered prompts time out
  within the test. conn177's C04 is held to its last `Username: `, the
  keys after it being a hand-over's. The announcement is the simh VAX's
  text; break-in detection's limit is raised (the console's failures
  would make govax's address an intruder). Every piece of the three
  records matches; a changed announcement fails all three.

- Subtask 7, the security review ("The security review" above): each
  item of Phase 179's Decision 9 and of this subtask's list, with what
  holds it. New tests: `TestHalfOpenFlood`, `TestMessageTooBig`,
  `TestSlowReader`, `TestGuessingAcrossListeners` (`security_test.go`).
  `TestSlowReader` found a browser that stops reading able to hold its
  line's writes, and a hang-up behind them, for ever; fixed with a
  deadline on every write (`Line.send`, `Server.writeLimit`).
- Subtask 8, the documents: USERS-GUIDE.md's "The web server" (the
  login dialog; the note now only of the page), its `--webserver` row;
  VAX-VMS-INTERNALS.md's break-in evasion (a refused account counts);
  DEVIATIONS.md's entry; CLAUDE.md's map (`breakin`, `logindialog`,
  webline's); PLAN.md's row and summary. The phase is done.
