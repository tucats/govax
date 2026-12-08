# Phase 154 — TYPE as a native program

**Status:** planned 2026-12-07; the plan reviewed by the author the same
day ("The review"): every recommendation taken.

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
   images is future work.
3. `DCL$FILE_LIST` takes the caller's facility number.
4. The image is DCLSHR.EXE, in `SYS$SHARE`; the sources are in
   `[SYSHLP.EXAMPLES.DCLSHR]`.
5. `/PAGE` uses the terminal device's page length.
6. SYS$INPUT's data lines and OPEN's files: fixed in RMS if small,
   otherwise the handler, logged.
7. TYPE.EXE stays a supplied file.
8. `DCLSHR.INC` in the examples directory only.

## Subtasks (as now seen)

1. **Survey.** Read the DCL Dictionary's TYPE and the file selection
   qualifiers, and the LIB$, CLI$, and RMS pages the routines use. Check
   what an image can do today, each item with a small PL/I test:
   - the CLI$ routines on a `/list` parameter and on qualifiers with
     defaults (`/SINCE` alone is TODAY);
   - `$PARSE` with a related name, for sticky defaults;
   - XABDAT's four dates and XABPRO's owner;
   - `LIB$CONVERT_DATE_STRING` with TODAY, YESTERDAY, and combination
     times;
   - `$ASCTOID` for `/BY_OWNER=name`;
   - `STR$MATCH_WILD` for `/EXCLUDE`;
   - `$PUTMSG` of facility 149's SHR$ messages;
   - `SYS$INPUT` data lines and OPEN's files;
   - `$GETDVI`'s page length;
   - a PL/I shareable image with a MACRO transfer vector.

   List every test and oracle that types a file, and measure image
   activation's cost per TYPE. Rewrite the decisions and subtasks.
2. **The image rule** (D.1). Change `internal/dcl` and `dclshell`'s
   dispatcher, remove `ImageConflicts` from `grammarFiles`, and add
   tests: an image found, an image missing with a handler, an image
   missing without one, and no system volume. Update Phase 142's
   Decision 10.
3. **The build** (D.2–D.4): `internal/dclshr`'s skeleton, the vector,
   `DCLSHR.INC`, a first routine, the build package, `go generate`,
   `TestCommittedImage`, and the `builtinimage` entry.
4. **`DCL$FILE_LIST`** and the routines with it (D.5). Each qualifier
   and each message is tested through a small PL/I driver in
   `internal/dclshr`'s tests, not the console suite.
5. **TYPE.EXE** (D.6): typing, headings, `/PAGE`, TYPE's messages, and
   its exit status.
6. **On the system volume** (D.7, D.8): `sysvol`'s entries (images,
   sources, BUILDDCLSHR.COM, README.TXT), CONSOLE.DCL's `/image=`, the
   handling of Question 2, and a test that a deleted TYPE.EXE falls back
   to Go.
7. **Fidelity.** Run TYPE's oracles (dcl50, sel139, bat98, prot93, and
   any others subtask 1 lists) against TYPE.EXE as well as the Go
   handler, and run the console suite with a system volume. Fix each
   difference, or log it in DEVIATIONS.md.
8. **BUILDDCLSHR.COM run on govax.** Build both images from the
   volume's sources, install them, and type with the result. Check that
   the images it builds match the committed ones.
9. **Documents.**
   - USERS-GUIDE.md: TYPE, the system volume's files, the `.DCL`
     grammar's `/image=` rule.
   - PLI-MANUAL.md: a section on TYPE and DCLSHR as an example
     program.
   - PLI-INTERNALS.md if a compiler change was needed.
   - VAX-VMS-INTERNALS.md: how DCL runs a verb's image, and the
     fallback.
   - CLAUDE.md's map (`internal/dclshr`).
   - DEVIATIONS.md, and PLAN.md's summary.

## Hands-on checks by the author

To be listed at subtask 7. They will likely cover the following: TYPE and
TYPE/PAGE at a real terminal, single-user and over SSH; Ctrl/Y and
Ctrl/O during a long TYPE; deleting `SYS$SYSTEM:TYPE.EXE` and typing a
file; and running BUILDDCLSHR.COM, changing TYPE.PLI, and installing the
result.

## Out of scope

- Moving any other command (DIRECTORY, COPY, APPEND, DELETE, ...) to
  DCLSHR. This phase makes the library and its first caller.
- RMS host-file access for images (Question 2's option b), unless the
  review chooses it.
- Removing the Go TYPE. It stays as the fallback.

## Where things stand

Planned and reviewed; the survey (subtask 1) next.

## Progress log

- **2026-12-07.** Planned from the author's request: the starting point,
  proposed decisions D.1–D.9, questions 1–8, and subtasks 1–9.
- **2026-12-07.** The review: every recommendation taken ("The review").
