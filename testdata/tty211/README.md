# The Phase 211 terminal probe

This probe is subtask 18 of `docs/planning/PHASE-211 - deviations
round.md`. It asks VMS 7.1, on the author's simh VAX, what it writes to
a terminal and reads from one in the places where `docs/DEVIATIONS.md`
says that govax chose for itself: Ctrl/O's notices, the bytes of a
prompt, a program's write after a line read, a read that `$CANCEL` ends,
a Ctrl/Y at a command's own read, a REPLY whose text has control
characters, the keys of the login dialog, and SET PASSWORD's checks,
statuses, and time limits.

| File | What it holds |
| ---- | ------------- |
| `tty211.probe` | The probe: its script, the files it sends, its capture |
| `tty211.script` | The cases, in the script language |
| `tty211.com` | The VMS side's setup, run by S00 in the probe's directory: T211 assembled and linked twice (T211D with the debugger), the system logical name `T211$DIR` for the directory, and its files opened to the world |
| `t211s.com` | A session's start for the scratch account H211: the default directory, `ST` (SHOW SYMBOL $STATUS), and the foreign commands `T2` and `T2D` |
| `t211.mar` | T211: `T2 W` reads a line and writes with and without carriage control; `T2 X` starts a read, cancels it after five seconds, and shows the statuses; `T2D L` only loops, for the debugger |
| `t211o.com` | Twelve lines a second apart, for Ctrl/O |
| `t211i.com` | INQUIRE and READ in a procedure |
| `t211r.com` | REPLY/TERMINAL with a control character in each text |
| `vax/tty211.capture` | VMS's session, the capture `govax probe` writes |

## The accounts

The simh VAX allows one login, at the console, so every case is there.
The probe makes two scratch accounts in S00 and removes them at its
end, as `testdata/opa185` made its own:

- **H211**, UIC [177,12], with every privilege, does the system
  manager's part: it runs the programs, resets T211's password before
  each SET PASSWORD case, and shows the break-in records.
- **T211**, UIC [177,11], an ordinary user, is the one whose password
  SET PASSWORD's cases try to change.

Both have the directory `SYS$SYSDEVICE:[T211]`, made for the run. Their
passwords are made up for the probe and are in the script.

**SYSTEM is logged in only in S00 and in the cleanup.** Nothing is
typed at a prompt for SYSTEM's password but the password, and no case
changes SYSTEM's account. Every other case starts at a console with no
one logged in, logs in as H211 or T211, and logs out.

## What the cases ask

| Case | Question | The entry |
| ---- | -------- | --------- |
| S00 | The starting point: the LGI parameters, the terminal, T211 built, the directory and the two accounts made | |
| O01 | Ctrl/O while a procedure writes a line a second, and Ctrl/O again four seconds later: the two notices' bytes, and where the output starts again | [Phase 143], Ctrl/O's `Output on` |
| O02 | Ctrl/O left on until the procedure ends: does DCL's prompt come, and is output on again for the next command? | [Phase 143] |
| O03 | Ctrl/O three times | [Phase 143] |
| I01 | INQUIRE's, INQUIRE/NOPUNCTUATION's, READ/PROMPT's, and READ's prompts at the terminal: the bytes before each prompt (a CR, a NUL, a line feed?) | [Phase 177], "written as RMS's prompts" |
| I02 | The same four in a procedure | [Phase 177] |
| I03 | DCL's continuation prompt, `_$ `, once and twice: has it the NUL that `$ ` has? | [Phase 177] |
| W01 | A program's `$QIO` writes with no carriage control after a line read (`IO$_READPROMPT`): does the first get the CR that the read's line owes? | [Phase 177], "the owed CR" |
| X01 | A terminal read that `$CANCEL` ends with nothing typed: the IOSB's status, count, and terminator | Subtask 14's "a terminal's canceled read" |
| X02 | The same after three characters were typed: are they in the buffer, counted, or still the terminal's to give the next read? | Subtask 14 |
| D01 | The debugger's prompt written again for a line recalled with Up and with Ctrl/B | [Phase 177], subtask 9's "unconfirmed" |
| R01 | REPLY/TERMINAL with a bell, an escape sequence, a line feed, a carriage return, a form feed, a tab, a NUL, a DEL, an 8-bit CSI, and an 8-bit letter in its text: what reaches the terminal | Survey 6, S6-1 |
| Y01 | Ctrl/Y at INQUIRE's and at READ's prompt at the terminal, with two characters typed: does DCL's prompt come, or is the question asked again? `$STATUS`, and the symbol | Found by the dry run |
| Y02 | Ctrl/Y at SET PASSWORD's `Old password:` and `New password:`, and Ctrl/C at `Verification:`: the notice, the prompt, `$STATUS` | Found by the dry run |
| U01, U02 | A username of 32 characters, and of 33: is `Truncation` written at 33? | [Phase 180], "Unconfirmed" |
| U03 to U06 | Sixteen control keys at `Username:`, each typed between `AB` and `C`, then Ctrl/R to show the line: is the key dropped, echoed, or acted on? | [Phase 180] |
| U07 | DEL at an empty line, DEL after a character, and Ctrl/Z after DEL | [Phase 180] |
| U08 | Ctrl/R and Ctrl/U at `Password:` after two characters, then the right password: does the login succeed? | [Phase 180] |
| U99 | The break-in records that U01 to U08 left, shown and deleted | |
| P01 | SET PASSWORD with one fault at a time: a wrong old password, a new one too short, a new one with characters that a password can't have. The message and `$STATUS` of each | [Phase 151], "the condition values, since no status was seen" |
| P02 | Two faults at once, four ways: which is reported? | [Phase 151], "where the characters' check and the 'not different' check come" |
| P03 | A new password that is the old one, a word (`COMPUTER`) with the right and the wrong old password, and one that holds the username | [Phase 151]; [Phase 153], the dictionary |
| P04 | A verification that differs, then matches: the change is made. A second change, then back to the password before it, which the user set, and back to the first, which AUTHORIZE set: which is in the history? | [Phase 151]; [Phase 153], the history |
| P05, P06, P07 | The time limit of the read at `Old password:`, at `New password:`, and at `Verification:`: nothing is typed for 200 seconds, and DCL's F$TIME() is shown before and after | [Phase 151], "no time limit on the reads" |
| P08 | After the time limits: does T211's first password still log in? | |

