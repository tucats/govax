# Phase 177 — connections

**Status:** planned 2026-12-13 (subtask 1, this doc), from Phase 176's
Part D outline. The author confirmed Part B the same day, Decisions 3,
5, 10, and 11 as recommended (the progress log).
"Where things stand", after the progress log, is the follow-up list.

Phase 176 made the script language; Phase 177 makes the way a script
reaches a VMS, and leaves it, something each developer configures once,
so that a script says only what it does at VMS and never how VMS is
reached (Phase 176's Decision 17). Phase 178 then runs probes through
it. Phase 176's doc has the program's request, its survey of the
probes and their runs (Part A), and the outline this doc plans in full
(Part D's "Phase 177 — connections").

## Goal

- A **connection**: a file in the script language naming how to reach
  one VMS (govax itself, or a host program on a pseudo-terminal: simh,
  telnet, a serial line), how to get from the transport's start to
  VMS's `Username:` prompt (CONNECT), how to leave VMS cleanly from
  wherever the session stands (DISCONNECT), the keys never to be typed
  at it, how many logins it allows at once, and the accounts a run may
  log in as. Each developer's connections are their own files, outside
  the repository; the built-in library has commented examples to copy.
- **Credentials held only in memory**: the passwords of the accounts a
  run logs in to, asked once at its start with echo off, held
  encrypted, typed only by a login dialog, never written anywhere, and
  forgotten when govax exits.
- **`LOGIN account` and `LOGOUT`** as statements, their dialogs
  procedures a connection may replace; `REQUIRES` for what only some
  connections have; `CLEANUP` that runs at every end, then the
  connection's DISCONNECT, then the host terminal reset.
- **DCL's prompt and output lines as VMS writes them** at a terminal
  (Phase 176's deviation): the prompt's CR and NUL, an output line's
  leading CR. A blind connection to govax (over SSH) needs it, since
  the library's DCL steps wait for `<NUL>$ `.
- The author's own simh connection, booting, running, and shutting VMS
  down cleanly with no step by hand but the password prompt.

## Part A — the survey (2026-12-13)

### A.1 What was read

- Phase 176's doc: Part A (the drivers, the idioms, what went wrong in
  the runs), Decisions 7, 9, 10, and 17, Part D, and the follow-up list.
- The code a connection builds on: termscript's `HostTerminal`
  (`host.go`: a host program on a pseudo-terminal, `HangUp` as SIGHUP
  then SIGKILL after five seconds, through `hostpty`), the `Interactor`
  hook INTERACT uses (`session.go`), `cmd/govax/hostscript.go` (`govax
  script --command`, which loads every host program as TARGET VMS and
  hangs it up at the end), `cmd/govax/root.go` (Phase 173's profile
  root, found by `ensureRoot` only on the console's path, after
  `--script` has set the console up), and expand.go's reserved words,
  which already keep `CONNECTION`, `CONNECT`, `DISCONNECT`, `LOGIN`,
  `LOGOUT`, `REQUIRES`, and `CLEANUP` from procedures.
- `internal/sshline`: a client authenticates with SSH's password, and
  the session starts logged in. govax over SSH has no `Username:`
  dialog; the client (`ssh`) asks `password:` on its own terminal, which
  in a connection is the pseudo-terminal the script types at.
- VMS's output in the records: `testdata/pwd153/vax/pwd153.raw` (122
  `Username:` prompts, logins with passwords, LOGOUT, Ctrl/Y at the
  login prompts) and every `testdata/*/vax/*.raw` for DCL's prompt.
- *VMS SYSAdmin II* (the course book, SYSMAN's reference): `SHUTDOWN
  NODE` and its qualifiers. *VMS SYSAdmin I*: SHUTDOWN.COM's "Shutdown
  options:" prompt, in AUTOGEN's chapter. Neither prints SHUTDOWN.COM's
  whole dialog.
- `testdata/tt143/README.md` and `ttprobe.py`: how the probes start simh
  today (the person boots, attaches the exchange volume at `sim>`, logs
  in, and presses Ctrl/\), and Ctrl/E, simh's WRU character, which a
  case may not type.

### A.2 VMS's login, from the records

pwd153's records give VMS 7.1's dialog at the console, OPA0:, whole
(one line here for each line VMS ended, in termscript's notation):

```text
<CR>                                      the script's Return
<BEL><LF><CR><LF>        Welcome to OpenVMS (TM) VAX Operating System, Version V7.1    <CR><LF>
<CR><LF>
<CR>Username: P153E<CR><LF>               the name echoed
<CR>Password: <CR><LF>                    the password not echoed
%LICENSE-I-NOLICENSE, no license is active for this software product<CR><LF>
%LOGIN-S-LOGOPRCON, login allowed from OPA0:<CR><LF>
        Welcome to OpenVMS (TM) VAX Operating System, Version V7.1<CR><LF>
    Last interactive login on Monday,  7-DEC-2026 11:25<CR><LF>
    Last non-interactive login on Monday,  7-DEC-2026 10:16<CR>
<ESC>[c<ESC>7<ESC>[255;255H<ESC>[6n<ESC>8<ESC>>   SET TERMINAL/INQUIRE
<CR><LF><NUL>$<SP>
```

So a login dialog is: a Return, wait for `Username: `, type the name,
wait for `Password: `, type the password, and SYNC on DCL's prompt (the
terminal's inquiries are answered by termscript's screen model, as in
every probe). LOGOUT is `LOGOUT` and VMS's line `<CR>  P153E        logged
out at  7-DEC-2026 14:14:39.81`; after it, the console waits for a Return
before the next `Username:`. Ctrl/Y at `Username:` or `Password:` is
`*INTERRUPT*` and ends the attempt. A password that has expired opens
the new-password dialog (Phase 153), which a login dialog must notice
rather than wait out: `WAIT FIRST` on DCL's prompt and `New password:`.

### A.3 DCL's prompt and output lines, from the records

Phase 176's subtask 7 counted 4,188 DCL prompts in the records, each
`<NUL>$ `, and found no `$ ` that was a prompt without the NUL. The
prompt after a command's output is `...<CR><LF><CR><NUL>$ ` (the record
`MK<CR><LF><CR>ENDMARK<CR><LF><CR><NUL>$ `), and after the login's
inquiries `<CR><LF><NUL>$ `; a command's output line begins with a CR.
govax writes `$ ` with neither the CR nor the NUL, and an output line
without its CR (DEVIATIONS.md's Phase 176 entry, Appendix C). The
records don't hold DCL's prompt after `SET PROMPT` or after Ctrl/Y at
DCL (the Ctrl/Y records are at the login prompts), which dcl.inc's
comments list as unconfirmed.

Where the bytes differ at govax: the driven terminal's read with a
prompt (`corevms/ttdriver.go`'s `ttReadPrompt`, `driven.go`) and the
terminal's record writes. What a fix changes: every capture and byte
comparison of a terminal line (10 files in `testdata` hold `: $<SP>`;
the multitest sessions; the EDT oracles' normalizing of "DCL's prompt
after EDT", Phase 166) and USERS-GUIDE.md's chapter 14 quotations.
Non-terminal input (a pipe) has no prompt and is untouched.

### A.4 Shutting VMS down

SYSMAN's `SHUTDOWN NODE` "invokes SYS$SYSTEM:SHUTDOWN to shut down one
node ... You can enter the shutdown command in one command line,
instead of executing the SHUTDOWN.COM procedure", with
`/MINUTES_TO_SHUTDOWN=number` (0 by default), `/REASON=text`,
`/[NO]AUTOMATIC_REBOOT` (no reboot by default), `/[NO]SPIN_DOWN_DISKS`,
`/[NO]INVOKE_SYSHUTDOWN`; "SYSMAN does not require you to remain
logged in to the system during the shutdown, as long as you set the
environment to the local node" (*VMS SYSAdmin II*, 7–125). So a
DISCONNECT can shut VMS down with one line and no questions to answer,
where SHUTDOWN.COM's dialog (its questions not printed in the manuals
read) would have to be confirmed question by question. What VMS 7.1
writes as the shutdown ends, and what simh does then (the VAX halted
at `sim>`, or VMS looping until Ctrl/E), is the probe's (A.6).

### A.5 simh, from the records and the procedure

From tt143's procedure and the records: simh starts at `sim>` (where
the person attaches the exchange volume and boots), Ctrl/E stops the
VAX and returns to `sim>` ("Simulation stopped, PC: ..." in pwd153's
record), and `EXIT` at `sim>` ends simh. What simh does on SIGHUP (the
hang-up every termscript run against it ends with today) isn't
recorded; Phase 176's runs only saw that it ended within the five
seconds or was killed.

### A.6 What the probe has to settle

A short probe, run on the author's simh VAX through today's `govax
script --command` with INTERACT for the login (the `manual` connection
doesn't exist yet):

1. DCL's prompt after `SET PROMPT="GO> "` and after `SET PROMPT` back to
   the default; after Ctrl/Y interrupting a command (`WAIT 00:01:00`);
   after Ctrl/C there.
2. LOGOUT's output and what the console does after it (a Return, the
   welcome, `Username:`), and one login typed by the script with a test
   account's password (a throwaway account the probe makes, so no real
   password is in the record).
3. `MCR SYSMAN` with `SET ENVIRONMENT/NODE=` the local node (or none)
   and `SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=0/REASON="probe"`: its output,
   the end of the shutdown, and whether the VAX halts to `sim>` by
   itself; then Ctrl/E if it doesn't, and `EXIT` at `sim>` and simh's
   end.
4. Separately, by hand: simh at `sim>` sent SIGHUP (`kill -HUP`), and
   whether it ends at once.

### A.7 What the evidence doesn't ask for

- **Several terminals in one script** (Part D's item 8). The author's
  simh allows one login (`LOGINS 1`); the multiuser probes so far used
  batch jobs as the second user. govax's multiuser tests are in Go
  (multitest). Nothing waits on it.
- **A telnet client in govax.** A host `telnet` (or `nc`) on the
  pseudo-terminal serves a real VAX.
- **A password store between runs.** Every run so far had someone at
  the keyboard; the keychain stays a candidate.

## Part B — decisions

Recommendations; the four that most shape the phase were put to the
author and are marked confirmed.

**1. A connection is a file of the script language** (Part D's item 1).
`NAME.connection` holds one block:

```text
! simh.connection: VMS 7.1 on the simh VAX, booted for each run.
CONNECTION simh
    TRANSPORT COMMAND "vax /Users/me/vax/vax.ini"
    TARGET VMS
    LOGINS 1
    ACCOUNT SYSTEM
    ACCOUNT TESTER
    FORBID KEY CTRL/E
    CONNECT
        WAIT "sim> " TIMEOUT 30
        TYPE "BOOT CPU"
        WAIT "Username: " TIMEOUT 300
    END CONNECT
    DISCONNECT
        ...
    END DISCONNECT
END CONNECTION
```

- `TRANSPORT GOVAX` (govax's console, booted in-process as `--script`
  boots it: a knowing terminal) or `TRANSPORT COMMAND "…"` (a host
  program on a pseudo-terminal, by `/bin/sh -c`: a blind one).
- `TARGET VMS` or `TARGET GOVAX` says what `IF TARGET` tests: a
  connection to govax over SSH is a blind terminal and TARGET GOVAX.
  TRANSPORT GOVAX implies GOVAX; COMMAND defaults to VMS.
- CONNECT runs from the transport's start to VMS's `Username:` (or,
  for a transport that logs in itself, as ssh does, to DCL's prompt;
  then `LOGGED IN` in the block says so). DISCONNECT leaves VMS from
  wherever the session stands; only if it fails or times out is the
  transport hung up.
- `FORBID KEY name` (any number): a key no statement outside the
  connection's own blocks may type, checked when loading (KEY, SEND,
  TYPE's text) and again when typing (a value WAIT MATCH kept).
  INTERACT's keys are the person's, and not checked.
- `LOGINS n` (1 if not given), `ACCOUNT name` (any number; a LOGIN of
  another account is refused when loading). `EXCHANGE …` is Phase
  178's word, reserved now.
- The connection's statements run in the same session as the script,
  noted in the capture with labels that name the file
  (`simh.connection:12`), so a capture shows the boot and the shutdown.

**2. Configured once, where** (Part D's item 2). A developer's
connections are `*.connection` in `connections/` in the profile's root
(Phase 173), outside the repository; `vax.script.connection` names the
default; `govax script --connection NAME FILE` chooses one for a run.
The key goes in `configKeys` and `HELP CONFIGURATION KEYS`. `govax
script` finds the root without making it (a run with no root has only
the built-in connections). A name is looked for in `connections/`
first, then in the built-in library, as an INCLUDE is.

**3. The built-in connections.** In the library, each commented to be
copied: `simh.connection` (the author's way, every step explained, its
paths placeholders), `telnet.connection` (a real VAX: `telnet host`,
wait for `Username:`; DISCONNECT is LOGOUT and the transport's end),
`ssh-govax.connection` (a multiuser govax: `ssh -p PORT account@host`,
`LOGGED IN`, TARGET GOVAX), and `manual.connection`, what a run uses
when nothing is configured: its transport is the person's shell
(`$SHELL`, `/bin/sh` if unset) on the pseudo-terminal, its CONNECT an
INTERACT ("connect to VMS as you like, then press Ctrl/\ at
`Username:`"), its DISCONNECT an INTERACT ("leave VMS as you like, then
press Ctrl/\"). So a run with no configuration behaves as today's
probes do, with the person at both ends. **(Confirmed 2026-12-13.)**

**4. `--command` stays**, as an ad-hoc connection: TRANSPORT COMMAND
with no CONNECT or DISCONNECT, the script starting at once and the
program hung up at the end, as today. `--command` and `--connection`
can't be given together. `govax --script FILE` is the built-in `govax`
connection (TRANSPORT GOVAX), unchanged.

**5. Credentials** (Part D's item 3). A leaf package,
`internal/credential`: a `Store` made with a random key (32 bytes from
`crypto/rand`) when the run starts; `Put(account, password)` seals the
password with AES-GCM and clears the plain bytes it was given;
`Use(account, func(plain []byte))` opens it into a buffer, calls the
function, and clears the buffer. Its doc says plainly that Go can't
promise no copy is ever left (the garbage collector moves nothing on
the heap, but a string conversion or a stack copy can't be ruled out),
and that the encryption is against a password lying plain in a core
dump or a swap file, not against someone who can read the process's
memory while it runs. Before the run (after loading) govax asks, on
the operator's terminal with echo off (`golang.org/x/term`'s
`ReadPassword`), `Password for SYSTEM on simh: `, once for each
account the run's LOGINs name. With no terminal to ask at (standard
input not a terminal), a run that logs in is refused before it starts:
`%GOVAX-F-SCRIPTSEL`-like, "the run logs in as SYSTEM and no one is at
a terminal to give its password". No environment variable, no file, no
option carries a password. **(Confirmed 2026-12-13.)**

**6. A password is typed only by a login dialog.** `TYPE PASSWORD
account` types the account's password and a Return, and is allowed only
in a connection file and in the library's `vms.inc`, the files that
hold login dialogs; anywhere else it is a syntax error when loading.
The capture notes the statement (`# 4.3 TYPE PASSWORD SYSTEM`), never
the keys, and VMS doesn't echo at `Password:`. No statement can name a
password's value, so none can show one (SAY, NOTE, a string, WAIT
MATCH): the lint's refusal of Part D is true by construction. A
password-changing probe types its test accounts' made-up passwords as
literals, as pwd153 did.

**7. `LOGIN account` and `LOGOUT`** (Part D's item 4). Both are
carried out when loading, as procedure calls: LOGIN to `LOGIN_DIALOG
account`, LOGOUT to `LOGOUT_DIALOG`, from `vms.inc` unless the
connection defines its own (a console that needs no Return before
`Username:`, a site's banner, ssh's own password prompt). The loader
collects the accounts LOGIN names, for the passwords to ask and for the
connection's ACCOUNT list. `vms.inc`'s LOGIN_DIALOG is A.2's: a Return,
`Username: `, the name, `Password: `, TYPE PASSWORD, then `WAIT FIRST`
on DCL's prompt (the login's end) or `New password:` (a failure: the
password has expired). At run time the session knows whether it is
logged in: a LOGIN while logged in on a `LOGINS 1` connection logs out
first; a LOGOUT while not logged in does nothing. On TRANSPORT GOVAX
(`--script`, multitest's driven console) the console is logged in by
the boot: LOGIN of the console's account (SYSTEM, or `--user`'s) is a
SYNC on its first prompt, which ends the opening Phase 176's scripts
need (`IF TARGET VMS … INTERACT … ELSE SYNC`), and LOGIN of another
account there is refused when loading until govax can log a second
terminal in from a script (a candidate). LOGOUT at govax's console ends
the session, and so govax.

**8. `REQUIRES`** (Part D's item 5). `REQUIRES LOGINS n`, `REQUIRES
TARGET VMS|GOVAX`, and (reserved for Phase 178) `REQUIRES EXCHANGE
kind`. Checked when loading against the connection; a run that can't
meet it is refused before anything starts, its reason naming the need
and the connection.

**9. `CLEANUP` and every end** (Part D's item 6). `CLEANUP … END
CLEANUP`, at most one, in the main script, runs once at every end: the
last statement, a failure that stops the script, `WATCH … STOP`, EXIT,
Ctrl/C, SIGTERM, and SIGHUP. A failure in it ends it. Then the
connection's DISCONNECT runs (its own timeouts; Ctrl/C during it hangs
up at once). Then the transport is hung up if it hasn't ended, and the
operator's terminal is reset (`<ESC>>` numeric keypad, `<ESC>[?1l`
cursor keys, `<ESC>[r` the scrolling region, `<ESC>[m`), whatever the
session left (Phase 176's A.6, 1).

**10. DCL's prompt and output lines as VMS writes them** (A.3), in this
phase, before a blind connection to govax: the rules worked out from
the records alone (every `<NUL>$ ` and its context, every output line's
start), written as the terminal driver's, and every expected output
that changes updated in the same subtask. The entry in DEVIATIONS.md
moves to DEVIATIONS-RESOLVED.md, and Phase 166's "DCL's prompt after
EDT" normalizing goes. **(Confirmed 2026-12-13.)**

**11. The author's simh connection shuts VMS down** with SYSMAN's
`SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=0` (A.4), not SHUTDOWN.COM's
dialog, and then leaves simh as the probe shows it must (Ctrl/E if the
VAX doesn't halt, `EXIT` at `sim>`, simh's end waited for). Phase 176
noted it does this at each run's end unless the author would rather
not. **(Confirmed 2026-12-13.)**

**12. Several terminals stay a candidate** (A.7).

## Part C — subtasks

1. **The survey and plan** (this doc).
2. **The probe** (A.6; `testdata/conn177`; done 2026-12-13): the script, run on the simh
   VAX by the author through `govax script --command` with INTERACT for
   the login, its README, and its record under `vax/`. Its answers go
   into Decisions 7 and 11 and dcl.inc's comments (the two unconfirmed
   prompts). Needs the author.
3. **DCL's prompt and output lines** (Decision 10; done 2026-12-13): the rules from the
   records, the terminal driver's prompt and record writes, every
   expected output, chapter 14's quotations and its Appendix C line,
   DEVIATIONS.md's entry resolved.
4. **Credentials** (Decision 5; `internal/credential`; done 2026-12-13): the store, the
   asking with echo off, the refusal with no terminal; tests (sealing,
   clearing, a wrong key, Use's buffer cleared).
5. **Connections** (Decisions 1–4; done 2026-12-13): the CONNECTION block parsed and
   loaded with a script (labels naming the file, FORBID checked when
   loading and typing), TRANSPORT COMMAND and GOVAX, the root's
   `connections/`, `vax.script.connection`, `--connection`, `--check`
   with a connection and of a connection file, `--library` listing the
   built-in ones; tests on the fake terminal and against a small host
   program that plays a VAX console (`sim>`, `Username:`, `$ `).
6. **LOGIN, LOGOUT, and TYPE PASSWORD** (Decisions 6 and 7; done 2026-12-13): `vms.inc`,
   the accounts collected when loading and asked before the run, the
   session's logged-in state, LOGIN at govax's console; tests with the
   play-VAX program and at govax.
7. **REQUIRES, CLEANUP, and every end** (Decisions 8 and 9; done 2026-12-13): each end
   (signals included) running CLEANUP and DISCONNECT, the hang-up only
   after DISCONNECT fails, the operator's terminal reset; tests.
8. **The worked example** (done 2026-12-13): `testdata/edt172`'s scripts and
   `testdata/script176/probe.script` open with LOGIN; the author's simh
   connection written from `simh.connection` and run end to end (boot,
   probe, shutdown), and the same script through `manual`. Needs the
   author.
9. **Documentation** (done 2026-12-13): USERS-GUIDE.md's chapter 14 (connections,
   credentials, LOGIN and LOGOUT, REQUIRES, CLEANUP), `HELP
   CONFIGURATION KEYS`, termscript's doc.go, CLAUDE.md's map, PLAN.md.
10. **The author's hands-on check** (done 2026-12-13): their own connection file, a run
    that logs in and out as two accounts, a failure that stops the
    script with CLEANUP and the shutdown following, Ctrl/C mid-run.
11. **The close-out** (done 2026-12-13).

## Progress log

### 2026-12-13

- Subtask 1, the survey and plan (done 2026-12-13): Part A from Phase
  176's doc, the code a connection builds on, pwd153's login records,
  the prompt records, and the SysAdmin course books (SYSMAN's SHUTDOWN
  NODE, which makes a shutdown one line, Decision 11); Part B's twelve
  decisions, four marked for the author's confirmation; Part C's eleven
  subtasks. Phase 176's follow-ups for this phase (the prompt deviation,
  the two unconfirmed prompts, LOGIN ending the scripts' opening, the
  author's simh shutting down) are Decisions 10, 7, and 11 and A.6.

- The author's answers (2026-12-13): Decision 3, the `manual`
  connection (the person's shell) as the default; Decision 5,
  passwords asked at the run's start and a run that logs in refused
  with no terminal; Decision 10, the prompt fixed in this phase;
  Decision 11, the simh connection shutting down with SYSMAN's SHUTDOWN
  NODE. All as recommended.

- Subtask 2, the probe, prepared (2026-12-13; the run on the VAX
  pending): `testdata/conn177/probe.script` and its README. Six cases:
  the prompt after SET PROMPT (C01), Ctrl/Y (C02), and Ctrl/C (C03);
  LOGOUT and a login the script types as a throwaway account C177, its
  password made up, then the operator's own login as SYSTEM at an
  INTERACT (C04); C177 removed (C05); SYSMAN's SHUTDOWN NODE to the end,
  the VAX halted (by itself, or Ctrl/E), and simh's EXIT (C06). simh on
  SIGHUP is a step by hand in the README. Written in Phase 176's
  language with dcl.inc and utility.inc, a RECOVER of DCL_INTERRUPT, and
  the keyboard handed over when the shutdown doesn't end as expected;
  no WATCH "sim> " STOP, since C06 ends at `sim>`.
  - A dry run at govax first (C01 to C03, and C04's and C05's account
    commands, the opening INTERACT replaced by a SYNC), as Phase 176's
    A.6, 6 advises: it found two mistakes in the script (after a WAIT
    that keeps DCL busy, SYNC QUIET can't be met on a knowing terminal,
    so C02 and C03 SLEEP; and SET PROMPT with no text, below) and one in
    govax. **SET PROMPT with no text asked `_Prompt:`**, where the DCL
    Dictionary says "If you do not specify the string parameter with the
    SET PROMPT command, the default DCL prompt ( $ ) is restored": the
    grammar's `/prompt` on the parameter made it required. Removed, so
    the text is optional and its absence restores the default, as `""`
    already did (`TestSetPrompt`, which fails on the old grammar); HELP
    SET PROMPT and USERS-GUIDE.md's table say `SET PROMPT[="text"]`.

- Subtask 2, the probe (done 2026-12-13): the author ran it on the simh
  VAX, all six cases passing, and the hang-up check by hand. The record
  is `testdata/conn177/vax/conn177.capture`; its README's "What it
  found" has the bytes. What it settles:
  - **Decision 7's dialog is confirmed** as A.2 wrote it: LOGOUT's line,
    then a Return before `<CR>Username: `, the name echoed, `<CR>Password: `
    unechoed, and DCL's prompt; `vms.inc`'s LOGIN_DIALOG can be written
    from it.
  - **The NUL is DCL's own**: a SET PROMPT prompt has it (`<CR><NUL>GO> `),
    as does the prompt after Ctrl/Y; SYSMAN's `<CR>SYSMAN> ` hasn't.
    dcl.inc's two unconfirmed prompts are confirmed, its comments and
    example say so (`PROMPT "<NUL>GO> "`), and so does USERS-GUIDE.md's
    14.7. For subtask 3: the NUL belongs to DCL's prompt, not to the
    terminal driver's prompt writing, so a utility's prompt keeps none.
  - **Decision 11 holds, simpler than planned**: SHUTDOWN NODE gives
    `SYSMAN> ` back at once and the shutdown runs on to `SYSTEM SHUTDOWN
    COMPLETE - use console to halt system`; simh then halts the VAX
    itself on the idle loop (`Infinite loop, PC: ...`, `sim> `), and
    `EXIT` answers `Goodbye`. So the simh connection's DISCONNECT is:
    back to DCL, `MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=0`, wait
    for `SHUTDOWN COMPLETE`, wait for `sim> ` (Ctrl/E only if it doesn't
    come), `EXIT`, `Goodbye`, the end.
  - **A hang-up kills simh at once** (V3.12-2 by hand, and V4.0-0,
    the probe's, seen by the author afterwards: `sim> zsh: hangup`), with no chance to close its disk files, so
    DISCONNECT is the only clean end and Decision 9's order (DISCONNECT,
    then the hang-up only if it fails) matters.
  - Ctrl/Y and Ctrl/C at DCL echo as govax already does, the NUL apart.

- Subtask 3, DCL's prompt and output lines (done 2026-12-13): govax's
  driven terminal (the console, multitest, `--script`, SSH lines; a
  stream terminal is untouched) writes a read's prompt and the records
  after it as the records show VMS's driver and RMS writing them.
  - **The rules**, from the records (A.3, conn177, tt143, mu151, edt166,
    pwd153): a prompt starts with CR when the row is at the left margin
    (`\rSYSMAN> `, `\r_To: `, `\rTopic? `, `\rUsername: `), with CR LF
    when it isn't (EDT's leave, `...[24H\r\x1b>` then `\r\n\0$ `), and
    with nothing after a notice's blank row (`<ESC>8\r\n\r\n\0$ `) or
    a CR just written (EDT's QUIT, `\x1b>\r` then `\0$ `); DCL's own
    prompt, the command read's, has the NUL after that (`\r\0$ `); a
    `$QIO` read's prompt, SET PASSWORD's `Old password: `, and REQUEST's
    `REQUEST - Message? ` are written as given. A line read that Return
    ends leaves a CR owed, paid at the head of the next write unless it
    starts with one, so a command's first line is `\rENDMARK` and
    `Exit\r\n\r\0$ ` follows an image's end. "At the left margin" is
    VMS's driver column: a CR or a formatted newline closes the row, a
    printable or a formatted escape sequence opens it, a raw LF leaves it.
  - **The code**: `outq.go`'s `cursorState` (`open`, `crOwed`, `bare`)
    and `format`; `driven.go`'s `promptText`, the prompt stored with its
    CR so Ctrl/R, a broadcast's refresh, and Ctrl/T write it again as VMS
    does; `TerminalReadOptions`' `Command` and `PlainPrompt`, which DCL
    sets through `dclshell`'s `PromptKind` (the command level and Ctrl/Y's,
    REQUEST's, the debugger's, the password reads).
  - **A bug found**: the escape parser took `B` in `ESC ) B` (an
    intermediate byte, then the final) for a printable; fixed
    (`TestFormat`'s "intermediate character").
  - **Tests**: `TestFormatOwedCR`, `TestDriven_promptText`,
    `TestDriven_owedCR`; every expectation that held govax's old bytes
    (corevms, multitest's transcripts, which now drop NULs as CRs,
    sshline, cmd/govax's pty tests); `testdata/scripts`' and
    `testdata/script165`'s captures, edited by hand by these rules and
    checked against the run; the EDT oracles' stale entries (edt169c's
    C07 picture 11, edt171's C11) gone, and Phase 166's normalizing of
    "DCL's prompt after EDT" with them.
  - **Docs**: USERS-GUIDE.md's chapter 14 (the quotations, `<CR>` and
    `<NUL>` explained, 14.7, Appendix C's line gone);
    VAX-VMS-INTERNALS.md's paragraph on a prompt's bytes; the Phase 176
    entry moved to DEVIATIONS-RESOLVED.md. What is left (recall's three
    NULs, DBG>'s eight, and four unconfirmed choices) is DEVIATIONS.md's
    new "[Phase 177] DCL's prompt and records at a terminal" entry.

- Subtask 4, credentials (done 2026-12-13): `internal/credential`, a
  leaf, as Decision 5 has it.
  - **The store**: `New` makes a 32-byte key from `crypto/rand` and an
    AES-256-GCM cipher from it, the key cleared once expanded; `Put`
    seals a password under a new random nonce with the account's name
    as GCM's additional data (so one account's sealed password can't be
    opened as another's) and clears the bytes it was given, even when
    it fails; `Use` opens one into a buffer, calls its function with the
    store's lock let go (a dialog may use the store again), and clears
    the buffer when the function returns or panics; `Forget` clears the
    sealed bytes and drops the cipher. Account names are compared as
    VMS's user names are, in capitals.
  - **Asking**: `Ask(store, connection, accounts, terminal)` asks
    `Password for SYSTEM on simh: ` once for each account not held, in
    the order given, unechoed (`Operator`, the host terminal through
    `golang.org/x/term`'s `ReadPassword`), and ends each prompt's line
    itself, since the Return wasn't echoed. With no terminal it asks
    nothing and gives a `*NoTerminalError`: "the run logs in as SYSTEM
    and no one is at a terminal to give its password" (the accounts
    listed as prose when there are several). The end of input (Ctrl/D)
    ends the asking with an error; an empty answer is taken as given.
  - The doc says what the encryption is for (a password plain in a core
    dump or swap file) and what it isn't (a reader of the live
    process's memory), and that Go can't promise no copy is left.
  - **Tests**: sealing (the plain text nowhere in the sealed bytes, a new
    nonce each time), `Put`'s clearing, `Use`'s buffer cleared after a
    return and a panic, a wrong key, another account, a changed byte, a
    short box, not held, `Forget`, the asking (order, duplicates, held
    accounts skipped, answers cleared), the refusal, the end of input,
    and `TestLeaf`; all under `-race`.
  - Not yet wired: the loader collecting LOGIN's accounts, the asking
    before a run, and the refusal's `%GOVAX-F-` message are subtask 6's,
    with LOGIN; CLAUDE.md's map has the package now, ahead of subtask 9.

- Subtask 5, connections (done 2026-12-13): Decisions 1 to 4.
  - **The file** (termscript's `connection.go`): one CONNECTION block,
    named as its file is (`simh.connection` holds `CONNECTION simh`; a
    name may have `-` in it, for `ssh-govax`), with TRANSPORT GOVAX or
    TRANSPORT COMMAND "…" (required), TARGET (VMS for a command, GOVAX
    for govax, which may be no other), LOGINS (1 to 99, 1 by default),
    ACCOUNTs (VMS user names, in capitals), FORBID KEYs (any name KEY
    takes), LOGGED IN, and a CONNECT and a DISCONNECT block, each at
    most once; EXCHANGE is refused as reserved. Outside the block, only
    PROCEDUREs and INCLUDEs; inside CONNECT and DISCONNECT, no CASE,
    SETUP, RECOVER, PROCEDURE, or INCLUDE, from a procedure either. A
    script's own CONNECTION line is refused: a connection is a file of
    its own.
  - **Loading** (`LoadOptions.Connection`): the file first (its
    procedures defined, callable from the script too), then CONNECT
    expanded into a list of its own, then the script, then DISCONNECT,
    in the order they run. Their labels name the file
    (`simh.connection:12`, `simh.connection:12.3` in a procedure), a
    statement's `Source` is the file, and a failure's `File`, so
    SCRIPTFAIL names the connection's file and line. The connection's
    TARGET is the run's unless one is given. A script statement that
    types a forbidden key (KEY, or a TYPE or SEND whose known text holds
    its code, in a procedure too) is a syntax error at its line; a key
    from a match is refused when typed, as a failure; the connection's
    own statements and INTERACT may type any key. `collect`'s body is
    `collectLines` now, which reads the file's lines outside the block,
    and SET TRACE CALLS's test for a procedure's statement looks past
    the file's name (whose `.connection` has a dot).
  - **Running** (`Script.Run`): CONNECT, the script, DISCONNECT, each of
    the connection's lists in RECOVER's mode, so any failure ends it. A
    failed CONNECT is noted ("the connection simh's CONNECT failed, so
    the script's statements don't run") and the script's statements are
    passed over; DISCONNECT runs however the script ended, the script's
    watches dropped first, unless the session has ended or the operator
    stopped the run (subtask 7 makes Ctrl/C run CLEANUP and DISCONNECT).
  - **The built-in connections** (`library/*.connection`, embedded with
    the `.inc` files; `LibraryConnections`, `LibraryConnection`):
    `govax`, `manual` (the person's shell, `exec "${SHELL:-/bin/sh}"`,
    and an INTERACT at each end), `simh` (Decisions 1 and 11 with the
    probe's steps: `BOOT CPU`, a `>>>` answered with `BOOT DUA0`; then
    DCL_INTERRUPT, `MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=0`,
    SHUTDOWN COMPLETE, `sim>` or Ctrl/E, EXIT; FORBID KEY CTRL/E),
    `telnet` (FORBID KEY CTRL/]), and `ssh-govax` (LOGGED IN, TARGET
    GOVAX). Until subtask 6, ssh-govax's CONNECT hands over the keyboard
    for ssh's password, and simh's and telnet's DISCONNECT assume the
    session is logged in.
  - **`govax script`** (`cmd/govax/connection.go`): `--connection NAME`,
    or `vax.script.connection` (in `configKeys` and `HELP CONFIGURATION
    KEYS`' new "Terminal scripts", the help library rebuilt), or
    `manual`. A name is `connections/NAME.connection` in the profile's
    root, found without making it, then the library's; a name with a
    directory or the type `.connection` is a host file. TRANSPORT
    COMMAND runs on the pseudo-terminal; TRANSPORT GOVAX boots govax in
    the process through `--script`'s run (`scriptOptions.connection`).
    `--command` is the ad-hoc connection it was, refused with
    `--connection`. `--check --connection` loads both, `--expand`
    showing CONNECT and DISCONNECT around the script and the count
    including them; `--check NAME.connection` checks a connection file
    alone; `--target` isn't taken with `--connection`; `--library`
    lists the connections after the files, each with its first line and
    its TRANSPORT and TARGET.
  - **Tests**: termscript's `TestConnectionLoad`,
    `TestLibraryConnections`, `TestConnectionErrors` (20 refusals),
    `TestConnectionForbidLoading`, `TestConnectionRun` (the order, a key
    from a match refused, a failed CONNECT), `TestConnectionEnded`;
    cmd/govax's `TestScriptConnection_runs` (a shell script playing a
    VAX's console, `sim>` to `Username:` to `$ ` and back, by
    `--connection` and by the key), `_failures`, `_refusals`, `_check`,
    and `_govax` (TRANSPORT GOVAX booting govax). `TestHostScript_refusals`
    now expects a connection nowhere where it expected `--command is
    required`; `TestScriptCheck_library` compares the files' part.
  - USERS-GUIDE.md: 14.5's table (`--connection`, `--library`) and a
    paragraph in 14.11 on what runs without `--command`, until subtask
    9's chapter.
  - Choices, not from the plan: `--check` without `--connection` loads
    no connection (as before), so its target is still `--target`'s; the
    CONNECTION's name must be its file's.

- The author's leave (2026-12-13): the rest of the phase run through
  without stopping, a commit after each subtask, until its end or until
  the author's input or hands are needed (subtasks 8 and 10).

- Subtask 6, LOGIN, LOGOUT, and TYPE PASSWORD (done 2026-12-13):
  Decisions 6 and 7, in termscript's `login.go` and the library's
  `vms.inc`.
  - **Loading**: LOGIN and LOGOUT are carried out by the expander, each
    as a statement and its parts, calls in a frame of the statement's
    own: `12 LOGIN TESTER`, `12.1 LOGOUT_DIALOG INTERRUPT YES` (run
    when logged in as another account), `12.2 LOGIN_DIALOG TESTER`
    (unless logged in as TESTER already), each part followed by a
    statement noted nowhere that records the new state (`! logged in as
    TESTER` in `--expand`), so a dialog that fails leaves the state as
    it was. At the run the LOGIN or LOGOUT statement says which parts
    run (`Session.jump`, which the runner follows). The dialogs are
    vms.inc's, read from the library when a LOGIN or LOGOUT needs them,
    unless the connection (or the script) defines both; one alone is
    refused. An account a connection's ACCOUNT lines don't name is
    refused (a connection with none takes any).
  - **vms.inc**: LOGIN_DIALOG is conn177's: a Return, `Username: `, the
    name, `Password: `, TYPE PASSWORD, then WAIT FIRST on `<NUL>` (the
    NUL every DCL prompt starts with, whatever a LOGIN.COM's SET PROMPT
    makes the rest), `User authorization failure`, or `New password:`,
    the last two a FAIL. LOGOUT_DIALOG types LOGOUT and waits for
    `logged out at`, with INTERRUPT YES a Ctrl/Y first. A local
    vms.inc isn't read in the library's place, since TYPE PASSWORD may
    stand only in the library's and in the connection file itself (not
    a file it includes): a syntax error anywhere else.
  - **A connection that logs in itself** (LOGGED IN; govax's console):
    the session is logged in from its start as the console's account
    (`LoadOptions.Console`, which cmd/govax gives as `--user`'s, and
    multitest as SYSTEM or the Line's user) or the connection's first
    ACCOUNT (refused, if it names none). LOGIN of that account is a SYNC
    at a knowing terminal and nothing at a blind one (CONNECT has
    waited for the prompt); another account is refused when loading;
    LOGOUT types LOGOUT and waits for the end, with no dialog, since
    govax's console writes LOGOUT's line only as govax exits, after the
    session has ended.
  - **TYPE PASSWORD** (`typePasswordDef`) types the password from
    `Options.Passwords` (termscript's `Passwords` interface, which
    credential's Store meets) and a Return, the copy the session makes
    cleared after typing, and not checked against FORBID KEY (the
    password isn't the script's to choose). The capture notes the
    statement only. `Script.Passwords` lists the accounts every TYPE
    PASSWORD in the run names (CONNECT's and DISCONNECT's too), and
    cmd/govax's `askPasswords` asks for them before anything starts,
    on standard error, the run refused with `%GOVAX-F-SCRIPTPWD,
    script NAME can't be run without its passwords` and the reason
    (no one at a terminal; Ctrl/D). The store is forgotten at the end.
  - **FAIL "reason"**, a statement not in the plan: a failure with its
    text, for a WAIT FIRST's arm that is the wrong outcome (the
    dialog's refused password).
  - **The built-in connections**: ssh-govax's CONNECT types the password
    and waits for DCL's prompt; simh's DISCONNECT begins with `LOGIN
    SYSTEM` (the shutdown needs SYSTEM, from wherever the session
    stands), and its CONNECT waits for the startup's end (the SYSTEM
    job's `Accounting information:` and `Elapsed time:`, then quiet),
    since VMS's console asks for a user name only after a Return
    (edt172's record), which LOGIN's dialog types; telnet's DISCONNECT
    is DCL_INTERRUPT, LOGOUT, and the end.
  - **Tests**: termscript's `TestLoginExpand`, `TestLoginLoggedIn`,
    `TestLoginErrors` (11 refusals), `TestLoginRun` (a fake VMS: LOGIN,
    the same account again, another account with Ctrl/Y first, LOGOUT
    twice; the passwords typed and nowhere in the capture),
    `TestLoginFailures`, `TestLoginConsole`, `TestFail`; cmd/govax's
    `TestScriptLogin_runs` (a shell script playing VMS's login on a
    pseudo-terminal, the password asked once though the script and
    DISCONNECT both log in, typed unechoed), `_refusals`, and
    `_console` (`--script` at govax's console). `TestKeywords`,
    `TestLibraryFiles`, `TestLibraryProcedures`, and
    `TestScriptCheck_library` know vms.inc, FAIL, and TYPE PASSWORD.
  - Choices, not from the plan (unconfirmed where VMS would say):
    LOGIN of the account already logged in does nothing (Decision 7's
    "logs out first" is for another account), and a LOGIN of another
    account logs out first whatever LOGINS says, a script having one
    terminal; the logout before it types Ctrl/Y first; on telnet a
    LOGOUT ends the connection, so a run logs in once there; the
    library's simh CONNECT's waits (subtask 8 tries them).

- Subtask 7, REQUIRES, CLEANUP, and every end (done 2026-12-13):
  Decisions 8 and 9, in termscript's `ends.go`.
  - **REQUIRES** `LOGINS n` and `TARGET VMS|GOVAX` are checked by the
    expander against the connection's LOGINS and TARGET, or, with no
    connection, the run's (one login; its target), and leave nothing in
    the list. One the run can't meet is a `RequirementError`, not a
    syntax error (the script is right, the run isn't), which cmd/govax
    shows as `%GOVAX-F-SCRIPTREQ, script NAME's requirement at line N
    can't be met` with the reason ("the script requires 2 logins at
    once, and the connection simh allows 1"), before any password is
    asked for. A run that doesn't know its target (`--check` with no
    connection or `--target`) doesn't check REQUIRES TARGET. It stands
    in the main script (an IF's part included), not in a procedure or a
    connection's block; REQUIRES EXCHANGE is refused as Phase 178's.
  - **CLEANUP** is a block like RECOVER: at most one, outside every
    other (anywhere among the main script's lines), bracketed in the
    list, passed over where it stands. `Session.end` runs it once the
    statements end, however they ended (the last, a failure that stops
    the script, WATCH … STOP, EXIT, the operator's stop), in RECOVER's
    mode (a failure ends it, noted "the CLEANUP failed"), the script's
    watches dropped first; then DISCONNECT. It doesn't run when CONNECT
    failed (the statements never started) or the session has ended.
  - **Stops**: `Options.Context` ends the statements; CLEANUP and
    DISCONNECT then run under `Options.Abort`. In cmd/govax the first
    Ctrl/C at the operator's keyboard, or the first SIGINT, SIGTERM, or
    SIGHUP of `govax script`, cancels the first (`scriptRun.stop`); a
    second cancels both, and the run hangs up. A second signal within a
    second of the first is taken as the same one forwarded twice, as
    govax's shutdown signals are (`sameSignal`). Before, a stop skipped
    DISCONNECT; now only the second does. At `--script` the shutdown
    signals still end govax as before (there's nothing for CLEANUP to
    type at once govax has gone); Ctrl/C there has the two stages.
  - **The operator's terminal** is reset at the end of a run it watched
    (`<ESC>>`, `<ESC>[?1l`, `<ESC>[r`, `<ESC>[m`), before SCRIPTEND.
  - **Tests**: termscript's `TestRequires` (16 cases), `TestCleanupLoad`,
    `TestCleanupEnds` (the end, a failure, WATCH STOP, EXIT, a failure in
    CLEANUP, none), `TestCleanupStops` (one stop, both, a failed
    CONNECT, a hang-up); cmd/govax's `TestScriptRequires`,
    `TestScriptRun_stops`, `TestScriptRun_endResets`. `TestExpandErrors`
    knows END CLEANUP.

- Subtask 8, the worked example, its first part (2026-12-13; the runs
  on the simh VAX wait for the author):
  - **The scripts open with LOGIN**: testdata/edt172's scripts in Phase
    176's style (`milestone.script`, `probe.script`, `formfeed.script`)
    and script176's `probe.script` (chapter 14.4's, its quotation and
    notes updated). Each keeps its line count, so no label moves: `SET
    KEYDELAY 50` under IF TARGET VMS, then `LOGIN SYSTEM`, then the
    WATCH under IF TARGET VMS; their headers and READMEs say to run them
    by a connection (`--connection simh`, or `manual`). The Phase 172
    scripts the records were made by (`edt172.script`, ...) stay as
    they ran. `TestEDT172NewStyle` loads the new ones at GOVAX as at
    govax's console, and passes over a LOGIN's statements (the old
    scripts left the login to an INTERACT); the milestone, the probes,
    and the tutorial run with LOGIN at govax unchanged otherwise.
  - **The library's simh connection**: its CONNECT and DISCONNECT set a
    50 ms key delay (simh's console drops faster keys, conn177 typed
    with it; the delay holds for the script too), and a comment says
    why CONNECT doesn't wait for `Username:`: the startup's audit
    messages hold `Username:                 SYSTEM` (every record's
    line 117 or 118), which the old CONNECT's wait would have met.
  - **The author's connection**, drafted from the records for their
    simh (`vax8600` with `vax.conf`, which boots by itself): CONNECT
    is the key delay and the waits for the startup job's accounting,
    DISCONNECT the library's. `--check` takes it with milestone.script
    and script176's probe.

- Subtask 9, the documentation (done 2026-12-13):
  - **USERS-GUIDE.md's chapter 14**: 14.5 gains the SCRIPTREQ and
    SCRIPTPWD messages and the two-stage Ctrl/C with the terminal
    reset; 14.6 the load and run lists, TYPE PASSWORD and FAIL, a table
    "Logging in and out, and what a script requires", and CLEANUP beside
    SETUP and RECOVER; 14.7 vms.inc's LOGIN_DIALOG and LOGOUT_DIALOG;
    14.10 two bullets (begin with LOGIN, clean up in CLEANUP); 14.11,
    now "Scripting a host program, and connections", has the connection
    file's lines, the built-in connections, passwords, logging in and
    out, and every end.
  - **HELP CONFIGURATION KEYS** had `vax.script.connection` from
    subtask 5; no other help text describes scripts.
  - **termscript's doc.go** gains "Logging in and out, and the ends of
    a run" (login.go, ends.go, vms.inc, Options.Passwords and Abort,
    LoadOptions.Console); **CLAUDE.md's map** names login.go, ends.go,
    vms.inc, SCRIPTREQ, and SCRIPTPWD; PLAN.md's row records the
    subtasks done.

- Subtask 8, the worked example, its runs (done 2026-12-13; run by the
  author on their simh VAX, with the draft connection unchanged in
  `~/.govax/default_root/connections/simh.connection`):
  - **`milestone.script` end to end** by `--connection simh`: SYSTEM's
    password asked, the boot to the startup's accounting lines, `LOGIN
    SYSTEM` (the dialog's Return, `Username:`, `Password:`, the login's
    terminal queries, the `<NUL>` of DCL's first prompt), the four
    cases passed, then DISCONNECT: its LOGIN noted "logged in as SYSTEM
    already", Ctrl/Y, SYSMAN's SHUTDOWN NODE, `SHUTDOWN COMPLETE`,
    `sim>` with no Ctrl/E needed, `EXIT` and simh's `Goodbye`, the
    session's end. 0 failures. Kept as
    `testdata/edt172/vax/milestone.capture`, read by no test.
  - **Its cases against the Phase 172 record** (`edt172.capture`,
    made by the old script with an INTERACT login): the same output
    but for three things, none govax's: `[EDT172]` existing from an
    earlier run (CREATE's EXISTS, no DELETE SEARCHFAIL); where the
    capture's line breaks fall (timing); and S02's TYPE of SORT.FOR,
    whose form feed the terminal driver fills to the page's end with
    line feeds, 23 in the first run and 2 in this one, the cursor on
    the page's line 1 then and line 22 now (the line feeds since the
    session's start, 505 and 502, modulo 24).
  - **script176's `probe.script` through `manual`**: the author reached
    `Username:` at the INTERACT, the script logged in, SETUP, P01, P02,
    and P04 passed and P03 recovered (its wait fails by design: 1
    failure, as 14.4 shows), and at DISCONNECT's INTERACT the author
    shut VMS down by hand to `sim>`; the run then ended. Kept as
    `testdata/script176/vax/probe.capture`, read by no test.
  - Neither capture holds a password: each notes `TYPE PASSWORD
    SYSTEM`, and VMS doesn't echo at `Password:`.

- Subtask 10, the author's hands-on check (done 2026-12-13): the
  author ran `handson.script` (Claude's, checked with `--check`) at
  their simh VAX by their own connection, `ACCOUNT TESTER` added
  beside SYSTEM: both passwords asked at the start; H01 logged in as
  SYSTEM, H02's `LOGIN TESTER` logged out and in again as TESTER, H03
  failed by its FAIL, H04's two-minute WAIT ran out, and CLEANUP's
  `LOGIN SYSTEM` and SHOW USERS ran before DISCONNECT's shutdown and
  simh's EXIT. Again with Ctrl/C once during H04: the cases stopped,
  CLEANUP and the shutdown ran. Again with Ctrl/C twice: the run hung
  up simh and reset the terminal. Everything behaved as predicted.

- Subtask 11, the close-out (done 2026-12-13):
  - **The whole suite** (`go test ./...`) passed at the first run;
    `go vet ./...` and golangci-lint over termscript, credential,
    cmd/govax, and multitest are clean.
  - **PLAN.md**: the phase's summary ("Connections") and its row.
    **CLAUDE.md**: Phase 177 done, Phase 178 next.
  - **Ignored test data**: none of the phase's (`testdata/conn177`,
    `edt172`, `script176`, `scripts`); the captures of subtask 8's runs
    were force-added. `script165/fullscreen.out` is still a run's
    leftover.

## Where things stand

Phase 177 is done (2026-12-13), all eleven subtasks. Phase 178, running
probes (`govax probe`, file exchanges, ttprobe.py retired), outlined in
Phase 176's Part D, is next. What Phase 177 leaves:

- DEVIATIONS.md's "[Phase 177] DCL's prompt and records at a terminal"
  (from subtask 3): recall's three NULs, DBG>'s eight fill characters,
  and four unconfirmed choices.
- The author's `simh.connection` lives in their profile root only; the
  library's `simh` stays the example to copy, its TRANSPORT's paths
  placeholders.
- Neither `vax/milestone.capture` nor script176's `vax/probe.capture`
  is read by a test. A later phase could hold the milestone's cases to
  it as `TestEDT172Milestone` holds them to `edt172.capture`, once the
  form feed's fill (the line on the page) is masked or modelled.
- Candidates noted, not planned: several terminals in one script; LOGIN
  of a second account at govax's console from a script; a telnet client
  inside govax; a password store between runs (the keychain).
