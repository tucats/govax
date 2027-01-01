# govax User's Manual

govax is a VAX/VMS environment that runs on your computer. It executes
VAX machine code, provides the VMS system services and run-time library
that VAX programs call, and gives you a DCL command line with the tools
you need to build programs: FORTRAN and PL/I compilers, a MACRO-32
assembler, a linker, a librarian, and a debugger modeled on the VMS
debugger.

This guide is written for people who know VMS as users (DCL, file
specifications, logical names, `RUN`, `MACRO`, `LINK`) and who want to
run existing VAX programs, or write new ones, without a VAX. It does not
assume that you know VAX system internals. The last part of the guide
explains as much of them as you need to understand what govax is doing.

The examples in this guide were run on govax, and the output shown is
the output govax printed. Some output is shortened; `...` marks the
places. Dates, times, node names, and version numbers will differ on
your system: your node's name is your host's short name, or the name
that `vax.node.name` gives (see [The node name](#the-node-name)).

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
13. [The EDT editor](#13-the-edt-editor)
14. [Terminal scripts](#14-terminal-scripts)
15. [Internals](#15-internals)
16. [Appendices](#16-appendices)

MACRO-32, FORTRAN, and PL/I are each documented in a separate manual:
the [govax MACRO-32 User's Manual](MACRO32-MANUAL.md), the [govax
FORTRAN User's Manual](FORTRAN-MANUAL.md), and the [govax PL/I User's
Manual](PLI-MANUAL.md). Tapes have a manual of their own, [Using
tapes](USING-TAPES.md), which shows each task with an example and links
back to the commands in this guide. [The JSON library](JSON-LIBRARY.md)
describes JSONRTL, a library that a program calls to read JSON.

---

## 1. What govax is, and what it isn't

### What it is

govax emulates a VAX processor and enough of VMS for most VAX programs
to run as they would under VMS:

- **The complete VAX instruction set.** Every VAX instruction is
  implemented, including the F, D, G, and H floating-point formats (with
  VAX rounding, not IEEE), packed decimal, the string and character
  instructions, the queue instructions, and the octaword instructions.
  Memory management, access modes, exceptions, and interrupts follow the
  VAX architecture.
- **VMS system services.** More than ninety `SYS$` services are
  available: I/O (`$QIO`, `$ASSIGN`), logical names, time, event flags,
  ASTs, condition handling, processes (`$CREPRC`, `$HIBER`, `$WAKE`),
  mailboxes, global sections, the lock manager (`$ENQ`, `$DEQ`), memory
  (`$EXPREG`, `$CRETVA`, `$CRMPSC`), and information (`$GETJPI`,
  `$GETSYI`, `$GETDVI`). Appendix A lists them in more detail.
- **RMS** on Files-11 (ODS-2) disk volumes: `$OPEN`, `$CREATE`,
  `$CONNECT`, `$GET`, `$PUT`, `$UPDATE`, `$FIND`, `$DELETE`, `$PARSE`,
  `$SEARCH`, and the rest. RMS support includes FABs, RABs, NAM blocks,
  and XABs, and allows processes to share files with record locking.
  Sequential, relative, and indexed files are supported, and each is
  byte-for-byte compatible with the way VMS 7.1 lays it out on disk.
- **The run-time library.** Programs can call most `LIB$` routines
  (strings, descriptors, conversions, dates and times, memory zones,
  condition handling, file searches, the CLI routines, `LIB$SPAWN`) and
  the whole mathematics library, `MTH$`, with its `OTS$` power routines.
  The libraries are shareable images in `SYS$SHARE` with VMS's transfer
  vectors, so VAX code calls them exactly as it calls the real LIBRTL,
  through `G^` external entry points, but most of their routines are
  written in Go inside the emulator.
- **Processes.** Several VMS processes can run at once, as subprocesses
  or detached processes, scheduled by the VMS priority rules. The
  synchronization features between processes are fully supported,
  including mailboxes, shared image sections, and common event flags.
- **Optional VMS paging.** With paging turned on, govax runs VMS memory
  management: working sets, page faults, the free and modified page
  lists, a page file, and images mapped from their files.
- **A DCL command interpreter.** Command procedures, symbols,
  expressions, lexical functions, `IF`/`THEN`/`ELSE`, `GOSUB`, `CALL`,
  `ON`, file I/O with `OPEN`/`READ`/`WRITE`, `SPAWN`, and the usual file
  commands (`DIRECTORY`, `COPY`, `TYPE`, `DELETE`, `RENAME`, ...).
- **BACKUP save sets.** `BACKUP` lists, restores, compares, and writes
  VMS save sets, on a volume or on the host. You can use a save set to
  move whole directories, with every file attribute preserved, between
  govax and a real VMS system. Save sets are also a common way to
  distribute freeware VMS software.
- **Program development tools.** `FORTRAN` compiles VAX FORTRAN, with
  Fortran 90 and Fortran 95 extensions, and `PLI` compiles VAX-11 PL/I,
  with extensions from later PL/I standards. Both compilers generate
  MACRO-32 assembler code and assemble it in the same step, so each
  command writes an object module, with no `MACRO` command needed.
  The `/MACRO` qualifier also keeps the MACRO-32 file. `MACRO` assembles
  MACRO-32 source into VMS object modules. `LINK` links object modules
  into VMS executable and shareable images. `LIBRARY` creates and
  maintains object, macro, and shareable image libraries.
  `ANALYZE/OBJECT` and `ANALYZE/IMAGE` describe object and image files.
  The debugger debugs programs at the source line and instruction level.

These tools are faithful to their VMS counterparts. The objects that
`MACRO` writes, the images that `LINK` writes, and the libraries that
`LIBRARY` writes have the same byte-for-byte layout that the VMS tools
produce. They work on a real VAX, and objects, libraries, and images
built on a VAX work in govax. Most of the system's behavior (message
texts, statuses, DCL's rules, the layout of `DIRECTORY` and `SHOW`
output, the debugger's output) has been checked against VMS 7.1 and 7.3
running on a VAX emulator. The govax test suite replays those VMS runs
so that the behavior stays the same.

The `FORTRAN` and `PLI` compilers are the exception: both are unique to
govax. Neither is an exact copy of the corresponding VMS compiler, but
each supports nearly all of the language and run-time features of the
VMS compiler, and each adds extensions from later generations of its
language. A compiled program calls the run-time library of its
compiler, FTNRTL or PLIGRTL. Both libraries are unique to govax, and a
VMS system doesn't have them. To run a compiled program on a real VAX,
take its MACRO-32 file or its object module to the VAX, together with
the MACRO-32 sources of its run-time library, and build the library
there first (see [Running govax programs on
VMS](#running-govax-programs-on-vms)). The test programs of both
compilers have been built in this way and run on a real VAX. The
FORTRAN programs print the same output as on govax byte for byte. The
PL/I programs do too, except for the text of the run-time messages.

### What it isn't

- **It isn't a hardware emulator that boots VMS.** govax doesn't emulate
  disk controllers, terminal multiplexers, or a console boot ROM, and it
  can't boot a VMS distribution. If you want to run the real VMS
  operating system, use [SIMH](https://simh.trailing-edge.com), which
  does that very well. govax is compatible with VMS from the point of
  view of a user or a program. Its "operating system" is a small
  microkernel plus Go code that behaves as the VMS services do.
- **It doesn't include the VMS compilers or utilities.** There is no C,
  BASIC, or Pascal compiler. You can build programs in MACRO-32, and in
  FORTRAN and PL/I through the govax compilers, which generate MACRO-32
  and assemble it (see the [govax FORTRAN User's Manual](FORTRAN-MANUAL.md)
  and the [govax PL/I User's Manual](PLI-MANUAL.md)). Images built by other
  compilers on a real VAX will run if govax
  provides every run-time library routine they call (see [Running
  programs built on VMS](#running-programs-built-on-vms)).
- **It contains no DIGITAL, Compaq, HP, or VSI code or files.** govax is
  a clean-room implementation, written from DIGITAL's manuals and from
  the output that real VMS produced. Its system macro library
  (`STARLET.MLB`) and its tables of VMS symbols were written for govax.
  If you have the VMS library files, you can point govax at them (see
  [`vax.library`](#files-and-libraries)), but you don't need them.
- **It is a small, single-machine system.** One person uses it at a
  time, either as `SYSTEM` or as an account in the authorization file
  ([Accounts and logging in](#accounts-and-logging-in)). Batch jobs can
  run alongside the interactive session ([6.7 Batch
  queues](#67-batch-queues)), and files print on the host's printers
  ([6.12 Printing](#612-printing)). There is no networking (DECnet or
  TCP/IP), and no cluster.
- **Some VMS features are missing or simplified.** For example, there
  is no swapping, and no process dumps. Where govax knowingly
  differs from VMS, this guide says so, and `docs/DEVIATIONS.md` keeps
  the detailed list.

### Who it's for

- You have VAX programs (FORTRAN, PL/I, or MACRO-32 sources, or images and
  objects from a VAX) and want to run, study, or debug them.
- You want to learn or teach VAX assembly language and VMS programming
  with a fast edit-assemble-run cycle on a modern machine.
- You're curious about how VMS works inside. govax lets you watch page
  faults, working sets, the scheduler, and system services from the
  debugger.

---

## 2. Getting started

### Building govax

govax is written in Go. With Go 1.26 or later installed, you can build
it directly from a clone of the repository:

```sh
tools/build      # makes ./govax with version number injected into build
```

The binary is stripped of its symbol table and debugging information, and
its built-in files are compressed in it, which makes it about 30 MB rather
than 49. `tools/build -g` keeps the debugging information, for running govax
under a debugger such as `dlv`. A plain `go build ./cmd/govax` or `go install
./cmd/govax` works too, but makes a larger binary that reports version 0.0-0.

On Windows, `tools\build.ps1`, a PowerShell script, does the same and makes
`govax.exe` (`tools\build.ps1 -h` lists its options).

govax needs no other files. The files it reads at startup (its command
grammar, help text, startup procedure, microkernel, and libraries) are
built into the executable. The first time govax runs, it copies them to
a VAX disk called the *system volume*, where you can read and change
them ([The system volume](#the-system-volume)). govax runs on macOS,
Linux, and Windows.

### Your first session

Type `govax` with no arguments to get the console prompt. The first
time you do this, govax creates its root directory, which holds the
files of your govax system (see [The root directory of a
profile](#the-root-directory-of-a-profile)), and its system volume:

```text
$ govax
%GOVAX-I-ROOT, host root directory is "/Users/me/.govax/default_root"
govax 1.2-1075
%MOUNT-I-CREATED, container /Users/me/.govax/default_root/govax-system.dsk created as an RD54 volume labeled GOVAXSYS
%MOUNT-I-MOUNTED, GOVAXSYS mounted on _GOVAX$DUA0:
%SYSTEM-S-INIT, Kernel initialized

$
```

On later runs, it mounts the existing volume:

```text
$ govax
govax 1.2-1075
%MOUNT-I-MOUNTED, GOVAXSYS mounted on _GOVAX$DUA0:
%SYSTEM-S-INIT, Kernel initialized

$
```

Before the prompt appears, govax runs its startup procedure,
`SYS$MANAGER:STARTUP.COM`, from the system volume (see [What happens at
startup](#what-happens-at-startup)). The procedure configures 8 MB of
VAX memory, builds the page tables, loads and starts the microkernel,
and defines the terminal and null devices. The `%SYSTEM-S-INIT` message
reports that initialization is complete.

At the `$` prompt you type DCL commands, just as you do on VMS. Here
are some things to try:

```text
$ SHOW SYSTEM
GOVAX 1.0-280  on node MYMAC  20-OCT-2026 09:56:01.44  Uptime  0 00:00:00
  Pid    Process Name    State  Pri      I/O       CPU       Page flts  Pages
00000301 SYSTEM          CUR      4        0   0 00:00:00.04         7      7
$ X = 6 * 7
$ SHOW SYMBOL X
  X = 42   Hex = 0000002A  Octal = 00000000052
$ WRITE SYS$OUTPUT "Answer: ", X, " at ", F$TIME()
Answer: 42 at 20-OCT-2026 09:56:01.44
$ HELP
```

`HELP` lists every command and topic. `HELP DIRECTORY`, `HELP LINK`,
`HELP LEXICAL`, and so on describe each one in detail. The help text and
this guide cover the same material. Use the help text to look up a
qualifier quickly, and use this guide for fuller explanations and more
examples.

To leave govax, type `LOGOUT` at the `$` prompt.
Unless the configuration key `vax.console.exit` is explicitly set to
false, you can also type `EXIT` to leave govax silently. As on VMS,
`LOGOUT` reports the logout, and `LOGOUT/FULL` adds the accounting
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

The charged CPU time is the time govax spent executing the VAX
instructions of your process: the images you ran, and the system
services and library routines they called. The time the prompt waited
for you to type, and the time govax's own commands took (DIRECTORY,
MACRO, LINK, and the others are part of govax, not VAX images), is not
charged to any process. As on VMS, that time belongs to the null
process, which `SHOW SYSTEM` does not list; `govax --stats` reports it.

govax edits the line you type with the VMS line-editing keys (see [Line
editing](#line-editing)). The up and down arrows recall earlier
commands, and the `RECALL` command lists and recalls them by number or
by their first characters (see [section 6.11](#611-recalling-commands)).
govax saves the last 500 commands between sessions in
`history.txt` in the root directory (`~/.govax/default_root`). The debugger's `DBG>` prompt and the assembler's
`ASM>` prompt each recall their own commands, which are saved in
`debug_history.txt` and `asm_history.txt` in the same directory. The
console of a multiuser system keeps its history in the same files. A
user who logs in over SSH has a recall buffer for the session only, as
on VMS.

The history files leave out 2 kinds of line that can hold a password: a
command that has a `/PASSWORD` qualifier with a value, and a reply to
an INQUIRE command. The session that typed such a line still recalls
it.

When the configuration key `vax.console.history` is set to true, govax
keeps a separate history for each account in that account's login
directory instead: `SYS$LOGIN:GOVAX$HISTORY_DCL.DAT`,
`GOVAX$HISTORY_DEBUG.DAT`, and `GOVAX$HISTORY_ASM.DAT`. These are
ordinary files that only the owning account can read
(S:RWED,O:RWED,G,W). If the login directory isn't on a govax volume
(govax was started with `--system-file none`), or the volume can't be
written (another session holds the system volume), govax falls back to
the host files. The first SYSTEM session with the key set starts its
histories from the host files.

### Hello, world

Here is the classic first program, in MACRO-32. Put it in a file named
`hello.mar` in your current directory on your host computer (macOS,
Linux, or Windows):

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

Assemble, link, and run it. You can do this from your host shell:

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

Notice the `./` in front of each name. govax emulates a VMS system, so
a bare name such as `hello.mar` is treated as a Files-11 name: a file in
your default directory on a VAX disk. With no work volume configured
(see the next section), the default directory is `SYS$SYSROOT:[SYSMGR]`,
the SYSTEM account's home directory on the system volume. In this
example, `hello.mar` isn't on a VAX disk, so typing the bare name
produces an error such as:

```text
$ govax macro hello.mar
govax: SYSTEM-W-NOSUCHFILE, File hello.mar not found: ...
```

A name that contains a `/` is always a host path, so `./hello.mar`
means the file in the directory where you started govax. When the input
file is a host file, the output files (MACRO's object file, LINK's
image, and so on) are written to the same host directory.

Notice also the quotation marks at the `$` prompt. DCL converts
everything you type to uppercase unless it is quoted, and host file
names are often lowercase (and case-sensitive on Linux). The quotation
marks also prevent DCL from reading the `/` as the start of a qualifier.
The host subcommands quote their file names for you. Section 5 explains
how govax decides whether a name refers to a host file or to a file on
a VAX disk.

### Working on a VAX disk

You can keep your work in host files, as shown above. However, VAX
programs that use RMS (`$OPEN`, `$GET`, `$PUT`, ...) read and write only
files on Files-11 disk volumes, and VMS-style file names, versions, and
directories exist only there. govax stores a Files-11 volume in a single
host file called a *container*. The easiest way to get one is to have
govax create it at startup:

```sh
govax config set vax.default.volume.file="~/vax/work.dsk"
```

The next time govax starts, it creates the container if it doesn't
already exist, mounts it as `DUA1:` beside the system volume on `DUA0:`,
and sets your default directory to `DUA1:[WORK]`:

```text
$ govax
govax 1.2-1075
%MOUNT-I-MOUNTED, GOVAXSYS mounted on _GOVAX$DUA0:
%MOUNT-I-CREATED, container /Users/me/vax/work.dsk created as an RD54 volume labeled WORK
%MOUNT-I-MOUNTED, WORK mounted on _GOVAX$DUA1:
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

Names now work as they do on VMS: `HELLO` means `DUA1:[WORK]HELLO.MAR`
to `MACRO` and `DUA1:[WORK]HELLO.EXE` to `RUN`, and each new file is a
new version. The `COPY ... /HOST` command moves files between your host
and the volume in either direction. The volume is an ordinary ODS-2 disk
image, so command line tools that read and write ODS-2 images can also
work with the files in a govax container, and SIMH and other VAX
emulators can mount it.

### What happens at startup

Each time govax starts, it performs these steps:

1. Mounts the system volume on `DUA0:`, creating it on the first run
   ([The system volume](#the-system-volume)).
2. Puts the containers named by the `--attach` and `--attach-nowrite`
   command line options in their disk drives, and mounts those named by
   `--mount` and `--mount-write`. (Reels for tape drives go in after
   step 4, which defines the drives.)
3. Mounts the default volume, if `vax.default.volume.file` is set.
4. Runs `SYS$MANAGER:STARTUP.COM` from the system volume. This DCL
   command procedure is the govax equivalent of a system startup
   procedure. It:
   - defines the system logical names (`SYS$SYSTEM`, `SYS$LIBRARY`, ...),
   - sets the size of physical memory (`INITIALIZE/VAX`),
   - builds the page tables for the P0, P1, and S0 address regions and
     the stacks for each access mode (`INITIALIZE/MEMORY`),
   - assembles the microkernel, `SYS$SOURCES:KERNEL.ASM`, into memory
     (`ASM`) and runs its initialization (under control of the
     debugger, because govax can't run .EXE files until the kernel
     exists),
   - defines the terminal `TTA0:`, the null device `NLA0:`, the line
     printer `LPA0:`, and the tape drives, TU81s named `MUA0:` to
     `MUA3:` (as many as `vax.tape.drives` says),
   - installs the shareable images that govax supplies in `SYS$SHARE`
     (the run-time libraries `LIBRTL`, `LIBRTL2`, `MTHRTL`, `LBRSHR`,
     `SECURESHR`, `SECURESHRP`, `HFSRTL`, `DECC$SHR`, and `CMA$TIS_SHR`,
     the volume services `MOUNTSHR` and `DISMNTSHR`, and `FTNRTL`,
     `PLIGRTL`, `DCLSHR`, and `JSONRTL`) with `INSTALL ADD
     /OPEN/SHARED/HEADER_RESIDENT`, as VMS's startup installs its own, so that an
     image installed with privileges can use them,
   - and finally runs `SYS$MANAGER:SYSTARTUP_VMS.COM`, which is the
     place for your site-specific startup commands.
5. Installs the page file, if paging is on.
6. Runs your startup procedure, if `vax.startup.procedure` names one.
   Like STARTUP.COM, it runs as SYSTEM with every privilege.
7. Logs process 1 in to its account. The account is SYSTEM unless the
   `--user` command line option names another. From this point on the
   process uses that account's UIC, privileges, and quotas. govax
   doesn't ask for the account's password, even if it has one. The
   account's home directory becomes `SYS$LOGIN` and the
   default directory. At a terminal, govax reports when the account
   last logged in. In a session, if the account's password has expired,
   you must choose a new one before the login continues (see "Password
   and account expiration" in [Accounts and logging
   in](#accounts-and-logging-in)).
8. In a session (but not for a one-shot command), runs the login
   procedures: first `SYS$SYLOGIN`, then the account's login procedure,
   which is `SYS$LOGIN:LOGIN.COM` unless the account names a different
   one ([Accounts and logging in](#accounts-and-logging-in)).
9. Runs the command given on the govax command line and exits (the
   one-shot command form), or displays the `$` prompt to start a
   session.

You can change the memory sizes that STARTUP.COM uses with
configuration settings (see [Memory](#memory)), so you rarely need to
edit STARTUP.COM itself. Put your own commands in SYSTARTUP_VMS.COM or
in the procedure named by the `vax.startup.procedure` configuration
key. A server that should run whenever govax does is started there as a
detached process ([Starting a server at boot](#starting-a-server-at-boot)).

If you need to debug startup, you can run govax in a stripped-down
mode. With no system volume (`--system-file none`), govax runs its
built-in copy of STARTUP.COM, which uses the built-in kernel and defines
no system logical names. In this mode, a `startup.com` file in the
current directory or in a `--path` directory runs in place of the
built-in copy.

### Running a multiuser system

govax usually runs as a single-user console: you start it, you are
SYSTEM, and it ends when you log out. With the `--multiuser` option it
runs instead as a system that other people log in to with an SSH
client or a web browser, each as their own VMS account, while you watch
over it at the console. This section walks through setting up such a system and
running it from day to day, in the order in which you need each step.
Each step links to the reference sections that describe its commands
in full, chiefly [A multiuser system](#a-multiuser-system) in section 3.

#### 1. The first start

Start govax with `--multiuser` at a terminal window, and `--ssh` with
a TCP port: the port is where users' SSH clients connect:

```text
$ govax --multiuser --ssh 2222
%GOVAX-I-ROOT, host root directory is "/Users/me/.govax/default_root"
govax 1.2-1439
%MOUNT-I-CREATED, container /Users/me/.govax/default_root/govax-system.dsk created as an RD54 volume labeled GOVAXSYS
%MOUNT-I-MOUNTED, GOVAXSYS mounted on _GOVAX$DUA0:
%SYSTEM-S-INIT, Kernel initialized

%GOVAX-I-HOSTKEYMADE, a new SSH host key was made in /Users/me/.govax/default_root/ssh_host_ed25519_key
%GOVAX-I-LISTENING, listening for SSH logins at 127.0.0.1:2222
-GOVAX-I-HOSTKEY, host key SHA256:ITB5tl8Q72izaUdUhALdRyeg3XRQmF5dAqF/dDuB6M8
%GOVAX-W-NOREMOTE, no remote logins are permitted until remote accounts have passwords
```

The terminal window is now the system's console, `OPA0:`. govax runs
its startup procedures as it does for a single-user console, makes a
host key for the SSH listener the first time, and starts listening.
The warning `%GOVAX-W-NOREMOTE` means that no one can log in over SSH
yet: only an account with a password can, and SYSTEM has none.

No one is logged in at the console yet, and it waits, as a VMS
console does. Press Return, and log in as SYSTEM. Because SYSTEM has
no password yet, govax doesn't ask for one:

```text

Username: SYSTEM
	Welcome to GOVAX 1.2-1439 Emulating OpenVMS 7.1
$
```

`LOGOUT` at the console logs you out and leaves the system running;
press Return to log in again, as any user. To try the system with
nobody else able to log in, leave out `--ssh` (`govax --multiuser`):
the system runs with the console alone. To end it, shut it down (see
step 8).

#### 2. A password for SYSTEM

Give SYSTEM a password with `SET PASSWORD`. Because SYSTEM has no
password yet, press Return at the "Old password:" prompt. None of the
three passwords is displayed as you type it:

```text
$ SET PASSWORD
Old password:
New password:
Verification:
$
```

The new password must be 8 to 32 characters long: letters, digits,
`$`, and `_`. Case doesn't matter. The rules are described in [SET
PASSWORD](#set-password).

From now on the console asks for SYSTEM's password too. Anyone who
knows the password of an account that has SYSPRV can read and write
your host files (step 10). The next time govax starts, the NOREMOTE
warning is gone, because an account now has a password.

#### 3. The listener

By default govax listens only at the loopback address, `127.0.0.1`, so
only people logged in to this computer can connect. To accept
connections from the network, name the address with the port:

```text
$ govax --multiuser --ssh 0.0.0.0:2222
```

`0.0.0.0` means every network interface of the computer. Your host's
firewall must also let connections in to the port.

Send your users the host key's fingerprint, the `SHA256:...` line that
govax displays when it starts. The first time a user connects, the SSH
client displays the fingerprint and asks whether to trust it. A user
who checks it against yours knows that they reached your system. The
key is kept in `ssh_host_ed25519_key` in the root directory; keep the file private,
and keep it when you upgrade or move govax, or every client warns its
user that the key has changed. [Logging in with an SSH
client](#logging-in-with-an-ssh-client) describes what users see.

Users can also log in from a web browser, at a VT100 terminal on a web
page. Add `--web` with another port, and the address too to accept
browsers from the network:

```text
$ govax --multiuser --ssh 0.0.0.0:2222 --web 0.0.0.0:8443
```

`--web` works without `--ssh` too, for a system that users reach only
from a browser. To start the system this way every time without typing
the options, put them in the profile (step 7).

The users open the address in a browser, with your computer's name
(`https://vaxhost:8443/`), and press Return to log in. Off the loopback
address the server speaks HTTPS with a certificate that govax makes,
whose fingerprint it displays as it does the host key's: send it to
your users as well. [The web server](#the-web-server) describes the
page, its keys, and the certificate.

#### 4. Accounts for users

Create an account for each user with `@SYS$MANAGER:ADDUSER`. The
procedure asks for each detail and offers a default for most of them.
Give the account a password, which is not displayed as you type it:

```text
$ @SYS$MANAGER:ADDUSER
Username: smith
Owner (the user's full name): Jane Smith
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
On a multiuser system, SMITH can also log in with an SSH client.
Its password is pre-expired: the first login asks for a new one.
```

Consider the following as you create accounts:

- **The home device.** ADDUSER offers the default volume, which govax
  mounts at startup when `vax.default.volume.file` names a container
  (see [Working on a VAX disk](#working-on-a-vax-disk)). Users' files
  belong on a volume of their own like this one, not on the system
  volume.
- **The UIC.** Users who share files should share a UIC group. Users who
  shouldn't see each other's files belong in different groups.
- **The privileges.** A plain user needs only TMPMBX and NETMBX. Don't
  grant SYSPRV to anyone whom you wouldn't trust with your own host
  account (step 10). Grant OPER to a user who is to help you run the
  system: it lets them use REPLY and SET LOGINS.
- **The password.** Tell the user the password by a private route. It
  is *pre-expired*: at the first login, the user must choose a new one,
  which only they know. After that, a password expires after 90 days,
  and the user must choose another (see "Password and account
  expiration" in [Accounts and logging in](#accounts-and-logging-in)).
- **Limits.** `AUTHORIZE MODIFY SMITH/MAXJOBS=2` keeps one account from
  taking every terminal. `vax.multiuser.maxusers`, 8 by default, limits
  the number of users in all (see [Making room for
  users](#making-room-for-users)).

The user then logs in with an SSH client. At the first login, the
user chooses a new password:

```text
$ ssh -p 2222 smith@vaxhost
(smith@vaxhost) Password:
	Welcome to GOVAX 1.2-1439 Emulating OpenVMS 7.1

Your password has expired; you must set a new password to log in


New password:
Verification:

$
```

Users change their passwords themselves with `SET PASSWORD`. To set a
password that a user has forgotten, use `AUTHORIZE MODIFY
SMITH/PASSWORD=...`, which pre-expires it again. To remove an account,
use `AUTHORIZE REMOVE`. [Accounts and logging
in](#accounts-and-logging-in) describes AUTHORIZE, and [Accounts for SSH
users](#accounts-for-ssh-users) lists the accounts that can't log in
over SSH.

#### 5. Site startup and shutdown procedures

Put the commands that set up the system for its users in
`SYS$MANAGER:SYSTARTUP_VMS.COM`, which govax runs at every start
([STARTUP.COM and SYSTARTUP_VMS.COM](#startupcom-and-systartup_vmscom)).
Add your commands before the procedure's last line, `$ exit`. For
example:

```text
$ DEFINE/SYSTEM/EXECUTIVE_MODE SYS$ANNOUNCE "Authorized users only"
$ DEFINE/SYSTEM SYS$WELCOME "Welcome to the project VAX"
$ MOUNT/CONTAINER="/Users/me/vax/project.dsk"/SYSTEM DUA2:
$ exit
```

- `SYS$ANNOUNCE` is the banner that an SSH client displays before it
  asks for the password: a good place for a notice of who may use the
  system.
- `SYS$WELCOME` replaces govax's welcome line at the start of each
  session.
- `MOUNT/SYSTEM` mounts a volume that every user can reach, as the
  volumes that govax mounts itself are. Its files are protected by
  their own protection codes, as on VMS. A new volume's master
  directory, `[000000]`, can't be listed by ordinary users, so create
  a directory for them in it, owned by their group: `CREATE/DIRECTORY
  DISK$PROJECT:[SHARED]/OWNER=[200,1]/PROTECTION=(G:RWE)`.

Put the commands that tidy up at the end in
`SYS$MANAGER:SYSHUTDWN.COM`, which govax runs as SYSTEM while the system
shuts down, after every user has been logged out (see [Shutting
down](#shutting-down)). Make sure that it never waits for input.

#### 6. Watching the system

The console is where you see what the system is doing:

```text
$ SHOW USERS/FULL
      OpenVMS User Processes at  7-DEC-2026 15:35:00.88
    Total number of users = 2,  number of processes = 2

 Username Process Name    PID     Terminal
 SMITH    SMITH         00000303  TTA0:
 SYSTEM   SYSTEM        00000302  OPA0:
$ SHOW SYSTEM
GOVAX 1.2-1439  on node MYMAC   7-DEC-2026 15:35:00.88  Uptime  0 00:00:00
  Pid    Process Name    State  Pri      I/O       CPU       Page flts  Pages
00000301 JOB_CONTROL     HIB      4        0   0 00:00:00.00         7      7
00000302 SYSTEM          CUR      9       37   0 00:00:00.00         1      7
00000303 SMITH           LEF      9       30   0 00:00:00.00         1      7
```

- `SHOW USERS` lists who is logged in, and `SHOW SYSTEM` lists every
  process, including subprocesses (marked `S` in a last column) and
  batch jobs (marked `B`). `JOB_CONTROL` is process 1, which has no
  terminal in a multiuser system. SHOW SYSTEM's qualifiers choose the
  processes: `/BATCH`, `/INTERACTIVE`, `/NETWORK`, and `/SUBPROCESS`
  list only the kinds given (their negative forms leave theirs out),
  and `/PROCESS=name`, `/IDENTIFICATION=pid`, `/OWNER_UIC=uic`, and
  `/STATE=state` narrow the list; `/NOHEADING` leaves out the first two
  lines (`HELP SHOW SYSTEM`).
- `SHOW TERMINAL TTA0:` shows a user's terminal, and its size, which
  follows the user's window.
- `SET CONTROL=T` lets Ctrl/T display a status line for the process
  at your terminal (see [Ctrl/T](#ctrlt)).
- The console is an *operator terminal*: OPCOM displays operator
  messages there, such as a user's `REQUEST` and the security alarms of
  break-in evasion. Another user who holds OPER can make their terminal
  an operator terminal too, with `REPLY/ENABLE`. OPCOM also writes each
  message to `SYS$MANAGER:OPERATOR.LOG` (see [Messages between the
  operator and users](#messages-between-the-operator-and-users)).
  While no one is logged in at the console, the messages appear there
  all the same, on lines of their own.

A system with no console (`--headless`) writes a line to its standard
output for each login, each refused login, and each operator message
(see [A system with no console](#a-system-with-no-console)).

#### 7. Users and their sessions

You can reach users at their terminals and manage their sessions from
the console:

- `REPLY/ALL "text"` sends a message to every terminal, and
  `REPLY/USERNAME=SMITH "text"` to one user's terminals. `REPLY/TO`
  answers a request that a user made with `REQUEST/REPLY` (see
  [REPLY](#reply)).
- `SET LOGINS/INTERACTIVE=0` keeps new users from logging in, for
  example before maintenance. An account with OPER can still log in.
  `SET LOGINS/INTERACTIVE=8` lets them in again:

  ```text
  $ SET LOGINS/INTERACTIVE=0
  %SET-I-INTSET, login interactive limit = 0, current interactive value = 1
  ```

  A user who then tries to log in sees `Logins are currently disabled;
  try again later`, as VMS shows it (the condition is
  `LOGIN-F-LOGDISABL`).
- `STOP/IDENTIFICATION=00000303` ends a session, using the PID that
  `SHOW USERS/FULL` displays. The user's SSH client is disconnected.
- After too many failed passwords from one address, govax refuses
  every login from it for a few minutes, even with the right password
  (*break-in evasion*). Each case is a security alarm at the console.
  A user who is caught by it must wait, or you can end it: `SHOW
  INTRUSION` displays the sources that govax is counting, and
  `DELETE/INTRUSION_RECORD "192.0.2.7::SMITH"` forgets one. [Failed
  logins and break-in evasion](#failed-logins-and-break-in-evasion)
  gives the rules and the settings that change them.
- `vax.multiuser.idle`, a number of minutes, closes a session that
  waits for input for that long. The user is warned one minute before.

#### 8. Shutting down

Use SYSMAN's `SHUTDOWN NODE`, as VMS's system manager does. It warns
every user, and warns them again as the minutes run out:

```text
$ MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=10/REASON="New disks"
%SYSMAN-I-SHUTDOWN, SHUTDOWN request sent to node GOVAX
```

At 0 minutes each user's session is logged out, SYSHUTDWN.COM runs, the
operator log is closed, and govax exits ([Shutting down with warnings:
SHUTDOWN NODE](#shutting-down-with-warnings-shutdown-node)). `LOGOUT`
at the console only logs you out, and the system stays up; a system
that you are testing can make it shut the system down at once
([Shutting down](#shutting-down)).

To run the system as a service, start it with no terminal: for
example, from your host's service manager, or with `nohup govax
--multiuser --ssh 0.0.0.0:2222 > govax.log &`. It then has no console
session; `--headless` asks for none at a terminal too. Stop
it with a single SIGTERM, which shuts it down in the same way. govax
also shuts down cleanly when the console's terminal window is closed
(SIGHUP).

[Running govax as a service](GOVAX-AS-A-SERVICE.md) has the setup for
macOS, Ubuntu Linux, and Windows.

To start the system with no options, give it a profile of its own that
sets `vax.multiuser.default`, `vax.multiuser.ssh` or `vax.multiuser.web`
(or both), and `vax.multiuser.headless` (see [A server
profile](#a-server-profile)). Then `govax --profile server` starts it.

#### 9. Looking after the data

Everything that the system keeps is in host files, most of them in
its root directory, `~/.govax/default_root`:

- the containers of the volumes: the system volume,
  `govax-system.dsk`, and those of the default volume and of the
  volumes that you mount;
- the authorization file, `sysuaf.json`, which holds the accounts and
  their passwords' hashes;
- the queue file, `qman.json`, and the host key.

The simplest backup is a copy of these files while govax isn't
running. To back up users' files while the system runs, use BACKUP at
the console to write a save set to the host:

```text
$ BACKUP DUA1:[*...]*.*;* "/Users/me/backups/users.bck"/SAVE_SET
```

`[*...]` names every directory below the master directory. A save that
starts at `[000000...]` also saves the master directory and the
volume's reserved files, four of them as headers only. Restore files
from the save set with BACKUP (see [BACKUP](#backup)).

Shut govax down cleanly rather than killing it. govax writes a volume's
allocation bitmaps as it allocates, but it writes freed blocks and file
headers back only when an operation ends, so a volume of a govax that
was killed, or forced to exit by a second signal, can be left with
blocks or file headers that are marked in use but belong to no file, or
with a file that no directory names, as a VMS disk is after a crash.
Check and repair the volume before you mount it again, with the host
command (see [ANALYZE/DISK_STRUCTURE](#analyzedisk_structure)):

```text
$ govax analyze --disk-structure --repair /Users/me/govax/work.dsk
```

#### 10. A security checklist

Before you let other people log in, check the following (see [Security
of a multiuser system](#security-of-a-multiuser-system)):

- **The address.** govax listens only at the loopback address unless
  you name another, for SSH and for the web server alike. Open it to
  the network only if you mean to, and only through your host's
  firewall.
- **The web server's certificate.** Off the loopback address, the web
  server speaks HTTPS. Give your users the certificate's fingerprint,
  or give govax a certificate that their browsers already trust
  ([SECURITY.md](SECURITY.md), section 6.1, gets one from Tailscale). Behind
  a proxy, set `vax.web.proxy` (see [The web server](#the-web-server)).
- **Passwords.** Every account that can log in over SSH or from a
  browser has a password
  that only its user knows. Accounts that you don't use are flagged
  DISUSER (`AUTHORIZE MODIFY name/FLAGS=DISUSER`).
- **The host.** Leave `vax.multiuser.host` false, its default. Then no
  one who logs in with SSH or from a browser can reach your host files,
  even with SYSPRV.
- **Privileged accounts.** Set `vax.multiuser.unprivileged` to true if
  you can manage the system at the console. Privileged accounts, SYSTEM
  included, then log in at the console only, and no remote user can
  change what a console session runs (see [Privileged accounts and
  remote logins](#privileged-accounts-and-remote-logins)).
- **The host account.** Run govax as a host account of its own, never
  as root. A multiuser system refuses to start as root unless you give
  `--allow-root`.
- **SYSPRV.** An account that holds SYSPRV can read and write your host
  files, as the host user who runs govax, and can run a host editor: at
  the console always, and remotely when `vax.multiuser.host` is true.
  Grant it only to people whom you trust with your own host account. In
  a multiuser system, host files always require SYSPRV, whatever
  `vax.sysprv.host` is set to.
- **Idle sessions.** Set `vax.multiuser.idle`, so that a session left
  open doesn't stay logged in. A system that listens warns at its start
  while it is 0 (`%GOVAX-W-NOIDLE`).
- **Disk space.** Give users their own volumes, or put disk quotas on
  a volume they share, so that one user can't fill it (see [Disk
  quotas](#disk-quotas)).
- **The configuration.** In a multiuser system, only users with SYSPRV
  can read the configuration, which names your host files, unless you
  set `vax.sysprv.fconfig` to false.

[SECURITY.md](SECURITY.md) explains the risks behind this checklist,
the configuration keys that decide a system's exposure, how govax keeps
its files on the host, and a fuller set of practices for a system open
to the internet.

---

## 3. The govax command line

### Forms

```text
govax [global-options]                          interactive session
govax [global-options] vms-command [args...]        one DCL command, then exit
govax [global-options] govax-command [options] [args...]
```

With no command, govax starts an interactive session. Any other text on
the command line that isn't a govax subcommand is treated as a DCL
command: govax starts, mounts its system volume, runs STARTUP.COM, runs
that one command, and exits. The subcommands described below start govax
the same way, so they also find the libraries on the system volume,
including FTNRTL and PLIGRTL, the run-time libraries of the FORTRAN and
PL/I compilers.

```text
$ govax show system
GOVAX 1.2-1075  on node MYMAC  20-OCT-2026 10:10:37.70  Uptime  0 00:00:00
  Pid    Process Name    State  Pri      I/O       CPU       Page flts  Pages
00000301 SYSTEM          CUR      4        0   0 00:00:00.01         6      6
$ govax console 'write sys$output f$getsyi("HW_NAME")'
VAX (govax)
```

`console` is the name of the default subcommand. You need to type it
only when the verb of the DCL command is the same as the name of a govax
subcommand.

Remember that your host shell processes the command line first. Quote
anything that contains `$`, quotation marks, brackets, or other
characters that your shell treats specially, as in the second example.

### Subcommands

The subcommands are shortcuts for DCL commands. They take host-style
options and are intended for scripts and makefiles. Each subcommand
quotes its file names for you, which preserves their case.

| Subcommand | DCL command it runs | Purpose |
| --- | --- | --- |
| `govax console CMD...` | `CMD` | Run one DCL command (the default). |
| `govax run IMAGE [text...]` | `RUN IMAGE` | Run an image. Any words after the image name are its command text, which the image reads with `LIB$GET_FOREIGN`. |
| `govax fortran SOURCE...` | `FORTRAN SOURCE,...` | Compile FORTRAN source files into object modules (and, with `--macro`, MACRO-32 source files). |
| `govax pli SOURCE...` | `PLI SOURCE,...` | Compile PL/I source files into object modules (and, with `--macro`, MACRO-32 source files). |
| `govax macro SOURCE...` | `MACRO SOURCE,...` | Assemble MACRO-32 source files. |
| `govax message SOURCE...` | `MESSAGE SOURCE,...` | Compile message source files into one object module. |
| `govax link OBJECT...` | `LINK OBJECT,...` | Link object modules into an image. |
| `govax library LIB [INPUT...]` | `LIBRARY LIB INPUT,...` | Create, change, list, or extract from a library. |
| `govax analyze FILE...` | `ANALYZE/OBJECT` or `/IMAGE` | Describe object or image files. |
| `govax analyze --disk-structure CONTAINER...` | `ANALYZE/DISK_STRUCTURE` | Check, and with `--repair` repair, the volume in a container file that no govax has mounted. |
| `govax tape list FILE...` | | List what is on tape images (simh's `.tap` files): records, tape marks, and where the data ends. |
| `govax tape check FILE...` | | Check that tape images are well-formed; the exit status is 1 if one isn't. |
| `govax tape create FILE...` | | Make blank tape images (`--replace` to replace a file that exists). |
| `govax tape trim FILE...` | | Remove the stale bytes after the end of a tape image's data. |
| `govax tape files FILE...` | `DIRECTORY MUA0:` | List the files on labeled tapes (`--full` for `DIRECTORY/FULL`'s form). |
| `govax tape extract FILE [DIR]` | `COPY MUA0:*.* DIR` | Copy the files on a labeled tape to a host directory (`--select NAME` to copy only some). |
| `govax tape build FILE LABEL [HOST...]` | `INITIALIZE`, then `COPY` | Make a labeled tape and copy host files to it (`--binary` for 512-byte records, `--replace` to replace a file that exists). |
| `govax tape add FILE HOST...` | `COPY HOST MUA0:` | Copy host files to the end of a labeled tape (`--binary` as for `build`). |
| `govax script --command CMD FILE` | | Run the terminal script `FILE` against a host program, `CMD`, on a pseudo-terminal, not against govax (macOS and Linux; see [Terminal scripts](#14-terminal-scripts)). |
| `govax config ...` | | View and change the configuration (section 4). |
| `govax help` | | Show the command-line help. |
| `govax version` | | Show the govax version. |

`govax help` doesn't list `script` and `probe`, which are tools for
testing govax against VMS; `docs/SCRIPTING.md` describes them.

The options for each subcommand mirror the DCL qualifiers. To list
them, use `govax SUBCOMMAND --help`:

```text
govax run [--debug | --no-debug] IMAGE [text...]

govax fortran [--object | --object-file FILE | --no-object] [--macro FILE | --no-macro]
              [--extend-source] [--d-lines]
              [--continuations N] [--no-i4] [--g-floating] [--align VALUE | --no-align]
              [--optimize | --no-optimize] [--list | --list-file FILE] [--show KEYS]
              [--cross-reference] [--check KEYS] [--warnings KEYS] [--standard KEYS]
              [--debug KEYS] [--no-f77]
              SOURCE...

govax pli [--object FILE | --no-object] [--macro FILE | --no-macro]
          [--list | --list-file FILE] [--show KEYS] [--cross-reference]
          [--check KEYS] [--no-warnings] [--error-limit N]
          [--machine-code PLACE] [--debug KEYS]
          [--variant STRING] [--g-float] [--optimize | --no-optimize]
          SOURCE...

govax macro [--object FILE | --no-object] [--list | --list-file FILE]
            [--show OPTS] [--no-show OPTS] [--cross-reference]
            [--cross-reference-kinds KINDS] [--enable FUNCS]
            [--disable FUNCS] [--debug OPTS | --no-debug]
            [--library MLB]... SOURCE...

govax message [--object FILE | --no-object] [--list | --list-file FILE]
              [--no-symbols] [--no-text] [--file-name FILE] SOURCE...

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

govax analyze --disk-structure [--list] [--repair] [--usage FILE]
              [--homeblocks] [--read-check] [--record-attributes]
              CONTAINER...

govax tape list [--all] FILE...
govax tape check FILE...
govax tape create [--replace] FILE...
govax tape trim FILE...
govax tape files [--full] FILE...
govax tape extract [--select NAME] FILE [DIRECTORY]
govax tape build [--binary] [--replace] FILE LABEL [HOST-FILE...]
govax tape add [--binary] FILE HOST-FILE...
```

For example:

```text
$ govax macro --list --cross-reference ./prog.mar
$ govax link --map --full --options ./prog.opt ./prog.obj
$ govax run ./echo.exe Hello there, '"Mixed Case"'
Hello there, "Mixed Case"
```

The `tape` subcommands work on tape image files on the host, with no
VAX running. A tape image is a sequence of records (each one block that
a program wrote) and tape marks (the separators between files). `list`
shows them, joining runs of records of one size unless you give
`--all`, and shows where the tape's data ends. Bytes after that point
are stale: a tape rewritten from the start leaves the old bytes after
the new data, as a real tape would, and no read reaches them. `trim`
removes them:

```text
$ govax tape list reel.tap
reel.tap: 6977 bytes
      Offset  Object
           0  2 records of 80 bytes
         176  tape mark
         180  3 records of 2048 bytes
        6348  record of 512 bytes
        6868  tape mark
        6872  record of 80 bytes
        6960  tape mark
        6964  tape mark
        6968  end of data: an end-of-medium marker
              9 bytes after it, never read

  7 records (6896 bytes of data), 4 tape marks
  Record sizes: 80 (3), 512 (1), 2048 (3)
$ govax tape trim reel.tap
reel.tap: 9 bytes trimmed after an end-of-medium marker at offset 6968; now 6968 bytes
```

The other four subcommands work with the files on a labeled tape, the
kind that `INITIALIZE` writes and `MOUNT` mounts without `/FOREIGN`.
They use the same code as `DIRECTORY` and `COPY` on the VAX. A tape
that `build` writes is the tape that `COPY` would write. A tape that
VMS wrote reads the same way here as it does on VMS.

`build` makes a new tape with the volume label you give, then copies
each host file to it. A text file becomes variable-length records, one
line each, with carriage return carriage control. With `--binary`, each
file's bytes become 512-byte fixed-length records, and the last record
is padded with zeros. An object file (`.OBJ`) keeps its records. `add` copies
more host files to the end of a tape. `files` lists the tape's files.
`extract` copies them to a host directory, and each file is named
`NAME.TYPE` as it is on the tape:

```text
$ govax tape build week1.tap WEEK1 notes.txt report.txt
week1.tap: volume WEEK1 initialized
"notes.txt" copied to MUA0:[]NOTES.TXT;1
"report.txt" copied to MUA0:[]REPORT.TXT;1
$ govax tape files week1.tap
week1.tap: volume WEEK1

Directory MUA0:[]

NOTES.TXT;1         REPORT.TXT;1

Total of 2 files.
$ govax tape extract week1.tap restored --select 'N*.*'
MUA0:[]NOTES.TXT;1 copied to "restored/NOTES.TXT"
```

The device name `MUA0:` in the listing is the drive that the tape is
in while the command runs. These commands run no VAX, so the tape is
in a drive of their own.

### Global options

Global options precede the subcommand or command.

| Option | Meaning |
| --- | --- |
| `--mount DEV=FILE`, `-m` | Mount the container `FILE` read-only on device `DEV`. The mount happens after the system volume is mounted and before anything else. A device name with no unit number (`DUA`) selects the first unit on that controller that has nothing mounted on it. This option can be repeated. |
| `--mount-write DEV=FILE` | Mount the container for reading and writing. This option can be repeated. |
| `--attach DEV=FILE` | Put the container `FILE` in drive `DEV` and leave its volume unmounted, as SYSMAN's `CONTAINER ATTACH` does, so that a `MOUNT DEV: label` in a command procedure finds it ([Containers in drives](#containers-in-drives)). The container stays in the drive across `DISMOUNT`. Like `--mount`, it needs no privilege and ignores `containers.json`. This option can be repeated. |
| `--attach-nowrite DEV=FILE` | The same, with the drive write-locked: every mount of the volume is read-only. |
| `--attach-create DEV=FILE` | Put the reel `FILE` in tape drive `DEV`, making it blank (an empty file) if it doesn't exist. `--attach` and `--attach-nowrite` take tape drives too; a reel goes in after `STARTUP.COM` has defined the tape drives ([Containers in drives](#containers-in-drives)). |
| `--attach-step DEV=FILE` | Put the reel `FILE` in tape drive `DEV` as the first reel of a series that the drive's stacker loads in turn, as `CONTAINER ATTACH/STEP` does ([Files on a tape](#files-on-a-tape)). |
| `--attach-step-create DEV=FILE` | The same, with each reel of the series made blank if its file doesn't exist. |
| `--vault DIR` | Turn on the vault, govax's automated operator for tapes, with its directory `DIR`, for this run (see **The vault** in [Files on a tape](#files-on-a-tape)). A relative path is from the root directory of the profile. It overrides the `vax.vault.path` configuration key, and `--vault none` turns the vault off. |
| `--system-file FILE` | Use `FILE` as the system volume's container for this run, instead of the one named by `vax.default.system.file` (by default, `govax-system.dsk` in the root directory of the profile). A relative path is from the current directory. The value `none` starts govax with no system volume, using its built-in files. |
| `--system-device DEV` | Mount the system volume on device `DEV` (by default, `DUA0`). |
| `--user NAME`, `-u` | Log process 1 in to the account `NAME` instead of SYSTEM ([Accounts and logging in](#accounts-and-logging-in)). govax doesn't ask for the account's password. With `--multiuser`, `--user` (or the `GOVAX_DEFAULT_USER` environment variable) names an account to log in at the console at boot, without it the console waits for a login, and `vax.default.user` is ignored; `--user` then needs a console with a terminal, and when `vax.console.logout.shutdown` is true, the account must be authorized SYSPRV or SETPRV. |
| `--multiuser` | Run a multiuser system instead of a console. It takes no value: `--ssh` and `--web` say where users log in, and with neither the system has the console alone. See [A multiuser system](#a-multiuser-system). The `vax.multiuser.default` configuration key makes a profile start a multiuser system without it, and `--multiuser=false` overrides the key (see [A server profile](#a-server-profile)). |
| `--ssh [ADDRESS:]PORT` | With `--multiuser`, let users log in with an SSH client at `PORT`, at `ADDRESS` (by default `127.0.0.1`, this computer alone). The `vax.multiuser.ssh` configuration key can supply it, and `--ssh 0` turns off the listener that the key names. |
| `--web [ADDRESS:]PORT` | With `--multiuser`, serve a web terminal at `PORT`, for users to log in from a browser, beside the SSH listener (at another port) or alone. See [The web server](#the-web-server). The `vax.multiuser.web` configuration key can supply it, and `--web 0` turns off the listener that the key names. |
| `--verbose` | With `--web`, report every request that the web server refuses, and its connections and logins, to the console as they happen (see **Refused requests** in [The web server](#the-web-server)). It has no configuration key and no short form (`-v` is `--version`). |
| `--allow-root` | Let a multiuser system run as the host's root account. Without it, `--multiuser` refuses to start as root: run govax as a host account of its own instead (see [docs/SECURITY.md](SECURITY.md), section 6). On Windows, root is a process that runs elevated ("Run as administrator"). It has no configuration key. |
| `--repair-permissions` | In a multiuser system, make every host file that the start checks owner-only, those outside the profile's root too. Without it, govax repairs only `~/.govax` and the root, and reports the rest (see [docs/SECURITY.md](SECURITY.md), section 4.3). On Windows, whose files have no such modes, the start makes no check and reports `%GOVAX-I-NOMODECHECK`. The option never changes the owner of a file or a directory above a file, which the start only reports. It has no configuration key. |
| `--headless` | With `--multiuser`, run the system with no console session even when govax is in the foreground at a terminal. A system started with no terminal, or as a background job, has no console session without it. See [A system with no console](#a-system-with-no-console). The `vax.multiuser.headless` configuration key can supply it, and `--headless=false` overrides the key. |
| `--script FILE` | Run the terminal script `FILE` at the console: govax boots as usual, but the console is a virtual VT100 that the script types at, and everything the console is sent is written to a capture. govax exits with status 0 if every wait and check in the script was met, and 1 otherwise. `--script` can't be used with `--multiuser` or with a command. See [Terminal scripts](#14-terminal-scripts). |
| `--script-output FILE` | With `--script`, write the capture to `FILE`. By default it is the script's name with the type `.out`. |
| `--system-initialize` | Re-create the system volume from the current built-in files. |
| `--system-refresh` | Compare the system volume's files with the built-in files at this start, and update them, even if nothing seems to have changed since the last comparison (see [When govax is upgraded](#when-govax-is-upgraded)). |
| `--path DIR,...` | Search these host directories for files that govax and its commands name (grammars, `@` procedures, MACRO sources, ...). The directories are searched after the name as given and before the copies on the system volume. |
| `--profile NAME` | Use the configuration profile `NAME` instead of the default profile (section 4). |
| `--instruction-limit N`, `-i` | Stop a program after it has executed `N` VAX instructions. |
| `--time-limit D`, `-t` | Stop a run after the elapsed time `D` (`10s`, `2m`, ...). |
| `--stats`, `-s` | When govax exits, display statistics: instructions executed, the CPU time charged to processes and the null process's time (the rest of the uptime), memory accesses, paging statistics, and Go host memory use. |
| `--log host` | Log each lock that govax takes on its host files (see [the host log](#which-session-has-a-file-the-host-log)). |
| `--log-file FILE` | Also write the lines of the host log to `FILE`, in place of anything that it holds. |
| `--cpu-profile FILE` | Write a Go CPU profile of govax itself. This option is for govax developers; see `docs/PERFORMANCE.md`. |
| `--version`, `-v` | Show the version. |
| `--help`, `-h` | Show help. |

The limits apply only to your commands, not to STARTUP.COM. They guard
against a program that loops forever while govax is running unattended,
for example in a test script.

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
| 0 | The command succeeded. For `RUN`, the image's exit status was a success status. |
| 1 | The command failed, and its message has been displayed. |
| 1 | With `--script`, a wait or check in the script wasn't met, or the script couldn't be read. |
| 124 | `--instruction-limit` or `--time-limit` stopped the run. (124 is the status that the Unix `timeout` command uses.) |

A makefile or shell script can therefore use govax like any other tool:

```sh
govax macro ./prog.mar && govax link ./prog.obj && govax run ./prog.exe
```

On macOS and Linux, govax also ends when the host sends it SIGTERM or
SIGHUP. The host sends SIGHUP, for example, when you close the terminal
window that govax runs in. govax then ends as `EXIT` ends it, without
asking any questions:

- A program that is running stops, as it does for Ctrl/C.
- Any batch jobs that are executing are ended (see [Restarting jobs
  when govax stops](#restarting-jobs-when-govax-stops)).
- The volumes are dismounted, so that their pending writes reach their
  containers.
- The exit status is 0.

A second signal, while govax is still ending, makes govax exit
immediately with status 1. A signal that arrives within a second of the
first counts as the same one: a wrapper such as `timeout` or a service
manager often delivers a signal twice. A multiuser system ends with status 0 when
it shuts down as asked and with status 1 when the system fails (see
[Shutting down](#shutting-down)).

### Control keys

govax handles control keys the way VMS does, at the console of
single-user govax, at the console of a multiuser system, and in the
sessions that users log in to:

| Key | At a prompt | While a program or command runs |
| --- | --- | --- |
| **Ctrl/C** | Cancels the line being typed, and displays `Interrupt`. | Interrupts the program or command and returns to the prompt it was started from (`$` or `DBG>`). If the program has enabled a Ctrl/C AST, the AST is delivered instead. |
| **Ctrl/Y** | Cancels the line being typed, and displays `Interrupt`. | Interrupts the program, and DCL displays its prompt with the program paused (see below). A command that DCL runs itself is interrupted, as by Ctrl/C. If the program has enabled a Ctrl/Y AST, the AST is delivered instead. In a command procedure, DCL handles Ctrl/Y; see [Ctrl/Y in procedures](#ctrly-in-procedures). |
| **Ctrl/Z** | At the `$` prompt, displays `Exit` and prompts again. At `DBG>` it is the same as `EXIT`, and at `ASM>` the same as `.END`. | Signals end of file to the program's read operation (`RMS$_EOF`), and displays `Exit`. |

A Ctrl/C or Ctrl/Y that you type after you press Return, before the
command has started its program, interrupts that command.

govax displays `Interrupt` and `Exit` in reverse video, as VMS does.
Neither Ctrl/C nor Ctrl/Y ends govax: `LOGOUT` does. At the console of
single-user govax, a second Ctrl/Y exits govax immediately if the first
one has had no effect, which is a way out of a govax command that never
finishes. A multiuser system has no such key; its way out is a signal
(see [Shutting down](#shutting-down)).

`SET NOCONTROL=Y` disables Ctrl/Y. `HELP KEYS` has the details,
including how the keys are passed to a subprocess that `SPAWN` is
waiting for. **Ctrl/T**, after `SET CONTROL=T`, shows a line about the
process the terminal is attached to (see [Ctrl/T](#ctrlt)).

Outside a command procedure, Ctrl/Y interrupts a running program, and
DCL displays its prompt with the program paused, at the console and in
a multiuser session or a subprocess alike:

- Commands that DCL runs itself, such as `SHOW SYMBOL` or `WRITE`, run
  while the program waits.
- `CONTINUE` resumes the program.
- `DEBUG` resumes the program under the debugger, stopped where it was,
  at the `DBG>` prompt. A Ctrl/Y during the debugger's `GO` or `STEP`
  displays the `$` prompt too, and `DEBUG` there returns to `DBG>`.
- `EXIT` ends the program. The program exits as if it had called `$EXIT`
  with the status SS$_CLIFRCEXT, so its exit handlers run first.
- `STOP` ends the program at once. Its exit handlers do not run.
- A command that runs a program, such as `RUN`, ends the paused program
  first, as `EXIT` does, and then runs.

After `EXIT`, `$STATUS` remains as the previous command left it. After
`STOP`, `$STATUS` is `%X00000001`.

The keys that edit a line are described in [Line editing](#line-editing).

### Ctrl/T

After `SET CONTROL=T`, Ctrl/T shows one line about the process the
terminal is attached to (a subprocess, while `SPAWN` waits for one):

```text
$ SET CONTROL=T
$ WAIT 00:00:10
GOVAX::ALICE 23:48:25   (DCL)   CPU=00:00:00.00 PF=1 IO=5 MEM=7
```

The fields are the node and the process name, the time, the image that
is running (its file name, cut to nine characters, or `(DCL)` at DCL),
the CPU time the process has used, its page faults, its direct and
buffered I/O operations added together, and the pages of its working set.
As on VMS, each line written to the terminal is one I/O, DCL's own and a
command's (a message of two lines is two), each line read at a prompt is
one, and so is the Ctrl/T line itself: typed twice at the prompt, the
second line's `IO=` is one more than the first's. A message you send
with REPLY counts one for each terminal that shows it. A command VMS runs as a
separate image (SHOW, HELP, REPLY) counts its lines here, but not the
few I/Os the image's own start-up costs on VMS.
A line being typed is shown again below it, so you can go on typing.
The line is a broadcast of class DCL: `SET BROADCAST=NODCL` or `SET
TERMINAL/NOBROADCAST` silences it. `SET NOCONTROL=T` turns Ctrl/T off
again, and a new login starts with it off.

Most DCL commands run an image on VMS (`DIRECTORY` runs
`SYS$SYSTEM:DIRECTORY.EXE`, `MACRO` runs `MACRO32.EXE`), and govax
carries most of them out itself. While one of them runs, the process
shows the image that VMS would have run: Ctrl/T says `CREATE` during a
`CREATE` that is waiting for its lines, and `F$GETJPI`'s `IMAGNAME`,
from this process or another, is that image's file in `SYS$SYSTEM`
(`_DUA0:[SYSTEM.][SYSEXE]CREATE.EXE;1`, with a version only for an
image that VMS doesn't install). A command that VMS's DCL carries out
itself (`SHOW TIME`, `WAIT`, `ASSIGN`, ...) shows `(DCL)`, as on VMS.

Ctrl/T works at every terminal that govax drives: the console, in
both modes, and the sessions that users log in to.

### Line editing

govax is the terminal driver of the terminal you start it at, as VMS's
terminal driver is of a VMS terminal. It edits and echoes every line
that is read there, on macOS, Linux, and Windows alike: at the `$`
prompt and its `_$` continuation, at `DBG>` and `ASM>`, a reply to
`INQUIRE` or `READ SYS$COMMAND`, and a line that a program reads. The
host's terminal stays in raw mode for the whole session, and its own
editing keys play no part. (A host program that a command starts, such
as an editor, gets the terminal in its ordinary mode until it ends.)

Each read recalls its own lines:

- At the `$` prompt, the up arrow and Ctrl/B recall DCL's commands,
  including the ones typed in earlier sessions (see [Your first
  session](#your-first-session)). `RECALL` lists and recalls them too
  (see [section 6.11](#611-recalling-commands)).
- At `DBG>` and `ASM>`, they recall the lines typed at that prompt.
- In a program's read, they recall the last line that was read, as the
  VMS terminal driver does.

The VMS line-editing keys are the following. They are the keys of
tables 2-1 to 2-5 of the *OpenVMS User's Manual*, and they apply when
line editing is on (`SET TERMINAL/LINE_EDITING`, the default):

| Key | Effect |
| --- | --- |
| **Delete** (Backspace on most keyboards) | Erase the character to the left of the cursor. |
| **Ctrl/A**, F14 | Switch between overstrike mode (the default) and insert mode for the rest of the line. `SET TERMINAL/INSERT` makes insert mode the default. |
| **Ctrl/B**, Up arrow | Recall the previous line. Past the oldest line of DCL's recall buffer, the line is empty. |
| Down arrow | Recall the next line. Past the newest line, the line is empty. |
| **Ctrl/D**, Left arrow | Move the cursor one character left. |
| **Ctrl/F**, Right arrow | Move the cursor one character right. |
| **Ctrl/E** | Move the cursor to the end of the line. |
| **Ctrl/H**, F12 | Move the cursor to the start of the line. |
| **Ctrl/J**, F13 | Erase the word to the left of the cursor. |
| **Ctrl/R** | Display the prompt and the line again. |
| **Ctrl/U** | Erase from the start of the line to the cursor. |
| **Ctrl/V** | Take the next key as data, without its editing meaning. |
| **Ctrl/X** | Discard what was typed ahead, and erase the line as Ctrl/U does. |
| **Return**, **Ctrl/Z** | End the line. |

With line editing on, other control keys are ignored. F6 is the same as
Ctrl/C, and F10 the same as Ctrl/Z. A key that sends an escape sequence
but is not one of the keys above, such as Home, End, the Delete key of a
PC keyboard (not Backspace), or PF1, does what it does on VMS:

- At the `$`, `DBG>`, and `ASM>` prompts, the prompt and the line typed
  so far are displayed again on a new line, and you can go on typing.
  The key never enters a half-typed command.
- In a program's read, the key ends the line, as a terminator.

With `SET TERMINAL/NOLINE_EDITING`, only Delete, Ctrl/U, Ctrl/R, and
Ctrl/X edit the line, and every other key is data, but the up and down
arrows still recall commands at the `$` prompt. The other `SET
TERMINAL` characteristics take effect too: `/WIDTH` sets the column
where a long line wraps, `/INSERT` and `/OVERSTRIKE` the editing mode,
and `/NOECHO` turns the echo off.

govax reads input that is not a terminal (a pipe, or a file given as
its standard input) a line at a time, without a prompt, editing, or
echo, so that a script's output is its commands' output alone. A
one-shot command (`govax 'RUN PROG'`) at a terminal is read as an
interactive session is, unless its output goes to a file or a pipe.
Then a line that it reads is edited by the host instead: on macOS and
Linux by the host's terminal driver, with VMS's Ctrl/C, Ctrl/Y, and
Ctrl/Z, and on Windows by the console.

If keys misbehave on Windows, set the environment variable
`GOVAX_KEYTRACE` to a file name before you start govax. The file records
each key event that the console sent and the bytes that govax produced
from it.

### Scripted sessions

`govax --script FILE` runs a terminal script at the console, and `govax
script --command CMD FILE` runs one against a host program on a
pseudo-terminal: a file of keys to type, output to wait for, and checks of
what the screen shows, with everything the terminal is sent written to a
capture. [Chapter 14](#14-terminal-scripts) describes them.

### A multiuser system

```text
govax [global-options] --multiuser [--ssh [ADDRESS:]PORT] [--web [ADDRESS:]PORT] [--headless]
```

With `--multiuser`, govax runs as a system rather than as a console.
A profile can supply this option, the listeners, and `--headless` (see
[A server profile](#a-server-profile)). This section is the reference for such a
system. To set one up for the
first time, follow [Running a multiuser
system](#running-a-multiuser-system) in section 2, which takes you
through the steps in order. A multiuser govax starts as usual: it mounts the system volume and the `--mount`
containers, runs STARTUP.COM and SYSTARTUP_VMS.COM, and starts the queue
manager. Then the following happens:

- Process 1 becomes the job controller, `JOB_CONTROL`. It is a detached
  process that hibernates, and it reads no commands.
- The terminal that you started govax at becomes the console, `OPA0:`.
  No one is logged in there: it waits, displaying nothing, until you
  press Return, and then gives VMS's login dialog (see [Logging in at
  the console](#logging-in-at-the-console)). With `--user`, or the
  `GOVAX_DEFAULT_USER` environment variable, govax logs that account
  in there at once, without a password (`vax.default.user` is ignored
  in a multiuser system). Whoever is logged in at the console has the
  console session.
- The system runs by itself. govax runs whichever process can run, and
  otherwise waits for a key, a timer, or a host program to end, so a
  command that waits in one session doesn't stop the others.

`--ssh` gives the TCP port where users connect to log in with an SSH
client, and `ADDRESS`, if you give one, is the network address that
govax listens at (by default the loopback, `127.0.0.1`). `--web` does
the same for web browsers ([The web server](#the-web-server)). Either
may be given alone, or both at ports of their own. When the SSH
listener starts, govax displays where it listens and the fingerprint
of its host key:

```text
%GOVAX-I-LISTENING, listening for SSH logins at 127.0.0.1:2222
-GOVAX-I-HOSTKEY, host key SHA256:...
```

Only an account with a password can log in over SSH (see [Accounts for
SSH users](#accounts-for-ssh-users)). The SYSTEM and DEFAULT accounts
that govax creates have none, so until you give an account a password
(with `SET PASSWORD` at the console, for SYSTEM), govax adds this
warning:

```text
%GOVAX-W-NOREMOTE, no remote logins are permitted until remote accounts have passwords
```

`--multiuser` with neither `--ssh` nor `--web` runs the system with the
console alone.

```text
$ govax --multiuser
govax 1.2-1349
%SYSTEM-S-INIT, Kernel initialized


Username: SYSTEM
	Welcome to GOVAX 1.2-1349 Emulating OpenVMS 7.1
$ SHOW USERS
      OpenVMS User Processes at  6-DEC-2026 01:31:35.76
    Total number of users = 1,  number of processes = 1

 Username     Interactive  Subprocess   Batch
 SYSTEM            1
```

To end it, shut it down ([Shutting down](#shutting-down)).

govax refuses `--multiuser` in the following cases:

- with `--instruction-limit` or `--time-limit`;
- with a DCL command or a subcommand on the command line;
- with no listener when the console has no terminal (see [A system
  with no console](#a-system-with-no-console)), since no one could log
  in;
- with `--user` when the console has no terminal, since no one is there
  to be logged in:

  ```text
  govax: --user logs SMITH in at the console, but the console has no terminal (govax isn't in the foreground at one, or --headless was given)
  ```

- when `vax.console.logout.shutdown` is true and the console's account
  is authorized neither SYSPRV nor SETPRV, since it couldn't shut the
  system down:

  ```text
  govax: --multiuser needs a console account that can shut the system down: SMITH is authorized neither SYSPRV nor SETPRV (give --user such an account, or AUTHORIZE MODIFY SMITH/PRIVILEGES=SYSPRV)
  ```

govax refuses `--ssh`, `--web`, `--headless`, and `--verbose` without
`--multiuser` (or `vax.multiuser.default`): they are for a multiuser
system.

```text
govax: --web is for a multiuser system: give --multiuser too
```

Until December 2026, `--multiuser` took the SSH listener's
`[ADDRESS:]PORT` (`--multiuser 0` was the console alone), and
`--webserver [ADDRESS:]PORT` started the web listener, by itself making
the system a multiuser one. govax now refuses those forms, saying what
replaced them:

```text
govax: --multiuser takes no value: for SSH logins at 2222, give --multiuser --ssh 2222
govax: --webserver is now --web, for a multiuser system: give --multiuser --web 8080
```

The configuration keys of a multiuser system are described in [A
multiuser system](#a-multiuser-system-1) in section 4.

#### Logging in at the console

The console of a multiuser system is a terminal like the others: users
log in and out there in turn, and the system stays up between them.
While no one is logged in, the console waits and displays nothing.
Press Return, and it gives VMS's login dialog: a bell, the text of
`SYS$ANNOUNCE` if it is defined, and `Username:`.

```text

Username: SMITH
Password:
	Welcome to GOVAX 1.2-1720 Emulating OpenVMS 7.1
$ LOGOUT
  SMITH        logged out at 15-DEC-2026 15:24:10.07

Username:
```

The dialog's rules are those of a VMS terminal (see [Failed logins
and break-in evasion](#failed-logins-and-break-in-evasion)), with
these differences for the console:

- **An account with no password logs in without one.** govax doesn't
  ask for a password, as VMS doesn't for such an *open* account at a
  terminal. A fresh system's SYSTEM is one: Return, `SYSTEM`, and you
  are logged in. Over SSH or the web, an account must have a password.
- **Failures are counted for the console's terminal**, as `_OPA0:` for
  a username that doesn't exist and `_OPA0:SMITH` for SMITH's, and
  `SHOW INTRUSION` lists them. Failures elsewhere never put the console
  in evasion: they are counted for the address that they came from.
- **SYSTEM is never locked out of the console.** It logs in there even
  when its source is in evasion, or when the account is flagged
  DISUSER (for example by `vax.sysgen.lgi_brk_disuser` after someone
  guessed at its password over SSH). Its password is still checked. A
  disabled SYSTEM is warned after the last-login lines; clear the flag
  with AUTHORIZE:

  ```text
  %GOVAX-W-DISUSER, SYSTEM is disabled and may log in only at the console
  ```

  Every other account is refused at the console as anywhere else.
- **`SET LOGINS/INTERACTIVE`** limits the console too: at 0, only a user
  who holds OPER may log in there.

`LOGOUT` at the console logs the session out, as at any terminal, and
the console waits for the next login. `LOGOUT/SHUTDOWN` is refused
(`%GOVAX-E-USESYSMAN`): shut the system down with SYSMAN instead (see
[Shutting down](#shutting-down)). If another user stops the console's
process (`STOP/IDENTIFICATION`), the console waits in the same way.

Each login at the console has its own recall histories, those of its
account (see [Recalling commands](#611-recalling-commands)). The host history
files of the profile serve only SYSTEM and the account that `--user`
names. Any other account's commands are recalled from its own files
in `SYS$LOGIN`, or kept in memory, so one user's commands are never
recalled by the next.

All of this is the default. When `vax.console.logout.shutdown` is
true, the console instead has one session for the system's life, as
earlier releases did; see [Shutting down](#shutting-down).

#### The console session

The console session is an interactive process like any other user's.
`SHOW USERS` and `SHOW SYSTEM` list it, and its DCL runs the login
procedures (`SYS$SYLOGIN` and the account's `LOGIN.COM`) as any
interactive login does. Process 1 no longer reads commands, so the
console's prompt is DCL's prompt in this session.

govax drives the console itself: it edits each line with the VMS
line-editing keys (see [Line editing](#line-editing)), and Ctrl/C and
Ctrl/Y interrupt what the session is running, as in any VMS session.
Neither key ends govax.

Each session, the console session included, starts with a welcome
message. By default it is govax's own line:

```text
	Welcome to GOVAX 1.2-1349 Emulating OpenVMS 7.1
```

To display your own text instead, define the logical name
`SYS$WELCOME` in the system table, for example in SYSTARTUP_VMS.COM. If
its value starts with `@`, the rest of the value is the name of a file,
and the session displays the file's lines; if the file can't be read,
the session displays the value itself:

```text
$ DEFINE/SYSTEM SYS$WELCOME "Welcome to the project VAX"
$ DEFINE/SYSTEM SYS$WELCOME "@SYS$MANAGER:WELCOME.TXT"
```

#### Shutting down

Shut the system down with SYSMAN's `SHUTDOWN NODE` ([Shutting down with
warnings: SHUTDOWN NODE](#shutting-down-with-warnings-shutdown-node)),
which gives the users warnings first. A shutdown can also come from the
host: SIGTERM or SIGHUP, or the end of the console's input (see the
list at the end of this section).

By default, `LOGOUT` at the console only logs the console session out,
and the system stays up (see [Logging in at the
console](#logging-in-at-the-console)). `LOGOUT/SHUTDOWN` there is
refused:

```text
$ LOGOUT/SHUTDOWN
%GOVAX-E-USESYSMAN, LOGOUT can't shut down the system - use SYSMAN SHUTDOWN NODE
-GOVAX-I-REASON, vax.console.logout.shutdown isn't true
```

When the configuration key `vax.console.logout.shutdown` is true, the
console is instead the one session of the account that `--user` names
(SYSTEM by default), logged in at boot for the system's life, and
`LOGOUT` there shuts the system down at once. The account must be
authorized SYSPRV or SETPRV. Such a shutdown ends every session
without warning the users, so the key is meant for a system that you
are testing or debugging:

```text
$ govax config set vax.console.logout.shutdown=true
```

With the key true, `LOGOUT` in the console session shuts the system
down, after a question:

```text
$ LOGOUT
This will shut down the system and log out 3 users. Shut down? (Y or N) [N]:
```

The count includes the console session. If batch jobs are executing,
govax then asks the question that single-user govax asks before it
ends them:

```text
%GOVAX-W-JOBSEXECUTING, 1 batch job executing - ending govax ends it
End it and exit? (Y or N) [N]:
```

Any answer other than Y returns you to the prompt, with nothing changed.
When you answer Y, the system shuts down in this order:

1. Every other session displays the following message and is logged
   out, without a logout message:

   ```text
   %GOVAX-I-SHUTDOWN, the system is shutting down
   ```

2. The batch jobs are ended, as when single-user govax ends (see
   [Restarting jobs when govax stops](#restarting-jobs-when-govax-stops)),
   and the console displays `%GOVAX-I-JOBSENDED`.
3. Every other process is deleted.
4. Process 1 runs the site's shutdown procedure,
   `SYS$MANAGER:SYSHUTDWN.COM`, as SYSTEM, if the procedure exists. What
   it displays appears at the console. Use it for commands of your own
   that tidy up, such as a `PURGE` or a `DISMOUNT`. The shutdown waits
   for it to end, so make sure that it never waits for input.
5. The console session is logged out last, without a logout message.
6. govax closes its files, dismounts the volumes, displays the
   statistics if you gave `--stats`, and exits with status 0.

`LOGOUT/SHUTDOWN`, a govax qualifier, shuts the system down without
asking either question, and displays this instead:

```text
$ LOGOUT/SHUTDOWN
Shutting down VMS and logging out 3 users.
```

If batch jobs are executing, they are ended, as after a Y, and the
message counts them too:

```text
Shutting down VMS, logging out 3 users, and ending 2 batch jobs.
```

Only the console session can give it: in any other session it is
refused with `%GOVAX-E-NOTOPER`, and the session stays logged in. In
single-user govax, `/SHUTDOWN` has no effect.

**SYSPRV.** At the console, with the key true, `LOGOUT` and `LOGOUT/SHUTDOWN` need SYSPRV
among the process's current privileges. Without it, govax asks no
question, the session stays logged in, and the console displays:

```text
%GOVAX-E-SHUTPRIV, a shutdown needs SYSPRV: SET PROCESS/PRIVILEGES=SYSPRV first
```

SYSTEM has SYSPRV from the start. An account that is authorized SYSPRV
but doesn't have it by default can run the console without being able
to end everyone's sessions by mistake; to shut down, enable it first:

```text
$ SET PROCESS/PRIVILEGES=SYSPRV
$ LOGOUT
```

An account authorized SETPRV but not SYSPRV enables both:
`SET PROCESS/PRIVILEGES=(SETPRV,SYSPRV)`. This is why govax doesn't
start a multiuser system for a console account that is authorized
neither. In single-user govax, LOGOUT needs no privilege.

The system also shuts down, without asking, in these cases:

- `LOGOUT/SHUTDOWN` at the console, with `vax.console.logout.shutdown`
  true;
- the console's input ends;
- the host sends govax SIGTERM or SIGHUP (for example, when you close
  the terminal window);
- with `vax.console.logout.shutdown` true, another user stops the
  console session's process.

A second signal (more than a second after the first) while the system
is shutting down makes govax exit immediately, with status 1. If the
system fails (for example, a HALT
in kernel mode), govax displays the reason and exits with status 1.

#### Shutting down with warnings: SHUTDOWN NODE

To give the users time to finish, shut the system down as VMS's system
manager does, with SYSMAN's `SHUTDOWN NODE` and the minutes until the
shutdown. Any session can give it, with the privileges VMS asks for:
SETPRV, or all of CMKRNL, EXQUOTA, LOG_IO, OPER, SYSNAM, SYSPRV, TMPMBX,
and WORLD. SYSTEM has them.

```text
$ MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=12/REASON="New disks"/REBOOT_TIME="at noon"
%SYSMAN-I-SHUTDOWN, SHUTDOWN request sent to node GOVAX
```

Every terminal then displays a warning at once, and again each time the
minutes left halve: at 12, 6, 3, 2, 1, and 0 minutes.

```text
SHUTDOWN message on GOVAX from user SYSTEM at GOVAX Batch   11:48:00
GOVAX will shut down in 12 minutes; back up at noon.
New disks
```

From 6 minutes the warning adds `Please log off node GOVAX.`, and the
interactive limit becomes 0, so that only operators can log in (`SET
LOGINS`). The system logical name `SHUTDOWN$TIME` says when the
shutdown is due. At 0 minutes OPCOM reports that the operator asked for
the shutdown, and the system shuts down as after the console's LOGOUT,
except that the users are sent no `%GOVAX-I-SHUTDOWN` (they had the
0-minute warning) and the console's last line is VMS's:

```text
        SYSTEM SHUTDOWN COMPLETE - use console to halt system
```

If no one is logged in at the console, the console displays OPCOM's
messages and this last line all the same.

`/NOINVOKE_SYSHUTDOWN` leaves out `SYS$MANAGER:SYSHUTDWN.COM`. Without
`/MINUTES_TO_SHUTDOWN` the shutdown is immediate. If the system logical
name `SHUTDOWN$MINIMUM_MINUTES` is defined, a shutdown with fewer
minutes is refused, but SYSMAN still answers that the request was sent,
as VMS's does. VMS's other qualifiers (`/AUTOMATIC_REBOOT`, `/POWER_OFF`,
and the rest) are accepted and have no effect.

The countdown is a subprocess of your process, `SYSTEM_1` for SYSTEM,
which `SHOW SYSTEM` lists. To cancel the shutdown, stop the subprocess,
or log out: the subprocess ends with your session.

```text
$ STOP SYSTEM_1
```

Cancelling leaves `SHUTDOWN$TIME` defined and the interactive limit as
it was; deassign the one (`DEASSIGN/SYSTEM/EXECUTIVE_MODE SHUTDOWN$TIME`)
and reset the other with `SET LOGINS/INTERACTIVE`. In single-user govax,
SHUTDOWN NODE is refused with `%GOVAX-E-ONLYMULTI`; end single-user
govax with EXIT.

#### A system with no console

```text
govax [global-options] --multiuser --ssh [ADDRESS:]PORT --headless
```

A multiuser system has no console session when govax isn't in the
foreground at a terminal: when its standard input or output isn't a
terminal, as from a service manager, or when it is a background job,
as with `nohup ... &`. `--headless` gives a system no console session
even at a terminal. Users then log in only over SSH or the web server.
govax doesn't read its standard input and
doesn't ask for a password at startup. Its standard output is a log:
the startup messages, where the listener listens, and then one line,
with the time, for each of the following:

- a login, and the end of each connection;
- a login that is refused, with the reason;
- a password that fails, and why, when the user doesn't exist or the
  account may not log in (the client is told only that the password
  failed);
- the start of break-in evasion for a user or an address;
- a request that the web server refuses because of its configuration
  (see **Refused requests** in [The web server](#the-web-server));
- a message that OPCOM sends to the console, such as a user's `REQUEST`
  (the line begins with `OPCOM`). Each line of the message after the
  first begins with 4 spaces.

Only govax begins a line of the log with the time. A tool that reads
the log can rely on that when it matches a line from its start.

```text
$ nohup govax --multiuser --ssh 0.0.0.0:2222 > govax.log &
$ cat govax.log
govax 1.2-1368
%MOUNT-I-MOUNTED, GOVAXSYS mounted on _GOVAX$DUA0:
%SYSTEM-S-INIT, Kernel initialized

%GOVAX-I-LISTENING, listening for SSH logins at 0.0.0.0:2222
-GOVAX-I-HOSTKEY, host key SHA256:nfOmwwkwhX5n6POGniljI4K8HuPU5Rxa9xWZS9RpHYk
 6-DEC-2026 09:47:07 the system is up, with no console; a signal (SIGTERM, SIGHUP, SIGINT) shuts it down
 6-DEC-2026 09:52:40 login ALICE from 192.168.1.20
 6-DEC-2026 09:58:02 connection closed for ALICE from 192.168.1.20
```

To shut the system down, send govax SIGTERM, SIGHUP, or SIGINT. The
shutdown is the one that `LOGOUT` at the console starts, without the
question: each session displays `%GOVAX-I-SHUTDOWN` and is logged out,
the batch jobs are ended, SYSHUTDWN.COM runs, and govax exits with
status 0. A second signal, more than a second after the first, makes
govax exit immediately, with status 1.

What the shutdown would display at the console, such as
`%GOVAX-I-JOBSENDED` and the output of SYSHUTDWN.COM, appears in the log.

#### A server profile

Four configuration keys let a profile start a multiuser system with no
options on the command line, so that a command such as `govax --profile
server` starts a server:

- `vax.multiuser.default`, when it is true, starts a multiuser system
  as if you had given `--multiuser`.
- `vax.multiuser.ssh` is the `[ADDRESS:]PORT` where users log in with
  an SSH client, as `--ssh` gives it.
- `vax.multiuser.web` is the `[ADDRESS:]PORT` where users log in from a
  web browser, as `--web` gives it.
- `vax.multiuser.headless`, when it is true, runs the multiuser system
  with no console session, as if you had given `--headless`, when it
  has a listener.

Set either listener's key, or both. For example, the following commands
set up a profile named `server` for a system that has no console and
accepts SSH logins from the network at port 2222 and browsers at port
8443, and then start it in the background:

```text
$ govax --profile server config set vax.multiuser.default=true
Configuration key vax.multiuser.default written
$ govax --profile server config set vax.multiuser.ssh=0.0.0.0:2222
Configuration key vax.multiuser.ssh written
$ govax --profile server config set vax.multiuser.web=0.0.0.0:8443
Configuration key vax.multiuser.web written
$ govax --profile server config set vax.multiuser.headless=true
Configuration key vax.multiuser.headless written
$ nohup govax --profile server > govax.log &
```

The listeners' keys are read only in a multiuser system: in a profile
without `vax.multiuser.default`, they are where `govax --multiuser`
listens, and plain `govax` is still single-user.

The profile is a separate system, with its own root directory (see [The
root directory of a profile](#the-root-directory-of-a-profile)). Set up
its accounts and passwords as for any multiuser system (see [Running a
multiuser system](#running-a-multiuser-system)).

Options on the command line take precedence over the keys:

- `--ssh [ADDRESS:]PORT` and `--web [ADDRESS:]PORT` replace the keys'
  values. `--ssh 0` and `--web 0` turn off the listener that the key
  names, leaving the other one: `govax --profile server --ssh 0` accepts
  browsers alone.
- `--headless=false` runs the system with a console session, at the
  terminal where you start govax.
- `--ssh 0 --web 0` runs the system with the console alone. govax
  ignores `vax.multiuser.headless` for a system with no listener, so
  `govax --profile server --ssh 0 --web 0` gives you the console of the
  system while no user can log in, for example for maintenance.
- `--multiuser=false` runs single-user govax with the profile.

govax ignores the keys when the command line asks for a single run:
with a DCL command or a subcommand, with `--script`, and with
`--instruction-limit` or `--time-limit`.

When the profile starts a multiuser system that govax refuses (see [A
multiuser system](#a-multiuser-system)), the message names the key:

```text
govax: vax.multiuser.default is true: a multiuser system with no listener would have no users: the console has no terminal (govax isn't in the foreground at one) - give --ssh or --web a port
```

**Retired keys.** Until December 2026, `vax.multiuser.port` and
`vax.web.port` made a profile's system a multiuser one, and
`vax.multiuser.address` and `vax.web.address` gave the listeners'
addresses. govax no longer reads them. At each start, it names any that
the profile still has, says what replaced it, and gives the keys and
values that start the same system:

```text
%GOVAX-W-KEYRETIRED, configuration key vax.multiuser.port is retired
-GOVAX-I-REASON, vax.multiuser.default and vax.multiuser.ssh replace it
%GOVAX-W-KEYRETIRED, configuration key vax.multiuser.address is retired
-GOVAX-I-REASON, the address is now part of vax.multiuser.ssh
%GOVAX-I-KEYSET, the same system needs vax.multiuser.default=true
%GOVAX-I-KEYSET, the same system needs vax.multiuser.ssh=0.0.0.0:2222
```

Set the keys it names with `config set`, and delete the retired ones
with `config delete`:

```text
$ govax --profile server config delete vax.multiuser.port
$ govax --profile server config delete vax.multiuser.address
```

#### The web server

`--web [ADDRESS:]PORT` starts a web server in a multiuser system, where
users will log in from a browser, at a terminal whose screen follows
the browser's window. Give it with `--ssh`, at another port, for both
kinds of login, or alone for a system that only the browser reaches.
When the listeners start, govax displays where each listens, the web
server's as the address a browser opens:

```text
$ govax --multiuser --ssh 2222 --web 8080
...
%GOVAX-I-LISTENING, listening for SSH logins at 127.0.0.1:2222
-GOVAX-I-HOSTKEY, host key SHA256:...
%GOVAX-I-LISTENING, listening for web logins at http://127.0.0.1:8080/
```

The configuration key `vax.multiuser.web` can supply the address and
the port, as `vax.multiuser.ssh` does for SSH (see [A server
profile](#a-server-profile)). A browser's session is on a terminal unit
of its own kind, `TTW0:`, `TTW1:`, and so on, and counts toward
`vax.multiuser.maxusers` with the SSH sessions.

At a loopback address (127.0.0.1, ::1, or localhost), the web server
speaks plain HTTP: what a browser sends it never leaves the computer.
At any other address it speaks HTTPS, so that a password typed in a
browser is encrypted on the network. Unless you give it a certificate,
govax makes its own the first time, in the profile's root
(`web_certificate.pem`, and its key, `web_key.pem`, readable by you
only), and displays its fingerprint:

```text
$ govax --multiuser --web 0.0.0.0:8443 --headless
...
%GOVAX-I-CERTMADE, a new self-signed certificate for the web server was made in /Users/smith/.govax/default_root/web_certificate.pem
%GOVAX-I-LISTENING, listening for web logins at https://0.0.0.0:8443/
-GOVAX-I-CERTIFICATE, certificate SHA-256 fingerprint C4:04:CB:B1:...:BF:60
```

A browser given the address without `https://` (`vaxhost:8443`) asks
for `http://` first. The server answers that with a redirect to the
same address over `https://`, so the user reaches the page either way.

The certificate is signed by govax itself, which a browser doesn't
know, so the browser warns about it the first time. Compare the
fingerprint that the browser shows for the certificate with the one
govax displayed; if they are the same, accept it. govax makes the
certificate again when it nears its end (it lasts 825 days) or when it
doesn't name a host the server answers to: then the browser asks
again.

**A renewed certificate.** A certificate from an authority such as
Let's Encrypt lasts 90 days or less, and its client renews it in its
files every few weeks. The running server looks at the certificate's
files at most once a minute, when a browser connects, and takes up a
change once the files have stayed the same from one look to the next.
Connections already open keep the certificate they began with. Each
change is reported to the operator, whatever `--verbose` says, and a
headless system logs it:

```text
%GOVAX-I-CERTRELOADED, web certificate reloaded from "/Users/smith/.govax/server_root/tailnet.pem"
-GOVAX-I-CERTIFICATE, certificate SHA-256 fingerprint 3E:91:...:0C:7A
```

If the new files can't be used, the server goes on with the certificate
it has, and says why. It tries again when the files change again:

```text
%GOVAX-W-CERTKEPT, web certificate "/Users/smith/.govax/server_root/tailnet.pem" not reloaded, old one kept
-GOVAX-I-REASON, the files are not a certificate and its key in PEM
```

govax's own certificate is made again in the same way when it nears its
end, reported with `%GOVAX-I-CERTMADE` as at the start.

The certificate names, and the server answers to, IP addresses,
`localhost`, this computer's name, and the host names in
`vax.web.hosts`. A request that names any other host is refused, so
that a web page elsewhere can't reach the server through a name of its
own.

| Key | What it does | Default |
| --- | ------------ | ------- |
| `vax.web.certificate`, `vax.web.key` | The files of a certificate and its private key, in PEM, such as one from a certificate authority. Give both. The server then speaks HTTPS even at a loopback address | govax's own, off the loopback |
| `vax.web.insecure` | True lets the server speak plain HTTP off the loopback, behind a proxy that speaks HTTPS to the browsers. govax warns at start | false |
| `vax.web.hosts` | Host names, separated by commas, that browsers use to reach the server | none |
| `vax.web.origins` | Origins (`https://vax.example.com`), separated by commas, whose pages may open a terminal besides the server's own: the address browsers use when a proxy reaches the server by another | none |
| `vax.web.proxy` | The IP addresses or ranges (`10.0.0.0/8`) of proxies in front of the server. From them, `X-Forwarded-For` gives the browser's address and `X-Forwarded-Proto` its scheme; from anywhere else, govax ignores both | none |
| `vax.web.connections` | The most connections that the server holds at once, not counting terminals, from 1 to 10000. The server closes a connection past the limit at once | 256 |
| `vax.web.connections.address` | The most of those connections from one address, or one IPv6 /64 network, from 1 to 10000. The connections of a proxy that `vax.web.proxy` names are not limited by address. Raise the limit when many users share an address | 64 |

**The login dialog.** A browser's terminal starts empty, as a VMS
terminal does when nobody is logged in at it. Pressing Return starts
VMS's login dialog: a bell, the announcement (`SYS$ANNOUNCE`, as for
SSH's banner, below) between blank lines, and `Username:`. The username
is echoed as it is typed, in any case. You can edit it with the keys of
VMS's line editing, which the dialog echoes as VMS does at a printing
terminal, one that can't erase what it has shown:

| Key | What it does |
| --- | ------------ |
| DEL | Erases the character before the cursor. At the end of the line, the dialog shows what it erased between backslashes. |
| Ctrl/D or left arrow, Ctrl/F or right arrow | Moves the cursor one character. |
| Ctrl/H, Ctrl/E | Moves the cursor to the start of the line, or to its end. |
| Ctrl/A | Switches between replacing the character at the cursor, which is how the line starts, and inserting before it. |
| Line feed (Ctrl/J) | Erases the word before the cursor. |
| Ctrl/U or Ctrl/X | Erases what is before the cursor, and shows the prompt and the rest of the line on a new row. |
| Ctrl/R | Shows the prompt and the line again on a new row. |

The password isn't echoed. At `Password:`, DEL erases a character,
Ctrl/U erases everything typed, and neither displays anything:

```text
Username: smith
Password:
	Welcome to GOVAX 1.2-1674 Emulating OpenVMS 7.1
    Last interactive login on Monday, 14-DEC-2026 16:05
$
```

A wrong password, or a username with no account, is answered `User
authorization failure`; press Return to try again. After three failures
(the SYSGEN parameter LGI_RETRY_LIM, `vax.sysgen.lgi_retry_lim`), the
server closes the connection, as VMS hangs up a dial-up line; so it
does when `Username:` or `Password:`, or the Return after a failure,
waits more than 20 seconds (LGI_RETRY_TMO, `vax.sysgen.lgi_retry_tmo`),
and when you press Ctrl/Z at either prompt. Ctrl/Z at `Username:`, or
at `Password:` before you have typed anything, is not a failure.
Failures from a browser
and from SSH count together toward break-in evasion (see [Security of
a multiuser system](#security-of-a-multiuser-system)): past
LGI_BRK_LIM failures from one address, even the right password is
refused there for a while, with the same `User authorization failure`.

**The page.** The terminal's screen fills the browser's window, less a
status bar at its foot. The bar shows where the connection is
(`Connected`, `Logged out`, ...), the four lights a VT100's keyboard
has, L1 to L4, which a program may light, the screen's size in
columns and rows, and, while you are scrolled back, how far. Its
buttons show the on-screen keypad, take the page to full screen, and
open the settings. At the screen's right is a scroll bar, for scrolling
back to lines that have left the screen.

Resizing the window resizes the terminal, as SHOW TERMINAL then shows
(its `Width` and `Page`), as an SSH client's window does; so do showing
the keypad or the scroll bar and changing the font's size. A program that switches a
VT100 between 80 and 132 columns (DECCOLM), as EDT's SET SCREEN 132
does at a window 80 or 132 columns wide, gets them. The
characters are scaled to fit the window's width, on the same lines, the
status bar adds `(DECCOLM)` to the size, and the window's next resize
gives the window's size back.

**The keyboard.** The keyboard is a VT100's. Most keys are what they
say; these are the VT100's keys that a computer's keyboard names
otherwise:

| Press | For the VT100's |
| ----- | --------------- |
| Backspace (delete on a Mac) | DELETE, which erases the character before the cursor |
| Ctrl+H, Ctrl+J | BACKSPACE (to the start of the line) and LINEFEED (erase the word before the cursor) |
| The keypad's top row: Num Lock (clear on a Mac), `=`, `/`, `*` | PF1, PF2, PF3, PF4 |
| F1 to F4 | PF1 to PF4 too, for a keyboard without a keypad |
| The keypad's `-` and `+` | minus and comma, where they are on a VT100's keypad |
| The keypad's digits, `.`, and Enter | the VT100 keypad's |
| Home, Insert, Delete (fn+delete on a Mac), End, Page Up, Page Down | FIND, INSERT HERE, REMOVE, SELECT, PREV SCREEN, NEXT SCREEN (a VT220's editing keys); with Shift, Page Up, Page Down, Home, and End scroll back instead (see below) |
| F6 to F20 (F15 is HELP, F16 DO) | a VT220's function keys |
| Ctrl with a key | its control character: Ctrl+C is Ctrl/C, Ctrl+Y is Ctrl/Y, Ctrl+Z is Ctrl/Z |

On a Mac, the keys with Command (Cmd+C, Cmd+V, Cmd+W) are the
browser's. Elsewhere, copy and paste are Ctrl+Shift+C and Ctrl+Shift+V,
since Ctrl+C is Ctrl/C. A browser keeps a few Ctrl keys for itself:
Ctrl+Tab everywhere, and Ctrl+T, Ctrl+W, and Ctrl+N in Chrome and Edge
on Windows and Linux. The on-screen keypad has buttons for those that
VMS and EDT use (Ctrl/T, Ctrl/W), or press **Full screen**: in full
screen, Chrome and Edge give the page every key (hold Esc to leave full
screen). Safari's full screen keeps its keys.

**The on-screen keypad.** **Keypad** in the status bar shows a VT100's
keypad at the right of the screen, for a keyboard without one (a
laptop's), with the four arrow keys above it, and below it buttons for
the control keys a browser keeps and for the VT100's BACKSPACE,
LINEFEED, Tab, and DELETE. Click or touch a key to press it; hold it to
repeat it. While a program has the keypad in its application mode, as
EDT does in keypad mode, each key shows EDT's function for it, and
below the line its function after GOLD (PF1), as EDT's keypad diagram
does. The keypad stays shown, or hidden, the next time the page is
opened.

**Scrolling back.** Lines that scroll off the top of the screen, as
when TYPE shows a file longer than the screen, are kept, the last 1,000
unless the settings say otherwise, and you can scroll back to read
them as in a terminal window on your computer: turn the mouse's wheel
or drag two fingers on a trackpad over the screen, drag the scroll
bar's thumb, or press the scroll bar's track above or below the thumb
for a screenful at a time (hold it to keep going). From the keyboard,
Shift+Page Up and Shift+Page Down move a screenful back and forward,
Shift+Home goes to the oldest line kept, and Shift+End comes back to
the screen (on a Mac keyboard without these keys, add fn: fn+Shift+up
arrow is Shift+Page Up). While you are scrolled back, the thumb is
amber and the status bar says how many lines back you are; output that
arrives meanwhile doesn't move what you are reading. Typing a key, or
pasting, comes back to the screen. Only lines that leave the top of the
whole screen are kept: a program such as EDT that scrolls part of the
screen, between its status lines, is redrawing its screen, and keeps
nothing; nor does clearing the screen.

**Paste and copy.** A paste (Cmd+V, Ctrl+Shift+V, or the browser's
Edit menu) is typed as if at the keyboard, about 4,000 characters a
second, so that a program busy elsewhere doesn't lose what it hasn't
read yet; each line's end is a Return. Control characters in the pasted
text other than Tab are left out, since a text copied from a web page
can hide them, and one such as Ctrl/Y would act as if typed. Any key
pressed during a paste stops it, and the rest isn't sent: Ctrl/C stops a
paste gone wrong. A paste made while the page isn't connected is not
sent, as keys typed then are not. To copy, select the screen's text with the mouse and
copy as usual; each line's trailing blanks are left out.

**The settings.** **Settings** opens a panel with the font's size (a
larger font is a screen of fewer columns and rows in the same window;
the browser's zoom does the same), the bell, the answerback, and the
scrollback. The
bell flashes the screen unless you choose a sound or nothing. The
answerback is the text, at most 20 characters, that the terminal sends
when a program asks for it (ENQ, Ctrl/E), as a VT100's answerback
message set up at its keyboard; it is empty unless you set it. As on a
VT100, it can hold control characters: write one by its name in angle
brackets, as terminal scripts do (`docs/SCRIPTING.md`, section 9):
`<CR>` for a carriage return, `<LF>`, `<ESC>`, `<^X>` for Ctrl/X, and
`<LT>` for `<` itself. `GOVAX<CR>` sends GOVAX and a Return, which ends
a READ of the terminal. Each name counts as one of the 20 characters.
The scrollback is how many lines are kept to scroll back to, from 0 to
10,000 (1,000 unless you change it); type the number and press Return.
At 0 nothing is kept and there is no scroll bar, and the screen is that
much wider. **Clear** forgets the lines kept, at once, as you might on
a shared computer; beside it is how many there are. The settings are
kept by the browser, for this server's address.

**Logging out, and in again.** After LOGOUT, the screen stays as it
was, and the status bar says `Logged out: press Return to log in`:
Return begins a new login, as at a VMS terminal (so do Ctrl/C, Ctrl/Y,
and Ctrl/Z, which begin VMS's login dialog too). The same is true after
a refused login (`Login refused: press Return to try again`), after
govax has shut down (`govax has shut down`), and after the connection
is lost (`Connection lost: press Return to connect again`): the network
gone, the computer asleep, or the tab reloaded. A lost connection
ends its session, as a dropped SSH connection does: the processes are
deleted, and the next login is a new session. Closing the tab, or
going to another page in it, ends the session the same way, even where
the browser keeps the page to go back to: going back finds the
connection closed, and Return logs in again.

**What the browser keeps.** The page keeps only its settings (the
font's size, the bell, the answerback, whether the keypad is shown, and
how many lines to scroll back to) in the browser's storage for the
server's address. It sets no cookies,
and it loads nothing from anywhere but the server: its scripts and its
style are the server's own files, and the server tells the browser to
run no others. What the terminal has sent and received, the password
typed at `Password:` among it, stays in the page's memory while the
tab is open, as a terminal's screen does, and goes when the tab is
closed. So do the lines kept to scroll back to: they are never stored
or sent anywhere, and LOGOUT forgets them, so the next person to log in
at the tab can't scroll back through your session. The screen's text
stays after LOGOUT, as a terminal's does, and the lines stay when the
connection is lost or the system shuts down. On a shared computer,
close the tab when you are done; **Clear** in the settings forgets the
lines at any time.

The server sends the page's files compressed with gzip to a browser
that accepts it, as every current browser does: about 63 KB cross the
network in place of 180 KB when the page is first opened. The browser
keeps the files, and each time the page is opened it asks the server
whether they have changed. The server sends a file again only if it
has, so a new version of govax gives its new page at once. The
terminal session itself is not compressed.

**Behind a proxy.** To reach the web terminal at a name of your own,
with a certificate from a certificate authority, you can put a web
server such as nginx or Caddy in front of govax, as a reverse proxy.
The proxy must pass the WebSocket at `/terminal` on (the `Upgrade` and
`Connection` headers), and it should leave a connection open for as
long as the session lasts. Then tell govax about it:

- If the proxy speaks HTTPS to the browsers and plain HTTP to govax at
  a loopback address, nothing more is needed for the encryption. If it
  reaches govax at another address over plain HTTP, set
  `vax.web.insecure` to true; or give govax a certificate
  (`vax.web.certificate` and `vax.web.key`) so that it speaks HTTPS to
  the proxy too.
- Set `vax.web.proxy` to the proxy's address. govax then takes each
  browser's address from the `X-Forwarded-For` header that the proxy
  sends, and the scheme that the browser used (`https`) from
  `X-Forwarded-Proto`.
- Set `vax.web.hosts` to the host name that browsers use
  (`vax.example.com`), which the proxy passes on in the `Host` header.
  If the proxy reaches govax by another name instead, also set
  `vax.web.origins` to the address that the browsers open
  (`https://vax.example.com`): the page that opens a terminal must
  otherwise be govax's own, at the name and scheme of the request.
- Without `vax.web.proxy`, every browser seems to come from the
  proxy, and break-in evasion would treat them as one source: a
  guesser's failures with usernames that don't exist could then refuse
  every login through the proxy for a while (see [Failed logins and break-in
  evasion](#failed-logins-and-break-in-evasion)).

**Refused requests.** The server refuses a request for a host that it
doesn't answer to (`vax.web.hosts`), a terminal for a page from an
origin that it doesn't allow (`vax.web.origins`), a TLS handshake that
fails (such as a browser that doesn't trust the certificate), and
a terminal when too many connections are waiting to log in. On a
server open to the internet, most such requests are scanners', so by
default the console shows none of them; a system with no console logs
each one. When a browser can't reach the terminal and you don't see
why, start govax with `--verbose`, a command line option alone. Each
refusal is then reported to you as it happens, and so is each of the
server's connections, logins, and their ends:

```text
%GOVAX-W-WEBHOST, web request for unknown host "vax.example.com" from 192.0.2.7
-GOVAX-I-REASON, the host is not in vax.web.hosts
```

With someone logged in at the console, the report is an OPCOM message
of the NETWORK class (which `REPLY/DISABLE=NETWORK` turns off, and
which `OPERATOR.LOG` keeps); with no one, it appears at the waiting
console, and a system with no console logs it. The other reports are
`%GOVAX-W-WEBORIGIN`, `%GOVAX-W-WEBTLS`, `%GOVAX-W-WEBBUSY`,
`%GOVAX-W-WEBFULL`, and `%GOVAX-I-WEBEVENT`. `%GOVAX-W-WEBFULL` reports
a connection that the server closed because the connections were at a
limit (`vax.web.connections` or `vax.web.connections.address`). The
server issues it at most once a minute.

**Seeing what a key sends.** If a key doesn't do what you expect, add
`?keys` to the page's address (`http://127.0.0.1:8080/?keys`). The
status bar then shows, for each key pressed, what the browser reported
(its `code` and `key`, whether it is on the keypad, and the modifiers
held) and the VT100 key the terminal took it for, or that it left the
key to the browser.

#### Logging in with an SSH client

Users log in to a multiuser system with any SSH client, such as
OpenSSH's `ssh` on macOS, Linux, or Windows, or PuTTY. The username is
the VMS username, in any case, and the password is the one that
AUTHORIZE set, or the one that the user has since chosen with `SET
PASSWORD` (see [Accounts for SSH users](#accounts-for-ssh-users)).
A password that AUTHORIZE set is pre-expired, so at the first login the
user must choose a new one.
For a system started with `--multiuser --ssh 2222`:

```text
$ ssh -p 2222 smith@vaxhost
(smith@vaxhost) Password:
	Welcome to GOVAX 1.2-1372 Emulating OpenVMS 7.1
    Last interactive login on Sunday,  6-DEC-2026 10:17
$
```

**The host key.** The first time a client connects, it displays the
fingerprint of the system's host key and asks whether to trust it.
Compare the fingerprint with the one that govax displayed when it
started:

```text
-GOVAX-I-HOSTKEY, host key SHA256:nfOmwwkwhX5n6POGniljI4K8HuPU5Rxa9xWZS9RpHYk
```

If they match, accept the key. The client records it, and warns you if
the system ever presents a different key. govax creates the key the
first time it listens, in the file that `vax.multiuser.hostkey` names,
and reports `%GOVAX-I-HOSTKEYMADE`. Keep the file private: govax refuses
to start if the group or other users can read it. If you delete the
file, govax creates a new key, and every client warns its user that the
key has changed.

**The banner.** To display a message before the password prompt, such
as a notice of who may use the system, define `SYS$ANNOUNCE` in the
system table in executive mode, for example in SYSTARTUP_VMS.COM. A
value that starts with `@` names a file whose lines are displayed. A
definition in any other table, or in another mode, is ignored, so a user
can't change the banner that other users see.

```text
$ DEFINE/SYSTEM/EXECUTIVE SYS$ANNOUNCE "Authorized users only"
```

**The session.** Each login is an interactive process at a terminal
unit, `TTA0:`, `TTA1:`, and so on. The terminal's width and page length
are the size of the client's window, and they change when the user
resizes the window. A window larger than 511 columns or 255 rows is taken
as that size, which is the largest that a VMS terminal has. Line editing, Ctrl/C, and Ctrl/Y work as at the
console. `LOGOUT` ends the session, and the client exits with status 0.

**Scripts.** With `ssh -T` (no terminal), the session reads the
commands that are piped to the client, one per line, and doesn't echo
them. End the script with `LOGOUT`: the end of the input doesn't end the
session.

```text
$ printf 'SHOW DEFAULT\nLOGOUT\n' | ssh -T -p 2222 smith@vaxhost
```

govax doesn't run a command given on the `ssh` command line
(`ssh smith@vaxhost SHOW USERS` reports `exec request failed`). It also
refuses file transfers (`scp`, `sftp`) and port forwarding.

**Refused logins.** A client whose password is accepted can still be
refused, with a message and exit status 1:

- when `vax.multiuser.maxusers` users are logged in, or the interactive
  limit that SET LOGINS/INTERACTIVE sets is reached
  (`%LOGIN-F-EXQUOTA`), or that limit is 0 (`Logins are currently
  disabled; try again later`); an
  account with the OPER privilege among its authorized privileges is
  let past the limit;
- when the account already has as many jobs as its MAXJOBS quota allows
  (`%LOGIN-F-USEREXC`), or its account name has as many as MAXACCTJOBS
  allows (`%LOGIN-F-ACNTEXC`);
- when the system is shutting down (`%GOVAX-I-SHUTDOWN`).

**Lost connections.** govax checks every 30 seconds that each client is
still there. If a client doesn't answer three checks in a row, or the
connection closes, the session is deleted as if its terminal had hung
up. govax has no disconnected terminals to reconnect to. If
`vax.multiuser.idle` is set, a session that waits at its prompt (or at
a program's read) without a key typed for that many minutes is closed
in the same way, after the following message:

```text
%GOVAX-W-IDLE, no input for 30 minutes - connection closed
```

One minute before that, the user receives a warning:

```text
%GOVAX-W-IDLEWARN, idle session closes in 1 minute - press any key to keep it
```

Any key keeps the session, and the count of idle minutes starts again.
With a limit of 1 minute, the warning comes after 30 seconds. The warning
is a broadcast of class URGENT. It does not disturb a line that is
partly typed, and a terminal that is set to NOBROADCAST, or that has
disabled the class with `SET BROADCAST=NOURGENT`, does not receive it.
Such a session is still closed.

#### Accounts for SSH users

A user can log in over SSH to any account that has a password and that
AUTHORIZE allows to log in: create it with `AUTHORIZE ADD`, giving
`/PASSWORD` and `/FLAGS=NODISUSER`, or with `@SYS$MANAGER:ADDUSER` (see
[Accounts and logging in](#accounts-and-logging-in)). These accounts
can't log in over SSH:

- an account with no password;
- an account flagged DISUSER;
- an account flagged AUTOLOGIN;
- an account whose CLI is not DCL;
- an account that has expired, or that is flagged PWD_EXPIRED (see
  "Password and account expiration" in [Accounts and logging in](#accounts-and-logging-in));
- a privileged account, while `vax.multiuser.unprivileged` is true (see
  [Privileged accounts and remote logins](#privileged-accounts-and-remote-logins)).

A user whose password has expired can log in with it, and then must
choose a new one at the session's terminal before the login continues.

When no account can log in over SSH, govax says so as it starts
(`%GOVAX-W-NOREMOTE`; see [A multiuser system](#a-multiuser-system)).

The client is told only that the password was refused, for these
accounts as for a wrong password or a username that doesn't exist. Each
check of a password takes the same time, so a client can't learn which
usernames exist. A headless system logs the reason (see [A system with
no console](#a-system-with-no-console)).

To limit how many sessions an account can have at once, set its MAXJOBS
quota. For a system shared by several people, this keeps one account
from taking every terminal:

```text
$ AUTHORIZE MODIFY SMITH/MAXJOBS=2
```

#### Failed logins and break-in evasion

govax applies the VMS rules for break-in detection to SSH logins and
to logins from a web browser, counting both together. A **source** is a
client's address and the username that it tries.

- A connection can try `vax.sysgen.lgi_retry_lim` passwords (3 by
  default) before govax closes it.
- govax waits 2 seconds before it replies to any refused password.
- govax remembers a source's failures for `vax.sysgen.lgi_brk_tmo`
  seconds (300 by default) from the first failure, and each further
  failure extends the time by the same amount.
- When a source has more than `vax.sysgen.lgi_brk_lim` failures (5 by
  default), govax takes it for a break-in: the source is an
  **intruder**. For the next `vax.sysgen.lgi_hid_tim` seconds (300 by
  default, times a random factor from 1 to 1.5), every login from that
  source is refused, even with the right password. This is **evasion**.
  When evasion ends, the source's failures are forgotten.
- Failures for usernames that don't exist are counted for the address
  alone, and evasion then refuses every username from that address.
- With `vax.sysgen.lgi_brk_disuser` set to 1 (LGI_BRK_DISUSER), an
  account whose source becomes an intruder is disabled as well: its
  DISUSER flag is set, and it stays set until AUTHORIZE clears it.
- A wrong password, or a login to an account that may not log in (a
  disabled one, say), also counts in the account itself. The account's
  next interactive login reports the count after the last-login lines,
  `2 failures since last successful login`, and clears it, unless the
  account has the DISREPORT flag. AUTHORIZE's SHOW displays the count as
  `Login Fails:`, and F$GETJPI's `LOGIN_FAILURES` item gives the count
  that the session's login reported.

SHOW INTRUSION, with the SECURITY privilege, displays the sources that
govax is counting, suspects and intruders, each as the address and the
username (`192.0.2.7::ALICE`), or the address alone (`192.0.2.9::`) for
the usernames that don't exist. DELETE/INTRUSION_RECORD, with the
SECURITY and CMKRNL privileges, removes one, which ends its evasion.

The client can't tell evasion from a wrong password. The start of each
evasion, and each login that evasion refuses, is a security alarm: an
OPCOM message of class SECURITY from `AUDIT$SERVER`, at each operator
terminal that is enabled for SECURITY (the console is). A headless
system logs the start of each evasion instead. The sources' failures
are forgotten when govax stops; an account's count is kept in the
authorization file.

#### Making room for users

Each session needs room in the S0 region for its process: its page
tables, its stacks, and its process header. With the default memory
sizes, a session takes 207 pages, 206 for its process and 1 for its
command interpreter. At startup, govax checks that the free pages of
S0 can hold a session for each of `vax.multiuser.maxusers` users and
for the console. If they can't, govax stops with a message such as
this one:

```text
govax: vax.multiuser.maxusers is 40, but S0 has room for 38 sessions of 207 pages, the console among them: lower it, or make room (USERS-GUIDE.md, "Making room for users")
```

To make room, do one or more of the following:

- Lower `vax.multiuser.maxusers`.
- Raise `vax.memory.s0`. Without paging, the S0 region must fit in
  physical memory, so raise `vax.memory.size` too.
- Lower `vax.memory.p0` or `vax.memory.p1`. The page tables of each
  process grow with the size of its regions.

The memory keys are described in [Memory](#memory). Only sessions are
counted. Subprocesses and batch jobs use the room that is left, and
one that finds no room fails to start.

#### Commands not available

Some commands work on the machine itself, or create the system again,
which would stop or delete every other user. A multiuser system refuses
them in every session, including the console session:

- `ASM` (and its abbreviation `ASSEMBLE`)
- `INITIALIZE/MEMORY` and `INITIALIZE/VAX`
- `SET QUANTUM`

Each is refused with a message such as this one, and the session
continues:

```text
$ ASM
%GOVAX-E-NOTMULTI, ASM is not available in multiuser mode
```

`RUN/DEBUG`, and `RUN` of an image linked with `/DEBUG`, work in every
session. The image runs under a debugger of the session's own, which
stops only that session's program and has the program's commands, not
the machine's (see [Debugging in a multiuser
system](#debugging-in-a-multiuser-system)). After Ctrl/Y has interrupted a program, `DEBUG` resumes
it under that debugger (see [Control keys](#control-keys));
otherwise `DEBUG` at the `$` prompt does nothing.

#### Commands for the operator

A few commands change govax itself, or show what belongs to every user
rather than to the user who gives them. In a multiuser system they
belong to the operator: only the console session can use them, and
only with SYSPRV among its current privileges, since any user may log
in at the console:

| Command | Why only the operator can use it |
| --- | --- |
| `SET DEBUG` (`SET DBG`) | Its traces cover every process and are written to the console, each line starting with the PID of the process that was running (`00000000` when none was). |
| `SET RADIX` | It sets the radix of the console's expressions, for everyone. |
| `SET EDITOR` | It changes the configuration, for everyone. |
| `SYSDEBUG` (`DEBUG/SYSTEM`) | It stops the whole machine and debugs it in kernel mode. It also needs `CMKRNL`. |

In any other session, each is refused with a message such as this one,
and the session continues:

```text
$ SET RADIX DECIMAL
%GOVAX-E-NOTOPER, SET RADIX is an operator command - use the console
```

At the console, a user without SYSPRV gets this message instead:

```text
$ SET RADIX DECIMAL
%GOVAX-E-OPERPRIV, SET RADIX is an operator command and needs SYSPRV
```

When `vax.console.logout.shutdown` is true, the console has only the
account that `--user` names (see [Shutting down](#shutting-down)), and
these commands don't ask for SYSPRV.

The commands that only display settings (`SHOW DEBUG`, `SHOW RADIX`,
`SHOW EDITOR`, `SHOW MEMORY`, `SHOW VERSION`, `TIME`, and the `F$CONFIG`
lexical function) remain available to every user, except that
`vax.sysprv.fconfig` can limit `F$CONFIG` to users with `SYSPRV`, as a
multiuser system does by default. The same limit applies to the two
lines of `SHOW EDITOR` that describe the host editor. `SET VERBOSE` is
also available to every user, and in a multiuser system each session
has its own setting: a session's `SET NOVERBOSE` silences its own
`MOUNT` and RAM disk reports, and no other session's.

In single-user govax there is only one user, the operator, and none of
these commands is refused.

The commands that VMS gives its operators work as on VMS. They require
the OPER privilege, not the console:

- `REPLY` sends a message to users' terminals, and answers a request.
  Its operator qualifiers make a terminal an operator terminal (see
  [REPLY](#reply)).
- `SET LOGINS/INTERACTIVE` limits the number of users who can log in
  (see [SET LOGINS](#set-logins)).

#### Messages between the operator and users

A message from the operator, or from the system, is a *broadcast*. It
appears at a terminal whatever the terminal is doing. If a line is
being typed there, the message appears above it, and the line is
displayed again below the message, so that the user can go on typing.
Here BOB has typed half a line when the operator's message arrives:

```text
$ WRITE SYS$OUTPUT "half

Reply received on GOVAX from user SYSTEM at _GOVAX$OPA0:   00:29:19
for bob

$ WRITE SYS$OUTPUT "half
```

Each broadcast has a class. A user can turn classes off with `SET
BROADCAST`, or turn every broadcast off with `SET
TERMINAL/NOBROADCAST` (see [SET BROADCAST and SHOW
BROADCAST](#set-broadcast-and-show-broadcast)). The following messages
are broadcasts:

- the messages that `REPLY` sends (class GENERAL, URGENT, or SHUTDOWN);
- the messages of OPCOM, the operator communication process (class
  OPCOM);
- the notice that a batch job submitted with `/NOTIFY` has ended
  (class QUEUE; see [Submitting a job](#submitting-a-job));
- the notice that a subprocess spawned with `/NOTIFY` has ended, and
  the status line of Ctrl/T (class DCL; see [SPAWN, ATTACH, and
  LOGOUT](#spawn-attach-and-logout) and [Ctrl/T](#ctrlt));
- the notice that the system is shutting down (class SHUTDOWN).

Users reach the operator with `REQUEST` (see [REQUEST](#request)). OPCOM
sends the message to each *operator terminal* that is enabled for the
message's class. The console is an operator terminal from the start,
for every class except REPLY and SOFTWARE. A user with the OPER
privilege can make a terminal an operator terminal with
`REPLY/ENABLE`, until the session ends. `REQUEST/REPLY` waits until an
operator answers with `REPLY/TO`, `REPLY/PENDING`, or `REPLY/ABORT`.

OPCOM also writes each message to the operator log file,
`SYS$MANAGER:OPERATOR.LOG`. The first message after govax starts
creates a new version of the file, which begins, as VMS's does, with a
record of its own and the log's status:

```text
%%%%%%%%%%%  OPCOM   7-DEC-2026 10:20:24.33  %%%%%%%%%%%
Logfile has been initialized by operator _GOVAX$OPA0:
Logfile is SYS$SYSROOT:[SYSMGR]OPERATOR.LOG;3
%%%%%%%%%%%  OPCOM   7-DEC-2026 10:20:24.33  %%%%%%%%%%%
Operator status for operator SYS$SYSROOT:[SYSMGR]OPERATOR.LOG;3
CENTRAL, PRINTER, TAPES, DISKS, DEVICES, CARDS, NETWORK, CLUSTER, SECURITY,
LICENSE, OPER1, OPER2, OPER3, OPER4, OPER5, OPER6, OPER7, OPER8, OPER9, OPER10,
OPER11, OPER12
```

`REPLY/LOG` closes the file and starts a new version, and `REPLY/NOLOG`
closes it and stops the log. When a multiuser system shuts down, OPCOM
sends the console the shutdown's message, closes the log, and disables
the console as an operator terminal; the first two messages also go to
the file:

```text
%%%%%%%%%%%  OPCOM   7-DEC-2026 17:02:11.40  %%%%%%%%%%%
Message from user SYSTEM on GOVAX
_GOVAX$OPA0:, GOVAX shutdown was requested by the operator.

%%%%%%%%%%%  OPCOM   7-DEC-2026 17:02:11.41  %%%%%%%%%%%
Logfile was closed by operator _GOVAX$OPA0:
Logfile was SYS$SYSROOT:[SYSMGR]OPERATOR.LOG;3

%%%%%%%%%%%  OPCOM   7-DEC-2026 17:02:11.41  %%%%%%%%%%%
Operator _GOVAX$OPA0: has been disabled, username SYSTEM
```

When single-user govax ends, the log's closing record is written to the
file only.

A system with no console has no terminal for the console's OPCOM
messages. govax writes them to its log instead (see [A system with no
console](#a-system-with-no-console)).

Before you shut the system down, you can keep new users from logging in
and warn the users who are logged in:

```text
$ SET LOGINS/INTERACTIVE=0
%SET-I-INTSET, login interactive limit = 0, current interactive value = 3
$ REPLY/ALL/SHUTDOWN/BELL "The system goes down in 10 minutes. Please log off."

SHUTDOWN message on GOVAX from user SYSTEM at _GOVAX$OPA0:   00:31:36
The system goes down in 10 minutes. Please log off.

3 terminals have been notified on GOVAX.
```

#### Host programs and the host's gate

A host program runs at the terminal where you started govax, and it
can read any of your host files. A multiuser system therefore always
behaves as if `vax.sysprv.host` were true: a host file, a host program,
or a container file requires the `SYSPRV` privilege (see [Who may use
host files](#who-may-use-host-files)). The configuration key itself is
not changed.

Users who log in from outside are locked out of the host completely,
unless you set `vax.multiuser.host` to true. A login with an SSH client
or from a browser is *remote*, and so is everything it starts: its
subprocesses, the detached processes it creates with `RUN/DETACHED`,
and the batch jobs it submits. A remote process can't use a host file,
run a host program, or name a container file by its host path, even
with `SYSPRV` or every other privilege (an operator may still attach a
container that `containers.json` lists). A stolen password then gives no way into the
files of your computer:

```text
$ SET PROCESS/PRIVILEGES=ALL
$ TYPE "/Users/me/notes.txt"
%TYPE-W-OPENIN, error opening "/Users/me/notes.txt" as input
-RMS-E-PRV, insufficient privilege or file protection violation
$ MOUNT/CONTAINER="/Users/me/work.dsk" DUA2:
%SYSTEM-F-NOPRIV, insufficient privilege or object protection violation
```

The refusal is the same whether or not the file exists. `F$SEARCH`
finds no host files, and `F$FILE_ATTRIBUTES` of one is refused.

The console's sessions are local, and so are STARTUP, your site's
startup procedure, and what they start, so these keep the host,
with `SYSPRV`. A batch job submitted from the console is local too. If
your queue file was written by an older govax, its jobs count as
remote. To give remote users the host, set `vax.multiuser.host` to
true. They are then held to `SYSPRV`, as the console is. With `SET
DEBUG PRIVILEGES` at the console, each refusal is traced as `HOST_FILE
(needs vax.multiuser.host true)`.

`SPAWN/HOST` (with or without `/NOWAIT`) runs a host program at the
host's terminal. A user at any other terminal can't see or type to that
program, so `SPAWN/HOST` is refused at every terminal except the
console, whatever the privileges of the user.

`EDIT/HOST` runs the host editor at the user's own terminal. At the
console, that is the host's terminal. For a user logged in with an SSH client, govax
starts the editor on a pseudo-terminal of the host's and connects it to
the SSH session: what the user types goes to the editor, and what the
editor displays goes to the user's window. The editor gets the window's
size, follows it when the window is resized, and gets the client's
terminal type in `TERM`. When the editor ends, the keys go back to DCL.
If the connection is lost while the editor runs, the editor receives
SIGHUP (and is killed 2 seconds later if it is still running), and the
file is not changed.

`EDIT/HOST` is refused at a session that has no terminal, such as one
started with `ssh -T`, and at every remote session on Windows, which
has no pseudo-terminals that govax can use:

```text
$ EDIT/HOST NOTES.TXT
%GOVAX-E-NOTREMOTE, EDIT is not available on a remote terminal
```

While `EDIT/HOST` or a `SPAWN/HOST` program that waits is running, the
other sessions go on running. EDT, which runs inside govax, needs
neither a host terminal nor `SYSPRV`.

A program started with `SPAWN/HOST/NOWAIT` belongs to the session that
started it. Its output appears at that session's next command or
prompt, and in no other session. When the session logs out, or its
process is deleted, the program is stopped.

A batch job has no terminal, so in a multiuser system its host programs
run with no input, and their output goes to the job's log file. They
never run at the console's terminal.

#### Privileged accounts and remote logins

The host's gate refuses the host to a remote process. It does not judge
the files that a console session runs. A login at the console runs the
system login procedure and then the login procedure of the account, and
each command runs an image from the system volume, all with the host
available. A remote user who can change one of those files, or a
logical name that finds one, therefore has commands run with the host
available at the next console login. Some privileges give a remote user
that ability, and so does a UIC in a system group.

To close this route, set `vax.multiuser.unprivileged` to true:

```text
$ govax config set vax.multiuser.unprivileged=true
```

govax then refuses a login with SSH or from a browser to every
privileged account. An account is privileged when either of the
following is true:

- It holds one of these privileges, authorized or by default: `BYPASS`,
  `CMEXEC`, `CMKRNL`, `DETACH` (`IMPERSONATE`), `DOWNGRADE`, `GRPNAM`,
  `GRPPRV`, `LOG_IO`, `PFNMAP`, `PHY_IO`, `SETPRV`, `SHARE`, `SYSNAM`,
  `SYSPRV`, or `UPGRADE`.
- The group of its UIC is `MAXSYSGROUP` (8) or lower. SYSTEM, whose UIC
  is [1,4], is such an account.

The user sees the same refusal as for a wrong password ("User
authorization failure" in a browser), and the failed login is counted
in the account. A batch job that a remote user submits for a privileged
account ends with `%LOGIN-F-RESTRICT, you are not authorized to login
from this source`. Logins at the console are not affected.

A system that listens reports the setting when it starts:

```text
%GOVAX-I-UNPRIVILEGED, privileged accounts are refused remote logins
-GOVAX-I-REASON, vax.multiuser.unprivileged is true
```

When every account that has a password is privileged, the system
reports that no one can log in remotely:

```text
%GOVAX-W-NOREMOTE, no account that has a password may log in remotely
-GOVAX-I-REASON, vax.multiuser.unprivileged is true
```

When the key is true, you manage the system at the console. Give each
person who needs both kinds of access 2 accounts: an account without
these privileges for remote logins, and a privileged account for the
console. Put the privileged account in a UIC group that no remote
account shares. The other privileges, such as `OPER`, `TMPMBX`,
`NETMBX`, and `GROUP`, do not affect remote logins.

The key is false by default, which lets every account log in remotely
with its privileges, as on VMS. [SECURITY.md](SECURITY.md), section 2.3,
describes the routes in full.

#### Security of a multiuser system

Before you let other people log in, consider the following:

- **Who can connect.** By default govax listens only at the loopback
  address, so only users of this computer can connect. To accept
  connections from the network, give an address with `--ssh`
  (`--ssh 0.0.0.0:2222`) or in `vax.multiuser.ssh`, and likewise with
  `--web` or `vax.multiuser.web` for browsers.
- **Passwords on the network.** SSH encrypts everything. The web server
  speaks HTTPS off the loopback address, unless you set
  `vax.web.insecure` for a proxy that encrypts in its place. Only the
  server's own page can open a terminal (and the origins that
  `vax.web.origins` names), so a web page elsewhere can't use a user's
  browser to reach it.
- **The host is closed to remote users.** Users who log in with SSH
  or from a browser can't use host files, host programs, or container
  files at all, whatever their privileges, while `vax.multiuser.host`
  is false, as it is by default (see [Host programs and the host's
  gate](#host-programs-and-the-hosts-gate)). Leave it that way on a
  system that people outside can reach.
- **A privileged remote account can still reach the host.** Such an
  account can change the files and logical names that a console session
  runs, and those run with the host available. Set
  `vax.multiuser.unprivileged` to true to keep privileged accounts from
  remote logins (see [Privileged accounts and remote
  logins](#privileged-accounts-and-remote-logins)).
- **SYSPRV is host access.** When `vax.multiuser.host` is true, a
  remote account that holds SYSPRV can read and write your host files,
  as the user govax runs as. Over SSH it can also run a host editor
  (`EDIT/HOST`; a browser's terminal can't), and an editor can run host
  commands (in vi, `:!sh` starts a shell). Set the key, and grant
  SYSPRV, only for people you would trust with your own host account.
  At the console SYSPRV is always host access.
- **Limits.** Set MAXJOBS for each account (see [Accounts for SSH
  users](#accounts-for-ssh-users)), and a CPU time limit
  (`/CPUTIME`) if a user's long programs would slow everyone else.
  Put disk quotas on a volume that users share, so that one user can't
  fill it (see [Disk quotas](#disk-quotas)).
- **The configuration.** Only users with `SYSPRV` can read the
  configuration with `F$CONFIG`, since it names your host files. Set
  `vax.sysprv.fconfig` to false to let every user read it.
- **Warnings at the start.** A multiuser system that listens for users
  tells you at its start of a setting that leaves it open:
  `%GOVAX-W-NOIDLE` while `vax.multiuser.idle` is 0,
  `%GOVAX-W-HOSTOPEN` while `vax.multiuser.host` is true, and
  `%GOVAX-W-CAUSEOPEN` while `vax.messages.cause` is true. It also
  reports `%GOVAX-I-UNPRIVILEGED` while `vax.multiuser.unprivileged` is
  true.
- **The console belongs to the operator.** A user's program can't run
  console commands, write to the console, or halt the system: in a
  multiuser system those `XFC` functions are refused outside kernel
  mode (`XFC$CONSOLE_CMD` in every mode), and `CHMK` and `CHME` return
  `SS$_ILLSER` (`HELP XFC`).
- **Devices are protected.** Each device has a security profile from
  its class's template, as on VMS: users outside the system group can't
  use the console's terminal, the printers, idle terminal units, or a
  disk drive until you open it to them, and a user's terminal is theirs
  while they're logged in at it (see [SET
  SECURITY](#set-security-set-acl-set-file-and-set-protection)). Open a
  printer to users by starting its queue, or by changing its profile.
- **Security alarms.** `SET AUDIT/ALARM` chooses which security events
  are reported to the operator terminals enabled for SECURITY: VMS's
  defaults, and device access, mailboxes, and mounts if you ask for
  them (see [SET AUDIT](#set-audit)). Enable only what you will read: a
  user can send alarms, and `REQUEST`s, in a loop.
- **A failing command ends alone.** If one of govax's own commands
  fails inside govax (a bug that a damaged file might reach), the
  command ends with `%GOVAX-F-CMDPANIC, internal error in the command
  LINK, which was ended - tell the system manager`, and the user's
  session goes on. The operator gets an OPCOM message saying which
  process and user it was, and where in govax the command failed.
  Please report it with the file that caused it.

For the reasons behind these points, the risks that remain, and how to
deploy a system that people outside can reach, see
[SECURITY.md](SECURITY.md).

#### Long commands

Most DCL commands in govax are carried out by govax itself, not by a
VAX image, so the system stops running other processes while one of
them is working. Short commands are not noticed. A long command, such
as a `COPY` of many files, a `BACKUP`, a `LINK`, or a large `DIRECTORY`,
gives up the CPU at regular points while another process is waiting to
run. The interval between these points is `vax.command.slice`, 20
milliseconds by default (see [The machine](#the-machine)), which suits
a fast host. On a slower host, lower it if other sessions respond too
slowly while one of them runs a long command.

`FORTRAN` and `PLI` compile on the host in the background: while a
compile runs, its session waits as it would for I/O, and the other
sessions run normally.

A Ctrl/Y that you type during a long command takes effect when the
command has finished, as it does for any DCL command.

#### Files another process has open

A file that one process is writing is kept from the others until it is
closed, as on VMS. This is true of a file opened with DCL's `OPEN/WRITE`
or `OPEN/READ/WRITE` or by a program, and of the new file that a command
such as `COPY`, `LINK`, `FORTRAN`, or `EDIT` is still writing. A
command that needs to read such a file doesn't wait: it fails at once
with `RMS$_FLK` under its own message, and its `$STATUS` is that
message's status. For example, with a new version of `NEWW.TXT` open in
a subprocess that ran `OPEN/WRITE`:

```text
$ TYPE NEWW.TXT
%TYPE-W-OPENIN, error opening SYS$SYSDEVICE:[S155]NEWW.TXT;1 as input
-RMS-E-FLK, file currently locked by another user
$ COPY NEWW.TXT X1.TXT
%COPY-E-OPENIN, error opening SYS$SYSDEVICE:[S155]NEWW.TXT;1 as input
-RMS-E-FLK, file currently locked by another user
$ APPEND ONE.TXT NEWW.TXT
%APPEND-E-OPENOUT, error opening SYS$SYSDEVICE:[S155]NEWW.TXT; as output
-RMS-E-FLK, file currently locked by another user
$ DELETE NEWW.TXT;1
%DELETE-W-FILNOTDEL, error deleting SYS$SYSDEVICE:[S155]NEWW.TXT;1
-RMS-E-FLK, file currently locked by another user
```

`SEARCH`, `DIFFERENCES`, `LIBRARY`'s input files, `MACRO`'s source,
`LINK`'s object files, `RUN`'s image, and `@`'s procedure are refused
in the same way. So, if you link a program while `FORTRAN` is still
writing its object file in another session, `LINK` reports
`%LINK-F-OPENIN` with `RMS$_FLK` rather than reading half an object.
`RUN` reports `%DCL-W-ACTIMAGE` with the image file in an
`-CLI-E-IMGNAME` line. A file that your own process has open counts as
well: after `OPEN/WRITE OUT C.COM`, `@C` is refused until you `CLOSE
OUT`.

A writer can let others read its file by opening it with
`OPEN/WRITE/SHARE=READ` (or `=WRITE`, to let others write too). Then
`TYPE` and `SEARCH` read the file, as on VMS, while `COPY` and the other
commands, which share a file only with readers, are still refused.
Readers don't keep each other out: any number of commands and programs
can read a file at once. A file that another process only reads can be
deleted or purged; it disappears from its directory at once, and its
space is freed when the last reader closes it. `DELETE` and `PURGE`
leave a file that a writer has open, with the message above.

Host files follow the same rules among govax's own users of them: a
command, DCL's `OPEN`, and a program that opens a host file with the
HFSRTL routines or the C library's `open` all see each other. A host
file that a program has open to write is refused to `TYPE`, `COPY`, and
`BACKUP` with `RMS$_FLK`, and `OPEN/WRITE` of a host file keeps `TYPE`
out until `CLOSE`. A command that writes a whole host file (`COPY`,
`LINK`, `EDIT`, a `BACKUP` save set) writes a new file and puts it in
place of the old one when it has finished, so a program that is reading
the old file keeps reading what it had, and a failure leaves the old
file as it was. govax can't see a host file that a program outside
govax has open.

---

## 4. Configuration

govax stores its settings in a *profile*, a file in the `.govax`
directory of your home directory that govax reads each time it starts.
You change settings from your host shell with `govax config`, not from
the `$` prompt.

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

Keys are lowercase. `govax config set` rejects a `vax.` key that govax
doesn't recognize (usually a misspelling) and a value that the key can't
accept (for example, a page count that isn't a number). The message
explains the problem:

```text
$ govax config set vax.sysgen.minwscnt=lots
govax: invalid configuration value: vax.sysgen.minwscnt="lots": must be a positive integer (decimal, or %X and hexadecimal)
$ govax config set vax.libary=~/vax/lib
govax: invalid configuration name: vax.libary
```

`govax config delete` removes a key whether or not it is valid. If an
unrecognized key reaches the profile some other way, such as by editing
the file directly, govax displays a warning when it exits. If a key has
a value that govax can't use, govax uses the default value instead.

Quote values that your shell would otherwise change. In particular, zsh
and some other shells treat `[...]` as a file name pattern:

```sh
govax config set "vax.sysgen.paging.file=DUA1:[WORK]PAGEFILE.SYS"
```

### Profiles

You can keep several profiles, for different projects or for testing,
and select one with the global `--profile` option:

```text
govax --profile test config set vax.quantum=50     set a key in "test"
govax --profile test                               run govax with "test"
govax config list                                  list the profiles
govax --profile test config set-description "For the test suite"
govax --profile test config copy default           copy the settings of "default" into "test"
govax config remove test                           delete the "test" profile
```

If you don't specify `--profile`, govax uses the profile named
`default`.

### The root directory of a profile

Each profile is a separate govax system. Its files are in its *root
directory*, a host directory that holds the system volume, the
authorization file, the queue file, the SSH host key, and the command
histories. Unless you set `vax.root`, a profile's root directory is
`~/.govax/PROFILE_root`, where `PROFILE` is the name of the profile.
For example, the root directory of the default profile is
`~/.govax/default_root`. (On Windows, `~` is your user profile
directory.)

The first time govax starts with a profile, it creates the root
directory and reports where it is:

```text
$ govax --profile test
%GOVAX-I-ROOT, host root directory is "/Users/me/.govax/test_root"
govax 1.2-1595
%MOUNT-I-CREATED, container /Users/me/.govax/test_root/govax-system.dsk created as an RD54 volume labeled GOVAXSYS
%MOUNT-I-MOUNTED, GOVAXSYS mounted on _GOVAX$DUA0:
%SYSTEM-S-INIT, Kernel initialized

$
```

To keep a system somewhere else, such as on a larger disk, set
`vax.root` before the first start of the profile:

```sh
govax --profile big config set vax.root=/Volumes/Data/govax
```

A key that names a file of its own, such as `vax.authorization.file`,
takes precedence over the root directory for that file. In a key that
names a host file or directory, a leading `~` stands for a home
directory (see [How govax decides which kind a name
is](#how-govax-decides-which-kind-a-name-is)), and a relative path is
from the root directory. For
example, `vax.default.volume.file=work.dsk` keeps the default volume
in the root directory with the other files of the profile.

`govax config remove` deletes a profile and, if the root directory is
in its default place, the root directory with everything in it: the
system volume, the accounts, the queues, and the histories. A file
that another key names outside the root directory is kept. A root
directory that `vax.root` names is kept, because it is a place that
you chose:

```text
$ govax config remove scratch
%GOVAX-I-ROOTDELETED, host root directory "/Users/me/.govax/scratch_root" deleted
Configuration scratch deleted
$ govax config remove big
%GOVAX-I-ROOTKEPT, host root directory "/Volumes/Data/govax" kept, since vax.root names it
Configuration big deleted
```

If a govax session is still running with the profile, nothing is
deleted (`%GOVAX-F-ROOTBUSY`, with the process ID of the session). If the root directory can't be deleted
(`%GOVAX-E-ROOTNOTDEL`, with the reason), the profile isn't deleted
either, so that you can remove it again once you have fixed the
problem.

#### A test system

Because each profile has its own system, a new profile is a safe place
to try something. The test system has its own system volume, accounts,
and queues, and nothing that you do in it changes the default profile's
system or settings:

```sh
govax --profile scratch                 start a new, empty system
govax config remove scratch             delete it and its files when you're done
```

A test system starts with the SYSTEM and DEFAULT accounts, as a new
govax does. A new profile has no settings. To start it with the
settings of a profile that you have already set up, copy them:

```text
$ govax --profile testing config copy default
%GOVAX-I-NOTCOPIED, vax.default.volume.file not copied, so that the profiles don't share "~/work.dsk"
Configuration default copied to testing
```

`config copy` replaces the settings of the active profile (the one
`--profile` names) with those of the named profile. It copies only the
settings, never the files of the other profile's system. It leaves out
`vax.root`, and any key that names one of the system's own files (the
system volume, the authorization file, the queue file, the SSH host
key, or the default volume) by an absolute path or a path from `~/`,
because the copy would then share that file with the original. It
reports each key that it leaves out, and you can set it yourself if you
do want the two systems to share the file. A relative path is copied,
because it is from the new profile's root directory. If the active
profile already has settings, `config copy` refuses to replace them
unless you add `--force`.

#### Files from an earlier govax

Before govax had root directories, it kept these files directly in
`~/.govax`. The first time a newer govax starts with the default
profile, it creates `~/.govax/default_root` and moves the files there,
reporting each one:

```text
%GOVAX-I-ROOT, host root directory is "/Users/me/.govax/default_root"
%GOVAX-I-ROOTMOVED, moved "govax-system.dsk" from "/Users/me/.govax"
%GOVAX-I-ROOTMOVED, moved "sysuaf.json" from "/Users/me/.govax"
%GOVAX-I-ROOTMOVED, moved "qman.json" from "/Users/me/.govax"
```

It moves only the files that the default profile used by default: a
file that one of its keys names stays where it is. Other profiles
start with new systems. If another govax session is still using the
files, govax stops without moving anything, and you can start it again
when the other session has ended:

```text
%GOVAX-F-ROOTBUSY, another govax session is using "/Users/me/.govax" - end it first
-GOVAX-I-HOLDER, held by process 38191 (console), since 27-DEC-2026 16:16
```

If a file can't be moved, govax reports it with `%GOVAX-W-ROOTNOTMOVED`
and the reason, leaves it where it is, and starts with a new file in
the root directory. Move the file yourself while govax isn't running.

### Reading the configuration from DCL

The lexical function `F$CONFIG`, which is unique to govax, reads a
configuration key from a DCL procedure:

```text
$ IF F$CONFIG("vax.library", "EXISTS") THEN -
     WRITE SYS$OUTPUT "Libraries in ", F$CONFIG("vax.library")
$ PAGING = F$CONFIG("vax.sysgen.paging.enable", "BOOLEAN")
```

The second argument is one of the following:

- `VALUE` (the default) returns the value, or `""` if the key isn't set.
- `EXISTS` returns 1 if the key is set.
- `BOOLEAN` returns 1 if the value is TRUE, T, YES, Y, or 1, in any
  case.

STARTUP.COM uses `F$CONFIG` to read the memory sizes.

If `vax.sysprv.fconfig` is true, `F$CONFIG` requires the `SYSPRV`
privilege, and a process without it is refused. In a multiuser system
it is true unless the configuration sets it false:

```text
$ WRITE SYS$OUTPUT F$CONFIG("vax.library")
%SYSTEM-F-NOPRIV, insufficient privilege or object protection violation
```

### Configuration keys

#### Root directory

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.root` | The root directory of the profile ([The root directory of a profile](#the-root-directory-of-a-profile)), which holds its system volume, authorization file, queue file, SSH host key, and command histories. A leading `~/` stands for your home directory, and a relative path is from `~/.govax`. | `~/.govax/PROFILE_root` |

#### System volume

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.default.system.file` | The container for the system volume ([The system volume](#the-system-volume)), or `none` for no system volume. A relative path is from the root directory. | `govax-system.dsk` in the root directory |
| `vax.default.system.device` | The device the system volume is mounted on. A device name with no unit number (`DUA`) selects the first unit on that controller that has nothing mounted on it. | `DUA0` |
| `vax.default.system.type` | The disk type, which determines the size of a new container ([Disk types](#disk-types)). | `RD54` |

The `--system-file` and `--system-device` options override these keys
for one run. A relative path in `--system-file` is from the current
directory, as in any other option.

#### The default volume

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.default.volume.file` | A container to mount at startup and use as the default device. A relative path is from the root directory. If the container doesn't exist, govax creates and initializes it and creates the default directory in it. | none |
| `vax.default.volume.label` | The label given to a new container. When this key is set, an existing container is used only if its label matches. | `WORK` |
| `vax.default.volume.device` | The device the volume is mounted on. A device name with no unit number selects the first unit on that controller that has nothing mounted on it. (Before govax had a system volume, the default was `DUA0:`. A configuration that names `DUA0:` now gets `%MOUNT-W-NODEFAULT`, because the system volume occupies that device.) | `DUA`, which resolves to `DUA1:` |
| `vax.default.volume.type` | The disk type, which determines the size of a new container (`RX50`, `RD54`, `RA81`, ...; see [Disk types](#disk-types)). | `RD54` (311,200 blocks) |
| `vax.default.volume.directory` | The default directory, which is created in a new container. When this key is set, the directory is also the SYSTEM account's home directory, in place of `SYS$SYSROOT:[SYSMGR]`. | `[WORK]` |
| `vax.authorization.file` | The authorization file, which is the govax equivalent of SYSUAF. It is a JSON host file of accounts and identifiers. govax creates it, with the SYSTEM and DEFAULT accounts, the first time it starts. A relative path is from the root directory. | `sysuaf.json` in the root directory |
| `vax.queue.file` | The queue database, a JSON host file that holds the queues, their jobs, and the forms. govax creates it when the first queue is created, and saves a file an earlier govax wrote in the current format. If the file exists but govax can't read it, govax stops at startup. A relative path is from the root directory. | `qman.json` in the root directory |
| `vax.queue.autostart` | When govax starts the queue manager in a session, `true` brings each queue back as the last session left it (a started queue is started again); `false` brings every queue back stopped, as VMS's queues come back after a reboot. | `true` |

If the default volume can't be used, govax reports the reason and
starts without it. The message names the container file, with `~`
expanded to your home directory, and the lines under it say why:

```text
%MOUNT-W-NODEFAULT, default volume "/Users/me/govax/work.dsk" not mounted
-MOUNT-F-INCVOLLABEL, incorrect volume label
-GOVAX-I-REASON, the volume is labeled OLDVOL, not WORK
```

A container that can't be written is mounted read-only.

#### Files and libraries

| Key | Meaning |
| --- | --- |
| `vax.path` | Host directories to search for files, separated by commas. This key has the same effect as `--path`. |
| `vax.library` | A host directory that holds the VMS versions of `STARLET.MLB`, `STARLET.OLB`, `IMAGELIB.OLB`, and the shareable images, if you have them. `MACRO` and `LINK` look in this directory when `SYS$LIBRARY` and `SYS$SHARE` don't lead to the files. With a system volume, `SYS$LIBRARY` holds the govax macro library, which is searched first (see [Using the VMS libraries](MACRO32-MANUAL.md#using-the-vms-libraries) in the MACRO-32 manual). |

#### Host files

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.sysprv.host` | When true, only a process that holds the `SYSPRV` privilege can use host files, run host programs, or name a container file ([Who may use host files](#who-may-use-host-files)). When false, any process can. | false |
| `vax.sysprv.fconfig` | When true, only a process that holds the `SYSPRV` privilege can call `F$CONFIG` ([Reading the configuration from DCL](#reading-the-configuration-from-dcl)); others are refused with `%SYSTEM-F-NOPRIV`. When false, any process can. When the key isn't set, a multiuser system acts as if it were true. | false (true in a multiuser system) |

#### The console

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.startup.procedure` | A DCL procedure to run after STARTUP.COM each time govax starts. It can be a volume file (`DUA1:[WORK]LOGIN.COM`) or a host file, whose relative path is from the root directory. If the file doesn't exist, govax continues without it. | none |
| `vax.console.prompt` | The console's prompt string. `SET PROMPT/PERMANENT` changes the prompt and saves it in this key; it requires `SYSPRV`. | `$ ` |
| `vax.console.lines` | The screen height that `TYPE/PAGE` uses when it can't get the height from the terminal. | 24 |
| `vax.console.exit` | Whether `EXIT` at the console prompt, with no procedure running, ends govax. When false, only `LOGOUT` ends govax. | true |
| `vax.console.logout.shutdown` | Whether a multiuser system's console has one session for the system's life, whose `LOGOUT` shuts the system down (after a question, or at once with `/SHUTDOWN`), ending every session without warning. When false or not set, users log in and out at the console in turn, its `LOGOUT` logs out only the session, and the operator shuts down with SYSMAN's `SHUTDOWN NODE`. See [Logging in at the console](#logging-in-at-the-console) and [Shutting down](#shutting-down). | false |
| `vax.console.history` | Whether the command histories for the prompts are kept in each account's login directory (`SYS$LOGIN:GOVAX$HISTORY_DCL.DAT`, `_DEBUG.DAT`, `_ASM.DAT`, readable only by the account) instead of in host files in the root directory. See [Your first session](#your-first-session) for details. | false |
| `vax.disassemble.symbolic` | Whether the debugger displays instructions with symbolic names by default. | true |
| `vax.language` | The user's language, as returned by `LIB$GET_USERS_LANGUAGE` when `SYS$LANGUAGE` isn't defined. | the host's locale |
| `vax.editor.default` | `EDT` or `HOST`, in any case: the editor that `EDIT` runs without `/EDT` or `/HOST`. `SET EDITOR/DEFAULT` changes it. | `EDT` |
| `vax.editor.command` | The host command that `EDIT/HOST` runs. `%file` in the command stands for the file name; if `%file` is absent, the file name is appended. `SET EDITOR` changes the command and saves it in this key. | `vi %file` |
| `vax.editor.scratch` | The host directory that `EDIT/HOST` works in. A relative path is from the root directory. `SET EDITOR` changes the directory and saves it in this key. | the host's temporary directory |

A login procedure is a good place to define your symbols and logical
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

The `SYS$MANAGER:SYSTARTUP_VMS.COM` procedure on the system volume
serves the same purpose and needs no configuration setting. See [The
system volume](#the-system-volume).

#### Printers

Each line printer, `LPA0:` to `LPA7:`, has three keys, where N is the
unit. A printer whose own key isn't set uses the same key of
`vax.printer.default` (`vax.printer.default.queue`, and so on), and a
setting that neither gives has the default below. `LPA0:` always
exists; `LPA1:` to `LPA7:` exist when one of their own keys is set when
govax starts. govax reads the keys each time it prints a file
([6.12 Printing](#612-printing)).

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.printer.lpaN.queue` | The host directory in which the printer's files wait to print. govax creates it, readable only by you. A relative path is from the root directory. | `govax-PROFILE-lpaN-queue` in the host's temporary directory, where `PROFILE` is the name of the profile |
| `vax.printer.lpaN.command` | The host command that prints a file, run in the queue directory by `/bin/sh` (PowerShell on Windows). `%FILE%` stands for the host file's path, quoted for the shell; without `%FILE%`, the path is placed last. | `lp %FILE%`; on Windows, `Get-Content -Path "%FILE%" \| Out-Printer` |
| `vax.printer.lpaN.banner` | The banner line on the flag and trailer pages, up to 100 characters. | `govax - OpenVMS VAX Version` and the version |

#### The vault

The vault is govax's automated operator for tapes (see **The vault** in
[Files on a tape](#files-on-a-tape)). It is on when `vax.vault.path`
names its directory, or the command line's `--vault` does.

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.vault.path` | The vault's directory, which holds a subdirectory for each user, or `none`. A relative path is from the root directory. | `none` |
| `vax.vault.create` | `write` lets the vault create a reel that a save or a write asks for, when the user has none of that label; `never` doesn't. | `write` |
| `vax.vault.delay` | The seconds, from 0 to 60, that the vault waits before it acts on a request. | 1 |
| `vax.vault.limit` | The most reels and disks each user can have in the vault; 0 for no limit. | 100 |
| `vax.vault.capacity` | The capacity, in millions of bytes, of each reel the vault creates or loads, from 1. A reel in the vault always has an end. | `vax.tape.capacity`'s, or a TU81's if that is 0 |
| `vax.vault.fallback` | What happens to a request the vault can't serve: `operator` leaves it to a person who could answer it, if there is one, and otherwise aborts it; `abort` always aborts it. | `operator` |

#### A multiuser system

A multiuser system ([A multiuser system](#a-multiuser-system)) reads
these keys. Its clock always follows the host's time, regardless of
`vax.hardware.clock`.

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.multiuser.default` | Whether govax starts a multiuser system when the command line has no `--multiuser`, as if it were given: true or false. Ignored with a DCL command, a subcommand, `--script`, or a run limit, and `--multiuser=false` overrides it (see [A server profile](#a-server-profile)). | false (govax starts a console) |
| `vax.multiuser.ssh` | Where users of a multiuser system log in with an SSH client, when the command line has no `--ssh`: `[ADDRESS:]PORT`, the port from 0 to 65535, 0 for none. The address is an IP address or a host name. | Not set (no SSH logins); the address 127.0.0.1 (this computer only) |
| `vax.multiuser.web` | Where users of a multiuser system log in from a web browser, when the command line has no `--web`: `[ADDRESS:]PORT`, as for `vax.multiuser.ssh` (see [The web server](#the-web-server)). | Not set (no web logins); the address 127.0.0.1 |
| `vax.multiuser.headless` | Whether a multiuser system runs with no console session, as if `--headless` were given: true or false. Ignored for a system with no listener and when the command line gives `--headless`. | false |
| `vax.multiuser.maxusers` | The largest number of users who can be logged in at once, not counting the console: a number from 1 to 176. At startup govax checks that the S0 region can hold a session for each of them and for the console (see [Making room for users](#making-room-for-users)). | 8 |
| `vax.multiuser.hostkey` | The host file that holds the SSH host key of the system. | `ssh_host_ed25519_key` in the root directory |
| `vax.multiuser.host` | Whether users who log in with SSH or from a browser, and the processes and batch jobs they start, can use host files, host programs, and container files: when true, with `SYSPRV`, as at the console. When false, they can't whatever their privileges (see [Host programs and the host's gate](#host-programs-and-the-hosts-gate)). | false |
| `vax.multiuser.unprivileged` | Whether privileged accounts are kept from remote logins. When true, govax refuses a login with SSH or from a browser to every account that holds a privilege that gives control of the system (`BYPASS`, `CMEXEC`, `CMKRNL`, `DETACH`, `DOWNGRADE`, `LOG_IO`, `PFNMAP`, `PHY_IO`, `SETPRV`, `SHARE`, `SYSNAM`, `SYSPRV`, `UPGRADE`) or of the logins of its UIC group (`GRPNAM`, `GRPPRV`), authorized or by default, and to every account whose UIC group is `MAXSYSGROUP` or lower, SYSTEM included. Such an account logs in at the console only (see [Privileged accounts and remote logins](#privileged-accounts-and-remote-logins)). | false |
| `vax.multiuser.idle` | The number of minutes that a session can be idle before its connection is closed and its processes are deleted. A session is idle while a read waits at its terminal and no key is typed; a running program is never idle. The user is warned one minute before the connection closes (`%GOVAX-W-IDLEWARN`), or halfway through a limit of 1. The console is never closed. 0 means no limit, and a multiuser system that listens warns of it at its start (`%GOVAX-W-NOIDLE`). | 0 |
| `vax.multiuser.pending` | The most connections that each listener, SSH's and the web's, lets wait for a login at once, from 1 to 1000. One past it is closed at once; users already logged in are never affected. | 10 |
| `vax.multiuser.pending.address` | The most of those from one address, or one IPv6 /64 network, which counts as one address, from 1 to 1000. Raise it when your users share an address. | 3 |
| `vax.multiuser.grace` | The seconds that a connection has to log in before it is closed, from 10 to 600. | 60 |
| `vax.multiuser.account.failures` | The failed logins that an account may have from the network, from every address together, before its logins from the network are refused for a while, as an address's are after `vax.sysgen.lgi_brk_lim` (SHOW INTRUSION lists it as a USERNAME intruder), from 0 to 1000. It slows a guesser with many addresses, but lets anyone who knows an account's name keep it from logging in remotely for a while. 0 means no such limit, as on VMS. | 0 |

The rules for failed logins are the `vax.sysgen.lgi_*` keys (see
[System parameters](#system-parameters) and [Failed logins and
break-in evasion](#failed-logins-and-break-in-evasion)).

#### The node name

The node name is the system's name. `F$GETSYI("NODENAME")` and
`LIB$GET_HOSTNAME` give it, `SHOW SYSTEM`, `SHOW PROCESS`, and `WHAT` show
it, the operator's messages name it, and it begins each full device
name, as on a VMS node: with the node MYMAC, `F$GETDVI("DUA0","FULLDEVNAM")`
is `_MYMAC$DUA0:`. It is always in uppercase.

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.node.name` | The node name: 1 to 15 letters, digits, and underscores, at least one of them a letter, in any case (`Dev1` is `DEV1`). Set it to give a server a name of its own without showing the name of its host, as behind a reverse proxy, where the host's name means nothing to the users or may change. | the host's short name, its name up to the first period, in uppercase (`MYMAC` for `mymac.local`), a hyphen made an underscore, other characters a node name can't have left out, and cut to 15 characters; `GOVAX` if no name is left |

#### The machine

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.hardware.clock` | When true, the system time and clock follow the host's real time. When false, time advances with the number of instructions executed, so every run is exactly repeatable. If the key is not set, an interactive console (a terminal, with no command on the `govax` command line) uses the host's time; a script, a pipe, or a one-shot command uses instruction counts. | true at a terminal, otherwise false |
| `vax.quantum` | In instruction-count mode, the number of instructions between clock ticks. (STARTUP.COM sets it to 1 with `SET QUANTUM 1`, so each instruction takes one emulated millisecond.) | 20 |
| `vax.command.slice` | The number of milliseconds, from 1 to 1000, that a long DCL command (a `COPY` of many files, a `BACKUP`, a `LINK`) runs before it gives up the CPU to another process that is waiting (see [Long commands](#long-commands)). With instruction counts for time, the command gives up the CPU at every 64th point where it can, so every run is still exactly repeatable. | 20 |
| `vax.runtime.random` | When true, `MTH$RANDOM` takes its numbers from the host's cryptographic generator, so they can't be predicted or repeated. The seed is still rewritten, but its previous value has no effect. When false, each number is computed from the seed by the formula in the VMS manual, so the same seed produces the same sequence on every run. | false |

#### Memory

STARTUP.COM reads these sizes. Each is a count of 512-byte pages, in
decimal or in hexadecimal with a `%X` prefix.

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.memory.size` | Physical memory. | 16384 (8 MB) |
| `vax.memory.p0` | The size of the P0 (program) region. | 16384; with paging, 19456 |
| `vax.memory.p1` | The size of the P1 (control) region. | 8192; with paging, 5120 |
| `vax.memory.s0` | The size of the S0 (system) region. | 8192; with paging, 16384 |
| `vax.memory.ksp` | The kernel stack. | 20 |
| `vax.memory.esp` | The executive stack. | 8 |
| `vax.memory.ssp` | The supervisor stack of the console's process. | 32 |
| `vax.memory.isp` | The interrupt stack. | 4 |

The defaults suit most programs. A program that needs more than about
8 MB of P0 space needs a larger `vax.memory.p0` (and, without paging,
more physical memory). Section 15 explains the regions.

#### RAM disk settings

govax reads these keys each time `DEFINE/DEVICE` creates a RAM disk
([RAM disks](#ram-disks)), so a change takes effect immediately. Each
value is a count of 512-byte blocks, in decimal or in hexadecimal with a
`%X` prefix, and must be at least 100. If a value is invalid, govax
displays a warning at startup and uses the default.

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.ramdisk.size` | The size of a RAM disk when `DEFINE/DEVICE` doesn't specify `/MAXBLOCK`. | 65536 (32 MB) |
| `vax.ramdisk.limit` | The maximum total number of blocks for all RAM disks combined. Lowering the limit affects only disks defined afterward. | 512000 (250 MB) |
| `vax.ramdisk.user` | On a multiuser system, the maximum total number of blocks for the RAM disks of one username, over all its jobs, when a user without `CMKRNL` defines them ([RAM disks on a multiuser system](#ram-disks-on-a-multiuser-system)). | 65536 (32 MB) |

#### Process settings

| Key | Meaning | Default |
| --- | --- | --- |
| `vax.process.scheduler` | Whether programs can create processes (`$CREPRC`, `LIB$SPAWN`, `SPAWN`). When false, only the console process runs. | true |
| `vax.process.quantum` | The number of instructions a process runs before another process of the same priority gets the CPU. | 20000 |
| `vax.process.preempt` | The access modes in which a process can be preempted: `all` (as on VMS), `user`, or `none` (a process gives up the CPU only when it waits). | all |

#### System parameters

The `vax.sysgen.*` keys are the govax equivalents of SYSGEN parameters,
and each is named after the VMS parameter it represents. Counts are in
pages. Most of these keys matter only when paging is on. Section 15
explains what they control. In the table, "(govax only)" marks a key
that has no VMS counterpart.

| Key | VMS parameter | Default |
| --- | --- | --- |
| `vax.sysgen.paging.enable` | (govax only) Turns VMS paging on | false |
| `vax.sysgen.paging.file` | (govax only) The page file: a volume file or a quoted host path | `[SYSTEM.SYSEXE]PAGEFILE.SYS` on the system volume; none if the system volume is read-only or not in use |
| `vax.sysgen.paging.size` | (govax only) The size of the page file, in blocks | 32768 |
| `vax.sysgen.paging.defer` | (govax only) Open the page file only when it is first needed | false |
| `vax.sysgen.pql_dwsdefault` | PQL_DWSDEFAULT: the default working set of a new process | 294 |
| `vax.sysgen.pql_dwsquota` | PQL_DWSQUOTA: the working set quota of a new process | 588 |
| `vax.sysgen.pql_dwsextent` | PQL_DWSEXTENT: the working set extent of a new process | 16400 |
| `vax.sysgen.pql_dpgflquota` | PQL_DPGFLQUOTA: the page file quota of a new job | 16400 |
| `vax.sysgen.minwscnt` | MINWSCNT: the smallest working set | 20 |
| `vax.sysgen.tbskipwsl` | TBSKIPWSL | 8 |
| `vax.sysgen.growlim` | GROWLIM | 63 |
| `vax.sysgen.freelim` | FREELIM | 32 |
| `vax.sysgen.freegoal` | FREEGOAL | 200 |
| `vax.sysgen.mpw_hilimit` | MPW_HILIMIT | 500 |
| `vax.sysgen.mpw_lolimit` | MPW_LOLIMIT | 32 |
| `vax.sysgen.mpw_wrtcluster` | MPW_WRTCLUSTER (a multiple of 8, from 16 to 120) | 120 |
| `vax.sysgen.pfcdefault` | PFCDEFAULT (0 to 127) | 32 |
| `vax.sysgen.gblsections` | GBLSECTIONS | 128 |
| `vax.sysgen.gblpages` | GBLPAGES | 4096 |
| `vax.sysgen.gblpagfil` | GBLPAGFIL | 4096 |
| `vax.sysgen.virtualpagecnt` | VIRTUALPAGECNT | P0 + P1 |
| `vax.sysgen.rms_fileprot` | RMS_FILEPROT: the default file protection that a process has when it logs in (`SET PROTECTION/DEFAULT` changes it) | %XFA00, `(S:RWED,O:RWED,G:RE,W)` |
| `vax.sysgen.maxsysgroup` | MAXSYSGROUP: the highest UIC group that falls in the SYSTEM category of a protection code | 8 (octal 10) |
| `vax.sysgen.lgi_brk_lim` | LGI_BRK_LIM: the number of failed logins, over SSH and from browsers together, that a source can have before it is taken for a break-in | 5 |
| `vax.sysgen.lgi_brk_tmo` | LGI_BRK_TMO: the seconds for which a source's failures are remembered, extended by each failure | 300 |
| `vax.sysgen.lgi_hid_tim` | LGI_HID_TIM: the seconds, times a random factor from 1 to 1.5, for which a source taken for a break-in is refused | 300 |
| `vax.sysgen.lgi_brk_disuser` | LGI_BRK_DISUSER: 1 to disable an account (DISUSER) whose source is taken for a break-in | 0 |
| `vax.sysgen.lgi_pwd_tmo` | LGI_PWD_TMO: on VMS, the time allowed for the system password, which govax doesn't have; F$GETSYI reports it, and nothing else uses it | 30 |
| `vax.sysgen.lgi_retry_lim` | LGI_RETRY_LIM: the number of passwords that an SSH connection or a web terminal can try | 3 |
| `vax.sysgen.lgi_retry_tmo` | LGI_RETRY_TMO: the seconds that a web terminal's login dialog waits for an answer to `Username:` or `Password:`, and, after a failed login, for Return to start the next try | 20 |

The console process uses the quotas of the `SYSTEM` account instead of
the PQL defaults: a working set default of 512, a working set quota of
1024, and a page file quota of 40960.

A process that logs in has the working set values of its account. A
value that is below the system's minimum is raised to the minimum: 512
for the working set default, 1024 for the quota, and 16400 for the
extent. For example, an account that `AUTHORIZE` creates with a working
set default of 256, a quota of 512, and an extent of 1024 logs in with
512, 1024, and 16400. If you set one of the three `pql_dws` keys, a
login uses the key's value in place of the account's value, and the
value is not raised.

#### Debugging switches

`vax.debug.NAME` (true or false) sets the initial state of the `SET
DEBUG` switch `NAME`. The switch names are `vm`, `tb`, `symbols`,
`exceptions`, `interrupts`, `chm`, `userhalt`, `images`, `services`,
`dcl`, `command`, `logicals`, `devices`, `process`, `rms`, `protection`,
`privileges`, and `userstep`. These switches trace the internal operation of govax and are
intended mainly for govax developers.

`vax.messages.cause` (true or false, default false), when true, adds
the internal error behind a message on a last line of its own,
`-GOVAX-I-CAUSE, ...`. A message never shows that error otherwise. It is
for finding a problem in govax, and for reporting one. The key applies
to every terminal, and the text of a host error can name a host file,
so a multiuser system that listens for users issues the warning
`%GOVAX-W-CAUSEOPEN` at its start while the key is true.

---

## 5. Files, volumes, and devices

govax works with two kinds of files. **Host files** are the ordinary
files of the computer that govax runs on. **Volume files** are files on
a Files-11 (ODS-2) disk volume that govax has mounted. The two kinds
behave differently:

| | Host files | Volume files |
| --- | --- | --- |
| Names | Host names: `./src/prog.mar`, `/tmp/x.txt` | VMS names: `DUA1:[WORK.SRC]PROG.MAR;3` |
| Versions, directories, protection | As the host provides | As VMS provides |
| Used by console commands (`MACRO`, `LINK`, `LIBRARY`, `RUN`, `TYPE`, `COPY`, `@`, ...) | Yes | Yes |
| Used by a running program's RMS calls (`$OPEN`, `$CREATE`, `$GET`, ...) | No | Yes |
| Listed by `DIRECTORY`, `DUMP`, `DELETE`, `PURGE`, `RENAME`, `F$SEARCH` | No | Yes |

The fourth row is the important one: **a VAX program can open only
files on a mounted volume.** The console commands accept both kinds, so
you can keep sources on your host and still assemble, link, and run
them. A program that reads or writes files with RMS, however, needs a
volume.

### How govax decides which kind a name is

Every console command applies the same rules to a file name, in this
order:

1. A name followed by the `/HOST` qualifier is a host file:
   `TYPE "notes.txt"/HOST`. (A site can restrict host files to
   privileged users; see [Who may use host
   files](#who-may-use-host-files).) `EDIT` is the exception: its
   `/HOST` chooses the host editor, and the file is found by the rules
   that follow.
2. A name that includes a directory in brackets (`[SRC]PROG.MAR`), or a
   device or logical name of two or more characters followed by a colon
   (`DUA1:PROG.MAR`, `SRC:PROG.MAR`), is a volume file.
3. A name that contains `/` or `\`, or that begins with a Windows drive
   letter (`C:`), is a host file: `"./prog.mar"`,
   `"/Users/me/prog.mar"`.
4. A name with no punctuation that matches a logical name is replaced
   by its translation, as RMS does on VMS. The translation determines
   whether the file is a host file or a volume file. The command's
   default file type is applied to the translation. For example, after
   `DEFINE BUILD SYS$LOGIN:BUILD`, the command `@BUILD` runs
   `SYS$LOGIN:BUILD.COM`.
5. Any other name (`PROG.MAR`, `PROG`) is a volume file in your default
   directory if `SET DEFAULT` names a mounted volume. Otherwise it is a
   host file in the host's current directory.

DCL converts unquoted text to uppercase, so **quote a host name**
whenever its case matters. Type `MACRO "hello.mar"/HOST`, not
`MACRO hello.mar/HOST`. The unquoted form looks for `HELLO.MAR`, and on
a case-sensitive host file system it doesn't find `hello.mar`.
Images are the exception: `RUN`, a foreign command
(`PAUSE :== $/home/me/pause.exe`), and an image's shareable images find
a host image file whatever the case of its name: on any host,
`RUN "./HELLO"` runs a `hello.exe` or a `HELLO.EXE`.
Quotation marks also prevent a `/` in a host path from being read as a
qualifier.

A host path that begins with `~` starts in a home directory, as it does
at a shell: `TYPE "~/notes.txt"` types the file in your home directory,
and on macOS and Linux `"~ann/notes.txt"` is in user `ann`'s. On
Windows, `"~\notes.txt"` works too. The same rule holds wherever govax
takes a host path: a file name at DCL, a container
(`MOUNT/CONTAINER="~/work.dsk"`, `INITIALIZE/CONTAINER`, SYSMAN's
`CONTAINER ATTACH`, `--attach`), a configuration key, a terminal
script's or a probe's files, and govax's own command line, including an
option's value after `=` (`--output=~/run.capture`), which a shell
leaves alone.

A message names a host file the same way: by its path in double quotes,
as you gave it (with a leading `~` spelled out as the home directory),
with the file type the command supplies, and with no version. So a message never makes a host file look like a VMS file
name, and you can type the name back as it is shown:

```text
$ TYPE "./notes.txt"
%TYPE-W-SEARCHFAIL, error searching for "./notes.txt"
-RMS-E-FNF, file not found
$ MACRO "./src/hello"
%MACRO-E-OPENIN, error opening "./src/hello.mar" as input
-RMS-E-DNF, directory not found
-SYSTEM-W-NOSUCHFILE, no such file
```

Your default directory is almost always on a volume. It is the work
volume's directory when `vax.default.volume.file` is set, and otherwise
it is the SYSTEM account's home directory, `SYS$SYSROOT:[SYSMGR]`, on
the system volume. A bare `HELLO.MAR` is therefore a volume file, even
if the file you mean is in the host directory where you started govax.
To name a host file, include a `/` (`"./hello.mar"`) or add `/HOST`
(`"hello.mar"/HOST`). This applies both at the `$` prompt and on the
host command line: type `govax macro ./hello.mar`, not `govax macro
hello.mar`.

The default directory is a host directory only when govax runs with no
system volume (`--system-file none`) and no work volume. In that case a
bare `HELLO.MAR` is the host file `HELLO.MAR`, and `SHOW DEFAULT`
reports that the default is on the host. `SET DEFAULT` can't make a
host directory the default ([SET DEFAULT and SHOW
DEFAULT](#set-default-and-show-default)).

### Where a utility's output goes

Many utilities create one file from another: MACRO's object and listing
files, FORTRAN's MACRO file and listing, LINK's image and map, LIBRARY's
output and listing, and ANALYZE's report. As on VMS, the output file
takes the name of the input file with the appropriate output file type,
and it is written to your **default directory**, not to the directory
of the input file:

```text
$ SET DEFAULT DUA1:[WORK]
$ MACRO [SRC]HELLO                ! writes DUA1:[WORK]HELLO.OBJ
$ MACRO [SRC]HELLO/OBJECT=OTHER   ! DUA1:[WORK]OTHER.OBJ
$ MACRO [SRC]HELLO/OBJECT=[SRC]   ! DUA1:[SRC]HELLO.OBJ
$ LINK HELLO                      ! DUA1:[WORK]HELLO.EXE
```

Only the input file's name and type carry over (the RMS "output file
parse"). If you specify an output name with a device or directory, the
file is written there. If you specify only a directory, the file is
written there with the default name.

Output created from a **host** file is a host file in the host's
current directory (the directory where govax was started), regardless
of whether your default directory is on a volume. For example,
`MACRO "src/hello.mar"`, or `govax macro src/hello.mar` from the shell,
writes `hello.obj` to the current directory, as a Unix compiler does.

### Who may use host files

Host files are outside the protection of the emulated system. An
account that can't read a volume file might still be able to read any
file on your host through govax. If you give govax accounts to other
people, you can prevent this by setting `vax.sysprv.host` to true. A
process can then use a host file only while its current privileges
include `SYSPRV`, the VMS privilege for accessing objects as the system.
The restriction covers the following:

- Every file name that the rules above resolve to a host file, whether
  through `/HOST`, a `/` in the name, a logical name that translates to
  a host file, or a bare name while the default directory is on the
  host. This applies to every command that reads or writes the file
  (`TYPE`, `COPY`, `MACRO`, `LINK`, `@`, `OPEN`, `RUN`, `BACKUP`, ...)
  and to utility output that would be written to the host.
- A program's host file I/O (the HFSRTL routines and `EXE$OPEN`), its
  library I/O (`LBR$OPEN`), and the input and output of a process it
  creates.
- `SPAWN/HOST` and `EDIT`, which run a host program.
- The container file named by `INITIALIZE/CONTAINER`, `MOUNT/CONTAINER`,
  and SYSMAN's `CONTAINER ATTACH` by its host path, in addition to the
  privileges those commands already require. A name that
  `containers.json` lists isn't a host path, and needs only `OPER`
  ([Containers in drives](#containers-in-drives)).
- `ASM` and the debugger's log file.

Without `SYSPRV`, an attempt to use a host file fails in the same way
as an attempt to use a protected volume file, and `$STATUS` is set the
same way. The other commands report `%SYSTEM-F-NOPRIV`:

```text
$ TYPE "/tmp/notes.txt"
%TYPE-W-OPENIN, error opening "/tmp/notes.txt" as input
-RMS-E-PRV, insufficient privilege or file protection violation
$ SPAWN/HOST ls
%SYSTEM-F-NOPRIV, insufficient privilege or object protection violation
```

The privilege is checked at the time of the access. `SET
PROCESS/PRIVILEGES=SYSPRV` (for an account authorized to hold it)
permits the next command. An image installed with `SYSPRV` can use host
files while it runs. A file that was opened before the privilege was
turned off stays open. The `SYSTEM` account holds `SYSPRV`, so
STARTUP.COM and a session started without `--user` behave as before.

The check does not apply to the files that govax itself reads or writes
as directed by the configuration or the command line: the system
volume, the containers named by `--mount` and `vax.default.volume.file`,
the authorization file, the page file, and files found in the
directories named by `--path`, `vax.path`, and `vax.library` (a bare
name that `ASM`, `LOAD`, or `HELP` finds there, or a shareable image). The host editor that `EDIT` runs and its scratch
copy aren't checked either, although using `EDIT` on a host file is.
`SET DEBUG PRIVILEGES` traces each decision as "host file: open, create,
or run".

A multiuser system goes further for the users who log in with SSH or
from a browser: unless `vax.multiuser.host` is true, every use of the
host listed above is refused to them and to what they start, even with
`SYSPRV` (see [Host programs and the host's
gate](#host-programs-and-the-hosts-gate)).

### Containers

A container is a host file that holds a complete ODS-2 volume, block
for block. This is the same "disk image" format that SIMH and other
emulators use. A container is to govax what a disk pack is to a VAX: it
goes in a disk drive, and then `MOUNT` mounts the volume on it. You
create a container with `INITIALIZE/CONTAINER`. `MOUNT/CONTAINER` puts
it in a drive and mounts its volume in one step, and `DISMOUNT` takes
it out again:

```text
$ INITIALIZE/CONTAINER "project.dsk" /DEVICE=RD54 PROJECT
$ MOUNT/CONTAINER="project.dsk" DUA1: PROJECT
%MOUNT-I-MOUNTED, PROJECT mounted on _GOVAX$DUA1:
$ CREATE/DIRECTORY DUA1:[SRC]
$ SET DEFAULT DUA1:[SRC]
$ ...
$ DISMOUNT DUA1:
```

The second parameter of `MOUNT` is the volume's label, as on VMS, and
`MOUNT` checks it ([MOUNT and DISMOUNT](#mount-and-dismount)). As on
VMS, `MOUNT` defines `DISK$label`, so you can also refer to the volume
as `DISK$PROJECT:[SRC]`. A volume is mounted for writing unless you
specify `/NOWRITE`. Changes are written to the container when you
dismount the volume or leave govax. govax dismounts every volume when
it exits, so you don't need to dismount volumes yourself.

A container created elsewhere (on SIMH, for example, or one that holds
the files of a VMS distribution) is mounted the same way. Mount a volume
with `/NOWRITE` if you don't want it changed. A SIMH disk image ends
with a block of SIMH's own information after the disk's last block;
govax leaves that block out of the disk and never writes it.

#### Containers in drives

A container can also stay in a drive while its volume is mounted and
dismounted, as a pack stays in a drive on a VAX. An operator puts it
there with SYSMAN's `CONTAINER ATTACH`, and then `MOUNT` needs only the
drive and the label, exactly as on VMS, so a VMS command procedure runs
unchanged:

```text
$ MCR SYSMAN CONTAINER ATTACH DUA2 "project.dsk"
%%%%%%%%%%%  OPCOM  17-DEC-2026 14:49:25.69  %%%%%%%%%%%
Message from user SYSTEM on GOVAX
Container "project.dsk" attached to _GOVAX$DUA2:

$ MOUNT DUA2: PROJECT
%MOUNT-I-MOUNTED, PROJECT mounted on _GOVAX$DUA2:
$ DISMOUNT DUA2:
$ MCR SYSMAN CONTAINER SHOW

Containers on node GOVAX

Device               Container                Volume       Status
_GOVAX$DUA0:         govax-system.dsk         GOVAXSYS     mounted, static
_GOVAX$DUA2:         project.dsk              PROJECT      not mounted, static
$ MCR SYSMAN CONTAINER DETACH DUA2
%%%%%%%%%%%  OPCOM  17-DEC-2026 14:49:25.69  %%%%%%%%%%%
Message from user SYSTEM on GOVAX
Container "project.dsk" detached from _GOVAX$DUA2:

```

- `CONTAINER ATTACH device container` puts the container in an empty
  drive; `/NOWRITE` write-locks the drive, so that every mount of the
  volume is read-only. A drive the system hasn't yet is made, a disk of
  the container's size. A container is in one drive at a time.
- A tape drive accepts a reel in the same way. A reel is a host file in
  the SIMH tape image format (`.tap`), which the SIMH VAX emulator also
  reads and writes. An empty file is a blank reel. [Using
  tapes](USING-TAPES.md) describes tapes task by task.
  - `STARTUP.COM` defines the tape drives, TU81s named `MUA0:` to
    `MUA3:`. The configuration key `vax.tape.drives` specifies how many
    (0 for none).
  - An attach never creates a tape drive. An attach to a tape drive
    that doesn't exist reports `NOSUCHDEV`.
  - `/CREATE` creates a blank reel if the file doesn't exist. Without
    it, a file that doesn't exist is an error, so that a mistyped name
    doesn't become a blank tape.
  - A write-locked tape drive behaves like a reel without its write
    ring.
  - `/CAPACITY=m` gives the reel an end of tape after m million bytes
    of its file, and 0 gives it none. Writes past the end of tape
    continue, with the end-of-tape warning, up to the reel's physical
    end: a tenth of the capacity further, and at least 1 million bytes.
    A write past the physical end fails with `SS$_ENDOFTAPE`, and
    nothing is written. Without `/CAPACITY`, the
    configuration key `vax.tape.capacity` sets the capacity, and if it
    isn't set, a reel has the capacity of a TU81 reel, 188,743,680
    bytes.
- `CONTAINER DETACH device` takes it out. The volume must be dismounted
  first.
- `CONTAINER SHOW [device]` lists the drives' containers. A *static*
  container (`CONTAINER ATTACH`'s, or the command line's) stays in its
  drive when its volume is dismounted; a *dynamic* one
  (`MOUNT/CONTAINER`'s) is taken out by `DISMOUNT`. `/FULL` adds each
  container's host path.
- Each attach and detach is an OPCOM message to the DISKS and DEVICES
  operators, and a record in the operator log, which also records the
  host file of each `MOUNT/CONTAINER`.

`CONTAINER ATTACH`, `CONTAINER DETACH`, and `MOUNT/CONTAINER` require the
`OPER` privilege, as loading a drive is an operator's job. The container
is named in one of two ways:

- **With no list**, it is the host file's path, and attaching it also
  requires access to the host: on a multiuser system, `SYSPRV`, and a
  local login unless `vax.multiuser.host` is true.
- **With `containers.json`** in the profile's root, it is a name the
  list gives, and nothing else, at the console too. The list is the
  administrator's choice of the containers that operators may use, and
  it lets an operator with no host access change media:

  ```json
  {
      "project":   "disks/project.dsk",
      "reference": {"path": "/srv/vms/ref.dsk", "write": false},
      "weekly":    {"path": "tapes/weekly.tap", "class": "tape"}
  }
  ```

  Each entry maps a name to a path, relative to the root unless it is
  absolute (or starts with `~/`), or to an object with the path and
  either or both of `"write": false`, for a container always attached
  write-locked, and `"class"`, `"disk"` or `"tape"` in any case, for a
  container that goes only in that kind of drive. Names are compared
  without regard to case. A list that can't be read, isn't
  such an object, names a container twice, or that another host account
  may write, or gives a class that is neither `"disk"` nor `"tape"`,
  refuses every name (`-SYSMAN-E-BADLIST`), and the operators
  are told why. Keep it mode 0600. govax reads it at each use, so a
  change counts at once.

Whichever way it is named, a container must be a regular file: a
directory, a named pipe, or a device node is refused
(`-SYSMAN-E-NOTREGULAR`).

A container goes only in its own kind of drive, so that a mistake
can't write over it: `INITIALIZE MUA0:` would write a tape's labels
over a disk's home block. govax looks at the file when it is attached:

- A file with the home block of a Files-11 volume, or a raw CD-ROM
  image, is a disk container. A tape drive refuses it
  (`-SYSMAN-E-ISDISK`, or `%MOUNT-F-ISDISK`).
- A file that begins with records and tape marks in the SIMH tape
  image format is a reel. A disk drive refuses it (`-SYSMAN-E-ISTAPE`,
  or `%MOUNT-F-ISTAPE`).
- A file that shows neither, such as an empty file (a blank reel), a
  container that was never initialized, or a disk with raw data, goes
  in either kind of drive. A `"class"` in its `containers.json` entry
  holds it to one kind.

The line below the error gives the reason:

```text
%SYSMAN-I-NODERR, error returned from node GOVAX
-SYSMAN-E-ISDISK, container "/home/vms/disks/work.dsk" is a disk, not a tape reel
-GOVAX-I-REASON, it holds the home block of a Files-11 volume
```

The class counts wherever the container is attached, including by its
path from the command line (`--attach`, `--mount`), when the list names
the same file.

#### Containers and other govax sessions

A container that is in a drive is locked on the host, so that two govax
sessions can't write to it at the same time and damage it:

- A drive that can write locks the container for itself. No other
  session can use the container, even to read it.
- A write-locked drive shares the container with the write-locked drives
  of other sessions. To read a container in several sessions at once,
  use `/NOWRITE` with `CONTAINER ATTACH` or `MOUNT/CONTAINER` in each of
  them, or `--mount` on the command line.

A container that another session has is refused:

```text
$ MOUNT/CONTAINER="project.dsk" DUA2: PROJECT
%MOUNT-F-BUSY, container "project.dsk" is in use by another govax session
```

The error is `-SYSMAN-E-BUSY` for `CONTAINER ATTACH`, `%INIT-F-BUSY` for
`INITIALIZE/CONTAINER`, and `%GOVAX-E-VAULTBUSY` for `VAULT DELETE`. The
commands that work on containers from the host (`govax tape`,
`govax analyze --disk-structure`) refuse one in the same way. The lock
ends when the container is taken out of its drive, or when the session
ends for any reason, including a crash.

The system volume is an exception: a second session reads it while the
first writes it (see
[Multiple sessions and recovery](#multiple-sessions-and-recovery)).

The locks bind only govax. Don't copy, move, or delete a container with
the host's own commands, or use it in another emulator, while it is in a
drive. Some network file systems have no locks. govax still uses a
container there, and warns you with `%GOVAX-W-NOLOCK`.

#### Which session has a file: the host log

When a lock on the host keeps govax from doing something, the console
shows which host file is locked and which process has it:

```text
%GOVAX-I-HOSTLOCK, "/Users/me/disks/project.dsk" is locked
-GOVAX-I-REASON, the container cannot be attached to _GOVAX$DUA2:
-GOVAX-I-HOLDER, held by process 38191 (console), since 27-DEC-2026 16:16
```

Only the console shows this, OPA0: on a multiuser system. Users at other
terminals see only the error from their own command, because the host's
paths and processes are not theirs to know. The same lines go to the
*host log*, `govax-host.log` in the root directory of the profile, each
with the time and the process ID of the session that wrote it. A file
is reported again after five minutes, or sooner if another process has
taken it. When the log passes 1 MB, govax renames it to
`govax-host.log.old` and starts a new one.

The holder is known if it is a govax session of the same host user.
Otherwise, the last line says that the holder is not known.

A session that waits more than five seconds for another to finish
changing a shared file, such as the authorization file, reports that
too, with `%GOVAX-W-HOSTWAIT`.

The console and the host log also report a program that govax ended
because govax itself failed while it carried out a system service or a
library routine for that program. The user who ran the program sees the
VMS message for an internal error, and continues at the next prompt:

```text
$ RUN REPORT
%SYSTEM-F-BUGCHECK, internal consistency failure
$
```

The console and the host log report which process it was and what
failed:

```text
%GOVAX-E-PROCFAIL, process 00000303 of user ALICE failed at PC 7FFEE118
-GOVAX-I-REASON, its image was ended in user mode with SS$_BUGCHECK
-GOVAX-I-CAUSE, rtl: can't unwind: no RET after the SYS$SRCHANDLER stub at 7FFEE11A
```

The last line is the internal error of govax. Include it in a bug
report. A process that has no command interpreter to return to, such as
a detached process that runs one image, is deleted instead, and the
second line reports that. No other process is affected. One kind of
failure of one user is reported once in 5 minutes, and the log counts
the repeats.

This applies to every process except the console process of
single-user govax, which is the process that you type at when you start
govax without `--multiuser`. There, the command stops and the console
displays the internal error itself, because the person at that console
is the one who needs it.

To look into a problem with locks, start govax with `--log host`, which
also logs each lock that the session takes and releases. `--log-file FILE`
writes a copy of these lines to a file of your choice, in place of
anything that the file holds.

From the host shell, `--attach DEV=FILE` and `--attach-nowrite DEV=FILE`
put containers in drives before anything else happens, with their
volumes not mounted (a tape drive's reel after `STARTUP.COM` has
defined the drive, and `--attach-create DEV=FILE` makes the reel if it
doesn't exist), and `--mount DEV=FILE` and `--mount-write DEV=FILE`
mount them as well. These are the host user's choices, so they need no
privilege and ignore `containers.json`. A script can use them to run a
program that needs a volume:

```sh
govax --mount-write DUA1=project.dsk run 'DUA1:[SRC]PROG.EXE'
```

#### Disk types

`INITIALIZE/CONTAINER /DEVICE=type` gives a new volume the size of a
DEC disk of that type. Alternatively, specify `/SIZE=blocks`. Some
useful types are:

| Type | Blocks | Size |
| --- | ---: | ---: |
| RX50 | 800 | 400 KB |
| RD51 | 21,600 | 10.5 MB |
| RD53 | 138,672 | 68 MB |
| RD54 | 311,200 | 152 MB |
| RA81 | 891,072 | 435 MB |
| RA92 | 2,940,951 | 1.4 GB |

`docs/DISK-DEVICES.md` lists all of the types.

### RAM disks

A *RAM disk* is a volume with no container. Its blocks are held in the
memory of the govax process (host memory, not VAX memory). RAM disks are
named as the VMS DECram disks are: `MDA0:`, `MDA1:`, and so on. A RAM
disk is fast, it is empty when it is created, and its contents are lost
when govax ends, which makes it suitable for scratch files. govax
creates one RAM disk at startup, `MDA0:`, with the label `SCRATCH`, and
gives each account a directory on it ([The scratch
volume](#the-scratch-volume)).

`DEFINE/DEVICE` creates a RAM disk of `/MAXBLOCK` blocks, and `MOUNT`
mounts it. The second parameter of `MOUNT` is the volume label:

```text
$ DEFINE/DEVICE MDA /MAXBLOCK=20000
%GOVAX-I-RAMDISK, _MDA1: defined, 20000 blocks
$ MOUNT MDA1: WORKAREA
%MOUNT-I-MOUNTED, WORKAREA mounted on _GOVAX$MDA1:
$ CREATE/DIRECTORY MDA1:[TEMP]
$ COPY BIG.DAT MDA1:[TEMP]
```

- `MDA` alone selects the lowest unit on the controller that is not yet
  defined. `MDA3` names a specific unit. Defining a RAM disk requires
  the `CMKRNL` privilege, because the disk consumes host memory. On a
  multiuser system, a user without `CMKRNL` can define RAM disks of
  their own ([RAM disks on a multiuser system](#ram-disks-on-a-multiuser-system)).
- Without `/MAXBLOCK`, the disk has `vax.ramdisk.size` blocks; the
  default is 65,536 (32 MB). The minimum size is 100 blocks.
- The first `MOUNT` creates a new, empty volume on the disk. You own
  the volume, and it has no volume protection, so the protection of
  each directory controls access. Who can reach the volume depends on
  how it is mounted ([MOUNT and DISMOUNT](#mount-and-dismount)): on a
  multiuser system, a plain `MOUNT` makes it private to your job. The
  label comes from the `MOUNT` command, or from the `/VOLNAME` qualifier
  of `DEFINE/DEVICE`, or defaults to the device name. It must be 1 to 12
  letters, digits, dollar signs, underscores, or hyphens
  (`%GOVAX-E-RAMLABEL`), so don't type a colon after it. The `/CLUSTER` qualifier of
  `DEFINE/DEVICE` sets the cluster size. The first mount can't specify
  `/NOWRITE`.
- `DISMOUNT` preserves the contents of the disk, and the next `MOUNT`
  finds them unchanged. If that `MOUNT` command specifies a label, the
  label must match the volume's label (`%MOUNT-F-INCVOLLABEL`). `MOUNT
  MDA` mounts the lowest-numbered RAM disk that has nothing mounted on
  it.
- Defining a unit again while it isn't mounted discards its volume and
  gives the unit its new size: `%GOVAX-I-RAMDISK, _MDA1: defined, 20000
  blocks, previous contents discarded`. Use this to start over with an
  empty disk.
- The combined size of all RAM disks is limited to `vax.ramdisk.limit`
  blocks; the default is 512,000 (250 MB). Each disk counts at its
  defined size, regardless of how much it contains, so a disk can't
  grow beyond what was allowed. A definition that would exceed the
  limit is rejected:

  ```text
  %GOVAX-E-RAMLIMIT, RAM disks would total 540000 blocks, over the limit of 512000
  -GOVAX-I-RAMKEY, the limit is configuration key vax.ramdisk.limit
  ```

Host memory is allocated only as blocks are written, in units of 64 KB,
so a large disk that holds little data uses little memory. Deleting
files doesn't release memory, but defining the disk again does. `SHOW
DEVICE/FULL MDA0` shows how much memory a disk uses and the total size
of all RAM disks against the limit:

```text
    Host memory in use               256 KB    RAM disks total            40000 of 512000 blocks
```

The device type of a RAM disk is `RAM_DISK` (the `DEVTYPE` item of
`F$GETDVI` is 58). Nothing on a RAM disk is ever written to the host.
Before you leave govax, copy anything you want to keep to another
volume.

#### RAM disks on a multiuser system

On a multiuser system, an ordinary user can't put a container in a
drive (that is an operator's job), but can mount the volume of one that
an operator attached, if the drive's protection allows, and can define
and mount RAM disks. A
`DEFINE/DEVICE` of an `MD` device by a user without `CMKRNL` defines a
*user's RAM disk*, which differs from the others in these ways:

- Its device is allocated to the user's job, and remains allocated
  after `DISMOUNT`. Another job can't define the unit again
  (`%SYSTEM-W-DEVALLOC`) or mount it (`%MOUNT-F-DEVALLOC`).
- The RAM disks of one username, over all of its jobs, can total no more
  than `vax.ramdisk.user` blocks (65,536 unless set). A definition that
  would exceed that quota is rejected:

  ```text
  %GOVAX-E-RAMQUOTA, your RAM disks would total 70000 blocks (quota 65536)
  -GOVAX-I-RAMKEY, the limit is configuration key vax.ramdisk.user
  ```

- When the job ends, the disk's memory is released, so its contents are
  lost. If another job still has the disk mounted then (it was mounted
  `/SHARE`, `/GROUP`, or `/SYSTEM`), the disk remains until its last
  mount is dismounted, and it counts toward the owner's quota until
  then.

The disk also counts toward `vax.ramdisk.limit`, as every RAM disk does.
To let other jobs use the disk, mount it `/SHARE`. A RAM disk defined with
`CMKRNL` lasts until govax ends, as in a single-user session. VMS has no
counterpart to the user's RAM disk or its quota.

#### The scratch volume

The startup and login procedures that govax supplies create a RAM disk
for scratch files, as a VMS system manager might.
`SYS$MANAGER:SYSTARTUP_VMS.COM` defines and mounts the disk:

```text
$ set noon
$ define/device/nolog mda0 /maxblock=40000
$ if $status then mount/nolog mda0: scratch
$ if f$getdvi("MDA0","MNT") then -
      set security/protection=(s:rwe,o:rwe,g:rwe,w:rwe) mda0:[000000]000000.dir
$ set on
```

`SYS$MANAGER:SYLOGIN.COM` then gives each account that logs in a
directory on the disk, `MDA0:[username]`, which only that account and
the system can use, and defines `SYS$SCRATCH` to point to it:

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

After you log in, therefore, `SYS$SCRATCH:` is a private directory held
in memory. In both files, the commands shown are enclosed between
`-- begin --` and `-- end --` comment lines. To disable them, put `$!`
in front of each line. You can also change the size or the device. Both
files are yours to edit ([STARTUP.COM and
SYSTARTUP_VMS.COM](#startupcom-and-systartup_vmscom)). A system volume
that was created before govax supported RAM disks keeps its existing
copies of the two files, and you can add these commands to them by hand.

### Directories, versions, and the default directory

Volume files have VMS names:
`device:[directory.subdirectory]name.type;version`. Every file you
create is a new version, and commands that read a file use the highest
version unless you specify one. `SET DEFAULT` sets the default device
and directory, which supply any part of a name that you omit:

```text
$ SET DEFAULT DUA1:[WORK]
$ SET DEFAULT [.SRC]           ! DUA1:[WORK.SRC]
$ SET DEFAULT [-]              ! back up to DUA1:[WORK]
$ SHOW DEFAULT
  DUA1:[WORK]
```

`CREATE/DIRECTORY` creates a directory, along with any missing parent
directories. `DIRECTORY` lists files. `PURGE` removes old versions.
`DELETE` requires a version (`;`, `;3`, or `;*`), as on VMS.

### File protection

As on VMS, every file on a volume has a security profile: an owner (a
UIC such as `[200,1]`), a protection code, and an optional access
control list (ACL). govax checks the profile on every access, following
the rules in DIGITAL's *Guide to System Security*. The RMS services, the
ACP I/O functions, the image activator, and every DCL utility all use
the same check. Host files have no security profile. A volume has a
profile of its own, which govax checks before the file's ([Volume
protection](#volume-protection)).

A protection code grants each of four categories of user some
combination of read (R), write (W), execute (E), and delete (D) access:

```text
(S:RWED,O:RWED,G:RE,W)      ! SYSTEM, OWNER, GROUP, WORLD
```

A process belongs to one or more categories:

- SYSTEM, if the group number of its UIC is a system group (up to
  `vax.sysgen.maxsysgroup`, octal 10 by default) or if it owns the
  volume.
- OWNER, if its UIC matches the file's owner.
- GROUP, if its group number matches the group of the file's owner.
- WORLD, always.

The process receives the access granted to every category it belongs
to. An ACL is evaluated before the protection code. The first
identifier entry that matches the process determines the access,
regardless of the protection code, except that the SYSTEM and OWNER
categories keep the access the code grants them. SYSTEM and OWNER also
always have control access, which is the access required to change a
security profile. (No one has control access to a file owned by `[0,0]`
unless an ACL grants it.) Privileges override the protection code:
SYSPRV places a process in the SYSTEM category, GRPPRV does the same for
files owned by the process's group, READALL grants read access, and
BYPASS grants all access.

The console process runs as `SYSTEM`, UIC `[1,4]`, with every
privilege, so no access is denied to it until it turns privileges off.
You can turn privileges off with `SET PROCESS/PRIVILEGES` to see what
would be denied to a user without them. (The SYSTEM UIC still places
the process in the SYSTEM category.) `SET UIC [g,m]`, which needs
CMKRNL, gives the process another UIC, so that it can see what an owner,
a member of a group, or a stranger may do; `SET UIC [SYSTEM]` puts it
back. Turn CMKRNL off only after the last SET UIC: without it, SET UIC
is refused.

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

The protection of a new file is taken from the first of these that
applies:

1. The previous version of the file.
2. The default protection ACE of the file's directory.
3. The default protection of the process. `SHOW PROTECTION` displays
   it, `SET PROTECTION=(code)/DEFAULT` changes it, and
   `vax.sysgen.rms_fileprot` sets the value a process starts with.

The owner of a new file is the UIC of the process, or the owner of the
directory in the cases where the VMS rules specify that. The file also
receives the directory's ACEs that are marked `OPTIONS=DEFAULT`. A
program can specify an owner and protection with a XABPRO.

The following commands work with file protection: `SET SECURITY` (and
its older forms `SET FILE/OWNER_UIC`, `SET FILE/PROTECTION`, `SET
PROTECTION`, and `SET ACL`), `SHOW SECURITY` and `SHOW ACL`,
`DIRECTORY/SECURITY` and `/ACL`, the `/PROTECTION` and `/OWNER_UIC`
qualifiers of `CREATE` and `COPY`, `SHOW PROTECTION`, and `SET
PROCESS/PRIVILEGES` (sections 6.1 and 6.6). Programs can call the
corresponding services: `$CHKPRO`, `$CHECK_ACCESS`, `$GET_SECURITY`,
`$SET_SECURITY`, `$PARSE_ACL`, `$FORMAT_ACL`, `$CHANGE_ACL`, and
`$SETDFPROT` (Appendix A). The macros for these services are in the
govax system macro library. Use AUTHORIZE to create accounts other than
SYSTEM and the identifiers that an ACL can name ([Accounts and logging
in](#accounts-and-logging-in)). Alarm and audit entries are stored and
displayed but have no effect. For the other operations that each
privilege controls, see [Privileges](#privileges) in section 11.

### Volume protection

A volume also has an owner, a protection code, and an optional ACL.
The volume's home block records its owner and protection, and the file
`[000000]SECURITY.SYS` holds the whole profile, the ACL included. Every
access that checks a file's profile checks the volume's first. A
volume's protection code grants four kinds of access:

| Protection code letter | ACE access keyword | Access |
| --- | --- | --- |
| R | READ | Look up, read, and run the files on the volume. |
| W | WRITE | Write the files on the volume. |
| C | CREATE | Create files and directories on the volume. |
| D | DELETE | Delete or rename the files on the volume. |
| | CONTROL | Change the volume's profile. |

A new file needs C access to the volume as well as write access to its
directory. The categories are a file's, the volume's owner taking the
OWNER category. SYSPRV places a process in the SYSTEM category and
READALL grants read access, as for a file, so a volume whose every
category has only R access lets no one but a BYPASS process create a
file there. BYPASS alone passes every check.

A volume that INITIALIZE creates grants all access to every category,
`(S:RWCD,O:RWCD,G:RWCD,W:RWCD)`, so its protection limits nothing until
someone changes it. The volume's owner can always change its
protection, so an owner who takes away their own access can give it
back. govax's own work on a volume runs with BYPASS, so a narrowed
volume, the system volume included, never stops the system.

MOUNT's `/OWNER_UIC` and `/PROTECTION` replace the volume's owner and
protection for one mount ([MOUNT and DISMOUNT](#mount-and-dismount)).
`SET VOLUME/OWNER_UIC` and `/PROTECTION` change the volume itself, and
`SET SECURITY/CLASS=VOLUME` changes its ACL too ([SET
VOLUME](#set-volume) and [SET SECURITY, SET ACL, SET FILE, and SET
PROTECTION](#set-security-set-acl-set-file-and-set-protection)). `SHOW
SECURITY/CLASS=VOLUME` displays the profile:

```text
$ SET VOLUME/PROTECTION=(S:RWCD,O:RWCD,G:RC,W:R)/OWNER_UIC=[200,1] DUA2:
$ SET SECURITY/CLASS=VOLUME -
_$ /ACL=(IDENTIFIER=[300,*],ACCESS=READ+WRITE+CREATE) DUA2:
$ SHOW SECURITY/CLASS=VOLUME DUA2:

WORK2 object of class VOLUME
     Owner: [200,1]
     Protection: (System: RWCD, Owner: RWCD, Group: RC, World: R)
     Access Control List:
          (IDENTIFIER=[300,*],ACCESS=READ+WRITE+CREATE)
```

Here group 200 may read and create files on the volume but not write
or delete them, other users may only read, and the users in group 300
may read, write, and create.

### Accounts and logging in

govax implements VMS accounts so that you can test file protection and
privileges as a user other than SYSTEM. An account is a username with a
UIC, privileges, quotas, a home directory, and an optional password.
Accounts are stored in the **authorization file**, which is the govax
equivalent of SYSUAF.DAT. It is a JSON file on the host,
`sysuaf.json` in the root directory of the profile unless
`vax.authorization.file` names another file. The first time govax starts, it creates the file with two
accounts: SYSTEM, with UIC `[1,4]` and every privilege, which is the
account process 1 has always used; and DEFAULT, the template record
from which new accounts are copied. The file is readable JSON, but use
AUTHORIZE to change it. If govax can't parse the file, it reports the
line in error and does not start.

**Logging in.** Process 1 logs in after STARTUP.COM completes. It logs
in as SYSTEM unless `--user` (`-u`) names another account:

```text
% govax --user smith
    Last interactive login on Monday, 16-NOV-2026 09:12
$ SHOW DEFAULT
  DUA1:[SMITH]
$ WRITE SYS$OUTPUT F$GETJPI("","USERNAME"), F$GETJPI("","CURPRIV")
SMITH       TMPMBX,NETMBX
```

The process receives the account's username, UIC, privileges (the
authorized privileges, with the default privileges as its current
privileges), priority, quotas, and the identifiers that its UIC holds.
The account's home device and directory become `SYS$LOGIN`,
`SYS$LOGIN_DEVICE`, and `SYS$SCRATCH` (executive-mode names in the job
table, as on VMS) and the default directory. SYLOGIN.COM then redefines
`SYS$SCRATCH` to point to the account's directory on the scratch
volume, if there is one ([The scratch volume](#the-scratch-volume)).

The SYSTEM account's home directory is `SYS$SYSROOT:[SYSMGR]`, as on
VMS, unless the configuration sets `vax.default.volume.directory`,
which takes precedence. Without a system volume, the home directory is
the directory in which govax started.

If the account is flagged DISUSER, or if it is not in the authorization
file, govax stops before running anything (`%LOGIN-F-DISUSER, account
is disabled`) and exits with status 1. SYSTEM is the exception, as at
a VMS console: a disabled SYSTEM logs in, with a warning after the
last-login lines (`%GOVAX-W-DISUSER, SYSTEM is disabled and may log in
only at the console`), so that a system manager is never locked out. govax also stops, with the
message that VMS gives, for an account that has expired (`Your account
has expired; contact your system manager`) and for one whose user
ignored the last warning about an expired password (`Your password has
expired; contact your system manager`; see **Password and account
expiration**, below). The one-shot subcommands log in the same way, so `govax --user smith run PROG` runs a program as SMITH.

**Passwords.** govax never asks for a password when you start it:
whoever runs govax at the host can log in to any account, with or
without a password, in single-user govax and as the console of a
multiuser system. So you can create accounts just to keep your work in
separate directories, or to test protection and privileges, and switch
between them with `--user`. A password matters only for logging in
over SSH to a multiuser system, which an account without one can't do
(see [Accounts for SSH users](#accounts-for-ssh-users)). Passwords are
stored only as Argon2id hashes and, as on VMS, are not case-sensitive.
A password's expiration still applies at the console: a login there
asks for a new password when the account's password has expired, even
though it didn't ask for the old one.

**Password and account expiration.** As on VMS, a password can expire,
and so can an account. AUTHORIZE sets the rules for each account:

- `/PWDLIFETIME` is how long a password lasts after it is changed: 90
  days for a new account (DEFAULT's), and none for SYSTEM.
- `/PWDEXPIRED` makes the password **pre-expired**: it is good for one
  login, at which the user must choose a new one. A password that
  AUTHORIZE sets with `/PASSWORD` is pre-expired unless you also
  specify `/NOPWDEXPIRED`, so that only the account's user knows the
  password they use. A pre-expired password expires only if the account
  also has a lifetime.
- `/PWDMINIMUM` is the shortest password that the user can choose: 6
  for a new account, 8 for SYSTEM.
- `/EXPIRATION` is when the account itself stops working.

An authorization file written before govax kept these rules keeps its
accounts working as they did: their passwords never expire, and their
minimum is 8. Its DEFAULT account takes the rules above, so accounts
that you add later expire as on VMS.

At an interactive login, at the console or in a session, after the
welcome and the last logins' lines:

- Within five days of the password's expiration, govax warns at each
  login:

  ```text
  WARNING - Your password expires on Saturday, 12-DEC-2026 03:18
  ```

- When the password has expired, the user must choose a new one before
  the login continues. No old password is asked for. The new password
  must meet SET PASSWORD's rules (see [SET PASSWORD](#set-password)),
  and each refusal asks again:

  ```text
  Your password has expired; you must set a new password to log in


  New password:
  Verification:
  Password length must be between 6 and 32 characters; password not changed
  Please try again or press <CTRL/Y> to abort login


  New password:
  Verification:

  $
  ```

  Ctrl/Y abandons the login, which then changes nothing: the password
  stays expired, and the login isn't recorded as the last one. At the
  console, govax then exits with status 1. A one-shot command
  (`govax "command"`) skips the change and the warning, as it skips
  the login procedures.
- An account flagged DISFORCE_PWD_CHANGE isn't made to change an
  expired password. Instead, the login warns once (`WARNING - Your
  password has expired; update immediately with SET PASSWORD!`) and
  continues, and the account is flagged PWD_EXPIRED. Until the user
  changes the password, every later login is refused. AUTHORIZE's
  `/PASSWORD` clears the flag.
- An account flagged LOCKPWD can't change its password, so an expired
  one ends the login: `Your password has expired; contact your system
  manager`.

An expired account, and an account flagged PWD_EXPIRED, can't log in
at all, over SSH or in a batch job either. A batch job is not asked for
a password, so an expired password doesn't stop one.

SET PASSWORD, and the change at login, refuse a password that the user
chose before, from the account's **password history**. The history
keeps the passwords that the user replaced in the last 365 days, at
most 60 of them. Passwords that AUTHORIZE gave are not kept. To change
these limits, define `SYS$PASSWORD_HISTORY_LIFETIME` (days, 1 to 28000)
or `SYS$PASSWORD_HISTORY_LIMIT` (passwords, 1 to 2000) in the system
table at executive mode, for example in SYSTARTUP_VMS.COM:

```text
$ DEFINE/SYSTEM/EXECUTIVE_MODE SYS$PASSWORD_HISTORY_LIMIT 100
```

An account flagged DISPWDHIS has no history check. govax's password
dictionary is its own short list of the passwords that guessers try
first, not VMS's list of English words (see [SET PASSWORD](#set-password)).
govax doesn't generate passwords (`/GENERATE_PASSWORD`).

**The login procedures.** In a session, after the login, DCL runs
`SYS$SYLOGIN` and then the account's login procedure. STARTUP.COM
defines `SYS$SYLOGIN` as `SYS$MANAGER:SYLOGIN.COM`, a file that govax
creates once and then leaves for you to maintain. The account's
procedure is the one named by its LGICMD field, or
`SYS$LOGIN:LOGIN.COM`. As on VMS 7.1, the account's procedure runs at
command level 1, and SYLOGIN runs before it at level 2. A procedure
that is missing, or that the account can't read, is skipped silently. A
warning in a procedure doesn't stop it. An error ends that procedure,
and the login continues to the prompt. Verification is off in an
interactive session and on in a batch job (see [6.7 Batch
queues](#67-batch-queues)). A one-shot
command runs neither procedure, so its output is the same no matter
which account logs in.

**AUTHORIZE** creates and changes accounts, as the VMS utility does.
`AUTHORIZE` alone prompts with `UAF>` until you enter EXIT or Ctrl/Z,
and `AUTHORIZE command` runs one command. `MCR AUTHORIZE` and `RUN
SYS$SYSTEM:AUTHORIZE` are equivalent. The commands are ADD, COPY,
MODIFY, DEFAULT, REMOVE, RENAME, SHOW, LIST, and the identifier
commands (ADD/IDENTIFIER, GRANT/IDENTIFIER, SHOW/RIGHTS, ...). HELP
inside AUTHORIZE reads a separate help library,
`SYS$HELP:UAFHELP.HLB`. Only a process that is allowed to write
SYSUAF.DAT can change the authorization file: SYSTEM, any process with
a system-group UIC, or a process with SYSPRV. AUTHORIZE keeps a
password's lifetime and minimum length and an account's expiration
date (`/PWDLIFETIME`, `/PWDMINIMUM`, `/EXPIRATION`). A password that
`/PASSWORD` sets is pre-expired unless you also specify
`/NOPWDEXPIRED` (see **Password and account expiration**, above).
govax doesn't keep
access times, so `/ACCESS` and `/PRIMEDAYS` are not accepted. The login
flags that have an effect are DISUSER, AUTOLOGIN, LOCKPWD,
DISFORCE_PWD_CHANGE, PWD_EXPIRED, and DISPWDHIS. An account flagged
AUTOLOGIN can't log in over SSH (see [Accounts for SSH
users](#accounts-for-ssh-users)).

```text
$ AUTHORIZE ADD SMITH/UIC=[200,1]/DEVICE=DUA1:/DIRECTORY=[SMITH] -
      /FLAGS=NODISUSER/PRIVILEGES=(NOALL,TMPMBX,NETMBX) -
      /DEFPRIVILEGES=(NOALL,TMPMBX,NETMBX)/PASSWORD=SECRET
%UAF-I-ADDMSG, user record successfully added
%UAF-I-RDBADDMSGU, identifier SMITH value [000200,000001] added to rights database
```

A new account is copied from DEFAULT, which is flagged DISUSER, so you
must specify `/FLAGS=NODISUSER` before the account can log in. SMITH's
password is pre-expired, so SMITH chooses a new one at the first login.
Add `/NOPWDEXPIRED` to give a password that the user keeps.
AUTHORIZE adds the privileges you name to those of DEFAULT, so specify
`NOALL` first to grant exactly the privileges listed. AUTHORIZE doesn't
create the home directory.

**ADDUSER.COM** performs the whole task. Run `@SYS$MANAGER:ADDUSER` as
SYSTEM. The procedure:

1. Prompts for the username, the owner, the UIC (offering the first
   free member number in the group), the password (typed twice and not
   echoed), the home device and directory (offering the default volume
   and `[username]`), and the privileges.
2. Runs `AUTHORIZE ADD`.
3. Creates the home directory, owned by the account, with protection
   (S:RWE,O:RWE,G,W), or transfers ownership of an existing directory
   to the account.
4. Writes a starter LOGIN.COM in the home directory.
5. Explains how to log in.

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
On a multiuser system, SMITH can also log in with an SSH client.
Its password is pre-expired: the first login asks for a new one.
```

When you are logged in as SMITH, you can read the files on the system
volume but not change them, you can write to SMITH's home directory,
and every privilege and protection check uses SMITH's UIC and
privileges. As on VMS, a subprocess runs under the account of its
owner.

### Disk quotas

A volume can limit how many blocks each user's files take, as on VMS.
The limits are kept on the volume itself, in a quota file,
`[000000]QUOTA.SYS`. Each owner (a UIC, or a resource identifier) has an
entry with three numbers, all in blocks:

- the **usage**: what the owner's files take now. A file is charged
  its blocks and one block for each of its headers;
- the **permanent quota**: how much the owner may take;
- the **overdraft**: how far past the quota a file that is open and
  growing may go.

A volume that has no quota file has no quotas, and govax never creates
one by itself: neither INITIALIZE nor the system volume does.

**Turning quotas on.** Create the quota file with SYSMAN's DISKQUOTA
CREATE, count what each owner already has with REBUILD, and give each
user an entry:

```text
$ MCR SYSMAN
SYSMAN> DISKQUOTA CREATE/DEVICE=DUA2:
SYSMAN> DISKQUOTA REBUILD/DEVICE=DUA2:
SYSMAN> DISKQUOTA MODIFY/DEVICE=DUA2: [0,0]/PERMQUOTA=2000/OVERDRAFT=200
SYSMAN> DISKQUOTA ADD/DEVICE=DUA2: [200,1]/PERMQUOTA=100/OVERDRAFT=20
SYSMAN> DISKQUOTA SHOW/DEVICE=DUA2: *
%SYSMAN-I-QUOTA, disk quota statistics on device DUA2: --
Node GOVAX
     UIC                  Usage        Permanent Quota   Overdraft Limit
[0,0]                     0            2000              200
[SYSTEM]                  17           1000              100
[200,1]                   0            100               20

SYSMAN> EXIT
```

The entry for [0,0] holds the limits that ADD gives an owner when you
omit `/PERMQUOTA` or `/OVERDRAFT` (CREATE sets them to 1000 and 100).
REBUILD adds an entry for each owner of files that has none.

From then on, MOUNT turns the volume's quotas on whenever it mounts the
volume for writing. `MOUNT/NOQUOTA` leaves them off, and so does
DISKQUOTA DISABLE, until ENABLE or the next MOUNT. A volume mounted
read-only never has its quotas on. govax writes the quota file after
every change, so there is no quota cache to lose in a crash.

**What is refused.** While quotas are on, every file that a process
creates or extends is charged to the file's owner:

- A new file must fit within the owner's permanent quota.
- A file that is open and growing is refused the first time it would
  pass the quota. After that refusal, it may grow into the overdraft,
  and the last extension is cut to what is left.
- An owner with no entry can't create or extend files.
- A file given to another owner (`SET FILE/OWNER_UIC`) must fit within
  the new owner's quota.
- A process with the EXQUOTA privilege passes every limit, and its
  files are still charged. SYSTEM holds EXQUOTA.

A refusal is `SS$_EXDISKQUOTA`. Here, SYSTEM's quota on DUA2 is 30
blocks, and SYSTEM has given up EXQUOTA:

```text
$ SET PROCESS/PRIVILEGES=NOEXQUOTA
$ COPY SYS$SYSTEM:FCALC.EXE DUA2:[WORK]
%COPY-E-OPENOUT, error opening DUA2:[WORK]FCALC.EXE; as output
-RMS-E-CRE, ACP file create failed
-SYSTEM-F-EXDISKQUOTA, disk quota exceeded
%COPY-W-NOTCOPIED, SYS$SYSROOT:[SYSEXE]FCALC.EXE;10 not copied
$ SHOW QUOTA/DISK=DUA2:
  User [SYSTEM] has 19 blocks used, 11 available,
  of 30 authorized and permitted overdraft of 5 blocks on DUA2
```

**When the usage is wrong.** Files that change while quotas are off
aren't charged, so the usage in the quota file can drift from the
truth. ANALYZE/DISK_STRUCTURE reports each owner whose usage is wrong,
and `/REPAIR` corrects it. REBUILD does the same:

```text
$ ANALYZE/DISK_STRUCTURE DUA2:
Analyze/Disk_Structure for _GOVAX$DUA2: started on 11-DEC-2026 07:57:11.20

%ANALDISK-W-INCQUOTA, QUOTA.SYS indicates 19 blocks used,
	actual use is 546 blocks for [SYSTEM]
$ ANALYZE/DISK_STRUCTURE/REPAIR DUA2:
...
$ SHOW QUOTA/DISK=DUA2:
  User [SYSTEM] has 546 blocks used, 516 OVERDRAWN,
  of 30 authorized and permitted overdraft of 5 blocks on DUA2
```

**SYSMAN.** `MCR SYSMAN` or `RUN SYS$SYSTEM:SYSMAN` starts VMS's system
management utility, which prompts with `SYSMAN>` until you enter EXIT or
Ctrl/Z. It requires the OPER privilege (`%SYSMAN-E-NOOPER` otherwise).
govax's SYSMAN has the DISKQUOTA commands, SHUTDOWN NODE, and the
utility's frame:

| Command | What it does |
| --- | --- |
| `DISKQUOTA CREATE` | Creates the quota file and turns quotas on (needs SYSPRV, a system UIC, or the volume's ownership) |
| `DISKQUOTA ADD owner [/PERMQUOTA=n] [/OVERDRAFT=n]` | Adds an entry, its usage 0 |
| `DISKQUOTA MODIFY owner [/PERMQUOTA=n] [/OVERDRAFT=n]` | Changes an entry's limits |
| `DISKQUOTA REMOVE owner` | Removes an entry (`DELETE` is a synonym) |
| `DISKQUOTA SHOW owner [/OUTPUT[=file]]` | Displays entries; `owner` may be `*`, `[g,*]`, or `[*,m]` |
| `DISKQUOTA REBUILD` | Counts every owner's usage again |
| `DISKQUOTA ENABLE` and `DISABLE` | Turn quotas on and off |
| `SHOW` and `SET ENVIRONMENT` | The nodes that commands act on: always this one |
| `SHOW` and `SET PROFILE` | The default device and directory, and the privileges, that the commands use |
| `DO command` | Runs a DCL command in a subprocess |
| `SHUTDOWN NODE [/MINUTES_TO_SHUTDOWN=n] [/REASON=text] [/REBOOT_TIME=text]` | Shuts the system down after warning its users (see [Shutting down with warnings](#shutting-down-with-warnings-shutdown-node)) |
| `SPAWN`, `ATTACH`, `@file`, `HELP` | As in DCL; HELP reads `SYS$HELP:SYSMANHELP.HLB` |

Each DISKQUOTA command takes `/DEVICE=device`; without it, the command
uses SET PROFILE's device, or else your default device. An owner is a
UIC (`[200,1]`, `[SMITH]`) or an identifier name. Changing entries needs
write access to the quota file, and seeing another owner's entry needs
read access. SYSMAN's other VMS commands (LICENSE, PARAMETERS, STARTUP,
and the rest) are not provided.

**DISKQUOTA.** VMS's older utility, `RUN SYS$SYSTEM:DISKQUOTA`, is
there too. It prompts with `DISKQ>`, works on the device that `USE
device` names (SYS$DISK's by default), and has the same commands
without `/DEVICE`: ADD, MODIFY, REMOVE, SHOW, CREATE, REBUILD, ENABLE,
and DISABLE. Its HELP reads `SYS$HELP:DISKQUOTAHELP.HLB`.

**Programs.** A VAX program manages quotas with `$QIO`
`IO$_ACPCONTROL` on a channel to the disk, as on VMS: `FIB$C_ENA_QUOTA`,
`DSA_QUOTA`, `ADD_QUOTA`, `EXA_QUOTA`, `MOD_QUOTA`, and `REM_QUOTA`, with
the wildcard and modify flags in `FIB$L_CNTRLVAL`, the context of a
wildcard search in `FIB$L_WCC`, and `FIB$C_LOCK_VOL` and `UNLK_VOL`
around a change of usage. `$FIBDEF` in govax's macro library defines
them all. As on VMS 7.1: `FIB$L_WCC` is the entry's record number in
QUOTA.SYS, and a search that finds no more returns `SS$_NODISKQUOTA`
with the file's record count there; ADD takes the usage you give; REM
of an entry still charged returns `SS$_OVRDSKQUOTA`, a success; a
usage change without the lock is `SS$_ACCONFLICT`; and ENA needs the
quota file's ID in `FIB$W_FID` (`SS$_NOSUCHFILE` without it). VMS 7.1 has no `$DQFDEF`, so define the quota record's
offsets yourself (flags 0, UIC 4, usage 8, quota 12, overdraft 16; 32
bytes).

**Differences from VMS.** There is no quota cache and no `/CACHE=QUOTA`,
SYSMAN manages only this node, a volume is never part of a volume set,
and host files have no quotas.

### Moving files between the host and a volume

`COPY` copies files between the host and a volume, or between two
volume locations. `/HOST` after either file name marks that name as a
host path. Without `/HOST`, each name follows the rules in [How govax
decides which kind a name is](#how-govax-decides-which-kind-a-name-is),
so a quoted path that contains a `/` is also a host file:

```text
$ COPY "prog.mar"/HOST DUA1:[WORK]       ! host to volume, same name
$ COPY "prog.mar"/HOST *                 ! the same, into the default directory
$ COPY PROG.LIS "prog.lis"/HOST          ! volume to host
$ COPY PROG.LIS "./prog.lis"             ! the same: the "/" makes it a host path
$ COPY *.MAR [BACKUP]*.SAV               ! volume to volume, wildcards
```

The way the contents are copied depends on the kind of file:

- **Text** is written to a volume as variable-length records, one for
  each line, with the host line endings removed. It is written back to
  the host as lines that end in LF, or in CRLF if you specify `/CRLF`.
- **Object modules** (`.OBJ`) are always copied record by record. On
  the host they are stored in the ODS-2 record layout (a 2-byte length
  followed by the record, padded to an even length), so a `.OBJ` file
  survives a round trip to the host unchanged.
- **Other binary files**, such as an image (`.EXE`) or a library,
  require `/BINARY`, which copies the bytes exactly. A copy from one
  volume location to another always preserves the file's record format.

```text
$ COPY/BINARY "fromvax.exe"/HOST DUA1:[WORK]PROG.EXE
```

To move a whole directory tree and preserve the record format, dates,
protection, and other attributes of each file, use a VMS save set.
`BACKUP` writes a save set to the host or reads one from it (see
[BACKUP](#backup)). A save set that was created on a VAX and
transferred by binary FTP can be restored directly.

### Logical names

Logical names work as they do on VMS. The commands are `DEFINE`,
`ASSIGN`, `DEASSIGN`, `SHOW LOGICAL`, `SHOW TRANSLATION`, and
`CREATE/NAME_TABLE`. Process, job, group, and system tables, access
modes, search lists, and the CONCEALED and TERMINAL attributes are all
supported. File names are translated through logical names both by the
console commands and by RMS in a running program:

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

A *rooted* logical name is one whose equivalence string ends its
directory specification with a period. The named directory then behaves
like the master file directory of a volume: its subdirectories appear
as top-level directories, the root itself is `[000000]`, and nothing
above the root can be reached. A rooted name is usually also concealed,
in which case every command and program displays the logical name
rather than its translation:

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

The last line shows the physical form of a name: the root followed by
the directory below it. You can also type a name in this form. A rooted
name that isn't concealed also works, and is displayed in the physical
form everywhere, but `SET DEFAULT` doesn't accept it, which matches VMS.
A root can have at most 7 directory levels, and the directory below it
at most 8. The system logical names are rooted ([The system
volume](#the-system-volume)).

govax predefines `SYS$INPUT`, `SYS$OUTPUT`, `SYS$ERROR`, and
`SYS$COMMAND` to refer to the terminal, which is opened as a set of
process-permanent files in the way that LOGINOUT opens them on VMS. The
equivalence string of each name has the special form that directs RMS
to the open file, and `SHOW LOGICAL` and `F$TRNLNM` display it as the
device, `_GOVAX$TTA0:`. DCL defines its own `SYS$OUTPUT` in supervisor
mode, naming the same file. While a command procedure runs, DCL defines
`SYS$INPUT` as the procedure file and `SYS$OUTPUT` as the procedure's
`/OUTPUT` file (see "Command procedures"). For this reason, `SHOW
LOGICAL/PROCESS` lists `SYS$OUTPUT` twice, once as `[super]` and once
as `[exec]`.

govax also predefines the following names:

- `TT` (`TTA0:`, concealed, in executive mode)
- `SYS$DISK` (set by `SET DEFAULT`)
- `DISK$label` for each mounted volume
- The date-format names `LIB$DT_FORMAT` and `LIB$DT_INPUT_FORMAT`

Mounting the system volume defines `SYS$SYSDEVICE`, `SYS$SYSROOT`,
`SYS$COMMON`, and `SYS$SPECIFIC`. STARTUP.COM defines the other system
names (`SYS$SYSTEM`, `SYS$MANAGER`, `SYS$HELP`, `SYS$LIBRARY`,
`SYS$SHARE`, `SYS$SOURCES`). All of these are defined in the system
table in executive mode ([The system volume](#the-system-volume)).

`SYS$LOGIN` is defined only in an interactive session at the console.
It is not defined when govax runs a single command from the host
command line, as in `govax console show logical`.

### Devices

`SHOW DEVICES` lists the devices: the terminal `TTA0:`, the null device
`NLA0:` (data written to it is discarded, and a read returns end of
file), the line printer `LPA0:` (and `LPA1:` to `LPA7:` when they are
configured; `HELP CONFIGURATION KEYS`), and the disk drives, including
RAM disks ([RAM disks](#ram-disks)).
`SHOW PRINTER LPA0:` displays a printer's characteristics, and
`SET PRINTER` (with the OPER privilege) changes them: `/PAGE`,
`/WIDTH`, `/[NO]LOWERCASE`, `/[NO]TRUNCATE`, `/[NO]WRAP`, and the rest
(`HELP SET PRINTER`). govax's printers start lowercase, since a host
printer prints lowercase letters. `ALLOCATE` reserves a device for your process
([ALLOCATE and DEALLOCATE](#allocate-and-deallocate)). A disk
controller has eight drives from the start, units 0 to 7 (`DUA0` to
`DUA7`), each empty until a container is put in it; a drive is listed
once it has had a container or has been named. Attaching a container to
a higher unit, or to another controller (`DKA0`), makes the drive. A
name beginning with `MD` is a RAM disk, which you must first create
with `DEFINE/DEVICE`. Programs can also create mailboxes (`$CREMBX`),
which appear as `MBAn:`. `SHOW DEVICE/FULL DUA1` displays the details
of a disk, which are read from the volume, and `SHOW DEVICE/FILES DUA1`
lists the files open on its volume, each with the name and process ID
of the process that has it open (the index file, which the file system
keeps open, with none). Every device's `Owner UIC`
and `Dev Prot` in `SHOW DEVICE/FULL` are its security profile, which
`SHOW SECURITY/CLASS=DEVICE` shows and `SET SECURITY/CLASS=DEVICE`
changes, and which decides who may allocate, open, read, and write it,
and mount a volume in a drive ([SET
SECURITY](#set-security-set-acl-set-file-and-set-protection), [MOUNT and
DISMOUNT](#mount-and-dismount)).

`DEFINE/DEVICE` defines a device with specified characteristics.
STARTUP.COM uses it for `TTA0:`, `NLA0:`, and the printers, and SYSTARTUP_VMS.COM uses
it for the RAM disk `MDA0:`. You don't normally need this command
except to create a RAM disk.

### The system volume

govax keeps its system files on a separate Files-11 volume called the
*system volume*. The volume is a container, `govax-system.dsk` in the
root directory of the profile, unless you choose another file. It is labeled `GOVAXSYS` and is mounted
on `DUA0:` every time govax starts, before any other volume. On the
first start, govax creates the volume from the files built into the
executable, which takes a fraction of a second. The container is a
sparse host file and occupies only the space that its files use.

#### What's on it

| Directory | Logical name | Files |
| --- | --- | --- |
| `[SYSTEM.SYSEXE]` | `SYS$SYSTEM` | `FCALC.EXE`, the calculator (see [FCALC](#fcalc-a-calculator)), and `PCALC.EXE`, the same program written in PL/I. `TYPE.EXE`, the TYPE command (see [TYPE](#type)). `WHAT.EXE`, the WHAT command (see [WHAT](#what-who-is-running-what)). `PAGEFILE.SYS`, the page file, when paging is on. |
| `[SYSTEM.SYSMGR]` | `SYS$MANAGER` | `STARTUP.COM`, `SYSTARTUP_VMS.COM`, `SYLOGIN.COM`, `SYSHUTDWN.COM`, and `ADDUSER.COM`. `CONSOLE.DCL` and `DEBUG.DCL`, the command grammars for the console and the debugger. |
| `[SYSTEM.SYSHLP]` | `SYS$HELP` | `HELPLIB.HLB`, `DBG$HELP.HLB`, and `UAFHELP.HLB`, the help libraries for DCL, the debugger, and AUTHORIZE. The help source files are in `[.SOURCES]` (the debugger's `DEBUG.HLP` and `SYSDEBUG.HLP` in `[.SOURCES.DEBUG]`, and AUTHORIZE's `AUTHORIZE.HLP` in `[.SOURCES.AUTHORIZE]`). `[.EXAMPLES]`, which is `SYS$EXAMPLES`, holds WHAT's source, command definition, help, build procedure, and `WHAT.TXT`, which explains how to turn it on. `[.EXAMPLES.FCALC]` holds the Fortran 90 sources for fcalc and `BUILDFCALC.COM`. `[.EXAMPLES.PCALC]` holds the PL/I sources and include files for PCALC and `BUILDPCALC.COM`. `[.EXAMPLES.CLI]` holds LEDGER, a PL/I example of SET COMMAND and the CLI$ routines, with its command definition files and a `README.TXT` that builds and runs it. `[.EXAMPLES.DCLSHR]` holds the PL/I sources of `TYPE.EXE` and `DCLSHR.EXE`, `BUILDDCLSHR.COM`, `MYTYPE.CLD`, and a `README.TXT` on changing TYPE. |
| `[SYSTEM.SYSLIB]` | `SYS$LIBRARY`, `SYS$SHARE` | `STARLET.MLB`, the system macro library. `FORSYSDEF.TLB`, the FORTRAN definition modules. `PLIGSYSDEF.TLB`, the PL/I definition modules. `LIBRTL.EXE`, `LIBRTL2.EXE`, `MTHRTL.EXE`, `LBRSHR.EXE`, `SECURESHR.EXE`, `SECURESHRP.EXE`, `DECC$SHR.EXE`, and `CMA$TIS_SHR.EXE`, the run-time libraries, `MOUNTSHR.EXE` and `DISMNTSHR.EXE`, the `$MOUNT` and `$DISMOU` services, and `HFSRTL.EXE`, the host file library (see [Rebuilding a run-time library](#rebuilding-a-run-time-library)). `FTNRTL.EXE`, the FORTRAN run-time library. `PLIGRTL.EXE`, the PL/I run-time library. `DCLSHR.EXE`, routines for DCL commands written as programs, which TYPE uses. `JSONRTL.EXE`, the JSON library (see [The JSON library](#the-json-library-jsonrtl)). |
| `[SYSTEM.SYSMSG]` | `SYS$MESSAGE` | Message files, for `SET MESSAGE` (see [SET MESSAGE](#set-message)). |
| `[SYSTEM.SOURCES]` | `SYS$SOURCES` | `KERNEL.ASM` and `SSDEF.ASM`, the microkernel. The FTNRTL sources (`FTN_*.MAR`, `FTNRTL.OPT`) and `BUILDFTN.COM`. The PLIGRTL sources (`PLIRTL_*.MAR`, `PLIGRTL.OPT`) and `BUILDPLIGRTL.COM`. `STARLET.MAR`, `STARLETDEF.MAR`, and `BUILDSTARLET.COM`. The run-time libraries' sources: `RTLSHIM.MAR`, the macros they are built from, and for each library its modules (`LIB_*.MAR` for LIBRTL, `MTH_*.MAR` for MTHRTL, ...), its options file (`LIBRTL.OPT`), and its build procedure (`BUILDLIBRTL.COM`). `BUILDHELP.COM`, which rebuilds the help libraries. |
| `[SYSTEM]` | `SYS$SYSROOT:[000000]` | `GOVAX$FILES.DAT`, the list of files that govax supplied. `GOVAX$UPDATE.LOG`, the log of the updates made at each start. |

When govax mounts the volume, it defines `SYS$SYSDEVICE` (the volume's
device, `_DUA0:`) and `SYS$SYSROOT` (`_DUA0:[SYSTEM.]`, a rooted name).
Both are concealed. STARTUP.COM defines the remaining names, each as
`SYS$SYSROOT:[dir]`, in plain DCL that you can read and change.
`SYS$SYSROOT:[SYSLIB]` is therefore the directory `[SYSTEM.SYSLIB]`,
and system files are displayed in that form: the heading of `DIRECTORY
SYS$SYSTEM:` is `Directory SYS$SYSROOT:[SYSEXE]`.

`SYS$EXAMPLES` is `SYS$SYSROOT:[SYSHLP.EXAMPLES]`, as on VMS. It isn't a
rooted name, so the subdirectories of the examples are named from
`SYS$SYSROOT` (`SYS$SYSROOT:[SYSHLP.EXAMPLES.FCALC]`).

`SYS$COMMON` and `SYS$SPECIFIC` are also defined, for procedures and
programs that use them. They name the same root as `SYS$SYSROOT`. On
VMS the system root is `[SYS0.]`, a search list that includes a common
root; govax has one system and one root. `SYS$SOURCES` is a name unique
to govax.

Every program-development command reads these files through the
logical names, in preference to the copies built into govax:

- `MACRO` reads the macro library in `SYS$LIBRARY`.
- `FORTRAN` reads `FORSYSDEF.TLB`.
- `LINK` and `RUN` read `FTNRTL.EXE`, `PLIGRTL.EXE`, `LIBRTL.EXE`, and
  the other run-time libraries in `SYS$SHARE`.
- The console and the debugger read their command grammars.
- HELP and the debugger's HELP read their help libraries in `SYS$HELP`.
- STARTUP.COM reads the kernel source.

As a result, govax uses whatever changes you make on the volume. The
one exception is the PL/I library `PLIGSYSDEF.TLB`, which is provided
for reference. `PLI` doesn't search it, because it looks for the VMS
name, `PLISYSDEF.TLB`. To use a changed copy, put it where
`PLI$LIBRARY` points.

#### STARTUP.COM and SYSTARTUP_VMS.COM

`SYS$MANAGER:STARTUP.COM` is the govax startup procedure ([What happens
at startup](#what-happens-at-startup)). Its last command runs
`SYS$MANAGER:SYSTARTUP_VMS.COM`. As on VMS, this file is the place for
your site-specific startup commands: logical names, volumes to mount,
symbols, and `SET` commands. govax creates SYSTARTUP_VMS.COM once, when
it creates the volume, and never changes or replaces it afterward. (If
you delete it, it stays deleted.) The file as supplied contains
comments, the commands that create the scratch volume ([The scratch
volume](#the-scratch-volume)), and a commented-out block that starts
the batch queue manager and `SYS$BATCH` ([6.7 Batch
queues](#67-batch-queues)), and another that installs WHAT
([WHAT](#what-who-is-running-what)). You might add commands such as these:

```text
$! SYS$MANAGER:SYSTARTUP_VMS.COM
$ DEFINE/SYSTEM WORK$DISK DUA1:
$ DEFINE/SYSTEM/EXECUTIVE_MODE SYS$SHARE DUA1:[MYLIB],SYS$SYSDEVICE:[SYSTEM.SYSLIB]
$ SET PROMPT="VAX> "
$ EXIT
```

The second line makes `SYS$SHARE` a search list, so that `RUN` finds
your shareable images on `DUA1:` as well as the run-time libraries that
govax supplies, such as `FTNRTL.EXE` and `PLIGRTL.EXE`.

`SYS$MANAGER:SYLOGIN.COM` is handled the same way: govax creates it
once, and from then on it is yours to maintain. It is the system-wide
login procedure. STARTUP.COM defines the name `SYS$SYLOGIN` to point to
it, as the VMS startup procedure does. Use it for commands that every
account should run at login. The supplied version gives each account
its scratch directory, and has a commented-out `SET COMMAND` that gives
every user the WHAT command. Its first and last lines turn verification
off and then restore it, so a batch job's log doesn't show its lines
(see [6.7 Batch queues](#67-batch-queues)). If your `SYLOGIN.COM` lacks
them, its lines appear in every batch log; add `$ v = 'f$verify(0)` as
its first command and end it with `$ exit 1+0*f$verify(v)`.

A volume made by a govax older than WHAT has neither of WHAT's lines,
because these two files are never replaced. Add the lines yourself, as
`SYS$EXAMPLES:WHAT.TXT` shows them.

`SYS$MANAGER:SYSHUTDWN.COM` is the site's shutdown procedure, as on
VMS. A multiuser system runs it as SYSTEM while it shuts down (see
[Shutting down](#shutting-down)). The supplied version contains only
comments. Unlike SYSTARTUP_VMS.COM, it is updated like govax's other
files: a new version of govax replaces it only if you haven't changed
it (see [When govax is upgraded](#when-govax-is-upgraded)).

#### Who owns the system's files

Everything on the system volume is owned by `[SYSTEM]` (`[1,4]`), as
the VMS system files are. The protection of every file is
(S:RWED,O:RWED,G:RE,W:RE), and the protection of every directory is
(S:RWE,O:RWE,G:RE,W:RE). Any account can therefore read the files (to
run SYLOGIN.COM, for example, or to assemble with the macro library),
but only SYSTEM can change, add, or delete them. The page file has the
protection (S:RWED,O:RWED,G,W), so no other account can read it.

```text
$ DELETE SYS$SYSTEM:FCALC.EXE;*
%DELETE-W-FILNOTDEL, error deleting SYS$SYSROOT:[SYSEXE]FCALC.EXE;1
-RMS-E-PRV, insufficient privilege or file protection violation
```

govax sets these protections when it creates the volume. It also sets
them once on a volume that an older version of govax created. govax
records each file in `GOVAX$FILES.DAT` and doesn't set its protection
again, so a protection that you change with `SET SECURITY` is
preserved. As on VMS, a new version of a file takes the protection of
the previous version.

#### When govax is upgraded

govax compares the files on the volume with the files built into the
executable, using the list in `GOVAX$FILES.DAT`. It compares them at
the first start of a new or different govax executable, and at the
start after any session that wrote to the volume:

- A file that is missing is written again.
- A file that you haven't changed, and for which this version of govax
  has a newer copy, receives the new copy as a new version. The old
  version remains, so you can remove it with `PURGE` or retrieve it by
  version number.
- A file that you have changed (or rebuilt, as described below) is left
  alone. If this version of govax has a newer copy of the file, govax
  reports that once for each new copy:

  ```text
  %MOUNT-I-SYSKEPT, DUA0:[SYSTEM.SYSMGR]STARTUP.COM was changed - the new version from this govax was not installed
  ```

  To accept the new copy, delete or rename your version. The next start
  writes the new copy.

  A changed `CONSOLE.DCL` or `DEBUG.DCL` that this version of govax
  can't read, or that lacks a command it needs, isn't used: govax warns
  with `%GOVAX-W-SYSGRAMMAR`, gives the reason, and uses its own copy
  instead. A grammar file written for an earlier govax may have `/ID=`
  clauses on its statements, which govax no longer accepts; remove them,
  or accept the new copy.

govax logs each file that it writes at startup to an existing volume,
and each help library module that it inserts, replaces, or removes, as
a timestamped line in `SYS$SYSROOT:[000000]GOVAX$UPDATE.LOG`. The log is
created the first time there is something to record, and later entries
are appended to it (it never gets a new version). You can delete the
log; a later start creates it again when needed.

```text
 8-NOV-2026 14:03:22  UPDATED   [SYSTEM.SYSLIB]FTNRTL.EXE
 8-NOV-2026 14:03:22  WRITTEN   [SYSTEM.SYSHLP.SOURCES.DEBUG]DEBUG.HLP
 8-NOV-2026 14:03:22  REPLACED  [SYSTEM.SYSHLP]HELPLIB.HLB(COPY)
```

A start that has nothing to update writes nothing.

When nothing can have changed, govax skips the comparison, which
would otherwise read every file on the volume. A host file beside the
container, `govax-system.dsk.refreshed`, records which govax executable
last brought the volume up to date and the state of the container at
the end of that session. govax deletes it when it mounts the volume for
writing. At the end of a session, govax writes the file again if
nothing wrote to the volume after the comparison. A session that
creates, changes, or deletes a file on the volume leaves no such file,
so the next start compares again (and so writes a supplied file that you
deleted again). To compare the files at a start anyway, use the
`--system-refresh` option:

```text
govax --system-refresh
```

#### Rebuilding FTNRTL, PLIGRTL, and the macro library

`SYS$SOURCES` holds the sources for the two compiler run-time
libraries, `FTNRTL.EXE` (FORTRAN) and `PLIGRTL.EXE` (PL/I), and for the
system macro library. It also holds a procedure that rebuilds each one:

```text
$ @SYS$SOURCES:BUILDFTN
FTNRTL.EXE built and installed in SYS$SHARE
$ @SYS$SOURCES:BUILDPLIGRTL
PLIGRTL.EXE built and installed in SYS$SHARE
$ @SYS$SOURCES:BUILDSTARLET
STARLET.MLB built and installed in SYS$LIBRARY
```

Each procedure builds its target from the sources (with `MACRO` and
`LINK` for a run-time library, or with `LIBRARY` for the macro library)
and installs the result as a new version in `SYS$SHARE` or
`SYS$LIBRARY`. The new version is used from then on. A program that
was linked earlier runs with the new FTNRTL or PLIGRTL, and the next
`MACRO` command uses the new macro library. To make a change, edit a
source file first (`FTN_FORMAT.MAR`, `PLIRTL_STREAM.MAR`, or
`STARLET.MAR` to add a macro, for example), and then run the build. A
macro library built from unchanged sources is identical, byte for
byte, to the one that govax supplies, except for its date. To return
to the supplied version, delete the versions that you created. The
comments in `BUILDFTN.COM` and `BUILDPLIGRTL.COM` explain how to add a
module or an entry point.

The same sources build the libraries on a real VAX, for programs that
you compile with govax and run there (see [Running govax programs on
VMS](#running-govax-programs-on-vms)).

[Appendix E](#appendix-e-customizing-the-system-from-source) has more
information. It also covers the help libraries, fcalc, and how to
change the copies built into govax itself.

#### Rebuilding a run-time library

The run-time libraries in `SYS$SHARE` (LIBRTL, LIBRTL2, MTHRTL, LBRSHR,
SECURESHR, SECURESHRP, HFSRTL, DECC$SHR, CMA$TIS_SHR, MOUNTSHR, and
DISMNTSHR) are built by
govax's own `MACRO` and `LINK` from sources in `SYS$SOURCES`, and each
has a procedure that rebuilds it:

```text
$ @SYS$SOURCES:BUILDLIBRTL
LIBRTL.EXE built and put in SYS$SHARE
```

Each library has VMS's transfer vector: its routines at the offsets
VMS's library has them, under the same `GSMATCH`. A program linked on
VMS against VMS's LIBRTL runs against govax's, and a program linked
on govax runs against either. Behind each entry, most routines are a
three-instruction stub whose `XFC` instruction passes the call to
govax's Go code, so these images run only on govax. A few routines are
VAX code, such as `LIB$CALLG` (`LIB_CALLG.MAR`) and the C library's
`exit`, `atexit`, and string routines (`DEC_CRTL.MAR`).

To move a routine to VAX code, delete its line from the library's
stubs module (`LIB_SHIMS.MAR` for LIBRTL), write the routine in a
module of its own, add the module to the build procedure and the
options file, and run the procedure. The comments at the start of
each `BUILDname.COM` give the steps. Never move an entry of the
library's vector module or change its `GSMATCH`, because programs
depend on both. With `CMKRNL`, the procedure installs the new version
in place of the old one; without it, ask the system manager to. To
go back to govax's library, delete the versions you made.

The microkernel needs no build step. STARTUP.COM assembles
`SYS$SOURCES:KERNEL.ASM` each time govax starts, so an edited kernel
takes effect at the next start.

#### Multiple sessions and recovery

Only one govax session at a time can write to the system volume. A
second session that starts while the first is running mounts the volume
read-only:

```text
%MOUNT-I-SYSREADONLY, system volume /Users/me/.govax/default_root/govax-system.dsk in use by another govax session, mounted read-only
%MOUNT-I-MOUNTED, GOVAXSYS mounted on _GOVAX$DUA0:
```

The console and the host log also name the process that has the volume
(see [Which session has a file](#which-session-has-a-file-the-host-log)).
Any other container is refused to a second session, rather than mounted
read-only.

A read-only session doesn't update the volume's files and doesn't keep
a page file on the volume; `SHOW MEMORY` reports the reason. `DISMOUNT`
doesn't dismount the system volume.

If the system volume can't be used (it can't be created or mounted, or
its label isn't `GOVAXSYS`), govax reports the reason with
`%MOUNT-W-NOSYSVOL` and starts from its built-in files, as it does with
`--system-file none`. To start over with a new system volume, use
`--system-initialize`. govax renames the old container to
`govax-system.dsk.old` (replacing any previous file of that name) and
creates a new container. You can still mount the old container and copy
files from it. If another session is using the volume, govax leaves it
unchanged and mounts it read-only.

```sh
govax --system-initialize
```

`--system-file FILE` and `--system-device DEV` select a different
container or device for one run. The `vax.default.system.*` keys select
them for every run (see [System volume](#system-volume) in section 4).

---

## 6. DCL command reference

This section describes every command that the `$` prompt accepts,
grouped by purpose. For each command it gives the syntax and the
qualifiers you are most likely to use. `HELP command` at the prompt
displays the complete list.

The following general rules apply, as they do in DCL on VMS:

- You can abbreviate verbs, qualifiers, and keywords, provided the
  abbreviation is unique: `DIREC/SIZ`, `SHO DEF`, `SH SYS`.
- DCL examines only the first four letters of a verb or qualifier.
  Characters after the fourth are ignored, so `DIRECTORYXYZ`,
  `/PROTXYZ`, and `/OWNERSHIP` are accepted as DIRECTORY,
  `/PROTECTION`, and `/OWNER`, as on VMS. A keyword, by contrast, must
  be its full name or a valid abbreviation of it (`SHOW DEFAULTXYZ` is
  an error).
- Unquoted text is converted to uppercase. Quoted text keeps its case
  and its spaces. Inside a quoted string, `""` represents one quotation
  mark. A quoted string with no closing quotation mark runs to the end
  of the line.
- At the terminal, DCL prompts for a required parameter that you leave
  out (`$ COPY` asks `_From:` and then `_To:`). Ctrl/Z at the prompt
  cancels the command without changing `$STATUS`. In a command
  procedure, a missing parameter is `%DCL-W-INSFPRM`.
- Outside quotation marks, `!` begins a comment.
- At the terminal, DCL ignores one `$` at the start of a command, as it
  does the `$` that starts a procedure's command line. You can paste a
  command copied with its prompt (`$ DIR LOGIN.COM`). Only one `$` is
  removed: `$ $ DIR` gives `%DCL-W-IVVERB`, and so does `$ $ DIR` in a
  procedure. To define a symbol whose name starts with `$`, type the
  prompt's `$` first: `$ $FOO = 2`.
- A line that ends in `-` continues on the next line. DCL prompts for
  the continuation with an underscore (`_$ `).
- Qualifiers can follow the verb or a parameter. A qualifier that
  follows a file name might apply to that file only (`/HOST`,
  `/LIBRARY`).
- Each command sets `$STATUS` (see
  [Statuses](#statuses-status-and-severity)).
- A command reports a failure in VMS's form, `%FACILITY-S-IDENT, text`,
  where S is the severity: S (success), I (information), W (warning), E
  (error), or F (fatal). The lines under the message begin with `-` and
  say why. For a file, that is RMS's condition
  (`-RMS-E-FNF, file not found`). For a failure that VMS has no
  condition for, it is `-GOVAX-I-REASON` and the reason in words.
  Messages that belong to govax and to no VMS utility use the facility
  `GOVAX`. The configuration key `vax.messages.cause` adds the internal
  error behind a message on a last line, `-GOVAX-I-CAUSE`, which helps
  when you report a problem.

### 6.1 Files and directories

#### File selection qualifiers

Commands that accept a list of files share a set of qualifiers that
select among the files their specifications match, as the VMS commands
do. The commands are APPEND, COPY, DELETE, DIRECTORY, PURGE, RENAME,
SEARCH, SET DIRECTORY, SET FILE (all except `/EXPIRED` and `/BACKUP`,
which marks a file for BACKUP), SET SECURITY, SHOW SECURITY, SUBMIT,
and TYPE. BACKUP also accepts them, after its input specifier; see HELP
BACKUP.

```text
/SINCE[=time]  /BEFORE[=time]        files dated on or after, or before, the time
/CREATED  /MODIFIED  /EXPIRED  /BACKUP   which date they test (/CREATED by default)
/BY_OWNER[=uic]                      files with that owner (yours with no UIC)
/EXCLUDE=(filespec[,...])            files left out by name
/CONFIRM                             ask about each file first
```

- **Times** can be absolute (`1-JAN-2026:12:00`), a combination of an
  absolute time and a delta time (`TODAY-1-`), or one of the keywords
  `TODAY` (the default), `TOMORROW`, `YESTERDAY`, `BOOT`, or `LOGIN`.
  `/MODIFIED`, `/EXPIRED`, and `/BACKUP` require `/SINCE` or `/BEFORE`
  (`%CLI-F-QUALMISS`), and you can specify only one of the four date
  types (`%CLI-F-CONFQUAL`). A file that lacks the date being tested
  (one that was never backed up, or that has no expiration date) is not
  selected by either `/SINCE` or `/BEFORE`. `SET FILE/EXPIRATION_DATE`
  and `BACKUP/RECORD` set those dates.
- **`/EXCLUDE`** accepts wildcards. It can name a directory but not a
  device (`%CLI-F-INVQUAVAL`). A name with no directory excludes
  matching files in every directory that a `[...]` search reaches, and
  `[.SUB]` is relative to the default directory. If you include a
  version number, only that version is excluded. With no version, or
  with a relative version, every version is excluded.
- **No files selected.** When a specification matches files but the
  selection qualifiers reject all of them, most commands display
  nothing. The exceptions are DIRECTORY (`%DIRECT-W-NOFILES`), RENAME
  (`%RENAME-I-NOFILES`), SUBMIT, which creates no job
  (`%SUBMIT-F-CREJOB`, `-LIB-W-FILFAIMAT`), and SEARCH, which displays
  `%SEARCH-E-NOFILE` if no file was searched.
- **PURGE** counts versions as VMS does. The newest version of each
  file always counts toward `/KEEP`. An older version counts only if
  the selection qualifiers select it. A version that is not selected is
  never deleted.

```text
$ DIRECTORY/EXCLUDE=*.LIS

Directory DUA0:[WORK]

NOTES.TXT;1

Total of 1 file.
$ DIRECTORY/MODIFIED
%CLI-F-QUALMISS, qualifier, /BEFORE or /SINCE, missing from command line
```

`/CONFIRM` prompts at the terminal for each file that the other
qualifiers selected, immediately before the command acts on the file.
The prompt appears even in a command procedure:

```text
$ DELETE/CONFIRM/LOG *.*;*/EXPIRED/BEFORE=TODAY
DELETE DUA0:[WORK]OLD.LIS;1 ? [N]: Y
%DELETE-I-FILDEL, DUA0:[WORK]OLD.LIS;1 deleted (0 blocks)
```

The possible responses are:

- YES, TRUE, or 1 to process the file.
- NO, FALSE, 0, or RETURN to skip the file.
- ALL to process this file and all remaining files without further
  prompts.
- QUIT or Ctrl/Z to stop the command.

Any other response displays `%CLI-W-INVALANS` and repeats the prompt.
The wording of the prompt depends on the command (`COPY in to out`,
`Search file`, `Modify directory`, and for SET FILE, `Change protection
of file`). A batch job has no terminal, so `/CONFIRM` in a batch job
selects no files.

#### DIRECTORY

```text
DIRECTORY [file-spec[,...]]   (or file-spec+file-spec)
    /SIZE[=USED|ALLOCATION|ALL]  /DATE[=(keyword[,...])]  /OWNER  /PROTECTION
    /SECURITY  /ACL
    /FILE  /BRIEF  /FULL  /TOTAL  /GRAND_TOTAL  /VERSIONS=n  /[NO]HEADING  /[NO]TRAILING
    /COLUMNS=n  /OUTPUT[=file]
```

Lists the files on a volume in the VMS format. With no file
specification, DIRECTORY lists every version of every file in the
default directory. A name without a version (`X.TXT`) lists every
version, and one with an empty version (`X.TXT;`) only the newest.
The wildcards `*` and `%` work in every field, and
`[...]` searches a directory tree. `/SECURITY` displays the owner,
protection, and access control list of each file, and `/ACL` displays
only the access control list. If you have neither read nor control
access to a file, the listing shows the reason in place of the details.
`SHOW SECURITY file` displays the same security profile in the VMS
report format. (`SHOW ACL file`, the older form, displays only the
access control list.)

DIRECTORY also lists the files on a mounted labeled tape, in the order
of the tape (see [Files on a tape](#files-on-a-tape)).

`/BRIEF`, the default, lists only the names, and `/FULL` lists
everything in each file's header. If you specify both, in either order,
the listing is full, as on VMS. At a terminal, `/FULL`'s "File attributes" line is broken
between its items at the terminal's width, as VMS breaks it; in a file
or a batch job's log it stays on one line. `/COLUMNS=n` lists n files
to a line: the brief listing has four by default, and a listing with
other columns (`/SIZE`, `/DATE`, `/OWNER`, ...) has one, or with
`/COLUMNS` as many as fit in the terminal's width, up to n, a name
longer than its field cut short with a vertical bar (`|`) as its last
character. `/COLUMNS` has no effect with `/ACL`, `/FULL`, or
`/SECURITY`. `/TOTAL` lists only each directory's heading and total, and
`/GRAND_TOTAL` only the grand total of every directory listed, even if
there is only one. With `/SIZE` or `/FULL`, each total includes the
blocks:

```text
$ DIRECTORY/SIZE/GRAND_TOTAL DUA0:[SYSTEM...]

Grand total of 18 directories, 350 files, 14268 blocks.
```

`/OUTPUT=file` writes the listing to a file, with the default
type `.LIS`. A device or directory alone (`/OUTPUT=[KIER]`) writes
`DIRECTORY.LIS` there. `/OUTPUT` with no file writes the listing to
`SYS$OUTPUT`, and `/OUTPUT=` with nothing after it is
`%DCL-W-NULFIL`.

`/DATE` displays the creation date. `/DATE=` selects other dates, each
of which is displayed in a separate column: CREATED, MODIFIED, EXPIRED,
BACKUP, EFFECTIVE, RECORDING, or ALL (all six). The columns always
appear in that order, regardless of the order of the keywords in the
list. A date that was never set is displayed as `<None specified>`, and
a backup date that was never recorded is displayed as `<No backup
recorded>`:

```text
$ DIRECTORY/DATE=(CREATED,EXPIRED) A.TXT

Directory DUA0:[WORK]

A.TXT;1               3-DEC-2026 11:40:54.45   <None specified>

Total of 1 file.
```

When you supply a list of specifications, they are processed in order,
as on VMS. Each specification inherits the device and directory of the
previous one unless it supplies its own (`[]` means the default
directory). Files found in the directory that was just listed appear
under the same heading and are included in the same total:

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
TYPE [/PAGE] [/HOST] [/CONFIRM] [/[NO]OUTPUT[=file]] [selection] file-spec[,...]
```

Displays the contents of files. With a wildcard, each file is displayed
under a heading that gives its name, and so is each file that the
second or a later element of a list names (`TYPE A.TXT,B.TXT` shows
A.TXT without a heading, as VMS does). The file selection
qualifiers (`/SINCE`, `/BEFORE`, `/BY_OWNER`, `/EXCLUDE`, and the date
types) select which files are displayed. Volume files are displayed
record by record, whatever their record format, and host files are
displayed line by line. In a command procedure, `TYPE SYS$INPUT`
displays the lines that follow it, and TYPE of a logical name that
DCL's OPEN defined displays the file from the record that READ has
reached.

TYPE also displays a file on a mounted labeled tape (see [Files on a
tape](#files-on-a-tape)).

A device that holds no files is read as itself: `TYPE NL:` displays
nothing and succeeds, and `TYPE TT:` displays what you type until
Ctrl/Z. A wildcard name on such a device can't be opened (`TYPE
NLA0:*.*` is `%TYPE-W-OPENIN` over `-RMS-F-WLD`), and `DIRECTORY` of
one, like `DIRECTORY NLA0:` or `DIRECTORY` of a mailbox, is refused
with `-SYSTEM-F-NOTFILEDEV, device is not file structured`.

A file name without a file type gets the type `.LIS`, as on VMS:
`TYPE REPORT` displays `REPORT.LIS`. To display a file that has no
type, end its name with a period (`TYPE REPORT.`). When the logical
name `TYPE$DEFAULT_FILESPEC` is defined, its value replaces `.LIS`
(`DEFINE TYPE$DEFAULT_FILESPEC ".TXT"`).

`/PAGE` pauses after each screen with `Press RETURN to continue`.
Press RETURN for the next screen; type anything else, or Ctrl/Z, to
stop the file. The screen's size is the terminal's page length, which
`SET TERMINAL/PAGE` sets and `SHOW TERMINAL` shows, so it can differ
from the height of the host's window. With `/CONFIRM`, `/PAGE` has no
effect, since `/CONFIRM` asks its own questions.

`/OUTPUT=file` writes the text to a file instead of the terminal. The
file's name takes the parts you leave out from `TYPE.LIS`. When the
first file typed is a print file, the output is a print file too, and
each record keeps the carriage control that it had. For any other file,
the output has variable-length records with carriage return carriage
control. `/OUTPUT` with no file displays the text, as no `/OUTPUT`
does, and `/NOOUTPUT` displays nothing. A file that can't be made is
reported before any file is typed:

```text
$ TYPE/OUTPUT=[.NOSUCHDIR] NOTES.TXT
%TYPE-F-OPENOUT, error opening DUA0:[WORK.NOSUCHDIR]TYPE.LIS; as output
-RMS-E-DNF, directory not found
-SYSTEM-W-NOSUCHFILE, no such file
```

TYPE is a program, `SYS$SYSTEM:TYPE.EXE`, written in PL/I. Its sources,
and those of the shareable image `SYS$SHARE:DCLSHR.EXE`, whose routines
read its file list and selection qualifiers, are in
`SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]`, with a procedure that builds
them (see [Changing TYPE](#changing-type)). The program reads a host
file with govax's host file routines (see [The host file
library](#the-host-file-library-hfsrtl)). govax also has a TYPE of its
own built in, which runs instead of the program when
`SYS$SYSTEM:TYPE.EXE` isn't there. The two display files the same way,
except that only the program reads `TYPE$DEFAULT_FILESPEC`.

TYPE handles carriage control as the VMS command does:

- For a file with FORTRAN carriage control (such as the formatted files
  that a FORTRAN program writes), the first byte of each record is
  treated as the carriage control character and is not displayed. If a
  record was written without a leading blank, its first character is
  therefore not shown.
- For a file whose records have no carriage control (record attributes
  of none, as `CREATE/FDL` produces with `CARRIAGE_CONTROL NONE`), the
  records are displayed one after another on the same line, and the
  line is ended after the last record.
- For a print file (records with a two-byte fixed control area and
  print carriage control, such as a batch job's log or the output of a
  PL/I `PUT` to a print file), each record is written with its own two
  control bytes, which say what comes before the record and after it:
  line feeds, a carriage return, a form feed. At a terminal the records
  appear as they would be printed. When the output is a file, as in a
  batch job or a procedure run with `/OUTPUT`, the file holds each
  record with those bytes, so `TYPE` of that file shows the same lines.

#### SEARCH

```text
SEARCH [/EXACT] [/MATCH=op] [/[NO]HEADING] [/NUMBERS] [/WINDOW[=(n1,n2)]]
       [/REMAINING] [/OUTPUT[=file]] [/LOG] [/NOWARNINGS] [/FORMAT=fmt]
       [/CONFIRM] [selection] file-spec[,...] string[,...]
```

Displays the records in the files that contain the specified strings.
The search ignores case unless you specify `/EXACT`. With more than one
string, `/MATCH` specifies how the strings are combined: `OR` (the
default), `AND`, `NOR`, `NAND`, `EQV`, or `XOR`. With a wildcard or a
list, each file that contains a match is displayed under a line of 30
asterisks and the file name. `/WINDOW` displays the records around each
match (`/WINDOW=0` displays only the file names), and `/NUMBERS`
displays the number of each record. If no record matches in any file,
SEARCH displays `%SEARCH-I-NOMATCHES, no strings matched` (`$STATUS` is
`%X08D78053`). If no file was searched, it displays `%SEARCH-E-NOFILE,
no file found`.

```text
$ SEARCH [.SRC]*.MAR "$EXIT_S"
******************************
DUA0:[WORK.SRC]HELLO.MAR;1
        $EXIT_S
```

#### EDIT

```text
EDIT/EDT [/[NO]COMMAND[=file-spec]] [/[NO]CREATE] [/[NO]JOURNAL[=file-spec]]
         [/[NO]OUTPUT[=file-spec]] [/READ_ONLY] [/RECOVER] [file-spec]
EDIT/HOST [/READ_ONLY] file-spec
EDIT [qualifiers] file-spec
SET EDITOR [/DEFAULT=EDT|HOST] [/COMMAND="host command"] [/SCRATCH="host directory"]
SHOW EDITOR
```

Edits a file. `EDIT/EDT` runs EDT, the VMS editor, which [chapter
13](#13-the-edt-editor) describes. It needs no access to the host, so
it runs at any terminal and in a command procedure, where it reads its
commands from the procedure's lines. `EDIT/HOST` edits the file with an
editor on the host, as described below. `EDIT` without `/EDT` or
`/HOST` runs the editor that `SET EDITOR/DEFAULT` chose (the
configuration key `vax.editor.default`), by default EDT, as on VMS when
`EDIT` is defined as `EDIT/EDT`. When the host editor is the default, a
bare `EDIT` accepts `/READ_ONLY` alone of EDT's qualifiers, and
displays `%DCL-W-IVQUAL` for the others. [EDT and the host
editor](#edt-and-the-host-editor) compares the two. `/READONLY`, the old
name of `/READ_ONLY`, is still accepted.

##### EDIT/HOST

`EDIT/HOST` copies the file to a scratch directory as lines of text,
runs the host editor on the copy, and stores the result as the next
version of the file, with the same record format, record attributes,
protection, and owner. If you name a file that doesn't exist, without a
version number, `EDIT` creates a new text file if the editor writes
one. The file is found as other commands find one: a name that
resolves to a host file (a host path in quotes, such as
`"./notes.txt"`) is a host file, which is replaced under the same
rules. With the host's clock (`vax.hardware.clock`, the default at a
terminal), the other processes go on running while the editor runs;
with the instruction-count clock, all processes wait. When
`vax.sysprv.host` is true, `EDIT` requires the `SYSPRV` privilege, as
`SPAWN/HOST` does (see [Who may use host files](#who-may-use-host-files)).
In a multiuser system, `EDIT` is available at the console and to a user
logged in with an SSH client that gave the session a terminal (see
[Host programs and the host's gate](#host-programs-and-the-hosts-gate)).

```text
$ SET EDITOR/COMMAND="vim -n %file"
$ EDIT/HOST HELLO.FOR
%EDIT-S-CREATED, DUA1:[WORK]HELLO.FOR;2 created, 12 lines
```

The file is left unchanged in two cases: when the editor doesn't write
its copy (`:q!` in vi), which `EDIT` reports with `%EDIT-I-NOCHANGE`,
and when the editor exits with a failure status (`:cq` in vi, or an
editor that can't be run). Writing the file without making changes
(`:wq` in vi) still creates a new version, as the VMS editors do.

The way a line of text becomes a record depends on the record format of
the file:

| Record format | How a line is stored |
| --- | --- |
| Fixed | As a record padded with blanks. The editor is given each record without its trailing blanks, so that a `FORTRAN` source file doesn't show 80 columns of them. |
| Variable, stream | As the record, unchanged. |
| VFC | As the record, preceded by the control bytes. If all of the original records had the same control bytes, those are used. If they differed, the usual control bytes for the file are used, and `EDIT` displays `%EDIT-W-VFCCONTROL`. |

If a line is longer than a fixed-length record, or longer than the
file's maximum record size, `EDIT` removes trailing blanks from the
line if that is enough to make it fit. Otherwise, no new version is
created. So that your edits aren't lost, the scratch copy is kept, and
the message gives its location:

```text
%EDIT-E-TOOLONG, line 2 is 83 characters long, too long for DUA1:[WORK]DATA.FIX;1, whose records hold 80 - the file is unchanged
-EDIT-I-KEPT, the edited text is in /tmp/govax-edit-1838201843/data.fix
```

The same thing happens if the editor writes its copy and then reports a
failure. When a copy is kept in this way, delete it yourself when you
have finished with it.

`EDIT` rejects a file that doesn't consist of lines of text before it
starts the editor, with `%EDIT-E-NOTTEXT`. This applies to a directory,
a relative or indexed file, a file with undefined records, and a file
whose records contain a null byte or a line feed, as the records of an
image or an object module do. `EDIT` also rejects a file on a volume
that is mounted read-only, with `%EDIT-E-READONLY`.

`SET EDITOR` changes the configuration keys `vax.editor.default`,
`vax.editor.command`, and `vax.editor.scratch`. govax saves the keys
when it exits, so the settings apply to later sessions. `SHOW EDITOR`
displays them. The command and the scratch directory describe the host,
so `SHOW EDITOR` displays those two lines only to a user who may read
the configuration with `F$CONFIG`. In a multiuser system that is a user
with `SYSPRV`, unless `vax.sysprv.fconfig` is false. Every user sees the
default editor.

The value of `/COMMAND` is divided into words at spaces, except that
quotation marks keep spaces within a word. The command is run directly,
not through a shell. `%file` in the command stands for the file name;
if `%file` is absent, the file name is appended. Quote the value,
because DCL converts unquoted text to uppercase. An empty value (`""`)
restores the default. The editor is given a file in a private directory
under the `/SCRATCH` directory. The file name is in lowercase
(`hello.for`) so that the editor can recognize the file type.

#### COPY

```text
COPY source[,...] destination      (or source+source)
    [/HOST after either]  /BINARY  /LOG  /QUIET  /VERBOSE  /TEST  /[NO]CONCATENATE
    (to a volume only) /PROTECTION=(...)
    (volume to volume only) /[NO]CONTIGUOUS
    (to the host only) /CRLF  /LF  /TIME  /STREAM  /DIRS  /IGNORE
    (from the host only) /RECORD_FORMAT=format  /RECORD_SIZE=n
                         /CARRIAGE_CONTROL=kind  /CONTROL_FIELD_SIZE=n
```

Copies files between the host and a volume, or between volume locations
(see [Moving files](#moving-files-between-the-host-and-a-volume)).

COPY also copies files to and from a mounted labeled tape (see [Files
on a tape](#files-on-a-tape)).

**Destination names.** If the destination is only a directory, or if
its name is `*`, each output file takes the name of its source file. If
the destination type is `*` or is omitted, the output file takes the
type of the source. A type that is specified as empty (`NOTYPE.`,
`.;1`) is the null type. A source specification with wildcards copies
every matching file.

**Versions.** COPY never replaces an existing version. An attempt to do
so produces `%COPY-E-OPENOUT`, `-RMS-E-FEX`, and `%COPY-W-NOTCOPIED`,
and COPY continues with the next file. When the destination doesn't
specify a version, a copy between volume files assigns the version as
VMS COPY does:

- If the source specification included a version (`V.TXT;3`,
  `V.TXT;*`), the output file has the same version as the source. If a
  higher version already exists, COPY displays `%COPY-W-HIGHVER`.
- Otherwise, the output file has the same version as the source, or
  the next higher version if one at least that high already exists.

**Concatenation.** When several source files (a list, `A+B`, or a
wildcard) are copied to a destination that names a single file, they
are concatenated: the first file is copied, and the records of the
others are appended (`%COPY-S-APPENDED`). The list may include host
files in quotation marks, such as `COPY "./a.txt",B.TXT ALL.TXT`. With
`/NOCONCATENATE`, each source file is instead copied to the destination
name as a separate version.

**Contiguity.** A copy between volume locations preserves the
contiguity of the source. `/CONTIGUOUS` writes the output file as a
single run of blocks and marks it contiguous. If no run of free blocks
is long enough, the copy fails when the output file is opened, as it
does on a full volume.

**Allocation.** A copy between volume locations allocates the output
file the blocks of the source. `/ALLOCATION=n` allocates n blocks
instead when the source has fewer, which leaves room for the file to
grow in place.

**The null device.** `NL:` can be the source or the destination. `COPY
NL: file` creates an empty file of variable-length records with
carriage-return carriage control, as VMS users do to create an empty
file. `COPY file NL:` reads the source and discards it, so it fails only
if the source can't be found or read.

**SYS$INPUT.** The source can be `SYS$INPUT`. In a command procedure,
`COPY SYS$INPUT file` creates the file from the data lines that follow
the command, as `CREATE` does. At the terminal, it creates the file
from the lines that you type, up to Ctrl/Z. `APPEND SYS$INPUT file`
appends the lines to an existing file. `COPY TT: file` also creates the
file from the lines that you type, and `/LOG` then names the terminal
(`_GOVAX$OPA0:`) as the input.

```text
$ COPY SYS$INPUT NAMES.DAT
Smith
Jones
$ APPEND SYS$INPUT NAMES.DAT
Brown
```

**Other behavior.** An indexed file whose prolog RMS can't read is not
copied (`%COPY-E-OPENIN`, followed by the RMS status). As with VMS
COPY, nothing is displayed for a copied file unless you specify `/LOG`.
`/VERBOSE` also displays each file, and `/QUIET` displays none.

When COPY creates a volume file, it allocates all of the blocks of the
input file at once, as VMS COPY does. On a volume without enough free
space, the copy therefore fails immediately and leaves nothing behind:

```text
%COPY-E-OPENOUT, error opening DUA3:[000000]FILL6.DAT; as output
-RMS-F-FUL, device full (insufficient space for allocation)
%COPY-W-NOTCOPIED, DUA1:[ERR113]BIG.DAT;1 not copied
```

If a volume fills while some other kind of output is being written,
COPY displays `%COPY-E-WRITEERR` with the name of the output file,
followed by `-RMS-F-FUL`. The data written up to that point remains. A
successful copy sets `$STATUS` to `%X00000001`, as on VMS.

**Record formats for host files.** `/RECORD_FORMAT` and the three
qualifiers that accompany it are unique to govax. They have the same
names as the attributes in the RECORD section of an FDL file. The
header of a Files-11 file describes how the bytes of the file form
records. A host file carries no such description, so these qualifiers
let you specify the kind of file to create when you copy from the
host. Without `/BINARY`, the host file is read as lines, and each line
becomes a record. With `/BINARY`, the host file is read as bytes.

| `/RECORD_FORMAT=` | Lines of text | With `/BINARY` |
| --- | --- | --- |
| `FIXED` | Each line is padded with blanks to `/RECORD_SIZE`, which is required. A longer line is an error. | The bytes are divided into records of `/RECORD_SIZE` bytes, which is required. The file must contain a whole number of records. |
| `VARIABLE` | Each line is a record. | The bytes are divided into records of `/RECORD_SIZE` bytes, which is required. |
| `VFC` | Each line is a record, preceded by `/CONTROL_FIELD_SIZE` control bytes (2 by default). | Not allowed. |
| `STREAM`, `STREAM_LF`, `STREAM_CR` | Each line is terminated with CR LF, LF, or CR. | The bytes are copied unchanged. |
| `UNDEFINED` | Not allowed. | The bytes are copied unchanged. |

In the other cases, `/RECORD_SIZE` sets the maximum record length.
`/CARRIAGE_CONTROL` is `CARRIAGE_RETURN`, `FORTRAN`, `NONE`, or, for
`VFC` files, `PRINT`. The default is `CARRIAGE_RETURN` for lines of
text and `NONE` with `/BINARY`. For `VFC` the default is `PRINT`, and
the two control bytes then specify a line feed before the line and a
carriage return after it.

RMS reads a stream file whose header specifies no carriage control as
one with carriage return carriage control, as VMS does. For such a
file, `F$FILE_ATTRIBUTES(file,"RAT")` returns `CR` and `TYPE` displays
each record on a line of its own, while `DIRECTORY/FULL`, which
displays the header, shows `None`. Once a program or command has opened
the file for writing, its header specifies carriage return too. A copy
of the file made with COPY has carriage return carriage control.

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

`CREATE` creates a text file from the input that follows it. At the
terminal, the input is the lines you type, up to Ctrl/Z. In a command
procedure, the input is the data lines that follow the command.

On a mounted labeled tape, CREATE writes the new file after the last
file on the tape (see [Files on a tape](#files-on-a-tape)).

```text
$ CREATE SETUP.DAT
ITEM ONE
ITEM TWO
$ TYPE SETUP.DAT
```

The protection of a new file comes from its previous version, if there
is one; otherwise from the default protection ACE of its directory;
otherwise from your default protection (`SHOW PROTECTION`).
`/PROTECTION` changes only the categories that it names. This applies
both to `CREATE` and to the output of `COPY`. `/OWNER_UIC` specifies
the owner. Only a privileged process can specify a UIC other than its
own.

`CREATE/DIRECTORY` creates a directory, along with any missing parent
directories. `CREATE/NAME_TABLE` creates a logical name table. For a
shareable table, `/PROTECTION` grants each category read (R), write
(W), create (C), and delete (D) access. The name of a shareable table
is entered in `LNM$SYSTEM_DIRECTORY`, so creating one requires
membership in the SYSTEM category or the `SYSPRV` privilege.

`CREATE/FDL` creates an empty file from a description written in the
File Definition Language (FDL). The file can be sequential, relative,
or indexed, and the description specifies its record format,
allocation, protection, dates, and, for an indexed file, its keys and
areas. The default file type for the FDL file is `.FDL`. If you don't
name an output file, the `FILE NAME` attribute names it, and `FILE
DEFAULT_NAME` supplies any parts of the name that are missing.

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

Section and attribute names can be abbreviated and can be in uppercase
or lowercase. Any section can be omitted. A statement is a line or the
part of a line between semicolons, and `!` begins a comment. Errors are
handled as follows:

- An invalid value (such as an unknown keyword, a missing value, or an
  invalid date) produces a warning. The attribute keeps its default
  value, and the file is still created.
- An unknown section or attribute, keys or areas that are out of
  order, or an invalid protection produces an error, and no file is
  created.

Every message identifies the statement in error. When RMS rejects the
file, the RMS message is displayed:

```text
$ CREATE/FDL=NOKEYS X.IDX
%FDL-F-CREATE, error creating DUA1:[000000]X.IDX;
-RMS-F-NPK, no primary key defined for indexed file
```

govax creates only Prolog 3 indexed files. A request for `PROLOG 1` or
`2`, or a primary key whose segments overlap, returns `RMS$_PLV`. (VMS
creates a Prolog 1 file in those cases.)

#### APPEND

```text
APPEND [/NEW_VERSION] [/LOG] [/CONFIRM] [selection] input[,...] output
```

Appends the records of the input files to the end of the output file.
The output file must exist, unless you specify `/NEW_VERSION`, which
creates it when a file is appended. The file selection qualifiers
select which input files are appended. An input or the output may be a
host file, named in quotation marks, whose lines are its records; a host
file has the Stream_LF record format a copy of it would have, so APPEND
of one to a variable-length file such as a procedure made with EDIT
warns `%APPEND-W-INCOMPAT` and appends it.

An input or the output can also be a file on a mounted labeled tape.
Appending to a file on a tape removes any files after it on the tape
(see [Files on a tape](#files-on-a-tape)).

```text
$ APPEND/LOG A.TXT,B.TXT ALL.TXT
%APPEND-S-APPENDED, DUA0:[WORK]A.TXT;1 appended to DUA0:[WORK]ALL.TXT;1 (1 record)
%APPEND-S-APPENDED, DUA0:[WORK]B.TXT;1 appended to DUA0:[WORK]ALL.TXT;1 (2 records)
```

#### DELETE

```text
DELETE [/LOG] [/ERASE] file-spec;version[,...]
```

Deletes volume files. As on VMS, a version is required (`;3`, `;*`, or
`;` for the newest version). Without one, DELETE displays
`%DELETE-E-DELVER, explicit version number or wild card required`. When
you list several specifications separated by commas, each takes its
missing fields from the previous one: `DELETE A.TXT;1,;2,B;1`.
`/ERASE` writes zeros over the file's blocks as they are freed, so no
later file can read the data, as the volume's `/ERASE_ON_DELETE` ([SET
VOLUME](#set-volume)) and the file's own `SET FILE/ERASE_ON_DELETE` do
at every delete. A file that someone still has open keeps its blocks,
and they are erased at its last close.

#### PURGE

```text
PURGE [/KEEP=n] [/LOG] [/ERASE] [file-spec]
```

Deletes all versions of each file except the newest `n` (the default is
1). `/ERASE` erases each deleted version's blocks, as DELETE/ERASE
does. PURGE normally displays nothing. With `/LOG`, it displays the full
name and size of each file it deletes, or `%PURGE-I-NOFILPURG, no files
purged` when there was nothing to delete. `/KEEP=0` produces
`%PURGE-F-BADVALUE, '0' is an invalid keyword value`. As on VMS, DCL
checks the directory brackets in a file specification before PURGE or
COPY runs, so `PURGE DCL[X.TXT` produces `%DCL-W-DIRECT, invalid
directory syntax`.

#### RENAME

```text
RENAME [/LOG] [/[NO]NEW_VERSION] input[,...] output
```

Renames files or moves them within a volume. A `*` in the output
specification keeps the corresponding field of each input name:
`RENAME *.TXT *.OLD`. You can also move a directory, together with
everything in it.

#### DUMP

```text
DUMP [/BLOCKS[=(START:n,END:n,COUNT:n)] | /RECORDS[=(...)]] [/HEADER] [/[NO]FORMATTED] [/FILE_HEADER]
     [/[NO]OUTPUT[=file]] [/WIDTH=n] file-spec[,...]
```

Displays a volume file in hexadecimal and ASCII, one block or one
record at a time, in the same format as VMS DUMP, in pages of 60 lines.
Each block starts a page of its own, under the file's heading.
A file specification can contain wildcards, and you can give a list of
them: DUMP displays each file in turn, each starting a new page under
its own heading. In a list, a specification takes the device,
directory, name, and type that it omits from the one before it.
`/WIDTH=80` shows 16 bytes a line, `/WIDTH=132` 32; by default the form
fits SYS$OUTPUT: 80 columns at a terminal narrower than 132, 132
otherwise.

`/HEADER` shows the file's header first, field by field, as VMS's DUMP
lays it out: the header area with the record attributes, the
identification area with the name and dates, the retrieval pointers,
and the checksum (`/NOFORMATTED` shows its 512 bytes in hexadecimal
instead). `/BLOCKS=COUNT:0` leaves out the blocks, for the header
alone. `/FILE_HEADER` shows each block that is a valid file header in
the same form, as in a dump of `INDEXF.SYS`:

```text
$ DUMP/HEADER/BLOCKS=COUNT:0 [A]BIG.DAT
...
Header area
    Identification area offset:           40
    Map area offset:                      100
...
Map area
    Retrieval pointers
        Count:         60        LBN:         98

Checksum:                                 557
```

`/OUTPUT` writes the dump to a file instead. The file's name takes the
parts you leave out from the dumped file's name and the type `.DMP`, in
the default directory: `DUMP/OUTPUT PROG.EXE` writes `PROG.DMP`. When
DUMP displays several files, the one output file holds every dump, and
its name comes from the first file dumped. A file that can't be made is
reported as VMS reports it:

```text
$ DUMP/OUTPUT=[.NOSUCHDIR] PROG.EXE
%DUMP-E-OPENOUT, error opening DUA1:[WORK.NOSUCHDIR]PROG.DMP; as output
-RMS-E-DNF, directory not found
-SYSTEM-W-NOSUCHFILE, no such file
```

DUMP shows volume files only. A host file is reported as one that
isn't there (`-RMS-E-FNF`), or, when it is there, with
`-SYSTEM-E-UNSUPPORTED`.

#### DIFFERENCES

```text
DIFFERENCES [qualifiers] input1-filespec [input2-filespec[/CHANGE_BAR[=(c,[NO]NUMBER)]]]
```

Compares two files record by record and lists the records that differ.
The command behaves as DIFFERENCES does on VMS 7.1: it produces the
same sections, listings, counts, messages, and statuses. This behavior
was verified against a probe of 859 cases run on VMS
(`testdata/dif116`).

Any part of the second file specification that you omit is taken from
the first, except for the version. With no second file, the first file
is compared with its next lower version (`%DIF-F-NOLOWVER` if there is
none). Neither specification can contain wildcards. Either file can be
a host file or a volume file, with any record format. DIFFERENCES
compares records, not formats.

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

A difference section ends at the point where the files agree again for
`/MATCH=n` consecutive records (3 by default). `/WINDOW=n` limits how
far DIFFERENCES searches for that point, and `/MAXIMUM_DIFFERENCES=n`
stops the comparison after n difference records.

The following listing formats are available and can be combined:

- `/MERGED[=n]` (the default) lists the records of each section,
  followed by n matching records.
- `/SEPARATED[=(MASTER,REVISION)]` lists the differences from each file
  separately.
- `/PARALLEL[=n]` lists the files side by side.
- `/CHANGE_BAR`, placed after a file specification, lists the whole
  file with the changed records marked.
- `/MODE=(ASCII,HEXADECIMAL,OCTAL)` adds hexadecimal and octal dumps of
  the records.

Alternatively, `/SLP` writes an edit script for the VMS SLP editor that
converts the first file into the second:

```text
$ DIFFERENCES/SLP/OUTPUT=SYS$OUTPUT "foo.txt" "foo.tst"
-    2
extra cat
extra dog
/
```

`/IGNORE=(BLANK_LINES, CASE, COMMENTS, FORM_FEEDS, HEADER[=n], SPACING,
TRAILING_SPACES)` excludes the named items from the comparison. The
keywords `EDITED`, `EXACT`, and `PRETTY` control how records are shown
in the listing. `/COMMENT_DELIMITER` specifies the comment characters.
By default, the comment characters depend on the file type (`!` for
`.COM`, `;` for `.MAR`, C and D in column 1 for `.FOR`, and so on). The
use of `!` for `.F90` files is unique to govax.

The listing is written to SYS$OUTPUT or, with `/OUTPUT[=file]`, to a
file (`name.DIF` by default). At a terminal, the listing uses the
terminal's width regardless of `/WIDTH`. Elsewhere, it uses `/WIDTH`,
or 132 columns. `$STATUS` is set as follows:

| `$STATUS` | Meaning |
| --- | --- |
| `%X006C8009` | The files are the same. |
| `%X006C8013` | The files differ. |
| `%X006C8018` (`%DIF-W-MAXDIF`) | `/MAXIMUM_DIFFERENCES` stopped the comparison. |

The VMS paging qualifiers (`/PAGE` and the qualifiers related to it)
are not supported. HELP DIFFERENCES lists every qualifier.

#### EDIT/SUM

```text
EDIT/SUM [/OUTPUT[=file] | /NOOUTPUT] [/LISTING[=file]] [/[NO]HEADER]
         input-file/UPDATE[=(update-file[,...])]
```

Runs SUMSLP, the VMS batch editor. SUMSLP applies the edit commands in
one or more update files to the input file and writes the result as a
new file. The input file and the update files are not changed. The
command behaves as SUMSLP does on VMS 7.1, with the same output,
listing, messages, and statuses. This behavior was verified against a
probe of 422 cases run on VMS in two rounds (`testdata/sum117`).
`EDIT/SLP` is the same command under the name used by older versions
of VMS. (On VMS 7.1, EDIT/SLP runs a different utility.)

An update file is either the script that `DIFFERENCES/SLP` writes or
one that you write by hand. It contains the following kinds of lines:

- A line that begins with `-` is an edit command. `-m,n` replaces input
  lines m through n with the records that follow the command, or
  deletes them if no records follow. `-m` inserts the records that
  follow after line m (`-0` inserts before line 1).
- `/` ends the file.
- Any other line is a record to insert. A `<` before the first
  character of a line marks the line as an ordinary record, so `</` is
  a record that begins with a slash.

An edit command can end with `,/text/`, an audit trail that marks the
inserted lines in the listing, and with `;comment`.

Line numbers always refer to the input file. Several update files that
were each written against the same input can therefore be merged into
one list and applied in a single pass. Where their edits overlap, the
file listed last takes precedence, and SUMSLP displays `%SUM-W-`
warnings for edits that conflict or are out of order.

Together, `DIFFERENCES/SLP` and `EDIT/SUM` convert one file into
another. The following example creates the script, applies it to the
input, and then compares the result with the revision:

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

The listing shows each line of the result with its line number in the
input file. Inserted lines are numbered `.1`, `.2`, and so on, with
their audit trail in the first 16 columns. The first line after n
deleted lines is marked `-n`. Each page of the listing holds 57 lines
under two heading lines and a blank line, as in SUMSLP listings.

The qualifiers work as follows:

- `/UPDATE` follows the input file. With no value, the update file has
  the same name as the input file, with the type `.UPD`. Each later
  file in the list takes its device and directory from the previous
  one. If an update file can't be opened, SUMSLP reports it
  (`%SUM-I-OPENIN`) and applies the others. `/UPDATE=SYS$INPUT` reads
  the update from the lines that follow the command in a procedure.
  Without `/UPDATE`, the input file is copied and listed unchanged.
- `/OUTPUT` names the result. The default is a new version of the
  input file. `/NOOUTPUT` writes no result.
- `/LISTING` names the listing. The default is the name of the input
  file with the type `.LIS`, in the default directory.
- Either `/OUTPUT` or `/LISTING` can name `TT:` or `SYS$OUTPUT` to
  display the file at the terminal.
- `/HEADER` writes the result as VFC records, each with the 12-byte
  SUMSLP header: the number of the input line, the deletion count or
  the position of an inserted line in its run, and the first 8
  characters of the audit trail.

The result always consists of variable-length records with carriage
return carriage control, regardless of the record format of the input.
An input record longer than 255 bytes stops the pass at that record
(`%SUM-E-READERR`, with the RMS status RTB), and the output and listing
contain everything before it. After a run that finishes, with or
without warnings, `$STATUS` is `%X10010001`, which is the RMS success
status with its message inhibited. Otherwise `$STATUS` is the RMS
status of the file that stopped the run. HELP EDIT /SUM lists every
qualifier and the edit commands. The `/UPDATE` qualifier of MACRO runs
the same editor on a source file before assembling it ([Updating a
source with /UPDATE](MACRO32-MANUAL.md#updating-a-source-with-update)
in the MACRO-32 manual).

#### CONVERT

```text
CONVERT [qualifiers] input[,...] output
```

Copies the records of up to 10 input files, in order, to one output
file, converting their organization and format to those of the output
file.

- `/FDL=file` creates the output file from an FDL file (see CREATE).
  Without `/FDL`, the output file has the attributes of the first input
  file, including its areas and keys.
- An output specification with no type takes the type of the first
  input file.
- `/NOCREATE` uses an existing output file. `/APPEND` adds records to
  the end of a sequential file, and `/MERGE` inserts records into an
  indexed file by key.

The output is always a volume file. An input file can be a host file,
in which case each line is a record. This is the way to load an indexed
file with its initial records from outside govax.

For an indexed output file, CONVERT sorts the records by primary key
(specify `/NOSORT` if the input is already in order) and uses a fast
load, which builds the indexes directly and fills each bucket to the
fill size of its key (`/FILL_BUCKETS` fills buckets completely).
`/NOFAST_LOAD` loads the file with the RMS `$PUT` service instead.
`/KEY=n` reads an indexed input file in the order of key n.

A record that can't be written to the output file is an *exception*.
CONVERT displays a message and continues, and its final status is still
success. `/EXCEPTIONS_FILE[=file]` copies exception records to a file
(with the default type `.EXC`) or, with no file name, displays them.
`/EXIT` ends the conversion at the first exception.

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

The exceptions are:

| Exception | Meaning |
| --- | --- |
| `DUP` | The record has a duplicate key. |
| `RSK` | The record is shorter than the primary key. |
| `RTL` | The record is too long. |
| `RTS` | The record is too short for a fixed-length record. |
| `SEQ` | The record is out of order (with `/NOSORT`). |
| `VFC` | The record is too short to fill the fixed control area. |

`/TRUNCATE` truncates long records. `/PAD[=c]` pads short fixed-length
records, where `c` is a character or a value in the form `%Dn`, `%On`,
or `%Xn`. `/FIXED_CONTROL` moves the fixed control area of a VFC record
to or from the data instead of discarding it. `/READ_CHECK`,
`/WRITE_CHECK`, and `/WORK_FILES` are accepted but have no effect. The
I/O counts and page faults that `/STATISTICS` displays are 0, because
govax doesn't count them for a utility. `/PROLOG=1` or `2` returns
`RMS$_PLV`, because govax supports only Prolog 3 indexed files.

#### ANALYZE/DISK_STRUCTURE

```text
ANALYZE/DISK_STRUCTURE [/REPAIR [/CONFIRM]] [/LIST[=file]] [/[NO]OUTPUT[=file]]
                       [/USAGE[=file]] [/HOMEBLOCKS] [/READ_CHECK]
                       [/RECORD_ATTRIBUTES] device
```

Checks the ODS-2 structure of the volume that is mounted on a device,
and with `/REPAIR` repairs it, as the VMS utility does. The command
reads the volume's blocks directly, in the utility's order: the home
blocks, the index file and its two headers, and the storage control
block; every file header in the index file (its checksum, map, dates,
end of file, and extension headers); the storage bitmap, against the
blocks that the headers map; and every directory from the master file
directory down (each entry's file identification, each file's back
link). Last, it reports the files that no directory names. Each problem
is reported with the VMS utility's `%ANALDISK` message, in the same
words and order. Here, a directory entry for SMALL.TXT;1 has been
removed:

```text
$ ANALYZE/DISK_STRUCTURE DUA1:
Analyze/Disk_Structure for _GOVAX$DUA1: started on 10-DEC-2026 14:07:24.81

%ANALDISK-I-OPENQUOTA, error opening QUOTA.SYS
-SYSTEM-W-NOSUCHFILE, no such file
%ANALDISK-W-LOSTHEADER, file (15,1,1) SMALL.TXT;1
	not found in a directory
```

A volume that has no disk quota file reports `OPENQUOTA`, as it does on
VMS, and if nothing else is wrong it reports nothing else. On a volume
that has one, each owner's usage in the quota file is checked against
what its files take (`INCQUOTA`; see [Disk quotas](#disk-quotas)), and a
volume with nothing wrong writes nothing at all, not even the first
line.
`$STATUS` is `%X00000001` whatever the command finds. To run the
command, you need read and write access to INDEXF.SYS and BITMAP.SYS. A
directory that you can't read is skipped, and `NOPRIVDIRSUM` reports
that some lost files might not be found.

With `/REPAIR`, each problem is repaired as it is reported: the bitmap
is corrected, a bad home block, index file header, or storage control
block is rewritten from its good copy, an invalid file header is
deleted, a bad directory record (with the rest of its block) or an
entry for a missing file is removed, an end of file is moved back
within the file's blocks, and a file that no directory names is entered
in `[SYSLOST]`, which the command creates in the master file directory
when it first needs it. Some problems, such as a block that two files
share, are reported but not repaired. You must be the volume's owner,
be in the system group, or hold SYSPRV (otherwise
`%ANALDISK-E-LOCKVOL`), and the volume must be mounted for writing
(otherwise `%ANALDISK-E-NOREPAIR`); the command then checks the volume
without changing it.

```text
$ ANALYZE/DISK_STRUCTURE/REPAIR DUA1:
Analyze/Disk_Structure/Repair for _GOVAX$DUA1: started on 10-DEC-2026 14:08:02.17

%ANALDISK-I-OPENQUOTA, error opening QUOTA.SYS
-SYSTEM-W-NOSUCHFILE, no such file
%ANALDISK-W-LOSTHEADER, file (15,1,1) SMALL.TXT;1
	not found in a directory
$ DIRECTORY/NOHEAD/NOTRAIL DUA1:[SYSLOST]
DUA1:[SYSLOST]SMALL.TXT;1
```

With `/CONFIRM`, the command asks `Repair this error? (Y or N):` before
each repair. For a lost file other than a directory it asks `Repair
this error (D to delete)? (D, Y or N):`, and `D` deletes the file
instead of entering it in `[SYSLOST]`. The bitmap's corrections are
made without asking. With `/CONFIRM`, every message is displayed at the
terminal as it is found.

The other qualifiers are:

- `/LIST[=file]` lists every header in the index file: its file
  identification, name, and owner. The listing goes to the terminal
  after the messages, or to the file (default type `.LIS`).
- `/OUTPUT=file` writes the messages to a file (default type `.LIS`).
  `/NOOUTPUT` omits only the line that says when the run started.
- `/USAGE[=file]` writes a disk usage accounting file (`USAGE.DAT` in
  the default directory by default), as VMS does: an identification
  record for the volume, then a binary record for each file, with its
  owner, the blocks allocated to it, the blocks it uses, and its
  specification.
- `/HOMEBLOCKS` looks for old home blocks that an earlier
  initialization left in blocks that no file uses, and with `/REPAIR`
  erases them. The search ends the report, between `STARTHMSCAN` and
  `ENDHMSCAN`.
- `/READ_CHECK` reads every file's blocks twice. A block that can't be
  read, or that reads differently, is `READCHECK`.
- `/RECORD_ATTRIBUTES` lets `/REPAIR` clear inconsistent record
  attribute bits, which `BAD_RECATTR` reports on every run. As the VMS
  manual advises, it's better to have the file's owner set the right
  attributes.

VMS 7.1 on a VAX has no `/STATISTICS`, `/LOCK_VOLUME`, or `/SHADOW`
qualifier, and neither does govax.

To check a container file that no govax has mounted (the system
volume's, after a crash, for example), use the host command, which
needs no running govax:

```text
$ govax analyze --disk-structure ./work.dsk
%ANALDISK-I-OPENQUOTA, error opening QUOTA.SYS
-SYSTEM-W-NOSUCHFILE, no such file
$ govax analyze --disk-structure --repair ./work.dsk
```

Its `--list`, `--repair`, `--usage FILE`, `--homeblocks`,
`--read-check`, and `--record-attributes` options are the qualifiers
of the same names. Don't run it on a container that a running govax
has mounted.

#### ANALYZE/RMS_FILE

```text
ANALYZE/RMS_FILE [/CHECK | /STATISTICS | /SUMMARY | /FDL] [/[NO]OUTPUT[=file]] file[,...]
```

Describes files of any organization, using the wording and page layout
of the VMS utility. The command reads the blocks of the file directly,
so it can describe a damaged file. With a wildcard or a list, each file
has a separate report.

- `/CHECK` (the default) examines every key of an indexed file: first
  the index levels from the root down, and then the chain of data
  buckets. Each error is reported in a line that begins with `***` at
  the place where it was found. If an error prevents the analysis from
  continuing, the report says `Unrecoverable error encountered in
  structure of file.` and omits the keys that were not reached.
- `/STATISTICS` performs the same check and adds statistics for each
  key: index levels, bucket fill, compression, record counts, and the
  overall space efficiency of the file.
- `/SUMMARY` describes the file without examining its structure, so it
  doesn't detect damage.
- `/FDL` writes an FDL file (`name.FDL` by default) that `CREATE/FDL`
  and `CONVERT/FDL` can use. Its `ANALYSIS_OF_KEY` sections contain the
  `/STATISTICS` figures.

Without `/OUTPUT`, the report is written to SYS$OUTPUT, or, with
`/FDL`, to the FDL file. The default name for `/OUTPUT=file` is
`ANALYZE.ANL`. `/NOOUTPUT` writes no report. With `/OUTPUT` or
`/NOOUTPUT`, the command also displays a message that gives the number
of errors, except with `/SUMMARY` and `/FDL`. `$STATUS` is the status
of the first error, if there is one.

govax reads only Prolog 3 files, so the report for a Prolog 1 or Prolog
2 file stops after the fixed prolog. `/INTERACTIVE` and `/RU_JOURNAL`
are not supported. To analyze a host file, specify `/HOST`; the file is
described as a sequential file.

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

The negative compression figures in this example are correct. With only
three short records, the overhead of compression is greater than the
space it saves.

#### BACKUP

```text
BACKUP/LIST[=file] [/FULL] save-set/SAVE_SET          list a save set
BACKUP [/LOG] save-set/SAVE_SET output-spec           restore files
BACKUP/COMPARE [/LOG] save-set/SAVE_SET file-spec     compare
BACKUP [/LOG] file-spec[,...] save-set/SAVE_SET       save files
BACKUP [/LOG] file-spec[,...] MUAn:name[/REWIND]      save files to a tape
BACKUP/IMAGE [/LOG] device: save-set/SAVE_SET         save a whole volume
```

Works with VMS BACKUP save sets in the same way as BACKUP on VMS V7.1.
The save sets that govax writes have the VMS layout, and VMS can read
them. A save set can be a file on a mounted volume (VMS stores a save
set as fixed-length records the size of its block), a file on a tape in
one of the drives `MUA0:` to `MUA3:` (see **Tapes** below), or a host
file that contains the same bytes, such as a save set transferred from
a VAX by binary FTP. An image save (`/IMAGE`) saves a whole volume, and
an image restore puts it back (see **Image saves** and **Image
restores** below). An incremental restore brings that volume up to date
from later incremental saves (see **Incremental restores** below).
BACKUP also copies files, and volumes, without a save set (see
**Copies** below), and saves, restores, copies, and compares whole
disks block by block (see **Physical operations** below).

The position of the `/SAVE_SET` qualifier determines the operation.
When the input specifier is a save set, BACKUP restores files (or, with
`/COMPARE`, compares them). When the output specifier is a save set,
BACKUP saves files. When neither is, BACKUP copies the files to the
output (or, with `/COMPARE`, compares them with the output's).

As on VMS, the *position* of every qualifier is significant:

- After `BACKUP`, a qualifier is a command qualifier: `/LIST`, `/FULL`,
  `/LOG`, `/COMPARE`, `/VERIFY`, `/INTERCHANGE`, `/RECORD`, `/CONFIRM`,
  `/DELETE`, `/FAST`, `/IMAGE`, `/INCREMENTAL`, `/PHYSICAL`,
  `/JOURNAL`. (`/FAST` is accepted and has no effect: the files that a
  save takes, and their order, are the same with it. So are `/ALIAS`
  and `/FILES_SELECTED`.)
- After the input specifier, a qualifier applies to the input:
  `/SELECT`, `/EXCLUDE`, and `/CRC` for a save set, or `/SINCE`,
  `/BEFORE`, `/BY_OWNER`, and `/EXCLUDE` for the files being saved.
- After the output specifier, a qualifier applies to the output:
  `/BLOCK_SIZE`, `/GROUP_SIZE`, `/CRC`, `/COMMENT`, and `/PROTECTION`
  for a new save set, or `/NEW_VERSION`, `/OVERLAY`, `/REPLACE`,
  `/BY_OWNER` (or `/OWNER_UIC`), and `/TRUNCATE` for restored files.
  `/TRUNCATE` gives each restored sequential file only the blocks that
  its data uses, rounded up to the volume's cluster size, instead of the
  saved allocation.

`HELP BACKUP` lists all of the qualifiers. The tape qualifiers
(`/LABEL`, `/[NO]ASSIST`, `/[NO]REWIND`, `/DENSITY`, `/MEDIA_FORMAT`,
`/TAPE_EXPIRATION`, `/INITIALIZE`, `/EXACT_ORDER`,
`/IGNORE=LABEL_PROCESSING`, and `/IGNORE=ACCESSIBILITY`) are accepted with a save set on a disk and
change nothing, as on VMS, so a command written for a tape runs
unchanged. `/RELEASE_TAPE` is refused with `%BACKUP-F-BADQUAL` for any
operation but a save to a tape, and `/BUFFER_COUNT` is ignored with
`%BACKUP-I-BUFFQUAL`. `/VOLUME`, a volume of a disk volume set, is
refused: disk volume sets are not yet supported.

**Saving.** A save operation processes each directory in order. It
saves every version of each file unless the specifier names a version,
and with `[dir...]` it descends into each subdirectory:

```text
$ SET DEFAULT [WORK]
$ BACKUP/LOG [.PROJ...]*.* PROJ.BCK/SAVE_SET
%BACKUP-S-COPIED, copied DUA1:[WORK.PROJ]DOC.DIR;1
%BACKUP-S-COPIED, copied DUA1:[WORK.PROJ.DOC]README.TXT;1
%BACKUP-S-COPIED, copied DUA1:[WORK.PROJ]NOTES.TXT;2
%BACKUP-S-COPIED, copied DUA1:[WORK.PROJ]NOTES.TXT;1
```

A directory file is saved only when the file name matches it: `*.*`
saves DOC.DIR, and `*.TXT` saves the text files of every subdirectory
without their directory files, as VMS's BACKUP does. A restore creates
the directories either way.

A quoted host path (or `/HOST`) writes the save set to the host. The
following example also writes 8192-byte blocks with a CRC in each
block, and `;0` saves only the newest version of each file:

```text
$ BACKUP/LOG [.PROJ...]*.TXT;0 "./proj.bck"/SAVE_SET/CRC/BLOCK_SIZE=8192
```

A file that can't be read is reported with `%BACKUP-E-READERR` and the
reason, and the save continues with the next file.

A save from `[000000...]` takes the master file directory,
`[000000]000000.DIR;1`, and the volume's reserved files. As on VMS, it
saves only the headers of INDEXF.SYS, BITMAP.SYS, BADBLK.SYS, and
BADLOG.SYS, which `/LOG` reports with `%BACKUP-S-HEADCOPIED`:

```text
$ BACKUP/LOG DUA2:[000000...]*.*;* FILES.BCK/SAVE_SET
%BACKUP-S-COPIED, copied DUA2:[000000]000000.DIR;1
%BACKUP-S-COPIED, copied DUA2:[000000]A.DIR;1
   ...
%BACKUP-S-COPIED, copied DUA2:[000000]BACKUP.SYS;1
%BACKUP-S-HEADCOPIED, copied DUA2:[000000]BADBLK.SYS;1 header
%BACKUP-S-HEADCOPIED, copied DUA2:[000000]BADLOG.SYS;1 header
%BACKUP-S-HEADCOPIED, copied DUA2:[000000]BITMAP.SYS;1 header
%BACKUP-S-COPIED, copied DUA2:[000000]CONTIN.SYS;1
%BACKUP-S-COPIED, copied DUA2:[000000]CORIMG.SYS;1
%BACKUP-S-HEADCOPIED, copied DUA2:[000000]INDEXF.SYS;1 header
%BACKUP-S-COPIED, copied DUA2:[000000]SECURITY.SYS;1
%BACKUP-S-COPIED, copied DUA2:[000000]VOLSET.SYS;1
```

To save every user's files without the reserved files, start from
`[*...]` instead.

**Image saves.** `/IMAGE` saves a whole volume: its input specifier is
a device name and nothing more. The save set records the volume's
parameters, which a listing shows after the save set summary (see
**Listing**), and every file on the volume. The directories are saved
from the master file directory down, as a save from `[000000...]`
saves them, and then any file that no directory holds, which is named
as in `[]LOST.TXT;1`. INDEXF.SYS, BITMAP.SYS, BADBLK.SYS, and
BADLOG.SYS are saved without their data, since an image restore makes
them anew:

```text
$ BACKUP/IMAGE/LOG DUA2: FULL.BCK/SAVE_SET
%BACKUP-I-NOBACKUP, DUA2:[B]NOBAK.TXT;1 data not copied, file marked NOBACKUP
%BACKUP-S-COPIED, copied DUA2:[000000]000000.DIR;1
%BACKUP-S-COPIED, copied DUA2:[000000]A.DIR;1
%BACKUP-S-COPIED, copied DUA2:[A]A1.TXT;1
   ...
%BACKUP-S-HEADCOPIED, copied DUA2:[000000]BITMAP.SYS;1 header
%BACKUP-S-COPIED, copied DUA2:[000000]CONTIN.SYS;1
%BACKUP-S-COPIED, copied DUA2:[000000]CORIMG.SYS;1
%BACKUP-S-HEADCOPIED, copied DUA2:[000000]INDEXF.SYS;1 header
%BACKUP-S-COPIED, copied DUA2:[000000]SECURITY.SYS;1
%BACKUP-S-COPIED, copied DUA2:[000000]VOLSET.SYS;1
%BACKUP-S-COPIED, copied DUA2:[]LOST.TXT;1
```

As on VMS, an image save ignores the input file-selection qualifiers
(`/SINCE`, `/BEFORE`, `/EXCLUDE`, and the rest) and saves every file. A
specifier that names more than a device is refused with
`%BACKUP-F-IMGFILSPE, /IMAGE specification must have only device name`.
With `/RECORD`, every file's backup date is set, the reserved files'
included. `/IMAGE` with `/DELETE` is refused.

**Image restores.** `BACKUP/IMAGE` from an image save set to a device
restores the whole volume onto the disk in that drive, which must be
mounted foreign (see [MOUNT and DISMOUNT](#mount-and-dismount)). The
disk is initialized first, and its earlier files are gone. Each file is
then created with the file identification that it was saved with, so
the directories restored with it name it, and a file that no directory
held is restored in none. The reserved files saved without their data
keep the new volume's, with the saved owner, protection, and dates.
With `/LOG`, BACKUP displays each file that it creates, in the order of
the save set:

```text
$ MOUNT/FOREIGN DUA3:
%MOUNT-I-MOUNTED, OTHER mounted on _GOVAX$DUA3:
$ BACKUP/IMAGE/NOINITIALIZE/LOG FULL.BCK/SAVE_SET DUA3:
%BACKUP-I-EXTINDEXF, INDEXF.SYS on device DUA3: has been extended to accommodate restored files
%BACKUP-S-CREATED, created DUA3:[000000]000000.DIR;1
%BACKUP-S-CREATED, created DUA3:[000000]A.DIR;1
%BACKUP-S-CREATED, created DUA3:[A]A1.TXT;1
   ...
%BACKUP-S-CREATED, created DUA3:[000000]SECURITY.SYS;1
%BACKUP-S-CREATED, created DUA3:[000000]VOLSET.SYS;1
%BACKUP-S-CREATED, created DUA3:[]LOST.TXT;1
$ DISMOUNT/NOUNLOAD DUA3:
$ MOUNT/OVERRIDE=IDENTIFICATION DUA3:
%MOUNT-I-MOUNTED, OTHER mounted on _GOVAX$DUA3:
```

With `/INITIALIZE`, the default, the disk takes the parameters that the
save set records: its label, owner, protection, cluster size,
extension, and the rest, with `INITIALIZE`'s default maximum files for
its size, as on VMS. With `/NOINITIALIZE`, it is initialized with its
own: it keeps its label, cluster size, maximum files, owner, and
protection, and each file's allocation is rounded to its clusters.
Before it creates any file, BACKUP grows the index file to hold every
file identification that the save set records, and displays
`%BACKUP-I-EXTINDEXF` when the index file must grow. An output disk
with nothing mounted is refused (`%BACKUP-F-PARSE`, with
`-RMS-E-DNR`), and so is one mounted as a Files-11 volume
(`%BACKUP-F-MOUNTFOR`). A selective restore from an image save set,
without `/IMAGE`, restores files as from any save set.

`BACKUP/IMAGE/COMPARE` compares the files of an image save set with the
files of the same names on a volume mounted as usual. It displays
nothing when they match, as VMS does. The reserved files saved without
their data, and a file that no directory holds, aren't compared.

**Listing.** `/LIST` displays the summary of the save set and its
files, with the size in blocks and the creation date of each file.
`/FULL` adds the dates, owner, protection, and record attributes of
each file, as DIRECTORY/FULL does. `/LIST=file` writes the listing to a
file.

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

As on VMS V7.1, a listing always shows every file in the save set.
`/SELECT` and `/EXCLUDE` don't shorten it.

A listing of an image save set (one that `BACKUP/IMAGE` wrote, on VMS
or on govax) shows the saved volume's attributes after the save set
summary, as VMS's does:

```text
Image save of volume set
Number of volumes: 1

Volume attributes
Structure level:   2
Label:             INC202
Owner:
Owner UIC:         [000200,000201]
Creation date:     22-DEC-2026 06:47:59.39
Total blocks:      2400
Access count:      3
Cluster size:      2
Data check:        No Read, No Write
Extension size:    8
File protection:   System:RWED, Owner:RWED, Group:RE, World:
Maximum files:     300
Volume protection: System:RWCD, Owner:RWCD, Group:RC, World:RC
Windows:           7
```

**Restoring.** The output specifier determines where the files are
restored:

- `[*...]` restores each file to the directory it was saved from.
- `[dir...]` restores the files to a directory tree under `[dir]`.
- `[dir]` restores all of the files to that one directory.

With `[dir...]`, a file keeps its whole directory path
(`[WORK.PROJ]NOTES.TXT` is restored to `[dir.WORK.PROJ]`). The
exception is when `/SELECT` names a directory tree; in that case only
the part of the path that matched the `...` is kept:

```text
$ BACKUP/LOG PROJ.BCK/SAVE_SET/SELECT=[WORK.PROJ...] [RESTORED...]
%BACKUP-S-CREDIR, created directory DUA1:[RESTORED.DOC]
%BACKUP-S-CREATED, created DUA1:[RESTORED.DOC]README.TXT;1
%BACKUP-S-CREATED, created DUA1:[RESTORED]NOTES.TXT;2
%BACKUP-S-CREATED, created DUA1:[RESTORED]NOTES.TXT;1
```

A restored file keeps its version number and every saved attribute:
record format, dates, revision count, protection, characteristics,
version limit, allocation, and access control list. By default you
become the owner of a restored file. To keep the original owner,
specify `/BY_OWNER=ORIGINAL` after the output specifier. Missing
directories are created, each with the protection that the save set
records for the file's directory, as on VMS. With `/INTERCHANGE`
they take your default protection without delete access instead, and
the files are restored without their access control lists.

A file that already exists is not restored unless the output specifier
includes one of the following qualifiers:

- `/NEW_VERSION` restores the file as the next higher version.
- `/OVERLAY` overwrites the existing file in place.
- `/REPLACE` deletes the existing file and restores it again.

```text
$ BACKUP PROJ.BCK/SAVE_SET/SELECT=[...]NOTES.TXT;1 [*...]
%BACKUP-E-OPENOUT, error opening DUA1:[WORK.PROJ]NOTES.TXT;1 as output
-RMS-E-FEX, file already exists, not superseded
%BACKUP-W-NOFILES, no files selected from DUA1:[WORK]PROJ.BCK;
$ BACKUP PROJ.BCK/SAVE_SET/SELECT=[...]NOTES.TXT;1 [*...]/NEW_VERSION/LOG
%BACKUP-S-CREATED, created DUA1:[WORK.PROJ]NOTES.TXT;3
```

The output can also be a host directory (`"out"`, or `"out/..."` for a
tree). The files are written as COPY writes them to the host, with
their version numbers in their names:

```text
$ BACKUP PROJ.BCK/SAVE_SET/SELECT=[WORK.PROJ...] "out/..."/LOG
%BACKUP-S-CREDIR, created directory "out/DOC"
%BACKUP-S-CREATED, created "out/DOC/README.TXT;1"
%BACKUP-S-CREATED, created "out/NOTES.TXT;2"
%BACKUP-S-CREATED, created "out/NOTES.TXT;1"
```

**Comparing.** `/COMPARE` reads each file in the save set and the
corresponding file on disk, which is the file that a restore operation
with the same output specifier would write. It reports only differences
and missing files. With `/LOG`, it also reports each file that it
compares. The following example shows the result after
`out/DOC/README.TXT;1` was deleted and a line was added to
`out/NOTES.TXT;2`:

```text
$ BACKUP/COMPARE PROJ.BCK/SAVE_SET/SELECT=[WORK.PROJ...] "out/..."
%BACKUP-E-OPENIN, error opening "out/DOC/README.TXT;1" as input
-RMS-E-FNF, file not found
%BACKUP-E-VERIFYERR, verification error for block 1 of "out/NOTES.TXT;2"
```

**Verifying.** `/VERIFY` adds a second pass to a save or a restore.
After everything is written, BACKUP reports
`%BACKUP-I-STARTVERIFY, starting verification pass` and compares what
it wrote, as `/COMPARE` does. A save compares each file that it saved,
its directory files included, with the save set. A restore compares
each file that it created. With `/LOG`, each file compared is reported
with `%BACKUP-S-COMPARED`.

**Incremental saves.** `/SINCE=BACKUP`, an input file-selection
qualifier, saves the files changed since each was last saved with
`/RECORD`, and the files never saved with it. `/RECORD` gives each file
that a save takes, directory files included, the time that the save
began as its backup date, after
`%BACKUP-I-STARTRECORD, starting backup date recording pass`. A full
save with `/RECORD`, followed by saves with `/RECORD` and
`/SINCE=BACKUP`, is VMS's incremental backup:

```text
$ BACKUP/RECORD DUA2:[000000...]*.*;* FULL.BCK/SAVE_SET
$ BACKUP/RECORD DUA2:[000000...]*.*;*/SINCE=BACKUP INC1.BCK/SAVE_SET
```

As in VMS V7.1, a directory whose file passes `/SINCE` brings in
everything under it, whatever the dates of the files. A directory file
is changed when the directory is created or renamed or its protection
changes; adding or removing files doesn't change it. The directories
that the search walks are always saved, and so is the master
directory, `[000000]000000.DIR;1`, in a save from `[000000...]`. The
save set records the backup date that `/RECORD` gives each file.

**Incremental restores.** `BACKUP/INCREMENTAL` restores an incremental
save set onto the volume it was saved from, mounted as usual. The input
must be a save set and the output a device name alone, or the command
is refused with `%BACKUP-F-INCFILSPE`. An incremental save set holds
every directory of the volume, each with the list of files it held,
and the files that changed. BACKUP deletes the files that a directory
no longer lists, creates the directories that were made, and creates or
replaces the files that changed, each with its saved owner. To rebuild
a volume, restore the last image save set, then the incremental save
sets made since, newest first, as the VMS manual has it:

```text
$ MOUNT/FOREIGN DUA3:
%MOUNT-I-MOUNTED, INC202 mounted on _GOVAX$DUA3:
$ BACKUP/IMAGE MUA1:FULL.BCK DUA3:
%MOUNT-I-MOUNTED, FULL01 mounted on _GOVAX$MUA1:
$ DISMOUNT/NOUNLOAD DUA3:
$ MOUNT/OVERRIDE=IDENTIFICATION DUA3:
%MOUNT-I-MOUNTED, INC202 mounted on _GOVAX$DUA3:
$ BACKUP/INCREMENTAL/LOG MUA1:INC2.BCK/REWIND DUA3:
%BACKUP-S-INCDELETE, deleted DUA3:[A]GONE.TXT;1
%BACKUP-S-INCDELETE, deleted DUA3:[A]REN.TXT;1
%BACKUP-S-CREATED, created DUA3:[A]NEW.TXT;1
%BACKUP-S-INCDELETE, deleted DUA3:[A.SUB]S1.TXT;1
%BACKUP-S-CREATED, created DUA3:[A.SUB]S2.TXT;1
%BACKUP-S-CREATED, created DUA3:[B]B1.TXT;1
$ BACKUP/INCREMENTAL/LOG MUA1:INC1.BCK/REWIND DUA3:
%BACKUP-S-CREATED, created DUA3:[A]V.TXT;3
%BACKUP-S-CREATED, created DUA3:[B]CHG.TXT;1
%BACKUP-S-CREATED, created DUA3:[B]REN.TXT;1
```

The order doesn't change the result: an older save set doesn't undo
what a newer one did. Each directory takes the backup date of the save
set restored to it. BACKUP deletes a directory's files, and creates the
subdirectories missing from it, only from a save set at least as new as
that date: above, `INC1.BCK` didn't recreate the directory `[C]` that a
later save had deleted. It replaces a file only with a newer copy, and
creates a file that is missing. A subdirectory that is deleted has its
files deleted first, named under its parent's path
(`DUA3:[000000.C]C1.TXT;1`, then `DUA3:[000000]C.DIR;1`). The restore
requires write access to the volume's INDEXF.SYS, and `/INCREMENTAL`
with `/IMAGE` is refused (`%BACKUP-F-INCONQUALS`).

**Copies.** With no save set, BACKUP copies the input's files to the
output, a save and a restore in one command, with the messages of both:
`NOBACKUP` for each file marked NOBACKUP as it reads the files, then,
with `/LOG`, `CREDIR` and `CREATED` as it makes them. The output names a
directory, as a restore's does. `/RECORD` and `/DELETE` act on the input
files once they're copied:

```text
$ BACKUP/RECORD/LOG DUA2:[B]*.TXT;* [.C02R]
%BACKUP-I-NOBACKUP, DUA2:[B]NOBAK.TXT;1 data not copied, file marked NOBACKUP
%BACKUP-S-CREDIR, created directory DUA0:[INC202.C02R]
%BACKUP-S-CREATED, created DUA0:[INC202.C02R]B1.TXT;1
%BACKUP-S-CREATED, created DUA0:[INC202.C02R]CHG.TXT;1
%BACKUP-S-CREATED, created DUA0:[INC202.C02R]NOBAK.TXT;1
%BACKUP-S-CREATED, created DUA0:[INC202.C02R]REN.TXT;1
%BACKUP-I-STARTRECORD, starting backup date recording pass
```

`BACKUP/COMPARE` with no save set compares the input's files with the
files of the same names in the output: with `/LOG`, `COMPARED` names
each file of the output, and `VERIFYERR` reports each block that
differs. `BACKUP/IMAGE DUA2: DUA3:` copies the volume on `DUA2:` onto
the disk in `DUA3:`, mounted foreign, as an image save and an image
restore at once, and `BACKUP/IMAGE/COMPARE DUA2: DUA3:` compares the two
volumes' files, the second mounted as usual (one mounted foreign is
`%BACKUP-F-MOUNTF11`).

**Physical operations.** `/PHYSICAL` works with a disk's logical
blocks, every block from 0 to the last, without regard to its files. A
physical save writes a physical save set, and a physical restore writes
it back to a disk of the same type (as many blocks), mounted foreign:

```text
$ INITIALIZE MUA1: PHYS01
$ BACKUP/PHYSICAL/LOG DUA2: MUA1:PHYS.BCK/LABEL=PHYS01
%MOUNT-I-MOUNTED, PHYS01 mounted on _GOVAX$MUA1:
%BACKUP-S-COPIED, copied DUA2:
$ MOUNT/FOREIGN DUA3:
%MOUNT-I-MOUNTED, FRESH mounted on _GOVAX$DUA3:
$ BACKUP/PHYSICAL/LOG MUA1:PHYS.BCK/REWIND DUA3:
%BACKUP-S-CREATED, created DUA3:
$ BACKUP/PHYSICAL/COMPARE MUA1:PHYS.BCK/REWIND DUA3:
```

Each specifier that isn't a save set is a device name alone
(`%BACKUP-F-PHYFILSPE` otherwise). The input disk is mounted foreign, or
mounted as usual if you have the `LOG_IO` or `PHY_IO` privilege. The
output disk is mounted foreign, on another drive than the input.
`BACKUP/PHYSICAL DUA2: DUA3:` copies one disk to the other, and
`BACKUP/PHYSICAL/COMPARE` compares a physical save set or a disk with a
disk, the second mounted foreign; each block that differs is
`%BACKUP-E-VERIFYERR, verification error for block n of DUA3:`. A
listing of a physical save set shows the disk after the summary:

```text
Physical save of volume
Device:            :
Device type:       RX33
Label:             INC202
Total blocks:      2400
```

A physical save set is restored or compared only with `/PHYSICAL`
(`%BACKUP-F-PHYSET` otherwise), and `/PHYSICAL` takes only a physical
save set (`%BACKUP-F-NONPHYSET`). `/PHYSICAL` with `/DELETE`, `/IMAGE`,
`/INCREMENTAL`, `/JOURNAL`, or `/RECORD` is `%BACKUP-F-INCONQUALS`.

**Confirming and deleting.** `/CONFIRM` asks about each file before a
save takes it. Only `Y` or `YES` saves the file; any other answer
passes it over and goes on to the next file:

```text
$ BACKUP/CONFIRM [WORK]*.TXT;* WORK.BCK/SAVE_SET
SYS$SYSDEVICE:[WORK]A.TXT;1, copy? (Y or N): Y
SYS$SYSDEVICE:[WORK]B.TXT;1, copy? (Y or N): N
```

`/DELETE` deletes each file that a save took, once the save set is
written and, with `/VERIFY`, checked. BACKUP reports
`%BACKUP-I-STARTDELETE, starting file deletion pass` and nothing for
each file. Directory files, and files saved without their data (marked
NOBACKUP), are not deleted. DCL refuses `/DELETE` with `/RECORD`, and
either of them with `/COMPARE` (`%DCL-W-CONFLICT`). In a restore,
`/DELETE` has no effect.

**Journals.** `/JOURNAL[=file]` records a save in a journal file:
the save set, its volume, and each file saved, by directory (directory
files aren't recorded). The journal is `BACKUP.BJL` in your default
directory unless you name one, its type `.BJL` by default. A save adds
to the journal's highest version, or creates the journal, a file of
fixed-length 512-byte records in VMS's format, which VMS's BACKUP reads
and writes too. With `/LOG` the save first reports
`%BACKUP-I-JOURNAL, journaling to` and the journal's name.
`BACKUP/LIST/JOURNAL[=file]`, with no input specifier, lists it:

```text
$ BACKUP/LIST/JOURNAL=WEEKLY
Listing of BACKUP journal
Journal file DUA1:[WORK]WEEKLY.BJL;1 on 22-DEC-2026 06:51:04.83

Save set J1.BCK created on 22-DEC-2026 06:50:55.09
Volume number 1, volume label FULL01
    [A]A1.TXT;1
    [A]BIG.DAT;1

Save set J2.BCK created on 22-DEC-2026 06:50:58.87
Volume number 1, volume label unknown
    [B]B1.TXT;1
    [B]NOBAK.TXT;1 file header only

End of BACKUP journal
```

A save set on disk has the label "unknown", and a file saved without
its data is marked "file header only". `/SELECT` and `/EXCLUDE` choose
the files listed and `/SINCE` and `/BEFORE` the save sets, by the time
each was made; a save set with no file chosen is left out. With an
input specifier, `/LIST/JOURNAL` lists the save set.

**Interchange.** `/INTERCHANGE` leaves out what another system might
not accept. A save writes no access control lists, and a restore sets
none. The directories that a restore creates get your default
protection without delete access, rather than the protection that the
save set records for them.

**Bringing a save set in from the host.** On a volume, a save set must
be a file of fixed-length records as long as its blocks: 32256 bytes
unless `/BLOCK_SIZE` said otherwise when it was written. A save set
downloaded to the host and copied in with `COPY/BINARY` arrives as
undefined 512-byte records instead. Like VMS, BACKUP refuses it. Unlike
VMS, it then gives the block size and the command that repairs the
file:

```text
$ COPY/BINARY "./kit.bck" KIT.BCK
$ BACKUP/LIST KIT.BCK/SAVE_SET
Listing of save set(s)

%BACKUP-F-NOTSAVESET, SYS$SYSDEVICE:[WORK]KIT.BCK;1 is not a BACKUP save set
-GOVAX-I-SAVESETATTR, the file holds a save set of 32256-byte blocks
-GOVAX-I-REPAIRATTR, SET FILE/ATTRIBUTE=(RFM:FIX,LRL:32256,MRS:32256) repairs it
$ SET FILE/ATTRIBUTE=(RFM:FIX,LRL:32256,MRS:32256) KIT.BCK
$ BACKUP/LOG KIT.BCK/SAVE_SET/SELECT=[B69]TEXT.TXT [KIT...]
%BACKUP-S-CREDIR, created directory SYS$SYSDEVICE:[KIT]
%BACKUP-S-CREATED, created SYS$SYSDEVICE:[KIT]TEXT.TXT;1
```

You can also give the file the right records as you copy it, with
`COPY/BINARY/RECORD_FORMAT=FIXED/RECORD_SIZE=32256 "./kit.bck"
KIT.BCK`. If you don't know the block size, `BACKUP/LIST
"./kit.bck"/SAVE_SET` reads the host file directly and shows it in the
summary. A save set repaired this way can be copied to a VAX by binary
FTP or on an exchanged container, and VMS's BACKUP reads it there.

**Tapes.** A save set on a tape is named by the drive and the save
set's name, as in `MUA0:WEEKLY.BCK`, with or without `/SAVE_SET`. Put a
reel in the drive first (see [Containers in drives](#containers-in-drives)).
BACKUP mounts the tape itself, foreign, and leaves it mounted when the
command ends. A save writes the save set as a file of the tape volume,
with the ANSI labels that VMS BACKUP writes, in blocks of 8192 bytes
unless `/BLOCK_SIZE` specifies another size (at most 65024 on a tape).
With `/REWIND` the save set is the first file of a new volume. Without
it, the save set follows the last file on the tape.

Before it writes, BACKUP checks the label of the tape. The label that
it requires is the first one that `/LABEL` specifies, or else the first
six characters of the save set name. When the tape does not match, as a
blank reel never does, or when `/REWIND` would write over a file that
has not expired (`/TAPE_EXPIRATION`), BACKUP reports why and asks what
to do. With `/NOASSIST` it asks at your terminal:

```text
$ BACKUP/NOASSIST A.TXT MUA0:A0.BCK/LABEL=BCK001/REWIND
%MOUNT-I-MOUNTED, BCK001 mounted on _GOVAX$MUA0:
%BACKUP-W-MOUNTERR, volume 1 on _GOVAX$MUA0 was not mounted because
 its label does not match the one requested
 specify option (QUIT, NEW tape or OVERWRITE tape)
BACKUP> OVERWRITE
%BACKUP-I-LBLOVRWRITE, volume label NON-ANSI     overwritten, new label is BCK001

%MOUNT-I-MOUNTED, BCK001 mounted on _GOVAX$MUA0:
```

QUIT ends the command and unloads the tape. NEW unloads it and waits
for another reel. OVERWRITE writes the save set on the tape anyway:
with `/REWIND` it begins a new volume with the label, and without it
the save set is added after the last file. With `/ASSIST` (the
default), the question goes to the operators who are enabled for
TAPES (see REPLY), and BACKUP reports
`%BACKUP-I-OPERASSIST, operator assistance has been requested` and
then the reply. If no operator is enabled, or at the console of a
single-user system, BACKUP asks at your terminal.

A save set that does not fit on its reel continues on the next one.
BACKUP finishes the volume, unloads the reel, and asks for the next
volume. The label of the next volume is the next one that `/LABEL`
specifies, or else the first four characters of the label before it
followed by the volume number (MV0002 follows MV0001). Load the next
reel (another user can run SYSMAN's CONTAINER ATTACH, or a script can
use ATTACH REEL) and answer YES. A drive with a stacker has the next
reel loaded already, so BACKUP doesn't ask ([Files on a
tape](#files-on-a-tape)):

```text
$ BACKUP/NOASSIST/LOG BIG1.DAT,BIG2.DAT MUA0:MV.BCK/REWIND/LABEL=MV0001
%MOUNT-I-MOUNTED, MV0001 mounted on _GOVAX$MUA0:
%BACKUP-W-MOUNTERR, volume 1 on _GOVAX$MUA0 was not mounted because
 its label does not match the one requested
 specify option (QUIT, NEW tape or OVERWRITE tape)
BACKUP> OVERWRITE
%BACKUP-I-LBLOVRWRITE, volume label NON-ANSI     overwritten, new label is MV0001

%MOUNT-I-MOUNTED, MV0001 mounted on _GOVAX$MUA0:
%BACKUP-S-COPIED, copied SYS$SYSDEVICE:[WORK]BIG1.DAT;1
%BACKUP-I-RESUME, resuming operation on volume 2
%MOUNT-F-VOLINV, volume is not software enabled
%BACKUP-I-READYWRITE, mount volume 2 on _GOVAX$MUA0: for writing
Enter "YES" when ready: YES
%MOUNT-I-MOUNTED, MV0002 mounted on _GOVAX$MUA0:
%BACKUP-W-MOUNTERR, volume 2 on _GOVAX$MUA0 was not mounted because
 its label does not match the one requested
 specify option (QUIT, NEW tape or OVERWRITE tape)
BACKUP> OVERWRITE
%BACKUP-I-LBLOVRWRITE, volume label NON-ANSI     overwritten, new label is MV0002

%BACKUP-W-DENSITY, MUA0:[]MV.BCK; does not support specified density - default used
%MOUNT-I-MOUNTED, MV0002 mounted on _GOVAX$MUA0:
%BACKUP-S-COPIED, copied SYS$SYSDEVICE:[WORK]BIG2.DAT;1
```

BACKUP checks each new reel as it checked the first; here, both reels
were blank. As on VMS V7.1, each volume after the first is reported
with `%BACKUP-W-DENSITY`, and the warning becomes the status of the
command.
With `/ASSIST`, the operators are asked for the next reel, as MOUNT
asks them for a volume. In a single-user system, nothing else runs
while BACKUP waits, so you can't load the next reel there.

A listing, a restore, or a compare finds the save set on the tape by
name. With `/REWIND` on the input specifier, the search starts at the
beginning of the tape. Without it, the search starts where the tape is
and moves forward only. A listing of a wildcard (`BACKUP/LIST
MUA0:*.BCK/REWIND`) lists every save set that matches, and a listing of
the drive alone lists the first save set that the search finds. A
save set across reels is read in the same way as it was written: BACKUP
asks for each volume in turn (`%BACKUP-I-READYREAD`), and a listing
shows the summary of each volume. A listing that starts at a later
volume reports `%BACKUP-W-NOT1STVOL` and lists no files.

`/PROTECTION` and `/BY_OWNER` set the protection and the owner of a new
volume, as INITIALIZE does. `/RELEASE_TAPE` dismounts and unloads the
tape when the save is done.

**Damaged save sets.** Every block of a save set carries a checksum of
its header and, if you specified `/CRC` on the output specifier when
saving, a CRC of its data. Each group of ten blocks (`/GROUP_SIZE`) is
followed by a redundancy block, from which BACKUP can reconstruct one
damaged block in the group, as VMS does. The header of each block is
always checked. The data CRC is checked only when the input specifier
includes `/CRC`, as on VMS V7.1, where the default is `/NOCRC`. If the
save set contains only part of a file (because the save set was
truncated, for example), the file is restored with zeros in place of
the missing blocks, and BACKUP displays a VBNMISSING message.

#### SET SECURITY, SET ACL, SET FILE, and SET PROTECTION

```text
SET SECURITY [/OWNER=uic] [/PROTECTION=(code)] [/ACL[=(ace[,...])]]
             [/AFTER=(ace)] [/DELETE[=ALL]] [/REPLACE=(ace[,...])]
             [/LIKE=NAME=file] [/DEFAULT] [/BY_OWNER=uic] [/EXCLUDE=(...)] file
SET ACL /ACL=(ace[,...]) file                 ! SET SECURITY/ACL's older form
SET FILE /OWNER_UIC[=uic] /PROTECTION[=(code)] /[NO]EXPIRATION_DATE[=time]
         /VERSION_LIMIT[=n] /[NO]ERASE_ON_DELETE /[NO]BACKUP
         /ATTRIBUTES=(keyword:value[,...]) file[,...]
SET PROTECTION[=(code)] file
SET PROTECTION[=(code)]/DEFAULT
```

These commands change the owner, protection code, and ACL of a file
(see [File protection](#file-protection) in section 5). A protection
code changes only the categories that it names; the other categories
are unchanged. An ACE has one of the following forms, written as `SHOW
SECURITY` displays them:

- `(IDENTIFIER=id[+id...][,OPTIONS=...][,ACCESS=...])`
- `(DEFAULT_PROTECTION,code)`
- `(CREATOR,ACCESS=...)`
- An alarm or audit entry

Changing a security profile requires control access. Assigning a file
to a different owner requires a system UIC, SYSPRV, or BYPASS, or
GRPPRV if the new owner is in your group. `HELP SET SECURITY` lists
every qualifier.

With `/CLASS=QUEUE`, the object is a batch queue. The access types for
a queue are:

| Protection code letter | ACE access keyword | Access |
| --- | --- | --- |
| R | READ | See the queue's security profile and its jobs. |
| S | SUBMIT | Submit jobs to the queue. |
| M | MANAGE | Manage the queue and every job in it. M implies the other access types. |
| D | DELETE | Change or delete a job. |
| | CONTROL | Change the queue's security profile. |

R and D access granted by the protection code apply only to your own
jobs. The same access granted by an ACE applies to every job in the
queue. Changing a queue's security profile requires control access or
the OPER privilege, which grants all access to every queue.

With `/CLASS=DEVICE`, the object is a device: a disk drive, a
terminal, a printer, a mailbox, or the null device. Its profile decides
who may allocate it, assign a channel to it, read and write it, and,
for a drive, mount a volume in it ([MOUNT and
DISMOUNT](#mount-and-dismount)). The access types for a device are:

| Protection code letter | ACE access keyword | Access |
| --- | --- | --- |
| R | READ | Read from the device; allocate it or assign a channel to it; mount a volume in a drive, or initialize it; see its security profile. |
| W | WRITE | Write to the device; allocate it or assign a channel to it. |
| P | PHYSICAL | Physical I/O. A terminal's or a printer's also needs the `PHY_IO` privilege, and a disk's block I/O is governed by `PHY_IO` alone. |
| L | LOGICAL | Logical I/O. A disk's block I/O is governed by the `LOG_IO` and `PHY_IO` privileges. |
| | CONTROL | Change the device's security profile; allocate it or assign a channel to it. |

A disk, a mailbox, and the null device are shareable: assigning a
channel to one asks nothing of its profile, and each read and write
of a mailbox asks for R or W. A terminal or a printer can be assigned
or allocated only with read, write, or control access, and each read
and write asks again.

Each device's profile starts as its class's *template*, as on VMS. A
drive's is owner [SYSTEM] and `(S:RWPL,O:RWPL,G:R,W)`, which keeps users
outside the system group from mounting until the system manager opens
the drive. A terminal's and a printer's are `(S:RWPL,O:RWPL,G,W)`, so
only the system group may use an idle terminal unit, the console's
terminal, or a printer. While a user is logged in at a terminal, its
owner is that user, who may use it and change its profile; at logout
the template's owner returns. A mailbox's profile is its creator's
UIC and the protection `$CREMBX` gave it.

```text
$ SHOW SECURITY/CLASS=DEVICE DUA2:

_GOVAX$DUA2: object of class DEVICE
     Owner: [SYSTEM]
     Protection: (System: RWPL, Owner: RWPL, Group: R, World)
     Access Control List: <empty>
$ SET SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL) DUA2:
```

A drive with a volume mounted on it shows the volume's profile after
its own. `SET PROTECTION=(code)/DEVICE device` is
`SET SECURITY/CLASS=DEVICE/PROTECTION=(code)` by another name.
`/DEFAULT` gives the device its class's template again. A disk drive's
profile is kept across a restart, in `SYS$SYSTEM:VMS$OBJECTS.DAT`;
every other device's starts again from its template.

With `/CLASS=SECURITY_CLASS`, the object is a class itself, and
`/PROFILE=TEMPLATE=name` names one of its templates: for the DEVICE
class, DISK, TAPE, COMMUNICATION, TERMINAL, CARDREADER, PRINTER,
WORKSTATION, REALTIME, BUS, MAILBOX, and DEFAULT, VMS's eleven.
Changing a template requires write or control access to the class
(owner [SYSTEM], `(S:RW,O:RW,G:R,W:R)`), and reaches the devices made
afterwards; terminals take it at the next restart. govax's disks,
terminals, and printers take their profiles from DISK, TERMINAL, and
PRINTER; the others are kept and shown. Changed templates are kept in
`VMS$OBJECTS.DAT` too.

With `/CLASS=VOLUME`, the object is the volume mounted on a device: its
owner and protection, written in its home block, and its ACL, all
written in its `SECURITY.SYS` ([Volume
protection](#volume-protection)). The access types are R (read), W
(write), C (create), and D (delete), and an ACE's are READ, WRITE,
CREATE, DELETE, and CONTROL. Changing the profile requires control
access, which the volume's owner and the SYSTEM category have, or
VOLPRO; for a volume mounted `/SYSTEM`, VOLPRO needs SYSNAM too.
Without it, the command fails with `%SYSTEM-F-NOPRIV`. A volume mounted
`/NOWRITE` can't be changed. `/LIKE`, `/DEFAULT`, and the file
selection qualifiers have no meaning for a volume.

```text
$ SET SECURITY/CLASS=SECURITY_CLASS -
_$ /PROFILE=TEMPLATE=PRINTER/PROTECTION=(G:RW) DEVICE
$ SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE
```

`SET FILE/EXPIRATION_DATE=time` sets the expiration date of a file
and, as on VMS, updates the file's revision date and count.
`/NOEXPIRATION_DATE` removes the expiration date. `SET
FILE/VERSION_LIMIT[=n]` sets the version limit of the file itself. A
value of 0 means no limit, and omitting the value sets the limit to
32,767. Existing versions are kept. `SET FILE/ERASE_ON_DELETE` marks a
file to have its blocks erased whenever it is deleted, as DELETE/ERASE
erases them once, and `DIRECTORY/FULL` shows the mark as "Erase before
deletion". `/NOERASE_ON_DELETE` removes the mark. `SET FILE/NOBACKUP`
marks a file so that BACKUP saves its header and attributes but not its
data, with a `%BACKUP-I-NOBACKUP` message; `/BACKUP` removes the mark.
Each requires write access to the file.

`SET FILE/ENTER=alias file` gives a file another name: an entry for it
in a directory of the same volume, under which it can be reached as
well. `SET FILE/REMOVE file` removes the entry that a file is found by
and leaves the file. Use both with care, as the DCL Dictionary warns:
remove an alias with `SET FILE/REMOVE`, not `DELETE`, which deletes the
file. A file whose only name is removed can't be reached by name any
more. An image backup saves it as a file with no directory
(`[]LOST.TXT;1`), and `ANALYZE/DISK_STRUCTURE` reports it with
`%ANALDISK-W-LOSTHEADER`. Each requires read and write access to the
directory. The entries of a volume's reserved files can't be removed.

```text
$ SET FILE/ENTER=[PROJ]NOTES.TXT/LOG [SMITH]NOTES.TXT
%SET-I-ENTERED, DUA1:[SMITH]NOTES.TXT;1 entered as DUA1:[PROJ]NOTES.TXT;1
$ SET FILE/REMOVE/LOG [PROJ]NOTES.TXT;1
%SET-I-REMOVED, DUA1:[PROJ]NOTES.TXT;1 removed
```

`SET FILE/ATTRIBUTES=(keyword:value[,...])` rewrites the record
attributes in a file's header: the values that tell RMS how the file's
bytes make records. It repairs a file whose bytes are right but whose
attributes aren't, such as a save set brought in from the host (see
BACKUP). `RFM:FIX`, `LRL:n`, and `MRS:n` give fixed-length records of n
bytes; the other keywords (`ORG`, `RAT`, `BKS`, `DEQ`, `EBK`, `FFB`,
`FSZ`, `GBC`, `HBK`, `VRS`) are in `HELP SET FILE /ATTRIBUTES`. The
values are written as given, without checking that they agree with the
file's contents. A value too large for its field is refused with
`%SET-E-SYNTAX` before any file changes. It requires write access to
the file.

#### SET DIRECTORY

```text
SET DIRECTORY [/VERSION_LIMIT[=n]] [/OWNER_UIC[=uic]] [/LOG] [/CONFIRM]
              [selection] [device:]directory-spec[,...]
```

Changes the attributes of directories by modifying their directory
files. `/VERSION_LIMIT` sets the number of versions that the directory
keeps for each file. The limit applies to files created in the
directory from then on; 0, or no value, means no limit. `/OWNER_UIC`
sets the owner of the directory. `[A.*]` selects each directory one
level below `[A]`, and `[A...]` selects `[A]` and every directory below
it.

```text
$ SET DIRECTORY/VERSION_LIMIT=2/LOG [A...]
%SET-I-MODIFIED, DUA0:[A] modified
%SET-I-MODIFIED, DUA0:[A.B] modified
```

#### SHOW SECURITY, SHOW ACL, and SHOW PROTECTION

```text
SHOW SECURITY [/CLASS=FILE|VOLUME|LOGICAL_NAME_TABLE|QUEUE|DEVICE|SECURITY_CLASS] object
SHOW ACL file
SHOW PROTECTION
```

These commands display security information:

- `SHOW SECURITY` for a file displays its owner, protection, and ACL
  in the VMS format. This requires read or control access to the file.
- `SHOW SECURITY` for a volume or a logical name table displays its
  owner and protection.
- `SHOW SECURITY` for a batch queue displays its owner, protection, and
  ACL. This requires read or control access to the queue, or the OPER
  privilege.
- `SHOW SECURITY` for a device (`/CLASS=DEVICE`) displays its owner,
  protection, and ACL, and for a drive with a volume mounted, the
  volume's too. This requires read or control access to the device.
- `SHOW SECURITY/CLASS=SECURITY_CLASS` for a class displays the class's
  profile and then each of its templates.
- `SHOW ACL` displays only the ACL of a file.
- `SHOW PROTECTION` displays the process's default protection for new
  files.

The protection of a shareable logical name table is enforced. Defining
a name in a table requires write access to the table. (The SYSTEM
category and SYSPRV receive the access that the protection code grants
to SYSTEM.) Alternatively, SYSNAM permits writing to the system table,
and GRPNAM to the table for your group. Reading a table, or displaying
its security profile, requires read access.

#### SET DEFAULT and SHOW DEFAULT

```text
SET DEFAULT [device:][directory]
SHOW DEFAULT
```

Sets and displays the default device and directory. Any part that you
omit keeps its current value. `[.SUB]` and `[-]` are relative to the
current directory. Logical names are handled as follows:

- A logical name that is concealed, or that translates to a device
  only, becomes the default device without being translated.
- A logical name that translates to a device and a directory sets
  both. You can't follow such a name with another directory.
- A concealed rooted logical name becomes the default device, together
  with its root, and `[-]` doesn't go above the root. A rooted name
  that is not concealed is rejected.

SHOW DEFAULT displays a message when the default directory doesn't
exist:

```text
$ SET DEFAULT DUA1:[NOSUCH]
$ SHOW DEFAULT
  DUA1:[NOSUCH]
%DCL-I-INVDEF, DUA1:[NOSUCH] does not exist
```

The default is always on a mounted volume; it can't be a host
directory. SET DEFAULT rejects a host path. To name a host file, use
its path (`"./prog.mar"`) or `/HOST`:

```text
$ SET DEFAULT "/Users/me/src"
%GOVAX-E-HOSTDEF, /Users/me/src is a host directory - set the default to a mounted volume, and name a host file with a path ("./name") or /HOST
```

govax has no default device only when it runs with no system volume
(`--system-file none`) and no work volume. In that case, bare names are
host files in the directory where govax was started, and SHOW DEFAULT
reports that:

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

Creates a new, empty ODS-2 volume in a host file. The volume is not
mounted; use `MOUNT` to mount it. The following qualifiers have the
same meaning as on VMS INITIALIZE:

- `/HEADERS` creates the index file with room for the specified number
  of file headers.
- `/MAXIMUM_FILES` sets the maximum number of files that the volume
  can ever hold.
- `/DIRECTORIES` creates the master file directory (MFD) with room for
  the specified number of entries.
- `/EXTENSION` sets the default extension quantity for the volume.

The MFD and the index file are extended automatically when necessary.
The index file is extended as it is on VMS 7.1: by 15% of the number of
headers that `/MAXIMUM_FILES` still allows, or by the longest run of
free blocks if that is smaller. Each extension adds a retrieval pointer
to the index file's single header. govax doesn't create an extension
header, so when the map area of that header is full, no more files can
be created (the utility's message is followed by
`-SYSTEM-W-HEADERFULL`). On a volume whose free space is fragmented,
this can happen long before the volume is full. If a volume will hold
many files, allocate headers for them when you create it.

Overwriting an existing container requires the `VOLPRO` privilege. A
container that is in one of this session's drives (`%INIT-F-INUSE`), or
in use by another session (`%INIT-F-BUSY`), is not overwritten.
When `vax.sysprv.host` is true, creating any container requires
`SYSPRV` ([Who may use host files](#who-may-use-host-files)).

A container file that the host won't create is reported with RMS's
condition, the file name in quotes as you typed it:

```text
$ INITIALIZE/CONTAINER "nosuch/work.dsk" WORK /DEVICE=RD54
%INIT-F-OPENOUT, error opening "nosuch/work.dsk" as output
-RMS-E-DNF, directory not found
-SYSTEM-W-NOSUCHFILE, no such file
```

`INITIALIZE device-name volume-label`, VMS's form, writes a new, empty
volume over the container attached to the drive (by MOUNT/CONTAINER or
SYSMAN's CONTAINER ATTACH), which keeps its size; everything on the old
volume is lost. The new volume is owned by your UIC and isn't mounted.
Writing over a volume that another user owns requires VOLPRO
(`%INIT-F-NOVOLPRO`); a blank disk, or a volume that your UIC or [0,0]
owns, requires nothing. An empty drive is `%INIT-F-MEDOFL`, a device
that doesn't exist `%SYSTEM-W-NOSUCHDEV`, and a device with a volume
mounted `%SYSTEM-F-DEVMOUNT`.

```text
$ INITIALIZE DUA2: SCRATCH
$ MOUNT DUA2: SCRATCH
%MOUNT-I-MOUNTED, SCRATCH mounted on _GOVAX$DUA2:
```

The disk qualifiers set the new volume's parameters, as the DCL
Dictionary describes them:

| Qualifier | Sets |
| --- | --- |
| `/CLUSTER_SIZE=n` | The allocation unit, in blocks (at most 16382, and 1/50 of the volume) |
| `/DATA_CHECK[=(READ,WRITE)]` | Checks on reads, writes, or both; `WRITE` alone by default |
| `/DIRECTORIES=n` | Room in the MFD for n entries, 16 to 16000 |
| `/ERASE` | Zeros over the whole disk first, and the volume's erase attribute |
| `/EXTENSION=n` | The default extension quantity, 0 to 65535 blocks (5) |
| `/FILE_PROTECTION=code` | The home block's default file protection, which only Structure Level 1 systems use |
| `/GROUP` | A group volume: owner [group,0], protection (S:RWCD,O:RWCD,G:RWCD,W) |
| `/HEADERS=n` | The index file's initial headers, at least 16 |
| `/[NO]HIGHWATER` | File high-water marking (on) |
| `/INDEX=position` | The index file at the `BEGINNING`, `MIDDLE` (the default), or `END`, or at `BLOCK:n` |
| `/MAXIMUM_FILES=n` | The most files the volume can hold |
| `/OWNER_UIC=uic` | The owner (your UIC) |
| `/PROTECTION=code` | The volume's protection, with R, W, C, and D; categories you omit come from your default protection |
| `/[NO]SHARE` | All access to everyone (`/SHARE`, the default), or none to the group and the world |
| `/SYSTEM` | A system volume, owned by [1,1]; requires a system UIC or SYSPRV |
| `/USER_NAME=name` | The home block's user name, 1 to 12 letters and digits (none unless given) |
| `/WINDOWS=n` | Mapping pointers in a file window, 7 to 80 (7) |

`/ACCESSED`, `/VERIFIED`, and a diskette's `/DENSITY` (`SINGLE`,
`DOUBLE`, `DD`, `HD`, or `ED`) are accepted and have no effect.
`/STRUCTURE=2` is the default; `/STRUCTURE=1` and `/BADBLOCKS` are not
yet supported (`%GOVAX-E-NOTYET`). A value out of its range is
`%SYSTEM-F-BADPARAM`.

```text
$ INITIALIZE/CLUSTER_SIZE=2/MAXIMUM_FILES=300/NOHIGHWATER DUA2: SCRATCH
```

**A tape.** Given a tape drive (`MUA0:` to `MUA3:`), `INITIALIZE`
writes a new ANSI labeled volume over the reel in it, as VMS 7.1 writes
one: a VOL1 label with the volume's label, a VOL2 label with its owner
and protection when `/PROTECTION` gives it one, and the empty file that
VMS puts on every volume it initializes. A tape's label is at most six
characters (`%INIT-F-MTLBLLONG`). `INITIALIZE` leaves the tape rewound
and not mounted, and displays nothing:

```text
$ INITIALIZE MUA0: SCR001
$ MOUNT MUA0: SCR001
%MOUNT-I-MOUNTED, SCR001 mounted on _GOVAX$MUA0:
```

`INITIALIZE` reads the volume on the reel first. A blank reel, or one
that holds no labels, can always be written over. A labeled volume is
checked in this order:

- A VOL1 accessibility character requires `/OVERRIDE=ACCESSIBILITY`
  (`%INIT-F-FILACCERR`), whatever your privileges. The character `1`,
  which `INITIALIZE` writes on a protected volume, requires none.
- A protected volume requires that you own it, that its protection
  gives you write access, or `VOLPRO` (`%INIT-F-NOBYPASS`).
- A volume whose first file hasn't expired requires
  `/OVERRIDE=EXPIRATION` (`%INIT-F-FILNOTEXP`).

With both overrides, `INITIALIZE` doesn't read the volume first; the
overrides themselves require `VOLPRO` or the volume's ownership. A reel
without its write ring is `%INIT-F-WRITLCK`, and a volume that is
mounted `%SYSTEM-F-DEVMOUNT`.

`/PROTECTION` and `/OWNER_UIC` (your UIC by default) go in the VOL2
label, which records only the group's and the world's read and write
access; write access gives both. The system and the owner always have
all access, and every category has execute and delete. A category that
`/PROTECTION` omits takes its access from your default protection.
`/OWNER_UIC` without `/PROTECTION` writes no VOL2. A protected volume's
VOL1 also carries `DECFILE11A` as its implementation identifier and the
accessibility character `1`, so that another vendor's system leaves it
alone. `/INTERCHANGE` writes no VOL2, for such a system.
`/LABEL=(OWNER_IDENTIFIER:"id",VOLUME_ACCESSIBILITY:"c")` sets VOL1's
owner identifier (up to 14 characters) and accessibility character.
`/ERASE` erases the reel first, and `/DENSITY` is accepted as for
`MOUNT/FOREIGN`.

#### MOUNT and DISMOUNT

```text
MOUNT [/SYSTEM | /GROUP | /SHARE | /NOSHARE] [/NOWRITE] [/[NO]QUOTA] [/NOLOG]
      [/[NO]ASSIST] [/COMMENT="text"] [/NOMESSAGE]
      [/OVERRIDE=(keyword[,...])] [/OWNER_UIC=uic] [/PROTECTION=(code)]
      [/CONTAINER="container"] [/[NO]UNLOAD] [/PROCESSOR=keyword]
      [/FOREIGN] [/BLOCKSIZE=n] [/RECORDSIZE=n] [/DENSITY=density]
      [/[NO]HDR3] device [label] [logical-name]
DISMOUNT [/ABORT] [/[NO]UNLOAD] [/OVERRIDE=CHECKS] device
```

`MOUNT` mounts the volume in a disk drive: the container an operator
attached ([Containers in drives](#containers-in-drives)), or the one
`/CONTAINER` names, which `MOUNT` puts in the drive for this mount
alone. For a RAM disk (`MDA0:`), the label names the volume that the
first mount creates ([RAM disks](#ram-disks)). In a tape drive,
`MOUNT` mounts the ANSI labeled volume on the reel (see **Labeled
tapes**, below), and `MOUNT/FOREIGN` mounts the reel for a program to
read and write block by block (see **Tapes mounted foreign**).
`MOUNT/FOREIGN` of a disk mounts its pack for an image restore (see
**Disks mounted foreign**).

As on VMS, `MOUNT` and `DISMOUNT` are programs, `SYS$SYSTEM:VMOUNT.EXE`
and `SYS$SYSTEM:DISMOUNT.EXE`, which call the system services `$MOUNT`
and `$DISMOU`. The services make every check and write every message,
and the command exits with the service's status, so a program that
calls them itself is held to the same rules (see [Mounting a volume
from a program](#mounting-a-volume-from-a-program)). A failure's
`$STATUS` has the bit set that says its message has been shown
(`%X10720024` for `%MOUNT-F-NOPRIV`). The commands need no privilege of
their own.

The second parameter is the volume's label. `MOUNT` reads the label
from the volume and refuses one that differs, as VMS does:

```text
$ MOUNT/CONTAINER="project.dsk" DUA1: PROJ
%MOUNT-F-INCVOLLABEL, incorrect volume label
-MOUNT-I-VOLIDENT, label = 'PROJECT     ', owner = '            ', format = 'DECFILE11B  '
```

DCL converts a label that isn't quoted to uppercase, and trailing blanks
are ignored. If you omit the label at the terminal, `MOUNT` prompts for
it (`_Label:`); in a command procedure, it is required. With
`/CONTAINER`, the label is optional, and with
`/OVERRIDE=IDENTIFICATION`, which is allowed only for a private volume
(as on VMS), it is ignored. The third parameter is a logical name for
the volume, defined beside `DISK$label` in the same table.

If you specify a controller without a unit number, as in `MOUNT
DUA/CONTAINER="file" PROJECT`, `MOUNT` selects the first unit on that
controller that has nothing mounted on it. The `%MOUNT-I-MOUNTED`
message shows which unit was selected.

**An empty drive.** A drive with no container is empty, as a drive
with no pack is on VMS. `MOUNT/NOASSIST` of an empty drive fails with
`%MOUNT-F-MEDOFL`. With `/ASSIST`, the default, `MOUNT` asks the
operators enabled for DISKS (`REPLY/ENABLE=DISKS`) for the volume and
waits:

```text
%MOUNT-I-OPRQST, Please mount volume PROJECT in device _GOVAX$DUA3:
```

An operator answers by attaching a container (`CONTAINER ATTACH`), and
the mount goes on, or with `REPLY/ABORT=n` (`%MOUNT-F-OPRQSTABO`), or
`REPLY/TO=n` with a text to substitute another drive or volume, as on
VMS. Ctrl/Y ends the wait. With no operator enabled, an interactive
`MOUNT` says `%MOUNT-I-NOOPR, no operator available to service request`
and waits for the drive to change; in a batch job, it fails with
`%MOUNT-F-BATCHNOOPR`. On a single-user govax, the console is the only
terminal, so a request it makes itself can't be answered there: `MOUNT`
shows the request and `NOOPR`, then fails as with `/NOASSIST`, unless
the vault holds the volume (see **The vault** in
[Files on a tape](#files-on-a-tape)). `/ASSIST` also asks for help
with a wrong label and a drive another job has allocated. An empty tape
drive is different: `MOUNT/FOREIGN` waits for a reel without asking
the operators (see **Tapes mounted foreign**, below).

**Who may mount.** A new mount needs read or control access to the
drive, under its security profile: by default owner [SYSTEM] and
`(S:RWPL,O:RWPL,G:R,W)`, as on VMS, so a user outside the system group
without `SYSPRV` is refused `%MOUNT-F-NOPRIV` until the system manager
opens the drive (`SET SECURITY/CLASS=DEVICE`). Mounting a volume that
another job mounted `/SHARE`, and a RAM disk of your own, need no
access. `/CONTAINER` requires `OPER` and is subject to the container
rules ([Containers in drives](#containers-in-drives)). A mount that
would ask the operators for help (`/ASSIST`) needs `TMPMBX` or
`PRMMBX`, for the mailbox the reply comes back to; without either, it
fails with `%MOUNT-F-NOPRIV` and asks no one.

`/OWNER_UIC` and `/PROTECTION` give the volume an owner and a
protection for this mount, in place of the ones its home block
records; the files' checks use them until the volume is dismounted. A
category that `/PROTECTION` leaves out gets no access. For a private
volume they need no privilege, as VMS 7.1 allowed; for a shared, group,
or system volume they need `VOLPRO` or the volume's ownership. The
other `/OVERRIDE` keywords than `IDENTIFICATION` (`ACCESSIBILITY`,
`EXPIRATION`, `LOCK`, `SECURITY`, `SHADOW_MEMBERSHIP`, and the rest)
change nothing on govax's disks, but those VMS checks for `VOLPRO` or
the volume's ownership still ask for it. `/COMMENT` adds a line to an
operator's request, and `/NOMESSAGE` keeps the request's messages from
your terminal.

A container file that can't be opened is `MOUNT`'s `OPENIN`, with
RMS's condition under it, and a file that holds no volume is
`%MOUNT-F-BADHOMBLK`, the message VMS gives for a disk whose home block
is bad:

```text
$ MOUNT/CONTAINER="nosuch.dsk" DUA2:
%MOUNT-F-OPENIN, error opening "nosuch.dsk" as input
-RMS-E-FNF, file not found
$ MOUNT/CONTAINER="notes.txt" DUA2:
%MOUNT-F-BADHOMBLK, bad home block encountered on volume
```

A name that isn't a device name is `%MOUNT-F-IVDEVNAM`, and a RAM disk
unit that hasn't been defined is `%MOUNT-F-NOSUCHDEV`. `DISMOUNT` of a
device that doesn't exist is `%SYSTEM-W-NOSUCHDEV`, and of a device
with nothing mounted, `%SYSTEM-F-DEVNOTMOUNT`.

`DISMOUNT` unloads a removable disk, as VMS does: a container the
size of a diskette or a removable pack (an RX33, RX50, RL02, RK07, or
RA60, for example) is taken out of its drive, and the drive answers
`INITIALIZE` and `MOUNT` with `%INIT-F-MEDOFL` or `%MOUNT-F-MEDOFL`
until a container is attached again (SYSMAN's `CONTAINER ATTACH`).
`DISMOUNT/NOUNLOAD`, or a mount made with `/NOUNLOAD`, leaves it in the
drive, so that `MOUNT` can mount the volume again:

```text
$ DISMOUNT DUA2:
$ MOUNT/NOASSIST DUA2: SCR191
%MOUNT-F-MEDOFL, medium is offline
```

A fixed disk, such as an RD53 or RA81, stays in its drive either way.
A container that `MOUNT/CONTAINER` attached is always taken out.

`/PROCESSOR` selects a disk volume's ancillary control process (ACP)
on VMS. govax has no ACPs, so `/PROCESSOR` requires `OPER` and has no
other effect.

**Tapes mounted foreign.** `MOUNT/FOREIGN` mounts the reel in a tape
drive (`MUA0:` to `MUA3:`) for a program to read and write block by
block, with the `$QIO` functions of the magnetic tape driver. A foreign
tape holds no files that VMS reads, so `DIRECTORY` and `COPY` can't use
it. `SET MAGTAPE` positions it from DCL (see **SET MAGTAPE**, below). A
foreign mount of a labeled tape keeps the volume's label as its
name.

```text
$ MOUNT/FOREIGN MUA0: SCRTCH
%MOUNT-I-MOUNTED, SCRTCH mounted on _GOVAX$MUA0:
$ SHOW DEVICE MUA0:

Device                  Device           Error    Volume         Free  Trans Mnt
 Name                   Status           Count     Label        Blocks Count Cnt
GOVAX$MUA0:             Mounted alloc        0     SCRTCH            0     1   1
                        foreign
$ SHOW LOGICAL TAPE$
   "TAPE$" = "GOVAX$MUA0:" (LNM$JOB_80000100)
```

The following rules apply to a foreign tape, as they did on VMS 7.1:

- The label is optional. `MOUNT` doesn't read a label from the tape. It
  keeps the label that you specify as the name of the volume, which
  `SHOW DEVICE` and `F$GETDVI(...,"VOLNAM")` report.
- `MOUNT` rewinds the tape. The mount is always private: `MOUNT`
  allocates the drive to your job, and `DISMOUNT` deallocates it.
  `/SYSTEM`, `/GROUP`, and `/SHARE` are `%MOUNT-F-ILLOPT`, and `/QUOTA`
  and `/PROCESSOR` conflict with `/FOREIGN`. To another job, the tape is
  not mounted, so its `DISMOUNT` fails with `%SYSTEM-F-DEVNOTMOUNT`,
  regardless of its privileges.
- `MOUNT` defines a logical name for the drive in the job table: the
  third parameter, or `TAPE$` if you omit it. `DISMOUNT` deletes it.
- `/BLOCKSIZE=n` sets the default buffer size of the drive, 512 without
  it. A value over 65534 is `%MOUNT-F-SZTOOBIG`. `/DENSITY` accepts
  `DEFAULT`, 800, 1600, and 6250. A TU81 records only at 6250 bits per
  inch, so the drive reports 6250 after the mount regardless of the
  density that you specify.
- A reel without its write ring (`CONTAINER ATTACH/NOWRITE`) is
  mounted read-only, with `%MOUNT-I-WRITELOCK`. A tape mounted
  `/NOWRITE` can't be written either.
- While the tape is mounted, a program can use the driver's logical
  I/O functions without the `LOG_IO` privilege. A process without
  `LOG_IO` or `PHY_IO` needs logical (L) access to the drive, which the
  drive's protection grants. The physical I/O functions require
  `PHY_IO`, or `LOG_IO` on a foreign tape.
- `DISMOUNT` unloads the reel, which leaves the drive empty.
  `DISMOUNT/NOUNLOAD`, or a mount made with `/NOUNLOAD`, rewinds the
  reel and leaves it in the drive. The container stays attached either
  way.
- `MOUNT/FOREIGN` of an empty tape drive waits for a reel, as VMS's
  does. It asks no operator and displays nothing. When an operator
  attaches a reel (`CONTAINER ATTACH`), the mount continues. Ctrl/Y
  gives the wait up, and leaves `$STATUS` as it was. With `/NOASSIST`,
  and at the console of a single-user govax, where nothing can attach a
  reel while `MOUNT` waits, the mount fails at once with
  `%MOUNT-F-MEDOFL`, unless the vault holds the reel.

**Disks mounted foreign.** `MOUNT/FOREIGN` of a disk drive mounts the
pack in it as blocks, not as a Files-11 volume, for `BACKUP/IMAGE` to
restore a volume onto (see [BACKUP](#backup)). `MOUNT` asks for no
label. It names the mount with the label you give, or else the label
in the pack's home block, if it has one:

```text
$ MOUNT/FOREIGN DUA3:
%MOUNT-I-MOUNTED, OTHER mounted on _GOVAX$DUA3:
```

Nothing reaches the pack's files while it is mounted foreign:
`DIRECTORY DUA3:` fails with `-RMS-E-DNR`. The mount is private, as a
foreign tape's is, and `SHOW DEVICE` displays `foreign` under it.
`/NOWRITE`, or a container attached `/NOWRITE`, makes the pack
read-only. `DISMOUNT` ends the mount and leaves the container in the
drive, unless `MOUNT/CONTAINER` put it there, in which case it goes
with the mount. A RAM disk can't be mounted foreign
(`%MOUNT-F-ILLOPT`).

**Labeled tapes.** Without `/FOREIGN`, `MOUNT` mounts the ANSI
labeled volume on the reel, which `INITIALIZE` wrote, here or on VMS.
It reads the labels at the start of the reel; a reel without a VOL1
label, blank or not, is `%MOUNT-F-NOTLABELMT`. Then it checks the
volume, as VMS 7.1 did:

- The label that you give must be the volume's
  (`%MOUNT-F-INCVOLLABEL`), unless you give
  `/OVERRIDE=IDENTIFICATION`, which needs no label.
- A VOL1 accessibility character requires `/OVERRIDE=ACCESSIBILITY`
  (`%MOUNT-F-FILACCERR`), which needs no privilege; the volume is then
  open to everyone. The character `1`, which `INITIALIZE` writes on a
  protected volume, requires no override. `MOUNT` never checks the
  owner identifier, so `/OVERRIDE=OWNER_IDENTIFIER` changes nothing.
- A protected volume requires read access by its owner and protection,
  unless you own it or hold `VOLPRO` (`%MOUNT-F-NOPRIV`). Without write
  access, `MOUNT` mounts it read-only (`%MOUNT-I-WRITELOCK`).
- `/OVERRIDE=EXPIRATION`, `/OWNER_UIC`, and `/PROTECTION` require
  `VOLPRO` or the volume's ownership (`%MOUNT-F-NOPRIV`).

```text
$ MOUNT MUA0: SCR001
%MOUNT-I-MOUNTED, SCR001 mounted on _GOVAX$MUA0:
$ SHOW LOGICAL TAPE$*
(LNM$PROCESS_TABLE)
(LNM$JOB_80000100)
  "TAPE$SCR001" = "GOVAX$MUA0:"
(LNM$GROUP_000001)
(LNM$SYSTEM_TABLE)
```

A labeled tape, like a foreign one, is always private: `MOUNT`
allocates the drive to your job, `/SYSTEM`, `/GROUP`, `/SHARE`, and
`/QUOTA` are `%MOUNT-F-ILLOPT`, and `DISMOUNT` deallocates the drive and
unloads the reel unless you give `/NOUNLOAD`. The logical name is the
third parameter, or `TAPE$label`. While the volume is mounted, the
drive's owner is the volume's owner and its protection the volume's
(all access to everyone for a volume without one), unless `/OWNER_UIC`
and `/PROTECTION` give others. The mount's other qualifiers:

- `/BLOCKSIZE=n` is the block size of the files written, 2048 bytes
  without it, at least 18 (`%MOUNT-F-ILLANSIBS`) and at most 65,535.
- `/RECORDSIZE=n` is the record size of the files written, no larger
  than the block.
- `/NOHDR3` leaves out the HDR3 and HDR4 labels, for a system that
  doesn't accept them; a file's name is then cut to 17 characters on
  the tape.
- `/NOWRITE` mounts the volume read-only (`wrtlck` in `SHOW DEVICE`).

A program reaches the files on a labeled tape through the magnetic
tape ACP's `$QIO` functions, as on VMS: `IO$_CREATE`, `IO$_ACCESS`
(by name, wildcards, or file ID), `IO$_DEACCESS`, `IO$_MODIFY`,
`IO$_READVBLK` and `IO$_WRITEVBLK` of a file's blocks, and
`IO$_ACPCONTROL`'s positioning functions. The DCL commands, the DCL
file I/O commands, and RMS also read and write the files on a labeled
tape (see [Files on a tape](#files-on-a-tape)). The `VAX-VMS-INTERNALS.md`
tutorial describes the labels and the ACP.

`SHOW DEVICE/FULL` of a tape drive displays its density, its format,
and the volume status that the driver reports (beginning-of-tape,
end-of-file, end-of-tape, position lost, and write-locked). The
`VAX-VMS-INTERNALS.md` tutorial describes the driver's functions.

**Disk quotas.** A volume mounted for writing that has a quota file
has its quotas on, with or without `/QUOTA`. `/NOQUOTA` leaves them off
until the next MOUNT, and `/QUOTA` on a volume without a quota file
warns `%MOUNT-W-QUOTAFNF, quota file not found on volume` (see [Disk
quotas](#disk-quotas)).

**Kinds of volume.** As on VMS, a volume is mounted in one of four ways,
which decide who can use it and where its logical name goes:

| Kind | Qualifier | Privilege | Who can use it | `DISK$label` is defined in |
| --- | --- | --- | --- | --- |
| System | `/SYSTEM` | `SYSNAM` | Every process | The system table |
| Group | `/GROUP` | `GRPNAM` | Every process | The group table |
| Shared | `/SHARE` | None | Every process | The job table of each job that mounts it |
| Private | none, or `/NOSHARE` | None | The job that mounted it | The job table |

On a multiuser system, a `MOUNT` without a qualifier mounts a private
volume. In a single-user session, it mounts a system volume, which
requires `SYSNAM`, and `/NOSHARE` mounts a private volume. You can
specify only one of `/SYSTEM`, `/GROUP`, and `/SHARE`. The volumes that
govax mounts itself (the system volume and the volumes of the startup
procedure) are system volumes.

A private volume belongs to your job: your process and its
subprocesses. `MOUNT` allocates its device to the job, and other jobs
can't use the volume. A file on it is "device not ready" (`RMS$_DNR`)
to them unless they hold the `SHARE` privilege, and their `MOUNT` of the
device fails with `%MOUNT-F-DEVALLOC`. A volume of any other kind can be
used by every process that the protection of the volume's files allows,
whether or not that process's job mounted it. The logical name only
makes the volume easier to name.

**Labels.** As on VMS, the label of a volume must be unique among the
volumes that are not private: the system volumes, the group volumes,
and the shared volumes. `MOUNT/SYSTEM` and `MOUNT/GROUP` refuse a
volume whose label one of them already has. A volume that is marked for
dismount keeps its label until its last file is closed. Two group
volumes can have the same label only if they belong to different UIC
groups:

```text
$ MOUNT/SYSTEM DUA3: PROJECT
%MOUNT-F-VOLALRMNT, another volume of same label already mounted
```

`MOUNT/SHARE` finds a mounted volume by its label. If a system, group,
or shared volume with the label is already mounted, `MOUNT/SHARE`
mounts that volume again for your job, whatever device you specify. The
message names the device that the volume is on, and the device that you
specified stays as it was:

```text
$ MOUNT/SHARE DUA2: PROJECT
%MOUNT-I-MOUNTED, PROJECT mounted on _GOVAX$DUA2:
$ MOUNT/SHARE DUA3: PROJECT
%MOUNT-I-MOUNTED, PROJECT mounted on _GOVAX$DUA2:
```

A private volume can have any label. To use a copy of a volume while
the original is mounted, mount the copy privately, with `/NOSHARE` or
`/OVERRIDE=IDENTIFICATION`.

**Mounting a volume again.** `MOUNT/SHARE` of a device that already has
a shared, group, or system volume adds a mount for your job, and the
other qualifiers are ignored. If you specify the second parameter, it
must be the label of the volume (`%MOUNT-F-DEVMOUNT` otherwise). Every mount is counted: the
`Mnt Cnt` column of `SHOW DEVICES` is the number of mounts that the
volume has, and the volume remains mounted until the last one is
dismounted. Your job can mount a volume more than once, and each mount
needs its own `DISMOUNT`. Any other `MOUNT` of a device that has a
volume mounted fails with `%MOUNT-F-DEVMOUNT`.

**Dismounting.** `DISMOUNT` writes any pending changes to the container
and removes one mount of the volume:

- If your job has mounted the volume, `DISMOUNT` removes one of your
  job's mounts, and requires no privilege. When your job's last mount
  goes, so does the `DISK$label` name in your job table. When a private
  volume is dismounted, its device is deallocated.
- Otherwise, `DISMOUNT` of a system volume removes the `/SYSTEM` mount
  and requires `SYSNAM` (`%SYSTEM-F-NOSYSNAM`). `DISMOUNT` of a group
  volume removes the `/GROUP` mount and requires `GRPNAM`
  (`%SYSTEM-F-NOGRPNAM`), or `SYSNAM` (`%SYSTEM-F-NOSYSNAM`) for a
  volume of another group.
- A shared volume that your job hasn't mounted can't be dismounted, and
  neither can another job's private volume if you hold `SHARE`:

  ```text
  %DISM-W-CANNOTDMT, MDA2: cannot be dismounted
  %SYSTEM-F-DEVNOTMOUNT, device is not mounted
  ```

- Another job's private volume, without `SHARE`, is
  `%SYSTEM-W-DEVALLOC`.

`DISMOUNT/ABORT` removes every mount of the volume at once. A system
volume requires `SYSNAM` and a group volume `GRPNAM`, even if your job
has also mounted it. A private volume requires a mount by your job.
Another job's shared volume requires `VOLPRO` or that you own the
volume (`%SYSTEM-F-NOVOLPRO`).

Open files stop only a `DISMOUNT` that would end the volume. Removing
one of several mounts doesn't require any files to be closed. A volume
with files open, or an image installed from it, isn't dismounted:

```text
$ DISMOUNT DUA2:
%DISM-W-CANNOTDMT, DUA2: cannot be dismounted
%DISM-W-USERFILES, 1 user file open on volume
```

`/OVERRIDE=CHECKS` marks such a volume for dismount instead:

```text
$ DISMOUNT/OVERRIDE=CHECKS DUA2:
%DISM-I-USERFILES, 1 user file open on volume
%DISM-I-MARKEDDMT, DUA2: has been marked for dismount
```

A volume marked for dismount has no mounts left, and its logical names
are gone, but the files that were open stay open, to be read, written,
and closed. No one can open another file on it (`RMS-E-DNR`) or mount
it (`%MOUNT-F-DEVMOUNT`), though a directory of it still lists its
files. `SHOW DEVICES` shows it as `Mounted dismount`, `SHOW
DEVICE/FULL` says "volume is marked for dismount", and `SHOW
DEVICE/FILES` lists the files still open, with the process that has
each. When the last file is closed, the volume is dismounted, as
`DISMOUNT` would have done it.

The system volume can't be dismounted, marked or not:

```text
$ DISMOUNT DUA0:
%DISM-W-CANNOTDMT, DUA0: cannot be dismounted
%DISM-W-SYSDEV, The system device cannot be dismounted
```

**The end of a job.** When a job ends (at `LOGOUT`, or when a batch job
finishes), each of its mounts is dismounted, and the volumes that have
no other mounts are dismounted with them. A private volume of a
subprocess isn't dismounted when the subprocess ends. The volume and
its device pass to the process that created the subprocess, and its
`DISMOUNT` deallocates the device. When govax exits, every volume is
dismounted.

In the following example, two users in the same group, ALICE and BOB,
share a RAM disk. ALICE defines two RAM disks of her own and mounts one
privately and the other shared:

```text
$ DEFINE/DEVICE MDA /MAXBLOCK=2000
%GOVAX-I-RAMDISK, _MDA1: defined, 2000 blocks
$ MOUNT MDA1: NOTES
%MOUNT-I-MOUNTED, NOTES mounted on _GOVAX$MDA1:
$ DEFINE/DEVICE MDA /MAXBLOCK=2000
%GOVAX-I-RAMDISK, _MDA2: defined, 2000 blocks
$ MOUNT/SHARE MDA2: PROJECT
%MOUNT-I-MOUNTED, PROJECT mounted on _GOVAX$MDA2:
$ SHOW DEVICES MD

Device                  Device           Error    Volume         Free  Trans Mnt
 Name                   Status           Count     Label        Blocks Count Cnt
GOVAX$MDA0:             Mounted              0  SCRATCH           3969     1   1
GOVAX$MDA1:             Mounted alloc        0  NOTES             1969     1   1
GOVAX$MDA2:             Mounted              0  PROJECT           1968     1   1
```

BOB can't reach the private volume, but he can mount the shared one:

```text
$ DIRECTORY MDA1:[000000]
%DIRECT-E-OPENIN, error opening MDA1:[000000]*.*;* as input
-RMS-E-DNR, device not ready, not mounted, or unavailable
$ MOUNT/SHARE MDA1:
%MOUNT-F-DEVALLOC, device already allocated to another user
$ MOUNT/SHARE MDA2: PROJECT
%MOUNT-I-MOUNTED, PROJECT mounted on _GOVAX$MDA2:
$ SHOW DEVICES MDA2

Device                  Device           Error    Volume         Free  Trans Mnt
 Name                   Status           Count     Label        Blocks Count Cnt
GOVAX$MDA2:             Mounted              0  PROJECT           1968     1   2
$ SHOW LOGICAL DISK$*

(LNM$PROCESS_TABLE)

(LNM$JOB_80000300)

  "DISK$PROJECT" = "_MDA2:"

(LNM$GROUP_000200)

(LNM$SYSTEM_TABLE)

  "DISK$SCRATCH" = "_MDA0:"
$ DISMOUNT MDA0:
%SYSTEM-F-NOSYSNAM, operation requires SYSNAM privilege
```

When ALICE dismounts `MDA2:`, the volume remains mounted for BOB, with a
mount count of 1.

#### Files on a tape

When a labeled tape is mounted, you can use its files with the DCL
commands, the DCL file I/O commands, and the RMS services, as on VMS
7.1. A program in MACRO, FORTRAN, or PL/I uses the same calls that it
uses for a sequential file on a disk. [Using tapes](USING-TAPES.md)
shows the tasks with examples. A tape has no directories: VMS shows its
files in the directory `[]`, and ignores any other directory in a file
specification for a new file.

A tape is read and written in order, so a file on a tape differs from a
file on a disk in the following ways:

- A new file is written after the last file on the tape.
- Writing on a tape ends the volume at the point written. When you
  append to a file (with `APPEND`, `OPEN/APPEND`, or an RMS `$OPEN` for
  writing), the records go after the end of the file, and any files
  after it on the tape are lost.
- A file can't be deleted, renamed, or rewritten in place, and its
  protection can't be changed.
- A tape can hold two files with the same name and version.
- A search (`DIRECTORY`, `F$SEARCH`, or RMS `$SEARCH`) starts at the
  position of the tape, continues to the end of the volume, and wraps
  around to the beginning. The files are listed in that order, not in
  alphabetical order.

The following example writes a file on a tape and reads it back:

```text
$ INITIALIZE MUA0: SCR001
$ MOUNT MUA0: SCR001
%MOUNT-I-MOUNTED, SCR001 mounted on _GOVAX$MUA0:
$ COPY/LOG NOTES.TXT MUA0:
%COPY-S-COPIED, SYS$SYSROOT:[SYSMGR]NOTES.TXT;1 copied to MUA0:[]NOTES.TXT;1 (3 records)
$ TYPE MUA0:NOTES.TXT
first line
second line
third line
$ OPEN/WRITE OUT MUA0:LOG.TXT
$ WRITE OUT "written by DCL"
$ CLOSE OUT
$ DIRECTORY MUA0:

Directory MUA0:[]

NOTES.TXT;1         LOG.TXT;1

Total of 2 files.
$ DELETE MUA0:LOG.TXT;1
%DELETE-W-FILNOTDEL, error deleting MUA0:[]LOG.TXT;1
-RMS-F-IOP, operation invalid for file organization or device
```

The commands that use files accept a file on a tape as follows:

| Command | On a tape |
| --- | --- |
| `COPY` | Copies files to a tape from a disk or the host, and from a tape to a disk or the host |
| `DIRECTORY` | Lists the files, with its usual qualifiers. `/FULL` shows the dates and record attributes from the labels, and a file ID made of the sequence number, section number, and volume number of the file |
| `TYPE` | Types a file |
| `APPEND` | Appends to a file on a tape, or from one. The carriage control of the two files must match (`%APPEND-E-INCOMPAT`) |
| `CREATE` | Creates a text file after the last file on the tape |
| `OPEN`, `READ`, `WRITE`, `CLOSE` | Read and write a file. `OPEN/WRITE` creates a file with print carriage control in blocks of 512 bytes |
| `F$SEARCH`, `F$PARSE`, `F$FILE_ATTRIBUTES` | Work as on a disk. `F$FILE_ATTRIBUTES` returns 0 for the allocation and the end of file |

The commands that change a file in place refuse a file on a tape with
the messages that VMS 7.1 reported:

| Command | Message |
| --- | --- |
| `DELETE` | `%DELETE-W-FILNOTDEL`, with `-RMS-F-IOP` |
| `PURGE` | `%PURGE-W-FILNOTPUR`, with `-RMS-F-IOP`, for each older version |
| `RENAME` | `%RENAME-E-OPENIN`, with `-RMS-F-IOP` |
| `SET FILE/PROTECTION` | `%SET-E-PRONOTCHG` and `%SET-E-PROERR`, with `-LIB-F-INVFILSPE` |
| `SET SECURITY` | `%SET-F-WRITEERR`, with `-SYSTEM-W-NOSUCHFILE` |
| `CREATE/DIRECTORY` | `%CREATE-E-DIRNOTCRE`, with `-LIB-F-INVFILSPE` |

A program reaches a file on a tape through the RMS services for a
sequential file: `$CREATE`, `$OPEN`, `$CONNECT`, `$GET`, `$PUT`,
`$FIND`, `$REWIND`, `$DISPLAY`, `$CLOSE`, `$PARSE`, and `$SEARCH`, and,
for block I/O, `$READ` and `$WRITE`. Every record format is supported.
The following rules apply:

- A file on a tape is always sequential. `$CREATE` of a relative or
  indexed file returns `RMS$_DEV`.
- The block size of a new file is the block size of the mount
  (`MOUNT/BLOCKSIZE`, 2048 bytes by default), or the value of
  `FAB$W_BLS`, rounded up to an even number and at least 20. A record
  that can't fit in a block returns `RMS$_CRE` at `$CREATE`, or
  `RMS$_RSZ` at `$PUT`.
- The `FAB$V_POS` option creates the file at the position of the tape,
  and `FAB$V_RWO` at its beginning. Either one ends the volume there.
- `$UPDATE` and `$TRUNCATE` return `RMS$_CUR`. `$DELETE`, `$EXTEND`,
  `$ERASE`, `$RENAME`, and `$SPACE` return `RMS$_IOP`. `$FLUSH`
  succeeds and does nothing.
- `$NXTVOL` skips to the file's section on the next volume of a volume
  set (asking for it, as below), and returns `RMS$_EOF` in the last
  section. For a file being written, it ends the volume.

The FORTRAN and PL/I run-time libraries use these services, so a
FORTRAN `OPEN` or a PL/I `OPEN` of a file on a tape works as it does on
a disk, `ACCESS='APPEND'` and `ENVIRONMENT(APPEND)` included.

A *volume set* is several reels mounted as one, its volumes numbered
from 1: `MOUNT MUA1: RMS201,RMS202` names its labels in order, the
first in the drive. A file written past the end of a reel continues on
the next volume. The reel is ended and unloaded, and OPCOM asks the
operators enabled for the TAPES class to load the next one:

```text
%%%%%%%%%%%  OPCOM  21-DEC-2026 09:13:00.98  %%%%%%%%%%%
Request 1, from user SYSTEM on GOVAX
MOUNT relative volume 2 (RMS202) on _GOVAX$MUA1:
```

The operator loads the reel and answers with `REPLY/TO=1 "RMS202"`;
the program or command waits until then and goes on. A file read
across the set, and DIRECTORY, COPY, and TYPE of the set's files, ask
for each volume they need the same way, with `REMOUNT` for a volume
before the one loaded. The rules:

- The reel loaded must have the label asked for. A reel with another
  label, or a blank one, is unloaded, and the next request is for a
  new volume (`MOUNT new relative volume 2`): the operator answers
  with `REPLY/INITIALIZE_TAPE` or `REPLY/BLANK_TAPE` (which needs
  VOLPRO), the new label as the text. With
  `MOUNT/INITIALIZE=CONTINUATION`, a volume past the labels listed is
  labeled from the first (RMS203).
- `REPLY/ABORT` of a `REMOUNT` fails the operation (`RMS$_FND`,
  `SS$_ABORT`); of a `MOUNT`, it leaves the program waiting, asking
  nothing, until a reel is loaded.
- SHOW DEVICE names the volume now in the drive.
- At a single-user govax's terminal nobody can answer, so the operation
  fails at once, unless the drive has a stacker or the vault holds the
  volume.

A tape drive can have a *stacker*, like a DEC tape loader that loads
the next cartridge when the drive unloads one. You give a drive a
stacker when you attach its first reel, with `CONTAINER ATTACH/STEP` in
SYSMAN or `--attach-step DEV=FILE` on the command line. The reels form
a series. The name of each reel is the name of the reel before it,
with the last number in the file name increased by one, and the number
keeps its width: `WEEK_01.TAP`, `WEEK_02.TAP`, and so on.

When the drive unloads a reel, the stacker loads the next reel of the
series. `DISMOUNT`, `SET MAGTAPE/UNLOAD`, and a volume set's switch to
its next volume all unload the reel. The operators are told of each
reel that the stacker loads:

```text
$ MOUNT MUA0: WEEK1
%MOUNT-I-MOUNTED, WEEK1 mounted on _GOVAX$MUA0:
$ DISMOUNT MUA0:
%%%%%%%%%%%  OPCOM  22-DEC-2026 11:12:18.00  %%%%%%%%%%%
Message from user SYSTEM on GOVAX
Container "week_02.tap" loaded in _GOVAX$MUA0: by its stacker
```

When a volume set needs its next volume, the reel that the stacker
loaded is used, and nobody is asked for it. This works at a single-user
govax too. If the reel is blank, it is initialized with the label that
is asked for. If no label is asked for, the label is the first four
characters of the label of the volume before it, and the volume's
number in two digits: `SET1` is followed by `SET102`. A reel with
another label is unloaded, and the stacker loads the next. A save set
that continues on the next reel works the same way: BACKUP finds the
reel that the stacker loaded already in the drive, so it doesn't ask
you to load it. BACKUP still checks the reel's label, and for a blank
reel asks whether to overwrite it.

A stacker loads reels only in order, as a DEC loader in sequential
mode does. It can't load a volume before the one in the drive, and it
never initializes a blank reel for reading. The operators are asked in
the following cases, as for a drive without a stacker:

- A command needs an earlier volume of the set (a `REMOUNT` request).
  For example, after a file is written across two reels, `DIRECTORY`
  searches the set from its first volume.
- A file is read across the set, and the stacker loads a blank reel.

At a single-user govax nobody can answer, so the command fails with
`-RMS-E-FND` and `-SYSTEM-F-ABORT`. Each later command asks for the
volume again. To read the set from its start, dismount it, detach the
reel, and attach the first reel of the series again.

Without `/CREATE` (or with `--attach-step` rather than
`--attach-step-create`), the series ends at the first file that
doesn't exist. The drive stays empty, and the operators are told. With
`/CREATE`, each missing file is created as a blank reel, up to 99 in
one series. After the 99th, the series ends as if the next file didn't
exist, and the operators are told why. To go on, attach the next reel
with `/STEP/CREATE` again. `CONTAINER
DETACH` takes the reel out of the drive and ends the series. `CONTAINER
SHOW` adds `stepping` to the status of a drive with a stacker.

**The vault.** The vault is govax's automated operator for tapes: a
host directory that holds each user's reels, named for their labels,
and loads them for the requests that name them. It is on when the
configuration key `vax.vault.path` or the command line's `--vault`
names its directory ([The vault](#the-vault) lists its keys). When
MOUNT, BACKUP, or a volume set asks for a reel by its label, the vault
loads the user's reel of that label in the drive, or creates it for a
save or a write, and answers the request, about a second after it is
made. The operators are told in a message from the user VAULT
(`VAULT loaded reel DATA01 of user SYSTEM in _GOVAX$MUA0:`), and a
request's answer comes from the operator `_GOVAX$VAULT:`. DISMOUNT
returns the reel to the vault. A disk in the vault answers MOUNT's
request for a volume on an empty disk drive. When the vault can't
serve a request, it tells the operators why and leaves the request to
a person who could answer it, or aborts it when there is none
(`vax.vault.fallback`). The vault works at a single-user govax too, and
in batch jobs, so a save set can continue across reels with no one
there. The VAULT command (below) lists, creates, and deletes your
reels. [The vault](USING-TAPES.md#9-the-vault) in the tapes manual
describes it with examples, and `SYS$EXAMPLES:VAULT_BACKUP.COM` is a
nightly backup procedure that uses it.

#### SET MAGTAPE

`SET MAGTAPE device` positions a tape that is mounted foreign, writes
tape marks on it, rewinds it, or unloads it. Each qualifier issues one
function of the magtape driver, as a program's `$QIO` would, and the
command behaves as SET MAGTAPE on VMS 7.1:

| Qualifier | Effect |
| --- | --- |
| `/SKIP=FILES:n` | Skips n files, forward or (n negative) backward, and stops just past a tape mark, at the start of a file |
| `/SKIP=BLOCK:n`, `/SKIP=RECORD:n` | Skips n blocks, forward or backward. A tape mark stops the skip just past it |
| `/SKIP=END_OF_TAPE` | Moves to the end of the volume, between the two tape marks that end it |
| `/END_OF_FILE` | Writes two tape marks, which end the volume, and leaves the tape between them |
| `/REWIND` | Rewinds the tape |
| `/UNLOAD` | Rewinds the tape and takes the reel out of the drive. The tape stays mounted until `DISMOUNT` |
| `/RETENSION` | With `/REWIND` or `/UNLOAD`: a TU81 can't retension a tape, so `%SET-I-NORETENSION` is reported |
| `/DENSITY=n` | Sets the characteristics of the drive with 800, 1600, or 6250 bits per inch |
| `/[NO]LOGSOFT`, `/MEDIA_FORMAT=[NO]COMPACTION` | Set the characteristics of the drive, which a TU81 doesn't change |
| `/LOG` | Reports each function that is done |

A count is from -32768 to 32767. The functions are done in the order
of the table, whatever the order of the qualifiers. A function that
fails ends the command with `%SET-E-NOTSET` and the status of the
driver: `ENDOFFILE` for a skip of blocks that meets a tape mark,
`ENDOFVOLUME` for a skip of files that meets the end of the volume. A
backward skip that reaches the beginning of the tape stops there and
succeeds. For example, on a tape with three files:

```text
$ MOUNT/FOREIGN MUA0:
%MOUNT-I-MOUNTED,  mounted on _GOVAX$MUA0:
$ SET MAGTAPE MUA0:/SKIP=FILES:2/LOG
%SET-I-DEVSET2, MUA0: set to /SKIP_FILES = 2
$ SET MAGTAPE MUA0:/SKIP=FILES:-1/LOG
%SET-I-DEVSET2, MUA0: set to /SKIP_FILES = -1
$ SET MAGTAPE MUA0:/SKIP=BLOCK:5
%SET-E-NOTSET, error modifying MUA0:
-SYSTEM-W-ENDOFFILE, end of file
$ SET MAGTAPE MUA0:/REWIND/LOG
%SET-I-DEVSET1, MUA0: set to /REWIND
$ SET MAGTAPE MUA0:/UNLOAD
$ SET MAGTAPE MUA0:/REWIND
%SET-E-NOTSET, error modifying MUA0:
-SYSTEM-F-VOLINV, volume is not software enabled
$ DISMOUNT MUA0:
```

The skip of -1 just after a tape mark doesn't move the tape. The skip
of 5 blocks from the start of the third file meets its tape mark after
one. SET MAGTAPE refuses a device that isn't a tape drive
(`-CLI-E-IVDEVTYPE`), a drive with nothing mounted
(`-SYSTEM-F-DEVNOTMOUNT`), and a tape mounted with labels
(`-CLI-E-DEVNOTFOR`). `HELP SET MAGTAPE` describes each qualifier.

#### SET VOLUME

```text
SET VOLUME device[:][,...]
    /LABEL=label  /OWNER_UIC[=uic]  /PROTECTION=(code)  /FILE_PROTECTION=(code)
    /EXTENSION[=n]  /RETENTION=(min[,max])  /[NO]ERASE_ON_DELETE
    /[NO]HIGHWATER_MARKING  /USER_NAME[=name]  /WINDOWS[=n]  /ACCESSED[=n]
    /[NO]DATA_CHECK[=(keyword[,...])]  /[NO]MOUNT_VERIFICATION  /[NO]UNLOAD
    /[NO]SUBSYSTEM  /[NO]WRITETHROUGH  /REBUILD[=FORCE]  /[NO]LOG
```

Changes a mounted volume. Most qualifiers change the volume's home
block, every copy of it, and the change remains at later mounts;
`/MOUNT_VERIFICATION`, `/UNLOAD`, `/SUBSYSTEM`, and `/WRITETHROUGH`
change only the present mount. You must own the volume or be in the
SYSTEM category (a system UIC or SYSPRV). VOLPRO, which lets you
change a volume's profile with `SET SECURITY/CLASS=VOLUME`, doesn't let
you use SET VOLUME. `/ACCESSED` also requires OPER, and `/SUBSYSTEM`
SECURITY. `HELP SET VOLUME` describes every qualifier.

```text
$ SET VOLUME/LABEL=WORK2/LOG DUA2:
%SET-I-MODIFIED, _DUA2: modified
$ SET VOLUME/LABEL=OTHER DUA3:
%SET-E-NOTMOD, DUA3: not modified
-SYSTEM-F-DEVNOTMOUNT, device is not mounted
```

What each qualifier changes:

- `/LABEL` changes the label that SHOW DEVICES and `F$GETDVI`'s `VOLNAM`
  display at once. The logical name `DISK$label` that MOUNT defined
  keeps the old label until the volume is mounted again, and that
  MOUNT must name the new label.
- `/OWNER_UIC` and `/PROTECTION` change the volume's profile ([Volume
  protection](#volume-protection)), in the home block and in
  `SECURITY.SYS`. They replace a mount's own `/OWNER_UIC` or
  `/PROTECTION` at once.
- `/EXTENSION` is the number of blocks a file grows by when RMS needs
  more space and the file sets no extension of its own.
- `/RETENTION=(min,max)` gives the volume's files expiration dates,
  which `DIRECTORY/FULL` shows as "Expires". A
  new file expires at its creation time plus the maximum, and a file
  written expires at the time it is closed plus the maximum. When a
  file is read on a volume mounted for writing, an expiration date
  sooner than the minimum from now moves to now plus the maximum.
  Without a maximum, it is twice the minimum or the minimum plus 7
  days, whichever is less. `/RETENTION=0` removes the periods, and
  files get no expiration dates. The selection qualifiers'
  `/EXPIRED` selects files by these dates.
- `/ERASE_ON_DELETE` erases every file's blocks when it is deleted, as
  DELETE/ERASE does for one file.
- `/HIGHWATER_MARKING` is recorded and displayed. govax always reads a
  block that a file hasn't written as zeros, so a file never reads
  another's old data, with or without it.
- `/FILE_PROTECTION`, `/USER_NAME`, `/WINDOWS`, `/ACCESSED`,
  `/DATA_CHECK`, and the mount's qualifiers are recorded and displayed
  (SHOW DEVICES/FULL, `F$GETDVI`). A new file's protection comes from
  your process ([File protection](#file-protection)), not from the
  volume's `/FILE_PROTECTION`, as on VMS. `/REBUILD` does nothing, since
  a govax volume never needs rebuilding.

A device with no volume, or a volume mounted `/NOWRITE`, isn't changed.
SET VOLUME with several devices tries each, and `$STATUS` is the
first one's. SET VOLUME with no qualifiers does nothing.

```text
$ SET VOLUME/RETENTION=(7-,30-) DUA2:
$ SHOW DEVICES/FULL DUA2:
   ...
    Min ret. period    7-00:00:00.00    Max ret. period          30-00:00:00.00
    Volume owner UIC         [200,1]    Vol Prot         S:RWCD,O:RWCD,G:RC,W:R
   ...
```

#### ALLOCATE and DEALLOCATE

```text
ALLOCATE [/GENERIC] [/NOLOG] device[,...] [logical-name]
DEALLOCATE device
DEALLOCATE/ALL
```

`ALLOCATE` reserves a device for your process. No other process can use
it or mount a volume on it until you deallocate it or your process
ends. `ALLOCATE` requires no privilege, but it does require read,
write, or control access to the device by its security profile (see
[SET SECURITY](#set-security-set-acl-set-file-and-set-protection)), so
an ordinary user can't allocate the console's terminal, an idle
terminal unit, or a printer (`%SYSTEM-F-NOPRIV`).

- A name without a unit number (`DUA`) selects the first free device
  whose name begins with it. With a list, each name is tried in turn,
  and the first device that can be allocated is allocated.
- `/GENERIC` treats the first parameter as a device type, such as
  `RD53`, and allocates the first free device of that type.
- The logical name, if you specify one, is defined in your process table
  in supervisor mode, with the device's full name (`_GOVAX$DUA2:`) as
  its value. It remains defined after `DEALLOCATE`.
- A device that another process has allocated can't be allocated
  (`%SYSTEM-W-DEVALLOC`), and neither can a device with a volume mounted
  (`%SYSTEM-F-DEVMOUNT`). Allocating a device that you have already
  allocated succeeds and reports it again.

`DEALLOCATE` releases a device, and `DEALLOCATE/ALL` releases every
device that your process has allocated. `DEALLOCATE` of a device that
isn't allocated is `%SYSTEM-W-DEVNOTALLOC`.

```text
$ ALLOCATE DUA2: WORK
%DCL-I-ALLOC, _GOVAX$DUA2: allocated
$ DEALLOCATE WORK
```

A plain `MOUNT` on a multiuser system allocates the device of the
private volume that it mounts, and `DISMOUNT` deallocates it. If you
allocated the device yourself before the `MOUNT`, it remains allocated
after the `DISMOUNT`.

#### SHOW DEVICES

```text
SHOW DEVICES [/FULL] [name]
```

Lists all devices, or only the devices whose names begin with `name`.
A name that ends in a unit number selects that device alone (`DUA1`
doesn't show `DUA10`). A logical name is translated first, so
`SHOW DEVICES TT` shows your own terminal. With `/FULL`, a terminal's
owner is the process logged in at it, and its owner UIC is that user's
UIC (`[SYSTEM]` again once the session ends). A printer's `/FULL` is what
`SHOW PRINTER` displays: its page width and length, and its
characteristics.

The `Device Status` column reports `Mounted` or `Online`, followed by
`alloc` when a process has allocated the device. `Trans Count` is 1 for
a mounted volume, plus 1 for each file open on it, and `Mnt Cnt` is the
number of mounts ([MOUNT and DISMOUNT](#mount-and-dismount)).

For a disk, `/FULL` adds the volume's mount status (`System`, `Group`,
or `Process`) and mount count, and the process that has the device
allocated, if any. A device that `MOUNT` allocated is reported as
"deallocate on dismount". If another job has allocated the device and
you don't hold the `SHARE` privilege, the display stops after the owner
lines with `%SYSTEM-W-DEVALLOC`.

#### SHOW QUOTA

```text
SHOW QUOTA [/DISK[=device]] [/USER=owner]
```

Displays an owner's disk quota on a volume: your own (your UIC's)
unless `/USER` names another owner, on your default device unless
`/DISK` names another. Another owner's entry requires read access to
the volume's quota file.

```text
$ SHOW QUOTA/DISK=DUA2:/USER=[200,1]
  User [200,1] has 0 blocks used, 100 available,
  of 100 authorized and permitted overdraft of 20 blocks on DUA2
```

A usage over the quota is shown as `n OVERDRAWN` in place of the blocks
available. A volume whose quotas are off is `%SYSTEM-F-QFNOTACT`, and an
owner with no entry `%SYSTEM-F-NODISKQUOTA`.

#### VAULT

```text
VAULT SHOW [label] [/USER=username | /ALL]
VAULT CREATE label [/LOG]
VAULT DELETE label [/LOG]
```

govax's own command, not a VMS command, for your reels and disks in
the vault (see **The vault** in [Files on a tape](#files-on-a-tape)).
Each acts on your own containers. You need no privilege for them, since
the vault, not you, owns the host files. With no vault, each fails with
`%GOVAX-E-NOVAULT, this system has no vault`.

- `VAULT SHOW` lists your reels and disks, or the one that the label
  names: each one's label, kind, size in bytes, when it was last
  written, and for a reel its first file (`(no files)` for an
  initialized reel with none, `(not labeled)` for a blank one). A
  container in a drive shows the drive. `/USER=username` lists another
  user's and `/ALL` everyone's; both require OPER, and they can't be
  used together.
- `VAULT CREATE label` creates a reel, its label 1 to 6 characters,
  and initializes it with the label, as INITIALIZE does, leaving it in
  no drive. A MOUNT of the label then has the vault load it. The reel
  counts toward `vax.vault.limit` (`%GOVAX-E-VAULTLIMIT`), and a reel
  of the label that exists already is `%GOVAX-E-VAULTEXISTS`. Every
  reel has the vault's capacity, `vax.vault.capacity`.
- `VAULT DELETE label` deletes your reel, or else your disk, of that
  label, and its host file. A container in a drive is not deleted
  (`%GOVAX-E-VAULTLOADED`): dismount it first. One that another govax
  session has is not deleted either (`%GOVAX-E-VAULTBUSY`).
- `/LOG` reports the reel created or deleted.

```text
$ VAULT CREATE WEEK02/LOG
%GOVAX-S-VAULTCREATED, reel WEEK02 created in the vault for user SYSTEM
$ VAULT SHOW
Vault of user SYSTEM

Label        Kind        Bytes  Last written       First file
DATA01       Reel         2864  22-DEC-2026 23:22  NOTES.TXT
WEEK02       Reel          456  22-DEC-2026 23:25  (no files)

Total of 2 reels and disks, 3320 bytes
```

#### DEFINE/DEVICE

```text
DEFINE/DEVICE [/NOLOG] MDc[u] [/MAXBLOCK=blocks] [/CLUSTER=n] [/VOLNAME=label]
```

Defines a pseudodevice and its characteristics (`/DEVCLASS`,
`/DEVTYPE`, `/DEVCHAR`, ...). STARTUP.COM uses this command to define
the terminal and the null device. A device name that begins with `MD`
creates a RAM disk ([RAM disks](#ram-disks)), which requires the
`CMKRNL` privilege, except for a user's own RAM disk on a multiuser
system. The console reports which unit was created unless you specify
`/NOLOG`.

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

These commands follow the VMS behavior exactly. The default table is
the process table, and the default access mode is supervisor. If a
command specifies more than one table qualifier, the last one counts:
`DEFINE/PROCESS/JOB` defines the name in the job table. The same is
true of the access mode qualifiers. The console process and its
subprocesses share the job table.

The job table has a quota, which is the `JTQUOTA` value of the account
(4096 bytes by default). Each name in the table uses part of the quota:
the length of the name and of its equivalence strings, plus a fixed
amount, rounded up to a multiple of 16 bytes. A typical name uses 64
bytes. When the quota does not have room for a new name, `DEFINE/JOB`
displays `%SYSTEM-F-EXLNMQUOTA`. `SHOW LOGICAL/FULL` displays the number
of bytes that remain, followed by the quota:

```text
(LNM$JOB_80000100)      [kernel]  [shareable]  [Quota=(3904,4096)]
                        [Protection=(RWCD,RWCD,,)]  [Owner=[SYSTEM]]
```

The size that govax charges for a name is an estimate, so the number of
bytes that remain can differ from the number on VMS.

A user-mode name in the process table is deleted when the next image
exits. This applies to an image that you `RUN` and to any command that
VMS implements as an image, such as `MACRO`, `LINK`, and `TYPE`, but
not to commands such as `DEFINE` or `SHOW TRANSLATION`.

Write access to a shareable table, including the system and group
tables, is controlled by the table's protection, which grants access to
the SYSTEM category. A process can also write to the system table with
`SYSNAM`, to the group table with `GRPNAM`, or to either with `SYSPRV`.
Without the necessary access, `DEFINE` and `DEASSIGN` display
`%SYSTEM-F-NOPRIV`. Without `SYSNAM`, `/EXECUTIVE_MODE` creates a
supervisor-mode name instead, with no message. `SHOW LOGICAL` skips a
table that you don't have read access to and displays
`%SYSTEM-W-IVLOGTAB`.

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

DCL symbols hold integers and strings. Section 7 describes them. If you
give both `/LOCAL` and `/GLOBAL`, the last one counts. `DELETE/SYMBOL/ALL`
takes no name: with one, it is refused with `%DCL-W-MAXPARM`, and no
symbol is deleted.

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

Local symbols are listed first, followed by global symbols.

### 6.5 Program development

Each of these commands is described fully in a separate section:

| Command | Section |
| --- | --- |
| `FORTRAN source[,...] [qualifiers]` | [FORTRAN](#fortran), below |
| `PLI source[,...] [qualifiers]` | [PL/I](#pli), below |
| `MESSAGE source[,...] [qualifiers]` | [MESSAGE](#message), below |
| `MACRO source [qualifiers]` | [8. Programming in MACRO-32](#8-programming-in-macro-32), and the [MACRO-32 manual](MACRO32-MANUAL.md) |
| `LINK file[,...] [qualifiers]` | [9. The linker](#9-the-linker) |
| `LIBRARY library [input[,...]] [qualifiers]` | [10. The librarian](#10-the-librarian) |
| `ANALYZE/OBJECT` and `ANALYZE/IMAGE` | [Analyzing objects and images](#analyzing-objects-and-images) |
| `ANALYZE/DISK_STRUCTURE` | [ANALYZE/DISK_STRUCTURE](#analyzedisk_structure), with the file commands |
| `ANALYZE/RMS_FILE` | [ANALYZE/RMS_FILE](#analyzerms_file), with the file commands |

#### FORTRAN

```text
FORTRAN source[,...][/HOST]  /OBJECT[=file] | /NOOBJECT  /MACRO[=file] | /NOMACRO
    /[NO]EXTEND_SOURCE  /[NO]D_LINES  /CONTINUATIONS=n  /[NO]I4
    /[NO]G_FLOATING  /ALIGN[=value] | /NOALIGN  /[NO]OPTIMIZE
    /LIST[=file] | /NOLIST  /SHOW[=(keyword,...)] | /NOSHOW
    /[NO]CROSS_REFERENCE  /CHECK[=(keyword,...)] | /NOCHECK
    /WARNINGS[=(keyword,...)] | /NOWARNINGS  /STANDARD[=(keyword,...)] | /NOSTANDARD
    /DEBUG[=(keyword,...)] | /NODEBUG  /[NO]F77  /[NO]RECURSIVE
    /[NO]F90  /SOURCE_FORM=FREE|FIXED  /MODULE=directory  /MODULE_PATH=(directory,...)
```

Compiles VAX FORTRAN V5.0 source files into object modules, which you
then link with LINK. The default source file type is `.FOR`, or `.F90`
when no `.FOR` file exists (see [section 13](FORTRAN-MANUAL.md#13-fortran-90)
of the FORTRAN manual). The compiler generates MACRO-32, and the
command assembles it with the govax MACRO assembler in the same step.
The compiler accepts the whole language except the DICTIONARY
statement, which produces the message shown below (see [section
7](FORTRAN-MANUAL.md#7-differences-from-vax-fortran) of the FORTRAN manual).

**Input and output files.** Source files and their output files follow
the same rules as MACRO:

- The object file has the name of the source file with the type `OBJ`
  and is written to the default directory ([Where a utility's output
  goes](#where-a-utilitys-output-goes)), unless `/OBJECT=` names a
  different file. `/NOOBJECT` writes no object file.
- `/MACRO` also saves the generated MACRO-32 as a file. The file
  contains every source line as a comment, with its line number, before
  the instructions generated for it. Its name is the name of the source
  file with the type `MAR`, unless `/MACRO=` names a different file.
  `/NOMACRO` is the default. However, `/DEBUG` writes the MACRO file,
  because the debugger reads it.
- Source files joined by `+` are compiled as one unit into a single
  object file that is named after the first source file.
- A file followed by `/LIBRARY` is a text library that is searched for
  the modules named in `INCLUDE` statements.

**Qualifiers.** The most commonly used qualifiers are:

| Qualifier | Effect |
| --- | --- |
| `/EXTEND_SOURCE` | Allows fixed-form statements to extend to column 132. |
| `/D_LINES` | Compiles lines that have a `D` in column 1. |
| `/CONTINUATIONS=n` | Allows a statement to have n continuation lines (0 to 99; the default is 19). |
| `/NOI4` | Makes INTEGER and LOGICAL declarations with no length 2 bytes long instead of 4. |
| `/G_FLOATING` | Makes REAL\*8 values G_floating instead of D_floating. |
| `/ALIGN` | Aligns structures and common blocks on natural boundaries instead of packing them ([section 3](FORTRAN-MANUAL.md#3-the-fortran-command) of the FORTRAN manual). |
| `/OPTIMIZE` | Runs the optimizer passes (the default). The header of the MACRO file names the passes ([section 9](FORTRAN-MANUAL.md#9-the-optimizer-optimize)). `/NOOPTIMIZE` omits them. |
| `/LIST`, `/SHOW` | `/LIST` writes a listing, and `/SHOW` selects its contents. |
| `/CHECK` | Adds run-time checks. |
| `/WARNINGS`, `/STANDARD` | Select which conditions the compiler reports. |
| `/DEBUG` | Selects the information that the object file contains for the debugger. |
| `/NOF77` | Compiles the program as FORTRAN-66. |
| `/RECURSIVE` | Makes every subprogram recursive ([section 3](FORTRAN-MANUAL.md#3-the-fortran-command)). |
| `/SOURCE_FORM` | Selects free or fixed source form. By default, a `.F90` file is in Fortran 90 free source form, and any other file is in fixed form. |
| `/F90` | Uses the Fortran 90 interpretation where Fortran 90 and VAX FORTRAN interpret the same text differently. This is the default for free-form source ([section 13](FORTRAN-MANUAL.md#13-fortran-90)). |

**INCLUDE.** `INCLUDE 'file'` reads a file (with the default type
`.FOR`) that is located relative to the file that includes it: in the
same host directory, or on the same volume device and directory.
`INCLUDE '(module)'` reads a module from a text library.

**Messages.** Compiler messages show the line and column of the error:

```text
%FORT-E-NOTIMPL, the DICTIONARY statement is not implemented
  at line 7 of DUA1:[WORK]PROG.FOR;1
        DICTIONARY 'X'
  ------^
```

After an error, no object file or MACRO file is written, and the
compilation ends with `%FORT-E-ENDNOOBJ, file completed with n
diagnostics - object deleted` (`ENDDIAGS` with `/NOOBJECT`). After
warnings, the files are written, and the compilation ends with
`%FORT-W-ENDDIAGS, file completed with n diagnostics`, a warning
status. The [govax FORTRAN User's
Manual](FORTRAN-MANUAL.md) describes the compiler, its source forms, the MACRO
file, and FTNRTL, the run-time library that programs are linked
against. FTNRTL is unique to govax, so a compiled program runs on a
real VAX only with an FTNRTL built there from its sources (see
[Running govax programs on VMS](#running-govax-programs-on-vms)).

#### PL/I

The `PLI` command compiles DIGITAL's VAX-11 PL/I, which is the ANSI
PL/I General-Purpose Subset with DIGITAL's extensions. Like `FORTRAN`, the
command generates MACRO-32 and assembles it with the govax MACRO
assembler in the same step, so its output is an object module, as with
the VAX-11 PL/I compiler. `PLI/MACRO` also saves the MACRO-32 file,
which includes the PL/I source as comments.

LINK links the object module against PLIGRTL.EXE, the PL/I run-time
library that is unique to govax. PLIGRTL is written in MACRO-32, is
built into govax, and is copied to the system volume together with its
sources. It is not the VMS library PLIRTL.EXE. Its entry point names
(`PLIG$...`) are different from those of PLIRTL, so both libraries can
be present on one system:

```text
$ PLI METRIC               ! METRIC.PLI -> METRIC.OBJ
$ LINK METRIC              ! with PLIGRTL.EXE, found without an options file
$ RUN METRIC
```

A VMS system doesn't have PLIGRTL, so a compiled program runs on a
real VAX only with a PLIGRTL built there from its sources (see [Running
govax programs on VMS](#running-govax-programs-on-vms)).

The [govax PL/I User's Manual](PLI-MANUAL.md) describes the command, the
language as govax compiles it, PLIGRTL, debugging, and PCALC, a
calculator written in PL/I.

#### MESSAGE

```text
MESSAGE source[,...][/HOST]  /OBJECT[=file] | /NOOBJECT  /LIST[=file] | /NOLIST
    /[NO]SYMBOLS  /[NO]TEXT  /FILE_NAME=file
```

The `MESSAGE` command is the Message utility. It compiles message source
files into an object module. A message source file names a *facility*
and defines its messages. Each message has a name, a severity, and a
text. A program that is linked with the object module can signal the
messages, and the system displays their text in the same form as its
own messages:

```text
%WIDGET-E-NOSTOCK, no widgets of type SPROCKET are in stock
```

Use the Message utility for the conditions of a program or a library of
your own. The messages then belong to the image, and any program that
uses the image has them.

**A message source file.** The default file type is `MSG`. This file,
`WIDGET.MSG`, defines four messages of the facility WIDGET:

```text
        .TITLE  WIDGET  Messages of the widget programs
        .IDENT  'V1.0'
!
! The messages that the widget programs report.
!
        .FACILITY       WIDGET,1 /PREFIX=WIDGET_
        .SEVERITY       ERROR
NOSTOCK         <no widgets of type !AS are in stock>/FAO_COUNT=1
BADCOUNT        <the count !SL is not valid>/FAO_COUNT=1
        .SEVERITY       INFORMATIONAL
SHIPPED         <!UL widget!%S shipped>/FAO_COUNT=1
        .SEVERITY       FATAL
NODEPOT         <the depot is closed>
        .END
```

The Message utility assigns each message a status value, which is also
called a condition value. The value combines the facility number, the
number of the message, and the severity. The utility also defines a
global symbol for each value. The name of the symbol is the prefix
followed by the name of the message: `WIDGET_NOSTOCK`,
`WIDGET_BADCOUNT`, `WIDGET_SHIPPED`, and `WIDGET_NODEPOT`. A listing
shows the value of each message beside its line:

```text
$ MESSAGE/LIST WIDGET
$ TYPE WIDGET.LIS
WIDGET                          Message definitions          30-DEC-2026 07:11:38  GOVAX MESSAGE V1.3-1972          Page   1
                                                             30-DEC-2026 07:09:04  SYS$SYSROOT:[SYSMGR]WIDGET.MSG;1

                                      1         .TITLE  WIDGET  Messages of the widget programs
                                      2         .IDENT  'V1.0'
                                      3 !
                                      4 ! The messages that the widget programs report.
                                      5 !
                         00000801     6         .FACILITY       WIDGET,1 /PREFIX=WIDGET_
                                      7         .SEVERITY       ERROR
                         0801800A     8 NOSTOCK         <no widgets of type !AS are in stock>/FAO_COUNT=1
                         08018012     9 BADCOUNT        <the count !SL is not valid>/FAO_COUNT=1
                                     10         .SEVERITY       INFORMATIONAL
                         0801801B    11 SHIPPED         <!UL widget!%S shipped>/FAO_COUNT=1
                                     12         .SEVERITY       FATAL
                         08018024    13 NODEPOT         <the depot is closed>
                                     14         .END

There were 0 errors, 0 warnings, and 0 informational messages issued.
MESSAGE/LIST WIDGET
```

**A program that signals a message.** A program refers to a message
symbol in the same way as to any global symbol, and LINK resolves the
reference from the message object module. This MACRO-32 program,
`ORDER.MAR`, signals two of the messages with `LIB$SIGNAL` and ends
with one of them as its final status. The arguments that follow a
status value in the call are the number of `$FAO` arguments and the
arguments themselves, which the text of the message formats:

```text
        .TITLE  ORDER   Report two widget conditions
;
; ORDER signals a message of the WIDGET facility with LIB$SIGNAL, and
; ends with another as its final status.
;
        .EXTERNAL       WIDGET_SHIPPED, WIDGET_NOSTOCK
        .PSECT  DATA,NOEXE,WRT,LONG
KIND:   .ASCID  /SPROCKET/
        .PSECT  CODE,EXE,NOWRT
        .ENTRY  ORDER,^M<>
        PUSHL   #3                      ; the FAO argument: 3 widgets
        PUSHL   #1                      ; one FAO argument
        PUSHL   #WIDGET_SHIPPED
        CALLS   #3,G^LIB$SIGNAL         ; an informational message
        PUSHAQ  KIND
        PUSHL   #1
        PUSHL   #WIDGET_NOSTOCK
        CALLS   #3,G^LIB$SIGNAL         ; an error: the program goes on
        MOVL    #WIDGET_NOSTOCK,R0      ; the final status
        RET
        .END    ORDER
```

Compile the messages, assemble the program, and link the two object
modules:

```text
$ MESSAGE WIDGET
$ MACRO ORDER
$ LINK ORDER,WIDGET
$ RUN ORDER
%WIDGET-I-SHIPPED, 3 widgets shipped
%WIDGET-E-NOSTOCK, no widgets of type SPROCKET are in stock
%TRACE-E-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

ORDER           ORDER                                      00000028  00000428
%WIDGET-E-NOSTOCK, no widgets of type !AS are in stock
$ SAVED = $STATUS
$ WRITE SYS$OUTPUT SAVED
%X0801800A
```

The first two messages are the signals. The system formats each text
with the arguments of the signal. An error adds a traceback, and the
program continues. The last line is the report by DCL of the final
status of the program. DCL has only the status value, so it displays
the text with its `$FAO` directives as they are written.

The messages belong to the image. When the program has ended, the
status value has no text for DCL any more:

```text
$ WRITE SYS$OUTPUT F$MESSAGE(SAVED)
%NONAME-E-NOMSG, Message number 0801800A
```

To keep the text available to DCL, create a message file and name it
with `SET MESSAGE`, as described below.

A FORTRAN or PL/I program uses the messages in the same way: it names
the symbol as an external value, passes the value to `LIB$SIGNAL` or
`LIB$STOP`, and is linked with the message object module. Section 8 of
the [FORTRAN manual](FORTRAN-MANUAL.md#8-calling-vms-from-fortran) and
section 12.3 of the [PL/I manual](PLI-MANUAL.md#123-run-time-library-routines)
each have an example.
A shareable image can hold the messages of a library, so that every
program that uses the library has them. The
[MACRO-32 manual](MACRO32-MANUAL.md#messages-of-a-program-or-a-library)
has an example,
and JSONRTL, the JSON library, is built in that way
([The JSON library](JSON-LIBRARY.md)).

**Source statements.** A statement is one line. A hyphen at the end of
a line continues the statement on the next line. An exclamation point
begins a comment. Names and keywords can be in uppercase or lowercase,
and a keyword can be shortened to any unique abbreviation.

| Statement | Effect |
| --- | --- |
| `.TITLE module-name [text]` | Names the object module. The text is the title in the listing. |
| `.IDENT string` | Specifies the version of the object module. |
| `.FACILITY name,number [/PREFIX=prefix] [/SYSTEM] [/SHARED]` | Begins the messages of a facility. The name has 1 to 9 characters. The number is from 1 to 2047. The message numbers start again at 1, and no severity is in effect. |
| `.SEVERITY level` | Specifies the severity of the messages that follow: `SUCCESS`, `INFORMATIONAL`, `WARNING`, `ERROR`, or `SEVERE` (`FATAL` is the same as `SEVERE`). |
| `.BASE number` | Specifies the number of the next message, up to 4095. |
| `.LITERAL symbol[=expression][,...]` | Defines global symbols with values of your own. |
| `.PAGE` | Begins a new page in the listing. |
| `.END` | Ends the facility. |
| `name[/qualifier...] <text>[/qualifier...]` | Defines a message. The text is between angle brackets or quotation marks and has at most 255 characters. It can contain `$FAO` directives such as `!AS` and `!UL`. |

A message definition accepts these qualifiers:

| Qualifier | Effect |
| --- | --- |
| `/FAO_COUNT=n` | The number of `$FAO` arguments in the text, from 0 to 254. |
| `/IDENTIFICATION=name` | The name that the message is displayed with, if it is not the name of the symbol. |
| `/USER_VALUE=n` | A value from 0 to 255 that `$GETMSG` returns with the message. |
| `/SUCCESS`, `/INFORMATIONAL`, `/WARNING`, `/ERROR`, `/SEVERE`, `/FATAL` | The severity of this message alone. |

The facility number of a facility of your own is combined with the
*customer bit*, which separates your facilities from the facilities of
the system. Facility 1 is therefore `801` in the status values above.
The Message utility also defines a symbol for the facility, the
facility name followed by `$_FACILITY`. `WIDGET$_FACILITY` has the
value `%X801`. With `/SYSTEM`, the
facility is a system facility, the number has no customer bit, and the
default prefix is the facility name followed by `$_`. Without
`/PREFIX`, the prefix is the facility name followed by an underscore.

**Command qualifiers.**

| Qualifier | Effect |
| --- | --- |
| `/OBJECT[=file]` | Writes the object module (the default). The default object file has the name of the first source file and the type `OBJ`. `/NOOBJECT` checks the source and writes no object module. |
| `/LIST[=file]` | Writes a listing. The default listing file has the name of the first source file and the type `LIS`. |
| `/NOSYMBOLS` | Omits the global symbols from the object module. |
| `/NOTEXT` | Omits the message section. The object module defines the symbols only. |
| `/FILE_NAME=file` | Writes a pointer to a message file in place of the messages. It cannot be used with `/TEXT`. |
| `/VAX` | Accepted for compatibility with VMS. The object module is always a VAX object module. |
| `/HOST` | After a source, specifies that the source is a host path. |

Several source files, separated by commas or plus signs, are compiled
as one file into one object module. The object module has the name
that the `.TITLE` directive specifies. If the source has no `.TITLE`
directive, the module has the name of the source file. If the command
names several source files, the module has the name of the object file.

**Errors in a source file.** `MESSAGE` displays nothing when the source
has no errors. For each error, it displays the source line and a
message under the line, and then the number of errors. It writes no
object module for a source that has errors. In this example, line 4 of
`BAD.MSG` defines the name of line 3 again, and the text of line 5 has
no delimiters:

```text
$ MESSAGE BAD
                                      4 NOSTOCK         <the same name again>
%MESSAGE-E-DUPSYM, duplicate symbol definition
                                      5 BADCOUNT        the text has no delimiters
%MESSAGE-F-SYNTAX, error parsing 'THE'

There were 2 errors, 0 warnings, and 0 informational messages issued.
```

**Message files and pointers.** A *message file* is an image that holds
messages and nothing else. To create one, link a message object module
alone with `LINK/SHAREABLE`. A message file has two uses:

- `SET MESSAGE` names it as the message file of your process, so that
  DCL and `F$MESSAGE` have the text of a status value after the program
  has ended ([SET MESSAGE](#set-message)).
- A program can hold a *pointer* to it in place of the messages. The
  messages can then change without a new link of the program.

To use a pointer, compile the source twice. The first command creates
the module of the text for the message file. The second command, with
`/FILE_NAME`, creates the module for the program, which holds the
symbols and the pointer:

```text
$ MESSAGE/NOSYMBOLS/OBJECT=WIDGETMSG WIDGET
$ LINK/SHAREABLE=WIDGETMSG WIDGETMSG
$ COPY WIDGETMSG.EXE SYS$MESSAGE:
$ MESSAGE/FILE_NAME=WIDGETMSG/OBJECT=WIDGETPTR WIDGET
$ LINK ORDER,WIDGETPTR
$ RUN ORDER
%WIDGET-I-SHIPPED, 3 widgets shipped
%WIDGET-E-NOSTOCK, no widgets of type SPROCKET are in stock
%TRACE-E-TRACEBACK, symbolic stack dump follows
module name     routine name                     line       rel PC    abs PC

ORDER           ORDER                                      00000028  00000428
%WIDGET-E-NOSTOCK, no widgets of type !AS are in stock
```

These rules apply to a pointer:

- The file specification is stored as you type it. A specification
  with no device or directory names a file in `SYS$MESSAGE`, and the
  default file type is `EXE`. The system reads the highest version.
- The system reads the file the first time that the program displays a
  message that the message sections of the image do not have. The
  messages of the image itself are searched before the file of a
  pointer.
- A file that cannot be found or read is not an error. The message is
  then unknown, and the program finds the file the next time that it
  runs:

  ```text
  $ DELETE SYS$MESSAGE:WIDGETMSG.EXE;*
  $ RUN ORDER
  %NONAME-I-NOMSG, Message number 0801801B
  %NONAME-E-NOMSG, Message number 0801800A
  %TRACE-E-TRACEBACK, symbolic stack dump follows
  module name     routine name                     line       rel PC    abs PC

  ORDER           ORDER                                      00000028  00000428
  %NONAME-E-NOMSG, Message number 0801800A
  ```

- The file is read with your own access to it, never with the
  privileges of an installed image. For an image that is installed
  with privileges, only executive-mode and kernel-mode logical names
  lead to the file.
- The files that the pointers of one program name can hold 4,096
  blocks together. A file that would pass that limit is treated as a
  file that cannot be found.

**Differences from the VMS Message utility.** The source language, the
object module, and the message section are the same as on VMS. The
differences are these:

- Wildcards in the source file specifications are not supported.
- `/SHARED` is accepted only with facility number 0.
- Two object modules that define the same symbol cannot be linked
  together. Two message modules of one facility both define the symbol
  `name$_FACILITY`, so `LINK` refuses the second module ("is defined
  more than once"). Compile the source files of one facility as one
  module: `MESSAGE/OBJECT=WIDGET A+B`.
- The limit of 4,096 blocks for a message file, and for the files of
  the pointers of one program, is a govax limit.
- The process message file is not searched for an image that is
  installed with privileges ([SET MESSAGE](#set-message)).

### 6.6 Running programs and processes

#### RUN

```text
RUN [/DEBUG | /NODEBUG] [/NOEXECUTE] image[/HOST]
```

Runs an image. The default file type is `.EXE`.

- `/DEBUG` runs the image under the debugger.
- `/NODEBUG` runs an image that was linked with `/DEBUG` without the
  debugger.
- `/NOEXECUTE` loads the image without running it.

`$STATUS` is set to the exit status of the image. See [11. Running
programs](#11-running-programs). With any of the qualifiers in the next
section, RUN starts the image in a new process instead.

#### RUN (Process): detached processes and subprocesses

```text
RUN [/DETACHED] [/PROCESS_NAME=name] [/INPUT=file] [/OUTPUT=file] [/ERROR=file]
    [/DELAY=delta-time | /SCHEDULE=time] [/INTERVAL=delta-time]
    [/UIC=uic] [/PRIORITY=n] [/PRIVILEGES=(privilege[,...])]
    [/AUTHORIZE] [quota and flag qualifiers] image
```

With any of these qualifiers, RUN creates a process to run the image,
as the `$CREPRC` system service does, displays its process ID, and
returns at once. HELP RUN Process lists every qualifier.

- With `/DETACHED` or `/UIC`, the process is **detached**: it is a job
  of its own, and it goes on running after you log out. Without them it
  is a **subprocess** in your job, and it is deleted when your process
  is.
- The process has no terminal. `/INPUT`, `/OUTPUT`, and `/ERROR` define
  `SYS$INPUT`, `SYS$OUTPUT`, and `SYS$ERROR` in it as logical names.
  Nothing is opened until the image uses one, so an output file appears
  only when something is written to it. An image that writes to
  `SYS$OUTPUT` without `/OUTPUT` writes to the file `SYS$OUTPUT.` in its
  default directory.
- The process has your user name, UIC, default directory, current
  privileges, and base priority unless the qualifiers say otherwise. A
  higher priority needs ALTPRI, another UIC needs DETACH, and privileges
  you aren't authorized for need SETPRV. A priority above 31 is
  refused (`-SYSTEM-F-BADPARAM`).
- The process ends when its image ends, or when `STOP` deletes it.
- Without the DETACH privilege, the number of detached processes you
  may have at once is the MAXDETACH limit of your account in the
  authorization file (0 means no limit), and a detached process's
  quotas can't exceed your own.

`/DELAY`, `/SCHEDULE`, and `/INTERVAL` create the process to hibernate
and schedule wakeups for it. Each wakeup calls the image's main routine
again, without activating the image again, so its memory keeps what the
last call left there. When a call returns a success status, the process
hibernates until the next wakeup; a failure status or `$EXIT` ends it.
`/INTERVAL` alone calls the image at once and then every interval.
`CANCEL` stops the wakeups, and `STOP` deletes the process.

Here TICKER is a small MACRO program that counts its calls in its own
memory and writes a line each time:

```text
$ RUN/DETACHED/INTERVAL=0:00:02/PROCESS_NAME=TICKER/OUTPUT=TICKER.LOG TICKER
%RUN-S-PROC_ID, identification of created process is 00000302
$ WAIT 0:00:05
$ SHOW SYSTEM
GOVAX 1.2-1607  on node BABYGRAND  12-DEC-2026 23:56:17.27  Uptime  0 00:00:05
  Pid    Process Name    State  Pri      I/O       CPU       Page flts  Pages
00000301 SYSTEM          CUR      6        1   0 00:00:00.02        10      7
00000302 TICKER          HIB      4        0   0 00:00:00.17         4     10
$ CANCEL TICKER
$ STOP TICKER
$ TYPE TICKER.LOG
Call 1 at 23:56:12.05
Call 2 at 23:56:14.05
Call 3 at 23:56:16.05
```

To run a command procedure in a process of its own, run
`SYS$SYSTEM:LOGINOUT` with the procedure as its input. Its DCL runs
the procedure, writes its output and a logout report to `/OUTPUT`, and
logs out at the procedure's end:

```text
$ RUN/DETACHED/PROCESS_NAME=SERVER/INPUT=SERVER.COM/OUTPUT=SERVER.LOG SYS$SYSTEM:LOGINOUT
%RUN-S-PROC_ID, identification of created process is 00000302
$ TYPE SERVER.LOG
Server pass 1 at 12-DEC-2026 23:56:30.77
Server pass 2 at 12-DEC-2026 23:56:32.78
Server pass 3 at 12-DEC-2026 23:56:34.78
  SYSTEM       job terminated at 12-DEC-2026 23:56:34.79

  Accounting information:
  Buffered I/O count:               0         Peak working set size:       7
  Direct I/O count:                 1         Peak page file size:         0
  Page faults:                      1         Mounted volumes:             0
  Charged CPU time:           0 00:00:00.09   Elapsed time:     0 00:00:04.01
```

Without `/AUTHORIZE`, the process has the quotas RUN gives, your
privileges and default directory, and no login procedure runs. With
`/AUTHORIZE`, it logs in with your account's record, as a batch job
does: its quotas, privileges, priority, and home directory, and
`SYS$SYLOGIN` and your login procedure run first.

When a single-user govax ends while detached processes are running, it
stops them and says so (`%GOVAX-I-DETACHED, 1 detached process
stopped`). In a multiuser govax, a user's detached processes go on
after the user logs out, until they end or the system shuts down.

`docs/DEVIATIONS.md` lists where RUN (Process) differs from VMS 7.1:
`/DUMP` writes no dump, and `/ON` knows no node (as on a VMS system
without a cluster).

#### Starting a server at boot

Because a detached process outlives the session that created it,
`SYS$MANAGER:SYSTARTUP_VMS.COM` is the place to start one that should
run whenever govax does
([STARTUP.COM and SYSTARTUP_VMS.COM](#startupcom-and-systartup_vmscom)).
STARTUP.COM runs as SYSTEM with every privilege, so the process can be
given another UIC and its own quotas:

```text
$ ! Start the nightly cleanup server, which reads its commands from
$ ! CLEANUP.COM and hibernates between runs.
$ RUN/DETACHED/PROCESS_NAME=CLEANUP -
      /INPUT=SYS$MANAGER:CLEANUP.COM/OUTPUT=SYS$MANAGER:CLEANUP.LOG -
      SYS$SYSTEM:LOGINOUT
```

An image that should run on a schedule can be started the same way with
`/INTERVAL` or `/SCHEDULE`. A single-user govax stops the process when
it ends; in a multiuser govax it runs until SHUTDOWN.

#### CANCEL

```text
CANCEL [process-name] [/IDENTIFICATION=pid]
```

Cancels the wakeups scheduled for a process: those that `RUN/DELAY`,
`/SCHEDULE`, and `/INTERVAL` scheduled, and those that a program
scheduled with `$SCHDWK`. The process is not called again, and it stays
hibernating until it is woken or deleted. With neither a name nor
`/IDENTIFICATION`, CANCEL cancels the wakeups of your own process. A
successful CANCEL displays nothing, even when the process had no
wakeups. As with STOP, a process name is looked up only in your UIC
group (`%SYSTEM-W-NONEXPR` otherwise), and a process with another UIC
needs GROUP or WORLD (`%SYSTEM-F-NOPRIV`).

#### Foreign commands and MCR

```text
symbol :== $image-file
symbol [text]
MCR image [text]
```

A symbol whose value begins with `$` is a foreign command. Typing the
symbol runs the image, and the image can read the rest of the command
line with `LIB$GET_FOREIGN`. `MCR` does the same thing without a
symbol.

As on VMS, both forms apply the default specification
`SYS$SYSTEM:.EXE` to the image name:

- `MCR SYSGEN`, or `SG :== $SYSGEN` followed by `SG`, runs
  `SYS$SYSTEM:SYSGEN.EXE`, not a `SYSGEN.EXE` in the default directory.
- A name that includes a device and directory (`MCR DUA1:[TOM]FOO`,
  `$DUA1:[TOM]FOO`) keeps them.
- A name that includes a directory but no device takes its device from
  `SYS$SYSTEM`, which is the rooted name `SYS$SYSROOT`. `MCR [TOM]FOO`
  therefore looks in a directory below the system root.

If the file doesn't exist, DCL displays:

```text
$ MCR NOSUCH
%DCL-W-ACTIMAGE, error activating image NOSUCH
-CLI-E-IMAGEFNF, image file not found _DUA0:[SYSTEM.][SYSEXE]NOSUCH.EXE;
```

With no system volume, `SYS$SYSTEM` is not defined, and the image is
located in the same way that `RUN` locates it.

```text
$ ECHO :== $DUA1:[TOOLS]ECHO.EXE
$ ECHO one   two "Three"
ONE TWO "Three"
```

#### SET COMMAND

```text
SET COMMAND [/LISTING[=file]] [/NOOUTPUT] [/REPLACE] file[,...]
SET COMMAND/OBJECT[=file] file
SET COMMAND/DELETE=(verb[,...])
```

`SET COMMAND` reads command definition files (`.CLD`), which are
written in the VMS command definition language, and adds the verbs
that they define to the command table of your process. DCL then parses
each such command by its definition and runs the image that the
definition names. The image reads the command with `CLI$PRESENT` and
`CLI$GET_VALUE`. The default file type is `.CLD`, and wildcards are
allowed.

- `/REPLACE`, the default, adds the verbs. A verb replaces a verb of
  the same name, including one of the govax commands.
- `/DELETE` removes verbs or their synonyms from the table of your
  process, including govax commands. A name that the table doesn't
  contain produces `%CDU-W-NOSUCHVERB`, and the other names are still
  removed.
- `/NOOUTPUT` checks the files without changing the table.
- `/LISTING` writes a listing of the files, with numbered lines and
  any error messages, to the named file or to a file with the first
  file's name and the type `.LIS`.
- `/OBJECT` writes an object module that contains a command table, for
  a program that parses its own commands with `CLI$DCL_PARSE`. The
  table of your process is not changed.

The verbs belong to your process. A subprocess starts with the
system's commands, and the verbs are discarded when the process ends.
See [Commands of your own](#commands-of-your-own) in section 11.

#### FCALC, a calculator

```text
FCALC [line]
```

fcalc is a scientific calculator written in Fortran 90. govax supplies
it on the system volume as `SYS$SYSTEM:FCALC.EXE`, and the supplied
`SYLOGIN.COM` defines `FCALC` as a foreign command that runs it.

Every value in fcalc is a complex number, or a vector or matrix of
complex numbers. fcalc provides the functions of a scientific
calculator and lets you define functions, including recursive ones. It
also has commands that solve equations (SOLVE), integrate (INTEGRATE),
differentiate (DIFF), find the roots of a polynomial (ROOTS), tabulate
values (TABLE), and plot a graph with characters (PLOT). SAVE and LOAD
store a session in a file of fcalc commands, `@file` runs any such
file, and LOG records a transcript.

If you supply a line on the command, fcalc evaluates it and exits.
Otherwise, fcalc reads lines at its prompt until you enter EXIT or it
reaches end of file.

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

`HELP FCALC` describes fcalc, with a topic for each group of functions
and for each command. Inside fcalc, `HELP` displays the same text (it
calls `LBR$OUTPUT_HELP` on `SYS$HELP:HELPLIB.HLB`). The 16 source files
are in `SYS$SYSROOT:[SYSHLP.EXAMPLES.FCALC]`. They are commented for
readers who are learning Fortran 90 and numerical programming. The same
directory holds `BUILDFCALC.COM`, which compiles, assembles, and links
the sources. (`@SYS$SYSROOT:[SYSHLP.EXAMPLES.FCALC]BUILDFCALC INSTALL`
also copies the image to `SYS$SYSTEM`.) [Section
13](FORTRAN-MANUAL.md#fcalc-a-complete-program) of the FORTRAN manual describes
fcalc as a program, and [Appendix
E](#appendix-e-customizing-the-system-from-source) explains how to
change it.

PCALC is the same calculator written in VAX-11 PL/I. It is supplied as
`SYS$SYSTEM:PCALC.EXE`, and SYLOGIN.COM defines the foreign command
`PCALC` to run it. Its commands and output are the same as those of
fcalc, but it has a different prompt (`pcalc> `) and message prefix
(`%PCALC-`). `HELP PCALC` refers you to `HELP FCALC`, which is also the
text that HELP displays inside PCALC. The sources are in
`SYS$SYSROOT:[SYSHLP.EXAMPLES.PCALC]`, together with `BUILDPCALC.COM`.
For each fcalc module there is a `PCxxxx.PLI` file of procedures and a
`PCxxxx.INC` file of declarations. [Section
18](PLI-MANUAL.md#18-pcalc-a-complete-program) of the PL/I manual describes PCALC
as a program.

```text
$ PCALC 2^10 + 1
1025
```

#### WHAT, who is running what

```text
WHAT [/ALL | /BATCH | /INTERACTIVE] [/BY_PID | /BY_USER]
```

WHAT shows what each user on the system is running. Each process of a
user's job has a line, with its PID, its terminal, its user, the image
that it is running, the CPU time that it has used, and how long it has
existed. The heading names the node and the time, and counts the users.
govax supplies WHAT on the system volume as `SYS$SYSTEM:WHAT.EXE`. It
is a PL/I program, and its sources are in `SYS$EXAMPLES`.

```text
$ WHAT
WHAT on BABYGRAND at  9-DEC-2026 15:50:42, showing 1 user
PID      Term   User           Executing          CPU Time      Duration
00000301 TTA0  *SYSTEM         WHAT            00:00:00.00    0 00:00:02
00000302 BATCH  SYSTEM         (DCL)           00:00:00.00    0 00:00:02
00000303 TTA0   SYSTEM         (DCL)           00:00:00.00    0 00:00:02
```

- An asterisk marks your own process.
- A subprocess shows the terminal of the process that created it, and a
  batch job and its subprocesses show `BATCH`.
- `Executing` is the file name of the image, or `(DCL)` for a process
  that is at DCL or carrying out one of DCL's own commands. For a
  command that govax carries out itself, but that VMS runs as an image,
  it is the image that VMS would run: `CREATE` during a CREATE,
  `PLIG` during a PLI compilation (see [Ctrl/T](#ctrlt)).
- The system's own processes, such as the job controller, are not
  shown.

`/ALL`, the default, shows every user's process. `/BATCH` shows only
batch jobs and their subprocesses, `/INTERACTIVE` only the others, and
both together are the same as `/ALL`. `/ALL` with either of them is an
error. The lines are in order of PID, or with `/BY_USER` in order of user
name and then PID. If you give both `/BY_PID` and `/BY_USER`, the last
one decides. With nothing to show, WHAT displays `No processes
selected` under the heading.

```text
$ WHAT/ALL/BATCH
%DCL-W-CONFLICT, illegal combination of command elements - check documentation
 \ALL\
```

The name in the heading is the node's TCP/IP host name, which
`LIB$GET_HOSTNAME` gives: the node name (see [The node name](#the-node-name)).

**Turning WHAT on.** WHAT is off until a system manager turns it on,
in three steps that `SYS$EXAMPLES:WHAT.TXT` describes:

1. Install the image with the WORLD privilege, so that it can see
   every user's processes. The supplied `SYSTARTUP_VMS.COM` has this
   line commented out. Remove the `$! ` in front of it, and it runs at
   each start:

   ```text
   $ INSTALL ADD SYS$SYSTEM:WHAT.EXE /PRIVILEGED=(WORLD)
   ```

2. Give every user the command. The supplied `SYLOGIN.COM` has this
   line commented out:

   ```text
   $ SET COMMAND SYS$EXAMPLES:WHAT
   ```

3. Add WHAT's help to the system's help library, once:

   ```text
   $ LIBRARY/HELP/INSERT SYS$HELP:HELPLIB SYS$EXAMPLES:WHAT
   ```

   A later govax keeps this module when it updates the library.

WHAT runs before it is installed, but it then shows only the processes
that you may see: those with your UIC, and those of your UIC group if
you have the GROUP privilege. INSTALL refuses the WORLD privilege to an
image linked with traceback, so WHAT is linked `/NOTRACEBACK` (see
[INSTALL](#install)).

**Changing WHAT.** Copy `WHAT.PLI` and `BUILDWHAT.COM` from
`SYS$EXAMPLES` to a directory of your own, and change `WHAT.PLI` there.
`@BUILDWHAT` compiles the `WHAT.PLI` that is beside it and links
`WHAT.EXE` in your default directory. WHAT reads its qualifiers with the
CLI$ routines, so `RUN` can't run it: RUN's own command has no `/BATCH`.
To try your image, copy `WHAT.CLD` as well, change its `IMAGE` line to
name your image (`IMAGE "DUA1:[MINE]WHAT"`), and give `SET COMMAND WHAT`
from your directory. When the image is ready, `@BUILDWHAT INSTALL`
copies it to `SYS$SYSTEM`, and `INSTALL REPLACE SYS$SYSTEM:WHAT.EXE`
installs it. The source is commented for readers who are new to PL/I
and to VMS.

**WHAT on VMS.** The program uses only what VMS 7.1 gives a program, and
it runs there, but the image that govax supplies doesn't. govax's LINK
gives an image govax's own CLI$ routines, which a VAX can't run, so WHAT
must be built on the VAX from the MACRO that govax's PLI command writes
(`PLI/MACRO`), together with govax's PL/I run-time library.
`WHAT.TXT` gives the steps.

#### SPAWN, ATTACH, and LOGOUT

```text
SPAWN [/NOWAIT [/NOTIFY]] [/INPUT=file] [/OUTPUT=file] [/PROCESS=name]
      [/PROMPT=string] [/NOSYMBOLS] [/NOLOGICAL_NAMES] [/NOLOG] [command]
SPAWN/HOST [/NOWAIT] [/INPUT=file] [/OUTPUT=file] [/SYMBOLS]
      [/LOGICAL_NAMES] command
ATTACH process-name | ATTACH/IDENTIFICATION=pid
LOGOUT [/BRIEF | /FULL]
```

`SPAWN` creates a subprocess that runs DCL. The subprocess receives
copies of your symbols and process logical names, and it starts in your
default directory. If you supply a command, the subprocess runs that
command and logs out. Otherwise, it reads commands from its input (you
see a `$ ` prompt) until you enter `LOGOUT`. Unless you specify
`/NOWAIT`, your process waits for the subprocess, and the subprocess has
control of the terminal in the meantime.

`/NOLOG` suppresses the `SPAWNED`, `ATTACHED`, and `RETURNED`
messages.

The `/INPUT` and `/OUTPUT` qualifiers (which accept a file, `NL:`, a
mailbox, or the terminal) become the process-permanent files of the
subprocess. Output from its DCL, from its images, and from its `WRITE
SYS$OUTPUT` commands therefore goes to one log, in order. Files that
you have opened with `OPEN` are not passed to the subprocess. The
status of `SPAWN` is the final status of the subprocess.

```text
$ SPAWN DIRECTORY/SIZE
%DCL-S-SPAWNED, process SYSTEM_1 spawned
%DCL-S-ATTACHED, terminal now attached to process SYSTEM_1

Directory DUA1:[HELLO]
...
%DCL-S-RETURNED, control returned to process SYSTEM
$ SPAWN/NOWAIT @NIGHTLY
```

A subprocess created with `/NOWAIT` runs concurrently with your
process: between your commands, while you type, and while your programs
run. Its output appears above the line you are typing. With `/NOTIFY`,
its end is reported at your terminal, with two bells, as a broadcast of
class DCL (`SET BROADCAST=NODCL` turns it off):

```text
$ SPAWN/NOWAIT/NOTIFY WAIT 00:00:00.20
%DCL-S-SPAWNED, process ALICE_1 spawned
$
Subprocess ALICE_1 has completed
$
```

A `/NOWAIT` subprocess without `/INPUT` shares your terminal as its
input, so a Ctrl/Y or Ctrl/C that you type to interrupt something in your
own process also aborts the subprocess, as on VMS. To keep a subprocess
running through your interrupts, give it `/INPUT=NL:` (or another file).
`SPAWN/NOWAIT` sets `$STATUS` to `%X00000001`.

`/NOTIFY` is refused without `/NOWAIT` and in a batch job
(`%DCL-W-NOTIFY`). Commands that
operate on the machine itself (`ASM`, `INITIALIZE/MEMORY`,
`INITIALIZE/VAX`, `SAVE`, `LOAD`, ...) are not available in a
subprocess (`%GOVAX-E-NOTSUBPROC`). `RUN/DEBUG` in a subprocess debugs the
image with the subprocess's own debugger, and `DEBUG` there does
nothing.

`SPAWN/HOST` is unique to govax. It runs the command as a program on
the host and doesn't create a subprocess.

- The command is divided into words at spaces, except that quotation
  marks keep a word together. No shell is involved. To use shell
  features, write `SPAWN/HOST sh -c "ls | wc -l"`. Quote a first word
  that begins with `/`; otherwise DCL reads it as a qualifier.
- Without `/NOWAIT`, the emulated machine is paused while the program
  runs, and the program has control of the terminal.
- With `/NOWAIT`, the program runs concurrently and has no input other
  than `/INPUT`. DCL displays the program's output between commands and
  at the prompt. The program is ended when govax ends.
- `/INPUT` and `/OUTPUT` name the program's standard input and
  standard output. Each can be a host file or a volume file.
- `/SYMBOLS` and `/LOGICAL_NAMES`, when specified, add an environment
  variable for each symbol (`GOVAX_SYM_name`) and each process logical
  name (`GOVAX_LOG_name`). A `$` in the name becomes `_`, so
  `PARTS$DATA` becomes `GOVAX_LOG_PARTS_DATA`.
- A program that cannot be started, or that ends with a failure
  status, is reported as `%GOVAX-E-HOSTCMD`. An `/INPUT` or `/OUTPUT`
  file that can't be opened is reported by RMS's condition, as for a
  volume file (`%RMS-E-FNF, file not found`).
- When `vax.sysprv.host` is true, `SPAWN/HOST` requires `SYSPRV` ([Who
  may use host files](#who-may-use-host-files)).

`ATTACH` transfers the terminal to another process in your job that is
waiting for it.

`LOGOUT` (or `LO`) ends the DCL session of a subprocess. In the console
process, it ends govax. As on VMS, `EXIT` at command level 0 does not
end a subprocess or a session that reads commands from a terminal; it
only sets `$STATUS`. A subprocess whose input is a file ends at `EXIT`
at command level 0, or at the end of the file. At a terminal of its own, where a user has
logged in to a session, `LOGOUT` deletes the process of that session and
its subprocesses, and then disconnects the terminal. The terminal is
free for the next login at once. It displays a line that reports the
logout.
With `/FULL`, it then displays the accounting information for the
process (I/O counts, page faults, peak working set and page file sizes,
and CPU and elapsed time). `/BRIEF`, which displays only the one line,
is the default for an interactive process and for the console process.
The log of a batch job ends with the full report, with "job terminated"
in place of "logged out".

#### STOP

```text
STOP [process-name] [/IDENTIFICATION=pid] [/IMAGE] [/EXIT[=mode] | /NOEXIT]
```

When you name a process, STOP deletes it and its subprocesses, or, with
`/IMAGE`, ends only the image that the process is running. With no
process name, in a command procedure, STOP ends every procedure and
returns to the prompt. The console process (PID `00000301`) can't be
stopped. Stopping another process requires the GROUP privilege for a
process in your group and the WORLD privilege for any other process
(`%SYSTEM-F-NOPRIV`). A process name is searched for only within your
group.

#### SHOW SYSTEM and SHOW PROCESS

```text
SHOW SYSTEM
SHOW PROCESS [process-name] [/IDENTIFICATION=pid] [/PRIVILEGES] [/RIGHTS] [/QUOTAS]
             [/SUBPROCESSES]
```

`SHOW SYSTEM` lists the processes with their states, priorities, CPU
time, and page use. `SHOW PROCESS` displays the details of one process,
ending with the devices that the process has allocated. Your terminal is
always among them.
As on VMS, `SHOW SYSTEM` lists every process for every user. Displaying
another process with `SHOW PROCESS` requires GROUP or WORLD, as `STOP`
does. `F$GETJPI` and `F$PID` follow the same rule; `F$PID` skips any
process that you aren't allowed to see.

`/PRIVILEGES` (described below with SET PROCESS), `/RIGHTS`,
`/QUOTAS`, and `/SUBPROCESSES` each replace the body of the report that
follows the heading:

- `/SUBPROCESSES` displays how many processes the job has and its tree
  of processes: the master process, then each subprocess indented under
  the process that created it, the process shown marked `(*)`.

- `/RIGHTS` displays the identifiers that the process holds: those
  granted at login (INTERACTIVE and LOCAL at the console, INTERACTIVE
  and REMOTE at a terminal reached over the network, BATCH in a batch
  job) and those that its UIC holds
  in the rights database (granted with AUTHORIZE's GRANT/IDENTIFIER).
- `/QUOTAS` displays the account name and the remaining amount of each
  quota, in the VMS 7.1 format:

```text
$ SHOW PROCESS/QUOTAS

16-NOV-2026 10:12:40.11   User: UAF95            Process ID:   00000301
                          Node: SIMVAX           Process name: "UAF95"

Process Quotas:
 Account name: GOVAX
 CPU limit:                      Infinite  Direct I/O limit:        40
 Buffered I/O byte count quota:     32640  Buffered I/O limit:      40
 Timer queue entry quota:              40  Open file quota:        300
 Paging file quota:                 32768  Subprocess quota:         2
 Default page fault cluster:           32  AST quota:               39
 Enqueue quota:                       200  Shared file limit:        0
 Max detached processes:                0  Max active jobs:          0
```

Each value is the amount of the quota that remains. govax counts the
following items against the quotas:

- the ASTs that the process has requested and that are not yet delivered
- the I/O requests of the process that are waiting to complete
- the locks, subprocesses, open files, and timer requests of the job

A process that runs DCL never has all of its quotas left, because DCL
itself uses part of them. govax subtracts the amounts that DCL uses on
VMS:

- At a terminal, DCL uses one AST for each control key that is enabled.
  A new session has Ctrl/Y enabled, so the AST quota is one less than
  the `ASTLM` value of the account. After `SET CONTROL=T`, it is two
  less.
- In a process that has no terminal, DCL uses one AST and one timer
  queue entry. Such a process is a batch job, or LOGINOUT in a detached
  process or in a subprocess that the RUN command creates.
- DCL uses 128 bytes of the buffered I/O byte count quota, except while
  the process runs a program of your own.

A subprocess that the SPAWN command creates receives the AST limit, the
buffered I/O limit, and the direct I/O limit of the process that
creates it.

The open files of a job are the following:

- each file that a program opens with the `$OPEN` or `$CREATE` service
- each file that a program accesses on a channel with the `IO$_ACCESS`
  or `IO$_CREATE` function of the `$QIO` service
- each file that the OPEN command opens
- the output file of a process or of a command procedure
- one file for the command procedures that DCL is running, however
  deeply they are nested
- the image file of each program that is running, unless the image is
  installed

When the job has no open file left, the `$OPEN` and `$CREATE` services
fail with the `RMS$_ACC` status and return the `SS$_EXQUOTA` status in
the `FAB$L_STV` field. A `$QIO` request that accesses a file completes
with the `SS$_EXQUOTA` status in the I/O status block. The OPEN command,
the `@` command, and the RUN command report the `RMS$_ACC` and
`SS$_EXQUOTA` conditions. A file that a govax utility
such as COPY opens while it runs is not counted.

govax enforces the AST quota and the timer queue entry quota. When no
AST remains, a system service that requests one fails with the
`SS$_EXQUOTA` status or, for the newer services such as `$GETDVI`, the
`SS$_EXASTLM` status. When the job has no timer queue entry left, the
`$SETIMR`, `$SCHDWK`, and `$ASCEFC` system services fail with the
`SS$_EXQUOTA` status.

govax also enforces the buffered I/O limit and the direct I/O limit. A
process that has used up one of these limits waits when it issues
another `$QIO` request for a device of that kind. SHOW SYSTEM displays
the state of the waiting process as `RWAST`. The wait ends when one of
the requests of the process completes. If the process has disabled
resource wait mode with the `$SETRWM` system service, the `$QIO` system
service fails with the `SS$_EXQUOTA` status instead. Unlike VMS, govax
delivers ASTs to a process in this state and can delete it, so Ctrl/Y
and the STOP command still work.

govax charges the buffered I/O byte count quota of the job for the
following items:

- each temporary mailbox, for as long as the mailbox exists
- each open file
- each read of a terminal that is waiting to complete

A temporary mailbox and an open file reduce both the quota and the
limit, as on VMS. For that reason, the `BYTLM` item of the `F$GETJPI`
lexical function can return less than the limit in the authorization
file. When the job does not have enough bytes left for a new temporary
mailbox, the `$CREMBX` system service fails with the `SS$_EXBYTLM`
status. A process that requests a terminal read or write of more bytes
than remain waits until the bytes are available. SHOW SYSTEM displays
the state of the waiting process as `RWQUO`. If the process has disabled
resource wait mode, the `$QIO` system service fails with the
`SS$_EXQUOTA` status instead.

A process that has a CPU limit is deleted when it has used that amount
of CPU time, and its final status is `SS$_EXCPUTIM`. A process receives
a CPU limit from the following sources:

- the `/CPUTIME` value of its account, at login
- the `/TIME_LIMIT` qualifier of the RUN command or the `PQL$_CPULM`
  quota of the `$CREPRC` system service
- the `/CPUTIME` qualifier of the SUBMIT command, or the `/CPUDEFAULT`
  and `/CPUMAXIMUM` values of the batch queue

A subprocess that is created without a limit receives half of the limit
of its creator, and the limit of the creator is reduced by the same
amount until the subprocess is deleted. On a batch queue that has no `/CPUMAXIMUM`
value, a batch job receives the smaller of its own limit and the limit
of its account. govax does not end the console process of a single-user
system at its CPU limit.

The paging file quota is charged only when paging is on. The `F$GETJPI`
lexical function returns the same counts as the
`ASTCNT`, `BIOCNT`, `DIOCNT`, `BYTCNT`, `ENQCNT`, `FILCNT`, `TQCNT`, and
`PAGFILCNT` items.

VMS also lists "System rights" (its `SYS$NODE_` identifier) after the
process rights. govax has no equivalent.

#### SHOW USERS

```text
SHOW USERS [username] [/FULL] [/INTERACTIVE] [/SUBPROCESS] [/BATCH] [/NETWORK]
           [/NOHEADING] [/OUTPUT[=file]] [/NODE] [/CLUSTER]
```

`SHOW USERS` lists the users who have processes, and counts the
processes of each user by kind:

- interactive processes, one for each login at a terminal (the console
  process is one);
- subprocesses;
- batch jobs.

A count of 0 is left blank. Detached processes, including the system
processes, are not listed. The display has the same layout as on VMS
7.1:

```text
$ SHOW USERS
      OpenVMS User Processes at  5-DEC-2026 22:07:54.85
    Total number of users = 2,  number of processes = 4

 Username     Interactive  Subprocess   Batch
 ALICE             1         1
 SYSTEM            1                   1
```

A username selects the users whose names begin with it (`SHOW USERS
SYS`), or, with the wildcards `*` and `%`, the users whose names match
it. If no user matches, the command reports `%SHOW-I-NOSUCHUSER`.

- `/INTERACTIVE`, `/SUBPROCESS`, `/BATCH`, and `/NETWORK` count only
  the kinds that you name. A kind that you omit shows `-` in its column.
  `/INTERACTIVE` also counts the subprocesses of interactive jobs.
- `/NOINTERACTIVE`, `/NOSUBPROCESS`, and `/NOBATCH` omit a kind. The
  column line then also names the Network and Detached kinds, which
  govax doesn't have.
- `/FULL` lists each process in place of the counts. Each line shows the
  username, the process name and PID, and the terminal of the process,
  `(Batch)`, or the PID of the process that owns a subprocess.
- `/NOHEADING` omits the heading, the totals, and the column line.
- `/OUTPUT` writes the display to a file. The default file name is
  `SHOW.LIS`.
- `/NODE` and `/CLUSTER` are accepted. On a single node they change
  nothing.

```text
$ SHOW USERS/FULL ALICE
      OpenVMS User Processes at  5-DEC-2026 22:08:02.10
    Total number of users = 1,  number of processes = 2

 Username Process Name    PID     Terminal
 ALICE    ALICE         00000303  TTA0:
 ALICE    ALICE_SUB     00000304  (subprocess of 00000303)
```

#### SET LOGINS

```text
SET LOGINS [/INTERACTIVE[=n]]
```

`SET LOGINS` displays the interactive limit, which is the largest
number of users who can be logged in at once. The console's session is
counted. The command also displays the number of interactive users who
are logged in now. `/INTERACTIVE=n` sets the limit, and requires the
OPER privilege:

```text
$ SET LOGINS
%SET-I-INTSET, login interactive limit = 9, current interactive value = 3
$ SET LOGINS/INTERACTIVE=10
%SET-I-INTSET, login interactive limit = 10, current interactive value = 3
```

Until you set it, the limit is one more than `vax.multiuser.maxusers`,
so that each terminal unit and the console can have a session.
`F$GETSYI("IJOBLIM")` returns the limit.

A login at the limit is refused with `%LOGIN-F-EXQUOTA`. When the
limit is 0, every login is refused, the console's too, and the terminal
is told `Logins are currently disabled; try again later`. An account
that is authorized the OPER privilege can log in past the limit. The users who are logged in already are not affected.

#### SHOW INTRUSION

```text
SHOW INTRUSION [/TYPE={ALL|SUSPECT|INTRUDER}] [/[NO]OUTPUT[=file]] [/OLD]
```

`SHOW INTRUSION` displays the sources of failed logins that govax is
counting toward break-in evasion (see [Failed logins and break-in
evasion](#failed-logins-and-break-in-evasion)), and requires the
SECURITY privilege. Each source is an address and the username tried
there, or the address alone, ending in `::`, for usernames that don't
exist. An IPv6 address counts as its whole /64 network, the block that
one host is given, and is written as the network's address in
brackets (`[2001:DB8:1:2::]::CAROL`). A source is a `SUSPECT` until it
has more than LGI_BRK_LIM failures, and then an `INTRUDER`, refused
until its expiration time. Sources at the network are of the type
`NETWORK`; with `vax.multiuser.account.failures` set, an account's
failures from every address together are of the type `USERNAME`, the
source the username alone:

```text
$ SHOW INTRUSION
Intrusion       Type       Count        Expiration         Source
--------------  ---------  -----  -----------------------  --------------------
   NETWORK      SUSPECT       2   15-DEC-2026 00:22:40.46  127.0.0.1::CAROL
```

- `/TYPE=SUSPECT` or `/TYPE=INTRUDER` displays only that type.
- `/OUTPUT` writes the display to a file (`SHOW.LIS` by default), and
  `/NOOUTPUT` displays nothing.
- `/OLD` is accepted, and displays the same sources.

When no source matches, the command reports `%SHOW-F-NOINTRUDERS, no
intrusion records match specification`. govax forgets every source
when it stops.

#### DELETE/INTRUSION_RECORD

```text
DELETE/INTRUSION_RECORD source
```

`DELETE/INTRUSION_RECORD` forgets one source's failures, as `SHOW
INTRUSION` displays the source, and so ends its evasion. It requires
the SECURITY and CMKRNL privileges, and displays nothing when it
succeeds. A source that govax isn't counting is reported as
`%SECSRV-E-NOSUCHINTRUDER, no intruder or suspect matches your
specification`, or `%SECSRV-E-CIADBEMPTY, no intruders or suspects
currently exist` when there are none:

```text
$ DELETE/INTRUSION_RECORD "127.0.0.1::CAROL"
$ SHOW INTRUSION
%SHOW-F-NOINTRUDERS, no intrusion records match specification
```

#### SET MESSAGE

```text
SET MESSAGE [file] [/DELETE] [/[NO]FACILITY] [/[NO]SEVERITY] [/[NO]IDENTIFICATION] [/[NO]TEXT]
```

`SET MESSAGE` does two things for your process. It names a file of
messages that the process can display, and it selects the fields of a
message that the process is shown.

**The process message file.** A message file holds the messages of a
facility: the name, the severity, and the text of each status value. To
create one, compile a message source file with the `MESSAGE` command
([MESSAGE](#message)), and link the object module alone with
`LINK/SHAREABLE`:

```text
$ WRITE SYS$OUTPUT F$MESSAGE(%X0801800A)
%NONAME-E-NOMSG, Message number 0801800A
$ MESSAGE WIDGET
$ LINK/SHAREABLE=WIDGETMSG WIDGET
$ SET MESSAGE WIDGETMSG
$ WRITE SYS$OUTPUT F$MESSAGE(%X0801800A)
%WIDGET-E-NOSTOCK, no widgets of type !AS are in stock
$ SET MESSAGE/DELETE
$ WRITE SYS$OUTPUT F$MESSAGE(%X0801800A)
%NONAME-E-NOMSG, Message number 0801800A
```

The default file type is `EXE`, and the file cannot be named with a
wildcard. When the system looks for the text of a status value, it
searches three places in order:

1. The messages of the image that is running, and of the shareable
   images that it uses. The message files that the pointers of those
   images name are part of this step ([MESSAGE](#message)).
2. The process message file.
3. The messages of the system.

The file can therefore add messages, and it can replace the text of a
system message. It serves every program that your process runs, DCL
when it reports the final status of a program, and `F$MESSAGE`.

- A process has one message file. A new file replaces the old one. The
  old file is removed even when the new file cannot be found or is
  refused.
- `SET MESSAGE/DELETE` removes the file. The command succeeds when the
  process has none. `/DELETE` with a file fails with
  `%CLI-E-CONFQUAL`.
- A subprocess starts with no message file.
- `SET MESSAGE` accepts only a message file. It refuses any other file
  with `%SYSTEM-F-IVSECIDCTL`, including a program or a shareable image
  that holds messages beside its code. The messages of such an image
  are available while the image runs, with no `SET MESSAGE`.
- A message file can hold 4,096 blocks. `SET MESSAGE` refuses a larger
  file with `%SYSTEM-F-VASFULL`.
- An image that is installed with privileges is not shown the texts of
  the process message file. The messages that such an image displays
  come from the image and from the system only, so a file of your own
  cannot change what a privileged program reports. DCL and `F$MESSAGE`
  use the file again when the image has ended.
- `SYS$MESSAGE` is a directory of the system volume
  (`[SYSTEM.SYSMSG]`) where message files are kept. It contains
  `JSONMSG.EXE` and `HFSMSG.EXE`, the messages of the JSON library and
  of the host file library. A program that uses one of those libraries
  has the messages while it runs. The files are for DCL afterwards:
  after `SET MESSAGE SYS$MESSAGE:JSONMSG`, `F$MESSAGE` finds the text
  of a JSON status that a program left in `$STATUS`.

```text
$ SET MESSAGE WIDGET.MSG
%SYSTEM-F-IVSECIDCTL, invalid section identification match control
$ SET MESSAGE NOSUCH
%RMS-E-FNF, file not found
$ COPY WIDGETMSG.EXE SYS$MESSAGE:
$ SET MESSAGE SYS$MESSAGE:WIDGETMSG
```

**The fields.** A message has four fields:

```text
%FACILITY-S-IDENT, text
```

| Field | Qualifier | What it is |
|---|---|---|
| `FACILITY` | `/[NO]FACILITY` | The component that reports the message. |
| `S` | `/[NO]SEVERITY` | The severity: `S` success, `I` information, `W` warning, `E` error, `F` severe error. |
| `IDENT` | `/[NO]IDENTIFICATION` | The name that identifies the message. |
| text | `/[NO]TEXT` | The explanation. |

Each qualifier turns one field on or off. A field that no qualifier
names stays as it is. A process starts with all four fields on, and a
subprocess that `SPAWN` creates starts with the setting of its creator.

```text
$ TYPE NOSUCH.FILE
%TYPE-W-SEARCHFAIL, error searching for SYS$SYSROOT:[SYSMGR]NOSUCH.FILE;
-RMS-E-FNF, file not found
$ SET MESSAGE/NOFACILITY/NOIDENTIFICATION
$ TYPE NOSUCH.FILE
%W, error searching for SYS$SYSROOT:[SYSMGR]NOSUCH.FILE;
%E, file not found
$ SET MESSAGE/NOSEVERITY
$ TYPE NOSUCH.FILE
Error searching for SYS$SYSROOT:[SYSMGR]NOSUCH.FILE;
File not found
$ SET MESSAGE/FACILITY/SEVERITY/IDENTIFICATION/TEXT
```

The setting applies to the messages of DCL, the commands, and the
programs that you run. These rules decide how a message looks:

- A line after the first begins with a hyphen when the facility is
  shown, and with a percent sign when it is not.
- When only the text is shown, each line begins with a capital letter
  and has no percent sign or hyphen.
- When no field is shown, no message is written.
- A program that asks `$GETMSG` or `$PUTMSG` for particular fields is
  given those fields whatever the setting. `F$MESSAGE` always returns
  all four.

Two lexical functions report the setting. `F$ENVIRONMENT("MESSAGE")`
returns the qualifiers that would restore it.
`F$GETJPI("", "MSGMASK")` returns a number: 8 for the facility, 4 for
the severity, 2 for the identification, and 1 for the text, added
together.

```text
$ SET MESSAGE/NOFACILITY/NOSEVERITY/NOIDENTIFICATION
$ WRITE SYS$OUTPUT F$ENVIRONMENT("MESSAGE")
/NOFACILITY/NOSEVERITY/NOIDENTIFICATION/TEXT
$ WRITE SYS$OUTPUT F$GETJPI("","MSGMASK")
1
```

Two kinds of message do not follow `SET MESSAGE`:

- The debugger, AUTHORIZE, SYSMAN, EDT, and HELP write their own
  messages with all four fields whatever the setting.
- A command that govax carries out itself, such as COPY or DIRECTORY,
  takes the text of its messages from the system's messages. A process
  message file that replaces a system message does not change that
  text.

#### SET AUDIT

```text
SET AUDIT /ALARM|/AUDIT /ENABLE=(keyword[,...]) [/CLASS=class]
SET AUDIT /ALARM|/AUDIT /DISABLE=(keyword[,...]) [/CLASS=class]
```

`SET AUDIT` chooses the security events that are reported, and
requires the SECURITY privilege. With `/ALARM`, an event is sent as an
OPCOM message of class SECURITY, from `AUDIT$SERVER`, to each operator
terminal that is enabled for SECURITY (`REPLY/ENABLE=SECURITY`) and to
the operator log. `/AUDIT` keeps the settings for an audit journal,
which govax doesn't write (`%GOVAX-I-NOJOURNAL`). The settings are kept
across a restart, in `SYS$MANAGER:VMS$AUDIT_SERVER.DAT`, and as shipped
they are VMS 7.1's: ACL, authorization, break-ins, and login failures.

The keywords are VMS's, and govax keeps every one, so that `SHOW
AUDIT` displays it. These raise alarms in govax:

| Keyword | The events |
| --- | --- |
| `ACCESS=(condition[:access,...])` with `/CLASS=DEVICE` | A device's access granted or refused by its profile, by condition (`SUCCESS`, `FAILURE`, or the privilege that granted it) and access (`READ`, `WRITE`, `PHYSICAL`, `LOGICAL`, `CONTROL`): at `$ASSIGN`, `$ALLOC`, each `$QIO` read and write, and `SHOW` and `SET SECURITY`. |
| `CREATE`, `DELETE` with `/CLASS=DEVICE` | A mailbox made or deleted. |
| `ACL` | Access to any object whose ACL has an alarm ACE that matches it, `(ALARM=SECURITY,ACCESS=access+condition)`. |
| `MOUNT` | A volume mounted or dismounted. |
| `BREAKIN=(type,...)` | The start of break-in evasion, and each login it refuses, by the kind of source (`LOCAL` for the console, `NETWORK`). |

Each `SET AUDIT` raises an alarm of its own, "Security alarm state
set", which can't be disabled. With `/ENABLE` and `/DISABLE` on one
command, `/DISABLE` is carried out last, and each raises its alarm. Without SECURITY, the command is refused with
`%SYSTEM-F-NOSECURITY`.

```text
$ SET AUDIT/ALARM/ENABLE=ACCESS=FAILURE/CLASS=DEVICE
$ SET AUDIT/ALARM/ENABLE=(ACCESS=(SUCCESS:WRITE),DELETE)/CLASS=DEVICE
```

Enable only what you will read. `ACCESS=SUCCESS` reports every read and
write of every device. A user may put an alarm ACE on an object they
control, their own terminal among them, and raise alarms with it while
ACL is enabled; `SET AUDIT/ALARM/DISABLE=ACL` stops them, and the alarms
of your own ACEs with them.

#### SHOW AUDIT

```text
SHOW AUDIT [/ALARM] [/AUDIT] [/ALL] [/[NO]OUTPUT[=file]]
```

`SHOW AUDIT` displays the security events that are enabled, the
alarms' (`/ALARM`), the audits' (`/AUDIT`), or both (the default), and
requires the SECURITY privilege. `/ALL` displays the audit server's
settings too, before the events. `/OUTPUT` writes the display to a file
(`SHOW.LIS` by default).

```text
$ SHOW AUDIT/ALARM
System security alarms currently enabled for:
  ACL
  Authorization
  Audit:         illformed
  Breakin:       dialup,local,remote,network,detached
  Logfailure:    batch,dialup,local,remote,network,subprocess,detached
  DEVICE access:
    Failure:     read,write,physical,logical,control
```

#### SET PASSWORD

```text
SET PASSWORD
```

`SET PASSWORD` changes the password of the account you are logged in
to. It asks for your old password and then for the new one twice. It
does not show what you type at these prompts, and the Up arrow does not
recall it (Up ends a prompt, as Return does):

```text
$ SET PASSWORD
Old password:
New password:
Verification:
$
```

An account that has no password, such as SYSTEM's on a new system,
takes an empty old password: press Return at the first prompt. Ctrl/Z
at any prompt leaves the password unchanged. So does Ctrl/Y in a
session of a multiuser system, where the terminal displays Interrupt
first. When the verification
differs from the new password, the command displays
`%SET-I-PWDNOTVER` and asks for the verification again.

A password has at least the account's minimum number of characters
(AUTHORIZE's `/PWDMINIMUM`: 6 for a new account, 8 for SYSTEM) and at
most 32: letters, digits, dollar signs, and underscores. Case does not
matter, and govax drops any blanks that you type in it. The new
password must be different from the old one, and from the passwords
in the account's history (see "Password and account expiration" in [Accounts and logging in](#accounts-and-logging-in)).

The command asks for all three passwords before it checks any, as VMS
does. It checks the new password first: its length, then its
characters, then whether it is easy to guess. It checks the old password
only when the new one passes those checks, so a wrong old password with
a short new one reports the length. It compares the new password with
the present one and with the history last, so a wrong old password with
a new one that the history holds reports the old password. When the
password is changed, the command displays nothing; the change also ends
the password's pre-expiration and clears the PWD_EXPIRED flag. Otherwise it leaves the
password unchanged and displays why:

| Message | The reason |
| ------- | ---------- |
| `%SET-F-INVPWDLEN, password length must be between 6 and 32 characters; password not changed` | The new password is shorter than the account's minimum, which the message names, or longer than 32 characters. |
| `%SET-F-PWDSYNTAX, illegal password syntax` | The new password has a character that a password cannot have. |
| `%SYSTEM-F-PWDWEAK, password is too easy to guess; please choose another string` | The new password has the username in it, or is the username backwards. |
| `%SYSTEM-F-PWDINDIC, password found in system dictionary; please choose another string` | The new password is in govax's password dictionary, a list of the passwords that guessers try first, such as PASSWORD1, WELCOME, QWERTY, SYSTEM, or MANAGER. |
| `%SET-F-PWDNOTVAL, old password validation error; password not changed` | The old password is wrong. |
| `%SET-F-PWDNOTDIF, new password must be different from current password` | The new password is the old one. |
| `%SYSTEM-F-PWDINHIS, password found in history list; please choose a new password` | The new password is in the account's history. |

An account that has the DISPWDDIC flag is not held to the PWDWEAK and
PWDINDIC checks, and neither is a password that AUTHORIZE assigns.

Each prompt waits 30 seconds for its password. If you type nothing in
that time, the command ends with `%RMS-F-TMO, timeout period expired`,
and the password is unchanged.

An account
that has the LOCKPWD flag cannot change its password
(`%SET-F-PWDLOCKED`); its administrator changes it with AUTHORIZE's
`MODIFY/PASSWORD`. In a batch job, the command reads the three passwords
from the lines that follow it in the procedure; with none, it does
nothing. `HELP SET PASSWORD` lists every message. VMS's `/GENERATE`,
`/SECONDARY`, and `/SYSTEM` qualifiers are not provided.

#### SET PROCESS

```text
SET PROCESS/PRIVILEGES=(privilege[,...])     ! NOname turns one off
SET PROCESS/NAME=name
SET PROCESS [process-name] [/IDENTIFICATION=pid] [/PRIORITY=n] [/SUSPEND] [/RESUME]
SHOW PROCESS/PRIVILEGES
```

`/PRIVILEGES` enables and disables the privileges of your process
(`ALL` and `NOALL` are accepted). The SYSTEM account is authorized for
every privilege. Disabling BYPASS, SYSPRV, GRPPRV, and READALL makes
file protection apply to the SYSTEM account.

The other qualifiers change the priority of a process, or suspend or
resume it. They apply to your process by default. Changing another
process requires GROUP or WORLD (`%SET-E-NOTSET, error modifying
00000130` and `-SYSTEM-F-NOPRIV`), and setting a priority above your
base priority requires ALTPRI. See [Privileges](#privileges) in section
11 for a complete description.

`/NAME` renames your process. The name can be 1 to 15 characters long.
A name without quotation marks is converted to uppercase. A name in
quotation marks keeps its case and can contain spaces. The name must
not belong to another process in your UIC group. Only your own process
can be renamed. A login procedure often sets the name, so that `SHOW
USERS` and `SHOW SYSTEM` distinguish one session from another:

```text
$ SET PROCESS/NAME='F$EDIT(F$GETJPI("","USERNAME"),"TRIM")'_'F$GETJPI("","TERMINAL")'
$ SET PROCESS/NAME=BOB
%SET-E-NOTSET, error modifying process name
-SYSTEM-F-DUPLNAM, duplicate name
$ SET PROCESS/NAME=ABCDEFGHIJKLMNOP
%SET-E-NOTSET, error modifying process name
-SYSTEM-F-IVLOGNAM, invalid logical name
```

The first command names the process for its user and terminal, for
example `ALICE_TTA1:`. `F$EDIT` removes the spaces that pad the
username to 12 characters. If the command also names another process,
by name or with `/IDENTIFICATION`, it reports `%SET-F-OWNPROC`.

#### INSTALL

```text
INSTALL ADD file [/PRIVILEGED=(privilege[,...])] [/OPEN] [/SHARED] [/HEADER_RESIDENT] ...
INSTALL LIST [file] [/FULL]
INSTALL REMOVE file
```

Maintains the known file list. An image that is installed with
`/PRIVILEGED` runs with the specified privileges regardless of who runs
it. ADD and REMOVE require CMKRNL. An image linked with traceback
(LINK's default) can't be installed with `/PRIVILEGED`,
`/EXECUTE_ONLY`, or `/RESIDENT`; link it `/NOTRACEBACK`:

```text
$ INSTALL ADD DUA1:[TOOLS]SETNAME/PRIVILEGED=SYSNAM
%INSTALL-E-FAIL, failed to CREATE entry for DISK$WORK:<TOOLS>SETNAME.EXE
-INSTALL-E-IMGTRACED, /TRACEBACK image cannot be a privileged, execute_only, or resident image
```

See [Privileges](#privileges) and `HELP INSTALL`.

#### SET TERMINAL

```text
SET TERMINAL [device] [/WIDTH=n] [/PAGE=n] [/DEVICE_TYPE=type] [/INQUIRE[=OLD]] [/[NO]PERMANENT] [/[NO]characteristic ...]
```

Changes the characteristics of the terminal as programs see them
(through `IO$_SENSEMODE`, `F$GETDVI`, and `SHOW DEVICES/FULL`). It does
not change the host's terminal window. `/PERMANENT` requires LOG_IO or
PHY_IO. `HELP SET TERMINAL` lists the characteristics.

The terminals that govax drives obey these characteristics: the
console, in single-user govax and in a multiuser system ([A multiuser
system](#a-multiuser-system)), and every session's terminal. The
characteristics are the following:
`/[NO]LINE_EDITING`, `/INSERT` and `/OVERSTRIKE`, `/[NO]TYPE_AHEAD`,
`/WIDTH` and `/[NO]WRAP`, `/[NO]LOWERCASE`, `/[NO]TAB`, `/[NO]TTSYNC`
(Ctrl/S and Ctrl/Q), `/[NO]ESCAPE`, and `/[NO]PASTHRU`. A change takes
effect at the next read or write.

`/DEVICE_TYPE` sets the terminal type. A type of the VT100 series
(VT100, VT101, VT102, VT105, VT125, VT131, or VT132) also gets the
VT100's default characteristics, as on VMS. These include 80 columns,
24 lines, ANSI_CRT, and no EIGHT_BIT or HOSTSYNC. Qualifiers that you
give in the same command override these defaults. For any other type,
only the type changes.

`/INQUIRE` asks the terminal what it is, as on VMS: the terminal
becomes a VT100, and its width and page length become the size of its
window, the host terminal window that govax runs in or an SSH client's.
`/INQUIRE=OLD` sets 80 columns by 24 lines instead, as VMS did before
Version 6.2. Qualifiers that you give in the same command override what
the inquiry sets. A terminal that can't answer, such as the console when
govax's input or output isn't a terminal, is left as it was. Every
login makes the same inquiry, the console's in single-user govax
included, so a window of 150 columns has a terminal 150 columns wide
from the start; after a window is resized, govax gives the terminal the
new size by itself.

```text
$ SET TERMINAL/WIDTH=100
$ SET TERMINAL/INQUIRE
$ WRITE SYS$OUTPUT F$GETDVI("TT","DEVBUFSIZ")
150
```

`/NOBROADCAST` keeps every broadcast message from the terminal, such as
the messages of `REPLY` and OPCOM. `/BROADCAST` lets them through again
(see [SET BROADCAST and SHOW
BROADCAST](#set-broadcast-and-show-broadcast)).

A terminal has two sets of characteristics. The *current* set is the
one that programs see. The *permanent* set is the one that the terminal
returns to when a session ends, and the one that the next session at
that terminal starts from. `SET TERMINAL` changes the current set.
`SET TERMINAL/PERMANENT` changes the characteristics that you name in
the permanent set, and then makes the current set a copy of the
permanent one, as VMS does: on a console whose permanent type is LA36,
`SET TERMINAL/PERMANENT/WIDTH=100` leaves the current set an LA36 that
is 100 columns wide. A session that starts at the terminal still gets
the type VT100 and the size of the client's window.

#### SHOW TERMINAL

```text
SHOW TERMINAL [device] [/BRIEF] [/FULL] [/PERMANENT] [/OUTPUT[=file]]
```

`SHOW TERMINAL` displays the characteristics of your terminal, or of
the terminal that you name, in the layout of VMS 7.1:

```text
$ SHOW TERMINAL
Terminal: _TTA0:      Device_Type: VT100         Owner: SYSTEM

   Input:    9600     LFfill:  0      Width:  80      Parity: None
   Output:   9600     CRfill:  0      Page:   24      

Terminal Characteristics:
   Interactive        Echo               Type_ahead         No Escape
   Hostsync           TTsync             Lowercase          Tab
   Wrap               Scope              No Remote          Eightbit
   Broadcast          No Readsync        No Form            Fulldup
   No Modem           No Local_echo      No Autobaud        No Hangup
   No Brdcstmbx       No DMA             No Altypeahd       Set_speed
   No Commsync        Line Editing       Overstrike editing No Fallback
   No Dialup          No Secure server   No Disconnect      No Pasthru
   No Syspassword     No SIXEL Graphics  No Soft Characters No Printer Port
   Numeric Keypad     ANSI_CRT           No Regis           No Block_mode
   Advanced_video     Edit_mode          DEC_CRT            DEC_CRT2
   No DEC_CRT3        No DEC_CRT4        No DEC_CRT5        No Ansi_Color
   VMS Style Input
```

govax's terminals have no line speed. Each terminal shows 9600, with
no fill characters and no parity. The display of a terminal that
another user owns omits the speeds, the width, and the page length. A
terminal unit where no one is logged in shows `Owner: No Owner`.

- `/BRIEF` displays the speed, page length, and width on one line, and
  12 of the characteristics:

  ```text
  $ SHOW TERMINAL/BRIEF
  Terminal: _TTA0:      Device_Type: VT100         Owner: ALICE

  Terminal Characteristics:
     Speed:   9600      Page:  24          Width: 80
     No Remote          Hostsync           TTsync
     No Modem           Broadcast          Wrap
     No Hangup          No Disconnect      Overstrike editing
     No Dialup          Numeric Keypad     Line Editing
  ```

- `/PERMANENT` displays the permanent characteristics instead of the
  current ones (see [SET TERMINAL](#set-terminal)). It requires LOG_IO
  or PHY_IO.
- `/OUTPUT` writes the display to a file. The default file name is
  `SHOW.LIS`.

A device that is not a terminal is reported as
`%SYSTEM-F-IVDEVNAM`, and a device that doesn't exist as
`%SYSTEM-W-NOSUCHDEV`.

#### SET BROADCAST and SHOW BROADCAST

```text
SET BROADCAST=(class[,...])
SHOW BROADCAST
```

A broadcast message has a class, which tells what sent it (see
[Messages between the operator and
users](#messages-between-the-operator-and-users)). `SET BROADCAST`
chooses the classes that your terminal displays. Put `NO` before a
class to turn it off. `ALL` turns every class on, and `NONE` turns every
class off. The classes are GENERAL, PHONE, MAIL, QUEUE, SHUTDOWN,
URGENT, DCL, OPCOM, and USER1 to USER16. `SHOW BROADCAST` displays the
classes that are off:

```text
$ SHOW BROADCAST
Broadcasts are enabled for all classes
$ SET BROADCAST=(NOQUEUE,NODCL)
$ SHOW BROADCAST
Broadcasts are currently disabled for:
    QUEUE
    DCL
$ SET BROADCAST=ALL
```

The setting lasts until you log out. Each login starts with every
class on. `SET TERMINAL/NOBROADCAST` keeps every class from the
terminal, whatever the setting of `SET BROADCAST`. In a batch job, which
has no terminal, both commands fail with `%SET-W-READERR` (or
`%SHOW-W-READERR`) and `NOTTERM`.

#### REPLY

```text
REPLY "text" {/ALL | /USERNAME[=(name[,...])] | /TERMINAL=(terminal[,...])}
      [/BELL] [/URGENT | /SHUTDOWN] [/[NO]NOTIFY]
REPLY [/ENABLE[=(class[,...])] | /DISABLE[=(class[,...])] | /STATUS]
REPLY [/LOG | /NOLOG]
REPLY "text" {/TO=n | /PENDING=n | /ABORT=n | /INITIALIZE_TAPE=n | /BLANK_TAPE=n}
```

`REPLY` sends a message to the terminals of users. Every message that
`REPLY` sends requires the OPER privilege, even a message to your own
terminal. Without OPER, the command reports `%OPCOM-F-NOOPER`.

- `/ALL` sends the message to every terminal that has a session.
- `/USERNAME=name` sends it to each terminal where that user is logged
  in. `/USERNAME` without a name sends it to every user's terminal.
- `/TERMINAL=name` sends it to the terminal that you name.
- `/BELL` rings the bell at each terminal: once, twice with
  `/URGENT`, and three times with `/SHUTDOWN`.
- `/URGENT` and `/SHUTDOWN` change the header of the message, and its
  class.
- `/NONOTIFY` omits the notice of who received the message.

```text
$ REPLY/USERNAME=ALICE "The system goes down at noon."
User ALICE has been notified on GOVAX.
$ REPLY/ALL/URGENT/BELL "Log off now, please."

*URGENT* message on GOVAX from user SYSTEM at _GOVAX$OPA0:   00:29:19
Log off now, please.

3 terminals have been notified on GOVAX.
```

ALICE's terminal displays the first message under a header that names
the sender:

```text
$

Reply received on GOVAX from user SYSTEM at _GOVAX$OPA0:   00:29:19
The system goes down at noon.

$
```

The message is a broadcast of class GENERAL (URGENT with `/URGENT`, and
SHUTDOWN with `/SHUTDOWN`). A terminal that turned the class off, or
that is set `/NOBROADCAST`, does not display it and is not counted as
notified. A `REPLY` that reaches no terminal displays nothing.

A message can hold a bell, a tab, a line feed, and a carriage return.
`REPLY` sends a period in place of any other control character, such as
an escape, so a message can't change the settings of the terminal that
displays it. A null ends the message.

**Operator terminals.** The other qualifiers make requests of OPCOM,
the operator communication process, and OPCOM answers at your terminal.
Each requires OPER, except `/STATUS`. If OPCOM refuses a request,
it answers `An illegal operator request was made`:

```text
$ REPLY/ENABLE=TAPES
%%%%%%%%%%%  OPCOM   7-DEC-2026 00:29:50.48  %%%%%%%%%%%
An illegal operator request was made

$ SET PROCESS/PRIVILEGE=OPER
$ REPLY/ENABLE=TAPES
%%%%%%%%%%%  OPCOM   7-DEC-2026 00:29:50.49  %%%%%%%%%%%
Operator _GOVAX$TTA1: has been enabled, username CAROL

%%%%%%%%%%%  OPCOM   7-DEC-2026 00:29:50.49  %%%%%%%%%%%
Operator status for operator _GOVAX$TTA1:
TAPES

```

- `/ENABLE=class` makes your terminal an operator terminal for the
  classes that you name, or, without a class, for every class. The
  classes are CENTRAL, PRINTER, TAPES, DISKS, DEVICES, CARDS, NETWORK,
  CLUSTER, SECURITY, REPLY, SOFTWARE, LICENSE, and OPER1 to OPER12.
  SECURITY also requires the SECURITY privilege.
- `/DISABLE=class` turns classes off, and `/DISABLE` without a class
  makes the terminal an ordinary terminal again. Without the SECURITY
  privilege, `/DISABLE` leaves SECURITY enabled, and OPCOM answers with
  the status message.
- `/STATUS` displays the classes that your terminal is enabled for, and
  the requests that are waiting for an answer. At a terminal that isn't
  an operator terminal, OPCOM answers
  `An illegal operator request was made`.
- `/LOG` closes the operator log file, `SYS$MANAGER:OPERATOR.LOG`, and
  starts a new version. `/NOLOG` closes it and starts none, so that
  nothing is logged until the next `REPLY/LOG`.
- `/TO=n` answers request `n` with the text and completes the request.
  `/PENDING=n` sends the text and leaves the request waiting.
  `/ABORT=n` refuses the request. If no request `n` is waiting, OPCOM
  answers `No such request`.
- `/INITIALIZE_TAPE=n` and `/BLANK_TAPE=n` answer a tape volume set's
  request for a new volume (`MOUNT new relative volume`): the reel in
  the drive, one that may be initialized or a blank one, is initialized
  with the text as its label, and the request is completed.
  `/BLANK_TAPE` also requires the VOLPRO privilege. See the volume
  sets in "Files on a tape" (6.2).

The console is an operator terminal from the start, for every class
except REPLY and SOFTWARE, and it stays one when you log in again. Any
other terminal is an operator terminal only until its session ends. In
a batch job, the operator qualifiers do nothing. `/TEMPORARY`, `/WAIT`,
and `/NODE` are accepted and change nothing.

#### REQUEST

```text
REQUEST "text" [/TO=(class[,...])] [/REPLY]
```

`REQUEST` sends a message to the operators: to each operator terminal
that is enabled for a class that `/TO` names (CENTRAL by default). The
message names your terminal, or, in a batch job, your process. OPCOM
replaces each control character in the text with `?`, and each tab with
a space:

```text
%%%%%%%%%%%  OPCOM   7-DEC-2026 00:29:50.49  %%%%%%%%%%%
Message from user ALICE on GOVAX
_GOVAX$TTA0:, Tape BACK01 is ready.

```

With `/REPLY`, the message is a numbered request, and `REQUEST` waits
for an operator's answer. It displays each answer as it arrives, and
ends when the operator completes or refuses the request:

```text
$ REQUEST/REPLY/TO=TAPES "Please mount tape BACK01."
%OPCOM-S-OPRNOTIF, operator has been notified, waiting... 00:29:19.41
%OPCOM-S-OPREPLY,
In a few minutes.
00:29:19.41, request 1 is pending by operator _GOVAX$OPA0:

%OPCOM-S-OPRNOTIF, operator has been notified, waiting... 00:29:19.41
%OPCOM-S-OPREPLY,
Mounted.
00:29:19.41, request 1 was completed by operator _GOVAX$OPA0:

$
```

The operator's terminal displays `Request 1, from user ALICE on GOVAX`,
and the operator answered with `REPLY/PENDING=1 "In a few minutes."`
and `REPLY/TO=1 "Mounted."`.

While `REQUEST/REPLY` waits, press Ctrl/C to send the operators another
message. At the prompt `REQUEST - Message?`, type the message, or press
Ctrl/Z to cancel the request.

A message that no operator terminal is enabled for is displayed
nowhere, but it is still written to the operator log file. A request
that no operator terminal is enabled for still takes the next request
number, and ends at once, with the answer `No operator coverage for
request n`.

#### WAIT

```text
WAIT delta-time                  ! WAIT 00:00:05
```

Suspends the process for the specified time. Other processes run in the
meantime. Ctrl/C or Ctrl/Y ends the wait. The system time advances by
the length of the wait under either of the govax clock modes (see Time
in section 15.2).

### 6.7 Batch queues

A *batch job* consists of one or more command procedures that run
without a terminal. You submit the procedures to a *batch queue* with
`SUBMIT`. When the job's scheduled time arrives and the queue has
capacity, the job runs as a detached process that is logged in to your
account, and its output is written to a log file. While the job runs,
you can continue working, end your session, or log in as a different
user. You can also wait for the job, examine it, change it, or delete
it.

```text
START/QUEUE/MANAGER                       STOP/QUEUE/MANAGER
INITIALIZE/QUEUE/BATCH [/START] [/JOB_LIMIT=n] [/BASE_PRIORITY=n]
      [/OWNER_UIC=uic] [/PROTECTION=code] [/RETAIN[=ERROR]]
      [/CPUDEFAULT=t] [/CPUMAXIMUM=t] [/WSDEFAULT=n] ... queue
START/QUEUE queue                         SET QUEUE [attributes] queue
STOP/QUEUE [/NEXT | /RESET] queue         DELETE/QUEUE queue
SHOW QUEUE [/FULL] [/ALL] [/BATCH] [/OUTPUT=file] [queue]
DEFINE/CHARACTERISTIC name number         DELETE/CHARACTERISTIC name
SHOW QUEUE/CHARACTERISTICS [name]
SUBMIT [/QUEUE=queue] [/AFTER=time] [/HOLD] [/PARAMETERS=(p1,...)]
      [/NAME=name] [/LOG_FILE=file | /NOLOG_FILE] [/NOPRINTER]
      [/USER=username] [/RESTART] [/RETAIN=...] [/NOTIFY] ... file[,...]
SHOW ENTRY [n]                            SET ENTRY [qualifiers] n
DELETE/ENTRY=n [/LOG] [queue]             STOP/QUEUE/ENTRY=n queue
SYNCHRONIZE [name] [/ENTRY=n] [/QUEUE=queue]
SET RESTART_VALUE=string                  (in a job)
```

#### The queue manager and the queue database

Queues and their jobs are stored in the *queue database*, a host file
(named by `vax.queue.file`; the default is `qman.json` in the root
directory of the profile). They
therefore persist from one govax session to the next, as VMS queues
persist across reboots.

`START/QUEUE/MANAGER` (which requires OPER and SYSNAM) starts the
*queue manager*, the component of govax that decides which job runs and
when. After you start it, the queue manager starts automatically in
every session, after STARTUP.COM, until you enter `STOP/QUEUE/MANAGER`.
Only one govax session at a time can run the queue manager. A second
session that uses the same database can display the queues, but any
command that changes them fails with `%JBC-E-QMANNOTSTARTED`. The
console and the [host log](#which-session-has-a-file-the-host-log) name
the process that runs the queue manager.

On VMS, the queue manager and the job controller are separate
processes. In govax they are Go code within the session, which is why
`SHOW SYSTEM` doesn't list a `QUEUE_MANAGER` or `JOB_CONTROL` process.

You create a queue once with `INITIALIZE/QUEUE/BATCH` (which requires
OPER) and start it with `START/QUEUE`, or with the `/START` qualifier
when you create it. When the queue manager starts in the next session,
each queue comes back as you left it: a queue that was started is
started again, and one that you stopped stays stopped. To have every
queue come back stopped instead, as VMS's queues come back after a
reboot, set `vax.queue.autostart` to false; a site then starts its
queues in SYSTARTUP_VMS.COM. The supplied version of that file contains
a commented-out block for this purpose, which starts the queue manager
and creates and starts `SYS$BATCH`, the default queue for `SUBMIT`.

The attributes of a queue are set by these qualifiers, and `SET QUEUE`
changes them:

- `/JOB_LIMIT` sets the number of jobs that can run in the queue at
  the same time (the default is 1).
- `/BASE_PRIORITY` sets the priority of the queue's jobs.
- `/CPUDEFAULT` and `/CPUMAXIMUM` set the CPU time limits of the jobs,
  and `/WSDEFAULT`, `/WSQUOTA`, and `/WSEXTENT` set their working set
  sizes.
- `/CHARACTERISTICS=(c,...)` gives the queue a set of *characteristics*,
  each a number from 0 to 127 or a name that `DEFINE/CHARACTERISTIC`
  gave one, and replaces any set it had; `/NOCHARACTERISTICS` removes
  them. `SHOW QUEUE/FULL` lists them by number.

`DEFINE/CHARACTERISTIC name number` (which requires OPER) gives a
characteristic number a name: 1 to 31 letters, digits, dollar signs,
and underscores, at least one of them a letter. A number has only one
name. To rename a characteristic, delete it with
`DELETE/CHARACTERISTIC` and define it again; a characteristic that a
queue has can't be deleted. `SHOW QUEUE/CHARACTERISTICS` lists the
names and their numbers. On VMS, a job submitted with
`/CHARACTERISTICS` waits for a queue that has all of them; govax's
`SUBMIT` doesn't take that qualifier, so a queue's characteristics are
for programs to ask about (with `$GETQUI` or `F$GETQUI`).

```text
$ DEFINE/CHARACTERISTIC BLUE_INK 7
$ INITIALIZE/QUEUE/BATCH/CHARACTERISTICS=(BLUE_INK,12) PRINT_BATCH
$ SHOW QUEUE/FULL PRINT_BATCH
Batch queue PRINT_BATCH, stopped
  /BASE_PRIORITY=4 /CHAR=(7,12) /JOB_LIMIT=1 /OWNER=[SYSTEM] /PROTECTION=(S:M,
  O:D,G:R,W:S)
$ SHOW QUEUE/CHARACTERISTICS
Characteristic name             Number
-------------------             ------
BLUE_INK                             7
$ DELETE/CHARACTERISTIC BLUE_INK
%DELETE-E-NOTDELETED, error deleting BLUE_INK
-JBC-E-REFERENCED, existing references prevent deletion
```

`STOP/QUEUE` *pauses* a queue; its jobs are suspended until you enter
`START/QUEUE`. `STOP/QUEUE/NEXT` stops the queue after the running jobs
finish, and `STOP/QUEUE/RESET` stops the queue immediately and ends the
running jobs. You must stop a queue with `/NEXT` or `/RESET` before you
can delete it with `DELETE/QUEUE`.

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
  Charged CPU time:           0 00:00:00.00   Elapsed time:     0 00:00:00.00
```

In this example, `BUILD.COM` contains three lines: `WRITE SYS$OUTPUT
"Building ", P1, " and ", P2`, `SHOW SYMBOL P2`, and `WRITE SYS$OUTPUT
"Mode: ", F$MODE()`. The first job ran immediately and had finished by
the time `SHOW QUEUE` ran. `SYNCHRONIZE` waited for the job (which, in
this case, had already ended) and set `$STATUS` to the job's final
status, so that a procedure can act on the outcome of a job.

A job has the following characteristics:

- **Files.** `SUBMIT` accepts one or more procedures, which run in
  order as one job. The job identifies each procedure by its file ID,
  so a later version of the file doesn't replace the submitted one.
  `/PARAMETERS` supplies P1 through P8.
- **Start time.** A job starts immediately if the queue is started and
  has capacity. With `/AFTER=time`, the job doesn't start before the
  specified time (`TOMORROW` means the next midnight). With `/HOLD`,
  the job doesn't start until you enter `SET ENTRY/RELEASE`, which can
  also release a job before its `/AFTER` time. Waiting jobs are ordered
  by `/PRIORITY` and then by submission time.
- **Identity.** The job logs in to your account, with your privileges
  and quotas, and runs the login procedures (SYS$SYLOGIN and then the
  account's LOGIN.COM) with verification on. It runs as a detached
  process named `BATCH_n`.
  The process holds the rights identifier BATCH, and `F$MODE()` returns
  `BATCH`. `/USER` runs the job under a different account and requires
  CMKRNL.
- **Log file.** By default, the log is `SYS$LOGIN:name.LOG` for the
  account that the job runs under. Each run creates a new version,
  which ends with the LOGOUT accounting report. `/LOG_FILE` names a
  different file, and `/NOLOG_FILE` suppresses the log. When the job
  ends, its log is printed on the queue that `/PRINTER` names, or on
  `SYS$PRINT` if it exists, and deleted after it prints unless you
  give `/KEEP` ([6.12 Printing](#612-printing)). `/NOPRINTER` keeps
  the log without printing it, as does having no queue to print on.
- **Verification.** A batch job starts with verification on, so its log
  shows each command line along with its output. The login procedures
  run with verification on too, and the setting they leave is the one
  the first file starts with. Each later file starts with verification
  on. The supplied `SYLOGIN.COM`, and the `LOGIN.COM` that `ADDUSER`
  writes, turn verification off on their first line and restore it on
  their last line, so their own lines don't appear in the log:

  ```text
  $ v = 'f$verify(0)
  ...
  $ exit 1+0*f$verify(v)
  ```

  To keep a procedure's lines out of the log, give `SET NOVERIFY`, or
  start the procedure with `$ ! 'F$VERIFY(0)'`.
- **Completion.** If a procedure ends with an error or severe error
  status, the job ends with that status. `/NOTIFY` displays a message
  at your terminal when the job ends (`Job NAME (queue SYS$BATCH, entry
  n) completed`, with two bells): on a multiuser system, at every
  terminal where you are logged in, and nowhere if you have logged
  out. It is a broadcast of class QUEUE, which `SET BROADCAST=NOQUEUE`
  turns off. `/RETAIN=ERROR` (or
  `/RETAIN=ALWAYS`) keeps the job in the queue after it ends, where
  `SHOW QUEUE` displays its status, until you delete it with
  `DELETE/ENTRY`.

`SHOW ENTRY` lists your jobs, and `SHOW QUEUE/FULL/ALL` lists every job
and its options. The queue displays wrap their lines at the width of
your terminal, as the examples here do at 80 columns. A line that goes
to a file or a log wraps at 132 columns. `SHOW QUEUE/OUTPUT=file` writes
the display to a file, whose default name is `SHOW.LIS`, and
`/NOOUTPUT` displays nothing. `SET ENTRY` changes a job that isn't running: you can
hold or release it, or change its time, parameters, name, priority, or
log file. If you specify both `/HOLD` and `/RELEASE`, the job is held. `DELETE/ENTRY` deletes a job and, like `STOP/QUEUE/ENTRY`,
ends the job if it is running. With `/LOG`, it reports each job that it
deletes (`%DELETE-I-DELETED, entry 19 aborting or deleted`). `SUBMIT` defines the local symbol `$ENTRY` as
the entry number of the new job, a string. `F$GETQUI` gives a procedure the same
access to queue and job information that `$GETQUI` gives a program
([Lexical functions](#lexical-functions)).

#### Restarting jobs when govax stops

A job that is still running when you end govax can't continue, because
its process ends with the session. At a terminal, govax asks for
confirmation first:

```text
$ LOGOUT
%GOVAX-W-JOBSEXECUTING, 1 batch job executing - ending govax ends it
End them and exit? (Y or N) [N]: Y
%GOVAX-I-JOBSENDED, batch jobs requeued to restart: 1, ended (queue reset): 0
```

A job that was submitted with `/RESTART` is returned to its queue and
runs again when its queue starts in the next session (at once, if the
queue comes back started). Any other job ends
with `%JBC-F-QUERESET`. A restarted job begins again with the procedure
file that it was running. In the restarted job, `$RESTART` is true and
`BATCH$RESTART` is the last value that the job set with `SET
RESTART_VALUE`. A procedure with several steps can use these to resume
at the step it had reached:

```text
$ IF $RESTART THEN GOTO 'BATCH$RESTART'
$ @STEP1
$ SET RESTART_VALUE=STEP2
$ STEP2:
$ @STEP2
```

`STOP/QUEUE/REQUEUE/ENTRY=n` requeues a single job in the same way
while govax is running.

#### Queue protection

A queue is a protected object, like a file. It has an owner
(`/OWNER_UIC`; the default is `[SYSTEM]`), a protection code
(`/PROTECTION`; the default is `(S:M,O:D,G:R,W:S)`), and an ACL. The
access types are:

- **R**ead: see the jobs in the queue.
- **S**ubmit: submit jobs to the queue.
- **M**anage: start, stop, change, or delete the queue, and any job in
  it.
- **D**elete: change or delete a job. When granted through the owner
  category, this applies to your own jobs.

By default, therefore, any user can submit jobs to a queue and change
or delete their own jobs. Only a user with manage access can do more,
and `SHOW QUEUE` displays another user's job as `no privilege`. OPER
grants all access to every queue. `SET SECURITY/CLASS=QUEUE` changes
the security profile of a queue ([SET
SECURITY](#set-security-set-acl-set-file-and-set-protection)). For
example, the following command creates a queue that only group 200 can
use:

```text
$ INITIALIZE/QUEUE/BATCH/OWNER_UIC=[200,0]/PROTECTION=(S:M,O:M,G:S,W)/START GROUP200_BATCH
```

A user in a different group then receives the following error:

```text
$ SUBMIT/QUEUE=GROUP200_BATCH HELLO
%SUBMIT-F-CREJOB, error creating job
-JBC-E-NOPRIV, insufficient privilege or queue protection violation
```

`HELP SUBMIT`, `HELP START /QUEUE`, `HELP INITIALIZE /QUEUE`, and the
related topics list every qualifier. Programs use the queues through
the `$SNDJBC` and `$GETQUI` services (Appendix A), with the `$SJCDEF`
and `$QUIDEF` definitions in MACRO-32 or FORTRAN.

### 6.8 Command procedure control

These commands are described in [section
7](#7-command-procedures-and-the-dcl-language).

| Command | Purpose |
| --- | --- |
| `@file [p1 ... p8]` | Run a command procedure. |
| `EXIT [status]` | End the procedure (or, at the console prompt, end govax). |
| `IF expr THEN command`, `IF`/`THEN`/`ELSE`/`ENDIF` | Execute commands and blocks conditionally. |
| `GOTO label` | Transfer control to a label. |
| `GOSUB label`, `RETURN [status]` | Call a subroutine in the same procedure. |
| `CALL label [p1 ... p8]`, `SUBROUTINE`, `ENDSUBROUTINE` | Call a subroutine at a new command level. |
| `ON condition THEN command` | Specify the action to take when a command fails or when Ctrl/Y is pressed. |
| `SET [NO]ON` | Enable or disable status checking. |
| `CONTINUE` | Resume after Ctrl/Y; otherwise do nothing. |
| `STOP` | End every procedure. |
| `DECK`, `EOD` | Delimit data lines that begin with `$`. |
| `OPEN`, `CLOSE`, `READ`, `WRITE`, `INQUIRE` | Perform file and terminal I/O. |
| `SET VERIFY`, `SET PREFIX` | Display the lines of a procedure as they run. |
| `SET CONTROL=Y`, `SET NOCONTROL=Y` | Enable or disable Ctrl/Y. |
| `LOGOUT` | End govax, even from inside a procedure, and report the logout (with `/FULL`, include accounting information). |

### 6.9 Information

| Command | Displays |
| --- | --- |
| `SHOW DEFAULT` | The default device and directory. |
| `SHOW DEVICES` | The devices. |
| `SHOW LOGICAL`, `SHOW TRANSLATION` | Logical names. |
| `SHOW SYMBOL` | DCL symbols. |
| `SHOW SYSTEM`, `SHOW PROCESS` | Processes. |
| `SHOW MEMORY [/FILES [/FULL]]` | Physical memory and the address regions. With paging on, also the page lists, page faults, and the page file. |
| `SHOW WORKING_SET` | The working set limit, quota, and extent of the process. |
| `SHOW VERSION` | The version of the microkernel. |
| `SHOW TIME`, `SHOW DAYTIME` | The system date and time, to the second. |
| `SHOW RADIX` | The numeric radix of the console. |
| `SHOW DEBUG` | The debugging switches. |
| `HELP [topic ...]` | The built-in help text or, with `/LIBRARY=`, the text of a help library, displayed as VMS HELP displays it (`/[NO]PROMPT`, `/[NO]INSTRUCTIONS`, `/[NO]LIBLIST`, `/[NO]LIBRARY`, `/[NO]USERLIBRARY`, `/[NO]OUTPUT`, `/[NO]PAGE`). |

### 6.10 The machine and the console

These commands operate on the emulated machine itself, not on VMS
objects. STARTUP.COM uses most of them. You need them only if you want
to change how the machine is configured.

| Command | Purpose |
| --- | --- |
| `INITIALIZE/VAX pages` | Set the size of physical memory to `pages` 512-byte pages and clear the machine. The count is interpreted in the console radix, which is hexadecimal by default; write `^D16384` for a decimal value. |
| `INITIALIZE/MEMORY [/P0=n] [/P1=n] [/S0=n] [/KSP=n] [/ESP=n] [/SSP=n] [/ISP=n] [/[NO]PAGING]` | Build the page tables for the address regions and turn memory management on (section 15). |
| `DEBUG` | Start the debugger on the machine in its current state (section 12). `DEBUG/SYSTEM`, or `SYSDEBUG`, starts the machine debugger. |
| `SET WORKING_SET [/LIMIT=n] [/QUOTA=n] [/EXTENT=n]` | Change the working set values of your process. |
| `SET QUANTUM n` | Set the number of instructions between clock ticks in instruction-count mode. |
| `SET RADIX DECIMAL\|HEXADECIMAL` | Set the console radix for machine expressions (the default is hexadecimal). |
| `SET PROMPT[="text"] [/PERMANENT]` | Change the prompt of your process (with no text, restore the default). With `/PERMANENT`, a govax qualifier that requires `SYSPRV`, also save it in the configuration (`vax.console.prompt`), so that the console starts with it later. |
| `SET DEBUG [NO]switch` | Set the internal tracing switches. |
| `TIME command` | Run a command and report how long it took. |

The debugger provides the commands that display the console's string
pool (`SHOW STRING_POOL`) and empty it (`CANCEL STRINGS`).

### 6.11 Recalling commands

```text
RECALL [n | text]
RECALL/ALL [text]      RECALL/PAGE
RECALL/ERASE           RECALL/INPUT=file      RECALL/OUTPUT=file
```

DCL keeps the commands that you type at the terminal in a recall
buffer of 254 commands, the newest numbered 1. The reply that you type
to an `INQUIRE` is kept too. `RECALL` itself is never kept.

`RECALL` does not run the command that it finds. It places the command
after the next prompt, where you can edit it before you press Return.
The up arrow and Ctrl/B recall commands one at a time instead.

| Form | Effect |
| --- | --- |
| `RECALL n` | Recall command number `n`. A number past the end of the buffer recalls the oldest command. |
| `RECALL text` | Recall the newest command that starts with `text`, in either case. |
| `RECALL` | The same as `RECALL 1`. |
| `/ALL [text]` | List the commands with their numbers, newest first: all of them, or those that start with `text`. |
| `/PAGE` | List them as `/ALL` does, a screen at a time. |
| `/ERASE` | Empty the buffer. Do this after you type a password where it could be recalled. |
| `/OUTPUT=file` | Write the commands to a new file, oldest first. The default file type is `.LIS`. |
| `/INPUT=file` | Add the lines of a file to the buffer, its last line becoming command 1. |

For example:

```text
$ SHOW DEFAULT
...
$ DIRECTORY/SIZE
...
$ SHOW TIME
   5-DEC-2026 21:40:52
$ RECALL/ALL
  1 SHOW TIME
  2 DIRECTORY/SIZE
  3 SHOW DEFAULT
$ RECALL/ALL SH
  1 SHOW TIME
  3 SHOW DEFAULT
$ RECALL 2
$ DIRECTORY/SIZE
```

At the console, the recall buffer is the history of the `$` prompt,
which govax keeps from one session to the next (see [Your first
session](#your-first-session)). `RECALL` numbers the newest 254
commands, but the up arrow reaches the whole history. `/ERASE` also
empties the history file. The file never holds a command that has a
`/PASSWORD` value or a reply to INQUIRE, although the buffer of the
session does. At a multiuser system's console, where users
log in in turn, each login has its own account's history (see [Logging
in at the console](#logging-in-at-the-console)).

When text matches no command, `RECALL` reports the following:

```text
%DCL-W-CMDNOTFND, command not found - use RECALL/ALL to display saved commands
```

When the buffer is empty, `RECALL n` does nothing.

### 6.12 Printing

govax has eight line printers, `LPA0:` to `LPA7:`. A printer prints on
the host: govax writes the pages of a job's files, with their flag,
burst, and trailer pages, into a host file, and then runs a host
command, such as `lp`, that prints it. You enter files in a *printer
queue* with `PRINT`, and the queue's symbiont prints them one job at a
time, as on VMS. The queues, their jobs, and the forms are kept in the
same queue database as the batch queues ([6.7 Batch
queues](#67-batch-queues)), so a job that is still pending when you
stop govax prints in a later session.

```text
INITIALIZE/QUEUE/ON=LPAn: [/START] [/DEFAULT=(...)] [/FORM_MOUNTED=form]
      [/LOWERCASE] [/SEPARATE=(...)] [/RETAIN[=ERROR]] ... queue
INITIALIZE/QUEUE/GENERIC[=(queue,...)] [/START] queue
PRINT [/QUEUE=queue] [/COPIES=n] [/FORM=form] [/HOLD] [/AFTER=time]
      [/FLAG] [/BURST] [/TRAILER] [/FEED] [/NOTE="text"] [/DELETE] ... file,...
SET PRINTER [/[NO]LOWERCASE] [/PAGE=n] [/WIDTH=n] ... LPAn:
SHOW PRINTER LPAn:
DEFINE/FORM form number [/WIDTH=n] [/LENGTH=n] [/STOCK=name] ...
SHOW QUEUE/FORM [/FULL] [form]            DELETE/FORM form
```

`START/QUEUE`, `STOP/QUEUE`, `SET QUEUE`, `DELETE/QUEUE`, `SHOW QUEUE`,
`SHOW ENTRY`, `SET ENTRY`, `DELETE/ENTRY`, and `SYNCHRONIZE` work on a
printer queue as they do on a batch queue. `HELP PRINT`, `HELP
INITIALIZE /QUEUE`, `HELP DEFINE /FORM`, and `HELP SET PRINTER` list
every qualifier.

#### Configuring the printers

Before you print, tell govax how the host prints. Each printer has
three configuration keys: `vax.printer.lpaN.queue`, the host directory
where its files wait; `vax.printer.lpaN.command`, the host command that
prints a file; and `vax.printer.lpaN.banner`, the banner line on the
flag and trailer pages. A printer whose own key isn't set uses the same
key of `vax.printer.default`, so one set of keys configures every
printer ([Printers](#printers)). For example, the following command
prints every file on the host's default printer, and the second makes
`LPA1:` print on a printer named `LAB`:

```text
govax config set vax.printer.default.command="lp %FILE%"
govax config set vax.printer.lpa1.command="lp -d LAB %FILE%"
```

`%FILE%` stands for the host file's path, which govax quotes for the
shell. The command runs under `/bin/sh` (PowerShell on Windows).

A line printer's page is 132 columns by 66 lines, wider than a sheet of
office paper. On macOS and Linux, `lp` prints a text file through
CUPS, whose options can turn the sheet sideways and shrink the
characters and the line spacing so that a whole line printer page,
flag pages included, fits on one sheet. For US Letter paper (8.5 by 11
inches):

```text
govax config set vax.printer.default.command="lp -o media=Letter -o landscape -o cpi=13 -o lpi=8.5 -o page-left=18 -o page-right=18 -o page-top=18 -o page-bottom=18 %FILE%"
```

For A4 paper (210 by 297 mm), which is shorter across when turned
sideways, use `-o media=A4` and `-o lpi=8.75` in their places:

```text
govax config set vax.printer.default.command="lp -o media=A4 -o landscape -o cpi=13 -o lpi=8.75 -o page-left=18 -o page-right=18 -o page-top=18 -o page-bottom=18 %FILE%"
```

`landscape` turns the page sideways. `cpi` is characters per inch: 132
columns at 13 is about 10.2 inches. `lpi` is lines per inch: at 8.5 a
Letter sheet holds 68 lines, and at 8.75 an A4 sheet holds 68, a little
more than a page's 66, so that a full page and its form feed don't
leave a blank sheet. The `page-` options are the margins in points (72
to an inch), a quarter of an inch here. If your printer can't print
that close to the edge, raise them to 24 or 36 and lower `cpi` to 12.5.
`fit-to-page` doesn't apply to a text file. To see what a setting
gives without printing, make a PDF with `cupsfilter`, which runs the
same conversion that `lp` does, and open it:

```text
cupsfilter -m application/pdf -o media=Letter -o landscape -o cpi=13 -o lpi=8.5 -o page-left=18 -o page-right=18 -o page-top=18 -o page-bottom=18 FILE.TXT > preview.pdf
```

The compilers' listings are made for these pages: a FORTRAN or PL/I
listing page has 60 lines (the printer page's 66, which the logical
name `SYS$LP_LINES` can change, less six lines of margin), so it prints
on one sheet with the queue's default `/FEED`, as on VMS.

To try printing without paper, use a command that copies the file to a
directory where you can read it:

```text
govax config set vax.printer.default.command="cp %FILE% ~/printed/"
```

`LPA0:` always exists. `LPA1:` to `LPA7:` exist when one of their own
keys is set when govax starts.

#### Creating a printer queue and printing

A new system has no printer queue, just as it has no batch queue.
`INITIALIZE/QUEUE/ON=` creates one on a printer. `SYS$PRINT` is the
queue that `PRINT` uses unless `/QUEUE` names another:

```text
$ START/QUEUE/MANAGER
$ INITIALIZE/QUEUE/ON=LPA0:/START SYS$PRINT
$ PRINT REPORT.TXT
Job REPORT (queue SYS$PRINT, entry 1) started on SYS$PRINT
```

To create `SYS$PRINT` each time govax starts, remove the `$! ` from the
front of the lines between `print queue: begin` and `print queue: end`
in `SYS$MANAGER:SYSTARTUP_VMS.COM` ([STARTUP.COM and SYSTARTUP_VMS.COM](#startupcom-and-systartup_vmscom)).

A job can be held, delayed, flagged, and given copies and a note. `SHOW
ENTRY` displays it, and `SET ENTRY/RELEASE` lets it print:

```text
$ PRINT/HOLD/COPIES=2/FLAG/NOTE="For the lab" REPORT.TXT
Job REPORT (queue SYS$PRINT, entry 2) holding
$ SHOW ENTRY/FULL 2
  Entry  Jobname         Username     Blocks  Status
  -----  -------         --------     ------  ------
      2  REPORT          SYSTEM            2  Holding
         On idle printer queue SYS$PRINT
         Submitted  9-DEC-2026 22:47:53.53 /FLAG /FORM=DEFAULT
         /NOTE="For the lab" /PRIORITY=100
         File: _GOVAX$DUA1:[SMITH]REPORT.TXT;1 /COPIES=2 /FLAG
$ SET ENTRY/RELEASE 2
```

The host file that the command receives holds what a VMS line printer
prints: the flag page, with the banner, the note, the user name and
the job name in large letters, and the file's name and attributes;
then each copy of the file, a form feed before it; then the trailer
page. A printer prints lower case only when it is set `/LOWERCASE`
(`LPA0:` is, by default; see `SHOW PRINTER`). On a printer set
`/NOLOWERCASE`, as on VMS, lower case prints as upper case.

The flag and trailer pages fit the job's form, as they do on VMS. Each
is as wide as the form and as long as the fewest of the form's pages
that hold its borders and its paragraphs about the file and the job. A
page is never shorter than 34 lines, and it ends six lines above the
end of the last of the form's pages that it takes. The large letters
and the trailer page's `Qualifiers:` lines are printed only where that
leaves room for them:

- On a form of 66 lines, a page has all of them at any width. A name
  too long for the form's width is cut. At 80 columns, the trailer
  page shows `REPORT` for `REPORT.TXT;1`.
- On a form of 66 lines and 132 columns, the flag page has the file's
  name, and under it the type and version, in letters twice as large.
  A narrower or shorter form has them in large letters of the ordinary
  size. They are in one row where the form is wide enough for that
  row. Otherwise the name is in one row and the type and version are
  in the next.
- On a form of 20 lines, each page is two of the form's pages. At 80
  columns the trailer page has the user name in large letters and no
  `Qualifiers:` lines. At 60 columns it has the `Qualifiers:` lines
  and no user name.
- The trailer page says `END OF FILE` in large letters on a form of
  132 columns or more, and `EOF` on a narrower one. A job's trailer
  page says `END OF JOB` on a form of 120 columns or more, and `EOJ`
  on a narrower one.
- A job's flag and trailer pages show the entry number as `JOB 184` in
  large letters, or as `184` on a form too narrow for that. A page
  with too few lines for the number has none.
- A form narrower than the banner has the banner's first columns in
  its borders.

With `/HEADER`, each page of the file begins with a line that has the
file's name, the time that the file was last revised, and the page
number. A form too narrow for all three has no time. One narrower
still has the file's name without its device, and then without its
directory.

#### Forms

A form gives a job its page width, length, and margins, and its paper
stock. A queue prints jobs whose form has the same stock as the form
mounted on it. When such a job starts, its form becomes the queue's
mounted form, which `SHOW QUEUE` displays. `DELETE/FORM` refuses a form
that a queue has mounted (`%JBC-E-REFERENCED`), so a form that a job
has just printed on can't be deleted until the queue prints a job on
another form or an operator mounts one. A job whose form has a
different stock stays pending until an operator mounts it with `SET
QUEUE/FORM_MOUNTED`:

```text
$ DEFINE/FORM WIDE 10/WIDTH=132/LENGTH=66/STOCK=GREENBAR/DESCRIPTION="Wide green-bar paper"
$ PRINT/FORM=WIDE REPORT.TXT
Job REPORT (queue SYS$PRINT, entry 3) pending
     pending status caused by form/stock mismatch
```

#### Generic queues

A *generic queue* holds jobs for a list of printer queues, called its
execution queues, and moves each job to the first of them that can
print it. `/GENERIC` with no list chooses among every printer queue
that hasn't been set `/NOENABLE_GENERIC`:

```text
$ INITIALIZE/QUEUE/GENERIC=(SYS$PRINT)/START ANY_PRINT
$ SHOW QUEUE/FULL ANY_PRINT
Generic printer queue ANY_PRINT
  /GENERIC=(SYS$PRINT) /OWNER=[SYSTEM] /PROTECTION=(S:M,O:D,G:R,W:S)
```

A job keeps its entry number when it moves. govax has no generic batch
queues.

#### When a print fails

When the host command can't start, or exits with a nonzero status, the
job ends with `%GOVAX-E-PRINTFAIL`, and govax keeps the host file in
the queue directory, so that you can print it by hand. The operators
who are enabled for the CENTRAL and PRINTER classes (`REPLY/ENABLE`)
receive a message that names the job and the host file, with the first
line of the command's error output, if it wrote one:

```text
$ INITIALIZE/QUEUE/ON=LPA1:/RETAIN=ERROR/START LAB_PRINT
$ PRINT/QUEUE=LAB_PRINT REPORT.TXT
Job REPORT (queue LAB_PRINT, entry 4) started on LAB_PRINT
%%%%%%%%%%%  OPCOM   9-DEC-2026 22:47:53.53  %%%%%%%%%%%
Message from user JOB_CONTROL on GOVAX
%GOVAX-E-PRINTFAIL, host print command failed
-GOVAX-I-EXITSTATUS, the command's exit status was 2
-GOVAX-I-PRINTJOB, job REPORT (queue LAB_PRINT, entry 4) not printed
-GOVAX-I-HOSTFILE, host file "/Users/smith/lab/LAB_PRINT-REPORT.TXT" kept
-GOVAX-I-REASON, printer is offline
```

With `/RETAIN=ERROR`, the job stays in its queue, and `SHOW QUEUE`
displays its condition:

```text
$ SHOW QUEUE/ALL LAB_PRINT
Printer queue LAB_PRINT, idle, on GOVAX::LPA1:, mounted form DEFAULT

  Entry  Jobname         Username     Blocks  Status
  -----  -------         --------     ------  ------
      4  REPORT          SYSTEM            1  Retained on error
       %GOVAX-E-PRINTFAIL, host print command failed
         Completed  9-DEC-2026 22:47:53.53 on queue LAB_PRINT
```

#### Other ways to print

- `SUBMIT/PRINTER` (the default) prints a batch job's log on
  `SYS$PRINT` when the job ends, and `/NOKEEP` deletes it after it
  prints ([6.7 Batch queues](#67-batch-queues)).
- A program that opens a file with the spool option (FAB's
  `FOP=SPL`, PL/I's `SPOOL`) has it printed on `SYS$PRINT` when it
  closes the file; with `DLT` as well, the file is deleted after it
  prints.
- A program or command that writes to `LPAn:` itself, such as `COPY
  REPORT.TXT LPA0:`, prints at once, without a queue: each record on
  a line of its own, by its carriage control, with no flag pages. While
  a started queue is on the printer, its symbiont holds the device
  allocated, and only a user with the SHARE privilege can write to it
  (others get `%RMS-E-DNR`).
- A command's `/OUTPUT` qualifier can name a printer, as in
  `DIRECTORY/OUTPUT=LPA0:`. The listing prints at once, by the same
  rules. The host file is named for the file that `/OUTPUT` names after
  the device, or for the command's default output file
  (`DIRECTORY.LIS`).
- Programs use the queues through `$SNDJBC` and `$GETQUI`, as for
  batch queues.

---

## 7. Command procedures and the DCL language

The govax command interpreter is DCL, and command procedures work as
they do on VMS. This section is a complete guide to the language as
govax implements it. If you already write DCL procedures, skim the
headings and read [Differences from VMS
DCL](#differences-from-vms-dcl).

### Running a procedure

```text
@file-spec[/OUTPUT=file] [p1 [p2 ... p8]]
```

The default file type is `.COM`. The file can be on a volume or on the
host (quote a host name: `@"build.com"`). The procedure runs at a new
*command level*, one level deeper than the level that invoked it. The
terminal is level 0, and procedures can be nested to a depth of 32.
`/OUTPUT` sends the procedure's output to a file (`NL:` discards it).
The default file type is `.LIS`. Blanks can precede `/OUTPUT`, but it
must come before the first parameter. After the first parameter, a word
that begins with a slash is another parameter. Before it, any qualifier
other than `/OUTPUT` is refused with `%DCL-W-IVQUAL`, and the procedure
doesn't run.
An output file on a volume is created when the procedure starts and is
written one line at a time as a print file, so a DIRECTORY command in
the procedure itself lists the file.

As on VMS, the procedure file and its `/OUTPUT` file are
process-permanent files. While the procedure runs, `SYS$INPUT` refers
to the procedure, so an image that the procedure runs reads the data
lines that follow the command (through `LIB$GET_INPUT` or RMS).
`SYS$OUTPUT` refers to the `/OUTPUT` file, so the output of an image
is also written there. `SYS$ERROR` still refers to the terminal. An
image writes its error messages to both `SYS$OUTPUT` and `SYS$ERROR`,
so they also appear at the terminal, as do DCL's messages.

Up to eight parameters are assigned to the local symbols `P1` through
`P8`. Parameters that you omit are set to `""`. Unquoted parameters are
converted to uppercase. Quotation marks preserve spaces and case, and
`""` passes an empty parameter. For example:

```text
$ @SETUP "Test Run" fast
```

This command sets `P1` to `Test Run` and `P2` to `FAST`.

### The lines of a procedure

| Line | Meaning |
| --- | --- |
| `$ command` | A command. Spaces after the `$` are ignored. |
| `$! text` | A comment. `!` also begins a comment after a command. |
| `$ label:` or `$ label: command` | A label, used by `GOTO`, `GOSUB`, and `CALL`. |
| `... -` | A line that ends in `-` continues on the next line, which has no `$`. |
| A line without `$` | **Data**, for whatever reads the procedure's input (see [Data lines](#data-lines-and-sysinput)). |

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

- `=` and `==` take an *expression* (described below). `:=` and `:==`
  take the rest of the line as a string. In a string assignment,
  unquoted text is converted to uppercase and multiple spaces are
  compressed; quoted text is kept as written.
- **Local** symbols (`=`, `:=`) belong to the command level that
  created them and are deleted when the procedure ends. A procedure can
  read the local symbols of the levels that invoked it. **Global**
  symbols (`==`, `:==`) exist until you delete them. A local symbol
  hides a global symbol of the same name.
- A `*` in the name marks the shortest abbreviation that is accepted
  for the symbol.
- `NAME[offset,size] := string` replaces part of a string symbol. The
  new text is padded with spaces or truncated to `size`
  (`FILE_NAME[0,2] := OL` changes MYFILE to OLFILE).
  `NAME[bit,size] = n` replaces bits. In an integer symbol, the bits
  lie within its 32 bits. In a string symbol, bits are numbered from
  the low bit of the first character, and the string is extended with
  null characters as needed (`CC[8,8] = 7` sets the second character to
  BEL). Don't put a space before the `[`.
- When the first word of a command is a symbol, the symbol's value
  replaces it. A symbol can therefore rename or abbreviate a command. A
  value that begins with `$` defines a foreign command: the image runs,
  with the rest of the line as its command text.
- `SHOW SYMBOL` displays symbols, and `DELETE/SYMBOL` deletes them.

### Expressions

The right side of an `=` or `==` assignment is an expression, and so is
the condition of an `IF` command.

**Operands:**

| Operand | Examples |
| --- | --- |
| Integers (32-bit, wrapping on overflow) | `13`, `-5`, `%X1F` (hexadecimal), `%O17` (octal), `%D10` |
| Strings | `"in quotes"`, with `""` for a quotation mark |
| Symbols | `COUNT`, `P1` |
| Lexical functions | `F$LENGTH(NAME)` |

**Operators**, in order of decreasing precedence (use parentheses to
group):

| Operators | Meaning |
| --- | --- |
| `+` `-` (unary) | Sign |
| `*` `/` | Multiply, divide (integer division) |
| `+` `-` | Add, subtract. On strings: concatenate, and remove the first occurrence |
| `.EQ.` `.NE.` `.LT.` `.LE.` `.GT.` `.GE.` | Compare integers |
| `.EQS.` `.NES.` `.LTS.` `.LES.` `.GTS.` `.GES.` | Compare strings |
| `.NOT.` | Bitwise NOT |
| `.AND.` | Bitwise AND |
| `.OR.` | Bitwise OR |

A comparison yields 1 when true and 0 when false. **A value is true
when it is odd.** An odd integer is true, as is a string that contains
an odd number or a string that begins with `T` or `Y` in either case.

Values are converted as needed. Where an integer is required, a string
that contains a number is converted to that number, and any other
string is converted to 0 (or to 1 if it begins with T or Y). Where a
string is required, an integer is converted to its decimal digits.

```text
$ BALANCE = 142 * 14
$ WEEKEND = "Saturday, " + "Sunday"
$ BIG = COUNT .GT. 10 .AND. NAME .EQS. "TOTAL"
$ SHORT = "ABCDEF" - "CD"            ! "ABEF"
```

### Symbol substitution

Anywhere in a command, a symbol name enclosed in apostrophes is
replaced by the symbol's value before DCL interprets the command:

```text
$ FILE = "REPORT.LIS"
$ TYPE 'FILE'
$ @NEXT 'P1' 'P2'
$ COPY 'NAME'.MAR [BACKUP]         ! the closing apostrophe may be left off at a word's end
```

Inside a quoted string, put two apostrophes before the name and one
after it:

```text
$ WRITE SYS$OUTPUT "Creating ''NAME'.DAT"
```

You can also substitute a lexical function: `'F$LENGTH(X)'`. An
undefined symbol is replaced by an empty string. Substitution is
performed first, so a symbol can supply any part of a command,
including the verb. If the substituted value itself contains `'NAME'`,
that is substituted in turn.

`&NAME` is a second form of substitution. It is performed later, after
the command has been converted to uppercase, so the value keeps its
case and remains a single parameter even if it contains spaces. Use it
to pass a value through unchanged:

```text
$ COUNT = 1
$ TYPE &P'COUNT'                   ! 'COUNT' first, giving &P1, then P1's value
```

Substitution is never performed on data lines or debugger commands.

### Statuses: $STATUS and $SEVERITY

Every command completes with a VMS condition value. DCL stores the
value in the global symbol `$STATUS` and stores its severity (the low
three bits) in `$SEVERITY`:

| Severity | Meaning |
| --- | --- |
| 0 | Warning |
| 1 | Success |
| 2 | Error |
| 3 | Informational |
| 4 | Severe (fatal) error |

`$STATUS` is therefore odd (true) after a command that succeeded:

```text
$ COPY 'P1' SAVE.DAT
$ IF .NOT. $STATUS THEN WRITE SYS$OUTPUT "The copy failed"
```

After `RUN`, `$STATUS` is the exit status of the image (the value of
`R0` at exit, or the value that the image passed to `$EXIT`). After
`@`, it is the status of the procedure. If bit 28 (`%X10000000`) is
set, the message for the status has already been displayed. `SHOW
SYMBOL`, `IF`, `GOTO`, and `CONTINUE` don't change `$STATUS`, so you
can still test the status of the command that preceded them.
`F$MESSAGE($STATUS)` returns the message text.

### Error handling: ON and SET NOON

By default, a procedure ends when one of its commands fails with an
error or a severe error. A warning doesn't end the procedure. An error
also ends the procedures that invoked the failing procedure. The `ON`
command changes this behavior:

```text
ON WARNING THEN command          ! act on warnings, errors, and severe errors
ON ERROR THEN command            ! act on errors and severe errors
ON SEVERE_ERROR THEN command     ! act on severe errors only
ON CONTROL_Y THEN command        ! act on Ctrl/Y
```

The specified command runs in place of the default action. It is
usually `EXIT`, `CONTINUE`, or a `GOTO` to a cleanup label. An `ON`
action is used once: after it runs, the default action is restored
until the next `ON` command. (`ON CONTROL_Y` remains in effect until it
is changed.) Each command level has its own `ON` setting. `SET NOON`
disables status checking entirely, although `$STATUS` is still set.
`SET ON` enables it again.

```text
$ ON ERROR THEN GOTO CLEAN_UP
$ ON WARNING THEN CONTINUE
```

`EXIT status` ends a procedure with the status you specify, which
becomes `$STATUS` at the level that invoked the procedure. If the
status indicates a failure, its message is displayed at that level,
unless bit 28 indicates that it has already been displayed.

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

The single-line form executes one command when the expression is true.
In the block form, `THEN` must be the first command after the `IF`.
DCL skips any other command until the `THEN` arrives, as VMS does. A
procedure that ends while a block is still waiting for its `THEN`
reports `%DCL-E-INVIFNEST`. Blocks can be nested to a depth of 15. The commands in the branch that
is not taken are skipped without being scanned, so symbol substitution
isn't performed on them.

The block form works only in a procedure. At the terminal, an `IF` with
no `THEN` on its line, and a `THEN`, `ELSE`, or `ENDIF` typed by itself,
produce `%DCL-E-INVIFNEST`. A label that you type at the terminal is
ignored (`%DCL-W-NOLBLS`).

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

A label is a name followed by a colon at the start of a command line.
`GOTO` transfers control to the most recent label of that name that the
procedure has already passed; if there is none, it searches forward. A
`GOTO` can't reach a label inside an `IF` block or a subroutine that
doesn't contain the `GOTO`. A missing label produces `%DCL-W-USGOTO`,
with the label on the line under it, and ends the procedure.

### Subroutines: GOSUB and CALL

`GOSUB` calls a subroutine in the same procedure at the *same* command
level, so the subroutine has access to the procedure's local symbols.
`RETURN` returns to the caller. A `RETURN` without a `GOSUB` does
nothing, and the procedure continues:

```text
$ GOSUB SHOW_COUNT
$ EXIT
$ SHOW_COUNT:
$   WRITE SYS$OUTPUT "Count is ", COUNT
$   RETURN
```

`CALL` runs a subroutine at a *new* command level, as `@` does for a
file. The subroutine has its own `P1` through `P8`, its own local
symbols and labels, and its own `ON` setting. The subroutine consists
of the lines between `label: SUBROUTINE` and `ENDSUBROUTINE`. These
lines are skipped when the procedure reaches them in the normal
sequence of execution. A subroutine can `CALL` another subroutine that
is outside it, one that its caller can call:

```text
$ CALL GREET "Hello there" Ada
$ EXIT
$ GREET: SUBROUTINE
$     WRITE SYS$OUTPUT P1, ", ", P2
$ ENDSUBROUTINE
```

`CALL/OUTPUT=file` sends the output of the subroutine to a file.
`RETURN status` and `EXIT status` set the status that is returned.

### Data lines and SYS$INPUT

A line without a `$` is data. A program that the procedure runs reads
the data lines as its input (`SYS$INPUT`), whether it uses
`LIB$GET_INPUT`, the RMS `$GET` service, or a terminal `$QIO`. The
program receives end of file at the next line that begins with `$`.
`TYPE SYS$INPUT` and `CREATE` read data lines in the same way, as do
the debugger and the interactive assembler when a procedure starts
them. (In a multiuser session the debugger reads the terminal instead,
as VMS's does: see [Debugging in a multiuser
system](#debugging-in-a-multiuser-system).) For example:

```text
$ RUN GREET
Ada Lovelace
$ CREATE NOTES.TXT
First line
Second line
$ TYPE NOTES.TXT
```

If an image doesn't read all of its data lines, DCL skips the rest and
displays a `%DCL-W-SKPDAT` warning.

To supply data lines that begin with `$`, enclose them between `DECK`
and `EOD`:

```text
$ TYPE SYS$INPUT
$ DECK
$ This line starts with a dollar sign, and is typed.
$ EOD
```

`DECK/DOLLARS=string` ends the data at a line that begins with `string`
instead.

### File I/O: OPEN, READ, WRITE, CLOSE, INQUIRE

```text
OPEN [/READ] [/WRITE] [/APPEND] [/SHARE[=READ|WRITE]] [/ERROR=label] logical-name file
READ [/END_OF_FILE=label] [/ERROR=label] [/PROMPT=string] [/TIME_OUT=n]
     [/KEY=string] [/INDEX=n] [/MATCH=EQ|GE|GT] [/DELETE] [/NOLOCK] logical-name symbol
WRITE [/ERROR=label] [/UPDATE] [/SYMBOL] logical-name expression[,...]
CLOSE [/ERROR=label] logical-name
INQUIRE [/LOCAL|/GLOBAL] [/[NO]PUNCTUATION] symbol [prompt]
```

`OPEN` opens a file (with the default type `.DAT`) and defines a
process logical name for it:

- `/READ` (the default) reads an existing file.
- `/WRITE` creates a new version.
- `/APPEND` adds records to the end of an existing file.
- `/READ/WRITE` reads and updates an existing file.

`READ` reads one record into a symbol and preserves its case and
spaces. `WRITE` writes one record that consists of the values of its
expressions. `CLOSE` closes the file. A file remains open until you
close it, even after the procedure ends. As on VMS, the file is a
process-permanent file. A program that opens the logical name (with
`$OPEN` or `$CREATE`) reads or writes the same file, at the same
position, as `READ` and `WRITE` do.

The file can be on a mounted labeled tape. `OPEN/WRITE` then writes a
new file after the last file on the tape, and `OPEN/APPEND` removes any
files after the file that it opens (see [Files on a
tape](#files-on-a-tape)).

`SYS$INPUT`, `SYS$OUTPUT`, `SYS$ERROR`, and `SYS$COMMAND` don't need to
be opened. `READ SYS$COMMAND` and `INQUIRE` read from the terminal,
even inside a procedure. Ctrl/Y at the prompt of either ends the read
and gives you DCL's prompt. `INQUIRE` then leaves its symbol as it was,
and `READ` gives its symbol what you typed before the Ctrl/Y.

A `WRITE` to the terminal while Ctrl/O has turned the output off
writes nothing, and it leaves `$STATUS` with the value `%X10010609`
(RMS's CONTROLO status). The output is on again at DCL's next prompt.

`/TIME_OUT=n` limits a `READ` from the terminal to `n` seconds, from 0
to 255: the time from the prompt to the first key, and then between
keys. If the time runs out, the `READ` fails with `%RMS-W-TMO, timeout
period expired`, the symbol keeps its old value, and the `/ERROR` label,
if any, receives control. Because the status is a warning, a procedure's
default `ON ERROR` action isn't taken. `/TIME_OUT=0` reads only what was
typed ahead. A `READ` from a file isn't limited.

```text
$ READ/TIME_OUT=30/ERROR=NO_ANSWER/PROMPT="Continue? " SYS$COMMAND ANSWER
```

The file can also be a terminal. `OPEN/READ/WRITE T TT:` opens your own
terminal: `READ T` reads a line typed there, and `WRITE T` writes to it.
On a multiuser system, `OPEN/WRITE X TTA5:` opens a terminal unit that
nobody is logged in on, and what you write to it goes nowhere, as on
VMS. A terminal that another user is logged in on can't be opened
(`%SYSTEM-W-DEVALLOC`).

The file can also be a mailbox, named by its device name or by a logical
name that a program gave it. Each record is one message:

- `READ` takes the oldest message. If the mailbox is empty, `READ` waits
  until a message arrives. An end-of-file message ends the file, and the
  `/END_OF_FILE` label receives control.
- `WRITE` sends one message and waits until another process has read it.
- `CLOSE` of a mailbox that was opened with `/WRITE` sends an
  end-of-file message. `CLOSE` doesn't wait for a process to read it.

Two command procedures in different processes can therefore exchange
records through a mailbox that a program created. The mailbox's
protection must allow the access that `OPEN` requests. Otherwise `OPEN`
fails with `%RMS-E-PRV`. Ctrl/Y ends a `READ` or a `WRITE` that waits.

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

The labels named by `/END_OF_FILE` and `/ERROR` (including `/ERROR` on
`OPEN` and `CLOSE`) receive control without a message and without the
`ON` action being taken.

**Indexed files.** An indexed file is read in the order of one of its
keys. Initially this is the primary key; afterward it is the key that
the most recent keyed `READ` used.

- `/KEY=string` reads the record with the specified key value. A string
  shorter than the key matches the leading characters of the key.
- `/MATCH=GE` reads the first record whose key is equal to or greater
  than the value, and `/MATCH=GT` reads the first record whose key is
  greater, in the sort order of the key.
- `/INDEX=n` selects the key; 0 is the primary key. The selection
  remains in effect for the file until another `/INDEX`.
- `/DELETE` deletes the record that was read.
- `WRITE` inserts a record at the position that its keys determine, so
  records can be written in any order. (After `OPEN/APPEND`, the first
  record written must sort after the last record in the file.)
- `WRITE/UPDATE` can change the length of a record but not its primary
  key.
- On a file opened with `/SHARE=WRITE`, `READ` locks the record it
  reads until the next operation on the file. `/NOLOCK` reads a record
  without locking it, even if another stream has locked it.

To create an indexed file, use `CREATE/FDL` (see CREATE) or a program
(`$CREATE` with XABKEYs). `CONVERT` loads an indexed file, and
`ANALYZE/RMS_FILE` checks one.

### Lexical functions

A lexical function returns an integer or a string. You can use it in an
expression or between apostrophes. The arguments are expressions
separated by commas. You can omit an optional argument, but you must
keep its comma. A function with no arguments still requires `()`.
Function names can be abbreviated as long as they remain unique
(`F$LEN` for `F$LENGTH`).

**Strings and data**

| Function | Returns |
| --- | --- |
| `F$LENGTH(string)` | The length of the string. |
| `F$EXTRACT(start, length, string)` | A substring. Offsets start at 0. |
| `F$LOCATE(substring, string)` | The offset of the substring, or the length of the string if the substring is absent. |
| `F$ELEMENT(n, delimiter, string)` | Element n of a delimited list, counting from 0. Past the end of the list, the delimiter itself. |
| `F$EDIT(string, edits)` | The edited string. `edits` is a list of `COLLAPSE`, `COMPRESS`, `TRIM`, `UPCASE`, `LOWERCASE`, and `UNCOMMENT`. |
| `F$FAO(control, arg, ...)` | A string formatted by `$FAO`: `!AS`, `!UL`, `!XL`, `!2UL`, ... |
| `F$INTEGER(expr)`, `F$STRING(expr)` | The value as an integer, or as a string. |
| `F$TYPE(symbol)` | `INTEGER`, `STRING`, `PROCESS_CONTEXT`, or `""`. |
| `F$CVSI(bit, size, string)`, `F$CVUI(...)` | A bit field, signed or unsigned. |

**The process and its environment**

| Function | Returns |
| --- | --- |
| `F$ENVIRONMENT(item)` | `DEFAULT`, `DEPTH`, `PROCEDURE`, `PROMPT`, `ON_SEVERITY`, `VERIFY_PROCEDURE`, `INTERACTIVE`, `MAX_DEPTH`, `CONTROL`, ... |
| `F$DIRECTORY()` | The default directory. |
| `F$GETJPI(pid, item)` | A `$GETJPI` item (use `""` for the current process): `PID`, `PRCNAM`, `USERNAME`, `UIC`, `STATE`, `CURPRIV`, `FREP0VA`, `VIRTPEAK`, ... |
| `F$GETSYI(item)` | A `$GETSYI` item: `NODENAME`, `VERSION`, `BOOTTIME`, `HW_NAME`, the paging parameters, `PAGEFILE_FREE`, ... |
| `F$PID(context)` | The PID of each process in turn, and then `""`. |
| `F$CONTEXT("PROCESS", context, item, value, op)` | Selects the processes that `F$PID` returns. `F$CONTEXT("PROCESS", context, "CANCEL")` ends the selection and deletes the context symbol. |
| `F$PROCESS()` | The name of the process. |
| `F$MODE()` | The mode of the process: `INTERACTIVE`, or `BATCH` in a batch job. |
| `F$USER()` | The UIC of the account that the process is logged in to (`[SYSTEM]` for the SYSTEM account). |
| `F$PRIVILEGE(privs)`, `F$SETPRV(privs)` | Test privileges, and set privileges. |
| `F$IDENTIFIER(id, type)` | Converts between the name and the value of an identifier. |
| `F$VERIFY([proc] [,image])` | The verification settings; also sets them. |
| `F$CONFIG(key [,op])` | A govax configuration key (section 4). |

**Files, devices, names, messages, and time**

| Function | Returns |
| --- | --- |
| `F$SEARCH(file [,stream])` | The next file that matches a wildcard specification, and then `""`. |
| `F$PARSE(file [,default] [,related] [,field] [,type])` | The full file specification, or one field: `NODE`, `DEVICE`, `DIRECTORY`, `NAME`, `TYPE`, `VERSION`. The full specification is "" if the device doesn't exist, the device is a disk with no volume mounted, or the directory doesn't exist. With the type `SYNTAX_ONLY`, the function doesn't make these checks. |
| `F$FILE_ATTRIBUTES(file, item)` | An item from the file header: `ORG`, `RFM`, `RAT`, `MRS`, `EOF`, `ALQ`, `CDT`, `RDT`, `PRO`, `UIC`, `FID`, ... |
| `F$GETDVI(device, item)` | A `$GETDVI` item: `EXISTS`, `MNT`, `VOLNAM`, `FREEBLOCKS`, ... |
| `F$DEVICE([name] [,class] [,type])` | The next matching device, and then `""`. The name can contain `*` and `%`, and is compared with the whole name that is returned (`*DUA*` matches `_GOVAX$DUA0:`). |
| `F$TRNLNM(name [,table] [,index] [,mode] [,case] [,item])` | The translation of a logical name, or an item of information about it. |
| `F$LOGICAL(name)` | The older form of `F$TRNLNM`. |
| `F$MESSAGE(status [,components])` | The message text for a status. The components are a list of `FACILITY`, `SEVERITY`, `IDENT`, and `TEXT`, and select the parts of the message. |
| `F$TIME()` | The current date and time. |
| `F$CVTIME([time] [,format] [,field])` | A time converted to `COMPARISON`, `ABSOLUTE`, or `DELTA` format, or one field: `DATE`, `TIME`, `YEAR`, `WEEKDAY`, ... |

`F$GETQUI(function [,item] [,object-id] [,flags])` returns information
about the batch queues, their jobs, and the queue manager, as `$GETQUI`
does (see HELP LEXICALS F$GETQUI). `F$CSID` and `F$LICENSE` are not
provided, because govax has no cluster and no licenses. The following
procedure demonstrates several lexical functions:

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

`SET VERIFY` displays each line of a procedure as it runs, after
`'SYMBOL'` substitution. `SET NOVERIFY` turns verification off. `SET
VERIFY=(PROCEDURE,IMAGE)` selects command lines, data lines, or both.
The skipped branches of an `IF` are not displayed. `SET PREFIX "(!5%T)
"` puts the time in front of each line. A procedure that begins with
the following line turns verification off without the line itself
being displayed:

```text
$ ! 'F$VERIFY(0)'
```

### Ctrl/Y in procedures

In a procedure, DCL handles Ctrl/Y (and Ctrl/C, if no program has
enabled a Ctrl/C AST):

- If the procedure has established `ON CONTROL_Y THEN command`, the
  command runs.
- Otherwise the procedure is interrupted, and DCL displays the prompt.
  Commands that you type run in the context of the procedure, with
  access to its symbols. `CONTINUE` resumes the procedure and any image
  that it was running. `EXIT` or `STOP` ends every procedure. A command
  that runs an image or a procedure ends the interrupted procedures
  and then runs. An image that the procedure was running ends as it
  does outside a procedure (see [Control keys](#control-keys)).

`SET NOCONTROL=Y` disables Ctrl/Y.

### A complete example: BUILD.COM

This procedure assembles, links, and runs a MACRO program, keeps a log
of what it has built, and reports failures. It uses parameters, `ON`,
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

With `SET VERIFY`, the same run displays each line as it is executed.
Note that the lines of the false `IF` block are skipped, and that the
lines of the `GOSUB` subroutine appear at the point where they run:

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

DCL in govax was compared against VMS 7.1 with probe procedures, and
it behaves as VMS does in most cases. Be aware of the following
differences:

- The default prompt is `$`. You can change it with `SET PROMPT` or
  `vax.console.prompt`. `SET PROMPT` changes only your process's prompt
  unless you specify `/PERMANENT`. The prompt of a subprocess is also
  `$`.
- At the terminal, `EXIT` ends govax, in the same way that `LOGOUT`
  ends a VMS session. `LOGOUT` also ends govax. To prevent `EXIT` from
  ending govax, set the configuration key `vax.console.exit` to
  `false`.
- govax has commands and DCL features that VMS does not: the commands
  in section 6.10 that examine and modify the state of the machine, the
  `TIME` command, and the `F$CONFIG` lexical function.
- VMS has commands that govax does not, including `SET FILE` (except for
  `/PROTECTION`, `/OWNER_UIC`, and `/EXPIRATION_DATE`), `SORT`,
  `ANALYZE/PROCESS_DUMP`, and the layered-product compilers such as C
  and Pascal.
- `F$MODE()` returns `INTERACTIVE` or, in a batch job, `BATCH`. There
  is no network mode.
- In govax, `@` can read a command procedure from a host file as well
  as from a VMS volume.

---

## 8. Programming in MACRO-32

The govax `MACRO` command is a MACRO-32 assembler that behaves as VAX
MACRO does. It accepts the same source language and directives,
provides the same macro facility, writes the same object modules (byte
for byte), and produces the same listing layout. `LINK` (chapter 9)
makes its object modules into images that run on govax and on VMS, and
`LIBRARY` (chapter 10) builds the macro libraries that programs share.
The system macros (`$FAB`, `$QIOW_S`, `$FAO_S`, and the rest) come
from the STARLET library supplied with govax, or from VMS's if you have
it.

This chapter describes the command and shows a first program. The
[govax MACRO-32 User's Manual](MACRO32-MANUAL.md) describes the rest:
the source language, every directive, macros and macro libraries, the
system macros, linking, the listing, debugging, and a series of
complete example programs.

### The MACRO command

```text
MACRO source[/UPDATE[=(file,...)]][{,|+}...][/HOST] [/OBJECT[=file] | /NOOBJECT]
      [/LIST[=file] | /NOLIST] [/LIBRARY=(mlb,...)] [/SHOW=(...) | /NOSHOW=(...)]
      [/CROSS_REFERENCE[=(...)]] [/DEBUG[=(...)] | /NODEBUG]
      [/ENABLE=(...)] [/DISABLE=(...)]
```

The default type of a source file is `.MAR`. Source files separated by
commas are assembled separately, and each produces its own object file
and listing. Source files joined by `+` are concatenated into a single
input and produce one object file and one listing, named after the
first file. Qualifiers that follow the MACRO verb apply to every source
file; `/LIST`, `/OBJECT`, and `/UPDATE` can also follow a source file
and then apply to that file only.

| Qualifier | Meaning |
| --- | --- |
| `/OBJECT[=file]`, `/NOOBJECT` | Write the object module (`.OBJ`, the default), or only check the source. |
| `/LIST[=file]` | Write a listing (`.LIS`). |
| `/SHOW=(...)`, `/NOSHOW=(...)` | Select listing options: `BINARY`, `CALLS`, `CONDITIONALS`, `DEFINITIONS`, `EXPANSIONS`. |
| `/CROSS_REFERENCE[=(...)]` | End the listing with a cross-reference. |
| `/DEBUG[=(...)]`, `/NODEBUG` | Select the debugger information in the object module: `TRACEBACK` (the default), `SYMBOLS`, `ALL` (the meaning of `/DEBUG` alone), or `NONE`. |
| `/ENABLE=(...)`, `/DISABLE=(...)` | Enable or disable assembler functions, as `.ENABLE` and `.DISABLE` do. |
| `/LIBRARY` | After a file in the list, identifies a macro library to search: `MACRO PROG+MYMAC/LIBRARY`. With a value, `/LIBRARY=(...)` names the libraries (a govax form). |
| `/UPDATE[=(file,...)]` | After a source file, applies SLP edits to the source before assembling it, as [EDIT/SUM](#editsum) would. |

MACRO reports every error in the source, each after the line in which
it was found, and ends with a summary. `$STATUS` is `%X10000002` after
errors and `%X10000000` after warnings alone. The object module is
still written, but LINK rejects a module that has errors.

From the host, `govax macro` takes the qualifiers as options (`govax
macro --help` lists them), as in `govax macro --list ./prog.mar`.

[Section 2 of the MACRO-32 manual](MACRO32-MANUAL.md#2-the-macro-command)
describes each qualifier, `/UPDATE`, and the messages in full.

### A first program

`HELLO.MAR` writes a line to the terminal through the run-time library
routine `LIB$PUT_OUTPUT`:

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

`.ASCID` stores the text with a string descriptor in front of it, and
`.ENTRY` defines the routine where the program starts, which `.END`
names. The routine pushes the descriptor's address, calls the routine
with one argument, and returns the routine's status, which becomes the
image's exit status. Assemble, link, and run it:

```text
$ MACRO HELLO
$ LINK HELLO
$ RUN HELLO
Hello, world!
```

[Section 1 of the MACRO-32 manual](MACRO32-MANUAL.md#1-a-first-program)
explains the program line by line, with the VAX calling standard that
every MACRO program follows.

---

## 9. The linker

`LINK` combines object modules into an *image*. An image is either an
executable image, which `RUN` runs, or a shareable image, whose
routines other images call. The images and maps that `LINK` writes have
the same layout as those written by VMS LINK, so an image linked by
govax runs on VMS, and VMS object modules and libraries can be linked
in govax. An image runs on VMS only if VMS has every shareable image
that it was linked against. A program compiled by the govax FORTRAN or
PL/I compiler uses FTNRTL or PLIGRTL, which VMS doesn't have, so build
the library on the VAX first (see [Running govax programs on
VMS](#running-govax-programs-on-vms)).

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
| `/EXECUTABLE[=file]` | Write an executable image (the default). It is named after the first object file, with the type `.EXE`, and is written to the default directory. |
| `/SHAREABLE[=file]` | Write a shareable image instead. It is named as `/EXECUTABLE` would name the executable image, and `/EXECUTABLE` is ignored, as on VMS. |
| `/NOEXECUTABLE` | Link and report errors without writing an image. |
| `/MAP[=file]` | Write a link map (`.MAP`). `/BRIEF` produces a short map. `/FULL` adds the image sections and the contribution of each library. |
| `/TRACEBACK` | Start the image through `SYS$IMGSTA` and give it a debug symbol table built from the traceback records in the object modules (the default). With `/NOTRACEBACK`, the image starts at its own transfer address. |
| `/DEBUG` | Also include the debugger records from the object modules, and mark the image to start under the debugger. |
| `/SYMBOL_TABLE[=file]` | Also write the global symbols of the image as an `.STB` object file. |
| `/NOSYSLIB` | Don't search the system libraries. |
| `/NOUSERLIBRARY` | Don't search the libraries named by `LNK$LIBRARY`, `LNK$LIBRARY_1`, and so on. |

The simplest link command names one object file:

```text
$ LINK HELLO
```

The following commands link several object files with a library, and
with an options file:

```text
$ LINK MAIN,SUBS,DUA1:[LIB]MATHLIB/LIBRARY
$ LINK/EXECUTABLE=PROG/MAP/FULL MAIN,PROG/OPTIONS
```

### How symbols are resolved

Every global symbol that a module refers to must be defined by some
module. `LINK` searches for definitions in the following order:

1. The object modules that you named.
2. The libraries that you named with `/LIBRARY`.
3. The user libraries `LNK$LIBRARY`, `LNK$LIBRARY_1`, ...
   `LNK$LIBRARY_999`. These are logical names, which are searched in
   sequence until one is not defined.
4. The system libraries, if you have them: `IMAGELIB.OLB` (which
   identifies the shareable image that defines a routine) and
   `STARLET.OLB` (whose modules are added to the image).
5. The internal symbol tables in govax. These contain every LIBRTL
   routine and the other run-time routines that govax provides, in
   their shareable images; the STARLET symbols (`SS$_...`, `RMS$_...`,
   `IO$_...`, the FAB, RAB, and NAM offsets, and more); and the system
   services (`SYS$...`) at their addresses in the system service
   vector.

As a result, a call to `LIB$PUT_OUTPUT` or `SYS$QIOW`, or a reference
to `SS$_NORMAL`, links without any VMS files exactly as it does on VMS.

The command language routines (`CLI$PRESENT`, `CLI$GET_VALUE`,
`CLI$DCL_PARSE`, `CLI$DISPATCH`, and `CLI$NEXT_QUAL`) are an exception.
On VMS, LINK takes them from the module `CLI$INTERFACE` in
`STARLET.OLB`. govax supplies its own `CLI$INTERFACE` module and
searches it before the system libraries, so a program always uses the
govax routines, even if you have the VMS libraries. The map names the
module's file as `CLI$INTERFACE (built into govax)`.

A symbol that no module defines produces a warning. The symbol's value
is 0, each reference to it is reported, and the image is still written.
A program reaches a routine in a shareable image through a general-mode
operand (`CALLS #1, G^LIB$PUT_OUTPUT`) or an `.ADDRESS` directive, and
the image activator resolves the reference at run time.

In a shareable image, an address within the image that is stored by
anything other than `.ADDRESS` (for example, `.LONG LABEL`) can't be
adjusted for the address at which the image is eventually loaded. As
VMS LINK does, govax reports each such reference with
`%LINK-W-NONPICREF`, after one `%LINK-I-BASDUERRS, basing image due to
errors in relocatable references` message. The image is then linked to
run only at the address where it was linked. It is not position
independent and has no fixups for its own addresses.

### The map

`/MAP` writes a map in the VMS format. It contains the object modules,
the program sections and the contribution of each module to them, the
global symbols, and the image synopsis. `/BRIEF` keeps only the first
and last of these. For example:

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

An options file (`/OPTIONS`) supplies additional input files and
options to the linker, one per line. `!` begins a comment, and `-`
continues a line. In a command procedure, `SYS$INPUT/OPTIONS` reads the
options from the data lines that follow the `LINK` command. govax
supports every VAX LINK option except `UNSUPPORTED=`:

| Option | Meaning |
| --- | --- |
| `file/SHAREABLE` | Link against a shareable image. The image is located in the same way that `RUN` locates it. |
| `file/LIBRARY`, `/INCLUDE=`, `/SELECTIVE_SEARCH` | Same as on the command line. |
| `STACK=pages` | The initial size of the user stack (the default is 20). With paging on, the stack grows beyond this size automatically, as on VMS. With paging off, this option is ignored ([the user stack](#the-user-stack)). |
| `IDENTIFICATION=id`, `NAME=name` | The ident and the name of the image. |
| `SYMBOL=name,value` | Define a global symbol. |
| `UNIVERSAL=name,...` | Make symbols visible to images that link against this shareable image. |
| `GSMATCH=ALWAYS\|EQUAL\|LEQUAL,major,minor` | The version match rule for a shareable image. |
| `CLUSTER=name[,base][,pfc][,file,...]` | Place the sections of the named files together, in order, and optionally at a specified address. |
| `COLLECT=cluster,psect,...` | Move program sections into a cluster. |
| `PSECT_ATTR=psect,attribute,...` | Change the attributes of a program section. |
| `BASE=address` | The base address of the image. |
| `DZRO_MIN=pages`, `ISD_MAX=count` | Control when writable zero-filled pages become demand-zero sections. |
| `PROTECT=YES\|NO`, `IOSEGMENT=pages` | Same as on VMS. |

### Shareable images

A shareable image is a library of routines and data that other images
call. It is linked once and used by many programs, as LIBRTL is. govax
links, uses, and runs shareable images as VMS does. The following is a
complete example.

A shareable image usually begins with a *transfer vector*, so that its
routines keep the same addresses from one version to the next. This is
`VECTOR.MAR`:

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

The routines are in `ROUTINES.MAR`:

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

The options file for the shareable image, `MYSHR.OPT`, places the
vector first and sets the version match rule:

```text
! MYSHR.OPT -- options for the shareable image
CLUSTER=TRANSFER_VECTOR,,,VECTOR
GSMATCH=LEQUAL,1,1000
```

`MAIN.MAR` is a program that uses the shareable image:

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

The options file for the program, `MAIN.OPT`, contains one line:
`MYSHR/SHAREABLE`.

Build and run the program as follows:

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

The logical name `MYSHR` tells both `LINK` and `RUN` where to find the
image. (Without the logical name, both look in `SYS$SHARE`, which you
can define as a directory of shareable images.) At run time, the image
activator locates `MYSHR`, checks its `GSMATCH` values against the
values that `MAIN` was linked with, maps it into the memory of the
process, and connects the calls in `MAIN` to it.

`GSMATCH` determines which later versions of the shareable image a
program accepts:

- `ALWAYS` accepts any version.
- `EQUAL` requires the same major and minor ids.
- `LEQUAL` requires the same major id and a minor id that is at least
  as high as the one the program was linked with.

A mismatch stops the activation with `%SYSTEM-F-SHRIDMISMAT`. Without
`GSMATCH`, the ident is derived from the time of the link, so programs
must be relinked whenever the shareable image is relinked.

`LINK` can also search a *shareable image library* to find the images
that define symbols, so that programs don't need to name the images:

```text
$ LIBRARY/CREATE/SHARE SHRLIB MYSHR.EXE
$ DEFINE LNK$LIBRARY DUA1:[SHR]SHRLIB.OLB
$ LINK/EXECUTABLE=MAIN2 MAIN
$ RUN MAIN2
double(7) = 14, square = 49
```

A shareable image can't be run directly. As on VMS, `RUN MYSHR`
produces `%DCL-E-NOTFR`, "no transfer address".

### Traceback and debugging

By default (`/TRACEBACK`), the image carries a debug symbol table built
from the traceback records in the object modules. The table contains
module names, routine names, and line numbers, which the debugger's
`SHOW CALLS` command uses. With `MACRO/DEBUG` and `LINK/DEBUG`, the
image also carries the full debugger records (every symbol, its type,
and the source line table), and `RUN` starts the image under the
debugger.

The traceback records also provide the symbolic stack dump for a
failing program. When a warning, error, or severe condition is not
handled by any of the program's handlers, the message is followed by a
line for each call frame, from the innermost frame to the main
routine. Each line names the module, the routine, and, for an image
linked with `/DEBUG`, the listing line (see [A condition
handler](MACRO32-MANUAL.md#a-condition-handler) in the MACRO-32
manual).
After a warning or an error, the program continues. A severe condition
ends the image. As on VMS:

- A PC that is more than 3FF bytes beyond the start of the preceding
  routine is identified by its psect instead of a routine name.
- Only PCs in the main image are identified. A PC in a shareable image
  or in LIBRTL has blank columns.

Under the debugger, an unhandled condition enters the debugger instead,
and no dump is displayed.

The message for a condition and its dump are written where the VMS
`$PUTMSG` service writes them: to `SYS$ERROR`, and also to `SYS$OUTPUT`
when the two names refer to different places. A success message is
written to `SYS$OUTPUT` only. If `SYS$OUTPUT` is a file that the
program itself has written to, none of these messages are written to
it. For example:

```
$ DEFINE/USER_MODE SYS$OUTPUT FAIL.OUT
$ DEFINE/USER_MODE SYS$ERROR FAIL.ERR
$ RUN FAIL
```

After these commands, the message and the dump are in both files if
the program wrote nothing to `SYS$OUTPUT`, and only in `FAIL.ERR` if it
did. When `SYS$OUTPUT` is defined as a file in this way and the file
already exists, the program's output is appended to it, as the VMS
`LIB$PUT_OUTPUT` routine does. The file is created only if it doesn't
exist.

---

## 10. The librarian

`LIBRARY` creates and maintains the VMS library types. The libraries
have the same layout that the VMS librarian produces, so they can be
moved freely between govax and VMS:

- **Macro libraries** (`.MLB`), which `MACRO` searches for macros.
- **Object libraries** (`.OLB`), which `LINK` searches for modules.
- **Shareable image libraries** (`.OLB`, created with `/SHARE`), which
  `LINK` searches for the shareable images that define symbols.
- **Text libraries** (`.TLB`, created with `/TEXT`), which the FORTRAN
  statement `INCLUDE '(module)'` reads.
- **Help libraries** (`.HLB`, created with `/HELP`), which hold help
  modules in the VMS format.

```text
LIBRARY library [input[,...]]
        /CREATE[=(option:n,...)]  /INSERT  /REPLACE  /DELETE=(module,...)
        /EXTRACT=(module,...)  /OUTPUT=file  /LIST[=file]  /ONLY=(module,...)
        /FULL  /NAMES  /HISTORY  /WIDTH=n
        /DATA=REDUCE|EXPAND
        /HELP  /MACRO  /OBJECT  /SHARE  /TEXT  /NOSQUEEZE  /SELECTIVE_SEARCH  /LOG
```

| Qualifier | Meaning |
| --- | --- |
| `/CREATE` | Create a new library (a new version, on a volume) and then insert any input files. `/CREATE=(BLOCKS:n,GLOBALS:n,HISTORY:n,KEYSIZE:n,MODULES:n)` specifies its sizes. `BLOCKS` is the number of blocks allocated to the file (100 by default), if the volume has room for them. |
| `/INSERT` | Insert modules. A module that already exists produces the warning `%LIBRAR-W-DUPMODULE` and is left unchanged. (In a text library it is an error that ends the command.) |
| `/REPLACE` | Replace modules that have the same names, and insert the rest. This is the default when you supply input files, and it is what the command does when you specify both `/INSERT` and `/REPLACE`. |
| `/DELETE=(...)` | Delete modules. The wildcards `*` and `%` are allowed. A name that matches no module is `%LIBRAR-E-LOOKUPERR` with `-LBR-E-KEYNOTFND`, and the command stops; `/EXTRACT` reports it the same way. |
| `/EXTRACT=(...)` | Copy modules to `/OUTPUT=file`. The default output file has the name of the library and the type `.MAR`, `.OBJ`, `.TXT`, or `.HLP`. `/OUTPUT=SYS$OUTPUT` displays a text, macro, or help module. |
| `/LIST[=file]` | List the header and the modules of the library. `/FULL` adds idents, insertion times, and symbol counts. `/NAMES` lists the global symbols of each object module. `/HISTORY` lists the update history of the library: by itself, one line per change in place of the modules; with `/FULL`, after the modules, with the names of the modules each change affected. `/ONLY=(...)` lists only the modules named (`*` and `%` are allowed); a name that matches none is reported with `%LIBRAR-E-LOOKUPERR`, and the listing goes on. |
| `/DATA=REDUCE`, `/DATA=EXPAND` | Rewrite the library as a new version with a fresh layout, in the DCX data-reduced format or in the expanded format. A reduced library written by govax has an empty DCX map, so its records are stored without compression. VMS can read such a library, and govax can read reduced libraries written by VMS. |
| `/HELP`, `/MACRO`, `/OBJECT`, `/SHARE`, `/TEXT` | The type of a new library. As on VMS, the default is an object library regardless of the file type. An existing library keeps its type. |
| `/NOSQUEEZE` | Keep the comments and trailing blanks in macros. By default they are removed. |
| `/SELECTIVE_SEARCH` | Mark the inserted object modules for selective search. |

If you type a command at the terminal that needs an input file and
specifies none, LIBRARY prompts for it (`_File:`), as on VMS. `/CREATE`,
`/DATA`, `/DELETE`, `/EXTRACT`, and `/LIST` need no input file.

The input files can be any of the following:

- Macro source files (`.MAR`), which produce one module for each macro.
- Object files (`.OBJ`), which produce one module for each object
  module.
- Shareable images (`.EXE`).
- Text files (`.TXT`), which produce one module for each file. The
  module contains the records of the file exactly as they are. A text
  module is named after its file, in uppercase, or by a `/MODULE=name`
  qualifier after the file name. The name can be up to 39 characters
  long, the maximum for the library. For example: `LIBRARY/TEXT MYDEFS
  TIMES.TXT/MODULE=$TIMES`.
- Help files (`.HLP`), which produce one module for each level-1 key.

In a help file, a key line consists of a level number, a space, and the
key (`1 COPY`, `2 Qualifiers`). Every other line is text. Text that
precedes the first key line is discarded. A module is named by its
level-1 key, in the case in which the key appears in the file. The name
can be as long as the key length of the library (15 characters by
default; use `/CREATE=(KEYSIZE:n)` for more). Names in a help library
are matched without regard to case. Each key can be at most one level
deeper than the key before it. An invalid key line produces the VMS
message (`%LIBRAR-E-ILLKEYLVL`, or `%LIBRAR-E-KEYNAMLNG` for a name
that is too long). Processing of that file stops at the invalid line,
but the command continues: the modules that precede the invalid line
are inserted, and so are the modules from the other files.

`LIBRARY` writes a new library in its entirety and changes an existing
library in place, as the VMS librarian does. An inserted or replaced
module is written to new data blocks, the data of a replaced or deleted
module is deleted, and the change is recorded in the update history of
the library, with one record for each kind of change
(`LIBRARY/LIST/HISTORY` displays the records). Whether new or changed,
the libraries match those written by VMS byte for byte, except for
times. The library is written only when every step has succeeded, so
an error leaves it unchanged. The exception is an invalid key line in a
help file, which the VMS librarian also continues past. The VMS
`/COMPRESS` qualifier is not supported.

On a multiuser system, only one process at a time can change a library.
While one user's `LIBRARY` is changing a library, another user's
`LIBRARY` that changes the same library waits for the first to finish,
then makes its change to the library as the first left it. The same is
true of a program that has the library open with the librarian routines
(`LBR$OPEN`), or a file open with DCL's `OPEN/READ/WRITE`. Commands that
only read a library (`LIBRARY/LIST`, `/EXTRACT`, and `LINK`) wait for a
change to finish as well, but readers don't wait for each other. While
a command waits, the other processes run.

Ctrl/Y or Ctrl/C during the wait interrupts the command, as it would
interrupt a program. `CONTINUE` resumes the wait, and `EXIT` or `STOP`
ends the command without changing the library (`$STATUS` is
`SS$_CONTROLY`). If the library isn't released within two minutes, as
on VMS, the command fails and leaves the library unchanged. `$STATUS`
is the `OPENIN` message's status (`%X1086109C` for `LIBRARY`,
`%X1064109C` for `LINK`). The library is named without its version
number when another process holds it to change it:

```text
%LIBRAR-F-OPENIN, error opening DUA1:[SHR]MATHLIB.OLB; as input
-RMS-E-FLK, file currently locked by another user
```

`MACRO` and `HELP` don't wait. They read the library either as it was
before a change or as it is after it, never partly changed.

```text
$ LIBRARY/CREATE/LOG MATHLIB ROUTINES
%LIBRAR-S-INSERTED, module ROUTINES inserted in DUA1:[SHR]MATHLIB.OLB;1
$ LIBRARY/LIST/FULL/NAMES MATHLIB
Directory of OBJECT library DUA1:[SHR]MATHLIB.OLB;1 on 20-OCT-2026 10:10:06
Creation date:  20-OCT-2026 10:10:06      Creator:  GOVAX Librarian V1.3-1779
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

A text library, for FORTRAN (see [section 4](FORTRAN-MANUAL.md#4-source-form-directives-and-include)
of the FORTRAN manual):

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

HELP reads a help library as VMS HELP does. `/LIBRARY=` names the
library; the default device and directory are `SYS$HELP:` and the
default type is `.HLB`. Unless you specify `/NOPROMPT`, HELP then
prompts with `Topic?` and with prompts such as `TOOLS Subtopic?` for
further topics. Pressing Return moves up one level, and Ctrl/Z ends
HELP. The libraries named by `HLP$LIBRARY`, `HLP$LIBRARY_1`, and so on
(in the process, group, and system tables) are searched when the main
library doesn't contain the requested topic, and entering `@name` at a
`Topic?` prompt switches to one of them. In a command procedure, the
responses to the prompts are taken from the data lines that follow the
command.

```text
$ DEFINE HLP$LIBRARY DUA1:[WORK]MYHELP
$ HELP/LIBRARY=DUA1:[WORK]OTHER TOOLS
```

Without `/LIBRARY`, HELP reads `SYS$HELP:HELPLIB.HLB` on the system
volume, or the copy built into govax when there is no system volume.
The debugger's HELP command works the same way and reads the library
named by the logical name `DBG$HELP`, or `SYS$HELP:DBG$HELP.HLB`. HELP
in AUTHORIZE reads `SYS$HELP:UAFHELP.HLB`, which has a module for each
AUTHORIZE command. `@SYS$SOURCES:BUILDHELP` rebuilds all three
libraries from their help files in `SYS$SYSROOT:[SYSHLP.SOURCES]`
([Appendix E](#appendix-e-customizing-the-system-from-source)). `HELP
GOVAX` describes govax and its author.

If you add a module to `HELPLIB.HLB` with `LIBRARY/HELP`, or change a
module there, your module is preserved when a newer version of govax
refreshes the library with its own modules. If govax would have
replaced a module that you changed, it reports that once, with a
`%MOUNT-I-SYSKEPT` message that names the module.

#### Writing help modules

A help file has the VMS format. It consists of lines of text, some of
which are **key lines**. A key line contains a level number from 1 to
9, a space, and the key. Each key line begins a topic that is at most
one level below the preceding key line (you can't skip a level). The
text that follows a key line, up to the next key line, belongs to that
topic. Each level-1 key is a module of the library and is named by its
key. Text that precedes the first key line is discarded. A line whose
leading digit is not followed by a space (`2Note`) is text.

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

HELP displays the keys of a topic first, one per line, and then the
topic's text, indented two columns for each level. It then displays
`Additional information available:` and the subtopics.

- A line with `/` in column 1 is a **qualifier line**. It begins a
  small topic within the current topic. The qualifier topic can be
  found both there and one level higher, so `HELP TOOLS /BRIEF` and
  `HELP TOOLS Qualifiers /BRIEF` both display the text under `/BRIEF`.
- The name of a parameter under `Parameters`, written in column 1
  without a digit, is text, not a key.
- Keys are matched without regard to case and can be abbreviated. An
  exact match takes precedence; otherwise, HELP displays every key that
  the word abbreviates.
- `*` and `%` match within a key, and `KEY...` displays a topic and
  everything below it.
- If a library has a module named HELP, its text is displayed above the
  list of topics when you enter HELP with no topic.

The help text supplied with govax follows the structure of the VMS
modules:

- Level 1 for a command describes what the command does and gives its
  format. Below it are `Parameters`, `Description`, `Qualifiers` (with
  a `/` line for each qualifier), and `Examples`.
- A command that has subcommands has a level-2 topic for each one.
- A verb whose function is selected by a qualifier (ANALYZE,
  INITIALIZE) has a level-2 topic keyed by each such qualifier
  (`2 /IMAGE`).

The help sources are in `SYS$SYSROOT:[SYSHLP.SOURCES]`, with one file
for each level-1 topic. You can write your own module alongside them
and add it to `HELPLIB.HLB` with `LIBRARY/HELP SYS$HELP:HELPLIB
SYS$SYSROOT:[SYSHLP.SOURCES]MINE.HLP`. (A refresh by a newer version of
govax preserves it.) Alternatively, keep the module in a separate
library that `HLP$LIBRARY` names.

Programs access help libraries, and every other type of library,
through the LBR$ routines (Appendix B). `LBR$OUTPUT_HELP` provides the
same HELP facility, including the prompts, using input and output
routines that the program supplies.

### Analyzing objects and images

`ANALYZE/OBJECT` and `ANALYZE/IMAGE` describe object files and image
files, using the same wording and page layout as VMS `ANALYZE`. They
are useful for seeing exactly what the assembler or the linker
produced. (`ANALYZE/RMS_FILE`, which is described with the file
commands, describes RMS files.)

```text
ANALYZE/OBJECT file[,...] [/OUTPUT[=file]] [/INCLUDE=(module,...)]
               [/MHD] [/GSD] [/TIR] [/TBT] [/DBG] [/LNK] [/EOM]
ANALYZE/IMAGE  file[,...] [/OUTPUT[=file]] [/HEADER] [/FIXUP_SECTION]
```

`ANALYZE/OBJECT` displays each record of an object module, or of the
modules in an object library: headers, the global symbol directory,
every text and relocation command, traceback and debugger records, and
the end-of-module record. The record-type qualifiers limit the display
to the specified types of record. `ANALYZE/IMAGE` displays the header
of an image, its image sections, and its fixup section (the shareable
images that it uses and its references to them). Errors in a file are
flagged with `***` and are counted at the end of the report.

At the terminal, the report's last line says how many errors were
found, and `$STATUS` is a success status only if there were none. With
`/OUTPUT`, the report goes to the file, and a message gives each file's
count:

```text
$ ANALYZE/OBJECT/OUTPUT ROUTINES
%ANALYZE-I-ERRORS, DUA1:[SHR]ROUTINES.OBJ;1                               0 errors
```

`/OUTPUT=SYS$OUTPUT` displays the report at the terminal, followed by
the same message.

A file that isn't what the command expects is reported, not refused.
`ANALYZE/OBJECT` dumps each record of a file that isn't an object file
as one with an invalid type code; `ANALYZE/IMAGE` says that a file
that isn't an image is "not a VMS native image". A file that can't be
opened is `%ANALYZE-E-OPENIN`. An output file that can't be created is
`%ANALYZE-F-OPENOUT`, which is reported before any file is read.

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

From the host, use `govax analyze ./routines.obj` or `govax analyze
--image --header ./prog.exe`.

---

## 11. Running programs

### The RUN command

```text
RUN [/DEBUG | /NODEBUG] [/NOEXECUTE] [/[NO]INIT] image[/HOST]
```

`RUN` locates the image (with the default type `.EXE`) by the file name
rules in section 5, activates it together with the shareable images
that it uses, and starts it at its transfer address. When the image
exits, `$STATUS` is set to its exit status, which is either the value
of R0 that its main routine returned or the status that it passed to
`$EXIT`. If the status indicates a failure, its message is displayed.

With `/DETACHED`, `/PROCESS_NAME`, `/OUTPUT`, `/INTERVAL`, or any other
of RUN's process qualifiers, the image runs in a new process instead,
and RUN returns at once ([RUN (Process): detached processes and
subprocesses](#run-process-detached-processes-and-subprocesses)).

**Initialization routines.** As on VMS, a program can declare
initialization routines for `LIB$INITIALIZE`, and they are called
before the program, in the order in which they are listed. The program
places the addresses of the routines in the program section
`LIB$INITIALIZE` and includes a reference to the routine of that name.
LINK takes the routine from `STARLET.OLB` or, if you don't have that
library, from govax:

```text
        .PSECT  LIB$INITIALIZE, NOPIC,USR,CON,REL,GBL,NOSHR,NOEXE,RD,NOWRT,LONG
        .ADDRESS        SETUP
        .EXTERNAL       LIB$INITIALIZE
```

Each initialization routine is called with the argument list that
`LIB$INITIALIZE` was called with. The first argument is the
init-coroutine. A routine that calls the init-coroutine causes the
remaining initialization routines and the program to run at that point,
and receives the program's status when they return.

- For a main image, the argument list has the six arguments that VMS
  passes to a main program. In govax, the CLI coroutine, the image
  header, and the image file information are 0, and the link flags are
  those of the image.
- For a shareable image, the argument list has one argument, as on VMS
  7.1.

The program itself then also receives the six arguments. (When a
program has no initialization routines, govax calls it with no
arguments.)

The initialization routines of a shareable image are called before
those of the program. `LINK/SHAREABLE` marks the header of such an
image (`IHD$V_INISHR`, with the address of the routine in the image's
initialization list), as VMS LINK did for DECC$SHR.EXE. Only an image
that is marked in this way is initialized. The transfer address of a
shareable image, which LINK preserves from the `.END` directive of a
module as VMS LINK does, is never called, and an attempt to `RUN` a
shareable image fails with `NOTFR`. `RUN/NOINIT` skips all
initialization routines, which is useful for testing a run-time
library.

```text
$ RUN HELLO
Hello, world!
$ RUN "/Users/me/vax/fact.exe"
$ RUN/DEBUG FACT
```

`RUN` doesn't pass any command text to the image. To pass command
text, use a foreign command or `MCR`, or use `govax run image text...`
from the host shell:

```text
$ ECHO :== $DUA1:[TOOLS]ECHO.EXE
$ ECHO one   two "Three"
ONE TWO "Three"
$ MCR DUA1:[TOOLS]ECHO via mcr
VIA MCR
$ govax run echo.exe Hello there, '"Mixed Case"'
Hello there, "Mixed Case"
```

DCL processes the text of a foreign command as it processes parameters:
the text is converted to uppercase and multiple spaces are compressed,
unless the text is quoted. `govax run` passes the words from the host
shell unchanged.

While an image runs, **Ctrl/C** interrupts it and returns to the prompt
(or delivers a Ctrl/C AST, if the program has enabled one). To end an
image that Ctrl/C has interrupted, enter `STOP` at the prompt.

### How an image is activated

When `RUN` starts an image, govax performs the same steps as the VMS
image activator:

1. **Reads the image header.** The header describes the image sections
   (code, data, demand-zero, and the user stack), the transfer
   addresses, and the list of shareable images that the image was
   linked against.
2. **Locates each shareable image**, and then the images that those
   images use. For each image, govax tries the following in order:
   1. If the image is one of VMS's run-time libraries that govax has
      no image of (FORRTL, BASRTL, VAXCRTL, and the others), govax
      uses its internal routines. The exception is when you have
      defined a logical name with the same name as the image (`DEFINE
      FORRTL DUA1:[X]FORRTL.EXE`), which directs govax to use that file
      instead.
   2. Otherwise, the image name is parsed with the default
      specification `SYS$SHARE:.EXE`, as on VMS. A logical name with
      the same name as the image is used if it exists; if not,
      `SYS$SHARE` is searched (each element of a search list in turn).
      STARTUP.COM defines `SYS$SHARE` as `[SYSTEM.SYSLIB]` on the
      system volume, which is where `LIBRTL.EXE`, `MTHRTL.EXE`, the
      other run-time libraries, `FTNRTL.EXE`, and `PLIGRTL.EXE` are
      located. To keep your shareable images on another volume, define
      `SYS$SHARE` as a search list in `SYSTARTUP_VMS.COM`.
   3. Otherwise, govax looks on the host: first in the `vax.library`
      directory, and then for the name as given.
   4. Finally, govax uses an image that is built into the executable
      (`LIBRTL.EXE`, `FTNRTL.EXE`, `PLIGRTL.EXE`, and the others, when
      no copy of the image was found).

   For an image installed with privileges, only executive-mode and
   kernel-mode logical names count in rules 1 and 2, rule 3 is
   skipped, and an image found in a file must be installed
   ([Privileges](#privileges)).

   If none of these rules finds the image, the activation stops:

   ```text
   %DCL-W-ACTIMAGE, error activating image MYSHR
   -CLI-E-IMAGEFNF, image file not found _DUA0:[SYSTEM.][SYSLIB]MYSHR.EXE;
   ```

3. **Checks the ident of each shareable image** against the `GSMATCH`
   values of the program (`%SYSTEM-F-SHRIDMISMAT` if they don't match).
   govax's libraries have VMS's idents, so a program linked on VMS
   matches them.
4. **Places the images** in the P0 space of the process. The program
   is placed at its base address, and each shareable image follows it
   (or is placed at its own base address, if it was linked with one).
5. **Performs the fixups.** govax fills in the references from each
   image to the others and sets the protection of each page (code
   pages are read-only).
6. **Creates the user stack** in P1 space and calls the image at its
   transfer address (through `SYS$IMGSTA`, for an image that was
   linked with `/TRACEBACK`). The stack has the number of pages given
   by the `STACK=` option, or 20 by default. With paging off, the stack
   is a fixed part of P1 instead.

With paging off, the pages of the image are copied into memory. With
paging on, the pages are *mapped* from the image file and are read in
as they are referenced, as on VMS (section 15).

When the image exits, its exit handlers run, its user-mode logical
names and its locks are deleted, and its address space (P0, and the P1
pages that it created) is deleted so that the process is ready for the
next image.

### How a program reaches VMS

As on VMS, a VAX program calls the system and the run-time library
through fixed addresses:

- **System services** are called at their entries in the *system
  service vector* (`SYS$QIOW`, `SYS$EXIT`, ...), which is located in P1
  space at the addresses that VMS uses. Each entry contains a special
  instruction, `XFC` (the VAX "extended function call", which is
  reserved for customer extensions). The instruction transfers control
  from the emulated VAX to the Go code in govax that implements the
  service. The service reads its arguments from the program's argument
  list and returns a status in R0, exactly as the VMS service does.
- **Run-time library routines** (`LIB$`, `STR$`, ...) are called
  through the transfer vector of the shareable image, as on VMS: govax's
  `LIBRTL.EXE`, `MTHRTL.EXE`, and the others are images in `SYS$SHARE`
  with VMS's vectors. Behind most entries is a small *shim*, a stub
  that uses `XFC` in the same way to pass the call to the Go routine. A
  few routines are VAX code in the image instead.

None of this is visible to the program, which links and makes calls as
it does on VMS. A condition that a library routine raises, such as an
access violation on an argument it can't read, is reported in the
library, as VMS reports it: the traceback shows a row for the library
with blank module and routine names. The debugger's `SHOW SHIM` command
lists the routines that govax carries out in Go, with the stubs that
the console's own programs call them through.

RMS opens only volume files. A program reaches host files, which VMS
doesn't have, through govax's own host file library, HFSRTL, whose
routines are called in the same way (see [The host file
library](#the-host-file-library-hfsrtl)).

### Mounting a volume from a program

`$MOUNT` and `$DISMOU` are in shareable images, as on VMS:
`SYS$SHARE:MOUNTSHR.EXE` and `SYS$SHARE:DISMNTSHR.EXE`, installed
protected at startup. A plain `LINK` finds both. MOUNT and DISMOUNT are
programs over the same services ([MOUNT and
DISMOUNT](#mount-and-dismount)), so a program's own mount is held to
every rule and privilege of the command's, and writes the same messages
when it asks for them.

`$MOUNT` takes an item list: `MNT$_DEVNAM`, the drive; `MNT$_VOLNAM`,
the label; `MNT$_LOGNAM`, a logical name; `MNT$_FLAGS`, a longword of
`MNT$M_` flags (`SYSTEM`, `GROUP`, `SHARE`, `NOWRITE`, `NOASSIST`,
`MESSAGE`, `OVR_IDENT`, `NOUNLOAD`, ...); `MNT$_COMMENT`, a line for
the operator; and `MNT$_OWNER` and `MNT$_VPROT`, the mount's owner and
protection. With none of `SYSTEM`, `GROUP`, and `SHARE`, the volume is
private. `MNT$M_MESSAGE` has the service write its messages, and a
failure's status then has the bit set that says it was shown. Without
it, the service writes nothing. `$MNTDEF` (MACRO-32), `$MNTDEF` in
`FORSYSDEF` (FORTRAN), and `$MNTDEF` in `PLIGSYSDEF` (PL/I) define the
codes and flags, and `$DMTDEF` defines `$DISMOU`'s flags (`DMT$M_ABORT`,
`DMT$M_NOUNLOAD`, `DMT$M_UNLOAD`, `DMT$M_OVR_CHECKS`, ...).

This program mounts a RAM disk's volume:

```text
        .TITLE  WORK    Mount a RAM disk's volume
        $MNTDEF                         ; MNT$_ item codes and MNT$M_ flags

        .PSECT  DATA,NOEXE,WRT,LONG
DEVICE: .ASCII  /MDA1:/
LABEL:  .ASCII  /WORK/
FLAGS:  .LONG   MNT$M_MESSAGE!MNT$M_NOASSIST
ITEMS:  .WORD   5, MNT$_DEVNAM          ; the drive
        .ADDRESS DEVICE
        .LONG   0
        .WORD   4, MNT$_VOLNAM          ; the volume's label
        .ADDRESS LABEL
        .LONG   0
        .WORD   4, MNT$_FLAGS           ; how to mount it
        .ADDRESS FLAGS
        .LONG   0
        .LONG   0                       ; the end of the list

        .PSECT  CODE,EXE,NOWRT
        .ENTRY  START, ^M<>
        $MOUNT_S ITMLST=ITEMS
        RET                             ; with $MOUNT's status in R0
        .END    START
```

```text
$ MACRO WORK
$ LINK WORK
$ DEFINE/DEVICE MDA /MAXBLOCK=1000
%GOVAX-I-RAMDISK, _MDA1: defined, 1000 blocks
$ RUN WORK
%MOUNT-I-MOUNTED, WORK mounted on _GOVAX$MDA1:
$ SHOW DEVICES MDA1

Device                  Device           Error    Volume         Free  Trans Mnt
 Name                   Status           Count     Label        Blocks Count Cnt
GOVAX$MDA1:             Mounted alloc        0  WORK               969     1   1
$ RUN WORK
%MOUNT-F-DEVMOUNT, device is already mounted
$ SHOW SYMBOL $STATUS
  $STATUS == "%X1072006C"
```

The volume is private to the job, so its device is allocated. Each of
VMS 7.1's item codes is known: the ones that tune caches and ACPs,
which govax's disks don't have (`MNT$_EXTENT`, `MNT$_WINDOW`,
`MNT$M_NOCACHE`, ...), are checked for their privilege and change
nothing. A foreign mount (`MNT$M_FOREIGN`) of a tape drive takes
`MNT$_BLOCKSIZE` and `MNT$_DENSITY`, as `MOUNT/FOREIGN` does. Labeled
tape items, shadow sets, volume sets, and a foreign mount of a disk
are refused with VMS's status for a disk. An
operator-assisted mount (no `MNT$M_NOASSIST`) waits in the service for
the operator's reply, as the command does: other processes run, and
Ctrl/Y interrupts the program. An image's exit, or its process's,
cancels the request.

No item names a host file. MOUNT's `/CONTAINER` calls govax's own
routine in MOUNTSHR, `GOVAX$MOUNT_CONTAINER(itmlst, container)`: the
item list as `$MOUNT` takes it, and the container's name by descriptor.
It checks what SYSMAN's `CONTAINER ATTACH` checks, then mounts the
volume in the drive the list names, with the container in the drive
for this mount only. MOUNT finds it with `LIB$FIND_IMAGE_SYMBOL`, so
that the program also runs on VMS, which has no such routine.

### Commands of your own

A VAX program can use the DCL command parser, as VMS programs do. There
are three ways to do this:

- **A command for your process.** `SET COMMAND` reads a command
  definition file (`.CLD`) and adds the verbs that it defines to the
  command table of your process. When you enter one of these commands,
  DCL parses it by its definition, prompts for missing parameters,
  rejects invalid qualifiers, and then runs the image that the
  definition names. The image calls `CLI$PRESENT` and `CLI$GET_VALUE`
  to find out what the command contained.
- **Commands inside a program.** `SET COMMAND/OBJECT` converts a
  command definition file to an object module that contains a command
  table. The program is linked with the module, reads lines and parses
  each one by the table with `CLI$DCL_PARSE`, and calls `CLI$DISPATCH`
  to run the routine that the verb names.
- **A command for every process.** This method is unique to govax. A
  verb in the system's command grammar, `SYS$MANAGER:CONSOLE.DCL`, can
  name an image instead of a built-in command.

The command definition language and the four routines are described in
DIGITAL's *Command Definition Utility Manual* and in the "Command
Language Interface (CLI) Routines" chapter of the *Utility Routines
Manual*. govax follows both, as checked against VMS 7.1.

#### Command definition files

A command definition file contains `DEFINE VERB`, `DEFINE SYNTAX`, and
`DEFINE TYPE` statements, and optionally `MODULE` and `IDENT`
statements. A verb definition names the image to run (`IMAGE`) or, in
a table for a program, the routine to call (`ROUTINE`). It defines the
command's parameters (`PARAMETER P1` through `P8`), its qualifiers
(`QUALIFIER`), and the combinations that aren't allowed (`DISALLOW`).
A type definition lists the keywords that a value can take. A clause
can continue on the next line, and `!` begins a comment.

The following file defines a command named `GREET`:

```text
! GREET.CLD - the GREET command
DEFINE VERB GREET
    IMAGE "GREET_DIR:GREET"
    PARAMETER P1, LABEL=NAMES, PROMPT="Whom",
              VALUE(REQUIRED, LIST)
    QUALIFIER TIMES, VALUE(REQUIRED, TYPE=$NUMBER)
    QUALIFIER STYLE, VALUE(TYPE=STYLES), DEFAULT
    QUALIFIER SHOUT
    DISALLOW SHOUT AND STYLE.FORMAL
DEFINE TYPE STYLES
    KEYWORD FORMAL
    KEYWORD CASUAL, DEFAULT
```

- `P1` is required and is a list. If it is omitted, DCL prompts for it
  with `_Whom: `. Its `LABEL` is the name by which the image asks
  for it.
- `/TIMES` requires a value, which must be a number. `$NUMBER` accepts
  decimal, `%X` hexadecimal, and `%O` octal values.
- `/STYLE` is present by default and takes a keyword from `STYLES`.
  Given without a value, it takes the default keyword, `CASUAL`.
- `/SHOUT` can't be combined with `/STYLE=FORMAL`.

The value types are `$FILE`, `$NUMBER`, `$DATETIME`, `$DELTATIME`,
`$REST_OF_LINE`, `$QUOTED_STRING`, `$PARENTHESIZED_VALUE`,
`$EXPRESSION`, `$ACL`, and the types that a file defines. As on VMS
7.1, `$INFILE` and `$OUTFILE` are accepted as `$FILE`, and `$DEVICE`,
`$DIRECTORY`, `$UIC`, `$PROTECTION`, `$NODE`, `$PROCESS`, and
`$PRIVILEGE` are accepted as values of any form. A `$DATETIME` value is
converted to its absolute form, and a `$DELTATIME` value is completed
(`1-` becomes `1 0:00:00.00`), as DCL does.

If a file contains an error, `SET COMMAND` displays the message from
the Command Definition Utility (`%CDU-E-...`) after the line that the
error concerns, and it doesn't use any part of that file. Files that
follow a file with an error are not read. A file that can't be opened
produces `%CDU-E-OPENIN`, and the remaining files are still read.

#### Example: the GREET command

The image that `GREET` runs is the following FORTRAN program:

```fortran
      PROGRAM GREET
C     The image that the GREET command runs. It asks DCL about the
C     command with CLI$PRESENT and CLI$GET_VALUE.
      INCLUDE '($CLIMSGDEF)'
      INTEGER CLI$PRESENT, CLI$GET_VALUE, STATUS, TIMES, I, HL
      INTEGER*2 LEN
      CHARACTER*40 TEXT
      CHARACTER*9 HELLO
      CHARACTER*1 MARK

C     /TIMES=n: how often to greet each name.
      TIMES = 1
      IF (CLI$PRESENT ('TIMES')) THEN
        STATUS = CLI$GET_VALUE ('TIMES', TEXT, LEN)
        READ (TEXT(1:LEN), '(I10)') TIMES
      END IF

C     /STYLE=FORMAL, a keyword, is named by its path.
      HELLO = 'Hello,'
      HL = 6
      IF (CLI$PRESENT ('STYLE.FORMAL')) THEN
        HELLO = 'Good day,'
        HL = 9
      END IF
      MARK = '.'
      IF (CLI$PRESENT ('SHOUT')) MARK = '!'

C     The names, one value per call, until CLI$_ABSENT.
      STATUS = CLI$GET_VALUE ('NAMES', TEXT, LEN)
      DO WHILE (STATUS .NE. CLI$_ABSENT)
        DO I = 1, TIMES
          WRITE (6, '(1X,A,1X,A,A)') HELLO(1:HL), TEXT(1:LEN), MARK
        END DO
        STATUS = CLI$GET_VALUE ('NAMES', TEXT, LEN)
      END DO
      END
```

The `IMAGE` clause names the image as `GREET_DIR:GREET`, so define
`GREET_DIR` as the directory that holds the image before you use the
command:

```text
$ FORTRAN GREET
$ LINK GREET
$ DEFINE GREET_DIR DUA1:[GREET]
$ SET COMMAND GREET
$ GREET JONES,BROWN/TIMES=2
Hello, JONES.
Hello, JONES.
Hello, BROWN.
Hello, BROWN.
$ GREET SMITH/STYLE=FORMAL
Good day, SMITH.
$ GREET
_Whom: SMITH
Hello, SMITH.
```

DCL rejects a command that the definition doesn't allow, and the image
doesn't run:

```text
$ GREET SMITH/SHOUT/STYLE=FORMAL
%DCL-W-CONFLICT, illegal combination of command elements - check documentation
 \SHOUT\
$ GREET SMITH/TIMES=MANY
%DCL-W-NUMBER, invalid numeric value - supply an integer
 \MANY\
$ GREET SMITH JONES
%DCL-W-MAXPARM, too many parameters - reenter command with fewer parameters
 \JONES\
```

An `IMAGE` clause without a device or directory refers to
`SYS$SYSTEM`. A verb with no `IMAGE` clause runs
`SYS$SYSTEM:verb.EXE`.

#### Asking about the command: CLI$PRESENT and CLI$GET_VALUE

An image asks about the command that ran it. It names each part of
the command, called an *entity*, by its label or, if it has no label,
by its name (`P1` for the first parameter). A keyword is named by its
path from its qualifier or parameter: `STYLE.FORMAL`.

`CLI$PRESENT(entity)` returns one of the following statuses:

| Status | Meaning |
| --- | --- |
| `CLI$_PRESENT` | The entity was given. |
| `CLI$_NEGATED` | The entity was given in its negative form (`/NOSHOUT`). |
| `CLI$_DEFAULTED` | The entity wasn't given, but its definition makes it present by default. |
| `CLI$_ABSENT` | The entity wasn't given. |
| `CLI$_LOCPRES`, `CLI$_LOCNEG` | A qualifier given after a parameter value, for the value that `CLI$GET_VALUE` returned last. |

`CLI$GET_VALUE(entity, value [,length])` returns an entity's value as
text. For a list, each call returns the next value: the status is
`CLI$_COMMA` while values separated by commas follow (`CLI$_CONCAT`
after a `+`), `SS$_NORMAL` for the last value, and `CLI$_ABSENT` after
that. Two special entities are always available: `$VERB`, the first
four letters of the verb, and `$LINE`, the whole command. An entity
that the definition doesn't contain is signaled as `%CLI-F-SYNTAX`.

FORTRAN programs declare the routines `INTEGER` and include
`$CLIMSGDEF` for the statuses, as in the example. PL/I programs use
`%INCLUDE CLI$PRESENT;` and the like, and `%INCLUDE $CLIMSGDEF;`. In
MACRO-32, call the routines with `CALLS` and the arguments by
descriptor.

A program that wasn't run by a DCL command (one that `govax run` or
`$CREPRC` starts) receives `CLI$_INVREQTYP` from every routine.

#### Commands inside a program: CLI$DCL_PARSE and CLI$DISPATCH

`SET COMMAND/OBJECT` writes an object module from a command definition
file, for a program that parses commands of its own. Each verb needs a
`ROUTINE` clause, which names the routine to call. A verb with an
`IMAGE` clause and no `ROUTINE` clause produces `%CDU-E-ROUTREQ`, and
no object module is written. The global symbol that names the table is
the name in the file's `MODULE` statement or, without one, the name of
the object file. The program refers to the table by that symbol, and
LINK resolves the routines that the table names in the program:

```text
$ SET COMMAND/OBJECT LEDGERCMD
$ PLI LEDGER
$ LINK LEDGER,LEDGERCMD
```

The program calls `CLI$DCL_PARSE` for each line:

```text
status = CLI$DCL_PARSE([line], table [,param-routine] [,prompt-routine] [,prompt])
```

- With no `line`, `CLI$DCL_PARSE` reads one with the prompt routine
  (usually `LIB$GET_INPUT`) and the prompt. The default prompt is
  `COMMAND> `. A line that ends with a hyphen is continued, with the
  prompt preceded by an underscore.
- A missing required parameter is requested with the parameter routine.
- No symbols are substituted, and a comment is removed.
- An empty line returns `CLI$_NOCOMD`. Ctrl/Z returns the prompt
  routine's status, `RMS$_EOF`.
- A command that the table doesn't allow is signaled as a warning, with
  the part of the line that it concerns, and its status is returned.

`CLI$DISPATCH([userarg])` then calls the routine that the verb's
`ROUTINE` clause names, passing `userarg` as its only argument, and
returns the routine's status. The routine reads the command with
`CLI$PRESENT` and `CLI$GET_VALUE`.

`SYS$SYSROOT:[SYSHLP.EXAMPLES.CLI]` contains a complete example in
PL/I, named LEDGER. It uses both a command for the process and commands
inside the program, and its `README.TXT` explains how to build and run
it. [Section 12.6](PLI-MANUAL.md#126-dcl-command-routines-clipresent-and-related-routines)
of the PL/I manual and the FORTRAN manual's description of the system
subroutines show the routines in each language. The *Utility Routines
Manual*'s Example 4-1, in FORTRAN, runs on govax as printed.

#### A command for every process: CONSOLE.DCL

`SET COMMAND` changes the table of one process. To add a command for
every process, add a verb to the system's command grammar,
`SYS$MANAGER:CONSOLE.DCL`, before the file's last line (`end`). The
grammar uses govax's own notation. A verb with `/image=` runs that
image, which reads the command with `CLI$PRESENT` and `CLI$GET_VALUE`,
as for a verb that `SET COMMAND` added:

```text
    ! GREET, a command of this system's own, run by its image.
    type greet_styles
        keyword formal
        keyword casual

    verb greet/image="SYS$SYSTEM:GREET"
        parameter   names/type=$any/list/prompt="Whom"
        qualifier   times/type=$number
        qualifier   style/type=greet_styles
        qualifier   shout
```

govax reads the grammar when it starts, so the command is available
in the next session:

```text
$ GREET WORLD/STYLE=FORMAL
Good day, WORLD.
```

A command that govax itself provides can also be given an image. DCL
runs the image when it finds the image file, and govax's own command
when it doesn't, with no message. TYPE is one: its verb is `verb
type/image=SYS$SYSTEM:TYPE.EXE`, so DCL runs `SYS$SYSTEM:TYPE.EXE`, a
PL/I program, for every TYPE command while that file exists, and
govax's TYPE, built in, once it is deleted. TYPE.EXE reads host files
itself, with govax's HFSRTL routines. A qualifier the grammar marks
`/handler` runs govax's own command even when the image is there, for
work only govax's command can do; no command of govax's has one now. A
verb with `/image=` that govax does not provide reports an error when
its image is missing:

```text
%DCL-W-ACTIMAGE, error activating image SYS$SYSTEM:GREET
-CLI-E-IMAGEFNF, image file not found _DUA0:[SYSTEM.][SYSEXE]GREET.EXE;
```

The grammar's entries correspond to the clauses of a command
definition file. A parameter's name serves as its label, `/prompt=`
makes a parameter required (`/unless=qualifier` lets a command that
gives the qualifier leave it out), and `/label=`, `/required`,
`/placement=`, `/negatable`, `/present`, `/batch`, and `disallow`
correspond to their command definition clauses. The existing entries
in `CONSOLE.DCL` are examples. If govax can't read the edited grammar,
it displays `%GOVAX-W-SYSGRAMMAR` with the reason and uses its own copy
(see [When govax is upgraded](#when-govax-is-upgraded)). An entry can
have either an image or a built-in command, not both.

#### Differences from VMS

- A command table that `SET COMMAND/OBJECT` writes is in a format
  unique to govax. It contains the definitions as text, which you can
  examine with `DUMP`. A table that the VMS Command Definition Utility
  wrote can't be used with the govax `CLI$DCL_PARSE`, which returns
  `CLI$_INVREQTYP`.
- `SET COMMAND/TABLE=file` and `/OUTPUT=file`, which edit command table
  images on VMS, are refused with `%DCL-E-CMDTABLEFILE`. To add a
  command for every process, use `CONSOLE.DCL`.
- The `$CLI` system service doesn't decode the VMS request blocks, and
  `CLI$NEXT_QUAL` signals `GOVAX-E-NOTIMPL`.
- A listing's heading names the govax utility.

### Running programs built on VMS

An image that was linked on VMS runs in govax if either of the
following is true:

- It calls only system services and run-time routines that govax
  provides (Appendices A and B).
- It uses shareable images that you can supply as files (your own
  images, or the VMS images if you have them). These run as VAX code.

Copy the image to a govax volume with `COPY/BINARY` (or mount the VAX
disk that contains it), and run it:

```text
$ COPY/BINARY "prog.exe"/HOST DUA1:[WORK]PROG.EXE
$ RUN PROG
```

A program that calls a system service that govax doesn't yet provide
still links and starts. The call signals a condition:

```text
%SYSTEM-E-UNSUPPORTED, unsupported operation or function
-GOVAX-E-NOTIMPL, routine SYS$GETLUI is not implemented in govax
```

A call to a LIBRTL routine that govax doesn't provide signals the same
condition and names the routine. Condition handlers see these
conditions as they see any other. If no handler
stops the program, the call returns `SS$_UNSUPPORTED`.

Programs built by the VAX compilers also need the run-time library for
their language (`FOR$`, `BAS$`, `PAS$`, `DECC$`). govax implements part
of the C library and none of the others, so such programs need the
library images from a VMS system. govax uses the image of a library
when a logical name with the same name as the library points to it
(`DEFINE FORRTL SYS$SHARE:FORRTL.EXE`). Without such a logical name, a
call to a routine in a library that govax doesn't provide signals the
condition shown above, and the message identifies the library and the
offset of the routine in its transfer vector:

```text
%SYSTEM-E-UNSUPPORTED, unsupported operation or function
-GOVAX-E-NOTIMPL, routine at BASRTL+^X518 is not implemented in govax
```

Images that were linked by VMS V1 (such as a FORTRAN program from 1978)
also run. They call the system through the V1 system service vector at
`^X80000000`, which govax provides. They reach VMSRTL through global
sections at fixed addresses, so govax maps `SYS$SHARE:VMSRTL.EXE` (the
VMS 7 version, from a VMS system) at those addresses, followed by the
libraries that it uses. `RUN/DEBUG` of such an image stops at its main
program, as it does for any image. The debugger determines the language
(FORTRAN) from the debug symbols of the image and therefore uses the
decimal radix.

A FORTRAN program that runs with the VMS FORRTL library reads and
writes the terminal through its units 5 and 6 (SYS$INPUT and
SYS$OUTPUT), with FORTRAN carriage control. A record that begins with
`$` is a prompt, which leaves the cursor at the end of the line for the
reply, and a record that begins with `+` continues the current line.
The integer and floating-point edit descriptors (`I`, `O`, `Z`, `L`,
`F`, `E`, `D`, `G`) use the OTS$ conversion routines in govax. So do
the conversion routines that a program can call directly
(`OTS$CNVOUT`, and `OTS$CVT_T_D`, `_F`, `_G`, and `_H`). `SET DEBUG
RMS` displays each RMS call that the program makes, with its file or
record and its status. This is the quickest way to find out why the
I/O of such a program fails.

### Running govax programs on VMS

The objects that the govax MACRO assembler writes, and the images that
the govax LINK command writes, have the layout that the VMS tools
produce. A MACRO-32 program that calls only the VMS system services and
the VMS run-time libraries therefore runs on a real VAX as it is.

A program compiled by the govax FORTRAN or PL/I compiler also calls the
run-time library of its compiler: FTNRTL for FORTRAN, PLIGRTL for PL/I.
Both libraries are unique to govax, and no VMS system has them. The VAX
needs no FORTRAN or PL/I compiler to run such a program, but it does
need the library, built there from the same MACRO-32 sources that govax
uses. To run a compiled program on a VAX, follow these steps:

1. Compile the program with `/MACRO` (`FORTRAN/MACRO` or `PLI/MACRO`)
   to keep its MACRO-32 file.
2. Copy the files to the VAX: the program's `.MAR` files, and the
   library's sources from `SYS$SOURCES`. For FTNRTL, these are the
   `FTN_*.MAR` files and `FTNRTL.OPT`. For PLIGRTL, they are the
   `PLIRTL_*.MAR` files and `PLIGRTL.OPT`. A volume container that the
   VAX mounts ([Working on a VAX disk](#working-on-a-vax-disk)) or a
   BACKUP save set ([BACKUP](#backup)) can carry them.
3. On the VAX, assemble each module of the library with `MACRO`, and
   link the library as a shareable image with its options file. The
   build procedure on govax (`BUILDFTN.COM` or `BUILDPLIGRTL.COM`)
   lists the modules. Link without `/NOSYSLIB`, because the VMS LINK
   finds LIBRTL and MTHRTL in `IMAGELIB`. Do this before you define the
   logical name in the next step. Otherwise, the VMS LINK translates the
   logical name in `FTNRTL/OPTIONS` or `PLIGRTL/OPTIONS` and doesn't
   find the options file.
4. Define a logical name with the library's name that points to the new
   image. No privileges are needed, and the library doesn't have to be
   in `SYS$SHARE`.
5. Assemble the program's `.MAR` files with `MACRO`.
6. Link the program with an options file that contains the line
   `FTNRTL/SHAREABLE` or `PLIGRTL/SHAREABLE`. The govax LINK command
   finds the library without help, but the VMS LINK command must be
   told about it.
7. Run the program.

For example, for a PL/I program `METRIC`, with `METRIC.OPT` containing
the line `PLIGRTL/SHAREABLE`:

```text
$ MACRO PLIRTL_VECTOR,PLIRTL_CONTROL,PLIRTL_STREAM,PLIRTL_CONVERT
$ MACRO PLIRTL_BITS,PLIRTL_PICTURE,PLIRTL_STRING,PLIRTL_STORAGE
$ MACRO PLIRTL_CONDITION,PLIRTL_GOTO,PLIRTL_FILE,PLIRTL_PRINT
$ MACRO PLIRTL_GETLIST,PLIRTL_EDIT,PLIRTL_RECORD,PLIRTL_ENV
$ MACRO PLIRTL_FILEBIF,PLIRTL_DATA,PLIRTL_COMPLEX
$ LINK/SHAREABLE=PLIGRTL PLIGRTL/OPTIONS
$ DEFINE PLIGRTL DUA1:[WORK]PLIGRTL.EXE
$ MACRO METRIC
$ LINK METRIC,METRIC/OPTIONS
$ RUN METRIC
```

You build the library once. For each later program, copy its `.MAR`
files to the VAX and repeat steps 5 to 7, with the logical name
defined.

Note the following points:

- **Object modules.** Instead of the `.MAR` files, you can take the
  object modules that the `FORTRAN` and `PLI` commands write, and skip
  step 5. The govax MACRO assembler writes them in the layout of the
  VMS MACRO assembler. The checks on VMS 7.1 described in the language
  manuals used the `.MAR` files.
- **Images.** Link the program on the VAX rather than copying the
  image that govax linked. The VMS LINK then records the versions of
  LIBRTL, MTHRTL, and the run-time library that the VAX has.
- **Mixed languages.** A program needs every library that it calls. A
  PL/I program that calls FORTRAN routines that use FTNRTL needs both
  PLIGRTL and FTNRTL on the VAX.
- **Libraries that can't be moved.** The routines of HFSRTL, the host
  file library, are carried out by govax itself, not by VAX code, and
  VMS has no such library. A program that calls HFSRTL runs only on
  govax.

The [govax FORTRAN User's
Manual](FORTRAN-MANUAL.md#11-a-large-program-and-running-on-vms) and
the [govax PL/I User's
Manual](PLI-MANUAL.md#14-pligrtl-the-run-time-library) describe the
procedure for each language, what was checked on VMS 7.1, and the
small differences in output that remain.

### Processes

Each `RUN` command runs the image in your process, which is the console
process (named `SYSTEM`, with PID `00000301`). Programs can create
additional processes, which run concurrently with it:

- `SPAWN` and `LIB$SPAWN` create subprocesses that run DCL.
- `$CREPRC` creates a subprocess or a detached process that runs an
  image (or DCL, if it is given `LOGINOUT.EXE` and an input file).
- `SUBMIT` queues a batch job, which runs as a detached process that is
  logged in to an account ([6.7 Batch queues](#67-batch-queues)).

Processes communicate through mailboxes, common event flags, global
sections, the lock manager, and shared files, as on VMS. `SHOW SYSTEM`
lists the processes, `STOP` deletes a process, and the debugger's `SET
PROCESS` command lets you examine one. Section 15 describes how
processes are scheduled.

### Privileges

A VMS process holds a set of *privileges*. Each privilege permits one
kind of operation that VMS otherwise denies, such as entering names in
the system logical name table (SYSNAM), creating a permanent mailbox
(PRMMBX), or affecting processes in another group (WORLD). There are 39
privileges in all. govax checks every privilege that VMS checks, for
system services, `$QIO` functions, run-time library routines, lexical
functions, and DCL commands. Each check uses the privileges that the
process holds at the time of the request.

A process has four privilege masks. Each mask is 64 bits long, with one
bit for each privilege:

| Mask | Contents |
| --- | --- |
| Authorized (AUTHPRIV) | The privileges that the process is allowed to enable. |
| Permanent (PROCPRIV) | The privileges that the process holds between images. |
| Image (IMAGPRIV) | The privileges that the running image was installed with (see below). |
| Current (CURPRIV) | The privileges that the process holds now. Only this mask is checked. |

`SHOW PROCESS/PRIVILEGES` displays the authorized and current masks.
`F$GETJPI` returns all four (`AUTHPRIV`, `PROCPRIV`, `IMAGPRIV`,
`CURPRIV`), and `F$PRIVILEGE` tests the current mask.

`SET PROCESS/PRIVILEGES=(name,...)` and `F$SETPRV` enable and disable
privileges for the process. `NOname` disables one privilege, and `ALL`
and `NOALL` enable and disable every privilege. A program does the same
with the `$SETPRV` service, either temporarily (until its image exits)
or permanently. A privilege that the process is not authorized for is
not enabled unless the process holds SETPRV; `$SETPRV` enables the
other privileges and returns `SS$_NOTALLPRIV`. When an image exits, the
current mask is reset to the permanent mask.

The console process runs as `SYSTEM`, UIC `[1,4]`, unless `--user` logs
it in to a different account. The SYSTEM account is authorized for
every privilege and holds all of them, so no operation is denied to it
until it disables some. Its UIC also places it in the SYSTEM category
of every object's protection, which grants some access without any
privilege. For example, SYSTEM can write to the system logical name
table because the table's protection allows it, without SYSNAM. The
access that SYSTEM retains without privileges is the same access that
an account in a system group has on VMS.

```text
$ SET PROCESS/PRIVILEGES=(NOSYSNAM,NOSYSPRV,NOLOG_IO,NOPHY_IO)
$ DEFINE/SYSTEM/EXECUTIVE_MODE GREETING "HELLO"
$ SHOW LOGICAL/FULL GREETING
   "GREETING" [super] = "HELLO" (LNM$SYSTEM_TABLE)
$ SET TERMINAL/PERMANENT/WIDTH=80
%SET-W-NOTSET, error modifying TTA0:
-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation
```

In this example, the name was entered in the table because the table's
protection permits it, but it was created in supervisor mode. An
executive-mode name requires SYSNAM. Without SYSNAM, VMS creates the
name in the caller's mode and displays no message. `/PERMANENT`
requires LOG_IO or PHY_IO.

**What each privilege controls in govax.** A denied operation returns
`SS$_NOPRIV` ("insufficient privilege or object protection violation")
unless the table says otherwise. A DCL command displays the status
under its own message, or alone.

| Privilege | Controls |
| --- | --- |
| SYSNAM | Writing to the system logical name table when its protection doesn't permit it. Creating any logical name in an access mode more privileged than the caller's (without SYSNAM, the name is created in the caller's mode, with no message). `$MOUNT`'s system volumes (`MOUNT/SYSTEM`) and `$DISMOU` of one (`%SYSTEM-F-NOSYSNAM`), and of another group's group volume. |
| GRPNAM | Writing to the logical name table of your group when its protection doesn't permit it. `$MOUNT`'s group volumes (`MOUNT/GROUP`) and `$DISMOU` of your group's (`%SYSTEM-F-NOGRPNAM`). |
| SYSPRV | Membership in the SYSTEM category of every object: files, logical name tables, mailboxes, and sections. (Shareable logical name tables are created in `LNM$SYSTEM_DIRECTORY`, so creating one requires SYSPRV or a system UIC.) The name of a permanent mailbox. |
| BYPASS, READALL, GRPPRV | File protection (section 5) and the protection of other objects. Only BYPASS passes a volume's protection entirely. `IO$_SETPROTECTION` on another user's mailbox requires BYPASS or SYSPRV. |
| GROUP, WORLD | Operations on another process: `$WAKE`, `$SCHDWK`, `$CANWAK`, `$SUSPND`, `$RESUME`, `$SETPRI`, `$GETJPI`, `$FORCEX`, `$DELPRC`, and, from DCL, `STOP`, `SET PROCESS`, `SHOW PROCESS`, `F$GETJPI`, and `F$PID`. A process in your group requires GROUP (or WORLD), and any other process requires WORLD. A system UIC confers no additional access. `$GETLKI` for a lock in another group requires WORLD (`SS$_NOWORLD`). |
| ALTPRI | Setting a priority above your base priority. Without ALTPRI, `$SETPRI` and `$CREPRC` lower the requested priority to your base priority with no error, and `SET PROCESS/PRIORITY` displays `%SET-E-NOTSET, need ALTPRI privilege to elevate above base priority`. |
| TMPMBX, PRMMBX | `$CREMBX` for a temporary or a permanent mailbox. `$DELMBX` requires PRMMBX from any mode except kernel. An operator-assisted `$MOUNT` (either privilege, for the reply's mailbox). |
| PRMCEB | Creating a permanent common event flag cluster, and `$DLCEFC` for a cluster that another process created. |
| SYSGBL, PRMGBL | A system-wide or a permanent global section: `$CRMPSC` and `$DGBLSC`. |
| SYSLCK | `$ENQ` and `$GETLKI` for a system-wide resource from user or supervisor mode (`SS$_NOSYSLCK`). |
| DETACH, CMKRNL | `$CREPRC` with a UIC other than your own, or for a batch or network process. |
| SETPRV | `$CREPRC` that grants the new process privileges that you don't hold (without SETPRV, they are reduced to your own). `$SETPRV` for a privilege that you are not authorized for (`SS$_NOTALLPRIV`). |
| PSWAPM | `$LCKPAG`, `$SETSWM`, and the `PRC$M_PSWAPM` flag of `$CREPRC`. |
| ACNT | The `PRC$M_NOACNT` flag of `$CREPRC`. |
| NETMBX | `$CREPRC` for a network process. |
| OPER | The operator functions of `$SNDOPR`, and `$BRKTHRU` to another user or to every terminal (`SS$_NOOPER`). `$MOUNT`'s operator items (`MNT$_EXTENT`, `MNT$_FILEID`, `MNT$_QUOTA`, `MNT$_WINDOW`, and `MNT$_PROCESSOR`, which is `%MOUNT-F-NOOPER`). Attaching a container to a drive (`CONTAINER ATTACH`, `MOUNT/CONTAINER`, `GOVAX$MOUNT_CONTAINER`). `SET VOLUME/ACCESSED`. |
| LOG_IO, PHY_IO | Logical block I/O on a disk (either privilege) and physical block I/O (PHY_IO). `IO$_SETCHAR` on a terminal and `SET TERMINAL/PERMANENT` (either privilege). |
| CMKRNL, CMEXEC | `$CMKRNL` (CMKRNL) and `$CMEXEC` (either privilege). `INSTALL ADD` and `REMOVE` (CMKRNL; `%SYSTEM-F-NOCMKRNL`). |
| VOLPRO | `INITIALIZE/CONTAINER` on a container that already exists. `$MOUNT`'s owner and protection (`/OWNER_UIC`, `/PROTECTION`) and `/OVERRIDE`'s keywords for a shared, group, or system volume that you don't own, and `DISMOUNT/ABORT` of another job's shared volume (`%SYSTEM-F-NOVOLPRO`). `SET SECURITY/CLASS=VOLUME` of a volume that you don't control (with SYSNAM too for a volume mounted `/SYSTEM`); it doesn't let you use SET VOLUME. |

A caller that is already in a more privileged access mode needs no
privilege for `$CMKRNL`, `$CMEXEC`, `$SETPRV`, the SYSLCK check in
`$ENQ` and `$GETLKI` (executive and kernel modes), and `$DELMBX` (kernel
mode only). Every other check applies in every mode, which is how VMS
7.1 was observed to behave. `SHOW SYSTEM` lists every process for every
user, as on VMS, where SHOW is installed with WORLD. The machine
commands (section 6.10) require no privilege, but only the console
process can use them.

**Installed images.** `INSTALL ADD file/PRIVILEGED=(name,...)` enters
an image in the *known file list*. No matter who runs the image, the
specified privileges become its image privileges. They are enabled in
the current mask while the image runs and are removed when it exits.
This mechanism lets a program that the system manager trusts perform,
on behalf of any user, an operation that requires a privilege the user
doesn't hold. `INSTALL LIST [/FULL]` displays the list, and `INSTALL
REMOVE` removes an entry. ADD and REMOVE require CMKRNL. An entry
applies to the specific version of the file that was installed, on a
mounted volume, and the list lasts only for the session. The other
qualifiers (`/OPEN`, `/SHARED`, `/HEADER_RESIDENT`, ...) are recorded
and listed but have no effect. An image to be installed with
privileges must be linked `/NOTRACEBACK`. While an installed image
runs, `F$GETJPI`'s `IMAGNAME` is its entry's file, which has no
version.

As on VMS, an image installed with privileges is careful about its
shareable images: it finds each one only through an executive-mode or
kernel-mode logical name (`DEFINE/SYSTEM/EXECUTIVE_MODE`), or else in
`SYS$SHARE`, never through a name that a user defined; and each one must
be installed too, or the image doesn't run:

```text
%DCL-W-ACTIMAGE, error activating image MYSHR
-CLI-E-IMGNAME, image file _DUA1:[TOOLS]MYSHR.EXE;1
-SYSTEM-F-PRIVINSTALL, shareable images must be installed to run privileged image
```

STARTUP.COM installs the shareable images that govax supplies (LIBRTL,
MTHRTL, and the others), and the libraries govax stands for without an
image (FORRTL, BASRTL, and the others) count as installed. Install your own shareable images in
`SYSTARTUP_VMS.COM`. `HELP INSTALL` has the details.

**Tracing privilege checks.** `SET DEBUG PRIVILEGES` (or
`vax.debug.privileges`) writes a line for each decision. The line
shows the process, the access mode of the caller, the operation, the
privilege that it requires, and the result. Where the protection of a
logical name table might grant the operation first, the result of that
check is also shown on a line:

```text
$ SET DEBUG PRIVILEGES
$ DEFINE/GROUP/EXECUTIVE_MODE COLOR "BLUE"
DEBUG(PRIVILEGES): 00000301 SUPERVISOR mode: logical name: a mode inner to the caller's (needs SYSNAM): refused, SS$_NOPRIV
DEBUG(PRIVILEGES): 00000301 SUPERVISOR mode: logical name: write LNM$GROUP_000001: by its protection [1,*] (S:RWCD,O:R,G:R,W), granted, has RWCD (system,group,ownership); no privilege asked
$ SET DEBUG NOPRIVILEGES
```

The name was created in supervisor mode, which is the mode DCL runs
in; the first line shows why. To see which operations are denied to an
unprivileged user, log in to an account of your own (see [Accounts and
logging in](#accounts-and-logging-in) in section 5). You can also
create a process with a different UIC with `$CREPRC` (see
[Processes](#processes) earlier in this section). The `$SETIME`,
`$MOUNT`, and `$DISMOU` services, and the rights database and UAF
services, are not implemented, so they have no privilege checks.

### Limits

From the host shell, `--instruction-limit` and `--time-limit` stop a
program that runs for too long (the exit status is 124). At the prompt,
use Ctrl/C.

---

## 12. The debugger

The govax debugger is modeled on the VMS debugger. Its commands,
syntax, and output follow those of the VMS debugger, and it was checked
against debugger sessions recorded on VMS 7.3. It also has additional
commands, unique to govax, for examining the underlying machine
(registers, page tables, and the translation buffer).

The debugger comes in two forms:

- **The VMS debugger**, started by `DEBUG` or `RUN/DEBUG`, has the
  VMS debugger's commands only, and the `DBG>` prompt.
- **The machine debugger**, started by `SYSDEBUG` (or `DEBUG/SYSTEM`),
  has govax's machine commands as well (see [Machine commands unique to
  govax](#machine-commands-unique-to-govax)), and the `SYSDBG>` prompt.
  It needs the `CMKRNL` privilege.

The two forms are kept apart in single-user govax too, so that `DEBUG`
behaves as the VMS debugger does. `HELP` in each describes only its
own commands.

DCL commands are not available at the debugger's prompt. `EXIT`
returns to the `$` prompt.

### Starting the debugger

You can enter the debugger in four ways:

- **`RUN/DEBUG image`**, or `RUN` for an image that was linked with
  `/DEBUG`. The image is loaded and stopped at the first instruction of
  its main routine. (`RUN/NODEBUG` runs an image linked with `/DEBUG`
  without the debugger.) If RUN cannot read the debug symbol table of
  the image file, it displays `%DEBUG-W-NOSYMTAB` and runs the image
  without the debugger. The usual cause is a damaged image file.
- **`DEBUG`** at the `$` prompt. This starts a session on the machine
  in its current state, with no program running. Use it to examine
  memory or set breakpoints. After Ctrl/Y has interrupted a program,
  `DEBUG` takes that program under the debugger instead (see [Control
  keys](#control-keys)).
- **`SYSDEBUG`**, or `DEBUG/SYSTEM`, at the `$` prompt. This starts the
  machine debugger on the machine in its current state. Use it to work
  with the machine itself, or to assemble code.
- **A breakpoint** that is reached while a program runs under the
  debugger.

Each `RUN` command starts its image with a new debugger session, in the
same way that VMS gives each image its own debugger. This has the
following effects:

- The breakpoints, tracepoints, and watchpoints of an earlier session
  are discarded, including every special kind (such as `SET
  TRACE/INSTRUCTION` and `SET BREAK/FAULT`). The `SET STEP` defaults
  are also reset. This happens whether or not the new image runs under
  the debugger.
- The display settings (`SET MODE`, `SET TYPE`) are kept.
- The radix is set according to the language of the main module, as on
  VMS: hexadecimal for MACRO and decimal for FORTRAN. The instructions
  of a FORTRAN program are therefore displayed in decimal, as in `MOVAL
  L^11720,R11`. `SET RADIX` changes the radix, and `CANCEL RADIX`
  restores the language default.
- Before the new image starts, govax runs down any earlier image that
  was stopped and never exited.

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

A period within a name is part of the name, in any position except the
first. `EXAMINE T.I` and `EXAMINE E.` refer to symbols with those
names, and `MOD\R.TN\LOC.AL` is a path name. A period at the start of
an operand means "the contents of", so `.T.I` is the contents of `T.I`,
as in the VMS debugger.

`SET LANGUAGE FORTRAN` changes this interpretation, as it does on VMS.
In FORTRAN mode, `X.Y` selects a component of a record, and `R.X` is
the variable `X` in routine `R`. The command also sets the radix to
decimal. `SET LANGUAGE PLI` does the same for a PL/I program, where
`X.Y` is a member of a structure. In a program that was compiled with
`PLI/DEBUG`, the variables, lines, and routines are known by their PL/I
names (see [chapter 16 of the PL/I
manual](PLI-MANUAL.md#16-listings-and-debugging), or `HELP PLI_Programs` in
the debugger).

### A session

This session uses the factorial program from the MACRO-32 manual
([Loops, recursion, and
$FAO](MACRO32-MANUAL.md#loops-recursion-and-fao)). It stops in
`FACTORIAL` when the argument is 3, examines the state of the program,
and steps:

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

    R0:  00000006      R4:  00000000     R8:  00000000     AP:  7FDFFFAC
    R1:  00000000      R5:  00000000     R9:  00000000     FP:  7FDFFF98
    R2:  00000003      R6:  00000000     R10: 00000000     SP:  7FDFFF98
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

After the program exits, the debugger remains active until you enter
`EXIT`, as the VMS debugger does.

### Expressions and locations

An address or a value is specified as an expression:

| Form | Meaning |
| --- | --- |
| `200`, `^D512`, `%HEX 10` | Numbers in the input radix. The input radix is the default for the language (hexadecimal for MACRO) unless `SET RADIX` changes it. `^X`, `^D`, `^O`, and `^B` specify a radix explicitly. |
| `COUNT`, `FACTORIAL` | A symbol in the program (data, a label, or a routine). |
| `FACT\FACTORIAL\20$` | A path name: module, routine, and label. |
| `%LINE 34`, `FACT\%LINE 34` | The code for a source line. |
| `R0` ... `R11`, `AP`, `FP`, `SP`, `PC`, `PSL` | Registers. |
| `.address`, `.(AP+4)` | The contents of a location. |
| `+ - * /`, `EQL NEQ LSS LEQ GTR GEQ`, `AND OR NOT` | Operators. |
| `.` `%CURLOC`, `^` `%PREVLOC`, `\` `%CURVAL` | The current location, the previous location, and the last value displayed. |
| `A:B` | A range, for `EXAMINE`. |

### Commands

**Running**

| Command | Meaning |
| --- | --- |
| `GO [address]` | Run until a breakpoint, the end of the program, or Ctrl/C. |
| `STEP [n]` | Step one line, or `n` lines. `/INSTRUCTION` steps a single instruction. `/INTO` steps into called routines (the default is `/OVER`). `/RETURN` runs to the `RET` instruction of the routine. |
| `SET STEP keyword` | Change the defaults for `STEP`: `LINE` or `INSTRUCTION`, `OVER` or `INTO`, `[NO]SILENT`, `[NO]SOURCE`. |
| `CALL routine [(args)]` | Call a routine, as `CALLS` would. The routine runs until it returns, reaches a breakpoint, or is interrupted with Ctrl/C. When it returns, the debugger displays its value. See [Calling a routine](#calling-a-routine) below. |

**Eventpoints**

| Command | Meaning |
| --- | --- |
| `SET BREAK address` | Stop before the instruction at `address`. For a routine name, the breakpoint is placed after the entry mask. |
| `SET BREAK/CALL`, `/BRANCH`, `/LINE`, `/RETURN routine`, `/INSTRUCTION[=(op,...)]`, `/EXCEPTION` | Stop at every instruction of the specified kind, or when an exception is signaled. |
| `SET TRACE ...` | Same as `SET BREAK`, except that the debugger reports the event and continues. |
| `SET WATCH location` | Stop after an instruction changes the location. |
| `... /AFTER:n`, `/TEMPORARY`, `WHEN (cond)`, `DO (cmd;...)` | Skip the first `n` occurrences; remove the eventpoint after the first stop; stop only when the condition is true; run commands at the stop. |
| `SHOW BREAK`, `SHOW TRACE`, `SHOW WATCH` | List the eventpoints. |
| `CANCEL BREAK [/ALL] [address]`, ... | Remove eventpoints. |

**Examining and changing**

| Command | Meaning |
| --- | --- |
| `EXAMINE [/type] location[,...]` | Display data. The type comes from the program's symbols or from a qualifier: `/BYTE`, `/WORD`, `/LONGWORD`, `/QUADWORD`, `/OCTAWORD`, `/FLOAT`, `/D_FLOAT`, `/G_FLOAT`, `/H_FLOAT`, `/PACKED:n`, `/ASCII:n`, `/ASCIC`, `/ASCIZ`, `/ASCID`, `/DATE_TIME`, `/CONDITION_VALUE`, `/PSL`, `/PTE`. The radix qualifiers are `/HEX`, `/DECIMAL`, `/OCTAL`, and `/BINARY`. |
| `EXAMINE/INSTRUCTION location` | Disassemble, with symbolic names. `/OPERANDS` explains each operand. With no location, the command displays the instruction after the last one displayed. An address in a shareable image that has no symbols is displayed as `SHARE$image+offset`. |
| `DEPOSIT [/type] location = value` | Change memory or a register. `DEPOSIT/INSTRUCTION .PC = 'MOVL #1,R0'` assembles an instruction in place. `DEPOSIT/WORD PSL = 10` changes the low word of the PSL (in this case, setting the T bit). DEPOSIT can change only the low word of the PSL. |
| `EVALUATE [/radix] expr` | Display a value. `/ADDRESS` displays an address, and `/CONDITION_VALUE` displays the message for a status. |
| `SYMBOLIZE address` | Display the symbolic names for an address. |
| `SHOW CALLS`, `SHOW STACK` | Display the call frames. |
| `SHOW REGISTERS`, `SHOW PSL`, `SHOW name` | Display registers, including privileged registers (`SHOW P0BR`). |
| `SHOW IMAGE [/FULL]` | Display the loaded images. `/FULL` adds their sections, protections, and page states. |
| `SHOW MODULE [names] [/SHARE]`, `SHOW SYMBOL pattern [/ADDRESS] [/TYPE]`, `SHOW SCOPE` | Display the debug symbols of the program. `SHOW MODULE` lists the modules of the current image, with a language column when the modules are in different languages; `/SHARE` adds a line for each other image. `SHOW SYMBOL` lists the symbols of the modules that are set, followed by the global symbols of the image. |
| `SET SCOPE location[,...]`, `SET SCOPE/MODULE module`, `SET SCOPE/CURRENT n`, `CANCEL SCOPE` | Control where names are looked up and which call level's registers `EXAMINE`, `DEPOSIT`, and `EVALUATE` use. See [Scope](#scope) below. |
| `SET IMAGE image` | Make an image the current image, which `SHOW IMAGE` marks with `*`. |
| `EXAMINE/SOURCE location`, `TYPE [module\]line[:line]` | Display source lines, selected by the code at a location or by line number. |

#### Scope

A scope location in `SET SCOPE` is one of the following:

- The number of a call level, as `SHOW CALLS` lists them: 0 is the
  routine that the program is currently in, 1 is its caller, and so on.
- A routine or a module (`DBG89\REC`).
- `\`, the global scope.

The registers of an outer call level are the values that the level had
when it made its call, which the debugger recovers from the call
frames. The R0 and R1 values of an outer level are not available, and a
`DEPOSIT` to a register that a frame saved is written to the frame.

`SET SCOPE/CURRENT n` selects a level from the default scope list until
the program continues, and `SHOW SCOPE` marks that level with `*`.

A name can specify its own scope: `1\R2`, `REC 1\%R2` (the second
activation of REC, counting from the innermost), or `0\Y`. The built-in
symbols `%CURRENT_SCOPE_ENTRY`, `%NEXT_SCOPE_ENTRY`, and
`%PREVIOUS_SCOPE_ENTRY` are level numbers in the default scope list.

#### Calling a routine

`CALL` runs a routine of the program while the program is stopped. The
routine uses the stack of the program, below the frames that the
program has there. When the routine returns, the debugger displays the
value in R0. The program is then exactly as it was before the call. Its
registers, including R0 and R1, its PSL, and its location are
unchanged, and `GO` or `STEP` continues the program from the place
where it stopped.

Each argument is an expression, and the routine receives the value of
the expression. The VMS debugger writes such an argument with `%VAL`,
and govax accepts `%VAL` before an argument. The value of a name is its
address, so an argument that is a name passes its data by reference.
The other argument forms of the VMS debugger (`%REF`, `%DESCR`, and
`%ADDR`) are not available.

A breakpoint inside the routine stops the routine. At that stop,
`SHOW CALLS` displays the frames of the routine, a line that marks the
call, and the frames of the program. `GO` continues the routine. `EXIT`
ends the session and the program, and the routine does not return.

If the routine calls `SYS$EXIT`, the program exits. Its exit handlers
run, and the debugger displays the exit status in place of a returned
value.

In the following session, the program is stopped in its loop when
`TWICE` is called:

```text
DBG> STEP
stepped to CALLME\START\LOOP
     4: LOOP:   SOBGTR  R2,LOOP
DBG> EXAMINE R0,R2
CALLME\START\%R0:       00000000
CALLME\START\%R2:       00000005
DBG> CALL TWICE (%VAL 21)
value returned is 0000002A
DBG> EXAMINE R0,R2
CALLME\START\%R0:       00000000
CALLME\START\%R2:       00000005
DBG> SET BREAK TWICE
DBG> CALL TWICE (4)
break at routine CALLME\TWICE
     8:         MOVL    4(AP),R2
DBG> SHOW CALLS
 module name     routine name      line                rel PC           abs PC
*CALLME          TWICE                8               00000002         0000020E
----- above routine called from DEBUG CALL command
*CALLME          START                4               00000005         00000205
DBG> GO
value returned is 00000008
```

**Settings**

| Command | Meaning |
| --- | --- |
| `SET RADIX [/INPUT\|/OUTPUT] radix` | Set the radix to decimal, hexadecimal, octal, or binary. |
| `SET MODE [NO]SYMBOLIC`, `OPERANDS`, `[NO]LINE` | Set display modes. |
| `SET TYPE [/OVERRIDE] type` | Set the default type for `EXAMINE` and `DEPOSIT`. |
| `SET SOURCE [/MODULE=name] dir,...` | Specify where to find source files, for every module or for one module. See also `SHOW SOURCE` and `CANCEL SOURCE [/MODULE=name]`. |
| `@file` | Execute debugger commands from a file (the default type is `.COM`). With `SET OUTPUT VERIFY`, each line is echoed as it is executed. |
| `SET LOG file`, `SET OUTPUT [NO]LOG,[NO]VERIFY,[NO]TERMINAL` | Log the session, to `DEBUG.LOG` unless `SET LOG` names a different file. The log records each command as entered and each line of output after a `!`, so that the log can itself be executed with `@`. |
| `SHOW LOG`, `SHOW OUTPUT` | Display whether the session is being logged, and the other output settings. |
| `EXIT`, `QUIT` | End the session, along with any program that is still running under it. `EXIT` runs the program's exit handlers first, and `QUIT` doesn't. In an `@` file, these commands end the file. |

As on VMS, a command procedure can supply commands to the debugger.
`DEFINE/USER_MODE DBG$INPUT file` before `RUN/DEBUG` causes the debugger
to read commands from that file instead of from the terminal. When the
debugger reaches the end of the file, the session (and the RUN command)
ends. The following example runs a program under the debugger with the
commands in `TRACE.DBG` and logs the session to `TRACE.DLG`:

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

The debugger steps a program from outside the emulated machine and
never uses the T bit, so you can debug a program that traces itself
([A program that traces
itself](MACRO32-MANUAL.md#a-program-that-traces-itself) in the MACRO-32
manual). The behavior matches the VMS 7.1 debugger:

- When a breakpoint is set at an instruction that has a trace fault
  pending before it, the breakpoint takes the trace. The program's
  handler doesn't see it, and `EXAMINE PSL` shows the T bit set and TP
  clear.
- Continuing from a breakpoint or a step, with `GO` or `STEP`, executes
  one instruction and then clears the program's T bit, so the program
  receives no further trace faults. A T bit that was set with `DEPOSIT`
  is cleared in the same way.
- A breakpoint in the program's trace handler doesn't disturb tracing.
  After `GO` from that breakpoint, the program receives every trace
  fault.
- `SET BREAK/EXCEPTION` stops at each `SS$_TBIT` condition, at the
  instruction that the trace fault precedes. `GO` passes the condition
  to the program's handler, and tracing continues.
- An unhandled `SS$_TBIT` condition stops the program as any unhandled
  condition does. `GO` displays `%DEBUG-I-CONFROMEXC, WARNING:
  continuing after severe error; integrity not guaranteed` and
  continues the program.

In the following session, `SET BREAK/EXCEPTION` stops the example
program at its first trace fault, and the program's handler then
receives the fault. The breakpoint on the `SOBGTR` instruction takes
the next trace fault, and the `GO` from that breakpoint ends the
tracing:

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

### Debugging in a multiuser system

In a multiuser system (see [A multiuser system](#a-multiuser-system)), each
user debugs their own program, as on VMS. `RUN/DEBUG` in a session, or
in a subprocess, starts a debugger that belongs to that process alone.
Its `DBG>` prompt is displayed at the user's own terminal.

A process's debugger works as follows:

- It stops only its own program. While one user's program waits at the
  `DBG>` prompt, the other users' programs keep running.
- Its breakpoints stop only its own process, even in a shareable image
  that other users are running at the same time.
- It reads memory as the program sees it. An address that the program
  cannot read, such as one in system space, gives `NOACCESSR`.
  `DEPOSIT` can change the program's own code, but not a page that it
  shares with other processes, which gives `NOACCESSW`.
- It has the VMS debugger's commands only. The machine commands are
  refused, as they are in single-user `DEBUG`.
- It reads its commands from the user's terminal, even when a command
  procedure runs the program, as VMS's debugger does. DCL then skips the
  procedure's data lines that follow the `RUN` and displays
  `%DCL-W-SKPDAT`. In a batch job, which has no terminal, the debugger
  reads its commands from the job's file.
- Ctrl/C during `GO` stops the program and returns to the `DBG>` prompt
  on a new line, with no message. The single-user debugger does the
  same when it runs an image.
- After the debugger's `EXIT`, `$STATUS` is `%X10028009`, the
  debugger's success status, as on VMS.
- `CALL` displays the value that the routine returned, in R0:

  ```text
  DBG> CALL TWELVE
  value returned is 0000000C
  ```

In this session, a user stops in `BUMP`, a routine in a shareable image
named `SHR`, and then tries to read an address in system space:

```text
$ RUN/DEBUG DUA1:[SHR]MAIN

         GOVAX DEBUG

%DEBUG-I-INITIAL, Language: MACRO, Module: MAIN
DBG> SET IMAGE SHR
DBG> SET BREAK BUMP
DBG> GO
%DEBUG-I-DYNMODSET, setting module SHR
break at routine SHR\BUMP
     4:         ADDL3   #1,4(AP),R0
DBG> EXAMINE 80043600
%DEBUG-E-NOACCESSR, no read access to address 80043600
DBG> GO
%DEBUG-I-EXITSTATUS, is '%SYSTEM-S-NORMAL, normal successful completion'
DBG> EXIT
$
```

The operator can read the same address with the machine debugger.
`SYSDEBUG` can be used only at the console session, and needs the
`CMKRNL` privilege:

```text
$ SET PROCESS/PRIVILEGES=CMKRNL
$ SYSDEBUG
SYSDBG> EXAMINE 80043600
80043600:       800411FC
SYSDBG> EXIT
$
```

While the `SYSDBG>` prompt is displayed, the whole machine is stopped:
no user's program runs, and any input typed at other terminals waits.
`GO`, `STEP`, and `CALL` run every process until the debugger stops
again, and `EXIT` lets the system continue.

### Machine commands unique to govax

These commands are not part of the VMS debugger. They operate on the
emulated machine itself, so only the machine debugger (`SYSDEBUG`, at
the `SYSDBG>` prompt) has them. `DEBUG` refuses each one and names
`SYSDEBUG`:

```text
DBG> SHOW TB
%DEBUG-E-SYNTAX, command syntax error at or near 'TB'
%DEBUG-I-SYSDEBUG, 'SHOW TB' is a SYSDEBUG command
```

The machine commands are:

| Command | Action |
| --- | --- |
| `SHOW CPU_STATUS` | Display every register, including the privileged registers, and the stack pointer for each access mode. |
| `SHOW PAGE address` | Display the page table entry for an address and its form (valid, demand zero, in transition, in the page file, ...). |
| `SET PTE address field=value` | Change a page table entry. |
| `SHOW MEMORY [/STATISTICS]` | Display the memory regions and, with paging on, the page lists and page fault counts. |
| `SHOW TB` | Display the translation buffer. |
| `SHOW SCB` | Display the system control block, which holds the exception and interrupt vectors. |
| `SHOW EXCEPTIONS` | Display recent machine faults and exceptions. |
| `SET BREAK/FAULT=code` | Stop when a machine fault is about to be delivered. |
| `SHOW SHIM` | Display the stubs that represent run-time library routines. |
| `SHOW STRING_POOL`, `CANCEL STRINGS` | Display the console's string pool, where the interactive assembler stores its string constants, and empty it. A multiuser system has no string pool: every process would share it, so it is closed at the start, and a quoted string in an expression is refused (`%CLI-E-POOLCLOSED`). |
| `SHOW PROCESS`, `SET PROCESS pid` | List the processes, and examine the registers and memory of another process. |
| `SHOW KSP`, `ESP`, `SSP`, `USP`, `ISP` | Dump the stack of an access mode. |
| `SET MODE KERNEL` (or `EXECUTIVE`, `SUPERVISOR`, `USER`) | Switch the access mode of the CPU. |
| `SET PSL field=value`, `SET VM`, `SET NOVM` | Change the PSL, and turn memory management on or off. |
| `SHOW INSTRUCTIONS[/PROFILE]` | Display the instruction set. With `/PROFILE`, display how many times each instruction was executed. |
| `SHOW SYMBOL/SYSTEM pattern` | Display the predefined machine symbols (`PTE$K_UR`, `VAX$PR_SBR`, ...). |

### The interactive assembler

`ASM` at the `SYSDBG>` prompt assembles VAX instructions directly into
memory, either one line at a time (the prompt changes to `ASM>`) or
from a file. It accepts MACRO syntax and has some additional
directives, such as `.BASE`, which sets the address at which code is
assembled. `.END` returns to the `SYSDBG>` prompt, and `.END name` also
calls the routine `name`. With the assembler, you can use the debugger
to experiment with instructions:

```text
$ SYSDEBUG
SYSDBG> ASM
ASM> .BASE ^X1000
ASM> START:: MOVL #5, R1
ASM>  CLRL R0
ASM> LOOP: ADDL2 R1, R0
ASM>  SOBGTR R1, LOOP
ASM> DONE:: NOP
ASM> .END
SYSDBG> EXAMINE/INSTRUCTION START:DONE
START:  MOVL     S^#05,R1
00001003:       CLRL     R0
LOOP:   ADDL2    R1,R0
00001008:       SOBGTR   R1,LOOP
DONE:   NOP
SYSDBG> SET BREAK DONE
SYSDBG> DEPOSIT PC = START
SYSDBG> STEP/INSTRUCTION 3
stepped to 00001008: SOBGTR R1,^X00001005
SYSDBG> EXAMINE R0,R1
%R0:    00000005
%R1:    00000005
SYSDBG> GO
break at 0000100B
SYSDBG> EVALUATE/DECIMAL R0
15
SYSDBG> EXIT
```

As in MACRO, numbers in the assembler are decimal unless they have a
radix prefix (`^X1000`). Code that is assembled in this way runs in
user mode. Privileged instructions such as `HALT` cause a fault in user
mode, as they do on a real VAX (`%SYSTEM-F-OPCDEC`), so end a test with
a breakpoint, as in the example. `HELP ASM DIRECTIVES` at the `SYSDBG>`
prompt describes the assembler directives.

`ASM file` locates its file in the same way that `RUN` does:

- A VMS file specification (`ASM SYS$SOURCES:KERNEL.ASM`) names a file
  on a mounted volume.
- A host path (`ASM "./my.asm"`) names a host file.
- A bare name refers to a file in the default directory, when the
  default directory is on a volume.
- If a bare name is not found there, or if the default is on the host,
  the assembler searches the host's current directory, the `--path`
  directories, and the files built into govax.

A `.INCLUDE` directive with a bare name looks first in the location of
the including file, on the same volume or in the same host directory.

The debugger's `HELP` command covers each of its commands: `HELP SET
BREAK`, `HELP EXAMINE /INSTRUCTION`, `HELP EXPRESSIONS`, and so on.
`HELP` at `DBG>` reads the `DEBUG` module of `SYS$HELP:DBG$HELP.HLB`,
which describes the VMS debugger's commands, and `HELP` at `SYSDBG>`
reads its `SYSDEBUG` module, which adds the machine commands. Like HELP
in the VMS debugger, it then prompts for a subtopic (`DEBUG SET
Subtopic?`, or `SYSDEBUG SET Subtopic?`). Pressing Return moves up one level until the `Topic?`
prompt, where Return ends HELP. When the debugger is reading its
commands from a file (`DBG$INPUT` or `@`), the next lines of the file
are used as the responses to the prompts, so the file needs an empty
line for each level that HELP must move up.

---

## 13. The EDT editor

EDT is the text editor of VMS, and the editor that `EDIT` runs unless
you choose another. govax's EDT follows the EDT of VMS 7.1 (V3.12). EDT
runs inside govax and needs no access to the host. You can use it at the
console, at any terminal of a multiuser system, in an SSH session, and
in a command procedure or a batch job, where EDT reads its commands
from the lines that follow the `EDIT` command.

EDT starts in line mode: it displays the first line of the file, and
reads commands at its `*` prompt. The `CHANGE` command enters change
mode, whose form depends on the terminal:

- At a VT100, change mode is a screen. In [keypad mode](#keypad-mode),
  the default, the keys of the keypad edit the text. After `SET
  NOKEYPAD`, in [nokeypad mode on the screen](#nokeypad-mode-on-the-screen),
  you type nokeypad commands at the foot of the screen.
- At a hardcopy terminal, or after `SET TERMINAL HCPY`, change mode is
  [hardcopy change mode](#hardcopy-change-mode), which reads a line of
  nokeypad commands at a time.
- At a VT52, govax has no change mode, and `CHANGE` displays
  `Unrecognized command`.

This chapter describes how to start and end EDT, line mode, the three
forms of change mode, the keypad of a Mac, the size of the screen,
startup files, macros, journal files, and help. The last section
compares EDT with the host editor that `EDIT/HOST` runs (see
[EDIT](#edit)).

### Starting and ending EDT

```text
EDIT/EDT [/[NO]COMMAND[=file-spec]] [/[NO]CREATE] [/[NO]JOURNAL[=file-spec]]
         [/[NO]OUTPUT[=file-spec]] [/READ_ONLY] [/RECOVER] [file-spec]
EDIT [qualifiers] [file-spec]
```

`EDIT` without `/EDT` runs EDT, unless `SET EDITOR/DEFAULT=HOST` has
chosen the host editor (see [EDT and the host
editor](#edt-and-the-host-editor)). If you name no file, EDT prompts for
one (`_File:`).

| Qualifier | What it does |
| --- | --- |
| `/COMMAND=file-spec`, `/NOCOMMAND` | Runs the startup file that you name, or no startup file (see [EDT startup files](#edt-startup-files)). |
| `/CREATE`, `/NOCREATE` | If the file doesn't exist, `/CREATE` (the default) starts EDT with an empty buffer, and `/NOCREATE` ends EDT. |
| `/JOURNAL=file-spec`, `/NOJOURNAL` | Names the journal file, or writes no journal file (see [EDT journal files and recovery](#edt-journal-files-and-recovery)). |
| `/OUTPUT=file-spec`, `/NOOUTPUT` | Names the file that `EXIT` writes, or writes no file. |
| `/READ_ONLY` | Writes no journal file, and no file on `EXIT`. |
| `/RECOVER` | Replays the journal file of a session that was lost. |

`EXIT` writes a new version of the input file, or the file that
`/OUTPUT` or `EXIT`'s file-spec names, what that leaves out taken from
the input's name. The file has variable-length records with
carriage-return carriage control, unless the input had fixed-length
records, which `EXIT` keeps. A file that doesn't exist is created when
you exit: EDT starts with `Input file does not exist`, unless
`/NOCREATE` is given, in which case EDT ends. `/READ_ONLY` and
`/NOOUTPUT` write no file on `EXIT`, which then requires a file-spec.
For a file that isn't standard text, EDT displays `Input file does not
have standard text file format`: it reads a file of fixed-length
records, and starts empty for a relative or indexed file. If the file
can't be written, EDT displays the reason and keeps running, so that
your changes can be written elsewhere.
`$STATUS` after `EXIT` or `QUIT` is `%X00000001`.

Ctrl/C cancels the line being read, and EDT displays `CTRL/C ignored`;
during a long command, such as a `TYPE WHOLE` of a large file, it stops
the command, and EDT displays `Aborted by CTRL/C`.
Ctrl/Y interrupts EDT as it interrupts a program: `CONTINUE` resumes
it. Three Ctrl/Z in a row at the `*` prompt end EDT, as `QUIT` does.
In a command procedure, EDT reads its commands, and the lines that
`INSERT` inserts, from the procedure's lines after the command. EDT
runs a startup file of commands when it starts (see [EDT startup
files](#edt-startup-files)). It records each session in a journal file,
and the `/RECOVER` qualifier replays the journal file of a session that
was lost (see [EDT journal files and
recovery](#edt-journal-files-and-recovery)).

### Line mode

A command acts on a range of lines, in a buffer. A range is one of:

| Range | Lines |
| --- | --- |
| `.` | The current line (the default for most commands). |
| `3`, `2.1` | The line with that number. |
| `"text"`, `-"text"` | The next line containing `text`, searching forward, or backward with `-`. |
| `BEGIN`, `END` | The first line; the end of the buffer, `[EOB]`. |
| `+n`, `-n` | `n` lines after or before the current line. |
| `FIRST`, `LAST` | The first line; the line that was current in the buffer you last left. |
| `WHOLE`, `REST`, `BEFORE` | The whole buffer; the current line to the end; the lines above it. |
| `SELECT` | The lines of the select range that change mode's `SEL` or `SSEL` set. |
| r1 `THRU` r2, r1`:`r2 | The lines from r1 to r2. |
| r `FOR` n, r `#` n | `n` lines starting at r. |
| `ALL "text"` [`IN` r] | The lines of r (the whole buffer by default) containing `text`. |
| r1 `AND` r2, r1`,` r2 | The lines of both. |

A range can be prefixed with a buffer, `=name`. EDT starts with the
buffers `MAIN`, which holds the file, and `PASTE`; naming any other
buffer creates it. These commands are available, each with the fewest
letters it can be shortened to in capitals:

| Command | What it does |
| --- | --- |
| `T`YPE [range] | Displays lines, each with its line number. `/BRIEF[:n]` shows the first `n` characters (10 by default); `/STAY` leaves the current line where it was. A range alone is a `TYPE`; an empty line displays the next line. |
| `I`NSERT [range] [`;`text] | Inserts the line `text`, or the lines you type until Ctrl/Z, above the range's first line. |
| `R`EPLACE [range] [`;`text] | Deletes the range and inserts in its place. |
| `D`ELETE [range] | Deletes lines. |
| `CO`PY range `TO` range | Copies lines above the target's first line. `/DUPLICATE:n` copies them `n` times. |
| `M`OVE range `TO` range | Moves lines. |
| `F`IND range | Makes the range's first line current, displaying nothing. `FIND =name` goes to a buffer. |
| `S`UBSTITUTE`/`s1`/`s2`/` [range] | Replaces `s1` with `s2` in each line of the range, displaying each line changed. Any character not a letter or digit can be the delimiter. `/BRIEF` and `/NOTYPE` change what is displayed. |
| `S`UBSTITUTE `N`EXT [`/`s1`/`s2`/`], `N`EXT | Replaces the next occurrence after the last. |
| `RES`EQUENCE [range] | Renumbers lines; `/SEQUENCE:start:step` chooses the numbers. |
| `CL`EAR name | Deletes a buffer; `MAIN` and `PASTE` are emptied instead. |
| `INC`LUDE file-spec [range] | Inserts the lines of a file above the range's first line. |
| `WR`ITE file-spec [range] | Writes lines to a file, the whole buffer by default. `/SEQUENCE` writes each line's number before it. |
| `P`RINT file-spec [range] | Writes lines to a file as `TYPE` displays them, for printing, the whole buffer by default. |
| `FIL`L [range] | Fills lines into paragraphs as wide as `SET WRAP`, or the screen less one. |
| `TA`B `A`DJUST n [range] | Moves lines n tab stops right, or left with `-n`. |
| `C`HANGE [range] [`;`commands] | Enters hardcopy change mode at the range's first line, or where change mode last left the cursor, and runs the nokeypad commands after `;`. |
| `SE`T, `SH`OW | Settings: below. |
| `DEF`INE `K`EY | Gives a key a definition for keypad mode (see [Keypad mode](#keypad-mode)). |
| `DEF`INE `M`ACRO name | Makes a buffer's lines a command (see [EDT macros](#edt-macros)). |
| `H`ELP [topic ...] | Displays help on EDT's commands (see [EDT help](#edt-help)). |
| `EX`IT [file-spec] | Writes `MAIN` to the file and ends EDT. `/SEQUENCE` writes the line numbers. |
| `QUIT` [`/SAVE`] | Ends EDT without writing the file. |

`COPY`, `DELETE`, `MOVE`, and `SUBSTITUTE` accept `/QUERY`: EDT
displays each line and asks `?`, to which you answer `Y`es, `N`o,
`A`ll (the rest without asking), or `Q`uit. A string is searched for
by `SET SEARCH`'s rules: `GENERAL` (the default) ignores case and
accents, `EXACT` doesn't, `CASE INSENSITIVE` ignores only case,
`DIACRITICAL INSENSITIVE` ignores only accents, and in `WPS` a small
letter you type matches either case, and a capital only a capital. `SHOW` displays any setting,
and `SHOW BUFFER` lists the buffers. The other settings are
`[NO]NUMBERS`, `[NO]SUMMARY` (whether `EXIT` displays the file's name
and count of lines), `WRAP`, `TAB`, `CASE UPPER|LOWER|NONE` (marks
capital or small letters with `'`), `TEXT END|PAGE`, `SCREEN` (the
width), `TERMINAL` (its words `VT100`, `VT52`, `HCPY`, and the rest in
full), `ENTITY`, `CURSOR`, `LINES`, `PROMPT` (the prompts of line mode,
the insert state, `/QUERY`, and hardcopy change mode), `MODE`,
`HELP` (the help library), `COMMAND` (the startup file), `[NO]VERIFY`
(whether the commands of a startup file and a macro are displayed), and
the screen modes' `[NO]AUTOREPEAT`, `[NO]FNF`, `[NO]KEYPAD`,
`[NO]QUIET`, `[NO]REPEAT`, and `[NO]TRUNCATE`. Control characters and 8-bit characters are displayed as
symbols such as `<TAB>`, `<ESC>`, and `<A'>`, unless `SET TERMINAL
EIGHTBIT` is in effect, for 8-bit letters.

EDT numbers lines 1, 2, 3, and so on. A line inserted between two lines
gets a number between theirs (4.1, 4.2), and `RESEQUENCE` or reading
the file again renumbers them. Several commands can be given on one
line, separated by `;`. A command EDT can't carry out displays the
command with a caret below where it failed, and then the error.

```text
$ EDIT/EDT MEMO.TXT
    1       Dear Pat,
*MOVE 2 TO END
1 line moved
*SUBSTITUTE/Tuesday/Wednesday/ WHOLE
    3       The meeting is on Wednesday,
1 substitution
*INSERT "Regards";Please bring the report.
    5       Regards, Lee
*TYPE WHOLE
    1       Dear Pat,
    3       The meeting is on Wednesday,
    4       at ten in the morning.
    4.1     Please bring the report.
    5       Regards, Lee
[EOB]
*RESEQUENCE WHOLE
5 lines resequenced
*COPY "report" TO =NOTES
1 line copied
*SHOW BUFFER
=NOTES  1       lines
 MAIN   5       lines
 PASTE  No      lines
*TYPE =MAIN WHOLE
    1       Dear Pat,
    2       The meeting is on Wednesday,
    3       at ten in the morning.
    4       Please bring the report.
    5       Regards, Lee
[EOB]
*EXIT
DUA1:[WORK]MEMO.TXT;2 5 lines
$
```

### Hardcopy change mode

In hardcopy change mode EDT shows the current line after each command
line, the character the cursor is on in brackets: `[<CR>]` is the end of
the line, and `[EOB]` the end of the buffer. It prompts `C*`. A command
line holds any number of nokeypad commands, with or without blanks
between them, run in turn; the first that fails stops the line, and EDT
rings the bell and displays the error above the line. An empty line
shows the line again.

A command is a verb and, for most verbs, an entity: what the command
acts on, from the cursor to where the entity ends. A count before an
entity repeats it, and a sign gives its direction: `3W` is three words
forward, `-L` a line back. An entity alone moves the cursor. Without a
sign, an entity goes the way `ADV` or `BACK` last set, forward at
first. A count before a verb repeats the verb, and parentheses repeat a
group of commands: `2(DW L)`.

| Entity | What it is |
| --- | --- |
| `C` | A character. |
| `W`, `BW`, `EW` | A word; back to a word's start; forward to the next. |
| `L`, `BL`, `EL`, `NL` | A line; back to the line's start; to its end; to the next line's start. |
| `SEN`, `BSEN`, `ESEN` | A sentence (`SET ENTITY SENTENCE`); its start; its end. |
| `PAR`, `BPAR`, `EPAR` | A paragraph (two line ends in a row, or `SET ENTITY PARAGRAPH`). |
| `PAGE`, `BPAGE`, `EPAGE` | A page (a form feed, or `SET ENTITY PAGE`). |
| `BR`, `ER` | The buffer's start; its end. |
| `V` | The same column of the next or previous line. |
| `"text"`, `'text'` | The next place `text` is found (`SET SEARCH` decides how); `""` searches again. |
| `SR` | The select range. |

| Verb | What it does |
| --- | --- |
| `D`entity, `R`entity | Deletes. A character, word, or line deleted is kept for `UNDC`, `UNDW`, `UNDL`. `DW` from inside a word deletes the whole word, as `CUTW` cuts it; `DEW` deletes from the cursor. |
| `I`text`^Z` | Inserts text before the cursor; `^Z` ends it, or the end of the line. |
| `^`c, n`ASC` | Inserts the control character Ctrl/c, or the character of code n. |
| `DATE` | Inserts the date and time. |
| `UNDC`, `UNDW`, `UNDL` | Puts back the last character, word, or line deleted. |
| `SEL`, `DESEL`, `TGSEL`, `SSEL"text"` | Starts the select range at the cursor; cancels it; either; selects the text found. |
| `CUT`entity[`=`buffer], `APPEND`entity[`=`buffer] | Moves the text to a buffer (`PASTE` unless named), replacing its text or adding to it. |
| `PASTE`[`=`buffer] | Inserts a buffer's text before the cursor. `KS` then moves onto the text's last character (first, going back). |
| `S/`s1`/`s2`/`, `SN` | Replaces the next `s1` with `s2`; `SN` does it again. Any character not a letter can be the delimiter. |
| `CHGC`, `CHGL`, `CHGU`entity | Changes the case of letters: inverts it, or makes them small or capitals. |
| `DLWC`, `DUPC`, `DMOV` | Makes the cursor's later moves change the case of what they pass over, or not. |
| `FILL`entity | Fills the entity's lines to `SET WRAP`'s width. |
| `TAB`, `TADJ`entity | Inserts a tab, or an indent at a line's start under `SET TAB`; moves lines' indent. `TC`, `TD`, `TI` set the indent level. |
| `ADV`, `BACK`, `CLSS`, `BELL` | Sets the direction; forgets the search string; rings the bell. |
| `EXT` commands | Runs line mode commands, then shows the line. |
| `EX`, Ctrl/Z | Returns to line mode. |
| `QUIT` | Ends EDT without writing the file. |

`REF`, `TOP`, `SHL`, and `SHR` change only a screen, and `XLATE`
passes text to a calling program, which EDT run from DCL hasn't. `DEFK`
asks for a key to define, and `HELP` shows the keypad's help, as Ctrl/K
and PF2 do in [keypad mode](#keypad-mode). In hardcopy change mode, no
key can be defined. There, `HELP` displays a diagram of the keypad, and
then the help for each key that you press, until you press the space
bar.

```text
$ EDIT/EDT MEMO.TXT
    1       Dear Pat,
*SET TERMINAL HCPY
*CHANGE
[D]ear Pat,
C*L CUTL
[T]he meeting is on Tuesday,
C*S/Tuesday/Wednesday/
The meeting is on Wednesday[,]
C*EL I at ten in the morning^Z
The meeting is on Wednesday, at ten in the morning[<CR>]
C*W 3W
in the second [f]loor room.
C*-2W DW
in [s]econd floor room.
C*L PASTE
[R]egards, Lee
C*EXT TYPE WHOLE
    1       Dear Pat,
    3       The meeting is on Wednesday, at ten in the morning
    4       in second floor room.
    4.1     Please bring the report.
    5       Regards, Lee
[EOB]

[D]ear Pat,
C*EX
*EXIT
DUA1:[WORK]MEMO.TXT;2 5 lines
$
```

### Nokeypad mode on the screen

At a VT100, after `SET NOKEYPAD`, `CHANGE` clears the screen and shows
the buffer in a window: the top rows of the page, as many as `SET
LINES` says (the page less two, 22 on a 24-line terminal). The cursor
is on the current line, which `CHANGE` puts on `SET CURSOR`'s top row.
The page's last two rows are the command row and the message row.

Commands are typed on the command row in reverse video, and run when
RETURN is pressed. The same nokeypad commands as hardcopy change mode
are accepted, and a line holds any number of them. DELETE erases the
last character typed, and Ctrl/U the whole line. Any other control
character goes into the line, shown as `^` and its letter, so Ctrl/Z
doesn't return to line mode here; `EX` does. The arrow keys move the
cursor at once when nothing has been typed. UP and DOWN keep the
column the cursor started in. A command that fails rings the bell
and displays its error on the message row, which the next key clears
(`SET QUIET` drops the bell).

After this command line, `2L S/Tuesday/Wednesday/` and then `EL`
typed, the screen of a short memo is:

```text
Dear Pat,

The meeting is on Wednesday,
in the second floor room.

Regards, Lee
[EOB]
   (rows 8 to 22 empty)
EL
```

The window moves as the cursor does. When the cursor goes below `SET
CURSOR`'s bottom row (row 15 of 22, by default) the window scrolls down
to keep it there, and above its top row (row 8) the window scrolls up.
Near the buffer's ends the window stops: it never starts above the
buffer's first line, and `[EOB]` is never above its last row. `SET CURSOR
top:bottom` sets the two rows, counted from 0, and `SET LINES n` the
window's height (it pulls `SET CURSOR`'s rows in to fit). `TOP` puts
the current line at the window's top, when the lines below it fill the
window, and keeps it there while the cursor moves within the window. `SHL` and `SHR` shift the view 8 columns left
or right, and `REF` draws the screen again.

A line wider than the screen shows its first columns and a diamond (◆)
in the last one. Under `SET NOTRUNCATE` a long line goes on to the rows
below, each beginning with the diamond. `SET SCREEN 132` at a terminal
80 or 132 columns wide switches it to 132 columns.

`I` or `R` alone, without `^Z`, starts the insert state: `I` stays on
the command row, and each key typed goes into the text at the cursor.
RETURN splits the line, DELETE erases the character before the cursor,
and TAB inserts a tab. Ctrl/Z ends the insert state. Under `SET WRAP
n`, a line the insert left longer than `n` columns is broken after its
last blank before the cursor.

`EXT` runs line mode commands. One line of what they display goes on
the message row. More lines scroll up the whole screen, then `Press
return to continue` waits for any key, and the window is drawn again.

Ctrl/C while a line is being typed stops it: EDT displays `Aborted by
CTRL/C` when RETURN is pressed, and doesn't run the line. At an empty
command line, the next key is ignored and EDT displays `CTRL/C ignored`.
In the insert state, the keys go on into the text. After Ctrl/Y and
`CONTINUE`, DCL's lines stay on the screen until `REF`.

`EX` returns to line mode, the current line the cursor's line. `QUIT`
ends EDT without writing the file, and `EXT EXIT` writes it and ends
EDT. The screen keeps the terminal's size: at 132 by 50 the window is 48
rows and `SET CURSOR` 16:32.

### Keypad mode

At a VT100, `CHANGE` shows the same screen as nokeypad mode, and the
keypad edits: each key does what EDT's keypad diagram shows, the upper
name alone and the lower one after GOLD (PF1). PF2, HELP, draws the
diagram:

```text
┌────────┬────────┬────────┬────────┐      ┌────────┬────────┬────────┬────────┐
│   ^    │  DOWN  │        │        │      │        │        │ FNDNXT │ DEL L  │
│   │    │   │    │ <────  │  ────> │      │  GOLD  │  HELP  │        │        │
│   │    │   │    │  LEFT  │  RIGHT │      │        │        │  FIND  │ UND L  │
│   UP   │   v    │        │        │      ├────────┼────────┼────────┼────────┤
└────────┴────────┴────────┴────────┘      │  PAGE  │  SECT  │ APPEND │ DEL W  │
DELETE      Erase the character before     │        │        │        │        │
LINEFEED    Erase back to a word's start   │ COMMAND│  FILL  │ REPLACE│ UND W  │
BACKSPACE   Go to the line's start         ├────────┼────────┼────────┼────────┤
CTRL/A      Set the tab level here         │ ADVANCE│ BACKUP │  CUT   │ DEL C  │
CTRL/D      One tab level less             │        │        │        │        │
CTRL/E      One tab level more             │ BOTTOM │  TOP   │ PASTE  │ UND C  │
CTRL/K      Give a key a definition        ├────────┼────────┼────────┼────────┤
CTRL/R      Draw the screen again          │  WORD  │  EOL   │  CHAR  │        │
CTRL/T      Indent the select range        │        │        │        │ ENTER  │
CTRL/U      Erase back to the line's start │CHNGCASE│ DEL EOL│ SPECINS│        │
CTRL/W      Draw the screen again          ├────────┴────────┼────────┤        │
CTRL/Z      Go to line mode                │      LINE       │ SELECT │        │
                                           │                 │        │  SUBS  │
Press a key for help on that key.          │    OPEN LINE    │ RESET  │        │
To exit, press the spacebar.               └─────────────────┴────────┴────────┘
```

(On the screen the lower names, and GOLD's whole box, are in reverse
video.) A key then shows its page: what it and its GOLD function do.
RETURN shows the diagram again, and the space bar goes back to the text.

What you type on the main keyboard goes into the text at the cursor.
RETURN breaks the line, DELETE erases the character before the cursor,
and under `SET WRAP n` a line is broken at its last blank as you type
past column n. ADVANCE and BACKUP set the direction that WORD, LINE,
CHAR, EOL, PAGE, SECT, and FNDNXT move in.

GOLD and digits typed on the main keyboard make a count, shown at the
screen's foot, for the next key: GOLD 5 LINE moves five lines, GOLD 3
DEL L deletes three lines, and GOLD 60 `.` puts in 60 periods. GOLD `-`
does the next key once the other way. DELETE edits the count and Ctrl/U
cancels it. (`SET NOREPEAT` turns counts off.)

FIND (GOLD FNDNXT) asks for a string on the screen's second last row.
ENTER searches in the present direction, and ADVANCE or BACKUP in
theirs; FNDNXT then finds the next one. After GOLD PF3 and `Tuesday`
the screen of the memo above is:

```text
Dear Pat,

The meeting is on Tuesday,
in the second floor room.

Regards, Lee
[EOB]
   (rows 8 to 22 empty)
Search for: Tuesday
```

SELECT starts a select range at the cursor, shown in reverse video as
the cursor moves; CUT then moves it into the PASTE buffer, APPEND adds
it there, REPLACE puts PASTE in its place, CHNGCASE changes its case,
and FILL fills it. With no select range, these act on the string FIND
just found, when the cursor is still on it. PASTE puts the buffer in
at the cursor, and SUBS replaces the found string with it and finds the
next. RESET (GOLD SELECT) cancels a select range, a count, or a key
waiting for the next one. DEL C, DEL W, DEL L, and DEL EOL keep what
they delete for UND C, UND W, and UND L.

COMMAND (GOLD PAGE) asks for a line mode command, run when ENTER is
pressed; one line of what it shows goes on the screen's last row, more
scroll up with `Press return to continue`. `SET NOKEYPAD` there goes
to nokeypad mode, and `EXT SET KEYPAD` comes back.

At these prompts, RETURN doesn't end the answer: it goes into the
answer, shown as `^M`, as on VMS. ENTER ends the answer, and so does
any other key of the keypad, which is then not carried out (ADVANCE and
BACKUP after `Search for:` set the direction of the search first). In
a search string, `^M` matches the end of a line, so the string can run
from one line onto the next. DELETE erases the last character of the
answer, and Ctrl/U cancels the key. Ctrl/C cancels it too, and the next
key that you press is thrown away, with `Aborted by CTRL/C`.

A key's definition is a string of nokeypad commands: SHOW KEY shows
it (`SHOW KEY 7` is `PAGETOP.`, `SHOW KEY GOLD 7` is `EXT ?'Command:
'.`). DEFINE KEY gives a key a new one, and so does Ctrl/K: it asks
for the key, then for the definition, typed on the last row and ended
by ENTER. A keypad key pressed while typing the definition puts in its
own. A definition ending in `.` runs at once; without the period it
waits, and the next key's definition is added to it. A character that
you type while a definition waits runs the definition, and then goes
into the text. `?'text'` in a
definition asks for text there (FIND's definition asks `?'Search for:
'`).

```text
*DEFINE KEY CONTROL B AS "W D+C."
*CHANGE
```

Ctrl/B then moves a word and deletes the character there. Ctrl/Z (or
GOLD Z) returns to line mode, and Ctrl/R and Ctrl/W draw the screen
again. After Ctrl/C the next key is ignored, and EDT displays `CTRL/C
ignored`.

### The keypad on a Mac

EDT's keypad is the keypad of a VT100, which sends a sequence of its
own for each key while EDT is in keypad mode. On a Mac keyboard with a
numeric keypad, the keypad's lower four rows (7 to 0, `-`, `+`, `.`,
and ENTER) send what a VT100's keys do, `+` being the VT100's comma
key (DEL C). F1 to F4 send PF1 to PF4. The top row of the keypad
(Clear, `=`, `/`, and `*`), where a VT100 has PF1 to PF4, sends
nothing or the main keyboard's characters. To use that row as PF1 to
PF4, map its keys in the terminal program:

- **Terminal.app**: Settings, Profiles, your profile, Keyboard; add a
  key for each of keypad Clear, `=`, `/`, and `*`, with the action Send
  Text, `\033OP`, `\033OQ`, `\033OR`, and `\033OS`.
- **iTerm2**: Settings, Profiles, your profile, Keys, Key Mappings; add
  the same four keys with the action Send Escape Sequence, `OP`, `OQ`,
  `OR`, and `OS`.

The main keyboard's `=`, `/`, and `*` are unchanged by the mapping. The
same holds for an SSH session to govax, whose keys are those of the
client's terminal.

A keyboard with no keypad, such as a laptop's, needs at least ENTER,
which ends the answer to FIND's `Search for:`, COMMAND's `Command:`,
and the other prompts in keypad mode. RETURN can't do it, because
RETURN goes into the answer. Map a key that you don't otherwise use to
send `\033OM` (in iTerm2, the escape sequence `OM`). The table gives
the sequence of each keypad key, for mapping any others that you want:

| VT100 key | Function | Sequence |
| --- | --- | --- |
| PF1, PF2, PF3, PF4 | GOLD, HELP, FNDNXT, DEL L | `\033OP`, `\033OQ`, `\033OR`, `\033OS` |
| 7, 8, 9, `-` | PAGE, SECT, APPEND, DEL W | `\033Ow`, `\033Ox`, `\033Oy`, `\033Om` |
| 4, 5, 6, `,` | ADVANCE, BACKUP, CUT, DEL C | `\033Ot`, `\033Ou`, `\033Ov`, `\033Ol` |
| 1, 2, 3 | WORD, EOL, CHAR | `\033Oq`, `\033Or`, `\033Os` |
| 0, `.`, ENTER | LINE, SELECT, ENTER | `\033Op`, `\033On`, `\033OM` |

Without a keypad, you can still edit on the screen in nokeypad mode
(`SET NOKEYPAD`), whose commands you type on the main keyboard.

### The size of the screen

EDT's screen is the size of the terminal: at the console, the host's
window; in an SSH session, the client's window; or the width and page
length that `SET TERMINAL/WIDTH` and `/PAGE` set. When you resize the
window while EDT runs, EDT uses the new size the next time it draws the
screen, after the next key that you press (Ctrl/W draws the screen at
once). Everything that depends on the number of lines grows with the
screen:

| Terminal | Window | `SET CURSOR` | SECT moves | `SHOW SCREEN` |
| --- | --- | --- | --- | --- |
| 80 by 24 | 22 lines | 7:14 | 16 lines | 80 |
| 100 by 30 | 28 lines | 9:18 | 20 lines | 100 |
| 132 by 50 | 48 lines | 16:32 | 34 lines | 132 |

The window is the page less two lines, and `SET CURSOR`'s rows are a
third and two thirds of the way down it. SECT moves 16 lines for every
22 lines of the page less two, whatever `SET LINES` says. (VMS's EDT
moves 16 lines at any size.) At a terminal 80 or 132 columns wide, `SET
SCREEN 132` switches it to 132 columns and `SET SCREEN 80` back. At a
terminal of another width, the screen is as wide as the smaller of `SET
SCREEN`'s width and the terminal's.

### EDT startup files

When EDT starts, it runs a startup file of line mode commands before it
displays the first line. EDT looks for the file in the following order,
and runs only the first file that it finds:

1. The file that `/COMMAND=file-spec` names. The default file type is
   `.EDT`, and the default directory is your default directory. If the
   file doesn't exist, EDT displays `Command file does not exist` and
   ends. `/NOCOMMAND` runs no startup file.
2. `SYS$LIBRARY:EDTSYS.EDT`, a startup file for every user of the
   system, or the file that the logical name `EDTSYS` names. govax
   supplies no EDTSYS.EDT.
3. `EDTINI.EDT` in your default directory, or the file that the logical
   name `EDTINI` names.

EDT reads each line of the file as a line mode command, as if you typed
it at the `*` prompt:

- A line that starts with `!` is a comment.
- An empty line moves to the next line and displays it, as RETURN does
  at the prompt.
- A command that fails displays its error, and the file continues.
- `INSERT` with no text inserts the rest of the file's lines.
- `SET MODE CHANGE` starts the session in change mode when the file
  ends. `CHANGE` itself displays `Change mode can be entered only from a
  terminal`.
- `QUIT` ends EDT.

`SET COMMAND file-spec` in a startup file stops reading that file and
reads the named file in its place. If the named file doesn't exist, EDT
ignores the command. At the `*` prompt, `SET COMMAND` only records the
name. `SHOW COMMAND` displays the name of the startup file as EDT
opened it. A file that names itself in `SET COMMAND` would run forever,
so govax stops after 64 transfers with `%EDT-E-CMDLOOP, too many SET
COMMAND transfers, the startup file ended`.

`SET VERIFY` displays each command of a startup file or a macro as EDT
reads it, before the output of the command. EDT records none of a
startup file's commands in the journal file.

This EDTINI.EDT sets the wrap and tab settings, and defines a macro
(see [EDT macros](#edt-macros)):

```text
! My settings for EDT
SET WRAP 72
SET TAB 4
FIND =SIGN
INSERT;INSERT END;Regards, Lee
DEFINE MACRO SIGN
FIND =MAIN
```

```text
$ EDIT/EDT MEMO.TXT
    1       Dear Pat,
*SHOW WRAP
72
*SHOW BUFFER
 SIGN   1       lines
=MAIN   1*      lines
 PASTE  No      lines
*QUIT
$
```

### EDT macros

A macro is a buffer whose lines are line mode commands. `DEFINE MACRO
name` makes the buffer `name` a macro, and creates the buffer if it
doesn't exist. To run the macro, type its name in full at the `*`
prompt, in either case. EDT reads the lines of the buffer one at a time,
from the first, and runs each one in the current buffer at the current
line. A command that fails displays its error, and the macro continues.

You can also run a macro from another macro, from keypad mode's COMMAND
key, and with nokeypad mode's `EXT` command. A macro's name comes before
EDT's own command names: a macro named `TYPE` runs when you type
`TYPE`, but `T` and `TY` are still the TYPE command. `CLEAR name`
deletes the buffer, and the macro with it. `CLEAR MAIN` and `CLEAR
PASTE` only empty the buffer, and a macro of that name stays, doing
nothing. Macros can run each other 64
deep. A macro that runs itself stops there with `%EDT-E-MACRODEPTH,
macros nested too deeply`, and EDT returns to the `*` prompt.

With the EDTINI.EDT above, the macro SIGN inserts a closing line at the
end of the buffer:

```text
$ EDIT/EDT MEMO.TXT
    1       Dear Pat,
*SIGN
*TYPE WHOLE
    1       Dear Pat,
    2       The meeting is on Tuesday,
    3       at ten in the morning.
    4       Regards, Lee
[EOB]
*TYPE =SIGN WHOLE
    1       INSERT END;Regards, Lee
[EOB]
*SET VERIFY
*SIGN
INSERT END;Regards, Lee

*QUIT
$
```

### EDT journal files and recovery

EDT records what you type in a journal file while you edit. The journal
file has the name of the input file and the file type `.JOU`, and EDT
creates it in your default directory, a new version for each session.
`/JOURNAL=file-spec` chooses another name. `/NOJOURNAL` and
`/READ_ONLY` write no journal file.

`EXIT` and `QUIT` delete the journal file of the session. `EXIT/SAVE`
and `QUIT/SAVE` keep it, and so do three Ctrl/Z at the `*` prompt. If
the session ends in any other way, for example when the line is lost or
when you stop EDT after Ctrl/Y, the journal file stays.

To recover the session, type the EDIT command again and add `/RECOVER`.
EDT runs the startup file, and then replays the journal file against
the input file:

- In line mode, EDT displays each command as it replays it, with the
  output of the command.
- A session in the screen modes is replayed on the screen, and EDT then
  draws the screen again.
- A replayed `QUIT/SAVE` or `EXIT` isn't carried out.

When the replay ends, you continue editing, and EDT adds to the same
journal file. If there is no journal file, EDT displays
`%EDT-F-OPENIN` and ends. EDT doesn't check that the journal file
belongs to the input file, so the input file must be unchanged since
the session that was lost.

```text
$ EDIT/EDT MEMO.TXT
    1       Dear Pat,
*SUBSTITUTE/Tuesday/Wednesday/ WHOLE
    2       The meeting is on Wednesday,
1 substitution
*SIGN
*
 Interrupt

$ STOP
$ DIRECTORY *.JOU

Directory SYS$SYSDEVICE:[WORK]

MEMO.JOU;1

Total of 1 file.
$ EDIT/EDT/RECOVER MEMO.TXT
SUBSTITUTE/Tuesday/Wednesday/ WHOLE
    2       The meeting is on Wednesday,
SIGN
[EOB]
*EXIT
SYS$SYSDEVICE:[WORK]MEMO.TXT;2 4 lines
$
```

The journal file is a text file, with a record for each line that you
typed, so you can read it and edit it. In the screen modes, each key is
a record of its own. EDT also replays a line mode journal file that the
VMS EDT wrote.

### EDT help

`HELP` displays help on EDT's commands, from the help library
`SYS$HELP:EDTHELP.HLB`. `HELP` alone describes HELP and lists the
topics. `HELP topic subtopic` narrows the help to a subtopic. You can
abbreviate a topic, and `*` matches every topic at its level. A `;`
ends the topics, so that another command can follow. `SET HELP
file-spec` chooses another help library, `SET HELP` alone returns to
EDTHELP.HLB, and `SHOW HELP` displays the name of the library. The
topics are those of the VMS EDT, and the text is govax's own.

```text
*HELP SET WRAP

SET

WRAP

Breaks lines as you type in keypad and nokeypad modes.

    SET WRAP n
    SET NOWRAP

When a word that you type goes past column n, EDT moves it to a new
line. FILL fills lines to n columns. SET NOWRAP, the default, breaks no
lines.

*
```

In the screen modes, HELP's lines scroll up from the foot of the
screen, and `Press return to continue` waits for a key. In keypad mode,
PF2 displays the keypad diagram and the help for each key (see [Keypad
mode](#keypad-mode)). The diagram and the help for the keys are the
`KEYPAD VT100` topic of the help library. In hardcopy change mode,
`HELP` displays the diagram of the `KEYPAD VT52` topic. With a library
that has no keypad topic, PF2 displays `No help available for that key`.

### EDT and the host editor

`EDIT` has two editors: EDT, described in this chapter, and the host
editor, a program on the host such as vi, that `EDIT/HOST` runs on a
copy of the file (see [EDIT/HOST](#edithost)). `EDIT/EDT` and
`EDIT/HOST` choose one. A bare `EDIT` runs the one that `SET
EDITOR/DEFAULT` chose, EDT unless you change it. On VMS, `EDIT` runs
EVE unless a symbol (`EDIT :== EDIT/EDT`) makes it EDT; govax has no
EVE, so EDT is its default. `SHOW EDITOR` displays the choice:

```text
$ SHOW EDITOR
  Default editor:     EDT (the default)
  Editor command:     vi %file (the default)
  Scratch directory:  /tmp/ (the default)
$ SET EDITOR/DEFAULT=HOST
$ SHOW EDITOR
  Default editor:     HOST
  Editor command:     vi %file (the default)
  Scratch directory:  /tmp/ (the default)
```

The two differ in these ways:

| | EDT | The host editor |
| --- | --- | --- |
| Where it runs | Inside govax, at any terminal, and in a command procedure or a batch job. | On the host, at the console or in an SSH session that has a terminal. |
| Privileges | Only access to the file. | Also `SYSPRV`, when `vax.sysprv.host` is true. |
| The file | Read and written as records, through RMS. A new version has variable-length records, or fixed-length records if the input had them. | Copied to a scratch directory as lines of text. A new version keeps the record format, attributes, protection, and owner. |
| Other files | Reads a file of fixed-length records. Starts empty for a relative or indexed file. | Rejects a file that isn't lines of text (`%EDIT-E-NOTTEXT`). |
| A lost session | The journal file keeps it, and `/RECOVER` replays it. | The file is unchanged. |
| Qualifiers | `/COMMAND`, `/CREATE`, `/JOURNAL`, `/OUTPUT`, `/READ_ONLY`, `/RECOVER`. | `/READ_ONLY`. |

When the host editor is the default, a bare `EDIT` accepts only
`/READ_ONLY` of EDT's qualifiers, and displays `%DCL-W-IVQUAL` for the
others.

## 14. Terminal scripts

A *terminal script* types at a terminal as a person would, waits for
what it expects to see, and checks the screen, recording everything the
terminal is sent in a file called a *capture*. govax's developers use
scripts to find out what real VMS does and to hold govax to it: the
same script runs at VMS (on the simh VAX, or a real VAX) and at govax,
and the two captures are compared. You might use one to show or repeat
a session, to check that a command procedure still behaves as it did,
or to drive a full-screen program such as EDT and check what it draws.

Most users never write one. This chapter says what the command-line
options you may have seen are for; **[SCRIPTING.md](SCRIPTING.md)** is
everything else about scripting: a tutorial, the language, the built-in
library, the capture, connections to a real VMS, probes, and how govax's
development uses them.

### 14.1 Running a script at govax's console

`govax --script FILE` boots govax as usual, but its console is a
virtual VT100 (80 columns by 24 rows) that the script types at, in
place of your keyboard:

| Option | What it does |
| ------ | ------------ |
| `--script FILE` | Runs the script at the console |
| `--script-output FILE` | The capture (by default, the script's name with the type `.out`) |
| `--script-case LIST` | Runs only these cases: identifiers and ranges, `A01,A03-A05` |
| `--script-from ID` | Runs the cases from this one on |
| `--script-rerun FILE` | Runs the cases an earlier capture doesn't record as passed |

`--script` can't be used with `--multiuser` or with a command on govax's
command line. Ctrl/C stops a script.

### 14.2 `govax script`: a script against VMS, or a check

`govax script FILE` runs a script against a program on the host (VMS on
the simh VAX, a VAX by telnet, a multiuser govax by ssh) on a
pseudo-terminal, reaching it through a *connection*, a file that says
how to start it and leave it; govax doesn't boot. With `--check`, it
loads and checks a script without running anything. It isn't available
on Windows.

| Option | What it does |
| ------ | ------------ |
| `--connection NAME` | The connection to reach VMS by (by default, the one the configuration key `vax.script.connection` names, or `manual`: you reach VMS yourself) |
| `--command CMD` | A host program to run instead, by `/bin/sh -c` |
| `--output FILE` | The capture |
| `--case`, `--from`, `--rerun` | As `--script-case` and the like |
| `--check` | Loads and checks the script without running it; `--expand` shows every statement, `--procedures` the procedures it can call, `--library` govax's built-in script library, `--target` what IF TARGET tests |

A run that logs in at VMS asks for each account's password once, before
it starts, with echo off, and holds it only in memory.

### 14.3 `govax probe`: files to VMS and back

`govax probe DIR ...` runs a *probe*: a directory with a `NAME.probe`
file, its scripts, and their files. Through a connection, it sends the
files to VMS, runs the scripts there, and brings the results back, with
the capture in the probe's directory.

| Option | What it does |
| ------ | ------------ |
| `--connection NAME` | As `govax script`'s |
| `--output FILE` | The capture, in place of the probe's own, for a run of one probe |
| `--case LIST`, `--from ID` | Runs only these cases of the probe's scripts |
| `--keep-connected` | Runs every probe named in one session |
| `--check`, `--expand` | Loads and checks the probes without running them, and shows every statement |

Each command's exit status is 0 when every wait and check was met, and
1 otherwise. SCRIPTING.md's sections 6, 12, and 13 have these options in
full, with the messages each command writes.

## 15. Internals

This section explains how govax works internally: how it emulates the
VAX processor, how the VMS services are built around the processor, and
how memory, processes, and paging are managed. You don't need this
information to use govax. However, it explains what you see in `SHOW
MEMORY`, `SHOW SYSTEM`, and the debugger, and it serves as an
introduction to the VAX architecture and to VMS internals for readers
who know VMS only as users.

The section relies on two references: DIGITAL's *VAX Architecture
Reference Manual* for the processor, and *VAX/VMS Internals and Data
Structures* by Kenah and Bate for the operation of VMS.

### 15.1 The overall design

govax is a single Go program with the following internal structure:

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

The emulated VAX executes real VAX machine code. This code consists of
your programs and a small *microkernel* (`kernel.asm`, which is
assembled into memory at startup). The microkernel sets up the system
control block, handles change-mode instructions, and provides a few
routines written in VAX code. Everything else that the VMS executive
would do (system services, RMS, the scheduler, the pager, and the
run-time library) is implemented in Go. The emulated machine calls
this Go code with the `XFC` instruction, or the code runs between
instructions.

This division is the central design decision in govax. From inside the
machine, a program sees a VAX that is running VMS, with the same
addresses, calling conventions, data structures in its own memory,
statuses, and side effects. At the same time, govax doesn't have to
emulate the whole VMS executive in VAX code.

The Go packages follow the same layers, and `CLAUDE.md` in the
repository describes each package. The most important ones are:

| Package | Contents |
| --- | --- |
| `internal/cpu` | The processor. |
| `internal/vm` | Memory and address translation. |
| `internal/corevms` | System services and processes. |
| `internal/rms` | RMS, built on the Files-11 implementation in the `ods2` module. |
| `internal/librtl` | The run-time library. |
| `internal/paging`, `internal/sched` | The VMS paging and scheduling rules. |
| `internal/dclshell` | DCL. |
| `internal/asm`, `internal/link`, `internal/lbr` | MACRO, LINK, and LIBRARY. |
| `internal/backup` | BACKUP save sets. |
| `internal/debugger` | The debugger. |

### 15.2 The processor

#### Registers and the PSL

The VAX has sixteen 32-bit general registers. R0 through R11 are for
general use (R0 and R1 also return results). R12 is AP, the argument
pointer. R13 is FP, the frame pointer. R14 is SP, the stack pointer.
R15 is PC, the program counter.

The *processor status longword* (PSL) holds the state of the processor:

| Bits | Field | Meaning |
| --- | --- | --- |
| 0-3 | C, V, Z, N | Condition codes: carry, overflow, zero, negative |
| 4 | T | Trace (single-step) |
| 5-7 | IV, FU, DV | Trap enables: integer overflow, floating underflow, decimal overflow |
| 16-20 | IPL | Interrupt priority level, 0 to 31 |
| 22-23 | PRV_MOD | The previous access mode |
| 24-25 | CUR_MOD | The current access mode: 0 kernel, 1 executive, 2 supervisor, 3 user |
| 26 | IS | Running on the interrupt stack |
| 27 | FPD | First part done (an interrupted long instruction) |
| 30 | TP | Trace pending |
| 31 | CM | Compatibility mode (running PDP-11 code) |

The debugger commands `SHOW PSL`, `SHOW REGISTERS`, and `SHOW
CPU_STATUS` display these, along with the privileged registers (the
page table registers P0BR, P0LR, P1BR, P1LR, SBR, and SLR; the stack
pointers; SCBB; PCBB; and others).

#### Access modes

The VAX has four access modes. From most privileged to least
privileged, they are kernel, executive, supervisor, and user. Your
programs run in user mode. Each mode has its own stack, and each page
of memory specifies which modes can read it and which can write it. A
program can enter a more privileged mode only through a *change mode*
instruction (`CHMK`, `CHME`, `CHMS`), which transfers control to a
handler that the system has selected. The handler returns with `REI`.
Privileged instructions (`HALT`, `MTPR`, `LDPCTX`, ...) cause a fault
in every mode except kernel. VMS builds its protection on this
mechanism, and govax enforces it as the architecture defines it.

#### Instructions

A VAX instruction consists of an opcode (one or two bytes) followed by
operand *specifiers*. Each specifier is a byte that gives the
addressing mode and the register, followed by any displacement or
literal value. govax decodes instructions with a table that was
generated from the architecture manual. The table lists the operands
of each opcode, with the data type and access type of each (read,
write, modify, address, or branch). The decoder evaluates the
specifiers, and a handler for the instruction performs the operation.
Every VAX instruction has a handler, and a test verifies that none is
missing:

- **Integer and logical**: byte, word, longword, quadword, and octaword
  moves, arithmetic, logical operations, shifts, rotates, and bit
  fields (`EXTV`, `INSV`, `FFS`, ...).
- **Floating point** in all four VAX formats: F (32-bit), D and G
  (64-bit), and H (128-bit). These are not IEEE formats. govax
  implements them independently with exact arithmetic (Go's
  `math/big`), rounding once to the destination format as the hardware
  does. It raises the VAX floating overflow, underflow, divide by zero,
  and reserved operand faults. `EMOD` and `POLY` are included.
- **Packed decimal**: `ADDP`, `MULP`, `DIVP`, `CVTLP`, `CVTPT`, `ASHP`,
  `EDITPC`, and the rest.
- **Character strings**: `MOVC3`, `MOVC5`, `CMPC`, `LOCC`, `SKPC`,
  `SCANC`, `SPANC`, `MATCHC`, `MOVTC`, `MOVTUC`, `CRC`.
- **Procedures and branches**: `CALLS`, `CALLG`, `RET`, `JSB`, `RSB`,
  `CASE`, `AOBLEQ`, `SOBGTR`, `ACBx`, `BBS`, ...
- **Queues**: `INSQUE`, `REMQUE`, and the interlocked instructions
  `INSQHI`, `REMQHI`, `INSQTI`, `REMQTI`.
- **Privileged**: `MTPR`, `MFPR`, `PROBER`, `PROBEW`, `CHMx`, `REI`,
  `LDPCTX`, `SVPCTX`, `HALT`.

Tests verify the fidelity of the emulation by running hundreds of
instruction cases and comparing the results with the same cases run on
VMS. Where govax knowingly differs from the architecture,
`docs/DEVIATIONS.md` describes the difference.

#### Exceptions and interrupts

An *exception* is an event that an instruction causes, such as an
access violation, a reserved operand, an arithmetic error, or a
change-mode instruction. There are two main kinds. For a *fault* (such
as an access violation), the saved PC points to the instruction that
caused the fault, so that the instruction can be restarted. For a
*trap* (such as integer overflow), the saved PC points to the next
instruction. In both cases the processor pushes the PC and the PSL and
transfers control to the routine whose address is in the *system
control block* (SCB), a page of vectors. The debugger's `SHOW SCB`
command lists the vectors.

For a user program, VMS converts an exception into a *condition*. It
builds a signal array and a mechanism array on the user stack and calls
the condition handlers that are established in the call frames,
starting with the innermost frame (the handler at `(FP)` in the
program's current frame, then the handler in the caller's frame, and so
on). Below the frames of the program is the frame of the image startup
code. The remaining handlers behave as follows:

- In an image linked with traceback, the image startup handler
  displays the message and the symbolic stack dump for a warning,
  error, or severe condition.
- Any other condition is passed to the catch-all handler, which
  displays the message. For a condition that came from a hardware
  exception and that ends the image, it also displays the "improperly
  handled condition" dump of the registers and the stack.
- A severe condition ends the image.
- The last-chance vector is searched only when the call frames can't
  be read.

govax implements condition dispatching in Go and calls the program's
handlers as VAX procedures. As a result, `LIB$SIGNAL`, `$UNWIND`,
`LIB$ESTABLISH`, and handlers written in MACRO behave as they do on VMS
([A condition handler](MACRO32-MANUAL.md#a-condition-handler) in the
MACRO-32 manual).

The *trace fault* is taken at the start of an instruction when the
trace-pending bit (TP) of the PSL is set. At the start of each
instruction, the processor copies the T bit to TP, so the fault occurs
after each instruction that was executed with T set. A fault that
restarts its instruction clears TP, so the instruction is traced when
it completes. A trap leaves TP set, so the trace fault follows the
handler for the trap. Every exception handler starts with T and TP
clear. VMS signals the trace fault as `SS$_TBIT` ([A program that
traces itself](MACRO32-MANUAL.md#a-program-that-traces-itself) in the
MACRO-32 manual).

*Interrupts* originate outside the instruction stream (from the clock,
from devices, or from software interrupts requested with `SIRR`). An
interrupt is taken when its priority level is higher than the IPL of
the processor. VMS uses software interrupts at IPL 2 to deliver *ASTs*
(asynchronous system traps), which are routines that a program asks to
have called when an I/O operation completes, a timer expires, or Ctrl/C
is pressed. govax delivers ASTs between instructions, in the access
mode in which they were requested, at the points that the architecture
permits.

#### Time

govax offers a choice of two clocks, selected by `vax.hardware.clock`:

- **Instruction-count time**. Time advances with the
  number of instructions executed. After the `SET QUANTUM 1` command in
  STARTUP.COM, each instruction takes one emulated millisecond. When
  every process is waiting (for a timer, for example), time advances
  directly to the next timer expiration, and the DCL WAIT command
  advances time by the length of the wait (`F$TIME()` after `WAIT
  00:00:01` is one second later). Every run of a program is therefore
  exactly repeatable: it has the same output, the same timings, and the
  same interleaving of processes. The govax tests depend on this
  property.
- **Host time**. The system time and the VAX interval clock follow the
  real-time clock of the host. A process's CPU time is the host's time
  spent executing its instructions; the time at the prompt, and the
  time govax's own commands take, is charged to no process.

If `vax.hardware.clock` is not set, the clock depends on how govax is
used. An interactive console (govax started at a terminal with no
command on its command line) uses host time. A console that reads a
script or a pipe, a one-shot command such as `govax "RUN PROG"`, and the
`run`, `macro`, `fortran`, `pli`, `link`, and `library` subcommands use
instruction-count time, so that their results are repeatable. Set the
key to choose one clock for every use.

In both modes, the time of day is initialized from the host when govax
starts.

#### Speed

govax is an interpreter. On a modern computer it executes on the order
of tens of millions of VAX instructions per second, which is much
faster than any real VAX. It caches the current instruction page (the
*fetch window*) and recent address translations (in a translation
buffer, as the hardware does). `--stats` displays the counts, and
`docs/PERFORMANCE.md` describes how the emulator was profiled and
tuned.

#### Extended function codes

The VAX reserves the `XFC` instruction for customer extensions. govax
uses it as the interface from emulated code to the emulator: an `XFC`
instruction followed by a code byte calls into govax. The codes
include console character I/O (`XFC$CONSOLE_WRITE`,
`XFC$CONSOLE_READ`), running a console command from a program
(`XFC$CONSOLE_CMD`), the system service vector, the run-time library
shims, and the entry points for DCL. `HELP XFC` at the `$` prompt lists
the codes that a program can use. In a multiuser system, the console's
codes and the halts are for kernel mode only, and `XFC$CONSOLE_CMD` is
refused in every mode. A program built on VMS never contains
`XFC`. govax places the instruction only in memory that it manages (the
system service vector and the shims).

### 15.3 Virtual memory

#### The address space

A VAX address is 32 bits long, so each process has 4 GB of *virtual*
address space, which is divided into four regions of 1 GB each:

| Region | Addresses | Contents |
| --- | --- | --- |
| P0, the program region | `00000000`-`3FFFFFFF` | The image and its data. Grows toward higher addresses. |
| P1, the control region | `40000000`-`7FFFFFFF` | The user stack (which grows down from `7FE00000`) and per-process system data. In govax, the system service vector is at the top. |
| S0, the system region | `80000000`-`BFFFFFFF` | The system: page tables, the privileged stacks, the microkernel, and pool. It is the same in every process. |
| S1 | `C0000000`-`FFFFFFFF` | Reserved. |

P0 and P1 are private to each process: the same address in two
processes refers to two different pages. S0 is shared by all processes.

Memory is divided into 512-byte *pages*. An address consists of a page
number and a byte offset within the page. Physical memory is divided
into 512-byte *page frames*, which are identified by their *page frame
number* (PFN).

#### The user stack

The user stack grows down from `7FE00000`. How far it can grow depends
on whether paging is on:

- **With paging on**, the stack belongs to the image. Image activation
  creates the number of pages given by the LINK option `STACK=` (20 by
  default). A user-mode reference below the stack creates the pages
  down to the referenced address, in the same way that VMS expands the
  stack. The stack is limited only by the size of the process's page
  table area and by its paging file quota. With the default
  `INITIALIZE/MEMORY` values (24,576 page table entries), the stack can
  reach about 20,000 pages (10 MB), less the space that P0 and P1
  expansions occupy.
- **With paging off**, the stack is a fixed part of P1. It consists of
  the pages from the low end of P1 to `7FE00000`, which is
  `vax.memory.p1` minus the 4,096 pages above the top of the stack.
  With the default of 8192, that is 4,096 pages (2 MB). The top 1,024
  pages are reserved for the stack. P1 expansions (`$EXPREG` in P1, or
  a section mapped with `SEC$M_EXPREG`) start below those pages, and a
  deeper stack runs into the memory that they occupy, as a stack that
  grows below them would on VMS. The `STACK=` option has no effect.

When the stack is exhausted (by runaway recursion, or by a frame that
is larger than the remaining space), the result is an access violation
with no stack on which to report it. The image ends immediately, with
no message and without running any handler, and `$STATUS` is
`%X1000000C`. VMS 7.1 ends an image in the same way. A frame that fits
receives its pages as they are referenced, no matter how large the
frame is. A condition that is raised before the pages of the frame are
referenced is reported on the pages below the frame, like any other
condition.

#### Page tables

The mapping of each page is described by a 32-bit *page table entry*
(PTE):

| Bits | Field | Meaning |
| --- | --- | --- |
| 31 | V | Valid: the page is in memory, in the page frame given by PFN |
| 27-30 | PROT | Protection: which modes can read and write the page |
| 26 | M | Modified: the page has been written to |
| 0-20 | PFN | The page frame number |

When V is clear, the hardware faults on any reference to the page (a
*translation not valid* fault), and the rest of the PTE is available
to the operating system. VMS uses it to record where the page is (on a
page list, in a file, or to be created as zeros). The protection codes
name the least privileged mode that can read the page and the least
privileged mode that can write it:

| Code | Read | Write |
| --- | --- | --- |
| `NA` | No access | No access |
| `KR`, `KW` | Kernel | None, kernel |
| `ER`, `EW`, `ERKW` | Executive | None, executive, kernel |
| `SR`, `SW`, `SREW`, `SRKW` | Supervisor | None, supervisor, executive, kernel |
| `UR`, `UW`, `URSW`, `UREW`, `URKW` | User | None, user, supervisor, executive, kernel |

The *system page table* is located in physical memory and maps S0. The
registers SBR and SLR hold its address and length. The *P0 and P1 page
tables* of each process are located in S0, so they are themselves in
virtual memory (and, with paging on, parts of them can be paged). The
registers P0BR and P0LR, and P1BR and P1LR, hold their addresses and
lengths. (The P1 length register holds the lowest valid page number,
because P1 grows downward.)

The processor caches recent translations in a *translation buffer*.
Each process switch flushes the per-process entries, as the `LDPCTX`
instruction does. The debugger's `SHOW TB` command displays the
translation buffer, and `SHOW PAGE address` displays the PTE for a page
and explains its form:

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

At startup, STARTUP.COM runs `INITIALIZE/VAX` (to set the size of
physical memory, 8 MB by default) and then `INITIALIZE/MEMORY`, which
does the following:

1. Writes the VMS V1 system service vector at the start of S0
   (80000000). This vector serves images that were linked before VMS V4
   and that call services at those addresses. It has an entry for each
   service, at the same offset as the service's entry in the P1 vector,
   and each entry jumps to the P1 entry.
2. Builds the system page table and the P0 and P1 page tables of the
   console process.
3. Places the kernel stack, the executive stack, and the interrupt
   stack in S0, and the supervisor stack in the P1 region of the
   console process, in the 32 pages that end at 7FFED800, where VMS has
   it. The executive and supervisor stacks have *guard pages* below
   them, so that a stack overflow causes a fault instead of overwriting
   other data.
4. Loads the page table registers.
5. Turns memory management on (`MAPEN`).

`SHOW MEMORY` displays the result:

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

With paging off (the default), memory management is simple. Every page
of S0 is mapped to physical memory. A P0 or P1 page is assigned a page
frame, filled with zeros, the first time it is referenced (*demand
zero*). The page keeps that frame until the image exits, and nothing is
ever written to disk. A program can therefore use more P0 and P1
address space than there is physical memory, provided that it doesn't
reference more pages than there are page frames. The pages of an image
are copied into memory when the image is activated.

The `vax.memory.*` settings (section 4) set the sizes of the regions
and the stacks. `docs/MODE-STACKS.md` describes the layout of the
stacks.

### 15.4 Processes and scheduling

#### Process context

A VMS *process* is the context in which a program runs: its address
space (P0 and P1), its registers, its privileged stacks, its quotas and
privileges, and its logical names and channels. govax maintains two
kinds of state:

- **System state** is shared by every process. It includes devices and
  mounted volumes, mailboxes, common event flags, global sections, the
  lock database, the process table, the system logical name tables, and
  the S0 pool.
- **Process state** belongs to one process. It includes the P0 and P1
  page tables; the kernel and executive stacks (allocated from the S0
  pool, with a guard page); the supervisor stack and the user stack, in
  the P1 region of the process; a hardware *process control
  block* (the 96-byte PCB from which `LDPCTX` loads the registers); and
  the VMS context of the process: its PID, name, UIC, privileges,
  quotas, event flags, ASTs, channels, logical names, and image.

The console process is process 1. Its PID is `00000301`, its name is
`SYSTEM`, and it uses the page tables and stacks that
`INITIALIZE/MEMORY` built. Other processes are created by `$CREPRC`,
`LIB$SPAWN`, and `SPAWN`. Each process belongs to a *job*. The console
process and its subprocesses share the job logical name table and the
quotas of the job, such as the page file quota. A detached process
forms a separate job.

A process switch performs the operations of the VMS `SVPCTX` and
`LDPCTX` instructions, and govax uses the same code for both: it saves
the registers of the outgoing process in its PCB, loads the registers
of the incoming process, and flushes the per-process half of the
translation buffer.

#### Scheduling

Only one process runs at a time. govax schedules processes by the VMS
rules (from chapter 10 of *VAX/VMS Internals and Data Structures*):

- Every process has a base priority and a current priority, each from
  0 to 31. Priorities 0 through 15 are *normal* (time-sharing)
  priorities, and 16 through 31 are *real-time* priorities. The console
  process and its subprocesses have a base priority of 4.
- Computable processes wait in a queue for each priority. The
  scheduler runs the first process in the highest-priority queue that
  is not empty.
- A normal process runs until it waits, until it uses up its *quantum*
  (`vax.process.quantum` instructions; the default is 20,000), or until
  it is preempted by a computable process of equal or higher priority.
  It then moves to the end of its queue, so processes of equal priority
  take turns.
- When the event that a waiting normal process is waiting for occurs
  (an I/O completion, a timer expiration, or the setting of an event
  flag), the priority of the process is *boosted* by an amount that
  depends on the event. The priority then decreases by one each time
  the process is scheduled, until it returns to the base priority. As a
  result, interactive processes respond quickly, and compute-bound
  processes get the CPU when other processes are waiting.
- A real-time process is never boosted and has no quantum. It runs
  until it waits.

When a process calls a service that must wait (`$WAITFR`, `$HIBER`,
`$QIOW` to a terminal or a mailbox, `$ENQW` for a lock that is held,
...), the process is placed in the corresponding VMS wait state and
another process runs. `SHOW SYSTEM` displays the state of each process:

| State | Meaning |
| --- | --- |
| `CUR` | Current: the process has the CPU. |
| `COM` | Computable: the process is ready and is waiting for the CPU. |
| `LEF` | Waiting for a local event flag (most I/O and timer waits). |
| `CEF` | Waiting for a common event flag. |
| `HIB` | Hibernating (`$HIBER`). |
| `SUSP` | Suspended (`$SUSPND`). |
| `MWAIT` | Waiting for a resource, such as space in a full mailbox (`RWMBX`). |

Preemption occurs at instruction boundaries, in the access modes that
`vax.process.preempt` allows (by default all modes, as on VMS). It
never occurs at IPL 3 or above or on the interrupt stack. When every
process is waiting, the machine is idle until the next timer expires.

DCL at the console is the command interpreter of process 1. Between DCL
commands, while you type at the prompt, and during `WAIT`, process 1
yields the CPU to the other processes, so subprocesses created with
`SPAWN/NOWAIT` and detached processes continue to run. The DCL of a
subprocess runs in that subprocess and alternates with its images, as
DCL does on VMS.

#### Interprocess communication

All of the VMS mechanisms for communication between processes are
supported:

- **Mailboxes** (`$CREMBX`): message queues that are read and written
  with `$QIO` or RMS, including the termination mailbox that the
  creator of a process can request.
- **Common event flags** (`$ASCEFC`): flags that are shared by the
  processes of a group.
- **Global sections** (`$CRMPSC`, `$MGBLSC`): memory that is shared
  between processes and is backed by a file or by the page file.
- **The lock manager** (`$ENQ`, `$DEQ`, `$GETLKI`): the six VMS lock
  modes, conversion queues, value blocks, blocking ASTs, and deadlock
  detection.
- **Shared files**: RMS file sharing (the FAB fields `FAC` and `SHR`)
  and record locking, with one shared file control block for each open
  file.

### 15.5 Paging

With paging on, govax manages memory as VMS does. Each process has a
*working set* of pages in memory. Pages that are removed from a working
set are placed on lists, from which they can be reclaimed. Modified
pages are written to a *page file*. Images are mapped from their files
and are read in as they are used.

To turn paging on, enter:

```sh
govax config set vax.sysgen.paging.enable=true
```

The `INITIALIZE/MEMORY` command in STARTUP.COM then enables paging, and
govax creates the page file before your first command. The size of the
file is `vax.sysgen.paging.size` blocks (32,768 by default). The file
is `PAGEFILE.SYS` in `[SYSTEM.SYSEXE]` on the system volume, which
corresponds to `SYS$SYSTEM:PAGEFILE.SYS` on VMS. Later starts reuse the
same file. To place the page file elsewhere, name it:

```sh
govax config set "vax.sysgen.paging.file=DUA1:[WORK]PAGEFILE.SYS"
```

The page file can be a volume file, as in this example, or a quoted
host file (`'vax.sysgen.paging.file="./pagefile.sys"'`). There is no
page file when none is named and either there is no system volume
(`--system-file none`) or another govax session holds the system volume
(so that it is mounted read-only). In that case, `SHOW MEMORY` reports
the reason. Paging still works without a page file, but pages that have
no backing file of their own can't be written out.

#### The page frame database

govax keeps a record for every physical page frame (the VMS *PFN
database*). The record holds the state of the frame, the virtual page
that it contains, its *backing store* (the place where its contents
reside when they are not in memory: an image file, a section file, the
page file, or nothing yet), and its share and reference counts. A
frame is in one of three states:

- **Active**: in a working set (of a process, of a global section, or
  of the system).
- **On the free list**: available for reuse, but still holding its
  previous, unmodified contents.
- **On the modified list**: holding contents that must be written to
  the backing store before the frame can be reused.

A page that is removed from a working set is not lost. Its frame is
placed at the end of the free list or the modified list, and its PTE is
set to the *transition* form, which still identifies the frame. If the
page is referenced again before the frame is reused, the fault is
resolved without any I/O. This is a *soft* fault. The lists therefore
act as a cache of recently used pages.

#### Working sets

Each process has a *working set list*, which records the pages that the
process has in memory. Three values limit its size. They are set from
the quotas of the process and can be changed with `SET WORKING_SET` or
`$ADJWSL`:

- The **limit** is the default working set size, with which each image
  starts.
- The **quota** is the size that the process is guaranteed.
- The **extent** is the maximum size to which the working set can grow
  while memory is plentiful (`GROWLIM` or more free pages).

When a process faults on a page and its working set is full, the oldest
page in the dynamic part of the list is replaced. Pages that are still
in the translation buffer are skipped (`TBSKIPWSL`), as are locked
pages (`$LKWSET`, `$LCKPAG`). `$PURGWS` removes pages from the working
set. When an image exits, the working set returns to the limit.

```text
$ SHOW WORKING_SET
  Working Set      /Limit=512   /Quota=1024    /Extent=16400
  Adjustment enabled      Authorized Quota=1024  Authorized Extent=16400
```

#### Page faults

When a program references a page whose PTE is not valid, the processor
faults, and the govax pager resolves the fault according to the form of
the PTE:

| Kind | State of the page | Resolution |
| --- | --- | --- |
| Demand zero | Never used | Allocate a free frame and fill it with zeros. |
| Soft (free or modified list) | In transition | Remove the frame from the list and return it to the working set. |
| Global valid | A global section page that another process has in memory | Share that frame. |
| Hard (read) | In a file: the image, a section file, or the page file | Read the page, along with some of the adjacent pages (*read clustering*: the cluster size of the section, or `PFCDEFAULT` pages). |

#### The modified page writer and the reclaimer

When the modified list grows beyond `MPW_HILIMIT` pages (500), the
*modified page writer* writes pages to their backing store, in clusters
of up to `MPW_WRTCLUSTER` pages (120), until the list is one cluster
below the high limit. Pages that have no backing file of their own
(demand-zero pages that a program modified, and copy-on-reference
pages) are assigned blocks in the page file at this time. After a page
is written, its frame moves to the free list and still holds the page's
contents.

When the free list falls below `FREELIM` pages (32), the *reclaimer*
frees memory. It directs the modified page writer to write the modified
list down to `MPW_LOLIMIT`, and it trims working sets that have grown
beyond their quotas, until `FREEGOAL` pages (200) are free.

#### The page file and quotas

Space in the page file is allocated in runs of blocks and is released
when a page is deleted or modified again. govax displays a warning on
the console when the page file becomes more than 65% full (`PAGEFRAG`)
and more than 90% full (`PAGECRIT`).

Each job has a *page file quota* (`PGFLQUOTA`). Every page that a
process creates and that might need space in the page file (demand-zero
pages, writable image pages, the user stack, and heap pages) is charged
against the quota when the page is created. When the quota is
exhausted, `$CRETVA`, `$EXPREG`, and `LIB$GET_VM` fail with
`SS$_EXQUOTA`. `SHOW MEMORY/FILES` displays the page file in the VMS
format.

#### Sections and images

- A **private file section** (`$CRMPSC` with a channel) maps a file
  into the address space of the process. Its pages are read when they
  are first referenced and are written back to the file when they have
  been modified (or when the program calls `$UPDSEC`).
- A **global section** is shared. For each page, govax counts the
  working sets that contain it. A page that is in no working set
  remains on the page lists and returns to a working set through a
  *global valid* fault in any process that maps the section.
- A **page-file section** has no file. Its pages are demand-zero pages
  that are backed by the page file.
- A **copy-on-reference** page is read from its file and then becomes
  a private copy that belongs to the process and is backed by the page
  file.

`RUN` uses the same mechanisms to activate an image. Each section of
the image is mapped from the image file (code as read-only, writable
data as copy-on-reference), and the demand-zero sections of the image
are created as demand-zero pages. Nothing is read until it is
referenced. The image file remains open while the image runs, so other
users can only read it. The debugger's `SHOW IMAGE/FULL` command
displays the pages of each section and their locations.

#### The address space under paging

With paging on, the address space of a process contains only the pages
that have been *created*: by image activation, by `$EXPREG`, `$CRETVA`,
or `$CRMPSC`, or by the run-time library heap. P0LR and P1LR describe
only those pages, and their values increase and decrease as pages are
created and deleted. A reference beyond them is an access violation.
The exception is a reference below the user stack, which grows
automatically when user-mode code pushes data beyond its lower end.
The space that the page tables of a process require is proportional to
the number of pages that the process has (`VIRTUALPAGECNT` limits the
total). Only the parts of the tables that are in use occupy memory.

#### Observing paging

The following program references 2,000 pages, twice, in a 1 MB
demand-zero array:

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

Run it with paging on, a page file, and a working set of 200 pages:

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

On the first pass, each page causes a demand-zero fault. With only 200
pages in the working set, each new page forces an older, modified page
out to the modified list. When the modified list exceeds 500 pages, the
modified page writer writes it to the page file in clusters of 120
pages, and the frames move to the free list. On the second pass, every
page is still on the free list, so each fault is a soft fault that
requires no I/O. (The two page reads are for the pages of the image
itself.)

With much less memory (`vax.memory.size=1536`), the free list can't
hold all of the pages. Their frames are reused, and the second pass
must read the pages back from the page file. `govax --stats` reports:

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

#### How paging in govax differs from VMS

- There is no swapping. A process is never removed from memory as a
  whole.
- Page reads and writes complete immediately. A process never waits
  for them (there are no `PFW`, `COLPG`, or `FPG` wait states).
- The page tables and the process header are not in the working set
  list, so the smallest working set in govax (`MINWSCNT`) is smaller
  than the smallest on VMS.
- S0 is not paged.
- There is one page file and no swap file.

---

## 16. Appendices

### Appendix A: System services

govax provides the following system services. Their arguments,
statuses, and side effects follow DIGITAL's *System Services Reference
Manual*.

| Area | Services |
| --- | --- |
| I/O | `$ASSIGN`, `$DASSGN`, `$QIO`, `$QIOW`, `$CANCEL`, `$ALLOC`, `$DALLOC`, `$BRKTHRU(W)`, `$SNDOPR` |
| Logical names | `$CRELNM`, `$DELLNM`, `$TRNLNM`, `$CRELNT`, `$CRELOG`, `$DELLOG`, `$TRNLOG` |
| Time and timers | `$GETTIM`, `$ASCTIM`, `$BINTIM`, `$NUMTIM`, `$SETIMR`, `$CANTIM`, `$SCHDWK`, `$CANWAK`. In UTC: `$GETUTC`, `$ASCUTC`, `$BINUTC`, `$NUMUTC`, `$TIMCON` |
| Event flags | `$SETEF`, `$CLREF`, `$READEF`, `$WAITFR`, `$WFLOR`, `$WFLAND`, `$ASCEFC`, `$DACEFC`, `$DLCEFC` |
| ASTs and synchronization | `$DCLAST`, `$SETAST`, `$SYNCH` |
| Conditions and exit | `$EXIT`, `$DCLEXH`, `$CANEXH`, `$UNWIND`, `$SETEXV`, `$SETSFM`, `$DCLCMH`, `$GETMSG`, `$PUTMSG`, `$FAO`, `$FAOL` |
| Processes | `$CREPRC`, `$DELPRC`, `$HIBER`, `$WAKE`, `$SUSPND`, `$RESUME`, `$FORCEX`, `$SETPRI`, `$SETPRN`, `$SETPRV`, `$SETRWM`, `$SETSWM`, `$CMKRNL`, `$CMEXEC` |
| Information | `$GETJPI(W)`, `$GETSYI(W)`, `$GETDVI(W)`, `$GETLKI(W)`, `$ASCTOID`, `$IDTOASC`, `$CREATE_UID`, and the obsolete `$GETCHN` and `$GETDEV` |
| Batch queues | `$SNDJBC(W)`, `$GETQUI(W)` |
| Mailboxes | `$CREMBX`, `$DELMBX` |
| Memory | `$EXPREG`, `$CRETVA`, `$DELTVA`, `$CNTREG`, `$ADJSTK`, `$SETPRT`, `$ADJWSL`, `$PURGWS`, `$LKWSET`, `$ULWSET`, `$LCKPAG`, `$ULKPAG` |
| Sections | `$CRMPSC`, `$MGBLSC`, `$DGBLSC`, `$UPDSEC(W)` |
| Locks | `$ENQ`, `$ENQW`, `$DEQ` |
| Command language | `$CLI` |
| Security | `$CHKPRO`, `$GET_SECURITY`, `$SET_SECURITY`, `$SETDFPROT`, and the SECURESHR services `$PARSE_ACL`, `$FORMAT_ACL`, `$CHANGE_ACL`, `$CHECK_ACCESS` |
| RMS | `$OPEN`, `$CREATE`, `$CLOSE`, `$CONNECT`, `$DISCONNECT`, `$GET`, `$PUT`, `$FIND`, `$UPDATE`, `$DELETE`, `$TRUNCATE`, `$REWIND`, `$READ`, `$WRITE`, `$FLUSH`, `$FREE`, `$RELEASE`, `$WAIT`, `$ERASE`, `$RENAME`, `$PARSE`, `$SEARCH`, `$DISPLAY` |

Other VMS services are not yet available.

### Appendix B: Run-time library routines

The govax run-time library provides the following routines. They are
written in Go from DIGITAL's *Run-Time Library* manuals (and, for
routines that VMS 7.1 has but no manual describes, from what VMS 7.1
does when they are called) and were checked against VMS 7.1 with probe
programs. Every entry point of VMS 7.3's LIBRTL and LIBRTL2 is defined,
so that programs link and run. Only 15 of them are not provided, and a
call to one of them signals `GOVAX-E-NOTIMPL`: the twelve JSB routines
`OTS$CVTDP_R9` to `OTS$CVTRHP_R9`, COBOL's conversions between packed
decimal and floating, whose register interface was never published,
and three internal entries, `OTS$$CVT_MUL`, `OTS$$RET_A_CVT_TAB_R1`,
and `LIB$$GET_VM_POINTERS`.

| Area | Routines |
| --- | --- |
| Output and input | `LIB$PUT_OUTPUT`, `LIB$GET_INPUT`, `LIB$GET_COMMAND`, `LIB$GET_FOREIGN` |
| Strings and descriptors | `STR$` (all routines, including the arithmetic routines), `LIB$SCOPY_DXDX`, `LIB$SCOPY_R_DX`, `LIB$SGET1_DD`, `LIB$SFREE1_DD`, `LIB$SFREEN_DD`, `LIB$ANALYZE_SDESC`, `LIB$LEN`, `LIB$CHAR`, `LIB$ICHAR`, `LIB$INDEX`, `LIB$LOCC`, `LIB$SKPC`, `LIB$SCANC`, `LIB$SPANC`, `LIB$MATCHC`, `LIB$MOVC3`, `LIB$MOVC5`, `LIB$MOVTC`, `LIB$MOVTUC`, `LIB$TRA_ASC_EBC`, `LIB$TRA_EBC_ASC`, `LIB$LOOKUP_KEY`, `LIB$CVT_DX_DX` |
| Conversion | `LIB$CVT_DTB`, `LIB$CVT_HTB`, `LIB$CVT_OTB`, `LIB$CVTDF`, `CVT$CONVERT_FLOAT`, and `CVT$FTOF`. As on VMS 7.1, `CVT$CONVERT_FLOAT` converts between every pair of VAX F, D, G, and H, IEEE S, T, and X, IBM short and long, and CRAY formats, in either byte order and with any of its rounding modes. `CVT$FTOF` does the same, with its own options, and returns a mask of what happened. |
| OTS$ and FOR$ | `OTS$CVT_L_TI`, `_TU`, `_TB`, `_TO`, `_TZ`, `_TL` and `OTS$CVT_TI_L`, `TU_L`, `TB_L`, `TO_L`, `TZ_L`, `TL_L`; `OTS$CVT_T_F`, `_D`, `_G`, `_H`; `OTS$CNVOUT`, `_G`, `_H`; `OTS$SCOPY_DXDX`, `OTS$SCOPY_R_DX`, `OTS$SGET1_DD`, `OTS$SFREE1_DD`, `OTS$SFREEN_DD`, `OTS$MOVE3`, `OTS$MOVE5`; `OTS$DIV_PK_LONG`, `OTS$DIV_PK_SHORT`; `FOR$CNV_OUT_I`, `_L`, `_O`, `_Z` |
| Arithmetic and bits | `LIB$ADDX`, `LIB$SUBX`, `LIB$EMUL`, `LIB$EDIV`, `LIB$ADAWI`, `LIB$EMODF`/`D`/`G`/`H`, `LIB$POLYF`/`D`/`G`/`H`, `LIB$EXTV`, `LIB$EXTZV`, `LIB$INSV`, `LIB$FFC`, `LIB$FFS`, `LIB$BBSSI`, `LIB$BBCCI`, `LIB$CRC`, `LIB$CRC_TABLE` |
| Queues | `LIB$INSQHI`, `LIB$INSQTI`, `LIB$REMQHI`, `LIB$REMQTI` |
| Conditions | `LIB$SIGNAL`, `LIB$STOP`, `LIB$ESTABLISH`, `LIB$REVERT`, `LIB$SIG_TO_RET`, `LIB$SIG_TO_STOP`, `LIB$MATCH_COND`, `LIB$FIXUP_FLT`, `LIB$INT_OVER`, `LIB$DEC_OVER`, `LIB$FLT_UNDER`, `LIB$CALLG`, `LIB$SIM_TRAP`, `LIB$DECODE_FAULT` |
| Memory | `LIB$GET_VM`, `LIB$FREE_VM`, `LIB$GET_VM_PAGE`, `LIB$FREE_VM_PAGE`, `LIB$CREATE_VM_ZONE`, `LIB$CREATE_USER_VM_ZONE`, `LIB$DELETE_VM_ZONE`, `LIB$RESET_VM_ZONE`, `LIB$FIND_VM_ZONE`, `LIB$SHOW_VM_ZONE`, `LIB$VERIFY_VM_ZONE`, `LIB$STAT_VM`, `LIB$SHOW_VM`, `LIB$VM_MALLOC`, `LIB$VM_CALLOC`, `LIB$VM_REALLOC`, `LIB$VM_FREE`, and their `_P` forms with `LIB$VM_MALLOC_INIT_P`, which use a heap of their own |
| Dates and times | `LIB$DATE_TIME`, `LIB$DAY`, `LIB$DAY_OF_WEEK`, `LIB$ADD_TIMES`, `LIB$SUB_TIMES`, `LIB$MULT_DELTA_TIME`, `LIB$MULTF_DELTA_TIME`, `LIB$CVT_TO_INTERNAL_TIME`, `LIB$CVT_FROM_INTERNAL_TIME`, `LIB$CVTF_TO_INTERNAL_TIME`, `LIB$CVTF_FROM_INTERNAL_TIME`, `LIB$CVT_VECTIM`, `LIB$SYS_ASCTIM`, `LIB$FORMAT_DATE_TIME`, `LIB$CONVERT_DATE_STRING`, `LIB$INIT_DATE_TIME_CONTEXT`, `LIB$FREE_DATE_TIME_CONTEXT`, `LIB$GET_DATE_FORMAT`, `LIB$GET_MAXIMUM_DATE_LENGTH` |
| System service jackets and items | `LIB$SYS_FAO`, `LIB$SYS_FAOL`, `LIB$SYS_GETMSG`, `LIB$SYS_TRNLOG`, `LIB$GETJPI`, `LIB$GETSYI`, `LIB$GETDVI`, `LIB$GETQUI` |
| Trees and parsing | `LIB$INSERT_TREE`, `LIB$LOOKUP_TREE`, `LIB$TRAVERSE_TREE`, `LIB$TPARSE`, `LIB$TABLE_PARSE` |
| Images | `LIB$FIND_IMAGE_SYMBOL`, which activates a shareable image during a run if the process hasn't already |
| Node names | `LIB$GET_HOSTNAME`, `LIB$EXPAND_NODENAME`, `LIB$COMPRESS_NODENAME`, `LIB$GET_FULLNAME_OFFSET`, `LIB$FIT_NODENAME`, `LIB$TRIM_FULLNAME`, `LIB$COMPARE_NODENAME`, `LIB$BUILD_NODESPEC`, `LIB$PARSE_NCB`. govax is a DECnet-Plus node with no network: its name service knows only the node's own name (see [The node name](#the-node-name)), `MYMAC` for example, whose full name is `LOCAL:.MYMAC`. `LIB$GET_HOSTNAME` gives the TCP/IP host name, which is the node name too |
| Resources and timers | `LIB$GET_EF`, `LIB$FREE_EF`, `LIB$RESERVE_EF`, `LIB$GET_LUN`, `LIB$FREE_LUN`, `LIB$INIT_TIMER`, `LIB$SHOW_TIMER`, `LIB$STAT_TIMER`, `LIB$FREE_TIMER`, `LIB$WAIT` |
| The command language | `LIB$GET_SYMBOL`, `LIB$SET_SYMBOL`, `LIB$DELETE_SYMBOL`, `LIB$SET_LOGICAL`, `LIB$DELETE_LOGICAL`, `LIB$GET_COMMON`, `LIB$PUT_COMMON`, `LIB$DO_COMMAND`, `LIB$RUN_PROGRAM`, `LIB$DISABLE_CTRL`, `LIB$ENABLE_CTRL`, `LIB$PAUSE`, `LIB$ATTACH`, `LIB$SPAWN`, and govax's own `LIB$GET_LOGICAL` (see below) |
| Files | `LIB$FIND_FILE`, `LIB$FIND_FILE_END`, `LIB$FILE_SCAN`, `LIB$FILE_SCAN_END`, `LIB$DELETE_FILE`, `LIB$RENAME_FILE`, `LIB$FID_TO_NAME`, `LIB$TRIM_FILESPEC`, `LIB$CREATE_DIR` |
| Other | `LIB$AST_IN_PROG`, `LIB$ASN_WTH_MBX`, `LIB$GET_USERS_LANGUAGE`, `LIB$GET_ACCNAM`, `LIB$GET_ACCNAM_BY_CONTEXT`, `LIB$GET_OPCODE`, `LIB$UID_TO_ASCII`, `LIB$ASCII_TO_UID`, `LIB$COMPARE_UID`, `LIB$FORMAT_SOGW_PROT`, `LIB$PARSE_SOGW_PROT`, `LIB$PARSE_ACCESS_CODE`, `LIB$CURRENCY`, `LIB$DIGIT_SEP`, `LIB$RADIX_POINT`, `LIB$LP_LINES` |

The tables `LIB$AB_ASC_EBC`, `LIB$AB_EBC_ASC`, and `LIB$AB_UPCASE` are
also provided, as are the JSB entry points of the string routines.

`LIB$GET_LOGICAL` is govax's own, not VMS 7.x's: it is the routine of
that name in VSI's later *LIB$* manual, which translates a logical name
as `$TRNLNM` does and returns its equivalence string, its length, and
its attributes. Its entry follows VMS 7.3's last one, so programs that
don't call it link as they do on VMS, but a program that calls it runs
only on govax.

`OTS$DIV_PK_SHORT` differs from VMS 7.1's on purpose: VMS's routine
never returns when its precision-data argument isn't 0, so govax's
returns the quotient the manual defines, as `OTS$DIV_PK_LONG` does.

The command language routines `CLI$PRESENT`, `CLI$GET_VALUE`,
`CLI$DCL_PARSE`, and `CLI$DISPATCH` are provided by a module that LINK
adds to the image (see [Commands of your own](#commands-of-your-own)).

#### The librarian routines

The LBRSHR routines, which are described in the *Utility Routines*
manual, work on every type of library that LIBRARY creates (object,
macro, help, text, and shareable image libraries, and libraries of a
user-defined type). They change a library in place as the VMS 7.1
routines do, so a library that they create or change is identical to
one written by VMS, byte for byte, except for times. The routines are:

`LBR$INI_CONTROL`, `LBR$OPEN` (to read, update, or create, with a NAM
block), `LBR$CLOSE`, `LBR$GET_HEADER`, `LBR$SET_INDEX`,
`LBR$LOOKUP_KEY`, `LBR$GET_INDEX`, `LBR$FIND`, `LBR$GET_RECORD`,
`LBR$SET_LOCATE`, `LBR$SET_MOVE`, `LBR$SET_MODULE`, `LBR$PUT_RECORD`,
`LBR$PUT_END`, `LBR$INSERT_KEY`, `LBR$REPLACE_KEY`, `LBR$DELETE_KEY`,
`LBR$DELETE_DATA`, `LBR$SEARCH`, `LBR$GET_HISTORY`, `LBR$PUT_HISTORY`,
`LBR$FLUSH`, `LBR$RET_RMSSTV`, `LBR$GET_HELP`, and `LBR$OUTPUT_HELP`.

Binary keys (a key length of 0) work as the manual describes, although
they failed on VMS 7.1. A library is locked while it is open. A
conflicting open request from another process waits for the library
for up to two minutes, as on VMS. A library that a `LIBRARY` command is
changing is locked in the same way, and a library that a program has open
is locked against `LIBRARY` (see [section 10](#10-the-librarian)).
`LBR$DCX_MAP` and `LBR$INSERT_TIME`,
which the manual doesn't describe, signal `GOVAX-E-NOTIMPL`.

#### The host file library (HFSRTL)

HFSRTL is govax's own library, not one of VMS's: its `HFS$` routines
let a program work with host files, the files of the computer that
govax runs on, as TYPE does. A program that calls them runs only on
govax. LINK finds the routines without an options file, as it finds
LIBRTL's.

| Routine | What it does |
| --- | --- |
| `HFS$IS_HOST_FILE` | Says whether a name is a host file (`HFS$_HOSTFILE`) or a volume file (`HFS$_NOTHOSTFILE`), by the rules in [How govax decides which kind a name is](#how-govax-decides-which-kind-a-name-is). Both are success statuses. |
| `HFS$PARSE` | Returns the host path that a name opens, with a default file type applied. |
| `HFS$OPEN` | Opens a host file and returns a handle: `HFS$K_READ`, `HFS$K_WRITE`, `HFS$K_APPEND`, or `HFS$K_UPDATE`. |
| `HFS$CLOSE` | Closes the file; with `HFS$M_DELETE`, deletes it (a file being written is discarded). |
| `HFS$GET_RECORD`, `HFS$PUT_RECORD` | Read and write a record: a line of text, or, with `HFS$M_VARIABLE` at the open, a counted record as govax keeps object modules on the host. |
| `HFS$READ`, `HFS$WRITE` | Read and write bytes at the position. |
| `HFS$READ_BLOCK`, `HFS$WRITE_BLOCK` | Read and write 512-byte virtual blocks, numbered from 1, as `$READ` and `$WRITE` do (a save set or an image kept on the host). |
| `HFS$GET_POSITION`, `HFS$SET_POSITION` | The byte position, a quadword; 0 is the start of the file. |
| `HFS$FLUSH` | Writes buffered data to the host. |
| `HFS$GET_ATTRIBUTES` | A file's attributes, by name or handle, through an item list: `HFI$_NAME`, `HFI$_SIZE`, `HFI$_BLOCKS`, `HFI$_REVISED`, `HFI$_DIRECTORY`, `HFI$_PROTECTION`. |
| `HFS$DELETE`, `HFS$RENAME` | Delete a file (`HFS$M_DIRECTORY`: an empty directory), and rename one (`HFS$M_REPLACE` replaces a file that has the new name). |
| `HFS$CREATE_DIRECTORY` | Creates a directory and any missing directories above it. |
| `HFS$SEARCH`, `HFS$SEARCH_END` | Each host file that a wildcard name matches (`*` any characters, `%` or `?` one), in sorted order, then `RMS$_NMF`. Case is ignored where the host's file system ignores it. |
| `HFS$GET_ERROR` | The host's own text for the last failure. |

A routine is called like a LIB$ routine: strings by descriptor,
everything else by reference, an optional argument omitted or 0. It
returns a condition value and never signals. The values are RMS's
wherever a failure means what an RMS one does, so a missing file is
`RMS$_FNF`, the end of a file `RMS$_EOF`, and a file that another
opener keeps out `RMS$_FLK`. Only "file is a directory" (`HFS$_ISDIR`)
and `HFS$IS_HOST_FILE`'s two answers are the HFS facility's own.

`HFS$K_WRITE` writes a new file and puts it in place of any old one at
`HFS$CLOSE`, so a failure leaves the old file. With `HFS$M_NEW` it
refuses a file that exists (`RMS$_FEX`), and with `HFS$M_DIRECT` it
writes the file in place. An open takes part in the sharing that
[Files another process has open](#files-another-process-has-open)
describes: a reader lets others read, a writer lets nobody in, and
`HFS$M_SHRGET` and `HFS$M_SHRPUT` let others read or write. A file
that an image leaves open is closed when the image exits, and a file it
was writing is kept. When `vax.sysprv.host` is true, every routine that
names or opens a file needs `SYSPRV` ([Who may use host
files](#who-may-use-host-files)).

The definitions are in `$HFSDEF`: the `HFS$K_`, `HFS$M_`, and `HFI$_`
constants and the `HFS$_` conditions. In MACRO, the macro `$HFSDEF` is
in the system macro library, `SYS$LIBRARY:STARLET.MLB`. In PL/I,
`%INCLUDE $HFSDEF;` declares the constants and `%INCLUDE HFS$OPEN;`
declares a routine. In FORTRAN, `INCLUDE '($HFSDEF)'` declares both.
This PL/I program numbers the lines of a host file, `notes.txt` in the
host's current directory (`HFS$M_HOST` makes the bare name a host
file):

```pli
NUMBER: PROCEDURE OPTIONS(MAIN);
%INCLUDE $HFSDEF; %INCLUDE $RMSDEF;
%INCLUDE HFS$OPEN; %INCLUDE HFS$CLOSE;
%INCLUDE HFS$GET_RECORD; %INCLUDE HFS$PUT_RECORD;
%INCLUDE LIB$STOP;
DECLARE (S, IN, OUT) FIXED BINARY(31), N FIXED BINARY(15),
        L FIXED BINARY(15), LINE CHARACTER(255), NUM CHARACTER(4);

S = HFS$OPEN(IN, 'notes.txt', HFS$K_READ, HFS$M_HOST);
IF MOD(S, 2) = 0 THEN CALL LIB$STOP(S);
S = HFS$OPEN(OUT, 'numbered.txt', HFS$K_WRITE, HFS$M_HOST);
IF MOD(S, 2) = 0 THEN CALL LIB$STOP(S);

N = 0;
S = HFS$GET_RECORD(IN, LINE, L);
DO WHILE (MOD(S, 2) = 1);
    N = N + 1;
    PUT STRING(NUM) EDIT(N) (F(4));
    S = HFS$PUT_RECORD(OUT, NUM || '  ' || SUBSTR(LINE, 1, L));
    S = HFS$GET_RECORD(IN, LINE, L);
END;
IF S ^= RMS$_EOF THEN CALL LIB$STOP(S);

S = HFS$CLOSE(IN);
S = HFS$CLOSE(OUT);
PUT SKIP EDIT(N, ' lines numbered') (F(4), A);
END NUMBER;
```

```text
$ TYPE/HOST "notes.txt"
Buy milk
Call Pat
Fix the gate
$ PLI NUMBER
$ LINK NUMBER
$ RUN NUMBER
   3 lines numbered
$ TYPE/HOST "numbered.txt"
   1  Buy milk
   2  Call Pat
   3  Fix the gate
```

The names typed to `TYPE/HOST` are quoted, since DCL converts unquoted
text to uppercase, and on a case-sensitive host file system
`NOTES.TXT` isn't `notes.txt`. The program's own names are strings,
passed as they are.

If `notes.txt` isn't there, `HFS$OPEN` returns `RMS$_FNF`, and
`LIB$STOP` stops the program: PL/I's ERROR condition is raised, and its
messages include `%RMS-F-FNF, file not found` and a traceback.

govax also provides part of the C run-time library (`DECC$`), for use
by the microkernel.

#### The JSON library (JSONRTL)

JSONRTL is also a library of govax and not of VMS. Its `JSON$` routines
parse a JSON text, in a string or in a file, and return the values of
the parsed document: the type of a value, the elements of an array, and
the members of an object. The library is the shareable image
`SYS$SHARE:JSONRTL.EXE`, which is written in MACRO-32, and LINK finds
its routines without an options file.

| Routine | Function |
|---|---|
| `JSON$PARSE` | Parses a text in a string and returns an item for the document. |
| `JSON$PARSE_FILE` | Parses a text in a file of any length. The default file type is `.JSON`. |
| `JSON$FREE` | Releases a document. |
| `JSON$TYPE` | Returns the type of an item: integer, string, boolean, array, object, null, or real. |
| `JSON$INTEGER`, `JSON$REAL`, `JSON$BOOLEAN`, `JSON$STRING` | Return the value of an item. |
| `JSON$COUNT` | Returns the number of elements of an array or of members of an object. |
| `JSON$ELEMENT` | Returns the item of an element, by its index. |
| `JSON$KEY` | Returns the key of a member, by its index. |
| `JSON$MEMBER` | Returns the item of the value of a member, by its key. |

A routine is called in the same way as a LIB$ routine and returns a
condition value. The definitions are in `$JSONDEF`: the macro `$JSONDEF`
in MACRO, `INCLUDE '($JSONDEF)'` in FORTRAN, and `%INCLUDE $JSONDEF;`
with a module for each routine in PL/I.

[The JSON library](JSON-LIBRARY.md) is the guide to the library. It
describes each routine and shows how to call the library from FORTRAN,
PL/I, and MACRO-32. The sources of the library, a sample program in
each of the three languages, and the procedure `BUILDJSONRTL.COM`,
which rebuilds the library, are in `SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]`.

#### The mathematics library

All 404 names in MTHRTL are resolved, so a program in any language can
call them. They include every `MTH$` routine in the VMS manual in the
F, D, G, and H formats, the complex functions in F, D, and G, the
`MTH$RANDOM` routine, the JSB entry points, and the `OTS$` routines for
exponentiation and for complex multiplication and division. Only
`MTH$$REDUCE_`, which is internal to the VMS library, signals
`GOVAX-E-NOTIMPL`.

An `MTH$` routine takes its arguments by reference, and an `OTS$`
routine takes them by value. An F result is returned in R0, and a D or
G result in R0 and R1. An H result, or a D or G complex result, is
returned through the first argument (for an `OTS$` routine, in R0
through R3):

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

Results in every format are computed in arbitrary precision with guard
bits and are rounded once. A result is therefore the same on every
host and is within about one unit in the last place of the true value.
The VMS 7.1 results often differ from the true value by one or two
units in the last place, and by more for complex logarithms and
powers, so a program that compares results exactly with those from a
VAX will find differences in those cases. In all other respects, the
values that the routines return and the conditions that they signal
were checked against VMS 7.1.

`MTH$RANDOM` follows the manual: `SEED = (69069 * SEED + 1)` modulo
2^32, with the high 24 bits of the new seed as the result. A given seed
therefore always produces the same sequence. When `vax.runtime.random`
is set, each new seed is taken from the host's cryptographic generator
instead, which produces numbers that can't be predicted or repeated.

A handler can return `SS$_CONTINUE` from one of the library's
conditions and can correct the result in R0 and R1 of the mechanism
array, as the manual describes. There is one difference. The VMS
routine continues executing from that point, and some routines then
fault on the reserved operand that they were given, or store the
corrected value in an H result. The govax routine returns to its caller
with the values that the signal left.

#### The FORTRAN run-time library

FTNRTL.EXE, which compiled FORTRAN programs call, is unique to govax.
It is written in MACRO-32, not in Go, and any program can call it.
Because it is written in MACRO-32, you can examine how it works and
change it as needed. The FTNRTL routines provide language support for
the following:

- I/O statements.
- Fortran 90 intrinsic procedures that MTHRTL doesn't provide, such as
  `FTN$ADJUSTL`, `FTN$REPEAT`, and `FTN$SCAN`.
- The `COMPLEX(16)` functions, `FTN$CHABS` through `FTN$CHPOW`.
- The model functions `FTN$SCALE_F` through `FTN$NEAREST_H`, and
  `FTN$DATE_AND_TIME`, `FTN$SYSTEM_CLOCK`, `FTN$RANDOM_F` through `_H`,
  and `FTN$RANDOM_SEED`.

The table in [section 6](FORTRAN-MANUAL.md#6-ftnrtl-the-run-time-library) of
the FORTRAN manual documents these routines in more detail. The VMS
FORTRAN run-time library, FORRTL, is not provided. To run programs
that were compiled with the DIGITAL FORTRAN compiler, you must supply
FORRTL.EXE. Conversely, a VMS system has no FTNRTL. To run a program
compiled by govax on a VAX, build FTNRTL there from its sources (see
[Running govax programs on VMS](#running-govax-programs-on-vms)).

#### The PL/I run-time library

PLIGRTL.EXE, which compiled PL/I programs call, is also unique to
govax and written in MACRO-32. The PLIGRTL routines, which are named
`PLIG$...`, provide language support for the following:

- Stream and record I/O.
- Conditions and ON-units.
- Storage for ALLOCATE and FREE.
- Conversions for which the VAX has no instruction, such as FIXED
  DECIMAL to and from FLOAT, and pictures.
- Built-in functions that the VAX and MTHRTL don't provide, such as
  `DATE`, `REVERSE`, and the functions of complex H_floating values.
- Ending the program (STOP).

[Section 14](PLI-MANUAL.md#14-pligrtl-the-run-time-library) of the PL/I
manual documents these routines in more detail. The VMS PL/I run-time
library, PLIRTL, is not provided. Its routines are named `PLI$...`, so
it and PLIGRTL can be present on one system. To run programs that were
compiled with the DIGITAL VAX-11 PL/I compiler, you must supply
PLIRTL.EXE. Conversely, a VMS system has no PLIGRTL. To run a program
compiled by govax on a VAX, build PLIGRTL there from its sources (see
[Running govax programs on VMS](#running-govax-programs-on-vms)).

### Appendix C: Where govax differs from VMS

The following list collects the main differences that are described
elsewhere in this guide:

- govax doesn't boot VMS and has no VMS executive or VMS compilers. You
  can build programs in MACRO-32 and with the FORTRAN and PL/I
  compilers that are unique to govax (section 1).
- Process 1 logs in as SYSTEM, with all privileges, or to the account
  that `--user` names (section 5).
- AUTHORIZE doesn't keep access times or primary days, and doesn't
  generate passwords. govax's password dictionary is its own short
  list, not VMS's, and govax has no secondary passwords.
- Batch, printer, and generic printer queues are supported. There are
  no server or terminal queues and no generic batch queues, a printer
  prints through a host command, and the queue manager and the
  symbionts are internal to govax and are not processes.
- There are no remote logins, no networking, and no clusters. SYSMAN
  manages only this node, and has only its frame and its DISKQUOTA
  commands. There is no disk quota cache.
- Installed images are partially supported. Only `/PRIVILEGED` has an
  effect.
- File protection and ACLs are enforced on volume files, but the
  protection of a volume itself is not. There are no alarms or audits.
- The RMS calls of a program can access only files on mounted Files-11
  volumes, not host files (section 5).
- Only Prolog 3 indexed files are supported. A request for a lower
  prolog version returns `RMS$_PLV`.
- The `$SPACE` service is not provided.
- CONVERT/RECLAIM, EDIT/FDL, and ANALYZE/RMS_FILE/INTERACTIVE are not
  provided.
- The system macro library supplied with govax lacks some of the VMS
  definition macros (`$STSDEF`, for example). You can use the VMS
  library instead ([Using the VMS
  libraries](MACRO32-MANUAL.md#using-the-vms-libraries) in the MACRO-32
  manual).
- Some LIBRTL routines are not yet implemented (Appendix B).
- A command table that `SET COMMAND/OBJECT` writes is in a format
  unique to govax, and a table written by the VMS Command Definition
  Utility can't be used. `SET COMMAND/TABLE=file` and `/OUTPUT=file`
  are not supported (section 11).
- A handler that continues from a condition signaled by the
  mathematics library receives the values that the first signal left.
  The VMS routine might continue and signal again (Appendix B).
- With paging on, there is no swapping and there are no paging wait
  states. The minimum working set of a process is smaller than on VMS
  because of differences in the process and system memory layouts
  (section 15.5).
- Like VMS, BACKUP refuses a save set that is stored as 512-byte
  records, such as one downloaded from a web site and copied in with
  COPY/BINARY. Unlike VMS, it then names the SET FILE/ATTRIBUTE command
  that repairs it.
- The console has commands that VMS DCL doesn't have
  (`INITIALIZE/MEMORY`, `DEBUG` without an image, ...) and lacks some
  commands that VMS has (section 7).

`docs/DEVIATIONS.md` is the complete, detailed list. It includes every
known difference in instruction behavior.

### Appendix D: Further reading

- `HELP` at the `$` and `DBG>` prompts describes every command and
  qualifier.
- `docs/FORTRAN-MANUAL.md` and `docs/PLI-MANUAL.md` are the user's
  manuals for the FORTRAN and PL/I compilers.
- `docs/DEVIATIONS.md` lists the known differences from the VAX
  architecture and from VMS.
- `docs/PERFORMANCE.md` describes how govax was profiled and tuned.
- `docs/FORTRAN-INTERNALS.md` and `docs/PLI-INTERNALS.md` are guided
  tours of the FORTRAN compiler and FTNRTL, and of the PL/I compiler
  and PLIGRTL. They are intended for readers who want to write a
  compiler for the VAX.
- `docs/MODE-STACKS.md`, `docs/DISK-DEVICES.md`, `docs/RMS-MACROS.md`,
  and `docs/DEBUG-RECORDS.md` contain notes on particular subsystems.
- DIGITAL's manuals: the *VAX Architecture Reference Manual*, the *VAX
  MACRO and Instruction Set Reference Manual*, the *System Services
  Reference Manual*, the *Run-Time Library* manuals, the *Guide to VMS
  File Applications*, the *DCL Dictionary*, the *Linker* and
  *Librarian* manuals, and the *Debugger Manual*.
- Kenah and Bate, *VAX/VMS Internals and Data Structures*, describes
  how VMS works internally and is the source of the scheduling and
  paging rules in govax.

### Appendix E: Customizing the system from source

The following components that VAX programs use are built from source
files that govax includes:

- FTNRTL and PLIGRTL, the FORTRAN and PL/I run-time libraries
  (MACRO-32).
- The help libraries for DCL, the debugger, and AUTHORIZE (VMS help
  files).
- fcalc, the calculator (Fortran 90), and PCALC, the same calculator
  in PL/I.
- TYPE and DCLSHR, the TYPE command and its routines (PL/I).
- WHAT, the utility that shows what each user is running (PL/I).
- STARLET.MLB, the system macro library.

You can change each component in either of two places:

- **On the system volume.** The sources are files on the volume, and a
  DCL procedure builds them. A build produces a new version of the
  system file, which every session that mounts the volume uses from
  then on. The new version is preserved when a newer version of govax
  starts ([When govax is upgraded](#when-govax-is-upgraded)). To return
  to the supplied version, delete the versions that you created, or
  start govax once with `--system-initialize`.
- **In the govax source tree.** The same sources are built into the
  `govax` executable by `go generate`, for everyone who runs that
  build. Use this method to change govax permanently. The next start
  with a writable system volume copies the new files to the volume, as
  new versions of the files that you haven't changed.

| Component | Sources on the system volume | Build procedure | Sources in the govax tree | Rebuilt by |
| --- | --- | --- | --- | --- |
| FTNRTL | `SYS$SOURCES:FTN_*.MAR`, `FTNRTL.OPT` | `@SYS$SOURCES:BUILDFTN` | `internal/ftnrtl/mar/`, `ftnrtl.opt` | `go generate ./internal/ftnrtl` |
| PLIGRTL | `SYS$SOURCES:PLIRTL_*.MAR`, `PLIGRTL.OPT` | `@SYS$SOURCES:BUILDPLIGRTL` | `internal/plirtl/mar/`, `plirtl.opt` | `go generate ./internal/plirtl` |
| Help libraries | `SYS$SYSROOT:[SYSHLP.SOURCES]` and its `[.DEBUG]` and `[.AUTHORIZE]` subdirectories | `@SYS$SOURCES:BUILDHELP` | `internal/bootdata/files/help/`, `dbghelp/`, `uafhelp/` | `go generate ./internal/bootdata` |
| fcalc | `SYS$SYSROOT:[SYSHLP.EXAMPLES.FCALC]` | `BUILDFCALC.COM` in that directory | `internal/fcalc/src/` | `go generate ./internal/fcalc` |
| PCALC | `SYS$SYSROOT:[SYSHLP.EXAMPLES.PCALC]` | `BUILDPCALC.COM` in that directory | `internal/pcalc/src/` | `go generate ./internal/pcalc` |
| TYPE and DCLSHR | `SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]` | `BUILDDCLSHR.COM` in that directory | `internal/dclshr/src/` | `go generate ./internal/dclshr` |
| JSONRTL | `SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]` | `BUILDJSONRTL.COM` in that directory | `internal/jsonrtl/src/` | `go generate ./internal/jsonrtl` |
| WHAT | `SYS$EXAMPLES` | `@SYS$EXAMPLES:BUILDWHAT` | `internal/what/src/` | `go generate ./internal/what` |
| STARLET.MLB | `SYS$SOURCES:STARLET.MAR`, `STARLETDEF.MAR` | `@SYS$SOURCES:BUILDSTARLET` | `internal/bootdata/files/` | `go generate ./internal/bootdata` |

An image or library built in the source tree names the govax build
that made it, as one linked or created at a govax prompt does:
ANALYZE/IMAGE shows an image's linker identification as `GOVAX
V1.3-1778`, for example, and LIBRARY/LIST shows a library's creator as
`GOVAX Librarian V1.3-1780`. `go generate` writes an image or library
only when its sources, or the govax tools that build it, have changed,
and then names the version in `cmd/govax/tools/buildver.txt`. One that
hasn't changed keeps the version it names, so different files can name
different builds. To stamp every one with the present version, run
`GOVAX_RESTAMP=1 go generate ./...`. The linker identification holds at
most 15 characters, and the librarian's name 31; a longer version drops
`GOVAX`, then the `V`, so the version is always there. A library that
LIBRARY changes keeps the creator it was made with.

`FORSYSDEF.TLB` and `PLIGSYSDEF.TLB` have no sources on the system
volume: the compilers make their modules from govax's own tables, and
`go generate ./internal/sysdeflib` writes the copies the volume carries.

#### FTNRTL and PLIGRTL

The two compiler run-time libraries are built in the same way. Edit a
module in `SYS$SOURCES` (`FTN_FORMAT.MAR` or `PLIRTL_STREAM.MAR`, for
example), and then run the build procedure for that library:

```text
$ @SYS$SOURCES:BUILDFTN
FTNRTL.EXE built and installed in SYS$SHARE
$ @SYS$SOURCES:BUILDPLIGRTL
PLIGRTL.EXE built and installed in SYS$SHARE
```

RUN and LINK find `SYS$SHARE:FTNRTL.EXE` and `SYS$SHARE:PLIGRTL.EXE`
before the copies that are built into govax, so programs use the new
library immediately. This includes programs that were linked earlier,
because each library is a shareable image that is located each time a
program starts.

- To add an entry point, add it at the end of the transfer vector
  (`FTN_VECTOR.MAR` or `PLIRTL_VECTOR.MAR`), so that the existing
  entries keep their offsets. Then increase the minor number of the
  `GSMATCH` option in the options file (`FTNRTL.OPT` or
  `PLIGRTL.OPT`). A program that is linked against the new entry point
  then refuses to run with an older library.
- To add a module, add its `MACRO` command to the build procedure
  (`BUILDFTN.COM` or `BUILDPLIGRTL.COM`) and its object file to the
  options file.

[Section 6](FORTRAN-MANUAL.md#6-ftnrtl-the-run-time-library) of the
FORTRAN manual and [section
14](PLI-MANUAL.md#14-pligrtl-the-run-time-library) of the PL/I manual
describe the modules and the calls that each compiler generates. They
also explain how to build your own library in another location and
define the logical name `FTNRTL` or `PLIGRTL` to point to it. The same
sources build each library on a real VAX ([Running govax programs on
VMS](#running-govax-programs-on-vms)).

In the govax source tree, the sources are `internal/ftnrtl/mar/*.mar`
and `internal/plirtl/mar/*.mar`. They are linked in the order given in
`internal/ftnrtl/ftnrtl.opt` and `internal/plirtl/plirtl.opt`. A new
module needs a line in the options file and in the build procedure,
`internal/bootdata/files/buildftn.com` or `buildpligrtl.com`. `go
generate ./internal/ftnrtl` and `go generate ./internal/plirtl`
assemble and link the sources with the govax MACRO and LINK commands
to produce `internal/ftnrtl/ftnrtl.exe` and `internal/plirtl/plirtl.exe`,
which are committed to the repository and built into govax. `go test
./internal/ftnrtl/...` and `go test ./internal/plirtl/...` verify that
each committed image matches what its sources build.

The images that govax ships are linked against these libraries: fcalc
against FTNRTL, and PCALC, TYPE and DCLSHR, and WHAT against PLIGRTL.
After you change a transfer vector, also run `go generate` for each
image that uses the library: `./internal/fcalc` for FTNRTL, and
`./internal/pcalc`, `./internal/dclshr`, and `./internal/what` for
PLIGRTL. Then rebuild govax (`go
build ./cmd/govax`) and run the tests for the language: `go test
./internal/console -run 'Fortran|FTNRTL|Fcalc'` for FORTRAN, and `go
test ./internal/pli/...` and `go test ./internal/console -run
'PLI|Pcalc'` for PL/I.

#### The help libraries

A help file has the VMS format: key lines with their level numbers,
and text ([Writing help modules](#writing-help-modules)). The three
libraries are built as follows:

- The DCL library, `HELPLIB.HLB`, is built from the files in
  `SYS$SYSROOT:[SYSHLP.SOURCES]`, which has one file for each level-1
  topic (`COPY.HLP`, `FCALC.HLP`, ...).
- The debugger library, `DBG$HELP.HLB`, is built from
  `[.SOURCES.DEBUG]DEBUG.HLP`. It is a single module, with each
  command as a topic below it.
- The AUTHORIZE library, `UAFHELP.HLB`, is built from
  `[.SOURCES.AUTHORIZE]AUTHORIZE.HLP`.

Edit a file and then rebuild all three libraries, or replace only the
module that you changed:

```text
$ @SYS$SOURCES:BUILDHELP
HELPLIB.HLB, DBG$HELP.HLB, and UAFHELP.HLB built in SYS$HELP
$ LIBRARY/HELP/REPLACE SYS$HELP:HELPLIB SYS$SYSROOT:[SYSHLP.SOURCES]FCALC.HLP
```

To add your own help, you can insert a module into `HELPLIB.HLB` with
`LIBRARY/HELP/INSERT`; the module is preserved when a newer version of
govax refreshes the library. Alternatively, keep a separate library and
name it with the logical name `HLP$LIBRARY`. HELP searches that library
after the main library ([section 10](#10-the-librarian)).

In the govax source tree, the help files are
`internal/bootdata/files/help/*.hlp` (for DCL), `dbghelp/debug.hlp`,
and `uafhelp/authorize.hlp`. To add a topic, add a file to the
directory; the sources on the system volume mirror the directory. `go
generate ./internal/bootdata` rebuilds the three `.hlb` files in the
same location, which are committed to the repository and built into
govax. `go test ./internal/bootdata` verifies that the libraries match
their sources. `go test ./internal/console -run Help` verifies that
every verb, qualifier, lexical function, and configuration key has a
topic and that every module is well formed.

The examples in HELP FCALC are actual fcalc output. After fcalc
changes, `FCALC_HELP_WRITE=1 go test ./internal/console -run
TestFcalcHelpExamples` regenerates them. Without the environment
variable, the test verifies that the help text matches what fcalc
prints.

#### fcalc

The fcalc sources on the system volume belong to the system, and
`BUILDFCALC.COM` builds in the directory that contains it. Copy the
sources to a directory of your own and build there:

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

The procedure compiles each module with `/G_FLOATING`, in the order in
which it lists them (a module is compiled before the modules that USE
it). Each `FORTRAN` command writes an object file directly, so the
procedure has no `MACRO` step. It then links the
image and deletes the `.OBJ` and `.F90$MOD` files. `@BUILDFCALC INSTALL` also copies
the image to `SYS$SYSTEM:FCALC.EXE`, which is where the `FCALC` symbol
looks for it. (Writing to `SYS$SYSTEM` requires the SYSTEM account or
SYSPRV.)

PCALC is built in the same way, in a directory of your own, with
`@BUILDPCALC`. The procedure compiles each `.PLI` file with `/G_FLOAT`
(each file reads the `.INC` files that it names from the same
directory), links the image, and deletes the `.OBJ` files.
`@BUILDPCALC INSTALL` also copies the image to `SYS$SYSTEM:PCALC.EXE`.

The following list describes what to change for the most common
additions:

- **A built-in function** requires a row in the `BUILTINS` table in
  `FCFUNCS.F90` (the function name and its number of arguments) and a
  `CASE` in `APPLY_BUILTIN`. A function that operates on arrays
  requires the same changes in the table in `FCMATRIX.F90` and in
  `APPLY_MATRIX`.
- **A command** requires a `CASE` in the dispatch code in `FCALC.F90`.
  If the command word must not also be usable as a variable name, add
  it to `IS_RESERVED` in the same file. Put the implementation in the
  module where it belongs (`FCNUMERIC.F90`, `FCPLOT.F90`, or
  `FCSTATE.F90`).
- **A message** requires an entry in the table in `FCMESSAGES.F90`
  (its severity, identifier, and text) and a named code for it in the
  same file (such as `E_DIVZERO`).
- **A module** must be added to the list in `BUILDFCALC.COM`, after
  every module that it uses and before every module that uses it, and
  to the `LINK` command in that file.
- **Help text** is in `FCALC.HLP` in `SYS$SYSROOT:[SYSHLP.SOURCES]`.
  Both `HELP FCALC` and the HELP command within fcalc display it.
  Replace that module in `HELPLIB.HLB` (as described above) so that
  both describe your change.

Each source file begins with a comment that explains what the module
does and how it works, written for readers who are learning Fortran 90
and numerical methods. [Section 13](FORTRAN-MANUAL.md#fcalc-a-complete-program)
of the FORTRAN manual has a table of the modules.

In the govax source tree, the sources are `internal/fcalc/src/*.f90`.
They are compiled in the order given in
`internal/fcalc/src/compiles.txt`. (A new module must be added there
and in `internal/fcalc/buildfcalc.com`.) The tree also contains
`src/gfortran/fcplatform.f90`, the one module that gfortran builds in
place of the VMS version. `go generate ./internal/fcalc` compiles,
assembles, and links the sources with the govax FORTRAN compiler,
MACRO, and LINK to produce `internal/fcalc/fcalc.exe`, which is
committed to the repository and built into govax. `go test
./internal/fcalc/...` verifies that the committed image matches what the
sources build.

After a change, rebuild govax and run the fcalc tests:

- `go test ./internal/console -run Fcalc` runs every script in
  `testdata/fcalc` (each `name.in` file, with its expected output in
  `name.out`) in every mode that the compiler supports.
- `testdata/fortran/gfortran/compare.py` runs the same scripts on a
  gfortran build of the same sources, which must print the same lines.

New behavior requires new lines in a script, with expected output that
is worked out by hand.

#### Changing TYPE

TYPE is `SYS$SYSTEM:TYPE.EXE`, a PL/I program, and the routines that
read its file list and its selection qualifiers are in
`SYS$SHARE:DCLSHR.EXE`. Their sources are in
`SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]`; its `README.TXT` describes each
file. DCL runs `SYS$SYSTEM:TYPE.EXE` for every TYPE command, so try a
changed TYPE under another name before you install it. Copy the sources
to a directory of your own and build there:

```text
$ CREATE/DIRECTORY DUA1:[MYTYPE]
$ COPY SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]*.* DUA1:[MYTYPE]
$ SET DEFAULT DUA1:[MYTYPE]
$ @BUILDDCLSHR
DCLSHR.EXE and TYPE.EXE built
$ DEFINE MYTYPE_DIR DUA1:[MYTYPE]
$ SET COMMAND MYTYPE_DIR:MYTYPE
$ MYTYPE LOGIN.COM
```

The procedure assembles DCLSHR's transfer vector, compiles DCLSHR's
PL/I sources, links `DCLSHR.EXE` as a shareable image, and then
compiles TYPE and links it against the new `DCLSHR.EXE`. It deletes the
`.OBJ` files. `MYTYPE.CLD` defines a verb, MYTYPE, that runs
`MYTYPE_DIR:TYPE.EXE` with TYPE's parameter and qualifiers. A foreign
command (`MYTYPE :== $...`) does not work here, because TYPE reads its
command with `CLI$PRESENT` and `CLI$GET_VALUE`, which need a command
that DCL has parsed.

When the new TYPE works, `@BUILDDCLSHR INSTALL` also copies the images
to `SYS$SHARE:DCLSHR.EXE` and `SYS$SYSTEM:TYPE.EXE`. (Writing there
requires the SYSTEM account or SYSPRV.) To go back to govax's TYPE,
delete the versions that you installed. If you delete
`SYS$SYSTEM:TYPE.EXE` altogether, TYPE is the TYPE built into govax,
which displays files in the same way, until the next start writes the
supplied file again.

In the govax source tree, the sources are `internal/dclshr/src/`, with
`dclshr.opt`, `type.opt`, and `builddclshr.com` beside them.
`go generate ./internal/dclshr` builds `internal/dclshr/dclshr.exe` and
`type.exe` with the govax PL/I compiler, MACRO, and LINK. Both are
committed and built into govax, and `go test ./internal/dclshr/...` checks
them against the sources and compares TYPE.EXE's output with govax's
built-in TYPE.

#### STARLET.MLB

`@SYS$SOURCES:BUILDSTARLET` builds the system macro library from
`STARLET.MAR` (the system service and RMS macros) and `STARLETDEF.MAR`
(the `$xxxDEF` macros). The result is a new version of
`SYS$LIBRARY:STARLET.MLB`, which the next `MACRO` command uses
([Rebuilding FTNRTL, PLIGRTL, and the macro
library](#rebuilding-ftnrtl-pligrtl-and-the-macro-library)). In the govax
source tree, `internal/bootdata/files/starlet.mar` is written by hand
from DIGITAL's manuals, and `starletdef.mar` is generated from the VMS
definitions in `internal/vmsdef`. `go generate ./internal/bootdata`
rebuilds both the generated file and the library.
