# Phase 194: SET VOLUME

## Goal

SET VOLUME changes a mounted Files-11 volume's characteristics as VMS
7.1's does: its label, owner, protection, default file protection,
extension quantity, retention times, user name, the directories and
windows it keeps, its data checks, erase on delete, and high-water
marking. Each change goes into the volume's home block, every copy of
it, and survives a dismount. govax has no SET VOLUME today
(`%DCL-W-IVKEYW`, DEVIATIONS.md's Phase 148 entry). mnt193b's V01 needed
it and couldn't run at govax.

1. **ods2 rewrites a mounted volume's home block.** ods2 writes a home
   block only when it initializes a volume. A new tagged release gives
   it the API to write every copy of a mounted volume's home block, as
   INITIALIZE wrote them. It also reads and writes the volume's security
   profile in SECURITY.SYS. ods2's INITIALIZE already writes that
   profile, but nothing reads it back.
2. **SET VOLUME**, every qualifier VMS 7.1 has, under VMS's rules: the
   volume's owner, or control access to the volume, or VOLPRO; OPER for
   `/ACCESSED`. The messages come from VMS (`%SET-I-MODIFIED` under
   `/LOG`).
3. **The volume's profile can be changed.** DEVIATIONS.md's Phase 93
   entry says a volume's profile "can be read and not changed". This
   phase adds SET SECURITY/CLASS=VOLUME and `$SET_SECURITY`'s VOLUME
   class: owner, protection, and ACL, written through the same path as
   SET VOLUME's.
4. **What the fields mean takes effect.** The *Guide to System
   Security* (4.8.10, 5.5) says a volume's protection "prevents a user
   from accessing any part of the volume, regardless of the protection
   code on the directory or the file". govax shows a volume's
   protection and decides nothing by it (Phase 93's answer 4 deferred
   it). The same goes for retention times, erase on delete, and
   high-water marking. This phase makes all of them take effect
   (Answers 1 to 3).

A probe of VMS 7.1 on the author's simh VAX (`testdata/vol194`)
settles what the manuals leave open:

- the qualifiers VMS 7.1 VAX takes;
- which bytes of the home block and SECURITY.SYS each qualifier
  changes (seen in dumps before and after);
- the privileges, the order of the checks, and the messages;
- what takes effect at once and what waits for the next mount;
- what volume protection refuses, and with which status.

## Survey

### What govax does today

- **No SET VOLUME.** CONSOLE.DCL's SET has no VOLUME keyword, so the
  command is `%DCL-W-IVKEYW`. multitest's `TestMNT193bOracle` lists
  mnt193b's V01 as a difference for that reason
  (`internal/multitest/mnt193oracle_test.go`).
- **ods2 writes a home block in one place: Initialize.**
  `initWriter.writeHomeBlocks` (`ods2/volume/initialize.go`) writes
  every copy:
  - the rest of the boot block's cluster;
  - all of home block 1's cluster;
  - all of home block 2's cluster.

  Those are INDEXF.SYS's VBNs 2 to 3 × the cluster size, and each copy
  records its own LBN and VBN. `Mount` reads the first valid block in
  LBNs 1 to 100 (`findHomeBlock`) and keeps it in `Device.Home`.
  `ondisk.EncodeHomeBlock` already encodes every field, with both
  checksums: the volume characteristics, retention times, window size,
  directory pre-access limit, owner name, and the rest.
- **ANALYZE/DISK_STRUCTURE/REPAIR rewrites one copy**
  (`anldisk/stage1.go`'s `homeCopy`, a `RewriteHome` repair) through its
  own disk, not through a mounted volume.
- **SECURITY.SYS holds the volume's profile.** ods2's INITIALIZE writes
  its first block (`writeSecurity`, `securityProfile`) as an object
  rights block in VMS's packed type-length-value form: owner (type
  `^X0C`), protection (`^X09`, a longword per category), and label
  (`^X14`), "which VMS reads when it mounts the volume". Nothing in
  ods2 or govax reads it back, and nothing changes it after
  INITIALIZE.
- **`Device.Home` holds two things.** It is the volume's home block,
  and it is also the mount's overrides: `rms.MountTable.SetVolumeHome`
  (`$MOUNT`'s `MNT$_OWNER` and `MNT$_VPROT`, Phase 193's Decision 4)
  changes the copy in memory and never writes it. Writing `Device.Home`
  back as it stands would therefore make a mount's `/OWNER_UIC`
  permanent. Its readers:
  - the label: `VolumeLabel` (`mount.go`) and `VolumeProfile`
    (`secobject.go`);
  - the record lock resource names, built from `Home.VolumeName`
    (`recordlock.go`), so a label changed in place would change the
    names of locks already held;
  - the owner, in the access checks (`access.go`'s `headerProfile`,
    `profile.go`, `quotaentry.go`, `diskrepair.go`);
  - the extension quantity (`relative.go`, SHOW DEVICE's "Extend
    quantity");
  - the file protection, as an FDL's default XABPRO (`fdlcreate.go`);
  - the cluster size and maximum files.
- **A volume's protection decides nothing.** It is shown by SHOW
  SECURITY/CLASS=VOLUME and SHOW DEVICE/FULL's "Vol Prot"
  (`showsecurity.go`, `device.go`), but rms's checked layer (`may`,
  `headerProfile`) checks only the file's own profile. That is Phase
  93's answer 4, "out of scope, logged for the identities phase", and
  DEVIATIONS.md's Phase 93 entry.
- **A volume's profile is read-only.** SET SECURITY/CLASS=VOLUME is
  IVKEYW (`security.go`: only FILE, QUEUE, DEVICE, and SECURITY_CLASS
  are taken). `$GET_SECURITY`'s VOLUME class is a `readOnlyObject`
  (`corevms/secobjects.go`'s `findVolumeObject`). govax keeps no ACL for
  a volume.
- **SHOW DEVICE/FULL's Volume Status is fixed text**: "subject to mount
  verification, file high-water marking, write-back caching enabled."
  It changes only for a volume marked for dismount. High-water marking
  is shown whatever the volume says.
- **High-water marks are kept, not enforced.** ods2 keeps each file's
  `HighWaterMark` (`writefile.go`, `access.go`, `truncate.go`). Whether
  any read path returns zeros past the mark, as VMS guarantees with
  high-water marking on, has to be checked in subtask 8. Nothing seen
  so far does. *(Corrected in subtask 3: ods2's `File.ReadBlock` gives
  zeros at and past a file's high-water mark on every volume.)*
- **Retention times are encoded and ignored.** No create or access in
  rms sets a file's expiration date from the volume's `RetentionMin`
  and `RetentionMax`.
- **Nothing erases.** ondisk has `FchErase` (FCH$V_ERASE), and rms's
  `FileAttributes.Erase` reads it. No delete or truncate overwrites
  released blocks, and the volume's own erase bit isn't named
  anywhere.
- **The extension quantity** is read for relative files and shown.
  `autoextend.go`'s comment says the *Guide to OpenVMS File
  Applications* (3.2.1.3.1) raises a file's extension to the volume's
  default, which govax doesn't do.
- **INITIALIZE device label** has none of VMS's volume qualifiers
  (`/OWNER_UIC`, `/PROTECTION`, `/HIGHWATER`, ...). Those belong to the
  `$INIT_VOL` candidate phase, not this one.
- **Pieces to reuse:**
  - SET's MODIFIED message is in `dclcmd`, with VMS's code
    (`devicesecurity.go`, `security.go`).
  - `rms`'s `mayManage` is a pattern for owner-or-privilege checks
    (`volumelock.go`, `quotaentry.go`).
  - DUMP of `[000000]INDEXF.SYS`'s VBN 2 and of SECURITY.SYS shows the
    home block and the profile at govax as at VMS, so the probe and the
    oracle can compare field by field.

### What VMS does

Sources: the DCL Dictionary (7.3-1), SET VOLUME and SHOW SECURITY; the
*OpenVMS VAX 6.0 Guide to System Security*, 4.8.10 (the volume class),
5.5, and A.38 (VOLPRO).

| Qualifier | Value, default | What the manual says |
| --------- | -------------- | -------------------- |
| `/ACCESSED[=n]` | 0–255, 3 | Directories kept in system space. A larger value takes effect at once, a smaller one at the next mount. Needs OPER. |
| `/DATA_CHECK[=(opt)]` | `[NO]READ`, `[NO]WRITE` (WRITE by default) | Default data checks after reads and writes. |
| `/[NO]ERASE_ON_DELETE` | NO | A deleted file's space is overwritten with "a system-specified pattern". |
| `/EXTENSION[=n]` | 0–65,535, 0 | The default extension for files on the volume. |
| `/FILE_PROTECTION=` | a code | Default file protection. "Not used while the volume is in use on an OpenVMS system" (RSX only). |
| `/[NO]HIGHWATER_MARKING` | | The FHM attribute: "a user cannot read data that was not written by the user". |
| `/LABEL=` | 1–12 characters, upper-cased | Kept until changed. The DISK$ name and the device-lock name are **not** changed. |
| `/LOG` | NOLOG | `%SET-I-MODIFIED, _NODE$DKA2: modified`. |
| `/[NO]MOUNT_VERIFICATION` | | Mount verification on or off. |
| `/OWNER_UIC[=uic]` | the process's UIC | The volume's owner. |
| `/PROTECTION=` | a code in R, W, C, D | The volume's protection. The default is every access to every category. |
| `/REBUILD[=FORCE]` | | Recovers caching limits after an improper dismount. |
| `/RETENTION=(min[,max])` | max = the smaller of 2 × min and min + 7 days; 0 turns retention off | A file's expiration date: set to now + max when it's created, and to now + min when it's accessed, if that is later. |
| `/STRUCTURE_LEVEL=n` | | Sets ODS-5. Alpha only. |
| `/[NO]SUBSYSTEM` | | Protected subsystems. Needs SECURITY. |
| `/[NO]UNLOAD` | UNLOAD | Spun down at DISMOUNT. |
| `/USER_NAME[=name]` | up to 12 characters, the process's user name | Recorded on the volume. |
| `/VOLUME_CHARACTERISTICS=` | | 7.3-1 Alpha. |
| `/WINDOWS[=n]` | 7–80, 7 | Mapping pointers per file window. |
| `/[NO]WRITETHROUGH` | | Deferred writes of file headers. |

- **Who may:** "If you are not the owner of the volume, requires control
  access to the volume" (the Dictionary).
- **The volume class:**
  - Its access types are Read, Write, Create, Delete, and Control.
  - Control is "the right to change the protection and ownership
    elements of the volume".
  - "Although you might have access to the directories and files on the
    volume, you cannot access them if you do not have access to the
    volume itself" (4.8.10).
  - Read gives the right to examine names and to read and copy files.
    Write gives the right to modify existing files and needs Read.
    Create gives the right to make files and needs Read and Write.
    Delete gives the right to delete files and needs Read.
  - The template is DEFAULT: `[0,0]` (the creator's UIC replaces it),
    `S:RWCD,O:RWCD,G:RWCD,W:RWCD`.
- **VOLPRO:**
  - "Users with the VOLPRO privilege always have control access to a
    volume" (4.8.10.4).
  - VOLPRO "permits control only over volumes that the user's process
    can mount or initialize. Volumes mounted with the /SYSTEM qualifier
    are safe from a process with the VOLPRO privilege as long as the
    process does not also have the SYSNAM privilege" (A.38).
- **SHOW SECURITY of a disk** shows the device's profile, then the
  volume's: "RES17SEP object of class VOLUME", with its owner,
  protection, and ACL (the Dictionary's example 2). SET
  SECURITY/CLASS=VOLUME changes them.

### What the manuals leave open (for the probe)

1. Which qualifiers VMS 7.1 VAX's SET VOLUME takes. `/STRUCTURE_LEVEL`,
   `/VOLUME_CHARACTERISTICS`, and perhaps `/WRITETHROUGH` and
   `/SUBSYSTEM` are later or Alpha-only. HELP SET VOLUME on the VAX,
   and each one tried, settle it.
2. Where each qualifier's value goes: which home block field, which
   volume characteristics bit (ods2 names none of them), whether
   SECURITY.SYS changes too (owner, protection, label), and whether
   the revision date changes. Seen in dumps of INDEXF.SYS's VBN 2 and
   of SECURITY.SYS before and after each change.
3. Which qualifiers are the mount's and not the volume's
   (`/MOUNT_VERIFICATION`, `/UNLOAD`, `/SUBSYSTEM`, `/WRITETHROUGH`),
   and which survive a dismount and a mount.
4. A mount's own owner or protection (`MOUNT/OWNER_UIC`,
   `/PROTECTION`): does a later SET VOLUME of another field write the
   mount's values into the home block, or the volume's own?
5. The privilege check: the owner; control by the protection code's
   system and owner categories; control by an ACL entry; VOLPRO, and
   VOLPRO on a /SYSTEM volume without SYSNAM; OPER for `/ACCESSED`. The
   message for each refusal and its `$STATUS`. Whether the check comes
   before or after the device's.
6. The errors: a device not mounted, no such device, not a disk (NL:,
   a terminal), a volume mounted /NOWRITE, a label too long or with
   characters outside the recommended set, values out of range, no
   qualifiers at all. With several devices, whether one failure stops
   the rest.
7. `/LABEL`'s reach. After a change: F$GETDVI's VOLNAM and LOGVOLNAM,
   the DISK$ name (the manual says it stays), SHOW DEVICE's label
   column, and the next MOUNT with the old label and with the new one.
8. What volume protection refuses a user who isn't the owner, and with
   which RMS status: DIRECTORY, TYPE, CREATE, COPY in and out, APPEND
   to an existing file, DELETE, RENAME, SET SECURITY of a file. Each
   for W:R, W:RW, W:RWC, W:RWD, and W: (none). How the system and owner
   categories and SYSPRV, BYPASS, and READALL apply.
9. Retention: a file created after `/RETENTION` (its expiration date in
   DIRECTORY/FULL), then the date after an open for read and after an
   open for write; `/RETENTION=0`.
10. Erase on delete: the pattern VMS writes. A file's LBNs are seen in
    DUMP/HEADER. After a DELETE, MOUNT/FOREIGN and DUMP/BLOCK of the
    device show what is left there.
11. SHOW DEVICE/FULL's Volume Status words for each characteristic, and
    their order.
12. SET SECURITY/CLASS=VOLUME: which of the home block and SECURITY.SYS
    it writes; where a volume's ACL is kept (SECURITY.SYS, by its
    form), and whether the ACL survives a dismount; and the messages.

## Decisions (2026-12-19, after the author's review)

1. **SET VOLUME is a Go command in `dclcmd`** (`setvolume.go`), as SET
   SECURITY is. On VMS, SET.EXE reaches the file system through the
   XQP's interface for modifying a volume, which none of the manuals
   the clean-room rules allow describes. Unlike `$MOUNT`, there is no
   documented service for a program to call, so there is nothing for
   an image to be a caller of (Answer 5). The checks, their order,
   and the messages are VMS 7.1's, from the probe.
2. **ods2's new API**, in a tagged release (`v0.1.42`), pushed before
   govax uses it, by CLAUDE.md's rule:
   - **`(*Device).UpdateHome(change func(*ondisk.HomeBlock)) error`.**
     It reads the device's primary home block from the volume, not
     from `Device.Home`, applies the change, and writes every copy
     INITIALIZE writes. Each copy's LBN comes from INDEXF.SYS's map,
     and each records its own LBN and VBN. Then the same change is
     applied to `Device.Home`. INITIALIZE's per-copy loop and this one
     share a helper (`homeCopies`), so the two can't disagree. A copy
     that doesn't read back as this volume's home block (one VMS skipped
     as a bad block) is left as it is (unconfirmed).
   - **`ondisk.VolumeProfile`**: SECURITY.SYS's object rights block
     decoded and encoded, owner, protection, label, and ACL, every
     length bounded by the block, as Survey 2 asks of every binary
     format govax reads. `securityProfile` moves there from
     `initialize.go`. `(*Volume).Profile()` reads it, and
     `(*Volume).SetProfile` writes it.
   - **The volume characteristics bits** named in ondisk, from the
     probe's dumps (open item 2). *(Confirmed.)*
   - **Erase and high-water marking** (Answer 2):
     - delete and truncate overwrite released blocks with VMS's
       pattern (open item 10) when the volume's erase bit or the file's
       FCH$V_ERASE is set;
     - a read of a block at or past a file's high-water mark gives
       zeros while the volume marks high water.

     That may be a second tag.

   A home block write is serialized like ods2's other writes to the
   volume. Subtask 3 confirms how govax's processes reach a volume
   (one machine loop, or something to lock).
3. **rms keeps the volume's home block apart from the mount's view of
   it.**
   - `UpdateHome` reads from the volume, so a mount's `MNT$_OWNER` and
     `MNT$_VPROT` stay in memory unless SET VOLUME names the field.
     Open item 4 confirms that, or makes rms write the mount's values.
   - The label rms mounted with is kept in the mount entry for the
     lock resource names, the DISK$ name, and the mount table's
     lookups (VOLALRMNT, joining a shared mount), as VMS keeps its
     device-lock name.
   - F$GETDVI's VOLNAM, SHOW DEVICE, and SHOW SECURITY show the new
     label (unconfirmed until open item 7). *(Confirmed by H01:
     `MountTable.CurrentLabel` gives the new label, `VolumeLabel` the
     mount's.)*
   - MOUNT reads SECURITY.SYS's profile, as VMS does. If it and the
     home block disagree, the probe says which wins.
   - New calls: `MountTable.SetVolume(creds, device, change)` and
     `SetVolumeProfile`.
4. **Who may.** Allowed are:
   - the volume's owner;
   - a process with control access by the volume's profile (protection
     code categories and ACL, in `security.Check`);
   - VOLPRO, except on a /SYSTEM volume without SYSNAM (A.38).

   `/ACCESSED` also needs OPER and `/SUBSYSTEM` needs SECURITY. A
   volume mounted /NOWRITE is refused.

   *(Amended after the probe, open item 5: that is SET
   SECURITY/CLASS=VOLUME's rule, `MayControlVolume`. SET VOLUME's is
   narrower, `MaySetVolume`: the owner and a system user only, neither
   VOLPRO nor an ACL's CONTROL reaching it. OPER for `/ACCESSED` is
   checked first.)* The statuses, messages, and
   order come from the probe (open items 5 and 6). The check is a
   method of rms's mount table, beside `mayManage`, so SET VOLUME, SET
   SECURITY/CLASS=VOLUME, and `$SET_SECURITY` ask the same question.
5. **Every qualifier VMS 7.1 VAX takes, and only those** (open item 1).
   A qualifier it lacks is left out of the grammar, so govax says
   IVQUAL as VMS 7.1 does. Where each one goes:
   - **The home block:** LABEL, OWNER_UIC, PROTECTION,
     FILE_PROTECTION, EXTENSION, ACCESSED, WINDOWS, RETENTION,
     USER_NAME, DATA_CHECK, ERASE_ON_DELETE, and HIGHWATER_MARKING.
     OWNER_UIC, PROTECTION, and LABEL also go into SECURITY.SYS if the
     probe shows VMS writes them there.
   - **The mount's state:** MOUNT_VERIFICATION and UNLOAD, and
     SUBSYSTEM and WRITETHROUGH if 7.1 has them (it has both, the
     probe's A01), kept in rms's mount
     entry and shown in SHOW DEVICE/FULL's Volume Status. DISMOUNT's
     `/UNLOAD` default comes from it.
   - **REBUILD:** taken and checked, with nothing to rebuild, since
     govax keeps no caches. `/LOG` still says MODIFIED.

   Several devices are taken in turn, each reported, as the probe shows
   (open item 6).
6. **What each field does in govax:**
   - **Protection:** checked at every access (Decision 7, Answer 1).
   - **Extension:** used where the Guide to OpenVMS File Applications
     uses it. A file's extension is raised to the volume's
     (`autoextend.go`), and the probe's file grown by records checks
     the rule.
   - **Retention:** an expiration date at create and at access
     (Answer 3). Set in rms's create and open paths, shown by
     DIRECTORY/FULL, and selected by `/EXPIRED`.
   - **Erase on delete and high-water marking:** in ods2 (Decision 2,
     Answer 2). The file-level commands come with them: DELETE/ERASE,
     PURGE/ERASE, and SET FILE/[NO]ERASE_ON_DELETE (the file's
     FCH$V_ERASE), with the qualifiers VMS 7.1 has for them (the
     probe's case J).
   - **ACCESSED, WINDOWS, DATA_CHECK, USER_NAME, and FILE_PROTECTION:**
     kept and shown, with nothing to do. govax has no directory cache,
     window turns, or data checks, and VMS doesn't use the default file
     protection.
7. **Volume protection is checked in rms's checked layer** (Answer
   1). `may` checks the volume's profile before the file's:
   - R to look a name up or to read;
   - W to write;
   - C to create;
   - D to delete, and to rename (its remove step; the probe's F04).

   The privileges apply as VMS applies them (open item 8). The check
   stays in the same layer, so `TestNoUncheckedAccess` holds it there
   unchanged. govax's own work (`unchecked(creds)`) is never refused,
   so a narrowed system volume can't stop the system. Every volume
   govax makes today has protection 0, no restriction, so nothing
   changes for them until someone sets one.
8. **SET SECURITY/CLASS=VOLUME and `$SET_SECURITY`'s VOLUME class**
   change the owner, protection, and ACL through rms's
   `SetVolumeProfile`. The ACL is kept where the probe shows VMS keeps
   it (SECURITY.SYS, by its form; open item 12). `findVolumeObject`
   becomes writable. SHOW SECURITY shows the ACL, and Decision 7's
   check reads it. Changes raise Phase 192's `$SET_SECURITY` alarm as
   other classes' do.
9. **SHOW DEVICE/FULL's Volume Status** is built from the volume's
   characteristics and the mount's state, in VMS's words and order
   (open item 11), keeping the dismount marks Phase 193 found.
10. **The oracle.** multitest's `TestVOL194Oracle` runs `testdata/vol194`
    at govax and holds it to VMS's capture. Fields that differ between
    the two volumes by nature (creation date, serial number, the LBNs)
    are masked in the dumps and named in the oracle. mnt193b's V01
    comes off `TestMNT193bOracle`'s list of differences.

## Questions for the author's review

1. **Volume protection enforced in this phase?** SET VOLUME/PROTECTION
   and SET SECURITY/CLASS=VOLUME mean little if the code decides
   nothing. Phase 93 deferred enforcement rather than deciding against
   it, and "match VMS by default" points the same way. The risk is
   small: every volume govax makes has protection 0, so only a volume
   someone narrows is affected. I recommend yes (Decision 7).
2. **Erase on delete and high-water marking carried out?** Both are ods2
   work: an overwrite on delete and truncate, and zeros past a file's
   high-water mark. Without them `/ERASE_ON_DELETE` and
   `/NOHIGHWATER_MARKING` change one bit and a line of SHOW DEVICE.
   High-water marking is the larger of the two and touches security: a
   new file's unwritten blocks may hold a deleted file's data today. I
   recommend both. The file-level commands (DELETE/ERASE, PURGE/ERASE,
   SET FILE/[NO]ERASE_ON_DELETE) would then be small additions; in this
   phase, or a follow-up?
3. **Retention times carried out?** An expiration date at create and
   at access, in rms's paths. I recommend yes. It is small, and
   DIRECTORY's `/EXPIRED` already reads the date.
4. **The probe's identities.** Case E needs a process with VOLPRO that
   isn't the volume's owner. May the probe's setup give TESTER VOLPRO
   as an authorized (not default) privilege and take it back in
   PUTBACK, or would you rather add a second account?
5. **SET VOLUME as a Go command.** VMS's SET.EXE calls an undocumented
   XQP function, so an image would have nothing documented to call. I
   recommend Go in `dclcmd` (Decision 1). Agreed?

## Answers (the author, 2026-12-19)

The author took every recommendation:

1. Volume protection is enforced in this phase (Decision 7).
2. Erase on delete and high-water marking are carried out in ods2
   (Decision 2). Question 2 also asked whether the file-level commands
   (DELETE/ERASE, PURGE/ERASE, SET FILE/[NO]ERASE_ON_DELETE) come in
   this phase or a follow-up, without a recommendation. They are this
   phase's, as omissions found while working a phase are (Decision 6).
3. Retention times set expiration dates at create and at access.
4. TESTER gets VOLPRO as an authorized privilege for the probe: the
   probe's SETUP grants it (`MODIFY TESTER/PRIVILEGES=VOLPRO`, not
   `/DEFPRIVILEGES`), case E's batch job enables it (SET
   PROCESS/PRIVILEGES=VOLPRO), and PUTBACK takes it back
   (`/PRIVILEGES=NOVOLPRO`), so later probes find TESTER as before.
5. SET VOLUME is a Go command in `dclcmd` (Decision 1).

## The probe (`testdata/vol194`)

Run with `govax probe --connection mnt191` on VMS 7.1 on the author's
simh VAX, as mnt193 was: SYSTEM at OPA0:, the scratch volume SCR191 in
DUA2:, DUA3: empty, and TESTER (UIC [200,201], no privileges) in batch
jobs. Before anything changes, SETUP saves:

- `DUMP/BLOCK=(START:2,COUNT:1) DUA2:[000000]INDEXF.SYS` (the home
  block);
- `DUMP/BLOCK=(COUNT:1) DUA2:[000000]SECURITY.SYS`;
- SHOW DEVICE/FULL and SHOW SECURITY/CLASS=VOLUME.

Each case ends with what it changed put back. PUTBACK checks the dumps
match the saved ones, except the revision date, if that changes.

- **S. The system.** VMS's version, the drives, HELP SET VOLUME.
- **A. The qualifiers VMS 7.1 takes.** Each of `/STRUCTURE_LEVEL`,
  `/VOLUME_CHARACTERISTICS`, `/WRITETHROUGH`, and `/SUBSYSTEM`, tried.
- **B. Each qualifier alone**, with `/LOG`, then the two dumps, SHOW
  DEVICE/FULL, and F$GETDVI's VOLNAM and VPROT:
  - LABEL: lower case, 12 characters, 13, a character outside the set;
  - OWNER_UIC: with a value, without one, and in identifier form;
  - PROTECTION;
  - FILE_PROTECTION, and then a file created and its protection;
  - EXTENSION: the default, 65,535, 65,536, and then a file grown by
    records;
  - ACCESSED: the default, 255, 256;
  - WINDOWS: the default, 6, 80, 81;
  - RETENTION: `3-`, `(1-,2-)`, `0`;
  - DATA_CHECK: each keyword;
  - `[NO]ERASE_ON_DELETE` and `[NO]HIGHWATER_MARKING`;
  - USER_NAME: the default and 13 characters;
  - `[NO]MOUNT_VERIFICATION`, `[NO]UNLOAD`;
  - REBUILD and REBUILD=FORCE;
  - no qualifier at all.
- **C. Errors.** DUA3: (not mounted), DUA9: (none), NL:, TT:, the
  volume mounted /NOWRITE, `DUA2:,DUA3:` together, and several
  qualifiers at once with one bad value.
- **D. Persistence.** Every home block qualifier set, then DISMOUNT,
  MOUNT, and the dumps. Then MOUNT/PROTECTION and MOUNT/OWNER_UIC
  followed by SET VOLUME/LABEL, DISMOUNT, and MOUNT: which protection
  and owner are on the volume.
- **E. Privileges** (TESTER):
  - SET VOLUME/EXTENSION on SCR191 owned by [SYSTEM];
  - again with SCR191 owned by TESTER;
  - with an ACL entry granting TESTER CONTROL;
  - with VOLPRO, granted in SETUP and enabled in the job (Answer 4),
    with SCR191 mounted privately and then /SYSTEM, without SYSNAM;
  - `/ACCESSED` without OPER.
- **F. Volume protection** (TESTER, a world-writable directory on
  SCR191). For W:, W:R, W:RW, W:RWC, and W:RWD, set by SYSTEM: TESTER's
  DIRECTORY, TYPE, CREATE, COPY in and out, APPEND, DELETE, RENAME, and
  SET SECURITY of its own file, each status shown.
- **G. SET SECURITY/CLASS=VOLUME.** `/OWNER`, `/PROTECTION`, and
  `/ACL=(IDENTIFIER=TESTER,ACCESS=CONTROL)`, each followed by SHOW
  SECURITY and the two dumps; then DISMOUNT, MOUNT, and SHOW SECURITY
  again; `/ACL/DELETE`.
- **H. The label.** After `/LABEL=NEW194`: F$GETDVI's VOLNAM and
  LOGVOLNAM, SHOW LOGICAL DISK$*, SHOW DEVICE; DISMOUNT; MOUNT DUA2:
  SCR191 (the old label) and MOUNT DUA2: NEW194; the label put back.
- **I. Retention.** `/RETENTION=(0-00:02,0-00:05)`, then a file created
  and DIRECTORY/FULL; after a WAIT, an open for read and DIRECTORY/FULL;
  again for write; `/RETENTION=0`.
- **J. Erase on delete.** `/ERASE_ON_DELETE`, then a file of a known
  pattern written, DUMP/HEADER for its LBNs, and DELETE. Then DISMOUNT,
  MOUNT/FOREIGN, DUMP/BLOCK of those LBNs of DUA2:, DISMOUNT, and MOUNT
  again; `/NOERASE_ON_DELETE`. Then the file-level forms on a volume
  without the bit: SET FILE/ERASE_ON_DELETE and DELETE, DELETE/ERASE,
  and PURGE/ERASE, each followed by the same look at its blocks; HELP
  DELETE, PURGE, and SET FILE for their qualifiers in 7.1.

## The probe's findings (the author's run, 2026-12-19)

`testdata/vol194/vax/vol194.capture`: 39 cases, all passed, VMS 7.1 VAX.
By the open items above:

1. **The qualifiers.** HELP lists ACCESSED, DATA_CHECK, ERASE_ON_DELETE,
   EXTENSION, FILE_PROTECTION, HIGHWATER_MARKING, LABEL, LOG,
   MOUNT_VERIFICATION, OWNER_UIC, PROTECTION, REBUILD, RETENTION,
   SUBSYSTEM, UNLOAD, USER_NAME, and WINDOWS. `/WRITETHROUGH` and
   `/NOWRITETHROUGH` are taken too, though HELP doesn't list them, and
   say MODIFIED. `/STRUCTURE_LEVEL` and `/VOLUME_CHARACTERISTICS` are
   IVQUAL (%X00038240).
2. **Where each goes.**
   - VOLCHAR's bits: READCHECK 01, WRITECHECK 02, ERASE 04, NOHIGHWATER
     08 (ondisk's `Vch*` confirmed). `/DATA_CHECK` alone is WRITE;
     `=READ` sets the read bit and leaves the write bit as it was;
     NOREAD and NOWRITE clear.
   - EXTENSION is HM2$W_EXTEND (0 to 65535; no value is 5), ACCESSED
     HM2$B_LRU_LIM (0 to 255; no value is 3), WINDOWS HM2$B_WINDOW (7 to
     80; no value is 7), USER_NAME HM2$T_OWNERNAME (at most 12; no value
     is the process's username), FILE_PROTECTION HM2$W_FILEPROT.
     RETENTION is the two delta times; `=3-` makes the maximum twice the
     minimum (6 days), `=(1-,2-)` gives both, `=0` clears both. Out of
     range is `%SET-E-SYNTAX, error parsing '65536'` /
     `-SET-E-VALERR, specified value is out of legal range`
     (%X107710FA), a label or user name too long the SYNTAX line alone.
     A label is upcased; `A.B` is taken.
   - OWNER_UIC (a UIC, an identifier, or none: the process's) and
     PROTECTION (a value required: VALREQ without one) go into both the
     home block and SECURITY.SYS's items, its check rewritten. The
     protection item keeps each category's other bits (W:R is
     FFFFFFFE). LABEL goes into the home block only: SECURITY.SYS keeps
     the label from INITIALIZE (as rq0-ra92.dsk's does).
   - The revision date isn't touched.
3. **The mount's state:** MOUNT_VERIFICATION, UNLOAD, SUBSYSTEM (and
   WRITETHROUGH) change no field and are gone at the next mount. REBUILD
   and REBUILD=FORCE say MODIFIED and change nothing.
4. **A mount's own owner and protection** (D02) stay the mount's: SET
   VOLUME/EXTENSION wrote neither into the home block. rms's design
   holds.
5. **Who may.**
   - SET VOLUME: the volume's owner (E02), and SYSTEM. Refused with
     `%SET-E-NOTSET, error modifying _DUA2:` /
     `-RMS-E-PRV, insufficient privilege or file protection violation`
     to a stranger (E01), to TESTER with CONTROL by the volume's ACL
     (E03), and to TESTER with VOLPRO, on the /SYSTEM volume without
     SYSNAM (E04) and on a private volume it mounted itself (E04P).
     So VOLPRO and an ACL's CONTROL don't reach SET VOLUME, whatever the
     Guide and the HELP text say. Whether SYSPRV (or a system UIC)
     reaches it the probe doesn't show; govax lets the owner and a
     system user (`security`'s ownership rule) have it, **unconfirmed**.
   - `/ACCESSED` needs OPER first: `%SYSTEM-F-NOOPER, operation requires
     OPER privilege`, even for the owner (E02).
   - SET SECURITY/CLASS=VOLUME: the owner (E02) and CONTROL by the ACL
     (E03) may; VOLPRO without SYSNAM on a /SYSTEM volume may not (E04).
     Refused with `%SYSTEM-F-NOPRIV, insufficient privilege or object
     protection violation`.
6. **The errors.** A device with nothing mounted, NL:, or a terminal:
   `%SET-E-NOTMOD, DUA3: not modified` / `-SYSTEM-F-DEVNOTMOUNT, device
   is not mounted` (%X10778122), the name as typed. No such device:
   `%SYSTEM-W-NOSUCHDEV, no such device available` before the same two
   lines. Mounted /NOWRITE: `%SET-E-NOTSET, error modifying _DUA2:` /
   `-RMS-E-WLK, device currently write locked` (%X1077808A). Success:
   `%SET-I-MODIFIED, _DUA2: modified` (%X107781AB, the device's name
   without the node), only with /LOG. No qualifier at all: nothing, and
   %X10000001; /LOG alone: MODIFIED. Several devices are each tried and
   reported; `$STATUS` is the first one's (C01: `DUA2:,DUA3:` left
   MODIFIED, `DUA3:,DUA2:` NOTMOD; read as the last one's at first). A
   bad value anywhere stops the command before any device.
7. **A new label** (H01) shows at once in F$GETDVI's VOLNAM and SHOW
   DEVICE; LOGVOLNAM and the DISK$ name keep the old one. MOUNT with
   the old label is `%MOUNT-F-INCVOLLABEL` / `-MOUNT-I-VOLIDENT, label =
   'NEW194      ', owner = 'PROBE194D   ', format = 'DECFILE11B  '`;
   with the new one it mounts, as DISK$NEW194.
8. **Volume protection** (F01 to F06, TESTER in the world category):
   none refuses DIRECTORY (`%DIRECT-E-OPENIN` / `-RMS-E-PRV`); R gives
   DIRECTORY and TYPE; W:RW still refuses CREATE (`%CREATE-E-OPENOUT` /
   `-RMS-E-PRV`); W:RWC gives CREATE, COPY in and out, and OPEN/APPEND,
   but RENAME is `%RENAME-E-OPENIN` / `-RMS-F-RMV, ACP remove function
   failed` / `-SYSTEM-F-NOPRIV`; W:RWD refuses CREATE. With every
   category R, SYSTEM without privileges and with SYSPRV or READALL
   can't CREATE; BYPASS can do everything (create, copy, append,
   rename, SET SECURITY of a file, delete). (A job stops at its first
   error, so each case shows the operations up to its first refusal.)
9. **Retention** (I01, 2 and 5 minutes): a file made gets an expiration
   date of its creation plus the maximum; a read 2½ minutes later
   leaves it; a write moves it to the revision time plus the maximum.
   With retention 0, a new file has none ("<None specified>").
10. **Erase on delete:** the volume's ERASE (J01), SET
    FILE/ERASE_ON_DELETE (J03, DIRECTORY/FULL's "Erase before
    deletion"), DELETE/ERASE (J04; HELP has no entry for it), and
    PURGE/ERASE of the older version (J05) each leave none of the
    marker's 35 blocks; without them (J02) all 35 stay. The pattern
    isn't seen (LB SHOW had no block to show), so zeros stay
    **unconfirmed**.
11. **SHOW DEVICE/FULL.** Volume Status, in this order: "subject to mount
    verification", "protected subsystems enabled", "do not unload on
    dismount", "erase on delete", "file high-water marking",
    "write-back caching enabled". The first line gains "data check on
    reads" and "data check on writes" after "mounted,". With
    retention, "Min ret. period    3-00:00:00.00    Max ret. period
    6-00:00:00.00" comes before "Volume owner UIC".
12. **SET SECURITY/CLASS=VOLUME** writes both places: /PROTECTION the
    home block's PROTECT and SECURITY.SYS's item 9, /OWNER the home
    block's VOLOWNER and item 0C. The ACL is SECURITY.SYS item 000E,
    an ACE (`0C 01 00 00 10 00 00 00 81 00 80 00`: IDENTIFIER=[200,201],
    ACCESS=CONTROL), placed before the label's item; header word 12 is
    the item count (6, then 7). It survives a dismount; `/ACL/DELETE`
    takes the item away. Success is silent, %X00000001.

Other findings:

- SECURITY.SYS's item 2 is `02 00` on SCR191 (last initialized by VMS
  7.1, mnt191's Q03) and `02 08` on rq0-ra92.dsk. ods2 writes `02 08`;
  what bit 0800 means no manual says. Left as it is, **unconfirmed**;
  the oracle lists the line.
- A file made on the volume takes the process's default protection,
  not the volume's FILE_PROTECTION (B04).
- With EXTENSION=20, the marker file (80 records, 35 blocks) is 36/36
  (B05): the cluster's rounding, the extension unseen.

The decisions these change, amended in place below: Decision 3 (the
label shown at once, the DISK$ name kept), Decision 4 (two checks: SET
VOLUME's and SET SECURITY's), Decision 5 (WRITETHROUGH taken), and
Decision 7 (rename needs D).

## Subtasks

1. **The plan**: this doc, the PLAN.md row, CLAUDE.md, and PLAN.md's
   candidate entry pointed here. (done 2026-12-19)
2. **The probe**: `testdata/vol194`'s probe, script, procedures, and
   README; the author's run; the findings folded into the decisions.
   (done 2026-12-19)
3. **ods2's home block and profile** (Decision 2): `UpdateHome` and
   `homeCopies`, `ondisk.VolumeProfile`, `Profile` and `SetProfile`,
   and the characteristics bits; ods2's tests (every copy rewritten,
   `Mount` and ANALYZE/DISK_STRUCTURE still happy, a profile with an
   ACL read back, bounded decodes); tag and push, then `GOWORK=off go
   get` in govax.
4. **rms** (Decision 3): `SetVolume` and `SetVolumeProfile`; the
   mount's label and overrides kept apart; SECURITY.SYS read at MOUNT;
   the privilege check (Decision 4); tests in rms. (done 2026-12-19;
   the ACL's part in the check is subtask 6's)
5. **SET VOLUME** (Decisions 1, 5, 9): the grammar, `setvolume.go`, the
   messages, several devices, the mount's own state, SHOW DEVICE/FULL's
   Volume Status, DISMOUNT's unload default; tests in `dclcmd`. With
   it, VMOUNT's `/PROTECTION` taking a volume's letters (RWCD), which
   the probe's D02 found refused. (done 2026-12-19; DISMOUNT's unload
   default needed nothing, see the log)
6. **The volume's profile** (Decision 8): SET SECURITY/CLASS=VOLUME,
   `$SET_SECURITY`'s VOLUME class, the volume's ACL, SHOW SECURITY, the
   alarm; tests in `dclcmd` and `corevms`. (done 2026-12-19)
7. **Volume protection** (Decision 7): rms's
   checked layer, the statuses, the privileges; tests in rms; the full
   suite green. (done 2026-12-19)
8. **The fields' effects** (Decision 6): extension, retention, erase on
   delete with DELETE/ERASE, PURGE/ERASE, and SET FILE/[NO]ERASE_ON_DELETE,
   and high-water marking; ods2's second tag if needed; tests in ods2,
   rms, and `dclcmd`. (done 2026-12-19)
9. **The oracle**: `TestVOL194Oracle`; mnt193b's V01 off its list; what
   the comparison finds fixed, or listed as a difference with its
   reason. (done 2026-12-19)
10. **The security review**: SET VOLUME and SET SECURITY/CLASS=VOLUME
    at a remote terminal; each privilege refused; the system volume
    under VOLPRO without SYSNAM; volume protection never locking out
    govax's own work; a label changed under held record locks;
    SECURITY.SYS's decode against a damaged block. SECURITY.md updated.
    (done 2026-12-19)
11. **The documents**:
    - USERS-GUIDE.md: SET VOLUME, SET SECURITY/CLASS=VOLUME, volume
      protection;
    - HELP SET VOLUME;
    - VAX-VMS-INTERNALS.md: the home block's copies and SECURITY.SYS;
    - DEVIATIONS.md: Phase 148's SET VOLUME bullet, and Phase 93's
      volume profile and volume protection bullets, marked resolved;
    - CLAUDE.md. (done 2026-12-19)
12. **The author's hands-on check**: a checklist. (done 2026-12-19)
13. **The close-out**: PLAN.md's summary and "Where things stand".
    (done 2026-12-19)

## Progress log

### 2026-12-19

- Subtask 1: the survey (govax, ods2, the DCL Dictionary, the Guide to
  System Security), the proposed decisions, five questions for the
  author, the probe's outline, and the subtasks. The survey found
  SECURITY.SYS's profile, which ods2's INITIALIZE writes and nothing
  reads; the mount's overrides living in `Device.Home`; record lock
  names built from the label in memory; and high-water marks kept but
  not enforced.

- The author's review: every recommendation taken, and TESTER given
  VOLPRO for the probe (the Answers). The decisions lost their
  conditions, and the file-level erase commands joined Decision 6,
  subtask 8, and the probe's case J.

- Subtask 2, the probe written: `testdata/vol194` (the script, HOM194,
  LB194, MRK194, U194, VOL194J, the README) and multitest's
  `TestVOL194Oracle`, which runs it at govax (every case runs to its
  end there, SET VOLUME refused as IVKEYW for now) and will hold govax
  to the capture. Changed from the outline:
  - The home block and SECURITY.SYS are decoded field by field by a DCL
    procedure (HOM194, F$CVUI on the records READ gives), so that the
    oracle compares fields, not dumps; S00 keeps raw dumps of both.
  - Case J doesn't mount the volume foreign, which govax can't: LB194
    reads the mounted volume's logical blocks (LOG_IO) and finds a
    marker made for the run, so it sees what a deleted file's blocks
    hold afterwards on both systems.
  - D01 sets its qualifiers in five commands, each line fitting the
    screen.

  Running it at govax found a Phase 193 bug: MOUNT/PROTECTION with a
  volume's letters, `(S:RWCD,...)`, is MOUNT's BADPARAM. VMOUNT parses
  the code with LIB$PARSE_SOGW_PROT without an access name table, so the
  FILE class's letters (R, W, E, D) are the only ones taken. It goes in
  as its own commit (subtask 5's).
- The VMOUNT fix: READ_PROTECTION asks LIB$GET_ACCNAM for the VOLUME
  class's access names and passes them to LIB$PARSE_SOGW_PROT. That
  routine now also takes a file's letters with any class's table, at
  the file access's bit, as VSI's LIB$ manual says ("file access names
  are valid for any protected object class"), so `/PROTECTION=(S:RWED)`
  still works; LIB$PARSE_ACCESS_CODE, whose names the manual calls
  "specific to each of the different object classes", doesn't
  (unconfirmed on VMS 7.1 for a class's table: lib55 tried only the
  default). mountcmd's `TestImagesRun` covers both; the mount oracles
  and `TestDEV192Oracle` stay green.

The author's first run stopped at SETUP: VMS's AUTHORIZE opens
SYSUAF.DAT in the default directory, and the probe ran it from its
own, so AUTHORIZE asked whether to create a new file. U194.COM's AUTH
label runs it from SYS$SYSTEM and puts the default back; SETUP and
PUTBACK go through it. The run at govax hadn't shown it, since govax's
AUTHORIZE reaches the authorization database whatever the default
directory (an older difference from VMS, not this phase's: VMS's
AUTHORIZE takes the logical name SYSUAF, else SYSUAF.DAT in the
default directory).

Subtask 3, ods2's part, tagged v0.1.42 and pushed with the author's
leave, govax's go.mod pinned to it:

- `(*Device).UpdateHome` rereads the primary home block, applies the
  change, and writes every copy: INDEXF.SYS VBNs 2 to 3 × cluster,
  found by `homeCopies`, which Initialize now uses too. Each copy keeps
  its own LBN and VBN and the bytes `HomeBlock` has no field for
  (`ondisk.EncodeHomeBlockOver`, new: `EncodeHomeBlock` starts from
  zeros, which would have dropped what VMS wrote in fields ods2 doesn't
  decode). A copy that isn't a valid home block where it lies is left
  alone, for ANALYZE to find. A change to the layout fields is refused,
  and a read-only device is `ErrNotWritable`. The change is then applied
  to `Device.Home` too, which leaves a mount's overrides in the other
  fields as they were.
- `ondisk.VolumeProfile` decodes SECURITY.SYS's block with every length
  checked against the block and the check, and encodes it with a new
  check and total length. Items it doesn't name are kept. `SetProtection`
  keeps each category's other bits (control). INITIALIZE writes through
  `NewVolumeProfile`, the same bytes as before. `(*Volume).Profile` and
  `SetProfile` read and write it, raising the file's high-water mark if
  block 1 counted as unwritten.
- A finding from rq0-ra92.dsk, a volume VMS initialized: its
  SECURITY.SYS still holds the label from INITIALIZE (VAXVMSV71), while
  its home block holds OPENVMS071. `Encode` gives its profile back byte
  for byte, owner and protection matching the home block's. Whether SET
  VOLUME/LABEL changes the profile's label is H01's question (HOM194
  prints SECURITY.SYS's items).
- `ondisk.Vch*`: READCHECK 01, WRITCHECK 02, ERASE 04, NOHIGHWATER 08,
  CLASS_PROT 10, as the Files-11 structure is commonly described. They
  are **unconfirmed** until the probe's B cases dump VOLCHAR after each
  qualifier.
- Erase on delete: a file's freed blocks, on delete and on truncate,
  are written with zeros when the file's `FchErase` or the volume's
  `VchErase` is set (VMS's pattern is zeros on a disk, open item 10,
  which the J cases check).
- High-water marking: `File.ReadBlock` already gives zeros past a
  file's high-water mark (see the survey's correction), on every volume.
  With `/NOHIGHWATER_MARKING`, govax keeps doing that rather than
  showing a file's reader what an earlier file left. The bit is kept and
  shown, and only the cost VMS saves is gone. This is a choice made for
  security over matching VMS, logged here as unconfirmed against the
  probe (the B cases don't read past a mark).

Tests: ods2's `TestVolumeProfile*` (INITIALIZE's bytes, a round trip,
six kinds of damage, too large, VMS's volume, read and write through a
mount), `TestUpdateHome*` (every copy at cluster factors 1, 3, and 4,
seen by the device and by a new mount; unnamed bytes kept and a damaged
copy left; refusals), and `TestEraseOnDelete`. ods2's suite, vet, and
lint are clean, and govax builds over it with `GOWORK=off`. The
characteristics bits may need a second tag once the probe has run.

Subtask 4 (done), `internal/rms/setvolume.go`:

- `MountTable.SetVolume(device, change)` writes through ods2's
  `UpdateHome`, so the volume's home block changes and so does the
  mount's view of it, but the label stays the one the mount began with
  (record locks, DISK$, and lookups are built from it), and a mount's
  `/OWNER_UIC` or `/PROTECTION` override is never written, since
  UpdateHome starts from the disk. `VolumeHomeBlock` reads the volume's
  own copy, the new label included. A /NOWRITE volume is a
  `*VolumeWriteLockedError` (SS$_WRITLCK, to be checked against C02).
- SECURITY.SYS's profile is read at every mount (`readVolumeProfile`)
  and kept with it; `VolumeSecurity` gives it, and `SetVolumeProfile`
  changes a copy, writes it, and keeps it. A volume whose SECURITY.SYS
  can't be read as a profile gets INITIALIZE's from its home block on
  its first change.
- `MayControlVolume(creds, device)`: VOLPRO, but over a /SYSTEM mount
  only with SYSNAM; otherwise control by `security.Check` over the
  mount's owner and protection (the owner and system users).
  `security.PrivVOLPRO` and `PrivSYSNAM` are new. The ACL's part waits
  for G01, which shows the item SECURITY.SYS keeps an ACL in.

Tests: `TestSetVolume` (label kept, extend seen, override not written,
the next mount's label), `TestSetVolumeRefusals`,
`TestVolumeProfileAtMount`, and `TestMayControlVolume` (eight cases).
rms's and security's suites pass.

Subtask 2 (done): the author's second run, 39 cases passed; "The
probe's findings" above has them by open item, with the decisions they
amend. Folded in at once:

- rms: `CurrentLabel` (a label SET VOLUME gave, for SHOW DEVICE and
  $GETDVI's VOLNAM, both switched to it) beside `VolumeLabel` (the
  mount's, for DISK$, LOGVOLNAM, and record locks), as H01 showed.
- rms: two checks. `MayControlVolume` (SET SECURITY/CLASS=VOLUME) now
  reads the ACL from SECURITY.SYS's 000E items; `MaySetVolume` (SET
  VOLUME) is the protection code's control alone, as E01 to E04P
  showed. `TestMaySetVolume` holds the split.
- ods2 v0.1.43, tagged and pushed with the author's leave, govax
  pinned to it: the item count in header word 12, `ProfileACL`,
  `SetACL` and `ACL`, the bits' comment confirmed;
  `TestVolumeProfileItemCount` encodes G01's block byte for byte. rms
  reads the ACL through `ACL`.

Subtask 5 (done), SET VOLUME:

- The grammar: CONSOLE.DCL's `set_volume`, VMS 7.1's 17 qualifiers and
  /WRITETHROUGH, nothing else (A01's two are IVQUAL). A qualifier whose
  value may be left out (/EXTENSION, /ACCESSED, /WINDOWS, /USER_NAME,
  /OWNER_UIC, /DATA_CHECK, /REBUILD) has `/default=""`, so the console
  asks `given` (typed, not defaulted) for each.
- `dclcmd/setvolume.go`: every value read and checked before any
  device (SET-E-SYNTAX, with SET-E-VALERR under it for a number out of
  range; $STATUS inhibited, B01's %X107710FA), the defaults VMS gave a
  qualifier without its value, /RETENTION's maximum (twice the
  minimum, at most the minimum plus 7 days; 0 clears both),
  /DATA_CHECK's keywords added to and taken from the volume's bits
  (B09: =READ after /DATA_CHECK left %X0003), then each device: no such
  device (NOSUCHDEV, then NOTMOD), nothing mounted or not a disk
  (NOTMOD with DEVNOTMOUNT, the name as typed), refused (NOTSET with
  RMS-E-PRV), /NOWRITE (NOTSET with RMS-E-WLK), changed (MODIFIED with
  /LOG). A drive the system starts with but nothing has made a record
  of (DUA3) exists (`driveExists`, as MOUNT's). /ACCESSED without OPER
  is SYSTEM-F-NOOPER before any device (E01). /SUBSYSTEM asks SECURITY,
  as the DCL Dictionary says (unconfirmed: the probe's SYSTEM had
  every privilege).
- The mount's own state (`rms.VolumeState`) for /MOUNT_VERIFICATION,
  /SUBSYSTEM, /UNLOAD, and /WRITETHROUGH, gone at the next mount.
- SHOW DEVICE/FULL: the data checks after "mounted," on the first line,
  the retention line before the owner's, and Volume Status from the
  mount's state and the volume's bits in VMS's order. "write-through
  caching enabled" for /WRITETHROUGH is the Dictionary's wording
  (unconfirmed: A01 took it back before its SHOW DEVICE).
- DISMOUNT's unload default: nothing to change. Unloading does nothing
  in govax but name /NOUNLOAD in the dismount alarm, whose flags VMS
  takes from the DISMOUNT, not the volume. SHOW DEVICE/FULL tells "do
  not unload on dismount".
- HELP SET VOLUME.

Tests: `dclcmd`'s `TestSetVolume` (each qualifier to its field, the
SHOW DEVICE/FULL lines, the mount's state shown and gone at the next
mount) and `TestSetVolumeMessages` (C01's devices and statuses, the
bad values, /NOWRITE). Run at govax, the probe's A to D cases match
the capture but for what differs by nature (dates, operation counts)
and INITIALIZE's item 2 (`02 08` against VMS's `02 00`, Decision 2's
unconfirmed value; subtask 9 lists it). mnt193b's V01 now matches VMS,
and its oracle's check for stale entries said so: it is off the list
(subtask 9's item, done here). The console and multitest suites pass.

Subtask 6 (done), the volume's profile:

- rms (`volsecurity.go`): `Session.VolumeObject` (the label as it is
  now, the owner and protection the mount checks with, SECURITY.SYS's
  ACL), `MayControlVolume` with the session's credentials, and
  `ChangeVolumeSecurity`, whose `VolumeSecurityChange` names only the
  parts it changes: an owner or protection goes to the home block's
  every copy and to SECURITY.SYS, an ACL to SECURITY.SYS's 000E items.
  A part not named isn't written, so a mount's own /PROTECTION never
  reaches the volume when only its ACL changes. A damaged ACL is
  refused before anything is written.
- corevms: the volume is no longer a read-only object. `volumeObject`
  reads afresh each time; its MayChange is rms's MayControlVolume, and
  raises the `$SET_SECURITY` alarm through `raiseClassAlarm`, Phase
  192's device alarm given a class and its letters (an alarm names the
  volume by its label: unconfirmed, the probe raised none). Who may
  read a volume's profile is unchanged: anyone (unconfirmed).
  `ChangeVolumeSecurity` is SET SECURITY's way in, as
  `ChangeDeviceSecurity` is a device's. `securityError` now gives
  NOPRIV for a change the process may not make (it gave ACLFULL) and
  WRITLCK for a /NOWRITE volume (unconfirmed).
- dclcmd: SET SECURITY/CLASS=VOLUME (`volumesecurity.go`) over it, its
  letters RWCD and access names a volume's (`security.VolumeLetters`,
  `VolumeAccessNames`; `securityChange.letters` replaced the `device`
  flag), success silent and %X00000001. /LIKE, /DEFAULT, and the
  selection qualifiers are CONFLICT (unconfirmed). SHOW SECURITY of a
  volume, alone or after its device's, shows the ACL and the current
  label.
- What the G and E cases found besides, fixed here:
  - `SHOW SECURITY DUA2:` (no name, no type) names no file: VMS 7.1's
    was SHOW-F-READERR for `DUA2:[VOL194].;` with RMS-E-FNF, where
    govax listed the directory (`Session.SecurityObjects`).
  - DUMP's "End of file block" is the last block holding data for any
    file but a relative one: SECURITY.SYS's header gives block 2, byte
    0, on every volume VMS made that is at hand, and VMS's DUMP showed
    1 (S00, G01). `lastUsedBlock` did that only for indexed files.
  - SET PROCESS leaves %X10000001 (E04, after /PRIVILEGES), not
    CLI$_NORMAL: SET.EXE's status. The other qualifiers are given the
    same (unconfirmed).
  - SHOW DEVICE/FULL of an allocated disk keeps the device's owner UIC
    and names the allocating process (E04: TESTER's private mount
    showed [SYSTEM]). multitest's `TestShowDeviceKinds`, which expected
    the allocating user's UIC on no VMS evidence, follows it.
- SECURITY.SYS's item 2 is `02 08` on all ten other volumes VMS made
  that are at hand (`testdata/disks`), and `02 00` only on SCR191; ods2
  keeps `02 08`, and the oracle will list SCR191's.

Tests: rms's `TestChangeVolumeSecurity`, corevms's `TestVolumeObject`
(the services' methods, the refusal and its alarm), and dclcmd's
`TestVolumeSecurity` (G01's sequence: both places written, the ACE's
bytes and place, the ACL kept over a new mount, /ACL/DELETE, /LOG, the
label after SET VOLUME/LABEL) and `TestVolumeSecurityMountOverride`.
At govax the probe's G01 and E01 to E04 match VMS's capture but for
item 2, DUMP's paging, and what differs by nature (entry numbers,
PIDs, a batch job ended before SYNCHRONIZE on VMS).

Subtask 7 (done), volume protection (`rms/volaccess.go`):

- `may`, through which every checked access to a file or directory
  goes, asks the volume first (`volumeAllows`): a file's R or E needs
  the volume's R, W its W, D its D; CONTROL of a file asks nothing of
  the volume (unconfirmed). A new file or directory needs the volume's
  C too: `needCreate`, needChange's R and W on the directory and the
  volume's C, at RMS's `$CREATE`, the ACP's create, CREATE/DIRECTORY,
  the utilities' `createAllowed`, and QUOTA.SYS's creation. The ACP's
  enter of an existing file and BACKUP's replace stay needChange (no C:
  unconfirmed). A rename's remove step asks D of the old file, so the
  volume's refusal is RMS$_RMV with SS$_NOPRIV, as F04's was, without
  anything new.
- The check is `security.Check` over the volume's owner and protection
  as the mount sees them and its ACL: SYSPRV and READALL give what they
  give any object (the system category, reading), so with every
  category R neither creates, and BYPASS, the process the check skips
  (`unchecked`), does everything, as F06 showed. govax's own work is
  BYPASS, so a narrowed system volume can't stop the system. A volume
  with protection 0 and no ACL, every volume govax makes, costs one
  comparison.
- The ACL is kept by volume in `volumeACLs`, which the mount table sets
  at each mount and SECURITY.SYS change and empties at the dismount:
  the checks are functions of an ods2 Volume, which has no place for
  it, and the mount table isn't at hand where they're made.
- CREATE leaves %X00000001, CREATE.EXE's SS$_NORMAL, not CLI$_NORMAL
  (F04, F06).

Tests: rms's `TestVolumeProtection` (F01 to F05's world: a read, a
write, a create, a rename's RMS$_RMV, a delete),
`TestVolumeProtectionPrivileges` (F06), and `TestVolumeACL` (an ACE
giving C, its removal).
At govax the probe's F01 to F06 match VMS's capture, every operation
and status.

Subtask 8 (done), the fields' effects, no ods2 tag needed:

- **Extension** was already the volume's where a file's own is 0
  (`autoextend.go`): B05's file grown by records matched VMS's sizes
  with no change.
- **Retention** (`rms/retention.go`), I01's rules: a file made gets its
  creation plus the maximum, at each of the five places rms makes a
  file (RMS's `$CREATE`, DCL's files, COPY, the ACP's create, the record
  files); a `$CREATE`'s XABDAT date, when it gives one, wins. A written
  file's close (`applyCloseXABs`, which DCL's OPEN/APPEND reaches too)
  sets the revision plus the maximum, whatever the date was. A read, at
  the ACP's access and RMS's `$OPEN`, on a volume mounted for writing,
  moves a date due within the minimum to now plus the maximum and
  leaves any other: I01's read, 2½ minutes into 5, left it, and the
  rule for a due date is the *Guide to OpenVMS System Security*'s,
  **unconfirmed** (whether a file with no date gets one at a read is
  unconfirmed too: here it does, its date being "before" any time).
  With retention 0, nothing is set.
- **Erase on delete:** DELETE/ERASE and PURGE/ERASE (grammar `erase`,
  carried as `rms.FileSelection.Erase`) set the file's FCH$V_ERASE just
  before the delete (`eraseBeforeDelete`), and ods2's delete writes
  zeros over the blocks it frees, as it already did for the file's or
  the volume's mark; a file still open to a reader keeps the mark until
  its last close. SET FILE/[NO]ERASE_ON_DELETE sets or clears
  FCH$V_ERASE (`SecurityObject.SetEraseOnDelete`, write access needed),
  revising the file once as SET's other changes do (J03's revision 2,
  %X10000001). The pattern VMS writes isn't seen: zeros stay
  **unconfirmed**. HELP has SET FILE /ERASE_ON_DELETE, PURGE /ERASE, and
  DELETE's /ERASE among DELETE's qualifiers (VMS keeps it under DELETE's
  "file" subtopic, which govax's DELETE help doesn't have).
- **DIRECTORY/FULL** shows "Erase before deletion" among the file
  attributes, and at a terminal breaks that line between items at the
  terminal's width, the line before ending without its comma, as VMS
  did at 80 columns (I01, J03: "No version limit" on a line of its
  own). In a file or a batch job's log every item stays on one line,
  as VMS's logs have them (sel139's, 111 columns). Whether an item
  ending at exactly the width fits is **unconfirmed** (here it does).
- **High-water marking** needs nothing: ods2 always reads a block past
  a file's high-water mark as zeros, so /NOHIGHWATER_MARKING changes
  what's kept and shown, not what a reader sees. A choice: govax never
  shows a reader another file's old data.

Tests: rms's `TestRetention` (made by DCL's way and by `$CREATE`, a
read not due and due, a write, no retention), `TestEraseOnDelete` (a
plain DELETE keeps the data; DELETE/ERASE, a file marked by SET FILE,
and PURGE/ERASE's old version leave zeros), `TestAttributeItems` (80
columns and none). At govax the probe's I01 and J01 to J05 match VMS's
capture apart from times, file IDs, the blocks a file is given (J05),
and LBN 0, the boot block VMS's INITIALIZE writes and govax's doesn't
(J01, J03, J04's "LB SHOW" of block 0 after the marker is gone).

Subtask 9 (done), the oracle. `TestVOL194Oracle` runs the whole probe
at govax (about three minutes) and compares each case with VMS's
capture, S00 left out; `TestVOL194Diff` compares a saved capture.
mnt193b's V01 came off its list in subtask 5. After the masks every
case matches, so `vol194Differences` is empty. The masks
(`vol194Masks`, after mnt193's), each a difference by nature:

- the volume's creation date; SECURITY.SYS's profile check, its first
  longword, the XOR of the rest, which item 2's difference changes (the
  "#SEC header" line and G01's DUMP);
- the profile's item 2, 0200 on SCR191 alone of the eleven VMS volumes
  in testdata/disks, 0208 as ods2 writes it;
- file IDs, SHOW TIME, and the files' dates (rms's `TestRetention`
  holds their arithmetic);
- LB194's blocks: the boot block at LBN 0, which VMS's INITIALIZE writes
  and govax's leaves zero; the marker's contents, which hold the time;
  and FIND's first and last blocks, where each allocator put the files
  (the count, the erase evidence, is compared);
- the system's own volumes' DISK$ names, and a volume's equivalence
  name (mnt191's rule);
- HELP's texts for the erase qualifiers, govax's own words (VMS keeps
  DELETE's /ERASE under DELETE's "file" subtopic, so HELP DELETE /ERASE
  found nothing there);
- a SYNCHRONIZE of a job VMS had already lost: govax keeps a job's end
  until a SYNCHRONIZE has it (Phase 98's model) and shows the job's
  final status, which VMS's job ended with too (its log is the same).

One thing the comparison found was fixed: after an image that fails in
a procedure, DCL skips the data lines after it, with one
%DCL-W-SKPDAT, *before* the ON action the failure sets off (F02, F03,
F05, F06: CREATE's data line, then the subroutine's exit). govax unwound
first. `dclshell`'s `skipImageData` now runs before the action, for an
exit and a THEN command alike; console's
`TestProcedureInput_dataAfterFailure`.

Subtask 10 (done), the security review. Nothing it looked at needed a
fix; it's held by tests:

- **At a remote terminal** (multitest's `TestVolumeSecurity194Remote`,
  each user at a remote line as an SSH or web user is): ALICE, with no
  privilege, is refused SET VOLUME (NOTSET over RMS$_PRV) on ONE,
  mounted /SYSTEM, and on DUA1, the users' homes, for the label,
  protection, owner, and extension; /ACCESSED is NOOPER first; SET
  SECURITY/CLASS=VOLUME's owner, protection, and ACL are NOPRIV. VERA,
  with VOLPRO and no SYSNAM, is refused SET SECURITY on ONE and every
  SET VOLUME. No home block or profile changed.
- **No lockout** (`TestVolumeSecurity194Lockout`): ALICE, given ONE,
  takes every access from every category, her own too, and can make
  nothing there, but SET VOLUME puts the protection back (the owner's
  control isn't the protection's to give), and then she can. With
  DUA1's protection R for everyone, a user logs in and can make no
  file in her own directory, while SYSTEM, whose BYPASS is govax's own
  work's, still makes a directory there and widens it again.
- **A label changed under held record locks** (rms's
  `TestRecordLock_labelChanged`): RMS's file lock, the parent of a
  record's, is named with the volume's label, but the mount keeps the
  label it began with (SetVolume), so a process that opens the file
  after SET VOLUME/LABEL still meets a lock taken before it.
- **A damaged SECURITY.SYS** (rms's `TestVolumeProfileDamaged`): zeros,
  ones, a bad check, a total past the block or inside the header, item
  lengths too short or past the total, and ACEs of garbage, each mounts
  without a panic or a read past the block; ods2's decoder checks every
  length. A block that doesn't decode is no profile: the home block's
  owner and protection decide control, and SET SECURITY/CLASS=VOLUME
  writes a whole new profile. Undecodable ACEs are no ACL, so damage can
  drop an entry that denied: written into SECURITY.md, with who can
  write SECURITY.SYS (its owner and system users, by INITIALIZE's
  default file protection).

SECURITY.md's section 2.2 has "Change a volume", and 2.3 a paragraph on
volume protection, BYPASS, govax's own work, and a damaged SECURITY.SYS.

Subtask 11 (done), the documents:

- **USERS-GUIDE.md**: chapter 5's "Volume protection" (R, W, C, D,
  BYPASS alone passing, INITIALIZE's open volumes, the owner who can
  always give access back, govax's own work, an example run at govax);
  "File protection" no longer says a volume's code is only shown. In
  chapter 6, "SET VOLUME" after MOUNT and DISMOUNT (who may, each
  qualifier's effect, the label and DISK$, retention's dates, examples
  run at govax), SET SECURITY's `/CLASS=VOLUME`, DELETE's and PURGE's
  `/ERASE`, SET FILE's `/ERASE_ON_DELETE`, and DIRECTORY/FULL's line
  broken at a terminal's width. The privilege table's VOLPRO, OPER, and
  BYPASS rows.
- **HELP**: HELP SET VOLUME was subtask 4's; its /RETENTION now says
  what the periods do to files' dates. HELP SET SECURITY's /CLASS
  didn't name VOLUME, a gap since subtask 6: it now has a paragraph and
  an example.
- **VAX-VMS-INTERNALS.md**: 9.1's home block copies (where INITIALIZE
  puts them, `UpdateHome`, a damaged copy left alone) and SECURITY.SYS
  (the tenth reserved file, its header and check, both places for the
  owner and protection, the decoder); 9.13's volume check before the
  file's.
- **DEVIATIONS.md**: Phase 93's volume profile and volume protection
  bullets and Phase 148's SET VOLUME bullet marked resolved, Phase
  191's SECURITY.SYS note corrected; a new Phase 194 entry for the
  unconfirmed rules a program could notice (who may use SET VOLUME,
  retention at a read, zeros for erasing, the empty boot block, the
  profile's 0208).
- **CLAUDE.md**: rms's entry names the volume check and SET VOLUME's
  files.

Subtask 12 (done), the author's hands-on check, at a fresh profile:
a container's label changed and the old one refused at the next
MOUNT; the volume's owner, protection, and ACL set by SET VOLUME and
SET SECURITY/CLASS=VOLUME and kept across a remount; at a remote
login, a user with no privilege could list the volume but neither
create a file there nor change it; retention's expiration date and
SHOW DEVICES/FULL's periods; SET FILE/ERASE_ON_DELETE's mark, and
DELETE/ERASE and PURGE/ERASE; DIRECTORY/FULL's line broken at 80
columns and whole in a file; HELP SET VOLUME /RETENTION and HELP SET
SECURITY /CLASS. Passed.

Subtask 13 (done), the close-out: PLAN.md's phase index and summary,
CLAUDE.md, and the list below.

## Where things stand

Done 2026-12-19. SET VOLUME, every qualifier VMS 7.1 takes; SET
SECURITY/CLASS=VOLUME and `$SET_SECURITY`'s VOLUME class; volume
protection checked before every file's; retention dates; erase on
delete; ods2 v0.1.43's home block and SECURITY.SYS API. Held to
`testdata/vol194` by multitest's `TestVOL194Oracle`, with no
differences, reviewed for security (`volsec194_test.go`, rms's
`TestVolumeProfileDamaged` and `TestRecordLock_labelChanged`), and
checked by hand.

The follow-up list:

- **Unconfirmed rules** (DEVIATIONS.md's Phase 194 entry): whether
  SYSPRV and a system UIC are alike for SET VOLUME; CONTROL of a file
  asking nothing of the volume, and the ACP's enter and BACKUP's replace
  asking no C; retention at a read (a due date moved, a file with no
  date given one); zeros as the erase pattern; an attribute item ending
  at exactly the terminal's width; who may read a volume's profile
  (anyone); an alarm naming the volume by its label; WRITLCK for
  `$SET_SECURITY` of a /NOWRITE volume; CONFLICT for SET
  SECURITY/CLASS=VOLUME's /LIKE, /DEFAULT, and selection qualifiers; SET's
  other qualifiers leaving %X10000001. A later probe could settle each.
- **The boot block**: VMS's INITIALIZE writes one at LBN 0, govax's
  leaves the block empty; the oracle masks it. It belongs with
  INITIALIZE's volume qualifiers (`/OWNER_UIC`, `/PROTECTION`,
  `/HIGHWATER`, ...), in the `$INIT_VOL` candidate phase.
- **A file's extension** isn't raised to the volume's default, as the
  *Guide to OpenVMS File Applications* (3.2.1.3.1) says RMS does; the
  volume's is used only where the file's is 0, which B05 matched.
- **`/OVERRIDE=SECURITY`** at MOUNT still changes nothing now that
  SECURITY.SYS is read.
- **A logical name table's profile** still can't be changed (Phase 93's
  DEVIATIONS bullet).