The cleanup logs in as SYSTEM, shows the break-in records, and removes
what S00 made.

**Not asked here.** The login dialog's own timeouts and break-in limits
need minutes of waiting or a locked-out console. Whatever needs two
users logged in at once stays in [Phase 151]'s list.

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the capture is back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[TTY211]`, gets T211's object
  and images. Its files are opened to world read and execute, so that
  the scratch accounts can run them.
- **Two accounts, T211 and H211**, with their identifiers, UICs
  [177,11] and [177,12], from S00 to the cleanup, which removes them
  with `MCR AUTHORIZE REMOVE`. H211 has every privilege for that time.
  If a UIC is in use on your VAX, change both lines of S00.
- **A directory, `SYS$SYSDEVICE:[T211]`**, owned by [177,11], from S00
  to the cleanup. Nothing is put in it.
- A system logical name, `T211$DIR`, until the cleanup.
- `REPLY/DISABLE` at the console in S00, so that OPCOM's messages stay
  out of the cases, and `REPLY/ENABLE` in the cleanup. The security
  alarms for the logins and the account changes go to the operator log.
- **Login failures at the console**: two with usernames that no account
  has (U01 and U02), and a third for T211 if VMS takes Ctrl/R or Ctrl/U
  as part of a password (U08). LGI_BRK_LIM is 5 on the author's VAX, so
  the console doesn't become an intruder; S00 shows the parameters.
  U99 shows the records and deletes them, and the cleanup shows that
  none is left.
- T211's password is changed and set back many times. SYSTEM's is never
  touched.
- R01 writes ten REPLY messages at the console, one with a bell and one
  with a form feed.

Nothing else on the system disk changes. The queue manager isn't
needed.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/tty211

govax asks SYSTEM's password, builds the exchange volume, boots, runs
the cases, shuts down, and brings back the session as
`vax/tty211.capture`. `govax probe --check testdata/tty211` loads it
all without running anything.

The run takes twenty to thirty minutes. Three cases wait up to 200
seconds each for a read's time limit, and every case logs in and out. A case
that ends "recovered" is an answer too. It is one of four that Phase
211 asks for at its second sitting, with `testdata/fil211`,
`testdata/dcl211b`, and `testdata/prt211`.

**If the run stops with someone logged in**, the cleanup still runs: it
brings the console back to no one logged in, logs in as SYSTEM, and
removes the accounts, the directory, and the logical name. If the
cleanup fails too, do it by hand as SYSTEM:

    $ SET DEFAULT SYS$SYSTEM
    $ MCR AUTHORIZE REMOVE T211
    $ MCR AUTHORIZE REMOVE H211
    $ SET FILE/PROTECTION=(O:RWED) SYS$SYSDEVICE:[000000]T211.DIR
    $ DELETE SYS$SYSDEVICE:[000000]T211.DIR;*
    $ DEASSIGN/SYSTEM T211$DIR
    $ REPLY/ENABLE

## govax's dry run (2026-12-28, before the VAX run)

The probe ran at govax through `TestTty211Oracle`: all thirty-one
cases passed. What govax answered, to compare with VMS:

- **S00**: govax has no SYSGEN image, so the LGI parameters aren't
  shown. AUTHORIZE adds, modifies, and removes the accounts.
- **O01 to O03**: Ctrl/O echoes ` Output off ` and ` Output on ` in
  reverse video, between a cursor save and restore, each on a row of its
  own. The lines written meanwhile are lost. With output left off, DCL's
  prompt still comes, and the next command's output is shown.
- **I01, I02**: INQUIRE's prompt comes after a carriage return, with no
  NUL. READ/PROMPT's is written as it is, with nothing before it. READ's
  own prompt is `Data:` and a tab.
- **I03**: `_$ ` comes after a carriage return, with no NUL.
- **W01**: the first write with no carriage control comes after a
  carriage return, and the second follows it on the row.
- **X01, X02**: the read ends with SS$_CANCEL (`%X0830`), a count of 0,
  and an empty buffer. The three characters typed are still the
  terminal's, and DCL's next read shows them.
- **D01**: the debugger's prompt for a recalled line is Ctrl/B's echo, a
  carriage return, an erase to the end of the line, the eight NULs, and
  `DBG> ` with the line.
- **R01**: every control character reaches the terminal as it is but
  the NUL, which is a blank.
- **Y01**: after Ctrl/Y, INQUIRE and READ ask again; Ctrl/Z ends them.
- **Y02**: Ctrl/Y and Ctrl/C end SET PASSWORD: ` Interrupt `, then DCL's
  prompt. `$STATUS` is `%X00030001`.
- **U01, U02**: `Truncation` at 33 characters and not at 32. Ctrl/Z at
  `Password:` is `User authorization failure`.
- **U03 to U06**: every one of the sixteen keys is dropped: Ctrl/R shows
  `ABC`.
- **U07**: DEL at an empty line does nothing. Ctrl/Z after DEL writes
  the closing backslash, then `*EXIT*`.
- **U08**: Ctrl/R at `Password:` writes the prompt again, Ctrl/U drops
  what was typed, and the login succeeds.
- **U99**: one record, `TERMINAL SUSPECT 2 _OPA0:`, which
  DELETE/INTRUSION_RECORD removes.
- **P01**: PWDNOTVAL (`%X00770004`), INVPWDLEN (`%X00772394`), PWDSYNTAX
  (`%X00770004`).
- **P02**: the length before the old password; the characters before
  the old password; the length before the characters; the old password
  before "not different".
- **P03**: PWDNOTDIF (`%X0077238C`); `%SYSTEM-F-PWDINDIC`
  (`%X00000E6C`) for the word, with the right old password, and
  PWDNOTVAL with the wrong one; the password that holds the username is
  accepted.
- **P04**: `%SET-I-PWDNOTVER`, the verification asked again, and the
  change made (`%X00030001`). The password that the user set before is
  refused, `%SYSTEM-F-PWDINHIS` (`%X00000E74`). The one that AUTHORIZE
  set is accepted.
- **P05 to P07**: no read has a time limit. Ctrl/Z ends each after 200
  seconds.
- **P08**: T211 logs in with its first password.

The dry run found one fault, fixed before the VAX run: a Ctrl/Y at one
of SET PASSWORD's prompts wrote ` Interrupt ` and the prompt again, and
the read went on, so nothing but Ctrl/Z ended the command. VMS's SET
PASSWORD is an image, which Ctrl/Y interrupts. govax's now ends
(`subprocessCLI.readSecret`; multitest's `TestSetPasswordControlY`).
Whether INQUIRE and READ end the same way is Y01's question.

## The run at the VAX (2026-12-29)

All thirty-one cases passed at the simh VAX, VMS 7.1. What VMS
answered, and what govax did about it:

- **O01 to O03**: the notices' bytes are govax's. One thing differed.
  After a procedure whose last WRITE went to the terminal while the
  output was off, `$STATUS` was `%X10010609`: RMS$_CONTROLO, with the
  bit that keeps its message from being shown. govax's WRITE leaves
  that now.
- **I01 to I03, W01**: as govax's. `_$ ` has no NUL.
- **X01, X02**: the read ended with SS$_ABORT (`%X002C`), not
  SS$_CANCEL. The IOSB counted the three characters that were typed,
  the buffer held them, and there was no terminator. They were not left
  for the next read. The row was ended, CR LF, before the program's
  next record. govax does all of this now.
- **D01**: for a recalled line, a carriage return, nine NULs, `DBG> `,
  and the line: one NUL more than before a prompt. As govax's.
- **R01**: an escape, a form feed, a delete, and the 8-bit CSI each
  reached the terminal as a period. A bell, a tab, a line feed, a
  return, and an 8-bit letter reached it as they were. The message with
  a null ended before the null. govax's REPLY does the same now. govax
  sends CR LF for the line feed, where VMS sent the line feed alone.
- **Y01**: a Ctrl/Y ended INQUIRE and READ: ` Interrupt `, then DCL's
  prompt. INQUIRE's symbol was left undefined. READ's symbol held the
  two characters typed, and READ's status was normal. `$STATUS` was
  unchanged by either. govax does the same now.
- **Y02**: Ctrl/Y and Ctrl/C ended SET PASSWORD, and `$STATUS` was what
  it had been before the command. govax's is too now.
- **U01, U02**: `Truncation` at 33 characters and not at 32, as govax's.
  Ctrl/Z at `Password:` with nothing typed ended the dialog with "Error
  reading command input" and "End of file detected", and was no
  failure. govax's dialog does that now. After letters, Ctrl/Z is still
  the failure that `testdata/web180`'s P0Z showed.
- **U03 to U06**: the username's read edits its line. Ctrl/D and Ctrl/F
  moved the cursor, Ctrl/H moved it to the start of the line, Ctrl/A
  turned insertion on, a line feed erased the word, Ctrl/X erased the
  line as Ctrl/U does, a tab was a character of the line, and ESC with
  the letter after it was taken as an escape sequence. Each had the echo
  of a terminal that can't erase. Ctrl/B, Ctrl/K, Ctrl/L, Ctrl/N,
  Ctrl/O, Ctrl/T, Ctrl/V, and Ctrl/W did nothing. govax's dialog edits
  the same way now (`internal/logindialog/hardcopy.go`).
- **U07**: as govax's.
- **U08**: Ctrl/R at `Password:` wrote nothing. Ctrl/U dropped what was
  typed, and the login succeeded. govax's Ctrl/R writes nothing now.
- **U99**: no intrusion record: `%SHOW-F-NOINTRUDERS`, and
  `%SECSRV-E-CIADBEMPTY` from DELETE/INTRUSION_RECORD. The two Ctrl/Zs
  at `Password:` made no failure. As govax's now.
- **P01, P02**: VMS checks the new password before the old one: its
  length, then its characters. A wrong old password is reported only
  when the new password passes. The statuses are `%X10778114`
  (INVPWDLEN) and `%X107780EC` (PWDSYNTAX), and PWDSYNTAX's text is
  "illegal password syntax" alone.
- **P03, P04**: `COMPUTER` was `%SYSTEM-F-PWDINDIC` (`%X10000E6C`), with
  the right old password and with the wrong one. Every other new
  password that the probe tried was `%SYSTEM-F-PWDWEAK`, "password is
  too easy to guess" (`%X10000E7C`), again with either old password:
  each began with the username, T211. govax refuses a password that
  begins with the username now, and makes both checks before it looks
  at the old password.
- **P05 to P07**: each prompt waited 30 seconds, and then SET PASSWORD
  ended with `%RMS-F-TMO, timeout period expired` (`%X100181B4`).
  govax's does now.
- **P08**: T211 logged in with its first password.

**What the probe did not learn.** Its new passwords all began with the
username, so VMS answered PWDWEAK where the probe asked about a wrong
old password alone (PWDNOTVAL's status), a password that is the old one
(PWDNOTDIF), and the history. Those keep the answers of
`testdata/mu151` and `testdata/pwd153`, whose passwords did not begin
with their usernames. A probe's passwords must not begin with the
username.

**The oracle found one more thing of its own.** A command with a null
in it, which a symbol brought (`"r a null >''C'<"`), had the null made
a blank by govax's DCL: DCL marks the joins of a continued command with
a null, and took the symbol's for one. DCL keeps a symbol's null now.

## The oracle

`internal/multitest`'s `TestTty211Oracle` runs the probe at a multiuser
govax whose console has VMS's login dialog, through the library's govax
connection with its `LOGGED IN` line left out, so that the probe's
LOGIN and LOGOUT go through the dialog as they do at the VAX. It runs
the probe in seven parts at once, each at a govax of its own, since the
probe's waits are host time. The part with P05 to P07 waits ten
minutes, and runs only with `GOVAX_TTY211_LIMITS` set.

It compares each case's output with VMS's, a command at a time. The
login dialog's cases, U01 to U08, type keys and no commands, so each is
compared whole: every byte that the terminal was sent. The part with
the programs runs by the host's clock, because X02 types while the
program waits five seconds on a timer. No case is listed as differing.
What the comparison leaves out is each system's own: a login's welcome
lines, the times, the node's name, the debugger's banner, and which of
the procedure's lines a Ctrl/O let through.
