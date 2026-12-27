# Using tapes

This manual describes magnetic tapes in govax from a user's point of
view. It covers the following tasks:

- loading reels into tape drives
- writing and reading files on labeled tapes
- continuing a tape on several reels
- positioning a tape with SET MAGTAPE
- backing up to tape
- backing up unattended, with the vault as the operator
- looking at a tape from the host
- exchanging tapes with a VMS system that runs on SIMH

Each section shows a task with a short example, and links to the
user's guide (`USERS-GUIDE.md`) for every command and qualifier. The
examples were run on govax, on a node named GOVAX.

## Contents

1. [Tapes in govax](#1-tapes-in-govax)
2. [Tape images](#2-tape-images)
3. [Tape drives](#3-tape-drives)
4. [Loading and unloading reels](#4-loading-and-unloading-reels)
5. [Labeled tapes](#5-labeled-tapes)
6. [Programs and files on a tape](#6-programs-and-files-on-a-tape)
7. [Volume sets](#7-volume-sets)
8. [Stackers](#8-stackers)
9. [The vault](#9-the-vault)
10. [Foreign tapes and SET MAGTAPE](#10-foreign-tapes-and-set-magtape)
11. [Backups on tape](#11-backups-on-tape)
12. [Tapes on the host](#12-tapes-on-the-host)
13. [Exchanging tapes with SIMH](#13-exchanging-tapes-with-simh)
14. [Features not yet supported](#14-features-not-yet-supported)

## 1. Tapes in govax

A VAX running VMS 7.1 stored data on reels of magnetic tape. A reel
went in a tape drive, an operator loaded it, and the drive read or
wrote it from start to end. govax works the same way, except that a
reel is a file on the host:

- A **tape image** is a host file that holds everything recorded on a
  reel. It is the same format that the SIMH emulator uses, usually
  with the extension `.tap`.
- A **tape drive** is a device named `MUA0:`, `MUA1:`, and so on.
  Each one behaves like a TU81 drive on a VAX.
- **Loading a reel** attaches a tape image to a drive. Unloading it
  detaches the image, and the drive is empty again.

Once a reel is in a drive, VMS commands use it as they do on VMS 7.1.
INITIALIZE and MOUNT prepare and mount a labeled tape. COPY, DIRECTORY,
TYPE, and the RMS services read and write its files. BACKUP writes
save sets to it. A program can also read and write a tape block by
block, with the `$QIO` functions of the magnetic tape driver.

govax was checked against VMS 7.1 on the SIMH VAX. The same commands
were run on both systems, and the tape images that they wrote were
compared record by record. A tape image that govax writes can be
loaded on the SIMH VAX, and one that VMS writes there can be loaded on
govax ([section 13](#13-exchanging-tapes-with-simh)).

## 2. Tape images

A tape image records the same things that a reel records, in order:

- **Records.** A record (a *block* to VMS) is a run of bytes that the
  drive reads or writes in one operation. VMS writes records of up to
  65,535 bytes. The image stores each record with its length before
  and after it, so that the tape can be read in both directions.
- **Tape marks.** A tape mark separates files. Two tape marks in a row
  mark the end of the recorded data.

An image has no header, label, or size of its own. An empty file is a
blank reel, which you can initialize and write on. A labeled tape holds
its own labels as 80-byte records, which INITIALIZE and COPY write
([section 5](#5-labeled-tapes)).

When a tape is written from the start again, the image is not
shortened. The old bytes after the new end of the data stay in the
file, where nothing reads them, as on a real reel. The command `govax
tape trim` removes them.

A reel also has a *capacity*, the point where a real reel reaches its
end-of-tape marker. The image doesn't record it. govax gives each reel
the capacity of a TU81 reel, 188,743,680 bytes, unless you specify
another one ([section 4](#4-loading-and-unloading-reels)). When a write
passes the capacity, the drive reports end of tape. A labeled tape then
continues on the next reel ([section 7](#7-volume-sets)).

A real reel has a little tape after its end-of-tape marker, and so
does a reel in govax. Writes continue past the capacity for a tenth of
the capacity, and at least 1 million bytes. That point is the reel's
*physical end*. A write that would pass it fails with the status
`SS$_ENDOFTAPE`, and nothing is written. The physical end keeps a
program that writes without stopping from filling the host's disk. A
reel with no capacity has no physical end either.

Four commands look at tape images directly, without starting a VAX:

| Command | Effect |
| --- | --- |
| `govax tape list FILE...` | Lists the records and tape marks, and where the data ends |
| `govax tape check FILE...` | Checks that images are well-formed. The exit status is 1 if one isn't |
| `govax tape create FILE...` | Creates blank reels (`--replace` replaces a file that exists) |
| `govax tape trim FILE...` | Removes the old bytes after the end of the data |

For example, `govax tape list` shows the reel that
[section 5](#5-labeled-tapes) writes. The 80-byte records are the
labels, and each 2,048-byte record is a block of a file:

```text
$ govax tape list work.tap
work.tap: 5636 bytes
      Offset  Object
           0  5 records of 80 bytes
         440  tape mark
         444  record of 2048 bytes
        2500  tape mark
        2504  4 records of 80 bytes
        2856  tape mark
        2860  4 records of 80 bytes
        3212  tape mark
        3216  record of 2048 bytes
        5272  tape mark
        5276  4 records of 80 bytes
        5628  tape mark
        5632  tape mark
        5636  end of data: the end of the file

  19 records (5456 bytes of data), 7 tape marks
  Record sizes: 80 (17), 2048 (2)
```

The format is described in full in [TAPE-FORMAT.md](planning/TAPE-FORMAT.md), for
readers who write their own tools.

## 3. Tape drives

`STARTUP.COM` defines the tape drives, four by default, `MUA0:` to
`MUA3:`. The configuration key `vax.tape.drives` specifies how many
drives there are, from 0 (no tape drives) to 16:

```text
$ SHOW DEVICES MUA

Device                  Device           Error    Volume         Free  Trans Mnt
 Name                   Status           Count     Label        Blocks Count Cnt
GOVAX$MUA0:             Online               0
GOVAX$MUA1:             Online               0
GOVAX$MUA2:             Online               0
GOVAX$MUA3:             Online               0
```

`SHOW DEVICES/FULL` displays the density, the format, and the status
that the drive reports, such as beginning-of-tape, end-of-tape, and
write-locked. Each drive has a security profile, like any other
device, which `SHOW SECURITY/CLASS=DEVICE` displays.

## 4. Loading and unloading reels

You load a reel in one of two ways:

- **From the host shell**, when you start govax. The option
  `--attach MUA0=FILE` loads a reel before anything else happens.
  `--attach-nowrite` loads it write-locked, and `--attach-create`
  creates a blank reel if the file doesn't exist. These options are
  the host user's choices, so they require no privilege.
- **From DCL**, with the SYSMAN command `CONTAINER ATTACH`, which
  requires the `OPER` privilege, as loading a drive is an operator's
  job. Each attach and detach is reported to the operators through
  OPCOM.

The following example creates a blank reel and loads it in `MUA1:`:

```text
$ MCR SYSMAN CONTAINER ATTACH/CREATE MUA1 "work.tap"
%%%%%%%%%%%  OPCOM  22-DEC-2026 11:29:49.22  %%%%%%%%%%%
Message from user SYSTEM on GOVAX
Container "work.tap" attached to _GOVAX$MUA1:

$ MCR SYSMAN CONTAINER SHOW

Containers on node GOVAX

Device               Container                Volume       Status
_GOVAX$DUA0:         govax-system.dsk         GOVAXSYS     mounted, static
_GOVAX$MUA1:         work.tap                 (none)       not mounted, static
```

`CONTAINER ATTACH` accepts the following qualifiers for a reel:

| Qualifier | Effect |
| --- | --- |
| `/CREATE` | Creates a blank reel if the file doesn't exist. Without it, a missing file is an error, so that a mistyped name doesn't become a blank tape |
| `/NOWRITE` | Write-locks the drive, like a reel without its write ring. Every mount is read-only |
| `/CAPACITY=m` | Gives the reel a capacity of m million bytes. 0 gives it none. Without it, the configuration key `vax.tape.capacity` applies |
| `/STEP` | Gives the drive a stacker ([section 8](#8-stackers)) |

A tape drive accepts only a reel. A disk container in a tape drive is
refused, so that INITIALIZE can't write tape labels over a disk. An
empty file, which could be either, goes in either kind of drive.

On a multiuser system, an administrator can list the containers that
operators may load in the file `containers.json`, in the root
directory of the profile. A name in the list then stands for a host
file, and the entry `"class": "tape"` holds a container to tape drives.
The user's guide describes the list in
[Containers in drives](USERS-GUIDE.md#containers-in-drives).

A reel in a drive is locked against other govax sessions. Another
session, or `govax tape` on the host, can't use the reel
(`-SYSMAN-E-BUSY`), unless both only read it, with `/NOWRITE`. The user's
guide has the details in
[Containers and other govax sessions](USERS-GUIDE.md#containers-and-other-govax-sessions).

`DISMOUNT` unloads the reel, as it does on VMS, and the drive is empty
again. `DISMOUNT/NOUNLOAD`, or a mount made with `/NOUNLOAD`, rewinds
the tape and leaves the reel in the drive. `CONTAINER DETACH` takes out
a reel whose volume isn't mounted.

## 5. Labeled tapes

A *labeled tape* holds files, each one with ANSI labels that name it
and record its attributes, as VMS writes them. A labeled tape has a
volume label of up to 6 characters. INITIALIZE writes the label, and
MOUNT checks it:

```text
$ INITIALIZE MUA1: WORK01
$ MOUNT MUA1: WORK01
%MOUNT-I-MOUNTED, WORK01 mounted on _GOVAX$MUA1:
$ COPY/LOG STOCK.TXT MUA1:
%COPY-S-COPIED, SYS$SYSROOT:[SYSMGR]STOCK.TXT;1 copied to MUA1:[]STOCK.TXT;1 (3 records)
$ COPY/LOG "./report.txt" MUA1:
%COPY-S-COPIED, "./report.txt" copied to MUA1:[]REPORT.TXT;0 (2 records)
$ DIRECTORY MUA1:

Directory MUA1:[]

STOCK.TXT;1         REPORT.TXT;1

Total of 2 files.
$ TYPE MUA1:STOCK.TXT
Stock check, week 1
widgets 40
gadgets 12
$ DISMOUNT MUA1:
```

A tape has no directories. VMS shows its files in the directory `[]`.
The second COPY copies a host file, which has no version. The message
names the output with version 0, as VMS does when the input has no
version for the output to take. The file on the tape is version 1.

A tape is read and written in order, so a file on a tape differs from
a file on a disk:

- A new file is written after the last file on the tape.
- A file can't be deleted, renamed, or changed in place. DELETE,
  RENAME, and SET FILE refuse it with the messages of VMS 7.1.
- Appending to a file loses any files after it on the tape.
- A search, such as DIRECTORY, starts at the position of the tape and
  wraps around to the beginning. Files are listed in the order of the
  tape, not in alphabetical order.

`DIRECTORY/FULL` shows each file's attributes from its labels. The
user's guide lists the commands that accept a file on a tape, and the
messages for the ones that don't, in
[Files on a tape](USERS-GUIDE.md#files-on-a-tape). MOUNT and
INITIALIZE, with their tape qualifiers (`/BLOCKSIZE`, `/OVERRIDE`,
`/NOUNLOAD`, and others), are described in
[MOUNT and DISMOUNT](USERS-GUIDE.md#mount-and-dismount).

A labeled tape is mounted for one process only, as on VMS. In a
multiuser system, other users can't list the tape, read or write its
files, or mount it while it is mounted. Their commands fail with
`-RMS-E-DNR` and `-SYSTEM-W-DEVALLOC`, as for a disk that another user
has mounted. MOUNT defines the logical name `TAPE$label` for the drive.

## 6. Programs and files on a tape

A program reads and writes a file on a labeled tape with the same RMS
services that it uses for a sequential file on a disk: `$CREATE`,
`$OPEN`, `$GET`, `$PUT`, `$CLOSE`, and the rest. The FORTRAN and PL/I
run-time libraries use these services, so an `OPEN` of a file on a tape
works in either language. The following rules apply:

- A file on a tape is always sequential.
- A new file has blocks of 2,048 bytes, unless MOUNT/BLOCKSIZE or the
  program specifies another size. A record must fit in a block.
- `$UPDATE`, `$DELETE`, and the other services that change a file in
  place return an error.

The MACRO-32 manual has two complete examples:
[A file on a tape with RMS](MACRO32-MANUAL.md#a-file-on-a-tape-with-rms)
writes and reads a file through RMS, and
[Reading and writing a tape](MACRO32-MANUAL.md#reading-and-writing-a-tape)
uses the `$QIO` functions of the driver on a foreign tape
([section 10](#10-foreign-tapes-and-set-magtape)).

## 7. Volume sets

A *volume set* is a labeled tape that continues on several reels, its
volumes numbered from 1. You mount a set by naming its labels in
order, with the first reel in the drive:

```text
$ MOUNT MUA1: RMS201,RMS202
```

When a file that is being written reaches the end of a reel, govax
finishes the volume and unloads the reel, and OPCOM asks the operators
for the next one:

```text
%%%%%%%%%%%  OPCOM  21-DEC-2026 09:13:00.98  %%%%%%%%%%%
Request 1, from user SYSTEM on GOVAX
MOUNT relative volume 2 (RMS202) on _GOVAX$MUA1:
```

An operator who is enabled for the TAPES class loads the reel with
`CONTAINER ATTACH` and answers with REPLY:

```text
$ REPLY/TO=1 "RMS202"
```

The program waits until the reel is loaded, and then continues. A file
that is read across the set, and DIRECTORY, COPY, and TYPE of the set,
ask for each volume they need in the same way. The operator's answers
are the following:

| Answer | Effect |
| --- | --- |
| `REPLY/TO=n "label"` | The reel in the drive is the volume asked for |
| `REPLY/INITIALIZE_TAPE=n "label"` | Initializes the reel in the drive with the label, for a new volume |
| `REPLY/BLANK_TAPE=n "label"` | Initializes a blank reel with the label without reading it. Requires the `VOLPRO` privilege |
| `REPLY/ABORT=n` | Refuses the request |

A reel with the wrong label is unloaded, and the operators are asked
again. On a single-user govax, nobody can answer a request, so the
command fails at once, unless the drive has a stacker
([section 8](#8-stackers)). The user's guide describes the rules in
full in [Files on a tape](USERS-GUIDE.md#files-on-a-tape) and
[REPLY](USERS-GUIDE.md#reply).

## 8. Stackers

A *stacker* loads reels in a drive one after another, like a DEC tape
loader that loads the next cartridge when the drive unloads one. A
stacker lets a volume set continue without an operator, even on a
single-user govax.

You give a drive a stacker when you load its first reel, with
`CONTAINER ATTACH/STEP`, or with `--attach-step MUA0=FILE` (or
`--attach-step-create`) from the host shell. The reels form a
*series*. The name of each reel is the name of the reel before it,
with the last number in the file name increased by one, and the number
keeps its width: `set_01.tap`, `set_02.tap`, and so on. With `/CREATE`,
each reel that doesn't exist is created blank, up to 99 blank reels in
one series. Without it, the series ends at the first file that doesn't
exist.

In the following example, a reel holds 1 million bytes, and COPY
writes a file of 1.2 million bytes. The stacker loads the second reel,
which is blank, and the file continues on it as volume `SET102`:

```text
$ MCR SYSMAN CONTAINER ATTACH/STEP/CREATE/CAPACITY=1 MUA2 "set_01.tap"
%%%%%%%%%%%  OPCOM  22-DEC-2026 11:33:59.32  %%%%%%%%%%%
Message from user SYSTEM on GOVAX
Container "set_01.tap" attached to _GOVAX$MUA2:

$ INITIALIZE MUA2: SET1
$ MOUNT MUA2: SET1
%MOUNT-I-MOUNTED, SET1 mounted on _GOVAX$MUA2:
$ COPY/LOG "./big.txt" MUA2:
%%%%%%%%%%%  OPCOM  22-DEC-2026 11:34:00.58  %%%%%%%%%%%
Message from user SYSTEM on GOVAX
Container "set_02.tap" loaded in _GOVAX$MUA2: by its stacker

%COPY-S-COPIED, "./big.txt" copied to MUA2:[]BIG.TXT;0 (15000 records)
$ SHOW DEVICES MUA2:

Device                  Device           Error    Volume         Free  Trans Mnt
 Name                   Status           Count     Label        Blocks Count Cnt
GOVAX$MUA2:             Mounted alloc        0     SET102            0     1   1
```

A blank reel that the stacker loads for writing is initialized with
the label that is asked for. If no label is asked for, the label is
the first four characters of the label of the volume before it,
followed by the volume number in two digits. A reel with another label
is unloaded, and the stacker loads the next one.

A stacker loads reels only in order. It can't load a volume before the
one in the drive, and it never initializes a blank reel for reading.
The operators are asked in these cases, as for a drive without a
stacker. For example, after the COPY above, `DIRECTORY MUA2:` searches
the set from its first volume. To read the set from the start,
dismount it, detach the reel, and load the first reel of the series
again with `/STEP`. Reading forward from the first reel needs no
operator: the stacker loads each volume in turn.

If another govax session has the next reel, the series ends there, and
the operators are told the reason.

`CONTAINER SHOW` adds `stepping` to the status of a drive with a
stacker. `CONTAINER DETACH` ends the series.

## 9. The vault

The *vault* is govax's automated operator for tapes. It plays the part
of a virtual tape library: a directory on the host that holds every
user's reels, and a robot that loads them. When MOUNT, BACKUP, or a
volume set asks for a reel by its label, the vault finds your reel of
that label, loads it in the drive, and answers the request, about a
second after it is made. No one has to be at a terminal, so a batch
job can back up a disk across several reels at night.

### Turning the vault on

The vault is off until you name its directory, with the configuration
key `vax.vault.path` or with the command line's `--vault` option, which
takes precedence. `--vault none` turns the vault off for one session. A
relative path is relative to the profile's root directory:

```text
$ govax config set vax.vault.path=vault
$ govax --vault ~/tapes/vault
```

The vault keeps each user's reels in a subdirectory named for the
user, each reel a tape image named for its label: `SMITH/WEEK01.TAP`.
The vault creates the directories it needs.

| Key | Meaning |
| --- | --- |
| `vax.vault.path` | The vault's directory, or `none` |
| `vax.vault.create` | `write` (the default) creates a reel that a save asks for, if the user has none of that label; `never` doesn't |
| `vax.vault.delay` | Seconds the vault waits before it acts, from 0 to 60 (1 by default) |
| `vax.vault.limit` | The most reels and disks each user can have in the vault (100 by default; 0 for no limit) |
| `vax.vault.capacity` | The capacity of each reel the vault creates or loads, in millions of bytes, from 1 (`vax.tape.capacity` by default, or a TU81's if that is 0: a reel in the vault always has an end) |
| `vax.vault.fallback` | What happens to a request the vault can't serve: `operator` (the default) leaves it to a person, `abort` aborts it |

### Mounting a reel from the vault

The `VAULT` command, govax's own, lists, creates, and deletes your
reels in the vault. In the following example, `VAULT CREATE` makes and
initializes a reel, and MOUNT asks for it. The drive is empty, so
MOUNT waits, and the vault loads the reel. The operators see what the
vault did in a message from the user VAULT, as an operator's terminal
and the operator log show it:

```text
$ VAULT CREATE DATA01
$ MOUNT MUA0: DATA01
%%%%%%%%%%%  OPCOM  22-DEC-2026 23:22:34.20  %%%%%%%%%%%
Message from user VAULT on GOVAX
VAULT loaded reel DATA01 of user SYSTEM in _GOVAX$MUA0:

%MOUNT-I-MOUNTED, DATA01 mounted on _GOVAX$MUA0:
$ COPY NOTES.TXT MUA0:
$ DISMOUNT MUA0:
```

DISMOUNT unloads the reel, and it goes back to the vault. A reel the
vault loaded is the vault's to take out again: before it loads another
reel in the same drive, it unloads one of its own that isn't mounted.
It never takes out a reel that someone else loaded.

When users share a drive, a reel the vault has just loaded for you is
held for you until you mount it. Another user's request for that
drive waits meanwhile, and once your volume is mounted it fails as for
any drive in use. The hold ends after a minute if you never mount the
reel, for example when your MOUNT was interrupted.

### Backing up through the vault

A save to a label that you don't have in the vault creates the reel,
initialized with the label. When the save set fills the reel, BACKUP
asks for the next volume, and the vault creates that reel too and
answers with its label. In the following example, each reel holds a
million bytes, so the save set takes two:

```text
$ BACKUP [WORK]*.*;* MUA0:WORK01.BCK/SAVE_SET/REWIND/LABEL=WORK01
%%%%%%%%%%%  OPCOM  22-DEC-2026 23:22:34.30  %%%%%%%%%%%
Message from user VAULT on GOVAX
VAULT created reel WORK01 for user SYSTEM in _GOVAX$MUA0:

%MOUNT-I-MOUNTED, WORK01 mounted on _GOVAX$MUA0:
%BACKUP-I-RESUME, resuming operation on volume 2
%%%%%%%%%%%  OPCOM  22-DEC-2026 23:22:34.30  %%%%%%%%%%%
Request 1, from user SYSTEM on GOVAX
Please mount volume WORK02 in device _GOVAX$MUA0:
BACKUP requests: Saveset WORK01.BCK, Volume number 02, write ENABLED

%MOUNT-I-OPRQST, Please mount volume WORK02 in device _GOVAX$MUA0:
BACKUP requests: Saveset WORK01.BCK, Volume number 02, write ENABLED
%%%%%%%%%%%  OPCOM  22-DEC-2026 23:22:34.30  %%%%%%%%%%%
Message from user VAULT on GOVAX
VAULT created reel WORK02 for user SYSTEM in _GOVAX$MUA0:

%BACKUP-I-OPREPLY, operator reply is "WORK02"
%MOUNT-I-MOUNTED, WORK02 mounted on _GOVAX$MUA0:
%MOUNT-I-RQSTDON, operator request canceled; mount completed successfully
%BACKUP-W-DENSITY, MUA0:[]WORK01.BCK; does not support specified density - default used
$ DISMOUNT MUA0:
```

BACKUP labels each later volume with the first four characters of the
label and the volume's number: WORK02, WORK03. Give each save set a
first label whose first four characters no other save set's label
shares, so that one save set's later volumes can never be another's
reels. The vault checks this too: before it loads a reel as a later
volume of a save set, it reads the reel's first file, and refuses a
reel that holds a different save set.

To restore or list the save set, name it as it was written. BACKUP
asks for the reel whose label is the first six characters of the save
set's name, unless `/LABEL` gives one, and the vault loads each volume
in turn. A save set named for its first reel, as `WORK01.BCK` is, needs
no `/LABEL`:

```text
$ BACKUP MUA0:WORK01.BCK/SAVE_SET/LIST
```

`VAULT SHOW` lists your reels, with each reel's size, when it was last
written, and its first file:

```text
$ VAULT SHOW
Vault of user SYSTEM

Label        Kind        Bytes  Last written       First file
DATA01       Reel         2864  22-DEC-2026 23:22  NOTES.TXT
WORK01       Reel      1009056  22-DEC-2026 23:22  WORK01.BCK
WORK02       Reel       451456  22-DEC-2026 23:22  WORK01.BCK

Total of 3 reels and disks, 1463376 bytes
```

`VAULT DELETE label` deletes a reel that isn't in a drive. The
complete command is described in [VAULT](USERS-GUIDE.md#vault).

### Volume sets

A volume set's next volume is served the same way. A file written past
the end of a reel gets its next volume from the vault, which creates
the reel blank and initializes it with the label, as an operator's
`REPLY/BLANK_TAPE` does. Reading the set back, the vault loads each
volume as it is asked for. For a set mounted with only its first
label, the vault names the later volumes as BACKUP does, from the
first four characters of the first label.

### Your reels and other users'

The vault loads only your own reels for your requests, and the VAULT
command shows and changes only your own. You need no privilege for
either, since the vault, not you, owns the host files. `VAULT
SHOW/USER=name` and `VAULT SHOW/ALL` show other users' reels, and
require OPER. The drives' protection still applies: a user who may not
use a drive can't mount a reel in it, from the vault or not.

### When the vault can't serve a request

The vault can't serve a request for a reel you don't have (when it may
not create one), for a reel that another govax session has, for a drive
that holds a reel someone else loaded, or when you have reached
`vax.vault.limit`. It then tells the operators
why, in a message from VAULT. If a person could answer the request (a
terminal enabled for TAPES, or for DISKS for a disk, with someone
logged in at it, other than the terminal that is waiting), the request
is left to them. Otherwise, the vault aborts it, and the command ends
as it would after an operator's `REPLY/ABORT`. A MOUNT that made no
request, the tape drive being empty, fails at once:

```text
$ MOUNT MUA0: NOSUCH
%%%%%%%%%%%  OPCOM  22-DEC-2026 23:22:35.70  %%%%%%%%%%%
Message from user VAULT on GOVAX
VAULT has no reel NOSUCH for user SYSTEM

%MOUNT-F-MEDOFL, medium is offline
```

With `vax.vault.fallback` set to `abort`, the vault aborts every
request it can't serve, even when a person could answer it.

### Disks in the vault

A disk can be kept in the vault too, as a container file named for
its label: `SMITH/PROJECT.DSK`. When MOUNT finds a disk drive empty
and asks the operators for the volume, the vault loads the disk, as it
loads a reel in a tape drive. The vault never creates a disk. To put
one in the vault, copy a container file there, named for the volume's
label.

### Unattended backups

`SYS$EXAMPLES:VAULT_BACKUP.COM` is a complete example of a nightly
backup through the vault, ready to submit to a batch queue. Every
Sunday it makes an image backup of a disk, and every other night an
incremental backup of the files changed since the night before. Each
run submits the next night's run first. Each weekday's reels are
reused a week later, and each Sunday's about a month later. Its
comments describe the strategy, the labels, and how to rebuild the disk
from the save sets:

```text
$ SUBMIT/NOPRINTER/AFTER="TOMORROW+01:00" -
_$ /PARAMETERS=(DUA1:,MUA0:,SYS$BATCH) SYS$EXAMPLES:VAULT_BACKUP.COM
```

The job's reels belong to the user that the job runs as. Run it as an
account with the privileges to read and record every file of the disk
(BYPASS or SYSPRV) and to make an image backup (LOG_IO).

## 10. Foreign tapes and SET MAGTAPE

A tape mounted with `MOUNT/FOREIGN` is read and written block by block,
without labels or files. A program uses the `$QIO` functions of the
magnetic tape driver to read, write, skip, and rewind it. VMS reads
tapes from other systems this way, and BACKUP mounts its tapes foreign
([section 11](#11-backups-on-tape)).

`SET MAGTAPE` positions a foreign tape from DCL. Each qualifier issues
one function of the driver. In the following example, the reel from
[section 5](#5-labeled-tapes) is mounted foreign and write-locked. A
skip of one file moves past the first tape mark, to the first block of
`STOCK.TXT`. A skip of one block moves past that block. A skip of 5
more blocks meets the tape mark after it and stops there:

```text
$ MOUNT/FOREIGN MUA1:
%MOUNT-I-WRITELOCK, volume is write locked
%MOUNT-I-MOUNTED, WORK01 mounted on _GOVAX$MUA1:
$ SET MAGTAPE MUA1:/SKIP=FILES:1/LOG
%SET-I-DEVSET2, MUA1: set to /SKIP_FILES = 1
$ SET MAGTAPE MUA1:/SKIP=BLOCK:1/LOG
%SET-I-DEVSET2, MUA1: set to /SKIP_RECORDS = 1
$ SET MAGTAPE MUA1:/SKIP=BLOCK:5
%SET-E-NOTSET, error modifying MUA1:
-SYSTEM-W-ENDOFFILE, end of file
$ SET MAGTAPE MUA1:/REWIND/LOG
%SET-I-DEVSET1, MUA1: set to /REWIND
$ DISMOUNT MUA1:
```

A foreign mount of a labeled tape keeps the volume label. DIRECTORY
and COPY can't use a foreign tape. The qualifiers of SET MAGTAPE are
listed in [SET MAGTAPE](USERS-GUIDE.md#set-magtape), and MOUNT/FOREIGN
in [MOUNT and DISMOUNT](USERS-GUIDE.md#mount-and-dismount).

## 11. Backups on tape

BACKUP writes a save set to a tape when you name the drive and the
save set, as in `MUA0:MON.BCK`. BACKUP mounts the tape itself, foreign,
and writes the save set as a file of the tape volume, so that the tape
holds several save sets one after another. With `/REWIND`, the save set
is the first file of a new volume. Without it, the save set follows the
last one on the tape.

Before it writes, BACKUP checks the label of the tape. The label is the
one that `/LABEL` specifies, or else the first six characters of the
save set name. If the tape doesn't match, BACKUP asks whether to quit,
use a new tape, or overwrite the tape. Give `/LABEL` with each save to
a tape that holds several save sets.

The following example is a week of backups on one reel. On Monday,
`/RECORD` saves every file of a directory and records the date of the
backup in each file. On Tuesday, `/SINCE=BACKUP` saves only the files
that changed since their last backup, here a new file. The restore
reads Tuesday's save set into another directory:

```text
$ INITIALIZE MUA0: WEEK01
$ BACKUP/RECORD/LOG SYS$SYSDEVICE:[PROJ]*.* MUA0:MON.BCK/LABEL=WEEK01/REWIND
%MOUNT-I-MOUNTED, WEEK01 mounted on _GOVAX$MUA0:
%BACKUP-S-COPIED, copied SYS$SYSDEVICE:[PROJ]REPORT.TXT;1
%BACKUP-S-COPIED, copied SYS$SYSDEVICE:[PROJ]STOCK.TXT;1
%BACKUP-I-STARTRECORD, starting backup date recording pass
$ COPY "./notes.txt" SYS$SYSDEVICE:[PROJ]
$ BACKUP/SINCE=BACKUP/RECORD/LOG SYS$SYSDEVICE:[PROJ]*.* MUA0:TUE.BCK/LABEL=WEEK01
%BACKUP-S-COPIED, copied SYS$SYSDEVICE:[PROJ]NOTES.TXT;1
%BACKUP-I-STARTRECORD, starting backup date recording pass
$ BACKUP/LIST MUA0:MON.BCK/REWIND
Listing of save set(s)

Save set:          MON.BCK
Written by:        SYSTEM
UIC:               [000001,000004]
Date:              22-DEC-2026 11:32:31.51
Command:           BACKUP/RECORD/LOG SYS$SYSDEVICE:[PROJ]*.* MUA0:MON.BCK/LABEL=WEEK01/REWIND
Operating system:  OpenVMS VAX version V7.3
BACKUP version:    V6.2
Written on:        _GOVAX$MUA0:
Block size:        8192
Group size:        10
Buffer count:      39

[PROJ]REPORT.TXT;1                                          1  22-DEC-2026 11:32
[PROJ]STOCK.TXT;1                                           1  22-DEC-2026 11:32

Total of 2 files, 2 blocks
End of save set

$ BACKUP/LOG MUA0:TUE.BCK SYS$SYSDEVICE:[RESTORED]
%BACKUP-S-CREDIR, created directory SYS$SYSDEVICE:[RESTORED]
%BACKUP-S-CREATED, created SYS$SYSDEVICE:[RESTORED]NOTES.TXT;1
$ DISMOUNT MUA0:
```

BACKUP leaves the tape mounted when it ends, so the next BACKUP of the
same drive continues from where the last one stopped. The restore
finds `TUE.BCK` after the listing of `MON.BCK` because the search
starts at the position of the tape.

BACKUP can also do the following with a tape:

- **Save an entire disk.** `BACKUP/IMAGE` saves a whole volume, and
  restores it to another disk as a copy of the volume.
  `BACKUP/INCREMENTAL` then restores the save sets of `/SINCE=BACKUP`
  on top of the image restore.
- **Save across reels.** A save set that reaches the end of a reel
  continues on the next one. BACKUP asks for each reel at the terminal,
  or through OPCOM, and checks its label. With a stacker, the next reel
  is already in the drive, so BACKUP checks its label without asking.
- **Compare.** `BACKUP/COMPARE` checks the files on a disk against a
  save set.

The qualifiers, and the tape qualifiers `/LABEL`, `/REWIND`,
`/[NO]ASSIST`, `/TAPE_EXPIRATION`, and others, are described in
[BACKUP](USERS-GUIDE.md#backup).

## 12. Tapes on the host

Four commands read and write labeled tapes on the host, without
starting a VAX. Each one mounts the reel in a tape drive of its own and
uses the same code as the VMS commands, so the result is the same as
on govax. A reel that is in a drive of a running govax is refused,
unless the drive is write-locked and the command only reads:

| Command | VMS equivalent | Effect |
| --- | --- | --- |
| `govax tape files FILE...` | `DIRECTORY MUA0:` | Lists the files on labeled tapes. `--full` lists them as `DIRECTORY/FULL` does |
| `govax tape extract FILE [DIR]` | `COPY MUA0:*.* DIR` | Copies the files on a tape to a host directory, which is created if it doesn't exist. `--select NAME` copies only the files that NAME matches |
| `govax tape build FILE LABEL [HOST...]` | `INITIALIZE`, then `COPY` | Creates a labeled tape and copies host files to it. `--replace` replaces a file that exists |
| `govax tape add FILE HOST...` | `COPY HOST MUA0:` | Copies host files to the end of a labeled tape |

For example, the following commands list the reel that
[section 5](#5-labeled-tapes) wrote, copy its files to the host, and
build a new tape:

```text
$ govax tape files work.tap
work.tap: volume WORK01

Directory MUA0:[]

STOCK.TXT;1         REPORT.TXT;1

Total of 2 files.
$ govax tape extract work.tap out
MUA0:[]STOCK.TXT;1 copied to "out/STOCK.TXT"
MUA0:[]REPORT.TXT;1 copied to "out/REPORT.TXT"
$ govax tape build kit.tap KIT001 stock.txt report.txt
kit.tap: volume KIT001 initialized
"stock.txt" copied to MUA0:[]STOCK.TXT;1
"report.txt" copied to MUA0:[]REPORT.TXT;1
$ govax tape add --binary kit.tap notes.txt
"notes.txt" copied to MUA0:[]NOTES.TXT;1
```

A text file becomes a file of variable-length records, one record for
each line. With `--binary`, a file is copied as fixed-length records
of 512 bytes, its last record filled with zeros. Copied back to the
host, a file of variable-length records becomes a text file, and a file
of fixed-length records becomes its bytes. The file names on the host
are in uppercase, as COPY names them. These commands read only labeled
tapes. For any other image, `govax tape list` shows the records.

The user's guide lists the options in
[Subcommands](USERS-GUIDE.md#subcommands).

## 13. Exchanging tapes with SIMH

A tape image is the same file on govax and on the SIMH VAX, so you can
move files between govax and a VMS system that runs on SIMH by moving
reels. On a SIMH VAX with a TMSCP tape controller, the device `TQ0` is
the drive `MUA0:`, `TQ1` is `MUA1:`, and so on.

To load a reel on the SIMH VAX, stop the simulator with Ctrl/E, attach
the image at the `sim>` prompt, and continue:

```text
$ <Ctrl/E>
sim> ATTACH TQ0 kit.tap
sim> CONTINUE
$ MOUNT MUA0: KIT001
```

`ATTACH -R` loads a reel write-locked, and `SET TQ0 CAPACITY=m` sets
the capacity of a drive in millions of bytes. `DETACH TQ0` unloads the
reel, after VMS has dismounted it. The following rules keep an image
intact:

- **Detach the reel in SIMH**, or at least stop the simulator, before
  govax reads an image that SIMH wrote. SIMH writes through buffers
  that reach the file only when the simulator stops or the reel is
  detached.
- **Don't load an image in both** at the same time. SIMH doesn't lock
  the file, and it doesn't respect the lock that govax holds.
- **Attach again** in SIMH after govax changes an image. SIMH looks for
  the end of the data only when it attaches a reel.

A labeled tape that VMS writes on SIMH reads on govax with DIRECTORY,
COPY, and BACKUP, or on the host with `govax tape files` and `govax
tape extract`. The reels that govax writes match, record for record,
the reels that VMS 7.1 writes with the same commands.

If you write terminal scripts, a *probe* can load reels on SIMH and on
govax for you, and bring the reels that VMS wrote back to the host.
See [Tapes](SCRIPTING.md#tapes) in the scripting manual.

## 14. Features not yet supported

The following features of VMS 7.1 are not yet supported:

- DCL's `READ` of a file across the volumes of a set. A `READ` that
  needs the next volume fails.
- The `$MOUNT` system service for a labeled tape or a volume set. The
  MOUNT command supports both.
- User labels on a tape file (the UHL and UTL labels of the ANSI
  standard).

govax supports one kind of tape drive, the TU81, and one image format,
the SIMH format described in [section 2](#2-tape-images).
