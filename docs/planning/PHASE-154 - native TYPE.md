# Phase 154 — TYPE as a native program

**Status:** planned 2026-12-07; the plan reviewed by the author the same
day ("The review"): every recommendation taken. The survey (subtask 1)
done 2026-12-07, and its questions answered the same day ("The survey's
review"). Subtasks 2 to 5 done 2026-12-07.

The author's request (2026-12-07): rewrite TYPE as a native program in
PL/I, `SYS$SYSTEM:TYPE.EXE`, which DCL runs when the user types TYPE at
the `$` prompt. Put the file selection that TYPE shares with DIRECTORY,
COPY, APPEND, and the rest in a shareable image, `SYS$SHARE:DCLSHR.EXE`,
for the commands that follow it. Let a verb's `/image=` win over a Go
handler bound to it when the image is there, with the handler as the
fallback when it isn't.

## Goal

1. **The grammar's image rule.** A verb (or syntax) in a `.DCL` grammar
   that has both an `/image=` and a Go handler (`Bind`) runs the image
   when the image is found, and the handler, silently, when it isn't. An
   `/image=` that isn't found, with no handler bound, is an error, as it
   is now (`%DCL-W-ACTIMAGE`, `-CLI-E-IMAGEFNF`).
2. **DCLSHR.EXE**, a shareable image of helper routines for DCL commands
   written in PL/I. Its first routine is `DCL$FILE_LIST`: given the name
   of the command's file parameter, it reads the parameter's value and
   the common file selection qualifiers (`/SINCE`, `/BEFORE`, `/BACKUP`,
   `/CREATED`, `/EXPIRED`, `/MODIFIED`, `/BY_OWNER`, `/EXCLUDE`,
   `/CONFIRM`) through the CLI$ routines, and produces the files they
   select. It returns a status. When the status is an error,
   `DCL$FILE_LIST` has already shown the message.
3. **TYPE.EXE**, in PL/I, gets its files from `DCL$FILE_LIST`, reads its
   own qualifiers (`/PAGE`), and types each file. Its output and
   messages match today's Go TYPE byte for byte, and so it matches every
   probe that TYPE's oracles hold it to.
4. **The sources** of both images, commented for a reader new to PL/I
   and to VMS, with a DCL procedure that builds them, are on the system
   volume in an examples directory. `DCLSHR.EXE` and `TYPE.EXE` are
   supplied files on every system volume, like `PCALC.EXE` and
   `PLIGRTL.EXE`.

The source's comments explain three things: what the command does, the
VMS interfaces it uses (the CLI$ routines, RMS, LIB$, the system
services, condition values and `$PUTMSG`), and how it reads its command
line. They also explain how PL/I calls VMS: `ENTRY` declarations and
`OPTIONS(VARIABLE)`, passing by reference, by value, and by descriptor,
`CHARACTER VARYING` against a fixed string, `GLOBALREF` condition
values, and why each argument is declared as it is.

## Starting point

- **TYPE in Go** (`internal/dclcmd/type.go`, about 300 lines, over
  `internal/rms`'s `Session.TypeHeaded`, `FileSelection`, and
  `ListElements`). It does the following:
  - A list of specifications, each taking the previous one's defaults
    (sel139's T06).
  - Wildcards. Each file found gets a heading of a blank line, its name,
    and a blank line (bat98).
  - A search list types the first file found.
  - A name without a wildcard that matches more than one file is
    CLI-W-AMBIGUOUS.
  - The selection qualifiers (Phase 139), and `/CONFIRM` (with its QUIT
    and ALL held across the list).
  - `/PAGE` (`Context.Page`: the host terminal's height, or
    `vax.console.lines`, or 24).
  - `/HOST`, and a bare name when the default directory is on the host
    (`Session.Locate`).
  - `SYS$INPUT` in a procedure types the data lines after the command
    (`TypeDCL`). A logical name that DCL's OPEN defined types the open
    file from where READ has got to.
  - Messages: `%TYPE-W-SEARCHFAIL` and `%TYPE-W-OPENIN` with RMS's
    status, facility 149 and the shared SHR$ messages (dcl50); a locked
    file (dcl50's F9); a protection refusal (prot93's A.4); a failing
    element's message shown and the list continued, with the last
    element's status taken as the command's.
- **The grammar** (`internal/dcl`). An entry with an image and a bound
  handler is a grammar error today (Phase 142's Decision 10):
  `Grammar.ImageConflicts` lists such entries, and `cmd/govax`'s
  `grammarFiles.unusable` rejects a volume's CONSOLE.DCL that has one.
  `dclshell`'s dispatcher runs the image only when no handler is bound
  (`dcldispatch.go`: `r.Image != "" && !g.HasHandler(r.Active)`), through
  `runSystemImage` (`sysimage.go`), which says ACTIMAGE and IMAGEFNF for
  an image that isn't there. With no system volume (no `SYS$SYSTEM`),
  `runSystemImage` falls back to `runForeign`.
- **What a native image already has.**
  - The CLI$ routines (`CLI$PRESENT`, `CLI$GET_VALUE`) answer from DCL's
    parse (Phase 142). LEDGER (`[SYSHLP.EXAMPLES.CLI]`) is a PL/I example
    of them.
  - RMS has `$OPEN` with XABDAT and XABPRO (`internal/rms/xab.go`),
    `$PARSE`, `$SEARCH`, and process-permanent files (`ppf.go`).
  - LIBRTL has `LIB$FIND_FILE`, `LIB$CONVERT_DATE_STRING`,
    `STR$MATCH_WILD`, `LIB$GET_INPUT`, `LIB$GETDVI`, and `LIB$SIGNAL`.
  - The system services include `$ASCTOID`, `$BINTIM`, `$GETDVIW`, and
    `$PUTMSG`.
  - LINK makes shareable images with `UNIVERSAL=` and a transfer vector
    in MACRO (PLIGRTL's `PLIRTL_VECTOR`, `plirtl.opt`).
- **What a native image lacks.** RMS refuses a host file to an image
  (`imagefile.go`: "is a host file"). `/HOST`, and the host default
  directory that tests use, can't be done in TYPE.EXE as things stand
  (Question 2).
- **The pattern to follow**: PCALC (`internal/pcalc`, Phase 133). It
  has PL/I sources in `src/`, a `build` package that compiles,
  assembles, and links in memory with fixed times so the image is
  reproducible, `mkpcalc` for `go generate`, a committed image with a
  check that the sources build it, and `internal/sysvol` entries for
  the image, the sources, and `BUILDPCALC.COM` in
  `[SYSHLP.EXAMPLES.PCALC]`.
- **The system volume** writes any supplied file that is missing at
  the next start (`sysvol/populate.go`). A TYPE.EXE the user deletes
  comes back when govax next starts (Question 7).

## Proposed decisions

These are to be confirmed or changed at the review, then by the survey.

**D.1 The image rule.** `dclshell`'s dispatcher runs an entry's image when
`FindSystemImage` finds it, whether or not a handler is bound. When the
image isn't found and a handler is bound, it calls the handler, with no
message. When the image isn't found and no handler is bound, it gives
ACTIMAGE and IMAGEFNF, as now. With no system volume, the handler runs
when one is bound. Only "not found" falls back. An image that is found
but fails to activate (a shareable image it needs is missing, a GSMATCH
mismatch) fails as RUN does. `ImageConflicts` and the check in
`grammarFiles.unusable` go. Phase 142's Decision 10 is marked "*(Changed
in Phase 154.)*".

**D.2 The package.** `internal/dclshr` follows PCALC's layout:

- `src/` holds the PL/I sources of DCLSHR's routines, `TYPE.PLI`,
  `DCLSHR.INC` (the `ENTRY` declarations and constants a caller
  `%INCLUDE`s), and `DCLSHR_VECTOR.MAR`.
- `dclshr.opt` holds the link options.
- `builddclshr.com` is the build procedure.
- `dclshr.exe` and `type.exe` are the committed images.
- `build/` and `mkdclshr/` do the build, with `go generate
  ./internal/dclshr`.
- A `TestCommittedImage` check holds the committed images to the
  sources.

The build compiles DCLSHR's sources, assembles the vector, and links
`/SHAREABLE`. It then compiles TYPE and links it against the
DCLSHR.EXE it just made. GSMATCH starts at 1,1, and its minor id rises
with each new entry, as for the RTLs.

**D.3 The transfer vector.** DCLSHR exports its routines through a
transfer vector in MACRO, the first cluster in the image, as PLIGRTL
does. A program linked against one DCLSHR then keeps working with a
later one. PL/I can't write a transfer vector, so this one small module
is MACRO, and its comments say why.

**D.4 DCLSHR is built into govax** (`internal/builtinimage`, beside
FTNRTL and PLIGRTL): found last when an image is activated. If
SYS$SHARE:DCLSHR.EXE is missing, TYPE.EXE still runs, and doesn't fail
with an activation error that the D.1 rule wouldn't fall back from.

**D.5 The interface.** Question 1 decides the shape. The proposal is an
iteration, to keep the order of TYPE's output.

```
status = DCL$FILE_LIST(parameter, facility, context)
status = DCL$NEXT_FILE(context, filespec, flags)
status = DCL$END_FILE_LIST(context)
```

- `DCL$FILE_LIST` reads the parameter's list and the selection
  qualifiers, and checks their values. A bad `/SINCE` time or
  `/BY_OWNER` UIC is shown and returned before any file is looked for,
  as Go's `FileSelection` does now.
- `DCL$NEXT_FILE` returns the next file selected, in full, through
  `$PARSE` and `$SEARCH` (a list element taking the previous element's
  defaults as a related name). It asks `/CONFIRM`'s question. It shows
  an element's SEARCHFAIL in the caller's facility and moves on to the
  next element. Its flags say whether the file came from a wildcard,
  for TYPE's heading.
- `RMS$_NMF` ends the list. The final status tells the caller what the
  command's status should be (the last element's failure, with its
  message shown).

`facility` is the caller's facility number (149 for TYPE). The routines
build their SHR$ messages in it, so `%TYPE-W-SEARCHFAIL` comes from
DCLSHR and `%DIRECT-W-SEARCHFAIL` would come from DIRECTORY's caller.

*(Refined in subtask 4: `DCL$FILE_LIST(parameter, verb, facility,
default_name, context)` also takes the verb, for /CONFIRM's question, and
the default name, `.LIS` for TYPE. `DCL$NEXT_FILE` returns an element's
failure, its message shown and the inhibit bit set, rather than keeping
it, so the caller's last failure is the command's status whichever
routine it came from; the next call goes on with the next element.
`DCL$FILE_MESSAGE(facility, message, filespec, status, value)` is a
fourth entry, the SHR$ message with RMS's status after it, which TYPE
uses for OPENIN and READERR. Every number is passed by reference: a PL/I
procedure receives each parameter that way, and govax's PL/I, like
VAX-11 PL/I, has no VALUE parameter.)*

**D.6 TYPE.EXE** has two loops. The outer loop takes each file from
`DCL$NEXT_FILE`. The inner loop opens the file with RMS
(`FAB$V_SHRGET`, `SHRPUT`, and `SHRUPD` as Go's TYPE shares it), reads
it with `$GET`, and writes each record. With `/PAGE`, it writes a
screenful at a time, using the terminal's page length from `$GETDVI`
(Question 5), and prompts `Press RETURN to continue`. TYPE's own
messages are OPENIN, a locked file, and a protection refusal. It exits
with the command's status, with the inhibit-message bit set when the
message has been shown. Its procedures are external, each with one
job, and commented as LEDGER and PCALC are.

**D.7 The grammar entry.** CONSOLE.DCL's `verb type` gains
`/image=SYS$SYSTEM:TYPE.EXE`. The Go handler stays bound. It is the
fallback, and it does what TYPE.EXE can't (Question 2).

**D.8 The examples directory.** The sources go in
`SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]` (`sysvol.DCLSHRExamples`) with
`BUILDDCLSHR.COM`. It builds both images in the directory, and with
`INSTALL` as P1 it copies them to `SYS$SHARE` and `SYS$SYSTEM`, as
BUILDPCALC does. A `README.TXT` says what is there and how to change
TYPE safely: build in a directory of your own first.

**D.9 Fidelity.** No new probe is planned. TYPE's behavior was already
probed (dcl50, sel139, bat98, prot93), and the oracles that replay
those probes run against TYPE.EXE as well as the Go handler. A probe is
added only if the survey finds a case that the probes didn't cover and
that the native TYPE does differently (for example `/PAGE` on the
terminal's page length).

## Questions for the review

1. **The list's shape.** The request has `DCL$FILE_LIST` fill in a list
   of files. A list filled before any file is typed changes what the
   user sees. `TYPE A.TXT,NOSUCH.TXT` would show NOSUCH's SEARCHFAIL
   before A's text, where VMS and today's TYPE show it after. `/CONFIRM`
   would ask about every file before typing any. A big wildcard would
   need a list of unknown size in PL/I.
   **Recommendation:** the iteration in D.5, which keeps the name
   `DCL$FILE_LIST` for the call that starts it. The alternative is a
   list (a chain of `BASED` nodes) in which each element's failure is
   kept and shown by `DCL$NEXT_FILE` as the caller reaches it. That
   alternative has the same order but more machinery.
2. **Host files.** An image can't open a host file. That rules out
   `TYPE/HOST`, and a bare name when the process's default directory is
   on the host, which is how most console tests run. The options are:
   - (a) DCL runs the bound Go handler for such a command. A grammar
     flag on `/HOST` would say "this qualifier needs the handler", and
     the dispatcher would also choose the handler when the file
     parameter is a host file by `Session.Locate`'s rule.
   - (b) Let RMS give an image host files: a phase of its own, with
     Phase 97's rules.
   - (c) TYPE.EXE refuses them.

   **Recommendation:** (a) now, with (b) recorded as future work.
3. **Messages' facility.** Should `DCL$FILE_LIST` take the caller's
   facility number (D.5)? The alternative is to read it from `$VERB`
   through a table in DCLSHR.
   **Recommendation:** take the number, which keeps DCLSHR free of a
   table of commands.
4. **Names and places.** The request names the image DCLSHR.EXE in one
   place and DCLRTL.EXE in another. This plan uses **DCLSHR.EXE**, in
   `SYS$SHARE`. The sources go in `[SYSHLP.EXAMPLES.DCLSHR]` (D.8), a
   subdirectory of the examples beside PCALC's and CLI's. Is that what
   "[.EXAMPLES]" meant?
5. **`/PAGE`'s screen.** Go's TYPE pages by the host terminal's height
   (or `vax.console.lines`). A native TYPE naturally asks the terminal
   device for its page length (`SET TERMINAL/PAGE`), as VMS's TYPE
   does. That length may differ from the host window's height.
   **Recommendation:** the device's page length, with the difference
   noted in USERS-GUIDE.md.
6. **`SYS$INPUT` and OPEN's files.** TYPE of procedure data lines, and
   of a file DCL's OPEN holds, go through RMS's process-permanent files.
   If the survey finds that an image can't reach either as Go's TYPE
   does, should those cases also fall to the handler (as in 2a), or be
   fixed in RMS within this phase?
   **Recommendation:** fix in RMS if the fix is small. Otherwise use the
   handler, and log it.
7. **A deleted TYPE.EXE comes back.** A supplied file that is missing
   is written again at the next start. Deleting TYPE.EXE therefore falls
   back to Go only until govax restarts. Is that enough? The
   alternative is to make TYPE.EXE a seeded file, written once and
   never again. That would leave a user who deleted it on the Go TYPE
   for good, but would also leave them without later fixes.
   **Recommendation:** keep it supplied.
8. **DCLSHR for other programs.** Should DCL$ routines also be
   `%INCLUDE` modules in `PLIGSYSDEF.TLB`, so any PL/I program can call
   them? The other option is `DCLSHR.INC` in the examples directory
   only, for now.
   **Recommendation:** DCLSHR.INC only, until a second caller exists.

## The review (2026-12-07)

The author: "Take your recommendations on all eight; DCLSHR is right."

1. `DCL$FILE_LIST` starts an iteration; `DCL$NEXT_FILE` gives each file,
   its failures shown as it reaches them (D.5).
2. Host files go to the Go handler (option a); RMS host access for
   images is future work. *(Resolved in Phase 156: TYPE.EXE types host
   files itself, through govax's HFSRTL, and `/HOST` is no longer
   `/handler`.)*
3. `DCL$FILE_LIST` takes the caller's facility number.
4. The image is DCLSHR.EXE, in `SYS$SHARE`; the sources are in
   `[SYSHLP.EXAMPLES.DCLSHR]`.
5. `/PAGE` uses the terminal device's page length.
6. SYS$INPUT's data lines and OPEN's files: fixed in RMS if small,
   otherwise the handler, logged.
7. TYPE.EXE stays a supplied file.
8. `DCLSHR.INC` in the examples directory only.

## Survey (subtask 1, 2026-12-07)

### S.1 What was read and run

- The DCL Dictionary's TYPE (OpenVMS 7.3-1, DCLII–502 to 506). The RMS
  Reference Manual (OpenVMS 7.3-1): `$OPEN`'s NAM input and output
  fields (Tables RMS–51 and RMS–52), `$PARSE`'s (RMS–58), and NAM$L_WCC
  (5.26).
- govax's code: `dclcmd/type.go`, `rms/type.go`, `dclcmd/selection.go`,
  `dclshell`'s `dcldispatch.go`, `sysimage.go`, and `dclinput.go`
  (`TypeDCL`), `dcl`'s `valuetypes.go` and `grammar.go`, `rms`'s
  `search.go`, `open.go`, `namfid.go`, and `nam.go`, PL/I's definition
  modules (`internal/pli/sysdef`), and PLIGRTL's vector and options.
- Six PL/I programs, compiled, linked, and run on govax on a scratch
  system volume. They are scratch work, not kept: what they found is
  below.
  - **SV154**, a verb defined by SET COMMAND with TYPE's parameter and
    qualifiers, prints what the CLI$ routines give. It walks the files
    with `$PARSE` and `$SEARCH` through hand-declared FAB, NAM, and XAB
    structures, opens each with XABDAT and XABPRO, and tries
    `LIB$CONVERT_DATE_STRING`, `$ASCTOID`, `STR$MATCH_WILD`,
    `LIB$GETDVI`, and `$PUTMSG`.
  - **RD154**, a foreign command, reads a file with PL/I's record I/O,
    for `SYS$INPUT` and OPEN's files.
  - **SHR154** and **MN154**: a PL/I procedure in a shareable image with
    a MACRO transfer vector, and a main program that calls it twice.
  - **OFFS** prints `$FABDEF`'s, `$NAMDEF`'s, and `$XABDEF`'s offsets.

### S.2 What was found

- **The CLI$ routines** work as DCLSHR needs.
  - A `/list` parameter's values come one at a time, CLI$_COMMA for each
    but the last, then CLI$_ABSENT.
  - CLI$PRESENT and CLI$GET_VALUE work on the selection qualifiers.
    `/SINCE` alone gives TODAY.
  - `$VERB` gives the verb's first four letters (`SV15`). DCLSHR doesn't
    need it (Question 3).
- **Sticky defaults** work through `NAM$L_RLF`. In `[.SUB]A1.TXT,B1.TXT`
  the second element's `$PARSE`, with the first's NAM as its related
  file, found `[PROBE.SUB]B1.TXT`.
- **XABDAT and XABPRO** give the creation and revision dates, the
  owner's UIC, and the protection. PL/I declares the blocks as
  structures whose fields fall at `$FABDEF`'s, `$NAMDEF`'s, and
  `$XABDEF`'s offsets. PL/I's definition library has only those
  modules' constants, not the structures, so DCLSHR declares FAB, NAM,
  RAB, XABDAT, and XABPRO itself. That is also a good place to teach
  them.
- **Finding: `$OPEN` by NAM clears NAM$L_WCC.** After `$SEARCH`, a
  `$OPEN` with `FAB$V_NAM` through the same NAM sets WCC back to 0, so
  the next `$SEARCH` returns the same file again, for ever. This is the
  usual VMS loop: search, open, close, search. `namfid.go` and
  `open.go` call `clearNAMOutputs`, which clears WCC with the outputs.
  The RMS manual's Table RMS–52 doesn't list WCC among `$OPEN`'s NAM
  outputs; only `$PARSE` writes it (RMS–58). No probe of govax's
  recorded WCC after a `$OPEN`. Without the `$OPEN`, the search goes
  A1, B1, then RMS$_NMF. D.11 fixes it.
- **Times.** `LIB$CONVERT_DATE_STRING` takes TODAY and YESTERDAY but
  refuses a delta or combination time (`-1-`). A grammar value of type
  `$datetime`, though, reaches an image already converted to an
  absolute time (`dcl/valuetypes.go`'s `convertDateTime`, as VMS's DCL
  does), and `$BINTIM` reads that. TYPE's `/SINCE` and `/BEFORE` are
  `$string` in CONSOLE.DCL today (D.10).
- **`$ASCTOID`** finds an identifier (`SYSTEM` is `[1,4]`) but refuses
  `[1,4]` (SS$_NOSUCHID). DCLSHR reads a UIC itself, and asks
  `$ASCTOID` only for a name (D.12).
- **`STR$MATCH_WILD`** works (STR$_MATCH, STR$_NOMATCH). It has no PL/I
  definition module, so DCLSHR.INC declares it (D.13).
- **`$PUTMSG`** of facility 149's SHR$_SEARCHFAIL (^X1238), with the
  name as its FAO argument and then RMS$_FNF, writes TYPE's lines
  exactly:

  ```text
  %TYPE-W-SEARCHFAIL, error searching for DUA0:[X]NOSUCH.TXT;
  -RMS-E-FNF, file not found
  ```

- **`LIB$GETDVI` of DVI$_TT_PAGE** on SYS$OUTPUT gives the page length,
  24 at the scripted console.
- **`SYS$INPUT` and OPEN's files need no RMS work** (Question 6). In a
  procedure, an image that opens SYS$INPUT reads the data lines after
  its command, as Go's TYPE types them. An image that opens a logical
  name DCL's OPEN defined reads on from where DCL's READ left off (line
  2 after one READ), as Go's `typeOpenFile` does. `DEFINE/USER
  SYS$INPUT file` works too.
- **A PL/I shareable image** works. Its MACRO transfer vector (`.TRANSFER`,
  `.MASK`, `JMP L^name+2`) calls a PL/I procedure, the procedure calls
  PLIGRTL, and its STATIC storage holds between calls and starts again
  with each run of the program.
- **The cost.** A PL/I image run from DCL costs about 1 ms on the
  development machine (100 runs of RD154 took 0.17 s, 100 Go TYPEs
  0.06 s, govax's start included). That is no reason to keep Go.
- **The compiler** warned DUMMYARG for a `BIT(64) ALIGNED` member of a
  structure passed to `SYS$ASCTIM`'s `BIT(64) ALIGNED` parameter, where
  a scalar passed clean. This may be a compiler mistake. Subtask 5
  checks it against the manual's 13.1.8.2 when DCLSHR's structures are
  written, and fixes or logs it.
- **The DCL Dictionary's TYPE** has more than govax's.
  - **The default file type is `.LIS`**, or what `TYPE$DEFAULT_FILESPEC`
    gives. Go's TYPE has no default type (Question 9).
  - Ctrl/C during a list goes on to the next file. Ctrl/O stops the
    current file and goes on to the next. These are TYPE's own handling,
    which an image can now do (Question 10).
  - `/OUTPUT`, `/CONTINUOUS`, `/PAGE=` keywords, `/SEARCH`, `/HEADER`,
    `/HIGHLIGHT`, `/EXACT`, `/TAIL`: govax's TYPE has none of them, and
    this phase adds none (Out of scope).
  - TYPE opens with shared read and write, as Go's TYPE does.
- **Tests.** The oracles whose probes type files are
  `TestTypeOracle`-like cases in dcl50, sel139, bat98, and prot93, and
  TYPE lines in some two dozen other probes' scripts (dbg89, for80,
  idx88, lib57–59, lnm91, mu151, pwd153, tt143, vol148, ...). Most
  console tests run with no system volume or a host default
  directory, so by D.1 and Question 2 they stay on the Go handler.
  Subtask 8 therefore needs a run of its own with TYPE.EXE installed
  and a volume default directory.

### S.3 Decisions after the survey

D.1–D.9 stand, with the review's answers. The survey adds:

**D.10 `/SINCE` and `/BEFORE` become `$datetime`** in CONSOLE.DCL's
TYPE (`/default=TODAY` kept). DCL converts the time, or refuses it with
IVATIME and its segment, before either TYPE runs. DCLSHR reads the
absolute time with `$BINTIM`. The Go handler gets an absolute time,
which `parseTime` reads as before. sel139's D52 and D53 (IVATIME's
segment) are checked against the new path.

**D.11 RMS: `$OPEN` keeps NAM$L_WCC**, by the RMS manual's Table RMS–52.
`clearNAMOutputs` gets a form that leaves WCC alone, for `$OPEN`'s two
paths. `$CREATE`'s table (RMS–30's) is checked the same way. A test runs
the search, open, close, search loop over two files. DEVIATIONS.md
gets an entry, resolved, so the change is on record.

**D.12 `/BY_OWNER`** is read by DCLSHR:
- `[g,m]` in octal, and `[name]` or `name` through `$ASCTOID`;
- no value means the process's UIC (`$GETJPI` JPI$_UIC);
- a bad one is reported with the condition Go's `FileSelection`
  reports.

**D.13 DCLSHR.INC** declares DCLSHR's entries, its constants, and the
routines PL/I's definition library lacks (`STR$MATCH_WILD`), each with
a comment on why it is declared so.

*(Refined in subtask 5: `STR$MATCH_WILD` is used only inside DCLSHR, so
DCLSELECT.PLI's DCL_WILD_MATCH declares it, with that comment, rather
than DCLSHR.INC, which is what a caller includes. DCLSHR's own
procedures are declared in FILELIST.INC.)*

### Questions after the survey

9. **The `.LIS` default.** VMS's TYPE gives a name with no type `.LIS`,
   or `TYPE$DEFAULT_FILESPEC`'s default. Go's TYPE gives none:
   `TYPE FOO` types `FOO.` today, `FOO.LIS` on VMS. TYPE.EXE gets this
   from a default name in its FAB, and the Go handler could follow.
   **Recommendation:** match VMS, in both paths, with a USERS-GUIDE.md
   note. Any test that types a name with no type changes.
10. **Ctrl/C and Ctrl/O between files.** VMS's TYPE goes on to the next
    file in a list on Ctrl/C, and on Ctrl/O stops the current file and
    goes on. Go's TYPE does neither.
    **Recommendation:** leave both out of this phase, recorded as
    future work. They need an AST and a check of how govax delivers
    Ctrl/C and Ctrl/O to an image, which is a phase's worth on its own.

## The survey's review (2026-12-07)

The author, on Question 9: "I agree that the VMS default ".LIS"
extension should be applied to our TYPE command as well."

**D.14 TYPE's default file type is `.LIS`**, in both paths. TYPE.EXE's
FAB has `.LIS` as its default name, or what the logical name
`TYPE$DEFAULT_FILESPEC` translates to when it is defined. The Go handler
gives a volume file the same default (a host file too, by `Locate`'s
rules, unless the survey of subtask 6 finds a reason not to, logged
there). Tests that type a name with no type change with it, and
USERS-GUIDE.md and HELP TYPE say so.

The author, on Question 10 and the survey as a whole: "Agreed on all
points." Ctrl/C and Ctrl/O moving on to the next file are future work.

**Bugs are in scope.** The author (2026-12-07): "any work in this phase
should assume that bugs found (RMS, ODS2, PL/I compiler or runtime, DCL
support, etc.) should be considered in-scope and fixed as part of the
work, even if it results in additional subtasks needing to be created to
manage new work." A bug found in this phase is fixed in this phase, with
a subtask of its own when it is more than a few lines, and recorded in
DEVIATIONS.md when it is a fidelity bug. So the DUMMYARG question
(S.2) is fixed if it is a compiler bug, not just logged, and D.11 stands.

## Subtasks (as now seen)

1. **Survey** (done 2026-12-07). See "Survey" above.
2. **The image rule** (D.1) (done 2026-12-07). Change `internal/dcl` and `dclshell`'s
   dispatcher, remove `ImageConflicts` from `grammarFiles`, and add
   tests: an image found, an image missing with a handler, an image
   missing without one, and no system volume. Update Phase 142's
   Decision 10.
3. **RMS: `$OPEN` keeps NAM$L_WCC** (D.11), with its test and
   DEVIATIONS.md entry (done 2026-12-07).
4. **The build** (D.2–D.4): `internal/dclshr`'s skeleton, the vector,
   `DCLSHR.INC`, a first routine, the build package, `go generate`,
   `TestCommittedImage`, and the `builtinimage` entry (done 2026-12-07).
5. **`DCL$FILE_LIST`** and the routines with it (D.5, D.10, D.12,
   D.13), with CONSOLE.DCL's `$datetime` change. Each qualifier and each
   message is tested through a small PL/I driver in `internal/dclshr`'s
   tests, not the console suite. Settle the DUMMYARG question here, and
   fix the compiler if it is wrong. (done 2026-12-07)
6. **TYPE.EXE** (D.6, D.14): typing, headings, `/PAGE`, TYPE's
   messages, its exit status, and the `.LIS` default; the Go handler
   given the same default. (done 2026-12-07)
7. **On the system volume** (D.7, D.8): `sysvol`'s entries (images,
   sources, BUILDDCLSHR.COM, README.TXT), CONSOLE.DCL's `/image=`, the
   rule for host files (Question 2), and a test that a deleted TYPE.EXE
   falls back to Go. (done 2026-12-07)
8. **Fidelity.** Run TYPE's oracle cases (dcl50, sel139, bat98, prot93)
   and the TYPE lines of the other probes' scripts against TYPE.EXE,
   with a volume default directory, as well as against the Go handler.
   Fix each difference, or log it in DEVIATIONS.md. (done 2026-12-07)
9. **BUILDDCLSHR.COM run on govax.** Build both images from the
   volume's sources, install them, and type with the result. Check that
   the images it builds match the committed ones. (done 2026-12-07)
10. **Documents.**
   - USERS-GUIDE.md: TYPE, the system volume's files, the `.DCL`
     grammar's `/image=` rule.
   - PLI-MANUAL.md: a section on TYPE and DCLSHR as an example
     program.
   - PLI-INTERNALS.md if a compiler change was needed.
   - VAX-VMS-INTERNALS.md: how DCL runs a verb's image, and the
     fallback.
   - CLAUDE.md's map (`internal/dclshr`).
   - DEVIATIONS.md, and PLAN.md's summary. (done 2026-12-07)

## Hands-on checks by the author

What the automated tests can't reach (listed at subtask 8). Each on a
govax with its system volume, the default directory on a volume:

1. **TYPE/PAGE at a real terminal.** `SET TERMINAL/PAGE=10`, then
   `TYPE/PAGE` of a file of 30 lines: 9 lines, `Press RETURN to
   continue`, and RETURN goes on to a new line (the terminal's echo of
   RETURN ends the prompt's line: the tests' terminal doesn't echo, so
   they can't see it). Any other reply, or Ctrl/Z, stops the file; with
   a wildcard, the next file starts on a new screen.
2. **TYPE/PAGE over SSH** (a session through govax's SSH listener):
   the same as 1, at an SSH session's terminal.
3. **Ctrl/Y during a long TYPE** (a big file, no /PAGE): DCL's prompt
   comes back, and `CONTINUE` goes on typing. Ctrl/O: note what it
   does; TYPE.EXE has no Ctrl/O handling of its own (Question 10's
   future work), so it should do what it does for any image's output.
4. **TYPE/CONFIRM in a batch job**: `SUBMIT` a procedure with `TYPE
   *.TXT/CONFIRM`. No question is asked and no file typed (DCLSHR takes
   the job for not interactive, as QUIT), and the log says nothing.
5. **TYPE.EXE deleted**: `DELETE SYS$SYSTEM:TYPE.EXE;*`, then `TYPE` a
   file: govax's own TYPE types it, nothing said. Restart govax: the
   file is back (a supplied file), and TYPE is TYPE.EXE again.
6. **BUILDDCLSHR.COM and MYTYPE** (subtask 9 runs the procedure in a
   test; this is the README's path by hand): copy
   `SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]*.*` to a directory of your
   own, change TYPE.PLI's heading (say, `'*** '` before the name),
   `@BUILDDCLSHR`, then `DEFINE MYTYPE_DIR` that directory, `SET
   COMMAND MYTYPE_DIR:MYTYPE`, and `MYTYPE *.TXT` shows the new
   heading while `TYPE *.TXT` doesn't.

## Out of scope

- Moving any other command (DIRECTORY, COPY, APPEND, DELETE, ...) to
  DCLSHR. This phase makes the library and its first caller.
- RMS host-file access for images (Question 2's option b), unless the
  review chooses it.
- Removing the Go TYPE. It stays as the fallback.
- TYPE's qualifiers govax has never had: `/OUTPUT`, `/CONTINUOUS`,
  `/PAGE=` keywords, `/SEARCH`, `/HEADER`, `/HIGHLIGHT`, `/EXACT`,
  `/TAIL`.
- Ctrl/C and Ctrl/O moving on to the next file (Question 10's
  recommendation).

## Where things stand

All ten subtasks done (2026-12-07). TYPE is `SYS$SYSTEM:TYPE.EXE` over
`SYS$SHARE:DCLSHR.EXE`, with the Go handler as the fallback and for
host files. *(Host files: resolved in Phase 156, TYPE.EXE types them.)*

Waiting on the author: the hands-on checks listed above (TYPE/PAGE at a
real terminal and over SSH, Ctrl/Y and Ctrl/O during a long TYPE,
/CONFIRM in a batch job, TYPE.EXE deleted and restored, and the
README's MYTYPE path by hand). Their results go in the log.

Unconfirmed against VMS, each a govax choice logged above:

- DCL$FILE_MESSAGE leaves out SS$_NOPRIV under RMS$_PRV (subtask 8):
  VMS's logs show no NOPRIV line, but not why.
- An image's indirect `$OPEN` of a relative file's entry is RMS$_ORG,
  as an indexed file's is (subtask 8).
- `/PAGE` is off under `/CONFIRM` (subtask 6).
- CONFQUAL and INVQUAVAL carry the inhibit bit in `$STATUS` (subtask 5).

Future work:

- Ctrl/C and Ctrl/O moving on to the next file (Question 10).
- RMS host-file access for images (Question 2's option b), which would
  let TYPE.EXE type host files itself. *(Resolved in Phase 156, another
  way: govax's HFSRTL, not RMS, gives the image host files.)*
- Other commands moved to DCLSHR (DIRECTORY, DELETE, SEARCH, ...).
- The Go handler's `TYPE NODEV:A.TXT` is a bare DEVNOTMOUNT where
  TYPE.EXE's is SEARCHFAIL with RMS$_DEV (subtask 9); left in the
  fallback.

## Progress log

- **2026-12-07.** Planned from the author's request: the starting point,
  proposed decisions D.1–D.9, questions 1–8, and subtasks 1–9.
- **2026-12-07.** The review: every recommendation taken ("The review").
- **2026-12-07.** Subtask 1, the survey. Six scratch PL/I programs
  showed that an image has what DCLSHR and TYPE need: the CLI$ routines,
  sticky defaults through NAM$L_RLF, XABDAT and XABPRO, `$PUTMSG` in
  TYPE's facility, SYS$INPUT's data lines and OPEN's files, a PL/I
  shareable image with a MACRO vector, and about 1 ms an image run. It
  found an RMS bug, `$OPEN` by NAM clearing WCC (D.11), and settled
  times through `$datetime` (D.10) and UICs in DCLSHR (D.12). Question 6
  needs no RMS work. Questions 9 and 10 are new; subtasks renumbered
  1–10.
- **2026-12-07.** Question 9 answered: `.LIS` is TYPE's default type in
  both paths (D.14).
- **2026-12-07.** Question 10 answered: Ctrl/C and Ctrl/O between files
  are future work. The author put every bug found in this phase in scope
  ("The survey's review").
- **2026-12-07.** Subtask 2, the image rule.
  - `dclshell`'s dispatcher runs an entry's image when
    `Interpreter.imageThere` finds it, and otherwise the Go handler, if
    one is bound. `imageThere` uses `runSystemImage`'s rules: SYS$SYSTEM
    with `MCR`'s defaults, a host path as a host file (with `.EXE` when
    it has no type), nothing with no SYS$SYSTEM, and govax's AUTHORIZE
    always there.
  - `dcl.Grammar.ImageConflicts` is gone, and `cmd/govax`'s
    `grammarFiles.unusable` no longer rejects a volume CONSOLE.DCL that
    gives a Go command an image.
  - Tests: `TestImageVerbOverHandler`. TYPE is given CLIQT's image; the
    image runs; with the image deleted, the Go TYPE types the file with
    nothing said; and CLIQT, with no handler, is ACTIMAGE and IMAGEFNF.
    `TestImageVerbOverHandlerNoSystemVolume` checks that the handler
    runs with no system volume. `TestRun_systemVolumeGrammar` now gives
    WRITE an image that isn't there, and expects no SYSGRAMMAR warning
    and WRITE run in Go. `TestImageEntries` lost its conflict check.
  - Docs: USERS-GUIDE.md's CONSOLE.DCL section and VAX-VMS-INTERNALS.md
    state the rule. Phase 142's Decision 10 and its log are marked
    "Changed in Phase 154".
  - `go test` of `dcl`, `dclshell`, `cmd/govax`, `sysvol`, and the
    console suite passes. golangci-lint finds nothing new in the files
    changed.
- **2026-12-07.** Subtask 3, `$OPEN` keeps NAM$L_WCC.
  - The RMS manual's tables of NAM outputs for `$OPEN` (RMS–52) and
    `$CREATE` (RMS–8) both leave WCC out, so both now keep it.
    `nam.go`'s `clearNAMOpenOutputs` clears the same fields as
    `clearNAMOutputs` but WCC, for `open.go`, `namfid.go`, and
    `create.go`; `$PARSE` still clears WCC.
  - `TestSearch_openKeepsWCC` runs search, open by NAM, close, search
    over K1.DAT and K2.DAT, in `[000000]` (WCC a position) and
    `[000000...]` (WCC a context). Before the fix the wildcard
    directory returned K1 for ever.
  - The entry is in DEVIATIONS-RESOLVED.md ("$OPEN and $CREATE cleared
    NAM$L_WCC"), resolved as it was recorded.
- **2026-12-07.** Subtask 4, the build.
  - `internal/dclshr`: `src/dclshr_vector.mar` (four entries:
    DCL$FILE_LIST, DCL$NEXT_FILE, DCL$END_FILE_LIST, DCL$FILE_MESSAGE),
    `src/dclfiles.pli` (the routines), `src/dclshr.inc` (the callers'
    ENTRY declarations, the SHR$ messages, the flags),
    `src/filelist.inc` (the context), `src/rmsblocks.inc` (FAB, NAM,
    RAB, XABDAT, XABPRO as BASED templates, members at `$FABDEF`'s
    offsets, byte lengths read and set with POSINT), `src/type.pli`,
    `dclshr.opt` (GSMATCH=LEQUAL,1,1), `type.opt` (`DCLSHR.EXE/SHAREABLE`),
    `builddclshr.com`, and the committed `dclshr.exe` and `type.exe`.
    `build` compiles or assembles each module the options name and links
    TYPE against the DCLSHR it has just made; `mkdclshr` is `go generate`.
    `TestCommittedImage` and `TestImageShape` (the vector's entries 8
    bytes apart, TYPE using DCLSHR and PLIGRTL).
  - The first routines are whole for what they do: the parameter's list
    through CLI$GET_VALUE, `$PARSE` with the default name and the last
    file found as the related file, `$SEARCH`, a process-permanent file
    (NAM$M_PPF) passed through unsearched, the wildcard and list flags,
    and SEARCHFAIL. TYPE.PLI types each file a record at a time with
    LIB$PUT_OUTPUT under the heading, says OPENIN and READERR, and exits
    with its last failure. The selection qualifiers are subtask 5's;
    carriage control, `/PAGE`, and `TYPE$DEFAULT_FILESPEC` subtask 6's.
  - `internal/builtinimage` has DCLSHR (prefix `DCL$`). No other `DCL$`
    name was in use.
  - `consoletest.System` (`NewSystem`, `Run`, `Quietly`, `WriteText`,
    `WriteFile`): a console on a fresh system volume, its grammar
    console.dcl edited by the test, so that a package other than
    `console` can run DCL commands and images. `internal/dclshr`'s
    `TestTypeImage` installs TYPE.EXE in SYS$SYSTEM (DCLSHR found built
    in) and types a file, a wildcard, a list with sticky defaults, and a
    name that finds nothing, before and after a file; `$STATUS` is
    `%X10951238`.
  - Compiler behavior met, none of it a bug: UNSPEC takes only a scalar
    (the 1983 manual's UNSPEC says so too), so a block is cleared through
    a BASED bit string of its size (`FAB_BITS`); a VARYING variable passed
    to a CHARACTER(*) parameter is DUMMYARG, and is passed in parentheses;
    a procedure can't receive a parameter by value (above).
  - With `SET DEFAULT SYS$SYSDEVICE:[TEST]`, `$SEARCH`'s resultant names
    the device `SYS$SYSDEVICE:`, as Go's TYPE, DIRECTORY, and F$SEARCH
    do.

- **2026-12-07.** Subtask 5, the selection qualifiers.
  - `src/dclselect.pli`, a module of DCLSHR (DCLSHR.OPT, BUILDDCLSHR.COM):
    DCL_READ_SELECTION, called by DCL$FILE_LIST, reads /EXCLUDE,
    /BY_OWNER, /SINCE, /BEFORE, the four date kinds, and /CONFIRM with
    CLI$PRESENT and CLI$GET_VALUE, in Go's order of checks: CONFQUAL,
    QUALMISS, INVQUAVAL, NOSUCHID. DCL_SELECTED, called by
    DCL$NEXT_FILE for each file found, matches /EXCLUDE's names (each
    split into directory components, name, type, and version, a relative
    directory taken from `$SETDDIR`'s default; the directory matched a
    component at a time, an ellipsis as a wildcard's "*"), then opens the
    file by name with a XABDAT and a XABPRO for its owner and dates, only
    when a qualifier needs them. A file that won't open is taken, so that
    TYPE's own open says why (govax's choice, unconfirmed). DCL_CONFIRMED
    asks through LIB$GET_COMMAND, answers as Go's `confirmReply`, and
    QUIT in a process that isn't interactive. DCL_SHOW_CONDITION shows a
    CLI message with `$PUTMSG`. An element whose files are all left out
    says nothing, as VMS's TYPE.
  - FILELIST.INC holds the selection (EXCLUDE(0:16), slot 0 the file
    being judged, split as /EXCLUDE's names are) and DCLSHR's own ENTRY
    declarations. At most 16 /EXCLUDE names and 16 directory components
    each are kept (govax's limit).
  - Times compare 16 bits at a time through POSINT, from bit 49 down: a
    bit string's bit 1 is the VAX's least significant.
  - Bugs fixed, in scope by the phase's rule:
    - The DUMMYARG question: a compiler bug. An ALIGNED bit-string
      member is now passed by reference (`sema/args.go`'s `byReference`;
      `sema/testdata/alignedmember.pli`; DEVIATIONS-RESOLVED.md).
    - `SYS$SETDDIR` wasn't implemented (NOTIMPL). `corevms/setddir.go`
      reads and sets the default directory, the manual's RMS$_DIR for a
      string that isn't a directory alone (`TestSetddir`).
    - A `$DATETIME` qualifier given without a value (TYPE/SINCE) took its
      default, TODAY, unconverted, which `$BINTIM` refuses. The parser
      converts a `$DATETIME` default as a typed value (`dcl`'s
      `defaultFor`; `TestDateTimeDefaultConverted`). CONSOLE.DCL's TYPE
      has `/SINCE` and `/BEFORE` as `$datetime` (D.10).
    - INVQUAVAL and INVALANS were govax-facility values; they are now
      the SHR-form values in CLI's facility (`vmsdef.CLIInvQuaVal`,
      `CLIInvalAns`), which TYPE.EXE signals too. CONFQUAL and INVQUAVAL
      carry the message's bit in `$STATUS`, as VMS's QUALMISS and
      NOSUCHID did (unconfirmed for these two).
  - TYPE.EXE exits with `%X10000001` when nothing failed (subtask 6's
    item, done here).
  - Tests (`internal/dclshr`): `TestTypeSelection` runs 37 commands on a
    system whose TYPE is TYPE.EXE and on one whose TYPE is the Go
    handler, the output and `$STATUS` the same on both, with nine results
    spelled out; `TestTypeConfirm` does the same for six sets of
    /CONFIRM answers.

- 2026-12-07 — Subtask 6: TYPE.EXE complete.
  - TYPE.PLI types each file as Go's TYPE does: the heading, then the
    records by the file's carriage control: an indexed file's records as
    lines; FORTRAN carriage control (`FTN`) as its first byte says, the
    `$` and `+` records leaving or joining a line; no carriage control,
    with fixed or variable records, as text whose line ends are in the
    data; and print control (`PRN`, VFC with a two-byte header) as its
    prefix and postfix bytes say (PRINT_RECORD and PRINT_CONTROL, a port
    of the Go handler's rules). A line is built (TYPEOUT.INC's OUTPUT) and
    written with LIB$PUT_OUTPUT when the carriage control ends it, at
    most 32767 characters (govax's limit). READERR when a read fails
    other than at the end of the file.
  - `/PAGE` pages by the terminal's page length, LIB$GETDVI's
    `DVI$_TT_PAGE` of SYS$OUTPUT less one line for the prompt, `Press
    RETURN to continue`, read with LIB$GET_COMMAND; anything typed but
    RETURN, or Ctrl/Z, stops the file. Not under /CONFIRM, which asks its
    own questions at the terminal (govax's choice, unconfirmed). A page
    length of 1 or less, or a failed LIB$GETDVI, turns paging off.
  - The default name is `.LIS`, or what `TYPE$DEFAULT_FILESPEC`
    translates to (SYS$TRNLNM in LNM$FILE_DEV) when it is defined (D.14).
    The Go handler gives `.LIS` alone: it doesn't read
    `TYPE$DEFAULT_FILESPEC` (govax's choice: the image is the command;
    the handler is its fallback). `rms.Session.DefaultTypeLocation` gives
    the type as RMS applies a default name, after the primary name is
    translated: `TYPE N:`, N a logical name for a file with a type, is
    that file (`TestLnm91DCLOracle`); one for a file with none gets
    `.LIS`. A host file gets it by `WithDefaultType`'s rules.
  - Bugs fixed, in scope by the phase's rule:
    - LIB$GETDVI was called with seven arguments and returned
      LIB$_WRONUMARG, as VMS 7.3's does; TYPE.PLI passes four.
    - Go's `TYPE A.` (an explicit empty type) typed `A.*`: Glob reads an
      empty type as a wildcard. `TypeHeaded` keeps only the matches whose
      empty parts were empty in the name (`emptyPartsExact`).
  - Tests (`internal/dclshr`, `type_test.go`): `TestTypeCarriageControl`
    (FTN, no carriage control, PRN, indexed, and VFC files, both systems
    the same and spelled out), `TestTypeDefaultType` (`A`, `A.TXT`, `A.`,
    `A;1`, and `TYPE$DEFAULT_FILESPEC` for the image), and `TestTypePage`.
    `rms`'s `TestDefaultTypeLocation`.

- 2026-12-07 — Subtask 7: TYPE.EXE on the system volume.
  - `sysvol` supplies `SYS$SYSTEM:TYPE.EXE`, `SYS$SHARE:DCLSHR.EXE`, and
    `[SYSHLP.EXAMPLES.DCLSHR]` (`sysvol.DCLSHRExamples`): every source
    in `internal/dclshr/src` (read from the embedded directory, so a new
    one is there without a change to `sysvol`), DCLSHR.OPT, TYPE.OPT,
    BUILDDCLSHR.COM, MYTYPE.CLD, and README.TXT. All are supplied files
    (Question 7): one deleted comes back at the next start.
  - MYTYPE.CLD is new: TYPE.EXE reads its command with the CLI$
    routines, so trying a changed TYPE needs a verb parsed by a
    definition, not a foreign command. It defines MYTYPE with TYPE's
    parameter (labeled SPEC) and qualifiers, its image
    `MYTYPE_DIR:TYPE`. README.TXT says how to build in a directory of
    one's own, try it with SET COMMAND, install it, and go back.
  - CONSOLE.DCL's `verb type/image=SYS$SYSTEM:TYPE.EXE` (D.7).
  - The host-file rule (Question 2, option a): a grammar qualifier's new
    switch `/handler` (`dcl.Qualifier.Handler`) marks one only the Go
    handler carries out, and `dcl.Result.NeedsHandler` reports a command
    that needs its handler: a `/handler` qualifier given and not negated
    (at the verb, after the parameter, or after one list element), or a
    `$file` parameter's value that the caller's rule says is a host file.
    `dclshell`'s rule is `rms.Session.Side` (a host path, or any name with
    the default directory on the host); a name on a device not mounted
    isn't a host file, and goes to the image, which says what is wrong.
    The dispatcher runs the image only when it is there and the command
    doesn't need the handler. TYPE's `/HOST` is `/handler`.
  - USERS-GUIDE.md's CONSOLE.DCL section: TYPE's `/image=` as the
    example of a command govax provides with an image, and `/handler`.
  - Tests: `dcl`'s `TestNeedsHandler`; `dclshr`'s `TestTypeHandlerCases`
    (a host path, quoted, with and without `/HOST`, typed by the handler;
    `SYS$SHARE:DCLSHR.EXE` deleted, TYPE.EXE still runs on the built-in
    copy; TYPE.EXE deleted, the handler, told apart by
    `TYPE$DEFAULT_FILESPEC`, which only the image reads);
    `TestMyTypeVerb` (README.TXT's MYTYPE, by SET COMMAND from the
    examples directory, types as TYPE does). The comparison tests'
    handler systems are systems with TYPE.EXE deleted; console's
    `TestImageVerbOverHandler` replaces the new `/image=` line.
  - The full suite passes with TYPE.EXE bound: most console tests type
    host files or run with no system volume, so they stay on the
    handler; subtask 8 runs the oracles against the image.

- 2026-12-07 — Subtask 8: fidelity.
  - With TYPE.EXE bound, TYPE runs it only where there is a SYS$SYSTEM:
    a traced run of the console suite had 4 of 738 TYPE commands reach
    the image; the rest had no system volume, or a host file. So the
    oracles were run again with TYPE.EXE installed: `console`'s
    `InstallTypeImage` (typeimage_test.go), on when `GOVAX_TYPE_IMAGE`
    is set, mounts a volume of its own on DUA7 with `[SYSEXE]TYPE.EXE`
    (world RE) and defines SYS$SYSTEM to it. It is called by
    `scheduledConsole`, which most probe oracles use, by prot93's
    console, and by dcl50's F oracle (which runs STARTUP.COM first, an
    image needing memory). `GOVAX_TYPE_IMAGE=1 go test ./internal/console`
    then took 537 TYPE commands through TYPE.EXE.
  - `TestTypeImageOracles` reruns sel139, bat98, idx88's C (CONVERT)
    and D (DCL) rounds, dcl50's F, and prot93's utilities with it, each
    in a child process, in the ordinary suite. The same oracles without
    it hold the Go handler.
  - Differences found and fixed:
    - A file TYPE.EXE couldn't open had its heading first; VMS's has
      none (sel139's U06). The heading now follows the open.
    - `-SYSTEM-F-NOPRIV` under `-RMS-E-PRV`: govax's RMS gives a
      protection refusal SS$_NOPRIV in the STV (`failureSTV`), which
      DCL$FILE_MESSAGE passed to `$PUTMSG`. VMS's commands show
      `-RMS-E-PRV` alone (sel139, prot93: every OPENIN and SEARCHFAIL
      with PRV in the logs). DCL$FILE_MESSAGE leaves out an STV of
      SS$_NOPRIV under RMS$_PRV, as adding nothing (govax's rule; why
      VMS's TYPE doesn't show it is unconfirmed).
    - TYPE of a file DCL's OPEN holds (dcl50's F2): RMS's `$GET` gave an
      indirect accessor a VFC record's fixed control as data. RMS bug,
      fixed (DEVIATIONS-RESOLVED.md).
    - TYPE of an indexed file DCL's OPEN holds (idx88's D11): VMS's is
      OPENIN with RMS$_ORG, named `F:.;`. RMS's indirect `$OPEN` of an
      indexed (or relative, unconfirmed) file's entry is now RMS$_ORG;
      DCL$NEXT_FILE names a process-permanent file by `$PARSE`'s
      expanded string (`F:.;`). RMS bug, fixed (DEVIATIONS-RESOLVED.md).
  - Not run with the image: the oracles whose TYPE lines type host
    files or run with no system volume (most of dcl50's, the FORTRAN
    and PL/I corpora's), which stay on the handler by D.1 and
    Question 2. *(Host files: resolved in Phase 156, whose subtask 6
    runs probe50i's and probe50v's oracles with TYPE.EXE too.)* Nothing for DEVIATIONS.md: every difference found was
    fixed.
  - Tests: `dclshr`'s `TestTypeOpenFile` (TYPE IN of a VFC file after a
    READ; TYPE K of an indexed one); `TestRecall_subprocess` skips
    under `GOVAX_TYPE_IMAGE` (the installation's commands are in its
    recall buffer).

- 2026-12-07 — Subtask 9: BUILDDCLSHR.COM run on govax.
  - `dclshr`'s `TestBuildProcedure` runs `@SYS$SYSROOT:[SYSHLP.EXAMPLES.
    DCLSHR]BUILDDCLSHR INSTALL` on a system: it prints `DCLSHR.EXE and
    TYPE.EXE built`, leaves both images in the directory and no objects,
    makes `SYS$SHARE:DCLSHR.EXE;2` and `SYS$SYSTEM:TYPE.EXE;2`, and TYPE
    then runs them. The images it built are compared with the committed
    ones section by section (`vmsimage`: each image section's address,
    size, type, and global name, and the bytes of each the file holds);
    the headers differ only in the link time and the tools' names, which
    the committed images fix.
  - Found and fixed: TYPE.EXE linked on govax listed its shareable
    images PLIGRTL, MTHRTL; the committed one MTHRTL, PLIGRTL, and so
    its fixup cells, and the code that refers to them, differed. The
    generator (`internal/dclshr/build`) passed DCLSHR as a symbol source
    but not TYPE.OPT's cluster for it, which LINK names
    (`OptionsFile.NameImage`) and passes; DCLSHR's cluster then came
    from its references, and the images it uses were placed otherwise.
    It now passes the options file's clusters, as LINK does, and the
    committed TYPE.EXE is regenerated. DCLSHR.EXE was already the same.
  - Seen, not changed: `TYPE NODEV:A.TXT` (no such device) is TYPE.EXE's
    SEARCHFAIL with `-RMS-F-DEV` and `-SYSTEM-W-NOSUCHDEV`, the Go
    handler's a bare `%SYSTEM-F-DEVNOTMOUNT`. TYPE.EXE's is RMS's and,
    by the pattern of VMS's other SEARCHFAILs, VMS's (unconfirmed); the
    handler is now the fallback, and the difference is left there.

- 2026-12-07 — Subtask 10: documents.
  - USERS-GUIDE.md: TYPE (`.LIS` and `TYPE$DEFAULT_FILESPEC`, `/PAGE`'s
    page length, TYPE of an OPEN file, TYPE.EXE and when the built-in
    TYPE runs instead), the system volume's table (TYPE.EXE,
    DCLSHR.EXE, the examples directory), the rebuild table, a new
    "Changing TYPE" section (build, MYTYPE, INSTALL, going back), and
    CONSOLE.DCL's `/image=` and `/handler` (subtask 7).
  - HELP TYPE: the default type, TYPE of an OPEN file, TYPE.EXE and the
    fallback, `/PAGE`'s page length; HELPLIB.HLB regenerated.
  - PLI-MANUAL.md 12.7, TYPE and DCLSHR as an example program: the
    interface, the files and what each illustrates.
  - PLI-INTERNALS.md 9.3: the ALIGNED bit-string member passed by
    reference.
  - VAX-VMS-INTERNALS.md: TYPE as a native command, `/handler` and the
    host-file rule, DCLSHR; RMS's indirect access to DCL's open files;
    the system volume's table.
  - CLAUDE.md's map (`internal/dclshr`, `consoletest.System`,
    `GOVAX_TYPE_IMAGE`, the generated images, the phase list) and
    PLAN.md's index row and summary.
  - DEVIATIONS.md: nothing open; the fidelity bugs found are in
    DEVIATIONS-RESOLVED.md.
