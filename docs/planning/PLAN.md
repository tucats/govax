# Project Plan

This document describes the *high-level* plan for the project, including project phases created
through pre-planning, and progress logging.

This is a conversion (from C to Go) of the VAX emulator project at [GitHub](https://github.com/tucats/evax) and
currently hosted on the local development system at /Users/tom/Documents/Projects/eVAX. This project is
not a cross-compilation, but a careful evaluation of the C version of the emulator followed by
rewriting it from scratch as Go code, using the benefits of the Go language to implement features
constructed in the reference system using C mechanisms like macros and other C language constructs.

This project will then take advantage of Go's superior ability to have integrated testing to
create a comprehensive suite of unit tests for each of the main components of the project:

- CPU hardware definition
- Virtual memory support
- VAX instruction set emulation
- Console functionality
- Integerated I/O capabilityies
- Runtime Library (RTL) simulators

## Locked-in decisions

Established during initial project planning (2026-09-14):

- **State model**: machine state lives in an instantiated struct (constructor-created,
  passed explicitly / receiver-bound), not a package-level singleton mirroring the C
  source's global `struct VAX vax`. Enables isolated unit tests and multiple machines
  per process.
- **Source import**: the full eVAX C source tree is copied into `reference/eVAX/` as a
  read-only reference for diffing during conversion (imported via `git archive` from
  the upstream `tucats/evax` repo, so only tracked source came across). Loose
  root-level fixtures from that repo are organized under `testdata/` (`asm/`, `exe/`,
  `rom/`, `dcl/`).
- **Phase order**: bottom-up, matching the subsystem list above — CPU hardware
  definition → virtual memory → instruction set → console → I/O → RTL — with the
  assembler last and an integration pass at the end. See the phase breakdown below.
- **Correctness reference**: the current C source has already been through a closed
  portability audit (`reference/eVAX/AUDIT.md`, no open findings) that fixed a
  root-cause 32-vs-64-bit `LONGWORD` typedef bug and its downstream consequences. It is
  treated as the primary behavioral reference for the port; the VAX ISA manual
  (`~/Documents/Technical Doc/VMS/vax_instr_set.pdf`) is consulted when something looks
  suspicious or underdocumented, rather than re-deriving every instruction from the
  spec.

## Phases

Each phase has its own document in `docs/planning/PHASE-nn.md`, with scope, deliverables, open
questions, and a progress log extended as that phase is worked.

| Phase | Doc | Summary |
| --- | --- | --- |
| 00 | [PHASE-00 - bootstrap](PHASE-00%20-%20bootstrap.md) | Project bootstrap & source import |
| 01 | [PHASE-01 - virtual hardware](PHASE-01%20-%20virtual%20hardware.md) | CPU hardware definition |
| 02 | [PHASE-02 - virtual memory](PHASE-02%20-%20virtual%20memory.md) | Virtual memory support |
| 03 | [PHASE-03 - instruction decode](PHASE-03%20-%20instruction%20decode.md) | Instruction decode engine |
| 04 | [PHASE-04 - core instructions](PHASE-04%20-%20core%20instructions.md) | Core instruction families (move/integer/branch) |
| 05 | [PHASE-05 - floating point](PHASE-05%20-%20floating%20point.md) | Floating point |
| 06 | [PHASE-06 - strings and bitfields](PHASE-06%20-%20strings%20and%20bitfields.md) | String, bitfield & queue instructions |
| 07 | [PHASE-07 - calls and prv instructions](PHASE-07%20-%20calls%20and%20prv%20instructions.md) | Procedure calls, privileged & misc instructions |
| 08 | [PHASE-08 - console](PHASE-08%20-%20console.md) | Console functionality |
| 09 | [PHASE-09 - devices](PHASE-09%20-%20devices.md) | I/O & device support |
| 10 | [PHASE-10 - RTL simulators](PHASE-10%20-%20RTL%20simulators.md) | RTL simulators |
| 11 | [PHASE-11 - ASM and DISASM](PHASE-11%20-%20ASM%20and%20DISASM.md) | Assembler / disassembler |
| 12 | [PHASE-12 - regression testing](PHASE-12%20-%20regression%20testing.md) | Integration & regression |
| 13 | [PHASE-13 - image activation](PHASE-13%20-%20image%20activation.md) | VMS image activation (RUN) |
| 14 | [PHASE-14 - timers and interrupts](PHASE-14%20-%20timers%20and%20interrupts.md) | Interval timer & device-interrupt delivery |
| 15 | [PHASE-15 - host system ux](PHASE-15%20-%20host%20system%20ux.md) | UX / ease-of-use support |
| 16 | [PHASE-16 - console commands](PHASE-16%20-%20console%20commands.md) | Console command fit-and-finish (SHOW/CLEAR/SET gaps) |
| 17 | [PHASE-17 - SET and SHOW](PHASE-17%20-%20SET%20and%20SHOW.md) | `SET`/`SHOW DEBUG`, `SET`/`SHOW TRACE`, instruction-trace infrastructure |
| 18 | [PHASE-18 - STEP](PHASE-18%20-%20STEP.md) | Flow of control: `STEP`/`SET STEP`/`SHOW STEP_MODE`, future breakpoints/watchpoints |
| 19 | [PHASE-19 - ASM REPL](PHASE-19%20-%20ASM%20REPL.md) | Interactive `ASM` REPL mode |
| 20 | [PHASE-20 - shims and exceptions](PHASE-20%20-%20shims%20and%20exceptions.md) | RTL shim resolution fix, and console-native exception reporting (CHF) |
| 21 | [PHASE-21 - TB and STC](PHASE-21%20-%20TB%20and%20STC.md) | Translation buffer / sequential translation cache |
| 22 | [PHASE-22 - ODS2](PHASE-22%20-%20ODS2.md) | RMS system services backed by `github.com/tucats/ods2` |
| 23 | [PHASE-23 - Files-11 console cmds](PHASE-23%20-%20Files-11%20console%20cmds.md) | Console commands to support using Files-11 containers |
| 24 | [PHASE-24 - RAB and FAB](PHASE-24%20-%20RAB%20and%20FAB.md) | `.RMSDEF`/`.FAB`/`.RAB` assembler pseudo-ops |
| 25 | [PHASE-25 - logical names](PHASE-25%20-%20logical%20names.md) | VMS-faithful logical names (tables, iterative translation, DEFINE/ASSIGN/SHOW LOGICAL, `$CRELNM`/`$TRNLNM`) |
| 26 | [PHASE-26 - more system services](PHASE-26%20-%20more%20system%20services.md) | Expanding system services (emulated process record; `$ADJSTK`, `$ADJWSL`, `$ALLOC`, `$ASCEFC`, ...) |
| 27 | [PHASE-27 - MACRO32 objects](PHASE-27%20-%20MACRO32%20objects.md) | MACRO-32 object modules: `MACRO` command producing VAX `.OBJ` files from `.MAR` source |
| 28 | [PHASE-28 - MACRO32 macros](PHASE-28%20-%20MACRO32%20macros.md) | The MACRO-32 macro facility (`.MACRO`, `.MCALL`, `STARLET.MLB`) and a librarian (`LIBRARY`) |
| 29 | [PHASE-29 - MACRO 32 listings](PHASE-29%20-%20MACRO%2032%20listings.md) | MACRO listings (`/LIST`, cross reference), traceback and debugger records, LINK's debug symbol table, and `LINK/DEBUG` (DMT and GST) — done. Objects, listings, and images match real MACRO's and LINK's, and VMS prints the same tracebacks |
| 30 | [PHASE-30 - LINK](PHASE-30%20-%20LINK.md) | A govax `LINK`: `.OBJ` modules to a runnable `.EXE` — done; its images match real LINK's and run on VMS |
| 31 | [PHASE-31 - clean room](PHASE-31%20-%20clean%20room.md) | Build without licensed VMS material: one symbol table, an augmenting gen, captured GSTs — done |
| 32 | [PHASE-32 - STARLET.MLB](PHASE-32%20-%20STARLET.MLB.md) | govax's own RMS macros ($FAB, $RAB, $NAM, XABs, services, $xxxDEF), written clean-room — done |
| 33 | [PHASE-33 - NAM and XAB](PHASE-33%20-%20NAM%20and%20XAB.md) | RMS name blocks and XABs at run time: $PARSE, $SEARCH, $DISPLAY, NAM/XABs on $OPEN/$CREATE/$CLOSE — done; matches VMS 7.3 on a runtime oracle |
| 34 | [PHASE-34 - CREATE DIR](PHASE-34%20-%20CREATE%20DIR.md) | `CREATE/DIRECTORY` (owner UIC, version limit, protection), with ods2 support; LIB$CREATE_DIR and `internal/librtl` — done; both match VMS 7.3 on oracle runs |
| 35 | [PHASE-35 - octaword instructions](PHASE-35%20-%20octaword%20instructions.md) | The rest of the instruction set: G/H floating, octaword moves, EMOD/POLY, packed decimal and EDITPC — done; matches VMS on a 567-case oracle |
| 36 | [PHASE-36 - FORTH](PHASE-36%20-%20FORTH.md) | The FORTH fixture (`testdata/mar/forth.mar`): RMS terminal I/O, LIB$PUT_OUTPUT/LIB$GET_FOREIGN, DCL symbols and foreign commands, MACRO listing/object fixes — done; object, listing, image, and map match VMS 7.3 |
| 37 | [PHASE-37 - DCL grammar](PHASE-37%20-%20DCL%20grammar.md) | The console's fixed commands (EXAMINE, DEPOSIT, SET, STEP, RUN, ...) move onto the DCL grammar, which gains `$expression`, separators, assignments, and nonegatable keywords — done |
| 38 | [PHASE-38 - ANALYZE OBJ](PHASE-38%20-%20ANALYZE%20OBJ.md) | `ANALYZE/OBJECT`, matching VMS 7.3's output line for line (records, GSD, TIR commands, dumps, errors, pages); the verb laid out for a later `ANALYZE/IMAGE` — done; matches VMS 7.3 byte for byte on 54 fixtures |
| 40 | [PHASE-40 - ANALYZE IMAGE](PHASE-40%20-%20ANALYZE%20IMAGE.md) | `ANALYZE/IMAGE`, matching VMS 7.3's output line for line (image header, ISDs, fixup section, errors, pages) — done; matches VMS 7.3 byte for byte on 29 fixtures |
| 41 | [PHASE-41 - symbolic disassembly](PHASE-41%20-%20symbolic%20disassembly.md) | Symbolic disassembly from a loaded image's DST, DMT, and GST, as the VMS debugger's `EXAMINE/INSTRUCTION` shows it; the disassembler moves to `internal/disasm`, symbols to `internal/symtab`, debug tables to `internal/dbgsym` (groundwork for a debugger mode) — done; `DISASSEMBLE` matches the VMS 7.3 debugger's 514 lines in 7 sessions, on VMS's images and govax's relinks |
| 42 | [PHASE-42 - debugger package](PHASE-42%20-%20debugger%20package.md) | The debugger as its own package (`internal/debugger`), grammar (`debug.dcl`), and `DBG>` prompt, entered by GO, CALL, and RUN/DEBUG; SET/SHOW split between console and debugger; VMS-compatible breakpoints, STEP, and EXAMINE; fixes to the existing run-control bugs — done; every probe session of `testdata/dbg` and `testdata/dbgcmd` (18) is replayed and compared with VMS 7.3's debugger log, with the remaining differences listed |
| 43 | [PHASE-43 - processes](PHASE-43%20-%20processes.md) | Multiprocessing, part 1 (and the plan for 43–48): system and process state split, a process table, hardware PCBs with LDPCTX/SVPCTX, per-process address spaces and stacks — done; a Go test builds a second process and switches the CPU into it and back |
| 44 | [PHASE-44 - scheduler](PHASE-44%20-%20scheduler.md) | Multiprocessing, part 2: the scheduler (`internal/sched`), quantum and priority preemption, wait states, idle, process-aware run loops, SHOW SYSTEM — done; processes built by hand share the CPU by VMS's rules, deterministically |
| 45 | [PHASE-45 - create and delete process](PHASE-45%20-%20create%20and%20delete%20process.md) | Multiprocessing, part 3: `$CREPRC`, process startup, rundown and deletion, termination mailboxes, jobs and job logical names, process-control services across processes, STOP, NL:, and the process and system service macros checked against real MACRO — done; a MACRO program creates a child, reads its termination message, and `$GETJPI`s it |
| 46 | [PHASE-46 - interprocess comm](PHASE-46%20-%20interprocess%20comm.md) | Multiprocessing, part 4: mailboxes, common event flags, and global sections between processes; RMS on mailboxes and NL:; a terminal that doesn't block other processes — done; a MACRO parent and child exchange messages through two mailboxes, with a common event flag handshake |
| 47 | [PHASE-47 - RMS and processes](PHASE-47%20-%20RMS%20and%20processes.md) | Multiprocessing, part 5: a lock manager and `$ENQ`/`$DEQ`, RMS file sharing (RMS$_FLK), a shared file control block in ods2, shared sequential files, record locks — done; three processes on a short quantum share a volume (appending, creating and erasing, extending) and it checks clean |
| 48 | [PHASE-48 - LIB_SPAWN](PHASE-48%20-%20LIB_SPAWN.md) | Multiprocessing, part 6: `LIB$SPAWN`, a subprocess CLI (and LOGINOUT through `$CREPRC`), the console's SPAWN, SYS$OUTPUT as a file, the scheduler on by default; the milestone (a MACRO parent and child, by `$CREPRC` and by `LIB$SPAWN`, passing mailbox messages and sharing files without corrupting the volume) passes under several quanta, and matches VMS's run of it — done; the close-out added the debugger's SET PROCESS, VMS's SHOW DEVICE layouts, and one more VMS run (`testdata/mp/final`, prepared) |
| 49 | [PHASE-49 - record updates and locks](PHASE-49%20-%20record%20updates%20and%20locks.md) | What the multiprocessing program left for later: RMS `$FIND`/`$UPDATE`/`$TRUNCATE`, read-write streams, RAB$V_TMO; `$GETLKI`, lock quotas, deadlock detection; file-backed sections; pending terminal reads; per-process I/O counts — done (2026-10-09); a VMS 7.3 probe in three rounds (`testdata/probe49`) settled what the manuals didn't, and govax's reports match VMS's but for the environment |
| 50 | [PHASE-50 - DCL command procedures](PHASE-50%20-%20DCL%20command%20procedures.md) | The console as a DCL command interpreter: `@file` with P1 to P8 and `/OUTPUT`, command levels with their own local symbols, `$` lines and data lines, DCL's default error action, EXIT and QUIT; INCLUDE removed; symbol substitution (`'X'`, `''X'`, `&X`) and DCL's expressions; `$STATUS`, `$SEVERITY`, EXIT's status, ON, and SET [NO]ON; labels and GOTO, block IF, GOSUB/RETURN, and CALL/SUBROUTINE; the lexical functions; SET VERIFY and SET PREFIX; SYS$INPUT from a procedure, DECK/EOD; OPEN, CLOSE, READ, WRITE, INQUIRE; STOP and Ctrl/Y; the console's whole DCL in subprocesses; the other processes running between DCL commands and during WAIT — done (2026-10-12); five rounds of a VMS 7.3 probe (`testdata/dcl50`) settled what the manuals didn't, each replayed by an oracle test |
| 51 | [PHASE-51 - DCL follow-ups](PHASE-51%20-%20DCL%20follow-ups.md) | What Phase 50 left for later: round 6 of the DCL probe; SPAWN from a subprocess; Ctrl/Y in a subprocess's procedures; the other processes running while the prompt waits for a line; the known differences from VMS: `@`, TYPE, and DELETE of a missing file, `/OUTPUT=.LOG`, F$CONTEXT, F$DEVICE, F$FILE_ATTRIBUTES, F$IDENTIFIER, STOP/IMAGE and /[NO]EXIT, DIRECTORY's layouts, and DUMP — done 2026-10-12 (F$CSID, F$GETQUI, and F$LICENSE left out by choice) |
| 52 | [PHASE-52 - console package split](PHASE-52%20-%20console%20package%20split.md) | Splitting `internal/console` by subject: the grammar engine to `internal/dcl`, help files to `internal/help`, the shim table and the process side of the XFC bridge to `internal/corevms`, the emulated machine to `internal/machine`, the utility commands to `internal/dclcmd`, the DCL interpreter (a `Shell` per process) to `internal/dclshell`; `internal/console` left as the front end. No change in behavior — done (2026-10-12) |
| 53 | [PHASE-53 - RTL LIB support](PHASE-53%20-%20RTL%20LIB%20support.md) | The LIB$ program's plan: every LIBRTL routine sorted into Phases 53–61 or left out; groundwork (room for every stub, string descriptors of every class, argument and status conventions, a routine govax lacks); the VAX instruction routines (bit fields, ADDX/SUBX/EMUL/EDIV, EMOD and POLY, the interlocked queues, the character-string instructions, CALLG, CRC), checked against VMS by the `testdata/lib53` probe — done (2026-10-12) |
| 54 | [PHASE-54 - LIB strings and conversion](PHASE-54%20-%20LIB%20strings%20and%20conversion.md) | Dynamic strings, SCOPY, ANALYZE_SDESC, JSB entry points (XFC$JSBSHIM) and the LIB$AB_ data tables, LEN/CHAR/ICHAR/INDEX, EBCDIC translation, CVT_DTB/HTB/OTB, LOOKUP_KEY and `$LIB_KEY_TABLE`, the locale routines, and LIBRTL2's CVT_DX_DX; every LIBRTL and LIBRTL2 entry resolves; the `testdata/lib54` program, ready for a VMS run — done (2026-10-12) |
| 55 | [PHASE-55 - LIB service jackets and resources](PHASE-55%20-%20LIB%20service%20jackets%20and%20resources.md) | LIB$SYS_FAO and the other service jackets, LIB$GETJPI/GETDVI/GETSYI (and the item text forms shared with DCL), event flag and LUN allocation, the timer routines, AST_IN_PROG, ASN_WTH_MBX, WAIT, GET_USERS_LANGUAGE, the 7.x protection-text routines and GET_ACCNAM; checked against VMS 7.1 by `testdata/lib55` — done (2026-10-13) |
| 56 | [PHASE-56 - LIB date and time](PHASE-56%20-%20LIB%20date%20and%20time.md) | Time arithmetic and conversion, DATE_TIME/DAY/DAY_OF_WEEK, and the formatting routines with their logical names (the predefined formats and the system's default names built in); checked against VMS 7.1 by `testdata/lib56` — done (2026-10-13) |
| 57 | [PHASE-57 - LIB CLI access](PHASE-57%20-%20LIB%20CLI%20access.md) | Symbols and logical names from a program, GET_COMMAND, DO_COMMAND and RUN_PROGRAM, the common area, control keys, ATTACH (and DCL's ATTACH) and PAUSE, through a `corevms.CLI` each process's DCL implements; checked against VMS 7.1 by `testdata/lib57` — done (2026-10-13) |
| 58 | [PHASE-58 - LIB callbacks and files](PHASE-58%20-%20LIB%20callbacks%20and%20files.md) | Calling the program's routines from a Go-implemented LIB$ routine (a goroutine handoff, `corevms/callback.go`); FIND_FILE, FILE_SCAN, DELETE_FILE, RENAME_FILE, FID_TO_NAME, TRIM_FILESPEC; checked against VMS 7.1 by `testdata/lib58` — done (2026-10-14) |
| 59 | [PHASE-59 - LIB VM zones](PHASE-59%20-%20LIB%20VM%20zones.md) | The memory manager as the manual describes it: a page pool and zones (`internal/vmheap`) with their algorithms, user zones and page routines, statistics, FIND/SHOW/VERIFY_VM_ZONE; GET_VM/FREE_VM redone; the C library's VM routines; checked against VMS 7.1 by `testdata/lib59` — done (2026-10-14) |
| 60 | [PHASE-60 - LIB trees and TPARSE](PHASE-60%20-%20LIB%20trees%20and%20TPARSE.md) | Balanced binary trees and LIB$TPARSE with its state-table macros in govax's STARLET — closed 2026-12-09: TPARSE done in Phase 80, the trees moved to Phase 158 |
| 61 | [PHASE-61 - LIB conditions and images](PHASE-61%20-%20LIB%20conditions%20and%20images.md) | SIG_TO_STOP, FIXUP_FLT, overflow and underflow enabling, DECODE_FAULT, SIM_TRAP, FIND_IMAGE_SYMBOL, LIB$INITIALIZE, and a review of the existing condition routines — closed 2026-12-09: most done in Phases 83 and 113, the rest moved to Phase 158 |
| 62 | [PHASE-62 - VMS paging](PHASE-62%20-%20VMS%20paging.md) | The paging program's plan (Phases 62–67; reviewed 2026-10-15): working sets, the free and modified page lists, a page file and modified page writer, PGFLQUOTA, `vax.sysgen.*` settings named for SYSGEN's parameters, sections and image activation on the pager; its groundwork: the settings and VMINIT/[NO]PAGING, `internal/paging`'s PFN database and lists, the transition and page file PTE forms, `vm`'s frame allocator, every frame claimed with its owner and backing store, and SHOW MEMORY's and SHOW PAGE's reports of them; nothing evicted yet — done (2026-10-15) |
| 63 | [PHASE-63 - working sets](PHASE-63%20-%20working%20sets.md) | Working sets with VMS's limits and modified FIFO, soft faults from the free and modified lists, real `$ADJWSL`/`$PURGWS`/`$LKWSET`/`$LCKPAG`, the modified page writer for private file sections, the reclaimer, per-process fault accounting (PPGCNT, GPGCNT, WSPEAK), DCL's SET and SHOW WORKING_SET, image rundown deleting P0; checked against VMS 7.1 by `testdata/pg63` — done (2026-10-16) |
| 64 | [PHASE-64 - page file](PHASE-64%20-%20page%20file.md) | `PAGEFILE.SYS` (volume or host, installed at startup), the modified page writer's clusters to the page file and section files, hard faults from the page file, PGFLQUOTA charged at creation and SS$_EXQUOTA, image exit deleting the image's P1 pages, SHOW MEMORY's page file section and /FILES, the page file's `$GETSYI`/`$GETJPI` items, paging statistics in `--stats`; checked against VMS 7.1 by `testdata/pg64` — done (2026-10-18) |
| 65 | [PHASE-65 - sections and paging](PHASE-65%20-%20sections%20and%20paging.md) | Private and global sections under the pager: global page states and share counts, page-file global sections as demand-zero pages, global CRF, read clustering — done 2026-10-18 (checked against VMS 7.1 by `testdata/pg65`) |
| 66 | [PHASE-66 - mapped image activation](PHASE-66%20-%20mapped%20image%20activation.md) | Image activation by mapping ISDs onto the image file (pages faulted in), for RUN, `$CREPRC`, subprocesses, and shareable images; the change-protection list; image reset deleting the image's sections and letting its file go; PROBE without paging in; JPI$_IMAGNAME — done 2026-10-19 (checked against VMS 7.1 by `testdata/pg66`) |
| 67 | [PHASE-67 - address space under paging](PHASE-67%20-%20address%20space%20under%20paging.md) | Created address space (length registers that grow and shrink, FREP0VA/FREP1VA/FREPTECNT/VIRTPEAK, ACCVIO's reason mask, the user stack created at activation and expanded automatically), one table area per process backed on demand (`vax.sysgen.virtualpagecnt`), the S0 pool backed on demand, PGFLQUOTA at creation only, VMINIT's sizes with paging on — done 2026-10-19 (checked against VMS 7.1 by `testdata/pg67`); the paging program is complete |
| 68 | [PHASE-68 - link shareable images](PHASE-68%20-%20link%20shareable%20images.md) | LINK/SHAREABLE (transfer vectors and MACRO's `.TRANSFER`, universal symbols, GSMATCH, the GST, a shareable image's fixups, based images), all of VAX LINK's options (clusters, COLLECT, PSECT_ATTR, ...), programs linked against govax-made shareable images, finding a shareable image by logical name and `SYS$SHARE:`, the GSMATCH check at activation, shareable image libraries and LNK$LIBRARY — done 2026-10-20 (checked against VMS 7.1 by `testdata/link68`, and VMS ran govax's images in its second round) |
| 69 | [PHASE-69 - backup save sets](PHASE-69%20-%20backup%20save%20sets.md) | BACKUP save sets: the format (reverse-engineered from VMS 7.1 output, with the public readers' names), BACKUP/LIST, restoring files with their attributes and VMS's qualifiers, /COMPARE, and saving, from and to volume or host save sets; COPY to a host name fixed — done 2026-10-20 (checked against VMS 7.1 by `testdata/backup69`, and VMS read govax's save sets in its second round) |
| 70 | [PHASE-70 - traceback](PHASE-70%20-%20traceback.md) | The traceback facility's symbolic stack dump (`%TRACE-x-TRACEBACK`) for an unhandled warning, error, or severe condition in an image linked with traceback; the "Improperly handled condition" dump for one linked /NOTRACEBACK; the condition search's order (the image startup's frame, the catch-all) and the bugs the probe's dry run found — done 2026-10-21 (checked against VMS 7.1 by `testdata/tb70`, two rounds) |
| 71 | [PHASE-71 - process-permanent files](PHASE-71%20-%20process-permanent%20files.md) | VMS's process-permanent files: the ESC/IFI equivalence strings, one RMS table of files that outlive images (the four LOGINOUT opens, a procedure's input and `/OUTPUT` file, DCL's OPEN files, a subprocess's), and RMS's indirect access, in place of the TTA0:, output-file, and input-redirection special cases — done 2026-10-21 (checked against VMS 7.1 by `testdata/ppf71`) |
| 72 | [PHASE-72 - legacy images](PHASE-72%20-%20legacy%20images.md) | Images linked by VMS V1's linker (format 02.01; DUNGEON.EXE): their header blocks, the image startup stub, the old system service vector in S0, and global section ISDs naming a shareable image (VMSRTL), then FORRTL's I/O, OTS$'s conversions, and the debugger on FORTRAN images, so both versions of the game play at the terminal as on VMS 7.1 — done 2026-10-24 (probes `testdata/legacy72`, `testdata/ots72`) |
| 73 | [PHASE-73 - trace trap](PHASE-73%20-%20trace%20trap.md) | The VAX trace fault (`PSL<T>` and `<TP>`, the architecture's rules for faults, traps, CALL/RET, REI, and CHMx), SS$_TBIT signaled to a program's handlers so a program can trace itself, and the debugger beside a traced program as VMS 7.1's is; then the debugger's `DBG$INPUT`, SET LOG, and SET OUTPUT, and Phase 72's FORRTL study run on govax — done 2026-10-25 (checked against VMS 7.1 by `testdata/trace73`, two rounds, and `testdata/ots72`'s study) |
| 74 | [PHASE-74 - FORTRAN plan](PHASE-74%20-%20FORTRAN%20plan.md) | The FORTRAN program's plan (Phases 74–86; reviewed 2026-10-29): an embedded compiler writing annotated MACRO-32, FTNRTL.EXE written in MACRO and built by govax's own MACRO and LINK, MTHRTL emulated in Go as general RTL support; its groundwork: the FORTRAN command, source forms and diagnostics, FTNRTL's build and its place in RUN and LINK — done 2026-10-29 |
| 75 | [PHASE-75 - FORTRAN first light](PHASE-75%20-%20FORTRAN%20first%20light.md) | Every compiler pass for a small subset (lexer, parser, semantic analysis, IR, code generator), list-directed PRINT in FTNRTL, and the end-to-end test harness — done 2026-10-30 |
| 76 | [PHASE-76 - FORTRAN front end](PHASE-76%20-%20FORTRAN%20front%20end.md) | Every statement parsed; declarations and storage: types, IMPLICIT, PARAMETER, arrays, COMMON, EQUIVALENCE, DATA, SAVE, BLOCK DATA — done 2026-10-30 |
| 77 | [PHASE-77 - MTHRTL](PHASE-77%20-%20MTHRTL.md) | VMS's mathematics library emulated in Go for any program: MTH$ routines in F, D, G, and H, complex functions, OTS$ powers and complex division, JSB entries, conditions — done 2026-10-30, checked against VMS 7.1 by `testdata/mth77` |
| 78 | [PHASE-78 - FORTRAN expressions and types](PHASE-78%20-%20FORTRAN%20expressions%20and%20types.md) | Every type and length, conversions, CHARACTER and substrings, COMPLEX, exponentiation, the intrinsic functions (in line, by MTHRTL, and passed as arguments), each type's list-directed output — done 2026-10-31 |
| 79 | [PHASE-79 - FORTRAN control flow and subprograms](PHASE-79%20-%20FORTRAN%20control%20flow%20and%20subprograms.md) | Every GO TO, IF, and DO form; functions of every type, ENTRY, statement functions, alternate returns, adjustable arrays, passed-length characters, procedure arguments, %VAL/%REF/%DESCR/%LOC — done 2026-10-31 |
| 80 | [PHASE-80 - FORTRAN formatted IO](PHASE-80%20-%20FORTRAN%20formatted%20IO.md) | FORMAT and every edit descriptor, run-time formats, list-directed input, internal files, NAMELIST, ENCODE/DECODE, the terminal statements, ERR/END/IOSTAT and the FOR messages, ERRSNS; with LIB$TPARSE and `$FILESCAN` — done 2026-10-31 (held to VMS's FORRTL by `testdata/for80` and `testdata/nml80`, and to VMS 7.1 by `testdata/tpa80`) |
| 81 | [PHASE-81 - FORTRAN files](PHASE-81%20-%20FORTRAN%20files.md) | OPEN, CLOSE, INQUIRE, REWIND, BACKSPACE, ENDFILE, unformatted and direct access, DEFINE FILE and FIND, relative files with REWRITE, DELETE, and UNLOCK, USEROPEN, and the RMS (and ods2) additions they need — done 2026-11-01 (held to VMS's FORRTL and VMS 7.1's RMS by `testdata/for81`, three rounds) |
| 82 | [PHASE-82 - FORTRAN DEC extensions](PHASE-82%20-%20FORTRAN%20DEC%20extensions.md) | STRUCTURE, RECORD, UNION, MAP; typeless and Hollerith constants; VOLATILE, AUTOMATIC, STATIC; CDEC$ directives; `/ALIGN` — done 2026-11-01 |
| 83 | [PHASE-83 - FORTRAN and VMS](PHASE-83%20-%20FORTRAN%20and%20VMS.md) | INCLUDE of text library modules and govax's definitions from vmsdef; calling system services and RTL routines; handlers, ASTs, and exit handlers in FORTRAN; the system subroutines; STR$ — done 2026-11-01 |
| 84 | [PHASE-84 - FORTRAN optimizer](PHASE-84%20-%20FORTRAN%20optimizer.md) | `/OPTIMIZE`: folding, dead code, common subexpressions, loop invariants, strength reduction, register allocation, VAX loop instructions, a peephole pass — done 2026-11-02 |
| 85 | [PHASE-85 - FORTRAN compiler usability](PHASE-85%20-%20FORTRAN%20compiler%20usability.md) | Listings, cross references, `/CHECK`, `/WARNINGS`, `/STANDARD`, `/DEBUG`, `/OBJECT`, and the debugger on FORTRAN programs — done 2026-11-02 |
| 86 | [PHASE-86 - FORTRAN milestone](PHASE-86%20-%20FORTRAN%20milestone.md) | DUNGEON V3.2A compiled and run in every mode (local only), the VMS round (`testdata/ftn86`), the manual's chapter, the internals tour, the follow-up list — done 2026-11-03 |
| 87 | [PHASE-87 - system volume](PHASE-87%20-%20system%20volume.md) | A system volume govax always mounts, made from its built-in files: STARTUP.COM (was vax.init), the grammars and help, SYS$LIBRARY's and SYS$SHARE's files, FTNRTL's and the kernel's sources with build procedures, the page file; refreshed on upgrade; next-free unit numbers — planned 2026-11-03, the plan reviewed and accepted the same day; done 2026-11-03 |
| 88 | [PHASE-88 - keyed index files](PHASE-88%20-%20keyed%20index%20files.md) | RMS's indexed organization (XABKEY, Prolog 3 files as VMS's, keyed access, alternate keys, compression, areas) and FORTRAN's keyed statements through FTNRTL — planned 2026-11-03, the survey accepted the same day; done 2026-11-04 |
| 89 | [PHASE-89 - reentrant FORTRAN](PHASE-89%20-%20reentrant%20FORTRAN.md) | FORTRAN's RECURSIVE, RESULT, and `/RECURSIVE`: each activation's storage in its frame, reentrant under ASTs and handlers; FTNRTL's format cache; the debugger's SET SCOPE — planned 2026-11-04, the survey accepted the same day; done 2026-11-05 |
| 90 | [PHASE-90 - VMS help](PHASE-90%20-%20VMS%20help.md) | HELP as VMS's: help libraries (HELPLIB.HLB, DBG$HELP.HLB) built from VMS-format modules, LIBRARY/HELP, prompting and navigation, HLP$LIBRARY, the LBR$ routines that read and write libraries, and govax's help rewritten — planned 2026-11-07, the survey accepted the same day; done 2026-11-08 |
| 91 | [PHASE-91 - concealed logical names](PHASE-91%20-%20concealed%20logical%20names.md) | Concealed logical names and rooted directories (`DEV:[ROOT.]`), RMS's two name processors made one, and the system names on the root `_DUA0:[SYSTEM.]` — planned 2026-11-09, the plan accepted the same day; done 2026-11-09 |
| 92 | [PHASE-92 - documentation](PHASE-92%20-%20documentation.md) | Standalone guides to govax's internals, a document per part: Part A is `VAX-VMS-INTERNALS.md`, how govax is a VAX and how it gives a program VMS — planned and done 2026-11-11 |
| 93 | [PHASE-93 - file protection](PHASE-93%20-%20file%20protection.md) | VMS file protection: owners, protection codes, and ACLs checked on every access by the process's identity, new files' profiles by VMS's inheritance rules, SET SECURITY and its relatives, the process default protection, and `$PROTECTION`/`$UIC` grammar types; a precursor to identities other than SYSTEM, with ACLs and the security services — planned 2026-11-14, the plan accepted the same day; done 2026-11-15, with the VMS round |
| 94 | [PHASE-94 - privileges](PHASE-94%20-%20privileges.md) | Every operation VMS guards with a privilege guarded by the same privilege, through one table-driven gate (`corevms/privrules.go`) traced by SET DEBUG PRIVILEGES; logical name tables' protection; DCL's commands, the terminal driver, and seeing other processes by VMS's rules; SET PROCESS, SET TERMINAL, and INSTALL with installed images' privileges; a precursor to identities other than SYSTEM — planned 2026-11-15, the plan accepted the same day; done 2026-11-15 |
| 95 | [PHASE-95 - authentication](PHASE-95%20-%20authentication.md) | User accounts: the authorization file (JSON, `vax.authorization.file`), `--user`, AUTHORIZE as a DCL verb with VMS's grammar, SYS$LOGIN and the login procedures (SYLOGIN.COM, LOGIN.COM), the system volume's owners and protections, and SYS$MANAGER:ADDUSER.COM — planned 2026-11-15, the plan accepted the same day; done 2026-11-16 |
| 96 | [PHASE-96 - RAM disk](PHASE-96%20-%20RAM%20disk.md) | RAM disks: ODS-2 volumes in govax's own memory, DECram's MDcu names, through ods2's `MemoryImage`; DEFINE/DEVICE MDA, MOUNT with a label, contents kept until govax ends, a limit on their total (`vax.ramdisk.limit`), and a scratch volume (MDA0:, SYS$SCRATCH) made by the startup and login procedures govax supplies — planned 2026-11-16, the plan accepted the same day; done 2026-11-16 |
| 97 | [PHASE-97 - host file access](PHASE-97%20-%20host%20file%20access.md) | Host file access: `vax.host.sysprv`, when true, lets only a process with SYSPRV reach host files (a host path, a bare name on the host, `/HOST`, and the paths that don't go through `rms.Session.Locate`), through one privilege rule — planned 2026-11-16, the plan accepted the same day; done 2026-11-16 |
| 98 | [PHASE-98 - batch queues](PHASE-98%20-%20batch%20queues.md) | Batch queues: a queue manager in Go over a JSON queue database (`vax.queue.file`), batch queues with VMS's protection, SUBMIT and the job commands, batch jobs as detached processes logged in to their accounts, `$SNDJBC`, `$GETQUI`, and `F$GETQUI`, and jobs restarted after a session ends — planned 2026-11-16, the plan accepted the same day; done 2026-11-16 |
| 99 | [PHASE-99 - Fortran 90](PHASE-99%20-%20Fortran%2090.md) | The Fortran 90 program's plan (Phases 99–111): Fortran 90 joined to VAX FORTRAN in one compiler, `/F90` settling the few texts the two read differently, NCA descriptors for run-time arrays, module files of our own; its groundwork: `/F90` and `/SOURCE_FORM`, free source form, Fortran 90's lexical items, the new statements recognized, named END statements, the Fortran 90 corpus — planned 2026-11-17, the plan accepted the same day; done 2026-11-17 |
| 100 | [PHASE-100 - Fortran 90 declarations and kinds](PHASE-100%20-%20Fortran%2090%20declarations%20and%20kinds.md) | `::` declarations, attributes, initialization, KIND= and LEN=, kinds on constants, the kind and numeric inquiry intrinsics; sema's scope chain; INTEGER(1) and COMPLEX(16) as new types; KIND= on the conversions and keyword arguments to intrinsics — planned 2026-11-17; done 2026-11-17 |
| 101 | [PHASE-101 - Fortran 90 control constructs](PHASE-101%20-%20Fortran%2090%20control%20constructs.md) | SELECT CASE (a CASEL table, a binary search, or a chain), DO with no control, EXIT, CYCLE, construct names; jumps to END IF by Fortran 90's rule — planned 2026-11-17; done 2026-11-17 |
| 102 | [PHASE-102 - Fortran 90 array expressions](PHASE-102%20-%20Fortran%2090%20array%20expressions.md) | Sections, vector subscripts, whole-array expressions by a scalarizer, overlap and temporaries, array constructors, WHERE, elemental intrinsics on arrays, reductions and inquiries — planned 2026-11-17; done 2026-11-17 |
| 103 | [PHASE-103 - Fortran 90 procedures and interfaces](PHASE-103%20-%20Fortran%2090%20procedures%20and%20interfaces.md) | Internal procedures and host association, interface blocks, explicit interfaces, keyword and optional arguments, INTENT, generic names, defined operators and assignment — planned 2026-11-17; done 2026-11-18 |
| 104 | [PHASE-104 - Fortran 90 dynamic arrays](PHASE-104%20-%20Fortran%2090%20dynamic%20arrays.md) | NCA descriptors, assumed-shape dummies, copy-in/out, automatic arrays, ALLOCATABLE, ALLOCATE, DEALLOCATE, array-valued functions, the transformational intrinsics — planned 2026-11-17; done 2026-11-18 |
| 105 | [PHASE-105 - Fortran 90 derived types](PHASE-105%20-%20Fortran%2090%20derived%20types.md) | TYPE definitions on STRUCTURE's model, `%`, constructors, SEQUENCE, assignment, arguments and results, COMMON, I/O and NAMELIST of derived types — planned 2026-11-17; done 2026-11-18 |
| 106 | [PHASE-106 - Fortran 90 modules](PHASE-106%20-%20Fortran%2090%20modules.md) | MODULE and USE, PUBLIC and PRIVATE, module data and procedures, module files, separate compilation — planned 2026-11-17; done 2026-11-19 |
| 107 | [PHASE-107 - Fortran 90 pointers](PHASE-107%20-%20Fortran%2090%20pointers.md) | POINTER, TARGET, `=>`, NULLIFY, ASSOCIATED, array pointers and pointers to sections, pointer components, the optimizer's aliasing rules — planned 2026-11-17; done 2026-11-19 |
| 108 | [PHASE-108 - Fortran 90 intrinsic procedures](PHASE-108%20-%20Fortran%2090%20intrinsic%20procedures.md) | The rest of Fortran 90's intrinsics: character, numeric, the model, bits, TRANSFER, date and time, random numbers — planned 2026-11-17; done 2026-11-19 |
| 109 | [PHASE-109 - Fortran 90 IO](PHASE-109%20-%20Fortran%2090%20IO.md) | Nonadvancing I/O, OPEN's and INQUIRE's new specifiers, B, EN, ES, and G for every type, Fortran 90's NAMELIST form, items by descriptor — planned 2026-11-17; done 2026-11-20 |
| 110 | [PHASE-110 - Fortran 90 compiler usability](PHASE-110%20-%20Fortran%2090%20compiler%20usability.md) | `/STANDARD=F90` and the obsolescent features, warnings, listings and cross references by scope, `/CHECK` on shapes and pointers, `/DEBUG` and the debugger on Fortran 90's data, traceback lines, stepped addresses and fused nests — planned 2026-11-17; done 2026-11-20 |
| 111 | [PHASE-111 - Fortran 90 milestone](PHASE-111%20-%20Fortran%2090%20milestone.md) | fcalc, a scientific calculator of 11,000 lines, as the Fortran 90 milestone: every mode, gfortran's witness, the VMS round (fcalc and the whole corpus on VMS 7.1), shipped as SYS$SYSTEM:FCALC.EXE with HELP FCALC; the manual's 14.13 and Appendix E and FORTRAN-INTERNALS.md finished — planned 2026-11-17; done 2026-11-22 |
| 112 | [PHASE-112 - Fortran 95](PHASE-112%20-%20Fortran%2095.md) | Fortran 95's additions under `/F90`: FORALL, PURE and ELEMENTAL, `NULL()` and default initialization, nested WHERE, the intrinsic changes, CPU_TIME, zero widths, zero-sized arrays, `/STANDARD=F90` widened — planned 2026-11-22, split from the errata at its survey's review; done 2026-11-23 |
| 113 | [PHASE-113 - Fortran errata](PHASE-113%20-%20Fortran%20errata.md) | The errata of both Fortran programs and their tools: the survey's whole to-do list (Part A, done 2026-11-22) and what the author chose done (Part B), with a VMS probe round — planned 2026-11-22; done 2026-11-25 |
| 114 | [PHASE-114 - FORTRAN CONVERT](PHASE-114%20-%20FORTRAN%20CONVERT.md) | OPEN's `CONVERT=` other than NATIVE in FTNRTL, through LIBRTL's `CVT$CONVERT_FLOAT`, held to VMS's FORRTL and run on VMS 7.1 — planned 2026-11-22; done 2026-11-29 |
| 115 | [PHASE-115 - Fortran 90 NOTIMPLs](PHASE-115%20-%20Fortran%2090%20NOTIMPLs.md) | The compiler's remaining NOTIMPLs, compiled or refused with a reason — planned 2026-11-23 |
| 116 | [PHASE-116 - DIFFERENCES](PHASE-116%20-%20DIFFERENCES.md) | DCL's DIFFERENCES: VMS's matching rule, listing forms, and statuses, held to a VMS 7.1 probe — planned 2026-11-25; done 2026-11-25 |
| 117 | [PHASE-117 - SUMSLP](PHASE-117%20-%20SUMSLP.md) | SUMSLP, VMS's batch editor, as EDIT/SUM (and EDIT/SLP): SLP scripts like DIFFERENCES/SLP's merged and applied to a file, and MACRO/UPDATE, held to a VMS 7.1 probe — planned 2026-11-25; done 2026-11-25 |
| 118 | [PHASE-118 - Windows terminal](PHASE-118%20-%20Windows%20terminal.md) | The terminal on Windows: echo, line editing, and the VMS keys at a Windows console; the pump never holding a console read across a mode change; github.com/ergochat/readline in place of chzyer's; the prompt histories optionally on the account's volume — planned 2026-11-29; done 2026-11-29 |
| 119 | [PHASE-119 - PLI support](PHASE-119%20-%20PLI%20support.md) | The PL/I program's plan (Phases 119–137): VAX-11 PL/I compiled to annotated MACRO-32, GOVAX$PLIRTL.EXE written in MACRO and built by govax's own MACRO and LINK, `internal/macgen` shared with FORTRAN; its groundwork: the PLI command, source text and `%INCLUDE`, GOVAX$PLIRTL's pipeline and the locator's built-in images, `tools/testtimes` — planned 2026-11-29 and accepted by the author; done 2026-11-30 (the PLI command and the compiler's skeleton, the source pass, GOVAX$PLIRTL's pipeline and the built-in images, `tools/testtimes`; its "Where things stand" is the follow-up list) |
| 120 | [PHASE-120 - PLI first light](PHASE-120%20-%20PLI%20first%20light.md) | Every pass for a small subset: a main procedure, FIXED BINARY and CHARACTER, IF, DO, PUT LIST; `internal/macgen`; the corpus `testdata/pli` — planned 2026-11-29; done 2026-11-30 (its "Where things stand" is the follow-up list) |
| 121 | [PHASE-121 - PLI front end](PHASE-121%20-%20PLI%20front%20end.md) | Every statement parsed; blocks and scope, the declaration rules, attribute sets, arrays, structures, LIKE, INITIAL, `%REPLACE`; storage layout of every class — planned 2026-11-29; done 2026-11-30 (its "Where things stand" is the follow-up list) |
| 122 | [PHASE-122 - PLI preprocessor](PHASE-122%20-%20PLI%20preprocessor.md) | The compile-time facilities: `%DECLARE`, `%IF`, `%DO`, `%GOTO`, `%PROCEDURE`, replacement, `%INCLUDE` of text modules, diagnostics, listing controls, `/VARIANT` — planned 2026-11-29; done 2026-11-30 (its "Where things stand" is the follow-up list) |
| 123 | [PHASE-123 - PLI arithmetic](PHASE-123%20-%20PLI%20arithmetic.md) | FIXED BINARY with scale, FIXED DECIMAL on the packed instructions, FLOAT in every format, derived precision and scale, the arithmetic and mathematical built-ins — planned 2026-11-29; done 2026-11-30 (its "Where things stand" is the follow-up list) |
| 124 | [PHASE-124 - PLI strings bits and pictures](PHASE-124%20-%20PLI%20strings%20bits%20and%20pictures.md) | CHARACTER and VARYING, BIT strings, PICTURE through EDITPC, conversions between strings and numbers, the string built-ins and pseudovariables — planned 2026-11-29; done 2026-11-30 (its "Where things stand" is the follow-up list) |
| 125 | [PHASE-125 - PLI control flow and procedures](PHASE-125%20-%20PLI%20control%20flow%20and%20procedures.md) | Every DO form, SELECT, LEAVE, GOTO and label values, BEGIN blocks, internal procedures and static links, recursion, arguments, RETURNS, ENTRY, non-PL/I calls — planned 2026-11-29; done 2026-12-01 (its "Where things stand" is the follow-up list) |
| 126 | [PHASE-126 - PLI storage classes and based data](PHASE-126%20-%20PLI%20storage%20classes%20and%20based%20data.md) | BASED and POINTER, ALLOCATE and FREE, AREA and OFFSET, CONTROLLED, DEFINED, REFER, UNION, EXTERNAL, GLOBALDEF and GLOBALREF — planned 2026-11-29; done 2026-12-01 (its "Where things stand" is the follow-up list) |
| 127 | [PHASE-127 - PLI conditions](PHASE-127%20-%20PLI%20conditions.md) | ON, REVERT, SIGNAL, every condition, ON-units through GOVAX$PLIRTL's handler, non-local GOTO, ONCODE, the main procedure's default handling; the PLIMSG probe — planned 2026-11-29; done 2026-12-01 (its "Where things stand" is the follow-up list) |
| 128 | [PHASE-128 - PLI stream IO](PHASE-128%20-%20PLI%20stream%20IO.md) | Files, OPEN and CLOSE, GET and PUT LIST and EDIT, every format item, print files, STRING, ENDFILE and UNDEFINEDFILE — planned 2026-11-29; done 2026-12-01 (its "Where things stand" is the follow-up list) |
| 129 | [PHASE-129 - PLI record IO and files](PHASE-129%20-%20PLI%20record%20IO%20and%20files.md) | READ, WRITE, REWRITE, DELETE on sequential, relative, and indexed files, the ENVIRONMENT options, the file-handling built-in subroutines, KEY, sharing — planned 2026-11-29; done 2026-12-01 (its "Where things stand" is the follow-up list) |
| 130 | [PHASE-130 - PLI and VMS](PHASE-130%20-%20PLI%20and%20VMS.md) | govax's definition modules, services and RTL routines, global symbols, handlers and ASTs, interoperation with FORTRAN and MACRO, and parameters with `*` extents — planned 2026-11-29; done 2026-12-01, its AST probe run on the simh VAX in Phase 135 (its "Where things stand" is the follow-up list) |
| 131 | [PHASE-131 - PLI optimizer](PHASE-131%20-%20PLI%20optimizer.md) | `/OPTIMIZE` for PL/I's IR — done 2026-12-01 |
| 132 | [PHASE-132 - PLI compiler usability](PHASE-132%20-%20PLI%20compiler%20usability.md) | Listings, the map, cross references, `/CHECK`, `/WARNINGS`, `/MACHINE_CODE`, `/OBJECT`, `/DEBUG` and the debugger on PL/I, traceback by PL/I line — planned 2026-11-29; done 2026-12-01 (its "Where things stand" is the follow-up list) |
| 133 | [PHASE-133 - PLI milestone](PHASE-133%20-%20PLI%20milestone.md) | PCALC, fcalc rewritten in PL/I, held to fcalc's scripts and shipped — planned 2026-11-29; done 2026-12-01 (its "Where things stand" is the follow-up list) |
| 134 | [PHASE-134 - PLI GET and PUT DATA](PHASE-134%20-%20PLI%20GET%20and%20PUT%20DATA.md) | Data-directed stream I/O, GET DATA and PUT DATA, taken from IBM's PL/I as a govax extension to VAX-11 PL/I: the NAME condition (VMS's `PLI$_NAME`), DATAFIELD, the default data list — planned 2026-12-01, its survey written and accepted by the author the same day (no message at each use; PLI-MANUAL.md lists govax's extensions); done 2026-12-02 (its "Where things stand" is the follow-up list) |
| 135 | [PHASE-135 - Errata](PHASE-135%20-%20Errata.md) | The PL/I program's errata: every NOTIMPL and deferred item of Phases 119–134, the probes still to run on the simh VAX, what PCALC wrote around, and the extensions to VAX-11 PL/I chosen from IBM's PL/I (COMPLEX among the candidates) — planned 2026-12-02, its survey reviewed by the author the same day; GOVAX$PLIRTL renamed PLIGRTL (subtask 2); done 2026-12-02 (PLI-INTERNALS.md's 19.13 is the follow-up list) |
| 136 | [PHASE-136 - PLI COMPLEX](PHASE-136%20-%20PLI%20COMPLEX.md) | COMPLEX data from IBM's PL/I, a govax extension: FLOAT and FIXED, F, D, G, and H, the built-ins and pseudovariables, MTHRTL's and OTS$'s complex routines (the run-time library's own for H), the C format item — planned 2026-12-02, split from the errata at its review; done 2026-12-02 (PLI-INTERNALS.md's 20.6 and the phase doc's "Where things stand" are the follow-up list) |
| 137 | [PHASE-137 - PLI close-out](PHASE-137%20-%20PLI%20close-out.md) | The VMS round (PLIGRTL and the corpus built by VMS's MACRO and LINK), PLI-MANUAL.md and PLI-INTERNALS.md finished — planned 2026-11-29 as Phase 134, renumbered 135 on 2026-12-01, and 136 then 137 on 2026-12-02; done 2026-12-03 after three rounds on the simh VAX (its "Where things stand" is the follow-up list) |
| 138 | [PHASE-138 - FORTRAN object by default](PHASE-138%20-%20FORTRAN%20object%20by%20default.md) | FORTRAN writes the object by default, its MACRO assembled in memory as PLI's is; the `.MAR` file with `/MACRO` or `/DEBUG` — planned and done 2026-12-02 |
| 139 | [PHASE-139 - file selection qualifiers](PHASE-139%20-%20file%20selection%20qualifiers.md) | The file selection qualifiers (`/BACKUP`, `/BEFORE`, `/BY_OWNER`, `/CREATED`, `/EXCLUDE`, `/EXPIRED`, `/MODIFIED`, `/SINCE`) on every file command that takes them on VMS, through one selection in RMS that BACKUP and SET SECURITY share, held to VMS 7.1 by a probe; with SEARCH, SET DIRECTORY, and APPEND, and `/CONFIRM` — planned and done 2026-12-03 |
| 140 | [PHASE-140 - process accounting](PHASE-140%20-%20process%20accounting.md) | A process's CPU time is the time the machine ran it, read from a busy-time meter (instructions on the quantum clock, the host's time in a run on the hardware clock); the rest is a null process's, in slot 0; the hardware clock is the interactive console's default — planned and done 2026-12-03 |
| 141 | [PHASE-141 - multiuser](PHASE-141%20-%20multiuser.md) | Multiuser govax (`--multiuser <port>`): the survey, the decisions (SSH, a system loop, the console as a session on `OPA0:`, terminals as objects, govax's own line editing), and the program's phases, 141 and 143 to 151; this phase's own work is terminals as objects (a Terminal per device, on a `Line`; reads, holders, names, and interrupt keys per terminal) — planned and reviewed 2026-12-03; done 2026-12-05 |
| 142 | [PHASE-142 - DCL API support](PHASE-142%20-%20DCL%20API%20support.md) | A program's use of DCL's parser: the CLI$ routines (CLI$PRESENT, CLI$GET_VALUE, CLI$DCL_PARSE, CLI$DISPATCH), verbs that run images (`/image=`), SET COMMAND and `.CLD` files read into govax's grammar model, SET COMMAND/OBJECT tables, and the grammar's `/ID` values removed (now refused); the `.dcl` dialect takes the CLD features that fit govax — planned and reviewed 2026-12-03; done 2026-12-03 |
| 143 | [PHASE-143 - terminal line editing](PHASE-143%20-%20terminal%20line%20editing.md) | The terminal driver's line editing: `internal/ttline`, the active read, the output queue and flow control, SET TERMINAL obeyed, RECALL, tested on virtual lines — part of the multiuser program ([Phase 141](PHASE-141%20-%20multiuser.md)); planned 2026-12-05; survey done and reviewed 2026-12-05; done 2026-12-05 |
| 144 | [PHASE-144 - interactive processes](PHASE-144%20-%20interactive%20processes.md) | Interactive processes: a login on a terminal by the job controller, the login procedures, limits, logout, hang-up, SHOW USERS, and the multiuser test harness — part of the multiuser program ([Phase 141](PHASE-141%20-%20multiuser.md)); planned 2026-12-05; survey done and reviewed 2026-12-05; done 2026-12-05 |
| 145 | [PHASE-145 - the system loop](PHASE-145%20-%20the%20system%20loop.md) | The system loop: process 1 as `JOB_CONTROL`, the console as a session on `OPA0:`, wake-ups, `--multiuser` and its keys, shutdown; no listener yet — part of the multiuser program ([Phase 141](PHASE-141%20-%20multiuser.md)); planned 2026-12-05; survey done and reviewed 2026-12-06; done 2026-12-06 |
| 146 | [PHASE-146 - commands in Go](PHASE-146%20-%20commands%20in%20Go.md) | Commands in Go: measurements, yield points, offloading, the audit of machine and host commands, per-session settings, fairness — part of the multiuser program ([Phase 141](PHASE-141%20-%20multiuser.md)); planned 2026-12-05; survey done and reviewed 2026-12-06; done 2026-12-06 |
| 147 | [PHASE-147 - SSH](PHASE-147%20-%20SSH.md) | SSH: `internal/sshline`, authentication and its limits, the host key, EDIT through a pseudo-terminal for SYSPRV, the manual's multiuser section — part of the multiuser program ([Phase 141](PHASE-141%20-%20multiuser.md)); planned 2026-12-05; survey done and reviewed 2026-12-06; done 2026-12-06 |
| 148 | [PHASE-148 - volumes among users](PHASE-148%20-%20volumes%20among%20users.md) | Volumes and devices among users: MOUNT's private, `/SHARE`, `/GROUP`, and `/SYSTEM` kinds, dismount at logout, ALLOCATE and DEALLOCATE — part of the multiuser program ([Phase 141](PHASE-141%20-%20multiuser.md)); planned 2026-12-05; done 2026-12-06 |
| 149 | [PHASE-149 - debugger in any process](PHASE-149%20-%20debugger%20in%20any%20process.md) | The debugger in any process: DEBUG per process with the process's own access, and `SYSDEBUG` for the machine — part of the multiuser program ([Phase 141](PHASE-141%20-%20multiuser.md)); planned 2026-12-05; done 2026-12-06 |
| 150 | [PHASE-150 - operators and users](PHASE-150%20-%20operators%20and%20users.md) | Operators and users: `$BRKTHRU` to each terminal, REPLY, OPCOM on `OPA0:`, SET LOGINS, SHOW TERMINAL, SHOW USERS/FULL, Ctrl/T — part of the multiuser program ([Phase 141](PHASE-141%20-%20multiuser.md)); planned 2026-12-05; done 2026-12-07 |
| 151 | [PHASE-151 - multiuser close-out](PHASE-151%20-%20multiuser%20close-out.md) | The multiuser milestone and close-out: the milestone test, the VMS probe round, load, the documents — part of the multiuser program ([Phase 141](PHASE-141%20-%20multiuser.md)); planned 2026-12-05; done 2026-12-07 |
| 152 | [PHASE-152 - one footing](PHASE-152%20-%20one%20footing.md) | One footing for both modes: the single-user console's terminal on govax's driver and `ttline`, as the multiuser console's, readline removed (Phase 141's question 7, decided at Phase 151's subtask 8) — planned and reviewed 2026-12-07; done 2026-12-07 |
| 153 | [PHASE-153 - password expiration](PHASE-153%20-%20password%20expiration.md) | Password and account expiration as on VMS: AUTHORIZE's `/PWDLIFETIME`, `/PWDMINIMUM`, `/PWDEXPIRED`, `/EXPIRATION`; the login's warnings and forced change, at the console and over SSH; SET PASSWORD's rules; a probe — planned and reviewed 2026-12-07; done 2026-12-07 |
| 154 | [PHASE-154 - native TYPE](PHASE-154%20-%20native%20TYPE.md) | TYPE as a native PL/I program, SYS$SYSTEM:TYPE.EXE, over DCLSHR.EXE's `DCL$FILE_LIST`, a shareable image of DCL helper routines; a verb's `/image=` wins over its Go handler when the image is found — planned, reviewed, and done 2026-12-07 (the author's hands-on checks listed in its doc) |
| 155 | [PHASE-155 - library updates](PHASE-155%20-%20library%20updates.md) | Library updates serialized: LIBRARY holds a library from reading it to writing it with the hold LBR$OPEN takes (`rms.Session.HoldForUpdate`), so commands and programs wait for each other; a second LIBRARY, and LINK or LIBRARY/LIST, wait up to 120 seconds as VMS 7.1's did, Ctrl/Y pausing the wait for CONTINUE, then fail with OPENIN over RMS$_FLK, and a rewrite never yields, so a reader never sees a library partly written; held to VMS by the lbr155 probe's oracle; a new file held by its creator while written, and whole-file readers as RMS openers, refused at once with RMS$_FLK in each command's message, held to VMS by the shr155 probe's oracle — done 2026-12-08 |
| 156 | [PHASE-156 - host file system library](PHASE-156%20-%20host%20file%20system%20library.md) | The host file system library: HFSRTL, `HFS$` routines in Go behind a vectored image a VAX program links to as it does LIBRTL, to classify names and open, read, write (text, bytes, blocks), close, delete, rename, search, and make host files and directories, over `internal/hfs`, one host file layer; RMS's condition values where they match, gated by `vax.sysprv.host`; TYPE.EXE types host files through it, and TYPE's `/handler` goes; RMS's host branches, EXE$OPEN, and the commands' host data files on the same layer, every open of a host file one claim in one sharing table (stretch) — planned and done 2026-12-08 (the author's hands-on checks listed in its doc) |
| 157 | [PHASE-157 - normalized messages](PHASE-157%20-%20normalized%20messages.md) | Normalized messages: every Go command reports a file it couldn't use as VMS does (its facility's OPENIN, OPENOUT, or SEARCHFAIL over RMS's condition), a host file named in quotes with the RMS condition its host error means; no Go error text in a message; VMS's messages for the Go commands' other failures and DCL's own, checked by a probe (`testdata/msg157`); govax's own messages in one facility and the style guide's rules, the compilers' diagnostics among them — planned 2026-12-08, done 2026-12-09 (the author's hands-on checks listed in its doc) |
| 158 | [PHASE-158 - rounding out LIB](PHASE-158%20-%20rounding%20out%20LIB.md) | Rounding out LIB$: the routines LIBRTL.EXE's vector still stubs (FIND_IMAGE_SYMBOL, the trees, GETQUI, DECODE_FAULT, SIM_TRAP, the node name routines, ...), taking over what Phases 60 and 61 left; LIB$GET_LOGICAL as a govax extension; the OTS$ packed decimal entries; probed on VMS 7.1 — planned and reviewed 2026-12-09, done 2026-12-09 (all but 15 of 7.3's LIBRTL entries provided) |
| 159 | [PHASE-159 - WHAT utility](PHASE-159%20-%20WHAT%20utility.md) | WHAT, a utility in PL/I that shows what each user's processes are running (PID, terminal, user, image, CPU time, time logged in), installed with WORLD and defined by WHAT.CLD, its sources in SYS$EXAMPLES; JPI$_IMAGNAME names VMS's image while govax does a command in Go; checked on the simh VAX — planned 2026-12-09, done 2026-12-09 (three probe rounds on VMS 7.1; the image itself runs only on govax, the program on VMS built there from its MACRO) |
| 160 | [PHASE-160 - a smaller image](PHASE-160%20-%20a%20smaller%20image.md) | A smaller govax: a survey of where the executable's 48.7 MB goes; build.sh strips; `gopackages` without its `logon` command and its HTTP packages; the embedded files compressed in build.sh's builds — planned, reviewed, and done 2026-12-09 (48.7 MB to 30.1 MB on macOS) |
| 161 | [PHASE-161 - print queues](PHASE-161%20-%20print%20queues.md) | Print queues: LPAn: printers that print on the host through a configured command (`vax.printer.lpaN.command`, `%FILE%`) from a queue directory (`vax.printer.lpaN.queue`), a banner line of the operator's (`vax.printer.lpaN.banner`); printer queues and forms; VMS's PRINT and its qualifiers; govax's symbiont, flag pages and all; a batch job's log printed on SYS$PRINT; `$SNDJBC` and `$GETQUI` for them; the old (eVAX) PRINT and ECHO removed — planned 2026-12-09; the probe run (subtask 2) 2026-12-09, and a second 2026-12-09; the old PRINT removed (subtask 3) 2026-12-09; done 2026-12-09 |
| 162 | [PHASE-162 - IO counts](PHASE-162%20-%20IO%20counts.md) | I/O counts as VMS keeps them: Ctrl/T's line a buffered I/O; process 1's DCL and Go commands' terminal output, and `$BRKTHRU`'s writes, counted; held to a probe (`testdata/io162`) of what each kind of terminal output adds on VMS — planned 2026-12-10; Ctrl/T (subtask 1), the probe's run (subtask 2), the console's own output counted (subtask 3), and `$BRKTHRU` probed and counted, its IOSB's SS$_DEVOFFLINE for a message no terminal took (subtasks 2b and 4) done 2026-12-10 |
| 163 | [PHASE-163 - ANALYZE DISK_STRUCTURE](PHASE-163%20-%20ANALYZE%20DISK_STRUCTURE.md) | ANALYZE/DISK_STRUCTURE [/REPAIR] for ODS-2 volumes as VMS's utility checks and mends them: the home blocks, headers, bitmaps, directories, back links, and lost files, with VMS 7.1's ANALDISK messages, from the utilities and messages manuals and a probe (`testdata/ana163`); and `govax analyze --disk-structure` for an unmounted container — planned 2026-12-10; the probe run on VMS 7.1 2026-12-10; done 2026-12-10 (ods2 v0.1.36's crash-safety fix along the way) |
| 164 | [PHASE-164 - disk quotas](PHASE-164%20-%20disk%20quotas.md) | Disk quotas as VMS keeps them: `[000000]QUOTA.SYS` in VMS's format, each owner's blocks charged in ods2's write paths and held to its quota and overdraft (`SS$_EXDISKQUOTA`), MOUNT `/QUOTA` and `/NOQUOTA`, SHOW QUOTA, the `IO$_ACPCONTROL` quota functions, ANALYZE/DISK_STRUCTURE's INCQUOTA, and SYSMAN with its DISKQUOTA commands; held to a probe of VMS 7.1 (`testdata/dq164`) — planned 2026-12-11; done 2026-12-11 |
| 165 | [PHASE-165 - terminal scripts](PHASE-165%20-%20terminal%20scripts.md) | Terminal scripts: `govax --script FILE [--script-output FILE]` types a script at a virtual VT100 console and captures every byte in a readable, lossless notation; WAIT for text, for the screen, or for the session to want input, with timeouts; EXPECT checks; SAY and PAUSE for the operator; `internal/vtscreen` (a VT100 screen model and key encoder, from DEC's VT100 User Guide) and `internal/termscript` (the grammar and engine), driven by Go tests through multitest; groundwork for EDIT/EDT — done 2026-12-11 |
| 166 | [PHASE-166 - EDT plan and core](PHASE-166%20-%20EDT%20plan%20and%20core.md) | The EDT program's plan (Phases 166–172) and its core: EDIT/EDT running `internal/edt` in place of `SYS$SYSTEM:EDT.EXE`, EDIT/HOST and `vax.editor.default`; the buffer model (`internal/edt/buffer`); files in and out through RMS (EXIT's new version, its summary, the files' formats and sequence numbers); line mode's frame (the parser, ranges, TYPE and the implied TYPE, INSERT, EXIT, QUIT) with VMS's bytes at a terminal; held to a probe of VMS 7.1 (`testdata/edt166`, `TestEDT166Oracle`) — planned 2026-12-11; done 2026-12-11 |
| 167 | [PHASE-167 - EDT line mode](PHASE-167%20-%20EDT%20line%20mode.md) | EDT's line mode whole: the range specifier in every form (a range a list of lines), buffers (`=name`, FIND, CLEAR, SHOW BUFFER, LAST), COPY, MOVE, DELETE, REPLACE, RESEQUENCE and FILL's line numbers, `/QUERY` and `/DUPLICATE`, SET SEARCH's five matchings, SUBSTITUTE and NEXT, WRITE, INCLUDE, PRINT, FILL, TAB ADJUST, every SET and SHOW word, DEFINE KEY, Appendix A's symbols; held to a three-part probe of VMS 7.1 (`testdata/edt167`, `TestEDT167Oracle`: 41 of 45 cases match) — planned 2026-12-11; done 2026-12-11 |
| 168 | [PHASE-168 - EDT nokeypad commands](PHASE-168%20-%20EDT%20nokeypad%20commands.md) | EDT's nokeypad command language: every verb, entity, count, sign, string, and buffer specifier, run against the buffer with a cursor, tested through hardcopy change mode (`C*`, the cursor's character in brackets); held to a four-part probe of VMS 7.1 (`testdata/edt168`, `TestProbeSessions` byte for byte, `TestEDT168Oracle`) — done 2026-12-11 |
| 169 | [PHASE-169 - EDT screen](PHASE-169%20-%20EDT%20screen.md) | EDT's screen in nokeypad mode at a VT100, at the terminal's size: the window, the command and message rows, scrolling by SET CURSOR, the select range, long lines, SET SCREEN 132; keys read one at a time without echo (corevms's `ReadTerminalKey`) and the screen written unformatted while other processes run; held to a probe's pictures (`testdata/edt169`, `TestEDT169Oracle`) — done 2026-12-12 |
| 170 | [PHASE-170 - EDT keypad mode](PHASE-170%20-%20EDT%20keypad%20mode.md) | EDT's keypad mode: the VT100 keypad's preset definitions, GOLD and counts, FIND's and COMMAND's prompts, DEFINE KEY and Ctrl/K, the keypad diagram and the keys' help; termscript's `SET KEYNAMES EDT`; held to a four-part probe (`testdata/edt170`, `TestEDT170Oracle`) — done 2026-12-12 |
| 171 | [PHASE-171 - EDT startup macros journal help](PHASE-171%20-%20EDT%20startup%20macros%20journal%20help.md) | EDT's session set up and kept: startup files in the Dictionary's order (`/COMMAND`, EDTSYS, EDTINI), macros, the journal and `/RECOVER`, HELP from `SYS$HELP:EDTHELP.HLB` (govax's text in VMS's topics); held to a four-part probe (`testdata/edt171`, `TestEDT171Oracle`) — done 2026-12-12 |
| 172 | [PHASE-172 - EDT milestone](PHASE-172%20-%20EDT%20milestone.md) | The EDT program's milestone and close-out: the earlier phases' follow-ups settled, SET PROMPT's strings used, the milestone's sessions (`testdata/edt172`, `TestEDT172Milestone`, `TestEDT172Sizes`, `TestEDT172Recover`, sshline's `TestSSHTwoEditors`), a probe round of the unconfirmed rules, EDT the default editor, USERS-GUIDE.md's chapter 13; the VMS runs folded in (the milestone VMS's screen for screen, the probe's rules fixed or confirmed) and the author's check — done 2026-12-12 |
| 173 | [PHASE-173 - profile roots](PHASE-173%20-%20profile%20roots.md) | Profile roots: `vax.root`, a host directory per profile (by default `~/.govax/PROFILE_root/`) holding its system container, authorization file, queue file, SSH host key, and prompt histories, so two systems one user runs don't collide; the default profile's files moved there from `~/.govax` on the first start; a relative path in a key from the root; the printers' default queue directories named for the profile; `govax config remove` deleting a root in its default place (a gopackages v0.1.7 hook); `govax -p NEW config copy OLD`, a profile's settings from another without what would share a system (v0.1.8) — planned and done 2026-12-12, ahead of Phase 172 |
| 174 | [PHASE-174 - RUN process](PHASE-174%20-%20RUN%20process.md) | RUN (Process): every qualifier, a subprocess or (with `/DETACHED` or `/UIC`) a detached process that outlives its creator, over `$CREPRC`; LOGINOUT with and without `/AUTHORIZE`; `/DELAY`, `/SCHEDULE`, `/INTERVAL` and the hibernate-and-recall loop; the CANCEL command; MAXDETACH; the single-user exit's notice; held to a probe (`testdata/run174`, `TestRUN174Oracle`) — planned 2026-12-12, the probe run and its answers in the plan the same day; implemented 2026-12-12 and 2026-12-13, with the author's check — done 2026-12-13 |
| 175 | [PHASE-175 - RTL images](PHASE-175%20-%20RTL%20images.md) | The run-time libraries as images in SYS$SHARE: LIBRTL, LIBRTL2, MTHRTL, LBRSHR, SECURESHR, HFSRTL, DECC$SHR, and CMA$TIS_SHR linked from MACRO-32 sources shipped in SYS$SOURCES, each entry an XFC into its Go routine through a shim macro or a VAX routine; mapped in P0 as VMS maps them, so a library routine's condition has a PC in the library — planned 2026-12-13, the author's answers the same day; subtasks 1 (the survey and the simh probe), 2 (its answers folded in), 3 (dispatch by key), 4 (the shared pieces), 5 (LIBRTL.EXE end to end), 6 (LIBRTL2.EXE), 7 (MTHRTL.EXE), 8 (LBRSHR.EXE), 9 (SECURESHR.EXE and SECURESHRP.EXE), 10 (HFSRTL.EXE), 11 (DECC$SHR.EXE and CMA$TIS_SHR.EXE), 12 (the traceback, debugger, and image views, held to the probe by `TestRTL175Oracle`), 13 (DECC$EXIT, settled by the exit probe `testdata/exit175`), 14 (the documentation), and 15 (the close-out) 2026-12-13; the author's check pending |
| 176 | [PHASE-176 - script language](PHASE-176%20-%20script%20language.md) | The script language: cases with outcomes, SETUP and RECOVER blocks, and running chosen cases (`--case`, `--from`, `--rerun`); procedures, includes, `FOR`, `REPEAT`, and `IF` expanded when a script is loaded (`govax script --check --expand`); `WAIT … ELSE`, `WAIT FIRST`, `WATCH`; `SYNC`, a step's end on govax and simh alike; a built-in library of procedures (`dcl.inc`, `edt.inc`, `utility.inc`); the lint; `testdata/scripts` as a corpus of tests; USERS-GUIDE.md's chapter for the next script writer. Its doc also outlines Phases 177 and 178 — planned 2026-12-13; subtasks 1 (the survey and plan), 2 (blocks and the expander), 3 (cases and selection), 4 (run-time control flow), 5 (`SYNC` and `TYPE FILE`), 6 (the command line and the lint), 7 (the built-in library), 8 (scripts as tests), 9 (the worked example, `testdata/edt172`), 10 (the documentation, USERS-GUIDE.md's chapter 14), 11 (the author's check), and 12 (the close-out) done 2026-12-13 |
| 177 | [PHASE-177 - connections](PHASE-177%20-%20connections.md) | Connections: how a script reaches a VMS and leaves it, configured once by each developer (govax, simh, telnet to a real VAX, or left to the person: a connection's transport, CONNECT and DISCONNECT, forbidden keys, logins permitted, accounts); `LOGIN` and `LOGOUT` with passwords asked at a run's start and held encrypted in memory only; `REQUIRES`; `CLEANUP` at every end; DCL's prompt and output lines as VMS writes them at a terminal — outlined 2026-12-13, planned the same day (subtask 1); subtasks 2 (the probe), 3 (DCL's prompt and output lines), 4 (credentials), 5 (connections), 6 (LOGIN, LOGOUT, and TYPE PASSWORD), 7 (REQUIRES, CLEANUP, and every end), 8 (the worked example, run on the author's simh), 9 (the documentation), 10 (the author's check), and 11 (the close-out) done 2026-12-13 |
| 178 | [PHASE-178 - running probes](PHASE-178%20-%20running%20probes.md) | Running probes: `govax probe DIR …` through the developer's connection (connect, the probe's files sent, its scripts, its files brought back, disconnect) with one password prompt; a probe's `NAME.probe` file; file exchanges, a connection's choice (a container the connection attaches, or typed through the terminal); probe records as cases (`ReadRecord`) and a ttprobe converter; the milestone, exit175 run end to end through the author's simh; msg157's cases with `FOR`; ttprobe.py retired — outlined in Phase 176's doc (Part D) and planned 2026-12-13 (subtask 1); subtasks 2 (the probe, `testdata/xch178`), 3 (the probe's deviations), 4 (the manifest), 5 (the container exchange), 6 (the typed exchange), 7 (`govax probe`), 8 (records as cases), and 9 (msg157 with `FOR`) done 2026-12-13, 10 (the milestone, run through the author's simh and `manual`), 11 (the documentation), 12 (`docs/SCRIPTING.md`, USERS-GUIDE.md's chapter 14 moved out), 13 (the author's check), and 14 (the close-out) done 2026-12-14 |
| 179 | [PHASE-179 - web terminal plan and server](PHASE-179%20-%20web%20terminal%20plan%20and%20server.md) | The web terminal program's plan (Phases 179–184): `--webserver [address:]port`, a browser's VT100 emulator written from scratch in plain JavaScript, VMS's login dialog in the line; this phase the survey, `internal/websocket` (RFC 6455, govax's own), `internal/webline` (the server, its embedded files, the web Line), the option and its keys — planned and done 2026-12-14 |
| 180 | [PHASE-180 - web login dialog](PHASE-180%20-%20web%20login%20dialog.md) | The web terminal's login dialog: `internal/logindialog` held to VMS's bytes (`Username:`, `Password:`, the failures and limits), `internal/breakin` shared with SSH, HTTPS and the certificate, the server's security review — planned and done 2026-12-14 |
| 181 | [PHASE-181 - web emulator core](PHASE-181%20-%20web%20emulator%20core.md) | The emulator's DOM-free core in JavaScript (parser, screen, character sets, VT52 mode, reports, keys), tested by node and cross-checked against `vtscreen` over every capture — planned and done 2026-12-14 |
| 182 | [PHASE-182 - web browser under test](PHASE-182%20-%20web%20browser%20under%20test.md) | The browser harness: `internal/browsertest`, headless Chrome over govax's own CDP client and Safari over WebDriver, keys by terminal scripts' names; a first page (the core on a `<pre>`, the keyboard, the WebSocket, the test hook `window.govaxTerminal`); `tools/look`, a session at a fresh govax leaving screenshots to look at; the first browser tests (every key's bytes, a login, SHOW TERMINAL after a resize, LOGOUT) — planned and done 2026-12-14, the tests run in Chrome and Safari |
| 183 | [PHASE-183 - web terminal in the browser](PHASE-183%20-%20web%20terminal%20in%20the%20browser.md) | The terminal in the browser: rendering, the keyboard and the Mac's keypad, an on-screen keypad, the window's size and DECCOLM, paste and copy, the status bar and settings, the bell, Return to log in again; `Server.Close`'s 1001 — planned 2026-12-14; subtasks 1 (the survey: the DOM kept, measured against a canvas), 2 (rendering), 3 (the frame: status bar, settings, bell), 4 (the keyboard, full screen, `?keys`), 5 (the on-screen keypad with EDT's names), 6 (size and DECCOLM), 7 (paste and copy), 8 (connection states), 9 (the tests in Safari, loose ends), 10 (the documents), and 11 (the author's hands-on check, in Safari and Chrome) done 2026-12-14 |
| 184 | [PHASE-184 - web terminal milestone](PHASE-184%20-%20web%20terminal%20milestone.md) | The web terminal's milestone and close-out: terminal scripts through a real browser (the EDT probes, edt172's milestone, the script corpus, fit184), the multiuser mix (`TestMix184`), the security review, USERS-GUIDE.md's chapter and VAX-VMS-INTERNALS.md's 7.20, the author's check in Safari and Chrome; fit and finish for remote logins (login failures counted and reported, SHOW INTRUSION and DELETE/INTRUSION_RECORD, SYSMAN's SHUTDOWN NODE, held to `testdata/fit184`); the console's LOGOUT shutting down only with `vax.console.logout.shutdown` — planned 2026-12-14; subtasks 1 (the survey) to 6 (scripts through the browser) 2026-12-14, 7 (the milestone) to 13 (the close-out) 2026-12-15 — done 2026-12-15 |
| 185 | [PHASE-185 - console logins](PHASE-185%20-%20console%20logins.md) | Logins at the console: a multiuser govax's OPA0: logged out and in again while the system runs, VMS's login dialog there between sessions, no login at boot without `--user`, break-in evasion never refusing a login at OPA0: and SYSTEM let in there though disabled, a console with no terminal (`nohup`) without `--headless`; `vax.console.logout.shutdown` true keeping Phase 184's console; `--verbose`, the web listener's refusals told to the operator — planned and done 2026-12-15 |
| 186 | [PHASE-186 - host lockdown](PHASE-186%20-%20host%20lockdown.md) | Host lockdown: `vax.multiuser.host`, false by default, refusing every host access to a remote login and what it starts (subprocesses, detached processes, batch jobs, by an inherited origin mark), whatever its privileges; RMS's host context put behind the gate — planned and done 2026-12-15 |
| 187 | [PHASE-187 - starting a multiuser system](PHASE-187%20-%20starting%20a%20multiuser%20system.md) | Starting a multiuser system: `--multiuser` a switch, `--ssh` and `--web [address:]port` its listeners (0 for none, over a key), `vax.multiuser.default`, `vax.multiuser.ssh`, and `vax.multiuser.web` a profile's, so a profile alone runs a headless server; `vax.multiuser.port`, `vax.multiuser.address`, `vax.web.port`, `vax.web.address`, and `--webserver` retired, each told with what replaced it — planned and done 2026-12-16, with the author's hands-on check |
| 188 | [PHASE-188 - node name](PHASE-188%20-%20node%20name.md) | The node name: `vax.node.name` (1 to 15 letters, digits, and underscores), else the host's short name, in upper case, for $GETSYI, LIB$GET_HOSTNAME, SHOW SYSTEM and SHOW PROCESS, and every full device name and message that names the node — planned and done 2026-12-16 |
| 189 | [PHASE-189 - READ time out](PHASE-189%20-%20READ%20time%20out.md) | READ/TIME_OUT: a read of the terminal limited to n seconds (0 to 255) from the prompt and between keys, as IO$M_TIMED limits a `$QIO` read, RMS$_TMO when the time runs out; READ's prompt written as VMS writes it; held to a probe of VMS 7.1 (`testdata/read189`, `TestRead189Oracle`); the web terminal's answerback taking control characters (`<CR>`) — planned and done 2026-12-16 |
| 190 | [PHASE-190 - terminal GET](PHASE-190%20-%20terminal%20GET.md) | RMS's `$GET` of a terminal, every option: RAB$V_TMO and RAB$B_TMO, RAB$L_STV and the terminator, escape sequences in the record buffer, Ctrl/Z, CVT, RNE, RNF, PTA, CCO; `$TRMDEF` from VMS's values and item-list reads (`IO$M_EXTEND`, RAB$V_ETO with a XABTRM) and read-verify fields (TRM$K_EM_RDVERIFY); held to probes of VMS 7.1 (`testdata/get190`, `TestGet190Oracle`; `testdata/get190b`, four runs, `TestGet190bOracle`) — planned and done 2026-12-17 |
| 191 | [PHASE-191 - containers and devices](PHASE-191%20-%20containers%20and%20devices.md) | Containers attached to drives: MOUNT with VMS's parameters (device, label, logical name) and `/CONTAINER`, `/OVERRIDE=IDENTIFICATION`; SYSMAN's attach, detach, and listing; VMS's operator-assisted mount (`/ASSIST`, OPCOM's requests, REPLY's SUBSTITUTE); `containers.json`, the administrator's list; INITIALIZE of an attached container; a drive's protection (SET and SHOW SECURITY/CLASS=DEVICE); held to a probe of VMS 7.1 (`testdata/mnt191`, `TestMNT191Oracle`) — planned and done 2026-12-17 |
| 192 | [PHASE-192 - device security](PHASE-192%20-%20device%20security.md) | Device security: every device's profile from its class's template (DISK, TERMINAL, PRINTER, MAILBOX, DEFAULT), SHOW and SET SECURITY/CLASS=SECURITY_CLASS's templates; `$ASSIGN`, `$ALLOC`, ALLOCATE, and `$QIO` asking the profile (the R, W, L, and P bits with LOG_IO and PHY_IO); a terminal's owner the user's at login; disks' profiles and the templates kept across a boot in VMS$OBJECTS.DAT; SET AUDIT/ALARM and device alarms to the security operators; a probe of VMS 7.1 (`testdata/dev192`) — planned 2026-12-17, done 2026-12-18 |
| 193 | [PHASE-193 - mount services](PHASE-193%20-%20mount%20services.md) | The `$MOUNT` and `$DISMOU` services: MOUNTSHR.EXE and DISMNTSHR.EXE in SYS$SHARE with VMS's transfer vectors (`internal/mountrtl`); one mount engine, `dclcmd`'s, behind them and behind govax's own mounts; MOUNT and DISMOUNT made images (VMOUNT.EXE, DISMOUNT.EXE, in PL/I, `internal/mountcmd`) that call the services, as VMS's do; `$MOUNT`'s item list and `$DISMOU`'s flags under VMS 7.1's rules and statuses; `GOVAX$MOUNT_CONTAINER` for MOUNT/CONTAINER; the operator-assisted mount as a service wait; a volume marked for dismount; `$MNTDEF`, `$DMTDEF`, and starlet's macros; SHOW SYSTEM's selections and SHOW DEVICE/FILES; two probes of VMS 7.1 (`testdata/mnt193`, `mnt193b`) and their oracles; a security review — planned 2026-12-18, reviewed 2026-12-19, done 2026-12-19 |
| 194 | [PHASE-194 - SET VOLUME](PHASE-194%20-%20SET%20VOLUME.md) | SET VOLUME: a mounted volume's home block changed, every copy, through new `ods2` API (a tagged release), with every qualifier VMS 7.1 takes under its rules (the owner, control access, VOLPRO; OPER for `/ACCESSED`); SECURITY.SYS's volume profile read and written; SET SECURITY/CLASS=VOLUME and `$SET_SECURITY`'s VOLUME class; the fields' effects (volume protection checked, retention times, erase on delete with DELETE/ERASE, PURGE/ERASE, and SET FILE/ERASE_ON_DELETE, high-water marking); SHOW DEVICE/FULL's Volume Status; a probe of VMS 7.1 (`testdata/vol194`) and its oracle; a security review — planned and reviewed 2026-12-19, done 2026-12-19 |
| 195 | [PHASE-195 - build versions](PHASE-195%20-%20build%20versions.md) | The govax build named in the images `go generate` makes: each generator reads `cmd/govax/tools/buildver.txt`, an image stamped with it only when what builds it changes (the committed image rebuilt with its own version first), the committed-image tests rebuilding with the image's version; the linker identification's 15 characters keeping the version before "GOVAX" and the "V" (`internal/buildver`, shared with LINK's command); the libraries' librarian names by the same rule, FORSYSDEF.TLB and PLIGSYSDEF.TLB committed (`internal/sysdeflib`) — planned and done 2026-12-19 |
| 196 | [PHASE-196 - save sets from elsewhere](PHASE-196%20-%20save%20sets%20from%20elsewhere.md) | Save sets from elsewhere (the BLISS-32 kit from VSI's freeware site, files from the host): SET FILE/ATTRIBUTE as VMS 7.3-1's; BACKUP refusing a save set whose records VMS refuses (NOTSAVESET), with the repair named; BACKUP/VERIFY and /INTERCHANGE; the tape qualifiers on a disk save set; the recorded command's join; a probe of VMS 7.1 (`testdata/bck196`) and its oracle — planned and done 2026-12-20 |
| 197 | [PHASE-197 - tapes plan and containers](PHASE-197%20-%20tapes%20plan%20and%20containers.md) | The tape program's plan (Phases 197–203: simh's `.tap` images as tapes, VMS 7.1 on simh the benchmark, byte-for-byte compatible files), reviewed by the author; `internal/tapeimage`, the SIMH format; `$MTDEF`; the drives MUA0: to MUA3:, TU81s; reels attached as containers; tapes in `govax probe` and the simh connection; the probe `testdata/tp197` and `TestTP197Oracle`; `vax.tape.drives`; SYSMAN's CONTAINER ATTACH/CREATE and `--attach-create`; `govax tape` — planned, reviewed, and done 2026-12-20 |
| 198 | [PHASE-198 - magtape driver](PHASE-198%20-%20magtape%20driver.md) | The magtape driver: `$QIO`'s logical and physical functions on a tape, EOT and capacity, position lost, who may issue each; MOUNT/FOREIGN of a tape, DISMOUNT/UNLOAD; the probe `testdata/drv198`, three runs on simh, and `TestDRV198Oracle`; `testdata/simh`, reproducers of two simh TQ defects — planned and done 2026-12-20 |
| 199 | [PHASE-199 - ANSI tape volumes](PHASE-199%20-%20ANSI%20tape%20volumes.md) | ANSI volumes: the labels (`internal/ansilabel`), INITIALIZE and MOUNT of a labeled tape, the tape ACP's file and positioning functions; the probes `testdata/ans199` and `ans199b` (VOL2 as VMS encodes it), `TestANS199Oracle` and `TestANS199bProbe` — planned and done 2026-12-20 |
| 200 | [PHASE-200 - RMS and DCL on tape](PHASE-200%20-%20RMS%20and%20DCL%20on%20tape.md) | RMS's sequential files on tape (`rms.TapeStream`, HDR3, `$SEARCH`), COPY, DIRECTORY, TYPE, DCL's file I/O, a program's RMS services, the refusals, FORTRAN and PL/I; volume sets (the switch in rms, the operator through OPCOM, REPLY/INITIALIZE_TAPE and /BLANK_TAPE); the probes `testdata/rms200` and `rms200b`, `TestRMS200Oracle` and `TestRMS200bOracle` — planned 2026-12-20, done 2026-12-21 |
| 201 | [PHASE-201 - BACKUP on tape](PHASE-201%20-%20BACKUP%20on%20tape.md) | BACKUP to and from tape: its labels and blocks, the tape qualifiers, restore, list, and compare from tape, XOR repair, multivolume save sets; the probe `testdata/bck201` — done 2026-12-21 |
| 202 | [PHASE-202 - image and incremental backup](PHASE-202%20-%20image%20and%20incremental%20backup.md) | BACKUP/IMAGE save and restore, /SINCE=BACKUP, BACKUP/INCREMENTAL, /DELETE, /FAST, /JOURNAL, /CONFIRM, /PHYSICAL, copy and compare between disks; INITIALIZE's disk qualifiers, DUMP/HEADER, SET FILE/REMOVE and /ENTER, DISMOUNT unloading a removable disk, SET MAGTAPE; the probes `testdata/inc202` and `mag202` — planned 2026-12-20, done 2026-12-22, with the author's hands-on check |
| 203 | [PHASE-203 - tapes milestone](PHASE-203%20-%20tapes%20milestone.md) | The tape program's milestone: `govax tape files`, `extract`, `build`, and `add` (`internal/tapehost`); reel stepping, a stacker; `docs/USING-TAPES.md`; SECURITY.md's Survey 3; the probe `testdata/ms203` on simh, `TestMS203Oracle` and `TestMS203VMSReels` — drafted 2026-12-20, done 2026-12-22, with the author's hands-on check, which finished the tape program |
| 204 | [PHASE-204 - tape vault](PHASE-204%20-%20tape%20vault.md) | The vault: `--vault PATH` and `vax.vault.*`, a host directory of each user's reels and an automated operator that answers MOUNT's, BACKUP's, and RMS's requests for them, creating reels for writes; the VAULT command; disks in the vault; `SYS$EXAMPLES:VAULT_BACKUP.COM`, a weekly image and daily incremental backups run unattended; SECURITY.md's Survey 4 — planned and done 2026-12-22, with the author's hands-on check; S4-2 fixed 2026-12-23 |
| 205 | [PHASE-205 - PLI performance](PHASE-205%20-%20PLI%20performance.md) | `/OPTIMIZE` again, for fewer memory references: constants regrouped, live ranges colored over R0 to R11 (longwords, floating values, addresses), small procedures expanded in line with their traceback rows kept, whole variables copied in pieces, TRANSLATE's and VERIFY's tables made when compiling; words in registers and ranges by place, confined slots, common values across blocks, subscripts stepped with their loops, STATIC strings nothing changes as constant sets, PLIGRTL's stream statements made cheaper; PCALC -18.1% instructions and -54.8% references, the kernels -15.3% and -19.4%; three older bugs found and fixed (PLIGRTL's GOTO to a label of the condition's block, far branches and far `CASEL` tables, a guarded value computed before its guard) — planned 2026-12-24, done 2026-12-25 |
| 206 | [PHASE-206 - FORTRAN performance](PHASE-206%20-%20FORTRAN%20performance.md) | FORTRAN's `/OPTIMIZE` again, as Phase 205 did PL/I's, for fewer memory references: a function's value built where it is assigned, records moved by quadwords, variables nothing reads after RETURN kept in registers with each of their lives a register of its own, registers that earn their save, a function's value read from R0, calls of a file's small procedures expanded in line with their traceback rows kept, the ranges of integers followed (MOD by a power of two a mask, tests settled), an array element held in a register through its loop, FTNRTL's VERIFY and SCAN; eleven new kernels (`testdata/opt206`) and FCALC as the measures: FCALC -12.0% instructions and -69.8% references, the kernels -9.2% and -42.3%; programs compiled both ways at random (`TestFortranOptimizerRandom`); two older bugs found and fixed (a variable named as a statement's label is, Phase 205's kernels' expected outputs left out of the tree) — planned 2026-12-25, done 2026-12-26 |
| 207 | [PHASE-207 - container locking](PHASE-207%20-%20container%20locking.md) | One govax process at a time writes a container: a host lock held by each attachment, exclusive for a writer and shared for readers, on Windows too; and host diagnostics, what a lock's refusal means and who holds it, told only to the host's console and a log in the profile's root; SECURITY.md's Survey 5 — planned, reviewed, and done 2026-12-27, with the author's hands-on check |
| 208 | [PHASE-208 - flaky tests](PHASE-208%20-%20flaky%20tests.md) | The tests that fail under the full suite's load and pass alone, run to ground one at a time: whether the fault is govax's, the test support's, or the test's, with each cause fixed where it is; `tools/flake`, one test run many times under stress; ten faults of govax's found and fixed, each an order of two steps a busy host could come between — begun and done 2026-12-27 |
| 209 | [PHASE-209 - a process's failure](PHASE-209%20-%20a%20process's%20failure.md) | Nothing that an unprivileged program does to itself stops the system. Subtask 1 (done 2026-12-27): an image that exits with its own stack written over ends as an image does, where image exit, finding no call frame to return from, halted the CPU, and in a multiuser system every session (`cpu.ImageEnder`). Subtask 2 (done 2026-12-27): a Go error in something govax did for a process's outer-mode code ends that process's image with `SS$_BUGCHECK`, the text told to the console and the host log (`machine/processfailure.go`). Subtask 3 (done 2026-12-27): an error in the search for a condition handler goes to the last chance handler, as VMS 7.1 does it (`testdata/cond209`). Subtask 4 (done 2026-12-27): the rest of the survey. Subtask 5 (done 2026-12-28): a random test, `TestProcessAbuseRandom209`, and the six faults it found (the user stack and PSL after an image, a search or unwind round a chain of frames that never ends, a forged PSL at an AST's exit, a program deaf to Ctrl/Y). Subtask 6 (done 2026-12-28): SECURITY.md's Survey 7, Appendix H. Done 2026-12-28, with the author's hands-on check. |
| 210 | [PHASE-210 - DCL in supervisor mode](PHASE-210%20-%20DCL%20in%20supervisor%20mode.md) | A process's command interpreter out of reach of the image that it runs, by VMS's means: the CLI stub in supervisor mode on a supervisor stack in P1 (VMS 7.1's 32 pages that end at `7FFED800`, `URSW`, owned by supervisor mode), an image in user mode on a user stack created at activation and deleted at rundown, `$EXIT` searching inward to DCL's termination handler, a supervisor-mode Ctrl/Y AST, CHMS for LIB$PAUSE, process 1 of single-user govax on the same footing; Phase 209's repairs of the stack, the CLI's frames, and the PSL removed; F1 (an image could execute the CLI's own shim) fixed; held to the probe `testdata/mode210` by multitest's `TestMode210Oracle`; SECURITY.md's Survey 8; the debugger's CALL, and SPAWN at the Ctrl/Y level, returning to process 1's stopped image, CALL held to VMS's log `testdata/dbgcmd`'s `call.dlg` — proposed, reviewed, and accepted 2026-12-28 on the branch `phase-210-plan`, subtasks 1 to 12 done the same day, with the author's hands-on check |
| 211 | [PHASE-211 - deviations round](PHASE-211%20-%20deviations%20round.md) | DEVIATIONS.md made truer: the entries that later phases overtook marked or moved (five entries to DEVIATIONS-RESOLVED.md); eight small fixes where VMS's answer was already on record (an exception's new PSL, DCL's OPEN of a mailbox, a utility's `/OUTPUT` to a printer, `COPY SYS$INPUT` in a procedure, a login's working set, a second volume with a mounted label, the NULs before a prompt), the lexical functions read against the DCL Dictionary; eleven probes at the simh VAX in three sittings (`testdata/mar211`, `svc211`, `dcl211`, `dcl211b`, `fil211`, `fil211b`, `fil211c`, `tty211`, `prt211`, `prt211b`, `pwd211`), each with an oracle and govax fixed where it differed: MACRO's encodings, the services, DISALLOW's `%DCL-W-CONFLICT`, the terminal's bytes, SET PASSWORD's checks, the separation pages, a directory's blocks (ods2 v0.1.48); DEVIATIONS.md restructured by subject, "Open items" first; six candidate phases found — planned 2026-12-28, done 2026-12-29 |
| 212 | [PHASE-212 - process quotas](PHASE-212%20-%20process%20quotas.md) | Process quotas charged: every quota reviewed; ASTLM, TQELM, BIOLM, DIOLM, BYTLM, and FILLM charged where a service or RMS uses the resource, returned, and refused with VMS's status, the counts derived from what is outstanding; `$QIO`'s resource wait; CPULM for every process, JTQUOTA on a job's table; `$GETJPI`'s BIOCNT, DIOCNT, BYTCNT, FILCNT, and TQCNT, F$GETJPI, and SHOW PROCESS/QUOTAS showing what is left; a probe of VMS 7.1 (`testdata/quo212`), run by the author, with its oracle; what DCL holds, from the captures; the differences from VMS in VAX-VMS-INTERNALS.md's section 7.23 and DEVIATIONS.md — planned and done 2026-12-29, with the author's hands-on check (2026-12-30) |
| 213 | [PHASE-213 - JSON library](PHASE-213%20-%20JSON%20library.md) | JSONRTL, a JSON library in MACRO-32: `SYS$SHARE:JSONRTL.EXE`, VAX code with no Go shim, its `JSON$` routines parsing a text (`JSON$PARSE`) and reading the parsed items one at a time (`JSON$TYPE`, `JSON$INTEGER`, `JSON$STRING`, `JSON$BOOLEAN`, `JSON$ELEMENT`, `JSON$MEMBER`, and the plan's additions), callable from FORTRAN, PL/I, and MACRO-32 with `$JSONDEF`; syntax checked by RFC 8259 and nothing else; the sources, a build procedure, and a sample program in each language in `SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]`; `docs/JSON-LIBRARY.md`; held to Go's `encoding/json` as an independent model — planned and done 2026-12-30, with the author's hands-on check, the simh VAX included |
| 214 | [PHASE-214 - message utility](PHASE-214%20-%20message%20utility.md) | The Message utility, message sections, and SET MESSAGE: the MESSAGE command compiling a message source file into an object module, LINK putting the section in the image, the activator making an image's sections known to `$GETMSG`, the search order of VMS (the image, the process message file, the system file), SET MESSAGE's file and its four field qualifiers, pointer files; the milestone JSONRTL's and HFSRTL's messages as `.MSG` files compiled and linked into the libraries, then FTNRTL's and PLIGRTL's; the section's layout learned from probes at the simh VAX (`testdata/msg214`, `msg214b`), `docs/planning/MESSAGE-FORMAT.md`; SECURITY.md's Survey 9 — planned and done 2026-12-30, its two probes run at the simh VAX the same day, with the author's hands-on check, files that govax made used at the simh VAX included |

Phase 13 was split out of Phase 10 once that phase's own investigation found that
`console_run.c`'s `RUN` command (real `.exe` image activation: ICB/ISD/IHD/IHI struct
mapping, sharable-image G^/.ADDRESS fixups, `LIB$INITIALIZE` calling) is a large,
separable concern on top of the RTL calling convention rather than a small wiring step —
see `docs/planning/PHASE-10.md`'s own notes. Phase 10's RTL layer (SYS$/LIB$ services, RMS, CLI)
is fully unit-testable without a working image loader, so the split lets Phase 10 close
out on its own merits and Phase 13 land later, after Phase 11 exists if that turns out to
help (see PHASE-13.md's own notes on whether it truly needs the assembler).

Phase 14, added during Phase 12's own integration work once running `kernel.asm` for
real found that the interval timer/console-I/O interrupt delivery
`internal/cpu/procreg.go`'s `setPrivReg` always deferred to "Phase 09" was never
actually implemented anywhere, is complete: a deterministic, instruction-count-driven
quantum/interrupt-admission core (`internal/cpu/interrupt.go`), a real ICCS interval
timer, and real TXCS/TXDB/RXCS/RXDB console-I/O interrupts, closing the exact
`LIB$PUT_OUTPUT`-hangs-after-one-character gap PHASE-12.md's sub-phase 2 progress log
recorded — see PHASE-14.md's own progress log, including two real bugs (one in the C
reference, one in this port's own CHMK handler) found and fixed along the way.

Phase 15 is an open-ended, accumulating phase (not started) for `govax`-command UX/
ease-of-use improvements not tied to any single emulated subsystem — unlike every
other phase it isn't scoped to one C source area, and is expected to grow further
sub-phases as more gaps are found. Its first sub-phase (a `-path` search path for
locating unqualified file names like `vax.init`/`vax.help`/`evax.dcl`/`kernel.asm`/
`ssdef.asm`, falling back to an embedded copy) was requested by the user on
2026-09-15 — see PHASE-15.md.

Phase 16 started as an audit-only inventory, created 2026-09-15 at the user's
request: a catalogue of `SHOW`/`CLEAR`/`SET` console commands the C reference
implements that this port doesn't yet, plus a few cross-cutting console mechanisms
(watchpoints, instruction/fault-kind breakpoints, the DCL `/entry=` redirect) found
missing along the way. Most of the catalogued `SHOW`/`CLEAR` gaps have since been
implemented (see PHASE-16.md's own progress log); the watchpoint and
instruction/fault-kind-breakpoint mechanisms it found missing are tracked as future
sub-phases of PHASE-18.md instead of landing here.

Phase 17, complete, added the `vax.debug`/`DBG_*` bitmask `docs/planning/PHASE-16.md` found
`SHOW DEBUG`/`SET DEBUG` blocked on, the two console commands that read/write it,
and (in a follow-up sub-phase set) `SET TRACE`/`SHOW TRACE` plus the instruction-
tracing infrastructure (`Engine.LastDecoded`, the `DebugRegisters`/`DebugFullDisasm`
trace-point hooks) later reused by Phase 18's own `STEP/OVER` — see PHASE-17.md.

Phase 18, its `STEP`/`SET STEP`/`SHOW STEP_MODE` sub-phase complete, was split out
of Phase 16's own `SHOW STEP_MODE`/`SET STEP` entries at the user's request,
2026-09-15: unlike Phase 16's other sub-phases, this one touches the CPU engine
itself (a call-like-instruction classifier for `STEP/OVER`, a one-shot internal
breakpoint mechanism shared with `EXEC`/`GO`'s own breakpoint handling), not just a
console command binding. It's also the intended home for the watchpoint and
instruction/fault-kind-breakpoint mechanisms Phase 16 found missing but didn't
implement — see PHASE-18.md.

Phase 19, requested by the user 2026-09-16, ports the reference tool's bare `ASM`
(no filename) interactive assembler-mode REPL — the one piece of `PHASE-11.md`'s own
scope its closeout explicitly left for follow-up. See PHASE-19.md.

Phase 20, complete, was triggered by a user report (2026-09-16) that `RUN`ning a real
`.exe` fixture failed with what looked like "a JSB to a HALT instruction". Root cause:
Phase 13's own `SHIM$` resolution mis-read `kernel.asm`'s `.shim` table — a code-0
entry doesn't mean "dead, no numeric dispatch", it means "resolve by looking up the
routine's own already-assembled label instead of synthesizing a stub", so every real
fixture depending on `DECC$SHR` crashed calling into the C runtime library's own real
startup routine, `decc$main`, via a fake stub whose leading placeholder bytes executed
as a HALT. Fixing that also exposed (rather than introduced) a second, genuinely
missing piece: `interrupt.c`'s Condition Handling Facility (`chf()`) and its
console-native `format_exception()` fallback — ported now, since a real fault (e.g.
`cli.exe`'s own still-unimplemented `SYS$`/`SHIM$` entry point) needs it to report
cleanly and halt rather than abort `RUN` outright. See PHASE-20.md, including a
one-character C-source bug (`&&` for `&`) found and fixed in `chf()` along the way.

Phase 21, requested by the user 2026-09-17, ports `vm.c`'s translation-buffer cache
(`struct TB tb[128]`) and its one-slot "sequential translation cache" into
`internal/vm` — reversing Phase 02's own decision, and Phase 16 sub-phase 1f's `SHOW TB`
audit, not to port it (a "pure performance hack with no result-visible effect"). The
request was specifically to let `SHOW TB`/`CLEAR TB` report real cache statistics the
way the reference tool does, and to model the cache-invalidation events a real VAX (and
this port's own PTE-mutating operations — `TBIS`/`TBIA`, `SET PTE`/`SET PAGE`, demand
paging) require. See PHASE-21.md, including how this port hooks the mode-change
protection-invalidation behavior (`invalidate_tb_prot`) given Phase 01's own decision not
to carry over the C source's wide/narrow `PSL` duality.

Phase 22, requested by the user 2026-09-22, is the first phase with no direct
`reference/eVAX` counterpart to port: it introduces real, functional VMS RMS
system-service support (`SYS$CREATE`/`CONNECT`/`OPEN`/`CLOSE`/`GET`/`PUT`, and
later `SYS$RENAME`) backed
by genuine ODS-2 volume/file access via the sibling Go module
`github.com/tucats/ods2`, plus a new console `MOUNT` command attaching a
disk-image container to a device. Phase 10's existing `rms.c` port
(`internal/corevms/rms.go`) is a stopgap that just `fopen`s an arbitrary host path
and calls it "RMS" — incomplete, not VMS-faithful, and removed outright rather
than kept as a fallback, per the user's explicit direction: the point of this
phase is a true VMS-like file system, faithful enough (since `ods2` implements
the real on-disk ODS-2 format) that a container should be interchangeable with
`simh` and other VAX simulators. `reference/eVAX` has no `MOUNT` command anywhere
either (only a dead `mountcount` field) — so this phase's correctness reference
is the real VMS RMS manual and `fab.h`/`rab.h`'s `$FABDEF`/`$RABDEF` layouts, plus
`ods2`'s own already-tested ODS-2 implementation, rather than the C source. See
PHASE-22.md, including its own design note on why
`internal/bootdata/files/evax.dcl` — not `testdata/dcl/evax.dcl` — is the grammar
file `MOUNT`/`DISMOUNT` get added to. `INITIALIZE` and broader `ods2`-CLI command
parity are deliberately deferred to a later phase. This first slice is complete:
a real, hand-written MACRO-32 program, assembled and executed for real, drives
`CREATE`->`CONNECT`->`PUT`->`CLOSE`->`OPEN`->`CONNECT`->`GET`->`CLOSE` against a
mounted device end to end (the first RMS test in the project to go through
genuinely fetched/executed `CALLS`/`XFC` dispatch rather than calling
`internal/rms` directly from Go — which surfaced and fixed a real, previously
unexercised address-arithmetic bug in `internal/cpu`'s `XFC$P1VECTOR` handler),
and an opt-in interop test confirms real read/write fidelity against a genuine
`simh`-produced VAX/VMS system disk. See PHASE-22.md's progress log for both.

Phase 23, requested by the user 2026-09-23, rounds out the operator-facing command
set Phase 22 started so a `govax` console session can do everything the separate
`ods2` module's own `cmd/ods2` interactive session can do, without needing that
second tool at all: `INITIALIZE/CONTAINER` (formatting a new, empty container),
`DIRECTORY`, `SET`/`SHOW DEFAULT` (the operator's current default device/
directory, resolving a partial file spec the way real VMS DCL does), `DELETE`,
`PURGE`, `COPY` (host-to-container, container-to-host, and container-to-
container, disambiguated per-argument by a new `/HOST` qualifier), and `TYPE`.
Like Phase 22, it has no `reference/eVAX` counterpart at all — its behavioral
reference is `github.com/tucats/ods2`'s own `cmd/ods2/internal/session` package,
read-only (that package's own Go `internal/` visibility rules out importing it
directly, so every command is a fresh `internal/rms` implementation against
`ods2`'s public API, matched functionally rather than literally ported). Also
unifies the pre-existing `INIT` (VAX-memory-allocation) and the new
`INITIALIZE/CONTAINER` under one DCL verb, `INITIALIZE`, selected by `/VAX`/
`/CONTAINER` qualifiers rather than shipping as two separately-named commands
that happened to collide under `dispatch.go`'s fixed-command first-4-characters
lookup; and adds parameter-scoped qualifiers to `internal/console/dcl`'s own
grammar engine (`Parameter.Qualifiers`), a real, additive engine capability none
of the twelve pre-existing verbs needed, purpose-built so `COPY`'s `/HOST` can
independently modify either its `SOURCE` or `DESTINATION` parameter. See
PHASE-23.md's own "Design decisions" section for the reasoning behind both, plus
its progress log for each command's own subtask. A scripted end-to-end
acceptance pass dispatches real command-line strings through one shared
`Console`/mounted-volume session end to end (`INITIALIZE/CONTAINER` ->
`MOUNT` -> `SET DEFAULT` -> file creation -> `DIRECTORY` -> `TYPE` -> `COPY` ->
`DELETE` -> `PURGE` -> `DISMOUNT`), and an opt-in interop check runs `TYPE`
against a real VAX/VMS system disk file. Documenting this phase's own new
commands in `internal/bootdata/files/vax.help` also surfaced and fixed a
pre-existing, unrelated bug in the console's `HELP` command itself: roughly
forty existing topics whose bare abbreviated form was under four characters
(`RUN`, `GO`, `SH`, `ST`, ...) silently returned "No help available", because
`ParseHelp` was discarding the file's own documented trailing-space key padding
before matching it against `helpKey`'s always-fully-padded query — both sides
now share one `normalizeHelpKey`/`normalizeHelpToken` implementation. See
PHASE-23.md's progress log for the full command-by-command breakdown.

Phase 24, requested by the user 2026-09-23 directly following Phase 11's
`.P1VECTOR` work, adds `.RMSDEF`/`.FAB`/`.RAB` to `internal/asm`: this port's
own equivalent of real MACRO-32's `$FABDEF`/`$RABDEF`/`$RMSDEF`/`$FAB`/`$RAB`
library macros, letting a fixture build a FAB/RAB by keyword
(`.FAB FAC=FAB$M_PUT, ORG=FAB$C_SEQ, ...`) instead of hand-laying-out
`.BLKB`/`.BYTE`/`.WORD`/`.LONG` blocks at byte offsets only a `;` comment
documented. Like Phase 22/23, has no `reference/eVAX` counterpart (confirmed by
grepping `asm_pseudo.c`'s own pseudo-op table); its correctness reference is
VMS 7.3's `fabdef.h`, `rabdef.h`, and `rmsdef.h`, real SDL-generated headers
(kept outside the repository since Phase 31). Introduced `internal/vmsdef`, a shared data package (consolidated
mid-planning from the narrower `internal/p1vector` this phase started from,
once it was clear the asm/RTL-shared-static-VMS-data need — P1-vector
addresses, now FAB/RAB field layouts — was going to keep recurring as more of
the VMS system-service library gets ported) holding the complete FAB
(33-field)/RAB (26-field) offset tables and a `go:generate` generator
(mirroring `internal/cpu/gen`'s own precedent) producing a 393-entry constant
table from all three headers' flat `#define` lines; `internal/rms/fab.go`/
`rab.go`/`status.go` were migrated onto this same shared table instead of their
own previously-private, separately-verified literals. `testdata/asm/
rms_roundtrip.asm` (Phase 22's own end-to-end RMS fixture) was rewritten to use
all three new pseudo-ops, surfacing one genuine pre-existing assembler
limitation along the way (a forward-referenced symbol can't be combined with an
operator, `VAX_FWDOPERATOR`) rather than a new bug. See PHASE-24.md's own
"Design decisions" section and progress log for the full detail, including the
`.P1VECTOR`-idempotency lesson (`unique=false` from the start, not discovered
as a bug afterward) this phase's own `.RMSDEF` applied up front.

Phase 25, requested by the user 2026-09-27, replaces the eVAX-derived logical
names with a VAX/VMS 7.3-faithful facility, shared by the console, RMS, and the
RTL. The user asked for that goal, and for the existing govax/eVAX behavior to
be treated as suspect rather than preserved.
- A new leaf package, `internal/lnm`, models the VMS structure: the process and
  system directories; the process, group, and system tables (`LNM$PROCESS`,
  `LNM$GROUP`, `LNM$SYSTEM`) plus tables created at run time; `LNM$FILE_DEV` as
  a real search list of tables; per-access-mode entries; search lists; and the
  `CONCEALED`/`TERMINAL` attributes. It also does RMS file-spec translation:
  leftmost-component, iterative, restarting the search order at each level,
  with a 10-level limit and loop detection.
- The DCL grammar engine gained list-valued parameters and qualifiers and
  CDU-style `DISALLOW ANY2(...)`. The console has the VMS commands, with one
  shared handler for `DEFINE`/`ASSIGN` across `/PROCESS`/`/GROUP`/`/SYSTEM`/
  `/TABLE=`.
- RMS and every console file command translate specs, fan search lists out
  per the User's Manual, and take the default device from `SYS$DISK`. MOUNT
  defines `DISK$label`.
- `$TRNLNM` was rewritten to the System Services manual, and `$CRELNM`/
  `$DELLNM`/`$CRELNT` and the pre-V4 `$CRELOG`/`$DELLOG`/`$TRNLOG` were added,
  with an assembled acceptance fixture (`testdata/asm/lnm_roundtrip.asm`).

The generated `$LNMDEF`/`$SSDEF` constants come from real VMS 7.3 source files
(kept outside the repository since Phase 31). Each eVAX behavior the phase changed, and each remaining
gap (privileges, the job table, the process-permanent-file prefix), is in
`DEVIATIONS.md`. See PHASE-25.md for the design and the per-subtask log.

Phase 26, requested by the user 2026-09-27, starts a running record of system
services added beyond the eVAX set, one subtask per service; PHASE-26.md is
meant to keep growing as more are added, and its "Conventions for implementing
a service" section is the starting point for each new one. The first batch:
- `corevms.Process`, the emulated process record (PID, username SYSTEM, UIC
  [1,4], working-set quotas), replacing the Environment's loose PID/UIC.
- `$ADJSTK` (a less privileged mode's saved stack pointer) and `$ADJWSL`
  (working-set limit, recorded but not enforced).
- `$ALLOC`, with allocation state on `iodev.Device` and `$DEVDEF` generated
  from real VMS 7.3 SDL (the SDL parser learned `union` aggregates); `$ASSIGN`
  and SHOW DEVICE/FULL honor allocation, and image rundown releases user-mode
  allocations.
- `$ASCEFC`, with a common event flag cluster table; `$SETEF`/`$CLREF`/
  `$READEF` now follow the manual (`WASSET`/`WASCLR`, `ILLEFC`, `UNASEFC`).

eVAX implements none of these, so the VMS 5.0 System Services Reference Manual
is the reference. `testdata/asm/process_services.asm` exercises all four from
assembled code. Simplifications and the event-flag behavior change are in
`DEVIATIONS.md`.

A second batch added `$DALLOC`, `$DACEFC`/`$DLCEFC`, a real `$GETJPI`/`$GETJPIW`
(21 items over `corevms.Process`, with `$JPIDEF` generated from VMS 7.3 SDL), and
`$WAITFR`/`$WFLAND`/`$WFLOR`. An unsatisfied wait re-executes the service's `XFC`
(`cpu.ErrServiceWait`), so the interval timer's interrupt, govax's only
asynchronous source, can end it; `testdata/asm/wait_timer.asm` shows exactly
that.

A third batch added `$DASSGN` and `$SETIMR`/`$CANTIM`. The timers are the RTL's
own queue: they don't depend on the guest's interval-timer interrupt, ICCS, or
IPL, but run on a new `Engine.SystemTime` that shares the interval clock's time
base (one tick = one millisecond; deterministic in quantum mode), so they fire
in any program yet agree with the clock (`testdata/asm/timer_services.asm`).

A fourth batch added `$GETTIM` (system time is now local time, as on VMS),
`$ASCTIM`/`$BINTIM`, hibernation (`$HIBER`/`$WAKE`, and `$SCHDWK`/`$CANWAK` on
the timer queue), and **AST delivery**. The RTL, acting as the executive,
decides at each instruction boundary whether an AST can run (VMS's conditions:
IPL < 2, enabled, none active in the mode) and pushes its argument list. The
engine calls the routine with its `CALLG` frame builder, through an optional
`cpu.ASTSource` interface. The routine's `RET` returns through the `SYS$CLRAST`
vector entry (since Phase 70, by way of `EXE$ASTRET`, a stub in S0), which
restores the interrupted state. `$DCLAST`, a per-mode
`$SETAST`, and the `astadr` arguments of `$SETIMR` and `$GETJPI` use it;
waits are interrupted and resumed as on VMS (`testdata/asm/ast_delivery.asm`,
`timer_ast.asm`).

A fifth batch added terminal `$QIO`/`$QIOW` and `$CANCEL` (a per-device-class
driver registry, `$IODEF` generated from VMS 7.3 SDL), `$SYNCH`, exit handlers
(`$EXIT`, `$DCLEXH`, `$CANEXH`: a service may now ask the engine to call a
guest routine and return to its `XFC`), `$NUMTIM`, more `$GETJPI` items,
mode-switching AST delivery (a kernel AST interrupts user code), and
`$GETSYI`.

A sixth batch added `$FAO`/`$FAOL` (a directive registry), `$GETMSG`/`$PUTMSG`
(1,426 message texts generated from the VMS 7.3 system message file's
listing), `$CMKRNL`/`$CMEXEC`, CTRL/C and CTRL/Y ASTs (the engine offers an
attention key to the services before stopping), the full `$GETDVI`, mailboxes
(`$CREMBX`/`$DELMBX` and a driver whose reads wait for writes, which gave
`$QIO` pending requests, a waiting `$QIOW`, and a real `$CANCEL`), and
`$SETPRN`, `$SETPRI`, `$FORCEX`, `$DELPRC`.

A seventh batch added VMS condition handling (exceptions dispatched to the
program's condition handlers through `SYS$SRCHANDLER` in the RTL, with Phase
20's console search kept as a fallback; `$SETEXV`; `LIB$SIGNAL`, `LIB$STOP`,
and friends; `$UNWIND` by rewriting return addresses to a `RET`), the
virtual address space services (`$CRETVA`, `$DELTVA`, `$CNTREG`, `$SETPRT`,
page locking), resource wait mode and mailbox attention ASTs, privilege
masks with `$SETPRV` and the checks services had skipped, `$SNDOPR` and
`$BRKTHRU`, rights identifiers, and disk `$QIO` (the ACP's file functions),
wired into the ods2 module through `internal/rms`.

Phase 27, requested by the user 2026-09-29, adds a `MACRO` command that
assembles `.MAR` source into a VAX object module (`.OBJ`) that a real VMS
linker accepts. It shares `internal/asm` with the console's `ASM` command:
a dialect setting and a psect-based location model let one core do both
absolute (console) and relocatable (object) assembly. A new
`internal/obj` package reads, writes, dumps, and checks the VAX object
language, which is specified in the VMS 5.0 Linker manual's chapter 7 and
the VMS 7.3 `objfmt.sdl`. Objects from the user's real VAX are the
comparison fixtures. See PHASE-27.md.

Phase 27 is complete. `MACRO source[/HOST] [/[NO]OBJECT[=file]]` (and
`govax macro`, with repeatable `--mount`/`--mount-write`) reads and writes
host files or files on mounted ODS-2 volumes, by one set of file-name
rules in `internal/rms`. The MACRO dialect reports every error before
declining to write an object.

- **Matching real MACRO.** Twelve fixtures, assembled by real VAX MACRO
  V5.4-3 on VMS 7.3, match govax's objects record for record, apart from
  traceback records, which govax doesn't write yet.
- **Accepted by real VMS.** `ANALYZE/OBJECT` finds no errors in govax's
  objects, and VMS links and runs the complete programs.
- **Work along the way.** The phase also:
  - made `ods2`'s `INITIALIZE` build volumes VMS mounts, and fixed four
    `ods2` bugs VMS found in volumes `ods2` had written;
  - made COPY keep an object's records in both directions;
  - made govax dismount volumes at the end of a session, so cached
    bitmaps aren't lost.

What MACRO-32 still lacked was planned as three phases. Phase 30, a govax
`LINK`, was done first (2026-09-30): a govax-assembled program now links
and runs inside govax without a real VAX, and real VMS runs govax's
images. Phase 28, the macro facility, is done (below). Phase 29,
listings and traceback records, is done (2026-10-04), with debugger
records deferred. Known gaps
are in `DEVIATIONS.md` under Phases 27 and 28.

Phase 28 (2026-09-30) gave MACRO-32 its macro facility, so ordinary VMS
programs that call system macros assemble. It also added a librarian.

- **Macros.** `.MACRO`/`.ENDM` with every argument form, created local
  labels, `\symbol`, `.NARG`/`.NCHR`/`.NTYPE`, the string operators,
  repeat blocks (`.REPEAT`, `.IRP`, `.IRPC`), `.MEXIT`, `.MDELETE`, and
  `.ERROR`/`.WARN`/`.PRINT`. Every one of the real STARLET.MLB's 1529
  macros loads. The console's `ASM` gets the definition side too.
- **Macro libraries.** `.MCALL`, `.LIBRARY`, `MACRO /LIBRARY=(file,...)`,
  and MACRO's automatic search, in VMS MACRO's order. STARLET.MLB is
  `SYS$LIBRARY`'s on a mounted volume, or the host directory the
  `vax.library` setting names (shared with LINK), or govax's own small
  one, built from `internal/bootdata/files/starlet.mar`.
- **A librarian.** `internal/lbr` writes libraries as LIBRARIAN lays them
  out, and the `LIBRARY` command (and `govax library`) creates, changes,
  lists, and extracts from `.MLB` and `.OLB` libraries.
- **Matching real VMS.** Nine new fixtures, assembled on the user's VAX,
  match govax's objects record for record. govax builds the fixture
  libraries byte for byte as LIBRARIAN did, and its listings and
  extractions match LIBRARIAN's. VMS assembles and links with govax's
  libraries, and LIBRARIAN changes them. See PHASE-28.md.

## The multiprocessing program (Phases 43–48)

Phases 43 to 48 (2026-10-06 to 2026-10-08) made govax run several VMS
processes at once on one engine. PHASE-43.md's Part A is the program's
plan and its decisions; each phase's doc has its progress log.

- **Processes.** System state (`corevms.System`: devices, mounts,
  mailboxes, common event flags, global sections, the lock database, the
  process table, the S0 pool) is split from process state
  (`corevms.Environment`, one per process). Each process has its own P0
  and P1 page tables, privileged stacks, and a 96-byte hardware PCB in S0;
  the CPU switches between them with the same Go code as the LDPCTX and
  SVPCTX instructions. Process 1, the console's, keeps VMINIT's layout,
  so nothing an oracle sees moved.
- **Scheduling.** `internal/sched` holds VMS's rules (the Internals book,
  chapter 10): 32 priorities, a quantum counted in instructions, boosts
  and decay, preemption at any instruction boundary below IPL 3. A
  service that must wait puts its process in a VMS wait state (LEF, CEF,
  HIB, MWAIT, SUSP) and the next computable process runs; with none, the
  machine idles to the next timer. Runs are deterministic.
- **Creating and ending processes.** `$CREPRC` (subprocesses, detached
  processes, quotas, privileges, termination mailboxes), process startup
  and rundown, `$DELPRC`, and the process-control services across
  processes; jobs and job logical-name tables; STOP and SHOW SYSTEM.
- **Communication.** Mailboxes between processes (also as RMS record
  streams, with NL:), common event flags, global sections, and a shared
  terminal whose reads don't block the machine.
- **Files.** A lock manager (`internal/lck`) with `$ENQ`/`$DEQ`; RMS file
  sharing by FAC and SHR, one shared file control block per open file in
  ods2, shared sequential files, record locks.
- **LIB$SPAWN.** A subprocess running govax's small command interpreter
  in place of DCL (RUN, MCR, foreign commands, symbols, LOGOUT), with its
  parent's symbols and logical names, completion status, event flag, and
  AST; `$CREPRC` of LOGINOUT gets the same CLI; the console has SPAWN.
- **The milestone.** `testdata/mp/msparent.mar` starts `mschild.mar` by
  `$CREPRC` or `LIB$SPAWN`; they exchange messages through two mailboxes
  and append to one shared file and a file each on an ODS-2 volume. Run
  both ways under three quanta, the output, the files, and the volume's
  structure all check (`TestMilestone`, and through `govax run`).
- **On by default.** `vax.process.scheduler` is true since Phase 48; set
  to false, only the console's process runs and `$CREPRC`/`LIB$SPAWN`
  return SS$_UNSUPPORTED.

- **Checked against VMS.** Probes 1 to 4 and the milestone ran on VMS
  (7.1 and 7.3); govax matches probe 4's report and logs and the
  milestone's output and files (`TestProbe4`, `TestMilestone_vmsLog`).

What remains unconfirmed against VMS is listed in DEVIATIONS.md
("[Phases 43–48] Multiprocessing rules chosen without a manual or probe");
`testdata/mp/final` (probe 5 and round 7 of the macro probes) is the next
VMS run. What the program left for later is Phase 49.

## The FORTRAN program (Phases 74–86)

Phases 74 to 86 (2026-10-29 to 2026-11-03) gave govax a FORTRAN compiler. PHASE-74's Part A is the
survey, Part B the decisions, and Part C the phases; each phase's doc has its progress log.

- **The compiler.** `FORTRAN` compiles VAX FORTRAN V5.0, FORTRAN-77 with DEC's extensions, into an
  annotated MACRO-32 file that MACRO and LINK turn into an image. `internal/fortran` is a package per
  pass, written to teach: source forms, lexer, parser, semantic analysis, IR, optimizer, code generator.
  Fidelity is to the language and its documented run-time behavior, not to VAX FORTRAN's object code.
- **The libraries.** FTNRTL.EXE is MACRO we write (`internal/ftnrtl`), built by govax's own MACRO and LINK
  and embedded in govax. MTHRTL is emulated in Go (`internal/mthrtl`), usable by any program.
- **The language.** Every statement and type, every intrinsic function, formatted, list-directed, namelist,
  unformatted, and direct I/O on sequential and relative files, DEC's data extensions, and VMS's services,
  handlers, ASTs, and system subroutines (Phases 75–83).
- **The compiler's tools.** An optimizer, on by default, with listings, cross references, `/CHECK`,
  `/WARNINGS`, `/STANDARD`, `/DEBUG`, `/OBJECT`, and the debugger on compiled programs (Phases 84–85).
- **What it needed elsewhere.** RMS relative files, LIB$TPARSE, `$FILESCAN`, STR$, LIB$FIXUP_FLT, MACRO's
  and LINK's gaps, and a good many fixes found along the way, each in its phase's log.
- **Checked.** There's no VAX FORTRAN to compare with, so FTNRTL is held to VMS's own FORRTL, called from
  MACRO as a black box (`testdata/for80`, `for81`, `nml80`, `for83`). DUNGEON V3.2A, about 11,600 lines, kept
  local, plays in 8 modes, its output the same as a gfortran build's in every line of 22 games (Phase 86).
- **On a real VMS.** VMS 7.1's MACRO and LINK built FTNRTL and every program from govax's `.MAR` files and
  ran them, with no message from either: DUNGEON's game the same to the byte, and the rest but for a listed few
  (`testdata/ftn86`, `ftn86VMSDifferences`).

FORTRAN-MANUAL.md is the user's side, and FORTRAN-INTERNALS.md a guided tour. What the program left,
RMS's indexed files first, is in PHASE-86's "Where things stand".

## The system volume (Phase 87)

Phase 87 (2026-11-03) gave govax a system disk. Its doc's Part A is the survey, Part B the decisions with
the author's review, and its progress log the work.

- **The volume.** An ODS-2 container govax mounts on DUA0 at every start, `~/.govax/govax-system.dsk`
  labeled GOVAXSYS, made at the first start from the files built into govax (`internal/sysvol`'s table):
  STARTUP.COM and SYSTARTUP_VMS.COM, the grammars and help files, the kernel and ROM, the macro library,
  FORSYSDEF.TLB, FTNRTL.EXE, and the sources and procedures that rebuild them. `--system-file none` runs
  without one, from the built-in files.
- **Startup.** `vax.init` became STARTUP.COM, run from the volume; govax defines SYS$SYSDEVICE and
  SYS$SYSROOT, STARTUP.COM the other system names, and SYSTARTUP_VMS.COM is the user's. The grammars, help,
  kernel, ROM, libraries, and FTNRTL are read from the volume ahead of govax's own copies.
- **Upgrades.** Each start brings govax's files up to date by content against a manifest: a file the user
  hasn't changed gets govax's new copy as a new version, a changed one is kept (SYSKEPT).
- **Sharing.** One writer, by a host lock; a second session mounts the volume read-only and has no page file.
  The page file's default is the volume's `[SYSTEM.SYSEXE]PAGEFILE.SYS`.
- **Units.** A device with no unit number (`DUA`, in MOUNT, `--mount`, and the settings) is that
  controller's next free unit, so the default volume moved to DUA1.

USERS-GUIDE.md's section 5, "The system volume", is the user's side. What the phase left is its doc's
"Where things stand".

## Keyed index files (Phase 88)

Phase 88 (2026-11-03 to 2026-11-04) gave RMS its indexed organization, the one gap the FORTRAN program left. Its doc's
Part A is the survey and what each probe round settled, Part B the decisions with the author's review, and its log the work.

- **The format,** in plain Go: `internal/isam`, Prolog 3, built from VMS's own files and held to them byte for byte (a probe of
  154 cases, `testdata/idx88`, and VMS's internal definitions' values, through a probe).
- **RMS, DCL, and the utilities:** every service on indexed files, READ and WRITE's keyed qualifiers, CREATE/FDL, CONVERT, and
  ANALYZE/RMS_FILE, each held to a VMS log.
- **FORTRAN:** OPEN's KEY= and every keyed statement, in the compiler and FTNRTL, held to VMS's FORRTL (`testdata/for88`).
- **VMS's verdict:** VMS 7.1's RMS and ANALYZE read, checked, and changed govax's files, and ran FTNRTL's keyed programs
  (`testdata/vms88`, `testdata/ftn86`), which found the one fault no test of ours could: records past a bucket's RRVs,
  invisible to VMS's RMS in sequence.

USERS-GUIDE.md has the commands (section 6) and FORTRAN-MANUAL.md the FORTRAN side (section 2), FORTRAN-INTERNALS.md's section 22 the run-time library's.
What the phase left is its doc's "Where things stand".

## Recursive and reentrant FORTRAN (Phase 89)

Phase 89 (2026-11-04 to 2026-11-05) gave the FORTRAN compiler what a later DEC FORTRAN had and V5.0 lacked:
routines active more than once at a time, by recursion or by an AST or handler entering them, each activation
with storage of its own. The rules are the HP Fortran manual's. Its doc's Part A is the survey, with the author's
answers (every recommendation taken: recursion by request, the default still static), and its log is the work.

- **The language:** RECURSIVE, RESULT, `/[NO]RECURSIVE`, and OPTIONS `/[NO]RECURSIVE`; the HP manual's storage
  rule, a recursive unit's locals in the frame but for SAVE'd, initialized, COMMON, and STATIC ones.
- **The compiler:** every cell of its own in the frame too (one constructor, `ir.Routine.NewCell`), frame
  descriptors and NAMELIST blocks built at each use, variable format expressions through the I/O routine's FP
  (R11), and the optimizer's call rule for a recursive unit's static locals.
- **FTNRTL:** already reentrant but for its format cache, fixed and tested at every instruction; the
  debugger's SET SCOPE, CANCEL SCOPE, SHOW SCOPE, and scoped names, held to VMS 7.1's (`testdata/dbg89`).
- **Witnesses:** the recursive programs worked by hand, then on gfortran; every corpus program and DUNGEON
  also `/RECURSIVE` on govax; and VMS 7.1 building and running all of it (`testdata/ftn86`'s fifth round),
  which also found an ods2 bug in the index file's growth.

FORTRAN-MANUAL.md's section 12 is the user's side, FORTRAN-INTERNALS.md's section 23 the compiler's. What the phase left is
its doc's "Where things stand".

## VMS help (Phase 90)

Phase 90 (2026-11-07 to 2026-11-08) made HELP VMS's, and with it the librarian and LBRSHR. Its doc's Part A is
the survey of VMS 7.1's help libraries and HELP, Part B the decisions with the author's review, "What the probe
settled" each round's answers (`testdata/help90`, five rounds on VMS 7.1), and its log the work.

- **HELP:** `internal/help` reads help modules and finds and lays out topics as VMS 7.1's HELP does, prompts and
  all; DCL's HELP has VMS's qualifiers, SYS$HELP:HELPLIB.HLB, and the `HLP$LIBRARY` user libraries, and the
  debugger's reads SYS$HELP:DBG$HELP.HLB's one DEBUG module.
- **govax's help** is VMS-format `.HLP` modules (`internal/bootdata/files/help`, `dbghelp`), rewritten in VMS's
  shapes, built into both libraries by `go generate` and on the system volume with their sources and
  BUILDHELP.COM; the refresh treats a help library module by module, and tests hold every verb, qualifier,
  lexical function, and configuration key to a topic.
- **The librarian:** LIBRARY/HELP, and LIBRARY changing an existing library in place as LIBRARIAN does, with its
  update history, `/HISTORY`, and `/DATA`; every library held to VMS's byte for byte.
- **LBRSHR:** `internal/lbrrtl`, every documented routine on every kind of library, reading and writing in place
  (`lbr.Updater`), the history, binary keys, NAM blocks, and a library held open against other processes.

USERS-GUIDE.md's section 10 is the user's side (help libraries, writing help modules) and Appendix B the routines.
What the phase left is its doc's "Where things stand".

## Concealed names and rooted directories (Phase 91)

Phase 91 (2026-11-09) gave RMS VMS's rooted directories, `DEV:[ROOT.]`, and put the system names on one. Its doc's
Part A is the survey and the probe's answers (`testdata/lnm91`, two rounds on VMS 7.1), Part B the decisions, and its log the work.

- **One name processor:** `rms/name.go`'s `expandNames` is all of RMS's name processing, the services' and the DCL
  utilities'; `expandSpec` and F$PARSE are ways to it.
- **Names:** a name is a device, a root, and a directory relative to the root, kept in logical terms until it reaches the
  volume (`parsedName.volumeDir`), so nothing above a root can be reached. A field on both sides of a logical name's translation
  is an error, and a concealed name must be a device and at most a root, as on VMS.
- **Shown and physical names:** one helper shows a name (`resolvedSpec.shownDir`), `NAM$V_ROOT_DIR` and `NOCONCEAL` are RMS's, and the
  image activator, `JPI$_IMAGNAME`, and BACKUP use a name's physical form or the path below its root as VMS's do. 15 directory levels in all.
- **The system names:** `SYS$SYSROOT`, `SYS$COMMON`, and `SYS$SPECIFIC` are `_DUA0:[SYSTEM.]`, concealed, and `SYS$SYSTEM`
  and the others `SYS$SYSROOT:[dir]`. The volume's directories didn't change.

USERS-GUIDE.md's "Logical names" and "The system volume" are the user's side. What the phase left is its doc's "Where things stand".

## Documentation (Phase 92)

Phase 92 (2026-11-11) wrote the guide the phase docs never added up to: `docs/VAX-VMS-INTERNALS.md`, how govax is a
VAX and how it gives a user-mode program VMS, for a reader who may know little of either. Its doc's Part A is the plan,
its decisions, and the outline; its log is the work, a section per subtask.

- **The guide:** a primer on the VAX and VMS, govax's packages by layer and the interfaces between them, the central
  structures, then the instruction set, memory, VMS paging, processes, I/O, RMS and ODS-2, the crossing from VAX code to
  Go, startup, and a map of the source. It is standalone: it never sends its reader to a phase doc, each section ends
  with what differs from VMS, and its code excerpts and measurements are real.
- **Bugs fixed on the way** (the author's Decision 6), among them: RET's and the services' argument counts by the
  count's low byte, a service's unreadable argument list `SS$_ACCVIO`, REI's checks of the PSL it restores, the
  process PTE read in kernel mode, the P1 vector URKW, MAPEN left alone by the interrupt stack, AST delivery by VMS's
  queue head, terminal carriage control, RMS's completion routines and ill-formed calls, `$GET` without a buffer,
  `$DCLCMH`, `$SETSFM` and `SS$_SSFAIL`, CHMS and CHMU, PROBE's mode, and the SCB vector's bits.

What the phase left is its doc's "Where things stand"; a further guide would be its Part B.

## File protection (Phase 93)

Phase 93 (2026-11-14) gave files on govax's volumes VMS's protection, as a precursor to identities other than SYSTEM.
Its doc's Part A is the survey and the probe's answers (`testdata/prot93`, three rounds on VMS 7.1, with test accounts
on the VAX), Part B the decisions with the author's review, and its log the work.

- **The rule:** `internal/security`, the *Guide to System Security*'s sequence as VMS 7.1 applies it: ACLs, the four
  categories, control, BYPASS, SYSPRV, GRPPRV, and READALL, and who may give a new owner; mailboxes, sections, and
  common event flag clusters on it too.
- **Checked everywhere:** RMS's services, the ACP's functions, the image activator, and every DCL utility go through
  one checked layer (`rms/access.go`, `utilaccess.go`; `TestNoUncheckedAccess`), each refusal VMS's status and
  message; `SET DEBUG PROTECTION` traces each check.
- **Identity and defaults:** a process's credentials (UIC, rights, privileges), `SET PROCESS/PRIVILEGES`, the
  default protection (`vax.sysgen.rms_fileprot`, `SET PROTECTION/DEFAULT`, `$SETDFPROT`), `vax.sysgen.maxsysgroup`;
  new files' profiles by VMS's inheritance, XABPRO, and DEFAULT and default protection ACEs.
- **DCL:** the `$PROTECTION` and `$UIC` grammar types; SET SECURITY and its older forms, SHOW SECURITY and SHOW ACL,
  DIRECTORY/SECURITY and `/ACL`, CREATE's, COPY's, and BACKUP's `/PROTECTION`.
- **The services:** `$CHKPRO`, `$GET_SECURITY`, `$SET_SECURITY`, `$SETDFPROT`, and SECURESHR's `$PARSE_ACL`,
  `$FORMAT_ACL`, `$CHANGE_ACL`, and `$CHECK_ACCESS` (`internal/securertl`), with their macros; a table of accounts
  for `$CHECK_ACCESS` (no AUTHORIZE yet).

USERS-GUIDE.md's "File protection" (section 5) is the user's side, and VAX-VMS-INTERNALS.md's 9.13 the developer's. What
the phase left is its doc's "Where things stand". The VMS round (`testdata/vms93`) found VMS reading govax's files and
judging every access as govax does; it also found LINK naming SECURESHR with no pages, which VMS refused, and settled
which user file opens RMS refuses, both fixed.

## Privileges (Phase 94)

Phase 94 (2026-11-15) made every operation VMS guards with a privilege guarded in govax by the same privilege, checked
against the process's current mask when it's asked for, as the second precursor to identities other than SYSTEM. Its
doc's Part A is the survey and the probe's answers (`testdata/priv94`, two rounds on VMS 7.1, with test accounts on the
VAX), Part B the decisions with the author's review, and its log the work.

- **One gate:** each guarded operation is a `PrivilegeRule` in `corevms/privrules.go` (its privileges, the caller
  modes it exempts, its status, its source), and every check names one; `TestNoUncheckedPrivileges`,
  `TestEveryServiceHasPrivilegeRules`, and `TestEveryPrivilegeRuleUsed` keep the coverage whole, and `SET DEBUG
  PRIVILEGES` traces each decision.
- **Held to VMS:** the services' rules, inner-mode exemptions, and quieter answers (`$SETPRI`, `$CREPRC`, `$SETPRV`'s
  NOTALLPRIV, 64-bit masks); `$SETSWM`; logical name tables with owners and protections asked before SYSNAM and GRPNAM;
  the terminal's IO$_SETCHAR; another process by GROUP and WORLD, the system UIC getting nothing extra.
- **DCL:** DEFINE, ASSIGN, DEASSIGN, CREATE/NAME_TABLE, SHOW LOGICAL, STOP, SHOW PROCESS, F$GETJPI, and F$PID by the
  services' rules from supervisor mode; SET PROCESS's `/PRIORITY`, `/SUSPEND`, and `/RESUME`; SET TERMINAL; govax's
  MOUNT and DISMOUNT needing SYSNAM, INITIALIZE/CONTAINER over a container VOLPRO.
- **Installed images:** INSTALL ADD, REMOVE, and LIST and the known file list; an image installed `/PRIVILEGED` runs
  with CURPRIV = PROCPRIV | IMAGPRIV.

USERS-GUIDE.md's section 11, "Privileges", is the user's side, and VAX-VMS-INTERNALS.md's 7.14 the developer's. What the
phase left is its doc's "Where things stand".

## Authentication (Phase 95)

Phase 95 (2026-11-15 to 2026-11-16) gave govax user accounts, so that the file protection and privileges of Phases 93
and 94 can be tried as someone other than SYSTEM. Its doc's Part A is the survey and the probe's answers
(`testdata/uaf95`, three rounds on VMS 7.1 with probe accounts on the VAX), Part B the decisions with the author's
review, and its log the work.

- **The authorization file:** `internal/uaf`, govax's SYSUAF and rights database as one JSON host file
  (`~/.govax/sysuaf.json`, `vax.authorization.file`), made with SYSTEM and DEFAULT, read and written whole under a host
  lock; passwords as Argon2id hashes.
- **Logging in:** `--user`/`-u`, the password asked at a terminal or taken from `GOVAX_PASSWORD` (*no password asked
  at the console since 2026-12-06, the author's request, logged in Phase 149*);
  `Environment.LogIn` gives process 1 the account's UIC, privileges, quotas, and rights; SYS$LOGIN and its kin and the
  default directory; in a session, SYS$SYLOGIN and then the LGICMD or SYS$LOGIN:LOGIN.COM, nested as VMS 7.1's.
- **AUTHORIZE:** `internal/authorize`, a grammar of its own, the account and identifier commands, SHOW's and LIST's
  reports, its statuses and messages held to the probe's 147 cases; HELP from `SYS$HELP:UAFHELP.HLB`.
- **The system volume:** every file and directory owned by `[1,4]`, readable by all and writable only by the system;
  SYLOGIN.COM seeded; SYS$MANAGER:ADDUSER.COM, which makes an account and its home.

USERS-GUIDE.md's section 5, "Accounts and logging in", is the user's side, and VAX-VMS-INTERNALS.md's 7.15 the developer's.
What the phase left is its doc's "Where things stand".
Its doc's "Revisions" (2026-11-16) are two fixes after the close-out: a file name that is a logical name alone stands
for its translation (`@SYS$SYLOGIN`), and a session's input given to `run` is shared a byte at a time by readline and
DCL's terminal reads, so a script can answer ADDUSER's questions.

## RAM disks (Phase 96)

Phase 96 (2026-11-16) gave govax RAM disks: ODS-2 volumes whose blocks are in govax's own memory, named as VMS's
DECram disks are (MDA0, MDA1, ...). Its doc's Part A is the survey (there was no DECram on the simh VAX to probe, so
the behavior is govax's own, in DEVIATIONS.md), Part B the decisions with the author's review, and its log the work.

- **ods2:** `diskimage.MemoryImage` (v0.1.31), a sparse container in 64 KB chunks, with views whose `Close` leaves
  the image, so a volume outlives its dismount.
- **RMS:** `rms/ramdisk.go`, the mount table's RAM disks by device: `DefineMemory` against a limit on the total,
  `MountMemory` (a new volume at the first mount, the same one after), `ReleaseMemory` at the session's end.
- **DCL:** DEFINE/DEVICE of an MD name (CMKRNL; `/MAXBLOCK`, `vax.ramdisk.size`; RAMLIMIT), MOUNT with a label in
  place of a container (INCVOLLABEL on a later mount; MOUNT asks for a container file itself now), SHOW DEVICE/FULL's
  host memory, DT$_RAM_DISK.
- **The scratch volume:** by the author's choice made the default during the work, SYSTARTUP_VMS.COM makes and mounts
  MDA0: as SCRATCH and SYLOGIN.COM gives each account MDA0:[username] as SYS$SCRATCH; both are marked so a user can
  comment them out.

USERS-GUIDE.md's section 5, "RAM disks", is the user's side, and VAX-VMS-INTERNALS.md's 9.2 the developer's. What the
phase left is its doc's "Where things stand".

## Host file access (Phase 97)

Phase 97 (2026-11-16) lets a site keep host files to privileged users: with `vax.host.sysprv` true, only a process
whose current privileges include SYSPRV may use a host file, run a host program, or name a container file. Off, the
default, govax behaves as before and nothing is asked. VMS has no host, so the rule is govax's own; its doc's Part A
is the survey of every way govax reaches the host, Part B the decisions with the author's review.

- **The gate:** one privilege rule, `ruleHostFile` (`corevms/privrules.go`, `commandRules`' `HOST_FILE`), asked by
  `Environment.HostAllowed` from the caller's mode and `HostCommandAllowed` from DCL's (`corevms/hostaccess.go`).
- **RMS:** `Session.HostAccess`, set by `UseSession`; `Locate` (and `LocateOutput` for a file made) refuses a host
  location with a `DeniedError` marked `Host`, shown as each command shows a protection refusal; `Side` is the
  unchecked question of which side a name is on, and `MayUseHost` the check alone.
- **The callers:** each of Locate's 55 an access, an output, or a question; ASM and LOAD read only the configured
  places (`respath.Resolver.ReadConfigured`) for a process that may not use the host; EXE$OPEN, SAVE/ROM and
  SAVE/NVRAM, SPAWN/HOST, MOUNT, and INITIALIZE/CONTAINER ask the gate themselves.
- **Not checked:** what govax opens for itself by configuration or command line, the directories the configuration
  names (`--path`, `vax.library`, SET SHARE_PREFIX), and EDIT's host editor, by the author's answers.
- **Tests:** `TestNoUncheckedHostAccess`, every host open, create, or run under `internal` by function, each with
  its reason; `TestHostFileCommands` (28 commands) and `TestHostPathsNeedSYSPRV`, each three ways.

USERS-GUIDE.md's section 5, "Who may use host files", is the user's side, and VAX-VMS-INTERNALS.md's 9.12 and 7.14 the
developer's. What the phase left is its doc's "Where things stand".

## Batch queues (Phase 98)

Phase 98 (2026-11-16) gave govax VMS's batch queues: a user submits command procedures to a queue, and they run as a
detached process logged in to the user's account, with a log file, while the user goes on. Its doc's Part A is the
survey and the probe's answers (`testdata/bat98`, two rounds on VMS 7.1 with probe accounts), Part B the decisions
with the author's review, and its log the work.

- **The database:** `internal/jobqueue`, a leaf package, the queues and jobs as one JSON host file
  (`~/.govax/qman.json`, `vax.queue.file`) changed under a host lock; its rules two tables of operation by state.
- **Definitions:** `SJC$`, `QUI$`, and `JBC$_` in `vmsdef`, the JBC messages, the service macros, and `$SJCDEF`,
  `$QUIDEF`, and `$JBCMSGDEF` for MACRO-32 and FORTRAN.
- **Protection:** the QUEUE security class (read, submit, manage, delete), `security/queue.go`, the privilege rules,
  SET and SHOW SECURITY/CLASS=QUEUE, held to the probe's matrix.
- **The manager:** `corevms.QueueManager`, Go code in the session holding the manager's lock (no QUEUE_MANAGER or
  JOB_CONTROL process); START/STOP/SHOW QUEUE/MANAGER, INITIALIZE/QUEUE, START, STOP, SET, DELETE, and SHOW QUEUE.
- **Jobs:** SUBMIT, SHOW ENTRY, SET ENTRY, DELETE/ENTRY, STOP/QUEUE/ENTRY and /REQUEUE, SYNCHRONIZE, and SET
  RESTART_VALUE; each job a detached process `BATCH_n` started through `$CREPRC`'s code, logged in non-interactively,
  running DCL in batch mode (login procedures, then its files at level 0), its log ending with LOGOUT's report.
- **Services:** `$SNDJBC(W)`, `$GETQUI(W)`, and `F$GETQUI`, held to the probe's round 2.
- **Restart:** the manager starts with each session; a session's end requeues `/RESTART` jobs and ends the rest
  (asked first at a terminal), and the next session recovers what one that ended without asking left.

USERS-GUIDE.md's section 6.7, "Batch queues", is the user's side, and VAX-VMS-INTERNALS.md's 7.16 the developer's. What
the phase left is its doc's "Where things stand".

## Fortran 90 (Phases 99–111)

The Fortran 90 program adds ISO/IEC 1539:1991 to govax's FORTRAN compiler a part at a time,
joined to VAX FORTRAN in one compiler rather than beside it. `PHASE-99 - Fortran 90.md`'s Part A
is the survey, Part B the decisions (accepted by the author 2026-11-17), Part C the phases, each
later phase with a skeletal doc to be filled in by its own survey.

Phase 99 (done 2026-11-17) is the groundwork, a front end that reads Fortran 90 without compiling
any more of it:

- **`/[NO]F90` and `/SOURCE_FORM`:** `/F90`, the default for free form, takes Fortran 90's reading
  of the few texts the two languages read differently; `.F90` files are free form, others fixed,
  INCLUDE files by their own type. `TestNoF90Unchanged` holds every old source's MACRO file to a
  baseline taken before the work began.
- **Free source form** (`source/free.go`): `!`, `;`, `&` continuation, 132-character lines, 39
  continuations, labels as the first token, `!DEC$`.
- **Lexical items** (`lex`): `::`, `=>`, `(/`, `/)`, `==` and the other relational spellings,
  kind parameters, `B'…'`, `O'…'`, `Z'…'`, `"…"` under `/F90`, defined operators, and the blank
  rules of free form.
- **Statements:** every Fortran 90 statement classified and parsed far enough to draw
  `%FORT-E-NOTIMPL` by name where it stands; named END statements compiled.
- **The corpus** (`testdata/fortran90`, `TestFortran90Programs`, `TestFortran90Modules`), in every
  mode the old one runs, with gfortran as a witness; FORMAT statements' quotation marks under `/F90`.

FORTRAN-MANUAL.md's section 13 is the user's side, and FORTRAN-INTERNALS.md's section 24 the
developer's.

Phase 100 (done 2026-11-17) is declarations and kinds:

- **The scope chain** (`sema/scope.go`): each scoping unit's names with a host, nil until Phase
  103; a statement function's definition is a scope of its own.
- **`::` declarations and attributes:** attribute lists, the attribute statements with `::`,
  values with `=` (one value filling an array, implied SAVE), and the standard's constraints as
  one table (`sema/attrtable.go`); INTENT, OPTIONAL, and TARGET recorded, POINTER and ALLOCATABLE
  NOTIMPL.
- **Kinds** (`sema/kinds.go`): a kind is a byte size, a COMPLEX's its parts'; selectors on every
  type, kinds on constants (read at their kind's precision), kinds named by PARAMETERs, IMPLICIT
  with kinds. INTEGER(1) is a new type, a signed byte; COMPLEX(16), two H parts, is a new type
  whose arithmetic is in line and whose quotient is FTNRTL's `FTN$DIVCH` (its I/O, powers, and
  intrinsics wait for Phases 108 and 109).
- **The kind and inquiry functions** (`sema/inquiry.go`, `vaxfloat/model.go`), answered when
  compiling from the VAX formats' models; KIND= on INT, NINT, REAL, CMPLX, AINT, ANINT, and
  LOGICAL; keyword arguments to those functions (`sema/intrinsickeys.go`).
- **Programs:** `testdata/fortran90`'s `declare`, `kinds`, `bytes`, `inquire`, `cplx16`,
  `forms` (every declaration form), and `precise` (a portable program, the same on gfortran).

FORTRAN-MANUAL.md's section 13 and FORTRAN-INTERNALS.md's section 25 describe it; the phase doc's "Where things
stand" lists what it left. The next phase is 101, control constructs.

Phase 101 (done 2026-11-17) is control constructs:

- **Construct names** on DO, IF, and SELECT CASE, kept on sema's stack of open constructs
  (`sema/constructs.go`) and checked by the standard's rules (WRONGNAME, MISSINGNAME, NAMEDEND,
  DUPCONSTRUCT, NAMECLASH); listed by the cross reference.
- **DO with no loop control, EXIT, and CYCLE:** a DO with no control is a `DoWhile` with no
  condition; sema resolves each EXIT and CYCLE to its loop (`sema.LoopExit`), and the IR keeps each
  loop's exit and next-pass blocks (`ir/lowerloops.go`), a counted DO's step code a block of its own
  only when a CYCLE needs it, so old loops lower as before.
- **SELECT CASE** on INTEGER, CHARACTER, and LOGICAL: sema's checks (`sema/selectcase.go`: overlaps
  on the folded values, CASENEVER, CASEBYTE), and its code (`ir/lowerselect.go`): a LOGICAL branch;
  for INTEGER a CASEL table, a binary search, or a chain, chosen by `caseForm`; for CHARACTER a chain
  or a search of `CharCmp`s. The IR's `Switch` gained a `Base`.
- **Jumps to END IF** from any block of the IF or from outside, Fortran 90's rule, under both `/F90`
  settings; a format given as a character constant has its `"…"` strings given to FTNRTL between
  apostrophes under `/F90`.
- **Programs:** `testdata/fortran90`'s `selects`, `tokens`, `loops`, `cases`, and `examples` (the
  standard's own examples of 8.1), the same on gfortran.

FORTRAN-MANUAL.md's section 13 and FORTRAN-INTERNALS.md's section 26 describe it; the phase doc's "Where things
stand" lists what it left. The next phase is 102, array expressions.

Phase 102 (done 2026-11-17) is arrays as values, wherever a temporary's size is known when
compiling:

- **The forms:** a parenthesized list after a name is one form, sema deciding substring or
  section (`sections.go`); array constructors; WHERE's statements.
- **Shapes** on expressions, not types (`sema/shape.go`): known extents or ones computed when
  the statement runs; NOTCONFORM; `value` the scalar context, `arrayValue` where arrays may stand.
- **Overlap** (`sema/overlap.go`): apart, the same element, ordered (a loop run down or up), or
  unknown (a temporary, `$An`, by `Routine.NewCell`'s rule); two fixed subscripts not known to
  differ taken as equal.
- **The scalarizer** (`ir/lowerarray.go`): a nest of counted loops, leftmost innermost, each leaf's
  element a sema expression over index symbols bound to cells, so the old lowering does the rest
  and the optimizer treats each nest as a DO; vector subscripts; `/CHECK=BOUNDS` once per section
  and FTNRTL's `FTN$NOTCONFOR` for shapes.
- **Constants and constructors:** `ArrayConst`, array PARAMETERs and initial values, RESHAPE of
  constants, MANYONE; a constructor stored straight into its target or built in a temporary.
- **Intrinsics:** every elemental row and MERGE on arrays; SUM, PRODUCT, MAXVAL, MINVAL, ALL, ANY,
  COUNT with MASK= and DIM=, DOT_PRODUCT, MAXLOC, MINLOC, MATMUL, TRANSPOSE, SIZE, SHAPE, LBOUND,
  UBOUND (`sema/arrayfuncs.go`, `ir/lowerarrayfunc.go`).
- **WHERE** (`sema/where.go`, `ir/lowerwhere.go`): the mask in the loops when it can be, else in a
  temporary; **I/O lists** an element at a time.
- **Programs:** `testdata/fortran90`'s `arrays`, `overlap`, `vectors`, `constants`, `elements`,
  `reduce`, `where`, `arrayio`, `matrix`, `stats`, and `smooth`, the same on gfortran. They found
  a CPU bug: CMP's N was the difference's sign, wrong when it overflows.

FORTRAN-MANUAL.md's section 13 and FORTRAN-INTERNALS.md's section 27 describe it; the phase doc's "Where things
stand" lists what it left. The next phase is 103, procedures and interfaces.

Phase 103 (done 2026-11-18) is procedures and their interfaces:

- **The forms:** `ast.Unit.Contains`, `ast.InterfaceBlock`, keyword arguments in CALL, and
  `ast.DefinedOp`; the parser's stack of open units (`parse/units.go`), and `A.B.C` settled there,
  a field only after a name a RECORD statement declared.
- **Internal procedures** (`sema/internal.go`): a host analyzed in four steps, so a name the host
  uses anywhere is the host's; each a routine `HOST.INNER` at a local label after its host; a host's
  dummies through ENTRY's cells, and a RECURSIVE or AUTOMATIC host's frame through its FP passed
  as a hidden last argument (R10); the optimizer's `HostRegion` and `Reached` cells.
- **Interface blocks** (`sema/interface.go`): bodies as scopes with no host, external and dummy
  procedures, INTERFACEDIFF, EXPLICITREQ, `/WARNINGS=ARGUMENT_CHECKING`; every reference through an
  explicit interface checked by `checkInterface`.
- **Keyword and OPTIONAL arguments, PRESENT, INTENT** (`sema/optional.go`, `intent.go`,
  `ir/loweroptional.go`): arguments put in the dummies' order, 0 for one left out; each OPTIONAL
  dummy reached through a cell its entry fills only if the argument count reaches it, so VMS's
  shorter lists work; INTENTIN, INTENTOUTREF.
- **Generic names, operators, assignment** (`sema/generic.go`, `operators.go`): a reference chooses
  its specific when compiling, by exact type, kind, and rank, falling back to an intrinsic the name
  extends; 14.1.2.3's rules at the block; intrinsic operators extended only where the standard
  gives no meaning (or only DEC does); defined assignment as `CALL S(X, (Y))`.
- **Programs:** `testdata/fortran90`'s `internal`, `hosts`, `recurhost`, `autohost`, `interfaces`,
  `optional`, `generics`, `operators`, `hostopt`, `numbers`, and `modules/shortlist`, all but the
  DEC ones the same on gfortran.

FORTRAN-MANUAL.md's section 13 and FORTRAN-INTERNALS.md's section 28 describe it; the phase doc's "Where things
stand" lists what it left. The next phase is 104, dynamic arrays.

Phase 104 (done 2026-11-18) is dynamic arrays, on the Calling Standard's class NCA descriptor (class
A's layout, strides in bytes, an element at A0 plus each subscript times its stride):

- **Allocatable arrays** (`sema/allocate.go`, `ir/lowerallocate.go`): each its own NCA descriptor,
  POINTER 0 while unallocated; ALLOCATE and DEALLOCATE calls of FTNRTL's `ftn_alloc.mar`, STAT='s
  FOR numbers (ALREADYALLOC 301, NOTALLOC 302, INSVIRMEM 41); a local deallocated at every return
  and cleared at every entry.
- **Run-time storage:** the IR's `StackAllocate`, `StackRelease`, and `StackMark`; automatic arrays
  and CHARACTER objects made at entry (`ir/lowerautomatic.go`, `lowerlength.go`); the scalarizer's
  temporaries of run-time size, on the stack up to 64 KB and the heap past it (`ir/lowertemps.go`,
  `FTN$GET_TEMP`), given back at the statement's end.
- **Assumed-shape dummies** (`sema/shaped.go`, `ir/lowershaped.go`): a descriptor per call through
  an explicit interface, a copy with the dummy's own bounds at each entry, BADARRDESC (303) under
  `/CHECK=BOUNDS`.
- **Sections and expressions to old dummies** (`sema/sequence.go`, `ir/lowersequence.go`): passed
  where they are if contiguous (a run-time test for an assumed-shape array), else copied in and back.
- **Array-valued functions** (`sema/arrayvalue.go`, `ir/lowervalue.go`): the caller's temporary for a
  shape known when compiling; for a run-time shape or CHARACTER length, made by the function on the
  heap in the caller's class NCA (or class D) descriptor, freed at the statement's end; ENTRY
  (ENTRYVALUE, ENTRYMAKE).
- **The transformational intrinsics** (`sema/transform.go`, `ir/lowertransform.go`): SPREAD,
  CSHIFT, EOSHIFT, PACK, UNPACK, RESHAPE of values, and reductions by a run-time DIM=, each computed
  whole into a temporary.
- **The debugger:** allocatable, automatic, and assumed-shape arrays through their descriptors
  (`dbgtable.Described`), a section by its strides, DBG-W-NOTALLOC.
- **Programs:** nineteen in `testdata/fortran90`, from `allocs` to `solver`, `sieve`, and
  `sorter`, the portable ones the same on gfortran.

FORTRAN-MANUAL.md's section 13 and FORTRAN-INTERNALS.md's section 29 describe it; the phase doc's "Where things
stand" lists what it left. The next phase is 105, derived types.

Phase 105 (done 2026-11-18) is derived types, on Phase 82's STRUCTURE machinery: a definition is
the same `Structure` a STRUCTURE declaration is, with `Derived` and `Sequence`, and `sema.Type.Struct`
names it, so a record and an object are never one type.

- **Definitions and objects** (`sema/derived.go`): `TYPE(t)` declarations, IMPLICIT TYPE(t), typed
  FUNCTION statements; class 1 names; a non-SEQUENCE type naturally aligned unless PACKED was given;
  `%` a component selector after any reference.
- **Values** (`sema/structvalue.go`, `ir/lowerstruct.go`): constructors of constants folded to
  constants (PARAMETERs, initial values, DATA, their components), any other built a component at a
  time; assignment by `sameType`, defined assignment replacing it; no operators but interface
  blocks' (NODERIVEDOP).
- **Arguments and results** (`ir/lowerresult.go`): by reference to a dummy of the type only
  (TYPEARG, SEPARATEARG, SEPARATEFUNC: two units' definitions are one type only with SEQUENCE); a
  function's value in R0 and R1 up to 8 bytes, else through a hidden first argument.
- **Arrays:** a component with a rank is a `FieldRef` the scalarizer walks by the type's stride
  (MULTIRANK); arrays of a type whole, as sections, in constructors and the type-generic intrinsics;
  ranked components to assumed-shape dummies by a descriptor of that stride, to old ones by a copy;
  allocatable, automatic, assumed-shape, and array-valued arrays of a type and of records.
- **COMMON, EQUIVALENCE, DATA** (`sema/seqtypes.go`, `datatypes.go`): SEQUENCE objects only
  (NOSEQUENCE, EQUIVCOMPONENT), the standard's storage classes with numbers and characters together
  (EQUIVTYPE); DATA of constructors and component designators.
- **I/O and NAMELIST** (`sema/derivedio.go`, `ir/lowerio.go`): an object in a formatted list its
  ultimate components, unformatted its bytes; a NAMELIST object an entity per component after a
  class Z header, FTNRTL taking `%` in names and filling a whole object's components (`P = 1., 2.`).
- **Programs:** fourteen in `testdata/fortran90`, from `types` to `geometry`, `stock`, and
  `accounts`, and `testdata/fortran`'s `recarrays` and `recdyn`, the portable ones the same on
  gfortran.

FORTRAN-MANUAL.md's section 13 and FORTRAN-INTERNALS.md's section 30 describe it; the phase doc's "Where things
stand" lists what it left. The next phase is 106, modules.

Phase 106 (done 2026-11-19) is modules and separate compilation. Every USE reads a module's
*text*, from this compilation or from its module file, so a module in the same file and one
compiled apart go down one path.

- **Modules** (`sema/module.go`): a MODULE analyzed by the internal procedures' four steps; its
  variables a common block of their own, psect `$MOD$M`, static under `/RECURSIVE`; its procedures
  global, `M.P` (`Unit.LinkName`), a name past 31 characters `LongName`'s stable hashed form; the IR's
  `ir.Module`, a routine of no code; MODSTMT, MODLATER, MODCYCLE.
- **The module text** (`sema/modwrite.go`, `modread.go`): Fortran 90, the specification part written
  out and each module procedure's interface, with `!GOVAX$` lines for layout, link names, the floating
  format, and origins, read by the compiler's own passes and checked against them (MODFILEBAD);
  self-contained, re-exported entities with `FROM` lines, a type one `Structure` by its origin
  (MODSTALE).
- **Association** (`sema/use.go`, `access.go`): copies in the user's own scope, renames and ONLY,
  several USEs joined, one entity by two paths one name, USEAMBIG only where referenced, generic
  names joined and checked in the user; USEATTR, USECOMMON; PUBLIC and PRIVATE statements and
  attributes, private types and components (ACCESSTYPE, ACCESSPROC, ACCESSNML, ACCESSCOMPONENT,
  COMPPRIVATE, ONLYPUBLIC); MODULE PROCEDURE.
- **Files and the command** (`dclcmd/fortranmodules.go`): `NAME.F90$MOD` written only when it changes
  and never after an error; the search (`/MODULE`'s or the default directory, the source's,
  `/MODULE_PATH` or `FORT$MODULES`; MODNOTFOUND); the stamp, a global symbol of the text's digest
  that users' objects refer to, so LINK names a stale object; MODFORMAT for `/G_FLOATING`.
- **Listings:** each use-associated name's origin in the storage map and cross reference, a row per
  module, module procedures headed `M.P`.
- **Programs:** `testdata/fortran90`'s `moddata`, `modprocs`, and `modaccess`, and `modules/standard`
  (the standard's examples) and `modules/polys`, compiled in every order their `compiles.txt` allows,
  in every mode, the same on gfortran.

FORTRAN-MANUAL.md's section 13 and FORTRAN-INTERNALS.md's section 31 describe it; the phase doc's "Where things
stand" lists what it left. The next phase is 107, pointers.

Phase 107 (done 2026-11-19) is pointers. A pointer is its target's address, and a reference to it
is its target everywhere but where the program means the pointer itself.

- **Storage** (Decision 12): a scalar pointer a longword, a CHARACTER one a class S descriptor, an
  array one a class NCA descriptor; every pointer starts disassociated, a frame's and a frame
  record's cleared at entry (the author's answer 2).
- **References** (`sema/pointer.go`; `ir/lowerpointer.go`): sema decides pointer or target by where
  a mention stands; a target is a `Mem` through the pointer's longword (`pointerTargetMem`), an
  array pointer's elements through every stride (`Symbol.Strided`). `=>`, NULLIFY, and ASSOCIATED
  with 7.5.2's checks (NOTPOINTER, NOTTARGET, POINTERTYPE, VECTORTARGET).
- **ALLOCATE and DEALLOCATE of pointers**: FTNRTL's pointer and clear flags, `FTN$ALLOC_SCALAR` and
  `FTN$DEALLOC_SCALAR` (GSMATCH 1,25), a header on each pointer's block, BADDEALLOC (FOR number
  304, govax's own) for a target ALLOCATE didn't make (the author's answer 1).
- **Pointer components** and recursive types, scalar and array (`sema/pointercomp.go`; the IR's
  located cells, `ir/locate.go`); **pointer dummies** (the caller's own pointer's address, the
  author's answer 5) and **pointer results** (R0, R0 and R1, or a hidden descriptor).
- **Aliasing**: overlap's `mayShare` learns pointers (a temporary, the author's answer 6); the
  optimizer's `PointerRegion` by type class (`sema/pointerclass.go`, `ir.Mem.Pointee`), meeting
  only TARGETs, other pointers' targets, and COMMON (the author's answer 3), so every variable
  without TARGET may stay in a register across a store through a pointer.
- **Programs:** `testdata/fortran90`'s `pointers`, `ptrarrays`, `ptralloc`, `ptrcomps`, `ptrcarr`,
  `ptrdum`, `ptrres`, `ptralias`, the standard's examples (`ptrstd`), `sparse`, and
  `modules/concord`, in every mode, the same on gfortran; govax's own `ptrallocvms`, `ptrclear`,
  and `ptrequiv`.

FORTRAN-MANUAL.md's section 13 and FORTRAN-INTERNALS.md's section 32 describe it; the phase doc's "Where things
stand" lists what it left. The next phase is 108, intrinsic procedures.

Phase 108 (done 2026-11-19) is the rest of the intrinsic procedures. Every one is a row of sema's
one table, and each reference takes the cheapest of four forms its arguments allow: a constant
(folded by the constant evaluator's code, so initialization expressions may call it), a few
instructions in line, a call of FTNRTL, or a call of MTHRTL.

- **The table and keywords** (`sema/intrinsics.go`, `intrinsickeys.go`, `intrinsicsub.go`): every
  row's class and dummies (the standard's names, DEC's by the HP manual), `keywordSlots` one
  ordering for functions and subroutines; the intrinsic subroutines' own table; MVBITS the
  standard's and elemental; IBITS, IBCLR, and ISHFTC of I's kind under `/F90` only (the author's
  answer 3); new names intrinsic under `/F90`, or by INTRINSIC.
- **Character functions** (`sema/charfuncs.go`, `ir/lowercharfuncs.go`): LEN_TRIM, and SCAN and
  VERIFY of one constant character, a loop in line; TRIM a substring of its argument, no storage;
  ADJUSTL, ADJUSTR, REPEAT, SCAN, VERIFY, and INDEX with BACK FTNRTL's (BADREPEAT, FOR number
  305); zero lengths as a run-time length of the constant 0 (the author's answer 7).
- **Numbers**: CEILING, FLOOR, and MODULO in line (a REAL MODULO through MTHRTL's AMOD);
  COMPLEX(16)'s ABS, SQRT, EXP, LOG, SIN, COS, and powers FTNRTL's over MTHRTL's H routines (the
  author's answer 1); the model functions exact on each VAX format's fields, EXPONENT and FRACTION
  in line, the rest FTNRTL's by format, an out-of-range result a real overflow.
- **TRANSFER** (`sema/transfer.go`, `ir/lowertransfer.go`): bytes moved, never as MOLD's type, the
  tail zero (the author's answer 5); folded of constants.
- **Subroutines** (`sema/clocksubs.go`, `ftn_system.mar`): DATE_AND_TIME with
  `SYS$TIMEZONE_DIFFERENTIAL` (`lnm/timezone.go`, the host's offset, the author's answer 4),
  SYSTEM_CLOCK in hundredths, RANDOM_NUMBER on MTH$RANDOM with FTNRTL's seed, first 1234567, and
  RANDOM_SEED (the author's answer 2). FTNRTL is at GSMATCH 1,30.
- **Programs:** `testdata/fortran90`'s `keywords`, `charfns`, `numfns`, `model`, `transfer`,
  `clockrand`, `textfmt`, and `calendar`, the same on gfortran (all 93 of the corpus); govax's own
  `modelvms`, `transfervms`, and `clockvms`; FTNRTL's entries from MACRO by
  `TestFTNRTLIntrinsics`.

FORTRAN-MANUAL.md's section 13 and FORTRAN-INTERNALS.md's section 33 describe it; the phase doc's "Where things
stand" lists what it left. The next phase is 109, Fortran 90's I/O.

Phase 109 (done 2026-11-20) is Fortran 90's I/O, in the compiler and FTNRTL, with VAX FORTRAN's
statements unchanged: the control block's bit 4, set for every data transfer statement of a `/F90`
unit, is how FTNRTL knows which language's reading of a shared text a statement wants (the author's
answer 1), since VMS's library, which the oracles hold FTNRTL to, refuses what Fortran 90 accepts.

- **Edits** (`format`, `ftn_format.mar`, `ftn_edit.mar`, `ftn_float.mar`): B, EN, ES, `r/`, G of
  every type, and `"…"` in run-time formats under the flag; BLANK='NULL' by default for an internal
  file and an unopened unit under it.
- **COMPLEX(16)** in every kind of statement.
- **OPEN and INQUIRE**: ACTION=, POSITION=, DELIM=, PAD=, STATUS='REPLACE', READ=, WRITE=,
  READWRITE=; INQUIRE (IOLENGTH=) the compiler's own sum (`sema.IOLength`, `ir`'s `ioLength`).
- **Nonadvancing I/O**: ADVANCE= (a run-time value by `FTN$ADVANCE` and three begin calls; GSMATCH
  1,31), SIZE= through FTN$IO_END's argument, EOR= and IOSTAT= -2; the record kept in the unit
  (`UB_OPENREC`), taken up by the next statement of its direction, ended by any other, with the
  left tab limit; a prompt at a terminal READ (the author's answer 4); PAD= by the flag (answer 3).
- **List-directed and namelist**: quoted and undelimited text, DELIM=, `&GRP` … `/` (answer 2),
  sections and components in namelist names, arrays of derived types in groups.
- **Items by descriptor**: a section, a strided whole array, or a ranked component one FTN$IO_ITEM
  call with a class NCA descriptor (`ITEM_NCA`); sections as internal files and buffers through
  Phase 104's `sequence`.
- **Conditions**: FOR numbers 306 to 310, govax's own (REAWRIFIL, EORDURREA, BADADVANCE,
  NONADVUNIT, RECTOOSHO).
- **Programs:** `testdata/fortran90`'s `edits`, `cplx16io`, `openings`, `advance`, `listnml`,
  `nmlsect`, `ioitems`, `ioitemsvms`, and end to end `journal`, `wordcount`, and `gradebook`, every
  corpus program now also with paging on.

FORTRAN-MANUAL.md's section 13 and FORTRAN-INTERNALS.md's section 34 describe it; the phase doc's "Where things
stand" lists what it left. The next phase is 110, the compiler's usability for Fortran 90.

Phase 110 (done 2026-11-20) is the compiler's tools taught Fortran 90: its survey found `/STANDARD`
judging a Fortran 90 program by FORTRAN-77's tables and missing most of it, `/CHECK=BOUNDS` already
covering sections and descriptors, and assumed-shape loops three times as long as explicit-shape ones.

- **`/STANDARD`** (`sema/standard.go`): `F77` and `F90`, a unit judged by its `/F90` setting when
  neither is given; one walk, each table row carrying the standards that have it
  (`source.Standards`); Fortran 90's source form; `OBSOLESCENT`, B.2's nine features, the five the
  tree shows found by the walk and the rest where sema decides them; a constant expression's
  intrinsics judged by 7.1.6.1. gfortran's `-std=f95` builds of the corpus are the witness. ASSIGN's
  TO in free form fixed.
- **`/WARNINGS`**: INTENTOUTREF at the use; a module's private variables reported unused (its block
  no longer exempt as COMMON); HOSTHIDDEN under DECLARATIONS; UNREAD under UNUSED, by the cross
  reference's mentions (two missed mentions fixed); a name typing an implied DO's variable exempt.
- **Listings**: attributes in the map and cross reference, an allocatable's descriptor named, no `$`
  temporaries, generic names, `OPERATOR(op)`, `ASSIGNMENT(=)`, module procedures, and an internal
  procedure's hosts' names `from HOST`.
- **`/CHECK=POINTERS`**: `ir.Guard` inside the expression (so `.AND.`'s short circuit protects it),
  FTNRTL's `FTN$NOTASSOC` and `FTN$UNALLOCATED`, FOR numbers 311 and 312 (GSMATCH 1,32).
- **The debugger**: the `/DEBUG` table's S, C, and B lines and pointer types; a location scanner
  (`debugger/fortranref.go`) for components, sections, and substrings; pointers followed
  (`%DEBUG-W-NOTASSOC`); module and host names; a routine break after its entry code.
- **Traceback lines**: the compiler's `; TBT$ FORTRAN` marker, and govax's MACRO writing FORTRAN
  line records (`internal/asm/fortranline.go`); under `/DEBUG` the traceback maps MACRO lines through
  the file (`machine/traceline.go`).
- **The optimizer**: an assumed-shape or pointer element's address stepped by its stride (4
  instructions a trip, from 6), and adjacent array assignments and a WHERE's arms of one shape fused
  into one nest (`sema/fusion.go`, `ir/lowerfuse.go`); `optfuse.f90` and `optstride.f90` measure them.

FORTRAN-MANUAL.md's sections 3, 7, 9, 10, and 13 and FORTRAN-INTERNALS.md's section 35 describe it; the
phase doc's "Where things stand" lists what it left. The next phase is 111, the Fortran 90 milestone.

Phase 111 (done 2026-11-22) is the milestone and the close-out. With no Fortran 90 program at hand
(Phase 99's answer 7), the milestone is our own: **fcalc**, a scientific calculator in sixteen
modules and 11,000 lines (`internal/fcalc/src`), with expressions over a value type of every kind,
complex numbers, vectors and matrices, user functions and recursion, SOLVE, INTEGRATE, DIFF, ROOTS,
TABLE, PLOT, SAVE and LOAD, logs, and command files; built `/G_FLOATING` and written so three
machines print the same digits.

- **Every mode**: `TestFcalcMilestone`, ten builds (`/OPTIMIZE` and `/RECURSIVE` both ways, both
  paging modes, `/CHECK=ALL`, `/DEBUG`), eleven scripts each, the same lines; the listing, cross
  reference, `/STANDARD=F90`, `/WARNINGS=ALL`, and a debugger session on it.
- **gfortran's witness**: `compare.py` builds fcalc three ways (`-O0`, `-O2`, and every check and
  floating trap), all 13 comparisons the same.
- **The VMS round** (`testdata/f90r`): VMS 7.1's MACRO and LINK built FTNRTL, fcalc four ways, and the
  whole Fortran 90 corpus three ways from govax's `.MAR` files, and every run printed govax's output;
  `testdata/tir111` probed VMS MACRO's object records.
- **Bugs fixed on the way**, each with a corpus program or test: `REAL` and `AIMAG` of COMPLEX(8)
  under `/F90`; an INTENT(IN) internal file; a component section under `/CHECK=BOUNDS`; `@(Rn)`'s
  bound; a long host name's internal procedure; inquiries of an INTENT(OUT) dummy; an empty adjustable
  array under `/CHECK`; a literal constant's substring; and from the VAX, a bare `.ASCII` for a
  zero-length text, MACRO's repetition factors (`STA_UB`, `STO_RL`) and LINK's `STO_Rx`, and
  INITIALIZE/CONTAINER's `/HEADERS=` and `/DIRECTORIES=` around VMS's XQP failing on an ods2 index
  file extension header.
- **A tool**: SYS$SYSTEM:FCALC.EXE built into govax and committed (`go generate ./internal/fcalc`),
  its sources and BUILDFCALC.COM on the system volume, `FCALC` in SYLOGIN.COM, HELP FCALC read by
  fcalc's own HELP through LBR$OUTPUT_HELP.
- **Documentation**: FORTRAN-MANUAL.md's section 13 finished, with "What Fortran 90 isn't here", and USERS-GUIDE.md's Appendix E,
  rebuilding the system's parts from source; FORTRAN-INTERNALS.md finished, with a contents list and
  section 36, fcalc as a whole program.

With Phase 111 the Fortran 90 program is done: Fortran 90 compiles in the same compiler as VAX
FORTRAN, `/NOF90` leaving every old program's MACRO unchanged; 117 corpus programs and 5 of modules
run in every mode, on gfortran, and on VMS. Its "Where things stand" is the program's follow-up
list. At the close-out the author answered Phase 99's question 2 with a go, and widened Phase 112
into the Fortran errata: a whole to-do list of what both Fortran programs and their tools left,
Fortran 95's additions among it, with resolved items marked in the docs that still listed them. At
the survey's review the author split it: Fortran 95 is Phase 112, the errata Phase 113, and
`CONVERT=` Phase 114.

Phase 112 (done 2026-11-23) is Fortran 95, compiled under the same `/F90` as Fortran 90 (no F95
mode; `/STANDARD=F90` judges by Fortran 90 with Fortran 95's additions). Its survey read the HP
Fortran manual's additions whole, with nine probe programs built by gfortran `-std=f95`
(`testdata/f95`); there is no VMS probe, there being no VAX Fortran 95.

- **Syntax and recovery**: PURE and ELEMENTAL beside RECURSIVE in any order; FORALL's statement and
  construct; END INTERFACE's generic name; named WHERE; a unit's header read past a prefix word it
  doesn't know (UNRECPREFIX), so the unit keeps its structure.
- **Zero-sized explicit-shape arrays** under `/F90`, each empty dimension kept as (1:0).
- **`NULL()`** where a pointer's value goes, context-typed, with MOLD= for generics; a fix to
  generics with pointer dummies.
- **Default initialization**: initial values for objects that exist once, `Unit.Defaults` at every
  entry for a subprogram's other locals, INTENT(OUT) dummies, and values, and after ALLOCATE; SAVE of
  a derived type's object allowed; the module text carries the defaults.
- **PURE**: the constraints checked where the analysis already looks (`checkIntentIn`'s
  `pureDefines`), PURE interfaces, specification functions.
- **ELEMENTAL**: a reference with arrays a `FuncRef` the scalarizer reaches into, elemental CALLs,
  generics exact first, elemental defined operators and assignment, in WHERE too.
- **FORALL**: the statement and construct in a scope of their own, in turn when nothing read
  overlaps the target, else through temporaries of the index set's shape; nested FORALLs, WHERE
  inside, pointer and defined assignment, masks the body changes.
- **WHERE inside WHERE** and masked ELSEWHERE, each mask computed when reached under a chain of
  masks; F95ONLY retired.
- **The intrinsics**: MAXLOC and MINLOC with DIM=, CEILING's and FLOOR's KIND=, CPU_TIME
  (FTNRTL's `FTN$CPU_TIME_x`, GSMATCH 1,33); **FTNRTL's** zero widths and namelist comments under
  the F90 flag.
- **The tools**: Fortran 95's obsolescent list and its deleted features (`%FORT-I-DELETED`) under
  `/STANDARD=F90`; cross references with PURE/ELEMENTAL and FORALL indexes.
- **Programs end to end**: ten corpus programs, and `modules/colony`, Conway's Life using every
  addition together; gfortran prints the same.

FORTRAN-MANUAL.md's section 13 (a "Fortran 95" part among the rest), HELP FORTRAN, and FORTRAN-INTERNALS.md's
section 37 describe it; the phase doc's "Where things stand" lists what it left. The next phase is
113, the errata. At the review of its refreshed survey (2026-11-23) the author took Phase 112's
FORALL NOTIMPLs into it, and split the compiler's other remaining NOTIMPLs, which Phase 113 had
left not planned, into Phase 115, so the phases stay alike in size.

Phase 113 (done 2026-11-25) is the errata of both Fortran programs and their tools: a survey
(Part A) that gathered every phase doc's follow-up list, DEVIATIONS.md, the manual's lists, the
compiler's NOTIMPLs, and the oracles' differences into one to-do list, each item given a place,
and the part the author chose done, each with a test.

- **The compiler**: Fortran 90's cheap NOTIMPLs (a DIM= or ORDER= known only at run time, an array
  BACK=, COMPLEX(16) to the reductions, CHARACTER of length zero, a statement function of a derived
  type, TRANSFER to a CHARACTER MOLD of run-time length); PURE's and ELEMENTAL's remaining rules;
  Phase 112's FORALL NOTIMPLs, by recording a FORALL's stores and playing them back, all but one;
  `/STANDARD`'s short spellings, a typed intrinsic's cell, floating short literals (`S^#1.5`),
  CHARACTER constant formats compiled as FORMATs are, and the definition modules to USE
  (`USE STARLET_SSDEF`).
- **The tools**: MACRO's positional `PROG+LIB/LIBRARY`, an object for a module with errors (and LINK
  refusing it, as VMS's), every undefined symbol, a register in data and `.WARN`/`.ERROR`/`.PRINT`
  as VMS's; LINK's options file by logical name, the image's symbol tables compared with VMS's, and
  NONPICREF; the debugger counting FORTRAN's lines and taking a component after subscripts, then
  made VMS 7.1's in a round of eleven sessions (scopes, registers as locations, operands,
  eventpoints, interrupted steps, SOURCE, EXIT and QUIT).
- **The libraries and services**: LIB$INITIALIZE as the LIB$ manual's chapter 7 has it (LINK's
  initialization list, govax's own routine; the old `SHARE$name_INITIALIZE` call gone); STR$'s
  arithmetic; the UTC services, `$GETCHN`, and `$GETDEV`; VMS's own LIBRTL.EXE running on govax,
  once a shareable image's transfer address was no longer called as its initialization.
- **Housekeeping**: a full volume's messages, COPY quiet without `/LOG`, PURGE's `/KEEP`, DELETE's
  DELVER, the deviations copied twice, every command a grammar parses given a handler
  (`TestNoCommandWithoutHandler`).
- **The probe round**, two sessions on VMS 7.1 (`testdata/err113`, `str113`, `svc113`, `dbg113`,
  `for81`'s rounds 3 to 3c, FTN86's round 6, F90R's round 3), and its fixes: FTNRTL's user PC,
  associated variable, current record, segment words, and the terminal's 133 characters; RMS's
  REWRITE of a fixed-length record (lost to the block cache), a short last record, and sequential
  files' extension size; ods2's index file growing as VMS's and HEADERFULL in place of an extension
  header; DCL's file parameters checked as VMS's; COPY/CONTIGUOUS and INITIALIZE/CONTAINER's
  `/MAXIMUM_FILES` and `/EXTENSION`.

USERS-GUIDE.md, HELP, and FORTRAN-INTERNALS.md's section 38 (what a second look found) describe it; the
phase doc's "Where things stand" lists what it left: `CONVERT=` (Phase 114), the compiler's other
NOTIMPLs (Phase 115), and the questions for a next VMS round.

## FORTRAN CONVERT= (Phase 114)

Phase 114 (planned 2026-11-22, the survey accepted by the author 2026-11-29; done 2026-11-29) is
OPEN's `CONVERT=` other than NATIVE: unformatted records' numbers converted between the VAX's
formats and other machines', reading and writing, in sequential, direct, and keyed I/O.

- **The survey** ran VMS's FORRTL.EXE over govax as a black box and found it converting each
  floating item by calling LIBRTL's `CVT$CONVERT_FLOAT` (documented in the VSI LIB$ manual),
  reversing integers itself, and taking `FOR$CONVERTnnn` over OPEN's keyword.
- **The probe**, `testdata/for114`: 1,321 calls of the routine and 80 FORRTL cases on VMS 7.1,
  then FORRTL over govax's routine for FLOCONFAI's signal and a second round of direct and keyed
  cases. It found a keyed READ's key going to RMS unconverted.
- **The routine**: `vaxfloat`'s foreign formats (IEEE S, T, X, IBM, CRAY) and rounding to any
  format in any mode; `librtl/cvt.go`, every one of the 1,321 rows VMS's.
- **FTNRTL**: the unit's conversion from OPEN or `FOR$CONVERTnnn`, INQUIRE's answer, each item
  converted in FTN_UNFORMATTED, FLOCONFAI with the routine's status; DEFINE FILE's units too.
- **The programs**: `testdata/fortran/convert.for` and `testdata/fortran90/convert.f90` (gfortran
  the same), run on VMS 7.1 in `testdata/ftn86`'s round 7 and `testdata/f90r`'s round 4, which
  printed govax's output in every build.

FORTRAN-MANUAL.md's section 7 and USERS-GUIDE.md's Appendix B, HELP FORTRAN, and FORTRAN-INTERNALS.md's section 39 describe it;
the phase doc's "Where things stand" lists what it left (`/CONVERT` and `CVT$FTOF` by the author's
choice, and the rules no case settled).

## DIFFERENCES (Phase 116)

Phase 116 (planned and done 2026-11-25, the plan accepted by the author the same day) is VMS's
DIFFERENCES command, made to print what VMS 7.1 prints for the same files.

- **The probe**: `testdata/dif116`, 859 cases on 659 files in two rounds on VMS 7.1, with 270
  generated pairs for the matching rule and a terminal session at 80 and 132 columns; 796 listings
  came back.
- **The engine**: `internal/diff`, a leaf package: the matching rule fitted to VMS's listings (a
  square search from the first records that differ, the larger side minimized; `/WINDOW` a square
  of that depth moved on a record at a time), what `/IGNORE` leaves out, and every form (merged,
  separated, parallel, change bars, hexadecimal and octal dumps, `/SLP`), the counts, and the closing
  echo with VMS's line breaking. `TestProbeListings` holds 696 listings in milliseconds.
- **The command**: `internal/dclcmd/differences.go`: the names (the second's defaults, the next
  lower version), the messages and statuses (facility 108, `vmsdef/difmessages.go`), the output file,
  the terminal's width, and a user-mode SYS$OUTPUT; DCL gained IVQLOC and MAXPARM as VMS's.
  `internal/console/dif116_test.go`'s oracles hold every section to VMS's run but two cases that
  show each volume's own directory records.

USERS-GUIDE.md's 6.1 and HELP DIFFERENCES describe it; DEVIATIONS.md lists what stays a choice (the
paging qualifiers, left out by the author's choice, and what no case settled); the phase doc's
"Where things stand" lists what it left.

## SUMSLP (Phase 117)

Phase 117 (planned and done 2026-11-25, the plan accepted by the author the same day) is VMS's
SUMSLP batch editor as EDIT/SUM (and govax's own EDIT/SLP), and MACRO/UPDATE, made to write what
VMS 7.1 writes for the same input and update files.

- **The probe**: `testdata/sum117`, 422 cases in two rounds on VMS 7.1 and a terminal session:
  every edit command and its errors, merging, the audit trail and listing, `/HEADER`, record formats
  and long records, 136 round trips through DIFFERENCES/SLP, and MACRO/UPDATE's listings and objects.
- **The engine**: `internal/sumslp`, a leaf package: `parse.go` (an update file's edits, with
  SUMSLP's syntax errors), `Apply` (every file's edits merged and applied in one pass, by rules fitted
  to VMS's output: held inserts, dropped ranges, a range past the end reading the input again), the
  listing's pages, and `/HEADER`'s records. Its tests hold the probe and thousands of random round
  trips in milliseconds.
- **The commands**: `internal/dclcmd/sumslp.go` (EDIT/SUM's names, files, messages, and statuses,
  RMS's with the inhibit bit) and `macroupdate.go` (MACRO's positional `/UPDATE`, with `/LIST` and
  `/OBJECT` positional too); `internal/asm/update.go` is the MACRO listing's audit trail. The
  oracles are `internal/console`'s `sum117*_test.go`.

USERS-GUIDE.md's 6.1 (EDIT/SUM) and section 8 (MACRO's `/UPDATE`) and HELP describe it; DEVIATIONS.md
lists what differs by design (EDIT/SLP, the single reading of an update file) and what no case
settled; the phase doc's "Where things stand" lists what it left.

## The terminal on Windows (Phase 118)

Phase 118 (planned and done 2026-11-29, on the `readline` branch, the plan accepted by the author
the same day) made govax's command line work on a Windows console as it does on macOS and Linux.
At the first prompt, keys weren't echoed until Return: govax's pump read the console with a
blocking `ReadConsoleW` that was always waiting, and readline's switch to raw mode came under it,
taking the echo away from a read that went on in line mode.

- **The library**: `github.com/ergochat/readline`, maintained, in place of chzyer's. Its raw-mode
  switch isn't exported, so raw mode is govax's own (`rawTerminal`; on Unix it keeps output
  processing, which x/term's turns off). Its `SetPrompt` installs a copy of the configuration, so
  govax sets the prompt through a copy it keeps (`promptKeys.setPrompt`).
- **The Windows console**: `cmd/govax/terminal_windows.go` sets the console's modes once for the
  session and never changes them under a read; its reader waits with `WaitForMultipleObjects`,
  taking nothing, then reads key events (`ReadConsoleInputW`), turned into a Unix terminal's bytes
  by `consolekeys.go`. `linediscipline.go`, portable, is the cooked mode's echo and editing for a
  program's read, giving the pump the reads a Unix terminal gives; CTRL/C and CTRL/Y come as keys.
  `GOVAX_KEYTRACE` logs a console's key events. The author's twelve-item checklist passed in VS
  Code's terminal, conhost, and `cmd.exe`.
- **Fixes it found**: a CTRL/C during WAIT left pending, so every later WAIT ended at once (every
  host; `Engine.ForgetCtrlC`, forgotten before each command).
- **The histories**: with `vax.console.history` true, each account's prompt histories are files in
  its login directory (`SYS$LOGIN:GOVAX$HISTORY_DCL.DAT` and its siblings, the account's alone);
  otherwise, as before, host files in `~/.govax`.

USERS-GUIDE.md (the control keys, the line editor, the configuration keys), HELP KEYS, HELP
CONFIGURATION KEYS, and VAX-VMS-INTERNALS.md's 8.8 describe it; the phase doc's "Where things
stand" lists what it left.

*(Resolved in Phase 152: readline and `linediscipline.go` are gone. The Windows console is a
driven line, edited by govax's terminal driver, as every host's terminal is; its reader and
`consolekeys.go` stay, under it.)*

## The PL/I program (Phases 119–137, done 2026-12-03)

Phase 119 (planned 2026-11-29, accepted by the author the same day) lays out a second compiler, built as the
FORTRAN one was. PHASE-119's Part A is the survey, Part B the decisions, and Part C the phases; each
later phase has a skeletal doc.

- **The compiler.** `PLI` compiles DIGITAL's VAX-11 PL/I (the ANSI General-Purpose Subset with
  DIGITAL's extensions; *Programming in VAX-11 PL/I*, 1983, and the *VAX-11 PL/I User's Guide*, 1980,
  with IBM's manual only to settle ambiguity) into an annotated MACRO-32 file. `internal/pli` is a
  package per pass, with a preprocessor pass of its own; PL/I has its own IR and code generator, and
  shares FORTRAN's MACRO writer and instruction list through `internal/macgen`.
- **The library.** PLIGRTL.EXE (GOVAX$PLIRTL.EXE until Phase 135; govax's own, in PLIRTL's role) is MACRO we write (`internal/plirtl`), built by
  govax's own MACRO and LINK, embedded, and on the system volume with its sources; its entries are
  `PLIG$`, distinct from VMS's PLIRTL, and its condition values VMS's `PLI$_`, read from PLIMSG.EXE by a
  probe.
- **The design.** AUTOMATIC storage in each block's frame (every procedure recursive), static links in
  R1 for nested blocks, FIXED DECIMAL on the VAX's packed instructions and pictures on EDITPC, ON-units
  dispatched by a GOVAX$PLIRTL frame handler, non-local GOTO by `$UNWIND`.
- **The milestone.** PCALC, govax's Fortran 90 calculator fcalc rewritten in PL/I, held to fcalc's
  scripts and shipped beside it (Phase 133); then GET and PUT DATA, an IBM feature
  taken up as a govax extension (Phase 134, added 2026-12-01, done 2026-12-02: the name table and
  dispatch, the NAME condition and DATAFIELD, the default list; PLI-MANUAL.md's chapter 19 lists govax's
  extensions), the errata (Phase 135: the NOTIMPLs and deferred items, the probes still to run, and the extensions chosen from IBM's PL/I), COMPLEX data from IBM's PL/I (Phase 136), and a VMS round and the documents finished (Phase 137).
- **Tests.** Fast pass tests in `internal/pli/...`; the corpus `testdata/pli` in shards, no subtest
  over 30 seconds, checked by `tools/testtimes`.

`docs/PLI-MANUAL.md` is the user's manual and `docs/PLI-INTERNALS.md` the guided tour, each begun as a
skeleton; USERS-GUIDE.md's 6.5 points to PLI-MANUAL.md.

**Phase 119** (done 2026-11-30) is the groundwork. The PLI command (`/MACRO`, `/NOMACRO`, `/LIBRARY`,
`+` and `,`; `govax pli`; HELP PLI) runs `internal/pli`'s driver, whose messages are `diag`'s
`%PLIG-` table and whose first pass, `internal/pli/source`, makes the files one text with every
character's position, comments out, and `%INCLUDE 'file';` read in place, four deep at most; the
MACRO file holds the source as comments and assembles to an empty module. GOVAX$PLIRTL
(`internal/plirtl`) has its transfer vector, `PLIG$VERSION`, and `PLIG$STOP`, built reproducibly by
`internal/rtlbuild` (shared with FTNRTL, whose image is unchanged), committed, embedded, and found
last through `internal/builtinimage`'s table, after a logical name, SYS$SHARE, and the host library;
the system volume has it with its sources and BUILDPLIRTL.COM. `tools/testtimes` checks the
30-second rule. PLI-MANUAL.md's chapters 3, 4, 14, and 17 and PLI-INTERNALS.md's sections 1 to 3 are
written.

**Phase 120** (done 2026-11-30) is first light: every pass but the preprocessor and the optimizer, for
a subset (a main procedure, FIXED BINARY and CHARACTER variables with INITIAL, assignment, arithmetic
with IBM's RULES(ANS) derived precision, comparisons and short-circuit `&`/`|`, IF, every DO of the
subset, PUT [SKIP] LIST, RETURN, STOP, `%INCLUDE`), each pass a package with golden tests: `lex`
(keywords are identifiers), `ast` and `parse` (statements told apart by shape), `sema` (one block's
symbols and frame, typed and folded expressions, NOTIMPL naming everything past the subset), `ir`
(routines, frame slots, basic blocks, the DO's expansion, PUT as GOVAX$PLIRTL calls, `Check`), and
`codegen` (storage maps, Sethi–Ullman registers, branches round a BRW). `internal/macgen` holds the
MACRO writer and instruction list FORTRAN and PL/I share, FORTRAN's output unchanged. GOVAX$PLIRTL's
`plirtl_stream.mar` is PUT LIST to SYSPRINT (`PLIG$PUT_BEGIN`, `_ITEM`, `_END`; EDITPC, tab stops, the
terminal's width, an exit handler), GSMATCH 1,2. `testdata/pli` and `TestPLIPrograms` run eleven
programs in both loaders. PLI-MANUAL.md's chapters 2, 13, and 14 and PLI-INTERNALS.md's section 4 are
written.

**Phase 121** (done 2026-11-30) is the whole front end: every statement of VAX-11 PL/I parsed to a
node of its own (forms other PL/Is have, LEFTOUT); every declaration's words merged into an attribute
set (`sema/attrs.go`, one table of Table 7-3) and completed by Table 8-1 after one table of the
manual's conflicts (`sema/complete.go`), so later phases never apply a default; a tree of blocks, the
file block around the external procedures, every name found outward, contextual and implicit
declarations, EXTERNAL declarations held to agree; arrays (virtual origins, strides, the VAX's indexed
mode), structures (levels, LIKE, UNION, members packed, qualified references by `Block.Resolve`,
inherited dimensions), INITIAL (AUTOMATIC as entry code, STATIC as data), `%REPLACE` in the new
`internal/pli/prep`, and every constant-extent storage class (the frame, `$DATA`, `$PDATA`, EXTERNAL
sections of their names, GLOBALDEF, GLOBALREF, VALUE) compiled for the subset's types. The corpus
gains six programs and `testdata/pli/modules` (`TestPLIModules`). PLI-MANUAL.md's chapter 5 and
PLI-INTERNALS.md's section 5 are written.

**Phase 122** (done 2026-11-30) is the preprocessor (`internal/pli/prep`), on tokens between the lexer
and the parser, reading each file and `%INCLUDE` only when control reaches it: every statement of the
1983 manual's Table 20-1 (`%DECLARE` and assignment in ten-digit decimal, CHARACTER(255), and BIT(31);
`%ACTIVATE`/`%DEACTIVATE` with RESCAN; `%IF`, `%DO` groups, forward `%GOTO`; procedures with positional
and STATEMENT keyword arguments, recursive, from `%` statements and program text; `%INCLUDE` of text
library modules by `/LIBRARY`, `PLI$LIBRARY`, and `PLISYSDEF.TLB`; the user's diagnostics; the listing
controls recorded for Phase 132; `%DICTIONARY` an error) and every function of Table 20-2, `VARIANT()`
from the PLI command's new `/VARIANT`. Each token made carries an origin chain back to the name the
programmer wrote. The corpus gains `ppfib`, `activate`, and `prepgen`, and `testdata/pli/variants`
(`TestPLIVariants`) builds a program in variants. PLI-MANUAL.md's chapter 4, PLI-INTERNALS.md's section 6, and
HELP PLI Preprocessor are written.

**Phase 123** (done 2026-11-30) is arithmetic: FIXED BINARY(p,q) with any scale, FIXED DECIMAL(p,q)
on the VAX's packed instructions, and FLOAT BINARY and DECIMAL in F, D, G, and H by Table 8-3 (H only
under the PLI command's new `/G_FLOAT`). `sema/arith.go` is the one table of each operation's result
type (12.4.1's base and scale, IBM's precisions, the 31-digit cap, MIXEDSCALE); constants are exact
(`sema/consts.go`) and fold as the machine computes; every change of kind is a `Convert` node. The IR
lines scales up and computes packed decimal and FLOAT as three-address code with `$Pn` and `$Fn`
temporaries, scaled binary as integers, shifts, and `EMUL`/`EDIV` through `$Q`, and conversions exact
until one truncation or rounding (GOVAX$PLIRTL's `PLIG$CVT_PF` and `PLIG$CVT_FP` between packed and
FLOAT). `**` follows IBM's special cases (exact products, else OTS$POW); the arithmetic and conversion
built-ins are in line or MTHRTL calls, and the 19 mathematical ones MTHRTL's routines of the argument's
format, folded by `internal/mthrtl/mthfn`, MTHRTL's arithmetic moved to a leaf package. PUT LIST writes
every arithmetic type. The corpus gains eighteen programs (financial arithmetic in `ledger`, numerical
methods in `numeric`) and seven variants, six built without and with `/G_FLOAT`, every output worked by an
independent model. PLI-MANUAL.md's chapter 6, PLI-INTERNALS.md's section 7, and HELP PLI Arithmetic are
written.

**Phase 124** (done 2026-11-30) is strings, bits, and pictures: CHARACTER(n) VARYING; BIT(n) aligned and
unaligned, a string of 32 bits or fewer a longword (EXTZV, INSV), a longer one GOVAX$PLIRTL's PLIRTL_BITS;
every conversion of Appendix A between numbers, characters, and bits (`sema/convert.go`, PLIRTL_CONVERT's
`PLIG$CVT_TEXT`, which shares PUT LIST's editing, and five more), warned of when implicit (ASSIGNCVT,
INITCVT, NOTARITH, NOTBIT); PICTURE read and checked by the leaf package `internal/pli/picture`, edited by
an EDITPC pattern made when compiling with fix-ups for Y and T, I, R (PLIRTL_PICTURE), its value read back
by editing it again, which is VALID; the string built-ins (`strfn` folds them, PLIRTL_STRING computes them
with MATCHC, SCANC, SPANC, MOVTC); BYTE, RANK, UNSPEC, and STRING, the last two as pseudovariables too;
strings of a computed length on the stack (`Mem.Deferred`, `SaveSP`/`StackAlloc`/`RestoreSP`). ERROR is
`OTS$_INPCONERR` or `OUTCONERR` until Phase 127. The corpus gains sixteen programs, among them `pictures`
(the manual's pictures), `textproc`, `bitsets`, and `report`, and checks a program's expected warnings
(`name.msg`). PLI-MANUAL.md's section 6.10, PLI-INTERNALS.md's section 8, and HELP PLI Strings are written.

**Phase 125** (done 2026-12-01) is control flow and procedures: every DO form (UNTIL, REPEAT, several
specifications sharing one body) and LEAVE; SELECT, GOTO to labels, label arrays (CASEL), and LABEL values
(two longwords: the statement and the activation's frame); ERROR through `PLIG$ERROR(code)` until Phase 127.
Every begin block and internal procedure is a routine of its own (`OUTER.INNER`, `OUTER.BEGIN$n`), its
caller passing the static link, the declaring block's frame, in R1 (`$LINK`, walked by `frameOf`; `Mem.Frame`).
Parameters are their arguments' addresses (a CHARACTER(*)'s class S descriptor), arguments by reference or
as dummies (DUMMYARG, TOPOLOGY); functions return their values in R0:R1, through a hidden first argument
(by reference or class VS), or for RETURNS(CHARACTER(*)) a class D descriptor and STR$COPY_DX; `F(X)**3`
calls F once (`Shared`); the main procedure's value is `$STATUS`. ENTRY statements are prologues jumping into
the shared body; ENTRY values are two longwords (routine and link), called through `CALLS #n,(Rn)`; several
external procedures may share a compilation. Non-PL/I calls take VALUE, ANY VALUE, ANY, DESCRIPTOR, and
OPTIONS(VARIABLE); an internal procedure passed by value must need no link (NOLINK). The corpus gains eleven
programs (`doforms`, `gotos`, `begins`, `procs`, `args`, `funcs`, `entries`, `recurse`, ...) and the modules
program `mixed`, which links PL/I with MACRO and govax's FORTRAN, both calling back. PLI-MANUAL.md's chapter 7,
PLI-INTERNALS.md's section 9, and HELP PLI Procedures are written.

**Phase 126** (done 2026-12-01) is storage: POINTER and OFFSET values (longwords, = and ^= only), ADDR,
NULL, OFFSET, POINTER; BASED variables, every reference given its locator (`P->X`, `P->Q->X`, or the
declared one at each reference) and lowered through the pointer's value in a temporary; ALLOCATE and
FREE over GOVAX$PLIRTL's new PLIRTL_STORAGE (LIB$GET_VM, a hidden size header); AREA as storage the
program manages (VAX-11 PL/I has no ALLOCATE IN; its first longword zeroed) and OFFSETs that survive
copying it; CONTROLLED generations stacked in the heap behind a static anchor, ALLOCATION; DEFINED
variables with POSITION, by 9.7's rules and VAX-11 PL/I's looser view; REFER in BASED structures, later
members' offsets read from the objects; SIZE, INT, POSINT (and pseudovariables). The corpus gains eleven
programs, among them the User's Guide's Sample Program 18-1 (`arealloc`) and the manual's controlled and
defined examples, and the modules program `common`, sharing EXTERNAL data with govax's FORTRAN COMMON.
PLI-MANUAL.md's chapter 8, PLI-INTERNALS.md's section 10, and HELP PLI Storage are written.

**Phase 127** (done 2026-12-01) is conditions. A probe of VMS 7.1's PLIMSG.EXE (`testdata/pli127`)
gives the PLI facility (30) and its 129 messages' values, which `vmsdef` holds with govax's own texts
and LINK resolves as `PLI$_` symbols. ON, REVERT, SIGNAL, and CALL RESIGNAL() for Table 15-1's twelve
conditions: a block with ON statements has GOVAX$PLIRTL's PLIG$HANDLER at 0(FP) and an ON-unit table at
the top of its frame; each ON-unit is a nested block the handler calls with its establisher's frame as
the static link, searching VAXCONDITION, the condition's own, then ANYCONDITION; ONCODE, ONARGSLIST,
ONFILE, ONKEY from the handler's argument list. Floating faults continue past their instruction (an
instruction-length decoder); a condition raised in an ON-unit searches the frames VMS skips (Figure
17-7). Non-local GOTO, from ON-units and nested blocks and through LABEL values, is PLIG$GOTO over
$UNWIND, each frame's handler seeing SS$_UNWIND. Every main procedure has PLIG$MAIN_HANDLER, PL/I's
default (ERROR for whatever else, UNDERFLOW's zero, a report in PL/I's terms), and FINISH runs once at
STOP, the main procedure's end, a fatal ERROR, or image exit. The interim errors become PLI$_ERROR with
a cause (NOSELECT, CNVERR, ...). The corpus gains nine programs, among them a recursive-descent
evaluator (`evaluate`); PLI-MANUAL.md's chapter 9, PLI-INTERNALS.md's section 11, and HELP PLI Conditions are
written.

**Phase 128** (done 2026-12-01) is stream I/O. A file constant is a file block, an overlaid section named
for the file holding the FCB's address (0 until opened), the declared attributes, the ENVIRONMENT options
IGNORE_LINE_MARKS and DEFAULT_FILE_NAME, and the name; its address is the file's identity, a FILE
VARIABLE's value. GOVAX$PLIRTL gains five modules: PLIRTL_FILE (the FCB, kept for the image's life; OPEN's
attribute merge, TITLE, SYSIN and SYSPRINT by logical name; implicit opening; UNDEFINEDFILE; CLOSE; the exit
handler; a line's record as PRN VFC on a volume, FORTRAN carriage control on a terminal, or plain),
PLIRTL_STREAM (`PLIG$IO_BEGIN`, `_PUT`, `_GET`, `_END`, a statement's 96-byte state in its caller's frame,
RECURSIO, PUT LIST, STRING's own FCB), PLIRTL_GETLIST (fields; the compiled code converts each as a
CHARACTER value of run-time length), PLIRTL_EDIT (format lists compiled as 16-byte entries in `$PDATA`,
computed arguments evaluated once into the frame, a walker with groups and cycling), and PLIRTL_PRINT
(lines and pages, ENDPAGE once a page, its default page, LINENO, PAGENO); GSMATCH 1,23. The parser takes
the bare iteration factor; sema's FORMAT and R expansion. RMS writes and reads a sequential VFC record's
control through RAB$L_RHB, and TYPE shows PRN records as the terminal would. At a terminal each PUT's line
is shown at its end. The corpus gains thirteen programs, with input typed (`name.in`) and output files
TYPEd (`name.type`), among them the manual's PUTE, GETS, GSTR, and PUTL and a paginated `payroll`; PLI-MANUAL.md's
chapter 10, PLI-INTERNALS.md's section 12, and HELP PLI Stream_IO are written.

**Phase 135** (done 2026-12-02) is the errata. Its survey (Part A) went through every NOTIMPL and
deferred item of Phases 119–134; the author chose what to do and split COMPLEX off as Phase 136.
GOVAX$PLIRTL is renamed PLIGRTL, its entries' name, with no alias. DATE and TIME, and the survey's
defects, are fixed. Computed and `*` extents reach whole arrays, arrays of strings, AREA(*) parameters,
CONTROLLED and DEFINED arrays, and AUTOMATIC structures with sized members (structure parameters by
govax's own dope vector); strings of computed length stand in tests and arguments; the small NOTIMPLs
close. IBM's forms come in as extensions, listed in PLI-MANUAL.md's chapter 19 and unused by PCALC: ITERATE,
UPTHRU and DOWNTHRU, DO LOOP, compound assignment, SELECT (e), hexadecimal constants, array expressions
and cross sections, the array, string, integer, and DATETIME built-ins, programmer-named conditions,
CONVERSION with ONSOURCE and ONCHAR (a GET going on after a fixed field), SUBSCRIPTRANGE and
STRINGRANGE. A probe round on the simh VAX (`testdata/pli135`) settled an unwind out of an AST, VMS's
OTS$MULCG and OTS$DIVCG rounding (MTHRTL, FORTRAN, and PCALC now compute a step at a time), and VMS's
116 shared messages. The debugger reaches CONTROLLED, DEFINED, sized, and `*`-bounds variables, outer
levels' registers, and PICTURE deposits; takes a routine by its PL/I name; and lets a procedure's names
hide the file's (a table block of the file's own). A STRING statement left by GOTO gives its storage
back at the next; a flaky link test was a race on the build version. PLI-MANUAL.md (chapters 12.5's FTN$
table, 14, 17, and 19), PLI-INTERNALS.md's section 19, and HELP PLI are brought up to date. What is
left is PLI-INTERNALS.md's 19.13.

**Phase 136** (done 2026-12-02) is IBM's COMPLEX data, a govax extension: the COMPLEX (CPLX) and REAL
attributes on FIXED and FLOAT data of every base, scale, and format, H_floating included; imaginary
constants (`27I`); `+ - * / **`, `=` and `^=`; COMPLEX, REAL and IMAG (also pseudovariables), CONJG, ABS,
and the mathematical built-ins of a complex argument; conversion to and from characters in IBM's form
(`   1.2+0.3I`); LIST, DATA, and EDIT's C item; EXAMINE and DEPOSIT. A complex type is a sema kind of its
own, so every rule that hasn't learned complex values refuses one (COMPLEXUSE). Sema splits complex
values into part expressions with its own `arithmetic`, so FIXED's derived types, scales, and folding
are the real ones (`Pair`, `Part`, `ComplexOp`); a FLOAT product is written in line (OTS$MULCG_R3's value,
Phase 135's P2), a quotient and powers call OTS$DIVC's and OTS$POWCJ's kinds, the functions MTH$Cx.
PLIGRTL gains PLIRTL_COMPLEX (GSMATCH 1,43): the complex H routines MTHRTL lacks, FTNRTL's twins, held
to a 400-bit model, and PLIG$CPOWx with IBM's rules for a base of 0; its conversions and LIST items take
a descriptor of govax's own class 192. P4 wasn't needed: mth77 already holds MTHRTL's complex routines
against VMS. PCALC stays VAX-11 PL/I. PLI-MANUAL.md's 6.11 and chapter 19, PLI-INTERNALS.md's section 20, HELP
PLI EXTENSIONS COMPLEX; corpus `cplxdcl`, `cplxarith`, `cplxfns`, `cplxtext`, `cplxio`, `cplxdemo`
(polynomial roots and an FFT), and the variant `cplxfmts`.

**Phase 137** (done 2026-12-03) is the close-out and the VMS round. `testdata/pli137`'s `gen.go` makes an
exchange volume of PLIGRTL's sources and every corpus program, module build, variant, and PCALC compiled
by govax's PLI to MACRO (both optimizer settings); `PLI137.COM` has VMS 7.1's MACRO and LINK build
PLIGRTL and every program against it and runs each. `TestPLI137Procedure` rehearses it on govax (in three
shards, under 30 seconds), and `TestPLI137Oracle` holds govax's log to VMS's, a message compared by its
identification, every difference listed with its reason. Three rounds ran on the simh VAX. Round 1 found
a GOTO out of an ON-unit unwinding too far (VMS's `$UNWIND` doesn't count the frames between a handler
and its establisher while a second condition is active; govax's now counts as VMS's, and
PLIG$$UNWIND_TO unwinds in two steps; GSMATCH 1,44), a file's name in a message passed as `!AD`, and an
OFFSET set by ALLOCATE unconverted. Round 2 found that a condition raised in an ON-unit main established
skips main's handler (NESTED_HANDLER now does ENDPAGE's, FINISH's, and NAME's defaults); RECID's block
read looped and filled the volume. Round 3's probe BLK137 settled that read: VMS's `$READ` moves whole
blocks but stops RAB$W_RSZ at the end of file's byte, so a short last block is a short record; and
`$OPEN` with FAC=BIO alone has no read access. govax's RMS now does both. PLI-MANUAL.md and PLI-INTERNALS.md
were finished (every chapter, PLIGRTL's 87 entries, a map of the source, section 21 on the round), and
`tools/testtimes` holds every PL/I test under 30 seconds. Left: PLIMSG's texts, UNDERFLOW's default in
main's ON-unit, TYPE of a print file into a batch log, the traceback's routine names, a comparison of
VMS's objects with govax's MACRO's.

## File selection (Phase 139)

Phase 139 (planned and done 2026-12-03, its survey reviewed by the author the same day) gives every
file command VMS gives them the file selection qualifiers, `/BACKUP`, `/BEFORE`, `/BY_OWNER`,
`/CREATED`, `/EXCLUDE`, `/EXPIRED`, `/MODIFIED`, and `/SINCE`, with `/CONFIRM`: APPEND, COPY,
DELETE, DIRECTORY, PURGE, RENAME, SEARCH, SET DIRECTORY, SET FILE, SET SECURITY, SHOW SECURITY,
SUBMIT, and TYPE (PRINT, which govax lacks, waits for one).

- **The selection**: `rms.FileSelection` (`internal/rms/selection.go`), applied to each walk's
  matches, a header read only for an owner or a date; `dclcmd.FileSelection` reads the qualifiers'
  values; `rms.Confirmer` asks `/CONFIRM`'s questions. BACKUP and SET SECURITY moved onto it, BACKUP
  keeping its own rule for a date never set (`NeverSetBefore`).
- **The probe**: `testdata/sel139`, 157 cases and 18 at the terminal on VMS 7.1, its files made a
  WAIT apart with the times between kept as marks. It settled the rules (a date never set selected by
  neither `/SINCE` nor `/BEFORE`; QUALMISS and CONFQUAL; `/EXCLUDE`'s devices, versions, and
  directories; PURGE's counting, the newest version always counted), each command's word when
  nothing is selected (most say nothing), and `/CONFIRM`'s questions. `TestSel139Probe` replays it and
  holds each case to VMS's, the cases still answered otherwise listed with their reasons.
- **Found on the way**: WAIT now moves the deterministic clock; the utilities' success status is
  SS$_NORMAL, DIRECTORY's nothing found RMS$_FNF; TYPE and COPY take a list; COPY ends `/LOG`
  with NEWFILES; SET FILE/PROTECTION/LOG says PROTECTED; SET FILE/EXPIRATION_DATE and
  BACKUP/RECORD were added.
- **New commands**: SEARCH (`/MATCH`, `/WINDOW`, `/EXACT`, `/NUMBERS`, `/FORMAT`, ...), SET
  DIRECTORY (`/VERSION_LIMIT`, `/OWNER_UIC`), and APPEND (`/NEW_VERSION`).
- **Round 2** (`sel139c.com`, its log `TestSel139Round2`'s oracle) settled what round 1 left, and
  subtask 14 made govax do it: COPY concatenates several inputs into one output (and
  `/NOCONCATENATE`), with VMS's version rule; every header change revises a file once; DCL matches
  a qualifier or verb past four letters by its first four, keywords by prefix, an unknown keyword
  IVKEYW; DIRECTORY/DATE's keywords; the statuses, SEARCH's, APPEND's, and SET DIRECTORY's
  details; DCL's field assignments (`X[8,8] = 7`, `X[0,2] := OL`); SET FILE/VERSION_LIMIT.

USERS-GUIDE.md's 6.1 ("Choosing files") and HELP describe it; DEVIATIONS.md's Phase 139 entry lists what
the probes found that govax still does otherwise (a directory file's revision count,
APPEND/NEW_VERSION's, round 1's C07); the phase doc's "Where things stand" lists what it left.

## Process accounting (Phase 140)

Phase 140 (planned and done 2026-12-03, its plan reviewed by the author the same day) makes a
process's CPU time the time the machine spent running it. Before, process 1 was charged the system
time that passed while it was current: with the host's clock, the whole session.

- **The busy-time meter** (`cpu/busy.go`): `Engine.BusyTime` moves only while instructions run. On
  the quantum clock it counts the ticks instructions made; on the hardware clock it is a stopwatch
  from `BeginRun` to `EndRun`, paused (`PauseBusy`) over the scheduler's sleeps, terminal reads, a
  console command an image asks for, and a subprocess's DCL. A pause belongs to the run it began
  in, so an image run by a paused-over command is counted.
- **Charging** (`corevms/showsys.go`): `accountTime` charges busy time to the current process, at
  each scheduling call and each change of the current process. A login restarts the count, which
  takes the boot off process 1.
- **The null process** is a record (NULL, index 0, priority 0): its time is the uptime less what
  processes were charged. SHOW SYSTEM doesn't list it, as VMS's doesn't; `--stats` shows it.
- **Commands that are Go code, and host programs, charge no process** (the author's decision).
- **A lone waiting process** is no longer charged for the scheduler's retries of its wait on the
  hardware clock (`idleNap`).
- **The interactive console's clock defaults to the host's** (`cmd/govax/clockdefault.go`);
  scripts, pipes, one-shot commands, and tests keep the instruction-count clock.

USERS-GUIDE.md (LOGOUT/FULL, `--stats`, the clock's default) and VAX-VMS-INTERNALS.md (7.6) describe
it; DEVIATIONS.md's Phase 140 entry lists where govax's accounting differs from VMS's.

## DCL API support (Phase 142)

Phase 142 (planned, reviewed, and done 2026-12-03) lets a VAX program use DCL's parser as VMS
programs do. The probe (`testdata/cli142`) ran twice on VMS 7.1; govax answers 166 of round 1's 173
cases and 27 of round 2's 29 as VMS did, the rest listed with their reasons.

- **One grammar model, two readers.** The CLD reader (`dcl.ParseCLD`) reads VMS's command
  definition language into the model govax's `.dcl` grammars use, with the Command Definition
  Utility's checks and messages (`vmsdef/cdumessages.go`). The model gained labels, REQUIRED apart
  from a prompt, defaults, BATCH, placement, syntax inheritance, DISALLOW expressions, keyword
  values, and CLD's value types; the `.dcl` dialect takes each where it doesn't change an existing
  grammar's meaning. The grammar's `/ID` values, from eVAX, are gone and refused.
- **The CLI$ routines.** Each process's DCL keeps its last parse, which `dcl.Query` answers
  `CLI$PRESENT` and `CLI$GET_VALUE` from with VMS's statuses and cursors. The routines are shims in
  govax's own `CLI$INTERFACE` module, which LINK takes before STARLET.OLB's. `CLI$DCL_PARSE` (a
  callback shim: prompts, continuations, a missing parameter's prompt) and `CLI$DISPATCH` (a tail
  call to the verb's ROUTINE) parse a program's own commands.
- **Image verbs and SET COMMAND.** A grammar entry may name an image (`/image=`, CLD's IMAGE), which
  DCL runs as MCR does once the command parses. SET COMMAND adds verbs to a per-process overlay of
  the system grammar (/REPLACE, /DELETE, /NOOUTPUT, /LISTING); `/OBJECT` writes a table in govax's
  own format (definitions as text behind a `GOVAXCLD` header, a vector of ROUTINE addresses) in
  psect CLI$TABLES. `/TABLE=file` and `/OUTPUT=file` are refused.
- **The languages.** PL/I's `%INCLUDE CLI$PRESENT;` and the rest, `$CLIMSGDEF` in PL/I and FORTRAN;
  the Utility Routines manual's Example 4-1 runs as printed. `SYS$SYSROOT:[SYSHLP.EXAMPLES.CLI]`
  holds LEDGER, a complete example in PL/I.

USERS-GUIDE.md (SET COMMAND, 11's "Commands of your own"), PLI-MANUAL.md (12.6), FORTRAN-MANUAL.md, and
VAX-VMS-INTERNALS.md (10.9) describe it; DEVIATIONS.md's Phase 142 entry lists where govax differs
from VMS and the rules still unconfirmed.

## The multiuser program (Phases 141, 143–151, done 2026-12-07)

The multiuser program makes govax a VMS system that several people use at
once. With `govax --multiuser <port>`, each user connects over SSH, is
authenticated against the authorization file, and receives an interactive
process with a terminal, `TTcu:`, of its own. The terminal that govax was
started at becomes the operator console, `OPA0:`. Without `--multiuser`,
govax remains the single-console system that it was, and no oracle test
changes.

[Phase 141](PHASE-141%20-%20multiuser.md) holds the plan for the whole
program: the survey (Part A), the 16 decisions (Part B), the phases and
their subtasks (Part C), the probes, and the review of 2026-12-03. Each
later phase doc refers to it and begins with a survey that brings the plan
up to date.

### Phase 141: terminals as objects (done 2026-12-05)

Phase 141 made the terminal an object, without changing what single-user
govax does:

- **Terminals** (`corevms/termobj.go`). A `Terminal` is one terminal
  device. The System keeps a table of them by device name. A process has a
  terminal or none, and a subprocess shares the terminal of its owner.
- **Lines** (`corevms/line.go`). A Terminal talks to a `Line`, which
  supplies keys, output, the window size, the terminal type, a hang-up,
  and a wake-up. cmd/govax wraps the host terminal as `hostLine`, and
  tests use `VirtualLine`.
- **Reads per terminal.** Each Terminal has its own input buffer and read
  queue, so a read of one terminal never waits behind a read of another.
  The idle wait for a key ends when a line calls its wake-up.
- **Holders and channels.** A Terminal belongs to the job of the process
  that was created on it, and finds the attached process through that
  job. A `$QIO` on a channel to a terminal device reaches the Terminal for
  that device. A terminal device with no Terminal is offline.
- **Names.** The terminal name of a process comes from its Terminal. The
  console can be named OPA0 (`Machine.SetConsoleDevice`), and the
  process-permanent names, JPI$_TERMINAL, SHOW PROCESS, OPCOM, and RMS
  follow. RMS asks the process whether a device is its terminal instead
  of comparing the name with TTA0.
- **Interrupt keys.** Ctrl/C and Ctrl/Y belong to the terminal at which
  they were typed, and reach only the ASTs that are enabled on channels to
  that terminal. The engine keeps its single key as the way the console
  stops a run.

VAX-VMS-INTERNALS.md (section 7.12) describes the terminal objects.
DEVIATIONS.md's Phase 141 entry lists the rules that are still
unconfirmed.

### Phase 143: the terminal driver's line editing (done 2026-12-05)

Phase 143 made govax the terminal driver for a terminal whose line pushes
each key, without changing the single-user console:

- **The editor** (`internal/ttline`), a leaf package: VMS's line-editing
  keys with line editing on and off, insert and overstrike, Ctrl/V,
  escape sequences, wrapping, and recall over a supplied list; its echo
  bytes matched to VMS V7.1's by the probe.
- **Driven terminals** (`corevms/driven.go`). A `KeyLine` makes a
  Terminal driven: the head read is armed with the editor, the
  type-ahead (4,096 keys) is taken first, and finished lines go to the
  four read paths unchanged. The `$QIO` read modifiers, timed reads (on
  every terminal), and the keys that act at once.
- **The output queue** (`corevms/outq.go`): CR LF, tabs, wrap, writes
  held during a started read, breakthrough, water marks, Ctrl/S, Ctrl/Q,
  and Ctrl/O.
- **Characteristics obeyed** (`corevms/termchars.go`), read at each arm
  and write; a resized window's size.
- **RECALL** and DCL's recall buffer, on the single-user console over the
  prompt's history too; SET TERMINAL/OVERSTRIKE.
- **The Windows console's** program reads edited by `ttline`.

The probe (`testdata/tt143`) ran on the author's simh VAX and is replayed
by `corevms/probe143_test.go`. The author checked the editing at real
terminal emulators (`tools/ttdriven`) and on Windows. USERS-GUIDE.md
(Line editing, SET TERMINAL, 6.11), HELP KEYS, RECALL, and SET TERMINAL,
and VAX-VMS-INTERNALS.md (7.12, 8.5) describe it. DEVIATIONS.md's Phase
143 entry lists what is unconfirmed, and what waits for DCL on a driven
terminal (Phase 145).

### Phase 144: interactive processes (done 2026-12-05)

Phase 144 gave each user logged in at a terminal a process of their own,
as the VMS job controller and LOGINOUT do, with the single-user console
unchanged but for two new commands:

- **The test harness** (`internal/multitest`): several users logged in at
  once, each on a driven virtual line, with scripts typed when the
  terminal reads, the same on every run.
- **Logins** (`corevms/interactive.go`). `StartInteractive` checks the
  interactive limit and the account's MAXJOBS and MAXACCTJOBS, takes a
  terminal unit (TTA0 onward, idle records from the start, as VMS 7.1
  showed), creates the process as the job controller with `PRC$M_INTER`,
  names it, and starts its DCL.
- **Sessions** (`dclshell/dclsession.go`): the welcome, the last-login
  lines, the home, the login procedures, and commands read from the
  terminal, with Ctrl/Y and Ctrl/C reaching the session's DCL, and four
  driven-terminal details of DCL that the Phase 143 probe found.
- **Logout and hang-up** (`corevms/hangup.go`): the unit freed and the line
  hung up after LOGOUT's report; a line that hangs up deletes its session
  with SS$_HANGUP, its ASTs and reads told.
- **Classes and attributes.** A job is local, remote, batch, or detached,
  which sets its rights, JPI$_MODE, and JPI$_JOBTYPE. A subprocess's
  CREPRC_FLAGS are `PRC$M_CLISPEC`. SHOW PROCESS lists the devices
  allocated.
- **SET PROCESS/NAME** and **SHOW USERS**, with `/FULL`, in VMS 7.1's form.

The probe (`testdata/usr144`) ran at the console of the author's simh VAX;
SHOW USERS is held to its cases byte for byte by `TestShowUsersOracle`,
and SET PROCESS/NAME and the attributes by `multitest`'s tests.
USERS-GUIDE.md (LOGOUT, SHOW PROCESS, SHOW USERS, SET PROCESS), HELP SET
PROCESS, SHOW USERS, and F$GETSYI, and VAX-VMS-INTERNALS.md (7.17)
describe it. DEVIATIONS.md's Phase 144 entry lists what is unconfirmed.

### Phase 145: the system loop (done 2026-12-06)

Phase 145 made `govax --multiuser [address:]port` a system that runs by
itself, with single-user govax unchanged but for SIGTERM and SIGHUP:

- **The idle wait** (`corevms/idle.go`): on the host's clock, one select
  on the System's wake-up and the next timer, so an idle system retries
  its waiters at most 20 times a second; host programs' ends and the
  shutdown raise the wake-up too.
- **The system loop** (`dclshell/runsystem.go`): `RunSystem` parks
  process 1 and steps the engine while any process is computable,
  otherwise waiting as the null process's time; every session's DCL runs
  as the engine enters it.
- **Process 1 as JOB_CONTROL**, detached and hibernating, and **the
  console as a session on OPA0:**, the host terminal raw and driven by
  govax's terminal driver (`cmd/govax/hostkeyline.go`).
- **`--multiuser` and its keys** (`vax.multiuser.maxusers`, `.address`,
  `.hostkey`, `.idle`), the forced host clock, the refusals at start, and
  the S0 capacity check; `%VAX-E-NOTMULTI` for the commands that work the
  machine.
- **Shutdown** (`corevms/shutdown.go`, `dclshell/shutdown.go`): the
  console's LOGOUT asks, the end of its input and SIGTERM or SIGHUP don't;
  the other sessions are told and deleted, the batch jobs ended,
  SYS$MANAGER:SYSHUTDWN.COM run as SYSTEM, and the console session
  deleted last. In single-user govax, SIGTERM and SIGHUP end it as EXIT
  does, so the volumes' writes are no longer lost.
- **The harness's system mode** (`multitest.Options.System`,
  `TestSystemMode`), and end-to-end tests at a pseudo-terminal on macOS
  and Linux (`cmd/govax/shutdown_e2e_test.go`).

USERS-GUIDE.md (A multiuser system, the configuration keys, the exit
status, control keys, line editing, SET TERMINAL, the system volume),
HELP CONFIGURATION, KEYS, LOGOUT, and SET TERMINAL, and
VAX-VMS-INTERNALS.md (7.1, 7.6, 7.18, 11.9) describe it. DEVIATIONS.md's
Phase 145 entry lists what is unconfirmed.

### Phase 146: commands in Go (done 2026-12-06)

Phase 146 kept one user's long DCL command from stopping the others. A
DCL command is Go code that runs while the machine stands still, so
before it, a COPY of many files or a compile held every session until
it ended.

- **The measurements** (`TestCommandTimes`): nearly every command is
  over 5 ms, and most of their time is the host's block I/O. On the
  way, ods2 v0.1.35 writes only the directory block that changes, which
  made RENAME, PURGE, DELETE, and COPY of many files 3 to 10 times
  faster.
- **Yield points** (`dclshell/cmdyield.go`, `rms/yield.go`): a long
  command gives the CPU up in its loops once `vax.command.slice` (20 ms
  by default; every 64th point on the instruction-count clock) has
  passed and another process wants it. A loop that holds a directory
  reads it again after a yield.
- **Offloading** (`dclshell/offload.go`): FORTRAN and PLI compile on a
  goroutine of their own while the process waits in LEF, their file
  reads passed to the process's DCL goroutine (the baton).
- **Session I/O** (`dclshell/sessionio.go`): a session's TYPE/PAGE reads
  its replies at, and pages by, its own terminal.
- **The audit's gates**: SET DEBUG, PRINT, SET RADIX, and SET EDITOR
  are the operator's in a multiuser system (`%VAX-E-NOTOPER`); SET
  VERBOSE is per session; the host's SYSPRV gate is forced on, EDIT
  asks it, and SPAWN/HOST and EDIT are refused at every terminal but
  the console (`%VAX-E-NOTREMOTE`). A SPAWN/HOST/NOWAIT program belongs
  to its session, and ends with it.
- **Fairness** (`multitest/fairness_test.go`): another user's short
  command finishes within a bound during a long COPY and during a held
  compile. On the way, a session's process was found scheduled at base
  priority 0, not its account's 4, and fixed.

USERS-GUIDE.md (A multiuser system: commands for the operator, host
programs, long commands; `vax.command.slice`; EDIT), HELP CONFIGURATION,
EDIT, PRINT, SET, and SPAWN, and VAX-VMS-INTERNALS.md (7.11, 7.18, 7.19)
describe it. DEVIATIONS.md's Phase 146 entry lists what is unconfirmed.

### Phase 147: SSH (done 2026-12-06)

Phase 147 let users log in to a multiuser system over the network, with
any SSH client.

- **The listener** (`internal/sshline`, the only importer of
  `golang.org/x/crypto/ssh`): one session a connection, a pty or none,
  window changes, every other request refused; limits before login (60
  seconds, 10 pending, 3 from an address); the ssh package's supported
  algorithms only; keep-alives. A connection becomes a `KeyLine`, and
  the system loop serves its login (`System.PostLogin`), so no
  goroutine but the machine's touches the machine.
- **The host key**: Ed25519, made on first use at mode 0600, its
  fingerprint shown at every start.
- **Passwords**: checked against the authorization file, read afresh;
  Argon2id one at a time, a decoy hash, and a 2-second delay, so a
  client learns nothing of which accounts exist. Break-in evasion has
  the *Guide to System Security*'s rules and the LGI_ parameters.
- **Closing**: exit statuses, keep-alives, and `vax.multiuser.idle`,
  which counts only a read waiting at the terminal.
- **`--headless`**: a system with no console, its log on standard
  output, shut down by a signal. It found a scheduler bug (a reschedule
  that found no one cleared the request), fixed.
- **EDIT at an SSH terminal**: `internal/hostpty` runs the editor on a
  host pseudo-terminal that the line relays; EDIT and SPAWN/HOST at the
  console run offloaded, so the system no longer stops for them.
- **The security review**, in the phase doc, with an unprivileged
  user's probe kept as a test; it fixed the algorithms and a batch job's
  being lent the console's terminal.

USERS-GUIDE.md (A multiuser system: logging in with an SSH client,
accounts, break-in evasion, security, a system with no console), HELP
GOVAX MULTIUSER, EDIT, SPAWN, and CONFIGURATION, and
VAX-VMS-INTERNALS.md (7.18, 7.19) describe it. DEVIATIONS.md's Phase
147 entry lists what is unconfirmed.

### Phase 148: volumes among users (done 2026-12-06)

Phase 148 gave each mounted volume an owner, as VMS does, so that users
of a multiuser system can keep volumes to themselves or share them.

- **Four kinds** (`rms.Ownership`): system (`/SYSTEM`, SYSNAM), group
  (`/GROUP`, GRPNAM), shared (`/SHARE`), and private, the multiuser
  default, whose device MOUNT allocates to the job. Each MOUNT and
  MOUNT/SHARE counts, and the volume lasts until the last is
  dismounted. `DISK$label` goes in the system, group, or job table.
- **Reach**: only a private volume is kept from other jobs
  (`RMS$_DNR`), unless they hold SHARE, which also lets `$ASSIGN`
  reach another's allocated device.
- **DISMOUNT** takes one mount: the job's own, or with SYSNAM or GRPNAM
  the system or group mount; `/ABORT` takes them all. A job's end takes
  every mount it made; a subprocess's private volume passes to its
  master.
- **ALLOCATE and DEALLOCATE** (`/GENERIC`, lists, a unit chosen by
  controller, `/ALL`), and SHOW DEVICE and `$GETDVI` (`MOUNTCNT`, `PID`,
  `REFCNT`, `TRANSCNT`, `LOGVOLNAM`, `SHR`) as VMS reports them.
- **Users' RAM disks**: an ordinary user may define RAM disks within
  `vax.ramdisk.user`, allocated to the job and released when it ends,
  or with its last mount if other jobs still have it mounted.
- **The probe** (`testdata/vol148`), run on VMS 7.1 with batch jobs as
  the second job and user, settled the rules; `TestVol148Oracle`
  replays it.

USERS-GUIDE.md (MOUNT and DISMOUNT, ALLOCATE and DEALLOCATE, SHOW
DEVICES, RAM disks on a multiuser system), HELP, and
VAX-VMS-INTERNALS.md (8.1, 9.2, 9.14) describe it. DEVIATIONS.md's
Phase 148 entry lists what is unconfirmed.

### Phase 149: the debugger in any process (done 2026-12-06)

Phase 149 gave each process with a command interpreter a debugger of its
own, as VMS does, and made the machine debugger a separate, privileged
command, so that users of a multiuser system can debug their programs
side by side.

- **A session and a target** (`internal/debugger`): every command is one
  piece of code over either the machine target (the whole machine in
  kernel mode) or a process target (one process's image, registers, and
  memory as the image reaches it).
- **The process debugger** runs on the process's command interpreter as a
  coroutine of the process: each instruction is run when the scheduler
  gives the process the CPU, and the other processes run while it waits
  at `DBG>`. Eventpoints are checks at the process's own instruction
  boundaries, not BPTs, so a breakpoint in a shareable image stops only
  its process. RUN/DEBUG and images linked /DEBUG work in a session, a
  subprocess, and a batch job.
- **Protection**: memory is read and written in user mode; system space
  is `NOACCESSR`, a shared page `NOACCESSW`; DEPOSIT PSL reaches only the
  PSW.
- **SYSDEBUG** (and `DEBUG/SYSTEM`), with CMKRNL, is the machine
  debugger, with the `SYSDBG>` prompt, govax's machine commands, and
  DBG$HELP.HLB's SYSDEBUG module; DEBUG, in single-user govax too, is the
  VMS debugger, with the DEBUG module, generated from SYSDEBUG's. In a
  multiuser system SYSDEBUG is the operator's, at the console, and
  freezes the machine at its prompt.
- **Ctrl/Y** interrupts a program to DCL's prompt in every process, as on
  VMS, and DEBUG there takes the image under the debugger. Single-user
  Ctrl/Y no longer ends govax.
- **Tests**: `TestDebuggersSideBySide` (three users and the operator),
  and `TestProcessDebuggerSessionOracle`, which replays every debugger
  probe session in a session's debugger and found two bugs (lost output
  under load, R0 at an image's start).

USERS-GUIDE.md (chapter 12, Debugging in a multiuser system; control
keys), HELP DEBUG, SYSDEBUG, and KEYS, and VAX-VMS-INTERNALS.md (7.13,
7.21) describe it. DEVIATIONS.md's Phase 149 entry lists what is
unconfirmed.

### Phase 150: operators and users (done 2026-12-07)

Phase 150 let the operator and the users of a multiuser system reach
each other, as on VMS 7.1, whose bytes a probe of one console session
(`testdata/opr150`) recorded.

- **Broadcasts** (`corevms/broadcast.go`): `$BRKTHRU` reaches the
  caller's terminal, a named one, a user's, every user's, or every
  terminal, as a driver write that breaks through a line being typed and
  writes it again after the message. NOBROADCAST and SET BROADCAST's
  classes refuse it, counted in the IOSB. govax's own notices (REPLY's
  and OPCOM's messages, SUBMIT/NOTIFY, SPAWN/NOTIFY, the shutdown
  warning, Ctrl/T) are broadcasts of VMS's classes, each on a row of its
  own.
- **REPLY and OPCOM**: REPLY's messages with OPER; OPCOM per terminal,
  the console enabled from the start and any terminal by REPLY/ENABLE
  for its session; REQUEST, with /REPLY's numbered requests answered by
  REPLY/TO, /PENDING, and /ABORT, and the Ctrl/C dialogue; the operator
  log file, `SYS$MANAGER:OPERATOR.LOG`, with REPLY/LOG and /NOLOG; the
  SSH listener's break-in events as security alarms.
- **SET LOGINS/INTERACTIVE**, the limit apart from the terminal units,
  OPER's accounts past it.
- **SHOW TERMINAL**, with `/BRIEF` and `/PERMANENT`, and each terminal's
  permanent characteristics (SET TERMINAL/PERMANENT, IO$_SETCHAR), which
  a session's end returns to; SET TERMINAL/DEVICE_TYPE's VT100 defaults.
- **Ctrl/T's status line** at every driven terminal.
- **Tests**: `internal/multitest`'s tests of each, and
  `TestOpr150Oracle`, which types the probe's script and tt143's E01,
  G01, G02, and H02 at a multiuser console and holds every piece of
  output to VMS's, 16 differences listed with their reasons.

USERS-GUIDE.md (Messages between the operator and users, SET LOGINS,
SHOW TERMINAL, SET BROADCAST and SHOW BROADCAST, REPLY, REQUEST, Ctrl/T),
HELP REPLY, REQUEST, SET BROADCAST, SET LOGINS, SHOW BROADCAST, and SHOW
TERMINAL, and VAX-VMS-INTERNALS.md (7.20) describe it. DEVIATIONS.md's
Phase 150 entry lists what is unconfirmed, and three differences that
are open.

### Phase 151: the milestone and close-out (done 2026-12-07)

Phase 151 met the program's milestone, ran its last probe, measured it
under load, and finished its documents.

- **The milestone**, twice: `TestMilestone` on virtual lines
  (`internal/multitest`) and `TestSSHMilestone` over SSH on the loopback
  (`internal/sshline`, with `-race`), sharing one script
  (`multitest/milestone.go`, programs in `testdata/mu151/milestone/`).
  Four users log in as different accounts; each compiles, links, and
  runs a FORTRAN, PL/I, or MACRO program; two exchange messages through
  mailboxes; all append to one shared file under record locks; one
  computes while another types, whose command comes back within the
  computing process's quantum; one mounts a private volume, gone at
  logout; and the operator broadcasts, lists the users, and shuts down.
  It found two faults, fixed: a woken session didn't preempt between the
  system loop's bursts, and a session's DCL yielded after each command
  at its terminal.
- **SET PASSWORD**, the command a remote user needed, in VMS's order and
  messages.
- **The probe** `testdata/mu151`, 36 cases at the simh VAX's console,
  run by the author: some twenty of the program's unconfirmed rules
  settled, half confirmed and half fixed (an idle terminal unit's
  `$QIO` and OPEN, the line editor's echo, the debugger's CALL and
  Ctrl/C, REPLY's answers, SET TERMINAL/PERMANENT, OPERATOR.LOG's first
  and last records), held by `TestMu151Oracle`.
- **Load** (`TestLoad`, `GOVAX_LOAD=1`): eight SSH users, four
  computing, a short command's median 0.5 to 0.7 ms and worst 1.4 ms on
  the author's machine, against targets of 100 and 250 ms;
  PERFORMANCE.md has the study.
- **One footing** (the program's question 7): decided by the author and
  planned as Phases 152 and 153, done before this phase's documents.
- **The documents**: USERS-GUIDE.md's "Running a multiuser system", an
  administrator's walkthrough in ten steps; an overview at the start of
  VAX-VMS-INTERNALS.md's 7.18; HELP GOVAX MULTIUSER; README.md's two
  modes. Writing the walkthrough found that BACKUP from `[000000...]`
  stopped at BADBLK.SYS; a file a save can't read is now READERR, and
  the save goes on.
- **DEVIATIONS.md**: each of the program's entries says what it keeps
  and why, and the Phase 151 entry lists the rules that need several
  logins, for a probe round on a VMS that permits them.

What the program left is the phase doc's "The program's follow-up
list": a few fidelity gaps (DCL's OPEN of a mailbox, CONFLICT for the
grammar's DISALLOWs, SET VOLUME), robustness and speed (LIBRARY's claim,
a volume repair, the process debugger's GO), untested debugger paths,
Phase 141's future work, and the author's hands-on checks of the
milestone and the walkthrough.

## One footing (Phase 152)

Phase 152 (planned, reviewed, and done 2026-12-07) settled the multiuser
program's question 7, by the author's decision at Phase 151's subtask 8:
single-user govax shouldn't feel different from multiuser except in what
belongs to multiuser itself. Its doc,
[PHASE-152 - one footing](PHASE-152%20-%20one%20footing.md), has the
survey, the decisions (D.1 to D.11), and the log.

- **The console at a terminal is a driven line** in both modes
  (`cmd/govax/drivenconsole.go`, over `hostKeyLine`): raw for the whole
  session, on every host, every read edited and echoed by govax's
  terminal driver and `internal/ttline`. That covers `$` and `_$`, `DBG>`
  and `ASM>`, INQUIRE and READ, a program's `$QIO` and RMS reads, and SET
  PASSWORD's no-echo reads. Ctrl/T, Ctrl/O, broadcasts that break
  through a line, and SET TERMINAL's characteristics now work at the
  single-user console.
- **Process 1 stays the console's DCL** (D.2). Its reads are a
  session's driver reads (`dclshell`'s `drivenread.go`), during which it
  lends the CPU to the other processes or waits on the host for the
  System's wake-up. Its keys reach the engine at once when its prompt
  isn't being read (D.8). The reading loop is `console.RunDriven` (D.9).
- **Recall** (D.3): DCL's recall buffer, `DBG>`'s, and `ASM>`'s are
  seeded from the history files and added to as lines are read, at the
  single-user console and at a multiuser system's.
- **readline is gone**, with `promptOutput`, the Windows line
  discipline, and readline's keys (Ctrl/K, Ctrl/W, Ctrl/R search, Tab).
  Input that isn't a terminal is read by `console.RunLines`, a line at a
  time with no prompt or echo, as before. A one-shot command at a
  terminal is driven when its output is the terminal too (D.10).
  XFC$CONSOLE_READ is retired at a driven console (D.11).
- **The keys are VMS's**: Ctrl/C and Ctrl/Y at the prompt echo
  `Interrupt`, and Ctrl/Z at `$` echoes `Exit`, as VMS 7.1's driver did.
  An escape sequence that is no editing key makes DCL write its prompt
  and line again (tt143's A17); the review's proposal to drop such
  sequences rested on a wrong premise and was reversed. The second
  Ctrl/Y's exit stays, in single-user only.
- **Tests**: `internal/multitest`'s driven-console tests, and
  `cmd/govax`'s `console_e2e_test.go`, which types at govax on a
  pseudo-terminal.

USERS-GUIDE.md (Control keys, Ctrl/T, Line editing, the histories, SET
TERMINAL), HELP KEYS and HELP SET, VAX-VMS-INTERNALS.md (8.5, 8.8, 8.9),
and DEVIATIONS.md's key entries describe it. What it left is its doc's
"Where things stand".

## Password expiration (Phase 153)

Phase 153 (planned, reviewed, and done 2026-12-07) added VMS's password
and account expiration, by the author's decision at Phase 151's subtask
8, now that passwords guard SSH logins. Its doc,
[PHASE-153 - password expiration](PHASE-153%20-%20password%20expiration.md),
has the survey, the decisions (D.1 to D.8), the probe's two rounds on
VMS 7.1 (`testdata/pwd153`), and the log.

- **The record** (`internal/uaf`, file version 2): a password's lifetime,
  minimum, and pre-expiry, the account's expiration, and the password
  history, one salt for each account so that one hash checks the list.
  A version 1 record never expires. A new file's DEFAULT has VMS's 90
  days, minimum 6, pre-expired; SYSTEM has minimum 8 only.
- **AUTHORIZE** takes `/PWDLIFETIME`, `/PWDMINIMUM`, `/[NO]PWDEXPIRED`,
  and `/[NO]EXPIRATION`; `/PASSWORD` pre-expires, clears PWD_EXPIRED,
  and enters no history; PWDLESSMIN; the full report's fields, which the
  uaf95 oracle now compares whole.
- **SET PASSWORD** holds a new password to the account's minimum and its
  history (DISPWDHIS), with VMS's messages; the change a login forces
  shares the rules.
- **The login**, at the console (both modes) and in a session: an
  expired account and PWD_EXPIRED refused, with VMS's lines; the five
  days' warning; the forced change, Ctrl/Y abandoning the login
  unrecorded; DISFORCE_PWD_CHANGE's last warning; LOCKPWD's end. SSH
  lets an expired password in to be changed at the terminal; a batch
  job is refused only for an expired account or PWD_EXPIRED.
- **Tests**: `uaf`'s, `authorize`'s, multitest's `expiry_test.go` and
  `TestPwd153Oracle` (both rounds' 21 login cases, held to VMS's bytes),
  sshline's `TestSSHExpiredPassword`, cmd/govax's
  `TestRun_expiredPassword`.

USERS-GUIDE.md (Accounts and logging in, SSH accounts, SET PASSWORD),
HELP AUTHORIZE, HELP SET PASSWORD, UAFHELP, VAX-VMS-INTERNALS.md (7.15,
7.19), and DEVIATIONS.md's Phase 153 entry describe it. What it left is
its doc's "Where things stand".

## TYPE as a native program (Phase 154)

Phase 154 (planned, reviewed, and done 2026-12-07) made the DCL command
TYPE a VAX program written in PL/I, `SYS$SYSTEM:TYPE.EXE`, over a
shareable image of routines for commands on files,
`SYS$SHARE:DCLSHR.EXE`, both built by govax's own compiler, assembler,
and linker (`internal/dclshr`). Its doc,
[PHASE-154 - native TYPE](PHASE-154%20-%20native%20TYPE.md), has the
review's answers, the survey, the decisions (D.1 to D.14), the author's
hands-on checks, and the log.

- **The image rule** (D.1): a verb with both an image and a Go handler
  runs the image when `SYS$SYSTEM` has it, and the handler, silently,
  when it doesn't. A grammar qualifier's `/handler` (TYPE's `/HOST`)
  and a `$file` parameter naming a host file also choose the handler,
  an image having no host files (`dcl.Result.NeedsHandler`).
- **DCLSHR** (`DCL$FILE_LIST`, `DCL$NEXT_FILE`, `DCL$END_FILE_LIST`,
  `DCL$FILE_MESSAGE`) reads a file parameter's list and the selection
  qualifiers, in the caller's facility, behind a MACRO transfer vector;
  it is also built into govax (`internal/builtinimage`).
- **TYPE.EXE** types by carriage control as the Go handler does, pages
  by the terminal's page length, and gives a name with no type `.LIS`
  or `TYPE$DEFAULT_FILESPEC`'s default; the Go handler gives `.LIS` too
  (D.14).
- **On the system volume**: the images, and in
  `[SYSHLP.EXAMPLES.DCLSHR]` the sources, `BUILDDCLSHR.COM`,
  `MYTYPE.CLD`, and `README.TXT`.
- **Bugs fixed on the way**: RMS's `$OPEN` cleared NAM$L_WCC; PL/I
  passed an ALIGNED bit-string member as a dummy argument; `SYS$SETDDIR`
  was missing; a `$DATETIME` qualifier's default went unconverted; an
  image's indirect access to DCL's open files gave a VFC record's
  control as data and opened an indexed file (now RMS$_ORG); the
  generator linked TYPE.EXE without TYPE.OPT's cluster.
- **Tests**: `internal/dclshr`'s (TYPE.EXE compared command by command
  with the Go handler; the build procedure run on govax and its images
  compared with the committed ones), and `TestTypeImageOracles`, which
  holds TYPE.EXE to the probes' VMS logs (sel139, bat98, idx88, dcl50,
  prot93).

USERS-GUIDE.md (TYPE, the system volume, Changing TYPE, CONSOLE.DCL's
`/image=` and `/handler`), HELP TYPE, PLI-MANUAL.md (12.7),
PLI-INTERNALS.md (9.3), VAX-VMS-INTERNALS.md, and DEVIATIONS-RESOLVED.md
describe it. What it left is its doc's "Where things stand".

## Library updates among processes (Phase 155)

Phase 155 (planned 2026-12-08, from the author's request to look again at
a risk Phase 146 noted; done 2026-12-08) made two processes' updates of
one library safe, and then every file a command writes or reads whole. LIBRARY read a
library whole, changed its copy, and wrote it back, yielding in between,
so another user's LIBRARY run meanwhile had its change lost with no
message; a test showed it before the fix. Its doc,
[PHASE-155 - library updates](PHASE-155%20-%20library%20updates.md), has
the surveys, the decisions (1 to 11, with what subtasks 2, 6, and 8's
probe revised), and the log.

- **One hold** (`rms.Session.HoldForUpdate`): an updater reads a library
  and holds it in one step, with the access LBR$OPEN to update takes
  (Phase 90's, held to VMS 7.1), so LIBRARY, a program's LBR$ routines,
  and an RMS open wait for each other. A host library is held by name
  (*a claim among the host file openers since Phase 156*).
  The holder lets go just before it writes.
- **A rewrite doesn't yield** (`RewriteRecordFile`), so a reader never
  finds a library missing or half written.
- **Commands wait as VMS 7.1's did** (`dclcmd/libwait.go`): LIBRARY
  for a library another process has, and a reader (LINK, LIBRARY/LIST)
  for one held to update (`rms.Session.ReadShared`), 120 seconds, then
  OPENIN over `-RMS-E-FLK` with VMS's names and `$STATUS`. The wait is a
  real one (`dclshell`'s `CommandWait`, WAIT's loop made general,
  through `dclcmd.Context.Wait`). A Ctrl/Y pauses it at the Ctrl/Y
  level, as an image is paused: CONTINUE resumes it, and EXIT ends the
  command with the library unchanged.
- **The probe** (`testdata/lbr155`, run on the simh VAX) settled the
  wait, the messages, readers, and Ctrl/Y, and showed three things
  more, all now govax's: a Ctrl/Y aborts a `SPAWN/NOWAIT` subprocess
  that shares the terminal (`corevms.System.AbortSharedInput`);
  `SPAWN/NOWAIT`'s `$STATUS` is SS$_NORMAL; and LIBRARY/LIST/HISTORY
  without /FULL lists only the history's lines.
- **Tests**: `rms`'s holds and rewrite; `dclcmd`'s two users' LIBRARY run
  one at a time on a baton, a program's hold, and an interrupted wait;
  the console's LIBRARY waiting for a subprocess's OPEN/READ/WRITE, and
  a Ctrl/C ending that wait; `multitest`'s `TestLbr155Oracle`, the
  probe's script replayed with shortened times and held to VMS's log.

- **A new file is its creator's** (`rms/newfile.go`): a command writing
  a new volume file (COPY, EDIT, BACKUP, LIBRARY, every
  `CreateRecordFile`) holds it, as an RMS open to write sharing nothing
  would, until it is written or the command unwinds, so nothing reads
  it half written.
- **Whole-file readers are RMS openers** (`rms/readhold.go`): TYPE,
  SEARCH, COPY's input, DIFFERENCES, LIBRARY's input, MACRO, LINK, RUN,
  and `@` take part in a file's sharing with their own sharing, and a
  file another opener (the same process's included) keeps them from
  fails at once with RMS$_FLK under the command's own message and
  `$STATUS`, as VMS 7.1's did; APPEND's output too. DELETE and PURGE
  leave a file a writer has open (FILNOTDEL, FILNOTPUR over RMS$_FLK)
  and delete one only read.
- **The second probe** (`testdata/shr155`, run on the simh VAX) set
  those rules; `multitest`'s `TestShr155Oracle` replays it and holds
  each refusal to VMS's log.

USERS-GUIDE.md (chapter 10 and the librarian routines, and "Files
another process has open"), VAX-VMS-INTERNALS.md (7.11), and
DEVIATIONS.md describe it. What it left is its doc's "Where things
stand": the author's hands-on checks, and DEVIATIONS.md's open items
(MACRO and HELP readers, LINK's name for a concealed device, SHOW
PROCESS/SUBPROCESSES, the block counts of a file open to write, a shared
writer's records written through, IMGNAME's node, a refused insert's
revision date, and the unprobed utilities' statuses).

## The host file library (Phase 156)

Phase 156 (planned, reviewed, and done 2026-12-08, from the author's
request) gave a VAX program the host's files, which VMS doesn't have,
through a library of govax's own, and put every use of a host file in
govax on one layer. Its doc,
[PHASE-156 - host file system library](PHASE-156%20-%20host%20file%20system%20library.md),
has the survey, the decisions (D.1 to D.14, with what subtasks 2 to 5
changed), and the log.

- **`internal/hfs`**, the host file layer: a host file open to read,
  write (a new file replacing the old at close, or in place), append, or
  update, by text lines, counted records, bytes, or blocks; by-name
  operations (attributes, delete, rename, directories, a wildcard
  search); the one table of a host file's openers, by file identity, with
  RMS's sharing rule; and a host error's condition, RMS's own wherever
  one means the same (`RMS$_FNF`, `RMS$_DNF`, `RMS$_PRV`, `RMS$_FLK`,
  ...), the HFS facility (0xFFE) only for what RMS lacks (`HFS-E-ISDIR`).
  It knows nothing of the VAX.
- **HFSRTL** (`internal/hfsrtl`): twenty `HFS$` routines behind an
  append-only transfer vector (shim codes from 7000), an emulated image
  LINK resolves with no options file; handles that live with the image
  and are closed by its rundown; the privilege gate (`vax.sysprv.host`)
  at each routine that names or opens a file. `$HFSDEF` in MACRO, PL/I,
  and FORTRAN, and PL/I `ENTRY` modules per routine.
- **TYPE.EXE types host files** through DCLSHR (`DCL$M_HOST`, `/HOST`,
  selection by `HFS$GET_ATTRIBUTES`) and `HFS$OPEN`/`HFS$GET_RECORD`,
  byte for byte as the Go TYPE; CONSOLE.DCL's TYPE lost its
  `/handler`, and the Go TYPE runs only when the image is missing.
- **One layer for everything** (the stretch goal, done): RMS's
  whole-file host reads and writes, DCL's OPEN, attributes,
  CREATE/DIRECTORY, LIBRARY's hold, COPY's host output, BACKUP's save
  sets and restores, EXE$OPEN, and the commands' own host data files
  (TYPE's selection, LINK's shareable images, F$SEARCH) go through
  `hfs`, every open a claim in the mount table's one table, so a command
  reading a host file a program writes gets `RMS$_FLK`, as for a volume
  file. What stays outside (configuration's files, SPAWN/HOST's input and
  output, a running image's page source) is listed in the doc and in
  `corevms`'s `TestNoUncheckedHostAccess`.

USERS-GUIDE.md (Appendix B's HFSRTL, TYPE, "Files another process has
open", "Who may use host files"), PLI-MANUAL.md (12.3, 12.7),
FORTRAN-MANUAL.md (8), and VAX-VMS-INTERNALS.md (2.2, 2.3, 9.12, 10.5)
describe it. What it left is its doc's "Where things stand": the
author's hands-on checks, and a dotted CLI name for a parameter's own
qualifier, for a later native command.

## Normalized messages (Phase 157)

Phase 157 (planned and reviewed 2026-12-08, done 2026-12-09, from the
author's request) made govax's messages read as VMS's do, and checked
them against VMS 7.1's with a probe. Its doc,
[PHASE-157 - normalized messages](PHASE-157%20-%20normalized%20messages.md),
has the survey, what the probe showed (V.1 to V.6), the decisions (D.1
to D.10), and the log.

- **One way to report a file** (`rms.Session.Condition`,
  `dclcmd`'s `fileMessage`): every Go command reports a file it couldn't
  use with its facility's OPENIN, OPENOUT, or SEARCHFAIL. RMS's condition
  goes under it, with the secondary condition where VMS shows one, and
  `$STATUS` is the facility's. A host file is named by its path in double
  quotes, with the RMS condition its host error means.
- **No Go text in a message.** A message's cause is a second condition,
  a `-GOVAX-I-REASON` line (`vmserrors.Reason`), or RMS's condition
  (`rms.Explain`, `rms.ExplainOwn`). The Go error is shown only under
  `vax.messages.cause`, on a `-GOVAX-I-CAUSE` line.
- **VMS's messages** for the commands' other failures: LINK's, LIBRARY's,
  ANALYZE's, MACRO's, MOUNT's, INIT's, and DCL's own (UNDSYM, INSFPRM,
  MAXPARM, IVQUAL, NULFIL, INVIFNEST, ...). The compilers end with
  ENDDIAGS and ENDNOOBJ. All are held to the probe's logs by
  `TestMsg157Oracle` (`testdata/msg157`), whose list names each piece
  that still differs and why.
- **govax's own messages** are in one facility, `GOVAX` (once `VAX`),
  written to the style guide's new "Message texts" rules: lowercase, no
  final period, " - " before an instruction, no possessives the guide
  rewrites. The FORTRAN and PL/I compilers' diagnostics follow the same
  rules.

USERS-GUIDE.md (the general rules, every command's examples),
FORTRAN-MANUAL.md, PLI-MANUAL.md, VAX-VMS-INTERNALS.md (9.12), HELP, and
DEVIATIONS.md ("Messages that are govax's own") describe it. What it
left is its doc's "Where things stand": the author's hands-on checks,
and the question of PRINT at the DCL prompt.

## Rounding out LIB$ (Phase 158)

Phase 158 (planned, reviewed, and done 2026-12-09) built the routines
LIBRTL.EXE's and LIBRTL2.EXE's transfer vectors still left as stubs,
taking over what Phases 60 and 61 left. Its doc,
[PHASE-158 - rounding out LIB](PHASE-158%20-%20rounding%20out%20LIB.md),
has the census, the survey (S.1 to S.11), four probe rounds' results on
VMS 7.1 (V.1 to V.43), the decisions (D.1 to D.17), and the log, with
each routine's unconfirmed choices.

- **The census**: VMS 7.1 has all 322 of 7.3's LIBRTL and LIBRTL2
  entries, each at 7.3's offset. Of them govax now lacks 15: the twelve
  OTS$CVTxP_R9 JSB routines, whose interface no manual gives, and three
  internal `$$` entries.
- **Tier A**: the balanced binary trees; LIB$FIND_IMAGE_SYMBOL, which
  activates a shareable image during a run (and its dependencies and
  LIB$INITIALIZE routines); LIB$GETQUI; LIB$SIM_TRAP and
  LIB$DECODE_FAULT, which finish or redo a faulting instruction and leave
  the handler through corevms's `FaultContext`.
- **Tier B**: LIB$GET_ACCNAM_BY_CONTEXT, LIB$GET_HOSTNAME, and the node
  name routines, govax a DECnet-Plus node that knows only itself.
- **Tier C**, routines no manual describes, built from what VMS 7.1 did
  when called: LIB$CVTDF, LIB$GET_OPCODE, the UID routines with a new
  `$CREATE_UID`, LIB$PARSE_NCB, and the LIB$VM_*_P family on a heap of
  its own.
- **Tier D**: OTS$DIV_PK_LONG and OTS$DIV_PK_SHORT, FOR$CNV_OUT_I, _L,
  _O, _Z, and CVT$FTOF.
- **LIB$GET_LOGICAL**, govax's own entry past 7.3's vector (`vmsdef`'s
  `GovaxImageSymbols`), from VSI's later manual.

Every probe program is replayed by an oracle test in `internal/librtl`
(`TestLib158*Oracle`), each line held to VMS 7.1's but for the few the
README names. USERS-GUIDE.md's Appendices A and B, VAX-VMS-INTERNALS.md
(the fault context), and DEVIATIONS.md ("LIBRTL's last routines")
describe it. What it left is its doc's "Where things stand".

## The WHAT utility (Phase 159)

Phase 159 (planned, reviewed, and done 2026-12-09, from the author's
request) wrote WHAT, a utility in PL/I that shows what each user's
processes are running. Its doc,
[PHASE-159 - WHAT utility](PHASE-159%20-%20WHAT%20utility.md), has the
survey, the decisions (D.1 to D.13) with the review, three probe rounds'
results on VMS 7.1 (V.1 to V.11, and round 3's), and the log.

- **WHAT** (`internal/what`): WHAT.PLI, WHAT.CLD, WHAT.HLP,
  BUILDWHAT.COM, and WHAT.TXT in `SYS$EXAMPLES`, the image in
  `SYS$SYSTEM`, built by `go generate` and linked /NOTRACEBACK. It scans
  every process with `$GETJPIW`, leaves out VMS's own (mode OTHER), and
  shows each user's process's PID, terminal (its master's for a
  subprocess, BATCH for a batch job), user, image, CPU time, and age,
  by PID or by user, the last of /BY_PID and /BY_USER winning.
  It is off until a manager turns it on: INSTALL /PRIVILEGED=(WORLD) in
  SYSTARTUP_VMS.COM and SET COMMAND in SYLOGIN.COM, both supplied
  commented out, and its help inserted in HELPLIB.
- **The image of a Go command**: while govax does a command in Go that
  VMS runs as an image, JPI$_IMAGNAME names the image VMS would run
  (`dclshell`'s `vmsImageOf`, from the probe's watch of about ninety
  commands), so Ctrl/T, F$GETJPI, and WHAT see it; a known image's name
  has no version; seven commands crossed the line between DCL's own
  commands and images to VMS's side of it.
- **Installed images, as VMS's**: INSTALL refuses /PRIVILEGED for a
  traceback image (IMGTRACED); an image installed with privileges finds
  its shareable images only through executive-mode names or SYS$SHARE,
  and only installed ones (PRIVINSTALL); STARTUP.COM installs the
  supplied shareable images. INSTALL LIST/FULL's lines, SHOW
  QUEUE/FULL's padded day, and SUBMIT's physical file names follow
  round 3's log.
- **Also**: `SYS$EXAMPLES`; LIB$GET_HOSTNAME gives the host's name; a Go
  command's read at a terminal no longer blocks a multiuser system;
  `multitest` boots from a system volume (`Options.SystemVolume`).

Round 3 found that govax's WHAT.EXE doesn't run on a VAX: the CLI$
routines govax's LINK gives an image are XFC stubs (DEVIATIONS.md's
Phase 142 entry). Built there from govax's compiler's MACRO with VMS's
MACRO and LINK, WHAT ran, its output VMS's line for line
(`TestWhat159OnVMSOracle`). USERS-GUIDE.md (WHAT, SYS$EXAMPLES, Ctrl/T's
image), PLI-MANUAL.md's 12.8 ($GETJPI from PL/I), VAX-VMS-INTERNALS.md
(7.11, 7.14, and 10.10), and DEVIATIONS.md ("WHAT, the image of a Go command,
and installed images") describe it. What it left is its doc's "Where
things stand".


## A smaller image (Phase 160)

Phase 160 (planned, reviewed, and done 2026-12-09, from the author's
request) made the govax executable that `tools/build` makes smaller:
48.7 MB to 30.1 MB on macOS (arm64), 38% less. Its doc,
[PHASE-160 - a smaller image](PHASE-160%20-%20a%20smaller%20image.md),
has the survey of where the bytes went (S.1–S.5), the decisions (D.1 to
D.3), and the log.

- **Stripped builds** (−12.9 MB): `tools/build` and `cmd/govax/build.sh`
  build with `-trimpath -ldflags "-s -w ..."`; `-g` keeps the symbols
  and DWARF. Tracebacks and profiles use pclntab, which stays.
- **`gopackages` v0.1.6** (−2.4 MB): its `logon` command, `--insecure`,
  `rest` package, and `util.AcceptedMediaType` gone, and with them
  `net/http`, `crypto/tls`, `encoding/xml`, and `resty`.
- **Compressed embedded files** (−3.4 MB): `internal/embedzip`. Each
  embedding package's `//go:embed` is in `embed_files.go`, built without
  the `govax_zip` tag; `embed_zip.go`, built with it, embeds an
  `embed.zip` that `go run ./internal/embedzip/gen` writes (gitignored)
  and serves it through `archive/zip`'s `fs.FS`. The build scripts run
  the generator and use the tag; `go build` and `go test` embed the
  files raw. gen's test holds every archive to its files.
- **`tools/build.ps1`**: the same build for Windows, in PowerShell,
  cross-building from `pwsh` elsewhere; checked on ARM Windows by the
  author (29.6 MB). A `.gitattributes` of `* -text` keeps every file's
  line endings as committed: a CR LF checkout had failed `go generate`.

Left for later (S.5): map literals' `init` functions as static tables,
and `golang.org/x/text/message` replaced, about 0.5–0.75 MB together.

## Print queues (Phase 161)

Phase 161 (planned, probed, reviewed, and done 2026-12-09, from the
author's request) gave govax VMS's PRINT and print queues. Its doc,
[PHASE-161 - print queues](PHASE-161%20-%20print%20queues.md), has the
survey, the decisions (1 to 16), three probe runs on the simh VAX
(`testdata/prt161`), and the follow-up list.

- **Printers**: `LPA0:` to `LPA7:`, LP11s with VMS's characteristics,
  SET and SHOW PRINTER. Each prints on the host
  (`internal/hostprint`): its pages written as a host file in its queue
  directory, then its command run (`vax.printer.lpaN.command`, `lp
  %FILE%` by default; `Get-Content ... | Out-Printer` on Windows), the
  file deleted when the command succeeds and kept when it fails
  (`GOVAX-E-PRINTFAIL` and an OPCOM message).
- **The symbiont** (`internal/symbiont`): a job's files laid out on its
  form, with flag, burst, and trailer pages in VMS's block letters, held
  to VMS 7.1's printer output byte for byte.
- **Queues**: printer queues, forms, characteristics, generic printer
  queues, in the queue database's Version 2; PRINT with VMS's
  qualifiers; SHOW QUEUE, SHOW ENTRY, SET ENTRY; `$SNDJBC` and
  `$GETQUI`'s printing items; a batch job's log printed; RMS's FAB$V_SPL;
  direct writes to a printer. The old (eVAX) PRINT and ECHO are gone.

## ANALYZE/DISK_STRUCTURE (Phase 163)

Phase 163 (planned, probed, and done 2026-12-10) gave govax VMS's
ANALYZE/DISK_STRUCTURE, to check an ODS-2 volume and repair it. Its doc,
[PHASE-163 - ANALYZE DISK_STRUCTURE](PHASE-163%20-%20ANALYZE%20DISK_STRUCTURE.md),
has the survey, the decisions (1 to 11), the probe's answers (A.7;
`testdata/ana163`, five volumes govax made, four damaged on purpose,
judged and repaired by VMS 7.1 on the simh VAX), and the follow-up
list.

- **The engine** (`internal/anldisk`): VMS's stages over a volume's raw
  blocks (the home blocks and index file, the headers, the storage
  bitmap, the directory walk, lost files), each problem a finding with
  VMS 7.1's ANALDISK message, in VMS's order; held to the probe's logs
  message for message (`TestProbeOracle`). `anldisk/damage` makes each
  kind of damage for the tests and the probe.
- **/REPAIR** as VMS 7.1's: each repair decided as its finding is made,
  carried out through ods2's write paths (rms's `diskRepairer`), lost
  files entered in [SYSLOST], /CONFIRM's questions, LOCKVOL and
  NOREPAIR; the repaired containers compared block by block with the
  ones VMS repaired (`TestProbeRepairOracle`). /LIST, /OUTPUT, /USAGE
  (byte for byte), /HOMEBLOCKS, /READ_CHECK, /RECORD_ATTRIBUTES.
- **The host command** `govax analyze --disk-structure [--repair]
  CONTAINER` checks and mends a volume mounted nowhere: the system
  volume's after a crash.
- **Crash safety** (ods2 v0.1.36): an allocation is written before
  anything uses it, so a crash can only leak space or a header slot,
  which /REPAIR reclaims.

## Disk quotas (Phase 164)

Phase 164 (planned and done 2026-12-11) gave govax VMS's disk quotas.
Its doc, [PHASE-164 - disk quotas](PHASE-164%20-%20disk%20quotas.md),
has the survey, the decisions (1 to 14), the probe's answers (A.7;
`testdata/dq164`, five passes on VMS 7.1 in two rounds), and the
follow-up list.

- **The quota file** (ods2 v0.1.37's `volume.QuotaFile`): QUOTA.SYS in
  VMS's format, checked byte for byte against the probe's dumps; REBUILD
  by ods2's count of each owner's blocks and headers.
- **Charging** in ods2's write paths: every allocation asks the volume's
  keeper, rms's `quotaKeeper`, which holds VMS 7.1's rules (the
  permanent quota, the overdraft of an open file after its first
  refusal, EXQUOTA, owners without an entry, owner changes). MOUNT
  turns a volume's quotas on, `/NOQUOTA` leaves them off; no cache.
- **SYSMAN** (`internal/sysman`), in Go as AUTHORIZE is: its frame and
  its DISKQUOTA commands, with the probe's texts and messages; the old
  DISKQUOTA utility over the same engine; SHOW QUOTA.
- **`IO$_ACPCONTROL`**'s six quota functions and LOCK_VOL/UNLK_VOL for
  VAX programs, over the same rms API; `$FIBDEF` complete from the
  probe's fourth pass.
- **ANALYZE/DISK_STRUCTURE**'s stages 2 and 7: INCQUOTA and its repair;
  a clean scan silent, as VMS 7.1's; a container bigger than its volume
  no longer misjudged (a Phase 163 bug).
- **The second round**: VMS 7.1 took a quota file govax made as its own
  (SHOW QUOTA, SYSMAN, ANALYZE, and REBUILD all agreeing), and a MACRO
  program's `IO$_ACPCONTROL` requests settled the functions' statuses
  and FIB$L_WCC's form; `TestQuotaProbeRound2` replays the run's log.

## Terminal scripts (Phase 165)

Phase 165 (done 2026-12-11) lets a script type at a govax terminal,
wait for what it expects, check the screen, and capture every byte, as
groundwork for EDIT/EDT. Its doc, [PHASE-165 - terminal
scripts](PHASE-165%20-%20terminal%20scripts.md), has the survey, the
decisions (1 to 13), and the follow-up list (a Mac's keypad as a
VT100's, mapped in the terminal program, a recipe for the EDT phase).

- **`internal/vtscreen`**, a leaf: a VT100 screen model from DEC's VT100
  User Guide (the controls, cursor addressing, erasing, the scrolling
  region, renditions, the modes, character sets, double-size lines,
  VT52 mode, and the terminal's replies), its picture for people, and
  the key encoder (86 names, each mode's codes from tables 3-4 to 3-8).
- **`internal/termscript`**, a leaf over vtscreen: the key notation
  shared by scripts and captures, the capture's tagged lines (lossless:
  `DecodeCapture` gives back the bytes), the grammar (26 statements, a
  table), and the engine, `Session`, over a `Terminal` interface.
- **WAIT INPUT**: corevms's `ScriptTerminal` says a session waits for
  keys when a read is armed, the line's output has drained, and the
  system is idle (`System.Idle`), which makes a capture repeatable.
- **Go tests**: multitest's `RunScript`, `Drive`, and `CompareCapture`,
  on the console's line or a user's.
- **A host program**: `govax script --command CMD SCRIPT` over a host
  pseudo-terminal (`termscript.HostTerminal`), with INTERACT to hand the
  operator the keyboard, for scripts against simh's VAX; Phase 143's
  probe converted (`testdata/script165/tt143.script`) to check it.
- **The command line**: `govax --script FILE [--script-output FILE]`,
  the console a virtual VT100, the operator watching at a terminal,
  exit status 0 or 1, and SCRIPTSYNTAX, SCRIPTFAIL, SCRIPTOPT,
  SCRIPTEND.
- **The checks**: KEYPAD.MAR, a full-screen MACRO program driven by
  keypad keys with every screen worked by hand (no gap in the terminal
  driver showed up), and two examples for users, `session.script` and
  `fullscreen.script`, whose hand-worked captures matched their first
  runs. USERS-GUIDE.md's "Scripted sessions" is the user's chapter.
- **The author's check**: the examples at a real terminal, and Phase
  143's probe run against simh's VAX, 41 of its 44 cases VMS's bytes
  exactly (the other three timing: Ctrl/O's moment, Ctrl/T's clock).

## EDT (Phases 166–172, done 2026-12-12)

The EDT program adds EDIT/EDT, an emulation of VMS's EDT editor, as a Go
package (`internal/edt`) run in place of `SYS$SYSTEM:EDT.EXE`, at any
terminal and at the terminal's size. EDIT/EDT and EDIT/HOST choose the
editor, and `vax.editor.default` chooses for a bare EDIT (`EDT` since
Phase 172; `HOST` before). Its plan,
survey, and decisions are in [PHASE-166 - EDT plan and
core](PHASE-166%20-%20EDT%20plan%20and%20core.md); each phase has its
own doc and begins with a survey.

Phase 166 (done 2026-12-11) runs EDT's line mode: a session starts on
its file (or `Input file does not exist`, or `_File:`), shows the first
line, and reads commands at `*`: TYPE and the implied TYPE with the
range specifier as the probe went (numbers and fractions, `.`, `+n`,
BEGIN, END, WHOLE, REST, BEFORE, THRU, strings both ways, `=buffer`),
INSERT on one line or in its insert state, EXIT writing a new version
through a `.TMP` (variable records, a fixed file's format kept, VFC
sequence numbers with `/SEQUENCE`), QUIT, three Ctrl/Z, Ctrl/C's
"CTRL/C ignored", and Ctrl/Y and CONTINUE. Its output at a terminal is
VMS's bytes (a CR before each write after a read, the leaving
sequence). The probe's three runs (`testdata/edt166`) are its oracle:
26 cases match, the rest Phase 167's commands, the journal, or not
EDT's.

Phase 167 (done 2026-12-11) completes line mode: every command of the
manual's Part III but CHANGE (Phase 169's), the range specifier in every
form, buffers and LAST, the line numbers COPY, MOVE, INSERT, and FILL
give (FILL's rule found from thirteen captured fills), `/QUERY`, SET
SEARCH's matchings over the Multinational set, the files WRITE, INCLUDE,
and PRINT make and read, every SET and SHOW word with its bounds and
messages, and the display's symbols for control and 8-bit codes. Its
probe ran in three parts (`testdata/edt167`); `TestEDT167Oracle` holds 41
of its 45 cases to VMS's (the rest a Ctrl/C's timing and a batch log the
oracle's system can't run), and edt166's Phase 167 cases now match too.

Phase 168 (done 2026-12-11) runs the nokeypad command language, the
engine under both screen modes (a keypad key is a nokeypad string),
through hardcopy change mode, its four probe runs replayed byte for
byte. Phase 169 (done 2026-12-12) puts the buffer on the screen in
nokeypad mode at a VT100, at the terminal's size: keys are read one at
a time without echo, as a VAX program's `$QIO` reads them, while other
processes run, and the screen is written unformatted; the window's
height, SET CURSOR, and SECT scale with the page (Decision 12). Phase
170 (done 2026-12-12) is keypad mode: the VT100 keypad's preset
definitions, GOLD and counts, the prompts, DEFINE KEY and Ctrl/K, and
the keypad's help. Phase 171 (done 2026-12-12) adds startup files,
macros, a journal of each session that `/RECOVER` replays, and HELP
from EDTHELP.HLB, whose topics are VMS's and whose text is govax's.
Each phase's probe ran on VMS 7.1 and its oracle lists, with reasons,
the cases that differ.

Phase 172 (done 2026-12-12) closes the program. The earlier phases'
follow-ups were settled (A.1): SET PROMPT's strings are now used, and
the oracles' lists of differing cases are checked for stale entries.
The milestone's sessions, a FORTRAN source edited in keypad mode and in
line mode, run at govax at 80 by 24, 132 by 50, and 100 by 30
(`TestEDT172Milestone`, `TestEDT172Sizes`); a session lost by a
hang-up is recovered to the same file (`TestEDT172Recover`); two users
edit over SSH while a third works (`TestSSHTwoEditors`). A bare EDIT
runs EDT, and USERS-GUIDE.md has EDT as chapter 13. On the simh VAX
the milestone's keypad session matched VMS in all 66 pictures, and its
line mode session in its text; the probe round fixed seven rules
(SHOW PROMPT, DELETE BEFORE, SET SEARCH's and SET TERMINAL's shortest
forms, `^M` in a search string, Ctrl/C at a prompt, a character while a
definition waits, CLEAR PASTE of a macro) and confirmed others. A form
feed at a /NOFORM terminal (the driver's, not EDT's), SHOW BUFFER's
read-ahead, and the Cancel notice stay open. The author's check at real
terminals passed, two SSH editors responsive beside a computing
console.

The phases:

- **166** — the plan; EDIT/EDT; the buffer model; files in and out;
  line mode's frame (done 2026-12-11).
- **167** — [line mode](PHASE-167%20-%20EDT%20line%20mode.md) (done
  2026-12-11).
- **168** — [nokeypad commands and hardcopy change
  mode](PHASE-168%20-%20EDT%20nokeypad%20commands.md) (done 2026-12-11).
- **169** — [the screen](PHASE-169%20-%20EDT%20screen.md), at any size
  (done 2026-12-12).
- **170** — [keypad mode](PHASE-170%20-%20EDT%20keypad%20mode.md)
  (done 2026-12-12).
- **171** — [startup files, macros, the journal, and
  HELP](PHASE-171%20-%20EDT%20startup%20macros%20journal%20help.md)
  (done 2026-12-12).
- **172** — [the milestone and
  close-out](PHASE-172%20-%20EDT%20milestone.md) (done 2026-12-12).

## Profile roots (Phase 173, done 2026-12-12)

[Phase 173](PHASE-173%20-%20profile%20roots.md), at the author's
request, makes each configuration profile a system of its own. A
profile's host files (the system container, the authorization file,
the queue file, the SSH host key, and the prompt histories) are in its
root, `vax.root` or `~/.govax/PROFILE_root`, made on the profile's first
start with `%GOVAX-I-ROOT`; a relative path in a key is from the root,
and the printers' default queue directories carry the profile's name.
The default profile's first start moves the files a govax before roots
kept in `~/.govax` into `~/.govax/default_root`, unless an older govax
still runs on them (`%GOVAX-F-ROOTBUSY`). A new profile is therefore a
safe test system, which USERS-GUIDE.md now says, and `govax config
remove` deletes a profile's root with it when the root is in its default
place (through a hook gopackages v0.1.7 added for it).

## RUN (Process) (Phase 174, done 2026-12-13)

[Phase 174](PHASE-174%20-%20RUN%20process.md), at the author's
request, gives DCL's RUN its process form. Any of RUN (Process)'s
qualifiers makes RUN create a process over `$CREPRC` and show
`%RUN-S-PROC_ID`. The process is a subprocess of the creator's job, or
with `/DETACHED` or `/UIC` a detached process: the master of a job of
its own, with no terminal, that outlives its creator, its number held
to the authorization file's MAXDETACH. Every qualifier is carried out:
the streams as logical names, the name, UIC, privileges, priority,
quotas under VMS's pooled and deductible rules, and the status flags
with their privileges. `RUN/DETACHED SYS$SYSTEM:LOGINOUT` runs a
command procedure as a batch-like job, with the user's authorization
(`/AUTHORIZE`: the account's quotas, LOGIN.COM, the logout report) or
without it. `/DELAY`, `/SCHEDULE`, and `/INTERVAL` make a process that
hibernates until its wakeups come; at each one the image is called
again without being activated again (the Internals book's
hibernate-and-recall loop), until the new CANCEL command cancels the
wakeups. SHOW PROCESS gained `/SUBPROCESSES`. A detached server started
in SYSTARTUP_VMS.COM runs for as long as govax does, and govax's
single-user exit tells of the detached processes it stops.

The probe (`testdata/run174`, 39 cases at the simh VAX's console and in
a TESTER batch job) settled the streams, identities, quotas, RUN's
messages, LOGINOUT, the scheduling, CANCEL, and MAXDETACH before the
work began. Multitest's `TestRUN174Oracle` replays it: 390 of its 445
pieces are VMS's, the rest listed with their reasons (no SYSGEN, the
VAX's own processes and accounts, the login's PQL_M working-set
minimums, JPI$_BYTLM). The replay found that a RUN process's image was
looked for through the job controller's session in a multiuser system;
the image activator now uses the process's own. A dry run of the
author's checklist found APPEND unable to read a host file, now fixed.
The author's check at real terminals passed: a server started at boot,
a user's detached job over SSH outliving the session, and `/INTERVAL`
and CANCEL.

## The run-time libraries as images (Phase 175)

[Phase 175](PHASE-175%20-%20RTL%20images.md), at the author's request,
makes govax's run-time libraries shareable images in SYS$SHARE, as
VMS's are: LIBRTL, LIBRTL2, MTHRTL, LBRSHR, SECURESHR and SECURESHRP,
HFSRTL, DECC$SHR, and CMA$TIS_SHR (`internal/rtlimage`). Each is linked
by govax's own MACRO and LINK from MACRO-32 sources that ship in
SYS$SOURCES with a build procedure, and each has VMS 7.3's transfer
vector and GSMATCH, so an image linked on VMS runs against govax's
libraries and one linked on govax names them as VMS's LINK would (LINK
records VMS's description of each library, from `vmsdef/images.go`).
Behind most entries is a stub whose XFC (`XFC$RTLSHIM`, `XFC$RTLJSB`)
hands the call to the Go routine by a key, the library's number and
the routine's vector offset; a few routines are VAX code (LIB$CALLG,
the C library's exit, atexit, and string routines). STARTUP.COM
installs the libraries, so Phase 159's "emulated images count as
installed" exception now covers only the libraries govax has no image
of (FORRTL, BASRTL, ...), which keep the console's stubs.

A condition a library routine raises is in the library, at the stub's
XFC, one frame below the caller, as VMS reports it. The traceback shows
the library's blank row, and the debugger knows a library's names once
SET IMAGE sets it. Two probes on VMS 7.1 settled the rules first.
`testdata/rtl175` covers addresses, signals, traceback, the debugger,
INSTALL LIST, and image sections; `testdata/exit175` covers 35 cases of
exit, `_exit`, the POSIX exits, and atexit. `TestRTL175Oracle` and
`TestExit175Oracle` replay both against govax's build and against VMS's
own images, each difference listed with its reason (DEVIATIONS.md's
Phase 175 entry). On the way, ANALYZE `/OUTPUT=SYS$OUTPUT` was fixed to
show its report at the terminal.

A call costs one instruction more than before, the vector entry's JMP:
200,000 calls of LIB$MOVC3 took 133 ms against 121 ms for the same
build before the phase (and the 115 ms baseline of the morning), at the
same 13.5 million instructions a second.

## The script language (Phase 176)

[Phase 176](PHASE-176%20-%20script%20language.md), at the author's
request, makes Phase 165's terminal scripts a language for writing
probes and tests, from a survey of every probe script and its runs on
the simh VAX. Some of it is carried out when a script is loaded
(`termscript/expand.go`): INCLUDE, PROCEDURE and its calls (positional
parameters, qualifiers with defaults, a last parameter taking the rest
of the line), FOR, REPEAT, and IF (`IF TARGET GOVAX`/`VMS`) become a flat
list of statements, each labelled by its chain of lines ("40.3.2"), so
the whole script is checked before anything boots. The rest acts while
it runs: cases with outcomes (passed, failed, recovered, skipped),
SETUP and RECOVER blocks, and the cases chosen with `--case`, `--from`,
and `--rerun` (`cases.go`); `WAIT … ELSE`, `WAIT FIRST`, `WATCH … FAIL`
or `STOP`, and `WAIT MATCH … INTO` (`flow.go`); and SYNC, a step's end,
which is WAIT INPUT at govax's console and a wait for text at a host
program, so one script runs at both, with TYPE FILE (`typefile.go`).
`govax script --check` loads a script without running it, with
`--expand`, `--procedures`, and `--library`, and warns of a wait the
echo can meet, a line too wide, and a procedure never called
(`lint.go`).

A built-in library of procedures ships embedded (`library/dcl.inc`,
`edt.inc`, `utility.inc`); an INCLUDE looks beside the script first.
Its DCL procedure waits for `<NUL>$ `, from the records: VMS writes DCL's
prompt with a NUL before it, 4,188 times out of 4,188, which no `$ ` in
other output has. govax's prompt has no NUL (and an output line no
leading CR), a deviation deferred to Phase 177, which reaches govax
blind. `testdata/scripts` is a corpus of scripts as tests, each with a
capture checked by hand (`TestScriptCorpus`); `testdata/edt172`'s VMS
scripts were rewritten in the new style (the milestone from 412
statements to 184, its keys proved the same by `TestEDT172NewStyle`) and
its oracles run them as written. USERS-GUIDE.md's chapter 14, "Terminal
scripts", is the manual, its tutorial's scripts held to what it quotes
by `TestScriptTutorial`; the author's own check of the tutorial went
well.

## Connections (Phase 177)

[Phase 177](PHASE-177%20-%20connections.md) makes a terminal script
say only what it does at VMS, and says once, in a *connection*, how a
run reaches a VMS and leaves it. A connection is a file,
`NAME.connection`, in the script language (`termscript/connection.go`):
its transport (a host program on a pseudo-terminal, or govax itself),
its target, how many logins it allows, the accounts a run may log in
as, the keys a script may not type (simh's Ctrl/E), whether it logs in
itself, and its CONNECT and DISCONNECT blocks, run before and after the
script with labels naming the file. Each developer keeps their own in
the profile root's `connections/` (`--connection`,
`vax.script.connection`); govax ships `manual` (the keyboard handed
over), `simh`, `telnet`, `ssh-govax`, and `govax`. `LOGIN account` and
`LOGOUT` expand into calls of the login dialogs, `library/vms.inc`'s
LOGIN_DIALOG and LOGOUT_DIALOG, written from the phase's probe
(`testdata/conn177`); the session knows who is logged in, so LOGIN does
only what is needed. A script never holds a password: govax asks for
each account's when the run starts, holds it sealed with AES-GCM under
a key made for the run (`internal/credential`, a leaf), and TYPE
PASSWORD, which only a login dialog may use, opens it only to type it.
`REQUIRES` refuses a run that can't meet a script's needs when it
loads; `CLEANUP` runs however the script ends, then DISCONNECT, then a
hang-up only if the program is still there, then the terminal reset;
Ctrl/C stops in two stages. The probe also settled that the NUL before
`$ ` is DCL's own, and govax's driven terminal now writes a prompt and
the records after it as VMS's driver does (`corevms/outq.go`, the
Phase 176 deviation resolved; what remains is DEVIATIONS.md's "[Phase
177]" entry). The author ran the EDT milestone end to end by their simh
connection, boot to shutdown, its cases matching Phase 172's record,
and checked two accounts, a failure with CLEANUP, and both stages of
Ctrl/C by hand.

## Running probes (Phase 178)

[Phase 178](PHASE-178%20-%20running%20probes.md) makes a probe of VMS
one command, `govax probe DIR`, run through the developer's connection
with no step by hand but the password. A probe is a directory with a
`NAME.probe` file in the script language (`termscript/probe.go`): its
scripts, the files it sends, the files it fetches, its capture, and the
account it works as. The run's own steps around the scripts are four
lists from the library's `probe.inc` (mount, probe in, probe out,
dismount), so a probe's files arrive in its directory, its default,
and come back however its scripts ended. How the files travel is the
connection's EXCHANGE line: a container, an ODS-2 volume govax builds
through `rms` (`internal/exchange`), which the connection attaches
(simh's `%1`) and govax empties after the VAX has stopped; or typed, the
files typed into CREATE and back by RECEIVE FILE over any terminal.
`--keep-connected` runs several probes in one session with one volume,
`--case`, `--from`, and `--output` choose cases and keep captures, and
every password is asked once, first. `termscript.ReadRecord` reads a
capture or a ttprobe log as its cases, which the oracles now share;
`tools/ttconvert` turns a ttprobe script into the language; msg157's
cases were rewritten with FOR and held to the old script by their keys.
The milestone, exit175, was rewritten as a probe and run end to end
through the author's simh connection and through `manual`, its 36 cases
matching the first run's, and its oracle (`TestExit175Oracle`, now
multitest's) runs the very probe at govax through `RunProbe`. ttprobe.py
is retired, kept for the records it made. The phase's probe
(`testdata/xch178`) settled a terminal's form feeds, SET TERMINAL's
width sequences, and DUMP's form (DEVIATIONS.md's "[Phase 178]"). At
the author's request, USERS-GUIDE.md's chapter 14 became
`docs/SCRIPTING.md`, a document of its own on scripting, the chapter a
short summary of the command lines.

## The web terminal (Phases 179–184, done 2026-12-15)

[Phase 179](PHASE-179%20-%20web%20terminal%20plan%20and%20server.md)
plans a web interface to a multiuser govax: `--webserver
[address:]port` (with `--multiuser`, on another port, or alone) serves
a VT100 terminal emulator written from scratch in plain JavaScript (no
npm, no build step), over a WebSocket of govax's own. Return at the
browser's empty screen starts VMS's login dialog, run by govax in the
line, and a good password logs in at a terminal unit as SSH's logins
do; the screen follows the window's size, and EDT works in it, with
the Mac's keypad or an on-screen one. Testing is in layers: Go for the
server and the dialog, node for the emulator's core (cross-checked
against `vtscreen`), and headless Chrome driven over govax's own CDP
client for the page. Phases 180 to 184 have their own docs.

Phase 179 was done 2026-12-14. Its survey measured the server's cost
(+2.09 MB, 5.7% of a stripped build, for `net/http`, TLS, and X.509)
and found TTB taken by the SSH pool's ninth unit, so web lines are on a
controller of their own, TTW, numbered past 7, and `maxusers` is held to
176 (TTA0 to TTV7), which also fixed unit names past Z beyond 208
units. `internal/websocket` is RFC 6455, govax's own, held to the RFC's
examples, malformed frames, and a fuzzer. `internal/webline` is the
server: the page's files, security headers, an origin check of its own
(net/http's `CrossOriginProtection` lets every GET through) and a Host
check against DNS rebinding, limits on connections not yet logged in,
and the web Line, a `KeyLine` whose dialog keeps type-ahead for DCL.
`--webserver [address:]port` and `vax.web.port`/`vax.web.address` start
it with or without SSH's listener, at a loopback address until Phase 180
brings HTTPS. With no login dialog yet, a web login is refused with
NOTYET; `internal/webline/system_test.go` logs in through a test's
dialog to a whole system. The end-to-end test found a window, in
sshline's line as in webline's, where keys typed during a login could
reach the driver before the type-ahead.

Phase 180 was done 2026-12-14. Two probes at the simh VAX's console
(`testdata/web180`, `web180b`) recorded VMS 7.1's login dialog, and
found the Guide to System Security wrong twice: a hardwired terminal
retries after a failure as a dialup line does, and unknown usernames
count toward an intruder. They also found the username edited as on a
hardcopy terminal (DEL echoing `\X`), and both prompts timed by
LGI_RETRY_TMO, not LGI_PWD_TMO. `internal/logindialog` is the dialog
as a state machine, its tests the probes' cases; webline runs it at
each line, and its oracles replay the three records (conn177's C04
too) piece by piece over a WebSocket, every piece matching but where a
web line hangs up and VMS's console goes back to idle.
`internal/breakin` is SSH's break-in detection moved to a leaf, one
Checker shared by both listeners, which now counts a DISUSER account
as VMS did. HTTPS off the loopback: govax's own self-signed
certificate (ECDSA P-256, made in the root, its fingerprint at start)
or the operator's, HSTS for host names, and `vax.web.proxy` for a
server behind one. The security review found a browser that stops
reading able to hold its line's writes, and a hang-up behind them, for
ever; every write now has the keep-alive's limit.

Phase 181 was done 2026-12-14. The emulator's core is a VT100 with the
advanced video option in plain JavaScript (`internal/webline/static/vt100/`:
a parser, the screen, the dispatch, character sets, VT52 mode, the
reports, the keys, and vtscreen's picture), ES2020 modules with JSDoc
types, ASCII, no npm and no build step, touching no web page. Its node
tests (`internal/webline/jstest`, run from `go test` where node 22 or
later is) carry vtscreen's hand-worked cases over one for one, and a
seeded random test found a bug in both models (a resize left the cursor
past a doubled line's half), fixed in both. The cross-check runs every
capture and ttprobe log in testdata, `testdata/vt181`'s streams for what
no session sends, and 2,000 random streams through both models, 20,395
steps compared in about a second: the two agree on screen, hidden
state, and replies, and on every key in every mode. Breaking either on
purpose is caught.

Phase 182 was done 2026-12-14. `internal/browsertest` drives a real
browser at the page: headless Chrome over a CDP client of govax's own
(on `internal/websocket`'s client side) and Safari over W3C WebDriver,
behind one `Browser` interface whose keys are terminal scripts' names;
it is a test harness that no package of govax imports. A first page
(the core on a `<pre>`, the keyboard, the WebSocket, the test hook
`window.govaxTerminal`) passed the first browser tests: every key's
bytes held to vtscreen's, a login to a whole system, SHOW TERMINAL
after a resize, LOGOUT. `tools/look` runs a session at a fresh govax in
the browser and leaves numbered screenshots and screen pictures, so a
developer, or Claude, can see the page as a person does.

Phase 183 was done 2026-12-14, with the author's hands-on check in
Safari and Chrome on a Mac desktop and laptop. The page became a
terminal: a div per line and a span per rendition's run (measured
against a canvas and kept), double-size lines, the status bar and the
settings panel (kept in localStorage), the bell, the Mac's keyboard and
keypad (the table confirmed on real keyboards through `?keys`), an
on-screen keypad showing EDT's functions under DECKPAM, the window's
size followed and DECCOLM fitted, paced paste and copy, and the
connection's states with Return to log in again. `Server.Close` tells
a page "shutdown" and closes with 1001.

Phase 184 was done 2026-12-15. A terminal script runs through a real
browser by the library's `web-govax` connection (TRANSPORT BROWSER),
its keys key events and its capture the bytes the page received: the
EDT probes' oracles, edt172's milestone at three sizes, the script
corpus, and the fit184 probe pass that way, in Chrome and Safari. The
author's fit and finish for remote logins, held to a three-run probe
(`testdata/fit184`): an account's login failures counted and reported
at its next login, as VMS's LOGFAILS; the break-in database shown and
cleared (SHOW INTRUSION, DELETE/INTRUSION_RECORD); and SYSMAN's
SHUTDOWN NODE, VMS's warnings on a halving schedule from a subprocess
of the asker, ending in VMS's last line at the console. The multiuser
mix (`TestMix184`: the console, SSH, and two browsers on one system)
found a page left for another kept its session alive in Chrome's
back/forward cache; the page now closes its connection when it is
left. The security review found a hang-up that waited on a client that
had stopped reading, which froze a multiuser govax over SSH; both
listeners now end a line without waiting. The author's check found
Safari's WebDriver dropping the digit row's shifted characters, fixed
in the harness, and asked that the console's LOGOUT shut the system
down only with `vax.console.logout.shutdown` true, SHUTDOWN NODE being
the operator's way. USERS-GUIDE.md's web terminal chapter and
VAX-VMS-INTERNALS.md's 7.20, "Logins from a browser", describe it.

## Logins at the console (Phase 185, done 2026-12-15)

A multiuser govax's console became a terminal like VMS's OPA0:. No one
is logged in at boot unless `--user` (or `GOVAX_DEFAULT_USER`) names
an account; the console writes nothing while it waits, and Return
starts VMS's login dialog (`internal/consoledialog`, over
logindialog). Users log in and out there in turn: LOGOUT, or a STOP of
the session's process, gives the line back and the system runs on;
SYSMAN's SHUTDOWN NODE and the host's signals shut it down. The
console's rules come from the Guide to System Security and the probe
(`testdata/opa185`, VMS 7.1 on the author's simh VAX): an account with
no password logs in there without one, failures count for `_OPA0:`
sources, and SYSTEM logs in even under evasion or with DISUSER set,
with a warning. The operator's commands need SYSPRV at the console,
each login has its own account's histories, and SET LOGINS limits the
console too. A console with no terminal (`nohup`) makes the system
headless without `--headless`. `vax.console.logout.shutdown` true
keeps Phase 184's console, one session for the system's life.
multitest's `TestOPA185Oracle` holds the console to the probe; it
found that VMS's driver owes a record's line feed until the next
output, which govax's driven lines now do too (two older oracles'
workarounds went with it). At the author's request, `--verbose` tells
the operator of the web listener's refusals (an unknown host, an
origin, a failed TLS handshake, the pending limits) and its events, as
OPCOM's NETWORK messages at a console session or lines at the waiting
console. USERS-GUIDE.md's "Logging in at the console" and
VAX-VMS-INTERNALS.md's 7.18 describe it.

## Host lockdown (Phase 186, done 2026-12-15)

At the author's request, a multiuser govax closes the host to users
from outside. While the configuration key `vax.multiuser.host` is false,
its default, a remote job's process can't use the host at all, whatever
its privileges. That covers host file names, `/HOST`, RUN and EXE$OPEN of
a host image, HFSRTL, container files, EDIT/HOST, and SPAWN/HOST. Set
true, such a process is held to SYSPRV as the console's is. A job is
remote by an inherited mark (`Job.remote`, the author's choice): an SSH
or web login sets it, a subprocess shares it, a detached process
copies its creator's, and a batch job takes its queue entry's
(`jobqueue.Job.Local`, recorded by SUBMIT and `$SNDJBC`; an older entry
counts as remote). The console's sessions, STARTUP, and what they start
are local. The lock is one check ahead of SYSPRV in `HostAllowed` and
`HostCommandAllowed`. Its refusal is SS$_NOPRIV, and `SET DEBUG
PRIVILEGES` traces it naming the key. The sweep (multitest's
`host186_test.go`) found that RMS's own host context never asked the
gate. Commands that looked at a host file without `Locate` (DIRECTORY's
messages, F$SEARCH, F$FILE_ATTRIBUTES) could tell a refused process
whether a file was there, under `vax.sysprv.host` too, since Phase 97.
The context asks the gate now. USERS-GUIDE.md's "Host programs and the
host's gate", its security section and checklist, and
VAX-VMS-INTERNALS.md's 9.12 describe the lock.

## Starting a multiuser system (Phase 187, done 2026-12-16)

At the author's request, the options and keys that start a multiuser
system, grown since Phase 145, were made one scheme. `--multiuser` is a
switch; with it alone the system has the console alone (the old
`--multiuser 0`). `--ssh [address:]port` and `--web [address:]port`
are the listeners, refused without a multiuser system, and the
profile's `vax.multiuser.ssh` and `vax.multiuser.web` supply them, `--ssh
0` and `--web 0` turning a key's listener off. `vax.multiuser.default`
true starts a multiuser system with no `--multiuser`
(`--multiuser=false` overrides it), so a profile with it, a listener's
key, and `vax.multiuser.headless` runs a headless server from `govax
--profile NAME` alone. The keys `vax.multiuser.port`,
`vax.multiuser.address`, `vax.web.port`, and `vax.web.address` are
retired: a profile that has one is told at each start
(`%GOVAX-W-KEYRETIRED`, with the keys that start the same system,
`%GOVAX-I-KEYSET`), and `--multiuser PORT` and `--webserver` are refused
with what replaced them (`cmd/govax/retired.go`). USERS-GUIDE.md's
multiuser sections, `HELP GOVAX MULTIUSER`, and `HELP CONFIGURATION
KEYS` describe it. The author's hands-on check passed the same day.

## The node name (Phase 188, done 2026-12-16)

At the author's request, `vax.node.name` names the node, so that a
server deployment, behind a reverse proxy most of all, has a name of
its own and doesn't show its host's. Without it the node is the host's
short name. Either way the one name, in upper case, is $GETSYI's
NODENAME, LIB$GET_HOSTNAME's host name, SHOW SYSTEM's and SHOW
PROCESS's node, and the prefix of every full device name
(`_DEV1$DUA0:`) and of the operator's messages; a test's console stays
GOVAX. HELP CONFIGURATION KEYS, USERS-GUIDE.md, and SECURITY.md
describe it.

## READ/TIME_OUT (Phase 189, done 2026-12-16)

At the author's request, READ/TIME_OUT=n limits a read of the terminal
to n seconds (0 to 255) from the prompt and then between keys, as
IO$M_TIMED limits a `$QIO` read: a process's own line read now carries
a limit (`corevms.TerminalReadOptions.Timed`). When it runs out, READ
fails with RMS$_TMO (`%RMS-W-TMO`, a warning), the symbol unchanged and
/ERROR's label taken; the row is ended with CR LF. READ's prompt is
written with no carriage return before it. The probe `testdata/read189`,
run on VMS 7.1 on the author's simh VAX, settled each rule, and
multitest's `TestRead189Oracle` holds govax to it. Alongside, the web
terminal's answerback takes control characters, written `<CR>`, so an
answerback can end a READ.

## RMS's $GET of a terminal (Phase 190, done 2026-12-17)

At the author's request, RAB$V_TMO limits a terminal `$GET` as Phase
189's /TIME_OUT limits READ, and, at their word that gaps found are the
phase's to finish, the rest of the terminal `$GET` came with it. A
driven terminal's `$GET` is one terminal read with the RAB's options as
its modifiers (CVT, RNE, RNF, PTA, CCO, TMO): RAB$L_STV is the read's
IOSB's second longword, a single-character terminator isn't stored, an
escape sequence is, after the data, and Ctrl/Z, RMS$_RTB, and RMS$_TNS
follow VMS's answers. `$TRMDEF` came from VMS 7.1's own values (the probe
printed them), in govax's macro library and for FORTRAN, PL/I, and
LINK. `$QIO`'s item-list reads (`IO$_READVBLK!IO$M_EXTEND`: the prompt,
terminators, time limit, initial string and offset, ESCTRMOVR, NOEDIT,
NORECALL) and RMS's RAB$V_ETO with a XABTRM read through the same
driver, and so do read-verify fields: a picture of character classes,
fill and clear characters, left or right justification, AUTO_TAB, the
arrows, and insert mode. The probe `testdata/get190` settled the record
read, and `testdata/get190b`, run four times on VMS 7.1 on the author's
simh VAX, the item lists and fields: their refusals, the IOSB's status
and cursor bytes, the one-based INIOFFSET, Return at an ANY position,
and the driver's carriage returns and line feeds around them. multitest's
`TestGet190Oracle` and `TestGet190bOracle` run both probes at govax and
hold every case to VMS's captures.

## Containers and devices (Phase 191, done 2026-12-17)

At the author's request, a container is to govax what a disk pack is to
a VAX: it goes in a disk drive, and MOUNT mounts the volume there with
VMS's parameters, the device, the volume's label (checked, VMS's
INCVOLLABEL and VOLIDENT for a wrong one), and a logical name. RMS's
mount table holds each drive's attachment, an open host file: a
standing one, SYSMAN's CONTAINER ATTACH or govax's `--attach` and
`--mount`, stays across DISMOUNT; MOUNT/CONTAINER's own goes with it.
SYSMAN's CONTAINER ATTACH, DETACH, and SHOW, and MOUNT/CONTAINER, need
OPER; with `containers.json` in the root they take only the names it
lists, the one way through the host lock, and without it a host path
that the host gate allows. A list that can't be trusted fails closed,
and the operators hear of each attach and detach. A drive with no
container is empty: MOUNT/NOASSIST is MEDOFL, and /ASSIST asks the
operators through OPCOM, as VMS 7.1 did (OPRQST, REPLY's /ABORT, /TO,
and SUBSTITUTE, a batch job's BATCHNOOPR, STOP/QUEUE/ENTRY's forced
exit); a single-user govax's console, its own only operator, says NOOPR
and fails. INITIALIZE formats an attached container, and a drive's
security profile decides who may mount or initialize there (SET and
SHOW SECURITY/CLASS=DEVICE, VMS's default for a disk). Disks are named
with their node, as VMS names them. The probe `testdata/mnt191`, run
twice on VMS 7.1 on the author's simh VAX, settled the rules, and
multitest's `TestMNT191Oracle` holds govax to it; a security review
added a test of every path at a remote terminal and an operator-log
record of each MOUNT/CONTAINER's host file. The rest of device security
is a candidate phase below.

## Device security (Phase 192, done 2026-12-18)

Every device has a security profile, an owner, a protection of R, W,
P, and L, and an ACL, taken when it is made from its class's template,
VMS's eleven (DISK, TERMINAL, PRINTER, MAILBOX, DEFAULT, ...), which
SHOW and SET SECURITY/CLASS=SECURITY_CLASS/PROFILE=TEMPLATE show and
change. One check asks a profile, so every path asks alike: `$ASSIGN`
of a device that isn't shareable, `$ALLOC` and ALLOCATE (VMS 7.1's
order: DEVALLOC, DEVMOUNT, NOPRIV, another's channel), RMS's and DCL's
opens of a terminal, printer, or mailbox, and `$QIO` by a table of
function codes beside the drivers' (a read R, a write W, a physical
function PHY_IO); a disk's block I/O keeps its privileges. A login
makes the user the owner of their terminal; an unprivileged user is
refused a printer, OPA0:, idle units, and others' terminals until the
operator opens one (SET SECURITY/CLASS=DEVICE, SET PROTECTION/DEVICE).
Disks' profiles and changed templates are kept across a boot in
SYS$SYSTEM:VMS$OBJECTS.DAT. SET AUDIT and SHOW AUDIT, their settings
kept in SYS$MANAGER:VMS$AUDIT_SERVER.DAT, raise security alarms in VMS
7.1's form at the terminals enabled for SECURITY: device access by the
settings or a device's alarm ACEs, mailboxes made and deleted, volumes
mounted and dismounted, and the listeners' break-ins. The probe
`testdata/dev192`, run on VMS 7.1 on the author's simh VAX, settled the
templates, the order of the refusals, and the alarms' texts; multitest's
`TestDEV192Oracle` holds govax to it. A security review re-walked
every path at a remote terminal and bounded a broadcast flood at a
terminal that doesn't drain (64 KB queued, then dropped). Audits, the
journal, and other classes' alarms are the candidate "Security
auditing" below.

## The mount services (Phase 193, done 2026-12-19)

At the author's request, `$MOUNT` and `$DISMOU` are system services, as
on VMS, and MOUNT and DISMOUNT are programs that call them. The
services are in shareable images, MOUNTSHR.EXE and DISMNTSHR.EXE, with
VMS 7.1's transfer vectors and GSMATCH (their structure and values read
from VMS's images, no code), installed protected at startup, so a plain
LINK finds them. Behind both is one engine, `dclcmd`'s, reached through
`corevms.VolumeServices`, which govax's own mounts (the system volume,
the startup volumes, `--attach`) call too. VMOUNT.EXE and DISMOUNT.EXE
are PL/I programs (`internal/mountcmd`) that read the command with the
CLI$ routines, build the item list, and exit with the service's status;
the service writes every message, its status inhibited once shown, and
the commands' Go handlers stay as the fallback where no image runs.
Every item code and flag of VMS 7.1 is known: the ones govax's disks
can carry out are (the label, logical name, kind, `MNT$_OWNER` and
`MNT$_VPROT`, ...), the cache and ACP items are checked for their
privilege and change nothing, and tape, shadow-set, volume-set, and
foreign mounts are refused with VMS's statuses. No item names a host
file: MOUNT/CONTAINER calls govax's own `GOVAX$MOUNT_CONTAINER`, which
asks what CONTAINER ATTACH asks. The operator-assisted mount is a
service wait, canceled when its image or process goes; `$DISMOU`
refuses a volume with files open (DISM's CANNOTDMT and USERFILES), and
with `DMT$M_OVR_CHECKS` marks it for dismount, closed to new opens and
mounts until its last file closes. Two probes of VMS 7.1 on the
author's simh VAX, `testdata/mnt193` and `mnt193b`, settled the order of
the checks, the statuses and messages, and the definitions' values;
multitest's `TestMNT193Oracle` and `TestMNT193bOracle` hold govax to
them, and what they found came in too: SHOW SYSTEM's selections, SHOW
DEVICE/FILES, `$STATUS` kept after Ctrl/Y, a drive's RCT, VMS 7.1's
texts for shared messages under another facility. A security review
walked a program's calls at a remote terminal under the host lock. SET
VOLUME, foreign mounts, and `$INIT_VOL` are candidate phases below.

## SET VOLUME (Phase 194, done 2026-12-19)

At the author's request, SET VOLUME changes a mounted volume, with every
qualifier VMS 7.1 takes. New `ods2` API (v0.1.42 and v0.1.43) rewrites
the home block, every copy INITIALIZE made, from what the disk holds,
and reads and writes SECURITY.SYS's profile, its decoder checking every
length. The label, owner, protection, file protection, extension,
retention, windows, user name, data check, and the erase and high-water
marks go in the home block and stay; mount verification, unload,
subsystems, and write-through are the mount's alone; `/ACCESSED` asks
OPER and `/SUBSYSTEM` SECURITY. Who may use it was VMS 7.1's answer:
the volume's owner and the SYSTEM category, not the volume's ACL or
VOLPRO. A new label shows at once but keeps the mount's DISK$ name and
RMS's lock names until the next mount. SET SECURITY/CLASS=VOLUME and
`$SET_SECURITY` change the owner, protection, and ACL, in the home block
and SECURITY.SYS, under control of the volume or VOLPRO (with SYSNAM for
a /SYSTEM volume). The fields now do what they say: a volume's
protection and ACL are checked before every file's (R, W, C, D, BYPASS
alone passing, so govax's own work is never stopped); retention gives
files expiration dates when made, written, and read; DELETE/ERASE,
PURGE/ERASE, SET FILE/ERASE_ON_DELETE, and the volume's mark erase
freed blocks; high-water marking needed nothing, as ods2 never shows a
reader old data. A probe of VMS 7.1 on the author's simh VAX,
`testdata/vol194` (39 cases), settled the messages, statuses, and
rules, and multitest's `TestVOL194Oracle` holds govax to it with no
differences after masks for what two systems can't share; it also
found DCL's skip of a failed image's data lines (SKPDAT). A security
review held remote users, a narrowed volume, a label changed under
record locks, and a damaged SECURITY.SYS to tests. The phase doc's
"Where things stand" lists the unconfirmed rules and the boot block
INITIALIZE doesn't write.

## Build versions (Phase 195, done 2026-12-19)

At the author's request, the twenty images `go generate` makes (FTNRTL,
PLIGRTL, the eleven libraries in SYS$SHARE, FCALC, PCALC, DCLSHR and
TYPE, VMOUNT and DISMOUNT, WHAT) name the govax build that made them, as
an image linked at a govax prompt does; before, their linker
identification was a bare "GOVAX". Each generator reads
`cmd/govax/tools/buildver.txt`, but stamps an image only when what
builds it changed: it rebuilds the image with the version the committed
image names and keeps it if the two match, so `build -i` changes no
image and a system volume refreshes an image only when it really
changed. The committed-image tests rebuild with the image's own version.
`internal/buildver` holds the rule and the names, which dclcmd's
commands share: the 15-character linker identification keeps the
version first, dropping "GOVAX" and then the "V" when it must (the
author's rule). `GOVAX_RESTAMP=1 go generate ./...` stamps every image
anew. The libraries followed (subtasks 3 to 5): a library's librarian
name, LIBRARY/LIST's creator, is "GOVAX Librarian V1.3-1781" within its
31 characters, from LIBRARY/CREATE and `LBR$OPEN` with the running
govax's version and from the generators by the same rule (the system
macro library and the seven help libraries); FORSYSDEF.TLB and
PLIGSYSDEF.TLB, built at each refresh of the system volume before, are
committed and stamped by it (`internal/sysdeflib`).

## Save sets from elsewhere (Phase 196, done 2026-12-20)

The BLISS-32 kit from VSI's freeware site, downloaded to the host and
copied in byte for byte, read at govax but was "unreadable" at VMS: a
save set on a volume must be a file of fixed-length records as long as
its blocks. A probe of VMS 7.1 (`testdata/bck196`, held by multitest's
`TestBCK196Oracle`) settled the rules, and govax now follows them:
BACKUP refuses such a file with VMS's NOTSAVESET or INVBLKSIZE
messages, then names the block size and the SET FILE/ATTRIBUTE command
that repairs it, a command govax gained as VMS 7.3-1 has it (every
keyword, VMS 7.1's messages). BACKUP also gained `/VERIFY` (a second
pass that compares what a save or restore wrote) and `/INTERCHANGE`
(no ACLs, and created directories given the default protection less
delete); the tape qualifiers are accepted on a disk save set, as VMS
accepts them, with BADQUAL for `/RELEASE_TAPE` and BUFFQUAL for
`/BUFFER_COUNT`, so a kit's command runs unchanged. The probe also
showed rules govax had missed: a directory file is saved only when the
name pattern matches it, the directories a restore creates take the
protection the save set records, the recorded command has no blank
before a "/", the continued prompt `_$ ` has no NUL, "Written on" names
the physical device, and a listing may go to NL:. The oracle's one
difference left is a file of VMS's own with stale bytes past its end of
file. The kit itself was installed on the simh VAX by VMSINSTAL from
save sets govax repacked.

## Tapes (Phases 197–203)

[Phase 197](PHASE-197%20-%20tapes%20plan%20and%20containers.md) plans
virtual tapes at the author's request (2026-12-20): a `.tap` file, the
image format simh uses (`TAPE-FORMAT.md`, a clean-room specification
written from simh's side of a Chinese wall), goes in a tape drive as a
container goes in a disk drive, and the tape then behaves as it does on
VMS 7.1 on the author's simh VAX: `$QIO`'s functions, INITIALIZE and
MOUNT of ANSI-labeled and foreign volumes, RMS's sequential files,
COPY, DIRECTORY, and TYPE, BACKUP with multivolume save sets, image and
incremental backups. Files written by govax and by simh's VMS, after
the same operations, are to be identical byte for byte, so tapes carry
data both ways; each phase's probe leaves its tapes beside its captures
and its oracle compares both. The author reviewed the plan the same
day: simh's tail policy (a write leaves old bytes after it, the end of
data found by a scan at attach), four TU81s MUA0: to MUA3:, a blank
reel made only when asked, TU81's capacity, a convenience that steps a
reel's name for a volume set, BACKUP made complete (/IMAGE, /DELETE,
/FAST, /JOURNAL), and a host subcommand, `govax tape`, that lists,
checks, and creates reels and later extracts and builds labeled tapes.
The phases: 197 (the format, the drives, reels, tape probes), 198 (the
driver), 199 (ANSI labels, INITIALIZE, MOUNT, the tape ACP), 200 (RMS
and DCL on tape), 201 (BACKUP on tape), 202 (image and incremental
backup), 203 (the milestone and `docs/USING-TAPES.md`); each has its
doc, the later ones drafted to reserve their numbers.

Phase 197 was done the same day. `internal/tapeimage` is the format, a
leaf, fuzzed. STARTUP.COM defines the drives, TU81s MUA0: to MUA3:
with the values simh's VMS gave (`vax.tape.drives` says how many, 0
for none; an attach never makes a tape drive), and SHOW DEVICE,
`$GETDVI`, and ALLOCATE answer as VMS 7.1 did. A reel is an attachment
of RMS's mount table (`rms/tapeattach.go`, an open `tapeimage.Tape`),
put in by SYSMAN's CONTAINER ATTACH (/CREATE makes a blank reel) or
`--attach`. `govax probe` gives VMS tapes (a probe's TAPE and LOAD
lines, the connections' TAPE_LOAD and TAPE_UNLOAD), and `govax tape`
lists, checks, creates, and trims reels on the host. The probe
`testdata/tp197`, run twice on the author's simh, recorded the drives
and a first sweep of what VMS writes on tape (INITIALIZE, MOUNT, COPY,
BACKUP), its reels committed for the later phases; `TestTP197Oracle`
holds govax's drives to it.

Phase 198, the magtape driver, was done the same day. `rms.TapeUnit` is
a drive's state over its reel (validity, density, BOT, EOF, EOT, a lost
position), and `corevms/tapedriver.go` the driver: every logical,
physical, and virtual function of a TU81, the IOSB with DEVDEPEND, and
one gate for who may (`LOG_IO`, `PHY_IO`, the drive's L access on a
foreign tape) and whether the volume is valid. MOUNT/FOREIGN and
DISMOUNT of a tape (`dclcmd/tapemount.go`, VMOUNT and `$MOUNT` too),
SHOW DEVICE and `$GETDVI` of a mounted tape, and CONTAINER
ATTACH/CAPACITY with `vax.tape.capacity`. The probe `testdata/drv198`
took three runs on the author's simh, which stopped twice on defects of
simh's TQ (`testdata/simh` has a reproducer and a report for each);
`TestDRV198Oracle` holds govax to its captures and reels, every case.
MOUNT/FOREIGN of an empty drive waits for a reel, as VMS's did
(Decision 9, the author's call), and the govax connection loads reels
out of band, with termscript's new ATTACH REEL and DETACH REEL, run on
the machine as host tasks.

Phase 199, ANSI volumes, was done the same day. `internal/ansilabel` is
the labels (VOL1, VOL2, HDR1 to HDR4 and their trailers), a leaf,
fuzzed; INITIALIZE of a tape writes a volume as VMS 7.1 does, MOUNT of
a labeled tape reads and checks it (`dclcmd/tapeinit.go`,
`tapelabeled.go`, over `rms/tapevolume.go`), and the tape ACP's file
functions (IO$_CREATE, IO$_ACCESS, IO$_DEACCESS, IO$_MODIFY, a file's
virtual blocks, IO$_ACPCONTROL's positioning) are `rms/tapeacp.go` and
`corevms/tapeacp.go`. The probe `testdata/ans199`, five runs on the
author's simh, found most of the ACP's rules the manuals leave out (a
lookup by name needs a directory ID, a name a version, a create at the
current position writes over unexpired files); `ans199b` decoded VMS's
VOL2, which records only the group's and world's read and write, and
the owner in octal fields that a write access blanks. Both are held by
multitest's oracles, every case and every reel record matching.

Phase 200, RMS and DCL on tape, was done 2026-12-21. A tape file's
records are `rms.TapeStream` (D, F, and U formats in blocks, HDR2 and
HDR3 as VMS 7.1 writes them), and a tape is a third kind of place
(`FileLocation.Tape`) beside the host and a volume: COPY, DIRECTORY,
TYPE, APPEND, CREATE, SEARCH, DCL's OPEN, READ, and WRITE, F$SEARCH,
F$PARSE, and F$FILE_ATTRIBUTES use it, the commands that change a file
in place refuse it with VMS's messages, and a program's RMS services
(`rms/rmstape.go`, one table of RAB services) reach it, so FORTRAN and
PL/I programs read and write tapes. Volume sets: a write at the end of
a reel ends the volume and returns the need for the next as a retry, a
read meeting EOV does the same, and the caller asks the TAPES operators
through OPCOM (`corevms/tapevolume.go`), a program's service waiting
as services do and a command in `Context.Wait`; REPLY gained
/INITIALIZE_TAPE and /BLANK_TAPE. The probes `testdata/rms200` and
`rms200b` (the set, five runs on the author's simh) hold govax by
multitest's `TestRMS200Oracle` and `TestRMS200bOracle`, every case and
reel byte matching but rms200's C08 and B03, where VMS hung, and
rms200b's R02, a job's final status after STOP/QUEUE/ENTRY.

Phase 201, BACKUP on tape, was done 2026-12-21. BACKUP mounts a tape
foreign itself and writes a save set as a file of the volume, with the
labels VMS's BACKUP writes (`rms/tapesaveset.go`): at the start of a
new volume with /REWIND, else after the last file. It checks the reel's
label (the manual's match rule, the default label from the save set's
name) and expiration first, and asks QUIT, NEW, or OVERWRITE at the
terminal or of the TAPES operators (/ASSIST). The tape qualifiers are
carried out (/LABEL, /TAPE_EXPIRATION, /PROTECTION and /BY_OWNER in
VOL1 and VOL2, /BLOCK_SIZE's limits on tape, /RELEASE_TAPE,
/EXACT_ORDER, /IGNORE=LABEL_PROCESSING), and save sets are listed,
restored, and compared from tape, found by name forward from the
tape's position or from its start. A save set runs across reels: the
writer asks the tape after each block whether it has passed EOT
(`backup.VolumeOutput`), ends the volume with EOV labels as VMS does
(its last redundancy group closed early, the block already made
carried to the next volume after a summary block), and BACKUP asks for
the next reel at the terminal or through OPCOM, for writing and for
reading (`dclcmd/backupvolumes.go`). The probe `testdata/bck201`, four
runs on the author's simh, holds govax by multitest's
`TestBCK201Oracle`, every case and reel but W08, where VMS's BACKUP
failed with an ACCVIO.

Phase 202, image and incremental backup, was done 2026-12-22, with
the author's hands-on check. BACKUP
saves a volume whole (/IMAGE, to tape or a disk save set, with the
volume summary record VMS writes), restores it to a disk mounted
foreign, initialized from the save set or with /NOINITIALIZE from its
own home block, and compares it; files are restored selectively from an
image save set. /RECORD dates each file saved, /SINCE=BACKUP selects by
it (VMS 7.1's rule for modified directories, the MFD's self entry
counted), and BACKUP/INCREMENTAL restores the incremental save sets
over an image restore, newest first, leaving out the files deleted
since. /CONFIRM, /DELETE, /FAST, /JOURNAL and BACKUP/LIST/JOURNAL,
/PHYSICAL, copy and compare between disks, files and volumes, and the
remaining qualifiers VMS 7.1 has are carried out. Gaps found on the way
were closed in the phase: INITIALIZE of a disk with the volume's
parameters (/CLUSTER_SIZE, /MAXIMUM_FILES, /HEADERS, and the rest),
DUMP/HEADER, SET FILE/REMOVE and /ENTER, DISMOUNT unloading a removable
disk as VMS does (the drive MEDOFL until the container is attached
again, /NOUNLOAD keeping it), and ods2 v0.1.46's index file end of file
with more than 16 headers. SET MAGTAPE was added at the author's
request: a foreign tape positioned, marked, rewound, or unloaded from
DCL, each qualifier a function of the magtape driver. The probes
`testdata/inc202` (23 cases) and `mag202` (13 cases), run on the
author's simh, hold govax by multitest's `TestINC202Oracle` and
`TestMAG202Oracle`, every case, reel, and disk.

Phase 203, the tapes milestone, was done 2026-12-22, with the author's
hands-on check, which finished the tape program. `govax tape` gained `files`, `extract`, `build`, and
`add`, a labeled reel opened on the host as a drive of its own mount
table (`internal/tapehost`), so the rules for records, text, and binary
are COPY's and DIRECTORY's. A reel attached with stepping (SYSMAN's
CONTAINER ATTACH/STEP, `--attach-step`) is a stacker: unloaded, it is
followed by the next reel of its series, the last run of digits in its
name counted up, each step an attach by the one place that decides
attaches, a blank reel made only with /CREATE and at most 99 a series;
it serves forward requests only. `docs/USING-TAPES.md` is the user's
manual for tapes. SECURITY.md's Survey 3 (Appendix D) reviewed tapes in
a multiuser system and fixed what it found: another user's private
tape was reachable through RMS (now `RMS$_DNR` with `DEVALLOC`, as for
a disk), a reel had no physical end past EOT, and a series could make
blank reels without limit. Gaps found on the way were closed: COPY of
an empty tape, a list of quoted host files concatenated, quotes inside
a DCL parameter. The milestone probe `testdata/ms203` (files to a
labeled tape and back, a week of image and incremental backups
restored to a blank disk, a save set across two reels, and a reel
govax built read on VMS) passed on the author's simh, and multitest's
`TestMS203Oracle` holds govax to it in every case; `TestMS203VMSReels`
reads every reel VMS wrote at govax, a volume restored from them held
to VMS's own restore. Its last gaps were INITIALIZE's owner name (blank
unless /USER_NAME gives one), `$GET` of undefined records (as long as
the buffer, the last short), and a vertical tab at the terminal (four
line feeds). The phase doc's "Where things stand" is the follow-up
list.

## The vault (Phase 204, done 2026-12-22)

Phase 204 gave govax an automated operator for tapes. With `--vault
DIR` or `vax.vault.path`, a host directory holds each user's reels
(and disks) in a subdirectory of their own, named by label
(`internal/vault`, a leaf, its names fuzzed). MOUNT's assisted mounts,
BACKUP's first and later volumes, and RMS's volume sets now say what
they need (`corevms/vaultneed.go`: the user, the drive, the label, a
read or a write), with nothing VMS shows changed; a tape drive's
silent wait says it too, and BACKUP waits for its first reel as MOUNT
does. The vault (`corevms/vault.go`, among the system's events and
timers, after `vax.vault.delay`) loads the user's reel of that label,
or creates and initializes one for a write, through the trusted
attach the console gives it (`dclcmd/vault.go`), and answers as the
operator `_NODE$VAULT:` with REPLY's own replies; its messages come
from user VAULT. A reel whose first file is another save set isn't
used for a later volume (the collision guard). What it can't serve
goes to a person enabled as an operator, else is aborted
(`vax.vault.fallback`). Reels are the user's alone, in drives they may
use; `vax.vault.limit` and `vax.vault.capacity` bound the host's disk.
The VAULT command (`dclcmd/vaultcmd.go`) shows, creates, and deletes a
user's reels. `SYS$EXAMPLES:VAULT_BACKUP.COM`, the sample procedure, a
weekly image and daily incrementals that resubmit themselves, ran a
week unattended in multitest's `TestVaultBackupWeek204`, the disk then
rebuilt from the reels and compared. `docs/USING-TAPES.md`'s section 9
is the user's account; SECURITY.md's Survey 4 (Appendix E) reviewed the
vault and made sure every reel has an end. The author's hands-on check
went well on 2026-12-23, and S4-2 was fixed the same day: a reel the
vault loads for a request is held for that process until it is
mounted, so another user's request or waiting mount on a shared drive
no longer takes it. The phase doc's "Where things stand" is the
follow-up list.


## PL/I performance (Phase 205, done 2026-12-25)

Phase 205 went back to PL/I's `/OPTIMIZE` (Phase 131's) with memory
references as the first measure and instructions as the second, govax
measured against itself (a measuring build counts a program's own data
reads and writes; `testdata/opt205`). Against Phase 131's compiler the
17 kernels execute 15.3% fewer instructions and make 19.4% fewer
references, the corpus 3.0% and 9.9%, and PCALC's session 18.1% and
54.8%.

- **Lowering's hidden tests are blocks** (flatten), constants are
  regrouped and folded with ranges (simplify), and a whole variable
  assigned to another is copied by `MOVQ` and `MOVL` (moves).
- **The register allocator colors live ranges** (webs) over R0 to R11:
  longwords, words and bytes widened to longwords (`opt/words.go`),
  floating values (D and G in pairs), parameters' addresses, the static
  link. The scratch registers are shared with the code generator, which
  is told what is busy at each statement (`ir.Routine.Held`) and counts
  its own needs exactly (`codegen/fit.go`). A register must earn its
  save.
- **A variable whose address is given away** keeps its register where
  the address can't be kept: one passed to a procedure of the
  compilation that only loads and stores through it
  (`opt/confined.go`), and one PLIGRTL is given, which is in the frame
  only for the statement that gives it (`opt/descriptors.go`,
  `allocator.ioGivenAt`).
- **Values common to several blocks** are computed once
  (`opt/commonvalues.go`); a value's range is known by place, from the
  tests that lead there (`opt/flowranges.go`); a subscript that
  multiplies its loop's variable is stepped with the loop
  (`opt/strength.go`).
- **Small procedures and begin blocks are expanded in line**
  (`opt/inline.go`), a parameter becoming its argument where it can.
  The traceback keeps its rows: marks in the MACRO file become records
  in the traceback table, which `dbgsym` reads back. Nothing is expanded
  under `/DEBUG`, or in a program that uses ONARGSLIST or calls
  LIB$ESTABLISH or LIB$REVERT.
- **An array element a loop keeps using** is held in a register for
  the loop (`opt/elements.go`): a matrix product's inner loop makes half
  the references.
- **PLIGRTL**: TRANSLATE's, SEARCH's, and VERIFY's tables are made by
  the compiler where constants decide them (three `_T` entries, GSMATCH
  1,47), a STATIC string nothing changes counting as a constant
  (`opt/constsets.go`); a GET or PUT statement no longer clears its
  state by `MOVC5`, about 100 references fewer a statement.
- **A program compiled both ways at random** (`TestPLIOptimizerRandom`)
  is the phase's main test, with the code generator checking the
  allocator's word at every statement. It found what the corpus
  couldn't, two of them older than the phase: PLIGRTL lost a GOTO out of
  an ON-unit to a label of the block the condition was raised in
  (`$UNWIND` does nothing for a depth of 0), and a routine longer than
  32,767 bytes didn't assemble, in PL/I or FORTRAN (`macgen.Far`, its
  branches and its `CASEL` tables). A third older one was found by
  reading: `IF N ^= 0 & 100/N > 3 & 100/N < 9` divided by zero under
  `/OPTIMIZE`, the repeated value computed before the test that guards
  it (`testdata/pli/guarded.pli`).
- **Left** (the phase doc's "Where things stand"): calls between
  modules, arrays and strings given by descriptor, a VMS round for the
  forms real MACRO hasn't seen.

## FORTRAN performance (Phase 206, done 2026-12-26)

Phase 206 went back to FORTRAN's `/OPTIMIZE` (Phase 84's) as Phase 205
went back to PL/I's: memory references the first measure, instructions
the second, govax measured against itself (`testdata/opt206`). Against
the compiler as it was, the fifteen kernels execute 9.2% fewer
instructions and make 42.3% fewer references, the corpora 0.1% and 0.9%
(their time is FTNRTL's), and FCALC's nine scripts 12.0% and 69.8%.

- **A function's value of a derived type is built where it is assigned**
  (`opt/results.go`), and a record assigned to another is moved by `MOVQ`
  (`opt/moves.go`): FCALC's references fell by 60% from these alone.
- **A variable keeps a home in memory only where a program can tell**
  (Decision 2): one read before it is set on some path, or with SAVE,
  STATIC, or an initial value. The rest die at RETURN, each of a
  variable's separate lives a cell of its own (`opt/webs.go`), and a
  register must earn the two references its save costs each call
  (`opt/registers.go`'s `earnSaves`).
- **A function's value is read from R0** where the next statement can
  (`opt/callvalues.go`), lowering's temporaries split by their uses first.
- **Calls of a file's small procedures are expanded in line**
  (`opt/inline.go`, before the passes): a dummy argument becomes the
  argument where that is at a fixed address; a callee is expanded only if
  none of its variables can be read before it is assigned. The traceback
  keeps its rows by Phase 205's records, which MACRO now reads for
  FORTRAN too. Nothing is expanded with `/DEBUG`'s symbols, or in a file
  that calls LIB$ESTABLISH or LIB$REVERT.
- **The range of each longword is followed** (`opt/ranges.go`): intervals
  by block, tests narrowing them, loops widened and narrowed; a sum that
  could overflow says nothing, a DO variable's step excepted. `MOD` by a
  power of two of a number that isn't negative is a mask, a test of it
  against 0 a test of bits, a test the ranges settle a jump, a subscript
  check that can't fail gone.
- **An array element is held through its loop** (`opt/elements.go`): an
  element or a record's field whose address the loop doesn't change, that
  nothing else in the loop could be and no call could reach, is loaded
  into a temporary before the loop and stored on each way out, and the
  allocator gives the temporary a register. `A(J)` and `A(J+1)` are known
  apart. `whet` went from -18.2% references to -77.5%.
- **FTNRTL:** `FTN$VERIFY` and `FTN$SCAN` clear their table by quadwords.
- **Programs compiled both ways at random** (`TestFortranOptimizerRandom`)
  are the phase's main test beside the corpora. They found a compiler bug
  older than the phase (a variable `L40` and a statement labeled 40 were
  one symbol) and an ordering mistake of the phase's own; a mistake they
  missed (liveness taking a store to an element for an overwrite of its
  whole record) was found by a kernel, and they now cover it.
- **Left** (the phase doc's "Where things stand"):
  common values across blocks (built, measured, and not adopted: 0.03%
  of FCALC's instructions where it is safe), a local passed to a procedure of the file kept in a
  register between the calls, expansion across files, a VMS round for the
  six new corpus programs.

## Container locking (Phase 207, done 2026-12-27)

Two govax processes could mount one container for writing, which damaged
its volume within a few files; only the system volume was locked.

- **Each attachment holds a lock on its open file** (`internal/hostlock`),
  exclusive for a writer and shared for a write-locked drive, on macOS,
  Linux, and Windows (`LockFileEx`, on a byte past the end). A busy
  container is refused (BUSY), for reading as for writing. The system
  volume's second session still reads it beside its writer.
- **Everything else that changes a container takes the same lock**
  (`hostlock.Guard`): INITIALIZE/CONTAINER, ANALYZE's repair, `govax
  tape`, `govax probe`, VAULT DELETE.
- **Host diagnostics** (`internal/hostdiag`, `corevms/hostreport.go`): which
  host file is locked and which process has it, told to OPA0: or TTA0: and
  to `govax-host.log`, never to another terminal or OPERATOR.LOG. The
  queue manager's QMANNOTSTARTED is explained there too.

## Flaky tests (Phase 208, done 2026-12-27)

The tests that failed under a full run's load and passed alone, run to
ground one at a time, to learn whether govax itself misbehaves on a
busy host.

- **`tools/flake`** runs one test, or a whole package, many times at
  once under load and stalls, and keeps each failure's output.
- **Ten faults were govax's**, each an order of two steps that a busy
  host could come between, none unlocked data: a lost web line ended as
  refused; a connection cut off in the middle of its upgrade at a
  shutdown; a connection inherited by a child process as it was
  accepted (`internal/forksafe`; SECURITY.md, S1-17); `Serve` after
  `Close`; an interrupt key typed before the image began, forgotten; a
  waiting process shown computable; a paste begun as the page
  connected; a session closed by `Close` in the moment after its shell
  began; a closed terminal's output called drained before its line was
  hung up; the shutdown signals let go before the process had exited.
- **The rest were the tests'**: keys typed and questions asked by the
  host's clock, captures read by where their case boundaries fell
  (`Record.Settled`), two systems' two clocks. Their patterns are
  FLAKY-TESTS.md's "Working a flake".
- **Left** (the phase doc's "Where things stand"): `TestCDPLost`,
  presumed fixed and not reproduced.

## A process's failure is its own (Phase 209, done 2026-12-28)

Opened 2026-12-27 from a bug report: a PL/I program that stored through
a pointer it never set sometimes took a multiuser system down
(`GOVAX-S-HALTED`).

- **Subtask 1 (done 2026-12-27).** The pointer held a saved frame
  pointer left on the stack, so the stores wrote over the program's own
  call frames. No protection was broken. Image exit looked for the frame
  that the image was started on by following the saved frame pointers,
  found nothing, and halted the CPU. Now the image ends without its
  frame (`cpu.ImageEnder`, `machine.EndImageWithoutFrame`), and the CLI
  keeps its own stack pointer.
- **Subtask 2 (done 2026-12-27).** A Go error returned by something
  govax did for a process's user- or supervisor-mode code (a service, a
  library routine, the handler search) ends that process's image with
  `SS$_BUGCHECK`, as VMS treats a bugcheck from those modes (Internals
  book, 8.2.2.1), where it stopped the system: `JMP G^SYS$SRCHANDLER`
  was enough. The Go text goes to the console and the host log
  (`%GOVAX-E-PROCFAIL`), never to the user. Process 1 of single-user
  govax still shows the raw error. `machine/processfailure.go`.
- **Subtask 3 (done 2026-12-27).** The probe `testdata/cond209` asked
  VMS 7.1 what its search for a condition handler does with frames a
  program has written over. An error in the search (a handler that
  can't be called, `SYS$SRCHANDLER` reached cold) goes straight to the
  last chance handler: one report, and the image ends. govax had started
  the search over until the stack was used up. The report's own case
  gave on VMS the very messages of the report. The dispatcher's other
  returns for what couldn't happen are access violations now, and a
  signal array is read by a bounded count. Held by multitest's
  `TestCond209Oracle` and `TestDispatchRuined209`.
- **Subtask 4 (done 2026-12-27).** Every route by which a step's error
  is judged, read and tried (the phase doc's table). One fault: a
  failure in a process under its own debugger showed the user govax's
  text; the session is told the image ended instead.
- **Subtask 5 (done 2026-12-28).** A random test, multitest's
  `TestProcessAbuseRandom209`: MACRO programs made from a number, each
  damaging its own frames, stack pointer, stack pages, ASTs, and
  signal arrays and then exiting, faulting, signaling, unwinding, or
  jumping into a service, run one after another by an unprivileged
  user in a multiuser system that must stay up. It found six faults:
  a stack page deleted or protected, a stack written over to its top,
  and the T bit left set each cost the user their session (rundown
  repairs the stack; the CLI keeps its frames and clears the PSL's
  flags); a chain of frames that loops froze the system in the handler
  search (searched in parts now) and could exhaust the host's memory
  in `$UNWIND` (a limit); a forged PSL in an AST's frame stopped the
  system at the next context switch (the exit applies REI's rules);
  and a program that disabled its ASTs was deaf to Ctrl/Y (DCL's AST
  follows a supervisor-mode AST's rules). 4,800 programs at six seeds
  ran clean afterwards.
- **Subtask 6 (done 2026-12-28).** SECURITY.md's Survey 7 (Appendix
  H), "programs that damage their own process": twelve findings, nine
  fixed, folded into the guide. The phase's additions to the user
  documents revised to the style guide.
- **The author's hands-on check** went successfully (2026-12-28).
- **Open** (the phase doc's "Where things stand"): a CLI in supervisor
  mode on its own stack, as VMS's
  DCL is, which would make four of subtask 5's repairs unnecessary
  *(Resolved in Phase 210.)*; the
  rules DEVIATIONS.md lists as unconfirmed.

## DCL in supervisor mode (Phase 210, 2026-12-28)

Proposed 2026-12-28 from Phase 209, whose repairs each defended a
command interpreter that ran in user mode on the stack of the image
that it ran. The phase gives govax VMS's design. It was worked on the
branch `phase-210-plan`.

- **The survey and the review (subtask 1).** The VMS model from the
  Internals book, govax's stub, twelve gaps, and one fault (F1: an
  image that executes the two instructions that enter DCL's Go made DCL
  believe that the image had ended). The author accepted the
  recommendation, with the supervisor stack in P1 and F1 fixed in the
  phase.
- **The probe (subtask 2).** `testdata/mode210`, 25 cases of what a
  user-mode program sees of the separation, run on the author's simh
  VAX. VMS 7.1's supervisor stack is 32 pages that end at `7FFED800`.
  Every read of a caller's mode in `corevms` goes through
  `callerMode`.
- **The supervisor stack in P1 (subtask 3)**, `URSW`, owned by
  supervisor mode, so that `$SETPRT`, `$CRETVA`, and `$DELTVA` refuse
  user mode with SS$_PAGOWNVIO.
- **The stub in supervisor mode (subtask 4).** An image starts as a
  change to user mode with a PSL of its own (`cpu.Engine.StartImage`)
  and ends by `$EXIT`, which searches inward to DCL's termination
  handler. DCL resumes from nothing that the image left
  (`corevms.ResumeInterpreter`). The shim asks the PSL and the PC who
  entered it (`fromStub`).
- **The user stack is the image's (subtask 5)**: deleted at rundown,
  or with paging off reset to pages of zeros. Phase 209's repairs
  removed.
- **Ctrl/Y (subtask 6)**: a supervisor-mode AST, set aside while DCL
  reads. EXIT lets the image exit with SS$_CLIFRCEXT, STOP ends it and
  leaves SS$_NORMAL, as VMS 7.1.
- **Entering DCL from an image (subtask 7)**: DCL's change mode
  handler. LIB$PAUSE enters by a CHMS that only Go can mark, and any
  other CHMS is answered CLI$_INVREQTYP. A search for a handler in
  supervisor mode stays on the supervisor stack.
- **Rundown against VMS's list, and a random test (subtask 8)**:
  `$DELPRC` of the process itself and `$EXIT` from executive or kernel
  mode delete the process. multitest's `TestCLIAbuseRandom210`, 2,720
  programs aimed at their command interpreter, found no fault.
- **Process 1 of single-user govax (subtask 9)**: the console in
  supervisor mode once `EXE$INITIALIZE` has run, RUN starting its image
  in user mode on a new user stack, EXIT at its Ctrl/Y level running
  the exit handlers.
- **The oracle (subtask 10)**: multitest's `TestMode210Oracle` holds
  govax to the probe's capture in five runs, with five listed
  differences.
- **The close-out (subtask 11)**: SECURITY.md's Survey 8 (Appendix I),
  "what an image can reach of its command interpreter": twelve
  findings, six fixed. The author's hands-on check passed 2026-12-28.
- **A routine called while process 1's image is stopped (subtask
  12)**, asked for after the close-out. The machine debugger's CALL,
  and SPAWN at the Ctrl/Y level, ended the image when the routine
  returned. The image's registers are now saved and put back
  (`machine/imagecall.go`), and a called routine's `$EXIT` is the
  image's exit. CALL is held to VMS's log (`testdata/dbgcmd`'s
  `call.dlg`) in both debuggers, with one listed difference where
  there were eleven: "value returned is", R0 as it was, `%VAL`, a
  break inside the routine, and SHOW CALLS' "above routine called
  from DEBUG CALL command". Two faults of a process's debugger at a
  stop inside a called routine were fixed with it.
- **Open** (the phase doc's "Where things stand"): which two ASTs
  VMS's DCL has outstanding at its prompt; the rules DEVIATIONS.md
  lists as unconfirmed; CALL's `%REF` and `%DESCR`. (Done after the
  merge, 2026-12-28: RUN/DEBUG of a /DEBUG-linked image copied from
  the host to a volume, an image's global symbol table read by its
  count of records, and RUN's warning of a table that can't be read,
  `%DEBUG-W-NOSYMTAB`; a subprocess's RUN honoring `/HOST`; and RUN's
  driver moved from S0 to a page of each process's own P1,
  `corevms.ImageDriverPage`.)

## A deviations round (Phase 211, done 2026-12-29)

`docs/DEVIATIONS.md` had grown to 4,864 lines and 140 entries, many of
them written before the phases that changed their subjects. Phase 211
read it against the code and removed what could be removed, in three
ways.

- **Cleanup.** Stale entries were marked resolved where they were
  written, each on a test's evidence, and five entries with every item
  resolved moved to DEVIATIONS-RESOLVED.md. Nothing was deleted.
- **Fixes with VMS's answer in hand.** An exception's handler gets the
  canonical PSL; DCL's OPEN, READ, WRITE, and CLOSE work on a mailbox;
  a Go utility's `/OUTPUT` reaches a printer; `COPY SYS$INPUT` reads a
  procedure's lines; a login's working set is raised to PQL_M's
  minimums; a second volume with a mounted label is refused; the NULs
  before a prompt are VMS's. The lexical functions were read against
  the DCL Dictionary.
- **Probes.** The author ran eleven at the simh VAX, in three sittings:
  MACRO fixtures (`testdata/mar211`), services (`svc211`), DCL
  (`dcl211`, `dcl211b`), files (`fil211`, `fil211b`, `fil211c`), the
  terminal's bytes (`tty211`), print jobs' pages (`prt211`, `prt211b`),
  and SET PASSWORD (`pwd211`). Each has an oracle that lists its known
  differences, each with its reason, and fails when a listed case comes
  to match (multitest's `probe211`). What they changed: three of
  MACRO's encodings, seven rules of the services, DISALLOW's refusal as
  `%DCL-W-CONFLICT` with its segment, DUMP's pages, COPY's
  `/ALLOCATION`, SET PASSWORD's statuses and its check of the
  username, the separation pages as VMS's symbiont prints them
  (`internal/symbiont`'s `TestSymbiontPrt211b`, 103 of 104 jobs byte
  for byte), and a directory file's blocks, split at three quarters
  when the last block fills (ods2 v0.1.48).

DEVIATIONS.md was restructured: its sections are by subject, and "Open
items", the first, lists what could be worked next, a line for each
with a link to its entry. At the end it has 136 entries in 5,897 lines:
longer, since each resolved item keeps its text and gains a mark.

Two things are kept that differ from VMS by choice: a password that
is a dictionary word with digits before or after it is refused
(SECURITY.md's S1-9; `pwd211`'s Q08), and a job trailer page on a short form leaves out the
job's number where VMS wrote it over the page's text (`prt211b`'s J08).
The Phase 163 probe's five volumes are kept as VMS judged them
(`testdata/ana163/volumes`), since a volume built today is laid out
otherwise.

Its doc,
[PHASE-211 - deviations round](PHASE-211%20-%20deviations%20round.md),
has the survey, the decisions, the review, the log, and, in "Where
things stand", what is unconfirmed still. The six items that it found
too large for a subtask are candidate phases below: Go commands on an
image's footing, key definitions, where a file goes, the node in
device names, process quotas charged, and a debugger round.

## Process quotas charged (Phase 212, 2026-12-29)

govax kept each process's quotas and reported them, and charged only
the locks, the paging file, and the subprocess count. Phase 212 charges
the rest, so that a program meets a limit where VMS's would: ASTLM,
BIOLM, DIOLM, BYTLM, FILLM, TQELM, JTQUOTA, and the CPU limit for
every process. The author asked for the accounting, not for VMS's
numbers to the byte, and answered the plan's six questions: quotas are
always enforced, the counts are derived, `$QIO` waits for a resource,
and what DCL holds is copied from captures.

- **Derived counts.** No counter is kept. A count is the limit less
  what is outstanding at that moment: the AST queue, the timer queue,
  the pending requests, the open files, the temporary mailboxes
  (`corevms/quotause.go`). A request that ends by any route gives its
  charge back by being gone, so nothing leaks: the random tests of
  Phases 209 and 210 check the counts after each program, and
  `TestQuotaRandom212` runs programs that use each resource up.
- **One check a quota.** `chargeAST`, `chargeTimer`, `chargeIO`,
  `chargeBytes`, and `chargeFile` (`corevms/quotacharge.go`), each
  service that asks one listed with its status in `quotaCharges`, held
  by `TestQuotaChargesRegistry`. RMS asks through its context
  (`rms.Context.FileQuota`).
- **The resource wait.** A `$QIO` past BIOLM or DIOLM waits in RWAST,
  one past the job's bytes in RWQUO, or is SS$_EXQUOTA with resource
  wait mode off.
- **What DCL holds** (`corevms/quotastanding.go`): an AST for each
  control key enabled at a terminal, an AST and a timer queue entry in
  a process with no terminal, 128 bytes while no image of the user's
  runs. SPAWN gives a subprocess its creator's ASTLM, BIOLM, and DIOLM,
  and a detached process whose creator lacks DETACH gets no more timer
  queue entries than the creator has left.
- **The CPU limit and the job table.** Any process but process 1 ends
  at its limit, and a login takes the account's `/CPUTIME`. A job's
  table has the job's JTQUOTA, shown by SHOW LOGICAL/FULL.
- **The probe**, `testdata/quo212`, 28 cases that the author ran at the
  simh VAX, gave VMS 7.1's amounts: a timer's and a wakeup's charges, a
  mailbox's bytes (its buffer quota and 208, rounded up to 64), a
  file's 192 bytes, the enabled control keys' ASTs. `TestQuo212Oracle`
  holds govax to its capture, with four cases listed. The Phase 174
  oracle's lines for BYTLM and the timer queue entries are VMS's now.

Where govax differs from VMS is in VAX-VMS-INTERNALS.md's section 7.23
(the design, and a table) and DEVIATIONS.md's Phase 212 entry: a
process in RWAST takes ASTs and can be deleted; a request that
completes inside its service holds nothing; an out-of-band AST, a
waiting SPAWN's 256 bytes, DCL's terminal read, and a RUN subprocess's
64 bytes aren't modelled; a Go utility's files aren't counted.

Its doc, [PHASE-212 - process quotas](PHASE-212%20-%20process%20quotas.md),
has the survey of every quota, the decisions, the log, the checklist
of the author's hands-on check, which passed 2026-12-30, and, in "Where
things stand", what is open.

## The JSON library (Phase 213, 2026-12-30)

The author asked for a JSON parse library for VMS, written in MACRO-32
and callable from PL/I, FORTRAN, and MACRO-32, with a guide and a
sample program in each language. Phase 213 is JSONRTL:
`SYS$SHARE:JSONRTL.EXE`, VAX code with no Go behind it, whose twelve
`JSON$` routines parse a text and return the parsed values one at a
time. It checks that a text is JSON by RFC 8259 and nothing else.

- **The interface**, refined from the request with the author's
  answers to nine questions: `JSON$PARSE`, `JSON$TYPE`, `JSON$INTEGER`,
  `JSON$STRING`, `JSON$BOOLEAN`, `JSON$ELEMENT`, and `JSON$MEMBER` as
  asked, and `JSON$FREE`, `JSON$COUNT`, `JSON$KEY`, `JSON$REAL`, and
  `JSON$PARSE_FILE` added. Every routine returns a condition value and
  never signals. Outputs are longwords, indexes start at 1, an optional
  argument is left out by a shorter list or a 0, and types 6 (null) and
  7 (real) join the request's five. The JSON facility has six
  conditions of its own, with messages.
- **The library** (`internal/jsonrtl/src`, six modules): a parser with
  no recursion, the open arrays and objects chained through the items;
  a VM zone for each document, fitted to the text, which `JSON$FREE`
  deletes; an item a block whose first longword proves it, so a wrong
  handle is `JSON$_INVITEM` and never an access violation; numbers kept
  as their text; `\uXXXX` as UTF-8; the last of two members with one
  key. `JSON$PARSE_FILE` reads a file of any length with RMS, a stream
  by blocks and other formats by records, and reports a syntax error by
  line and column.
- **The three languages.** `$JSONDEF` in the system macro library,
  FORSYSDEF (the constants and each routine an `INTEGER*4` function),
  and PLIGSYSDEF (the constants, and a module for each routine, a
  string result `CHARACTER(*) VARYING`).
- **The tests** hold the library to a model in Go over `encoding/json`
  that shares no code with it: a corpus of 252 texts written from the
  RFC (`testdata/json213`), `TestJSONRandom213` (random texts, valid
  and damaged; 60,000 ran clean), and hard cases worked by hand (bad
  handles, memory that ends where it started, exhausted memory, texts
  of 65,535 bytes, nesting 30,000 deep).
- **What ships.** `SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]`: the sources,
  BUILDJSONRTL.COM, which builds an image with the committed image's
  sections, README.TXT, and JSONDEMO in MACRO-32, Fortran, and PL/I,
  three programs that print one report of SAMPLE.JSON.
- **The guide**, `docs/JSON-LIBRARY.md`. Its programs are run from its
  own text by `TestGuideExamples`.

One defect of govax's was found and fixed: MACRO's look-ahead for an
index took the bracket of `#^A/[/` for one.

After the hands-on check, the author read the sample's JSON from a
terminal and from a mailbox at the simh VAX, which govax refused
(`RMS$_IOP`: the library asked for blocks of a device that has none).
The library reads a record-oriented device by records now, and govax's
`$OPEN` of a terminal by its name reports the device's characteristics
(multitest's `TestJSONTerminal213`). A probe, `testdata/rms213`, asked
VMS what its RMS does with such a device opened for blocks, and the
author ran it the same day. VMS's `$OPEN` stores the file attributes of
a terminal, a mailbox, and the null device (variable-length records),
and its `$READ` reads a terminal's line, ends at once on `NL:`, and
passes on the mailbox driver's refusal. govax's RMS does the same now
(`rms/deviceread.go`), held by multitest's `TestRMS213Oracle`.

Its doc, [PHASE-213 - JSON library](PHASE-213%20-%20JSON%20library.md),
has the survey, the decisions, the log, the checklist of the author's
hands-on check, which passed 2026-12-30 with the sources built and run
on the simh VAX, and, in "Where things stand", what is open.

## The Message utility (Phase 214, 2026-12-30)

The JSON library showed that govax had no way for a library to bring
messages of its own: the texts of JSONRTL and HFSRTL were Go tables
inside govax. Phase 214 gives govax the VMS mechanism, so that a
program or a shareable image that a user builds carries its messages
with it.

- **The probes.** No manual gives the layout of a message section, and
  the project is clean room. Two probes ran at the simh VAX:
  `testdata/msg214` brought back the object modules, images, listings,
  and ANALYZE reports that the VMS MESSAGE and LINK made from govax's
  own sources, and `testdata/msg214b` asked `$GETMSG`, `$PUTMSG`, DCL,
  and SET MESSAGE about them. `docs/planning/MESSAGE-FORMAT.md` is the
  specification that came out of those files.
- **The utility.** `internal/message` compiles a message source file
  (facilities, severities, messages with `$FAO` counts, literals,
  expressions) into an object module, with the listing and the
  diagnostics of VMS. `internal/message/section` reads and writes the
  section, the pointer, and the vector, byte for byte as VMS wrote
  them. The MESSAGE command, `govax message`, and `HELP MESSAGE` are
  its front ends.
- **LINK and the activator.** LINK gathers message sections behind a
  vector in the image, and `LINK/SHAREABLE` of a message module alone
  makes a message file. The image activator gives the sections of each
  image that it maps to the process.
- **The search.** One function, `findMessage`, serves `$GETMSG`,
  `$PUTMSG`, a signal's report, DCL's report of an image's final
  status, and `F$MESSAGE`: the images, then the process message file,
  then the system messages. A pointer (`MESSAGE/FILE_NAME`) leads to a
  message file in `SYS$MESSAGE`, read at the first message that the
  image itself does not have.
- **SET MESSAGE** names the process message file (`/DELETE` removes
  it) and selects the four fields of a message, for DCL, the commands,
  and the programs of the process.
- **The milestone.** The messages of JSONRTL and HFSRTL are
  `JSONMSG.MSG` and `HFSMSG.MSG`, compiled and linked into the
  libraries, with message files in `SYS$MESSAGE`. The messages of the
  FOR and PLI facilities followed (`FTNMSG.MSG` in FTNRTL.EXE,
  `PLIGMSG.MSG` in PLIGRTL.EXE). The Go tables are gone:
  `vmsdef/imagemessages.go` reads the compiled sections out of the
  images where Go code needs a text.
- **The tests.** Multitest's `TestMsg214Oracle` and `TestMsg214bOracle`
  hold govax to the two probes, running VMS's own images of the probe
  programs too. `TestMessageRandom214` compiles and links random
  sources into a main image, a shareable image, a pointer's file, and
  the process message file, and holds `$GETMSG` to a model of the
  search order. The readers are fuzzed.
- **Security**: SECURITY.md's Survey 9 (Appendix J), ten findings,
  three fixed. A process message file is passed by while an image
  installed with privileges runs. A message file is read up to 4,096
  blocks. The reader parses each section of a file once. A pointer's
  file is opened with the user's own access.

Its doc, [PHASE-214 - message utility](PHASE-214%20-%20message%20utility.md),
has the survey, the decisions, the log, the author's hands-on check
(passed 2026-12-30, with files that govax made used at the simh VAX),
and, in "Where things stand", what is open.
DEVIATIONS.md's Phase 214 entry lists what differs from VMS and what
is unconfirmed.

## Candidate phases

Ideas the author and Claude have discussed and judged worth a phase of
their own, not yet planned.

- **Go commands on an image's footing** (found 2026-12-28 by Phase
  211's reading of DEVIATIONS.md). On VMS, DIRECTORY, DELETE, DUMP,
  MACRO, LINK, and the rest are images, and three things follow that
  govax's Go commands don't do. User-mode logical names are run down
  when the image exits: a `DEFINE/USER_MODE SYS$OUTPUT` before MACRO is
  still defined at the next command in govax (`testdata/pg66`). The
  image's output follows a user-mode SYS$OUTPUT: of the Go utilities
  only DIFFERENCES does (`testdata/err113`, dif116's O09). And
  `$STATUS` after a success is the image's status, `%X10000001`, where
  govax leaves DCL's `%X00030001` (`testdata/sum117` for DELETE and
  DUMP, `testdata/run174` for SHOW PROCESS). A fourth came with
  Phase 211's files probe: an image has SYS$ERROR beside SYS$OUTPUT,
  and VMS's MACRO writes an error's line to one and its summary to the
  other (`testdata/fil211`'s M01 to M04, DEVIATIONS.md's [Phase 113]
  "A user-mode SYS$OUTPUT"), where a Go command has one output. What
  the phase must settle: one place in `dclshell` where a Go command begins and ends as
  an image does, which commands VMS runs as images (Phase 159's table,
  `dclOwnCommands`), each utility's success status from a probe, and
  the oracles that mask the three differences today.
- **Key definitions** (found 2026-12-29 by Phase 211's probe
  `testdata/dcl211b`). govax has no DEFINE/KEY, SHOW KEY, or
  DELETE/KEY: a terminal's keypad and function keys given command
  text, with states (/IF_STATE, /SET_STATE, /LOCK_STATE), /TERMINATE,
  /ECHO, and /ERASE, which the terminal's line editing must then
  recognize in a read of DCL's. The probe's K20, K25, and K99 have
  three of VMS 7.1's answers; a phase would probe the rest. With it
  could go the smaller gaps the same probe found, listed in
  DEVIATIONS.md's [Phase 211] entry: DUMP's radix and unit qualifiers,
  /ALLOCATED, and /PRINTER, and MOUNT's /EXTENSION and /WINDOWS.
- **Where a file goes** (found 2026-12-29 by Phase 211's probes
  `testdata/fil211b` and `testdata/fil211c`). On a volume that VMS 7.1
  and govax fill with the same commands, most files have the same
  blocks and the same file numbers, and three rules of VMS's file
  system make the rest differ. All three are the `ods2` module's to
  follow, and each needs something that ods2 doesn't have today.
  - *A request that needn't be contiguous* takes the volume's first
    free blocks, in pieces (fil211c's W03 and W04). ods2 gives every
    request the first free run that holds all of it, and govax's
    `/CONTIGUOUS` checks the result. ods2's `Extend` needs the kind
    of request (plain, contiguous best try, contiguous), and each of
    rms's twelve callers must say which it is; what VMS does for
    contiguous best try isn't probed.
  - *The extent cache.* VMS allocates from a cache of free extents, a
    tenth of the volume's free blocks, made up to whole clusters, and a
    contiguous request that fits no cached extent goes after the
    cache, which leaves a few free blocks behind it (fil211b's W01 and
    W02, to the block; fil211c's W05 and W06 are govax's already). The
    cache is state that a mounted volume keeps in memory. Not probed:
    the number of extents that the cache holds, what a deleted file's
    blocks do when the cache is full, and the index file's and a
    directory's growth.
  - *File numbers.* After files are deleted, VMS gives the next new
    files numbers that aren't the lowest free ones (fil211c's D12 to
    D41: the lowest four, then the numbers from 52 up, with 20 to 51
    unused through ten cases). ods2 gives the lowest. A cache of
    deleted files' numbers would explain it, and no probe has asked.
  What the phase must settle: a probe for each unknown above, the
  model in ods2 with its state on the mounted volume, what a dismount
  writes back, and the volumes in govax's own tests whose layouts
  change. What it gives: a volume that govax writes is VMS's block for
  block after the same commands, which the oracles `fil211bDifferences`
  and `fil211cDifferences` list as differing today.
- **The node in device names** (found 2026-12-28 by Phase 211). VMS
  writes a device with its node, `SIMVAX$DUA1:`, where govax writes
  `_DUA1:`: a `DISK$label` name's equivalence (DEVIATIONS.md's Phase 148
  and 191 entries; `testdata/dcl211`'s V cases, evened out in their oracle), JPI$_IMAGNAME (Phase 159, open), ACTIMAGE's IMGNAME
  (Phase 155), the operator log's name (Phase 150). Phase 188 gave the
  node its name, and F$DEVICE and DVI$_FULLDEVNAM already carry it. What it needs: RMS's name
  parsing accepting `node$ddcu:` as a device name, the places above
  writing it, and the oracles that even the two forms out rechecked.
- **Process quotas charged** (found 2026-12-28 by Phase 211).
  *(Done 2026-12-29 as Phase 212,
  [PHASE-212 - process quotas](PHASE-212%20-%20process%20quotas.md).)* ASTLM,
  TQELM, FILLM, BYTLM, BIOLM, and DIOLM are kept in each process and
  reported, and mostly not charged: eight of DEVIATIONS.md's Phase 26
  entries say "no quota", only the lock services charge ASTLM (Phase
  49), and SHOW PROCESS/QUOTAS shows a limit where VMS shows what is
  left (Phases 95 and 174). A process RUN gives PQL_M's minimums opens
  its file on govax where VMS's couldn't (`testdata/run174`'s QLOW, D28
  and T03; L01's TQ 7 of 8 and open files 14 of 16). What it needs:
  each quota charged and returned where the Internals book says, the
  services' `SS$_EXQUOTA` and resource wait, JPI$_BYTLM's 384 bytes
  explained (run174), and a probe of the counts a quiet process shows.
- **A debugger round** (found 2026-12-28 by Phase 211). The debugger's
  known differences from VMS's, each with VMS's log already in
  `testdata`: a break on an unhandled exception is taken in the
  condition dispatcher, not at the fault, so `.PC`, SHOW CALLS, and
  STEP there differ (DEVIATIONS.md's Phase 42, 73, and 175 entries);
  the rest of Phase 42's list (WHEN's `.LABEL`, CALL's `%REF`, `%DESCR`,
  and `%ADDR`, EXAMINE with two type qualifiers, `%LINE` with no code,
  SHOW CALLS in a handler, SET MODE NOLINE); the sequences VMS's
  debugger sends a VT100 at its start and EXIT (Phase 151's D01 to
  D03); and Ctrl/Y while a program runs under the debugger
  (`testdata/dcl211`'s D02 to D04, DEVIATIONS.md's Phase 149 entry):
  DCL's prompt in a session, where govax goes straight to `DBG>`, and
  EXIT there, which VMS's debugger takes as a forced exit of the
  program and survives (`%DEBUG-I-EXITSTATUS`).

- **Origin marks** (accepted as a candidate by the author 2026-12-28,
  from SECURITY.md's finding S6-2). The host lock asks where a process
  came from (`Job.remote`), and not who wrote what a local process
  runs: a login at the console runs the system's login procedure, the
  account's own, and the system's images with the host open, so a
  remote user who can change one of those files, or a logical name that
  finds one, reaches the host at the next console login. Six routes are
  probed (multitest's `TestSecurity6HostByLocalSession`). The key
  `vax.multiuser.unprivileged` closes them by keeping every account
  that could plant anything from remote logins, which ends remote
  administration. Origin marks would close them and keep it: what a
  remote job creates or changes carries the mark of its origin, and a
  process that runs a marked procedure or image, or follows a marked
  name, has the host closed while it does, as a remote process has.
  What the phase must settle:
  - where a file's mark lives so that it survives a restart and a
    remote user can't remove it (a reserved field or ACE in the file
    header, written by rms alone; what BACKUP, COPY, and RENAME do
    with it; a file a remote job only appends to);
  - logical names: a mark on a name in a shared table (the system's and
    a group's; the fifth probe's `DEFINE/GROUP SYS$SYLOGIN`), and
    whether a login should translate `SYS$SYLOGIN` from the system
    table's executive-mode names alone (what VMS's LOGINOUT does is
    unconfirmed: a probe case);
  - what "runs" means: a command procedure at any depth (`@`, a login
    procedure, a batch job's), an image and the shareable images it
    activates, a CLD or a help library a privileged command reads,
    STARTUP's site procedure at the next start;
  - how the closed host ends: when the marked procedure or image
    returns, never by anything it does;
  - the routes below the file system (`LOG_IO`, `PHY_IO`, `CMKRNL`,
    `PFNMAP`), which no mark on a file sees: the key, or a mark on the
    whole volume a remote job wrote blocks of;
  - the operator's side: SHOW or DIRECTORY/SECURITY showing the mark,
    and a privileged, local-only command that clears one after review.
  The probes are written: each of the six flips to "closed" with the
  key false.

- **DCL in supervisor mode** (proposed 2026-12-28 by Phase 209).
  *(Done as Phase 210, 2026-12-28.)* govax's subprocess CLI is Go reached from
  a stub that runs in user mode on the user stack, where VMS's DCL is
  supervisor-mode code on the supervisor stack. Phase 209's random test
  found four ways in which an image's damage to its own stack, PSL, or
  ASTs reached the CLI, and each has a repair of its own (rundown mends
  the stack's pages, the CLI keeps a copy of its frames, the PSL's
  flags are cleared, DCL's Ctrl/Y AST follows a supervisor-mode AST's
  rules in user mode). A stub that ran in supervisor mode on the
  supervisor stack would make the user stack the image's alone, created
  at activation and deleted at rundown as VMS does it, and the four
  repairs unnecessary. The cost is every service that DCL's commands
  call being called from supervisor mode, and the checks that read the
  caller's mode.

- **CHECKSUM** (found 2026-12-21, writing Phase 201's probe bck201,
  which wanted a file's checksum to show the files its save sets hold).
  VMS's CHECKSUM command computes a checksum of a file and leaves it in
  the symbol `CHECKSUM$CHECKSUM`; govax has no CHECKSUM. VMS 7.3-1's DCL
  Dictionary doesn't document it, but VSI's (the HTML DCL Dictionary
  A–M in the VMS documents, which the author approved as the reference
  for this phase on 2026-12-21) does: `/FILE` (the default, file type
  .DAT) an XOR "for all data, according to the record structure of the
  file", `/ALGORITHM=` XOR, CRC (AUTODIN II, all the file's bytes), MD5,
  SHA1, or SHA256, `/SHOW=DATA` writing the file's name and checksum,
  `/IMAGE` and `/OBJECT` (Alpha and IA-64 structures, not the VAX's),
  the value in unsigned decimal. VSI's describes VMS 8.x; what VMS 7.1
  VAX's has (probably /FILE's XOR and /IMAGE only) and exactly how the
  XOR goes (the bytes grouped by longword? a record of odd length
  padded? its length counted?) are a probe's: files of records of 1 to
  8 bytes, fixed and variable, text and binary, at the simh VAX. Its use
  in govax: one number to compare a file across govax and VMS in a
  probe, where DIFFERENCES works within one system only. (The tape's
  own protection from bit rot, BACKUP's block CRCs and XOR blocks, is
  Phase 201's.)

- **A line printer driver** (found 2026-12-21, during Phase 200, by the
  author's question about VAX-VMS-INTERNALS.md's 8.10). The printers
  `LPA0:` to `LPA7:` are devices (Phase 161), and a program reaches one
  through RMS: COPY, DCL's OPEN/WRITE, and `$CREATE` write to it as a
  record device (`corevms/recdevice.go`, `printdirect.go`), its records
  printed on the host when the file is closed. But `$QIO`'s driver
  table (`corevms/qio.go`'s `ioDrivers`) has no entry for the LP class,
  so a program's own `$QIO` to a printer is `SS$_ILLIOFUNC`, where VMS's
  LPDRIVER takes it. What it needs: the LP class's function table
  (`IO$_WRITEVBLK`, `IO$_WRITELBLK`, `IO$_WRITEPBLK` with their carriage
  control in P4 and the `IO$M_` modifiers, `IO$_SENSEMODE` and
  `IO$_SETMODE` over `$LPDEF`'s characteristics and the page length,
  `IO$_SETCHAR` with PHY_IO), folded by the printer's characteristics
  as the symbiont's direct writes are (upper case, tabs, width,
  `symbiont.Direct`); when what a channel wrote is printed on the host
  (its deassign, as a closed file's are now); the device's protection
  and the queue's allocation (`holdPrinters`, SHARE) asked at `$ASSIGN`
  and `$QIO` (Phase 192's `deviceAccess`); and the I/O counts (Phase
  162). A probe of VMS 7.1 on simh's LPT comes first: each function's
  status and IOSB, the modifiers' effect on what's printed, and a sense
  mode's characteristics, with the printed output held to simh's file.

- **Kits from elsewhere: SET FILE/ATTRIBUTE and BACKUP's gaps** (the
  author's request, 2026-12-20, from the BLISS-32 V4.7 kit on VSI's
  freeware site). The kit's save sets, BLS32047.A and .B, were
  downloaded and copied into a container as host files, which left them
  "Undefined, maximum 512 bytes" instead of fixed-length records of the
  save set's block size (32256). govax's BACKUP read them, but the simh
  VAX's BACKUP called them unreadable. Restoring them and saving them
  again with govax's BACKUP, which writes "Fixed length 32256 byte
  records", made save sets to try there (`[BLISS_DISTRO]REPACK.COM` on
  the author's `bliss.dsk`; the result on simh is still to be seen).
  What the work showed govax is missing:
  - **SET FILE/ATTRIBUTE=(keyword:value,...)**, as VMS 7.3-1's DCL
    Dictionary gives it (RFM, MRS, LRL, ORG, RAT, and the rest), the
    usual repair for a save set that came by FTP or HTTP:
    `SET FILE/ATTRIBUTE=(RFM:FIX,MRS:32256,LRL:32256) X.A`. It rewrites
    the record attributes in the file's header. rms has no call for
    that yet, so it may need new `ods2` API and a tagged release. Whether
    VMS 7.1 VAX has the qualifier (it came in 7.2, by recollection) is
    a probe case.
  - **BACKUP's /INTERCHANGE and /VERIFY**, which govax refuses
    (IVQUAL). /INTERCHANGE leaves out what another system might not
    take (ACLs, a file's placement); /VERIFY reads each file back and
    compares it after a save or restore. VMS kits were made with both.
  - **What VMS's BACKUP says of a save set with the wrong record
    attributes** (likely `%BACKUP-F-NOTSAVESET` or a block-size
    complaint), from a probe. govax's BACKUP reads such a file anyway,
    so the problem shows only on VMS. govax could say what VMS says, or
    read the file and warn that VMS won't, naming the SET FILE/ATTRIBUTE
    that repairs it.
  - **The command a save set records**: a continued line comes out as
    `.../GROUP_SIZE=10 /COMMENT=VAX BLISS-32 Binary Kit`, with a space
    where the continuation was and the quotes dropped. Check it against
    VMS's summary record.
  - **The save set's size**: govax's BLS32047_2.B is 1512 blocks for
    the 1256 blocks of files that VMS V6.0 wrote in 2331. Find out why,
    in case VMS lays out its blocks in a way that govax doesn't. *(Taken up as Phase 196, planned
  and done 2026-12-20; the size question answered by its survey: VMS
  packs less, and both layouts are valid.)*

- **Foreign mounts** (left by Phase 193, 2026-12-19, Answer 3). VMS 7.1
  mounts a disk with `MNT$M_FOREIGN` (MOUNT/FOREIGN), with or without a
  label, and the volume is then reached only by logical and physical
  block I/O, not RMS; govax refuses it with ILLOPT. What it needs: a
  mounted state with no `ods2` volume, `$QIO`'s block functions on it
  under the drive's L and P bits and LOG_IO and PHY_IO, `$GETDVI`'s and
  SHOW DEVICE's forms for it (Mounted foreign), DISMOUNT's, and the
  rules for FOREIGN's privilege (VOLPRO, or the volume's ownership, by
  the manual), from a probe of VMS 7.1. It would let a program such as
  BACKUP/IMAGE or a volume checker read a whole container. *(Partly
  done in Phase 202, subtask 9: the mounted state, `$GETDVI`'s and SHOW
  DEVICE's forms, DISMOUNT, and BACKUP/IMAGE's restore onto it; `$QIO`'s
  block functions on a foreign disk and FOREIGN's privilege rules
  remain.)*
- **`$INIT_VOL`** (left by Phase 193, 2026-12-19, Question 6). VMS puts
  INITIALIZE's work in a service, `SYS$INIT_VOL`, in INIT$SHR.EXE
  (`^X0`, with `$INIT_VOL_EXEC` and `$INIT_VOL_CLEANUP` beside it, its
  vector read from VMS's image in Phase 193's survey). As with MOUNT:
  the service over `dclcmd`'s INITIALIZE, its item list (`INIT$_`, from
  a probe), INITIALIZE made an image that calls it, and the same rules
  for a drive's protection, the containers, and VOLPRO.
- **SET VOLUME** (left by Phase 193, 2026-12-19; mnt193b's V01). VMS's
  SET VOLUME changes a mounted volume's home block: `/LABEL`,
  `/OWNER_UIC`, `/PROTECTION`, `/FILE_PROTECTION`, `/ACCESSED`,
  `/EXTENSION`, `/RETENTION`, `/USER_NAME`, `/DATA_CHECK`,
  `/[NO]HIGHWATER_MARKING`, `/ERASE_ON_DELETE`, and the rest, with VOLPRO
  or the volume's ownership. govax has no SET VOLUME (DEVIATIONS.md's
  Phase 148 entry). It needs new `ods2` API to rewrite a mounted
  volume's home block and its copy, so a tagged `ods2` release first. *(Taken up as Phase 194,
  planned and done 2026-12-19.)*

- **Security auditing** (left by Phase 192, 2026-12-18). Phase 192 gave
  SET and SHOW AUDIT, their settings kept in VMS$AUDIT_SERVER.DAT, and
  security alarms to the operators for devices (access, mailboxes made
  and deleted, volumes mounted and dismounted) and the listeners'
  break-ins. The rest of VMS's auditing: the audit journal
  (SECURITY.AUDIT$JOURNAL, which `/AUDIT`'s settings would fill; today
  SET AUDIT/AUDIT warns that none is written), ANALYZE/AUDIT to report
  it, and the other classes' events as alarms and audits: files'
  access, alarm and audit ACEs on files, logins, logouts and login
  failures, privileges, AUTHORIZE's changes, processes. A probe of VMS
  7.1's alarm texts for each event, and of the journal's reports, comes
  first; the journal's format would be govax's own.
- **Device security** (left by Phase 191, 2026-12-17; taken up as Phase
  192, planned 2026-12-17 and done 2026-12-18, but for audits, now
  "Security auditing" above). Phase 191 checks
  a disk drive's profile (owner, protection, ACL) at MOUNT and
  INITIALIZE, and SET and SHOW SECURITY reach it. The rest: ALLOCATE,
  `$ASSIGN`, and `$ALLOC` checking the device's profile; logical and
  physical I/O checked against its L and P bits as well as LOG_IO and
  PHY_IO; each device class's default profile (terminals, printers,
  mailboxes, tapes, NL:, template devices and their clones), from a
  probe of VMS 7.1; profiles kept across a boot, as VMS keeps them in
  VMS$OBJECTS.DAT; and security alarms and audits on device access.

- **A LOGOUT at OPA0 that leaves the system up** (the author's request,
  2026-12-15, at Phase 184's hands-on check; taken up as Phase 185,
  planned and done 2026-12-15). On VMS the operator logs
  out at the console as at any terminal, and the system stays up: OPA0:
  waits for Return and a login. govax's console session is the
  system's: cmd/govax checks its password before boot, and the system
  loop ends when its process goes, so its LOGOUT is refused, or, with
  `vax.console.logout.shutdown` true, shuts the system down (Phase
  184). What it needs: the login dialog (`internal/logindialog`) at the
  host terminal, a local source for break-in detection, a console
  session started in a running system and its histories and SET
  DEBUG's writer moved to it, the expired-password change at the
  console (Phase 153), the system loop ending only at a shutdown, and
  `--headless`'s and the tests' ways of ending a system rechecked. A
  probe of VMS 7.1's OPA0: after a LOGOUT (what it writes, what Return
  starts) comes first.
- **SYS$SYSTEM:SHUTDOWN.COM run by hand** (discussed 2026-12-14, at
  Phase 184's survey). VMS's operator may type `@SYS$SYSTEM:SHUTDOWN`
  and answer its questions (the minutes, the reason, spin down disks,
  the queues, reboot time); govax has SYSMAN's SHUTDOWN NODE, which
  asks none, and no SHUTDOWN.COM. A procedure of govax's own that asks
  VMS's questions (their text from a probe, DIGITAL's procedure never
  read) and calls the same countdown would let a VMS operator's habit
  work.

- **VMS's virtual terminals** (discussed 2026-12-14, at Phase 179's
  review). Today a dropped SSH connection, and from Phase 179 a closed
  browser tab, hangs up the line and deletes the user's process tree.
  VMS's answer is the virtual terminal: with TTY_DEFCHAR2's DISCONNECT
  set (and SET TERMINAL/DISCONNECT), a dropped line's process waits,
  disconnected, on a `VTAn:` device, for up to TTY_TIMEOUT seconds, and
  the user's next login is asked whether to connect to it again
  (LOGINOUT's "You have the following disconnected process" dialog);
  `DISCONNECT` at DCL leaves a session on purpose. For govax it would
  serve SSH and the web alike: a tab reloaded or a laptop's sleep would
  no longer lose an EDT session. What it needs: the VTA device class
  and its unit mapping onto a physical line, the dialog's bytes from a
  probe, SHOW USERS's and SHOW TERMINAL's forms for a disconnected
  process, and the timeout's deletion.
- **The RTLs as images in SYS$SHARE** (discussed 2026-12-09, at Phase
  159; taken up as Phase 175, planned and done 2026-12-13). LIBRTL, LIBRTL2, MTHRTL, LBRSHR, SECURESHR (and SECURESHRP), and
  HFSRTL have no files today: the activator resolves a program's
  references to them to stubs in a system-space page (`machine`'s
  `EnsureShims`), each an entry mask and a shim code. They would become
  linked shareable images, built by `go generate` like PLIGRTL, whose
  transfer vectors at VMS 7.3's offsets hold those same stubs, supplied
  in SYS$SHARE and built into govax for a run with no system volume.
  What it buys: one kind of shareable image (LINK, LIB$FIND_IMAGE_SYMBOL,
  and the activator lose their emulated branch for these libraries);
  STARTUP.COM installs them as VMS's startup does, so Phase 159's
  "emulated images count as installed" exception goes; the libraries
  mapped in P0, as VMS maps them, so addresses, SHOW IMAGE, and
  traceback look like VMS's; and DIRECTORY, ANALYZE/IMAGE, and INSTALL
  LIST see them. What it costs: P0 addresses shift after the libraries
  (oracle tests and debugger logs to recheck, the main risk); GSMATCH
  must equal VMS 7.3's (a probe: ANALYZE/IMAGE on the simh VAX); shim
  codes must stay append-only, as HFSRTL's are. DECC$SHR's kernel
  routines, the libraries govax only stands for (BASRTL, COBRTL, ...),
  and the legacy and BASED placements (`placeEmulated`) stay as they
  are. To start with a measurement: how many tests shift when LIBRTL
  moves to P0, and where VMS 7.1 maps it.
- **Terminal scripts as a probe driver** (discussed 2026-12-13, at Phase
  175). Phase 165's `govax script --command` can drive simh, but long
  line-mode probes still use `testdata/tt143/ttprobe.py`
  (VAX-VMS-INTERNALS.md's 12.4 compares them). To close the gap: a
  statement that hands the keyboard to the user at a failed wait and
  goes on after Ctrl/\ (ttprobe's way out); starting at a named case,
  so a long probe can resume where it stopped; ending without the
  hang-up that leaves simh at `sim>`, or with the hang-up made
  optional; and a capture format the oracles read directly, so a
  probe's `.raw` and a script's capture are one kind of file. With
  those, one tool drives both govax and VMS, and a probe written for
  one runs on the other. *(Taken up as Phases 176 to 178, planned 2026-12-13;
  Phase 176's doc. Phase 176 done 2026-12-13.)*
