# Terminal scripts

Everything about govax's terminal scripts: what they are and what
they're for, how to write and run one, the language in full, how a
script reaches a real VMS, probes that send files to VMS and bring them
back, and how govax's own development uses scripts to hold it to VMS.
This document stands alone; the user's guide (`USERS-GUIDE.md`) has only
a short chapter on scripting, its chapter 14, which points here.

## Contents

1. [What terminal scripts are for](#1-what-terminal-scripts-are-for)
2. [A first script](#2-a-first-script)
3. [A first case](#3-a-first-case)
4. [A first procedure, and the library](#4-a-first-procedure-and-the-library)
5. [A probe: a script for VMS and for govax](#5-a-probe-a-script-for-vms-and-for-govax)
6. [Running and checking scripts](#6-running-and-checking-scripts)
7. [The language](#7-the-language)
8. [The built-in library](#8-the-built-in-library)
9. [The key notation, and key names](#9-the-key-notation-and-key-names)
10. [The capture](#10-the-capture)
11. [Writing a good script](#11-writing-a-good-script)
12. [Scripting a host program, and connections](#12-scripting-a-host-program-and-connections)
13. [Probes: `govax probe`](#13-probes-govax-probe)
14. [Scripts as tests, and in govax's development](#14-scripts-as-tests-and-in-govaxs-development)

## 1. What terminal scripts are for

A *terminal script* types at a terminal as a person would, waits for
what it expects to see, and checks the screen. Everything the terminal
is sent goes into a file called a *capture*, which reads well and
compares well, so that one run can be held to another.

What you might use one for:

- **A session to show, or to repeat.** A capture is a faithful record of
  a session, keys and output, screens as pictures; a script makes the
  same session again on demand.
- **A check that something still behaves as it did.** Run the script
  after changing a command procedure, a program, or govax itself, and
  compare its capture with the last good one; `CASE` blocks say which
  parts passed.
- **A full-screen program.** A script drives EDT (or any program that
  draws on a VT100) by its keys, and checks what it draws, a picture of
  the screen at a time.
- **What does real VMS do?** Run the same script at VMS (on the simh
  VAX, or a real VAX over telnet) and at govax, and compare the two
  captures case by case. A *probe* (section 13) goes further: it sends
  files to VMS, runs its scripts there, and brings files back.

govax's own development rests on these. govax is checked against
OpenVMS V7.1 and V7.3 by probes: each asks VMS how something behaves,
its capture is kept in govax's source tree, and an *oracle* test runs
the same probe at govax and compares (section 14). The corpus of scripts
in `testdata/scripts` is a set of regression tests, and EDT's screens
were checked against VMS's by scripts. Most users of govax never write
a script; if you're working on govax, or want to know what VMS does
before you rely on it, this is the tool.

### Where a script runs

A script runs at one of two kinds of terminal:

- **govax's console**, with `govax --script FILE`. govax boots as usual,
  but the console is a virtual VT100 (80 columns by 24 rows) that the
  script types at. govax knows when the session is waiting for keys, so
  a script there can wait for exactly that.
- **a host program's pseudo-terminal**, with `govax script FILE`: VMS on
  the simh VAX emulator, say, a telnet session to a real VAX, or any
  other program. govax doesn't boot. A pseudo-terminal can't tell when
  the program is waiting for keys, so a script there waits for text, or
  for the output to stop. How the program is started and left (booting
  and shutting down simh, logging in) is a *connection*'s business
  (section 12), set up once for your machine, so scripts don't carry it.

One statement, `SYNC`, means "this step is over" at both, so one script
can be written for both.

### The command lines at a glance

| Command | What it does | Section |
| ------- | ------------ | ------- |
| `govax --script FILE` | Boots govax and runs the script at its console; `--script-output`, `--script-case`, `--script-from`, `--script-rerun` | 6 |
| `govax script FILE` | Runs the script at a host program, through a connection (`--connection NAME`) or a command (`--command CMD`); `--output`, `--case`, `--from`, `--rerun` | 6, 12 |
| `govax script --check FILE` | Loads and checks a script without running it; `--expand` shows every statement, `--procedures` and `--library` what it can call | 6 |
| `govax probe DIR ...` | Runs probes through a connection: their files sent, their scripts run, their files brought back; `--check`, `--expand`, `--keep-connected`, `--output` | 13 |

### How to read this document

Sections 2 to 5 are a tutorial, each building on the last, up to a
script that runs at both VMS and govax; their scripts are in govax's
source tree, in `testdata/script176`. Sections 6 to 11 are the
reference: running scripts, the language, the built-in library, the key
notation, the capture, and advice. Section 12 is how a script reaches a
real VMS, section 13 probes, and section 14 scripts as tests and in
govax's development.

## 2. A first script

A script is a text file with one statement on each line. This one,
`first.script`, waits for DCL's prompt, runs a command, and checks what
the command wrote:

```text
! first.script: a first script. It waits for DCL's prompt, runs a
! command, and checks what the command wrote.
SYNC "<NUL>$ " TIMEOUT 60
TYPE "WRITE SYS$OUTPUT ""HELLO FROM A SCRIPT"""
SYNC "<NUL>$ "
EXPECT "HELLO FROM A SCRIPT"
```

Comments start with `!`, as in DCL. A string is in double quotes, and a
quote inside it is doubled, as in DCL. `TYPE` types its text and a
Return. `SYNC "<NUL>$ "` waits until the command is over and DCL is back
at its prompt: at govax's console, until DCL reads the terminal again; at
a host program, until DCL's prompt appears (VMS writes it as a NUL and
`$ `; [section 8](#8-the-built-in-library) says why the NUL matters). The
first SYNC waits up to 60 seconds, for govax to boot; the others take the
default of 30. `EXPECT` checks, without waiting, that the output since
the keys were typed holds the text.

Run it. At a terminal you watch the session as it happens; with the
output sent to a file, as here, only the script's messages are written
(and the runs shown later in this document show only those):

```text
$ govax --script first.script > first.log; echo $?
0
$ cat first.log
%GOVAX-I-SCRIPTEND, script first.script ended, 0 failures
```

The capture is beside the script, as `first.out`
(`--script-output FILE` names another file). Here it is, after the boot's
lines:

```text
: <CR><NUL>$<SP>
# 3 SYNC "<NUL>$ " TIMEOUT 60
# 4 TYPE "WRITE SYS$OUTPUT ""HELLO FROM A SCRIPT"""
| WRITE SYS$OUTPUT "HELLO FROM A SCRIPT"
| <CR>HELLO FROM A SCRIPT
: <CR><NUL>$<SP>
# 5 SYNC "<NUL>$ "
# 6 EXPECT "HELLO FROM A SCRIPT"
# script first.script ended, 0 failures
```

Lines starting `#` are the script's: each statement with its line
number, where it happened in the output. The others are the output:
`|` for a line the session ended, `:` for one the capture broke (here,
because the next statement came). `<SP>` is a space at a line's end,
written so that an editor can't strip it. `<CR>` and `<NUL>` are a
carriage return and a NUL: DCL writes its prompt after both, and the
first line of a command's output after a carriage return, as VMS's DCL
does. [section 10](#10-the-capture) has the whole format.

If a check fails, govax says which line and why, and its exit status
is 1. Change the EXPECT to `"GOODBYE"` and run it again:

```text
%GOVAX-E-SCRIPTFAIL, script first.script failed at line 6
-GOVAX-I-REASON, "GOODBYE" not in the output
%GOVAX-I-SCRIPTEND, script first.script ended, 1 failure
```

## 3. A first case

A script that checks several things is easier to read, and to run
again, as *cases*. `cases.script` has two:

```text
! cases.script: the same check as two cases, one of which fails.
SYNC "<NUL>$ " TIMEOUT 60

CASE A01 "a symbol is set and shown"
    TYPE "COUNT = 3"
    SYNC "<NUL>$ "
    TYPE "SHOW SYMBOL COUNT"
    SYNC "<NUL>$ "
    EXPECT "COUNT = 3"
END CASE

CASE A02 "a symbol that was never set"
    TYPE "SHOW SYMBOL NOSUCH"
    SYNC "<NUL>$ "
    EXPECT "NOSUCH = "
END CASE
```

A case has an identifier (letters and digits, such as `A01`) and a
title, and ends with `END CASE`. Indenting its statements is the custom,
not a rule. The statement outside the cases runs first, in its place.

A02 fails, since DCL has no such symbol:

```text
$ govax --script cases.script
%GOVAX-E-SCRIPTFAIL, script cases.script failed at line 15
-GOVAX-I-REASON, "NOSUCH = " not in the output
%GOVAX-I-SCRIPTEND, script cases.script ended, 1 failure
-GOVAX-I-SCRIPTCASES, 2 cases: 1 passed, 1 failed
```

The capture marks each case's start and its end with the outcome:

```text
# 12 CASE A02 "a symbol that was never set"
# 13 TYPE "SHOW SYMBOL NOSUCH"
| SHOW SYMBOL NOSUCH
| <CR>%DCL-W-UNDSYM, undefined symbol - check validity and spelling
: <CR><NUL>$<SP>
# 14 SYNC "<NUL>$ "
# 15 EXPECT "NOSUCH = "
# FAILED at line 15: "NOSUCH = " not in the output
# 16 END CASE A02 failed
# case A02 failed with no operator at a keyboard to put things right, so the script stops
# script cases.script ended, 1 failure
# 2 cases: 1 passed, 1 failed
```

A failure ends its case. What happens next depends on whether the script
says how to put things right (a `RECOVER` block, in section 5) and on whether
someone is at the keyboard: here no one was (the output went to a file),
so the script stopped.

You can run some of the cases. `--script-case` takes identifiers and
ranges (`A01,A03-A05`), `--script-from` a first case, and `--script-rerun`
an earlier capture, whose cases that didn't pass are run again. The other
cases are noted as skipped, and the statements outside cases run every
time:

```text
$ govax --script cases.script --script-rerun cases.out --script-output rerun.out
%GOVAX-E-SCRIPTFAIL, script cases.script failed at line 15
-GOVAX-I-REASON, "NOSUCH = " not in the output
%GOVAX-I-SCRIPTEND, script cases.script ended, 1 failure
-GOVAX-I-SCRIPTCASES, 2 cases: 1 failed, 1 skipped
```

## 4. A first procedure, and the library

Each step so far is two lines, a TYPE and a SYNC. A *procedure* says that
once. `procedures.script` checks symbols with one procedure of its own and
with `DCL`, a procedure from govax's built-in library:

```text
! procedures.script: cases.script's checks with a procedure, and with
! DCL, a procedure from govax's built-in library.
INCLUDE "dcl.inc"

! SHOW_SYMBOL shows a symbol and checks the value DCL shows.
PROCEDURE SHOW_SYMBOL name value
    DCL "SHOW SYMBOL <$name>"
    EXPECT "<$name> = <$value>"
END PROCEDURE

SYNC "<NUL>$ " TIMEOUT 60

CASE A01 "a symbol is set and shown"
    DCL "COUNT = 3"
    SHOW_SYMBOL "COUNT" "3"
END CASE

CASE A02 "two symbols, set in a loop"
    FOR name IN "FIRST" "SECOND"
        DCL "<$name> = ""<$name>"""
        SHOW_SYMBOL "<$name>" """<$name>"""
    END FOR
END CASE
```

- `INCLUDE "dcl.inc"` reads a file of procedures: here the library's
  `dcl.inc`, since there is no `dcl.inc` beside the script. Its `DCL`
  procedure is the TYPE and the SYNC on DCL's prompt.
- `PROCEDURE SHOW_SYMBOL name value` declares a procedure with two
  parameters, and a statement that starts with its name calls it. In the
  body, `<$name>` stands for the argument. Inside a string the argument
  is quoted to fit, so `"""<$name>"""`, called with FIRST, is the string
  `"FIRST"`, quotes and all.
- `FOR name IN "FIRST" "SECOND"` runs its body once for each value.
- The comment just above a PROCEDURE line is its description, which
  `--check --procedures` shows (section 6).

Procedures, INCLUDE, and FOR are carried out *when the script is
loaded*, before govax boots: the script becomes a flat list of
statements, and a mistake anywhere in it, even in a procedure called
only in the last case, stops govax before it starts. `govax script
--check --expand` shows that list without running anything:

```text
$ govax script --check --expand procedures.script
11      SYNC "<NUL>$ " TIMEOUT 60
13      CASE A01 "a symbol is set and shown"
14      DCL "COUNT = 3"
14.1    TYPE "COUNT = 3"
14.2    SYNC "<NUL>$ " TIMEOUT 60
15      SHOW_SYMBOL "COUNT" "3"
15.1    DCL "SHOW SYMBOL COUNT"
15.1.1  TYPE "SHOW SYMBOL COUNT"
15.1.2  SYNC "<NUL>$ " TIMEOUT 60
15.2    EXPECT "COUNT = 3"
16      END CASE
...
%GOVAX-I-SCRIPTCHECKED, script procedures.script checked, 29 statements, 0 warnings
```

Each statement has a *label*. `15.1.2` is line 2 of the procedure called
at line 1 of the procedure called at line 15, each counted from the
PROCEDURE line. The capture and the messages name statements by their
labels.

## 5. A probe: a script for VMS and for govax

A *probe* is a script written to find out what VMS does: it runs at VMS,
and its capture is kept as the record; then it runs at govax, and the two
captures are compared. `probe.script` shows the parts such a script has:

```text
! probe.script: a probe, a script written to find out what VMS does,
! to run against VMS and against govax. Each case leaves DCL at its
! prompt; if one goes wrong, RECOVER brings DCL back for the next.
INCLUDE "dcl.inc"
INCLUDE "edt.inc"

SET TIMEOUT 20

! LOGIN SYSTEM logs in. At VMS it types the login dialog, with the
! password govax asked for when the run started, and a halted VAX
! stops the run. At govax, whose console the boot logs in as SYSTEM,
! it waits for DCL's first prompt. Either way the session is at DCL's
! prompt after it, logged in as SYSTEM.
!
LOGIN SYSTEM
IF TARGET VMS
    WATCH "sim> " STOP
END IF

SETUP
    DCL "SET TERMINAL/DEVICE_TYPE=VT100/WIDTH=80/PAGE=24"
    DCL_FILE "NOTES.TXT" "first line" "second line"
END SETUP

RECOVER
    DCL_INTERRUPT
END RECOVER

CASE P01 "TYPE of a file of two lines"
    DCL "TYPE NOTES.TXT"
    EXPECT "second line"
END CASE

CASE P02 "EDT's line mode: the file's lines numbered"
    EDT_LINE "EDIT/EDT NOTES.TXT"
    EDT_LINE "TYPE WHOLE"
    EXPECT "2       second line"
    DCL "QUIT"
END CASE

CASE P03 "a wait that fails, and the recovery"
    TYPE "WAIT 00:01:00"
    SYNC "<NUL>$ " TIMEOUT 2
END CASE

CASE P04 "the case after a recovery runs"
    DCL "SHOW SYMBOL $STATUS"
END CASE
```

- `LOGIN SYSTEM` puts the session at DCL's prompt, logged in as SYSTEM,
  wherever the script runs (section 12). At VMS it types VMS's login dialog,
  with SYSTEM's password, which govax asks you for, unechoed, before
  the run starts and never writes anywhere; at govax's console, which
  the boot logs in, it waits for DCL's first prompt.
- `IF TARGET VMS` is decided when loading: at a host program the target
  is VMS, at govax's console GOVAX. `WATCH "sim> " STOP` watches the
  output from then on for simh's own prompt, which means the VAX has
  halted, and stops the run at once rather than after every wait has
  timed out (but not in a script that loads reels, section 13).
- `SETUP` runs once, just before the first case that runs, whichever
  cases are chosen: it is where the state every case needs is made.
- `RECOVER` runs when a failure has ended a case, to bring the session
  back to where the cases expect it: here, `DCL_INTERRUPT` types Ctrl/Y
  and waits for DCL's prompt.
- `DCL_FILE`, `EDT_LINE`, and `DCL_INTERRUPT` are more of the library's
  procedures: CREATE with lines typed, an EDT line-mode command and its
  `*` prompt, and Ctrl/Y.

At govax, P03's SYNC waits 2 seconds for DCL to read and fails, since
DCL is busy with the WAIT command; the recovery interrupts it, and P04
runs:

```text
# 41 CASE P03 "a wait that fails, and the recovery"
# 42 TYPE "WAIT 00:01:00"
| WAIT 00:01:00
# 43 SYNC "<NUL>$ " TIMEOUT 2
# FAILED at line 43: the session was not waiting for input within 2 seconds
# 25 RECOVER
# 26 DCL_INTERRUPT
# 26.1 KEY CTRL/Y
: <CR>
: <ESC>7<ESC>[7m Interrupt <ESC>[m
| <ESC>8
|
: <NUL>$<SP>
# 26.2 SYNC "<NUL>$ " TIMEOUT 60
# 27 END RECOVER
# 44 END CASE P03 recovered
# 46 CASE P04 "the case after a recovery runs"
```

```text
%GOVAX-E-SCRIPTFAIL, script probe.script failed at line 43
-GOVAX-I-REASON, the session was not waiting for input within 2 seconds
%GOVAX-I-SCRIPTEND, script probe.script ended, 1 failure
-GOVAX-I-SCRIPTCASES, 4 cases: 3 passed, 1 recovered
```

A recovered case didn't pass, so `--script-rerun` runs it again. If the
recovery fails too, or the script has none, the next step is your
keyboard when someone is there (put things right, then press Ctrl/\ to
go on with the next case), and otherwise the script stops.

To run the probe at VMS on the simh VAX:

```sh
govax script --command "vax vax.ini" --output vms.out probe.script
```

A probe that needs files at VMS, and brings files back, is a directory
run by `govax probe` (section 13).

govax's source tree has a larger worked example in `testdata/edt172`:
`milestone.script` is an EDT session in keypad and line mode, some 260
statements of keys and pictures, written this way and run at both.

## 6. Running and checking scripts

`govax --script FILE` runs a script at govax's console; these options go
with it:

| Option | What it does |
| ------ | ------------ |
| `--script-output FILE` | The capture (by default, the script's name with the type `.out`) |
| `--script-case LIST` | Runs only these cases: identifiers and ranges, `A01,A03-A05` |
| `--script-from ID` | Runs the cases from this one on |
| `--script-rerun FILE` | Runs the cases an earlier capture doesn't record as passed |

`govax script FILE` is the subcommand for a host program, and for
checking a script without running it:

| Option | What it does |
| ------ | ------------ |
| `--command CMD` | The host program to run on a pseudo-terminal, by `/bin/sh -c` (section 12) |
| `--connection NAME` | The connection to reach VMS by, when there's no `--command` (section 12); with `--check`, the script is loaded with it |
| `--output FILE` | The capture |
| `--case`, `--from`, `--rerun` | As `--script-case` and the like |
| `--check` | Loads the script as a run would, and checks it, without running anything |
| `--expand` | With `--check`, shows every statement the script will run, with its label |
| `--procedures` | With `--check`, lists the procedures the script can call, with the first line of each one's comment |
| `--library` | With `--check`, lists the built-in library's files and procedures, then its connections; with a file named (`dcl.inc`, `simh.connection`), writes that file |
| `--target T` | With `--check`, what IF TARGET tests: `VMS` (the default) or `GOVAX` |

The exit status is 0 when every wait and check was met, and 1 otherwise,
so a shell script or a build can test it. When standard output isn't a
terminal, only the script's messages are written:

| Message | When |
| ------- | ---- |
| `%GOVAX-E-SCRIPTFAIL, script F failed at line N` | A wait or check wasn't met; the reason follows |
| `%GOVAX-I-SCRIPTEND, script F ended, N failures` | The end; for a script with cases, `-GOVAX-I-SCRIPTCASES` counts the outcomes |
| `%GOVAX-F-SCRIPTSYNTAX, syntax error in script F at line N` | A mistake found when loading; nothing runs |
| `%GOVAX-F-SCRIPTSEL, cases can't be chosen from script F` | `--case` names a case the script doesn't have, or `--rerun`'s capture can't be read |
| `%GOVAX-F-SCRIPTREQ, script F's requirement at line N can't be met` | A `REQUIRES` the connection doesn't meet (section 7); nothing runs |
| `%GOVAX-F-SCRIPTPWD, script F can't be run without its passwords` | The run logs in, and no one is at a terminal to give the passwords, or none was given (section 12); nothing runs |
| `%GOVAX-W-SCRIPTWARN, possible error in script F at line N` | `--check` found something that may go wrong |
| `%GOVAX-I-SCRIPTCHECKED, script F checked, N statements, W warnings` | `--check`'s summary |

`--check` loads the whole script, includes and procedures and all, as a
run would, and stops at the first syntax error with status 1. Then it
warns, with status 0, about what is likely to go wrong when it runs:

- a wait for text that the keys typed before it hold, since their echo
  can meet the wait before the output does;
- a line `TYPE` types that is wider than the screen less two columns
  (it would wrap);
- a procedure the script defines and never calls.

For `warn.script`, whose third line waits for text its second types:

```text
SYNC "<NUL>$ "
TYPE "WRITE SYS$OUTPUT ""$ X"""
SYNC "$ "
```

```text
$ govax script --check warn.script
%GOVAX-W-SCRIPTWARN, possible error in script warn.script at line 3
-GOVAX-I-REASON, SYNC waits for "$ ", which is in the keys typed before it, so their echo can meet it
%GOVAX-I-SCRIPTCHECKED, script warn.script checked, 3 statements, 1 warning
```

When the console's session is still going at the script's end, govax
hangs up the line, which ends the session as a modem's drop would.
`--script` can't be used with `--multiuser` or with a command on govax's
command line. Press Return to answer a PAUSE. The keys you press aren't
given to the session, except during an INTERACT.

Press Ctrl/C to stop a script. The first Ctrl/C ends the script's
statements (the one running fails, "stopped by the operator"); its
`CLEANUP` and the connection's `DISCONNECT` still run, so that what the
script made is put away and VMS is left as it should be. A second Ctrl/C
stops those too, and govax hangs up. At the end of a run you watched,
govax puts your terminal back as a program may have left it: the keypad
numeric, the cursor keys normal, the whole screen scrolling, and no
character attributes.

## 7. The language

### Lines, strings, and names

A statement is one line. Comments start with `!`; blank lines and
indentation do nothing. Keywords and key names can be typed in either
case, but aren't abbreviated. A string is in double quotes with a quote
inside it doubled; its text is in the key notation (section 9), so `<CR>` in
a string is a carriage return. A number of seconds can have a fraction
(`TIMEOUT 0.5`). A name (of a procedure, a parameter, or a variable) is
letters, digits, `_`, and `$`, and can't be a statement's keyword.

### When loading, and when running

Some statements shape the script before it runs; the others act while it
runs:

- **When loading**: `INCLUDE`, `PROCEDURE` and its calls, `FOR`, `REPEAT`,
  `IF`, `REQUIRES`, and the values of parameters and FOR variables, and
  `LOGIN` and `LOGOUT`, which become calls of their dialogs. They are
  carried out before govax boots, into the flat list `--check --expand`
  shows.
- **When running**: everything else, including cases and their outcomes,
  `RECOVER`, `CLEANUP`, `WAIT … ELSE`, `WAIT FIRST`, `WATCH`, `SYNC`,
  the values WAIT MATCH keeps, and which parts of a LOGIN or LOGOUT run.

### Typing

| Statement | What it does |
| --------- | ------------ |
| `TYPE "text"` | Types the text and a carriage return, as a line is typed at a prompt |
| `TYPE FILE "path"` | Types each line of a host file as TYPE types a line. The path is from the script's directory; the file is read when loading, and a line wider than the screen less two columns is an error. At govax's console each line is typed when the session reads |
| `SEND "keys"` | Types the keys as they are, with no carriage return: `SEND "Y<CR>"`, `SEND "<^Z>"` |
| `KEY name[*n] ...` | Types named keys, as a VT100 sends them in the modes the program has set: `KEY PF1 KP7`, `KEY DOWN*5`, `KEY CTRL/Z` (section 9) |
| `TYPE PASSWORD account` | Types the account's password and a carriage return. Only a login dialog may: it is allowed only in a connection file and in the library's `vms.inc`, and is an error anywhere else. The capture notes the statement, never the keys (section 12) |

### Waiting

| Statement | What it waits for |
| --------- | ----------------- |
| `SYNC "text" [TIMEOUT secs]` | The step's end. At govax's console, the session waiting for keys (WAIT INPUT), the text not looked for; at a host program, the text (WAIT "text") |
| `SYNC QUIET secs [TIMEOUT secs]` | The same, with WAIT QUIET at a host program |
| `WAIT "text" [TIMEOUT secs]` | The text in the output |
| `WAIT MATCH "regexp" [TIMEOUT secs] [INTO name]` | A match of a regular expression (Go's syntax). Its groups are `<$1>` to `<$9>` in later strings; with INTO, they are also `<$name>` (the first group, or the whole match when there are none) and `<$name.2>` and on, kept until the script ends. The pattern is tried as the output arrives, so one that can match the start of what is coming (`NODE=([A-Z]+)`) matches as much as has come: end it on what follows (`NODE=([A-Z]+)\r`) |
| `WAIT SCREEN "text" [ROW n] [TIMEOUT secs]` | The text on the screen, or on row n |
| `WAIT INPUT [TIMEOUT secs]` | The session waiting for keys: a read is waiting, all the output has been sent, and the system has nothing else to do. govax's console only; at a host program it fails at once |
| `WAIT QUIET secs [TIMEOUT secs]` | Nothing sent for secs seconds |
| `WAIT END [TIMEOUT secs]` | The session's end |

A wait that times out is a failure. A wait for text looks only at
output after the last wait's match and after the last keys typed (the
*mark*), so an old prompt or an earlier command's echo can't meet it. A
SYNC at govax's console moves the mark to the end of the output.

Any wait can end with `ELSE statement`: if the wait isn't met, the
statement runs (a key, a procedure call) and the wait counts as met.

```text
WAIT "$ " TIMEOUT 15 ELSE KEY CTRL/Z
```

`WAIT FIRST` waits for whichever of several texts comes first, and runs
that one's statements:

```text
WAIT FIRST TIMEOUT 60
    WHEN "<NUL>$ "
    WHEN "Output off"
        SYNC "<NUL>$ "
    WHEN TIMEOUT
        KEY CTRL/Y
END WAIT
```

A `WHEN TIMEOUT` arm runs if none comes in time; without one, that is a
failure.

### Checking

| Statement | What it checks, without waiting |
| --------- | ------------------------------- |
| `EXPECT "text"` | The output since keys were last typed holds the text |
| `EXPECT SCREEN "text" [ROW n]` | The text is on the screen, or on row n. A failure writes the screen's picture into the capture |
| `EXPECT CURSOR row col` | The cursor's position, counted from 1,1 at the top left |
| `WATCH "text" FAIL` or `STOP` | From here on, the text appearing in the output is a failure: FAIL ends the case (so RECOVER runs), STOP ends the script, handing you the keyboard first if you are there. It is checked as the output arrives, during waits and after each statement |
| `FAIL "text"` | A failure, with the text as its reason: for a `WAIT FIRST` arm that is the wrong outcome (`WHEN "User authorization failure"`) |

### Telling, and talking to you

| Statement | What it does |
| --------- | ------------ |
| `SCREEN` | Writes a picture of the screen into the capture (section 10) |
| `SAY "text"` | Shows the text to you, and notes it in the capture |
| `NOTE "text"` | Notes the text in the capture only |
| `PAUSE "text"` | Shows the text and waits for you to press Return; with no one to answer, it is only noted |
| `INTERACT "text"` | Shows the text, and hands you the keyboard: your keys go to the session, Ctrl/C included, until you press Ctrl/\, or the session ends (the VAX shut down, the program gone), when govax takes the keyboard back by itself. They aren't kept in the capture (they may be a password), but their echo is. With no one to type, it fails |
| `SLEEP secs` | Waits that many seconds |
| `CAPTURE OFF`, `CAPTURE ON` | Leaves the output between them out of the capture, noting how many bytes |
| `ATTACH REEL`, `DETACH REEL` | Load and unload one of govax's tape drives, out of band (section 13) |
| `ATTACH DISK`, `DETACH DISK` | Load and unload one of govax's disk drives, out of band (section 13) |

### Settings

| Statement | What it sets |
| --------- | ------------ |
| `SET TIMEOUT secs` | The timeout of every wait after it that doesn't give its own (at first, 30 seconds) |
| `SET KEYDELAY ms` | The time between two keys one statement types (at first 0; an escape sequence is always sent whole). simh's console drops keys typed too fast: 50 is safe there |
| `SET KEYNAMES EDT`, `SET KEYNAMES VT100` | Whether KEY also takes EDT's names for the keypad's functions (section 9) |
| `SET SIZE columns rows` | Makes the screen that size, as when a terminal window is resized |
| `SET FAILURE STOP`, `SET FAILURE CONTINUE` | Whether a failed wait or check ends the script, or, in a case, the case (at first, STOP). With CONTINUE it is noted and the script goes on, as a probe at VMS often wants (a wait that fails is the finding). Either way the exit status is 1 |
| `SET TRACE CALLS`, `SET TRACE STATEMENTS` | Whether the capture notes the statements inside a procedure's call, or only the call (at first, STATEMENTS: all of them) |
| `HANGUP` | Hangs up the line |
| `EXIT` | Ends the script (its CLEANUP still runs) |

### Logging in and out, and what a script requires

| Statement | What it does |
| --------- | ------------ |
| `LOGIN account` | Puts the session at DCL's prompt, logged in as the account: VMS's login dialog, with the account's password, when it isn't logged in; LOGOUT first when it is logged in as another account; nothing when it is logged in as this one. At govax's console, which the boot logs in, it waits for DCL's first prompt (section 12) |
| `LOGOUT` | Logs out, when the session is logged in |
| `REQUIRES LOGINS n` | The run must allow n logins at once (the connection's LOGINS; one without a connection) |
| `REQUIRES TARGET VMS` (or `GOVAX`) | The run must be at that target |

A run that can't meet a REQUIRES is refused before anything starts
(SCRIPTREQ), its reason naming the need and the connection.

### Cases, SETUP, RECOVER, and CLEANUP

```text
CASE id "title"
    statements
END CASE
```

A case's outcome is *passed*, *failed* (a wait or check failed),
*recovered* (it failed, and RECOVER brought the session back), or
*skipped* (not chosen). Statements outside cases run in every run, in
order. A failure in a case ends the case, unless `SET FAILURE CONTINUE`
is in force; a failure outside a case follows SET FAILURE.

`SETUP … END SETUP` runs once, before the first case that runs; a script
has at most one, before its first case. `RECOVER … END RECOVER` runs
after a failure has ended a case; a script has at most one. A failure in
the recovery ends it at once. After a failure that RECOVER didn't put
right, the keyboard is yours if you are there (Ctrl/\ goes on with the
next case), and otherwise the script stops.

A case may come from a procedure or a FOR (`CASE V<$n>A`), so one
procedure can make a family of cases, but a case can't hold another.

`CLEANUP … END CLEANUP` runs once when the script ends, however it ends:
its last statement, a failure that stops it, a `WATCH … STOP`, `EXIT`,
or your Ctrl/C. A script has at most one, anywhere outside the other
blocks; a failure in it ends it. It puts away what the script made, so
that the next run starts clean:

```text
CLEANUP
    DCL_INTERRUPT
    DCL "DELETE [.PROBE]*.*;*"
END CLEANUP
```

After it, the connection's DISCONNECT runs (section 12). CLEANUP doesn't run
when the connection's CONNECT failed (the script never started), or when
the session has ended.

### Procedures and INCLUDE

```text
PROCEDURE name [param ...] [rest...] [QUALIFIER=default ...]
    statements
END PROCEDURE
```

A call is the procedure's name used as a statement, with its arguments:
the positional ones first, in order, then qualifiers as `NAME value`. A
qualifier not given takes its default (`TIMEOUT=60`, `PROMPT="<CR>*"`).
A parameter written `name...` comes last and takes the rest of the
line's words, for key names: `PROCEDURE PRESS keys...` called as `PRESS
PF1 KP7`. In the body, `<$name>` is replaced by the argument: inside a
string, quoted to fit (each quote doubled); outside one, as words.
Procedures may call procedures, but a call that leads back to itself is
an error.

`INCLUDE "name.inc"` reads a file that holds only procedures and
INCLUDEs, once however often it is included. It is looked for in the
including file's directory, then in the built-in library (section 8), so a
copy of a library file beside your script is the one read. A name that
begins with `~` is in a home directory, as at a shell
(`INCLUDE "~/scripts/mine.inc"`).

### FOR, REPEAT, and IF

```text
FOR name IN value ...       REPEAT n               IF value EQ value
    statements                  statements             statements
END FOR                     END REPEAT             ELSE
                                                       statements
                                                   END IF
```

FOR runs its body once for each value, with `<$name>` the value. REPEAT
runs its body n times (1 to 1,000). IF compares two values with EQ or
NE (`IF "<$confirm>" NE ""`), or tests the target (`IF TARGET GOVAX`,
`IF TARGET VMS`). All three are carried out when loading, so their
values are literals, parameters, and FOR variables. There is no
arithmetic, no WHILE, and no IF while running beyond WAIT FIRST and ELSE;
a test that needs them is a Go test using the same engine (section 14).

### Names and values

A name comes from one of three places: a procedure's parameter or a FOR
variable (both when loading), or a WAIT MATCH's INTO (when running). A
name used and never set is an error when loading. `<$1>` to `<$9>`, the
last WAIT MATCH's groups, are always there.

## 8. The built-in library

govax ships four files of procedures for the steps nearly every script
takes. Read one with INCLUDE (but `vms.inc`, which LOGIN and LOGOUT
read themselves); see them with `govax script --check
--library`, and one in full with `govax script --check --library
dcl.inc` (to read it, or to copy it beside your script and change it).
Each procedure ends its step with SYNC, so it works at both kinds of
terminal.

```text
$ govax script --check --library
dcl.inc: steps at DCL's prompt, from govax's built-in script library.
DCL command TIMEOUT=60 PROMPT="<NUL>$ "  (line 39 of library:dcl.inc)
    DCL types a DCL command and waits for DCL's prompt after it.
DCL_FILE name lines... TIMEOUT=60 PROMPT="<NUL>$ "  (line 77 of library:dcl.inc)
    DCL_FILE makes a file from the terminal with CREATE: its lines, then Ctrl/Z.
...
```

| Procedure | File | What it does |
| --------- | ---- | ------------ |
| `DCL command [TIMEOUT t] [PROMPT p]` | dcl.inc | TYPE the command, then SYNC on DCL's prompt |
| `DCL_STATUS command [TIMEOUT t] [PROMPT p]` | dcl.inc | DCL, then `SHOW SYMBOL $STATUS` |
| `DCL_FILE name lines... [TIMEOUT t] [PROMPT p]` | dcl.inc | CREATE name, each line typed when CREATE is ready for it (`SYNC QUIET 1`, so a second a line at VMS), Ctrl/Z, then DCL's prompt. A file needs at least one line; for a long one, TYPE FILE |
| `DCL_INTERRUPT [TIMEOUT t] [PROMPT p]` | dcl.inc | Ctrl/Y, then DCL's prompt: the usual RECOVER for a script at DCL |
| `EDT_LINE command [TIMEOUT t]` | edt.inc | TYPE, then SYNC on line mode's prompt, `<CR>*`. Starts EDT too: `EDT_LINE "EDIT/EDT MEMO.TXT"` |
| `EDT_CHANGE commands [TIMEOUT t]` | edt.inc | TYPE, then SYNC on hardcopy change mode's prompt, `<CR>C*` |
| `EDT_KEYS keys... [QUIET q]` | edt.inc | KEY, then `SYNC QUIET q` (1 second unless given), then SCREEN: a step on EDT's screen, which has no prompt |
| `UTILITY command prompt [TIMEOUT t]` | utility.inc | TYPE, then SYNC on the prompt given: `UTILITY "RUN SYS$SYSTEM:SYSMAN" "SYSMAN> "` |
| `LOGIN_DIALOG account [TIMEOUT t]` | vms.inc | LOGIN's dialog: a Return, `Username: ` and the name, `Password: ` and TYPE PASSWORD, then the NUL every DCL prompt starts with (whatever the account's LOGIN.COM makes its prompt). A refused or expired password is a failure. TIMEOUT, 120 unless given, is for the login after the password |
| `LOGOUT_DIALOG [INTERRUPT YES]` | vms.inc | LOGOUT's dialog: `LOGOUT`, then its `logged out at` line. LOGIN runs it with INTERRUPT YES, Ctrl/Y first, to log out from wherever the session is |

TIMEOUT is 60 seconds unless given. A copy of `vms.inc` beside your
script isn't read in the library's place, since only the library's may
type a password; a connection that logs in another way defines both
LOGIN_DIALOG and LOGOUT_DIALOG itself (section 12). Each file's comments give
examples;
a few:

```text
DCL "ANALYZE/DISK_STRUCTURE DUA1:" TIMEOUT 300
DCL_STATUS "DELETE NOSUCH.TXT;*"
DCL_FILE "HELLO.COM" "$ WRITE SYS$OUTPUT ""HELLO""" "$ EXIT"
EDT_LINE "SUBSTITUTE/OLD/NEW/ WHOLE"
EDT_CHANGE "5(+L)"
EDT_KEYS GOLD PAGE QUIET 3          ! after SET KEYNAMES EDT
UTILITY "DISKQUOTA REBUILD" "SYSMAN> " TIMEOUT 300

RECOVER
    DCL_INTERRUPT
END RECOVER
```

Why the prompts are what they are:

- **DCL's prompt is `<NUL>$ `, not `$ `.** VMS writes DCL's prompt as a
  carriage return, a NUL, and `$ `. Output often holds `$ ` too: a
  command procedure typed or echoed with SET VERIFY, a log, a line typed
  into CREATE. None of that has the NUL before it, so it can't end the
  wait early, as `$ ` can. (In every VMS session govax's probes recorded,
  each of 4,188 prompts had the NUL, and no `$ ` without one was a
  prompt.) The NUL is DCL's own: VMS puts it before a prompt SET
  PROMPT gives too, so a script that changes the prompt gives the new
  one as PROMPT with the NUL (`PROMPT "<NUL>GO> "`); a utility's prompt
  has none. govax writes its prompts as VMS does, at its console and
  over SSH alike, so the same waits serve both.
- **EDT's is `<CR>*`, not `*`.** SHOW BUFFER marks the current buffer
  with `*`, and a line of text may hold one; the prompt's `*` comes right
  after a carriage return, while a `*` that begins a line of output comes
  after a line feed.

Leave EDT with `DCL "EXIT"` or `DCL "QUIT"`, since what comes next is
DCL's prompt.

## 9. The key notation, and key names

Strings in a script, and the output in a capture, are written in one
notation, so you can copy output from a capture into a script:

- a printable character (space to `~`) stands for itself, except `<`,
  which is written `<LT>`;
- any other byte is a name in angle brackets: `<CR>`, `<LF>`, `<ESC>`,
  `<BS>`, and the other ASCII names of the control characters, `<DEL>`,
  `<CSI>` and `<SS3>` for the 8-bit bytes 9B and 8F (hexadecimal), and
  `<xHH>` for any other byte from 80 up;
- in a script you can also write a control character as `<^Z>`
  (Ctrl/Z) and the like, any byte as `<xHH>`, and a space as `<SP>`;
- an escape sequence is `<ESC>` and the characters after it, such as
  `<ESC>[24;1H`, exactly as sent;
- `<$name>` and `<$1>` to `<$9>` are values (section 7).

`KEY` takes the names of a VT100's keys, and sends the codes the VT100
sends for them in the modes the program has set (for example, keypad 7
sends `7` in numeric keypad mode, and `<ESC>Ow` in application mode):

- `RETURN`, `LINEFEED`, `TAB`, `BACKSPACE`, `DELETE`, `ESCAPE`, `SPACE`;
- `CTRL/A` to `CTRL/Z`, and `CTRL/[`, `CTRL/\`, `CTRL/]`, `CTRL/^`,
  `CTRL/_`, `CTRL/@`, `CTRL/SPACE`, `CTRL/~`, `CTRL/?`;
- the cursor keys `UP`, `DOWN`, `RIGHT`, `LEFT`;
- the keypad: `PF1` to `PF4`, `KP0` to `KP9`, `KPMINUS`, `KPCOMMA`,
  `KPPERIOD`, `ENTER`;
- the LK201 keyboard's keys, which a VT220 sends: `FIND`, `INSERT`,
  `REMOVE`, `SELECT`, `PREV`, `NEXT`, `F6` to `F20`, `HELP`, `DO`;
- `BREAK`, which is a condition of the line, not a character. govax's
  console has none, so `KEY BREAK` fails there.

`*n` after a name repeats the key n times: `KEY DOWN*5`. After `SET
KEYNAMES EDT`, KEY also takes EDT's names for the keypad's functions:
`KEY FNDNXT` is PF3, a GOLD function is GOLD and its key (`KEY FIND` is
PF1 PF3, `KEY COMMAND` PF1 KP7), and a name the EDT manual writes with a
blank has a hyphen (`DEL-L`, `OPEN-LINE`). FIND, HELP, and SELECT are
then EDT's, not the LK201's keys.

## 10. The capture

A full-screen program sends few line ends, so the capture makes its own
line breaks and records which are real. Each line starts with a tag:

| Tag | The line is |
| --- | ----------- |
| `\|` | output that ended with a carriage return and line feed (not shown) |
| `:` | output that the capture broke, with nothing between it and the next line: before an escape sequence that moves the cursor or erases, after a lone line feed, at 120 columns, and where a script event comes |
| `#` | a script event: a statement with its label, a message, a failure, a case's start and end, the screen's picture, the script's start and end |

A space at the very end of an output line is written `<SP>`. Nothing is
lost: the capture holds every byte the terminal was sent, and govax's
`termscript` package can give the bytes back.

An event is written where it happened in the output. A TYPE is noted
before its keys, so its echo follows it; a wait is noted where it was
met, so a WAIT for text that ends mid-line breaks the line there:

```text
# 11 TYPE "WRITE SYS$OUTPUT ""HELLO, WORLD"""
| WRITE SYS$OUTPUT "HELLO, WORLD"
: HELLO
# 12 WAIT "<LF>HELLO"
| , WORLD
```

A failure is noted where it happened, as `# FAILED at line 15: …`; a
wait whose ELSE ran as `# not met at line 14: …, so its ELSE runs`; a
case's end as `# 28 END CASE C02 recovered`; and a script with cases
ends with their counts, `# 3 cases: 2 passed, 1 recovered`.

What a terminal is sent is not always what you see. Here, from
`testdata/script165/session.script`'s capture, the up arrow recalls two
commands, and each recall's echo is Ctrl/B's code `<STX>`, a carriage
return, an erase to the end of the line, the prompt, and the command:

```text
# 18 KEY UP UP
: <STX><CR>
: <ESC>[K$ WRITE SYS$OUTPUT F$LENGTH(NAME), " letters in ", NAME<STX><CR>
: <ESC>[K$ NAME = "VAX"
# 19 WAIT INPUT
```

For a full-screen program, look at the screen instead.
`testdata/script165/fullscreen.script` assembles, links, and runs KEYPAD
(`keypad.mar`, which draws a screen as a full-screen editor does and
shows each keypad key it reads), presses four keys, and checks the
screen:

```text
KEY KP7
WAIT INPUT
KEY UP
WAIT INPUT
KEY CTRL/Z
WAIT INPUT
KEY PF1
WAIT INPUT
EXPECT SCREEN "KEY P" ROW 5
EXPECT CURSOR 6 1
SCREEN
```

SCREEN writes a picture: the size, the cursor, the keypad and cursor key
modes, the scrolling region, each row in full between bars, and the
reverse-video runs:

```text
# SCREEN 80x24, cursor 6,1, keypad application, cursor keys application, scrolling region 2-23
#    1 |KEYPAD TEST                                                                     |
#    2 |KEY w                                                                           |
#    3 |KEY A                                                                           |
#    4 |KEY ^Z                                                                          |
#    5 |KEY P                                                                           |
#    6 |                                                                                |
...
#   24 |PF4 TO EXIT                                                                     |
#      reverse: row 24, columns 1-11
```

A failed `EXPECT SCREEN` or `WAIT SCREEN` writes the same picture, so you
can see what was there instead.

### Captures that repeat

At govax's console a script can make the same capture, byte for byte,
on every run, which is what lets a capture be a test's expected output
(section 14). The rule is that nothing the script notes may race the output:

- **Begin with a SYNC** (or a WAIT INPUT), so that the boot's output is
  all in before the first statement is noted.
- **End each step with a SYNC.** A note made just after a wait for text
  can fall before or after the rest of the output, depending on when it
  arrived; a SYNC waits for all of it. A wait for text is safe when the
  text is the last output before the session reads (a prompt).
- **Leave out what changes**: times and dates, process ids, govax's
  version in the boot's banner. `CAPTURE OFF` as the first statement,
  and `CAPTURE ON` after the first SYNC, leaves out the whole boot.

WATCH is checked as output arrives, so where its failure is noted
depends on timing; it is for a probe's disaster, not for a capture
compared byte for byte.

## 11. Writing a good script

These are what the runs of govax's probes against VMS taught:

- **Wait for something only the output holds.** A wait for text the
  keys' echo holds is met by the echo (`--check` warns of it). EDT's `*`
  is in SHOW BUFFER's output too, so its prompt is waited for as `<CR>*`;
  DCL's `$ ` is in many outputs, so its prompt is `<NUL>$ `. Use the
  library's procedures, which wait for the right thing, rather than raw
  waits.
- **Put the state the cases need in SETUP.** A case that only works
  after another case is two cases that can't be run apart; `--case` and
  `--rerun` can then run the wrong thing.
- **Give the script a RECOVER.** One wrong turn without it sends every
  later case's keys to the wrong program, and the rest of the run is
  failures of no meaning.
- **WATCH for disaster.** `WATCH "sim> " STOP` at the simh VAX, or a
  crash's message, ends the run when it happens, not after every wait
  has timed out. A script that loads reels can't watch for `sim> `,
  since the connection's `TAPE_LOAD` and `TAPE_UNLOAD` stop the VAX
  there on purpose; the simh connection's own `WATCH "%SIM-ERROR:"
  HALTED` still catches the simulator's errors, and leaves simh
  without typing at the halted VAX.
- **Check before a long run.** `govax script --check` costs nothing,
  and `--expand` shows exactly what will be typed.
- **A probe at VMS: SET FAILURE CONTINUE inside its cases** when a wait
  that fails is itself the finding, and a key delay (`SET KEYDELAY 50`)
  at the simh VAX, inside `IF TARGET VMS`.
- **One script for both.** Synchronize with SYNC (or the library), begin
  with `LOGIN`, and keep what only VMS needs (the key delay, a WATCH for
  `sim> `) under `IF TARGET VMS`. Then the capture from VMS can be
  compared with govax's run of the same script.
- **Clean up in CLEANUP.** What a probe makes on VMS (files, accounts,
  logical names) is put away however the run ends, Ctrl/C included.

## 12. Scripting a host program, and connections

`govax script FILE` runs the script against a program on the host (an
emulator such as simh, telnet to a VAX, ssh to a multiuser govax), on a
pseudo-terminal of 80 columns by 24 rows, with the same statements,
notation, capture, and screen. govax itself doesn't boot. A
pseudo-terminal can't tell when the program is waiting for keys, so
WAIT INPUT fails at once there, and SYNC waits for its text (or its
quiet). `govax script` isn't available on Windows.

How the run reaches VMS, and how it leaves it, is said once, in a
*connection*, so that a script says only what it does at VMS.

### Connections

A connection is a file, `NAME.connection`, in the script language. The
built-in `simh` connection, shortened:

```text
INCLUDE "dcl.inc"

CONNECTION simh
    TRANSPORT COMMAND "/path/to/vax /path/to/vax.ini <$EXCHANGE>"
    TARGET VMS
    EXCHANGE CONTAINER "DUA1:"
    LOGINS 1
    ACCOUNT SYSTEM
    FORBID KEY CTRL/E
    WATCH "%SIM-ERROR:" HALTED

    CONNECT
        SET KEYDELAY 50
        WAIT "sim> " TIMEOUT 30
        TYPE "BOOT CPU"
        WAIT "Accounting information:" TIMEOUT 600
        WAIT "Elapsed time:" TIMEOUT 30
        SYNC QUIET 2
    END CONNECT

    DISCONNECT
        SET KEYDELAY 50
        LOGIN SYSTEM
        DCL_INTERRUPT
        TYPE "MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=0"
        WAIT FIRST TIMEOUT 900
            WHEN "sim> "
            WHEN "SHUTDOWN COMPLETE"
                WAIT "sim> " TIMEOUT 20 ELSE KEY CTRL/E
        END WAIT
        SYNC QUIET 3
        TYPE "EXIT"
        WAIT END TIMEOUT 30
    END DISCONNECT

    HALTED
        SET KEYDELAY 50
        SYNC QUIET 2
        KEY RETURN
        WAIT "sim> " TIMEOUT 20 ELSE KEY CTRL/E
        SYNC QUIET 3
        TYPE "EXIT"
        WAIT END TIMEOUT 30
    END HALTED
END CONNECTION
```

| Line | What it says |
| ---- | ------------ |
| `CONNECTION name` | The connection's name, which is its file's: `simh.connection` holds `CONNECTION simh` |
| `TRANSPORT COMMAND "cmd"` | The host program, run by `/bin/sh -c` on the pseudo-terminal |
| `TRANSPORT GOVAX` | govax itself, booted in govax's process as `--script` boots it |
| `TRANSPORT BROWSER ["url"]` | govax's web terminal in a real browser: each key a key event at the page, its output what the page received, the page answering the host's requests itself. Only the test harness drives a browser (`internal/browsertest`), so `govax script` and `govax probe` refuse it; `go run ./tools/look -script FILE` runs a script so. A URL given is kept for a harness that opens a page it didn't start (`Connection.URL`); look and the browser tests open their own system's page |
| `TARGET VMS` or `GOVAX` | What IF TARGET tests: VMS for a command unless given, GOVAX for TRANSPORT GOVAX and BROWSER. ssh to a multiuser govax is TARGET GOVAX at a blind terminal |
| `LOGINS n` | How many logins it allows at once (1 unless given), for REQUIRES LOGINS |
| `ACCOUNT name` | An account a run may log in as; LOGIN of any other is an error when loading. With none, any account |
| `FORBID KEY name` | A key the script may not type, such as simh's Ctrl/E, which stops the VAX: a KEY of it, or a TYPE or SEND holding it, is an error when loading, and a key a WAIT MATCH kept is refused when typed. The connection's own blocks may type it, and so may the procedures its file defines, even when the script calls them (simh's `TAPE_LOAD`, section 13) |
| `WATCH "text" STOP`, `FAIL`, or `HALTED` | A watch the connection keeps for the whole run, from CONNECT's end to DISCONNECT's start, as if every script began with it. What came before CONNECT's end isn't watched. A script's own WATCH of the same text takes its place until the script's watches are dropped at its end; the connection's stays. Its failure names the connection's line (`simh.connection:53`). HALTED is a STOP that says the target no longer runs: simh writes `%SIM-ERROR:` only for an error, such as a device's internal error, which halts the VAX at `sim>`. Once it is seen, nothing more is typed at the target: the script stops (handing you the keyboard first, as STOP does), and its CLEANUP, a probe's steps after its scripts, the scripts and probes after it, and DISCONNECT don't run. The HALTED block runs instead. A script's own WATCH of the same text doesn't change that: seen, it still means the target has halted |
| `LOGGED IN` | The transport logs in itself (ssh), so CONNECT ends at DCL's prompt |
| `EXCHANGE CONTAINER "dev"` or `EXCHANGE TYPED` | How `govax probe` moves a probe's files: in a volume govax builds, which the connection attaches and VMS sees as the device named (`BLOCKS n` after it sizes it; an RD53's if not), or typed in and back at the terminal. `<$EXCHANGE>` is the volume's host path, in the connection's statements and, quoted for the shell, in TRANSPORT COMMAND, where it is nothing when the run has no volume. A script that needs one says `REQUIRES EXCHANGE CONTAINER` (or `TYPED`) |
| `CONNECT … END CONNECT` | From the transport's start until VMS is ready for a login (or, with LOGGED IN, at DCL's prompt). It runs before the script; if it fails, the script doesn't run |
| `DISCONNECT … END DISCONNECT` | Leaves VMS from wherever the session stands. It runs after the script, however the script ended, unless a `WATCH … HALTED` was seen |
| `HALTED … END HALTED` | Leaves the transport once a `WATCH … HALTED` was seen, in DISCONNECT's place: simh's EXIT from `sim>`, VMS's disks left as after a crash. A connection with a `WATCH … HALTED` has a HALTED block, and one with a HALTED block has such a WATCH |

Outside the block a connection file holds PROCEDUREs and INCLUDEs, which
its blocks and the script may call. Its statements are noted in the
capture with labels that name the file (`simh.connection:12`), so the
capture shows the boot and the leaving. Any failure in CONNECT,
DISCONNECT, or HALTED ends it at once.

A run's connection is `--connection NAME`; without it, the
configuration key `vax.script.connection`; without that, the built-in
`manual` connection. A name is looked for as `NAME.connection` in the
`connections` directory of your profile's root
(`~/.govax/default_root/connections` for the default profile), then
among the built-in connections; a name with a directory in it, or
ending `.connection`, is a host file. So your own `simh.connection` is
the one used, and the built-in one is the example it was copied from:

| Built-in | What it is |
| -------- | ---------- |
| `manual` | Your shell (`$SHELL`) on the pseudo-terminal. CONNECT hands you the keyboard to reach VMS (start simh, telnet, ...) until VMS asks for a user name, when you press Ctrl/\; DISCONNECT hands it to you again to leave VMS as you like |
| `simh` | VMS on simh's VAX, booted for each run and shut down at its end (above). Copy it, and change the paths and the boot to yours; a configuration file that boots by itself needs only the waits for the startup's end |
| `telnet` | A VAX by telnet: CONNECT waits for `Username:`, DISCONNECT logs out. VMS closes a telnet connection when its session logs out, so a script logs in once there |
| `ssh-govax` | A multiuser govax by ssh, which logs in itself (LOGGED IN): CONNECT types the account's password at ssh's prompt |
| `govax` | govax itself (TRANSPORT GOVAX), as `--script` runs a script |
| `web-govax` | A multiuser govax's web terminal in a browser (TRANSPORT BROWSER): LOGIN types the login dialog at the page. For `tools/look -script` and the browser tests |

`govax script --check --library` lists them, `--check --library
simh.connection` prints one, `govax script --check simh.connection`
checks a connection file, and `--check --connection simh FILE` loads a
script with one (`--expand` shows CONNECT and DISCONNECT around it).
`--command CMD` is a connection of its own, made on the spot: the
program, with no CONNECT or DISCONNECT, hung up at the script's end; it
can't be given with `--connection`.

### Passwords

A script never holds a password. When a run will type one (a LOGIN's
dialog, or a connection's TYPE PASSWORD), govax asks for it before
anything starts, once for each account, with echo off:

```text
$ govax script --connection simh probe.script
Password for SYSTEM on simh:
```

The answer is held in govax's memory only, encrypted under a key made
for the run, opened only while TYPE PASSWORD types it, and forgotten
when govax exits; no option, file, or environment variable carries one,
and the capture notes `TYPE PASSWORD SYSTEM`, never the keys (VMS doesn't
echo at `Password:`). The encryption keeps a password from lying plain
in a core dump or a swap file; it isn't a defense against someone who
can read govax's memory while it runs. With no one at a terminal to ask
(standard input isn't a terminal), a run that logs in is refused:

```text
%GOVAX-F-SCRIPTPWD, script probe.script can't be run without its passwords
-GOVAX-I-REASON, the run logs in as SYSTEM and no one is at a terminal to give its password
```

### Logging in and out

`LOGIN account` and `LOGOUT` (section 7) are calls of the dialogs in the
library's `vms.inc` (section 8): VMS's login, as govax's probes recorded it,
and LOGOUT. govax keeps track of whether the session is logged in, and
as whom, so LOGIN does only what is needed: the login when the session
isn't logged in, LOGOUT first when it is logged in as another account
(from wherever it is: Ctrl/Y, then LOGOUT), nothing when it is logged in
as that account already. `--check --expand` shows every part, and the
capture the parts that ran:

```text
# 5 LOGIN TESTER
# 5.1 LOGOUT_DIALOG INTERRUPT YES
...
# 5.2 LOGIN_DIALOG TESTER
...
# 5.2.5 TYPE PASSWORD TESTER
```

A connection that logs in itself (LOGGED IN) is logged in from its
start as its first ACCOUNT; govax's console, which the boot logs in, as
SYSTEM (or `--user`'s account). There, LOGIN of that account waits for
DCL's prompt (at govax's console, for DCL to read; at ssh, CONNECT has
waited already), LOGIN of another account is an error when loading,
and LOGOUT types LOGOUT and waits for the session to end, since logging
out ends the connection (at govax's console, govax).

A connection that logs in another way (a banner to answer, a console
that needs no Return before `Username:`) defines its own procedures
`LOGIN_DIALOG account` and `LOGOUT_DIALOG INTERRUPT=NO`, both, which
LOGIN and LOGOUT then call instead.

### Every end

However the script ends, the run ends the same way: the script's
CLEANUP (section 7), then the connection's DISCONNECT, then, if the program
is still running, a hang-up (the program gets SIGHUP, and SIGKILL five
seconds later if it hasn't ended), then your terminal reset. A hang-up
kills simh at once, its disks not closed, which is why DISCONNECT shuts
VMS down and leaves simh with EXIT whenever it can. When the
connection's `WATCH … HALTED` has seen the target halt, CLEANUP and
DISCONNECT give way to the connection's HALTED block, which leaves simh
with EXIT without typing at VMS.

Ctrl/C stops the script (section 6): the first ends its statements, and
CLEANUP and DISCONNECT run; a second stops them too, and the run hangs
up. An interrupt, a termination, or a hang-up signal to `govax script`
is a stop in the same way (a second within a second of the first is
taken as the same one delivered twice).

## 13. Probes: `govax probe`

A probe at VMS usually needs files there (a command procedure, a
program's source, data) and brings files back (an image, a listing, a
file the program wrote). `govax probe` does both around the scripts. A
*probe* is a directory: its scripts, the files they work on, and
`NAME.probe`, which says what to send, what to run, and what to bring
back. It names no host, simulator, or password; those are the
connection's (section 12).

`testdata/exit175` in govax's source tree is one. `exit175.probe`:

```text
! exit175.probe: Phase 175's exit probe (README.md), what VMS's DEC C
! run-time library does with exit's status. ...
PROBE exit175
    SCRIPT "exit175.script"
    SEND "exit175.com"
    SEND "ex175.mar"
    FETCH "EX175.EXE" AS "vax/ex175.exe" BINARY
    FETCH "EX175.MAP" AS "vax/ex175.map"
    CAPTURE "vax/exit175.capture"
    ACCOUNT SYSTEM
END PROBE
```

| Line | Meaning |
| ---- | ------- |
| `PROBE name` ... `END PROBE` | The probe; its name is its directory's |
| `SCRIPT "file"` | A script to run; any number, run in order in one session. `NAME.script` if none |
| `SEND "file" [AS "NAME"] [BINARY]` | A host file sent to VMS, into the probe's directory there, named as the host file is unless AS names it. BINARY sends its bytes as they are; otherwise it is text, a record a line |
| `FETCH "NAME" AS "file" [BINARY]` | A file brought back from the probe's directory at VMS. A wildcard (`*.LIS`) brings back every match into the host directory AS names (`"vax/"`), each named in lower case |
| `CAPTURE "file"` | The capture; `vax/NAME.capture` if none |
| `ACCOUNT name` | The account the files are put in place and taken away as; SYSTEM if none |
| `TAPE name [FROM "file"] [AS "file"]` | A reel the run makes for VMS: blank, or a copy of the tape image FROM names, so the image itself is never written; with AS, the reel is brought back there, as VMS left it ([Tapes](#tapes)) |
| `LOAD name ON "MUAn:" [LOCKED]` | The reel put in a tape drive before the scripts run (write-locked, as a reel without its write ring, with LOCKED), and taken out after them |
| `DISK name [FROM "file"] [BLOCKS n] [AS "file"]` | A disk the run makes for VMS: n blocks of zeros, or a copy of the container FROM names; with AS, it is brought back there, as VMS left it ([Disks](#disks)) |
| `PRINTER name AS "file"` | A host file that the VAX's line printer writes: empty when the run starts, and brought back to AS after it, with every byte that VMS sent the printer ([The printer](#the-printer)) |

Host paths are from the probe's directory, unless they are absolute or
begin with `~`, a home directory as at a shell (`"~/reels/blank.tap"`).
The scripts need nothing
special: they log in as usual (the probe's account is logged in
already, so a `LOGIN SYSTEM` does nothing), and their default directory
is the probe's, where the files sent are.

### The run

```sh
govax probe --connection simh testdata/exit175
```

govax loads the probe, its scripts, and the connection, asks for the
passwords the run needs (once each), and only then starts. Around the
scripts it runs steps of its own, labelled with the probe file's name
in the capture, which call procedures in the library's `probe.inc`:

1. the connection's CONNECT;
2. *mount*: `LOGIN account`, then `EXCHANGE_MOUNT`, which mounts the
   exchange volume (below) `/SYSTEM`;
3. *probe in*: `LOGIN account`, then `PROBE_DIRECTORY`, which defines
   the system logical name `PROBE_DIR` for the probe's directory on
   that volume and makes it the default;
4. the scripts, each with its CLEANUP;
5. *probe out*: `LOGIN account` (if a script logged in as another),
   then `PROBE_DONE`, which sets the default back to SYS$LOGIN and
   deassigns `PROBE_DIR`;
6. *dismount*: `EXCHANGE_DISMOUNT`;
7. the connection's DISCONNECT;
8. after the connection has ended, the files fetched copied off the
   volume.

Probe out, dismount, and DISCONNECT run however the scripts ended, so
what a failed probe made still comes back, unless the connection's
`WATCH … HALTED` has seen the target halt: then none of them runs, nor
does any script or probe after it, and the connection's HALTED block
leaves the transport in DISCONNECT's place. The files fetched are still
copied off the volume, as VMS last wrote them. `--check` loads it all
without running anything, and `--expand` with it shows every statement,
the probe's own steps among them:

```text
$ govax probe --check --expand --connection simh testdata/exit175
...
exit175.probe:4          PROBE_DIRECTORY "DUA1:[EXIT175]"
exit175.probe:4.1        TYPE "DEFINE/SYSTEM PROBE_DIR DUA1:[EXIT175]"
...
%GOVAX-I-PROBECHECKED, probe testdata/exit175/exit175.probe checked, 1 script, 539 statements, 0 warnings
```

At the end:

```text
%GOVAX-I-PROBEFETCHED, probe testdata/exit175/exit175.probe fetched 2 files
%GOVAX-I-PROBEEND, probe testdata/exit175/exit175.probe ended, 0 failures
-GOVAX-I-SCRIPTCASES, 36 cases: 36 passed
```

A capture is written over by the probe's next run; to keep it, give
the next run another with `--output FILE`.

### The exchange

How the files travel is the connection's `EXCHANGE` line (section 12):

- **`EXCHANGE CONTAINER "DUA1:"`**: govax builds a volume, labelled
  `PROBES`, with the files sent in `[NAME]`, in the `exchange`
  directory of your profile's root (`exchange/NAME.dsk`). The
  connection attaches it, its host path being `<$EXCHANGE>`: the
  built-in `simh` connection gives it to simh, whose configuration
  file attaches it before the boot (`attach rq1 %1`), `manual`
  names it in its prompt for you to attach, and the built-in `govax`
  connection's boot puts it in the drive as `--attach` does. At
  govax, the probes of a run share one volume (`exchange/probes.dsk`),
  as with `--keep-connected`, since the boot attaches only one. VMS
  sees it as the device named, and `EXCHANGE_MOUNT` mounts it by its
  label, `MOUNT/SYSTEM/NOASSIST DUA1: PROBES`, at either. Once the run has ended (simh stopped, so the volume is closed),
  govax copies the fetched files off it and deletes it; if a file can't
  be fetched, the volume is kept, and a message names it. Only a
  container carries BINARY files.
- **`EXCHANGE TYPED`**: the files are typed into CREATE at the terminal,
  in a directory `[.NAME]` under SYS$LOGIN, and the files fetched are
  typed back by TYPE, between marker lines; any terminal will do, a
  telnet session say, but text files only. A wide line is typed with
  the terminal set wide enough, and the terminal's settings are put
  back afterwards.

A connection without an EXCHANGE line can't run a probe that sends or
fetches files:

```text
%GOVAX-F-PROBESYNTAX, syntax error in probe testdata/exit175/exit175.probe at line 8
-GOVAX-I-REASON, the probe sends or fetches files, and the connection simh has no exchange (an EXCHANGE line) to move them
```

A connection of your own written before you ran probes needs one: for
simh, the `EXCHANGE` line, and `<$EXCHANGE>` given to simh in TRANSPORT
COMMAND for its configuration file's `%1`. Start simh itself there, not
by a shell script that runs it.

### Tapes

A probe of VMS's tapes needs reels: tape images, host files in simh's
`.tap` format, which a VAX reads and writes as tapes (USERS-GUIDE.md's
`govax tape` lists, checks, and makes them). A probe's TAPE lines name
the reels its run makes, each in the root's `exchange` directory,
`exchange/PROBE-NAME.tap`: an empty file (a blank tape), or a copy of a
fixture, a `.tap` beside the probe, which is never written itself.
After the run, when the VAX has let go of the files, each reel with an
AS is copied there, every byte as VMS left it, and every reel is
deleted. A reel that can't be copied is kept, with a message.

```text
PROBE tp197
    TAPE blank AS "vax/blank.tap"
    TAPE ansi FROM "fixtures/ansi.tap" AS "vax/ansi.tap"
    LOAD blank ON "MUA0:"
    LOAD ansi ON "MUA1:" LOCKED
END PROBE
```

A script names a reel's host path as `<$TAPE_name>` (`<$TAPE_ANSI>`).
Loading one is the connection's business, since only it knows how its
VAX's drives are reached: a connection that loads reels defines two
procedures, called at DCL's prompt and ending there:

| Procedure | What it does |
| --------- | ------------ |
| `TAPE_LOAD unit file [LOCKED YES] [CAPACITY m] [SCAN YES]` | Puts the reel `file` in drive `unit` (0 for MUA0:), write-locked with LOCKED YES. With CAPACITY, the drive reports the end of the tape after m million bytes. With SCAN YES, simh attaches the reel with `-V -L`, and its attach scan lists the records and tape marks of the reel and reports anything malformed. The other connections accept SCAN and ignore it |
| `TAPE_UNLOAD unit` | Takes the reel out of drive `unit`, closing its host file. VMS should have dismounted the tape first |

A LOAD line is a `TAPE_LOAD` in the probe's own steps, after probe in's
LOGIN, and a `TAPE_UNLOAD` at the end of probe out; a script changes
reels in mid-run by calling them itself:

```text
TAPE_UNLOAD 0
TAPE_LOAD 0 "<$TAPE_SECOND>"
```

A probe with a LOAD needs a connection that defines both. The built-in
ones that do:

- `simh`: Ctrl/E stops the VAX at `sim>`, `ATTACH TQn file` (`ATTACH
  -R` write-locked) or `DETACH TQn`, then `CONTINUE`. simh's TQ0 to TQ3
  are VMS's MUA0: to MUA3:. VMS doesn't notice the stop, and its prompt
  isn't written again. The connection forbids the script Ctrl/E, but
  its own procedures may type it. simh reads the file's name to the end
  of the line, so the root's path is best without spaces. CAPACITY is
  `SET TQn CAPACITY=m`, typed before the ATTACH. simh keeps that
  capacity for the drive until it is set again or simh is restarted, so
  a probe gives CAPACITY only on a drive that it uses for nothing else.
- `govax`: `ATTACH REEL` and `DETACH REEL` (below), which govax carries
  out itself, out of band, as the command line's `--attach` does.
  Nothing is typed, nothing is checked but the drive and the file, and
  no operator is told.
- `manual`: each asks you to load or unload the reel, and to set the
  drive's capacity when CAPACITY is given, and waits for Ctrl/\.

A program may be waiting for the reel when the script loads it, as
`MOUNT/FOREIGN` of an empty drive waits for one and reads nothing in
the meantime. simh's procedures and govax's load the drive without the
session's terminal, so they can be called then. What simh writes at
`sim>` is in the capture, so a probe's oracle drops it (multitest's
`TestDRV198Oracle` shows how).

govax's connection loads its drives with two statements of its own,
which only a terminal that can load a drive itself accepts (govax's, a
`TRANSPORT GOVAX` connection's). Anywhere else they fail:

| Statement | What it does |
| --------- | ------------ |
| `ATTACH REEL "device" "file" WRITE` | Puts the reel `file` in the tape drive `device` (`"MUA2:"`). `NOWRITE` in place of `WRITE` puts it in write-locked, a reel without its write ring. `CAPACITY m` after either gives the reel an end of tape after m million bytes of its file, 0 for none |
| `DETACH REEL "device"` | Takes the reel out of the drive, closing its host file. A mounted tape must be dismounted first |

### Disks

A probe that needs a scratch disk on the VAX, say to restore an image
backup into, names it in a DISK line. The run makes it beside the
reels, `exchange/PROBE-NAME.dsk`: BLOCKS n blocks of zeros, a blank
disk, or a copy of a fixture, which is never written itself. After the
run, a disk with an AS is copied there as VMS left it, and every disk
is deleted.

```text
PROBE inc202
    DISK source BLOCKS 2400 AS "vax/source.dsk"
    DISK target BLOCKS 2400 AS "vax/target.dsk"
END PROBE
```

A script names a disk's host path as `<$DISK_name>`, and loads it with
two procedures of the connection's, called at DCL's prompt:

| Procedure | What it does |
| --------- | ------------ |
| `DISK_LOAD unit file type` | Puts the disk `file` in drive `unit` (2 for DUA2:). `type` is simh's name for the drive's type, which gives VMS the disk's size: RX33 for 2400 blocks, RX50 for 800, RD51 for 21600 |
| `DISK_UNLOAD unit` | Takes the disk out of drive `unit`, closing its host file. VMS should have dismounted it first |

The built-in connections:

- `simh`: Ctrl/E stops the VAX at `sim>`, then `SET RQn type` and
  `ATTACH RQn file`, or `DETACH RQn`, then `CONTINUE`. simh's RQ2 and
  RQ3 are VMS's DUA2: and DUA3: (RQ0 is the system disk and RQ1 the
  exchange).
- `govax`: `ATTACH DISK "DUAn:" "file" WRITE` and `DETACH DISK
  "DUAn:"`, carried out by govax itself, out of band, as ATTACH REEL
  is (`NOWRITE` puts the disk in write-locked). The disk's size is the
  file's; the type is ignored.
- `manual`: each asks you to load or unload the disk, and waits for
  Ctrl/\.

### The printer

What VMS sends a line printer reaches no terminal, so a capture can't
hold it. A probe that needs a printer's pages, say a print symbiont's
flag and trailer pages, names a host file for them in a PRINTER line.
The run makes the file beside the reels, `exchange/PROBE-NAME.lpt`,
empty. After the run, it is copied to AS and deleted.

```text
PROBE prt211
    PRINTER pages AS "vax/prt211.lpt"
END PROBE
```

A script names the file's host path as `<$PRINTER_name>`, and gives it
to the printer with two procedures of the connection's, called at DCL's
prompt:

| Procedure | What it does |
| --------- | ------------ |
| `PRINTER_LOAD file` | Gives the line printer LPA0: the host file `file`. Everything that VMS sends the printer is added to it |
| `PRINTER_UNLOAD` | Takes the file back, closing it. The queues on the printer should be idle first |

The built-in connections:

- `simh`: Ctrl/E stops the VAX at `sim>`, then `ATTACH LPT file`, or
  `DETACH LPT`, then `CONTINUE`. simh's LPT is VMS's LPA0:. The printer
  must be enabled in simh's configuration file, so that VMS finds it
  when it boots.
- `govax`: both do nothing but note it. govax's printers print through
  a host command, so the file stays empty.
- `manual`: each asks you to attach or close the file, and waits for
  Ctrl/\.

The file holds the pages of every job, one after another. A probe
divides them by printing a marker job before each case, one line that
names the case, with no flag page, trailer page, or form feed.

### Options, and several probes

| Option | What it does |
| ------ | ------------ |
| `--connection NAME` | The connection, as `govax script`'s (section 12): with none, the one the configuration key `vax.script.connection` names, or `manual` |
| `--output FILE` | The capture, in place of the probe's CAPTURE, for a run of one probe; a path from the current directory |
| `--case LIST`, `--from ID` | Run only these cases of the probe's scripts; the probe's own steps always run |
| `--check`, `--expand` | Load and check without running, and show every statement |
| `--keep-connected` | Run every probe named in one session: one CONNECT, one exchange volume holding every probe's directory (`exchange/probes.dsk`), one DISCONNECT |

`govax probe DIR1 DIR2 ...` runs several probes, each in a session of
its own unless `--keep-connected`, every password asked first. A
`--connection govax` (TRANSPORT GOVAX) runs them at govax, booted once.
A probe that fails doesn't stop the run; at its end:

```text
%GOVAX-I-PROBESRUN, 2 probes run: 1 passed, 1 failed
```

| Message | When |
| ------- | ---- |
| `%GOVAX-F-PROBESYNTAX, syntax error in probe F at line N` | A mistake in the probe file, or something its connection can't do; nothing runs |
| `%GOVAX-I-PROBECHECKED, probe F checked, ...` | `--check`'s summary |
| `%GOVAX-I-PROBEFETCHED, probe F fetched N files` | The files brought back |
| `%GOVAX-E-PROBEFETCH, probe F's files can't all be fetched; the exchange volume V is kept` | A fetch failed (its reason follows); the probe counts as failed |
| `%GOVAX-E-PROBEREEL, probe F's reels and disks can't all be brought back; each is kept in D` | A reel or disk couldn't be copied to its AS path (the reason follows); the probe counts as failed |
| `%GOVAX-I-PROBEEND, probe F ended, N failures` | A probe's end, its cases counted after it |
| `%GOVAX-F-PROBESEL, cases can't be chosen from probe F` | `--case` or `--from` names no case of its scripts |
| `%GOVAX-I-PROBESRUN, N probes run: P passed, F failed` | The end of a run of several |
| `%GOVAX-F-PROBEPWD, probe F can't be run without its passwords` | As SCRIPTPWD (section 12); nothing runs |

Records of probes typed by govax's earlier driver, and how a probe's
oracle test holds govax to its capture, are in section 14.

## 14. Scripts as tests, and in govax's development

### The corpus

In govax's source tree, `testdata/scripts` holds scripts with the
captures they should make (`NAME.script` and `NAME.capture`); the
`internal/multitest` package's `TestScriptCorpus` runs each at a fresh
govax and compares the capture byte for byte. Adding a test is adding
the two files. Its README says how each capture was checked (by hand,
never copied from a run unchecked) and how to write a script whose
capture repeats (section 10).

### Go tests

A Go test can run a script at a govax it starts, or call the engine's
steps itself, through `internal/multitest`'s `RunScript`,
`RunScriptFile`, and `Drive`; it is the way to a test that needs what
the language leaves out. `RunProbe` runs a probe at govax as `govax
probe` runs it through the built-in `govax` connection: its exchange
volume built in a temporary directory, its files fetched into a
directory the test names, so that a test never writes into `testdata`.

### Oracles: a probe held to VMS

A probe's directory in `testdata/` keeps what VMS answered under
`vax/`: the capture, and the files the probe brought back. Its oracle,
a Go test, runs the same probe at govax and compares, case by case.
`termscript.ReadRecord` reads a capture as its cases and, in each, what
came back after each command typed, so the comparison is a few lines:
each case's commands the same, and each command's output the same, its
echo and DCL's prompts left out. `TestExit175Oracle`
(`internal/multitest`, for `testdata/exit175`) is the model: it runs
the probe twice, once as it stands and once with VMS's own image of its
program sent in its place.

An oracle that compares each case's whole output takes it from the
record's `Settled`. A capture splits the output where a case begins,
and a case that leaves keys typed ahead (a Return after the key that
ended a read, say) ends with output still to come: the keys' echo, what
DCL does with them, another prompt. Whether that output falls at the
end of the case or at the start of the next depends on how fast the
system and the line are, so two records of the same bytes can differ
case by case. `Settled` counts it with the case that owes it, wherever
it fell: what the capture has straight after a case's END CASE, and
what the next case has before the echo of its first line typed, when
the capture notes nothing else between. Output that follows a statement
outside any case (a reel loaded at a simulator's console) is that
statement's, and is in no case's output.

Older probes were typed at simh by a Python driver,
`testdata/tt143/ttprobe.py`, now retired. Their records are `.raw` logs
with `#### CASE` and `#### SEND` marker lines; `ReadRecord` reads them
as it reads a capture, so their oracles go on as before, and their
READMEs keep how they were run. `go run ./tools/ttconvert FILE` turns
one of that driver's scripts into the script language.

### A new probe, step by step

1. **A directory** in `testdata/`, named for what it asks and the phase
   that asks it (`exit175`), with a `README.md`: what the probe asks,
   how it is run, what the run changes on the VAX, what VMS answered,
   and which test replays it.
2. **Its files**: the programs it runs, in MACRO-32 (the VAX has MACRO
   and LINK but no compilers), a DCL procedure that builds them, its
   script (`SET FAILURE CONTINUE`, so that a case VMS answers
   unexpectedly is a finding, not the end; `IF TARGET` where VMS and
   govax need different steps; a `CLEANUP` for what it makes), and its
   `NAME.probe`.
3. **Check it**: `govax probe --check --expand --connection simh DIR`
   loads it all and shows every statement. A dry run at govax,
   `--connection govax`, runs it there; do that on a copy of the
   directory, since it brings files back into `vax/` as a run at VMS
   does.
4. **Run it at VMS** through your connection; the capture and the files
   fetched land in `vax/`. `--output` keeps an earlier capture.
5. **Its oracle**: a test that runs the probe by `RunProbe` and compares
   each case with VMS's record, as `TestExit175Oracle` does. Record in
   the test any difference you leave, and why.

### Where things are

| Where | What |
| ----- | ---- |
| `internal/termscript` | The engine: the key notation, the capture, the language (loading and expanding, then running), sessions, connections, LOGIN and LOGOUT, probes, records, the built-in library (`library/`) |
| `internal/vtscreen` | The VT100's screen model and key encoder |
| `internal/credential` | Passwords, held encrypted in memory for a run |
| `internal/exchange` | A probe's container exchange volume, built and emptied |
| `internal/multitest` | Scripts and probes at a govax a Go test starts |
| `cmd/govax` | `--script`, `govax script`, `govax probe` |
| `testdata/script176` | This document's tutorial scripts (`TestScriptTutorial`) |
| `testdata/scripts` | The corpus (`TestScriptCorpus`) |
| `testdata/script165` | The first examples, from the notation's own phase |
| `testdata/conn177`, `testdata/xch178` | Probes of what connections and exchanges rest on |
| `testdata/exit175` | A probe run by `govax probe`, and its oracle |
| `testdata/edt172` | EDT's milestone, a session in keypad and line mode run at both |
