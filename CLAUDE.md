# CLAUDE.md

This file provides guidance to Claude Code when working in this repository.

## Project overview

`govax` is a from-scratch Go rewrite (not a cross-compile) of `eVAX`, a C emulator for
a DEC VAX/VMS system. The goal is a careful evaluation of the C implementation followed
by rewriting it in idiomatic Go, with a comprehensive unit test suite the C version
never had.

The `docs/` tree (since 2026-11-11): `docs/` itself holds what a user or a
developer learning govax reads (MANUAL.md, FORTRAN.md, VAX-VMS-INTERNALS.md,
FORTRAN-INTERNALS.md, PLI.md, PLI-INTERNALS.md, DEVIATIONS.md, PERFORMANCE.md, DEBUG-RECORDS.md,
MODE-STACKS.md, DISK-DEVICES.md, RMS-MACROS.md); `docs/planning/` holds
the project's planning record: PLAN.md, every phase doc, and
DEVIATIONS-RESOLVED.md. New phase docs go in `docs/planning/`; a doc in
`docs/` names one as `planning/PHASE-nn - topic.md` (or
`docs/planning/...` from the repository root).

- `docs/planning/PLAN.md` — high-level plan, locked-in architecture decisions, and the phase
  index.
- `docs/planning/PHASE-00.md` … `PHASE-52.md` — one doc per phase: goal, C-source file
  mapping, deliverables, open questions, and a dated progress log (all
  done through 52, but for Phase 42's Part B, the debugger's further
  features, in progress; 40 follows 38 directly: there is no Phase
  39). Phases 43–48 are the multiprocessing program (subprocesses, a
  scheduler, interprocess mailboxes and shared memory, RMS file sharing
  and the lock manager, LIB$SPAWN; done 2026-10-08; PLAN.md summarizes
  it), and Phase 49 the work it left for later (done 2026-10-09);
  `PHASE-43.md`'s Part A describes the whole program. Phase 50 (done
  2026-10-12) made the console a DCL command interpreter: command
  procedures and command levels, symbol substitution, expressions,
  `$STATUS`/ON, labels and GOTO, IF blocks, GOSUB, CALL, the lexical
  functions, SET VERIFY, SYS$INPUT from a procedure (DECK/EOD), DCL's
  file I/O (OPEN, CLOSE, READ, WRITE, INQUIRE), STOP and Ctrl/Y, the
  console's whole DCL in subprocesses, and the other processes running
  between DCL commands and during WAIT. Phase 51 (done 2026-10-12) is
  what it left for later: round 6 of the DCL probe, SPAWN from a
  subprocess, Ctrl/Y in a subprocess's procedures, the other processes
  running while the prompt waits for a line, and the known differences
  from VMS (missing files' messages, F$CONTEXT, F$DEVICE,
  F$FILE_ATTRIBUTES, F$IDENTIFIER, STOP/IMAGE and /[NO]EXIT, DELETE's and
  DIRECTORY's layouts, DUMP). Phase 52 (done 2026-10-12, paused
  Phase 51) split `internal/console` into `internal/machine`,
  `internal/dclshell`, `internal/dclcmd`, `internal/dcl`, and
  `internal/help`, leaving `internal/console` the front end; its doc
  has the table of where each old `internal/console` file went.
  Phases 53–61 (planned 2026-10-12) are the LIB$ program: `PHASE-53`'s
  Part A sorts every LIBRTL routine into them (from the VMS 5.0 LIB$
  manual, `~/Documents/Technical Doc/VMS/rtl-library-lib-manual.txt`,
  an OCR with errors, beside its PDF), Part B is the groundwork they
  share, and Part C its own group, the instruction routines (done
  2026-10-12, checked against VMS by `testdata/lib53`). Phase 54 (done
  2026-10-12) is strings, descriptors, and conversion, with JSB entry
  points, the `LIB$AB_` tables, and LIBRTL2's CVT_DX_DX, checked
  against VMS by `testdata/lib54` (2026-10-13). Phase 55 (done
  2026-10-13) is the service jackets, the item routines, event flag and
  LUN pools, timers, LIB$WAIT and its neighbors, and the 7.x
  protection-text routines, checked against VMS 7.1 by `testdata/lib55`.
  Phase 56 (done 2026-10-13) is date and time: arithmetic, conversion,
  DATE_TIME/DAY/DAY_OF_WEEK, and the formatting routines (contexts,
  FORMAT_DATE_TIME, CONVERT_DATE_STRING) with LNM$DT_FORMAT_TABLE and
  the system's LIB$DT_FORMAT/LIB$DT_INPUT_FORMAT built in, checked
  against VMS 7.1 by `testdata/lib56`.
  Phase 57 (done 2026-10-13) is the CLI routines: `corevms.CLI`
  (`Environment.CLI`, nil without a CLI) is a process's DCL as the LIB$
  routines reach it, `dclshell/libcli.go` its implementation on each
  process's own Shell; the symbol routines are done (subtask 2), and
  SET_LOGICAL and DELETE_LOGICAL (subtask 3, `$CRELNM`'s and
  `$DELLNM`'s code at supervisor mode, `librtl/logical.go`), and
  GET_COMMAND (subtask 4, GET_INPUT's code reading SYS$COMMAND,
  `librtl/input.go`), and GET_COMMON and PUT_COMMON (subtask 5,
  `librtl/common.go`, the area kept in Go as
  `corevms.Environment.Common`, not at SYS$GL_COMMON), and DO_COMMAND
  and RUN_PROGRAM (subtask 6, `librtl/chain.go`: `CLI.Chain`, then a
  tail call of `$EXIT`, `Environment.ExitFromShim`; DCL runs the text
  after the line that ran the image, `dclshell/dclchain.go`), and
  DISABLE_CTRL and ENABLE_CTRL (subtask 7, `CLI.ControlKeys`: SET
  CONTROL's settings are each process's `Shell.control`, and
  `ControlYEnabled` answers for the process the terminal is attached
  to, from an atomic copy `noteControlKeys` keeps), and PAUSE (subtask 8,
  `CLI.Pause`, `dclshell/dclpause.go`: the Ctrl/Y level at any command
  level, read by `readControlYLevel`; in a subprocess, a tail call of
  the CLI stub's Ctrl/Y routine), and ATTACH (subtask 9,
  `corevms/attach.go`: the job's terminal holder, `Job.terminal`, which
  `Attached` returns; `AttachTerminal`/`AwaitAttach`; LIB$ATTACH and
  DCL's ATTACH, `dclshell/attachcmd.go`), and the probe (subtask 10,
  `testdata/lib57`, checked against VMS 7.1; subtask 11 changed govax
  to its answers).
  Phase 58 (done 2026-10-14; Phase 53's Decision 9 is its callback
  convention) is callbacks and the file routines: subtask 1
  is the survey, subtask 2 the callback mechanism
  (`corevms/callback.go`: a routine registered with
  `ShimTable.RegisterCallback` runs on a goroutine of its own, and
  `Environment.Callback` calls a VAX procedure and returns its R0;
  the XFC its RET lands on finds the routine by the stub's FP and SP),
  subtask 3 FIND_FILE and FIND_FILE_END (`librtl/findfile.go`: a heap
  block holding a FAB and NAMs, run through `$PARSE`/`$SEARCH`),
  subtask 4 FILE_SCAN and FILE_SCAN_END (`librtl/filescan.go`, the
  first routine in `librtl`'s `callsBack` set, which `Register`
  installs with `RegisterCallback`), subtask 5 DELETE_FILE
  (`librtl/deletefile.go`: the search block and a FAB of the file's own
  below SP, the confirm, success, and error routines; the search it
  shares with RENAME_FILE is `librtl/filewalk.go`'s `fileWalk`),
  subtask 6 RENAME_FILE (`librtl/renamefile.go`: each file's new name
  and the rename through `rms.Session.RenameTarget`/`RenameFile`, DCL
  RENAME's own code), subtask 7 FID_TO_NAME (`librtl/fidtoname.go`:
  the back-link walk is `rms.MountTable.ACPFileSpec`, reached through
  `corevms.Environment.FileSpecByID`) and TRIM_FILESPEC
  (`librtl/trimfilespec.go`, the name split in Go, `splitFileSpec`),
  subtask 8 the probe (`testdata/lib58`, checked against VMS 7.1, which
  settled the routines' open choices and some of RMS's; the progress
  log lists them).
  Phase 59 (done 2026-10-14) is the memory manager: subtask 2 the
  heap's foundation (`internal/vmheap`, below), 3 to 9 the routines
  (pages, zones and their algorithms, the system zones, user zones and
  page routines, statistics, the VM_MALLOC family, LIBRTL2's
  FIND/SHOW/VERIFY_VM_ZONE), 10 the probe (`testdata/lib59`, checked
  against VMS 7.1, which settled the heap's layout, statuses, report,
  and counting), 11 the close-out.
  Phases 62–67 (planned 2026-10-15, the plan reviewed and accepted by
  the author; done 2026-10-19) are the paging program, VMS's paging behind a
  `vax.sysgen.paging.enable` setting (off by default, when govax behaves
  as before): `PHASE-62`'s Part A is the survey of govax's memory
  management and VMS's, Part B the accepted decisions (with "The
  review", the author's answers), Part C the phases. 62 (done
  2026-10-15) is the groundwork (the `vax.sysgen.*` settings, named for
  SYSGEN's parameters, and VMINIT `/[NO]PAGING`; the `internal/paging`
  package's PFN database and lists, kept in Go; the transition and page
  file PTE forms; `vm`'s frame allocator; corevms claiming every frame
  with its owner and backing store, `corevms/frames.go`; SHOW MEMORY's
  frame counts and SHOW PAGE's PTE forms; nothing evicted yet); 63
  (done 2026-10-16) working sets and soft faults (each process's
  working set list, replacement into transition, soft faults off the
  free and modified lists, `$ADJWSL` on the real list and the reset at
  image exit, deleting pages in transition, `$PURGWS` and the real
  locks, the modified page writer for private file sections, the
  reclaimer, faults by kind and PPGCNT/GPGCNT/WSPEAK, DCL's SET and
  SHOW WORKING_SET, image rundown deleting P0; checked against VMS 7.1
  by `testdata/pg63`);
  64 (done 2026-10-18) the page file and modified page writer (the
  page file, `vax.sysgen.paging.file`, a volume or host file installed
  at startup unless `vax.sysgen.paging.defer`, with its block map; the
  writer's clusters to the page file and section files, woken at
  MPW_HILIMIT and writing down a cluster below it, as VMS 7.1's did;
  the page file PTE's hard fault; blocks given back at deletion;
  PGFLQUOTA charged at creation, SS$_EXQUOTA, refunds at deletion and
  image exit, which now deletes the image's P1 pages too; DISMOUNT of
  the page file's volume; SHOW MEMORY's page file section and
  /FILES[/FULL], `$GETSYI`'s and `$GETJPI`'s page file items, and the
  paging statistics in `--stats`; checked against VMS 7.1 by
  `testdata/pg64`); 65 (done 2026-10-18) sections under the pager
  (private copy-on-reference pages backed by the page file and charged
  at mapping; global pages valid with a share count, in transition on
  the lists, or out, with soft faults through the GPTX and the writer
  writing global frames; page-file global sections as global
  demand-zero pages; the GBLSECTIONS, GBLPAGES, and GBLPAGFIL limits;
  `$UPDSEC` by UPDFLG; deleted page-file and CRF sections pending until
  the next creation or image rundown; read clustering by the section's
  pfc or PFCDEFAULT; checked against VMS 7.1 by `testdata/pg65`); 66
  (done 2026-10-19) image activation by mapping (with paging on, RUN,
  `$CREPRC`'s and a subprocess's activation, and shareable images map
  each private ISD as an image section of the held image file and each
  DZRO ISD as demand-zero pages, the header decoded in Go and never
  written to P0; `setImageProtection` over every PTE form and the
  change-protection list, in both modes; image reset is `DeleteP0`'s;
  JPI$_IMAGNAME; checked against VMS 7.1 by `testdata/pg66`, which
  also found that PROBE reads the PTE's protection and never pages in,
  `vm.Memory.ProbeAccess`); 67 (done 2026-10-19) the address space and
  page tables under paging (created space: P0LR and P1LR describe the
  pages that exist, the creating services lengthen the regions and
  `$DELTVA`/`$CNTREG` shorten them, FREP0VA, FREP1VA, FREPTECNT,
  VIRTPEAK; ACCVIO's reason mask the architecture's in both modes; the
  user stack created at activation from the image's STACK= and expanded
  by a user-mode access below P1, deleted at rundown; one table area per
  process, `vax.sysgen.virtualpagecnt` entries, backed on demand; the S0
  pool backed only while allocated; PGFLQUOTA charged at creation only;
  the console's DEPOSIT and ASM creating process 1's P0 pages; VMINIT
  mapping only its own layout, with paging defaults P0 19456, P1 5120,
  S0 16384, and /P1 at least 4116, P1TOOSMALL; a P1 creation the area
  can't hold making no pages, P0's made page by page; an exception with
  no user stack to report it ending the image; checked against VMS 7.1
  by `testdata/pg67`). Paging is synchronous, with no
  PFW, COLPG, or FPG waits.
  Phase 68 (done 2026-10-20) is shareable images: MACRO's `.TRANSFER`,
  every VAX LINK option (`internal/link/options.go`; SYS$INPUT/OPTIONS),
  clusters, `LINK/SHAREABLE` (the GST, GSMATCH, its fixups, based
  images), `/SYMBOL_TABLE`, `/FULL` maps, ANALYZE/IMAGE of them, linking
  against govax-made images, shareable image libraries
  (LIBRARY/SHARE, LNK$LIBRARY, `/USERLIBRARY`), and RUN's activation:
  the locator (`rms.ImageLocator`, `machine.ImageLocator`: govax's own
  images unless a logical name of the image's name is defined, then
  `SYS$SHARE:.EXE` by RMS's parse, then the host), ACTIMAGE/IMAGEFNF
  for a missing image, the GSMATCH check (SHRIDMISMAT), placement and
  each image's fixups (`machine/activate.go`), NOTFR for a shareable
  image run; checked against VMS 7.1 by `testdata/link68`, and VMS ran
  govax's images in its second round.
  Phase 69 (done 2026-10-20) is BACKUP save sets: `internal/backup`
  reads and writes VMS V7.1's format (blocks, CRCs, XOR groups,
  attributes), and DCL's BACKUP (`internal/dclcmd/backup*.go`) lists,
  restores (with every saved attribute, by VMS's output-directory and
  existing-file rules), compares, and saves, a save set on a volume or
  the host; checked against VMS 7.1 by `testdata/backup69`, and VMS
  read govax's save sets in its second round.
  Phase 70 (done 2026-10-21) is traceback: an unhandled W, E, or F
  condition in an image linked with traceback gets the traceback
  facility's symbolic stack dump, from a handler in the image startup's
  frame (EXE$TRACEBACK, `corevms/traceback.go`), and a hardware
  exception's condition that ends the image gets EXE$EXCMSG's
  "improperly handled condition" dump in the catch-all
  (`corevms/excmsg.go`); the search's order and multiply active signals
  are the Internals book's, the messages and dumps go where `$PUTMSG`'s
  do (`corevms/msgout.go`), integer overflow and divide by zero trap
  (`cpu/inttrap.go`), and an AST routine returns through EXE$ASTRET in
  S0; checked against VMS 7.1 by `testdata/tb70`.
  Phase 71 (done 2026-10-21) is
  process-permanent files: the ESC/IFI equivalence strings
  (`lnm/ppf.go`), one RMS table of files that outlive images
  (`rms/ppf.go`), and indirect access (`rms/ppfaccess.go`; the *Guide to
  OpenVMS File Applications*, 6.6), in place of RMS's TTA0: case,
  `corevms/outfile.go`, and DCL's name walk; checked against VMS 7.1 by
  `testdata/ppf71`. Process startup opens the terminal's four
  (`corevms/ppfstart.go`), and DCL a procedure and its `/OUTPUT` file
  (`dclshell/dclppf.go`), with supervisor-mode SYS$INPUT and SYS$OUTPUT;
  DCL's OPEN makes each file an entry its name's string names, so
  READ, WRITE, CLOSE, and an image's indirect `$OPEN` share one stream
  (`dclshell/dclfile.go`, `Shell.dclFiles` by entry); a created process's
  terminal, mailbox, NL:, or file is an entry of its own
  (`openStartupEntry`), and `outfile.go` is left with an image's own
  SYS$OUTPUT file under a name its DCL defined for it alone, an open file
  closed at rundown. `TestPPF71Oracle` and `TestPPF71Terminal` hold the
  probe's logs to VMS's (`internal/console/ppf71oracle_test.go`).
  Phase 72 (done 2026-10-24) is legacy images: images
  linked by VMS V1's linker (format 02.01, DUNGEON.EXE), whose header
  blocks are shorter (`vmsimage`'s `layouts` by minor id,
  `Image.Legacy`), whose first transfer address is a stub jumping to
  SYS$IMGSTA in the old S0 system service vector (`ICB.LegacyStartup`),
  and which map VMSRTL through global section ISDs; subtasks 1 (the
  header and RUN/DEBUG), 2 (the probe, `testdata/legacy72`, two rounds
  on VMS 7.1), 3 (the old S0 vector, `machine/legacyvector.go`;
  VMINIT's layout now starts past it, SBR ^XC00), and 4 (a V1 global
  section ISD's image mapped at its first ISD, `machine/legacyshare.go`;
  a run-time library's routine govax lacks resolves to a stub that
  signals NOTIMPL with the library and offset, `machine/unresolved.go`),
  and 5 (FORRTL's I/O: RMS's keyed reads of fixed-length sequential
  files, `rms/keyed.go`; the terminal's input entry writable; FORTRAN
  carriage control at the terminal, `rms/ftncc.go`; OTS$'s integer
  conversions, `librtl/otscvt.go`; SET DEBUG RMS, `rms/trace.go`),
  and 6 (OTS$'s floating conversions, moves, and dynamic strings,
  `librtl/otsfloat.go` and `otsstring.go`, and the undocumented
  `OTS$$CVT_x_T_R8` FORRTL's floating edit descriptors use,
  `librtl/otscvtfor.go`, written from `testdata/ots72/ots72t.mar`, a
  VMS-only trace-trap study of FORRTL's calls; `TestOTS72Oracle` holds
  `ots72.mar` to VMS 7.1's run), and 7 (the debugger on FORTRAN
  images: the radix by language, decimal instructions,
  `disasm.Options.Decimal`; EXAMINE/INSTRUCTION going on,
  `machine.DisassembleRange`; SHOW MODULE's language column;
  `SHARE$image+offset` names; govax names addresses from every
  module, not only set ones, by the author's choice) are done, as is 8,
  the close-out; the phase doc's "Where things stand" lists what it left
  for later.
  Phase 73 (done 2026-10-25) is the trace trap: PSL<T> and <TP> by
  the architecture's rules, SS$_TBIT signaled to the program's
  handlers so a program can trace itself, and the debugger beside a
  traced program as VMS 7.1's is, checked by `testdata/trace73`;
  subtask 5 is `DBG$INPUT` and the debugger's SET LOG and SET OUTPUT,
  6 `testdata/ots72`'s `ots72t.mar` traced into VMS's FORRTL
  (`TestOTS72TOracle`, which finds FORRTL.EXE on a local volume in
  `testdata/disks` or skips), and 7 the close-out (the manual's section
  8, example 6, and section 12's "A program that traces itself";
  DEVIATIONS.md's entry for the traces of services and LIBRTL routines).
  Phases 74–86 (planned 2026-10-29, the plan reviewed and accepted by
  the author the same day; `PHASE-74`'s "The review") are the
  FORTRAN program: `PHASE-74 - FORTRAN plan.md`'s Part A is the survey,
  Part B the decisions, Part C the phases. A `FORTRAN` command compiles
  VAX FORTRAN V5.0 (FORTRAN-77 plus DEC's extensions; the 1988 *VAX
  FORTRAN Language Reference Manual*, OCR text
  `~/Documents/Technical Doc/VMS/vax-fortran-lrm-1988.txt`) into an
  annotated MACRO-32 file that MACRO and LINK turn into an image.
  Fidelity is to the language and its documented run-time behavior, not
  to VAX FORTRAN's object code. The compiler is `internal/fortran`
  (a package per pass, written to teach), its run-time library FTNRTL.EXE
  is MACRO we write (`internal/ftnrtl`, built by govax's own MACRO and
  LINK), and MTHRTL is emulated in Go as general RTL support
  (`internal/mthrtl`, by the author's direction, usable outside FORTRAN).
  Bugs and gaps found in MACRO, LINK, RMS, and `ods2` along the way are
  in scope; RMS indexed files are deferred to a later program.
  Each later phase has a planning doc. Phase 74 (done 2026-10-29) is
  the groundwork: the plan, the FORTRAN command (`/MACRO`, `/NOMACRO`,
  `/EXTEND_SOURCE`, `/D_LINES`, `/CONTINUATIONS=n`; `govax fortran`),
  the compiler's driver, messages, and first pass (source forms and
  INCLUDE), and FTNRTL's pipeline (built into govax, found by RUN and
  LINK); Phase 75 (done 2026-10-30) is first light, every pass for a
  small subset: the lexer, the AST and parser, semantic analysis, the
  IR and lowering, the code generator, FTNRTL's list-directed output,
  and the end-to-end harness (`testdata/fortran`); FORTRAN-INTERNALS.md
  follows one program through every pass.
  Phase 76 (done 2026-10-30) is the whole front end: every statement
  parsed, declarations and storage; its Part A (subtask 1, 2026-10-30)
  is the survey, with a table of every statement and its phase, and
  subtask 2 (2026-10-30) the parser's remaining statements, and
  subtask 3 (2026-10-30) types, IMPLICIT, statement order, and
  statement functions recognized, and subtask 4 (2026-10-30) PARAMETER
  and constant expressions in every type (`sema/constant.go`,
  `constfuncs.go`, `parameter.go`), and subtask 5 (2026-10-30) arrays:
  bounds of every kind, adjustable arrays declared and checked, and
  element numbers (`sema/arrays.go`), and subtask 6 (2026-10-30) COMMON
  and EQUIVALENCE: layouts and their errors (`sema/common.go`,
  `equivalence.go`), each block one psect per module with units' names
  assigned from its base (`codegen`'s `writeCommons`), and subtask 7
  (2026-10-30) DATA, initial values in type statements, SAVE, EXTERNAL,
  INTRINSIC, and BLOCK DATA: each value an `Initial`, its bytes in the
  image (`sema/data.go`, `attributes.go`; `codegen`'s `writeInitials`), and
  BLOCK DATA a unit with no code, its name a global symbol, and subtask
  8 (2026-10-30) programs end to end, `testdata/fortran/modules` several
  files linked in several orders, and subtask 9 (2026-10-30) the
  close-out, FORTRAN-INTERNALS.md's section 8 on declarations and storage.
  Phase 77 (done 2026-10-30) is MTHRTL: subtask 1 (2026-10-30) is the survey
  in its phase doc, and VMS 7.1's MTHRTL.EXE symbol table in `vmsdef`
  (404 names, the `OTS$` powers among them), so LINK finds them; subtask 2
  (2026-10-30) is `internal/mthrtl`, a stub for each of the 402 entries,
  each signaling NOTIMPL with its name until its routine exists; subtask 3
  (2026-10-30) is its `math/big` engine, with square root, exponentials,
  and logarithms in all four formats, CALL and JSB; subtask 4 (2026-10-30)
  is the trigonometric functions and their inverses, radians and degrees,
  with SINCOS's two results; subtask 5 (2026-10-30) is the hyperbolic
  functions and ATAN2; subtask 6 (2026-10-30) is the manual's Table 1-1:
  absolute value, positive difference, sign, floor, truncation, nearest
  integer, remainder, maximum and minimum, conversions, and bit functions;
  subtask 7 (2026-10-30) is the complex functions and parts; subtask 8
  (2026-10-30) is the `OTS$` powers, complex multiplication and division,
  and FORTRAN's folding made to use the same code; subtask 9 (2026-10-30)
  is `MTH$RANDOM`, with `vax.runtime.random`, and an audit of each manual
  page's conditions; subtask 10 (2026-10-30) is the probe, `testdata/mth77`, and VMS
  7.1's answers, with all but the internal `MTH$$REDUCE_` of the JSB entries no
  manual gives; subtask 11 (2026-10-30) the close-out, MANUAL.md's Appendix B.
  Phase 78 (done 2026-10-31) is every expression in every type; subtask 1 (2026-10-30)
  is the survey, its doc's Part A, accepted by the author, and subtask 2
  (2026-10-30) every length of INTEGER and LOGICAL, with `/[NO]I4`, and
  subtask 3 (2026-10-30) REAL\*8 in D and G (`/[NO]G_FLOATING`, a unit's
  format, `sema`'s `analyzer.format`) and REAL\*16: the IR's `Double`,
  `GFloat`, `HFloat`, registers R0–R11 in runs of a value's width, and
  FTNRTL's G editing at every width, and subtask 4 (2026-10-30)
  COMPLEX\*8 and COMPLEX\*16: each expression split into its parts'
  trees in lowering (`ir/lowercomplex.go`), the whole value an IR `Quad`
  or `Octa` that only moves, F products in line (folded by
  `vaxfloat.ComplexMulSteps`), D and G products and every quotient by
  the OTS$ routines with the parts by value, and FTNRTL's complex
  output, and subtask 5 (2026-10-30) CHARACTER values: substrings
  (`sema.Substring`), assignment and comparison of any lengths, each value
  an IR `Text` (a Byte place and a length), assigned by `CharMove` and
  compared by `CharCmp`, which stands only where no register is held
  (a branch's condition, an Assign's whole value; `ir`'s `cond`), written
  as MOVC3/MOVC5 and CMPC3/CMPC5 with the unsigned branches
  (`codegen/chars.go`), and subtask 6 (2026-10-30) CHARACTER arguments
  and concatenation (`ir/lowerchars.go`): every character argument by
  descriptor (a whole array's class A), a CHARACTER dummy's text reached
  through its descriptor (`ir.Mem.Ptr`, an address computed at run time;
  `ArgPointer`, the argument list's longword; codegen's deferred `@4(R0)`,
  `direct`), a passed-length one's length MOVZWL (`Zext`), and passed on
  with its own descriptor; `sema.Concat`'s parts moved into a static
  `TextCell` as long as the value can be, or a class D dynamic string from
  LIB$SGET1_DD, freed at the statement's end (`lowerer.after`, `flush`),
  and subtask 7 (2026-10-30) exponentiation: `sema`'s `powerTypes` gives
  a `**`'s operands the types of the OTS$ routine that computes it, and
  `ir/lowerpower.go` calls it by value or, for an INTEGER or REAL base
  and a constant exponent from 1 to 8, multiplies it out in
  `vaxfloat.PowerBySquaring`'s order; a COMPLEX power is always called, and
  subtask 8 (2026-10-31) the intrinsic functions written in line: Table
  D-3 as a table (`sema/intrinsics.go`, a row per line), a reference's row
  selected by its arguments' type and footnote 10's default integer
  (`sema/intrinsicref.go`), becoming a conversion, an operator, a constant,
  or an `IntrinsicRef`; lowered by `ir/lowerintrinsic.go` (the choosing
  functions through blocks before the statement, `divert`; the IR's `Round`,
  `Ash`, `Low`, `Field` (EXTZV), and `CharIndex` (MATCHC)); ISHFTC by
  FTNRTL's `FTN$IISHFTC`/`FTN$JISHFTC` (`ftn_intrinsics.mar`, GSMATCH 1,5);
  MTHRTL's functions stay NOTIMPL until subtask 9, and subtask 9
  (2026-10-31) calls them: a row of `MTH` is an `IntrinsicRef` of
  `CallOp` with its `Routine` (`sema/routines.go`'s `routineName`, the
  specific name with the format's letter, `MTH$GSQRT`, `MTH$HSQRT`, or
  FTN$ for `ftnRoutines`), arguments by reference and a REAL\*16 or
  COMPLEX\*16 value through a hidden first argument (`ir`'s
  `callIntrinsic`); ISHFT by a count that isn't constant is MTH$JISHFT; an
  INTRINSIC name as an argument is a `Procedure` (`passedForm`, a generic
  name's specific row of the default types; SIZEOF NOTPASSABLE), the IR's
  `Arg.Routine`, `PUSHAB G^routine`; FTNRTL has a routine for each of the
  26 names MTHRTL lacks (`sema.FTNRoutines`; GSMATCH 1,6);
  `testdata/fortran/mathfns` and `mathfnsg`, and the console's
  `TestFortranPassedIntrinsics` (a MACRO routine calling what it's given),
  and subtask 10 (2026-10-31) the programs end to end
  (`testdata/fortran/mixed`, `mixedg`, `text`, `numeric`), and subtask 11
  (2026-10-31) the close-out, FORTRAN-INTERNALS.md's section 11 on every
  type and its instructions.
  Phase 79 (done 2026-10-31) is control flow and subprograms; subtask 1
  (2026-10-31) is the survey, its doc's Part A (what earlier phases
  already compile, where each NOTIMPL is, ten decisions and five
  questions), accepted by the author the same day; subtask 2
  (2026-10-31) the computed and assigned GO TO, ASSIGN, and the
  arithmetic IF (`sema/jumps.go`; the IR's `Switch`, `Sign`, and
  `IndirectJump` terminators and `LabelAddr`; codegen's CASEL table,
  TST and branches, `JMP @v`); subtask 3 (2026-10-31) DO in every form
  (`sema/stmt.go`'s `endDo`: a loop without a label ends at END DO, a
  labeled one may end at an END DO with its label, never shared; NOENDDO,
  NOLOOP, ENDDOLABEL, SHAREDENDDO), DO WHILE (`sema.DoWhile`, the IR's
  `doWhile`: a test at the top), and the extended range run end to end
  (`testdata/fortran/loops.for`); subtask 4 (2026-10-31) STOP, PAUSE,
  RETURN, and END: PAUSE is `sema.Stop` with `Pause` set, a call of
  FTNRTL's `FTN$PAUSE` (`ftn_control.mar`, GSMATCH 1,7: the display, then
  LIB$PAUSE), run by `TestFortranPause`; RETURN i waits for subtask 7;
  subtask 5 (2026-10-31) function results of every type: a CHARACTER,
  REAL\*16, or COMPLEX\*16 value through a hidden first argument
  (`sema.Type.HiddenResult`), the function's name an `ir.Param` so a
  CHARACTER one is reached through its descriptor as a passed-length
  dummy is, the caller passing a temporary (or a descriptor of one) and
  never the assignment's target; subtask 6 (2026-10-31) ENTRY: `sema/entry.go`
  (`Unit.Entries`, `EntryPoint`; `Unit.Dummies` is every dummy once), and
  `ir/lowerentry.go`: in a unit with ENTRY statements each dummy goes through a
  cell (`Param.Through`, `$A1`) each entry point copies its address to, a
  function's names share one place, and if their types differ a return is a
  `Switch` on `$E`; `codegen`'s `writeEntry` writes the other `.ENTRY`s after
  the routine's code; subtask 7 (2026-10-31) alternate returns:
  `sema/altreturn.go` (a `*` is a place in `AltPlaces`, not a dummy, and a
  specifier has no longword in the argument list; `Call.AltReturns`,
  `Return.Alt`), and the IR's `Switch` on `CallValue`, the R0 a call just left
  (`lowerer.call`): RETURN i leaves i there, a plain RETURN 0; subtask 8
  (2026-10-31) adjustable arrays (`ir/lowerbounds.go`): each is a class A
  descriptor in a cell (`$B1`), filled in by each entry point whose list
  defines the array (`Dim.LowerValue`, `UpperValue`, `Symbol.BoundDummies`; an
  ENTRY's code in a block after the routine's statements), an element reached
  through its A0 (`Mem.Ptr`) with its extents; subtask 9 (2026-10-31) procedure
  arguments, null arguments, Hollerith constants as arguments, and the built-ins
  (`sema/arguments.go`: `Arg.Mode` from `notAllowed`, Table 6-1; `Procedure`, `Loc`;
  `ir/lowerargs.go`: `Call.Through` for a dummy procedure, `@F(AP)` or for a
  CHARACTER one `@4(R0)`; `Descriptor.Routine`, a ZEM descriptor; `RoutineAddr`);
  subtask 10 (2026-10-31) statement functions (`sema/stmtfunc.go`: `StmtFuncRef`,
  `StmtFuncDef`, a dummy argument's symbol in the unit's table only during the
  definition's expression; `ir/lowerstmtfunc.go`: each reference expanded in line,
  `lowerer.bound` giving `symbolMem` its dummies' places); subtask 11 (2026-10-31)
  the programs end to end (`testdata/fortran/flow.for`, `callback.for`, a FORTRAN
  routine as a handler, an AST routine, and LIB$CALLG's), and the close-out,
  FORTRAN-INTERNALS.md's section 12 on control flow and subprograms.
  Phase 80 (done 2026-10-31) is formatted, list-directed, and namelist I/O; subtask 1
  (2026-10-31) is the survey, its doc's Part A, which runs VMS's FORRTL.EXE
  as a black box (`FOR$WRITE_SO` takes a format's text), accepted by the author the
  same day; subtask 2 (2026-10-31) is the probe, `testdata/for80`, two rounds on
  VMS 7.1 (FORRTL's editing, list-directed layout, records, units, namelist,
  messages; `FOR$WRITE_SN`'s block found by trial), with FOR's message texts
  in `vmsdef` (`formessages.go`); LIB$TPARSE moved in from Phase 60 as
  subtask 10; subtask 3 (2026-10-31) is FORMAT's check
  (`internal/fortran/format`, held to every output case of VMS's run by
  `TestVMSSyntax`), every READ, WRITE, PRINT, TYPE, ACCEPT, ENCODE, and
  DECODE through the compiler (`sema/io.go`'s `IO`, replacing `Print`;
  FORMAT and NAMELIST read in the declarations walk, `Unit.Formats` and
  `Unit.Namelists`; `ir/lowerio.go`: a begin call by kind, `FTN$WRITE_SF`,
  `FTN$READ_IL`, ..., `FTN$ENCODE`, with the control block's flags, the unit
  by value or a descriptor, and the format, a FORMAT's block with its `$FCn`
  cache cell, an ASSIGNed address, a run-time format's descriptor, or a
  namelist block; ERR=/END=/IOSTAT= by a `Sign` on `FTN$IO_END`'s status;
  implied-DO lists by `countedLoop`, `do`'s too), and FTNRTL in outline
  (`ftn_statement.mar`: a context per statement on a stack, the first error
  kept, `FTN$IO_END` returning or signaling it; `ftn_units.mar`'s two
  streams for units -4 to -1, 5, and 6; list-directed output in the
  context's record; every other statement FOR's NOTIMP; GSMATCH 1,8);
  subtask 4 (2026-10-31) is FTNRTL's format interpreter (`ftn_format.mar`:
  the format parsed into a heap block of operations, a FORMAT's kept in its
  `$FCn` cell, a run-time format's freed at the end; the walk with groups,
  reversion, and INFFORLOO; the record a byte per column, X/T/TL/TR, `/`,
  `:`, `$`, OUTSTAOVE past 133; input records by `FTN$$UNIT_GET`,
  INPRECTOO past 199; A and Q; every other edit NOTIMP until its subtask),
  and Decision 2's oracle, `TestFor80Oracle` (`for80.for`, written by
  `gen.go`, against VMS's run); subtask 5 (2026-10-31) is I, O, Z, and L
  both ways (`ftn_edit.mar`'s `FTN$$EDIT_INT`, over `ftn_format.mar`'s now
  global `FTN$$FMT_PUT`, `_WRITE`, `_FAIL`, and `_WARN`): input fields ended
  by a comma or the record's end, BN and BZ, Table 8-4's widths as VMS's
  run gave them, OUTCONERR an error the statement goes on after
  (`CTX_WARNING`), FORVARMIS (`CTX_MISMATCH`); and the
  input oracle, `TestFor80InputOracle` (`for80i.for` and `for80i.dat`, the
  probe's input cases read from SYS$INPUT); subtask 6 (2026-10-31) is F, E,
  D, and G both ways (`ftn_float.mar`'s `FTN$$EDIT_FLOAT`: digits from
  `OTS$$CVT_x_T_R8`, one `LAYOUT` for every form, input by `OTS$CVT_T_x`),
  P, S, SP, SS, complex values, and FORVARMIS at the statement's end, after
  its records (`FTN$$FMT_END`); both oracles now compare every case, G_floating
  ones in units with `OPTIONS /G_FLOATING`;
  subtask 7 (2026-10-31) is list-directed I/O: output in VMS's layout (a record of
  81 bytes, a number's first blank its carriage control) and input
  (`ftn_listin.mar`: each value's text kept and converted per item, a failed item
  left alone), which both oracles now compare;
  subtask 8 (2026-10-31) is variable format expressions: `lex.Expression` and the
  parser's own `expr` read each `<expr>` (`ast.FormatStmt.VFEs`), `Format.Encoded`
  is the text with each `<n>`, `ir/lowervfe.go`'s `VFERoutine` is one routine per
  FORMAT, F(n, ap), on temporaries of its own, and FTNRTL's `RESOLVE` fills a copy of
  an operation in the context each time the walk reaches it (`VFEVALERR` out of
  range); and run-time formats held to section 8.7 (`testdata/fortran/runformat.for`);
  subtask 9 (2026-10-31) is internal files, ENCODE, and DECODE (`ftn_internal.mar`:
  a record is the caller's memory, reached by every module through `CTX_RECP`;
  `CTX_INTERNAL` says the form, and ENCODE and DECODE take the buffer's address and a
  longword count), held to round 3 of the probe, run on VMS's FORRTL over govax, by
  `TestFor80InternalOracle`;
  subtask 10 (2026-10-31) is LIB$TPARSE and LIB$TABLE_PARSE (`librtl/tparse.go`,
  `tparsematch.go`, on `corevms.Environment.CallbackList`), `$FILESCAN`
  (`corevms/filescan.go`), and the `$TPADEF`, `$FSCNDEF`, `$INIT_STATE`, `$STATE`,
  `$TRAN`, and `$END_STATE` macros; FORRTL's namelist input over them matches VMS's
  run, and so does `testdata/tpa80`'s probe (the manual has msk-adr and the mask the
  wrong way round);
  subtask 11 (2026-10-31) is NAMELIST input and output (`ftn_namelist.mar`: the whole
  statement at `FTN$READ_SN`/`FTN$WRITE_SN`, input on FTN_LISTIN's exported pieces,
  `FTN$$LI_SKIP` and the rest, from column 2, `CTX_LI_COLUMN`; output through
  FTN_LISTOUT's fields, `FTN$$LIST_VALUE` with `CTX_NM_CAPTURE`; SYNERRNAM, TOOMANVAL,
  and INVREFVAR naming what they found, `CTX_NM_FAO`), held to `testdata/nml80`;
  subtask 12 (2026-10-31) is the error model: `FTN$IO_END`'s signal laid out as
  FORRTL's (the file's name from a NAM on each unit's FAB, empty for INVLOGUNI,
  RECIO_OPE, SYNERRFOR, and internal files; RMS's STS and STV, kept per stream in
  `ftn_units.mar`; INVTEXREC or INVTEX with `CTX_TEXT`), every failure saved for
  ERRSNS, which `sema/errsns.go` makes a call of `FTN$ERRSNS` or `FTN$ERRSNS_W`
  (GSMATCH 1,9); RMS's `$GET` into a short user buffer is RTB (STV the record's
  size), and a status's STV is 0 unless set; `TestFor80FTNRTLMessages`
  (`for80e.for`) matches VMS's run 3, and the oracles compare ERRSNS's values;
  subtask 13 (2026-10-31) is the terminal statements end to end, as DUNGEON uses
  them: unit 6 read at a terminal (`FTN$$UNIT_FIND`, DEV$V_TRM; elsewhere still
  ERRDURREA), a `$` prompt left open at image rundown ended (`rms.FileTable.Rundown`),
  a name only declared no use of another unit's (`sema`'s `onlyDeclared`), and MACRO's
  POPL; `TestFortranTerminal`, `TestFortranTerminalControl` (FOR80T as FORTRAN);
  subtask 14 (2026-10-31) is programs end to end with terminal input
  (`testdata/fortran`'s `name.in`: `inventory.for`, `dialog.for`) and the close-out
  (FORTRAN-INTERNALS.md's sections on NAMELIST, units and the terminal, and the
  error model; MANUAL.md's 14.7); the phase doc's "Where things stand" lists what
  is left (OPEN and the other units are Phase 81's).
  Phase 81 (done 2026-11-01) is FORTRAN's file statements: subtask 1 (2026-10-31) is the survey,
  its doc's Part A, subtask 2 (2026-10-31) the probe, `testdata/for81`, subtask 3
  (2026-10-31) RMS and ods2's groundwork, `TestFor81RMSOracle`, and subtask 4 (2026-10-31)
  OPEN and CLOSE: `sema/fileio.go` (keywords as VMS's FORRTL's codes), `ir/lowerfile.go`,
  FTNRTL's unit table (`ftn_units.mar`: a block per unit, each its own FAB, the default names,
  the exit handler, the record in the unit's buffer) and `ftn_open.mar`, held to VMS by
  `TestFor81OpenOracle` and `testdata/fortran/files.for`, and subtask 5 (2026-10-31) INQUIRE:
  `FTN$INQUIRE` (`ftn_inquire.mar`, no context, never failing; each answer's place by a
  keyword's mechanism, `ir`'s `fileAnswer`), held to VMS by `TestFor81InquireOracle` and
  `testdata/fortran/inquire.for`, and subtask 6 (2026-10-31) REWIND, BACKSPACE, and ENDFILE:
  `ftn_position.mar` (BACKSPACE a `$REWIND` and a `$GET` for each record before, by the unit's
  count; ENDFILE a `^Z` record, which a READ takes for an end of file), held to VMS by
  `TestFor81PositionOracle` and `testdata/fortran/positions.for`, and subtask 7 (2026-10-31)
  unformatted sequential I/O: `FTN$READ_SU`/`FTN$WRITE_SU` and `ftn_unformatted.mar` (VMS's
  segmented records, a segment written when full; the unit's record count of logical records),
  `sema.UnformattedForm`, held to VMS by `TestFor81UnformattedOracle` and
  `testdata/fortran/unformatted.for`, and subtask 8 (2026-10-31) direct access, DEFINE FILE, and
  FIND: `sema`'s `direct` (`IO.Rec`), `DefineFile`, FIND's `FileStmt.Rec`, ASSOCIATEVARIABLE=;
  `FTN$READ_DF`/`_DU`, `FTN$WRITE_DF`/`_DU` (the record last, by value), `FTN$FIND`, and
  `FTN$DEF_FILE`/`_W` (`ftn_direct.mar`); FTN_UNITS's `FTN$$UNIT_DIRECT` (a keyed `$GET` or
  `$PUT` by `UB_KEY`, the next number after each record) and `FTN$$UNIT_DEFINED` (DEFINE FILE's
  unit opened by its first statement, a sequential FIX file as VMS's), held to VMS by
  `TestFor81DirectOracle` and `testdata/fortran/direct.for`, and subtask 9 (2026-11-01) RMS
  relative files: `rms/relative.go` (the prologue, buckets, and cells as VMS's files have them,
  over ods2's block I/O; `FileHandle.rel`; every record service sends a relative stream there),
  held to VMS's runs and blocks by `TestFor81RMSOracle` and `TestFor81RelativeOracle`, and subtask 10 (2026-11-01)
  FORTRAN on relative files: OPEN's ORGANIZATION='RELATIVE', REWRITE (`FTN$REWRITE_SF`/`_SU`, an
  `$UPDATE` while `UB_REWRITE` is set), DELETE and UNLOCK (`ftn_record.mar`), the keyed READ
  (`FTN$READ_KF`/`_KU`, OPEDEFREQ or NOTIMP), each unit's current record (`UB_CURRENT`), SPERECLOC
  (GSMATCH 1,15; `sema`'s `byRecord`, `keySpecs`), held to VMS by
  `TestFor81RelativeFortranOracle` and `testdata/fortran/relative.for`, and subtask 11 (2026-11-01)
  USEROPEN= (the routine called with the FAB, RAB, and unit where FTN_OPEN would call RMS) and
  CONVERT= (NATIVE only), held to VMS by `TestFor81UserOpenOracle` and
  `testdata/fortran/useropen.for`; ROP LOC as VMS's, `FTN$$UNIT_GET` copying from RAB$L_RBF, and
  subtask 12 (2026-11-01) end to end (`testdata/fortran/ledger.for`) and the close-out; the
  phase doc's "Where things stand" lists what is left (indexed files, CONVERT other than NATIVE).
  Phase 82 (done 2026-11-01) is DEC's data extensions; subtask 1 is the survey, its doc's Part A,
  answered by the author, with no VMS probe, there being no VAX FORTRAN, and the HP Fortran manual
  (`VMS-FORTRAN-LANGUAGE.txt`) read for what V5.0's lacks; subtask 2 structure declarations
  (`sema/structure.go`: a `Structure` of `Field`s, packed, unions' maps among them), subtask 3 RECORD and
  scalar field references (`sema/record.go`, `FieldRef`; `ir/lowerfield.go`'s `fieldMem`: constant parts
  folded, indexed mode if every stride is a multiple of the field's size, otherwise `MOVAB`), subtask 4
  aggregates (a Record-typed reference `value` refuses; `moveRecord`, a MOVC3 in pieces past 65,535 bytes;
  arguments by reference, compared by `Structure.form`, RECORDARG; COMMON; unformatted items, `DTypeZ`),
  subtask 5 typeless, Hollerith, and RADIX-50 constants (`source.CountMayFollow`, `sema/typeless.go`:
  `Const.Raw`, the IR's `RawConst`, moved as an integer of its width, never folded), subtask 6 VOLATILE,
  AUTOMATIC, and STATIC (`sema/storage.go`: `Unit.FrameSize`, a `Cell` with `Frame`, `SUBL2 #n,SP`
  at each entry point, FP-relative symbols; `$FP` for variable format expressions; `Mem.Volatile` for Phase
  84), subtask 7 the CDEC$ directives (`sema/directive.go`: `Program.Ident`, `CommonBlock.Attrs`,
  `checkPsects`), then `testdata/link82`, which holds LINK's and MACRO's handling of conflicting section
  attributes to VMS 7.1's (MULPSC, the first definition's attributes, the largest alignment; `TestLink82Oracle`),
  subtask 8 `/ALIGN` (`sema/align.go`: an `Alignment`, the command's and CDEC$ OPTIONS groups'; `Structure.Natural`
  and `Boundary`; `unionStatement` reads maps at 0 and moves them; `layoutCommon`, `LayoutAlign`,
  `raiseCommonAlignments`; `Unit.LocalAlign`, codegen's `localAlignment`), and subtask 9 end to end
  (`testdata/fortran/itemlist.for`, `modules/aligned`) and the close-out (FORTRAN-INTERNALS.md's section 13,
  MANUAL.md's 14.2 to 14.4 and 14.7); the phase doc's "Where things stand" lists what is left.
  Phase 83 (done 2026-11-01) is FORTRAN and VMS: definition modules, services, handlers, ASTs, the system
  subroutines; subtask 1 (2026-11-01) is the survey, its doc's Part A, with the author's answers, and subtask 2
  the probe, `testdata/for83` and `testdata/str83`; the doc's "What the probe settled" is VMS's answers, and subtask 3
  text libraries and INCLUDE (LIBRARY/TEXT, `lbr.TextModule`, held to VMS by `TestFor83NewLibraries` and
  `TestFor83LibraryOracle`; `INCLUDE '(module)'` by `source.Opener`'s `OpenModule`, searching `dclcmd`'s `fortranIncludes`;
  `Line.Listed`; `FORTRAN A+B+LIB/LIBRARY`, a `/joinable` list and `fortran.CompileAll`), and subtask 4 govax's definition
  modules (`internal/fortran/sysdef`: 47 modules from `vmsdef` (50 since Phase 98's `$QUIDEF`, `$SJCDEF`, `$JBCMSGDEF`), by each name's longest prefix, `$SYSSRVNAM`, `$CHFDEF`'s
  structures, searched last; a module's EXTERNAL is a `.EXTRN` only if used, `Line.Library`, `Symbol.Linked`; `mkforsysdef` writes a `.TLB`), and subtask 5 calling services and RTL routines (null arguments in function references, kept as nil by the parser and refused
  by sema where the name isn't a routine's; a missing service signals, `corevms/missingservice.go`; TYPE of an FTN file, `rms.writeFortranRecords`; a utility's end deletes
  user-mode names, `Interpreter.endUtility`; `testdata/fortran/services.for`, `rtlcalls.for`), and subtask 6 condition handlers
  (LIB$STOP continued ends the image with the condition's message; `corevms.CallerR0Stub` gives LIB$SIGNAL's mechanism array the caller's R0; `librtl/fixupflt.go`
  and `corevms/condregs.go`, LIB$FIXUP_FLT; LIB$SIG_TO_STOP, INT_OVER, DEC_OVER, FLT_UNDER; a fault restores its operands' registers, `registers/operandlog.go`;
  FTNRTL signals INPCONERR at its item and stops for all but it, OUTCONERR, and FORVARMIS, `FTN$$IO_SIGNAL`; held to VMS by `TestFor83ConditionOracle` and `TestFor83PartBOnFORRTL`,
  and to FORRTL by `TestFor83ContinueOnFORRTL`), and subtask 7 ASTs and exit handlers (FTNRTL holds ASTs off with `$SETAST` while its statement stack and free list change, and a context records its
  frame's saved PC, popped when the call chain doesn't reach it; held to VMS by `TestFor83PartBOnFTNRTL`, to FORRTL by `TestFor83GoneOnFTNRTL`, with an AST at every instruction by `TestFor83ASTEverywhere`), and subtask 8 the system subroutines (`sema/system.go`: a table, each subroutine's arguments choosing FTNRTL's routine, as ERRSNS's do, RAN and SECNDS REAL\*4 whatever IMPLICIT says; `ftn_system.mar`, GSMATCH 1,16, held to VMS by `TestFor83PartAOnFTNRTL`, part A with each `FOR$` name's `FTN$`), and subtask 9 STR$ (`librtl/str.go`, `strparts.go`, `strsearch.go`; `vmsdef/strmessages.go`; held to VMS by `TestStr83Oracle`; the five arithmetic routines NOTIMPL), and subtask 10 end to end (`testdata/fortran/vmstour.for`) and the close-out (MANUAL.md's 14.8, FORTRAN-INTERNALS.md's section 15); the phase doc's "Where things stand" lists what is left.
  Phase 84 (done 2026-11-02) is the FORTRAN optimizer; subtask 1 (2026-11-01) is the survey, its doc's Part A,
  with the author's answers, and its kernels and measuring code in `testdata/opt84`; subtask 2 (2026-11-01) the
  pass framework: `internal/fortran/opt`, `/[NO]OPTIMIZE`, and every FORTRAN program run both ways
  (`optimizerModes`), the gains logged by `go test -v`, with `optalias.for`, `optfaults.for`, `optflow.for`, and
  `TestFortranDungeonBothWays`; subtask 3 (2026-11-01) the instruction list (`codegen/code.go`'s `Code`, `Code.Bound`
  held to MACRO by `TestBoundsHold`), `opt.CodePasses`, `opt/peephole.go`, and `opt/branches.go` (short and inverted
  branches, threading, `SOBGTR`, `AOBLEQ`, `ACBL`, dead code), with `optbranch.for`; subtask 4 (2026-11-01) the
  analyses, used by no pass yet: `opt/graph.go` (`Graph`: every entry, dominators; an assigned GO TO's edges are its list
  and every label the unit ASSIGNs, section 5.6.3), `loops.go` (natural loops, `Irreducible`), `places.go` (`Place`, a region
  and a byte range; `Conflict`), and `effects.go` (`Storage`: what a statement does, what a call may change, VOLATILE), with
  `optasts.for`; subtask 5 (2026-11-01) forwarding and dead code, the first passes on the IR:
  `opt/forward.go` (constants across blocks, known indexes, settled branches, `ir.Fold`, `ir.NewJump`),
  `unreachable.go`, and `deadcode.go` (liveness of the cells that can die, `Storage.findDying`; a place live
  at an entry stays live at every exit; a store whose value may fault stays), with `optforward.for`; subtask 6
  (2026-11-01) local common subexpressions: `opt/cse.go` (a value is one run of an expression through a block; `$Un`
  temporaries in memory, by a cost model subtask 9 must change, `worth`; a variable already holding the value read instead), and
  `Assign.InPlace` (`ir.InPlaceOperand`, codegen's `storeInPlace`: `ADDF2 X,C-244[R1]`, the place found once), with `optcse.for`; subtask 7
  (2026-11-02) loop-invariant motion: `opt/invariant.go` (a preheader per natural loop, outermost first, `$Hn` temporaries in memory, `surely` and `unsafeToMove` for what can fault,
  `Assign.Moved`'s comment), `opt/deferred.go` (`Mem.Deferred`, codegen's `deferredIndex`: `@S.$B1+16[R1]`), and `opt/walker.go`, with `optinvar.for`; hoisted array bases and A0s wait for subtask 9; subtask 8 (2026-11-02) one-character strings: `opt/onechar.go`, the first pass, a byte `Assign` for `MOVC3` and a `Cmp` for `CMPC3` of one character, unsigned by `ir`'s `LtU`, `LeU`, `GtU`, `GeU`, a constant an immediate, with `optchar.for`; subtask 9 (2026-11-02) register allocation: `opt/registers.go`, the last IR pass (`Cell.Register`, R6 to R11; the compiler's cells by liveness, a variable for a loop with its home written back on each exit, a dummy's address, A0 and text pointers, an array's base; `codegen.ExpressionRegisters` says what expressions need), with `optreg.for`.; subtask 10 (2026-11-02) loop forms: `opt/dolimit.go`, the first pass (`ir.CountedLoop`, a DO closed on its limit, `LimitCell`, `AOBLEQ` for `INCL` and `SOBGTR`), `opt/induction.go`, the allocator's stepped indexes, and `opt/rotate.go`, the last IR pass (a test at the loop's bottom, `Block.Rotated`), with `optloop.for`; autoincrement left out, as its log says. Subtask 11 (2026-11-02) is FTNRTL's character loops, `MOVC` and `SKPC` for per-byte loops in `ftn_format.mar` and `ftn_edit.mar` (`rtlchars.for`, its output the old FTNRTL's). Subtask 12 (2026-11-02) is the close-out: `/OPTIMIZE` the default, FORTRAN-INTERNALS.md's section 16, MANUAL.md's 14.9.
  Phase 85 (done 2026-11-02) is the compiler's usability: listings, cross references, `/CHECK`, `/WARNINGS`, `/STANDARD`, `/DEBUG`, `/OBJECT`, and the debugger on FORTRAN programs; subtask 1 (2026-11-02) is the survey, its doc's Part A, with the author's answers, and subtask 2 (2026-11-02) the debugger reading names with periods, held to VMS's `testdata/dbg85` (`machine/expr.go`'s `isNameChar` and `FieldDots`, SET LANGUAGE, `dbgsym.Lookup`'s paths from a routine), and subtask 3 (2026-11-02) `/LIST` and `/SHOW`, with CDEC$ TITLE and SUBTITLE in the headings (`internal/fortran/listing`; `Result.Listing`, even after errors; `codegen.StorageMap`, the map's text in both files; `source.Line.Serial`, which reading of a line a message is about), and subtask 4 (2026-11-02) `/CROSS_REFERENCE`, recorded as `sema` analyzes (`sema/crossref.go`: `lookup`, `declare`, and `noteAssigned` note each mention, `Unit.CrossReference` settles them) and laid out by `listing`'s `units`, after each unit's map, and subtask 5 (2026-11-02) `/CHECK` and OPTIONS's: `sema.Checks` per unit, the IR's `InRange` (`INDEX`; `ir/lowerchecks.go`), the optimizer's rules (`mayFault` and `unsafeToMove` take the unit's overflow, `ir.FoldFor`), `^M<IV>`, `BISPSW #^X40`, ROTL for shifts under overflow, FTNRTL's `FTN$ADJARRDIM` (GSMATCH 1,17), and `SUBSCRIPTRANGE`, and subtask 6 (2026-11-02) OPTIONS's `/[NO]EXTEND_SOURCE`, followed through the first pass (`source/options.go`: `followUnit`, `OptionsQualifier`), and subtask 7 (2026-11-02) `/WARNINGS` (`diag/warnings.go`: `Warnings`, `Held`, the one filter `CompileAll` applies; `sema/warnings.go`: `undeclared`, sharing `needsType` with IMPLICIT NONE's `untyped`, and `reportUnused`, over the cross reference's mentions), and subtask 8 (2026-11-02) `/STANDARD` (`sema/standard.go`: `Conformance`, a walk over the tree with tables of what FORTRAN-77 has, read from the manual's blue print; `source/standard.go`'s `Mark`s for what only the lines show), and subtask 9 (2026-11-02) `/DEBUG` (`fortran.Debug`, directives in the MACRO file) and `/OBJECT` (`dclcmd`'s `assembleFortran`, MACRO on the file written), and subtask 10a (2026-11-02) the debugger on a compiled program's variables: under `/DEBUG` a table of comments in the MACRO file (`internal/fortran/dbgtable`, `codegen/debugtable.go`), read by `debugger/fortran.go` (`fortranPlaces`: bare names, types, subscripts, substrings, dummies through their frames), and subtask 10b (2026-11-02) statements: `UNIT.$LINEn` labels, the FORTRAN line at a stop (`showFortranLine`), STEP by it, and what a loop keeps in a register, and subtask 10c (2026-11-02) the debugger's remaining gaps against `testdata/dbg85`: SHOW MODULE of the current image, `/SHARE`, SET IMAGE, SHOW SYMBOL's form and globals, EXAMINE/SOURCE, TYPE, a label over data, and subtask 11 (2026-11-02) `/[NO]F77` and OPTIONS's: one-trip DO (`ir`'s `countedLoop`), OPEN's defaults, EXTERNAL's `*name` and library names (`sema`'s `libraryExternal`), and subtask 12 (2026-11-02) the close-out: MANUAL.md's 14.10, FORTRAN-INTERNALS.md's section 18; the phase doc's "Where things stand" lists what is left.
  Phase 86 (done 2026-11-03; its "Where things stand" is the FORTRAN program's follow-up list, and PLAN.md summarizes the program) is the FORTRAN milestone, DUNGEON V3.2A (local only); subtask 1 (2026-11-03) is its own build's commands, `TestDungeonCompiles` (`internal/console/dungeon_test.go`), with MACRO's list, `A,B` and `A+B` (`dclcmd.MacroList`); subtask 2 (2026-11-03) is it run on a volume and from the host, `TestDungeonRuns`, with `testdata/dungeon86`'s ITIME, COPY's `/RECORD_FORMAT` and its companions for a host source (`rms/copyformat.go`), and `-` continuation at the terminal (`dclshell.JoinContinued`); subtask 3 (2026-11-03) is the milestone test, `TestDungeonMilestone`, 8 modes printing one SHA-256 of `testdata/dungeon86/game.in`'s game, the digest resting on `testdata/dungeon86/gfortran/compare.py`, which plays the same source on gfortran and found no line different; FTNRTL's first READ of a unit on SYS$INPUT: is now a `$OPEN`, so `DEFINE/USER SYS$INPUT file` works; subtask 4 (2026-11-03) is the VMS round, `testdata/ftn86`: VMS 7.1's MACRO and LINK built FTNRTL and every program from our `.MAR` files and ran them, DUNGEON printing what govax's does to the byte (`TestFTN86Oracle`, `TestFTN86Dungeon`, `TestFTN86Objects`); subtask 5 (2026-11-03) is the manual's chapter 14 as a finished chapter, with 14.7's table of what isn't there and 14.11 on DUNGEON and running on VMS, and HELP FORTRAN; subtask 6 (2026-11-03) is FORTRAN-INTERNALS.md finished, with sections 19 to 21 (listings and checks, what a real program and a real VAX found, a map); subtask 7 (2026-11-03) the close-out.
  Phase 87 (done 2026-11-03; planned the same day, the plan reviewed and accepted by the author, its "The review";
  its "Where things stand" is the follow-up list, and PLAN.md summarizes it) is the
  system volume: a container govax always mounts (`~/.govax/govax-system.dsk`, GOVAXSYS, DUA0), made from its built-in
  files, holding STARTUP.COM (was `vax.init`), the grammars and help, SYS$LIBRARY's and SYS$SHARE's files, FTNRTL's and
  the kernel's sources with build procedures, and the page file; refreshed by content against a manifest; a device with
  no unit is the next free one. Subtask 1 (2026-11-03) is the survey and plan, and subtask 2 (2026-11-03) the
  volume's contents, `internal/sysvol` (the layout, canonical contents, the manifest, `Populate` over a `Volume`
  interface), with bootdata's new `startup.com`, `systartup_vms.com`, `buildftn.com`, and `buildstarlet.com`, and
  subtask 3 (2026-11-03) making and mounting it: `dclcmd/sysvolume.go`'s `MountSystemVolume` (made, locked with
  `internal/hostlock`, read-only when another session holds it, `--system-initialize`'s `FILE.old`, NOSYSVOL and
  startup going on), `dclcmd/units.go`'s `ResolveUnit` (`DUA` is the next free unit; the default volume's default
  device), `rms.MountTable`'s `SetSystem`/`IsSystem`/`Hold`, DISMOUNT refused, `--system-file`/`--system-device`/
  `--system-initialize` and the `vax.default.system.*` keys; `cmd/govax`'s `TestMain` runs its tests with
  `--system-file none`; and subtask 4 (2026-11-03) the refresh at every writable start, `sysvol.Refresh`
  (missing files written, govax's unchanged files given its new copies as new versions, the user's kept with
  `%MOUNT-I-SYSKEPT` once per copy; the manifest's `KEPT=` and `SEEDED` notes, written only when it changes);
  and subtask 5 (2026-11-03) STARTUP.COM from the volume (`Console.RunStartup`; bootdata's `vax.init` is gone, its
  `startup.com` run only without a volume), `SYS$SYSDEVICE` and `SYS$SYSROOT` defined at mount (`dclcmd/sysnames.go`;
  plain names until Phase 91), and the grammars and help files through the resolver's volume
  layer (`respath.Resolver.Volume`, `dclcmd.SystemFS`, `sysvol.Resolved`), a volume grammar that doesn't parse or lacks
  a bound syntax (`dcl.Grammar.Missing`) replaced by govax's own with `%VAX-W-SYSGRAMMAR` (`cmd/govax/grammarfiles.go`);
  and subtask 6 (2026-11-03) ASM and LOAD on volume files (`machine/consolefile.go`: `Session.Locate`'s rules, a bare
  name not on the default volume then looked for through the resolver, `rms.BareName`; `.INCLUDE` beside the including
  file on its side, `includeReader`), STARTUP.COM assembling `SYS$SOURCES:KERNEL.ASM` and loading
  `SYS$SYSTEM:DEFAULT.ROM`; and subtask 7 (2026-11-03) the page file's default, the system volume's
  `[SYSTEM.SYSEXE]PAGEFILE.SYS` when no `vax.sysgen.paging.file` is named (`corevms/pagefile.go`'s
  `pageFileName`, from the mount table; `sysvol.PageFile`), none and no attempt at one when the volume
  is read-only, SHOW MEMORY saying why (`PageFileReport.Unused`); and
  subtask 8 (2026-11-03) the libraries: MACRO, FORTRAN, LINK, and RUN
  reading SYS$LIBRARY's and SYS$SHARE's files on the volume, BUILDFTN.COM
  and BUILDSTARLET.COM run, their files new versions there (the macro
  library byte for byte `bootdata.BuildStarletAt`'s at LIBRARY's time;
  `internal/console/syslibrary_test.go`); and subtask 9 (2026-11-03) the
  tests and the one-shot subcommands: each subcommand on a temporary system
  volume (`cmd/govax/sysoneshot_test.go`), a first start's time (about
  160 ms for the default RD54), and the code's mentions of `vax.init` now
  STARTUP.COM; and subtask 10 (2026-11-03) the close-out: MANUAL.md
  (section 5's "The system volume", the startup sequence, the options and
  keys, the work volume on DUA1 in the examples), HELP STARTUP (and
  SYSTEM_VOLUME), PLAN.md's section.
  Phase 88 (planned 2026-11-03, done 2026-11-04; its "Where things stand" is the follow-up list, and PLAN.md summarizes it) is keyed index files: RMS's indexed
  organization on volume files, laid out as VMS's, and FORTRAN's keyed statements
  through FTNRTL; its Part A has the layout read from VMS's own files, and
  subtask 2 (2026-11-03) is the probe, `testdata/idx88`, on RMS, and
  subtask 3 (2026-11-03) `internal/isam`'s reader, and subtask 4 (2026-11-03) its writing without
  splits, the same as VMS's files to the byte, and subtask 5 (2026-11-03) its growth: splits, RRVs,
  continuations, index levels, ROP LOA, and `Check`, and subtask 6 (2026-11-03) its update and delete
  (`change.go`: in place or by a split, a bucket's last record a deleted stub, ROP FDL's pointers and
  `DropPointer`), each of the probe's changing cases VMS's at every dump, and subtask 7 (2026-11-03) RMS's
  `$CREATE`, `$OPEN`, `$DISPLAY`, and `$EXTEND` of indexed files (`rms/indexed.go`: the XABs checked in VMS's order into an
  `isam.Spec`, `indexedBlocks` a volume file for isam; `indexedxab.go`, XABSUM, XABKEY, XABALL; `extend.go`; the record services
  RMS$_ORG until subtask 8), held to VMS by `TestIdx88CreateOracle` and `TestIndexedOpenAsVMS`, and subtask 8 (2026-11-03)
  RMS's record operations (`rms/indexedrecords.go`: `$GET`, `$FIND`, `$PUT`, `$UPDATE`, `$DELETE`, `$REWIND` by key, in
  sequence on the stream's key of reference, and by RFA; ROP's KGE, KGT, REV, LIM, CDK, UIF, LOA, FDL; locks by RFA), held to
  VMS's whole run by `TestIdx88Oracle`, and subtask 9 (2026-11-04) DCL on indexed files: READ's
  `/KEY`, `/INDEX`, `/MATCH`, `/DELETE`, `/NOLOCK`, WRITE, and WRITE/UPDATE through a RAB of DCL's own in a small memory
  (`rms/dclkeyed.go`, calling `SysGet` and the rest), TYPE and DUMP/RECORD by the primary key, DIRECTORY/FULL's prolog and keys;
  round 4 of the probe is `testdata/idx88`'s `idx88d.com`, whose VMS log `TestIdx88DOracle` holds govax's to. Subtask 10 is the utilities (10a, round 3 of the
  probe, run on VMS 7.1 2026-11-04, `vax/idx88c.log` and `idx88c.bck`; 10b, done 2026-11-04, the FDL reader, `internal/fdl`, and CREATE/FDL, `rms/fdlcreate.go`, a FAB and XABs through `$CREATE`, held to VMS by `TestIdx88CCreateOracle`; 10c, done 2026-11-04, CONVERT, `dclcmd/convert.go`, `rms/convert.go`, and `isam/load.go`, the fast load, held to VMS by `TestIdx88CConvertOracle` and `TestFastLoadAsVMS`; 10d, done 2026-11-04, ANALYZE/RMS_FILE, `isam/inspect.go`'s walk, `anl/rmsfile.go`'s reports, and `dclcmd/analyzerms.go`, held to VMS by `TestIdx88ReportsOracle`, `TestIdx88CAnalyzeOracle`, and `TestStatisticsAsVMS`), and subtask 11 (2026-11-04) is the compiler: all eight key specifiers (`sema/io.go`'s `keyMatches`, each a `Key` constant FTNRTL is told), and `KEY=` (`sema/keylist.go`; `ir/lowerfile.go`'s `keyListBlock`, a block the statement fills in), held by `TestFortranKeyedArguments`; and subtask 12a (2026-11-04) is round 2 of the probe, `testdata/for88` (FORRTL's KEY= block and keyed READ's arguments, found over govax and passed by the compiler as they stand; `TestFor88Oracle`, FORRTL over govax's RMS against VMS 7.1's run), and subtask 12b (2026-11-04) is FTNRTL's OPEN, CLOSE, and INQUIRE of indexed files (`ftn_open.mar`'s `KEYS`, the XABs on its stack, and `EXISTING`'s check of KEY=; `FTN$RAB`, GSMATCH 1,18), held to VMS's run by `TestFor88OnFTNRTL` (`for88f.mar`, the `FOR$` names passed on to FTNRTL) and from FORTRAN source by `TestFortranIndexedOpen`. And subtask 13 (2026-11-04) is its record statements: the keyed READ (`ftn_keyed.mar`, `FTN$$KEY_START`, the key's facts by a `$DISPLAY` through a copy of the FAB), READ in sequence, WRITE, REWRITE, DELETE, and UNLOCK on an indexed unit (`ftn_units.mar`'s `UB_KEYED`; INCKEYCHG at `FTN$IO_END`), all 310 cases held to VMS's run by `TestFor88OnFTNRTL`, and from FORTRAN source by `TestFortranIndexedRecords`. Subtask 14 (2026-11-04) is programs end to end: `testdata/fortran`'s `parts.for` and `shared.for`, and `testdata/rms88`. Subtask 15 (done 2026-11-04) is the VMS round: `testdata/vms88`'s two rounds, held by `TestVMS88Procedure`, and `testdata/ftn86`'s fourth.
  Phase 89 (planned 2026-11-04, the plan and survey accepted by the author the same
  day; done 2026-11-05; its "Where things stand" is the follow-up list, and PLAN.md
  summarizes it) is recursive and reentrant FORTRAN, from the HP Fortran manual: RECURSIVE,
  RESULT, `/[NO]RECURSIVE` and OPTIONS's, a recursive unit's locals and the
  compiler's cells in the stack frame, FTNRTL and the debugger (SET SCOPE) beside
  it, and a VMS round. Subtask 2 (2026-11-04) is the syntax (`lex.Statement.Recursive`,
  `ast.FunctionStmt.Result`, `sema.Unit.Recursive`, `Symbol.ResultVar`,
  `Entry.Name`); subtask 3 the storage rule (`sema/storage.go`'s `recursiveStorage`);
  subtask 4 (2026-11-04) the compiler's cells in the frame (`ir.Routine.Reentrant`,
  `Routine.NewCell`, every cell but `$FCn`; frame descriptors written whole at each
  use, `Descriptor.Fixed`; codegen's spill cells and `cellPlace`; the optimizer's
  `closeUpBoth` and `ChangedByCall` for static locals; `testdata/fortran/recursion.for`);
  subtask 5 (2026-11-04) frame addresses in data (a NAMELIST group with a frame variable is a block each statement fills in, `ir/lowerio.go`'s `namelistCell`; NMLAUTOMATIC withdrawn; the warning ASSOCFRAME; `testdata/fortran/recurio.for`); subtask 6 (2026-11-04) variable format expressions in the frame (FTNRTL calls F(n, ap, fp), GSMATCH 1,19; in `ir.ExpressionBlocks`' blocks a frame cell is a displacement from R11, `routineGen.frameBase`, which `needsFrameBase` keeps from the allocator; `$FP` gone for every unit; `testdata/fortran/recurvfe.for`); subtask 7 (2026-11-05) the optimizer under recursion (the register allocator's loop variables by `ChangedByCall`, a fix; a frame place not live at exit and a frame scalar able to die, `deadcode.go`'s `lasting` and `findDying`; `effects.go`'s argument for both kinds of unit; `testdata/fortran/optrecur.for`; the corpus, the modules, and DUNGEON also run `/RECURSIVE`, `recursiveModes`, with `recursiveDifferences` explained); subtask 8 (2026-11-05) FTNRTL under recursion (statements nested at depth, RECIO_OPE at depth, and unwinding across recursive levels, `testdata/fortran/recurrtl.for`; a FORMAT parsed by an AST's statement while the main line parses it no longer lost, `ftn_format.mar`'s `FTN$$FMT_START`, `testdata/rtl89`'s `fmtrace.for`; the same-frame difference after an unwind, `gone89.for`); subtask 9 (2026-11-05) the stack (paging off's fixed 2 MB, `vax.memory.p1` less 4,096 pages; paging on's table area, about 10 MB; a stack that runs out ends the image with no message, `%X1000000C`; `testdata/stack89`; MANUAL.md's "The user stack"); subtask 10 (2026-11-05) the debugger: 10a the probe, `testdata/dbg89`, run on VMS 7.1, and 10b SET SCOPE (`/MODULE`, `/CURRENT`), CANCEL SCOPE, SHOW SCOPE, the scope built-ins, a name's own scope (`1\R2`, `REC 1\%R2`), each call level's registers from the frames (`machine/scope.go`'s `CallLevels`, `RegistersAt`; the evaluator's `Register` and `Scoped` hooks), FORTRAN's frame variables at the scope's level, DYNMODSET, and TYPE with no line (`debugger/scope.go`), held to VMS's logs by `TestDebuggerSessionOracle`. Subtask 11 (2026-11-05) is end to end: `testdata/fortran`'s `recurtree.for`, `recurcalc.for`, `recurast.for`, and `modules/mutual`, `testdata/fortran/gfortran/compare.py` (the portable ones on gfortran), and a fix, a recursive CHARACTER function's call of itself as long as its RESULT variable (`ir`'s `funcLength`). Subtask 12 (2026-11-05) is `testdata/ftn86`'s fifth round, every program also `/RECURSIVE` (`[NAMER]`, DUNGEON's `[DUNGEONR]`), run on VMS 7.1: all printed govax's output but RECURAST's timing and two of `recursiveDifferences`; it found an ods2 bug, INDEXF.SYS's extension header put in the space it was to map. Subtask 13 (2026-11-05) is the close-out: MANUAL.md's 14.12 (and 14.2, 14.3, 14.7, 14.8), FORTRAN-INTERNALS.md's section 23, HELP FORTRAN, PLAN.md, and a fix, the `/DEBUG` table's frame cells in a recursive unit (`dbgtable.ThroughFrame`, `P:n`, and a descriptor's `F:n`, `TestFortranFrameCells`).
  Phase 90 (planned 2026-11-07, the plan accepted by the author the same
  day, its "The review"; done 2026-11-08; its "Where things stand" is the
  follow-up list, and PLAN.md summarizes it) is VMS help: HELPLIB.HLB and DBG$HELP.HLB built
  from VMS-format `.HLP` modules in govax's own words, LIBRARY/HELP, HELP's
  lookup, display, and prompts in one engine (`internal/help`), HLP$LIBRARY,
  and LBRSHR's routines (`internal/lbrrtl`); its probe is `testdata/help90`,
  whose runs on VMS's own help modules stay local (Decision 9). Subtask 3
  (done 2026-11-07) is LIBRARY/HELP: `lbr/help.go`'s `HelpModules` (VMS's key
  lines), the Builder's names folded by the index's case rule and `Abandon`
  (a module a bad key line left in the data, as VMS leaves it), held to VMS's
  libraries byte for byte (`TestHelp90NewLibraries`) and part A's log
  (`TestHelp90LibraryOracle`). Subtask 4 (done 2026-11-07) is the engine,
  `internal/help`'s `ParseModule`, `Lookup`, and `Render` over a `Library`
  (`NewLBRLibrary`, `NewMemoryLibrary`), held to the probe's HELP logs by
  `TestHelp90Oracle` and to VMS's own modules (local) by
  `TestHelp90VMSModules`. Subtask 5 (done 2026-11-07) is the interactive session,
  `help.Session` (prompts, `?`, Return, `@library`, end of input, over a
  caller's `Read` and `Write`), held to part D's procedures by
  `TestHelp90Prompting` and to round 2's terminal log by
  `TestHelp90Terminal`. Subtask 6 (done 2026-11-07) is DCL's HELP,
  `internal/dclcmd/help.go`: VMS's qualifiers, the main library
  (SYS$HELP:.HLB), the `HLP$LIBRARY` user libraries by table and the
  search among them (`help.Session`'s `Users`, `LibList`), `/OUTPUT`,
  `/PAGE`, responses from SYS$INPUT (`dclshell`'s `ReadHelpResponse`),
  held to parts B2, C, and D by `TestHelp90DCLOracle`. Subtask 7 (done
  2026-11-07) is the libraries in the build: govax's help is `.HLP` files,
  `internal/bootdata/files/help/` (a file per level-1 topic) and
  `files/dbghelp/debug.hlp` (one DEBUG module), a mechanical conversion of
  the old `$`-format files, which are gone with `oldformat.go`;
  `bootdata/help.go`'s `BuildHelp` makes `helplib.hlb` and `dbghelp.hlb`
  (`go generate`, `mkhelp`; `TestHelpLibrariesMatchSources`); HELP with no
  `/LIBRARY` and no SYS$HELP:HELPLIB.HLB reads the built-in one, and the
  debugger's HELP (`debugger/help.go`, no prompts until subtask 9) reads
  SYS$HELP:DBG$HELP.HLB or its copy (`debugger.Console.DebuggerHelp`); the
  system volume has both libraries, their sources in
  `[SYSTEM.SYSHLP.SOURCES]` (and `[.DEBUG]`), and SYS$SOURCES:BUILDHELP.COM
  (LIBRARY now takes wildcard inputs); the refresh treats a help library
  by module (`sysvol/helplib.go`, the manifest's `SPEC(MODULE)` records,
  SYSKEPT naming a module); Decision 10's tests (`TestEveryVerbHasHelp`,
  `TestEveryQualifierHasHelp` over `dcl.Grammar.Qualifiers`,
  `TestConfigKeysHaveHelp`, `TestHelpModulesWellFormed`). Subtask 8a
  (done 2026-11-07) is the file and volume commands' help rewritten in
  VMS's shapes (Parameters, Description, Qualifiers with a `/` line for
  each, Examples; a `2 /KEY` topic per form), each such verb in
  `internal/console/help_test.go`'s `rewrittenHelp`, whose qualifiers
  must all be qualifier lines. Subtask 8b (done 2026-11-07) is DCL
  itself the same way (logical names with DEFINE `/DEVICE`, procedures
  and their flow, file I/O, processes); SYMBOL is VMS's `Symbol_Assign`
  beside `=` and `:=`, and LEXICAL is `Lexicals`, a topic per function
  (`TestEveryLexicalHasHelp`). Subtask 8c (done 2026-11-07) is the
  programming tools (MACRO, LINK, LIBRARY, ANALYZE in a form per
  qualifier, FORTRAN, RUN). Subtask 8d (done 2026-11-07) is the rest: SET
  and SHOW a topic per keyword, HELP, INSTRUCTIONS, HINTS, SPECIFY, the
  machine's commands, and govax's topics; every qualifier of every verb
  now has a qualifier line (`TestEveryQualifierHasHelp`), each keyed by
  its bare name. Subtask 10 (done 2026-11-08) is LBRSHR's reading
  routines, `internal/lbrrtl` (below): VMS 7.1's LBRSHR vector in
  `vmsdef`, LBR's messages (`vmsdef/lbrmessages.go`), `$LBRDEF`,
  `$HLPDEF`, `$CREDEF`, and `$LHIDEF` from `testdata/help90/defined.txt`,
  and `help.Lines` (each line's flags and level, which `Render` is built
  on); held to part E's 79 cases by `TestLBR90Oracle`.
  Subtask 11 (widened 2026-11-08 by the author) is LBRSHR for every kind
  of library LIBRARY makes, not only help: the writing routines, SEARCH,
  SET_MODULE, the history routines, FLUSH, binary keys, and the NAM block,
  in parts (a) to (e); 11a (done 2026-11-08) is round 3 of the probe,
  `testdata/help90`'s `lbr90w.mar` and `help90w.com` (its README's round 3
  section; each case a timed run of its own), run on VMS 7.1, its log and
  save set in `vax/round3/` and its answers in the phase doc's "Round 3";
  11b (done 2026-11-08) is the writing routines and LBR$SET_MODULE
  (`internal/lbrrtl/write.go`) over `internal/lbr`'s `Updater`
  (`update.go`: a library changed in place, block by block, as VMS's
  LBRSHR changes it), LBR$OPEN's create and update and LBR$CLOSE writing
  the file, held by `TestLBR90WOracle` (each case `LBR90W n`; the
  libraries VMS's byte for byte) and `lbr`'s `TestUpdaterW9`;
  11c (done 2026-11-08) is LBR$SEARCH, LBR$FLUSH, and the update history
  (`internal/lbrrtl/history.go`, over `lbr/history.go`: records in blocks of
  their own, the header's head and tail RFAs at 0x80 and 0x86), held by the
  same oracle and `lbr`'s `TestUpdateHistoryW5`;
  11d (done 2026-11-08) is binary keys (KEYLEN 0, the manual's longwords;
  VMS 7.1's crashed on them), the VMS V2 format (`Library.V2`, fixed-length
  entries), the create options' defaults, and the NAM block
  (`internal/lbrrtl/nam.go`: filled in, opened by, and a related name),
  held by the same oracle and `lbr`'s `TestUpdaterW14`; round 3b
  (`testdata/help90`'s `lbr90x.mar`, run on VMS 7.1 2026-11-08,
  `TestLBR90XOracle`) found VMS's binary keys broken, ENTALL 0 300 entries,
  and opens of a library held open waiting (`internal/lbrrtl/hold.go`);
  11e (done 2026-11-08) is LIBRARY as round 3 shows it: an existing library
  changed in place through an `lbr.Updater`, as LIBRARIAN does
  (`dclcmd/library.go`'s `openUpdater`, `updateInsert`, `updateReplace`,
  `updateDelete`), with LIBRARIAN's update history records
  (`lbr/librarian.go`'s `LibrarianHistory`; 1 deleted, 2 inserted, 3
  replaced; a history block from the deleted list first, `reuseBlock`),
  LIBRARY/LIST/HISTORY, `/DATA=REDUCE` and `/DATA=EXPAND` (`lbr.Rebuild`,
  an empty DCX map), `/CREATE=BLOCKS` and CRE$L_ALLOC allocations
  (`rms.Session.CreateRecordFileAllocated`, best effort; a rewrite keeps
  its allocation), and LIBRARIAN's statuses; `TestLBR90WOracle` runs round
  3's parts C and D (`lbr90wlib_test.go`), every library VMS's byte for
  byte but WD4's block counts and W13's binary keys. Subtask 12 (done
  2026-11-08) is the close-out: MANUAL.md's "Writing help modules" and
  Appendix B's LBR$ routines, and HELP's default library always
  `SYS$HELP:HELPLIB`.
  Phase 91 (planned 2026-11-09, the plan accepted by the author the same
  day, its "The review"; done 2026-11-09; its "Where things stand" is the
  follow-up list, and PLAN.md summarizes it) is concealed logical names and rooted directories
  (`DEV:[ROOT.]`, `.][`), with RMS's two name processors made one first,
  `SYS$SYSROOT` then a concealed root, `_DUA0:[SYSTEM.]`, `SYS$COMMON` and
  `SYS$SPECIFIC` the same root, and the system names `SYS$SYSROOT:[dir]`;
  subtask 1 is the survey, its doc's Part A, and subtask 2 the probe,
  `testdata/lnm91`, two rounds on VMS 7.1 (its doc's A.4), and subtask 3
  (2026-11-09) one name processor: `rms/name.go`'s `expandNames`, with
  `expandSpec` (`logicals.go`) the DCL utilities' way to it, and subtask 4
  (2026-11-09) syntax and `$PARSE`: `fileName.Root`, `scanRoot`,
  `parsedName.volumeDir` (the root and the directory together; `DirSpec` is
  relative to the root), a field on both sides of a translation an error
  (`applyTranslation`), and subtask 5 (2026-11-09) files through the services:
  `$SEARCH` from the root (`search.go`'s `searchDirs`, `openRoot`), `wildTop`'s end
  marks, `parsedName.shownDir`, and the NAMs of `$ERASE` and `$RENAME`, held by
  `TestLnm91ServicesOracle`, and subtask 6 (2026-11-09) the DCL utilities:
  `resolvedSpec.shownDir` and `shownFile`, the one way a command shows a name it found, and
  `Session.SetDefault`'s `defaultDevice`, held by `TestLnm91DCLOracle`, and subtask 7 (2026-11-09) devices and the rest:
  `parsedName.physical` (`FileLocation.Physical`, JPI$_IMAGNAME, IMAGEFNF), `Session.ImageLocation`, `DVI$_CONCEALED`, BACKUP's
  paths relative to the root (`parsedName.belowRoot`), and `ods2`'s 15 levels.
  Subtask 8 (2026-11-09) is the system names: `SYS$SYSROOT`, `SYS$COMMON`, and `SYS$SPECIFIC` the root `_DUA0:[SYSTEM.]` (`sysvol.Rooted`), `SYS$SYSDEVICE` concealed,
  STARTUP.COM's names `SYS$SYSROOT:[dir]`, held by `TestSystemNames` (`internal/console/sysnames_test.go`). Subtask 9 (2026-11-09) is the close-out.
  Phase 92 (planned and done 2026-11-11; its "Where things stand" is the
  follow-up list, and PLAN.md summarizes it) is documentation, a
  standalone guide per part: Part A is `docs/VAX-VMS-INTERNALS.md`
  (subtask 1: the plan, the outline, and sections 0 to 3; subtasks 2 to
  9: sections 4 to 11, the instruction set, memory, VMS paging,
  processes, I/O, RMS and ODS-2, from VAX code to Go, and starting the
  system; subtask 10: section 12, a map of the source, and the
  close-out; Decision 6, bugs the writing found were fixed in the same
  subtask). A further guide would be its Part B.
  Phase 93 (planned 2026-11-14, the plan accepted by the author the same
  day, its "The review"; done 2026-11-15 with subtask 14, the VMS
  round, `testdata/vms93`, which found a LINK bug (SECURESHR's ISD; now
  `vmsdef.KnownImages`) and settled the UFO sharing rule;
  its "Where things stand" is the follow-up list, and PLAN.md summarizes
  it) is file protection, a precursor to identities other than SYSTEM:
  owners, protection codes, and ACLs checked on every access by the
  process's credentials (`internal/security`'s rule; `rms/access.go` and
  `utilaccess.go`, the one checked layer, `TestNoUncheckedAccess`; SET
  DEBUG PROTECTION), new files' profiles by VMS's inheritance, the
  default protection (`vax.sysgen.rms_fileprot`, `$SETDFPROT`) and
  `vax.sysgen.maxsysgroup`, SET PROCESS/PRIVILEGES, the `$PROTECTION` and
  `$UIC` grammar types, SET SECURITY and its older forms, SHOW SECURITY,
  DIRECTORY/SECURITY and `/ACL`, and the security services (`$CHKPRO`,
  `$GET_SECURITY`, `$SET_SECURITY` in `corevms`; SECURESHR's `$PARSE_ACL`,
  `$FORMAT_ACL`, `$CHANGE_ACL`, `$CHECK_ACCESS` in `internal/securertl`)
  with their macros; held to VMS 7.1 by `testdata/prot93`'s three rounds.
  Phase 94 (planned 2026-11-15, the plan accepted by the author the same
  day, its "The review"; done 2026-11-15; its "Where things stand" is the
  follow-up list, and PLAN.md summarizes it) is privileges, the second
  precursor to identities other than SYSTEM: every operation VMS guards
  with a privilege is a `PrivilegeRule` in `corevms/privrules.go` (its
  privileges, all or any, exempt modes, status, source), and every check
  names one through the gate (`requirePrivilege`, `requirePrivilegeAt`,
  `holdsPrivilege`; DCL's own commands through `CommandPrivilege` and
  `commandRules`, another process through `mayAffect`/`MayAffect`), traced
  by SET DEBUG PRIVILEGES; `TestNoUncheckedPrivileges` (nothing else reads
  `CurrentPrivileges` but the mask managers), `TestEveryServiceHasPrivilegeRules`
  (`serviceRules`), and `TestEveryPrivilegeRuleUsed`. Masks are 64 bits;
  logical name tables have owners and protections (`lnm/profile.go`),
  asked before SYSNAM or GRPNAM (`lnmTableAccess`); DEFINE, ASSIGN,
  DEASSIGN, and CREATE/NAME_TABLE are the services' work from supervisor
  mode (`corevms/dcllogicals.go`); SET PROCESS (`dclcmd/setprocess.go`),
  SET TERMINAL (`dclcmd/terminal.go`), and INSTALL (`dclcmd/install.go`;
  the known file list, `corevms/knownfiles.go`, and
  `Environment.StartImage`, the activator's last step, giving an installed
  image's IMAGPRIV); held to VMS 7.1 by `testdata/priv94`'s two rounds.
  Phase 95 (planned 2026-11-15, the plan accepted by the author the same
  day, its "The review"; done 2026-11-16; its "Where things stand" is the
  follow-up list, and PLAN.md summarizes it) is authentication: the
  authorization file (`internal/uaf`, below; `vax.authorization.file`,
  default `~/.govax/sysuaf.json`, made by `cmd/govax/authorization.go`
  before anything runs, `TestMain` giving tests a temporary one), held by
  the System (`corevms/authorization.go`); logging in (`--user`/`-u`;
  `corevms/login.go`'s `LoginRecord`, `System.BeginLogin`,
  `Environment.LogIn`, kept by the machine across INITIALIZE/MEMORY;
  `console.LogIn` picks the home, SYSTEM's SYS$MANAGER unless
  `vax.default.volume.directory` is configured; `dclshell/dcllogin.go`'s
  SYS$LOGIN, SYS$LOGIN_DEVICE, SYS$SCRATCH; the password, `checkPassword`,
  asked at a terminal or from `GOVAX_PASSWORD`); the login procedures in a
  session (`dclshell/dclloginproc.go`: the account's at level 1, SYLOGIN
  above it at level 2 through `procedureCommand.before`); AUTHORIZE
  (`internal/authorize`, below; the verb, MCR and RUN of
  SYS$SYSTEM:AUTHORIZE through `dclshell/authorize.go`'s
  `builtinUtility`; HELP from SYS$HELP:UAFHELP.HLB,
  `bootdata/files/uafhelp`); the system volume's owners and protections
  (`sysvol/profile.go`, set by Populate and Refresh, recorded in the
  manifest); SYLOGIN.COM (seeded) and ADDUSER.COM (supplied) in
  SYS$MANAGER; SET TERMINAL/NOECHO turning the host's echo off for DCL's
  terminal reads (`Interpreter.TerminalEcho`); held to VMS 7.1 by
  `testdata/uaf95`'s three rounds. Its doc's "Revisions" (2026-11-16):
  a name with no punctuation that is a logical name stands for its
  translation (`rms`'s `locateLogical`, so `@SYS$SYLOGIN` gets `.COM` on
  the translation), and `cmd/govax`'s `byteReader` shares a session's
  input between readline and DCL's terminal reads.
  Phase 96 (planned 2026-11-16, the plan accepted by the author the same
  day, its "The review"; done 2026-11-16; its "Where things stand" is the
  follow-up list, and PLAN.md summarizes it) is RAM disks: ODS-2 volumes in
  govax's own Go memory, DECram's MDcu names, no VMS probe (no DECram on the
  simh VAX; DEVIATIONS.md). ods2's `diskimage.MemoryImage` (v0.1.31: sparse
  64 KB chunks, views whose `Close` leaves the image); `rms/ramdisk.go`
  (`MountTable.ramDisks`: `DefineMemory` against a total limit,
  `MountMemory`, the volume kept across DISMOUNT, `ReleaseMemory` at the
  session's end); `dclcmd/ramdisk.go` (DEFINE/DEVICE of an MD name, CMKRNL,
  `vax.ramdisk.size` and `vax.ramdisk.limit`; MOUNT's `mountRAMDisk`, the
  label as MOUNT's second parameter, INCVOLLABEL; SHOW DEVICE/FULL's host
  memory); MOUNT's FILE no longer required by the grammar, the handler
  asking for it through `Context.AskParameter`. By the author's choice the
  supplied SYSTARTUP_VMS.COM makes MDA0: (SCRATCH) and SYLOGIN.COM each
  account's MDA0:[username] as SYS$SCRATCH (`TestScratchRecipe`).
  Phase 97 (planned 2026-11-16, the plan accepted by the author the same
  day, its "The review"; done 2026-11-16; its "Where things stand" is
  the follow-up list, and PLAN.md summarizes it) is host
  file access: `vax.host.sysprv`, when true, lets only a process
  whose current privileges include SYSPRV reach host files; off (the
  default), govax behaves as before and nothing is asked. One rule,
  `ruleHostFile` (`corevms/hostaccess.go`: `Environment.HostAllowed`,
  `HostCommandAllowed`); RMS asks it through `Session.HostAccess`, set by
  `UseSession`: `Locate` refuses a host location with a `DeniedError`
  marked `Host` (shown as a protection refusal), `LocateOutput` the same
  for a file made, `Side` places a name unchecked, `MayUseHost` is the
  check alone. EXE$OPEN, SAVE/ROM and NVRAM, SPAWN/HOST, MOUNT, and
  INITIALIZE/CONTAINER ask it themselves; `TestNoUncheckedHostAccess`
  (`corevms/hostunchecked_test.go`) holds every host open, create, or run
  under `internal` to a list of reasons. Configured places (`--path`,
  `vax.library`, the system's own files) and EDIT's editor aren't checked.
  Phase 98 (planned 2026-11-16, the plan accepted by the author the same
  day, its "The review"; done 2026-11-16; its "Where things stand" is the
  follow-up list, and PLAN.md summarizes it) is batch queues: a queue manager in
  Go, batch queues, SUBMIT, and batch jobs as detached processes, with
  `$SNDJBC` and `$GETQUI`; subtask 2 is the probe, `testdata/bat98`, two
  rounds on VMS 7.1 (its doc's A.4), and subtask 3 (2026-11-16) the
  definitions: `SJC$`, `QUI$`, and `JBC$_` in `vmsdef` and the macro
  library, the JBC messages (`vmsdef/jbcmessages.go`; a facility's shared
  message numbers are the system messages under its name,
  `sharedMessage`), and the four service macros, held to VMS by round 10
  of `testdata/mp/macros`; subtask 4 (2026-11-16) the database,
  `internal/jobqueue` (below), `vax.queue.file` (default
  `~/.govax/qman.json`, checked by `cmd/govax/queuefile.go` before
  startup, its path `Machine.QueueFile` and `System.QueueFile`); subtask 5
  (2026-11-16) queue protection: `security/queue.go`'s `CheckQueue` and
  `CheckJob` (M implies R, S, D; the code's R and D reach only one's own
  jobs, an ACE's every job), `corevms/queueaccess.go` (the QUEUE security
  class, `QueueAccess`, `JobAccess`, `ruleQueueOperator`), SET and SHOW
  SECURITY/CLASS=QUEUE (`dclcmd/queuesecurity.go`), held to the probe's
  matrix by `TestBat98ProtectionMatrix`;
  subtask 6 (2026-11-16) the manager and queues: `corevms/queues.go`'s
  `QueueManager` (the session's, kept across Systems by the machine; it
  runs here while the session holds the manager's lock, `managerHere`),
  `queueops.go` (create, start, stop, set, delete, and SHOW's views, each
  checked in VMS's order), `$SNDJBC`'s queue functions (`sndjbc.go`), and
  DCL's START/STOP/SHOW QUEUE/MANAGER, INITIALIZE/QUEUE, START, STOP, SET,
  DELETE, and SHOW QUEUE (`dclcmd/queues.go`, `showqueue.go`), held to
  the probe's QUEUES section by `TestQueueCommandsOracle`;
  subtask 7 (2026-11-16) jobs not yet run: `corevms/jobops.go`
  (`SubmitJob`, `AlterJob`, `DeleteJob`, `EntryViews`; the job's files by
  `rms/jobfiles.go`'s `Session.JobFiles`), `$SNDJBC`'s job functions
  (`sjcJobItems`), and DCL's SUBMIT, SET ENTRY, SHOW ENTRY, DELETE/ENTRY,
  and SHOW QUEUE's jobs (`dclcmd/jobs.go`), held to the probe's JOBS ON
  A STOPPED QUEUE by `TestJobCommandsOracle`;
  subtask 8 (2026-11-16) the batch job: `corevms/batch.go` (the job
  controller in Go: `settleJobs` after every change, `updateJobs`, starting
  a job as a detached process logged in by `BeginLogin`/`LogIn` through
  `$CREPRC`'s code, `CreateRequest.jobController`; its log made by the
  process as its user; `completeBatchJob` at its deletion, Finish,
  /NOKEEP, /DELETE, /NOTIFY; the /AFTER timer in `nextTimer` and
  `pollQueueTimer`; `checkCPULimit`, SS$_EXCPUTIM; SYNCHRONIZE's `jobEnd`s;
  `AbortJob`, `$SNDJBC`'s ABORT_JOB and SYNCHRONIZE_JOB), DCL's batch mode
  (`dclshell/dclbatch.go`: the login procedures, then each file at a level
  counted as 0, `Shell.batchBase`, verify, the end), SYNCHRONIZE
  (`dclshell/dclsync.go`), STOP/QUEUE/ENTRY, F$MODE and JPI$_MODE BATCH,
  TYPE of a wildcard under headings; held to the probe's RUNNING JOBS to
  ORDER and THE JOB'S VIEW by `internal/console/batch_test.go`;
  subtask 9 (2026-11-16) `$GETQUI` and `F$GETQUI`: `corevms/getqui.go`
  (the functions, each access mode's context, the items by object at
  their sizes; `Job.Account`), `getquitext.go` (F$GETQUI's item names,
  forms, and Booleans; `FormDelta`, `FormOwnerUIC`), and
  `dclshell/dcllexqueue.go`; held to round 2 by `TestGetquiOracle`
  (BAT98Q run on govax) and to THE JOB'S VIEW and the matrix's cases 5
  and 6;
  subtask 10 (2026-11-16) restart and the session's end: the manager
  started as a session starts (`Console.ResumeQueueManager`), and taking
  its lock recovers what the last session left (`System.startHere`,
  `recoverQueues`, jobqueue's `Recover`/`EndRuns`: queues stopped, jobs
  requeued as restarts if /RESTART, else QUERESET); a session's end ends
  its jobs that way (`EndSessionJobs`, from `Console.EndSession`), cmd/govax
  asking first at a terminal (`confirmEnd`); a new System's orphans
  (`EndOrphanedJobs`); STOP/QUEUE/REQUEUE (`RequeueJob`), SET RESTART_VALUE,
  a restart from its file (`Job.File`), /RETAIN=UNTIL's expiry, and the
  SYSTARTUP_VMS.COM block; held to RESTART and the probe's reboot by
  `internal/console/batchrestart_test.go` and `TestBatchLaterSectionsOracle`;
  subtask 11 (2026-11-16) end to end, `cmd/govax/batche2e_test.go`'s
  `TestRun_batchEndToEnd` (five sessions as SYSTEM and two ADDUSER.COM
  accounts: a nightly job resubmitting itself, a failing one retained,
  one restarted after govax ends, a group's protected queue), with WAIT
  through `HostIdle` and `pollQueueTimer` there; subtask 12 (2026-11-16)
  the close-out: MANUAL.md's 6.7 "Batch queues" (6.7 to 6.9 now 6.8 to
  6.10), VAX-VMS-INTERNALS.md's 7.16, FORTRAN's `$QUIDEF`, `$SJCDEF`, and
  `$JBCMSGDEF` (`TestFortranQueues`).
  Phases 99–111 (planned 2026-11-17, the plan accepted by the author the same day; Phase 112, Fortran 95, a go; Phase 113, the errata) are the
  Fortran 90 program: `PHASE-99 - Fortran 90.md`'s Part A is the survey,
  Part B the decisions, Part C the phases, each later phase a skeletal doc.
  Fortran 90 (ISO/IEC 1539:1991; `Fortran90.txt` and `Fortran 90
  Handbook.txt` beside their PDFs in `~/Documents/Technical Doc/VMS/`)
  joins VAX FORTRAN in the same compiler; `/F90` (default for free form,
  `.F90` files) settles only the texts the two read differently (`"`,
  `TYPE name`, the new intrinsic names), and nothing old changes under
  `/NOF90` (`TestNoF90Unchanged`). Run-time arrays are VMS NCA descriptors;
  modules write `name.F90$MOD` files of our own form. No reference compiler:
  the standard is the target, gfortran a witness.
  Phase 99 (done 2026-11-17) is the groundwork: `/[NO]F90` and
  `/SOURCE_FORM` (`.F90` free form, INCLUDE files by their own type;
  OPTIONS's `/F90` written in full), free source form (`source/free.go`),
  the new tokens and free form's blank rules (`lex`: `checkBlanks`,
  `keywordBlanks`), every new statement recognized and NOTIMPL by name
  (`lex/f90stmt.go`, `parse/f90.go`'s `ast.PendingStmt`, `sema/notimpl.go`),
  named ENDs compiled, a FORMAT's `"…"` under `/F90` given to FTNRTL with
  apostrophes (`format.Apostrophes`), and the corpus, `testdata/fortran90`;
  MANUAL.md's 14.13 and FORTRAN-INTERNALS.md's section 24.
  Phase 100 (done 2026-11-17; its "Where things stand" is the follow-up
  list) is declarations and kinds: sema's scope chain (`sema/scope.go`, a
  statement function's definition a scope of its own), `::` declarations
  with attributes and `=` values (`sema/attrtable.go`, the standard's
  constraints as one table; INTENT, OPTIONAL, and TARGET recorded only),
  kinds as byte sizes (`sema/kinds.go`, `Type.KindNumber`; selectors,
  kinds on constants, IMPLICIT with kinds), INTEGER(1) and COMPLEX(16) as
  new types (the IR's `Hexa`, FTNRTL's `FTN$DIVCH`, GSMATCH 1,20), the kind
  and inquiry functions answered when compiling (`sema/inquiry.go`,
  `vaxfloat/model.go`), KIND= on the conversions and keyword arguments to
  intrinsics (`sema/intrinsickeys.go`); `testdata/fortran90`'s `precise.f90`
  is a portable program, `forms.f90` every declaration form;
  MANUAL.md's 14.13 and FORTRAN-INTERNALS.md's section 25.
  Phase 101 (done 2026-11-17; its "Where things stand" is the follow-up
  list) is control constructs: construct names on DO, IF, and SELECT CASE
  (`sema/constructs.go`: names on the stack of open constructs, WRONGNAME,
  MISSINGNAME, NAMEDEND, DUPCONSTRUCT, NAMECLASH; cross reference rows),
  DO with no loop control (a `sema.DoWhile` with no `Cond`), EXIT and
  CYCLE resolved by sema to their loop (`sema.LoopExit`) and lowered to
  each loop's exit and next-pass blocks (`ir/lowerloops.go`; a counted
  DO's step code a block of its own only for a CYCLE), and SELECT CASE
  (`sema/selectcase.go`: the `Select` node, CASEOVERLAP on folded values,
  CASENEVER, CASEBYTE; `ir/lowerselect.go`: LOGICAL a branch, INTEGER a
  CASEL table, binary search, or chain by `caseForm`, CHARACTER a chain
  or search of `CharCmp`s; `ir.Switch.Base`); a jump to END IF from any
  block or outside, under both `/F90` settings; a constant format's
  `"…"` given to FTNRTL with apostrophes (`sema/io.go`'s
  `constantFormat`); `testdata/fortran90`'s `selects`, `tokens`,
  `loops`, `cases`, and `examples` (the standard's 8.1 examples);
  MANUAL.md's 14.13 and FORTRAN-INTERNALS.md's section 26.
  Phase 102 (done 2026-11-17; its "Where things stand" is the follow-up
  list) is arrays as values: the parser's one form for `X(...)`, sema
  deciding substring or section (`sema/sections.go`); shapes on expressions
  (`sema/shape.go`, `exprBase.S`; `value` the scalar context, `arrayValue`
  where arrays may stand; NOTCONFORM); overlap (`sema/overlap.go`'s
  `ArrayOrder`: apart, the same element, ordered loops, or a temporary,
  `$An`, of a size known when compiling, else NOTIMPL naming Phase 104);
  the scalarizer (`ir/lowerarray.go`: a nest of counted loops, leftmost
  innermost, each leaf's element a sema expression over index symbols,
  `$In`, bound in `lowerer.bound`; `sema/elements.go`'s `Scalarize`);
  vector subscripts; `ArrayConst`, array PARAMETERs, RESHAPE of constants,
  constructors (`sema/constarray.go`, `constructor.go`,
  `ir/lowerctor.go`); elemental intrinsics on arrays and MERGE; the
  reductions and inquiries, MATMUL and TRANSPOSE (`sema/arrayfuncs.go`,
  `ir/lowerarrayfunc.go`); WHERE (`sema/where.go`, `ir/lowerwhere.go`);
  arrays in I/O lists an element at a time; `/CHECK=BOUNDS` and FTNRTL's
  `FTN$NOTCONFOR` (GSMATCH 1,21); `testdata/fortran90`'s `arrays`,
  `overlap`, `vectors`, `constants`, `elements`, `reduce`, `where`,
  `arrayio`, `matrix`, `stats`, and `smooth`, which found CMP's N wrong on
  overflow (`internal/cpu/condcodes.go`'s `compareCodes`); MANUAL.md's
  14.13 and FORTRAN-INTERNALS.md's section 27.
  Phase 103 (done 2026-11-18; its "Where things stand" is the follow-up
  list) is procedures and interfaces: the parser's nested units
  (`parse/units.go`'s `unitStack`; `ast.Unit.Contains`,
  `ast.InterfaceBlock`, `ast.DefinedOp`; `A.B.C` a field only after a
  RECORD's name, `recordScope`); internal procedures (`sema/internal.go`:
  a host analyzed in four steps so a name the host uses anywhere is the
  host's; `HOST.INNER` at a local label; a host's dummies through ENTRY's
  `$An` cells, a frame host's cells through its FP as a hidden last
  argument in R10; `opt`'s `HostRegion` and `Cell.Reached`); interface
  blocks (`sema/interface.go`: bodies as hostless scopes; INTERFACEDIFF,
  EXPLICITREQ, `/WARNINGS=ARGUMENT_CHECKING`) and `checkInterface` for
  every explicit interface; keyword and OPTIONAL arguments, PRESENT
  (`sema/optional.go`'s `argumentOrder`, 0 for one left out;
  `ir/loweroptional.go`: each OPTIONAL dummy through a cell its entry fills
  only if the argument count reaches it, so VMS's shorter lists work) and
  INTENT (`sema/intent.go`: INTENTIN, INTENTOUTREF); generic names
  (`sema/generic.go`: chosen when compiling by exact type, kind, and rank,
  else the intrinsic the name extends; 14.1.2.3's rules) and defined
  operators and assignment (`sema/operators.go`: an intrinsic operator
  extended only where the standard gives no meaning, or only DEC does);
  `testdata/fortran90`'s `internal`, `hosts`, `recurhost`, `autohost`,
  `interfaces`, `optional`, `generics`, `operators`, `hostopt`, `numbers`,
  and `modules/shortlist`; MANUAL.md's 14.13 and FORTRAN-INTERNALS.md's
  section 28.
  Phase 104 (done 2026-11-18; its Part A the survey, accepted by the author
  2026-11-18, with a revised subtask list, A.4; its "Where things stand" is
  the follow-up list, and PLAN.md summarizes it) is dynamic arrays: subtask 2
  (2026-11-18) is allocatable arrays (`sema/allocate.go`: `Dim.Deferred`,
  `Symbol.Allocatable`, `Allocate`, `Allocated`; `ir/lowerallocate.go`: each
  is its own class NCA descriptor cell, `ir.ClassNCA`, an element A0 plus
  strides; `opt.AllocatedRegion`; FTNRTL's `ftn_alloc.mar`, GSMATCH 1,22 (1,23 with 4c's `FTN$GET_TEMP`, 1,24 with 5b's `FTN$BADARRDESC`);
  `testdata/fortran90/allocs.f90`); subtask 3 (2026-11-18) is allocation
  status: STAT= (`sema.Allocate.Stat`, a failure's FOR number, the statement
  stopping at its first), and a subprogram's unsaved allocatables deallocated
  at every return and marked unallocated at every entry
  (`Symbol.FreedAtReturn`; `ir`'s `freeAllocatables`, `clearAllocatables`;
  `testdata/fortran90/allocstat.f90`, `allocvms.f90`); subtask 4a (2026-11-18)
  is automatic arrays (`Symbol.AutomaticObject`, its storage a class A
  descriptor; `sema/arrays.go`'s `boundFunction`, SIZE/LBOUND/UBOUND/LEN and
  integer elementals in bounds; the IR's `StackAllocate` and `StackRelease`;
  `ir/lowerautomatic.go`; array temporaries renamed `$Wn`;
  `testdata/fortran90/autos.f90`); 4b (2026-11-18) is CHARACTER lengths that
  aren't constant (`sema/charlength.go`: `Symbol.LengthExpr`, `LengthValue`,
  `PassedLength`; an automatic scalar's storage a class S descriptor; LEN of
  an array; `ir/lowerlength.go`: a dummy's length in a `LengthCell`, `$Ln`;
  `testdata/fortran90/autolen.f90`); 4c (2026-11-18) is the scalarizer's
  temporaries of run-time size (`ir/lowertemps.go`: `runtimeTemp`, a class A
  descriptor cell `$Rn` among the adjustable arrays', on the stack up to 64 KB
  and from FTNRTL's `FTN$GET_TEMP` past it, GSMATCH 1,23; the IR's `StackMark`;
  `endTemps` at the statement's end, `stmtCond` before a statement's branch;
  `ArrayOrder.CopyVectors` for `IV(IV)`; CHARACTER values of run-time length
  hoisted or built per element; `Constructor.LengthOf`;
  `testdata/fortran90/rtemps.f90`); subtask 5a (2026-11-18) is assumed-shape
  dummies (`Dim.AssumedShape`, `Symbol.AssumedShape`; `sema/shaped.go`: `argsTo`
  and `shapedArg` mark an assumed-shape dummy's actual, a whole array or a section,
  `Arg.Shaped`, through an explicit interface, EXPLICITREQ without one;
  `ir/lowershaped.go`: each entry point copies the caller's class NCA descriptor into
  the dummy's `$Bn` cell with its own lower bounds, `computeShaped`; an element is A0
  plus every subscript times its stride; a caller builds a descriptor per call,
  `buildNCA`, `sectionNCA`; `testdata/fortran90/shaped.f90`, `shapes.f90`); subtask 5b
  (2026-11-18) is such actuals that aren't arrays where they are: `sema`'s
  `argValue` keeps array values (`Arg.expression`), `shaped` marks them and
  `Described` says which go through a temporary (`ir`'s `valueTemp`, never copied
  back) and which are described in place (a substring of a section too,
  `substringOf`); an OPTIONAL dummy passed on as absent (`optionalNCA`); generics
  deciding after the choice; the entry copy reading a class A descriptor's
  multipliers, and under `/CHECK=BOUNDS` `checkDescriptor`'s BADARRDESC (FTNRTL's
  `FTN$BADARRDESC`, GSMATCH 1,24); `testdata/fortran90/shapeargs.f90`,
  `internal/console`'s `TestFortranShapedFromMACRO`. Subtask 6 (2026-11-18) is
  sections and expressions to old dummies (`sema/sequence.go`: `sequenced` marks
  `Arg.Sequence` and `CopyBack`, `Contiguous` the compiling-time rule;
  `ir/lowersequence.go`: a contiguous section's first element, a whole
  assumed-shape array or a section of one tested by its strides when the program
  runs, `testedSequence`, anything else through `valueTemp`'s temporary, copied
  back after the call by `args`' copy backs, `copyBack`; a CHARACTER one by a
  class A descriptor; an assumed-shape array as a run-time format, an internal
  file, or ENCODE's or DECODE's buffer the same way, `ioFinish`'s `backs`;
  `holdingAfter`, a fix, keeps an earlier argument's dynamic string past a copy's
  loops; `testdata/fortran90/seqargs.f90`, `seqvms.f90`). Subtask 7 is array-valued
  functions and run-time CHARACTER lengths, in three parts: 7a (2026-11-18) values
  of a shape known when compiling (`sema/arrayvalue.go`: a function's value given
  dimensions, `Symbol.HiddenValue`, `funcRef` giving each reference its explicit
  interface's shape, `checkArrayValue`, EXPLICITVALUE, STARARRAY, INTERFACEDIFF of
  the value; an array-valued `FuncRef` a scalarizer leaf, computed before the loops
  into a temporary by `ir`'s `callArrayFunction`; `testdata/fortran90/values.f90`);
  7b (2026-11-18) values of a run-time shape (the value an automatic array
  of the function's own class A cell, its storage from FTNRTL's
  `FTN$GET_TEMP`, the caller's class NCA descriptor written whole at entry,
  `ir/lowervalue.go`'s `publishValue`; each reference a `$Gn` cell read as
  an allocatable array's, `sema.NewValueArray`, called once per statement
  and freed at its end; `testdata/fortran90/ramps.f90`, `rampvms.f90`,
  `internal/console`'s `TestFortranValueFromMACRO`); 7c (2026-11-18)
  run-time CHARACTER lengths (`sema.FuncRef.Made`; a scalar a dynamic
  string in the caller's class D descriptor, `madeString`/`madeText`, an
  array's length its NCA's first word) and ENTRY in array-valued functions
  (`checkEntryValues`, ENTRYVALUE, ENTRYMAKE; every name the value's one
  cell; `testdata/fortran90/madetext.f90`). Subtask 8 (2026-11-18) is
  the transformational intrinsics, SPREAD, CSHIFT, EOSHIFT, PACK, UNPACK,
  RESHAPE of values, and reductions by a run-time DIM= (`sema/transform.go`,
  `ArrayFunc.Transformed`; `ir/lowertransform.go`, each computed whole into
  a temporary, once per statement; `testdata/fortran90/transform.f90`).
  Subtask 9 (2026-11-18) is programs end to end (`solver.f90`, `sieve.f90`,
  `sorter.f90`) and the debugger reading descriptors (`dbgtable.Described`,
  `debugger/fortran.go`'s `describedBase`; DBG-W-NOTALLOC), and subtask 10
  (2026-11-18) the close-out, FORTRAN-INTERNALS.md's section 29.
  Phase 105 (done 2026-11-18; its Part A the survey, accepted by the author
  2026-11-18, with the subtasks revised, A.4; its "Where things stand" is the
  follow-up list, and PLAN.md summarizes it) is derived types, on Phase 82's
  STRUCTURE machinery: subtask 2 (2026-11-18) is definitions and objects
  (`ast.TypeDefStmt`, gathered by `parse/units.go`, `parse/derived.go`;
  `sema/derived.go`: a derived type a `Structure` with `Derived` and `Sequence`,
  `sema.Type.Struct` naming a record's structure, so `==` tells two apart;
  `TYPE(t)` declarations, IMPLICIT TYPE(t) resolved once the declarations are
  read, `TYPE(t) FUNCTION` lexed as a typed FUNCTION; a non-SEQUENCE type
  naturally aligned unless PACKED was given, `Alignment.RecordsGiven`, the
  command's explicit `/NOALIGN`; `%` a component selector after any reference,
  `ast.FieldRef.Percent`; class 1 names, TYPECLASH; the storage map's "Type"
  lines; `testdata/fortran90/types.f90`); subtask 3 (2026-11-18) is
  constructors, assignment, and operators (`sema/structvalue.go`: a constructor
  of constants a `Const` of the record type with `Parts` and its bytes in `Raw`,
  a PARAMETER's or an initial value (`Symbol.recordValue`, `valueInitials`), a
  constant's component folded; any other a `StructValue`, which
  `ir/lowerstruct.go`'s `buildRecord` builds a component at a time, in the
  target when `Assign.InPlace`; `sameType`, the standard's type equality, in
  assignment, `differ`, and INTERFACEDIFF; `operand` and `aggregateOperands`,
  NODERIVEDOP; the parser's `recordScope.component`, so `P .DIST. Q` stays an
  operation; `testdata/fortran90/structs.f90`); subtask 4 (2026-11-18) is
  arguments and results (a function of a derived type by header, type
  statement, RESULT, or IMPLICIT, the header's type found after the
  declarations, `Unit.headerType`; `TYPE(T) F` leaves F's class to its use;
  up to 8 bytes back in R0 and R1, the value's cell its room, `Symbol.room`,
  loaded whole and stored by the caller straight into a 1-, 2-, 4-, or 8-byte
  target or into a temporary, past 8 bytes a hidden argument,
  `ir/lowerresult.go`; TYPEARG, SEPARATEARG, SEPARATEFUNC, ENTRYDERIVED;
  `testdata/fortran90/results.f90`); subtask 5a (2026-11-18) is arrays in
  expressions and assignments (a field's list read as a name's, sema's
  `componentSubstring` making a stride-less triplet after a scalar field its
  substring; a `FieldRef` with a ranked part, `Ranked` and `Sections`, its
  element `At`, a leaf of the scalarizer, `ir`'s `prepareSections`; MULTIRANK;
  `sectionList` shared by sections and components; overlap's
  `componentRelation`; arrays of a type and of records whole, as sections,
  from a scalar, in constructors, MERGE, the transformational functions,
  TRANSPOSE, and the inquiries; array PARAMETERs of a type, arrays' initial
  values, `Symbol.recordValues`; constructors' array components from arrays,
  `fillComponent`; a constant's component never defined, `constantComponent`;
  `testdata/fortran90`'s `typearrays.f90`, `typevalues.f90`,
  `testdata/fortran/recarrays.for`); subtask 5b (2026-11-18) is arguments and
  the dynamic kinds (a ranked component to an assumed-shape dummy by a
  descriptor of the type's stride, `sectionNCA`/`describeSection` taking a
  FieldRef, `rankedStride`, `FieldRef.wholeRanked`; to an old dummy by a copy;
  arrays of a type and of records to both; allocatable, automatic,
  assumed-shape, and array-valued arrays of a type, and of records; records'
  ranks checked by `argumentMismatch`; `testdata/fortran90`'s `typeargs.f90`,
  `typedyn.f90`, `testdata/fortran/recdyn.for`); subtask 6 (2026-11-18) is
  COMMON, EQUIVALENCE, and DATA (`sema/seqtypes.go`: only SEQUENCE objects in
  COMMON and EQUIVALENCE, NOSEQUENCE, EQUIVCOMPONENT, the type classes by
  `equivalenceClasses`, numbers and characters one class, EQUIVTYPE;
  `sema/datatypes.go`: DATA's constructors, `dataRecordItem`, and component
  designators, `dataComponentSlots`; the parser's constant list reading a
  constructor; `testdata/fortran90`'s `seqtypes.f90`, `seqshare.f90`); subtask
  7 (2026-11-18) is I/O and NAMELIST (`sema/derivedio.go`: in a formatted list
  an object is its ultimate components, `sema.Components`, lowered by `ir`'s
  `objectItems`, an array of a type element by element; unformatted its bytes,
  past 65,535 a class A descriptor of bytes; a NAMELIST object an entity per
  component, `P%X`, after a header entity whose descriptor is class Z,
  `ir.ClassZ`, its length the object's entity count, FTNRTL's `ftn_namelist.mar`
  taking `%` in names and filling a whole object's components, `NEXT_PART`;
  `testdata/fortran90`'s `typeio.f90`, `typenml.f90`); subtask 8 (2026-11-18)
  programs end to end (`geometry.f90`, `stock.f90`, `accounts.f90`; a fix, a
  unary defined operator after a `)`, `parse`'s `unary`); subtask 9 (2026-11-18)
  the close-out, FORTRAN-INTERNALS.md's section 30.
  Phase 106 (done 2026-11-19; its Part A the survey, accepted by the author
  2026-11-18, with the subtasks revised, A.4; its "Where things stand" is the
  follow-up list, and PLAN.md summarizes it) is modules and separate
  compilation: every USE reads a module's text, from this compilation or its
  module file. Subtask 2 (2026-11-18) is modules and their data
  (`ast.UseStmt`, `ast.AccessStmt`, `parse/modules.go`; `sema/module.go`: a
  module's variables a common block of their own, `$MOD$M`, `moduleBlock`;
  `ir.Module`, no code; the text written by `sema/modwrite.go` and read by
  `sema/modread.go`'s `moduleFacts` and the compiler's own passes with
  `analyzer.reading`, MODFILEBAD; `sema/use.go`'s copies marked `Symbol.Use`,
  `Unit.UsedBlocks`; MODLATER, MODCYCLE, USEATTR, USECOMMON); subtask 3
  (2026-11-19) module procedures (`analyzeContained`; `Unit.LinkName`, M.P or
  `LongName`'s hashed form; LINK lines; MODULE PROCEDURE; generics and
  operators joined across USEs); subtask 4 (2026-11-19) access and association
  (`sema/access.go`: `moduleAccess`, `resolveAccess`, ACCESSTYPE, ACCESSPROC,
  ACCESSNML, ACCESSCOMPONENT, COMPPRIVATE; `useRequest`, ONLY and renames,
  `entityOrigin` and FROM lines, USEAMBIG only where referenced, MODSTALE);
  subtask 5 (2026-11-19) module files and the command
  (`dclcmd/fortranmodules.go`: `writeModuleFiles`, only when `sema.ModuleDigest`
  changes, never after an error; `fortranModules`, the `sema.ModuleFinder`;
  `/MODULE`, `/MODULE_PATH`, `FORT$MODULES`, MODNOTFOUND, FORMODULEDIR; the
  stamp, `sema.StampName`, codegen's `writeStamps`; MODFORMAT); subtask 6
  (2026-11-19) listings (`Symbol.UseText`, `Unmentioned`; `Unit.Path` M.P);
  subtask 7 (2026-11-19) programs end to end (`testdata/fortran90/modules`'s
  `compiles.txt`, `standard`, `polys`); subtask 8 (2026-11-19) the close-out,
  FORTRAN-INTERNALS.md's section 31.
  Phase 107 (done 2026-11-19; its "Where things stand" is the follow-up list,
  and PLAN.md summarizes it) is pointers: subtask 1 (2026-11-19) is the survey,
  its doc's Part A, accepted by the author the same day (Decision 12's
  storage confirmed; the aliasing rule as a `PointerRegion` by type class;
  "The author's answers"); subtask 2 (2026-11-19) scalar and character
  pointers (`sema/pointer.go`: `Symbol.Pointer`, `PointerSize`, a longword or a
  class S descriptor; `PointerAssign`, `Nullify`, `Associated`, NOTTARGET,
  POINTERTYPE, POINTERATTR; `checkPointers`' NOTIMPLs for later subtasks; a
  reference is a `Var`, which `ir/lowerpointer.go`'s `pointerTargetMem` reaches
  through the cell; frame pointers cleared at entry; `mayShare`'s pointer rule;
  `testdata/fortran90/pointers.f90`); subtask 3 (2026-11-19) array pointers
  (a class NCA descriptor, `Symbol.ArrayPointer`; `Symbol.Strided`, an
  assumed-shape dummy's or an array pointer's elements through every stride;
  `ir/lowerpointer.go`'s `arrayPointerAssign`, `describeTarget` over
  `fillNCA`, `copyDescriptor`, `arrayAssociated`; VECTORTARGET; a COMMON one's
  header written at `=>`, `commonHeader`; `A(::2)` parsed, `atColon`; an array
  pointer's elements `UnknownRegion` in `opt/places.go`;
  `testdata/fortran90/ptrarrays.f90`); subtask 4 (2026-11-19) ALLOCATE and
  DEALLOCATE of pointers (`ir/lowerallocate.go`'s `allocateArray` and
  `allocateScalar`; FTNRTL's flag bit 1, a pointer's block with an 8-byte header,
  a mark and its size, checked by DEALLOCATE, BADDEALLOC, FOR number 304; bit 2
  clears a block; `FTN$ALLOC_SCALAR` and `FTN$DEALLOC_SCALAR`, GSMATCH 1,25;
  `testdata/fortran90/ptralloc.f90`, `ptrallocvms.f90`); subtask 5a
  (2026-11-19) scalar pointer components and recursive types (`Field.Pointer`,
  a type naming itself only through one; `Structure.HasPointers`, POINTERPART,
  and `PointerOffsets`; POINTERRANKED; a FieldRef ending in one is a pointer,
  `FieldRef.IsPointer`, and one going through one loads each address in turn,
  `ir`'s `fieldPlace`, `pointerOf`; ALLOCATE and DEALLOCATE of components,
  `ast.AllocObject`; constructors' targets; FTNRTL's clear bit for such
  types, frame and automatic records cleared at entry, `clearRecords`;
  `baseSymbol` through a pointer component its `Field.reached`;
  `testdata/fortran90/ptrcomps.f90`, `ptrclear.f90`); subtask 5b (2026-11-19)
  array pointer components (`Field.Rank`, a class NCA descriptor in the record;
  `sema/pointercomp.go`: each reference to one, `H%V`, a symbol of its own with
  `Symbol.Component`, read as a named array pointer, `componentKey` by scope and
  text; ALLOCATE's bounds in the list, `allocBounds`; `ir`'s located cells,
  `Cell.At`/`Base`, `componentCell`, resolved by `ir/locate.go`'s
  `resolveLocated` before the optimizer; INTENT(IN) and pointer components fixed,
  `pointerHome`; `testdata/fortran90/ptrcarr.f90`); subtask 6a (2026-11-19)
  pointer dummies (the address of the caller's own pointer storage; `Cell.Arg`,
  a located cell at an argument's address; POINTERARG; `testdata/fortran90/ptrdum.f90`);
  subtask 6b (2026-11-19) pointer results (`sema/pointerresult.go`: `FuncRef.Pointer`,
  `=> F(X)`, EXPLICITPOINTER; a scalar's address in R0, a CHARACTER one's
  descriptor in R0 and R1, an array one's descriptor through the hidden argument,
  cleared at entry, `clearPointerResult`; the caller's reference a pointer of the
  statement's, `ir`'s `pointerValue`; `testdata/fortran90/ptrres.f90`); subtask 7
  (2026-11-19) the optimizer's aliasing rules (`sema/pointerclass.go`'s
  `PointersMayMeet`, type classes; each place reached through a pointer marked
  `ir.Mem.Pointee`, a located cell's `Cell.Pointee`; `opt/places.go`'s
  `PointerRegion`, conflicting only with a pointer place of a class that may meet,
  a place overlapping such a TARGET, `Place.Targets` from `findTargets`, COMMON but
  a module's block, and the unknown; `opt`'s `pointers_test.go`;
  `testdata/fortran90/ptralias.f90`, `ptrequiv.f90`); subtask 8 (2026-11-19)
  programs end to end (`testdata/fortran90`'s `ptrstd.f90`, the standard's examples,
  `sparse.f90`, and `modules/concord`, a list and a tree in modules; fixes: a bound
  from a dummy's component, `D%N`, `sema`'s `boundComponent`; a defined operation's
  and assignment's array operands, `operandsTo`, `definedValue`; ASSOCIATED of a
  pointer function's value, `pointerFunctionValue`); subtask 9 (2026-11-19) the
  close-out, FORTRAN-INTERNALS.md's section 32.
  Phase 108 (done 2026-11-19; its Part A the survey, accepted by the author the
  same day, "The author's answers"; its "Where things stand" is the follow-up list,
  and PLAN.md summarizes it) is the rest of the intrinsic procedures, each a row of
  sema's one table, each reference the cheapest of four forms: folded (the constant
  evaluator's code, `constfuncs.go`), in line, FTNRTL, or MTHRTL. Subtask 2 is the
  table's class and dummies columns (`readDummies`; `keywordSlots`, `dummiesOf`;
  `iKindFunctions` under `/F90`; the intrinsic subroutines' table, `intrinsicsub.go`;
  MVBITS elemental, `ir`'s `elementalCall`; FTN$BMVBITS, GSMATCH 1,26); 3 the
  character functions (`sema/charfuncs.go`, `ir/lowercharfuncs.go`: LEN_TRIM and
  one-character SCAN/VERIFY a loop in line, `search`; TRIM a substring; ADJUSTL,
  ADJUSTR, REPEAT, SCAN, VERIFY, INDEX_BACK FTNRTL's, `madeByRoutine`; BADREPEAT, FOR
  number 305; a declared zero length `Symbol.ZeroLength`, a run-time length of 0;
  `emptySubstring`; GSMATCH 1,27); 4 CEILING, FLOOR, MODULO in line (`wholeNumber`,
  `modulo`) and COMPLEX(16)'s functions and powers, `FTN$CHABS` to `FTN$CHPOW` over
  MTHRTL's H routines (GSMATCH 1,28); 5 the model functions (`sema/model.go`,
  `vaxfloat/model.go`, `ir/lowermodel.go`: EXPONENT and FRACTION in line, the rest
  `FTN$SCALE_F` to `FTN$NEAREST_H`, R11 at a format's parameters; GSMATCH 1,29); 6
  TRANSFER (`sema/transfer.go`, `ir/lowertransfer.go`: bytes into a temporary of the
  result's size, `moveFilled`, `rawMove`, the tail zero); 7 the subroutines
  (`sema/clocksubs.go`; `ftn_system.mar`'s DATE_AND_TIME, SYSTEM_CLOCK, RANDOM_F to _H,
  RANDOM_SEED, GSMATCH 1,30; `lnm/timezone.go`'s `SYS$TIMEZONE_DIFFERENTIAL`, the
  host's offset in seconds, read through LNM$FILE_DEV; the first seed 1234567); 8
  programs end to end (`testdata/fortran90`'s `textfmt`, `calendar`;
  `internal/console`'s `TestFTNRTLIntrinsics`, every new FTNRTL entry from MACRO;
  a constant's substring under `/F90`); 9 the close-out, FORTRAN-INTERNALS.md's
  section 33 and HELP STARTUP TIME_ZONE.
  Phase 109 (done 2026-11-20; its Part A the survey, accepted by the author
  2026-11-19, A.4 its subtasks; its "Where things stand" is the follow-up
  list, and PLAN.md summarizes it) is Fortran 90's I/O: subtask 2 (2026-11-19)
  is the F90 flag, control block bit 4 (`ir.ControlF90`), set for every data
  transfer statement of a `/F90` unit, under which FTNRTL reads a format as
  Fortran 90 does (B, EN, ES, `r/`, and `"…"` in run-time formats; G of an
  INTEGER, LOGICAL, or CHARACTER item as I, L, or A; `ftn_format.mar`'s
  `GENERAL`, PARSE's fifth argument), and the new edits (`format.Options.F90`;
  `C_B`, `C_EN`, `C_ES` after `C_Q`; `ftn_edit.mar`'s B, `ftn_float.mar`'s ES
  and `OUT_EN`; `testdata/fortran90/edits.f90`), and by the author's choice
  BLANK='NULL' for an internal file and an unopened unit under the flag
  (`UB_BLANK` 3, "ZERO by default", VAX's ZERO without it); subtask 3
  (2026-11-20) is COMPLEX(16) I/O in every kind of statement (sema's
  NOTIMPLs gone; FTNRTL's formatted, list-directed, and namelist modules
  take DSC$K_DTYPE_HC, list-directed `1PG42.33E4` per part, a field past
  81 bytes a record of its own; `testdata/fortran90/cplx16io.f90`); subtask 4
  (2026-11-20) is OPEN's ACTION=, POSITION=, DELIM=, PAD=, and
  STATUS='REPLACE' (govax's codes 49 to 52 and 5; a `$ERASE`, then a
  `$CREATE`), INQUIRE's answers to them and READ=, WRITE=, READWRITE=
  (codes 53 to 59), the unit block's `UB_ACTION`, `UB_DELIM`, `UB_PAD`,
  `UB_POSITION`, a READ of an ACTION='WRITE' unit FOR number 306,
  REAWRIFIL, and INQUIRE (IOLENGTH=) the compiler's own sum
  (`sema.IOLength`, `ir`'s `ioLength`; `testdata/fortran90/openings.f90`);
  subtask 5 (2026-11-20) is nonadvancing I/O: ADVANCE=, SIZE=, EOR=
  (`sema`'s `advanceSpec`, `checkAdvance`; control block bits 5 to 7,
  `ir.ControlNonadvancing`, `ControlEOR`, `ControlBadAdvance`; a run-time
  ADVANCE= by FTNRTL's `FTN$ADVANCE` and a `Switch` of three begin calls,
  GSMATCH 1,31; SIZE= a longword FTN$IO_END fills; -2 at an end of record),
  a record left open in the unit (`UB_OPENREC`, taken up by FTN$$FMT_START,
  ended by `FTN$$UNIT_FLUSH`, written as a prompt at a terminal READ by
  `FTN$$UNIT_PROMPT`), the left tab limit (`CTX_LEFT`), PAD='s padding for
  `/F90` statements (`FTN$$FMT_SHORT`), FOR numbers 307 to 310
  (`testdata/fortran90/advance.f90`); subtask 6 is in two parts, 6a
  (2026-11-20) list-directed and namelist forms under the flag: `"…"` and
  undelimited text in list-directed input (`ftn_listin.mar`), DELIM= on
  list-directed output (`ftn_listout.mar`'s `PUT_DELIMITED`) and namelist
  output, the unit's DELIM= 0 when not given (`UB_DELIM`), namelist's
  `&GRP` ... `/` both ways, read from column 1, and `"…"` values
  (`ftn_namelist.mar`'s `IS_END`, `TEXT_FORM`;
  `testdata/fortran90/listnml.f90`), and 6b (2026-11-20) sections and
  components in namelist names and arrays of derived types in groups
  (`sema/derivedio.go`'s `namelistRanked`: an entity under an array of a type
  is every element's, `NamelistEntity.Ranks`, a class NCA descriptor with
  constant strides, `ir.Descriptor.Strides`, a header's class Z pointing at
  its shape, `Descriptor.Shape`; FTNRTL's `DESIGNATOR` reads `PTS(2)%X` and
  `lo:hi:stride` under the flag into a walk, `ADDRESS`, and `NEXT_PART` fills
  objects level by level; `testdata/fortran90/nmlsect.f90`); subtask 7
  (2026-11-20) is items by descriptor: FTN$IO_ITEM hands a class NCA item to
  `ITEM_NCA`, which walks its strides and gives each element as class S
  (`ftn_statement.mar`), and the compiler passes one for a strided whole array, a
  section, or a ranked component of an intrinsic type (`ir/lowerio.go`'s
  `ncaItem`); a section as an internal file or ENCODE's or DECODE's buffer goes
  through `sequence` (`ioUnit`), VECTORFILE with a vector subscript
  (`testdata/fortran90/ioitems.f90`, `ioitemsvms.f90`); subtask 8 (2026-11-20) is
  programs end to end (`testdata/fortran90`'s `journal`, `wordcount`, `gradebook`,
  each the same on gfortran; every corpus program now also runs with paging on);
  subtask 9 (2026-11-20) the close-out, FORTRAN-INTERNALS.md's section 34,
  MANUAL.md's 14.13 "Edit descriptors" and 14.6's FTNRTL table, HELP FORTRAN.
  Phase 110 (done 2026-11-20; its Part A the survey, accepted by the author
  the same day, A.4 its subtasks; its "Where things stand" is the follow-up
  list, and PLAN.md summarizes it) is the compiler's tools on Fortran 90:
  subtask 2 `/STANDARD=F90` (`sema.Conformance`'s `Standard`, `F77`/`F90`, a
  unit judged by its `/F90` setting by default; each table row a text and its
  `source.Standards`, `extensions.add` flagging what the judged standard lacks;
  the walker into Fortran 90's statements and forms; source form under F90;
  ASSIGN's TO in free form, `assignTo`; the witness, `TestStandardF90Witness`
  over compare.py's `PROGRAMS90`); 3 `%FORT-I-OBSOLESCENT` (`extensions.obsolete`;
  the walk's by kind and node, sema's in `doVariable`, `endLoops`, `checkLabels`,
  `ioFormat`; a constant expression's intrinsics by `initRule`); 4 `/WARNINGS`
  (INTENTOUTREF at the use, `analyzer.mention`; a module's block not exempt from
  UNUSEDNAME; HOSTHIDDEN, `hostHidden`, under DECLARATIONS; UNREAD, `neverRead`,
  under UNUSED; `noteReadsToo`, `notePlace`); 5 listings (generic, operator, and
  assignment rows; `Symbol.Attributes`; `descriptor at`; no `$` names; an
  internal procedure's hosts' names, `Unit.hostNames`); 6 `/CHECK=POINTERS`
  (`ir.Guard`, `ir/lowerguard.go`; FTNRTL's `FTN$NOTASSOC` and
  `FTN$UNALLOCATED`, FOR numbers 311 and 312, GSMATCH 1,32); 7a the debugger's
  records and sections (`dbgtable`'s S and C lines, `REC:name`;
  `debugger/fortranref.go`'s `scanItem` and `fortranChain`), 7b pointers (`^`
  types, `follow`, `%DEBUG-W-NOTASSOC`), module and host names, and the routine
  break after the entry code (the B line, `routineStart`), 7c traceback lines
  (`dbgtable.TracebackMarker`, `internal/asm/fortranline.go`'s line records,
  `machine/traceline.go` under `/DEBUG`); 8 the optimizer (stepped addresses,
  the walker's `addresses` mode, `Cell.Points`; fusion, `sema/fusion.go`'s
  `Fusable`/`FusableWhere`, `ir/lowerfuse.go`, `ir.LowerWith`; `optfuse.f90`,
  `optstride.f90`); 9 the close-out, FORTRAN-INTERNALS.md's section 35, and a
  name typing an implied DO's variable exempt from UNUSEDNAME (`typesEntity`).
  Phase 111 (done 2026-11-22; its "Where things stand" is the Fortran 90
  program's follow-up list, and PLAN.md summarizes it) is the milestone:
  fcalc, a scientific calculator of 16 modules and 11,000 lines
  (`internal/fcalc`, below; `testdata/fcalc` its scripts), built
  `/G_FLOATING`; `TestFcalcMilestone` runs it in ten builds,
  `TestFcalcTools` and `TestFcalcDebugger` the compiler's tools and the
  debugger on it, `compare.py` on gfortran three ways; the VMS round,
  `testdata/f90r` (fcalc and the whole Fortran 90 corpus built by VMS 7.1's
  MACRO and LINK and run, `TestF90ROracle`, `TestF90RObjects`) and
  `testdata/tir111` (VMS MACRO's object records, `TestTIR111Objects`); the
  bugs it found fixed in subtasks 2a to 8a and the VAX's (a bare `.ASCII`,
  MACRO's repetition factors and LINK's `STO_Rx`, INITIALIZE/CONTAINER's
  `/HEADERS=` and `/DIRECTORIES=`); fcalc shipped (SYS$SYSTEM:FCALC.EXE,
  SYLOGIN's `FCALC`, HELP FCALC); MANUAL.md's 14.13 and Appendix E and
  FORTRAN-INTERNALS.md's section 36. At its close-out the author answered
  Phase 99's question 2 with a go, then widened Phase 112 into the Fortran
  errata. Its survey (2026-11-22, now `PHASE-113 - Fortran errata.md`'s
  Part A) is a whole to-do list of every gap VAX FORTRAN, Fortran 90,
  FTNRTL, MACRO, LINK, and the debugger left. At its review the author
  split the phase: **Phase 112 is Fortran 95** (`PHASE-112 - Fortran
  95.md`: FORALL, PURE and ELEMENTAL, `NULL()` and default initialization,
  nested WHERE, the intrinsic changes, zero widths, all under `/F90`; its
  subtask 1 a survey of the HP Fortran manual, gfortran `-std=f95` the
  witness, done 2026-11-22: its Part A, with the probes in `testdata/f95`,
  accepted by the author with every recommendation, "The author's answers"; subtask 2,
  done 2026-11-23, the syntax: PURE and ELEMENTAL prefixes, FORALL parsed
  (`lex/f95stmt.go`, `parse/f95.go`), named WHERE, END INTERFACE's name, and a unit's
  header recovered past unknown prefix words, UNRECPREFIX; subtask 3, done 2026-11-23,
  zero-sized explicit-shape arrays under `/F90`, each empty dimension kept as (1:0),
  `sema`'s `emptyDimension` and `Symbol.Empty`; subtask 4, done 2026-11-23, `NULL()` where a
  pointer's value goes, `sema/null.go`, and generics' pointer dummies given the pointer;
  subtask 5, done 2026-11-23, default initialization, `Field.Default`, `sema/defaults.go`'s
  `Unit.Defaults` set at each entry by `ir/lowerdefaults.go`, static objects' initial values,
  ALLOCATE's, and the module text; subtask 6, done 2026-11-23, PURE: `sema/pure.go`'s
  constraints, NOTPURE, PUREINTENT, PUREACTUAL, PURE interfaces, the module text's prefix, and
  specification functions in bounds and lengths; subtask 7, done 2026-11-23, ELEMENTAL:
  `sema/elemental.go`'s rules, a reference with arrays a `FuncRef` with `Elemental` set that
  `Scalarize` reaches into or a `Call` with `Shape`, generics' and operators' elemental
  specifics chosen only when none fits exactly, and elemental defined assignment with
  `Call.Order` in array assignments and WHERE, `ir`'s `maskedCall`; subtask 8, done
  2026-11-23, the FORALL statement, `sema/forall.go`: its indexes symbols of its own in a
  scope of the statement's, `Forall.Temporary` when the value or mask may read the target
  elsewhere than its own element, lowered by `ir/lowerforall.go` as a loop per index or two
  nests through temporaries of the index set's shape; subtask 9, done 2026-11-23, the FORALL
  construct, its statements in a construct on the analyzer's stack whose scope holds its indexes,
  nested FORALLs, WHERE, pointer and defined assignments, judged by the outermost's
  `finishForall` (`sema/forallorder.go`: each step over every level's indexes, a mask its steps
  change in a temporary, `Forall.MaskTemp`), lowered by `ir/lowerforall.go`'s levels; subtask 10,
  done 2026-11-23, WHERE in WHERE and masked ELSEWHERE, `Where.Masked`'s `MaskedArm`s and nested
  `Where`s in a block's `Body`, a `General` construct's every mask in a temporary computed when
  reached under its control mask, a chain of `whereMask`s, `ir/lowerwhere.go`'s `generalWhere`;
  F95ONLY retired; subtask 11, done 2026-11-23, the intrinsics: MAXLOC and MINLOC with DIM= as
  reductions in `ir`'s `reduce`, a positional LOGICAL second argument still the MASK
  (`keywordAt`), CEILING's and FLOOR's KIND= (`evaluator.wholeType` when folded), and CALL
  CPU_TIME, FTNRTL's `FTN$CPU_TIME_F` to `_H` over JPI$_CPUTIM, GSMATCH 1,33; subtask 12, done
  2026-11-23, FTNRTL's zero widths, I0, B0, O0, Z0 (`ftn_edit.mar`'s `ZERO_WIDTH`) and F0.d laid
  out in the record's room (`ftn_float.mar`'s `L_ZERO`), and namelist input's `!` comments
  (`FTN$$LI_SKIP` in a namelist READ), both only under the F90 flag; subtask 13, done 2026-11-23,
  `/STANDARD=F90` judging Fortran 95: its additions flagged only under F77 (FORALL, PURE, ELEMENTAL,
  NULL, CPU_TIME, zero widths, intrinsic subroutines' CALLs), Fortran 95's obsolescent list
  (`OBSOLESCENT`, now "in Fortran 95": the computed GO TO, statement functions, DATA among
  executables, CHARACTER*(*) functions, CHARACTER*n, fixed form once per file) and its deleted list
  (`DELETED`, `extensions.deleted`); cross references with PURE/ELEMENTAL and a row per FORALL
  index name (`forallRows`), NULL noted; the debugger unchanged, `TestFortran95Forms`;
  subtask 14, done 2026-11-23, programs end to end, `testdata/fortran90/modules/colony`, Conway's
  Life using every addition, gfortran the same; subtask 15, done 2026-11-23, the close-out:
  FORTRAN-INTERNALS.md's section 37, MANUAL.md's 14.13 "Fortran 95", HELP FORTRAN; the phase done
  2026-11-23, its "Where things stand" the follow-up list, and PLAN.md summarizes it),
  **Phase 113 is the errata** (its Part B the scope: the cheap
  Fortran 90 NOTIMPLs, LIB$INITIALIZE, STR$'s arithmetic, `USE
  STARLET_SSDEF`, MACRO's and LINK's gaps, housekeeping, and a VMS probe
  round at its end; done 2026-11-25: two VMS 7.1 sessions, with FORRTL
  rounds 3 to 3c and a debugger round, `testdata/err113`, `str113`,
  `svc113`, and `dbg113`, every answer now govax's; FORTRAN-INTERNALS.md's
  section 38; its "Where things stand" the follow-up list, and PLAN.md
  summarizes it), and **Phase 114 is `CONVERT=`** (`PHASE-114 - FORTRAN
  CONVERT.md`; done 2026-11-29, its "Where things stand" the follow-up list, and PLAN.md summarizes it; subtask 1, the survey, done 2026-11-29 and accepted by the author; subtask 2, the VMS run, done the same day (`$CVTDEF` and the `CVT$_` messages in `vmsdef`): VMS's FORRTL
  converts each floating item through LIBRTL's `CVT$CONVERT_FLOAT`, its probe `testdata/for114`; subtask 3, done the same day, the routine: `vaxfloat`'s foreign formats (`foreign.go`, `grid.go`: IEEE S, T, X, IBM, CRAY, and rounding in any mode) and `librtl/cvt.go`, every one of part C's 1,321 rows VMS's, `TestCVTConvertFloatAsVMS`; subtask 4, done the same day, part F on VMS's FORRTL over govax's routine, every case VMS's (`TestFor114Oracle`), and `for114x.mar`'s study of FLOCONFAI and a failing READ (`TestFor114XOracle`); LIB$SET_LOGICAL's SUPERSEDE for a new name, a Phase 57 rule from a second run's log, corrected; subtask 5, done the same day, FTNRTL: the unit's conversion, `UB_CONVERT`, from OPEN or `FOR$CONVERTnnn` (`ftn_open.mar`'s `FTN$$OPEN_CONVERT`), INQUIRE's answer, and `ftn_unformatted.mar`'s `CONVERT_ITEM` calling `CVT$CONVERT_FLOAT`, held to both parts by `TestFor114OnFTNRTL` (`for114f.mar` beside for88's `for88f.mar`); subtask 6, done the same day, direct and keyed I/O: round 2, `for114d.mar` (DEFINE FILE with `FOR$CONVERTnnn`, relative files, REWRITE, failing statements) on VMS's FORRTL over govax, `TestFor114DOracle`, and FTNRTL held to it by `TestFor114DOnFTNRTL`; subtask 7, done the same day, programs end to end, `testdata/fortran/convert.for` and `testdata/fortran90/convert.f90` (gfortran the same, `compare.py`'s `GNU90`), the manuals, and FORTRAN-INTERNALS.md's section 39; subtask 8, done the same day, the close-out with a VMS round, `testdata/ftn86`'s round 7 and `testdata/f90r`'s round 4 on VMS 7.1, every CONVERT build govax's; it found `recurast.for`'s SPINS REAL in one unit, now declared), and **Phase 115 the compiler's remaining NOTIMPLs** (`PHASE-115 -
  Fortran 90 NOTIMPLs.md`, split from Phase 113 at its survey's refresh, 2026-11-23); real FORTRAN debugger records are not planned.
  Phase 116 (planned and done 2026-11-25; its "Where things stand" is the
  follow-up list, and PLAN.md summarizes it) is DCL's DIFFERENCES, held to
  `testdata/dif116`'s two rounds on VMS 7.1: the engine `internal/diff`
  (below), the command `internal/dclcmd/differences.go` (names, the next
  lower version, the output file, the terminal's width, a user-mode
  SYS$OUTPUT), the DIF messages and statuses (facility 108,
  `vmsdef/difmessages.go`), and DCL's IVQLOC and MAXPARM as VMS's; the
  paging qualifiers left out by the author's choice.
  Phase 117 (planned and done 2026-11-25; its "Where things stand" is the
  follow-up list, and PLAN.md summarizes it) is SUMSLP, VMS's batch editor,
  as EDIT/SUM (EDIT/SLP govax's own synonym), held to `testdata/sum117`'s
  two rounds on VMS 7.1: the engine `internal/sumslp` (below), the command
  `internal/dclcmd/sumslp.go` (names, `/UPDATE`'s defaults, `/HEADER`'s VFC
  records through `rms.Session.CreateVFCFile`, `TT:` and `SYS$OUTPUT`
  shown at the terminal, `$STATUS` RMS's with the inhibit bit), the SUM
  messages (`vmsdef/summessages.go`), and MACRO/UPDATE
  (`dclcmd/macroupdate.go`; `/LIST`, `/OBJECT`, and `/UPDATE` positional on
  each source; the listing's audit trail, `internal/asm/update.go`). An item an old
  phase doc or DEVIATIONS.md still lists that a later phase did is marked
  where it was written, "*(Resolved in Phase N.)*" (the author's direction).
  Phase 118 (planned and done 2026-11-29, on the `readline` branch, the plan
  accepted by the author the same day, "The review"; its "Where things stand"
  is the follow-up list, and PLAN.md summarizes it; subtask 2 moved
  govax to `github.com/ergochat/readline`, raw mode govax's own `rawTerminal`,
  the prompt set through `promptKeys.setPrompt`; subtasks 3 to 5, done
  2026-11-29, the line discipline, `terminal_windows.go`, and the wiring,
  `consoleInput`, held to the author's Windows checklist) is the terminal on Windows: the
  pump's blocking `ReadConsoleW` left pending across readline's console
  mode changes loses the echo (its Part A); the fix is a Windows terminal
  layer (`terminal_windows.go`: one console mode, key events through a
  wait that consumes nothing, govax's own line discipline), not a readline
  swap; subtask 6 keeps the prompt histories in each account's SYS$LOGIN
  (`historyvol.go`) when `vax.console.history` is true, the host files in
  `~/.govax` otherwise; the WAIT fix, `Engine.ForgetCtrlC`, forgets a CTRL/C
  left from the last command.
  Phases 119–134 (planned 2026-11-29, the plan accepted by the author the
  same day; Phase 119, the groundwork, done 2026-11-30: the PLI command and
  the compiler's skeleton, the source pass, `internal/pli/source`, with
  `%INCLUDE` of files, GOVAX$PLIRTL's pipeline and the table of built-in
  images, `internal/builtinimage`, and `tools/testtimes`; its "Where things
  stand" is the follow-up list, and PLAN.md summarizes it; Phase 120, first
  light, done 2026-11-30: every pass but the preprocessor and the optimizer
  for a subset (FIXED BINARY and CHARACTER, assignment, IF, DO, PUT LIST),
  `internal/macgen`, GOVAX$PLIRTL's stream output, `testdata/pli`, PLI.md's
  chapters 2 and 13 and PLI-INTERNALS.md's section 4; its "Where things
  stand" is the follow-up list; Phase 121, the whole front end, done 2026-11-30 (its "Where things stand" is the follow-up list; PLI.md's chapter 5 and PLI-INTERNALS.md's section 5 describe it): its survey accepted 2026-11-30, every statement parsed to a node of its own, forms other PL/Is have reported as LEFTOUT, every declaration's words merged into an attribute set, `sema/attrs.go`'s `Attributes`, by one table of Table 7-3's attributes; a tree of blocks, the file block around the external procedures, every name found outward, `sema/scope.go`; each set completed by Table 8-1 after one table of the manual's conflicts, `sema/complete.go`, and EXTERNAL names' declarations held to agree; arrays, `sema/arrays.go`; structures, `sema/structures.go` and `refs.go`, members packed, references found by `Block.Resolve`; INITIAL lists, `sema/initial.go`'s `InitItem`s, entry code by `ir/lowerinitial.go`; `%REPLACE` by `internal/pli/prep`, on the lexer's tokens; every storage class, each variable's home, `sema/storage.go`, its program section and initial data, `ir/statics.go`'s `Static`s written by `codegen/statics.go`; programs end to end, `testdata/pli`'s `stock` and `calendar` and `testdata/pli/modules`, `TestPLIModules`; Phase 122, the preprocessor, done 2026-11-30 (its "Where things stand" is the follow-up list; PLI.md's chapter 4 and PLI-INTERNALS.md's section 6 describe it): `internal/pli/prep` on tokens, reading each file and `%INCLUDE` only when reached, every statement of Table 20-1 and function of Table 20-2, procedures with STATEMENT keyword arguments, text library modules, `/VARIANT`, the listing's record; `testdata/pli`'s `ppfib`, `activate`, `prepgen`, and `variants`, `TestPLIVariants`) are the PL/I program: `PHASE-119 - PLI support.md`'s Part A is the survey, Part
  B the decisions, Part C the phases, each later phase a skeletal doc. A
  `PLI` command compiles DIGITAL's VAX-11 PL/I (ANSI Subset G plus
  DIGITAL's extensions; *Programming in VAX-11 PL/I*, 1983, OCR text
  `~/Documents/Technical Doc/VMS/Programming_in_VAX-11_PLI_1983.txt`, and
  the *VAX-11 PL/I User's Guide*, 1980, `VAX-11_PL1_Users_Manual_1980.txt`,
  beside their PDFs; IBM's `IBM_PL1_Language_Standard.txt` only to settle
  what they leave ambiguous, never to add a feature) into an annotated
  MACRO-32 file, linked against GOVAX$PLIRTL.EXE (MACRO we write,
  `internal/plirtl`, entries `PLIG$`, never VMS PLIRTL's `PLI$`; condition
  values VMS's `PLI$_`, from PLIMSG.EXE by a probe). The compiler is
  `internal/pli` (a package per pass, a preprocessor pass of its own, its
  own IR and code generator; compiler messages `%PLIG-`), sharing only
  FORTRAN's MACRO writer and instruction list through `internal/macgen`.
  The milestone is PCALC, fcalc rewritten in PL/I (Phase 133). New PL/I
  tests run in parallel, no subtest over 30 seconds (`tools/testtimes`,
  `tools/README.md`: `go test -json` output in, the tests over a limit out).
  "PL/I" in prose, "PLI" in file names.
  Read the relevant phase doc
  before starting work on that subsystem, and extend its progress log as you go.
- `docs/MANUAL.md` — the user's manual (2026-10-20): what govax is, the command
  line and configuration, every DCL command, command procedures, MACRO, LINK,
  LIBRARY, RUN, the debugger, and internals. Its examples were run on govax; when
  a change alters a command, a message, or an example's output, update it too.
- `docs/FORTRAN.md` — the FORTRAN user's manual (chapter 14 of MANUAL.md until
  2026-11-29): the FORTRAN command, VAX FORTRAN and Fortran 90/95 as compiled,
  FTNRTL, the optimizer, the debugger on FORTRAN, and fcalc. A phase doc's
  "MANUAL.md's 14.n" is now FORTRAN.md's section n. Update it as MANUAL.md.
- `docs/PLI.md` — the PL/I user's manual (2026-11-29, a skeleton that grows
  with Phases 119–134): the PLI command, VAX-11 PL/I as compiled, GOVAX$PLIRTL,
  debugging, PCALC. MANUAL.md's 6.5 has only a short section pointing to it.
- `docs/PLI-INTERNALS.md` — a guided tour of the PL/I compiler and GOVAX$PLIRTL
  for readers new to compilers, a section per PL/I phase (as
  FORTRAN-INTERNALS.md is for FORTRAN).
- `docs/DEVIATIONS.md` — running log of suspected ISA/behavior fidelity issues found in
  the C source during porting (see "Bug-fixing policy" below).
- `docs/DEBUG-RECORDS.md` — a clean-room description of the debug symbol
  table (DST) format the author provided (Phase 29): record types,
  data symbols and descriptors, the line-number program, and source
  correlation. Usable freely as a reference, though it may have errors;
  check it against real MACRO's output.
- `docs/PERFORMANCE.md` — performance studies: the profiling method
  (`govax --cpu-profile FILE`, the `perf` configuration profile), and per
  workload the observations, ranked recommendations, and an implementation
  log of the fixes made.
- `docs/MODE-STACKS.md` — where VMINIT puts each access mode's stack, their sizes and
  page protections, and what was deliberately left unchanged.
- `docs/FORTRAN-INTERNALS.md` — a guided tour of the FORTRAN compiler and
  FTNRTL (Phase 74 on), for someone who wants to write a compiler for the
  VAX under VMS; each FORTRAN phase extends it. FORTRAN.md is
  the user's side.
- `docs/VAX-VMS-INTERNALS.md` — a standalone, tutorial guide to how govax
  is a VAX and gives a user-mode program VMS (Phase 92, Part A): a primer,
  the package layers and seams, the central structures, then the
  instruction set, memory, paging, processes, I/O, RMS and ODS-2, the
  crossing from VAX code to Go, and startup. It never cites a phase doc;
  when a change alters a mechanism it describes, update it too.

## Reference material

- `reference/eVAX/` — a full, read-only copy of the C source tree (imported via
  `git archive` from the upstream `tucats/evax` repo). This is the primary behavioral
  reference during conversion — read the corresponding C file before/while porting a
  subsystem. Do not edit it; if upstream changes, re-import.
- `reference/AUDIT.md` — the C project's own closed 32-vs-64-bit portability audit
  (root-cause `LONGWORD` typedef bug and its downstream fixes). Explains *why* certain
  things in the C source look the way they do; the fixes it documents are already
  present in `reference/eVAX/`.
- `reference/CLAUDE.md` — the C project's own CLAUDE.md, useful background on its
  architecture and gotchas (e.g. CR-only line endings in some files).
- `testdata/{asm,exe,rom,dcl}/` — fixtures pulled from the C repo's root
  (`.asm` sources, real VMS `.exe` binaries, `xdefault.rom`, `evax.dcl`/
  `vax.init`), organized by type for use in Go tests. `vax.help` used to have
  a second copy here too; it was consolidated into `internal/bootdata`
  (Phase 22), and became the help libraries' `.HLP` files in Phase 90.
- `testdata/mar/forth.mar` — a FORTH interpreter in MACRO-32 (RMS I/O,
  five psects, macro-built dictionary; Phase 36), run by `internal/console`'s
  `TestForth` tests; its VMS 7.3 object, listing, image, and map are in
  `testdata/mar/vax/`, and govax's match them.
- `testdata/mp/` — the multiprocessing program's programs and VMS runs
  (README.md): the milestone (`msparent.mar`, `mschild.mar`), probes 1 to
  5, the definition probes (`defs`), the system service macro probes
  (`macros`, rounds 1 to 8; round 8, `$PURGWS`, ran from `testdata/pg63`'s
  volume), and each VAX run's exchange scripts
  (`run46`, `run48`, `final`); `vax/` directories hold VMS's output.
- `testdata/dcl50/` — Phase 50's VMS probe of DCL (README.md): symbol
  substitution, expressions, `@`, and statuses, as a command procedure
  run with SET VERIFY; `vax/probe50.log` is VMS 7.3's log, which
  `TestProbe50Oracle` replays. Round 2 (`probe50v.com`,
  `vax/probe50v.log`, `TestProbe50VOracle`) is verification, and round
  3 (`probe50i.com`, `vax/probe50i.log`, `TestProbe50IOracle`) SYS$INPUT,
  DECK, and EOD. Round 4 (`probe50f.com`, `vax/probe50f.log`,
  `TestProbe50FOracle`; the interactive `probe50q.com`,
  `vax/probe50q.log`, `TestProbe50QOracle`) is DCL's file I/O. Round 5
  (`probe50t.com`, `vax/probe50t.log`, `TestProbe50TOracle`; the
  interactive `probe50y.com`, `vax/probe50y.log`) is statuses, flow, the
  lexical functions, subprocesses, STOP, and Ctrl/Y. Round 6
  (`probe50a.com`, with `probe50b.com` and `probe50c.com`,
  `vax/probe50a.log`, `TestProbe50AOracle`; the lines typed at the
  terminal, `vax/probe50a-term.log`, `TestProbe50ATerminal`; Phase 51's
  subtask 1) is what round 5 left open. Since Phase 51 the round 4 and 6
  oracles compare DELETE's, DIRECTORY's, and DUMP's output too, on a
  volume with VMS's 3-block clusters (`mountClusteredContainer`), file
  IDs and times masked (`maskVolumeDetails`).
- `testdata/lib53/` — Phase 53's probe of LIBRTL's instruction routines
  (README.md): `gen.go` writes `lib53.mar` (132 cases, each under a
  handler that tells a signaled condition from a returned status), and
  `vax/lib53-vax.txt` is VMS V7.1's output, which `TestLib53Oracle`
  matches line for line.
- `testdata/lib54/` — Phase 54's probe of LIBRTL's string and conversion
  routines (README.md): `gen.go` writes `lib54.mar` (143 cases; JSB
  cases show R1 to R6, the translation tables are dumped), and
  `vax/lib54-vax.txt` is VMS V7.1's output, which `TestLib54Oracle`
  matches line for line but for `expectedLib54Differences` (the
  dynamic-string JSB entries' heap registers).
- `testdata/lib55/` — Phase 55's probe of LIBRTL's jackets, item
  routines, allocators, timers, and protection text (README.md):
  `gen.go` writes `lib55.mar` (216 cases), `lib55.com` (which defines
  `LIB55_DISK`), and `exchange.cmd`; values that vary from run to run
  print on `  ~` lines, whose names alone are compared, and SHOW_TIMER's
  line is also shown with its digits made 9s. `vax/lib55-vax.txt` is
  VMS V7.1's output, which `TestLib55Oracle` (a twin of the exchange
  volume on DUA1, NLA0:, SYS$LANGUAGE ENGLISH) matches line for line
  but for `expectedLib55Differences`.
- `testdata/lib56/` — Phase 56's probe of LIBRTL's date and time
  routines (README.md): `gen.go` writes `lib56.mar` (426 cases; times
  shown as `$ASCTIM` writes them, the formatting names defined by the
  program a case at a time), `lib56.com` (which runs LIB$DT_STARTUP
  when the predefined formats are missing, its own lines not echoed:
  they are DIGITAL's), and `exchange.cmd`. `vax/lib56-vax.txt` is VMS
  V7.1's second run (`lib56-run1.*` the first, which hung), which
  `TestLib56Oracle` matches line for line but for `expectedLib56Cases`
  (CONVERT_DATE_STRING's SS$_ROPRAND on that VAX; docs/DEVIATIONS.md).
- `testdata/lib57/` — Phase 57's probe of LIBRTL's CLI routines
  (README.md): `gen.go` writes `lib57.mar` (181 cases in 42 groups, a
  group per run, named by a foreign command's parameter), `lib57b.mar`
  (the image LIB$RUN_PROGRAM runs), `lib57.com` (runs each group and
  shows DCL's state after it, sections S1 to S9), its small procedures,
  `lib57i.com` (the interactive part, the README's table), and
  `def_libcli.mar` (`$LIBCLIDEF GLOBAL`; VMS 7.1 has no such macro).
  `TestLib57Oracle` runs `@LIB57` on govax and matches VMS V7.1's log,
  `vax/lib57.log`, section by section (`lib57Compared` masks the job and
  group tables' SHOW LOGICAL/FULL headers, `lib57RunHistory` takes out
  the traces of an earlier run); `vax/lib57-term.log` is the interactive
  session.
- `testdata/lib58/` — Phase 58's probe of LIBRTL's file routines and
  callbacks (README.md): `gen.go` writes `lib58.mar` (332 cases on a
  tree under `[LIB58]` the program makes, so a fresh volume each run;
  the program's own routines log each call and argument under the
  case's line), `lib58.com`, and `exchange.cmd`. `TestLib58Oracle` runs
  it on a fresh RD51 volume as DUA1 (node SIMVAX) and matches VMS V7.1's
  output, `vax/lib58-vax.txt`, line for line but for
  `expectedLib58Differences`.
- `testdata/lib59/` — Phase 59's probe of LIBRTL's memory routines
  (README.md): `gen.go` writes `lib59.mar` (522 cases: pages, zone
  attributes, each algorithm, user zones, page routines, statistics,
  FIND/SHOW/VERIFY, the VM_MALLOC family, and last the cases that may
  damage a zone), `lib59.com`, and `exchange.cmd`. Addresses show only
  as differences, page offsets, and fill maps; the zone reports' lines
  (`  |`, and SYS$OUTPUT's between `{{` and `}}`) are compared with
  8-digit hex masked. `TestLib59Oracle` matches VMS V7.1's run,
  `vax/lib59-vax.txt`, but for `expectedLib59Differences` (the heap's
  totals among them); VMS hung in the case after the last, a VERIFY of
  a zone whose control block was changed, so the program ends there.
- `testdata/pg63/` — Phase 63's probe of the working set (README.md):
  `pg63.mar` (part A: `$ADJWSL`, sweeps at limits relative to the
  floor, `$PURGWS`, the lock services, global pages, `$LCKPAG` with and
  without PSWAPM; part B, picked by PG63_PART: the next image),
  `pg63.com` (SYSGEN, SET and SHOW WORKING_SET's bounds, the subprocess
  cases in `pg63x.com` and `pg63s.com`, the two runs, macro round 8).
  `vax/` is VMS V7.1's round 2 (round 1, which a quota at the floor
  stopped, in `vax/round1/`). `TestPG63Oracle` runs the program on govax
  and matches VMS's lines but for `expectedPG63Differences` (mostly VMS's
  permanent part of the working set list, which govax doesn't have);
  `TestPG63SetWorkingSet` replays the log's SET and SHOW WORKING_SET.
  The program's outputs are `.out` files, force-added past
  `.gitignore`.
- `testdata/pg64/` — Phase 64's probe of the page file (README.md):
  `pg64.mar` (parts by PG64_PART: Q the quota's charges, the quota filled
  and requests past it; C part Q in a detached process with a small
  quota, with and without EXQUOTA; W the writer and the page file's use;
  S the job's pool from a subprocess; T a subprocess's pages),
  `pg64v.mar` (LIB$GET_VM), `pg64.com`, `pg64l.com`. `vax/` is VMS
  V7.1's run; `TestPG64Oracle` runs the parts on govax and matches VMS's
  lines but for `expectedPG64Differences`, and checks that each image's
  exit gives its charges back; round 2 (`pg64x.com`, `pg64m.com`,
  `vax/round2/`) timed the writer against a monitor of the modified list,
  and `TestPG64WriterRound2` holds govax's part X to it.
- `testdata/pg65/` — Phase 65's probe of sections under the pager
  (README.md): `pg65.mar` (parts by PG65_PART: M makes PG65.DAT, G the
  global section limits, F/D/R a permanent page-file section through
  the writer, P purged global pages, C copy-on-reference, U `$UPDSEC`,
  K read clustering, H a holder subprocess and S this process sharing
  pages through common event flags), `pg65.com`. `vax/` is VMS V7.1's
  run; `TestPG65Oracle` runs every part on govax with the VAX's SYSGEN
  values and matches VMS's lines but for `expectedPG65Differences`
  (mostly VMS's pageable page tables and working set floor).
- `testdata/pg66/` — Phase 66's probe of image activation (README.md):
  `pg66.mar` (parts by PG66_PART: A activation's faults and charges,
  PROBEW of an untouched page, BIG's read clustering, demand-zero
  pages, the image file opened while it runs, a protection map; W a
  small working set; D the image's file deleted while it runs), linked
  twice by `pg66.com` (PG66C.EXE with `pg66c.opt`'s CLUSTER=, pfc 8).
  `TestPG66Oracle` runs VMS V7.1's own images (`vax/pg66.exe`,
  `vax/pg66c.exe`) on govax and matches VMS's lines but for
  `expectedPG66Differences` (mostly VMS's activation and LIBRTL pages,
  and its working set's permanent part).
- `testdata/pg67/` — Phase 67's probe of the address space (README.md):
  `pg67.mar` (parts by PG67_PART: A created space, FREP0VA, FREP1VA,
  FREPTECNT, VIRTPEAK through `$EXPREG`, `$DELTVA`, `$CNTREG`, `$CRETVA`,
  references past P0's end and below P1's low end with their masks, and
  creations past the address space's room; S the user stack's growth by
  recursion; T the stack at the first instruction; C part Q in a
  detached process with a small quota, its stack outgrowing it), linked
  twice by `pg67.com` (PG67S.EXE with `pg67s.opt`'s STACK=50).
  `TestPG67Oracle` runs VMS V7.1's own images (`vax/pg67.exe`,
  `vax/pg67s.exe`) on govax and matches VMS's lines, VIRTPEAK masked,
  but for `expectedPG67Differences` (the first instruction's lines, and
  counts that follow from VMS's own FREPTECNT and quota).
- `testdata/link68/` — Phase 68's probe of shareable images (README.md):
  sources, options files, `link68.com` (MACRO, LINK/SHAREABLE, LINK,
  ANALYZE, LIBRARY/SHARE, and RUN, with the error cases), and `vax/`,
  VMS V7.1's log, maps, listings, analyses, objects, images, and
  library. `TestLink68Oracle` runs `LINK68.COM` on govax in both paging
  modes and matches the log, maps, `.ANI`s, listings, and objects line
  for line or record for record, and the images byte for byte, but for a
  listed set of differences (times and idents, the addresses that
  depend on where LIBRTL went). `round2/` is VMS running govax's images
  (`run2.com`; results in `vax/round2/`, govax's images in its
  `govax/`), replayed by `TestLink68Round2`.
- `testdata/backup69/` — Phase 69's probe of BACKUP (README.md):
  `backup69.com` (a tree of files of every kind, 15 saves with the
  output qualifiers, listings, restores every way, compares, and the
  errors), `sscopy.mar` (copies a save set, cut short or with a byte
  changed), `exchange.cmd`, `copyout.cmd`; `vax/` is VMS V7.1's log,
  listings, and save sets. `TestBackup69Oracle` runs the procedure on
  govax (Part 1's tree restored from VMS's own save sets: govax has no
  CONVERT or SET FILE) and matches the log, listings, and save sets but
  for `backup69Differences`. `round2/` is VMS reading govax's save sets
  (`run2.com`; results in `vax/round2/`), replayed by
  `TestBackup69Round2`.
- `testdata/tb70/` — Phase 70's probe of traceback (README.md):
  `tb70.mar` (21 parts by `TB70_PART`: conditions of every severity
  and from every kind of place, the hardware exceptions, LIB$STOP,
  handlers, ASTs, exit handlers, depth, long names, TB70SHR),
  `tb70long.mar`, `tb70shr.mar`, `tb70.com` (builds TB70, TB70NT
  `/NOTRACEBACK`, and TB70D `/DEBUG`, runs every part under each, then
  SYS$OUTPUT and SYS$ERROR apart, a subprocess), and round 2's
  `tb70b.mar` and `tb70b.com` (the routine limit, which conditions get
  the "improperly handled" dump, its stack, where the catch-all
  writes); `vax/` is VMS V7.1's logs, images, maps, and objects.
  `TestTB70Oracle` runs both procedures on govax, building the images
  from the sources, and matches the logs command by command
  (`tb70LogDifferences`, `tb70SizeDifferences`); `TestTB70Traceback`,
  `TestTB70ImproperlyHandled`, and `TestTB70Output` run VMS's own
  images, part by part.
- `testdata/trace73/` — Phase 73's probe of the trace trap (README.md):
  `trace73.mar` (12 parts by `TRACE73_PART`, each tracing itself under
  a handler that records every condition it's called for, printed after
  the part), `trace73.com` (builds TRACE73, TRACE73NT `/NOTRACEBACK`,
  TRACE73D `/DEBUG`; runs every part; ten debugger sessions, `tr*.dbg`),
  and round 2's `trace73b.mar` (LIB$SIGNAL from traced code); `vax/` is
  VMS V7.1's. `TestTrace73Oracle` runs VMS's images part by part on
  govax and matches the reports but for `trace73Differences`;
  `TestDebuggerSessionOracle` replays the sessions, and
  `TestTrace73Procedure` runs `trace73.com` itself (with
  `TestDbgcmdProcedure`, `dbgcmd.com`).
- `testdata/mth77/` — Phase 77's probe of MTHRTL (README.md): `gen.go` writes
  `mth77.mar` (1,950 lines: conditions and limits by family, Table 1-1, complex,
  `OTS$`, the JSB entries no manual gives, and a sweep in exact bits), `mth77.com`,
  `exchange.cmd`, and `copyout.cmd` (DUA2 on govax, since a startup procedure may
  mount DUA1). `TestMTH77Oracle` holds govax to VMS V7.1's `vax/mth77-vax.txt`, results
  by value to within a few last bits, but for `expectedMTH77Differences`.
- `testdata/for80/` — Phase 80's probe of FORRTL's formatted I/O (README.md):
  `gen.go` writes `for80.mar` (859 cases calling `FOR$` statement routines, a
  format as text through `FOR$WRITE_SO`; FOR's messages by `$GETMSG`),
  `for80d.mar` (the output file's records between bars), `for80e.mar`
  (conditions with no handler), `for80t.mar` (a real terminal, by hand), and the
  procedures; round 2 is `for80b.mar`. VMS's runs, `vax/for80-vax.txt` and
  `vax/for80b-vax.txt`, are FTNRTL's requirement: `gen.go` also writes
  `for80.for`, the output cases, list-directed too, as FORTRAN, which `TestFor80Oracle` runs with
  SYS$OUTPUT a file and holds to VMS's records and e= (NOTIMP cases wait for
  their subtask), and `for80i.for` and `for80i.dat`, the formatted and list-directed input cases
  read from SYS$INPUT, which `TestFor80InputOracle` holds to VMS's stored
  values. Round 3 (`for80c.mar`, Phase 80's subtask 9, `vax/for80c-forrtl.txt`) is
  internal files, on VMS's FORRTL over govax rather than the VAX, and `for80x.for`
  holds FTNRTL to it and round 1 (`TestFor80InternalOracle`). Since subtask 12
  `for80.for` and `for80i.for` print ERRSNS's values after each case, compared
  with VMS's `e=` lines, and `for80e.for` is run 3 as FORTRAN, whose messages
  `TestFor80FTNRTLMessages` holds to VMS's log.
  `TestFor80RunsOnFORRTL`, `TestFor80Round3`, and
  `TestFor80Messages` (run 3's messages against VMS's log) need FORRTL.EXE on a
  local volume, or skip.
- `testdata/for81/` — Phase 81's probe of FORRTL's file statements and RMS's files
  (README.md): `gen.go` writes `for81.mar` (583 cases calling `FOR$OPEN`, `FOR$CLOSE`,
  `FOR$INQUIRE`, whose keyword lists the phase doc's Part A has, and the other file
  statements; each statement its own frame under a handler; a USEROPEN routine logs
  what FORRTL gives RMS), `for81r.mar` (60 cases on RMS: relative files, keyed FIX
  files, FOP's bits, block dumps in hex), `for81.com`, `exchange.cmd`, `copyout.cmd`.
  Round 2 is `for81c.mar`, `for81d.mar`, `for81x.mar`, `for81c.com`, `exchangec.cmd`, and
  `copyoutc.cmd`; `for81f.com` and `exchangef.cmd` ran `for81c.mar` again. `vax/` is VMS V7.1's
  runs (`for81-vax.txt` and `for81c-vax.txt` cut where the probe ran away; `for81f-vax.txt` is
  round 2's FORRTL whole); `vax/for81-blocks.txt` and `for81c-blocks.txt` the blocks of VMS-made files.
- `testdata/link82/` — Phase 82's probe of LINK and conflicting section attributes (README.md): 57 LINKs
  of MACRO modules, each a section with FORTRAN's attributes and a variant with one changed, in both orders,
  across modules, PSECT_ATTR=, COLLECT=, and clusters. `TestLink82Oracle` holds the log, MACRO's severities,
  and 53 of the 57 maps to VMS V7.1's `vax/`, in both paging modes.
- `testdata/nml80/` — Phase 80's probe of NAMELIST I/O (subtask 11; README.md):
  `gen.go` writes `nml80.mar` (786 cases on VMS's FORRTL: each READ's FOR number and
  the group written back), `nml80f.for` (the same cases as FORTRAN, for FTNRTL),
  `nml80r.com` (either image with its records), and `nml80e.mar`/`.for`/`.com` (44
  conditions with no handler). `vax/` is FORRTL's run over govax (data, messages, and
  the answers to `?` at a terminal), which `TestNML80Oracle`, `TestNML80Messages`, and
  `TestNML80Prompt` hold FTNRTL to; `TestNML80RunsOnFORRTL` makes it again
  (`NML80_WRITE`), or skips without FORRTL.EXE on a local volume.
- `testdata/tpa80/` — Phase 80's probe of LIB$TPARSE, LIB$TABLE_PARSE, and
  `$FILESCAN` (README.md): `gen.go` writes `tpa80.mar` (the definitions' values, a
  table's bytes, which characters each symbol type takes, every grammar under both
  routines, raw type bytes, argument blocks, `$FILESCAN`), `tpa80b.mar` and
  `tpa80c.mar` (macro forms, assembled only), `tpa80.com`, `exchange.cmd`, and
  `copyout.cmd`. `TestTPA80Oracle` matches VMS V7.1's `vax/tpa80-vax.txt` line for line
  but for `expectedTPA80Differences`; `vax/round1` is the first run, which real MACRO
  stopped.
- `testdata/fortran/` — the FORTRAN end-to-end programs (Phase 75,
  subtask 8; README.md): each `name.for` with `name.out`, its terminal
  output and `$STATUS`, written by hand from the language's rules, and
  for a program that reads the terminal `name.in`, what is typed (Phase 80).
  `TestFortranPrograms` (`internal/console/fortranprograms_test.go`)
  runs FORTRAN, MACRO, LINK, and RUN on each (the first three must say
  nothing) and compares the output, compiled both `/NOOPTIMIZE` and
  `/OPTIMIZE` (Phase 84); `fortranPagingPrograms` also run
  with paging on. Its `.gitignore` keeps `*.out` in the repository.
  `modules/` is programs of several files (Phase 76, subtask 8), a
  directory each, linked once per line of its `links.txt` and printing
  one output every time (`TestFortranModules`).
- `testdata/fortran90/` — the Fortran 90 corpus (Phase 99, subtask 6;
  README.md): free-form `name.f90` with `name.out` (and `name.in`), worked by
  hand from the standard, run by `TestFortran90Programs` in every mode the old
  corpus runs, and `modules/` by `TestFortran90Modules`; `testdata/fortran/
  gfortran/compare.py`'s `PROGRAMS90` builds them with `gfortran -std=f95` as a
  witness.
- `testdata/pli/` — the PL/I end-to-end programs (Phase 120, subtask 9;
  README.md): each `name.pli` with `name.out`, worked by hand from the
  1983 manual and the phase docs' choices; `name.inc` files are copied to
  the volume for `%INCLUDE`. `TestPLIPrograms`
  (`internal/console/pliprograms_test.go`) runs PLI, MACRO, LINK, and RUN
  on each in shards of 16, each shard a process of its own, with paging
  on for `pliPagingPrograms`; code addresses masked. `modules/` is programs
  of several compilations sharing EXTERNAL and GLOBALDEF variables, each
  linked once per line of its `links.txt` (`TestPLIModules`, Phase 121).
  `variants/` is programs built with several PLI qualifiers, a build per
  line of its `builds.txt`, PLI's messages and the run held to that line's
  file (`TestPLIVariants`, Phase 122).
- `testdata/dif116/` — Phase 116's probe of DIFFERENCES (README.md): `gen.go` writes
  `cases.txt` (every input file's records and all 859 cases, in sections LAYOUT to
  GENERATED; the one record the tests read), `dif116.com` and round 2's `dif116b.com`,
  `dif116t.com` (the terminal, by hand), and the exchange and copy-out scripts; `vax/` is
  VMS 7.1's logs, `terminal.log`, and 796 listings in `out/`. `internal/diff`'s
  `TestProbeListings` and `internal/console`'s `dif116_test.go` oracles hold govax to them.
- `testdata/sum117/` — Phase 117's probe of SUMSLP (README.md): `gen.go` writes `cases.txt`
  (every input and update file's records and all 422 cases, in sections HELP to DATES; the one
  record the tests read), `sum117.com` and round 2's `sum117b.com`, `sum117t.com` (the terminal, by
  hand), and the exchange and copy-out scripts; `vax/` is VMS 7.1's logs, `terminal.log`,
  `headers.txt` (`/HEADER`'s records from the volume's blocks), and the outputs in `out/`.
  `internal/sumslp`'s `probe_test.go` and `internal/console`'s `sum117*_test.go` hold govax to them.
- `testdata/f95/` — Phase 112's survey probes (README.md): a program per group of Fortran
  95's additions, each with `name.gfortran`, gfortran `-std=f95`'s output; survey material,
  not a corpus.
- `testdata/for83/` — Phase 83's probe (README.md; `vax/` is VMS V7.1's run): `gen.go` writes `for83.mar`
  (FORRTL's system subroutines), `for83b.mar` and `for83c.mar` (conditions on FORRTL and LIBRTL, a case per
  image), `lnk83.mar`, `def_opc.mar`, and `for83.com` (which also runs LIBRARY/TEXT); `for83e.mar` (what a handler can go on from, run on FORRTL over govax); `for83g.mar` (what's left of an unwound statement, on FORRTL over govax); `for83x.for`, `for83y.for`, and `for83t.for` (the same on FTNRTL, by hand); `decode.go` turns
  `def_opc.obj` into `defined.txt` for `vmsdef`; `testdata/str83/` is the STR$ routines' program, on the same volume.
- `testdata/str113/` — Phase 113's probe of STR$'s arithmetic (README.md): `gen.go` writes `str113.mar` (106 cases of STR$ADD, MUL, DIVIDE, RECIP, ROUND, and the undocumented STR$ELEMENT_R8, on `testdata/str83`'s framework), for the phase's probe round; `TestStr113Probe` holds govax to the manuals' examples until `vax/str113-vax.txt` exists, then to it.
- `testdata/err113/` — Phase 113's probe round (README.md; subtask 12): `err113.com` runs a section per question on the round's volume and an RD51 scratch disk (STR113 and SVC113's programs, LIB$INITIALIZE through `ini113.mar` and the shareable `ini113s.mar`, MACRO's `mac113*.mar`, DCL's messages, TYPE without carriage control, a full volume, the index file past its header), with `exchange.cmd` and `copyout.cmd`; the README's session also runs `testdata/ftn86` and `testdata/f90r` again. `TestErr113Procedure` rehearses it on govax.
- `testdata/dbg113/` — Phase 113's debugger round (README.md; subtask 12c): `dbg113.mar`, a stage per question, and eleven sessions (`dbg113*.dbg`: scope registers and DEPOSITs, registers in address expressions, short literals and operands, eventpoints, interrupted steps, exception breaks, SOURCE and LANGUAGE, EXIT and QUIT), run by `dbg113.com` in `[DBG113]` on `testdata/err113`'s volume; `TestDbg113Procedure` rehearses it on govax.
- `testdata/stack89/` — Phase 89's user stack under recursion (README.md): `bigframe.for` (800,000-byte frames to the stack's end), `runaway.for`, and `signal.for` (a condition on an untouched frame), run in both paging modes by `internal/console/stack89_test.go`.
- `testdata/dbg89/` — Phase 89's probe of the debugger's SET SCOPE (README.md): `dbg89.mar` and `dbg89b.mar` (a recursion whose registers say who wrote them), `dbg89f.for` (a recursive function the compiler's MACRO builds on VMS), the sessions `dbg89.dbg`, `dbg89s.dbg`, `dbg89f.dbg`, and `dbg89.com`; `vax/` is VMS 7.1's logs and images, replayed by `TestDebuggerSessionOracle`.
- `testdata/rtl89/` — Phase 89's FTNRTL under recursion and ASTs (README.md): `fmtrace.for` (an AST at each instruction of a FORMAT's first use in turn, the cell emptied by `rtl89u.mar`'s `CLEARFMT`; nothing may be lost) and `gone89.for` (the same-frame difference after an unwind), run by `internal/console/rtl89_test.go`.
- `testdata/dbg85/` — Phase 85's probe of the debugger (README.md): `dbg85m.mar` (names with periods in every place), `dbg85.for` (a program with no I/O, whose compiled MACRO VMS's MACRO and LINK build), a shareable image and a program using it, `dbg85.com`; `vax/` is VMS V7.1's. `TestDebuggerSessionOracle` replays the sessions but `dbg85c`, and `TestDebugRecords` holds the objects to it.
- `testdata/dungeon86/` — the FORTRAN milestone's own files (README.md), never the game's: `vmssubr.for`
  (ITIME), `fixtime.for` (a fixed date and time, for a repeatable game), `game.in` (the scripted moves), and
  `gfortran/` (`compare.py` plays a script on gfortran's and govax's builds of the local kit and compares every
  line; `randgame.py` writes random games). `TestDungeonMilestone` and `TestDungeonRuns` skip without the kit.
- `testdata/ftn86/` — the VMS round of the FORTRAN program (README.md): `gen.go` writes a volume with FTNRTL's
  sources and every corpus program compiled by govax both ways, and `ftn86.com`, which has VMS's MACRO and LINK
  build FTNRTL and each program against it, and runs them; `ftn86d.com` is the same for DUNGEON, its log local.
  `TestFTN86Procedure` rehearses it on govax, and `TestFTN86Oracle` holds that run to VMS's log (`vax/`) but for `ftn86VMSDifferences`.
- `testdata/for88/` — Phase 88's round 2, FORRTL on indexed files (README.md, which has FOR$OPEN's KEY= block and FOR$READ_KU's arguments): `gen.go` writes `for88.mar` (310 cases), `for88.com`, `exchange.cmd`, and `copyout.cmd`; `vax/` is VMS V7.1's run and the files it made. `TestFor88Oracle` runs it on FORRTL over govax's RMS and holds its output and files to them but for `for88Differences`. `for88f.mar` (by hand) passes all the program's `FOR$` calls to FTNRTL for `TestFor88OnFTNRTL`.
- `testdata/for114/` — Phase 114's probe of CONVERT= (README.md): `gen.go` writes `for114.mar` (part C, 1,321 calls of LIBRTL's `CVT$CONVERT_FLOAT` from a table, the routine FORRTL converts with; part F, 80 FORRTL cases under every CONVERT= and `FOR$CONVERTnnn`), `for114m.mar` (the `CVT$_` messages), `def_cvt.mar` (`$CVTDEF`, decoded by `decode.go` into `defined.txt`, and `messages.txt`, the `CVT$_` values), the procedures, and the exchange and copy-out scripts; `vax/` is VMS 7.1's run. `TestFor114Oracle` runs `for114.mar` on VMS's FORRTL over govax and holds it to that run; `for114x.mar` (by hand) is FLOCONFAI's signal and a failing READ's items, its FORRTL run over govax `vax/for114x-forrtl.txt` (`TestFor114XOracle`).
- `testdata/prot93/` — Phase 93's probe of file protection (README.md), three rounds on VMS 7.1 with test accounts PROT93A [200,1], PROT93B [200,2], and PROT93C [300,1]: `prot93.mar` and its procedures (rounds 1 and 2: RMS, the ACP, and DCL under each identity and privilege pass), and `gen3.go`'s `sec93.mar` (round 3: every security service, parts by `SEC93_PART`), with `vax/`'s logs; `TestSec93ACLOracle`, `TestSec93CheckOracle`, `TestSec93SecurityOracle`, and the `prot93*_test.go` oracles hold govax to them. Round 9 of `testdata/mp/macros` is the services' macros.
- `testdata/uaf95/` — Phase 95's probe of accounts (README.md), three rounds on VMS 7.1 with probe accounts UAF95 [200,5], UAF95L [200,7] (an LGICMD), and UAF95D [200,6] (DISUSER), made and removed by `uaf95acct.com` and `uaf95drop.com`: `gen.go` writes `uaf95.com` (134 AUTHORIZE cases on scratch SYSUAF and RIGHTSLIST files) and round 3's `uaf95b.com`, `uaf95i.com` (a process's state after login), the login procedures (`uaf95s.com` as SYS$SYLOGIN, `login.com`, `uaf95x.com`), and the exchange and copy-out scripts; `vax/` is VMS's logs and listings. `internal/authorize`'s `TestUAF95Oracle` and `TestUAF95Round3Oracle`, and `internal/console`'s `TestUAF95LoginOracle`, replay them.
- `testdata/priv94/` — Phase 94's probe of privileges (README.md), two rounds on VMS 7.1 with test accounts PRIV94 [200,3] (authorized for every privilege, holding TMPMBX and NETMBX) and PRIV94N [200,4] (authorized for those two): `gen.go` writes `priv94.mar` (289 cases, parts by `PRIV94_PART`, each body run with exactly its privileges from user, executive, or kernel mode), `priv94h.mar` (the holder processes in groups 200 and 300), `priv94i.mar` (an installed image), `priv94d.com` (DCL's side, each identity), and round 2's `priv94b.mar` and `priv94e.com`; `vax/` is VMS's logs. `TestPriv94Oracle`, `TestPriv94BOracle`, and `internal/console`'s other `priv94*_test.go` replay them as each identity.
- `testdata/vms93/` — Phase 93's VMS round (README.md): `exchange.cmd` makes a volume of files govax gave owners, protections, and ACLs, and `vms93.com` has VMS list them and check each account's access (`vms93c.mar`, and govax's image of it) and UFO opens (`vms93u.mar`); `TestVMS93Procedure` runs it on govax, holds it to VMS 7.1's `vax/vms93.log`, and holds govax's image of VMS93C to VMS's (`vax/vms93c.exe`).
- `testdata/lnm91/` — Phase 91's probe of concealed and rooted logical names (README.md): `lnm91.mar`, a program that takes its RMS cases from data lines, and `gen.go`'s `lnm91.com`, the cases and DCL's commands on a tree the procedure makes; `vax/` is VMS V7.1's runs; `lnm91b.com` is round 2, names with plain directories, 15 levels, and angle brackets.
- `testdata/rms88/` — indexed files end to end (Phase 88, subtask 14; README.md): `phones.mar` makes a file by every RMS record service, `phonesl.mar` and `phonesc.mar` share it between two processes, `phonesf.for` and `phones.com` are FORTRAN and DCL on it (`TestIndexedPhones`), and `load.for` is a load big enough for two index levels (`TestIndexedLoad`); expected output by hand, `load.out` from `make_load_out.py`'s model.
- `testdata/vms88/` — Phase 88's VMS round (README.md): `exchange.cmd` makes a volume of files govax made (`[G88]`, `[F88]`, `[R88]`), and `vms88.com` has VMS's ANALYZE/RMS_FILE and RMS judge them (`vms88w.mar` walks a file's keys, `vms88m.mar` changes it), asks what's still open (`vms88l.mar`), and runs `testdata/rms88`'s programs; `TestVMS88Procedure` rehearses it.
- `testdata/idx88/` — Phase 88's probe of RMS's indexed files (README.md): `gen.go` writes `idx88.mar` (152 cases
  making 138 files on the common record of `MKREC`), `idx88.com` (with ANALYZE/RMS_FILE on each file, and a save set of
  them), and `def_*.mar` (`$BKTDEF` and the rest, `GLOBAL`, values only; `decode.go`, `defined.txt`); `vax/` is VMS V7.1's run, its files in a save set, and ANALYZE's reports. `TestIdx88Probe` rehearses it on govax. Round 3 (`idx88c.com`, `idx88p.mar`, a byte patcher) is CREATE/FDL, CONVERT, and ANALYZE/RMS_FILE, rehearsed by `TestIdx88CProbe`; the *Record Management Utilities Reference Manual* (`~/Documents/Technical Doc/VMS/vms-rmu.txt`, an OCR, beside its PDF) describes them and FDL.
- `testdata/opt84/` — Phase 84's survey measurements (README.md): five compute kernels, which `TestFortranPrograms`
  runs both ways, their loops optimized by hand, and the measuring code (a patch to `Engine.Step`, kept out of the
  tree), part of which `TestFortranDungeonBothWays` uses.
- `testdata/probe49/` — Phase 49's VMS probe in three rounds (`probe6`,
  `probe6b`, `probe6c`; README.md has each round's answers), run by
  `TestProbe6*`; `testdata/rms49/` and `testdata/sec49/` are the phase's
  record-operation and file-section programs.
- `testdata/mar/` — Phase 27's MACRO-32 fixtures, with real VAX MACRO's objects,
  listings, and analyses in `vax/` (see its README for the simh round trip).
  `testdata/disks/` holds local-only ODS-2 containers (gitignored).
- `~/Documents/Technical Doc/VMS/vax_instr_set.pdf` — the VAX architecture/
  instruction-set reference manual (a copy may also be at
  `reference/vax_instr_set.pdf`, local-only).
- **Clean-room barrier (Phase 32).** govax's own system macros
  (`internal/bootdata/files/starlet.mar`) are written from DIGITAL's manuals
  and from real MACRO's *output*, never from VMS's STARLET macro library's text.
  `.claude/hooks/cleanroom.sh`, a PreToolUse hook, refuses tool calls that
  name that library, `testdata/vmslib`, `reference/vms`, or unaudited
  real-MACRO listings. It matches on text, so a command or search that merely
  mentions the library's file name is refused too. Use the Edit/Write tools
  for docs that name it, and `git commit -F` for such commit messages. Don't
  work around the hook; its test cases are in `cleanroom_test.sh`.
  Since 2026-10-04 the project is fully clean room: the VMS source archive
  (`~/Documents/Technical Doc/VMS/vmssrc_archive/`, VMS's own source
  listings) is off-limits too. Earlier phase docs that cite it record
  history, not a method to follow. When neither a manual nor real VMS
  output settles a rule, make a reasonable choice and log it as
  unconfirmed in the phase doc. One exception (2026-10-06, `PHASE-43.md`'s
  Decision 6): DIGITAL's book *VAX/VMS Internals and Data Structures* is
  usable in full (descriptions, layouts, example code and listings), cited
  where used. The *VMS Internals I ... Listings* course book is not.
  A second (2026-10-13, `PHASE-55`'s survey, "Sources"): VMS Software,
  Inc.'s public *VSI OpenVMS RTL Library (LIB$) Manual*
  (`~/Documents/Technical Doc/VMS/VSI OpenVMS RTL Library (LIB$)
  Manual.html`) is usable like DIGITAL's manuals; it describes current
  OpenVMS, so what it adds to a routine VMS 7.3 had is a probe case.
  So are VSI's public system services pages (2026-10-13), extracted as
  `VSI-system-services-1.txt` and `-2.txt` in the same folder: the
  second place to look when the 5.0 System Services manual falls short,
  on the same terms. Entries are headed by their descriptive names ("Get
  Message — ..."), so search for those or the service's arguments.
  A third (2026-10-31, `PHASE-80`'s survey): a program may call VMS's
  FORRTL.EXE to set or check FTNRTL's requirements, its behavior studied and
  its code neither copied nor disassembled.
- `reference/vms/` — local-only (gitignored, Phase 31): licensed VMS 7.3
  definition files (SDL sources, C headers, BLISS and message listings) that
  `internal/vmsdef`'s tables were first generated from. Nothing in the build
  or tests reads them; use them with `internal/vmsdef/gen` to add
  definitions. Never commit DIGITAL/HP/VSI-copyright material (see also
  `testdata/vmslib/` and `testdata/disks/`).

## Build & test

- `go build ./...`
- `go vet ./...`
- `go test ./...` (as tests are added per phase)
- `internal/console`'s tests run in parallel (2026-11-25; about a minute,
  from seven). Every top-level test starts with `t.Parallel()`, or, if it
  (or a helper it calls) changes what the whole process shares (`t.Chdir`,
  `t.Setenv`, gopackages' `settings.Set`/`Delete`, `withSettings`,
  `setSetting`, SET PROMPT or SET EDITOR in a procedure), with
  `if testproc.Isolate(t) { return }`, which runs it in a child process of
  its own (`internal/testproc`). A long test is split into subtests that
  isolate themselves, its top level calling `testproc.Parallel(t)` (as
  TestFcalcMilestone's and TestDungeonMilestone's modes, and the corpora's
  shards of 16 programs, `runFortranCorpus`). A costly result several
  tests read goes through `testproc.Shared` (a VMS round's log,
  `sharedRoundLog`), which `TestMain` (`main_test.go`, `testproc.Main`)
  makes work across processes. A test may not rely on another having run
  first, nor on a directory another left it in: use `testdataDir`.

## Architecture

Module `github.com/tucats/govax`. State lives in an instantiated struct passed
explicitly / receiver-bound — no package-level singleton mirroring the C source's
global `struct VAX vax`. Current package layout (see `docs/planning/PLAN.md` for rationale, and
expect adjustment as phases land):

- `internal/registers` — core machine state: registers, PSL, condition codes (Phase 01;
  `internal/vax` until 2026-10-12).
- `internal/vm` — virtual memory: address translation, load/store primitives (Phase 02).
  The decoder reads the instruction stream through `fetch.go`'s
  instruction-fetch window (`FetchByte`/`TryFetchByte`/..., one page
  translated once; docs/PERFORMANCE.md, Study 1, R4), data through the
  Load/Store methods; anything that empties the STC empties the window.
  `space.go` (Phase 43): a `vm.AddressSpace` (P0BR/P0LR/P1BR/P1LR) names
  one process's page tables, and `TranslateIn`/`LoadIn`/`StoreIn`/
  `LookupPTEIn`/`StorePTEIn` reach a process that isn't current through
  it (kernel-mode protection, no TB). `InvalidateProcessTB` empties only
  P0/P1 TB slots, as LDPCTX does. The length checks follow the
  architecture: P0LR and SLR are page counts, P1LR the lowest P1 page.
  `pager.go` (Phase 49): the invalid PTE forms (TYP0, a process section
  table index; TYP1, a global page table index; `SectionPTE`,
  `GlobalPTE`, `ValidPTE`) and the `Pager` hook (`SetPager`): every
  fault on an invalid page goes to it (`PageIn`, given a `PageFault`
  with the address space), or is demand-zero without one
  (`DemandZero`). The seam a working set manager and page file will use.
  Phase 62 added the page file form (`PageFilePTE`, both TYP bits) and
  the transition form (`TransitionPTE`, neither, a frame other than 0),
  and `frames.go`: a `FrameAllocator` on `Memory` (`SetPaging`), the old
  bitmap with paging off, `internal/paging`'s database with it on
  (`Memory.Paging`); `AllocateFrame` takes a `FrameClaim` (owner and
  backing store), `DemandZeroFor` is `DemandZero` with one; and the
  frames translated since the last instruction boundary
  (`BeginInstruction`, `TranslatedThisInstruction`), which a reclaimer
  must not take. Phase 63 added `ValidInTB` (TBSKIPWSL's question,
  `tb.go`), `AtNextInstruction` (a routine run once at the next
  instruction boundary: the working sets' trim and the reclaimer), and
  `SetFreeLimit` (a routine called when an allocation leaves the free
  list below a limit: FREELIM).
- `internal/cpu` — instruction decode/execute engine and instruction-set emulation
  (Phases 03-07). Phase 35 finished the set and Phase 43 added LDPCTX and
  SVPCTX: every instruction has a handler (`TestEveryInstructionImplemented`).
  `context.go` has the 96-byte hardware PCB (`PCB`, `ReadPCB`/`WritePCB`
  by physical address), the two instructions, and `Engine.SaveContext`/
  `LoadContext`, the same code the Go scheduler uses (Phase 44:
  `SaveMemoryContext` writes the live P0/P1 registers into the outgoing
  PCB first). `schedule.go` is the scheduling hook (Phase 44): a
  `Scheduler` installed with `SetScheduler`, called by `Step` (after
  interrupt delivery, before AST delivery) when the budget it returned is
  spent or after `RequestReschedule`; `Preemptible` (IPL < 3, not on the
  interrupt stack, a mode `PreemptModes` allows); `FreezeScheduling`
  (STEP, nested runs); `SwitchIfDue` (run loops switch before looking at
  the next instruction). `idle.go`: `IdleUntil` (the quantum clock
  jumps, the host clock sleeps) and `InstructionsUntil`. Each operand has a
  `DataType` in the generated table, which decides how a short literal or
  floating operand is read. F, D, G, and H instructions run on
  `internal/vaxfloat` (`fpu.go` is the CPU's side), packed decimal on
  `decimal.go` (`decimalmath.go`, `decimalconvert.go`, `editpc.go`), and
  octawords through `Operand.LoadOctaword`/`StoreOctaword`. An arithmetic
  *trap* (integer or decimal overflow, DIVP by zero) is
  `Engine.arithmeticTrap`, whose saved PC is the next instruction's;
  `inttrap.go` (Phase 70) takes integer overflow after an instruction
  marked `TrapsOnOverflow` when V and PSL<IV> are set, and integer
  divide by zero always. `trace.go` (Phase 73) is the trace fault:
  `Step` takes it at an instruction's start when PSL<TP> is set, else
  copies T into TP; a fault clears TP, a trap (`Fault.Trap`) keeps it;
  exceptions and ASTs start with T and TP clear; REI keeps TP set if T
  was set; a fault breakpoint on the trace fault stops with TP set
  again and delivers the trace at the next boundary (`holdTrace`). CALLS and CALLG save the PSW before setting
  the entry mask's trap enables (IV bit 14, DV bit 15). The
  Phase 35 oracle (`testdata/insn35`, `TestInsn35Oracle` in
  `internal/console`) compares 567 instruction cases with VMS's run.
- `internal/vaxfloat` — the VAX floating formats (Phase 35): `Unpack`/`Pack` for
  F, D, G, and H, and exact `Value`s (`math/big`) whose arithmetic rounds once,
  half away from zero, to the destination format, reporting overflow,
  underflow, reserved operands, and divide by zero; plus EMOD and POLY's
  arithmetic, short literals, and decimal parsing for the assembler; and
  `power.go`, what the FORTRAN compiler's constants and the `OTS$` routines must do
  alike (`PowerBySquaring`, in VMS 7.1's order, the product of the squares' reciprocals
  for a negative exponent; `ComplexMul`, `ComplexDiv`); and since Phase 114 the foreign
  formats (`foreign.go`: IEEE S, T, X, IBM short and long, CRAY, their bytes in order of
  significance, `UnpackForeign`/`PackForeign`) and rounding to any format in any of
  math/big's modes (`grid.go`, `RoundMode`, `PackMode`), for LIBRTL's
  `CVT$CONVERT_FLOAT` (`librtl/cvt.go`). A leaf package: no CPU dependency.
- `internal/sched` — VMS's scheduling rules as plain Go (Phase 44), from
  *VAX/VMS Internals and Data Structures*, chapter 10: `State` (the
  `SCH$C_*` codes) and MWAIT `Resource`s, priority-boost `Class`es (Table
  10-3) and the boost rule, one FIFO queue per priority, `Reschedule`
  (choose the highest, demoting a boosted normal process by one),
  `Charge` (quantum; no quantum end for real-time), `Wait`/`Ready` (and
  the higher-or-equal preemption test), `SetBasePriority`, `Choose`. A
  leaf package; processes are opaque `Handle`s (PIDs).
- `internal/paging` — the PFN database (Phase 62), from *VAX/VMS
  Internals and Data Structures*, 14.2 and 15.2, kept in Go (`doc.go`):
  an `Entry` per frame, its `State` (`Free`, `Modified`, `Active`),
  `Type` (process, global, system page), the virtual page it's tied to
  (`Owner`: an opaque handle and an address), its `Backing` store,
  reference and share counts, and the saved modify bit; the free and
  modified lists, doubly linked through arrays. `Allocate` takes the
  free list's head (breaking an old tie through the caller's
  `TieBreaker`), `Release` puts a frame at a list's tail by its modify
  bit, `Reclaim` is a soft fault, `Delete` unties a frame to the free
  list's head, `FirstModified`/`Cleaned` are the modified page writer's.
  `Check` verifies the lists, counts, and ties. A leaf package; with
  paging on, `vm`'s frame allocator is one. `workingset.go` (Phase 63)
  is one process's working set list (`WorkingSet`): entries with lock
  bits, the locked part before WSDYN and the dynamic part a circular
  FIFO after it, its size the limit and its `Bounds` WSQUOTA, WSEXTENT,
  and MINWSCNT; `Add` is the book's replacement (15.4: TBSKIPWSL, the
  growth rules with GROWLIM, protected pages passed over; growth past
  the limit when nothing can go, `Over`/`Trim`), `Lock`/`Unlock`
  (`ErrLockedSetFull`), `Remove`/`RemoveRange` (`$PURGWS`), `Resize`
  (`$ADJWSL`), `Shrink` (the reclaimer); what a choice depends on comes
  in as `Conditions`. `ModifiedFrames`, `ClearModified`, and
  `MakeSystem` are the database's additions for the writer, `$UPDSEC`,
  and the P1 vector. `pagefile.go` (Phase 64) is the page file's block
  map (`PageFileMap`, kept in Go, empty each session): a bitmap, block
  n one page, and the book's allocation size (14.5, 15.5.2.4: runs of
  up to MPW_WRTCLUSTER, dropping by 16 when none is free, regrowing by
  8), reporting the PAGEFRAG and PAGECRIT thresholds (65%, 90%).
  Phase 65: `Database.ShareFirst` (a frame's allocation reference
  becomes its first share, so it goes to a list with its last) and
  `WorkingSet.AddAvailable` (a read cluster's page, put in an available
  entry only: it takes none from another page).
- `internal/lck` — the lock manager (Phase 47), from the System Services
  manual ($ENQ/$DEQ) and the Internals book's chapter 13: a `Manager` of
  resources (name, UIC group or 0, access mode, parent) with granted,
  conversion, and waiting queues (FIFO), the six modes' compatibility
  table, NOQUEUE, conversions, sublocks, CANCEL, DEQALL, value blocks,
  blocking notices; `info.go` (Phase 49) answers `$GETLKI`'s questions
  and defines which lock blocks which (`Blocks`); `deadlock.go` is
  the book's deadlock detection (a search from a request that has
  waited DEADLOCK_WAIT; the victim gets SS$_DEADLOCK). Operations return `Event`s for any owner, and
  `lck.Deliver` hands each to its lock's `Data` if that's a `Notifier`
  (how `$ENQ` completes in the owner's process and an RMS record-lock
  wait is woken). A leaf package; owners are PIDs.
- `internal/vmheap` — the mechanisms beneath the RTL's memory routines
  (Phase 59, subtask 2): `PagePool` (the processwide page pool over a
  `Region`, in govax P0 by `$EXPREG`'s rule) and `Zone` (a first-fit
  block allocator over areas from the pool), each keeping its free
  space as address-ordered spans merged with both neighbors, with
  `Check` verifying them (the tests run it after every operation). The
  bookkeeping is in Go, never in the memory managed. A zone takes its
  areas with `PagePool.Lend`, and `Free` refuses those held pages. A
  leaf package; `corevms/memory.go` is each image's heap on it: the
  default zone (`AllocateVM`, `FreeVM`, `BlockSize`, DECC$MALLOC/FREE)
  and the string zone (`AllocateString`, `FreeString`, `StringSize`:
  dynamic strings), both real zones with control blocks made together
  at the first allocation (`vmzone.go`'s `systemZones`, subtask 5), and
  its page pool (`GetVMPages`, `FreeVMPages`: LIB$GET_VM_PAGE and
  LIB$FREE_VM_PAGE, `librtl/vmpage.go`, subtask 3). Subtask 4: a
  zone's `Attributes` (algorithm, boundary tags, initial size, page
  limit, NO_EXTEND, TAIL_LARGE), the quick fit, frequent sizes, and
  fixed size algorithms as lookaside lists, `Reset`, `Delete`
  (`PagePool.Reclaim`); `corevms/vmzone.go` is each image's zones
  (`CreateZone`, `ZoneAllocate`, `ZoneFree`, `ResetZone`, `DeleteZone`:
  a zone ID is its control block's address, the state in Go; fills and
  tags written there), and `librtl`'s LIB$CREATE_VM_ZONE (`vmzone.go`),
  RESET_VM_ZONE, and GET_VM/FREE_VM/DELETE_VM_ZONE (`vm.go`) use them.
  Subtask 6: a zone's areas come from a `Pages` (`PagePool`, or
  `Borrowed`, over a program's get-page and free-page routines,
  `corevms/pageroutines.go`, called back through
  `Environment.RunCallingBack`, which a plain shim uses to rerun itself
  on a goroutine when it finds it must call back); user-defined zones
  (`CreateUserZone`, `librtl/vmuser.go`'s LIB$CREATE_USER_VM_ZONE) are a
  control block whose routines the heap routines tail-call.
  Subtask 7: LIB$STAT_VM and LIB$SHOW_VM (`librtl/vmstat.go`): the
  heap's counts (`corevms.Environment.VMStatistics`), the pages' the
  pool's own (`PagePool.Calls`, `Environment.PageStatistics`).
  Subtask 8: LIB$VM_MALLOC, VM_FREE, VM_CALLOC, VM_REALLOC
  (`librtl/vmmalloc.go`): C's malloc family, by value with the result
  in R0, on a hidden C heap (`corevms.CAllocate`; the `_P` forms are
  stubs).
  Subtask 9: LIBRTL2's FIND_VM_ZONE, SHOW_VM_ZONE, VERIFY_VM_ZONE
  (`librtl/vmshow.go`, over `corevms/vmshow.go` and vmheap's
  `report.go`), and the checks of what a program can damage, a control
  block's longword, the free fill, a looped lookaside list.
  Subtask 10: VMS 7.1's answers (`testdata/lib59`): areas without an
  in-area header; tagged blocks laid out as VMS's (`Zone.slot`); an
  untagged zone's free trusts its size (`FreeRange`); a lookaside
  double free loops the list (`FreeAgain`); freed space stays free
  space; the freed-bytes count (`FreedBytes`); frequent sizes' list
  take-over; the pool grows by 128 pages (`PagePool.Chunk`); in corevms
  control blocks of VMS's sizes from a 4-page first fit control zone,
  whose layout is FIND's order, the system zones' VMS attributes, free
  space's control words written to memory (`freeWords`), and the
  statistics' counting rules.
- `internal/console` — the front end (Phase 08; since Phase 52 only
  that): a `Console` embeds a `*machine.Machine` and a
  `*dclshell.Interpreter`, and its `Dispatcher` routes each line to the
  interactive assembler, the debugger, or DCL, letting the other
  processes run at command level 0. Every command is parsed by the
  grammar (`internal/bootdata/files/console.dcl`); DCL binds its verbs,
  and this package the machine's (`commands.go`, `setcommand.go`,
  `dispatch.go`) and dclcmd's (`logicalcmds.go`, `dispatch.go`). An
  address or value is an `$expression` parameter, whose extent the
  grammar finds and whose value the handler gets from the machine's
  expression evaluator. Unquoted text is uppercased, so a case-sensitive
  host file name must be quoted. The one-shot command line and run
  limits are `misc.go`. VMINIT is INITIALIZE/MEMORY since 2026-11-08 (the
  docs' and code's "VMINIT" still names it), and the console's BOOT,
  TEST, ZERO, QUIT, and CLEAR are gone; SHOW STRING_POOL and CANCEL
  STRINGS are the debugger's. Most end-to-end and oracle tests are here;
  `internal/console/consoletest` is test support for packages that drive
  a console (the debugger's tests).
- `internal/machine` — the emulated machine as the operator sees it
  (Phase 52; earlier in `internal/console`): `Machine` holds the engine,
  CPU, and memory, INIT/ZERO, VMINIT's layout, ROM/NVRAM, the shim stubs
  (`shim.go`, over `corevms.ShimLink`), the image loader and each
  process's image state (`image.go`, `images.go`, `ImageState`), RUN and
  its IMAGE$INIT driver, the run loop and trace, the console symbol table
  and expression evaluator (`symbols.go`, `expr.go`), ASM's session,
  EXAMINE's sizes, disassembly, the debug-symbol helpers, CHF frames,
  SET and SHOW of the machine's state, and `export.go`, the debugger's
  surface. It is the engine's `cpu.SystemServices` (and `ASTSource`,
  `ExceptionDispatcher`, `AttentionHandler`, asserted in `services.go`),
  passing services, shims, ASTs, and exceptions to the running process
  (`corevms.EngineHooks`); what it needs of the DCL running a command
  (output, default directory, `$STATUS`, Ctrl/Y, the subprocess CLI,
  process 1's terminal, XFC$CONSOLE_CMD, quit) is `Machine.Hooks`, which
  `dclshell.NewInterpreter` sets. `NewMachine` makes one with hooks of
  its own, so it works, and is tested, alone (`helpers_test.go`:
  `newTestMachine`, `newBootableMachine`). Imports only lower packages.
  Phase 64: `StartPageFile` installs the page file after STARTUP.COM;
  `show.go` has SHOW MEMORY's page file section, `ShowMemoryFiles`
  (/FILES[/FULL] in VMS's VAX layout), and `PagingStatistics`, the
  figures cmd/govax's `--stats` prints at exit (`printPagingStats`).
  Phase 66: with paging on, `imagemap.go`'s `imageMap` activates an
  image by mapping it (the header and ISDs from `vmsimage.ReadImage`,
  never written to P0; fixups through faults; `setImageProtection` and
  the change-protection list after them); `OpenImage`
  (`imagesource.go`) returns an image's bytes and its held source,
  through `rms.Session.AccessImage` for a volume image (read access,
  sharing reads only, so a writer gets RMS$_FLK while it runs).
  Phase 68: `shareable.go` finds a shareable image (`ImageLocator`,
  `FindShareableImage`: `Emulated` images go to the shims unless a
  logical name of their name is defined, then `rms.ImageLocator`), and
  `activate.go` activates a program's images in both loaders: the
  GSMATCH check (`identMatches`, `IdentMismatchError`), placement
  (`imageBase`; `placeEmulated` for LIBRTL placed at link time), and a
  failed activation taken down (`ResetICBList`).
  Phase 74: the locator's last place is an image built into govax
  (`Builtin: ftnrtl.Image`); `findShareable` returns the `rms.FoundImage`,
  and both loaders take a built-in image's bytes (the mapping loader's
  page source over them in memory).
- `internal/dclcmd` — the utility commands (Phase 52; earlier in
  `internal/console`): DIRECTORY, TYPE, COPY, DELETE, PURGE, RENAME,
  DUMP (`dump.go`, Phase 51),
  CREATE, SET/SHOW DEFAULT, MOUNT/DISMOUNT, INITIALIZE/CONTAINER, the
  default volume, DEFINE/ASSIGN/DEASSIGN and SHOW LOGICAL/TRANSLATION,
  DEFINE/DEVICE and SHOW DEVICES, SHOW SYSTEM/PROCESS, SET and SHOW
  WORKING_SET (`workingset.go`, Phase 63), EDIT and SET/SHOW EDITOR
  (`edit.go`: a host editor on a scratch copy, `rms/edit.go` the record
  layouts, `vax.editor.command` and `.scratch`; `Context.LendTerminal`,
  cmd/govax's, stops the pump, `terminalInput`, while it runs), BACKUP (`backup*.go`,
  Phase 69), MACRO, LINK
  (`linksource.go`, `GovaxSymbols`; since Phase 74 FTNRTL's symbols,
  read only for an `FTN$` name, and since Phase 119 GOVAX$PLIRTL's for
  `PLIG$`, each a `builtinSource` per row of `internal/builtinimage`), LIBRARY, ANALYZE,
  FORTRAN (`fortran.go`, Phase 74: the compiler's driver run on each
  source, `fortranIncludes` finding INCLUDE files relative to the
  including file), the VMS library search (`syslib.go`), and paging
  (`page.go`). Each is a method of
  `Context`, which the console builds for each command from the DCL
  running it (`Console.cmd`; tests and cmd/govax use
  `Console.Commands`); what a command asks of DCL is its function fields
  (`Running`, `SetStatus`, `ReadReply`, `TypeDCL`). Knows nothing of
  the console, DCL, or the machine.
- `internal/dcl` — the grammar engine (Phase 08; `internal/console/dcl`
  until Phase 52): reads a grammar file (`console.dcl`, `debug.dcl`),
  parses a command line into a `Result`, and dispatches it to the
  handler bound to its verb or syntax. The console and the debugger
  each have a grammar. `internal/help` is VMS's HELP (Phase 90): help
  modules' trees (`ParseModule`), `Lookup`'s matching, and `Render`'s
  layout, and the `Session`; DCL's HELP and the debugger's read help
  libraries with it (govax's own built from `internal/bootdata`'s `.HLP`
  files, Phase 90's subtask 7).
- `internal/dclshell` — DCL, the command language interpreter (Phases 48,
  50, 51; its own package since Phase 52). An `Interpreter` is every
  process's DCL: each process that runs DCL has a `Shell` (its process,
  logical names, default directory, output, symbols, command levels,
  `$STATUS`, open files, Ctrl/Y and STOP state), and the current one is
  embedded, so its fields read as the interpreter's; process 1's is
  `home`, a subprocess CLI's its own (`subcli.go`, made current by
  `useShell`). `NewInterpreter` (`dclhooks.go`) makes process 1's Shell
  and installs the machine's `Hooks`. The interpreter holds the console's
  grammar (`Grammar`) and binds DCL's own verbs in it (`BindDCL`);
  `DispatchConsole` (`dcldispatch.go`) runs a line through DCL's phases,
  and lines a procedure gives the debugger or the interactive assembler
  go through the console's routing (`SetRoute`). `inspect.go` is what
  the console's tests see of its state. Its tests run on a harness of
  their own (`helpers_test.go`: the console's grammar with only DCL's
  verbs bound).
  **Command procedures** (Phase 50, `procedure.go`):
  `@file[/OUTPUT=file] [p1 ... p8]` is read before the grammar (the
  console has no INCLUDE) and runs the file at a new command level on
  `Shell.levels`, the input stack, with its own local symbol table
  (`dclSymbolTable.push`/`pop`) holding P1 to P8. Its lines follow VMS:
  `$` starts a command, `$!` a comment, `-` continues; a line without
  `$` is data, given to the debugger or interactive assembler when one
  is reading, else skipped (SKPDAT), and a `$` line ends that reader's
  input. An error or severe status ends the procedure (DCL's default
  ON ERROR THEN EXIT), EXIT ends it (at level 0, govax), QUIT always
  ends govax. **Statuses** (`dclstatus.go`): `$STATUS`/`$SEVERITY` are
  global string symbols set around each line `DispatchConsole` reads
  (`statusOf`); a handler's error becomes VMS's condition value for the
  same message name (`ConditionValue`, CLI_IVVERB is CLI$_IVVERB), and a
  handler can name its status (`SetCommandStatus`: @, RUN's image exit
  status) or keep it (`keepStatus`: SHOW SYMBOL, IF, CONTINUE). Each
  level's `onAction` is ON's and SET [NO]ON's; `procedureLine` shows a
  command's message, then takes the action; a procedure ends with a
  `procedureExit` (end of file, EXIT, `EXIT n`, or the error action). A level's `procedureSource` keeps the whole file, a
  cursor (`Position`/`Seek`/`Rewind`), and an `end` (a CALL level's is
  its ENDSUBROUTINE). **Flow control** (`dcllabel.go`, `dclif.go`,
  `dclcall.go`): each level's `flowState` (the terminal's is
  `Shell.terminalFlow`) holds its labels, open IF blocks, the lines
  being passed over (`blockSkip`), and GOSUB's returns.
  `DispatchConsole` passes over a branch's lines unread (`skipLine`),
  records a label (`takeLabel`), and checks for a block's THEN
  (`awaitThen`) before substitution. GOTO, GOSUB, and CALL find a label
  where it was last processed or by a forward search that follows the
  blocks it passes (`searchLabel`); a missing one leaves the procedure
  at its end of file. CALL runs `label: SUBROUTINE`'s lines at a new
  level (`runLevel`, as @ does); running line by line passes over a
  subroutine.
  STARTUP.COM is a DCL procedure, run like a login command procedure
  (`Console.RunStartup`: the system volume's, or bootdata's `startup.com`
  by `RunHostProcedure`); the one-shot command on govax's command line
  is then level 0's input (`RunCommandLine`). The debugger's `@` reads
  the VMS debugger's format, every line a command
  (`RunDebuggerProcedure`).
  **Symbol substitution and expressions** (Phase 50): `DispatchConsole`
  replaces `'SYMBOL'` (and `''SYMBOL'` in quotes) first
  (`dclsubst.go`), then `dispatchCommand` does the rest: NOCOMD, the
  verb as a symbol (an alias's value isn't looked up again), `&SYMBOL`
  (its value one quoted token, so its case and blanks are kept; none in
  `:=` or `@`), the grammar, and IVVERB for an unknown verb. `=`
  evaluates DCL's expressions (`dclexpr.go`); lexical functions are a
  table (`dcllexical.go`'s `lexicalFunctions`, one entry per function;
  each function's keywords are a table too, read by `lexicalKeyword`),
  implemented by subject in `dcllexstring.go`, `dcllexprocess.go`
  (F$CONTEXT's selections for F$PID in `dcllexcontext.go`: a
  PROCESS_CONTEXT symbol, `dclSymbol.context`, naming a context the
  Shell keeps), `dcllexfile.go`, `dcllexname.go`, and `dcllextime.go`;
  F$CSID and F$LICENSE are LEXNOTIMPL by choice (F$GETQUI is
  `dcllexqueue.go`, Phase 98); F$CONFIG,
  govax's own (not VMS's), reads the configuration (`dcllexconfig.go`). F$GETJPI,
  F$GETSYI, F$GETDVI, F$DEVICE (`DeviceScan`), F$IDENTIFIER, F$FAO, and
  F$SETPRV use the services' own code (`corevms/lexical.go`), F$PARSE
  and F$SEARCH RMS's (`rms/lexical.go`), F$FILE_ATTRIBUTES the file
  header (`rms/fileattr.go`, `Session.FileAttributes`). The messages are DCL's CLI$_ texts from
  `vmsdef.Messages`, shown as `%DCL-` (the CLI facility's display name),
  some with a segment line (`vmserrors.NewSegment`). `testdata/dcl50` is
  the VMS probe, and `TestProbe50Oracle` replays it against VMS 7.3's
  log.
  **Verification** (`dclverify.go`): SET [NO]VERIFY and SET [NO]PREFIX;
  the procedure loop makes each line a pending echo (`Shell.echo`),
  which `DispatchConsole` shows after substitution (a continued command
  a record at a time, through `joinMark`) or drops; F$VERIFY in a
  comment is performed and shown as its value (round 2 of the probe,
  `TestProbe50VOracle`). The console's SET has no `name=value` form:
  DCL's assignments replaced it.
  **SYS$INPUT** (`dclinput.go`, subtask 16; `dclppf.go`, Phase 71):
  a procedure is a process-permanent file, an `rms.RecordStream` that
  pulls the level's next data record (`procedureSource.readData`) as an
  image reads, named by a supervisor-mode SYS$INPUT, so LIB$GET_INPUT,
  RMS's indirect `$GET`, and the input shims get the data lines up to the
  next `$` line; TYPE SYS$INPUT reads the same way. `/OUTPUT` files are
  entries too, which DCL's own output goes through. DECK/EOD (a deck in
  `procedureSource`). Data nothing reads is SKPDAT after an image and a
  command after one of DCL's own commands (`dclOwnCommands`, by the
  grammar's syntax name; `Shell.imageRan`).
  **DCL's file I/O** (`dclfile.go`, subtask 17): OPEN opens a file
  through `rms.Session.OpenDCLFile` (`internal/rms/dclfile.go`: a
  volume file by `$OPEN`'s and `$CREATE`'s code, among the file's RMS
  openers, with a `FileHandle`'s record stream; a host file as lines)
  and defines its logical name (process table, supervisor mode);
  `Shell.dclFiles` keeps it open past its procedure, until CLOSE or
  `EndSession`. READ/WRITE need no OPEN for SYS$INPUT, SYS$OUTPUT,
  SYS$ERROR, and SYS$COMMAND, found by their entries (`dclTarget`;
  Phase 71); READ SYS$INPUT
  takes the procedure's next record, SYS$COMMAND and INQUIRE read the
  terminal (`readTerminal`). The logical name is the way to the file
  (`openFile`; TYPE of it reads the same stream). /ERROR and
  /END_OF_FILE branch with `branchStatus`, which stops `procedureLine`'s
  ON action and leaves the procedure's own status (`endStatus`, EXIT's)
  CLI$_NORMAL.
  **STOP and Ctrl/Y** (`dclcontroly.go`, subtask 18): STOP sets
  `Shell.stopping`, which ends every level; an attention key no AST
  takes is DCL's in a procedure (`HandleAttention` during an image,
  `takeControlY` after a DCL command), then forgotten
  (`Engine.ClearAttention`) so cmd/govax doesn't end govax for it: ON
  CONTROL_Y's command, a nested level's end, or the Ctrl/Y level
  (`controlYLevel`: CONTINUE, EXIT, STOP; an image command,
  `leaveControlY`, ends the procedure and runs at level 0,
  `afterStop`). SET [NO]CONTROL (`ControlYEnabled`, asked by
  cmd/govax's key handling). The keys go to the process the terminal
  is attached to (`corevms.Environment.Attached`, down the chain of
  waiting SPAWNs; Phase 51): a subprocess's DCL takes them
  (`subprocessAttention`), interrupting its image with an AST to its
  CLI stub (`imageInterrupted`, subcli.go's "Ctrl/Y").
  **Between commands** (`dcllend.go`, subtask 21): after each DCL
  command (`commandBoundary`: `runLevel`, and the subprocess's level-0
  loop) process 1 lends the CPU (`lendCPU`, corevms's `lend.go`:
  `LendCPU` yields, `sched.Scheduler.Yield`; the machine runs the others
  until the scheduler chooses process 1, stopped before it runs an
  instruction; `ReclaimCPU`), and a subprocess's DCL yields from its
  shim (`yieldCommand`, `Environment.Yield`); so SPAWN/NOWAIT procedures
  interleave with process 1's. At process 1's level 0 (`Dispatch`)
  `LendWhileIdle` waits until the others are idle, at most
  `promptLendLimit`; then, while cmd/govax reads the next line at a
  terminal on a goroutine of its own (`readCommandLine`),
  `LendWhileReading` lends it until the line comes (Phase 51, subtask
  4), the host waiting `promptPoll` at a time when every other process
  waits (corevms's `HostIdle`: nobody's CPU time; in quantum-clock mode
  the clock moves on by the host's time, no further than the next
  timer). cmd/govax's `promptOutput` sends their output through
  readline's writer in whole lines, which redraws the line being typed,
  and `attentionStdin.lineRead` keeps programs' terminal reads off the
  keys meanwhile. Input from a pipe or a test stays synchronous. WAIT
  lends the CPU (a subprocess's waits in the scheduler, `yieldTimer`);
  these waits are for the host's time (`waitCondition.hostTimed`), which
  the scheduler, with nobody to run, waits for in the host (`idle.go`'s
  `hostWait`), the quantum clock following the host's up to the next
  timer.
  Not inside a machine run (`consoleCommands`, frozen scheduling), the
  debugger, or ASM.
- `internal/debugger` — the machine debugger (Phase 42), modeled on the VMS
  debugger: a `Debugger` session and its `Dispatcher` over `debug.dcl`
  (`internal/bootdata/files`), with its help in SYS$HELP:DBG$HELP.HLB's
  DEBUG module (Phase 90) and the `DBG> ` prompt.
  **The console and the debugger are two front ends to one machine, each
  with its own grammar:** `console.dcl` has the VMS command line (RUN,
  MACRO, LINK, MOUNT, DIRECTORY, DEFINE, SET DEFAULT, SAVE/LOAD, ...) and `debug.dcl` the machine's commands (EXAMINE, DEPOSIT,
  EVALUATE, STEP, SET/SHOW/CANCEL BREAK, TRACE, WATCH, SHOW REGISTERS,
  CALLS, IMAGE, SYMBOL, SET MODE/RADIX, ...); `TestGrammarSplit` says which
  command is in which. The debugger works on a `*machine.Machine`, which
  knows it only through the `machine.Debugger` interface
  (`internal/machine/debugger.go`); what it needs of the console (its
  routing for `@file`, its verbs, debugger procedures) is the
  `debugger.Console` interface, which `*console.Console` implements, so
  its own code doesn't import `internal/console` (Phase 52). `cmd/govax`
  installs it, and the console works without one. A session
  GO, CALL, and ASM are debugger commands (live code): the console has
  no GO or CALL, and accepts ASM only until the microkernel is in place
  (`Machine.KernelPlaced`, set when ASM defines EXE$INITIALIZE), which is
  how STARTUP.COM loads it before `$ DEBUG` and the data lines
  `GO EXE$INITIALIZE` / `EXIT`.
  Tests that need them install the debugger and enter its mode with
  `consoletest.InstallDebugger` and `consoletest.DebugMode`. A session
  starts at the console's `DEBUG`, when a `GO`/`CALL` stops, and for `RUN`
  of an image linked `/DEBUG` (or `RUN/DEBUG`), stopped at the main
  routine's first instruction; a run that ends by itself returns to
  `$`. While a session is active `Dispatcher.Dispatch` routes lines to
  the debugger (`Interpreter.DispatchConsole` is DCL's, which
  `XFC$CONSOLE_CMD` uses); `EXIT` returns. Run control (`runcontrol.go`,
  `step.go`, eventpoints), EXAMINE/DEPOSIT (`data.go`, `examine.go`), the
  display modes (`modes.go`), source lines (`source.go`), and RUN under the
  debugger (`image.go`) are here, and the debugger reaches the machine
  through `internal/machine/export.go`. Its output is the VMS debugger's, checked
  against the VMS 7.3 logs of `testdata/dbg` and `testdata/dbgcmd` by
  oracle tests; `TestDebuggerSessionOracle` replays every session and
  keeps the list of what still differs (`expectedDifferences`).
  `SET MODE` takes the VMS display modes and govax's access modes;
  the console and the debugger each have their own radix. `SET PROCESS
  [pid|name]` (`process.go`) moves the CPU to another process so the
  debugger shows its context (STEP and breakpoints stay with process 1),
  and the debugger's `SHOW PROCESS` lists the processes. Beside a
  program that traces itself (Phase 73, `traced.go`) it does what VMS
  7.1's debugger does: a breakpoint takes the trace pending where it
  stops (`stopTakesTrace`), going on from a breakpoint or a step clears
  T after the first instruction (`ownsNext`, `dropTracing`), and a step's
  end clears it (`stepEnded`); other stops leave the trace to the program
  (`deliverPendingTrace`). GO from a break on an unhandled severe
  condition continues it with %DEBUG-I-CONFROMEXC (`confromexc`; the RTL
  side is `conditionDispatch.debuggerHeld`). DEPOSIT to the PSL changes
  only its low word (`depositPSL`). `dbginput.go` (Phase 73, subtask
  5): RUN/DEBUG reads DBG$INPUT's file of commands to its end
  (`readInput`), `@` reads its own file (`runProcedure`, VERIFY's echo),
  and EXIT ends the image with the session (`exitSession`); `dbglog.go`
  is SET LOG and SET OUTPUT, the session log in VMS's form, teed from the
  machine's output while a session is in progress. **Symbols are
  split the same way:** the console's SHOW SYMBOL and DELETE/SYMBOL are
  DCL's (`internal/dclshell/dclsym.go`'s `dclSymbolTable`: a global table
  and a local table per command level), and the machine's symbol table
  (`Machine.Symbols`, ASM's symbols and the predefined ones) is the
  debugger's SHOW SYMBOL (`/ALL`, `/SYSTEM`) and CANCEL/CLEAR SYMBOL.
- `internal/io` — device abstraction (Phase 09).
- `internal/vmsdef` — VMS's own definitions, shared by the assembler, RTL, RMS,
  and LINK: `Symbols` (every symbolic constant, one table; `symbols.go` says
  what each prefix holds), `Messages`, the FAB/RAB layouts, the P1 vector, and
  the symbols LINK would read from VMS files (`SharedImages`/`ImageSymbols`
  from LIBRTL.EXE, `LibrarySymbols` from STARLET.OLB's definition modules).
  The `*_generated.go` tables are committed data, and building doesn't
  regenerate them: `go run ./internal/vmsdef/gen` merges new definitions
  (`-h`/`-sdl`/`-bliss`/`-msg`/`-image`/`-olb FILE`) into them, add-only
  unless `-replace`; `-drop NAME` removes a stale name, `-n` is a dry run
  (Phase 31). govax's own constants, names VMS never defined
  (`SYI$_BUILD_TIME`, a type 7 item code, 0x7001), are `GovaxDefinitions`
  (`govaxdefs.go`), by hand, never in the generated tables or a testdata
  `defined.txt`; its comment is how to add one, and `$GETSYI`, LINK,
  mkdefs's `$xxxDEF` macros, and FORTRAN's modules all read it.
- `internal/lnm` — VMS logical-name database: directories, tables, access modes,
  search lists, `$TRNLNM`-style lookup and RMS file-spec translation (Phase 25).
  A leaf package shared by the console, `internal/rms`, and `internal/corevms`.
- `internal/corevms` — VMS RTL/system-service simulation (Phase 10). Since
  Phase 43, what every process shares is a `System` (`system.go`: the
  machine, service and shim registries, devices, mounts, mailboxes, common
  event flags, OPCOM, the clock, the process table (`proctable.go`, real
  PIDs), the S0 page pool (`s0pool.go`), and `ProcessSettings`), and each
  process is an `Environment` that embeds it, with its `Space`
  (`addrspace.go`: `BuildAddressSpace`, the shared P1 vector, teardown)
  and `Stacks` (`stacks.go`: privileged stacks and the PCB page). Process
  1 is the console's, on VMINIT's tables and stacks; the machine keeps
  each process's image state (`internal/machine/images.go`). Phase 44's
  scheduler: the `System` owns a `sched.Scheduler` kept in step with the
  table and is the engine's hook (`schedule.go`: `Schedule`, `switchTo`,
  `SwitchCPU`; installed by the machine's `newRTL` with
  `InstallScheduler` when `vax.process.scheduler` is on). Phase 45:
  `$CREPRC` (`creprc.go`, quotas in `quotas.go`), process startup in the
  new process's context (`startup.go`), and deletion (`delete.go`:
  `DeleteProcess`'s rundown; the memory of the process the CPU is in is
  freed by `switchTo` once the CPU leaves it; `$DELPRC` of another
  process only marks it, `deletePending`, and `switchTo` deletes it when
  it gets the CPU; an owner's deletion marks its subprocesses and waits,
  MWAIT, until they've gone), and the termination
  message to the creator's mailbox (`termmsg.go`). An I/O request
  completes for the process that made it (`ioRequest.owner`, its IOSB
  through that process's address space). A waiting
  service says what it waits for (`waits.go`: `waitOn`, a state and a Go
  test), the process waits in the scheduler, and each scheduling call
  expires every process's timers and tests the waiters (`pollEvents`);
  with nothing to run, `idle.go` moves time to the next timer. Phase 46:
  an event is reported when it happens (`reportEvent`, SCH$RSE: an I/O
  completion with its request's boost class, a timer, a common event
  flag set through `postFlag`, mailbox room), making the waiter
  computable at once; UIC protection (`uicprot.go`) on mailboxes and
  global sections; global sections (`gblsec.go`: `$CRMPSC`, `$MGBLSC`,
  `$DGBLSC`, page-file sections whose frames the section owns,
  `System.releaseFrame`); mailbox and NL: record streams for RMS
  (`recdevice.go`; `LIB$PUT_OUTPUT` writes to a mailbox SYS$OUTPUT); and
  the shared terminal (`terminal.go`: one buffer, reads in FIFO order,
  a read with no whole line waits in LEF, with the scheduler on and a
  `TerminalSource` input; since Phase 49 a `$QIO` read stays pending
  instead, completed by `serviceTerminal` at each scheduling call). CPU time
  and SHOW SYSTEM/SHOW PROCESS's reports are in `showsys.go`. Phase 47:
  `System.Locks` is the one lock database (`internal/lck`); `$ENQ`,
  `$ENQW`, `$DEQ` are `enq.go` (each request's `enqRequest` is its
  lock's notifier: LKSB, event flag, completion and blocking ASTs in the
  owner's process); `$GETLKI(W)` is `getlki.go` (Phase 49); image rundown dequeues user-mode locks, process
  deletion all (`locks.go`); the RMS context carries the database, the
  PID, and a record-lock wait (`awaitLock`, `lockWaker`). The
  machine's engine hooks reach the current process
  (`Machine.RunningProcess`, `corevms.EngineHooks`); `Machine.ProcessOne`
  is process 1, and only process 1's image ending ends a console run
  (`Machine.StepMachine`). A run that stops in another process leaves the
  CPU there until the next run or the debugger's EXIT
  (`Machine.ReturnToProcessOne`). Phase 48: `LIB$SPAWN`'s process side
  (`spawn.go`: the subprocess, its SYS$ names, copied logical names and
  symbols, the completion in Go at deletion; `Environment.SpawnNotice`);
  processes that run a CLI rather than an image (`cliprocess.go`:
  `CommandInterpreter`, the console's; `$CREPRC` of LOGINOUT;
  `OpenCommandInput`; LOGOUT's report, `logout.go`); a SYS$OUTPUT that
  names a file (`outfile.go`; since Phase 71 only an image's own, a
  process's files being process-permanent ones, `ppfstart.go`). The scheduler is on by default
  (`vax.process.scheduler`). Every completed `$QIO` counts in its
  device's operations (UCB$L_OPCNT; a mounted disk's are ods2's).
  Phase 49: file-backed sections (`filesec.go`): `$CRMPSC` with a
  channel, private (the process section table, `processSection`) or
  global (the global page table, `GlobalSections.pageTable`), pages read
  in by the system's pager (`System.PageIn`, installed on `vm.Memory`)
  when first touched; `releasePTE` is the one place a page leaving a PTE
  is accounted for (a private modified page written back, a global one
  marked `Dirty`, written back when the section goes); `$UPDSEC(W)`; a
  section keeps its file accessed after its channel goes
  (`sectionFiles`); P1 expansion (`expandP1`, below the user stack's
  reserve, `userStackPages`) for `SEC$M_EXPREG` and `$EXPREG` region 1.
  A section ends at the file's end of file. Per-process I/O counts
  (`iocount.go`: JPI$_BUFIO/DIRIO, counted as each `$QIO` completes; a
  disk's and NL:'s are direct I/O); EXE$OPEN's host files are shared by
  RMS's rule (`System.HostOpeners`, `rms/hostshare.go`).
  Phase 63, with paging on (`docs/planning/PHASE-63 - working sets.md`):
  `workingset.go` gives each process its `paging.WorkingSet`
  (`Environment.WorkingSet`): `System.PageIn` puts a page in before
  resolving its fault, replacement (`evictPage`) leaves a page in
  transition with its frame on the free or modified list, a fault on a
  transition page is a soft fault (`softFault`), and `BreakTie` gives a
  reused frame's old page its backing store's form again;
  `setWorkingSetLimit` is `$ADJWSL`'s and image exit's
  (`resetWorkingSet`); `heldFrame` is the frame a page being deleted
  holds, valid or in transition. `pageprot.go` has `$PURGWS` and the
  lock services on the list too (both modes keep the maps that decide
  the statuses). `mpw.go` is the modified page writer for private file
  sections (MPW_HILIMIT, MPW_LOLIMIT), `reclaim.go` the reclaimer
  (FREELIM, FREEGOAL: the writer, then trimming sets above WSQUOTA, at
  an instruction boundary), `accounting.go` the faults by kind
  (`FaultCounts`, `System.PageCounts`) and PPGCNT/GPGCNT/WSPEAK
  (`residentPages`, either mode). `setworkingset.go` is SET
  WORKING_SET's rules (`SetWorkingSet`, `WorkingSetValues`;
  `Process.WSAuth`/`WSAuthExt` bound it, `WSAdjustOff` is /NOADJUST).
  Image rundown deletes P0 in both modes (`DeleteP0`; `KeepP0`, which
  the machine sets while the debugger holds the image, defers it to the
  next image's activation). govax's list has no permanent part (page
  tables, the process header), so its floor is MINWSCNT where VMS's is
  higher; `testdata/pg63`'s oracle lists the differences that follows.
  Phase 64 (`docs/planning/PHASE-64 - page file.md`): `pagefile.go` is the
  System's page file (`OpenPageFile` at first need, `InstallPageFile`
  at startup, `ClosePageFile`; `AllocatePageFile`/`FreePageFile` on
  its `paging.PageFileMap`; the console's PAGEFRAG, PAGECRIT, and
  page-file-full notices; `PageFileReport`, SHOW MEMORY's). `mpw.go`'s
  writer now also writes demand-zero pages (claimed with page file
  backing) to the page file in clusters (`writePageFileCluster`,
  `miniCluster`, `vax.sysgen.mpw_wrtcluster`), the blocks assigned at
  write time; woken at MPW_HILIMIT it stops at `mpwGoal` (MPW_HILIMIT
  less a cluster), for the reclaimer at MPW_LOLIMIT. A reused frame's
  page takes the page file PTE form (`BreakTie`), and its fault reads
  the block back (`filesec.go`'s `pageInFromPageFile`); a page's block
  goes back when the page is deleted or modified again
  (`releasePageFileBlock`). `pgflquota.go` is PGFLQUOTA, the job's:
  charged at creation by `$CRETVA`, `$EXPREG`, the heap, and the image
  activator (writable and DZRO ISDs, the user stack), never at a fault
  (Phase 67's subtask 6), SS$_EXQUOTA after the pages the
  quota allows, refunded at deletion; JPI$_PAGFILCNT, PAGFILLOC (page
  file 3), and ACC$L_PGFLPEAK. Image rundown deletes the image's P1
  pages with P0 (`vaspace.go`'s `deleteImageP1`). A full page file
  with no frame to free is a console message and a failed fault; no
  process waits for space.
  Phase 65, with paging on (`docs/planning/PHASE-65 - sections and paging.md`):
  a copy-on-reference page's first fault claims its frame with page
  file backing (`copyOnRefBacking`), effectively modified, and CRF
  pages are charged at mapping (`mapChargedPage`). `globalpages.go` is
  the global page states: a global page is valid (one share per valid
  PTE), in transition (its frame on a list, tied to the global page), or
  out; faults come through the GPTX (`pageInSharedGlobal`: global
  valid, soft, or hard; `pageInGlobalOut`, a page-file section's
  demand-zero first touch), a PTE leaving a working set gets its GPTX
  back (`evictGlobalPage`), a reused frame's tie is broken through the
  global page table (`loseGlobalFrame`, a page-file section's block
  kept in `GlobalSection.blocks`), the writer writes global frames in
  clusters (`writeGlobalCluster`, `globalMiniCluster`), and `$UPDSEC`
  follows the GPTE (`updateGlobalPage`: UPDFLG 0 every page in memory,
  1 the modified ones, as VMS 7.1's). Page-file sections have no frames
  at creation and count against GBLPAGFIL, not PGFLQUOTA; sections use
  GBLPAGES at a page per page plus 2, rounded up to even
  (`globalPageEntries`, both paging modes). A deleted page-file or CRF
  section leaves the name table at once but waits on
  `GlobalSections.pending` (`PendingSections`) with its entries, frames,
  and blocks until `ReleasePendingSections`: the next global section's
  creation, or image rundown (`DeleteP0`). `cluster.go` is read
  clustering (`readCluster`, after a hard fault: up, then down only if up
  read nothing; neighbors matched by PSTX, successive page file blocks,
  or successive GPTXs of the section; sized by the section's pfc or
  PFCDEFAULT, at most 127; stopping where the working set has no
  available entry), counted in `PageCounts.PagesRead`.
  Phase 66, with paging on (`docs/planning/PHASE-66 - mapped image
  activation.md`): a section's file is a `PageSource`
  (`pagesource.go`; a volume image an `rms.ACPFile`, a host image a
  `HostPageSource`), held while any of its pages is mapped
  (`ReleaseSource` lets the activator's own hold go). `imagesec.go`'s
  `MapImageSection` maps an ISD as an image section (never written back;
  a writable one copy-on-reference and charged at mapping; blocks past
  the file's allocation read as zeros, `zeroPastEnd`), and
  `CreateImagePages` a DZRO ISD's demand-zero pages; a read-only page
  the debugger modified takes the page file as backing store when it
  leaves the working set (`leaveReadOnlySection`). The running image's
  file is JPI$_IMAGNAME (`SetImageName`, cleared at rundown).
  Phase 67, with paging on (`docs/planning/PHASE-67 - address space under
  paging.md`): created space (`regions.go`): `InitialLengths` and
  `InitialPTE` start a space with no P0 pages and P1 from UserStackTop
  up, `setRegionLength` is the one place a length changes (the
  `ProcessSpace`, the CPU or the PCB, `RegionSize`, the peak), creators
  reach a page through `lookupPTE`/`storePTE` (`coverPage` lengthening
  its region), `contractRegions` shortens a region after a deletion at
  its end, `spaceHolds` refuses a P1 creation the area can't hold before
  making any page, and `vm.AddressSpace.Same` (P0BR) is how a space is
  known; `EnsurePages` creates the pages Go code (tests, the console)
  is about to write. One table area per process (`ProcessSpace`'s
  `Entries` and `Table`, P0's table at its bottom and P1's ending at its
  top; `tablearea.go` backs its pages as the lengths reach them).
  `userstack.go`: `CreateUserStack` at activation, `expandStack` (the
  System's `vm` stack expander, and `$ADJSTK`), rundown keeping the
  page the user SP is in and above. `s0pool.go`'s `AllocateS0`/`FreeS0`
  back and free pool pages, `ClaimS0` the microkernel's. An exception
  whose arrays the user stack can't take ends the image
  (`condition.go`'s `noStackToReport`, `lastChanceExit`).
  Phase 70 (`docs/planning/PHASE-70 - traceback.md`): the condition search
  follows the Internals book (4.3.3, 4.5): a handler's own condition
  skips the frames already searched (`pastSearchedFrames`), the frame
  walk's end is the catch-all's (`stageCatchAll`), and the last-chance
  vector is searched only when a frame can't be read. RUN's driver
  holds the traceback handler, EXE$TRACEBACK (`traceback.go`, a shim),
  in its frame when the image was linked with traceback (the machine's
  `run.go`, `buildDriver`); it writes the message and the dump
  (`tracebackDump`: the condition's PC and each frame's saved PC, a
  handler's dispatch between "-----" lines, names from the main image's
  debug symbol table through `System.TraceName`, `dbgsym`'s rules) and
  continues W and E, ends the image for F, resignals the rest.
  `excmsg.go`'s `improperlyHandledDump` is the catch-all's for an
  exception condition that ends the image. `reportCondition` offers a
  condition to the debugger first (no dump under it); `msgout.go`'s
  `putMessage` writes messages as `$PUTMSG` does (SYS$ERROR, and a
  different SYS$OUTPUT the image hasn't written itself; a success
  message to SYS$OUTPUT only). An AST routine returns to EXE$ASTRET,
  a stub in S0 the machine's `EnsureShims` places (`ASTExitStub`).
  Phase 73: the trace fault (kernel.asm's SCB sends EXC$TP to
  console$handler) is SS$_TBIT with no detail; its handlers run with
  T and TP clear in the live PSL, and a continue takes T from the
  signal array's PSL and TP from the exception's (`condition.go`).
- `internal/librtl` — LIBRTL.EXE's routines (Phase 34): the LIB$ and STR$
  shims a program reaches through `SHIM$LIBRTL_<offset>` stubs. `Routines`
  lists each with its XFC$SHIM code (its transfer-vector offset is
  `vmsdef.ImageSymbols`'s, `Routine.Offset`); code 0 is a routine in VAX
  code in `kernel.asm` (LIB$CALLG; Phase 53, Decision 1). The stubs fill
  VMINIT's page, then as many S0 pages as they need (`EnsureShims`).
  The console registers them into each RTL environment and builds the
  stubs from the same table. Strings go through `descriptor.go`
  (Phase 53): `readString` takes every input class (Z, S, D, SD, A,
  NCA, VS), `writeString` writes by the output's class (fixed, VS, D),
  and `stringFailure` maps their errors to LIB$_INVSTRDES and the rest.
  An argument a routine can't reach is a signaled SS$_ACCVIO
  (`fault.go`'s `memoryFault`, through `Environment.SignalFailure`), and
  every LIBRTL CALL entry govax lacks has a stub (`missing.go`,
  `Missing`, codes from 1000) that signals SS$_UNSUPPORTED and
  GOVAX-E-NOTIMPL (`vmsdef.GovaxNotImplemented`) with its name. The process
  machinery they use (condition dispatch, the heap, memory) stays in
  `internal/corevms`, reached through `export.go`. Each further *RTL.EXE emulated
  gets a package like it. New routines are written from DIGITAL's manuals
  (clean room), and checked on VMS where a probe can: LIB$CREATE_DIR
  (`createdir.go`) against `testdata/credir/libcrd.mar`'s VMS 7.3 run
  (`TestLibCreateDirOracle`). The instruction routines (Phase 53: bit
  fields, ADDX/SUBX/EMUL/EDIV/ADAWI, EMOD and POLY, the interlocked queues
  and BBSSI/BBCCI, LOCC to MOVTUC, CRC; `bitfield.go`, `math.go`,
  `float.go`, `queue.go`, `chars.go`, `crc.go`) do their work with the
  CPU's own code, exported from `internal/cpu` as functions of addresses
  (`cpu.MemoryField`, `cpu.InsertInterlocked`, `cpu.LocateCharacter`,
  `cpu.MoveCharacters`, `cpu.CRC`, ...); `testdata/lib53`'s probe
  (`TestLib53Oracle`) matches VMS's run of all 132 cases. XFC$SHIM code
  64 is DCL's `EXE$CLI_COMMAND`, so no LIBRTL routine may use it
  (`TestCLIShimCodeFree`). Phase 54: the table spans LIBRTL2.EXE too
  (each name's image is `vmsdef.ImageSymbols`'s; LIB$CVT_DX_DX,
  `cvtdxdx.go`). **JSB entries** (`JSBRoutines`, a
  `corevms.JSBShimFunc` on R0–R6) have stubs that push their code for
  `XFC #XFC$JSBSHIM` (selector 5, `corevms.JSBShimStub`), and a
  condition one signals is raised in its caller's frame; **data
  entries** (`Tables`, `tables.go`: LIB$AB_ASC_EBC, LIB$AB_EBC_ASC,
  LIB$AB_UPCASE) are copied after the stubs (`ShimLink.Data`). Every
  LIBRTL and LIBRTL2 entry resolves (missing JSB stubs, `MissingJSB`,
  codes from 2000; LIBRTL2's `LIB$AB_` tables excepted). Dynamic
  strings (`dynstr.go`, LIB$SGET1_DD and the SFREE routines) keep a
  heap block while it holds the text (`Environment.BlockSize`), and
  `writeString`'s class D output shares the rule. Beside them `copy.go`
  (SCOPY, ANALYZE_SDESC), `strfuncs.go` (LEN, CHAR, ICHAR, INDEX),
  `translate.go`, `cvttb.go`, `lookupkey.go` (and govax's
  `$LIB_KEY_TABLE` macro), `locale.go`. Phase 55: the service jackets
  (`jackets.go`, through `corevms.Environment.CallService` and a scratch
  buffer in the routine's frame), the item routines (`items.go`, over
  `corevms`'s `ProcessItem`/`DeviceItem`/`SystemItem` and the item text
  forms in `corevms/itemtext.go`, shared with the lexical functions in
  two `Style`s), the event flag and LUN pools (`resources.go`, highest
  first) and the timers (`timers.go`; per-image data in
  `Environment.ImageData`; SHOW_TIMER's action routine is a tail call,
  `CallRequest.Tail`), `misc.go` (AST_IN_PROG, ASN_WTH_MBX, WAIT,
  GET_USERS_LANGUAGE and the `vax.language` key), and `protection.go`
  (FORMAT/PARSE_SOGW_PROT, PARSE_ACCESS_CODE, GET_ACCNAM's FILE
  table). Phase 56: the time arithmetic (`times.go`), conversions
  (`cvttime.go`, the LIB$K_ operations as a table; CVT_VECTIM over
  `corevms.VectorTime`), `days.go`, and the formatting routines: the
  mnemonics and parser (`dtformat.go`), the context (`dtcontext.go`, a
  tagged heap block with Go state per image; what INIT didn't give comes
  from the logical names), output (`dtoutput.go`) and input
  (`dtinput.go`, a format-driven matcher); the predefined formats and
  the system's default names are `internal/lnm/dtformat.go`'s.
  LIB$PUT_OUTPUT is here too (`output.go`); kernel.asm's
  old interrupt-driven one is now its private `EXE$PUT_OUTPUT`.
  LIB$GET_FOREIGN (`foreign.go`) returns `Environment.CommandLine`: a
  foreign command's text (DCL symbols, `internal/dclshell/dclsym.go`), or
  what follows the image on `govax run IMAGE text...`.
  LIB$GET_INPUT (`input.go`) reads a line from the terminal with the
  terminal's rules (`Environment.ReadInputLine`). LIB$SPAWN (`spawn.go`,
  Phase 48) reads its 13 arguments and calls `Environment.Spawn`. The
  subprocess runs the console's own DCL (`internal/dclshell/subcli.go`,
  Phase 50's subtask 19): its interpreter is a goroutine that takes
  turns with the engine (strict handoff through its stub's shim,
  `EXE$CLI_COMMAND`: resume, then a `cliYield` to wait, give the CPU up
  after a command, call an image, or log out), with the process's own
  `Shell` (its RTL, Logicals, ContainerSession, Out, symbols, levels,
  $STATUS, ...) the interpreter's current one while it runs
  (`useShell`; `Machine.ProcessOne` is process 1 throughout, `subCLI`
  the subprocess's CLI). RUN there is
  `subprocessRun`; `processOneCommands` (DEBUG, ASM, VMINIT, ...)
  are VAX_NOTSUBPROC. DCL's SPAWN (`internal/dclshell/spawncmd.go`) calls
  LIB$SPAWN in process 1; in a subprocess (Phase 51) it calls corevms's
  `Spawn` from Go and waits with `AwaitSpawn` through a `cliYield`
  (`spawnInSubprocess`).
- `internal/mthrtl` — MTHRTL.EXE's routines (Phase 77; usable by any
  program, not part of FTNRTL), beside `internal/librtl` and using its
  exports. `routines.go` is the tables (`Routines`, `JSBRoutines`: a name and
  a function, the code 4000 plus the entry's offset over 8), `Links` (a stub
  for every entry of the vector, JSB for a `MTH$..._Rn` name), and `Register`
  (NOTIMPL for an entry no table has). `float.go` moves values between
  memory, registers, and `vaxfloat.Value`s; `condition.go` signals with the
  reserved operand as the R0 and R1 a handler continues with. `engine.go` is
  the functions in `math/big`, each taking a precision (a routine asks for its
  format's plus 40 bits, and rounds once with `vaxfloat`; Go's `math` isn't
  used for a result, so every host gets the same bits); `constant` holds ln 2
  and ln 10, made on first need. `function.go` makes a table's routine from a
  `function` and a format (`callEntry`, `jsbEntry`; `binaryFunction` and
  `callBinaryEntry` for ATAN2's two arguments; `pairFunction`, `callPairEntry`,
  and `jsbPairEntry` for SINCOS's two results), and turns the function's error
  into the condition, an underflow only if the caller set FU.
  `enginetrig.go` is the engine's angles: `pi` to as many bits as an H angle
  needs (`computePi`, in fixed point; 16,700 bits for the largest),
  `reduceRadians` (it looks at how far the difference cancelled, and tries
  again with more bits if too far), `reduceDegrees` (exact, in integers, so a
  multiple of 90 gets exact answers), one series for a sine and cosine
  together (`factorialSeries`, which alternates or not), and `arcTan`,
  `arcSin`, `arcCos`, `arcTan2`. `trig.go` makes radians' and degrees' functions
  from these. `enginehyper.go` is `sinhCosh` (exponentials, or that series below
  1) and `arcTanh`; `hyperbolic.go` makes the routines, the sine, cosine, and
  tangent by `trig.go`'s makers on `sinhCosh`. The manual's Table 1-1 is
  `floating.go` (`wholeNumber`, `remainder`, conversions), `integer.go` (`width`,
  `returnInteger`, `integerEntry`, `wholeEntry`, the bit functions), and
  `extreme.go` (maximum and minimum, any number of arguments, through a `loader`);
  `condition.go`'s `trapError` is a hardware exception (`SS$_FLTOVF_F`, ...) as a
  function's error, where the other routines signal `MTH$_` conditions. `complex.go`
  is the complex functions and parts: `complexEntry`, from a `complexFunction` and a
  `complexLoader`, an F result in R0 and R1 and a D or G one through the first argument;
  `sumOfSquares` is exact, so the logarithm is right near the unit circle. `ots.go` is
  the 28 `OTS$` routines, by value (`valueArguments`, `loadRegisters`) with results in R0 up
  (`returnWords`, `failInRegisters`): `power`, `integerPower`, `complexPower`,
  `complexIntegerPower`, `complexQuotient`, `complexProduct`, `integerPowerOfEntry`.
  `random.go` is `MTH$RANDOM`: the manual's generator, or with `vax.runtime.random`
  true each new seed from `crypto/rand`.
- `internal/lbrrtl` — LBRSHR.EXE's routines (Phase 90, subtask 10), beside
  `internal/mthrtl`: a stub for each entry of LBRSHR's vector (5 bytes
  apart; code 5000 plus the offset; the data cells LBR$GL_CONTROL and
  LBR$GL_RMSSTV a longword of 0), NOTIMPL for those it lacks.
  `control.go` is the control indexes (Go state per image), OPEN (a
  library read whole through RMS's name rules; one to create or update an
  `lbr.Updater`), CLOSE (writing it back, `writeLibrary`),
  GET_HEADER (`lbr.Library.HeaderInfo`), SET_INDEX, the modes, and
  RET_RMSSTV; `records.go` LOOKUP_KEY and GET_INDEX (`lbr.Index.Find` and
  `Select`, the two case rules), FIND, GET_RECORD, and `callWith` (a
  callback's arguments below SP); `help.go` GET_HELP (`help.Lookup` and
  `help.Lines`) and OUTPUT_HELP (a `help.Session` over the program's
  output and input routines); `write.go` the writing routines and
  SET_MODULE (subtask 11b), each on the control's `lbr.Updater`;
  `history.go` PUT_HISTORY, GET_HISTORY, SEARCH, and FLUSH (11c);
  `nam.go` the NAM blocks INI_CONTROL and OPEN take (11d); `hold.go` the
  library's file held while it's open (an ACP access, `rms.Session.HoldFile`),
  another process's open waiting for it (`corevms.Environment.WaitFor`).
  Strings through `librtl/export.go`.
- `internal/testproc` — tests in processes of their own (2026-11-25), for
  tests only: `Isolate` runs a test or subtest in a child test process
  (the same binary, `-test.run` for that one test) and reports its result,
  so a test that changes the current directory, the environment, or
  settings can run beside parallel ones; `Parallel` is `t.Parallel` but in
  a child; `Shared` computes a value once per `go test` run across its
  processes (a file under `Main`'s directory, behind `internal/hostlock`).
- `internal/uaf` — the authorization file (Phase 95): a leaf package
  (standard library, `vmsdef`, `hostlock`, `golang.org/x/crypto/argon2`).
  `File` (accounts and identifiers, each identifier's holders by UIC),
  `Record` (an account), JSON names for UICs, privileges, flags, and
  attributes; `Load`/`Parse` (an error names the line), `Save`, `Update`
  (under a host lock), `Ensure`, `Default` (SYSTEM with process 1's values,
  DEFAULT with VMS 7.1's), `HashPassword`/`CheckPassword` (Argon2id).
- `internal/jobqueue` — the queue database (Phase 98, subtask 4): a leaf
  package (`security`, `vmsdef`, `hostlock`). `Database` (`Manager`,
  `Queue`, `Job`), the JSON file in VMS's forms (`names.go`), `Load`,
  `Save`, `Update`, `Read` under a host lock, and `LockManager`, the
  session running the manager's lock. The rules are two tables,
  `queueRules` and `jobRules` (an operation by state, a refusal a
  `Refusal` naming its JBC$_ condition), with entry numbers, `NextJob`,
  `ReleaseDue`/`NextTime`, `Finish` (requeued, retained, or removed), and
  `Recover` (a new session's start). It checks no access: corevms does.
- `internal/authorize` — AUTHORIZE (Phase 95): a `Utility` run over a
  `Store` (the System's authorization file) with the process's
  credentials; `authorize.dcl` its grammar; accounts (`accounts.go`,
  `fields.go`), identifiers (`identifiers.go`), SHOW and LIST
  (`show.go`, `report.go`), the UAF messages (`messages.go`); the file's
  profile SYSUAF.DAT's. HELP through `Utility.Help`.
- `internal/securertl` — SECURESHR.EXE's routines (Phase 93, subtask 10),
  beside `internal/lbrrtl`: the security services VMS keeps in a
  shareable image, `$PARSE_ACL`, `$FORMAT_ACL`, `$CHANGE_ACL`, and
  `$CHECK_ACCESS` (subtask 13a: a user of the System's table of accounts,
  `corevms.UserAccount`, `AddUser`, checked by `$CHKPRO`'s items,
  `corevms.CheckAccessItems`; `$CHKPRO` itself is `corevms/chkpro.go`, and
  both rest on `security.ThirdParty`), at the transfer vector
  offsets VMS 7.1's SEC93.EXE held, codes from 6000; SECURESHRP is among
  the machine's `runtimeLibraries`. An ACE's text both ways, the line
  layout, and `$CHANGE_ACL`'s matching are `internal/security`'s
  `acetext.go`, for DCL to share, and the ACL editor `$CHANGE_ACL`,
  `$GET_SECURITY`, and `$SET_SECURITY` share is its `acledit.go`
  (`ACLEdit`); a file's profile as a service reaches it is
  `rms.SecurityObject` (`rms/secobject.go`). `$GET_SECURITY` and
  `$SET_SECURITY` are system services (subtask 13b,
  `corevms/getsecurity.go`; devices, volumes, logical name tables, and
  security classes as objects, `corevms/secobjects.go`).
- `internal/disasm` — the disassembler (Phase 11; moved out of `internal/asm` in
  Phase 41 so other packages can use it): `Disassemble` decodes one instruction
  with `internal/cpu`'s table into a `Decoded` of structured `Operand`s
  (`operand.go`: mode, registers, displacement, value, and the `Target`
  address where it's known). `String` (`format.go`) renders the text
  `internal/asm` reassembles; `Format(Options)` (`symbolic.go`) renders in a
  `Style`, `StyleDebugger` being the VMS debugger's `EXAMINE/INSTRUCTION`
  text, with names from a caller's `Symbolizer` (and, optionally,
  `ConstantNamer` and `CellNamer`). It knows no symbols itself. It imports
  `cpu` and `vaxfloat`, never `asm`. `cpu.RegisterName` and
  `cpu.DataType.FloatFormat` are shared by the CPU, assembler, and disassembler.
- `internal/symtab` — a symbol table searched both ways (Phase 41): `Table`
  by name (ignoring case) and by address (`At`, and `Nearest` for
  `NAME+offset`), each `Symbol` with `Flags` (entry, label, data, literal,
  psect, module, global, ...) and a `Scope`. The assembler's `Symbols()`, the
  console's `SymbolTable`, and `internal/dbgsym` all keep their symbols in
  it. A leaf package.
- `internal/vmsimage` — decodes a VMS image file's header blocks, ISDs, and
  fixup section (`ReadImage`; moved out of `internal/anl` in Phase 41, and not
  named `image` so as not to shadow Go's). Exports the `IHD`/`ISD`/`IAF`/`SHL`
  layouts; `DSTBlockCount`/`GSTRecordCount` read the IHS's 32-bit sizes.
- `internal/dbgsym` — an image's debug symbol table (Phase 41): `Read` turns
  the DST (`read.go`, `records.go`), the line-number program (`lines.go`),
  source correlation (`source.go`), the debug module table (`dmt.go`), and the
  GST (`gst.go`) into a `Program` of modules, routines, labels, data,
  psects, and lines, relocated by the image's load base. Lookups go both
  ways: `Lookup` of a path (`MOD\ROUTINE\LABEL`), `AddressOfLine`, and
  `Symbolize`/`LineAt`/`RoutineAt`/`ModuleAt` of an address, by the
  debugger's rules (`symbolize.go`; `Names` adapts it to
  `disasm.Symbolizer`). Its rules come from the probe in `testdata/dbg`
  (VMS 7.3 debugger sessions, `vax/*.dlg`, and their images). The console
  keeps one per loaded image (`ICB.Debug`) for `DISASSEMBLE` (symbolic by
  default), the trace, `STEP`, `SHOW CALLS`, and path names and `%LINE n`
  in expressions (`dbgnames.go`, `dbgtrace.go`, `dbgcalls.go`);
  `TestDebuggerOracle` matches `DISASSEMBLE` with every symbolic
  `EXAMINE/INSTRUCTION` in the sessions. Groundwork for a debugger.
  `traceback.go` (Phase 70): `TraceName` names a PC as the traceback
  dump does (a routine within 400 bytes, compared signed, then the
  psect contribution, then nothing; the line of the PC for a fault, of
  the byte before it otherwise), checked on `testdata/tb70`'s images.
- `internal/asm` — assembler (Phase 11). Two dialects share one core
  (Phase 27): the console's `ASM` (absolute, into emulated memory, eVAX
  directives) and MACRO-32 (`SetDialect(DialectMACRO)`: psects, relocation
  trees, every error reported, and `Object()` for a `.OBJ` module). Phase 28's
  macro facility is in both: macro definitions and calls (`macros.go`,
  `macroargs.go`), repeat blocks (`repeat.go`), and a stack of sources
  (`source.go`); the MACRO dialect also searches macro libraries
  (`MacroLibrary`, `maclib.go`) handed in by the console's MACRO command.
  `overwrite.go` keeps a field stored twice (as `$FAB` does) as real MACRO
  writes it. Phase 29 adds MACRO listings: `SetListing` records a
  `listLine` per source line (`listing.go`), and `Listing` lays out the
  source pages (`listpage.go`), the listing controls (`listctl.go`),
  messages, the cross reference (`xref.go`, `SetCrossReference`), and the
  closing pages (`listclose.go`), as real MACRO lays them out. `Object()`
  writes traceback (TBT) records by default (`traceback`; `SetFunctions`
  is `/ENABLE=`/`/DISABLE=`, and the console maps `/DEBUG` onto it).
  With `.ENABLE DEBUG` (`/DEBUG`), it writes debugger (DBG) records too
  (`debug.go`, Phase 29's subtask 12): the line-number table, whose DBG
  records go out among the TIR records as real MACRO's do, and, with
  traceback, a symbol record for each symbol, typed by the data
  directive after a label. `TestDebugRecords` matches 13 real `/DEBUG`
  objects whole; FORTH's (`TestDebugRecordsForth`) differs only in the
  `$$` symbols VMS's and govax's STARLETs define.
- `internal/obj` — the VAX object language (Phase 27): reads, writes, dumps, and
  checks `.OBJ` object modules, keeping every record so a real VAX object
  round-trips byte for byte; `Builder` packs a module's psects, symbols, and TIR
  commands into records. Codes and layouts come from `vmsdef.Symbols`
  (the VAX object language names of VMS 7.3's `objfmt.sdl`). Host files hold records in ODS-2's
  on-disk variable-length layout (`ReadRecords`/`WriteRecords`).
  `dst.go` (Phase 29) decodes and encodes the debug symbol table (DST)
  records TBT and DBG records carry, and builds real MACRO's four
  traceback records; their layouts come from real objects (clean room),
  checked against `docs/DEBUG-RECORDS.md`. `dbg.go` builds the debugger
  records' (symbols with descriptors, source correlation, line-number
  commands), and `dbglines.go`'s `LineTable` packs a line-number table
  into DBG records as real MACRO does; `Builder.Insert` places them among
  the TIR records, and `Builder.Debug` adds the symbol records.
  and `obj.Dump` shows them. `Builder.Traceback` adds TBT records.
- `internal/rms` — RMS (`SYS$CREATE`/`CONNECT`/`OPEN`/`CLOSE`/`GET`/`PUT`/`RENAME`,
  and Phase 33's `PARSE`/`SEARCH`/`DISPLAY` with NAM blocks and XABs) file
  I/O backed by the sibling Go module `github.com/tucats/ods2`'s real ODS-2
  volume/file implementation, plus the `MOUNT`/`DISMOUNT`-facing `MountTable`
  (Phase 22). Also decides whether a typed file name means a host file or a
  volume file (`Session.Locate`, `location.go`) and reads/creates record files
  on either side (`ReadRecordFile`/`CreateRecordFile`, and `RewriteRecordFile`,
  which keeps a volume file's version; `recordfile.go`; Phase
  27). The sole place in this project allowed to import `ods2`; owns its
  own IFI (open-file) table separately from `internal/corevms`'s state, since it
  tracks real `ods2` handles Phase 10's RTL layer never needed. `go.mod`
  pins a tagged `ods2` release, so a plain clone builds; a local, gitignored
  `go.work` (`use .` / `use ../ods2`) overrides it with the sibling checkout
  for co-development (see `docs/planning/PHASE-22.md`'s "Dependency: `go.work`, not a
  `replace` directive"). Because the workspace hides a stale pin, when govax
  starts using new `ods2` API, tag and push `ods2`, then
  `GOWORK=off go get github.com/tucats/ods2@vX.Y.Z` and check
  `GOWORK=off go build ./...` before pushing govax. Name processing
  (`name.go`: default names, related files, logical names, search lists)
  is shared by every service, and `$SEARCH` (`search.go`) keeps VMS's two
  kinds of wildcard context; Phase 33's runtime oracle (`testdata/mar/rms3`,
  `TestRMS3Oracle`) checks them against VMS 7.3 byte for byte.
  `Session.CreateDirectory` (`createdir.go`, Phase 34) is the console's
  `CREATE/DIRECTORY` (`internal/dclcmd/create.go`): ods2 lays the directory
  files out (`volume.CreateDirectory`, `filespec.CreateDirectoryPath`), and
  `TestCreateDirectoryOracle` (`testdata/credir`) checks headers and
  messages against VMS 7.3's run. A RAB connected to the terminal reads lines from the
  console's input, prompting with RAB$L_PBF when RAB$V_PMT is set
  (`terminal.go`; with the shared terminal, through
  `Context.AwaitTerminal`, Phase 46). A name whose device is a mailbox or
  NL: opens a `RecordDevice` stream from `Context.Devices` (`recdevice.go`,
  Phase 46; `internal/corevms` is the opener). Phase 47: files shared
  between processes. Every `$OPEN`/`$CREATE` and IO$_ACCESS goes through
  ods2's `Volume.Access` (`sharing.go`: the File Applications guide's
  per-operation FAC/SHR rule over a per-file list of RMS openers, and
  ods2's coarser write/no-read/no-write counts underneath; RMS$_FLK,
  SS$_ACCONFLICT), and while a
  file is open every opener shares ods2's one `*File` (the FCB: header,
  extents, end of file); a file deleted while open goes at its last close.
  RAB$V_EOF appends (RMS$_NEF otherwise); a stream on a file others may
  use writes each record through at the current end of file. Record
  locks (`recordlock.go`, by RFA, on `Context.Locks`), `$FLUSH`,
  `$ERASE`, `$FREE`, `$RELEASE`; `$SEARCH` contexts reopen directories
  each call; `MountTable.VerifyVolume` (`verify.go`) checks a volume;
  DISMOUNT refuses a volume with files open (`DismountAll` forces).
  Phase 49: each stream's current and next records (`stream.go`, the
  File Applications guide's Table 8-3), shared by `$GET` and `$FIND`
  (`locate`; sequential or by RFA), and `recordops.go`'s `$FIND`,
  `$UPDATE` (in place, same length), `$TRUNCATE`, `$DELETE` (RMS$_IOP
  on sequential files), `$REWIND`; `$PUT` with RAB$V_TPT; one stream may
  both read and write. User file open (`ufo.go`, FAB$V_UFO): `$OPEN`/
  `$CREATE` hand the file, as an `ACPFile`, to a channel
  (`Context.AssignFileChannel`), its number in FAB$L_STV; `ACPFile`'s
  `ReadPage`/`WritePage` are a section's page I/O. A write-shared UFO
  needs FAB$V_UPI (RMS$_SHR), as does a UFO asking for write access
  shared with readers (VMS 7.1's table, `testdata/vms93`), a UFO `$CREATE` ends the file at block
  ALQ, and a UFO of a device that holds no files is a plain channel to
  it. A stream file's `$UPDATE` may change a record's length (written
  over the bytes there, as VMS does). RMS's share of the I/O counts is
  a model fitted to VMS's (`iocount.go`, `Context.CountIO`).
  Phase 51: `Session.Directory` lays out DIRECTORY as VMS 7.3 does
  (brief columns, /SIZE, /DATE, /FULL, totals; every version when none is
  given; a list of specs by `speclist.go`'s `SplitSpecList` and
  `TemporaryDefaults`, the User's Manual's 4.3.3: node, device, and
  directory carried, elements in one directory under one heading),
  `Session.NotFound` is a missing file's expanded name and
  RMS$_FNF/DNF for DCL's messages, `fileattr.go` copies a header into a
  `FileAttributes` (F$FILE_ATTRIBUTES, DIRECTORY), `dump.go` reads blocks
  and records with RFAs for DUMP, and `$PUT` and DCL's WRITE record the
  longest record (FAT$W_RSIZE, `noteLongest`). ods2's writer ends a
  block's variable-length records with VMS's FFFF word.
  Phase 64: `pagefile.go`'s `Session.OpenPageFile` opens or creates the
  page file (a host file, or a volume file contiguous-best-try, held
  with exclusive access, resized to the size asked for, given VMS's
  page file attributes by `markPageFile`), a `PageFileStore` whose block
  I/O bypasses the record layer and never extends the file, so a fault
  in the middle of an RMS call can use it. DISMOUNT of the page file's
  volume is refused with VMS's messages (`FilesOpenError`).
  Phase 68: `shareable.go`'s `ImageLocator` is the image activator's
  search, shared by RUN and LINK: an image its `Emulated` hook claims
  (the machine's; LINK has none) unless a logical name of its name is
  defined, then `Session.FindShareableImage` (the name parsed with the
  default `SYS$SHARE:.EXE`, each element of a search list in turn),
  then the host; a missing image is an `ImageNotFoundError` with the
  spec RMS tried last. Phase 74: last of all `Builtin`, an image govax
  carries (FTNRTL), found as `FoundImage.Builtin`, named
  `BuiltinSpec`'s "FTNRTL.EXE (built into govax)".
  Phase 81: `relative.go` is relative files (subtask 9); `keyedput.go` is `$PUT` by record number on FIX sequential files
  (`streamContext.heldEnd`, what it does to a sequential `$PUT` after it), `fop.go`
  FOP's TMP, TMD, DLT, SPL, and SCF, and `blockio.go` `$READ`, `$WRITE`,
  `$DISCONNECT`, and RMS$_UPI. FIX records pad to a word, in ods2's reader and writer
  (`FixedRecordOffset`).
  Phase 69: `saveset.go`'s `OpenSaveSet` (a save set as an
  `io.ReaderAt`), and `restore.go`'s `Session.RestoreFile`: one
  `backup.File` made on a volume with every saved header field, its
  allocation (`ErrNoContiguousSpace`), data, and ACL (ods2's
  `volume.SetACL`), the missing directories made with revision 1 as
  VMS's BACKUP makes them, a saved directory file made as a directory;
  or on the host by COPY's rule (`restoredAsText`). DIRECTORY/FULL
  shows ACLs (`aclText`). `save.go`: `Session.SaveSearch` walks an
  input specifier in VMS BACKUP's order (a directory's entries in order,
  a `[dir...]` search going into each subdirectory where its .DIR entry
  is, that directory saved too, `Walked`), each `SaveFile` with its
  `backup.Attributes` from the header, entry, and directory, and `Read`
  (ACP access denying writers; ACCONFLICT); `CreateSaveSet`/`Finish`
  make the save set file (fixed records of the block size).
- `internal/link` — the VAX linker (Phase 30): builds a VMS executable image from
  `internal/obj` modules, laid out as real LINK lays images out (byte for byte on
  the fixtures). The console's `LINK` command (`internal/dclcmd/link.go`) drives it.
  Undefined symbols come from symbol sources (`source.go`, `libsource.go`):
  IMAGELIB.OLB plus shareable images' GSTs, STARLET.OLB, then govax's own tables
  (`internal/dclcmd/linksource.go`). With traceback (the default), pass 2
  also runs each module's TBT records into the image's debug symbol table,
  which follows the image's other blocks and the IHS block points at
  (Phase 29); DBG records are skipped. `LINK/DEBUG` (`Options.Debug`,
  Phase 29's subtasks 16 to 20) runs the DBG records into the DST with the
  TBT records, sets IHD$V_LNKDEBUG, and adds the debug module table and
  global symbol table after the DST (`debug.go`). The three real `/DEBUG`
  images (TRDBGLNK, TRLNKDBG, FORTH) match byte for byte, except that
  govax pads the GST to a whole block where real LINK ends the file
  mid-block (Decision 7). Fixup cells for a shareable image follow
  the image's own global symbol table (`orderCells`, `fixup.go`).
  Phase 68: the options files (`options.go`, `OptionsParser`, every
  VAX LINK option but UNSUPPORTED=), clusters and the allocation passes
  (`cluster.go`: CLUSTER=, COLLECT=, PSECT_ATTR=, BASE=, DZRO_MIN=,
  ISD_MAX=, IOSEGMENT=), `Options.Shareable` (`shareable.go`: the
  image at base 0, its section types, GSMATCH, its fixup section and
  `.ADDRESS` list; `universal.go`: the GST from UNIVERSAL= and
  `.TRANSFER`'s `OPR_REDEF`, also written as an `.STB` by
  `Image.SymbolTable`), based images, and `/FULL` maps (`mapfull.go`).
  `ReadShareableImage` reads a shareable image's GST and sections, VMS's
  or govax's, for a link against it; the images a link uses get their
  clusters in the order their sources supplied them.
- `internal/lbr` — the librarian file format (Phase 30): reads `.OLB`/`.MLB`/etc.
  libraries, their B-tree indexes and module records, including DCX data-reduced
  libraries (`dcx.go`) such as STARLET.OLB. Writes them too (Phase 28): `Builder`
  (`Create`/`Edit`, `Insert`/`Replace`/`Delete`, `Bytes`) lays a library out as
  VMS's librarian does, and `MacroModules`/`ObjectModules` (`input.go`) apply
  LIBRARIAN's rules for turning macro source and object files into modules;
  `List` is LIBRARY/LIST's listing, in LIBRARIAN's own formats. The console's
  `LIBRARY` command (`internal/dclcmd/library.go`) drives it. Imports only
  `internal/obj`, `internal/vmsimage`, and `internal/vmsdef`. Phase 68:
  `ShareableModule` (`shareable.go`) is LIBRARY/SHARE's module for a
  shareable image (its GST's header and end records, its ident, its
  universal symbols); LINK searches such libraries by name and through
  LNK$LIBRARY (`internal/dclcmd/userlib.go`, `/[NO]USERLIBRARY`).
  Phase 90: `update.go`'s `Updater` changes a library in place, call by
  call, for the LBR$ writing routines (`internal/lbrrtl`), its blocks as
  VMS 7.1's LBRSHR leaves them (B-tree splits, index blocks between data
  blocks, deleted blocks' list). `librarian.go` (subtask 11e) is what
  LIBRARY does to an existing library: `Updater.PutModule`, LIBRARIAN's
  history records and LIBRARY/LIST/HISTORY's section, and `Rebuild`
  (`/DATA`).
- `internal/backup` — VMS BACKUP save sets (Phase 69): a leaf package
  (standard library only). `Read` takes any `io.ReaderAt` (a volume
  file or a host file), the block size from the first block's header;
  block headers and their CRC-16 checksum, the data CRC-32 (checked only
  with `Options.CheckCRC`, `/CRC`, as VMS 7.1 does), records, the
  `Summary` and each file's `Attributes` (the FAT area kept whole), and
  a damaged block rebuilt from its redundancy (XOR) group
  (`Recovered`, `Lost`); `File.Data`, `Missing`, `HeaderOnly`. Tested on
  `testdata/backup69/vax`'s save sets against VMS's listings.
  `writer.go` (subtask 11): `Writer` lays a save set out as VMS 7.1's
  BACKUP does (records padded to 16, data records of whole blocks never
  crossing a block, the null record, block headers naming the current
  file, XOR blocks, CRCs; `Saved` reports a file once its block leaves
  the buffers); `TestRewriteVAXSaveSets` rewrites every VMS save set
  byte for byte. The command is `internal/dclcmd/backupsave.go`, and
  `TestBackupSaveOracle` replays the probe's saves against VMS's.
- `internal/isam` — RMS's indexed files on disk (Phase 88; `doc.go` explains the structure): a leaf package over a
  `Blocks` interface, knowing nothing of FABs or VAX memory, Prolog 3 only. `prolog.go` is `Open`, the key and area descriptors;
  `key.go` each type's order, a key's value in a record; `bucket.go` buckets, index entries, data records and RRVs, SIDRs, and
  decompression; `search.go` `Find` (`Match`: RMS's ROP KGE, KGT, and REV), `First`, `Following`, `Walk`, and `Record` by RFA (an `Entry`
  is a key and an RFA, no bucket, so a split can't lose it); `dump.go` a text form that shows nothing past a free offset, for comparing
  files. Its tests read `testdata/idx88/vax`'s save set, ANALYZE's reports, and the run's log. `write.go` is `Create` (a `Spec`, its flags the descriptor's) and `Put`, through `WritableBlocks` (`Extend` says what the volume gave), `compress.go` both compressions, as VMS's to the byte (`CheckCompression`). `split.go` is what a full bucket does (data, SIDR, and index splits, RRVs, continuations, new roots; `PutLoad` is ROP LOA), and `check.go` `Check`, which walks a whole file for what no operation may leave; `growth_test.go` holds random loads to a model with it. `change.go` is `Update` (in place, its RFA kept, or by a split), `Delete` (closing up; a bucket's last record a deleted stub with its key; a moved record's RRV taken out; `fast` is ROP FDL, leaving the alternates' pointers), and `DropPointer` (RMS's taking out such a pointer when a search finds it); `change_test.go` replays the probe's changing cases and runs random changes against the model. `ExtendArea` is `$EXTEND`'s (the extent to come, which `allocate` takes next), and `PrologBlocks` the prolog's size. `load.go` is a fast load (CONVERT's): `StartLoad`, `Add`, `FinishPrimary`, `FinishAlternate`, building each key's tree from records in its order, the prolog held back until each key ends.
- `internal/diff` — DIFFERENCES' engine (Phase 116; `doc.go` has the rules and the
  cases that showed them): a leaf package. `Ignore.Prepare` (`ignore.go`) turns a file's records
  into what `/IGNORE` leaves to compare; `Compare` (`compare.go`) finds the sections by
  the rule fitted to VMS 7.1's listings (`resync`, `square`); the forms are functions of
  a `Result` (`listing.go`'s `Merged`, `forms.go`'s `Separated`, `Parallel`,
  `ChangeBars`, and `List`, their order; `radix.go`'s dumps; `slp.go`); `echo.go` is
  the closing echo's line breaking. Knows nothing of RMS or DCL.
- `internal/sumslp` — SUMSLP's engine (Phase 117; `doc.go` has the rules and the cases that
  showed them): a leaf package. `parse.go` reads an update file into `Edit`s (locators
  modulo 65,536, ".", each edit's audit trail, SLPSYNERR, PRMEOF, EDOUTSEQ); `Apply` (`sumslp.go`)
  merges every file's edits and applies them in one pass, giving a `Result`'s output records,
  listing `Line`s, `Head`s for `/HEADER` (`Headed`), and `Long` for an input record past 255 bytes;
  `Listing` (`listing.go`) lays out the pages. Knows nothing of RMS or DCL.
- `internal/fdl` — the File Definition Language (Phase 88, subtask 10b; `doc.go` has VMS's rules): a leaf package. `Parse` turns an FDL file's text into a `Definition` of `Section`s and the `Message`s VMS's parser gives, from `table.go`'s table of every primary and secondary. `rms/fdlcreate.go`'s `Session.CreateFDL` makes a file from a `Definition`.
- `internal/anl` — VMS's ANALYZE utility (Phase 38): `AnalyzeObject` turns an
  object file's records into report `Line`s exactly as VMS 7.3's ANALYZE/OBJECT
  words them (`object.go`, `gsd.go`, `tir.go`, `dump.go`, errors in
  `check.go`), and `Pager` (`page.go`) lays them out on ANALYZE's pages, by a
  page-break rule reconstructed from real output (`Line.Keep`/`Spill`;
  docs/planning/PHASE-38.md). `TestObjectPages` matches all 54 `.anl`/`.obj` pairs in
  `testdata/mar` byte for byte but for the time; `testdata/kinds.txt` shows
  the layouts no fixture settles. ANALYZE/IMAGE (Phase 40) is beside it:
  `vmsimage.ReadImage` decodes an image's header blocks, ISDs, and fixup
  section, and `AnalyzeImage` (`imagehdr.go`, `imagefix.go`) reports them on
  the same `Pager` (`TitleImage`). ANALYZE/RMS_FILE (Phase 88) is `rmsfile.go`, with a page layout of its own, over `isam.Inspector`. `TestImagePages` matches all 29
  `.ani`/`.exe` pairs (`testdata/link/vax`, `testdata/mar/list/vax`,
  `testdata/mar/round/vax`) byte for byte but for the time;
  `testdata/imagekinds.txt` shows the unconfirmed layouts. Debug table
  contents aren't shown (future expansion). The console's
  `ANALYZE/OBJECT` and `ANALYZE/IMAGE` (`internal/dclcmd/analyze.go`,
  sharing `analyzeFiles`) find files (and object libraries' modules) and
  write the report; in `console.dcl` each kind of analysis is a qualifier
  switching to its own syntax.
- `internal/fortran` — the FORTRAN compiler (Phases 74–86;
  `docs/planning/PHASE-74 - FORTRAN plan.md`, `docs/FORTRAN-INTERNALS.md`): VAX
  FORTRAN V5.0 source in, an annotated MACRO-32 file out. A package per
  pass, each with a `doc.go` that teaches it; plain Go, knowing nothing
  of the machine, RMS, or the console (the FORTRAN command,
  `internal/dclcmd/fortran.go`, reads and writes the files). The driver
  is `Compile(Options, File) Result` (`compile.go`). `diag` is the
  messages: one table (`messages.go`) of identifiers, severities, and
  texts; a `Message` prints the line and a pointer to its column.
  `source` is the first pass (Phase 74, subtask 3): `Read` turns lines
  into a `Program` of every line (with its file, number, include depth,
  and kind) and `Statement`s (label, joined text, `Position` back to
  file, line, and column); fixed and tab format, comments, D lines,
  CDEC$ directives, the statement field's end (72 or 132), the
  continuation limit, `!` comments outside character and Hollerith
  constants (`comment.go`), and INCLUDE through an `Opener`
  (`include.go`). `format` (Phase 80) reads a format specification into
  a tree of `Item`s or an `*Error` at a character's offset, by VMS's
  FORRTL's rules (`TestVMSSyntax` reads `testdata/for80`'s VMS run);
  semantic analysis checks each FORMAT statement with it, and FTNRTL's
  interpreter is to follow the same grammar. `codegen` is the last pass (Phase 75, subtask 6):
  `Writer` is the MACRO file's layout (columns, the 132-character
  limit, `SourceLine`/`SourceLineAt`, an included line's prefix starting
  with its depth), and `Generate` writes the routines: the `DSC$K_`
  definitions used, then per routine a storage map, `$LOCAL` (cells,
  descriptor cells initialized but for their addresses), `$PDATA` (longword
  data, then texts), and `$CODE` (`routine.go`: blocks, calls, terminators;
  `expr.go`: Sethi–Ullman registers R0–R5, spill cells `$Xn` past a budget
  of 4, two-operand and INC/DEC forms, `.AND.` as BIC; `cond.go`: branches
  on comparisons and bit 0, short-circuit, every branch a byte branch around
  a `BRW`, a TST of what was just written left out), each source line
  before its code (`source.go`); names `unit.name`, numbered `.$Nn` past 31
  characters (`names.go`). Golden `.mar` files are in `codegen/testdata`,
  each assembled by `internal/asm`; the console's `TestFortranCodeRuns`
  links a program with a MACRO printing helper and runs it. `lex` is the second
  pass (Phase 75, subtask 2): `Lex` turns each `source.Statement` into a
  `lex.Statement` (its `Kind`, label, `Token`s with offsets back to the
  source, a logical IF's statement as `Then`, a typed FUNCTION's
  `FunctionType`, a keyword statement's `Body`) in three steps, each its
  own file: squeeze out blanks outside constants (`squeeze.go`, the same
  constant rules as `source/comment.go`), classify (`lex.go`: the IF
  test, the `=`/DO comma test, then the longest keyword of `kinds.go`'s
  table of every VAX FORTRAN statement; typed FUNCTION only at a unit's
  start; appendix A.4's PARAMETER p=c only before the unit's first
  executable statement, `oldParameter`), and tokenize (`tokenize.go`,
  with modes for DO's label and type lengths; `"17` an `IntegerConst`
  of `Radix` 8); FORMAT's specification isn't tokenized, a CDEC$
  directive's text is, its name first. `ast` is
  the syntax tree (Phase 75, subtask 3; every statement since Phase 76,
  subtask 2, `stmt.go`): a `File` of `Unit`s (`Prologue`, OPTIONS and
  directives before it; `Header`; a flat `Body`, END last; IF and DO
  blocks are sema's to match; `File.Trailing` after the last unit), a
  `StmtBase` (position, label, the lexer's `Kind`, `source.Statement`)
  in every statement, nodes shared by statements of one grammar and told
  apart by `Kind` (`AttrStmt` for SAVE, EXTERNAL, VOLATILE, ...;
  `PrintStmt` for PRINT, TYPE, ACCEPT, and READ f; `TransferStmt` for
  READ, WRITE, REWRITE with a control list, its unit, format, namelist,
  and record taken out of it; `AuxIOStmt` for OPEN to FIND), structure
  declarations nesting their statements (`StructureStmt`, `UnionStmt`,
  `MapStmt`), `BadStmt` keeping a statement's label after its message,
  untyped expressions (`Apply` is an array element or a function
  reference; `Substring`, `FieldRef`, `ImpliedDo`, `ComplexConst`,
  `HollerithConst`, `TypelessConst`, `BuiltinArg`, `AltReturn`), and
  `Dump` for golden tests. `parse` is the third pass: `Parse` forms the
  units (NOEND), gathers structure declarations (`blocks.go`), and calls
  each kind's function from `parsers`, which has one for every kind
  (`TestEveryKindParses`); an error reports and panics with a `bailout`
  that `statement` recovers; the I/O statements share `io.go`'s
  `controlList`, with a table of each statement's keywords; expressions
  are precedence climbing (`expr.go`); golden dumps are in
  `parse/testdata` (`-update` rewrites them). `sema` is the fourth pass (Phase 75,
  subtask 4): `Analyze` gives each unit a symbol table (`Symbol`: type,
  `Class` from declarations and use, dimensions, dummy position,
  `$LOCAL` offset), typed expressions (`Const`, `Var`, `Elem`,
  `ArrayRef`, `FuncRef`, `Unary`, `Binary`, `Compare`, explicit
  `Convert`; constants folded with `vaxfloat`), and a structured body
  (`If` with arms, `Do` holding its body), in two walks (`decl.go`'s
  declarations, then `stmt.go`'s statements with a stack of open
  constructs); labels are checked against each statement's path of open
  blocks (`labels.go`), and references between the file's units at the
  end (FUNCTYPE, ARGCOUNT). A name whose declaration failed is `broken`
  (no more messages), and a unit with a NOTIMPL declaration is
  `incomplete` (only `structural` messages and its own forms'
  NOTIMPLs). Since Phase 76 NOTIMPL is sema's, not the parser's
  (`notimpl.go`: `handled` says which statements it compiles,
  `unimplemented` reports the rest where the walk reaches them,
  `formWhat` names the expression forms it doesn't compile yet,
  `notImplForm` reports them whatever the declarations). Golden dumps are in
  `sema/testdata`. Since Phase 76's subtask 3 a `Type` is any of Table
  2-1's types and lengths (`Compiled` says which expressions take,
  `Align` its `$LOCAL` boundary), IMPLICIT is `implicit.go`, Figure
  1-1's order `order.go`, and statement functions are recognized
  (`StmtFunction`). Subtask 4: `evaluator` computes constant expressions
  from the syntax tree in every type (`constant.go`, `constfuncs.go`), so
  names aren't entered as variables; a PARAMETER name is class `Constant`
  with its `Value` (`parameter.go`), and an executable expression uses
  the evaluator only for forms it compiles only as constants (`folded`).
  Subtask 5: `arrays.go` reads array declarators (a `Dim`'s bounds are
  constants, or `LowerExpr`/`UpperExpr` for an adjustable array, whose code
  is Phase 79's; `checkArrays` runs after the declarations), and
  `ElementNumber` is an element's storage place for constant subscripts.
  Subtask 6: `common.go` (`CommonBlock`; `Symbol.Common` and `Offset` are a
  name's place in its block) and `equivalence.go` (groups of names merged
  list by list, placed in a block, lengthening it, or in `$LOCAL` whole,
  `equivGroup.place`; its comment works an example through). Subtask 7:
  `data.go` (DATA's and type statements' lists walked with their values,
  `Initial`s placed after layout, DATATWICE across a file's units) and
  `attributes.go` (SAVE's checks, classes `External` and `Intrinsic`, a block
  data subprogram's statements). `Compile` runs it after the parser, even after the
  parser's errors. `ir` is the fifth pass (Phase 75, subtask 5):
  `Lower` turns each `sema.Unit` into a `Routine` of `Params`, `Cells`
  (`$LOCAL`: the unit's variables, then `$Cn`/`$Sn` DO counts and steps,
  `$Tn` temporaries pooled per statement, `$Dn` descriptor cells),
  `Data` (`$PDATA`: `$Kn` constants and texts, `$Dn` descriptors, `$IOn`
  control blocks, one per contents), and basic `Blocks` in layout order
  (`Assign` and `Call` statements, each keeping its FORTRAN statement,
  `Source()`; `Jump`, `Branch`, `Return`, `NoReturn`), over expression
  trees (`Const`, `Load`, `Addr`, `Op`, `Cmp`) and `Mem`s (a cell,
  datum, or dummy `Param`, an offset, an index: indexed mode). Calls
  are taken out of expressions into temporaries; DO is a count computed
  before the variable is set; PRINT is FTNRTL's calls with a descriptor
  per item (`lowerstmt.go`); `arith` folds as it builds. `Check`
  verifies a routine; golden dumps (`Dump`) are in `ir/testdata`.
  `Compile` lowers a program without errors and generates its code,
  the module named for the first unit; `opt` is Phase 84's.
- `internal/fortran/dbgtable` — what `/DEBUG` tells the debugger (Phase 85): `Var` lines written as comments in the MACRO file (`codegen/debugtable.go`) and read by `Parse` (`debugger/fortran.go`); a leaf package.
- `internal/fortran/listing` — the compiler's listing (Phase 85): `Make` lays out an `Input` (the source's lines, the messages, where units start, TITLE and SUBTITLE, the maps' text) on 66-line pages. Not a pass: `listinginput.go` gathers its input from whichever passes ran.
- `internal/fortran/opt` — the optimizer (Phase 84): `Passes`, a list of `Pass`es run in order on each `ir.Routine`
  under `/OPTIMIZE`, with `ir.Check` after each, a failure a panic naming the pass. Without `/OPTIMIZE` it isn't run.
  `CodePasses` work on a routine's instructions (`codegen.Code`), called through `codegen.Options.Improve`, with
  `Code.Check` after each: `peephole.go` and `branches.go`. It imports `codegen`, not the reverse.
  `Graph` and `Storage` are its analyses, each a picture of one routine. `Passes` so far: `DoLimits`, `OneCharacter`, `Forward`,
  `Unreachable`, `DeadCode`, `DeferredIndexes`, `LoopInvariants`, `CommonSubexpressions`, `Registers`, and `Rotate`.
- `internal/fortran/sysdef` — govax's FORTRAN definition modules (Phase 83): `Module(name)` is `$SSDEF`, `$SYSSRVNAM`, and
  the rest as FORTRAN source, made from `vmsdef`, and `Library` the same as a `.TLB` (`mkforsysdef`). The compiler doesn't
  import it: `dclcmd`'s `fortranIncludes` searches it last.
- `internal/sysvol` — what the system volume holds (Phase 87): `Files()`, the table of every file (directory, name,
  `Text` or `Binary` format, `Supplied` or `Seeded`, and its built-in source in bootdata, ftnrtl, or sysdef);
  `Canonical`/`Records`/`Join`, the one form contents are written, compared, and summed in; the `Manifest`
  (`[SYSTEM]GOVAX$FILES.DAT`, a SHA-256 per supplied file); `Populate` over a `Volume` interface (RMS's in govax, a map
  in its tests). Plain Go: it knows nothing of RMS or the console.
- `internal/ftnrtl` — FTNRTL.EXE, the FORTRAN run-time library (Phase
  74, Decision 13): a shareable image written in MACRO-32 (`mar/*.mar`:
  `ftn_vector.mar`, the transfer vector, `.TRANSFER`/`.MASK`/`JMP`
  entries at fixed offsets; `ftn_control.mar`, FTN$VERSION,
  FTN$STOP, and FTN$PAUSE; `ftn_units.mar`, the unit table, units -4 to 119, each with its own FAB
  (Phase 81); `ftn_open.mar`, OPEN and CLOSE, `ftn_inquire.mar`, INQUIRE, `ftn_position.mar`, REWIND,
  BACKSPACE, and ENDFILE, `ftn_unformatted.mar`, unformatted sequential I/O, and
  `ftn_direct.mar`, DEFINE FILE and FIND, and `ftn_record.mar`, DELETE and UNLOCK, Phase 81; `ftn_keyed.mar`, the keyed READ's key, Phase 88;
  `ftn_edit.mar`, I, O, Z, and L editing, and `ftn_float.mar`, F, E, D, and G
  editing, Phase 80;
  `ftn_statement.mar`, the I/O statements' begin calls (FTN$WRITE_SL and
  the rest; the old FTN$PRINT_LIST and FTN$WRITE_LIST kept), FTN$IO_ITEM,
  and FTN$IO_END, on a stack of statement contexts, with the control
  block's layout, Phase 80; `ftn_format.mar`, the format interpreter,
  Phase 80; `ftn_listout.mar`, list-directed output in the
  context's record, Phase 75; `ftn_listin.mar`, list-directed input, Phase 80; `ftn_namelist.mar`, namelist input and output, Phase 80; `ftn_internal.mar`, internal files, ENCODE, and DECODE, Phase 80; `ftn_intrinsics.mar`, the intrinsic functions MTHRTL
  lacks, FTN$IISHFTC and FTN$JISHFTC, and since subtask 9 a routine for
  each function MTHRTL lacks that a program may pass as an argument,
  FTN$LEN to FTN$NWORKERS, Phase 78; `ftn_system.mar`, the system subroutines, Phase 83; `ftn_alloc.mar`, Fortran 90's ALLOCATE and DEALLOCATE, and the heap's array temporaries, Phase 104; of pointers, Phase 107), linked by `ftnrtl.opt` (the vector its own cluster, first;
  `GSMATCH=LEQUAL`; raise the minor id with each new entry), committed
  as `ftnrtl.exe` and embedded (`Files`, `Image`). `ftnrtl/build`
  assembles and links it with `internal/asm` and `internal/link` as
  `LINK/SHAREABLE/NOSYSLIB` would (the work `internal/rtlbuild`'s, shared
  with GOVAX$PLIRTL's build), times and tool names fixed so the
  build is reproducible; `go generate ./internal/ftnrtl` (`mkftnrtl`)
  rewrites the image, and `TestCommittedImage` checks it. The
  locator's `Builtin` and LINK's `builtinSource` find it last, through
  `internal/builtinimage`'s table, so
  `DEFINE FTNRTL` to an image of one's own takes precedence; the
  console's `TestFTNRTL` links and runs a MACRO program against both,
  in both paging modes. `internal/plirtl` (below) is built the same way.
- `internal/plirtl` — GOVAX$PLIRTL.EXE, the PL/I run-time library (Phase
  119, subtask 4; PHASE-119's Decision 13): govax's own library in VMS
  PLIRTL's role, a shareable image in MACRO-32 built as FTNRTL is. Its
  entries are `PLIG$` (never PLIRTL's `PLI$`, so both can be on one system),
  its condition values to be VMS's `PLI$_`. `mar/plirtl_vector.mar` is the
  transfer vector (`$$PLIG_VECTOR`; its reader's guide points to
  FTN_VECTOR.MAR's), `mar/plirtl_control.mar` `PLIG$VERSION` (offset 0,
  ^X00010000 and the text "GOVAX$PLIRTL V1.0") and `PLIG$STOP` (8, `$EXIT`
  with SS$_NORMAL; FINISH is Phase 127's), `mar/plirtl_stream.mar` PUT
  LIST to SYSPRINT (Phase 120, subtask 8: `PLIG$PUT_BEGIN` 16,
  `PLIG$PUT_ITEM` 24, `PLIG$PUT_END` 32; SYS$OUTPUT with RAT=FTN, an item
  edited by EDITPC at 31 digits and cut to its width, tab stops, the line
  size from `$GETDVI`, the last line written by an exit handler); a module
  per subject to come. `plirtl.opt` (the vector its own cluster, first;
  `GSMATCH=LEQUAL,1,2`,
  the minor id raised with each new entry), the committed `plirtl.exe`,
  embedded (`Files`, `Image`, `Name`); `plirtl/build` over
  `internal/rtlbuild`, `go generate ./internal/plirtl` (`mkplirtl`),
  `TestCommittedImage` and `TestImage` (each entry's offset). Found last by
  the locator and LINK (`internal/builtinimage`'s second row), so `DEFINE
  GOVAX$PLIRTL` to one's own build wins; on the system volume
  SYS$SHARE:GOVAX$PLIRTL.EXE, with its sources, GOVAX$PLIRTL.OPT, and
  BUILDPLIRTL.COM in SYS$SOURCES. `internal/console`'s `TestPLIRTL` and
  `TestSystemPLIRTL` run MACRO programs against it in both paging modes.
- `internal/macgen` — what the FORTRAN and PL/I compilers share of writing
  MACRO-32 (Phase 120, subtask 2; moved out of `internal/fortran`):
  `Writer` (the columns, 132-character lines, `SourceLineAt`, `AddLines`),
  `Code` (a routine's instructions as `Item`s, `AddInstruction`/`AddLabel`/
  `AddText`, `Bound`, `Check`, `Write`), the instruction passes `Peephole` and
  `Branches`, `ASCII` (a text as `.ASCII` operands), and `Names` (PREFIX.NAME, `.$Nn` past 31 characters). It knows
  neither language: what a pass knows of a variable is a `Variable` (volatile;
  `InStorage` with a region, offset, and size, `Apart`, or `Unknown`), which
  FORTRAN's `codegen` fills in (`facts`: a dummy argument `Apart`, the
  standard's rule) and PL/I's will (a parameter `Unknown`). FORTRAN's `opt.CodePasses` list
  the two passes; `opt`'s `TestBoundsHold` still holds `Bound` to MACRO on
  FORTRAN's corpus.
- `internal/rtlbuild` — the build shared by FTNRTL and GOVAX$PLIRTL (Phase
  119, subtask 4): a `Library` (name, options file, source directory,
  fixed time) assembled with `internal/asm` and linked with
  `internal/link` as `LINK/SHAREABLE/NOSYSLIB` would (`Build`), so each
  library's image is reproducible.
- `internal/builtinimage` — the images built into govax (Phase 119, subtask
  4; PHASE-119's Decision 14): `Images`, a row per image (name, the symbol
  prefix LINK asks it about, bytes), FTNRTL first and GOVAX$PLIRTL second;
  `Find` is the image locator's `Builtin` (`machine.ImageLocator`,
  `dclcmd.Context.ImageLocator`), and `dclcmd`'s `builtinSources` give LINK
  a `builtinSource` per row; `TestImagesAreTheirNames` holds each image's
  universal symbols to its prefix.
- `internal/pli` — the PL/I compiler (Phases 119–134; `docs/planning/PHASE-119
  - PLI support.md`, `docs/PLI-INTERNALS.md`): VAX-11 PL/I source in, an
  annotated MACRO-32 file out, a package per pass, each with a `doc.go` that
  teaches it; plain Go, knowing nothing of the machine, RMS, or the console
  (the PLI command, `internal/dclcmd/pli.go`, reads and writes the files and
  supplies the `%INCLUDE` opener, `pliIncludes`). The driver is
  `Compile(Options, []File) Result` (`compile.go`; one compilation of a file or
  of several joined by `+`, named by `ModuleName`); so far it runs the
  preprocessor (`prep.Process`, which reads each file through the source pass
  and the lexer as it reaches it; `%REPLACE`, `%INCLUDE 'file';`, `%DECLARE`,
  `%assignment`, `%IF`/`%DO`/`%GOTO`, `%ACTIVATE` and replacement, and
  preprocessor procedures (`procedure.go`, `invoke.go`), the user's messages
  (`%INFORM` to `%FATAL`, `diag.List.ReportAs`), the listing controls, and
  `%DICTIONARY`'s NOCDD (`diagnostics.go`), the whole of Phase 122; `prep.Options`
  its opener, the compilation's time, and `/VARIANT`; `Output.Marks` and
  `Controls`, the listing's record, `listing.go`, which `pli.Result.Preprocessed`
  hands on), the parser,
  sema, lowering (`lowerProgram`), and the code
  generator (`generate`), a fault in either of the last two a fatal
  COMPILERBUG, writing the MACRO file through `macgen.Writer` (Phase 120). `diag` is the messages: one table (`messages.go`), `%PLIG-s-IDENT`
  with the line quoted and a caret, a `List` with `Failed`, `Worst`, and
  `Summary` (the closing `%PLIG-I-SUMMARY`, only when something was
  reported). `source` is the first pass (Phase 119, subtask 3; a file at a
  time since Phase 122): `Read` makes one file a `Text` (`Chars`, a `Pos` per
  character, the file's `Lines`; `File.Text` back to it), scanned as one run
  of cells across lines; comments one blank, line ends newlines but inside
  strings, `%` statements left as text; it has the `Opener` interface and
  `MaxIncludeDepth` (4). `prep` (Phase 121's `%REPLACE`; Phase 122 made it
  into the whole preprocessor) drives the reading (`input.go`: a stack of
  file frames, each read and lexed when reached, tokens put back by `unread`,
  `Output.Lines` every line in the order read) and obeys `%INCLUDE 'file';`
  (`include.go`; INCLOPEN and INCLDEPTH fatal, reading stopping); a token it
  makes has a `lex.Origin` chain (maker, name, where, the outer origin);
  `%DECLARE` and `%assignment` (`declare.go`: a `scope` of `variable`s), the
  three types and Appendix A's conversions (`value.go`), expressions read by
  `parse.Expression` and computed in FIXED DECIMAL(10,0) (`eval.go`), and
  Table 20-2's built-ins (`builtins.go`, a table).
  `lex` is the second (Phase 120, subtask 3): `Lex` turns
  a file's `Text` into `Token`s (each naming its `Source` Text; keywords are identifiers, `Token.Is`; numbers with
  their precision and scale, `101B` a `BinaryNumber` sema refuses; strings and
  bit strings with their values and replication factors; a malformed number a
  `Bad` token, reported once), golden dumps in `lex/testdata`. `ast` and `parse` are
  the third (Phase 120, subtask 4): A.1's classification by shape
  (`assignmentAhead`), Table 12-2's precedence climbing, `group` matching
  each END with no multiple closure, every statement the subset lacks an
  `ast.Pending` by keyword (BEGIN, SELECT, ON, WHEN, internal procedures
  holding their bodies), an error skipping to its semicolon; golden dumps in
  `parse/testdata`. `sema` is the fourth (Phase 120, subtask 5): `Analyze`
  gives each procedure a `Block` (its `Symbol`s, variables and labels; every
  DECLARE and label read first; an undeclared name FIXED BINARY(31) with
  IMPLICIT; the frame laid out, longwords first), typed expressions (`Type`:
  FIXED BINARY, FIXED DECIMAL for integer constants, CHARACTER, BIT(1);
  IBM's RULES(ANS) precision, `arithmeticType`; constants folded in
  `math/big`, a decimal one made binary where it meets binary,
  `toBinary`; an `Invalid` broken expression after any message), and NOTIMPL
  for everything past the subset, naming it; golden dumps in `sema/testdata`.
  `ir` is the fifth (Phase 120, subtask 6): `Lower` makes a `Routine` per
  block (`Parent` for Phase 125), its frame's `Slot`s (variables, then `$Tn`,
  `$En`, `$Dn` temporaries), `$PDATA` `Datum`s (`$Kn`, each made once), and
  basic `Block`s (`Line`, `Assign`, `Move`, `Call`; `Jump`, `Branch`,
  `Return`, `NoReturn`) over longword value trees with `Convert` between
  widths; the controlled DO by A.4's expansion, PUT as GOVAX$PLIRTL's
  calls with a descriptor per item; `Check` verifies a routine; golden dumps
  in `ir/testdata`. `codegen` is the last (Phase 120, subtask 7):
  `Generate` writes `$DSCDEF`, each routine's storage map (its frame
  slots as `SQUARES.I = -4`), `$PDATA` (longwords first, `.PACKED`,
  `.ASCII` by `macgen.ASCII`), and `$CODE` (each line once before its
  statement's code, `sourceLines`; Sethi–Ullman in R0–R5, `$Xn` spill
  slots past them; jumping code, every conditional branch round a BRW;
  short moves by MOVQ/MOVL, else MOVC3/MOVC5), as a `macgen.Code` checked
  before it is written; `.END` names the main procedure. Golden `.mar`
  files in `codegen/testdata`; `internal/console`'s `TestPLICodeRuns`
  runs a self-checking program.
  Tests in memory, each MACRO file assembled by
  `internal/asm`; `internal/dclcmd`'s `pli_test.go` for volume and host files.
- `internal/fcalc` — FCALC.EXE, the Fortran 90 milestone's scientific
  calculator (Phase 111) as a tool govax ships: its sources (`src/*.f90`,
  `src/compiles.txt`; gfortran's twin of FCPLATFORM in `src/gfortran/`),
  `buildfcalc.com`, and the committed image `fcalc.exe`, embedded (`Files`,
  `Image`). `fcalc/build` compiles, assembles, and links it in Go, times and
  tool names fixed, its symbols `dclcmd.BuiltinSources`; `go generate
  ./internal/fcalc` (`mkfcalc`) rewrites the image, and `TestCommittedImage`
  checks it. The system volume (`internal/sysvol`) has it as
  SYS$SYSTEM:FCALC.EXE and the sources in `[SYSTEM.SYSHLP.EXAMPLES.FCALC]`;
  SYLOGIN.COM defines FCALC; HELP FCALC is `bootdata/files/help/fcalc.hlp`,
  which fcalc's own HELP shows through LBR$OUTPUT_HELP (its examples run by
  `internal/console`'s `TestFcalcHelpExamples`). `testdata/fcalc` holds its
  scripts.
- `cmd/govax` — `main.go` (CLI entry point) plus `grammar.go` (the `tucats/gopackages`
  `app-cli/cli` option/subcommand grammar — `stats`/`path`/`instruction-limit`/
  `time-limit` options, repeatable `mount`/`mount-write DEVICE=container`,
  `console`/`run`/`macro`/`fortran`/`link`/`library`/`analyze` subcommands;
  `analyze --image` is ANALYZE/IMAGE). A one-shot subcommand that fails
  makes govax exit nonzero (124, as timeout(1) does, when `--instruction-limit`
  or `--time-limit` stopped it), and volumes still mounted are dismounted (flushed)
  when a session ends. The control keys are VMS's (`attention.go`,
  `terminal_unix.go`; `HELP KEYS`): Ctrl-C interrupts, Ctrl-Y ends govax,
  Ctrl-Z is end of file. The console's, the debugger's, and the
  assembler's prompts each recall their own history (`history.go`).
  Briefly moved to the repo
  root (2026-09-17); moved back into `cmd/govax` as the more standard layout
  (`go build ./...`/`go run ./cmd/govax`).
- `tucats/gopackages` also brings config-settings support (`app-cli/settings`), read at
  `Engine` construction (`internal/cpu/engine.go`'s `NewEngine`). Settings implemented
  so far: `vax.hardware.clock` (bool) — when true, the system time is the
  host's, and `Engine.Step` looks at the host clock every 1,024 instructions, only while
  the interval clock runs or an interrupt is queued (`internal/cpu/clock.go`); when
  false/unset, `tickQuantum` counts instructions into emulated milliseconds
  (deterministic). TODR is computed when read, in both modes. The microkernel no
  longer starts the interval clock, and writes the console through XFCs
  (`XFC$CONSOLE_PUT`), not TXDB and its interrupt (docs/PERFORMANCE.md, Study 1 R1). `vax.quantum` (int) — default
  quantum-tick interval instead of the hard-coded `defaultQuantum` (20); only takes
  effect if `> 0`. `vax.disassemble.symbolic` (bool) — DISASSEMBLE's default for
  `/SYMBOLIC` (the VMS debugger's layout and names, Phase 41), and for SHOW
  CALLS'; the trace and STEP show debug images' locations symbolically when
  it's on; true when unset.
  `vax.default.volume.file`/`.label`/`.device`/`.type`/`.directory` — a
  container `cmd/govax` mounts at startup (creating it, sized by the type,
  with the directory in it, if it doesn't exist) and does a SET DEFAULT
  to (`dclcmd.Context.MountDefaultVolume`, `internal/dclcmd/defvolume.go`;
  defaults WORK, DUA0:, RD54, [WORK]; messages in `vmserrors/codes_mount.go`).
  Unset file: no default volume, names go to the host. Every key read must
  be in `cmd/govax/main.go`'s `validConfigs`, and documented under
  `HELP CONFIGURATION KEYS` (`internal/bootdata/files/help/configuration.hlp`;
  `TestConfigKeysHaveHelp`).
  `vax.sysgen.*` (Phase 62) — govax's SYSGEN parameters, each named for
  the VMS parameter in lowercase: `paging.enable` (bool, VMINIT's
  default for `/[NO]PAGING`, off when unset), `minwscnt`,
  `pql_dwsdefault`, `pql_dwsquota`, `pql_dwsextent`, `pql_dpgflquota`
  (counts in pages, decimal or %X; `machine/sysgen.go`'s
  `ParseSysgenCount`); Phase 63's `growlim`, `tbskipwsl`, `freelim`,
  `freegoal`, `mpw_hilimit`, `mpw_lolimit` (numbers, 0 allowed:
  `ParseSysgenNumber`, `SysgenNumberKeys`); Phase 64's `mpw_wrtcluster`
  (a multiple of 8 from 16 to 120, `ParseWriteCluster`), `paging.file`
  (the page file: a volume file, or a quoted host path), `paging.size`
  (its size in blocks, default 32768; an existing file is resized to
  it), and `paging.defer` (open it at first need, not at startup);
  Phase 65's `gblsections`, `gblpages`, `gblpagfil` (the global section
  limits, in both paging modes) and `pfcdefault` (the read cluster's
  default size, 0 to 127, `ParsePFCDefault`; `corevms/cluster.go`);
  Phase 67's `virtualpagecnt` (a new process's table area, P0's and
  P1's pages together, with paging on; VMINIT's `/P0` plus `/P1` when
  unset). They reach each `System` as a `corevms.Sysgen`
  (`corevms/sysgen.go`), whose defaults `$CREPRC`'s quotas and a
  logging-in process's account (`LoginQuotas`) use.
  `vax.runtime.random` (bool, off when unset) — `MTH$RANDOM`'s seeds from the host's
  cryptographic generator rather than the manual's formula (`mthrtl/random.go`).
  `vax.library` (string) — the host directory LINK and MACRO look
  in for IMAGELIB.OLB, STARLET.OLB, shareable images, and STARLET.MLB when
  `SYS$LIBRARY`/`SYS$SHARE` don't lead to them (read by the console, not `NewEngine`;
  `internal/dclcmd/syslib.go`); the older `vax.link.library` is still read when
  it isn't set. With no STARLET.MLB found, MACRO uses govax's own from bootdata:
  `files/starlet.mar` (system service and RMS macros, hand-written clean-room;
  the process and other service macros, in `_S`, argument-list, and `_G`
  forms, are checked against real MACRO's objects by `TestServiceMacroObjects`,
  from the probes in `testdata/mp/macros`, Phase 45; round 6 added the global
  section and lock service macros, Phase 46; `$UPDSEC`/`$UPDSECW`,
  Phase 49, unchecked)
  plus `files/starletdef.mar` (the `$xxxDEF` macros, generated by
  `internal/bootdata/mkdefs` from `testdata/mar/rms/defined.txt` and
  `testdata/mp/defs/defined.txt`, and `$DSCDEF` and `$FORDEF` from
  STARLET.OLB's modules, `vmsdef.LibrarySymbols`, which the FORTRAN
  compiler's MACRO files and FTNRTL's sources call), built into
  `starlet.mlb` by `go generate ./internal/bootdata` (Phase 32). Each RMS macro
  is checked byte for byte against real MACRO's objects for the oracle probes
  in `testdata/mar/rms` (`internal/asm/oracle_test.go`).

## Bug-fixing policy while porting

The C source's fidelity to the VAX ISA/hardware definition is good but not perfect.
When you hit a bug or suspicious behavior while converting a piece of C to Go:

- **Clear, obvious logic errors not tied to ISA semantics** (off-by-one, copy-paste
  mistakes, dead code, a condition that plainly contradicts its own comment) — just fix
  them in the Go code as you go. No need to ask or log these.
- **Suspected ISA/hardware-definition fidelity issues** — cases where the emulated
  behavior doesn't match the VAX spec, or doesn't match what the C code's own comments
  claim it does — default to **documenting and deferring**: record the finding in
  `docs/DEVIATIONS.md`, and have the Go port replicate the C source's current
  (possibly imperfect) behavior for now, to be revisited in a future debugging round
  (see Phase 12). Only fix immediately if the correct fix is clear-cut and fits
  naturally within the current change's scope.
- **When it's not obvious which of the above applies**, ask the user rather than
  deciding unilaterally — this is a judgment call by design.

This mirrors how `reference/eVAX/AUDIT.md` was produced on the C side: findings get
catalogued with enough detail to act on later, not silently patched over or ignored.
