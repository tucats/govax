# Phase 129 — PL/I record I/O and files

**Status:** done 2026-12-01. Subtask 1, the survey (Part A), written
2026-12-01, its recommendations accepted under the author's standing
instruction ("The review"); subtasks 2 to 10 done 2026-12-01. "Where
things stand", after the progress log, is the follow-up list. Needs Phase 128. Part of the PL/I program
laid out in `PHASE-119 - PLI support.md` (Decisions 12, 22).

## Goal

PL/I's record I/O on every RMS organization govax has, as the 1983
manual's chapter 18 and the User's Guide's chapters 5 to 13 describe it:

- **READ** (INTO, SET, KEY, KEYTO, and by record ID), **WRITE** (FROM,
  KEYFROM), **REWRITE**, **DELETE**, with SEQUENTIAL, DIRECT, and KEYED
  access and UPDATE (Table 18-1);
- **sequential, relative, and indexed files**: record numbers as keys,
  indexed files by primary and alternate keys with the key data types of
  Table 18-2, INDEX_NUMBER, duplicate keys;
- **the ENVIRONMENT options** (the User's Guide's chapter 6, the 1983
  manual's Table 16-4), each mapped to its FAB, RAB, or XAB field as the
  User's Guide's Appendix C gives, applied at OPEN, with
  RECORD_ID_ACCESS and BLOCK_IO;
- **the file-handling built-in subroutines** (Table 16-5): DISPLAY (into
  `PLI_FILE_DISPLAY`, Tables 16-6 to 16-8), EXTEND, FLUSH, REWIND,
  SPACEBLOCK; NEXT_VOLUME refused cleanly (no tapes);
- **the KEY condition** with ONKEY, and ONCODE's RMS values (`RMS$_RNF`,
  `RMS$_DUP`, ...);
- **sharing and locking**: SHARED_READ, SHARED_WRITE, NO_SHARE, record
  locks, `RMS$_RLK` and the User's Guide's 13.2.

## Non-goals

- Magnetic tape (NEXT_VOLUME, tape positioning, BLOCK_SIZE,
  CURRENT_POSITION, the REWIND_ON options): govax has no tapes. The
  options are accepted and, as the User's Guide's 6.1.4 says of an
  option on a device it doesn't apply to, ignored.
- DECnet task-to-task files: a node in TITLE fails as RMS fails.
- The record-locking options of later PL/I versions (PLIMSG's RECLOCOPT
  names them); the 1983 dialect has none (A.10).
- Creating an indexed file by OPEN: VAX-11 PL/I couldn't either
  (PLIMSG's CREINDEX; 18.4.2 makes one with EDIT/FDL, govax's tests with
  CREATE/FDL).

## What exists

- RMS's sequential, relative, and indexed files, XABs, `$DISPLAY`, record
  locks and sharing (Phases 47, 49, 81, 88); Phase 128's FCB.

## What must be created

- GOVAX$PLIRTL's record module (`plirtl_record.mar`) and ENVIRONMENT
  module (`plirtl_env.mar`, a table of options with their FAB, RAB, and
  XAB fields), the file-handling subroutines (`plirtl_filebif.mar`);
- the compiler's record statements, ENVIRONMENT's option list as data
  with run-time expressions, the `PLI_FILE_DISPLAY` module;
- RMS fixes as found (Decision 22; A.17 lists those the survey found).

## What must be carried forward

- The ENVIRONMENT table, which PLI-MANUAL.md prints as a reference.
- `PLI_FILE_DISPLAY`'s layout (A.12), which Phase 130's definition
  modules include.

## Design notes

- **ENVIRONMENT options** are evaluated in the OPEN (or the first
  implicit open) and set in the FAB, RAB, and XABs before `$CREATE` or
  `$OPEN`; options that only make sense for one organization are checked
  as the User's Guide's 6.1.5 says.
- **Keys** of the file's key types convert from the program's key
  expression by Appendix A.

## Open questions

- Which ENVIRONMENT options VAX-11 PL/I accepted on stream files.
  *(Answered by the survey, A.13: Table 16-4's "Valid I/O Types" column;
  the conflicts the User's Guide names are errors, other record-only
  options ignored.)*
