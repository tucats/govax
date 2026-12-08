# Phase 156 — The host file system library (HFSRTL)

**Status:** planned 2026-12-08; the survey (subtask 1) done 2026-12-08;
the plan reviewed by the author the same day ("The review"): every
recommendation taken. Subtasks 2 to 9 done 2026-12-08, the stretch goal
(D.14) with them; subtask 10, the author's hands-on checks, is a
checklist for the author.

The author's request (2026-12-08): make a library a VAX program can call
as it calls LIBRTL, its routines written in Go behind a vectored entry
point: HFS, the Host File System, linked as HFSRTL. It gives a VAX program
everything it reasonably needs to work with the host's files: whether a
name is a host file or an RMS one (`HFS$IS_HOST_FILE`), open for read,
write, or append, close, read and write as text lines or as bytes and
blocks (a host text file, but also a BACKUP save set or a VMS image kept
on the host), delete, and whatever else a native rewrite of govax's
commands that handle both RMS and host files would need. Its messages are
its own but look like RMS's (`%HFS-E-FNF, file not found`). Host access
is gated by privilege. As a proof of concept, TYPE.EXE (Phase 154) uses
it, with exactly the Go TYPE's behavior, and CONSOLE.DCL's TYPE loses the
`/handler` that sends a host file to the Go handler. The stretch goal:
govax's DCL commands in Go reach host files through the same internal
entry points, so messages, sharing rules, and fixes live in one place.

The privilege gate (the author, 2026-12-08, during the survey): the
existing `vax.sysprv.host` is what was meant by the proposed
`vax.sysprv.hfs`; HFS uses it, unless the survey finds a reason to
treat the library apart from govax's other host access. It found none
(D.11).

## Goal

1. **HFSRTL**, a shareable image govax stands for, as it does for
   LBRSHR and SECURESHR: a transfer vector of `HFS$` entries, each a
   stub whose shim code runs a Go routine. LINK resolves `HFS$` names
   with no options file, as it does `LIB$`'s. The routines classify and
   parse names, open, read, write, and close host files in text, byte,
   and block modes, give a file's attributes, delete, rename, search,
   and make directories.
2. **One host file layer in Go**, `internal/hfs`, under HFSRTL and,
   by the stretch goal, under RMS's host branches and EXE$OPEN: one
   place for the host's naming rules, the privilege gate, sharing
   among openers, and the mapping from a host error to a condition.
3. **Conditions**: RMS's own condition values wherever a host failure
   clearly means what an RMS one does (`-RMS-E-FNF, file not found`),
   and a facility HFS, govax's own, only for what RMS has no condition
   for (D.10).
4. **TYPE.EXE types host files** through HFSRTL, byte for byte as the
   Go TYPE does, `/HOST` included; CONSOLE.DCL's `host/handler` becomes
   `host`, and the oracles that type host files run against the image.
5. **Definitions** a program needs, in MACRO, PL/I, and FORTRAN:
   `$HFSDEF`'s constants and condition values, and PL/I `ENTRY`
   declarations.
