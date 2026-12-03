# Phase 139 — The file selection qualifiers

**Status:** planned 2026-12-03 at the author's request; the survey (Part A)
reviewed by the author the same day, who took SEARCH and SET DIRECTORY
(and so APPEND) as later subtasks and `/CONFIRM` into the selection.

## Goal

The DCL commands that take a list of files choose among them with the same
qualifiers: `/BACKUP`, `/BEFORE`, `/BY_OWNER`, `/CREATED`, `/EXCLUDE`,
`/EXPIRED`, `/MODIFIED`, and `/SINCE`. govax gives every command of
its own that VMS gives them to the whole set, through one selection that
each command's wildcard search consults, so that `DIRECTORY/SINCE=YESTERDAY`,
`DELETE *.LIS;*/BEFORE=TODAY`, and `PURGE/EXCLUDE=*.COM` behave alike.

## Part A — The survey

### A.1 What the DCL Dictionary says

Every command entry of the OpenVMS 7.3-1 DCL Dictionary was read for the
eight qualifiers (and `/CONFIRM`, which travels with them). Fourteen file
commands take the set:

| Command | The set | `/CONFIRM` | In govax |
|---|---|---|---|
| APPEND | all eight | yes | **no** |
| COPY | all eight | yes | yes |
| DELETE | all eight | yes | yes |
| DIRECTORY | all eight | no | yes |
| PRINT | all eight | yes | **no** (see Decision 11) |
| PURGE | all eight | yes | yes |
| RENAME | all eight | yes | yes |
| SEARCH | all eight | yes | **no** |
| SET DIRECTORY | all eight | yes | **no** |
| SET FILE | all but `/EXPIRED` | yes | yes |
| SET SECURITY | all eight | yes | yes (`/EXCLUDE`, `/BY_OWNER`) |
| SHOW SECURITY | all eight | no | yes |
| SUBMIT | all eight | yes | yes |
| TYPE | all eight | yes | yes |

(EXCHANGE/NETWORK also has them; govax has no EXCHANGE. MOUNT's
`/CONFIRM`, SET AUDIT's `/EXCLUDE`, and SHOW LICENSE's `/BEFORE` are other
qualifiers of the same names.) BACKUP's are in the System Management
Utilities Reference Manual, and govax has had them since Phase 69.

The rules, the same in every entry:

- **`/BEFORE[=time]`, `/SINCE[=time]`.** Files dated before, or on or
  after, the time: an absolute time, a combination of absolute and
  delta, or `BOOT`, `LOGIN`, `TODAY` (the default when no value is
  given), `TOMORROW`, `YESTERDAY`.
- **`/BACKUP`, `/CREATED`, `/EXPIRED`, `/MODIFIED`.** Which of a file's
  dates `/BEFORE` and `/SINCE` test; one of the four, which are
  incompatible with each other. With none, **`/CREATED`** — for every
  DCL command. (BACKUP's own default is `/MODIFIED`, its manual's.)
- **`/BY_OWNER[=uic]`.** Files whose owner is the UIC; with no value,
  the process's own.
- **`/EXCLUDE=(filespec[,...])`.** Files left out: a directory may be
  given but not a device; `*` and `%` allowed; "you cannot use relative
  version numbers to exclude a specific version".

### A.2 What govax has

- **BACKUP** (`dclcmd/backupsave.go`, `saveFilter`): all eight on a
  save's input, its own `/MODIFIED` default, `/BACKUP`'s rule that
  `/BEFORE` takes a file never backed up and `/SINCE` never does. Its
  `/EXCLUDE` patterns (`backupselect.go`, `backupPattern`) match a
  directory, `[*...]` when none is given, as VMS V7.1's BACKUP did
  (`testdata/backup69`).
- **SET SECURITY** (`dclcmd/security.go`, `securityChange.selected`):
  `/EXCLUDE`, by name, type, and version only (its directory ignored),
  and `/BY_OWNER`.
- **Everything else**: none of them. The grammar (`console.dcl`) refuses
  them as unknown qualifiers.
- **Times.** `Context.ParseTime` (`dclshell.ParseTime`) reads absolute
  and combination times and `TODAY`, `TOMORROW`, `YESTERDAY`; not
  `BOOT` or `LOGIN`.
