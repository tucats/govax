# govax User's Manual

govax is a VAX/VMS environment that runs on your own computer. It executes
VAX machine code, provides the VMS system services and run-time library
that VAX programs call, and gives you a DCL command line with the tools
to build programs: a Fotran compiler, a MACRO-32 assembler, a linker, a 
librarian, and a debugger modeled on the VMS debugger.

This manual is for people who know VMS as users (DCL, file
specifications, logical names, `RUN`, `MACRO`, `LINK`) and want to run
existing VAX programs -- or write new ones -- without a VAX. It doesn't
assume you know VAX system internals; the last part of the manual
explains as much of them as you need to understand what govax is doing.

The examples in this manual were run on govax, and the output shown is
what govax printed (sometimes shortened, where `...` shows). Dates,
times, node names, and version numbers will differ on your system.

## Contents

1. [What govax is, and what it isn't](#1-what-govax-is-and-what-it-isnt)
2. [Getting started](#2-getting-started)
3. [The govax command line](#3-the-govax-command-line)
4. [Configuration](#4-configuration)
5. [Files, volumes, and devices](#5-files-volumes-and-devices)
6. [DCL command reference](#6-dcl-command-reference)
7. [Command procedures and the DCL language](#7-command-procedures-and-the-dcl-language)
8. [Programming in MACRO-32](#8-programming-in-macro-32)
9. [The linker](#9-the-linker)
10. [The librarian](#10-the-librarian)
11. [Running programs](#11-running-programs)
12. [The debugger](#12-the-debugger)
13. [Internals](#13-internals)
14. [Programming in FORTRAN](#14-programming-in-fortran)
15. [Appendices](#15-appendices)

---

## 1. What govax is, and what it isn't

### What it is

govax emulates a VAX processor and, around it, enough of VMS for most
VAX programs to run as they would under VMS:

- **The complete VAX instruction set.** Every VAX instruction is
  implemented, including the F, D, G, and H floating-point formats (with
  VAX rounding, not IEEE), packed decimal, the string and character
  instructions, the queue instructions, and the octaword instructions.
  Memory management, access modes, exceptions, and interrupts follow the
  VAX architecture.
- **VMS system services.** Over ninety `SYS$` services: I/O (`$QIO`,
  `$ASSIGN`), logical names, time, event flags, ASTs, condition handling,
  processes (`$CREPRC`, `$HIBER`, `$WAKE`), mailboxes, global sections,
  the lock manager (`$ENQ`, `$DEQ`), memory (`$EXPREG`, `$CRETVA`,
  `$CRMPSC`), and information (`$GETJPI`, `$GETSYI`, `$GETDVI`). Appendix
  A lists them in more detail.
- **RMS**, on Files-11 (ODS-2) disk volumes: `$OPEN`, `$CREATE`,
  `$CONNECT`, `$GET`, `$PUT`, `$UPDATE`, `$FIND`, `$DELETE`, `$PARSE`,
  `$SEARCH`, and the rest. RMS support includes FABs, RABs, NAM blocks,and XABs.
  The RMS support allows file
  sharing between processes with record locks. File formstts supported include
  sequential, relative, and indexed files, byte-for-byte compatible with how
  VMS 7.1 lays them out on a disk.
- **The run-time library.** User programs can call most `LIB$` routines (strings,
  descriptors, conversions, dates and times, memory zones, condition
  handling, file searches, the CLI routines, `LIB$SPAWN`), and the whole
  mathematics library, `MTH$` and its `OTS$` powers. These run-time library
  functions are written in Go in the `govax` emulator, but are called from
  VAX code exactly as the real LIBRTL is reached via `G^` external library
  entrypoints.
- **Processes.** Several VMS processes can run at once, scheduled by VMS's
  priority rules for subprocesses and detached processes. Synchronization
  features between processes are fully supported including mailboxes, shareed
  image sections and common event flags.
- **Optional VMS paging.** With paging turned on, govax runs VMS's
  memory management: working sets, page faults, the free and modified
  page lists, a page file, and images mapped from their files.
- **A DCL command interpreter.** Command procedures, symbols,
  expressions, lexical functions, `IF`/`THEN`/`ELSE`, `GOSUB`, `CALL`,
  `ON`, file I/O with `OPEN`/`READ`/`WRITE`, `SPAWN`, and the usual file
  commands (`DIRECTORY`, `COPY`, `TYPE`, `DELETE`, `RENAME`, ...).
- **BACKUP save sets.** `BACKUP` lists, restores, compares, and writes
  VMS save sets, on a volume or on the host. Save sets
  can be used to move whole directoires (maintaining every file attribute)
  between govax and a real VMS system, and is a common way for freeware
  VMS software to be distributed.
- **Program development tools.** `FORTRAN` compiles VAX Fortran V with
  Fortran 90 extensions into macro assembler code. `MACRO` assembles 
  MACRO-32 source into VMS object modules. `LINK` links them into VMS 
  executable and shareable images. `LIBRARY` makes and maintains object, 
  macro, and shareable image libraries. `ANALYZE/OBJECT` and `ANALYZE/IMAGE`
  describe object and image files. The debugger debugs programs at the
  source line and instruction level.

These are not loose imitations. The objects govax's `MACRO` writes, the
images its `LINK` writes, and the libraries its `LIBRARY` writes are laid
out byte for byte as VMS's tools lay them out, so they work on a real VAX,
and VAX-built objects, libraries, and images work in govax. Most of the
system's behavior (message texts, statuses, DCL's rules, the layout of
`DIRECTORY` and `SHOW` output, the debugger's output) has been checked
against VMS 7.1 and 7.3 running on a VAX emulator, and govax's test suite
replays those VMS runs to keep it that way.

Only the `FORTRAN` compiler is unique to govax, but it's output of MACRO-32
assembler files have been vetted on a real VAX and the output of the programs
match the VMS system byte-for-byte.

### What it isn't

- **It isn't a hardware emulator that boots VMS.** govax doesn't emulate
  disk controllers, terminal multiplexers, or a console boot ROM, and it
  can't boot a VMS distribution. If you want to run the real VMS
  operating system, use [SIMH](https://simh.trailing-edge.com), which
  does that very well. govax is VMS-compatible from the user and program's point
  of view: its "operating system" is a small microkernel plus Go code
  that behaves as VMS's services do.
- **It doesn't include VMS's compilers or utilities.** There is no C,
  BASIC, or Pascal compiler; MACRO-32 is the language you can build
  programs in, and so is FORTRAN, through govax's own compiler, which writes
  MACRO-32 ([14. Programming in FORTRAN](#14-programming-in-fortran)).
  Images built by those compilers on a real VAX will
  run if every run-time library routine they call is one govax provides
  (see [Running programs built on VMS](#running-programs-built-on-vms)).
- **It contains no DIGITAL, Compaq, HP, or VSI code or files.** govax was
  written clean-room, from DIGITAL's manuals and from the output real VMS
  produced. Its system macro library (`STARLET.MLB`) and its tables of
  VMS symbols are its own. If you have VMS's own library files you can
  point govax at them (see [`vax.library`](#files-and-libraries)), but
  you don't need them.
- **It is a small, single-machine system.** One person uses it at a time,
  as `SYSTEM` or as an account of its authorization file
  ([Accounts and logging in](#accounts-and-logging-in)), with batch jobs
  alongside ([6.7 Batch queues](#67-batch-queues)). There are no print
  queues, no networking (DECnet or TCP/IP), and no cluster.
- **Some things VMS does are missing or simplified.** For example,
  there is no `RUN/DETACH`, and there is no swapping. Where
  govax knowingly differs from VMS, this manual says so, and
  `docs/DEVIATIONS.md` keeps the detailed list.

### Who it's for

- You have VAX programs (FORTRAN or MACRO-32 sources, or images and 
  objects from a VAX) and want to run, study, or debug them.
- You want to learn or teach VAX assembly language and VMS programming
  with a fast edit-assemble-run cycle on a modern machine.
- You're curious how VMS works inside: govax lets you watch page faults,
  working sets, the scheduler, and system services from the debugger.

---

## 2. Getting started

### Building govax

govax is written in Go. With Go installed (1.26 or later), you can build directly
from a clone of the repository:

```sh
tools/build      # makes ./govax with version number injected into build
```

govax needs no other files: the files it reads at startup (its command
grammar, help text, startup procedure, microkernel, and libraries) are
built into the executable. The first time it runs, govax copies them onto
a VAX disk of its own, the *system volume*, where you can read and change
them ([The system volume](#the-system-volume)). govax runs on macOS,
Linux, and Windows.

### Your first session

Type `govax` with no arguments to get the console's prompt. The first
time, govax makes its system volume:

```text
$ govax
govax 1.1-1075
%MOUNT-I-CREATED, container /Users/me/.govax/govax-system.dsk created as an RD54 volume labeled GOVAXSYS
%MOUNT-I-MOUNTED, GOVAXSYS mounted on _DUA0:
%SYSTEM-S-INIT, Kernel initialized

$
```

After that, it mounts the one it made:

```text
$ govax
govax 1.1-1075
%MOUNT-I-MOUNTED, GOVAXSYS mounted on _DUA0:
%SYSTEM-S-INIT, Kernel initialized

$
```

Before the prompt appears, govax runs its startup procedure,
`SYS$MANAGER:STARTUP.COM` on the system volume (see [What happens at
startup](#what-happens-at-startup)): it configures 8 MB of VAX memory, builds
the page tables, loads and starts the microkernel, and defines the
terminal and null devices. `%SYSTEM-S-INIT` reports that initialization
is complete.

At the `$` prompt you type DCL commands, just like VMS. Some
things to try:

```text
$ SHOW SYSTEM
GOVAX 1.0-280  on node mymac  20-OCT-2026 09:56:01.44  Uptime  0 00:00:00
  Pid    Process Name    State  Pri      I/O       CPU       Page flts  Pages
00000301 SYSTEM          CUR      4        0   0 00:00:00.04         7      7
$ X = 6 * 7
$ SHOW SYMBOL X
  X = 42   Hex = 0000002A  Octal = 00000000052
$ WRITE SYS$OUTPUT "Answer: ", X, " at ", F$TIME()
Answer: 42 at 20-OCT-2026 09:56:01.44
$ HELP
```

`HELP` lists every command and topic; `HELP DIRECTORY`, `HELP LINK`,
`HELP LEXICAL`, and so on describe each one in detail. The help text and
this manual cover the same ground; the help text is the place to look up
a qualifier quickly while this manual goes into more detail with more
examples.

To leave govax, type `LOGOUT` at the `$`
prompt, or press **Ctrl/Y**. Unless the configuration key "vax.console.exit"
is explicitly set to false, you can also use`EXIT` to exit govax silently. Like VMS,
`LOGOUT` reports session logout, and `LOGOUT/FULL` adds the accounting
information:

```text
$ LOGOUT/FULL
  SYSTEM       logged out at 16-NOV-2026 17:02:56.40

  Accounting information:
  Buffered I/O count:             121         Peak working set size:     662
  Direct I/O count:                50         Peak page file size:      4493
  Page faults:                   1700         Mounted volumes:             0
  Charged CPU time:           0 00:00:00.05   Elapsed time:     0 00:00:44.20
```

The prompt has a line editor: the arrow keys move through the line and
through earlier commands, which govax keeps between sessions, its last
500, in `~/.govax/history.txt`. The debugger's `DBG>` and the
assembler's `ASM>` prompts recall their own commands, kept in
`debug_history.txt` and `asm_history.txt` in the same directory.

With the configuration key `vax.console.history` set to true, govax keeps
these histories for each account in its login directory instead:
`SYS$LOGIN:GOVAX$HISTORY_DCL.DAT`, with `GOVAX$HISTORY_DEBUG.DAT` and
`GOVAX$HISTORY_ASM.DAT` beside it. They are ordinary files, readable by
their account alone (S:RWED,O:RWED,G,W). When the login directory isn't
on a govax volume (govax started with `--system-file none`), or the
volume can't be written (another session holds the system volume), the
host files keep the history even so. SYSTEM's first session with the key
set starts its histories from the host files.

### Hello, world

Here is the classic first program, in MACRO-32. Put it in a file called
`hello.mar` in your current directory on your host computer (macOS, Linux,
or Windows):

```asm
        .TITLE  HELLO   Hello, world
        .IDENT  /V1.0/

        .PSECT  DATA, WRT, NOEXE, LONG
MSG:    .ASCID  /Hello, world!/         ; a string descriptor

        .PSECT  CODE, NOWRT, EXE, LONG
        .ENTRY  HELLO, ^M<>             ; the main routine
        PUSHAQ  MSG                     ; LIB$PUT_OUTPUT(MSG)
        CALLS   #1, G^LIB$PUT_OUTPUT
        RET                             ; R0 is its status: success

        .END    HELLO                   ; HELLO is the transfer address
```

Assemble, link, and run it, either from your host shell:

```text
$ govax macro ./hello.mar
$ govax link ./hello.obj
$ govax run ./hello.exe
Hello, world!
```

or at the `$` prompt:

```text
$ govax
$ MACRO "./hello.mar"
$ LINK "./hello"
$ RUN "./hello.exe"
Hello, world!
```

Notice the `./` in front of each name. govax emulates a VMS system,
and a bare name like `hello.mar` is treated as a Files-11 name: it
means a file in your default directory on a VAX disk. With no work
volume configured (see the next section), the default is `SYS$SYSROOT:[SYSMGR]`, 
SYSTEM's home directory on the system volume. However, in this example
`hello.mar` isn't on the VMS disk. If you typed it as `hello.mar`, you'd
get errors like:

```text
$ govax macro hello.mar
govax: SYSTEM-W-NOSUCHFILE, File hello.mar not found: ...
```

A name with a `/` in it is always a host path, so `./hello.mar` means
the file in the directory you started govax in. When referencing a file
in the host directory, MACRO's object, LINK's
image, and so on are written to that same host directory
too.

Notice also the quotes at the `$` prompt. DCL makes everything you
type uppercase unless it's in quotes, and your host's file names are
often lowercase (and on Linux, case-sensitive); the quotes also keep the
`/` from being read as a qualifier. The host subcommands quote their
file names for you. Section 5 explains how govax decides whether a name
means a host file or a file on a VAX disk.

### Working on a VAX disk

You can keep your work in host files, as above, but VAX programs that
use RMS (`$OPEN`, `$GET`, `$PUT`, ...) only read and write files on Files-11
disk volumes, and VMS-style file names, versions, and directories only
exist there. govax keeps a Files-11 volume in a single host file, called
a *container*. The easiest way to get one is to let govax make it for
you each time it starts:

```sh
govax config set vax.default.volume.file="~/vax/work.dsk"
```

The next time govax starts, it creates the container if it doesn't already
exist, mounts it as `DUA1:` beside the system volume on `DUA0:`, and
sets your default directory to `DUA1:[WORK]`:

```text
$ govax
govax 1.1-1075
%MOUNT-I-MOUNTED, GOVAXSYS mounted on _DUA0:
%MOUNT-I-CREATED, container /Users/me/vax/work.dsk created as an RD54 volume labeled WORK
%MOUNT-I-MOUNTED, WORK mounted on _DUA1:
%SYSTEM-S-INIT, Kernel initialized

$ SHOW DEFAULT
  DUA1:[WORK]
$ COPY "hello.mar"/HOST *
$ MACRO HELLO
$ LINK HELLO
$ RUN HELLO
Hello, world!
$ DIRECTORY

Directory DUA1:[WORK]

HELLO.EXE;1         HELLO.MAR;1         HELLO.OBJ;1

Total of 3 files.
```

Now names work as they do on VMS: `HELLO` means `DUA1:[WORK]HELLO.MAR`
to `MACRO` and `DUA1:[WORK]HELLO.EXE` to `RUN`, and each new file is a
new version. The `COPY ... /HOST` command moves files between your host and the
volume in either direction. The volume is an ordinary ODS-2 disk image.
This means command line tools that read and write ODS-2 images can also
access your files on a govax container. SIMH and other VAX emulators can mount
it as well.

### What happens at startup

Each time govax starts, it:

1. Mounts the system volume on `DUA0:`, creating it the first time ([The
   system volume](#the-system-volume)).
2. Mounts the containers named by `--mount` and `--mount-write` command line options.
3. Mounts the default volume, if `vax.default.volume.file` is set.
4. Runs `SYS$MANAGER:STARTUP.COM` from the system volume, govax's
   equivalent of a system startup and login procedure. It is a DCL
   command procedure that:
   - defines the system logical names (`SYS$SYSTEM`, `SYS$LIBRARY`, ...),
   - sets the size of physical memory (`INITIALIZE/VAX`),
   - builds the page tables for the P0, P1, and S0 address regions and
     the access modes' stacks (`INITIALIZE/MEMORY`),
   - assembles the microkernel, `SYS$SOURCES:KERNEL.ASM`, into memory
     (`ASM`) and runs its initialization (under control of the debugger
     since govax can't run .EXE files until it exists),
   - defines the terminal `TTA0:` and the null device `NLA0:`,
   - and last runs `SYS$MANAGER:SYSTARTUP_VMS.COM`, the place for your
     own startup commands.
5. Installs the page file, if paging is on.
6. Runs your own startup procedure, if `vax.startup.procedure` names one.
   Like STARTUP.COM, it runs as SYSTEM, with every privilege.
7. Logs process 1 in as its account: SYSTEM, or the account the command
   line option `--user`
   names, whose UIC, privileges, and quotas it uses from here on. An
   account with a password prompts the user for that password before
   creating the process. The account's home
   directory becomes `SYS$LOGIN` and the default directory, and at a
   terminal govax reports when the account last logged in.
8. In a session (not for a one-shot command), runs the login procedures:
   `SYS$SYLOGIN`, then the account's own, `SYS$LOGIN:LOGIN.COM` unless
   the account names another ([Accounts and logging
   in](#accounts-and-logging-in)).
9. Runs the command given on govax's command line and exits (the one-shot
   command form), or else
   shows the `$` prompt to start a session.

The memory sizes STARTUP.COM uses can be changed with configuration
settings (see [Memory](#memory)), so you rarely need to change
STARTUP.COM itself. Commands of your own go in SYSTARTUP_VMS.COM, or in
the procedure the configuration option `vax.startup.procedure` names.

You can run govax in a stripped-down mode for debugging startup if needed.
With no system volume (`--system-file none`), govax runs its built-in
copy of STARTUP.COM, which uses its built-in kernel and defines no system logical
names; a `startup.com` in the current directory or a `--path` directory
is run in its place then.

---

## 3. The govax command line

### Forms

```text
govax [global-options]                          interactive session
govax [global-options] vms-command [args...]        one DCL command, then exit
govax [global-options] govax-command [options] [args...]
```

With no command, govax starts an interactive session. Anything else on
the command line that isn't one of govax's subcommands is a DCL command:
govax starts, mounts its system volume, runs STARTUP.COM, runs that one
command, and exits. The subcommands below start govax the same way, so
they too find the system volume's libraries and FTNRTL.

```text
$ govax show system
GOVAX 1.1-1075  on node mymac  20-OCT-2026 10:10:37.70  Uptime  0 00:00:00
  Pid    Process Name    State  Pri      I/O       CPU       Page flts  Pages
00000301 SYSTEM          CUR      4        0   0 00:00:00.01         6      6
$ govax console 'write sys$output f$getsyi("HW_NAME")'
VAX (govax)
```

(`console` is the name of that default subcommand; you only need to type
it when the DCL command's verb is the same as a govax subcommand's.)

Remember that your host shell sees the command first: quote anything
with `$`, quotes, brackets, or other characters your shell treats
specially, as in the second example.

### Subcommands

The subcommands are shortcuts for DCL commands, with host-style options,
for use from scripts and makefiles. Each one quotes its file names for
you, so their case is kept.

| Subcommand | DCL command it runs | Purpose |
| --- | --- | --- |
| `govax console CMD...` | `CMD` | Run one DCL command (the default). |
| `govax run IMAGE [text...]` | `RUN IMAGE` | Run an image. Any words after the image's name are its command text, which it reads with `LIB$GET_FOREIGN`. |
| `govax fortran SOURCE...` | `FORTRAN SOURCE,...` | Compile FORTRAN source files into MACRO-32 source files. |
| `govax macro SOURCE...` | `MACRO SOURCE,...` | Assemble MACRO-32 source files. |
| `govax link OBJECT...` | `LINK OBJECT,...` | Link object modules into an image. |
| `govax library LIB [INPUT...]` | `LIBRARY LIB INPUT,...` | Create, change, list, or extract from a library. |
| `govax analyze FILE...` | `ANALYZE/OBJECT` or `/IMAGE` | Describe object or image files. |
| `govax config ...` | | View and change the configuration (section 4). |
| `govax help` | | Show the command-line help. |
| `govax version` | | Show govax's version. |

Each subcommand's options mirror the DCL qualifiers; `govax SUBCOMMAND
--help` is used to list them:

```text
govax run [--debug | --no-debug] IMAGE [text...]

govax fortran [--macro FILE | --no-macro] [--extend-source] [--d-lines]
              [--continuations N] [--no-i4] [--g-floating] [--align VALUE | --no-align]
              [--optimize | --no-optimize] [--list | --list-file FILE] [--show KEYS]
              [--cross-reference] [--check KEYS] [--warnings KEYS] [--standard KEYS]
              [--debug KEYS] [--object | --object-file FILE] [--no-f77]
              SOURCE...

govax macro [--object FILE | --no-object] [--list | --list-file FILE]
            [--show OPTS] [--no-show OPTS] [--cross-reference]
            [--cross-reference-kinds KINDS] [--enable FUNCS]
            [--disable FUNCS] [--debug OPTS | --no-debug]
            [--library MLB]... SOURCE...

govax link [--executable FILE | --no-executable] [--shareable]
           [--symbol-table FILE] [--debug] [--no-traceback]
           [--no-syslib] [--no-userlibrary]
           [--map | --map-file FILE] [--brief | --full]
           [--library OLB]... [--options OPT]... OBJECT...

govax library [--create] [--insert | --replace] [--delete MODS]
              [--extract MODS] [--output FILE] [--list | --list-file FILE]
              [--full] [--names] [--macro | --object | --share]
              [--no-squeeze] [--selective-search] [--log]
              LIBRARY [INPUT...]

govax analyze [--image [--header] [--fixup-section]]
              [--mhd] [--gsd] [--tir] [--tbt] [--dbg] [--lnk] [--eom]
              [--include MODS] [--output | --output-file FILE] FILE...
```

For example:

```text
$ govax macro --list --cross-reference ./prog.mar
$ govax link --map --full --options ./prog.opt ./prog.obj
$ govax run ./echo.exe Hello there, '"Mixed Case"'
Hello there, "Mixed Case"
```

### Global options

Global options go before the subcommand or command.

| Option | Meaning |
| --- | --- |
| `--mount DEV=FILE`, `-m` | Mount the container `FILE` read-only on device `DEV`, after the system volume and before anything else. A device with no unit number (`DUA`) is that controller's first unit with nothing mounted on it. May be repeated. |
| `--mount-write DEV=FILE` | Mount it for reading and writing. May be repeated. |
| `--system-file FILE` | The system volume's container, for this run, instead of `vax.default.system.file`'s (by default `~/.govax/govax-system.dsk`). `none` starts govax with no system volume, from its built-in files. |
| `--system-device DEV` | The device to mount the system volume on (by default `DUA0`). |
| `--user NAME`, `-u` | Log process 1 in as the account `NAME` instead of SYSTEM ([Accounts and logging in](#accounts-and-logging-in)). An account with a password must give it: govax asks for it at a terminal, and reads the environment variable `GOVAX_PASSWORD` otherwise. |
| `--system-initialize` | Make the system volume again from govax up-to-date internal files. |
| `--path DIR,...` | Host directories to search for files govax and its commands name (its grammars, `@` procedures, MACRO sources, ...), after the name as given and before the system volume's copies. |
| `--profile NAME` | Use the configuration profile `NAME` instead of the default one (section 4). |
| `--instruction-limit N`, `-i` | Stop a program after it has executed `N` VAX instructions. |
| `--time-limit D`, `-t` | Stop a run after the elapsed time `D` (`10s`, `2m`, ...). |
| `--stats`, `-s` | When govax exits, show statistics: instructions executed, memory accesses, paging stats, and Go host memory use. |
| `--cpu-profile FILE` | Write a Go CPU profile of govax itself (for govax's developers; see `docs/PERFORMANCE.md`). |
| `--version`, `-v` | Show the version. |
| `--help`, `-h` | Show help. |

The limits apply only to your commands, not to STARTUP.COM. They are a
safety net for a program that loops forever when govax runs unattended,
in a test script for instance.

```text
$ govax --mount-write DUA1=work.dsk macro 'DUA1:[SRC]PROG.MAR'
$ govax --mount DUA1=ex.dsk run 'DUA1:[DEMO]GREET'
What is your name? Grace
Hello, Grace!
$ govax --instruction-limit 5000000 run "./loop.exe"
```

### Exit status

| Status | Meaning |
| --- | --- |
| 0 | The command succeeded (for `RUN`, the image's exit status was a success). |
| 1 | The command failed: its message has been shown. |
| 124 | `--instruction-limit` or `--time-limit` stopped it. (124 is the status the Unix `timeout` command uses.) |

So a makefile or shell script can use govax like any other tool:

```sh
govax macro ./prog.mar && govax link ./prog.obj && govax run ./prog.exe
```

### Control keys

govax handles control keys the VMS way:

| Key | At the `$` prompt | While a program or command runs |
| --- | --- | --- |
| **Ctrl/C** | Cancels the line being typed. | Interrupts it, back to the prompt it was started from (`$` or `DBG>`). A program that enabled a Ctrl/C AST gets the AST instead. |
| **Ctrl/Y** | Ends govax. | Ends govax (a second Ctrl/Y exits at once if the first doesn't). A program with a Ctrl/Y AST gets it instead. In a command procedure, Ctrl/Y is DCL's: see [Ctrl/Y in procedures](#ctrly-in-procedures). |
| **Ctrl/Z** | Echoes `*Exit*`, as DCL does. At `DBG>` it's `EXIT`. | End of file for the program's read (RMS's `RMS$_EOF`). |

`SET NOCONTROL=Y` turns Ctrl/Y off. `HELP KEYS` has the details,
including how the keys go to a subprocess that `SPAWN` is waiting for. **Ctrl/T** is not currently supported in govax.

While a program reads a line, **Delete** or **Backspace** erases a
character and **Ctrl/U** the whole line. The keys mean the same on macOS,
Linux, and Windows (Windows 10 version 1607 or later; in Windows Terminal,
a `cmd.exe` window, or VS Code's terminal). On Windows, govax keeps the
console in one mode for the whole session and does a program's line
editing itself. If keys misbehave there, set the environment variable
`GOVAX_KEYTRACE` to a file name before starting govax: the file records
each key event the console sent and the bytes govax made of it.

---

## 4. Configuration

govax keeps settings in a *profile*: a file in the `.govax` directory of
your home directory, read each time govax starts. You change configuration
settings from your host shell with `govax config` (not from within the VMS
ssytem at the `$` prompt).

### Setting, showing, and deleting

```text
govax config set KEY=VALUE      set a key
govax config set KEY            set a key to true
govax config show               show every key in the profile
govax config show KEY           show one key's value
govax config delete KEY         delete a key, so its default applies again
```

For example:

```text
$ govax config set vax.default.volume.file="~/vax/work.dsk"
Configuration key vax.default.volume.file written
$ govax config set vax.sysgen.paging.enable=true
Configuration key vax.sysgen.paging.enable written
$ govax config show
Key                         Value
vax.default.volume.file     ~/vax/work.dsk
vax.sysgen.paging.enable    true
$ govax config show vax.sysgen.paging.enable
true
$ govax config delete vax.sysgen.paging.enable
```

Keys are lowercase. `govax config set` refuses a `vax.` key that govax
doesn't recognize, which usually means a misspelling, or a value the key
can't take (a page count that isn't a number, say). A message explains
what the problem was with a configuration setting:

```text
$ govax config set vax.sysgen.minwscnt=lots
govax: invalid configuration value: vax.sysgen.minwscnt="lots": must be a positive integer (decimal, or %X and hexadecimal)
$ govax config set vax.libary=~/vax/lib
govax: invalid configuration name: vax.libary
```

`govax config delete` removes a configuration key (valid or not). A key that got into
the profile another way, as by editing its file, is warned about as govax
exits. For a value govax can't use, the default is used instead.

Quote values your shell would otherwise change. In particular, zsh and
some other shells treat `[...]` as a file name pattern:

```sh
govax config set "vax.sysgen.paging.file=DUA1:[WORK]PAGEFILE.SYS"
```

### Profiles

You can keep several profiles, for different projects or for testing, and
choose one with the global `--profile` option:

```text
govax --profile test config set vax.quantum=50     set a key in "test"
govax --profile test                               run govax with "test"
govax config list                                  list the profiles
govax --profile test config set-description "For the test suite"
govax config remove test                           delete the "test" profile
```

If you don't specify `--profile`, govax uses the profile named `default`.

### Reading the configuration from DCL

The lexical function `F$CONFIG`, which is a govax-only feature, reads a key from a
DCL procedure:

```text
$ IF F$CONFIG("vax.library", "EXISTS") THEN -
     WRITE SYS$OUTPUT "Libraries in ", F$CONFIG("vax.library")
$ PAGING = F$CONFIG("vax.sysgen.paging.enable", "BOOLEAN")
```

Its second argument is `VALUE` (the default: the value, or `""`),
`EXISTS` (1 if the key is set), or `BOOLEAN` (1 if the value is TRUE, T,
YES, Y, or 1 in any case). STARTUP.COM uses it to read the memory sizes.

### Configuration keys

#### System volume

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.default.system.file` | The system volume's container ([The system volume](#the-system-volume)), or `none` for no system volume. A leading `~/` is your home directory. | `~/.govax/govax-system.dsk` |
| `vax.default.system.device` | The device to mount it on. A device with no unit number (`DUA`) is that controller's first unit with nothing mounted on it. | `DUA0` |
| `vax.default.system.type` | The disk type that sizes a new container ([Disk types](#disk-types)). | `RD54` |

The options `--system-file` and `--system-device` take precedence over
these for one run.

#### The default volume

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.default.volume.file` | A container to mount at startup and make the default device. A leading `~/` is your home directory. govax creates it (initialized, with the default directory in it) if it doesn't exist. | none |
| `vax.default.volume.label` | The label a new container gets. When set, an existing container's label must match or it isn't used. | `WORK` |
| `vax.default.volume.device` | The device to mount it on. A device with no unit number is that controller's first unit with nothing mounted on it. (Before the system volume, the default was `DUA0:`; a configuration that names `DUA0:` now gets `%MOUNT-W-NODEFAULT`, since the system volume is there.) | `DUA`: `DUA1:` |
| `vax.default.volume.type` | The disk type that sizes a new container (`RX50`, `RD54`, `RA81`, ...; see [Disk types](#disk-types)). | `RD54` (311,200 blocks) |
| `vax.default.volume.directory` | The default directory, created in a new container. When set, it is also SYSTEM's home directory, in place of `SYS$SYSROOT:[SYSMGR]`. | `[WORK]` |
| `vax.authorization.file` | The authorization file, govax's SYSUAF: a JSON host file of accounts and identifiers, made with SYSTEM and DEFAULT the first time govax starts. A leading `~/` is your home directory. | `~/.govax/sysuaf.json` |
| `vax.queue.file` | The queue database: a JSON host file of the batch queues and their jobs, made the first time a queue is made. A file govax can't read stops it at startup. A leading `~/` is your home directory. | `~/.govax/qman.json` |

If the volume can't be used, govax says why (`%MOUNT-W-NODEFAULT`) and
starts without it. A container that can only be read is mounted
read-only.

#### Files and libraries

| Key | Meaning |
| --- | --- |
| `vax.path` | Host directories to search for files, separated by commas, as with `--path`. |
| `vax.library` | A host directory holding VMS's own `STARLET.MLB`, `STARLET.OLB`, `IMAGELIB.OLB`, and shareable images, if you have them. `MACRO` and `LINK` look there when `SYS$LIBRARY` and `SYS$SHARE` don't lead to the files. With a system volume, `SYS$LIBRARY` holds govax's own macro library, which comes first (see [Using VMS's own libraries](#using-vmss-own-libraries)). |
| `vax.link.library` | The older name for `vax.library`. |

#### Host files

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.host.sysprv` | true: only a process holding the `SYSPRV` privilege may use host files, run host programs, or name a container file ([Who may use host files](#who-may-use-host-files)). false: any process may. | false |

#### The console

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.startup.procedure` | A DCL procedure to run after STARTUP.COM each time govax starts: a volume file (`DUA1:[WORK]LOGIN.COM`) or a host file. If it doesn't exist, nothing happens. | none |
| `vax.console.prompt` | The prompt. `SET PROMPT` changes it and saves it here. | `$ ` |
| `vax.console.lines` | The screen height `TYPE/PAGE` uses when it can't ask the terminal. | 24 |
| `vax.console.exit` | Whether `EXIT` at the console's prompt, with no procedure running, ends govax. When false, only `LOGOUT` and Ctrl/Y do. | true |
| `vax.console.history` | Whether the prompts' command histories are kept in each account's login directory (`SYS$LOGIN:GOVAX$HISTORY_DCL.DAT`, `_DEBUG.DAT`, `_ASM.DAT`, readable by the account alone), rather than in host files in `~/.govax`. [Your first session](#your-first-session) has the details. | false |
| `vax.disassemble.symbolic` | Whether the debugger shows instructions with symbolic names by default. | true |
| `vax.language` | The user's language, as `LIB$GET_USERS_LANGUAGE` returns it when `SYS$LANGUAGE` isn't defined. | the host's locale |
| `vax.editor.command` | The host command `EDIT` runs. `%file` in it stands for the file; without one, the file goes last. `SET EDITOR` changes it and saves it here. | `vi %file` |
| `vax.editor.scratch` | The host directory `EDIT` works in. `SET EDITOR` changes it and saves it here. | the host's temporary directory |

A login procedure is a good place for your own symbols and logical
names:

```text
$! DUA1:[WORK]LOGIN.COM
$ SD :== SET DEFAULT
$ DIR :== DIRECTORY/SIZE/DATE
$ DEFINE SRC DUA1:[WORK.SRC]
```

```sh
govax config set "vax.startup.procedure=DUA1:[WORK]LOGIN.COM"
```

(The system volume's `SYS$MANAGER:SYSTARTUP_VMS.COM` serves the same
purpose without a setting; see [The system volume](#the-system-volume).)

#### The machine

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.hardware.clock` | true: the system time and clock follow the host's real time. false: time advances with the instructions executed, so every run is exactly repeatable. | false |
| `vax.quantum` | In instruction-count mode, the instructions between clock ticks. (STARTUP.COM sets it to 1 with `SET QUANTUM 1`, so each instruction is one emulated millisecond.) | 20 |
| `vax.runtime.random` | true: `MTH$RANDOM`'s numbers come from the host's cryptographic generator, and can't be predicted or repeated; the seed is still rewritten, but its old value plays no part. false: each number follows from the seed by the VMS manual's formula, so setting the same seed repeats a sequence, run after run. | false |

#### Memory

These sizes are read by STARTUP.COM. Each is a count of 512-byte pages,
decimal or `%X` hexadecimal.

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.memory.size` | Physical memory. | 16384 (8 MB) |
| `vax.memory.p0` | The P0 (program) region's pages. | 16384; with paging, 19456 |
| `vax.memory.p1` | The P1 (control) region's pages. | 8192; with paging, 5120 |
| `vax.memory.s0` | The S0 (system) region's pages. | 8192; with paging, 16384 |
| `vax.memory.ksp` | The kernel stack. | 20 |
| `vax.memory.esp` | The executive stack. | 8 |
| `vax.memory.ssp` | The supervisor stack. | 8 |
| `vax.memory.isp` | The interrupt stack. | 4 |

The defaults suit most programs. A program that needs more than about
8 MB of P0 space needs a larger `vax.memory.p0` (and, without paging,
more physical memory). Section 13 explains the regions.

#### RAM disks

These are read each time `DEFINE/DEVICE` makes a RAM disk ([RAM
disks](#ram-disks)), so a change takes effect at once. Each is a count of
512-byte blocks, decimal or `%X` hexadecimal, at least 100; govax warns of
another value at startup and uses the default.

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.ramdisk.size` | A RAM disk's size when `DEFINE/DEVICE` gives no `/MAXBLOCK`. | 65536 (32 MB) |
| `vax.ramdisk.limit` | The most blocks all RAM disks together may be defined with. Lowering it affects only disks defined after. | 512000 (250 MB) |

#### Processes

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.process.scheduler` | Whether programs can create processes (`$CREPRC`, `LIB$SPAWN`, `SPAWN`). Off, only the console's own process runs. | true |
| `vax.process.quantum` | Instructions a process runs before another of the same priority gets the CPU. | 20000 |
| `vax.process.preempt` | The access modes in which a process can lose the CPU: `all` (as VMS), `user`, or `none` (only when it waits). | all |

#### System parameters

The `vax.sysgen.*` keys are govax's SYSGEN parameters, named after the
VMS parameters they stand for. Counts are in pages. Most only matter with
paging on; section 13 explains what they control.

| Key | VMS parameter | Default |
| --- | --- | --- |
| `vax.sysgen.paging.enable` | (govax's) turns VMS paging on | false |
| `vax.sysgen.paging.file` | (govax's) the page file: a volume file, or a quoted host path | the system volume's `[SYSTEM.SYSEXE]PAGEFILE.SYS`; none if it's read-only or not used |
| `vax.sysgen.paging.size` | (govax's) the page file's size in blocks | 32768 |
| `vax.sysgen.paging.defer` | (govax's) open the page file only when first needed | false |
| `vax.sysgen.pql_dwsdefault` | PQL_DWSDEFAULT: a new process's default working set | 294 |
| `vax.sysgen.pql_dwsquota` | PQL_DWSQUOTA: its working set quota | 588 |
| `vax.sysgen.pql_dwsextent` | PQL_DWSEXTENT: its working set extent | 16400 |
| `vax.sysgen.pql_dpgflquota` | PQL_DPGFLQUOTA: a new job's page file quota | 16400 |
| `vax.sysgen.minwscnt` | MINWSCNT: the smallest working set | 20 |
| `vax.sysgen.tbskipwsl` | TBSKIPWSL | 8 |
| `vax.sysgen.growlim` | GROWLIM | 63 |
| `vax.sysgen.freelim` | FREELIM | 32 |
| `vax.sysgen.freegoal` | FREEGOAL | 200 |
| `vax.sysgen.mpw_hilimit` | MPW_HILIMIT | 500 |
| `vax.sysgen.mpw_lolimit` | MPW_LOLIMIT | 32 |
| `vax.sysgen.mpw_wrtcluster` | MPW_WRTCLUSTER (a multiple of 8, 16 to 120) | 120 |
| `vax.sysgen.pfcdefault` | PFCDEFAULT (0 to 127) | 32 |
| `vax.sysgen.gblsections` | GBLSECTIONS | 128 |
| `vax.sysgen.gblpages` | GBLPAGES | 4096 |
| `vax.sysgen.gblpagfil` | GBLPAGFIL | 4096 |
| `vax.sysgen.virtualpagecnt` | VIRTUALPAGECNT | P0 + P1 |
| `vax.sysgen.rms_fileprot` | RMS_FILEPROT: the default file protection a process logs in with (`SET PROTECTION/DEFAULT` changes it) | %XFA00, `(S:RWED,O:RWED,G:RE,W)` |
| `vax.sysgen.maxsysgroup` | MAXSYSGROUP: the highest UIC group in every protection code's SYSTEM category | 8 (octal 10) |

The console's own process has the `SYSTEM` account's quotas rather than
the PQL defaults: a working set default of 512, quota 1024, and page
file quota 40960.

#### Debugging switches

`vax.debug.NAME` (true or false) sets the initial state of the `SET
DEBUG` switch `NAME`: `vm`, `tb`, `symbols`, `exceptions`, `interrupts`,
`chm`, `registers`, `fulldisasm`, `userhalt`, `keyboard`, `images`,
`services`, `dcl`, `command`, `logicals`, `devices`, `process`,
`rms`, `protection`, `privileges`, or `userstep`. These trace govax's own
workings, and are mainly for govax's developers.

---

## 5. Files, volumes, and devices

govax works with two kinds of files: **host files**, the ordinary files
of the computer govax runs on, and **volume files**, files on a Files-11
(ODS-2) disk volume that govax has mounted. They behave differently:

| | Host files | Volume files |
| --- | --- | --- |
| Names | your host's: `./src/prog.mar`, `/tmp/x.txt` | VMS's: `DUA1:[WORK.SRC]PROG.MAR;3` |
| Versions, directories, protection | the host's | VMS's |
| Used by the console's commands (`MACRO`, `LINK`, `LIBRARY`, `RUN`, `TYPE`, `COPY`, `@`, ...) | yes | yes |
| Used by a running program's RMS calls (`$OPEN`, `$CREATE`, `$GET`, ...) | no | yes |
| Listed by `DIRECTORY`, `DUMP`, `DELETE`, `PURGE`, `RENAME`, `F$SEARCH` | no | yes |

The important line is the fourth: **a VAX program can only open files on a
mounted volume.** The console's commands accept both, so you can keep
sources on your host and still assemble, link, and run them, but a
program that reads or writes files with RMS needs a volume.

### How govax decides which kind a name is

Each console command applies the same rules to a file name, in order:

1. A name followed by the qualifier `/HOST` is a host file:
   `TYPE "notes.txt"/HOST`. (A site may keep host files to privileged
   users; see [Who may use host files](#who-may-use-host-files).)
2. A name with a directory in brackets (`[SRC]PROG.MAR`), or with a
   device or logical name of two or more characters and a colon
   (`DUA1:PROG.MAR`, `SRC:PROG.MAR`), is a volume file.
3. A name with `/` or `\` in it, or a Windows drive letter (`C:`), is a
   host file: `"./prog.mar"`, `"/Users/me/prog.mar"`.
4. A name with no punctuation at all that is a logical name stands for
   its translation, as RMS takes it on VMS, and is on the side the
   translation is on. After `DEFINE BUILD SYS$LOGIN:BUILD`, `@BUILD`
   runs `SYS$LOGIN:BUILD.COM`: the command's default type goes on the
   translation.
5. Any other name (`PROG.MAR`, `PROG`) is a volume file in your default
   directory if `SET DEFAULT` names a mounted volume, and a host file in
   the host's current directory otherwise.

DCL makes unquoted text uppercase, so **quote a host name** whenever its
case matters: `MACRO "hello.mar"/HOST`, not `MACRO hello.mar/HOST` (which
looks for `HELLO.MAR`, and on a case-sensitive host file system doesn't
find `hello.mar`). Quotes also keep a `/` in a host path from being read as a
qualifier.

Your default directory is almost always on a volume: the work volume's
directory when `vax.default.volume.file` is set, and otherwise SYSTEM's
home, `SYS$SYSROOT:[SYSMGR]` on the system volume. So a bare `HELLO.MAR`
is a volume file, even when the file you mean is in the host directory
you started govax in. Give a host file a `/` (`"./hello.mar"`) or
`/HOST` (`"hello.mar"/HOST`), at the `$` prompt and on the host
command line alike: `govax macro ./hello.mar`, not `govax macro
hello.mar`. Only when govax runs with no system volume
(`--system-file none`) and no work volume is the default directory the
host's, and a bare `HELLO.MAR` the host file `HELLO.MAR`; SHOW DEFAULT
then says so. `SET DEFAULT` can't make a host directory the default
([SET DEFAULT and SHOW DEFAULT](#set-default-and-show-default)).

### Where a utility's output goes

A file a utility makes from another (MACRO's object and listing, FORTRAN's
MACRO file and listing, LINK's image and map, LIBRARY's output and listing,
ANALYZE's report) is named for its input, with the output's own type, and
goes in your **default directory**, not beside the input, as on VMS:

```text
$ SET DEFAULT DUA1:[WORK]
$ MACRO [SRC]HELLO                ! writes DUA1:[WORK]HELLO.OBJ
$ MACRO [SRC]HELLO/OBJECT=OTHER   ! DUA1:[WORK]OTHER.OBJ
$ MACRO [SRC]HELLO/OBJECT=[SRC]   ! DUA1:[SRC]HELLO.OBJ
$ LINK HELLO                      ! DUA1:[WORK]HELLO.EXE
```

Only the input's name and type carry over (RMS's "output file parse"). A
name you give with a device or directory goes where it says, and one that
is only a directory gets the default name in it.

An output made from a **host** file is a host file in the host's current
directory, the one govax was started in, whether or not your default
directory is on a volume: `MACRO "src/hello.mar"`, or `govax macro
src/hello.mar` from the shell, writes `hello.obj` there, as a Unix
compiler does.

### Who may use host files

Host files are outside the emulated system's protection: an account
that can't read a volume file might still read anything on your host
through govax. A site that gives govax accounts to others can keep them
in by setting `vax.host.sysprv` true. Then a process may use a host
file only while its current privileges include `SYSPRV`, the VMS
privilege for access to objects as the system. That covers

- every file name that turns out to be a host file by the rules above,
  whether by `/HOST`, a `/` in it, a logical name that translates to one,
  or a bare name while the default directory is on the host, for every
  command that reads or writes it (`TYPE`, `COPY`, `MACRO`, `LINK`, `@`,
  `OPEN`, `RUN`, `BACKUP`, ...), and a utility's output that would land
  on the host;
- a program's own host file I/O (`EXE$OPEN`) and its library's
  (`LBR$OPEN`), and a created process's input and output;
- `SPAWN/HOST`, which runs a host program;
- the container file of `INITIALIZE/CONTAINER` and `MOUNT`, beside the
  privileges they already need;
- `ASM`, and the debugger's log.

Without `SYSPRV` a file is refused as a volume file's protection refuses
it, with `$STATUS` set the same way; the other commands say
`%SYSTEM-F-NOPRIV`:

```text
$ TYPE "/tmp/notes.txt"
%TYPE-W-OPENIN, error opening /tmp/notes.txt as input
-RMS-E-PRV, insufficient privilege or file protection violation
$ SPAWN/HOST ls
%SYSTEM-F-NOPRIV, insufficient privilege or object protection violation
```

The privilege counts when the access is made: `SET
PROCESS/PRIVILEGES=SYSPRV` (for an account authorized for it) allows
the next command, an installed image with `SYSPRV` may use host files
while it runs, and a file opened before the privilege was turned off
stays open. `SYSTEM` holds `SYSPRV`, so STARTUP.COM and a session
without `--user` are unchanged.

Not checked are the files govax reads or writes for itself by the
configuration or the command line: the system volume, `--mount` and
`vax.default.volume.file` containers, the authorization file, the page
file, and the files found in the directories `--path`, `vax.path`,
`vax.library`, and `SET SHARE_PREFIX` name (a bare name `ASM`, `LOAD`,
or `HELP` finds there, or a shareable image). `EDIT`'s host editor and
its scratch copy aren't checked either, though `EDIT` of a host file is.
`SET DEBUG PRIVILEGES` traces each decision, as
"host file: open, create, or run".

### Containers

A container is a host file that holds a complete ODS-2 volume, block for
block, the same "disk image" format SIMH and other emulators use. You
make one with `INITIALIZE/CONTAINER`, attach it to a device with `MOUNT`,
and detach it with `DISMOUNT`:

```text
$ INITIALIZE/CONTAINER "project.dsk" /DEVICE=RD54 PROJECT
$ MOUNT DUA1: "project.dsk"
%MOUNT-I-MOUNTED, PROJECT mounted on _DUA1:
$ CREATE/DIRECTORY DUA1:[SRC]
$ SET DEFAULT DUA1:[SRC]
$ ...
$ DISMOUNT DUA1:
```

`MOUNT` defines `DISK$label` in the system table, as VMS does, so the
volume can also be named `DISK$PROJECT:[SRC]`. A volume is mounted for
writing unless you say `/NOWRITE`. Writes reach the container when you
dismount it or leave govax; govax dismounts every volume as it exits, so
you don't have to.

A container made elsewhere (on SIMH, say, or one holding a VMS
distribution's files) mounts the same way. Mount someone else's volume
with `/NOWRITE` if you don't want it changed.

From the host shell, `--mount DEV=FILE` and `--mount-write DEV=FILE`
mount containers before anything else, which is how a script runs a
program that needs a volume:

```sh
govax --mount-write DUA1=project.dsk run 'DUA1:[SRC]PROG.EXE'
```

#### Disk types

`INITIALIZE/CONTAINER /DEVICE=type` sizes a new volume as a DEC disk of
that type (or give `/SIZE=blocks`). Some useful ones:

| Type | Blocks | Size |
| --- | ---: | ---: |
| RX50 | 800 | 400 KB |
| RD51 | 21,600 | 10.5 MB |
| RD53 | 138,672 | 68 MB |
| RD54 | 311,200 | 152 MB |
| RA81 | 891,072 | 435 MB |
| RA92 | 2,940,951 | 1.4 GB |

`docs/DISK-DEVICES.md` lists them all.

### RAM disks

A *RAM disk* is a volume with no container: its blocks are kept in
govax's own memory (the host's, not the VAX's), named as VMS's DECram
disks are, `MDA0:`, `MDA1:`, and so on. It's quick, it's empty when it's
made, and it's gone when govax ends: the place for scratch files. govax
makes one at startup, `MDA0:`, labeled `SCRATCH`, and gives each account
a directory on it ([The scratch volume](#the-scratch-volume)).

`DEFINE/DEVICE` makes one, of `/MAXBLOCK` blocks, and `MOUNT` mounts it.
The second parameter of `MOUNT` is the volume's label, not a container:

```text
$ DEFINE/DEVICE MDA /MAXBLOCK=20000
%VAX-I-RAMDISK, _MDA1: defined, 20000 blocks
$ MOUNT MDA1: WORKAREA
%MOUNT-I-MOUNTED, WORKAREA mounted on _MDA1:
$ CREATE/DIRECTORY MDA1:[TEMP]
$ COPY BIG.DAT MDA1:[TEMP]
```

- `MDA` alone is the controller's lowest unit not yet defined; `MDA3`
  names the unit. Defining one needs the `CMKRNL` privilege, since it
  takes the host's memory.
- With no `/MAXBLOCK` a disk is `vax.ramdisk.size` blocks, or 65,536
  (32 MB). It must have at least 100.
- The first `MOUNT` gives the disk a new, empty volume, owned by you,
  that every account may use (each directory's own protection then
  decides), labeled as `MOUNT` says, or by `DEFINE/DEVICE`'s `/VOLNAME`,
  or with the device's name. `/CLUSTER` on `DEFINE/DEVICE` is its cluster
  size. That first mount can't be `/NOWRITE`.
- `DISMOUNT` keeps what's on the disk, and the next `MOUNT` finds it as
  you left it. A label given to that `MOUNT` must be the volume's
  (`%MOUNT-F-INCVOLLABEL`). `MOUNT MDA` mounts the lowest RAM disk with
  nothing mounted on it.
- Defining a unit again (when it isn't mounted) throws its volume away
  and gives it its new size: `%VAX-I-RAMDISK, _MDA1: defined, 20000
  blocks, previous contents discarded`. That's how to start over.
- The disks are held to a total: all of them together may be no more than
  `vax.ramdisk.limit` blocks, 512,000 (250 MB) unless it's set. A disk
  counts at the size it was defined with, whatever is on it, so it can't
  grow past what was allowed. A definition that would go over is refused:

  ```text
  %VAX-E-RAMLIMIT, RAM disks would total 540000 blocks, over the limit of 512000
  -VAX-I-RAMKEY, the limit is configuration key vax.ramdisk.limit
  ```

The memory is taken only as blocks are written, in pieces of 64 KB, so a
large disk with little on it costs little; deleting files doesn't give
memory back, but defining the disk again does. `SHOW DEVICE/FULL MDA0`
shows what a disk holds, and the total against the limit:

```text
    Host memory in use               256 KB    RAM disks total            40000 of 512000 blocks
```

Its device type is `RAM_DISK` (`F$GETDVI`'s `DEVTYPE` is 58). Nothing on a
RAM disk is ever written to the host; copy what you want to keep to
another volume before you leave govax.

#### The scratch volume

The startup and login procedures govax supplies make a RAM disk for
scratch files, as a VMS system manager might. `SYS$MANAGER:SYSTARTUP_VMS.COM`
defines and mounts it:

```text
$ set noon
$ define/device/nolog mda0 /maxblock=40000
$ if $status then mount/nolog mda0: scratch
$ if f$getdvi("MDA0","MNT") then -
      set security/protection=(s:rwe,o:rwe,g:rwe,w:rwe) mda0:[000000]000000.dir
$ set on
```

and `SYS$MANAGER:SYLOGIN.COM` gives each account that logs in a directory
there, `MDA0:[username]`, that only it (and the system) can use, and
points `SYS$SCRATCH` at it:

```text
$ if f$getdvi("MDA0","EXISTS")
$ then
$     if f$getdvi("MDA0","MNT")
$     then
$         user = f$edit(f$getjpi("","USERNAME"),"TRIM")
$         if f$search("MDA0:[000000]''user'.DIR") .eqs. "" then -
              create/directory/protection=(s:rwed,o:rwed,g,w) mda0:['user']
$         define/job/nolog sys$scratch mda0:['user']
$     endif
$ endif
```

So after logging in, `SYS$SCRATCH:` is a directory of your own in memory.
Both blocks lie between `-- begin --` and `-- end --` comment lines; to
do without them, put `$!` in front of each line, or change the size or
the device. The two files are yours ([STARTUP.COM and
SYSTARTUP_VMS.COM](#startupcom-and-systartup_vmscom)): a system volume made
before govax had RAM disks keeps the copies it has, and you can add the
blocks to them by hand.

### Directories, versions, and the default directory

Volume files have VMS's names: `device:[directory.subdirectory]name.type;version`.
Every file you create is a new version; commands that read a file take
the highest version unless you give one. `SET DEFAULT` sets the default
device and directory, which fill in any part of a name you leave out:

```text
$ SET DEFAULT DUA1:[WORK]
$ SET DEFAULT [.SRC]           ! DUA1:[WORK.SRC]
$ SET DEFAULT [-]              ! back up to DUA1:[WORK]
$ SHOW DEFAULT
  DUA1:[WORK]
```

`CREATE/DIRECTORY` makes directories (and any missing ones above them);
`DIRECTORY` lists files; `PURGE` removes old versions; `DELETE` needs a
version (`;`, `;3`, or `;*`), as on VMS.

### File protection

Every file on a volume has a security profile, as on VMS: an owner (a
UIC, such as `[200,1]`), a protection code, and an optional access
control list (ACL). govax checks it on every access, by the rules of
DIGITAL's *Guide to System Security*: RMS's services, the ACP's I/O
functions, the image activator, and every DCL utility go through one
check. Host files have no profile, and a volume's own protection is
shown but not enforced.

A protection code gives each of four categories some of read (R),
write (W), execute (E), and delete (D) access:

```text
(S:RWED,O:RWED,G:RE,W)      ! SYSTEM, OWNER, GROUP, WORLD
```

A process is in the SYSTEM category if its UIC's group is a system group
(up to `vax.sysgen.maxsysgroup`, octal 10) or it owns the volume, OWNER if
its UIC is the file's, GROUP if its group is the file's, and WORLD
always; it gets what every category it is in gives. An ACL comes first:
the first identifier entry that matches the process decides, whatever the
code says, but for the SYSTEM and OWNER categories, which keep theirs.
SYSTEM and OWNER also always have control access, which is what changing
a profile needs (but nobody has it of a file owned by `[0,0]` unless an
ACL gives it). Privileges get past the code: SYSPRV puts a process in the
SYSTEM category, GRPPRV does for a file of its own group, READALL gives
read access, and BYPASS gives everything.

The console's process is `SYSTEM`, UIC `[1,4]`, with every privilege, so
nothing is refused it until it turns privileges off. `SET
PROCESS/PRIVILEGES` does that, and shows what someone without them would
be refused (SYSTEM's UIC still puts it in the SYSTEM category):

```text
$ SET DEFAULT DUA1:[PROJECT]
$ SET SECURITY/OWNER=[200,1]/PROTECTION=(S:RWED,O:RWED,G:R,W) NOTES.TXT
$ SET SECURITY/ACL=(IDENTIFIER=[300,1],ACCESS=READ+WRITE) NOTES.TXT
$ DIRECTORY/SECURITY

Directory DUA1:[PROJECT]

NOTES.TXT;1          [200,1]                          (RWED,RWED,R,)
          (IDENTIFIER=[300,1],ACCESS=READ+WRITE)

Total of 1 file.
$ SHOW SECURITY NOTES.TXT

DUA1:[PROJECT]NOTES.TXT;1 object of class FILE
     Owner: [200,1]
     Protection: (System: RWED, Owner: RWED, Group: R, World)
     Access Control List:
          (IDENTIFIER=[300,1],ACCESS=READ+WRITE)
$ SET SECURITY/PROTECTION=(S) NOTES.TXT
$ SET PROCESS/PRIVILEGES=(NOREADALL,NOGRPPRV,NOSYSPRV,NOBYPASS)
$ TYPE NOTES.TXT
%TYPE-W-OPENIN, error opening DUA1:[PROJECT]NOTES.TXT;1 as input
-RMS-E-PRV, insufficient privilege or file protection violation
$ SET PROCESS/PRIVILEGES=(READALL,GRPPRV,SYSPRV,BYPASS)
$ TYPE NOTES.TXT
These are the notes.
```

A new file's protection is its previous version's, else what its
directory's default protection ACE gives, else the process's default
(`SHOW PROTECTION`; `SET PROTECTION=(code)/DEFAULT` changes it, and
`vax.sysgen.rms_fileprot` sets the one a process starts with). Its owner
is the process's UIC, or the directory's owner where VMS's rules say so,
and it gets the directory's ACEs marked `OPTIONS=DEFAULT`. A program can
give its own owner and protection with a XABPRO.

The commands: `SET SECURITY` (and its older forms `SET FILE/OWNER_UIC`,
`SET FILE/PROTECTION`, `SET PROTECTION`, and `SET ACL`), `SHOW SECURITY`
and `SHOW ACL`, `DIRECTORY/SECURITY` and `/ACL`, `CREATE`'s and `COPY`'s
`/PROTECTION` and `/OWNER_UIC`, `SHOW PROTECTION`, and `SET
PROCESS/PRIVILEGES` (sections 6.1 and 6.6). A program has the services:
`$CHKPRO`, `$CHECK_ACCESS`, `$GET_SECURITY`, `$SET_SECURITY`,
`$PARSE_ACL`, `$FORMAT_ACL`, `$CHANGE_ACL`, and `$SETDFPROT` (Appendix A),
with their macros in govax's system macro library. Accounts other than
SYSTEM, and the identifiers an ACL can name, are made with AUTHORIZE
([Accounts and logging in](#accounts-and-logging-in)). Alarm and audit
entries are kept and shown, and do nothing. What else
each privilege guards is section 11's [Privileges](#privileges).

### Accounts and logging in

govax has VMS's accounts, so that file protection and privileges can be
tried as someone other than SYSTEM. An account is a username with a UIC,
privileges, quotas, a home directory, and optionally a password, kept in
the **authorization file**, govax's SYSUAF.DAT: a JSON file on the host,
`~/.govax/sysuaf.json` unless `vax.authorization.file` names another. The
first time govax starts it makes the file with two accounts: SYSTEM,
`[1,4]`, with every privilege, the account process 1 has always been, and
DEFAULT, the record new accounts are copied from. The file is readable
JSON, but use AUTHORIZE to change it; govax refuses to start if it can't
parse the file, naming the line.

**Logging in.** Process 1 logs in after STARTUP.COM, as SYSTEM unless
`--user` (`-u`) names another account:

```text
% govax --user smith
    Last interactive login on Monday, 16-NOV-2026 09:12
$ SHOW DEFAULT
  DUA1:[SMITH]
$ WRITE SYS$OUTPUT F$GETJPI("","USERNAME"), F$GETJPI("","CURPRIV")
SMITH       TMPMBX,NETMBX
```

The process takes the account's username, UIC, privileges (authorized,
and the defaults as its current ones), priority, quotas, and the
identifiers its UIC holds. Its home, the account's device and directory,
becomes `SYS$LOGIN`, `SYS$LOGIN_DEVICE`, and `SYS$SCRATCH` (executive-mode
names in the job table, as on VMS) and the default directory; SYLOGIN.COM
then points `SYS$SCRATCH` at the account's directory on the scratch
volume, if there is one ([The scratch volume](#the-scratch-volume)). SYSTEM's
home is `SYS$SYSROOT:[SYSMGR]`, as on VMS, unless the configuration sets
`vax.default.volume.directory`, which then wins; without a system volume
it stays where govax used to start. An account flagged DISUSER, or one the
file doesn't have, stops govax before anything runs (`%LOGIN-F-DISUSER,
account is disabled`), with exit status 1. The one-shot subcommands log in
the same way, so `govax --user smith run PROG` runs a program as SMITH.

**Passwords.** An account with no password (SYSTEM's, at first) logs in
asked for nothing. One with a password must give it: at a terminal govax
asks `Password:`, with echo off, three times, each wrong answer `User
authorization failure`. When standard input isn't a terminal (a script, a
pipe), govax never reads the password from it, which would take the
session's commands: it takes the environment variable `GOVAX_PASSWORD`, and
without it stops, saying the account needs one. Passwords are kept only as
Argon2id hashes, and, as on VMS, their case doesn't matter.

**The login procedures.** In a session, after the login, DCL runs
`SYS$SYLOGIN` (STARTUP.COM defines it as `SYS$MANAGER:SYLOGIN.COM`, a file
govax makes once and leaves to you), then the account's own procedure: the
one its LGICMD names, or `SYS$LOGIN:LOGIN.COM`. As on VMS 7.1, the
account's procedure is at command level 1 and SYLOGIN runs above it first,
at level 2. One that is missing, or the account can't read, is passed over
silently; a warning in one goes on and an error ends that procedure, the
login going on to the prompt. Verification is off. A one-shot command
runs neither, so its output stays the same whoever logs in.

**AUTHORIZE** makes and changes accounts, as VMS's does: `AUTHORIZE` alone
prompts `UAF>` until EXIT or Ctrl/Z, `AUTHORIZE command` runs one command,
and `MCR AUTHORIZE` and `RUN SYS$SYSTEM:AUTHORIZE` are the same. Its
commands are ADD, COPY, MODIFY, DEFAULT, REMOVE, RENAME, SHOW, LIST, and
the identifier commands (ADD/IDENTIFIER, GRANT/IDENTIFIER, SHOW/RIGHTS,
...); HELP inside it reads its own library, `SYS$HELP:UAFHELP.HLB`. Only a
process that may write SYSUAF.DAT may change the file: SYSTEM, any
system-group UIC, or a process with SYSPRV. govax keeps no password
lifetimes, access times, or expiration dates, so those qualifiers aren't
accepted; of the flags only DISUSER does anything.

```text
$ AUTHORIZE ADD SMITH/UIC=[200,1]/DEVICE=DUA1:/DIRECTORY=[SMITH] -
      /FLAGS=NODISUSER/PRIVILEGES=(NOALL,TMPMBX,NETMBX) -
      /DEFPRIVILEGES=(NOALL,TMPMBX,NETMBX)/PASSWORD=SECRET
%UAF-I-ADDMSG, user record successfully added
%UAF-I-RDBADDMSGU, identifier SMITH value [000200,000001] added to rights database
```

New accounts copy DEFAULT, which is DISUSER, so `/FLAGS=NODISUSER` is
needed before the account can log in, and AUTHORIZE adds the privileges
it names to DEFAULT's, so `NOALL` first gives exactly the ones listed.
AUTHORIZE doesn't make the home directory.

**ADDUSER.COM** does all of it: `@SYS$MANAGER:ADDUSER`, as SYSTEM, asks
for the username, owner, UIC (offering the first free member of the group),
password (typed twice, not shown), home device and directory (offering the
default volume and `[username]`), and privileges; runs `AUTHORIZE ADD`;
makes the home directory owned by the account, (S:RWE,O:RWE,G,W), or gives
an existing one to it; writes a starter LOGIN.COM there; and says how to
log in.

```text
$ @SYS$MANAGER:ADDUSER
Username: smith
Owner (the user's full name): John Smith
UIC group number, octal [200]:
UIC member number, octal [1]:
Password (Return for none):
Password again:
Home device [DUA1:]:
Home directory [[SMITH]]:
Privileges:
  1  a plain user: TMPMBX and NETMBX
  2  a list of your own
Which [1]:
%UAF-I-ADDMSG, user record successfully added
%UAF-I-RDBADDMSGU, identifier SMITH value [000200,000001] added to rights database

Added SMITH, [200,1], at home in DUA1:[SMITH].
To log in as SMITH, start govax with:  govax --user smith
```

Logged in as SMITH, the system volume's files can be read but not changed,
SMITH's home can be written, and every privilege and protection check is
made with SMITH's UIC and privileges. Subprocesses take their owner's
account, as on VMS.

### Moving files between the host and a volume

`COPY` copies between the host and a volume, or between two volume
locations. `/HOST` after either file name marks that one as a host path.
Without it, each name follows the rules of
[How govax decides which kind a name is](#how-govax-decides-which-kind-a-name-is),
so a quoted path with a `/` in it is a host file too:

```text
$ COPY "prog.mar"/HOST DUA1:[WORK]       ! host to volume, same name
$ COPY "prog.mar"/HOST *                 ! the same, into the default directory
$ COPY PROG.LIS "prog.lis"/HOST          ! volume to host
$ COPY PROG.LIS "./prog.lis"             ! the same: the "/" makes it a host path
$ COPY *.MAR [BACKUP]*.SAV               ! volume to volume, wildcards
```

How the contents are copied:

- **Text** goes to a volume as variable-length records, one per line
  (host line endings removed), and comes back as host lines (LF, or CRLF
  with `/CRLF`).
- **Object modules** (`.OBJ`) are always copied record by record. On the
  host they're kept in ODS-2's record layout (a 2-byte length, then the
  record, padded to even), so a `.OBJ` can go to the host and back
  intact.
- **Anything else binary**, such as an image (`.EXE`) or a library, needs
  `/BINARY`, which copies the bytes exactly. A copy from one volume
  location to another always keeps the file's record format.

```text
$ COPY/BINARY "fromvax.exe"/HOST DUA1:[WORK]PROG.EXE
```

To move a whole directory tree, with each file's record format, dates,
protection, and other attributes, use a VMS save set: `BACKUP` writes
one to the host or reads one from it (see [BACKUP](#backup)), and a
save set made on a VAX and fetched by binary FTP can be restored
directly.

### Logical names

Logical names work as on VMS: `DEFINE`, `ASSIGN`, `DEASSIGN`, `SHOW
LOGICAL`, `SHOW TRANSLATION`, and `CREATE/NAME_TABLE`, with process, job,
group, and system tables, access modes, search lists, and the CONCEALED
and TERMINAL attributes. File names are translated through them, by the
console's commands and by RMS in a running program:

```text
$ DEFINE SRC DUA1:[WORK.SRC]
$ MACRO SRC:PROG
$ DEFINE/TRANSLATION=CONCEALED PROJ DUA1:
$ DIRECTORY PROJ:[PROJECT.SRC]

Directory PROJ:[PROJECT.SRC]
...
$ DEFINE LIBS DUA1:[LIB1],DUA1:[LIB2]      ! a search list
$ TYPE LIBS:HELLO.MAR                      ! the first one that has it
```

A *rooted* logical name is one whose equivalence ends its directory in a
period. The directory then looks like a volume's master file directory:
its subdirectories look like top-level directories, the root itself is
`[000000]`, and nothing above it can be reached. Concealed, as it usually
is, the name is what every command and program shows:

```text
$ DEFINE/TRANSLATION=CONCEALED PROJ DUA1:[PROJECT.]
$ DIRECTORY PROJ:[SRC]                     ! really DUA1:[PROJECT.SRC]

Directory PROJ:[SRC]

HELLO.MAR;1

Total of 1 file.
$ SET DEFAULT PROJ:[SRC]
$ SET DEFAULT [-]
$ SHOW DEFAULT
  PROJ:[000000]
$ SET DEFAULT [-]
%RMS-F-DIR, error in directory name
$ WRITE SYS$OUTPUT F$PARSE("PROJ:[SRC]HELLO.MAR",,,,"NO_CONCEAL")
DUA1:[PROJECT.][SRC]HELLO.MAR;
```

The last line is a name's physical form, the root and then the directory
below it, which can also be typed. A root that isn't concealed works as
well, and shows that form everywhere, but `SET DEFAULT` refuses it, as
VMS's does. A root has at most 7 levels and the directory below it at
most 8. The system's own names are rooted ([The system
volume](#the-system-volume)).

govax predefines `SYS$INPUT`, `SYS$OUTPUT`, `SYS$ERROR`, and
`SYS$COMMAND`, the terminal opened as process-permanent files, as VMS's
LOGINOUT opens them: each name's equivalence string is the special form
that leads RMS to the open file, which `SHOW LOGICAL` and `F$TRNLNM` show
as the device, `_GOVAX$TTA0:`. DCL defines its own `SYS$OUTPUT` in
supervisor mode, naming the same file, and while a command procedure
runs it defines `SYS$INPUT` as the procedure and `SYS$OUTPUT` as its
`/OUTPUT` file (see "Command procedures"), so `SHOW LOGICAL/PROCESS`
lists `SYS$OUTPUT` twice, `[super]` and `[exec]`. It also predefines `TT` (`TTA0:`,
concealed, in executive mode),
`SYS$DISK` (set by `SET DEFAULT`), `DISK$label` for each mounted volume, and the date-format
names `LIB$DT_FORMAT` and `LIB$DT_INPUT_FORMAT`. Mounting the system
volume defines `SYS$SYSDEVICE`, `SYS$SYSROOT`, `SYS$COMMON`, and
`SYS$SPECIFIC`, and STARTUP.COM the
other system names (`SYS$SYSTEM`, `SYS$MANAGER`, `SYS$HELP`,
`SYS$LIBRARY`, `SYS$SHARE`, `SYS$SOURCES`), all in the system table in
executive mode ([The system volume](#the-system-volume)). There is no
`SYS$LOGIN`.

### Devices

`SHOW DEVICES` lists the devices: the terminal `TTA0:`, the null device
`NLA0:` (writes vanish, reads are at end of file), and each disk you've
mounted, the RAM disks among them ([RAM disks](#ram-disks)). `MOUNT`
creates a disk device the first time it's named; any disk name works
(`DUA0`, `DUA1`, `DKA0`), but an `MD` name is a RAM disk, which
`DEFINE/DEVICE` must make first. Programs can also create mailboxes
(`$CREMBX`), which appear as `MBAn:`. `SHOW DEVICE/FULL DUA1` shows a
disk's details, read from the volume.

`DEFINE/DEVICE` defines a device with given characteristics; STARTUP.COM
uses it for `TTA0:` and `NLA0:`, and SYSTARTUP_VMS.COM for the RAM disk
`MDA0:`. You won't normally need it, except to make a RAM disk.

### The system volume

govax keeps its own files on a Files-11 volume of their own, the *system
volume*: a container, `~/.govax/govax-system.dsk` unless you choose
another, labeled `GOVAXSYS` and mounted on `DUA0:` every time govax
starts, before any other volume. The first start makes it from the files
built into govax, which takes a fraction of a second; the container is a
sparse host file, taking only the space its files use.

#### What's on it

| Directory | Logical name | Files |
| --- | --- | --- |
| `[SYSTEM.SYSEXE]` | `SYS$SYSTEM` | `FCALC.EXE`, the calculator (see [FCALC](#fcalc-a-calculator)); `PAGEFILE.SYS`, the page file, with paging on |
| `[SYSTEM.SYSMGR]` | `SYS$MANAGER` | `STARTUP.COM`, `SYSTARTUP_VMS.COM`, `SYLOGIN.COM`, `ADDUSER.COM`; `CONSOLE.DCL` and `DEBUG.DCL`, the console's and the debugger's command grammars |
| `[SYSTEM.SYSHLP]` | `SYS$HELP` | `HELPLIB.HLB`, `DBG$HELP.HLB`, and `UAFHELP.HLB`, DCL's, the debugger's, and AUTHORIZE's help libraries; their help files in `[.SOURCES]` (the debugger's `DEBUG.HLP` in `[.SOURCES.DEBUG]`, AUTHORIZE's `AUTHORIZE.HLP` in `[.SOURCES.AUTHORIZE]`); in `[.EXAMPLES.FCALC]`, fcalc's Fortran 90 sources and `BUILDFCALC.COM` |
| `[SYSTEM.SYSLIB]` | `SYS$LIBRARY`, `SYS$SHARE` | `STARLET.MLB`, the system macro library; `FORSYSDEF.TLB`, FORTRAN's definition modules; `FTNRTL.EXE`, the FORTRAN run-time library |
| `[SYSTEM.SOURCES]` | `SYS$SOURCES` | `KERNEL.ASM` and `SSDEF.ASM`, the microkernel; FTNRTL's sources (`FTN_*.MAR`, `FTNRTL.OPT`) and `BUILDFTN.COM`; `STARLET.MAR`, `STARLETDEF.MAR`, and `BUILDSTARLET.COM`; `BUILDHELP.COM`, which rebuilds the help libraries |
| `[SYSTEM]` | `SYS$SYSROOT:[000000]` | `GOVAX$FILES.DAT`, the list of files govax supplied; `GOVAX$UPDATE.LOG`, the log of what each start updated |

govax defines `SYS$SYSDEVICE` (the volume's device, `_DUA0:`) and
`SYS$SYSROOT` (`_DUA0:[SYSTEM.]`, a rooted name) when it mounts the
volume, all concealed; STARTUP.COM defines the rest, in plain DCL you can
read and change, each as `SYS$SYSROOT:[dir]`. So `SYS$SYSROOT:[SYSLIB]` is
the directory `[SYSTEM.SYSLIB]`, and a system file is shown that way:
`DIRECTORY SYS$SYSTEM:` is headed `Directory SYS$SYSROOT:[SYSEXE]`.
`SYS$COMMON` and `SYS$SPECIFIC` are defined too, the same root under VMS's
other two names, for procedures and programs that use them; VMS's root is
`[SYS0.]`, a search list with its common root, and govax has one system and
one root. (`SYS$SOURCES` is govax's own name.)

Every program-development command reads these files through the names,
ahead of the copies built into govax: `MACRO` the macro library in
`SYS$LIBRARY`, `FORTRAN` its `FORSYSDEF.TLB`, `LINK` and `RUN` the
`FTNRTL.EXE` in `SYS$SHARE`, the console and the debugger their grammars,
HELP and the debugger's HELP their help libraries in `SYS$HELP`, and STARTUP.COM the kernel. So what you change
on the volume is what govax uses.

#### STARTUP.COM and SYSTARTUP_VMS.COM

`SYS$MANAGER:STARTUP.COM` is govax's startup procedure ([What happens at
startup](#what-happens-at-startup)). Its last command runs
`SYS$MANAGER:SYSTARTUP_VMS.COM`, which, as on VMS, is the place for your
own startup commands: logical names, volumes to mount, symbols, `SET`
commands. govax makes a SYSTARTUP_VMS.COM once, when it makes the volume,
and never changes or replaces it (if you delete it, it stays deleted). It
holds comments, the commands that make the scratch volume ([The
scratch volume](#the-scratch-volume)), and a commented-out block that
starts the batch queue manager and `SYS$BATCH` ([6.7 Batch
queues](#67-batch-queues)). Yours might add:

```text
$! SYS$MANAGER:SYSTARTUP_VMS.COM
$ DEFINE/SYSTEM WORK$DISK DUA1:
$ DEFINE/SYSTEM/EXECUTIVE_MODE SYS$SHARE DUA1:[MYLIB],SYS$SYSDEVICE:[SYSTEM.SYSLIB]
$ SET PROMPT="VAX> "
$ EXIT
```

(The second line makes `SYS$SHARE` a search list, so `RUN` finds
shareable images of your own on `DUA1:` as well as govax's `FTNRTL.EXE`.)

`SYS$MANAGER:SYLOGIN.COM` is the same kind of file, made once and yours
from then on: the system's login procedure, which STARTUP.COM names
`SYS$SYLOGIN`, as VMS's does, and which is the place for commands every
account should run when it logs in. govax's gives each account its
scratch directory.

#### Who owns the system's files

Everything on the system volume is owned by `[SYSTEM]` (`[1,4]`), as VMS's
system files are. Every file is (S:RWED,O:RWED,G:RE,W:RE) and every
directory (S:RWE,O:RWE,G:RE,W:RE): any account can read the files (and so
run SYLOGIN.COM, or assemble with the macro library), and only SYSTEM can
change, add to, or delete them. The page file is (S:RWED,O:RWED,G,W):
nobody else may read it.

```text
$ DELETE SYS$SYSTEM:FCALC.EXE;*
%DELETE-W-FILNOTDEL, error deleting SYS$SYSROOT:[SYSEXE]FCALC.EXE;1
-RMS-E-PRV, insufficient privilege or file protection violation
```

govax sets these when it makes the volume, and once on a volume an older
govax made. It records each one in `GOVAX$FILES.DAT`, and doesn't set it
again, so a protection you change with `SET SECURITY` stays; a new version
of a file takes its previous version's protection, as on VMS.

#### When govax is upgraded

Each start compares the volume's files with the ones built into govax,
using the list in `GOVAX$FILES.DAT`:

- A file that is missing is written again.
- A file you haven't changed, for which this govax has a newer copy, gets
  the new copy as a new version. The old one stays below it, so `PURGE`
  removes it, or a version number gets it back.
- A file you have changed (or rebuilt, as below) is left alone. If this
  govax has a newer copy of it, it says so, once for each new copy:

  ```text
  %MOUNT-I-SYSKEPT, DUA0:[SYSTEM.SYSMGR]STARTUP.COM was changed, govax's new version not installed
  ```

  To take govax's copy, delete or rename yours; the next start writes it.

Each file a start writes on a volume that was there already, and each
help library module it inserts, replaces, or removes, is a line in
`SYS$SYSROOT:[000000]GOVAX$UPDATE.LOG`, with the time. The log is made the first
time there is something to put in it, and added to at its end after that
(it never gets a new version); you can delete it, and a later start makes
it again:

```text
 8-NOV-2026 14:03:22  UPDATED   [SYSTEM.SYSLIB]FTNRTL.EXE
 8-NOV-2026 14:03:22  WRITTEN   [SYSTEM.SYSHLP.SOURCES.DEBUG]DEBUG.HLP
 8-NOV-2026 14:03:22  REPLACED  [SYSTEM.SYSHLP]HELPLIB.HLB(COPY)
```

A start with nothing to bring up to date writes nothing.

#### Rebuilding FTNRTL and the macro library

`SYS$SOURCES` holds the sources of `FTNRTL.EXE` and of the system macro
library, with a procedure to rebuild each:

```text
$ @SYS$SOURCES:BUILDFTN
FTNRTL.EXE built and installed in SYS$SHARE
$ @SYS$SOURCES:BUILDSTARLET
STARLET.MLB built and installed in SYS$LIBRARY
```

Each procedure assembles the sources (with `MACRO`, or `LIBRARY` for the
macro library) and installs the result as a new version in `SYS$SHARE` or
`SYS$LIBRARY`, which is then the one used: a program linked before runs
with the new FTNRTL, and the next `MACRO` uses the new library. Edit a
source first (`FTN_FORMAT.MAR`, say, or `STARLET.MAR` with a macro of
your own) and the build carries the change; built from govax's sources
unchanged, the macro library is byte for byte govax's own, but for its
date. To go back to govax's, delete the versions you made. The comments
in `BUILDFTN.COM` say how to add a module or an entry point.

[Appendix E](#appendix-e-customizing-the-system-from-source) says more,
with the help libraries and fcalc, and how to change the copies built into
govax itself.

The microkernel needs no build: STARTUP.COM assembles
`SYS$SOURCES:KERNEL.ASM` each time govax starts, so an edited kernel is
the one that boots at the next start.

#### Several sessions, and trouble

Only one govax session at a time can write the system volume. A second
session, started while the first is running, mounts it read-only:

```text
%MOUNT-I-SYSREADONLY, system volume /Users/me/.govax/govax-system.dsk is in use by another govax session; mounted read-only
%MOUNT-I-MOUNTED, GOVAXSYS mounted on _DUA0:
```

It brings nothing up to date and keeps no page file there; `SHOW MEMORY`
says why. `DISMOUNT` won't dismount the system volume.

If the volume can't be used (it can't be made or mounted, or its label
isn't `GOVAXSYS`), govax says why with `%MOUNT-W-NOSYSVOL` and starts
from its built-in files, as it does with `--system-file none`. To start
again with a fresh system volume, use `--system-initialize`: govax renames
the old container to `govax-system.dsk.old` (replacing an older one), so
anything you had on it can still be mounted and copied, and makes a new
one. (If another session is using the volume, it is left alone and
mounted read-only.)

```sh
govax --system-initialize
```

`--system-file FILE` and `--system-device DEV` choose another container
or device for one run, and the `vax.default.system.*` keys for every run
([System volume](#system-volume) in section 4's keys).

---

## 6. DCL command reference

This section describes every command the `$` prompt accepts, grouped
by purpose. For each, it gives the syntax and the qualifiers you're
likely to use; `HELP command` at the prompt has the complete list.

General rules, as in VMS's DCL:

- Verbs, qualifiers, and keywords can be abbreviated, as long as the
  abbreviation is unique: `DIREC/SIZ`, `SHO DEF`, `SH SYS`.
- Unquoted text is made uppercase; quoted text keeps its case and its
  blanks. `""` inside quotes is a quote.
- `!` starts a comment, outside quotes.
- A line ending in `-` continues on the next line, for which DCL prompts with
  an underscore (`_$ `).
- Qualifiers can go after the verb or after a parameter. A qualifier
  after a file name may apply to that file only (`/HOST`, `/LIBRARY`).
- Each command sets `$STATUS` (see [Statuses](#statuses-status-and-severity)).

### 6.1 Files and directories

#### DIRECTORY

```text
DIRECTORY [file-spec[,...]]   (or file-spec+file-spec)
    /SIZE[=USED|ALLOCATION|ALL]  /DATE  /OWNER  /PROTECTION  /SECURITY  /ACL
    /FILE  /FULL  /TOTAL  /VERSIONS=n  /[NO]HEADING  /[NO]TRAILING  /OUTPUT[=file]
```

Lists files on a volume, laid out as VMS lays them out. With no file
spec, every version of every file in the default directory. Wildcards `*`
and `%` work in every field, and `[...]` searches a directory tree.
`/SECURITY` shows each file's owner, protection, and access control list,
`/ACL` the list alone; a file you may neither read nor control is listed
with the reason in place of its details. `SHOW SECURITY file` shows the
same profile in VMS's report form (`SHOW ACL file`, its older form, the
list alone).

A list of specs is listed in order, as on VMS. Each spec takes the
device and directory of the one before it unless it gives its own (`[]`
is the default directory), and files found in the directory just
listed go under the same heading and total:

```text
$ DIRECTORY/SIZE DUA1:[WORK.DUNGEON]*.EXE,*.DAT

Directory DUA1:[WORK.DUNGEON]

DUNGEON.EXE;1            210
DUNGEON_V552.EXE;1       209
DINDX.DAT;1               26
DTEXT.DAT;1              462

Total of 4 files, 907 blocks.
```

```text
$ DIRECTORY/SIZE/DATE

Directory DUA1:[HELLO]

HELLO.EXE;1                5  20-OCT-2026 09:56:08.37
HELLO.LIS;1                8  20-OCT-2026 09:56:08.37
HELLO.MAP;1                8  20-OCT-2026 09:56:08.37
HELLO.MAR;1                1  20-OCT-2026 09:56:08.36
HELLO.OBJ;1                1  20-OCT-2026 09:56:08.36

Total of 5 files, 23 blocks.
```

#### TYPE

```text
TYPE [/PAGE] [/HOST] file-spec
```

Displays a file (one file; no wildcards that match several). Volume files
are shown record by record, whatever their record format; host files line
by line. `/PAGE` stops after each screenful. `TYPE SYS$INPUT` types the
lines that follow it in a command procedure. A file with FORTRAN carriage
control, as a FORTRAN program's formatted files have, shows each record's first
byte as its control and not as text, as VMS's TYPE does, so a record written
with no blank to spare loses its first letter. A file whose records have no
carriage control at all (its record attributes none, as CREATE/FDL makes one
with `CARRIAGE_CONTROL NONE`) shows them one after another on a line, as VMS's
TYPE does at a terminal, and the line is ended after the last.

#### EDIT

```text
EDIT [/HOST] file-spec
SET EDITOR [/COMMAND="host command"] [/SCRATCH="host directory"]
SHOW EDITOR
```

Edits a file with an editor on the host. VMS's EDT and TPU aren't part of
govax; instead, `EDIT` copies the file to a scratch directory as lines of text,
runs the editor on the copy, and makes what the editor wrote the file's next
version, with the same record format, record attributes, protection, and owner.
A name no file has, with no version, makes a new text file if the editor writes
one. With `/HOST`, or a name that is on the host's side, the host file is
replaced under the same rules. Every process waits while the editor runs.

```text
$ SET EDITOR/COMMAND="vim -n %file"
$ EDIT HELLO.FOR
%EDIT-S-CREATED, DUA1:[WORK]HELLO.FOR;2 created, 12 lines
```

The file is left alone if the editor doesn't write its copy (`:q!` in vi), which
`EDIT` reports with `%EDIT-I-NOCHANGE`, or if the editor ends with a failure status
(`:cq` in vi, or an editor that can't be run). Writing the file with no changes in
it (`:wq` in vi) still makes a new version, as VMS's editors do.

How a line becomes a record depends on the file:

| Record format | A line becomes |
| --- | --- |
| Fixed | A record filled out with blanks. The editor sees each record without the blanks at its end, so that a `FORTRAN` source doesn't show 80 columns of them. |
| Variable, stream | The record, as it is. |
| VFC | The record, after control bytes: those all the records had, or if they differed, the usual ones for the file, with `%EDIT-W-VFCCONTROL`. |

A line longer than a fixed record, or than a file's maximum record size, loses the
blanks at its end if that is enough. Otherwise there is no new version, and since
what you typed shouldn't be lost, the copy stays and the message says where:

```text
%EDIT-E-TOOLONG, line 2 is 83 characters long, too long for DUA1:[WORK]DATA.FIX;1, whose records hold 80; it is unchanged
-EDIT-I-KEPT, the edited text is in /tmp/govax-edit-1838201843/data.fix
```

The same happens if the editor writes its copy and then reports a failure. You
delete a copy kept this way when you're done with it.

A file that isn't lines of text is refused before the editor starts, with
`%EDIT-E-NOTTEXT`: a directory, a relative or indexed file, a file with undefined
records, or one whose records hold a null byte or a line feed, as an image's or an
object module's do. A file on a volume mounted read-only is refused too, with
`%EDIT-E-READONLY`.

`SET EDITOR` changes the configuration keys `vax.editor.command` and
`vax.editor.scratch`, which govax saves when it exits, so later sessions keep them.
`SHOW EDITOR` shows them. `/COMMAND` is split into words at blanks, quotes keeping
blanks in a word, and no shell runs it; `%file` in it stands for the file, and
without one the file goes last. Quote its value, since DCL makes text without quotes
uppercase. An empty value (`""`) goes back to the default. The editor gets a file in
a private directory under `/SCRATCH`, named in lowercase (`hello.for`), so that it
knows the file's type.

#### COPY

```text
COPY source[/HOST] destination[/HOST]
    /BINARY  /LOG  /QUIET  /VERBOSE  /TEST
    (to a volume only) /PROTECTION=(...)
    (volume to volume only) /[NO]CONTIGUOUS
    (to the host only) /CRLF  /LF  /TIME  /STREAM  /DIRS  /IGNORE
    (from the host only) /RECORD_FORMAT=format  /RECORD_SIZE=n
                         /CARRIAGE_CONTROL=kind  /CONTROL_FIELD_SIZE=n
```

Copies files between the host and a volume, or between volume locations
(see [Moving files](#moving-files-between-the-host-and-a-volume)). A
destination that's only a directory, or whose name is `*`, takes each
source file's name; a `*` type, or none, takes the source's type, and a
type given as nothing (`NOTYPE.`, `.;1`) is the null type. A wildcarded
source copies every match. A copy never replaces an existing version:
with no version in the destination, a copy between volume files has the
source's version, or the next if one as high is there, as VMS's COPY
does. A volume copy keeps the source's contiguity, and `/CONTIGUOUS` makes
the output one run of blocks, marked contiguous, failing at its open as on a
full volume when no free run is long enough. An indexed file
whose prolog RMS can't read isn't copied (`%COPY-E-OPENIN`, with RMS's
status). As VMS's COPY does, it says nothing of a file copied unless
`/LOG` is given; `/VERBOSE` also shows each, and `/QUIET`
none. A copy of a volume file is given its input's blocks as it's made, as
VMS's COPY makes it, so on a volume without room for them the copy fails at
once and leaves nothing:

```text
%COPY-E-OPENOUT, error opening DUA3:[000000]FILL6.DAT; as output
-RMS-F-FUL, device full (insufficient space for allocation)
%COPY-W-NOTCOPIED, DUA1:[ERR113]BIG.DAT;1 not copied
```

A volume that fills while some other output is written is
`%COPY-E-WRITEERR` naming the output, then `-RMS-F-FUL`; what was written so
far stays. A copy that works leaves `$STATUS` `%X00000001`, as VMS's does.

`/RECORD_FORMAT` is unqiue to govax with the three qualifiers that go with it,
named the same as in FDL's RECORD section. A Files-11 file's header says how its bytes
make records; a host file says nothing, so a copy from the host can be told what
file to make. Without `/BINARY` the host file is read as lines, each a record. With
`/BINARY` it is read as bytes.

| `/RECORD_FORMAT=` | Lines of text | With `/BINARY` |
| --- | --- | --- |
| `FIXED` | Each padded with blanks to `/RECORD_SIZE`, which is required; a longer line is an error | Cut every `/RECORD_SIZE` bytes, which is required; they must make whole records |
| `VARIABLE` | Each a record | Cut every `/RECORD_SIZE` bytes, which is required |
| `VFC` | Each a record, after `/CONTROL_FIELD_SIZE` control bytes (2 by default) | Not allowed |
| `STREAM`, `STREAM_LF`, `STREAM_CR` | Each ended with CR LF, LF, or CR | The bytes as they are |
| `UNDEFINED` | Not allowed | The bytes as they are |

`/RECORD_SIZE` is otherwise the longest record allowed. `/CARRIAGE_CONTROL` is
`CARRIAGE_RETURN`, `FORTRAN`, `NONE`, or for `VFC`, `PRINT`; it defaults to
`CARRIAGE_RETURN` for lines (`PRINT` for `VFC`, whose two control bytes then say a
line feed before the line and a carriage return after), and `NONE` with `/BINARY`.

```text
$ COPY "table"/HOST TABLE.DAT/BINARY/RECORD_FORMAT=FIXED/RECORD_SIZE=80
$ COPY "report.txt"/HOST REPORT.LIS/RECORD_FORMAT=VFC
```

#### CREATE

```text
CREATE [/LOG] [/OWNER_UIC=uic] [/PROTECTION=(...)] file-spec[/HOST]
CREATE/DIRECTORY [/LOG] [/OWNER_UIC=uic] [/PROTECTION=(...)]
                 [/VERSION_LIMIT=n] [/ALLOCATION=n] directory[,...]
CREATE/FDL=fdl-file [/LOG] [file-spec]
CREATE/NAME_TABLE [/PARENT_TABLE=table] [/PROTECTION=(...)] [/QUOTA=n]
                  table-name
```

`CREATE` makes a text file from what follows: at the terminal, the lines
you type up to Ctrl/Z; in a procedure, the data lines after it.

```text
$ CREATE SETUP.DAT
ITEM ONE
ITEM TWO
$ TYPE SETUP.DAT
```

A new file's protection is its previous version's, else what its
directory's default protection ACE gives, else your default protection
(`SHOW PROTECTION`); `/PROTECTION` changes only the categories it names,
on `CREATE` and on `COPY`'s output alike. `/OWNER_UIC` names the owner,
which only a process with privilege may make another's UIC.

`CREATE/DIRECTORY` makes a directory and any missing ones above it.
`CREATE/NAME_TABLE` makes a logical name table. A shareable table's
`/PROTECTION` gives each category read (R), write (W), create (C), and
delete (D) access; its name goes in `LNM$SYSTEM_DIRECTORY`, so making one
takes the system UIC category or `SYSPRV`.

`CREATE/FDL` makes an empty file from a description in the File
Definition Language: a sequential, relative, or indexed file, with its
record format, allocation, protection, dates, and an indexed file's keys
and areas. The FDL file's default type is `.FDL`. With no file named, its
`FILE NAME` names the file, and `FILE DEFAULT_NAME` supplies what a name
leaves out.

```text
$ CREATE PARTS.FDL
FILE
    ORGANIZATION indexed
RECORD
    SIZE 80
KEY 0
    SEG0_LENGTH 8
KEY 1
    SEG0_LENGTH 20
    SEG0_POSITION 8
$ CREATE/FDL=PARTS/LOG PARTS.IDX
%FDL-I-CREATED, DUA1:[000000]PARTS.IDX;1 created
$ OPEN/READ/WRITE F PARTS.IDX
$ WRITE F "NUT00001Hex nut"
$ READ/KEY=NUT00001 F R
$ CLOSE F
```

Sections and attributes may be abbreviated, in any case, and any section
may be left out. A statement is a line, or a part of one between
semicolons, and `!` starts a comment. A fault in a value, such as an unknown
keyword, a missing value, or a bad date, is a warning: the attribute keeps
its default and the file is still made. An unknown section or attribute,
keys or areas out of order, or a bad protection is an error, and no file is
made. Every message names its statement. What RMS refuses is RMS's message:

```text
$ CREATE/FDL=NOKEYS X.IDX
%FDL-F-CREATE, error creating DUA1:[000000]X.IDX;
-RMS-F-NPK, no primary key defined for indexed file
```

Indexed files are Prolog 3 only: `PROLOG 1` or `2`, or a primary key whose
segments overlap, is `RMS$_PLV`, where VMS makes a Prolog 1 file.

#### DELETE

```text
DELETE [/LOG] file-spec;version[,...]
```

Deletes volume files. A version is required (`;3`, `;*`, or `;` for the
newest), as on VMS; without one DELETE says `%DELETE-E-DELVER, explicit
version number or wild card required`. Several specifications, separated by commas, take
missing fields from the one before: `DELETE A.TXT;1,;2,B;1`.

#### PURGE

```text
PURGE [/KEEP=n] [/LOG] [file-spec]
```

Deletes all but the newest `n` versions (default 1) of each file, saying
nothing. `/LOG` names each file deleted in full, with its size, or says
`%PURGE-I-NOFILPURG, no files purged` when there was nothing to delete.
`/KEEP=0` is `%PURGE-F-BADVALUE, '0' is an invalid keyword value`. As in
VMS, DCL checks a file specification's directory brackets before PURGE or
COPY runs: `PURGE DCL[X.TXT` is `%DCL-W-DIRECT, invalid directory syntax`.

#### RENAME

```text
RENAME [/LOG] [/[NO]NEW_VERSION] input[,...] output
```

Renames or moves files within a volume. `*` in the output keeps that
field of each input's name: `RENAME *.TXT *.OLD`. Directories can be
moved too, with everything in them.

#### DUMP

```text
DUMP [/BLOCKS[=(START:n,END:n,COUNT:n)] | /RECORD[=(...)]] file-spec
```

Shows a volume file in hexadecimal and ASCII, a block or a record at a
time, as VMS's DUMP does.

#### DIFFERENCES

```text
DIFFERENCES [qualifiers] input1-filespec [input2-filespec[/CHANGE_BAR[=(c,[NO]NUMBER)]]]
```

Compares two files record by record and lists the records that differ, as VMS
7.1's DIFFERENCES does: the same sections, listings, counts, messages, and
statuses, held to a probe of 859 cases run on VMS (`testdata/dif116`). The
second file's missing parts are the first's, but for the version; with no second
file, the first is compared with its next lower version (`%DIF-F-NOLOWVER` when
there is none). Neither may have wildcards. Either may be a host file or a
volume file, of any record format: records are compared, not formats.

```text
$ DIFFERENCES "foo.txt" "foo.tst"
************
File foo.txt
    3   line 3
******
File foo.tst
    3   extra cat
    4   extra dog
    5   line 3
************

Number of difference sections found: 1
Number of difference records found: 2

DIFFERENCES /IGNORE=()/MERGED=1-
    foo.txt-
    foo.tst
```

A difference section ends where the files agree again for `/MATCH=n` records in
a row (3); `/WINDOW=n` limits how far the search for that place goes, and
`/MAXIMUM_DIFFERENCES=n` stops after n difference records. The default listing
is `/MERGED[=n]`, each section's records and n matching ones after them; the
others are `/SEPARATED[=(MASTER,REVISION)]`, `/PARALLEL[=n]` (side by side),
`/CHANGE_BAR` after a file (the whole file, changed records marked), and
`/MODE=(ASCII,HEXADECIMAL,OCTAL)` (hexadecimal and octal dumps of the records),
in any combination; `/SLP` instead writes an edit script for VMS's SLP editor
that turns the first file into the second:

```text
$ DIFFERENCES/SLP/OUTPUT=SYS$OUTPUT "foo.txt" "foo.tst"
-    2
extra cat
extra dog
/
```

`/IGNORE=(BLANK_LINES, CASE, COMMENTS, FORM_FEEDS, HEADER[=n], SPACING,
TRAILING_SPACES)` leaves things out of the comparison, and `EDITED`, `EXACT`, or
`PRETTY` says how the listing shows the records; `/COMMENT_DELIMITER` names the
comment characters, or takes the file type's (`!` for `.COM`, `;` for `.MAR`,
column 1's C and D for `.FOR`, and so on; `.F90`'s `!` is a feature unique to govax.

The listing goes to SYS$OUTPUT, or with `/OUTPUT[=file]` to a file (`name.DIF`
by default); at a terminal it is the terminal's width whatever `/WIDTH` says,
elsewhere `/WIDTH` or 132. `$STATUS` is `%X006C8009` when the files are the
same, `%X006C8013` when they differ, and `%X006C8018` (`%DIF-W-MAXDIF`) when
`/MAXIMUM_DIFFERENCES` stopped the comparison. VMS's paging qualifiers, `/PAGE`
and its companions, are left out. HELP DIFFERENCES has every qualifier.

#### EDIT/SUM

```text
EDIT/SUM [/OUTPUT[=file] | /NOOUTPUT] [/LISTING[=file]] [/[NO]HEADER]
         input-file/UPDATE[=(update-file[,...])]
```

Runs SUMSLP, VMS's batch editor: the input file is updated by the edit
commands in one or more update files, and the result is written as a new
file, the input and the update files unchanged. It does what VMS 7.1's
SUMSLP does, held to a probe of 422 cases in two rounds on VMS (`testdata/sum117`):
the same output, listing, messages, and statuses. `EDIT/SLP` is the same
command, under the name older VMS versions used (VMS 7.1's EDIT/SLP runs
another utility).

An update file is the script `DIFFERENCES/SLP` writes, or one written by
hand. A line starting with `-` is an edit: `-m,n` replaces input lines m to
n with the records that follow it (deletes them if none do), and `-m`
inserts the records that follow after line m (`-0` before line 1). `/` ends
the file. Any other line is a record to insert, and `<` before a line's
first character makes it an ordinary one (`</` is a record starting with
a slash). An edit may end with `,/text/`, an audit trail marking the lines
it inserts in the listing, and `;comment`. The line numbers are always
the input's, so several update files, each written against the same
input, are merged into one list and applied in one pass; where their
edits meet, the last file listed wins, with `%SUM-W-` warnings for edits
that clash or are out of order.

`DIFFERENCES/SLP` and `EDIT/SUM` together turn one file into another: the
script, then the input updated by it, then the comparison of the result
with the revision.

```text
$ DIFFERENCES/SLP MEMO.TXT MEMO2.TXT
$ TYPE MEMO.DIF
-    2,    4
The meeting is on Thursday, at ten.
Please bring the minutes.
We will discuss the budget.
And the new building.
/
$ EDIT/SUM/LISTING MEMO.TXT/UPDATE=MEMO.DIF
$ TYPE MEMO.LIS
                                                            25-NOV-2026 22:45:00    VAX-11 SUMSLP V01.00                Page    1
                                                            25-NOV-2026 22:45:00    DUA1:[WORK]MEMO.TXT;1

                      1 Dear committee,
                     .1 The meeting is on Thursday, at ten.
                     .2 Please bring the minutes.
                     .3 We will discuss the budget.
                     .4 And the new building.
-3                    5 Regards,
                      6 Pat
$ DIFFERENCES MEMO.TXT MEMO2.TXT
Number of difference sections found: 0
Number of difference records found: 0

DIFFERENCES /IGNORE=()/MERGED=1-
    DUA1:[WORK]MEMO.TXT;2-
    DUA1:[WORK]MEMO2.TXT;1
```

The listing shows each line of the result with the input's line number,
`.1`, `.2`, ... for inserted lines (and their audit trail, in the first 16
columns), and `-n` on the first line after n deleted ones. Its pages hold
57 lines each under two heading lines and a blank one, as SUMSLP's do.

`/UPDATE` follows the input file. With no value the update file is the
input's name with the type `.UPD`; each later file in the list takes its
device and directory from the one before. An update file that can't be
opened is reported (`%SUM-I-OPENIN`) and the others are applied.
`/UPDATE=SYS$INPUT` reads the update from the lines after the command in a
procedure. With no `/UPDATE` the input is copied, and listed, unchanged.
`/OUTPUT` names the result, by default a new version of the input;
`/NOOUTPUT` writes none. `/LISTING` names the listing, by default the
input's name with the type `.LIS` in the default directory. Either may be
`TT:` or `SYS$OUTPUT`, which shows it at the terminal. `/HEADER` writes the
result as VFC records, each with SUMSLP's 12-byte header: the input line's
number, the deletion count or an inserted line's place in its run, and the
audit trail's first 8 characters.

The result is always variable-length records with carriage return carriage
control, whatever the input's record format. An input record longer than 255
bytes stops the pass there (`%SUM-E-READERR`, RMS's RTB), the output and
listing holding what came before it. `$STATUS` is `%X10010001`, RMS's success
with its message inhibited, after a run that finished, warnings and all; or
the RMS status of the file that stopped it. HELP EDIT /SUM has every qualifier
and the edit commands. MACRO's `/UPDATE` runs the same editor on a source
before assembling it ([The MACRO command](#the-macro-command)).

#### CONVERT

```text
CONVERT [qualifiers] input[,...] output
```

Copies the records of up to 10 files, in turn, to one file, changing their
organization and format to the output's. `/FDL=file` makes the output from an
FDL file (see CREATE), and without it the output has the first input's
attributes, areas and keys too. An output with no type takes the first input's.
`/NOCREATE` uses an existing file, `/APPEND` adds to the end of a sequential
one, and `/MERGE` inserts into an indexed one by key. The output is a volume
file; an input may be a host file, each line a record, which is how an indexed
file gets its first records from outside govax.

An indexed output is sorted by its primary key (`/NOSORT` if the input's in order
already) and loaded fast by building its indexes directly, each bucket filled to its
key's fill size (`/FILL_BUCKETS` fills them whole). `/NOFAST_LOAD` loads it by
RMS's `$PUT`. `/KEY=n` reads an indexed input in the order of key n.

A record that can't go in is an exception: a message, and CONVERT goes on, its
status still success. `/EXCEPTIONS_FILE[=file]` copies such records to a file
(type `.EXC`) or, with no file, shows them, and `/EXIT` ends at the first.

```text
$ CONVERT/FDL=PARTS/EXCEPTIONS_FILE=BAD/STATISTICS PARTS.TXT PARTS.IDX
%CONVERT-I-DUP, duplicate key encountered
%CONVERT-I-RSK, record shorter than primary key

 CONVERT Statistics
Number of Files Processed:         1
Total Records Processed:           4	Buffered I/O Count: 	       0
Total Exception Records:           2	Direct I/O Count: 	       0
Total Valid Records:               2	Page Faults: 		       0
Elapsed Time:          0 00:00:00.00	CPU Time:          0 00:00:00.00
$ TYPE BAD.EXC
NUT00001Wing nut
SHORT
```

The exceptions are `DUP` (a duplicate key), `RSK` (shorter than the primary key),
`RTL` (too long), `RTS` (too short for fixed records), `SEQ` (out of order under
`/NOSORT`), and `VFC` (too short to fill the fixed control). `/TRUNCATE` cuts long
records, `/PAD[=c]` fills short fixed ones (`c` a character, or `%Dn`, `%On`, or
`%Xn`), and `/FIXED_CONTROL` moves a VFC record's fixed control to or from the data
rather than dropping it. `/READ_CHECK`, `/WRITE_CHECK`, and `/WORK_FILES` are
accepted and do nothing. `/STATISTICS`'s I/O counts and page faults are 0, as
govax doesn't count them for a utility. `/PROLOG=1` or `2` is `RMS$_PLV`:
govax's indexed files are Prolog 3.

#### ANALYZE/RMS_FILE

```text
ANALYZE/RMS_FILE [/CHECK | /STATISTICS | /SUMMARY | /FDL] [/[NO]OUTPUT[=file]] file[,...]
```

Describes files of any organization in VMS's words and page layout, reading their
blocks directly so that a damaged file can be described. With a wildcard or a list,
each file has its own report.

- `/CHECK`, the default, walks an indexed file's every key: index levels from the root
  down, then the data chain. Each thing wrong is a `***` line where it's found, and
  what can't be gone on from is `Unrecoverable error encountered in structure of
  file.`, with the keys not reached left out.
- `/STATISTICS` is the same with each key's figures: index levels, bucket fills,
  compression, record counts, and the file's overall space efficiency.
- `/SUMMARY` describes the file without walking it, so it finds no damage.
- `/FDL` writes an FDL file, by default `name.FDL`, which `CREATE/FDL` and `CONVERT/FDL`
  can use. Its `ANALYSIS_OF_KEY` sections are `/STATISTICS`'s figures.

With no `/OUTPUT`, a report goes to SYS$OUTPUT, with `/FDL` to its file. `/OUTPUT=file`
takes the default name `ANALYZE.ANL`, `/NOOUTPUT` writes no report, and each of those,
but for `/SUMMARY` and `/FDL`, also shows a message with the count of errors. `$STATUS`
is the first error's, if there is one. Prolog 1 and 2 files stop at their fixed prolog,
govax reading Prolog 3 alone. `/INTERACTIVE` and `/RU_JOURNAL` aren't there. A file on
the host takes `/HOST` and is described as a sequential file.

```text
$ ANALYZE/RMS_FILE/STATISTICS/OUTPUT=SYS$OUTPUT PARTS.IDX
...
STATISTICS FOR KEY #0

	Number of Index Levels:                 1
	Count of Level 1 Records:               1
	Mean Length of Index Entry:            10
	Count of Index Blocks:                  2
	Mean Index Bucket Fill:                 2%
	Mean Index Entry Compression:          50%

	Count of Data Records:                  3
	Mean Length of Data Record:            17
	Count of Data Blocks:                   2
	Mean Data Bucket Fill:                 11%
	Mean Data Key Compression:            -25%
	Mean Data Record Compression:         -33%

	Overall Space Efficiency:               1%


The analysis uncovered NO errors.
%ANLRMS-I-ERRORS, <DUA5:[WORK]PARTS.IDX;1> 0 errors
```

(Three short records are a poor case for compression, whose overhead outweighs what
it saves: the negative figures say so.)

#### BACKUP

```text
BACKUP/LIST[=file] [/FULL] save-set/SAVE_SET          list a save set
BACKUP [/LOG] save-set/SAVE_SET output-spec           restore files
BACKUP/COMPARE [/LOG] save-set/SAVE_SET file-spec     compare
BACKUP [/LOG] file-spec[,...] save-set/SAVE_SET       save files
```

Works with VMS BACKUP save sets, as VMS V7.1's BACKUP does: the save
sets govax writes are laid out as that VMS lays them out, and VMS reads
them. A save set can be a file on a mounted volume (VMS keeps one as
fixed-length records the size of its block) or a host file holding the
same bytes, such as one fetched from a VAX by binary FTP. Image,
physical, and incremental operations and tapes aren't supported.

Which specifier has `/SAVE_SET` says what BACKUP does: a save set as
input restores (or, with `/COMPARE`, compares); as output, saves. As in
VMS, *where* a qualifier stands matters. After `BACKUP` it's a command
qualifier (`/LIST`, `/FULL`, `/LOG`, `/COMPARE`). After the input
specifier it's about the input: `/SELECT`, `/EXCLUDE`, `/CRC` for a save
set, or `/SINCE`, `/BEFORE`, `/BY_OWNER`, `/EXCLUDE` for the files being
saved. After the output specifier it's about the output: `/BLOCK_SIZE`,
`/GROUP_SIZE`, `/CRC`, `/COMMENT`, `/PROTECTION` for a new save set, or `/NEW_VERSION`,
`/OVERLAY`, `/REPLACE`, `/BY_OWNER` for restored files. `HELP BACKUP`
lists them all.

**Saving.** A save goes through each directory in order, every version
of each file unless the specifier names one, and with `[dir...]` into
each subdirectory:

```text
$ SET DEFAULT [WORK]
$ BACKUP/LOG [.PROJ...]*.* PROJ.BCK/SAVE_SET
%BACKUP-S-COPIED, copied DUA1:[WORK.PROJ]DOC.DIR;1
%BACKUP-S-COPIED, copied DUA1:[WORK.PROJ.DOC]README.TXT;1
%BACKUP-S-COPIED, copied DUA1:[WORK.PROJ]NOTES.TXT;2
%BACKUP-S-COPIED, copied DUA1:[WORK.PROJ]NOTES.TXT;1
```

A quoted host path (or `/HOST`) writes the save set to the host. Here
it also has 8192-byte blocks and a CRC in each block, and `;0` saves
only each file's newest version:

```text
$ BACKUP/LOG [.PROJ...]*.TXT;0 "./proj.bck"/SAVE_SET/CRC/BLOCK_SIZE=8192
```

**Listing.** `/LIST` shows the save set's summary and its files, each
with its size in blocks and its creation date; `/FULL` shows each file's
dates, owner, protection, and record attributes, as DIRECTORY/FULL does.
`/LIST=file` writes the listing to a file.

```text
$ BACKUP/LIST PROJ.BCK/SAVE_SET
Listing of save set(s)

Save set:          PROJ.BCK
Written by:        SYSTEM
UIC:               [000001,000004]
Date:              20-OCT-2026 19:36:08.20
Command:           BACKUP/LOG [.PROJ...]*.* PROJ.BCK/SAVE_SET
Operating system:  OpenVMS VAX version V7.3
BACKUP version:    V6.2
Written on:        _GOVAX$DUA1:
Block size:        32256
Group size:        10
Buffer count:      8

[WORK.PROJ]DOC.DIR;1                                        1  20-OCT-2026 19:36
[WORK.PROJ.DOC]README.TXT;1                                 1  20-OCT-2026 19:36
[WORK.PROJ]NOTES.TXT;2                                      1  20-OCT-2026 19:36
[WORK.PROJ]NOTES.TXT;1                                      1  20-OCT-2026 19:36

Total of 4 files, 4 blocks
End of save set
```

As in VMS V7.1, a listing shows every file in the save set; `/SELECT`
and `/EXCLUDE` don't shorten it.

**Restoring.** The output specifier names where the files go:
`[*...]` puts each file back in the directory it was saved from;
`[dir...]` puts them in a tree under `[dir]`; `[dir]` puts them all in
that one directory. Under `[dir...]` a file keeps its whole directory
(`[WORK.PROJ]NOTES.TXT` goes to `[dir.WORK.PROJ]`), unless `/SELECT`
names a tree, in which case the part its `...` matched is kept:

```text
$ BACKUP/LOG PROJ.BCK/SAVE_SET/SELECT=[WORK.PROJ...] [RESTORED...]
%BACKUP-S-CREDIR, created directory DUA1:[RESTORED.DOC]
%BACKUP-S-CREATED, created DUA1:[RESTORED.DOC]README.TXT;1
%BACKUP-S-CREATED, created DUA1:[RESTORED]NOTES.TXT;2
%BACKUP-S-CREATED, created DUA1:[RESTORED]NOTES.TXT;1
```

A restored file keeps its version and every saved attribute: record
format, dates, revision count, owner (with `/BY_OWNER=ORIGINAL` after the
output specifier; by default you own it), protection, characteristics,
version limit, allocation, and access control list. Missing directories
are made. A file that already exists isn't restored unless the output
specifier has `/NEW_VERSION` (restore it as the next version),
`/OVERLAY` (write over it in place), or `/REPLACE` (delete it and
restore it again):

```text
$ BACKUP PROJ.BCK/SAVE_SET/SELECT=[...]NOTES.TXT;1 [*...]
%BACKUP-E-OPENOUT, error opening DUA1:[WORK.PROJ]NOTES.TXT;1 as output
-RMS-E-FEX, file already exists, not superseded
%BACKUP-W-NOFILES, no files selected from DUA1:[WORK]PROJ.BCK;
$ BACKUP PROJ.BCK/SAVE_SET/SELECT=[...]NOTES.TXT;1 [*...]/NEW_VERSION/LOG
%BACKUP-S-CREATED, created DUA1:[WORK.PROJ]NOTES.TXT;3
```

A host directory can be the output too (`"out"`, or `"out/..."` for a
tree); its files are written as COPY writes them to the host, with
their versions in their names:

```text
$ BACKUP PROJ.BCK/SAVE_SET/SELECT=[WORK.PROJ...] "out/..."/LOG
%BACKUP-S-CREDIR, created directory out/DOC
%BACKUP-S-CREATED, created out/DOC/README.TXT;1
%BACKUP-S-CREATED, created out/NOTES.TXT;2
%BACKUP-S-CREATED, created out/NOTES.TXT;1
```

**Comparing.** `/COMPARE` reads each file in the save set and the file
it would be restored to, the output specifier's rules deciding which,
and reports only a difference or a missing file (with `/LOG`, each file
compared too). After `out/DOC/README.TXT;1` was deleted and a line added
to `out/NOTES.TXT;2`:

```text
$ BACKUP/COMPARE PROJ.BCK/SAVE_SET/SELECT=[WORK.PROJ...] "out/..."
%BACKUP-E-OPENIN, error opening out/DOC/README.TXT;1 as input
-RMS-E-FNF, file not found
%BACKUP-E-VERIFYERR, verification error for block 1 of out/NOTES.TXT;2
```

**Damaged save sets.** Every save set block carries a checksum of its
header, and with `/CRC` (on the output specifier, when saving) a CRC of
its data. Every ten blocks (`/GROUP_SIZE`) come with a redundancy
block, from which BACKUP rebuilds one damaged block of the group as VMS
does. A block's header is always checked; its data CRC only when the
input specifier has `/CRC`, as in VMS V7.1, whose default is `/NOCRC`.
A file the save set holds only part of (one cut short, say) is restored
with zeros for the blocks missing, and a VBNMISSING message.

#### SET SECURITY, SET ACL, SET FILE, and SET PROTECTION

```text
SET SECURITY [/OWNER=uic] [/PROTECTION=(code)] [/ACL[=(ace[,...])]]
             [/AFTER=(ace)] [/DELETE[=ALL]] [/REPLACE=(ace[,...])]
             [/LIKE=NAME=file] [/DEFAULT] [/BY_OWNER=uic] [/EXCLUDE=(...)] file
SET ACL /ACL=(ace[,...]) file                 ! SET SECURITY/ACL's older form
SET FILE /OWNER_UIC[=uic] /PROTECTION[=(code)] file
SET PROTECTION[=(code)] file
SET PROTECTION[=(code)]/DEFAULT
```

Change a file's owner, protection code, and ACL ([File
protection](#file-protection) in section 5). A protection code names the
categories it changes; the others keep what they had. An ACE is
`(IDENTIFIER=id[+id...][,OPTIONS=...][,ACCESS=...])`,
`(DEFAULT_PROTECTION,code)`, `(CREATOR,ACCESS=...)`, or an alarm or
audit entry, written as `SHOW SECURITY` writes them. Changing a profile
needs control access; giving a file another owner needs a system UIC,
SYSPRV, BYPASS, or for an owner in your group GRPPRV. `HELP SET
SECURITY` has every qualifier.

With `/CLASS=QUEUE` the object is a batch queue. Its code's letters are
R (read: see the queue's security and jobs), S (submit), M (manage the
queue and every job in it; M implies the others), and D (delete: change
or delete a job), and an ACE's access words READ, SUBMIT, MANAGE,
DELETE, and CONTROL. The code's R and D reach only your own jobs; an
ACE's reach every job in the queue. Changing a queue's profile needs
control access or OPER, which gives every access to every queue.

#### SHOW SECURITY, SHOW ACL, and SHOW PROTECTION

```text
SHOW SECURITY [/CLASS=FILE|VOLUME|LOGICAL_NAME_TABLE|QUEUE] object
SHOW ACL file
SHOW PROTECTION
```

Show a file's owner, protection, and ACL in VMS's layout (needing read
or control access), a volume's or a logical name table's owner and
protection, a batch queue's owner, protection, and ACL (needing read or
control access to the queue, or OPER), the ACL alone, and the process's default protection for new
files. A shareable logical name table's protection is checked: writing a
name in it takes write access (the system UIC category and SYSPRV have
the system's), or SYSNAM for the system table and GRPNAM for your
group's; reading one, or seeing its profile, read access.

#### SET DEFAULT and SHOW DEFAULT

```text
SET DEFAULT [device:][directory]
SHOW DEFAULT
```

Sets and shows the default device and directory. Omitted parts are kept
from the current default; `[.SUB]` and `[-]` are relative. A logical name
that's concealed, or gives only a device, becomes the default device as
it stands. One that gives a directory as well sets both, and can't have
another directory after it. A concealed rooted name is the default device
with its root, and `[-]` stops there; a root that isn't concealed is
refused. SHOW DEFAULT says so when the default
directory doesn't exist:

```text
$ SET DEFAULT DUA1:[NOSUCH]
$ SHOW DEFAULT
  DUA1:[NOSUCH]
%DCL-I-INVDEF, DUA1:[NOSUCH] does not exist
```

The default is always on a mounted volume: a host directory can't be
one. A host path is refused, and a host file is named by its own path
(`"./prog.mar"`) or with `/HOST` instead:

```text
$ SET DEFAULT "/Users/me/src"
%VAX-E-HOSTDEF, /Users/me/src is a host directory; the default must be on a mounted volume (name host files with a path such as "./name", or /HOST)
```

With no default device at all, which happens only when govax runs with
no system volume (`--system-file none`) and no work volume, bare names
are host files in the directory govax was started in, and SHOW DEFAULT
says so:

```text
$ SHOW DEFAULT
  No default volume: names without a device or
  directory are host files in /Users/me/project
```

### 6.2 Volumes and devices

#### INITIALIZE/CONTAINER

```text
INITIALIZE/CONTAINER "file" [label] [/DEVICE=type | /SIZE=blocks] [/CLUSTER=n]
                     [/HEADERS=n] [/MAXIMUM_FILES=n] [/DIRECTORIES=n]
                     [/EXTENSION=n]
```

Creates a new, empty ODS-2 volume in a host file. It isn't mounted; use
`MOUNT`. `/HEADERS` makes the index file with room for that many files,
`/MAXIMUM_FILES` is the most files the volume can ever hold, `/DIRECTORIES`
makes the MFD with room for that many entries, and `/EXTENSION` is the
volume's default extension quantity, as VMS's INITIALIZE has them. The MFD
and the index file grow by themselves when they must, the index file as VMS
7.1's does: by 15% of the headers `/MAXIMUM_FILES` still allows, or by the
longest free run of blocks if that's less, each growth a retrieval pointer
in its one header. There is no extension header: when that header's map is
full, no more files can be made (`-SYSTEM-W-HEADERFULL` under the utility's
message). On a volume whose free space is in small pieces that can come
long before the volume is full, so a volume that will hold many files
should have headers for them from the start. Writing over a container that already exists needs the `VOLPRO`
privilege, and with `vax.host.sysprv` on any container needs `SYSPRV`
([Who may use host files](#who-may-use-host-files)).

#### MOUNT and DISMOUNT

```text
MOUNT [/NOWRITE] [/NOLOG] device "file"
MOUNT [/NOWRITE] [/NOLOG] MDcu: [label]
DISMOUNT device
```

`MOUNT` attaches a container to a device (creating the device if it's
new). With no file it asks for one (`_Container file:`) at the terminal;
in a procedure the file is required. For a RAM disk (`MDA0:`), the second
parameter is the volume's label, and there is no file ([RAM
disks](#ram-disks)). A controller with no unit number, `MOUNT DUA "file"`, picks that
controller's first unit with nothing mounted on it, and the
`%MOUNT-I-MOUNTED` message names it. A mounted volume is known to every
process, as VMS's `MOUNT/SYSTEM` makes it, so `MOUNT` and `DISMOUNT` need
the `SYSNAM` privilege; with `vax.host.sysprv` on, `MOUNT` of a container
file needs `SYSPRV` too. `DISMOUNT` writes pending changes
and detaches it; it refuses a volume with files open (a process still
using them, say), and the system volume:

```text
$ DISMOUNT DUA0:
%DISM-W-CANNOTDMT, DUA0: cannot be dismounted
%DISM-W-SYSDISK, device is the system volume
```

#### SHOW DEVICES

```text
SHOW DEVICES [/FULL] [name]
```

Lists devices, or those whose names begin with `name`.

#### DEFINE/DEVICE

```text
DEFINE/DEVICE [/NOLOG] MDc[u] [/MAXBLOCK=blocks] [/CLUSTER=n] [/VOLNAME=label]
```

Defines a pseudodevice and its characteristics (`/DEVCLASS`, `/DEVTYPE`,
`/DEVCHAR`, ...). STARTUP.COM uses it for the terminal and null device.
An `MD` name makes a RAM disk ([RAM disks](#ram-disks)), which needs
`CMKRNL`; the console says which unit it made unless you give `/NOLOG`.

### 6.3 Logical names

```text
DEFINE [/PROCESS|/JOB|/GROUP|/SYSTEM|/TABLE=t] [/USER_MODE|/SUPERVISOR_MODE|/EXECUTIVE_MODE]
       [/TRANSLATION_ATTRIBUTES=(CONCEALED,TERMINAL)] [/[NO]LOG] name value[,...]
ASSIGN [same qualifiers] value[,...] name
DEASSIGN [/table qualifiers] [/mode] name
DEASSIGN/ALL [/table qualifiers]
SHOW LOGICAL [/table qualifiers] [/FULL] [/STRUCTURE] [name[,...]]
SHOW TRANSLATION [/TABLE=t] name
CREATE/NAME_TABLE [/PARENT_TABLE=t] [/PROTECTION=(...)] [/QUOTA=n] [/mode] table
```

These follow VMS exactly. The default table is the process table, and
the default mode supervisor. The job table is shared by the console's
process and its subprocesses. A user-mode process name is deleted when
the next image exits: one you `RUN`, or a command VMS runs as an image, as it
does `MACRO`, `LINK`, and `TYPE`, though not `DEFINE` or `SHOW TRANSLATION`.
A shareable table (the system and group tables among them) is written by
its protection, which lets the system UIC category in, or past it with
`SYSNAM` for the system table, `GRPNAM` for the group table, or `SYSPRV`;
otherwise `DEFINE` and `DEASSIGN` say `%SYSTEM-F-NOPRIV`. Without `SYSNAM`,
`/EXECUTIVE_MODE` quietly makes a supervisor-mode name. `SHOW LOGICAL`
passes over a table you may not read with `%SYSTEM-W-IVLOGTAB`.
`SHOW LOGICAL` follows a name through each level of translation:

```text
$ DEFINE MYDISK WORK4
$ DEFINE/SYSTEM WORK4 $255$DUA17:
$ SHOW LOGICAL MYDISK
   "MYDISK" = "WORK4" (LNM$PROCESS_TABLE)
1  "WORK4" = "$255$DUA17:" (LNM$SYSTEM_TABLE)
```

### 6.4 Symbols

```text
name = expression        name == expression      (local, global)
name := string           name :== string
SHOW SYMBOL [/LOCAL|/GLOBAL] [/ALL] [name]
DELETE/SYMBOL [/LOCAL|/GLOBAL] [/ALL] [name]
```

DCL symbols hold integers and strings; section 7 describes them.

```text
$ SD :== SET DEFAULT
$ FO*RTH :== $DUA1:[TOOLS]FORTH.EXE
$ N = 42
$ SHOW SYMBOL *
  N = 42   Hex = 0000002A  Octal = 00000000052
  $SEVERITY == "1"
  $STATUS == "%X00030001"
  FO*RTH == "$DUA1:[TOOLS]FORTH.EXE"
  SD == "SET DEFAULT"
```

Local symbols are listed first, then global ones.

### 6.5 Program development

These commands are described fully in their own sections:

| Command | Section |
| --- | --- |
| `FORTRAN source[,...] [qualifiers]` | [FORTRAN](#fortran), below |
| `MACRO source [qualifiers]` | [8. Programming in MACRO-32](#8-programming-in-macro-32) |
| `LINK file[,...] [qualifiers]` | [9. The linker](#9-the-linker) |
| `LIBRARY library [input[,...]] [qualifiers]` | [10. The librarian](#10-the-librarian) |
| `ANALYZE/OBJECT` and `ANALYZE/IMAGE` | [Analyzing objects and images](#analyzing-objects-and-images) |
| `ANALYZE/RMS_FILE` | [ANALYZE/RMS_FILE](#analyzerms_file), with the file commands |

#### FORTRAN

```text
FORTRAN source[,...][/HOST]  /MACRO[=file] | /NOMACRO
    /[NO]EXTEND_SOURCE  /[NO]D_LINES  /CONTINUATIONS=n  /[NO]I4
    /[NO]G_FLOATING  /ALIGN[=value] | /NOALIGN  /[NO]OPTIMIZE
    /LIST[=file] | /NOLIST  /SHOW[=(keyword,...)] | /NOSHOW
    /[NO]CROSS_REFERENCE  /CHECK[=(keyword,...)] | /NOCHECK
    /WARNINGS[=(keyword,...)] | /NOWARNINGS  /STANDARD[=(keyword,...)] | /NOSTANDARD
    /DEBUG[=(keyword,...)] | /NODEBUG  /OBJECT[=file] | /NOOBJECT  /[NO]F77  /[NO]RECURSIVE
    /[NO]F90  /SOURCE_FORM=FREE|FIXED  /MODULE=directory  /MODULE_PATH=(directory,...)
```

Compiles VAX FORTRAN V5.0 source files (type `.FOR` by default, or `.F90` when there
is no `.FOR` file, [section 14.13](#1413-fortran-90)) into MACRO-32
source files, which MACRO assembles and LINK links. It compiles the whole language
but DICTIONARY, which draws the message below ([section 14.7](#147-differences-from-vax-fortran)). The MACRO file holds every source line as a comment,
with its number, before the instructions it became. Sources and the MACRO file follow MACRO's
rules for a source and its object: the MACRO file has the source's name
with the type `MAR`, in the default directory ([Where a utility's output goes](#where-a-utilitys-output-goes)), unless `/MACRO=` names another;
`/NOMACRO` writes none. Names joined by `+` are one compilation, to one MACRO file named for
the first, and one followed by `/LIBRARY` is a text library for its `INCLUDE` statements. `/EXTEND_SOURCE` lets fixed-format statements
run to column 132, `/D_LINES` compiles the lines with a `D` in column 1,
`/CONTINUATIONS=n` allows a statement n continuation lines (0 to 99;
19 by default), `/NOI4` makes INTEGER and LOGICAL with no length 2
bytes rather than 4, and `/G_FLOATING` makes REAL\*8 G_floating rather
than D_floating, `/ALIGN` lays out structures and common blocks on
natural boundaries rather than packed ([section 14.3](#143-the-fortran-command)), and `/OPTIMIZE`, the default, runs the optimizer's passes, which the MACRO file's header names ([section 14.9](#149-what-optimize-does)); `/NOOPTIMIZE` leaves them out. `/LIST` writes a listing and `/SHOW` says what it holds; `/CHECK` adds run-time checks, `/WARNINGS` and `/STANDARD` say what to report, `/DEBUG` what MACRO writes for the debugger, `/OBJECT` runs MACRO too, `/NOF77` reads a program as FORTRAN-66, and `/RECURSIVE` makes every subprogram recursive ([section 14.3](#143-the-fortran-command)). A `.F90` file is in Fortran 90's free source form, any other in fixed form, unless `/SOURCE_FORM` says which; `/F90`, the default for free form, takes Fortran 90's reading where it and VAX FORTRAN read the same text differently ([section 14.13](#1413-fortran-90)). `INCLUDE 'file'` reads a file (type `.FOR` by default)
found relative to the file that includes it, in its host directory or on
its volume's device and directory, and `INCLUDE '(module)'` a text library's module. The compiler's messages show the line
and column:

```text
%FORT-E-NOTIMPL, the DICTIONARY statement is not implemented yet
  at line 7 of DUA1:[WORK]PROG.FOR;1
        DICTIONARY 'X'
  ------^
```

After an error no MACRO file is written, and the command fails with
`DCL-E-FORERRORS`; after warnings the file is written and `$STATUS` is a
warning. [Chapter 14](#14-programming-in-fortran) describes the
compiler, its source forms, the MACRO file, and FTNRTL, the run-time
library programs link against.

### 6.6 Running programs and processes

#### RUN

```text
RUN [/DEBUG | /NODEBUG] [/NOEXECUTE] image[/HOST]
```

Runs an image (default type `.EXE`). `/DEBUG` runs it under the debugger;
`/NODEBUG` runs an image linked `/DEBUG` without it; `/NOEXECUTE` loads it
without running it. `$STATUS` is the image's exit status. See
[11. Running programs](#11-running-programs).

#### Foreign commands and MCR

```text
symbol :== $image-file
symbol [text]
MCR image [text]
```

A symbol whose value starts with `$` is a foreign command: typing it runs
the image, which reads the rest of the line with `LIB$GET_FOREIGN`. `MCR`
does the same without a symbol.

```text
$ ECHO :== $DUA1:[TOOLS]ECHO.EXE
$ ECHO one   two "Three"
ONE TWO "Three"
```

#### FCALC, a calculator

```text
FCALC [line]
```

fcalc is a scientific calculator, a Fortran 90 program govax ships on the
system volume as `SYS$SYSTEM:FCALC.EXE`; the supplied `SYLOGIN.COM` defines
`FCALC` as a foreign command for it. Every value is complex, or a vector or
matrix of complex values; it has the functions of a scientific calculator,
functions you define (recursive ones too), and commands that solve
equations (SOLVE), integrate (INTEGRATE), differentiate (DIFF), find a
polynomial's roots (ROOTS), and show values in columns (TABLE) and as a
graph of characters (PLOT). SAVE and LOAD keep a session in a file of
fcalc's own commands, `@file` runs any such file, and LOG keeps a
transcript. With a line, fcalc runs it and ends; without one, it reads lines
at its prompt until EXIT or end of file.

```text
$ FCALC 2^10 + 1
1025
$ FCALC
fcalc> f(x) = x^3 - 2*x - 5
f(x) = x^3 - 2*x - 5
fcalc> solve f(x) for x from 2
x = 2.09455148154
fcalc> integrate exp(-x^2) for x from 0 to 3
0.88620734826
fcalc> exit
$
```

`HELP FCALC` describes it, a topic for each function group and command, and
inside fcalc `HELP` shows the same text (it calls `LBR$OUTPUT_HELP` on
`SYS$HELP:HELPLIB.HLB`). Its 16 source files are in
`SYS$SYSROOT:[SYSHLP.EXAMPLES.FCALC]`, commented for a reader learning
Fortran 90 and numerical programming, with `BUILDFCALC.COM`, which compiles,
assembles, and links them (`@SYS$SYSROOT:[SYSHLP.EXAMPLES.FCALC]BUILDFCALC
INSTALL` also copies the image to `SYS$SYSTEM`). [14.13](#1413-fortran-90)
describes fcalc as a program, and [Appendix E](#appendix-e-customizing-the-system-from-source)
how to change it.

#### SPAWN, ATTACH, and LOGOUT

```text
SPAWN [/NOWAIT] [/INPUT=file] [/OUTPUT=file] [/PROCESS=name]
      [/PROMPT=string] [/NOSYMBOLS] [/NOLOGICAL_NAMES] [command]
SPAWN/HOST [/NOWAIT] [/INPUT=file] [/OUTPUT=file] [/SYMBOLS]
      [/LOGICAL_NAMES] command
ATTACH process-name | ATTACH/IDENTIFICATION=pid
LOGOUT [/BRIEF | /FULL]
```

`SPAWN` creates a subprocess running DCL, with copies of your symbols and
process logical names, and your default directory. With a command, it
runs that command and logs out; without one, it reads commands from its
input (you get a `$ ` prompt) until `LOGOUT`. Unless `/NOWAIT`, your
process waits for it, and the terminal is the subprocess's meanwhile.
Its `/INPUT` and `/OUTPUT` (a file, `NL:`, a mailbox, or the terminal)
are its own process-permanent files, so its DCL, its images, and its
`WRITE SYS$OUTPUT` all write one log, in order; your `OPEN` files are not
passed to it.
`SPAWN`'s status is the subprocess's final status.

```text
$ SPAWN DIRECTORY/SIZE
%DCL-S-SPAWNED, process SYSTEM_1 spawned
%DCL-S-ATTACHED, terminal now attached to process SYSTEM_1

Directory DUA1:[HELLO]
...
%DCL-S-RETURNED, control returned to process SYSTEM
$ SPAWN/NOWAIT @NIGHTLY
```

A `/NOWAIT` subprocess runs alongside you: between your commands, while
you type, and while your programs run. What it writes appears above the
line you're typing. Commands that work on the machine itself (`DEBUG`,
`INITIALIZE/MEMORY`, `INITIALIZE/VAX`, `SAVE`, `LOAD`, ...) aren't available in a
subprocess (`%VAX-E-NOTSUBPROC`).

`SPAWN/HOST` is a feature unqiue to govax. It runs the command as a program on the host with
exec, and makes no subprocess. The command is split at blanks, quotes
keeping a word together, with no shell: write `SPAWN/HOST sh -c "ls | wc -l"`
for a shell's features, and quote a first word starting with `/`, or DCL
reads it as a qualifier. `SPAWN` waits while the machine stands still and
the program has the terminal. With `/NOWAIT` it runs alongside, with no input
but `/INPUT`; DCL shows what it writes between commands and at the prompt,
and it ends with govax. `/INPUT` and `/OUTPUT` are its standard input and
output, a host file or a volume file. Only if given, `/SYMBOLS` and
`/LOGICAL_NAMES` add `GOVAX_SYM_name` and `GOVAX_LOG_name` to its
environment for each symbol and process logical name, a `$` in the name
becoming `_`: `PARTS$DATA` is `GOVAX_LOG_PARTS_DATA`. A failure is
`%VAX-E-HOSTCMD`. With `vax.host.sysprv` on, `SPAWN/HOST` needs
`SYSPRV` ([Who may use host files](#who-may-use-host-files)).

`ATTACH` gives the terminal to another process of your job that's
waiting for it. `LOGOUT` (or `LO`) ends a subprocess's DCL; in the
console's own process it ends govax. It writes a line saying the process
logged out, and with `/FULL` the process's accounting information after
it (I/O counts, page faults, peak working set and page file sizes, CPU
and elapsed time). `/BRIEF`, the line alone, is the default for an
interactive process and for the console's own; a batch job's log ends
with the full report, "job terminated" in place of "logged out".

#### STOP

```text
STOP [process-name] [/IDENTIFICATION=pid] [/IMAGE] [/EXIT[=mode] | /NOEXIT]
```

With a process, deletes it (and its subprocesses), or with `/IMAGE` ends
only the image it's running. Without one, in a command procedure, ends
every procedure and returns to the prompt. The console's own process
(PID `00000301`) can't be stopped. Stopping another process needs GROUP
for one in your group and WORLD for any other (`%SYSTEM-F-NOPRIV`), and a
process name is looked for only in your own group.

#### SHOW SYSTEM and SHOW PROCESS

```text
SHOW SYSTEM
SHOW PROCESS [process-name] [/IDENTIFICATION=pid] [/PRIVILEGES] [/RIGHTS] [/QUOTAS]
```

List the processes, with their states, priorities, CPU time, and page
use, and show one process's details. `SHOW SYSTEM` lists every process to
everyone, as VMS's does; showing another process needs GROUP or WORLD, as
for `STOP`, and `F$GETJPI` and `F$PID` follow the same rule (`F$PID`
passes over a process you may not see).

`/PRIVILEGES` (below, with SET PROCESS), `/RIGHTS`, and `/QUOTAS` show
something else after the report's heading. `/RIGHTS` is the identifiers
the process holds: those its login gave it (INTERACTIVE and LOCAL) and
those its UIC holds in the rights database (AUTHORIZE's
GRANT/IDENTIFIER). `/QUOTAS` is the account name and what is left of each
quota, laid out as VMS 7.1's:

```text
$ SHOW PROCESS/QUOTAS

16-NOV-2026 10:12:40.11   User: UAF95            Process ID:   00000301
                          Node: SIMVAX           Process name: "UAF95"

Process Quotas:
 Account name: GOVAX
 CPU limit:                      Infinite  Direct I/O limit:        40
 Buffered I/O byte count quota:     32768  Buffered I/O limit:      40
 Timer queue entry quota:              40  Open file quota:        300
 Paging file quota:                 32768  Subprocess quota:         2
 Default page fault cluster:           32  AST quota:               40
 Enqueue quota:                       200  Shared file limit:        0
 Max detached processes:                0  Max active jobs:          0
```

govax charges the AST, enqueue, paging file (with paging on), and
subprocess quotas, so those show what is left; the others it records but
doesn't charge, and they show the whole limit. VMS also lists "System
rights" (its `SYS$NODE_` identifier) after the process's, which govax
doesn't have.

#### SET PROCESS

```text
SET PROCESS/PRIVILEGES=(privilege[,...])     ! NOname turns one off
SET PROCESS [process-name] [/IDENTIFICATION=pid] [/PRIORITY=n] [/SUSPEND] [/RESUME]
SHOW PROCESS/PRIVILEGES
```

`/PRIVILEGES` turns your own process's privileges on and off (`ALL`,
`NOALL`). SYSTEM is authorized for every one; turning off BYPASS, SYSPRV,
GRPPRV, and READALL makes file protection apply to it. The other
qualifiers change a process's priority, or suspend or resume it, yours
by default. Another process needs GROUP or WORLD (`%SET-E-NOTSET, error
modifying 00000130` and `-SYSTEM-F-NOPRIV`), and a priority above your
base needs ALTPRI. Section 11's [Privileges](#privileges) has the whole
story.

#### INSTALL

```text
INSTALL ADD file [/PRIVILEGED=(privilege[,...])] [/OPEN] [/SHARED] [/HEADER_RESIDENT] ...
INSTALL LIST [file] [/FULL]
INSTALL REMOVE file
```

Keeps the known file list: an image installed `/PRIVILEGED` runs with
those privileges, whoever runs it. ADD and REMOVE need CMKRNL. See
[Privileges](#privileges) and `HELP INSTALL`.

#### SET TERMINAL

```text
SET TERMINAL [device] [/WIDTH=n] [/PAGE=n] [/DEVICE_TYPE=type] [/[NO]PERMANENT] [/[NO]characteristic ...]
```

Changes the terminal's characteristics as programs see them
(`IO$_SENSEMODE`, `F$GETDVI`, `SHOW DEVICES/FULL`), not the host's
window. `/PERMANENT` needs LOG_IO or PHY_IO. `HELP SET TERMINAL` lists
the characteristics.

#### WAIT

```text
WAIT delta-time                  ! WAIT 00:00:05
```

Waits; other processes run meanwhile. Ctrl/C or Ctrl/Y ends the wait.

### 6.7 Batch queues

A *batch job* is one or more command procedures run without a terminal:
you `SUBMIT` them to a *batch queue*, and when the job's time comes and
the queue has room it runs as a detached process logged in to your
account, its output going to a log file. You can go on working, end your
session, or log in as someone else; the job runs meanwhile, and you can
wait for it, look at it, change it, or delete it.

```text
START/QUEUE/MANAGER                       STOP/QUEUE/MANAGER
INITIALIZE/QUEUE/BATCH [/START] [/JOB_LIMIT=n] [/BASE_PRIORITY=n]
      [/OWNER_UIC=uic] [/PROTECTION=code] [/RETAIN[=ERROR]]
      [/CPUDEFAULT=t] [/CPUMAXIMUM=t] [/WSDEFAULT=n] ... queue
START/QUEUE queue                         SET QUEUE [attributes] queue
STOP/QUEUE [/NEXT | /RESET] queue         DELETE/QUEUE queue
SHOW QUEUE [/FULL] [/ALL] [/BATCH] [queue]
SUBMIT [/QUEUE=queue] [/AFTER=time] [/HOLD] [/PARAMETERS=(p1,...)]
      [/NAME=name] [/LOG_FILE=file | /NOLOG_FILE] [/NOPRINTER]
      [/USER=username] [/RESTART] [/RETAIN=...] [/NOTIFY] ... file[,...]
SHOW ENTRY [n]                            SET ENTRY [qualifiers] n
DELETE/ENTRY=n [queue]                    STOP/QUEUE/ENTRY=n queue
SYNCHRONIZE [name] [/ENTRY=n] [/QUEUE=queue]
SET RESTART_VALUE=string                  (in a job)
```

#### The queue manager and the queue database

The queues and their jobs are kept in the *queue database*, a host file
(`vax.queue.file`, `~/.govax/qman.json` unless you set it), so they last
from one govax session to the next, as VMS's last across reboots.
`START/QUEUE/MANAGER` (OPER and SYSNAM) starts the *queue manager*, the
part of govax that decides which job runs when; once started, it starts
again with every session, after STARTUP.COM, until `STOP/QUEUE/MANAGER`.
Only one govax session at a time runs the manager: a second session
started on the same database can show the queues, but anything that
changes them is `%JBC-E-QMANNOTSTARTED` there.

On VMS the queue manager and the job controller are processes of their
own; in govax they are Go code in the session, which is why `SHOW SYSTEM`
lists no `QUEUE_MANAGER` or `JOB_CONTROL`.

A queue is made once, with `INITIALIZE/QUEUE/BATCH` (OPER), and
started with `START/QUEUE` (or `/START` as it's made). A site normally
starts the queue manager and its queues in SYSTARTUP_VMS.COM: the one
govax makes has a block for that, commented out, which starts the manager
and makes and starts `SYS$BATCH`, the queue `SUBMIT` uses by default. A
queue's `/JOB_LIMIT` (1 unless set) is how many of its jobs run at once,
its `/BASE_PRIORITY` its jobs' priority, and its `/CPUDEFAULT`,
`/CPUMAXIMUM`, and `/WSDEFAULT`, `/WSQUOTA`, `/WSEXTENT` their CPU limits
and working sets. `SET QUEUE` changes them. `STOP/QUEUE` *pauses* a
queue (its jobs suspended until `START/QUEUE`); `/NEXT` stops it after
the jobs running end, and `/RESET` at once, ending them. A queue must be
stopped that way before `DELETE/QUEUE`.

#### Submitting a job

```text
$ START/QUEUE/MANAGER
$ INITIALIZE/QUEUE/BATCH/JOB_LIMIT=2/START SYS$BATCH
$ SUBMIT/PARAMETERS=(ALPHA,"two words") BUILD
Job BUILD (queue SYS$BATCH, entry 1) started on SYS$BATCH
$ SUBMIT/AFTER=TOMORROW/HOLD/NAME=NIGHTLY BUILD
Job NIGHTLY (queue SYS$BATCH, entry 2) holding
$ SHOW QUEUE SYS$BATCH
Batch queue SYS$BATCH, idle, on GOVAX::

  Entry  Jobname         Username             Status
  -----  -------         --------             ------
      2  NIGHTLY         SYSTEM               Holding
$ SYNCHRONIZE/ENTRY=1
$ SHOW SYMBOL $STATUS
  $STATUS == "%X10010001"
$ TYPE SYS$LOGIN:BUILD.LOG
Building ALPHA and two words
  P2 = "two words"
Mode: BATCH
  SYSTEM       job terminated at 16-NOV-2026 20:23:10.68

  Accounting information:
  Buffered I/O count:               0         Peak working set size:       7
  Direct I/O count:                 1         Peak page file size:         0
  Page faults:                      1         Mounted volumes:             0
  Charged CPU time:           0 00:00:00.01   Elapsed time:     0 00:00:00.01
```

`BUILD.COM` here is three lines: `WRITE SYS$OUTPUT "Building ", P1, " and ", P2`,
`SHOW SYMBOL P2`, and `WRITE SYS$OUTPUT "Mode: ", F$MODE()`. The first job ran at once and
was gone by the time `SHOW QUEUE` looked; `SYNCHRONIZE` waited for it (here it had already
ended) and made its final status `$STATUS`, so a procedure can act on how a job ended.

A job's parts:

- **The files.** `SUBMIT` takes one or more procedures, run in order as
  one job; the job holds each by its file ID, so a later version doesn't
  take its place. `/PARAMETERS` gives them P1 to P8.
- **When.** At once if the queue is started and has room; `/AFTER=time`
  not before then (`TOMORROW` is the next midnight); `/HOLD` not until
  `SET ENTRY/RELEASE` (which also lets a job go before its `/AFTER` time).
  Jobs wait in order of `/PRIORITY`, then of submission.
- **Who.** The job logs in to your account, with its privileges, quotas,
  and login procedures (SYS$SYLOGIN, then the account's LOGIN.COM), as a
  detached process named `BATCH_n`. It holds the rights identifier BATCH,
  and `F$MODE()` is `BATCH` in it. `/USER` runs it as another account
  (CMKRNL).
- **The log.** By default `SYS$LOGIN:name.LOG` of the account it runs
  as, a new version each run, ending with LOGOUT's accounting report;
  `/LOG_FILE` names another, `/NOLOG_FILE` none. govax has no print queues,
  so the log is never printed and `/NOPRINTER` changes nothing.
- **The end.** A file ending with an error or severe status ends the job,
  with that status. `/NOTIFY` writes a line at your terminal when the job
  ends; `/RETAIN=ERROR` (or `/RETAIN=ALWAYS`) keeps it in the queue after
  it ends, where `SHOW QUEUE` shows its status, until `DELETE/ENTRY`.

`SHOW ENTRY` lists your jobs; `SHOW QUEUE/FULL/ALL` every job and its
options. `SET ENTRY` changes a job that isn't running (holds, releases,
times, parameters, name, priority, log); `DELETE/ENTRY` deletes a job,
ending it if it runs, as `STOP/QUEUE/ENTRY` does. `SUBMIT` defines
`$ENTRY` as the new job's entry number, and `F$GETQUI` lets a procedure
look at queues and jobs as `$GETQUI` lets a program ([Lexical
functions](#lexical-functions)).

#### When govax stops: restarting jobs

A job still running when you end govax can't go on, since its process
goes with the session. govax asks first, at a terminal:

```text
$ LOGOUT
%VAX-W-JOBSEXECUTING, 1 batch job executing; ending govax ends it
End them and exit? (Y or N) [N]: Y
%VAX-I-JOBSENDED, batch jobs requeued to restart: 1; ended (queue reset): 0
```

A job submitted `/RESTART` is put back in its queue and runs again when
the next session starts the queue; any other ends with
`%JBC-F-QUERESET`. A restarted job begins again with the file it was in,
with `$RESTART` true and `BATCH$RESTART` the value it last gave `SET
RESTART_VALUE`, so a procedure of several steps can go on at the step it
had reached:

```text
$ IF $RESTART THEN GOTO 'BATCH$RESTART'
$ @STEP1
$ SET RESTART_VALUE=STEP2
$ STEP2:
$ @STEP2
```

`STOP/QUEUE/REQUEUE/ENTRY=n` does the same to one job while govax runs.

#### Who may do what

A queue is a protected object, like a file, with an owner (`/OWNER_UIC`,
`[SYSTEM]` by default), a protection code (`/PROTECTION`, by default
`(S:M,O:D,G:R,W:S)`), and an ACL. Its access types are **R**ead (see its
jobs), **S**ubmit, **M**anage (start, stop, change, or delete the queue,
and any job in it), and **D**elete (change or delete a job; through the
owner category, one's own). So by default anyone may submit to a queue,
and change or delete their own jobs; only its manager may do more, and
another user's job shows as `no privilege` in `SHOW QUEUE`. OPER gives
every access to every queue. `SET SECURITY/CLASS=QUEUE` changes a
queue's profile ([SET SECURITY](#set-security-set-acl-set-file-and-set-protection)).
For example, a queue only group 200 may use:

```text
$ INITIALIZE/QUEUE/BATCH/OWNER_UIC=[200,0]/PROTECTION=(S:M,O:M,G:S,W)/START GROUP200_BATCH
```

and a user of another group then gets

```text
$ SUBMIT/QUEUE=GROUP200_BATCH HELLO
%SUBMIT-F-CREJOB, error creating job
-JBC-E-NOPRIV, insufficient privilege or queue protection violation
```

`HELP SUBMIT`, `HELP START /QUEUE`, `HELP INITIALIZE /QUEUE`, and the
others have every qualifier. A program uses the queues through
`$SNDJBC` and `$GETQUI` (Appendix A), with `$SJCDEF` and `$QUIDEF` in
MACRO-32 or FORTRAN.

### 6.8 Command procedure control

These are described in [section 7](#7-command-procedures-and-the-dcl-language).

| Command | Purpose |
| --- | --- |
| `@file [p1 ... p8]` | Run a command procedure. |
| `EXIT [status]` | End the procedure (or at the console prompt, end govax). |
| `IF expr THEN command`, `IF`/`THEN`/`ELSE`/`ENDIF` | Conditional commands and blocks. |
| `GOTO label` | Jump to a label. |
| `GOSUB label`, `RETURN [status]` | Call a subroutine in the same procedure. |
| `CALL label [p1 ... p8]`, `SUBROUTINE`, `ENDSUBROUTINE` | Call a subroutine at a new command level. |
| `ON condition THEN command` | Choose what happens when a command fails, or on Ctrl/Y. |
| `SET [NO]ON` | Turn status checking off and on. |
| `CONTINUE` | Resume after Ctrl/Y; otherwise do nothing. |
| `STOP` | End every procedure. |
| `DECK`, `EOD` | Data lines that start with `$`. |
| `OPEN`, `CLOSE`, `READ`, `WRITE`, `INQUIRE` | File and terminal I/O. |
| `SET VERIFY`, `SET PREFIX` | Show a procedure's lines as they run. |
| `SET CONTROL=Y`, `SET NOCONTROL=Y` | Turn Ctrl/Y on and off. |
| `LOGOUT` | End govax, even from inside a procedure, saying so (`/FULL`: with accounting). |

### 6.9 Information

| Command | Shows |
| --- | --- |
| `SHOW DEFAULT` | The default device and directory. |
| `SHOW DEVICES` | The devices. |
| `SHOW LOGICAL`, `SHOW TRANSLATION` | Logical names. |
| `SHOW SYMBOL` | DCL symbols. |
| `SHOW SYSTEM`, `SHOW PROCESS` | Processes. |
| `SHOW MEMORY [/FILES [/FULL]]` | Physical memory, the address regions, and with paging on the page lists, faults, and page file. |
| `SHOW WORKING_SET` | The process's working set limit, quota, and extent. |
| `SHOW VERSION` | The microkernel's version. |
| `SHOW TIME`, `SHOW DAYTIME` | The system's date and time, to the second. |
| `SHOW RADIX` | The console's numeric radix. |
| `SHOW DEBUG` | The debugging switches. |
| `HELP [topic ...]` | The built-in help text, or with `/LIBRARY=` a help library's, as VMS's HELP shows it (`/[NO]PROMPT`, `/[NO]INSTRUCTIONS`, `/[NO]LIBLIST`, `/[NO]LIBRARY`, `/[NO]USERLIBRARY`, `/[NO]OUTPUT`, `/[NO]PAGE`). |

### 6.10 The machine and the console

These commands work on the emulated machine itself, rather than on VMS
objects. Most of them are used by STARTUP.COM; you need them only to
change how the machine is set up.

| Command | Purpose |
| --- | --- |
| `INITIALIZE/VAX pages` | Set physical memory to `pages` 512-byte pages, clearing the machine. The count is in the console's radix, hexadecimal by default: write `^D16384` for decimal. |
| `INITIALIZE/MEMORY [/P0=n] [/P1=n] [/S0=n] [/KSP=n] [/ESP=n] [/SSP=n] [/ISP=n] [/[NO]PAGING]` | Build page tables for the address regions, and turn memory management on (section 13). |
| `DEBUG` | Start the debugger on the machine as it is (section 12). |
| `SET WORKING_SET [/LIMIT=n] [/QUOTA=n] [/EXTENT=n]` | Change your process's working set values. |
| `SET QUANTUM n` | Instructions between clock ticks in instruction-count mode. |
| `SET RADIX DECIMAL\|HEXADECIMAL` | The console's radix for `PRINT` and machine expressions (hexadecimal unless set). |
| `SET PROMPT="text"` | Change the prompt (and save it in the configuration). |
| `SET DEBUG [NO]switch` | govax's internal tracing switches. |
| `PRINT item[,...]` | Print quoted text and machine expressions, numbers in the console's radix (`PRINT "Base: ", 200+10`). A name is a DCL symbol's value first, if it's an integer or a string holding a number (`COUNT = 5`, then `PRINT COUNT+1`), then the machine's symbol. For DCL string values use `WRITE SYS$OUTPUT`. |
| `TIME command` | Run a command and say how long it took. |

The console's string pool is the
debugger's to show (`SHOW STRING_POOL`) and empty (`CANCEL STRINGS`).

---

## 7. Command procedures and the DCL language

govax's command interpreter is DCL, and command procedures work as they
do on VMS. This section is a complete guide to the language as govax
implements it. If you already write DCL procedures, skim the headings
and read [Differences from VMS DCL](#differences-from-vms-dcl).

### Running a procedure

```text
@file-spec[/OUTPUT=file] [p1 [p2 ... p8]]
```

The file's type defaults to `.COM`. It may be on a volume or the host
(quote a host name: `@"build.com"`). The procedure runs at a new
*command level*, one deeper than the one that ran it; the terminal is
level 0, and procedures may nest 32 deep. `/OUTPUT` sends its output to
a file (`NL:` discards it). A volume file is made when the procedure
starts, a print file written a line at a time, so the procedure's own
DIRECTORY lists it.

As on VMS, the procedure and its `/OUTPUT` file are process-permanent
files: while it runs, `SYS$INPUT` names the procedure (an image it runs
reads the data lines after the command, by `LIB$GET_INPUT` or RMS) and
`SYS$OUTPUT` the `/OUTPUT` file (an image's output goes there too).
`SYS$ERROR` is still the terminal, so an image's error messages, which
go to both, are also shown at the terminal, as are DCL's.

Up to eight parameters become the local symbols `P1` to `P8` (those not
given are `""`). Unquoted parameters are made uppercase; quotes keep
blanks and case, and `""` passes an empty one:

```text
$ @SETUP "Test Run" fast
```

gives `P1` the value `Test Run` and `P2` the value `FAST`.

### The lines of a procedure

| Line | Meaning |
| --- | --- |
| `$ command` | A command. Blanks after the `$` are ignored. |
| `$! text` | A comment. `!` also starts a comment after a command. |
| `$ label:` or `$ label: command` | A label, for `GOTO`, `GOSUB`, and `CALL`. |
| `... -` | A line ending in `-` continues on the next line, which has no `$`. |
| a line without `$` | **Data**, for whatever reads the procedure's input (see [Data lines](#data-lines-and-sysinput)). |

### Symbols

A symbol holds an integer or a string.

```text
$ COUNT = 0                      ! local integer
$ NAME = "Ada"                   ! local string
$ TOTAL == COUNT + 1             ! global (==)
$ GREETING := Hello there        ! string assignment, := (value uppercased: HELLO THERE)
$ MSG :== "Mixed Case kept"      ! global string assignment
$ SD :== SET DEFAULT             ! a symbol as a command abbreviation
$ FO*RTH :== $DUA1:[TOOLS]FORTH.EXE   ! foreign command; FO, FOR, FORT, FORTH all work
```

- `=` and `==` take an *expression* (below). `:=` and `:==` take the rest
  of the line as a string: unquoted text is uppercased and its blanks
  compressed, quoted text is kept.
- **Local** symbols (`=`, `:=`) belong to their command level and go
  when the procedure ends. A procedure sees the local symbols of the
  levels that ran it. **Global** symbols (`==`, `:==`) last until you
  delete them. A local symbol hides a global one of the same name.
- A `*` in the name marks the shortest abbreviation that still means it.
- When the first word of a command is a symbol, its value replaces it.
  So a symbol can rename or abbreviate a command, and a value starting
  with `$` makes a foreign command (the image runs with the rest of the
  line as its command text).
- `SHOW SYMBOL` displays symbols; `DELETE/SYMBOL` deletes them.

### Expressions

The value of an `=` or `==` assignment, and the condition of an `IF`, is
an expression.

**Operands:**

| Operand | Examples |
| --- | --- |
| integers (32-bit, wrapping) | `13`, `-5`, `%X1F` (hex), `%O17` (octal), `%D10` |
| strings | `"in quotes"`, with `""` for a quote |
| symbols | `COUNT`, `P1` |
| lexical functions | `F$LENGTH(NAME)` |

**Operators**, from first done to last (parentheses group):

| Operators | Meaning |
| --- | --- |
| `+` `-` (unary) | sign |
| `*` `/` | multiply, divide (integer) |
| `+` `-` | add, subtract; on strings, concatenate and remove the first occurrence |
| `.EQ.` `.NE.` `.LT.` `.LE.` `.GT.` `.GE.` | compare integers |
| `.EQS.` `.NES.` `.LTS.` `.LES.` `.GTS.` `.GES.` | compare strings |
| `.NOT.` | bitwise not |
| `.AND.` | bitwise and |
| `.OR.` | bitwise or |

A comparison is 1 when true and 0 when false. **A value is true when it
is odd**: an odd integer, a string that holds an odd number, or a string
that starts with `T` or `Y` (either case). Where an integer is wanted, a
string holding a number is that number, and any other string is 0 (or 1
if it starts with T or Y). Where a string is wanted, an integer becomes
its decimal digits.

```text
$ BALANCE = 142 * 14
$ WEEKEND = "Saturday, " + "Sunday"
$ BIG = COUNT .GT. 10 .AND. NAME .EQS. "TOTAL"
$ SHORT = "ABCDEF" - "CD"            ! "ABEF"
```

### Symbol substitution

Anywhere in a command, a symbol's name between apostrophes is replaced by
its value before DCL reads the command:

```text
$ FILE = "REPORT.LIS"
$ TYPE 'FILE'
$ @NEXT 'P1' 'P2'
$ COPY 'NAME'.MAR [BACKUP]         ! the closing apostrophe may be left off at a word's end
```

Inside quotes, use two apostrophes before the name and one after:

```text
$ WRITE SYS$OUTPUT "Creating ''NAME'.DAT"
```

A lexical function can be substituted too: `'F$LENGTH(X)'`. An undefined
symbol is replaced by nothing. Substitution happens first, so a symbol can
supply any part of a command, the verb included; and a value that itself
contains `'NAME'` is substituted again.

`&NAME` is a second kind of substitution, done later, after the command
is uppercased: the value keeps its case and stays a single parameter even
with blanks in it. It's useful for passing a value through unchanged:

```text
$ COUNT = 1
$ TYPE &P'COUNT'                   ! 'COUNT' first, giving &P1, then P1's value
```

Data lines and debugger commands are never substituted.

### Statuses: $STATUS and $SEVERITY

Every command ends with a VMS condition value, which DCL keeps in the
global symbol `$STATUS`, with its severity (the low three bits) in
`$SEVERITY`:

| Severity | Meaning |
| --- | --- |
| 0 | warning |
| 1 | success |
| 2 | error |
| 3 | informational |
| 4 | severe (fatal) error |

So `$STATUS` is odd (true) after a command that succeeded:

```text
$ COPY 'P1' SAVE.DAT
$ IF .NOT. $STATUS THEN WRITE SYS$OUTPUT "The copy failed"
```

After `RUN`, `$STATUS` is the image's exit status (its `R0` at exit, or
what it passed to `$EXIT`); after `@`, the procedure's status. Bit 28
(`%X10000000`) set means the message has already been shown. `SHOW
SYMBOL`, `IF`, `GOTO`, and `CONTINUE` leave `$STATUS` as it was, so you
can test the status of the command before them. `F$MESSAGE($STATUS)`
gives the message text.

### Error handling: ON and SET NOON

By default, a procedure ends when one of its commands fails with an
error or a severe error; a warning doesn't end it. An error also ends
the procedures that ran this one. `ON` changes that:

```text
ON WARNING THEN command          ! act on warnings, errors, and severe errors
ON ERROR THEN command            ! act on errors and severe errors
ON SEVERE_ERROR THEN command     ! act on severe errors only
ON CONTROL_Y THEN command        ! act on Ctrl/Y
```

The command runs in place of the default action (usually `EXIT`,
`CONTINUE`, or `GOTO` a cleanup label), once: after it, the default is
back until the next `ON`. (`ON CONTROL_Y` lasts until it's changed.)
Each command level has its own setting. `SET NOON` turns checking off
entirely; `$STATUS` is still set. `SET ON` turns it back on.

```text
$ ON ERROR THEN GOTO CLEAN_UP
$ ON WARNING THEN CONTINUE
```

`EXIT status` ends a procedure with a status of your choosing, which
becomes `$STATUS` in the level that ran it; a failure status's message is
shown there unless bit 28 says it was shown already.

### IF, THEN, ELSE, ENDIF

```text
$ IF expression THEN [$] command

$ IF expression
$ THEN
$     commands
$ [ELSE
$     commands]
$ ENDIF
```

The single-line form runs one command when the expression is true. In
the block form, `THEN` must be the command right after the `IF`. Blocks
nest up to 15 deep. The commands of the branch not taken are skipped
without being read, so their symbols aren't substituted.

```text
$ IF P1 .EQS. "" THEN INQUIRE P1 "File name"
$ IF F$SEARCH(P1) .EQS. ""
$ THEN
$     WRITE SYS$OUTPUT "No such file: ", P1
$     EXIT 1
$ ELSE
$     TYPE 'P1'
$ ENDIF
```

### GOTO and labels

```text
$ COUNT = 0
$ LOOP:
$   COUNT = COUNT + 1
$   WRITE SYS$OUTPUT "Pass ", COUNT
$   IF COUNT .LT. 3 THEN GOTO LOOP
```

A label is a name and a colon at the start of a command line. `GOTO`
goes to the label it has passed most recently, or else searches forward.
A label inside an `IF` block or a subroutine that the `GOTO` isn't in
can't be reached. A missing label is `%DCL-W-USGOTO`, and ends the
procedure.

### Subroutines: GOSUB and CALL

`GOSUB` calls a subroutine in the same procedure at the *same* command
level; it sees the procedure's local symbols. `RETURN` comes back:

```text
$ GOSUB SHOW_COUNT
$ EXIT
$ SHOW_COUNT:
$   WRITE SYS$OUTPUT "Count is ", COUNT
$   RETURN
```

`CALL` runs a subroutine at a *new* command level, as `@` runs a file:
it gets its own `P1` to `P8`, its own local symbols and labels, and its
own `ON` setting. The subroutine is the lines between `label: SUBROUTINE`
and `ENDSUBROUTINE`, which are skipped when the procedure runs through
them:

```text
$ CALL GREET "Hello there" Ada
$ EXIT
$ GREET: SUBROUTINE
$     WRITE SYS$OUTPUT P1, ", ", P2
$ ENDSUBROUTINE
```

`CALL/OUTPUT=file` sends the subroutine's output to a file. `RETURN
status` and `EXIT status` set the status returned.

### Data lines and SYS$INPUT

A line without a `$` is data. A program a procedure runs reads them as
its input (`SYS$INPUT`), whether it reads with `LIB$GET_INPUT`, RMS
`$GET`, or a terminal `$QIO`. The program reaches end of file at the next
`$` line. `TYPE SYS$INPUT` and `CREATE` read data lines the same way, and
so do the debugger and the interactive assembler when a procedure starts
them:

```text
$ RUN GREET
Ada Lovelace
$ CREATE NOTES.TXT
First line
Second line
$ TYPE NOTES.TXT
```

Data nothing reads is skipped after an image, with a `%DCL-W-SKPDAT`
warning.

To give a program data lines that start with `$`, put them between
`DECK` and `EOD`:

```text
$ TYPE SYS$INPUT
$ DECK
$ This line starts with a dollar sign, and is typed.
$ EOD
```

`DECK/DOLLARS=string` ends the data at a line starting with `string`
instead.

### File I/O: OPEN, READ, WRITE, CLOSE, INQUIRE

```text
OPEN [/READ] [/WRITE] [/APPEND] [/SHARE[=READ|WRITE]] [/ERROR=label] logical-name file
READ [/END_OF_FILE=label] [/ERROR=label] [/PROMPT=string]
     [/KEY=string] [/INDEX=n] [/MATCH=EQ|GE|GT] [/DELETE] [/NOLOCK] logical-name symbol
WRITE [/ERROR=label] [/UPDATE] [/SYMBOL] logical-name expression[,...]
CLOSE [/ERROR=label] logical-name
INQUIRE [/LOCAL|/GLOBAL] [/[NO]PUNCTUATION] symbol [prompt]
```

`OPEN` opens a file (default type `.DAT`) and defines a process logical
name for it. `/READ` (the default) reads an existing file; `/WRITE` makes
a new version; `/APPEND` adds to the end; `/READ/WRITE` reads and
updates. `READ` reads a record into a symbol, keeping its case and
blanks. `WRITE` writes one record made of its expressions' values.
`CLOSE` closes the file. A file stays open until it's closed, even after
the procedure ends. As on VMS, the file is a process-permanent file: a
program that opens the logical name (`$OPEN` or `$CREATE`) reads or
writes the same file, at the same place, as `READ` and `WRITE` do.

`SYS$INPUT`, `SYS$OUTPUT`, `SYS$ERROR`, and `SYS$COMMAND` need no `OPEN`.
`READ SYS$COMMAND` and `INQUIRE` read the terminal, even inside a
procedure.

```text
$ OPEN IN NAMES.DAT
$ LOOP:
$   READ/END_OF_FILE=DONE IN NAME
$   WRITE SYS$OUTPUT "Hello, ", NAME
$   GOTO LOOP
$ DONE:
$ CLOSE IN
$
$ OPEN/WRITE OUT RESULTS.DAT
$ WRITE OUT "Count is ", COUNT
$ CLOSE OUT
$
$ INQUIRE ANSWER "Continue (Y/N)"
$ IF .NOT. ANSWER THEN EXIT
```

`/END_OF_FILE`, `/ERROR`, and the `OPEN` and `CLOSE` `/ERROR` labels
branch without a message and without taking the `ON` action.

An indexed file is read in the order of a key: the primary key at
first, then whichever key a keyed `READ` last used. `/KEY=string` reads
the record with that key (a shorter string matches the key's first
characters), `/MATCH=GE` or `GT` the first equal-or-next or next one in
the key's own order, and `/INDEX=n` chooses the key, 0 being the
primary; it stays the file's until another `/INDEX`. `/DELETE` deletes
the record read. `WRITE` puts a record wherever its keys say, in any
order (after `OPEN/APPEND`, the first must come after the file's last
record), and `WRITE/UPDATE` may change a record's length, but not its
primary key. On a file opened `/SHARE=WRITE`, `READ` locks the record
it reads until the next operation on the file, and `/NOLOCK` reads one
without locking it, even if another stream has it locked. `CREATE/FDL`
makes an indexed file (see CREATE), as does a program (`$CREATE` with
XABKEYs), `CONVERT` loads one, and `ANALYZE/RMS_FILE` checks one.

### Lexical functions

A lexical function returns an integer or a string. Use it in an
expression, or between apostrophes. Arguments are expressions separated
by commas; an optional argument may be left out, keeping its comma. A
function with no arguments still takes `()`. Names may be abbreviated
while unique (`F$LEN` is `F$LENGTH`).

**Strings and data**

| Function | Returns |
| --- | --- |
| `F$LENGTH(string)` | its length |
| `F$EXTRACT(start, length, string)` | a substring, from offset 0 |
| `F$LOCATE(substring, string)` | its offset, or the string's length if absent |
| `F$ELEMENT(n, delimiter, string)` | the nth delimited element, from 0; the delimiter itself past the end |
| `F$EDIT(string, edits)` | edited: `COLLAPSE`, `COMPRESS`, `TRIM`, `UPCASE`, `LOWERCASE`, `UNCOMMENT` (a list) |
| `F$FAO(control, arg, ...)` | `$FAO` formatting: `!AS`, `!UL`, `!XL`, `!2UL`, ... |
| `F$INTEGER(expr)`, `F$STRING(expr)` | the value as an integer, or a string |
| `F$TYPE(symbol)` | `INTEGER`, `STRING`, `PROCESS_CONTEXT`, or `""` |
| `F$CVSI(bit, size, string)`, `F$CVUI(...)` | a bit field, signed or unsigned |

**The process and its environment**

| Function | Returns |
| --- | --- |
| `F$ENVIRONMENT(item)` | `DEFAULT`, `DEPTH`, `PROCEDURE`, `PROMPT`, `ON_SEVERITY`, `VERIFY_PROCEDURE`, `INTERACTIVE`, `MAX_DEPTH`, `CONTROL`, ... |
| `F$DIRECTORY()` | the default directory |
| `F$GETJPI(pid, item)` | a `$GETJPI` item (`""` for this process): `PID`, `PRCNAM`, `USERNAME`, `UIC`, `STATE`, `CURPRIV`, `FREP0VA`, `VIRTPEAK`, ... |
| `F$GETSYI(item)` | a `$GETSYI` item: `NODENAME`, `VERSION`, `BOOTTIME`, `HW_NAME`, the paging parameters, `PAGEFILE_FREE`, ... |
| `F$PID(context)` | each process's PID in turn, then `""` |
| `F$CONTEXT("PROCESS", context, item, value, op)` | selects the processes `F$PID` returns |
| `F$PROCESS()` | the process's name |
| `F$MODE()` | `INTERACTIVE` |
| `F$USER()` | the UIC, `[SYSTEM]` |
| `F$PRIVILEGE(privs)`, `F$SETPRV(privs)` | test, and set, privileges |
| `F$IDENTIFIER(id, type)` | converts an identifier's name and value |
| `F$VERIFY([proc] [,image])` | the verification settings, and sets them |
| `F$CONFIG(key [,op])` | a govax configuration key (section 4) |

**Files, devices, names, messages, and time**

| Function | Returns |
| --- | --- |
| `F$SEARCH(file [,stream])` | the next file matching a wildcard spec, then `""` |
| `F$PARSE(file [,default] [,related] [,field] [,type])` | the full spec, or a field: `NODE`, `DEVICE`, `DIRECTORY`, `NAME`, `TYPE`, `VERSION`; type `SYNTAX_ONLY` doesn't check that the device and directory exist |
| `F$FILE_ATTRIBUTES(file, item)` | from the file header: `ORG`, `RFM`, `RAT`, `MRS`, `EOF`, `ALQ`, `CDT`, `RDT`, `PRO`, `UIC`, `FID`, ... |
| `F$GETDVI(device, item)` | a `$GETDVI` item: `EXISTS`, `MNT`, `VOLNAM`, `FREEBLOCKS`, ... |
| `F$DEVICE([name] [,class] [,type])` | the next matching device, then `""` |
| `F$TRNLNM(name [,table] [,index] [,mode] [,case] [,item])` | a logical name's translation, or an item about it |
| `F$LOGICAL(name)` | the older form of `F$TRNLNM` |
| `F$MESSAGE(status)` | a status's message text |
| `F$TIME()` | the date and time now |
| `F$CVTIME([time] [,format] [,field])` | a time converted to `COMPARISON`, `ABSOLUTE`, or `DELTA` form, or one field: `DATE`, `TIME`, `YEAR`, `WEEKDAY`, ... |

`F$GETQUI(function [,item] [,object-id] [,flags])` returns information
about the batch queues, their jobs, and the queue manager, as `$GETQUI`
does (HELP LEXICALS F$GETQUI). `F$CSID` and `F$LICENSE` aren't provided
(no cluster or licenses). Here is a procedure that tours some of them:

```text
$ ! LEX.COM -- a tour of lexical functions
$ WRITE SYS$OUTPUT "Process:  ", F$PROCESS(), "  PID ", F$GETJPI("","PID")
$ WRITE SYS$OUTPUT "Node:     ", F$GETSYI("NODENAME"), " running ", F$GETSYI("VERSION")
$ NOW = F$TIME()
$ WRITE SYS$OUTPUT "Today is  ", F$CVTIME(NOW,,"WEEKDAY"), ", ", F$CVTIME(NOW,"ABSOLUTE","DATE")
$ LIST = "RED,GREEN,BLUE"
$ I = 0
$ LOOP:
$   COLOR = F$ELEMENT(I, ",", LIST)
$   IF COLOR .EQS. "," THEN GOTO DONE
$   WRITE SYS$OUTPUT F$FAO("!2UL. !AS (!UL letters)", I+1, F$EDIT(COLOR,"LOWERCASE"), F$LENGTH(COLOR))
$   I = I + 1
$   GOTO LOOP
$ DONE:
$ SPEC = "DUA1:[WORK.SUB]REPORT.LIS;3"
$ WRITE SYS$OUTPUT F$PARSE(SPEC,,,"NAME","SYNTAX_ONLY"), " / ", F$PARSE(SPEC,,,"DIRECTORY","SYNTAX_ONLY")
$ WRITE SYS$OUTPUT F$MESSAGE(%X1C)
$ WRITE SYS$OUTPUT "Hex: ", F$FAO("!XL", 255), "  Upcase: ", F$EDIT("  mixed   Case ","COMPRESS,TRIM,UPCASE")
```

```text
$ @LEX
Process:  SYSTEM  PID 00000301
Node:     GOVAX running V7.1
Today is  Tuesday, 20-OCT-2026
 1. red (3 letters)
 2. green (5 letters)
 3. blue (4 letters)
REPORT / [WORK.SUB]
%SYSTEM-F-EXQUOTA, process quota exceeded
Hex: 000000FF  Upcase: MIXED CASE
```

### Verification: SET VERIFY

`SET VERIFY` shows each line of a procedure as it runs (after `'SYMBOL'`
substitution); `SET NOVERIFY` stops it. `SET VERIFY=(PROCEDURE,IMAGE)`
chooses command lines, data lines, or both. Skipped branches of an `IF`
aren't shown. `SET PREFIX "(!5%T) "` puts the time before each line. A
procedure that begins with

```text
$ ! 'F$VERIFY(0)'
```

turns verification off without that line being shown.

### Ctrl/Y in procedures

In a procedure, Ctrl/Y (and Ctrl/C, if no program takes it) is DCL's:

- If the procedure has an `ON CONTROL_Y THEN command`, the command runs.
- Otherwise the procedure is interrupted and you get the prompt. Commands
  you type run in the procedure's context (with its symbols). `CONTINUE`
  resumes it (and the image it was running, if any); `EXIT` or `STOP`
  ends every procedure; a command that runs an image or a procedure ends
  them and then runs.

`SET NOCONTROL=Y` makes Ctrl/Y do nothing.

### A complete example: BUILD.COM

This procedure assembles, links, and runs a MACRO program, keeps a log
of what it built, and reports failures. It uses parameters, `ON`,
lexical functions, an `IF` block, `GOSUB`, and file I/O.

```text
$! BUILD.COM -- assemble, link, and run a MACRO program.
$!
$! Usage:  @BUILD name [DEBUG]
$!
$ ON ERROR THEN GOTO FAILED
$ IF P1 .EQS. "" THEN INQUIRE P1 "Program name"
$ NAME = F$PARSE(P1,,,"NAME")
$ SOURCE = F$SEARCH(NAME + ".MAR")
$ IF SOURCE .EQS. ""
$ THEN
$     WRITE SYS$OUTPUT "No source file for ", NAME
$     EXIT 1
$ ENDIF
$ WRITE SYS$OUTPUT "Building ", SOURCE
$ QUALS = ""
$ IF P2 .EQS. "DEBUG" THEN QUALS = "/DEBUG"
$ MACRO 'NAME''QUALS'
$ LINK 'NAME''QUALS'
$ GOSUB LOG_IT
$ RUN/NODEBUG 'NAME'
$ WRITE SYS$OUTPUT "''NAME' exited with status ", $STATUS
$ EXIT
$!
$ LOG_IT:
$ OPEN/APPEND/ERROR=NEW_LOG LOG BUILD.LOG
$ GOTO WRITE_LOG
$ NEW_LOG:
$ OPEN/WRITE LOG BUILD.LOG
$ WRITE_LOG:
$ WRITE LOG F$TIME(), " built ", NAME, QUALS
$ CLOSE LOG
$ RETURN
$!
$ FAILED:
$ WRITE SYS$OUTPUT "Build of ''NAME' failed: ", F$MESSAGE($STATUS)
$ EXIT $STATUS
```

```text
$ @BUILD HELLO
Building DUA1:[HELLO]HELLO.MAR;1
Hello, world!
HELLO exited with status %X00000001
$ @BUILD NOSUCH
No source file for NOSUCH
$ TYPE BUILD.LOG
20-OCT-2026 09:57:39.58 built FACT
20-OCT-2026 09:57:40.15 built HELLO
```

With `SET VERIFY`, the same run shows each line as it's executed. Note
that the false `IF` block's lines are skipped, and the `GOSUB`'s lines
appear where they run:

```text
$ SET VERIFY
$ @BUILD HELLO
...
$ IF SOURCE .EQS. ""
$ ENDIF
$ WRITE SYS$OUTPUT "Building ", SOURCE
Building DUA1:[HELLO]HELLO.MAR;1
$ QUALS = ""
$ IF P2 .EQS. "DEBUG" THEN QUALS = "/DEBUG"
$ MACRO HELLO
$ LINK HELLO
$ GOSUB LOG_IT
$ LOG_IT:
$ OPEN/APPEND/ERROR=NEW_LOG LOG BUILD.LOG
$ GOTO WRITE_LOG
$ WRITE_LOG:
$ WRITE LOG F$TIME(), " built ", NAME, QUALS
$ CLOSE LOG
$ RETURN
$ RUN/NODEBUG HELLO
Hello, world!
$ WRITE SYS$OUTPUT "HELLO exited with status ", $STATUS
HELLO exited with status %X00000001
$ EXIT
```

### Differences from VMS DCL

govax's DCL was compared against VMS 7.1 with probe procedures, and
behaves as VMS does in most cases. The differences to know about:

- The default prompt is `$` (change it with `SET PROMPT` or
  `vax.console.prompt`); a subprocess's is `$`.
- At the terminal, `EXIT` ends govax, just as `LOGOUT` would end a VMS session. You can also use LOGOUT to exit govax. The
  configuration setting `vax.console.exit` can explicity be set to `false` to disallow `EXIT` as a way to leave govax.
- There are govax commands and DCL features that aren't in VMS: the commands to examime or modify machine state of section 6.10,
  the `TIME` command, and the `F$CONFIG` lexical function.
- Commands VMS has that govax doesn't include `PRINT` (to send a job to a print queue),
  `RUN/DETACH`, `SET FILE` (except for `/PROTECTION` and `/OWNER_UIC`), `SORT`, `SEARCH`, `ANALYZE/DISK`, and
  the layered product compilers like C or Pascal.
- `F$MODE()` is `INTERACTIVE` or, in a batch job, `BATCH`; there is no
  network mode.
- govax's `@` can read a command procedure from a host file as well as a VMS volume.

---

## 8. Programming in MACRO-32

govax's `MACRO` command is a MACRO-32 assembler that behaves as VAX
MACRO does: the same source language and directives, the same macro
facility, the same object modules (byte for byte), and the same listing
layout. This section shows how to write and build programs with it,
through a series of complete examples. If MACRO-32 is new to you, read it
in order; if you know it, the examples and the qualifier reference are
what you need.

### The MACRO command

```text
MACRO source[/UPDATE[=(file,...)]][{,|+}...][/HOST] [/OBJECT[=file] | /NOOBJECT]
      [/LIST[=file] | /NOLIST] [/LIBRARY=(mlb,...)] [/SHOW=(...) | /NOSHOW=(...)]
      [/CROSS_REFERENCE[=(...)]] [/DEBUG[=(...)] | /NODEBUG]
      [/ENABLE=(...)] [/DISABLE=(...)]
```

Sources separated by commas are each assembled by themselves, to an object and
listing of their own; an error in one doesn't stop the next, and the command ends
with the last failure's status. Sources joined by `+` are concatenated into one
input, for a single object and listing named for the first file. Just like VMS's
MACRO, the listing numbers each file's lines from 1 and heads a page with the
file it starts in. Debugger object records name each file. A file after an
`.END` isn't read, the `.END` terminates the assembly. Qualifiers after the MACRO verb
apply to every source.

| Qualifier | Meaning |
| --- | --- |
| `/OBJECT[=file]` | Write the object module (the default). It's named after the source, with type `.OBJ` |
| `/NOOBJECT` | Check the source without writing an object. |
| `/LIST[=file]` | Write a listing (`.LIS`): the source with the generated code, the symbol table, the psect synopsis, and statistics. |
| `/SHOW=(...)`, `/NOSHOW=(...)` | Listing options: `BINARY`, `CALLS`, `CONDITIONALS`, `DEFINITIONS`, `EXPANSIONS`. |
| `/CROSS_REFERENCE[=(...)]` | End the listing with a cross reference of `SYMBOLS`, `MACROS`, `OPCODES`, `DIRECTIVES`, `REGISTERS`, or `ALL` (default: symbols and macros). |
| `/DEBUG[=(...)]`, `/NODEBUG` | What the object carries for the debugger: `TRACEBACK` (the default), `SYMBOLS`, `ALL` (what `/DEBUG` alone means), or `NONE`. Use `/DEBUG` for source-line debugging. |
| `/ENABLE=(...)`, `/DISABLE=(...)` | Assembler functions, as `.ENABLE`/`.DISABLE`: `ABSOLUTE`, `DEBUG`, `GLOBAL`, `SUPPRESSION`, `TRACEBACK`, `TRUNCATION`, `VECTOR`. |
| `/LIBRARY` | After a file in the list, that file is a macro library (`.MLB`) to search before the system macro library: `MACRO PROG+MYMAC/LIBRARY`, VMS's form. With a value, `/LIBRARY=(...)`, after the verb or a file, govax's form: the libraries it names. |
| `/UPDATE[=(file,...)]` | After a source, apply the update files' SLP edits to it before assembling, as `EDIT/SUM` would ([EDIT/SUM](#editsum)); the source file isn't changed. With no value, the source's name with the type `.UPD`. Not after the verb (`%DCL-W-IVQLOC`). |

`/LIST`, `/OBJECT`, and `/UPDATE` may follow a source, for that source alone
(`MACRO A/LIST=A1,B/LIST=B1` makes two listings), as in VMS's MACRO.

With `/UPDATE`, the listing shows SUMSLP's line numbers (`.1`, `.2`, ... for
inserted lines) and, in the first 16 columns of the binary field, an inserted
line's audit trail or `-n` on the first line after n deleted ones; the binary
field is then 20 columns wide. SUMSLP's warnings are listed before their lines
and counted as warnings. An update file that can't be opened is
`%SUM-I-OPENIN`, and the assembly goes on. Here `HELLO.UPD` replaces line 3 of
`HELLO.MAR`, marking it `FIX1`:

```text
$ TYPE HELLO.UPD
-3,3,/FIX1/
MSG:    .ASCID  /Hello, VAX!/
/
$ MACRO HELLO/UPDATE/LIST
$ LINK HELLO
$ RUN HELLO
Hello, VAX!
$ TYPE HELLO.LIS
...
                                     0000     1         .TITLE  HELLO
                                 00000000     2         .PSECT  DATA, WRT, NOEXE, LONG
FIX1              00000008'010E0000' 0000    .1 MSG:    .ASCID  /Hello, VAX!/
                  2C 6F 6C 6C 65 48  0008
                     21 58 41 56 20  000E
-1                               00000000     4         .PSECT  CODE, NOWRT, EXE, LONG
                               0000  0000     5         .ENTRY  HELLO, ^M<>
...
```

Every error in the source is reported, with its line (each undefined symbol
by name), and the object is still written, as VMS's MACRO writes it, its end
record saying the module had errors; LINK refuses it with
`%LINK-E-ERRORS, compilation errors` and makes no image:

```text
%DCL-E-ASSEMBLING, Assembling lines.mar: line 27: VAX-E-BRANCHRANGE, Branch displacement 135 out of range
govax: DCL-E-ASMERRORS, 1 error(s) assembling lines.mar
```

Warnings are reported, and the object is written as for no message at all.
The messages, warnings, and `.PRINT` lines are shown in the order of their
lines, as VMS's MACRO shows them. A register name as a data item
(`.LONG R1`, `.WORD R5`) is an error, as in VMS's MACRO: `DIRSYNX` for a
directive's first item, which stores a zero and ends the directive,
`DATALSTSYN` for a later one, which stores a zero in its place, and
`ADRLSTSYNX` for an `.ADDRESS` item, which stores nothing. A register after
an operator ends its item there (`.LONG 4+R1` stores 4), and is then the next
item, with the same messages.

### Example 1: Hello, world, explained

```asm
        .TITLE  HELLO   Hello, world
        .IDENT  /V1.0/

        .PSECT  DATA, WRT, NOEXE, LONG
MSG:    .ASCID  /Hello, world!/

        .PSECT  CODE, NOWRT, EXE, LONG
        .ENTRY  HELLO, ^M<>
        PUSHAQ  MSG
        CALLS   #1, G^LIB$PUT_OUTPUT
        RET

        .END    HELLO
```

Line by line:

- `.TITLE` names the module (`HELLO`) and gives the listing a title.
  `.IDENT` is its version, which the linker's map and `ANALYZE` show.
- `.PSECT` starts a *program section*. Sections with the same name, from
  all the modules in a link, are gathered together. The attributes say
  what the section is: `WRT` (writable) and `NOEXE` for data, `NOWRT` and
  `EXE` for code. `LONG` aligns it on a longword. Keeping code and data
  apart lets the linker make the code read-only.
- `.ASCID` stores a string and, in front of it, a *string descriptor*:
  the 8-byte structure (length, type, class, address) that VMS routines
  take for a string argument. `MSG` is the descriptor's address.
- `.ENTRY HELLO, ^M<>` defines a procedure entry point. Its first word
  is the *entry mask*: the registers (R2 to R11) the procedure uses, which
  `CALLS` saves and `RET` restores. `^M<>` saves none. (R0 and R1 are
  scratch registers, never saved.)
- `PUSHAQ MSG` pushes the descriptor's address: the routine's one
  argument.
- `CALLS #1, G^LIB$PUT_OUTPUT` calls the run-time library routine with
  one argument from the stack. `G^` (general addressing) lets the linker
  point the call into a shareable image, here LIBRTL.
- `RET` returns. The routine's status is in R0: `LIB$PUT_OUTPUT` left
  `SS$_NORMAL` (1) there, so the image exits with success.
- `.END HELLO` ends the source, and names the *transfer address*, where
  the image starts.

The VAX calling standard behind this is worth knowing, because every
example uses it:

- A caller pushes the arguments in reverse order, then `CALLS #n, routine`.
  (`CALLG arglist, routine` passes a prebuilt argument list instead.)
- In the called routine, `AP` (the argument pointer) addresses the
  argument list: `4(AP)` is the first argument, `8(AP)` the second, and
  `(AP)` holds the count.
- `FP` (the frame pointer) addresses the call frame that `CALLS` built;
  `(FP)` is the routine's condition handler slot.
- A routine returns a value, or a status, in R0 (R0 and R1 for 64 bits).
  A status is a success when its low bit is set, so `BLBC R0, error`
  ("branch on low bit clear") is the usual test.
- Strings are passed by descriptor, most other values by reference
  (their address), and some by value.

### Example 2: Loops, recursion, and $FAO

This program prints a table of factorials. It shows a loop with local
labels, a recursive procedure that takes an argument, and the `$FAO_S`
system service macro, which formats text similar to how `printf` does.

```asm
        .TITLE  FACT    Print a table of factorials
        .IDENT  /V1.0/

; Prints N! for N = 1 to 10, formatting each line with $FAO.

        .PSECT  DATA, WRT, NOEXE, LONG
CTRSTR: .ASCID  /!2UL!! = !UL/          ; $FAO control string ("!!" is a "!")
BUFFER: .BLKB   80                      ; where $FAO formats a line
OUTDSC: .LONG   80                      ; descriptor of BUFFER
        .ADDRESS BUFFER
COUNT:  .LONG   0                       ; N
RESULT: .LONG   0                       ; N!

        .PSECT  CODE, NOWRT, EXE, LONG

        .ENTRY  FACT, ^M<R2>
        MOVL    #1, R2                  ; N = 1
10$:    MOVL    R2, COUNT
        PUSHL   R2                      ; FACTORIAL(N)
        CALLS   #1, FACTORIAL
        MOVL    R0, RESULT
        MOVL    #80, OUTDSC             ; reset the buffer's length
        $FAO_S  CTRSTR=CTRSTR, OUTLEN=OUTDSC, OUTBUF=OUTDSC, -
                P1=COUNT, P2=RESULT
        BLBC    R0, 90$
        PUSHAQ  OUTDSC
        CALLS   #1, G^LIB$PUT_OUTPUT
        AOBLEQ  #10, R2, 10$            ; next N, through 10
        MOVL    #1, R0                  ; SS$_NORMAL
90$:    RET

; FACTORIAL(n): returns n! in R0, by recursion.
        .ENTRY  FACTORIAL, ^M<>
        MOVL    4(AP), R0               ; n
        CMPL    R0, #1
        BLEQ    20$                     ; 0! = 1! = 1
        SUBL3   #1, R0, -(SP)           ; FACTORIAL(n-1)
        CALLS   #1, FACTORIAL
        MULL2   4(AP), R0               ; times n
        RET
20$:    MOVL    #1, R0
        RET

        .END    FACT
```

```text
$ govax macro ./fact.mar && govax link ./fact.obj && govax run ./fact.exe
 1! = 1
 2! = 2
 3! = 6
 4! = 24
 5! = 120
 6! = 720
 7! = 5040
 8! = 40320
 9! = 362880
10! = 3628800
```

Things to notice:

- **Local labels** like `10$` and `90$` are known only between two
  ordinary labels (here, within `FACT`), so each routine can reuse them.
- `FACT` uses R2, so its entry mask `^M<R2>` saves and restores it.
  `FACTORIAL` uses only R0, which needs no saving.
- `SUBL3 #1, R0, -(SP)` computes `n-1` straight onto the stack: the
  argument for the recursive call.
- `$FAO_S` is a system service macro. The `_S` form pushes its arguments
  on the stack and calls `SYS$FAO`. Its `P1`, `P2`, ... are the
  directives' arguments, pushed as longwords: `P1=COUNT` pushes the
  contents of `COUNT`. `OUTLEN=OUTDSC` makes `$FAO` write the formatted
  length into the descriptor's own length word, a common VMS idiom.
- `AOBLEQ` ("add one and branch if less or equal") is the VAX's loop
  instruction.
- If `$FAO` fails, the routine returns its status. The control string
  must be right: an unknown directive is `SS$_BADPARAM`, and the image
  would exit with `%SYSTEM-F-BADPARAM`.

### Example 3: Reading a file with RMS

Programs read and write files through RMS, by filling in a *file access
block* (FAB) and a *record access block* (RAB) and calling the RMS
services. The `$FAB` and `$RAB` macros build the blocks; `$OPEN`,
`$CONNECT`, `$GET`, and `$CLOSE` call the services. Remember that RMS
works on volume files, so run this on a mounted volume.

```asm
        .TITLE  LINES   Number the lines of a file
        .IDENT  /V1.0/

; Reads the file LINES.DAT a record at a time with RMS, and writes
; each record to the terminal with its line number in front.

        .PSECT  DATA, WRT, NOEXE, LONG

INFAB:  $FAB    FNM=<LINES.DAT>, -      ; the file to read
                FAC=<GET>               ; read access only
INRAB:  $RAB    FAB=INFAB, -            ; the record stream on it
                UBF=RECORD, -           ; where $GET puts a record
                USZ=RECSIZ              ; and how big that buffer is

RECSIZ = 132
RECORD: .BLKB   RECSIZ
LINENO: .LONG   0
CTRSTR: .ASCID  /!4UL  !AF/             ; line number, then counted text
OUTBUF: .BLKB   160
OUTDSC: .LONG   160
        .ADDRESS OUTBUF

        .PSECT  CODE, NOWRT, EXE, LONG

        .ENTRY  LINES, ^M<R2>
        $OPEN   FAB=INFAB               ; open the file
        BLBS    R0, 5$
        BRW     90$                     ; (too far for a BLBC)
5$:     $CONNECT RAB=INRAB              ; and connect a stream to it
        BLBS    R0, 10$
        BRW     90$

10$:    $GET    RAB=INRAB               ; the next record
        BLBS    R0, 20$
        BRW     80$                     ; RMS$_EOF at the end
20$:    INCL    LINENO
        MOVZWL  INRAB+RAB$W_RSZ, R2     ; its length
        MOVL    #160, OUTDSC
        $FAO_S  CTRSTR=CTRSTR, OUTLEN=OUTDSC, OUTBUF=OUTDSC, -
                P1=LINENO, P2=R2, P3=#RECORD
        PUSHAQ  OUTDSC
        CALLS   #1, G^LIB$PUT_OUTPUT
        BRB     10$

80$:    CMPL    R0, #RMS$_EOF           ; the end of the file is success
        BNEQ    90$
        $CLOSE  FAB=INFAB
        MOVL    #1, R0
90$:    RET

        .END    LINES
```

```text
$ SET DEFAULT DUA1:[DEMO]
$ COPY "lines.mar"/HOST *
$ COPY "lines.dat"/HOST *
$ MACRO LINES
$ LINK LINES
$ RUN LINES
   1  The VAX-11/780 was announced in October 1977.
   2  It was the first VAX.
   3  Its successors ran VMS for decades.
$ RENAME LINES.DAT GONE.DAT
$ RUN LINES
%RMS-E-FNF, file not found
$ SHOW SYMBOL $STATUS
  $STATUS == "%X00018292"
```

Notes:

- The program returns RMS's status when something fails, so the image's
  exit status is the RMS error, and DCL shows its message.
- `RAB$W_RSZ` (the length of the record `$GET` read) and `RMS$_EOF` come
  from govax's tables of VMS symbols, which the linker uses; you don't
  have to define them. (`$RABDEF` and the other definition macros are
  available too, to define such symbols in the module itself.)
- The RMS and `$FAO_S` macros expand to a good deal of code, so a
  byte-displacement branch (`BLBC`, `BRB`) over them can be out of range.
  The assembler says so (`BRANCHRANGE`); branch around with `BRW`, as
  here.
- `!AF` formats counted text: a length (`P2`) and an address (`P3`).

### Example 4: Terminal input, dynamic strings, and your own macros

This example reads a line with `LIB$GET_INPUT`, into a *dynamic string*
(a class D descriptor, whose memory the run-time library manages), and
uses two macros from a macro library of its own.

The macros, in `MYMAC.MAR`:

```asm
; MYMAC.MAR -- macros for MYMAC.MLB

; PRINT desc: writes the string a descriptor describes to SYS$OUTPUT.
        .MACRO  PRINT   DESC
        PUSHAQ  DESC
        CALLS   #1, G^LIB$PUT_OUTPUT
        .ENDM   PRINT

; CHECK: returns from the routine with R0 if R0 is a failure status.
        .MACRO  CHECK   ?OK
        BLBS    R0, OK
        RET
OK:
        .ENDM   CHECK
```

`?OK` makes `OK` a *created local label*: each use of `CHECK` gets a
label of its own (`30000$`, `30001$`, ...), so the macro can be used many
times in one routine.

The program, `GREET.MAR`:

```asm
        .TITLE  GREET   Ask for a name, and greet it
        .LIBRARY /MYMAC/                ; search MYMAC.MLB for macros

        $DSCDEF                         ; the descriptor codes, DSC$K_

        .PSECT  DATA, WRT, NOEXE, LONG
PROMPT: .ASCID  /What is your name? /
NAME:   .WORD   0                       ; a dynamic string descriptor:
        .BYTE   DSC$K_DTYPE_T           ;   text,
        .BYTE   DSC$K_CLASS_D           ;   dynamic, so LIB$GET_INPUT
        .LONG   0                       ;   gets the memory for it
CTRSTR: .ASCID  /Hello, !AS!!/
BUFFER: .BLKB   100
OUTDSC: .LONG   100
        .ADDRESS BUFFER

        .PSECT  CODE, NOWRT, EXE, LONG
        .ENTRY  GREET, ^M<>
        PUSHAQ  PROMPT                  ; LIB$GET_INPUT(NAME, PROMPT)
        PUSHAQ  NAME
        CALLS   #2, G^LIB$GET_INPUT
        CHECK                           ; RMS$_EOF if Ctrl/Z was typed
        $FAO_S  CTRSTR=CTRSTR, OUTLEN=OUTDSC, OUTBUF=OUTDSC, P1=#NAME
        CHECK
        PRINT   OUTDSC
        RET
        .END    GREET
```

Build the macro library, then the program:

```text
$ LIBRARY/CREATE/MACRO MYMAC MYMAC
$ LIBRARY/LIST MYMAC.MLB
Directory of MACRO library DUA1:[DEMO]MYMAC.MLB;1 on 20-OCT-2026 10:09:28
Creation date:  20-OCT-2026 10:09:28      Creator:  GOVAX Librarian
...
CHECK
PRINT
$ MACRO GREET
$ LINK GREET
$ RUN GREET
What is your name? Ada Lovelace
Hello, Ada Lovelace!
```

Instead of `.LIBRARY` in the source, you can name the library on the
command line, as VMS does: `MACRO GREET+MYMAC/LIBRARY` (or govax's
`MACRO GREET/LIBRARY=MYMAC`). For a one-off macro, just
define it in the source with `.MACRO` ... `.ENDM`.

`$DSCDEF` comes from the system macro library (see
[System macros](#system-macros)): it defines the descriptor names of
the OpenVMS Calling Standard, such as `DSC$K_DTYPE_T` (14) and
`DSC$K_CLASS_D` (2).

### Example 5: A condition handler

VMS reports errors such as access violations as *conditions*, which a
procedure can catch by establishing a *condition handler*: storing the
handler's address in its call frame, at `(FP)`. This program reads
address 0, which is never accessible; the handler catches the access
violation and unwinds the call, so `RISKY` returns to `MAIN` with
`SS$_ACCVIO` in R0.

```asm
        .TITLE  HANDLER Catch an access violation with a condition handler
        $SSDEF                          ; SS$_ symbols

        .PSECT  DATA, WRT, NOEXE, LONG
CAUGHT: .ASCID  /Handler: caught an access violation, unwinding/
DONE:   .ASCID  /Main: back from RISKY, R0 = SS$_ACCVIO/

        .PSECT  CODE, NOWRT, EXE, LONG

        .ENTRY  MAIN, ^M<>
        CALLS   #0, RISKY               ; returns with SS$_ACCVIO in R0
        CMPL    R0, #SS$_ACCVIO
        BNEQ    10$
        PUSHAQ  DONE
        CALLS   #1, G^LIB$PUT_OUTPUT
        MOVL    #SS$_NORMAL, R0
10$:    RET

; RISKY establishes HANDLER, then reads address 0.
        .ENTRY  RISKY, ^M<>
        MOVAB   HANDLER, (FP)           ; establish the condition handler
        CLRL    R1
        MOVL    (R1), R0                ; access violation
        RET

; HANDLER(signal-array, mechanism-array): for ACCVIO, unwind to RISKY's
; caller with the condition in R0; otherwise resignal.
        .ENTRY  HANDLER, ^M<>
        MOVL    4(AP), R0               ; the signal array
        CMPL    4(R0), #SS$_ACCVIO      ; its condition
        BNEQ    20$
        PUSHAQ  CAUGHT
        CALLS   #1, G^LIB$PUT_OUTPUT
        MOVL    8(AP), R0               ; the mechanism array
        MOVL    #SS$_ACCVIO, 12(R0)     ; R0 for the routine unwound to
        $UNWIND_S                       ; to RISKY's caller
        RET
20$:    MOVL    #SS$_RESIGNAL, R0
        RET
        .END    MAIN
```

```text
$ govax run ./handler.exe
Handler: caught an access violation, unwinding
Main: back from RISKY, R0 = SS$_ACCVIO
```

Without the handler (take out the `MOVAB`), the access violation would
go unhandled: the traceback handler ends the image with its message and
a symbolic stack dump, innermost call first, each line a frame's module,
routine, and PC (relative to the routine, and absolute):

```text
%SYSTEM-F-ACCVIO, access violation, reason mask=00, virtual address=00000000, PC=00000423, PSL=03C00004
%TRACE-F-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

HANDLER         RISKY                                      00000004  00000423
HANDLER         MAIN                                       00000009  00000409
```

The line column is filled in for an image linked `/DEBUG` (section 9).
An image linked `/NOTRACEBACK` has no traceback handler, so the
catch-all takes the condition. For a hardware exception's condition
(an access violation, a reserved instruction or operand, an arithmetic
trap), however it was raised, it follows the message with VMS's
"improperly handled condition" dump: the signal array beside ten
longwords of the stack from the program's SP, then the registers at
the exception. Linked `/NOTRACEBACK`, the program without its handler
prints:

```text
%SYSTEM-F-ACCVIO, access violation, reason mask=00, virtual address=00000000, PC=00000423, PSL=03C00004

  Improperly handled condition, image exit forced.

        Signal arguments              Stack contents

        Number = 00000005                00000000
        Name   = 0000000C                20000000
                 00000000                7FDFFFE4
                 00000000                7FDFFFD0
                 00000423                00000409
                 03C00004                00000000
                                         00000000
                                         20000000
                                         7FDFFFFC
                                         7FDFFFE8

        Register dump

        R0 = 00000000  R1 = 00000000  R2 = 00000000  R3 = 00000000
        R4 = 00000000  R5 = 00000000  R6 = 00000000  R7 = 00000000
        R8 = 00000000  R9 = 00000000  R10= 00000000  R11= 00000000
        AP = 7FDFFF7C  FP = 7FDFFF3C  SP = 7FDFFFB8  PC = 00000423
        PSL= 03C00004
```

Any other condition gets only its message. The FP and AP shown aren't
the program's: as on VMS, they are where VMS's own frames below the
condition's arrays would be.

`LIB$SIGNAL` and `LIB$STOP` raise conditions of your own, and
`LIB$ESTABLISH`, `LIB$REVERT`, and `LIB$SIG_TO_RET` work as on VMS.

### Example 6: A program that traces itself

The PSL's *T bit* (trace, bit 4) makes the processor take a *trace
fault* after each instruction, which VMS reports to the program as the
condition `SS$_TBIT`. A program can trace itself with it: set T, and a
condition handler is called once per instruction. This one counts the
instructions a loop runs:

```asm
        .TITLE  TRACER  Count the instructions a loop runs
        $SSDEF                          ; SS$_ symbols

        .PSECT  DATA, WRT, NOEXE, LONG
COUNT:  .LONG   0                       ; traces taken
SUM:    .LONG   0
FORMAT: .ASCID  /Sum !UL, !UL instruction!%S traced/
LINE:   .ASCID  /                                        /

        .PSECT  CODE, NOWRT, EXE, LONG

        .ENTRY  MAIN, ^M<>
        MOVAB   TRACER, (FP)            ; the handler that takes SS$_TBIT
        MOVL    #5, R1
        BISPSW  #^X10                   ; set PSL<T>
        CLRL    R0                      ; the first instruction traced
10$:    ADDL2   R1, R0
        SOBGTR  R1, 10$
        BICPSW  #^X10                   ; clear PSL<T>: the last one traced
        MOVL    R0, SUM
        $FAO_S  CTRSTR=FORMAT, OUTLEN=LINE, OUTBUF=LINE, P1=SUM, P2=COUNT
        PUSHAQ  LINE
        CALLS   #1, G^LIB$PUT_OUTPUT
        MOVL    #SS$_NORMAL, R0
        RET

; TRACER(signal-array, mechanism-array): count SS$_TBIT and continue;
; resignal anything else.
        .ENTRY  TRACER, ^M<>
        MOVL    4(AP), R0               ; the signal array
        CMPL    4(R0), #SS$_TBIT        ; its condition
        BNEQ    20$
        INCL    COUNT
        MOVL    #SS$_CONTINUE, R0       ; go on at the next instruction
        RET
20$:    MOVL    #SS$_RESIGNAL, R0
        RET
        .END    MAIN
```

```text
$ govax run ./tracer.exe
Sum 15, 12 instructions traced
```

The twelve are the `CLRL`, five each of `ADDL2` and `SOBGTR`, and the
`BICPSW`. The rules, which are the VAX architecture's and VMS's:

- Tracing starts with the second instruction after the one that sets
  T, and the instruction that clears it is the last traced.
- `SS$_TBIT`'s signal array has no arguments of its own: the PC is the
  next instruction to run, and the PSL has T set. A handler that
  returns `SS$_CONTINUE` goes on there; it can change the signal
  array's PC to go elsewhere, or clear T in its PSL (bit 4) to stop the
  tracing.
- Handlers, and AST routines, run untraced, and the program's T comes
  back when they return.
- `CALLS` and `CALLG` save T clear in the frame and `RET` restores it,
  so tracing stops at the `RET` of a routine called while tracing,
  unless a handler sets T in that frame's saved PSW.
- Integer overflow and the other arithmetic traps come first; the trace
  of that instruction follows the trap's handler.
- With no handler, `SS$_TBIT` is severe and ends the image:
  `%SYSTEM-F-TBIT, T-bit pending trap at PC=00000409, PSL=03C00014`,
  with the traceback dump.
- `LIB$SIGNAL` or `LIB$STOP` called with T set ends the image with the
  condition's message and the condition as its status, its handlers
  never called, as VMS 7.1 does.

A system service or run-time library call is traced as govax runs it,
which isn't VMS's way: VMS's routines are VAX code, and a traced program
sees each of their instructions (about 15 for a LIBRTL routine), where
govax's routines are Go behind a stub of three instructions. A service's
vector entry gives three traces on both, but at different offsets
(`SYS$GETTIM+4` on govax, `+6` on VMS, whose `CHMK` is four bytes).
`docs/DEVIATIONS.md` has the details.

### The listing

`/LIST` writes a listing laid out as VAX MACRO's. Here is the first page
of `HELLO.LIS`:

```text
HELLO                           Fixture 9: hello, world                  20-OCT-2026 09:56:08  GOVAX MACRO V0.0-0          Page   1
V1.0                                                                     20-OCT-2026 09:56:08  DUA1:[HELLO]HELLO.MAR;1           (1)

                                     0000     1         .TITLE  HELLO   Fixture 9: hello, world
                                     0000     2         .IDENT  /V1.0/
                                     0000     3
                                 00000000     6         .PSECT  DATA, WRT, NOEXE, LONG
2C 6F 6C 6C 65 48 00000008'010E0000' 0000     7 MSG:    .ASCID  /Hello, world!/
               21 64 6C 72 6F 77 20  000E
                                     0015     8
                                 00000000     9         .PSECT  CODE, NOWRT, EXE, LONG
                               0000  0000    10         .ENTRY  HELLO, ^M<>
                   00000000'EF   7F  0002    11         PUSHAQ  MSG
              00000000'GF   01   FB  0008    12         CALLS   #1, G^LIB$PUT_OUTPUT
                                 04  000F    13         RET
                                     0010    14
                                     0010    15         .END    HELLO
```

The generated bytes are on the left, read right to left as the VAX
stores them (lowest address on the right), then each line's offset in
its psect. An apostrophe marks a value the linker will relocate; `G`
marks a reference to a global symbol. Later pages hold the symbol table,
the psect synopsis, and statistics.

### Source language summary

govax's MACRO accepts VAX MACRO's language. A quick reference:

**Statements** have the form `label: opcode operands ; comment`. A line
ending in `-` (before any comment) continues on the next.

**Symbols**: `NAME = value` (local), `NAME == value` (global), `NAME:`
(a label), `NAME::` (a global label), `10$:` (a local label).

**Addressing modes:**

| Syntax | Mode |
| --- | --- |
| `R3` | register |
| `(R3)` | register deferred |
| `(R3)+`, `-(R3)`, `@(R3)+` | autoincrement, autodecrement, autoincrement deferred |
| `#5`, `S^#5`, `I^#500` | literal (short literal or immediate) |
| `8(R3)`, `@8(R3)`, `B^8(R3)` | displacement, displacement deferred, with a size |
| `LABEL`, `@LABEL` | relative (PC-relative), relative deferred |
| `@#^X200` | absolute |
| `G^NAME` | general: relative or absolute, as the linker decides |
| `TABLE[R4]` | indexed |

**Expressions** use `+ - * /`, `@` (shift), `&` (and), `!` (or), `\`
(exclusive or), `^C` (complement), angle brackets for grouping, and
radix operators `^X`, `^D`, `^O`, `^B`. Numbers are decimal by default.
Binary operators are applied left to right with no precedence: write
`1+<2*3>` for 7. `^M<R2,R3>` is a register mask; `^A/text/` is ASCII.

**Directives** (VAX MACRO's), among them:

| Kind | Directives |
| --- | --- |
| Module | `.TITLE`, `.IDENT`, `.SBTTL`, `.END` |
| Sections | `.PSECT`, `.SAVE_PSECT`, `.RESTORE_PSECT`, `.ALIGN` |
| Data | `.BYTE`, `.WORD`, `.LONG`, `.QUAD`, `.OCTA`, `.ADDRESS`, `.ASCII`, `.ASCIC`, `.ASCID`, `.ASCIZ`, `.F_FLOATING`, `.D_FLOATING`, `.G_FLOATING`, `.H_FLOATING`, `.PACKED`, `.BLKB`, `.BLKW`, `.BLKL`, `.BLKQ`, ... |
| Procedures | `.ENTRY`, `.MASK`, `.TRANSFER` |
| Symbols | `.GLOBAL`, `.EXTERNAL`, `.WEAK`, `.DEFAULT`, `.ENABLE`, `.DISABLE` |
| Conditionals | `.IF`, `.IIF`, `.IF_TRUE`, `.IF_FALSE`, `.IF_TRUE_FALSE`, `.ENDC` |
| Macros | `.MACRO`, `.ENDM`, `.MEXIT`, `.MDELETE`, `.MCALL`, `.LIBRARY`, `.NARG`, `.NCHR`, `.NTYPE`, `.IRP`, `.IRPC`, `.REPEAT`, `.ENDR`, `.INCLUDE` |
| Listing | `.SHOW`, `.NOSHOW`, `.LIST`, `.NLIST`, `.PAGE`, `.CROSS`, `.NOCROSS`, `.ERROR`, `.WARN`, `.PRINT` |

### System macros

When the source calls a macro it doesn't define, MACRO searches, in
order: the libraries named by `.LIBRARY` (the last named first), those
named by `/LIBRARY`, then the system macro library, STARLET. govax has
its own STARLET, written from DIGITAL's manuals and checked against VAX
MACRO's output; its macros generate the same code VAX MACRO's would. It
contains:

- **RMS**: `$FAB`, `$RAB`, `$NAM`, the XABs (`$XABALL`, `$XABDAT`,
  `$XABFHC`, `$XABITM`, `$XABKEY`, `$XABPRO`, `$XABRDT`, `$XABSUM`,
  `$XABTRM`), their `_STORE` forms, and the services `$OPEN`, `$CREATE`,
  `$CLOSE`, `$CONNECT`, `$DISCONNECT`, `$GET`, `$PUT`, `$FIND`,
  `$UPDATE`, `$DELETE`, `$TRUNCATE`, `$FLUSH`, `$FREE`, `$RELEASE`,
  `$REWIND`, `$READ`, `$WRITE`, `$SPACE`, `$WAIT`, `$PARSE`, `$SEARCH`,
  `$DISPLAY`, `$ERASE`, `$RENAME`, `$REMOVE`, `$ENTER`, `$EXTEND`,
  `$NXTVOL`.
- **System services**, in the `_S` form (arguments on the stack), and
  for most the plain form (an argument list in line) and the `_G` form
  (`CALLG`): `$ASSIGN_S`, `$DASSGN_S`, `$QIO_S`, `$QIOW_S`, `$EXIT_S`,
  `$HIBER_S`, `$FAO`, `$FAOL`, `$GETMSG`, `$PUTMSG`, `$ASCTIM`, `$BINTIM`,
  `$NUMTIM`, `$GETTIM`, `$SETIMR`, `$CANTIM`, `$SCHDWK`, `$WAKE`,
  `$SETEF`, `$CLREF`, `$READEF`, `$WAITFR`, `$WFLOR`, `$WFLAND`,
  `$ASCEFC`, `$DACEFC`, `$DLCEFC`, `$DCLAST`, `$SETAST`, `$DCLEXH`,
  `$CANEXH`, `$CREPRC`, `$DELPRC`, `$SUSPND`, `$RESUME`, `$FORCEX`,
  `$SETPRI`, `$SETPRN`, `$SETPRV`, `$GETJPI(W)`, `$GETSYI(W)`,
  `$GETDVI(W)`, `$CREMBX`, `$DELMBX`, `$ALLOC`, `$DALLOC`, `$CANCEL`,
  `$BRKTHRU(W)`, `$SNDOPR`, `$CRELNM`, `$DELLNM`, `$TRNLNM`, `$CRELNT`,
  `$CRELOG`, `$DELLOG`, `$TRNLOG`, `$EXPREG`, `$CRETVA`, `$DELTVA`,
  `$CNTREG`, `$ADJSTK`, `$ADJWSL`, `$SETPRT`, `$LCKPAG`, `$ULKPAG`,
  `$LKWSET`, `$ULWSET`, `$PURGWS`, `$CRMPSC`, `$MGBLSC`, `$DGBLSC`,
  `$UPDSEC(W)`, `$ENQ(W)`, `$DEQ`, `$GETLKI(W)`, `$CMKRNL`, `$CMEXEC`,
  `$SETEXV`, `$UNWIND`, `$SYNCH`, `$SETRWM`, `$ASCTOID`, `$IDTOASC`,
  `$CANWAK`, `$DCLCMH`, `$SETSFM`, `$SNDJBC(W)`, `$GETQUI(W)`.
- **Definitions**: `$ACCDEF`, `$ATRDEF`, `$BRKDEF`, `$CLIDEF`, `$DCDEF`,
  `$DEVDEF`, `$DSCDEF`, `$DVIDEF`, `$FABDEF`, `$FIBDEF`, `$FORDEF`,
  `$IODEF`, `$JPIDEF`, `$LCKDEF`, `$LIBDEF`, `$LKIDEF`, `$LNMDEF`,
  `$MSGDEF`, `$NAMDEF`, `$PQLDEF`, `$PRCDEF`, `$PRTDEF`, `$PRVDEF`,
  `$PSLDEF`, `$RABDEF`, `$RMSDEF`, `$SECDEF`, `$SSDEF`, `$SYIDEF`,
  `$TTDEF`, `$QUIDEF`, `$SJCDEF`, `$JBCMSGDEF`, and the XAB definitions.

If you have VMS's own system macro library, govax uses it instead (see
below), and every VMS system macro is available.

Symbols such as `SS$_NORMAL`, `RMS$_EOF`, `IO$_WRITEVBLK`, and the FAB
and RAB field offsets are also known to the linker from govax's internal
symbol tables, so a module can refer to them without defining them; the linker
supplies their values, as VMS's LINK does from its system object
library.

#### Using VMS's own libraries

If you have a VAX/VMS system or distribution, its library files make
`MACRO` and `LINK` behave exactly as on VMS. Put them in a host directory
and point `vax.library` at it, or keep them on a volume and define
`SYS$LIBRARY` and `SYS$SHARE` to lead to them:

| File | Used by | Without it |
| --- | --- | --- |
| the system macro library (STARLET's `.MLB`) | `MACRO`: every system macro | govax's interal STARLET (above) |
| the system object library, `STARLET.OLB` | `LINK`: the system library's modules | govax's tables of its symbols; routines it holds as code (`BAS$`, ...) are missing |
| `IMAGELIB.OLB` | `LINK`: which shareable image defines each routine | govax's tables of LIBRTL's routines |
| `LIBRTL.EXE` and other shareable images | `LINK`: routine offsets | govax's tables |

These are copyrighted files and aren't part of govax; the project's
README lists them.

With a system volume, `SYS$LIBRARY` points to the govax macro library
on it, which `MACRO` finds before it would look in `vax.library`'s
directory. (The volume holds no `STARLET.OLB`, `IMAGELIB.OLB`, or VMS
shareable images, so `LINK` still finds those in `vax.library`.) To have
`MACRO` use VMS's macro library, keep it on a volume and put its
directory first in `SYS$LIBRARY`, in `SYS$MANAGER:SYSTARTUP_VMS.COM`:

```text
$ DEFINE/SYSTEM/EXECUTIVE_MODE SYS$LIBRARY DUA1:[VMS],SYS$SYSDEVICE:[SYSTEM.SYSLIB]
```

or start govax with `--system-file none`.

### Mixing in other languages

Besides MACRO (and govax's FORTRAN compiler, which writes MACRO:
[chapter 14](#14-programming-in-fortran)), govax has no compilers, but
object modules compiled on a VAX (FORTRAN, C, Pascal, BASIC) can be
linked by govax's `LINK` with your MACRO
modules, given the libraries above, and run if the run-time routines they
call are ones govax provides ([Appendix B](#appendix-b-run-time-library-routines)).

---

## 9. The linker

`LINK` combines object modules into an *image*: an executable image that
`RUN` runs, or a shareable image whose routines other images call. Its
images and maps are laid out as VMS's LINK lays them out, so an image
linked by govax runs on VMS, and VMS's objects and libraries link in
govax.

```text
LINK file[,...] [/EXECUTABLE[=file] | /SHAREABLE[=file] | /NOEXECUTABLE]
     [/MAP[=file] [/BRIEF | /FULL] | /NOMAP] [/[NO]TRACEBACK] [/DEBUG]
     [/SYMBOL_TABLE[=file]] [/[NO]SYSLIB] [/[NO]USERLIBRARY[=(tables)]]

file:   object[.OBJ]
        library/LIBRARY                  search an object or shareable image library
        library/INCLUDE=(module,...)     take these modules from a library
        object/SELECTIVE_SEARCH          take only the symbols referred to
        options/OPTIONS                  an options file (.OPT)
```

| Qualifier | Meaning |
| --- | --- |
| `/EXECUTABLE[=file]` | Write an executable image (the default), named after the first object, type `.EXE`, in the default directory. |
| `/SHAREABLE[=file]` | Write a shareable image instead. |
| `/NOEXECUTABLE` | Link and report errors, without writing an image. |
| `/MAP[=file]` | Write a link map (`.MAP`). `/BRIEF` makes it short; `/FULL` adds the image sections and what each library contributed. |
| `/TRACEBACK` | Start the image through `SYS$IMGSTA` and give it a debug symbol table from the objects' traceback records (the default). `/NOTRACEBACK` starts it at its own transfer address. |
| `/DEBUG` | Also include the objects' debugger records, and mark the image to start under the debugger. |
| `/SYMBOL_TABLE[=file]` | Also write the image's global symbols as an `.STB` object. |
| `/NOSYSLIB` | Don't search the system libraries. |
| `/NOUSERLIBRARY` | Don't search the libraries `LNK$LIBRARY`, `LNK$LIBRARY_1`, ... name. |

The simplest link is one object:

```text
$ LINK HELLO
```

and several objects and a library:

```text
$ LINK MAIN,SUBS,DUA1:[LIB]MATHLIB/LIBRARY
$ LINK/EXECUTABLE=PROG/MAP/FULL MAIN,PROG/OPTIONS
```

### How symbols are resolved

Each global symbol a module refers to must be defined by some module.
`LINK` looks, in order, in:

1. the object modules you named;
2. the libraries you named with `/LIBRARY`;
3. the user libraries `LNK$LIBRARY`, `LNK$LIBRARY_1`, ... `LNK$LIBRARY_999`
   (logical names, searched in turn until one isn't defined);
4. the system libraries: `IMAGELIB.OLB` (which shareable image defines a
   routine) and `STARLET.OLB` (whose modules are added to the image), if
   you have them;
5. govax's internal symbol tables: every LIBRTL routine and the other run-time
   routines govax provides, in their shareable images; STARLET's symbols
   (`SS$_...`, `RMS$_...`, `IO$_...`, the FAB/RAB/NAM offsets, and more);
   and the system services (`SYS$...`) at their addresses in the system
   service vector.

So without any VMS files, a call to `LIB$PUT_OUTPUT` or `SYS$QIOW`, or a
reference to `SS$_NORMAL`, links just as it would on VMS.

A symbol nothing defines is a warning: it's 0, each reference to it is
reported, and the image is still written. A routine in a shareable image
is reached with a general-mode operand (`CALLS #1, G^LIB$PUT_OUTPUT`) or
an `.ADDRESS`; the image activator connects it at run time.

In a shareable image, an address of the image's own stored by anything but
`.ADDRESS` (`.LONG LABEL`) can't be fixed up where the image is put, so, as
VMS's LINK does, each is `%LINK-W-NONPICREF`, after one
`%LINK-I-BASDUERRS, basing image due to errors in relocatable references`:
the image is then linked to run only where it was linked, not position
independent, with no fixups of its own addresses.

### The map

`/MAP` writes VMS's map: the object modules, the program sections and
each module's part of them, the global symbols, and the image synopsis.
`/BRIEF` keeps only the first and last; for example:

```text
$ LINK/EXECUTABLE=MAIN3/MAP=MAIN3/BRIEF MAIN,MATHLIB/LIBRARY
$ TYPE MAIN3.MAP
                                             +------------------------+
                                             ! Object Module Synopsis !
                                             +------------------------+

Module Name     Ident              Bytes      File                                Creation Date      Creator
-----------     -----              -----      -----                               -------------      -------
MAIN            0                     198 DUA1:[SHR]MAIN.OBJ;1                 20-OCT-2026 09:59  GOVAX MACRO V0.0-0
ROUTINES        0                      18 DUA1:[SHR]MATHLIB.OLB;1              20-OCT-2026 09:59  GOVAX MACRO V0.0-0
...
                                                 +----------------+
                                                 ! Image Synopsis !
                                                 +----------------+

Virtual memory allocated:                         00000200 000007FF 00000600 (1536. bytes, 3. pages)
Stack size:                                             20. pages
...
User transfer address:                            00000414
Image type:                                       EXECUTABLE.
```

### Options files

An options file (`/OPTIONS`) gives the linker more input files and
options, a line each. `!` starts a comment and `-` continues a line. In a
command procedure, `SYS$INPUT/OPTIONS` reads the options from the data
lines after the `LINK` command. govax supports every VAX LINK option but
`UNSUPPORTED=`:

| Option | Meaning |
| --- | --- |
| `file/SHAREABLE` | Link against a shareable image (found as `RUN` would find it). |
| `file/LIBRARY`, `/INCLUDE=`, `/SELECTIVE_SEARCH` | As on the command line. |
| `STACK=pages` | The user stack's first size (default 20); with paging on it grows past that by itself, as on VMS, and with paging off it is ignored ([the user stack](#the-user-stack)). |
| `IDENTIFICATION=id`, `NAME=name` | The image's ident and name. |
| `SYMBOL=name,value` | Define a global symbol. |
| `UNIVERSAL=name,...` | Make symbols visible to images that link against this shareable image. |
| `GSMATCH=ALWAYS\|EQUAL\|LEQUAL,major,minor` | A shareable image's version match rule. |
| `CLUSTER=name[,base][,pfc][,file,...]` | Place files' sections together, in order, optionally at an address. |
| `COLLECT=cluster,psect,...` | Move program sections into a cluster. |
| `PSECT_ATTR=psect,attribute,...` | Change a program section's attributes. |
| `BASE=address` | The image's base address. |
| `DZRO_MIN=pages`, `ISD_MAX=count` | When writable zero pages become demand-zero sections. |
| `PROTECT=YES\|NO`, `IOSEGMENT=pages` | As on VMS. |

### Shareable images

A shareable image is a library of routines and data that other images
call, linked once and used by many programs, as LIBRTL is. govax links,
uses, and runs them as VMS does. Here is a complete example.

A shareable image usually starts with a *transfer vector*, so that its
routines keep their addresses from one version to the next. `VECTOR.MAR`:

```asm
        .TITLE  VECTOR  Transfer vector for MYSHR
        .PSECT  VECTOR, PIC, SHR, NOWRT, EXE, QUAD
        .TRANSFER       DOUBLE          ; DOUBLE is a universal symbol
        .MASK           DOUBLE          ; its entry mask
        JMP             L^DOUBLE+2      ; and a jump past it
        .TRANSFER       SQUARE
        .MASK           SQUARE
        JMP             L^SQUARE+2
        .END
```

The routines, `ROUTINES.MAR`:

```asm
        .TITLE  ROUTINES        Arithmetic routines for MYSHR
        .PSECT  $CODE, PIC, SHR, NOWRT, EXE, LONG
; DOUBLE(n): returns 2*n in R0
        .ENTRY  DOUBLE, ^M<>
        ADDL3   4(AP), 4(AP), R0
        RET
; SQUARE(n): returns n*n in R0
        .ENTRY  SQUARE, ^M<>
        MULL3   4(AP), 4(AP), R0
        RET
        .END
```

Its options, `MYSHR.OPT`, put the vector first and set its version rule:

```text
! MYSHR.OPT -- options for the shareable image
CLUSTER=TRANSFER_VECTOR,,,VECTOR
GSMATCH=LEQUAL,1,1000
```

A program that uses it, `MAIN.MAR`:

```asm
        .TITLE  MAIN    Calls MYSHR's routines
        .PSECT  DATA, WRT, NOEXE, LONG
CTR:    .ASCID  /double(!UL) = !UL, square = !UL/
BUF:    .BLKB   80
DSC:    .LONG   80
        .ADDRESS BUF
        .PSECT  CODE, NOWRT, EXE, LONG
        .ENTRY  MAIN, ^M<R2,R3>
        PUSHL   #7
        CALLS   #1, G^DOUBLE
        MOVL    R0, R2
        PUSHL   #7
        CALLS   #1, G^SQUARE
        MOVL    R0, R3
        $FAO_S  CTRSTR=CTR, OUTLEN=DSC, OUTBUF=DSC, P1=#7, P2=R2, P3=R3
        PUSHAQ  DSC
        CALLS   #1, G^LIB$PUT_OUTPUT
        RET
        .END    MAIN
```

and its options file, `MAIN.OPT`, one line: `MYSHR/SHAREABLE`.

Build and run them:

```text
$ MACRO VECTOR
$ MACRO ROUTINES
$ LINK/SHAREABLE=MYSHR VECTOR,ROUTINES,MYSHR/OPTIONS
$ MACRO MAIN
$ DEFINE MYSHR DUA1:[SHR]MYSHR.EXE
$ LINK MAIN,MAIN/OPTIONS
$ RUN MAIN
double(7) = 14, square = 49
```

The logical name `MYSHR` tells both `LINK` and `RUN` where the image is.
(Without it, both look in `SYS$SHARE`, which you can define to a
directory of shareable images.) At run time, the image activator finds
`MYSHR`, checks its `GSMATCH` against the one `MAIN` was linked with,
places it in the process's memory, and connects `MAIN`'s calls to it.

`GSMATCH` decides which later versions of the shareable image a program
accepts: `ALWAYS` any; `EQUAL` the same major and minor ids; `LEQUAL` the
same major id and a minor id at least the program's. A mismatch stops the
activation with `%SYSTEM-F-SHRIDMISMAT`. Without `GSMATCH`, the ident
comes from the link time, so programs must be relinked whenever the
shareable image is.

`LINK` can also search a *shareable image library* for the images that
define symbols, so programs needn't name them:

```text
$ LIBRARY/CREATE/SHARE SHRLIB MYSHR.EXE
$ DEFINE LNK$LIBRARY DUA1:[SHR]SHRLIB.OLB
$ LINK/EXECUTABLE=MAIN2 MAIN
$ RUN MAIN2
double(7) = 14, square = 49
```

A shareable image can't be run itself: `RUN MYSHR` is `%DCL-E-NOTFR`,
"no transfer address", as on VMS.

### Traceback and debugging

By default (`/TRACEBACK`), the image carries a debug symbol table built
from the objects' traceback records: module and routine names and line
numbers, which the debugger's `SHOW CALLS` uses. With `MACRO/DEBUG` and
`LINK/DEBUG`, it also carries the full debugger records (every symbol,
its type, the source line table), and `RUN` starts it under the debugger.

The traceback records also give a failing program its symbolic stack
dump: a warning, error, or severe condition that no handler of the
program's takes is shown with a line for each call frame, from the
innermost to the main routine, naming the module, the routine, and,
for an image linked `/DEBUG`, the listing line (section 8, example 5).
A warning or an error then goes on; a severe condition ends the image.
As on VMS, a PC more than 3FF bytes past the routine before it is named
by its psect instead, and only the main image's PCs are named: one in a
shareable image or LIBRTL has blank columns. Under the debugger an
unhandled condition breaks into it instead, with no dump.

A condition's message and its dump go where VMS's `$PUTMSG` writes:
to `SYS$ERROR`, and to `SYS$OUTPUT` too when the two name different
places. A success message goes to `SYS$OUTPUT` only, and a `SYS$OUTPUT`
file the program has written to itself gets none of them:

```
$ DEFINE/USER_MODE SYS$OUTPUT FAIL.OUT
$ DEFINE/USER_MODE SYS$ERROR FAIL.ERR
$ RUN FAIL
```

leaves the message and dump in both files if the program wrote nothing
to `SYS$OUTPUT`, and in `FAIL.ERR` alone if it did. What a program writes
to a `SYS$OUTPUT` file named this way goes at the end of the file if it's
there already, as VMS's `LIB$PUT_OUTPUT` writes it; only a file that isn't
there is made.

---

## 10. The librarian

`LIBRARY` creates and maintains VMS's kinds of library, laid out
as VMS's librarian lays them out, so libraries move freely between govax
and VMS:

- **Macro libraries** (`.MLB`), which `MACRO` searches for macros;
- **Object libraries** (`.OLB`), which `LINK` searches for modules;
- **Shareable image libraries** (`.OLB`, made with `/SHARE`), which `LINK`
  searches for the shareable images that define symbols;
- **Text libraries** (`.TLB`, made with `/TEXT`), which FORTRAN's
  `INCLUDE '(module)'` reads;
- **Help libraries** (`.HLB`, made with `/HELP`), of help modules in VMS's
  format.

```text
LIBRARY library [input[,...]]
        /CREATE[=(option:n,...)]  /INSERT  /REPLACE  /DELETE=(module,...)
        /EXTRACT=(module,...)  /OUTPUT=file  /LIST[=file]  /FULL  /NAMES  /HISTORY  /WIDTH=n
        /DATA=REDUCE|EXPAND
        /HELP  /MACRO  /OBJECT  /SHARE  /TEXT  /NOSQUEEZE  /SELECTIVE_SEARCH  /LOG
```

| Qualifier | Meaning |
| --- | --- |
| `/CREATE` | Make a new library (a new version on a volume), then insert any input files. `/CREATE=(BLOCKS:n,GLOBALS:n,HISTORY:n,KEYSIZE:n,MODULES:n)` gives its sizes; `BLOCKS` is the blocks the file is given (100 by default), if the volume has room for them. |
| `/INSERT` | Insert modules; one already there is a warning and is left as it was (`%LIBRAR-W-DUPMODULE` in a help library; in a text library, an error that ends the command). |
| `/REPLACE` | Replace modules of the same names, inserting the rest. The default when input files are given. |
| `/DELETE=(...)` | Delete modules (wildcards `*` and `%` allowed). |
| `/EXTRACT=(...)` | Copy modules out to `/OUTPUT=file` (default: the library's name, type `.MAR`, `.OBJ`, `.TXT`, or `.HLP`). `/OUTPUT=SYS$OUTPUT` shows a text, macro, or help module. |
| `/LIST[=file]` | List the library's header and modules. `/FULL` adds idents, insertion times, and symbol counts; `/NAMES` lists each object module's global symbols; `/HISTORY` adds the library's update history. |
| `/DATA=REDUCE`, `/DATA=EXPAND` | Write the library again, as a new version laid out afresh, in the DCX data-reduced format or not. govax's reduced library has an empty DCX map, so its records are stored as they are (VMS reads it, and govax reads VMS's). |
| `/HELP`, `/MACRO`, `/OBJECT`, `/SHARE`, `/TEXT` | The kind of new library (object by default, whatever the file's type, as on VMS). An existing library keeps its own kind. |
| `/NOSQUEEZE` | Keep macros' comments and trailing blanks, which are removed by default. |
| `/SELECTIVE_SEARCH` | Mark inserted object modules for selective search. |

The input files are macro sources (`.MAR`: one module per macro), objects
(`.OBJ`: one module per object module), shareable images (`.EXE`), or text
files (`.TXT`: one module per file, of its records exactly as they are). A
text module is named for its file, in capitals, or by a `/MODULE=name` after the
file's name, up to the library's 39 characters: `LIBRARY/TEXT MYDEFS TIMES.TXT/MODULE=$TIMES`.

Help files (`.HLP`) hold one module per level-1 key. A key line is a level
number, a blank, and the key (`1 COPY`, `2 Qualifiers`); every other line is
text, and the text before the first key line is dropped. A module is named by
its level-1 key, in the case the file has it, up to the library's key length
(15 characters by default; more with `/CREATE=(KEYSIZE:n)`), and a help
library's names are matched whatever their case. Each key may be at most one
level below the one before it. A bad key line is VMS's message
(`%LIBRAR-E-ILLKEYLVL`, or `%LIBRAR-E-KEYNAMLNG` for a name too long), and ends
that file's reading but not the command: the file's modules before it go in,
and so do the other files'.

A new library is laid out whole, and an existing one changed in place, as
VMS's librarian does each: an inserted or replaced module goes into new data
blocks, a replaced or deleted module's data is deleted, and the change is
recorded in the library's update history, a record for each kind of change
(`LIBRARY/LIST/HISTORY` shows them). The libraries match VMS's byte for byte
(but for times), changed or not. The library is written only when every step
has succeeded, so an error leaves it as it was (a help file's bad key line,
which VMS's librarian goes on from, is the exception). VMS's `/COMPRESS`
isn't here.

```text
$ LIBRARY/CREATE/LOG MATHLIB ROUTINES
%LIBRAR-S-INSERTED, module ROUTINES inserted in DUA1:[SHR]MATHLIB.OLB;1
$ LIBRARY/LIST/FULL/NAMES MATHLIB
Directory of OBJECT library DUA1:[SHR]MATHLIB.OLB;1 on 20-OCT-2026 10:10:06
Creation date:  20-OCT-2026 10:10:06      Creator:  GOVAX Librarian
Revision date:  20-OCT-2026 10:10:06      Library format:   3.0
Number of modules:      1                 Max. key length:  31
Other entries:          2                 Preallocated index blocks:     49
Recoverable deleted blocks:      0        Total index blocks used:        2
Max. Number history records:      20      Library history records:        0

Module ROUTINES         Ident 0                Inserted 20-OCT-2026 10:10:06 2 symbols
DOUBLE                           SQUARE

$ LINK MAIN,MATHLIB/LIBRARY
$ LIBRARY/EXTRACT=ROUTINES/OUTPUT=COPY.OBJ MATHLIB
$ LIBRARY/DELETE=ROUTINES MATHLIB
```

A macro library:

```text
$ LIBRARY/CREATE/MACRO MYMAC MYMAC.MAR
$ LIBRARY/REPLACE/MACRO MYMAC NEWMACS.MAR      ! update some macros
$ MACRO PROG+MYMAC/LIBRARY
```

A text library, for FORTRAN ([section 14.4](#144-source-lines)):

```text
$ LIBRARY/CREATE/TEXT MYDEFS LIMITS.TXT,TIMES.TXT/MODULE=$TIMES
$ LIBRARY/TEXT/EXTRACT=$TIMES/OUTPUT=OUT.TXT MYDEFS
$ FORTRAN PROG+MYDEFS/LIBRARY
```

A help library:

```text
$ LIBRARY/CREATE/HELP MYHELP TOOLS.HLP,NOTES.HLP
$ LIBRARY/LIST/HELP MYHELP
$ LIBRARY/HELP/EXTRACT=TOOLS/OUTPUT=SYS$OUTPUT MYHELP
```

HELP reads a help library as VMS's HELP does. `/LIBRARY=` names it (the
default directory and type are `SYS$HELP:` and `.HLB`); without
`/NOPROMPT` HELP then prompts `Topic?` and `TOOLS Subtopic?` for more,
Return going up a level and Ctrl/Z ending it. A library named by
`HLP$LIBRARY`, `HLP$LIBRARY_1`, and so on (in the process, group, and
system tables) is searched when the main library has no such topic, and
`@name` at a `Topic?` prompt moves into one. In a command procedure the
answers to the prompts are the data lines after the command.

```text
$ DEFINE HLP$LIBRARY DUA1:[WORK]MYHELP
$ HELP/LIBRARY=DUA1:[WORK]OTHER TOOLS
```

With no `/LIBRARY`, HELP reads `SYS$HELP:HELPLIB.HLB`, the system
volume's, or govax's internal copy when there's no system volume; the
debugger's HELP reads the library the logical name `DBG$HELP` names, or
`SYS$HELP:DBG$HELP.HLB`, the same way, and AUTHORIZE's HELP reads
`SYS$HELP:UAFHELP.HLB`, a module for each of its commands.
`@SYS$SOURCES:BUILDHELP` rebuilds all three from their help files in
`SYS$SYSROOT:[SYSHLP.SOURCES]` ([Appendix E](#appendix-e-customizing-the-system-from-source)). `HELP GOVAX` says what govax is, and who wrote it. A module you add to `HELPLIB.HLB` with
`LIBRARY/HELP`, or change there, is kept when a newer govax refreshes the
library with its own modules; a changed one it would have replaced is
reported once, with `%MOUNT-I-SYSKEPT` naming the module.

#### Writing help modules

A help file is VMS's: lines of text, some of them **key lines**, a level
number from 1 to 9, a blank, and the key. Each key line starts a topic one
level below the key line before it (a level may not be skipped), and the
text after it, up to the next key line, is the topic's. Each level-1 key
is a module of the library, named by its key; text before the first key
line is dropped. A line whose digit isn't followed by a blank (`2Note`) is
text.

```text
1 TOOLS
   TOOLS lists the tools on the work volume.

   Format

     TOOLS [name]

2 Parameters

 name

   The tool to describe.  Without one, every tool is listed.

2 Qualifiers
/BRIEF

   Gives each tool's name only.

/OUTPUT=file

   Writes the list to file.

2 Examples

   $ TOOLS/BRIEF
```

HELP shows a topic's keys first, each a line, then its text, moved right
two columns for each level, then `Additional information available:` and
its subtopics. A line with `/` in column 1 is a **qualifier line**: it
starts a small topic of its own inside the topic it's in, found both
there and one level up, so `HELP TOOLS /BRIEF` and `HELP TOOLS Qualifiers
/BRIEF` both show the text under `/BRIEF`. A parameter's name under
`Parameters`, written in column 1 with no digit, is text, not a key. Keys
match whatever their case, and abbreviated: an exact key wins, and
otherwise every key a word abbreviates is shown. `*` and `%` match within a
key, and `KEY...` shows a topic with everything under it. A library's HELP
module, if it has one, is what HELP with no topic shows above the list of
topics.

govax's help text follows the form of VMS's modules: a command's level 1
is what it does and its format, with `Parameters`, `Description`,
`Qualifiers` (a `/` line for each), and `Examples` below it; a command
with subcommands has a level-2 topic for each; and a verb whose qualifier
chooses what it does (ANALYZE, INITIALIZE) has a level-2 topic keyed by
each such qualifier (`2 /IMAGE`). Its sources are in
`SYS$SYSROOT:[SYSHLP.SOURCES]`, a file for each level-1 topic, so a module of your
own can be written beside them and put in `HELPLIB.HLB` with
`LIBRARY/HELP SYS$HELP:HELPLIB SYS$SYSROOT:[SYSHLP.SOURCES]MINE.HLP` (a refresh by a
newer govax keeps it), or kept in a library of its own that `HLP$LIBRARY`
names.

Programs reach help and every other kind of library through the LBR$
routines (Appendix B): `LBR$OUTPUT_HELP` is the same HELP, prompts and all,
over a program's own output and input routines.

### Analyzing objects and images

`ANALYZE/OBJECT` and `ANALYZE/IMAGE` describe object and image files
(`ANALYZE/RMS_FILE`, with the file commands, describes RMS files) in
the same words and page layout as VMS's `ANALYZE`, which is useful for
seeing exactly what the assembler or linker produced.

```text
ANALYZE/OBJECT file[,...] [/OUTPUT[=file]] [/INCLUDE=(module,...)]
               [/MHD] [/GSD] [/TIR] [/TBT] [/DBG] [/LNK] [/EOM]
ANALYZE/IMAGE  file[,...] [/OUTPUT[=file]] [/HEADER] [/FIXUP_SECTION]
```

`ANALYZE/OBJECT` shows each record of an object module (or of an object
library's modules): headers, the global symbol directory, every text and
relocation command, traceback and debugger records, and end of module.
The record-type qualifiers show only those kinds. `ANALYZE/IMAGE` shows
an image's header, its image sections, and its fixup section (the
shareable images it uses and its references to them). Errors in a file
are flagged with `***` and counted at the end.

```text
$ ANALYZE/OBJECT/GSD ROUTINES
Analyze Object File                          20-OCT-2026 10:10:06.53   Page 1
DUA1:[SHR]ROUTINES.OBJ;1
ANALYZ V07-04

This is an OpenVMS VAX object file
...
        1)  Entry Point Symbol and Mask Definition (GSD$C_EPM)
                data type: DSC$K_DTYPE_Z (0)
                ...
                entry mask: <>
                symbol: "DOUBLE"
```

From the host: `govax analyze ./routines.obj`, `govax analyze --image
--header ./prog.exe`.

---

## 11. Running programs

### RUN

```text
RUN [/DEBUG | /NODEBUG] [/NOEXECUTE] [/[NO]INIT] image[/HOST]
```

`RUN` finds the image (default type `.EXE`) by the file name rules of
section 5, activates it and the shareable images it uses, and runs it
from its transfer address. When the image exits, `$STATUS` is its exit
status: the R0 its main routine returned, or the status it passed to
`$EXIT`. A failure's message is shown.

A program that lists initialization routines for `LIB$INITIALIZE` has them
called first, in the order listed, as on VMS: their addresses in the program
section `LIB$INITIALIZE`, and a reference to the routine of that name, which
LINK takes from `STARLET.OLB` or, with none, from govax:

```text
        .PSECT  LIB$INITIALIZE, NOPIC,USR,CON,REL,GBL,NOSHR,NOEXE,RD,NOWRT,LONG
        .ADDRESS        SETUP
        .EXTERNAL       LIB$INITIALIZE
```

Each routine is called with the argument list `LIB$INITIALIZE` was called
with, its first argument the init-coroutine (a routine that calls it has the
rest of the list and the program run then, and gets the program's status
back): a main image's six arguments, those VMS gives a main program (the
CLI's coroutine, the image header, and its file's information are 0 in
govax; the link flags are the image's), and a shareable image's one, as VMS
7.1 calls them. The program then gets the six arguments too (without
initialization routines govax calls it with none).

A shareable image's own are called before the program's: LINK/SHAREABLE
marks such an image's header (`IHD$V_INISHR`, with the routine's address in
its initialization list), as VMS's LINK did for DECC$SHR.EXE, and only a
marked image is initialized. A shareable image's transfer address, which
LINK keeps from a module's `.END` as VMS's does, is never called, and RUN of
a shareable image is `NOTFR`. `RUN/NOINIT` leaves them all out, for testing
a run-time library.

```text
$ RUN HELLO
Hello, world!
$ RUN "/Users/me/vax/fact.exe"
$ RUN/DEBUG FACT
```

`RUN` gives the image no command text. To pass it some, use a foreign
command or `MCR`, or from the host shell, `govax run image text...`:

```text
$ ECHO :== $DUA1:[TOOLS]ECHO.EXE
$ ECHO one   two "Three"
ONE TWO "Three"
$ MCR DUA1:[TOOLS]ECHO via mcr
VIA MCR
$ govax run echo.exe Hello there, '"Mixed Case"'
Hello there, "Mixed Case"
```

(A foreign command's text is treated as DCL treats parameters:
uppercased and compressed unless quoted. `govax run` passes the host
shell's words as they are.)

While an image runs, **Ctrl/C** stops it and returns to the prompt (or
delivers a Ctrl/C AST, if the program asked for one). `STOP` at the next
prompt ends an image Ctrl/C left stopped.

### How an image is activated

When `RUN` starts an image, govax does what VMS's image activator does:

1. **Reads the image header**: its image sections (code, data,
   demand-zero, the user stack), transfer addresses, and the list of
   shareable images it was linked against.
2. **Finds each shareable image**, and the ones they use in turn:
   1. A shareable image govax provides itself (LIBRTL, LIBRTL2, MTHRTL, the C
      run-time library, and the other system images) are govax internal
      routines, unless you've defined a logical name of the image's name
      (`DEFINE LIBRTL DUA1:[X]LIBRTL.EXE`), which asks for that file
      instead.
   2. Otherwise its name is looked up with the default `SYS$SHARE:.EXE`,
      as on VMS: a logical name of the image's name, or `SYS$SHARE`
      (each element of a search list in turn). STARTUP.COM defines
      `SYS$SHARE` as the system volume's `[SYSTEM.SYSLIB]`, where
      `FTNRTL.EXE` is; to keep shareable images of your own on another
      volume, define it as a search list in `SYSTARTUP_VMS.COM`.
   3. Otherwise, the host: the `vax.library` directory, then the name as
      given.
   4. Last, an image built into govax (`FTNRTL.EXE`, when no copy of it
      was found).

   An image no rule finds stops the activation:

   ```text
   %DCL-W-ACTIMAGE, error activating image MYSHR
   -CLI-E-IMAGEFNF, image file not found _DUA0:[SYSTEM.][SYSLIB]MYSHR.EXE;
   ```

3. **Checks each shareable image's ident** against the program's `GSMATCH`
   (`%SYSTEM-F-SHRIDMISMAT` if they don't match). govax's internal library
   routines always match.
4. **Places the images** in the process's P0 space: the program at its
   base, each shareable image after it (or at its own base, if it was
   linked with one).
5. **Does the fixups**: fills in each image's references to the others,
   and sets each page's protection (code read-only).
6. **Creates the user stack** in P1 (`STACK=` pages, 20 by default;
   with paging off the stack is a fixed part of P1 instead) and
   calls the image at its transfer address (through `SYS$IMGSTA`, for an
   image linked `/TRACEBACK`).

With paging off, the image's pages are copied into memory. With paging
on, they're *mapped* from the image file and read in as they're touched,
as on VMS (section 13).

When the image exits, its exit handlers run, its user-mode logical names
and locks go, and its address space (P0, and the P1 pages it made) is
deleted, ready for the next image.

### How a program reaches VMS

A VAX program calls the system and the run-time library through fixed
addresses, as on VMS:

- **System services** are called at their entries in the *system service
  vector* (`SYS$QIOW`, `SYS$EXIT`, ...), in P1 space at the addresses VMS
  uses. Each entry holds a special instruction, `XFC` (the VAX's
  "extended function call", reserved for customer extensions), that
  passes control from the emulated VAX to govax's Go code for that
  service. The service reads its arguments from the program's argument
  list and returns a status in R0, exactly as VMS's would.
- **Run-time library routines** (`LIB$`, `STR$`, ...) are reached through
  the shareable image's transfer vector. govax puts a small *shim* at
  each entry: a stub that, again with `XFC`, hands the call to the Go
  routine. A few routines are written in VAX code in govax's microkernel
  instead.

To the program none of this is visible: it links and calls as on VMS.
The debugger's `SHOW SHIM` lists the shims.

### Running programs built on VMS

An image linked on VMS runs in govax if:

- it calls only system services and run-time routines govax provides
  (Appendices A and B);
- or it uses shareable images you can supply as files (your own, or VMS's
  own if you have them), which run as VAX code.

Copy the image into govax with `COPY/BINARY` (or mount the VAX disk it's
on), and run it:

```text
$ COPY/BINARY "prog.exe"/HOST DUA1:[WORK]PROG.EXE
$ RUN PROG
```

A program that calls a run-time routine govax doesn't have yet links and
starts, and the call signals:

```text
%SYSTEM-E-UNSUPPORTED, unsupported operation or function
-GOVAX-E-NOTIMPL, routine LIB$INSERT_TREE is not implemented in govax
```

A system service govax doesn't have does the same, naming `SYS$GETLUI` or
whichever it is. Handlers see these as any other condition; if nothing stops the
program, the call returns `SS$_UNSUPPORTED`.

Programs from VAX compilers also need their language's run-time library
(`FOR$`, `BAS$`, `PAS$`, `DECC$`); govax implements part of the C
library and none of the others, so such programs need those libraries'
images from a VMS system. govax uses a library's image when a logical
name of the library's own name leads to it (`DEFINE FORRTL
SYS$SHARE:FORRTL.EXE`). Without one, a call of a routine of the library
govax lacks signals as above, naming the library and the routine's
offset in its transfer vector:

```text
%SYSTEM-E-UNSUPPORTED, unsupported operation or function
-GOVAX-E-NOTIMPL, routine at BASRTL+^X518 is not implemented in govax
```

Images linked by VMS V1 (such as a FORTRAN program from 1978) run too.
They call the system through V1's system service vector at
`^X80000000`, which govax provides. They reach VMSRTL through global
sections at fixed addresses, so `SYS$SHARE:VMSRTL.EXE` (VMS 7's, from a
VMS system) is mapped there, with the libraries it uses after it.
`RUN/DEBUG` of one stops at its main program, as for any image; the
debugger names the language from the image's debug symbols (FORTRAN),
and so works in decimal.

A FORTRAN program run with VMS's FORRTL reads and writes the terminal
through its units 5 and 6 (SYS$INPUT and SYS$OUTPUT), with FORTRAN
carriage control: a `$` record is a prompt, which leaves the cursor at
its end for the reply, and a `+` record continues the line. Its
integer and floating-point edit descriptors (`I`, `O`, `Z`, `L`, `F`,
`E`, `D`, `G`) use govax's OTS$ conversions, as do the routines a
program may call itself (`OTS$CNVOUT`, `OTS$CVT_T_D`, `_F`, `_G`, and
`_H`). `SET DEBUG RMS` shows each RMS call
the program makes, with its file or record and status, which is the
quickest way to see why such a program's I/O fails.

### Processes

Each `RUN` runs the image in your own process, the console's (named
`SYSTEM`, PID `00000301`). Programs can create more processes, which run
alongside it:

- `SPAWN` and `LIB$SPAWN` create subprocesses that run DCL;
- `$CREPRC` creates a subprocess or detached process that runs an image
  (or, given `LOGINOUT.EXE` and an input file, DCL);
- `SUBMIT` queues a batch job, which runs as a detached process logged in
  to an account ([6.7 Batch queues](#67-batch-queues)).

They communicate through mailboxes, common event flags, global sections,
the lock manager, and shared files, as on VMS. `SHOW SYSTEM` lists them,
`STOP` deletes one, and the debugger's `SET PROCESS` lets you look at
one. Section 13 describes how they're scheduled.

### Privileges

A VMS process holds a set of *privileges*, each letting it do one kind of
thing VMS otherwise refuses: put names in the system logical name table
(SYSNAM), create a permanent mailbox (PRMMBX), affect another group's
processes (WORLD), and so on, 39 in all. govax checks every one VMS
checks, for system services, `$QIO` functions, run-time library routines,
lexical functions, and DCL commands alike, against the process's privileges
at the moment it asks.

A process has four privilege masks, each 64 bits, a bit per privilege:

| Mask | What it is |
| --- | --- |
| Authorized (AUTHPRIV) | The privileges the process may turn on. |
| Permanent (PROCPRIV) | The ones it has between images. |
| Image (IMAGPRIV) | The ones the running image was installed with (below). |
| Current (CURPRIV) | The ones it has now, and the only ones checked. |

`SHOW PROCESS/PRIVILEGES` shows the authorized and current masks,
`F$GETJPI` all four (`AUTHPRIV`, `PROCPRIV`, `IMAGPRIV`, `CURPRIV`), and
`F$PRIVILEGE` tests the current one. `SET PROCESS/PRIVILEGES=(name,...)`
and `F$SETPRV` turn privileges on and off for the process (`NOname` turns one
off, `ALL` and `NOALL` every one), and a program does it with `$SETPRV`:
temporarily, until its image exits, or permanently. A privilege the
process isn't authorized for isn't turned on unless it holds SETPRV:
`$SETPRV` turns on the others and returns `SS$_NOTALLPRIV`. When an image
exits, the current mask becomes the permanent mask again.

The console's process is `SYSTEM`, UIC `[1,4]` (unless `--user` logs it
in as another account), authorized for every privilege and holding them
all, so nothing is refused it until it turns
some off. Its UIC also puts it in the SYSTEM category of every object's
protection, which grants some things with no privilege at all: SYSTEM
writes the system logical name table by the table's protection, without
SYSNAM. What it keeps without a privilege is what an account in a system
group keeps on VMS.

```text
$ SET PROCESS/PRIVILEGES=(NOSYSNAM,NOSYSPRV,NOLOG_IO,NOPHY_IO)
$ DEFINE/SYSTEM/EXECUTIVE_MODE GREETING "HELLO"
$ SHOW LOGICAL/FULL GREETING
   "GREETING" [super] = "HELLO" (LNM$SYSTEM_TABLE)
$ SET TERMINAL/PERMANENT/WIDTH=80
%SET-W-NOTSET, error modifying TTA0:
-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation
```

The name went in by the table's protection, but at supervisor mode:
an executive-mode name needs SYSNAM, and without it VMS quietly makes
a name of the caller's mode. `/PERMANENT` needs LOG_IO or PHY_IO.

**What each privilege guards in govax.** A refusal is
`SS$_NOPRIV` ("insufficient privilege or object protection violation")
unless the table says otherwise; a DCL command shows it under its own
message, or alone.

| Privilege | Guards |
| --- | --- |
| SYSNAM | Writing the system logical name table past its protection; any logical name at a mode inner to the caller's (else made at the caller's mode, silently); `MOUNT` and `DISMOUNT` (every volume govax mounts is known to every process) |
| GRPNAM | Writing your group's logical name table past its protection |
| SYSPRV | Every object's SYSTEM category: files, logical name tables (shareable ones are made in `LNM$SYSTEM_DIRECTORY`, so making one needs it, or a system UIC), mailboxes, sections; the name of a permanent mailbox |
| BYPASS, READALL, GRPPRV | File protection (section 5) and other objects' protection; BYPASS or SYSPRV for another's mailbox's `IO$_SETPROTECTION` |
| GROUP, WORLD | Another process: `$WAKE`, `$SCHDWK`, `$CANWAK`, `$SUSPND`, `$RESUME`, `$SETPRI`, `$GETJPI`, `$FORCEX`, `$DELPRC`, and from DCL `STOP`, `SET PROCESS`, `SHOW PROCESS`, `F$GETJPI`, and `F$PID`. GROUP (or WORLD) for one in your own group, WORLD for any other; a system UIC gets nothing extra. `$GETLKI` of another group's lock needs WORLD (`SS$_NOWORLD`) |
| ALTPRI | A priority above your base: `$SETPRI` and `$CREPRC` lower it to your base without complaint, and `SET PROCESS/PRIORITY` says `%SET-E-NOTSET, need ALTPRI privilege to elevate above base priority` |
| TMPMBX, PRMMBX | `$CREMBX` of a temporary or permanent mailbox; PRMMBX for `$DELMBX`, from any mode but kernel |
| PRMCEB | A permanent common event flag cluster, and `$DLCEFC` of one another process made |
| SYSGBL, PRMGBL | A system-wide, or permanent, global section: `$CRMPSC` and `$DGBLSC` |
| SYSLCK | `$ENQ` and `$GETLKI` of a system-wide resource from user or supervisor mode (`SS$_NOSYSLCK`) |
| DETACH, CMKRNL | `$CREPRC` with a UIC other than yours, or a batch or network process |
| SETPRV | `$CREPRC` giving the new process privileges you lack (else cut to yours); `$SETPRV` of one you aren't authorized for (`SS$_NOTALLPRIV`) |
| PSWAPM | `$LCKPAG`, `$SETSWM`, and `$CREPRC`'s `PRC$M_PSWAPM` |
| ACNT | `$CREPRC`'s `PRC$M_NOACNT` |
| NETMBX | `$CREPRC` of a network process |
| OPER | `$SNDOPR`'s operator functions, `$BRKTHRU` to another user or to every terminal (`SS$_NOOPER`) |
| LOG_IO, PHY_IO | A disk's logical block I/O (either) and physical block I/O (PHY_IO); a terminal's `IO$_SETCHAR` and `SET TERMINAL/PERMANENT` (either) |
| CMKRNL, CMEXEC | `$CMKRNL` (CMKRNL), `$CMEXEC` (either); `INSTALL ADD` and `REMOVE` (CMKRNL, `%SYSTEM-F-NOCMKRNL`) |
| VOLPRO | `INITIALIZE/CONTAINER` over a container that already exists |

A caller already in an inner mode needs no privilege for `$CMKRNL`,
`$CMEXEC`, `$SETPRV`, `$ENQ`'s and `$GETLKI`'s SYSLCK (executive and
kernel), and `$DELMBX` (kernel only); every other check applies from
every mode, as VMS 7.1 was found to apply it. `SHOW SYSTEM` lists every
process to everyone, as VMS's does: there, SHOW is installed with WORLD.
The machine's own commands (section 6.10) ask for no privilege, but only
the console's process may use them.

**Installed images.** `INSTALL ADD file/PRIVILEGED=(name,...)` puts an
image on the *known file list*: whoever runs it, its privileges are its
image privileges, turned on in the current mask while it runs and gone
when it exits. That's how a program a system manager trusts does for any
user what needs a privilege the user hasn't got. `INSTALL LIST [/FULL]`
shows the list and `INSTALL REMOVE` takes an entry away; ADD and REMOVE
need CMKRNL. An entry is for the version of the file installed, on a
mounted volume, and the list lasts as long as the session. The other
qualifiers (`/OPEN`, `/SHARED`, `/HEADER_RESIDENT`, ...) are recorded and
listed, and change nothing. `HELP INSTALL` has the details.

**Watching the checks.** `SET DEBUG PRIVILEGES` (or `vax.debug.privileges`)
writes a line for each decision: the process, the caller's mode, the
operation, what it needs, and the answer. Where a logical name table's
protection may grant the operation first, its answer is a line too:

```text
$ SET DEBUG PRIVILEGES
$ DEFINE/GROUP/EXECUTIVE_MODE COLOR "BLUE"
DEBUG(PRIVILEGES): 00000301 SUPERVISOR mode: logical name: a mode inner to the caller's (needs SYSNAM): refused, SS$_NOPRIV
DEBUG(PRIVILEGES): 00000301 SUPERVISOR mode: logical name: write LNM$GROUP_000001: by its protection [1,*] (S:RWCD,O:R,G:R,W), granted, has RWCD (system,group,ownership); no privilege asked
$ SET DEBUG NOPRIVILEGES
```

The name was made at supervisor mode, DCL's: the first line is why.
An account of your own (section 5's [Accounts and logging
in](#accounts-and-logging-in)) shows what an unprivileged user is refused;
a process with another UIC also comes from `$CREPRC` (section 11's
[Processes](#processes)). `$SETIME`, `$MOUNT`, `$DISMOU`, and the rights
and UAF services aren't there to check.

### Limits

From the host shell, `--instruction-limit` and `--time-limit` stop a
program that runs too long (exit status 124). At the prompt, Ctrl/C does.

---

## 12. The debugger

govax's debugger is modeled on the VMS debugger: its commands, its
syntax, and its output follow VMS's, and it was checked against VMS 7.3
debugger sessions. It also has commands of its own for looking at the
machine underneath (registers, page tables, the translation buffer).

The debugger has its own prompt, `DBG>`, and its own commands. DCL's
commands aren't available there; `EXIT` returns to `$`.

### Starting the debugger

There are three ways in:

- **`RUN/DEBUG image`**, or `RUN` of an image linked `/DEBUG`: the image is
  loaded and stopped at the first instruction of its main routine.
  (`RUN/NODEBUG` runs a `/DEBUG` image without the debugger.)
- **`DEBUG`** at the `$` prompt: a session on the machine as it is,
  with nothing running, for examining memory, setting breakpoints, or
  assembling code.
- **A breakpoint** reached while a program runs from the debugger.

Each `RUN` starts its image with a fresh debugger, as VMS gives each
image a debugger of its own: the breakpoints, tracepoints, and
watchpoints an earlier session set (every kind, `SET TRACE/INSTRUCTION`
and `SET BREAK/FAULT` among them), and its `SET STEP` defaults, are
gone, whether or not the new image runs under the debugger. The display
settings (`SET MODE`, `SET TYPE`) stay. The radix is the main module's
language's, as on VMS: hexadecimal for MACRO, decimal for FORTRAN, so a
FORTRAN program's instructions show `MOVAL L^11720,R11`; `SET RADIX`
changes it and `CANCEL RADIX` goes back to it. Before the new image
starts, an earlier one that was stopped and never exited is run down.

For source-line debugging, assemble with `/DEBUG` and link with
`/DEBUG`:

```text
$ MACRO/DEBUG FACT
$ LINK/DEBUG FACT
$ RUN FACT

         GOVAX DEBUG

%DEBUG-I-INITIAL, Language: MACRO, Module: FACT
DBG>
```

A period inside a name is part of the name, in any position but the first:
`EXAMINE T.I` and `EXAMINE E.` read those symbols, and `MOD\R.TN\LOC.AL` is a
path. A period that starts an operand is "the contents of", so `.T.I` is the
contents of `T.I`, as VMS's debugger has it. `SET LANGUAGE FORTRAN` changes
this as it does on VMS: there `X.Y` selects a record's component, and `R.X`
is `X` in routine `R`. It also makes the radix decimal.

### A session

Using the factorial program from section 8, stop in `FACTORIAL` when its
argument is 3, look around, and step:

```text
DBG> SET BREAK FACTORIAL WHEN (.(AP+4) EQL 3)
DBG> SHOW BREAK
breakpoint at routine FACT\FACTORIAL
   when (.(AP+4) EQL 3)
DBG> GO
 1! = 1
 2! = 2
break at routine FACT\FACTORIAL
    34:         MOVL    4(AP), R0               ; n
DBG> EVALUATE/DECIMAL .(AP+4)
3
DBG> SHOW CALLS
 module name     routine name      line                rel PC           abs PC
*FACT            FACTORIAL           34               00000002         00000466
*FACT            FACT                20               00000015         00000415
DBG> STEP
stepped to FACT\FACTORIAL\%LINE 35
    35:         CMPL    R0, #1
DBG> STEP
stepped to FACT\FACTORIAL\%LINE 36
    36:         BLEQ    20$                     ; 0! = 1! = 1
DBG> EXAMINE/INSTRUCTION .PC
FACT\FACTORIAL\%LINE 36:        BLEQ     FACT\FACTORIAL\%LINE 41
DBG> STEP/RETURN
stepped on return from FACT\FACTORIAL\%LINE 36 to FACT\FACTORIAL\%LINE 40
    40:         RET
DBG> EXAMINE/DECIMAL R0
FACT\FACTORIAL\%R0:     6
DBG> SHOW REGISTERS

    Registers:

    R0:  00000006      R4:  00000000     R8:  00000000     AP:  7FDFFFC4
    R1:  00000000      R5:  00000000     R9:  00000000     FP:  7FDFFFB0
    R2:  00000003      R6:  00000000     R10: 00000000     SP:  7FDFFFB0
    R3:  00000000      R7:  00000000     R11: 00000000     PC:  0000047B

    PSL: 03C00000
         PSW:  C=0, V=0, Z=0, N=0, T=0, IV=0, FU=0, DV=0
         PRIV: IPL=0, CUR_MOD=USER, PRV_MOD=USER, FPD=0, TP=0, CM=0
DBG> CANCEL BREAK/ALL
DBG> SET WATCH RESULT
DBG> GO
watch of FACT\RESULT at FACT\%LINE 21
    21:         MOVL    R0, RESULT
   old value: 00000002
   new value: 00000006
break at FACT\%LINE 22
    22:         MOVL    #80, OUTDSC             ; reset the buffer's length
DBG> CANCEL WATCH/ALL
DBG> GO
 3! = 6
 ...
10! = 3628800
%DEBUG-I-EXITSTATUS, is '%SYSTEM-S-NORMAL, normal successful completion'
DBG> EXIT
$
```

After the program exits, the debugger stays, as VMS's does, until you
`EXIT`.

### Expressions and locations

An address or value is an expression:

| Form | Meaning |
| --- | --- |
| `200`, `^D512`, `%HEX 10` | numbers, in the input radix (the language's, hexadecimal for MACRO, unless `SET RADIX` says otherwise); `^X`, `^D`, `^O`, `^B` force one |
| `COUNT`, `FACTORIAL` | a program's symbol (data, label, or routine) |
| `FACT\FACTORIAL\20$` | a path name: module, routine, label |
| `%LINE 34`, `FACT\%LINE 34` | the code of a source line |
| `R0` ... `R11`, `AP`, `FP`, `SP`, `PC`, `PSL` | registers |
| `.address`, `.(AP+4)` | the contents of a location |
| `+ - * /`, `EQL NEQ LSS LEQ GTR GEQ`, `AND OR NOT` | operators |
| `.` `%CURLOC`, `^` `%PREVLOC`, `\` `%CURVAL` | the current location, the one before it, and the last value shown |
| `A:B` | a range, for `EXAMINE` |

### Commands

**Running**

| Command | Meaning |
| --- | --- |
| `GO [address]` | Run until a breakpoint, the end, or Ctrl/C. |
| `STEP [n]` | Step a line (or `n`); `/INSTRUCTION` a single instruction; `/INTO` into calls (the default is `/OVER`); `/RETURN` to the routine's `RET`. |
| `SET STEP keyword` | Change `STEP`'s defaults: `LINE`/`INSTRUCTION`, `OVER`/`INTO`, `[NO]SILENT`, `[NO]SOURCE`. |
| `CALL routine [(args)]` | Call a routine, as `CALLS` would; it runs until it returns, a breakpoint stops it, or Ctrl/C. |

**Eventpoints**

| Command | Meaning |
| --- | --- |
| `SET BREAK address` | Stop before the instruction at `address` (a routine's name means after its entry mask). |
| `SET BREAK/CALL`, `/BRANCH`, `/LINE`, `/RETURN routine`, `/INSTRUCTION[=(op,...)]`, `/EXCEPTION` | Stop at each instruction of a kind, or when an exception is signaled. |
| `SET TRACE ...` | As `SET BREAK`, but report and go on. |
| `SET WATCH location` | Stop after an instruction changes it. |
| `... /AFTER:n`, `/TEMPORARY`, `WHEN (cond)`, `DO (cmd;...)` | Skip the first `n`, remove after the first stop, stop only when true, run commands at the stop. |
| `SHOW BREAK`, `SHOW TRACE`, `SHOW WATCH` | List them. |
| `CANCEL BREAK [/ALL] [address]`, ... | Remove them. |

**Examining and changing**

| Command | Meaning |
| --- | --- |
| `EXAMINE [/type] location[,...]` | Show data, typed by the program's symbols or a qualifier: `/BYTE`, `/WORD`, `/LONGWORD`, `/QUADWORD`, `/OCTAWORD`, `/FLOAT`, `/D_FLOAT`, `/G_FLOAT`, `/H_FLOAT`, `/PACKED:n`, `/ASCII:n`, `/ASCIC`, `/ASCIZ`, `/ASCID`, `/DATE_TIME`, `/CONDITION_VALUE`, `/PSL`, `/PTE`; and `/HEX`, `/DECIMAL`, `/OCTAL`, `/BINARY`. |
| `EXAMINE/INSTRUCTION location` | Disassemble, with symbolic names; `/OPERANDS` explains each operand. With no location, the instruction after the last one shown. An address in a shareable image with no symbols is named `SHARE$image+offset`. |
| `DEPOSIT [/type] location = value` | Change memory or a register. `DEPOSIT/INSTRUCTION .PC = 'MOVL #1,R0'` assembles an instruction in place. `DEPOSIT/WORD PSL = 10` changes the PSL's low word, here setting T; DEPOSIT changes only the low word. |
| `EVALUATE [/radix] expr` | Show a value; `/ADDRESS` an address; `/CONDITION_VALUE` a status's message. |
| `SYMBOLIZE address` | The names for an address. |
| `SHOW CALLS`, `SHOW STACK` | The call frames. |
| `SHOW REGISTERS`, `SHOW PSL`, `SHOW name` | Registers, including privileged ones (`SHOW P0BR`). |
| `SHOW IMAGE [/FULL]` | The loaded images; `/FULL` shows their sections, protections, and page states. |
| `SHOW MODULE [names] [/SHARE]`, `SHOW SYMBOL pattern [/ADDRESS] [/TYPE]`, `SHOW SCOPE` | The program's debug symbols. `SHOW MODULE` is the current image's, with a language column when the modules' languages differ, and `/SHARE` adds a line for each other image; `SHOW SYMBOL` lists the set modules' symbols, then the image's globals. |
| `SET SCOPE location[,...]`, `SET SCOPE/MODULE module`, `SET SCOPE/CURRENT n`, `CANCEL SCOPE` | Where names are looked up, and whose registers `EXAMINE`, `DEPOSIT`, and `EVALUATE` see. A location is a call level's number (0 the routine the program is in, 1 its caller, ... as `SHOW CALLS` lists them), a routine or module (`DBG89\REC`), or `\`. An outer level's registers are the ones it had when it made its call, from the call frames (its R0 and R1 are gone, and a `DEPOSIT` to a register a frame saved goes into the frame). `/CURRENT` picks a level of the default list until the program goes on; `SHOW SCOPE` marks it with `*`. A name may carry its own scope: `1\R2`, `REC 1\%R2` (REC's second activation from the innermost), `0\Y`. `%CURRENT_SCOPE_ENTRY`, `%NEXT_SCOPE_ENTRY`, and `%PREVIOUS_SCOPE_ENTRY` are the default list's numbers. |
| `SET IMAGE image` | Makes an image the current one, which `SHOW IMAGE` marks with a `*`. |
| `EXAMINE/SOURCE location`, `TYPE [module\]line[:line]` | Source lines, by a location's code or by number. |

**Settings**

| Command | Meaning |
| --- | --- |
| `SET RADIX [/INPUT\|/OUTPUT] radix` | Decimal, hexadecimal, octal, or binary. |
| `SET MODE [NO]SYMBOLIC`, `OPERANDS`, `[NO]LINE` | Display modes. |
| `SET TYPE [/OVERRIDE] type` | The default type for `EXAMINE` and `DEPOSIT`. |
| `SET SOURCE [/MODULE=name] dir,...` | Where to find source files, of every module or of one; `SHOW SOURCE` and `CANCEL SOURCE [/MODULE=name]`. |
| `@file` | Run debugger commands from a file (`.COM` when it has no type); with `SET OUTPUT VERIFY` each line is echoed as it runs. |
| `SET LOG file`, `SET OUTPUT [NO]LOG,[NO]VERIFY,[NO]TERMINAL` | Log the session (to `DEBUG.LOG` unless `SET LOG` names another file): each command as read, and every output line after a `!`, so the log can be run with `@`. |
| `SHOW LOG`, `SHOW OUTPUT` | Whether the session is logged, and the other output settings. |
| `EXIT`, `QUIT` | End the session, and a program still running under it (`EXIT` runs its exit handlers first, `QUIT` doesn't); in an `@` file, end the file. |

A command procedure can give the debugger its commands, as on VMS: a
`DEFINE/USER_MODE DBG$INPUT file` before `RUN/DEBUG` makes the debugger
read that file instead of the terminal, to its end, which ends the
session (and RUN). For example, run the program under the debugger with
`TRACE.DBG`'s commands, logging the session to `TRACE.DLG`:

```
$ OPEN/WRITE DBGF RUN.DBG
$ WRITE DBGF "SET LOG TRACE.DLG"
$ WRITE DBGF "SET OUTPUT LOG,VERIFY"
$ WRITE DBGF "@TRACE.DBG"
$ WRITE DBGF "EXIT"
$ CLOSE DBGF
$ DEFINE/USER_MODE DBG$INPUT RUN.DBG
$ RUN/DEBUG PROG
```

### A program that traces itself

The debugger steps a program from outside the machine, never with the T
bit, so a program that traces itself (section 8, example 6) can be
debugged. It behaves as VMS 7.1's debugger does:

- A breakpoint at an instruction that a trace is pending before takes
  the trace: the program's handler doesn't see it, and `EXAMINE PSL`
  shows T set and TP clear.
- Going on from a breakpoint or a step, by `GO` or `STEP`, runs one
  instruction and then clears the program's T, so the program takes no
  further traces. A T set with `DEPOSIT` goes the same way.
- A breakpoint in the program's trace handler doesn't disturb the
  tracing: `GO` from it, and the program gets every trace.
- `SET BREAK/EXCEPTION` stops at each `SS$_TBIT`, "at" the instruction
  the trace comes before; `GO` passes the condition to the program's
  handler, and the tracing goes on.
- An unhandled `SS$_TBIT` stops as any unhandled condition does;
  `GO` says `%DEBUG-I-CONFROMEXC, WARNING: continuing after severe
  error; integrity not guaranteed` and continues the program.

Here the example's program stops at its first trace by `SET
BREAK/EXCEPTION`, and its handler gets it; the breakpoint on the
`SOBGTR` takes the next trace, and the `GO` from there ends the tracing:

```text
$ MACRO/DEBUG TRACER
$ LINK/DEBUG TRACER
$ RUN TRACER

         GOVAX DEBUG

%DEBUG-I-INITIAL, Language: MACRO, Module: TRACER
DBG> SET BREAK %LINE 18
DBG> SET BREAK/EXCEPTION
DBG> GO
%SYSTEM-F-TBIT, T-bit pending trap at PC=00000410, PSL=03C00014
break on exception at TRACER\MAIN\%LINE 17
    17: 10$:    ADDL2   R1, R0
DBG> GO
break at TRACER\MAIN\%LINE 18
    18:         SOBGTR  R1, 10$
DBG> EXAMINE PSL
TRACER\MAIN\%PSL:
        CMP TP FPD IS CURMOD PRVMOD IPL DV FU IV T N Z V C
         0   0  0   0  USER   USER    0  0  0  0 1 0 0 0 0
DBG> CANCEL BREAK/ALL
DBG> GO
Sum 15, 1 instruction traced
%DEBUG-I-EXITSTATUS, is '%SYSTEM-S-NORMAL, normal successful completion'
DBG> EXIT
```

### govax's machine commands

These go beyond VMS's debugger, to the machine itself:

| Command | Shows or does |
| --- | --- |
| `SHOW CPU_STATUS` | Every register, privileged ones included, and each mode's stack pointer. |
| `SHOW PAGE address` | The page table entry for an address, and its form (valid, demand zero, in transition, in the page file, ...). |
| `SET PTE address field=value` | Change a page table entry. |
| `SHOW MEMORY [/STATISTICS]` | Memory regions, and with paging the page lists and faults. |
| `SHOW TB` | The translation buffer. |
| `SHOW SCB` | The system control block: the exception and interrupt vectors. |
| `SHOW EXCEPTIONS` | Recent machine faults and exceptions. |
| `SET BREAK/FAULT=code` | Stop when a machine fault is about to be delivered. |
| `SHOW SHIM` | The stubs that stand for run-time library routines. |
| `SHOW STRING_POOL`, `CANCEL STRINGS` | The console's string pool, where the interactive assembler keeps its string constants; and emptying it. |
| `SHOW PROCESS`, `SET PROCESS pid` | List processes, and look at another one's registers and memory. |
| `SHOW KSP`, `ESP`, `SSP`, `USP`, `ISP` | Dump a mode's stack. |
| `SET MODE KERNEL` (or `EXECUTIVE`, `SUPERVISOR`, `USER`) | Switch the CPU's access mode. |
| `SET PSL field=value`, `SET VM`, `SET NOVM` | Change the PSL; turn memory management on or off. |
| `SHOW INSTRUCTIONS[/PROFILE]` | The instruction set; with `/PROFILE`, how often each instruction ran. |
| `SHOW SYMBOL/SYSTEM pattern` | The machine's predefined symbols (`PTE$K_UR`, `VAX$PR_SBR`, ...). |

### The interactive assembler

`ASM` at the `DBG>` prompt assembles VAX instructions straight into
memory, a line at a time (the prompt becomes `ASM>`) or from a file. It
uses MACRO syntax, with directives of its own such as `.BASE` (where to
assemble). `.END` returns to `DBG>`; `.END name` also calls the routine
`name`. This makes the debugger a laboratory for trying instructions:

```text
$ DEBUG
DBG> ASM
ASM> .BASE ^X1000
ASM> START:: MOVL #5, R1
ASM>  CLRL R0
ASM> LOOP: ADDL2 R1, R0
ASM>  SOBGTR R1, LOOP
ASM> DONE:: NOP
ASM> .END
DBG> EXAMINE/INSTRUCTION START:DONE
START:  MOVL     S^#05,R1
00001003:       CLRL     R0
LOOP:   ADDL2    R1,R0
00001008:       SOBGTR   R1,LOOP
DONE:   NOP
DBG> SET BREAK DONE
DBG> DEPOSIT PC = START
DBG> STEP/INSTRUCTION 3
stepped to 00001008: SOBGTR R1,^X00001005
DBG> EXAMINE R0,R1
%R0:    00000005
%R1:    00000005
DBG> GO
break at 0000100B
DBG> EVALUATE/DECIMAL R0
15
DBG> EXIT
```

Numbers in the assembler are decimal unless marked (`^X1000`), as in
MACRO. Code assembled this way runs in user mode; privileged instructions
such as `HALT` fault there, as on a real VAX (`%SYSTEM-F-OPCDEC`), so end
a test with a breakpoint, as above. `HELP ASM DIRECTIVES` at `DBG>`
describes the assembler's directives.

`ASM file` finds its file as `RUN` does. A VMS file specification
(`ASM SYS$SOURCES:KERNEL.ASM`) is a file on a mounted volume, a host path
(`ASM "./my.asm"`) a host file, and a bare name a file in the default
directory when `SET DEFAULT` is on a volume. A bare name that isn't
there, or any name when the default is on the host, is looked for in the
host's current directory, the `--path` directories, and govax's built-in
files. A `.INCLUDE` of a bare name looks beside the including file first,
on the same volume or in the same host directory.

The debugger's `HELP` covers every command: `HELP SET BREAK`, `HELP
EXAMINE /INSTRUCTION`, `HELP EXPRESSIONS`, and so on. As the VMS
debugger's does, it then prompts for a subtopic (`DEBUG SET Subtopic?`),
Return going up a level until `Topic?`, where Return ends it. When the
debugger reads its commands from a file (`DBG$INPUT`, or `@`), the file's
next lines answer the prompts, so it needs an empty line for each level
to climb.

---

## 13. Internals

This section explains how govax works inside: how it emulates the VAX
processor, how VMS's services fit around it, and how memory, processes,
and paging are managed. You don't need any of it to use govax, but it
explains what you see in `SHOW MEMORY`, `SHOW SYSTEM`, and the debugger,
and it's a gentle introduction to the VAX architecture and VMS's
internals for readers who know VMS only from the outside.

Two references are used throughout: DIGITAL's *VAX Architecture
Reference Manual* for the processor, and Kenah and Bate's *VAX/VMS
Internals and Data Structures* for how VMS works. govax's design
notes are in `docs/planning/`, a document per development phase.

### 13.1 The overall design

govax is one Go program. Inside it:

```text
  +---------------------------------------------------------------+
  |  Front end: the $ console, the DBG> debugger, cmd/govax     |
  +---------------------------------------------------------------+
  |  DCL interpreter (one per process that runs DCL)               |
  |  MACRO, LINK, LIBRARY, ANALYZE, DIRECTORY, COPY, ...           |
  +---------------------------------------------------------------+
  |  "VMS" in Go:  system services   RMS     run-time library      |
  |                processes, scheduler, lock manager, pager       |
  +-------------------------------------+-------------------------+
  |  The emulated VAX:  CPU (instruction set, exceptions,         |
  |  interrupts, access modes)  +  memory (page tables, TB)       |
  |  running the microkernel and your programs                    |
  +---------------------------------------------------------------+
  |  Host: files, terminal, clock                                  |
  +---------------------------------------------------------------+
```

The emulated VAX runs real VAX machine code: your programs, and a small
*microkernel* (`kernel.asm`, assembled into memory at startup) that sets
up the system control block, handles change-mode instructions, and
provides a few routines in VAX code. Everything else that VMS would do
in its executive (system services, RMS, the scheduler, the pager, the
run-time library) is Go code that the emulated machine calls into with
the `XFC` instruction, or that runs between instructions.

That split is the key to govax: from inside the machine, a program sees
a VAX running VMS (the same addresses, calling conventions, data
structures in its own memory, statuses, and side effects), while govax
avoids emulating the whole VMS executive in VAX code.

The Go packages follow the same layers; `CLAUDE.md` in the repository
describes each one. The most important are `internal/cpu` (the
processor), `internal/vm` (memory and address translation),
`internal/corevms` (system services and processes), `internal/rms` (RMS,
on the `ods2` module's Files-11 implementation), `internal/librtl` (the
run-time library), `internal/paging` and `internal/sched` (VMS's paging
and scheduling rules), `internal/dclshell` (DCL), `internal/asm`,
`internal/link`, `internal/lbr` (MACRO, LINK, LIBRARY), `internal/backup`
(BACKUP's save sets), and `internal/debugger`.

### 13.2 The processor

#### Registers and the PSL

The VAX has sixteen 32-bit general registers. R0 to R11 are for general
use (R0 and R1 also return results); R12 is AP, the argument pointer;
R13 is FP, the frame pointer; R14 is SP, the stack pointer; and R15 is
PC, the program counter.

The *processor status longword* (PSL) holds the processor's state:

| Bits | Field | Meaning |
| --- | --- | --- |
| 0-3 | C, V, Z, N | condition codes: carry, overflow, zero, negative |
| 4 | T | trace (single-step) |
| 5-7 | IV, FU, DV | trap enables: integer overflow, floating underflow, decimal overflow |
| 16-20 | IPL | interrupt priority level, 0 to 31 |
| 22-23 | PRV_MOD | the previous access mode |
| 24-25 | CUR_MOD | the current access mode: 0 kernel, 1 executive, 2 supervisor, 3 user |
| 26 | IS | running on the interrupt stack |
| 27 | FPD | first part done (an interrupted long instruction) |
| 30 | TP | trace pending |
| 31 | CM | compatibility mode (running PDP-11 code) |

The debugger's `SHOW PSL`, `SHOW REGISTERS`, and `SHOW CPU_STATUS` show
them, with the privileged registers (the page table registers P0BR, P0LR,
P1BR, P1LR, SBR, SLR; the stack pointers; SCBB; PCBB; and others).

#### Access modes

The VAX has four access modes, from most privileged to least: kernel,
executive, supervisor, and user. Your programs run in user mode. Each
mode has its own stack, and each page of memory says which modes may
read or write it. A program enters a more privileged mode only through a
*change mode* instruction (`CHMK`, `CHME`, `CHMS`), which goes to a
handler the system chose, and returns with `REI`. Privileged instructions
(`HALT`, `MTPR`, `LDPCTX`, ...) fault in any mode but kernel. This is the
protection VMS is built on, and govax enforces it as the architecture
defines.

#### Instructions

A VAX instruction is an opcode (one or two bytes) followed by operand
*specifiers*, each a byte giving the addressing mode and register,
followed by any displacement or literal. govax decodes instructions from
a table generated from the architecture manual: each opcode's operands,
with the data type and access of each (read, write, modify, address,
branch). The decoder evaluates the specifiers, and the instruction's
handler does the work. Every one of the VAX's instructions has a handler,
and a test checks that none is missing:

- **Integer and logical**: byte, word, longword, quadword, and octaword
  moves, arithmetic, logic, shifts, rotates, bit fields (`EXTV`, `INSV`,
  `FFS`, ...).
- **Floating point** in all four VAX formats: F (32-bit), D and G
  (64-bit), and H (128-bit). These aren't IEEE formats; govax implements
  them from scratch with exact arithmetic (Go's `math/big`), rounding
  once to the destination, as the hardware does, and raising the VAX's
  floating overflow, underflow, divide by zero, and reserved operand
  faults. `EMOD` and `POLY` are included.
- **Packed decimal**: `ADDP`, `MULP`, `DIVP`, `CVTLP`, `CVTPT`, `ASHP`,
  `EDITPC`, and the rest.
- **Character strings**: `MOVC3`, `MOVC5`, `CMPC`, `LOCC`, `SKPC`,
  `SCANC`, `SPANC`, `MATCHC`, `MOVTC`, `MOVTUC`, `CRC`.
- **Procedures and branches**: `CALLS`, `CALLG`, `RET`, `JSB`, `RSB`,
  `CASE`, `AOBLEQ`, `SOBGTR`, `ACBx`, `BBS`, ...
- **Queues**: `INSQUE`, `REMQUE`, and the interlocked `INSQHI`, `REMQHI`,
  `INSQTI`, `REMQTI`.
- **Privileged**: `MTPR`, `MFPR`, `PROBER`, `PROBEW`, `CHMx`, `REI`,
  `LDPCTX`, `SVPCTX`, `HALT`.

Fidelity is checked by tests that run hundreds of instruction cases and
compare them with the same cases run on VMS. Where govax knowingly
differs from the architecture, `docs/DEVIATIONS.md` says how.

#### Exceptions and interrupts

An *exception* is something an instruction causes: an access violation,
a reserved operand, an arithmetic error, a change-mode instruction. A
*fault* (an access violation, say) is taken with the PC pointing at the
faulting instruction, so it can be restarted; a *trap* (integer overflow,
say) with the PC after it. Either way the processor pushes the PC and
PSL, and goes to the routine whose address is in the *system control
block* (SCB), a page of vectors. The debugger's `SHOW SCB` lists them.

For a user program, VMS turns an exception into a *condition*: it builds
a signal array and a mechanism array on the user stack and calls the
condition handlers established in the call frames, innermost first (the
handler in the program's frame at `(FP)`, then its caller's, ...).
Below the program's frames is the image startup's. In an image linked
with traceback, its handler prints the message and the symbolic stack
dump of a warning, error, or severe condition. Any other condition
goes on to the catch-all, which prints its message, and for an
exception's condition that ends the image the "improperly handled
condition" dump of the registers and stack. A severe condition ends
the image. The last-chance vector is searched only when the frames
can't be read. govax does this in Go, calling the program's handlers as VAX
procedures, so `LIB$SIGNAL`, `$UNWIND`, `LIB$ESTABLISH`, and handlers
written in MACRO behave as on VMS (section 8, example 5).

The *trace fault* is taken at the start of an instruction when the
PSL's trace-pending bit (TP) is set; at each instruction's start the
processor copies the T bit into TP, so the fault comes after each
instruction that ran with T set. A fault that restarts its instruction
clears TP, so the instruction is traced when it completes; a trap keeps
it, so the trace follows the trap's handler. Every exception handler
starts with T and TP clear. VMS signals the trace fault as `SS$_TBIT`
(section 8, example 6).

*Interrupts* come from outside the instruction stream (the clock,
devices, software interrupts requested with `SIRR`) and are taken when
their priority level is above the processor's IPL. VMS uses software
interrupts at IPL 2 to deliver *ASTs* (asynchronous system traps):
routines a program asks to have called when an I/O completes, a timer
expires, or Ctrl/C is pressed. govax delivers ASTs between instructions,
in the access mode they were requested in, at the moments the
architecture allows.

#### Time

govax has two clocks to choose from (`vax.hardware.clock`):

- **Instruction-count time** (the default). Time advances with the
  instructions executed: after STARTUP.COM's `SET QUANTUM 1`, each
  instruction is one emulated millisecond. When every process is waiting
  (for a timer, say), time jumps straight to the next timer. Every run of
  a program is therefore exactly repeatable: the same output, the same
  timings, the same interleaving of processes. govax's tests rely on this.
- **Host time**: the system time and the VAX's interval clock follow the
  host's real clock.

The time of day starts from the host's when govax starts, in both modes.

#### Speed

govax is an interpreter, and runs on the order of tens of millions of
VAX instructions per second on a modern computer: much faster than any
real VAX. It caches the current instruction page (the *fetch window*)
and recent address translations (the translation buffer, as the
hardware does). `--stats` shows the counts; `docs/PERFORMANCE.md`
describes how the emulator was profiled and tuned.

#### Extended function codes

The VAX reserves the `XFC` instruction for customer extensions. govax
uses it as the doorway from emulated code to the emulator: `XFC`
followed by a code byte calls into govax. The codes include console
character I/O (`XFC$CONSOLE_WRITE`, `XFC$CONSOLE_READ`), running a
console command from a program (`XFC$CONSOLE_CMD`), the system service
vector, the run-time library shims, and DCL's own entry points. `HELP
XFC` at `$` lists the ones a program may use. A program built on VMS
never contains `XFC`; govax puts it only in the memory it manages (the
system service vector and the shims).

### 13.3 Virtual memory

#### The address space

A VAX address is 32 bits, so each process sees 4 GB of *virtual*
address space, in four regions of 1 GB:

| Region | Addresses | Holds |
| --- | --- | --- |
| P0, the program region | `00000000`-`3FFFFFFF` | the image and its data; grows up |
| P1, the control region | `40000000`-`7FFFFFFF` | the user stack (growing down from `7FE00000`), and system data per process: in govax, the system service vector at the top |
| S0, the system region | `80000000`-`BFFFFFFF` | the system: page tables, the privileged stacks, the microkernel, pool; the same in every process |
| S1 | `C0000000`-`FFFFFFFF` | reserved |

P0 and P1 are private to each process: the same address in two
processes is two different pages. S0 is shared by all.

#### The user stack

The user stack grows down from `7FE00000`; how far it can go depends on
the paging mode:

- **With paging on**, it is the image's: activation creates LINK's
  `STACK=` pages (20 by default), and a user-mode access below the
  stack creates the pages down to it, as VMS's stack expands. Only the
  process's page table area limits it (and its paging file quota): with
  INITIALIZE/MEMORY's defaults, 24,576 entries, the stack can reach about 20,000
  pages, 10 MB, less what P0 and P1 expansions hold.
- **With paging off**, it is a fixed part of P1: the pages from P1's
  low end to `7FE00000`, `vax.memory.p1` less the 4,096 pages above the
  stack's top (with the default 8192, 4,096 pages, 2 MB). The stack's
  top 1,024 pages are its own; P1 expansions (`$EXPREG` of P1, a
  section mapped with `SEC$M_EXPREG`) start below them, and a deeper
  stack runs into what they hold, as on VMS a stack that grows below
  them would. `STACK=` changes nothing.

A stack that runs out (a runaway recursion, or a frame bigger than the
room left) is an access violation with no stack to report it on: the
image ends at once with no message, no handler run, and `$STATUS`
`%X1000000C`, as VMS 7.1 ends it. A frame that fits gets its pages as
it is touched, however large; a condition raised before the frame's
pages are touched is reported on the pages below it like any other.

Memory is divided into 512-byte *pages*. An address is a page number and
a byte within the page. Physical memory is divided into 512-byte *page
frames*, numbered by their *page frame number* (PFN).

#### Page tables

Each page's mapping is a 32-bit *page table entry* (PTE):

| Bits | Field | Meaning |
| --- | --- | --- |
| 31 | V | valid: the page is in memory, at the PFN |
| 27-30 | PROT | protection: which modes may read and write |
| 26 | M | modified: the page has been written |
| 0-20 | PFN | the page frame |

When V is clear, the hardware faults on any access (a *translation not
valid* fault), and the rest of the PTE belongs to the operating system,
which VMS uses to record where the page is (on a list, in a file, or to
be created as zeros). The protection codes name the most privileged
mode needed to read and to write the page:

| Code | Read | Write |
| --- | --- | --- |
| `NA` | no access | no access |
| `KR`, `KW` | kernel | none, kernel |
| `ER`, `EW`, `ERKW` | executive | none, executive, kernel |
| `SR`, `SW`, `SREW`, `SRKW` | supervisor | none, supervisor, executive, kernel |
| `UR`, `UW`, `URSW`, `UREW`, `URKW` | user | none, user, supervisor, executive, kernel |

The *system page table*, in physical memory, maps S0; the registers SBR
and SLR give its address and length. Each process's *P0 and P1 page
tables* live in S0, so they are themselves virtual (and, with paging on,
pageable in part); P0BR/P0LR and P1BR/P1LR give their addresses and
lengths. (P1's length register holds the lowest valid page, since P1
grows down.)

The processor caches recent translations in a *translation buffer*. Each
process switch flushes its process entries, as the `LDPCTX` instruction
does. The debugger's `SHOW TB` shows it, and `SHOW PAGE address` shows a
page's PTE and what its form means:

```text
DBG> SHOW PAGE 7FDFFE00
    Virtual address:   7FDFFE00
    Region:            01
    PTE Address:       8001CBFC
    PTE Longword:      A5802006
    PTE Form:          valid, PFN 00002006
        VALID: 1
        PROT:  04 (PTE$K_ALL)
        M:     1
        OWNER: 3
        S:     0
        PFN:   00002006
    Physical address:  00400C00
```

#### INITIALIZE/MEMORY: setting up memory

At startup, STARTUP.COM runs `INITIALIZE/VAX` (physical memory, 8 MB by
default) and then `INITIALIZE/MEMORY`, which writes VMS V1's system service vector
at the start of S0 (80000000: an entry per service, at its P1 vector
entry's offset, that jumps to that entry, for images linked before VMS
V4 that call services there), builds the system page table and the
console process's P0 and P1 tables, places the privileged stacks in S0
(kernel, executive, and supervisor, the latter two with no-access *guard
pages* below them so that an overflow faults instead of overwriting
something; and the interrupt stack), loads the page table registers, and
turns memory management on (`MAPEN`). `SHOW MEMORY` shows the result:

```text
$ SHOW MEMORY

    Physical Memory (8.00Mb)
        00004000 (16384 decimal) pages
        Addresses  00000000 - 007FFFFF

    Virtual Memory (currently enabled)
    There are 8198 physical pages mapped, 8186 free.

        P0 Region
            Size = 00004000 (16384 decimal) pages
            Table pages = 128 pages  P0BR = 80008C00    P0LR = 00004000
            Page table (phys.) = 00008C00-00018BFF
            Virtual addresses  = 00000000-007FFFFF

        P1 Region
            Size = 00002000 ( 8192 decimal) pages
            ...
            Virtual addresses  = 7FC00000-7FFFFFFF

        S0 Region
            Size = 00002000 ( 8192 decimal) pages
            ...
            Virtual addresses  = 80000000-803FFFFF
```

With paging off (the default), memory management is simple. Every page of
S0 is mapped to physical memory. P0 and P1 pages are given a page frame
the first time they're touched, filled with zeros (*demand zero*), and
keep it until the image exits; nothing is ever written out. A program can
therefore use more P0 and P1 address space than there is memory, as long
as it doesn't touch more pages than there are frames. An image's pages
are copied into memory when it's activated.

The sizes of the regions and stacks are the `vax.memory.*` settings
(section 4). `docs/MODE-STACKS.md` describes the stacks' layout.

### 13.4 Processes and scheduling

#### Processes

A VMS *process* is a program's context: its address space (P0 and P1),
its registers, its privileged stacks, its quotas and privileges, its
logical names and channels. govax keeps two kinds of state:

- **The system**: what every process shares: devices and mounted volumes,
  mailboxes, common event flags, global sections, the lock database, the
  process table, the system logical name tables, and the S0 pool.
- **Each process**: its own P0 and P1 page tables, kernel, executive, and
  supervisor stacks (taken from the S0 pool, with guard pages), a
  hardware *process control block* (the 96-byte PCB that `LDPCTX` loads
  the registers from), and its VMS context: PID, name, UIC, privileges,
  quotas, event flags, ASTs, channels, logical names, and image.

The console's own process is process 1, PID `00000301`, named `SYSTEM`,
with INITIALIZE/MEMORY's tables and stacks. Other processes are created by
`$CREPRC`, `LIB$SPAWN`, and `SPAWN`, in a *job* (the console's process
and its subprocesses share the job logical name table and the job's
quotas, such as the page file quota). A detached process is a job of its
own.

Switching processes is what VMS's `SVPCTX` and `LDPCTX` instructions do,
and govax uses the same code: save the outgoing process's registers in
its PCB, load the incoming one's, and flush the process half of the
translation buffer.

#### Scheduling

Only one process runs at a time; govax schedules them by VMS's rules
(from *VAX/VMS Internals and Data Structures*, chapter 10):

- Every process has a base priority and a current priority, from 0 to
  31. Priorities 0 to 15 are *normal* (time-sharing), 16 to 31
  *real-time*. The console's process and its subprocesses have base
  priority 4.
- Computable processes wait in a queue per priority; the scheduler runs
  the first process in the highest non-empty queue.
- A normal process runs until it waits, uses up its *quantum*
  (`vax.process.quantum` instructions, 20,000 by default), or is
  preempted by a computable process of higher or equal priority. Then it
  goes to the back of its queue, so equal priorities take turns.
- When a waiting normal process's event happens (an I/O completes, a
  timer expires, an event flag is set), its priority is *boosted*, by an
  amount depending on the event, and then decays by one each time it's
  scheduled, back to its base. So interactive processes respond quickly,
  and compute-bound ones get the CPU when others are waiting.
- A real-time process is never boosted and has no quantum: it runs until
  it waits.

A process that calls a service that must wait (`$WAITFR`, `$HIBER`,
`$QIOW` to a terminal or mailbox, `$ENQW` for a held lock, ...) is put in
the corresponding VMS wait state, and another process runs. `SHOW SYSTEM`
shows each process's state:

| State | Meaning |
| --- | --- |
| `CUR` | current: it has the CPU |
| `COM` | computable: ready, waiting for the CPU |
| `LEF` | waiting for a local event flag (most I/O and timer waits) |
| `CEF` | waiting for a common event flag |
| `HIB` | hibernating (`$HIBER`) |
| `SUSP` | suspended (`$SUSPND`) |
| `MWAIT` | waiting for a resource, such as room in a full mailbox (`RWMBX`) |

Preemption happens at instruction boundaries, in the access modes
`vax.process.preempt` allows (all, as on VMS, by default), never at IPL
3 or above or on the interrupt stack. When every process is waiting, the
machine idles to the next timer.

The console's DCL is itself a process's command interpreter. Between DCL
commands, while you type at the prompt, and during `WAIT`, process 1
lends the CPU to the others, so `SPAWN/NOWAIT` subprocesses and detached
processes keep running. A subprocess's DCL runs in that process,
alternating with its images as VMS's DCL does.

#### Interprocess communication

All of VMS's mechanisms work between processes:

- **Mailboxes** (`$CREMBX`): message queues read and written with `$QIO`
  or RMS, with the termination mailbox a creator can ask for.
- **Common event flags** (`$ASCEFC`): flags shared by processes of a
  group.
- **Global sections** (`$CRMPSC`, `$MGBLSC`): memory shared between
  processes, backed by a file or the page file.
- **The lock manager** (`$ENQ`, `$DEQ`, `$GETLKI`): VMS's six lock modes,
  conversion queues, value blocks, blocking ASTs, and deadlock detection.
- **Shared files**: RMS's file sharing (FAB `FAC` and `SHR`) and record
  locking, with one shared file control block per open file.

### 13.5 Paging

With paging on, govax manages memory as VMS does: each process has a
*working set* of pages in memory, pages that leave it go to lists from
which they can be reclaimed, modified pages are written to a *page file*,
and images are mapped from their files and read in as they're used.

Turn it on with:

```sh
govax config set vax.sysgen.paging.enable=true
```

STARTUP.COM's `INITIALIZE/MEMORY` then turns paging on, and govax creates the page file
(`vax.sysgen.paging.size` blocks, 32,768 by default) before your first
command: `PAGEFILE.SYS` in the system volume's `[SYSTEM.SYSEXE]`, VMS's
`SYS$SYSTEM:PAGEFILE.SYS`. The next start uses the same file again. To put
it elsewhere, name it:

```sh
govax config set "vax.sysgen.paging.file=DUA1:[WORK]PAGEFILE.SYS"
```

The page file may be a volume file, as above, or a host file in quotes
(`'vax.sysgen.paging.file="./pagefile.sys"'`). With none named and no
system volume (`--system-file none`), or a system volume another govax
session has (mounted read-only), there is no page file, and SHOW MEMORY
says why. Without a page file, paging still works, but pages with no file
of their own can't be written out.

#### The page frame database

govax keeps a record for every physical page frame (VMS's *PFN
database*): its state, the virtual page it holds, its *backing store*
(where its contents live when it isn't in memory: an image file, a
section file, the page file, or nothing yet), and its share and
reference counts. A frame is in one of three states:

- **Active**: in a working set (or a global section's, or the system's).
- **On the free list**: available for reuse, but still holding its old,
  unmodified contents.
- **On the modified list**: holding contents that must be written to its
  backing store before the frame can be reused.

A page that leaves a working set isn't lost: its frame goes to the end
of the free or modified list, and its PTE is put in the *transition*
form, still naming the frame. If the page is touched again before the
frame is reused, the fault is resolved with no I/O at all: a *soft*
fault. The lists act as a cache of recently used pages.

#### Working sets

Each process has a *working set list*: the pages it has in memory. Its
size is bounded by three values, set from the process's quotas and
changed with `SET WORKING_SET` or `$ADJWSL`:

- the **limit** (the default working set size, which each image starts
  with);
- the **quota**: the size the process is guaranteed;
- the **extent**: the most it can grow to while memory is plentiful
  (`GROWLIM` free pages or more).

When a process faults in a page and its working set is full, the oldest
page in the list's dynamic part is replaced (passing over pages still in
the translation buffer, `TBSKIPWSL`, and locked pages: `$LKWSET`,
`$LCKPAG`). `$PURGWS` removes pages. When an image exits, its working set
goes back to the limit.

```text
$ SHOW WORKING_SET
  Working Set      /Limit=512   /Quota=1024    /Extent=16400
  Adjustment enabled      Authorized Quota=1024  Authorized Extent=16400
```

#### Page faults

When a program touches a page whose PTE isn't valid, the processor
faults, and govax's pager resolves it, by the PTE's form:

| Kind | The page was | Resolved by |
| --- | --- | --- |
| Demand zero | never used | taking a free frame and zeroing it |
| Soft (free or modified list) | in transition | taking its frame back off the list |
| Global valid | a global section page another process has in memory | sharing that frame |
| Hard (read) | in a file: the image, a section file, or the page file | reading it, and some of its neighbors (*read clustering*: the section's cluster size, or `PFCDEFAULT` pages) |

#### The modified page writer and the reclaimer

When the modified list grows past `MPW_HILIMIT` pages (500), the
*modified page writer* writes pages to their backing store, in clusters
of up to `MPW_WRTCLUSTER` (120), until the list is a cluster below the
high limit. Pages with no file of their own (demand-zero pages a program
modified, copy-on-reference pages) get blocks in the page file then. A
written page's frame moves to the free list, still holding its contents.

When the free list falls below `FREELIM` (32), the *reclaimer* frees
memory: it has the writer write the modified list down to `MPW_LOLIMIT`,
and trims working sets that grew past their quotas, until `FREEGOAL`
(200) pages are free.

#### The page file and quotas

The page file's space is allocated in runs, and released when a page is
deleted or modified again. govax warns on the console when the page file
passes 65% (`PAGEFRAG`) and 90% (`PAGECRIT`) full. Each job has a *page
file quota* (`PGFLQUOTA`): every page a process creates that could need
the page file (demand-zero pages, writable image pages, the user stack,
heap pages) is charged against it when it's created, and `$CRETVA`,
`$EXPREG`, and `LIB$GET_VM` fail with `SS$_EXQUOTA` past it. `SHOW
MEMORY/FILES` shows the page file as VMS does.

#### Sections and images

- A **private file section** (`$CRMPSC` with a channel) maps a file into
  the process's address space; its pages are read when first touched and
  written back to the file when modified (or with `$UPDSEC`).
- A **global section** is shared: its pages are counted by how many
  working sets hold them, stay on the lists when none does, and come back
  with a *global valid* fault in any process that maps it.
- A **page-file section** has no file: its pages are demand-zero and
  backed by the page file.
- A **copy-on-reference** page is read from its file, then becomes the
  process's own copy, backed by the page file.

`RUN` uses the same mechanisms to activate an image: each of the image's
sections is mapped from the image file (code read-only, writable data
copy-on-reference), and its demand-zero sections are created as
demand-zero pages. Nothing is read until it's touched. The image file
stays open while the image runs, so others may only read it. The
debugger's `SHOW IMAGE/FULL` shows each section's pages and where they
are.

#### The address space under paging

With paging on, a process's address space contains only the pages that
have been *created*: by image activation, by `$EXPREG`, `$CRETVA`,
`$CRMPSC`, or the run-time library's heap. P0LR and P1LR describe just
those pages, and grow and shrink as pages are created and deleted. An
access beyond them is an access violation, except below the user stack,
which grows by itself when user-mode code pushes past its bottom. Each
process's page tables take room in proportion to the pages it has
(`VIRTUALPAGECNT` bounds the total); only the parts of the tables in use
take memory.

#### Watching it work

This program touches 2,000 pages, twice, in a 1 MB demand-zero array:

```asm
        .TITLE  TOUCH   Touch 2000 pages, twice
        .PSECT  BIG, WRT, NOEXE, PAGE
ARRAY:  .BLKB   512*2000                ; 2000 pages, demand zero
        .PSECT  CODE, NOWRT, EXE, LONG
        .ENTRY  TOUCH, ^M<R2,R3>
        MOVL    #2, R3                  ; two passes
10$:    MOVAB   ARRAY, R2
        MOVL    #2000, R1
20$:    INCL    (R2)                    ; touch (and modify) each page
        ADDL2   #512, R2
        SOBGTR  R1, 20$
        SOBGTR  R3, 10$
        MOVL    #1, R0
        RET
        .END    TOUCH
```

Run with paging on, a page file, and a working set of 200 pages:

```text
$ SET WORKING_SET/LIMIT=200/QUOTA=200
$ RUN TOUCH
$ SHOW MEMORY
    ...
    Page faults                4010
        Free list              2000
        Modified list             0
        Global valid              0
        Demand zero            2008
        Read                      2
            Pages read            2
            Page file             0
    Pages written              3360
        Write I/Os               28
```

On the first pass, each page is a demand-zero fault. With only 200 pages
in the working set, each new page pushes an old, modified one out to the
modified list. When that list passes 500 pages, the modified page writer
writes it to the page file, in clusters of 120, and the frames go to the
free list. On the second pass, every page is still on the free list, so
each fault is a soft fault: no I/O. (The two reads are the image's own
pages.)

With much less memory (`vax.memory.size=1536`), the free list can't hold
the pages, their frames are reused, and the second pass must read them
back. `govax --stats` reports:

```text
  Paging:
    Page Faults:                    4,010
      Demand Zero:                  2,008
      Read:                         2,002
        Pages Read:                 2,002
          From Page File:           2,000
    Pages Written:                  3,360
      Write I/Os:                      28
```

#### How govax's paging differs from VMS's

- There is no swapping: processes are never moved out of memory as a
  whole.
- Page reads and writes happen at once; a process never waits for them
  (no `PFW`, `COLPG`, or `FPG` waits).
- The page tables and process header aren't in the working set list, so
  govax's smallest working set (`MINWSCNT`) is smaller than VMS's.
- S0 is not paged.
- There is one page file and no swap file.

The phase documents `docs/planning/PHASE-62` to `PHASE-67` describe the design
in detail, and list every difference found by running the same probe
programs on VMS.

---

## 14. Programming in FORTRAN

govax has a FORTRAN compiler. It accepts VAX FORTRAN V5.0, FORTRAN-77 with
DEC's extensions, as the 1988 *VAX FORTRAN Language Reference Manual*
describes it. It doesn't write object modules: it writes a MACRO-32
source file, which `MACRO` assembles and `LINK` links against FTNRTL,
govax's FORTRAN run-time library:

```text
$ FORTRAN SQUARES          ! SQUARES.FOR -> SQUARES.MAR
$ MACRO SQUARES            ! SQUARES.MAR -> SQUARES.OBJ
$ LINK SQUARES             ! SQUARES.OBJ + FTNRTL.EXE -> SQUARES.EXE
$ RUN SQUARES
```

The goal is programs that compile and run correctly, as the manual
defines the language and its run-time behavior. Matching DIGITAL's
compiler's object code, messages, or listings is not a goal.

**What it does.** The compiler reads every statement of the language and
gives every declaration its meaning and its storage. It compiles every
expression in every type with every intrinsic function, all of the language's
control statements and subprograms, and every I/O and file statement, with
FORMAT checked as it compiles. FTNRTL runs formatted input and output, with
every edit descriptor and variable format expressions, list-directed, namelist,
and unformatted input and output, sequential, direct, and keyed access, on
sequential, relative, and indexed files through OPEN (USEROPEN= too), CLOSE,
INQUIRE, REWIND, BACKSPACE, ENDFILE, DEFINE FILE, FIND, REWRITE, DELETE, and
UNLOCK (section 14.2). DEC's data extensions compile too, structures and records among them, and
a program can use VMS as VMS programmers did: definition modules, system services
and RTL routines, condition handlers, ASTs, exit handlers, and the system
subroutines (section 14.8). The compiler optimizes what it writes by default
(section 14.9), and has listings, cross references, run-time checks (section
14.3), and the debugger (section 14.10). From a later DEC FORTRAN it adds
recursive routines, which ASTs and handlers may also enter while they run (section
14.12). The language's largest omission is DICTIONARY (section 14.7). The same compiler
also compiles Fortran 90: free source form, kinds, array expressions, dynamic arrays,
derived types, modules, pointers, interfaces, and Fortran 90's intrinsic procedures and
I/O, in programs that may mix both languages (section 14.13).

**How far it can be trusted.** A real program, DUNGEON, compiles and plays on
govax, and the same game on another compiler and on VMS itself printed the
same lines (section 14.11). A Fortran 90 program of 11,000 lines, fcalc, the
calculator govax ships, prints the same lines on govax, under gfortran, and
on VMS 7.1 (section 14.13). `docs/FORTRAN-INTERNALS.md` is a tour of how the
compiler works.

| To learn about | See |
| --- | --- |
| Compiling and running a program | [14.1](#141-a-first-program) |
| The language as compiled | [14.2](#142-what-the-compiler-accepts) |
| The command's qualifiers | [14.3](#143-the-fortran-command) |
| Source forms, INCLUDE, directives, definition modules | [14.4](#144-source-lines) |
| Reading the MACRO file | [14.5](#145-the-macro-file) |
| The run-time library | [14.6](#146-ftnrtl-the-run-time-library) |
| What's missing, and where govax chose | [14.7](#147-differences-from-vax-fortran) |
| System services, RTL routines, handlers, ASTs | [14.8](#148-calling-vms-from-fortran) |
| The optimizer | [14.9](#149-what-optimize-does) |
| The debugger | [14.10](#1410-debugging-a-compiled-program) |
| A large program, and a program on VMS | [14.11](#1411-a-large-program-and-a-real-vms) |
| Recursive routines, and routines ASTs can enter | [14.12](#1412-recursive-and-reentrant-routines) |
| Fortran 90: the language, what isn't there, and fcalc, a whole program | [14.13](#1413-fortran-90) |

### 14.1 A first program

This program fills an array and prints the mean of its values, which a
function computes:

```text
      PROGRAM AVERAGE
      REAL V(4), MEAN
      DO 10 I = 1, 4
   10 V(I) = I * 1.5
      PRINT *, 'Mean:', MEAN(V, 4)
      END
C
      REAL FUNCTION MEAN(A, N)
      REAL A(*)
      MEAN = 0
      DO 10 I = 1, N
   10 MEAN = MEAN + A(I)
      MEAN = MEAN / N
      END
```

Compiled, assembled, linked, and run (FORTRAN, MACRO, and LINK say
nothing when all is well):

```text
$ FORTRAN AVERAGE
$ MACRO AVERAGE
$ LINK AVERAGE
$ RUN AVERAGE
Mean:   3.750000
```

The compiler checks the units of one file against each other. Without
`MEAN` in the main program's REAL statement, its first letter would make
it an INTEGER function there:

```text
$ FORTRAN AVERAGE
%FORT-E-FUNCTYPE, the function MEAN is REAL (line 8), but is used here as INTEGER
  at line 5 of DUA1:[WORK]AVERAGE.FOR;1
        PRINT *, 'Mean:', MEAN(V, 4)
  ------------------------^
%DCL-E-FORERRORS, 1 error(s) compiling DUA1:[WORK]AVERAGE.FOR;1; no MACRO file written
```

A program may be several files, each compiled and assembled on its own.
They share data through common blocks: a block of one name is the same
storage in every unit that declares it, whatever names each gives its parts,
and a block's initial values may come from a BLOCK DATA in a file of its own.
EXTERNAL says the program needs that unit, which no code calls. With these
three files,

```text
      PROGRAM STORE                   ! STORE.FOR
      EXTERNAL START
      COMMON /SHARED/ COUNT, TOTAL(3)
      INTEGER COUNT
      COUNT = 7
      CALL SHOW
      END

      SUBROUTINE SHOW                 ! SHOW.FOR
      COMMON /SHARED/ N, T(3)
      PRINT *, N, T
      END

      BLOCK DATA START                ! START.FOR
      COMMON /SHARED/ COUNT, TOTAL(3)
      INTEGER COUNT
      DATA TOTAL /3*2.5/
      END
```

```text
$ FORTRAN STORE,SHOW,START
$ MACRO STORE
$ MACRO SHOW
$ MACRO START
$ LINK STORE,SHOW,START
$ RUN STORE
          7   2.500000       2.500000       2.500000
```

More programs are in govax's `testdata/fortran` directory, each with the
output it prints, and programs of several files in its `modules` directory.

### 14.2 What the compiler accepts

- **Program units:** a main program, with or without a PROGRAM statement;
  SUBROUTINE; FUNCTION of any type, typed in its statement, by a type
  statement, or by its name's first letter, a CHARACTER one of a fixed
  length or `CHARACTER*(*)`, taking its length from the unit that references
  it; ENTRY in a SUBROUTINE or FUNCTION, each entry point with a dummy
  argument list of its own (a function's of any types that can share a
  value, section 6.2.4.1 of the language manual); `*` alternate returns in
  a SUBROUTINE's or ENTRY's dummy list; BLOCK DATA, named or not, which holds declarations
  and initial values for named common blocks; END. A file may hold several
  units.
- **Declarations:** type statements of every type and length (BYTE;
  LOGICAL `*1`, `*2`, `*4`; INTEGER `*2`, `*4`; REAL `*4`, `*8`, `*16`;
  DOUBLE PRECISION; COMPLEX `*8`, `*16`; DOUBLE COMPLEX; CHARACTER`*n`,
  `*(expr)`, and `*(*)` for a dummy argument, a function's own name, or a
  PARAMETER constant), and
  DIMENSION and VIRTUAL, of variables and arrays of up to seven dimensions
  with constant bounds (a lower bound with a colon, `V(0:9)`; a bound may
  be a constant expression, and a REAL one is truncated); a dummy array's
  last upper bound may be `*`, as in `A(3,*)`. A dummy array may be
  adjustable, `A(M,N)` or `X(-I/2:I/2,J)`, with bounds from dummy arguments
  or variables in common blocks, computed once each time the subprogram is
  entered, and may have an assumed size too, `A(1:N,1:*)`, and a passed
  length, `CHARACTER*(*) A(N)`. An entry point computes the bounds of the
  arrays its own list defines: those in its list whose bounds use only its
  other dummy arguments and common variables.
  COMMON, blank and named: units that declare a block of one name share its
  storage, each with names of its own, laid out in order with no gaps, and
  the block is as long as the longest declaration. EQUIVALENCE, with arrays,
  elements (a multidimensional array's by one subscript, its element number,
  too), and substrings: it may lengthen a common block at its end, never
  before its start. SAVE is accepted and checked; it changes nothing, since
  every variable keeps its value from call to call. EXTERNAL says a name is
  a routine outside the unit, even one with an intrinsic function's name
  (and naming a BLOCK DATA makes LINK find it in a library); INTRINSIC says
  it is FORTRAN's own. Either name as an argument passes the routine (below).
  Every variable gets its storage, and names of every type can be used in
  statements. Undeclared names have the implicit
  types: I to N INTEGER, the rest REAL, unless IMPLICIT says otherwise;
  with IMPLICIT NONE every name must be declared. The statements must
  come in the order the language sets (IMPLICIT, then the other
  declarations, then statement function definitions, then the executable
  statements).
- **Initial values:** DATA, with implied-DO lists and repeat counts
  (`DATA (B(I), I=1,10,2) /5*1/`), and values in slashes in a type statement
  (`INTEGER M(3)/1, 2*7/`). Numbers are converted to the item's type; octal
  and hexadecimal constants are extended or cut on the left; character and
  Hollerith constants, for a number too, are padded with blanks or cut on the
  right; an integer from 0 to 255 is a CHARACTER\*1 item's code. Any named
  common block may be initialized from any unit, but not blank common, dummy
  arguments, or a byte twice in one file. Two separately compiled modules
  initializing one byte of a block get whatever LINK leaves, the last one's.
- **Arguments:** a CALL or a function reference passes a number by reference
  and a CHARACTER value by descriptor. An argument may be left out, `CALL
  S(A, , B)` or `STATUS = SYS$GETSYIW(,,,LIST,IOSB,,)`, which passes a longword 0
  (`F(,)` has two null arguments, `F()` none); a subscript, an intrinsic function's
  argument, or a statement function's may not. A name in an EXTERNAL or INTRINSIC
  statement passes the routine, which the routine given it calls through its
  dummy argument, `CALL P(X)` or `Y = F(X)`, of any type, with alternate returns,
  and passes on, in an EXTERNAL statement or after a call of it; a CHARACTER
  function goes with the length the passing unit declares, so a dummy declared
  `CHARACTER*(*) F` is that long. A Hollerith constant, `4HABCD`, passes its bytes
  by reference, for a numeric dummy argument. `%VAL(X)` passes a value as a
  longword (an integer or logical one shorter than that sign-extended, or a
  REAL\*4), `%REF(X)` by reference (a CHARACTER value's text), `%DESCR(X)` by
  descriptor, as Table 6-1 of the language manual allows, for routines not written
  in FORTRAN; `%LOC(X)` is the INTEGER\*4 address of a variable, array, element,
  substring, or procedure, in any expression, and 0 for a null argument. A FORTRAN
  routine is an ordinary procedure of the VAX calling standard, so it can also be
  a condition handler, an AST routine, or what `LIB$CALLG` calls.
- **Constants:** PARAMETER in both forms: `PARAMETER (N=10)`, where N has
  its declared or implicit type and the value is converted to it, and
  `PARAMETER N=10`, where N has its value's type. A value is a constant
  expression of any type, using `+ - * /`, `**` with an INTEGER exponent,
  `//`, the relational and logical operators, and MIN, MAX, ABS, MOD,
  ICHAR, NINT, DIM, DPROD, CMPLX, CONJG, IMAG, IAND, IOR, IEOR, NOT,
  ISHFT, LGE, LGT, LLE, LLT, and CHAR of constants. A constant's name may
  be used in declarations and statements.
- **Expressions:** INTEGER, REAL, COMPLEX, LOGICAL, and character constants;
  `+ - * /` and unary minus, on INTEGER, REAL, and COMPLEX of every length
  (REAL\*4 F_floating, REAL\*8 D_floating or with `/G_FLOATING` G_floating,
  REAL\*16 H_floating; COMPLEX\*8 a pair of F_floating values, COMPLEX\*16 of
  D_floating or G_floating ones), mixed by the usual conversions (INTEGER
  division truncates; two INTEGER\*2s are computed in a word, and a word that
  overflows wraps; a REAL\*4 beside a REAL\*8 is widened exactly, and a
  REAL\*8 assigned to a REAL\*4 rounded; a number beside a COMPLEX is its real
  part, with an imaginary part of 0.0, and a COMPLEX assigned to a number gives
  its real part; a COMPLEX\*8 beside a REAL\*8 is a COMPLEX\*16); the
  relational operators (`.EQ.` and the rest, and only `.EQ.` and `.NE.` on
  COMPLEX values, which are equal if both parts are); `.NOT.`, `.AND.`, `.OR.`, `.EQV.`, `.NEQV.`,
  `.XOR.`, on LOGICALs of every length or bit by bit on INTEGERs; array
  elements and
  function references. CHARACTER variables, array elements, and substrings,
  `S(2:5)`, `S(I:)`, `NAMES(K)(:J)`, whose bounds may be expressions (a
  constant bound must be within the variable); a character value compared
  with another, in ASCII's order (the codes as unsigned bytes, so 200 is
  after `Z`), the shorter as though filled with blanks; concatenation, `//`,
  whose value is built in a temporary before it is used, so `S = S(2:) //
  S(1:1)` is right (a temporary as long as the value can be, or, when that
  isn't known when compiling, as with a passed-length dummy argument, a
  dynamic string from LIB$SGET1_DD, freed by LIB$SFREE1_DD at the statement's
  end). `**` on every numeric type: an INTEGER, REAL, or COMPLEX base, an
  INTEGER, REAL, or COMPLEX exponent.
- **Intrinsic functions,** all of Table D-3's, by their generic names (chosen
  by the arguments' type, a small constant beside an INTEGER\*2 being one) or
  their specific ones. Written in line: ABS, IABS, MAX, MIN, MAX0, MIN0, MAX1, MIN1, AMAX0,
  AMIN0, DIM, IDIM, SIGN, ISIGN, and MOD of INTEGERs (each of every length);
  INT, IFIX, NINT, IDNINT, IQNINT, ZEXT, REAL, FLOAT, SNGL, DBLE, DFLOAT,
  QEXT, QFLOAT and their specific names, which return the default integer
  (INTEGER\*2 under `/NOI4`) where Table D-3's footnote 10 says so; CMPLX,
  DCMPLX, AIMAG, DIMAG, DREAL, CONJG, DCONJG, DPROD; IAND, IOR, IEOR, NOT,
  ISHFT by a constant count, IBITS, IBSET, IBCLR, BTEST, and ISHFTC (by FTNRTL's
  `FTN$IISHFTC` and `FTN$JISHFTC`); LEN, INDEX, ICHAR, CHAR, LLT, LLE, LGT,
  LGE; NWORKERS (1) and SIZEOF. Called in MTHRTL, with the arguments by
  reference: SQRT, EXP, LOG, LOG10, the trigonometric functions in radians
  and in degrees, their inverses, and the hyperbolic functions, of every REAL
  and (where Table D-3 has them) COMPLEX type; AINT, ANINT, and MOD of REALs;
  CABS and CDABS; and ISHFT by a count that isn't constant (`MTH$JISHFT`,
  `MTH$IISHFT`). The routine is the specific name's, with the format's letter
  where the name's differs: `MTH$SQRT`, `MTH$DSQRT` (`MTH$GSQRT` under
  `/G_FLOATING`), `MTH$HSQRT` for QSQRT, `MTH$ATAND2` for ATAN2D. A REAL\*16
  or COMPLEX\*16 value comes back through a hidden first argument, the
  address of the place for it.
- **Intrinsic functions' names as arguments:** a name in an INTRINSIC
  statement given as an actual argument passes the address of its routine,
  which the routine called may call with CALLS: MTHRTL's for most names
  (`MTH$SIN`, `MTH$JIABS`), and FTNRTL's for the 28 MTHRTL lacks (LEN, INDEX,
  ICHAR, CHAR, the lexical comparisons, BTEST, IBITS, IBSET, IBCLR, ISHFTC,
  ZEXT, SNGLQ, DBLEQ, QEXT, QEXTD, QFLOAT, NWORKERS, and the G_floating forms
  of DBLEQ and QEXTD; the FTNRTL table below). A generic name passed is its
  specific name of the default types: IABS is JIABS (IIABS under `/NOI4`), MAX
  JMAX0, LOG ALOG. SIZEOF has no routine, and is an error as an argument
  (`%FORT-E-NOTPASSABLE`).
- **Statement functions:** `AREA(R) = 3.14*R*R`, of any type, CHARACTER too,
  defined after the declarations and before the executable statements, and
  expanded in line at each reference. A dummy argument's name gives it only its
  type, whatever else the unit calls that name. Each actual argument must have
  its dummy's type (`%FORT-E-STMTFUNCARG`), but for a CHARACTER value's length
  and a constant that fits a shorter INTEGER. A definition may use only the
  statement functions before it (`%FORT-E-STMTFUNCLATE`), and they can't be
  called, passed, or assigned.
- **Statements:** assignment, of a character value to a character place cut
  or filled with blanks on the right to the place's length, and right even
  when the two overlap (`S(2:) = S` moves S one place on); logical IF; block IF with ELSE IF and
  ELSE; DO with a label, ending at CONTINUE or another statement, with
  any step, and a REAL control variable too; DO without a label, ended by
  END DO (`DO I = 1, N` ... `END DO`), and a labeled END DO as a labeled
  loop's terminal statement (`20 END DO`), which nested loops may not
  share (`%FORT-E-SHAREDENDDO`); DO WHILE (`DO WHILE (K .LT. 100)` or
  `DO 10 WHILE (...)`), its condition tested before every pass; a jump out
  of a loop and back into it (the extended range); GO TO in every form: the
  unconditional GO TO, the computed GO TO (`GO TO (10, 20, 30), K`, which
  goes on to the next statement when K is out of range; a REAL index is
  truncated), and the assigned GO TO (`GO TO K` or `GO TO K, (10, 20)`,
  the list naming where it may go) after `ASSIGN 10 TO K`, which stores the
  statement's address, so K must be INTEGER\*4 (an INTEGER\*2 can't hold
  one: `%FORT-E-ASSIGNVAR`); the arithmetic IF (`IF (X - Y) 10, 20, 30`) of
  an INTEGER or REAL value of any length; CALL, with alternate return
  specifiers (`CALL CHECK(A, B, *10, &20, C)`); RETURN, and RETURN i, which
  goes to the i-th specifier, or to the statement after the CALL if there is
  no i-th; STOP, with or
  without a display; PAUSE, with or without one, which writes the display
  (or `FORTRAN PAUSE`) and suspends the program at DCL's prompt: `CONTINUE`
  goes on at the next statement, `EXIT` or `STOP` end the program, and in
  a batch job or a process with no CLI the program just goes on.
- **Input and output** (chapters 7 and 8 of the language manual): READ,
  WRITE, PRINT, TYPE, ACCEPT, ENCODE, and DECODE, formatted (a FORMAT
  statement's label, an INTEGER variable ASSIGNed one, or a run-time format
  in a CHARACTER value or an array), list-directed (`*`), and namelist
  (NAMELIST groups, `NML=`); a unit number, `*`, or an internal file (a
  CHARACTER variable, element, substring, or array); ERR=, END=, and
  IOSTAT=; implied-DO lists, nested. FORMAT statements are checked as they
  compile, by the rules VMS's FORTRAN run-time library applies
  (`%FORT-E-FMTSYNTAX` points at the character in error). FTNRTL
  runs formatted, list-directed, namelist, and unformatted sequential input
  and output, to the default units, units 0 to 119, and internal files (which,
  like the default unit `*`, take only formatted I/O: `%FORT-E-UNFUNIT`).
- **OPEN and CLOSE** (chapter 9) on sequential, relative, and indexed files on a mounted volume: a host file
  is brought in with COPY. A value known at compile time is checked then
  (`%FORT-E-KEYCHOICE`, `%FORT-E-OPENCONFLICT`, `%FORT-E-NEEDRECL`), and one known only
  when the program runs gets the same rules from FTNRTL, as VMS's FOR numbers. A unit
  with no OPEN is `FORnnn.DAT`, or what the logical name `FORnnn` says; units 5 and 6
  and the default units are SYS$INPUT and SYS$OUTPUT unless `FOR005`, `FOR006`,
  `FOR$PRINT`, `FOR$TYPE`, `FOR$ACCEPT`, or `FOR$READ` is defined. Each unit has its own
  connection, so with `DEFINE SYS$OUTPUT file`, PRINT and unit 6 make a version of the
  file each, as on VMS; `@procedure/OUTPUT=file` shares one. Image exit closes every
  unit by its disposition. `DISPOSE='PRINT'` and `'SUBMIT'` keep the file, as VMS does
  with no queue running. `USEROPEN=name` (section 9.1.28; the name declared EXTERNAL,
  else `%FORT-E-USEROPENNAME`) is a function of the program's that opens the file
  itself: it is given the FAB, the RAB, and the unit's number, each by reference, as
  FTNRTL would have given them to RMS, calls `SYS$CREATE` or `SYS$OPEN` and
  `SYS$CONNECT`, and returns RMS's status; a failure is `OPEFAI` (30), and a RAB it
  leaves unconnected FTNRTL connects. `CONVERT=` (the later manual's, which VMS's
  library has) says how an unformatted unit's numbers lie in its file: `'NATIVE'`, the
  VAX's own, or `'LITTLE_ENDIAN'`, `'BIG_ENDIAN'`, `'CRAY'`, `'IBM'`, `'VAXD'`,
  `'VAXG'`, `'FDX'`, or `'FGX'`, each item converted as VMS's library converts it, its
  floating values through LIBRTL's `CVT$CONVERT_FLOAT`; a value no conversion can hold
  ends the statement with `FLOCONFAI` (95). The logical name `FOR$CONVERTnnn` (nnn the
  unit in three digits) wins over CONVERT= when the unit is opened. A name that isn't
  one of the nine is `KEYVALERR` (45).
- **INQUIRE** (section 9.3), by a unit or by a file, every specifier in the manual. It
  doesn't fail: a unit that can't exist (anything but 0 to 119) has EXIST false, as does a
  file that isn't there, and IOSTAT= is 0. A name that can't be parsed, or has a wildcard,
  is NAMED false and comes back as written; one that parses and isn't there is NAMED true,
  with its expanded name in NAME=. A file's default type here is `.DAT`, or what
  DEFAULTFILE= says. A unit with no file yet exists and has no other answers, so units 5
  and 6 say OPENED false until their first use. Each answer's place may be of any width,
  and asking by both unit and file is `%FORT-E-INQUIREBOTH`, where VMS's library answers for
  the file. A closed file is opened and closed again to look at it, shared, so that a file
  another program holds without sharing answers only EXIST. CONVERT= is the conversion of
  an unformatted unit (`NATIVE` if none) and `UNKNOWN` otherwise.
- **REWIND, BACKSPACE, and ENDFILE** (sections 9.4 to 9.6) on sequential units. REWIND and
  BACKSPACE of a unit not yet connected do nothing; ENDFILE connects it, and the file's form is
  then its next statement's. BACKSPACE reads the file again from its start, as the manual
  describes it, so it costs a pass over the records before. ENDFILE writes a record of one
  character, `^Z`, which a READ takes for an end of file (END= or `IOSTAT=-1`), and a READ after
  it goes on to the records beyond. On a direct unit each is an error (`REWERR` 20, `BACERR` 23,
  `ENDFILERR` 33), and so are ENDFILE on fixed-length records, on an unformatted file that isn't
  segmented, or READONLY, and BACKSPACE where there is no file to read again: a terminal, a
  procedure's data lines, or a file opened with `ACCESS='APPEND'` before a REWIND. REWIND of the
  terminal or a procedure does nothing. VMS's BACKSPACE errors carry a second condition whose
  text govax doesn't have, shown as `-NONAME-F-NOMSG`.

  At a terminal a program may also write unit 5 and read unit 6, as an
  interactive program does; where SYS$OUTPUT isn't a terminal, a READ of unit 6
  is `%FOR-F-ERRDURREA`, as on VMS. A prompt written with `$` leaves the cursor
  after it for the reply, and a prompt the program leaves open when it ends is
  ended, so DCL's next line starts a line of its own. govax's terminal is written
  a line at a time, so a `+` record after a line that ended starts a new line
  where VMS's terminal would overprint the old one; after a `$` record it
  continues that line, as on VMS.
  `WRITE (STR, '(F10.2)') VAL` and `ENCODE (20, '(F10.2)', STR) VAL` both write to
  memory, as `READ` and `DECODE` both read from it. An array is a record per
  element. A record's limit is its own length; what doesn't fit is
  `%FOR-F-OUTSTAOVE`, and what was written before it stays. A record ends filled
  with blanks, and records not reached keep what they held. Past the last record, a
  READ takes END=, a WRITE is `%FOR-F-MORONEREC`, and ENCODE and DECODE, which have
  one record, are too; the rest of ENCODE's record then isn't filled. A format's
  text, H constants, X, T, TL, TR, slashes, groups, reversion, the colon,
  and the dollar sign work as section 8 of the language manual says, as do
  I, O, Z, F, E, D, G, L, A, and Q, both ways, with P, S, SP, SS, BN, and
  BZ, a comma ending an input field early, and Table 8-4's default widths,
  checked against VMS's library. Where it adds to the manual: F shows no
  minus sign on a value that rounds to zeros; E and D keep `-d < n < d+2`
  for a scale factor n, and past that, or with d 0 and n 0, are asterisks;
  an exponent past 99 with no `Ee` drops its letter (`0.1000+101`), and past
  999 is asterisks; and G writes zero in E form. A value too wide for its
  field is asterisks and `OUTCONERR` (63), after which the statement goes
  on; an input field the item can't hold is `INPCONERR` (64), the item set
  to 0; and I or L of an item that isn't an integer or a logical, or F, E,
  D, or G of one that isn't floating, edits its bytes as one and goes on,
  and the statement fails at its end with `FORVARMIS` (61), its records
  written, as VMS's library does. A unit with no OPEN takes blanks in a number as zeros, so `1 2`
  read by I3 is 102 (the manual's rule; BN reads it as 12). A run-time format is checked when it is used: one VMS's FORTRAN
  run-time library would refuse is `SYNERRFOR` (62). A CHARACTER constant used as a format, `PRINT '(1X,I5)', N`,
  is compiled as a FORMAT statement is when it reads as one, and parsed once. A format that runs
  out of data edit descriptors with items left is `INFFORLOO` (60), and a
  record past column 133 `OUTSTAOVE` (66); reading, a record longer than
  199 characters is `INPRECTOO` (22). At a terminal a READ takes at most the
  unit's record, 133 characters by default: a longer line is `ERRDURREA` (39),
  RMS's `RMS-W-TNS`, and the rest of the line is the next READ's.
- **Unformatted sequential I/O** (sections 7.2.1.4 and 7.3.1.4): `WRITE (1) N, X, ARRAY`
  writes its items' bytes one after another as one record, and `READ (1) N, X, ARRAY`
  gives each item as many bytes as it holds, from one record; what the items leave of
  the record is passed over, and `READ (1)` passes a whole record over. Items past the
  record's end are `INPSTAREQ` (67). A unit opened `FORM='UNFORMATTED'`, or with no OPEN
  whose first statement is unformatted, has segmented records, as VMS's do: a record is
  one or more variable-length records of the file, each up to 2,044 bytes (`4*RECL+2`
  with RECL=) and starting with a word that says whether it is the record's first, last,
  only, or a middle segment, so a record may be as long as the program likes. Such a
  file read as segmented, if its records have no segments, is `SEGRECFOR` (35).
  `RECORDTYPE='VARIABLE'`, `'FIXED'` (filled out with zeros), and `'STREAM'` records have
  no segments, and a record longer than RECL is `OUTSTAOVE` (66), with nothing written.
  BACKSPACE steps over a whole record, its segments and all. A formatted statement on an
  unformatted unit, or an unformatted one on a formatted unit, is `MIXFILACC` (31). The
  records match those VMS's library writes, byte for byte.
- **Direct access** (sections 7.2.2 and 7.3.2): `READ (1'5) X` or `READ (1, REC=5) X`,
  formatted or unformatted (never list-directed or namelist: `%FORT-E-DIRECTFORM`), on a
  unit opened `ACCESS='DIRECT'`, whose file has fixed-length records, read and written
  by number as VMS's library does. Records may be written in any order; those between
  the end of the file and a record written past it are zeros, and read as records. A
  formatted record is filled out with blanks, an unformatted one with zeros; a format
  of several records writes or reads the record, then the next. The record number may
  be any numeric expression, converted to INTEGER. A record past the end of the file is
  `ATTACCNON` (36), record 0 or one past MAXREC= `RECNUMOUT` (25), an unformatted record
  too long `OUTSTAOVE` (66), with as much of it written as fits (a formatted one writes
  nothing), a direct statement on a unit not opened for it `OPEDEFREQ` (26), and a
  sequential one on a direct unit `MIXFILACC` (31). A direct READ has no END=.
  `ASSOCIATEVARIABLE=NR` in the OPEN names an INTEGER variable (not a dummy argument)
  that each statement sets to the next record's number, as INQUIRE's NEXTREC= says, so
  `READ (1'NR)` reads the file in order.
- **FIND** `(u'r)` or `(u, REC=r)` (A.3) positions a direct unit at record r without
  reading it: r is then the associated variable's value and NEXTREC's (not r+1, as
  after a READ). Past the end of the file it is `ATTACCNON`.
- **DEFINE FILE** `u(m,n,U,v)` (A.2) describes unit u as m records of n 16-bit words,
  unformatted, with v its associated variable, and opens nothing: the unit's first
  direct statement does, a WRITE making the file (`FORnnn.DAT` unless the unit's
  logical name says otherwise) and a READ or FIND finding it. As VMS's library has it,
  the file is a sequential file of fixed-length records, not the relative file the
  manual says. A DEFINE FILE of a connected unit is `UNIALROPE`, and a second one, or an
  OPEN of a unit DEFINE FILE described, `DUPFILSPE`; DEFINE FILE has no ERR= or IOSTAT=,
  so these are signaled. CLOSE forgets the description.
- **Relative files** (section 9.1.19): `OPEN (1, FILE='PARTS.DAT', ORGANIZATION='RELATIVE',
  RECL=12, ...)` makes or opens a file of numbered cells, each holding a record or none;
  RECL is mandatory for a new one, its records are fixed-length unless
  `RECORDTYPE='VARIABLE'`, and an OPEN with no ORGANIZATION= of a relative file that is
  there opens it as one (another organization asked for is `INCFILORG`, 51). With
  `ACCESS='DIRECT'` its records are read and written by number, as above, a WRITE over a
  record replacing it and a READ of a cell with no record `ATTACCNON` (36); in sequence, a
  READ passes over the empty cells and a WRITE goes after the last record reached
  (`REX`, so `ERRDURWRI`, if one is there). REWIND, BACKSPACE, and ENDFILE are refused on a
  relative unit (`REWERR`, `BACERR`, `ENDFILERR`), as VMS's library refuses them.
- **REWRITE** `(u, fmt)` or `(u)` (section 7.4) writes over the current record, the one
  the unit's last READ or FIND reached, formatted or unformatted, filled out as a WRITE's
  would be; **DELETE** `(u)` deletes the current record, and `(u'r)` or `(u, REC=r)`
  (section 9.7) record r of a relative file, after which the associated variable is r+1;
  **UNLOCK** `(u)` or `UNLOCK u` (section 9.8) frees the record the unit's last READ
  locked on a file opened SHARED, where another unit's READ of it is `SPERECLOC` (52),
  at once. As VMS's library has it, a READ that reached the file gives the unit a
  current record even if it failed, so that RMS refuses the REWRITE (`REWRITERR`, 54) or
  DELETE (`DELERR`, 55); a WRITE, a DELETE by number, or a REWIND, BACKSPACE, or ENDFILE
  leaves none, and then REWRITE and DELETE are `NO_CURREC` (53). On a sequential file
  DELETE is `DELERR`, and REWRITE works where the record keeps its length (or the file's
  records are fixed-length); on a unit not open DELETE is `DELERR`, UNLOCK `UNLERR`
  (56), and REWRITE `NO_CURREC`.
- **Indexed files** (sections 7.1.1.7, 7.4, 9.1.15) work as VMS's FORTRAN run-time library
  has them, held to its runs (`testdata/for88`):

  ```fortran
        OPEN (1, FILE='PARTS.IDX', STATUS='NEW', ORGANIZATION='INDEXED',
       1 ACCESS='KEYED', FORM='UNFORMATTED', RECORDTYPE='FIXED', RECL=4,
       2 KEY=(1:4:INTEGER, 5:10:CHARACTER, 11:14:INTEGER:DESCENDING))
        WRITE (1) 1042, 'WIDGET', 120, 'A1'
        READ (1, KEY='BOLT  ', KEYID=1) NUM, NAME, QTY, BIN
        READ (1, END=11) NUM, NAME, QTY, BIN
  ```

  `KEY=` makes the file's keys, the first the primary key; an OPEN of a file that's there may
  give fewer keys, or none, but each it gives must have the file's place, length, and
  direction (`INVKEYSPE`, 49). A keyed READ takes any of KEY, KEYEQ, KEYGE, KEYGT, KEYNXT,
  KEYNXTNE, KEYLE, and KEYLT, with KEYID= the key (by default the unit's last, then the
  primary). KEYGE and KEYGT are for ascending keys and KEYLE and KEYLT for descending ones,
  the other direction `INVMATKEY` (94); KEYNXT and KEYNXTNE go by the key's own direction.
  A CHARACTER value shorter than the key finds the first record it begins; longer is
  `INVKEYSPE`. An INTEGER value of either length on an integer key is taken at the key's
  size. A READ with no key goes on in the order of the key last read, `END=` at the end. A
  WRITE puts a record where its keys say; a primary key or a no-duplicates key already
  there is `INCKEYCHG` (50), as is a REWRITE that changes the primary key. REWRITE and
  `DELETE (u)` take the record the last READ reached, and leave none (`NO_CURREC`, 53).
  Each failure's IOSTAT is VMS's: no such record `ATTACCNON` (36), a record another unit
  holds `SPERECLOC` (52). Units opened with SHARED each have their own place and key: a
  record one has read is the other's `SPERECLOC` until UNLOCK or the first unit's next
  statement, and what one writes the other sees at once. Without RECORDTYPE an indexed
  file's records are fixed-length, and RECL= is needed to make one. A unit opened with
  `USEROPEN=` may reach its RAB by `FTN$RAB(unit)`, the unit by reference, as VMS's
  `FOR$RAB`: 0 if it has no file. `testdata/fortran/parts.for` and `shared.for` use all of this.
- **Namelist I/O** (sections 4.10, 7.2.1.3, and 7.3.1.3 of the language
  manual) follows VMS's FORTRAN run-time library where the manual is silent.
  `READ (5, PARAM)` passes over records until one has `$PARAM` or `&PARAM`
  in columns 2 on (column 1 is always carriage control, in a character
  constant across records too), then takes `name = values` assignments,
  names with constant subscripts and substrings (`NAME(2)(10:)='HEISENBERG'`),
  until a `$` or `&`. Values are as list-directed input's, with `r*c`, `r*`,
  and nulls; `T` and `F` words, `.TRUE.`, and the like are -1 and 0 to any
  numeric item. Bad syntax is `SYNERRNAM` (17), more values than the
  entity holds `TOOMANVAL` (18), a name not in the group or a reference out
  of bounds `INVREFVAR` (19); each message names what it found, and what
  was stored before the error stays. At a terminal, `?` lists the group's
  names and `=?` its values. `WRITE (6, PARAM)` writes the manual's
  example as

      $PARAM
      NAME    = '                   ', '         HEISENBERG',
      PITCH   =   5.000000    ,
      ROLL    =   5.000000    ,
      YAW     =  0.0000000E+00,
      POSITION        = 3*0.0000000E+00,
      DIAGNOSTICS     = T,
      ITERATIONS      =          10
      $END

  each name padded to the next multiple of 8 past its length, values in
  list-directed output's fields, equal neighbors as `r*value`, and records
  of 80 characters.
- **Variable format expressions:** `FORMAT (<N>F10.<N-1>)` computes a
  number from the program's values when the format's scan reaches it. Any
  number in a FORMAT statement may be one, but H's count; it may be any
  expression that gives a number, function calls and dummy arguments
  included, a REAL's value truncated; a CHARACTER or LOGICAL one is
  `%FORT-E-BADVFE`. A repeat count is computed when the scan reaches it, a
  width, m, d, and e for each item, so an item read earlier in a list can say
  how later ones are read: `FORMAT (I2,<K>I3)`. A value a number there
  couldn't have is `VFEVALERR` (68). A run-time format can't have one:
  `SYNERRFOR` (62).
- **I/O errors:** a statement with ERR=, END=, or IOSTAT= gets FTNRTL's
  status: IOSTAT's variable is set to 0, -1 at an end of file, or the
  error's FOR number (32 for an invalid unit, 40 for an I/O statement
  started in an item of another on the same unit); END= is taken at an end
  of file (ERR= without it), ERR= at an error. A statement with none of
  them stops the program, as on VMS, with the unit, the file's name (none
  for an internal file, or when the error comes before the file is reached),
  and the place the statement was called from; an input conversion error
  shows the text it couldn't convert, and an end of file RMS's own message:

  ```text
  %FOR-F-INPCONERR, input conversion error
    unit 5  file SYS$INPUT:.;
    user PC 00000832
  -FOR-F-INVTEXREC, invalid text is "ABC" in record number 1
  %TRACE-F-TRACEBACK, symbolic stack dump follows
  ...
  ```

  An error, not severe (`OUTCONERR`), shows its message and the program goes
  on. `CALL ERRSNS(fnum, rmssts, rmsstv, iunit, condval)` returns the last
  error's FOR number (24 at an end of file), RMS's status and status value
  when RMS reported it, the unit (-5 for an internal file), and the condition
  value, then clears them, so a second call returns zeros. Each argument is
  an INTEGER variable or array element, or null, all INTEGER\*4 or all
  INTEGER\*2 (which get the low 16 bits), as the manual's D.4.3 says.
- **Structures and records** (sections 2.2.5, 3.4, 4.13, and 4.15 of the
  language manual). A structure declaration describes a record's form; a RECORD
  statement makes records of it:

  ```fortran
        STRUCTURE /ITEM/
          INTEGER*2 BUFLEN, CODE
          INTEGER*4 BUFADR /0/
          UNION
            MAP
              INTEGER*4 RETADR
            END MAP
            MAP
              BYTE RAW(4)
            END MAP
          END UNION
        END STRUCTURE
        RECORD /ITEM/ LIST(3), ONE
        LIST(2).CODE = 5
        LIST(2) = ONE
  ```

  Fields are packed, each where the one before it ends, unless `/ALIGN` says
  otherwise (section 14.3). A union is as long as its longest map, and its maps'
  fields are named as the structure's own (`ONE.RAW(2)`). A field may be
  a nested STRUCTURE (with a field list), a RECORD of a structure declared
  before, or `%FILL`, which only takes space; PARAMETER inside a structure defines
  the unit's constant. Every record starts with its fields' initial values,
  in COMMON too, and a later map's replace an earlier one's bytes. A field
  reference may be used wherever a variable or array element may, but as a DO
  variable, or in DATA, EQUIVALENCE, COMMON, NAMELIST, or SAVE; a record can't be
  in DATA, EQUIVALENCE, NAMELIST, or SAVE. A whole record or substructure, an
  *aggregate*, can do only three things: be assigned to one of the same structure
  declaration, be an argument, by reference (or `%LOC`, `%REF`, never `%VAL` or
  `%DESCR`), to a dummy record of the same form, and be an item of an unformatted
  I/O list. Dummy records may be adjustable arrays.
- **Typeless constants** (2.2.1.4, 2.2.1.6, 2.2.1.7): octal `'777'O` and
  hexadecimal `'FF'X` constants, and Hollerith constants `5HHELLO`, have no type:
  they take the other operand's, or the assignment's target's; where none is
  given, as with two of them, the default integer's. A REAL or COMPLEX target gets
  their bits, moved as an integer, so `X = '8000'X` doesn't fault. Shorter than the
  type they are filled with zeros on the left, or a Hollerith constant with blanks
  on the right; longer is an error if what is cut isn't a zero digit or a blank. A
  character constant in a numeric context is a Hollerith constant. As an argument
  an octal or hexadecimal constant is four bytes, and a Hollerith constant its own
  length. `"177` is an INTEGER, in octal.
- **RADIX-50 constants** (appendix B.3): `6RABCDEF`, in DATA and initial values
  only. Three characters make a word, blanks pad the last, and lowercase is taken
  as uppercase.
- **VOLATILE, AUTOMATIC, and STATIC.** VOLATILE (4.16) names variables, arrays,
  records, dummy arguments, and `/blocks/`, and reaches through EQUIVALENCE; every
  reference goes to memory, and the optimizer never moves, merges, or removes one
  ([section 14.9](#149-what-optimize-does)). AUTOMATIC
  and STATIC come from a later VAX FORTRAN, by way of the HP Fortran manual's 5.3,
  statement forms only: `AUTOMATIC T, K(20)` puts a variable in the routine's stack
  frame, new at each call, with no value until assigned; STATIC, the default, says
  it is in static storage. An AUTOMATIC name can't have an initial value, or be in
  COMMON or SAVE. It may be in a NAMELIST group, whose block each statement using the
  group then fills in. A routine with AUTOMATIC variables isn't reentrant: its
  temporaries are still static (RECURSIVE makes a routine reentrant).
- **RECURSIVE and RESULT** come from a later DEC FORTRAN too, by way of the HP
  Fortran manual's 8.5.1.1 and 8.5.2.1: `RECURSIVE` on a FUNCTION or SUBROUTINE
  statement, before or after a function's type, and `RESULT(name)` after a
  FUNCTION's or ENTRY's argument list. `/RECURSIVE` and `OPTIONS /RECURSIVE` make
  every subprogram they cover recursive. A recursive routine may call itself, and
  each activation has storage of its own
  ([section 14.12](#1412-recursive-and-reentrant-routines)).
- **How arguments are passed:** by reference: a routine that assigns to its
  dummy argument changes the caller's variable. An expression, or a
  variable in parentheses `(K)`, passes a copy. A CHARACTER value (a
  variable, element, substring, constant, or expression) is passed by
  descriptor, class S, as the VAX calling standard says; a whole CHARACTER
  array by a class A descriptor, but an assumed-size one by its first
  element's. A CHARACTER dummy argument declared `CHARACTER*(*)` has its
  actual argument's length, each time the routine is called, and is passed on
  with the descriptor it came with; one declared with a length has that
  length, which must be no more than the actual argument's. A passed-length
  array's elements have the length of the actual argument's.

### 14.3 The FORTRAN command

The command's syntax and qualifiers are in
[section 6.5](#fortran): the source files, joined by `+` and with
`/LIBRARY` ([section 14.4](#144-source-lines)), `/MACRO` and `/NOMACRO`,
`/EXTEND_SOURCE`, `/D_LINES`, `/CONTINUATIONS=n`, `/[NO]I4`,
`/[NO]G_FLOATING`, and `/[NO]OPTIMIZE` (`/OPTIMIZE` by default, [section 14.9](#149-what-optimize-does)); `/[NO]F90`, `/SOURCE_FORM`, `/MODULE`, and `/MODULE_PATH` are in [section 14.13](#1413-fortran-90), and the others are described below. An `OPTIONS` statement before a unit may give `/I4`,
`/NOI4`, `/G_FLOATING`, `/NOG_FLOATING`, `/CHECK`, `/NOCHECK`, `/EXTEND_SOURCE`, `/NOEXTEND_SOURCE`, `/F77`, `/NOF77`, `/F90`, `/NOF90`, `/RECURSIVE`, or `/NORECURSIVE` for that unit alone, each name cut short if it stands for only one of them (but `/F90` and `/NOF90` written in full: `/F` and `/NOF` are still `/F77` and `/NOF77`, as they were before there was a `/F90`); the qualifier takes effect on the lines after the statement, and an `OPTIONS` statement must come before its unit's first statement. From the
host shell, `govax fortran` runs it (`--optimize` and `--no-optimize` are `/[NO]OPTIMIZE`, and `--align value` and `--no-align` are
`/ALIGN=value` and `/NOALIGN`, `--list`, `--list-file file`, `--show keywords`, `--cross-reference`, `--check keywords`, `--warnings keywords`, `--standard keywords`, `--debug keywords`, `--object`, `--object-file file`, and `--recursive` are `/LIST`, `/LIST=file`, `/SHOW=(keywords)`, `/CROSS_REFERENCE`, `/CHECK=(keywords)`, `/WARNINGS=(keywords)`, `/STANDARD=(keywords)`, `/DEBUG=(keywords)`, `/OBJECT`, `/OBJECT=file`, and `/RECURSIVE`, `--f90`, `--no-f90`, and `--source-form form` are `/F90`, `/NOF90`, and `/SOURCE_FORM=form`, `--module dir` and `--module-path dir,...` are `/MODULE=dir` and `/MODULE_PATH=(dir,...)`, and `a.for+lib.tlb/library` an argument with `+`).

**The listing.** `/LIST` writes a listing, by default the source's name with the
type `.LIS`, in the default directory; `/LIST=file` names another. It is written after
errors too, without maps, since that's when it's wanted. Its layout emulates VMS
MACRO's listings: 132 columns and 66 lines to a page, with a two-line heading. Each
line of the source has its number, one from an `INCLUDE` file its include depth before
that, and a message about a line comes under it, with a caret under the column. Each
program unit starts a page. After the whole source come the units' storage maps, in
the same words as the MACRO file's.

```text
SQUARES                                  2-NOV-2026 14:42:20  GOVAX FORTRAN V1.0-115        Page 1
                                         DUA1:[WORK]SQUARES.FOR;1

    1        PROGRAM SQUARES
    2        INTEGER I, N
    3        INCLUDE 'LIMITS.FOR/LIST'
  1 1        PARAMETER (MAX = 10)
    4        DO 20 I = 1, MAX
    5        GO TO 30
                   ^
%FORT-E-UNDEFLBL, statement label 30 is never defined
    6  20    N = I * I
    7        END
```

`/SHOW` says what a listing holds: `ALL`, `NONE`, `[NO]INCLUDE`, and `[NO]MAP`, cut
short if you like, `/SHOW` alone being `ALL` and `/NOSHOW` `NONE`. With no `/SHOW` a
listing has the maps, and the lines of only those `INCLUDE` files whose string says
`/LIST` (section 1.4.2 of the manual); `/SHOW=INCLUDE` has every included line. A line
with a message about it shows whatever was asked for. `/SHOW` without `/LIST` is only
the message `%FORT-I-NOLISTING`.

`/CROSS_REFERENCE` follows each unit's map with where its names and labels are
mentioned. Each mention is a line number, with `D` if the line says what the name is
(any specification statement, or a label on the line) and `A` if it gives the name a
value (an assignment, `DATA`, a `DO` variable, an input item, `ASSIGN`); a line that
only uses the name has neither. A line that does both, as `N = N + 1` does, shows both.
It is written after errors too, for the names the analysis reached.

```text
Cross reference for SQUARES                 (D defined, A assigned, a blank is used)
  I     INTEGER   2D    4A    5
  N     INTEGER   2D    5A
  MAX   constant  1:1D  4
  20    label     4     6D
```

Rows go variables, constants, routines, then common blocks, namelists, and structures,
alphabetically within each, then labels by number. A mention on a line of an `INCLUDE` file
has its include depth first, so `1:1D` is that file's line 1, included at depth 1, as
the source lines above show it. The mentions are in the order the source has them. A name from a text library's module has a row only if the program uses it.
A statement function's dummy argument, a program unit's own name, and a record's field
have none. `/CROSS_REFERENCE` without `/LIST` is only `%FORT-I-NOLISTING`.

`CDEC$ TITLE 'string'` and `CDEC$ SUBTITLE 'string'` set the heading's first field and
its second line's, by the manual's section 10.3.3: a directive takes effect on the page
*after* the one it's on, the last of each kind on a page winning, and one without a
string changes nothing. So a directive on a program's first line doesn't head page 1. With no
`TITLE` a page's title is its program unit's name.

**Run-time checks.** `/CHECK` asks the compiled code to look out for what's wrong:

| Keyword | What's checked | What happens |
| --- | --- | --- |
| `BOUNDS` | Each subscript against its dimension, and `1 <= first <= last <= length` for each substring | The `INDEX` instruction's trap, `%SYSTEM-F-SUBRNG` |
| | An adjustable array's bounds at each entry point defining it, an upper below its lower being wrong | `%FOR-F-ADJARRDIM` |
| | A Fortran 90 array section's first and last subscripts, once before its assignment's loops, and each of a vector subscript's values | `%SYSTEM-F-SUBRNG` |
| | Two arrays' extents in one Fortran 90 array assignment, where they weren't known to be equal when compiling, and an array constructor's values against the section it is stored in | `%FOR-F-NOTCONFOR` (FORTRAN error number 300) |
| | An assumed-shape dummy's argument, at each entry point: a class NCA or class A descriptor of the dummy's rank, nothing else | `%FOR-F-BADARRDESC` ((FORTRAN error number 303) |
| `OVERFLOW` | Integer arithmetic, each unit's entry masks setting the IV bit | `%SYSTEM-F-INTOVF` |
| `POINTERS` | A Fortran 90 pointer's target, where it is used: the pointer must be associated (a pointer nullified, deallocated, or never assigned isn't) | `%FOR-F-NOTASSOC`, "pointer is not associated" ((FORTRAN error number 311) |
| | An allocatable array's element, the whole array (an argument, an output list's item), or its bounds (`SIZE`, `LBOUND`, `UBOUND`), where it is used: the array must be allocated | `%FOR-F-UNALLOCATED`, "allocatable array is not allocated" ((FORTRAN error number 312) |
| `UNDERFLOW` | Floating arithmetic, each entry point setting the PSW's FU bit | `%SYSTEM-F-FLTUND_F`, not a quiet zero |

The keywords also come as `NOBOUNDS` and so on, with `ALL` and `NONE`, cut short if you
like, in order: `/CHECK=(ALL,NOBOUNDS)`. `/CHECK` alone is `ALL`, and `/NOCHECK`, the
default, is `NONE`. Each unit keeps its own checks, so a routine compiled without
`OVERFLOW` doesn't trap, even called from one compiled with it.

An array has no upper bound to check in an assumed-size last dimension, or in a dummy
argument's last dimension of `(1)`, the way FORTRAN-66 wrote `(*)`: only the lower is
checked. The checks run where the subscript would be computed, so the second operand of
a `.AND.` that isn't reached isn't checked. `/OPTIMIZE` takes a check away only if it
can show the value is in range. A value that will fail is still checked, and one that
is never used too, so a program compiled both ways fails the same. It may check a value
once where the source asks twice, or before a loop whose first trip surely would. Under
`OVERFLOW`, the optimizer treats integer arithmetic as it does division, and code may run
a little slower for that as well as for the checks. A `DO` variable that passes the
integer limit when it steps after the last trip overflows like any other, and a shift
or bit function never does.

A subscript that is a constant outside its array's bounds is `%FORT-W-SUBSCRIPTRANGE`, with
or without `/CHECK`, since the program is surely wrong even if it never reaches the statement.

`POINTERS` tests the longword that holds the target's address (a pointer's own, or the POINTER
of an array pointer's or allocatable array's descriptor) where the place would be reached, so,
as for `BOUNDS`, `IF (ASSOCIATED (P) .AND. P%KEY .GT. 0)` and `DO WHILE (ASSOCIATED (Q))` work
as they read. Without it, a disassociated pointer's target is at address 0, an access
violation, and an array after `DEALLOCATE` may be read from the memory it gave back. What it
can't see is a pointer whose target has gone some other way: deallocated through another
pointer, or a routine's local variable after the routine returned. A pointer itself (in `=>`,
`NULLIFY`, `ALLOCATE`, `DEALLOCATE`, `ASSOCIATED`, or passed to a pointer dummy) isn't tested,
and neither is an assumed-shape dummy, whose actual argument was.

**Warnings.** `/WARNINGS` says what the compiler is to tell you, beyond errors, which it always does:

| Keyword | Default | What's said |
| --- | --- | --- |
| `GENERAL` | on | Its warnings and informational messages that no keyword below asks for |
| `DECLARATIONS` | off | `%FORT-W-UNDECLARED` for each name with no type of its own, the ones `IMPLICIT NONE` would refuse, and `HOSTHIDDEN` for each name an internal procedure declares (a dummy argument among them) that its host has too, which the procedure then can't reach |
| `UNUSED` | off | `%FORT-W-UNUSEDNAME` for a name only declared, `UNUSEDDUMMY` for a dummy argument never mentioned, `UNREAD` for a variable given a value that nothing reads, and `UNUSEDLABEL` for a label nothing refers to |
| `ALIGNMENT` | off | `%FORT-I-ALIGNFIELD` and `ALIGNCOMMON`, as `CDEC$ OPTIONS /WARN=ALIGNMENT` does from each unit's start |
| `ARGUMENT_CHECKING` | off | `%FORT-W-ARGTYPEW` and `ARGRANKW` for an argument, of a reference without an explicit interface to a routine of the same file, whose type, kind, or rank isn't its dummy argument's (the HP Fortran compiler's keyword; through an explicit interface these are errors) |

The keywords also come as `NOGENERAL` and so on, with `ALL` and `NONE`, cut short if you like, applied in
order to the default: `/WARNINGS=UNUSED` adds to it, and `/WARNINGS=(NONE,UNUSED)` shows only that.
`/WARNINGS` alone is `ALL`, and `/NOWARNINGS` is `NONE`. What isn't shown doesn't count: a compilation whose
only warnings were held back ends with a good `$STATUS`, and a listing doesn't have them either.

`UNUSEDNAME` means only declared, and isn't reported for a name in a
common block or an `EQUIVALENCE` list (a module's private variables are reported: no user can reach them), one an `INCLUDE` file declares, an `EXTERNAL` name that isn't a dummy
argument (naming a `BLOCK DATA` unit that way gets it linked), or one declared to type a statement function's
dummy argument or an implied DO's variable in `DATA` or an array constructor (under `IMPLICIT NONE` that
declaration is the variable's type). `UNREAD` goes by the order of the statements, not the order they run in, so a value read on
any line of the unit, or passed as an argument, counts as read; and it isn't reported for a dummy argument, a
function's value, a `DO` variable, or a name in a common block, an `EQUIVALENCE` list, or a `NAMELIST` group, or one
that is `VOLATILE`, a pointer, a `TARGET`, or from a `USE`, since something other than the unit's own statements
may read those. `HOSTHIDDEN` isn't reported for a generic interface, which extends its host's of the same name.
After an error nothing is reported as unused, since the statement in error may have been the use.
`DECLARATIONS` reports every name in an `INCLUDE` file too, used or not, in each unit including it, as
`IMPLICIT NONE` would refuse them: a program that relies on implicit typing and shares its common blocks that way
gets a great many.

**Conformance to a standard.** `/STANDARD` flags what a program does that a standard doesn't have, for a program
meant to move to another compiler. `F77` judges by FORTRAN-77 and `F90` by Fortran 90; with neither, each unit is
judged by its `/F90` setting: Fortran 90 for free form and `/F90`, FORTRAN-77 for `/NOF90`. Fortran 90 here takes
in Fortran 95, as `/F90` does: `FORALL`, `PURE`, `ELEMENTAL`, `NULL`, `CPU_TIME`, a masked `ELSEWHERE`, and the
`I0`, `B0`, `O0`, `Z0`, and `F0.d` edit descriptors are flagged only under FORTRAN-77, and the obsolescent and
deleted features are Fortran 95's. Each finding is
`%FORT-I-EXTENSION`, informational, naming the standard (`extension to Fortran 90: the BYTE statement`), so a flagged
program still compiles with a good `$STATUS`, and its code is the same:

| Keyword | What's flagged |
| --- | --- |
| `SYNTAX` | DEC's statements (`TYPE`, `STRUCTURE`, `BYTE`, ...), `*n` lengths on types other than `CHARACTER`, initial values in slashes in a type statement, Hollerith, DEC's octal and hexadecimal, and RADIX-50 constants, `Q` exponents, `.XOR.`, a sign straight after an operator, `%LOC` and its kin, record fields with `.`, null arguments, control list specifiers and word values the standard lacks, `READ (u'r)`, the `Q` and `$` edit descriptors, a descriptor with no width, a width of 0 on `E`, `D`, `G`, `L`, `A`, `EN`, or `ES`, variable format expressions, names with `$`, and DEC's intrinsic functions and subroutines. Under FORTRAN-77, also everything Fortran 90 added (`::` and attributes, kinds, modules, `USE`, derived types and `%`, `ALLOCATE`, pointers, `WHERE`, `SELECT CASE`, `EXIT`, `CYCLE`, construct names, sections, constructors, keyword arguments, defined operators, `==` and its kin, `"…"` constants, the `B`, `O`, `Z`, `EN`, and `ES` edit descriptors, its specifiers and intrinsics, and Fortran 95's `FORALL`, `PURE`, `ELEMENTAL`, `NULL`, `CPU_TIME`, and zero widths) and what it adopted from DEC (`DO WHILE`, `END DO`, a `DO` without a label, `IMPLICIT NONE`, `INCLUDE`, `NAMELIST`, `RECURSIVE`, names over six characters or with `_`) |
| `SOURCE_FORM` | Under FORTRAN-77: tabs in the first six columns, small letters outside constants and comments, `!` comments, debugging lines, a statement past column 72 (under `/EXTEND_SOURCE`), more than 19 continuation lines, and free source form, once per file. Under Fortran 90: a tab anywhere, debugging lines, past column 72, more than 19 continuation lines in fixed form or 39 in free form, and a free-form comment line over 132 characters |
| `OBSOLESCENT` | Under Fortran 90 only (on with `SYNTAX` unless named), Fortran 95's obsolescent features (its B.2), each `%FORT-I-OBSOLESCENT`: the arithmetic `IF`, the computed `GO TO`, an alternate return (a `*` dummy, `*label` in a `CALL`, `RETURN i`), loops sharing a terminal statement, a loop ending anywhere but at `END DO` or `CONTINUE`, a statement function, `DATA` among the executable statements, a `CHARACTER*(*)` function, the `CHARACTER*n` form of a length (not `CHARACTER*(*)`, nor `C*n` after a name), and fixed source form, once per file at its first statement; and the features Fortran 95 deleted (its B.1), each `%FORT-I-DELETED`, which govax still compiles: `ASSIGN`, the assigned `GO TO`, an assigned format (`PRINT K, X`), `PAUSE`, the `H` edit descriptor, a `REAL` or `DOUBLE PRECISION` `DO` variable, and a jump to `END IF` from outside its `IF` block |

The keywords also come as `NOSYNTAX`, `NOSOURCE_FORM`, and `NOOBSOLESCENT`, with `ALL` and `NONE`, cut short if you
like. `/STANDARD` alone, or with only `F77`, `F90`, and `NO` keywords, starts from `ALL`, and the default is
`/NOSTANDARD`; `/STANDARD=(NOSYNTAX,OBSOLESCENT)` looks for the obsolescent features alone.
`/WARNINGS=NOGENERAL` doesn't hold these back, since you asked for them.

Under `SYNTAX` an intrinsic function in a constant expression (a `PARAMETER`'s value, an initial value, a bound, a
kind, a `CASE` value) is judged too, though govax computes every function it can there, as VAX FORTRAN did:
FORTRAN-77 has no function in a constant expression, and Fortran 90 only an elemental one whose arguments and value
are `INTEGER` or `CHARACTER`, besides `REPEAT`, `TRIM`, and the inquiry and `SELECTED_` functions. So
`PARAMETER (N = CEILING(2.5))` is `extension to Fortran 90: a REAL argument to CEILING in a constant expression`.
Beyond that, what a program *means* isn't looked at: a non-integer subscript, `.AND.` of integers, and a character
variable beside a number in a common block aren't flagged, and neither is anything in a text library's
module. VAX FORTRAN's short spellings are: `FUNCTION F` for `FUNCTION F()`, `&s` for an alternate return's `*s`,
and a bare `X` for `1X` in a format.

**Objects in one step.** `FORTRAN/OBJECT` runs MACRO on the MACRO file it wrote, so that `FORTRAN/OBJECT`, `LINK`, `RUN`
works as it does on VMS. The MACRO file is kept, so `/OBJECT/NOMACRO` is refused. The object is the source's name with
type `OBJ`, in the default directory, unless `/OBJECT=file` says otherwise, whatever `/MACRO=` calls the MACRO file. MACRO's messages appear as they
do when it's run by hand, and a compilation with errors assembles nothing. The default is `/NOOBJECT`, unlike VAX
FORTRAN's.

**Debugging.** `/DEBUG` says what MACRO is to write for the debugger, by writing `.ENABLE DEBUG` or
`.DISABLE TRACEBACK` in the MACRO file, so that a plain `MACRO` command does it:

| Form | Debugger records | Traceback records |
| --- | --- | --- |
| `/NODEBUG`, the default | no | yes |
| `/DEBUG`, `/DEBUG=ALL` | yes | yes |
| `/DEBUG=TRACEBACK` | no | yes |
| `/DEBUG=SYMBOLS` | yes | no |
| `/DEBUG=NONE`, `/DEBUG=NOTRACEBACK` | no | no |

A list naming what's wanted means only that, as with MACRO's `/DEBUG`, and `NOSYMBOLS` or `NOTRACEBACK` alone takes from
the default. `/DEBUG` doesn't turn the optimizer off, so under `/OPTIMIZE`, the default, it gets `%FORT-I-DEBUGOPTIMIZE`:
a variable may be in a register, its home out of date. To debug, say both, as the DCL Dictionary's examples do, and link
with `/DEBUG` too, as [section 14.10](#1410-debugging-a-compiled-program) shows.

**Traceback lines.** A traceback names each routine's FORTRAN line, the line of the statement that was running (for a
routine that called another, the call's), as VAX FORTRAN's did:

```text
%SYSTEM-F-ABORT, abort
%TRACE-F-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

TRACED          INNER                              14      00000047  00000673
TRACED          OUTER                               9      00000018  0000062B
TRACED          TRACED                              3      0000000F  0000060F
```

MACRO's traceback records carry no line numbers, so the compiler marks its MACRO file with a comment, `; TBT$ FORTRAN`,
and govax's MACRO, seeing it, gives the object a table of the FORTRAN lines in its traceback records; any other MACRO
reads the comment as a comment. Under `/DEBUG` the object's table is the MACRO file's, for the debugger, and a traceback
(`RUN/NODEBUG`) finds the FORTRAN line through the MACRO file's comments; an object assembled `/DEBUG` and linked without
it has no lines. `/DEBUG=NOTRACEBACK` writes no traceback records at all.

**FORTRAN-66.** `/NOF77` reads a program as FORTRAN-66 did where FORTRAN-77 changed the
meaning. The default is `/F77`:

| What | `/F77` | `/NOF77` |
| --- | --- | --- |
| A `DO` whose limits give no passes | Runs no times | Runs once |
| OPEN's default `STATUS=` | `'UNKNOWN'` | `'NEW'` |
| OPEN's default `BLANK=` | `'NULL'` | `'ZERO'` |
| `EXTERNAL SIN` | A routine of your own called `SIN` | The library's function; `EXTERNAL *SIN` is your own |

**Recursion.** `/RECURSIVE` makes every FUNCTION and SUBROUTINE of the compilation
recursive, as if each said `RECURSIVE`; never a main program or BLOCK DATA.
`/NORECURSIVE`, the default, leaves recursive only the routines that say so, and an
`OPTIONS /RECURSIVE` or `OPTIONS /NORECURSIVE` before a unit changes it for that unit.
The program means the same either way unless it reads a local variable it didn't set in
the same call, which FORTRAN-77 leaves undefined;
[section 14.12](#1412-recursive-and-reentrant-routines) has the rules and their costs.

**Layout.** `/[NO]ALIGN` isn't in VAX FORTRAN V5.0, whose structures and common blocks
are always packed, and which is the default here. It comes from a later VAX
FORTRAN, by way of the HP Fortran manual's OPTIONS directive:

| Form | Meaning |
| --- | --- |
| `/NOALIGN`, `/ALIGN=NONE`, `/ALIGN=PACKED` | PACKED for both classes: any byte |
| `/ALIGN`, `/ALIGN=ALL`, `/ALIGN=NATURAL` | NATURAL for both classes |
| `/ALIGN=class=rule`, `/ALIGN=(class=rule,...)` | The rule for that class, packed for a class not named |

The classes are `RECORDS` (or `STRUCTURES`) and `COMMONS`, and the rules
`PACKED`, `NATURAL`, and for `COMMONS` only `STANDARD`. Keywords may be cut
short: `/ALIGN=RECO=NATU`. A **natural boundary** is an INTEGER's, LOGICAL's,
or REAL's length, at most 8; 16 for any COMPLEX; 1 for CHARACTER; for a
substructure or a union the largest of its fields', and for an array its
element's. `STANDARD` is the same, at most 4. A structure laid out by
`NATURAL` has a length that is a multiple of its boundary, so that a record
array's elements stay aligned, and a record of it in static storage is on that
boundary (an AUTOMATIC record only on a longword, all a stack frame's address
promises). A common block's program section is aligned as strictly as its names
need. The setting where a `STRUCTURE` or `COMMON` statement stands is the one
that lays it out, so a program may mix them with `CDEC$ OPTIONS` groups
([section 14.4](#144-source-lines)). Units that exchange records or share a
block must agree: a record argument of another layout is `RECORDARG`, and a
block declared alike but laid out differently the warning `COMMONLAYOUT`.

### 14.4 Source lines

A FORTRAN source is laid out in columns, from its days on punched
cards (the language manual's section 1.3). This is *fixed form*, every
file's but a `.F90` file's, whose free form is in [section 14.13](#1413-fortran-90):

| Columns | Field |
| --- | --- |
| 1-5 | the statement label, 1 to 5 digits (blanks and leading zeros don't count) |
| 6 | the continuation indicator: anything but a blank or 0 makes the line part of the statement before it |
| 7-72 | the statement (to 132 with `/EXTEND_SOURCE`) |
| 73-80 | a sequence number, ignored (none with `/EXTEND_SOURCE`) |

A tab within the first six columns ends the label field
(*tab-format* lines): after it, a digit from 1 to 9 is the continuation
indicator, and anything else starts the statement. A C, `*`, or `!` in
column 1, or a blank line, is a comment; a `!` elsewhere starts a
comment to the end of the line, unless it's in a character or Hollerith
constant. A D in column 1 marks a debugging line, compiled with
`/D_LINES` and a comment otherwise. A statement may have 19
continuation lines, or as many as `/CONTINUATIONS=n` says (to 99).

`CDEC$` lines are compiler directives (`CDEC$` in columns 1 to 5, a blank or
tab in column 6, no continuation lines), which may stand anywhere, before a
unit or among its statements:

| Directive | What it does |
|---|---|
| `CDEC$ IDENT 'string'` | The object module's identification. A file is one module, so the file's first IDENT counts, and later ones are ignored. |
| `CDEC$ PSECT /block/ attr[,attr]...` | Changes a common block's program section (`//` for blank common): `LCL` or `GBL`, `[NO]WRT`, `[NO]SHR`, and `ALIGN=n`, a power of two from 0 (a byte) to 9 (a page). |
| `CDEC$ TITLE ['string']`, `CDEC$ SUBTITLE ['string']` | The listing's page headings ([section 14.3](#143-the-fortran-command)). |
| `CDEC$ OPTIONS /option[/option]...` ... `CDEC$ END OPTIONS` | A group of declarations with their own alignment (nesting to 100 levels). An option is `/[NO]ALIGN[=value]`, as on the command ([section 14.3](#143-the-fortran-command)), or `/WARN=[NO]ALIGNMENT`, an informational message for each field or common name not on its natural boundary, off unless asked for. A group changes only the classes it names, must be in one unit, after a `SUBROUTINE`, `FUNCTION`, or `BLOCK DATA` statement and before the executable statements, and can't begin or end inside a structure declaration. |

A string is at most 31 printable characters. Every unit of a file that names
a block must leave it with the same attributes (`%FORT-E-PSECTDIFFER`); a
store to a `NOWRT` block is an access violation when the program runs. FORTRAN
sees only one file, so for separately compiled files that disagree it is LINK
that warns, as VMS's does, and the block takes its attributes from the first
module that defines it, so the order of LINK's input can decide whether it is
writable (alignment excepted: the largest counts, and never conflicts):

```text
%LINK-W-MULPSC, conflicting attributes for psect BLK
	in module VNOWRT file DUA2:[000000]VNOWRT.OBJ;1
```

To keep them alike, put such a directive in an `INCLUDE` file with the block's
COMMON statement.

`INCLUDE 'file'` reads a file (type `.FOR` unless given) in the
statement's place. A file is found relative to the file that includes
it: on the host in its directory, on a volume on its device and in its
directory. Included files may include others, ten deep.

`INCLUDE '(module)'` reads a text library's module
([section 6.5](#fortran) makes one), found in the first of these that has it:

1. the libraries given with the source: `FORTRAN PROG+MYDEFS/LIBRARY`, in order
   (a library's type is `.TLB` by default);
2. the library or search list the logical name `FORT$LIBRARY` names;
3. `SYS$LIBRARY:FORSYSDEF.TLB`, if there is one: on the system volume,
   govax's modules below as a text library, which `LIBRARY/TEXT` can add
   modules to;
4. govax's internal built-in definition modules.

`INCLUDE 'lib(module)'` reads only that library, found as an INCLUDE file is.

The built-in modules let a program name what VMS defines without having VAX
FORTRAN's FORSYSDEF.TLB. Each holds the names of VMS's definition file of that
name, with their values, as `INTEGER*4` and `PARAMETER` statements:

```fortran
      INCLUDE '($SSDEF)'
      INCLUDE '($SYSSRVNAM)'
      INTEGER*4 STATUS, NOW(2)
      STATUS = SYS$GETTIM(NOW)
      IF (STATUS .NE. SS$_NORMAL) CALL LIB$SIGNAL(%VAL(STATUS))
```

| Modules | What they define |
|---|---|
| `$SSDEF`, `$RMSDEF`, `$LIBDEF`, `$FORDEF`, `$MTHDEF`, `$OTSDEF`, `$STRDEF`, `$SHRDEF`, `$CLIDEF` | Condition values |
| `$FORIOSDEF` | `FOR$IOS_name`: the number `IOSTAT=` returns for each FORTRAN error (for an end of file, -1 instead) |
| `$SYSSRVNAM` | Every system service as an `INTEGER*4` function named in `EXTERNAL` |
| `$CHFDEF` | A handler's arrays: offsets, and the structures `CHFDEF`, `CHFDEF1`, and `CHFDEF2` |
| `$JPIDEF`, `$SYIDEF`, `$DVIDEF`, `$LNMDEF`, `$LKIDEF` | Item codes |
| `$QUIDEF`, `$SJCDEF`, `$JBCMSGDEF` | The batch queues: `$GETQUI`'s and `$SNDJBC`'s functions, items, and flags, and the job controller's condition values |
| `$IODEF`, `$TTDEF`, `$TT2DEF`, `$DCDEF`, `$DEVDEF`, `$MSGDEF`, `$FIBDEF`, `$ATRDEF` | I/O functions, devices, and the disk ACP |
| `$FABDEF`, `$RABDEF`, `$NAMDEF`, `$XABDEF` | RMS's blocks, as constants |
| `$DSCDEF`, `$STSDEF`, `$PSLDEF`, `$PRVDEF`, `$PRTDEF`, `$STATEDEF` | Descriptors, condition fields, the PSL, privileges, protections, process states |
| `$SECDEF`, `$PRCDEF`, `$PQLDEF`, `$LCKDEF`, `$ACCDEF`, `$BRKDEF`, `$OPCDEF` | Other services' flags and blocks |
| `$LIBCLIDEF`, `$LIBDCFDEF`, `$LIBDTDEF`, `$LIBVMDEF`, `$SMGDEF` | The run-time library's other constants |

A module costs a program only the time to read it: a constant makes no code or
storage, its lines stay out of the MACRO file without `/LIST`, and an `EXTERNAL`
in a text library's module (of any library, not only these) reaches the object
module only if the unit uses the name. An `EXTERNAL` statement in the program's
own files always does, used or not, since that's how a BLOCK DATA unit gets linked.

To read them, look in `SYS$LIBRARY:FORSYSDEF.TLB` on the system volume
(`LIBRARY/TEXT/EXTRACT=module`), or make the text library with
`go run ./internal/fortran/sysdef/mkforsysdef` in govax's source directory.
`FORT$LIBRARY` or `/LIBRARY` can name a changed copy.

An INCLUDE's lines appear in the MACRO file only with `/LIST`, as in
`INCLUDE 'limits/LIST'` or `INCLUDE '(TIMES)/LIST'`, and `/NOLIST`, the default,
leaves only comments naming the file ([section 14.5](#145-the-macro-file)). A
file must itself be listed for an INCLUDE in it to list anything.

`FORTRAN A+B` compiles the files as one source, one after the other, to one
MACRO file named for `A`. A program unit can even run on from one into the next.

A problem with a line's layout is reported with the line and column;
after an error no MACRO file is written, and a fatal error (an INCLUDE
file that can't be read) stops the compilation:

```text
$ FORTRAN BAD
%FORT-E-BADLABEL, statement label field holds "X", which is not a label of 1 to 5 digits
  at line 2 of DUA1:[WORK]BAD.FOR;1
    X   Y = 2
  --^
%FORT-F-INCLOPEN, can't read the INCLUDE file 'NOWHERE': SYSTEM-W-NOSUCHFILE, File DUA1:[WORK]NOWHERE.FOR not found
  at line 5 of DUA1:[WORK]BAD.FOR;1
        INCLUDE 'NOWHERE'
  --------------^
%DCL-E-FORERRORS, 2 error(s) compiling DUA1:[WORK]BAD.FOR;1; no MACRO file written
```

### 14.5 The MACRO file

The MACRO file is meant to be read beside the program it came from. It
starts with what made it, and holds every line of the source as a
comment, with its number, just before the instructions it became, so
comments and declarations appear where they are in the source. Comments name
each INCLUDE file where it starts and ends, and with `/LIST` on the INCLUDE
its lines are there too, each with its include depth before the number.
For this program and its INCLUDE file,
`LIMITS.FOR`, which holds `INTEGER N`:

```text
      PROGRAM SQUARES
C     Squares of the first N integers
      INCLUDE 'limits/LIST'
      DO 10 I = 1, N
	PRINT *, I,
	1  I*I
10    CONTINUE
      END
```

`FORTRAN/NOOPTIMIZE` writes this `SQUARES.MAR`, the compiler's plain code, which the optimizer's output
([section 14.9](#149-what-optimize-does)) is an improvement on:

```text
	.TITLE	SQUARES
	.IDENT	/01/
;
; Compiled by GOVAX FORTRAN V1.0-712 on  2-NOV-2026 09:14:22.05
; from DUA1:[WORK]SQUARES.FOR;1
; by the command FORTRAN/NOOPTIMIZE SQUARES
;
; Each line of the FORTRAN source appears as a comment, with its line number, before
; the instructions it became. An INCLUDE file's lines appear only with INCLUDE's
; /LIST, their include depth before the number; a comment names the file either way.
; Each routine's storage map says where its variables are.
;
	$DSCDEF				; descriptor codes, DSC$K_

; Storage map for SQUARES, the main program
;   N     INTEGER  $LOCAL+0  SQUARES.N
;   I     INTEGER  $LOCAL+4  SQUARES.I
;

	.PSECT	$LOCAL,PIC,CON,REL,LCL,NOSHR,NOEXE,RD,WRT,LONG
SQUARES.N:
	.BLKL	1			; N
SQUARES.I:
	.BLKL	1			; I
SQUARES.$C1:
	.BLKL	1			; DO 10's count
SQUARES.$T1:
	.BLKL	1			; temporary

	.PSECT	$PDATA,PIC,CON,REL,LCL,SHR,NOEXE,RD,NOWRT,LONG
SQUARES.$IO1:
	.WORD	8			; an I/O statement's control block: its size
	.WORD	^X0000			; flags: none
	.LONG	0			; (not used yet)
SQUARES.$D1:
	.WORD	4			; length
	.BYTE	DSC$K_DTYPE_L,DSC$K_CLASS_S
	.ADDRESS SQUARES.I
SQUARES.$D2:
	.WORD	4			; length
	.BYTE	DSC$K_DTYPE_L,DSC$K_CLASS_S
	.ADDRESS SQUARES.$T1

	.PSECT	$CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG
;    1        PROGRAM SQUARES
	.ENTRY	SQUARES,^M<>
;    2  C     Squares of the first N integers
;    3        INCLUDE 'limits/LIST'
; INCLUDE file DUA1:[WORK]LIMITS.FOR;1:
;1   1        INTEGER N
; end of DUA1:[WORK]LIMITS.FOR;1
;    4        DO 10 I = 1, N
	MOVL	SQUARES.N,SQUARES.$C1	; DO 10's count
	MOVL	#1,SQUARES.I
	TSTL	SQUARES.$C1
	BGTR	SQUARES.$2
	BRW	SQUARES.$1
SQUARES.$2:
SQUARES.$3:				; DO 10's body
;    5  	PRINT *, I,
;    6  	1  I*I
	PUSHL	#-1
	PUSHAB	SQUARES.$IO1
	CALLS	#2,G^FTN$WRITE_SL
	PUSHAQ	SQUARES.$D1
	CALLS	#1,G^FTN$IO_ITEM
	MULL3	SQUARES.I,SQUARES.I,SQUARES.$T1
	PUSHAQ	SQUARES.$D2
	CALLS	#1,G^FTN$IO_ITEM
	CALLS	#0,G^FTN$IO_END
;    7  10    CONTINUE
SQUARES.L10:
	INCL	SQUARES.I
	DECL	SQUARES.$C1		; one pass fewer
	BLEQ	SQUARES.$4
	BRW	SQUARES.$3
SQUARES.$4:
SQUARES.$1:
;    8        END
	MOVL	#1,R0			; SS$_NORMAL
	RET

	.END	SQUARES
```

Each source line's prefix is one tab stop wide, so tab-format lines keep
their layout. What to look for in the code:

- **The module** is named for the file's first program unit (here the
  PROGRAM statement's name; a main program without one is named
  `file$MAIN`, as section 4.12 of the language manual says), and `.END`
  names the main program, the image's transfer address. Each program
  unit is a routine, a `.ENTRY` with its register save mask, called by
  `CALLS` under the VAX calling standard.
- **Storage is static.** Each routine's variables, arrays, and the
  compiler's cells are in the `$LOCAL` program section, named
  `routine.name` (`SQUARES.I`), so the debugger can
  name them ([section 14.10](#1410-debugging-a-compiled-program)); constants, descriptors, and I/O control blocks are in
  `$PDATA`, read-only; the code is in `$CODE`. The compiler's own names
  have a `$`: `$Cn` a DO loop's count, `$Sn` its step, `$Tn` a
  temporary, `$Kn` and `$Fn` constants, `$Dn` descriptors, `$IOn` I/O
  control blocks, `$Xn` part of an expression set aside, and `$n` a
  label. FORTRAN's label 10 is `SQUARES.L10`. A name longer than MACRO's
  31 characters becomes a numbered one, `.$Nn`, listed in the storage
  map.
- **Common blocks** come first in the file, each once, as long as the
  longest declaration of it in the file, and holding every unit's initial
  values: a program section of the block's name (blank common's is
  `$BLANK`), overlaid, so that LINK starts every module's part at one
  place. A unit's names in it are assignments, `STORE.TOTAL =
  SHARED.$BASE+4`, as are names that EQUIVALENCE overlays, and take no room.
- **Initial values** are in the storage itself: `.LONG`, `.WORD`, `.BYTE`,
  and `.ASCII`, with `.BLKB` for the gaps. A floating value is in
  hexadecimal, its source spelling in the comment; items in a row with one
  value are a repetition, `.LONG 0[1000]`.
- **Dummy arguments** are reached through the argument list:
  `ISQ.N = 4` names N's offset, and `@ISQ.N(AP)` is N.
- **A DO loop** computes its iteration count first, skips the body if
  it is zero or less, and counts down at the end (section 5.3.1.1 of
  the manual); the variable ends one step past its last value.
- **Every branch reaches** however far its target is: a conditional
  branch is the opposite condition's byte branch around a `BRW`.

### 14.6 FTNRTL, the run-time library

FTNRTL.EXE holds the routines compiled programs call (I/O, STOP, and so
on). It is a shareable image written in MACRO-32, its sources in
`internal/ftnrtl` (`mar/*.mar` and the options file `ftnrtl.opt`), and
built into govax, so it is always there; the system volume has a copy in
`SYS$SHARE` and its sources in `SYS$SOURCES`. RUN and LINK look for it as
for any shareable image (a logical name `FTNRTL`, `SYS$SHARE:FTNRTL.EXE`,
the host library directory) and take govax's built-in one last, so `LINK`
resolves its routines with no options file. Its routines are named
`FTN$...`, and its transfer vector keeps each at a fixed offset, so a
program linked against one FTNRTL runs with any later one.

It has these routines, which MACRO programs can call too:

| Routine | What it does |
| --- | --- |
| `FTN$VERSION([text])` | Returns FTNRTL's version in R0 (`^X00010000` for V1.0) and, given a string descriptor, writes `FTNRTL V1.0` there, blank-padded or cut short |
| `FTN$STOP([display])` | FORTRAN's `STOP`: writes the display (or `FORTRAN STOP` without one) to `SYS$OUTPUT` and ends the image with `SS$_NORMAL` |
| `FTN$PAUSE([display])` | FORTRAN's `PAUSE`: writes the display (or `FORTRAN PAUSE` without one) to `SYS$OUTPUT`, then calls `LIB$PAUSE`, and returns when the program is to go on |
| `FTN$ADJARRDIM()` | Signals `%FOR-F-ADJARRDIM`, severe: `/CHECK=BOUNDS` found an adjustable array's upper bound below its lower |
| `FTN$NOTCONFOR()` | Signals `%FOR-F-NOTCONFOR`, severe, "array shapes do not conform": `/CHECK=BOUNDS` found two arrays of different shapes in a Fortran 90 array assignment. VAX FORTRAN had no such condition; it is govax's, FOR number 300 |
| `FTN$ALLOCATE(desc, flags, l1, u1, ...)` | Fortran 90's ALLOCATE of one allocatable array or array pointer: `desc` is its class NCA descriptor (its element size and rank filled in, POINTER 0 for an allocatable array), `flags` a longword (bit 0: STAT= given; bit 1: a pointer's, which is never already allocated, and whose block has an 8-byte header before it, a mark and the size, for DEALLOCATE to check; bit 2: the block cleared), and each dimension's bounds follow by value. Fills in the strides, bounds, size, A0, and last POINTER, with memory from `LIB$GET_VM` (8 bytes at least). Returns 0 in R0; on a failure, with flag bit 0 the condition's FOR number, else it signals `%FOR-F-ALREADYALLOC` (FOR number 301), or `%FOR-F-INSVIRMEM` |
| `FTN$BADARRDESC()` | Signals `%FOR-F-BADARRDESC`, severe, "argument is not an array descriptor of the dummy argument's rank": `/CHECK=BOUNDS` found an assumed-shape dummy given something other than a class NCA or class A descriptor of its rank (a call without the routine's interface, or a MACRO caller's mistake). (FORTRAN error number 303) |
| `FTN$NOTASSOC()` | Signals `%FOR-F-NOTASSOC`, severe, "pointer is not associated": `/CHECK=POINTERS` found a pointer's target about to be used while the pointer is disassociated. (FORTRAN error number 311) The compiled code calls it in the middle of an expression, keeping nothing in R0 and R1 |
| `FTN$UNALLOCATED()` | Signals `%FOR-F-UNALLOCATED`, severe, "allocatable array is not allocated": the same for an allocatable array. govax's own, FOR number 312 (`NOTALLOC`, FORTRAN error number 302, is `DEALLOCATE`'s) |
| `FTN$GET_TEMP(desc)` | The storage of an array the compiler makes when the program runs, on the heap: a statement's temporary past 64 KB, or the value of a function whose value's shape is known only when it runs. `desc` is a class A descriptor with its size (ARSIZE) filled in; takes that many bytes (8 at least) from `LIB$GET_VM` into its POINTER, or signals `%FOR-F-INSVIRMEM`. `FTN$DEALLOCATE` gives it back |
| `FTN$DEALLOCATE(desc, flags)` | Fortran 90's DEALLOCATE of one allocatable array or array pointer: gives its memory to `LIB$FREE_VM` and clears POINTER. With flag bit 1, a pointer's, the descriptor must describe the whole of a block `FTN$ALLOCATE` or `FTN$ALLOC_SCALAR` made for a pointer, in order. Returns 0 in R0; for an array not allocated, with flag bit 0 the FOR number 302, else it signals `%FOR-F-NOTALLOC`; for a pointer's target that isn't such a block, 304, or `%FOR-F-BADDEALLOC` (govax's own) |
| `FTN$ALLOC_SCALAR(cell, flags, size)` | Fortran 90's ALLOCATE of a scalar pointer: `cell` is the longword that holds its target's address (a CHARACTER pointer's descriptor's POINTER), `flags` `FTN$ALLOCATE`'s (bit 1 always set), `size` the target's size in bytes, by value. Takes the memory as `FTN$ALLOCATE` does for a pointer, and stores its address in `cell`. Returns 0 in R0, or 41 or `%FOR-F-INSVIRMEM` |
| `FTN$DEALLOC_SCALAR(cell, flags, size)` | Fortran 90's DEALLOCATE of a scalar pointer: the target at the address in `cell` must be a block made for a pointer, of `size` bytes; gives it back and clears `cell`. Returns 0 in R0; otherwise as `FTN$DEALLOCATE` for a pointer (302, `%FOR-F-NOTALLOC`; 304, `%FOR-F-BADDEALLOC`) |
| `FTN$READ_SL(icb, unit)`, `FTN$WRITE_SL(icb, unit)` | Start a list-directed READ or ACCEPT, or WRITE, PRINT, or TYPE statement: `icb` is its control block (a word of size, 8; a word of flags, bit 0 ERR=, bit 1 END=, bit 2 IOSTAT=, bit 3 a run-time format, bit 4 a statement of a unit compiled `/F90` (Fortran 90's reading of formats, blanks, padding, and list-directed and namelist text), bit 5 nonadvancing (`ADVANCE='NO'`), bit 6 EOR=, bit 7 an ADVANCE= neither YES nor NO, which fails the statement with `BADADVANCE`; a longword, 0), `unit` the unit by value (-1 for PRINT and `WRITE (*,...)`, -2 for TYPE, -3 for ACCEPT, -4 for `READ f` and `READ (*,...)`) |
| `FTN$READ_SF(icb, unit, format)`, `FTN$WRITE_SF(icb, unit, format)` | Start a formatted READ, or WRITE, PRINT, or TYPE: `format` is a FORMAT statement's block (the address of a longword where FTNRTL keeps the parsed format, a word of the text's length, a word of flags, the text's address, and with flag bit 0 the routine for its variable format expressions, called with the expression's number and the caller's AP and FP) or, with the control block's bit 3, a run-time format's descriptor |
| `FTN$READ_IF(icb, desc, format)`, `FTN$WRITE_IF(icb, desc, format)`, `FTN$READ_IL(icb, desc)`, `FTN$WRITE_IL(icb, desc)` | Start a formatted or list-directed statement on an internal file: `desc` is a CHARACTER place's descriptor, class S one record, class A a record per element |
| `FTN$ENCODE(icb, buffer, format, count)`, `FTN$DECODE(icb, buffer, format, count)` | Start ENCODE or DECODE: one record of `count` characters (a longword, by value; negative is 0) at the address `buffer` |
| `FTN$READ_SN(icb, unit, group)`, `FTN$WRITE_SN(icb, unit, group)` | A whole namelist READ or WRITE (it has no items; `FTN$IO_END` ends it): `group` is the group's block, the address of its name (a counted string, in capitals), a longword of how many entities, and for each the addresses of its name and of its descriptor (class S, or class A for an array; for an object of a derived type a class Z header whose length is how many entities follow and whose pointer is 0 or its shape, then its components', class NCA under an array of a type) |
| `FTN$PRINT_LIST(icb)`, `FTN$WRITE_LIST(icb)` | Start `PRINT *` and `WRITE (*,*)` as the compiler once called them, kept for programs linked then |
| `FTN$ADVANCE(text)` | ADVANCE='s value when only the program knows it: 0 in R0 for YES, 1 for NO, 2 for anything else, its case and trailing blanks ignored. The compiler then makes one of three begin calls, the last with bit 7 of its control block |
| `FTN$IO_ITEM(desc)` | Reads or writes one value, described by a descriptor: a scalar (class S), a whole array (class A), or a section or strided array (class NCA, its elements in array element order) of `BYTE` (`DSC$K_DTYPE_BU`), `LOGICAL*2` and `*4` (`WU`, `LU`), `INTEGER*2` and `*4` (`W`, `L`), `REAL*4` (`F`), `REAL*8` (`D` or `G`), `REAL*16` (`H`), `COMPLEX*8` (`FC`), `COMPLEX*16` (`DC` or `GC`), `COMPLEX*32` (`HC`), or text (`T`) |
| `FTN$IO_END([size])` | Ends the statement, writing its last record (a nonadvancing statement's is left open in the unit), and returns its status in R0: 0, -1 at an end of file, -2 at an end of record, or the error's FOR number; signals the error if the control block names none of ERR=, END=, EOR=, and IOSTAT=. A nonadvancing READ with SIZE= passes the address of a longword, where the count of characters taken from the record is stored |
| `FTN$READ_SU(icb, unit)`, `FTN$WRITE_SU(icb, unit)` | Start an unformatted sequential READ or WRITE |
| `FTN$READ_DF(icb, unit, format, rec)`, `FTN$WRITE_DF`, `FTN$READ_DU(icb, unit, rec)`, `FTN$WRITE_DU` | Start a direct access READ or WRITE of record `rec` (by value), formatted or unformatted |
| `FTN$RAB(unit)` | The address of a connected unit's RAB in R0, or 0: `unit` by reference |
| `FTN$REWRITE_SF(icb, unit, format)`, `FTN$REWRITE_SU(icb, unit)` | Start a REWRITE of the unit's current record, formatted or unformatted |
| `FTN$READ_KF(icb, unit, format, key, keyid, match)`, `FTN$READ_KU(icb, unit, key, keyid, match)` | Start a keyed READ (`key` a descriptor, `keyid` by value, -1 with no KEYID=, when the unit goes on with its last; `match` by value: 0 KEY= or KEYEQ=, 1 KEYGE=, 2 KEYGT=, 3 KEYNXT=, 4 KEYNXTNE=, 5 KEYLE=, 6 KEYLT=): until indexed files, OPEDEFREQ or NOTIMP |
| `FTN$OPEN(icb, unit, keyword, value, ...)`, `FTN$CLOSE(...)` | OPEN and CLOSE: after the unit (by value), each keyword a longword of its code (bits 0 to 7, VMS's library's codes) and how its value comes (bits 8 to 15: 4 the value itself, 7 a descriptor's address, 3 or 5 a word's or longword's address), then the value (KEY=, code 23, the address of a block: a word, a word counting the longwords after it, then for each key three longwords, its type, 14 CHARACTER or 8 INTEGER with 512 added for DESCENDING, its first byte, and its last byte); returns the status as `FTN$IO_END` does |
| `FTN$INQUIRE(icb, keyword, value, ...)` | INQUIRE: the unit (code 1) or file (code 14) a keyword too, and each answer a keyword followed by where to store it; never fails |
| `FTN$REWIND(icb, unit)`, `FTN$BACKSPACE`, `FTN$ENDFILE`, `FTN$UNLOCK`, `FTN$DELETE` | REWIND, BACKSPACE, ENDFILE, UNLOCK, and DELETE of the current record |
| `FTN$DELETE_D(icb, unit, rec)`, `FTN$FIND(icb, unit, rec)` | DELETE of record `rec`, and FIND |
| `FTN$DEF_FILE(icb, unit, m, n, v)`, `FTN$DEF_FILE_W(...)` | DEFINE FILE `u(m,n,U,v)`, `v` a longword's or a word's address |
| `FTN$ERRSNS([fnum], [rmssts], [rmsstv], [iunit], [condval])`, `FTN$ERRSNS_W(...)` | The system subroutine ERRSNS: the last I/O error's FOR number, RMS status and status value, unit, and condition value, stored as longwords (or words, for `_W`) where the arguments point, a missing or zero argument passed over; then cleared |
| `FTN$DATE(buf)`, `FTN$DATE_T_DS(string)` | The system subroutine DATE, `dd-mmm-yy`: 9 bytes at an address, or into a descriptor's string, filled with blanks or cut short |
| `FTN$TIME(buf)`, `FTN$TIME_T_DS(string)` | TIME, `hh:mm:ss`: 8 bytes, or as `FTN$DATE_T_DS` does |
| `FTN$IDATE(i, j, k)`, `FTN$JDATE(i, j, k)` | IDATE: the month, the day, and the year's last two digits, as words or as longwords |
| `FTN$SECNDS(x)` | SECNDS, a REAL\*4 in R0: the seconds since midnight less `x`, plus a day once if that is negative |
| `FTN$EXIT([status])`, `FTN$EXIT_W([status])` | EXIT: `$EXIT` with a longword's or a word's status, SS$_NORMAL without one |
| `FTN$IMVBITS(m, i, len, n, j)`, `FTN$JMVBITS(...)`, `FTN$BMVBITS(...)` | MVBITS: EXTZV and INSV, every argument a word's address, a longword's, or (for an `INTEGER(1)` TO) a byte's |
| `FTN$DATE_AND_TIME(date, time, zone, values)`, `FTN$DATE_AND_TIME_W(...)` | Fortran 90's DATE_AND_TIME: `CCYYMMDD`, `hhmmss.sss`, and `+hhmm` into the strings the descriptors describe, and eight longwords (or words) at `values`; the zone from SYS$TIMEZONE_DIFFERENTIAL (blanks and -HUGE without it); an argument 0, or past the count, is absent |
| `FTN$SYSTEM_CLOCK(count, rate, max)`, `FTN$SYSTEM_CLOCK_W(...)` | SYSTEM_CLOCK: the system time's hundredths modulo HUGE+1, 100, and HUGE, as longwords or words |
| `FTN$RANDOM_F(x)`, `_D`, `_G`, `_H` | RANDOM_NUMBER of one element of that format: MTH$RANDOM's draws on FTNRTL's seed (one for F, three for D and G, five for H) |
| `FTN$RANDOM_SEED(size, put, get)`, `FTN$RANDOM_SEED_W(...)` | RANDOM_SEED: the seed's size (1, or 2 words), set from `put`, given to `get`; with none of them the first seed, 1234567 |
| `FTN$CPU_TIME_F(t)`, `_D`, `_G`, `_H` | Fortran 95's CPU_TIME of that format: the process's CPU time, `$GETJPIW`'s JPI$_CPUTIM in 10 ms ticks, divided by 100; -1 if `$GETJPIW` fails |
| `FTN$JISHFTC(i, shift, size)` | The intrinsic function ISHFTC of INTEGER\*4s (by reference): the low `size` bits of `i` shifted `shift` places to the left (`-shift` to the right), circularly, the other bits as they were, in R0 |
| `FTN$IISHFTC(i, shift, size)` | The same of INTEGER\*2s, its word sign-extended to an INTEGER\*4 in R0, as Table D-3 gives IISHFTC's result |
| `FTN$LEN(s)`, `FTN$INDEX(s, t)`, `FTN$ICHAR(s)` | LEN, INDEX, and ICHAR of strings by descriptor, an INTEGER\*4 in R0 |
| `FTN$ADJUSTL(r, s)`, `FTN$ADJUSTR(r, s)` | Fortran 90's ADJUSTL and ADJUSTR: `s` with its leading blanks moved to its end, or its trailing blanks to its start, into the string `r` describes, both by descriptor |
| `FTN$REPEAT(r, s, n)` | REPEAT: `n` (an INTEGER\*4 by reference) copies of `s` into `r`, an empty dynamic string (class D) given its storage here, or a string of the value's length; BADREPEAT (FOR number 305) for an `n` below 0 or a value past 65,535 characters |
| `FTN$SCAN(s, set, back)`, `FTN$VERIFY(s, set, back)` | SCAN and VERIFY: the position in `s` of the first (with `back` true, the last) character in `set`, or not in it, or 0, in R0; `back` a LOGICAL by reference |
| `FTN$INDEX_BACK(s, t, back)` | INDEX with BACK: where `t` last starts in `s` (with `back` false, first), or 0 |
| `FTN$CHABS(r, z)` | ABS of a `COMPLEX(16)` `z` (by reference): its modulus, a REAL\*16 at `r` |
| `FTN$CHSQRT(r, z)`, `FTN$CHEXP`, `FTN$CHLOG`, `FTN$CHSIN`, `FTN$CHCOS` | SQRT (the root whose real part isn't negative), EXP, LOG (the principal value), SIN, and COS of a `COMPLEX(16)` `z`, the value at `r`, which may be `z` |
| `FTN$CHPOWJ(r, z, n)`, `FTN$CHPOW(r, z, y)` | `z ** n` for an INTEGER\*4 `n`, by squaring (MTH$_UNDEXP for (0, 0) to a power of 0 or less), and `z ** y` for a `COMPLEX(16)` `y`, `EXP(y * LOG(z))`, at `r` |
| `FTN$SCALE_F(x, i)`, `_D`, `_G`; `FTN$SCALE_H(r, x, i)` | SCALE of a REAL `x` of that format and an INTEGER\*4 `i`: `x` times 2 to the `i`, in R0 (and R1), an H value at `r`; 0 below the format's range, and past it a floating overflow (SS$_FLTOVF_F) made by doubling the largest exponent |
| `FTN$SET_EXPONENT_F(x, i)`, and its kinds | SET_EXPONENT: `x`'s fraction times 2 to the `i`, its range as SCALE's |
| `FTN$SPACING_F(x)`, `FTN$RRSPACING_F(x)`, and their kinds | SPACING, a unit in the last place of `x` (TINY for 0, or below the range), and RRSPACING, `x`'s fraction's bits as a whole number (0 for 0) |
| `FTN$NEAREST_F(x, s)`, and its kinds | NEAREST: the value next to `x` toward `s`'s sign (`s` a REAL of any kind, its sign bit read): ±TINY from 0, 0 toward 0 from ±TINY, an overflow past HUGE |
| `FTN$CHAR(result, i)` | CHAR: the character whose code is `i`'s low byte, into the string `result`'s descriptor describes |
| `FTN$LLT(s, t)`, `FTN$LLE`, `FTN$LGT`, `FTN$LGE` | The lexical comparisons, the shorter string padded with blanks: -1 (.TRUE.) or 0 in R0 |
| `FTN$BITEST(i, pos)`, `FTN$BJTEST(i, pos)` | BTEST of an INTEGER\*2 or \*4: -1 or 0 in R0 |
| `FTN$IIBITS(i, pos, len)`, `FTN$JIBITS` | IBITS, an INTEGER\*4 in R0 (IIBITS's word sign-extended) |
| `FTN$IIBSET(i, pos)`, `FTN$JIBSET`, `FTN$IIBCLR`, `FTN$JIBCLR` | IBSET and IBCLR in R0 (IIBCLR's word sign-extended to an INTEGER\*4) |
| `FTN$IZEXT(i)`, `FTN$JZEXT(i)` | ZEXT of the word at `i`, in R0 |
| `FTN$SNGLQ(q)`, `FTN$DBLEQ(q)`, `FTN$GBLEQ(q)` | A REAL\*16 rounded to a REAL\*4 in R0, or a REAL\*8 in D_floating or G_floating in R0 and R1 |
| `FTN$QEXT(result, x)`, `FTN$QEXTD`, `FTN$QEXTG`, `FTN$QFLOAT` | A REAL\*4, a REAL\*8 in D_floating or G_floating, or an INTEGER\*4 made a REAL\*16 at `result` |
| `FTN$NWORKERS()` | 1 in R0 |

The routines from `FTN$LEN` on are those of intrinsic functions MTHRTL hasn't,
for a program that passes the function's name as an argument; a reference to
the function is written in line.

A list-directed statement writes `SYS$OUTPUT`, with FORTRAN carriage
control: each record begins with a blank (a new line at the terminal),
and holds at most 80 bytes after it. A number's field begins with a blank of its
own, which at a record's start is that carriage control; a text has none, so
one that starts a record gets a blank first. These layouts are those of VMS's
FORTRAN run-time library, checked against it. Each value is in its type's format (the
*Language Reference Manual*'s Table 7-1): a LOGICAL\*2 or \*4 as ` T` or
` F` (L2), a LOGICAL\*1 or BYTE as an integer in 5 columns (I5), an
INTEGER\*2 in 7 columns (I7), an INTEGER\*4 in 12 (I12), a REAL as
`1PG15.7E2`, a REAL\*8 as `1PG24.16E2` (`1PG24.15E3` in G_floating), a
REAL\*16 as `1PG43.33E4`, a COMPLEX as its two parts in `1PG14.7E2`
(`1PG23.16E2` for COMPLEX\*16, `1PG23.15E3` in G_floating, `1PG42.33E4` for
Fortran 90's `COMPLEX(16)`) between `(`, `,`, and `)`, and text as itself. `1PG15.7E2` shows 7 significant digits: a magnitude from 0.1
up to 10\*\*7 in fixed-point form, followed by 4 blanks; any other, zero
included, with an exponent. The wider formats are the same with their own
digits, and an exponent of 2, 3, or 4 digits:

```text
      PRINT *, 42, .TRUE., 'IT''S', 3.4, 0.25, 1234567.0, 1.0E-5, 0.0
         42 TIT'S   3.400000      0.2500000       1234567.      9.9999997E-06
 0.0000000E+00
```

(1.0E-5 shows as `9.9999997E-06` because the F_floating value nearest
it is just below it.) The same at REAL\*8:

```text
      PRINT *, 1D0/3D0, 1D16, 0D0
 0.3333333333333333      1.0000000000000000E+16  0.0000000000000000E+00
```
 A value that doesn't fit in what's left of the
record starts the next one: the first record above, at 78 bytes, had no
room for the last REAL. Only a text longer
than a record is split, filling as many records as it needs. With
`SYS$OUTPUT` a print file, such as a command procedure's `/OUTPUT=`
log, each record's carriage control becomes the record's print control
(a line, a blank line first, a new page, overprinting, a prompt), as a
terminal shows it, rather than a character of the record.

A COMPLEX value has no blanks inside it (the manual's 7.3.1.2), so each part's
field is written without its blanks, with one blank before the value, as
every other number's field begins with one:

```text
      PRINT *, (1.0, -1.5), (0.0, 0.08)
(1.000000,-1.500000) (0.0000000E+00,7.9999998E-02)
```

A list-directed READ or ACCEPT takes values separated by blanks, tabs, record
ends, and at most one comma between two. A comma with no value before it is a
null value, which leaves its item as it was; a slash ends the statement, leaving
the rest; `3*5` is three values and `3*` three nulls. A number goes to any
numeric item, truncated for an integer (14.6 is 14); `T`, `F`, `.T`, or `.F`, in
either case with anything after them, goes to a logical, as does a number;
`(re,im)` goes to a COMPLEX, as does a number alone, the real part; `'text'`
goes to a CHARACTER item, cut off or padded with blanks, and may run across
records. What can't start a value (`ABC`) is `%FOR-F-LISIO_SYN`; a value of the
wrong kind for its item, or a number too large for it, is `%FOR-F-INPCONERR`.
Either way the item keeps its value.

```text
$ TYPE STOPPER.MAR
	.TITLE	STOPPER
	.PSECT	DATA,NOWRT,NOEXE,LONG
TEXT:	.ASCID	/ALL DONE/
	.PSECT	CODE,NOWRT,EXE,LONG
	.ENTRY	START,^M<>
	PUSHAQ	TEXT
	CALLS	#1,G^FTN$STOP	; STOP 'ALL DONE'
	.END	START
$ MACRO STOPPER
$ LINK STOPPER
$ RUN STOPPER
ALL DONE
$ SHOW SYMBOL $STATUS
  $STATUS == "%X00000001"
```

To change FTNRTL, edit its sources in `SYS$SOURCES` and run
`@SYS$SOURCES:BUILDFTN`, which builds it and installs it in `SYS$SHARE`
as a new version ([Rebuilding FTNRTL and the macro
library](#rebuilding-ftnrtl-and-the-macro-library)). Or build one of your
own elsewhere and point the logical name at it. With the 21 `.MAR` files
and `ftnrtl.opt` on your volume:

```text
$ MACRO FTN_VECTOR,FTN_CONTROL,FTN_UNITS,FTN_STATEMENT,FTN_FORMAT,FTN_EDIT
$ MACRO FTN_FLOAT,FTN_LISTOUT,FTN_LISTIN,FTN_NAMELIST,FTN_INTERNAL,FTN_OPEN
$ MACRO FTN_INQUIRE,FTN_POSITION,FTN_UNFORMATTED,FTN_DIRECT,FTN_RECORD
$ MACRO FTN_KEYED,FTN_INTRINSICS,FTN_SYSTEM,FTN_ALLOC
$ LINK/SHAREABLE=FTNRTL/NOSYSLIB FTNRTL/OPTIONS
$ DEFINE FTNRTL DUA1:[WORK]FTNRTL.EXE
```

### 14.7 Differences from VAX FORTRAN

**What isn't there.** These parts of VAX FORTRAN V5.0, or of its compiler, govax leaves out:

| What | What happens |
| --- | --- |
| `DICTIONARY` | `%FORT-E-NOTIMPL`: there is no Common Data Dictionary |
| Files on the host, for a running program | A program's RMS reaches only mounted volumes; the compiler itself reads and writes either |
| Object modules from the compiler | `/OBJECT` runs MACRO on the MACRO file, and that file is always written |
| The debugger's FORTRAN language | It reads compiled names from the MACRO file, and its language stays MACRO (section 14.10) |
| Parallel directives | `CPAR$` lines are comments, and `NWORKERS` is 1 |
| Threads, HP Fortran's `/REENTRANCY` and `NON_RECURSIVE` | A RECURSIVE routine is safe under ASTs and handlers; there are no threads to be safe under, and `OPTIONS /NORECURSIVE` exempts a unit from `/RECURSIVE` |
| Output identical to VAX FORTRAN's | Object code, messages, and listings are govax's own, by design |
| HP Fortran's `/CONVERT` qualifier and `OPTIONS /CONVERT` | VAX FORTRAN had neither; OPEN's `CONVERT=` and the logical name `FOR$CONVERTnnn` give a unit its conversion (section 14.2), the name without recompiling |
| A few corners of Fortran 90 | `%FORT-E-NOTIMPL` where each stands; [section 14.13](#1413-fortran-90)'s "What Fortran 90 isn't here" lists them |

What a program can see of the optimizer is in [section 14.9](#149-what-optimize-does).

**Choices.** Where the manuals at hand don't settle a rule, govax makes a choice.
No VAX FORTRAN compiler was available to check these, though many rest on VMS's
FORTRAN run-time library, which could be run:

- `/CONTINUATIONS` allows 0 to 99, and 19 without it (39 in free form, [section 14.13](#1413-fortran-90)).
- `/NOCHECK` is the default. The manuals at hand don't state VAX FORTRAN's, which
  may have had `OVERFLOW` on: a program that counts on that says `/CHECK=OVERFLOW`.
  What a check does when it fails, a dummy's `(1)` being open-ended, and
  `/CHECK=UNDERFLOW` being a severe condition are govax's choices. So are `POINTERS`, its one
  keyword for pointers and allocatable arrays, and its conditions, FOR numbers 311 (`NOTASSOC`) and
  312 (`UNALLOCATED`), with their texts.
- `/WARNINGS`: of the keywords, only `DECLARATIONS` is in the manuals at hand (`ARGUMENT_CHECKING` is
  the HP Fortran compiler's). `UNUSED` and `ALIGNMENT`, the default, what `/WARNINGS` alone means, what
  each message says, and `HOSTHIDDEN` and `UNREAD`, with the names each leaves out, are govax's.
  `/WARNINGS=NONE` gives only what each unit starts with, so a source's own
  `CDEC$ OPTIONS /WARN=ALIGNMENT` still gets its messages.
- `/STANDARD`: the manuals at hand give `SYNTAX` and `SOURCE_FORM` and no more. What's flagged comes from the
  language manual's blue print, FORTRAN-77's own rules, and for `F90` the Fortran 90 standard (its numbered syntax
  rules, section 3's source form, chapter 13's intrinsic procedures, and B.2's obsolescent features), with Fortran
  95's additions and its obsolescent and deleted lists, as the HP Fortran manual gives them; `F77`, `F90`,
  `OBSOLESCENT`, the standard each unit gets by default, and the messages are govax's. No keyword covers what a
  program means but the few things `OBSOLESCENT` and a constant expression's intrinsic functions need it for, nor
  does any OPTIONS statement take it.
- The debugger: its language stays MACRO, unlike VAX FORTRAN's, which wrote debugger records of its own language, and
  what it knows of a variable it reads from the MACRO file, so it needs that file as it does for source lines.
  `$LINEn`, the layouts, the messages about subscripts and pointers (`NOTALLOC`, `NOTASSOC`), and a break at a
  routine stopping after its entry code are govax's.
- A traceback's line numbers come from a table govax's MACRO writes when the MACRO file says it was compiled
  (a `; TBT$ FORTRAN` comment after `.IDENT`); VMS's MACRO, assembling the same file, writes none, so its
  traceback shows no lines ([section 14.3](#143-the-fortran-command)).
- `/NOF77`: the four rules are the manual's. A dummy's name in EXTERNAL staying the dummy is govax's choice.
- `/DEBUG`: the keywords are as remembered of VAX FORTRAN's and as MACRO's own, the manuals at hand giving none. VAX
  FORTRAN's `/OBJECT` was on by default; govax's is off, leaving the MACRO step visible.
- In a tab-format line, the tab stands for the columns before column 7,
  so the statement still ends at column 72 (or 132).
- A line whose first nonblank character is `!` is a comment line, and
  doesn't end a statement whose continuation lines follow.
- Lines aren't padded with blanks to column 72: a character constant
  continued from a short line goes straight on to the next.
- `CPAR$` lines (parallel directives) are comments.
- INCLUDE files are found relative to the including file, ten deep at
  most, and modules in the order [section 14.4](#144-source-lines) gives. The
  language manual gives INCLUDE's forms and its `/NOLIST` default; the rest is
  in a User Manual not at hand, as is which file `A+B`'s output is named for.
- `FTN$STOP` and `FTN$PAUSE` write to `SYS$OUTPUT`.
- The file statements' rules that VMS's run-time library applies when the
  program runs (a keyword's text, OPEN's combinations, RECL's need) are checked
  at compile time too where the values are constants (`%FORT-E-KEYCHOICE`,
  `OPENCONFLICT`, `NEEDRECL`, `RECORDUNIT`, `RECORDFORM`, `KEYEDREC`,
  `USEROPENNAME`); INQUIRE by both a unit and a file is an error, where VMS's
  library answers for the file.
- `CONVERT=` follows VMS 7.1's FORTRAN run-time library, which a probe ran (each
  conversion's pairs, what a failure does, `FOR$CONVERTnnn`'s rules, a keyed READ's key
  value going to RMS unconverted, so its bytes are the program's and not the file's).
  govax's own choices: a RECORD's or a derived type's object is its bytes, unconverted,
  as VMS's library writes a RECORD (gfortran converts each component); FLOCONFAI's user
  PC is always the failing item's call, where VMS's library sometimes gave 0; and
  `FOR$CONVERTnnn` is read, and a bad value refused, for a formatted unit too, which
  VMS's runs showed only with a good value.
- REWIND, BACKSPACE, and ENDFILE leave a unit with no current record for
  REWRITE or DELETE, as the language manual says any statement does; VMS's
  runs showed it only after a WRITE and a DELETE by number.
- The statements without a unit, and a unit `*`, use VMS's default units
  -1 to -4 (-1 for PRINT and `WRITE (*,...)`, -2 for TYPE, -3 for ACCEPT,
  -4 for `READ f` and `READ (*,...)`); which statement uses which isn't
  known from VMS.
- An I/O error is signaled when its statement ends, after the statement's
  items (and any function they call) have run; VMS's run-time library may
  signal it sooner.
- A FORMAT's groups may nest 8 deep inside its own parentheses (VMS takes
  8 and refuses 16), and a comma is optional around an H constant, as it
  is around a character constant.
- At `PAUSE`, DCL's `DEBUG` is govax's console `DEBUG` (as at any
  `LIB$PAUSE`), not the VMS debugger attached to the program.
- Where one file holds both a routine and a reference to it, the
  compiler checks them against each other: a FUNCTION's type, a
  SUBROUTINE called and not referenced as a function, the number of
  arguments, and that alternate return specifiers are in the places of the
  routine's `*`s. VAX FORTRAN compiled each unit alone and couldn't.
- An alternate return specifier has no longword in the argument list
  (`CALL CHECK(A, B, *10, *20, C)` is `CALLS #3`), and the number RETURN i
  chooses comes back in R0, 0 from a plain RETURN; a MACRO routine a FORTRAN
  program calls with specifiers does the same. The language manual doesn't
  say how VAX FORTRAN laid these out.
- A statement function's actual argument is assigned to a temporary of its
  dummy argument's type and length, as an assignment would, unless it is a
  constant or a variable of that very type and length, which is used where it
  is; so a CHARACTER one is cut or padded to the dummy's length, and the value
  to the function's. The language manual doesn't say. A dummy argument named
  for a `CHARACTER*(*)` name is an error (`%FORT-E-STMTFUNCLEN`), FORTRAN-77's
  rule.
- Changing a DO loop's control variable inside the loop is an error
  (the manual forbids it; govax checks the loop's own statements).
- `.TRUE.` is the longword -1 and `.FALSE.` 0 (only bit 0 counts); on
  LOGICAL values `.AND.`, `.OR.`, and `.NOT.` work bit by bit, as they
  do on INTEGERs.
- A name only declared, never used, is a variable, and gets storage.
- A program unit's name names nothing else in its file: with a main
  program called TEXT, TEXT can't be a variable or dummy argument of
  another unit in the file (`%FORT-E-BADUSE`), which FORTRAN-77 seems to
  allow in a unit that doesn't refer to the program.
- A COMPLEX\*8 product is computed in line, as
  `(ac - bd, ad + bc)` with each product and sum rounded to F_floating, since
  MTHRTL has no routine for it; a COMPLEX\*16 product calls `OTS$MULCD_R3`
  (or `OTS$MULCG_R3`), and every COMPLEX quotient `OTS$DIVC`, `OTS$DIVCD_R3`,
  or `OTS$DIVCG_R3`, whose parts are each computed exactly and rounded once.
  A constant expression's product or quotient is computed the same way, so it
  has the value the program would compute; a COMPLEX\*8 product can differ
  from the exactly rounded one in a part's last bit.
- A power is computed by MTHRTL's `OTS$` routines (`OTS$POWJJ`, `OTS$POWRJ`,
  `OTS$POWDD`, `OTS$POWCJ`, and the rest), but for an INTEGER or REAL base
  with a constant exponent from 1 to 8, which is multiplied out in line:
  `X**2` is `X*X`. Either way, and in a constant expression too, a power to an
  INTEGER exponent is repeated squaring, rounded at each product, and for a
  negative exponent the product of the squares' reciprocals,
  so `X**7` is `(X * X**2) * X**4`, each product rounded, and
  `2.0 ** (-127)` is in range though `2.0 ** 127` isn't. A positive power has
  VMS's exact bits. A negative one can differ from VMS's routine in its last bit
  (70 of 192 values tried), whose method couldn't be found. A COMPLEX power is
  always called, its products' parts rounded once. An INTEGER\*2 to an
  INTEGER\*2 power (or to a small constant) is an INTEGER\*2, so with `I2` at
  10, `I2**5` wraps to -31072; in line, an INTEGER power that overflows wraps,
  where the routine signals `SS$_INTOVF`. A REAL\*4 and a REAL\*8 are
  computed by `OTS$POWRD` or `OTS$POWDR` in D_floating, and both in G_floating
  under `/G_FLOATING`, which has no such routine. Zero to a power of zero or
  less is an error in a constant expression, and `MTH$_UNDEXP` when the
  program runs. MIN, MAX, MOD, DIM, IAND, IOR, and IEOR need arguments of
  one kind.
- An intrinsic function's arguments must be of one kind (but CMPLX's two),
  and a generic name selects by the highest of their types, as in a mixed
  operation: `MAX(I2, 5)` is IMAX0, an INTEGER\*2, since the constant fits a
  word, and `MAX(I2, J)` with J an INTEGER\*4 is JMAX0. A specific name for
  INTEGER\*2 arguments takes an INTEGER constant that fits one (`IIABS(5)`), but
  no other argument of another type. LOGICAL arguments are taken only where
  Table D-3 lists them (ZEXT, CHAR).
- IIBITS, IIBCLR, and IISHFTC return an INTEGER\*4, as Table D-3 prints them,
  computing in a word and sign-extending it: with `I2` at -1, `IBCLR(I2, 0)` is
  the INTEGER\*4 -2. IIBSET returns an INTEGER\*2, and BITEST a LOGICAL\*2.
- The intrinsic functions that choose a value (ABS, MAX, MIN, DIM, SIGN) are
  computed before the statement that uses them, as a function's call is, so in
  `IF (I .NE. 0 .AND. MAX(10/I, 1) .GT. 2)` the quotient is computed even when
  `I` is 0. MOD of INTEGERs is `X - (X/Y)*Y`, which a zero Y ends with the
  divide-by-zero trap. ISHFT by a constant count is written in line, a count
  of the integer's width or more giving 0.
- A generic intrinsic function's name passed as an argument is its specific
  name for the default integer, or else for a REAL\*4 (`IABS` is JIABS, `INT`
  JINT), by `/[NO]I4`. JZEXT and IZEXT passed read a word whatever they are
  given, so a passed JZEXT given an INTEGER\*4 loses its high word; CHAR passed
  reads a byte. SIZEOF can't be passed (`%FORT-E-NOTPASSABLE`).
- Variables are placed in `$LOCAL` at their natural alignment, at most
  a longword's: a `LOGICAL*1` or a CHARACTER variable anywhere, an
  `INTEGER*2` on a word, the rest on a longword.
- An integer constant from -32768 to 32767 beside an INTEGER\*2 or a
  shorter logical is a word, as the language manual's 2.2.1.1 says, so with
  `I2` at 100, `J = I2*1000` wraps to -31072. Two constants are computed in
  the default integer, so `30000+30000` is 60000. Two LOGICAL\*1s or BYTEs in
  arithmetic are an INTEGER\*2; a LOGICAL beside an INTEGER takes that
  INTEGER's length.
- A constant assigned to a short variable may have the variable's unsigned
  range too (`B = 255` in a BYTE is -1); past that it is an error.
- A letter given a type by two IMPLICIT rules is an error.
- A common block's names have no gaps between them, whatever their types.
  In `$LOCAL`, an EQUIVALENCE group goes on the boundary of its strictest
  member, the others where the lists put them.
- The standard's rules the manual doesn't state are errors: a dummy argument
  or function result in COMMON or EQUIVALENCE, a name in two blocks, two blocks
  associated, DATA for a dummy argument, a function result, or blank common.
- DATA may initialize a named common block in any unit, not only BLOCK DATA,
  though a BLOCK DATA unit may initialize only names in common blocks.
- Blank common's program section is `$BLANK`, and an unnamed BLOCK DATA's name
  is `file$DATA`, so a file holds at most one.
- An EXTERNAL name is a reference in the object module whether or not code
  uses it, so LINK reports one that nothing defines. A name the same file
  defines is left out, since MACRO refuses a `.EXTRN` of its own routine.
- A character or Hollerith constant may initialize a LOGICAL item as it may a
  number, and INTEGER and LOGICAL constants initialize each other's items, as
  assignment converts them. A REAL literal for a `REAL*8` item is rounded from
  its exact value: `DATA D /0.1/` is 0.1 in D_floating.
- A REAL literal in a REAL\*8 expression or assigned to a REAL\*8 keeps its
  exact value, as the manual's 2.3.1.2 says of a literal in a higher-precision
  expression: `D = 0.1` is 0.1D0, not the REAL\*4 value widened.
- `FUNCTION F*8(X)`, a length with no type keyword, gives the length to
  the type F has from its first letter (here `REAL*8`).
- Without `/CHECK=OVERFLOW`, integer overflow isn't detected (the result
  wraps); an integer division by zero always ends the program with the VAX's
  divide-by-zero trap.
- A constant passed as an argument is read-only: a routine that assigns
  to its dummy argument gets an access violation.
- Without `/CHECK=BOUNDS`, a substring's bounds that aren't constants aren't
  checked when the program runs: a substring past its
  variable's end reaches the bytes after it, and one whose last position is
  before its first moves or compares the characters an unsigned word of its
  length says, so `S(5:4)` is empty but `S(5:3)` is 65535 characters long.
  Nor is a substring of a passed-length dummy argument checked against its
  length when compiling, but for a constant bound less than 1 or a first
  position after the last.
- A character constant passed as an argument is passed by descriptor. VAX
  FORTRAN's compiler and linker together pass one given to a numeric dummy
  argument as a Hollerith constant, wherever the routine is. govax's LINK can't,
  so that happens only when the file holds the routine; otherwise a routine with
  a numeric dummy argument is given the descriptor (`%REF('ABCD')` says which is
  meant). The file's routine is also checked: a Hollerith constant can't go to
  its CHARACTER dummy argument (`%FORT-E-HOLLCHAR`).
- A procedure's `%DESCR`, and a CHARACTER function passed by default, is a class
  S descriptor of data type `DSC$K_DTYPE_ZEM`, its length the function's, or 0 for
  any other procedure; the manuals don't give these. An EXTERNAL name that a
  type statement or IMPLICIT makes CHARACTER is taken for a CHARACTER function,
  even if it is a subroutine, by caller and dummy alike.
- `%DESCR` of an assumed-size array describes its first element, as passing a
  CHARACTER one does.
- A CHARACTER array passed whole is described by a class A descriptor, and an
  assumed-size one by its first element's class S descriptor (a routine reads
  only the length and the address of either). A concatenation longer than
  65535 characters isn't reported.
- List-directed output's records hold 80 bytes after their carriage
  control; values follow one another with no blanks between them but
  their fields' own; a text that doesn't fit begins a new record; zero
  is written with an exponent (`0.0000000E+00`). `PRINT *` and `WRITE
  (*,*)` both write `SYS$OUTPUT`. All of this is VMS's library's.
- List-directed input takes what the language manual refuses, as VMS's
  library does: a number alone for a COMPLEX item, and a number for a
  LOGICAL item (`1` stores 1). `0*7` stores the 7, then is
  `%FOR-F-LISIO_SYN`.
- A formatted record written to a unit holds 133 bytes with its carriage
  control, and one read holds 199 (`%FOR-F-OUTSTAOVE`, `%FOR-F-INPRECTOO`), the
  limits VMS's library showed writing a file and reading a procedure's data.
  At a terminal a READ takes as much of a line as the unit's record holds, 133
  characters by default, as VMS's library did: a longer line is
  `%FOR-F-ERRDURREA` with `-RMS-W-TNS`, and what is left of it is the next
  READ's line.
- Without OPEN, a blank in a numeric input field is a zero (BLANK='ZERO', the
  language manual's default with no OPEN), so `1 2` under I3 is 102; BN and BZ
  in the FORMAT change it.
- Units 5 and 6 at a terminal may each be read and written; elsewhere a READ
  of unit 6 is `%FOR-F-ERRDURREA`, as VMS's library gave, and a WRITE of unit 5
  is what RMS allows SYS$INPUT. Reading unit 6 at a terminal wasn't checked on
  VMS.
- A `+` record after a line that ended starts a new line at govax's terminal,
  where VMS's would overprint the line before (section 14.2).
- Namelist input to an array follows the language manual; VMS's library
  couldn't be made to read one from MACRO, so it is unconfirmed.
- ERRSNS reports every I/O error since its last call, those taken by ERR=,
  END=, or IOSTAT= too; whether VMS's library saves those wasn't checked.
- Structures: "the same structure" for an aggregate assignment is the same
  declaration, even if another is declared alike. A map's field names share their
  structure's level, so they must differ from the other maps' and the structure's.
  A union may have one map, and a map no fields; a structure must declare something.
  A field named like an operator (`EQ`, `TRUE`) gets a warning.
- Records: a record in `$LOCAL` is on the boundary its length gives it, at most a
  longword (under `NATURAL`, its structure's). A record may go only to a dummy
  record of its form, not even to a byte array, and a dummy record takes only such a
  record; an argument by `%VAL` or `%DESCR`, as `%VAL(%LOC(R))`, isn't compared. Forms
  are compared across one file's units only. `(R)` in parentheses is an error, not
  a copy. A record longer than 65,535 bytes can't be an I/O item (`RECORDIOSIZE`),
  and one overlapping itself through a union moves in no defined order. Identical
  initial values may be repeated by other units of a file (`DATATWICE` otherwise).
- Typeless constants: bits that are a reserved operand are an error (`BADTYPELESS`)
  in an expression, where only a move keeps them. An octal or hexadecimal constant
  can't be a CHARACTER value (`NOCHARVALUE`). A PARAMETER's constant with nonzero
  digits past its type is an error, where DATA's is cut as section 4.3 says.
- AUTOMATIC: a name's EQUIVALENCE group is all in the frame, and can't have a member
  in a block, SAVE, STATIC, or with an initial value. A SAVE with no list leaves
  AUTOMATIC names in the frame. Both AUTOMATIC and STATIC are allowed in a main
  program. A variable given to `ASSOCIATEVARIABLE=` is the program's to keep alive;
  one in the frame gets the warning `ASSOCFRAME` (ours).
  A frame too large for the stack with paging off ends the image with `SS$_ACCVIO`
  and no message; with paging on the stack grows.
- Recursion ([section 14.12](#1412-recursive-and-reentrant-routines)), none of it in VAX
  FORTRAN V5.0 and all of it from the HP Fortran manual, read for its DEC dialect:
  - The manual's 5.17 says the local variables of recursive subprograms are saved by
    default, and its 5.3 that they are automatic. govax follows 5.3.
  - A recursive function's own name with an argument list is a call, with or without
    `RESULT`, as Fortran 90 has it for a scalar result. gfortran refuses that without
    `RESULT` ("refers to the result variable"), so a program meant for both should use
    `RESULT`.
  - An EQUIVALENCE group is static if any member must be, and otherwise in the frame
    whole.
  - A frame variable is on a longword at most, whatever `/ALIGN` asks: CALLS leaves SP on
    a longword, and the VAX doesn't fault on unaligned data.
  - Frame variables aren't cleared at entry, and `/CHECK` doesn't look for one read
    before it's set.
  - `ASSOCFRAME`, the warning for an associated variable in the frame, is govax's.
  - A run-time library statement unwound by a handler (section 14.8) is told apart from
    a new one on the same unit by its frame, and a recursive routine called again after
    the unwind gets the same frames: a statement on that unit from deeper than the gone
    one, before any statement at its depth or above, is `RECIO_OPE`. Nothing in the
    frames tells the two activations apart.
  - In the debugger, a DEPOSIT to a register of an outer call level goes where the RET
    will restore it from (VMS's run didn't settle it); an outer level's SP and PSL can't
    be changed.
- Fortran 90 ([section 14.13](#1413-fortran-90)). There was never a VAX Fortran 90 to ask,
  so where the standard leaves a choice to the processor, govax chose, and its run-time
  library's side of every choice is FTNRTL's own:
  - Kinds are byte sizes (`REAL(8)`, `INTEGER(2)`), as DEC's later compilers numbered them.
    INTEGER(1) and COMPLEX(16) are added types; REAL(8) is D or G by `/G_FLOATING`.
  - Arrays at run time are VMS's class NCA descriptors, and a module file is Fortran text
    of govax's own form (`NAME.F90$MOD`), with the search order and the stamp that ties a
    module's users to the module they were compiled against. A module's variables are
    static whatever SAVE says.
  - Every pointer starts disassociated, and storage ALLOCATE makes with pointers in it is
    cleared, as Fortran 95 has it (Fortran 90 says undefined). COMMON may be reached by any
    pointer; ASSOCIATED of a zero-sized target is false.
  - ALLOCATE and DEALLOCATE with STAT= stop at their first failing object. A zero-sized
    allocation takes a block of 8 bytes. An unwind past a routine leaves its heap blocks
    allocated until its next entry.
  - FOR numbers 301 to 312 and their condition names (`ALREADYALLOC`, `NOTALLOC`,
    `BADARRDESC`, `BADDEALLOC`, `BADREPEAT`, the I/O statement conditions 306 to 310,
    `NOTASSOC`, `UNALLOCATED`) are govax's, as is `%DEBUG-W-NOTALLOC`.
  - A null argument (`CALL S(A,,B)`) through an explicit interface passes 0, as an absent
    OPTIONAL argument does.
  - RANDOM_NUMBER's first seed is 1234567; DATE_AND_TIME's zone is the logical name
    `SYS$TIMEZONE_DIFFERENTIAL`, a positive one written without a `+`.
  - In I/O: BLANK= is 'NULL' under `/F90` for an internal file and a unit no OPEN
    described, though INQUIRE answers 'ZERO' for such a unit; STATUS='REPLACE' gives the
    new file the erased one's version when it was the highest; units 6 and `*` are
    distinct, so a record left open on one isn't continued by the other; a record left
    open on a unit other than a terminal stays open across a terminal READ.
  - `/STANDARD=F90`, OBSOLESCENT, `/WARNINGS`' HOSTHIDDEN and UNREAD, and `/CHECK=POINTERS`
    are govax's, with every message's text.
- Directives: a file is one module, so the first IDENT is the file's, where VAX
  FORTRAN made a module per unit. `ALIGN=` takes a number as written, not a
  PARAMETER's name. Choosing a PSECT attribute two ways for one block is an error,
  though the manual forbids only LCL with GBL.
- `/ALIGN` isn't V5.0's. Its grammar is the HP manual's, and what that manual leaves
  to its *User Manual* is govax's: every boundary but those it states, COMPLEX on an
  octaword by the author's choice past its "up to 64-bit"; a union's length isn't
  rounded up, only a structure's; a packed structure as a field of a natural one goes
  on its largest field's boundary; an AUTOMATIC record is only on a longword; a
  `CDEC$ PSECT ALIGN=` smaller than a block's layout needs is an error; `/WARN=ALIGNMENT`
  is off by default, where the HP compiler's is on; a group can't begin or end inside a
  structure declaration, and may come before a main program's first statement.

### 14.8 Calling VMS from FORTRAN

A FORTRAN routine follows VMS's calling standard, so a system service or an RTL
routine is called as any other routine is: as a function for its status, or with
CALL if the status doesn't matter. `testdata/fortran/vmstour.for` is one program
that does all of what follows, and the excerpts here are from it.

**Definitions.** `INCLUDE '($SSDEF)'` and its neighbors (section 14.4) give VMS's names
their values, and `INCLUDE '($SYSSRVNAM)'` declares each service as an INTEGER\*4
function. An RTL routine's name you declare yourself. With `IMPLICIT NONE`, or when
the name's first letter would make it REAL, you must; `L` is a safe start for
`LIB$` and `S` isn't.

**Arguments.** A numeric argument goes by reference and a CHARACTER one by descriptor,
which is what most services want. `%VAL` passes a value, `%REF` a CHARACTER's address,
`%DESCR` a descriptor, and `%LOC` is an address as a number. An argument left out
is a longword of 0, in a function reference as in a CALL. A status's low bit says
whether it succeeded, which is all `.NOT.` tests in an INTEGER:

```fortran
      SUBROUTINE CHECK(STATUS)
      INTEGER*4 STATUS
      IF (.NOT. STATUS) CALL LIB$STOP(%VAL(STATUS))
      END
```

An item list is an array of records:

```fortran
      STRUCTURE /ITEM/
          INTEGER*2 BUFLEN, CODE
          INTEGER*4 BUFADR, RETADR
      END STRUCTURE
      RECORD /ITEM/ LIST(3)
      ...
      LIST(1).BUFLEN = 4
      LIST(1).CODE = JPI$_PID
      LIST(1).BUFADR = %LOC(PID)
      LIST(1).RETADR = 0
      ...
      CALL CHECK(SYS$GETJPIW(, , , LIST, IOSB, , ))
      CALL CHECK(IOSB(1))
      CALL CHECK(LIB$GETJPI(JPI$_PID, , , PID2))
```

A service govax doesn't have is still there to link against. Calling one signals
`SS$_UNSUPPORTED` and `%GOVAX-E-NOTIMPL` with its name, as a missing RTL routine does.
`$SNDJBC(W)` and `$GETQUI(W)` work the batch queues ([6.7 Batch queues](#67-batch-queues)),
with `$QUIDEF`, `$SJCDEF`, and `$JBCMSGDEF` for their codes and statuses.

**Strings.** The `STR$` routines write any class of descriptor. A CHARACTER variable is a
fixed string, padded with blanks or cut, and cutting it is the warning `STR$_TRU`. Those
that give a string a new length, `STR$APPEND` and `STR$PREFIX`, can't use a fixed string
at all, and signal `STR$_ILLSTRCLA`. A position off the string is no failure: the
routine uses the nearest that makes sense and returns the success `STR$_ILLSTRPOS` or
`STR$_ILLSTRSPE`. A character passed to `STR$DUPL_CHAR` goes by `%REF`.

The arithmetic routines, `STR$ADD`, `MUL`, `DIVIDE`, `RECIP`, and `ROUND`, work on
decimal numbers of any length, each passed as three arguments: a sign (0 or 1; only its
low bit counts), the power of ten its digits are multiplied by, and the digits, a string
read up to its first character that isn't a digit. A result comes back the same way.
`STR$ADD`, `MUL`, and `RECIP` give their digits without leading zeros, their trailing
zeros moved into the exponent: -1000 plus .0002 is sign 1, exponent -4, and digits
`9999998`, and 999 plus 1 is digits `1` and exponent 3. `STR$DIVIDE`'s seventh argument is
the digits wanted after the decimal point and its eighth 1 to round or 0 to truncate;
`STR$ROUND` keeps a number of significant digits; `STR$RECIP`'s second number is a
precision limit, the quotient's last place the first power of ten below it. A CHARACTER
variable takes a shorter result right-justified, with zeros before it. A zero divisor
signals `STR$_DIVBY_ZER`:

```fortran
      CHARACTER*20 C
      INTEGER CSIGN, CEXP, STATUS, STR$DIVIDE
C     22 / 7 to six places, rounded: 3142857 times 10**-6,
C     C '00000000000003142857'.
      STATUS = STR$DIVIDE(0, 0, '22', 0, 0, '7', 6, 1, CSIGN, CEXP, C)
```

Each rule is VMS 7.1's, from a probe of its routines (`testdata/str113`), but one: a
precision limit of zero, from which VMS's `STR$RECIP` never returns, is `LIB$_INVARG`.

**Condition handlers.** A handler is an INTEGER\*4 function of the signal array and the
mechanism array, set with `CALL LIB$ESTABLISH(name)` and an `EXTERNAL name`. It's for the
routine that established it and what that calls. The value it returns, `SS$_CONTINUE` or
`SS$_RESIGNAL`, says what happens next, unless it unwinds:

```fortran
      INTEGER*4 FUNCTION OPENED(NAME)
      CHARACTER*(*) NAME
      INTEGER*4 RECOVER
      EXTERNAL RECOVER
      CALL LIB$ESTABLISH(RECOVER)
      OPEN (UNIT=12, FILE=NAME, STATUS='OLD')
      OPENED = 1
      CLOSE (UNIT=12)
      END

      INTEGER*4 FUNCTION RECOVER(SIGARGS, MECHARGS)
      IMPLICIT NONE
      INCLUDE '($SSDEF)'
      INCLUDE '($FORDEF)'
      INCLUDE '($CHFDEF)'
      INTEGER*4 SIGARGS(*), LIB$MATCH_COND, DEPTH
      RECORD /CHFDEF2/ MECHARGS
      RECOVER = SS$_RESIGNAL
      IF (LIB$MATCH_COND(SIGARGS(2), FOR$_FILNOTFOU) .NE. 0) THEN
          PRINT *, 'Handler: no such file'
          MECHARGS.CHF$L_MCH_SAVR0 = 0
          DEPTH = MECHARGS.CHF$L_MCH_DEPTH + 1
          CALL SYS$UNWIND(DEPTH, )
      END IF
      END
```

`$UNWIND` to the mechanism's depth goes on in the establisher just after the call that
failed, here at `OPENED = 1`. One more goes to the establisher's caller, so `OPENED`
returns, and its value is the R0 the handler left. A handler is called again, with
`SS$_UNWIND`, for each frame the unwind removes. `LIB$SIG_TO_RET` as a handler does the
same without any of this, and the routine returns the condition as its status.

Of FTNRTL's errors with no `ERR=` or `IOSTAT=`, a handler can go on from `INPCONERR`,
which is signaled at its item, so the statement goes on with the item 0 or unchanged
by its edit descriptor; and from `OUTCONERR` and `FORVARMIS`, signaled when the statement
ends. FTNRTL stops for the others, as VMS's library does: a handler can unwind, but if it
continues, the image ends with the condition's message and status. A statement unwound
from is gone, a record it began isn't written, and the unit is free again. During a
statement, a handler's or an AST's statement on the same unit is `RECIO_OPE`, which stops;
that includes a function in a PRINT's list that PRINTs. On another unit or an internal
file it works.

`LIB$FIXUP_FLT` replaces a reserved floating operand and restarts the instruction.
`LIB$INT_OVER`, `LIB$DEC_OVER`, and `LIB$FLT_UNDER` turn their traps on or off for the
calling routine alone, from then on. `LIB$SIG_TO_STOP` makes a condition one that can't be
continued.

**AST routines.** An AST routine is a SUBROUTINE. Its one argument is the AST parameter
**by value**, where a dummy argument expects an address, so `%LOC(PARAM)` is how to read
it. A routine can't name itself in an EXTERNAL statement, so one that sets its own timer
again gets its address from elsewhere, and uses `%VAL`:

```fortran
      SUBROUTINE TICK(PARAM)
      IMPLICIT NONE
      INCLUDE '($SYSSRVNAM)'
      COMMON /TIMER/ TICKS, DELAY, AGAIN
      INTEGER*4 TICKS, DELAY(2), AGAIN, PARAM
      VOLATILE TICKS
      IF (%LOC(PARAM) .EQ. 7) TICKS = TICKS + 1
      IF (TICKS .LT. 3) THEN
          CALL SYS$SETIMR(, DELAY, %VAL(AGAIN), %VAL(7), )
      ELSE
          CALL SYS$WAKE(, )
      END IF
      END
```

An AST can arrive between any two instructions, so a variable both sides use should be
`VOLATILE`, as `TICKS` is here. **FORTRAN's variables are static:** if an AST routine calls a
routine the interrupted code was in the middle of, the two share its variables and
the compiler's temporaries, and overwrite each other. Declaring the routine `RECURSIVE`
gives each call its own of both ([section 14.12](#1412-recursive-and-reentrant-routines));
`AUTOMATIC` alone gives each call its own variables, but not its temporaries.
FTNRTL itself is safe to call from an AST, holding ASTs off while its own lists change.

**Exit handlers.** `$DCLEXH` takes a block of four longwords or more: a 0 for VMS's own use,
the routine's address, the number of arguments the routine gets, and the address where VMS
puts the status, which is the first of them, then any others of your own. The routine is called as the image ends,
with that status by reference, the last declared first:

```fortran
      EXITBLOCK(1) = 0
      EXITBLOCK(2) = %LOC(ATEXIT)
      EXITBLOCK(3) = 1
      EXITBLOCK(4) = %LOC(EXITVALUE)
      CALL CHECK(SYS$DCLEXH(EXITBLOCK))
```

FTNRTL closes units with an exit handler of its own, declared when a program first uses a
unit. So one declared before that runs after the units are closed, and one declared after
it finds them open.

**System subroutines.** Appendix D of the language manual, with `ERRSNS` (section 14.2):

| Name | What it does |
| --- | --- |
| `CALL DATE(buf)` | 9 bytes, ` 1-NOV-26`, the day with a leading blank; `buf` a variable, array, element, or substring of any type |
| `CALL TIME(buf)` | 8 bytes, `hh:mm:ss` |
| `CALL IDATE(m, d, y)` | Month, day, and the year's last two digits, all INTEGER\*2 or all INTEGER\*4 |
| `CALL EXIT[(status)]` | Ends the program, closing units; SS\$_NORMAL without a status |
| `y = SECNDS(x)` | REAL\*4: the seconds since midnight less x, plus a day if that's negative |
| `y = RAN(seed)` | REAL\*4, from an INTEGER\*4 seed it changes; `MTH$RANDOM` |
| `CALL MVBITS(m, i, len, n, j)` | Moves `len` bits from position `i` of `m` to position `j` of `n`; other bits stay. Fortran 90's intrinsic subroutine since Phase 108: `m` any integer expression of `n`'s kind, the arguments by keyword too (`FROM`, `FROMPOS`, `LEN`, `TO`, `TOPOS`), and on arrays an element at a time |

A routine of your own with one of these names wins, and so does an `EXTERNAL` statement
naming it.

The choices govax made where no VAX FORTRAN was at hand to ask are in the phase's document
(`docs/planning/PHASE-83 - FORTRAN and VMS.md`). The ones you're likely to meet: a second declaration of
a name a module declares is `DUPDECL` or `DUPATTR`, so don't declare a service you also get
from `$SYSSRVNAM`; a name used both as a function and in a CALL in one unit is `BADUSE`; and
the system subroutines' arguments are checked when compiling (`SYSARG`, `SYSCOUNT`), by the
language manual's types.

### 14.9 What /OPTIMIZE does

`/OPTIMIZE` is the default. The program prints what it would have printed, in
fewer instructions and fewer references to memory, and the image is smaller:

| Program | `/NOOPTIMIZE` | `/OPTIMIZE` | Instructions | Data reads, before and after |
|---|---:|---:|---:|---|
| Matrix multiply, 60 by 60 | 3,101,599 | 696,690 | −77.5% | 2,976,136 to 563,788 |
| Sieve, ten times | 5,785,872 | 3,051,278 | −47.3% | 3,544,696 to 317,074 |
| Sort and dot product on dummy arguments | 6,876,884 | 1,856,936 | −73.0% | 6,797,633 to 1,356,287 |
| A game of DUNGEON | 6,167,851 | 4,073,361 | −34.0% | 5,150,508 to 2,945,233 |

A program spending its time in input and output gains less, its time being in
FTNRTL. These programs are in `testdata/opt84/kernels`, but for DUNGEON.

`MEAN`, from [section 14.1](#141-a-first-program), compiled `/NOOPTIMIZE`, runs
six instructions on each trip of its loop:

```text
	.ENTRY	MEAN,^M<>
;    9        REAL A(*)
;   10        MEAN = 0
	CLRF	MEAN.MEAN
;   11        DO 10 I = 1, N
	MOVL	@MEAN.N(AP),MEAN.$C1	; DO 10's count
	MOVL	#1,MEAN.I
	TSTL	MEAN.$C1
	BGTR	MEAN.$2
	BRW	MEAN.$1
MEAN.$2:
;   12     10 MEAN = MEAN + A(I)
MEAN.L10:				; DO 10's body
	SUBL3	#1,MEAN.I,R0
	ADDF2	@MEAN.A(AP)[R0],MEAN.MEAN
	INCL	MEAN.I
	DECL	MEAN.$C1		; one pass fewer
	BLEQ	MEAN.$3
	BRW	MEAN.L10
MEAN.$3:
MEAN.$1:
;   13        MEAN = MEAN / N
	CVTLF	@MEAN.N(AP),R0
	DIVF2	R0,MEAN.MEAN
;   14        END
	MOVF	MEAN.MEAN,R0		; the function's value
	RET
```

And by default, two:

```text
	.ENTRY	MEAN,^M<R6,R7,R8,R9>
;    9        REAL A(*)
;   10        MEAN = 0
	CLRF	R7
;   11        DO 10 I = 1, N
	MOVL	@MEAN.N(AP),R9		; DO 10's limit
	MOVL	#1,MEAN.I
	CMPL	#1,R9
	BGTR	MEAN.$1
	MOVL	MEAN.I,R6
	MOVL	MEAN.A(AP),R8
;   12     10 MEAN = MEAN + A(I)
MEAN.L10:				; DO 10's body
	ADDF2	-4(R8)[R6],R7
	AOBLEQ	R9,R6,MEAN.L10
	MOVL	R6,MEAN.I
MEAN.$1:
;   13        MEAN = MEAN / N
;   14        END
	CVTLF	@MEAN.N(AP),R0		; the function's value
	DIVF3	R0,R7,R0
	RET
```

What the passes did, each named in the MACRO file's header:

- **The storage map says where things went.** `MEAN` is in R7 throughout. I is in R6
  and A's address in R8 only for the loop, and the map says so:

  ```text
  ; Storage map for MEAN, a REAL function
  ;   A     REAL (*)  argument 1  @MEAN.A(AP)
  ;   N     INTEGER   argument 2  @MEAN.N(AP)
  ;   MEAN  REAL      R7          R7
  ;   I     INTEGER   $LOCAL+4    MEAN.I
  ;   R9 is $L1: DO 10's limit
  ;   R6 is $R1: I, during a loop
  ;   R8 is $R2: A's address
  ;
  ```

  The compiler's own names gain `$Ln`, a DO loop's limit, `$Hn` a value computed
  before a loop, `$Un` a value a block uses twice, and `$Rn` a register's contents.
- **A variable in a register is out of date in memory** until the loop ends, when
  it is written back on each way out. This matters in the debugger: during the
  loop, `EXAMINE MEAN.I` shows I's value before the loop; `EXAMINE R6` shows it
  now. The source lines stay in order in the file, so an instruction moved before a
  loop or to its bottom says where it came from: `; from line 17`. To debug a
  routine by its variables, compile it `/NOOPTIMIZE`.
- **DO loops close with `AOBLEQ`,** `ACBL`, or `SOBGTR` on the variable, a test at
  the top of a loop moves to its bottom, and an index a multiplication computes is
  kept in a register and stepped. So is the address of an element of an assumed-shape
  dummy or an array pointer, A0 plus the subscript times the stride: in `V = V + W`
  of two such dummies each trip is four instructions, not six:

  ```text
  S.$15:					; array (line 4), dimension 1's body
  	ADDF2	(R8),(R7)
  	ADDL2	S.$B1+20,R7
  	ADDL2	S.$B2+20,R8
  	AOBLEQ	R9,R6,S.$15
  ```

- **Fortran 90's array statements share loops.** Array assignments one after another
  of the same shape are one nest of loops when each reads the arrays the others write
  only at the same element, or not at all: `A = B + 1.0` then `C = A * 2.0` is one loop
  of three instructions a trip, not two of two. A WHERE construct's assignments are one
  nest testing the mask once at each element, when none of them changes what the mask
  reads. Not under `/CHECK=BOUNDS`, whose checks come before each statement's own loops.
  "The same shape" is as the compiler sees it: extents of the same constant, of the same
  bounds' text, or of the same array. Two allocatable arrays have bounds only the program
  knows, so `B = A + 1.0` then `A = B * 2.0` on them keeps two loops.
  `testdata/fortran90`'s `optfuse.f90` and `optstride.f90` measure them. Not done yet: an
  assignment whose two sides may overlap in a way only the program can know
  (`A(I:I+999) = A(J:J+999) + 1.0`) goes through a temporary rather than choosing its loop's
  direction when it runs, and `A = F(X)` of an array-valued function goes through the
  function's temporary and a copy rather than into A.

**What the optimizer takes the language at its word on.** A correct program prints
the same both ways. A program breaking these rules can print something different
with `/OPTIMIZE`, or differently from one version to the next:

- **A dummy argument changed through another name,** which the standard forbids:
  two dummies given the same variable, or a dummy and the COMMON variable passed to it.
- **A subscript outside its array.** `A(I)` is taken to be somewhere in A, not in the
  array after it in COMMON. A constant subscript's place is exact.
- **A Fortran 90 pointer pointing only where the standard lets it:** at a TARGET or a
  part of one, at memory ALLOCATE made, or at another pointer's target, of its own type.
  A store through a pointer is taken to leave every variable without TARGET alone (one
  in COMMON aside), and every TARGET of a type it can't point into
  ([section 14.13](#1413-fortran-90), "Pointers").
- **The control variable changed in its DO's range,** which section 5.3.1 forbids. Where
  a call could do it, or another name, the loop keeps its count and does what it
  always did.
- **A DO limit of the largest integer known only at run time.** One step past it wraps,
  so `DO I = N-2, N` with N 2147483647 never ends under `/OPTIMIZE`, where it ends
  under `/NOOPTIMIZE`. A constant limit like that is safe. A range too wide for a count,
  `DO I = -2000000000, 2000000000`, goes the other way: `/OPTIMIZE` runs it as
  the manual's formula says, and `/NOOPTIMIZE`'s count overflows, so it doesn't run.

**What only VOLATILE can say.** The optimizer can't see an AST routine or a handler
coming. A variable an AST routine changes needs VOLATILE, or to be in COMMON and read across
a call; so does one a condition handler reads after a fault in a loop, or one read after an
unwind from a call in a loop. A loop with no call in it, waiting for an AST to change
a variable, never ends without VOLATILE (section 4.16 of the language manual).

Faults aren't moved onto paths that had none: a division or a reserved floating
operand leaves a loop only if the first trip was sure to reach it. So one can only
come sooner, before a store on that first trip. Two identical operations in a statement
may become one, so a handler can be called once where it would have been called twice.
A store whose value can fault stays, even if nothing reads it.

Output through real VAX MACRO is unconfirmed: the optimizer's branch lengths are held
to govax's MACRO's, and real MACRO won't lengthen a branch that doesn't reach.

### 14.10 Debugging a compiled program

Compile with `/DEBUG` and `/NOOPTIMIZE`, and link with `/DEBUG`, and `RUN` starts in the debugger
(the rest of what it does is in [chapter 12](#12-the-debugger)). Here is a small program:

```fortran
      PROGRAM TOTALS
      REAL PRICES(3), SUM
      CHARACTER*8 NAME
      INTEGER M(2,2)
      DATA PRICES /1.5, 2.5, 3.0/
      NAME = 'WIDGETS'
      M(2,1) = 21
      SUM = TOTAL(PRICES, 3)
      PRINT *, NAME, SUM
      END
      REAL FUNCTION TOTAL(A, N)
      REAL A(N)
      TOTAL = 0.0
      DO 10 I = 1, N
         TOTAL = TOTAL + A(I)
 10   CONTINUE
      RETURN
      END
```

A session with it:

```
$ FORTRAN/DEBUG/NOOPTIMIZE/OBJECT TOTALS
$ LINK/DEBUG TOTALS
$ RUN TOTALS

         GOVAX DEBUG

%DEBUG-I-INITIAL, Language: MACRO, Module: TOTALS
DBG> SET RADIX DECIMAL
DBG> EXAMINE PRICES
TOTALS\TOTALS.PRICES(1):        1.500000
TOTALS\TOTALS.PRICES(2):        2.500000
TOTALS\TOTALS.PRICES(3):        3.000000
DBG> SET BREAK TOTAL.$LINE15
DBG> GO
break at TOTALS\TOTAL\TOTAL.$2
FORTRAN line 15: TOTAL = TOTAL + A(I)
   155:         MOVL    TOTAL.$B1+16,R0
DBG> EXAMINE N
TOTALS\TOTAL.N: 3
DBG> EXAMINE A(3)
TOTALS\TOTAL.A(3):      3.000000
DBG> EXAMINE TOTALS.M(2,1)
TOTALS\TOTALS.M(2,1):   21
DBG> STEP
stepped to TOTALS\TOTAL\TOTAL.$LINE16
FORTRAN line 16: 10   CONTINUE
   161:         INCL    TOTAL.I
DBG> DEPOSIT A(3) = 10.5
DBG> CANCEL BREAK/ALL
DBG> GO
WIDGETS    14.50000
%DEBUG-I-EXITSTATUS, is '%SYSTEM-S-NORMAL, normal successful completion'
```

- **Recursion.** In a recursive unit a bare name is the innermost activation's, and `SET SCOPE n` (or
  `SET SCOPE/CURRENT n`, or `n\NAME`) reaches the one at call level `n`. Stopped in the fourth call of
  `testdata/dbg89`'s recursive `FACT`, where `K` is ten times `N`:

  ```
  DBG> EXAMINE K
  DBG89F\FACT.K:  10
  DBG> SET SCOPE 3
  DBG> EXAMINE N
  DBG89F\FACT.N:  4
  DBG> EXAMINE 2\K
  DBG89F\FACT.K:  30
  ```

- **Names.** A bare name is the variable of the routine the program is in, and `UNIT.NAME` is a unit's from anywhere.
  In an internal procedure a name it doesn't have is its host's, even one in a recursive host's frame, and in a module
  procedure its module's; a module's variable is `MODULE.NAME`, or bare where the program uses it. After `SET SCOPE n` a
  bare name is the routine's at call level `n`, so a name that routine lacks is `%DEBUG-E-NOSYMBOL`.
  A dummy argument is found through its routine's active call, so from a routine with no such call it's
  `%DEBUG-W-NOTACTIVE`. A register's name is the register, so `EXAMINE R1` isn't your variable `R1`, and `EXAMINE U.R1` is.
- **Types.** Each is shown as what it is: a REAL as a number, a LOGICAL as `.TRUE.` or `.FALSE.`, a COMPLEX as `(re,im)`, and
  CHARACTER as text. A qualifier still decides, as `EXAMINE/HEXADECIMAL/LONGWORD X` does.
- **Records.** A derived type's object, or a DEC record, is shown a component at a time, each by its own type, and a
  component is named as FORTRAN names it: `PT%X` for a derived type (or `PT.X`), `D.TIME.H` for a DEC record, with
  subscripts anywhere along the way, `S%P(2)%Y`. A component of an array of records is that component of every element,
  `PTS%Y`. `DEPOSIT PT%X = 9.5` reads the value as the component's type; a whole record takes no `DEPOSIT`. Stopped in a subroutine `WALK` of a program `GEO` that uses a module `SHAPES` (the MACRO
  module is named for the file's first unit), its dummy `Q(:)` given `PTS(1:5:2)`:

  ```
  DBG> EXAMINE GEO.PT
  SHAPES\GEO.PT%X:        1.500000
  SHAPES\GEO.PT%Y:        2.500000
  DBG> EXAMINE GEO.S%P(2:3)%X
  SHAPES\GEO.S%P(2)%X:    1.500000
  SHAPES\GEO.S%P(3)%X:    0.0000000
  DBG> EXAMINE Q%X
  SHAPES\WALK.Q(1)%X:     1.000000
  SHAPES\WALK.Q(2)%X:     3.000000
  SHAPES\WALK.Q(3)%X:     5.000000
  ```
- **Pointers.** A pointer is what it points to: `EXAMINE P` shows its target, an array pointer its target's elements (a
  section's too, by its descriptor's strides), and `DEPOSIT P = 1.5` changes the target. A pointer not associated is
  `%DEBUG-W-NOTASSOC`. A pointer component is followed when named (`HEAD%NEXT%KEY`), and in a record shown whole is shown
  as `pointer to` an address, or `pointer, not associated`, since a record may point to itself. A pointer dummy is the
  caller's pointer.
- **Subscripts.** `M(2,1)` uses FORTRAN's bounds and order, and an array named alone is all its elements, but
  an assumed-size array's first only. An adjustable array's bounds are its current ones, and so are Fortran 90's
  allocatable, automatic, and assumed-shape arrays', read from their descriptors; an assumed-shape dummy given a section
  shows the section's elements, by the descriptor's strides, and an allocatable array not allocated is
  `%DEBUG-W-NOTALLOC`. A section is its elements, first subscript varying fastest: `V(2:5)`, `M(1:2,1)`, `V(1:9:2)`,
  and `V(:3)` or `M(2,:)` with a bound left out for the array's (an assumed-size array's last upper bound must be
  given). `S(2:4)` of a CHARACTER scalar is a substring, and `NAMES(1:2)(1:3)` a substring of each element. A
  subscript is read in the input radix: under the default, hexadecimal, `V(10)` is `V(16)`, which is why the session starts
  with `SET RADIX DECIMAL`. `V[1]` keeps MACRO's meaning, a zero-based element of the label.
- **Breaks at routines.** `SET BREAK SUB` stops at `SUB`'s first statement, after the code that starts it (copying an
  assumed-shape dummy's descriptor, filling in an ENTRY's dummies), so its dummy arguments can be read at once; an ENTRY
  point's stops at the statement after its ENTRY statement. The break is still `at routine SUB`. A MACRO routine's stops
  past its entry mask, as always.
- **Statements.** `UNIT.$LINEn` is the first instruction of FORTRAN line `n`, or `$LINEn` in that routine; an included file's
  lines have no such label. A stop shows the FORTRAN line above the MACRO line, and `break at` may name another label at the
  same place, as above. `STEP` goes to the next FORTRAN line, and `STEP/INSTRUCTION` to the next instruction. Lines are
  FORTRAN's everywhere else too: `%LINE 40` is line 40's first instruction (`SET BREAK %LINE 40`), `SET BREAK/LINE` stops
  at each FORTRAN line, SHOW CALLS's line column is the FORTRAN line, and `TYPE 33:35` and `EXAMINE/SOURCE` show the
  FORTRAN source, read from the file the MACRO file says it was compiled from, or from the MACRO file's comments if that
  file can't be found. Only the MACRO line under a stop keeps its number in the MACRO file.
- **Expressions.** Within one a name stands as a MACRO label does: under `EVALUATE` for what it holds (`EVALUATE I + 1`), and
  elsewhere for its address. A component or an element may stand too (`EVALUATE D.TIME.H + 1`, `EVALUATE M(2,3) + 1`,
  `S%P(2)%X`); the arithmetic is on the longword it holds, as for a MACRO label's data, so a REAL's is its bits.
  `SET WATCH V(2)` watches that element.
- **What it needs.** All this comes from a table the compiler writes in the MACRO file under `/DEBUG`, as comments, so keep the
  file where the object says it is, as you must to see source lines. Without it, or without `/DEBUG`, the debugger knows only
  what MACRO's records say: `EXAMINE SQUARES.I` is a longword, and a dummy's symbol is its place in the argument list.
- **The optimizer.** `/DEBUG` changes no instruction, so a bug doesn't go away when you debug it, but under `/OPTIMIZE` a variable
  may be in a register. A variable there throughout is read from it, and one in a register only during a loop gets a
  line saying which, and what it holds, since the debugger can't tell whether the program is in that loop.

### 14.11 A large program, and a real VMS

**DUNGEON.** R. M. Supnik's FORTRAN version of the game, V3.2A, is about 11,600 lines of VAX
FORTRAN: tab-format source, some 490 PARAMETER statements, COMMON and EQUIVALENCE, octal
constants and edit descriptors, direct-access and unformatted files. It isn't part of govax,
since its files say commercial use is prohibited, but if you have the kit, it builds with the
commands in its own documentation, with one addition. VAX FORTRAN has no ITIME, and the kit's
`VMSSUBR.FOR`, which supplied one, may be missing; govax's `testdata/dungeon86/vmssubr.for` will
do. The kit's data file `dtext` is binary, so it comes in as fixed-length records ([COPY](#copy)):

```text
$ COPY "dindx"/HOST DINDX.DAT
$ COPY "dtext"/HOST DTEXT.DAT/BINARY/RECORD_FORMAT=FIXED/RECORD_SIZE=80
$ FORT/NOCHECK/CONT=40 DUNGEON.F,GAME.F,GDT.F,PARSER.F,SUBR.F
$ FORT/NOCHECK/CONT=40 ROOMS.F,VERBS.F,OBJECTS.F,TIMEFNC.F,VMSSUBR.FOR
$ MACRO DUNGEON,GAME,GDT,PARSER,SUBR,ROOMS,VERBS,OBJECTS,TIMEFNC,VMSSUBR
$ LINK DUNGEON,GAME,GDT,PARSER,SUBR,-
_$ ROOMS,VERBS,OBJECTS,TIMEFNC,VMSSUBR
$ RUN DUNGEON
```

Here the sources and `DPARAM.FOR` have been copied to the default directory on a volume too. They, the
objects, and the image may instead all be on the host, with the data on a volume named by the logical
names `DINDX` and `DTEXT`. SAVE then reports that it can't reach its file, since a running program's
files are on volumes (section 14.7).

`/CONT=40` is needed: three of its statements have more than 19 continuation lines. Scripted games
printed the same lines on a gfortran build of the same source, some 48,000 lines over 22 games, and
one game prints the same bytes in every mode of govax, paging on and off, with and without the
optimizer, on a volume and from the host.

**Running on VMS.** The compiler's output is MACRO-32, and FTNRTL's sources are too, so a program
compiled by govax runs on a real VMS with no FORTRAN compiler there. Take the program's `.MAR` file,
FTNRTL's `.MAR` files, and `ftnrtl.opt` to the VAX. There, assemble FTNRTL's modules as in
[section 14.6](#146-ftnrtl-the-run-time-library), and link them without `/NOSYSLIB`, since VMS's LINK
finds LIBRTL and MTHRTL in IMAGELIB. Make sure no logical name `FTNRTL` is defined at that point: VMS's
LINK would take it for the options file. VMS's LINK has to be told about the library, in an options
file (here `PROG.OPT`) holding the line `FTNRTL/SHAREABLE`:

```text
$ LINK/SHAREABLE=FTNRTL FTNRTL/OPTIONS
$ DEFINE FTNRTL DEV:[DIR]FTNRTL.EXE
$ MACRO PROG
$ LINK PROG,PROG/OPTIONS
$ RUN PROG
```

VMS 7.1 did this for every program in govax's `testdata/fortran` directory, the ones on indexed files
and the recursive ones among them, compiled with and without the optimizer and `/RECURSIVE`, with no
message from its MACRO or LINK, and for DUNGEON, built the usual way and `/RECURSIVE`, whose log of a
game, a save, and a restore is the same to the byte as govax's both ways. The programs print what they
print on govax, but for SECNDS within a second of
its argument, and whether a timer's AST came before a loop began, by timing; the last bits of `OTS$`
negative powers and MTHRTL's complex functions; and, compiled `/RECURSIVE`, two programs that read what
a local held at an earlier call, or where the stack put a record, which FORTRAN-77 leaves undefined.
`testdata/ftn86/README.md` has the procedure, which the tests hold to VMS's log.

### 14.12 Recursive and reentrant routines

VAX FORTRAN V5.0's subprograms can't refer to themselves, directly or through
others (its manual's section 6.2), and each has one copy of its variables, which a
second call while the first is running would share. govax adds what a later DEC
FORTRAN added, from the HP Fortran manual (5.3, 8.5.1.1, 8.5.2.1, 13.3): a
routine that may be active more than once at a time, each activation with storage
of its own. It may be entered again by calling itself, directly or through other
routines, or by an AST routine or condition handler that calls it while the main
line is in it.

**Saying so.** `RECURSIVE` goes on the FUNCTION or SUBROUTINE statement, before or
after a function's type:

```fortran
      RECURSIVE INTEGER FUNCTION FACT(N) RESULT(F)
      INTEGER N
      IF (N .LE. 1) THEN
          F = 1
      ELSE
          F = N * FACT(N - 1)
      END IF
      END

      RECURSIVE SUBROUTINE COUNT(N, PATH)
      INTEGER N, I
      CHARACTER*(*) PATH
      COMMON /STATS/ CALLS
      INTEGER CALLS
      CALLS = CALLS + 1
      IF (N .EQ. 0) THEN
          PRINT *, PATH
          RETURN
      END IF
      DO I = 1, 2
          CALL COUNT(N - 1, PATH // CHAR(ICHAR('0') + I))
      END DO
      END
```

With a main program that prints `FACT(10)`, calls `COUNT(3, ' ')`, and prints `CALLS`:

```text
$ FORTRAN TREE
$ MACRO TREE
$ LINK TREE
$ RUN TREE
FACT(10) =     3628800
 111
 112
 121
 122
 211
 212
 221
 222
CALLS =          15
```

Each activation of COUNT has its own N, I, and copy of the concatenation it passes
down. CALLS is in COMMON, so there is one CALLS for all of them. `INTEGER RECURSIVE FUNCTION`
is the same as `RECURSIVE INTEGER FUNCTION`. `/RECURSIVE` on the FORTRAN command makes every
FUNCTION and SUBROUTINE of the compilation recursive, and `OPTIONS /RECURSIVE` or
`/NORECURSIVE` does the same for one unit. A main program and a BLOCK DATA are never recursive.

**Calls and RESULT.** In a recursive routine, its own name, or one of its ENTRY names, used
with an argument list is a call. A CALL of a subroutine's own name is one too. Without
`RESULT`, a function's name without an argument list is its value, as in any function.
`RESULT(F)` after the argument list, as in FACT above, names another variable for the value,
which takes the header's type. The function's name is then only a call, and a type statement
for it is an error (`RESULTDECL`). An ENTRY statement may have a `RESULT` of its own. In a routine
that isn't recursive, a reference to itself is still `%FORT-E-RECURSIVE`.

**What each activation has.** A recursive routine's storage is in its stack frame, new at each
call, except for these, which every activation shares:

| Static, one copy for every activation | In the frame, one per activation |
| --- | --- |
| A variable named in SAVE, or every variable after a SAVE with no list | Every other variable and array of the routine |
| A variable with an initial value (DATA, a type statement, a structure's) | A function's value or RESULT variable, unless it goes through a hidden argument |
| A variable in COMMON | The compiler's temporaries, DO counts, descriptors, ENTRY's argument cells, and adjustable arrays' bounds |
| A variable named STATIC | A NAMELIST group's block, when the group has a frame variable |
| An EQUIVALENCE group with any member above | The rest of an EQUIVALENCE group |
| A FORMAT's parsed form, which FTNRTL keeps | |

A variable in the frame has no value at the start of each call, and keeps none
from the last call: a routine that reads one before setting it gets whatever the stack
held, which may differ between `/OPTIMIZE` and `/NOOPTIMIZE`. FORTRAN-77 already called that
undefined, unless the variable was SAVE'd, but a static variable used to keep its value
anyway, and some old programs count on that. Give such a variable SAVE. The storage map
shows where each name went:

```text
; Storage map for COUNT, a RECURSIVE subroutine
;   N      INTEGER        argument 1  @COUNT.N(AP)
;   PATH   CHARACTER*(*)  argument 2  @COUNT.PATH(AP)
;   I      INTEGER        R7          R7
;   CALLS  INTEGER        STATS+0     COUNT.CALLS
```

The routine's entry point reserves the frame with one instruction, `SUBL2 #28,SP ; this activation's own storage`, and
a frame variable is a displacement from FP (`COUNT.$D1(FP)`). Under `/OPTIMIZE`, as here, a
loop's variable may be in a register; the entry mask saves the caller's value of each
register the routine uses, so the register is each activation's own too.

**ASTs and handlers.** A recursive routine is reentrant as a whole. An AST routine or a
condition handler may call it while the code it interrupted is in the middle of it, even
in the middle of an expression or an I/O statement, and neither changes the other's storage
(`testdata/fortran/recurast.for` does this). `AUTOMATIC` alone isn't enough for that: it puts
the variables it names in the frame, but leaves the compiler's temporaries static
([section 14.8](#148-calling-vms-from-fortran)). What the activations share (SAVE, COMMON) is
still shared, so a variable both sides use should be VOLATILE.

**I/O in recursion.** A recursive routine may do any I/O. A function called from an I/O
statement's list may itself do I/O on another unit or an internal file, to any depth, but
not on the unit whose statement is in progress, which is `RECIO_OPE` at any depth. A
variable format expression is computed in the frame of the activation doing the I/O. A file's
associated variable (`ASSOCIATEVARIABLE=`, DEFINE FILE's) in the frame gets the warning
`%FORT-W-ASSOCFRAME`, since FTNRTL goes on storing in it until the file is closed, which may be
after the routine has returned. Give it SAVE, or close the file before the routine returns.

**How deep.** A recursion can go as deep as the user stack has room for
([the user stack](#the-user-stack)): about 10 MB with paging on, and 2 MB with paging off.
Each level takes the call frame's 24 bytes or more, the registers the entry mask saves, and
the routine's frame storage. A routine with a `REAL*8 A(100000)` local takes 800,000 bytes a
level, so 12 levels fit with paging on and 2 with it off. A call past the room, or a runaway
recursion, ends the image with no message and `$STATUS` `%X1000000C`.

**What it costs.** The code for a recursive routine is much like a static one's. Its entry
point has the one `SUBL2`, and a descriptor in the frame is written whole each time a statement
uses it, where a static routine's is built at assembly. A routine with variable format
expressions and a frame keeps R11 for them, and so has one register fewer. On the
optimizer's test programs (`testdata/opt84`), compiled `/RECURSIVE` against the usual way,
the instructions run differed by at most 0.6%, and some ran fewer instructions, since a value
stored in the frame that nothing reads before the routine returns can be left out.

**The debugger.** A bare name in a recursive routine is the innermost activation's. `SET SCOPE n`,
`SET SCOPE/CURRENT n`, and `n\NAME` reach the activation `n` call levels down, with its
variables, arguments, and registers ([section 14.10](#1410-debugging-a-compiled-program)).

**On VMS.** The MACRO files of recursive routines assemble, link, and run on VMS 7.1 as they do
on govax ([section 14.11](#1411-a-large-program-and-a-real-vms)). Two of govax's test programs
compiled `/RECURSIVE` print differently there, by reading what FORTRAN-77 leaves undefined.

### 14.13 Fortran 90

Fortran 90 (ISO/IEC 1539:1991) is compiled by the same compiler as VAX FORTRAN. It
joins VAX FORTRAN rather than replacing it: a Fortran 90 program may call VAX FORTRAN
routines and the other way round, DEC's extensions work in either, and an old program
compiles as it always has, to the same MACRO file. A program may use free source form and
Fortran 90's spellings, `::` declarations and kinds, the control constructs, arrays as values
(sections, array expressions and assignment, constructors, WHERE), internal procedures,
interface blocks, keyword, optional, and generic arguments and defined operators, derived
types, the I/O statements' new forms (nonadvancing records, the new specifiers and edit
descriptors, Fortran 90's NAMELIST), allocatable, automatic, and assumed-shape arrays and
array-valued functions, modules compiled together or apart, pointers, and the standard's
intrinsic procedures. It takes in Fortran 95 (ISO/IEC 1539-1:1997) too, a small revision whose
additions (FORALL, PURE and ELEMENTAL procedures, `NULL()`, default initialization, WHERE
inside WHERE, zero-sized arrays, a few intrinsics and edit descriptors) are compiled wherever
Fortran 90's are; [Fortran 95](#fortran-95) lists them and where each is described. The
compiler's tools know them all: `/STANDARD=F90` judges a program by
Fortran 90 and its obsolescent features, `/WARNINGS` reports a host's name hidden and a value
never read, listings and cross references go by scope, `/CHECK=POINTERS` looks for a pointer
not associated and an array not allocated ([section 14.3](#143-the-fortran-command)), the
debugger reads derived types, sections, and pointers
([section 14.10](#1410-debugging-a-compiled-program)), and `/OPTIMIZE` steps through
assumed-shape arrays and fuses array assignments ([section 14.9](#149-what-optimize-does)).

What a program compiled here does is checked three ways: by programs whose output was worked
by hand from the standard (govax's `testdata/fortran90`, 128 programs and 6 of several files,
each run in every mode the compiler has), by gfortran building the same sources and printing
the same lines, and by VMS 7.1 assembling and linking the compiler's MACRO files and FTNRTL's
on a real VAX and running them. The largest program, fcalc, the calculator govax ships, is
described below as an example of a whole Fortran 90 program. A few corners of the language
aren't there yet; the last part of this section lists them, and 14.7 lists the choices govax
made where the standard leaves one to the processor.

| To learn about | See |
| --- | --- |
| Free form, `/F90`, Fortran 90's spellings | [Source form and spellings](#source-form-and-spellings) |
| `::`, attributes, kinds, INTEGER(1), COMPLEX(16) | [Declarations and kinds](#declarations-and-kinds) |
| The new intrinsic functions and subroutines | [The intrinsic procedures](#the-intrinsic-procedures) |
| Programs that print the same everywhere | [Writing for any processor](#writing-for-any-processor) |
| Construct names, EXIT, CYCLE, SELECT CASE | [Control constructs](#control-constructs) |
| Sections, array expressions, constructors, WHERE, FORALL | [Arrays as values](#arrays-as-values) |
| Internal procedures, interfaces, generics, operators | [Procedures and interfaces](#procedures-and-interfaces) |
| TYPE, components, constructors | [Derived types](#derived-types) |
| Edit descriptors, OPEN's specifiers, ADVANCE=, NAMELIST | [Input and output](#input-and-output) |
| ALLOCATE, automatic and assumed-shape arrays | [Dynamic arrays](#dynamic-arrays) |
| MODULE, USE, module files | [Modules](#modules) |
| POINTER, TARGET, `=>` | [Pointers](#pointers) |
| FORALL, PURE, ELEMENTAL, `NULL()`, and the rest of Fortran 95 | [Fortran 95](#fortran-95) |
| A whole program in modules | [fcalc, a whole program](#fcalc-a-whole-program) |
| gfortran and a real VMS | [On gfortran and on VMS](#on-gfortran-and-on-vms) |
| What isn't there | [What Fortran 90 isn't here](#what-fortran-90-isnt-here) |

#### Source form and spellings

**The source's form.** A file of type `.F90` is in *free form*; any other is in fixed form
([section 14.4](#144-source-lines)). `/SOURCE_FORM=FREE` or `FIXED` says which for the
files named on the command, whatever their types. A file an `INCLUDE` statement names
always has its own type's form, so a free-form program can include an old `.FOR` file, and
the other way round; a text library's module is fixed form. A name given without a type is
looked for as `.FOR`, then `.F90`.

**`/F90`.** A few texts mean one thing to VAX FORTRAN and another to Fortran 90. `/F90`
takes Fortran 90's reading of them: `"..."` is a character constant, where VAX FORTRAN reads
`"17` as an octal integer; `TYPE name` alone starts a derived type's definition, where
VAX FORTRAN reads it as an output statement; and `REAL(Z)` and `AIMAG(Z)` of a
`COMPLEX(8)` are `REAL(8)`, where VAX FORTRAN's `REAL` of a `COMPLEX*16` is a `REAL*4` and
its `AIMAG` takes only a `COMPLEX*8`. Everything else Fortran 90 adds needs no
qualifier, since VAX FORTRAN gives it no meaning. `/F90` is the default for a free-form
source, `/NOF90` for a fixed-form one, so an old `.FOR` file means what it always meant.
`OPTIONS /F90` or `OPTIONS /NOF90` before a unit changes it for that unit. From the host
shell, `govax fortran --f90`, `--no-f90`, and `--source-form free|fixed` are the same.

**Free form** (the standard's section 3.3) gives the columns no meaning:

```fortran
! squares.f90: the squares of 1 to 3
program squares
  implicit none
  integer i
  do i = 1, 3; write (*, 10) i, i*i; end do     ! ; between statements
10 format (1x, "square of", i2, " is", i3)
  if (i == 4 .and. i /= 5) print *, "done, &
                                    &it's ", i
end program squares
```

```text
$ FORTRAN SQUARES
$ MACRO SQUARES
$ LINK SQUARES
$ RUN SQUARES
square of 1 is  1
square of 2 is  4
square of 3 is  9
done, it's            4
```

- A line holds up to 132 characters, and a statement may start anywhere on it.
- `!` starts a comment, anywhere outside a character constant. A line that is blank, or
  only a comment, is a comment line, and may stand among a statement's continuation lines.
- `;` separates two statements on one line. One at a line's end is ignored.
- `&` as a line's last character (before any comment) continues the statement on the next
  line. If that line starts with `&` too, the statement goes on just after it, so a name, a
  number, or a character constant may be split; otherwise it goes on with the line's first
  character. A character constant split this way must have both `&`s, and the blanks after
  the second are part of it (`"two&` then `&  blanks"` is `two  blanks`).
- A statement may have 39 continuation lines, or as many as `/CONTINUATIONS=n` says.
- A label is the statement's first token, one to five digits, followed by a blank.
- A blank may not stand inside a name, a keyword, a constant, or an operator, and must stand
  between two names or keywords: `CALL SUB`, not `CALLSUB`. The keywords the standard writes
  as two words may have their blank or not: `GO TO` or `GOTO`, `END DO` or `ENDDO`, `ELSE IF`,
  `END IF`, `DOUBLE PRECISION`, `BLOCK DATA`, and so on.
- DEC's directives are written `!DEC$` at a line's start (after any blanks), where fixed form
  has `CDEC$`.

The compiler reports what breaks these rules where it stands:

```text
%FORT-E-BLANKINNAME, a blank may not stand inside a name in free source form
  at line 3 of DUA1:[WORK]BAD.F90;1
    to tal = 1
  -----^
%FORT-E-NEEDBLANK, a blank must separate CALL from SUB in free source form
  at line 4 of DUA1:[WORK]BAD.F90;1
    callsub
  ------^
```

Other messages are `MISSINGAMP` (a continued character constant without its second `&`),
`LONEAMP` (a line of only an `&`), `NOINITIAL` (an `&` starting a line that continues
nothing), `CONTNOLINE` (an `&` on a file's last line), `EMPTYSEMI` (a `;` with no statement
before it), `LABELBLANK`, `ZEROLABEL`, and `LINETOOLONG` (anything but blanks past column
132, fatal). One thing the standard forbids is read rather than reported: a name split by
an `&` with no `&` on the next line (`X = AB&` then `C`) is read as `ABC`, since the compiler
can't tell that two names were meant.

**Fortran 90's spellings**, in either form:

| Written | Means |
| --- | --- |
| `==`, `/=`, `<`, `<=`, `>`, `>=` | `.EQ.`, `.NE.`, `.LT.`, `.LE.`, `.GT.`, `.GE.` |
| `"it's"`, `'say "hi"'`, `"say ""hi"""` | Character constants between either mark (`"` under `/F90`), each doubled inside its own kind; in FORMAT statements too |
| `B'101'`, `O'17'`, `Z'1F'` | Binary, octal, and hexadecimal constants, typeless as DEC's `'17'O` and `'1F'X` are, anywhere a typeless constant may be (the standard has them only in DATA) |
| `END PROGRAM name`, `END SUBROUTINE name`, `END FUNCTION name`, `END BLOCK DATA name` | END, the kind and name optional, but each the unit's own (`ENDKIND`, `ENDNAME`, `ENDNONAME`) |

A program may be of both forms, each file compiled on its own and linked together, as
any FORTRAN program of several files is ([section 14.2](#142-what-the-compiler-accepts)).

#### Declarations and kinds

**Declarations with `::`** (the standard's 5.1 and 5.2), in either form. A type
statement may list attributes before a `::` and give each name a value after `=`:

```fortran
integer, parameter :: n = 4, m = n * 3      ! constants
character*(*), parameter :: title = "tallies"
real, dimension(n), save :: weights = 0.25   ! one value for every element
integer :: counts(n) = 0, total
real, external :: sum4
```

The attributes are PARAMETER, DIMENSION, SAVE, EXTERNAL, INTRINSIC, and DEC's VOLATILE,
AUTOMATIC, and STATIC, each doing what its statement does; INTENT and OPTIONAL, which say
what a routine does with a dummy argument and whether a call may leave it out (below,
with internal procedures and interface blocks); TARGET and POINTER (below, with pointers);
and ALLOCATABLE (below, with allocatable arrays).
PUBLIC and PRIVATE belong in a module (`NOTINMODULE`). Each has its statement too, with `::` or without: `DIMENSION ::
Z(3)`, `SAVE :: TOTAL`, `INTENT(IN) :: A, B`, `OPTIONAL :: Q`, `TARGET :: T(4)`, `POINTER ::
P`. A value
given with `=` is a constant expression stored as an assignment would store it (so `REAL ::
X = 'AB'` is `INITTYPE`, where DATA would take it), a scalar value fills a whole array,
and it gives the name SAVE. DEC's values in slashes stay legal without `::`, and are
`SLASHINIT` with it. Two attributes that can't go together (`ATTRPAIR`, `ATTRCONFLICT`),
one given twice (`ATTRTWICE`), and INTENT or OPTIONAL on a name that isn't a dummy
argument (`ATTRDUMMY`) are errors.

**Kinds** (the standard's 4.3 and 5.1.1). A type may be given a *kind* in parentheses
after its keyword, where VAX FORTRAN writes a length after a `*`; a kind is the number of
bytes, so each kind but `INTEGER(1)` and `COMPLEX(16)` is a type VAX FORTRAN already has:

| Written | Is |
| --- | --- |
| `INTEGER(1)` | `INTEGER*1`, a byte integer from -128 to 127 (new: VAX FORTRAN has none) |
| `INTEGER(2)`, `INTEGER(KIND=4)` | `INTEGER*2`, `INTEGER*4` |
| `LOGICAL(1)`, `LOGICAL(2)`, `LOGICAL(4)` | `LOGICAL*1`, `LOGICAL*2`, `LOGICAL*4` |
| `REAL(4)`, `REAL(8)`, `REAL(16)` | `REAL*4`, `REAL*8` (D or G by `/G_FLOATING`), `REAL*16` |
| `COMPLEX(4)`, `COMPLEX(8)` | `COMPLEX*8`, `COMPLEX*16`: a COMPLEX's kind is its parts' |
| `COMPLEX(16)` | `COMPLEX*32`, two H_floating parts (new: VAX FORTRAN has none) |
| `CHARACTER(10)`, `CHARACTER(LEN=10)`, `CHARACTER(10, KIND=1)`, `CHARACTER(KIND=1, LEN=10)` | `CHARACTER*10` |
| `CHARACTER(*)`, `CHARACTER(LEN=*)` | `CHARACTER*(*)` |

A kind is any constant integer expression, so a PARAMETER may name it, and a constant may
have one after an underscore, its digits or a constant's name:

```fortran
integer, parameter :: dp = 8, short = 2
integer(short) :: small = 30000_short
real(kind=dp) :: y = 1.1_dp        ! read as 1.1D0, not 1.1 widened
logical(2) :: flag = .true._2
character(kind=1, len=*), parameter :: title = 1_'kinded'
real(kind=dp) function area(r)    ! and in IMPLICIT: implicit real(8) (a-h, o-z)
```

A real constant with a kind is read at that kind's precision, so `1.1_8` is `1.1D0`; one
with a `D` or `Q` exponent has its type already, and can't have a kind (`KINDEXPONENT`). A
kind the type doesn't have is `NOSUCHKIND` (`REAL(3)`), and `DOUBLE PRECISION` and the other
types that name one length take none (`NOKIND`). DEC's lengths go on working beside kinds,
and a length after an entity's name replaces the statement's kind or length (`REAL(8) ::
X*4`). A `CHARACTER` length of zero (`CHARACTER(LEN=0)`, `CHARACTER*0`, or any length
less than 1) is a string with no characters and no storage: assigning to it does nothing,
and it prints, joins, and compares as `''`. A `PARAMETER` of length zero takes none of its
value. A derived type's component may have length zero too, taking no room in the record,
and so may a function's value, by its FUNCTION statement or a type statement, and IMPLICIT
`CHARACTER*0`'s names.
Under `/NOF90` such a length is still `BADCHARLEN`, as in VAX FORTRAN. A length that isn't
constant (`CHARACTER(LEN=N)` with `N` a dummy argument) is described below, under
"Automatic arrays".

**INTEGER(1).** `INTEGER(1)`, which may also be written `INTEGER*1`, is a signed byte. An
operation on two of them is done in a byte (`ADDB3`, `MULB3`, `CMPB`, ...); beside a wider
integer or a real, as in any mixed operation, the byte is converted to the other's type, and
an integer constant without a kind is a default `INTEGER`, so `I + 5` is an `INTEGER`. The
generic functions of `INTEGER(1)` arguments (`ABS`, `MOD`, `MAX`, `IAND`, `ISHFT`, ...) are
done in `INTEGER*2` and give an `INTEGER(1)`; `INT` gives the default integer, and a specific
name (`IIABS`) its own type. `BYTE` is still `LOGICAL*1`, as in VAX FORTRAN, and a `LOGICAL*1`
in arithmetic is still an `INTEGER*2`. List-directed output writes an `INTEGER(1)` as `I5`,
as it writes a `BYTE`.

**COMPLEX(16).** `COMPLEX(16)`, which may also be written `COMPLEX*32`, is a complex value
of two `REAL(16)` parts, H_floating, 32 bytes. Its sums, differences, products, negations,
comparisons (`==`, `/=`), and conversions to and from the other numeric types are written in
line with the H instructions, and its quotient is FTNRTL's `FTN$DIVCH`, the manual's formula
an instruction at a time; a constant expression is folded the same way, so it has the value
the code would compute. A complex constant is `COMPLEX(16)` if a part has the kind 16,
`(1.0_16, 0.0)`; a part written `1.0Q0` still makes a `COMPLEX*16`, as in VAX FORTRAN, and so
does a `REAL(16)` beside a `COMPLEX(4)` or `COMPLEX(8)` in an operation, where the standard
would give `COMPLEX(16)`: write `CMPLX(X, KIND=16)` for that. Of the intrinsic functions,
`INT`, `REAL` (whose result is a `REAL(16)`, the real part, as the standard has it),
`DBLE`, `QEXT`, `CMPLX` (with `KIND=16` to make one), `DCMPLX`, `AIMAG`, and `CONJG` take a
`COMPLEX(16)`, and so do `ABS`, `SQRT`, `EXP`, `LOG`, `SIN`, and `COS`, which call FTNRTL's
`FTN$CHABS` to `FTN$CHCOS` (built on MTHRTL's H_floating routines, MTHRTL having no H
complex routines). A power `Z**N` with `N` a constant from 1 to 8 is written in line, the
products of `Z`'s squares; any other `INTEGER` power calls `FTN$CHPOWJ`, which multiplies
the same way, so the two give the same value, and a power to a `COMPLEX` (or `REAL`) one
calls `FTN$CHPOW`, `EXP(Y * LOG(Z))`. `MERGE`, `SUM`, `PRODUCT`, `DOT_PRODUCT`, and `MATMUL`
take `COMPLEX(16)` values too. It goes in
I/O lists of every kind as the other complex types do: in a format, each part takes an edit
descriptor of its own (`'(2F10.4)'`); list-directed, each part is `1PG42.33E4` without its
blanks, a field of up to 86 bytes, which a record of its own holds whole, longer than the
usual 81 (VMS's FORTRAN had no `COMPLEX*32`; govax's choice); in a NAMELIST group; and
unformatted, its 32 bytes. Every generic intrinsic that takes a `COMPLEX` takes a
`COMPLEX(16)`; a specific name of another complex type, `CSIN` or `DREAL`, given one is
`%FORT-E-BADARG`, as any other wrong type is.

#### The intrinsic procedures

**The kind and inquiry functions** (the standard's 13.7.1 and 13.13). `KIND(X)` is the kind
of `X`'s type, and `SELECTED_INT_KIND(R)` and `SELECTED_REAL_KIND(P, R)` the kind of least
range or precision that holds `R` decimal digits of range and `P` of precision, or -1 (no
such precision), -2 (no such range), or -3 (neither); of values not constant they are
computed when the program runs. The numeric model's inquiries ask
about a type, never a value: `HUGE`, `TINY`, `EPSILON`, `DIGITS`, `PRECISION`, `RANGE`,
`RADIX`, `MINEXPONENT`, `MAXEXPONENT`, and `BIT_SIZE`. Each is answered when compiling, so
it may name a kind in a declaration or give a PARAMETER its value, and the answers are the
VAX's formats', not IEEE's:

| Kind | `DIGITS` | `MINEXPONENT`, `MAXEXPONENT` | `HUGE` | `TINY` | `EPSILON` | `PRECISION` | `RANGE` |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `INTEGER(1)` | 7 | | 127 | | | | 2 |
| `INTEGER(2)` | 15 | | 32767 | | | | 4 |
| `INTEGER(4)` | 31 | | 2147483647 | | | | 9 |
| `REAL(4)`, F | 24 | -127, 127 | 1.70141173E38 | 2.93873588E-39 | 1.19209290E-7 | 6 | 38 |
| `REAL(8)`, D | 56 | -127, 127 | 1.70141183E38 | 2.93873588E-39 | 2.77555756E-17 | 16 | 38 |
| `REAL(8)`, G | 53 | -1023, 1023 | 8.98846567E307 | 5.56268465E-309 | 2.22044605E-16 | 15 | 307 |
| `REAL(16)`, H | 113 | -16383, 16383 | 5.94865748E4931 | 8.40525786E-4933 | 1.92592994E-34 | 33 | 4931 |

`RADIX` is 2, and `BIT_SIZE` 8, 16, or 32, of the argument's own kind. An integer or logical
constant without a kind is of the default kind, so `KIND(0)` is 2 under `/NOI4`. D_floating's
range is F's, so without `/G_FLOATING` a request for more than 38 digits of range is kind 16,
H: the common `SELECTED_REAL_KIND(15, 307)`, meaning "double precision" on an IEEE machine,
is `REAL(16)` here, correct but slower; compile such a program `/G_FLOATING`, where it is
`REAL(8)`.

`INT`, `NINT`, `REAL`, `CMPLX`, `AINT`, `ANINT`, and the new `LOGICAL` take a `KIND`, the
kind of their result: `INT(X, KIND=2)`, `REAL(N, 8)`, `CMPLX(X, Y, KIND=8)`, `LOGICAL(L, 1)`.
These functions, and the kind and inquiry functions, take their arguments by keyword too,
by the standard's names: `SELECTED_REAL_KIND(R=40)`, `INT(A=X, KIND=1)`. An argument
without a keyword can't follow one with (`KEYWORDORDER`); an unknown keyword is
`KEYWORDNAME`, one given twice `KEYWORDTWICE`, and a required argument left out
`MISSINGARG`. Every other intrinsic function takes keywords too, by the standard's names
(`IAND(I=5, J=3)`, `INDEX(STRING=S, SUBSTRING='A')`); a program's own procedures take them
through an explicit interface. Under `/NOF90` these new names are a program's own functions,
as in VAX FORTRAN, unless an `INTRINSIC` statement names them.

**The character functions** (the standard's 13.13). `LEN_TRIM(S)` is `S`'s length less its
trailing blanks, and `TRIM(S)` is `S` without them, a value of a length known only when the
program runs: it may be assigned, joined, printed, compared, or passed to a
`CHARACTER*(*)` dummy. `ADJUSTL(S)` and `ADJUSTR(S)` move `S`'s leading blanks to its end,
or its trailing blanks to its start, and `REPEAT(S, N)` is `N` copies of `S` one after
another (an `N` below 0, or a value past 65,535 characters, is `%FOR-F-BADREPEAT`).
`SCAN(S, SET)` is where in `S` a character of `SET` first is, `VERIFY(S, SET)` where a
character not in it first is, and `INDEX(S, T)` where `T` first starts; each takes `BACK=`
to look from the end instead, and gives 0 for none. Of constants they are computed when
compiling, so they may give a `PARAMETER` its value; `LEN_TRIM`, `TRIM`, and `SCAN` and
`VERIFY` of one constant character are a few instructions in line, and the rest call
FTNRTL. All but `TRIM` and `REPEAT` work on arrays an element at a time. `ACHAR` and
`IACHAR` are `CHAR` and `ICHAR`, the VAX's characters being ASCII.

**The numeric functions** (the standard's 13.13). `CEILING(A)` and `FLOOR(A)` are the
least integer not less than a `REAL` `A` and the greatest not greater, of the default
`INTEGER` kind, or with Fortran 95's `KIND=` of that kind (`CEILING(X, KIND=2)` an
`INTEGER*2`; under `/NOF90` too), written in line (a truncation, then 1 added or taken away when that moved
the value the wrong way). `MODULO(A, P)` is `A - FLOOR(A/P)*P`, the remainder with `P`'s
sign where `MOD`'s has `A`'s: `MODULO(-8, 5)` is 2 and `MOD(-8, 5)` -3. It is `MOD`'s
remainder with `P` added when the signs differ, in line for `INTEGER`s, through MTHRTL's
`MTH$AMOD` and its kind for `REAL`s; a `P` of 0 divides by zero as `MOD`'s does. Of
constants all three are computed when compiling, in a `PARAMETER` too (of `REAL`
arguments as well, as VAX FORTRAN allows `NINT` there, though the standard's
initialization expressions take only `INTEGER` ones), and all three work on arrays.

**The model's functions** (the standard's 13.7.1). Each VAX format is the standard's model
of a real number exactly, `0.1f × 2**e` with the hidden bit the model's first digit, so
`EXPONENT(X)` (the exponent, of the default `INTEGER` kind, 0 for 0), `FRACTION(X)`,
`SCALE(X, I)`, `SET_EXPONENT(X, I)`, `SPACING(X)`, `RRSPACING(X)`, and `NEAREST(X, S)` are
exact changes to a value's fields: `EXPONENT` and `FRACTION` are written in line, the
others call FTNRTL's routine for `X`'s format, `FTN$SCALE_F` to `FTN$NEAREST_H`. A `REAL(8)`
is D_floating (56 digits, F's range) or under `/G_FLOATING` G_floating (53 digits, exponents
from -1023 to 1023), so `SPACING(3D0)` is 2\*\*-54 or 2\*\*-51; `TINY` is the least value, the VAX
having no denormalized numbers: `NEAREST(0.0, 1.0)` is `TINY(1.0)`, `SPACING(0.0)` is
`TINY(1.0)`, and `NEAREST(TINY(1.0), -1.0)` is 0. A `SCALE` or `SET_EXPONENT` below the range
is 0; past it, or `NEAREST(HUGE(X), 1.0)`, is a floating overflow, `SS$_FLTOVF_F`, which a
handler sees as from any instruction. Of constants all seven are computed when compiling.

**TRANSFER** (the standard's 13.13.108). `TRANSFER(SOURCE, MOLD)` is `SOURCE`'s bytes, as
memory holds them, taken as a value of `MOLD`'s type: a scalar if `MOLD` is one, else an
array of rank one with as few elements as hold all of `SOURCE`, or with `SIZE=` elements.
Only `MOLD`'s type and rank matter, never its value. Where the result is longer than
`SOURCE`, the rest of it (which the standard leaves undefined) is zero. The bytes are the
VAX's, so `TRANSFER(1.0, 0)` is 16512 (^X4080, F_floating's 1.0), `TRANSFER('ABCD', 0)` is
^X44434241, and `TRANSFER(1.0D0, (/ 0 /))` is `(/ 16512, 0 /)`. They are moved as bytes,
never as `MOLD`'s floating type, so bits that are a reserved operand pass through
`TRANSFER`, and an assignment of it to a `REAL` variable, without a fault (a later
computation with them faults, as on any VAX). Of constants it is computed when compiling, so
it may give a `PARAMETER` its value; otherwise the bytes are moved by MOVC3, or by LIBRTL's
`OTS$MOVE5` when a length is known only when the program runs or is past 65,535 bytes. A
`MOLD` of a `CHARACTER` length of zero, or of one known only when the program runs, isn't
implemented yet.

**The clock and random numbers** (the standard's 13.13.27, 13.13.83, 13.13.84, and
13.13.105), four intrinsic subroutines under `/F90`, each argument optional but
`RANDOM_NUMBER`'s, and each taking keywords. `CALL DATE_AND_TIME(DATE, TIME, ZONE, VALUES)`
gives `DATE` the local date as `CCYYMMDD`, `TIME` the time as `hhmmss.sss`, `ZONE` the
difference from UTC as `+hhmm` or `-hhmm`, each as an assignment would (cut short, or
blanks after), and `VALUES` eight integers: the year, month, day, the difference in minutes,
the hour, minute, second, and millisecond (the VAX's clock counts hundredths, so the
milliseconds are a multiple of 10). The difference is the logical name
`SYS$TIMEZONE_DIFFERENTIAL`, which govax defines in the system table at startup from the
host's, as seconds east of UTC with a sign, as VMS writes it (`-18000` for five hours west);
a process may define its own. If it isn't a number, `ZONE` is blanks and `VALUES(4)` is
`-HUGE(0)`.

`CALL SYSTEM_CLOCK(COUNT, COUNT_RATE, COUNT_MAX)` counts the system time's hundredths of a
second: the rate is 100, the maximum `HUGE` of the arguments' kind, and the count the
hundredths modulo the maximum plus 1. With the quantum clock (`vax.hardware.clock` false)
the system time is the emulated one, so the counts follow the instructions run.

`CALL RANDOM_NUMBER(HARVEST)` gives a `REAL` of any kind, or each element of an array of one
in array element order, a number from 0 up to but not including 1, drawn by MTHRTL's
`MTH$RANDOM` (the generator `RAN` uses) on a seed FTNRTL keeps, so a seed gives the same
sequence on every host; `vax.runtime.random` makes it unpredictable, as it does `RAN`'s.
A `REAL` is one draw's 24 bits; a `REAL(8)` joins three draws, a `REAL(16)` five, cut to the
format's digits, so no number rounds up to 1. `CALL RANDOM_SEED(SIZE=N)` says the seed is 1
integer (2 for `INTEGER*2`, the seed's two words, low first), `PUT=` sets it from an array,
`GET=` gives it to one, and `CALL RANDOM_SEED()` sets it back to the one every image
starts with, 1234567. The standard takes one argument at most.

The integer arguments of all four are of the default kind by the standard; govax takes
`INTEGER*2` or `INTEGER*4`, all of one length in a call. FTNRTL's routines are
`FTN$DATE_AND_TIME`, `FTN$SYSTEM_CLOCK`, and `FTN$RANDOM_SEED` (each with a `_W` form for
`INTEGER*2`), and `FTN$RANDOM_F` to `FTN$RANDOM_H`.

`CALL CPU_TIME(TIME)` (Fortran 95's 13.14.33, a fifth subroutine under `/F90`) gives a
`REAL` scalar of any kind the process's CPU time in seconds, VMS's JPI$\_CPUTIM: it counts
in steps of 10 ms from the process's start, not the image's, so only the difference between
two calls means anything, as the standard says. FTNRTL's routines are `FTN$CPU_TIME_F` to
`FTN$CPU_TIME_H`, by `TIME`'s format.

A substring whose upper bound is below its lower, `S(I:I-1)`, has no characters, whatever
its bounds are, and `/CHECK=BOUNDS` checks a substring's bounds only when it isn't empty;
under `/NOF90` such a substring is an error when its bounds are constants, as in VAX
FORTRAN. A constant may have a substring too, a named one's or an element's of an array
constant (`C(2:4)`, `MONTHS(M)(1:3)`): with constant bounds it is itself a constant, usable
where a constant is; it is never a variable, so it can't be assigned or given to an
`INTENT(OUT)` dummy. Under `/NOF90` a constant can't have a substring, as in VAX FORTRAN.

#### Writing for any processor

A program that names its kinds by what it needs rather than
by a size prints the same on govax and on an IEEE machine. Give each unit its kinds as
PARAMETERs, put the kind on every constant, and say `KIND=` on every conversion:

```fortran
integer, parameter :: wp = selected_real_kind(p=12)   ! REAL(8) here and on IEEE
integer, parameter :: ik = selected_int_kind(9)
real(wp) :: pi
integer(ik) :: n
pi = 4 * atan(1.0_wp)
n = nint(pi * 1.0e8_wp, kind=ik)
```

Ask for precision only, as here, unless the program needs a range: a range past 38 is
`REAL(16)` without `/G_FLOATING` (above). `testdata/fortran90/precise.f90` is such a
program, with Newton's method, Simpson's rule, and complex roots; it prints the same lines
under gfortran.

#### Control constructs

**Control constructs** (the standard's 8.1): construct names, DO with no loop control,
EXIT and CYCLE, and SELECT CASE, in either source form and under either `/F90` setting.

*Construct names.* A DO loop, a block IF, or a SELECT CASE construct may be named: a name
and a colon before its first statement, and the same name after its END (`END DO OUTER`,
`END IF TEST`, `END SELECT PICK`). ELSE IF, ELSE, and CASE may repeat the name, after their
own text (`ELSE IF (X > 0) THEN TEST`, `CASE (1) PICK`, `CASE DEFAULT PICK`). A construct
named at its start must be named at its end (`MISSINGNAME`), and no statement in it may give
another name (`WRONGNAME`). A name may name only one construct in a unit (`DUPCONSTRUCT`),
and nothing else there: not a variable, a constant, a procedure, a statement function, a
namelist group, or the unit (`NAMECLASH`); a COMMON block may share it. A named DO with a
label must end at an END DO naming it (`NAMEDEND`). The cross reference lists construct
names with the lines that name them.

*DO with no loop control*, `DO` alone or `DO 10`, runs until something leaves it: EXIT, a
GO TO out of it, RETURN, or STOP. *EXIT* leaves a loop, going on after its END DO; *CYCLE*
goes on to its next pass (a counted DO's variable stepped and its count tested, a DO
WHILE's test, a DO with no control's first statement). Each belongs to the innermost loop
around it, or to the loop it names, which may be any loop around it: `EXIT OUTER` leaves
every loop inside OUTER too, and `CYCLE OUTER` abandons them. A loop's variable keeps the
value it had when EXIT left it. In a DO ending at a labeled statement other than END DO,
CYCLE passes over that statement, as the standard says. `IF (X < 0) EXIT` and `IF (X < 0)
CYCLE` are a single branch. Outside every loop either is `NOTINLOOP`; a name that isn't an
enclosing loop's `NOLOOPNAME`, or `NOTALOOP` if it names an IF or SELECT CASE; neither may
end a labeled DO (`DOTERM`).

```fortran
outer: do i = 1, n
   do j = 1, m
      if (a(i, j) < 0) cycle outer          ! the next I
      if (a(i, j) == target) exit outer     ! I and J say where
   end do
end do outer

do                                          ! read until the input ends
   read (*, '(a)', iostat=ios) line
   if (ios /= 0) exit
   ...
end do
```

*SELECT CASE* chooses one block by the value of an INTEGER, CHARACTER, or LOGICAL
expression, computed once:

```fortran
select case (ch)
case ('a', 'e', 'i', 'o', 'u')
   vowels = vowels + 1
case ('b':'d', 'f':'h', 'j':'n', 'p':'t', 'v':'z')
   consonants = consonants + 1
case (' ')
   blanks = blanks + 1
case default
   others = others + 1
end select
```

Each CASE lists values and ranges: `v`, `low:high`, `low:` (everything from low up), and
`:high`. A value is a constant expression of the selector's type: for CHARACTER any length,
compared as a CHARACTER relation compares (the shorter padded with blanks, in ASCII order);
for INTEGER any kind, compared by value. A LOGICAL selector is chosen by `.TRUE.` and
`.FALSE.` alone. `CASE DEFAULT`, which may stand anywhere among the CASEs, takes every value
no other takes; with no match and no DEFAULT, nothing runs and the program goes on after
END SELECT. A GO TO may jump to a labeled END SELECT from inside its construct, never into
the construct from outside (`INTOBLOCK`), and a CASE statement is no target.

The compiler checks what the standard asks: a selector of another type (`CASEEXPR`), a value
that isn't a constant expression (`CASEVALUE`) or is of another type (`CASETYPE`), a range of
LOGICAL values (`CASERANGE`), a second DEFAULT (`TWODEFAULT`), a statement between SELECT
CASE and the first CASE (`CASEFIRST`), a CASE outside any SELECT CASE (`NOSELECT`), a
construct with no END SELECT (`NOENDSELECT`), and above all two ranges that one value could
match (`CASEOVERLAP`). A range that can never match, empty or out of the selector's kind's
reach, is a warning (`CASENEVER`). A `BYTE` (`LOGICAL*1`) selector is LOGICAL, as the
standard has it, so a number can't select it (`CASEBYTE`): declare it `INTEGER(1)`.

```text
%FORT-E-CASEOVERLAP, this case value overlaps one at line 5: a value of the SELECT CASE expression would match both
  at line 7 of DUA1:[WORK]BAD.F90;1
    case (5, 20)
  --------^
%FORT-W-CASENEVER, this case value can never match, since its low end is above its high end
  at line 9 of DUA1:[WORK]BAD.F90;1
    case (9:1)
  --------^
%FORT-E-NOLOOPNAME, this EXIT statement names INNER, but it isn't in a DO loop of that name
  at line 13 of DUA1:[WORK]BAD.F90;1
       if (i == 2) exit inner
  ----------------------^
```

What the construct becomes depends on its values, and only its speed depends on it, since
no two ranges overlap. A LOGICAL construct is one branch. An INTEGER one is a `CASEL` table
when it has at least four tests (a test for each value, two for each range with both ends)
packed densely enough (no more slots than four times the tests), a binary search when it has
eight tests or more, and otherwise a chain of comparisons in the order the cases are
written, so put the commonest first. A CHARACTER one is a chain, or a binary search from eight
tests. Under `/DEBUG` the dispatch is the SELECT CASE line's code; a CASE line has none.

*Jumps to END IF.* As Fortran 90 allows, a GO TO may now jump to an END IF from any block of
its IF construct, and from outside it, where VAX FORTRAN allowed only the last block. This
holds under `/NOF90` too: it accepts programs that were refused, and changes none that
compiled.

#### Arrays as values

**Arrays as values** (the standard's 6.2, 7.1.4, 7.5.1.5, and 7.5.3). A whole array, or a
*section* of one, may stand in an expression or an assignment wherever a scalar may, and
the operation applies to each element:

```fortran
program curve
  implicit none
  integer, parameter :: n = 6
  real :: score(n) = (/ 72.0, 85.0, 52.0, 91.0, 49.0, 77.0 /)
  real :: curved(n)
  integer :: best(1)

  curved = min(score * 1.1, 100.0)
  where (curved < 60.0) curved = 60.0
  best = maxloc(score)
  print '(1x, a, 6f6.1)', 'curved: ', curved
  print '(1x, a, f6.2, a, i2)', 'mean:', sum(score) / n, ', best is number', best(1)
  print '(1x, a, i2)', 'above 70:', count(score > 70.0)
  print '(1x, a, 3f6.1)', 'every other, backward:', score(n:1:-2)
  score(2:n) = score(1:n-1)
  print '(1x, a, 6f6.1)', 'shifted:', score
end program curve
```

```text
$ RUN CURVE
curved:   79.2  93.5  60.0 100.0  60.0  84.7
mean: 71.00, best is number 4
above 70: 4
every other, backward:  77.0  91.0  85.0
shifted:  72.0  72.0  85.0  52.0  91.0  49.0
```

- *Sections*: a subscript may be a triplet, `low:high:stride`, with any part left out (`A(:, J)`
  is column J, `A(N:1:-1)` is A backward, `A(1:N:2)` every other element), or a *vector
  subscript*, an INTEGER array whose values are the subscripts (`A(IV)`, `A(2, (/ 1, 5, 3 /))`).
  A section of a CHARACTER array may end in a substring, `C(:)(2:4)`. Only the subscripts a
  section uses need be within the array's bounds.
- *Expressions and assignment*: two arrays in one operation must have the same shape (the
  number of dimensions and the extent of each), checked when compiling where the extents are
  constants (`NOTCONFORM`); a scalar goes with any array, as if it were an array of the other's
  shape. A comparison of arrays is a LOGICAL array. An assignment to an array takes the right
  side element by element, a scalar right side given to every element. The right side acts as
  if computed whole before any element changes, so `score(2:n) = score(1:n-1)` shifts the
  array, as above. The compiler gets this by running the loop the right way (here backward),
  and where no direction will do, by computing the right side into a temporary array first,
  of whatever size the statement needs (`A(1:N) = A(N:1:-1)` with N a variable): up to 64 KB
  on the user stack, given back at the statement's end, and past that from the heap
  (`LIB$GET_VM`, through FTNRTL's `FTN$GET_TEMP`), given back the same way. A vector
  subscript in the target that reads the target's own array (`IV(IV) = 0`) is copied first,
  as the standard asks. An array as an argument to a program's own procedure is still
  only a whole array's name, as in VAX FORTRAN.
- *Constructors and constants*: `(/ 1, 2, 3 /)` and `(/ (I * I, I = 1, N) /)` are rank-one
  arrays, their values all of one type and length (`CONSTRUCTTYPE`, `CONSTRUCTLEN`); a
  CHARACTER constructor whose first value's length is known only when the program runs (a
  variable's, an array's, or a concatenation of them) has that length, each later value made
  that length as an assignment would. One of a size known only when the program runs is
  counted, then built, wherever it stands. A
  PARAMETER may be an array (`INTEGER, PARAMETER :: P(3) = (/ 2, 3, 5 /)`), of rank 2 or
  more by `RESHAPE` (`RESHAPE((/ 1, 2, 3, 4 /), (/ 2, 2 /))`), and an initial value given with
  `=` may be an array of the variable's shape. A vector subscript with a value twice may not
  be assigned to; if it is a constant, that is `MANYONE`.
- *Zero-sized arrays*: under `/F90`, a dimension declared with its upper bound below its
  lower, `REAL A(0)` or `B(5:1)`, is empty (the standard's 5.1.2.4.1), and so is its array:
  SIZE is 0, LBOUND and UBOUND of the empty dimension are 1 and 0 (the compiler keeps it as
  `(1:0)`, which its storage map and module files show), it takes no storage in `$LOCAL`,
  COMMON, or a record, an assignment, output list, or implied DO over it does nothing, and no
  subscript is in its bounds. It may be a PARAMETER, a component, or have an initial value.
  Without `/F90` it is VAX FORTRAN's `%FORT-E-BOUNDORDER`. An automatic, adjustable, or
  allocatable array may have no elements either way.
- *Intrinsic functions*: every elemental function (all of FORTRAN-77's, as `SQRT(A)`,
  `MAX(A, 0.0)`, `ABS(A - B)`, and `MERGE(T, F, MASK)`) takes arrays, each element computed in
  turn. SUM, PRODUCT, MAXVAL, MINVAL, ALL, ANY, and COUNT reduce an array, with `MASK=` and a
  `DIM=` (one known only at run time on an array of rank 2 or more chooses among the
  dimensions then, and under `/CHECK=BOUNDS` one out of range is `%FOR-F-NOTCONFOR`); an
  empty array's SUM is 0, its PRODUCT 1,
  its MAXVAL the most negative number, and its MINVAL the most positive. MAXLOC and MINLOC
  give the first extreme's subscripts, each counted from 1, or zeros if none. With Fortran
  95's `DIM=` (under `/NOF90` too) each is a reduction along that dimension, of the rank
  below the array's: `MAXLOC(M, DIM=1)` of `M(2, 3)` is three places, each column's
  greatest's row (a scalar of an array of rank 1), and a `DIM=` known only at run time
  chooses among the dimensions then; without a keyword, a second argument that is
  `LOGICAL` is the `MASK`, as in Fortran 90 (`MAXLOC(M, M < 8)`). DOT_PRODUCT, MATMUL (matrix by matrix, vector by matrix, matrix by vector),
  and TRANSPOSE are written in line; SIZE, SHAPE, LBOUND, and UBOUND answer for any array.
  The transformational functions SPREAD, CSHIFT, EOSHIFT (with `BOUNDARY=`, or 0, `.FALSE.`, or
  blanks), PACK (with `VECTOR=`, and a scalar `MASK`), UNPACK, and RESHAPE (of any values,
  with `PAD=` and `ORDER=`) are computed into a temporary before the statement's loops, of a
  size known only at run time if need be:

  ```fortran
  program shifts
    integer :: v(5) = (/ 1, 2, 3, 4, 5 /), n
    n = 2
    print '(1x, 5i3)', cshift(v, n), eoshift(v, -n, 9)
    print '(1x, 5i3)', pack(v, mod(v, 2) == 1), spread(v(1:2), 1, n)
  end program shifts
  ```

  prints

  ```text
    3  4  5  1  2
    9  9  1  2  3
    1  3  5  1  1
    2  2
  ```

  SHIFT and BOUNDARY may be arrays of the rank below ARRAY's, a line each. SPREAD's, CSHIFT's,
  and EOSHIFT's `DIM=` must be a constant, and RESHAPE's `ORDER=` too (`NOTIMPL` otherwise);
  RESHAPE's SHAPE must have a size known when compiling (`BADRESHAPE`).
  Under `/NOF90` these names are a program's own unless an INTRINSIC statement names them.
- *WHERE*: `WHERE (mask) A = expr`, or a construct of WHERE, assignments, an optional
  ELSEWHERE and its assignments, and END WHERE, assigns only the elements where the mask is
  true (false after ELSEWHERE). The mask is computed once, at the WHERE, and nothing is
  computed for an element that isn't assigned. Only assignments of the mask's shape, and WHEREs,
  may stand inside (`WHEREBODY`, `WHERETARGET`). Fortran 95's forms (under `/NOF90` too) are a
  WHERE statement or construct inside a WHERE's or ELSEWHERE's block, any number of `ELSEWHERE
  (mask)` blocks before the plain ELSEWHERE (`ELSEWHEREORDER` after it), and a construct name,
  `NAME: WHERE (mask)`, which ELSEWHERE may and END WHERE must repeat. Each statement is done in
  turn where its control mask holds: the mask of each block around it true, and every mask
  before its block in the same construct false. Each mask is computed once, when its statement
  is reached (a masked ELSEWHERE's after the block before it has run), and only where its own
  control mask holds, so a nested mask may divide by what the outer one tested:

  ```fortran
  where (x /= 0.0)
    where (1.0 / x > 0.4) y = 1.0 / x     ! 1/X only where X isn't 0
  elsewhere (x < -1.0)
    y = -1.0
  elsewhere
    y = 0.0
  end where
  ```
- *FORALL* (Fortran 95's 7.5.4; under `/NOF90` too): `FORALL (I = 1:N, J = 1:N, mask) target
  = expr` assigns the target for every tuple of the indexes' values (each `lower:upper` or
  `lower:upper:stride`, a stride never zero, `FORALLSTRIDE`) for which the mask, if there is one,
  is true. It keeps an array assignment's rule: every bound and stride is computed first, then
  the mask for every tuple, then every value, and only then is anything stored, so
  `FORALL (I = 2:N) V(I) = V(I-1)` shifts V by one place. The indexes are the statement's own,
  scalar INTEGER names (`FORALLINDEX`, `FORALLTWICE`) that leave the unit's variables of those
  names alone; a bound or stride can't use one (`FORALLBOUND`), and the assignment can't change
  one (`FORALLSET`). The mask is a scalar LOGICAL (`FORALLMASK`), and a function referenced
  anywhere in the statement must be declared PURE (`FORALLPURE`). The target may be an array at
  each tuple (`FORALL (I = 1:N) A(I,:) = B(:,I)`). Where nothing the value or the mask reads
  may be what another tuple writes (or only the very element the target names), the tuples are
  done one after another, as nested DO loops; otherwise the mask and the values go into
  temporaries of the index set's shape first. The statement may be a pointer assignment
  (`FORALL (I = 1:N) R(I)%P => T(I)`, or `=> NULL()`) or a defined assignment by a PURE
  subroutine. Every value and every target's subscripts are computed for all tuples before
  anything is stored, as for an assignment, whatever the statement's kind: `FORALL (I = 1:3)
  R(I+1)%P => R(I)%P` gives each pointer the target its neighbor had, and `FORALL (I = 1:5)
  IV(IV(I)) = 10*I` finds every target from IV as it was.

  The FORALL construct, `FORALL (header)` ... `END FORALL`, optionally named as a DO is, is its
  statements one after another, each done for every tuple before the next begins: assignments,
  pointer assignments, WHERE statements and constructs, and nested FORALL statements and
  constructs (`FORALLBODY` for anything else; `NOFORALL`, `NOENDFORALL`). A nested FORALL adds
  indexes of its own, which can't repeat an outer one's (`FORALLOUTER`); its bounds and mask may
  use the outer indexes, so `FORALL (J = 1:I)` inside `FORALL (I = 1:N)` walks a triangle. The
  header is computed once: a mask that a later statement of the construct may change is
  computed for the whole index set into a temporary first, so in

  ```fortran
  forall (i = 1:n, a(i) > 0)
    a(i) = -a(i)
    b(i) = a(i)                ! where A(I) was positive, not where it is now
  end forall
  ```

  B is set where A was positive as the FORALL began. A nested FORALL's bounds are computed when
  it is reached, for each outer tuple, and kept, though its statements change what they read. A
  WHERE in a FORALL does each of its assignments for every tuple before the next. A jump into
  the construct is `INTOBLOCK`. One form is not yet compiled (`NOTIMPL`): a WHERE of more than one
  assignment whose assignments change what its masks read and overlap what they assign.

  ```fortran
  forall (i = 1:n, j = 1:n, a(i,j) /= 0.0) b(i,j) = 1.0 / a(i,j)
  forall (i = 1:3, j = 1:3) m(i,j) = m(j,i)          ! a transpose in place
  forall (i = 1:4)
    forall (j = 1:n, j > i) r(i,j) = 10.0*i + j
    where (r(i,:) == 0.0) r(i,:) = -1.0
  end forall
  ```

  A cross reference gives each FORALL index a row of its own, `I  INTEGER FORALL index`, after
  the unit's variable of the name if it has one, with the mentions of every FORALL whose index
  has that name. An index has no storage the debugger can name, so `EXAMINE I` shows the
  unit's variable I, which the FORALL leaves alone. A STEP goes a statement of a construct at a
  time, each done for every tuple; a header whose bounds are constants has no code of its own,
  so the first stop is at the statement after it.
- *I/O lists*: a section, an array expression, or a constructor in an output list is written,
  and a section in an input list read, in array element order. A section of a variable (with no
  vector subscript), an assumed-shape array, and an array pointer's target go to FTNRTL as one
  item, by a class NCA descriptor it walks; anything else goes an element at a time, with the
  same records. `READ *, N, A(1:N)` uses the N it has just read. A section may be an internal
  file or ENCODE's or DECODE's buffer, its elements its records one after another: used where it
  is if they are, else through a copy, put back after a WRITE or ENCODE; one with a vector
  subscript can't (`VECTORFILE`).
- *Checks*: under `/CHECK=BOUNDS` a section's first and last subscripts, and each value of a
  vector subscript, are checked as subscripts are, and two shapes that weren't known when
  compiling are compared when the program runs: a difference is `%FOR-F-NOTCONFOR`, "array
  shapes do not conform".

What the compiled loops look like is in FORTRAN-INTERNALS.md's section 27. Each statement is
its own loop, the leftmost subscript varying fastest; `/OPTIMIZE` gives it registers and closes
it with `SOBGTR` or `AOBLEQ`, as it does a DO loop.

#### Procedures and interfaces

**Internal procedures** (the standard's 12.1.2.2). A main program or a subprogram may end
with CONTAINS and one or more FUNCTIONs or SUBROUTINEs, its *internal procedures*, each
ending with `END FUNCTION` or `END SUBROUTINE`. An internal procedure uses its host's
variables, arrays, constants, NAMELIST groups, and structures by their names (*host
association*), unless its own declarations declare the name. A name the host uses anywhere,
in its executable statements too, is the host's: if neither declares I and both have a `DO
I`, there is one I, and the internal procedure changes its host's loop variable. The implicit
rules are the host's, changed by the internal procedure's own IMPLICIT statements. An
internal procedure can be called only by its host and the host's other internal procedures,
and can't be an actual argument (`INTERNALARG`). Its name may be an external procedure's of
the same file, which it hides in its host. In the MACRO file it is `HOST.NAME`, entered at a
local label. A RECURSIVE host's, or an AUTOMATIC one's, internal procedures reach the
activation that called them.

**Interface blocks** (12.3). `INTERFACE ... END INTERFACE` describes procedures defined
elsewhere, each by an *interface body*: its FUNCTION or SUBROUTINE statement, its
declarations, and its END. A body's name is a dummy argument of the unit, which it makes a
dummy procedure, or else an external procedure, which may then be passed without an EXTERNAL
statement. A body sees nothing of the unit around it: its names, and the kinds and bounds in
its declarations, are its own. A procedure has one explicit interface in a unit: a type
statement or EXTERNAL for a body's name is `INTERFACEDECL`. A body for a procedure the same
file defines must agree with the definition (`INTERFACEDIFF` names the first difference).

**Explicit interfaces.** A reference to an internal procedure, or to a procedure with an
interface body, is checked against its interface: the number of arguments (`ARGCOUNT`), each
argument's type and kind (`ARGTYPE`), its rank (`ARGRANK`; an array element may go to an
array dummy), a CHARACTER length where both are known (`ARGLENGTH`), and a variable for an
INTENT(OUT) or INTENT(INOUT) dummy (`NOTDEFINABLE`). A FUNCTION's type is its interface's,
whatever the caller's IMPLICIT rules say. A call through an implicit interface to a
procedure of the same file is checked for counts as it always was; `/WARNINGS=ARGUMENT_CHECKING`
also warns of its types and ranks.

**Keyword and OPTIONAL arguments** (12.4.1, 5.1.2.6). Through an explicit interface, a call
may give arguments by their dummies' names, after those given by position, in any order:
`CALL REPORT(VALUE=Y, LABEL='distance')`. A dummy declared OPTIONAL may be left out, and
`PRESENT(A)` asks whether it was given, in the procedure or its internal procedures. Each
mistake has its message: `KEYWORDNAME`, `KEYWORDTWICE`, `KEYWORDORDER`, `MISSINGARG` for a
dummy that isn't OPTIONAL left out, `KEYWORDNOINTERFACE` for a keyword with no explicit
interface, `NOTOPTIONAL` for PRESENT of anything else, and `EXPLICITREQ` for a call
through an implicit interface to a procedure of the file that has an OPTIONAL dummy. An
argument left out is passed as VMS passes one, a 0 in the argument list, and an OPTIONAL
dummy passed on while absent is absent in its turn. A routine also takes a shorter list than
its dummies, as VMS's convention allows: a MACRO or FORTRAN-77 caller may leave its last
OPTIONAL arguments out, and PRESENT says they are absent.

**INTENT** (5.1.2.3). INTENT(IN), INTENT(OUT), and INTENT(INOUT) say what a procedure does
with a dummy, and change no code. An INTENT(IN) dummy given a value, by an assignment, a DO,
a READ, ASSIGN, or a specifier like IOSTAT=, or passed through an explicit interface to an
INTENT(OUT) or INTENT(INOUT) dummy, is `INTENTIN`. An INTENT(OUT) dummy used on a line before
any line that may give it a value, an actual argument counting as one, draws the warning
`INTENTOUTREF`.

**Generic names** (12.3.2.1, 14.1.2.4). `INTERFACE name` with several bodies makes the name
stand for all of them. A reference by it is to the one whose dummies its arguments fit
exactly in type, kind, and rank, chosen when compiling; by keyword too. The specifics keep
their own names, by which they may be called as well. Two specifics must both be functions or
both subroutines (`GENERICMIX`), and the standard's rule must tell them apart (`GENERICAMBIG`):
one has a dummy, not OPTIONAL, that the other has nothing in the place of, both at its
position and by its name. A generic name may be an intrinsic function's, which it extends: a
reference no specific fits is the intrinsic's, but a specific taking what the intrinsic takes
is `GENERICINTRINSIC`. A reference no specific fits is `GENERICNONE`:

```text
%FORT-E-GENERICNONE, no specific procedure of the generic name SWAP takes a REAL and an INTEGER
  at line 23 of DUA1:[WORK]BAD.F90;1
    call swap(x, n)
  -------^
```

A generic name in a host is generic in its internal procedures, and a block there adds
specifics of their own, tried first.

**Defined operators and assignment** (7.1.3, 7.5.1.3). `INTERFACE OPERATOR(.DIST.)` lists
functions of one or two INTENT(IN) operands, none OPTIONAL. `A .DIST. B` calls the one its
operands fit. A unary defined operator binds more tightly than any other operator, and a
binary one more loosely, so `1.0 + X .DIST. Y - 2.0` is `(1.0 + X) .DIST. (Y - 2.0)`. With a
RECORD named A, `A.B.C` is still the field reference, and with A an object of a derived type
too when B is a component of a type defined there; otherwise it is A `.B.` C. An interface
may extend an intrinsic operator (`OPERATOR(+)`, `OPERATOR(//)`, `OPERATOR(<=)`, which is
`.LE.`) only to operands Fortran gives it no meaning for (`DEFOPINTR` otherwise). A meaning
only VAX FORTRAN gives, such as `.AND.` of INTEGERs or `.XOR.`, a block may take over: the
block's function is called when it fits, and VAX FORTRAN's meaning applies when none does.
`INTERFACE ASSIGNMENT(=)` lists subroutines of two dummies, the first INTENT(OUT) or
INTENT(INOUT) and the second INTENT(IN), for assignments Fortran doesn't define: with one for
a CHARACTER variable and a LOGICAL value, `W = .TRUE.` is `CALL S(W, (.TRUE.))`. The values
and operands are scalars of FORTRAN's types or of derived types. A derived type has no
operators of its own: `P == Q` for two of its objects means what an `INTERFACE OPERATOR(==)`
block says, and is an error (`NODERIVEDOP`) without one; and an `INTERFACE ASSIGNMENT(=)` for
a derived type takes every assignment of that type, `P = POINT(1.0, 2.0)` too. An interface
body has no host, so it defines the type again; only a SEQUENCE type's two definitions, with
the same name and components, are one type.

**PURE procedures** (Fortran 95's 12.6; under `/NOF90` too). `PURE` before FUNCTION or
SUBROUTINE, beside RECURSIVE and a type in any order, says the procedure has no side effects
a caller could see, and the compiler holds it to that. Every dummy argument says its INTENT,
and a function's says IN; a pointer or a dummy procedure need not (`PUREINTENT`). What it may
not do is `NOTPURE`, which says what and why:

```text
%FORT-E-NOTPURE, TOTAL, a variable of the module STATS, can't be given a value in a PURE procedure
  at line 11 of DUA1:[WORK]STATS.F90;1
        total = total + x
  ------^
```

A PURE procedure saves no local and gives none an initial value (by `=`, `=> NULL()`, or
DATA), and has no SAVE without a list. It never gives a value to, allocates, nullifies, or
points at a variable of a common block, a module, or its host, nor passes one to an
INTENT(OUT), INTENT(INOUT), or pointer dummy. Neither such a variable nor an INTENT(IN) dummy
(any dummy, for a PURE function) is changed through a pointer component (`X%P = 1`), made a
pointer's target (a structure constructor's pointer component's too), or assigned whole to a
variable of a type with a pointer component, which would copy its pointers; a variable
EQUIVALENCEd with one in a common block is in the block, a global too. Its internal
procedures are PURE themselves. It has no STOP, PAUSE, or external I/O (READ or
WRITE of a unit, PRINT, TYPE, ACCEPT, OPEN, CLOSE, INQUIRE, and the positioning statements);
an internal file, ENCODE, and DECODE are its own. Every procedure it references must be
declared PURE by an explicit interface: one of its module's or a module's it uses, an
internal procedure, an interface body, or itself. Every intrinsic function is PURE, and of
the intrinsic subroutines MVBITS; the system routines (DATE, RAN, SECNDS, ...) aren't. An
interface body that says PURE for a procedure the file defines without it is
`INTERFACEDIFF`, and a procedure not declared PURE given to a dummy procedure whose
interface says PURE is `PUREACTUAL`. A module's file carries PURE, and a cross reference
says it after the procedure's type (`SQ  INTEGER function, PURE from OPS`), as it says
ELEMENTAL for an elemental one.

A PURE function with an explicit interface the declarations have already given (a module
procedure, or an interface body before the declaration), neither internal nor a dummy, may
give an automatic array's bound or a CHARACTER length, a *specification function*; it is
called at each entry, as other such bounds are computed. The standard also forbids one that
is recursive; govax allows it, since `/RECURSIVE` makes every procedure recursive:

```fortran
subroutine show(n)
  use sizes                          ! PURE INTEGER FUNCTION WIDTH(N)
  integer, intent(in) :: n
  character(len=width(n)) :: s
  integer :: w(width(n) - 1)
```

**ELEMENTAL procedures** (Fortran 95's 12.7; under `/NOF90` too). `ELEMENTAL` before
FUNCTION or SUBROUTINE says the procedure is written for scalars and may be referenced with
arrays, as the elemental intrinsic functions are. It is PURE too, and held to PURE's rules.
Its dummy arguments are scalars, not pointers or dummy procedures, with no alternate return,
and a function's value is a scalar, not a pointer (`ELEMDUMMY`, `ELEMRESULT`,
`ELEMRETURN`); it can't also be RECURSIVE (`ELEMRECURSIVE`). A dummy argument may be in a
local's bound or CHARACTER length only as an inquiry function's argument (`LEN(C)`,
`BIT_SIZE(N)`), since the procedure runs once per element (`ELEMBOUND`). A reference needs an explicit
interface (`EXPLICITELEMENTAL` without one). Through one, any argument may be an array, a
section, or an array expression; the arrays must conform, and the reference is made once for
each element, each array argument's element there and each scalar argument as it is:

```fortran
module limits
contains
  elemental real function clip(x, lo, hi)
    real, intent(in) :: x, lo, hi
    clip = max(lo, min(hi, x))
  end function clip
end module limits
...
  r(2:5) = clip(r(1:4), -1.0, 2.0)     ! an array of R(1:4)'s shape
  print *, sum(clip(r, 0.0, 1.0))
```

A function's reference with arrays is an array value of their shape, anywhere an array
expression may be; with none it is an ordinary reference. A subroutine's CALL with arrays is
a call for each element in array element order, and an actual given to an INTENT(OUT) or
INTENT(INOUT) dummy must then be an array (`ELEMOUT`). A generic name or operator chooses an
elemental specific for arrays only when no specific fits them exactly. An elemental
subroutine of an `INTERFACE ASSIGNMENT(=)` block assigns arrays element by element, in an
array assignment or a WHERE (where any other defined assignment is `WHEREDEFINED`), its
value computed whole before the target changes; an elemental function of an `INTERFACE
OPERATOR` block makes an elemental operator. A module's file carries ELEMENTAL.

#### Derived types

**Definitions, components, and constructors** (the standard's 4.4). A *derived type* is a
type the program defines, a list of named components, each of any type, a derived type
among them. `TYPE name ... END TYPE` defines it, `TYPE(name)` declares its objects, `%`
selects a component, and the type's name used as a function, a *structure constructor*,
makes a value from one value for each component in order:

```fortran
program shapes
  implicit none
  type point
    real :: x, y
  end type point
  type circle
    character(len=8) :: name
    type(point) :: centre
    real :: radius
  end type circle
  type(circle) :: c, rings(3)
  integer :: i

  c = circle('UNIT', point(0.0, 0.0), 1.0)
  c%centre%x = 2.5
  rings = c
  do i = 1, 3
    rings(i)%radius = i * c%radius
  end do
  print '(1x, a, 2f6.2, f6.2)', c%name, c%centre, c%radius
  print '(1x, 3f6.2)', rings%radius
end program shapes
```

prints

```text
 UNIT      2.50  0.00  1.00
  1.00  2.00  3.00
```

Assignment copies a whole object, and an object in a formatted list is its components in
turn (`c%centre` is two REALs). A derived type is laid out on DEC's STRUCTURE machinery
([section 14.2](#142-what-the-compiler-accepts)). Unlike a STRUCTURE, its components are
naturally aligned by default ([section 14.3](#143-the-fortran-command), "Layout"), packed
only when `/NOALIGN` or an `/ALIGN=RECORDS=PACKED` is given; a `SEQUENCE` type is laid out
as a STRUCTURE is, packed by default, as COMMON and EQUIVALENCE need, and two definitions of one SEQUENCE
type with the same components, in two units, are one type. `PRIVATE` in a module's type hides
its components outside the module (below). A type's name lives among a unit's other names, so
a variable can't share it (`TYPECLASH`). Under `/NOF90` `TYPE name` alone is still the old
output statement, and `A.B` is a RECORD's field; `%` works under both.

**Derived types as arguments and values** (4.4.2, 12.5.2.2). An object of a derived type goes
by reference to a dummy of its own type, and nowhere else: to another type, to a number, or
from a RECORD of the same layout is `TYPEARG`. The same rule holds between two units of one
file, each with its own definition: two definitions of a type's name are one type only if
both have SEQUENCE and the same components, and otherwise the call is `SEPARATEARG`, or for a
function's value `SEPARATEFUNC`, each naming the two definitions' lines. A function may be of a
derived type, by `TYPE(POINT) FUNCTION F`, a type statement, RESULT, or IMPLICIT; its header
may name a type its own body defines. A value of up to 8 bytes comes back in R0, or R0 and
R1, as the Calling Standard returns any value that size, so a MACRO routine can return one
too; a longer value goes through a hidden first argument, the address of a place for it, as
a COMPLEX\*16's does. An entry point of such a function has its type (`ENTRYDERIVED`). A
statement function may be of a derived type, its dummies too: `MID(P, Q) = POINT((P%X + Q%X) /
2, (P%Y + Q%Y) / 2)`.

**Arrays of derived types and components with rank** (6.1.2, 7.5.1.5). With `PATH` an array
of POINTs, `PATH%X` is the X of every element, an array of PATH's shape; `PATH(2:9:2)%Y` takes
a section's; `T%COORD(1:2)` is a section of an array component, and `B%C%X` takes its rank from
the array component C. Only one part of a reference may be an array (`MULTIRANK`: `PATH%XS`
with XS an array component). Each is an array like any other, in assignments, WHERE,
expressions, intrinsic functions, and I/O lists, its elements a type's size apart. A STRUCTURE's
records take the same forms: `RA.A` is every record's A, and `R.B(2:4)` is a section of the
array field B, where VAX FORTRAN read it as a substring and refused it, unless B is CHARACTER
and not an array. Arrays of a type, and of records, are assigned whole, as sections, and from
one object (`Q = P`, every element), and an array constructor may hold objects of a type,
`(/ POINT(1.0, 2.0), P /)`. MERGE, SPREAD, CSHIFT, EOSHIFT (given a BOUNDARY, which a
derived type has no default for), PACK, UNPACK, RESHAPE, TRANSPOSE, and the inquiries take
arrays of any type. An array PARAMETER of a type, an array's initial value, and a structure
constructor's array component (`POLY(3, V * 2.0)`, or one value for every element) are there
too.

**Arrays of derived types as arguments, and dynamic ones.** `PATH%X`, `PATH(2:6:2)%Y`, or a
whole array component `T%COORD` given to an assumed-shape dummy (`REAL :: V(:)`) is passed by a
descriptor whose stride is the type's size, so the procedure works on the components where
they are, with no copy. Given to an explicit-shape or assumed-size dummy (`REAL :: V(N)`), which
needs its elements one after another, it is copied into a temporary first and copied back after
the call, unless the dummy is INTENT(IN). A vector subscript's component (`PATH(IV)%X`) and a
constant's are values, passed in a temporary and never copied back. Arrays of a type go the same
ways: whole or as a section to an assumed-shape dummy of the type by descriptor, and to an old
dummy in place when the section is contiguous, else by a copy. Allocatable arrays, automatic
arrays, assumed-shape dummies, and array-valued functions may all be of a derived type, and the
same holds for a STRUCTURE's records (`RECORD /ITEM/ RB(:)` with ALLOCATABLE RB).

**Derived types in COMMON, EQUIVALENCE, and DATA.** An object of a SEQUENCE type may be in a
common block or an EQUIVALENCE list, whose units see its components in the order written; any
other type's object may not (`%FORT-E-NOSEQUENCE`), nor may a component alone be equivalenced
(`EQUIVCOMPONENT`). An object of a type whose components are all INTEGER, LOGICAL, REAL, DOUBLE
PRECISION, COMPLEX, or CHARACTER of the default kinds shares storage with any such object, numbers
and characters together as VAX FORTRAN allows; an object of any other SEQUENCE type (one with an
INTEGER\*2 component, say) shares storage only with objects of its own type (`EQUIVTYPE`). DATA
gives a whole object a structure constructor of constants, and a component a value of its type:

```fortran
type(pair) :: origin, corners(2), edge
data origin / pair(0, 0) /, corners / 2*pair(1, 2) /
data edge%first, edge%second / 4, 5 /
```

A STRUCTURE's record stays out of DATA and EQUIVALENCE, as before.

**Default initialization** (Fortran 95; the HP Fortran manual's 3.3.1 and 3.3.2). A component
may give the value every object of its type starts with: `= constant` (an array component takes
one value for every element, or an array of its shape), and for a pointer component `=> NULL()`.
A component of a type with defaults has its type's, unless it gives its own. When an object
starts with its defaults depends on where it is: a main program's and a module's objects, and a
subprogram's SAVE'd ones, once, as initial values; a subprogram's other objects, its INTENT(OUT)
dummy arguments, and its function value at **every call**, so a local doesn't keep what the last
call left (default initialization implies no SAVE); and what ALLOCATE makes, when it makes it.
An initial value the declaration gives, `TYPE(COUNTER) :: C = COUNTER('tally', 5)`, replaces the
defaults. So

```fortran
program tally
  implicit none
  type counter
    character(len=5) :: name = 'count'
    integer :: n = 0
  end type counter
  type(counter) :: total
  integer :: i

  do i = 1, 3
    call bump(total)
  end do
  print '(1x, a, i3)', total%name, total%n

contains
  subroutine bump(c)
    type(counter), intent(inout) :: c
    type(counter) :: calls
    type(counter), save :: kept
    calls%n = calls%n + 1
    kept%n = kept%n + 1
    c%n = c%n + calls%n + kept%n
  end subroutine bump
end program tally
```

prints ` count  9`: CALLS is 1 at every call, KEPT counts to 3. An object of such a type may not
be in a common block, named in DATA, or be an assumed-size INTENT(OUT) dummy argument
(`%FORT-E-DEFAULTINIT`); a component's value between slashes, a STRUCTURE's form, is
`COMPSLASH`. A module's file carries the defaults, so a unit compiled apart gets the same. They
are compiled under `/NOF90` too. (A derived type's object may be named in SAVE, as a STRUCTURE's
record may not.)

**Derived types in I/O lists and NAMELIST groups** (9.4.2, 9.8). In a formatted,
list-directed, or internal file statement an object of a derived type is its components in
order, each an item of its own: a component of a derived type is taken apart in turn, an array
component is every element of it, and an array of a type is each element's components, element
by element. So with `T` a TAG of a CHARACTER\*4 NAME, a POINT AT, and INTEGER MARKS(3),
`WRITE (*, '(1X, A, 2F5.1, 3I3)') T` prints ` ABCD  3.0  4.0  1  2  3`, and a READ fills the
components the same way. A constructor or a function's value may be an output item. In an
unformatted statement an object is its bytes, padding included, however long. A STRUCTURE's
record stays out of formatted lists (`AGGREGATEIO`), as before.

A NAMELIST group may hold a scalar object of a derived type. Output writes each component on a
line of its own, named by its designator:

```text
 &GRP
 P%X     =   1.500000    ,
 P%Y     =  -2.000000    ,
 T%NAME  = ABCD,
 T%AT%X  =   3.000000    ,
 T%AT%Y  =   4.000000    ,
 T%MARKS =           1,           2,           3
 /
```

(Fortran 90's form, described below; a VAX FORTRAN unit's statement writes ` $GRP`, `'ABCD'`,
and ` $END`.)

Input names a component (`P%X = 9.0`, `T%AT%Y = 5.5`, `T%MARKS(2) = 7`) or a whole object or
component of a derived type, whose values go to its components in order (`P = 1.25, 2.5`,
`T%AT = , 9.0`), nulls leaving a component as it was; a value past the last component is
`FOR-F-TOOMANVAL`. An array of a derived type, or an array component of one, is an entity for
each component, every element's: `PTS%X` is each element's X, written on one line in array
element order, and input may name an element's component (`PTS(2)%X = 5.0`), a component of
every element or of a section (`PTS%Y = 3*0.5`, `PTS(1:3:2)%X = 2*9.0`), or the objects whole,
element by element (`PTS = 1.0, 2.0, 3.0`). Sections in names are described under "List-directed
and namelist I/O" below.

All of it together:

```fortran
program tour
  interface swap
    subroutine swapr(a, b)
      real, intent(inout) :: a, b
    end subroutine swapr
    subroutine swapi(i, j)
      integer, intent(inout) :: i, j
    end subroutine swapi
  end interface
  interface operator(.dist.)
    real function dist(x, y)
      real, intent(in) :: x, y
    end function dist
  end interface
  real x, y
  integer m, n

  x = 1.0
  y = 4.0
  m = 1
  n = 2
  call swap(x, y)
  call swap(m, n)
  call report('swapped', x)
  call report(value=y .dist. x, label='distance', places=1)

contains
  subroutine report(label, value, places)
    character*(*), intent(in) :: label
    real, intent(in) :: value
    integer, intent(in), optional :: places

    if (present(places)) then
      write (*, '(1x, a, f6.1, 2i3)') label, value, m, n
    else
      write (*, '(1x, a, f8.3, 2i3)') label, value, m, n
    end if
  end subroutine report
end program tour
```

with SWAPR, SWAPI, and DIST as external procedures in the same file, prints:

```text
swapped   4.000  2  1
distance   3.0  2  1
```

How a host is reached, how OPTIONAL arguments are passed, and how a generic reference is
resolved are in FORTRAN-INTERNALS.md's section 28.

#### Input and output

**Edit descriptors** (the standard's 10.5). A format may have Fortran 90's B, EN, and ES:
`Bw` and `Bw.m` edit an integer in binary as O and Z do in octal and hexadecimal; `ESw.d[Ee]` is
scientific notation, one digit before the point, and `ENw.d[Ee]` engineering notation, an
exponent that is a multiple of 3 and one to three digits before the point, both ignoring the
scale factor and reading as F does. G edits an INTEGER, LOGICAL, or CHARACTER item as Iw, Lw, or
Aw, `d` not used, as well as a REAL. `r/` ends `r` records. So

```fortran
write (*, '(1x, es10.3, en12.3, b8.8)') 12345.6, 12345.6, 37
write (*, '(1x, "|", g6.1, "|", g3.1, "|", g8.1, "|")') 42, .true., 'ABC'
```

prints

```text
 1.235E+04  12.346E+0300100101
|    42|  T|     ABC|
```

Fortran 95's zero widths, `I0`, `B0`, `O0`, `Z0`, and `F0.d` (and `I0.m`'s forms), write
a value in the fewest columns that hold it: no blanks, and never asterisks. `F0.d` leaves out
the 0 before the point unless it is the only digit, as gfortran does:

```fortran
print '(1x, "[", i0, "] [", z0, "] [", i0.4, "] [", f0.3, "] [", f0.2, "]")', -7, 255, 5, -0.5, 3.14159
```

prints

```text
[-7] [FF] [0005] [-.500] [3.14]
```

`I0.0` of zero is one blank. A value the record's room can't hold makes the record too long,
`%FOR-F-OUTSTAOVE`, as any field past its end does. One difference from gfortran: a negative
value that shows only zeros has no minus sign (`F0.2` of -0.001 is `.00`, gfortran's `-.00`), the
rule every F field here keeps from VMS's FORRTL. In a VAX FORTRAN unit a zero width is still a
field of no columns, which no value fits: nothing is written there, and the statement fails with
`%FOR-E-OUTCONERR` after its record, as VMS's FORRTL does.

These, and quotation marks around a format's text, are read in a `/F90` unit's FORMAT
statements and in its statements' formats, constant or held in a variable (which FTNRTL reads
when the program runs). A VAX FORTRAN unit's run-time format refuses them, as VMS's FORRTL
does, and an old program's FORMAT statements are read as before. A `/F90` unit's statements
also take the standard's BLANK='NULL' for an internal file and a unit no OPEN described, so a
blank in a number read there is nothing (`'12 3'` by I5 is 123, and 12030 after BZ), where VAX
FORTRAN's default, which its statements keep, is ZERO. How FTNRTL tells the two kinds of
statement apart, and how a nonadvancing record (below) is kept, are in FORTRAN-INTERNALS.md's
section 34.

**OPEN and INQUIRE's new specifiers** (the standard's 9.3.4 and 9.6). OPEN takes
`ACTION=` (`'READ'`, `'WRITE'`, or `'READWRITE'`, the default), `POSITION=` (`'ASIS'`, the
default, `'REWIND'`, or `'APPEND'`), `DELIM=` (`'APOSTROPHE'`, `'QUOTE'`, or `'NONE'`, the
default), `PAD=` (`'YES'`, the default, or `'NO'`), and `STATUS='REPLACE'`, each a constant
checked when compiling or a value FTNRTL checks when the program runs. `ACTION='READ'` is
READONLY's access, but CLOSE may still delete the file; a WRITE of such a unit is
`FOR-F-WRIREAFIL` (47), and a READ of an `ACTION='WRITE'` unit `FOR-F-REAWRIFIL`, "read from a
file opened ACTION='WRITE'", govax's own, FOR number 306. `POSITION='APPEND'` is DEC's
`ACCESS='APPEND'` for a sequential unit, and is only for sequential access; `DELIM=` and `PAD=`
only for a formatted file; reading only can't make a file or append to one (each
`%FORT-E-OPENCONFLICT`, or `FOR-F-INCOPECLO` when the program runs). `STATUS='REPLACE'` needs
`FILE=` (`%FORT-E-NEEDFILE`): the file's highest version, if there is one, is deleted, and a new
file made with its name, which takes the version deleted when that was the highest. An OPEN of
a connected unit's own file may change `DELIM=` and `PAD=`, as it may `BLANK=`. `PAD=` is
formatted input's, and `DELIM=` list-directed and namelist output's (both below).

INQUIRE answers `ACTION=`, `POSITION=`, `READ=`, `WRITE=`, `READWRITE=`, `DELIM=`, and `PAD=` as
the HP Fortran manual's 12.5 does: for a unit with no file, `ACTION=`, `POSITION=`, and `DELIM=`
are `'UNDEFINED'`, `READ=`, `WRITE=`, and `READWRITE=` `'UNKNOWN'`, and `PAD=` `'YES'`;
`DELIM=` is `'UNDEFINED'` for an unformatted unit and `POSITION=` for a direct or keyed one.
`POSITION=` is where the OPEN put the file, or `'REWIND'` after a REWIND statement.
`INQUIRE (IOLENGTH=N) list` gives `N` the length an unformatted record of the list's items
would have, in RECL='s units for an unformatted file, longwords, rounded up: so with `X` a
REAL and `C` a CHARACTER\*8 array of 20, `INQUIRE (IOLENGTH=N) X, C` gives 41, a RECL= for
`OPEN (..., ACCESS='DIRECT', FORM='UNFORMATTED', RECL=N)`. The compiler adds up the items'
bytes, with no call: a section's, an allocatable array's, or a passed-length dummy's when
the program runs, and nothing in the list is evaluated but what says how long it is.

**Nonadvancing I/O** (the standard's 9.2.1.3, 9.4.1.7 to 9.4.1.9, and 10.6.1.1). A formatted
sequential READ or WRITE with a format of its own, on a unit rather than an internal file, may
say `ADVANCE='NO'`: it ends without ending its record, and the next formatted statement on the
unit going the same way, advancing or not, goes on with it. Any other statement may not
(`%FORT-E-ADVANCEFORM`). `ADVANCE=` may be any CHARACTER value, `'YES'` or `'NO'` in either
case: a constant is checked when compiling, and another value when the program runs, anything
else then being `FOR-F-BADADVANCE`, "ADVANCE= value is neither YES nor NO", FOR number 308. Where
a statement starts in a record is its left tab limit, from which T counts columns and past which
TL goes no further back, so

```fortran
write (*, '(A)', advance='NO') ' abc'
write (*, '(A)', advance='no') 'def'
write (*, '(A)') 'ghi'
write (*, '(1X, A)', advance='NO') 'abc'
write (*, '(T2, A)') 'X'
```

prints

```text
abcdefghi
abc X
```

A record left open is ended, written if it was being written and passed if it was being read,
by any other statement on its unit (a list-directed one too), and by CLOSE, REWIND, BACKSPACE,
ENDFILE, and the image's end. A READ at the terminal first writes each record left open at the
terminal as a prompt, as the `$` edit descriptor does, so

```fortran
write (*, '(A)', advance='NO') ' Your name? '
read (*, '(A)') name
```

asks before it waits; what the program writes after it starts a new record.

On input, `SIZE=n` gives `n` the characters the statement's data edit descriptors took from the
record, and a field that runs past the record's end, with no comma ending it first, is the end
of record: the item is edited from the field padded with blanks, the statement ends, and the
record is done. `EOR=label` goes to the label then, `IOSTAT=` is `-2` (an end of file is `-1`),
and with neither the image ends with `FOR-F-EORDURREA`, "end-of-record during read", FOR number
307. `SIZE=` and `EOR=` are only for a READ with `ADVANCE=` (`%FORT-E-ADVANCENEEDED`), and
neither, nor `END=`, for a WRITE. A nonadvancing statement on a unit with keyed access is
`FOR-F-NONADVUNIT` (309).

`PAD=`'s padding is Fortran 90's for its statements: a field an advancing READ of a `/F90` unit
finds cut short by the record's end is padded with blanks to its width, which BZ makes zeros,
so `'123'` read by `(BZ, I5)` is 12300, where a VAX FORTRAN statement reads 123, as VMS's does.
On a `PAD='NO'` unit such a field is an error, `FOR-F-RECTOOSHO` (310), and a nonadvancing READ's
end of record pads nothing but what A always pads.

**List-directed and namelist I/O** (the standard's 10.8 and 10.9). A `/F90` unit's list-directed
READ takes a character value between quotation marks as well as apostrophes (`"say ""hi"""`),
or undelimited, ended by a blank, a comma, a slash, or the record's end, apostrophes and all
(`ISN'T_BOB'S`); a VAX FORTRAN unit's still takes only apostrophes, as VMS's does. List-directed
output to a unit opened with `DELIM='APOSTROPHE'` or `DELIM='QUOTE'` delimits its character
values, doubling the delimiter inside them, so that a READ \* takes them back:

```fortran
open (10, file='LIST.DAT', delim='APOSTROPHE')
write (10, *) 'it''s', 7, 'ab'
```

writes ` 'it''s'           7 'ab'`. A delimited value longer than what is left of a record goes
on in the next record's first column, without the blank that starts the others; without
`DELIM=`, with `'NONE'`, and on an internal file, character values are written as they are.

A `/F90` unit's namelist output is Fortran 90's: ` &GRP`, each name and its values, and ` /`,
its character values undelimited unless the unit says `DELIM=` (such a value can't be read back
by a NAMELIST READ, as the HP Fortran manual warns). Its namelist input reads every column, with
no carriage control, finds the group at the first character of a record that isn't a blank (`&`
or `$` and the group's name, so `&GRP` in column 1, as other compilers write it), ends at a slash
as well as at `$` or `&`, and takes character values between quotation marks too. A `!` outside
a character value starts a comment, Fortran 95's, which runs to the record's end:

```text
! the options
&GRP I=5, NM="a/b", ! the name
 X=2.5 /
```

A VAX FORTRAN unit's namelist statements read and write VMS's ` $GRP` ... ` $END`, with
apostrophes around text as before, but for `DELIM='QUOTE'` (quotation marks) and
`DELIM='NONE'` (none).

A `/F90` unit's namelist input takes sections in names, with or without a stride, their elements
in array element order: `X(3:4) = 2*1.5`, `K(2:6:2) = 7, 8, 9`, `K(5:1:-2) = 1, 2, 3`,
`M(2,:) = 3*6`, and `C(1:3:2)(2:3) = 'XY', 'ZW'` (a substring of each element). A name of one
element, every subscript given, keeps VMS's rule: its values go to that element and the ones
after it in its array, so `K(5) = 1, 2` sets K(5) and K(6), and `VS(1)%V(2) = 2*4` V(2) and V(3)
of VS(1); but `VS%V(1) = 5, 6` is a section, every element's V(1). A section out of bounds or
with a stride of 0 is `FOR-F-INVREFVAR`, and an empty one takes no value. A VAX FORTRAN unit's
name can't have a section, as VMS's can't.

#### Dynamic arrays

**Allocatable arrays** (the standard's 5.1.2.4.3, 5.2.6, and 6.3). An array declared
ALLOCATABLE, with a colon for each of its dimensions, has a rank and nothing more until
ALLOCATE gives it bounds, which may be any INTEGER values the program computes;
DEALLOCATE gives its memory back, and ALLOCATED says which it is now. Allocated, it is an
array like any other, by elements, whole, or in sections, and SIZE, LBOUND, UBOUND, and
SHAPE answer for the bounds it was given:

```fortran
program grid
  real, allocatable :: g(:, :)
  integer :: rows, cols, i
  rows = 3
  cols = 4
  allocate (g(rows, 0:cols-1))
  do i = 1, rows
    g(i, :) = i * 10.0
  end do
  g(:, 0) = 0.0
  print '(1x, 4f6.1)', (g(i, :), i = 1, rows)
  print *, allocated(g), shape(g), lbound(g, 2)
  deallocate (g)
  print *, allocated(g)
end program grid
```

prints

```text
   0.0  10.0  10.0  10.0
   0.0  20.0  20.0  20.0
   0.0  30.0  30.0  30.0
T           3           4           0
F
```

An upper bound below its lower gives a dimension no elements, an array that is still
allocated. The ALLOCATABLE statement gives the attribute too (`ALLOCATABLE :: G(:, :)`),
and the colons may come from DIMENSION. An allocatable array can't be a dummy argument or
a function's value (`ALLOCDUMMY`), nor be in COMMON, EQUIVALENCE, DATA, or a NAMELIST
group (`ALLOCATTR`); colons on any other array are `DEFERREDNOTALLOC`. A bound in
ALLOCATE may not use an array the same statement allocates (`ALLOCSELF`).

The array is its descriptor, class NCA, which FTNRTL's `FTN$ALLOCATE` fills in with
memory from LIB$GET_VM (FORTRAN-INTERNALS.md will describe it). Allocating an array that
is allocated is `%FOR-F-ALREADYALLOC`, deallocating one that isn't `%FOR-F-NOTALLOC`
(govax's own conditions, FOR numbers 301 and 302), and running out of memory VAX
FORTRAN's `%FOR-F-INSVIRMEM` (also an array past 2,147,483,647 bytes); each is severe,
ending the program. With `STAT=`, naming an INTEGER variable or array element, the
statement goes on instead: it stores 0 when every object worked, and otherwise the FOR
number of the first failure (301, 302, or 41), leaving that object and those after it as
they were:

```fortran
  allocate (a(n), b(n), stat=ist)
  if (ist /= 0) then
    print *, 'no room:', ist, allocated(a), allocated(b)
  end if
```

A subprogram's own allocatable arrays that aren't saved (by SAVE, with their names or with
none, or STATIC) are deallocated, if allocated, at each of its returns: RETURN, END, an
alternate return (its number computed first), whichever entry point it was called by. So
each call finds them unallocated, and a recursive procedure's levels each have their own.
A main program's last as long as it does, a SAVE'd one keeps its elements from call to
call, and a host's array that an internal procedure allocates is the host's, freed at the
host's return. A routine left by an unwind (a condition handler's `SYS$UNWIND`, or
`LIB$SIG_TO_RET`) runs none of that code, so each entry point also marks the arrays
unallocated: the unwound call's memory is lost, but the next call allocates them again
without `%FOR-F-ALREADYALLOC`.

**Automatic arrays** (the standard's 5.1.2.4.1 and 7.1.6.2). A subprogram's own array may
have bounds that aren't constants, computed each time it is entered from its dummy
arguments, variables in common blocks, a host's variables, and the inquiry functions SIZE,
LBOUND, UBOUND, and LEN of those, with MAX, MIN, MOD, ABS, INT, NINT, DIM, and SIGN. Its
elements are made on the stack then and given back at the return, so each call, and each
level of a recursion, has its own:

```fortran
program smooth3
  real :: x(5) = (/ 1.0, 4.0, 9.0, 16.0, 25.0 /)
  call smooth(x, 5)
  print '(1x, 5f6.2)', x
end program smooth3

subroutine smooth(a, n)
  integer :: n
  real :: a(n)
  real :: w(0:size(a) + 1)
  w(1:n) = a
  w(0) = a(1)
  w(n + 1) = a(n)
  a = (w(0:n-1) + w(1:n) + w(2:n+1)) / 3.0
end subroutine smooth
```

prints

```text
  2.00  4.67  9.67 16.67 22.00
```

An upper bound below the lower gives a dimension no elements. The inquiry functions may
be used in an adjustable array's bounds too (`REAL B(SIZE(A))` for a dummy `B`). An automatic array can't be in COMMON, EQUIVALENCE, DATA, or a NAMELIST group, nor
be named by SAVE or STATIC (`AUTOATTR`); a SAVE with no list leaves it alone. Its bounds
can't ask about another automatic or allocatable array (`BOUNDREF`), and a main program's
arrays must still have constant bounds (`ADJNOTDUMMY`). Under ENTRY, each entry point makes
the automatic arrays whose bounds use only its own dummy arguments. The storage is the
user stack's (2 MB with paging off), and an array too large for it ends the program as a
runaway recursion does, with no message.

**CHARACTER lengths that aren't constant** (the standard's 5.1.1.5). A length, written
`CHARACTER(LEN=N)` or `CHARACTER*(N)`, may be made of what an automatic array's bounds
may be, and is computed in the same way, each time the subprogram is entered; it doesn't
change if `N` does later, and one less than 0 is 0. A dummy argument with such a length is
the first `N` characters of its actual argument (which must have at least that many), and
`LEN` of it is `N`; the subprogram's own names with one are automatic objects, made on the
stack as automatic arrays are, alone or as arrays of either kind of bounds:

```fortran
subroutine frame(title, n)
  character(len=*) :: title
  integer :: n
  character(len=len(title) + 2*n) :: line
  character(len=n) :: pads(2)
  pads = '*'
  line = pads(1) // title // pads(2)
  print '(1x, 3a)', '[', line, ']'
end subroutine frame
```

prints `[*  RESULTS*  ]` for `call frame('RESULTS', 3)`: each pad is three characters, its
first an asterisk. Such a name is passed to another routine by a descriptor of its length, so a
passed-length dummy (`CHARACTER*(*)`) gets `N`. It can't be in COMMON, EQUIVALENCE, DATA,
or a NAMELIST group, nor be named by SAVE or STATIC (`AUTOLENATTR`), and a main program's
names must have constant lengths (`LENNOTDUMMY`). `LEN` of a whole array or a section is its
elements' length. Such names stand in array expressions as any CHARACTER array does: an
assignment through a temporary, `MERGE`, a concatenation (each element's built in a dynamic
string, freed at once), and a CHARACTER function's value (called once, before the
statement's loops). A function's value may have such a length too (below,
"Array-valued functions").

**Assumed-shape dummy arguments** (the standard's 5.1.2.4.2 and 12.4.1.1). A dummy array
declared with a colon for each dimension, `A(:, :)`, takes its shape from its actual
argument: a whole array of any kind, or a section, with any steps, backward too. Its lower
bounds are its own, 1 or as declared (`A(0:, :)`, a constant or a specification
expression of the routine's dummies), never the actual's, and its upper bounds follow from
the actual's extents. Changing an element changes the caller's:

```fortran
program scale
  real :: x(3, 4)
  integer :: i, j
  do j = 1, 4
    do i = 1, 3
      x(i, j) = 10 * i + j
    end do
  end do
  call halve(x(1:3:2, 4:1:-2))
  print '(1x, 4f6.1)', (x(i, :), i = 1, 3)
contains
  subroutine halve(a)
    real :: a(0:, :)
    print '(1x, a, 4i3)', 'bounds:', lbound(a), ubound(a)
    a = a / 2.0
  end subroutine halve
end program scale
```

prints

```text
bounds:  0  1  1  2
  11.0   6.0  13.0   7.0
  21.0  22.0  23.0  24.0
  31.0  16.0  33.0  17.0
```

The actual argument goes by a class NCA descriptor (the OpenVMS Calling Standard's 5.7),
whose strides in bytes say where each element is, so the caller must know the dummy is
assumed-shape: a procedure with one can be referenced only through an explicit interface,
its own as an internal procedure, an interface block's, or a recursive procedure's own
(`EXPLICITREQ` for a procedure of the same file without one). The actual must be an array
of the dummy's rank (`ARGRANK`; an element won't do), not an assumed-size array
(`NOSHAPE`), and of the dummy's CHARACTER length where both are known (`ARGLENGTH`); a
`CHARACTER(LEN=*)` one takes the actual's. A substring of each element, `C(2:4)(2:3)`, is
described where it is too. Any other array value, an expression (`A * 2.0`, `SQRT(A)`, a
constructor), a section with a vector subscript (`A(IV)`), or an array in parentheses
(`(A)`), is computed into a temporary of the calling statement's, on the stack or past 64
KB the heap, and that is passed; nothing is copied back, so such a dummy mustn't be
changed (INTENT(OUT) or INTENT(INOUT) draws `NOTDEFINABLE`). A generic name chooses a
specific with an assumed-shape dummy for any of these. A MACRO caller builds the descriptor
itself, class NCA, or class A, whose multipliers the entry turns into strides: each entry
point copies it, with the dummy's own bounds, into a descriptor of the routine's, and under
`/CHECK=BOUNDS` refuses anything else, or a descriptor of another rank, with
`%FOR-F-BADARRDESC`. Inside, an assumed-shape array is used as any other: by element, whole, by
section, with SIZE, LBOUND, UBOUND, SHAPE, and the reductions, and passed on to another
assumed-shape dummy whole or as a section; an I/O list takes it as one item, by its descriptor.
An OPTIONAL one may be left out, and passed on to another OPTIONAL dummy is left out there
too (so is an OPTIONAL explicit-shape one); an ENTRY may have one. Not there yet: a
CHARACTER array expression whose length is known only when the program runs and isn't made
of variables, arrays, and concatenations of them, as such an argument. Under `/DEBUG` the
debugger reads such a dummy through its descriptor ([section 14.10](#1410-debugging-a-compiled-program)).

**Sections and expressions to other dummies.** A dummy that isn't assumed-shape, an
explicit-shape or assumed-size array, or any dummy of a routine with no interface, takes
the address of its actual's first element and finds the rest one after another (sequence
association), as every FORTRAN-77 array dummy does. A section or an array expression may
be passed to one:

```fortran
      CALL TOTAL(A(:, J), N, T)       ! a column: passed where it is
      CALL TOTAL(A(J, :), M, T)       ! a row: through a temporary
      CALL TOTAL(A(:, 1) * 2.0, N, T) ! an expression: through a temporary
```

A section whose elements are already one after another (the whole of each dimension up to
one taken by a step of 1, then single subscripts: `A(:, J)`, `A(2:5, J)`) is passed where it
is. Any other is copied into a temporary of the calling statement's (on the stack, or past
64 KB the heap), which is passed, and copied back when the call returns, unless the dummy
is `INTENT(IN)`; a function reference's copy back is done before the rest of its
statement. An expression, a section with a vector subscript, or an array in parentheses
is copied in only, as for an assumed-shape dummy. An assumed-shape array, or a section of
one, is tested when the program runs: if its strides say its elements are one after
another after all, it is passed where it is, else through a temporary. A CHARACTER one
goes by a class A descriptor of whichever is passed. An assumed-shape array may be a
run-time format, an internal file, or ENCODE's or DECODE's buffer the same way, copied back
after a WRITE or ENCODE. Not there yet: a section, an expression, or an assumed-shape array
given to `%REF`, `%DESCR`, `%LOC`, or a system subroutine (DATE, IDATE, ...).

**Array-valued functions** (the standard's 12.5.2.2 and 12.3.1.1). A function's value may
be an array: its name (or its `RESULT` variable) given dimensions, in its type statement,
a `DIMENSION` statement, or with `DIMENSION=`. Inside the function the value is an array
like any other, assigned whole or an element at a time; a function whose value has no
`RESULT` variable can't name itself to recurse, since `F(N - 1)` is then an element:

```fortran
function cross(a, b)
  real :: a(3), b(3), cross(3)
  cross(1) = a(2) * b(3) - a(3) * b(2)
  cross(2) = a(3) * b(1) - a(1) * b(3)
  cross(3) = a(1) * b(2) - a(2) * b(1)
end function
```

A caller must know the value is an array, so a reference needs an explicit interface: an
interface body, as for `CROSS` here, or the function being internal, or a recursive
function's reference to itself; one of the file's functions referenced without one is
`EXPLICITVALUE`, and an interface body that gives its value another rank or extent
`INTERFACEDIFF`. Its value is then an array expression of that shape: assigned (even to the
function's own argument, `Z = UNIT(Z)`), in an elemental operation, a reduction, `MATMUL`,
a WHERE mask, an output list, or an actual argument of any kind of dummy. Each reference is
called once, before its statement's loops, its value into a temporary of the calling
statement's whose address the call passes as a hidden first argument, as a `REAL*16`
function's place is passed (a class A descriptor of it for a CHARACTER value). A CHARACTER
value's length must be known (`STARARRAY` for `CHARACTER*(*)`).

A value's bounds may be specification expressions, as an automatic array's are (above):
the function's dummies, `SIZE` of an assumed-shape one, its common blocks, its host's
variables. Only the function can work them out, so it makes the value itself:

```fortran
program ramps
  interface
    function ramp(n)
      integer :: n
      real :: ramp(n)
    end function
  end interface
  print '(1x, 5f5.1)', ramp(3), sum(ramp(4))
  print '(1x, i3)', size(ramp(0))
end program ramps

function ramp(n)
  integer :: n, i
  real :: ramp(n)
  ramp = (/ (real(i), i = 1, n) /)
end function
```

prints

```text
  1.0  2.0  3.0 10.0
  0
```

The hidden first argument is then a class NCA descriptor of the caller's, its `POINTER` 0,
and the function, as it is entered, computes the bounds, takes the storage from the heap
(FTNRTL's `FTN$GET_TEMP`, at least 8 bytes, so that a value of no elements has an address
too), and fills the descriptor in: `POINTER`, `ARSIZE`, `A0`, the strides, and the bounds,
the elements one after another. The caller reads the value through it and gives the storage
back with `FTN$DEALLOCATE` at the end of the statement, which calls the function once
however the value is used; a value passed to an assumed-shape dummy goes by that descriptor,
and to any other dummy by its `POINTER`, with no copy. A program in MACRO may call such a
function the same way and give the block back with `LIB$FREE_VM` of `ARSIZE` bytes (8 if
less). A statement left by an unwind leaves its block allocated; the next statement to use
the descriptor's cell gives it back.

A CHARACTER value's length may be a specification expression too, `CHARACTER(LEN=N*LEN(C))
REP`, scalar or array, and the function makes that value the same way. An array's element
length is its class NCA descriptor's first word. A scalar is the Calling Standard's dynamic
text: the caller passes a class D descriptor, the function gets the string with
`LIB$SGET1_DD`, and the caller gives it back with `LIB$SFREE1_DD` at the end of the
statement. `LEN` of such a reference calls the function.

A function whose value is an array, or one it makes, may have ENTRY statements. Every entry
point's value is then the function's own variable, so each must be declared alike: the same
rank, extents, bounds as written, and length (`ENTRYVALUE` otherwise). And an entry point must
have every dummy argument the value's bounds or length use, or it couldn't make the value
(`ENTRYMAKE`):

```fortran
function up(n, k)
  integer :: n, k, i
  real :: up(n), down(n)
  entry down(k, n)
  do i = 1, n
    up(i) = k * i
  end do
end function
```

#### Modules

**Modules** (the standard's 11.3). A `MODULE` holds data, types, constants, interfaces, and
procedures for the units that `USE` it. Its specification part may hold declarations, types,
interface blocks, PARAMETERs, COMMON, EQUIVALENCE, DATA, NAMELIST, SAVE, IMPLICIT, USE, and
PUBLIC and PRIVATE, but no executable statement, statement function, ENTRY, FORMAT, or automatic
object (`%FORT-E-MODSTMT` for a statement, a message of its own for the rest); after `CONTAINS` come its *module procedures*, which see the
module's names as an internal procedure sees its host's, and may have internal procedures of
their own:

```fortran
module shapes
  implicit none
  private
  public :: point, origin, moves, shift, dist
  type point
    real :: x, y
  end type point
  type(point), parameter :: origin = point(0.0, 0.0)
  integer :: moves = 0
  real :: scale = 1.0
  interface shift
    module procedure shift_both, shift_x
  end interface
contains
  function shift_both(p, dx, dy)
    type(point), intent(in) :: p
    real, intent(in) :: dx, dy
    type(point) :: shift_both
    moves = moves + 1
    shift_both = point(p%x + scale*dx, p%y + scale*dy)
  end function shift_both
  function shift_x(p, dx)
    type(point), intent(in) :: p
    real, intent(in) :: dx
    type(point) :: shift_x
    shift_x = shift_both(p, dx, 0.0)
  end function shift_x
  real function dist(p, q)
    type(point), intent(in) :: p, q
    dist = sqrt((p%x - q%x)**2 + (p%y - q%y)**2)
  end function dist
end module shapes

program tour
  use shapes, only: point, origin, shift, steps => moves, dist
  type(point) :: p
  p = shift(shift(origin, 3.0, 1.0), 1.0)
  print '(1x, 3f6.2, i3)', p, dist(p, origin), steps
end program tour
```

prints

```text
  4.00  1.00  4.12  2
```

A module's variables keep their values for the whole run, with or without SAVE, and under
`/RECURSIVE` too: they are a program section of their own, `$MOD$SHAPES`, laid out and
initialized as a common block is, which every user's object contributes to. A module procedure
is a global routine named `MODULE.PROCEDURE` (`SHAPES.DIST`), so it never meets an external
routine or another module's procedure of the same name; a program in MACRO may call it by that
name. A name past MACRO's 31 characters is shortened to its first 22, `$`, and 8 hexadecimal
digits made from the whole name, the same in the module and every user; the listing gives both.

**USE.** `USE SHAPES` gives a unit every public entity of the module; `USE SHAPES, R => RADIUS`
gives them all with RADIUS called R here; `USE SHAPES, ONLY: POINT, STEPS => MOVES` gives only
those listed, by a name, a rename, or a generic name, `OPERATOR(op)`, or `ASSIGNMENT(=)`.
Several USEs of one module in a unit are joined: one without ONLY gives everything. USE statements
come first in a unit, before IMPLICIT; IMPLICIT doesn't come with a module. A name a USE gives
is the unit's own: it hides a host's name of the same spelling, and the unit may not declare it
again (no type statement, DIMENSION, DATA, or SAVE of it, `%FORT-E-USEATTR`; no COMMON or
EQUIVALENCE, `%FORT-E-USECOMMON`), though it may put it in a NAMELIST group. A module may use
other modules and pass on what they give it; a unit may use a module in a main program, a
subprogram, a module procedure, an internal procedure, or an interface body, which is how an
interface body reaches a module's types. A module may not use itself, directly or through
others (`%FORT-E-MODCYCLE`), and in one file a module comes before its users
(`%FORT-E-MODLATER`).

**One name from two modules.** Two USEs may give one local name. If both reach the same entity
(module M passes on J's X, and the unit uses both J and M), it is one name. If they reach
different entities, the unit may still compile, as long as it never uses the name:

```text
%FORT-E-USEAMBIG, N can't be referenced here: the modules A and B each give an entity of that name
  at line 10 of DUA1:[WORK]AMB.F90;1
    print *, n
  -----------^
```

A rename or an ONLY list settles it. Generic names are different: generic names (or operators)
of one name from several modules become one generic name, whose specific procedures must all be
told apart by their arguments in the unit that joins them (`%FORT-E-GENERICAMBIG` at the USE).

**PUBLIC and PRIVATE** (5.1.2.2, 5.2.3, 4.4.1), only in a module. Every name of a module is
public unless the module says `PRIVATE` alone, which makes its default private; then
`PUBLIC :: list` and `PRIVATE :: list` (or the attributes, `REAL, PRIVATE :: SCALE`) set names
one by one, a generic name or `OPERATOR(op)` among them, and a name the module itself has from
another module, which it then passes on or keeps to itself. A private name is the module's and
its procedures' alone (`%FORT-E-ONLYPUBLIC` for one in a user's ONLY list). A private specific
procedure of a public generic name is still called through the generic name, as `SHIFT_BOTH`
is above. A public entity may not be of a private type, nor a public module procedure have an
argument or value of one (`ACCESSTYPE`, `ACCESSPROC`). `TYPE, PRIVATE :: T` makes a type
private; a `PRIVATE` statement inside a public type's definition makes its components private:
users may declare, assign, and pass its objects, but not name a component or use its
constructor (`%FORT-E-COMPPRIVATE`).

**Generic names and operators from modules.** An `INTERFACE name`, `INTERFACE OPERATOR(op)`, or
`INTERFACE ASSIGNMENT(=)` block in a module names its module procedures with
`MODULE PROCEDURE`; a user may do the same for module procedures it uses, to make generic names
of its own. Interface bodies in a module describe external procedures, as anywhere else.

**Module files and separate compilation.** Compiling a module writes its *module file*, `NAME.F90$MOD`, a Fortran text of what its users may reach,
in the default directory (where the MACRO file goes) or in the one `/MODULE=directory` names;
a module file that would come out no different is left as it is, so its date (or on a volume
its version) says when the module last changed for its users. No module file is written by a
compilation with an error; one is with `/NOMACRO`. A `USE` finds a module earlier in the same
compilation, or else its module file: in the `/MODULE` directory (or the default directory),
then the first source's directory, then each directory of `/MODULE_PATH=(directory,...)` or,
without it, each translation of the logical name `FORT$MODULES`; on the host a file's name is
tried in the case of the source's type, then the other; and last, govax's definition modules
(below). A module is compiled before its users, and `%FORT-E-MODNOTFOUND` names every file it
looked for:

```text
$ FORTRAN SHAPES
$ FORTRAN/MODULE_PATH=([LIB]) PROG
$ MACRO SHAPES
$ MACRO PROG
$ LINK PROG,SHAPES
```

**Definition modules to USE.** Each of govax's definition modules
([section 14.4](#144-source-lines)'s table) is also a module, named `STARLET_` and the
definition module's name without its `$`: `USE STARLET_SSDEF` gives what `INCLUDE '($SSDEF)'`
does, and ONLY and renames work as for any module. No file holds them: when no directory has a
module file of the name, the compiler makes the module's text from the definition module. They
have no object to link.

```fortran
program now
  use starlet_ssdef
  use starlet_syssrvnam, only: sys$gettim
  integer :: status, time(2)
  status = sys$gettim(time)
  if (status /= ss$_normal) call lib$signal(%val(status))
end program now
```

A module's external procedures are among what its users reach, those with only an `EXTERNAL`
statement or attribute (`INTEGER, EXTERNAL :: TWICE`) as well as those with interface bodies.

A user's object refers to the module's *stamp*, a global symbol `$MOD$NAME.nnnnnnnn` of its
module file's digest, which the module's object defines when it has variables or procedures.
Linked with the object of a module since compiled from a changed source, the user's old object
is LINK's undefined symbol, naming the stamp: compile the user again. A module and its users
must agree on `/G_FLOATING` when the module has a REAL\*8 or COMPLEX\*16 entity
(`%FORT-E-MODFORMAT`).

In a listing a module has a storage map of its variables, each in the module's section
`$MOD$NAME` as a common block's are, and a module procedure's map and cross reference are
headed `MODULE.PROCEDURE`, with a line naming its global name if that had to be shortened
(MACRO's names have 31 characters). A user's map and cross reference say where each
use-associated name came from, and its cross reference has a row for each module its `USE`
statements name. A name a `USE` of a whole module gave, and the unit never mentions, has no
row, as a text library's name doesn't; one an `ONLY` list or a rename names has one:

```text
module shapes
  integer :: radius = 2
  real :: areas(3), spare
end module shapes
program prog
  use shapes, r => radius
  integer :: i
  do i = 1, 3
    areas(i) = 3.14159 * r * i
  end do
  print *, areas
end program prog
```

```text
Storage map for PROG, the main program
  R      INTEGER   $MOD$SHAPES+0  PROG.R      from SHAPES as RADIUS
  AREAS  REAL (3)  $MOD$SHAPES+4  PROG.AREAS  from SHAPES
  I      INTEGER   $LOCAL+0       PROG.I
  R7 is $H1: a value computed before a loop
  R6 is $R1: I, during a loop

Cross reference for PROG                    (D defined, A assigned, a blank is used)
  AREAS    REAL array from SHAPES         6D  9A  11
  I        INTEGER                        7D  8A  9
  R        INTEGER from SHAPES as RADIUS  6D  9
  SHAPES   module                         6
```

`SPARE` has no row: `PROG` never mentions it.

A name a module passes on from another says that too (`from SHAPES, defined in GEOM`).
`/WARNINGS=UNUSED` doesn't report a module's public names, which are its users', nor what a
`USE` of a whole module gave; it does report a name an `ONLY` list or rename asked for and
nothing uses.

The rest of Fortran 90's procedures are in the listing too. A generic name is `generic`,
and `OPERATOR(.PLUS.)` and `ASSIGNMENT(=)` are rows of their own (`operator`,
`assignment`), defined by their `INTERFACE` statements, or by a `USE` (`from SHAPES`), and
used wherever an operation or an assignment calls one of their procedures. That call is the
operator's use, not the procedure's: a specific procedure that a unit reaches only through
a generic name or an operator has no row there. A module procedure, like an internal one,
is defined in its host's cross reference on its `FUNCTION` or `SUBROUTINE` line. Each
name's attributes follow its type, in the map and the cross reference (`REAL, ALLOCATABLE
(:)`, `REAL array, INTENT(IN), OPTIONAL`), and the map gives the address of an allocatable
array, an automatic array, or an array pointer as `descriptor at $LOCAL+24`, since what is
stored there is the descriptor and not the elements. An internal or module procedure's
cross reference lists the names it uses from its host, marked `from PROBE` the way a
`USE`'s names are marked `from SHAPES`:

```text
Cross reference for PROBE.SHOW              (D defined, A assigned, a blank is used)
  I      INTEGER from PROBE                64A
  LINE   INTEGER from PROBE                65A  65   67
  W      REAL array, INTENT(IN), OPTIONAL  62D  63D  64   67
  SIZE   intrinsic                         63
```

The host's own cross reference also includes those lines, because they mention its names.

#### Pointers

**Pointers** (the standard's 5.1.2.7, 5.1.2.8, 6.3.2, 7.5.2, and 13.13.13). A variable with
the POINTER attribute holds not a value but where one is: it *points at* a variable, its
*target*, and wherever a value or a variable is wanted (in an expression, on the left of
`=`, in an I/O list, as an internal file, or as an actual argument) it stands for that
target. `P => T` makes T the target; `NULLIFY (P)` makes P point at nothing
(*disassociated*); `ASSOCIATED(P)` says whether P points at anything, `ASSOCIATED(P, T)`
whether at T, and `ASSOCIATED(P, Q)` whether P and the pointer Q point at the same thing:

```fortran
program aim
  integer, target :: n = 1, m = 2
  integer, pointer :: p, q
  p => n
  p = 5                      ! N is 5
  q => p                     ! Q points at N too
  p => m
  q = q + p                  ! N is 7
  print *, n, m, associated (q, n), associated (q, p)
end program aim
```

prints `7 2 T F`. A target must be a variable with the TARGET attribute, an element, a
substring, or a component of one, or another pointer, whose target is taken (`NOTTARGET`
otherwise), of the pointer's type, kind, and rank, and for CHARACTER of its length when both
lengths are constants (`POINTERTYPE`); an expression or a function's value is no target
(`NOTTARGET`, `POINTERFUNC`). `=>`, NULLIFY, and ASSOCIATED take a pointer itself
(`NOTPOINTER` for anything else). A pointer may be in a module or in COMMON, may be
AUTOMATIC, VOLATILE, or SAVE'd, and may point at a record of a derived type, whose components
are then reached through it (`PP%X`); its only initial value is `NULL()`, by `=>` or DATA
(below), and it may not be in a NAMELIST group or EQUIVALENCE (`POINTERATTR`). TARGET excludes POINTER, and POINTER
excludes ALLOCATABLE.

A pointer is its target's address, a longword, or for CHARACTER a descriptor of its target's
length and address; so `P => N` is a `MOVAL`, `P = 5` a `MOVL #5,@P`, and a pointer passed
to an ordinary dummy argument passes its target, at no cost. **Every pointer starts
disassociated**: a static one's storage starts at zero, and one in a stack frame (a RECURSIVE
or AUTOMATIC unit's) is cleared each time its routine is entered. Fortran 90 leaves a
pointer's status undefined until something sets it; govax's is Fortran 95's rule, a choice,
and a program that relies on it may act differently elsewhere. A pointer whose target was a
routine's local variable becomes meaningless when that routine returns, as the standard
says, and nothing catches its use. The debugger doesn't show pointers yet, and a pointer's
row of the storage map says `INTEGER, POINTER`.

An **array pointer** is declared with a colon for each dimension, `REAL, POINTER :: V(:)`,
`INTEGER, POINTER :: Q(:, :)` (`POINTERSHAPE` for any other bound): its shape, bounds, and
elements are its target's, which may be a whole array, a section, or another array pointer:

```fortran
program rows
  integer, target :: m(3, 4)
  integer, pointer :: row(:), every(:, :)
  integer i
  m = reshape ((/ (i, i = 1, 12) /), (/ 3, 4 /))
  row => m(2, :)             ! the second row: 2 5 8 11
  every => m(:, ::2)         ! columns 1 and 3
  row = row * 10
  print *, lbound (row), ubound (row), sum (every)
  print *, m(2, :)
end program rows
```

prints `1 4 120`, then `20 50 80 110`. A pointer to a whole array, or to a whole array
component (`T%COORD`), has that array's bounds; one to a section, or to a component of an
array of records (`PATH%X`), has bounds from 1, the section's extents (the standard's
5.1.2.4.3). The target's rank must be the pointer's (`POINTERTYPE`), and a section with a
vector subscript is no target (`VECTORTARGET`). `P => P(N:1:-1)` is allowed, and reverses
P. `ASSOCIATED(P, T)` is true when P points at exactly T's elements in T's order (`P =>
A(:N)` is associated with A when N is A's upper bound), and never for a target with no
elements. An array pointer is an array everywhere else: its elements, sections, and whole
value in expressions, assignments, WHERE, and I/O lists; LBOUND, UBOUND, SIZE, and SHAPE; as
an actual argument to an assumed-shape dummy, which gets its descriptor, or to an
explicit-shape one, which gets its elements one after another (copied there and back when
they aren't). An array assignment whose two sides may meet through a pointer (`A = P`, with P
perhaps pointing into A) is computed into a temporary first.

An array pointer is a class NCA descriptor of its target, as an allocatable array is (above),
and `=>` fills it in; nothing is copied. Its target may be a section, so its elements are
found through every dimension's stride, as an assumed-shape dummy's are.

ALLOCATE of a pointer gives it a new target of its own, a scalar (`ALLOCATE (P)`, no bounds)
or an array with the bounds given (`ALLOCATE (V(0:N))`); whatever the pointer pointed at
before is left as it was, so ALLOCATE of a pointer already associated is no error (keep the
old target through another pointer, or it is lost). DEALLOCATE of a pointer gives its target
back and leaves it disassociated; the target must be one ALLOCATE made, and the whole of it.
DEALLOCATE of a disassociated pointer is `%FOR-F-NOTALLOC` (FOR number 302), and of a pointer
to anything else (a TARGET variable, an allocatable array, part of an allocated target, a
target already given back through another pointer) `%FOR-F-BADDEALLOC`, "the pointer's target
was not made by ALLOCATE, or is not the whole of it" (FOR number 304, govax's own; the
standard leaves this undefined, and most compilers don't check it). STAT= works as for
allocatable arrays. Growing an array is a matter of pointers:

```fortran
allocate (bigger(2 * n))
bigger(1:n) = v
deallocate (v)
v => bigger
```

A derived type may have **pointer components**, `INTEGER, POINTER :: P` or `TYPE(NODE),
POINTER :: NEXT` in its definition, of any type in scope, the type being defined among them:
that is how a linked list or a tree is made.

```fortran
program chain
  type node
    integer :: value
    type(node), pointer :: next
  end type node
  type(node), pointer :: head, new
  integer i
  nullify (head)
  do i = 1, 3
    allocate (new)
    new = node(i * 10, head)  ! the new node points at the old head
    head => new
  end do
  print *, head%value, head%next%value, head%next%next%value, &
           associated (head%next%next%next)
end program chain
```

prints `30 20 10 F`. A reference goes through each pointer component on its way, so
`HEAD%NEXT%VALUE` is the VALUE of the node HEAD's NEXT points at; such a component is a
pointer like any other in `=>`, NULLIFY, ASSOCIATED, ALLOCATE, and DEALLOCATE
(`ALLOCATE (HEAD%NEXT)`), and stands for its target everywhere else, an actual argument to an
ordinary dummy among them (a recursive routine walking a tree takes `T%LEFT` as its node). A
structure constructor gives a pointer component a target (a TARGET variable or a part of one,
or a pointer), never a value, so a constructor of such a type is never a constant, and
intrinsic assignment of a record copies its pointers, not their targets. No pointer component
may follow a part of a reference that has a rank: `NODES(:)%NEXT` names no array
(`POINTERRANKED`). An object of a type with a pointer component, at any depth, can't be an
item of an I/O list, in a NAMELIST group or EQUIVALENCE, or given an initial value
(`POINTERPART`); its components that aren't pointers can. A pointer component is laid out as a
pointer variable is, on a longword boundary in a naturally aligned type, and the storage map
shows it `TYPE(NODE), POINTER`.

Pointer components start disassociated too: storage ALLOCATE makes for a type with pointers in
it (a pointer's target, or an allocatable array's elements) is cleared, and so are the
pointers of records in a stack frame, and of an automatic array's, at each entry. Fortran 90
and 95 leave them undefined, and gfortran doesn't clear them, so a program that relies on it
may not be portable as they are unique to govax Fortran.

A pointer component may be an **array pointer**, its shape deferred, `INTEGER, POINTER ::
V(:)` or `TYPE(NODE), POINTER :: KIDS(:)` (a tree whose nodes point at an array of their
children). It is an array pointer in every way a named one is: `H%V => A(2:9:3)`, `H%V(I)`,
`H%V(1:3)`, `SUM (H%V)`, `SIZE (H%V)` and the other inquiries, `ALLOCATE (H%V(0:N))` (the
bounds in the reference's list), DEALLOCATE, NULLIFY, ASSOCIATED, and `H%V` as an actual
argument to an assumed-shape or an explicit-shape dummy. `T%KIDS(2)%KEY` is a field of one
record it points at, and `T%KIDS%KEY` the array of every one's. Its storage in the record is
its descriptor, as a named array pointer's is (20 bytes and 12 for each dimension), which
intrinsic assignment of the record copies, and the storage map shows it `INTEGER, POINTER (:)`.

```fortran
program shelf
  type holder
    integer :: n
    integer, pointer :: v(:)
  end type holder
  type(holder) :: h
  integer, target :: data(6) = (/ 1, 2, 3, 4, 5, 6 /)
  h%v => data(2:6:2)
  h%v(2) = 0
  print *, size (h%v), h%v, data(4)
end program shelf
```

prints `3 2 0 6 0`.

A dummy argument may be a pointer, `REAL, POINTER :: A(:)`, a **pointer dummy**. Its actual
argument must then be a pointer to the same type, kind, and rank, and the same length when both
are constants (`POINTERARG`), and the routine is given that pointer itself: what it does to its
dummy, `=>`, NULLIFY, ALLOCATE, or DEALLOCATE, it does to the caller's pointer. That is how a
routine grows a caller's array or adds a node to a caller's list:

```fortran
module lists
  type node
    integer :: value
    type(node), pointer :: next
  end type node
contains
  subroutine push (head, v)
    type(node), pointer :: head
    integer, intent(in) :: v
    type(node), pointer :: new
    allocate (new)
    new%value = v
    new%next => head
    head => new
  end subroutine push
end module lists
```

`CALL PUSH (LIST, 5)` puts a node at the front of LIST, and `CALL PUSH (LIST%NEXT, 7)` one after
its first. A pointer dummy may be OPTIONAL, but has no INTENT; a `CHARACTER(LEN=*)` one has its
actual's declared length. A routine with a pointer or a TARGET dummy can be called only through
an explicit interface, a module's, an internal procedure's, or an interface block's
(`EXPLICITREQ`), and an interface block must say POINTER and TARGET where the routine does
(`INTERFACEDIFF`). What the routine is given is the address of the caller's own pointer, its
longword or its descriptor, so nothing is copied in or back.

A function's value may be a pointer, `REAL, POINTER :: LARGEST` in the function: a **pointer
result**. Inside the function it is a pointer like any other, given its association by `=>`,
ALLOCATE, or NULLIFY; it starts each call disassociated, so a function that gives it none returns
a pointer to nothing. The caller is given the association, not a value: where a reference stands
in an expression, an argument, or an output list, it stands for the target, and `P => F(X)` makes
P point where the function's value does.

```fortran
module picks
  real, target :: table(5) = (/ 3.0, 9.0, 4.0, 1.0, 7.0 /)
contains
  function largest ()
    real, pointer :: largest
    integer :: i
    largest => table(1)
    do i = 2, size (table)
      if (table(i) > largest) largest => table(i)
    end do
  end function largest

  function odds ()
    real, pointer :: odds(:)
    odds => table(1::2)
  end function odds
end module picks

program pick
  use picks
  real, pointer :: big
  big => largest ()
  big = 0.0
  print *, largest (), sum (odds ())
end program pick
```

prints `7.000000       14.00000`: BIG pointed at the 9.0, which became 0.0. A function whose value
is a pointer can be called only through an explicit interface (`EXPLICITPOINTER`), and an
interface block must say POINTER where the function does (`INTERFACEDIFF`); an ENTRY in such a
function is a pointer of the same type (`ENTRYVALUE`). ASSOCIATED takes such a reference as
either argument: `ASSOCIATED (LARGEST ())` asks whether it points anywhere. A scalar pointer's address comes back in
R0, a CHARACTER one's descriptor in R0 and R1, and an array pointer's descriptor through a hidden
first argument, the address of a class NCA descriptor of the caller's, which the function fills
in. An array assignment whose value is reached through a pointer function, `X(4:6) = EVENS(X)`,
goes through a temporary, the function's value perhaps being part of X.

**NULL()**, Fortran 95's, is a disassociated pointer: of the type, kind, and rank of the
pointer it is given to, so it may stand only where a pointer's value goes (`NULLPLACE`
anywhere else). `P => NULL()` is `NULLIFY (P)`; `INTEGER, POINTER :: P => NULL()` and
`DATA P /NULL()/` give P that initial value (anything else after a declaration's `=>` is
`POINTERINIT`, and in DATA for a pointer `POINTERATTR`), which, as any initial value, gives P
the SAVE attribute, so it is static even in a RECURSIVE unit; a structure constructor's
`NULL()` leaves its pointer component disassociated, `NODE(5, NULL())`; and a pointer dummy
given `NULL()` gets a disassociated pointer of its own kind, which the routine may change, the
caller keeping nothing of it.

```fortran
type(node), pointer :: head => null()
...
head = node(1, null())
call walk(null(), count)    ! COUNT is 0
```

Its one argument, MOLD, a pointer of any association status, says which kind of pointer is
meant; where the context says too, they must agree (`POINTERTYPE`). The place MOLD is needed
is a generic name's reference, `CALL DESCRIBE (NULL (Q))`, when the generic's specifics differ
only in their pointer dummies: without MOLD, `NULL()` fits each of them (`NULLMOLD`). Under
`/NOF90` NULL is the intrinsic only where a pointer's value goes, and elsewhere a name of the
program's, as VAX FORTRAN had it. Every pointer already starts disassociated in govax (above),
so `=> NULL()` costs nothing; it is what makes a program say so in Fortran 95's terms, and
other compilers need it.

**What TARGET is for.** A pointer may point only at a TARGET, a part of one, memory
ALLOCATE made, or another pointer's target, and only at a value of its own type. So
under `/OPTIMIZE` a store through a pointer is taken to change only those: a TARGET of the
pointer's type (or a record holding a component of that type, or the other way round),
anything sharing a TARGET's storage by EQUIVALENCE, another pointer's target of such a
type, and anything in COMMON, which another unit may have declared a TARGET. A module's
variables are judged by their own attributes. Every other variable, and every dummy
argument without TARGET (which the standard forbids changing through a pointer while it
is the dummy), may stay in a register across the store:

```fortran
integer, pointer :: p
integer :: k
...
do i = 1, n
  p = p + k        ! K stays in a register; were it a TARGET, it couldn't
end do
```

A CHARACTER pointer may point at any length's text, so every CHARACTER TARGET is in
reach of one. Any call may change any pointer's target.

#### Fortran 95

Fortran 95 (ISO/IEC 1539-1:1997) is a small revision of Fortran 90: a few new statements and
procedures, rules made explicit, and some old features named obsolescent or deleted. govax
compiles its additions in the same compiler and under the same `/F90` setting; nothing about a
Fortran 90 or VAX FORTRAN program changes. Each addition is described with the part of the
language it belongs to:

| Fortran 95 adds | Described under |
| --- | --- |
| The FORALL statement and construct | [Arrays as values](#arrays-as-values) |
| WHERE inside WHERE, `ELSEWHERE (mask)`, named WHERE constructs | [Arrays as values](#arrays-as-values) |
| Zero-sized explicit-shape arrays, `REAL A(5:1)` | [Arrays as values](#arrays-as-values) |
| MAXLOC and MINLOC with `DIM=` | [Arrays as values](#arrays-as-values) |
| PURE procedures, and PURE functions in a declaration's bounds and lengths | [Procedures and interfaces](#procedures-and-interfaces) |
| ELEMENTAL procedures, elemental defined operators and assignment | [Procedures and interfaces](#procedures-and-interfaces) |
| `END INTERFACE` naming its generic specification | [Procedures and interfaces](#procedures-and-interfaces) |
| Default initialization of a derived type's components | [Derived types](#derived-types) |
| `NULL()`, and `=> NULL()` in a declaration | [Pointers](#pointers) |
| CEILING's and FLOOR's `KIND=`, `CALL CPU_TIME` | [The intrinsic procedures](#the-intrinsic-procedures) |
| The zero widths `I0`, `B0`, `O0`, `Z0`, `F0.d`; `!` comments in namelist input | [Input and output](#input-and-output) |
| Its obsolescent and deleted features under `/STANDARD=F90` | [section 14.3](#143-the-fortran-command) |

FORALL, PURE, ELEMENTAL, the new forms of WHERE, `END INTERFACE`'s name, default
initialization, the intrinsics' new keywords, and `NULL()` where a pointer's value goes are
compiled under `/NOF90` too, so a fixed-form VAX FORTRAN unit may use them; VAX
FORTRAN gave none of those texts a meaning. Zero-sized arrays, zero widths, and namelist
comments are only Fortran 90's, under `/F90`: to VAX FORTRAN `A(5:1)` is `BOUNDORDER`, `I0` a
field too narrow for any value (`OUTCONERR`), and a `!` in namelist input `SYNERRNAM`, and a
program compiled `/NOF90` still gets those answers. `CPU_TIME`, like Fortran 90's other intrinsic
subroutines, is intrinsic under `/F90` or by an `INTRINSIC` statement. `/STANDARD=F90` judges a
program by Fortran 90 with Fortran 95's additions, so it flags none of them;
`/STANDARD=F77` flags each as an extension.

A word the compiler doesn't know before `FUNCTION` or `SUBROUTINE`, as in Fortran 2008's
`IMPURE ELEMENTAL SUBROUTINE S(X)`, is `%FORT-E-UNRECPREFIX`, and the rest of the line is still
read as the header, so the unit and its other prefixes are kept and only that line is wrong.

`testdata/fortran90/modules/colony` uses Fortran 95's additions together: Conway's Life on a
torus, its cells a type with default values, set by an elemental defined assignment from a
letter, stepped by an ELEMENTAL function of the whole board, counted by PURE functions inside
FORALL, and reported through a WHERE in a WHERE, MAXLOC with `DIM=`, `I0`, and `F0.2`, each
colony read as a NAMELIST group with comments. gfortran `-std=f95` prints what govax prints.

#### fcalc, a whole program

fcalc, the calculator in [section 6.6](#fcalc-a-calculator), is govax's example of a whole
Fortran 90 program: about 11,000 lines in 15 modules and a main program, each file one unit,
written for a reader learning Fortran 90 and numerical programming, and commented so. Its
sources are on the system volume in `SYS$SYSROOT:[SYSHLP.EXAMPLES.FCALC]`, with the procedure
that builds it, `BUILDFCALC.COM` ([Appendix E](#appendix-e-customizing-the-system-from-source)).
Each module is compiled before the modules that USE it, since compiling one writes the module
file, `NAME.F90$MOD`, that a later one reads:

| File | What it holds | What it shows of Fortran 90 |
| --- | --- | --- |
| `FCPLATFORM.F90` | What differs between systems: the foreign command's text, whether input is a terminal, carriage control, HELP | Calling LIBRTL and LBRSHR from Fortran 90; a module procedure passed as a dummy procedure |
| `FCKINDS.F90` | The kinds and limits every module shares | `SELECTED_REAL_KIND`, `HUGE`, `TINY`, `EPSILON`; the note on modules and IMPLICIT NONE that starts the tour |
| `FCMESSAGES.F90` | Output and the messages, in VMS's form | Module data, PRIVATE, CHARACTER constants, internal files |
| `FCVALUES.F90` | A VALUE (a complex number and an error), its arithmetic, guarded so nothing traps | A derived type past 8 bytes, generic names, defined operators |
| `FCARRAYS.F90` | Scalars, vectors, and matrices, an array through a POINTER component | Pointer components, ALLOCATE and DEALLOCATE, and a rule of ownership where Fortran 90 has no destructors |
| `FCLEXER.F90` | The lexer: a line into tokens | The character intrinsics, SELECT CASE |
| `FCTREE.F90` | Expressions as trees, and the recursive descent parser | Recursive types, RECURSIVE functions, pointer results |
| `FCSYMBOLS.F90` | Variables and functions in binary search trees | Pointer dummies, USE ONLY and renames, LLT and LGT |
| `FCFUNCS.F90` | The built-in functions: elementary, special (gamma, erf, Bessel), and of lists | MTHRTL through the intrinsics, array constructors, assumed-shape arrays, SUM, PACK |
| `FCPOLY.F90` | Polynomials' roots (by the Durand-Kerner method), `poly`, `polyval` | RESULT variables, pointer arrays a callee allocates and its caller deallocates |
| `FCMATRIX.F90` | The matrix functions: products, LU solve, inverse, determinant, eigenvalues | MATMUL, TRANSPOSE, sections with strides, CSHIFT, RESHAPE |
| `FCEVAL.F90` | The evaluator, walking a tree to its value | RECURSIVE, automatic arrays, OPTIONAL and keyword arguments, INTENT |
| `FCNUMERIC.F90` | SOLVE, INTEGRATE, DIFF, ROOTS | Allocatable arrays, internal procedures, construct names with EXIT and CYCLE |
| `FCPLOT.F90` | TABLE and PLOT | Run-time CHARACTER lengths, REPEAT, MINVAL and MAXVAL with MASK= |
| `FCSTATE.F90` | SAVE, LOAD, `@`, LOG | OPEN's STATUS='REPLACE', ACTION=, POSITION='APPEND', INQUIRE, IOSTAT=, DATE_AND_TIME |
| `FCALC.F90` | The main program: the prompt, the command words | ADVANCE='NO', SIZE=, EOR= |

The build is the three commands for each file, then one LINK:

```text
$ FORTRAN/G_FLOATING FCPLATFORM
$ MACRO FCPLATFORM
$ ...                              ! and so on, FCKINDS through FCALC
$ LINK/EXECUTABLE=FCALC FCALC,FCPLATFORM,FCKINDS,FCMESSAGES,FCVALUES,-
_$ FCARRAYS,FCLEXER,FCTREE,FCSYMBOLS,FCFUNCS,FCPOLY,FCMATRIX,FCEVAL,-
_$ FCNUMERIC,FCPLOT,FCSTATE
```

`/G_FLOATING` matters: fcalc's kind, `SELECTED_REAL_KIND(15, 300)`, is REAL\*8 in G_floating,
IEEE double's twin; under D_floating, whose REAL\*8 reaches only 1E38, the same request is
REAL\*16, H_floating, twice the size and slower. Every operation and function checks its operands before the machine
could overflow, divide by zero, or meet a reserved operand, and treats a value below the
smallest as zero, so the VAX, which traps where an IEEE machine gives an infinity, and gfortran
on an IEEE host compute the same values, shown to 12 digits by default.

fcalc was built in every mode govax's compiler has (`/OPTIMIZE` both ways, `/RECURSIVE` both
ways, both paging modes, `/CHECK=ALL`, and `/DEBUG`), and each build printed the same output
for each of its eleven test scripts. `/LIST/CROSS_REFERENCE`, `/STANDARD=F90`, and
`/WARNINGS=ALL` were run on every module; the few messages left are each deliberate: VMS
extensions in `FCPLATFORM`, internal procedures declaring locals of their own that hide a
host's name, and a variable read only to throw away the rest of a line too long. A debugger session breaks in
its evaluator at each level of a user function's recursion, and examines expression trees
through their pointers (`FN%BODY%KID%OP`).

#### On gfortran and on VMS

**gfortran.** A Fortran 90 program that keeps to the standard and names its kinds by what it
needs ([Writing for any processor](#writing-for-any-processor)) compiles under gfortran too,
`-std=f95`, and prints the same lines but where the standard leaves a choice to the processor.
Every program of `testdata/fortran90` but those unque to govax (those calling VMS, or testing what only
govax chooses) was built so, and so was fcalc, with only `FCPLATFORM.F90` changed (its twin for
gfortran, which has no LIB$GET_FOREIGN, is `internal/fcalc/src/gfortran/fcplatform.f90`): every
line of every script and every file it writes is the same, built plainly, optimized, and with
every run-time check gfortran has and its traps on.

**VMS.** A Fortran 90 program goes to a real VMS as a FORTRAN-77 one does
([section 14.11](#1411-a-large-program-and-a-real-vms)): take its `.MAR` files and FTNRTL's
sources, and build FTNRTL and the program with VMS's MACRO and LINK. No Fortran 90 compiler is
needed there, and none existed for the VAX; module files stay behind, since they matter only to
the compiler. VMS 7.1 did this for every program of `testdata/fortran90`, compiled with and
without the optimizer and `/RECURSIVE`, and for fcalc in four builds, under VMS's own LIBRTL,
MTHRTL, and RMS: every program built with no message, and every run printed what govax's prints,
fcalc's eleven scripts and the files they wrote among them. fcalc was the first program to run
all of FTNRTL's Fortran 90 code (ALLOCATE, pointers, nonadvancing and namelist I/O, the new
intrinsics) on a real VAX. `testdata/f90r/README.md` has the procedure.

#### What Fortran 90 isn't here

What Fortran 90 has that the compiler doesn't compile draws `%FORT-E-NOTIMPL` where it stands,
naming what it is:

```text
%FORT-E-NOTIMPL, a CHARACTER pointer whose length isn't constant is not implemented yet
  at line 3 of DUA1:[WORK]BAD.F90;1
    character(len=n), pointer :: p
  -------------------------------^
```

| What | Instead |
| --- | --- |
| A CHARACTER pointer whose length is known only when the program runs | A `CHARACTER(LEN=*)` pointer dummy is there, or a constant length |
| ENTRY in a module procedure | An internal or external procedure's ENTRY, or two module procedures |
| A module whose module file would give one type two names, an external procedure that is a specific of two of its generic names, or a COMMON block both it and a module it uses declare | `%FORT-E-NOTIMPL` when the module compiles |
| A module's defined operators in a fixed-form `/NOF90` unit | VAX FORTRAN reads `A.B.C` as a field; compile the unit `/F90` |
| A CHARACTER array constructor whose first value's length is known only when the program runs and isn't a variable's, an array's, or a concatenation of them | Put the value in a variable first |
| A CHARACTER array expression of a length known only when the program runs, not made of names, as an actual argument | The same |
| A name an internal procedure's declarations use that its host uses only in its executable statements | Declare the name in the host |
| An assumed-shape array as `%LOC`'s, `%REF`'s, or a system subroutine's argument | Pass an element, or an explicit-shape copy |
| TRANSFER to a `MOLD` that is a CHARACTER array expression of a length known only when the program runs, not a name, a section, a substring, or a constructor | A MOLD of constant length, or a name |
| A NAMELIST object deeper than 8 levels of arrays and derived types, or with more than 15 dimensions in all | FTNRTL's limits; `%FORT-E-NOTIMPL` |
| In a FORALL, a WHERE of more than one assignment whose assignments change what its masks read and overlap what they assign | Split the WHERE, its mask computed into an array of its own first |

Without `/CHECK=POINTERS` ([section 14.3](#143-the-fortran-command)) a disassociated pointer's
target is at address 0, and using it is an access violation. Fortran 95's additions are all
there ([Fortran 95](#fortran-95)); what later standards added is not, among it procedure
pointers, bounds remapping (`P(1:N) => A`), and IMPURE (`%FORT-E-UNRECPREFIX`).

## 15. Appendices

### Appendix A: System services

govax provides these system services. Their arguments, statuses, and
side effects follow DIGITAL's *System Services Reference Manual*.

| Area | Services |
| --- | --- |
| I/O | `$ASSIGN`, `$DASSGN`, `$QIO`, `$QIOW`, `$CANCEL`, `$ALLOC`, `$DALLOC`, `$BRKTHRU(W)`, `$SNDOPR` |
| Logical names | `$CRELNM`, `$DELLNM`, `$TRNLNM`, `$CRELNT`, `$CRELOG`, `$DELLOG`, `$TRNLOG` |
| Time and timers | `$GETTIM`, `$ASCTIM`, `$BINTIM`, `$NUMTIM`, `$SETIMR`, `$CANTIM`, `$SCHDWK`, `$CANWAK`; in UTC, `$GETUTC`, `$ASCUTC`, `$BINUTC`, `$NUMUTC`, `$TIMCON` |
| Event flags | `$SETEF`, `$CLREF`, `$READEF`, `$WAITFR`, `$WFLOR`, `$WFLAND`, `$ASCEFC`, `$DACEFC`, `$DLCEFC` |
| ASTs and synchronization | `$DCLAST`, `$SETAST`, `$SYNCH` |
| Conditions and exit | `$EXIT`, `$DCLEXH`, `$CANEXH`, `$UNWIND`, `$SETEXV`, `$SETSFM`, `$DCLCMH`, `$GETMSG`, `$PUTMSG`, `$FAO`, `$FAOL` |
| Processes | `$CREPRC`, `$DELPRC`, `$HIBER`, `$WAKE`, `$SUSPND`, `$RESUME`, `$FORCEX`, `$SETPRI`, `$SETPRN`, `$SETPRV`, `$SETRWM`, `$SETSWM`, `$CMKRNL`, `$CMEXEC` |
| Information | `$GETJPI(W)`, `$GETSYI(W)`, `$GETDVI(W)`, `$GETLKI(W)`, `$ASCTOID`, `$IDTOASC`; the obsolete `$GETCHN` and `$GETDEV` |
| Batch queues | `$SNDJBC(W)`, `$GETQUI(W)` |
| Mailboxes | `$CREMBX`, `$DELMBX` |
| Memory | `$EXPREG`, `$CRETVA`, `$DELTVA`, `$CNTREG`, `$ADJSTK`, `$SETPRT`, `$ADJWSL`, `$PURGWS`, `$LKWSET`, `$ULWSET`, `$LCKPAG`, `$ULKPAG` |
| Sections | `$CRMPSC`, `$MGBLSC`, `$DGBLSC`, `$UPDSEC(W)` |
| Locks | `$ENQ`, `$ENQW`, `$DEQ` |
| Command language | `$CLI` |
| Security | `$CHKPRO`, `$GET_SECURITY`, `$SET_SECURITY`, `$SETDFPROT`; and SECURESHR's `$PARSE_ACL`, `$FORMAT_ACL`, `$CHANGE_ACL`, `$CHECK_ACCESS` |
| RMS | `$OPEN`, `$CREATE`, `$CLOSE`, `$CONNECT`, `$DISCONNECT`, `$GET`, `$PUT`, `$FIND`, `$UPDATE`, `$DELETE`, `$TRUNCATE`, `$REWIND`, `$READ`, `$WRITE`, `$FLUSH`, `$FREE`, `$RELEASE`, `$WAIT`, `$ERASE`, `$RENAME`, `$PARSE`, `$SEARCH`, `$DISPLAY` |

Other VMS services aren't available yet.

### Appendix B: Run-time library routines

govax's run-time library has these routines, written in Go from
DIGITAL's *Run-Time Library* manuals and checked against VMS 7.1 by probe
programs. Every other entry point of LIBRTL exists too, so programs link
and run, but signals `GOVAX-E-NOTIMPL` if called.

| Area | Routines |
| --- | --- |
| Output and input | `LIB$PUT_OUTPUT`, `LIB$GET_INPUT`, `LIB$GET_COMMAND`, `LIB$GET_FOREIGN` |
| Strings and descriptors | `STR$` (all of them, the arithmetic routines too), `LIB$SCOPY_DXDX`, `LIB$SCOPY_R_DX`, `LIB$SGET1_DD`, `LIB$SFREE1_DD`, `LIB$SFREEN_DD`, `LIB$ANALYZE_SDESC`, `LIB$LEN`, `LIB$CHAR`, `LIB$ICHAR`, `LIB$INDEX`, `LIB$LOCC`, `LIB$SKPC`, `LIB$SCANC`, `LIB$SPANC`, `LIB$MATCHC`, `LIB$MOVC3`, `LIB$MOVC5`, `LIB$MOVTC`, `LIB$MOVTUC`, `LIB$TRA_ASC_EBC`, `LIB$TRA_EBC_ASC`, `LIB$LOOKUP_KEY`, `LIB$CVT_DX_DX` |
| Conversion | `LIB$CVT_DTB`, `LIB$CVT_HTB`, `LIB$CVT_OTB`; `CVT$CONVERT_FLOAT` (every pair of VAX F, D, G, H, IEEE S, T, X, IBM short and long, and CRAY, in either byte order and any of its roundings, as VMS 7.1's; `CVT$FTOF` is a stub) |
| Arithmetic and bits | `LIB$ADDX`, `LIB$SUBX`, `LIB$EMUL`, `LIB$EDIV`, `LIB$ADAWI`, `LIB$EMODF`/`D`/`G`/`H`, `LIB$POLYF`/`D`/`G`/`H`, `LIB$EXTV`, `LIB$EXTZV`, `LIB$INSV`, `LIB$FFC`, `LIB$FFS`, `LIB$BBSSI`, `LIB$BBCCI`, `LIB$CRC`, `LIB$CRC_TABLE` |
| Queues | `LIB$INSQHI`, `LIB$INSQTI`, `LIB$REMQHI`, `LIB$REMQTI` |
| Conditions | `LIB$SIGNAL`, `LIB$STOP`, `LIB$ESTABLISH`, `LIB$REVERT`, `LIB$SIG_TO_RET`, `LIB$SIG_TO_STOP`, `LIB$MATCH_COND`, `LIB$FIXUP_FLT`, `LIB$INT_OVER`, `LIB$DEC_OVER`, `LIB$FLT_UNDER`, `LIB$CALLG` |
| Memory | `LIB$GET_VM`, `LIB$FREE_VM`, `LIB$GET_VM_PAGE`, `LIB$FREE_VM_PAGE`, `LIB$CREATE_VM_ZONE`, `LIB$CREATE_USER_VM_ZONE`, `LIB$DELETE_VM_ZONE`, `LIB$RESET_VM_ZONE`, `LIB$FIND_VM_ZONE`, `LIB$SHOW_VM_ZONE`, `LIB$VERIFY_VM_ZONE`, `LIB$STAT_VM`, `LIB$SHOW_VM`, `LIB$VM_MALLOC`, `LIB$VM_CALLOC`, `LIB$VM_REALLOC`, `LIB$VM_FREE` |
| Dates and times | `LIB$DATE_TIME`, `LIB$DAY`, `LIB$DAY_OF_WEEK`, `LIB$ADD_TIMES`, `LIB$SUB_TIMES`, `LIB$MULT_DELTA_TIME`, `LIB$MULTF_DELTA_TIME`, `LIB$CVT_TO_INTERNAL_TIME`, `LIB$CVT_FROM_INTERNAL_TIME`, `LIB$CVTF_TO_INTERNAL_TIME`, `LIB$CVTF_FROM_INTERNAL_TIME`, `LIB$CVT_VECTIM`, `LIB$SYS_ASCTIM`, `LIB$FORMAT_DATE_TIME`, `LIB$CONVERT_DATE_STRING`, `LIB$INIT_DATE_TIME_CONTEXT`, `LIB$FREE_DATE_TIME_CONTEXT`, `LIB$GET_DATE_FORMAT`, `LIB$GET_MAXIMUM_DATE_LENGTH` |
| System service jackets and items | `LIB$SYS_FAO`, `LIB$SYS_FAOL`, `LIB$SYS_GETMSG`, `LIB$SYS_TRNLOG`, `LIB$GETJPI`, `LIB$GETSYI`, `LIB$GETDVI` |
| Resources and timers | `LIB$GET_EF`, `LIB$FREE_EF`, `LIB$RESERVE_EF`, `LIB$GET_LUN`, `LIB$FREE_LUN`, `LIB$INIT_TIMER`, `LIB$SHOW_TIMER`, `LIB$STAT_TIMER`, `LIB$FREE_TIMER`, `LIB$WAIT` |
| The command language | `LIB$GET_SYMBOL`, `LIB$SET_SYMBOL`, `LIB$DELETE_SYMBOL`, `LIB$SET_LOGICAL`, `LIB$DELETE_LOGICAL`, `LIB$GET_COMMON`, `LIB$PUT_COMMON`, `LIB$DO_COMMAND`, `LIB$RUN_PROGRAM`, `LIB$DISABLE_CTRL`, `LIB$ENABLE_CTRL`, `LIB$PAUSE`, `LIB$ATTACH`, `LIB$SPAWN` |
| Files | `LIB$FIND_FILE`, `LIB$FIND_FILE_END`, `LIB$FILE_SCAN`, `LIB$FILE_SCAN_END`, `LIB$DELETE_FILE`, `LIB$RENAME_FILE`, `LIB$FID_TO_NAME`, `LIB$TRIM_FILESPEC`, `LIB$CREATE_DIR` |
| Other | `LIB$AST_IN_PROG`, `LIB$ASN_WTH_MBX`, `LIB$GET_USERS_LANGUAGE`, `LIB$GET_ACCNAM`, `LIB$FORMAT_SOGW_PROT`, `LIB$PARSE_SOGW_PROT`, `LIB$PARSE_ACCESS_CODE`, `LIB$CURRENCY`, `LIB$DIGIT_SEP`, `LIB$RADIX_POINT`, `LIB$LP_LINES` |

The tables `LIB$AB_ASC_EBC`, `LIB$AB_EBC_ASC`, and `LIB$AB_UPCASE` are
there too, and the JSB entry points of the string routines.

#### The librarian's routines

LBRSHR's routines, from the *Utility Routines* manual, work on every kind
of library LIBRARY makes (object, macro, help, text, shareable image, and a
type of your own), and change one in place as VMS 7.1's do, so a library
made or changed by them is VMS's byte for byte (but for times):
`LBR$INI_CONTROL`, `LBR$OPEN` (to read, update, or create, with a NAM
block), `LBR$CLOSE`, `LBR$GET_HEADER`, `LBR$SET_INDEX`, `LBR$LOOKUP_KEY`,
`LBR$GET_INDEX`, `LBR$FIND`, `LBR$GET_RECORD`, `LBR$SET_LOCATE`,
`LBR$SET_MOVE`, `LBR$SET_MODULE`, `LBR$PUT_RECORD`, `LBR$PUT_END`,
`LBR$INSERT_KEY`, `LBR$REPLACE_KEY`, `LBR$DELETE_KEY`, `LBR$DELETE_DATA`,
`LBR$SEARCH`, `LBR$GET_HISTORY`, `LBR$PUT_HISTORY`, `LBR$FLUSH`,
`LBR$RET_RMSSTV`, `LBR$GET_HELP`, and `LBR$OUTPUT_HELP`. Binary keys
(a key length of 0) work as the manual describes them, though VMS 7.1's
failed on them. A library is held while it's open: another process's open
that conflicts waits for it, up to two minutes, as VMS's did.
`LBR$DCX_MAP` and `LBR$INSERT_TIME`, which the manual doesn't describe,
signal `GOVAX-E-NOTIMPL`. govax also
provides part of the C run-time library (`DECC$`) for the microkernel's
use.

#### The mathematics library

MTHRTL's 404 names all resolve, so any program can call them, whatever it's
written in: every `MTH$` routine in the VMS manual in F, D, G, and H, the complex
functions in F, D, and G, `MTH$RANDOM`, the JSB entries, and the `OTS$` powers and
complex multiplication and division. Only `MTH$$REDUCE_`, internal to VMS's library,
signals `GOVAX-E-NOTIMPL`. An `MTH$` routine takes its arguments by reference, an
`OTS$` routine by value. An F result comes back in R0, a D or G one in R0 and R1,
and an H or a D or G complex one through a first argument (`OTS$`: R0 to R3):

```text
	.TITLE	ROOT
	.PSECT	DATA,WRT,NOEXE,LONG
TWO:	.FLOAT	2.0
BAD:	.FLOAT	-1.0
SEED:	.LONG	1
CTL:	.ASCID	/square root !XL, random !XL/
BUF:	.BLKB	80
OUT:	.LONG	80
	.ADDRESS BUF
LEN:	.BLKL	1
	.PSECT	CODE,NOWRT,EXE,LONG
	.ENTRY	START,^M<R2>
	PUSHAF	TWO
	CALLS	#1,G^MTH$SQRT		; the argument by reference, the result in R0
	MOVL	R0,R2
	PUSHAL	SEED
	CALLS	#1,G^MTH$RANDOM
	$FAO_S	CTRSTR=CTL,OUTLEN=LEN,OUTBUF=OUT,P1=R2,P2=R0
	MOVL	LEN,OUT
	PUSHAQ	OUT
	CALLS	#1,G^LIB$PUT_OUTPUT
	PUSHAF	BAD
	CALLS	#1,G^MTH$SQRT		; no handler: a severe condition ends the image
	RET
	.END	START
```

```text
square root 04F340B5, random 80003886
%MTH-F-SQUROONEG, square root of negative value
  user PC 00000461
%TRACE-F-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

ROOT            START                                      00000061  00000461
```

Every format is computed in arbitrary precision with guard bits and rounded once, so
a result is the same on every host, and within a last bit or so of the true value. VMS
7.1's are often a last bit or two away from that, and more in complex logarithms and
powers, so a program comparing results exactly with a VAX's will see differences there.
What the routines return and signal otherwise was checked against VMS 7.1.

`MTH$RANDOM` follows the manual, `SEED = (69069 * SEED + 1)` modulo 2^32, with the new
seed's high 24 bits as the result, so a seed repeats its sequence. Setting
`vax.runtime.random` makes each new seed come from the host's cryptographic generator
instead, for numbers that can't be predicted or repeated.

A handler can return `SS$_CONTINUE` from one of the library's conditions, and may correct
the result in the mechanism array's R0 and R1, as the manual says. One difference: VMS's
routine goes on from there, and some then fault on the reserved operand they were given, or
store the corrected value in an H result. govax's return to the caller with what the signal
left.

#### The FORTRAN run-time library

FTNRTL.EXE, which compiled FORTRAN programs call, is unique to govax. It is
written in MACRO-32 rather than Go, and any program may call it. Because it's 
written in MACRO-32, you can view it's internal operation and make changes as
needed. FTNRTL routines handle language support for:

- I/O statements
- Fortran 90 intrinsic procedures MTHRTL hasn't such as `FTN$ADJUSTL`,
 `FTN$REPEAT`, `FTN$SCAN`
- the `COMPLEX(16) functions `FTN$CHABS` to `FTN$CHPOW`
- model functions `FTN$SCALE_F` to `FTN$NEAREST_H`, `FTN$DATE_AND_TIME`, `FTN$SYSTEM_CLOCK`, 
 `FTN$RANDOM_F` to `_H`, and `FTN$RANDOM_SEED`)

These are documented in more detail in the table in [section 14.6](#146-ftnrtl-the-run-time-library). 
VMS's FORTRAN run-time library, FORRTL, isn't provided. If you have programs compiled with
the DIGITAL FORTRAN V compiler, you will need to support FORRTL.EXE to be able to run them
on govax.

### Appendix C: Where govax differs from VMS

The main differences, gathered from the rest of the manual:

- No VMS boot, executive, or compilers; MACRO-32 and govax's own FORTRAN are
  the languages you can build in (sections 1 and 14).
- Process 1 logs in as SYSTEM, with all privileges, or as an account
  `--user` names (section 5)
- AUTHORIZE keeps no password lifetimes,
  access times, or expiration dates, of its flags only DISUSER does
  anything
- Batch queues only: there are no print, server, or generic
  queues, and the queue manager is internal to govax and not a process.
- There are no remote logins, no networking or clusters. 
- Installed images are paritally supported, only `/PRIVILEGED` has any effect.
- File protection and ACLs are enforced on volume files, but a
  volume's own protection isn't. There are no alarms or audits.
- A program's RMS calls reach only files on mounted Files-11 volumes,
  not host files (section 5).
- Indexed files are Prolog 3 only: a lower prolog is `RMS$_PLV`.
- There's no `$SPACE`
- No CONVERT/RECLAIM, EDIT/FDL, or ANALYZE/RMS_FILE/INTERACTIVE.
- govax's own system macro library lacks some of VMS's definition macros
  (`$STSDEF`, for one); VMS's own library can be used instead (section 8).
- Some LIBRTL routines aren't implemented yet (Appendix B).
- A handler that continues from a condition of the mathematics library gets
  what the first signal left, where VMS's routine may go on, and signal again
  (Appendix B).
- With paging on: there is no swapping, no paging waits, and a process uses
  a smaller minimum working set due to differences in process and system
  memory layouts (section 13.5).
- BACKUP works with save sets of files only: no image, physical, or
  incremental operations, no tapes, and no copies of files to files. It can
  read a save set stored as 512-byte records, which VMS won't -- this can be
  helpful when reading save sets downloaded from web sites.
- The console has commands VMS's DCL doesn't (`INITIALIZE/MEMORY`,
  `DEBUG` without an image, ...), and lacks some VMS has (section 7).

`docs/DEVIATIONS.md` is the full, detailed list, including every known
difference in instruction behavior.

### Appendix D: Further reading

- `HELP` at the `$` and `DBG>` prompts: every command and qualifier.
- `docs/planning/PLAN.md`: the project's plan and the list of development phases.
- `docs/planning/PHASE-nn - topic.md`: a design document for each phase, with its
  decisions, the VMS behavior it reproduces, and the probe programs used
  to check it against VMS.
- `docs/DEVIATIONS.md`: known differences from the VAX architecture and
  from VMS.
- `docs/PERFORMANCE.md`: how govax was profiled and made faster.
- `docs/FORTRAN-INTERNALS.md`: a guided tour of the FORTRAN compiler and
  FTNRTL, for someone who wants to write a compiler for the VAX.
- `docs/MODE-STACKS.md`, `docs/DISK-DEVICES.md`, `docs/RMS-MACROS.md`,
  `docs/DEBUG-RECORDS.md`: notes on particular subsystems.
- DIGITAL's manuals: the *VAX Architecture Reference Manual*, the *VAX
  MACRO and Instruction Set Reference Manual*, the *System Services
  Reference Manual*, the *Run-Time Library* manuals, the *Guide to VMS
  File Applications*, the *DCL Dictionary*, the *Linker* and *Librarian*
  manuals, and the *Debugger Manual*.
- Kenah and Bate, *VAX/VMS Internals and Data Structures*: how VMS works
  inside, and the source of govax's scheduling and paging rules.

### Appendix E: Customizing the system from source

Three parts of govax that a VAX program uses are built from sources govax carries:
FTNRTL, the FORTRAN run-time library (MACRO-32); the help libraries, DCL's, the debugger's,
and AUTHORIZE's (VMS help files); and fcalc, the calculator (Fortran 90). The system macro
library, STARLET.MLB, is a fourth. Each can be changed in two places:

- **On the system volume**, where the sources are files with a DCL procedure that builds
  them. A build there is a new version of the system's file, used from then on by every
  session that mounts the volume, and kept when a newer govax starts
  ([When govax is upgraded](#when-govax-is-upgraded)). Delete the versions you made to
  go back to govax's, or start govax once with `--system-initialize`.
- **In govax's source tree**, where the same sources are built into the `govax`
  program itself by `go generate`, for everyone who runs that build. This is the place to
  change govax for good; the next start with a writable system volume gives the volume the
  new copies, as new versions of the files you haven't changed.

| Part | Sources on the system volume | Procedure | Sources in govax's tree | Rebuilt by |
| --- | --- | --- | --- | --- |
| FTNRTL | `SYS$SOURCES:FTN_*.MAR`, `FTNRTL.OPT` | `@SYS$SOURCES:BUILDFTN` | `internal/ftnrtl/mar/`, `ftnrtl.opt` | `go generate ./internal/ftnrtl` |
| Help libraries | `SYS$SYSROOT:[SYSHLP.SOURCES]` and its `[.DEBUG]` and `[.AUTHORIZE]` | `@SYS$SOURCES:BUILDHELP` | `internal/bootdata/files/help/`, `dbghelp/`, `uafhelp/` | `go generate ./internal/bootdata` |
| fcalc | `SYS$SYSROOT:[SYSHLP.EXAMPLES.FCALC]` | `BUILDFCALC.COM` there | `internal/fcalc/src/` | `go generate ./internal/fcalc` |
| STARLET.MLB | `SYS$SOURCES:STARLET.MAR`, `STARLETDEF.MAR` | `@SYS$SOURCES:BUILDSTARLET` | `internal/bootdata/files/` | `go generate ./internal/bootdata` |

#### FTNRTL

Edit a module in `SYS$SOURCES` (`FTN_FORMAT.MAR`, say), then:

```text
$ @SYS$SOURCES:BUILDFTN
FTNRTL.EXE built and installed in SYS$SHARE
```

RUN and LINK find `SYS$SHARE:FTNRTL.EXE` before the copy built into govax, so the new
library is the one programs run with at once, programs linked earlier among them: FTNRTL is
a shareable image, found each time a program starts. To add an entry point, add it at the end
of `FTN_VECTOR.MAR`'s transfer vector, so the entries before it keep their offsets, and raise
the minor number of `FTNRTL.OPT`'s `GSMATCH`; a program linked against the new entry then
refuses to run with an older library. To add a module, add its `MACRO` line to `BUILDFTN.COM`
and its object to `FTNRTL.OPT`. [Section 14.6](#146-ftnrtl-the-run-time-library) describes
the modules and the calls the compiler makes, and how to build a library of your own
elsewhere and point the logical name `FTNRTL` at it instead.

In govax's tree the sources are `internal/ftnrtl/mar/*.mar`, linked in the order
`internal/ftnrtl/ftnrtl.opt` names them (a new module needs its line there and in
`internal/bootdata/files/buildftn.com`). `go generate ./internal/ftnrtl` assembles and links
them with govax's MACRO and LINK into `internal/ftnrtl/ftnrtl.exe`, which is committed and
built into govax; `go test ./internal/ftnrtl` checks that the image is what the sources build.
fcalc is linked against FTNRTL, so after a change to the transfer vector run
`go generate ./internal/fcalc` too. Then rebuild govax (`go build ./cmd/govax`) and run the
FORTRAN tests (`go test ./internal/console -run 'Fortran|FTNRTL|Fcalc'`).

#### The help libraries

A help file is a VMS one: key lines with their levels, and text
([Writing help modules](#writing-help-modules)). DCL's library, `HELPLIB.HLB`, is built from
`SYS$SYSROOT:[SYSHLP.SOURCES]`, a file for each level-1 topic (`COPY.HLP`, `FCALC.HLP`, ...);
the debugger's, `DBG$HELP.HLB`, from `[.SOURCES.DEBUG]DEBUG.HLP`, one module with each command
a topic below it; and AUTHORIZE's, `UAFHELP.HLB`, from `[.SOURCES.AUTHORIZE]AUTHORIZE.HLP`.
Edit a file and rebuild all three, or replace only the module you changed:

```text
$ @SYS$SOURCES:BUILDHELP
HELPLIB.HLB, DBG$HELP.HLB, and UAFHELP.HLB built in SYS$HELP
$ LIBRARY/HELP/REPLACE SYS$HELP:HELPLIB SYS$SYSROOT:[SYSHLP.SOURCES]FCALC.HLP
```

For help of your own, a module you insert into `HELPLIB.HLB` with `LIBRARY/HELP/INSERT` is kept
when a newer govax refreshes the library; or keep a library of your own and name it with the
logical name `HLP$LIBRARY`, which HELP searches after the main library
([section 10](#10-the-librarian)).

In govax's tree the help files are `internal/bootdata/files/help/*.hlp` (DCL's),
`dbghelp/debug.hlp`, and `uafhelp/authorize.hlp`. A new topic is a new file there; the system
volume's sources follow the directory. `go generate ./internal/bootdata` rebuilds the three
`.hlb` files beside them, which are committed and built into govax; `go test
./internal/bootdata` checks they match their sources, and `go test ./internal/console -run
Help` checks that every verb, qualifier, lexical function, and configuration key has a topic
and every module is well formed. HELP FCALC's examples are fcalc's real output:
`FCALC_HELP_WRITE=1 go test ./internal/console -run TestFcalcHelpExamples` writes them again
after fcalc changes, and without the variable the test holds the text to what fcalc prints.

#### fcalc

fcalc's sources on the system volume belong to the system, and `BUILDFCALC.COM` builds in the
directory it is in, so copy them to a directory of your own and build there:

```text
$ CREATE/DIRECTORY DUA1:[FCALC]
$ COPY SYS$SYSROOT:[SYSHLP.EXAMPLES.FCALC]*.* DUA1:[FCALC]
$ SET DEFAULT DUA1:[FCALC]
$ @BUILDFCALC
FCALC.EXE built
$ MYCALC :== $DUA1:[FCALC]FCALC
$ MYCALC 2^10 + 1
1025
```

The procedure compiles each module `/G_FLOATING`, in the order it lists them, a module before
those that USE it; assembles each; links the image; and deletes the `.MAR`, `.OBJ`, and
`.F90$MOD` files. `@BUILDFCALC INSTALL` also copies the image to `SYS$SYSTEM:FCALC.EXE`, where
the `FCALC` symbol finds it (writing `SYS$SYSTEM` takes the SYSTEM account, or SYSPRV).

What to change for the usual additions:

- **A built-in function** is a row in `FCFUNCS.F90`'s table `BUILTINS` (its name and how many
  arguments it takes) and a `CASE` in `APPLY_BUILTIN`; a function of arrays is the same in
  `FCMATRIX.F90`'s table and `APPLY_MATRIX`.
- **A command** is a `CASE` in `FCALC.F90`'s dispatch (and its word in `IS_RESERVED` there, if
  it may not also be a variable's name), and its work in the module it belongs to (`FCNUMERIC.F90`, `FCPLOT.F90`,
  `FCSTATE.F90`).
- **A message** is an entry in `FCMESSAGES.F90`'s table (its severity, identifier, and text),
  with a named code for it there (`E_DIVZERO`).
- **A module** goes in `BUILDFCALC.COM`'s list after every module it uses and before every
  module that uses it, and on its `LINK` line.
- **Its help** is `FCALC.HLP` in `SYS$SYSROOT:[SYSHLP.SOURCES]`, which both `HELP FCALC` and
  fcalc's own HELP show; replace that module in `HELPLIB.HLB` (above) so both describe what you
  changed.

Each file begins with a comment on what the module does and how, written for a reader learning
Fortran 90 and numerical methods; [section 14.13](#fcalc-a-whole-program) has a table of them.

In govax's tree the sources are `internal/fcalc/src/*.f90`, compiled in the order
`internal/fcalc/src/compiles.txt` gives (a new module needs its place there and in
`internal/fcalc/buildfcalc.com`), with `src/gfortran/fcplatform.f90`, the one module gfortran
builds instead of VMS's. `go generate ./internal/fcalc` compiles, assembles, and links them with
govax's FORTRAN compiler, MACRO, and LINK into `internal/fcalc/fcalc.exe`, which is committed and
built into govax; `go test ./internal/fcalc` checks the image is what the sources build. Then
rebuild govax, and run fcalc's tests: `go test ./internal/console -run Fcalc` runs every script
in `testdata/fcalc` (each `name.in`, with the output it must print, `name.out`) in every mode the
compiler has, and `testdata/fortran/gfortran/compare.py` runs them on gfortran's build of the same
sources, which must print the same lines. A new behavior needs its lines in a script, worked out
by hand.

#### STARLET.MLB

`@SYS$SOURCES:BUILDSTARLET` builds the system macro library from `STARLET.MAR` (the system
service and RMS macros) and `STARLETDEF.MAR` (the `$xxxDEF` macros) into a new version of
`SYS$LIBRARY:STARLET.MLB`, which the next `MACRO` uses
([Rebuilding FTNRTL and the macro library](#rebuilding-ftnrtl-and-the-macro-library)). In
govax's tree `internal/bootdata/files/starlet.mar` is written by hand from DIGITAL's manuals,
`starletdef.mar` is generated from VMS's definitions in `internal/vmsdef`, and
`go generate ./internal/bootdata` rebuilds both the generated file and the library.