- DISPLAY's structure's exact layout (the User's Guide's chapter 8 and
  the 1983 manual's tables; Phase 130's definition module uses it).
  *(Answered by the survey, A.12: the manuals give the members' names and
  types, not their order; the layout is govax's own, unconfirmed.)*

## Subtasks

Revised by the survey (A.19, question 15).

1. **Survey** (done 2026-12-01): chapter 18, Tables 16-4 to 16-8 and
   18-1 to 18-2, chapter 15's KEY, ONKEY; User's Guide chapters 5 to 13
   and Appendix C; the RMS Reference Manual where they lean on it; written
   as Part A.
2. **Record files and sequential record I/O** (done 2026-12-01): the FCB extended for
   record files (A.14); OPEN of a record file (A.9: create or access,
   each organization's defaults, an existing file's organization
   checked); implicit opening by the record statements; sema's checks of
   the four statements (A.2, A.15); the IR's calls; READ (INTO, SET),
   WRITE (FROM), REWRITE (with and without FROM), on sequential files;
   VARYING targets; a record's size not the target's; ENDFILE; the
   access checks of A.3 (NOTREC, READOUT, WRITEIN, NOTUPDATE, NOFROM,
   NOCURREC).
3. **Relative files and keys by number** (done 2026-12-01): KEY, KEYFROM, KEYTO by record
   number; DIRECT; DELETE; a fixed-length sequential file by record
   number; MATCH_GREATER and MATCH_GREATER_EQUAL (RMS: KGE and KGT on a
   relative file, A.17); **the KEY condition** with ONKEY and ONCODE's
   RMS values (RNF, REX, MRN, KEY), its default (ERROR); a FILE VARIABLE
   in ON, REVERT, and SIGNAL (Phase 128's "Where things stand").
4. **Indexed files** (done 2026-12-01): Table 18-2's key types converted both ways
   (A.4), segmented string keys, KEYTO, alternate keys and INDEX_NUMBER
   (the statement's and the current index), duplicates (DUP), changed
   keys (CHG), WRITE's reset to the primary key, FAST_DELETE; the corpus
   runner's `name.fdl` (CREATE/FDL before RUN).
5. **ENVIRONMENT** (done 2026-12-01): the option list as data in a declaration, an OPEN,
   and a CLOSE (A.8); sema's checks; `plirtl_env.mar`'s table; the
   options applied to the FAB, RAB, and XABs at OPEN, create-only ones
   ignored for an existing file, conflicts UNDEFINEDFILE; the `_TO`
   variables; protection, owner, dates, FILE_ID, TEMPORARY, SUPERSEDE,
   APPEND; CLOSE's BATCH, DELETE, SPOOL, TRUNCATE (RMS: FOP TEF and SCF
   at a program's `$CLOSE`, A.17).
6. **Record IDs, fixed control, and block I/O** (done 2026-12-01): RECORD_ID_ACCESS,
   RECORD_ID, RECORD_ID_TO; FIXED_CONTROL_SIZE, FIXED_CONTROL_FROM and
   FIXED_CONTROL_TO, PRINTER_FORMAT; SCALARVARYING; BLOCK_IO.
7. **Sharing and record locking** (done 2026-12-01): SHARED_READ, SHARED_WRITE, NO_SHARE
   (RMS$_FLK at OPEN), RMS$_RLK as ERROR, the locks' release (A.10); two
   processes in the test.
8. **The built-in subroutines** (done 2026-12-01): DISPLAY and `PLI_FILE_DISPLAY` (A.12),
   EXTEND, FLUSH, REWIND (a stream file's ENDFILE cleared), SPACEBLOCK
   (RMS: `$SPACE`, A.17), NEXT_VOLUME refused.
9. **End to end** (done 2026-12-01): an indexed inventory, a relative file of records,
   files shared with a FORTRAN program, the manual's examples (COPY,
   TRUNC, PRINT_DATA, ADD_EMPLOYEE, NEW_SALARY, CHANGE_HEADER,
   BAD_RECORD, COPY_TO_RELATIVE, PRINT_PART, the STATE_FILE fragments).
10. **Close-out** (done 2026-12-01): PLI-INTERNALS.md's section on record I/O; PLI-MANUAL.md's
    chapter and its ENVIRONMENT table; HELP PLI's topic.

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-12-01:** Subtask 1, the survey, written as Part A: the 1983
  manual's chapter 18, 16.1.2.2's creating and accessing, 16.3 to 16.5
  (Tables 16-4 to 16-8), chapter 15's KEY and 19's ONKEY; the User's
  Guide's chapters 5 to 13 and Appendix C; the OpenVMS RMS Reference
  Manual for `$SPACE` and RAB$L_BKT. The User's Guide's scan lacks many
  even-numbered pages (6-2, 6-5 to 6-8, most of chapter 6's even pages,
  12-4, 13-2, 13-4, 13-6, and C-2, half of Appendix C's table), so the
  1983 manual's Table 16-4 is the list of options, and the RMS fields of
  C-2's rows are govax's reading of RMS, marked so (A.7). There is no
  probe: no VAX-11 PL/I to run, and PLIRTL's entry points are off limits.
  Found: the manuals contradict each other on MATCH_GREATER's lasting
  (A.4) and REWRITE's KEY (A.2), and name RECORD_ID two ways (A.5); RMS
  lacks `$SPACE`, KGE and KGT on a relative file, and FOP TEF at a
  program's `$CLOSE`, and does nothing for SCF though govax now has batch
  queues (A.17); PLIMSG has every record message the statements need
  (A.15). Both open questions are answered.
- **2026-12-01:** The review: accepted under the author's standing
  instruction ("The review").
- **2026-12-01:** Subtask 2, record files and sequential record I/O.
  sema (`record.go`): `Record`, the four statements' options and their
  combinations (RECORDNEEDS: READ's INTO or SET, WRITE's FROM, REWRITE's
  FROM with KEY; RECORDCOMBO: INTO with SET, KEY with KEYTO), INTO's and
  FROM's variable (a reference, scalar or aggregate, with storage,
  connected, byte-addressable, INTO's writable: RECORDTARGET; a scalar
  CHARACTER VARYING one is its string, any other its storage, `Size`
  bytes), SET's POINTER variable, and what a file constant's declaration
  rules out (RECORDSTREAM, RECORDACCESS); KEY, KEYTO, KEYFROM, and
  OPTIONS are NOTIMPL until subtasks 3 to 6. The IR (`lowerrecord.go`):
  one call per statement, (file, control, data, key, keyto, options), the
  data a class VS descriptor for a VARYING scalar, class S over the
  storage otherwise, or SET's pointer's address. GOVAX$PLIRTL:
  `plirtl_record.mar`, PLIG$READ, PLIG$WRITE, PLIG$REWRITE, PLIG$DELETE
  (GSMATCH 1,27): the implicit open with the statement's attributes, A.3's
  checks (NOTREC, READOUT, WRITEIN, NOTUPDATE, NOKEY, NOFROM, NOCURREC),
  records read into the FCB's buffer and copied into INTO's variable or
  given out by SET, written from FROM's, REWRITE without FROM from the SET
  buffer; the current record and the SET buffer as two FCB flags; a
  record's size the continuable ERROR PLI$_RECORD (PLIG$$FILE_ERROR's new
  third argument); RMS's failures PLI$_RMSR. `plirtl_file.mar`: an UPDATE
  file opened FAC GET PUT UPD DEL, SHR NIL; a RECORD OUTPUT file created
  sequential, variable, MRS 510, CR, without a line buffer; the implicit
  open leaves out a statement's INPUT and OUTPUT for a file declared
  UPDATE, and its SEQUENTIAL for one declared DIRECT (question 1). A.14's
  RECURSIO check isn't needed for a record statement: it is one call, and
  the only PL/I code that runs inside it is an ON-unit, while the file
  isn't busy. Found, and fixed in Phase 127's routines: ONFILE() was the
  null string in an ERROR ON-unit for a file's error, which 19's ONFILE
  says it answers ("an ERROR ON-unit that receives control as a result of
  the default PL/I action for file-related errors"): it is now the
  IOERROR's file; and ONCODE() for PLI$_RMSR or PLI$_RMSF was that cause,
  not RMS's status, which A.15 (and UG 13.2.3's RLK test) needs: it is now
  RMS's. Corpus: `records` (WRITE from VARYING, fixed, and structure
  variables, READ INTO each, a size error's ON-unit and the program going
  on, ENDFILE, READ SET and REWRITE without FROM, REWRITE FROM, implicit
  opening both ways, the file TYPEd) and `recerr` (each check through a
  FILE VARIABLE, RMS$_IOP for a sequential DELETE, an unhandled NOTREC's
  report). Goldens: sema's `record.pli`, the IR's `records.pli`; the IR's
  dump names a class VS descriptor. PLI-MANUAL.md's two compiler-message
  examples, which showed READ and PUT EDIT as not implemented, now show a
  pseudovariable as GET's target (run on govax).
- **2026-12-01:** Subtask 3, relative files and keys by number. sema:
  KEY and KEYFROM take any computational value (`Record.Key`), KEYTO a
  computational scalar variable (`KeyTo`; BIT and picture targets NOTIMPL),
  OPTIONS' MATCH_GREATER and MATCH_GREATER_EQUAL as constant Booleans
  (`Rec...` bits), each statement's OPTIONS checked against 18.1.5's lists
  (BADOPTION; the others NOTIMPL until their subtasks), MATCH without KEY
  and both MATCHes reported; KEYTO's and SET's argument written as an
  expression is NOTVARIABLE (`variableForm`; `target` leaves that to its
  caller). A FILE VARIABLE in ON, REVERT, and SIGNAL (`Condition.FileVar`,
  Phase 128's follow-up): the IR reads its value, the file's block, when
  the statement runs, and SIGNAL describes the name in the block. The IR:
  the key's and KEYTO's descriptors (a VARYING KEYTO class VS), the
  control's RC_KEY, RC_KEYTO, and the OPTIONS bits. GOVAX$PLIRTL:
  `KEY_LONG` converts a key to a record number (binary, packed, floating
  truncated, a bit string, a character string or a scaled number read as
  an integer; anything else RMS$_KEY); keyed `$GET`, `$PUT`, and `$FIND`
  then `$UPDATE` or `$DELETE`, RAC KEY, the MATCH options as ROP KGT and
  KGE; KEYTO from RAB$L_BKT on a relative file, from the RFA over the
  word-padded record size on a fixed-length sequential one (`STORE_LONG`
  assigns it to a binary, packed, floating, or character variable); the
  KEY condition (`SIGNAL_KEY`: the file's name, cell, the key as text for
  ONKEY, FILENAME, RMS's status) for RNF, REX, DUP, MRN, KEY, KSZ, CHG,
  RFA, and EOF on a keyed statement; NOTKEYD, NOTSQL, NOKEY. PLIRTL_FILE:
  a KEYED OUTPUT file is created relative (MRS 480, MRN 0), a KEYED open
  of a variable-length sequential file is UNDEFINEDFILE with INVFORGKEY;
  the FCB has a key buffer. PLIRTL_CONDITION: ONCODE in a KEY ON-unit is
  RMS's status, as for UNDEFINEDFILE. RMS (Decision 22): a relative file's
  keyed `$GET` and `$FIND` take ROP KGE and KGT (the next occupied cell at
  or after, or after, the number), which matched exactly before (A.17's
  item 2). Corpus: `relfile` (DIRECT OUTPUT, keys of three types, REX,
  KEYTO, MATCH options, RNF and KEY, DIRECT UPDATE, a FILE VARIABLE's
  KEY ON-unit after REVERT) and `keyerr` (KEY's default to an ERROR
  ON-unit with ONKEY and ONCODE, INVFORGKEY, NOTKEYD, NOTSQL, an unhandled
  KEY's report). A.4's EOF on a keyed read of a fixed-length file past its
  end is KEY with ONCODE RMS$_EOF, *govax's choice*.
- **2026-12-01:** Subtask 4, indexed files. sema: OPTIONS(INDEX_NUMBER(e))
  (`Record.Index`, FIXED BINARY(31), needing KEY) and FAST_DELETE (a
  bit); the IR passes INDEX_NUMBER in an options block in the frame (the
  statement's sixth argument, `ob` fields; RC_INDEX). GOVAX$PLIRTL: at
  the open of an indexed file `PLIG$$INDEX_OPEN` counts its keys (a
  XABSUM by `$DISPLAY`), checks each key's type is Table 18-2's or its
  descending form (UNDEFINEDFILE, PLI$_INVDATYP, otherwise), and makes the
  primary index current; the FCB holds the current index's XABKEY
  (`LOAD_KEY`, `$DISPLAY` with REF), the key count, and the index number.
  `KEY_INDEXED` converts a key to the current index's type (a string by
  assignment to CHARACTER of the key's size, a number's characters, a bit
  string's 0s and 1s; IN2 and BN2 in their ranges, IN4 and BN4; packed
  decimal of 2n-1 digits); `KEYTO_INDEXED` gathers the read record's key
  from its segments (`KEY_SEGMENTS`) and converts it to KEYTO's variable.
  `SELECT_INDEX`: INDEX_NUMBER makes the index current (NOTINDEXED,
  INVINDNUM). A WRITE's KEYFROM on an indexed file (`PUT_INDEXED`) copies
  the record into the FCB's buffer, makes the primary index current, lays
  the key over its segments, and puts the copy, FROM's variable left as it
  was. FAST_DELETE is ROP FDL (NOTINDEXED on another file). The corpus
  runner makes a program's `name.fdl` file by CREATE/FDL before it runs.
  Corpus: `indexed` (five keys of four types, one segmented, KEYFROM
  filling a blank key field, DUP twice, KEYTO in primary order, INDEX_NUMBER
  reads by each index, MATCH_GREATER, RNF, RMS$_KEY, sequential reads
  following an alternate index after a keyed READ, READ SET and REWRITE,
  CHG for a changed primary key, DELETE with FAST_DELETE). Nothing in RMS
  needed fixing: its indexed files, XABs, and KGE and KGT were there.
- **2026-12-01:** Subtask 5, ENVIRONMENT. sema (`environment.go`): the
  53 options numbered in A.7's order (`envOptions`), each list checked
  (ENVOPTION, ENVTWICE, ENVCLOSE for an option CLOSE doesn't take,
  ENVRANGE, ENVPROT, ENVCONFLICT for pairs both on in one list); a
  declaration's values constants, protection strings, or whole STATIC or
  EXTERNAL variables (ENVEXPR otherwise), read once every declaration has
  been (`pendingEnv`, `Symbol.FileEnv`); an OPEN's and a CLOSE's any
  expression (`EnvList`); a Boolean's value a constant (a computed one
  NOTIMPL). The IR: a declaration's list inline in the file block after
  DEFAULT_FILE_NAME, on a longword, FB_ENV's new E_LIST bit saying so (a
  block compiled before has none, so an old program still runs); a
  protection constant inline (its number plus 0x100, its length and
  characters), a variable by a new `AddrPiece` (codegen's `.ADDRESS` of
  the static's symbol); an OPEN's and a CLOSE's list in the frame (number,
  value: a descriptor's address for a protection string, a variable's
  address), PLIG$OPEN's eighth and PLIG$CLOSE's second argument, both
  optional, so a program compiled before still runs. GOVAX$PLIRTL:
  `plirtl_env.mar`, Appendix C as data (`OPTIONS`: each option's kind,
  block, field, size, bits, and flags: close-time, its own code, on by
  default, record files only), `RANGES` and `CONFLICTS` tables, and four
  steps OPEN_FILE calls: `PLIG$$ENV_MERGE` (the declaration's and the
  OPEN's merged into the FCB's given bits and values, a value given both
  ways differently CONENVOPT; ranges; conflicts; options against the
  attributes), `PLIG$$ENV_PREPARE` (before `$OPEN` and each `$CREATE`:
  the table's fields; sharing; FIXED_CONTROL_SIZE, FIXED_LENGTH_RECORDS,
  PRINTER_FORMAT and their MRS rules; APPEND as FOP CIF and ROP EOF;
  CREINDEX; the protections, owner (`$GETJPI`'s UIC), and dates in a
  XABPRO and XABDAT, the default protection from `$SETDFPROT` when only an
  owner is given; FILE_ID by `$PARSE` and FOP NAM), `PLIG$$ENV_AFTER`
  (INDEXED's check, INDEX_NUMBER's index made current and the stream
  `$REWIND`ed to follow it, FILE_ID_TO, FIXED_CONTROL_SIZE_TO), and
  `PLIG$$ENV_CLOSE` (CLOSE's options merged, DELETE and SPOOL staying on;
  FOP SCF, DLT, SPL, TEF); `PLIG$$ENV_VALUE` for the options other modules
  read. Found and fixed while testing: the steps returned a PLI$_ cause
  that callers tested with BLBS, and a cause of severity I is odd, so it
  passed as success; every caller now compares R0 with 1, and
  `PLIG$$INDEX_OPEN` returns 1, not RMS$_NORMAL. RMS (A.17's items 3 and
  4): a program's `$CLOSE` with FOP TEF truncates the file
  (`closeTruncate`, which only DCL's own files reached), and FOP SCF
  enters the file in SYS$BATCH through the new `Context.SubmitBatch`
  (corevms's `submitClosed`, SubmitJob with DLT as the job's delete),
  leaving it, as before, when that fails; tests `TestFOPSubmitBatch` and
  `TestFOPTruncate`. Corpus: `envopt` (with `envopt.fdl`). The phase
  doc's unconfirmed choices made here: OWNER_GROUP's range 0 to 255 (A.7);
  a declaration's variable option a whole level-1 variable; a stream
  file's record-only options ignored (A.13).
- **2026-12-01:** Subtask 6, record IDs, fixed control, and block I/O.
  sema: OPTIONS' RECORD_ID (and RECORD_ID_FROM, the UG's spelling) and
  RECORD_ID_TO, each a connected (2) FIXED BINARY(31) array, RECORD_ID
  with KEY RECORDCOMBO; FIXED_CONTROL_FROM and FIXED_CONTROL_TO, a
  variable's storage as INTO's and FROM's are checked. The IR: the options
  block grows FIXED_CONTROL's descriptor and the two arrays' addresses
  (RC_FIXCTL, RC_RECID, RC_RECIDTO). GOVAX$PLIRTL: RECORD_ID reads by RFA
  (`SET_RECID`: RFA0 from element 1, RFA4 from element 2, RAC RFA; an
  indexed file's primary index made current), and REWRITE and DELETE by
  it `$FIND` first; RECORD_ID_TO stores the RFA after a READ, WRITE, or
  REWRITE (`STORE_RECID`); both need RECORD_ID_ACCESS (RECID); a failure
  by record ID on a KEYED file is KEY, on another ERROR. RAB$L_RHB is set
  by every statement (`CONTROL_IN`, `CONTROL_OUT`): FIXED_CONTROL's
  variable, of the file's FSZ (FXCSIZ otherwise); with none, a WRITE to a
  VFC file writes zeros (UG 6.2.20), and a READ puts the control aside in
  a new FCB area, since govax's RMS gives a VFC record's control as its
  first bytes when RHB is 0 (Phase 128 kept that for DCL's own files).
  SCALARVARYING (ENVIRONMENT's value read by `PLIG$$ENV_VALUE`): a VARYING
  variable's whole storage is the record both ways, a READ of another
  size PLI$_RECORD. BLOCK_IO: READ is `$READ` of the next block (512
  bytes), WRITE `$WRITE` of the variable (no record size checked),
  REWRITE `$WRITE` of the block last read. Found while testing: a block
  WRITE ran into the 510-byte record size the file's FAB had. Corpus:
  `recid`, with RECID.PRN TYPEd. A record's padding to a word in a
  sequential file shows in a block read (the program's own check: 'two'
  is at byte 9).
- **2026-12-01:** Subtask 7, sharing and record locking. The options
  were subtask 5's (SHARED_READ, SHARED_WRITE, NO_SHARE to FAB$B_SHR, the
  defaults A.7's footnotes give); RMS's arbitration and automatic record
  locks did the rest, but for one thing found: RMS keeps a record's lock
  until the stream's next operation, and the User's Guide's 13.2.3 has a
  REWRITE or DELETE release it, and a WRITE's, REWRITE's, or DELETE's own
  last only "for the duration of" the statement; GOVAX$PLIRTL now `$FREE`s
  the stream after each of the three (`UNLOCK`). Without it, a REWRITE by
  one stream left the record locked for the other. The test is one
  process with two streams on the file, which the lock database treats
  as two VMS programs would be (each stream's record locks under its own
  file lock on one resource). RMS$_RLK reaches an ERROR ON-unit's ONCODE
  through subtask 2's change to PLIG$ONCODE. Corpus: `share`.
  (`TestLink_capturedRoutineWithoutLibraries` failed once in a full run
  and passed alone and in the next run: two images linked moments apart,
  unrelated to this phase.)
- **2026-12-01:** Subtask 8, the built-in subroutines. `internal/pli/sysdef`,
  govax's own PL/I definition modules, `%INCLUDE`'s last place (dclcmd's
  `pliModuleSearch`), with its first module, PLI_FILE_DISPLAY (A.12:
  Table 16-6's members, then 16-7's, then 16-8's device bits for DEVICE
  and SPOOLING_DEVICE, every BIT(1) ALIGNED; 363 bytes). sema: CALL of a
  file built-in is `FileBuiltin` (DISPLAY's structure checked as INTO's
  variable, EXTEND's and SPACEBLOCK's count an integer; NXTVOL is
  NEXT_VOLUME). GOVAX$PLIRTL's `plirtl_filebif.mar` (GSMATCH 1,33):
  PLIG$DISPLAY (a buffer filled by `DISPLAY_TABLE`, each member's source an
  option, a FAB, RAB, or FCB field or bit, or an attribute, and by code for
  the file ID, dates, owner, protections as letters, the expanded title,
  the organization, and the device bits from FAB$L_DEV and FAB$L_SDC, after
  a `$DISPLAY` with a XABPRO and XABDAT; copied as far as the structure's
  storage reaches), PLIG$EXTEND (FAB$L_ALQ, or DEQ for 0; the file opened
  OUTPUT if it isn't open, as 16.4.2 says), PLIG$FLUSH, PLIG$NEXT_VOLUME
  (ERROR with RMS$_IOP), PLIG$REWIND (`$FLUSH`, `$REWIND`; no current
  record, no SET buffer; a stream file's ENDFILE and place cleared, so UG
  8.5's ON-unit reads on), PLIG$SPACEBLOCK (`$SPACE`; a file not open is
  opened through PLIG$OPEN with an ENVIRONMENT list of BLOCK_IO, one open
  without it CONBLOKIO). sema's `TestDisplayOffsets` lays out the module
  and holds each member's offset to PLIRTL_FILEBIF's D_ symbols. RMS
  (A.17's item 1): `SysSpace` moves a block stream's next block (STV the
  blocks skipped, kept between block 1 and the block after the last data;
  a record stream's RMS$_IOP), with corevms's `rmsBlockKinds` (a RAB
  service) and `unprivilegedServices` given SYS$SPACE; test `TestSpace`.
  Found and fixed (Decision 22): the code generator's character
  instructions read a VARYING string's length word with `mem`, which can't
  reach a place through an address at an offset, so `'<' || P->MEMBER`
  for a VARYING member of a based structure was COMPILERBUG; `length` now
  makes such an operand with `place`, its register freed with the
  instruction's other operands (MOVC3, MOVC5, CMPC3, CMPC5). Corpus:
  `bifs`, with `bifs.fdl`.
- **2026-12-01:** Subtask 9, end to end. The manual's examples as four
  corpus programs, each example an internal procedure as printed but for
  what the program's comment notes: `manseq` (COPY, TRUNC, CHANGE_HEADER,
  its file named by a TITLE), `manrel` (ADD_EMPLOYEE at the terminal,
  NEW_SALARY, PRINT_DATA), `manpart` (COPY_TO_RELATIVE, PRINT_PART), and
  `manidx` (the STATE_FILE fragments, BAD_RECORD, 16.5.2's ON-unit, UG
  7.2.5), the indexed inventory and relative files the plan names. The
  manual's own inconsistencies, recorded beside A.16's: NEW_SALARY's
  SALARY is FIXED DECIMAL(8,2) where ADD_EMPLOYEE's and PRINT_DATA's is
  (6,2) (a record a byte longer); COPY_TO_RELATIVE's MAXIMUM_RECORD_SIZE(38)
  isn't PARTLIST's 36 (its FIXED(31) members FIXED BINARY, VAX-11 PL/I's
  default base); and examples written as programs of their own, combined
  in one, need an EXTERNAL file's declarations to agree, so one is made
  INTERNAL. `TestPLIFortranShare` (internal/console): FORTRAN makes an
  indexed file (INTEGER and CHARACTER*8 keys) and a relative one, PL/I
  reads FORTRAN's records by each key and by number and writes its own,
  FORTRAN reads PL/I's back. Found and fixed: the IR's `fileCell` keyed a
  file's block by its name alone, so an INTERNAL file and an EXTERNAL one
  of one name shared a block; an INTERNAL one's is now its declaration's
  (IR golden `filecells`).
- **2026-12-01:** Subtask 10, close-out. PLI-MANUAL.md's chapter 11 (record
  files and their opening, the four statements, keys and the OPTIONS,
  KEY, record IDs and fixed control and block I/O, ENVIRONMENT's table,
  sharing, the built-in subroutines and PLI_FILE_DISPLAY, the errors),
  its example `partfile` (a new corpus program, its output worked by
  hand); chapter 9's FILE VARIABLE and ONCODE, 10.1's ENVIRONMENT, 14's
  modules, build, and routines, and 17's choices brought up to date.
  PLI-INTERNALS.md's section 13. HELP PLI's new Record_IO topic, its
  GOVAX$PLIRTL list, and its description and example message, which
  still showed READ as not implemented. A new IR golden, `environ.pli`
  (a declaration's list in the file block, an OPEN's and a CLOSE's in
  the frame), checked by hand against A.7's numbering. PLIRTL_RECORD's
  header comment said the OPTIONS argument was still to come; corrected
  (the image is unchanged).

## Where things stand

The phase is done. Left for later, each where it belongs:

- **Phase 130**: govax's other PL/I definition modules and PLISYSDEF.TLB;
  this phase made `internal/pli/sysdef` with PLI_FILE_DISPLAY alone
  (A.12).
- **Not implemented**: a computed Boolean in an OPEN's or a CLOSE's
  ENVIRONMENT list (a constant only); BIT and picture KEYTO variables.
- **Accepted, not honored**: MULTIBLOCK_COUNT, MULTIBUFFER_COUNT,
  READ_AHEAD, READ_CHECK, WRITE_BEHIND, WRITE_CHECK, DEFERRED_WRITE, and
  RETRIEVAL_POINTERS set RMS's fields, which govax's RMS doesn't use;
  SPOOL has no print queue; the tape options are ignored (non-goals).
- **Phase 137's VMS round**, govax's choices unconfirmed (no VAX-11 PL/I
  to probe, and the User's Guide's even pages lost): OWNER_GROUP's,
  MULTIBUFFER_COUNT's, and EXTENSION_SIZE's ranges (A.7); a declaration's
  option values (constants, whole STATIC or EXTERNAL variables, A.8); a
  stream file ignoring record-only options (A.13); the implicit open's
  attributes beside a declared UPDATE or DIRECT (A.2); REWRITE's and
  DELETE's KEY required for DIRECT (A.2); MATCH options for one
  statement (A.4); a keyed READ past a fixed-length file's end as KEY
  with RMS$_EOF (A.4); KEY's default reported as fatal (A.6); ONKEY's
  text (A.6); the record ID array's layout (A.5); PLI_FILE_DISPLAY's
  layout, FILE_ID's, and its BIT(1) ALIGNED members (A.12); SPACEBLOCK's
  CONBLOKIO (A.11).
- **The manuals' inconsistencies** the examples meet (A.16, subtask 9's
  entry): NEW_SALARY's SALARY precision, COPY_TO_RELATIVE's record size,
  ORDER_PARTS's REWRITE without KEY; the programs follow what the rest
  of the manual says.
- **GET DATA** (the author's request, 2026-12-01): not VAX-11 PL/I's, to
  be planned as a phase of its own after this one.

# Part A — the survey (2026-12-01)

What PL/I's record I/O must do, from the 1983 manual (*Programming in
VAX-11 PL/I*: chapter 18; 16.1.2.2, 16.3 to 16.5 and Tables 16-4 to
16-8; chapter 15's KEY; 19's ONKEY; cited by section) and the 1980
*VAX-11 PL/I User's Guide* (UG: chapters 5 to 13, Appendix C), with the
*OpenVMS RMS Reference Manual* (RMS) where they lean on it and IBM's
*Enterprise PL/I Language Reference* where none settles a rule, each such
use marked **IBM**. Where the 1983 manual and the UG differ, the 1983
manual is later and wins, as PHASE-119 settled. The UG's scan lacks
many even-numbered pages (the log lists them); what they held is
inferred from the 1983 manual's tables and RMS, and marked. There is no
VAX-11 PL/I to run and PLIRTL's entry points are off limits, so there is
no probe: what the manuals leave open is govax's choice, marked
*unconfirmed*, for the VMS round (Phase 137) to list.

## A.1 Where earlier phases left record I/O

- **The parser** (Phase 121, `parse/io.go`) reads READ, WRITE, REWRITE,
  and DELETE as `ast.RecordIO`: the keyword and its `Option`s, OPTIONS'
  list among them, each option a name with an argument or a list.
- **sema** (`sema/statements.go`) checks each record statement's options
  against `ioOptions` (FILE, INTO, SET, KEY, KEYTO, FROM, KEYFROM,
  OPTIONS; BADOPTION, DUPOPTION, ONEARG, NOFILE), checks the file, and
  reports the statement NOTIMPL ("the READ statement"). Declarations'
  attributes are parsed with their conflicts (Phase 121); ENVIRONMENT's
  options are kept as `ast.Option`s, of which DEFAULT_FILE_NAME and
  IGNORE_LINE_MARKS are taken, as constants in a declaration, any
  expression in an OPEN (Phase 128, `files.go`). CLOSE's ENVIRONMENT is
  read and dropped.
- **The file block** (Phase 128, A.2): the FCB's cell, the declared
  attributes (the `File` bits, RECORD, SEQUENTIAL, DIRECT, KEYED, UPDATE
  among them), the ENVIRONMENT bits (two), the name, DEFAULT_FILE_NAME.
  **The FCB** (`plirtl_file.mar`): the merged attributes, flags, the
  line's state, the FAB, RAB, NAM, the expanded name, the title, the
  default name. OPEN merges, implies, and defaults all of Table 16-2,
  record attributes included, and checks the conflicts; a RECORD file
  is then opened as a stream file would be (sequential, variable, `$OPEN`
  or `$CREATE`), and GET or PUT on it is ERROR with PLI$_NOTSTREAM.
- **Conditions** (Phase 127): KEY is one of PL/I's conditions, its
  ON-units matched by the file cell; `PLIG$SIGNAL_FILE` carries the key
  (S_KEY) for ONKEY, which returns it (255 characters at most); ONCODE
  gives a file condition's cause. KEY's default, in a program with a
  main procedure, is ERROR with KEY's severity (Phase 127's A.10, rule
  4); its ON-unit's normal return goes on after the statement (A.4's
  table).
- **PLIMSG's values** (Phase 127's probe, `vmsdef/plimessages.go`):
  every message the record statements and ENVIRONMENT need is there with
  its value (A.15); the texts are govax's.
- **RMS** (`internal/rms`): sequential, relative, and indexed files;
  keyed access to a fixed-length sequential file (`keyed.go`); RFA
  access; `$DELETE`, `$UPDATE`, `$FIND`, `$REWIND`, `$FLUSH`, `$EXTEND`,
  `$DISPLAY`, `$READ`, `$WRITE`, `$TRUNCATE`; record locks in the lock
  database (`recordlock.go`: RLK, ULK, WAT, NLK, RRL, REA); sharing
  (`sharing.go`); FOP's CIF, MXV, SUP, CTG, CBT, TMP, TMD, DLT, NAM;
  XABKEY, XABPRO, XABDAT, XABFHC, XABSUM, XABALL, XABRDT; KGE and KGT on
  indexed files; RAB$L_BKT the record number of a relative file's
  sequential `$GET` or `$FIND` (RMS Tables RMS-36's kind). Gaps: A.17.
- **The corpus runner** (`TestPLIPrograms`) types `name.in` and TYPEs
  the files `name.type` lists; it can't make an indexed file first.

## A.2 The record statements (18.1)

**Positions** (18.1's start): an open record file has a **next record**
(SEQUENTIAL INPUT or UPDATE: what a READ without KEY reads; may be the
end of the file) and a **current record** (UPDATE: what REWRITE and
DELETE without KEY act on; may be undefined). At open the current record
is undefined and the next the first (or the end). A sequential READ
makes the record read current and the one after it next. A keyed
statement (KEY or KEYFROM) on record X:

| Statement | Current | Next |
|---|---|---|
| READ | X | X+1 |
| WRITE | X | X+1 |
| REWRITE | X | X+1 |
| DELETE | undefined | X+1 |

These are RMS's own stream context after `$GET`, `$PUT`, `$UPDATE`, and
`$DELETE` by key, so GOVAX$PLIRTL keeps only "is there a current record"
(for NOCURREC) and the SET buffer.

**READ FILE(f) {INTO(v) | SET(p)} [KEY(e) | KEYTO(v)] [OPTIONS(...)]**
(18.1.1). The file must be INPUT or UPDATE; an implicit open adds RECORD
and, without UPDATE, INPUT.

- **INTO(v)**: v byte-addressable (not an unaligned bit string). A
  scalar CHARACTER VARYING v without SCALARVARYING takes the record as a
  string: shorter is fine, longer is truncated and ERROR. Any other v
  takes the record's bytes into its storage: if the sizes differ, what
  fits is copied and ERROR is signaled. With SCALARVARYING a VARYING v
  takes the record as its whole storage, the length word first (UG
  6.2.43), and a record whose length isn't the storage's is ERROR.
- **SET(p)**: the record is read into a buffer PL/I owns, and p is set
  to it. The buffer lasts until the next operation on the file, and a
  REWRITE without FROM writes it back. GOVAX$PLIRTL's buffer is the FCB's
  record buffer (A.14).
- **KEY(e)**: the file must be KEYED; e computational, converted to the
  key's type (A.4). No record, or a key that won't convert: KEY.
- **KEYTO(v)**: the file must be KEYED SEQUENTIAL; v computational, not
  an unaligned bit string (or an aggregate of them); the read record's
  key converted to v's type (A.4). KEYTO and KEY conflict.
- **OPTIONS**: FIXED_CONTROL_TO, INDEX_NUMBER, MATCH_GREATER,
  MATCH_GREATER_EQUAL, RECORD_ID, RECORD_ID_TO (A.4, A.5).
- At the end of the file a sequential READ is ENDFILE. "If any error
  occurs other than an incorrect record size, the current record becomes
  undefined and the next record remains as it was."
- **A size error's ON-unit** (15's ERROR names "a READ statement whose
  target is too small" as a case where the program goes on): a normal
  return from an ERROR ON-unit for a record's size goes on after the
  statement, the data moved. *Recommended*: the RTL signals that ERROR
  continuably, unlike Phase 127's other run-time ERRORs.

**WRITE FILE(f) FROM(v) [KEYFROM(e)] [OPTIONS(...)]** (18.1.2). The
file must be OUTPUT (SEQUENTIAL, or KEYED with KEYFROM) or KEYED UPDATE;
an implicit open adds RECORD, OUTPUT, SEQUENTIAL. A scalar VARYING v
without SCALARVARYING writes its current value; anything else its whole
storage. A v that doesn't fit the record size: what fits is written and
ERROR. **KEYFROM** is required for a KEYED file and invalid otherwise
(NOKEY; IBM agrees): a relative file's (or fixed-length sequential
file's) record number; an indexed file's **primary key**, which PL/I
writes into the record's key field (18.1.2: "PL/I inserts the key value
specified into the correct key field in the record") and which resets
the current index to 0 (18.4.3). A key already there (REX, DUP) or one
that won't convert: KEY. OPTIONS: FIXED_CONTROL_FROM, RECORD_ID_TO.

**REWRITE FILE(f) [FROM(v) [KEY(e)]] [OPTIONS(...)]** (18.1.3). The
file must be UPDATE; an implicit open adds RECORD, UPDATE. Without FROM
the record is the SET buffer of the READ just before, and the file must
be SEQUENTIAL (NOFROM otherwise). KEY needs FROM. A sequential file's
record must keep its length (RMS's rule). An indexed file's primary key
may not change (KEY; RMS's CHG for an alternate key that may not).
OPTIONS: FIXED_CONTROL_FROM, INDEX_NUMBER, MATCH_GREATER,
MATCH_GREATER_EQUAL, RECORD_ID, RECORD_ID_TO.

- **Is KEY required on a DIRECT file?** 18.1.3 says "This option is
  required if the file has the KEYED or DIRECT attribute", but 18.4.3.3
  rewrites the current record of a KEYED SEQUENTIAL UPDATE file without
  KEY, and 18.3.3.1's ORDER_PARTS rewrites a DIRECT UPDATE file's record
  without it. Table 18-1 says a KEYED SEQUENTIAL UPDATE file allows "any
  record I/O operation", and of DIRECT UPDATE that "READ, WRITE, and
  REWRITE statements specify records randomly by key". **Recommended**:
  KEY required for DIRECT (NOKEY), as IBM; optional for SEQUENTIAL,
  KEYED or not (the current record); ORDER_PARTS as printed is an error.

**DELETE FILE(f) [KEY(e)] [OPTIONS(...)]** (18.1.4). UPDATE; an
implicit open adds RECORD, UPDATE. Relative and indexed files only (a
sequential file's `$DELETE` is RMS's IOP). KEY needs KEYED (and DIRECT
needs KEY, as REWRITE); without KEY the current record. OPTIONS:
FAST_DELETE, INDEX_NUMBER, MATCH_GREATER, MATCH_GREATER_EQUAL, RECORD_ID.

**Implicit opening and UPDATE.** 18.1.2's WRITE adds OUTPUT and
SEQUENTIAL; a file declared UPDATE (or DIRECT) would then conflict. IBM's
table of implied attributes says "INPUT and OUTPUT are default attributes
for READ and WRITE statements only if UPDATE has not been explicitly
declared". **Recommended**: a statement's implied attribute is added
only where no declared attribute of its set is there (UPDATE keeps out
INPUT and OUTPUT; DIRECT keeps out SEQUENTIAL); Phase 128's merge (A.3,
step 1) does this for the stream statements already, unconfirmed.

## A.3 Access modes and organizations (Table 18-1)

| Attributes | Implied | Organizations | Statements |
|---|---|---|---|
| SEQUENTIAL OUTPUT | RECORD | any output device or file but indexed | WRITE, at the end |
| SEQUENTIAL INPUT | RECORD | any | READ in order |
| SEQUENTIAL UPDATE | RECORD | relative, indexed, sequential disk | READ; REWRITE the current (a sequential file's same length); DELETE (relative, indexed) |
| DIRECT OUTPUT | KEYED RECORD | relative, indexed, sequential disk (fixed length) | WRITE by key |
| DIRECT INPUT | KEYED RECORD | relative, indexed, sequential disk | READ by key |
| DIRECT UPDATE | KEYED RECORD | relative, indexed, sequential disk | READ, WRITE, REWRITE by key; DELETE (relative, indexed) |
| KEYED SEQUENTIAL OUTPUT | RECORD | as DIRECT OUTPUT | WRITE by key |
| KEYED SEQUENTIAL INPUT | RECORD | relative, indexed, sequential disk | READ by key or in order |
| KEYED SEQUENTIAL UPDATE | RECORD | relative, indexed, sequential disk | all, but WRITE without a key and DELETE on a fixed-length sequential file |

A statement's checks at run time, each ERROR with `-PLI-I-IOERROR`,
`-PLI-I-FILENAME`, and the cause (Phase 128's A.14 shape, 16.5.3's
example):

| Case | Cause |
|---|---|
| a record statement on a STREAM file | PLI$_NOTREC |
| READ on an OUTPUT file | PLI$_READOUT |
| WRITE on an INPUT file | PLI$_WRITEIN |
| REWRITE or DELETE on a file not UPDATE | PLI$_NOTUPDATE |
| KEY, KEYFROM, KEYTO on a file not KEYED | PLI$_NOTKEYD |
| KEYTO on a file not SEQUENTIAL | PLI$_NOTSQL |
| DIRECT without KEY, KEYED WRITE without KEYFROM | PLI$_NOKEY |
| REWRITE without FROM and no SET buffer | PLI$_NOFROM |
| REWRITE or DELETE without KEY and no current record | PLI$_NOCURREC |
| keyed access to an organization without keys (a variable-length sequential file) | PLI$_INVFORGKEY |
| INDEX_NUMBER on a file not indexed | PLI$_NOTINDEXED |
| an index that isn't the file's | PLI$_INVINDNUM |
| RECORD_ID or RECORD_ID_TO without RECORD_ID_ACCESS | PLI$_RECID |
| a record's size not the target's or the record's | PLI$_RECORD |
| RMS fails on the record otherwise | PLI$_RMSR, then RMS's message |

The 16.5.3 example (`-PLI-I-NOTKEYD` after IOERROR and FILENAME) is
the shape. sema reports what a declaration or OPEN in sight makes
certain (A.18).

**Opening an existing file** checks its organization against the
attributes (16.1.2.2: "If any incompatibilities exist, the UNDEFINEDFILE
condition is signaled"): KEYED on a variable-length sequential file
(INVFORGKEY), DIRECT OUTPUT on one, ENVIRONMENT(INDEXED) on a file that
isn't (NOTINDEXED), SEQUENTIAL OUTPUT on an indexed file (it would be
created anew, so: an indexed file is never OUTPUT). *Recommended* list;
the manual gives the rule, not the cases.

## A.4 Keys (Table 18-2, 18.1.5, UG 9.2.2, 12.3, Appendix A)

- **A relative file, or a sequential disk file with fixed-length
  records**: the key is the record number, FIXED BINARY(31); e converted
  to it (Appendix A's arithmetic conversions, a fraction truncated; a
  character string as a number). Not positive, or not a number: KEY with
  ONCODE RMS$_KEY (UG 11.3.3: "a key value is invalid, for example, if
  it is not an integer"); past the maximum record number: KEY with
  RMS$_MRN; WRITE to an occupied cell: KEY with RMS$_REX; no such record:
  KEY with RMS$_RNF. A sequential READ's KEYTO is RAB$L_BKT, the record
  number RMS sets for a relative file read in sequence (RMS Table RMS-36).
- **An indexed file**: the key is the current index's field, its type
  from the file's XABKEY (read at open by `$DISPLAY` with an XABKEY per
  key, or an XABSUM for the count):

| RMS type | FDL | PL/I | e converted to |
|---|---|---|---|
| STG | STRING n | CHARACTER(n), 1 ≤ n ≤ 255 | CHARACTER(n), by assignment (padded with blanks, truncated) |
| IN2, IN4 | INT2, INT4 | FIXED BINARY(15), (31) | that type; out of range KEY (RMS$_KEY) |
| BN2, BN4 | BIN2, BIN4 | FIXED BINARY(15), (31) | that type, the bits as unsigned (footnote 2: only the collating differs) |
| PAC | DECIMAL n | FIXED DECIMAL(p), 1 ≤ p ≤ 16 | FIXED DECIMAL(2n−1,0) for n bytes |

  RMS-32's IN8, BN8, and the descending and collated types aren't in
  Table 18-2: a file with one is UNDEFINEDFILE (INVDATYP), *recommended*.
  **A segmented string key** (footnote 1): e is converted to a string of
  the segments' total length and laid over them in order.
  **KEYTO** converts the record's key bytes (at the current index's
  position and size) from the key's type to v's; ONKEY gives e as text
  (A.6).
- **MATCH_GREATER, MATCH_GREATER_EQUAL** (18.1.5): RAB$V_KGT and
  RAB$V_KGE, for a relative or indexed file, with KEY; they conflict.
  The 1983 manual: "remains in effect only for the current statement";
  UG 7.2.7: "remains in effect for all subsequent keyed accesses ...
  until overridden". **The 1983 manual wins**: one statement.
- **INDEX_NUMBER(n)**, the statement's option (18.1.5): RAB$B_KRF, with
  KEY, on an indexed file; it becomes the **current index** for this and
  every later operation (sequential READs follow it) until another
  INDEX_NUMBER, a WRITE (which resets it to 0), or a RECORD_ID (which
  resets it to 0). ENVIRONMENT(INDEX_NUMBER(n)) sets the first current
  index at open. An index the file hasn't is ERROR INVINDNUM.
- **Duplicates and changes** (UG 12.3.4): a WRITE or REWRITE making a
  duplicate in an index that forbids them is KEY with RMS$_DUP; a
  REWRITE changing a key that may not change is KEY with RMS$_CHG
  (*recommended*: CHG's ONCODE is RMS's status, as DUP's). A null key
  value leaves the record out of that index (RMS's own).
- **FAST_DELETE** (18.1.5, UG 7.2.2): RAB$V_FDL on the DELETE, indexed
  files only.

## A.5 Record IDs and fixed control (18.1.5, UG 6.2.20, 6.2.39, 7.2.3)

- **RECORD_ID(v)**, **RECORD_ID_TO(v)**: v a connected
  (2) FIXED BINARY(31). RECORD_ID reads (rewrites, deletes) by RFA
  (RAB$B_RAC = RFA) and conflicts with KEY; RECORD_ID_TO stores the
  record's RFA after a READ, WRITE, or REWRITE. Both need
  RECORD_ID_ACCESS (PLI$_RECID). On an indexed file RECORD_ID resets the
  current index to 0. **Layout**, govax's: the RFA's longword (RFA0, the
  block number) in element 1 and its word (RFA4) zero-extended in element
  2, *unconfirmed*. The UG's example spells the read form
  `RECORD_ID_FROM`; the 1983 manual's syntax and option lists say
  `RECORD_ID`. *Recommended*: RECORD_ID, with RECORD_ID_FROM accepted as
  its older spelling.
- **FIXED_CONTROL_SIZE(n)** (ENVIRONMENT): RFM=VFC with FSZ n (0 to 255,
  0 meaning 2); relative and sequential files with variable-length
  records; conflicts with BLOCK_IO, INDEXED, STREAM, UPDATE.
  **FIXED_CONTROL_SIZE_TO(v)**: the FSZ of a file opened.
  **FIXED_CONTROL_FROM(e)** on WRITE and REWRITE: the record's control
  (RAB$L_RHB), its length the FSZ (ERROR, FXCSIZ, otherwise); without it,
  zeros (UG 6.2.20). **FIXED_CONTROL_TO(v)** on READ: the control into v,
  its length the FSZ. Phase 128 taught RMS's sequential `$PUT` and `$GET`
  RAB$L_RHB; relative files had it.
- **PRINTER_FORMAT** (UG 6.2.36, Table 6-2): RAT=PRN, FSZ 2 by default
  (2 to 6), relative or sequential; conflicts with STREAM,
  CARRIAGE_RETURN_FORMAT, FIXED_LENGTH_RECORDS, BLOCK_IO. The control
  bytes are the program's, through FIXED_CONTROL_FROM (the UG's Sample
  Program 6-1).

## A.6 The KEY condition, ONKEY, and ONCODE (15, 16.5, 18.3.3.3, 18.4.3.4, UG 11.3.3, 12.4.5)

**KEY(f)** is signaled "during an operation on a keyed file when an
error occurs in processing a key": a record not found, a key that won't
convert, a key not correctly given, a record number past the maximum, a
duplicate where none may be. Its ON-unit's normal return goes on after
the statement (15's KEY). Unhandled, KEY's default is ERROR (Phase 127's
A.10), reported with IOERROR, FILENAME, and the cause. *Recommended*:
the RTL signals KEY with fatal severity, as Phase 128 signals
UNDEFINEDFILE (`%PLI-F-UNDFILE`), so that unhandled it is reported and
ends the image, as 16.5.3's example's error does; unconfirmed.

**ONCODE in a KEY ON-unit** is RMS's status: RMS$_RNF, RMS$_DUP,
RMS$_REX, RMS$_MRN, RMS$_KEY, RMS$_CHG (16.5.2's, 18.3.3.3's, UG
11.3.3's and 12.4.5's ON-units test the first five by GLOBALREF VALUE
names). Which RMS statuses are KEY, *recommended*:

| RMS status | Condition |
|---|---|
| RNF, DUP, REX, MRN, KEY, KSZ, CHG, RFA (a record ID that isn't) | KEY |
| EOF on a sequential READ | ENDFILE |
| RLK | ERROR (UG 13.2.3) |
| anything else on a record | ERROR, PLI$_RMSR |

**ONKEY()** (19's ONKEY): "the key value that caused the KEY condition";
usable in KEY, ENDFILE, and UNDEFINEDFILE ON-units and in an ERROR
ON-unit reached by KEY's default; a varying character string, the null
string elsewhere or after a SIGNAL. *govax's choice*: the key expression
converted to CHARACTER by Appendix A (a number's leading blanks dropped),
at most 255 characters (Phase 127's `ONKEY_MAX`); for a KEYTO's READ that
reached the end, the null string. Phase 127's PLIG$SIGNAL_FILE takes the
key text already.

**ONFILE()** as Phase 128. A **FILE VARIABLE in a condition** (ON
KEY(v), REVERT, SIGNAL), which Phase 128 left, comes with KEY (subtask 3):
the ON statement reads v's file block when it runs.

## A.7 The ENVIRONMENT options (Table 16-4, UG chapter 6, Appendix C)

**How they're written** (UG 6.1.1): an option with an argument takes an
expression (a value) or a variable reference (where a value is returned
or a date read); every other option a Boolean, `OPTION` meaning
`OPTION('1'B)`. They may appear in the file's declaration and its OPEN;
BATCH, DELETE, REWIND_ON_CLOSE, SPOOL, and TRUNCATE also in CLOSE
(16.1.3: "No other ENVIRONMENT options are valid"). **Create**-time
options are ignored when an existing file is opened (UG 6.1.2); an option
for a device it doesn't apply to is ignored (6.1.4); conflicting options,
or different values given for one option in the declaration and the
OPEN, are UNDEFINEDFILE (6.1.5), with ONCODE the cause (PLIMSG's
CONENVOPT, CONAPPSUP, CONPRTFRM, CONPRINTCR, CONFIXLEN, CONBLOKIO,
NOSHARE, CREINDEX, the INV... range errors). sema reports what it sees
in one declaration or one OPEN (A.18).

The table (Table 16-4's columns; **When**: C create, O open, U update,
X close; **I/O**: R record, S stream). The RMS column is Appendix C's
for the rows on C-1 and C-3; the rows C-2 held (EXTENSION_SIZE ... SYSTEM_
PROTECTION) are govax's reading of RMS, marked †. **govax**: *applied*,
*accepted* (set in RMS's block, which govax's RMS ignores, or recorded
for DISPLAY), or *ignored* (tape).

| Option | When | I/O | Default | Type | RMS | govax |
|---|---|---|---|---|---|---|
| APPEND | C O | R S | off | BIT(1) | RAB ROP=EOF; FAB FOP=CIF, not MXV, NEF, SUP | applied |
| BATCH | C O X | R S | off | BIT(1) | FOP=SCF | applied (A.17) |
| BLOCK_BOUNDARY_FORMAT | C | R S | off | BIT(1) | RAT=BLK | applied |
| BLOCK_IO | C O | R | off | BIT(1) | FAC=BIO | applied |
| BLOCK_SIZE(e) | C | R S | mount's | FIXED BIN(31) | BLS | ignored (tape) |
| BUCKET_SIZE(e) | C | R | RMS's | FIXED BIN(31), 0 to 32 | BKS | applied |
| CARRIAGE_RETURN_FORMAT | C | R | on | BIT(1) | RAT=CR | applied |
| CONTIGUOUS | C | R S | off | BIT(1) | FOP=CTG | applied |
| CONTIGUOUS_BEST_TRY | C | R S | off | BIT(1) | FOP=CBT | applied |
| CREATION_DATE(v) | C | R S | now | BIT(64) ALIGNED | XABDAT CDT | applied |
| CURRENT_POSITION | C O | R S | off | BIT(1) | FOP=POS | ignored (tape) |
| DEFAULT_FILE_NAME(e) | C O | R S | '.DAT' | CHAR(128) | DNM | Phase 128 |
| DEFERRED_WRITE | C O | R | off | BIT(1) | FOP=DFW | accepted |
| DELETE | C O X | R S | off | BIT(1) | FOP=DLT | applied |
| EXPIRATION_DATE(v) | C | R S | creation | BIT(64) ALIGNED | XABDAT EDT | applied |
| EXTENSION_SIZE(e) | C O | R S | RMS's | FIXED BIN(31) | DEQ | applied |
| FILE_ID(v) | O | R S | | (6) FIXED BIN(31) | NAM FID, FOP=NAM † | applied |
| FILE_ID_TO(v) | C O | R S | | (6) FIXED BIN(31) | NAM FID † | applied |
| FILE_SIZE(e) | C | R S | | FIXED BIN(31) | ALQ † | applied |
| FIXED_CONTROL_SIZE(e) | C | R | off | FIXED BIN(31) | RFM=VFC, FSZ † | applied |
| FIXED_CONTROL_SIZE_TO(v) | O | R | | FIXED BIN(31) | FSZ † | applied |
| FIXED_LENGTH_RECORDS | C | R | off | BIT(1) | RFM=FIX † | applied |
| GROUP_PROTECTION(e) | C | R S | process's | CHAR(4) | XABPRO PRO † | applied |
| IGNORE_LINE_MARKS | C O | S | off | BIT(1) | none | Phase 128 |
| INDEX_NUMBER(e) | C O | R | 0 | FIXED BIN(31) | RAB KRF † | applied |
| INDEXED | C O | R | off | BIT(1) | ORG=IDX † | applied (a check; CREINDEX) |
| INITIAL_FILL | O | R | off | BIT(1) | ROP=LOA † | applied |
| MAXIMUM_RECORD_NUMBER(e) | C | R | 0 | FIXED BIN(31) | MRN † | applied |
| MAXIMUM_RECORD_SIZE(e) | C | R | 512, 510, 480 | FIXED BIN(31) | MRS † | applied |
| MULTIBLOCK_COUNT(e) | C O | R | RMS's | FIXED BIN(31), 0 to 127 | RAB MBC † | accepted |
| MULTIBUFFER_COUNT(e) | C O | R | RMS's | FIXED BIN(31) | RAB MBF † | accepted |
| NO_SHARE | C O | R | footnote 2 | BIT(1) | SHR=NIL † | applied |
| OWNER_GROUP(e) | C | R S | process's | FIXED BIN(31) | XABPRO UIC † | applied |
| OWNER_MEMBER(e) | C | R S | process's | FIXED BIN(31), 0 to 255 | XABPRO UIC † | applied |
| OWNER_PROTECTION(e) | C | R S | process's | CHAR(4) | XABPRO PRO † | applied |
| PRINTER_FORMAT | C | R | off | BIT(1) | RAT=PRN † | applied |
| READ_AHEAD | O | R S | on | BIT(1) | ROP=RAH † | accepted |
| READ_CHECK | C O | R S | off | BIT(1) | FOP=RCK † | accepted |
| RECORD_ID_ACCESS | C O | R | off | BIT(1) | none (RAC=RFA allowed) † | applied (a PL/I check) |
| RETRIEVAL_POINTERS(e) | C O | R S | volume's | FIXED BIN(31), −1 to 127 | RTV † | accepted |
| REWIND_ON_CLOSE | C O X | R S | off | BIT(1) | FOP=RWC † | ignored (tape) |
| REWIND_ON_OPEN | C O | R S | on | BIT(1) | FOP=RWO † | ignored (tape) |
| SCALARVARYING | C O | R | off | BIT(1) | none | applied (A.2) |
| SHARED_READ | C O | R | footnote 3 | BIT(1) | SHR=GET † | applied |
| SHARED_WRITE | C O | R | off | BIT(1) | SHR=GET,PUT,UPD,DEL † | applied |
| SPOOL | C O X | R S | off | BIT(1) | FOP=SPL † | accepted (no print queues) |
| SUPERSEDE | C | R S | off | BIT(1) | FOP=SUP † | applied |
| SYSTEM_PROTECTION(e) | C | R S | process's | CHAR(4) | XABPRO PRO † | applied |
| TEMPORARY | C | R S | off | BIT(1) | FOP=TMP | applied |
| TRUNCATE | C U X | R S | off | BIT(1) | FOP=TEF | applied (A.17) |
| WORLD_PROTECTION(e) | C | R S | process's | CHAR(4) | XABPRO PRO | applied |
| WRITE_BEHIND | C U | R S | off | BIT(1) | ROP=WBH | accepted |
| WRITE_CHECK | C U | R S | off | BIT(1) | FOP=WCK | accepted |

Footnotes: 1, MAXIMUM_RECORD_SIZE's default is 512 for a sequential file
with fixed-length records, 510 with variable-length, 480 for a relative
file, each less the fixed control's size (UG 6.2.29). 2, NO_SHARE is off
for INPUT, on for OUTPUT and UPDATE. 3, SHARED_READ is on for INPUT, off
otherwise. So a file opened without sharing options is SHR=GET for input
and SHR=NIL otherwise, which Phase 128's prototype FAB (SHR=GET) has for
input already.

The rules the UG's pages keep (the even pages lost, the odd ones' rules):

- **Ranges**, each UNDEFINEDFILE with its PLIMSG cause: BUCKET_SIZE 0 to
  32 (INVBKTSIZ); FIXED_CONTROL_SIZE 0 to 255 (INVFXCSIZ);
  MAXIMUM_RECORD_SIZE 0 to the organization's largest (UG 6.2.29:
  32,767 sequential; relative 16,383 fixed, 16,381 variable; indexed
  16,362 and 16,360; less the control's size) (INVMAXREC);
  MULTIBLOCK_COUNT 0 to 127 (INVMLTBLK); MULTIBUFFER_COUNT (INVMLTBUF,
  *govax*: 0 to 127, as RMS's MBF); RETRIEVAL_POINTERS −1 to 127
  (INVRTVPTR); OWNER_MEMBER 0 to 255 (INVOWNMEM); OWNER_GROUP (INVOWNGRP,
  *govax*: 0 to 255 too, a UIC's group being a byte in XABPRO$W_GRP's
  practice); EXTENSION_SIZE (INVEXTSIZ, *govax*: 0 to 65535, DEQ's
  word); BLOCK_SIZE (INVBLKSIZ, accepted only to be ignored).
- **Protection** (UG 6.2.23, 6.2.51, 13.1.2): one to four of R, W, E, D,
  either case, repeats allowed; anything else UNDEFINEDFILE (INVPROT).
  Any protection option given makes the categories not given **no
  access**; none given, the process's default protection.
- **Conflicts** the UG names: BLOCK_BOUNDARY_FORMAT with BLOCK_IO (and an
  MRS under 512); CARRIAGE_RETURN_FORMAT with PRINTER_FORMAT, BLOCK_IO,
  and PRINT; CONTIGUOUS_BEST_TRY wins over CONTIGUOUS; FILE_ID with
  TITLE, DEFAULT_FILE_NAME, FILE_ID_TO; FIXED_CONTROL_SIZE with BLOCK_IO,
  INDEXED, STREAM, UPDATE; INDEXED with APPEND, BATCH, BLOCK_IO,
  FIXED_CONTROL_SIZE, MAXIMUM_RECORD_NUMBER, PRINTER_FORMAT, PRINT;
  PRINTER_FORMAT with STREAM, CARRIAGE_RETURN_FORMAT,
  FIXED_LENGTH_RECORDS, BLOCK_IO; RECORD_ID_ACCESS with BLOCK_IO;
  SCALARVARYING with STREAM; SHARED_WRITE (or SHARED_READ) with
  NO_SHARE; TEMPORARY with TITLE and DEFAULT_FILE_NAME; IGNORE_LINE_MARKS
  with RECORD, OUTPUT, UPDATE; APPEND with SUPERSEDE (PLIMSG's
  CONAPPSUP). SHARED_READ with SHARED_WRITE is SHARED_WRITE.
- **DELETE and SPOOL**, once on in an opening, can't be turned off by
  the CLOSE (UG 6.2.14, 6.2.46).
- **TEMPORARY** (UG 6.2.49): no directory entry; reopened only by
  FILE_ID (UG 6.2.17), so FILE_ID_TO goes with it.
- **APPEND** (16.1.2.2, 18.2.1): OUTPUT accesses the existing file at its
  end (CIF, so it is made if there's none), else a new version.
- **SUPERSEDE** (UG 10.1.2): the version named is replaced.

## A.8 How ENVIRONMENT reaches GOVAX$PLIRTL

- **An option list as data.** Each option has a number (its row of A.7's
  table, in `plirtl_env.mar` and sema alike); a list is longwords: the
  option's number and its value's kind (Boolean, integer, string,
  variable), then its value (the Boolean or integer), a string's
  descriptor's address, or a variable's address. The declaration's list
  is in the file's description (Phase 128's block grows a pointer to it,
  A.14); an OPEN's and a CLOSE's are built in the caller's frame and
  passed (`PLIG$OPEN`'s environment argument becomes the list's address,
  Phase 128's two bits kept in it as their options).
- **Expressions.** An OPEN's and a CLOSE's options take any expression,
  evaluated when the statement runs. A declaration's, which have no
  place to run (a file is opened implicitly anywhere, in any module),
  take constants and references to variables whose storage is static
  (STATIC, EXTERNAL; their address in the list), which the open reads
  then; anything else is reported (ENVEXPR, new). The UG's page saying
  what VAX-11 PL/I allowed (6-2) is lost; *govax's rule, unconfirmed*.
  Phase 128's declaration rules (DEFAULT_FILE_NAME a string constant,
  IGNORE_LINE_MARKS a constant) fold into it.
- **The RTL's table** (`plirtl_env.mar`), Appendix C as data: per
  option, its name (for messages and DISPLAY), when it applies (C, O, U,
  X), its I/O types, its block (FAB, RAB, XABPRO, XABDAT, NAM, none) and
  field offset and size or bit, its range, the conflicts. OPEN merges the
  declaration's list and the OPEN's (a Boolean given both ways or a value
  given twice differently is CONENVOPT), checks, then sets the blocks
  before `$CREATE` or `$OPEN` and applies the open-time ones (INDEX_NUMBER,
  INITIAL_FILL, the RAB's) at `$CONNECT`; it stores the `_TO` variables
  after. CLOSE's list applies at `$CLOSE` (FOP's DLT, SPL, SCF, TEF).
- **The FCB keeps** the merged options' values for DISPLAY (A.12).

## A.9 Opening a record file (16.1.2.2, 18.2.1, 18.3.2, UG 9, 10, 11)

- **Access or create.** INPUT and UPDATE access an existing file
  (`$OPEN`, FAC GET, or GET PUT UPD DEL); OUTPUT creates one (`$CREATE`,
  FAC PUT) on a mass-storage device, or with APPEND accesses an existing
  one at its end; on another device (the terminal, a mailbox, `NL:`) RMS's
  open of the device. The access or creation is RMS's; PL/I's part is the
  FAB it builds.
- **A new file's organization** (16.1.2.2's "Creating a File"):
  ENVIRONMENT's options if given; else KEYED gives a **relative** file,
  MRS 480, MRN 0; PRINT a sequential VFC file (Phase 128); otherwise a
  **sequential** file of variable-length records, MRS 510.
  FIXED_LENGTH_RECORDS gives RFM=FIX (MRS 512 by default);
  FIXED_CONTROL_SIZE RFM=VFC; INDEXED on a new file is UNDEFINEDFILE with
  PLI$_CREINDEX (A.7). Record files get CR carriage control (UG 9.4) unless
  PRINTER_FORMAT, BLOCK_IO, or the file is PRINT.
- **An existing file's organization** is checked against the attributes
  (A.3); its record format, size, and keys are read from the FAB and
  XABs after `$OPEN` into the FCB: the record buffer's size (MRS, or
  32,767 for 0; a relative file's cell less its overhead), the key types
  (A.4), the FSZ.
- **Position**: the start (RMS's `$CONNECT`), or the end for APPEND
  (ROP=EOF); the current index ENVIRONMENT's INDEX_NUMBER.
- **Failures** are UNDEFINEDFILE as Phase 128's, ONCODE RMS's status or
  PLIMSG's cause.

## A.10 Sharing and record locking (UG 13.2, Table 13-1)

- **File sharing**: NO_SHARE is SHR=NIL, SHARED_READ SHR=GET,
  SHARED_WRITE SHR=GET+PUT+UPD+DEL, the defaults A.7's footnotes give.
  Table 13-1's outcomes are RMS's arbitration (`sharing.go`, Phases 49
  and 88), so they hold without PL/I doing more: an opener refused gets
  UNDEFINEDFILE with ONCODE RMS$_FLK (footnote 2). NO_SHARE needs write
  access to the file (footnote 1), RMS's check.
- **Record locks** (13.2.3, the even page lost but the odd one's rules
  kept): a READ of a record in a file opened OUTPUT or UPDATE locks it,
  until the record is rewritten or deleted, another record of the file
  is read, written, rewritten, or deleted, REWIND is called, or the file
  closed; WRITE, REWRITE, and DELETE lock for their own length. A
  statement reaching a record another process holds is **ERROR with
  ONCODE RMS$_RLK**, not a wait. These are RMS's automatic locking
  without RAB$V_WAT (`recordlock.go`), so GOVAX$PLIRTL sets no locking
  bits; RLK is ERROR (A.6), its cause PLI$_RMSR and RMS's RLK.
- **No locking options**: PLIMSG's RECLOCOPT ("the record locking option
  !AS is invalid") belongs to a later PL/I's READ options (not in the
  1983 manual); the 1983 dialect's OPTIONS lists (18.1.5) are the whole
  set, and anything else is sema's BADOPTION.

## A.11 The file-handling built-in subroutines (16.4, UG chapter 8)

| Subroutine | Not open | RMS | Notes |
|---|---|---|---|
| DISPLAY(f, s) | opened with the declared attributes | `$DISPLAY`, `$GETDVI` | fills `PLI_FILE_DISPLAY` (A.12) |
| EXTEND(f, n) | opened OUTPUT | `$EXTEND` with an XABALL's ALQ n (0: the file's DEQ) | n 0 to 2^32−1, larger as negative ("RMS interprets the number as an unsigned integer") |
| FLUSH(f) | nothing | `$FLUSH` | REWIND and NEXT_VOLUME call it |
| NEXT_VOLUME(f) | opened | none | ERROR, cause RMS$_IOP, *govax's*: no tapes; the UG's NXTVOL accepted as its old name |
| REWIND(f) | opened | `$REWIND` (after `$FLUSH`) | sequential: the first record; relative: the first occupied cell; indexed: the current index's lowest key. A **stream** file (UG 8.5's `ON ENDFILE(F) CALL REWIND(F)`) starts over: ENDFILE, which Phase 128 keeps until CLOSE, is cleared, the line state reset |
| SPACEBLOCK(f, n) | opened with BLOCK_IO | `$SPACE`, RAB$L_BKT n (negative backward) | a file open without BLOCK_IO: ERROR, CONBLOKIO *recommended*; RMS lacks `$SPACE` (A.17) |

They are built-in subroutines (CALL only): sema checks the argument
counts and types (a file; an integer; DISPLAY's second a connected
structure variable), and each is a GOVAX$PLIRTL entry taking the file
block's address. The 1983 manual's NEXT_VOLUME and the UG's NXTVOL are
one subroutine.

## A.12 `PLI_FILE_DISPLAY` (16.4.1, Tables 16-6 to 16-8, UG 8.1)

The structure is BASED and comes from the INCLUDE module
PLI_FILE_DISPLAY in PLISYSDEF; a program ALLOCATEs one and passes it
(16.4.1's example). The manuals give each member's name and type,
not their order or the structure's size; DIGITAL's module is DIGITAL's
text (off limits), so **the layout is govax's**, *unconfirmed*:

```
DECLARE 1 PLI_FILE_DISPLAY BASED,
          /* Table 16-6, in its order */
          2 APPEND BIT(1) ALIGNED, 2 BATCH BIT(1) ALIGNED, ...,
          2 BLOCK_SIZE FIXED BINARY(31), ..., 2 CREATION_DATE BIT(64) ALIGNED, ...,
          2 FILE_ID(6) FIXED BINARY(31), ..., 2 GROUP_PROTECTION CHARACTER(4) VARYING, ...,
          2 WRITE_CHECK BIT(1) ALIGNED,
          /* Table 16-7, in its order */
          2 COLUMN_NUMBER FIXED BINARY(31), 2 DIRECT BIT(1) ALIGNED,
          2 EXPANDED_TITLE CHARACTER(128) VARYING, 2 FILE_ORGANIZATION CHARACTER(3), ...,
          2 UPDATE BIT(1) ALIGNED,
          /* Table 16-8's bits, twice */
          2 DEVICE, 3 ALL BIT(1) ALIGNED, ..., 3 WCK BIT(1) ALIGNED,
          2 SPOOLING_DEVICE, 3 ALL BIT(1) ALIGNED, ..., 3 WCK BIT(1) ALIGNED;
```

Each BIT(1) is ALIGNED (a byte), *govax's*, so GOVAX$PLIRTL stores bytes.
Members, all from the FCB unless said: Table 16-6's options as merged
(an option not given its default; BLOCK_SIZE 0; dates from an XABDAT;
FILE_ID the NAM's FID in elements 1 to 3 and DID in 4 to 6, a word each,
*govax's*, which is what FILE_ID takes back; protections from an
XABPRO as letters; NUMBER_OF_KEYS from an XABSUM; the record attributes
the FAB's after `$DISPLAY`); Table 16-7's attributes, positions, and
FILE_ORGANIZATION ('SEQ', 'REL', 'IDX'); EXPANDED_TITLE the resultant
name (NAM's RSA); FORTRAN_FORMAT RAT=FTN; COLUMN_NUMBER, LINE_NUMBER,
LINESIZE, PAGE_NUMBER, PAGESIZE Phase 128's. DEVICE's bits from
`$GETDVI` DEVCHAR (DEV$V_ALL ... DEV$V_WCK), SPOOLING_DEVICE's zero
(govax spools no device). The UG's Table 8-2 says BLOCK_BOUNDARY_FORMAT
means "Records can cross block boundaries", the 1983 Table 16-6 "cannot":
the 1983 meaning, the option's own.

**Where the module lives**: `%INCLUDE PLI_FILE_DISPLAY;` searches
`/LIBRARY`, PLI$LIBRARY, PLISYSDEF.TLB, then govax's own modules (Phase
122's step 4, "none yet"). This phase makes `internal/pli/sysdef` with
this one module, *ahead of* Phase 130's others; Phase 130 adds the rest
and the `.TLB`.

## A.13 Stream files and ENVIRONMENT (the open question)

Table 16-4's "Valid I/O Types" column says which options a stream file
takes (A.7's I/O column): APPEND, BATCH, BLOCK_BOUNDARY_FORMAT,
CONTIGUOUS and CONTIGUOUS_BEST_TRY, the dates, DEFAULT_FILE_NAME, DELETE,
EXTENSION_SIZE, FILE_ID and FILE_ID_TO, FILE_SIZE, IGNORE_LINE_MARKS
(stream only), the owner and protection options, READ_AHEAD, READ_CHECK,
RETRIEVAL_POINTERS, the tape options, SPOOL, SUPERSEDE, TEMPORARY,
TRUNCATE, WRITE_BEHIND, WRITE_CHECK. **Recommended**: the conflicts the
UG names (SCALARVARYING, PRINTER_FORMAT, FIXED_CONTROL_SIZE with STREAM;
CARRIAGE_RETURN_FORMAT with PRINT) are UNDEFINEDFILE; another
record-only option on a stream file is ignored, as 6.1.4 ignores an
option on a device it doesn't apply to; *unconfirmed*. A stream file's
applied options go through the same table and blocks as a record file's
(subtask 5 replaces Phase 128's two bits).

## A.14 The FCB and the statement calls (Decision 12)

Decision 12: "Record I/O statements are a call each, with a control
block."

- **The file block** grows a longword: the address of the declaration's
  ENVIRONMENT list (0 for none). Phase 128's E_ bits stay for the stream
  options it reads.
- **The FCB** grows: the organization; the record format, MRS, FSZ; the
  record buffer (for INTO's copy and SET's buffer: MRS, or the largest
  for 0) and the SET flag ("a buffer is outstanding"); the current-record
  flag; the current index; the key count and each key's type, position,
  and size (for KEY, KEYFROM, KEYTO: an XABKEY's few bytes each, read
  at open); the ENVIRONMENT values merged (A.8); an XABPRO, XABDAT,
  XABSUM, XABALL on the FAB's chain as an option needs them.
- **The calls**, one entry per statement: `PLIG$READ`, `PLIG$WRITE`,
  `PLIG$REWRITE`, `PLIG$DELETE` (`plirtl_record.mar`), each `(file,
  control, data, key, keyto, options)`: the file block's address; a
  longword of flags (INTO or SET, KEY, KEYTO or KEYFROM, FROM, OPTIONS
  given, MATCH_GREATER, MATCH_GREATER_EQUAL, FAST_DELETE); the data's
  descriptor (INTO's or FROM's: a scalar's own, a VARYING one's VS
  descriptor, an aggregate's storage as a fixed string) or SET's
  pointer's address; KEY's or KEYFROM's value's descriptor; KEYTO's
  target's descriptor; the OPTIONS block's address, in the frame: the
  INDEX_NUMBER value, FIXED_CONTROL_FROM's or TO's descriptor,
  RECORD_ID's or RECORD_ID_TO's array address. Unused arguments 0.
  The RTL converts the key into the file's key type and back (Phase
  124's conversion routines) since the type is known only at run time.
- **The built-in subroutines** (`plirtl_filebif.mar`): `PLIG$DISPLAY`,
  `PLIG$EXTEND`, `PLIG$FLUSH`, `PLIG$NEXT_VOLUME`, `PLIG$REWIND`,
  `PLIG$SPACEBLOCK`.
- **RECURSIO**: a record statement marks the file busy as a stream
  statement does (Phase 128's A.4), cleared while the RTL signals.
- GSMATCH's minor id is raised with each new entry.

## A.15 Conditions and messages

| Event | Condition | ONCODE, and the cause after PLI$_ERROR |
|---|---|---|
| open fails | UNDEFINEDFILE(f) | RMS's status (FNF, FLK, ...) or PLIMSG's (CONENVOPT, CONAPPSUP, CONPRTFRM, CONPRINTCR, CONFIXLEN, CONBLOKIO, NOSHARE, CREINDEX, INVPROT, INVBKTSIZ, INVFXCSIZ, INVMAXREC, INVMLTBLK, INVMLTBUF, INVRTVPTR, INVOWNGRP, INVOWNMEM, INVEXTSIZ, INVBLKSIZ, INVDATYP, INVFORGKEY, NOTINDEXED, FILEIDENT for a FILE_ID array that isn't one) |
| sequential READ past the end | ENDFILE(f) | PLI$_ENDFILE |
| a key not found, a duplicate, too large, invalid | KEY(f) | RNF, DUP, REX, MRN, KEY, KSZ, CHG, RFA (A.6) |
| a statement the file's attributes don't allow | ERROR | A.3's table |
| a record's size | ERROR | PLI$_RECORD (continuable, A.2) |
| a record locked elsewhere | ERROR | PLI$_RMSR, then RMS$_RLK; ONCODE RMS$_RLK |
| RMS fails on a record otherwise | ERROR | PLI$_RMSR, then RMS's |
| RMS fails on the file (EXTEND, FLUSH, REWIND) | ERROR | PLI$_RMSF, then RMS's |
| FIXED_CONTROL_FROM or TO of the wrong size | ERROR | PLI$_FXCSIZ |
| a run-time library error in a READ | ERROR | PLI$_READOP (an RTL bug only) |

ONCODE in an ERROR ON-unit reached from an RMS failure is RMS's status
(UG 13.2.3's ON-unit compares ONCODE with RMS$_RLK), as Phase 128's
`PLIG$ONCODE` gives a file ERROR's cause.

## A.16 What the manual's examples confirm, and where they disagree

- **COPY** (18.1.1): a VARYING INTO takes each variable-length record;
  ENDFILE's ON-unit and the loop. **TRUNC** (18.1.2): FIXED_LENGTH_RECORDS
  with MAXIMUM_RECORD_SIZE(80), a fixed CHARACTER(80) FROM, a new
  version each run.
- **PRINT_DATA** (18.1.1): a relative file read SEQUENTIAL KEYED with SET
  and KEYTO, the record number each record's; **ADD_EMPLOYEE**: DIRECT
  UPDATE WRITE with KEYFROM of a FIXED DECIMAL(5,0) (a decimal key
  converted to the record number); **NEW_SALARY**: READ and REWRITE by
  KEY; **CHANGE_HEADER**: READ SET and REWRITE without FROM on a
  SEQUENTIAL UPDATE sequential file of fixed-length records;
  **BAD_RECORD**: DELETE by a string key on an indexed file.
- **COPY_TO_RELATIVE** (18.3.3): a KEYED OUTPUT relative file with
  MAXIMUM_RECORD_NUMBER, FIXED_LENGTH_RECORDS, MAXIMUM_RECORD_SIZE(38),
  keys from a CHARACTER(3) field through a FIXED BINARY(15), ended by
  `ON ENDFILE STOP`; PARTLIST as printed is 20+2 (VARYING) + 3 + 3 (FIXED
  DECIMAL(5,2)) + 4 + 4 = 36 bytes, not 38, so with 38-byte fixed records
  its WRITE would be ERROR: the example is inconsistent (*recorded*; the
  end-to-end test uses a size that fits). **PRINT_PART**: SEQUENTIAL
  KEYED INPUT with KEYTO.
- **The STATE_FILE fragments** (18.1.1, 18.4.3, 16.5.2): READ by a
  VARYING string key on a CHARACTER key (padded, A.4); INDEX_NUMBER on a
  READ and in ENVIRONMENT; READ SET then REWRITE without FROM on a KEYED
  SEQUENTIAL UPDATE file; the KEY ON-unit testing RMS$_RNF and RMS$_DUP.
  UG 7.2.5's MATCH_GREATER with INDEX_NUMBER(3) on a FIXED BINARY(31)
  key.
- **16.5.3's message**: IOERROR, FILENAME, then NOTKEYD for a keyed
  statement on a file without KEYED.
- **Disagreements**: REWRITE's KEY (A.2); MATCH_GREATER's lasting (A.4);
  RECORD_ID's name (A.5); ORDER_PARTS's REWRITE without KEY on a DIRECT
  file (A.2); BLOCK_BOUNDARY_FORMAT's DISPLAY meaning (A.12); UG 7.2.4
  has FIXED_CONTROL_TO need INPUT, 18.1.5 INPUT or UPDATE (the 1983
  manual's).

## A.17 RMS (Decision 22)

What the record statements need and govax's RMS lacks, each fixed in the
subtask that needs it, with a test in `internal/rms`:

1. **`$SPACE`** (RMS's Space service: RAB$L_BKT blocks forward or back,
   STV the blocks skipped; on a disk file the next block pointer moved)
   isn't a service govax has. Subtask 8, for SPACEBLOCK.
2. **KGE and KGT on a relative file**: `relative.go`'s keyed `$GET` and
   `$FIND` match exactly; RMS's ROP KGE and KGT apply to relative files
   too (the next occupied cell at or after, or after, the number).
   Subtask 3, for MATCH_GREATER.
3. **FOP TEF at a program's `$CLOSE`**: `close.go` honors DLT; TEF's
   truncation (`autoextend.go`) is set only by DCL's own files. Subtask 5,
   for TRUNCATE.
4. **FOP SCF at `$CLOSE`**: Phase 81 recorded VMS 7.1 returning normal
   and the file staying, on a VAX with no running queue; govax now has
   batch queues (Phase 98), so `$CLOSE` with SCF submits the file to
   SYS$BATCH when it exists (then DLT deletes it after the job, as
   VMS's DLT with SCF says), else as now. *Recommended*, its details
   (the job's name, the file's name) unconfirmed. SPL stays as it is: no
   print queues. Subtask 5.
5. Checked in subtask 5, not yet known to be missing: XABDAT's CDT and EDT
   and XABPRO's UIC and PRO honored as inputs to `$CREATE`.

## A.18 New pieces

- **sema**: the four statements (`record.go`): their options' forms and
  combinations (INTO xor SET; KEY xor KEYTO; KEYTO's and INTO's targets
  variables, computational or byte-addressable as A.2 says; SET's a
  POINTER variable; REWRITE's KEY needs FROM; MATCH_GREATER with
  MATCH_GREATER_EQUAL; INDEX_NUMBER and the MATCH options need KEY;
  RECORD_ID with KEY; RECORD_ID and RECORD_ID_TO a connected
  (2) FIXED BINARY(31); FIXED_CONTROL_TO on READ only, FROM on WRITE and
  REWRITE, FAST_DELETE on DELETE only); what a file's declaration makes
  certain (a record statement on a STREAM file, KEY on one declared
  without KEYED, READ on one declared OUTPUT) reported at compile time,
  the rest left to the RTL; ENVIRONMENT's options (`environment.go`):
  names, argument kinds, constants in declarations (ENVEXPR), ranges
  and conflicts visible in one list; CLOSE's five; the built-in
  subroutines' calls. New messages, govax's names: ENVEXPR, ENVCLOSE (an
  option CLOSE doesn't take), RECORDTARGET, RECORDOPTION (an option the
  statement doesn't take in OPTIONS), RECORDCOMBO (options that
  conflict), KEYNEEDED (an option that needs KEY).
- **IR/codegen**: the statement calls, their OPTIONS blocks in the frame,
  ENVIRONMENT lists in `$PDATA` (a declaration's) and the frame (an
  OPEN's, a CLOSE's); the file block's new longword.
- **GOVAX$PLIRTL**: `plirtl_record.mar` (the four statements, keys and
  their conversions, positions, SET buffers, the checks), `plirtl_env.mar`
  (the option table, the merge, the blocks), `plirtl_filebif.mar` (the
  six subroutines); `plirtl_file.mar`'s OPEN for record files and the
  extended FCB; `PLIG$CLOSE` with its ENVIRONMENT list.
- **`internal/pli/sysdef`**: the PLI_FILE_DISPLAY module, `%INCLUDE`'s
  last place (A.12).
- **RMS**: A.17.
- **Tests**: sema and IR goldens per subtask; GOVAX$PLIRTL through
  `internal/dclcmd`'s fast path where it can; the corpus with `name.fdl`
  files made by CREATE/FDL before the run (subtask 4) and `name.type`
  showing the files written; the sharing test's two processes (a SPAWN
  /NOWAIT image or a FORTRAN program holding a lock) in subtask 7.

## A.19 Questions for the review

1. **Implicit opening's implied attributes** added only where no declared
   attribute of their set is there (IBM's footnote: a WRITE on an UPDATE
   file opens it UPDATE), A.2?
2. **REWRITE and DELETE on a DIRECT file need KEY** (NOKEY), a SEQUENTIAL
   one's optional, so 18.3.3.1's ORDER_PARTS is an error as printed (A.2)?
3. **A record's size error** (READ's target, WRITE's record) is a
   continuable ERROR (PLI$_RECORD): the ON-unit's normal return goes on
   after the statement (A.2)?
4. **MATCH_GREATER and MATCH_GREATER_EQUAL last one statement** (the
   1983 manual over the UG), A.4?
5. **Keys**: a string key converted by assignment (padded, truncated); a
   numeric one by Appendix A, a failure KEY with RMS$_KEY; PAC n bytes as
   FIXED DECIMAL(2n−1); a file with a key type outside Table 18-2
   UNDEFINEDFILE (INVDATYP), A.4?
6. **KEY's ONCODEs and the KEY/ERROR split** of A.6's table, RLK ERROR?
7. **ONKEY's text**: the key converted to CHARACTER, a number's leading
   blanks dropped, 255 at most (A.6)?
8. **RECORD_ID's layout** (RFA0 in element 1, RFA4 in element 2) and its
   name RECORD_ID with RECORD_ID_FROM accepted (A.5)?
9. **ENVIRONMENT as lists of numbered options**, a declaration's values
   constants or static variables only (ENVEXPR otherwise), an OPEN's and
   CLOSE's any expression (A.8)?
10. **The options' treatment** in A.7's table: tape options ignored,
    the optimization ones accepted without effect, C-2's rows as govax
    reads RMS (†)?
11. **Stream files**: the UG's named conflicts errors, other record-only
    options ignored (A.13)?
12. **`PLI_FILE_DISPLAY`'s layout** as A.12 (the tables' order, BIT(1)
    ALIGNED, FILE_ID as FID and DID), and its module made here in
    `internal/pli/sysdef` ahead of Phase 130?
13. **NEXT_VOLUME** ERROR with RMS$_IOP, NXTVOL its synonym; SPACEBLOCK
    on a file open without BLOCK_IO ERROR with CONBLOKIO (A.11)?
14. **RMS** (A.17): `$SPACE`, KGE and KGT on relative files, TEF at a
    program's `$CLOSE`, and SCF submitting to SYS$BATCH when it exists?
15. **The subtasks** as revised (the list above)?

## The review (2026-12-01)

The author's standing instruction, given 2026-11-30, is to accept the
survey's recommendations for each next phase: questions 1 to 15 are
accepted as proposed. None touches an answer the author gave before.