- **Where the files are found.** Each command's walk is in `internal/rms`
  (`Session.Directory`, `Delete`, `Purge`, `Copy`, `Rename`, `Type`,
  `SecurityObjects`, SUBMIT's job files, SET FILE's
  `fileattr.go`), and every one gets its matches from
  `Session.globChecked`, which returns `filespec.Match` (FID, directory,
  name, type, version). The dates and owner are in the file's header
  (`Ident()`: `CreationDate`, `RevisionDate`, `ExpirationDate`,
  `BackupDate`; `Owner`), as `rms/save.go` reads them for BACKUP.

## Decisions

1. **One selection, in RMS.** `rms.FileSelection` (`rms/selection.go`):
   the exclusions, the owner pattern, `Since`/`Before` (VMS times, 0 when
   not given), and the date kind. `Session.selectMatches(vol, matches,
   sel)` keeps the matches it selects, reading each header only when a
   date or owner is tested. Each command's options carry a
   `FileSelection` (the zero value selects everything), and each walk
   passes its `globChecked` matches through it. This is the one place the
   rules live, as VMS's utilities share theirs.
2. **One binding above it.** `dclcmd.SelectionQualifiers` (the
   qualifiers' text as given) and `Context.FileSelection`, which parses
   the times and the UIC and returns the `rms.FileSelection` or the
   condition (`CLI-E-IVATIME`, the UIC's). The console reads the eight
   qualifiers once, `selectionQualifiers(scope, defaultDate)`, from a
   verb's own qualifiers (`verbScope`) or a parameter's (`paramScope`,
   BACKUP's input), with two date kinds refused as BACKUP's were
   (`CLI-F-BADQUALIFIERCOMBO`; VMS's message unconfirmed).
3. **BACKUP and SET SECURITY move onto it.** BACKUP keeps its
   `/MODIFIED` default (the date kind is the caller's) and its
   save-set `/SELECT`, which matches names in a save set, not on a
   volume; the `/EXCLUDE` pattern code (`backupPattern`) moves to
   `rms` and serves both. SET SECURITY's directory-blind `/EXCLUDE`
   becomes the common one, and so now honors a directory
   (`/EXCLUDE=[A]*.*`); a bad `/BY_OWNER` UIC is still SET's own syntax
   message.
4. **`/EXCLUDE` with no directory** matches the name in any directory
   the search reaches, as BACKUP's does (`DIRECTORY [...]/EXCLUDE=*.LIS`
   leaves out every `.LIS`). Unconfirmed for the DCL commands: the
   probe (subtask 9) checks it.
5. **The grammar** repeats the eight qualifiers in each verb (the
   grammar has no shared qualifier groups); `/BEFORE` and `/SINCE` get
   `/default=TODAY`, `/BY_OWNER` `/default=""` as BACKUP's.
6. **`BOOT` and `LOGIN`** join `ParseTime`: the system's boot time and
   the process's login time, which `F$GETJPI` already reports.
7. **Host files** (`/HOST`, TYPE and COPY): a host file's one date, its
   modification time, stands for all four kinds, and its owner is the
   process's UIC. A govax choice.
8. **Nothing selected** reports as each command reports finding no file
   (DIRECTORY's `NOFILES`, DELETE's and PURGE's `SEARCHFAIL`, ...) until
   the probe says otherwise.

9. **APPEND, SEARCH, and SET DIRECTORY** (the author, 2026-12-03:
   SEARCH and SET DIRECTORY come next, so later subtasks of this phase;
   APPEND with them, on COPY's code). Each is a command of its own, with
   the set from its first commit.
10. **`/CONFIRM`** (the author, 2026-12-03: yes) is part of the common
    selection: a callback the console supplies, asked per file after the
    other qualifiers have selected it ("DELETE file? [N]:"), on the
    twelve commands that take it (eleven: PRINT is out, Decision 11).
11. **PRINT is not in this phase** (the author, 2026-12-03). govax's
    PRINT is the console's expression printer (ECHO's alias), not VMS's
    PRINT, which queues files to a print queue; govax has no print
    queues. Its selection waits for a VMS PRINT, if one comes.

## Subtasks

1. **The survey and plan** (done 2026-12-03).
2. **The common selection** (done 2026-12-03). `rms.FileSelection`,
   `selectMatches`, the
   pattern code moved from `backupselect.go`; `dclcmd`'s
   `SelectionQualifiers` and `FileSelection`; the console's
   `selectionQualifiers`; `BOOT` and `LOGIN` in `ParseTime`. BACKUP's
   `saveFilter` and SET SECURITY's `selected` rebuilt on it, their tests'
   cases unchanged. Unit tests in `rms` and `dclcmd`.
3. **DIRECTORY, TYPE, and SHOW SECURITY** (the commands that only read):
   the grammar, the bindings, the walks (done 2026-12-03).
4. **DELETE and PURGE.** PURGE's order of selecting and keeping versions
   (does `/KEEP=2/BEFORE=TODAY` count the versions the selection left
   out?) taken as selection first, unconfirmed until the probe (done
   2026-12-03).
5. **COPY and RENAME** (the selection is the input's) (done 2026-12-03).
6. **SET FILE and the rest of SET SECURITY** (done 2026-12-03).
7. **SUBMIT** (PRINT out, Decision 11) (done 2026-12-03).
8. **`/CONFIRM`** (done 2026-12-03).
9. **The VMS probe**, `testdata/sel139`, run on the simh VAX: a
   directory of files with set dates (SET FILE/EXPIRATION_DATE, BACKUP's
   record of a backup) and two owners, each command with each qualifier;
   the messages when nothing is selected; `/EXCLUDE` without a directory
   under `[...]`; `/BACKUP` and `/EXPIRED` on a file with no such date;
   the conflict's message; PURGE's order; a date or owner test on a file
   whose attributes the process may not read (govax reads them: the
   search reached the file through checked directories, and
   `selectMatches` is in `TestNoUncheckedAccess`'s list). Its log replayed by an oracle
   test.
10. **SEARCH**, 11. **SET DIRECTORY**, 12. **APPEND**.
13. **The docs and the close-out.** MANUAL.md (a section on the
    selection, each command's qualifiers), the HELP library's entries,
    PLAN.md's summary.

## Progress log

- **2026-12-03:** Subtask 1. The DCL Dictionary surveyed (A.1), govax's
  BACKUP, SET SECURITY, and RMS walks read (A.2), the decisions and
  questions written for the author's review.

- **2026-12-03:** The author's review: SEARCH and SET DIRECTORY (and
  APPEND) as subtasks 10–12, `/CONFIRM` as subtask 8 (Decisions 9, 10).
- **2026-12-03:** Subtask 2. `rms/selection.go`: `DateKind`,
  `FileSelection` (`Selects`, `Excludes`, `Empty`), `SelectFile`,
  `selectMatches` (a header read only for an owner or a date),
  `OwnerPattern`, and `NamePattern` with `SplitDirectory`,
  `DirectoryComponents`, and `Ellipsis`, moved from
  `dclcmd/backupselect.go` (which keeps the save set's names and
  `/SELECT`'s carried directories); `SecurityObject.SelectFile`.
  `dclcmd/selection.go`: `SelectionQualifiers`, `Context.FileSelection`,
  `parseUICPattern` (moved from `backupsave.go`, now an
  `rms.OwnerPattern`). BACKUP's `BackupCommand` lost `Exclude`, `Since`,
  `Before`, `DateKind`, and `InputOwner` for `Selection`, and
  `BackupDateKind` for `rms.DateKind`; `saveFilter` is a
  `FileSelection` (a directory still never excluded). SET SECURITY's
  `SecurityOptions` has `Selection` in place of `Exclude` and `ByOwner`,
  and `selected` is `Selects`. `console/selection.go`:
  `qualifierScope`, `selectionQualifiers`; BACKUP's and SET SECURITY's
  bindings use it (`securityOptions` now returns an error). `ParseTime`
  reads BOOT and LOGIN, alone or with a delta (`sessionTime`), not
  F$CVTIME. Tests: `TestNamePattern`, `TestFileSelectionSelects`,
  `TestSelectMatches` (rms, on a volume with owners and dates set);
  `TestFileSelection` (dclcmd); `TestParseTimeSessionWords`,
  `TestSelectionQualifiersDates` (console); `TestSaveFilter` and
  `TestBackupCommandParse` moved to the new names, their cases
  unchanged.

- **2026-12-03:** Subtask 3. The grammar: DIRECTORY, TYPE, and SHOW
  SECURITY take the eight qualifiers, each `/NONEGATABLE` (the
  Dictionary gives no NO forms), `/SINCE` and `/BEFORE` defaulting to
  TODAY and `/BY_OWNER` to the process's UIC (Decision 5). The walks:
  `DirectoryOptions.Selection`, applied in `Session.Directory` after the
  null-type rule and before `/VERSIONS` (so `/VERSIONS=n` counts the
  versions selected; unconfirmed, for the probe); `Session.TypeSelected`
  (`Type` its zero selection), nothing selected its `NotFoundError`;
  `HostSelectFile`, a host file's one date and the process's UIC
  (Decision 7), which TYPE/HOST tests before reading. The commands:
  `DirectoryTo` and `TypeSelected` (dclcmd; `Type` keeps its signature
  for its many callers) and `ShowSecurity` take the
  `SelectionQualifiers` and read them first, so a bad time or UIC ends
  the command before a file is looked at. Nothing selected is each
  command's nothing found (Decision 8): DIRECTORY's NOFILES, TYPE's
  SEARCHFAIL over RMS$_FNF, SHOW's OPENIN over RMS$_FNF. SHOW ACL, which
  the Dictionary doesn't give the set, has none. Tests:
  `TestDirectorySelection`, `TestTypeSelected`, `TestHostSelectFile`
  (rms, the subtask 2 fixture now `newSelectionTestSession`);
  `TestSelectionReadingCommands` (console, each command through the
  grammar: `/EXCLUDE`, `/BY_OWNER`, `/SINCE` and `/BEFORE` with no
  value, a bad time, two date kinds, nothing selected). HELP: the
  eight qualifiers in DIRECTORY's, TYPE's, and SHOW SECURITY's entries
  (`TestEveryQualifierHasHelp` asks for them now, not at subtask 13), a
  line on the selection in DIRECTORY's and TYPE's descriptions, and
  TYPE's parameter's stale "a wildcard must match one file only"
  corrected (it types every file since Phase 98).

- **2026-12-03:** Subtask 4. The grammar: DELETE and PURGE take the
  eight qualifiers as DIRECTORY's (DELETE/QUEUE's and /ENTRY's syntaxes
  don't). The walks: `Session.DeleteSelected` (`Delete` its zero
  selection) and `DeleteList`'s new `sel`, which chooses among every
  element's files, applied in `deleteOnVolume` after the version rule and
  before the access checks, nothing selected its `NotFoundError`;
  `Session.PurgeSelected` (`Purge` its zero selection), applied in
  `purgeOnVolume` before the versions are counted, so `/KEEP` counts the
  versions selected and a version left out is neither deleted nor
  counted (selection first, unconfirmed). The commands: `DeleteSelected`
  and `PurgeSelected` (dclcmd; `Delete` and `Purge` keep their
  signatures for their tests), each reading the `SelectionQualifiers`
  first. Nothing selected: DELETE's SEARCHFAIL over RMS$_FNF, PURGE's
  nothing purged (NOFILPURG with `/LOG`), as for nothing found. Tests:
  `TestDeleteSelected`, `TestPurgeSelected` (rms; four versions with
  their own creation dates, `/BEFORE` purging two of the three
  selected); `TestSelectionDeletingCommands` (console, through the
  grammar). HELP: the eight qualifiers in DELETE's and PURGE's entries,
  a line on the selection in DELETE's description, and a Description
  for PURGE saying how `/KEEP` counts.

- **2026-12-03:** Subtask 5. The grammar: COPY and RENAME take the
  eight qualifiers as verb qualifiers (VMS also allows them after an
  input file; govax's grammar reads a verb qualifier anywhere on the
  line). The walks: `CopyOptions.Selection`, applied to the input's
  matches in `copyVolumeToVolume` and `copyToHost` before the
  one-file-or-a-directory rule (so `COPY *.* X.TXT/EXCLUDE=...` leaving
  one file is a copy of one file), nothing selected their
  `NotFoundError`; a host input (`copyFromHost`) tested by
  `Session.hostSelected` (`HostSelectFile`, the session's UIC), one not
  selected a host file not found (a name found only through the host
  fallback has no host date and isn't tested). `RenameOptions.Selection`,
  applied in `searchRenameElement`, an input with none selected RMS$_FNF
  (a non-wildcard input then tries the search list's next element, as
  for a file not there). The commands: `CopySelected` and
  `RenameSelected` (dclcmd; `Copy` and `Rename` keep their signatures
  for their many tests). Nothing selected: COPY's and RENAME's
  SEARCHFAIL, as for nothing found. Tests: `TestCopySelected` (each
  direction), `TestRenameSelected` (rms); `TestSelectionCopyRename`
  (console); `TestLoadEvaxGrammar_copy` lists the new qualifiers. HELP:
  the eight qualifiers and a line on the selection in COPY's and
  RENAME's entries.

- **2026-12-03:** Subtask 6. The grammar: SET FILE takes seven of the
  qualifiers, all but `/EXPIRED` (A.1), and SET SECURITY the six it
  lacked (`/SINCE`, `/BEFORE`, the four date kinds), its `/BY_OWNER` now
  defaulting to the process's UIC as the others' (Decision 5). The walk
  needed nothing new: SET FILE was already SET SECURITY's code, whose
  `securityOptions` reads the selection for both, and
  `SecurityObject.SelectFile` already carried the header's dates.
  Nothing selected: a specification whose files the selection all leaves
  out is now SET's OPENOUT over RMS$_FNF, as one with none found
  (Decision 8; before, it was silent), unconfirmed for the probe. SET
  ACL, which the Dictionary doesn't give the set, has none. Tests:
  `TestSelectionSetCommands` (console, through the grammar: `/EXCLUDE`,
  `/BY_OWNER` with and without a UIC, `/SINCE` and `/BEFORE` on
  `/MODIFIED` and `/CREATED`, nothing selected, SET FILE/EXPIRED
  refused, a bad time, two date kinds). HELP: the qualifiers and a line
  on the selection in SET FILE's and SET SECURITY's entries; SET
  SECURITY/CLASS=QUEUE's note says the selection is for files.

- **2026-12-03:** Subtask 7. The author took PRINT out of the phase
  (Decision 11): govax's PRINT is the console's, not VMS's. SUBMIT: the
  grammar takes the eight qualifiers as DIRECTORY's. The walk:
  `Session.JobFilesSelected` (`JobFiles` its zero selection) applies the
  selection to each element's matches before the null-name rule and the
  read check, so a file left out is never checked for read access;
  `corevms.JobRequest.Selection` carries it to `jobFiles`. The command:
  `SubmitOptions.Selection`, read first in `Submit`, so a bad time or UIC
  ends the command before a file is looked at; the console's
  `submitOptions` now returns an error (two date kinds). Nothing
  selected: SUBMIT's OPENIN over RMS$_FNF and no job, as for nothing
  found (Decision 8). Tests: `TestJobFilesSelected` (rms; `/SINCE` on
  the creation and the revision date, `/EXCLUDE`, nothing selected);
  `TestSelectionSubmit` (console, a held job's files in the queue
  database: `/EXCLUDE`, `/BY_OWNER` with and without a UIC, `/SINCE` and
  `/BEFORE`, nothing selected, a bad time, two date kinds). HELP: the
  eight qualifiers and a line on the selection in SUBMIT's entry.

- **2026-12-03:** Subtask 8. The author's VMS 7.3 sessions settled
  three of `/CONFIRM`'s rules: the question is the verb, the file, and
  the default, `DELETE SYS$SYSROOT:[SYSMGR]ZAP.COM;1 ? [N]: ` (not the
  Dictionary's older example, `file, delete? [N]:`); it is asked at the
  terminal in a command procedure too; and in a batch job, with no
  terminal, nothing is taken and nothing said. The rest is the
  Dictionary's: YES, TRUE, 1; NO, FALSE, 0, RETURN; ALL; QUIT and
  Ctrl/Z; abbreviations; a bad answer an error and the question again.
  `rms.Confirmer` (`selection.go`), `FileSelection.Confirm`: `Confirm`
  asks one file's question (a nil Confirmer takes every file), ALL and
  QUIT hold for the rest of the command, `Quit` stops a list of
  specifications (DELETE's, RENAME's inputs, SUBMIT's, SET's), and
  `Acted` reports each file as the command acts on it, so a `/LOG` line
  or TYPE's text comes before the next question. Each walk asks just
  before it acts, after the selection and before the access checks (a
  file passed over is never refused): `deleteOnVolume`,
  `purgeOnVolume` (the versions `/KEEP` would delete), `TypeSelected`,
  the three COPY directions, `renameOne`, `JobFilesSelected` (every
  file passed over: no job and no message, `corevms.ErrNoFileConfirmed`),
  and SET's loop in `dclcmd/security.go`. `dclcmd/confirm.go`: the
  answers (`confirmReply`) and `Context.confirmer`, which asks through
  the new `Context.AskConfirm` (`Interpreter.ConfirmPrompter`: the
  terminal, as INQUIRE reads it, nil in a batch job or with no input,
  which answers QUIT). The commands set `Acted` to show their lines:
  DELETE's FILDEL, PURGE's FILPURG, COPY's, RENAME's, TYPE's text (not
  paged with `/CONFIRM`). The grammar: `/CONFIRM` on DELETE, PURGE,
  TYPE, COPY, RENAME, SUBMIT, SET FILE, and SET SECURITY. Unconfirmed,
  for the probe: the other commands' questions (`PURGE file`, `TYPE
  file`, `SUBMIT file`, `SET FILE file`, `SET SECURITY file`, `COPY in to
  out`, `RENAME in to out`, the output's version not yet known), the
  bad answer's message (`%CLI-W-INVRSP, invalid response`), and SUBMIT
  with every file passed over. Tests: `TestConfirmer`,
  `TestDeleteConfirmed` (rms); `TestConfirmReply`,
  `TestConfirmerNoTerminal` (dclcmd); `TestSelectionConfirm` (console,
  each command through the grammar, the answers, the interleaved `/LOG`
  lines and TYPE's text, Ctrl/Z) and SUBMIT's case in
  `TestSelectionSubmit`. HELP: `/CONFIRM` in the eight commands'
  entries.

- **2026-12-03:** Subtask 9, the probe written (`testdata/sel139`, its
  README; not yet run on the VAX). `gen.go` writes SEL139.COM (157 cases:
  DIRECTORY, TYPE, SHOW SECURITY, DELETE, PURGE, COPY, RENAME, SET FILE
  and SET SECURITY, SUBMIT on a queue of its own, a file the process may
  not read, and SEARCH, APPEND, and SET DIRECTORY for subtasks 10–12),
  SEL139B.COM (the files, made again before each case that changes them),
  and SEL139T.COM (18 `/CONFIRM` cases at the terminal, each preceded by
  the answers to type). VMS 7.1 can't set a creation, revision, or backup
  date by command, so the files are made during the run in two groups a
  WAIT apart, the times between kept as marks (`TA` to `TD`) that the
  cases give `/SINCE` and `/BEFORE`; a revision date by writing after
  TB, backup dates by BACKUP/RECORD after TC, expiration dates (1990 and
  2030) by SET FILE/EXPIRATION_DATE after TD. Each build logs every
  file's owner and four dates. `TestSel139Probe` (console) rehearses
  both procedures on govax to their ends. Found in the rehearsal: on
  govax's deterministic clock (the default), F$TIME stands still during
  WAIT (WAIT moves the quantum clock only as far as the next timer)
  while RMS dates files by the host's time, so a mark taken between two
  files isn't between their dates; the rehearsal runs on
  `vax.hardware.clock`. govax also lacks BACKUP/RECORD, SET
  FILE/EXPIRATION_DATE, and DIRECTORY/DATE's keyword values, which the
  probe uses (messages in the rehearsal), and F$MESSAGE has no text for
  SUBMIT's CREJOB status.

## Where things stand

- Subtask 9: the probe is written and rehearsed; next, the VAX run
  (README's steps), then an oracle test replaying `vax/sel139.log`
  (normalizing the marks' times) and the findings applied.
- For the replay, govax needs what the build uses: BACKUP/RECORD and
  SET FILE/EXPIRATION_DATE (or the test sets those dates itself), and
  the clock question settled (the author's call): F$TIME on the
  deterministic clock against RMS's host-time file dates.
- For the probe (subtask 9): whether `/VERSIONS` counts the versions
  the selection left out, and whether PURGE's `/KEEP` does; the
  messages when nothing is selected (SET's included: govax's OPENOUT
  over RMS$_FNF, silent before subtask 6). `/CONFIRM`: each command's
  question (PURGE's verb, COPY's and RENAME's output names), the bad
  answer's message, ALL and QUIT across a list of specifications, and
  SUBMIT with every file passed over.
