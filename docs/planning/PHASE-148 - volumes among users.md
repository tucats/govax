# Phase 148 — Multiuser: volumes and devices among users

**Status:** planned 2026-12-05. Not started.

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 148 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it and against the DCL
Dictionary, settles the open questions, and rewrites the requirements and
subtasks as the phase's decisions before any other work starts.

This phase needs the multiuser mode of Phase 145. It does not depend on
Phases 149 or 150.

## Goal

Volumes are mounted as VMS mounts them among several users. MOUNT's
default is a private volume, which belongs to the user who mounted it and
is dismounted when that user logs out. `/SHARE` lets other users mount
the volume too, and it stays until the last of them dismounts or logs
out. `/GROUP` and `/SYSTEM` make a volume the group's or everyone's, with
the privileges VMS requires. ALLOCATE and DEALLOCATE reserve devices. An
ordinary user may create RAM disks within a quota.

## Starting point

- **Every mount is the system's.** MOUNT has `/WRITE` and `/LOG`, needs
  SYSNAM, and nothing owns a mounted volume. Every volume is dismounted
  when govax ends (`Mounts.DismountAll`; finding 7).
- **The mount table** is `rms.MountTable` (`internal/rms/mount.go`); the
  command is `internal/dclcmd/mount.go`; the grammar is in `console.dcl`.
- **There is no ALLOCATE or DEALLOCATE.**
- **RAM disks** (Phase 96) and **host container files** (Phase 97's host
  gate).
- **Interactive processes, logout, and hang-up** (Phase 144), so a
  process's end can dismount what it owns.

## Governing decisions (Phase 141)

- **Decision 10, VMS's four kinds of volume.** MOUNT gains `/SYSTEM`
  (SYSNAM), `/GROUP` (GRPNAM), and `/SHARE`, and its default becomes a
  private volume, which needs no privilege: the device is allocated to
  the mounting process, the label's logical name goes in its job's table,
  and the volume is dismounted when the process is deleted. A shared
  volume counts its mounters. A system volume's owner is the system
  (process 1); a group volume's is the group. DISMOUNT needs SYSNAM or
  GRPNAM for those. What govax mounts itself (the system volume,
  `--mount`, the default volume, STARTUP.COM's) is `/SYSTEM`, and in
  single-user sessions MOUNT's default stays system-wide, so existing
  procedures see no change. Mounting a host container file stays a host
  access (SYSPRV in multiuser mode), so an ordinary user's private
  volumes are RAM disks.

## Sources

- The OpenVMS 7.3-1 *DCL Dictionary*: MOUNT, DISMOUNT, ALLOCATE,
  DEALLOCATE, SHOW DEVICE.
- *VAX/VMS Internals and Data Structures*, for device ownership and
  allocation.
- Phase 141, section A.1, which quotes the Dictionary's rules.

## Requirements (proposed; subtask 1 settles them)

1. **The mount's owner and kind** in `rms.MountTable`.
2. **The qualifiers** `/SYSTEM`, `/GROUP`, and `/SHARE`, and the private
   default in multiuser mode, in the grammar and in MOUNT.
3. **Access.** Only the owner's job reaches a private volume; others
   receive the status that VMS returns.
4. **The label's logical name** in the job, group, or system table, by
   kind.
5. **DISMOUNT**: its rules and privileges, and a shared volume's count.
6. **Dismount at process deletion and at hang-up**, including with files
   open.
7. **ALLOCATE and DEALLOCATE**, and SHOW DEVICE's states for allocated
   and mounted devices.
8. **RAM disks for ordinary users**, within a quota.

## Subtasks

1. **Survey.** Read the mount table, MOUNT, DISMOUNT, and the RAM disk
   code, and what Phases 144 to 146 left. Settle the open questions.
   Rewrite the requirements as decisions. The author reviews the result.
2. **The owner and kind in the mount table.**
3. **MOUNT's qualifiers and the private default.**
4. **Access to a private volume.**
5. **The label's logical name by kind.**
6. **DISMOUNT and shared counts.**
7. **Dismount at process deletion and at hang-up.**
8. **ALLOCATE, DEALLOCATE, and SHOW DEVICE.**
9. **RAM disks for ordinary users.**
10. **Probe**, by one user at the console (the author's simh VAX permits
    one login; Phase 141, "Probes"): the messages and SHOW DEVICE lines for
    each kind of mount, DISMOUNT, and, by logging out and in again, what
    logout does to each. Its output becomes an oracle test. Another user's
    access to each kind, and DISMOUNT by a user who did not mount the
    volume, rest on the DCL Dictionary's text and examples, marked "from
    the manuals' examples" and listed as unconfirmed in DEVIATIONS.md.
11. **Documents.** USERS-GUIDE.md (MOUNT, DISMOUNT, ALLOCATE, DEALLOCATE),
    HELP, and DEVIATIONS.md. Each follows `docs/planning/STYLE-GUIDE.md`.

## Tests

- Each kind of mount, by two users on virtual lines, with the access and
  DISMOUNT rules of each.
- A private volume with an open file when its owner's line hangs up.
- Single-user MOUNT unchanged: every existing oracle and procedure.

## Open questions for the survey

1. What quota limits an ordinary user's RAM disks, and where is it set
   (a configuration key, or an account field)?
2. Does `/SHARE` of a volume that another user mounted privately fail,
   and with what status?
3. How does SHOW DEVICE display a device allocated to another user?

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- Private, shared, group, and system mounts by two SSH sessions as different accounts, as the USERS-GUIDE.md examples describe them.

## Out of scope

- Mounting host container files by ordinary users (refused by Decision
  10).
- Tape and other device classes govax does not have.

## Where things stand

Not started. Next: subtask 1, the survey.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements.
- **2026-12-05** — The probe (subtask 10) limited to one user at the
  console, since the author's simh VAX permits one login; the rules
  between users rest on the manuals.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
