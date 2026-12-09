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
- `COPY NOSUCHDEV:NOSUCH.TXT Y.TXT` says
  `%SYSTEM-F-DEVNOTMOUNT, device is not mounted`, where TYPE, given the
  same name, says SEARCHFAIL over RMS$_DEV and SS$_NOSUCHDEV.
- MACRO's diagnostics for a source that isn't MACRO are
  `%DCL-E-ASSEMBLING, Assembling ...: line 1: VAX-E-BADOPCODE, Invalid
  opcode "HELLO"` and `%DCL-E-ASMERRORS`, whose status has no message
  (`%NONAME-E-NOMSG`); SET COMMAND/OBJECT of text gives a CDU status
  whose message F$MESSAGE doesn't know.
- A CALL to a label that isn't there shows `USCALL` but leaves
  `$STATUS` at `USGOTO`; `X = 1/0` succeeds. Both are to be checked
  against the probe before they are called bugs.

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
   the run is the author's.)
3. The classifier and the message routine (D.1, D.2), the host-name
   form (D.3), `VMSError`'s cause (D.4) and `SS_NOSUCHFILE`'s text;
   tests in `rms` and `dclcmd`; the guard test.
4. The compilers and the assembler: MACRO, FORTRAN, PLI, their includes,
   libraries, and outputs, volume and host; `ENDDIAGS` and `ENDNOOBJ`
   (D.6).
5. LINK, LIBRARY, ANALYZE/OBJECT, ANALYZE/IMAGE: inputs, options files,
   libraries, outputs, and their format errors, with the probe's
   messages.
6. The file commands: COPY, APPEND, RENAME, DELETE, PURGE, DIRECTORY,
   DUMP, DIFFERENCES, SEARCH, BACKUP, CONVERT, SET COMMAND, SET FILE,
   SET SECURITY, EDIT, RUN, `@`, OPEN; DCLSHR's `DCL$FILE_MESSAGE` and
   the images regenerated; the S.7 bugs.
7. MOUNT, DISMOUNT, INITIALIZE, RAM disks, the default and system
   volumes (the System Messages manual's MOUNT messages, D.6).
8. DCL's own messages (D.7).
9. govax's own messages (D.8): the facility, then `vmserrors`, the
   literal strings, `cmd/govax`, and `sshline`; `STYLE-GUIDE.md`'s new
   section.
10. The compilers' diagnostics (D.8, question 4): PL/I, then FORTRAN,
    with their golden files.
11. Documents: USERS-GUIDE.md's examples and message texts,
    FORTRAN-MANUAL.md and PLI-MANUAL.md where they quote a message,
    VAX-VMS-INTERNALS.md if it describes the mechanism, DEVIATIONS.md;
    PLAN.md's summary.
12. The author's hands-on checklist.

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

## Where things stand

- Subtask 2: the probe's run on the simh VAX, by the author
  (`testdata/msg157/README.md`, "Running it").
- Subtasks 3 and 4 don't need the probe and can start now.
