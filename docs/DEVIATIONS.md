# Deviations from the VAX architecture and VMS

This document lists the places where govax is known or suspected to
differ from a real VAX that runs VMS: the instruction set, the system
services, the run-time libraries, DCL, and the utilities. An entry
records either a difference that is deliberate or a difference that is
not yet resolved.

## Organization

- **Open items** is the first section. It names the candidate phases
  that would each close several entries, then the features that are
  missing, and then the known differences, one line each, with a link
  to the entry that describes each one.
- The sections after it group the entries by subject: the processor,
  memory, the system services, terminals, files, DCL, and so on. The
  last section, "The design of govax", holds the entries that describe
  how govax is built and that no probe of VMS would change.
- Within a section, the entries are in three groups, in this order:
  1. Entries with a known difference: VMS's answer is on record, govax
     differs without a reason to, and a fix would close the item.
  2. Entries whose open items are unconfirmed choices: no manual or
     probe answers, and a probe would settle each one.
  3. Entries that are kept by choice.

  An entry that mixes the kinds is placed by the first kind that it has.
- An entry whose items are all resolved moves, whole, to
  `planning/DEVIATIONS-RESOLVED.md`.

## Entries

The heading of an entry starts with the phase that wrote it, in
brackets, and each phase has a document, `planning/PHASE-nn - topic.md`.
Most entries have three parts:

- **Where**: the code, the test, or the probe that the entry is about.
- **What**: the differences, usually as a list.
- **Status**: what is open, what is kept, and why.

A later phase that resolves or confirms an item does not delete it. The
item keeps its text and gains a mark in italics, such as "*(Resolved in
Phase 211, subtask 6.)*", that names the phase and the test that holds
the answer.

## Policy

Per project guidance (see `CLAUDE.md`): the C source's fidelity to the VAX ISA is good
but not perfect. When a suspected ISA/behavior mismatch is found while porting:

- If it's a clear, obvious logic error unrelated to ISA semantics (e.g. an off-by-one,
  a copy-paste mistake, dead/unreachable code) — just fix it in the Go code, no need to
  log it here.
- If it's a genuine ISA/hardware-definition fidelity question (the emulated behavior
  doesn't match the spec, or doesn't match what the C code's own comments claim) — log
  it below with enough detail to revisit later, and **replicate the C source's current
  behavior in the Go port** rather than fixing it now, unless the fix is clear-cut and
  fits naturally in the current change's scope.
- When it's not obvious which of the above applies, ask before deciding unilaterally.

Entries get resolved (fixed or deliberately kept, with rationale) during Phase 12
(`planning/PHASE-12 - regression testing.md`) or whenever the relevant subsystem gets a dedicated debugging pass.

## New entries

Add a new entry to the section for its subject, in the group that fits
it, and add a line to "Open items" if a fix or a probe could close it.
The template for an entry:

```
### [Phase NN] Short title

- **Where**: `reference/eVAX/eVAX/Source/.../file.c` (function/lines), ported to
  `internal/.../file.go`.
- **What**: what the C code does vs. what the ISA manual / the C code's own comments
  say it should do.
- **Status**: deferred (Go replicates C behavior as-is) | fixed in Go (rationale).
```


## Open items

This section is the answer to "what could be worked next?". It names
the work that would close an item of this document, largest first, and
each line links to the entry that describes the item. When an item
closes, its line here goes too. An unconfirmed choice has no line: the
entry lists it, and a probe of VMS would settle it.

### Candidate phases

`planning/PLAN.md` lists these under "Candidate phases". Each would
close items in several entries.

- **Go commands on an image's footing.** A command that is an image on
  VMS and Go in govax leaves DCL's own `$STATUS`, `%X00030001`, where
  VMS leaves the image's exit status. Such a command does not write
  through a user-mode SYS$OUTPUT, and MACRO writes its messages as one
  stream. Entries: [Phase 25](#phase-25-smaller-dclrms-simplifications),
  [Phase 113](#phase-113-a-user-mode-sysoutput-and-govaxs-own-utilities),
  [Phase 117](#phase-117-deletes-and-dumps-success-status), [Phase 174](#phase-174-run-process).
- **The node in device names.** VMS writes a device's full name with its
  node, `SIMVAX$DUA0:`, and govax writes `_DUA0:`. The difference shows
  in a `DISK$label` name, in JPI$_IMAGNAME, and in the operator log's
  name. Entries: [Phase 148](#phase-148-volumes-among-users-the-multiuser-program),
  [Phase 150](#phase-150-operators-and-users-the-multiuser-program),
  [Phase 155](#phase-155-library-updates-among-processes), [Phase 159](#phase-159-what-the-image-of-a-go-command-and-installed-images),
  [Phase 191](#phase-191-containers-in-drives-the-operator-assisted-mount-and-device-protection).
- **A debugger round.** The debugger's listed differences from VMS's,
  EXIT at the Ctrl/Y level of a debugged image, a Ctrl/Y during GO, the
  terminal modes that VMS's debugger sets at its start and its end, and
  a break in a run-time library's dispatcher. Entries:
  [Phase 42](#phase-42-the-debuggers-known-differences-from-the-vms-73-debugger),
  [Phase 149](#phase-149-the-debugger-in-any-process-the-multiuser-program),
  [Phase 151](#phase-151-the-multiuser-close-out),
  [Phase 175](#phase-175-the-run-time-libraries-as-images).
- **Key definitions.** DEFINE/KEY, SHOW KEY, and DELETE/KEY, which
  govax does not have. Entry: [Phase 211](#phase-211-commands-and-qualifiers-that-govax-hasnt-from-the-dcl-probes-second-round).
- **Security auditing.** The audit journal, audit ACEs and a file's
  alarm ACEs, and the audit server's messages at a login failure and a
  password change. Entries: [Phase 93](#phase-93-file-protection-beside-vms-71s),
  [Phase 153](#phase-153-password-expiration), [Phase 192](#phase-192-device-security-and-security-alarms).

### Features that are missing

Each of these is a command, a qualifier, or a service that VMS has and
govax refuses or leaves out. Each is smaller than a phase.

- Wildcards in the sources of the MESSAGE command:
  [Phase 214](#phase-214-the-message-utility-message-sections-and-set-message-what-differs-from-vms).
- The rights services that read and change holders, `$FIND_HELD`,
  `$ADD_IDENT`, and the rest, and a wildcard name in `$ASCTOID`:
  [Phase 26](#phase-26-rights-database-simplifications).
- `$GETUAI` and `$SETUAI`, generated and secondary passwords, and SET
  PASSWORD's `/GENERATE`, `/SECONDARY`, and `/SYSTEM`:
  [Phase 153](#phase-153-password-expiration),
  [Phase 151](#phase-151-the-multiuser-close-out).
- `$FAO`'s plural directives, `!%C`, `!%E`, and `!%F`:
  [Phase 26](#phase-26-faofaol-simplifications).
- JPI$_EFWM, and the RWMBX state of a writer that waits at a full
  mailbox: Phase 26's [event-flag waits](#phase-26-event-flag-waits-re-execute-the-service-instead-of-blocking)
  and [mailboxes](#phase-26-mailbox-simplifications).
- Out-of-band ASTs (`IO$M_OUTBAND`), and `IO$M_DSABLMBX` and
  `IO$M_HANGUP`: [Phase 26](#phase-26-terminal-qio-simplifications),
  [Phase 144](#phase-144-interactive-logins-the-multiuser-program).
- `$BRKTHRU`'s timeout and screen flags, and broadcast mailboxes:
  [Phase 150](#phase-150-operators-and-users-the-multiuser-program).
- Server and terminal queues, generic batch queues, and autostart
  queues: [Phase 98](#phase-98-batch-jobs-beside-vms-71s). PRINT's `/SETUP`:
  [Phase 161](#phase-161-print-queues).
- RUN's `/DUMP`, which writes no dump, and ANALYZE/PROCESS_DUMP:
  [Phase 174](#phase-174-run-process).
- SET COMMAND's `/TABLE` and `/OUTPUT`, and CLI$NEXT_QUAL:
  [Phase 142](#phase-142-command-tables-the-cli-routines-and-set-command).
- DUMP's radix and unit qualifiers, `/ALLOCATED`, `/PRINTER`, and
  several files; MOUNT's `/EXTENSION` and `/WINDOWS`; LIBRARY/LIST's
  count of deleted blocks: [Phase 211](#phase-211-commands-and-qualifiers-that-govax-hasnt-from-the-dcl-probes-second-round).
- SEARCH/STATISTICS: [Phase 139](#phase-139-the-file-selection-probes-open-cases).
- LIBRARY/COMPRESS: [Phase 28](#phase-28-macro-facility-and-librarian-what-govax-leaves-out-or-does-differently).
- MACRO's `.ENABLE TRUNCATION` and `.ENABLE VECTOR`:
  [Phase 27](#phase-27-smaller-macro-simplifications-and-extensions).
- The OTS$CVTxP_R9 routines, twelve JSB entries that no manual
  describes: [Phase 158](#phase-158-librtls-last-routines-beside-vms-71s).
- "Devices mounted" in SHOW PROCESS: [Phase 144](#phase-144-interactive-logins-the-multiuser-program).
- LGI_BRK_TERM: [Phase 184](#phase-184-the-intrusion-database).

### Known differences

VMS's answer is on record for each of these, and govax answers
otherwise without a reason to.

**System services**

- `$SETIMR`'s CPU-time flag is treated as elapsed time:
  [Phase 26](#phase-26-setimrcantim-simplifications).
- Nine message texts are cut at 132 columns, and `$PUTMSG` does not
  refuse a call from kernel mode: [Phase 26](#phase-26-getmsgputmsg-simplifications).
- Messages 300 and 301 of the FOR facility are govax's own, where VMS
  7.3 has `FOR$_FLOUNDEXC` and `FOR$_VECALIGNEXC`, and `FOR$_NOTFOD` and
  `FOR$_NOBACK` have no text:
  [Phase 214](#phase-214-the-message-utility-message-sections-and-set-message-what-differs-from-vms).
- A new process's current priority is its base priority, where VMS
  showed one to three more: [Phases 43–48](#phases-4348-multiprocessing-rules-chosen-without-a-manual-or-probe),
  [Phase 174](#phase-174-run-process).
- An AST that can't be delivered is an access violation, where VMS's
  condition is SS$_ASTFLT: [Phase 209](#phase-209-an-error-in-the-search-for-a-condition-handler).
- An image starts with one call frame above its own where VMS shows
  two, and a traced image that exits receives two trace traps where
  VMS delivers seven: [Phase 210](#phase-210-dcl-in-supervisor-mode-choices-without-a-probe).
- A process in RWAST takes ASTs and can be deleted, where VMS's can't;
  a waiting SPAWN and DCL's read of its terminal hold no bytes of
  BYTLM; a Go utility's files aren't counted against FILLM:
  [Phase 212](#phase-212-process-quotas-what-differs-from-vms).
- An outstanding operator request is not repeated every five minutes:
  [Phase 150](#phase-150-operators-and-users-the-multiuser-program).

**Terminals**

- REQUEST's Ctrl/C echoes "Interrupt", where VMS echoes "Cancel":
  [Phase 150](#phase-150-operators-and-users-the-multiuser-program).
- SYSMAN's screen sequences at a terminal are not written:
  [Phase 184](#phase-184-shutdown-node).

**Logical names**

- DEFINE's `/TRANSLATION_ATTRIBUTES` applies to every equivalence
  string, where VMS's is positional: [Phase 25](#phase-25-smaller-dclrms-simplifications).

**Files and volumes**

- Where the file system puts a file on a volume: VMS allocates from an
  extent cache, a tenth of the free blocks at a time, gives a file that
  needn't be contiguous the first free blocks in pieces, and gives a
  new file a number that isn't the lowest free one after deletions.
  The `ods2` module's to follow, and PLAN.md's candidate phase, "Where
  a file goes":
  [Phase 113](#phase-113-where-vmss-file-system-puts-a-file-and-directoryfulls-version-limit).
- DIRECTORY/FULL's version limit is the file header's, where VMS's is
  the directory record's: [Phase 113](#phase-113-where-vmss-file-system-puts-a-file-and-directoryfulls-version-limit).
- DIRECTORY/FULL lays its lines out for 80 columns at a narrower
  terminal: [Phase 151](#phase-151-the-multiuser-close-out).
- COPY takes its source from the first element of a search list, not
  from the first element that has the file:
  [Phase 25](#phase-25-smaller-dclrms-simplifications).
- LIB$CREATE_DIR writes no version limit in a directory entry where
  VMS wrote 1, for a relative directory:
  [Phase 34](#phase-34-libcreate_dirs-relative-directory-got-an-entry-limit-of-1).
- A file that is open to write shows other block counts than VMS's, a
  shared writer's records are written through where VMS buffers them,
  and a refused LIBRARY insert leaves the library's revision date:
  [Phase 155](#phase-155-library-updates-among-processes).
- INITIALIZE writes no boot block: [Phase 194](#phase-194-set-volume-and-a-volumes-protection).
- MOUNT of a volume whose quota file can't be opened leaves the quotas
  off, where VMS says QUOTAFAIL and locks the volume against
  allocation: [Phase 164](#phase-164-disk-quotas).
- A drive's DEADMO bit, and its UNLOAD bit after MOUNT/NOUNLOAD:
  [Phase 191](#phase-191-containers-in-drives-the-operator-assisted-mount-and-device-protection).

**DCL and the utilities**

- CALL of a plain label, where VMS 7.1 and VMS 7.3 differ and govax
  follows neither whole: [Phase 50](#phase-50-labels-if-blocks-gosub-and-call-choices-without-a-probe).
- F$FAO's `!XL` of a string symbol prints the value, where VMS prints
  the string's address: [Phase 116](#phase-116-ffaos-xl-of-a-string).
- LIBRARY goes on at once when a held library is free, where VMS's
  tries again each second; MACRO and HELP do not wait for one; LINK
  names a library by its translated device:
  [Phase 155](#phase-155-library-updates-among-processes).
- SET PROCESS/SUSPEND of the process itself does nothing:
  [Phase 94](#phase-94-privileges-beside-vms-71s).
- MACRO stores an occasional byte of a long immediate run otherwise
  than VMS's MACRO, by a rule that is not known:
  [Phase 111](#phase-111-vms-macro-stores-an-occasional-byte-of-a-long-immediate-run-through-the-stack).


## The processor

### [Phase 83] The address an INSV's access violation reports

- **Where**: `internal/cpu`'s INSV; `TestFor83PartAOnFTNRTL`'s `expectedFor83SystemDifferences`.
- **What**: `CALL FOR$IMVBITS` with a position of 65535 writes bit 7 of a byte in a read-only page. VMS 7.1's signal names `00002B44`, a longword's start, and govax's, with
  FTNRTL's `INSV` on the same image layout, names that byte, `00002B45`. One case, on a simh MicroVAX, and FORRTL's own instruction is unknown, so whether the VAX
  reports the longword for every field is unconfirmed. Nothing is changed: the page and the reason are the same, and a handler has no use for the difference.

### [Phase 35] An octaword in R12 or above

- **Where**: `internal/cpu/operand.go`'s register-mode decode.
- **What**: an octaword (or H_floating) register operand spans Rn through
  Rn+3. The manual calls one starting in R12 or above UNPREDICTABLE, since
  it would reach the PC. Real hardware may do anything.
- **Status**: a deliberate choice (Phase 35 Decision 4): govax raises a
  reserved-addressing-mode fault at decode, for a source or a destination.
  The Phase 35 oracle may show what VMS 7.3's MicroVAX does.
  `TestOctawordRegisterLimit`.

### [Phase 35] DIVP with an invalid divisor digit

- **Where**: `internal/cpu/decimalmath.go`'s `emulDivp`, and the packed
  decimal core's treatment of an invalid digit nibble (`decimal.go`).
- **What**: the manual makes the quotient UNPREDICTABLE when the divisor
  or dividend has an invalid nibble (^XA-^XF). govax uses a nibble's
  value, as VMS 7.1 on a VAX 8600 did for CVTPL, CMPP, and ADDP
  (testdata/insn35), so the probe's DIVP of 100 by the one-digit "E"
  gives 100/14 = 7. VMS gave 12, as if it had divided by 8; its divide
  evidently reads an invalid digit some other way than its add does.
- **Status**: deliberate (2026-10-02, Phase 35 subtask 11): the result is
  UNPREDICTABLE by definition, and modelling one machine's microcode for
  it would mean guessing from one sample. The oracle test masks this
  case.

### [Phase 35] EDITPC's aborts don't set PSL<FPD>

- **Where**: `internal/cpu/editpc.go`.
- **What**: on a reserved operand abort part way through (a reserved
  pattern operator, too few or too many source digits), the manual
  (EDITPC's note 11) sets PSL<FPD> and leaves its part-way state in R0-R5,
  so a handler can fix the pattern and continue; VMS's signal arrays show
  FPD set. govax doesn't model FPD for any instruction (the plan's
  decision), so it leaves FPD and the registers as they were.
- **Status**: deliberate (2026-10-02, Phase 35 subtask 13). The output
  produced before the abort does stay in the destination, as on VMS.
  `TestInsn35Oracle` masks the FPD bit in these three cases.


## Memory and paging

### [Phase 94] A temporary page-file section after its last mapping

- **Where**: `internal/corevms/gblsec.go`; `TestPriv94Oracle`'s `priv94Differences` (testdata/priv94's cases 106
  and 108).
- **What**: a program creates a temporary global page-file section, deletes the pages that map it (`$DELTVA`), then
  calls `$DGBLSC` for it. VMS 7.1 found the section (`SS$_NORMAL`): it outlived its only mapping. govax deletes a
  temporary section when its last mapping goes, so `$DGBLSC` is `SS$_NOSUCHSEC`. When VMS deletes such a section (at
  image rundown, or when the creator's process goes) is unconfirmed, and nothing is changed until a probe asks.
  *(Phase 211, subtask 14, asked, and VMS 7.1 answered as govax does: `testdata/svc211`'s G1 to G4 create the same
  section with the same flags, write to it, and delete its pages, and then `$MGBLSC` and `$DGBLSC` by name are both
  `SS$_NOSUCHSEC`, in the same image, in the next image, and after the creating process is gone. A section whose
  creator exited with it mapped is gone too. So the section goes with its last mapping. What `testdata/priv94`'s two
  cases saw is left unexplained: there the pages were never touched, and `$DGBLSC` followed `$DELTVA` with nothing
  between them. `priv94Differences` still lists the two cases.)*
- **Status**: open for priv94's cases 106 and 108 alone; the rule is confirmed.

### [Phase 26] `$ADJSTK` doesn't probe the new stack segment

- **Where**: `internal/corevms/process.go`'s `serviceSysAdjstk`.
- **What**: the manual returns `SS$_ACCVIO` when "a portion of the new stack
  segment cannot be written by the caller". govax checks only that `newadr`
  can be read and written, not the memory the new stack pointer points at.
- **Status**: open, deliberate simplification.

### [Phase 26] Working-set limits are recorded, not enforced

- **Where**: `internal/corevms/process.go` (`Process.WSLimit`/`WSDefault`/
  `WSQuota`/`WSExtent`/`MinWSCount`, `serviceSysAdjwsl`).
- **What**: `$ADJWSL` adjusts and clamps the limit as documented, but govax
  has no paging or working set, so the limit has no effect on execution. The
  quota values are nominal, not from a real UAF or SYSGEN.
- **Status**: open, by design (the user asked for `$ADJWSL` for
  completeness). *(Resolved by Phases 63 to 67 and 95, and marked in
  Phase 211, subtask 19. With paging on (`vax.sysgen.paging.enable`), the
  limit is the size of the process's working set list, and a page beyond
  it replaces another; `internal/console`'s `TestAdjwslWorkingSet` and
  `TestPG63SetWorkingSet`. The quotas are the account's, from the UAF,
  and SYSGEN's PQL parameters. With paging off, the limit still has no
  effect, by design.)*

### [Phase 26] Virtual address space simplifications

- **Where**: `internal/corevms/vaspace.go`, `regions.go`, `pgflquota.go`,
  `pageprot.go`, `internal/machine/vminit.go`.
- **What** (revised 2026-10-22: Phases 63 to 67 changed much of this
  with paging on, `vax.sysgen.paging.enable`):
  - With paging off, the page tables are built once by VMINIT, every
    page in them exists from the start, and the length registers never
    move: `$CRETVA` beyond the tables is `SS$_VASFULL`, where VMS would
    extend the region. With paging on (Phase 67, created space) the
    lengths describe the pages that exist and the creating services
    lengthen the regions, within the process's table area
    (`vax.sysgen.virtualpagecnt`); `SS$_VASFULL` is a page past the
    area, or a P1 range it can't hold (refused before any page is made).
  - The paging file quota (`SS$_EXQUOTA`) is checked only with paging
    on (Phase 64, `pgflquota.go`). The working-set limit `SS$_INSFWSL`
    is never returned: with paging on, physical memory with no frame for
    a page-table page the region needs is `SS$_VASFULL` (govax's choice;
    VMS's tables are in the process header, charged to the working set).
  - With paging off, `$CNTREG` deletes the pages but leaves
    `P0LR`/`P1LR` alone; the pages are gone either way. With paging on
    it shortens the region (`contractRegions`). Its P1 end is the lowest
    page `P1LR` admits, the page `P1LR` names (since the length checks
    were fixed, Phase 43; before, the page after it).
  - `$SETPRT` never charges the paging file quota, in either mode, and
    has no rules of its own for section pages (a writable section page
    made read-only or the reverse); sections exist since Phases 46 and
    49, so these cases can now arise.
  - Page locking: with paging on (Phase 63) a locked page is faulted in
    and pinned in the working set list, and `SS$_LKWSETFUL` comes from
    the list; with paging off nothing pages, so the services only
    remember which pages are locked (for `SS$_WASSET`/`WASCLR`) and
    `SS$_LKWSETFUL` is counted from those records against MINWSCNT
    (unconfirmed). In both modes `$LCKPAG` has no system limit and never
    returns `SS$_LCKPAGFUL` (Phase 63's finding 7), and image rundown
    unlocks every page, not just the image's user-mode locks.
- **Status**: open, by design (paging off keeps the simpler model).


## System services

Phase 26 (`planning/PHASE-26 - more system services.md`) adds VMS system services eVAX never implemented, so
there is no C behavior to preserve; the reference is the VMS 5.0 System
Services Reference Manual. These entries record where govax's version is
knowingly simpler than real VMS, plus the one existing service whose behavior
changed as a result.

### [Phase 214] The Message utility, message sections, and SET MESSAGE: what differs from VMS

- **Where**: `internal/message` and `internal/message/section` (the
  utility and the format), `internal/dclcmd/message.go` and
  `setmessage.go`, `internal/corevms/imagemessages.go` and
  `processmessages.go` (the search), `internal/machine/imagemessages.go`
  (the activator's part), `internal/vmsimage/messagefile.go`. The phase
  is `planning/PHASE-214 - message utility.md`, and the format is
  `planning/MESSAGE-FORMAT.md`. The probes ran on VMS 7.1,
  `testdata/msg214` (the files that MESSAGE and LINK make) and
  `testdata/msg214b` (the services and SET MESSAGE), and multitest's
  `TestMsg214Oracle` and `TestMsg214bOracle` hold govax to them.
- **What**: the source language, the object module, the message
  section, the search order, and SET MESSAGE follow the probes. These
  differ from VMS, or are unconfirmed, or are govax's choices.
  - **Known differences.**
    - The sources of the MESSAGE command cannot be named with
      wildcards, which the VMS command allows.
    - VMS 7.3 has `FOR$_FLOUNDEXC` and `FOR$_VECALIGNEXC` at message
      numbers 300 and 301 of the FOR facility. govax has two messages
      of its own there, NOTCONFOR and ALREADYALLOC (Phases 109 and
      110).
    - FTNRTL raises `FOR$_NOTFOD` and `FOR$_NOBACK` (numbers 264 and
      265), which have no text. The VMS texts for those numbers were
      never probed.
  - **Kept by choice.**
    - The search reads the lists of parsed sections that govax keeps
      for each process, not the memory of the process. govax maps
      nothing into P1 for SET MESSAGE and has no P1 vector to a
      per-process `$GETMSG`. A program that writes over its own
      message sections changes nothing that `$GETMSG` returns.
    - A message file can hold 4,096 blocks. SET MESSAGE refuses a
      larger file with `SS$_VASFULL`, and the files of the pointers of
      one image can hold 4,096 blocks together. VMS has no such limits
      on record (SECURITY.md, S9-2).
    - The process message file is not searched while an image that is
      installed with privileges runs (S9-3). What VMS does is
      unconfirmed, and the rule stays whatever VMS does.
    - The file of a pointer is opened with the access of the user,
      never with the privileges of an installed image, and for an
      image that is installed with privileges only executive-mode and
      kernel-mode logical names lead to it. What VMS does is
      unconfirmed.
    - The read of a pointer's file is not charged to FILLM.
    - The texts of the PLI facility are govax's own, since PLIGRTL is
      not the VMS PLIRTL: the VMS "PL/I ERROR condition." ends with a
      period (R01). `SYS$MESSAGE` has no SHRIMGMSG or PLIMSG (R03).
    - A command that Go carries out (COPY, DIRECTORY, and the rest)
      composes its messages from the system texts. A process message
      file that replaces a system message changes the line of TYPE, an
      image, and not the line of COPY. The debugger, AUTHORIZE, SYSMAN,
      DISKQUOTA, EDT, and HELP write their own messages with all four
      fields regardless of the SET MESSAGE setting, and so do DUMP's
      output file and the operator's messages at the console.
    - The listing is not written by default in a batch job.
  - **Unconfirmed**, each a choice without a probe:
    - MESSAGE: `/SHARED` is `%MESSAGE-E-SHARCONF` with any facility
      number but 0. `/FAO_COUNT` accepts 0 to 254 (the manual says 255,
      which VMS refused). The module name when two sources both have a
      title. `.BASE 0`, which PLIGMSG.MSG uses. The precedence of the
      operators of an expression (`@` above `*` and `/`, above `+` and
      `-`), division by zero as BADVALUE, a text of more than 256
      bytes as BADVALUE, and a refused `.FACILITY` that still cancels
      the severity and the prefix. A source that is found and cannot
      be read is OPENIN. `/FILE_NAME` with `/NOTEXT` is a pointer
      module. The three lines that end a listing count against the
      length of the page.
    - The format: the index of more than 3,969 messages (govax adds a
      level), and the limit of 41 sections in a vector, which is the
      number that the Internals book gives for an image.
    - LINK: two modules that define one symbol are refused ("is
      defined more than once"), so two message modules of one facility,
      which both define `name$_FACILITY`, cannot be linked together.
      `MESSAGE A+B`, one module, is the way around it. What the VMS
      LINK does with two definitions of one value is not known: its
      MULDEF message is on record (`testdata/msg157`), its severity and
      whether equal values pass are not.
    - The search: an image with a message module and a pointer module
      has two vectors, and govax searches the messages of the image
      before the files of its pointers. A pointer's file is read once
      for each list of images, and a file that was not found is not
      looked for again in that run. A pointer inside a pointer's file,
      or in the process message file, is not followed. A pointer's
      file must pass the test of SET MESSAGE's file.
    - SET MESSAGE: the test of a message file (the first image section
      is a message vector with messages), which agrees with the nine
      files of the probe. A shareable image whose message section
      comes first with code after it is accepted. A field qualifier
      takes effect when the file of the same command fails. The file
      in effect is removed when the new one is a wildcard. A file that
      the process may not read is `%RMS-E-PRV`.
    - The mask: a process that `$CREPRC` creates starts with all four
      fields. The first line of a traceback follows the mask.
    - A shared message (bit 15 clear) in a facility that only a
      message section names is shown under NONAME unless a section in
      the search has the message itself.
- **Status**: open: wildcards in MESSAGE's sources, and the two FOR
  numbers. The author's hands-on check (the phase doc) asks VMS about
  the LINK of two modules of one facility, the process message file
  under a privileged image, and govax's own files read by VMS. The rest
  is kept or unconfirmed.

### [Phase 212] Process quotas: what differs from VMS

- **Where**: `internal/corevms` (`quotause.go`, `quotacharge.go`,
  `quotastanding.go`, `batch.go`); `internal/lnm/quota.go`;
  `internal/dclcmd/showquotas.go`. The probe is `testdata/quo212`, and
  `TestQuo212Oracle` in `internal/multitest` holds govax to its capture.
  Section 7.23 of `VAX-VMS-INTERNALS.md` describes the design.
- **What**: govax charges ASTLM, BIOLM, DIOLM, BYTLM, FILLM, TQELM, and
  JTQUOTA, and enforces the CPU limit for every process. Each count is
  derived from the resources that are outstanding, and no counter is
  kept. In the 28 cases of the probe, a program meets each limit at the
  same request as on VMS 7.1, except in the four cases that the oracle
  lists. The known differences are the following:
  - **A process in a resource wait** for its I/O limit (RWAST) or for
    bytes of its job (RWQUO) receives ASTs, and Ctrl/Y, `$FORCEX`, and
    STOP end the wait. On VMS, a process in RWAST receives no AST and
    can't be deleted (case RW of the probe, which left a subprocess
    stuck on VMS until the system was restarted).
  - **A request that completes during the service call** is checked
    against its limit but never holds a charge. Most govax I/O requests
    complete during the call, so a program that issues many `$QIO`
    requests without waiting sees more of its quota left than on VMS.
  - **An out-of-band AST** on a terminal (`IO$M_OUTBAND`) is accepted,
    not kept, and not charged. VMS charges one AST (case TT).
  - **A waiting SPAWN** holds none of the byte limit. On VMS, the job
    showed 256 bytes less of its byte limit while a SPAWN waited (case
    D5), which is the size of a small mailbox.
  - **The DCL read of its terminal** holds none of the byte count. On
    VMS, the byte count of a job was 384 bytes under its byte limit
    while its first process was at the DCL prompt (case D6).
  - **The files of a utility that is Go code**, such as COPY or
    DIRECTORY, are not counted against FILLM, and neither are host files
    that a program opens through HFSRTL.
  - **A process at its CPU limit** is deleted with `SS$_EXCPUTIM`. VMS
    exits the image in each access mode by an AST, so exit handlers run
    first. Process 1 of single-user govax has no CPU limit.
  - **The amounts that DCL holds** are fixed numbers from the captures:
    one AST for each enabled control key at a terminal, one AST and one
    timer queue entry in a process that has no terminal (a batch job, or
    LOGINOUT in a detached process or a RUN subprocess), and 128 bytes
    while no user image runs. Only the first has a known cause.
  - **A subprocess that RUN creates** holds none of the byte limit. On
    VMS, the byte limit of the job was 64 bytes lower while such a
    subprocess existed (cases R03, Q04, L05, and T04P of the Phase 174
    probe). The cause is not known.

  The following choices are unconfirmed, because no manual or probe
  case settles them:
  - The name of the wait for bytes, RWQUO.
  - The bytes that a terminal read holds. govax charges the length of
    the read (P2).
  - `SS$_EXQUOTA` from `$ENQ` when no AST is left, and whether an armed
    blocking AST counts against ASTLM.
  - `SS$_EXBYTLM` in `FAB$L_STV` when an `$OPEN` finds fewer than 192
    bytes left, and `SS$_EXQUOTA` in the IOSB of an `IO$_ACCESS` at
    FILLM.
  - The messages of the `@` and RUN commands at FILLM.
  - Which of the Ctrl/C and Ctrl/Y enables a `$CANCEL` keeps charged.
  - The CPU limit of an account at login. The probe had no account with
    one.
  - The rule for the timer queue entries of a detached process whose
    creator lacks the DETACH privilege. govax limits them to the entries
    that the creator has left, which fits the two cases of the Phase 174
    probe (39 of 40, and 28 of 30). The other quotas of those processes
    showed the limits of the creator.
  - The size of a logical name against JTQUOTA. The estimate of govax
    (24 bytes, the name, and 5 bytes plus the text of each equivalence
    string, rounded up to 16) fits the job tables of three captures, and
    does not fit the table of the Phase 57 probe (3,792 of 4,096 left).
  - Why the process QLOW of the Phase 174 probe, with FILLM 2, could not
    write its report on VMS. On govax it can.
- **Status**: open (the known differences); the rest is kept until a
  probe shows otherwise.

### [Phase 26] Mailbox simplifications

- **Where**: `internal/corevms/mailbox.go`, `internal/corevms/mbxdriver.go`,
  `internal/lnm/database.go`.
- **What**:
  - ~~One process: a mailbox connects the process with itself (its AST
    routines, its parts). The IOSB's process IDs are always its own.~~
    Fixed in Phase 46, subtask 2 (mailboxes between processes).
  - ~~`LNM$TEMPORARY_MAILBOX` is `LNM$PROCESS`, not `LNM$JOB`: govax has
    no job table.~~ Fixed in Phase 45 (job tables).
  - ~~A write that doesn't fit completes with `SS$_MBFULL`~~ and
    ~~`IO$_SETMODE` has no attention ASTs~~: both fixed in subtask 37
    (resource wait mode, `$SETRWM`, and `IO$M_READATTN`/`WRTATTN`/
    `MB_ROOM_NOTIFY`). ~~`IO$_SETMODE` still makes no protection
    changes; `promsk` is recorded, not enforced.~~ Fixed in Phase 46,
    subtask 3: the mask is checked on `$ASSIGN`, reads, and writes, and
    `IO$M_SETPROT` changes it.
  - A waiting writer doesn't show the RWMBX state in `$GETJPI`'s
    `JPI$_STATE`.
  - No `BYTLM` quota (`SS$_EXBYTLM`), shared-memory mailboxes, or
    termination mailboxes.
    *(Resolved in Phase 212: a temporary mailbox uses its buffer quota plus 208 bytes, rounded up to 64, of the BYTLM of its job, and `$CREMBX` returns SS$_EXBYTLM past the limit. These are the amounts of VMS 7.1.)*
    *(Termination mailboxes resolved in Phase 45: `$CREPRC`'s `mbxunt`,
    corevms's `TestTerminationMessage_fields`.)*
  - `$DASSGN` and `$CANCEL` end pending requests with `SS$_CANCEL`;
    whether VMS's mailbox driver says `SS$_ABORT` for requests it holds
    is an open question (`docs/planning/PHASE-26 - more system services.md`).
    *(Resolved in Phase 211, subtask 14: VMS 7.1 ended a waiting read
    and a waiting write with `SS$_ABORT`, by `$CANCEL` and by `$DASSGN`
    (`testdata/svc211`'s M1 to M5), and govax does now. Only its own
    channel's `$CANCEL` or `$DASSGN` ends a request: another channel to
    the same mailbox doesn't, on either system.)*
    *(A terminal's read, Phase 211, subtask 18b: VMS 7.1 ended a
    `$QIO` read at a terminal with `SS$_ABORT` too, and with what had
    been typed of its line in the buffer and counted in the IOSB, no
    terminator; the row was ended, CR LF, as a timed read's that ran
    out is (`testdata/tty211`'s X01 and X02; corevms's `cancelledRead`
    and `drivenState.abort`). Other devices' requests keep
    `SS$_CANCEL`, which no probe has asked about.)*
  - INIT/VMINIT/ZERO delete every mailbox, permanent ones included.
- **Status**: open, by design.

### [Phase 157] Messages that are govax's own, beside VMS 7.1's

- **Where**: the commands' messages, held to VMS 7.1's by `TestMsg157Oracle`
  (`testdata/msg157`), whose `msg157Differ` list names each piece that differs and why;
  `internal/dclcmd/compilerend.go`; EDIT (`dclcmd/edit.go`) and the console's ASM
  (`machine/consolefile.go`).
- **What**:
  - **PRINT** at the DCL prompt is the console's expression command, and govax has no print
    queues, so `PRINT file` doesn't queue a file as VMS's does (F29). A question for the
    author. Open. *(Resolved in Phase 161: PRINT is VMS's command; the console's
    expression command is gone, the debugger's EVALUATE doing its work.)*
  - **LIBRARY/LIST** names govax's librarian as a library's creator, not VMS's (K03#7).
    Kept.
  - **MOUNT** makes the device that a container is mounted on, so a device name VMS doesn't
    have (DUA999) is one it may make, and its second parameter is a container file, not a
    volume label (K08#3, #4). Kept. *(Resolved in Phase 191: the second parameter is the
    volume's label, checked as VMS checks it, and MOUNT of a unit above 7 that nothing has
    made is `%SYSTEM-W-NOSUCHDEV`, as VMS's DUA999 was; K08 is off the oracle's list.
    MOUNT/CONTAINER and SYSMAN's CONTAINER ATTACH, govax's own, still make a drive.)*
  - **The compilers' closing messages**: FORTRAN's and PL/I's ENDNOOBJ and ENDDIAGS take the
    worst diagnostic's severity, and the FORT and PLIG facility numbers are govax's (0xFFD,
    0xFFC). The VAX the probes ran on has no compiler. Unconfirmed.
  - **EDIT of a file that isn't there** is `%EDIT-E-OPENIN` over RMS's condition. VMS's
    EDIT/TPU says this in its own words; govax's EDIT runs a host editor. Unconfirmed.
  - **The console's ASM of a volume file that isn't there** is `%GOVAX-E-OPENIN` over RMS's
    condition, in the form the utilities use. VMS has no ASM command. govax's choice.
  - **The compilers' diagnostics** are govax's own words in VMS's form (lowercase, no final
    period). VAX FORTRAN's and VAX-11 PL/I's texts weren't copied; PL/I's SUMMARY is the
    1983 manual's.
- **Status**: open: PRINT. The rest are kept or unconfirmed. *(Phase
  211, subtask 19: Phase 161 resolved PRINT, so nothing here is open.)*

### [Phase 26] `$ALLOC` simplifications

- **Where**: `internal/corevms/devices.go`'s `serviceSysAlloc`.
- **What**: condition values govax never returns, because it has nothing to
  check them against:
  - `SS$_DEVOFFLINE`: devices have no online/offline state.
  - `SS$_NOPRIV`: no privileges or device protection; no spooled devices
    (`ALLSPOOL`). *(Device protection resolved in Phase 192: `$ALLOC`
    asks the device's profile for read, write, or control access, and
    refuses with SS$_NOPRIV; spooled devices stay out.)*
  - `SS$_TEMPLATEDEV`, `SS$_NONLOCAL`, and the `$ENQ` statuses: no template
    devices, cluster, or lock manager.
  - `SS$_DEVALLOC` for "other processes had channels assigned" to a
    shareable device: there is only one process. *(Resolved in Phase
    192: another process's channel is SS$_DEVALLOC, as the Internals
    book's 18.2.1 has it, the caller's own channels not counting.)*

  Also, a generic allocation (`flags` bit 0) matches `devnam` only against
  device-type names (`RA81`), not against a generic device name such as
  `DU:`; and `$ASSIGN` doesn't implicitly allocate a nonshareable device, as
  VMS does.
- **Status**: open, deliberate simplifications.

### [Phase 26] `$ASCEFC` simplifications

- **Where**: `internal/corevms/eventflags.go`'s `serviceSysAscefc`.
- **What**: no `TQELM` quota (`SS$_EXQUOTA`) *(Resolved in Phase 212: a temporary cluster uses a timer queue entry of the job that creates it, as on VMS 7.1)*, no multiport shared memory
  (`SS$_EXPORTQUOTA`, `SS$_INTERLOCK`, `SS$_NOSHMBLOCK`,
  `SS$_SHMNOTCNCT`). Cluster names are compared case-sensitively as
  given. (`PRMCEB` was always held until subtask 38 gave the process
  privileges.)
- **Status**: open, deliberate simplifications.

### [Phase 26] `$GETJPI` simplifications

- **Where**: `internal/corevms/getjpi.go`.
- **What**:
  - Only 28 item codes are supported (21 until subtask 21 added the AST
    items, the priorities, and `STATE`; `IMAGNAME` since Phase 66). The
    others, for state govax doesn't model (most quotas, privileges, CPU
    and I/O accounting), are `SS$_BADPARAM`.
    *(Resolved over Phases 44 to 174, and for the last three account items in
    Phase 211: `$GETJPI` answers 73 items by code, the quotas, privileges, and
    CPU and I/O counts among them; `TestJPIItemsRegistry`.)*
  - `JPI$_STATE` is always `SCH$C_CUR`, and the priorities are fixed
    values: there's one process and no scheduler.
    *(Resolved in Phase 44: the state is the scheduler's (`schedulingState`),
    and the priorities are the process's own.)*
  - The AST quota (`JPI$_ASTLM`/`ASTCNT`) is reported but not enforced.
    *(Resolved in Phase 212: every service that requests an AST checks the limit, and `JPI$_ASTCNT` is the limit minus the ASTs that are outstanding. `$GETJPI` with an `astadr` returns SS$_EXASTLM when none is left, as on VMS 7.1.)*
  - (`astadr` is delivered as an AST since subtask 16.)
  - The wildcard context stored at `pidadr` is govax's own value.
  - `SS$_NOPRIV`/`SS$_SUSPENDED` can't happen, since there is one process.
    *(Resolved in Phases 45 and 94: another process is reached by its PID or
    name, and one that the caller may not see is SS$_NOPRIV; corevms's
    `TestGetjpi_otherProcess` and `TestGetjpi_wildcard`.)*
  - `JPI$_WSSIZE` reports the working-set limit, since there is no real
    working set.
- **Status**: open, deliberate simplifications.

### [Phase 26] Event-flag waits re-execute the service instead of blocking

- **Where**: `internal/corevms/eventflags.go` (`$WAITFR`/`$WFLAND`/`$WFLOR`),
  `internal/cpu/xfc.go` (`ErrServiceWait`).
- **What**: an unsatisfied wait re-executes the service's `XFC` on every
  instruction step, instead of descheduling the process. Interrupts are
  still delivered between retries, so a timer interrupt handler can end
  the wait, and so are ASTs (since subtask 15), so an AST interrupts a
  wait and the wait resumes afterwards, as on VMS. Not modeled:
  - the `LEF`/`CEF` process state and `JPI$_EFWM`;
    *(The states resolved in Phase 44: a waiting process is in LEF or CEF
    (`internal/sched`, `TestStateNames`). `JPI$_EFWM` is still not answered.)*
  - releasing the host CPU while waiting.
    *(Resolved in Phase 140: with every process waiting, govax naps
    (`corevms/idle.go`, `TestIdleHost_wakeUp`).)*
- **Status**: open, by design.

### [Phase 26] `$SETIMR`/`$CANTIM` simplifications

- **Where**: `internal/corevms/timers.go`, `internal/cpu/systime.go`.
- **What**:
  - The CPU-time flag is treated as elapsed time.
  - There is no `TQELM` quota.
    *(Resolved in Phase 212: `$SETIMR` and `$SCHDWK` each use a timer queue entry of the job, and return SS$_EXQUOTA past TQELM.)*
  - (Resolved in subtasks 15-16: `astadr` is now delivered as an AST, and
    timers expire before every instruction rather than only at the next
    event-flag service.)
  - In quantum mode, emulated time is one millisecond per quantum tick
    (20 instructions by default), so a "second" is a fixed amount of
    execution, not wall-clock time. Set `vax.hardware.clock` for real
    time.
- **Status**: open, by design.

### [Phase 26] `$GETTIM`'s clock isn't rounded to 10ms

- **Where**: `internal/corevms/vmstime.go`, `internal/cpu/systime.go`.
- **What**: VMS updates its system time every 10ms, so `$GETTIM` returns
  multiples of 100,000. govax's system time moves in 1ms steps (one per
  interval-clock tick) and is returned as is.
- **Status**: open, by design.

### [Phase 26] `$ASCTIM`/`$BINTIM` details the manual leaves open

- **Where**: `internal/corevms/vmstime.go`.
- **What**:
  - `$ASCTIM` truncates hundredths rather than rounding them.
    *(Resolved in Phase 211, subtask 14: so does VMS 7.1, for an
    absolute time and a delta, `testdata/svc211`'s T1.)*
  - An absolute time past 31-DEC-9999 is `SS$_IVTIME` from `$ASCTIM`
    (it doesn't fit `yyyy`). *(Resolved in Phase 211, subtask 14: this
    bullet was stale. govax returns SS$_NORMAL with the year as `****`,
    and `$NUMTIM` gives the year in full, which is what VMS 7.1 did
    (T2). `$BINTIM` of a year of five digits is SS$_IVTIME on both.)*
  - Bad addresses return `SS$_ACCVIO` instead of raising an access
    violation.
  - The manual's example `--1989 0:0:0.0` → `29-DEC-1989` is taken as a
    typo; govax uses today's day of the month, giving `30-DEC-1989`.
    *(Resolved in Phase 211, subtask 14: VMS 7.1 used today's day of the
    month (T3), and each field left out of a time came from the time
    now, hundredths too. One rule was wrong and is fixed: a delta time
    needs its day count, so `12:00` alone is SS$_IVTIME, where govax
    took it for twelve hours.)*
- **Status**: open, by design, for the bad addresses alone.

### [Phase 26] Hibernation simplifications

- **Where**: `internal/corevms/hibernate.go`, `internal/corevms/timers.go`.
- **What**:
  - `$WAKE`, `$SCHDWK`, and `$CANWAK` can only name the calling process
    (there are no others), so `SS$_NOPRIV` never happens.
    *(Resolved in Phases 45 and 94: `TestWaits_wakeAnotherProcess`,
    `TestCross_schdwkAndCanwak`, and `TestCross_privileges`, which holds
    SS$_NOPRIV without WORLD.)*
  - No `ASTLM` quota (`SS$_EXQUOTA`) or `SS$_INSFMEM`.
    *(Resolved in Phase 212: a scheduled wakeup holds one AST of the requester and one timer queue entry of its job, as on VMS 7.1.)*
  - `$HIBER` waits by re-executing its `XFC`, like the event-flag waits.
    There's no `HIB` process state.
    *(The state resolved in Phase 44: `TestWaits_hibernate`.)*
- **Status**: open, by design.

### [Phase 26] AST delivery simplifications

- **Where**: `internal/corevms/ast.go`, `internal/cpu/ast.go`.
- **What**:
  - (Resolved in subtask 22: an inner-mode AST is now delivered to
    outer-mode code by switching into the AST's mode, as on VMS. Until
    then it waited for the CPU to enter that mode.)
  - Delivery is done by the RTL at instruction boundaries, not through
    the `ASTLVL` register, `REI`, and an IPL 2 software interrupt. The
    conditions checked (IPL < 2, not on the interrupt stack, enabled,
    none active) are VMS's.
  - The AST exit is the `SYS$CLRAST` vector entry, reached by the
    routine's `RET` rather than by VMS's own dispatcher code. (Since
    Phase 70's subtask 9 the routine returns first to `EXE$ASTRET`, a
    stub in S0 as VMS's AST return point is, which jumps to that entry,
    so a traceback dump shows a system-space PC for the AST frame.)
  - No `ASTLM` quota (`SS$_EXQUOTA`) or `SS$_INSFMEM`.
    *(Resolved in Phase 212: `$DCLAST` returns SS$_EXQUOTA past ASTLM, and a queued AST is charged until it is delivered.)*
- **Status**: open, by design.

### [Phase 26] Exit handler simplifications

- **Where**: `internal/corevms/exit.go`, `internal/cpu/exit.go`.
- **What**:
  - `$EXIT` calls only the exit handlers of the mode it's called from.
    VMS then runs the supervisor- and executive-mode handlers in their
    own modes during rundown. *(Resolved in Phase 210. `$EXIT` searches
    inward and calls the handlers of each mode in that mode.)*
  - An image that ends by an unhandled exception doesn't have its exit
    handlers called; the console reports the exception and stops.
    *(Resolved by Phases 70 and 210, and marked in Phase 211, subtask
    19: the last chance handler ends the image by `$EXIT`, which calls
    the handlers; `internal/dclshell`'s
    `TestRundownAfterFatalException`, and `testdata/cond209`'s and
    `testdata/mode210`'s cases through their oracles.)*
  - `$EXIT` ends the image by returning from the console's call frame
    (or halting, without one), not by transferring to a command
    interpreter. *(Resolved in Phase 210. The `$EXIT` of the image calls
    the supervisor-mode termination handler of DCL, and a process that
    runs one image ends without a search for a frame. In process 1 of a
    single-user govax, DCL is the console, which takes the CPU back and
    reads nothing of the stack of the image. Only a routine that the
    CALL command of the console runs, or an image that RUN starts from
    kernel mode, still returns from a frame of the console.)*
  - eVAX's `$DCLEXH` recorded one handler address and nothing called it;
    that stub is replaced.
- **Status**: open, by design.

### [Phase 26] `$GETSYI` simplifications

- **Where**: `internal/corevms/getsyi.go`.
- **What**:
  - The system is one node outside any cluster: only this node can be
    named, a wildcard scan finds only it, and the cluster items report
    no membership and CSID 0.
  - Only 10 item codes are supported, of the system's identity, boot
    time, and `MINWSCNT`. Other SYSGEN parameters, the `*_EMULATED`
    flags, and hardware model names are `SS$_BADPARAM`.
    *(Resolved in part over later phases: `$GETSYI` answers 48 items
    (`TestSYIItemsRegistry`), the paging parameters among them
    (`TestSYIPagingParameters`).)*
  - `SYI$_VERSION` reports `V7.3`, the release of the VMS definitions
    govax is built from, though the services follow the VMS 5.0 manual.
  - No `ASTLM` quota (`SS$_EXASTLM`).
    *(Resolved in Phase 212: checked when the call has an `astadr`.)*
- **Status**: open, by design.

### [Phase 26] `$FAO`/`$FAOL` simplifications

- **Where**: `internal/corevms/fao.go`.
- **What**:
  - The directives are the VMS 5.0 manual's, plus the VMS 7 size letters
    `A`, `I`, `H`, and `J` (all a longword on a VAX, which is how the VMS
    7.3 message texts' `!XH` reads) and `Q` (a quadword, by reference).
    VMS 7's `!%C`, `!%E`, and `!%F` (plural choices) are `SS$_BADPARAM`.
  - `!%I` has no rights database: it names only the process's own UIC
    (`[SYSTEM]`), writes other UICs as `!%U` does, and other identifiers
    as `%X` and eight hexadecimal digits. *(Resolved by the rights
    database, and marked in Phase 211, subtask 19: `!%I` looks the
    identifier up, and only one without a name is written the old way;
    `internal/corevms`'s `TestFAO_directives`.)*
  - `!%U` writes the group and member in octal without padding
    (`[1,4]`).
  - A `!n<` field whose text is longer than `n` is truncated to `n`.
  - A decimal number too wide for an explicit field fills it with
    asterisks for `!Zx` too (the manual's table gives the rule only for
    signed and unsigned decimal).
- **Status**: open, by design.

### [Phase 26] `$GETMSG`/`$PUTMSG` simplifications

- **Where**: `internal/corevms/message.go`, `internal/vmsdef/gen/msg.go`.
- **What**:
  - Only the CLI, LIB, MTH, OTS, RMS, and SYSTEM facilities of the VMS
    7.3 system message file are known. Images can't carry message
    sections, and there's no process message file or SET MESSAGE: the
    default flags are always all four parts. *(Phase 211, subtask 19:
    the first sentence is out of date. MACRO's messages are known too,
    and so are the names of the utilities' and compilers' facilities,
    each with the messages that it shares with the others (Phase 157,
    `vmsdef`'s `otherFacilities`; `internal/multitest`'s
    `TestMsg157Oracle`). Message sections, a process message file, and
    SET MESSAGE are still not there.)* *(Resolved in Phase 214: an image
    carries message sections, `$GETMSG` searches them, then the process
    message file, then the system messages, and SET MESSAGE names the
    file and selects the fields, held to VMS 7.1 by multitest's
    `TestMsg214Oracle` and `TestMsg214bOracle`. What differs is the
    Phase 214 entry.)*
  - The texts are VMS 7.3's, which differ in places from the VMS 5.0
    manual's (`SS$_DUPLNAM` is "duplicate name", not "duplicate process
    name").
  - Nine texts were cut at 132 columns in the listing they come from
    (CLI `WRGSUBSHSYN`, `UNTERMSUBSH`, `DUPREDSYN`, `INVCONCHAR`; RMS
    `DELJNS`; SYSTEM `SIG_ARGMISMATCH`, `HPARITH`, `PAGRDERRXM`,
    `ILLEGAL_SHADOW`) and are shown as far as they go.
  - A value without a message gets VMS 7.3's stand-in, `%FAC-S-NOMSG,
    Message number XXXXXXXX`, rather than the VMS 5.0 manual's
    `NONAME` form.
  - `$PUTMSG` writes to the console once; VMS writes to `SYS$ERROR` and
    also `SYS$OUTPUT` when they differ. It doesn't refuse a call from
    kernel mode. *(The destinations resolved in Phase 70, and marked in
    Phase 211, subtask 19: a message goes to SYS$ERROR, and to
    SYS$OUTPUT too when the two differ, by the rules that VMS 7.1's runs
    of `testdata/tb70` showed; `internal/console`'s `TestTB70Output`. A
    call from kernel mode is still not refused.)*
- **Status**: open, by design.

### [Phase 26] `$CMKRNL`/`$CMEXEC` simplifications, and VMINIT's stacks

- **Where**: `internal/corevms/cmode.go`; VMINIT (`internal/console`).
- **What**:
  - ~~The process holds every privilege~~: since subtask 38, a caller in
    supervisor or user mode needs `CMKRNL`/`CMEXEC`.
  - `$CMKRNL` doesn't load R4 with the address of a process control
    block: govax has none.
  - VMINIT's executive and supervisor stacks had the kernel stack's
    protection (only kernel mode could write them), and a caller passing
    0 pages put them at the kernel stack's own address, so a routine run
    by `$CMEXEC` faulted on its first push. Fixed at the user's request:
    each now has its own pages (8 by default), protected `EW`/`SW`, with a
    guard page below; see `docs/MODE-STACKS.md`. They're in S0, not P1
    as on VMS.
- **Status**: the services' simplifications are open, by design; the
  stacks are fixed.

### [Phase 26] `$GETDVI` simplifications

- **Where**: `internal/corevms/getdvi.go`.
- **What**:
  - One node: `FULLDEVNAM` and `ALLDEVNAM` carry its name, the allocation
    class is 0, and no device is remote or served (`SS$_NONLOCAL` can't
    happen).
  - No host, shadow-set, lock-name (`DEVLOCKNAM`), `LOGVOLNAM`,
    `NEXTDEVNAM`, `TRACKS`, `VPROT`, or `ACPTYPE` items (`SS$_BADPARAM`).
    *(Resolved in part: `DEVLOCKNAM`, `LOGVOLNAM` (Phase 148), `VPROT`, and
    `ACPTYPE` are answered (`corevms/getdvi.go`). The host and shadow-set
    items, `NEXTDEVNAM`, and `TRACKS` are still SS$_BADPARAM.)*
  - No secondary devices: `DVI$M_SECONDARY` is ignored.
  - No `ASTLM` quota (`SS$_EXASTLM`).
    *(Resolved in Phase 212: checked when the call has an `astadr`.)*
- **Status**: open, by design.

### [Phase 26] Process-control simplifications

- **Where**: `internal/corevms/process.go`.
- **What**:
  - There is one process, so `$SETPRI`, `$FORCEX`, and `$DELPRC` of any
    other process are `SS$_NONEXPR`, and `$SETPRN` never finds a
    duplicate name (`SS$_DUPLNAM`).
    *(Resolved in Phase 45: `TestCross_forcex`, `TestCross_setpri`,
    `TestDelprc_markOther`, and `TestSetprn_duplicateName`.)*
  - `$SETPRI` sets the current priority to the new base priority; there
    is no scheduler to boost it, and the priority changes nothing.
    *(Resolved in Phase 44: the scheduler chooses by priority.)*
  - `$DELPRC` of the caller ends the image without exit handlers, but
    the process isn't deleted: the console runs the next image in it.
    *(Resolved in Phase 210 for every process but process 1: a `$DELPRC` of
    the caller deletes the process, multitest's `TestProcessEnd210`. Process 1
    is never deleted, which is the Phase 210 entry's last bullet.)*
- **Status**: open, by design.

### [Phase 26] Privilege simplifications

- **Where**: `internal/corevms/privilege.go` and the services that check.
- **What**:
  - (Resolved in Phase 94's subtask 5: logical name tables have owners
    and protections, checked before the privileges, so SYSTEM writes the
    system table without SYSNAM as on VMS; and `$DELLNM` checks the table
    the name is found in. Mailboxes, sections, and clusters already used
    the protection rule since Phase 93.)
  - (Resolved in Phase 94's subtask 9: INSTALL ADD, REMOVE, and LIST
    keep a known file list, and an image installed `/PRIVILEGED` runs
    with `IMAGPRIV` its privileges and CURPRIV = PROCPRIV | IMAGPRIV.)
  - (Resolved in Phase 94's subtasks 4 and 6: `$CREPRC`'s DETACH rules,
    disk logical and physical I/O's LOG_IO and PHY_IO, and the terminal's
    IO$_SETCHAR are checked.)
  - Services govax doesn't have (`$MOUNT`'s MOUNT, the rights and UAF
    services; out of scope by Phase 94's review, question 5) check
    nothing, and SHARE (assigning a channel to a device another process
    has allocated) isn't checked: govax has no device allocation.
    *(SHARE resolved in Phase 192: `$ASSIGN` to a device another process
    has allocated is SS$_DEVALLOC unless the assigner holds SHARE.)*
    *(`$MOUNT` resolved in Phase 193: `$MOUNT` and `$DISMOU` are services,
    in MOUNTSHR.EXE and DISMNTSHR.EXE, and check what VMS 7.1 checked.)*
- **Status**: open, by design.

### [Phase 94] Privileges beside VMS 7.1's

- **Where**: `internal/corevms/privrules.go` (the gate and its rules), `logicals.go`, `dcllogicals.go`,
  `dclprocess.go`, `knownfiles.go`; `internal/dclcmd`'s `setprocess.go`, `terminal.go`, `install.go`;
  `docs/planning/PHASE-94 - privileges.md`, A.4 and the log.
- **What**: every privilege check is held to VMS 7.1's answers in `testdata/priv94`'s two rounds. What those answers
  couldn't settle was chosen and is listed in each subtask's log as unconfirmed; the differences a program or a user
  could notice:
  - **Logical name tables**: a job table is owned by the job's UIC, `(S:RWCD,O:RWCD,G,W)`; a process-private table
    isn't checked; a search list's `$TRNLNM` passes over a table it may not read, NOPRIV only if no other has the
    name; a name's size against a table's quota is govax's model (24 bytes, the name, 5 and the text per string,
    rounded to 16, which Phase 212 fitted to the job tables of the VMS 7.1 captures); CREATE/NAME_TABLE's `/PROTECTION` gives a category not named no access, and without it the mask
    is 0.
  - **The terminal**: govax keeps one set of characteristics, so SET TERMINAL/PERMANENT changes the current ones too,
    and a refused one changes nothing; a device that isn't a terminal is NOTSET with SS$_IVDEVNAM. *(The second set
    resolved in Phase 150: a terminal keeps permanent characteristics apart from its current ones.)*
  - **Other processes**: SET PROCESS/SUSPEND of the process itself does nothing; SHOW PROCESS of the process itself
    shows its default directory.
  - **Messages**: SET's NOTSET and INSTALL's messages have govax's facility and message numbers; MOUNT's,
    DISMOUNT's, and INITIALIZE/CONTAINER's refusal is `%SYSTEM-F-NOPRIV` alone. *(MOUNT's and DISMOUNT's resolved
    in Phase 193: `$MOUNT`'s refusals are MOUNT's facility codes, `%MOUNT-F-NOPRIV` and the rest, and `$DISMOU`'s
    the system's `NOSYSNAM`, `NOGRPNAM`, `NOVOLPRO`, and `DEVALLOC`, as VMS 7.1 gave them.)*
  - **Installed images**: an entry is for the version installed, so a later version runs unprivileged until
    reinstalled; ADD of an installed file is `-INSTALL-E-KFEXISTS`; LIST's columns past `Prv` and its shared counts
    are govax's reading; the list lasts for the session, and the qualifiers but `/PRIVILEGED` change nothing.
  - **`$ULKPAG`** of a locked page returned `SS$_ACCVIO`'s value on VMS 7.1 whenever a probe case called it; govax
    returns SS$_WASSET, which VMS gave from the case's undo. Not a matter of privilege, and not understood.
- **Status**: kept until a probe shows otherwise.

### [Phase 26] Rights database simplifications

- **Where**: `internal/corevms/rights.go`.
- **What**: no RIGHTSLIST.DAT: the database is the process's own UIC
  identifier and the six environmental identifiers, built in memory, so
  there are no other users' identifiers, no group identifiers, no
  attributes, no holder records (`$FIND_HELD`, `$ADD_IDENT`, ... aren't
  implemented), and no wildcard names in `$ASCTOID`. The environmental
  identifiers' values are the ones AUTHORIZE assigns, not read from a
  database. The process's rights list isn't kept (no access control
  lists use it).
  *(Resolved in part. Phase 95 made the rights database the authorization
  file's identifiers: every account's UIC identifier, general identifiers,
  attributes, and holders, managed with AUTHORIZE. Phase 93's access control
  lists use the process's rights list, which SHOW PROCESS/RIGHTS shows. Left:
  `$FIND_HELD`, `$ADD_IDENT`, and the other services that change the database
  aren't implemented, and `$ASCTOID` takes no wildcard.)*
- **Status**: open, by design.

### [Phase 26] Disk `$QIO` simplifications

- **Where**: `internal/corevms/diskdriver.go`, `internal/rms/acp.go`.
- **What**:
  - Only the file-level (ACP) functions: `IO$_ACCESS` (lookup, and
    access with `IO$M_ACCESS`), `IO$_DEACCESS`, `IO$_MODIFY` (extension
    only), `IO$_READVBLK`, `IO$_WRITEVBLK`. No creating or deleting files
    through the ACP (`IO$M_CREATE`, `IO$M_DELETE`: `SS$_ILLIOFUNC`), no
    attribute lists (`p5` is ignored), no wildcard lookups, no logical or
    physical block I/O (`IO$_READLBLK`, ...), no directory-entry
    changes.
    *(Resolved in Phase 26's subtasks 43 to 45 and its attribute lists:
    `IO$_CREATE` and `IO$_DELETE` create and delete files and their directory
    entries, `corevms/diskattr.go` reads and writes attribute lists
    (`TestDiskAttributes_readOnAccess` and the tests beside it), and
    `disklogical.go` does logical and physical block I/O. Wildcard lookups
    weren't rechecked in Phase 211's round.)*
  - At deaccess, the end of file moves to just past the highest block
    written, if that's beyond it (ods2's `File.Close`); VMS's ACP leaves
    the end of file to the attributes a program (RMS) writes.
  - No file sharing or interlocks between channels (`FIB$M_NOWRITE`,
    ...); every access is granted if the mount allows it.
  - Every request completes during the call; disk errors are
    `SS$_DRVERR`.
- **Status**: open, by design.

### [Phase 127] Shared messages under another facility's name, beside VMS 7.1's

- **Where**: `internal/vmsdef`'s `sharedMessage` (`$GETMSG`, `$PUTMSG`, and the catch-all for a
  value with the facility-specific bit clear); `testdata/pli127`'s stage 1, which listed every
  message number of facility 30 (PLI) that VMS 7.1's `$GETMSG` knows.
- **What**: VMS 7.1 shows 836 such messages under PLI's name: the system messages and the shared
  (SHR$) messages, numbers ^X200 to ^X27F. govax has the system messages but only the shared
  messages its utilities report (`sharedMessages`), so 103 of VMS 7.1's (APPENDED, BADDATA,
  BEGIN, CLOSEIN, ...) have no message on govax. Their texts weren't asked for, so they can't be
  added from this probe. *(Resolved in Phase 135: `testdata/pli135`'s P3 asked `$GETMSG` for each
  number, and `sharedMessages` is now VMS 7.1's whole table, ^X200 to ^X273, held to it by
  `TestPLI135Messages`. It corrected one of govax's: SHR$_NOFILES is "no files selected", where
  govax had DIRECTORY's own "no files found".)* Three system identifications are longer on govax,
  whose table is VMS 7.3's, than VMS 7.1's 15 characters: TARGET_GOTO_UNWIND (VMS 7.1's
  TARGET_GOTO_UNW), WAIT_CALLERS_MODE (WAIT_CALLERS_MO), SLICING_DISABLED (SLICING_DISABLE).
  `TestPLIMessagesAsVMS` lists them as known.
- **Status**: kept for the three identifications, which are VMS 7.3's; the shared messages are
  resolved.


## Conditions, access modes, and image exit

### [Phase 210] DCL in supervisor mode: choices without a probe

- **Where**: `internal/dclshell` (`subcli.go`, `dclpause.go`, `dclcontroly.go`),
  `internal/corevms` (`exit.go`, `ast.go`, `changemode.go`, and `leftStack` in
  `condition.go`), and `internal/cpu` (`handlefault.go`, `xfc.go`). The decisions are in
  `planning/PHASE-210 - DCL in supervisor mode.md`. The probe is `testdata/mode210`.
- **What**:
  - **Only LIB$PAUSE enters DCL through a CHMS.** On VMS, every callback of an image
    reaches DCL through a CHMS. In govax, the callbacks that read or change the state of
    DCL (symbols, the control keys, the command to chain to) remain Go code in the mode
    of the image. A program sees one difference: a CHMS of its own is always answered
    with CLI$_INVREQTYP. VMS 7.1 returned that status for the code `^X1234` (cases C1 and
    C4). The answer of VMS for other codes, and for a valid request, was not probed.
    *(Phase 211, subtask 14, probed nine codes, `testdata/svc211`'s C cases. VMS 7.1
    answered 0, `^X1234`, `^X7FFF`, `^X8000`, and `^XFFFF` with CLI$_INVREQTYP, and 2, 3,
    and 4 with SS$_ACCVIO. After code 1 the program did not continue and nothing was
    reported. govax now gives the same answers in every process; for code 1 the image
    exits with SS$_NORMAL. That VMS's image exited, with its exit handlers called, is
    not confirmed. A valid request is still not probed.)*
  - **EXIT at the prompt of LIB$PAUSE** lets the image exit, and its exit handlers are
    called with SS$_CLIFRCEXT, as after a Ctrl/Y. The probe image of `testdata/lib57`
    declared no exit handler, so this is not confirmed. `$STATUS` is SS$_NORMAL
    afterward, as on VMS 7.1 (case I3 of lib57).
  - **STOP at the Ctrl/Y level of a procedure** keeps `$STATUS` when a Ctrl/Y interrupted
    the image. VMS 7.1 leaves SS$_NORMAL at command level 0 (case Y1) and at the prompt
    of LIB$PAUSE in a procedure (case I6 of lib57). This remaining case was not probed.
    *(Replaced in Phase 211, subtask 15, from `testdata/dcl211`'s Y01 to Y05. At the Ctrl/Y
    prompt `$STATUS` is still the status of the procedure's last command. STOP leaves
    SS$_NORMAL when the Ctrl/Y interrupted an image, after a CONTINUE and a second Ctrl/Y
    too, and keeps `$STATUS` when the procedure was in DCL's WAIT with no image. EXIT keeps
    it marked as shown in both. govax does the same now (`stopCommand`).)*
  - **EXIT at an image whose stack pointer addresses no memory** ends the image with the
    access violation of its call of `$EXIT`, and `$STATUS` is kept. VMS was probed with
    STOP only (case Y2).
  - **A search for a condition handler in supervisor mode** looks only at frames on the
    supervisor stack. Where VMS ends such a search is not confirmed. The VMS DCL has
    condition handlers of its own in its frames.
  - **The new PSL of an exception.** A change mode handler that a process declared, and
    an inner mode that is entered for an AST, start with a PSL that has none of the flags
    of the interrupted code. For every other exception that `HandleFault` delivers
    through an SCB vector, only T and TP are cleared. The condition codes, DV, FU, IV,
    and FPD of the interrupted code remain set in the PSL of the handler. This is a
    suspected difference from the VAX architecture, and it is to be checked against the
    exception sequence in the VAX Architecture Reference Manual. Only the handlers of
    the microkernel are reached through such a vector.
    *(Resolved in Phase 211, subtask 3. The 1987 VAX Architecture Reference Manual's "Initiate
    Exception or Interrupt" clears CM, TP, FPD, DV, FU, IV, T, and the condition codes in the new
    PSL of every exception, change mode trap, and interrupt, and gives an interrupt's new PSL kernel
    mode as its previous mode. `HandleFault` now does both: `exceptionCleared`, and cpu's
    `TestHandleFaultNewPSL`, which tries each field for each kind of event.)*
  - **`$CANEXH`** for a handler that `$EXIT` has already taken from the list returns
    SS$_NOHANDLER, and the handler is still called. This was not probed.
    *(Resolved in Phase 211, subtask 14: VMS 7.1 did the same (`testdata/svc211`'s E1 to
    E4). An exit handler that cancels one still to be called, or itself, gets
    SS$_NOHANDLER, and the other handler is called. With an address of 0 the status is
    SS$_NORMAL, and the other handler is still called. Handlers are called last declared
    first (E0). `$FORCEX` of a process in DCL's WAIT, with no image, makes the image that
    it runs next exit at once with SS$_ABORT, as on govax (FX2).)*
  - **Known differences from the probe**, which multitest's `TestMode210Oracle` lists with
    their reasons. An image starts with 1 call frame above its own, and VMS shows 2
    (`ENTRY FRAMES`). A traced image that exits receives 2 trace traps, and VMS delivers
    7 (case T1), because the govax `$EXIT` is one instruction. `$EXIT` with no usable
    stack ends the image with the status of the access violation (case X5), and VMS ends
    it with two failures that depend on the contents of the stack. At the DCL prompt,
    JPI$_ASTCNT is 50 of the limit of 50, and VMS shows 48. The VMS DCL has 2 ASTs
    outstanding while it reads commands, and the probe does not show which they are, or
    what a process with no terminal shows.
    *(Resolved in Phase 212: the 2 ASTs are the Ctrl/T and Ctrl/Y enables of the SYSTEM
    account, and govax charges one AST for each control key that is enabled. A session
    with Ctrl/Y alone shows 49.)*
  - **A condition that no handler handles in kernel mode** deletes the process. On VMS,
    that condition is a fatal bugcheck, which stops the system. For executive mode, VMS
    and govax both delete the process. govax first reports the condition at the
    terminal of the process, with the dump that EXE$EXCMSG writes. What VMS writes at
    the terminal for a bugcheck from executive mode is not confirmed.
  - **`$FORCEX` of a process that runs no image.** The user-mode AST remains queued, and
    the next image that the process runs exits at once. By section 23.3.3 of the book,
    DCL runs an image down before the next image only if one is still present, so the
    AST would remain queued on VMS too. This was not probed.
  - **Process 1 of a single-user govax** follows the model, with 3 differences. Its DCL
    is the console, which is Go code on the goroutine of the engine, and it has no CLI
    stub. Once the microkernel has initialized, the CPU is in supervisor mode on the
    supervisor stack while the console reads commands, and RUN starts each image in user
    mode on a new user stack. The differences are the following. LIB$PAUSE reads the
    Ctrl/Y level from its own Go routine, and no CHMS occurs. The change mode handler for
    supervisor mode is 3 instructions that RUN writes, which answer every CHMS with
    CLI$_INVREQTYP. An image that RUN starts while the CPU is in kernel mode, before the
    microkernel has initialized, is called from a frame of the console on the kernel
    stack.
  - **Process 1 is never deleted.** A `$DELPRC` that an image of process 1 issues for
    itself, and a `$EXIT` from executive or kernel mode, end the image, and the console
    continues. In every other process, each of them deletes the process, as on VMS.
- **Status**: open (unconfirmed or govax's own).

### [Phase 209] An error in the search for a condition handler

- **Where**: `internal/corevms` (`condition.go`'s "An error in the search",
  `searchFailure`, `unusableSignal`; `ast.go`'s `enterASTMode`); held to
  `testdata/cond209` by multitest's `TestCond209Oracle`. The phase's decisions are
  `docs/planning/PHASE-209 - a process's failure.md`.
- **What** (unconfirmed rules the probe doesn't settle, and govax's own choices):
  - **SYS$SRCHANDLER reached with nothing being dispatched**: the access violation's
    address is 0, as VMS's was both times the probe asked; VMS's is whatever its search
    read from the stack.
  - **The dispatcher's other faults**: a fault while a condition is continued or unwound
    (a handler made the arrays' page no-access) is an error in the search at govax, since
    it happens at SYS$SRCHANDLER; VMS was asked only about the call of a handler.
  - **A signal array's count a handler ruined** (fewer than 3, more than 256): an error
    in the search; VMS's catch-all isn't seen.
  - **An AST that can't be delivered** (its frame can't be pushed on the stack) is an
    access violation at govax; VMS's condition is SS$_ASTFLT (the Internals book's Table
    4-2).
  - **SYS$CLI's unknown request** is answered CLI$_INVREQTYP, the status of the callback
    a process without a CLI has (the book's 20.3.1); DCL's own callback isn't seen.
  - **With paging off** the user stack doesn't grow, so a reference below it is an access
    violation where VMS (and govax with paging on) makes pages of zeros; cond209's X3 and
    X4 differ there.
- **Status**: open (unconfirmed or govax's own).

### [Phase 209] What an image can do to its own stack, PSL, and ASTs

- **Where**: `internal/corevms` (`condition.go`'s
  `searchSlice`, `unwind.go`'s `maxUnwindFrames`, `ast.go`'s `serviceSysClrast`),
  `internal/machine/run.go` (`ImageClearedPSL`); held by multitest's `TestImageDamage209`, `TestSearchLoop209`,
  `TestControlYDeaf209`, and `TestProcessAbuseRandom209`. The phase's decisions are
  `docs/planning/PHASE-209 - a process's failure.md` (Decisions 22 to 30).
- **What** (govax's own choices, none probed on VMS):
  - **The user stack outlasts the image.** VMS creates the user stack for each image and
    deletes it at rundown, and DCL runs on the supervisor stack (the Internals book's
    16.2.1.3 and 21.1.1.3). govax's CLI ran in user mode on the one user stack, so
    rundown repaired the stack's pages and the CLI restored its own frames and cleared
    the PSL's flags. A page whose contents an image changed kept them. *(Resolved in
    Phase 210. The CLI runs in supervisor mode on the supervisor stack, with its own
    PSL, and the user stack belongs to the image. Rundown deletes the stack. With paging
    off, rundown instead resets each page that is reserved for the stack to a
    demand-zero page. Every image therefore starts on a stack of zeros, as on VMS 7.1
    (cases K0 to K3 of `testdata/mode210`). Process 1 of a single-user govax follows the
    same rules. Its console is in supervisor mode on the supervisor stack, and its image
    starts in user mode on a new user stack.)*
  - **A chain of frames that loops** is searched for as long as the user allows, as on
    VMS (the book's 4.3.2: the search ends only at a saved FP of 0), in parts of 128
    frames so that the system runs on. Not probed: a looping search on VMS can be stopped
    only from another process if the image disabled nothing, and by Ctrl/Y otherwise.
  - **`$UNWIND` of more than 4,194,304 frames** returns SS$_INSFRAME before anything is
    unwound. VMS would walk a looped chain as many times as the depth asks; what it
    answers for a depth it can't reach on a sound chain is SS$_INSFRAME too.
  - **An AST's saved PSL that REI would refuse** (a more privileged mode, IPL above 0, a
    must-be-zero bit) is a reserved operand fault at the AST's exit, R0 and R1 restored
    and the PC and PSL left on the stack. VMS returns through an REI in EXE$ASTRET, so
    the fault is the same; the PC it reports and what it leaves on the stack aren't seen.
  - **DCL's Ctrl/Y AST** runs in user mode at govax, by a supervisor-mode AST's rules
    (not held back by `$SETAST` or a running user-mode AST). `$GETJPI`'s JPI$_ASTACT
    shows no mode's AST active while it runs; what VMS shows while DCL holds an image at
    its Ctrl/Y prompt isn't seen. An image in the Ctrl/Y AST with no stack to take it on
    ends, where VMS's DCL, on its own stack, would still prompt. *(Resolved in Phase 210.
    The AST is a supervisor-mode AST on the supervisor stack, with its own PSL. An image
    with no stack is interrupted, and DCL prompts. VMS 7.1 reports JPI$_ASTACT 0 at the
    Ctrl/Y prompt (cases Y1 to Y3 of `testdata/mode210`), and govax does too, because
    DCL sets its AST aside while it reads.)*
- **Status**: open (unconfirmed or govax's own).

### [Phase 94] The end of an inner mode's handler search

- **Where**: `internal/corevms/condition.go`'s `leftStack`; `TestInnerModeConditionSearch`.
- **What**: a condition raised in kernel or executive mode, in a routine `$CMKRNL` or `$CMEXEC` called, is searched
  for in the frames on that mode's stack (in S0) alone: the first saved FP leading out of S0 ends the search as a
  saved FP of 0 does, and the catch-all takes the condition. The Internals book (4.3.2) has the search on "the stack
  of the access mode" the condition is reported to, but not where VMS ends it; an unhandled kernel-mode condition is
  a bugcheck on VMS, so no probe asks. govax used to call the program's user-mode handlers in kernel mode, and their
  unwind left the kernel stack 4 bytes off (testdata/priv94's rehearsal).
- **Status**: kept, unconfirmed.

### [Phase 26] Condition dispatch simplifications

- **Where**: `internal/corevms/condition.go`, `internal/cpu/handlefault.go`.
- **What**:
  - Only exceptions kernel.asm's SCB sends to `console$handler` are
    dispatched (access violation, translation not valid, privileged and
    reserved instructions, reserved operand and addressing mode,
    arithmetic). Breakpoint, trace, and compatibility-mode exceptions
    aren't signaled.
  - ~~Every exception is still delivered as a fault: the signal array's
    PC is the faulting instruction's, even for the arithmetic *traps*
    (types 1-7), whose architected PC is the next instruction's.~~
    Resolved: the arithmetic traps save the next instruction's PC
    (`cpu.Engine.arithmeticTrap`), INDEX's subscript range trap since
    Phase 70 (see "[Phase 70] Integer overflow and divide-by-zero never
    trapped").
  - An exception on the interrupt stack, or one whose stack can't be
    written, goes to the console's report instead of VMS's fatal-error
    handling.
  - The catch-all prints no traceback, and writes its message to the
    console terminal (VMS's goes to `SYS$ERROR` and `SYS$OUTPUT`).
    *(The traceback resolved in Phase 70: the catch-all lists the call frames,
    corevms's `TestTraceback_severe`.)*
  - On VMS the kernel dispatches an exception in the mode it happened
    in only after checking that mode's stack; govax pushes the arrays
    on whatever stack is current.
  - `LIB$SIGNAL`/`LIB$STOP` (subtask 33) put 0 in the mechanism array's
    R0, where VMS puts the caller's R0: the shim stub's
    `MOVL #code, R0` has replaced it before the shim runs. So a handler
    that continues without setting it makes `LIB$SIGNAL` return 0. Fixed
    2026-11-01 (Phase 83, subtask 6; VMS 7.1's answer is `testdata/for83`'s
    part C): `corevms.CallerR0Stub` pushes R0 first.
  - `$UNWIND` (subtask 34) from a vectored handler with no `depadr`
    does nothing: the default depth is the establisher's plus one, and a
    vectored handler has no establisher frame. `newpc` is taken as the
    resume address itself.
- **Status**: open, by design.

### [Phase 82] An image with a VEC section runs

`testdata/link82`'s C29 links a module whose BLK section is VEC first, so the section is VEC,
with ordinary data in it. VMS V7.1 won't activate it: `%DCL-W-ACTIMAGE`, `-CLI-E-IMGNAME`,
`-SYSTEM-F-BADVEC, invalid change mode or message vector`. govax has no protected images and runs
it. One case can't say what makes a vector valid (a real one would presumably be activated), so
nothing is changed until a program needs it. `TestLink82Oracle` lists the case.


## Terminals

### [Phase 143] The terminal driver's line editing (the multiuser program)

- **Where**: `internal/ttline` (the editor; its echo table is `echo.go`). The phase's
  decisions and probe list are `docs/planning/PHASE-143 - terminal line editing.md`.
- **What**: the editor follows the OpenVMS User's Manual (7.3-1), the DCL Dictionary,
  and VSI's I/O User's Reference Manual (an 8.x edition), and what the phase's probe
  (subtask 8, `testdata/tt143`) recorded VMS V7.1 sending a VT100, which
  `internal/corevms/probe143_test.go` replays. **Unconfirmed rules**, govax's choices:
  - The bytes each edit echoes are the probe's (*confirmed*, 2026-12-05): a backspace
    to move left, the character to move right; DEL is BS SPACE BS; overstrike echoes the
    new character alone; insert, DEL, and Ctrl/J in the middle rewrite the rest of the
    line (a tab as spaces), then `ESC [ K`, then move back; Ctrl/H is CR and the prompt
    again (CR alone on a wrapped row); with line editing on, Ctrl/U, Ctrl/X, and Ctrl/R
    redraw in place (CR, `ESC [ K`, the prompt, the line, `ESC [ K`, back to the
    cursor); a terminator other than Return is echoed as itself. Still unconfirmed: a
    move back of 10 columns or more is written `CSI nnn D` (the probe saw 7 backspaces
    and `CSI 010 D`) *(Resolved in Phase 151, step 6b: VMS V7.1 wrote `CSI 009 D` and
    `CSI 011 D`; govax writes the sequence from 8 columns, unconfirmed for 8)*; Ctrl/E's echo (not probed: simh's stop key); `ESC [ A` up a row
    for DEL at a wrapped row's start; a refused key echoes BEL; Ctrl/U on a wrapped
    row erases back to the row's start *(confirmed by Phase 151's probe, T04; its echo,
    which govax wrote as a move back, was VMS V7.1's in-place redraw of that row, CR,
    `ESC [ K`, the rest of the line, `ESC [ K`, as govax writes it since step 6f)*. In a
    read with no echo (a password's), Ctrl/U and Ctrl/X write the prompt again
    *(Resolved in Phase 151, step 6f: VMS V7.1 wrote nothing at SET PASSWORD's prompt,
    P06, and govax doesn't either)*.
  - Ctrl/J erases the word terminators just before the cursor, then the word before
    them.
  - Up past the oldest recalled line does nothing (unconfirmed: the probe's 25
    commands didn't reach it) *(Resolved in Phase 151, step 6b: in DCL's buffer VMS V7.1
    drew an empty line, and again at each Up, as with the buffer erased (C08); govax does,
    and treats the debugger's buffer alike, unconfirmed)*; Down past the newest gives an empty line, and with DCL's
    buffer gives it again at each press (*confirmed*). A recalled line is drawn in
    place, from the cursor's row (*confirmed*): the driver's own recall as CR,
    `ESC [ K`, the prompt, `ESC [ K`, the line; DCL's as CR, `ESC [ K`, the prompt, the
    line, after Ctrl/B (0x02) for Ctrl/B and Up, which on VMS end DCL's read and are
    echoed as terminators are.
  - DEL at the start of an empty row that the line wrapped onto erases the last
    character of the row above and moves there (the User's Manual, 2.8.1, says DEL is
    the way back; the echo is govax's).
  - With line editing off, Ctrl/U and Ctrl/X in a read with a prompt write a new line,
    the prompt again, and `ESC [ K` (*confirmed*); with no prompt they erase the line
    from the screen. A read with no prompt at the left margin (the Windows console's)
    moves with backspaces where VMS writes the prompt again.
  - With line editing on, a key in a read's own terminator mask that is not an editing
    key ends the line; Return and Ctrl/Z always do.
  - Ctrl/V: after it, a terminator ends the line; DEL, Ctrl/U, and Ctrl/X keep their
    meanings; other control keys do nothing (*confirmed* for Ctrl/D, echoed as itself,
    Ctrl/H, and Ctrl/U).
  - F6 (`CSI 17~`) is Ctrl/C and F10 (`CSI 21~`) Ctrl/Z, mapped by the editor, unless
    the read takes escape sequences as they come.
  - In a read with neither line editing nor escape sequences, an escape sequence is
    dropped; a bad one is dropped and the byte that broke it is a key of its own. In
    the middle of a sequence a control character is passed over, but Return, which
    makes it bad and is its last byte (*confirmed* for Ctrl/A then Return in an
    `IO$M_ESCAPE` read: SS$_BADESCAPE, the terminator `ESC [ CR`), and ESC.
  - Ctrl/Z echoes Exit and a new line whenever it ends a line: on an ANSI terminal
    (ANSI_CRT or DEC_CRT) ` Exit ` in reverse video between save-cursor and
    restore-cursor (*confirmed* on a VT100, empty line and after text), otherwise
    `*Exit*` (seen on simh's console with no terminal type). Ctrl/C's and Ctrl/Y's
    Interrupt and Ctrl/O's Output off are written the same way (*confirmed* on a
    VT100), each between new lines; Output on too (unconfirmed). *(Phase 151's probe,
    T07, T08, and D04: a blank row follows each, VMS's next record or prompt starting
    with its line feed; govax writes the blank row with the notice since step 6f.)*
    *(Confirmed in Phase 211, subtask 18b: Output on is written as Output off is, and
    the bytes around both are govax's (`testdata/tty211`'s O01 to O03).)*
  - An `IO$_TTYREADALL` read takes the control keys as data, but Ctrl/S and Ctrl/Q
    (*confirmed* for Ctrl/Y, echoed as itself; unconfirmed for Ctrl/C, Ctrl/O, Ctrl/T,
    and Ctrl/X). An `IO$M_NOFILTR` read ends at DEL, echoed as itself (*confirmed*).
  - A UTF-8 character is one character for the cursor and for DEL; a byte that starts
    no complete UTF-8 character is a character of its own (DEC's 8-bit set). Lowercase
    conversion (CVTLOW, NOLOWERCASE) applies to `a`-`z` only.
  - RECALL (`internal/dclshell/recall.go`): RECALL 0 gives `%DCL-W-CMDNOTFND`.
    `/INPUT` and `/OUTPUT` with a wildcard give RMS's WLD. A RECALL that the grammar
    refuses is not stored either. A blank line in an `/INPUT` file is skipped.
    (Confirmed by the author on simh's VMS 7.3, 2026-12-05: RECALL/ALL's numbers
    right-aligned in three columns; a number past the buffer's end recalls the oldest
    command; with the buffer empty a number recalls nothing, silently, while text gives
    CMDNOTFND, as text no command starts with does.)
  - On a terminal that the host edits (a subprocess at the single-user console), a
    recalled command is written after the prompt and what is typed is added to its end:
    the host's driver can't edit text it didn't read. On VMS the whole line can be
    edited.
  - DCL's recall buffer holds 254 commands, the DCL Dictionary's number: the User's
    Manual's 20 for a VAX is wrong for VMS V7.1, whose RECALL/ALL listed 25
    (unconfirmed how many more it holds) *(confirmed by Phase 151's probe, T06: 254)*.
  - Left for DCL on a driven terminal (Phase 145), from the probe: after a read ended
    by an escape sequence that is no editing key (PF1, `CSI 31~`), VMS's DCL writes a
    new line and prompts again with the line typed so far; Up and Down, with line
    editing off, are still recalled by DCL; `RECALL ZZZ` with no match gave
    `%DCL-W-UNDSYM` (`\ZZZ\`), not CMDNOTFND as `RECALL RECALL` did; and `W "z"`
    then Ctrl/Z ran the command with no end of file after it, where a driven
    terminal's next line read gets one (above). *(Resolved in Phase 144: a session's DCL
    does all four, `internal/multitest`'s `TestDCLOnDrivenTerminal` holding it to the
    probe's bytes. Govax's reading of the RECALL rule, unconfirmed: text that names no
    verb and no symbol is UNDSYM, else CMDNOTFND. Ctrl/Z on an empty line at a
    session's prompt writes Exit and prompts again.)*
  - Driven terminals (`internal/corevms/driven.go`): Ctrl/Z after text ends a line
    read, and the next line read is the end of the input, echoing its prompt and
    Exit, as govax's console prompt does. A line read ended by a terminator other
    than Return or Ctrl/Z is given as a line. DECC$GETS and EXE$INPUT get a newline
    for Ctrl/Z. A Ctrl/C or Ctrl/Y that nothing takes, at a terminal no process is
    attached to, is ignored; one left for DCL echoes Interrupt at once. A line
    read being edited when one is taken starts again with its prompt.
  - Timed reads (`IO$M_TIMED`, subtask 4b): on a driven terminal the limit starts
    again after a key at the next service pass, not at the key itself, so it can run
    up to one pass long. A write that goes out over the read starts it again, at the
    next service pass too. On a terminal the host edits, the limit is the whole read's, since
    govax sees the line only when the host's driver ends it; there the read gets what
    the host has passed on. With the scheduler off, a timed read has no limit.
  - A driven terminal's output queue (`internal/corevms/outq.go`, subtask 5):
    - Ctrl/O echoes Output off and Output on, each on a row of its own (above). Typed
      during a read, the prompt and line are shown again after it (unconfirmed).
      *(Resolved in Phase 151, step 6f: at DCL's prompt VMS V7.1 echoed nothing for
      Ctrl/O, and the command's output after it was shown (T07): Ctrl/O typed while a
      read waits does nothing.)*
    - A write that goes out while a read's line is shown (a breakthrough, or any write
      before the read has a key) is put on a row of its own, and the prompt and line
      are not shown again after it (*confirmed*: the probe's R19 and R20), unless it
      has `IO$M_REFRESH` (unconfirmed).
    - The water marks are 4,096 and 1,024 bytes of formatted output, govax's choice.
    - The writers that wait for a started read or the water mark are `$QIO` writes
      (left pending), RMS's `$PUT` to the terminal, `PutOutput` (LIB$PUT_OUTPUT, a
      subprocess's DCL), DECC$PRINTF, and EXE$WRITE. Any other write (OPCOM's and the
      pager's notices, a process with the scheduler off) never waits: a started read
      holds it in the driver until the read ends, and it may take the queue past the
      high-water mark. A synchronous writer under Ctrl/O gets its usual status; only a
      `$QIO` write gets SS$_CONTROLO.
      *(Phase 211, subtask 18b: DCL's WRITE is the exception that VMS 7.1 showed.
      `$STATUS` after a procedure whose last WRITE went to the terminal under Ctrl/O was
      `%X10010609`, RMS$_CONTROLO with the bit that keeps its message from being shown,
      and govax's WRITE leaves that now (`testdata/tty211`'s O02 and O03; dclshell's
      `writeCommand`). Output is on again at DCL's next prompt.)*
    - A write after a hang-up completes with SS$_ABORT, as a read does; what was
      queued is thrown away. *(Resolved in Phase 144: both complete with SS$_HANGUP, as
      the I/O manual's 5.1.3.1 says.)*
    - A newline becomes CR LF; a line feed after a carriage return stays a line feed.
      Form feeds are sent as they are (no line feeds to the page's end without
      MECHFORM). *(Resolved in Phase 178: line feeds to the next page's top, `outq.go`'s
      `formFeed`.)* `IO$_WRITEPBLK` is not formatted, as `IO$M_NOFORMAT`.
  - A driven terminal's characteristics (`internal/corevms/termchars.go`, subtask 6):
    read from its device record when a read is armed and at each write, so a change
    takes effect at the next one; a key typed before then (Ctrl/S with TTSYNC newly
    off, a key with NOTYPE_AHEAD newly set) still meets the old ones. A driven
    terminal whose record is missing, or has no characteristics at all, is given the
    User's Manual's SHOW TERMINAL example's (a VT100, 80 by 24 unless its line reports
    a size). A line that reports a new size (a resized window) sets the record's width
    and page length at the next look; VMS has no such thing. NOLOWERCASE makes output
    uppercase too, as the I/O manual's output formatting says. With PASTHRU a write
    is not formatted and a read's line is not shown again after a breakthrough; its
    keys are data, but the read's terminators still end it.
  - The Windows console's programs' reads (`cmd/govax/linediscipline.go`, subtask 7),
    edited by `ttline` with line editing on: an escape sequence that is no editing key
    is dropped rather than ending the line, since the pump takes cooked lines. The
    editor knows neither the console's width nor the column the program's prompt left
    the cursor in, so it doesn't wrap; the console wraps a long line, and the cursor
    can't be moved back over the wrap. With SET TERMINAL/NOECHO the line isn't edited
    and a control key of the default terminator set ends it, given on with a newline.
    Checked on Windows by the author with FCALC (2026-12-05).
- **Status**: open. The phase is done (2026-12-05); the rules above not marked
  *confirmed* stay govax's choices until a probe settles them. The four items "left
  for DCL on a driven terminal" were done in Phase 144.

### [Phase 141] Terminals as objects (the multiuser program)

- **Where**: `internal/corevms/termobj.go` (`Terminal`, `channelTerminal`,
  `TerminalDevice`), `internal/corevms/ttdriver.go`, `internal/corevms/attach.go`,
  `internal/rms/create.go` (`TerminalFinder`). The program's plan and its
  probe list are `docs/planning/PHASE-141 - multiuser.md`.
- **What**:
  - **Unconfirmed rules**, govax's choices until the program's probe round:
    - A read or write `$QIO` on a terminal device that has no line (a device DEFINE/DEVICE
      made, with no Terminal behind it) is refused with SS$_DEVOFFLINE as the service's
      status; IO$_SENSEMODE and IO$_SETMODE still work on the device record. Before Phase
      141 every terminal device was the console. *(Resolved in Phase 151, step 6c: as
      VMS V7.1 did in the probe's T01, a write to such an idle unit completes with
      SS$_NORMAL and its count, the bytes going nowhere, and a read waits, a timed one
      ending with SS$_TIMEOUT. govax's choice, unconfirmed: a read still waiting when a
      login takes the unit ends with SS$_ABORT.)*
    - RMS's `$OPEN` and `$CREATE` bind a file to the terminal only when its device is the
      process's own terminal; another terminal device is opened as a disk would be, and
      fails as one with nothing mounted. On VMS another terminal can be opened if it isn't
      allocated to someone else. `$RENAME` refuses any terminal device (RMS$_IOP), where
      it used to refuse only TTA0. *(Resolved in Phase 151, step 6c, from the probe's
      T02: RMS and DCL's OPEN open an idle unit, a `$PUT` or WRITE going nowhere; DCL's
      OPEN of the process's own terminal by name (TT:) reads and writes the terminal, as
      it hadn't before; RENAME of a terminal, as the old name, is
      `%RENAME-E-OPENIN, error opening TTA2:[dir].; as input` with `-RMS-E-FNF`, the
      device as typed (TT:, not the unit). govax's choices, unconfirmed: a terminal
      someone else is at, or one allocated to another process, is SS$_DEVALLOC; DCL's
      READ of an idle unit is at its end at once, where VMS's would wait for a line
      nobody types (an image's `$GET` does wait); a terminal as `$RENAME`'s new name
      stays RMS$_IOP.)*
- **Status**: open. Both rules were settled by Phase 151's probe; what each left (an aborted
  read, SS$_DEVALLOC, an idle unit's READ) is kept as govax's choice until a probe with a
  second login reaches another's terminal (the Phase 151 entry's list).

### [Phase 177] DCL's prompt and records at a terminal: what is left

- **Where**: `internal/corevms`'s driven terminal (`driven.go`'s `promptText`, `outq.go`'s
  `format` and `cursorState`); `docs/planning/PHASE-177 - connections.md`, subtask 3, which
  resolved the Phase 176 entry (now in DEVIATIONS-RESOLVED.md).
- **What**: the rules govax follows were read from the probes' records; these parts differ
  from VMS, or no record settles them:
  - **DCL's recall** (Ctrl/B, Up) wrote `\x02\r\x1b[K\0\0\0$ ` on VMS 7.1, three NULs before
    the prompt (testdata/tt143); govax's driver writes its stored prompt again, one NUL.
    *(Resolved in Phase 211, subtask 9: a prompt of DCL's written again for a recalled line has
    three NULs, and so has the one that Ctrl/X writes with line editing off, where Ctrl/U writes
    `\r\0$ ` (`ttline`'s `redrawnPrompt`; testdata/tt143's B01 and B04). corevms's tt143 oracle now
    compares the NULs.)*
  - **The debugger's prompt** came after CR LF and eight NULs (`\r\n\0\0\0\0\0\0\0\0DBG> `,
    testdata/mu151); govax writes `DBG> ` as it is, with no fill.
    *(Resolved in Phase 211, subtask 9: eight NULs before `DBG> `, after a carriage return, or after
    CR LF for a session's first prompt (`corevms`'s `promptText`, `TerminalReadOptions.Debugger`).
    VMS's record has CR LF only there, after the modes that its debugger sets; after a Ctrl/C and
    after a command's output it wrote a carriage return. multitest's mu151 oracle compares the fill
    before every prompt (`mu151CompareFill`). Unconfirmed: how VMS's debugger writes its prompt
    again for a recalled line.)*
    *(Confirmed in Phase 211, subtask 18b: for a line recalled with Up or with Ctrl/B, VMS's
    debugger wrote a carriage return, nine NULs, `DBG> `, and the line, one NUL more than before
    a prompt, and so does govax (`testdata/tty211`'s D01).)*
  - **Unconfirmed**: that a `$QIO` write without carriage control after a line read gets the
    owed CR, as a record does (every record seen was RMS's); that INQUIRE's, READ/PROMPT's,
    and the front end's questions are written as RMS's prompts (a CR first), as DCL's parameter
    prompts and HELP's `Topic?` were; that DCL's continuation prompt `_$ ` has the NUL as `$ `
    does; and the prompt after one of govax's console messages (DEBUG traces), which end with a
    bare CR: govax writes LF, CR, and the prompt.
    *(Confirmed in Phase 211, subtask 18b, all but the last: `testdata/tty211`'s W01 (a `$QIO`
    write with no carriage control after a line read gets the owed CR), I01 and I02 (INQUIRE's
    and READ/PROMPT's prompts at the terminal and in a procedure), and I03 (`_$ ` has no NUL:
    `\r_$ `, as testdata/bck196's E01 showed), each matched by govax byte for byte in
    multitest's `TestTty211Oracle`. The same probe's Y01 added a rule: a Ctrl/Y at INQUIRE's
    prompt leaves the symbol undefined, and at READ's prompt gives the symbol what was typed,
    READ's status normal; `$STATUS` is unchanged by either (dclshell's `readTerminalCut`).)*

### [Phase 178] A terminal's form feeds, SET TERMINAL's modes, and DUMP's form

- **Where**: `internal/corevms/outq.go`'s `formFeed`, `internal/dclcmd/terminal.go`'s
  `sendTerminalModes`, `internal/dclcmd/dump.go`; `docs/planning/PHASE-178 - running
  probes.md`, subtask 3, from `testdata/xch178`, with `testdata/edt172`'s F01, edt166's and
  ana163's DUMPs, and the SET TERMINALs in the captures since Phase 166. Held to xch178 by
  `TestXCH178Terminal`.
- **What**: what the records settle govax now does; these parts they don't:
  - **A form feed's CR**: VMS 7.1 sent a form feed at a /NOFORM terminal as `a` line feeds,
    a CR, and `b` more, `a+b` the line feeds to the next page's top; `b` was 0 to 4, by no
    rule the records fit (2 of 14, 2 of 10, 3 of 23, 1 of 9, 3 of 18). govax sends the CR
    after the last, as the I/O User's Reference Manual's 5.3.2 says; the screen is the
    same. The oracles compare a run of line ends as one.
  - **The rows counted**: govax counts every line feed it sends, the echo's and a wrap's
    too, from the session's start, and a form feed sent under /FORM puts the count at the
    top of a page. xch178's T01 sent one line feed more than that count from DUMP's last
    page break gives, so something between (CREATE's typed lines, Ctrl/Z's Exit, the
    wraps of L01's line of 300) counted differently at VMS. Unconfirmed.
  - **SET TERMINAL**: ESC = for a terminal set /APPLICATION_KEYPAD (no probe set it);
    nothing sent to a terminal SET TERMINAL names that isn't the command's own; /INQUIRE's
    own sequences are as they were. govax's choices. The sequences reach the single-user
    console's host terminal too, as VMS's reach a VT100: an emulator that honours
    `CSI ? 3 h` switches to 132 columns.
  - **DUMP**: pages of 60 lines, a record's lines moved whole to the next page when they
    don't fit (both records show it); a record longer than a page goes on over the next
    ones (no probe dumped one), and blocks page as records do (none was dumped past a
    page). /WIDTH takes 80 or 132, anything else CLI-W-IVVALU; a /OUTPUT file gets the
    132-column form. Unconfirmed.
- **Status**: open.

### [Phase 203] A vertical tab and a line feed in a written record

- **Where**: `internal/corevms/outq.go`'s `format` (`ttVerticalTabLines`);
  `docs/planning/PHASE-203 - tapes milestone.md`, subtask 8, from `testdata/ms203`'s F02
  and G01, where DIFFERENCES showed records holding every byte, LF, VT, FF, and CR one
  after another. Held to ms203 by multitest's `TestMS203Oracle`, which compares a run
  of line ends as one.
- **What**: what the records settle govax now does; these parts they don't:
  - **A vertical tab**: govax sends four line feeds for a VT at a /NOFORM terminal, each
    a row counted, as the I/O User's Reference Manual doesn't say. The records fit four
    where one crossed a page: 29 line feeds for the LF, VT, and FF, the form feed's 24
    a whole page, so the LF and VT had reached its top. The other runs give no count
    (a form feed within a page goes to the same top whatever the VT added).
    Unconfirmed past that one run.
  - **A record's LF**: VMS 7.1 sent the record's LF byte as a line feed alone, the
    cursor's column kept; govax's formatted write sends a newline as CR LF, its Go
    callers' text being lines. The screen differs only for text after an LF in the
    middle of a record.
  - **The form feed's CR**: these runs put it 4, 2, 2, 4, 2, and 4 line feeds before
    the last, as the Phase 178 entry's did by no rule.
- **Status**: open.

### [2026-10-06] The control keys (Ctrl/C, Ctrl/Y, Ctrl/Z): choices unconfirmed

- **Where**: `cmd/govax/attention.go`, `cmd/govax/terminal_unix.go`,
  `internal/rms/terminal.go`, `internal/debugger/debugger.go`.
- **What**: the keys follow VMS's meanings (`HELP KEYS`); the author
  confirmed on simh that both CTRL/C and CTRL/Y echo `*Interrupt*` during
  a run, that CTRL/Z echoes `*Exit*` on an empty line, and that CTRL/Z
  after text ends the line with the end of file left for the next read.
  Chosen without a check:
  - CTRL/C at a prompt echoes `*Interrupt*` too, and cancels the line.
    *(Resolved in Phase 152: at a terminal govax's driver edits the
    prompt's line and echoes `Interrupt` in reverse video, VMS 7.1's echo
    (testdata/tt143's A22), for Ctrl/C and Ctrl/Y alike.)*
  - CTRL/Y ends govax itself (there is no DCL to return to).
    *(Resolved in Phase 149: Ctrl/Y interrupts to DCL's prompt with the
    program paused, as on VMS, and cancels the line at a prompt; only
    LOGOUT, or EXIT, ends govax.)* At the console's prompt CTRL/Z only echoes `*Exit*`, as at DCL's (the
    author's call, 2026-10-06); Ctrl-D on an empty line does nothing
    (readline would take it as the end of input and end govax).
    *(Resolved in Phase 152: at a terminal, Ctrl/Z at the `$` prompt
    echoes `Exit` in reverse video and DCL prompts again, as VMS 7.1 did
    (tt143); Ctrl/D is the driver's Left, and readline is gone.)*
  - A Ctrl-C stopping a run the console started returns to the console,
    not DBG> (Phase 42's Decision 2 opened a session): VMS's DCL takes
    the CTRL/C. DEBUG then examines the stopped program. A new RUN
    doesn't run down the interrupted image first.
  - CTRL/Z after text: the record is the text, and the end of file is
    the next `$GET`'s. A `$QIO` read gets CTRL/Z as its terminator in
    both reads (the default terminator set has it).
  - The echoes go where the cursor is, followed by a new line.
    *(Resolved in Phase 152 for a terminal, whose driver echoes as VMS
    7.1's did; this stands for a one-shot command whose output isn't the
    terminal, which the host edits.)*
  - Without vmsTerminalMode (not macOS or Linux, or input that isn't a
    terminal), only Ctrl-C works, and Ctrl-Y and Ctrl-Z keep the host's
    meanings while a program runs. *(Since Phase 152 this is only a
    one-shot command whose output isn't the terminal, on Windows or a
    host other than macOS and Linux: every other terminal is driven,
    with VMS's keys on every host.)*
- **Status**: open for two bullets only, the Ctrl-C that stops a run the
  console started and CTRL/Z in a `$QIO` read. Every other bullet carries its
  resolution (Phases 149 and 152).

### [Phase 26] Terminal `$QIO` simplifications

- **Where**: `internal/corevms/qio.go`, `internal/corevms/ttdriver.go`.
- **What**:
  - ~~Every terminal request completes before `$QIO` returns. A read with
    no input typed yet blocks the whole emulator until the host delivers
    a line.~~ (Mailbox requests can wait, since subtask 29.) Fixed
    2026-10-09 (Phase 49, subtask 10): with the scheduler on, a read
    whose line isn't there stays pending and completes when it's typed;
    with the scheduler off a read still blocks.
  - Only terminals and mailboxes have drivers. A `$QIO` to any other
    device (a disk, say) is `SS$_ILLIOFUNC`, where VMS would perform the
    I/O.
    *(Resolved in Phase 26's own later subtasks for disks (the entry "Disk
    `$QIO` simplifications" below), and in Phase 198 for tapes
    (`corevms/tapedriver.go`).)*
  - Every terminal is the console: reads come from the host's input,
    which is line-buffered and already echoed by the host (or not echoed
    at all, when redirected). So `IO$M_NOECHO`/`TRMNOECHO` change
    nothing, there's no line editing, and a host newline stands for
    RETURN. The end of the host's input is `SS$_ENDOFFILE`. *(Resolved in Phase 143 for a driven
    terminal, which edits and echoes each key as VMS's driver does; the
    single-user console is still host-edited.)* *(Resolved in Phase 152
    for the single-user console at a terminal, which is driven; it
    stands only for input that isn't a terminal, and a one-shot command
    whose output isn't one.)*
  - `IO$M_TIMED` with a zero time limit reads only characters already
    buffered; a nonzero limit is ignored (the read waits indefinitely). *(Resolved in Phase 143: a nonzero limit
    is the time between keys on a driven terminal, and the whole read's on
    the host-edited console.)*
  - `IO$M_NOFILTR`, `REFRESH`, `ESCAPE`, `DSABLMBX`, and the write
    modifiers are accepted and have no effect. *(Resolved in Phase 143 for a
    driven terminal: `NOFILTR`, `REFRESH`, `ESCAPE`, `BREAKTHRU`,
    `CANCTRLO`, and `NOFORMAT` act; `DSABLMBX` still doesn't.)* `IO$_SETMODE` with
    `IO$M_OUTBAND`, `HANGUP`, and the other modifiers succeeds without
    doing anything. (`IO$M_CTRLCAST` and `CTRLYAST` work since subtask
    27; see the CTRL/C entry below.)
  - `IO$_SENSEMODE`'s IOSB reports no line speeds, fill counts, or
    parity.
  - No `BIOLM`/`DIOLM`/`BYTLM`/`ASTLM` quotas (`SS$_EXQUOTA`),
    `SS$_INSFMEM`, `SS$_DEVOFFLINE`, or network functions.
    *(Resolved in Phase 212: the quotas. A pending request holds one of BIOLM, a read holds its bytes of BYTLM, and its AST holds one of ASTLM. Past a limit, the process waits in RWAST or RWQUO, or receives SS$_EXQUOTA when resource wait mode is off.)*

- **Status**: open, by design.

### [Phase 26] CTRL/C and CTRL/Y AST simplifications

- **Where**: `internal/corevms/ctrlast.go`, `internal/cpu/attention.go`,
  `cmd/govax/attention.go`.
- **What**:
  - ~~Only the host's Ctrl-C reaches the program~~ (fixed 2026-10-06: host
    Ctrl-Y is now VMS's CTRL/Y, so it reaches a CTRL/Y AST too).
  - ~~The terminal echoes nothing~~ (fixed 2026-10-06: `*Interrupt*`, as
    simh's VMS echoes for both keys).
  - ~~A key typed while the program is blocked in a terminal read is
    only seen after the read returns~~ (fixed 2026-10-06: the read ends).
    But it ends as end of file even when the program's AST then takes
    the key and the program goes on; on VMS the read would presumably
    wait on (unconfirmed).
  - The requests belong to the process's channels, not to a terminal
    device: every terminal is the console.
  - No `ASTLM` quota.
    *(Resolved in Phase 212: an enabled Ctrl/C or Ctrl/Y AST holds one of ASTLM until it is delivered or canceled, as on VMS 7.1.)*
- **Status**: open, by design.


## Logical names

Phase 25 (`planning/PHASE-25 - logical names.md`) replaced eVAX's logical-name support rather than
porting it. That was the user's explicit direction: the existing behavior was
treated as suspect, and VAX/VMS 7.3 is the target. The references are the VSI
OpenVMS User's Manual (chapter 11), the VMS 5.0 System Services Reference
Manual, and the CLRM §2.2. The first group of entries below records each eVAX
behavior the phase deliberately changed, so the difference from
`reference/eVAX` can be traced. The second group records the gaps that remain
against real VMS.

### [Phase 184] SHOW LOGICAL/FULL's headers, and fit184 at a web terminal

- **Where**: `internal/dclcmd/logical.go` (`listLogicalTables`, `tableKind`);
  `internal/multitest/fit184browser_test.go`.
- **What**: fit184's replay at govax through the browser (subtask 7) found SHOW LOGICAL
  of a wildcard that matched nothing writing no `%SHOW-S-NOTRAN`, and the system and group
  tables' /FULL headers without `,system` and `,group`; both are VMS 7.1's now. Left as
  they are:
  - **A job table's quota**: VMS 7.1's header ended `[Quota=(3904,4096)]` (its quota left,
    and its quota); govax keeps no quota on a job table, so writes none (Phase 57's
    finding).
    *(Resolved in Phase 212: the job table has the JTQUOTA of its job as its quota, and the header shows the amount that is left.)*
  - **The replay's break-in sources and LGI_BRK_LIM**: the probe's logins were at VMS's
    console, a terminal source (`_OPA0:F184`, `_OPA0:`), where six usernames with no
    account made an intruder that VMS went on taking logins from. govax's are a web
    terminal's, network sources (`127.0.0.1::F184`, `127.0.0.1::`), and an intruder's
    address is refused every login (by design, as VMS refuses a network source's); the
    replay deletes the address's records and runs at LGI_BRK_LIM 6 so the operator's next
    login isn't refused, and I01's and I03's INTRUDER lines are SUSPECT ones.
- **Status**: kept (the replay's sources).

### [Phase 25] No job or cluster tables, no quotas or table protection

- **Where**: `internal/lnm.NewDatabase`; `$CRELNT`'s `quota`/`promsk`.
- **What**: VMS's `LNM$FILE_DEV` is process, job, group, system (and cluster).
  govax has one process and no cluster, so it has no `LNM$JOB` table, and
  MOUNT's `DISK$label` always goes in the system table (VMS uses the job
  table without `/SYSTEM`). Table quotas and protection masks are accepted and
  ignored.
  *(Resolved in part. Phase 45 gave each job its `LNM$JOB` table, held by
  lnm's `TestDeleteJobTable` and console's `TestLogical_jobTable`. Phase 94's
  subtask 5 gave tables owners and protection, checked before the privileges.
  A table's quota is charged as VMS 7.1 charged it (`lnm/quota.go`). Left: a
  cluster table, which govax has no cluster for; a job table's own quota in
  SHOW LOGICAL/FULL's header, which is the Phase 184 entry's (resolved in
  Phase 212). The table that
  MOUNT's `DISK$label` goes in is VMS 7.1's for each kind of mount (the system
  table, the group's, the job's), held by multitest's `TestDcl211Oracle` over
  `testdata/dcl211`'s V01 to V12 (Phase 211, subtask 15).)*
- **Status**: open, deliberate (open question 1). The directory-based
  design makes adding `LNM$JOB` a few lines.


## Files and RMS

### [Phase 113] Where VMS's file system puts a file, and DIRECTORY/FULL's version limit

- **Where**: ods2's allocator (`volume/writeheader.go`'s `allocateExtents`, first fit), and govax's
  DIRECTORY/FULL (`internal/rms/directory.go`'s version limit text, `fileattr.go`); `testdata/err113`'s
  round 2, HDRFULL (`TestErr113BProcedure`, `scratchCompared`).
- **What**: VMS 7.1 filled the round's RD51 with 8-block files first fit from the volume's start, as ods2
  does, and put the index file's growths where ods2 does, but left short free runs between some files: 30 of
  them in 2,305 files, 1 to 7 blocks (one of 40), at irregular places, none on a track or cylinder boundary
  (18 and 72 blocks), later taken by the 1-block files and the index file's last pieces. So VMS made 2,305
  8-block files and govax 2,239, and every count after differs; the section is compared with its digits
  masked. The XQP's extent cache leaving the end of a cached run too short for the next contiguous file
  would explain it; unconfirmed. VMS's DIRECTORY/FULL also said INDEXF.SYS's version limit is 1, from its
  record in the MFD (as Phase 69's round 2 found for a restored file), where govax's reads the header's,
  which has none ("No version limit").
  *(Phase 211, subtask 18b: `testdata/fil211`'s W01 and W02 made 400 such files one at a time on a blank
  volume of 21,600 blocks. The free blocks before and after were govax's to the block, and the index
  file's pieces were where govax's are, the one growth of 1,197 blocks at block 1035 among them. The
  400th file began 6 blocks later than govax's with the index file growing (4510, govax's 4504) and 5
  blocks later without (3312, govax's 3307). Each file's place wasn't shown: VMS's DUMP/OUTPUT made a
  version of its output for each file, and the probe searched the newest. `testdata/fil211b` asks
  again.)*
  *(Phase 211, the third sitting: `testdata/fil211b`'s W01 and W02 showed every file's place, and the
  extent cache is confirmed, to the block. VMS left three runs of free blocks, 2256 to 2258 and 4195 to
  4197 in W01 and 2155 to 2159 in W02, and put the next file after each. The cache holds a tenth of the
  volume's free blocks, the fraction dropped (ACP_EXTLIMIT's 100 tenths of a percent). A request that
  the cache can't meet comes from the bitmap, at the first free run outside the cache, and the cache is
  then filled with the next free blocks, a tenth of what was free before the request: 2,156 of 21,563,
  then 1,931 of 19,314, and 2,057 of 20,579 in W02. A contiguous file needs one cached extent that holds
  it, so the 3 or 5 blocks left at the cache's end stay free. The probe's README has the arithmetic.
  ods2 takes the first free run that fits and has no cache; `fil211bDifferences` lists W01 and W02.
  Unconfirmed, and `testdata/fil211c`'s to ask: a file that needn't be contiguous at the cache's end, a
  deleted file's blocks, and what a dismount leaves.)*
  *(Phase 211, the third sitting: `testdata/fil211c`'s W03 to W06 answered the three. A file that
  needn't be contiguous takes the volume's first free blocks, in pieces: the 116th of 300 took the 4
  blocks before the second home block and the 4 after it, made by CREATE/FDL or by COPY with no
  qualifier, and the file at the cache's end took the cache's last block and the 7 after it (W03, W04).
  ods2 puts a file in the first free run that holds all of it, so its 116th file is after the home
  block; `fil211cDifferences` lists the two cases. With clusters of 3 blocks every one of 260
  contiguous files is where govax's is (W05). The first cache there is 2,058 blocks, a tenth of the
  20,574 free made up to whole clusters, which the template and 227 files fill but for 6 blocks before
  the home block; 2,055, the fraction of a cluster dropped, would have left 6 blocks free at the
  cache's end, and VMS left none. A deleted file's blocks are taken by the next file that fits them,
  contiguous or not, and a dismount and mount change nothing: W06's 34 files are where govax's are.
  The same probe's D cases showed the number that a new file gets after others were deleted. govax
  gives the lowest free number. VMS gave each case's directory and first three files the lowest (16 to
  19), then numbers from 52 up, and left 20 to 51 unused through ten cases; in the two cases before
  that the first files took the numbers of the last files deleted. A cache of deleted files' numbers
  would explain it; unconfirmed, and no probe asks. The oracle compares the D cases' directory blocks
  with the files' numbers masked (`fil211cMaskFileIDs`).)*
- **Status**: open. Three rules are known and are ods2's to follow, each needing state or a kind of
  request that ods2 doesn't have: the extent cache for contiguous files, first free blocks in pieces
  for the others, and the numbers of new files after deletions, which wants a probe of its own.
  PLAN.md's candidate phase, "Where a file goes", has what each needs. The version limit is
  DIRECTORY/FULL reading the directory record, which would change every oracle that shows one.

### [Phase 139] The file selection probe's open cases

- **Where**: `testdata/sel139` (VMS 7.1's answers in `vax/`); the commands' code in
  `internal/dclcmd` and `internal/rms`; the grammar's matching, `internal/dcl/match.go`.
  `sel139Known` and, for round 2, `sel139cKnown` (`internal/console/sel139oracle_test.go`)
  list each case below, and fail if one comes to answer as VMS did.
- **What**:
  - **COPY's concatenation.** VMS 7.1's COPY concatenates inputs into one output when the
    output names one file: `COPY *.TXT;* ONE.OUT` (K09) asked COPY of the first input, then
    `APPEND in to out ? [N]:` of the rest, and `%COPY-S-APPENDED` for each; `COPY A+B C` (C09)
    is the same. govax's COPY takes several inputs only onto a directory or a wildcard output,
    and `+` not at all (AMBIGUOUS, RMS-F-SYN). Odder, with a selection qualifier VMS's COPY made
    separate outputs instead, `ONE.OUT;1` and `ONE.OUT;4` with the inputs' versions (C07, C08),
    and C10 (the selection after the input) did the same. Not understood; a later probe should
    ask COPY's concatenation alone, then with each selection qualifier. *(Resolved in Phase 139's
    subtask 14d from round 2 (C.1): govax's COPY concatenates, and has
    /NOCONCATENATE, HIGHVER, and VMS's version rule. Round 1's C07, an
    absolute /SINCE making separate outputs, stays unexplained.)*
  - **DCL's qualifier matching.** VMS 7.1 took SET FILE/EXPIRED, a qualifier SET FILE doesn't
    have, as /EXPIRATION_DATE, and said VALREQ (F03): its DCL matched the qualifier by its first
    characters rather than as an abbreviation of the whole of what was typed. govax's grammar
    matches a qualifier only if what was typed is a prefix of its name, so says IVQUAL. Which
    characters count (four, as DCL is said to look at, or as many as make it unique), and
    whether verbs and keywords are matched alike, needs a probe (`DIRECTORY/FULLXYZ`,
    `DIRECTORYXYZ`, `SET FILE/PROTECTIONS=...`) before the rule changes for every command.
    *(Resolved in Phase 139's subtask 14g from round 2 (C.2): a qualifier or verb no name has as a
    prefix is matched on its first four letters; keywords keep the prefix rule.)*
  - **The revision count.** VMS 7.1's SET FILE/OWNER_UIC revised the file (its revision date
    moved, and B2.LIS's count was 3 after creation, a new owner, and an expiration date: D69).
    govax's owner and protection changes don't touch the revision date or count, while its
    SET FILE/EXPIRATION_DATE does. Whether every ACP modify of a header revises the file
    (SET SECURITY/PROTECTION, ACL changes) wasn't asked. *(Resolved in Phase 139's subtask 14e from round 2 (C.3):
    every change to a header revises the file, once per command, on govax
    too.)*
  - **DIRECTORY/DATE's keywords.** `/DATE=MODIFIED` and `/DATE=ALL` (D68, and the probe's
    listing of its files) are VMS's; govax's DIRECTORY/DATE takes no value (NOVALU). *(Resolved in
    Phase 139's subtask 14f from round 2 (C.4): `/DATE` takes VMS's six keywords, ALL, and a list.)*
  - **A directory file's revision count.** After SET DIRECTORY, VMS 7.1's directory files
    showed two revisions more than govax's (round 2's G01 to G07: 4 where govax has 2, its
    creation and the change). Something done to its entries revises a directory file on VMS,
    but not every entry made (SUB.DIR has three files): which isn't known. A probe could show a
    new directory's count after each file made, renamed, and deleted in it. *(Resolved in Phase
    211, subtask 18b: `testdata/fil211`'s R01 showed it. Nothing done to a directory's entries
    revises it on VMS 7.1: a file made in it, a second version, a rename within, out of, or into
    it, a version or a file deleted, DIRECTORY of it, thirty files made and deleted. A change of
    its protection and SET DIRECTORY each count one. govax's counts are VMS's after each of the
    fifteen, held by `TestFil211Oracle`. Round 2's directories weren't new: its procedure made
    each only when it wasn't there, so they carried the two SET DIRECTORY commands of round 1.
    The G cases stay on `sel139cKnown` for that reason.)*
  - **A directory file's blocks.** Thirty files with 37-character names, made in a directory
    of two entries, took 3 more blocks of the directory file on VMS 7.1 (F$FILE_ATTRIBUTES's EOF
    went from 1 to 4) and 5 on govax (EOF 6): ods2 splits a full block in half, and VMS's
    blocks are full after entries made in name order. After the thirty were deleted both showed
    EOF 2, and both had grown the file to 6 blocks. `testdata/fil211`'s R01, on
    `fil211Differences`. Where VMS splits a block for an entry that belongs in its middle isn't
    known; `testdata/fil211b` asks.
    *(Phase 211, the third sitting: `testdata/fil211b`'s D01 to D04 dumped the blocks. An entry that
    fits in its block goes there, and a block that can't take one is split in half, the new entry
    counted, as ods2 splits it. The last block of the directory is the exception: an entry made after
    every other starts a new block when the last holds eight of the probe's 52-byte entries, though a
    ninth fits, and the last block split keeps eight and gives up two. A block that a deletion leaves
    with one entry stays as it is. ods2 fills the last block and splits it in half;
    `fil211bDifferences` lists the four cases. The limit is between 418 and 469 bytes used, and one
    size of entry can't say which: `testdata/fil211c` asks with names of other lengths.)*
    *(Resolved in Phase 211, the third sitting, by `testdata/fil211c`'s D11 to D41 and ods2
    v0.1.48. The reading above was wrong in one thing: VMS doesn't start a block early. The probes dump
    the directory when its end of file moves, and with entries of seven sizes it moved when a block's
    entries no longer fit, not before. A block takes every entry that fits. The directory's last
    block, when one doesn't fit, is split at three quarters: beside the last name's record that
    starts below byte 384 of the block, after it when the new entry goes after it, and before it
    otherwise. Any other block is split in half. So files made in the order of their names leave
    blocks of 22, 16, 15, 11, 8, 7, 6, and 5 entries of 18, 24, 26, 38, 52, 60, 70, and 94 bytes;
    files made in the opposite order leave the same counts at the first split; and a name that is
    given versions until its block is full leaves the names whose records end below the mark. A block
    that deletions empty is given back, and the blocks after it move down, as ods2 did already. ods2
    follows the rule (`volume/directory.go`'s `splitDirectoryBlockAt`), and govax's blocks are VMS's
    at every dump of `fil211`'s R01, `fil211b`'s D01 to D04, and `fil211c`'s thirteen D cases, which
    the three oracles hold. Unconfirmed: the mark itself, which VMS's blocks put above 380 and at 384
    or below; that the other blocks' mark is half the block's bytes, where entries of one size say
    only that they are divided evenly; and a new name that sorts just before the record at the
    mark.)*
  - **APPEND/NEW_VERSION's output.** VMS 7.1's was revised once, made and appended to in one
    (round 2's A02, A03); govax makes it by COPY, closes it, and opens it again to append, so
    its count is 2. *(Resolved in Phase 211, subtask 17: the open that goes on with the file
    that the command has just made counts no revision, `rms.DCLAccess.Continued`; the count is
    1, and A02 and A03 are off `TestSel139Round2`'s list of differences.)*
  - Not deviations, listed for the record: SEARCH/STATISTICS isn't done (round 2's H26); round
    2's Y01 differs only because the VAX's directory held round 1's files;
    F$FILE_ATTRIBUTES's VERLIMIT, which govax
    has and VMS 7.1 hasn't (E10 to E14); SHOW PROCESS/PRIVILEGES, each system's own (U08); and
    Ctrl/Z at a /CONFIRM question (K05, K10), which the replay answers QUIT, the echo the only
    difference.
- **Status**: open.

### [Phase 34] LIB$CREATE_DIR's relative directory got an entry limit of 1

- **Where**: `internal/librtl/createdir.go`, against the LIB$CREATE_DIR
  probe (`testdata/credir/libcrd.mar`, both of VMS 7.3's runs; it recurred).
- **What**: `LIB$CREATE_DIR("[.SUBREL]")`, with `[000000]` the default
  directory, made `[SUBREL]` with an MFD entry whose version limit is 1.
  Every directory made from an absolute specification got an entry with
  no limit, as did those `CREATE/DIRECTORY` made relative to a default
  (`[.SUB]`, `[-.SIBLING]`). The directory file itself (its default limit
  for files) is the same either way. Neither the LIB$ manual nor the DCL
  dictionary explains it; 1 is the limit on the MFD's own entry,
  `000000.DIR;1`, which may be where it comes from.
- **Status**: deferred: govax writes no limit. `TestLibCreateDirOracle`
  masks the field for `[SUBREL]`.

### [Phase 71] Process-permanent files: the choices VMS didn't settle

- **Where**: `internal/rms/ppf.go`, `ppfaccess.go`, `ppfstream.go`;
  `internal/corevms/ppfstart.go`, `ppfdcl.go`, `outfile.go`;
  `internal/dclshell/dclppf.go`, `dclfile.go`; `internal/lnm/ppf.go`.
- **What**: VMS 7.1's run of `testdata/ppf71` settled the strings, the
  entries' sharing, indirect access, and DCL's names
  (`docs/planning/PHASE-71 - process-permanent files.md`, Part A), and the
  oracles hold govax to it. Chosen without VMS:
  - Entries and streams are numbered lowest free first (VMS's numbers
    depend on its process I/O segment; masked), and the indirect STV is
    0 (VMS's varied; masked).
  - The terminal's input entry's access is GET; a mailbox's device text
    in its string, `_MBAn:`, and its DVI$_FULLDEVNAM, with the node's
    name; a created process's TT for terminal or file input.
  - An image's own SYS$OUTPUT file (a name its DCL defined for it alone)
    is VAR with CR; `$DISPLAY`'s resultant string is VMS's for the
    terminal's output entry only.
  - The guide's "no random access" for SQO files isn't enforced (an
    indirect `$GET` by RFA works), and a name whose file has been closed
    is RMS$_IFI at `$OPEN` and RMS$_DEV at `$PARSE`.
  - DEFINE superseding a name keeps DCL's status; SHOW TRANSLATION's
    layout is VMS's for every name (both logs show it only for
    process-permanent names); DEASSIGN SYS$OUTPUT at level 0 removes
    DCL's supervisor-mode name.
  - govax's COPY/HOST gives a copied procedure no record attributes,
    where VMS's EXCHANGE gave CR (the oracle rewrites VMS's RAT).
- **Status**: open, unconfirmed; each would need another VAX run.

### [Phase 213] A terminal, a mailbox, and the null device opened for blocks

- **Where**: `internal/rms/open.go`, `blockio.go`, `ppfaccess.go`; the
  probe `testdata/rms213`, held to by multitest's `TestRMS213Oracle`
  once VMS's capture is there.
- **What**: a program opens a terminal, a mailbox, or `NL:` for record
  or block access (`FAB$M_GET` and `FAB$M_BRO`), connects for blocks,
  and calls `$READ`. VMS 7.1's run of the probe (2026-12-30) settled
  what `$OPEN` stores in the FAB and what `$READ` does, and the oracle
  holds govax to it. What is left:
  - `FAB$L_STV` after `$OPEN` is the channel number on VMS (`%X70`,
    `%X50`, `%X40` in the capture). govax's RMS has no channel of its
    own for a terminal, and stores 0 for every such device. The oracle
    takes the number out.
  - Chosen without VMS: `$READ` of a mailbox with a buffer that the
    mailbox allows returns a message with a STV of 0, and `RMS$_EOF` at
    the end-of-file message. `$READ` of a terminal whose line has hung
    up, or whose host input has ended, is `RMS$_EOF`, where a Ctrl/Z is
    a line of no characters as on VMS. `$WRITE` to any of these devices
    is `RMS$_IOP`. `$CREATE` stores no record format for them.
- **Status**: the channel number is kept (no program is known to read
  it). The rest are unconfirmed, and each would need another VAX run.

### [Phase 47] File sharing and lock rules chosen without a manual or probe

- **Where**: `internal/rms/sharing.go`, `recordlock.go`, `erase.go`;
  `internal/lck`; `internal/corevms/enq.go`, `locks.go`; ods2's
  `volume/access.go`.
- **What**: the *Guide to OpenVMS File Applications* (VMS 7.3; read
  2026-10-08, after Phase 47 was first closed) settled most of what the
  RMS and System Services manuals left open: file arbitration per record
  operation (Tables 7-3 and 7-4: write access implies read, write
  sharing implies read sharing), exclusive record locks by default for
  every stream, the RLK/REA/NLK compatibilities (Table 7-6), an error
  unlocking the stream's record unless ULK, RMS$_OK_WAT after a wait,
  RMS$_OK_ALK, RRL's RMS$_SUC, and shared sequential files written to the
  disk on each change. govax follows it (see the phase doc's log). What
  is still govax's choice:
  - FAB$V_UPI shares every operation. And with UPI the guide says RMS
    keeps neither buffers nor the end of file coherent between openers
    (readers see appends only by closing and opening again); govax's
    shared FCB keeps them coherent anyway.
  - The lock manager queues a new lock behind anything queued, and a
    conversion that isn't down behind queued conversions (FIFO); a
    down conversion is granted at once. A converting lock gets blocking
    notices for its granted mode.
  - A PW or EX lock still held at process deletion invalidates its value
    block, whether the process exited or was deleted; image rundown's
    dequeue doesn't. SS$_NOTQUEUED is written to the LKSB too. A grant
    boosts as "resource available".
  - Record-lock deadlocks: the guide has the lock manager deny one
    request after DEADLOCK_WAIT (RMS$_DEADLOCK with RAB$V_WAT); govax has
    no deadlock detection, so they wait forever.
    *(Resolved in Phase 49: the lock manager searches for deadlocks
    (`lck/deadlock.go`), and a record lock's wait ends with RMS$_DEADLOCK,
    rms's `TestRecordLock_deadlock`. DEADLOCK_WAIT's fixed 10 seconds is the
    Phase 49 entry's.)*
  - `$ERASE` of a file another process writes is RMS$_FLK (no
    FAB$V_ERL in VMS 7.3's definitions); an open FAB is RMS$_IFI.
  - DISMOUNT with files open is refused (VMS marks the volume for
    dismount instead). (Phase 193's probe, `testdata/mnt193`: VMS 7.1
    refuses it too, CANNOTDMT and USERFILES, and marks the volume only
    with /OVERRIDE=CHECKS, which Phase 193's subtask 9 carries out.)
  - Host files get no arbitration.
- **Status**: unconfirmed; candidates for a VMS 7.3 probe round.

### [Phase 93] File protection beside VMS 7.1's

- **Where**: `internal/security`, `internal/rms/access.go` and `utilaccess.go`, `internal/corevms/chkpro.go` and
  `getsecurity.go`, `internal/securertl`; `docs/planning/PHASE-93 - file protection.md`, A.4 and the log.
- **What**: the protection rule, new files' profiles, the DCL commands, and the security services are held to VMS 7.1's
  answers in three rounds of `testdata/prot93`. What those answers couldn't settle was chosen and is listed in each
  subtask's log as unconfirmed; the differences a program could notice:
  - **`$CHKPRO`** reads only CHP$_PROT's first word; VMS 7.1 granted CONTROL with a second word denying it.
  - **`$GET_SECURITY`'s position** after a find that found nothing is govax's reading of four cases (385 to 388);
    FIND_NEXT moves one ACE on. Its contexts are handles, not memory a program could look at.
  - **ACCESS_NAMES**' descriptors point at copies of the names in the caller's buffer, where VMS's point into system
    space.
  - **A device's profile** is VMS 7.1's disks' ([1,4], `(S:RWPL,O:RWPL,G:R,W)`) for every device; a volume's,
    a logical name table's, and a security class's can be read and not changed. *(Devices and security classes
    resolved in Phase 192: each device takes its class's template, VMS's eleven, and DEVICE's templates can be
    changed; a volume's and a logical name table's profiles still can't.)* *(Volumes resolved in Phase 194:
    SET SECURITY/CLASS=VOLUME and SET VOLUME change a volume's owner, protection, and ACL, in its home block and
    SECURITY.SYS; a logical name table's profile still can't be changed.)*
  - **No auditing**: alarm and audit ACEs are kept, shown, and matched as VMS 7.1 matches them, and do nothing; and no
    volume protection: a volume's code is shown and decides nothing. *(Alarms resolved in Phase 192: SET AUDIT's
    ACCESS settings and a device's alarm ACEs raise security alarms at the operators' terminals; an audit ACE, and
    an alarm ACE on a file, still do nothing, and a volume's code still decides nothing.)* *(Volume protection
    resolved in Phase 194: a volume's code and ACL are checked before a file's, R, W, C, and D, held to
    `testdata/vol194`'s F cases.)*
- **Status**: kept until a probe shows otherwise. `testdata/vms93` (Phase 93's subtask 14, 2026-11-15) agreed with
  govax on every file's listing and access, and settled the user file open's sharing rule, which govax now follows
  (round 3's case 458, once listed here).

### [Phase 25] Smaller DCL/RMS simplifications

- **Where**: `internal/console/logical.go`, `internal/rms/logicals.go`,
  `internal/rms/copy.go`, `internal/rms/directory.go`, `internal/console/run.go`.
- **What**:
  - `/TRANSLATION_ATTRIBUTES` applies to every equivalence string. In VMS it
    is positional.
  - COPY takes a search list's first element for its source, not the first
    element where the file exists.
  - User-mode names are run down only when RUN's image returns from its main
    routine. govax has no `SYS$EXIT`, so an image ending in HALT or a fatal
    exception isn't run down. *(Resolved since, and marked in Phase 211,
    subtask 19: every end of an image is one rundown.
    An image that ends by an access violation or by HALT loses its
    user-mode names; `internal/dclshell`'s
    `TestRundownAfterFatalException`.)*
  - (Phase 66) Nor are they run down after govax's own commands that are
    images on VMS (MACRO, LINK, ...): a `DEFINE/USER_MODE SYS$OUTPUT`
    before MACRO is still defined at the next command, where VMS's went
    at MACRO's exit (seen as `%DCL-I-SUPERSEDE` on the next DEFINE when
    `testdata/pg66/pg66.com` ran on govax). *(The names resolved, and
    marked in Phase 211, subtask 19: a command that VMS runs as an image
    ends a user-mode name; `internal/console`'s
    `TestUserModeNameEndsWithUtility`. The status that follows is still
    open.)* And their `$STATUS` on
    success is DCL's own CLI$_NORMAL (%X00030001), where VMS's is the
    image's exit status: DELETE left %X10000001 in VMS 7.1's run of
    `pg66.com`.
  - `$CRELOG`/`$DELLOG`/`$TRNLOG` follow the V4-era interface descriptions.
    The 7.3 source archive doesn't contain them to check against.
- **Status**: open, deferred. None affects an existing test or fixture.
  Revisit case by case if a workload needs the exact VMS behavior.

### [Phase 34] DIRECTORY/OWNER shows a UIC, not an identifier name

- **Where**: `internal/rms/directory.go`, against `CREDIR.LOG`'s
  `DIRECTORY/OWNER/PROTECTION` listing.
- **What**: VMS shows an owner with an identifier name by the name
  (`[SYSTEM]` for `[1,4]`) and lays the columns out its own way; govax
  shows `[1,4]`, in its own one-file-per-line layout (docs/planning/PHASE-23 - Files-11 console cmds.md's
  open question). The protection column, `(RWE,RWE,RE,E)`, is VMS's.
- **Status**: the owner's name is resolved by the phases that brought the
  rights database (93 and 95): DIRECTORY writes an owner by its identifier,
  `[SYSTEM]` (`rms.Listing`'s `OwnerName`). The layout of the columns
  wasn't rechecked in Phase 211's round.


## Volumes, devices, and their security

### [Phase 148] Volumes among users (the multiuser program)

- **Where**: `internal/rms/mountkind.go`; `internal/dclcmd/mount.go`, `mountkind.go`;
  `internal/corevms/volumes.go`, `getdvi.go`. The phase's decisions are
  `docs/planning/PHASE-148 - volumes among users.md`; its probe ran on VMS 7.1
  (`testdata/vol148`), and `TestVol148Oracle` replays it.
- **What**: MOUNT's four kinds of volume follow the DCL Dictionary, the Internals book,
  and the probe; these rules differ from VMS, or are unconfirmed, or are govax's choices.
  - **MOUNT/SHARE of another job's private volume** is `%SYSTEM-W-DEVALLOC`, as is a plain
    MOUNT of it: MOUNT allocated the device to that job (unconfirmed). *(Resolved in
    subtask 11: it is `%MOUNT-F-DEVALLOC`, as on VMS 7.1.)*
  - **A second MOUNT/SHARE by a job** that has the shared volume mounted already is
    `%SYSTEM-F-DEVMOUNT` (unconfirmed). A job that joins a shared volume is told
    `%MOUNT-I-MOUNTED`, as the first was (unconfirmed). *(Resolved in subtask 11: a
    second MOUNT/SHARE is one more mount, the mount count two, and each says
    `%MOUNT-I-MOUNTED`, as on VMS 7.1; MOUNT/SHARE joins a group or system volume too.)*
  - **Two of /SYSTEM, /GROUP, and /SHARE** are refused by the grammar's DISALLOW, with
    govax's `%DCL-E-BADQUALIFIERCOMBO`, as every DISALLOW is; VMS 7.1 says
    `%DCL-W-CONFLICT` (the probe's M05).
    *(Resolved in Phase 211, subtask 15. Every DISALLOW of both grammars
    is `%DCL-W-CONFLICT, illegal combination of command elements - check
    documentation`, CLI$_CONFLICT's status `%X00038258`, with one of the
    elements, as it was typed, as the segment (`dcl/disallow.go`).
    `testdata/dcl211`'s C01 to C03 name `\SYSTEM\` whatever the order,
    and C17 `\NEXT\`. govax names the first element of the DISALLOW's
    expression that the command gave; that this is VMS's rule in every
    command is unconfirmed. `vol148Differences` is empty now. The
    DISALLOWs that VMS's commands don't have were taken out of
    CONSOLE.DCL: see the Phase 150 entry.)*
  - **An explicit /NOSHARE** makes a private volume in a single-user session too, whose
    default is a system volume (govax's choice).
  - **A second volume with a label already mounted** in the same domain is not refused: its
    logical name supersedes the first's. VMS refuses it.
    *(Resolved in Phase 211, subtask 8: `%MOUNT-F-VOLALRMNT, another volume of same label already
    mounted`, as the DCL Dictionary quotes it, its value MOUNT's message file's
    (`testdata/mnt193b`). The domains are the system volumes, the group volumes of one group, and
    the shared volumes; a private volume may have any label (`rms.MountTable.SameLabel`, dclcmd's
    `labelTaken`; dclcmd's `TestMountSameLabel`, multitest's `TestMountSameLabel211`). Unconfirmed,
    and asked in the probe `testdata/dcl211`: that the shared volumes are one domain whichever job
    mounted them, and that one job may mount two private volumes of a label.)*
    *(Phase 211, subtask 15, from the probe's V01 to V12, replaced the domains. The system volumes
    and the group volumes are one domain: `/GROUP` after `/SYSTEM`, and `/SYSTEM` after `/GROUP`,
    are VOLALRMNT (V07, V08). `MOUNT/SHARE` of a label that a mounted shared, group, or system
    volume has is no clash: it mounts that volume again, on the drive where it is, whatever
    drive the command names (V03, V10; `rms.MountTable.ShareableLabel`, dclcmd's
    `joinSharedLabel`). A private volume clashes with nothing (V04 to V06, V09, V12). A
    `/SYSTEM` or `/GROUP` mount of the drive that holds such a volume is VOLALRMNT too, not
    DEVMOUNT (V12; `driveRefusal`). Unconfirmed: that a system volume clashes with the group
    volume of another UIC group (govax: yes); that two group volumes of different groups
    don't; that `/SHARE` joins another job's shared volume by its label; that a volume
    marked for dismount is out of all of it; and two private volumes of one label in one
    job. V04, V11, and V12 began with a volume that the case before had left mounted, since
    the probe dismounted once what it had mounted twice. govax's run leaves the same, and
    the oracle holds it to all twelve.)*
    *(Phase 211, subtask 18b, from `testdata/dcl211b`'s V20 to V28, each pairing begun with
    both drives dismounted. Replaced: the shared volumes are in the domain of the system and
    group volumes. With a volume mounted `/SHARE`, a `/SYSTEM` mount and a `/GROUP` mount of
    a second volume of its label are VOLALRMNT (V22, V24); govax mounted both. Replaced: a
    volume marked for dismount still keeps its label from a `/SYSTEM` mount, though its
    `DISK$label` name is gone (V28); govax left a marked volume out. Confirmed: two private
    volumes of one label in one job both mount, and the job's `DISK$label` is the second's
    (V21); a private volume mounts beside a group volume or a shared one of its label, and a
    shared or group volume beside a private one, either order (V25 to V27); `/SHARE` after
    `/SYSTEM` joins (V23); a mount of the marked volume's own drive is DEVMOUNT, `/SYSTEM` or
    `/SHARE` (V28). `rms.MountTable.SameLabel`; dclcmd's `TestMountSameLabelShared`. Still
    unconfirmed: a system volume and the group volume of another UIC group; two group
    volumes of different groups; `/SHARE` joining another job's shared volume by its label;
    and a `/SHARE` mount of a label that only a marked volume has, which govax mounts.)*
  - **A DISK$ name's equivalence** is the device's physical name, `_DUA2:`, which govax's
    file names take; VMS's is the name with the node's, `SIMVAX$DUA2:`.
    *(Still so after Phase 211: `testdata/dcl211`'s V cases show the same, and its oracle
    evens the two forms. It is PLAN.md's candidate phase, the node in device names.)*
  - **A join of a system or group volume** defines no DISK$ name of its own: the volume's
    name is there already (unconfirmed; the probe's joins were of shared volumes).
    *(Replaced in Phase 211, subtask 15: VMS 7.1's join of a group volume defined
    `DISK$D211TWIN` in the job's table, beside the group table's (`testdata/dcl211`'s V10).
    govax's does now, for a group or a system volume (`defineJobVolumeName`).)*
  - **Another's volume.** A use of another job's private volume is `%SYSTEM-W-DEVALLOC`
    (RMS: `RMS$_DEV`, STV `SS$_DEVALLOC`), and of a group or shared volume not mounted for
    the process `%SYSTEM-F-DEVNOTMOUNT` (RMS: `RMS$_DNR`, STV `SS$_DEVNOTMOUNT`): all
    unconfirmed. DCL's OPEN shows the bare status, without `%DCL-E-OPENIN`, as govax does
    for any device with nothing mounted. *(Resolved in subtask 11: only a private volume
    is kept from other jobs, and SHARE privilege reaches it; DIRECTORY and OPEN say
    OPENIN and `-RMS-E-DNR`, as VMS 7.1 did. RMS's STV, `SS$_DEVALLOC`, is
    unconfirmed: DCL doesn't show it.)*
  - **DISMOUNT** of another group's group volume is `%SYSTEM-F-NOPRIV`; of a shared volume
    the caller's job hasn't mounted, `%SYSTEM-F-DEVNOTMOUNT`; of another job's private
    volume, `%SYSTEM-W-DEVALLOC`, the operator's too (all unconfirmed). *(Resolved in
    subtask 11: DISMOUNT takes one of the job's mounts, with no privilege; a shared
    volume, or a private one to a process with SHARE, with none of the job's is
    `%DISM-W-CANNOTDMT` and `-SYSTEM-F-DEVNOTMOUNT`; a private one without SHARE is
    `%SYSTEM-W-DEVALLOC`, as on VMS 7.1.)* Still unconfirmed: a system or group volume's
    own mount by a job without SYSNAM or GRPNAM is `%SYSTEM-F-NOSYSNAM` or `-NOGRPNAM`,
    and another group's `%SYSTEM-F-NOPRIV`; `/ABORT` of a group or shared volume ends
    every mount. A job leaving a shared volume others keep mounted is never refused for
    files open; VMS refuses it for the caller's own open files, which govax doesn't count
    by job.
  - **ALLOCATE and DEALLOCATE.** ALLOCATE of a device the process has allocated already
    shows `%DCL-I-ALLOC` again, `$STATUS` `SS$_DEVALRALLOC`; DEALLOCATE (and `$DALLOC`) of
    a device with a volume mounted is `%SYSTEM-F-DEVMOUNT` (all unconfirmed). ALLOCATE of a
    name with no unit takes the first free device, by name, whose name begins with it.
    *(Resolved in subtask 11: ALLOCATE again shows `%DCL-I-ALLOC`, its `$STATUS` CLI's
    NORMAL but where it defines a new logical name; ALLOCATE of a mounted device is
    `%SYSTEM-F-DEVMOUNT`; a controller's name with no unit takes a free unit, as on VMS
    7.1.)* Still unconfirmed: DEALLOCATE of a device a private MOUNT allocated; whether
    a device ALLOCATEd before a private MOUNT stays allocated after its DISMOUNT (govax:
    it does). *(Resolved in Phase 151, from the probe's V01 and V02: the device ALLOCATEd
    first stays allocated, "Online alloc"; DEALLOCATE of the device a plain MOUNT allocated
    is `%SYSTEM-F-DEVMOUNT` while mounted and `%SYSTEM-W-DEVNOTALLOC` after DISMOUNT.
    govax's said NOPRIV while mounted, checking the access mode first; since step 6f it
    checks the mount first.)*
  - **SHOW DEVICE and `$GETDVI`.** The brief layout's "Mounted alloc" and "Online alloc",
    the owner lines of an allocated disk's /FULL (shown to every user), and DEV$M_SHR clear
    for a private volume and set for any other mounted volume are unconfirmed.
    *(Resolved in subtask 11: "Mounted alloc", SHR set for every mounted volume, and the
    owner lines then `%SYSTEM-W-DEVALLOC` to another job's process without SHARE, as on
    VMS 7.1.)* SHOW DEVICE/FULL's layout is govax's own. LOGVOLNAM of a shared or private
    volume is "" to a job with no mount of it or with two, as the probe's log showed, a
    rule govax copies without an explanation. A disk's owner UIC is [1,4] unless it has
    one.
  - **SET VOLUME** is missing (`%DCL-W-IVKEYW`); the probe's first command was SET
    VOLUME/PROTECTION. *(Resolved in Phase 194: SET VOLUME, every qualifier, held to
    `testdata/vol194`.)*
  - **Users' RAM disks** are govax's own (VMS has no such quota): an ordinary user's
    DEFINE/DEVICE of an MD device, its `vax.ramdisk.user` quota and `%GOVAX-E-RAMQUOTA`, its
    device's kernel-mode allocation to the job, `%SYSTEM-W-DEVALLOC` for another job's disk,
    and its release, contents lost, when the job ends (or with its last mount, if other
    jobs still have it mounted). So is `%GOVAX-E-RAMLABEL`, a RAM
    disk's first MOUNT given a label that isn't 1 to 12 letters, digits, `$`, `_`, or
    `-` (a colon typed after it, say).
  - **COPY with NL:** `COPY NL: file` makes an empty file of variable-length records with
    carriage-return carriage control, as CREATE does; whether VMS's COPY gives it those
    attributes is unconfirmed. `COPY file NL:` reads and discards; its `/LOG` lines, and
    `%COPY-S-NEWFILES` after a wildcard's, are COPY's usual ones (unconfirmed).
    *(Resolved in Phase 151, from the probe's V03 and V04: VMS V7.1's COPY NL: made that
    file; COPY/LOG to NL: names the output as given and counts records, `copied to NL:
    (12 records)`, as govax's does since step 6f; NEWFILES follows a wildcard's.)*
- **Status**: open. The probe settled most of it. Kept: the DISK$ name's node
  (the BADQUALIFIERCOMBO difference was resolved in Phase 211), SET VOLUME (missing; resolved in
  Phase 194), and the rules
  that need a second job, in the Phase 151 entry's list.

### [Phase 164] Disk quotas

- **Where**: `internal/rms/quota.go`, `quotaentry.go`, `volumelock.go`;
  `internal/sysman`; `internal/corevms/diskquota.go`; `internal/dclcmd/showquota.go`;
  `internal/anldisk/quota.go`. The phase is `docs/planning/PHASE-164 - disk quotas.md`;
  its probe ran on VMS 7.1 (`testdata/dq164`), and the oracle tests are `sysman`'s,
  `dclcmd`'s `TestShowQuota`, `TestAnalyzeDiskQuotas`, and `TestQuotaProbeRound2`, and
  `rms`'s quota tests.
- **What**: the quota file, its charging rules, SYSMAN's and DISKQUOTA's texts, SHOW
  QUOTA, and ANALYZE's INCQUOTA follow the probe; these differ from VMS, or are
  unconfirmed, or are govax's choices.
  - **No quota cache**: each change is written at once, so MOUNT never rebuilds and
    `/CACHE=QUOTA` isn't there. A quota file that can't be opened at MOUNT leaves the
    quotas off, where VMS says QUOTAFAIL and locks the volume against allocation.
  - **SYSMAN** has its frame and DISKQUOTA only, on one node: SET ENVIRONMENT/NODE naming
    another node asks for a password, then says `%SYSMAN-E-NODEUNAVAIL` (govax's
    message). A listing file's bare name goes in the profile's directory; a value past
    `%X7FFFFFFF` is govax's INVPERMQUOTA or INVOVERQUOTA. DISKQUOTA's REBUILDERR is
    govax's message.
  - **IO$_ACPCONTROL** (subtask 8): FIB$L_WCC's context is a slot number plus one; ADD
    ignores the transfer block's usage; ENA doesn't look at the file the FIB names;
    LOCK_VOL needs what ENA needs, and is held by its channel until UNLK_VOL or
    `$DASSGN`; an allocation on a locked volume, and a second channel's LOCK_VOL, are
    `SS$_WRITLCK`; MOD_USE without the channel's lock is `SS$_BADPARAM`. All
    unconfirmed until the probe's second round (`testdata/dq164/acpq164.mar`).
    *(Resolved in subtask 10, in part: the context is the entry's record number, the
    walk's end leaving the record count; ADD keeps the usage; REM of an entry in use is
    `SS$_OVRDSKQUOTA`; MOD_USE unlocked is `SS$_ACCONFLICT`; ENA without a file ID is
    `SS$_NOSUCHFILE`; LOCK_VOL and UNLK_VOL twice are `SS$_NORMAL`: all as VMS 7.1 did,
    `TestQuotaProbeRound2`. Still unconfirmed: what LOCK_VOL needs, a second channel's
    LOCK_VOL and an allocation on a locked volume, ENA naming a file other than
    QUOTA.SYS (govax's `SS$_NOSUCHFILE`), and whether a single owner's request writes
    FIB$L_WCC.)*
  - **SYSMAN's and DISKQUOTA's rows** were a column short: the overdraft is 13 wide.
    *(Resolved in subtask 10, from the second round's log; round 1's showed it too.)*
  - **ANALYZE/DISK_STRUCTURE** (subtask 9): INCQUOTA's order past the records' own (an
    owner without a record after them, by first file number), its owner named through
    the rights database (VMS showed numbers for owners with no name), and OPENQUOTA's
    `SS$_BADQFILE` for a quota file that doesn't decode, are unconfirmed.
  - **ANALYZE with quotas off** reads QUOTA.SYS as VMS 7.1's did (the second round's
    P2B), and VMS took govax's quota file as its own (question 11): both confirmed.
- **Status**: open. The probe's two rounds are done; the items above still marked
  unconfirmed or govax's own are kept.

### [Phase 191] Containers in drives, the operator-assisted mount, and device protection

- **Where**: `internal/dclcmd/mount.go`, `assist.go`, `containers.go`, `initdevice.go`,
  `devicesecurity.go`, `device.go`; `internal/rms/attach.go`; `internal/corevms/drives.go`,
  `secobjects.go`, `containernotice.go`; held to `testdata/mnt191` by multitest's
  `TestMNT191Oracle` (`mnt191Differences`).
- **What** (each unconfirmed, or govax's own choice):
  - **A single-user govax's own request**: the console is the requester and the only
    operator, so MOUNT/ASSIST shows OPRQST and NOOPR, then fails as `/NOASSIST` does
    (MEDOFL), where VMS would wait until Ctrl/Y. The author's choice (Question 4), so that a
    procedure's error handling runs.
  - **The request**: OPCOM repeats a request only when MOUNT asks again, after a change in
    the drive; VMS's OPCOM showed H07's once more during the first SYNCHRONIZE, as it didn't
    H02's on the same timeline (H07, a listed difference). OPCOM's word that a stopped job's
    request was canceled comes after the stopper's prompt (masked). The request for
    `/OVERRIDE=IDENTIFICATION`'s mount names no label ("Please mount a volume in device
    ..."); a drive with a volume mounted (DEVMOUNT) isn't assisted; an operator enabled after
    NOOPR isn't sent the request; the condition values of OPRQST, OPREPLY, NOOPR, OPRQSTCAN,
    RQSTDON, and BADREPLY are govax's.
  - **A stopped job**: STOP/QUEUE/ENTRY of a job in MOUNT's wait forces the image's exit and
    the procedure goes on (H07's evidence); another VAX image stopped so wasn't probed, and
    the stopped job's logout has no report.
  - **Empty drives**: units 0 to 7 of a disk controller exist from the start, as empty RX50s
    of no size; SHOW DEVICE D lists one only once it has been named. A drive's DEADMO bit
    isn't set for a system or group volume, and the UNLOAD bit stays after MOUNT/NOUNLOAD
    (VMS would clear it).
  - **Names and lines**: a `DISK$label` name's equivalence has no node (RMS takes none in a
    device name); SHOW DEVICE/FULL's cache rows are fixed figures; a job table's quota isn't
    shown; a SYNCHRONIZE of a job already gone keeps Phase 98's end (VMS said NOSUCHENT).
  - **MOUNT's checks**: `/OVERRIDE`'s keywords other than IDENTIFICATION change nothing (no
    SECURITY.SYS, shadowing, or tapes; Phase 194 brought SECURITY.SYS, and `/OVERRIDE=SECURITY`
    still changes nothing), and their refusal, like `/QUOTA`'s and `/NOQUOTA`'s
    for a shared first mount, is `%MOUNT-F-NOPRIV`; a RAM disk's keywords ask for VOLPRO
    alone. The drive's protection is asked after NOSYSNAM, NOGRPNAM, DEVALLOC, and DEVMOUNT
    and before MEDOFL, and with `/CONTAINER` after OPER and the host, before the container
    is put in. A user's own RAM disk isn't checked (govax's: it is hers).
  - **INITIALIZE of an attached container**: MEDOFL is asked before the volume's ownership,
    NOVOLPRO before the drive's protection (`%INIT-F-NOPRIV`); a write-locked drive is
    `%INIT-F-WRITLCK`; a label over 12 characters is ods2's refusal, `%DCL-E-INITFAIL`.
  - **Device protection**: only read and control access are checked (MOUNT, INITIALIZE, SHOW
    SECURITY); W, P, and L are kept and shown. ALLOCATE, `$ASSIGN`, and I/O don't ask the
    profile, other device classes keep their own defaults, and a profile lasts until the
    system stops (VMS keeps some in VMS$OBJECTS.DAT). SHOW SECURITY/CLASS=DEVICE without
    read access is `%SYSTEM-F-NOPRIV` (VMS's TESTER wasn't asked). PLAN.md's candidate phase
    "Device security" is the rest. *(Resolved in Phase 192: ALLOCATE, `$ASSIGN`, and `$QIO`
    ask the profile, every device takes its class's template, and a disk's profile is kept
    in VMS$OBJECTS.DAT; SHOW SECURITY's NOPRIV was VMS 7.1's (A03). Its own unconfirmed
    rules are Phase 192's entry.)*
  - **The audit**: a MOUNT/CONTAINER's attach is recorded in the operator log alone; the
    dismount that ends it isn't recorded.
- **Status**: open (all unconfirmed or govax's own; the single-user rule kept).

### [Phase 192] Device security and security alarms

- **Where**: `internal/corevms` (`devprofile.go`, `devaccess.go`, `qioaccess.go`, `devalarm.go`,
  `templates.go`, `objectsfile.go`, `audit.go`, `auditset.go`, `auditfile.go`, `outq.go`);
  `internal/dclcmd` (`devicesecurity.go`, `classsecurity.go`, `audit.go`, `volumealarm.go`); held to
  `testdata/dev192` by multitest's `TestDEV192Oracle` (`dev192Differences`). The phase's decisions
  are `docs/planning/PHASE-192 - device security.md`.
- **What** (each unconfirmed, or govax's own choice):
  - **Profiles**: a terminal's protection doesn't change at an ordinary user's login, only its
    owner (the probe showed only SYSTEM's); a security class's own profile is [SYSTEM],
    `(S:RW,O:RW,G:R,W:R)` for every class, as DEVICE's and SECURITY_CLASS's were; only DEVICE and
    SECURITY_CLASS have templates; an unknown template is NOSUCHOBJECT. VMS$OBJECTS.DAT has
    VMS's name and govax's own records (VMS's layout isn't in the manuals).
  - **`$ALLOC`**: where a device another process has a channel to (DEVALLOC) falls against the
    profile's NOPRIV, and the caller's own channels not counting.
  - **`$QIO`**: a mailbox's write asks R or W, not L as well, and its LOGICAL event is raised as
    an alarm only where L is granted; physical functions on a mailbox are asked as virtual ones;
    a terminal's physical I/O asks PHY_IO and nothing of the profile; an access the profile
    refuses after a privilege granted it is neither refused nor reported.
  - **SET PROTECTION/DEVICE**: with no code it changes nothing; with /DEFAULT it is CONFLICT.
  - **SET AUDIT**: the places of the options and conditions VMS 7.1 didn't show (LOGIN, LOGOUT,
    PRIVILEGE, PROCESS; BYPASS, GRPPRV, READALL, SYSPRV), the classes' kinds of access but
    DEVICE's, an option keyword with no value (all its values), INSFPRM, the "Security audit
    state set" alarm for `/AUDIT`, SHOW AUDIT/ALL's server sections (VMS's values as shipped);
    no audit journal is written (`%GOVAX-I-NOJOURNAL`), and only BREAKIN, ACCESS (devices),
    CREATE, DELETE, and MOUNT raise alarms.
  - **Alarms**: the wrapping width (56), the system id (0: govax has no SCSSYSTEMID), the event
    information of `$SET_SECURITY`, the image of govax's utilities (SETSHOSECUR.EXE,
    VMOUNT.EXE); "Object deletion" for a permanent mailbox at its deletion; no "Volume mount"
    for a /SHARE that joins a mount; the dismount flags but `/NOUNLOAD` and the mount flags but
    `/NOASSIST/MESSAGE/SYSTEM`.
  - **A broadcast's backlog**: a broadcast (an alarm, OPCOM's messages, `$BRKTHRU`, REPLY) is
    dropped at a terminal whose output queue already holds 64 KB, the terminal counted as
    refusing it; VMS gives up after `$BRKTHRU`'s timeout and counts it in the IOSB's third
    word. govax's own, so that a terminal that doesn't drain can't hold a flood in the host's
    memory.
  - **The oracle's differences**: B02, VMS's print symbiont a process owning LPA0:.
- **Status**: open (all unconfirmed or govax's own).

### [Phase 194] SET VOLUME and a volume's protection

- **Where**: `internal/rms` (`setvolume.go`, `volsecurity.go`, `volaccess.go`,
  `retention.go`, `erase.go`), `internal/dclcmd`'s SET VOLUME and SET
  SECURITY/CLASS=VOLUME, ods2's home block and SECURITY.SYS; held to `testdata/vol194`. The
  phase's decisions are `docs/planning/PHASE-194 - SET VOLUME.md`.
- **What** (unconfirmed rules no probe case settles, and govax's own choices):
  - **Who may use SET VOLUME**: the volume's owner and the SYSTEM category, by the
    protection code alone, as VMS 7.1 refused CONTROL by the volume's ACL and VOLPRO; whether
    SYSPRV and a system UIC are alike there is unconfirmed.
  - **Volume protection**: CONTROL of a file asks nothing of the volume; the ACP's enter of
    an existing file and BACKUP's replace of one ask no C access.
  - **Retention at a read**: a file read on a volume mounted for writing whose expiration
    date is sooner than the minimum from now gets now plus the maximum, the *Guide to
    OpenVMS System Security*'s rule; a file with no date gets one at a read.
  - **Erasing**: DELETE/ERASE, and a file or volume marked to erase, write zeros over the
    freed blocks; VMS's pattern isn't seen.
  - **DIRECTORY/FULL**: an attribute item that ends at exactly the terminal's width stays
    on its line.
  - **The boot block**: govax's INITIALIZE leaves LBN 0 empty, where VMS's writes a boot
    block; a program reading the volume's first block sees zeros.
  - **SECURITY.SYS's profile**: its second item is 0208 as ods2 writes it, where one of the
    eleven VMS volumes in testdata had 0200.
- **Status**: open (unconfirmed or govax's own).

### [Phase 193] The `$MOUNT` and `$DISMOU` services

- **Where**: `internal/mountrtl` (from subtask 5), MOUNTSHR.EXE and DISMNTSHR.EXE
  (`internal/rtlimage`), VMOUNT.EXE and DISMOUNT.EXE (`internal/mountcmd`); held to
  `testdata/mnt193` and `testdata/mnt193b`. The phase's decisions are
  `docs/planning/PHASE-193 - mount services.md`.
- **What** (govax's own choices, against VMS 7.1's probe):
  - **Foreign mounts**: VMS 7.1 mounts a disk with MNT$M_FOREIGN, with or without a label;
    govax refuses it with MOUNT's ILLOPT. A candidate phase. *(Resolved in Phase 202: a
    disk mounts foreign, for an image restore; a RAM disk is still ILLOPT.)*
  - **USERFILES' count**: with an image installed from the volume, VMS's DISM-W-USERFILES
    counts 65535 files, the open files less the installed images wrapping below zero; govax's
    count stops at zero.
  - **Unconfirmed rules** (no probe case settles them): `MNT$_OWNER` and `MNT$_VPROT` need
    VOLPRO or the volume's ownership for a shared, group, or system volume (a private one's
    need nothing, as VMS 7.1 showed); a `$DISMOU` flag bit VMS 7.1 doesn't define is ignored;
    the DISMOUNT facility's symbols are named for their messages; `$STATUS` after Ctrl/Y and
    EXIT, or STOP, keeps a failure with its inhibit bit set in every process; `DVI$_VPROT` of
    a private volume is 0 to a job that hasn't mounted it; SHOW DEVICE/FULL's Volume Status of
    a volume marked for dismount without `/NOUNLOAD`.
- **Status**: open (govax's own).


## DCL

### [Phase 211] Commands and qualifiers that govax hasn't, from the DCL probe's second round

- **Where**: `internal/bootdata/files/console.dcl`; `testdata/dcl211b`'s K cases and Q01,
  `testdata/fil211`'s W01; multitest's `dcl211bDifferences`.
- **What**: the probe asked VMS 7.1 about pairs of qualifiers that the DCL Dictionary calls
  incompatible. Where govax has no such command or qualifier, it answers `%DCL-W-IVQUAL`,
  and the case can't be held to VMS's answer.
  - **Key definitions.** govax has no DEFINE/KEY, SHOW KEY, or DELETE/KEY. VMS defined PF4
    with /NOECHO/NOTERMINATE (K20), showed it (K99), and refused DELETE/KEY/ALL with a key's
    name, MAXPARM `\PF4\` (K25). PLAN.md has the candidate phase.
  - **DUMP's radix and unit qualifiers.** govax's DUMP has no /DECIMAL, /HEXADECIMAL, or
    /OCTAL, and no /BYTE, /WORD, or /LONGWORD. VMS refuses two of either set: CONFLICT
    `\DECIMAL\` for /DECIMAL/HEXADECIMAL/OCTAL, `\OCTAL\` for /OCTAL/DECIMAL, and `\WORD\`
    for /BYTE/WORD/LONGWORD (K07 to K09). The formats themselves haven't been probed.
  - **DUMP's /ALLOCATED and /PRINTER.** VMS refuses /ALLOCATED with /RECORDS, CONFLICT
    `\RECORDS\`, and /PRINTER with /OUTPUT, `\PRINTER\` (K15, K16).
  - **DUMP of several files.** VMS 7.1's DUMP refuses a list of files (`%DCL-W-NOLIST`), and
    with a wildcard its /OUTPUT makes a version of the output file for each file dumped
    (`testdata/fil211`'s W01). govax's takes a list, and writes every dump to one file.
  - **MOUNT's /EXTENSION and /WINDOWS.** VMS refuses either with /FOREIGN, CONFLICT
    `\FOREIGN\` (K21, K22).
  - **LIBRARY/LIST's recoverable deleted blocks.** After a module of an object library was
    replaced twice, VMS counts 3 and govax 5 (Q01). The oracle leaves the number out.
- **Status**: open. Key definitions are a phase of their own; the rest are small, and DUMP's
  formats need a probe first.

### [Phase 50] Labels, IF blocks, GOSUB, and CALL: choices without a probe

- **Where**: `internal/console/dcllabel.go`, `dclif.go`, `dclcall.go`,
  `dispatch.go` (`DispatchConsole`).
- **What**: labels and GOTO, IF/THEN/ELSE/ENDIF, GOSUB/RETURN, and
  CALL/SUBROUTINE/ENDSUBROUTINE follow the OpenVMS User's Manual (7.3),
  13.2 and 14.16 to 14.17: the duplicate-label rules (13.2.2), the 15
  nested IF blocks, the 16 nested GOSUBs, odd values as true, no GOTO or
  CALL into a separate block or subroutine, a CALL level reading its
  subroutine's lines only, and line-by-line running passing over a
  subroutine. The messages are DCL's CLI$_ messages, all warnings.
  Chosen without VMS:
  - A missing GOTO or GOSUB label leaves the procedure at its end of
    file, so it ends with the warning's status (not shown again) unless
    an ON action moves it first (the manual says GOSUB's "is forced to
    exit"). A missing CALL target is a warning and the procedure goes on.
    *(VMS 7.1, `testdata/dcl211`'s L01 to L03, as round 5 found on 7.3:
    USGOTO with the label as its segment, USGOSUB, and USCALL with the
    label in its text; each ends the procedure, CALL's too, with
    `%X10038148`.)*
  - A forward search records the labels it passes (at the GOTO's own
    block level), so a later GOTO finds a label the procedure jumped
    over; the manual says only that labels are entered as DCL
    "encounters" them.
  - A label inside a block the procedure has left can't be a target
    again (the forward search may still find a later one); a search that
    reaches the ELSE of an enclosing block treats that branch as a
    separate block.
  - `IF expr THEN` with nothing after THEN is CLI$_INSFPRM (as ON's is),
    not a block; anything after the expression other than THEN is
    CLI$_NOTHEN.
    *(Phase 211, subtask 15. `IF 1 THEN` alone does nothing and says
    nothing (L04, as round 5). A word after the expression is read as
    another operand before DCL looks for THEN: `IF 1 WRITE SYS$OUTPUT
    "no THEN"` is `%DCL-W-UNDSYM` with `\WRITE\` on VMS 7.1 (L05), and
    in govax now (`dclif.go`). NOTHEN stays for what isn't a symbol's
    name or is a defined one, unconfirmed.)*
    *(Phase 211, subtask 18b, from `testdata/dcl211b`'s I11. A defined
    symbol, a string, or a number where THEN belongs is `%DCL-W-EXPSYN`,
    `%X00038038`, and its second line is the word after it: `IF 1
    DEFINED1 THEN ...`, `IF DEFINED1 DEFINED1 THEN ...`, `IF 1 "TEXT"
    THEN ...`, and `IF 1 2 THEN ...` all show `\THEN\`. govax does the
    same now. NOTHEN stays for what isn't an operand, unconfirmed.)*
  - The command after a block's IF that isn't THEN is CLI$_NOTHEN, the
    block is dropped, and the command isn't run. THEN, ELSE, or ENDIF out
    of place, and a 16th nested block, are CLI$_INVIFNEST.
    *(Phase 211, subtask 15. The commands after a block's IF are passed
    over until its THEN, and a procedure that ends first ends with
    INVIFNEST, `%X1003894A` (L05, as round 5). A THEN or an ENDIF with no
    IF is INVIFNEST, an error, and the procedure goes on under SET NOON
    (L06, L08). An ELSE with no block open is INVIFNEST and ends the
    procedure whatever SET NOON says (L07), which govax now does.)*
  - THEN, ELSE, ENDIF, GOSUB, SUBROUTINE, and a label alone on its line
    leave `$STATUS` alone, as IF and GOTO do (13.15); RETURN with no
    status does too. RETURN with a status sets `$STATUS` without showing
    a message, and the level's ON action looks at it.
    *(Phase 211, subtask 15, from L09. A label, THEN, ENDIF, and GOSUB
    leave `$STATUS` alone. RETURN with no status leaves the status of the
    command before it, marked as shown: `%X00038090` became `%X10038090`
    after a command that failed, and round 5's `%X10000001` followed one
    that succeeded and left `$STATUS` alone. govax keeps each command's
    own status for it (`Interpreter.ownStatus`). `RETURN 44` shows
    `%SYSTEM-F-ABORT` and leaves `%X0000002C`.)*
  - THEN, ELSE, ENDIF, SUBROUTINE, and ENDSUBROUTINE may be shortened to
    four characters when DCL passes over lines or scans for a label.
  - Block IF works at the terminal (level 0) as in a procedure. There a
    label is CLI$_NOLBLS (and the command after it runs), GOTO is
    CLI$_USGOTO, GOSUB CLI$_INVGOSUB, RETURN CLI$_BADRET, CALL
    CLI$_USCALL, and SUBROUTINE and ENDSUBROUTINE CLI$_INVCALL.
    *(Replaced in Phase 211, subtask 15, from L20 and L21. A block needs
    a procedure: at the terminal an IF with no THEN on its line, and then
    each of THEN, ELSE, and ENDIF, is `%DCL-E-INVIFNEST`. A label there is
    NOLBLS with the label and its colon as the segment, and leaves
    `$STATUS` alone. GOTO says nothing and leaves `%X10038148`, GOSUB is
    INVGOSUB, RETURN says nothing and marks `$STATUS` as shown, and CALL,
    SUBROUTINE, and ENDSUBROUTINE are INVCALL, as rounds 5 and 6 found.)*
  - A SUBROUTINE with no ENDSUBROUTINE, reached line by line or as a
    CALL's target, is CLI$_MSNGENDS; a search for a label that runs into
    one is MSNGENDS instead of USGOTO. A stray ENDSUBROUTINE is
    CLI$_INVCALL.
    *(Replaced in Phase 211, subtask 15. Called, a subroutine with no
    ENDSUBROUTINE runs to the end of the file and returns as any other,
    with no message (L10). Reached line by line, it is `%DCL-W-USGOTO`
    with no segment, and the procedure ends with INVCALL's status marked
    as shown, `%X10038942` (L12). govax does both now (`dclcall.go`).
    Unconfirmed: that the search sets that status, which `$STATUS` held
    before the procedure too; a stray ENDSUBROUTINE in a procedure.)*
    *(Confirmed in Phase 211, subtask 18b, by `testdata/dcl211b`'s L21 to
    L24, which govax answered as VMS 7.1 did. A stray ENDSUBROUTINE is
    `%DCL-E-INVCALL`, `%X00038942`, after a command that succeeded and
    after one that failed, and the procedure goes on. The search's
    status is its own: the procedure ends with `%X10038942` whether
    `$STATUS` was a success or UNDSYM's before it.)*
  - A CALL's target must be a label on a SUBROUTINE line; a plain label
    is CLI$_USCALL.
    *(Round 6, on VMS 7.3: the lines run from the label at a new level,
    with INVCALL once at their EXIT. VMS 7.1 differed in `testdata/dcl211`'s
    L11: INVCALL at the CALL, the lines run, INVCALL twice at their EXIT,
    and the procedure ended, SET NOON or not. govax keeps 7.3's, and
    `TestDcl211Oracle` lists the case. Open: which release to follow in
    a rule that only a faulty procedure meets.)*
- **Status**: open for CALL of a plain label, where VMS 7.1 and 7.3
  differ. The rest was settled by rounds 5 and 6 and by Phase 211's DCL
  probe, `testdata/dcl211`, held by multitest's `TestDcl211Oracle`; the
  marks above say what stays unconfirmed.

### [Phase 50] Lexical functions: choices without the DCL Dictionary

- **Where**: `internal/console/dcllexical.go` (the table) and
  `dcllexstring.go`, `dcllexprocess.go`, `dcllexfile.go`,
  `dcllexname.go`, `dcllextime.go`.
- **What**: the lexical functions follow the OpenVMS User's Manual (7.3),
  chapter 15, which describes them only by example (the DCL Dictionary,
  their reference, isn't among the project's manuals). The items
  F$GETJPI, F$GETSYI, and F$GETDVI return are those `$GETJPI`, `$GETSYI`,
  and `$GETDVI` support. Chosen without VMS:
  - Keyword arguments (items, fields, edits, formats) must be spelled in
    full; one the function doesn't have is CLI$_IVKEYW with the keyword
    as its segment. A privilege name that isn't one is IVKEYW too.
    *(Full spellings confirmed by round 5, and by the DCL Dictionary (7.3-1)
    in Phase 211: "Do not abbreviate these keywords." The message for a
    keyword that the function doesn't have is VMS 7.1's: IVKEYW with the
    keyword as its segment, for fourteen calls of twelve functions in
    `testdata/dcl211`'s X01 (Phase 211, subtask 15). The same case confirms
    SYMDEL for too many arguments, ARGREQ for too few, IVFNAM with `\F$NOSUCH(\`
    for a function that DCL doesn't have, and INVRANGE for a field of F$CVSI
    or F$CVUI that reaches outside the string or has a negative position or
    width.)*
  - An argument that should name a symbol (F$TYPE's, F$PID's) and isn't
    a name is CLI$_IVSYMB.
    *(Replaced by round 5: F$TYPE of what isn't a name is ARGREQ.)*
  - F$EXTRACT with a negative offset or length, F$ELEMENT with a negative
    number, and F$CVSI/F$CVUI with a field outside the string or wider
    than 32 bits are CLI$_INVRANGE; F$ELEMENT's delimiter of other than
    one character is CLI$_IVVALU. F$LOCATE of an empty string is 0.
    *(F$EXTRACT's and F$ELEMENT's range rules replaced by round 5, and
    F$LOCATE of "" confirmed. The DCL Dictionary (7.3-1) agrees: F$ELEMENT
    past the last element returns the delimiter, and F$EXTRACT from an offset
    at or past the end returns the null string. F$CVSI's and F$CVUI's INVRANGE
    is still govax's choice.)*
  - F$TYPE says INTEGER for a string that is an integer, allowing blanks
    around it, one sign, and a radix prefix.
    *(Confirmed by round 5. The DCL Dictionary (7.3-1) says the same of "a
    string whose characters form a valid integer".)*
  - F$EDIT never edits quoted text, for any edit, and makes its edits in
    a fixed order (UNCOMMENT, COLLAPSE, COMPRESS, TRIM, LOWERCASE,
    UPCASE) however they're listed.
    *(Confirmed in Phase 211 by the DCL Dictionary (7.3-1): "Edits are not
    applied to quoted sections of strings", the keywords are not abbreviated,
    and UPCASE takes precedence over LOWERCASE. The order of the other edits
    doesn't change a result.)*
  - F$FAO writes an integer given to a string directive in decimal, and
    converts a string given to a numeric one; !%D and !%T take only 0
    (the current time).
    *(Not confirmed: round 5 saw VMS write garbage for the wrong kind of
    value, where govax converts it.)*
  - F$ENVIRONMENT: CONTROL is "Y" and NOCONTROL "T"; ON_SEVERITY is
    "NONE" at the terminal and after SET NOON, "ERROR" by default, and
    "SEVERE" for ON SEVERE_ERROR; PROTECTION is VMS's default, written as
    the manual's 15.6.2 example shows it.
    *(Confirmed in Phase 211 by the DCL Dictionary (7.3-1) for CONTROL and
    NOCONTROL (the characters, separated by commas, or the null string) and
    for ON_SEVERITY's NONE under SET NOON or at DCL command level.
    PROTECTION's string is one that SET PROTECTION/DEFAULT takes, which is all
    that the Dictionary asks of it. The Dictionary lists two items that govax
    lacked, DISIMAGE and RESTRICTED; Phase 211 added them, and CAPTIVE with
    them now answers from the account's flags:
    `TestLexicalEnvironmentAccountFlags`. A subprocess has its parent's
    control characters, `T,Y` and then `Y`, on VMS 7.1 and in govax
    (`testdata/dcl211`'s X02).)*
  - F$VERIFY with only its first argument sets image verification too.
    (Its second argument without the first changes nothing: VMS 7.3,
    testdata/dcl50's round 2.)
    *(The first sentence confirmed in Phase 211 by the DCL Dictionary (7.3-1):
    "If you specify only the procedure-value argument, both procedure and
    image verification are turned on ... or off".)*
  - F$PID keeps a count in its context symbol and sets it back to "" at
    the end of the list, so the next call starts again.
    *(The DCL Dictionary (7.3-1) confirms the null string after the last PID
    and that F$PID "updates the context symbol". On VMS 7.1 the symbol is
    of F$TYPE's PROCESS_CONTEXT while the search goes on and the integer 0
    after the last process, where govax's was an integer and then "".
    govax now does the same (`lexPID`; `testdata/dcl211`'s X03, Phase 211,
    subtask 15).)*
  - F$GETJPI writes PIDs (PID, MASTER_PID, OWNER) as eight hexadecimal
    digits, UICs as `$FAO`'s !%I does ("[SYSTEM]"), privileges as their
    names in bit order (DETACH and NOACNT where two names share a bit),
    MODE and JOBTYPE as keywords, and STATE as SHOW SYSTEM does.
    USERNAME keeps its blank padding. F$USER is F$GETJPI's UIC.
    *(The types confirmed in Phase 211 by the DCL Dictionary (7.3-1): PID,
    MASTER_PID, OWNER, UIC, CURPRIV, MODE, and STATE are strings, JOBTYPE an
    integer, and USERNAME is "12 characters filled" with blanks. The
    Dictionary doesn't give the strings' forms.)*
  - F$SEARCH searches once per stream for a new specification, and after
    the "" that ends a search the stream starts again, so a name without
    wildcards is found on every other call. A field the specification
    leaves out isn't a wildcard (no default name). Host files are
    matched without regard to case.
    *(A name without wildcards was replaced by round 5: it is found on every
    call. The DCL Dictionary (7.3-1) agrees ("otherwise, the F$SEARCH always
    returns the same file specification"), and confirms that F$SEARCH "does
    not supply defaults for a file name or type" and that a new specification
    starts a stream's search again.)*
  - F$PARSE returns "" for a specification RMS can't parse; with no
    device at all (a default on the host), it returns the fields without
    checking anything.
    *(The null string confirmed in Phase 211 by the DCL Dictionary (7.3-1),
    for bad syntax and for a disk or directory that doesn't exist. The
    Dictionary adds that with a field name or SYNTAX_ONLY F$PARSE "returns the
    appropriate information". On VMS 7.1 (`testdata/dcl211`'s X01) that is
    the field for a device or a directory that isn't there, the whole
    specification with SYNTAX_ONLY, and "" every way for a specification
    whose syntax is wrong, which is what govax returned already.)*
    *(Replaced in Phase 211, subtask 18b: a disk drive whose volume isn't
    mounted is no name either. VMS 7.1's `F$PARSE("DUA3:[000000]000000.DIR")`
    was "" (`testdata/dcl211b`'s X21), where govax gave the name back, as
    it does for a terminal, which has nothing to check. `rms.Session.Parse`
    now tells the two apart by whether the device holds files; dclcmd's
    `TestLexicalsNotMounted`. Unconfirmed: a tape drive with no volume
    mounted, which govax treats as the disk drive.)*
  - F$CVTIME: an absolute time's missing date fields are today's and its
    missing time fields 0 ("14:00", "9-OCT-2026" at midnight); in
    comparison format DAYOFYEAR and the other OFYEAR fields are
    zero-filled (3, 4, 6, and 8 digits); in absolute format the date has
    no leading blank ("9-OCT-2026"); a delta's DATETIME is "1
    02:03:04.50". A combination splits at the first + or - where both
    halves read.
    *(Confirmed in Phase 211 by the DCL Dictionary (7.3-1): missing date
    fields are the current date's and missing time fields zero, and the
    absolute format's single-digit day has no leading space or zero. Round 5
    took the OFYEAR fields away, which VMS 7.3 refused though the Dictionary
    lists them. The Dictionary writes the delta format `dddd-hh:mm:ss.cc`,
    with a hyphen where VMS 7.3 wrote a blank in rounds 5 and 6; govax follows
    VMS's output.)*
  - F$MESSAGE takes one argument, as in VMS 7.3 (later releases added a
    second), and returns the message file's text with its FAO directives
    as they are.
    *(Not confirmed. The DCL Dictionary (7.3-1) gives F$MESSAGE a second
    argument, `message-component-list` (FACILITY, SEVERITY, IDENT, TEXT). The
    same Dictionary has F$CVTIME's OFYEAR fields, which VMS 7.3 refused in
    round 5, so in places it describes a later DCL than the VAX's.)*
    *(Replaced in Phase 211, subtask 15: VMS 7.1's F$MESSAGE takes the
    second argument (`testdata/dcl211`'s X01). `F$MESSAGE(%X1C,"TEXT")` is
    `process quota exceeded`, `"FACILITY,SEVERITY,IDENT"` is
    `%SYSTEM-F-EXQUOTA`, and a component that it doesn't have is IVKEYW.
    govax's does the same (`lexMessage`, `messageParts`).)*
- **Status**: read against the DCL Dictionary (7.3-1) in Phase 211, which the
  project didn't have when the entry was written, and asked of VMS 7.1 by
  Phase 211's DCL probe, `testdata/dcl211`, which multitest's
  `TestDcl211Oracle` holds govax to. The bullets carry their marks; round 5
  of the probe had settled others ("[Phase 50] Round 5" below). Left
  unconfirmed: the message for an argument that should name a symbol and
  doesn't, and F$FAO given the wrong kind of value.

### [Phase 51] F$CONTEXT, F$DEVICE, F$FILE_ATTRIBUTES, F$IDENTIFIER: choices without a probe

- **Where**: `internal/dclshell/dcllexcontext.go` (F$CONTEXT, and
  F$PID with a context), `dcllexfile.go` (F$DEVICE, F$FILE_ATTRIBUTES),
  `dcllexprocess.go` (F$IDENTIFIER); `internal/rms/fileattr.go`
  (`Session.FileAttributes`); `internal/corevms/lexical.go`
  (`DeviceScan`, `IdentifierValue`, `IdentifierName`).
- **What**: the four functions follow the DCL Dictionary (7.3-1).
  F$CSID and F$LICENSE stay CLI$_LEXNOTIMPL by choice: govax has no
  cluster or licenses for them to report (F$GETQUI came with Phase 98's
  batch queues, subtask 9). Chosen without VMS:
  - F$CONTEXT's symbol's value is the context's number, an integer; once
    F$PID's "" or CANCEL ends the context it is "", a string. A symbol
    that names no live context is CLI$_NOTCTX, a criterion added after
    F$PID has used the context CLI$_FRZNCTX (the message file's words);
    a selection item, qualifier, keyword value, or privilege it doesn't
    know is CLI$_IVKEYW, an integer value that isn't one CLI$_IVVALU, a
    missing value or qualifier CLI$_ARGREQ. A list's values are split at
    commas outside brackets, so "[1,4]" is one UIC; UIC also takes an
    identifier's name. HW_MODEL, HW_NAME, and STS aren't supported
    (IVKEYW). (Resolved, Phase 94's subtask 8: F$PID passes over, and
    F$GETJPI refuses with NOPRIV, a process $GETJPI's rule doesn't let
    the caller see, as VMS 7.1 did.)
    *(Phase 211, subtask 15, from `testdata/dcl211`'s X03. Confirmed on
    VMS 7.1: NOTCTX and FRZNCTX, each with the symbol's name as its
    segment; IVKEYW for a context type, an item, a qualifier, or a
    privilege that F$CONTEXT doesn't know; ARGREQ for a value or a
    qualifier left out; `[1,4]` as one UIC, and a UIC by an identifier's
    name. Replaced, and govax now does VMS's: the symbol is of F$TYPE's
    PROCESS_CONTEXT, not an integer; CANCEL deletes the symbol, so a
    reference to it afterward is UNDSYM; after F$PID's last process the
    symbol is the integer 0; a symbol that holds anything else is made a
    context, by F$CONTEXT and by F$PID; an integer value that isn't one
    is `%DCL-W-NUMBER` with the value, not IVVALU; HW_NAME is taken, and
    HW_MODEL and STS refuse their value with IVKEYW. Unconfirmed: which
    keywords HW_MODEL and STS take (govax refuses every value), and what
    HW_NAME selects by. Not copied: VMS 7.1 wrote `%DCL-S-NORMAL` when a
    UIC was given by an identifier's name, a defect by its look.)*
  - F$DEVICE returns names with the node's, "_GOVAX$DUA0:" (VMS 7.3
    equated OPEN's logical name to "_SIMVAX$DUA1"), in SHOW DEVICE's
    order (by class, then name and unit number; 2026-11-03); the
    class and type are $DCDEF's and $DTDEF's names without their
    prefixes, one that isn't is IVKEYW, and a type without a class
    SS$_BADPARAM. MOUNT's disks have no device type, so a type selects
    none of them. Streams behave as F$SEARCH's.
    *(Phase 211, subtask 15, from X04. VMS 7.1's names have the node's,
    `_SIMVAX$DUA0:`, and a class or a type that F$DEVICE doesn't know is
    IVKEYW. Replaced: a type with no class is `%DCL-W-ARGREQ`; and the
    name is compared with the whole name that is returned, so
    `F$DEVICE("OPA0:")` is "" where `*OPA0*` finds the terminal
    (`corevms.DeviceScan`). VMS's order is its I/O database's, which the
    Dictionary calls "no particular order"; govax's stays by class and
    name, and the oracle leaves the two lists out.)*
  - F$FILE_ATTRIBUTES applies no default name (no type is an empty
    type); a wildcard is RMS$_WLD, a missing file RMS$_FNF (RMS$_DNF for
    a missing directory), each shown as its message. EOF is the blocks
    used, as DIRECTORY/SIZE counts them; MRS is the header's maximum
    record size and LRL its record size, which RMS keeps as the longest
    record; a date never set is "17-NOV-1858 00:00:00.00"; PRO is
    "SYSTEM=RWED, OWNER=RWED, GROUP=RE, WORLD="; UIC as !%I writes it;
    DVI as OPEN's logical name is equated, "_GOVAX$DUA0" without a colon;
    BLS 512; VERLIMIT 32767 for none; KNOWN and SHELVED FALSE, MOVE and
    SHELVABLE TRUE, STORED_SEMANTICS "", FILE_LENGTH_HINT "(-1,-1)". A
    host file reads as stream-LF with CR carriage control, its size in
    blocks, its modification time as CDT and RDT, owned by [1,4].
    *(Phase 211, subtask 15, from X05. VMS 7.1 agreed on every item that
    it has, for a file never written and for one of two records. It
    doesn't have FILE_LENGTH_HINT or VERLIMIT, items of later releases
    that the Dictionary (7.3-1) lists and govax keeps. Replaced: a
    failure is shown as its condition with the specification, as it was
    given, as the segment; a file or a directory that isn't there is
    `%SYSTEM-W-NOSUCHFILE` and a device that isn't there
    `%SYSTEM-F-IVDEVNAM`, where govax showed RMS's messages; a wildcard
    stays `%RMS-F-WLD`. The default name is confirmed: `D211E`, with no
    type, didn't find D211E.TMP. Unconfirmed: a device that isn't ready
    is its reason, as `%SYSTEM-W-DEVALLOC` for another user's.)*
    *(Replaced in Phase 211, subtask 18b, from `testdata/dcl211b`'s X21
    and Z99: a drive whose volume isn't mounted, and one with no disk in
    it, are both `%SYSTEM-F-DEVNOTMOUNT, device is not mounted`,
    `$STATUS` `%X0000007C`, with the specification as the segment. govax
    said IVDEVNAM for both. Still unconfirmed: a volume that the process
    may not reach for a reason of its own, another job's private volume,
    which govax shows as that reason, `%SYSTEM-W-DEVALLOC`.)*
  - F$IDENTIFIER: a name the rights database doesn't have is 0, and so is
    one that can't be an identifier ($ASCTOID's SS$_IVIDENT); a value it
    doesn't have is "". NUMBER_TO_NAME of a UIC is the username without
    brackets, as the Dictionary's example shows.
    *(The 0 and the "" are the DCL Dictionary's own words, read again in Phase
    211: "a null string (if you are converting from number to name) or a zero
    (if you are converting from name to number)".)*
    *(Confirmed on VMS 7.1 by `testdata/dcl211`'s X01, Phase 211's
    subtask 15: 0 for a name, and for `[1,4]` as a name, and "" for a
    number that the rights database doesn't have.)*
- **Status**: settled by Phase 211's DCL probe, `testdata/dcl211`, which
  multitest's `TestDcl211Oracle` holds govax to. The marks say what
  stays unconfirmed: HW_MODEL's and STS's keywords, and
  F$FILE_ATTRIBUTES of another job's private volume (a drive with
  nothing mounted is settled by `testdata/dcl211b`). A host file's
  attributes are govax's own.

### [Phase 142] Command tables, the CLI$ routines, and SET COMMAND

- **Where**: `internal/dcl` (`cld.go`, the CLD reader; `query.go`), `internal/dclcmd`
  (`setcommand.go`, `setcommandobj.go`, `clirtn.go`), `internal/dclshell/setcommand.go`,
  `internal/librtl` (`clirtn.go`, `clidclparse.go`). The probe is `testdata/cli142`;
  `cli142Known` and `cli142r2Known` (`internal/console/cli142_test.go`) list the cases that
  still differ from VMS 7.1's, and fail if one comes to answer as VMS did.
- **What**:
  - **Command tables are govax's own format.** SET COMMAND/OBJECT writes a table of
    definitions as text behind a `GOVAXCLD` header, where VMS's Command Definition Utility
    writes DCL's private binary layout. A table VMS made can't be read by govax's
    CLI$DCL_PARSE, which returns CLI$_INVREQTYP (unconfirmed: what VMS's routine says of a
    table it can't read wasn't asked). The object's size and the LINK map's module differ
    from VMS's (the probe's L01 to L03).
  - **CLI$INTERFACE is govax's.** LINK takes CLI$PRESENT, CLI$GET_VALUE, CLI$DCL_PARSE,
    CLI$DISPATCH, and CLI$NEXT_QUAL from govax's module before STARLET.OLB, so a program
    linked with VMS's libraries still gets govax's routines. SYS$CLI doesn't decode VMS's
    request blocks, so VMS's own CLI$INTERFACE module couldn't work. CLI$NEXT_QUAL signals
    GOVAX-E-NOTIMPL.
  - **So an image govax links that calls a CLI$ routine runs only on govax.** Each of
    govax's CLI$ entries is a stub that enters Go with XFC, an opcode a VAX reserves to
    customers. VMS 7.1 activated WHAT.EXE as govax linked it, and ANALYZE/IMAGE found no
    error, but its first CLI$PRESENT stopped with %SYSTEM-F-OPCCUS at the stub (Phase 159's
    probe, `testdata/what159`'s round 3, A01). The same program assembled and linked on
    the VAX from govax's compiler's MACRO ran as on govax. WHAT.EXE, TYPE.EXE, and
    DCLSHR.EXE have the stubs; PLIGRTL, FTNRTL, FCALC, and PCALC have none. Running
    govax-linked images unchanged on VMS would need govax's CLI$INTERFACE to ask through
    SYS$CLI as VMS's does, with SYS$CLI decoding VMS's request blocks.
  - **No table images.** SET COMMAND/TABLE=file and /OUTPUT=file, which read and write a
    command table image on VMS, are refused with govax's %DCL-E-CMDTABLEFILE (C12). A
    process's table is an overlay that DCL keeps; CONSOLE.DCL's `/image=` adds a command for
    every process.
  - **The listing's heading** names govax's utility ("GOVAX Command Definition Utility" and
    its build) where VMS's names "OpenVMS Command Definition Utility V05-13" (C01, R26,
    R27). Its pages, numbers, and times are VMS's.
  - **The replay's SYS$SYSTEM.** The probe's volume has no SYS$SYSTEM, so a verb with no
    IMAGE clause is looked for as RUN would look (I06). Not a deviation of govax's DCL, which
    does as VMS does on a system volume.
  - **Unconfirmed rules**, govax's choices where neither the manuals nor the probe's two
    rounds said:
    - A process whose DCL hasn't parsed a command yet answers CLI$PRESENT and CLI$GET_VALUE
      with CLI$_ABSENT.
    - A verb SET COMMAND added is matched against the system's verbs by the one rule for
      abbreviations, as if the two were one table.
    - A positional qualifier's keyword path answers for the parameter value fetched last, as
      the qualifier itself does.
    - The entities of govax's own commands are named as their `.dcl` entries name them,
      where VMS's tables have P1 and the like: RUN's P1 is labeled, but MCR has IMAGE and
      TEXT, and the other built-in commands their own names. Only an image run by such a
      command would see the difference.
- **Status**: open.

### [Phase 113] A user-mode SYS$OUTPUT and govax's own utilities

- **Where**: `internal/dclcmd` (TYPE, DIRECTORY, DUMP, and the other commands govax runs in Go);
  `internal/corevms/outfile.go` (an image's SYS$OUTPUT).
- **What**: on VMS, `DEFINE/USER SYS$OUTPUT file` before TYPE sends TYPE's output to the file,
  TYPE being an image. govax's TYPE, and its other built-in utilities, write to DCL's own
  SYS$OUTPUT whatever the user-mode name says; an image run by RUN does follow it. Found by
  Phase 113's probe round rehearsal (`testdata/err113`), which no longer depends on it.
  Phase 116's DIFFERENCES is the first built-in utility to follow it (`differences.userOutput`,
  testdata/dif116's O09); the others still don't. *(TYPE has followed it since it became an image,
  TYPE.EXE; `testdata/fil211`'s T05 holds it to VMS's file, byte for byte.)*
  - **MACRO's two streams.** VMS 7.1's MACRO writes an error's line to SYS$OUTPUT, and to
    SYS$ERROR as well when SYS$ERROR is a terminal and SYS$OUTPUT isn't; the summary and the
    command line go to SYS$ERROR alone, with a listing and without one (`testdata/fil211`'s M01
    to M04: SYS$OUTPUT a file, SYS$ERROR a file, and each a file of its own). govax's MACRO, a Go
    command, writes all of it to the process's own output, and sees neither name defined as a
    file; with a listing and SYS$OUTPUT defined as a file it shows no summary at all. M02 to M04
    are on `fil211Differences`. The fix is PLAN.md's candidate phase, "Go commands on an image's
    footing".
- **Status**: open.

### [Phase 116] F$FAO's !XL of a string

- **Where**: DCL's F$FAO (`internal/dclshell`); `testdata/dif116`'s round 1 status lines.
- **What**: DIF116.COM printed `F$FAO("!XL",$STATUS)`. `$STATUS` is a string symbol, and VMS's F$FAO
  passed the string by descriptor, so `!XL` printed its address (round 1's log); govax's F$FAO
  converted the string to its value and printed the status. The probe's second round wrote the
  string itself. The opr150 probe (Phase 150) shows the same: its `F$FAO("!XL",$STATUS)` after
  each command printed one value throughout, the string's address, so its status lines are
  masked in the oracle (`$STATUS` itself is a string symbol in govax too, since Phase 50). So
  does the read189 probe (Phase 189): RTMO.COM's `S = $STATUS` copies the string, and its
  `F$FAO("!XL", S)` printed %X7FFEC964 for every READ; `TestRead189Oracle` leaves the line out.
- **Status**: open; a procedure that depends on VMS's answer is unlikely.

### [Phase 50] Command procedure rules chosen without a manual or probe

- **Where**: `internal/console/procedure.go`; `internal/vmserrors/codes_cli.go`
  (CLI_DEFOVF, CLI_STKOVF, CLI_SKPDAT).
- **What**: `@` follows the OpenVMS User's Manual (7.3), chapters 12 to
  14. Chosen without it or a VMS run:
  - (Settled, see the status.) A ninth parameter's message and the
    deepest level allowed: govax first gave MAXPARM and its own MAXDEPTH,
    an error, refusing the 33rd level above the terminal.
  - One SKPDAT warning for each run of skipped data lines. A `$` must be
    the record's first character (an indented `$` makes a data line).
    *(Phase 211, subtask 15, from `testdata/dcl211`'s P01. Data lines that
    follow no image are each read as a command, `%DCL-W-IVVERB` with the
    line's first word, on VMS 7.1 and in govax. A record whose `$` follows
    blanks, read that way, is the command after the `$`: VMS ran it, and
    govax now does (`runLevel`). SKPDAT after an image that left data
    unread wasn't asked and is unchanged.)*
  - `/OUTPUT=` with no file type gets `.LIS` (the manual says so for
    `@`). A bare name is in the default directory, not beside the
    procedure. NL: (or NLA0:) discards the output, and no other device
    is recognized. `/OUTPUT` may be abbreviated to `/O`, blanks are
    allowed around its `=`, and it can't be given without a value.
    *(`.LIS` confirmed on VMS 7.1: `testdata/dcl211`'s P02.)*
  - A blank before a qualifier makes it a parameter (13.6.4), even
    between the file name and the first parameter.
    *(Replaced in Phase 211, subtask 15: VMS 7.1 sent the output of
    `@D211P2 /OUTPUT=D211P2A X` to D211P2A.LIS, with X as P1 (P02), so
    `/OUTPUT` counts after blanks too (`parseProcedureCommand`).
    Unconfirmed: anything else that starts with `/` after a blank, and
    `/OUTPUT` after the first parameter, are parameters.)*
    *(Phase 211, subtask 18b, from `testdata/dcl211b`'s P11. Before the
    first parameter, a qualifier other than `/OUTPUT` is `%DCL-W-IVQUAL`
    with no second line, `%X00038240`, with a blank before it or none
    (`@D211BP /NOSUCH`, `@D211BP/NOSUCH`), and `@D211BP /OUTPUT=D211BPC
    /NOSUCH` is refused before any file is made. After the first
    parameter, `/OUTPUT=D211BPA` is P2. govax does the same now, where it
    took `/NOSUCH` after a blank for P1 and reported the other with a
    message of its own. A `/` alone after a blank is still a parameter,
    unconfirmed.)*
  - An unquoted host file name, which DCL uppercases, is also tried in
    lowercase. A host procedure is found through govax's search path.
  - A command line reached while the debugger reads the procedure's data
    ends its session (EXIT), and in the interactive assembler is `.END`,
    each as end of file on its input.
  - A failure that isn't a VMS status counts as an error, so it ends the
    procedure.
- **Status**: unconfirmed; candidates for Phase 50's VMS probe
  (subtask 20). DCL's message file has CLI$_DEFOVF ("too many command
  procedure parameters - limit to eight") and CLI$_STKOVF ("command
  procedures too deeply nested - limit to 32 levels"), and VMS 7.3 gave
  them for a ninth parameter and for the @ that would make the 32nd
  level, the terminal's among them, both as warnings (`testdata/dcl50`);
  govax now does the same. VMS made `/OUTPUT=.LOG` a file named `.LOG`;
  govax does too since Phase 51 (a new volume file may have a type and
  no name).

### [Phase 50] Substitution and expression rules, settled by a probe

- **Where**: `internal/console/dclsubst.go`, `dclexpr.go`, `dcllexical.go`,
  `dispatch.go`; `internal/vmserrors/codes_cli.go`.
- **What**: symbol substitution and expressions follow the OpenVMS
  User's Manual (7.3), 12.4 to 12.13. Where it was silent, govax first
  chose, and `testdata/dcl50`'s probe then asked VMS 7.3 (2026-10-09);
  govax now does what VMS did (the README lists each answer, and
  `TestProbe50Oracle` replays the expression and substitution cases
  against VMS's log). The choices the probe overturned: division by zero
  (2147483647, not an error), an unclosed quote (runs to the end of the
  line, not an error), a missing closing apostrophe (substitutes), `&` in
  `:=` and `@` (not substituted), an alias of an alias (IVVERB, not
  followed), `.EQ` with no closing dot (accepted), `.NOT.` after an
  operator (accepted), `1 + 2)` (assigned, then SYMDEL), too many
  lexical arguments (SYMDEL, not MAXPARM), a self-naming symbol (EXPSYN),
  segment lines (only on some messages), lexical abbreviations (against
  VMS's whole set of names), and the message prefix (`%DCL-`, for every
  message of govax's CLI facility).
  Still chosen without VMS: the quotient of a negative number divided by
  zero (2147483647 too); that `''NAME` inside quotes needs its closing
  apostrophe; that a comment isn't scanned; that a foreign command's text
  gets no `&` substitution; that an `&` value in a command is one quoted
  token, never read again for qualifiers; that a command line not
  starting with a letter, `$`, or `_` is NOCOMD.
  SHOW SYMBOL shows a quote in a value as it is, not doubled, as the
  manual's 12.6.1 example and VMS's log do (Phase 34 doubled it).
- **Status**: fixed to VMS 7.3's behavior where the probe answered; the
  rest unconfirmed, for a later round.

### [Phase 50] Statuses and ON: rules from the manual, the probe, and choice

- **Where**: `internal/console/dclstatus.go`, `procedure.go`, `run.go`;
  `internal/vmsdef/messages.go`, `internal/corevms/message.go`.
- **What**: `$STATUS`, `$SEVERITY`, EXIT's status, ON, and SET [NO]ON
  follow the OpenVMS User's Manual (7.3), 13.8 to 13.15. VMS 7.3's run of
  `testdata/dcl50` settled: `$STATUS` and `$SEVERITY` are global string
  symbols (`"%X00030001"`, `"0"`); a command that succeeds gives
  CLI$_NORMAL; a DCL message's status is its CLI$_ value, without bit 28
  though its message was shown (`TestProbe50Oracle` compares every case's
  `$STATUS`); SHOW SYMBOL leaves `$STATUS` alone; the end of a procedure
  passes `$STATUS` on, unmarked and not shown again (each of the 31
  levels of `probe50r.com` ended with STKOVF's %X00038128); EXIT without
  a status passes it with bit 28 set (%X10038028); `EXIT n` passes n, its
  message shown at the level above unless n is odd or has bit 28 set, and
  `$STATUS` is n as given; the system facility's message 0 is SS$_NORMAL's
  only (EXIT 0, 2, and 4 show `%NONAME-x-NOMSG, Message number
  0000000n`; `vmsdef.LookupMessage` and corevms's NOMSG stand-in now say
  so). `TestProbe50Statuses` replays section D.
  Chosen without VMS:
  - govax's statuses are its own codes; a failure's condition value is
    VMS's for the message of the same name in the matching facility
    (CLI_IVVERB is CLI$_IVVERB), with govax's severity, and govax's own
    code where VMS has no such name. Any other Go error is SS$_ABORT.
    Successful govax commands that are images on VMS (DIRECTORY, TYPE,
    ...) give CLI$_NORMAL, not the image's status.
  - EXIT without a status sets bit 28 whatever the status, a success too
    (the probe showed it only after a warning).
  - When ON's action is taken, `$STATUS` is the failing command's, and
    the action's own command sets it as any command does (CONTINUE
    leaves it). The manual says `$STATUS` "in general" becomes success
    (13.9.1); the common `ON ERROR THEN GOTO` handler that reads
    `$STATUS` suggests otherwise.
  - ON's command, already through apostrophe substitution as part of
    the ON line, is dispatched as a line again when it runs, so a value
    holding apostrophes is substituted a second time.
  - ON CONTROL_Y doesn't change the error action or SET NOON; an error
    ON turns SET NOON off (13.10 says so). ON and SET [NO]ON at the
    terminal are accepted and do nothing.
  - SKPDAT's warning sets `$STATUS` and can take ON's action.
  - RUN of an image that ends with a failure shows the status's message
    (unless bit 28 is set) and fails; one stopped another way (a HALT, a
    limit, CTRL/C) reports nothing, and a run under the debugger leaves
    `$STATUS` alone.
  - (Fixed, Phase 51.) A procedure that isn't found was govax's
    SS$_NOSUCHFILE, a warning; VMS gave DCL-E-OPENIN with RMS-E-FNF
    (`$STATUS` %X10018292), an error, which ends the calling procedure,
    and govax now does too (`procedureNotFound`). TYPE of a missing file
    is now VMS's TYPE-W-SEARCHFAIL with RMS-E-FNF (%X10951238). Chosen
    without VMS: a missing directory is RMS-E-DNF with
    -SYSTEM-W-NOSUCHFILE under it, as OPEN's is; a host file is shown by
    its path.
- **Status**: fixed to VMS 7.3's behavior where the probe answered; the
  rest unconfirmed, for a later round.

### [Phase 50] Verification: settled by a probe, and the rest chosen

- **Where**: `internal/console/dclverify.go` (SET VERIFY, SET PREFIX,
  the echo), `dclsubst.go` (F$VERIFY in a comment), `dispatch.go`,
  `procedure.go`, `dclif.go`, `dclcall.go`.
- **What**: testdata/dcl50's round 2 (`probe50v.com`, VMS 7.3's log in
  `vax/probe50v.log`, replayed by `TestProbe50VOracle`) settled: a line
  is shown after its apostrophe substitutions, a continued command a
  record at a time, each record substituted; comment and blank `$`
  lines are shown; the THEN of a false block IF isn't, its ELSE and
  ENDIF are, and nothing between; a CALL shows the SUBROUTINE line, then
  the body, then ENDSUBROUTINE; an ON action isn't shown;
  `'F$VERIFY(n)'` in a comment (or a command's trailing comment) is
  performed, abbreviated or not, with or without its closing
  apostrophe, and the line is shown with the call replaced by its value;
  a nested procedure's SET NOVERIFY or `'F$VERIFY(0)'` lasts after it
  returns; SET VERIFY's keywords may be abbreviated (IMA was taken); SET
  NOVERIFY with keywords is CLI$_CONFLICT (`\NOVERIFY\` as typed); SET
  PREFIX with `!UL`/`!AS`/`!XL`, or `"!%D !"`, is CLI$_INVPREFIX and the
  prefix stays; F$VERIFY(,1) changes nothing. Chosen without VMS:
  - Which prefix control strings are valid: only !%T and !%D may take an
    argument (0, the current time), with a field width; !/, !_, !^, !!,
    and !n*c are allowed; anything else, and a "!" at the end, is
    INVPREFIX (whether `!%D` alone is valid is unconfirmed: the refused
    `"!%D !"` ends with a lone "!"). A control string over 64 characters
    is CLI$_IVVALU.
  - Nothing in a comment but F$VERIFY is substituted, and a call with an
    error is left as it is.
  - A continued command whose records can't be matched to its scanned
    line (an apostrophe pair spanning two records) is shown as one line.
  - The comment on a continued command's first record isn't scanned, so
    F$VERIFY in it isn't performed.
- **Section V6**, image verification, came with subtask 16 (below, "SYS$INPUT
  from a procedure"): VMS shows each data line TYPE SYS$INPUT reads
  (then TYPE writes it), and a data line after a DCL command that isn't
  an image (SET VERIFY) was shown and then read as a command,
  `%DCL-W-IVVERB \DATA\`, not passed over with SKPDAT.
- **Status**: VMS's answers followed; the choices above unconfirmed.

### [Phase 50] SYS$INPUT from a procedure: settled by two probes, and the rest chosen

- **Where**: `internal/console/dclinput.go` (`procedureInput`,
  `readData`, DECK and EOD, `dclOwnCommands`, TYPE SYS$INPUT),
  `procedure.go` (`runLevel`, `procedureSource.Read`), `dispatch.go`,
  `internal/corevms/input.go` (`RedirectInput`).
- **What**: an image a procedure runs reads the procedure's data lines
  as SYS$INPUT, to the next `$` line (User's Manual, 13.1.3, 14.1); DECK
  and EOD follow the DCL Dictionary. VMS 7.3 settled (testdata/dcl50's
  V6 and round 3, `probe50i.com`, replayed by `TestProbe50IOracle`):
  - Image verification shows each line as it is read, before the image
    uses it, without the prefix; the DECK record and the record that
    ends a deck aren't shown.
  - After an image, the data up to the next `$` record is skipped with
    one SKPDAT: SHOW LOGICAL, DIRECTORY (alone or after IF's THEN), and
    a TYPE that failed were images. After DCL's own commands a data line
    is read as a command: assignments, SHOW SYMBOL (failing too), SHOW
    DEFAULT, SHOW TRANSLATION, SET DEFAULT, SET PROMPT, SET [NO]ON, SET
    VERIFY, SET SYMBOL, DEFINE, ASSIGN, DEASSIGN, IF (false, or true
    with one of these), CONTINUE, WRITE, WAIT, an unknown verb, GOTO and
    a label, GOSUB's RETURN, CALL, and @; so is a procedure's first
    record.
  - A lone `$` ends the skipping: the data line after it was read as a
    command.
  - A `$` after blanks or a tab is data; an empty record is data.
  - DECK read by DCL as a command is CLI$_IVVALU, a warning (%X00038088),
    with or without /DOLLARS, and starts no deck. EOD read by DCL does
    nothing and leaves `$STATUS` alone.
  - /DOLLARS's string is uppercased unless quoted, and ends the deck at a
    record that starts with it in column 1, case and all (`ENDING`
    ended a deck of END; `end, lowercase` didn't). /DOLLARS with no
    string ends at EOD. An EOD with no deck (`$EOD` too) ends the input
    and is used up; the data after it is skipped (SKPDAT), being after
    an image.
  - TYPE of a logical name that translates to SYS$INPUT, directly or
    through another, types the data.
  - A line `%%` read as a command is IVVERB, `\%%\`, not NOCOMD: `%`
    can start a verb (round 1 gave NOCOMD for an apostrophe).
  - For subtask 17: READ SYS$INPUT reads the next record whatever it is,
    a `$` line or an EOD included (so it reaches no end of file at one),
    and the data line after the record it took is read as a command;
    WRITE leaves `$STATUS` at RMS$_NORMAL, %X00010001.
- **Chosen without VMS**:
  - govax's own commands (PRINT, ECHO, TIME, SET RADIX, ...) count as
    images. A command whose qualifiers the grammar refuses counts as one
    of DCL's (no image would have run).
    *(Partly resolved in Phase 159: its probe asked VMS 7.1 about every
    command it has, and seven commands moved to VMS's side of the line,
    `dclOwnCommands`; PRINT runs an image there, as here. Only govax's own
    commands, which VMS lacks, are still chosen.)*
  - A `$!` comment record ends the skipping as a lone `$` does.
  - DECK at the terminal is IVVALU too.
  - DECK's other forms (a parameter, another qualifier) read by an image
    aren't a DECK, so the record ends its input like any `$` record. A
    deck an image started and didn't read to its end goes on when DCL
    reads again: its records are data.
  - What an image has taken into its input buffer but not read when it
    ends is lost, not skipped with SKPDAT (an image reads a line at a
    time, so this is only part of a line).
  - TYPE follows each logical name's first equivalence string, and one
    with a directory or file name after the device is a file. At the
    terminal TYPE SYS$INPUT reads to Ctrl/Z.
  - Lines the debugger or the interactive assembler read are given to
    them as before; an image they run (the debugger's GO) reads the
    procedure's data too, so the two interleave as on VMS.
  - A subprocess an image starts keeps the procedure's input only until
    the command ends; after that it reads end of file.
- **Status**: VMS's answers followed; the choices above unconfirmed.

### [Phase 50] DCL's file I/O: settled by a probe, and the rest chosen

- **Where**: `internal/console/dclfile.go` (OPEN, CLOSE, READ, WRITE,
  INQUIRE), `internal/rms/dclfile.go` (`Session.OpenDCLFile`,
  `DCLFile`), `internal/console/dclstatus.go` (`branchStatus`,
  `endStatus`), `procedure.go` (`procedureLine`'s ON check),
  `logical.go` (SHOW LOGICAL/FULL's name attributes, DEASSIGN's status),
  `type.go` and `internal/rms/type.go` (TYPE of an open file),
  `page.go` (`readReply`'s Ctrl/Z), `internal/vmserrors/error.go` (the
  segment line's length).
- **What**: the five commands as the DCL Dictionary (7.3-1) describes
  them, checked against VMS 7.3 in round 4 of testdata/dcl50
  (`probe50f.com`, and the interactive `probe50q.com`, replayed by
  `TestProbe50FOracle` and `TestProbe50QOracle`; every section matches,
  but for the layouts of DELETE, DIRECTORY, and DUMP). VMS 7.3 settled:
  - **Statuses.** OPEN and INQUIRE leave %X00000001, an OPEN passed over
    (the name already has a file) and READ CLI$_NORMAL, WRITE and CLOSE
    RMS$_NORMAL, DEASSIGN %X00000001, CLOSE/NOLOG of a name never opened
    CLI$_NORMAL (and no message). OPEN's failure is `%DCL-E-OPENIN, error
    opening NAME as input` (OPENOUT only for a new file: /APPEND and
    /READ/WRITE of a missing file are OPENIN), then RMS's message, and
    under RMS$_DNF `-SYSTEM-W-NOSUCHFILE`; `$STATUS` is the RMS status
    with bit 28 set, even at an /ERROR label. READ's and WRITE's failures
    are RMS's message alone, their status without bit 28, at a label
    too. A READ that fails leaves its symbol alone (no local symbol is
    made).
  - **A branch is success to the procedure.** After an /END_OF_FILE
    branch `$STATUS` was RMS$_EOF, but the procedure's EXIT (no status)
    ended it with %X10030001: DCL's own status after a branch is
    CLI$_NORMAL (govax's `endStatus`, used by EXIT and the end of file).
  - **Files.** A new file is VFC, 2 bytes of fixed control, print-file
    carriage control (DIRECTORY/FULL); records as READ reads them, the
    fixed control left out (DUMP/RECORD). An open that writes may read
    and update: READ of a new file was RMS$_EOF, WRITE/UPDATE RMS$_CUR,
    not RMS$_FAC; /READ/APPEND reads from the end. WRITE before
    /READ/WRITE's end of file is RMS$_NEF, WRITE/UPDATE of another length
    RMS$_RSZ.
  - **Sharing.** A file OPEN/WRITE has open (no /SHARE) keeps every other
    opener out: a reader, a /SHARE reader, and TYPE (`%TYPE-W-OPENIN`,
    RMS$_FLK). Two /SHARE=READ readers share a file and keep /APPEND
    out. So without /SHARE the sharing is RMS's default (GET for a
    reader, none for a writer), not the manual's "others may read".
  - **The logical name** is `[super,confine]`, equated to
    `_SIMVAX$DUA1` (the node's physical device name, no colon)
    `[terminal]`. It is the way to the file: TYPE of it typed the file,
    using up READ's records; once deassigned, READ and CLOSE were UNDFIL.
  - **Names.** WRITE `SYS$OUTPUT:` (with a colon) was UNDFIL; a logical
    name for SYS$OUTPUT works. WRITE SYS$INPUT in a procedure is
    RMS$_FAC. WRITE SYS$ERROR and SYS$COMMAND go to the terminal, even
    under /OUTPUT (not to the log). OPEN/WRITE/APPEND is CLI$_CONFLICT
    `\WRITE\`; a bad /SHARE keyword CLI$_IVKEYW; missing parameters
    INSFPRM; READ's bad symbol IVSYMB; WRITE with no data INSFPRM; a
    trailing comma or two items with no comma EXPSYN.
  - **Long values.** Without /SYMBOL, a WRITE item longer than 255
    characters is CLI$_TKNOVF, the segment line cut to 255 characters
    (no closing backslash); WRITE/SYMBOL and READ handle 600.
  - **Data lines** after OPEN, READ, and CLOSE are read as commands.
  - **The terminal.** READ's prompt is "Data:" and a tab (the manual
    says "DATA:"); Ctrl/Z is RMS$_EOF, shown without a label. INQUIRE's
    prompt is its string or the symbol's name and ": "; the reply is
    substituted, then uppercased and compressed outside quotes; Ctrl/Z
    gives "" and %X00000001; with procedure verification on, the
    substituted reply is shown on the procedure's output (in the /OUTPUT
    log, not the terminal), and nothing at Ctrl/Z. INQUIRE's prompt goes
    to the terminal under /OUTPUT.
- **Still chosen without VMS**:
  - (Settled by round 6, "[Phase 51] Round 6 of the probe".) The fixed
    control written is 01 8D (a line feed before, a carriage return
    after), as VMS's DUMP/BLOCK showed. TYPE shows such a record of a
    print file as a line.
  - (Settled by round 6.) SHOW LOGICAL indents every name it looks up
    three blanks (`   "OUT" ...`), not only a process-permanent file's;
    govax now does. `no_alias`'s place among a name's attributes is
    unconfirmed. *(Resolved in Phase 174, in part: before a table's
    `table`, `[kernel,no_alias,table]` for a job table, as VMS 7.1's
    SHOW LOGICAL/FULL showed in `testdata/run174`'s L05; its place
    beside `confine` is still unconfirmed.)*
  - A host file's logical name is equated to its path.
  - DEASSIGN's %X00000001 is taken as $DELLNM's SS$_NORMAL (it could be
    DEASSIGN leaving the OPEN's); DEFINE's status is unchanged. (Phase
    71: VMS 7.1's DEFINE of a new name left %X00000001, and govax's now
    does.)
  - READ SYS$INPUT's success status is CLI$_NORMAL, as a file's is.
  - A colon after an OPEN's logical name in READ, WRITE, and CLOSE is
    accepted (the manual's `logical-name[:]`); only the
    process-permanent names were seen refusing it.
  - TYPE shares a file as every operation (SHR GET, PUT, UPD, DEL).
  - CLOSE of SYS$INPUT and the other process-permanent names is UNDFIL.
  - A missing parameter at the terminal is INSFPRM; DCL would prompt.
  - READ's 2048-byte limit (RMS$_RTB, the record cut) and /TIME_OUT
    *(Resolved in Phase 189 for /TIME_OUT: held to VMS 7.1 by
    `testdata/read189`)*,
    WRITE's 1024-byte buffer, record locks, indexed files, OPEN of a
    mailbox or terminal (NL: works), and an image's access to a file
    DCL has open are not done or not checked. (Phase 71 did the last:
    an image's `$OPEN` of OPEN's name reaches DCL's file, VMS 7.1's
    part F.)
- **Fixed in passing**: TYPE (and COPY to the host, which share
  `rms.writeRecords`) treated every VFC file as a print file, expanding
  its fixed control as carriage control; the RMS manual makes it carriage
  control only with RAT=PRN, so a VFC file with RAT=CR is now a line per
  record. govax's TYPE read a file other openers kept readers out of;
  it is now one of the file's RMS openers (RMS$_FLK). The console's
  terminal reads (`readReply`, INQUIRE's and READ's) took a Ctrl/Z as a
  character, not the end of the input.
- **Status**: VMS's answers followed; the choices above unconfirmed.

### [Phase 50] STOP and Ctrl/Y: rules from the manuals, and choices without a probe

- **Where**: `internal/console/dclcontroly.go` (STOP, Ctrl/Y's actions,
  the Ctrl/Y level, SET [NO]CONTROL), `procedure.go` (`procedureLine`,
  `runLevel`, `finishProcedure`), `execute.go` (`ReportStop`),
  `internal/cpu/engine.go` (`ClearAttention`), `cmd/govax/attention.go`.
- **What**: from the User's Manual (13.7.1, 13.8.1's table, 13.11 to
  13.13 and Figures 13-2 and 13-3) and the DCL Dictionary (STOP,
  CONTINUE, EXIT, SET CONTROL):
  - STOP in a procedure (or at the Ctrl/Y level) ends every command
    level, without the outer levels' ON actions.
  - Ctrl/Y with an ON CONTROL_Y: an image is forced to exit, a DCL
    command completes, and the command runs at that level; it stays in
    effect.
  - Ctrl/Y without one, below level 1: the procedure exits to the level
    above, which goes on (even if it has an ON CONTROL_Y, Figure 13-3).
  - Ctrl/Y without one, at level 1: the Ctrl/Y level. Commands run in
    the procedure's context; CONTINUE resumes (the image too); EXIT and
    STOP end the procedure; a command that runs an image ends it and
    then runs at level 0.
  - SET NOCONTROL=Y: Ctrl/Y echoes *Interrupt* and does nothing; Ctrl/C
    does nothing unless an AST takes it; the current level's ON
    CONTROL_Y is cancelled.
- **Chosen without VMS** (round 5 of testdata/dcl50 asks):
  - A procedure STOP ended has SS$_ABORT with bit 28 (%X1000002C); one
    Ctrl/Y ended (below level 1) has SS$_CONTROLY (%X00000611).
  - EXIT at the Ctrl/Y level ends the procedure with its status, as an
    EXIT in it would; Ctrl/Z there (or the end of the input) is EXIT.
  - At the Ctrl/Y level, F$ENVIRONMENT("DEPTH") is the procedure's level
    (1), symbols are the procedure's, and IF blocks are the terminal's.
  - Which commands count as images there is `dclOwnCommands`'s rule (so
    govax's own PRINT counts as one); @ counts as one too.
  - Ctrl/C in a procedure, where no AST takes it, acts as Ctrl/Y (VMS
    does this for an image with no Ctrl/C AST); at the terminal, both
    keys keep govax's meanings (Ctrl/C interrupts, Ctrl/Y ends govax),
    not VMS's (interrupt, with CONTINUE). *(Ctrl/Y resolved in Phase
    149: it interrupts with the image paused, for CONTINUE, DEBUG, EXIT,
    or STOP.)*
  - Ctrl/Y typed at the Ctrl/Y level prompts again.
  - Exit handlers: govax's image rundown runs none, so EXIT and STOP at
    the Ctrl/Y level run down an interrupted image alike. *(Resolved in
    Phase 210 for a session and a subprocess. EXIT lets the image exit,
    and its exit handlers are called with SS$_CLIFRCEXT. STOP calls none.
    Both match VMS 7.1 (cases Y3 and Y4 of `testdata/mode210`). Process 1
    of a single-user govax still runs its image down with none called.)*
  - (Done in Phase 51, "[Phase 51] STOP/IMAGE and STOP/[NO]EXIT".)
    STOP/IMAGE and STOP/[NO]EXIT were not done.
- **Status**: the manual's rules followed; the choices above unconfirmed.

### [Phase 50] The subprocess's DCL: choices without a probe

- **Where**: `internal/console/subcli.go`, `logical.go` (SHOW LOGICAL's
  status), `procedure.go` (`Console.Exit` at level 0).
- **What**: a subprocess runs the console's DCL (docs/planning/PHASE-50, "The
  subprocess's DCL"). Chosen without VMS:
  - The commands refused in a subprocess (`processOneCommands`) are
    govax's machine commands. (SPAWN was refused too until Phase 51's
    subtask 2; a subprocess now SPAWNs its own, as VMS allows.)
  - A job that isn't interactive (LOGINOUT with a file or mailbox
    input) has SET VERIFY on from its start, so a procedure it runs
    shows its lines (VMS's batch default; probe 4 showed only the
    job's own lines).
  - Ctrl/Y in a subprocess's procedure wasn't delivered (the Ctrl/Y
    handling was process 1's) until Phase 51's subtask 3 ("[Phase 51]
    Ctrl/Y in a subprocess").
  - A subprocess's procedures run, like its images, only while the
    machine runs (since subtask 21, that includes process 1's lending
    the CPU between its DCL commands, during WAIT, and at the prompt).
  - SHOW LOGICAL's status in process 1 is now SS$_NORMAL (or
    SHOW$_NOTRAN) with bit 28, as VMS gave in a subprocess (probes 4 and
    5); it was CLI$_NORMAL.
- **Status**: unconfirmed. SPAWN in a subprocess is done (Phase 51,
  subtask 2: it calls LIB$SPAWN's Go and waits in the scheduler; its
  messages and status are process 1's SPAWN's, unconfirmed for a
  subprocess); Ctrl/Y in a subprocess's procedures is done too (Phase
  51, subtask 3).

### [Phase 50] Round 5 of the probe: STOP, Ctrl/Y, flow, lexicals, subprocesses

- **Where**: `internal/console/dclcontroly.go`, `dclif.go`,
  `dcllabel.go`, `dclcall.go`, `dclstatus.go`, `dclexpr.go`,
  `dclsubst.go`, `dcllexstring.go`, `dcllextime.go`, `dcllexfile.go`,
  `dcllexprocess.go`, `spawncmd.go`, `subcli.go`, `dclwait.go`;
  `internal/rms/lexical.go`, `internal/corevms/lexical.go`,
  `internal/vmsdef/messages.go`.
- **What**: testdata/dcl50's round 5 (`probe50t.com`, replayed by
  `TestProbe50TOracle`; the interactive `probe50y.com`) answered most of
  what "[Phase 50] Statuses and ON", "Labels, IF blocks, GOSUB, and
  CALL", "Lexical functions", "STOP and Ctrl/Y", and "The subprocess's
  DCL" chose; govax now does what VMS 7.3 did (the README's "What VMS
  answered in round 5" lists each answer). Those entries' choices are
  confirmed or replaced as follows:
  - Confirmed: EXIT's bit 28 after a success; `$STATUS` at an ON ERROR
    THEN GOTO label; ON's command substituted when ON is read; ON
    turning SET NOON off; SKPDAT taking ON WARNING's action; a forward
    search recording the labels it passes; THEN, ELSE, ENDIF, GOSUB,
    and labels leaving `$STATUS`; ENDI and ENDS; full keyword spellings;
    F$ELEMENT past the end; F$LOCATE of ""; F$TYPE's integers; F$CVTIME's
    absolute DATE with no leading blank and its combinations; ON
    CONTROL_Y staying in effect; SET NOCONTROL=Y cancelling it; Ctrl/C as
    Ctrl/Y; CONTINUE resuming an image; F$ENVIRONMENT's DEPTH at the
    Ctrl/Y level.
  - Replaced: STOP's status (now `$STATUS` unchanged, not SS$_ABORT);
    Ctrl/Y below level 1 (now the prompt unless some level has an ON
    CONTROL_Y, and then the levels inside it end with `$STATUS` marked as
    shown, not SS$_CONTROLY); EXIT at the Ctrl/Y level (every level
    ends); `IF 1 THEN` alone (nothing, not INSFPRM); the command after a
    block's IF (passed over, not NOTHEN); INVIFNEST and INVCALL (errors);
    RETURN's status (%X10000001, and a failure's message); a missing
    GOSUB or CALL target (USGOTO's status; CALL's procedure ends); GOTO,
    RETURN, and CALL at the terminal; F$EXTRACT's and F$ELEMENT's range
    rules; F$TYPE of a non-name (ARGREQ); JOBTYPE (an integer); ACNT;
    F$SEARCH without wildcards; F$CVTIME's OFYEAR fields (gone);
    DIRECTORY's and TYPE's success statuses; a subprocess's verification;
    SPAWN's status.
- **Still chosen without VMS**: WAIT's status when it runs to its end
  (left alone, as when Ctrl/Y interrupts it); RETURN at the terminal
  (BADRET's status, marked as shown); ELSE before a block's THEN
  (INVIFNEST, closing the block); a CALL of a plain label (as a missing
  target); a delta's hundredths written with the digits given (one case
  seen); F$FAO given the wrong kind of value (govax converts it; VMS
  wrote garbage); SPAWN not repeating a status of govax's own, which has
  no message in the message file. (A subprocess's WAIT no longer blocks
  the machine: Phase 50's subtask 21 made it wait in the scheduler.)
- **Status**: VMS's answers followed; the choices above unconfirmed.
  Round 6 of the probe answered WAIT's status, RETURN at the terminal,
  ELSE before THEN, a CALL of a plain label, and a delta's hundredths
  ("[Phase 51] Round 6 of the probe").

### [Phase 51] Round 6 of the probe: WAIT, flow, SHOW LOGICAL, deltas

- **Where**: `internal/console/dclif.go` (ELSE before THEN, the 16th
  block), `dclcall.go` (GOSUB's depth, CALL of a plain label, RETURN at
  the terminal), `dispatch.go` (a digit starts a verb), `dclwait.go`
  (IVDTIME's segment), `dcllextime.go` (`deltaAsTyped`), `logical.go`
  (SHOW LOGICAL's layout).
- **What**: testdata/dcl50's round 6 (`probe50a.com` with /OUTPUT,
  replayed by `TestProbe50AOracle`; the lines typed at the terminal,
  `TestProbe50ATerminal`) asked what round 5 left open and a few older
  choices. govax now does what VMS 7.3 did (the README's "What VMS
  answered in round 6"):
  - Confirmed: WAIT leaves `$STATUS` alone; `/OUTPUT`'s default type
    .LIS, `/O=`, and blanks around its `=`; OPEN/WRITE's fixed control
    01 8D; `.X` and `(X)` are NOCOMD; SUBROUTINE, ENDSUBROUTINE, and
    ELSE at the terminal are INVCALL and INVIFNEST.
  - Replaced: an ELSE before a block's THEN (passed over, then the THEN
    is INVIFNEST and closes the block; it was INVIFNEST at the ELSE); a
    false IF's lines before its THEN aren't shown with verification;
    CALL of a plain label (runs from the label at a new level, then
    INVCALL; it was USCALL); GOSUB's depth (15, not 16); the 16th block
    IF (accepted, its THEN refused; the IF was refused); RETURN at the
    terminal (silent, `$STATUS` marked as shown, or set to its status;
    it was BADRET); SHOW LOGICAL's indentation (three blanks for a name
    looked up, `1  ` for an iterated level), its tab before a search
    list's further values, and no blank line after an empty table's
    header; F$CVTIME's delta fields written as typed; a digit starting
    a verb (IVVERB, not NOCOMD); WAIT's IVDTIME segment (`0  ` before
    the time; the author saw `\0  BOB\` for WAIT BOB too, a known quirk
    of WAIT's message).
- **Still chosen without VMS**: what ends a plain label's CALL level
  when no EXIT does (the end of the file); an even RETURN status's
  message at the terminal (shown, as in a procedure); whether lines
  before a false IF's THEN, other than ELSE, are hidden (one case, with
  an ELSE among them); the CALL level's symbol scope for a plain label
  (a new level's, as for a SUBROUTINE). VMS wrote a NUL byte after WAIT
  NOTATIME's segment, which govax doesn't write. VMS dropped the blank
  in one verified comment (`@'s /OUTPUT` shown as `@'s/OUTPUT`), which
  govax doesn't do (unexplained; the oracle allows it).
- **Status**: VMS's answers followed; the choices above unconfirmed.

### [Phase 51] Ctrl/Y in a subprocess: choices without a probe

- **Where**: `internal/dclshell/dclcontroly.go` (`attachedCLI`,
  `subprocessAttention`, `imageInterrupted`), `subcli.go` (the CLI's
  Ctrl/Y AST), `dclwait.go`, `dclfile.go` (`readTerminal`);
  `internal/corevms/spawn.go` (`Attached`), `ast.go` (`QueueCLIAST`),
  `input.go` (`ReadCommandLine`); `internal/cpu/xfc.go` (a shim may end
  the image).
- **What**: the terminal's Ctrl/Y and Ctrl/C go to the process it is
  attached to: process 1, or the subprocess a SPAWN (or a program's
  LIB$SPAWN) without /NOWAIT waits for, down a chain of SPAWNs, as the
  DCL Dictionary's SPAWN and ATTACH describe. That subprocess's DCL
  follows Phase 50's rules in its procedures (ON CONTROL_Y, the
  unwinding to an outer level's handler, the Ctrl/Y level, CONTINUE,
  STOP, WAIT interrupted). Chosen without VMS:
  - An image a subprocess runs is interrupted by a user-mode AST of
    DCL's that calls the CLI's shim (on VMS, DCL's Ctrl/Y AST is
    supervisor mode); the image is paused beneath it, so it can't be
    interrupted while it runs with user-mode ASTs disabled or in an
    inner mode for good. A second key while that AST hasn't been taken
    stops the machine, as a key no DCL takes does (at process 1's level
    0, Ctrl/Y then ends govax). *(Since Phase 149 that returns to process
    1's prompt; govax doesn't end.)*
  - An image the Ctrl/Y ends (ON CONTROL_Y, EXIT, STOP, a command that
    runs an image at the Ctrl/Y level) is run down with no exit handlers
    called, as process 1's abandoned images are. *(Resolved in Phase 210.
    Only STOP ends the image with no exit handler called. Each of the
    others lets the image exit, and its exit handlers are called with
    SS$_CLIFRCEXT.)*
  - Outside a procedure, a subprocess's Ctrl/Y or Ctrl/C ends the image
    it runs, the command's status SS$_CONTROLY, and its DCL goes on with
    its next command (a SPAWN of one command logs out). VMS's DCL would
    show its prompt with the image paused, for CONTINUE. Neither key
    ends govax from a subprocess. *(Resolved in Phase 149: the image is
    paused and its DCL prompts, for CONTINUE, DEBUG, EXIT, or STOP.)*
  - A subprocess made with /NOWAIT shares the terminal but isn't
    attached: the keys don't reach it (VMS's Ctrl/Y "interrupts all
    such subprocesses").
  - SET [NO]CONTROL is one setting for every process's DCL.
  - A subprocess's DCL reads the terminal (INQUIRE, READ SYS$COMMAND,
    the Ctrl/Y level) as it reads its commands, waiting in the
    scheduler while no line has come; it was a host read that held the
    machine. During a procedure line, that read is SYS$COMMAND, not the
    procedure's data lines.
  - No ATTACH: the terminal moves only with SPAWN and the subprocess's
    end.
    *(Resolved in Phase 57, subtask 9: ATTACH gives the terminal to another
    process of the job (`dclshell/attachcmd.go`, `corevms/attach.go`).)*
- **Status**: unconfirmed.

### [Phase 51] STOP/IMAGE and STOP/[NO]EXIT: choices without a probe

- **Where**: `internal/dclshell/dclcontroly.go` (`stopCommand`,
  `StopImage`, `stopProcess`), `subcli.go` (`stopAfterImage`),
  `internal/corevms/process.go` (`ForceExit`).
- **What**: from the DCL Dictionary (STOP). STOP/IMAGE calls $FORCEX's
  code. Chosen without VMS:
  - The forced exit's status is SS$_FORCEDEXIT (the Dictionary doesn't
    say what DCL passes $FORCEX); the subprocess's RUN shows its
    message, as for any image failing.
  - STOP/IMAGE of a subprocess at its DCL, running no image, does
    nothing; of process 1 by name, it runs down an image Ctrl/C or
    Ctrl/Y left stopped, as STOP alone does.
  - govax calls exit handlers only in the mode that calls $EXIT, and
    images have them only in user mode, so /EXIT=KERNEL_MODE,
    EXECUTIVE_MODE (the default), SUPERVISOR_MODE, and /NOEXIT all
    delete at once, as STOP did before. /EXIT=USER_MODE forces the
    image's exit with SS$_ABORT, and the process is deleted once it has
    exited (a subprocess's DCL logs out, its procedures ended, final
    status SS$_ABORT); STOP returns before then. /EXIT's mode may be
    abbreviated to a letter.
- **Status**: unconfirmed.


## Commands and utilities

### [Phase 117] DELETE's and DUMP's success status

- **Where**: DCL's DELETE and DUMP (`internal/dclcmd`); `testdata/sum117`'s C31, U11D to U14D, and
  the FORMATS section's DUMP/RECORD cases.
- **What**: after a DELETE or DUMP that succeeds, govax's `$STATUS` is DCL's `%X00030001`
  (CLI$_NORMAL); VMS 7.1's is `%X10000001` (SS$_NORMAL with the message inhibited), the status the
  utility image left. `sum117Known` masks it.
- **Status**: open.

### [Phase 137] TYPE of a print file to a batch log

- **Where**: DCL's TYPE (`internal/dclcmd`) writing a file with print (PRN) carriage control to
  a SYS$OUTPUT that is a log file; `testdata/pli137`'s round 1, the FILES, PAYROLL, PAGES, and
  PUTLIST programs, whose procedure TYPEs the print files they wrote.
- **What**: VMS 7.1's TYPE, writing such a file into `@PLI137/OUTPUT=PLI137.LOG`, kept each
  record's carriage control as characters in the log's records: a record whose control ends in
  a bare carriage return runs on, in the log copied to the host, into the next line (the line DCL
  verified after it among them), and the blank lines a page's advance makes come out otherwise.
  govax's TYPE writes each line as a record of its own whatever the output. At a terminal the
  two look alike. The rule VMS follows (which control becomes which characters, and where the
  record breaks fall) wasn't isolated: the procedure wasn't written to ask.
  `pli137VMSDifferences` lists the four programs, and RECID and ONPAGE since round 3
  (RECID.PRN, and ONPAGE.Q's new page, its 4 running into 5).
  *(Resolved in Phase 211, subtask 18b, for TYPE.EXE: `testdata/fil211`'s T02 to T05 are the
  rule. VMS's TYPE gives its output the record format and attributes of the file that it
  types, and writes each record of a print file with the two control bytes that the record
  had. With no `/OUTPUT`, it opens SYS$OUTPUT as a print file and writes the same way, so a
  log, itself a print file, holds each typed record with its own bytes. TYPE.EXE now does
  both (`internal/dclshr/src/type.pli`'s `OPEN_OUTPUT` and `PUT_PRINT`, RMS's
  `printAccessorControl`), and the six programs' sections match VMS's log:
  `TestPLI137Oracle` runs the round with TYPE.EXE, and its list no longer names them.
  `TestFil211Oracle` holds T01 to T05.)*
  - **The TYPE in Go.** `internal/dclcmd`'s TYPE, which runs only where no image can
    (`dclshr`'s doc), still writes each line as a record of its own, with carriage return
    carriage control, whatever it types.
- **Status**: resolved for TYPE.EXE; kept for the TYPE in Go.

### [Phase 155] Library updates among processes

- **Where**: `internal/rms/updatehold.go` (`HoldForUpdate`, `HoldHostFile`, `HoldFree`,
  `ReadShared`), `internal/rms/recordfile.go` (`RewriteRecordFile`), `internal/dclcmd/library.go`
  (`holdLibrary`), `internal/dclcmd/libwait.go`, `internal/lbrrtl/hold.go`,
  `internal/dclshell/dclwait.go` (`CommandWait`), `internal/corevms/spawn.go`
  (`AbortSharedInput`). The phase's decisions are `docs/planning/PHASE-155 - library updates.md`;
  `testdata/lbr155` is VMS 7.1's behavior, replayed by `internal/multitest`'s
  `TestLbr155Oracle`.
- **What**: LIBRARY reads a library whole and writes it back whole, where VMS's LIBRARIAN
  has it open throughout. govax holds the library from reading it to just before writing
  it, with the access LBR$OPEN takes to update it, so that two updaters (LIBRARY, a
  program's LBR$ routines) never lose each other's change. The probe settled the rest:
  LIBRARY and LINK wait two minutes for a held library, then OPENIN over RMS$_FLK with
  VMS's names and `$STATUS`; readers wait for an update hold and share a read hold; a
  Ctrl/Y pauses the wait, which CONTINUE resumes; and the Ctrl/Y aborts `/NOWAIT`
  subprocesses sharing the terminal. *(Resolved in Phase 155, subtask 6.)* What still
  differs from VMS:
  - **The retry.** VMS's LIBRARIAN tries again about once a second: it went on 0.8 to
    0.9 seconds after the holder let go (H01, H07). govax's goes on at once.
  - **MACRO and HELP don't wait** for a library another process holds to update; they
    read it as it was before the update or after it. On VMS they open it with LBRSHR,
    and likely wait as LINK does. Unprobed.
  - **LIBRARY's name for a library held to update** omits its version, for one held to
    read it doesn't (VMS 7.1's H02 and H06). govax tells the two apart by whether the
    library may still be read; an RMS open with no sharing (H07's), which VMS waited out,
    is named without the version too (unconfirmed: H07's wait didn't run out).
  - **LINK names a library by its related file's device as translated** (`DUA1:`), where
    VMS keeps a concealed device's logical name (`SYS$SYSDEVICE:`): `rms.Session.LocateRelated`
    takes the related file's translated device. Not the library's; seen in H05. Open.
  - **SHOW PROCESS/SUBPROCESSES** isn't govax's (IVQUAL); VMS 7.1's lists the job's
    processes (Z99). Open.
    *(Resolved in Phase 174: SHOW PROCESS/SUBPROCESSES lists the job's
    processes, dclshell's `TestRun174Subprocesses`.)*
  - **An aborted subprocess's end**: the Ctrl/Y marks a `/NOWAIT` subprocess sharing the
    terminal for deletion, as STOP does; VMS's subprocess DCL ends it by its own Ctrl/Y
    handling, whose final status wasn't probed. Unconfirmed.
  - **A host library** is held by name, among govax's processes only: an LBR$OPEN to read
    one takes no hold, and nothing outside govax sees the holds. *(Changed in Phase 156,
    subtask 7: the hold is a claim among the host file openers, by the file's identity,
    which a program's HFS$OPEN or EXE$OPEN and the commands' reads see; an LBR$OPEN to
    read still takes none, and nothing outside govax sees them. Open.)*
  - **A new file is still written in steps that yield**, for every command that creates
    one (LIBRARY/CREATE and /DATA's new version among them): a reader of the highest
    version may find it half written. On VMS its creator has it open, and a reader gets
    RMS$_FLK. A rewrite of an existing file (`RewriteRecordFile`) no longer yields.
    *(Resolved in Phase 155, subtasks 9 and 10: a new file is its creator's while it is
    written, `rms/newfile.go`, and the whole-file readers are RMS openers,
    `rms/readhold.go`, refused at once with RMS$_FLK in each command's message, as
    `testdata/shr155` showed; replayed by `TestShr155Oracle`.)*
  - **A file open to write is 0 blocks used on VMS** while its records are in RMS's
    buffer, and a file DCL's OPEN/WRITE makes (a subprocess's log among them) is 1/6
    blocks once closed; govax's are 1/3 throughout (shr155's W1, W2, Z99). Open.
  - **A shared writer's records are written through.** On VMS a writer's record stays in
    its RMS buffer, so a reader sharing the file (TYPE, SEARCH) finds no records, and
    the records of the `/SHARE` writers that STOP ended were lost; govax writes each
    record to the file at once (shr155's W2, W3). Open.
  - **IMGNAME's device**: RUN of an image another process is writing names it with the
    node (`SIMVAX$DUA0:`) on VMS, by its device's name alone on govax (X1). Open.
  - **A refused LIBRARY insert** moved the library's revision date on VMS (Z99's LIBRARY
    /LIST); govax's library is left as it was. Open.
  - **The utilities the probe didn't run**: FORTRAN, PLI, ANALYZE, and CREATE end with
    `$STATUS` RMS$_FLK for a file another process is writing, not a facility's OPENIN
    status as MACRO and LINK do; DIFFERENCES names a refused file with its version,
    found by a search, as VMS's did (likely a `$SEARCH`); a reader that shares nothing
    keeps DELETE and PURGE out as a writer does. Unconfirmed.
- **Status**: open: the items above. The wait, its messages and statuses, readers, and
  Ctrl/Y were settled by the first probe (subtask 6); the readers and writers of whole
  files by the second (subtasks 9 to 11).

### [Phase 159] WHAT, the image of a Go command, and installed images

- **Where**: `internal/dclshell/imagname.go` (`vmsImageOf`, `uninstalledImages`,
  `pseudoImageSpec`), `internal/machine` (`findShareable`, `PrivInstallError`),
  `internal/dclcmd/install.go`, `internal/librtl/nodename.go`, `internal/rms/jobfiles.go`,
  `internal/corevms/jobops.go` (`QueueTime`), `internal/what`. The probe is
  `testdata/what159` (three rounds); its oracles are `internal/dclshell`'s
  `TestWhat159ImageTableOracle` and `TestWhat159PrivilegedImageOracle`, and
  `internal/multitest`'s `TestWhat159ProcessItemsOracle` and `TestWhat159OnVMSOracle`.
- **What**:
  - **JPI$_IMAGNAME has no node name.** VMS 7.1 gave
    `SIMVAX$DUA0:[SYS0.SYSCOMMON.][SYSEXE]SHOW.EXE` and `SIMVAX$DUA0:[W159]W159J.EXE;1`
    (round 1's V.2 and V.5): the node, a `$`, and the device, with no underscore. govax's
    activator, and so the name of a Go command's image, writes `_DUA1:[W159]W159J.EXE;1`
    and `_DUA0:[SYSTEM.][SYSEXE]SHOW.EXE`. The oracles even it out. Phase 66's log says
    govax put the node in front; its test (`corevms`'s `TestImageName`) and the code don't.
    Open.
  - **The image of a command VMS lacks** (ASM, TIME, SET QUANTUM, INITIALIZE/CONTAINER,
    DEFINE/DEVICE, ...) is its verb's name, and FORTRAN's is FORTRAN: VMS 7.1 on the probe's
    VAX has neither compiler. PLI's is PLIG, the author's choice. With no system volume
    the name is `SYS$SYSTEM:name.EXE`, with `;1` as VMS writes it for an image it doesn't
    install. Unconfirmed.
  - **Not probed:** START/QUEUE/MANAGER, STOP/QUEUE/MANAGER (taken to run QUEMAN, as
    START/QUEUE does), SET PASSWORD, and SET PROMPT, each too risky for the author's VAX.
  - **Emulated and built-in shareable images count as installed** for an image installed
    with privileges (LIBRTL, MTHRTL, and PLIGRTL, FTNRTL, and DCLSHR when they come from
    govax rather than SYS$SHARE), where VMS requires each shareable image to be on the known
    file list (PRIVINSTALL, round 2's V.9). Kept, as the review decided: govax's RTLs
    aren't files to install. PLAN.md's candidate phases has the alternative.
  - **INSTALL's IMGTRACED** is decided by the image's first transfer address being
    SYS$IMGSTA, or by LNKDEBUG; which header field VMS tests is unconfirmed.
  - **INSTALL LIST/FULL**: "Current / Maximum shared" is always `1 / 0`, where VMS 7.1
    showed `1 / 1` for an entry that had been used once (`testdata/legacy72`). Lnkbl for a
    shareable image installed without /SHARED, and the global section count of an image
    with sections other than PLIGRTL's and VMSRTL's kinds, are unconfirmed.
  - **LIB$GET_HOSTNAME** gives the host computer's name up to its first `.`, the same for
    flags 0 and 1 (unconfirmed: the parsable form of a bare label).
  - **SHOW QUEUE and SUBMIT**: the short form of a time, in SUBMIT's "holding until"
    message and /RETAIN=UNTIL, has no padded day (unconfirmed); a file submitted through a
    rooted logical name is recorded with the root's brackets
    (`_DUA0:[SYSTEM.][SYSMGR]A.COM;1`), unconfirmed.
  - **WHAT's own text**: `No processes selected` and the heading's wording are govax's,
    WHAT being govax's utility. Its failures are VMS's conditions, with no message file.
  - **govax's WHAT.EXE doesn't run on VMS**, as the Phase 142 entry says of every image that
    calls a CLI$ routine; WHAT is built there from its MACRO.
- **Status**: open: IMAGNAME's node name. The rest are kept or unconfirmed.

### [Phase 116] DIFFERENCES beside VMS 7.1's

- **Where**: `internal/diff`, `internal/dclcmd/differences.go`, `internal/vmsdef/difmessages.go`;
  `docs/planning/PHASE-116 - DIFFERENCES.md`, A.4 and the progress log.
- **What**: every listing, message, and status of `testdata/dif116`'s 859 cases and the terminal
  session is VMS 7.1's on govax, but for N29 (two directory files, whose records are each volume's
  own) and O20 (DIRECTORY/FULL's file IDs and times). What the probe didn't settle, and what govax
  leaves out:
  - **The paging qualifiers** (Decision 1, the author's choice): VMS 7.1 takes `/PAGE` and, with
    `/PAGE=SAVE`, `/SEARCH`, `/EXACT`, `/HIGHLIGHT`, and `/WRAP`; govax's grammar has none of them,
    so each is `%DCL-W-IVQUAL`.
  - **The matching rule is fitted**, not known (Decision 3): `internal/diff`'s `doc.go` says how, and
    it fits all 696 listings `TestProbeListings` holds; a pair of files unlike any the probe made may
    still find a place where VMS's search differs. `/SLP`'s `/MAXIMUM_DIFFERENCES` counting both files'
    records of a section was fitted to one case (L03).
  - **Settled by choice, no case showing**: a file's `/CHANGE_BAR=NUMBER` or `NONUMBER` beside the
    verb's `/[NO]NUMBER` (the file's wins); change bars on identical files (nothing listed); the two
    separated listings counting as one when `/MAXIMUM_DIFFERENCES` stops (only the first form listed);
    `/PARALLEL` with `/MODE` (the other forms in the radixes given only); a dump's longwords a line at
    widths other than 80 and 132, and an octal offset past 0; `/IGNORE=PRETTY`'s place in the echo
    beside TRAILING_SPACES and HEADER, and EXACT with PRETTY (the later in the echo's order wins); a
    form feed alone inside a page header (kept, not counted, as the manual says); CASE folding only
    ASCII's letters, not DEC's multinational ones; the first file's type choosing the default comment
    characters; `/COMMENT_DELIMITER=LEFT` and `RIGHT` as `[` and `]`; at a terminal named by
    `/OUTPUT`, the width with no `/WIDTH` (132) and a name or type given after the device (shown as
    given).
  - **NOWILD's and BADVALUE's condition values** (`%X106C112C`, `%X106C1114`) are reckoned from the
    shared messages' numbers under facility 108: the probe's first round printed no real status for
    them.
  - **Lines wider than the terminal**: `/OUTPUT=TT:` with `/WIDTH=132` at an 80-column terminal writes
    132-column lines, which VMS's terminal wrapped; govax's host terminal shows them as the host's
    window does.
- **Status**: kept; the oracles are `internal/console/dif116_test.go`'s and `internal/diff`'s
  `TestProbeListings`.

### [Phase 117] EDIT/SUM and MACRO/UPDATE beside VMS 7.1's

- **Where**: `internal/sumslp`, `internal/dclcmd/sumslp.go`, `internal/dclcmd/macroupdate.go`,
  `internal/asm/update.go`, `internal/vmsdef/summessages.go`; `docs/planning/PHASE-117 - SUMSLP.md`,
  A.4, A.5, and the progress log.
- **What**: every output, listing, message, and status of `testdata/sum117`'s cases and terminal
  session is VMS 7.1's on govax, but for the cases the oracles list (C23, C28's directory file, C29
  and C30's second reading, M06's and M13's assembly errors). What differs by design, and what the
  probe didn't settle:
  - **EDIT/SLP** is govax's own name for EDIT/SUM (the review's answer 1): on VMS 7.1 it runs
    another utility, BACKTRANS, which isn't installed there.
  - **An update file is read once** (Decision 8). VMS's SUMSLP reads each update file twice, so an
    update typed at the terminal (`/UPDATE=SYS$COMMAND`) is `%SUM-E-READERR` with RMS's RAC there and
    works on govax; `/UPDATE=SYS$INPUT` in a procedure reads its data lines once (C29, C30).
  - **The output and the listing both at the terminal**: VMS's SUMSLP writes each output record
    before its listing line; govax writes the whole output, then the whole listing
    (`TestSum117TerminalOracle` compares them apart).
  - **The SUM messages' numbers** are govax's: `$STATUS` is always an RMS status with the inhibit
    bit, so none ever showed (Decision 6).
  - **Settled by choice, no case showing** (`internal/sumslp`'s `doc.go` has each): the output's
    directory (the input's) and the listing's (the default), every case having run in the input's
    directory; a day before the 10th in the listing's heading shown with a blank; "." after a
    replace is its locator2; a range starting two past the input's end is lost; EDOUTSEQ of a
    dropped or held edit listed when the pass reaches it; PRMEOF unnumbered; a range open at the
    input's second end closes there; with several update files, a range that runs out of input lets
    the other files' inserts and ranges reach the second reading by their numbers, and drops a range
    starting inside it; U03's audit trail (an edit before any trail takes the file's first); an
    input record past 255 bytes inside an open range stops the pass there, the range's text
    unwritten.
  - **MACRO/UPDATE, by choice**: a source none of whose update files opened is assembled with a
    plain listing; a macro expansion under an updated line keeps the full binary field; a SUMSLP
    warning after a file's last line is listed after it; an input record past 255 bytes is READERR
    and the lines before it are assembled. HELP MACRO has `/UPDATE`, which VMS 7.1's HELP lacks
    (H04).
- **Status**: kept; the oracles are `internal/console`'s `sum117*_test.go` and `internal/sumslp`'s
  `probe_test.go`.

### [Phase 116] DIFFERENCES' default comment characters for .F90 files

- **Where**: `internal/diff/ignore.go`'s `defaultDelimiters`.
- **What**: VMS 7.1's DIFFERENCES has no default comment characters for a `.F90` file (its table
  predates Fortran 90), so `/IGNORE=COMMENTS` ignores nothing in one and `/COMMENT_DELIMITER` with no
  value echoes a bare `/COMMENT_DELIMITERS`, as for `.TXT` (testdata/dif116's ID_TXT). govax gives
  `.F90` the free source form's comment character, `!` anywhere; not `.FOR`'s C, D, c, and d in
  column 1, which in free form would cut statements beginning with those letters. By the author's
  direction (Phase 116, subtask 7).
- **Status**: by choice.

### [Phase 111] LBR$OUTPUT_HELP with no SYS$HELP:HELPLIB.HLB

- **Where**: `internal/lbrrtl/help.go`'s `outputHelp`.
- **What**: called with no library (the main library defaulted to SYS$HELP:HELPLIB), and with
  no such file, govax's LBR$OUTPUT_HELP reads the HELPLIB.HLB built into govax, as DCL's HELP
  does (`internal/dclcmd/help.go`), where VMS's would return RMS$_FNF; a VMS system always has
  the file. fcalc's HELP (Phase 111's subtask 12) relies on it when govax runs without a system
  volume. A library named explicitly that can't be opened is RMS$_FNF, as on VMS.
- **Status**: by choice.


## MACRO, the linker, and the librarian

Phase 27 (`planning/PHASE-27 - MACRO32 objects.md`) adds a `MACRO` command that writes VAX object
modules. eVAX had no object output, so there is no C behavior to
preserve. The references are the VAX MACRO manual, the VMS 5.0 Linker
manual's object language chapter, and objects real VAX MACRO V5.4-3
wrote from the fixtures in `testdata/mar/`. All twelve fixtures match
real MACRO record for record (traceback records too, since Phase 29),
and VMS 7.3 accepts govax's objects (`ANALYZE/OBJECT`, `LINK`, `RUN`).
These entries record what govax knowingly leaves out, and the encoding
choices no fixture has confirmed yet.

### [Phase 111] VMS MACRO stores an occasional byte of a long immediate run through the stack

- **Where**: `internal/asm/object.go` (the object's STORE IMMEDIATE runs); `testdata/tir111`,
  `TestTIR111Objects`, `TestF90RObjects`.
- **What**: in three places of fcalc's objects, and in testdata/tir111's TIRA, TIRE, and TIRF,
  VMS 7.1's MACRO ended a run of immediate data, stored one byte of it by `STA_UB n`, `STO_B`,
  and went on with the run, where govax's MACRO stores the run whole. The probe found it needs
  the module's earlier psects, the exact source lines, and the exact offsets, and not the values;
  no rule fits. The bytes stored are the same, so the linked image is.
- **Status**: open; such objects differ from VMS's in that record alone (`tir111Differences`,
  `f90rObjectDifferences`).

### [Phase 27] Smaller MACRO simplifications and extensions

- **Where**: `internal/asm/macrodir.go`, `internal/dclcmd/macro.go`,
  `internal/rms/copy.go`.
- **What**:
  - `.ENABLE TRUNCATION` and `VECTOR` aren't supported: enabling one is
    the warning `VAX_IGNORED`, and assembly goes on.
  - The `MACRO` command has no `A+B` concatenation of several sources
    into one module *(resolved in Phase 86, subtask 1: `dclcmd.MacroList`,
    `A,B` and `A+B`)*, nor VMS's `PROG+LIB/LIBRARY` *(resolved in Phase 113,
    subtask 5: `/LIBRARY` is positional, and with a value govax's list)*; macro
    libraries come from a govax-style `/LIBRARY=(file,...)` (Phase 28). (`/LIST`,
    `/SHOW`, `/CROSS_REFERENCE`, `/DEBUG`, `/ENABLE`, and `/DISABLE`
    came with Phase 29.)
  - Error messages are govax's (`%CLI-E-ASSEMBLING, ... line N:
    VAX-E-...`), not MACRO's *(resolved in Phase 157, subtask 4: each
    line with messages as the listing shows it, MACRO's messages, the
    summary, and the command line, as VMS 7.1's MACRO showed them)*. After an error, assembly goes on to the
    next statement, so a later message can follow from an earlier
    error, as in real MACRO. At the end, only the first undefined
    symbol is reported *(resolved in Phase 113, subtask 5: each is)*.
  - `.INCLUDE` isn't MACRO-32. It's kept as an extension, and resolves
    names across host and ODS-2 files.
  - A local label a block uses but never defines is reported once,
    `UNDEFSYM` on the statement that ends the block (a label, `.PSECT`,
    `.RESTORE_PSECT`, `.ENABLE LOCAL_BLOCK`, or `.END`), several in
    order of name, and that statement is still assembled. Where real
    MACRO lists it (that line, or each line that used the label) is
    unconfirmed: no fixture has one. *(Until 2026-12-16 the statement
    stopped there, so an `.END` left the assembly running and was
    reported missing, the block stayed open, and the label was
    reported again at the end.)* *(Resolved in Phase 211, subtask 13:
    real MACRO reports it on each line that uses the label, once for
    each use (`testdata/mar211`'s fixture G), and so does govax now.
    The object leaves the field to the linker under a name that isn't
    text, and the listing shows the field as if the label's value were
    its number; govax writes both the same way.)*
  - The object's language processor header is `GOVAX MACRO V<build>`,
    and its SRC header is the command line as typed, as real MACRO
    records its own.
  - A host `.OBJ` is kept in ODS-2's on-disk variable-length record
    layout, and COPY always copies `.OBJ` files (and the other types in
    `internal/rms/recordfile.go`'s `hostRecordTypes`) as records. Host
    files have no record attributes, so that's govax's convention, not
    VMS behavior.
- **Status**: open, by design.

### [Phase 28] Macro facility and librarian: what govax leaves out or does differently

- **Where**: `internal/asm` (macros, `maclib.go`, `message.go`),
  `internal/lbr` (`write.go`, `input.go`), `internal/dclcmd` (`macro.go`,
  `library.go`), `internal/bootdata/files/starlet.mar`.
- **What**:
  - (govax's own STARLET.MLB, which this entry listed as small, grew in
    Phase 32 and after: `starlet.mar`'s system service and RMS macros,
    `$FAB` and `$RAB` among them, and `starletdef.mar`'s `$xxxDEF`
    macros. A system macro it still lacks needs VMS's, through
    `SYS$LIBRARY` or the `vax.library` setting.)
  - **A `;` inside `<...>`** in a macro call's arguments still ends the
    statement (preprocessing sees it as a comment), so `<A;B>` is
    `VAX_NOCLOSE`. Whether real MACRO takes the `;` as part of the
    argument isn't confirmed by a fixture. *(Resolved in Phase 211,
    subtask 13: real MACRO takes it as part of the argument
    (`testdata/mar211`'s fixture H), and so did govax by then: the
    object and the listing match VMS's.)*
  - **`.ERROR` and `.WARN` messages** show the comment as written (a
    leading blank, a closing `;`), by analogy with `.PRINT`, whose text
    real MACRO's log confirms. Real MACRO's own `.ERROR`/`.WARN` output
    isn't in a fixture yet; govax's prefix is its own (`GOVAX-E-GENERR,
    Generated ERROR:`). *(Resolved in Phase 211, subtask 13: fixture I
    is real MACRO's output, `%MACRO-E-GENERR, Generated ERROR:` and
    `%MACRO-W-GENWRN, Generated WARNING:`, which govax's messages had
    become. One difference was left, and is fixed: a blank follows the
    expression's value even when no comment does, `Generated WARNING:
    5 `.)*
  - **An overwritten constant in an object** (a field stored twice, as
    `$FAB` stores FNA and FNS) is written as each store left it, from the
    byte's history; a byte a fixup finishes after being stored over is
    written from the image, which holds the later store's value. No
    fixture has that case, and the image links the same either way.
    *(Resolved in Phase 211, subtask 13: fixture J stores a field twice,
    a constant and then a value the linker finishes, and govax's object
    matches VMS's record for record.)*
  - **The console dialect (`ASM`)** defines and calls macros and repeat
    blocks, but searches no macro libraries (the scope's "only if free").
  - **LIBRARY builds the whole library in memory** and writes it once
    every step has succeeded; a changed volume library is rewritten at
    its own version but gets a new file ID and creation date (LIBRARIAN
    updates in place). A new library is allocated only the blocks it
    uses, where LIBRARIAN allocates 100, contiguous best try. No DCX data
    reduction on writing, and no update history records. *(Resolved in
    Phase 90, subtask 11e: an existing library is changed in place through
    an `lbr.Updater`, with LIBRARIAN's history records, `/DATA=REDUCE` and
    `/DATA=EXPAND`, and `/CREATE=BLOCKS` allocations. `/COMPRESS` is still
    out.)*
  - **Index trees are built bottom-up** from the sorted keys, so a
    library is laid out as LIBRARIAN lays out one created in a single
    command (byte for byte on the fixtures). A library LIBRARIAN grew by
    many separate inserts may have its index blocks split differently;
    govax reads either.
- **Status**: open, by design (the console dialect, `/COMPRESS`, and
  the index trees). Phase 211's fixtures settled the `;`, the
  `.ERROR`/`.WARN` messages, and the field stored twice.

### [Phase 32] `$RENAME` with no arguments is an error in real MACRO

- **Where**: `internal/bootdata/files/starlet.mar`'s `$RENAME`, against the
  Phase 32 oracle's `services.mar` (testdata/mar/rms/vax/RMS.LOG).
- **What**: called with no arguments, real MACRO's `$RENAME` emits
  `CALLG (AP),G^SYS$RENAME`, as the manual says a service macro does, and
  then reports `%MACRO-E-UNRECSTMT, Unrecognized statement` at the
  location after it. Its object is otherwise the same as with any other
  service, but its severity is ERROR. govax's `$RENAME` emits the CALLG
  and nothing else, as every other service macro does.
- **Status**: kept, deliberately: the manual documents the call as valid,
  and a program using it gets the same code. `TestOracleObjects` treats the
  services probe's object severity as SUCCESS for this.


## The debugger

### [Phase 42] The debugger's known differences from the VMS 7.3 debugger

- **Where**: `internal/debugger`; checked by `TestDebuggerSessionOracle`
  (`session_oracle_test.go`), whose `expectedDifferences` is the
  authoritative list, each entry with its reason.
- **What**: the commands that still print something other than VMS's log
  (docs/planning/PHASE-42 - debugger package.md, subtask 16): (1) a `WHEN` condition's `.LABEL` is the
  contents at the label, where VMS reads the contents at the address the
  label holds (`condition.go`); (2) at a break on an unhandled exception
  the PC is in the condition dispatcher, not at the fault, so `.PC` and
  `SHOW CALLS` there differ, and STEP from such a break runs the paused
  dispatcher; (3) `CALL` accepts `%VAL` and none of the other argument
  forms (`%REF`, `%DESCR`, and `%ADDR` are Future features), and a routine
  name that no image defines is reported with `%DCL-E-UNDEFSYM`, where VMS
  reports `%DEBUG-E-NOSYMBOL`;
  (4) `EXAMINE` refuses two type qualifiers where VMS takes the last;
  (5) a `%LINE` with no code is an undefined name, not `%DEBUG-E-LINEINFO`;
  (6) a data address past the last label is named by that label, where VMS
  names it by the global constant before it (`GLIMIT+25D`);
  (7) `SHOW CALLS` in a condition handler lacks the "above condition
  handler called" lines; (8) `SET MODE NOLINE` and the other display modes
  are recorded and shown but don't change the output; (9) the `ACCVIO`
  message's text is `PS=` and mask `02` where VMS 7.3's run prints `PSL=`
  and `00` (the text is generated from VMS's definition files) *(resolved in
  Phase 55, subtask 8: `$GETMSG`'s table has VMS 7.1's text, `PSL=`)*;
  (10) SHOW's sizes and image lists (VMS's own tables and images), and
  addresses on VMS's stack and heap, are of course not govax's.
- **Status**: deferred (each is logged in the phase doc and in the test);
  (9) was resolved in Phase 55.

### [Phase 42] Debugger rules chosen without a probe or a manual to settle them

- **Where**: `internal/debugger`, as listed in docs/planning/PHASE-42 - debugger package.md's progress
  log under "Unconfirmed".
- **What**: where neither the *VMS 5.5 Debugger Manual* nor a probe
  session said, govax made a choice and logged it. The ones a later probe
  should check: the order of `SHOW BREAK` beyond one list of addresses and
  the report order of tracepoints that share a PC (each reported moves to
  the end of the list) *(resolved in Phase 113, subtask 13f: SHOW BREAK
  was govax's order; at one PC an address tracepoint comes after the
  classes')*; `/AFTER` and `WHEN` on tracepoints and watchpoints *(resolved:
  a WHEN's datum is its contents, an /AFTER line goes once reached, a
  tracepoint where a watchpoint stops is reported then)*; `CANCEL
  TRACE`/`WATCH` of nothing saying `NOTRACES`/`NOWATCHES` *(resolved: they
  do)*; STEP/RETURN's pending frame (a second one replaces it, GO fires
  it, an unwind or image exit drops it) and STEP/OVER interrupted by a
  break ending *(resolved: a second one in a deeper frame waits beside
  the first, and an interrupted STEP/OVER's end stays set)*; a line step
  ending at a RET in the middle of the caller's line *(resolved: it
  does)*; the instruction text added to exception-break locations only
  under `SET STEP INSTRUCTION` *(resolved: so)*; `EXAMINE` with no
  location continuing from the last one, and an entry mask's next
  location being 2 bytes on *(resolved: so)*; `/OPERANDS=FULL` equal to
  brief, and the layout of operands that name no register or memory
  *(resolved: FULL explains a computed address, and a constant gets a
  line)*; `SHOW SYMBOL` with both `/ADDRESS` and `/TYPE` *(resolved:
  as govax's)* and multi-dimension array bounds; `SHOW SCOPE`'s numbering
  past two levels of one routine *(held to VMS 7.1's logs since Phase 89,
  `testdata/dbg89`)*; `SHOW LANGUAGE`'s `UNKNOWN` *(resolved: the
  session's language stays the main module's)*; `SET SOURCE`/`SHOW SOURCE`
  wording and `%DEBUG-E-NOSUCHMODULE` *(resolved: VMS's layouts,
  `/MODULE`, and NOSUCHMODU)*; a source record over 144 columns
  *(resolved: wrapped as govax did)*; `EXIT` and `QUIT` being alike
  *(resolved: EXIT runs the exit handlers, and in an `@` file either
  ends the file)*. All by `testdata/dbg113`'s round on VMS 7.1.
- **Status**: all resolved but multi-dimension array bounds in `SHOW
  SYMBOL`, which MACRO can't describe, so no probe of MACRO's can ask.

### [Phase 149] The debugger in any process (the multiuser program)

- **Where**: `internal/debugger` (`target.go`, `process_target.go`, `classes.go`, `help.go`);
  `internal/machine/processdebug.go`, `export.go`; `internal/dclshell/dbgprocess.go`,
  `dbginput.go`, `sysdebug.go`, `dclcontroly.go`; `internal/bootdata/dbghelp.go`. The phase's
  decisions are `docs/planning/PHASE-149 - debugger in any process.md`.
- **What**: a process's own debugger follows the VMS debugger's manual and the debugger
  probes' logs (the process oracle, `TestProcessDebuggerSessionOracle`, replays them in a
  session); these rules differ from VMS, or are unconfirmed, or are govax's choices.
  - **SYSDEBUG and DEBUG/SYSTEM** are govax's own: the machine debugger, with the
    `SYSDBG>` prompt and DBG$HELP.HLB's SYSDEBUG module. VMS's DEBUG has no /SYSTEM.
  - **A machine command in DEBUG's session** is `%DEBUG-E-SYNTAX` followed by govax's
    `%DEBUG-I-SYSDEBUG` naming SYSDEBUG (govax's choice).
  - **DEPOSIT to a page the program can't write**, when it is shared (system space, a
    global section) or can't be read, is `%DEBUG-E-NOACCESSW, no write access to address
    !XL`, its text following NOACCESSR's (unconfirmed).
  - **DEPOSIT PSL** in a process's debugger refuses a PSW with any of bits 8 to 15 set:
    `%DEBUG-E-IVALOUTBNDS`, govax's choice of message (unconfirmed).
  - **Recall at a session's DBG>** starts empty with each session (unconfirmed); the
    single-user console's DBG> keeps its history between sessions and runs of govax.
  - **Ctrl/Y during the debugger's GO**, then DEBUG at DCL's prompt, returns to DBG> with the
    image where the key stopped it; VMS's debugger would take the Ctrl/Y itself (govax's
    choice).
  - **$STATUS after Ctrl/Y and EXIT or STOP** at command level 0 is SS$_CONTROLY
    (unconfirmed; VMS's LIB$PAUSE gives SS$_NORMAL in process 1). *(Resolved in Phases
    193 and 210. EXIT leaves `$STATUS` as the previous command left it (cases F01 and
    G01 of `testdata/mnt191`). STOP sets it to SS$_NORMAL (case Y1 of
    `testdata/mode210`).)*
  - **Commands read from a file** (a procedure's data lines, a batch job's file) aren't
    echoed after `DBG> ` in the output (unconfirmed what VMS's log shows). *(Phase 151's
    probe, D01: in a procedure at a terminal VMS V7.1's debugger read the terminal, not
    the data lines, which DCL then skipped with SKPDAT; a session's debugger does so since
    step 6d. A batch job's file, and the single-user console's procedures, which still
    give the machine debugger their data lines, stay unconfirmed. Phase 152, one footing,
    moved the console's terminal onto the driver and left its procedures' debugger as it
    was, since the console suite's debugger tests are built on it: kept, until the
    console's DCL becomes a session (future work).)*
  - **Ctrl/C in a process's debugger** says `%GOVAX-I-ATTENTION, execution interrupted at PC
    = ...`, the machine debugger's message (unconfirmed what VMS's says). *(Resolved in
    Phase 151, step 6d: as VMS V7.1's did in the probe's D02, the terminal echoes no
    Interrupt, and the prompt comes back on the next row with no message (since step 6f
    with no blank row when the program's output ended its row). govax's choice,
    unconfirmed: Ctrl/Y during GO also says nothing, after its Interrupt echo.)*
  - **CALL's "value returned" message** is missing in every session. *(Resolved in Phase
    151, step 6d: `value returned is 0000000C`, R0 in hex, as the probe's D03; the
    single-user console's CALL with no image says it too.)*
  - **Ctrl/Y while a program runs under the debugger** *(found by Phase 211's DCL probe,
    `testdata/dcl211`'s D02 to D04)*. VMS 7.1 shows DCL's prompt, as for any image. There
    STOP ends the image and leaves SS$_NORMAL, and DEBUG goes back to `DBG>`, whose EXIT
    leaves `%X10028009`; process 1 of a single-user govax does both, as it does Ctrl/C and
    EXIT (D01). Two things differ. EXIT at that prompt went back to VMS's debugger, which
    said `%DEBUG-I-EXITSTATUS, is '%SYSTEM-W-CLIFRCEXT, CLI forced exit'` and prompted
    again; govax ends the image and the debugger's session (D02, listed in
    `TestDcl211Oracle`). And in a session of a multiuser govax, Ctrl/Y during GO goes
    straight to `DBG>` with no DCL prompt between. Open: both are PLAN.md's candidate, a
    debugger round.
- **Status**: open. Kept: SYSDEBUG and govax's debugger messages, govax's own; Ctrl/Y under
  the debugger, above; a batch job's DBG> echo, for a probe, in the Phase 151 entry's list.

### [Phase 73] Tracing through services and run-time library routines

- **Where**: `internal/corevms`'s system service and shim stubs (the P1
  vector entries, `SHIM$LIBRTL_<offset>` stubs), and `corevms/signal.go`'s
  `tracedSignal`; `docs/planning/PHASE-73 - trace trap.md`, Decision 6.
- **What**: a program tracing itself (PSL<T>, SS$_TBIT) gets a trace at
  each instruction govax really runs, which isn't what VMS runs.
  VMS 7.1's run of `testdata/trace73` showed:
  - A system service called by `CALLS`/`CALLG` gives three traces on
    both, but at the vector entry's `+2` and `+6` on VMS (its `CHMK` is
    four bytes) and `+2` and `+4` on govax (an `XFC` of two).
  - A LIBRTL routine is VMS's VAX code, about 15 traces with IV set by
    its entry mask; on govax it's a Go shim behind a three-instruction
    stub (`+2`, `+9`, `+B`).
  - `LIB$SIGNAL` from traced code: VMS traces 54 instructions of its
    code and the user-mode condition search, then ends the image with
    the condition's message and the condition (STS$M_INHIB_MSG) as its
    status, calling no handler. govax ends the image the same way, but
    its traces before are the stub's. LIB$STOP is assumed to do the same
    (unconfirmed).
  - Under the debugger, VMS's own debugger code in P0 is traced after a
    service's `CHMK` (the TRSVC session); govax's debugger has no code in
    the program's address space.
  - A STEP from a break on SS$_TBIT goes into the handler on VMS ("to
    routine TRACER") and clears T in the signal array's PSL; govax's
    steps the dispatcher, as for every condition.
- **Status**: kept, by the author's choice (2026-10-24): govax doesn't
  add, drop, or move traces to imitate VMS's code. `TestTrace73Oracle`
  compares those parts without the records outside the program
  (`trace73Differences`), and the debugger's session oracle lists the
  STEP difference (`reasonStepException`).


## Run-time libraries and compilers

### [Phase 158] LIBRTL's last routines beside VMS 7.1's

- **Where**: `internal/librtl`: `divpk.go`, `cvtftof.go`, `parsencb.go`, `uid.go`,
  `oldentries.go`, `vmmalloc.go`, `logical.go`, `nodename.go`, `decodefault.go`;
  `internal/corevms/uid.go`; `internal/vmsdef/govaxdefs.go`. The oracles are
  `internal/librtl`'s `TestLib158*Oracle` (`testdata/lib158`).
- **What**:
  - **OTS$DIV_PK_SHORT** with a precision-data other than 0 never returns on VMS 7.1 (V.40);
    govax's returns the quotient the manual defines, by OTS$DIV_PK_LONG's rule. Kept: a call
    that never ends is no behavior a program can use.
  - **LIB$GET_LOGICAL** is govax's own LIBRTL entry, past VMS 7.3's last (0xC08), from VSI's
    later manual; VMS 7.x has no such routine. Kept, as the review decided (D.5). A system
    whose SYS$SHARE holds VMS's own LIBRTL.EXE links against that file's symbols, which
    haven't it.
  - **The OTS$CVTxP_R9 JSB routines** (twelve) and three internal `$$` entries stay
    missing-routine stubs: no manual describes them. Open.
  - **$CREATE_UID** makes random UIDs (RFC 4122's version 4), not VMS's time-based ones.
    govax's choice; a program can rely only on each being new.
  - **CVT$FTOF** takes code 6 as IBM short and 7 as IBM long, the other way round from
    `$CVTDEF`'s names, because VMS 7.1's wrote IBM short's 4 bytes for code 6 (C26). Code
    7 is unconfirmed. Its handling of infinities, NaN payloads, inexact denormals, and the
    IBM and CRAY options the probe didn't try is unconfirmed (the phase doc's subtask 9 log).
  - **LIB$PARSE_NCB**: the status when an item doesn't fit (LIB$_STRTRU) and which items
    are then left out are unconfirmed: VMS's was hidden by the probe's access violation.
  - **LIB$DECODE_FAULT**'s action for a bad access code in an instruction definition is
    govax's choice (LIB$_INVARG); VMS 7.1 crashed.
  - **The node name routines** see one node, GOVAX, a DECnet-Plus node with no network.
    Kept.
  - The phase doc's logs (subtasks 2 to 9) list each routine's smaller unconfirmed choices.
- **Status**: open: the OTS$CVTxP_R9 stubs. The rest are kept or unconfirmed.

### [Phase 175] The run-time libraries as images

- **Where**: `internal/rtlimage` (the images, their sources, and build
  procedures); `internal/corevms/rtlkey.go`, `signal.go`;
  `internal/machine/rtlkeys.go`, `shared.go`; `internal/vmsdef/images.go`.
  The phase is `docs/planning/PHASE-175 - RTL images.md`; its probes ran on VMS
  7.1 (`testdata/rtl175`, `testdata/exit175`), and the oracle tests are
  console's `TestRTL175Oracle` and `TestExit175Oracle`, each run against
  govax's build and VMS's images, their differing pieces listed with reasons.
- **What**: LIBRTL, LIBRTL2, MTHRTL, LBRSHR, SECURESHR, SECURESHRP, HFSRTL,
  DECC$SHR, and CMA$TIS_SHR are images in SYS$SHARE with VMS's transfer vectors
  and GSMATCH; these differ from VMS, or are unconfirmed, or are govax's choices.
  - **The images run only on govax.** Most entries are a stub whose XFC
    (`XFC$RTLSHIM`, `XFC$RTLJSB`) hands the call to Go; a VAX reserves XFC to
    customers, so on VMS each would fault. Copied to VMS, the images aren't
    usable there.
  - **Their sizes and sections are govax's own**: a stub is smaller than VMS's
    routine, so each image has fewer pages. LINK records VMS's description of
    each library (pages, sections, ident; `vmsdef.KnownImages`,
    `SharedImageSections`) in the images it links, so an image linked on govax
    matches one linked on VMS (TB175's ISDs, X01). INSTALL LIST/FULL's global
    section count differs for SECURESHRP and DECC$SHR (I01).
  - **One frame where VMS's routine had several.** A condition a Go routine
    raises is in its library, at the stub's XFC, one frame below the caller;
    VMS's LBR$INI_CONTROL calls another of LBRSHR's routines first, so its
    fault is two frames deep, with a second blank traceback row (T07).
  - **Tracing** a call sees four instructions in the library (the vector's
    JMP, the stub's MOVL, XFC, and RET), not VMS's routine's.
  - **At a debugger break on an exception**, govax's debugger takes the break
    in the condition dispatcher, so SHOW CALLS and EXAMINE %PC there differ
    from VMS's (D01–D03).
  - **A frame is named by a library entry** only while its PC is within the
    entry's 8-byte vector slot: unconfirmed beyond D02's rel PC 2.
  - **SYS$EXIT and SYS$DCLEXH** resolve, in DECC$SHR's /NOSYSLIB link, from
    govax LINK's own tables; VMS's LINK would need STARLET.OLB's P1 vector
    module named.
  - **DCL's `$STATUS` after an exit status of -1** is `FFFFFFFF` on govax;
    VMS 7.1's DCL set `%X00038004`, %CLI-F-NOMSG (`testdata/exit175`'s E11).
    The rule for such values is unknown; a probe of more values would show it.
    *(Resolved in Phase 211, subtask 14: `testdata/svc211`'s twenty-two
    values showed the rule. A status with bit 31 set is taken for the
    negative of one of DCL's own message numbers: `$STATUS` is
    `%X00038000` with the status, negated and multiplied by four, set in
    it. Every other value is kept as it is. dclshell's `imageStatus`.
    One value's message was left different: `%X08000004`, which VMS's
    `$GETMSG` gives SS$_NORMAL's name and text, `%NONAME-F-NORMAL`, and
    govax NOMSG. Phase 214's probe showed the rule, and govax follows
    it: a value with bit 15 clear is the system's message of that
    number, and a facility that nothing names is NONAME.)*
  - **exit has no streams to flush.** govax's DECC$SHR has no stdio streams or
    vfork, so DECC$EXIT goes straight to SYS$EXIT after mapping the status.

### [Phase 77] MTHRTL beside VMS 7.1's

`testdata/mth77`'s oracle holds the library to VMS 7.1's. What it can't match is in
`docs/planning/PHASE-77 - MTHRTL.md`'s "What still differs from VMS 7.1". The one a program could
notice: VMS's routines go on after a handler continues from their condition, and may then fault
on the reserved operand (`MTH$CEXP`, `MTH$CLOG`, ...), or store a corrected result (`MTH$HEXP`).
govax's Go routines have ended by then, so the caller gets what the first signal left.

### [Phase 83] A gone statement in an identical frame

- **Where**: `internal/ftnrtl/mar/ftn_statement.mar`'s `PUSH_CONTEXT`; `docs/planning/PHASE-83 - FORTRAN and VMS.md`, subtask 7's log.
- **What**: FTNRTL tells a statement a handler unwound from by its frame's FP and saved PC. If the routine is called again from the same place, its frame is the same, and
  a statement on that unit from something it calls is `FOR$_RECIO_OPE`, unless a statement ran between at or above that frame. VMS's FORRTL goes on (`testdata/for83/vax/for83g-forrtl.txt`, cases 2 and 7;
  `TestFor83GoneOnFTNRTL` holds this as the known difference).
- **Recursion** (Phase 89, subtask 8): a recursive routine that goes down again from where a handler unwound to gives each activation the frame it had, so after
  an unwind this is the usual case, not a coincidence: a statement on the gone statement's unit from deeper than it, before any statement at its depth or above, is
  `FOR$_RECIO_OPE`. One at its depth, or after any statement nearer the main program, is fine. Nothing in the frames tells the activations apart, so nothing is changed;
  `testdata/rtl89/gone89.for` (`TestRTL89SameFrames`) holds the recursive form as the known difference.

### [Phase 113] STR$RECIP with a precision limit of zero, and STR$ROUND to negative places

- **Where**: `internal/librtl/strmath.go`'s `recipDecimal` and `roundDecimal`.
- **What**: VMS 7.1's STR$RECIP never returns when the precision limit's digits are zero (its
  places grow until a power of ten is below the limit), and its STR$ROUND to -1 places writes
  65,535 bytes read from beyond the operand's digits (`testdata/str113`'s run). govax signals
  LIB$_INVARG for the first and gives a zero, as for 0 places, for the second.
- **Status**: by choice.

### [Phase 110] A FORTRAN program's traceback lines through MACRO

- **Where**: `internal/asm/compilerline.go`, `internal/fortran/debug.go`, `internal/machine/traceline.go`.
- **What**: VAX FORTRAN's objects carry their FORTRAN line numbers in their traceback records, so a traceback names
  each frame's FORTRAN line. govax's compiler writes MACRO, whose traceback records have none, so it marks its MACRO
  file with a comment (`; TBT$ FORTRAN: ...`, `dbgtable.TracebackMarker`), and govax's MACRO, seeing it, gives the
  object a line-number table of the FORTRAN lines in its traceback records (by the author's choice, subtask 7c). An
  object made from such a file is not VMS MACRO's for it: VMS's MACRO reads the marker as a comment, and its object's
  traceback shows no lines on VMS (`testdata/ftn86`'s objects, made from files without the marker, are unchanged).
  Under `/DEBUG` the MACRO file's own table, which the debugger needs, is the module's one table, and none of
  FORTRAN lines is written: a traceback (`RUN/NODEBUG` of an image linked `/DEBUG`) maps the MACRO line to its
  FORTRAN line through the MACRO file's comments, as the debugger does, and shows none if the file can't be read; an
  object assembled `/DEBUG` and linked without it shows none, as before. A line of an INCLUDE file listed with
  `/LIST` is numbered as its comment is, by its own file's line (unconfirmed what VAX FORTRAN shows).
- **Status**: kept, by design.


## Processes, users, and operators

### [Phase 150] Operators and users (the multiuser program)

- **Where**: `internal/corevms` (`broadcast.go`, `operator.go`, `opcom.go`,
  `opcomreply.go`, `alarm.go`); `internal/dclcmd` (`broadcast.go`, `reply.go`);
  `internal/dclshell` (`dclrequest.go`). The phase's decisions are `docs/planning/PHASE-150 - operators and
  users.md`; its probe is `testdata/opr150`.
- **What**: broadcasts, REPLY, OPCOM, and the commands around them follow the DCL
  Dictionary, VSI's `$BRKTHRU` page, and the probe of VMS 7.1; these rules differ from VMS,
  or are unconfirmed, or are govax's choices.
  - **A disabled broadcast class** (SET BROADCAST=NOMAIL) is counted in `$BRKTHRU`'s fourth
    IOSB word, as a terminal set NOBROADCAST is (unconfirmed: the manual names only
    NOBROADCAST).
  - **BRK$C_ALLTERMS** counts each terminal device with no line (an idle unit) in the fourth
    IOSB word, as VMS 7.1 counted its 32 idle lines (unconfirmed why VMS counts them there);
    BRK$C_DEVICE naming one counts it as sent, as REPLY/TERMINAL to an idle unit was
    "notified".
  - **A terminal stopped by Ctrl/S** gets a broadcast when Ctrl/Q starts it again, however long
    that is: `$BRKTHRU`'s `timout` is checked and has no other effect, and the IOSB's third
    word is always 0. VMS gives up on the terminal after `timout` seconds.
  - **`$BRKTHRU`'s screen flags** (BRK$M_SCREEN, BRK$M_BOTTOM, the erase lines) are ignored:
    every terminal gets the carriage-control form, as one without DEC_CRT does. Broadcast
    mailboxes (BRDCSTMBX) are not supported.
  - **REPLY's refusal without OPER**, `%OPCOM-F-NOOPER`, has the probe's text; its value
    (OPCOM's facility, message 9, fatal) is govax's choice.
  - **REPLY/TERMINAL** naming no device is SS$_NOSUCHDEV, and naming a device that isn't a
    terminal SS$_IVDEVNAM, nothing sent (unconfirmed: VMS's REPLY's messages for either).
    *(Resolved in Phase 151, step 6e, from the probe's O01: no such device is
    `%SYSTEM-F-NOSUCHDEV`, fatal; NLA0:, not a terminal, says nothing, nothing sent.)*
    *(Phase 211, subtask 15, the statuses, which mu151's status lines had lost
    (`testdata/dcl211`'s S03): `$STATUS` is `%X1000090C` after the first, NOSUCHDEV marked as
    shown, and `%X00050001` after NLA0:, a success of OPCOM's facility. govax leaves both now
    (`dclcmd/reply.go`). Unconfirmed: that a REPLY/TERMINAL that reaches a terminal leaves
    `%X00050001` too.)*
    *(Confirmed in Phase 211, subtask 18b: `testdata/dcl211b`'s R11, REPLY/TERMINAL to the
    terminal that it is typed at, with /BELL and without, leaves `%X00050001`, and the
    terminal shows the message and then the notice, as govax's does.)*
  - **REPLY's text with control characters** *(added in Phase 211, subtask 18b, from
    `testdata/tty211`'s R01)*: VMS 7.1 sent a period in place of an escape, a form feed, a
    delete, and the 8-bit CSI; sent a bell, a tab, a line feed, a return, and an 8-bit
    letter as they were; and its message ended before a null. govax's REPLY does the same
    now (`corevms/reply.go`'s `replyShown`), so one user's REPLY can't set another's
    terminal. Two differences are left. A line feed in the text reaches the terminal as CR
    LF here, where VMS sent the line feed alone. And govax's REPLY ends the text at the
    null, where it may be VMS's DCL that does: govax's DCL keeps a null that a symbol
    brings into a command (it made the null a blank before, by an accident of its own
    marks for a continued line). Unconfirmed: the control characters that the probe didn't
    send, a backspace and a vertical tab among them, which are periods here.
  - **REPLY's message over 511 characters** is cut to 511 (unconfirmed what VMS's REPLY
    does).
  - **REPLY from a process with no terminal** names its process, not a terminal, in the
    header, and has no notice (unconfirmed).
  - **REPLY's notice for several terminals** reads "n terminals have been notified on
    NODE." (unconfirmed: the probe saw only "1 terminal has been notified"); /USERNAME with
    several names gives one "User NAME has been notified" line each (unconfirmed).
  - **/URGENT with /SHUTDOWN** gives SHUTDOWN's header and bells (unconfirmed).
  - **REPLY's exclusive qualifiers** (/ALL, /USERNAME, /TERMINAL together) are govax's
    `%DCL-E-BADQUALIFIERCOMBO`, the grammar's usual refusal, where VMS's DCL gives
    `%DCL-W-CONFLICT`.
    *(Resolved in Phase 211, subtask 15: every DISALLOW is `%DCL-W-CONFLICT` with its segment
    (the Phase 148 entry's mark). The probe's C cases also showed pairs that VMS 7.1 doesn't
    refuse, and govax's DISALLOWs for them were taken out of CONSOLE.DCL. DEFINE, ASSIGN, and
    DEASSIGN take several of /PROCESS, /JOB, /GROUP, /SYSTEM, and /TABLE, and of the access
    modes: the last one typed counts (C04 to C08; `dcl.Result.Last`). SHOW SYMBOL takes
    /LOCAL with /GLOBAL (C09). DIRECTORY/BRIEF/FULL is full in either order (C10, C11).
    LIBRARY takes /MACRO with /OBJECT and /INSERT with /REPLACE (C12, C13), SET ENTRY /HOLD
    with /RELEASE (C15), and BACKUP /FULL with /BRIEF (C16). Kept, and confirmed: MOUNT's
    /SYSTEM, /GROUP, and /SHARE (C01 to C03), OPEN's /WRITE with /APPEND (C14), and
    STOP/QUEUE's /NEXT with /RESET (C17). Unconfirmed: which of a pair counts where VMS's
    answer was a failure for another reason (govax: the last one typed, and /FULL over
    /BRIEF in BACKUP); the debugger's grammar, whose DISALLOWs answer CONFLICT too; and
    the DISALLOWs that no case asked about. LIBRARY with no input file prompts `_File:` at
    the terminal, as VMS's did in C12 (`dclcmd/library.go`).)*
    *(Phase 211, subtask 18b, from `testdata/dcl211b`'s Q and K cases, which multitest's
    `TestDcl211bOracle` holds govax to. Which of a pair counts: LIBRARY with /INSERT and
    /REPLACE replaces, in either order, and SET ENTRY with /HOLD and /RELEASE holds the job,
    in either order, held before or not. govax followed the last one typed in both, and does
    as VMS now. BACKUP/LIST with /FULL and /BRIEF is full in either order, and SHOW SYMBOL and
    DELETE/SYMBOL follow the last of /LOCAL and /GLOBAL, as govax had them. CONFLICT names the
    same element in either order: `\WRITE\` for OPEN/APPEND/WRITE, `\NEXT\` for
    STOP/QUEUE/RESET/NEXT, `\RECORDS\` for DUMP's /BLOCKS with /RECORDS, a DISALLOW that
    govax's DUMP has now. What else the K cases showed: DIRECTORY's date qualifiers are refused
    by the image, `%CLI-F-CONFQUAL`, and `$STATUS` is `%X100312E4`, the shared message under
    CLI's number (govax's value, the CLI facility's own CONFQUAL, corrected); DIRECTORY takes
    /COLUMNS with /FULL and with /SECURITY, and lists as it would without it, where the DCL
    Dictionary says they can't go together and govax refused; INITIALIZE/QUEUE/BATCH/DEVICE is
    the queue manager's `%JBC-F-INCQUETYP` and /NOBATCH/NODEVICE is taken (govax has /DEVICE
    now); /GENERIC with /DEFAULT is CONFLICT `\DEFAULT\` and MOUNT's /GROUP with
    /OVERRIDE=IDENTIFICATION `%MOUNT-F-CONFQUAL`, as govax had them; and a qualifier that
    stands for the parameter refuses the parameter with `%DCL-W-MAXPARM` and its name:
    DEALLOCATE/ALL, DELETE/KEY/ALL, DELETE/SYMBOL/ALL, which deletes nothing, and
    ATTACH/IDENTIFICATION (govax answered EXPSYN and CONFLICT for the last two). LIBRARY/INSERT
    of a module that an object library has is `%LIBRAR-W-DUPMODULE`, `%X10868088`, as for a
    help library, where govax wrote a warning of its own. The cases that need a command or a
    qualifier that govax hasn't are [Phase 211]'s entry, "Commands and qualifiers that govax
    hasn't". Still unconfirmed: /MACRO with /OBJECT; the debugger's grammar.)*
  - **OPCOM's messages, REPLY's, and OPCOM's answers to a requester end with a blank row**,
    as VMS 7.1's did: VMS ended the last line with a bare LF, then the broadcast's (or the
    record's) CR LF; govax ends it with CR LF twice, which looks the same. Each broadcast
    starts on a row of its own (a carriage return at the start of a row, a new line
    mid-row), as VMS 7.1's did.
  - **SET TERMINAL sends the terminal nothing**: VMS 7.1's sent ESC > (the keypad's numeric
    mode) after every SET TERMINAL at the VT100 console (the probe's B08 and C06). Open.
    (Phase 151's probe, T04: SET TERMINAL/WIDTH=40 sent `CSI ? 3 l`, 80-column mode, before
    it.) *(Resolved in Phase 178: `CSI ? 3 h` or `CSI ? 3 l` for /WIDTH, then ESC >, at a VT100
    or later; `dclcmd`'s `sendTerminalModes`.)*
  - **A line's end**: VMS's DCL writes a line as LF, the text, CR, so a line's LF goes out
    with whatever follows it; govax ends each line with CR LF. Where what follows starts a
    row of its own, govax shows a blank row VMS doesn't: Ctrl/C's echo after REQUEST's
    OPRNOTIF line (the probe's O10). Open. *(Resolved in Phase 185: a driven line ends a
    record with CR, its LF owed until the next output, `outq.go`'s `lfOwed`, as testdata/opa185's
    LOGOUT showed; O10's blank row is gone. Left: a key's echo takes the owed LF first,
    where VMS 7.1 echoed it on the record's row, tt143's R20.)*
  - **A write held while a line is typed**: a subprocess's WRITE to the terminal its parent
    is typing a line at waits until the line is done, and then until the subprocess runs
    again, after the parent's own output for the line; VMS's write, queued in the terminal
    driver, went out as the read ended, before the parent's (tt143's G01). Open.
  - **"Operator ... has been enabled"** comes before the status message when a terminal that
    was no operator's becomes one, and **"... has been disabled"** alone when it stops being
    one (VMS 7.1's words at boot, the manual's REPLY/DISABLE; unconfirmed for REPLY/ENABLE
    and /DISABLE).
  - **OPCOM's answers to one terminal** (the status message, an illegal request) go to that
    terminal alone, not to the other operators (unconfirmed).
  - **"An illegal operator request was made"** is OPCOM's answer, too, to REPLY/TO, /PENDING,
    /ABORT, /LOG, and /NOLOG without OPER or from a terminal not enabled as an operator, and
    to a request number not outstanding (unconfirmed: the probe saw it for /ENABLE). *(Phase
    151's probe, O03 and O04: it is the answer to REPLY/STATUS at a terminal not enabled; a
    request number not outstanding is "No such request" (resolved in step 6e). The rest stay
    unconfirmed.)*
  - **REPLY/ENABLE with no keyword** without the SECURITY privilege enables every class but
    SECURITY, and **REPLY/DISABLE with no keyword** disables every class, SECURITY too,
    without it (unconfirmed). *(Phase 151's probe, O06: REPLY/DISABLE without SECURITY
    leaves SECURITY enabled, OPCOM answering with the status message (resolved in step 6e);
    /ENABLE's rule, with SECURITY already off, stays unconfirmed.)*
  - **REPLY/STATUS** at a terminal enabled for no class shows the status line alone, and the
    outstanding requests for its classes are shown again in their own messages (unconfirmed:
    VMS's form for them). *(The first resolved in Phase 151, step 6e: VMS answered "An
    illegal operator request was made" (O03). O05 confirmed the requests' repeat.)* An outstanding request is not repeated every five minutes.
  - **REPLY/TO, /PENDING, and /ABORT statuses** in a `$SNDOPR` requester's mailbox are OPCOM
    values of govax's choosing; so is REQUEST's error status after /ABORT, which has no
    message (VMS 7.1's batch job ended there with none shown).
  - **REQUEST's Ctrl/C** echoes Interrupt, where VMS 7.1 echoed Cancel (REQUEST takes Ctrl/C
    with an AST on VMS); a Ctrl/Y does the same as Ctrl/C there. A message typed at
    `REQUEST - Message?` is sent as "Request n, from user ..." and OPRNOTIF shown again
    (unconfirmed). A message over 128 characters is cut.
  - **REQUEST/REPLY with no operator enabled** for its classes is answered at once,
    "%OPCOM-S-OPREPLY," and OPCOM's message "No operator coverage" (the manual's words, in
    VMS 7.1's form; unconfirmed), and REQUEST succeeds. *(Resolved in Phase 151: VMS V7.1
    answered "No operator coverage for request 2", the request numbered as any is;
    testdata/mu151's O07.)*
  - **The operator log** is begun by OPCOM's first message after the system starts, not at
    boot, so a system that sends none makes no new version. Its records are the banner (no
    BEL) and the message's lines. REPLY/LOG and the log's own records name it by govax's full
    file name alone, `SYS$SYSROOT:[SYSMGR]OPERATOR.LOG;3` (VMS:
    `SIMVAX::SYS$SYSROOT:[SYSMGR]OPERATOR.LOG;38`): govax's RMS doesn't parse a node, so the
    author chose a name that can be opened as written (Phase 151, step 6g). A system whose SYS$MANAGER is not
    on a mounted volume has no log, and REPLY/LOG says "Logfile could not be initialized by
    operator ..." (govax's message). *(Partly resolved in Phase 151, step 6g: a new version
    now opens with "Logfile has been initialized by operator" and "Logfile is", and a
    shutdown writes "shutdown was requested by the operator" and "Logfile was closed by
    operator", as the simh VAX's OPERATOR.LOG shows; VMS begins the log at boot, govax still
    at the first message.)*
  - **The listener's security alarms** name their events "Network breakin detection" and
    "Network login failure, break-in evasion", give the client's address as "Remote
    address:", and give "system id: 0" (govax has no SCSSYSTEMID): all govax's choices.
  - **The interactive limit's exemption** lets in an account with OPER among its authorized
    privileges (unconfirmed whether VMS looks at the authorized or the default privileges).
    SET LOGINS/INTERACTIVE's value is read as a decimal number only (DCL's %X and %O forms
    are CLI$_NUMBER).
  - **Permanent terminal characteristics**: IO$_SETCHAR sets the current set with the
    permanent one, from the same buffer, and SET TERMINAL/PERMANENT changes the qualifiers'
    characteristics in each set from its own values (unconfirmed for both). *(The second
    resolved in Phase 151, step 6e: VMS V7.1's SET TERMINAL/PERMANENT/WIDTH=100 made the
    current set a copy of the permanent one, an LA36 100 wide (O09), and govax's does so
    now.)* A login on a unit
    whose permanent set has been changed starts from it, with a VT100's type and display
    characteristics and the line's size laid over it, standing in for SET TERMINAL/INQUIRE
    (govax's choice); a unit never changed starts from a new driven terminal's. SET
    TERMINAL/INQUIRE (added 2026-12-09) lays the same answer over the current set, and the
    single-user console's login makes the inquiry too. VMS's inquiry sends the terminal
    escape sequences and reads its replies; govax's asks the line for its window's size
    (the host's, an SSH client's) and always answers VT100. Qualifiers given with /INQUIRE
    are applied after its answer, and a terminal that can't answer is left unchanged
    without a message (the DCL Dictionary's "no action message or error message"); the
    order, and the characteristics besides the type and size that VMS's inquiry sets, are
    unconfirmed. The console's
    session ending returns it to its permanent set too (unconfirmed). The permanent set lasts
    until govax stops.
  - **SHOW TERMINAL** shows 9600 for every speed (the simh console's 300 is the hardware's), no
    fill, no parity. A driven terminal's characteristics at login are govax's VT100's
    (Hostsync, Eightbit, Edit_mode, and DEC_CRT2 on), until SET TERMINAL/DEVICE_TYPE=VT100
    gives it the VT100's defaults, as the simh console's were; the console's permanent set is
    a VT100 where the simh console's was an LA36.
  - **SET TERMINAL/DEVICE_TYPE** gives a type of the VT100 series (VT100, VT101, VT102, VT105,
    VT125, VT131, VT132) the DCL Dictionary's default characteristics for it, 80 columns and
    24 lines among them, with DEC_CRT on and DEC_CRT2 and Edit_mode off (VMS 7.1's after
    /DEVICE_TYPE=VT100); qualifiers given with it change them. Any other type sets the type
    alone (unconfirmed: the manual lists no other type's defaults). An owner process not
    named for its user is followed by a line `Username: name` (the DCL Dictionary's example;
    its layout unconfirmed). Another user's terminal is the owner's username differing from
    the caller's. The off names Passall, Uppercase, Halfdup, and the on names Insert editing
    and Application keypad are unconfirmed (the manual's example has "Application keypad");
    DEC_CRT5 and Ansi_Color, in VMS's third set, are always off. $STATUS after a refused SHOW
    TERMINAL is the refusal's, where VMS 7.1's string `$STATUS` leaves the probe no reading.
  - **Ctrl/T's MEM=** is the working set's pages, the process's own and global (SHOW SYSTEM's
    Pages; unconfirmed which of VMS's counts it is). Its time is cut to the second, its image
    the file name upper-cased. The line's redisplay of a typed line has no NUL fill after its
    carriage return (VMS 7.1 wrote `\r\0$ `). *(Resolved in Phase 177: the prompt redisplayed
    is the one written, `\r\0$ `.)* Ctrl/T at a multiuser console works as at any
    session's terminal; in single-user govax it does nothing (the host reads the keys).
    *(Resolved in Phase 152: the single-user console is driven, and Ctrl/T works there
    too.)*
    A subprocess's SET NOCONTROL=T stays with the terminal until control returns to its
    parent, whose own setting is then the terminal's (unconfirmed).
  - **The notices**: SUBMIT/NOTIFY's and SPAWN/NOTIFY's are broadcasts of class QUEUE and
    DCL, the shutdown notice of class SHUTDOWN. A notice at a terminal where nothing is being
    typed starts on a row of its own, with a carriage return at the start of a row (VMS 7.1's
    bytes at a prompt; unconfirmed while a program's output is mid-row). LIB$SPAWN ignores
    CLI$M_NOTIFY without CLI$M_NOWAIT (unconfirmed); DCL refuses it, as VMS 7.1 did. The
    shutdown notice keeps its text and form (a line of its own, no bells). In single-user
    govax the notices go to the console as before, SPAWN/NOTIFY's with its bells.
- **Status**: open. Two probes settled what one console could. Kept: the oracle differences
  marked Open above, and the rules that need a second login, in the Phase 151 entry's list.

### [Phase 151] The multiuser close-out

- **Where**: `internal/dclshell/dclfile.go` (OPEN), `internal/dclshell/subcli.go` (a session's
  command loop), `internal/corevms/waits.go` (`wakeWaiters`). The phase's decisions are
  `docs/planning/PHASE-151 - multiuser close-out.md`.
- **What**:
  - **DCL's OPEN of a mailbox** is refused: `OPEN/READ IN MBA5:` is `%SYSTEM-F-DEVNOTMOUNT`,
    since OPEN takes any name but NL: as a file on a volume. VMS's DCL opens a mailbox as a
    record device, so a procedure can read and write one; govax's RMS already does for a
    program (`rms/recdevice.go`). Found by the milestone (subtask 2), whose mailbox
    exchange is two FORTRAN programs instead. Open.
    *(Resolved in Phase 211, subtask 4. OPEN takes a name that leads to a mailbox as a record
    device: READ takes the oldest message and waits at an empty mailbox, an end-of-file message is
    RMS$_EOF, and WRITE finishes when its message has been read, as RMS's `$PUT` does for a program
    (`corevms/mailboxfile.go`, `dclshell`'s `mailboxStream`). Held by multitest's
    `TestDCLMailbox211`, two users' procedures and a refused third, and console's
    `TestDCLOpenMailbox`. Chosen without VMS: a Ctrl/Y during a READ that waits leaves the READ at
    its end of file, and during a WRITE gives up the wait and leaves the message in the mailbox.
    CLOSE of a mailbox that was opened to write sends no end-of-file message, as govax's `$CLOSE`
    sends none. Phase 211's DCL probe asks about CLOSE.)*
    *(Replaced in Phase 211, subtask 15: on VMS 7.1 each CLOSE gave the reader an end of file,
    three for three (`testdata/dcl211`'s M01). A record device that was opened to write now
    sends an end-of-file message when it is closed (`corevms/recdevice.go`), from DCL's CLOSE
    and from a program's `$CLOSE` alike. Unconfirmed: the close doesn't wait for a reader, and
    a full mailbox gets no message.)*
    *(Phase 211, subtask 18b, from `testdata/dcl211b`'s M11 to M13, which multitest's
    `TestDcl211bOracle` holds govax to. Confirmed: CLOSE doesn't wait for a reader, and its
    end-of-file message stays in the mailbox, so a reader that comes later reads an end of
    file first (M11, M12). Confirmed: WRITE waits until its message has been read (M13).
    One difference is kept, on purpose. While VMS 7.1's DCL waits in that WRITE it takes no
    Ctrl/Y: the terminal echoed Interrupt thirteen times and DCL never prompted, and the
    system had to be restarted, the VAX having one login. govax's WRITE gives up its wait at
    a Ctrl/Y and leaves the message in the mailbox. A terminal that can't be got back is no
    behavior that a procedure can use, and a single-user govax has no second process to read
    the mailbox. Still unconfirmed: a Ctrl/Y during a READ that waits, and a full mailbox.)*
  - **Preemption by a completed terminal read** *(fixed in subtask 2)*: a session whose read
    completed between the system loop's bursts became computable, boosted, but ran only when
    the computing process's quantum ended, since nothing asked the engine to reschedule; and
    its DCL then yielded after the command, which counts as a quantum's end, so it went
    behind that process again before its next prompt. A short command took up to two quanta
    of another user's image. Now the wake-up asks the engine to reschedule, as an I/O
    completion's does, and a session's DCL at an interactive terminal's command level 0 goes
    straight to its next read, as VMS's does: the command comes back within a burst.
  - **SET PASSWORD** (`internal/dclshell/setpassword.go`, subtasks 4 and 6a). The probe
    `mu151` settled most of its rules (VMS V7.1): all three passwords are asked for before any
    is checked; a verification that differs is `%SET-I-PWDNOTVER` and asked for again; the
    length is checked before the old password; the refusals are SET's fatal errors ending
    "; password not changed"; Up ends a prompt as Return does; Ctrl/Z leaves quietly; a batch
    job's data lines are its passwords, and with none it does nothing. *(Resolved in subtask
    6a.)* Still govax's choices: where the characters' check (`PWDSYNTAX`) and the "not
    different" check (`PWDNOTDIF`) come, and their messages' text, made like the ones seen;
    `PWDLOCKED`'s severity and text; the minimum 8 for every account, which VMS showed for
    SYSTEM's (govax's accounts don't record a minimum) *(resolved in Phase 153: the account's
    own minimum; PWDNOTDIF's text, without "; password not changed", confirmed there)*; the condition values, since no status
    was seen; no time limit on the reads, where VMS's verification read timed out
    (`%RMS-F-TMO`, after an unmeasured time); a password's blanks dropped, in logins too
    (`uaf.normalPassword`); no password dictionary, history, or expiry *(history and expiry
    resolved in Phase 153; the dictionary is that phase's entry)*; no `/GENERATE`,
    `/SECONDARY`, or `/SYSTEM`. Up and Down end any read that doesn't echo, a `$QIO` one too
    (`ttline`), as SET PASSWORD's did: unconfirmed for a program's read. Open.
    *(Resolved in Phase 211, subtask 18b, from `testdata/tty211`'s P and Y cases, for the
    order, the texts, the statuses, and the time limit. VMS 7.1 checks the new password
    before the old one: its length, then its characters, then whether it is easy to guess
    or in the dictionary; a wrong old password is reported only when the new one passes
    those. `PWDSYNTAX`'s text is "illegal password syntax" alone. The statuses have the
    bit that keeps a message from being shown twice: `%X10778114` (INVPWDLEN),
    `%X107780EC` (PWDSYNTAX), `%X10000E7C` (PWDWEAK), `%X10000E6C` (PWDINDIC). Each
    prompt waits 30 seconds, and then the command ends with `%RMS-F-TMO, timeout period
    expired`, `%X100181B4`. Ctrl/Y or Ctrl/C at a prompt leaves `$STATUS` as it was.
    govax does all of this now (`dclshell/setpassword.go`, `uaf/newpassword.go`).
    Unconfirmed still: PWDNOTVAL's, PWDNOTDIF's, and PWDLOCKED's statuses, which are
    made as the others are; and where the history's check comes, since every password
    that the probe tried against the history began with the username and was PWDWEAK
    first.)*
    *(Resolved in Phase 211, the third sitting, from `testdata/pwd211`, whose account's
    passwords don't begin with its username. A wrong old password with a good new one is
    `%SET-F-PWDNOTVAL`, `%X107780D4`. A new password that is the present one is
    `%SET-F-PWDNOTDIF`, `%X1077810C`. Both checks, and the history's
    (`%SYSTEM-F-PWDINHIS`, `%X10000E74`), come after the old password's: a wrong old
    password with the present password or one from the history as the new one is
    PWDNOTVAL. A password that AUTHORIZE set is not in the history. A change leaves
    `$STATUS` `%X10000001`, a success with the bit that says there is no message to show.
    govax does each now, held by `TestPwd211Oracle`. Unconfirmed still: PWDLOCKED's
    status.)*
  - **The probe's oracle** (`internal/multitest/mu151oracle_test.go`, step 6f) replays
    `mu151` at a multiuser console. What it holds govax to, govax's own choices beside:
    - **The debugger's terminal modes**: VMS's debugger put a VT100's keypad in application
      mode (ESC =) and made the line drawing set G1 (ESC ) 0) at its start, and put the
      keypad back (ESC >) at its EXIT (D01-D03). govax's debugger has no keypad commands
      and sends neither. Open.
    - **DIRECTORY/FULL on a narrow terminal**: at 40 columns VMS's laid its lines out for
      the width (Size and Owner on rows of their own, File attributes' items one to a row,
      V03); govax's lays them out for 80 columns whatever the width. Open.
    - **An expression's checks**: `W "...W "t04 after"` (a quoted string, a word, and an
      unterminated quote) was `%DCL-W-UNDSYM \AFTER\` on VMS, which looked the symbol up
      before it found the syntax wrong; govax's is EXPSYN. Which comes first in VMS's
      expressions in general is unconfirmed (Phase 50's file I/O entry: two items with no comma
      are EXPSYN). Open.
      *(Resolved in Phase 211, subtask 15, from `testdata/dcl211`'s E01, thirty-four
      expressions. DCL reads the operand that follows before it finds that the operator
      between them is missing, so a symbol there that isn't defined is the fault, UNDSYM:
      `"A" UNDEF1`, `1 UNDEF1`, and `DEFINED1 UNDEF1`. With nothing undefined the fault is
      EXPSYN: `"A" "B"`, `1 2`. Otherwise the first fault from the left is reported, as govax
      did. govax's expression reader does the same now (`noOperator`), and T04's line comes
      off `TestMu151Oracle`'s differences.)*
    - **REQUEST's number** *(fixed in step 6f)*: a request no operator covered still took
      a number on VMS, "No operator coverage for request 2" (O07); govax's took none.
    - **A $QIO write to another terminal** *(fixed in step 6f)*: TTIDLE's write to the idle
      TTA1: left the process's own line marked open, so its next line began with a blank
      row (T01).
    - The rest that differs is the run's: the simh console's permanent characteristics
      (an LA36's), the VAX's disk names with the node's (`SIMVAX$DUA1:`, a VAXcluster
      member's form), a batch job VMS had forgotten before SYNCHRONIZE looked, DECdtss's
      OPCOM events, and where the Ctrl/O in TYPE's output came. The test lists each piece
      with its reason.
  - **BACKUP of a file it can't read** (`internal/dclcmd/backupsave.go`, `internal/rms/save.go`;
    found writing the administrator's walkthrough, subtask 9). A save from `[000000...]` on a
    volume whose size isn't a multiple of its cluster stopped at BADBLK.SYS with
    `%BACKUP-E-SEARCHFAIL`, and saved nothing after it: BADBLK.SYS maps the partial last
    cluster, as VMS's INIT made it on a probe's RD54 (3 blocks, 311,200 on the volume), and its
    blocks past the end can't be read. Now any file that a save can't read is
    `%BACKUP-E-READERR, error reading file` with the reason, and the save goes on; a block past
    the device's end is `-SYSTEM-F-IVADDR, invalid media address`. govax's choices, all
    unconfirmed: READERR's severity and condition value; IVADDR as the reason; and whether
    VMS's BACKUP reads BADBLK.SYS's blocks at all, or saves only the reserved files' headers.
    A probe would save `[000000...]` of such a volume on the simh VAX. *(Resolved in Phase
    202: VMS 7.1 saved only the headers of INDEXF.SYS, BITMAP.SYS, BADBLK.SYS, and BADLOG.SYS
    in a file save too, testdata/inc202's F01 and N04; govax does, so BADBLK.SYS isn't read.
    READERR's severity and IVADDR stay unconfirmed, for a file that truly can't be read.)*
  - **For a probe round with several logins.** The author's VAX permits one login, so the
    program's probes (tt143, usr144, vol148, opr150, mu151) ran at one console, with batch
    jobs as a second job. These rules, from the manuals' examples or govax's reading of
    them, need two users logged in at once, and are listed together so that a later round
    on a VMS that allows it can check them all (each phase's entry above has the detail):
    - *Logins* (Phase 144): whether a refused login still notes the last-login time;
      what MAXJOBS and MAXACCTJOBS count; SHOW USERS's order and columns with several
      users; a unit free at once after a logout. (Phase 150) The interactive limit's
      exemption, by authorized or default OPER.
    - *Priorities* (Phase 146): when a session's base priority is set, and whether the
      creation's boost applies. (Phase 151's T10 recorded one login's.)
    - *Break-ins* (Phase 147): LGI_HID_TIM's default; failures for unknown usernames
      counted toward evasion by address.
    - *Terminals* (Phase 141): another's terminal opened or allocated (SS$_DEVALLOC); a
      read waiting at an idle unit when a login takes it. (Phase 150) A subprocess's
      SET NOCONTROL=T; a notice while a program's output is mid-row.
    - *Volumes* (Phase 148): a system or group volume's DISMOUNT by a job without
      SYSNAM or GRPNAM; `/ABORT` of a group or shared volume; a job leaving a shared
      volume with its own files open. (A join of a system or group volume defining no
      DISK$ name was answered at one console by Phase 211's DCL probe.)
    - *The operator* (Phase 150): `$BRKTHRU`'s counts for a disabled class and for idle
      units; REPLY's notice for several terminals, and /USERNAME with several names;
      REPLY from a process with no terminal; OPCOM's answers to one terminal alone;
      "has been enabled" before the status message; REPLY/ENABLE with no keyword
      without SECURITY; the console's permanent set at its session's end.
    - *The debugger* (Phase 149): DBG> commands from a batch job's file in its log.
      (Ctrl/Y during GO, and `$STATUS` after it and EXIT or STOP, were answered at one
      console by Phase 211's DCL probe: the Phase 149 entry's last bullet.)
    - *One console could still settle* (Phase 151): SET PASSWORD's read time limit and
      the order of its syntax and "not different" checks; Ctrl/O's Output on; BACKUP of
      the reserved files. A probe with `$STATUS` shown by `SHOW SYMBOL $STATUS`, not
      `F$FAO("!XL", $STATUS)`, would recover the statuses mu151 lost. (Phase 211's DCL
      probe did, in its S cases: COPY from and to NL:, RENAME of a terminal, REPLY, and
      ALLOCATE and DEALLOCATE twice. govax's agreed except REPLY/TERMINAL's two, which
      are fixed. SET PASSWORD's wait for the terminal probe.)
      *(Phase 211, subtask 18b: the terminal probe, `testdata/tty211`, answered SET
      PASSWORD's and Ctrl/O's: the SET PASSWORD bullet above, and Phase 143's entry.)*
- **Status**: open. The program is done (2026-12-07). Its open items are the ones marked
  Open above and in the program's other entries, and the list for a probe round with
  several logins; the phase doc's "The program's follow-up list" gathers the rest.

### [Phase 174] RUN (Process)

- **Where**: `internal/dclshell/runprocess.go`; `internal/corevms/creprc.go`,
  `quotas.go`, `startup.go`, `login.go`; `internal/machine/run.go` (the
  hibernate-and-recall loop). The phase is `docs/planning/PHASE-174 - RUN
  process.md`; its probe ran on VMS 7.1 (`testdata/run174`), and the oracle tests
  are `dclshell`'s `TestRun174*` (DETINFO's reports, LOGINOUT's logs, TICK's
  calls) and multitest's `TestRUN174Oracle` (the whole log, its differing pieces
  listed with their reasons).
- **What**: RUN (Process), CANCEL, LOGINOUT with and without `/AUTHORIZE`, and the
  scheduling qualifiers follow the probe; these differ from VMS, or are
  unconfirmed, or are govax's choices.
  - **A priority above 31** is `%RUN-F-CREPRC` with `-SYSTEM-F-BADPARAM`, from
    `$CREPRC`, for DCL and a program alike, and no process is made. VMS 7.1
    bug-checked on `RUN/DETACHED/PRIORITY=32` (INVEXCEPTN in RUNDET.EXE,
    `vax/run174-crash.raw`), so there is nothing to copy: govax's choice.
  - **`/DUMP`** sets `PRC$M_IMGDMP`, shown as VMS shows it, and writes no dump:
    VMS writes `image.DMP` in the default directory (P07's `DETINFO.DMP`, 397
    blocks), and govax has no ANALYZE/PROCESS_DUMP to read one with.
  - **JPI$_BYTLM** in a RUN process is the quota as given; VMS's was 384 less
    (LOGINOUT's 512 less), perhaps the byte count charged for the image's own
    channels or buffers. The cause is unknown, so govax doesn't copy the
    number.
    *(Resolved in Phase 212: an open file uses 192 bytes of the limit and DCL uses 128, which explains both numbers: two files, and two files with DCL.)*
  - **FILLM and BYTLM aren't charged for open files**, so a process RUN gives
    PQL_M's minimums (`QLOW`, D28 and T03) opens its report file and writes it;
    VMS's couldn't, and wrote nothing. SHOW PROCESS/QUOTAS shows the whole limit
    of each quota govax doesn't charge (the byte count, timer queue entries,
    open files), where VMS shows what remains (L01's TQ 7 of 8, open files 14 of
    16).
    *(Resolved in Phase 212: each quota is charged, and the counts of a detached LOGINOUT match VMS, 7 of 8 and 14 of 16. QLOW still differs: with FILLM 2, the govax DETINFO has its image file and its report file open and writes the report. The cause of the VMS failure is not known.)*
  - **The login's working set**: VMS 7.1's login gave TESTER PQL_M's working-set
    minimums (WSQUOTA 1024, WSEXTENT 16400, WSDEFAULT 512) where its account had
    less (512, 1024, 256), as `$CREPRC` raises a quota below PQL_M; govax's login
    (`Sysgen.LoginQuotas`) gives the account's values. Seen in the batch job and
    the processes it made (the oracle's T01 pieces). Open: changing it changes
    every login's working set where an account is below the minimums.
    *(Resolved in Phase 211, subtask 7. A login raises an account's working-set
    default, quota, and extent to the minimums, 512, 1024, and 16400
    (`Sysgen.LoginQuotas`, corevms's `TestLoginQuotasMinimums`). The working-set
    lines of the oracle's T01 pieces now agree with VMS's. A configured
    `vax.sysgen.pql_dws*` key still replaces the account's value and is not
    raised: govax has no PQL_M keys, and the key is how a small working set is
    asked for.)*
  - **The current priority**: a new process's JPI$_PRI is its base priority; VMS's
    DETINFO saw one more, from its I/O boost while it ran (7.10 of
    VAX-VMS-INTERNALS.md: govax gives a new process no boost).
  - **`$STATUS` after SHOW PROCESS** in LOGINOUT's procedure is DCL's `%X00030001`;
    VMS's was `%X10000001` (the Phase 26 entry's govax commands that are images on
    VMS). SHOW LOGICAL/JOB of an empty job table shows no `%SHOW-S-NOTRAN`.
  - **SET MESSAGE** isn't there (the Phase 26 entry), so R08.COM's SET
    MESSAGE/NOFACILITY is IVKEYW and RUN's messages are shown whole.
    *(Resolved in Phase 214: R08.COM's messages have the fields that
    the procedure left on, as on VMS. The oracle still lists R10's two
    pieces, whose bytes agree and whose boundary differs.)*
  - **A program's `$CREPRC`** of a detached process still gives it its creator's
    terminal; only RUN's processes have none (Decision 9), until `$CREPRC` gets
    RUN's logical streams.
  - **Unconfirmed**: PARSEFAIL's value (govax gives RUN's message 2,
    `%X00C08014`); a relative `/OUTPUT` with `/AUTHORIZE` opened in the account's
    home (L02); which process SHOW PROCESS/SUBPROCESSES marks `(*)` when it names
    another, and how a subprocess's own subprocesses are indented (the probe's
    jobs had one level); a `$SCHDWK` failure after the process is made.
  - **Found, not fixed**: `COPY SYS$INPUT file` in a command procedure is
    `%DCL-E-AMBIGUOUS` at any level (TYPE SYS$INPUT works); a follow-up.
    *(Resolved in Phase 211, subtask 6. COPY looked SYS$INPUT up as a file. It now
    reads the process's input as CREATE and TYPE do, and makes the file of the
    lines (`dclcmd/copy.go`'s input branch, `rms.Session.CopyFromInput`). APPEND
    SYS$INPUT had the same fault, worse: it appended the default directory's
    files. Both are held by dclcmd's `TestCopySysInput`. Chosen without VMS: /LOG
    names the input `SYS$INPUT:`.)*
- **Status**: open: the items above. `/ON` (every node NOSUCHNODE, as on VMS 7.1
  without a cluster) and CANCEL's messages are VMS's.

### [Phase 153] Password expiration

- **Where**: `internal/uaf` (`expiry.go`, `newpassword.go`), `internal/authorize`,
  `internal/corevms/login.go` and `authorization.go`, `internal/dclshell/loginpassword.go`
  and `setpassword.go`, `cmd/govax/authorization.go`. The phase's decisions are
  `docs/planning/PHASE-153 - password expiration.md`; the probe is `testdata/pwd153`, its
  login cases replayed by `internal/multitest/pwd153oracle_test.go`.
- **What**: password lifetimes, minimums, pre-expired passwords, account expiration, the
  history list, and the flags that bear on them, held to VMS 7.1's run of the probe. What
  differs, by design or unconfirmed:
  - **No password dictionary.** VMS refuses a new password found in its dictionary
    (PWDINDIC) unless the account has DISPWDDIC; govax ships no dictionary and checks
    none. DISPWDDIC is kept and shown, and does nothing. *(Resolved in docs/SECURITY.md's
    Survey 1, finding S1-9: `uaf/dictionary.go`, govax's own list of the passwords
    guessers try first, not VMS's English words; a word with digits, `$`, or `_` after it
    and one character repeated count as found; a password made from the username is
    PWDWEAK. Unconfirmed: what VMS's check matched beyond its words, where it came among
    SET PASSWORD's checks (govax's is last, after those the probe confirmed), and the
    messages' severity, shown fatal as PWDINHIS's is.)*
    *(Phase 211, subtask 18b: VMS 7.1 refused `COMPUTER` as PWDINDIC and three
    passwords that began with the username as PWDWEAK, both fatal, both before it looked
    at the old password (`testdata/tty211`'s P01 to P04), and govax's checks are there
    now (`uaf.CheckPasswordGuess`). A password that begins with the username is PWDWEAK
    here, as those three were. Unconfirmed: a password with the username further in,
    which passes here; which of the two checks is first.)*
    *(Phase 211, the third sitting, `testdata/pwd211`: VMS 7.1 refused a password with
    the username at its start, in its middle, and at its end as PWDWEAK (Q03 to Q05),
    and took one that begins with the username backwards (Q06). govax's rule is the same
    now: a password that has the username in it (`uaf.TooEasy`). VMS took `COMPUTER42`
    and `4COMPUTER` (Q08 and Q09), so its dictionary is searched for the password
    whole. **By design**, govax still refuses a listed word with digits, `$`, or `_`
    after it: its list is short, and those are a guesser's next tries (finding S1-9).
    `TestPwd211Oracle` lists Q08 as differing for that reason. Unconfirmed: which of the
    two checks is first; whether VMS has a shortest username for the PWDWEAK rule; the
    username backwards and nothing more, which govax refuses and no probe's username was
    long enough to try.)*
  - **SYSTEM's record in a new file** has a minimum of 8, no lifetime, and a password
    that isn't pre-expired. VMS 7.1's had a 30-day lifetime and a pre-expired password.
    A courtesy to the person starting a new govax, at whose console SYSTEM logs in with
    no password asked (the author's review, 2026-12-07). By design.
  - **The history list** is kept in each account's record, not in a file of its own
    (`SYS$SYSTEM:VMS$PASSWORD_HISTORY.DATA`, which the security guide names). govax has no
    service that reads either, so no program can tell. Its entries share one salt for each
    account, so that one Argon2id hash checks the list. Past the count limit the oldest entry is
    dropped, where the security guide says VMS then requires generated passwords; a
    change under DISPWDHIS is still recorded. Unconfirmed.
  - **Existing records** (a version 1 file) never expire, with a minimum of 8, where an
    upgraded VMS would apply DEFAULT's lifetime. DEFAULT itself, the template, takes a
    new file's rules (90 days, minimum 6, pre-expired), so accounts added later expire as
    VMS's do. By design (the author's reviews).
  - **At the console**, where govax asks no password, the login still applies the
    forced change and the warnings, as VMS's console does. A one-shot command
    (`govax "command"`) skips them, as it skips the login procedures. govax's choice.
  - **Unconfirmed by the probe**: which refusal wins when an account is both expired and
    PWD_EXPIRED, or both LOCKPWD and DISFORCE_PWD_CHANGE (govax checks LOCKPWD first); Ctrl/Z
    at the forced change's `Verification:`, which starts again at `New password:`;
    the forced change's `PWDSYNTAX` text, capitalized from SET PASSWORD's; the warning's day
    of one digit, padded with a blank as the last login's line is; the warning at exactly
    five days; an empty new password with a minimum of 0, refused (INVPWDLEN);
    `%SYSTEM-F-PWDINHIS`'s status; a value of `SYS$PASSWORD_HISTORY_LIMIT` or `_LIFETIME`
    out of range, taken as undefined; AUTHORIZE's PWDLESSMIN on ADD and COPY; the brief
    report's "Expired" against "Disuser".
  - **Not provided**: generated passwords (`/GENERATE_PASSWORD`, GENPWD), secondary
    passwords (`PWD2_EXPIRED`), `Username: NAME/NEW_PASSWORD`, access times and primary
    days, and `$GETUAI`/`$SETUAI`. The security audit's OPCOM messages at a login failure
    and a password change, which AUDIT$SERVER sent VMS's console in the probe, are not
    sent (govax has no security auditing). *(Phase 192 added SET AUDIT: its LOGFAILURE
    and AUTHORIZATION settings are kept and shown, and still raise nothing.)*
  - **The oracle's own differences** are the run's: the VAX's console was 132 columns
    wide, the replay's session 80 (M01#5).
- **Status**: open.

### [Phase 95] Accounts beside VMS 7.1's

- **Where**: `internal/uaf`, `internal/authorize`, `internal/corevms/login.go` and `authorization.go`,
  `internal/dclshell/dcllogin.go` and `dclloginproc.go`, `cmd/govax/authorization.go`;
  `docs/planning/PHASE-95 - authentication.md`, A.5 and the log.
- **What**: AUTHORIZE, the login, and the login procedures are held to `testdata/uaf95`'s three rounds on VMS 7.1.
  What differs, by design or unconfirmed:
  - **The file**: SYSUAF.DAT and RIGHTSLIST.DAT are one JSON host file, `sysuaf.json` in the profile's root, outside the volumes;
    its protection is SYSUAF.DAT's, applied in Go. A new file's SYSTEM record is govax's process 1's (every
    privilege, govax's quotas, no password), not 7.1's; its UIC identifier is made, where 7.1's CREATE/RIGHTS made
    none.
  - **Not kept**: password lifetimes, minimums, expiration and pre-expired passwords, generated passwords, access
    times and primary days, login failure counts, proxies; their qualifiers are IVQUAL. Of the flags only DISUSER
    does anything. ADD without `/PASSWORD` leaves no password rather than a pre-expired one. *(Resolved in Phase
    153: lifetimes, minimums, expiration, and pre-expired passwords are kept and enforced, with LOCKPWD,
    DISFORCE_PWD_CHANGE, PWD_EXPIRED, and DISPWDHIS; generated passwords, access times, and the rest stay out.)*
  - **Passwords**: Argon2id hashes, not VMS's Purdy polynomial. Never asked at govax's start, govax's own rule since
    2026-12-06 (whoever starts govax may be any account); only an SSH login to a multiuser system gives one.
  - **Logins**: process 1's, interactive, and since Phase 98 a batch job's; no detached or remote logins, and no security alarm on a
    refused one. NOSUCHUSER's and CLIFAIL's texts, and a day under 10 in the last-login banner written with its zero,
    are unconfirmed. `$GETJPI` by code refuses the new account items (LAST_LOGIN_I and the rest), which F$GETJPI
    answers by name, until a probe gives their `$JPIDEF` codes.
    *(Resolved in Phases 174 and 211: the codes are in vmsdef's tables, and
    `$GETJPI` answers every account item by code; `TestJPIItemsRegistry` holds
    the last three, UAF_FLAGS, LOGIN_FAILURES, and LOGIN_FLAGS.)*
  - **The login procedures**: Ctrl/Y in one gives DCL's Ctrl/Y level, where EXIT ends both, as EXIT ends every
    procedure there; VMS's behavior at login wasn't probed. A one-shot command runs neither.
  - **AUTHORIZE**: the unconfirmed choices each subtask's log lists (value limits, `/PRIVILEGES` and `/FLAGS` changing
    only the bits named, messages and statuses no case showed, the brief line's categories).
  - **SHOW PROCESS/RIGHTS and /QUOTAS** (`internal/dclcmd/showquotas.go`, `privileges.go`): no "System rights"
    section (govax has no `SYS$NODE_` identifier); the quotas govax doesn't charge (BYTLM, FILLM, TQELM, BIOLM,
    DIOLM) show their limits where VMS shows what is left *(Resolved in Phase 212: each one shows the amount that is left)*. Unconfirmed: the order and sharing of sections when the
    qualifiers are combined, a nonzero CPU limit's form, and no rights section for a process holding none.
- **Status**: kept until a probe shows otherwise.

### [Phase 184] Login failures

- **Where**: `internal/uaf/record.go` (`LoginFailures`, `NoteLoginFailure`),
  `internal/corevms/login.go` (`BeginLogin`, `LastLoginText`, `UndoLogin`),
  `internal/corevms/remotelogin.go` (`RemoteCheck.Failed`), `cmd/govax/listener.go`
  (`authenticator`); `testdata/fit184`'s F cases.
- **What**: the probe settled the count's rules (a wrong password and a DISUSER account's
  login count; an interactive login reports and clears it, a batch one leaves it; DISREPORT
  hides the line). These are govax's choices, unconfirmed:
  - Every refusal of an account whatever the password counts, as DISUSER's did: a CLI other
    than DCL, AUTOLOGIN, and no password as well.
  - A login undone (an expired password not changed, LOCKPWD's end, Phase 153) puts the
    count back as it was, as it puts back the last login's time.
  - The count stops at 65535, a word's worth.
  - The console's own login (single-user govax, or the operator's session) goes through no
    dialog and counts nothing; only the SSH and web listeners count.
- **Status**: open.

### [Phase 184] The intrusion database

- **Where**: `internal/breakin/database.go` (`records`, `remove`, the intruder's expiration),
  `internal/corevms/intrusion.go`, `internal/dclcmd/intrusion.go`, `cmd/govax/listener.go`
  (`checkerAlarm`, `disableIntruder`); `testdata/fit184`'s I cases.
- **What**: SHOW INTRUSION's layout, `/TYPE`, `/OUTPUT`, messages, and statuses, and
  DELETE/INTRUSION_RECORD's, are VMS 7.1's (the probe). These are govax's choices,
  unconfirmed:
  - Every record is NETWORK: a listener's failures, the source `ADDRESS::USERNAME`, and
    `ADDRESS::` for the usernames with no account, which VMS counts by terminal (TERMINAL,
    `_OPA0:`). An IPv6 address is in brackets and uppercase.
  - The records are listed by class (TERMINAL, TERM_USER, NETWORK, USERNAME) and then by
    source; VMS 7.1 listed a TERMINAL record before a TERM_USER one older than it.
  - `/OLD` shows the same records: govax has one database (VMS's showed the kernel-mode one,
    with other counts and NULs after each line).
  - A source matches DELETE/INTRUSION_RECORD's parameter in any case.
  - DELETE/INTRUSION_RECORD with SECURITY but not CMKRNL is refused as `%SYSTEM-F-NOPRIV`.
  - Under evasion a source's tries are refused without being counted, so an intruder's count
    stops where it became one; VMS's TERMINAL records went on counting (they refused no
    login at OPA0:).
  - LGI_BRK_DISUSER, like the other break-in parameters, is read when the listeners start: a
    change takes effect at govax's next start. LGI_BRK_TERM isn't kept (a network source has
    no terminal).
- **Status**: open.

### [Phase 184] SHUTDOWN NODE

- **Where**: `internal/sysman/shutdown.go`, `internal/dclshell/nodeshutdown.go`,
  `internal/corevms/nodeshutdown.go`, `internal/dclshell/shutdown.go`; `testdata/fit184`'s H
  cases.
- **What**: SYSMAN's answers, the warnings' header and text, SHUTDOWN$TIME, the logins
  disabled from 6 minutes, the countdown as the asker's subprocess (cancelled by its STOP or
  the asker's logout, leaving SHUTDOWN$TIME and the limit), and OPCOM's and the console's last
  lines are VMS 7.1's (the probe's three runs). These are govax's choices, unconfirmed:
  - **The schedule** between 6 and 0 from more than 2 minutes: the probe saw 12 and 6, and
    2, 1, and 0; govax halves the minutes left, a minute apart at the least (12, 6, 3, 2, 1,
    0).
  - **A warning with no /REASON** has no second line.
  - **The audit server's alarm** at 0 names the countdown's process (its PID and username);
    VMS's named a process of H184's, which the run didn't say.
  - **The queues** aren't stopped at 1 minute (nothing was seen there): the batch jobs are
    ended at 0 as the console's shutdown ends them, after the sessions are logged out.
  - **`/AUTOMATIC_REBOOT`, `/CLUSTER_SHUTDOWN`, `/DISABLE_AUTOSTART`, `/POWER_OFF`,
    `/REBOOT_CHECK`, `/REMOVE_NODE`, `/SAVE_FEEDBACK`, and `/SPIN_DOWN_DISKS`** are taken and
    change nothing: govax can't restart itself, and has no cluster or AUTOGEN.
  - **The users** are logged out at 0 with no further notice (they had the 0-minute
    warning), and no LOGOUT report, as govax's shutdown deletes them; VMS's SHUTDOWN.COM
    stopped them its own way, which the run didn't show (H184 was at OPA0:).
  - **Single-user govax** refuses it, `%GOVAX-E-ONLYMULTI`: its machine runs only while a
    command does, so no countdown could run while its user works.
  - **SYSMAN's screen sequences** (`ESC ) 0 ESC =` before its first line, `ESC >` after its
    last, which VMS 7.1's wrote at a terminal) aren't written, by any of SYSMAN's commands.
  - **A /MINUTES_TO_SHUTDOWN that isn't a decimal number** is CLI's IVVALU (VMS's wasn't
    tried).
- **Status**: open.

### [Phase 185] Logins at the console

- **Where**: `internal/consoledialog`, `internal/corevms/consolelogin.go`
  (`CheckConsoleLogin`), `internal/breakin` (`CheckConsole`), `internal/corevms/outq.go`
  (`lfOwed`), `internal/corevms/report.go`; `docs/planning/PHASE-185 - console logins.md`.
- **What**: the console's rules rest on the Guide to System Security where the probe
  (`testdata/opa185`) couldn't go, and a few bytes still differ:
  - **SYSTEM's exemption from DISUSER at the console** is by the account's name
    (SYSTEM), not its UIC [1,4] (unconfirmed which VMS goes by); the probe never disabled
    SYSTEM on the author's VAX. Its other refusals (an expired account, login hours) still
    apply at the console (unconfirmed: the Guide exempts it only from DISUSER). SYSTEM
    under evasion at OPA0: is let in, also by the Guide alone.
  - **`%GOVAX-W-DISUSER`** after a disabled SYSTEM's login is govax's own.
  - **A try refused under evasion** is counted in the break-in database at the console, as
    VMS 7.1's was (E01); the network listeners still count nothing for one (unconfirmed for
    a network source).
  - **Two OPCOM messages in a row in a session** (B04): VMS ends a message's last line with a
    bare LF and starts the next with its record's LF; govax ends it CR LF and starts the
    next on a row of its own with a CR. The rows on the screen are the same.
  - **A key typed after a record** (tt143's R20): VMS echoes it on the record's row, the
    record's LF still owed; govax sends the owed LF before the echo.
  - **The operator's reports** (`--verbose`, the NETWORK class, `%GOVAX-W-WEBHOST` and the
    rest) and the console's histories by account are govax's own; VMS has no web listener.
- **Status**: open.

### [Survey 6] Control characters in an OPCOM message

- **Where**: `internal/corevms/opcom.go` (`opcomLines`, `opcomLine`); held by corevms's
  `TestOpcomLines` and multitest's `TestSecurity6OperatorText`. The finding is
  `docs/SECURITY.md`'s S6-1.
- **What** (govax's own choice, not probed on VMS): OPCOM replaces each control character
  in a message's lines before it sends the message to the operator terminals and writes it
  to OPERATOR.LOG. A tab becomes a space; each other character of the C0 set, DEL, and the
  C1 set becomes "?". A line feed is a line break, and a carriage return before one is
  dropped. VMS's OPCOM may send a request's text as its sender wrote it. govax differs on
  purpose: its console is a terminal of the host, and a headless system's log is read by
  the host's tools. A message of several lines given as one string is now several records
  of OPERATOR.LOG, where it was one record with line feeds in it.
- **Status**: open (unconfirmed; a probe would send `$SNDOPR` text with an escape sequence
  and a tab to an operator terminal on VMS and capture what arrives).

### [Phase 144] Interactive logins (the multiuser program)

- **Where**: `internal/corevms/interactive.go`, `hangup.go`, `showusers.go`;
  `internal/dclshell/dclsession.go`, `recall.go`; `internal/dclcmd/setprocess.go`,
  `showusers.go`, `showsys.go`. The phase's decisions and its probe are
  `docs/planning/PHASE-144 - interactive processes.md` and `testdata/usr144`.
- **What**: the rules below are govax's choices. No manual settles them, and the
  author's VAX permits one login, so no probe could check them with several users.
  - **The order of a login's checks**: `BeginLogin` notes the login's time in the
    account's record before the job controller checks the limits and takes a unit, so a
    refused login still updates the last-login time. VMS's LOGINOUT may note it later.
  - **MAXJOBS and MAXACCTJOBS** count the masters of the username's (or the account
    name's) jobs: interactive, batch, and detached, process 1's among them. This is the
    AUTHORIZE description's reading; VMS's job controller may count otherwise.
  - **The welcome**: SYS$WELCOME's translation is written as it is. One that begins
    with `@` names a file whose lines are written. Without the logical name, govax
    writes a tab and `Welcome to GOVAX <version> Emulating OpenVMS 7.1`, the author's
    choice in place of VMS's own line.
  - **RECALL with no match** reports CLI$_UNDSYM with its segment when the text names
    no verb and no symbol, else CMDNOTFND (govax's reading of VMS 7.1's `RECALL ZZZ`
    and `RECALL RECALL`).
  - **Ctrl/Y at the left margin**: the echo of a Ctrl/Y typed with the cursor in column
    0 is a blank line, then `Interrupt`, which no probe saw. *(Resolved in Phase 151, step
    6b: VMS V7.1 wrote `Interrupt` on that row, after a carriage return, with no blank row;
    govax does.)*
  - **Out-of-band ASTs** (`IO$M_OUTBAND`) are accepted and never delivered.
  - **A spawned subprocess's terminal** is its owner's. VMS 7.1 reported an empty
    JPI$_TERMINAL for one spawned with `/INPUT=NL:` (the probe's S03); one spawned on the
    terminal wasn't seen. *(Resolved in Phase 151, step 6b: VMS V7.1 reported it empty for
    one spawned on the terminal too, and so does govax's JPI$_TERMINAL for any subprocess;
    its I/O still goes to the owner's terminal.)*
  - **A suspended session** is deleted at a hang-up with the rest of its job (agreed on
    review), not first resumed.
  - **A unit after a logout** is free at once. VMS keeps a dial-up line unavailable for
    2 seconds.
  - **SET PROCESS/NAME**: SET's OWNPROC status value is govax's (the message text is
    VMS 7.1's).
  - **SHOW PROCESS** lists "Devices allocated" (the devices that the process has
    allocated, and the terminals that it owns), but not VMS's "Devices mounted".
  - **SHOW USERS**: several users are listed in username order, and `/FULL` sorts by
    username, then process name. A count of two digits is right-aligned in its column.
    In `/FULL`, a username over 8 characters or a process name over 13 keeps one space
    after it. `/INTERACTIVE` counts only the subprocesses of interactive jobs. The
    probe ran with one user, so it confirmed none of these.
- **Status**: open. Kept as govax's choices: each rule needs several users logged in at
  once, which the author's VAX doesn't permit. They are in the Phase 151 entry's list for a
  probe round on a VMS that does.

### [Phases 43–48] Multiprocessing rules chosen without a manual or probe

- **Where**: `internal/sched`; `internal/corevms` (`proctable.go`,
  `schedule.go`, `waits.go`, `creprc.go`, `startup.go`, `delete.go`,
  `termmsg.go`, `mbxdriver.go`, `gblsec.go`, `terminal.go`, `spawn.go`,
  `cliprocess.go`, `outfile.go`); `internal/console/subcli.go`,
  `spawncmd.go`; `internal/cpu/context.go`.
- **What**: the multiprocessing program followed DIGITAL's manuals, the
  book *VAX/VMS Internals and Data Structures* (Decision 6), and the VMS
  runs of `testdata/mp` (probes 1 to 3, the ping-pong pair). Where none
  of them settled a rule, govax chose one. This is the list in one place;
  each phase's doc says more where the rule is described (search it for
  "unconfirmed"), and Phase 47's file and lock rules are the entry above.
  - **Phase 43:** the PID's layout (an 8-bit slot index and a 13-bit
    sequence, every slot starting at sequence 2, so process 2 is
    00000302); the IPL (3) and interrupt-style PSL a context switch
    leaves behind.
  - **Phase 44:** that VMS 7.3 numbers MWAIT resources as the book's VMS
    3.3 does; the boost classes of events whose reporter govax doesn't
    track (a wakeup or resource: 3; an event flag or `$QIOW`: 2);
    `$SETPRI`'s "Set Priority" boost not applied; SHOW SYSTEM's and SHOW
    PROCESS's layouts where no sample showed them (a short node name's
    padding, uptime past 9 days, SHOW PROCESS from memory).
  - **Phase 45:** a child's priority at creation, its working-set size,
    SYSTEM's AST limit, the PQL defaults and minimums; what a subprocess
    inherits besides its default directory and SYS$DISK (nothing); the
    privileges and authorized mask for an omitted prvadr; PID reuse; the
    termination statuses of a startup that fails (RMS$_FNF, SS$_ABORT);
    `$SETPRI`'s rules for real-time priorities across processes; the
    services' argument-count minimums beyond those probed.
  - **Phase 46:** the boost classes of a terminal set/sense mode, a
    mailbox attention AST, `$SETEF`, and a CTRL/C or CTRL/Y AST; that
    either access suffices for a mailbox `$ASSIGN`; SETPROT's argument;
    `$DGBLSC` not checking protection; no logical-name translation of a
    section name; which rule makes a file section with no channel
    SS$_IVSECFLG; FAB$W_MRS after `$OPEN` of a mailbox; a terminal read
    that must wait making the `$QIO` itself wait (fixed 2026-10-09,
    Phase 49: the read is left pending, as on VMS).
  - **Phase 48:** `testdata/mp/probe4`'s VMS run (2026-10-08) confirmed
    the default process name, the event flag's clearing, which process
    logical names and symbols a subprocess gets, the CLI's statuses
    (and that it goes on after a failing command), EXIT's, and DCL's
    messages, and govax now matches it in full (`TestProbe4`). Still
    chosen: the access modes the copied names keep (their own); the
    order of the completion's effects (status, event flag, AST); the
    verb abbreviations (`R` for RUN, `MC`, `LO`, `EXI`, `SH`, `SYM`,
    `LOG`); LIB$SPAWN's flags NOTIFY, NOCONTROL, NOKEYPAD, TRUSTED,
    AUTHPRIV, and SUBSYSTEM, and its cli and table-name arguments, doing
    nothing; a SYS$OUTPUT file written through whole at each line;
    STS$M_INHIB_MSG on every activation failure's status (VMS showed it
    for an image not found); SHOW LOGICAL's status when a name has no
    translation; an interactive LOGINOUT job's one-line LOGOUT message;
    LOGOUT's report with zero I/O counts, page faults, and peaks (govax
    keeps none, as in the termination message). The console keeps no
    `$STATUS` symbol for SPAWN to set.
    *(The last two resolved: LOGOUT's report has the process's I/O counts and
    peak sizes (`corevms/logout.go`; Phase 162 counts terminal I/O as VMS
    does), and `$STATUS` is every DCL's symbol since Phase 50, which SPAWN
    sets.)*
  - **The close-out** (2026-10-08): TTA0:'s DEVCHAR (0C040007); SHOW
    DEVICE/FULL naming only [1,4] by identifier (`[SYSTEM]`), its
    sentence wrapped a word at a time within 80 columns, and a terminal's
    protection always VMS 7.1's `S:RWPL,O:RWPL,G,W`; an operation counted
    for every `$QIO` that completes, whatever its status; the debugger's
    SHOW PROCESS layout (govax's own).
  - **Settled by `testdata/mp/final`** (2026-10-08) and now govax's:
    a child's working set 4 pages above the quota rules'; SYSTEM's AST
    limit 50; PID slots taken in rotation; a failed `$ENQ` leaving the
    LKSB alone; FAB$W_MRS 0 after a mailbox `$OPEN`; three argument
    minimums; `$ENQ`'s PRIORITY and `$GETLKI`'s RESERVED keywords; the
    subprocess CLI's logout line, NOTRAN status, and RUN of a non-image;
    SHOW LOGICAL/FULL's table header; SHOW DEVICE's brief layout and
    NOSUCHDEV. Confirmed as govax had them: inheritance, copied names
    and their modes, value blocks after a holder's deletion, `$ERASE` of
    an open file, NLA0:'s characteristics.
  - **Still open after it:** a child's current priority at creation (VMS
    7.1 saw base+2, 7.3 base+3; the book's boost of 6 fits neither;
    govax: the base); `$ENQ`'s twelfth argument's keyword (ARG12);
    the brief SHOW DEVICE's disk columns (from memory).
  - **Statuses of an all-zero call** (`p5args`, 2026-10-08): every
    argument minimum now matches VMS 7.3's, but with every argument 0
    some services report a different error first: VMS gave SS$_ACCVIO
    for `$CRELOG`, `$CRMPSC`, `$DGBLSC`, `$MGBLSC`, `$GETJPI`, and
    `$TRNLOG` (govax: SS$_BADPARAM, the section services' own statuses,
    or, for `$GETJPI`, success), and SS$_BADPARAM for `$GETSYI` and
    `$SNDOPR` (govax: SS$_ACCVIO). Which argument VMS checked first
    can't be told from an all-zero call, so govax's order stands.
  - **Not modeled:** services that run in the caller's mode (`$ASCTIM`,
    `$BINTIM`, `$FAO`, `$FAOL`, `$NUMTIM`) fault on a bad address on
    VMS, which signals an access violation; govax's return SS$_ACCVIO.
    MCR runs an image from SYS$SYSTEM on VMS; govax has no SYS$SYSTEM,
    and its CLI's MCR runs the name as RUN would.
    *(MCR resolved: with a system volume, MCR and a foreign command run
    SYS$SYSTEM's image, as VMS 7.3's did in `testdata/mp/probe5`; console's
    `TestMCRSystemDefault`.)*
- **Status**: unconfirmed but for what the VMS runs settled (probes 1
  to 5, the ping-pong pair, the milestone, macro rounds 1 to 7); the
  rest are candidates for later probes.

### [Phase 49] Rules chosen without a manual or probe

- **Where**: `internal/rms` (`stream.go`, `recordops.go`, `recordlock.go`,
  `ufo.go`, `iocount.go`, `hostshare.go`, `search.go`); `internal/lck`
  (`deadlock.go`, `info.go`); `internal/corevms` (`getlki.go`,
  `lockquota.go`, `filesec.go`, `gblsec.go`, `terminal.go`,
  `iocount.go`, `file.go`).
- **What**: Phase 49 followed the RMS Reference Manual, the File
  Applications guide, the System Services manual, and the Internals
  book, and its probe's three VMS 7.3 runs (`testdata/probe49`, every
  answer adopted; govax's reports now differ from VMS's only in the
  environment). Still chosen without either:
  - **RMS:** DEL access letting a stream `$GET` (UPD's and TRN's
    confirmed); `$FIND` on the terminal or a mailbox reading a record
    and dropping it, `$REWIND` there doing nothing; a stream `$UPDATE`
    that would run past the end of the file being RMS$_RSZ; a failed
    `$GET` for RMS$_RLK leaving RAB$W_RFA (RMS$_TMO's clears it, as
    VMS's did); RAB$V_NODLCKWT and NODLCKBLK ignored.
  - **Locks:** an ASTLM shortage on `$ENQ` being SS$_EXQUOTA (not
    SS$_EXASTLM), an armed blocking AST not counting against ASTLM, and
    only the lock services enforcing ASTLM *(resolved in Phase 212: every
    service that requests an AST checks the limit)*; the deadlock victim being
    the request the search started from (every govax process's deadlock
    priority is 0); no deadlock search with the scheduler off;
    DEADLOCK_WAIT fixed at 10 seconds.
  - **Sections:** `$UPDSEC` passing over pages a more privileged mode
    owns, and its IOSB's second longword when every page was written
    (the page past the range); the `$UPDSEC` macros' argument pairing
    (not checked against real MACRO); the page fault cluster ignored;
    page-file sections taking their frames at creation; P1's expansion
    region below a fixed 1,024-page user stack reserve, which a deeper
    stack would run into.
  - **Terminal:** IO$M_TIMED with a nonzero limit waits without one;
    IO$M_PURGE discards what is typed ahead even when reads queued
    before it would have read it.
    *(The limit resolved in Phase 143: on a driven terminal a nonzero limit is
    the time between keys, corevms's `TestOutput_timedRestart`.)*
  - **I/O counts:** RMS's are a model fitted to two VMS totals
    (`rms/iocount.go`: the file system's calls buffered, one direct I/O
    per 16-block buffer, `$CREATE` 2 and 5); how VMS's grow with file
    size, buffer counts, and other services is unknown.
  - **Host files:** EXE$OPEN's arbitration is govax's own (VMS has no
    such shim); it uses RMS's rule, a read-only open as FAB$M_GET and
    any other as a writer, with RMS's default sharing.
- **Status**: unconfirmed; candidates for a later probe.

### [Phase 26] Operator and broadcast simplifications

- **Where**: `internal/corevms/operator.go`.
- **What**:
  - One operator terminal, the console. `$SNDOPR`'s `OPC$T_MS_ONAME`
    terminal names are ignored; there's no operator log file and no
    REPLY command, so a request is only answered by a program's own
    `OPC$_RQ_REPLY` or by `OPC$_NOPERATOR`.
    *(Resolved in Phase 150: operator terminals by class, REPLY, and
    OPERATOR.LOG; multitest's `TestReply`, `TestRequestReply`, and
    `TestOperatorLog`.)*
  - The `$OPCMSG` reply statuses other than `OPC$_NOPERATOR` aren't in
    the reference set: a cancelled request gets no mailbox reply
    (`OPC$_RQSTCAN` on VMS). The request codes other than
    `OPC$_RQ_RQST` are inferred from OPCOM's dispatch order. OPCOM's
    texts for cancel, enable, status, and log file follow the manual's
    examples where it has them.
  - The newer request formats (`OPC$_X_...`) and security requests
    aren't handled (`SS$_BADPARAM`).
  - `$BRKTHRU` writes once to the console for any number of terminals;
    screen formatting (`BRK$M_SCREEN`, ...), `timout`, `reqid`
    filtering (SET BROADCAST), and cluster broadcasts don't apply.
    *(Resolved in Phase 150 but for the screen flags and clusters: `$BRKTHRU`
    writes to each terminal it names and counts them, and SET BROADCAST's
    classes filter; the Phase 150 entry has what is left.)*
- **Status**: open, by design.


## Queues, batch jobs, and printing

### [Phase 161] Print queues

- **Where**: `internal/dclshell`'s expression reader; `internal/dclcmd/print.go`,
  `internal/dclcmd/jobs.go`; `internal/symbiont`. The probe is `testdata/prt161`; its
  oracle for PRINT and SET ENTRY is `internal/dclcmd`'s `TestPrintJobsOracle`, for the
  printer's bytes `internal/symbiont`'s `TestSymbiont*Run`.
- **What**:
  - **A string followed by symbols in WRITE's expression**: the probe's J74 header,
    `WRITE SYS$OUTPUT "== J74 SET ENTRY /NOTE="changed note""` (a quote too many), was
    %DCL-W-UNDSYM with the segment `\NOTE\` on VMS 7.1; govax's expression reader gives
    %DCL-W-EXPSYN. How VMS joins `"...="changed` and then reads `note""` is unconfirmed;
    the oracle skips that line. Open.
    *(Resolved in Phase 211, subtask 15: the line is the second of `testdata/dcl211`'s E01,
    and govax says UNDSYM with `\NOTE\` now. The rule is in the Phase 151 entry: the
    operand after a missing operator is read first.)*
  - **Unconfirmed choices in PRINT and SET ENTRY** (subtask 9): SET ENTRY's refusal of a
    value is %PRINT-F-INVQUAVAL, as PRINT's is (the probe's SET ENTRY cases gave none);
    the intervening jobs' line for more than one job ("2 intervening jobs containing 5
    blocks"); /BURST=ONE, /FLAG=ONE, /TRAILER=ONE given for a one-file job show as =ONE on
    the job and plain on the file; /PAGES=(1,n) shows as /PAGES=(1,n), not /PAGES=n.
  - **The symbiont is Go** (subtask 10, `internal/symbiont`): VMS's PRTSMB is a process
    that reads files through RMS; govax's is a package the queue manager calls. Its
    output is held to the probe's printer output byte for byte (`TestSymbiontFirstRun`,
    `TestSymbiontSecondRun`) but in two cases: **P63**, a trailer page on a 60-column
    form, where VMS's Qualifiers line has two blanks before `/LIBRARY=` and wraps inside
    the word (`/LIBRARY=` then `SYS$LIBRARY:SYSDEVCTL.TLB` on the next line) and one more
    blank line above it; govax wraps at the word and keeps one blank. **P71**, `/SETUP`,
    which govax refuses (subtask 9).
    *(P63 looked at again in Phase 211, subtask 5, and left open. VMS's three lines are each the
    form's 60 columns wide, where govax's limit is one less, and the second breaks inside
    `/MARGIN=(TOP=1,BOTTOM=` at the last column. A plain fill of 60 columns gives VMS's lines only
    if two blanks stand before `/LIBRARY=`, and on a form of 132 columns VMS wrote one blank there
    and moved `/WIDTH=132` whole to the next line, though it would have fitted. One case can't tell
    which rule makes both; a rule made to fit it would be a guess. A probe that prints trailer pages
    on forms of several widths is in Phase 211's held list.)*
    *(P63 resolved in Phase 211, subtask 18b, by `testdata/prt211`: 71 jobs on forms of 40 to 132
    columns. VMS's symbiont fills the Qualifiers lines, and the file's and the job's paragraphs, by
    one rule (`wrapWords`): it breaks the text at blanks with every line shorter than the width, and
    if that takes more lines than the text's length needs at the full width, it cuts the text every
    width columns in place of it. The Qualifiers text has two blanks after the qualifiers that fit
    in the first line's columns but two (`qualifierLines`). P63 is no longer skipped, and
    `TestSymbiontPrt211` holds the symbiont to every one of the 71 jobs' bytes. The run showed more
    of the pages than their paragraphs, all of it done:
    a page is the fewest of the form's pages that hold its fixed parts, and its block letters and
    Qualifiers lines are there only with room, so a 20-line form's trailer page has the user's name
    and no Qualifiers lines at 80 columns and the reverse at 60; on a short flag page the file's name
    is in letters of the ordinary size; a border's middle line has the banner written over it, and
    a narrow form has the banner without its blanks, then cut, then VMS's shorter one
    (`Printer.ShortBanner`); "END OF FILE" is "EOF" below 132 columns, with the border's pieces cut
    to fit; a trailer page's file name is cut where its name, type, and version don't fit.
    Unconfirmed, with what govax chose: the count that a longer file name is cut to (twice the
    double-size letters that the form holds, which gives the five widths seen); the double-size name
    on a flag page narrower than 132 columns (left out when too wide); where the shorter banner
    begins (51 to 54 columns) and whether the blanks go one at a time (57, 58); a page's length on
    forms of other than 17 and 60 lines; that "END OF JOB" goes by 132 columns too; the job pages'
    fitting, which is as it was.)*
    *(Those resolved in Phase 211's third sitting by `testdata/prt211b`: 104 jobs on forms of 40 to
    132 columns and 16 to 66 lines, which `TestSymbiontPrt211b` holds the symbiont to byte for byte,
    all but one (J08, below). What VMS 7.1 printed, with govax's rule for each:
    a trailer page's file name is cut to twice the double-size letters that the form holds, as
    govax chose, and a name with its type and version that the count holds is one row, cut at the
    form's right edge (`nameBlock`);
    a flag page with no room for the double-size name has the name, type, and version in one row of
    the ordinary size where the form is wide enough for all of it, and otherwise the name and under
    it the type and version, a row each, a name too wide beginning at the left edge and cut at the
    right; with 40 lines free the type and the version have a row each (`flagName`);
    the shorter banner is for 51 columns and less, 52 to 55 have the banner cut, and the blanks
    beside it go one at a time from 57 (`bannerOver`);
    a separation page is `k` of the form's pages less six lines, whatever the form's margins, and
    never less than 34 lines, so a 16-line form's flag page is three pages (`room`);
    "END OF JOB" is for 120 columns and more and "EOJ" for 100 and less: a form has the long text
    at twelve columns for each of its characters, which is "END OF FILE"'s 132 too (`endLetter`);
    a job flag page has the user's name in letters of the ordinary size where the double size is
    too wide, and the job's number alone where "JOB n" is too wide; a job trailer page has the
    number alone beside the operator's box at 80 columns and the box alone at 60 and 40; a job page
    with fewer than eleven lines free has no number (`jobFlagBody`, `jobTrailerPage`, `jobBox`).
    The run found one more rule of the paragraphs: a line doesn't begin with a blank, and the line
    after a word that was cut at a line's end is moved left over one, which shows when the text is
    then cut every width columns (`wrapWords`; one paragraph, T10's).
    **J08** is the one page that differs: on a form of 80 columns and 26 lines, VMS wrote the job's
    number over the trailer page's paragraph and border. That looks to be VMS's defect, and govax
    leaves the number out (`prt211bDifferences`).
    Unconfirmed still: the free lines at which the type and the version have a row each (37 to
    40), and at which a flag page has two rows (17 to 22); whether a separation page may be 31 to
    33 lines; "END OF JOB" on a form of 101 to 119 columns; the free lines that a job's number
    needs (eleven or more); a moved line that ends at a cut word.)*
  - **Unconfirmed choices in the symbiont**: a file with no carriage control printed as a
    carriage-return file; flag and trailer pages once per file of each `/JOB_COUNT` copy,
    the job's pages once around all the copies; the burst bars' count on other widths,
    `(W−22)/9` "OpenVMS"s; the end-of-job block's short form `EOJ`; the block letters C,
    G, H, Q, U, V, W, Z and the punctuation, which the probe never printed, are govax's
    own; the /HEADER line's date at column 71 when the name is shorter.
    *(Two resolved in Phase 211, subtask 18b, by `testdata/prt211`'s L cases. The bars: two, four,
    six, nine, and twelve "OpenVMS"s at 40, 60, 80, 100, and 132 columns, which is `(W−18)/9`
    (`(W−19)/9` fits them too; they differ at multiples of nine). The /HEADER line: the time is the
    file's revision time, not the job's, 17 columns with as many blanks before it as after it,
    between the name and the page's number in the last ten columns; a line with no room for it has
    none; a name too long is written without its device (`headingFor`). How few blanks the time may
    have beside it, and a name too long without its device, are unconfirmed.)*
    *(The rest resolved in Phase 211's third sitting by `testdata/prt211b`. The bars are `(W−18)/9`
    "OpenVMS"s at each of the ten multiples of nine from 45 to 126 columns. The end-of-job block's
    short form is `EOJ`. Every letter, the digits, and `.`, `;`, `_`, `-`, and `$` have been
    printed now: C, G, and U were not as VMS draws them and are corrected (`font.go`), and the
    rest were right; `,`, `:`, `[`, and `]` are still govax's own. The /HEADER line: the time has
    two blanks or more on either side (a line with room for one each has no time), a name that
    would touch the page's number is written without its device, and a name too long even so is
    written without its directory. A time with three blanks to share, how close a name may come to
    the number (one to nine columns), and a name too long without its directory are unconfirmed.)*
  - **Unconfirmed choices in printing** (subtask 11, `internal/corevms/printjobs.go`): the
    symbiont reads and lays out a whole job when it starts, so STOP/QUEUE/ABORT, /REQUEUE,
    DELETE/ENTRY, and /RESET never find it between two records of a file, and the host
    file printing then doesn't end with VMS's `%JBC-F-JOBABORT` lines (Decision 9's A.5);
    the command running is left to finish and the job's later files aren't printed.
    /DELETE's files are deleted by the job controller when the job, having printed (ended
    well on its printer), leaves its queue, at once or at DELETE/ENTRY of the retained
    job (subtask 13, as A.6's C04); a job ended on a failure leaves them (unconfirmed). A
    file deleted since it was queued is `-SYSTEM-W-NOSUCHFILE`. The flag pages describe
    a file's records in VMS's words for a VFC print file, and in the same style, govax's,
    for the other formats ("variable length with implied (CR) carriage control").
  - **Direct writes** (subtask 12, `internal/corevms/printdirect.go`): a started queue's
    symbiont holds its printer with no process behind it, so SHOW DEVICE/FULL's owner
    process ID is 00000000 and its reference count 0, where VMS 7.1's SYMBIONT_1 was a
    process (00000115, 2); `SYMBIONT_n` numbers the unit plus one (unconfirmed). A
    program's records are printed as carriage-return records whatever its FAB's RAT
    (unconfirmed); the printer's protection (S:RWPL,O:RWPL,G,W) isn't checked. The Go
    utilities' own /OUTPUT to a printer (DIRECTORY/OUTPUT=LPA0:) is still RMS$_DNR: open.
    *(The Go utilities' /OUTPUT resolved in Phase 211, subtask 5. A printer is a place that an
    output file can be in (`rms/printerloc.go`, `FileLocation.Printer`): `LocateOutput` gives one
    for a name that leads to a printer the process may write to, and the creators of a file of
    records print the records as a direct write (`corevms`'s `PrintRecords`). DIRECTORY, SHOW, DUMP,
    SEARCH, DIFFERENCES, HELP, and ANALYZE print so; dclcmd's `TestPrintUtilityOutput`. A process
    that the printer refuses still gets RMS$_DNR. The protection has been checked since Phase 192.)*
  - **$GETQUI's printing items** (subtask 14): FILE_FLAGS gives a file's own /BURST,
    /FLAG, and /TRAILER, not the pages its job or queue gives it; a generic queue's
    GENERIC_TARGET names its queues separated by commas; FILE_STATUS's FILE_EXECUTING
    is set for a batch job's file only; JOB_COPIES_DONE and FILE_COPIES_DONE are
    always 0 (govax formats a whole job at once); F$GETQUI signals JBC$_NOQUECTX as
    VMS 7.1 signalled NOJOBCTX; the kind flag SYMBIONT selects printer queues. All
    unconfirmed.
  - **$SNDJBC's print job items** (subtask 14A): CREATE_JOB's file options (FILE_COPIES,
    PAGE_HEADER, ...) are made to each file ADD_FILE adds, before its own; ENTER_FILE's
    to each of its files; a one-file job's FILE_FLAG, FILE_BURST, FILE_TRAILER, and
    PAGINATE are its file's own too, as PRINT's are (VMS 7.1's DISPLAY_FILE of such a
    job was NOJOBCTX, so the file was never seen); ADD_FILE's DELETE_FILE in a batch
    job is the job's /DELETE. All unconfirmed.
  - **Generic queues** (subtask 15): a generic queue's job goes to the first of its
    queues that is started, has no job of its own it would start, and suits the job;
    with no list, to the first such printer queue /ENABLE_GENERIC in order of name
    (VMS's choice among several wasn't probed). SHOW QUEUE without /FULL shows such a
    job plain `Pending`; its PENDING_JOB_REASON is a printer queue's rule (none for a
    started generic queue, PEND_QUEUE_STATE for a stopped one). `/BATCH/GENERIC` (a
    generic batch queue) is JBC$_NOTSUPPORTED, beyond Decision 1's scope. All
    unconfirmed.
  - **A batch job's log** (subtask 13): its print job is entered when the batch job's
    process is gone, as the job controller; its entry is the next, as VMS's was, but
    its Submitted time is govax's (VMS's came a few hundredths later too). `/PRINTER`
    with no queue is SYS$PRINT, checked but not shown as the job's `/PRINT=`
    (unconfirmed); $SNDJBC's `SJC$_LOG_QUEUE` on an existing job (SET ENTRY's) isn't
    checked (unconfirmed). A log whose print queue went away, or SYS$PRINT that isn't
    there or doesn't print, is kept unless `/NOKEEP` (unconfirmed).
  - **A job's form becomes the mounted form** *(found and resolved in Phase 211, subtask 18b)*:
    `testdata/prt211` printed each job on a form of its own with DEFAULT's stock, on a queue with
    DEFAULT mounted. VMS 7.1 then showed the job's form as the queue's mounted form ("mounted form
    P211L132 (stock=DEFAULT)"), and refused DELETE/FORM of the form, JBC$_REFERENCED, in every one
    of 71 cases. govax left DEFAULT mounted and deleted the form. A starting print job's form is
    now its queue's mounted form (`jobqueue`'s `mountJobForm`, `TestJobFormMounted`).
  - **The queue displays' width** *(found and resolved in Phase 211, subtask 18b)*: SHOW QUEUE and
    SHOW ENTRY wrapped their lines at 132 columns, the width of `testdata/prt161`'s terminal.
    `testdata/prt211` ran at 80 columns, and VMS wrapped at 80: the displays wrap at the terminal's
    width (`showQueueWidth`; 132 for a file or a log, which `testdata/prt211b`'s Z99 agrees with:
    VMS's `SHOW QUEUE/OUTPUT=file` at an 80-column terminal wrote lines longer than 80). A wrapped line that fills the
    width has no blank after it. A queue's first line breaks at its last blank, which begins the
    second line (" (stock=DEFAULT)"). SHOW QUEUE/FORM/FULL's attributes wrap as a job's options do,
    indented four, and a form's title longer than 31 characters has a line of its own. Whether
    `/PROTECTION`'s list breaks after a comma, as `/SEPARATE`'s did, is unconfirmed.
- **Status**: open: nothing. P63's Qualifiers line, the burst bars, and the /HEADER line were
  resolved in Phase 211 by `testdata/prt211`, with the mounted form and the displays' width that it
  found, and the pages' rules that it left unconfirmed by `testdata/prt211b`, whose J08 is a known
  difference. J74's expression rule was resolved in Phase 211. The Go utilities' /OUTPUT to a printer
  was done in Phase 211. The rest are unconfirmed.

### [Phase 98] Batch jobs beside VMS 7.1's

- **Where**: `internal/corevms/batch.go`, `internal/dclshell/dclbatch.go` and `dclsync.go`;
  `docs/planning/PHASE-98 - batch queues.md`, A.4 and subtask 8's log.
- **What**: a batch job runs as VMS 7.1's did in the probe (`testdata/bat98`), but for these, each a choice where the
  probe showed nothing or where govax's machinery differs:
  - **The job controller is Go** (Decision 5): no QUEUE_MANAGER or JOB_CONTROL process; jobs start when the
    database changes in the session running the manager, and at their /AFTER times.
  - **Batch queues only** (Decision 1): no printer, server, terminal, or generic queues, forms, characteristics,
    or autostart; `/PRINTER=queue` is NODSTQUE, and a log is never printed. *(Printer and generic printer
    queues, forms, characteristics, and the printed log: resolved in Phase 161. Server and terminal queues,
    generic batch queues, and autostart remain.)*
  - **The database is a JSON host file** (Decision 3, `vax.queue.file`), not `QMAN$MASTER.DAT` and the queue and
    journal files; START/QUEUE/MANAGER's directory is recorded and shown but doesn't move it. One session at a time
    runs the manager (Decision 4); a second may show the queues, and anything else is QMANNOTSTARTED there.
  - **A job's files run at a command level of their own**, counted as level 0 (`Shell.batchBase`): DEPTH is 0, and
    labels, GOTO, and the error action are a procedure's, as on VMS. The level defines a supervisor-mode SYS$INPUT
    for the file, where VMS's job has only the executive-mode one.
  - **The CPU limit is enforced for batch jobs only** (`checkCPULimit`, SS$_EXCPUTIM); other processes' CPULM is
    recorded and reported, not enforced, as before.
    *(Resolved in Phase 212: every process except process 1 is ended at its limit, and a login uses the `/CPUTIME` value of the account.)*
  - **The working-set qualifiers** (the queue's and the job's) are kept and shown but not applied to the process:
    the probe's smaller queue values didn't lower the account's (unconfirmed which wins).
  - **SYNCHRONIZE of a job that has ended**: on the VAX a job is gone a moment after it ends, and a SYNCHRONIZE
    within that moment had its status (case 159) where one after it was NOSUCHENT (cases 216, 296, 303). govax runs
    jobs between process 1's commands, so its jobs end sooner; it keeps an end until a SYNCHRONIZE completes
    (corevms's `jobEnd`), which answers as the VAX did but for case 303, a race.
  - **The log is written a record at a time**, where VMS's RMS buffered it: a job ended by STOP/QUEUE/RESET left a
    0-block log on the VAX (case 201), and a line in govax's.
  - **A DISUSER account's job** ends with LOGIN-F-DISUSER and no log written (unconfirmed what VMS's log says).
  - **A requeued job's process goes at once** (subtask 10): STOP/QUEUE/REQUEUE's job was still "Aborting" when the
    VAX's next SHOW ran, and a /RELEASE then was EXECUTING (cases 309 to 318); govax ends the process between process
    1's commands, so the job has been requeued (or has run again) by then.
  - **A session's end is the system's stop** (Decision 11): its executing jobs are requeued as restarts if /RESTART,
    else ended with JBC$_QUERESET, as the VAX's reboot left them; govax asks first at a terminal. A restart begins with
    the file its run stopped in (unconfirmed: the probe's restarted jobs had one file each). SET RESTART_VALUE outside
    a batch job does nothing, and /RETAIN=UNTIL lets a job go at its time (both unconfirmed).
  - **Queues come back as they were left** (`vax.queue.autostart`, on by default; the author, 2026-12-03): when a
    session starts the manager, a queue the last session left started or paused comes back so, where VMS's
    non-autostart queues all came back stopped after the probe's reboot; one that was stopping is stopped. With the
    key false every queue comes back stopped, as on VMS.
  - **A job's status in SHOW QUEUE and /NOTIFY** is $GETMSG's text of it, unformatted: a DCL utility's status shows
    its shared message's `!AS` (`%COPY-E-OPENIN, error opening !AS as input`), as VMS's job controller, having no
    arguments to give, is taken to show it (unconfirmed: the probe's jobs ended with system, RMS, and JBC statuses).
    The utilities' facility names and shared messages are `vmsdef/messages.go`'s `otherFacilities` and
    `sharedMessages` (subtask 11); COPY's facility number, 103, and its OPENIN's severity, an error, are VMS
    7.3's statuses (`testdata/msg157`'s round 2: *resolved in Phase 157, subtask 6*).
- **Status**: kept; the rest of the probe's job sections are held to VMS by `internal/console/batch_test.go`, and
  the reboot by `batchrestart_test.go`.


## EDT

### [Phase 166] EDT's core

- **Where**: `internal/edt` (`edt.go`, `files.go`, `line.go`, `output.go`),
  `internal/edt/buffer`; `internal/dclcmd/edt.go`, `edtfiles.go`;
  `internal/rms/edtfile.go`. The phase is `docs/planning/PHASE-166 - EDT plan and
  core.md`; its probe ran on VMS 7.1 (`testdata/edt166`), and the oracle test is
  multitest's `TestEDT166Oracle`, with `internal/edt`'s transcripts and
  `TestEDTLineModeBytes` for line mode's bytes.
- **What**: EDT is a Go package run in place of `SYS$SYSTEM:EDT.EXE`, and has line
  mode's frame only (TYPE, INSERT, EXIT, QUIT, SET and SHOW SUMMARY); Phases 167 to 172
  add the rest. These differ from VMS 7.1's EDT, or are unconfirmed, or are govax's
  choices.
  - **No journal** (Decision 19): EDT writes none until Phase 171. `/JOURNAL`,
    `/NOJOURNAL`, and QUIT's and EXIT's `/SAVE` are accepted and do nothing;
    `/RECOVER` is refused with `%EDT-E-NORECOVER` (govax's message). `/COMMAND` reads
    no startup file until Phase 171. *(Resolved in Phase 171: startup files, the
    journal, and `/RECOVER`.)*
  - **The command** (subtask 2): a bare EDIT that runs the host editor refuses EDT's
    qualifiers but `/READ_ONLY` with `%DCL-W-IVQUAL`; the " Cancel " echo is kept for
    a Ctrl/C a Go command takes; the end of a procedure's lines ends EDT as QUIT does.
  - **The buffer model** (subtask 3): INSERT's numbers past 0.01 (a smaller step), and
    five fraction digits as the limit, past which INSERT says "No room for the lines
    inserted" (govax's text); numbers from a line with more places than the step;
    which half of a split line keeps its number (the first; Phase 168); a range moved
    or copied into itself. *(Phase 172's probe, P02 and P03: INSERT's numbers past
    0.01 and after a line with more places, and a range moved or copied into itself,
    confirmed as govax has them.)*
  - **Files** (subtask 4): a line longer than 255 makes the file's MRS that length;
    the new file is made as `.TMP` and renamed, so its protection is the default's,
    not the old version's; `/SEQUENCE` numbers past 65535, and numbers that don't
    rise; a `VFC` file EDT didn't write (a batch log) and stream files (read as
    variable); a directory and undefined records read as an indexed file is; a host
    input's output takes its directory and type for a bare name, and a host file
    keeps neither sequence numbers nor a fixed format.
  - **Line mode** (subtask 5): the least letters of INSERT, SET, SHOW, THRU, and every
    qualifier *(Resolved in Phase 167: testdata/edt167's Z01 and Z02)*; a word that
    isn't a range keyword, and a line starting with a character
    that starts nothing, are "Unexpected characters after end of command"; BEFORE at
    the first line shows nothing *(Resolved in Phase 167: it shows that line)*; `/STAY` with a buffer leaves the current buffer as
    it was; a string is found on the current line from its start *(Resolved in Phase
    167 after a FIND: the search begins after FIND's match, F01; after other commands
    still unconfirmed)*; `/BRIEF` counts a
    tab as one character; a line is broken at the width in a procedure too; a
    procedure's insert state ends at the input's end.
  - **DCL's prompt after EDT** (subtask 6): VMS's DCL prompt begins with CR LF, so
    after EDT's leaving sequence (which ends at the screen's last line) the screen
    scrolls and `$ ` is on a line of its own; govax's prompt has no CR LF of its own,
    and `$ ` is written on the last line. DCL's, not EDT's; the oracle drops the
    newline before `$ `.
  - The cases of the probe that are later phases' (WRITE, SHOW, SUBSTITUTE, DELETE,
    the journal) are listed in `TestEDT166Oracle`'s `edt166Theirs`.
- **Status**: open. Phase 167's probe took up line mode's items and Phase 171 the
  journal; Phase 172's probe round (`edt172p.script`, P02 and P03) takes up the buffer
  model's.

### [Phase 167] EDT's line mode

- **Where**: `internal/edt` (`ranges.go`, `line.go`, `buffers.go`);
  `internal/dclcmd/edt.go`. The
  phase is `docs/planning/PHASE-167 - EDT line mode.md`; its probe ran on VMS 7.1
  (`testdata/edt167`), and `internal/edt`'s transcripts hold line mode to it.
- **What**: rules the probe didn't settle, chosen and unconfirmed:
  - **Ranges** (subtask 2): BEFORE at the first line is that line for every command,
    as TYPE shows it (a DELETE BEFORE there would delete it) *(Resolved in Phase 172:
    for DELETE it is no lines, "No lines deleted", P03)*; `+n` and `-n` at a
    range's end count from the current line, not the range's first (only `. THRU +2`
    was tried, where the two are the same) *(confirmed by Phase 172's P03)*; LAST takes no ALL, AND, or comma after it;
    after `TYPE ALL` finding nothing the current line is the range's first, as when it
    finds lines; `/SA` is the shortest `/SAVE`.
  - **Ctrl/C in a long TYPE** (subtask 2): EDT stops after the line it is showing,
    where VMS's stopped in the middle of one. EDT's output waits at the driver's
    output queue (its water marks, 4 KB and 1 KB, govax's) as an image's does, so up
    to a queue's worth of lines still scrolls after the Ctrl/C.
  - **Buffers** (subtask 3): `BUFFER name` takes only the whole word BUFFER; a name
    may be any length (VMS took 42 characters); `= name`, a blank after the `=`, is
    "Invalid buffer name"; a buffer named by a TYPE `/STAY` is made; after CLEAR of the
    buffer LAST would name, LAST is the current line; "Invalid option for that
    command" (no caret) for any qualifier a command doesn't take, as FIND `/STAY`;
    only FIND leaves its match for the next command's string search to begin after
    (any other command's next search begins at the current line's start).
  - **Copying, moving, and deleting** (subtask 4): TO is a whole word; COPY
    `/DUPLICATE:n` of several lines puts the range n times in a row, and `/DUPLICATE:1`
    adds no "1 times"; after a COPY or MOVE of no lines the target is still the
    current line, in its buffer; MOVE's and REPLACE's "String was not found" are said
    as COPY's (alone) and DELETE's (with the current line); `/QUERY` takes any
    shortening of YES, NO, ALL, and QUIT, a Ctrl/C is another answer it can't take,
    and a procedure's end is Q; a range running backwards (`5 THRU 2`, both lines
    there) is no lines for every command but TYPE, as one of numbers naming no lines
    is; REPLACE with no range at `[EOB]` deletes nothing ("No lines deleted", where
    DELETE says "1 line deleted"); a REPLACE of a range not a span (ALL, AND) puts
    the new lines before the line after the last; where lines are numbered up past
    lines with equal numbers (RESEQUENCE `/SEQUENCE:0:0`), every equal line after is
    numbered up.
  - **Search and substitution** (subtask 5): SET SEARCH's words are taken by any
    shortening that names one alone (GEN and EX were tried; CI and DI are words of
    their own) *(Resolved in Phase 172: P04 gave each word's fewest letters, E being
    END and W and D refused)*, INSENSITIVE by any shortening; removing the marks, Ø is O and ÿ y,
    while Æ, Œ, and ß stay letters of their own; every string a range searches for
    (ALL's too) becomes the search string, and so does SUBSTITUTE's given s1; an
    unclosed s2 runs to the line's end, a `;` in it included; a letter after
    SUBSTITUTE and a blank, unless it is NEXT, is "String delimiter must be
    non-alphanumeric"; SUBSTITUTE with no range looks from the line's start, not
    after a FIND's match; `/QUERY`'s N goes on after the whole match, and
    `/NOTYPE` doesn't hide the lines shown while asking; NEXT with nothing ever
    searched for does nothing, the current line kept; besides FIND, only SUBSTITUTE
    NEXT leaves a place for the next search to begin after.
  - **Files** (subtask 6): WRITE, INCLUDE, and PRINT take what their file leaves out
    from the input's name (PRINT's type too: VMS's default for it wasn't seen);
    INCLUDE takes no qualifiers, and a buffer it names that is new is made only once
    the file is read; PRINT expands tabs as TYPE does but doesn't break long lines,
    writes nothing for no lines, and says what EXIT says when its file can't be
    made; RESEQUENCE's fractions in `/SEQUENCE` are read to five places as line
    numbers are, and `/SEQUENCE`'s values for WRITE and EXIT are whole numbers (a
    fraction dropped); a range of lines out of order (AND, commas) is resequenced
    first to last.
  - **Formatting** (subtask 7): FILL's numbering rule (`buffer.FillNumber` and
    `fillParagraph`'s removal of old lines) fits all thirteen fills seen, but where
    no step leaves room for another line it falls back to INSERT's numbering; FILL
    drops a later line's leading blanks and a line's trailing ones before joining
    them, and a line of tabs is no blank line; a range not a span (ALL, AND) is
    filled first line to last as one span; after TAB ADJUST the range's first line
    is current, and the buffer it names is made current; SET TAB takes up to 255,
    as SET WRAP does, and SET WRAP or SET TAB above it is "Numeric value illegal"
    alone.
  - **SET, SHOW, and the display** (subtask 8): the shortest forms Z02 didn't try
    (AU, EN, PR, RE, TEX, a NO word's three letters but NOTA and NOTR, VER for
    VERSION; the entity names W, S, PAR, PAG; the prompt names only whole; SET
    TERMINAL's and SET CASE's words) are chosen *(Phase 172's P04: the prompt names
    whole confirmed, and SET TERMINAL's words taken only whole, every shortening
    tried refused)*; SET PROMPT is kept and shown, but
    line mode still prompts with "*" and the insert state's blanks *(Resolved in
    Phase 172: line mode, the insert state, `/QUERY`, and hardcopy change mode use
    SET PROMPT's strings; see that phase's entry)*; SET ENTITY's
    string is kept as typed (`<CR>` typed is four characters); SET CURSOR with top
    and bottom equal is "Numeric value illegal", and SET LINES's most is the page
    less two; SET MODE CHANGE stays in line mode; SHOW KEY knows only the default
    definitions G01 and the manual's examples show (Phase 170 has the table), and
    DEFINE KEY CONTROL C and CONTROL Y are taken and forgotten; DEFINE MACRO only
    checks its name (Phase 171); HELP says what SET HELP says of a library it can't
    open, the library SYS$HELP:EDTHELP.HLB until Phase 171 provides it; SET HELP's
    missing library is named as parsed, SYS$HELP not translated (VMS showed
    SYS$COMMON:[SYSHLP]) *(Resolved in Phase 171: DEFINE MACRO makes macros, HELP
    reads EDTHELP.HLB, and SET HELP names a library by its full name; the VAX's
    SYS$COMMON is its own system root's)*; a long line breaks with CR LF CR at the terminal's own
    width and at 132, with CR LF at any other SET SCREEN width; Appendix A's 207 and
    221, printed `<I'>` and `<Y'>`, are taken as `<I">` and `<Y">`, its 162 as `<C/>`,
    its XB4 as `<XB4>`; PRINT writes symbols, with the numbers whatever SET NUMBERS
    says; leaving EDT puts the terminal's width back whenever SET SCREEN left
    another.
  - **The oracle** (subtask 9): SET CASE LOWER marks 8-bit small letters as UPPER
    marks 8-bit capitals (Y01 showed only UPPER's); a qualifier may come before a
    command's specifiers for every command that takes one (FILL, INSERT, INCLUDE,
    PRINT, REPLACE, and WRITE were tried or chosen); `TestEDT167Oracle` doesn't
    replay SHOW VERSION, SHOW HELP's translated library, HELP, DUMP, or SET
    TERMINAL/DEVICE_TYPE (its `skip` table says why for each). *(Resolved in Phase
    171 for HELP: Z01's `H /ZZZ` is compared.)*
- **Status**: open.

### [Phase 168] EDT's nokeypad commands and hardcopy change mode

- **Where**: `internal/edt` (`nokeypad.go`, `nkrun.go`, `verbs.go`, `select.go`,
  `tabs.go`, `change.go`); `internal/dclcmd/edt.go`. The phase is
  `docs/planning/PHASE-168 - EDT nokeypad commands.md`; its probe ran on VMS 7.1
  (`testdata/edt168`, four captures), held by `internal/edt`'s `TestProbeSessions`
  and multitest's `TestEDT168Oracle`.
- **What**: differences from VMS 7.1's EDT, and rules chosen and unconfirmed:
  - **PASTE at `[EOB]`** (Y04, Z04): the paste's last, partial line is numbered
    after the buffer's last line. VMS left that line's number unset (the runs
    showed 1159131213.58095 and 0.00002, from whatever was in memory), which govax
    doesn't copy; both tests put govax's number in place of VMS's and compare the
    rest.
  - **DEFK and HELP read a line, not a key**, until Phase 169 gives EDT key reads:
    the line's first character is the key, an empty line Return, and the rest is
    typed ahead for the next `C*` prompt. *(Resolved in Phase 169: at a terminal
    they read a key.)* HELP's pages are line mode HELP's message
    until Phase 171 gives it the help library, nor does leaving HELP write VMS's
    sequence (`<SI><ESC>G<ESC>H`). X01, Y06, and Z06 are listed as differing.
    *(Resolved in Phase 171: hardcopy HELP writes the VT52 diagram and the keys'
    pages in Y06's and Z06's layout, with VMS's sequences; their text is govax's,
    so Y06 and Z06 still differ.)*
  - **CHANGE at a VT100 or VT52** is "Unrecognized command" until Phase 169 gives
    the screen; only hardcopy change mode runs. *(Resolved in Phase 169 for a VT100
    under SET NOKEYPAD; keypad mode is Phase 170's, and a VT52 is still refused.)*
  - **Words**: D, R, CUT, and APPEND with W going forward from the blanks after a
    word start at the cursor (from inside a word they take the whole word, Z01);
    backward from inside a word they take from the word's start to the cursor.
  - **KS** with no PASTE before moves back one; the one more it goes back after a
    PASTE with a break is for any break, not only one at the end (Z03 can't tell).
  - **`^c`** for a digit or sign is c less 64, as for `?` and a NUL (Z05).
  - **The parser**: what follows a top-level `)` is ignored; an error inside a
    repeat group stops it before any of it runs; a bad name after `=` is "Invalid
    subcommand".
  - **Entities**: V's column counts characters, not display columns *(on the
    screen, Phase 169 made it the shown column, from its L02; hardcopy change mode
    still counts characters)*; EL from the
    last terminator goes to `[EOB]`; BPAGE errs only from the top.
  - **The column back from line mode** is lost when a line mode range reached the
    buffer's end (seen for TYPE only); each buffer keeps its own column.
  - **S and SN**: with no search string the empty string is found at the line's
    end; each search of a count starts one past the cursor.
  - **Others**: SELECT's line mode range stays active; TAB's count under SET TAB
    repeats it; SET SCREEN under HCPY writes no sequence in line mode either, and
    leaving EDT at a hardcopy terminal writes none; SHOW KEY's preset keys come
    back with SET TERMINAL VT100 as the defaults.
- **Status**: open.

### [Phase 169] EDT's screen

- **Where**: `internal/edt` (`screen.go`, `screenrows.go`, `screenmode.go`);
  `internal/dclcmd/edt.go`; corevms's key reads and `WriteOutputRaw`. The phase is
  `docs/planning/PHASE-169 - EDT screen.md`; its probe ran on VMS 7.1
  (`testdata/edt169`, three captures of screen pictures), held by multitest's
  `TestEDT169Oracle`, which lists the cases that differ.
- **What**: differences from VMS 7.1's EDT, and rules chosen and unconfirmed:
  - **The window's rule** (Decision 2) is applied after each command line, and
    after each command while TOP's hold lasts *(Phase 172's P08, BR then `-L` and
    `+L` near the window's ends and a wrapped line's `-L`, matched VMS)*: what five lines of the probe show,
    two of them typed under the hold. C07's `-L` within a wrapped line scrolled
    three rows where the rule scrolls one, which no rule from the run explains.
    What ends TOP's hold beyond a move past the window (REF, EXT, a scroll down)
    is unconfirmed: govax ends it whenever the window moves.
  - **SHOW BUFFER's count of lines read**: on the screen VMS's EDT reads further
    ahead than govax (44 lines for a window of 22), by a rule the run doesn't
    show. *(Phase 172's P07, in a buffer of 200 lines, windows of 22: VMS 44 at
    line 1, 44 at line 21, 64 at line 51, 111 at line 111, 199 at the end; govax
    22, 22, 51, 111, 199. No rule found; still open.)*
  - **The driver's Cancel and Interrupt notices** at EDT's key read: VMS's began
    with CR or CR LF by a rule the run doesn't show (CR with a line typed, CR LF
    at an empty one), and ended with CR LF. *(Phase 172's P05 and P10: CR at an
    empty command line and with a FIND string typed, CR LF with a nokeypad command
    typed; the notice itself `ESC 7`, the word in reverse video, `ESC 8`. No rule
    found; still open.)* govax's driver begins by its cursor's
    column and leaves a blank row after. Only the rows before EDT's redraw differ,
    and govax doesn't copy VMS's rows a row off after them (Decision 14).
  - **Drawing**: govax draws the rows that differ, and scrolls with the region;
    it never uses a VT102's insert and delete line, so SET TERMINAL EDIT changes
    nothing drawn (VMS used them, on the probe's VT100 too). The screen is
    written unformatted (`IO$M_NOFORMAT`); VMS's EDT ends its rows with CR LF
    instead, and its driver wrapped a long line of EXT's output by its own count
    of the columns, escape sequences counted, where govax's isn't wrapped.
  - **Lines**: a symbol (`<ESC>`) the diamond or the left edge cuts is blanks;
    a symbol is broken across a wrapped line's rows; SHL and SHR don't shift
    lines under NOTRUNCATE. On the screen V's column within a tab or a symbol
    lands on that character.
  - **The command line**: an escape sequence other than an arrow's (a keypad
    key's) does nothing there; any key, Ctrl/C and Ctrl/Y too, ends "Press
    return to continue". DEFK's and HELP's prompts go on the message row.
    *(Resolved in Phase 170: DEFK and HELP on the screen are Ctrl/K's dialogue
    and the keypad diagram, as VMS's.)*
  - **Settings given with EXT**: SET KEYPAD, and SET TERMINAL VT52 or HCPY, take
    effect at the next CHANGE. *(SET KEYPAD and NOKEYPAD resolved in Phase 170:
    they switch the screen's mode at once, as P01 showed.)* SET CURSOR typed with its top equal to its bottom
    is refused, as the manual says, though SET LINES can pull it to 7:7.
  - **Leaving**: after a Ctrl/C read on the screen, QUIT's and EXT EXIT's leaving
    begins with CR LF (M01, C05); after EX govax writes CR (unconfirmed).
  - **Sizes**: the window follows a terminal resized under EDT (the page less two
    rows, SET CURSOR pulled in), where VMS's EDT reads the page once. At a
    terminal neither 80 nor 132 columns wide EDT sends no DECCOLM, and the screen
    is the narrower of SET SCREEN and the terminal (Decision 12).
- **Status**: open.

### [Phase 170] EDT's keypad mode

- **Where**: `internal/edt` (`keypadmode.go`, `keypad.go`, `keys.go`,
  `prompts.go`, `defk.go`, `keypadhelp.go`); `internal/termscript/edtkeys.go`. The
  phase is `docs/planning/PHASE-170 - EDT keypad mode.md`; its probe ran on VMS 7.1
  (`testdata/edt170`, four captures), held by multitest's `TestEDT170Oracle`,
  which lists the pictures that differ and why.
- **What**: differences from VMS 7.1's EDT, and rules chosen and unconfirmed:
  - **Line mode's prompt after Ctrl/Z**: VMS's came as LF and `*` with no CR (its
    driver's count of the columns, escape sequences counted, said the cursor was
    at the left edge), and QUIT then left VMS's page a row further up than
    govax's, whose prompt has its CR (I01, I02, Z01, Z02, E01).
  - **The driver's Ctrl/T line** (SET CONTROL=T) at EDT's key read: VMS's was
    written over the cursor's row after a CR, govax's goes on a row of its own;
    its values are each system's own (Z02). The Cancel notice is Phase 169's.
  - **HELP**: the keypad diagram, the pages' titles, and their layout are VMS's;
    the control keys' list and every page's text are govax's own words, from the
    EDT Reference Manual's descriptions, not VMS's help. The titles of the
    control keys other than CTRL/A (the manual's names), of the minus, comma, and
    period keys' pages, and what a key with no page does (nothing) are
    unconfirmed. *(Phase 171: the pages and the diagram are EDTHELP.HLB's KEYPAD
    topic, and a key with no page is `No help available for that key`, as in
    hardcopy change mode; see that phase's entry.)* After HELP the scrolling region stays the whole page until a
    scroll needs it, as VMS's pictures show; when VMS sets it again is
    unconfirmed.
  - **Rules no probe case reached**, chosen: GOLD or RESET inside a longer
    definition is "Invalid subcommand" after the commands before it ran
    *(confirmed by Phase 172's P06 for GOLD; RESET's is "Invalid entity", as
    govax's was)*; a character typed while a definition waits goes in, the
    definition still waiting *(Resolved in Phase 172: the definition runs, then
    the character goes in, P06)*; Ctrl/C at a prompt or at either of Ctrl/K's
    requests cancels the key, as Ctrl/U does *(Resolved in Phase 172 for a
    prompt: the next key is thrown away with "Aborted by CTRL/C", P05; Ctrl/K's
    requests unconfirmed)*; prompts after one a keypad key ended are still asked;
    a key DEFINE KEY made ADV or BACK, ending a prompt, sets the direction;
    in Ctrl/K's definition, GOLD ENTER puts in SUBS's definition, and GOLD
    DELETE or GOLD and a character put in the character. Ctrl/X does Ctrl/U's
    work (D01); a CONTROL X DEFINE KEY has defined runs its own definition.
  - **SR with no select range** is the search string when the cursor is where
    the last search left it, for every verb that takes SR (CHNGCASE's chart and
    SUBS showed it; the others unconfirmed). FNDNXT with no search string finds
    the empty string at the cursor's line's end (F01, at a line's start; other
    places unconfirmed). UND C, W, and L settle the window as if the cursor were
    at the end of what they put back (G01 showed UND L).
  - **termscript's EDT key names** are a mode (SET KEYNAMES EDT), since FIND,
    HELP, and SELECT are also the LK201's keys.
- **Status**: open.

### [Phase 171] EDT's startup files, macros, journal, and HELP

- **Where**: `internal/edt` (`startup.go`, `files.go`, `line.go`, `settings.go`,
  `change.go`, `help.go`, `keypadhelp.go`); `internal/dclcmd/edtfiles.go`;
  `internal/dclshell/commandio.go`; `internal/bootdata/files/edthelp`. The
  phase is `docs/planning/PHASE-171 - EDT startup macros journal help.md`; its probe
  ran on VMS 7.1 (`testdata/edt171`, four captures), held by `internal/edt`'s
  `TestStartupProbe` (the startup cases, byte for byte) and multitest's
  `TestEDTStartupFiles`, `TestEDTStartupBytes`, and `TestEDT171Oracle` (every
  case, HELP's by their layout).
- **What**: differences from VMS 7.1's EDT, and rules chosen and unconfirmed:
  - **A SET COMMAND loop** (subtask 2, Decision 3): VMS's EDT reads a startup file
    that names itself with SET COMMAND again until Ctrl/Y (C14). govax's EDT runs
    in DCL's process, where a loop that reads nothing never sees the Ctrl/Y, so a
    session's startup files stop after 64 transfers, with govax's
    `%EDT-E-CMDLOOP, too many SET COMMAND transfers, the startup file ended`.
  - **Startup files' rules no probe case reached** (subtask 2), chosen: a
    `/COMMAND` file that is there but can't be read is `Command file could not be
    opened` (INCLUDE's word) with its name, RMS's reason, and EDITORABO; a missing
    input under `/NOCREATE` ends EDT before the startup file; EXIT in a startup
    file ends EDT as QUIT does, once the start is shown; an error with no caret
    (a string not found) shows the current line, as at the prompt; SET VERIFY
    writes a bare INSERT's text lines as it reads them; SET MODE CHANGE in a
    procedure leaves EDT in line mode; the start shows the current buffer's
    current line, whichever buffer the file left current; SET COMMAND with no
    file is `Invalid string` at the prompt too; the default of EDTSYS's name
    alone is `SYS$LIBRARY:.EDT` (no file named so in another directory was
    tried).
  - **`!` comments** begin at a `!` outside a string at the prompt and in EXT's
    commands, as in a startup file (the manual and C13 show them only there).
    *(Confirmed at the prompt by Phase 172's P09.)*
  - **A macro that calls itself** (subtask 3, Decision 5): VMS's EDT faults
    (`%SYSTEM-F-OPCDEC`, M11) and ends. govax's runs macros at most 64 deep, then
    says `%EDT-E-MACRODEPTH, macros nested too deeply` (govax's), stops every macro
    running and the rest of the line, and goes on at the prompt.
  - **Macros' rules no probe case reached** (subtask 3), chosen: CHANGE in a
    macro says `Change mode can be entered only from a terminal` *(confirmed by
    Phase 172's P09)*; CLEAR MAIN and CLEAR PASTE delete a macro of that name
    *(Resolved in Phase 172: they empty the buffer and the macro stays, P09)*; a macro whose buffer is changed as it
    runs reads on from its buffer's current line wherever the change left it.
  - **The journal's screen records** (subtask 4, Decision 6): VMS's EDT gathers the
    screen's keys into records of 20 bytes and holds back the rest, so that a lost
    session's last keys aren't in its journal (edt171b's R06). govax writes each key
    as a record of its own as it is read, losing nothing; its records' lengths are
    govax's.
  - **The journal's rules no probe case reached** (subtask 4), chosen: a read
    Ctrl/C cancelled, or Ctrl/Y interrupted, is an empty record; a journal that
    can't be made is `%EDT-F-OPENOUT` with RMS's reasons, and EDT ends; a record that
    can't be written later is passed over; a journal beside a host default directory
    is a host file.
  - **`/RECOVER`'s rules no probe case reached** (subtask 5), chosen: a replayed
    EXIT, like QUIT (R05), is written with an empty line after it and not done;
    SUBSTITUTE's count isn't shown for a startup file's or a macro's SUBSTITUTE
    either, as a replay's isn't (R01, R08); at the end of a replay on the screen EDT
    leaves the screen as EX does and enters it again (VMS's bytes differ, its
    picture the same: R06); a journal's key cut inside an escape sequence is joined
    to the next record's bytes; `$STATUS` after a missing journal's OPENIN is
    `%X1085109C`, the input's OPENIN (R03's was hidden).
  - **EDTHELP.HLB's text** (subtask 6, Decisions 8 and 10): the topics and their
    tree are VMS's (edt171c's LIBRARY/LIST and H02 to H04); the text is govax's own,
    from the EDT Reference Manual, so HELP's output differs from VMS's in its words
    and its number of lines. The keys' subtopics under KEYPAD VT100 (PF1, KP7,
    CTRL-A, ...) are govax's; VMS's KEYPAD VT100 lists no subtopics.
  - **HELP's rules no probe case reached** (subtask 6), chosen: on the screen, a
    character with no page is `No help available for that key` (hardcopy's, Y06),
    and a typed digit or minus sign `That key is not definable`; RETURN with no
    diagram writes the message again; hardcopy HELP with a library that has no
    diagram writes the message in its place; a keypad key's two parts in hardcopy
    have two empty lines between them; HELP words with a comma in the first are
    `Sorry, no documentation on` them.
  - **The screen's output rules no probe case reached** (subtask 7), chosen:
    several lines SET VERIFY writes as a macro runs on the screen each overwrite
    the command row, as M10's one did; a COMMAND's output in keypad mode leaves
    the window as it stood until RETURN, as EXT's did in nokeypad mode (M07).
  - **A verb and a semicolon** (subtask 7): VMS 7.1's DCL showed `INSERT;A` as
    IVVERB with `\INSERT\` (edt171b's J01), and govax's segment stops at the
    semicolon too. Whether a verb DCL knows runs with a semicolon after it
    (`SHOW;TIME`) is unconfirmed; govax parses it as before.
- **Status**: open.

### [Phase 172] EDT's milestone and close-out

- **Where**: `internal/edt` (`settings.go`, `screen.go`, `keys.go`);
  `internal/dclcmd/edt.go`; the oracles in `internal/multitest`. The phase is
  `docs/planning/PHASE-172 - EDT milestone.md`; its probe of the rules below is
  `testdata/edt172`'s `edt172p.script`.
- **What**: the EDT program's open items, gathered (the entries of Phases 166 to 171
  above have the detail), and the phase's own rules:
  - **SET PROMPT** (subtask 3): LINE, INSERT, INSERTN, QUERY, and HCCHANGE are
    the prompts of line mode, the insert state, `/QUERY`, and hardcopy change mode.
    Each is written after the read's CR, a CR LF at the string's start dropped
    (the manual: a string without the pair gets it at its beginning), so a string
    with the pair and one without give the same bytes. A string is kept as typed
    (`<CR>` typed is four characters, as SET ENTITY's). The caret under an error
    still counts the prompt as one column. The insert prompt isn't changed for
    large line numbers (the manual says it is, without the rule). KEYPAD's and
    NOKEYPAD's prompts are kept and shown, not used: the manual warns that a
    prompt moving the cursor confuses the screen. *(P01 confirmed the prompts'
    bytes and a string kept as typed, and showed SHOW PROMPT giving `<CR><LF>`
    before a string SET PROMPT gave, and SET PROMPT's unknown name as "Invalid
    value in SET command"; both fixed. A string typed with a real CR LF at its
    start, kept without a second pair, is the manual's rule, untried.)*
  - **SECT scales with the screen** (Phase 169's Decision 12, the author's
    choice): it moves 16 lines for every 22 of the window (20 at 30 lines, 34 at
    50), where VMS's EDT moves 16 at any size. A choice, kept.
  - **A bare EDIT runs EDT** (subtask 7): on VMS a bare EDIT runs EVE (TPU), the
    DCL Dictionary's default, and EDT only through a symbol (`EDIT :== EDIT/EDT`);
    govax has no EVE. A choice, kept; `SET EDITOR/DEFAULT=HOST` gives the host
    editor.
  - **Deviations kept** (A.1), each in its phase's entry: DCL's prompt without
    VMS's CR LF before it (166; DCL's, not EDT's); Ctrl/C in a long TYPE stopping
    after a whole line (167); line mode's prompt after Ctrl/Z with its CR (170);
    the journal's screen records a key each (171); a SET COMMAND loop and a macro
    calling itself stopped at 64 (171); EDTHELP.HLB's text govax's own (171).
  - **The probe round** (A.4): `edt172p.script` takes the unconfirmed rules a
    short script can settle: SET PROMPT's bytes (P01, above); INSERT's numbers
    past 0.01 and after a line with more places (P02, 166); a range moved into
    itself, `+n` at a range's end, and BEFORE at the first line with DELETE
    (P03, 166 and 167); SET SEARCH's, SET TERMINAL's, and SET PROMPT's shortest
    forms (P04, 167); `^M` in FIND's string and a string Ctrl/U cancelled (P05,
    170); GOLD and RESET inside a longer definition, a character typed while a
    definition waits (P06, 170); SHOW BUFFER's read-ahead on the screen (P07,
    169); the window's rule near its ends and C07's `-L` (P08, 169); `!`
    comments at the prompt, CLEAR of a macro's buffer, and CHANGE in a macro
    (P09, 171); the Cancel notice's CR or CR LF (P10, 169). The rest of the
    phases' unconfirmed rules stay listed in their entries.
  - **A form feed at a /NOFORM terminal** (the milestone's L01, not EDT's): VMS's
    terminal driver writes a form feed to a terminal without TT$M_MECHFORM (a
    VT100's default, SET TERMINAL/NOFORM) as line feeds, as the DCL Dictionary's
    SET TERMINAL /[NO]FORM says; govax's driver (`corevms`'s output queue) sends
    the form feed, as both do under /FORM. The probe `edt172f.script` (F01) wrote
    a file of records A, FF, B, FF C, FF, FF, D and typed it: each form feed became
    a LF, b LFs with one CR between, `a CR b`. At a page of 24, a TYPE right after
    a prompt gave 0+3, 20+2, 20+3, 20+3, and a second TYPE 16+4, 20+2, 20+3, 20+3;
    WRITE SYS$OUTPUT FF 20+1, and "X" FF "Y" 20+2; at a page of 10, 4+2, 4+4, 8+1,
    8+1. No rule of the page length and the lines written fits them all, so the
    driver is unchanged; `TestEDT172Milestone` compares L01 without govax's form
    feeds, and `TestEDT172FormFeeds` lists F01 as differing. Open. *(Resolved in
    Phase 178: a+b is the page length less the rows moved down since the page's
    top, each record's leading LF counted, as testdata/xch178 showed; govax sends
    that many line feeds, then the CR. Where VMS's CR falls among them is the
    Phase 178 entry's.)*
  - **The probe's run** (subtask 10): P01, P03, P04, P05, P06, and P09 showed
    rules VMS has differently, each fixed and marked in its phase's entry above
    (SHOW PROMPT and SET PROMPT's message; DELETE BEFORE at the first line; SET
    SEARCH's and SET TERMINAL's shortest forms; `^M` in a search string matching a
    line's end, and the key after a Ctrl/C at a prompt; a character typed while a
    definition waits; CLEAR PASTE of a macro). P02, P08, and parts of P03, P04, P06,
    and P09 confirmed govax's rules. P07 (SHOW BUFFER's read-ahead) and P05's and
    P10's Cancel notice found no rule, and stay open. *(Partly resolved in Phase 190:
    the notices' rule found from testdata/get190's G26 and mu151's T08 and D04: at
    the left margin a notice starts with the carriage return a line read's Return
    left owed, if one is, and with nothing otherwise, and its blank row after is
    owed to the next record or DCL's prompt; edt169c C05's picture 7 now matches
    VMS. Its pictures 4 and 11 still differ.)*
- **Status**: open: the read-ahead and the Cancel notice above (the form feed resolved
  in Phase 178); the rest of the phases' unconfirmed rules stay listed in their entries.


## The design of govax

### [Phase 145] The system loop and shutdown (the multiuser program)

- **Where**: `cmd/govax/multiuser.go`, `shutdownsignals.go`; `internal/corevms/shutdown.go`,
  `termobj.go` (`BecomeJobController`), `lend.go` (`Park`); `internal/dclshell/runsystem.go`,
  `shutdown.go`. The phase's decisions are `docs/planning/PHASE-145 - the system loop.md`.
- **What**: the rules below are govax's choices. VMS's own shutdown is SHUTDOWN.COM, a
  command procedure with timed warnings that govax doesn't imitate, and no probe could
  run a multiuser system on the author's VAX.
  - **JOB_CONTROL** is process 1 renamed, hibernating for good, with no terminal; the job
    controller's work is Go code. VMS's JOB_CONTROL is a process of its own, which wakes
    to create logins and run queues. Its priority and quotas are process 1's.
  - **The console's LOGOUT** asks "This will shut down the system and log out n users.
    Shut down? (Y or N) [N]:", counting every interactive job, the console's included,
    then, with batch jobs executing, single-user govax's question about them. VMS's LOGOUT
    at OPA0 logs the operator out and nothing more.
  - **The notice** `%GOVAX-I-SHUTDOWN, the system is shutting down`, and the order: the
    other sessions, the batch jobs, the other processes, SYS$MANAGER:SYSHUTDWN.COM run by
    process 1 as SYSTEM, the console session last. The sessions are deleted with no
    LOGOUT report and the final status they had. Each group has 10 seconds of the host's
    time before what is left is deleted at once.
  - **The end of the console's input** and **SIGTERM or SIGHUP** shut down without
    asking; a second signal exits at once with status 1. In single-user govax a signal
    stops a running program as Ctrl/Y does, even with SET NOCONTROL=Y, and a procedure
    with ON CONTROL_Y goes on until its command ends. On Windows, Go reports a closed
    console window as SIGTERM; that path isn't tested.
  - **The refused commands** (`%GOVAX-E-NOTMULTI`): ASM, DEBUG, INITIALIZE/MEMORY,
    INITIALIZE/VAX, SET QUANTUM, RUN/DEBUG, in every session until Phases 146 and 149
    decide which belong to the operator. An image linked /DEBUG runs without the debugger.
    *(Phase 146 decided the others, below; these stay refused until Phase 149.)*
    *(Resolved in Phase 149 for DEBUG and RUN/DEBUG: a process's own debugger runs the
    image, an image linked /DEBUG among them.)*
  - **The capacity check** counts a session as a new process's S0 pages and one more for
    its CLI, and refuses to start when the users and the console don't fit.
- **Status**: open. Kept: govax's own design, not VMS's (JOB_CONTROL in Go, a shutdown in
  place of SHUTDOWN.COM's), which no probe would change. *(Phase 184 added SYSMAN's
  SHUTDOWN NODE, with VMS's timed warnings and last lines; the console's LOGOUT and the
  signals stay govax's. See "[Phase 184] SHUTDOWN NODE".)*

### [Phase 146] Commands in Go in a multiuser system

- **Where**: `internal/dclshell/cmdyield.go`, `offload.go`, `operator.go`, `sessionio.go`,
  `spawnhost.go`; `internal/rms/yield.go`; `internal/console/multiuser.go`;
  `internal/corevms/interactive.go` (`startLogin`). The phase's decisions are
  `docs/planning/PHASE-146 - commands in Go.md`.
- **What**: the rules below are govax's choices. On VMS these commands are images, which
  the scheduler shares the CPU among as it does any image; govax's are Go code, which runs
  while the machine stands still. No probe could run several users on the author's VAX.
  - **Yield points.** A long command gives the CPU up only at the points in its loops
    where govax has put a yield point, after `vax.command.slice` milliseconds (on the
    instruction-count clock, every 64th point), and only when another process is
    computable. A slice counts as a quantum: the next choice of a boosted process lowers
    its priority by one. Between yield points, the command holds the CPU however long a
    single step takes.
  - **Offloaded compiles.** FORTRAN and PLI compile on the host while the process waits in
    LEF; the time is charged to no process. A Ctrl/Y is acted on after the compile, and a
    deleted process's compile runs on in the background until it next needs a file.
  - **The operator's commands** (`%GOVAX-E-NOTOPER, !AS is the operator's: give it at the
    console`): SET DEBUG, PRINT, SET RADIX, and SET EDITOR, refused in every session but
    the console's. The console session alone is the operator, not its subprocesses and
    not a user who holds OPER. SET VERBOSE is each session's own.
  - **The host** (`%GOVAX-E-NOTREMOTE, !AS is not available on a remote terminal`): a
    multiuser system always requires SYSPRV for host files and programs, and refuses
    SPAWN/HOST and EDIT at every terminal but the console. A SPAWN/HOST/NOWAIT program's
    output appears only at its owner's commands and prompt, and the program is killed when
    its owner's process ends.
  - **A session's base priority** is its account's, set when the job controller logs it
    in. VMS's LOGINOUT sets it with `$SETPRI` from the UAF; the exact moment, and whether
    the creation's boost applies, weren't probed.
- **Status**: open. Kept: what follows from govax's commands being Go code rather than
  images; a session's base priority is in the Phase 151 entry's list.

### [Phase 147] SSH logins (the multiuser program)

- **Where**: `internal/sshline` (`server.go`, `hostkey.go`), `internal/breakin` (since Phase 180);
  `internal/corevms/remotelogin.go`, `sysgen.go`, `getsyi.go`. The phase's decisions are
  `docs/planning/PHASE-147 - SSH.md`.
- **What**: VMS reaches its users through terminal lines and LOGINOUT's `Username:` and
  `Password:` dialogue; govax reaches them through SSH, which VMS 7.x doesn't have. The
  rules below follow the *Guide to System Security* (section 5.7) where it speaks, and are
  govax's choices, or unconfirmed, where it doesn't.
  - **Break-in evasion.** LGI_BRK_LIM, LGI_BRK_TMO, and LGI_RETRY_LIM have the guide's
    defaults (5, 300 seconds, 3). LGI_HID_TIM's default, 300 seconds, is unconfirmed: the
    guide gives none. A failure's source is the client's address and the username. VMS
    counts failures for unknown usernames only for alarms; govax counts them per address
    toward evasion as well, and their evasion refuses the whole address. LGI_BRK_TERM,
    LGI_BRK_DISUSER, security alarms, and SHOW INTRUSION are not provided; the database is
    lost at shutdown. *(Security alarms resolved in Phase 150: the start of an evasion, and
    each login it refuses, is a SECURITY alarm from AUDIT$SERVER at the operator terminals.
    The rest stay govax's choices.)* *(SHOW INTRUSION and LGI_BRK_DISUSER resolved in Phase
    184: SHOW INTRUSION and DELETE/INTRUSION_RECORD show and clear the database, and
    `vax.sysgen.lgi_brk_disuser` is LGI_BRK_DISUSER.)*
  - **The account checks.** An account with no password, and one with AUTOLOGIN, may not
    log in over SSH (AUTOLOGIN from AUTHORIZE's description of the flag, unconfirmed by a
    run). PWD_EXPIRED is not enforced. *(Resolved in Phase 153: an expired account and
    PWD_EXPIRED are refused; an expired password is changed at the session's terminal.)*
  - **The listener's limits** are govax's: one try at a time, across the server; 2 seconds
    before a failure's reply; 60 seconds from connection to login; 10 connections not yet
    logged in, 3 from one address.
  - **Closing.** A logged-in client is asked every 30 seconds whether it is still there,
    and its connection is taken as lost (a hang-up) after 3 intervals unanswered.
    `vax.multiuser.idle` closes a session that has had a read waiting at its terminal,
    with no key typed, for that many minutes, with `%GOVAX-W-IDLE` and a hang-up, after a
    warning one minute before (`%GOVAX-W-IDLEWARN`). VMS has no idle timeout of its own.
  - **EDIT at an SSH terminal** runs the host editor on a host pseudo-terminal the
    session relays, for an account the host's gate lets through (SYSPRV), and not on
    Windows. VMS's EDIT is EDT or TPU, at the terminal itself.
  - **No disk quotas** (the phase's security review). VMS limits each user's blocks on a
    volume with quota files (DISKQUOTA); govax has none, so any user may fill a volume
    others write to. *(Resolved in Phase 164: a volume with QUOTA.SYS has its quotas
    kept as VMS 7.1 kept them, managed with SYSMAN or DISKQUOTA; see the Phase 164
    entry.)*
- **Status**: open. Kept: SSH is govax's own way in, with no VMS rule to probe;
  LGI_HID_TIM's default and the counting of unknown usernames are in the Phase 151 entry's
  list.

### [Phase 96] RAM disks beside DECram

- **Where**: `internal/rms/ramdisk.go`, `internal/dclcmd/ramdisk.go`, `mount.go`, and `device.go`, ods2's
  `diskimage/memory.go`; `docs/planning/PHASE-96 - RAM disk.md`, A.4.
- **What**: govax's RAM disks take DECram's device names (MDcu) and DT$_RAM_DISK (58), but the simh VAX has no
  DECram, so no probe settled anything else; this is govax's own design. Unconfirmed against DECram:
  - **SHOW DEVICE** names the type `RAM_DISK`, from the symbol's name; DECram's name for it is unknown. `/FULL`'s
    "Host memory in use" and "RAM disks total" line is govax's own.
  - **DEVCHAR** is an ordinary disk's (FOD, DIR, RND, AVL, SHR, IDV, ODV, and MNT while mounted); DECram may set
    others.
  - **MOUNT**: a later mount with another label is `%MOUNT-F-INCVOLLABEL`, MOUNT's rule for any disk; an MD unit not
    defined is `%SYSTEM-W-NOSUCHDEV`, SS$_NOSUCHDEV's own severity, as DECram's MOUNT words it unknown.
  - **Defining one**: DEFINE/DEVICE makes it (DECram has its own utility, DECRAM or SYSGEN CONNECT), with CMKRNL,
    the CONNECT's privilege; the first MOUNT initializes it, where on VMS INITIALIZE does. The total limit
    (`vax.ramdisk.limit`) and the `%VAX-` messages are govax's.
- **Status**: kept; govax's own design, there being no DECram to probe.

### [Phase 140] CPU time accounting beside VMS's

- **Where**: `internal/cpu/busy.go` (the busy-time meter), `internal/corevms/showsys.go`
  (`accountTime`, `NullTime`), `internal/corevms/idle.go` (`idleNap`).
- **What**:
  - **CPU time is measured, not sampled.** VMS adds a 10 ms tick to the process the clock
    interrupted (*VAX/VMS Internals and Data Structures*, 11.2.1). govax charges the time
    instructions ran: with the host's clock, the host's time inside a run; on the
    instruction-count clock, a millisecond an instruction (STARTUP.COM's `SET QUANTUM 1`),
    so a program's figure there is its instruction count, not what a VAX would have taken.
  - **Interrupt service is charged to the current process.** VMS charges no process for a
    tick taken on the interrupt stack.
  - **Commands that are Go code charge no process.** DIRECTORY, MACRO, LINK, a compiler, and
    the rest of DCL's own work are images on VMS, charged to the process that runs them. In
    govax their time is the null process's, as is a host program's (SPAWN/HOST, EDIT's
    editor): there is no VAX CPU time to measure, and the host's time would be every moment
    that passed. A batch job's CPU limit so counts the images it runs and not its commands.
  - **A waiting process's retries are its CPU time.** A process that waits with nothing due
    to end the wait is made to try its service again: a few instructions every 2 ms with the
    host's clock, and without a pause on the instruction-count clock, where a wait is
    counted in instructions. VMS charges a waiting process nothing.
  - **The null process is not a process.** It is a record with VMS's name, index, and
    priority, and its time is the uptime less what processes were charged; it has no PCB a
    program could find, and SHOW SYSTEM leaves it out, as VMS 7.1's does.

### [Phase 179] The web terminal's units and the server's rules

- **Where**: `internal/corevms/interactive.go` (`WebController`, `SetWebUnits`, `freeUnit`,
  `maxTerminalUnits`), `internal/webline/server.go`'s `originAllowed`, and
  `cmd/govax/multiuser.go`'s `maxMaxUsers`; `docs/planning/PHASE-179 - web terminal plan and
  server.md`, Decision 6 and A.11.
- **What**: govax's choices, which no manual or probe settles:
  - **TTW**: a web login's unit is `TTWn:`, numbered from 0; SSH's are `TTA0:` to `TTV7:`,
    8 to a controller as a DZ11's are. A VMS system has no web terminals; LAT's `LTAn:`
    and telnet's `TNAn:` are the nearest kin, and a later phase may name web lines as one
    of those. *(Confirmed by the author, 2026-12-14: web lines are TTW.)*
  - **One limit**: `vax.multiuser.maxusers` limits SSH's and the web's logins together
    (IJOBLIM is maxusers + 1, the console's session included), as VMS's IJOBLIM limits a
    system's interactive jobs whatever their terminals; its largest value is 176, the
    units TTA0: to TTV7: hold.
  - **A missing Origin**: an upgrade without an Origin header isn't from a browser, so no
    page can be behind it, and it is allowed (it must still log in through the dialog).
- **Status**: open.

### [Phase 180] The web terminal's login dialog

- **Where**: `internal/logindialog` (`dialog.go`, `hardcopy.go`), `internal/webline/dialog.go`,
  `internal/breakin/checker.go`; `docs/planning/PHASE-180 - web login dialog.md`, S.6 and
  Decisions 2 and 7 to 10. The dialog's bytes are held to VMS 7.1's at the simh VAX's console
  (`testdata/web180`, `testdata/web180b`) by webline's `TestWeb180Oracle`,
  `TestWeb180bOracle`, and `TestConn177Oracle`; what follows is what the records don't settle,
  or where a web line differs by design.
- **What**:
  - **The end of a dialog hangs up**: at VMS's console a dialog that ends without a login
    (LGI_RETRY_LIM failures, a timeout, Ctrl/Z, a failure's wait left unanswered) leaves the
    terminal with no dialog; a web line, a remote line, is hung up, as VMS hangs up a dialup
    line (Decision 7). Before its first Return a connection waits `LoginGrace` (60 seconds)
    and is closed with nothing written (Decision 2); once begun, a dialog may hold its
    connection 5 minutes at most (`maxDialog`).
  - **No terminal inquiry**: VMS asks a terminal its type and size after the password (DA,
    and the cursor sent to 255,255 and asked where it is); the web line knows both, and the
    dialog ends at the password's CR LF (Decision 3).
  - **No LOGIN qualifiers**: `/CLI`, `/COMMAND`, `/DISK`, and the rest after a username are
    all "Unrecognized qualifier" (Decision 9).
  - **Unconfirmed**: `Truncation` for a username of more than 32 characters (the records
    have 26 without it and 70 with it); the username's line takes 255 characters; control
    keys at `Username:` other than DEL, Ctrl/U, Ctrl/R, Ctrl/Z, Ctrl/C, and Ctrl/Y are
    dropped; DEL at an empty line does nothing; Ctrl/Z after DEL closes the erasure with
    `\` before `*EXIT*`; Ctrl/R at `Password:` writes the prompt again; keys typed during a
    password's check are type-ahead after a login and dropped after a failure; with no
    SYS$ANNOUNCE the start is `<BEL><LF><CR><LF><CR>Username: `; a failure's wait for
    Return ends after LGI_RETRY_TMO (it ended silently by 90 seconds).
    *(Phase 211, subtask 18b, `testdata/tty211`'s U01 to U99. Confirmed: `Truncation` at 33
    characters and not at 32; DEL at an empty line does nothing; Ctrl/Z after DEL closes the
    erasure first. Changed to VMS's: the username's read edits its line, on a terminal that
    can't erase: Ctrl/A, Ctrl/D, Ctrl/F, Ctrl/H, a line feed, a tab, Ctrl/X, and escape
    sequences do what the terminal driver's line editing does, each with the echo that VMS
    wrote (`logindialog/hardcopy.go` lists them); Ctrl/B, Ctrl/K, Ctrl/L, Ctrl/N, Ctrl/O,
    Ctrl/T, Ctrl/V, and Ctrl/W do nothing. At `Password:`, Ctrl/R writes nothing, Ctrl/U
    drops what was typed, and Ctrl/Z with nothing typed ends the dialog as the end of the
    file, "Error reading command input" and "End of file detected", not a failure and not
    counted by break-in detection; after letters it is still the failure that web180's P0Z
    showed. The whole of each case is compared byte for byte by multitest's
    `TestTty211Oracle`. Unconfirmed still: the line's 255 characters; DEL, a line feed, and
    a tab before the line's end; Ctrl/E; the arrow keys; keys typed during a check; the
    start with no SYS$ANNOUNCE; the wait after a failure.)*
  - **Break-in detection**: an account that may not log in (DISUSER, an expired account, no
    password) counts against its source as a wrong password does, as VMS counted a DISUSER
    account's logins with the right password; whether VMS counts the other refusals is
    unconfirmed. Unknown usernames count against the whole address (Phase 147's rule, which
    web180 found nearer VMS than the guide: VMS made the console an intruder for them).
  - **LGI_PWD_TMO** times nothing: VMS's dialog timed both prompts by LGI_RETRY_TMO
    (web180b), and LGI_PWD_TMO is the system password's, which govax doesn't have.
- **Status**: open.

### [Phase 181] The web terminal's VT100 core

- **Where**: `internal/webline/static/vt100/` (the JavaScript core: `parser.js`, `screen.js`,
  `terminal.js`, `charsets.js`, `reports.js`, `keys.js`), and `internal/vtscreen`, the model it
  is held to by `internal/webline`'s `TestVT100CrossCheck`; `docs/planning/PHASE-181 - web
  emulator core.md`, and `docs/planning/PHASE-165 - terminal scripts.md`, subtasks 3 and 4,
  where vtscreen's choices were first made.
- **What**: both models are written from DEC's *VT100 User Guide*, chapter 3, and make the
  same choice wherever it leaves a point open. None is confirmed on a real VT100:
  - **Power-up**: ANSI mode, autowrap and auto repeat on, jump scrolling, a dark screen, new
    line mode off, a tab stop every eight columns (a VT100 takes these from SET-UP).
  - **Autowrap**: the last column's character leaves a wrap pending, taken by the next
    character; any cursor movement, and DECAWM's reset, drop it.
  - **The margins**: CUU and CUD stop at the scrolling region's margins from inside it, and at
    the screen's edge from outside it; LF on the last line, below the region, does nothing; a
    DECSTBM whose top isn't above its bottom is ignored, the cursor left where it was.
  - **DECCOLM** clears the screen, the margins, and homes the cursor every time, even at the
    width it already has.
  - **DECRC with nothing saved**: home, with the power-up rendition and sets.
  - **CAN and SUB** show the error character whether or not a sequence was in progress.
  - **SCS's alternate ROM sets** (1 and 2) are the standard and special graphics sets.
  - **DECTST** resets the terminal, whatever the tests asked; DECALN changes nothing else.
  - **Beyond the VT100**: the 8-bit CSI, IND, NEL, HTS, and RI act as their ESC forms (CSI
    even in VT52 mode); other C1 controls are ignored; 0xA0 to 0xFF are shown as Latin-1.
  - **A doubled line**: moving onto it, or resizing the screen, puts a cursor past its right
    margin at the margin.
  - **The answers**: DA and DECID `ESC [ ? 1 ; 2 c`; DSR 5 "ready"; DECREPTPARM no parity, 8
    bits, 9600 baud, multiplier 16, no STP; VT52's identify `ESC / Z`; ENQ the answerback,
    empty unless the page sets one.
  - **Parameters** are capped at 16383; a control sequence with an intermediate, a colon, a
    marker other than "?", or a marker after a parameter is read to its end and ignored.
  - **Keys**: DECCKM gives the application cursor codes only with DECKPAM (the guide's DECCKM
    entry read literally); ENTER in numeric keypad mode sends RETURN's code, CR LF in new line
    mode; CTRL/SPACE and CTRL/@ send NUL, CTRL/^ RS, CTRL/_ US; the LK201's keys send ESC
    [ n ~ in every mode, VT52 mode too.
- **Status**: open.

### [Phase 182] The web terminal's keys

- **Where**: `internal/webline/static/keyboard.js` (the page's keyboard) and
  `internal/browsertest/keys.go` (the harness's, the same table from the other side);
  `docs/planning/PHASE-182 - web browser under test.md`, the survey's key table.
- **What**: which key of a browser's keyboard is which VT100 key is govax's choice; no VT100
  or VMS settles it. Phase 183's survey kept the table (Backspace stays DEL, as govax's
  console sends it) and added the Mac's keys, taken from the UI Events specification and
  confirmed on real keyboards (a Mac's with a keypad, and a laptop's) in Safari and Chrome
  by the author through the page's key display (`?keys`):
  - **DELETE** is the key above Return (Backspace, a Mac's delete), sending DEL; the VT100's
    **BACKSPACE** and **LINEFEED** are Ctrl/H and Ctrl/J.
  - **PF1 to PF4** are the keypad's top row (NumLock, a Mac's Clear; `=`; `/`; `*`), and also
    F1 to F4; the keypad's `+` is the VT100's comma key (**KPCOMMA**), where it sits on a
    VT100's keypad.
  - The LK201's **FIND, INSERT, REMOVE, SELECT, PREV, NEXT** are Home, Insert, Delete, End,
    Page Up, Page Down; its **HELP** and **DO** are F15 and F16.
  - The Command key's combinations, and keys an input method is composing, are left to the
    browser; Ctrl with a key that has no control code is too.
  - A typed character above U+00FF can't be sent, and is left out.
  - A key whose code the page doesn't know is found by its key name: Safari gives Insert
    (which a Mac lacks) the code `Unidentified`.
  - Safari's WebDriver can't press the keypad's = as the keypad's (it arrives as the main
    keyboard's), so the harness presses PF2 there as F2; a real Mac keypad's = gives PF2 in
    Safari (the author's check, Phase 183). Given a shifted character of the digit row
    (`$`, `*`, `@`) with Shift held, it gives the page a dead key, so the harness presses
    the digit with Shift held, as a person does, but with Ctrl held too (CTRL/@, CTRL/^),
    where only the character works (Phase 184).
  - Off a Mac, Ctrl+Shift+C and Ctrl+Shift+V are left to the browser, its copy and paste
    (Ctrl/C is the terminal's); on a Mac, Command's are (Phase 183).
- **Status**: open.

### [Phase 183] The web terminal in the browser

- **Where**: `internal/webline/static/` (`main.js`, `render.js`, `keypad.js`, `paste.js`,
  `status.js`, `settings.js`, `bell.js`, `vt100/terminal.js`'s `softReset`);
  `docs/planning/PHASE-183 - web terminal in the browser.md`, the survey.
- **What**: a VT100 has no window, paste, or reconnection, so these are govax's choices,
  unconfirmed against any terminal:
  - **DECCOLM** in a window of another width: the screen is scaled to fill the window's
    width, its lines scaled as much or less, and no size is sent (the host chose it); the
    window's next resize or a font size gives the window's size back and tells govax.
  - **Paste**: a line's end (LF, CR LF, CR) is sent as CR; Tab stays; the other control
    characters, DEL, and C1 are dropped. Sent 128 bytes each 30 ms; a key typed during a
    paste ends its rest.
  - **The cursor** is a blinking block with the focus and an outline without it.
  - **The bell** is a flash by default (a beep, by the Web Audio API, or nothing, in the
    settings); rings within 100 ms of the last are one.
  - **Reconnecting** (Return after a logout, refusal, shutdown, or lost connection) resets
    the modes, scrolling region, rendition, character sets, saved cursor, and LEDs (not a
    sequence a VT100 has), keeping the text, cursor, tab stops, and width.
  - **The on-screen keypad**: a held key repeats after 500 ms, every 50 ms, unless DECARM
    is reset; while DECKPAM is set the keys show EDT's functions and GOLD functions.
  - **BREAK** is never sent: govax's terminal lines have no break condition.
  - **Scrollback** (added 2026-12-23): a VT100 keeps nothing that leaves its screen; the
    page keeps the last 1,000 lines (0 to 10,000 in the settings) that scroll off the top
    of the screen while the scrolling region is the whole screen, as xterm's and
    Terminal's scrollback do. A smaller region (EDT's) keeps nothing, nor do ED, RI, or a
    resize. The view is moved by the wheel, the page's own scroll bar, and Shift with Page
    Up, Page Down, Home, and End (without Shift these are PREV, NEXT, FIND, SELECT); a key
    typed or a paste returns it to the screen, and output while it is back leaves it on
    what it showed. The lines live in the page's memory only; a logout forgets them, and a
    lost connection or a shutdown keeps them.
  - The answerback is empty until set in the settings, printable ASCII up to 20 characters.
    *(Resolved in Phase 189: control characters too, as a VT100's SET-UP takes them, each
    written by its name in angle brackets, `<CR>`, as terminal scripts write one.)*
- **Status**: open.
