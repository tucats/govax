# Phase 157 — Normalized messages for govax's commands

**Status:** planned 2026-12-08; the survey (subtask 1) done 2026-12-08;
the plan reviewed by the author the same day ("The review"): every
recommendation taken. Subtask 2, the probe, written 2026-12-08 and
waiting for its run on the simh VAX.

The author's request (2026-12-08), in two parts:

1. **Messages that imitate VMS.** Review and normalize the error messages of
   the commands written in Go, so that they look like VMS's and don't pass
   Go's error text through. VMS's LINK says

   ```text
   %LINK-F-OPENIN, error opening SYS$COMMON:[SYSMGR]FFFOF.OBJ; as input
   -RMS-E-FNF, file not found
   ```

   where govax says
   `%SYSTEM-W-NOSUCHFILE, File FOFF.OBJ not found: rms: reading FOFF.OBJ: rms: FOFF.OBJ: not found`.
   SET COMMAND already matches VMS. PLI, FORTRAN, and the rest should
   follow it: `%PLI-E-OPENIN, error opening SYS$COMMON:[SYSMGR]FOFA.PLI for
   input` over `-RMS-E-FNF, file not found`. A host file should have the
   same form, its name in quotes so that it can't be taken for an RMS
   name (`error opening "./foffa.pli"`), and the second line should be
   the RMS condition that means the same (file not found, file locked,
   protection).
2. **govax's own messages** (added the same day, during the survey): find
   the messages unique to govax, the ones that don't imitate VMS, whose
   writing doesn't fit the style guide (`STYLE-GUIDE.md`): possessives
   ("operator's", "govax's") and the rest.

## Goal

1. **One way to report a file a command couldn't use.** Every command
   written in Go reports a file it couldn't find, open, read, or create
   with its own facility's `OPENIN`, `OPENOUT`, `SEARCHFAIL`, or `READERR`,
   naming the file as RMS expanded it, over RMS's condition and the
   secondary condition where VMS shows one. A host file is reported the
   same way, its name in double quotes, with the RMS condition its host
   error means (Phase 156's `hfs.Status`).
2. **No Go error text in a message** that a user sees, in any command.
3. **VMS's messages where VMS has one** for the other failures of the
   Go commands (a file that isn't an object module, a library, or a
   container; a bad qualifier; a missing parameter), checked against real
   VMS (a probe, `testdata/msg157`) and DIGITAL's manuals. govax's own
   message, written as VMS writes its messages, where VMS has none.
4. **govax's own messages in one style.** One facility name, VMS's
   form (a lowercase text with no final period), and the sentence rules
   of `STYLE-GUIDE.md`: no possessives that the guide rewrites, no chains
   of clauses, no phase citations, no "yet".

## Survey (2026-12-08)

### S.1 How a command's failure becomes a message today

A Go command returns an `error`. The console prints a `VMSError` as
`%` and its text, and a `vmserrors.ConditionError` as its prepared text.
The pieces that report a file failure:

- **`dclcmd.FileFailure`** (`filenames.go:146`) is the common path. A
  missing file becomes `SS_NOSUCHFILE` *wrapped around the Go error*; any
  error it doesn't recognize becomes `CLI_BADFILESPEC`, again wrapped.
  `VMSError.Error` appends a wrapped error's text (`appendCause`,
  `vmserrors/error.go:266`), which is where `: rms: reading FOFF.OBJ:
  rms: FOFF.OBJ: not found` and `: open /bob.pli: no such file or
  directory` come from. FileFailure does recognize protection
  (`*DeniedFailure`), locks (`*LockedFailure`), a device with no volume,
  a full volume, a header that couldn't be created, and an ambiguous
  name.
- **`openFailure`** (`filenames.go:323`) turns only a `*DeniedFailure` or
  a `*LockedFailure` into a utility's `OPENIN`/`OPENOUT` (Phases 93 and
  155, held to VMS 7.1 by `testdata/prot93` and `testdata/shr155`). A
  missing file passes through it untouched. MACRO, LINK, LIBRARY,
  ANALYZE, CREATE, FORTRAN, and PLI use it.
- **`utilityStatus`** (`filenames.go:276`) gives `$STATUS` for a
  utility's shared message (`SHR$_OPENIN` in the utility's facility, the
  inhibit bit set), from a table of facility numbers that VMS showed
  (`utilityFacilities`: MACRO, LINK, COPY, DIFF, APPEND, LIBRAR, TYPE).
- **DIFFERENCES' `openFailureOf`** (`differences.go:649`) is the most
  complete reading of an RMS error: the expanded name, RMS$_FNF, RMS$_DNF
  with its STV, RMS$_DEV for a device with no volume, a bad name's own
  status. EDIT/SUM uses it too.
- **SET COMMAND's `cduOpenIn`** (`setcommand.go:224`) asks RMS
  (`Session.NotFound`, `rms/session.go:407`) for the expanded name and
  FNF or DNF. This is the form the author found matching VMS.
- **DCL's own** `@` and `OPEN` (`dclshell/dclfile.go`, `procedure.go`)
  have their own `DCL-E-OPENIN`, held to VMS 7.3 by `testdata/dcl50`.
- **TYPE.EXE** reports through DCLSHR's `DCL$FILE_MESSAGE`
  (`internal/dclshr/src/dclfiles.pli`), a PL/I routine.
- **Host files.** Phase 156 put every host open under `internal/hfs`,
  whose `hfs.Status` (`hfs/status.go:103`) maps any host error to an RMS
  condition (FNF, DNF, PRV, FLK, FEX, WLK, FUL, FNM) or HFS's own
  (`HFS-E-ISDIR`). Only TYPE uses it in a message today. The other
  commands test `fs.ErrNotExist` themselves, or don't look.

There are five readings of "what went wrong with this file" and no
single one that every command calls. The good messages are the commands
that a probe held to VMS, one at a time.

### S.2 What the commands show

Two scripted runs on a scratch system volume (2026-12-08; default
directory `SYS$SYSROOT:[SYSMGR]`) gave each file-taking command a
missing volume file, a missing host file, a missing host directory, a
host directory, and a file of the wrong kind.

**Already VMS's form** (some with the host-name problems of S.5): TYPE,
COPY's volume source, APPEND, RENAME, DELETE, DUMP, `@`, OPEN,
DIFFERENCES, SEARCH, CONVERT, ANALYZE/RMS_FILE, BACKUP, SET COMMAND (a
volume file), SET FILE, SET PROTECTION, SET SECURITY, SHOW SECURITY,
CREATE/FDL, EDIT/SUM, RUN (`DCL-W-ACTIMAGE` over `CLI-E-IMAGEFNF`).

**Go text, or a made-up message:**

| Command | govax shows |
|---|---|
| MACRO, LINK, LIBRARY, FORTRAN, PLI, ANALYZE/OBJECT, ANALYZE/IMAGE (volume) | `%SYSTEM-W-NOSUCHFILE, File NOSUCH.OBJ not found: rms: reading NOSUCH.OBJ: rms: NOSUCH.OBJ: not found` |
| the same, host file or missing host directory | `%SYSTEM-W-NOSUCHFILE, File ./nosuch.mar not found: open ./nosuch.mar: no such file or directory` |
| SET COMMAND (host) | `%SYSTEM-W-NOSUCHFILE, File ./nosuch.cld not found: open ...` |
| COPY (host source) | `%DCL-E-BADFILESPEC, Invalid file specification "./nosuch.txt": copy: open ./nosuch.txt: no such file or directory` |
| `@"./nosuch"` | `%DCL-E-BADFILESPEC, Invalid file specification "./nosuch": open ./nosuch.com: invalid argument` (a bug: S.7) |
| LINK of a text file | `%DCL-E-LINKING, Linking ...T.TXT;2: ...T.TXT;2: a module needs at least a main header, a language header, and an end of module record` |
| LINK of a host text file | `%DCL-E-BADFILESPEC, ... ./text.txt: not a variable-length record file: record of 25960 bytes at offset 2: unexpected EOF` |
| LINK, MACRO, PLI of a host directory | `%DCL-E-BADFILESPEC, Invalid file specification "./hostdir": ./hostdir: is a directory, not a file` (TYPE says `-HFS-E-ISDIR`) |
| LIBRARY of a text file | `%DCL-E-LIBRARY, Library ...T.TXT;2: lbr: file is too short to be a library` |
| ANALYZE/IMAGE of a text file | `%DCL-E-ANALYZE, Analyzing ...T.TXT;2: the file is too short to be an image` |
| MOUNT of a missing container | `%SYSTEM-F-NOMOUNT, Unable to complete MOUNT/DISMOUNT operation on device DUA5: rms: mounting NOSUCH.DSK on DUA5: diskimage: opening NOSUCH.DSK for write: open NOSUCH.DSK: no such file or directory` |
| MOUNT of a file that isn't a container | `... diskimage: ./text.txt is 6 bytes, not a multiple of the ODS-2 block size (512)` |
| DUMP of a host file | `%DCL-E-BADFILESPEC, Invalid file specification "./text.txt": DUMP shows only a file on a mounted volume` |

**Wrong conditions for a host name:** DIRECTORY `"./nosuch"` and DELETE
`"./nosuch.txt;"` say `-RMS-F-TYP, error in file type`; RENAME
`"./nosuch.txt"` says `-RMS-F-SYN, file specification syntax error`. Each
should be RMS$_FNF (or RMS$_DNF for a missing directory).

### S.3 Invented messages that carry Go text

`vmserrors.Wrap` appears 72 times in `dclcmd`, 23 in `machine`, and once
in `dclshell`. Every use puts a Go error's text into a message. Grouped by
the message:

- `CLI_LINKING` ("Linking !S", 22 uses), `CLI_LIBRARY` and `CLI_LIBWARNING`
  ("Library !S"), `CLI_ANALYZE` ("Analyzing !S"), `CLI_ASSEMBLING`,
  `CLI_ASMWARNING`, `CLI_OBJWRITE`, `CLI_LISWRITE`: a gerund naming the
  file, the real failure in the Go text after it. Several wrap an
  `fmt.Errorf` written for the user ("no object modules to link",
  "%s has no module %s", "the option %s isn't supported yet",
  "/EXECUTABLE and /SHAREABLE both name the image").
- `CLI_BADFILESPEC` ("Invalid file specification !Q", 17 uses): the
  catch-all for an error that isn't recognized. VMS's
  `%DCL-W-BADFILESPEC`-like messages don't exist in this form. DCL's real
  ones are `IVDEVTYPE`, `INVFILSPE`, and RMS's own conditions.
- `SS_NOSUCHFILE`: govax's text is "File !S not found". VMS's
  SS$_NOSUCHFILE text is "no such file" (`vmsdef`'s table has VMS's).
  The two tables disagree, and the govax text is the one shown.