6. **(Stretch)** RMS's host branches and `EXE$OPEN` on `internal/hfs`,
   with the commands' messages unchanged, and their whole-file host
   reads and writes taking part in host-file sharing (the host side of
   Phase 155's gap, S.6).

## Survey (2026-12-08)

### S.1 How a VAX program reaches files today

- **RMS** (`internal/rms`): `$OPEN`, `$GET`, `$READ`, ... on mounted
  volumes only. An image's open of a host file is refused
  (`imagefile.go`, `LocateImageFile`: "is a host file"; Phase 154,
  Question 2). RMS's process-permanent files and DCL's OPEN of a host
  file (`dclfile.go`'s `hostDCLFile`) are DCL's, not a program's.
- **EXE$OPEN, EXE$READ, EXE$WRITE, EXE$CLOSE** (`corevms/file.go`): the
  eVAX shims, `Library: "EVAX"` in `corevms.CRTLLinks`. A POSIX flags
  word (mapped by `posixFlagsToGo` from Linux's bit values), a host
  descriptor number, bytes in and out; fid 0 and 1 are the console.
  Each open asks `env.HostOpeners.Claim` (`rms/hostshare.go`) with
  FAB$M_GET for a read-only open and a writer's access otherwise, and
  `vax.sysprv.host` (`corevms/hostaccess.go`). Files are closed when the
  process is deleted (`Environment.CloseFiles`), not when the image
  exits. No text records, no blocks, no attributes, no conditions (a
  failed open returns -1).
- **LBR$OPEN** reads and writes host libraries (`lbrrtl`, with
  `rms.Session.HoldHostFile` for update; Phase 155).

So a program has no supported way to read a host text file by lines, a
save set or image by blocks, or to learn whether a name is a host file.

### S.2 How govax stands for a shareable image in Go

- **The pattern** (`internal/lbrrtl`, `internal/securertl`,
  `internal/mthrtl`): a `Routines` table (name, `corevms.ShimFunc`,
  `CallsBack`), a `codeBase` (MTHRTL 4000, LBRSHR 5000, SECURESHR 6000;
  the activator's stubs for other libraries start at 10000,
  `machine/unresolved.go`), `Register` into the System's `ShimTable`
  (`machine.go`, one line per library), and `Links()` into
  `machine.ShimTable`, from which `ensureShims` writes the stubs and
  `Emulated` says the image needs no file.
- **LINK** finds a shim's symbol through `dclcmd.GovaxSymbols`: every
  `ShimLink` adds `Name` at `Image: Library, Value: Offset`, after the
  captured images' symbols. An image that isn't captured
  (`vmsdef.SharedImages`, `KnownImages`) is recorded by name with a match
  control that accepts any ident. LBRSHR's and SECURESHR's offsets come
  from VMS's own transfer vectors (`vmsdef.ImageSymbols`); HFSRTL has
  none, so its vector is govax's, like the EVAX shims' offsets.
- **Per-image state**: `Environment.ImageData(key, create)` and an
  `ImageRundowner`'s `Rundown`, run at image exit
  (`process.go`, `rundownImageData`). LBR$'s control indexes live there.
- **Arguments**: `librtl.ReadString` and `WriteString`
  (`librtl/export.go`) read and write a string descriptor's text (the
  classes LIB$ accepts, dynamic strings included); the session is
  `env.Session`, the process's `rms.Session`.

### S.3 Where a name is placed: host or volume

`rms.Session.Side` and `Locate` (`location.go`; Phase 97's A.1) are the
one rule: `/HOST` (the `host` argument); VMS syntax (brackets, a device
or a logical name of two letters or more) on a volume; host syntax (`/`,
`\`, a one-letter drive) on the host; a bare name on the default volume
when SET DEFAULT is on one, else on the host. A punctuation-free name
that is a logical name stands for its translation (`locateLogical`).
Around it:

- `HostPath(name)`: host syntax alone. `DefaultOnHost`, `DefaultOnVolume`.
- `FoldHostPath`: a name DCL uppercased found on a case-sensitive host,
  a component at a time.
- `HostFallback` (`hostfile.go`): a bare host name not in the current
  directory is looked for in the `-path` directories and govax's embedded
  files (`LIBRARY/LIST starlet.mlb`). Reading only.
- `FileLocation.WithDefaultType` (`defaulttype.go`): a host name with no
  extension gets the default type, in the name's case, unless a file is
  there under the name as given.
- `MayUseHost`, `checkHostAccess`: the privilege gate (S.9); a refusal
  is a `*DeniedError` with `Host` set.

### S.4 Host I/O in govax today

**In RMS**, behind the commands:

| Where | What it does on the host |
| --- | --- |
| `hostfile.go` `readHostFile` | a whole file's bytes, with `HostFallback` |
| `recordfile.go` `readHostRecords` | a whole file as text lines, govax's counted records (host .OBJ, .OLB), or 512-byte image blocks |
| `recordfile.go` `writeHostRecords` | a whole file in those layouts, written to a temporary file in the same directory and renamed over the old one, keeping its permissions |
| `dclfile.go` `hostDCLFile` | DCL's OPEN/READ/WRITE/APPEND and /READ/WRITE (update in place), a record at a time; `hostOpenStatus` maps a host error to RMS$_PRV, RMS$_DNF, RMS$_FNF, or RMS$_DEV |
| `fileattr.go` `hostFileAttributes` | size, end block, dates (the modification time for both), stream-LF, the owner [1,4], a directory |
| `selection.go` `HostSelectFile`, `hostSelected` | a host file as the selection qualifiers see it: its date, the session's UIC as owner |
| `createdir.go` `createHostDirectory` | CREATE/DIRECTORY of a host path |
| `copy.go` | COPY between the host and a volume, binary and by records (host to host is refused) |
| `saveset.go`, `save.go`, `restore.go` | BACKUP save sets on the host, by blocks of the save set's block size |
| `edit.go` | EDIT's copy out to the host scratch directory and back |
| `pagefile.go`, `shareable.go`, `compare.go` | a page file, shareable images, and BACKUP/COMPARE on the host |
| `hostshare.go` `HostOpeners` | arbitration among programs' host opens, by the File Applications guide's per-operation rule, a file known by `os.SameFile` |
| `updatehold.go` `HoldHostFile` | LIBRARY's and LBR$OPEN's update hold on a host library |

**In the commands**, `os` calls outside RMS: `dclcmd`'s `defvolume.go`,
`edit.go`, `filenames.go`, `fortranmodules.go`, `init_container.go`,
`linksource.go`, `syslib.go`, `sysvolume.go`, `type.go`; `dclshell`'s
`dcllexfile.go`, `procedure.go`, `spawnhost.go`, `sysimage.go`;
`corevms`'s `authorization.go` and `file.go`. Some are data files a
command names (`type.go`'s stat for selection, `fortranmodules.go`'s .MOD
files, `procedure.go`'s @ of a host procedure); the rest are govax's own
configuration and containers (the system volume, the library directory,
the authorization file, a container), which are not a program's business.

**Commands with `/HOST`** (CONSOLE.DCL): CREATE, BACKUP (input and
output), EDIT, TYPE, COPY, MACRO, FORTRAN, PLI, LINK (four places),
LIBRARY, OPEN, RUN, SPAWN. DIRECTORY, DELETE, RENAME, PURGE, SEARCH, and
APPEND have no host support beyond what `Locate` gives a bare name;
DIRECTORY, DELETE, RENAME, and PURGE have none at all.

### S.5 What a native command would need

Read off S.4, the operations a native rewrite of those commands would
call, grouped:

- **Names.** Is this a host file (S.3's rule, with or without `/HOST`)?
  The full host path for a name, with a default type and case folding
  applied. Search a wildcard (DIRECTORY, a future COPY or DELETE of
  `*.TXT` on the host), with each file's name.
- **Opening.** Read; write (a new file, or replacing one); append;
  update in place (DCL's OPEN/READ/WRITE). Optionally refuse to replace
  an existing file. Sharing with other openers (S.6).
- **Data.** Text lines (LF-terminated, a CR before the LF dropped, a
  last line with no LF still a line; written with LF). govax's counted
  records, the layout host .OBJ and .OLB files have (`obj.WriteRecords`).
  Bytes at the current position, any count. Blocks by virtual block
  number, 512 bytes, the last one short (an image, a save set read by
  512-byte blocks; a save set's own block size is a multiple, read as
  bytes). The position: get it, set it, rewind. Flush.
- **Attributes.** Exists; size in bytes and blocks; modification time
  as a VMS time; directory or file; the host's permission bits. The
  selection qualifiers need the date; DIRECTORY/SIZE/DATE all three.
- **Changes by name.** Delete; rename; create a directory (and its
  parents).
- **Messages.** A condition for every failure, RMS-shaped, and the
  host's own error text for the ones RMS can't name.

### S.6 Sharing on the host, and Phase 155's gap

`HostOpeners` arbitrates only EXE$OPEN. RMS's whole-file host reads
(`readHostFile`) and writes (`writeHostRecords`) take no claim, and
`hostDCLFile` takes none either. So TYPE reads a host file a program has
open to write, where on a volume (Phase 155, subtask 10) it gets
RMS$_FLK. `writeHostRecords`' temporary-and-rename means a reader never
sees a half-written host file, but a program holding the old file open
keeps reading the old one (the host's rename semantics), and a second
writer's rename wins with no message. HFS$OPEN should claim, and the
stretch goal brings the commands' host reads and writes into the same
table.

### S.7 TYPE, DCLSHR, and `/handler`

- **CONSOLE.DCL**: `verb type/image=SYS$SYSTEM:TYPE.EXE`, its
  `qualifier host/handler`, and the comment that a host file goes to the
  handler.
- **The dispatcher** (`dclshell/dcldispatch.go`): the image runs when it
  is there and `!r.NeedsHandler(c.hostFile)`. `dcl.Result.NeedsHandler`
  (`dcl/handler.go`) is true for a `/handler` qualifier given and not
  negated, or for any `$file` parameter value that `c.hostFile`
  (`Session.Side`) places on the host. TYPE is the only verb with both
  an image and a handler.
- **TYPE.EXE** (`dclshr/src/type.pli`): `DCL$FILE_LIST` reads the
  parameter and the selection qualifiers, `DCL$NEXT_FILE` gives each
  file (`$PARSE`/`$SEARCH`, a name and flags `DCL$M_WILDCARD`,
  `DCL$M_LIST`), `TYPE_FILE` opens it with RMS and `$GET`s each record,
  writing it by its carriage control, paged by the device's page length.
  `DCL$FILE_MESSAGE` shows SEARCHFAIL or OPENIN over RMS's status.
  `TYPE$DEFAULT_FILESPEC`, else `.LIS`.
- **The Go TYPE's host path** (`dclcmd/type.go`, `typeOne`,
  `typeHostFile`, `typeFailure`): a host element is located alone (no
  wildcard search, no list defaults); `.LIS` by `WithDefaultType`;
  selection by `HostSelectFile` (date, the process's UIC as owner);
  `/CONFIRM` asks "TYPE name"; `ReadRecordFile(TextRecords)`, each line
  written with LF; a missing host file is `%TYPE-W-SEARCHFAIL` over
  RMS$_FNF (`typeMissing`), a denied one OPENIN over RMS$_PRV, a locked
  one OPENIN over RMS$_FLK.
- **The oracles.** dcl50 (`probe50.log`, `probe50f.log`, ...), sel139,
  and idx88's logs hold VMS's `-RMS-E-FNF` after TYPE, and govax replays
  them with the files on the host default directory. A TYPE of a host
  file must keep RMS's messages, whatever HFS$ returns (D.13). Phase
  154's "Not run with the image" are exactly these: the oracles whose
  TYPEs read host files.
- **No system volume**: with no `SYS$SYSTEM`, the handler runs whatever
  the file (D.1 of Phase 154). Most console tests run so; they stay on
  the handler. `GOVAX_TYPE_IMAGE=1` (`console.InstallTypeImage`) mounts
  TYPE.EXE for the oracles, and `TestTypeImageOracles` reruns them.

### S.8 Messages and definitions

- **Facilities**: VMS's messages come from `vmsdef`'s generated tables;
  facilities the system message file doesn't name are in
  `messages.go`'s `otherFacilities`. A facility's messages are a Go
  table (`backup.go`, `cdumessages.go`, ...), found by `LookupMessage`
  for `$GETMSG`, `$PUTMSG`, and `LIB$SIGNAL`. A condition's bit 27
  (STS$V_CUST_DEF) marks a facility that isn't DIGITAL's: govax's own
  is safe from every VMS version's codes there.
- **Constants**: `vmsdef.GovaxDefinitions` (`govaxdefs.go`) reach LINK
  (`GovaxSymbols`), the MACRO library (`mkdefs`' `addGovaxDefinitions`,
  by prefix into `$xxxDEF`; a new prefix needs a new macro), and the
  FORTRAN and PL/I definition modules (`DefinitionValues`).
- **PL/I entry declarations** for LIB$ and the system services are
  generated (`internal/pli/sysdef/routines_generated.go`,
  `services_generated.go`); govax's own would sit beside them, by hand.
- **RMS's host mapping** today is `hostOpenStatus`: permission to PRV,
  a missing file to FNF, a missing directory to DNF, anything else DEV.

### S.9 The privilege gate

`vax.sysprv.host` (`corevms.HostSYSPRVSetting`, read into
`System.HostRequiresSYSPRV`), forced on in a multiuser system
(`console/multiuser.go`), makes every host file need SYSPRV: names by
`Locate`, EXE$OPEN, LBR$OPEN, SPAWN/HOST, EDIT, containers, ASM's log.
`corevms/hostaccess.go` asks the process's current privileges at the
time of the access; RMS asks through `Session.HostAccess`. The author's
proposed `vax.sysprv.hfs` meant the same rule (2026-12-08).

## Proposed decisions

**D.1 Names and places.**

- The facility is **HFS**; the routines `HFS$name`; the constants
  `HFS$K_`, `HFS$M_`, and conditions `HFS$_`; the macro `$HFSDEF`.
- The image is **HFSRTL**, emulated as LBRSHR is: no file, `Emulated`
  true, so a program linked against it activates on any system.
- `internal/hfs` is the host file layer (D.2); `internal/hfsrtl` the
  shims (D.3), built as `lbrrtl` is and registered in `machine.go`
  beside it.

**D.2 `internal/hfs`, the one host file layer.** It knows nothing of the
VAX: Go types in and out, a `*hfs.Error` with an HFS condition and the
host's error. It owns:

- the open file (`hfs.File`): modes, the record, byte, and block
  readers and writers, the position, flush, close;
- by-name operations: attributes, delete, rename, create directory,
  wildcard search;
- the sharing table, moved from `rms/hostshare.go` (`HostOpeners`), its
  per-operation rule shared with RMS's opener table (a small leaf the
  two import, or `hfs` owning the host half; subtask 2 decides from the
  code);
- the host error's condition (D.10), replacing `hostOpenStatus`;
- the temporary-and-rename writer, moved from `writeHostRecords`;
- the privilege gate as a hook the caller sets (as `Session.HostAccess`
  is), since `hfs` knows no processes.

Naming stays RMS's (`Session.Side`, `Locate`, `FoldHostPath`,
`WithDefaultType`, `HostFallback`), since it depends on the session's
default directory and logical names: HFSRTL's name routines call the
process's session, and hand `hfs` a host path. `hfs` is a leaf: `rms`
imports it, never the reverse.

**D.3 The transfer vector.** govax's own, as a table in `hfsrtl` of
names and offsets, 8 bytes apart, append-only: an entry is never moved
or removed, so an image linked today activates on every later govax.
Its codes are `codeBase` 7000 plus the offset. A `KnownImages` entry
gives HFSRTL a major and minor ident, the minor raised with each new
entry, and a match control of LEQUAL, so an image linked against a
newer HFSRTL is refused by an older govax. *(Changed at subtask 3: no
`KnownImages` entry and no ident.)* An emulated image has no ident for the activator to check, and
`KnownImages` is for an image VMS has, so that govax's LINK names it as
VMS's would. HFSRTL is instead one of `machine`'s `runtimeLibraries`: a
program linked against a later govax, calling an entry this one lacks,
activates, and that call reaches a stub the activator makes, which
signals GOVAX-E-NOTIMPL (`machine/unresolved.go`), as a VMS library
routine govax lacks does. `TestVectorOrder` holds the published order.

**D.4 The calling standard.** Each routine is called by CALLS or CALLG
and returns a condition value in R0, as LIB$'s do. Strings by
descriptor (input: any class `librtl.ReadString` reads; output: fixed
or dynamic, with an optional word of length returned). A handle, mode,
flags, counts, and positions by reference. An optional argument omitted
or 0 takes its default. No routine signals; a program wanting a message
passes the status to `LIB$SIGNAL` or `$PUTMSG`.

**D.5 The routines.**

| Routine | Arguments | Does |
| --- | --- | --- |
| `HFS$IS_HOST_FILE` | name, [flags] | `HFS$_HOSTFILE` (success) when S.3's rule places name on the host, `HFS$_NOTHOSTFILE` (success, a distinct value) when on a volume; an error for no name. `HFS$M_HOST` is `/HOST`. Boolean by status, as `STR$MATCH_WILD` is. |
| `HFS$PARSE` | name, result, [result length], [default type], [flags] | The host path name opens: a bare name in the default directory, case folded, the default type applied by `WithDefaultType`'s rule. FNF is not an error here. |
| `HFS$OPEN` | handle, name, mode, [flags], [default type], [result], [result length] | Opens: `HFS$K_READ`, `HFS$K_WRITE`, `HFS$K_APPEND`, `HFS$K_UPDATE`. Flags: `HFS$M_HOST`, `HFS$M_NEW` (write refuses a file that exists: `RMS$_FEX`), `HFS$M_SHRGET`, `HFS$M_SHRPUT` (D.8), `HFS$M_DIRECT` (D.9), `HFS$M_VARIABLE` (govax's counted records for the record routines). Writes a nonzero handle. |
| `HFS$CLOSE` | handle, [flags] | Closes, and for a write commits (D.9); `HFS$M_DELETE` closes and deletes (a write: discards). The handle is then invalid. |
| `HFS$GET_RECORD` | handle, buffer, [length] | The next record. `RMS$_RTB` if longer than the buffer (truncated; the next call gets the next record), `RMS$_EOF` at the end. |
| `HFS$PUT_RECORD` | handle, record | Writes a record (a line and LF, or a counted record). |
| `HFS$READ` | handle, buffer, [count], [returned] | Bytes from the position, up to count (default the buffer's length); `RMS$_EOF` when none are left. |
| `HFS$WRITE` | handle, buffer, [count] | Bytes at the position. |
| `HFS$READ_BLOCK` | handle, vbn, buffer, [count], [returned] | Virtual blocks from block vbn (1 is the first; 0 reads on from the position, as RAB$L_BKT 0 does), as `$READ` reads: count bytes (default the buffer's, a multiple of 512 short only at the end); `RMS$_EOF` past the end. |
| `HFS$WRITE_BLOCK` | handle, vbn, buffer, [count] | Blocks at vbn (0: at the position), extending the file. |
| `HFS$GET_POSITION`, `HFS$SET_POSITION` | handle, byte offset (quadword) | The byte position; set it to 0 to rewind. |
| `HFS$FLUSH` | handle | Writes buffered data to the host. |
| `HFS$GET_ATTRIBUTES` | name or 0, handle or 0, item list | An item list 3 (as `$GETDVI`): `HFI$_SIZE` (bytes, quadword), `HFI$_BLOCKS`, `HFI$_REVISED` (VMS time), `HFI$_DIRECTORY`, `HFI$_PROTECTION` (the host's permission bits), `HFI$_NAME` (the host path). *(Subtask 3: the item codes are `HFI$_`, "host file information", as VMS keeps `$GETDVI`'s `DVI$_` items apart from conditions, so an item never shares a name with an `HFS$_` condition.)* |
| `HFS$DELETE` | name, [flags] | Deletes a file; `HFS$M_DIRECTORY` an empty directory. |
| `HFS$RENAME` | old name, new name, [flags] | Renames; refuses to replace a file unless `HFS$M_REPLACE`. |
| `HFS$CREATE_DIRECTORY` | name, [flags] | Creates it and any missing parents; SS$_CREATED, or SS$_NORMAL when it was there, as `LIB$CREATE_DIR` says. |
| `HFS$SEARCH`, `HFS$SEARCH_END` | context, name, result, [result length], [flags] | Each host file a wildcard (`*`, `?`, and `%` for one character) matches, in sorted order, then `RMS$_NMF`; `HFS$SEARCH_END` frees the context. |
| `HFS$GET_ERROR` | text, [length], [handle] | The host's own message for the last failure (the process's, or the handle's): what `RMS$_DEV` couldn't say. |

**D.6 Handles live with the image.** An open handle is image data
(`ImageData`), closed by its `Rundown` at image exit, as RMS's rundown
closes an image's files; a write so closed is committed (D.9). A handle
from another image, or one closed, is `RMS$_IFI`. There is no limit on
open handles beyond the host's.

**D.7 Data modes.** One handle may mix modes, as a host file is one
byte stream: a record read starts at the position and leaves it after
the record's terminator, a block read sets it after the last byte. Text
records are as S.5 has them; a CR alone (with no LF) is data. A counted
record is `HFS$M_VARIABLE`'s at open, the layout `writeHostRecords`
gives host objects.

**D.8 Sharing.** `HFS$OPEN` claims the file in the sharing table (D.2)
with READ's access FAB$M_GET and the others' GET and PUT; sharing by
`HFS$M_SHRGET` and `HFS$M_SHRPUT`, and by RMS's default when neither is
given (a reader shares reading, a writer nothing). A conflict is
`RMS$_FLK`, the file untouched. EXE$OPEN's claims and HFS$'s are in one
table, so each sees the other. *(Subtask 2:)* a write that replaces at
close claims its new file, not the old one, which it doesn't touch: the
old file's readers aren't in its way, as a new version's creator on VMS
isn't in an old version's readers'. Two such writers at once are both
let through, and the last to close wins, since a host file has no
versions (govax's choice; `HFS$M_NEW` makes the second's close
`RMS$_FEX`). A file is deleted or renamed by Phase 155's rule for
DELETE (its decision 11): not while an opener writes it or keeps
readers out (`RMS$_FLK`); a reader that shares reading keeps reading
what it had, as the host's unlink and ods2's delete-on-close both
allow.

**D.9 Writing a file.** `HFS$K_WRITE` writes to a temporary file in the
same directory, renamed over the name at close, as `writeHostRecords`
does: a reader never sees the file half written, and a failed write
leaves the old one. `HFS$M_DIRECT` writes in place (truncating), for a
file too big to copy or a program that wants others to see its progress.
`HFS$K_APPEND` and `HFS$K_UPDATE` are always in place. (govax's own
rule: there is no VMS to probe.)

**D.10 Conditions.** *(Settled by the author, 2026-12-08: RMS's codes
wherever the meanings clearly match.)* A failure whose meaning is an RMS
condition's returns **RMS's own condition value**: RMS$_NORMAL, EOF,
FNF, DNF, FEX, FLK, PRV, RTB, SYN, IFI, NMF, DEV, and the others
subtask 2 finds a clear match for. So a program, TYPE.EXE, the Go
commands, and the oracles all see `-RMS-E-FNF` for a missing host file,
host or volume alike, and no status needs converting. The facility
**HFS** is only for what VMS has no condition for. *(Subtask 2, which
found VMS conditions for more than the plan expected:)* HFS has three,
in facility 0xFFE, beside govax's own GOVAX (0xFFF), both with
STS$V_CUST_DEF set (`TestFacilityUnused`): HFS-S-HOSTFILE and
HFS-W-NOTHOSTFILE (`HFS$IS_HOST_FILE`'s answers, told apart by the low
bit as `STR$MATCH_WILD`'s are), and HFS-E-ISDIR ("file is a
directory"). The plan's others are VMS's: a directory made is
SS$_CREATED and one already there SS$_NORMAL (`LIB$CREATE_DIR`'s); a
directory not empty SS$_DIRNOTEMPTY; a routine of a newer govax
GOVAX-E-NOTIMPL, as every emulated image's missing routine is. The
messages are `vmsdef`'s `hfsmessages.go`, named HFS by
`otherFacilities`.

The host errors (`hfs`'s `status.go` and `errno.go`, `TestHostStatus`):
a missing file RMS$_FNF, or RMS$_DNF when its directory is missing or a
path goes through a file; permission RMS$_PRV; a file that exists
RMS$_FEX; a read-only file system RMS$_WLK ("device currently write
locked"); a full disk or a quota reached RMS$_FUL (unconfirmed for the
quota: VMS's own is SS$_EXDISKQUOTA, but RMS reports the extension it
couldn't make); a directory where a file was meant HFS$_ISDIR; a
directory not empty SS$_DIRNOTEMPTY; a name too long RMS$_FNM; a rename
to another file system RMS$_DEV. Anything else is RMS$_DEV at an open
(as `hostOpenStatus` has it), RMS$_RER in a read, RMS$_WER in a write,
the host's text kept for `HFS$GET_ERROR`. An operation the mode doesn't
allow is RMS$_FAC, a closed file RMS$_IFI, a counted record too long
RMS$_RSZ.

**D.11 Privilege.** `vax.sysprv.host`, forced on in a multiuser system:
the author's choice (2026-12-08). Every HFS$ routine that names a file
(`IS_HOST_FILE` and `PARSE` excepted: they touch no file) or opens one
asks the gate at the call, through `corevms`'s `hostaccess.go`; a
refusal is `RMS$_PRV`. Reads and writes on an open handle aren't asked
again, as VMS checks access at open. The survey found no reason for a
second key: a program's host access is the same exposure as a
command's, and a second key would let TYPE.EXE refuse what the Go TYPE
allows.

**D.12 Definitions.**

- The conditions and constants in `vmsdef.GovaxDefinitions`, so LINK,
  the FORTRAN `INCLUDE '($HFSDEF)'`, and PL/I `%INCLUDE $HFSDEF;` have
  them, and `mkdefs` makes a new `$HFSDEF` macro for MACRO.
- PL/I `ENTRY` declarations for each routine (`%INCLUDE HFS$OPEN;`), by
  hand beside `sysdef`'s generated ones.
- *(Subtask 4: `$HFSDEF` holds the `HFI$_` item codes too, in all three
  languages: `vmsdef.DefinitionFamilies` gives `$HFSDEF` both prefixes,
  and `mkdefs` now asks it for a govax name's macro. FORTRAN's `$HFSDEF`
  also declares each routine an `INTEGER*4` function, as `$SYSSRVNAM`
  does the services. The routines' names are one list,
  `vmsdef.HFSRoutines`, that HFSRTL's vector and both compilers' tables
  are tested against.)*

**D.13 TYPE.**

- DCLSHR: `DCL$FILE_LIST` reads `/HOST` (`CLI$PRESENT`, at the verb and
  after an element), and `DCL$NEXT_FILE`, for an element
  `HFS$IS_HOST_FILE` places on the host, gives its path by `HFS$PARSE`
  with the caller's default type and a new flag `DCL$M_HOST`; no
  wildcard search and no list defaults for it, as the Go TYPE. The
  selection qualifiers read its date by `HFS$GET_ATTRIBUTES`, owner the
  process's UIC, as `HostSelectFile`.
- TYPE.PLI's `TYPE_FILE` opens a `DCL$M_HOST` file with `HFS$OPEN` and
  reads it with `HFS$GET_RECORD`, each record written with LF as the Go
  TYPE's are.
- `DCL$FILE_MESSAGE` shows an HFS$ routine's status as it shows RMS's:
  the statuses are RMS's (D.10), so the messages stay SEARCHFAIL or
  OPENIN over `-RMS-E-FNF`, as the oracles hold them (S.7).
- CONSOLE.DCL: `qualifier host`, the comment rewritten.
  `NeedsHandler`'s `$file` rule goes, since TYPE was its only user; the
  `/handler` switch stays, a mechanism for a later command's qualifier
  that only Go can carry out.
- The Go TYPE stays the fallback (no system volume, or no TYPE.EXE),
  host files and all.
- *(Changed at subtask 5:*
  - *`/HOST` is asked about once, in `DCL$FILE_LIST`: TYPE's is an
    entry qualifier of the default, global, placement, so
    `CLI$PRESENT('HOST')` answers CLI$_PRESENT wherever it was typed, as
    the Go TYPE's `r.Present("HOST")` does. DCLSHR's contract, that a
    command's definition has the selection qualifiers, now names
    `/HOST` too: `CLI$PRESENT` signals for an entity the command lacks.*
  - *The open, not `DCL$NEXT_FILE`, finds a host file missing when no
    selection qualifier is given, as the Go TYPE's read does: HFSRTL's
    open also finds a bare name among govax's own files (the
    `HostFallback`), which have no attributes. TYPE.EXE shows the open's
    RMS$_FNF as SEARCHFAIL, anything else as OPENIN. `DCL$NEXT_FILE`
    asks `HFS$GET_ATTRIBUTES` first anyway, for the gate's RMS$_PRV
    (OPENIN, before any /CONFIRM question, as the Go TYPE's `Locate`).*
  - *A host file's default type is the default name's (TYPE's '.LIS',
    or `TYPE$DEFAULT_FILESPEC`'s), as TYPE.EXE takes it for a volume's
    file; the Go TYPE, the fallback, only ever '.LIS'.*
  - *A host directory: the Go TYPE's catch-all `%DCL-E-BADFILESPEC`
    became OPENIN over `-HFS-E-ISDIR`, TYPE.EXE's, after any /CONFIRM
    question.*
  - *`DCL$FILE_MESSAGE` needed no change: the statuses are RMS's, or the
    HFS facility's, whose messages `$PUTMSG` finds.)*

**D.14 The stretch goal, in this phase, after TYPE.** In order:
RMS's host reads and writes (`readHostFile`, `readHostRecords`,
`writeHostRecords`), `hostDCLFile`, `hostFileAttributes`,
`createHostDirectory`, and EXE$OPEN onto `internal/hfs`; then the
commands' own `os` calls on data files (S.4: `type.go`'s selection,
`fortranmodules.go`, `procedure.go`, `dcllexfile.go`). Configuration,
container, editor-scratch, and SPAWN/HOST access stays as it is. The
commands' messages are unchanged (RMS's, through the same mapping), so
no oracle moves. The whole-file host reads and writes take claims in the
sharing table, as Phase 155 made volume readers do, and a host file a
program has open to write is RMS$_FLK to TYPE, COPY, and the rest.

## Questions for the review

1. **TYPE's messages for a host file.** *(Settled by the author,
   2026-12-08: RMS's condition values wherever the meanings clearly
   match, D.10.)* The request's example was `%HFS-E-FNF`; VMS's logs,
   which the oracles replay against host files, show `-RMS-E-FNF` after
   TYPE's SEARCHFAIL (S.7).
2. **Replace on close (D.9)** as the default for `HFS$K_WRITE`, with
   `HFS$M_DIRECT` for in place? Or in place by default, like `open(2)`
   and EXE$OPEN? **Recommendation:** replace on close, as govax's
   commands already write host files.
3. **Handles per image (D.6)**, closed at image exit, or per process,
   surviving from one image to the next (as process-permanent files
   do)? **Recommendation:** per image.
4. **The routine set (D.5).** All of it in this phase, or the TYPE set
   (`IS_HOST_FILE`, `PARSE`, `OPEN`, `CLOSE`, `GET_RECORD`,
   `GET_ATTRIBUTES`) first and the rest later? **Recommendation:** all
   of it, in the subtasks below, since D.14's commands use most of it
   and a probe-free library is cheap to test in Go.
5. **The stretch goal (D.14)** in this phase, or a phase of its own?
   **Recommendation:** in this phase, as the last subtasks, the
   commands' `os` calls on data files included.
6. **EXE$OPEN and friends.** Keep them (eVAX programs and kernel.asm
   use them) on `internal/hfs`, or retire them in HFS$'s favor?
   **Recommendation:** keep them, reimplemented on `hfs`, their
   behavior unchanged.
7. **HFSRTL as a file.** An emulated image with no file (D.1), as
   LBRSHR, so LINK finds `HFS$` names on its own? Or also a
   `SYS$SHARE:HFSRTL.EXE` stub, so an options file naming it works?
   **Recommendation:** emulated, no file; LINK needs no options file.
8. **`HFS$SEARCH`'s wildcards.** VMS's `*` and `%`, plus `?` as the
   host's? Or the host's glob alone? **Recommendation:** `*`, `%`, and
   `?`, no brackets (a host path's `[` is data), case-insensitively
   where the host is.

## The review (2026-12-08)

The author: "Take your recommendations on questions 2 through 8."
Question 1 and D.11 were settled during the survey.

2. `HFS$K_WRITE` replaces the file at close; `HFS$M_DIRECT` writes in
   place (D.9).
3. Handles belong to the image and are closed at its exit (D.6).
4. Every routine of D.5 in this phase.
5. The stretch goal (D.14) in this phase, as its last subtasks.
6. EXE$OPEN and its siblings stay, reimplemented on `hfs`.
7. HFSRTL is emulated, with no file; LINK needs no options file.
8. `HFS$SEARCH` takes `*`, `%`, and `?`, no brackets, and matches
   without regard to case where the host's file system does.

## Subtasks

1. Survey and this plan. (done 2026-12-08)
2. `internal/hfs`: the open file in its modes, the by-name operations,
   the search, the sharing table (moved from `rms/hostshare.go`, EXE$OPEN
   and RMS's users switched to it), the conditions and their mapping
   (D.10), the privilege hook. `vmsdef`'s HFS facility and messages.
   Tests in `hfs`. (done 2026-12-08)
3. `internal/hfsrtl`: the transfer vector, the routines of D.5 over
   `hfs`, image data and rundown, registration in `machine`, LINK's
   symbols and `KnownImages`. Tests in `hfsrtl` and a MACRO program run
   end to end (open, write, read back by records, bytes, and blocks;
   attributes; rename; delete; search; each error). (done 2026-12-08)
4. Definitions (D.12): `GovaxDefinitions`, `$HFSDEF` in STARLET, PL/I
   `ENTRY` declarations, FORTRAN's module; a PL/I and a FORTRAN program
   that use them, in their packages' tests. (done 2026-12-08)
5. DCLSHR and TYPE.EXE (D.13): `DCL$M_HOST`, `/HOST`, selection on the
   host, `TYPE_FILE` on HFS$, `DCL$FILE_MESSAGE`'s mapping; the images
   regenerated (DCLSHR's GSMATCH minor raised); `dclshr`'s tests.
   (done 2026-12-08)
6. CONSOLE.DCL's `host`, `NeedsHandler`'s `$file` rule removed; the
   oracles that type host files (Phase 154's "Not run with the image")
   added to `TestTypeImageOracles`; a full `GOVAX_TYPE_IMAGE=1` console
   run; `TestTypeHandlerCases` reworked (a host file now types by the
   image). (done 2026-12-08)
7. (D.14) RMS's host reads, writes, DCL files, attributes, and CREATE/
   DIRECTORY on `hfs`, with claims in the sharing table; EXE$OPEN on
   `hfs`. LIBRARY's and LBR$OPEN's host hold (`rms`'s `HoldHostFile`,
   a set of held names in the mount table) becomes a claim in the same
   table, so a held library and a program's open see each other. Tests
   in `rms` and `corevms` (a host file a program has open to write
   refused to TYPE and COPY). (done 2026-12-08)
8. (D.14) The commands' own data-file `os` calls on `hfs` or RMS; what
   stays on `os`, and why, listed in this doc. (done 2026-12-08)
9. Documents: USERS-GUIDE.md (HFSRTL for programmers, TYPE's host files,
   the gate), VAX-VMS-INTERNALS.md (how a program reaches the host; the
   Go RTLs), PLI-MANUAL.md's TYPE example, HELP (TYPE; a new HFS topic
   under RTL routines, if the help library has one for LIB$), the
   examples directory's DCLSHR sources, CLAUDE.md's map
   (`internal/hfs`, `internal/hfsrtl`), PLAN.md's summary. (done 2026-12-08)
10. The author's hands-on checks (a checklist: a program of their own
    against HFSRTL; TYPE of host files at an SSH session with and
    without SYSPRV). (checklist written 2026-12-08, in "Hands-on checks
    by the author"; the author's run pending)

## Progress log

### 2026-12-08 — the survey (subtask 1)

The survey (S.1–S.9), the decisions (D.1–D.14), and the questions for
the review. The author settled two points during it: one privilege
gate, `vax.sysprv.host` (D.11); and RMS's condition values wherever a
host failure clearly means an RMS one, the HFS facility only for the
rest (D.10, Question 1), which keeps the oracles' `-RMS-E-FNF` for TYPE
of host files (S.7) with no conversion.

### 2026-12-08 — the review, and subtask 2

The author took every recommendation ("The review").

Subtask 2, `internal/hfs`:

- `vmsdef`'s `hfsmessages.go`: the HFS facility (0xFFE) and its three
  conditions, found by `LookupMessage`; D.10 records why the plan's
  other HFS conditions became VMS's.
- `hfs.Context`: the system's `Openers`, the process's `MayUse` gate,
  and the `Fallback` reader for govax's own files by a bare name (read
  only; `Stat` doesn't see them, as they have no host date).
- `hfs.File` (`file.go`): `ModeRead`, `ModeWrite` (replacing at close
  through `CreateTemp`, moved here from `rms`'s `createTemp`, which
  stays until subtask 7 moves its caller; or `Options.Direct`),
  `ModeAppend`, `ModeUpdate`; text lines and counted records
  (`GetRecord`, `PutRecord`), bytes (`Read`, `Write`), blocks
  (`ReadBlocks`, `WriteBlocks`, vbn 0 at the position), one position for
  all of them (a write drops the record reader's read-ahead), `Size`,
  `Flush`, `Close`, `Discard`.
- By name (`names.go`): `Stat`, `Delete`, `DeleteDirectory`, `Rename`,
  `CreateDirectory`, `Search` (D.5's wildcards; a name beginning with a
  dot, as the temporary files are, matches only a pattern that begins
  with one: govax's choice, as a host shell's glob has it), and
  `MatchWild`. Case is ignored where the host's file system ignores it,
  found by asking whether the directory's name in the other case is the
  same directory.
- The sharing table moved from `rms/hostshare.go` to `hfs/sharing.go`
  (`hfs.Openers`, `Claim`, `MayDelete`), its operations RMS's bits
  (`rms`'s `TestOpsMatchHFS`); `corevms.System.HostOpeners` and EXE$OPEN
  use it, their behavior unchanged.
- Found on the way: Go counts ENOTEMPTY as `fs.ErrExist`, so the host's
  error numbers are mapped before the portable tests, or a directory not
  empty would be RMS$_FEX.
- `corevms`'s `TestNoUncheckedHostAccess` names `hfs`'s `Context.Open`
  (asks `MayUse` first) and `CreateTemp` (beside a file `Open` asked
  for).
- Tests: `hfs`'s `TestTextRecords`, `TestReplaceOnClose`,
  `TestNewAndDiscard`, `TestDirectAppendUpdate`, `TestCountedRecords`
  (against `internal/obj`'s reader and writer, and across an end of
  block), `TestBytesAndBlocks`, `TestMixedModes`, `TestFileStatuses`,
  `TestFallback`, `TestSharing` (a hard link is the same file),
  `TestDeleteAndRename`, `TestStat`, `TestSearch`, `TestMatchWild`,
  `TestStatusMessages`, `TestFacilityUnused`, `TestHostStatus`,
  `TestErrorText`. The tests compile for Linux and Windows too.

### 2026-12-08 — subtask 3

`internal/hfsrtl`, HFSRTL's twenty routines over `hfs`:

- **The vector** (`routines.go`): D.5's routines in its order, 8 bytes
  apart, codes 7000 on; `Register` in `machine.go` beside SECURESHR's,
  `Links` in `machine.ShimTable` (so LINK resolves `HFS$` names from
  `GovaxSymbols` with no options file, whether or not the system
  libraries are configured: govax's tables are always LINK's last
  source), and HFSRTL in `runtimeLibraries` (D.3, changed).
- **The constants** (`vmsdef/hfsdefs.go`): the `HFS$K_` modes (READ 1,
  WRITE 2, APPEND 3, UPDATE 4), the `HFS$M_` flags (HOST, NEW, DIRECT,
  SHRGET, SHRPUT, VARIABLE, DELETE, DIRECTORY, REPLACE, FOLD), the
  `HFI$_` item codes, and `HFSDefinitions`, the table subtask 4 publishes.
- **Per image** (`state.go`): open files and searches by handle, kept as
  image data, whose `Rundown` closes what the image left open, a file
  written whole committed; the last failure's host text, per image and
  per handle, for `HFS$GET_ERROR`. A handle is never 0.
- **Names**: each routine that names a file places it by `Session.Side`
  (`HFS$M_HOST` for `/HOST`); a name RMS places on a volume is
  `HFS$_NOTHOSTFILE`, which, its low bit clear, an `HFS$OPEN` or
  `HFS$DELETE` returns as its failure. A name's trailing blanks are
  dropped (a PL/I `CHARACTER` string's padding). `HFS$PARSE` and
  `HFS$OPEN` add the default type by `FileLocation.WithDefaultType`'s
  rule, and with `HFS$M_FOLD` find the host's spelling
  (`rms.FoldHostPath`); without it a name is used as given, as the Go
  commands use it.
- **Choices made in the code** (govax's own, no VMS to settle them):
  - Success is RMS$_NORMAL, as RMS's services return, except
    `HFS$CREATE_DIRECTORY` (SS$_CREATED or SS$_NORMAL, `LIB$CREATE_DIR`'s)
    and `HFS$IS_HOST_FILE` (HOSTFILE or NOTHOSTFILE).
  - A name result too long for the caller's string is cut short,
    RMS$_ESS ("expanded string area too short", RMS's own for a name
    that doesn't fit); a record, RMS$_RTB, with the record's whole length
    returned, as RMS's RSZ gives it.
  - `HFS$OPEN` writes the name it tried to its result even when the
    open fails, so a program can name the file it couldn't open.
  - `HFS$CLOSE` lets the handle go (and zeroes it) even when the close
    fails.
  - `HFS$SEARCH` is called as `LIB$FIND_FILE` is: context 0 starts a
    search; RMS$_NMF after the last, context 0 again.
  - An item code `HFS$GET_ATTRIBUTES` doesn't know is SS$_BADPARAM. For
    an open handle the size is what the file holds now; the date and the
    rest are the host file's of its name.
- `vmstime` (the VMS time of `HFI$_REVISED`) is the `ods2` leaf `anl`
  already imports; CLAUDE.md's list names `hfsrtl` beside it.
- Tests: `TestTables`, `TestVectorOrder`, `TestModes`,
  `TestWithDefaultType`; and three MACRO programs, assembled, linked
  with no options file, and run on a system (`consoletest.NewSystem`)
  against a host directory of the test's own: `TestProgram` (both
  answers of `HFS$IS_HOST_FILE`; a file written and read back by records
  to RMS$_EOF; a missing file, RMS$_FNF; `HFI$_SIZE`; blocks 2, then on,
  short at the end, then RMS$_EOF; rename; delete, then RMS$_FNF; a
  directory made, SS$_CREATED, then SS$_NORMAL; a search to RMS$_NMF),
  `TestProgramMore` (`HFS$PARSE` with `.LIS`; a volume's name,
  NOTHOSTFILE; bytes written, the position read and set, a block written
  past the end, read back; RMS$_RTB with the whole length; a closed
  handle, RMS$_IFI; `HFS$GET_ERROR`'s text; close with `HFS$M_DELETE`; a
  search ended early; a file left open at exit, committed), and
  `TestProgramPrivilege` (with `vax.sysprv.host` on and SYSPRV off,
  `HFS$IS_HOST_FILE` answers and `HFS$OPEN` and `HFS$DELETE` are
  RMS$_PRV, the file kept).

### 2026-12-08 — subtask 4

The definitions, so a program in any of the three languages names
HFSRTL's constants, conditions, and routines without writing them:

- **`GovaxDefinitions`** (`vmsdef/govaxdefs.go`) now has
  `HFSDefinitions` merged in (`withHFS`), so LINK's `GovaxSymbols`, the
  MACRO library, and both compilers' modules have them. Its doc gains
  the HFS families' rule for values: VMS has no `HFS$` or `HFI$` name,
  so nothing of VMS's needs keeping clear of; the conditions are the HFS
  facility's.
- **One module, `$HFSDEF`**: `DefinitionFamilies` gives it `HFS$` and
  `HFI$`, and `mkdefs`' `addGovaxDefinitions` takes a govax name's macro
  from that table (`vmsdef.DefinitionModuleOf`) before its prefix, so
  `HFI$_SIZE` is `$HFSDEF`'s in MACRO as in FORTRAN and PL/I rather than
  a `$HFIDEF` of its own. `go generate ./internal/bootdata` remade the
  definitions source and the macro library; the subtask 3 MACRO tests now
  call `$HFSDEF` instead of writing the numbers.
- **PL/I** (`pli/sysdef/hfs.go`): a module per routine,
  `%INCLUDE HFS$OPEN;`, made by `routineLines` as the LIB$ modules are,
  from a hand-written table whose arguments give their descriptors
  outright: names, buffers, and records `CHARACTER(*)`; handles, modes,
  flags, and counts `FIXED BINARY(31)`; a returned length (15) where
  HFSRTL writes a word; a byte position, a quadword VAX-11 PL/I has no
  integer for, `(2) FIXED BINARY(31)`; the item list `ANY`. Each returns
  `FIXED BINARY(31)`, `OPTIONS(VARIABLE)` where an argument is optional,
  so `HFS$GET_ATTRIBUTES(, H, ITEMS)` names a file by its handle.
- **FORTRAN** (`fortran/sysdef`): `$HFSDEF`'s constants, then each
  routine `INTEGER*4` and `EXTERNAL`, so `ISTAT = HFS$OPEN(...)`
  compiles under `IMPLICIT NONE` with only the `INCLUDE`.
  `TestPlannedModules` counts `$HFSDEF`'s 24 names.
- **The routine list** is `vmsdef.HFSRoutines`, in the vector's order;
  `hfsrtl`'s `TestTables` and PL/I's `TestHFSModules` hold their tables
  to it, so a routine added to HFSRTL and not to the compilers fails a
  test.
- Seen on the way, as designed: a result string shorter than the host
  path makes `HFS$OPEN` fail with RMS$_ESS and open nothing, as RMS's
  `$OPEN` fails for an expanded string area too short. A program wants a
  result buffer of 255.
- Tests: `pli/sysdef`'s `TestHFSModules` (`HFS$OPEN`'s whole text,
  every routine's module, `$HFSDEF`'s names) and `TestHFSCalls` (every
  routine called: constants as dummies, arguments left out, a position,
  an item list); `fortran/sysdef`'s `TestHFSCalls`; and, run end to end
  in `hfsrtl` (`compilers_test.go`), `TestPLIProgram` (a file written by
  records, opened again with a default type and its name returned, read
  to RMS$_EOF, its position and blocks by handle, closed with
  `HFS$M_DELETE`, then RMS$_FNF) and `TestFortranProgram` (a host file
  read by records to RMS$_EOF, `HFI$_SIZE` by handle, `HFS$M_NEW` on a
  file that exists, RMS$_FEX).
- Documenting the definitions for users (USERS-GUIDE.md, the two
  language manuals, HELP) is subtask 9's, with the rest of HFSRTL.

### 2026-12-08 — subtask 5

DCLSHR and TYPE.EXE type host files, as the Go TYPE does:

- **`DCL$FILE_LIST`** reads `/HOST` (`FILE_LIST.HOST`) and the default
  name's type (`FILE_LIST.DEFAULT_TYPE`, ".LIS" of '.LIS', ".TXT" of
  'SYS$LOGIN:*.TXT;').
- **`DCL$NEXT_FILE`** asks `HFS$IS_HOST_FILE` of each element
  (`HFS$M_HOST` with `/HOST`); one on the host is `DCL_HOST_FILE`'s,
  with no `$PARSE`, no search, and no related file. `DCL_HOST_FILE`:
  `HFS$PARSE` with the default type; `HFS$GET_ATTRIBUTES` (RMS$_PRV:
  OPENIN); with a selection qualifier, a file not there, or one
  `DCL_HOST_SELECTED` leaves out, SEARCHFAIL over RMS$_FNF; then
  `DCL_CONFIRMED`. The file comes back with `DCL$M_HOST` (and
  `DCL$M_LIST` in a list). A host element passed over at /CONFIRM goes
  on to the next (a labeled null statement ends the loop's body).
- **`DCL_HOST_SELECTED`** (DCLSELECT.PLI) is `HostSelectFile`'s rule in
  PL/I: the last part of the path split at its last dot, upper case,
  version 1, no directory (`/EXCLUDE` through `DCL_EXCLUDES`); the
  process's UIC (`LIB$GETJPI`); `HFI$_REVISED` for every date kind.
- **TYPE.PLI**: `TYPE_FILE` gives a `DCL$M_HOST` file to
  `TYPE_HOST_FILE`, which opens it (`HFS$K_READ`, `HFS$M_SHRGET` and
  `SHRPUT`, as `TYPE_FILE`'s `$OPEN` shares), writes each
  `HFS$GET_RECORD` as a line, with no heading, through the same
  `ADD_TEXT`/`END_LINE`/`SHOW_LINE` (so /PAGE pages it), and ends at
  RMS$_EOF; an open's RMS$_FNF is SEARCHFAIL, another failure OPENIN,
  a read's READERR. A line over 32,767 characters is shown cut short
  (RMS$_RTB) and the next follows: TYPE.EXE's line limit, unconfirmed
  against anything, as there is no VMS to ask.
- **DCLSHR.INC** documents host files, `DCL$M_HOST` (4), and the
  contract's `/HOST`; FILELIST.INC has the two new members and
  `DCL_HOST_SELECTED`; MYTYPE.CLD has `QUALIFIER HOST`. DCLSHR.OPT's
  GSMATCH is LEQUAL,1,2: a program built for minor 1 wouldn't know to
  open a `DCL$M_HOST` file with HFSRTL.
- **The build** (`dclshr/build`) passes `hfsrtl.Links()` to
  `BuiltinSources`, so LINK resolves the `HFS$` names when the
  committed images are built; `go generate ./internal/dclshr` remade
  DCLSHR.EXE and TYPE.EXE, and BUILDDCLSHR.COM on govax still makes the
  same images (`TestBuildProcedure`).
- **The Go TYPE** (`dclcmd/type.go`): a host directory is OPENIN over
  HFS$_ISDIR (an `hfs.Error`), as TYPE.EXE has it, instead of the
  catch-all BADFILESPEC; found after the /CONFIRM question, as the
  image's open finds it.
- Tests (`dclshr/host_test.go`), each command run as MYTYPE (MYTYPE.CLD
  has no handler, so the image runs) and as TYPE (the Go handler, which
  CONSOLE.DCL still sends host files to until subtask 6), output and
  `$STATUS` the same, some spelled out: `TestTypeHostFiles` (a path, the
  default type, a file not there, lists, a host file after a volume's,
  `/HOST` before and after the parameter, `/EXCLUDE` with and without a
  directory, `/SINCE`, `/BEFORE`, the date kinds, `/BY_OWNER`, an empty
  file, a directory) and `TestTypeHostConfirmAndAccess` (/CONFIRM's
  answers, a missing file asked about and then not found, a directory,
  govax's own `startup.com` by a bare name, and `vax.sysprv.host`
  without SYSPRV).
- The author's suggestion (2026-12-08): the CLI could take a dotted
  name for a parameter's own qualifier, `CLI$PRESENT('SOURCE.HOST')`.
  TYPE doesn't need it: its `/HOST` is the command's. govax's
  `/parameter=` qualifiers (COPY's `/HOST` under each file parameter,
  BACKUP's under its input) are where it would: a bare
  `CLI$PRESENT('HOST')` finds only the first. Left for the native
  command that needs it; an entity path is the CDU manual's keyword
  path today, so `PARAM.QUAL` would be govax's extension, a parameter's
  label naming its own qualifier, tried after the keyword paths.
- README.TXT still says the Go TYPE types host files: true until
  subtask 6 routes them to the image, which updates it.

### 2026-12-08 — subtask 6

TYPE.EXE is TYPE for host files too:

- **CONSOLE.DCL**: TYPE's `qualifier host` without `/handler`, the
  verb's comment rewritten. **`dcl.Result.NeedsHandler`** loses its
  `$file` rule and its argument (`NeedsHandler()`), `dclshell`'s
  `hostFile` goes, and the `/handler` mechanism stays, with no user now
  (`TestNeedsHandler`: a host path no longer needs the handler).
- **Found by the oracles, fixed in DCLSHR**: with the default directory
  on the host, `HFS$IS_HOST_FILE` places SYS$INPUT, and a logical name
  DCL's OPEN defined, on the host (`Session.Side` takes a name with no
  punctuation as a bare host name), so TYPE.EXE looked for
  `SYS$INPUT.LIS`. The Go TYPE asks about those first (`TypeDCL`).
  `DCL$NEXT_FILE` now `$PARSE`s an element first (not with `/HOST`),
  takes a process-permanent file (NAM$M_PPF) as before, and only then
  asks `HFS$IS_HOST_FILE`; a `$PARSE` failure is the element's failure
  after the host test, so a host path RMS can't parse still goes to the
  host. Images regenerated.
- **The oracles**: `installStartedTypeImage` (`typeimage_test.go`) is
  probe50f's STARTUP.COM and `InstallTypeImage` preamble, factored out;
  probe50i's and probe50v's oracles, whose default directory is on the
  host (`TYPE NOSUCH.TXT`, `TYPE SYS$INPUT` in decks, `TYPE INFILE` of
  an OPEN file), call it and join `TestTypeImageOracles`. With
  `GOVAX_TYPE_IMAGE=1` the whole console suite passes (66 s). The rest
  of dcl50's oracles, and the FORTRAN and PL/I corpora, run with no
  system volume, so the handler; that is unchanged (Phase 154, D.1).
- **dclshr's tests**: `TestTypeHostFiles` and
  `TestTypeHostConfirmAndAccess` now compare a system whose TYPE is
  TYPE.EXE with one whose TYPE is the handler (TYPE.EXE deleted), as
  `TestTypeSelection` does, MYTYPE no longer needed for it.
  `TestTypeHandlerCases` shows the image types a host path (with
  `/HOST` before or after it): with `TYPE$DEFAULT_FILESPEC` ".TXT", a
  host name with no type is host.txt to the image and host.lis to the
  handler, which still types host files once TYPE.EXE is deleted.
- **Documents changed with the behavior**: TYPE's HELP (the image reads
  host files; the built-in TYPE runs only when TYPE.EXE is missing),
  USERS-GUIDE.md's `/image=` passage (no command has a `/handler`
  qualifier now), DCLSHR's README.TXT, and Phase 154's host-file items
  marked resolved in place.

### 2026-12-08 — subtask 7

RMS's host branches and EXE$OPEN on `hfs`, every open a claim in one
table:

- **One table.** The system's `hfs.Openers` moves to RMS's mount table
  (`MountTable.HostOpeners`), which every process's session shares and
  which outlives a VMINIT, as the volumes' openers do;
  `corevms.System.HostOpeners()` is it (or the system's own, with no
  mount table), and `Environment.HostContext` is a process's `hfs`
  context (the gate, the table, the fallback), HFSRTL's too. A VMINIT
  deletes every process first, so no claim outlives its opener.
- **RMS's whole-file reads** (`readHostFile`: ReadRawFile,
  ReadRecordFile, COPY's host source, EDIT's read) open through
  `hfs.Context.Open` with the reader's sharing (`ReaderSharing.hostOps`,
  RMS's `sharingOps` cast): TYPE's shares everything, every other
  reader shares reading, as on a volume (Phase 155's readhold.go). A
  conflict is a `*LockedError`, so each command says RMS$_FLK in its own
  message, as for a volume file; any other failure is the host's own
  error, as before (`hostFailure`: `os.IsNotExist` doesn't look inside
  an `*hfs.Error`), so no message moved. The Go TYPE reads a host file
  sharing everything, as TYPE.EXE's `HFS$OPEN` does. `hfs.File.ReadAll`
  is new.
- **Writes** (`writeHostRecords`, EDIT's write-back: `writeHostFile`)
  are `hfs`'s ModeWrite, replacing at close, the claim on the new file
  (D.8): a program reading the old file isn't in the way and keeps what
  it had. RMS's own `createTemp` and EDIT's `replaceHostFile` go.
- **DCL's OPEN** of a host file is an `hfs.File`: /READ ModeRead,
  /WRITE ModeWrite in place (Direct), /APPEND and /READ/WRITE
  ModeUpdate, with the open's FAC and /SHARE as its access and sharing.
  So OPEN/WRITE keeps TYPE out of a host file as of a volume file
  (dcl50's F9), and an OPEN conflicts with a program's open.
  `hostOpenStatus` goes (`hfs.Status`). A last line with a CR and no
  LF now keeps the CR, `hfs`'s rule (D.7), where the old reader dropped
  it.
- **Attributes and CREATE/DIRECTORY** of a host file: `hfs.Stat` and
  `hfs.CreateDirectory` a level at a time (so each level still says
  whether it was made).
- **LIBRARY's and LBR$OPEN's hold** on a host library is a claim to
  read, write, and update, sharing nothing (`HoldHostFile`), in place of
  a name in the mount table: another hold, a reader's `ReadShared`, a
  program's open, and DCL's OPEN are refused, and the holder reads the
  file through its hold (`UpdateHold.Read`, outside the table), as it
  does a volume library. `ReadShared` is ReadRawFile now, whose host
  read claims as a volume read does. The holder lets go before it
  rewrites, as before, so a claim on the file (not the name) is enough.
- **EXE$OPEN** opens through `hfs` (`exeOpenMode`: read-only ModeRead,
  O_APPEND ModeAppend, O_TRUNC or a new file ModeWrite in place, any
  other write ModeUpdate; a missing file without O_CREAT fails), its
  descriptors `*hfs.File`s; EXE$READ and EXE$WRITE are `Read` and
  `Write`. The gate is the context's MayUse.
- **Tests**: `rms`'s `hostclaims_test.go` (a program's write refuses
  TYPE's and COPY's reads and a whole-file read, and a writer sharing
  reading lets TYPE in and not COPY; a rewrite around a reader; DCL's
  OPEN among the openers; the update hold), and `corevms`'s
  `TestShimExeOpenAndCommands` (EXE$OPEN to write refuses TYPE's and
  COPY's reads; a program's read doesn't). `TestNoUncheckedHostAccess`
  loses five functions that now reach the host only through `hfs`.
- **Documents**: VAX-VMS-INTERNALS.md's host passage, DEVIATIONS.md's
  host library hold (still open: an LBR$OPEN to read takes no hold, and
  nothing outside govax sees them), and Phase 155's and Phase 49's
  passages and PLAN.md's summary marked in place.

### 2026-12-08 — subtask 8

The commands' own host data files on RMS or `hfs`, and the rest of RMS's
host content with them:

- **The rule.** A host file's content (an open, a read, a write, a
  create) goes through `hfs`, where the gate, the sharing table, and the
  status mapping are. Outside RMS, no command touches a host data file
  but through RMS or `hfs`: RMS's new `Session.HostContext` (the
  session's table, no fallback), `HostStat` (`hfs.Stat`, a failure the
  host's own error as RMS's callers have it), and `ReadHostFile` (a
  whole read of exactly the path, sharing reading). Inside RMS, a look
  at a name (a stat), making directories, and setting a date stay on
  `os`: they touch no file's content, so no opener could object, and
  `hfs` has no date to set.
- **The commands.** TYPE's selection and its directory check
  (`HostSelectFile` now takes `hfs.Attributes`), an output named as a
  host directory (`filenames.go`), FORTRAN's /MODULE directory, LINK's
  shareable images (through the locator's host step and beside a host
  library: `ReadRawFile` and `ReadHostFile`, each a claim), and the
  existence check for a host image (`sysimage.go`) use RMS's.
  **F$SEARCH**'s host files are `hfs.Context.Search`'s, HFS$SEARCH's,
  less directories: `?` now matches one character, a name beginning with
  a dot only a pattern that does, and case is ignored where the host's
  file system ignores it (macOS's, as usually set up), not on Linux,
  where the old search ignored it always. A name with no wildcard is
  itself if it's there, as spelled. **@'s /OUTPUT** on the host with no
  process is DCL's OPEN/WRITE of it (`OpenDCLFile`), as with one, and
  its last line gets a line feed. **EXE$OPEN**'s look for the file asks
  its own context's `Stat`.
- **RMS's other host content**, which subtask 7 left: COPY's host output
  (written whole through `writeHostFile`, replacing the old file at
  once; `/IGNORE`'s restart is a buffer reset), BACKUP's host save set
  (made through `hfs`'s ModeWrite, whole at Finish, discarded by
  Release; read sharing reading only, so a program writing it is RMS$_FLK
  to BACKUP, as for a volume save set, and BACKUP keeps a writer out),
  the restore of a file to the host (`hfs`'s New: an existing file is
  still `OutputExistsError`), and BACKUP/COMPARE's read of a host file
  (`ReadHostFile`). `hfs.File.ReadAt` is new, for the save set's reader.
- **What stays on `os`, and why** (corevms's `hostAccessReasons` names
  each with its reason):
  - SPAWN/HOST's /INPUT and /OUTPUT (`spawnhost.go`): the host program
    reads and writes them as its own standard input and output; govax
    only opens them to hand over, and the program's I/O isn't govax's.
  - RUN's host image and a host shareable image
    (`machine/imagesource.go`, and `image.go`'s look for one): the
    image activator's page source, which a mapped section keeps open as
    long as it lives, past any command. A LINK over it replaces the file
    (D.8), so no running image is written under it; a program's
    EXE$OPEN or HFS$OPEN to update it is the case not covered.
  - govax's own files: the grammars, the editor's program and scratch
    copy, `vax.library`'s files (`syslib.go`), `--path` (respath), the
    page file, the queue database, the authorization file, the SSH host
    key, lock files, pseudo-terminals, containers and the system volume
    (`defvolume.go`, `init_container.go`, `sysvolume.go`), and the ROM
    and NVRAM files. They're configuration, not a program's business.
  - RMS's name lookups: `FoldHostPath`, `WithDefaultType`, the image
    locator's (`shareable.go`), and the stats and directory making named
    above.
- **Tests**: `hfs`'s `TestReadAt`; `rms`'s `TestHostSaveSetSharing`,
  `TestCopyToHostReplaces`, and `TestReadHostFileAndStat`; `dclshell`'s
  `TestHostSearch`. `TestNoUncheckedHostAccess` loses eight functions.

### 2026-12-08 — subtask 9

The documents:

- **USERS-GUIDE.md**: Appendix B's new "The host file library
  (HFSRTL)": the routines, how they're called and what they return,
  writing and sharing, the gate, `$HFSDEF` in the three languages, and a
  PL/I program that numbers a host file's lines, run on govax for the
  example's output. TYPE's section no longer says the built-in TYPE runs
  for a host file or `/HOST` (only when TYPE.EXE is missing); "Files
  another process has open" has host files among govax's openers, a
  whole-file write replacing the old file, and what govax can't see;
  "Who may use host files" names HFSRTL; "How a program reaches VMS"
  points to HFSRTL for host files.
- **PLI-MANUAL.md**: 12.3 has the `HFS$` modules and `$HFSDEF`; 12.7's
  `DCL$NEXT_FILE` gives `DCL$M_HOST`, and its table names the `HFS$`
  routines DCLFILES.PLI and TYPE.PLI call. **FORTRAN-MANUAL.md**'s
  section 8 has `INCLUDE '($HFSDEF)'`.
- **VAX-VMS-INTERNALS.md**: `hfs` in 2.2's table and `hfsrtl` in 2.3's;
  9.12 has HFSRTL among what reaches the host, the rule for commands, the
  replacing write, the exceptions, and `hfs`'s conditions; the gate's
  paragraph names the `HFS$` routines; 9.14 calls HFSRTL govax's own;
  10.5's codes table gains SECURESHR's (6000) and HFSRTL's (7000).
- **HELP**: no change. The library has no topic for LIB$ routines, so
  HFS gets none (the subtask's condition); TYPE's topic already said
  TYPE.EXE reads host files with HFSRTL (subtask 6).
- **The examples directory's DCLSHR sources** needed nothing more: its
  README.TXT and sources were updated with the images at subtask 5, and
  the system volume's copy is the embedded one.
- **Test**: `hfsrtl`'s `TestUsersGuideExample` runs the guide's PL/I
  program and holds it to the output the guide shows, and the missing
  file's messages to the guide's description.
- **CLAUDE.md**'s map has `internal/hfs` and `internal/hfsrtl`, TYPE's
  fallback only for a missing image, and Phase 156 among the latest;
  **PLAN.md** has the summary and the index row.

### 2026-12-08 — subtask 10

The checklist below: what the automated tests can't reach (a person's
own program, real terminals, two people at once, an SSH session's
privileges). The phase's code and documents are done; the checks wait on
the author, and their results go in this log.

## Hands-on checks by the author

Each on a govax with its system volume. For 3 to 6, a multiuser system
(`govax console` with the SSH listener) and two SSH sessions, A and B,
logged in as an ordinary user with no SYSPRV (B may be the same user);
a host directory both can reach, here `/tmp/hfs156`, with a few lines
in `/tmp/hfs156/notes.txt`.

1. **A program of your own against HFSRTL**, in PL/I, FORTRAN, or
   MACRO, linked with no options file: start from USERS-GUIDE.md's
   example in Appendix B, then try what it doesn't use, such as
   `HFS$SEARCH` over `*.txt`, `HFS$GET_ATTRIBUTES` (`HFI$_SIZE`,
   `HFI$_REVISED`), `HFS$RENAME` without and with `HFS$M_REPLACE`,
   `HFS$READ_BLOCK` of a host save set or image, and `HFS$DELETE`.
   Pass a failure's status to `LIB$SIGNAL`: a missing file says
   `%RMS-E-FNF`, a directory opened as a file `%HFS-E-ISDIR, file is a
   directory`, and `HFS$GET_ERROR` has the host's text.
2. **The guide's words.** Read Appendix B's section and PLI-MANUAL.md's
   12.3 and 12.7 as a programmer new to HFSRTL: is anything you needed
   for check 1 missing or wrong?
3. **TYPE of a host file without SYSPRV** (session A):
   `TYPE "/tmp/hfs156/notes.txt"` gives `%TYPE-W-OPENIN` over
   `-RMS-E-PRV`, before any `/CONFIRM` question, and so does `TYPE/HOST`
   of a file in the host directory govax was started in. Your own
   program's `HFS$OPEN` of the file returns `RMS$_PRV`.
4. **With SYSPRV** (an account authorized to hold it, `SET
   PROCESS/PRIVILEGES=SYSPRV`): the same commands type the file;
   `TYPE "/tmp/hfs156"` gives OPENIN over `-HFS-E-ISDIR`; a missing file
   `%TYPE-W-SEARCHFAIL` over `-RMS-E-FNF`; `/SINCE`, `/BEFORE`, and
   `/CONFIRM` work on a host file. `SET PROCESS/PRIVILEGES=NOSYSPRV`
   and the next TYPE is refused again.
5. **Sharing between the sessions** (both with SYSPRV): in A, `OPEN/WRITE
   F "/tmp/hfs156/new.txt"` and `WRITE F "x"`. In B, `TYPE` and `COPY`
   of it fail with `-RMS-E-FLK`. In A, `CLOSE F`; B's TYPE now works.
   Again with `OPEN/WRITE/SHARE=READ` in A: B's TYPE works, B's COPY
   still gets `-RMS-E-FLK`. A program of yours holding the file with
   `HFS$OPEN` to write (wait in it with `LIB$WAIT`) does the same to
   B's TYPE and COPY.
6. **A write replaces, around a reader**: in A, `OPEN/READ R
   "/tmp/hfs156/notes.txt"` and `READ R LINE` once. In B, `COPY` a
   volume file over `/tmp/hfs156/notes.txt`: it works. In A, the next
   `READ R LINE` still reads the old file's second line; `CLOSE R`, and
   `TYPE` shows the new file.
7. **On a host whose file system has case** (Linux, or a case-sensitive
   APFS image on macOS): `WRITE SYS$OUTPUT F$SEARCH("/tmp/hfs156/*.TXT")`
   finds `notes.txt` on macOS's usual file system and nothing on a
   case-sensitive one, as `HFS$SEARCH` does (subtask 8's change); say
   whether that is what you want.

## Where things stand

- The author's hands-on checks (subtask 10), above.
- A dotted CLI name for a parameter's own qualifier (subtask 5's log),
  for a later native command with `/parameter=` qualifiers.
