# Phase 139 — The file selection qualifiers

**Status:** done 2026-12-03. Planned the same day at the author's request;
the survey (Part A) reviewed by the author, who took SEARCH and SET
DIRECTORY (and so APPEND) as later subtasks and `/CONFIRM` into the
selection; the VMS probe's answers are Part B.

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

## Part B — What VMS 7.1 said (subtask 9)

The probe (`testdata/sel139`, its README) ran on VMS V7.1 (a simh VAX 8600)
on 2026-12-03, to its end: `vax/sel139.log` (157 cases) and
`vax/terminal.log` (the 18 `/CONFIRM` cases, by hand). Every STATUS line's
hex is `%X7FFEC964`: `$STATUS` is a string symbol on VMS, so F$FAO's
`!XL` printed its address; the message after it (F$MESSAGE) is right, and
is what the cases are read by. "govax" below is what the rehearsal showed
before any change.

### B.1 The fixture

BACKUP/RECORD sets the backup date and leaves the revision date alone;
SET FILE/EXPIRATION_DATE sets the expiration date **and** the revision
date (A3.LIS and B2.LIS were revised after TD); SET FILE/OWNER_UIC
revises it too (A1.TXT's is a hundredth after its creation). A file with
no backup or expiration date shows them as 17-NOV-1858 (F$FILE_ATTRIBUTES)
and `<No backup recorded>`, `<None specified>` (DIRECTORY/DATE=ALL).

### B.2 The selection's rules

| # | What VMS did | govax before |
|---|---|---|
| 1 | **A zero date is never selected**: `/BACKUP/BEFORE=t` leaves out a file never backed up (D07, X11), `/EXPIRED/BEFORE=TODAY` one with no expiration date (D09); neither does `/SINCE` take one (D10). Not BACKUP's rule (`/BEFORE` takes a file never backed up), which stays BACKUP's. | Took them (a zero date is before any time) |
| 2 | **A date kind needs a time**: `/BACKUP`, `/EXPIRED`, `/MODIFIED` without `/SINCE` or `/BEFORE` is `%CLI-F-QUALMISS, qualifier, /BEFORE or /SINCE, missing from command line` (D11, D12, D25). `/CREATED` alone wasn't asked; taken the same (unconfirmed). | Selected everything |
| 3 | **Two date kinds** are `%CLI-F-CONFQUAL, conflicting qualifiers` (D50, D51, T08). | `%DCL-E-BADQUALIFIERCOMBO` |
| 4 | **Negation**: `/NOSINCE` is taken (D57), selecting everything. The others' NO forms weren't asked; taken as negatable alike (unconfirmed). | `%DCL-E-NONEGATE` |
| 5 | **A bad owner**: `/BY_OWNER=[GARBAGE]` and an unknown name are `%CLI-F-NOSUCHID, unknown rights identifier` (D54, D55). `[355,*]` and `[*,*]` are wildcards (D29, D30); an identifier names its UIC (D31). | `%SYSTEM-F-NOSUCHID` |
| 6 | **A bad time** is `%DCL-W-IVATIME` with the value as its segment (D52, D53), as govax's. | Same |
| 7 | **`/EXCLUDE` with a device** (or a logical name for a device and directory) is `%CLI-F-INVQUAVAL, value 'SEL$TOP:*.LIS' invalid for /EXCLUDE qualifier` (D42, D43). | Took it |
| 8 | **`/EXCLUDE`'s versions**: `;2` leaves out that version; none, `;0`, and `;-1` all leave out every version (D35–D38). | Same |
| 9 | **`/EXCLUDE`'s directories** (Decision 4 confirmed): no directory matches in every directory the search reaches (D44, X09); `[SEL139W]` the top alone (D45); `[SEL139W...]` the tree (D48); `[*]` one level, the top (D49); `[.SUB]` is relative to the default directory, `[SEL139W.SUB]` here (D47). | Same, but `[.SUB]` matched nothing |
| 10 | **`/VERSIONS=n` counts the versions selected** (D58–D60). | Same |
| 11 | **PURGE counts its own way** (P01–P03, P06–P08): walking a name's versions newest first, the newest always counts as kept, selected or not; an older version the selection leaves out is neither counted nor deleted; each selected one counts, and is deleted once the count passes `/KEEP`. So `/KEEP=2/BEFORE=TA` (V;1 and V;2 selected of four) deleted V;1 alone, `/KEEP=1/BEFORE=TA` V;2 and V;1, and `/EXCLUDE=V.TXT;4` (the newest) V;3 to V;1. | Selection first (P01 purged nothing) |
| 12 | **A file the process may not read** (U01–U08): its dates and owner are tested all the same, as govax's (subtask 9's text): DIRECTORY lists it, TYPE's open and DELETE's delete then fail on protection. | Same |
| 13 | **The marks and the words**: `/SINCE` with no value is TODAY, YESTERDAY, TOMORROW, BOOT, LOGIN, `TODAY-1-`, `BOOT-1-` all as govax's (D13–D22). | Same |

### B.3 When nothing is selected