- `SS_NOMOUNT` ("Unable to complete MOUNT/DISMOUNT operation on device
  !S"), `CLI_INITFAIL`, `MOUNT_NOSYSVOL`, `MOUNT_NODEFAULT`,
  `MOUNT_SYSFILES`, `CREATE_DIRNOTCRE`: MOUNT, INITIALIZE, and the startup
  volumes, wrapping `diskimage` and `rms` errors.
- `CLI_ACTIVATE`, `CLI_FIXUP` (RUN's activation, `machine/run.go`),
  `SS_NOPRIV` (the console's files), `RMS_READFIELD` and `RMS_READPAGE`
  (ROM and NVRAM files at boot).

### S.4 Invented messages without Go text

`vmserrors` defines 416 messages. Of them, 169 have a text that starts
with a capital letter, which VMS's texts don't. Most are the console's
own commands (EXAMINE, DEPOSIT, SET PSL, CALL, the string pool, ASM),
which have no VMS counterpart. The ones that DCL commands and procedures
reach imitate a DCL message but don't use its identifier or text:

| govax | VMS's DCL message (DCL Dictionary, VMS 7.3) |
|---|---|
| `CLI_UNDEFSYM`, "Undefined symbol !Q" | `UNDSYM`, "undefined symbol - check validity and spelling" |
| `CLI_MISSINGPARAMETER`, "Required parameter !S not found" | `INSFPRM`, "missing command parameters - supply all required parameters" |
| `CLI_EXTRAPARAMETER`, "Unexpected extra parameter near !Q" | `MAXPARM`, "too many parameters - reenter command with fewer parameters" |
| `CLI_NEEDQUALIFIERVALUE` | `VALREQ`, "missing qualifier or keyword value - supply all required values" |
| `CLI_BADQUALIFIERCOMBO` | `CONFLICT`, "illegal combination of command elements - check documentation" |
| `CLI_BADQUALIFIER` | `IVQUAL`, "unrecognized qualifier - check validity, spelling, and placement" |
| `CLI_UNTERMSTR`, `CLI_NEEDEXPR`, `CLI_DIVZERO` | `UNDQUO`... and the expression messages (to be checked against VMS 7.3) |

Some of these are used where DCL itself already shows the right message
(the grammar engine has `MAXPARM`, as the run shows); the survey's
counts say where each is reached (`expr.go`, `logical.go`,
`procedure.go`, `dclsym.go`, `dcldispatch.go`, `copy.go`).

The compilers' completion messages are made up too:
`%DCL-E-FORERRORS, 1 error(s) compiling ...; no object or MACRO file
written` and `%DCL-E-PLIERRORS`. VAX FORTRAN's own are the shared
`ENDDIAGS`, "!AS completed with !UL diagnostic!%S", and `ENDNOOBJ`,
"... - object deleted", which `vmsdef` already has.

### S.5 Host names in messages

Messages name a host file four ways today:

- as given, unquoted: `%TYPE-W-SEARCHFAIL, error searching for ./nosuch.txt`,
  `%BACKUP-F-OPENIN, error opening ./nosuch.bck as input`;
- uppercased: `%DIFF-F-OPENIN, error opening ./NOSUCH.TXT as input`, SEARCH,
  DIRECTORY, DELETE;
- uppercased with a version delimiter: RUN's `image file not found ./NOSUCH;`;
- inside Go text: everything in S.2's table.

Nothing marks a host name as one. A quoted host name is a form DCL
already accepts on a command line, so the same form in a message reads
back as something the user can type.

### S.6 Sources for VMS's messages

- **Probe logs already taken** show `OPENIN` and `OPENOUT` for COPY,
  DUMP, DIFF, OPEN, ANALYZE/RMS_FILE, CONVERT, BACKUP, MACRO, LINK,
  LIBRAR, RENAME (`testdata/prot93`, VMS 7.1); LINK over RMS$_FNF
  (`testdata/pli137`); RMS$_FLK (`testdata/shr155`); `@` and OPEN
  (`testdata/dcl50`, VMS 7.3); DIFFERENCES (`testdata/dif116`).
- **The OpenVMS 7.3 System Messages manual** (`OVMS_73_SYS_MES.PDF`)
  documents BACKUP (220 messages) and MOUNT (158) among others, but not
  LINK, LIBRAR, MACRO, CLI, or the compilers.
- **`HELP/MESSAGE`** on the author's simh VAX (VMS 7.3) lists every
  message of a facility, its text and explanation. It can settle LINK's,
  LIBRAR's, ANALYZE's, CLI's, and MACRO's messages without guessing.
- **The DCL Dictionary** has DCL's own (S.4).
- Not known: whether the simh VAX has VAX FORTRAN or VAX PL/I installed,
  which would show their `OPENIN` facility and severity directly.

### S.7 Bugs found along the way

- COPY into a host directory (`COPY T.TXT "./hostdir"`) wrote a host file
  named `T.TXT;2`. A host name never has a version.
- `@"./nosuch"` fails with the host's `invalid argument`, not RMS$_FNF.
- COPY to `"./nodir/y.txt"` creates the missing host directory `nodir`.
  VMS's COPY to a missing directory is `COPY-E-OPENOUT` over RMS$_DNF.
  This may have been meant (question 3).
- DIRECTORY, DELETE, and RENAME give TYP or SYN for a host name (S.2).

Found by the probe's dry run on govax (subtask 2, 2026-12-08):

- `RUN SUB.DIR` runs a directory file as an image, and it ends in an
  OPCDEC fault with a register dump. RUN of text or of an object is
  `IMGACT-F-BADHDR`, as it should be.
- `IF 1` typed at the prompt, with no THEN, swallows every line typed
  after it. In a procedure it is silently accepted (status success).
  *(Subtask 8: passing over lines until THEN is VMS's; a procedure
  that ends waiting for its THEN is now INVIFNEST, as on VMS.)*
- `COPY NOSUCHDEV:NOSUCH.TXT Y.TXT` says
  `%SYSTEM-F-DEVNOTMOUNT, device is not mounted`, where TYPE, given the
  same name, says SEARCHFAIL over RMS$_DEV and SS$_NOSUCHDEV.
- MACRO's diagnostics for a source that isn't MACRO are
  `%DCL-E-ASSEMBLING, Assembling ...: line 1: VAX-E-BADOPCODE, Invalid
  opcode "HELLO"` and `%DCL-E-ASMERRORS`, whose status has no message
  (`%NONAME-E-NOMSG`); SET COMMAND/OBJECT of text gives a CDU status
  whose message F$MESSAGE doesn't know.
- A CALL to a label that isn't there shows `USCALL` but leaves
  `$STATUS` at `USGOTO`; `X = 1/0` succeeds. (The probe's round 1
  showed the same text for both on VMS; round 2's statuses settle the
  first.) *(Subtask 8: both are VMS 7.3's, as round 2 showed.)*

Found by the probe's round 1 (V.2 to V.4 have the rest):

- TYPE of a list of two files prints the first one's name before its
  text (`DUA1:[MSG157]T.TXT;1`); VMS doesn't.
- `PRINT` at the DCL prompt runs the console's PRINT (an expression),
  not DCL's PRINT, so `PRINT NOSUCH.TXT` is `%DCL-E-UNDEFSYM`.
- The extracted HELP/MESSAGE lists were named `LINK.TXT;1` on the host:
  COPY of volume files to a host directory keeps their version (the
  first bug above, again).

### S.8 govax's own messages and the style guide

`STYLE-GUIDE.md` was written for the manuals, but its sentence rules fit
message texts: possessives that it rewrites, chains of clauses joined by
semicolons, "yet", and the informal verbs it lists. VMS's own texts add
their conventions: a lowercase text with no final period, at most one
` - ` tail with an instruction ("check validity and spelling").

**Two facilities for govax.** `vmserrors` has `VAX` (facility 15, 122
messages: `%VAX-E-HOSTDEF`, `%VAX-W-JOBSEXECUTING`); `vmsdef` and 34
literal strings use `GOVAX` (`%GOVAX-W-IDLE`, `%GOVAX-I-LISTENING`,
`%GOVAX-E-NOTIMPL`). `HFS` is the third, for HFSRTL, and is right where
it is.

**The corpora**, and what a first pass found:

| Where | Messages | With a possessive | With "; " | Other |
|---|---|---|---|---|
| `vmserrors` (VAX, CLI, MOUNT, EDIT, CREATE, govax-only SYS and RMS) | 416 (some are VMS's texts) | 7 | 22 | 169 capitalized; 2 cite `docs/planning/PHASE-08.md`; "not implemented yet" |
| Literal `%FAC-S-IDENT, ...` strings in Go | 198 | several | several | `GOVAX-W-PPF` and `GOVAX-W-QUEUES` end in `%v` Go text |
| PL/I diagnostics (`pli/diag/messages.go`) | 296 | 41 | 8 | |
| FORTRAN diagnostics (`fortran/diag/messages.go`) | 543 | 78 | 18 | |
| `cmd/govax`'s host messages, `sshline` | a few dozen | a few | a few | |

Examples (identifier and text):

- MOUNT `SYSKEPT`: "!S was changed, govax's new version not installed"
- VAX `SYSGRAMMAR`: "!S on the system volume not used; govax's own instead"
- VAX `PSECTCONFLICT`: "Attribute !S conflicts with program section !S's definition"
- DCL `CMDTABLEFILE`: "/!S=file is not supported: govax keeps each process's command table itself; give CONSOLE.DCL's verb /image= for every process"
- DCL `NEEDRTL`: "!S requires the RTL microkernel (not yet implemented, see docs/planning/PHASE-08.md)"
- EDIT `VFCCONTROL`: "the records of %s had different control bytes, and the new version's are all the same"
- PLIG `ERRLIMIT`: "the compilation stopped at /ERROR_LIMIT's %d errors and warnings"
- PLIG `PREPELSE`: "this %ELSE follows no %IF statement's %THEN action"
- FORTRAN `HOSTHIDDEN`: "%s is declared here, hiding %s's %s"; `NOTYPEEND`: "this END TYPE statement ends no derived type's definition"

Not every possessive is wrong: the guide keeps "the file's name" and
"the program's output". The pass is a judgment of each text, not a
search and replace. The compilers' texts are tested by their packages'
golden files, so their pass is the largest single change.

Out of scope: messages whose text is VMS's own (DCL, RMS, SYSTEM, DEBUG,
BACKUP, the RTLs' messages from PLIMSG and FORRTL's documentation),
HELP's text, and Go error text that no user sees (tests, `multitest`).

## What VMS showed (the probe, round 1, 2026-12-08)

`testdata/msg157/vax/msg157.raw` is VMS 7.1's answer to the 226
commands. Typed at govax the same way, 47 gave the same text and status
and 179 differed. The rules below are what VMS did. They govern
subtasks 3 to 8.

### V.1 The rules of a file failure

- **Every utility names the file in its own facility.** OPENIN ("error
  opening NAME as input") for an input; OPENOUT ("... as output") for an
  output; SEARCHFAIL ("error searching for NAME") only where the command
  searches (TYPE, RENAME, DELETE, PURGE, SET FILE). COPY's input is
  OPENIN, not SEARCHFAIL, when no wildcard was given.
- **The name** is the expanded name, with `;` and no version for a file
  not found (`DUA1:[MSG157]NOSUCH.TXT;`), and with the version for a file
  found (`T.OLB;1`). DIRECTORY and PURGE show `;*`. ANALYZE/OBJECT's and
  /RMS_FILE's OPENOUT show the name as given (`[.NOSUCHDIR]Y.ANL`).
- **The lines under it:** RMS's status; under RMS$_DNF always
  `-SYSTEM-W-NOSUCHFILE, no such file`; under RMS$_DEV (a device that
  doesn't exist) nothing more. ANALYZE/OBJECT and /IMAGE are the
  exception: they show the secondary status alone
  (`-SYSTEM-W-NOSUCHFILE` for FNF and DNF, `-SYSTEM-W-NOSUCHDEV`).
- **The facility and severity** of each: COPY-E, APPEND-E, RENAME-E,
  DELETE-W, PURGE-W, DIRECT-E (OPENIN), DIRECT-F (OPENOUT), DUMP-E,
  DIFF-F, SEARCH-W (OPENIN), SEARCH-E (OPENOUT), CONV-F, ANALYZE-E
  (OPENIN), ANALYZE-F (OPENOUT), BACKUP-F, SUM-E, DCL-E (`@`, OPEN),
  SET-F (SEARCHFAIL), SET-E (SET SECURITY's OPENOUT), SHOW-F, FDL-F
  (OPENFDL), CDU-E, MACRO-E, LINK-F (OPENIN), LINK-W (OPENOUT, then
  `%LINK-E-NOIMGFIL, image file not created` for the image), LIBRAR-F
  (LIBRAR-W for a module that /INSERT can't open), SUBMIT-F, PRINT-E
  (then `%PRINT-F-CREJOB, error creating job` over RMS's status again),
  TYPE-W (SEARCHFAIL), TYPE-F (OPENOUT).
- **Odd ones:** SHOW SECURITY is `%SHOW-F-READERR, error reading NAME`.
  BACKUP of a save set on a device that doesn't exist is
  `%BACKUP-F-PARSE, error opening NAME` (no "as input"). RUN shows
  `-CLI-E-IMGNAME, image file NAME` over RMS's status for a directory or
  a device that doesn't exist, and `-CLI-E-IMAGEFNF` only for a file not
  found.
- **Wildcards that match nothing:** BACKUP is `%BACKUP-W-NOFILES, no
  files selected from NAME;*`; DIFFERENCES is OPENIN over RMS$_FNF (not
  NOWILD); LIBRARY is OPENIN over `-RMS-F-WLD, invalid wildcard
  operation`; MACRO and LINK are OPENIN over `-LIB-E-NOWILD, no wildcard
  permitted`.

### V.2 Where govax differs

- **Go text** (S.2's table): MACRO, LINK (inputs, libraries, options
  files), LIBRARY, ANALYZE/OBJECT, ANALYZE/IMAGE; every output of MACRO,
  LINK, LIBRARY, ANALYZE, DIRECTORY, DIFFERENCES, SEARCH (OBJWRITE,
  LISWRITE, LINKING, LIBRARY, ANALYZE, BADFILESPEC); COPY's output; MOUNT.
- **A device that doesn't exist** is `%SYSTEM-F-DEVNOTMOUNT, device is
  not mounted` in 25 commands, RMS$_DNF or RMS$_DNR in four, and
  `SYSTEM-F-ABORT` in RUN. Where govax does show RMS$_DEV, it adds
  `-SYSTEM-W-NOSUCHDEV`, which VMS doesn't.
- **RMS$_DNF without `-SYSTEM-W-NOSUCHFILE`** in APPEND, RENAME, SEARCH,
  CONVERT, ANALYZE/RMS_FILE, SET COMMAND, and LIBRARY.
- **The wrong message:** COPY's SEARCHFAIL (OPENIN); SET FILE's OPENOUT
  (SEARCHFAIL); SHOW SECURITY's OPENIN (READERR); EDIT/SUM's SUM-I
  (SUM-E); RENAME to a missing directory is OPENIN of the old name
  (OPENOUT of the new); APPEND to one is OPENOUT over FNF (DNF), and to a
  device that doesn't exist OPENIN of the input; BACKUP's OPENOUT is E
  (F); DELETE's name ends `;0` (`;`).
- **Silent:** PURGE of a missing file, PURGE of a wildcard that matches
  nothing, and `DIRECTORY/OUTPUT=` with no value (VMS: `%DCL-W-NULFIL,
  missing or invalid file specification - respecify`).
- **ANALYZE/OBJECT and /RMS_FILE** write their report before they find
  that /OUTPUT can't be created; VMS fails first.

### V.3 Files of the wrong kind

- **LINK** reads a file that isn't an object record by record:
  `%LINK-W-RECTYP, file NAME;1 record 1 is illegal (104.)`, then
  `%LINK-W-NOEOM, no end-of-module record found`, `%LINK-E-ERRORS,
  compilation errors`, `%LINK-E-NOIMGFIL`, and `%LINK-W-ILLRECTYP,
  illegal record type (104.)` per record, each with a line `in module
  file NAME`. An empty file or a directory file is `%LINK-W-EMPTYFILE,
  no modules found in file NAME`. A library given first without
  /INCLUDE is `%LINK-F-FIRSTMOD, first input file being a library
  requires module extraction`; a module /INCLUDE names that isn't there
  is `%LINK-W-NOSUCHMOD, module NOSUCH not found` over `in library
  NAME`; a file that isn't a library is OPENIN over `-LBR-E-ILLFMT,
  illegal library format` (an empty one over `-RMS-E-EOF`); an options
  file with nothing to link is `%LINK-F-NOMODS, no input modules
  specified (or found)`. `/EXECUTABLE` with `/SHAREABLE=` was accepted.
  The options file's syntax error already matched.
- **LIBRARY:** a file that isn't a library is OPENIN over
  `-LBR-E-ILLFMT` (empty: `-RMS-E-EOF`); a module not there, for /ONLY,
  /EXTRACT, and /DELETE, is `%LIBRAR-E-LOOKUPERR, error looking up
  NOSUCH in NAME` over `-LBR-E-KEYNOTFND, key not found`. /INSERT of an
  empty file succeeded silently. govax has no /ONLY.
- **ANALYZE/IMAGE** of a file that isn't an image is a report, not a
  message: `***  This file is not a VMS native image.` and `The analysis
  uncovered 1 error.` ANALYZE/OBJECT's report of a bad record dumps the
  record in hexadecimal, and its summary lists the EOBJ record types too
  (a fidelity item for ANALYZE, not for this phase).
- **RUN** of text, an object, or a directory file activates it as an
  RSX-11 image: `-CLI-E-IMAGEFNF, image file not found
  ...[SYSEXE]RSX.EXE;`. RUN of an empty file is `-SYSTEM-W-ENDOFFILE`.
  govax says `-IMGACT-F-BADHDR` for each, and runs a directory file.
- **MACRO** reports in its listing form, the source line, then
  `%MACRO-E-UNRECSTMT, Unrecognized statement`, then `%MACRO-W-MISSINGEND,
  Missing .END statement` and a summary line ("There were 2 errors, 1
  warning and 0 information messages, on lines:"). An empty file gets
  the warning alone.
- **MOUNT** of a device that doesn't exist is `%MOUNT-F-NOSUCHDEV, no
  such device available`; DISMOUNT and INITIALIZE are
  `%SYSTEM-W-NOSUCHDEV, no such device available`.

### V.4 DCL's own messages

Most already matched: UNDSYM, MAXPARM, IVQUAL, IVVERB, IVKEYW's text,
the expression and lexical function messages, USCALL, GOSUBMAX,
INVIFNEST for ENDIF. S.4's invented CLI messages are reached by the
console's own commands, not by these paths, so D.7 is smaller than
planned. What differed:

- IVKEYW's segment drops a leading NO: govax shows `\SUCHOPTION\` for
  `SET NOSUCHOPTION`.
- `DIRECTORY/BRIEF/FULL` is accepted (the last one wins); govax has no
  /BRIEF.
- `COPY "T.TXT Y.TXT` is one parameter, and DCL prompts `_To:`; govax
  says UNTERMSTR.
- `X =` is MAXPARM; govax says EXPSYN.
- USGOTO has the segment `\NOSUCHLABEL\`.
- RETURN without GOSUB in a procedure is silent; govax says BADRET.
- IF without THEN in a procedure is INVIFNEST; govax is silent.

### V.5 Statuses, and what round 1 couldn't show

`STS` passed `$STATUS`, a string, to F$FAO's `!XL`, so every status
printed as an address (`%X7FFEC964`). F$MESSAGE's half is right, and
gives the facility, severity, and identifier (and the whole value of a
message F$MESSAGE doesn't know: DUMP's OPENIN `%X10CD810A`, SEARCH's
NOFILE `%X08D7804A`, BACKUP's `%X10A3800C`, FDL's `%X10B4808C`). VMS's
F$MESSAGE names the facility of a message it doesn't know
(`%FDL-F-NOMSG`); govax's says NONAME. DIRECTORY leaves RMS's status,
not DIRECT's.

B01's batch log was written to SYS$LOGIN, not `[MSG157]`, and the job
had ended before SYNCHRONIZE looked, so its log isn't in round 1. D08's
`COPY "T.TXT Y.TXT` stopped the script at `_To:`; the author typed
Ctrl/Z. DTSS's OPCOM messages arrived in F13.

H01's lists came back (`vax/help/`, local only): HELP/MESSAGE/BRIEF
works, but the database has no facility COPY, APPEND, DELETE, PURGE,
TYPE, DIRECT, or SHR. The utilities' shared messages (OPENIN, OPENOUT,
SEARCHFAIL) are in none of the lists; V.1 is their source.

Round 2 (the same cases, `STS` through F$INTEGER, B01's log in
`[MSG157]`, Ctrl/Z after `_To:`, OPCOM off) gives the statuses: V.6.

### V.6 Statuses (round 2)

`testdata/msg157/vax/round2/msg157.raw` ran every case without a stop.
Its text is round 1's. Its statuses:

- **A utility that has shown its message leaves that message's
  condition with the inhibit bit set** (`%X1...`): the shared message
  (SHR$_OPENIN `109x`, OPENOUT `10Ax`, READERR `10B4`, SEARCHFAIL `123x`)
  in the utility's facility, at the severity it showed. A condition of
  DCL's own (UNDSYM, IVQUAL, MAXPARM, EXPSYN, ...) has no inhibit bit,
  except USGOTO, GOSUBMAX, INVIFNEST, and IMAGEFNF.
- **The facility numbers** (`utilityFacilities` has MACRO, LINK, COPY,
  DIFF, APPEND, LIBRAR, TYPE): CLI 3 (MACRO's messages are CLI's, as the
  table says), CDU 17, LINK 100, COPY 103, DIFF 108, APPEND 113, MOUNT
  114, SET 119, SHOW 120, DIRECT 121, LIBRAR 134, RENAME 144, DELETE 147
  (PURGE's too), TYPE 149, BACKUP 163, ANALYZE 177, CONV 178, FDL 180,
  PRINT 191, SUBMIT 193, DUMP 205, SEARCH 215 (its NOFILE, `%X08D7804A`,
  is in facility 2263, without the inhibit bit).
- **What a command leaves when it isn't its message's:** DIRECTORY
  leaves RMS's status (`%X10018290`, RMS$_FNF at warning, for NOFILES;
  `%X1001C04A` for its OPENIN over DNF); EDIT/SUM leaves RMS$_FNF; DUMP's
  OPENIN is its own message (`%X10CD810A`), not the shared one; BACKUP's
  are its own (`%X10A3800C` OPENIN, `%X10A38074` PARSE); MOUNT's
  NOSUCHDEV is `%X1072090C`, and DISMOUNT's and INITIALIZE's SS$_NOSUCHDEV
  (`%X00000908`) without the inhibit bit.
- **B01, in a batch job:** COPY, COPY with one parameter, DEFINE, LINK,
  MACRO, LIBRARY, RUN, TYPE, OPEN, and SET DEFAULT are
  `%DCL-W-INSFPRM, missing command parameters - supply all required
  parameters` (`%X00038048`). `DIRECTORY/OUTPUT` with no value lists
  the directory to SYS$OUTPUT. `X =` is EXPSYN in a batch job, though it
  was MAXPARM typed at the terminal (D09).

Of the 227 commands, govax leaves the same status after 64.

## Proposed decisions

**D.1 One classifier of a file failure.** A function in `rms`,
`rms.FileCondition(err) (FileFailure)`, returns the file's name as RMS
expanded it (or the host path), whether it is a host file, RMS's
condition, and the secondary condition. It reads every error type that
RMS and `hfs` return: not found (FNF, or DNF with SS$_NOSUCHFILE),
`*DeniedError` (PRV), `*LockedError` (FLK), a device with no volume (DEV
with SS$_NOSUCHDEV), a bad name's status, a full volume (FUL), a header
not created (CRE and its STV), and a host error through `hfs.Status`
(ISDIR among them). An error it doesn't know is RMS$_RER for a read and
RMS$_WER for a write, as RMS itself reports one, never Go text.
`openFailureOf`, `cduOpenIn`'s reading, `isMissingFile`, and
FileFailure's tests of `fs.ErrNotExist` go.

**D.2 One message routine.** In `dclcmd`, `c.fileMessage(prefix, msg,
err, spec)` builds a utility's message from D.1: `%FAC-S-OPENIN, error
opening NAME as input` (or `OPENOUT`, `SEARCHFAIL`, `READERR`), RMS's
condition line, the secondary line where VMS shows one (under DNF and
DEV, as today), `$STATUS` from `utilityStatus`, and the message shown
once (inhibit bit). `openFailure`, `lockedOpenIn`, DIFFERENCES' and
CDU's routines become calls of it. A command that has no facility of its
own (SET DEFAULT, say) shows RMS's condition alone, as FileFailure's
`*DeniedFailure` does now.

**D.3 Host names in quotes.** A message names a host file by its host
path in double quotes, the default type applied in the host case
(`"./foffa.pli"`), with no version and no uppercasing. A volume file
keeps VMS's form. This applies to every message that names a file: the
Go commands, DCL's `@` and OPEN, RUN, and DCLSHR's `DCL$FILE_MESSAGE`
(so TYPE.EXE too; DCLSHR's images are regenerated, its GSMATCH minor
unchanged, as no entry is added). The text stays VMS's "as input" (the
request's example has "for input"; VMS's shared message is "error
opening !AS as input").

**D.4 No Go text in a message.** `VMSError.Error` stops appending the
wrapped cause. The cause stays reachable by `errors.Is` and `errors.As`.
To keep it for debugging, the cause is written as a last line
`-GOVAX-I-CAUSE, <text>` only when a new setting, `vax.messages.cause`
(default false), is on; it is listed in `configKeys` and HELP
CONFIGURATION KEYS (question 2). A guard test runs this survey's two
scripts as an oracle and fails on any line that holds Go's marks
(`: open `, `rms: `, `no such file or directory`, `%!`).

**D.5 Each utility's facility and severity.** VMS's where a probe showed
it: COPY-E, APPEND-E, DUMP-E, DIFF-F, SEARCH-W, CONV-F, ANALYZE-E,
BACKUP-F (E for a file within a save), MACRO-E, LINK-F, LIBRAR-F, CDU-E,
SET-E, SHOW-E, RENAME-E, DELETE-W, DIRECT-E, DCL-E (`@`, OPEN), SUM-I.
Unconfirmed until the probe: FORT-F and PLIG-F (the facility each
compiler's diagnostics already use; question 1), ANALYZE-E for /OBJECT
and /IMAGE, MOUNT-F, INIT-F. `utilityFacilities` gains the facility
numbers that the probe's `$STATUS` values show.

**D.6 VMS's message for each failure that isn't an open.** The S.3
messages are replaced, utility by utility, with VMS's message for the
same failure, from the probe's `HELP/MESSAGE` lists and test cases (an
object file that isn't one, a library that isn't one, a module not in a
library, no modules to link, a container that isn't a volume). Where VMS
has no counterpart (a container file is govax's own), the message is
govax's, in the utility's facility, written as D.8 says, and logged as
govax's choice. `CLI_BADFILESPEC` is gone from the commands. The
compilers end with the shared `ENDDIAGS` and `ENDNOOBJ` in their own
facility, in place of `FORERRORS` and `PLIERRORS`.

**D.7 DCL's own messages.** The S.4 messages that DCL commands and
procedures reach become DCL's real `UNDSYM`, `INSFPRM`, `MAXPARM`,
`VALREQ`, `CONFLICT`, `IVQUAL`, and the expression messages, each
checked against VMS 7.3 (the DCL Dictionary, and the probe where the
Dictionary doesn't give the segment line). The console's own commands
(EXAMINE, DEPOSIT, SET PSL, CALL, ASM, the string pool) keep their
messages, restyled by D.8.

**D.8 govax's own messages: one facility, one style.**

- One facility, `GOVAX`, for every message that is govax's and belongs
  to no VMS facility. `vmserrors`' `VAX` facility is renamed. A message
  that belongs to a utility (MOUNT's, EDIT's) stays in that utility's
  facility.
- VMS's form: lowercase text (except a name, a keyword, or a command),
  no final period, `!S` arguments where the text names something.
- `STYLE-GUIDE.md`'s sentence rules, applied to messages: possessives
  that the guide rewrites go ("govax's own" becomes "the built-in one",
  "program section !S's definition" becomes "the definition of program
  section !S"), one clause per message where possible (a second fact
  becomes a second line, `-GOVAX-I-...`, as VMS does), no "yet", no
  phase citations, no "please".
- The compilers' diagnostics get the same pass, judged text by text.
- `STYLE-GUIDE.md` gains a short section, "Message texts", stating these
  rules, so that new messages follow them.

**D.9 The probe, `testdata/msg157`.** A ttprobe script for the simh VAX:
`HELP/MESSAGE/FACILITY=` for LINK, LIBRAR, ANALYZE, MACRO, CLI, CDU,
SET, MOUNT, and INIT; and the failure cases of S.2 for each command (a
missing file, a missing directory, a device that doesn't exist, a file
of the wrong kind, a protected file), FORTRAN and PLI too if the system
has them. Its output joins an oracle test the way earlier probes' have.

**D.10 The S.7 bugs** are fixed in the subtask that touches their
command.

## Questions for the review

1. **PL/I's facility.** The request's example is `%PLI-E-OPENIN`. The
   govax compiler's diagnostics use `PLIG`, the facility of VAX PL/I's
   own messages, and its current `openFailure` uses `PLIG-F`. Recommend
   `PLIG`, with the severity the probe shows (F until then).
2. **The Go cause.** Drop it from messages entirely, show it under a
   setting (`vax.messages.cause`, D.4), or keep it at the end as today
   for a few internal errors. Recommend the setting.
3. **COPY into a missing host directory.** VMS's COPY doesn't create a
   missing directory. Recommend matching VMS (OPENOUT over RMS$_DNF),
   unless creating the host directory was meant as a convenience.
4. **Scope of the style pass.** The compilers' diagnostics are about
   840 texts, 119 of them with a possessive. Recommend including them,
   as their own subtask, after the commands.
5. **Facility name.** Recommend `GOVAX` over `VAX` for govax's own
   messages (D.8). `VAX` reads like the hardware's.

## The review (2026-12-08)

The author took every recommendation: PL/I's facility is `PLIG`
(question 1); the Go cause is shown only under `vax.messages.cause`
(question 2); COPY into a missing host directory is OPENOUT over
RMS$_DNF, as on VMS (question 3); the compilers' diagnostics are in
scope, as subtask 10 (question 4); govax's own facility is `GOVAX`
(question 5). The decisions D.1 to D.10 stand as proposed. The probe
comes first.

## Subtasks

1. Survey and this plan. (done 2026-12-08)
2. The probe `testdata/msg157` (D.9): its script, README, and the run
   on the simh VAX by the author; the logs committed. Subtasks 5 to 8
   use what it shows; 3 and 4 don't wait for it. (Written 2026-12-08;
   round 1 run by the author 2026-12-08, "What VMS showed"; round 2,
   for the statuses, the same day, V.6.) (done 2026-12-08)
3. The classifier and the message routine (D.1, D.2), the host-name
   form (D.3), `VMSError`'s cause (D.4) and `SS_NOSUCHFILE`'s text;
   tests in `rms` and `dclcmd`; the guard test. (done 2026-12-08; D.4's
   switch, `InlineCause`, goes off in subtask 9, as the log says)
   *(Subtask 9: off, and removed.)*
4. The compilers and the assembler: MACRO, FORTRAN, PLI, their includes,
   libraries, and outputs, volume and host; `ENDDIAGS` and `ENDNOOBJ`
   (D.6). (done 2026-12-08)
5. LINK, LIBRARY, ANALYZE/OBJECT, ANALYZE/IMAGE: inputs, options files,
   libraries, outputs, and their format errors, with the probe's
   messages. (done 2026-12-08)
6. The file commands: COPY, APPEND, RENAME, DELETE, PURGE, DIRECTORY,
   DUMP, DIFFERENCES, SEARCH, BACKUP, CONVERT, SET COMMAND, SET FILE,
   SET SECURITY, EDIT, RUN, `@`, OPEN; DCLSHR's `DCL$FILE_MESSAGE` and
   the images regenerated; the S.7 bugs. (done 2026-12-08; S.7's `IF 1`
   and `CALL`/`1/0` go to subtask 8, PRINT is a question for the author)
7. MOUNT, DISMOUNT, INITIALIZE, RAM disks, the default and system
   volumes (the System Messages manual's MOUNT messages, D.6). (done
   2026-12-09)
8. DCL's own messages (D.7). (done 2026-12-09)
9. govax's own messages (D.8): the facility, then `vmserrors`, the
   literal strings, `cmd/govax`, and `sshline`; `STYLE-GUIDE.md`'s new
   section. (done 2026-12-09)
10. The compilers' diagnostics (D.8, question 4): PL/I, then FORTRAN,
    with their golden files. (done 2026-12-09)
11. Documents: USERS-GUIDE.md's examples and message texts,
    FORTRAN-MANUAL.md and PLI-MANUAL.md where they quote a message,
    VAX-VMS-INTERNALS.md if it describes the mechanism, DEVIATIONS.md;
    PLAN.md's summary. (done 2026-12-09)
12. The author's hands-on checklist.

## The author's checklist (subtask 12)

What the automated tests can't judge: how the messages look at a real
terminal, an SSH session that idles out, and EDIT with a real editor.
Each "expect" was seen on govax on 2026-12-09 (the scratch profile,
logged in as SYSTEM in SYS$SYSROOT:[SYSMGR]), except where marked
*(not run)*. Run from a host directory holding a file `a.txt`, on a
terminal 80 columns wide.

1. **A file that isn't there, on the volume and on the host.**
   ```text
   $ TYPE NOSUCH.TXT
   %TYPE-W-SEARCHFAIL, error searching for SYS$SYSROOT:[SYSMGR]NOSUCH.TXT;
   -RMS-E-FNF, file not found
   $ TYPE "./nosuch.txt"
   %TYPE-W-SEARCHFAIL, error searching for "./nosuch.txt"
   -RMS-E-FNF, file not found
   $ DIRECTORY NOSUCH.*
   %DIRECT-W-NOFILES, no files found
   ```
   Check: the host file is in quotes, the condition is on its own
   line, and no line wraps.
2. **A utility's OPENIN.**
   ```text
   $ MACRO "./nosuch/hello"
   %MACRO-E-OPENIN, error opening "./nosuch/hello.mar" as input
   -RMS-E-DNF, directory not found
   -SYSTEM-W-NOSUCHFILE, no such file
   $ LINK NOSUCH
   %LINK-F-OPENIN, error opening SYS$SYSROOT:[SYSMGR]NOSUCH.OBJ; as input
   -RMS-E-FNF, file not found
   $ EDIT NOSUCH.TXT;9
   %EDIT-E-OPENIN, error opening SYS$SYSROOT:[SYSMGR]NOSUCH.TXT;9 as input
   -RMS-E-FNF, file not found
   ```
3. **COPY between host and volume.**
   ```text
   $ COPY/LOG "./a.txt" CK157.TXT
   %COPY-S-COPIED, "./a.txt" copied to DUA0:[SYSTEM.SYSMGR]CK157.TXT;1
   $ COPY/LOG CK157.TXT "./b.txt"
   %COPY-S-COPIED, CK157.TXT;1 copied to "./b.txt"
   $ DELETE CK157.TXT;*
   ```
4. **The compilers.** A FORTRAN file with `X = Y +` on line 2, and a
   PL/I file with `X = ;` on line 3:
   ```text
   $ FORTRAN/NOOBJECT "./bad.for"
   %FORT-E-SYNTAX, expected an expression, but found the end of the statement
     at line 2 of "/your/dir/bad.for"
           X = Y +
     -------------^
   %FORT-E-ENDDIAGS, "./bad.for" completed with 1 diagnostic
   $ PLI/NOOBJECT "./bad.pli"
   %PLIG-E-EXPECTED, an expression is expected here, not ;
     at line 3 of "/your/dir/bad.pli"
       X = ;
           ^
   %PLIG-I-SUMMARY, Completed with 1 error(s), 0 warning(s), 0 informational message(s)
   ```
   Check: the pointer sits under the right column on your terminal.
5. **SPAWN/HOST.**
   ```text
   $ SPAWN/HOST sh -c "exit 3"
   %GOVAX-E-HOSTCMD, host command sh -c "exit 3" failed
   -GOVAX-I-REASON, exit status 3
   $ SPAWN/HOST/INPUT="./nosuch.txt" cat
   %RMS-E-FNF, file not found
   ```
6. **RUN of a host file that isn't an image.**
   ```text
   $ RUN "./a.txt"
   %DCL-W-ACTIMAGE, error activating image RSX
   -CLI-E-IMAGEFNF, image file not found _DUA0:[SYSTEM.][SYSEXE]RSX.EXE;
   $ RUN "./nosuch"
   %DCL-W-ACTIMAGE, error activating image "./nosuch"
   -CLI-E-IMAGEFNF, image file not found "./nosuch.exe"
   ```
   (A short text file's code word is an RSX-11M task's, as VMS 7.1
   judged one, msg157's K05; the same file on the volume says the same.)
7. **`vax.messages.cause`.** `govax config set vax.messages.cause`,
   then steps 1, 2, and 5 again: expect no change. Every cause on these
   paths already has a message line, and on 2026-12-09 none of them, nor
   `@`, OPEN, MOUNT, LIBRARY/CREATE, or BACKUP of a missing host file,
   added a `-GOVAX-I-CAUSE` line. A CAUSE line in ordinary use is a
   cause still to be given a message: note the command. Then
   `govax config delete vax.messages.cause`.
8. **EDIT with a real editor.** `EDIT A.TXT` on a volume file: the
   editor starts, and quitting without saving leaves the file as it was
   with no message. *(Not run: a script can't drive vim.)* Then
   `SET EDITOR/COMMAND="nosuch-editor %file"`, `EDIT A.TXT`: expect
   `%EDIT-E-EDITOR, the editor nosuch-editor ... failed - ... is
   unchanged` with why on the line under it, and no Go text. Put the
   editor back with SET EDITOR/COMMAND="vi %file" (or your own).
   *(Not run.)*
9. **An SSH session that idles out.** With `vax.multiuser.idle` set to
   1, log in over SSH and wait: expect `%GOVAX-W-IDLE, no input for 1
   minute - connection closed`, singular. *(Not run; TestIdleMessage
   checks the text.)*
10. **Anything that reads wrong.** Any message seen in ordinary use that
   shows Go error text, names a host file without quotes, or reads
   unlike VMS's.

The question in "Where things stand" (PRINT, F29) also wants the
author's answer.

## Progress log

### 2026-12-08 — the survey (subtask 1)

Read the commands' failure paths (S.1) and ran two scripts of failing
commands on a scratch system volume (S.2). The scripts were run with
`HOME` and the system volume in a scratch directory. The author's
second request, the style of govax's own messages, arrived during the
survey and became S.8, D.8, and subtasks 9 and 10. The System Messages
manual was converted to text with `pdftotext` to check what it covers
(S.6). Nothing in the code changed.

### 2026-12-08 — the review, and the probe (subtask 2)

The author took every recommendation (above), and said that the simh
VAX has no layered products: no FORTRAN or PL/I compiler, so their
messages aren't probed.

`testdata/msg157` holds the probe: 226 commands in 85 cases, each
command typed at the prompt and followed by `STS`, a symbol that shows
`$STATUS` and its message (F$MESSAGE). The script is generated from a
table, `cases.py`, so that the oracle test can use the same table. The
groups are a missing file, directory, and device for each command that
reads a file (F), wildcards that match nothing (W), outputs that can't
be created (O), files of the wrong kind (K), DCL's own messages (D), a
batch job for missing parameters (B), and HELP/MESSAGE's list of each
facility's messages (H). The README says what each case asks.

Choices made while writing it:

- The cases run on the exchange volume (`DUA1:[MSG157]`), so the names
  in VMS's messages are the same on every run, and govax can be given
  the same volume.
- The terminal is set to 132 columns, so a long message isn't wrapped.
- HELP/MESSAGE's lists are written to files on the exchange volume and
  kept local only (`.gitignore`): they are the text of VMS's message
  help database, not output of a command that failed. If this VMS's
  HELP/MESSAGE has no `/BRIEF`, `msg157h.com` makes them without it.
- Cases that might prompt typed at the terminal (IF without THEN, the
  missing parameters) are in procedures or the batch job, where nothing
  prompts. The flow-control procedures are made by MSG157.COM with
  DECK, so their `$` lines are data.
- The devices that don't exist are `NOSUCHDEV:` and `DUA999:`, so no
  MOUNT, DISMOUNT, or INITIALIZE touches a real unit.

The script was run on govax first, every command typed at a console
with a copy of the exchange volume as DUA1: every case ends at a prompt
(after two fixes: STS's value needed quotes, and IF without THEN moved
into a procedure). That run found the bugs added to S.7.

### 2026-12-08 — the probe's round 1

The author ran the probe on the simh VAX (VMS 7.1) and extracted H01's
lists. One case stopped (D08: VMS prompted `_To:`; the author typed
Ctrl/Z and went on). The script was typed at govax the same way and the
two compared command by command (47 the same, 179 different): "What VMS
showed" has the rules and the differences. The probe's own faults are
in V.5. Round 2 fixes them: `STS` through F$INTEGER, B01's log named
with its directory and a SLEEP in place of SYNCHRONIZE, a Ctrl/Z after
15 seconds for D08's prompt, SET BROADCAST=NOOPCOM during the run, and
H01 in a script of its own (`msg157h.script`), not run again.

### 2026-12-08 — the probe's round 2

The author ran round 2: every case without a stop, and no OPCOM message
among them (DTSS's came after Z99 set BROADCAST=ALL again). V.6 has the
statuses and the batch job. Subtask 2 is done.

### 2026-12-08 — the classifier and the message routine (subtask 3)

- **The classifier** (D.1) is `rms.Session.Condition(err, spec, dna,
  write)` (`rms/condition.go`), a `FileCondition`: the name as a message
  shows it (RMS's expanded name, or a host path in double quotes:
  `rms.QuoteHost`), whether it is a host file, RMS's condition, and the
  secondary condition. It reads every error type RMS and `hfs` return,
  `NotMountedError` as RMS$_DEV (no such device) or RMS$_DNR (a device
  with no volume), a missing volume file as FNF or DNF by `$PARSE`'s
  lookup, a host error by `hfs.Status`, anything else as RER or WER. A
  nil session reads the error alone. A host directory read as a file is
  now an `*hfs.Error` with HFS$_ISDIR, not a Go string.
- **The message routine** (D.2) is `Context.fileMessage(prefix, ident,
  err, spec, dna)` in `dclcmd/filenames.go`, over
  `fileConditionMessage` and `conditionLines`: the shared message's
  text (OPENIN, OPENOUT, SEARCHFAIL, READERR), RMS's line, and the
  secondary line only under RMS$_DNF, RMS$_CRE, and RMS$_DNR (SUMSLP's
  oracle, `testdata/sum117`, shows none under FNF, though RMS's STV is
  SS$_NOSUCHFILE there). `utilityFacilities` has every facility number
  that V.6 found. `FileFailure` now gives a `*FileProblem` (with the
  spec and whether it was an output; `OutputFailure` for one) for any
  failure that isn't protection or a lock, its text RMS's condition
  alone; `openFailure` became a `Context` method that turns any of the
  three into the utility's OPENIN or OPENOUT. DIFFERENCES',
  EDIT/SUM's, and SET COMMAND's readings are calls of the classifier;
  `openFailureOf` and its type are gone. The compilers' include files
  say `error opening NAME as input` over RMS's lines inside their
  INCLOPEN diagnostic (`Context.includeFailure`), and a list's failure
  is the compiler's OPENIN (`conditionOf` for its status).
- **`SS_NOSUCHFILE`'s text** is VMS's, "no such file".
- **The cause** (D.4): `vmserrors.ShowCause` and the key
  `vax.messages.cause` (in `configKeys` and HELP CONFIGURATION KEYS,
  read by `machine`) put a wrapped Go error on a line of its own,
  `-GOVAX-I-CAUSE, ...`; `vmserrors.Reason` is a fact for the user that
  a message's text has no room for, shown as `-GOVAX-I-REASON, ...`
  (SYSGRAMMAR's "it has no EXIT"). **A change of order**: the survey
  counted 96 uses of `vmserrors.Wrap`, and most of them (the assembler's
  diagnostics inside `CLI_ASSEMBLING`, LINK's and LIBRARY's reasons) say
  what went wrong only in their cause. Dropping the cause now would
  leave those messages saying nothing until subtasks 4 to 7 replace
  them, and every test of them would change twice. So
  `vmserrors.InlineCause` keeps the old form (": cause" at the end of
  the line) while the commands are converted, and goes off in subtask
  9, when govax's own messages (most of the uses left) are restyled.
- **The oracle** (`internal/multitest/msg157oracle_test.go`,
  `TestMsg157Oracle`) replays round 2 at a multiuser govax: MSG157.COM
  run from DUA1:[000000], then the 227 commands, B01's 30-second SLEEP
  cut to 3. STS's statuses are compared too (a mask keeps them from
  oracleMasks' STATUS mask). It started at 325 pieces of 454 differing;
  after this subtask 296 do. Each is listed by the subtask that is to
  change it (`msg157Differ`), and a listed piece that comes to match
  fails the test, so each subtask takes its own off. A piece not listed
  is also held to have no Go error text. `MSG157_DIFFS=file` writes
  every piece that differs, both sides; `MSG157_LOG=file` govax's bytes.
- **The host-name guard** (`internal/console/hostmessages_test.go`,
  `TestHostFileMessages`): each file-taking command given a missing
  host file, one in a missing host directory, and a host directory,
  its exact message, and no Go text; a command still to change is
  marked with its subtask.
- What already matches VMS after this subtask: MACRO, LINK, LIBRARY,
  and the compilers' missing input file and directory (F23 to F25's
  first two commands), ANALYZE's PRV over a host file in quotes.

### 2026-12-08: subtask 4, the compilers and the assembler

- **MACRO at the terminal is VMS's** (`asm.TerminalReport`,
  `internal/asm/terminal.go`), as K06 and err113's MAC113A and MAC113B
  show it: each line with messages as the listing shows it, up to its
  last message, then the messages; a message with no column (GENERR)
  has no line. What the source's end found follows the location it
  ended at, an empty source's being `0000     1 .END`. Without /LIST,
  a blank line, the listing's summary (`summaryLines`, shared with the
  listing), a blank line, and the command line follow. `$STATUS` is
  `%X10000002` after errors (the object written all the same) and
  `%X10000000` after warnings alone; nothing more is shown. govax's
  `CLI_ASMERRORS` and `CLI_ASMWARNING` are retired (their iota slots
  kept, so no other CLI code's value moves).
- **MISSINGEND**: a MACRO-32 source with no `.END` is
  `%MACRO-W-MISSINGEND, Missing .END statement` (`VAX_MISSINGEND`),
  counted on the last line, or line 1 of an empty source. It is the
  MACRO command's alone (`Assembler.SetRequireEnd`): the console's ASM,
  and the compilers' MACRO, which always ends with `.END`, don't ask
  for it, and neither do the `asm` tests' fragments.
- **MACRO's files**: a source or library that can't be found is named
  with its default type (`TypedFailure`: `NOSUCHDEV:[MSG157]NOSUCH.MAR;`,
  F23 and F32); a wildcard in one is OPENIN over `LIB$_NOWILD`
  (`NoWildcard`, W01); a failure making the object or the listing is
  `MACRO-E-OPENOUT` over RMS's condition (`OutputFailure`, O05 and
  O06). `rms.Session.Condition` gained two rules for a file being made:
  a directory that isn't there is RMS$_DNF with SS$_NOSUCHFILE (ods2
  says so only in words), and a volume mounted read-only RMS$_WLK
  (`ErrACPWriteLocked`, which the create now wraps; a wildcard in a new
  file's name is RMS$_WLD).
- **The compilers' outputs** (object, MACRO file, listing) are
  `FORT-F-OPENOUT` and `PLIG-F-OPENOUT` the same way, and a missing
  source or text library is named with its default type (FOR, PLI,
  TLB).
- **ENDDIAGS and ENDNOOBJ** (`internal/dclcmd/compilerend.go`) replace
  `FORERRORS`, `FORWARNINGS`, `PLIERRORS`, and `PLIWARNINGS` (retired as
  ASMERRORS was). FORTRAN ends a compilation with errors with
  `%FORT-E-ENDNOOBJ, DUA1:[WORK]P.FOR;1 completed with 2 diagnostics -
  object deleted` (ENDDIAGS with /NOOBJECT and no /MACRO), and one with
  warnings alone with `%FORT-W-ENDDIAGS, ...`, the count every
  diagnostic shown. PL/I already closes with VAX-11 PL/I's own
  `%PLIG-I-SUMMARY` (the 1983 manual's 3.4), so its status is ENDNOOBJ
  or ENDDIAGS in PLIG's facility, not shown again. **Unconfirmed**: the
  VAX has no compiler, so ENDNOOBJ's severity (the worst diagnostic's:
  E for errors, W for warnings) and whether VAX FORTRAN shows ENDDIAGS
  after warnings alone are govax's choices, from memory of VAX FORTRAN's
  output rather than a log; and FORT's and PLIG's facility numbers are
  govax's (`vmsdef.FORTFacility` 0xFFD, `PLIGFacility` 0xFFC, below
  GOVAX's and HFS's in the range DIGITAL left for other software), so
  that `$STATUS` and F$MESSAGE name them (`FORT-F-OPENIN`, not RMS's
  bare status as before).
- **F$MESSAGE's facility names**: `otherFacilities` gained the round 2
  numbers (LINK 100, DIRECT 121, LIBRAR 134, RENAME 144, BACKUP 163,
  ANALYZE 177, CONV 178, FDL 180, PRINT 191, DUMP 205, SEARCH 215) and
  FORT and PLIG, which took STS pieces of other subtasks off the
  oracle's list.
- **err113**: MAC113A and MAC113B are now compared by
  TestErr113Procedure, not left to TestErr113Macro: MAC113B is VMS's
  exactly, and MAC113A but for the two `!` columns of `.ADDRESS R3`
  that mac113Allowed already allows in the listing (err113Differences).
- The oracle: 248 pieces differ (from 296), none of them MACRO's. The
  host guard has MACRO's, FORTRAN's, and PLI's outputs into a missing
  host directory, a host directory as PLI's source, and FORTRAN's
  ENDNOOBJ and ENDDIAGS naming a host source in quotes.
- Documents: USERS-GUIDE.md's MACRO example and FORTRAN's closing
  message, FORTRAN-MANUAL.md's and PLI-MANUAL.md's examples (and
  FORTRAN-MANUAL.md's INCLOPEN, subtask 3's form), HELP FORTRAN and
  HELP PLI, DEVIATIONS.md's MACRO entry marked resolved.
- Left as it is: MACRO's own messages for govax's extensions
  (`%VAX-W-IGNORED` for `.ENABLE TRUNCATION`) keep govax's facility,
  which subtask 9 renames *(Subtask 9: `%GOVAX-W-IGNORED`.)*; MACRO's `MACLBFMTER` now names no library,
  as VMS's text doesn't.

### 2026-12-08: subtask 5, LINK, LIBRARY, and ANALYZE

- **LINK's inputs.** A file that can't be found is named with its
  default type (`TypedFailure`: OBJ, OLB, OPT), and a wildcard in one is
  OPENIN over `LIB$_NOWILD` (`NoWildcard`). A file whose records aren't
  an object's is read as VMS's LINK reads it (`link.ScanObject`,
  `internal/link/badobject.go`): a type past EOMW is RECTYP in the first
  pass and ILLRECTYP in the second; a record of a good type outside a
  module is SEQNCE (a main header must have structure level 0 and a
  name of 1 to 31 characters, or an image's block of zeros would begin
  a module); a file that ends inside a module or never began one is
  NOEOM, then ERRORS. LINK no longer stops at such a file: it reads the
  rest, resolves the other modules' symbols, and says pass 1's
  messages, NOIMGFIL, the undefined symbols, then pass 2's
  (`link.BadObjects`), which made testdata/link68's E3 VMS's line for
  line, so the link68 oracle's E3 exception is gone. An empty object
  file is `%LINK-W-EMPTYFILE`, and the link goes on without a module
  from it; no object at all is `%LINK-F-NOMODS`; a library first with no
  /INCLUDE is `%LINK-F-FIRSTMOD`; a module /INCLUDE names that isn't
  there is `%LINK-W-NOSUCHMOD` (the link goes on, its status LINK's
  warning); a file that isn't a library is `LINK-F-OPENIN` over
  `-LBR-E-ILLFMT` (`-RMS-E-EOF` for an empty one:
  `libraryFormatFailure`).
- **LINK's outputs.** An image LINK can't make is `LINK-W-OPENOUT` over
  RMS's condition and `%LINK-E-NOIMGFIL` (`linkNoImage`), with
  NOIMGFIL's status; a map it can't make is `LINK-W-OPENOUT`, and the
  link goes on with LINK's warning status. /SHAREABLE names the image,
  by its value or by default, and /EXECUTABLE is then ignored, as the
  Linker manual says and K02 showed. Under /NOEXECUTABLE, USRTFR names
  `NL:[].EXE;` as VMS's did.
- **LIBRARY.** A library that can't be found is named with its default
  type (OLB, or the output form under /CREATE); a wildcard in its name
  is OPENIN over `RMS$_WLD`; a file that isn't a library is OPENIN over
  `-LBR-E-ILLFMT` or `-RMS-E-EOF`; its outputs (the rebuilt library,
  /EXTRACT's file, /LIST's file) are OPENOUT. /DELETE and /EXTRACT of a
  name that matches no module are `%LIBRAR-E-LOOKUPERR` over
  `-LBR-E-KEYNOTFND`, and the command stops; **/ONLY** is new
  (`LibraryOptions.Only`, `lbr.ListOptions.Only`): /LIST shows only the
  modules named, and a name that matches none is LOOKUPERR, the listing
  going on. An input file that can't be read is `LIBRAR-W-OPENIN`
  (`library.inputFailure`); an empty object file inserts nothing,
  silently, as VMS's did; an input that isn't an object is RECTYP's
  status.
- **ANALYZE/OBJECT and /IMAGE.** A file that can't be found is
  `ANALYZE-E-OPENIN` over RMS's secondary condition alone, as VMS 7.1's
  showed it (`analyzeConditionLine`: SS$_NOSUCHFILE for a file or
  directory not found, SS$_NOSUCHDEV for a device the system hasn't,
  RMS's own condition when there's none), named with the default type.
  The /OUTPUT file is checked before any file is read
  (`rms.Session.OutputPossible`; a host file's missing directory too),
  and one that can't be made is `ANALYZE-F-OPENOUT`, naming the file as
  the command gave it. At the terminal, the report's closing line is
  the count, with no `%ANALYZE-I-ERRORS`; with /OUTPUT, ERRORS gives
  each file's count, "1 error" for one (testdata/legacy72). `$STATUS`:
  `%X10B18009` with no errors at the terminal, `%X10B1869A` after an
  object file's errors, `%X10B18652` after a file that isn't an image,
  `%X10B18033` after /OUTPUT. `CLI_ANALYZEERRORS` is retired. A file
  that isn't a VAX object (its first record's type past EOMW, or no
  records) is reported as VMS's was (`anl`'s `notVAXObject`): each
  record "contains invalid type code" with a hex dump, and a summary of
  two VAX and six Alpha record types, all 0. A file that isn't an image
  is "This file is not a VMS native image." (`anl.NotImage`), one error,
  with no closing command line.
- **Unconfirmed** (govax's choices, no probe showed them): that a VAX
  record type first is what makes a file a VAX object, and that every
  record of a file that isn't one is an invalid type code; that every
  image ReadImage refuses is "not a VMS native image"; an image's errors
  at the terminal leaving the object's status (`%X10B1869A`), and a
  report to a file with errors leaving ERRORS as one without does;
  several bad object files' first passes all coming before any second
  pass; and an output's failure being checked after the first input is
  located (the probe's inputs all existed).
- The msg157 oracle: 161 pieces differ (from 248), none of them this
  subtask's but K03#7, LIBRARY/LIST's "Creator:" line, which names
  govax's librarian and is kept as govax's own. A page break in
  ANALYZE's report is compared through a mask: VMS's terminal driver
  showed its form feed as blank lines to the next page, govax's
  terminal sends the form feed.
- The host guard (TestHostFileMessages) has LINK of a host directory,
  ANALYZE/OBJECT and /IMAGE of a missing host file, and ANALYZE/OUTPUT
  into a missing host directory; no case is left to this subtask.
- Documents: USERS-GUIDE.md's LINK /SHAREABLE, LIBRARY /ONLY and
  LOOKUPERR, and ANALYZE's counts, statuses, and files of the wrong
  kind; HELP LINK /SHAREABLE, HELP LIBRARY /ONLY, /DELETE, and
  /EXTRACT, and HELP ANALYZE.

### 2026-12-08: subtask 6, the file commands

- **What VMS showed, now govax's.** A name that finds no file is COPY's,
  APPEND's, DUMP's, CONVERT's, and DIFFERENCES' OPENIN (COPY's status
  `%X1067109A`), and DELETE's, PURGE's, RENAME's, and TYPE's SEARCHFAIL;
  a device the system hasn't is RMS$_DEV under the same message, and a
  device it has with no volume RMS$_DNR (DIRECTORY's). SHOW SECURITY of
  a missing file is `%SHOW-F-READERR, error reading NAME` (it was
  OPENIN). RENAME into a directory that isn't there is OPENOUT naming
  the target (`renameTargetMissing`). BACKUP's save of a wildcard that
  finds nothing is NOFILES alone; a save set it can't make is
  `BACKUP-F-OPENOUT` (`%X10A38014`), and one on a device the system
  hasn't is `BACKUP-F-PARSE, error opening NAME` over RMS$_DEV. SUM's
  input not found is `SUM-I-OPENIN` (E for any other reason). SET FILE of
  a file that isn't there is `SET-F-SEARCHFAIL`; SET SECURITY's
  `SET-E-OPENOUT`. A secondary line is shown only under DNF, CRE, and
  DNR, in the Go commands and in DCLSHR's `DCL$FILE_MESSAGE`.
- **RUN.** An image's header's first block ends in the image code word
  (*VAX/VMS Internals and Data Structures*, 21.1.1.7): -1 for a native
  image, 0 for an RSX task, which VMS runs through
  `SYS$SYSTEM:RSX.EXE`: govax has none, so it is `DCL-W-ACTIMAGE` "RSX"
  over `CLI-E-IMAGEFNF` (`%X100388B2`), as VMS's was (`RUN SUB.DIR`,
  S.7's OPCDEC bug, is that). An empty file is IMGNAME over
  SS$_ENDOFFILE (`machine.ErrEmptyImage`); a file shorter than a block
  is read as if padded with zeros. A missing directory or device is
  IMGNAME over RMS's condition, its status RMS's (`imagePlaceMissing`).
- **Outputs.** DUMP and TYPE have `/OUTPUT` (CONSOLE.DCL, HELP, and
  TYPE.EXE's CLD), so their OPENOUTs can be shown: `DUMP-E-OPENOUT`
  (`%X00CD8112`, its own message, not the shared one), the name by
  default the dumped file's with .DMP; `TYPE-F-OPENOUT`, by default
  TYPE.LIS, checked before any file is typed; `/NOOUTPUT` types nothing.
  DIRECTORY's, SEARCH's, DIFFERENCES', and ANALYZE/RMS_FILE's outputs
  are their OPENOUT over RMS's condition (`Context.outputFailure`,
  `checkOutput`).
- **Host names (D.3).** Every failure names a host file by its path in
  double quotes, as given, with the command's default type and no
  version: `rms.DeniedError.MessageName`, `Session.NotFound` (and
  `hostMissing`: RMS$_DNF when the path's directory isn't there),
  `Context.hostFileCondition`, DCL's OPEN and `@`, RUN's ACTIMAGE and
  IMGNAME or IMAGEFNF (`hostImagePath`, `.exe` by default), CDU's
  OPENIN, and DCLSHR (TYPE.EXE's host messages, `DCL_HOST_FILE`'s). BACKUP's
  restore and compare quote a host file in every per-file message,
  CREATED and COMPARED too (`shownFileName`). DIRECTORY, DELETE,
  RENAME, and DUMP, which work on volume files alone, give a host name
  RMS$_FNF or RMS$_DNF when it isn't there, SS$_UNSUPPORTED when it is
  (`hostNameCondition`). F$MESSAGE and $GETMSG know none of BACKUP's own
  messages (`vmsdef.SystemMessage`), as VMS's system message file
  doesn't.
- **S.7's bugs.** COPY into a host directory names the file NAME.TYPE,
  with no version, and copies the highest version only; COPY to a host
  directory that isn't there is OPENOUT over RMS$_DNF unless /DIRS
  (question 3); `@"./nosuch"` is DCL's OPENIN over FNF (the embedded
  file system is asked only a name it can hold: `respath`); TYPE of a
  list heads a file from the second element on; COPY of a missing
  device's file is OPENIN over DEV; RUN SUB.DIR as above. SET
  COMMAND/OBJECT of text leaves `%X1011804A`, which F$MESSAGE doesn't
  know, as on VMS. `IF 1`, CALL's status, and `X = 1/0` are DCL's (subtask
  8). PRINT, the console's expression command at the DCL prompt, is a
  question for the author (F29).
- **Unconfirmed** (govax's choices): DELETE's `;0` shown as `;`; TYPE's
  heading with a selection qualifier (the rule without one is msg157's);
  DUMP's status for a protection failure; DIRECTORY's status after DNR;
  BACKUP's PARSE for RMS$_DEV alone; SUM's severity E for any reason but
  FNF; a host file that is there given to DIRECTORY, DELETE, RENAME, or
  DUMP being SS$_UNSUPPORTED; only the highest version copied into a
  host directory; RENAME's NOTRENAMED status still ABORT; DUMP's /OUTPUT
  file made after the input is open, TYPE's before; and the Go TYPE's
  /OUTPUT not taking `TYPE SYS$INPUT`'s or an OPEN logical name's text
  (TYPE.EXE's does).
- The msg157 oracle: 35 pieces differ (from 161), each listed: subtask
  7's K08, subtask 8's, govax's own (F29, K03#7), and the run's (K05,
  S00). It passes with TYPE.EXE too (`GOVAX_TYPE_IMAGE=1`,
  `msg157TypeImage`). TestHostFileMessages has TYPE, COPY, APPEND,
  DIFFERENCES, SEARCH, DUMP, CONVERT, BACKUP/LIST, OPEN, SET COMMAND,
  DIRECTORY/OUTPUT, and TYPE/OUTPUT of host files, `@`, DIRECTORY,
  DELETE, and RENAME; TestRunHostImageMissing has RUN's.
- Documents: USERS-GUIDE.md's host names in messages, TYPE's headings
  and /OUTPUT, DUMP's /OUTPUT and host files, and the examples whose
  host names are now quoted; HELP DUMP and HELP TYPE /OUTPUT;
  DEVIATIONS.md's batch queue entry (COPY's OPENIN and its facility,
  confirmed).

### 2026-12-09: subtask 7, MOUNT, DISMOUNT, INITIALIZE, and the volumes

- **MOUNT.** A container file that can't be opened is MOUNT's OPENIN,
  the path in quotes, over RMS's condition for the host's error
  (`rms.ContainerOpenError`, `mountOpenFailure`): `MOUNT DUA999: X` is
  `%MOUNT-F-OPENIN, error opening "X" as input`, `-RMS-E-FNF`, $STATUS
  %X1072109C. A file that holds no volume (`rms.NotVolumeError`: its
  size isn't a whole number of blocks, or it has no home block) is
  `%MOUNT-F-BADHOMBLK, bad home block encountered on volume`, from
  MOUNT's HELP/MESSAGE list. A name that isn't a device's form
  (`deviceNameForm`: two or three letters and up to five digits, after
  any node and `_`) is `%MOUNT-F-NOSUCHDEV`, as VMS 7.3 gave for
  `MOUNT NOSUCHDEV: X` (%X1072090C, the oracle's K08); one that isn't a
  name at all (`[FOO]`) is `%MOUNT-F-IVDEVNAM`, where CLI's
  BADFILESPEC was. A RAM disk unit that isn't defined is
  `%MOUNT-F-NOSUCHDEV` too. MOUNT_NOSUCHDEV and MOUNT_IVDEVNAM are
  VMS's layout, SS$ codes under MOUNT's facility 114, as DEVALLOC and
  DEVMOUNT were.
- **DISMOUNT** of a device that doesn't exist is `%SYSTEM-W-NOSUCHDEV`
  (%X00000908, K08); of one that exists with nothing mounted, still
  `%SYSTEM-F-DEVNOTMOUNT` (`notMounted`).
- **INITIALIZE device label**, VMS's form, now parses (CONSOLE.DCL's
  verb gains DEVICE and LABEL) and is answered as VMS answers it for a
  device it can't initialize (`InitializeDevice`, initdevice.go): a
  device that doesn't exist is `%SYSTEM-W-NOSUCHDEV` (K08), one with a
  volume mounted `%SYSTEM-F-DEVMOUNT`, any other `%SYSTEM-F-MEDOFL`.
  INITIALIZE alone is still INSFPRM.
- **INITIALIZE/CONTAINER.** A container the host won't create
  (`rms.ContainerCreateError`) is `%INIT-F-OPENOUT` over RMS's
  condition, the path in quotes (`initFailure`); a qualifier's message
  (no /SIZE and no /DEVICE) is itself, no longer wrapped in INITFAIL;
  ods2's failures to lay out a volume stay CLI_INITFAIL for subtask 9.
  *(Subtask 9: INITFAIL with a REASON line, `rms.ExplainOwn`.)*
- **The default and system volumes.** NODEFAULT and NOSYSVOL name the
  container in quotes (with `~` expanded), and the reason goes on the
  lines under them, never as Go text (`volumeNotMounted`): a mount's
  failure is MOUNT's message; a device already mounted, or the system
  volume's, `-MOUNT-F-DEVMOUNT`; a type govax hasn't, `-MOUNT-F-UNKDEV`
  (MOUNT's list) with a REASON line naming it; a label that isn't the
  one configured, `-MOUNT-F-INCVOLLABEL` and a REASON line with both
  labels; a host error, RMS's condition; no home directory for `~`, a
  REASON. SYSFILES (a refresh that failed) keeps its cause for
  subtask 9. *(Subtask 9: a damaged manifest's record as a REASON line,
  any other failure RMS's condition.)*
- The oracle: K08 matches but for #3 and #4, now listed as govax's own
  (MOUNT makes the device a container is mounted on, so DUA999 is one
  it may make, and its second parameter is a file, not a label).
  TestShr155Oracle failed only because the day had changed since the
  probe: `oracleMasks` gains a mask for a date before `hh:mm:ss`.
- **Unconfirmed** (govax's choices): BADHOMBLK's and UNKDEV's numbers
  and severities, and BADHOMBLK for any file that isn't a volume;
  OPENIN for a container file, and INIT's OPENOUT, with RMS's status as
  $STATUS since INIT's facility number isn't known; the device-name
  form rule; IVDEVNAM's status; INITIALIZE's MEDOFL for a device that
  exists with nothing mounted; DISMOUNT of such a device staying
  DEVNOTMOUNT.
- Documents: USERS-GUIDE.md's INITIALIZE/CONTAINER, MOUNT, and default
  volume messages, with examples run on govax; HELP INITIALIZE on
  INITIALIZE device.

### 2026-12-09: subtask 8, DCL's own messages

The probe's D cases were the list (V.4 and the oracle's subtask 8
pieces); each now matches VMS 7.3:

- **NULFIL.** A file specification qualifier given "=" and nothing
  after it is `%DCL-W-NULFIL, missing or invalid file specification -
  respecify`, no segment, $STATUS %X000380E0 (`CLI_NULFIL`, the grammar
  engine's `TypeFile`): `DIRECTORY/OUTPUT=` (D03). DIRECTORY's /OUTPUT
  is now `$file`.
- **DIRECTORY/OUTPUT** with no file writes to SYS$OUTPUT, as the
  Dictionary says and the batch log showed (B01), where govax wrote
  DIRECTORY.LIS; a device or directory alone (`/OUTPUT=[KIER]`) is
  DIRECTORY.LIS there (`directoryOutputName`).
- **DIRECTORY/BRIEF** exists, and /BRIEF and /FULL are one setting, the
  last one counting (CONSOLE.DCL's `synonym`, as LOGOUT's): D04's
  `/BRIEF/FULL` lists in full.
- **IVKEYW's segment** keeps a leading NO: `SET NOSUCHOPTION` is
  `\NOSUCHOPTION\` (D06; `matchKeyword`, as `matchQualifier` already
  did).
- **An unterminated quoted string** runs to the end of the line, as in
  DCL: `COPY "T.TXT Y.TXT` is one parameter, and DCL prompts `_To:`
  (D08). COPY's prompts are VMS's, `_From:` and `_To:` (were `_Source:`
  and `_Destination:`). Ctrl/Z at a parameter prompt leaves $STATUS as
  it was (D08's %X00010001); Phase 51 had set %X10000001, which its
  check on VMS's console took to be SS$_NORMAL marked as shown, and was
  more likely the status before.
- **USGOTO** has the label as its segment, `\NOSUCHLABEL\` (D30).
- **RETURN without GOSUB** in a procedure shows nothing and goes on
  (D32; BADRET is no longer shown). Whether VMS goes on or ends the
  procedure is unconfirmed: X3.COM's EXIT came next either way.
- **IF without THEN.** DCL passes over the commands after a block IF
  until its THEN (VMS 7.3, dcl50's round 5: S.7's `IF 1` that
  "swallows" lines at the prompt is VMS's behavior). A procedure that
  ends while a block still waits for its THEN shows
  `%DCL-E-INVIFNEST`, $STATUS %X1003894A (D35; `thenNeverCame`). A
  block whose THEN came, left open at the end, still says nothing
  (unconfirmed).
- S.7's other two items are VMS's: `X = 1/0` succeeds on VMS 7.3
  (%X00030001, D09), and CALL to a label that isn't there leaves
  USGOTO's status after showing USCALL (D31). govax matched both
  already.
- **A bug the probe's long listing showed.** A session's DCL writes
  SYS$OUTPUT a line at a time, and lines the terminal's output queue
  can't take yet (past its 4 KB high-water mark) wait in the CLI. The
  next command's prompt didn't wait for them: under load, the replay
  saw `$ ` in the middle of D04's full listing. `nextLine` now flushes
  them first, the process waiting while the queue drains. With it,
  mu151's T07 (Ctrl/O during a TYPE) may now see its Ctrl/O during the
  output, as VMS did, or, as it mostly does, at the prompt after; the
  oracle's rules gain `timing`, pieces not compared because they go
  either way, and T07#2 is one.
- The msg157 oracle: 15 pieces differ, none of them DCL's: D04#1 and
  B01#2 are the run's (the directory's files; VMS's heading names the
  volume's logical name).
- Documents: USERS-GUIDE.md's DCL rules (an unterminated string, the
  parameter prompts and Ctrl/Z), DIRECTORY's /BRIEF and /OUTPUT, IF's
  block form, GOSUB's RETURN, GOTO's message; HELP DIRECTORY /BRIEF and
  /OUTPUT, HELP RETURN.

### 2026-12-09: subtask 9, govax's own messages

- **The facility.** `vmserrors`' `VAX` facility is `GOVAX`, its 125
  constants `GOVAX_*`, and every `%VAX-` text in Go, help, and the
  documents `%GOVAX-` (one commit). Nine `VAX_` names in comments that
  cite the old C source were left.
- **The texts** (D.8). `vmserrors`' texts were restyled one by one:
  lowercase unless a name or keyword starts them, no final period, " - "
  or ", " for a semicolon, no "yet" or phase citations, possessives
  rewritten ("!S on the system volume not used - using the built-in
  one", "the definition of program section !S"). Not changed: the texts
  that are VMS's (DBG's INITIAL, NOTRECORD, and others; SS's
  LNMCREATED) and the assembler's, which keep real MACRO's capitals, as
  the probe logs show them ("%MACRO-E-DIRSYNX, Directive syntax error");
  their possessives were still rewritten. RAMQUOTA and NOTOPER were
  shortened, since LOGOUT's and SHUTDOWN's lines passed 80 columns.
- **The literal messages** in Go (about 160). Most are VMS's own
  (COPIED, RENAMED, LIBRAR's, DISM's, OPCOM's) and stay. govax's: PPF,
  QUEUES, PAGEFILE, NOPAGEFILE, PAGEFILESIZE, and DEBUG's NOHELP showed
  Go's text after a colon. Each now ends at its subject ("page file not
  closed") with the reason on the lines under it. IDLE, PAGEFILEFULL,
  MEMEXHAUST, and EDIT's VFCCONTROL lost their semicolons. LIBRAR's
  ILLKEYLVL keeps its semicolons: they are VMS's (the probe's
  `HELP/MESSAGE`).
- **`cmd/govax` and `sshline`.** A command-line error keeps the Go
  error after a colon, as a host program's does ("govax: --cpu-profile:
  open x: permission denied"); a possessive or two and a semicolon were
  rewritten (the console among them, the configuration warning, the
  SSH host key's file mode).
- **InlineCause off, and removed.** A `VMSError`'s cause is shown by
  `appendCause` as:
  - a `vmserrors.Detail`, lines already written for the message, which
    errors.Is and errors.As still see through;
  - another message (`VMSError`, `ConditionError`), as a second
    condition starting "-";
  - a `Reason`, as `-GOVAX-I-REASON`;
  - anything else, nothing, unless `vax.messages.cause` is on.

  The helpers that make a cause (`rms/causelines.go`):
  - `rms.CauseLines` and `rms.Explain`: RMS's condition for a file's
    failure (a nil `Session`'s `Condition`).
  - `rms.ExplainOwn`: the same, but an error RMS has no condition for,
    one of govax's own sentences (lbr's, obj's, link's), becomes a
    REASON line, its package prefix ("lbr: ") taken off, where Explain
    would say RMS$_RER.
  - `vmserrors.AsReason`: that last part alone, for the assembler,
    which can't import `rms`.

  Uses:
  - LINK's, LIBRARY's, and ANALYZE's govax sentences became Reasons;
    their file errors use Explain.
  - The grammar's own errors (CLI_LINEERR) are REASON lines.
  - SYSGRAMMAR and GRAMMAR give the read error's condition.
  - MOUNT's SYSFILES gives a damaged manifest's record as a REASON line
    (`sysvol.ManifestError`), any other failure RMS's condition.
  - INITFAIL, DISMOUNT's and RAM disks' SS_NOMOUNT, RUN's ACTIVATE and
    FIXUP, and the ROM file reads use ExplainOwn.
  - EDIT's COMMAND, SCRATCH, and NOTSAVED and govax's HOSTCMD lost the
    ": !S" that carried Go's text; their causes go under them
    (SPAWN/HOST's exit status: `-GOVAX-I-REASON, exit status 3`).
  - COPY/RECORD_FORMAT's refusals are REASON lines.
  - EDIT of a file that isn't there is `%EDIT-E-OPENIN` over RMS's
    condition. *Unconfirmed:* VMS's EDIT/TPU has its own message for
    this, and govax's EDIT is a host editor.
  - The console's ASM of a volume file that isn't there is
    `%GOVAX-E-OPENIN` over RMS's condition.
  - A first version of ExplainOwn returned a bare Reason, which cut the
    error chain: RUN lost its activation errors' types, and msg157's K05
    showed it. A Detail keeps the chain.
- **Host names in COPY's messages.** `rms.CopyResult` has `SourceHost`
  and `DestHost`, and COPY's COPIED, COPYING, and TEST name a host file
  in quotes (`ShownSource`, `ShownDest`). APPEND's inputs are always
  volume files; its output, when a host file, is quoted. /TIME's warning
  no longer holds Go's text.
- **STYLE-GUIDE.md** has a "Message texts" section with D.8's rules and
  the helpers above.
- Tests: the whole suite, and the console's again under
  `GOVAX_TYPE_IMAGE=1`. TestSSHIdleAndKeepAlive failed once in a full
  run, at its keep-alive step before the idle message; it passes alone,
  as it has before under load.

### 2026-12-09: subtask 10, the compilers' diagnostics

- **PL/I** (`pli/diag/messages.go`, 296 texts): 42 rewritten.
  - Possessives became "of" phrases: "the OTHERWISE of the SELECT
    group", "the value of this constant expression", "chapter 6 of the
    User's Guide", "the default handling of PL/I".
  - The semicolons went: BADCOMPARE's instruction follows " - ", and
    POINTERUSE, FILEUSE, and ENTRYUSE join with ", and".
  - NOTIMPL lost "yet".
  - COMPILERBUG says "- report it as a govax problem", without
    "please".
  - CONPREC's arguments are reordered with `%[n]s`.
  - Kept as they were: SUMMARY, which is VAX-11 PL/I's own closing line
    (the 1983 manual's 3.4); BADINCLUDE, whose semicolons are PL/I's
    syntax; and natural possessives ("the procedure's name", "the
    function's type").
  - NOTIMPL's arguments with possessives were rewritten where the sema
    pass writes them ("a pseudovariable as the target of a GET").
- **FORTRAN** (`fortran/diag/messages.go`, 543 texts): 90 rewritten,
  the same way.
  - "the type of %s", "the bounds and step of an implied-DO list",
    "the CHARACTER dummy argument %[3]s of %[2]s".
  - The substring messages name the characters "of" the variable, their
    arguments reordered.
  - The instructions after " - ": "use /NOOPTIMIZE to debug", "use STOP
    or END", "make the file with FDL".
  - Kept: EMPTYSEMI (its ";" is the statement's); natural possessives
    ("the unit's END", "a function's own name", "the type's
    components"); and ARRAYARG, whose argument often carries an
    appositive ("RESHAPE's SHAPE, an INTEGER array of rank one, must be
    an array"), which an "of" phrase would split.
  - The arguments sema writes into BOUNDVAR, BOUNDREF, ELEMBOUND,
    ARRAYRANK, MODFACT, RESULTNAME, DATADOVAR, and the OPTIONS NOTIMPL
    were rewritten where they had a possessive ("in the bounds of an
    array", "2 when the rank of MATRIX_A is 1"). Short possessives of an
    intrinsic's argument keywords ("SHAPE's size", "ARRAY's type") stay.
- **Golden files**: the parse, sema, ir, source, and codegen goldens
  were regenerated with `-update` (only message lines changed). The
  inline expectations of the packages' tests, FORTRAN-MANUAL.md,
  FORTRAN-INTERNALS.md, PLI-MANUAL.md, USERS-GUIDE.md, and HELP FORTRAN
  and HELP PLI were updated by an anchored replacement. Each message
  is matched by "FAC-S-IDENT, ", "L:C IDENT ", or "IDENT: " followed by
  its old text; the format verbs are wildcards, mapped by argument
  index, so the reordered texts keep their values in place. The help
  library was regenerated.
- Tests: the whole suite.

### 2026-12-09: subtask 11, the documents

- **A check of every quoted message.** A throwaway program dumped every
  message text govax knows (`vmserrors.Messages` and `vmsdef`'s tables),
  and the compilers' tables were read from their source. A script then
  matched every `%FAC-S-IDENT, text` line in `docs/` and HELP against
  them, with FAO and fmt directives as wildcards and a line that wraps
  taken as a prefix. What it found were prose mentions, not stale
  quotes. The subtasks had kept their own examples up to date as they
  went. Two greps confirm that no message line in the documents shows Go
  error text, and that none names a host file without quotes.
- **USERS-GUIDE.md**: the general rules of chapter 6 say how a message
  reads (facility, severity, the "-" lines under it, `-GOVAX-I-REASON`,
  the GOVAX facility); the debugging keys add `vax.messages.cause`.
- **VAX-VMS-INTERNALS.md** 9.12: a host file is named in quotes; the
  condition goes on a line of its own; a Go command never shows the Go
  error, and `vax.messages.cause` adds it.
- **DEVIATIONS.md**: "[Phase 157] Messages that are govax's own, beside
  VMS 7.1's": PRINT (open, the author's question), LIBRARY/LIST's
  creator, MOUNT's devices, the compilers' closing messages, EDIT's and
  ASM's OPENIN, and the compilers' own wording.
- **PLAN.md**: the phase's row is marked done, and a summary section is
  added. **CLAUDE.md** names Phase 157 and the style guide's "Message
  texts".
- FORTRAN-MANUAL.md and PLI-MANUAL.md were brought up to date in
  subtasks 4 and 10, and the check found nothing left in them.

### 2026-12-09: fixes found while preparing the checklist

- **IDLE's count.** The SSH line's idle message said "no input for 1
  minutes"; `idleMessage` now gives "1 minute" and "1 second" for one
  (`corevms/idlemessage_test.go`).
- **EDIT's OPENIN.** EDIT of a missing file named it as typed; it now
  names the full file, as VMS's utilities do: `%EDIT-E-OPENIN, error
  opening SYS$SYSROOT:[SYSMGR]NOSUCH.TXT;9 as input` over
  `-RMS-E-FNF, file not found`.
- **EDIT's EDITOR.** The text is now "the editor !S failed - !S is
  unchanged", and why the editor failed goes on the line under it
  (`rms.ExplainOwn`), in place of the Go error text in the message.
- **SPAWN/HOST's /INPUT and /OUTPUT.** A host file that couldn't be
  opened was `%GOVAX-E-HOSTCMD, host command ./nosuch.txt failed`, naming
  the file where the command goes. It is now RMS's condition alone, as
  for a volume file (`%RMS-E-FNF, file not found`; a missing directory
  is `%RMS-E-DNF` over `-SYSTEM-W-NOSUCHFILE`). USERS-GUIDE.md's SPAWN
  section says so.
- **The compilers' "at line N of".** A FORTRAN or PL/I diagnostic's
  second line named a host source file by its bare path, though D.3
  quotes every host file a message names (ENDDIAGS already did). Each
  compiler's `source.File`, its `File`, and `diag.Position` gain
  `Shown`, the name as a message gives it; the FORTRAN and PLI commands
  set it to the quoted path for a host file (`shownSpec`), and to
  `"/path/lib.tlb"(MODULE)` for a module of a host text library
  (`shownModule`). `Spec` stays the plain path, which the listings,
  the MACRO file's comments, and the debugger's records keep:
  `at line 2 of "/u/src/bad.for"`.
- **RUN of a host file with a type of its own.** `RUN "./a.txt"` said
  `image file not found`, though the file was there: the activator's
  host search (`machine.findImage`) added `.exe` to any name not ending
  in it, and looked for `a.txt.exe`. It now gives the default type only
  to a name without one, as RMS does and as DCL's `hostImagePath`
  already did, so the file is activated and judged as the volume's
  would be (RSX for a short text file, K05). DCL's `foundImageFile`
  looks for a host image too, so a host file that is there but isn't an
  image gets IMGNAME and BADHDR as a volume file does
  (`TestFindImageType`, `TestRunHostImageMissing`).

## Where things stand

- Subtask 12: the author's hands-on checklist, in "The author's
  checklist (subtask 12)", is ready for the author's run; it is marked
  done when the results are logged.
- A question for the author: PRINT at the DCL prompt (F29).
- Not in this phase: VMS's terminal driver shows a form feed on a
  terminal without hardware form feeds as the blank lines to the next
  page; govax's terminal sends the form feed itself (the msg157
  oracle's mask for ANALYZE's pages).