Files found but every one left out (not "no file found", which keeps
each command's message):

| Command | VMS | govax before |
|---|---|---|
| DIRECTORY | `%DIRECT-W-NOFILES` (D14, D63, D64), status RMS-W-FNF | Same |
| TYPE, SHOW SECURITY, DELETE (with or without `/LOG`), COPY (concatenation too, C09: the selected input alone copied), SET FILE, SET SECURITY, APPEND (`/NEW_VERSION`: no output made), SET DIRECTORY | **Nothing said**, success (T02, T03, S03, S05, X02, X03, X08, X12, C02, C03, F02, F05, F07, E07, E09, E11, E13) | SEARCHFAIL, OPENIN, OPENOUT over RMS$_FNF |
| PURGE | `%PURGE-I-NOFILPURG` with `/LOG`, nothing without (P04, P05) | Same |
| RENAME | `%RENAME-I-NOFILES, no files selected`, its status (N02, N04) | `%RENAME-E-SEARCHFAIL`, ABORT |
| SUBMIT | `%SUBMIT-F-CREJOB, error creating job` / `-LIB-W-FILFAIMAT, file failed to match selection criteria`, no job (Q02; K14, every file passed over by `/CONFIRM`) | `%SUBMIT-F-OPENIN` over RMS$_FNF |
| SEARCH | `%SEARCH-E-NOFILE, no file found` (E02, E04) | (no SEARCH yet) |

An element of a list with nothing selected is silent when another element
has some (D61, D62, T06, X07, N05, Q04, Q05).

### B.4 `/CONFIRM`

The questions (`terminal.log`), each answered on its line:

| Command | Question |
|---|---|
| DELETE, and PURGE's deletions | `DELETE DUA1:[SEL139W]A1.TXT;1 ? [N]: ` |
| COPY | `COPY DUA1:[SEL139W]A1.TXT;1 to DUA1:[SEL139C]A1.TXT;1 ? [N]: `, the output's version resolved; a concatenation's later inputs `APPEND in to out ? [N]: ` |
| RENAME | `RENAME DUA1:[SEL139W]A1.TXT;1 to DUA1:[SEL139W]A1.NEW;1 ? [N]: ` |
| TYPE | `TYPE DUA1:[SEL139W]A1.TXT;1 ? [N]: `, the file typed after a YES before the next question |
| SET FILE (/PROTECTION) | `Change protection of file DUA1:[SEL139W]A3.LIS;1? [N]: ` (no blank before `?`) |
| SET SECURITY | `Modify security attributes on A1.TXT;1 [N]: ` (name, type, version only; no `?`) |
| SUBMIT | `SUBMIT DUA1:[SEL139W]J1.COM;1 ? [N]: ` |
| SEARCH | `Search file DUA1:[SEL139W]A1.TXT;1 ? [N]: ` |
| APPEND | `APPEND DUA1:[SEL139W]A1.TXT;1 to DUA1:[SEL139C]ALL.OUT; ? [N]: ` the first time (no version), `...ALL.OUT;1 ? [N]: ` after |
| SET DIRECTORY | `Modify directory DUA1:[SEL139W.SUB] ? [N]: ` |

The answers: YES, TRUE, 1, Y take the file; NO, FALSE, 0, N, and RETURN
alone pass over it; ALL (and A) takes it and the rest, across a list's
elements (K04); QUIT stops the command, the rest of a list too (K03), with
no message and success; Ctrl/Z echoes ` Exit ` and stops alike (K05, K10).
A bad answer is `%CLI-W-INVALANS, XYZ is an invalid answer` and the
question again (K01). The `/LOG` line comes before the next question, and
`%DELETE-I-TOTAL` after the last.

### B.5 Other things seen

- **COPY** (outside the selection, but seen here): `COPY *.TXT;* ONE.OUT`
  concatenates (K09), as the Dictionary says, but with a selection
  qualifier it made separate outputs, `ONE.OUT;1` and `ONE.OUT;4`, the
  inputs' versions (C07, C08); and `COPY SEL$W:*.TXT;* SEL$C:*.*`, with a
  selection, copied only V.TXT's newest version (C01, C04, C10), where
  `;*` should take every one. Not understood; for a later probe.
- **SET FILE**'s success status is `%X1077827B` (F$MESSAGE has no text
  for it); SET SECURITY's is NORMAL. SET FILE/EXPIRED is `%DCL-W-VALREQ
  \EXPIRED\`: it abbreviates `/EXPIRATION_DATE` (F03).
- **F$FILE_ATTRIBUTES** has no VERLIMIT item on VMS 7.1 (`%DCL-W-IVKEYW`,
  E10–E14), so SET DIRECTORY's cases show only their status.
- **SUBMIT**'s log name defaults to the login directory spelled out
  (`/LOG=SIMVAX$DUA0:[SYS0.][SYSMGR]Q01.LOG;`); govax's shows
  `SYS$LOGIN:[SEL139W]Q01.LOG;`, the default directory inserted.

## Part C — What VMS 7.1 said in round 2

Round 2 (`testdata/sel139`'s `sel139c.com`, 150 cases) ran on VMS V7.1 on
2026-12-03 to its end: `vax/sel139c.log`. Its STATUS lines carry
`$STATUS`'s real value this time. The case numbers are its README's.

### C.1 COPY

- **Concatenation** (Y01–Y03, Y05, Y08–Y12, Y16, Y17): several inputs to
  an output that names one file — a comma list, `+`, a wildcard, or a
  list of wildcards — make one file: the first input
  `%COPY-S-COPIED, in copied to out;v (n blocks)`, each other
  `%COPY-S-APPENDED, in appended to out;v (n records)`, no NEWFILES line,
  `$STATUS` `%X00000001`. The output's version is the first input's
  (Y11: V.TXT;4 to ONE.OUT;4). A selection qualifier doesn't change it
  (Y08 to Y10, Y12, Y17). `/CONCATENATE` is the default (Y05).
- **/NOCONCATENATE** (Y04): each input its own output with its own
  version; a version already there `%COPY-E-OPENOUT ... -RMS-E-FEX` and
  `%COPY-W-NOTCOPIED, in not copied`; a lower version beside a higher
  `%COPY-W-HIGHVER, higher version of out;v already exists` before its
  COPIED; NEWFILES counts those made; `$STATUS` the worst (OPENOUT,
  `%X106710A2`).
- **Every version to `*.*`** (Y06, Y13, Y14): each copied, HIGHVER before
  each lower one, `$STATUS` HIGHVER `%X10671148`; to `*.*;*` no HIGHVER
  (Y07). A comma list to `*.OUT` makes one output each (Y15).
- **A `+` input not there** (Y18): the first copied, then
  `%COPY-E-OPENIN, error opening in as input -RMS-E-FNF`, `$STATUS`
  `%X1067109A`, the output kept.
- **Not reproduced**: round 1's C01 and C04 (V.TXT;4 alone copied to
  `*.*`) and C07, C08, C10 (separate outputs to ONE.OUT) took an absolute
  time from the marks, or `/EXCLUDE=A*.*`; round 2's YESTERDAY and
  `/EXCLUDE=NONE.X` concatenated and copied every version. For a round
  3: round 1's exact commands.

### C.2 DCL's matching

A **qualifier** or a **verb** typed longer than its name, or past four
letters with others, is matched on its first four letters: `/FULLXYZ`
(M01), `/OWNERSHIP` (M04), `/SINCEXYZ` (M06), DIRECTORY's `/EXPIRATION`
(M08, its /EXPIRED), SET FILE's `/EXPIRATION_DATEXYZ` (M10),
`/PROTECTIONS` and `/PROTXYZ` (M11, M12), `DIRECTORYXYZ` and `DIREX`
(M13, M14) all work. A **keyword** isn't: `SHOW DEFAULTXYZ` (M18),
`/DATE=CREATEDXYZ` (M20), and `SET FILEXYZ` (M21) are `%DCL-W-IVKEYW`
with the word as its segment. `DIRECTORY/F` is ABKEYW (M03), `SE` ABVERB
(M16, as govax's), `SEA` SEARCH (M17), `SET FILE/EXPI` VALREQ (M09).

### C.3 Revisions

Every change to a file's header revises it, its revision date now and
its count one more: SET FILE/PROTECTION, SET SECURITY/PROTECTION, SET
FILE/OWNER_UIC, SET SECURITY/OWNER, SET SECURITY/ACL, SET
FILE/EXPIRATION_DATE, SET FILE/VERSION_LIMIT (V02 to V07, V11), SET
DIRECTORY (G01, G04 to G07), and a record written (V09). BACKUP/RECORD
(V08) and an open and close (V10) don't.

### C.4 DIRECTORY/DATE

`/DATE` takes CREATED (the default, W01, W02), MODIFIED, EXPIRED,
BACKUP, EFFECTIVE, RECORDING, ALL, and a list (W07): each date a column,
three blanks between, in the order CREATED, MODIFIED, EXPIRED, BACKUP,
EFFECTIVE, RECORDING (ALL is all six); a date never set
`<None specified>`, a backup never made `<No backup recorded>`; with
`/SIZE` and `/OWNER` the size first and the owner last (W11). Another
keyword is IVKEYW (W10).

### C.5 Statuses

| Command | `$STATUS` |
|---|---|
| DIRECTORY, COPY, RENAME, SET SECURITY (with `/LOG` too), SHOW SECURITY, SEARCH (a match), APPEND | `%X00000001` |
| TYPE, DELETE, PURGE (purging or not), SET FILE, SET DIRECTORY, SUBMIT | `%X10000001` |
| SET FILE/PROTECTION/LOG | `%X1077827B` (SET-I-PROTECTED) |
| SET DIRECTORY/LOG | `%X107781AB` (its MODIFIED, SET's message 53) |
| Nothing selected: COPY, SET SECURITY, SHOW SECURITY `%X00000001`; DELETE, SET FILE, TYPE `%X10000001`; RENAME `%X00901333` (NOFILES) | |
| SEARCH: no match `%X08D78053`, nothing searched `%X08D7804A` | |
| No file: DIRECTORY `%X10018290`, DELETE `%X10931238`, TYPE `%X10951238` | |
| `%CLI-F-QUALMISS` `%X10031344`, `%CLI-F-NOSUCHID` `%X1003135C` (CLI's own values) | |

### C.6 SEARCH

- `/NUMBERS`: the record's number in six columns, then a TAB (H02).
- `/WINDOW`: as govax's (H03 to H05, H07), but a match among the
  previous match's after-lines starts a window of its own: with
  `/WINDOW=(0,1)`, LINE 09 MATCH, a rule, then LINE 10 MATCH and LINE 11
  (H06). A window is ruled off from the one before unless its first
  line (the match less its before-lines) is one already shown.
- `/HEADING` on one file shows none (H09): it is the default's rule.
- `%SEARCH-I-NULLFILE, file X contains no records` (I, not W), shown even
  with `/NOHEADING`, before the file's `/LOG` line; `/NOWARNINGS` drops it
  (H10, H12, H15, H16).
- `/LOG`: `%SEARCH-S-MATCHED, X - n records, m matches` after the file's
  lines, `%SEARCH-S-NOMATCH, X - n record(s)` for one without (S, both)
  (H11, H12).
- A file not there: `%SEARCH-W-OPENIN, error opening X as input
  -RMS-E-FNF`, then NOFILE if nothing was searched (H17, H18).
- `/FORMAT` as govax's (H19 to H22); `/OUTPUT` with no file is
  SYS$OUTPUT (H24); `/STATISTICS` a table of counts and times (H26).

### C.7 The NO forms

Every selection qualifier's NO form selects as if not given (O01 to
O07); the last of `/SINCE` and `/NOSINCE` given wins (O09, O10); two
`/EXCLUDE`s both count (O11); `/CREATED` alone is QUALMISS (O08), as
taken in 9a.

### C.8 APPEND

- An output not there: `%APPEND-E-OPENOUT, error opening out; as output
  -RMS-E-FNF`, `%X107110A2` (A01).
- `/NEW_VERSION` makes the output from the first input, as COPY does: its
  attributes (A03: VAR.TXT's variable-length records), and with `/LOG`
  `%APPEND-I-CREATED, out;1 created` then `%APPEND-S-COPIED, in copied to
  out;1 (n blocks)` for that input (A02, A03).
- An input whose attributes differ from the output's:
  `%APPEND-W-INCOMPAT, in (input) and out (output) have incompatible
  attributes` before its APPENDED, `$STATUS` `%X107111E0` (A03, A06).
- An input not there: `%APPEND-E-OPENIN ... -RMS-E-FNF`, `%X1071109A`;
  and the inputs after it aren't appended, each `%APPEND-W-NOTCOPIED, in
  not copied` (A04, A05).

### C.9 SET DIRECTORY

- `/LOG`: `%SET-I-MODIFIED, DUA1:[A.B] modified`, `$STATUS` its value
  (G01, G04); `/LOG` with nothing to change says nothing (G02).
- A directory not there: `%SET-F-SYNTAX, error parsing 'spec' -RMS-E-DNF`,
  `%X107710FC` (G03).
- `/OWNER_UIC` with no UIC: the process's (G05). `/VERSION_LIMIT` with no
  value: 32767 shown (G06); `/VERSION_LIMIT=40000` taken as it is (G07).

### C.10 `/BY_OWNER` naming no identifier

`%CLI-F-NOSUCHID` on every command, SET's included (I01 to I05).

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
   (`CLI-F-BADQUALIFIERCOMBO`; VMS's message unconfirmed). *(Resolved in
   subtask 9a: VMS 7.1 said `%CLI-F-CONFQUAL`, B.2 3.)*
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
   probe (subtask 9) checks it. *(Confirmed by the probe, B.2 9.)*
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
   the probe says otherwise. *(Resolved in subtask 9b: most commands say
   nothing, B.3.)*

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
   2026-12-03). *(Resolved in subtask 9a: VMS counts the newest version
   always, B.2 11.)*
5. **COPY and RENAME** (the selection is the input's) (done 2026-12-03).
6. **SET FILE and the rest of SET SECURITY** (done 2026-12-03).
7. **SUBMIT** (PRINT out, Decision 11) (done 2026-12-03).
8. **`/CONFIRM`** (done 2026-12-03).
9. **The VMS probe** (done 2026-12-03; Part B), `testdata/sel139`, run on the simh VAX: a
   directory of files with set dates (SET FILE/EXPIRATION_DATE, BACKUP's
   record of a backup) and two owners, each command with each qualifier;
   the messages when nothing is selected; `/EXCLUDE` without a directory
   under `[...]`; `/BACKUP` and `/EXPIRED` on a file with no such date;
   the conflict's message; PURGE's order; a date or owner test on a file
   whose attributes the process may not read (govax reads them: the
   search reached the file through checked directories, and
   `selectMatches` is in `TestNoUncheckedAccess`'s list). Its log replayed by an oracle
   test.
    The work it set (the author, 2026-12-03, approved as proposed):
    - **9a** the selection's rules (B.2): dates never set, QUALMISS,
      CONFQUAL, negation, CLI-F-NOSUCHID, INVQUAVAL, a relative
      `/EXCLUDE` directory, PURGE's counting (done 2026-12-03).
    - **9b** nothing selected (B.3) (done 2026-12-03).
    - **9c** `/CONFIRM`'s questions and answers (B.4) (done 2026-12-03).
    - **9d** SET FILE/EXPIRATION_DATE and BACKUP/RECORD (done
      2026-12-03).
    - **9e** the oracle test, and DEVIATIONS.md entries for B.5 (done
      2026-12-03).
10. **SEARCH** (done 2026-12-03), 
11. **SET DIRECTORY** (done 2026-12-03),
12. **APPEND** (done 2026-12-03).
13. **The docs and the close-out.** MANUAL.md (a section on the
    selection, each command's qualifiers), the HELP library's entries,
    PLAN.md's summary (done 2026-12-03).
14. **Round 2's findings** (Part C; the author, 2026-12-03: all eight, a
    commit each):
    - **14a** statuses and messages (C.5, C.9, C.10): each command's
      `$STATUS`, VMS's values for RENAME's NOFILES and CLI's QUALMISS
      and NOSUCHID, SET DIRECTORY/LOG's status and a directory not
      there, `/VERSION_LIMIT`'s no value and large values, NOSUCHID on
      SET (done 2026-12-03).
    - **14b** SEARCH (C.6): `/NUMBERS`'s TAB, the window rule,
      `/HEADING`, NULLFILE, `/LOG`'s NOMATCH, OPENIN (done 2026-12-03).
    - **14c** APPEND (C.8): CREATED and COPIED, the first input's
      attributes, INCOMPAT, a missing input ending the rest (done
      2026-12-03).
    - **14d** COPY's concatenation and `/NOCONCATENATE` (C.1) (done
      2026-12-03).
    - **14e** every header change revises a file (C.3) (done
      2026-12-03).
    - **14f** DIRECTORY/DATE's keywords (C.4) (done 2026-12-03).
    - **14g** DCL's matching of qualifiers and verbs by four letters
      (C.2) (done 2026-12-03).
    - **14h** round 2's oracle test, with DCL's bit-field assignment
      it needs (done 2026-12-03).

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

- **2026-12-03:** WAIT moves the deterministic clock on by the time it
  waited (the author's call on the rehearsal's finding;
  `Interpreter.advanceClock`, `TestWait_advancesClock`), its own commit.
- **2026-12-03:** Subtask 9's VAX run came back (`vax/sel139.log`,
  `vax/terminal.log`), to their ends, the fixture as designed. Part B
  written from them: the rules (B.2), nothing selected (B.3), `/CONFIRM`
  (B.4), and what else was seen (B.5), each against the rehearsal's govax.
  Thirteen points differ; the work to match them is proposed as 9a–9e.

- **2026-12-03:** Subtask 9a, B.2's rules. `rms`: `Selects` takes a
  date never set by neither `/SINCE` nor `/BEFORE`, and
  `FileSelection.NeverSetBefore` keeps BACKUP's rule (its `saveFilter`
  sets it); `ParseNamePatternIn`, a relative `/EXCLUDE` directory
  (`[.SUB]`, `[-]`) made from the default directory's; PURGE's
  `purgeVersions` counts as VMS did (the newest always, older versions
  only if selected) and deletes newest first, asking DELETE's question.
  `vmserrors`: CLI_CONFQUAL, CLI_QUALMISS, CLI_NOSUCHID, CLI_INVQUAVAL,
  CLI_INVALANS (govax's numbers; VMS's CLI$_ values aren't in the
  definitions but CONFQUAL's), and `Utility`, a CLI message shown as a
  utility signals it, `%CLI-F-`, where DCL shows its own as `%DCL-`.
  The console: two date kinds CONFQUAL, a date kind without a time
  QUALMISS (the DCL commands; BACKUP, whose default is `/MODIFIED`, as
  it was). `dclcmd.FileSelection`: a bad owner CLI-F-NOSUCHID, an
  `/EXCLUDE` with a device CLI-F-INVQUAVAL. The grammar: the selection
  qualifiers negatable (`/NOSINCE`), but SET FILE's `/BACKUP`, whose
  `/NOBACKUP` is SET FILE's own. HELP: the date kinds' entries (one of
  `/BEFORE`, `/SINCE` needed; a date never set selected by neither) and
  PURGE's Description. Tests: `TestFileSelectionSelects`,
  `TestNamePatternRelative`, `TestPurgeSelected` (rms);
  `TestFileSelection` (dclcmd); the console's selection tests (CONFQUAL,
  QUALMISS, INVQUAVAL, NOSUCHID, `/NOSINCE`, PURGE/CONFIRM).

- **2026-12-03:** Subtask 9b, B.3. `rms.NotFoundError.LeftOut` (and
  `IsLeftOut`): files found that the selection left out every one of,
  from `selectFound` (DELETE, TYPE), COPY's two walks, SUBMIT's
  `JobFilesSelected` (no file from that element, no failure), and
  RENAME's search (`RenamedFile.LeftOut`). TYPE, DELETE, COPY, SHOW
  SECURITY, SET FILE, and SET SECURITY now say nothing of it; RENAME
  says `%RENAME-I-NOFILES` when no input selects a file; SUBMIT with no
  file selected or confirmed is `CREJOB` over `LIB$_FILFAIMAT`
  (`corevms.ErrNoFileSelected`, was `ErrNoFileConfirmed`). Their status
  values: the messages VMS's definitions lack (RENAME's NOFILES, and
  9a's CLI QUALMISS, NOSUCHID, INVQUAVAL, INVALANS) are now
  `vmsdef.Govax*` values with VMS's text, facility, and identifier, so
  F$MESSAGE reads them back as VMS showed them, and CONFQUAL is
  CLI$_CONFQUAL at severity F (`vmsdef.CLIConfQual`); 9a's
  `vmserrors` codes and `Utility` gave way to `dclcmd.Condition`.
  Found in the rehearsal: govax's TYPE took one file; it takes a list
  now (`TypeList`, `rms.Session.ListElements` for each element's
  defaults), as VMS's did (T06). COPY's `+` and several inputs to one
  output (C07, C09, K09) are COPY's concatenation, which govax lacks:
  for 9e's DEVIATIONS.md entry. HELP: TYPE's parameter, and the
  nothing-selected sentences of TYPE, DELETE, COPY, RENAME, SUBMIT, SET
  FILE, SET SECURITY.

- **2026-12-03:** Subtask 9c, B.4. A question may carry its own prompt
  (ending `[N]: `, `confirmQuestion`): SET FILE's "Change protection of
  file X? [N]: " (with `/PROTECTION` alone; its other changes "Change
  attributes of file", unconfirmed) and SET SECURITY's "Modify security
  attributes on NAME.TYP;V [N]: " (`confirmQuestionFor`). COPY's and
  RENAME's questions name the output with the version it will get
  (`copyVersion`; `Session.nextVersion`, in TestNoUncheckedAccess's
  list). A bad answer is `%CLI-W-INVALANS, XYZ is an invalid answer`.
  PURGE's question became DELETE's in 9a. Seen with them: SET
  FILE/PROTECTION/LOG says `%SET-I-PROTECTED, X file protection changed
  to S:RWED,O:RWED,G:RE,W:R`, status `%X1077827B` (F01), now govax's
  too (`security.Protection.Code`). Left as they were: Ctrl/Z's echo is
  the terminal's; COPY's APPEND question needs COPY's concatenation
  (9e's DEVIATIONS.md). HELP: each `/CONFIRM`'s question and message,
  SET FILE's `/LOG`.

- **2026-12-03:** Subtask 9d. SET FILE/EXPIRATION_DATE=time and
  /NOEXPIRATION_DATE (`SecurityOptions.Expiration`, `HasExpiration`,
  `NoExpiration`; `rms.SecurityObject.SetExpiration`, which revises the
  file, its revision date and count, as VMS's did; write access needed,
  unconfirmed); a bad time IVATIME with its segment. BACKUP/RECORD
  (`BackupCommand.Record`): once the save set is written,
  `%BACKUP-I-STARTRECORD, starting backup date recording pass` (VMS's
  text, `vmsdef.BackupStartRecord` govax's code) and each file saved
  gets the save's start as its backup date (`rms.SaveFile.RecordBackup`;
  the revision date left alone, as VMS's). Both in TestNoUncheckedAccess's
  list. Not done: VMS took SET FILE/EXPIRED as an abbreviation of
  /EXPIRATION_DATE (VALREQ), which says its DCL matched the qualifier by
  its first characters, not as a prefix of what was typed; govax's
  grammar matches prefixes only, so it is still IVQUAL. Changing that
  would change every command's matching: for DEVIATIONS.md and a probe
  (9e). Tests: `TestExpirationAndRecord` (console). HELP: SET
  FILE/EXPIRATION_DATE, BACKUP/RECORD.

- **2026-12-03:** Subtask 9e, and with it 9. The oracle
  (`sel139oracle_test.go`, in `TestSel139Probe`): govax's run of
  SEL139.COM and SEL139T.COM cut into cases and held to VMS 7.1's, the
  builds' output left out and the marks' times, STATUS lines' hex (VMS's
  is F$FAO's `!XL` of a string), and job entries made alike; SEL139T's
  questions answered as the author answered (`sel139Terminal`, a Ctrl/Z
  as QUIT, the answer echoed). `sel139Known` lists the cases still
  answered otherwise, each with its reason, and fails when one comes
  right; `SEL139_ALL` shows them. What the oracle found, now govax's: the
  utilities' success status is VMS's SS$_NORMAL, not DCL's CLI$_NORMAL
  (`Dispatcher.utilityStatus`: DELETE's `%X10000001` and COPY's
  `%X00000001` from testdata/sum117's C31, the rest COPY's, unconfirmed);
  a success status of a command's own (SET FILE/PROTECTION/LOG's
  PROTECTED, RENAME's NOFILES) is `$STATUS`; DIRECTORY's nothing found
  shows NOFILES but leaves RMS$_FNF at W with the message bit,
  `%X10018290`, which also retires batch_test's old known difference
  (testdata/bat98's DELME.COM); a bad `/SINCE` time has its segment;
  TYPE heads each file of a list; COPY takes a comma list of inputs to an
  output that takes their names, and ends a `/LOG` of more than one file
  with `%COPY-S-NEWFILES, n files created`. DEVIATIONS.md's Phase 139
  entry: COPY's concatenation (and its separate outputs under a
  selection, not understood), DCL's qualifier matching by first
  characters (SET FILE/EXPIRED), the revision count of SET
  FILE/OWNER_UIC, DIRECTORY/DATE's keywords; each needs a probe or a
  phase of its own.

- **2026-12-03:** Subtask 10, SEARCH. `rms.Session.SearchFiles`
  (`searchcmd.go`): each file a specification finds and the selection
  takes, a search list's first element that finds one, its records read
  (a VFC record's control area left off, an indexed file's records as
  TYPE shows them), "Search file X ? [N]: " asked first; a directory file
  isn't searched. `dclcmd.Search` (`search.go`): a list of files, each
  taking the one before's defaults; the strings, case ignored but with
  `/EXACT`; `/MATCH` (OR, AND, NOR, NAND, EQV, XOR); a heading (30
  asterisks, the name) when more than one file may be searched,
  `/[NO]HEADING`; `/WINDOW` (none: 2 and 2; n: n in all, one more after
  when even; (n1,n2); 0: names alone), merged where windows meet and
  ruled with 15 asterisks where they don't; `/REMAINING`; `/NUMBERS`;
  `/OUTPUT` (`.LIS`), `/NOOUTPUT`; `/LOG`; `/NOWARNINGS`; `/FORMAT`
  (TEXT, NOFF, DUMP, NONULLS, PASSALL, ANSI mnemonics). Its messages:
  NOFILE (`%X08D7804A`, VMS's), NOMATCHES (`%X08D78053`, which DCL
  procedures commonly test; unconfirmed here) shown by SEARCH itself as
  a success, a file not found SEARCHFAIL over RMS's reason, NULLFILE, and
  `/LOG`'s MATCHED and NOMATCH lines (govax's words, unconfirmed); the
  `/NUMBERS` column (`%6d `) unconfirmed too. Not done: `/HIGHLIGHT`,
  `/KEY`, `/PAGE`, `/STATISTICS`, `/STYLE`, `/WRAP`. The oracle: E01 to
  E05 and K16 now answer as VMS's did. With SEARCH, `SE` is ambiguous
  between SET and SEARCH in govax's prefix matching (VMS's rule:
  DEVIATIONS.md's Phase 139 entry). Tests: `TestSearchMatch`,
  `TestSearchWindow`, `TestSearchFormat` (dclcmd); `TestSearchCommand`
  (console); the grammar's verb count. HELP SEARCH; MANUAL.md's SEARCH,
  and TYPE's entry brought up to date.

- **2026-12-03:** Subtask 11, SET DIRECTORY (a SET keyword,
  `set_directory`; `dclcmd.SetDirectory`, `setdir.go`): each directory
  through its directory file (`directoryFiles`: [A.B] is [A]B.DIR;1,
  [A.*] [A]*.DIR;1, [A...] [A] and [A...]*.DIR;1, the Dictionary's
  example), on `rms.SecurityObjects`, so the selection tests the
  directory files' headers and access is SET SECURITY's (control; another
  owner its privilege). `/VERSION_LIMIT[=n]` (no value 0, no limit;
  `SecurityObject.SetVersionLimit`), `/OWNER_UIC[=uic]`, `/LOG`
  (SET-I-MODIFIED, unconfirmed), the selection, and `/CONFIRM` ("Modify
  directory DUA1:[A.B] ? [N]: ", VMS's). Nothing selected says nothing,
  as VMS's (E11, E13); a directory not found is SET's OPENOUT over
  RMS$_FNF naming its file (unconfirmed). The oracle: K18 now answers as
  VMS did; E10 to E14 differ only by F$FILE_ATTRIBUTES's VERLIMIT, which
  VMS 7.1 hasn't. Not done: `/STYLE`. Tests: `TestDirectoryFiles`
  (dclcmd), `TestSetDirectory` (console). HELP SET DIRECTORY; MANUAL.md's
  SET DIRECTORY and SET FILE/EXPIRATION_DATE, and its list of what govax
  lacks (SEARCH is there now).

- **2026-12-03:** Subtask 12, APPEND (`dclcmd.Append`, `append.go`):
  each input a list's elements find and the selection takes, read as
  SEARCH reads them (`rms.Session.ReadSelectedFiles`, SearchFiles's
  reader with the question given: "APPEND in to out; ? [N]: ", the
  output's version shown once it is open, as VMS's), its records put at
  the end of the output, opened as DCL's OPEN/APPEND opens one
  (`rms.DCLFile`) when the first file is taken; `/LOG`'s APPENDED line
  (VMS's); `/NEW_VERSION` makes an output that isn't there, only when a
  file is appended (E09). Unconfirmed: the made output's attributes
  (OPEN/WRITE's, not the first input's), OPENOUT for a missing output,
  SEARCHFAIL for an input not found. Not done: `/ALLOCATION`,
  `/CONTIGUOUS`, `/EXTENSION`, `/FILE_MAXIMUM`, `/PROTECTION`,
  `/READ_CHECK`, `/WRITE_CHECK`, `/STYLE`. The oracle: E06 to E09 answer
  as VMS's; K17 does too but for its first line, K09's knock-on (COPY's
  concatenation). Tests: `TestAppendCommand` (console). HELP APPEND;
  MANUAL.md's APPEND.

- **2026-12-03:** Subtask 13, and the phase. MANUAL.md's 6.1 has
  "Choosing files: the file selection qualifiers" (the commands, the
  rules Part B settled, nothing selected, `/CONFIRM`), its examples run
  on govax; each command's HELP entry was brought up to date with its
  subtask. PLAN.md: the index entry and a summary section.

- **2026-12-03:** The follow-up probe, round 2 (`testdata/sel139`'s
  `sel139c.com`, 150 cases; its README's "Round 2"), written and
  rehearsed (`TestSel139Round2`), for the open questions below: COPY's
  concatenation, DCL's qualifier, keyword, and verb matching, which
  changes revise a file, DIRECTORY/DATE's keywords, each command's
  `$STATUS` (written as the string, round 1's mistake undone), SEARCH's
  output, the NO forms and `/CREATED` alone, APPEND's and SET
  DIRECTORY's messages, a bad `/BY_OWNER` on SET, SHOW SECURITY, TYPE,
  and SEARCH. Found writing it: govax's DCL lacks bit-field assignment
  to a symbol (`CC[8,8] = 7`, which the round uses to put control
  characters in a file), IVVERB.

- **2026-12-03:** Round 2 came back (`vax/sel139c.log`), to its end.
  Part C written from it: COPY's concatenation, DCL's matching by four
  letters, revisions, DIRECTORY/DATE, every status's value, SEARCH's
  output, the NO forms, APPEND's and SET DIRECTORY's messages, NOSUCHID on
  every command. Round 1's odd COPY results weren't reproduced (C.1).

- **2026-12-03:** Subtask 14a. The success statuses: PURGE, SET FILE,
  and SET DIRECTORY now leave `%X10000001` as TYPE and DELETE did, the
  rest `%X00000001` (`utilityStatus`'s value per command). RENAME's
  NOFILES (`%X00901333`) and CLI's QUALMISS (`%X10031344`) and NOSUCHID
  (`%X1003135C`) are VMS's values (`vmsdef.RenameNoFiles`,
  `CLIQualMiss`, `CLINoSuchID`, in `observedMessages`), replacing
  govax's own. SET DIRECTORY/LOG's MODIFIED is its own message 53, its
  status `%X107781AB` (`setDirModified`), said only when something
  changes; a directory not there is `%SET-F-SYNTAX, error parsing
  'spec'` over RMS$_DNF (`%X107710FC`), ending the command;
  `/VERSION_LIMIT` with no value is 32767, and up to 65535 is taken.
  SET FILE and SET SECURITY's `/BY_OWNER` naming no identifier is
  CLI-F-NOSUCHID, as every command's (it was SET's SYNTAX).

- **2026-12-03:** Subtask 14b, SEARCH as round 2 showed it: `/NUMBERS`
  a six-column number and a TAB; windows drawn record by record, a match
  starting a window of its before-lines and itself, ruled off unless its
  first line was shown, its after-lines shown until the next match (H06),
  and `/REMAINING` alone unruled; `/HEADING` only the default's rule;
  `%SEARCH-I-NULLFILE` (I) first, whatever the heading; `/LOG`'s
  `%SEARCH-S-NOMATCH`; a file not there `%SEARCH-W-OPENIN`, the next
  searched, NOFILE when none was. HELP SEARCH.

- **2026-12-03:** Subtask 14c, APPEND as round 2 showed it: OPENOUT
  (`%X107110A2`); `/NEW_VERSION` makes the output from the first file by
  COPY (`appendCreate`), its attributes, with `/LOG` CREATED and COPIED;
  an input whose record format or attributes differ from the output's
  (`rms.SearchedFile`'s `Format`, `Attributes`; `RecordFormatOf`) is
  INCOMPAT (`%X107111E0`) and appended; an input not there is OPENIN
  (`%X1071109A`) and ends the command, each input after it NOTCOPIED.
  Left: the output `/NEW_VERSION` made shows revision count 2 on govax
  (copied, then reopened), 1 on VMS (A03). HELP APPEND.

- **2026-12-03:** Subtask 14d, COPY as round 2 showed it
  (`dclcmd/copy.go`'s `copyRun`). Several inputs (a list, `+`, a
  wildcard) to an output naming one file are concatenated: the first
  copied by rms's Copy (its version the output's), the others' records
  appended through an OPEN/APPEND `rms.DCLFile`, `%COPY-S-APPENDED, in
  appended to out (n records)`, no NEWFILES; `/CONFIRM` asks COPY's
  question of the first and APPEND's of the rest; a `+` input not there
  OPENIN (`%X1067109A`), ending the command. `/NOCONCATENATE` (new,
  `/[NO]CONCATENATE`) copies each to the name at its own version. rms's
  version rule is now the Dictionary's: with no output version, an input
  that gave one keeps it (HIGHVER, `%X10671148`, when a higher is there,
  `CopyResult.HigherVersion`), one that didn't its own or the next; an
  output version there already is a `CopyExists` result, OPENOUT over
  RMS$_FEX and NOTCOPIED, and COPY goes on (`%X106710A2`). The oracle:
  C08, C09, C10, K09, and K17 now answer as VMS's did; C07 (an absolute
  `/SINCE`) stays listed. TestOutputVersion gains NOTCOPIED; the
  ambiguous-copy test became a concatenation. HELP COPY; MANUAL.md's COPY;
  DEVIATIONS.md's entry marked.

- **2026-12-03:** Subtask 14e. `rms.SecurityObject.Revise`: a file's
  revision date now and its count one more; SET FILE and SET SECURITY
  call it once after their changes (protection, owner, ACL, expiration
  date), SET DIRECTORY after its (version limit, owner), as VMS 7.1's
  revised once per command (C.3); SetExpiration no longer revises on its
  own. The oracle: D69 now answers as VMS's (a file's ID now made alike,
  each volume's own). Tests: `TestHeaderChangesRevise` (console).
  DEVIATIONS.md's entry marked.

- **2026-12-03:** Subtask 14f. DIRECTORY's `/DATE` takes a keyword list
  (`console.dcl`), `rms.DateColumns` reading it: CREATED (the default),
  MODIFIED, EXPIRED, BACKUP, EFFECTIVE, RECORDING, ALL; each date a
  column (`DirectoryOptions.Dates`), in that order however given, three
  blanks between, `<None specified>` and `<No backup recorded>` for dates
  never set (C.4); another word IVKEYW. `/DATE` absent but defaulted no
  longer counts as given. The oracle: D68 now answers as VMS's. Tests:
  `TestDirectoryDates` (console). HELP DIRECTORY, MANUAL.md's DIRECTORY,
  DEVIATIONS.md's entry marked.

- **2026-12-03:** Subtask 14g. `dcl/match.go`'s `fourLetterMatch`: a
  qualifier or verb that no name has as a prefix, typed past four
  letters, is matched on its first four letters (C.2), one name found
  taken, more ABKEYW/ABVERB as before; the prefix rule, and NO's
  negation, come first, so every command matched before matches as it
  did. Keywords (`SHOW DEFAULTXYZ`) keep the prefix rule. The oracle: F03
  (SET FILE/EXPIRED, VALREQ) now answers as VMS's. The shell's own
  hand-matched words (OPEN's options, DELETE/SYMBOL, ...) are unchanged.
  VALREQ's segment is now the qualifier as typed (`\EXPIRED\`, `\EXPI\`).
  Tests: `TestParse_fourLetterMatch` (dcl). MANUAL.md's abbreviation
  rule; DEVIATIONS.md's entry marked.

- **2026-12-03:** Subtask 14h, and with it 14 and the phase.
  `TestSel139Round2` is now round 2's oracle: SEL139C.LOG held case by
  case to `vax/sel139c.log` (`compareSel139` takes the known list;
  round 2's is `sel139cKnown`). For it: DCL's field assignments
  (`dclshell/dclfield.go`, the Dictionary's two forms),
  `NAME[offset,size] := string` and `NAME[bit,size] = n` (over an
  integer, a string, or a symbol not defined, a string grown with nulls:
  govax's choice), INVRANGE past the Dictionary's limits; SET
  FILE/VERSION_LIMIT[=n] (V11; no value 32767, as SET DIRECTORY's:
  unconfirmed); an unknown keyword parameter `%DCL-W-IVKEYW` (an
  ambiguous one ABKEYW) with the word as segment, in DCL's `verbError`
  (M18, M21; the debugger keeps its SYNTAX); APPEND's facility (113) for
  F$MESSAGE (A01, A04 to A06). The tests that used `SET BOGUS` as an
  error now use `SET QUANTUM X` (BADPARAMETER, still an error), SET
  BOGUS being a warning, as on VMS. Known: G01 to G07 (a directory
  file's revisions), A02 and A03 (APPEND/NEW_VERSION's), H26
  (SEARCH/STATISTICS), Y01 (the VAX's leftovers): DEVIATIONS.md. Tests:
  `TestDispatch_fieldAssignment` (console). HELP =, :=, SET FILE;
  MANUAL.md's symbols and SET FILE.

## Where things stand

Done (2026-12-03). Both probe rounds are oracles: `TestSel139Probe`
(round 1) and `TestSel139Round2` (round 2). Left, for later phases or a
probe round 3:

- DEVIATIONS.md's Phase 139 entry: a directory file's revision count
  (VMS's is two more after SET DIRECTORY; which entry changes revise it
  isn't known); APPEND/NEW_VERSION's output revised twice where VMS's
  was once; round 1's C07 (COPY with an absolute `/SINCE` made separate
  outputs) unexplained. `sel139Known` and `sel139cKnown` list the cases.
- Unconfirmed against VMS (each said where it is made): the success
  statuses' inhibit bit for the commands C.5 doesn't list; SET
  FILE/VERSION_LIMIT with no value (32767, as SET DIRECTORY's); a bit
  field over a string grown with nulls; the messages of SET DIRECTORY
  and APPEND that C.8 and C.9 don't show; DCL's own hand-matched words
  (OPEN's options, DELETE/SYMBOL, ...), still matched by prefix alone.
- Not done: SEARCH's `/HIGHLIGHT`, `/KEY`, `/PAGE`, `/STATISTICS`,
  `/STYLE`, `/WRAP`; APPEND's file qualifiers (`/ALLOCATION`,
  `/CONTIGUOUS`, `/PROTECTION`, ...); every command's `/STYLE`; PRINT's
  selection (Decision 11).
- The clock (the author, 2026-12-03): WAIT moves the deterministic clock;
  RMS still dates files by the host's time, so a run on the
  deterministic clock drifts from its files' dates by the host time
  commands take. Both oracle tests run on the host's clock.
