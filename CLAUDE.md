# CLAUDE.md

This file provides guidance to Claude Code when working in this repository.

## Project overview

`govax` is a from-scratch Go rewrite (not a cross-compile) of `eVAX`, a C emulator for
a DEC VAX/VMS system. The goal is a careful evaluation of the C implementation followed
by rewriting it in idiomatic Go, with a comprehensive unit test suite the C version
never had. It has since grown well past eVAX: VMS's services and run-time libraries,
DCL, RMS on real ODS-2 volumes, MACRO-32, LINK, a debugger, paging, a FORTRAN
compiler (VAX FORTRAN, Fortran 90/95) and a PL/I compiler (VAX-11 PL/I),
each checked against real VMS 7.1/7.3 output by probe programs.

**Phases.** Work is organized in numbered phases. For any phase, read
`docs/planning/PLAN.md` (the plan, locked-in architecture decisions, the phase index,
and a summary of each finished program) and that phase's doc,
`docs/planning/PHASE-nn - topic.md` (goal, survey, decisions, subtasks, and a dated
progress log; its "Where things stand" is the follow-up list). Read the relevant phase
doc before starting work on a subsystem, extend its progress log as you go, and mark
each finished subtask "(done DATE)" in its subtask list. An item an old phase doc or
DEVIATIONS.md lists that a later phase did is marked where it was written,
"*(Resolved in Phase N.)*". The latest program is multiuser (Phases 141 and 143–151, done
2026-12-07; Phase 141's doc has the plan, Phase 151's the follow-up list), followed by
Phases 152 (one footing), 153 (password expiration), 154 (TYPE as a PL/I
program over DCLSHR.EXE, done 2026-12-07), 155 (library updates among
processes, done 2026-12-08), 156 (HFSRTL, the host file library, done
2026-12-08), 157 (normalized messages, done 2026-12-09; the message
style is `docs/planning/STYLE-GUIDE.md`'s "Message texts"), 158
(rounding out LIB$: all but 15 of LIBRTL's entries, done 2026-12-09), 159 (WHAT, a
PL/I utility showing what each user runs, and the image a Go command shows, done
2026-12-09), 160 (a smaller image: stripped builds, `gopackages` without
HTTP, compressed embedded files; 48.7 MB to 30.1 MB on macOS, done 2026-12-09),
161 (print queues: LPAn: printers printing on the host, printer and
generic queues, VMS's PRINT, done 2026-12-09), 162 (I/O counts:
terminal output, Ctrl/T, and `$BRKTHRU` counted as VMS counts them, done
2026-12-10), 163 (ANALYZE/DISK_STRUCTURE [/REPAIR], VMS 7.1's
checks and repairs of an ODS-2 volume, and `govax analyze
--disk-structure` for one mounted nowhere, done 2026-12-10), 164
(disk quotas: QUOTA.SYS, charging in ods2's write paths, SYSMAN and
DISKQUOTA, SHOW QUOTA, `IO$_ACPCONTROL`'s quota functions, ANALYZE's
INCQUOTA; done 2026-12-11), and 165 (terminal scripts: `govax --script`,
a VT100 screen model, captures, groundwork for EDIT/EDT; done 2026-12-11).
The EDT program, Phases 166–172 (EDIT/EDT as a Go package, `internal/edt`),
was planned 2026-12-11; Phase 166's doc has the plan and decisions.
Phase 166 (the core: EDIT/EDT, the buffer model, files in and out, line
mode's frame with TYPE, INSERT, EXIT, and QUIT) was done 2026-12-11,
Phase 167 (line mode, every command but CHANGE) the same day, and
Phase 168 (nokeypad commands and hardcopy change mode) the same day,
Phase 169 (the screen: nokeypad mode at a VT100) on 2026-12-12, and
Phase 170 (keypad mode: the key table, GOLD and counts, prompts and
COMMAND, Ctrl/K, the keypad HELP) the same day, and Phase 171 (startup
files, macros, the journal and `/RECOVER`, HELP and EDTHELP.HLB) the
same day; Phase 172 (the milestone and close-out: SET PROMPT's strings
used, the milestone's sessions as tests and on the simh VAX, a probe
round of the unconfirmed rules, EDT the default editor, USERS-GUIDE.md's
chapter 13 "The EDT editor") the same day, which finished the program;
its doc's "Where things stand" is the follow-up list.
Phase 173 (profile roots: `vax.root`, each profile's system in a host
directory of its own, `~/.govax/PROFILE_root` by default, the default
profile's files moved there from `~/.govax`, `config remove` deleting a
default root through gopackages v0.1.7's delete hook, `config copy`
leaving out what would share a system through v0.1.8's copy hook) was done
2026-12-12, ahead of Phase 172.
Phase 174 (RUN (Process): detached processes and RUN subprocesses,
every qualifier, LOGINOUT `/AUTHORIZE`, the scheduling qualifiers and
CANCEL, MAXDETACH, SHOW PROCESS/SUBPROCESSES) was planned 2026-12-12
and done 2026-12-13, held to its probe, `testdata/run174`, by
multitest's `TestRUN174Oracle`, with the author's hands-on check; its
doc's "Where things stand" has the follow-ups.
Phase 175 (the run-time libraries as images in SYS$SHARE, `internal/rtlimage`)
was planned and carried out 2026-12-13.
Phases 176 (the script language: cases and recovery, procedures and
includes expanded when loaded, `SYNC`, a built-in library), 177
(connections: how a script reaches any VMS and leaves it, configured by
each developer, nothing presuming simh; LOGIN and LOGOUT with passwords
held encrypted in memory only), and 178 (`govax probe`, file exchanges,
ttprobe.py retired) were planned 2026-12-13; Phase 176's doc has the
survey, the decisions, and the outlines of 177 and 178. Phase 176 was
done the same day, with USERS-GUIDE.md's chapter 14, "Terminal
scripts" (since Phase 178, `docs/SCRIPTING.md`); its doc's "Where things stand" is the follow-up list.
Phase 177 (connections, credentials, LOGIN and LOGOUT, REQUIRES,
CLEANUP, DCL's prompt as VMS writes it) was planned and done 2026-12-13;
its doc is `docs/planning/PHASE-177 - connections.md`, its "Where
things stand" the follow-up list. Phase 178 (`govax probe`, file
exchanges, ttprobe.py retired, the milestone exit175 run end to end on
the author's simh, USERS-GUIDE.md's chapter 14 moved to
`docs/SCRIPTING.md`) was planned 2026-12-13 and done 2026-12-14; its
doc is `docs/planning/PHASE-178 - running probes.md`, its "Where
things stand" the follow-up list.
The web terminal program, Phases 179–184 (`--webserver`, a VT100
emulator in plain JavaScript written from scratch, VMS's login dialog
in the line, headless Chrome as the test harness), was planned
2026-12-14; Phase 179's doc has the plan, the decisions, and the
questions for the author's review. Phase 179 (the survey,
`internal/websocket`, `internal/webline`, the TTW units, `--webserver`
and `vax.web.*`) was done 2026-12-14. Phase 180 (VMS's login dialog in
the line, `internal/logindialog`, held to the probes `testdata/web180`
and `web180b` by webline's oracles; `internal/breakin`, one break-in
Checker for both listeners; HTTPS, `vax.web.certificate` and the rest;
a security review) was done 2026-12-14; its doc's "Where things stand"
has the follow-ups. Phase 181 (the emulator's core: a VT100 in plain
JavaScript, `internal/webline/static/vt100/`, tested by node and held to
`vtscreen` over every capture and `testdata/vt181` by
`TestVT100CrossCheck`) was done 2026-12-14. Phase 182 (the browser under
test: `internal/browsertest`, headless Chrome over govax's own CDP client
and Safari over WebDriver; a first page; `tools/look`, screenshots to
look at; the first browser tests) was done 2026-12-14, in Chrome and
Safari. Phase 183 (the terminal in the browser: rendering, the status
bar and settings, the bell, the keyboard and full screen, the on-screen
keypad with EDT's names, the window's size and DECCOLM, paste and copy,
the connection states and Return to log in again, `Server.Close`'s
1001) was done 2026-12-14, with the author's hands-on check in Safari
and Chrome. Phase 184 (terminal scripts through a real browser, the
multiuser mix, the security review, the documents; fit and finish for
remote logins: login failures reported, SHOW INTRUSION and
DELETE/INTRUSION_RECORD, SYSMAN's SHUTDOWN NODE, held to
`testdata/fit184`; the console's LOGOUT shutting down only with
`vax.console.logout.shutdown` true) was done 2026-12-15, with the
author's hands-on check, which finished the program; its doc's "Where
things stand" is the follow-up list.
Phase 185 (logins at the console: a multiuser govax's OPA0: a terminal
that users log in at and out of in turn while the system runs, VMS's
login dialog there, no login at boot without `--user`, SYSTEM never
locked out of it, held to `testdata/opa185`; `--verbose`, the web
listener's refusals told to the operator) was planned and done
2026-12-15; its doc is `docs/planning/PHASE-185 - console logins.md`,
its "Where things stand" the follow-up list.
Phase 186 (host lockdown: `vax.multiuser.host`, false by default,
closing the host to a remote login and what it starts whatever its
privileges, by an inherited origin mark; RMS's host context put
behind the gate) was planned and done 2026-12-15; its doc is
`docs/planning/PHASE-186 - host lockdown.md`.
Phase 187 (starting a multiuser system: `--multiuser` a switch, `--ssh`
and `--web [address:]port` its listeners, `vax.multiuser.default`,
`vax.multiuser.ssh`, and `vax.multiuser.web` a profile's, the old port
and address keys and `--webserver` retired and told of, `retired.go`)
was planned and done 2026-12-16, with the author's hands-on check; its doc is
`docs/planning/PHASE-187 - starting a multiuser system.md`.
Phase 188 (the node name: `vax.node.name`, else the host's short name,
in upper case, for $GETSYI, LIB$GET_HOSTNAME, SHOW SYSTEM, and full
device names) was planned and done 2026-12-16; its doc is
`docs/planning/PHASE-188 - node name.md`. Phase 189 (READ/TIME_OUT: a
read of the terminal limited from the prompt and between keys, as
IO$M_TIMED limits a `$QIO` read; held to `testdata/read189` by
multitest's `TestRead189Oracle`; the web terminal's answerback taking
control characters, written `<CR>`) was planned and done 2026-12-16;
its doc is `docs/planning/PHASE-189 - READ time out.md`. Phase 190
(RMS's `$GET` of a terminal, every option: RAB$V_TMO, RAB$L_STV and
the terminator, escape sequences, Ctrl/Z, CVT, RNE, RNF, PTA, CCO;
`$TRMDEF` from VMS's values; item-list reads, RAB$V_ETO, and read-verify
fields; held to `testdata/get190` and `get190b` by multitest's
`TestGet190Oracle` and `TestGet190bOracle`) was planned and done
2026-12-17; its doc is `docs/planning/PHASE-190 - terminal GET.md`.
Phase 191 (containers and devices: a container put in a disk drive as
a pack is, SYSMAN's CONTAINER ATTACH, DETACH, and SHOW and govax's
`--attach`; MOUNT's second parameter the volume's label, checked;
`/CONTAINER` for one mount; an empty drive's MEDOFL and the
operator-assisted mount through OPCOM; the root's `containers.json`,
the one way through the host lock; OPER for attaching; INITIALIZE of
an attached container; a drive's protection, SET and SHOW
SECURITY/CLASS=DEVICE; held to `testdata/mnt191` by multitest's
`TestMNT191Oracle`) was planned and done 2026-12-17, with the
author's hands-on check; its doc is
`docs/planning/PHASE-191 - containers and devices.md`.
Phase 192 (device security: every device's profile from its class's
template, `$ASSIGN`, `$ALLOC`, ALLOCATE, and `$QIO` asking it, a
terminal's owner the user's at login, disks' profiles and the templates
kept in VMS$OBJECTS.DAT, SET AUDIT/ALARM and device alarms; held to `testdata/dev192` by
multitest's `TestDEV192Oracle`) was planned and reviewed 2026-12-17 and
done 2026-12-18, with the author's hands-on check; its doc's "Where
things stand" is the follow-up list; its doc is
`docs/planning/PHASE-192 - device security.md`.
Phase 193 (the `$MOUNT` and `$DISMOU` services: MOUNTSHR.EXE and
DISMNTSHR.EXE, one mount engine behind them, MOUNT and DISMOUNT made
PL/I images that call the services, the item list and flags, a volume
marked for dismount, held to `testdata/mnt193` and `mnt193b` by
multitest's `TestMNT193Oracle` and `TestMNT193bOracle`; the security
review `mountsec193_test.go`) was planned 2026-12-18, reviewed
2026-12-19, and done the same day, with the author's hands-on check;
its doc is `docs/planning/PHASE-193 - mount services.md`, its "Where
things stand" the follow-up list.
Phase 194 (SET VOLUME: a mounted volume's home block rewritten, every
copy, through new `ods2` API; SECURITY.SYS's volume profile; SET
SECURITY/CLASS=VOLUME; volume protection, retention, erase on delete,
and high-water marking carried out; held to `testdata/vol194` by
multitest's `TestVOL194Oracle`; the security review
`volsec194_test.go`) was planned, reviewed, and done 2026-12-19, with
the author's hands-on check; its doc is
`docs/planning/PHASE-194 - SET VOLUME.md`, its "Where things stand"
the follow-up list.
Phase 195 (build versions: each image and library `go generate` makes names the govax
build that made it, stamped from `cmd/govax/tools/buildver.txt` only
when what builds it changed, `internal/buildver`; the linker
identification's 15 characters keep the version before "GOVAX" and the
"V") was planned and done 2026-12-19; its doc is
`docs/planning/PHASE-195 - build versions.md`.
Phase 196 (save sets from elsewhere: SET FILE/ATTRIBUTE as VMS 7.3-1's;
BACKUP refusing a save set whose records VMS refuses, naming the
repair; BACKUP/VERIFY, /INTERCHANGE, and the tape qualifiers; directory
files saved by the name pattern, created directories given the
recorded protection; held to `testdata/bck196` by multitest's
`TestBCK196Oracle`) was planned and done 2026-12-20, the BLISS-32 kit
installed on the simh VAX from save sets govax repacked; its doc is
`docs/planning/PHASE-196 - save sets from elsewhere.md`, its "Where
things stand" the follow-up list.
The tape program, Phases 197–203 (simh's `.tap` images as tapes in
drives MUA0: to MUA3:, VMS 7.1 on simh the benchmark, files byte for
byte compatible with simh's; the format is
`docs/planning/TAPE-FORMAT.md`, a clean-room specification: never open
simh's source), was planned and reviewed 2026-12-20; Phase 197's doc
has the plan, the decisions, and the review, and Phases 198 to 203 have
draft docs reserving their numbers. Phase 197 (`internal/tapeimage`;
`$MTDEF`; the drives, which STARTUP.COM defines, `vax.tape.drives` of
them; reels attached as containers, SYSMAN's CONTAINER ATTACH/CREATE
and `--attach-create`; tapes in `govax probe`; `govax tape`; the probe
`testdata/tp197`, held to by multitest's `TestTP197Oracle`) was done
2026-12-20; its doc's "Where things stand" is the follow-up list.
Phase 198 (the magtape driver: `rms.TapeUnit` and
`corevms/tapedriver.go`, every TU81 `$QIO` function, MOUNT/FOREIGN and
DISMOUNT of a tape, CONTAINER ATTACH/CAPACITY; held to
`testdata/drv198` by multitest's `TestDRV198Oracle`; `testdata/simh`,
reproducers of simh's defects) was planned and done 2026-12-20; its
doc's "Where things stand" is the follow-up list.
Phase 199 (ANSI volumes: `internal/ansilabel`, INITIALIZE and MOUNT of
a labeled tape, the tape ACP's file and positioning functions,
`rms/tapeacp.go` and `corevms/tapeacp.go`; held to `testdata/ans199`
and `ans199b`, VMS's VOL2, by multitest's `TestANS199Oracle` and
`TestANS199bProbe`) was done 2026-12-20; its doc's "Where things
stand" is the follow-up list.
Phase 200 (RMS and DCL on tape: `rms.TapeStream`, a tape a third kind
of place beside the host and a volume, the utilities, DCL's file I/O,
and a program's RMS services on it, `rms/rmstape.go`; volume sets, the
switch a retry in rms and the operator asked through OPCOM,
`corevms/tapevolume.go`, `dclcmd/tapevolume.go`; held to
`testdata/rms200` and `rms200b` by multitest's `TestRMS200Oracle` and
`TestRMS200bOracle`) was planned 2026-12-20 and done 2026-12-21; its
doc's "Where things stand" is the follow-up list.
Phase 201 (BACKUP on tape: `rms/tapesaveset.go`, a save set as a file
of a volume BACKUP mounts foreign; the label checks and QUIT, NEW, and
OVERWRITE at the terminal or through OPCOM, `dclcmd/backuptape.go`; the
tape qualifiers; list, restore, and compare from tape; save sets across
reels, `dclcmd/backupvolumes.go`, `backup.VolumeOutput`; held to
`testdata/bck201` by multitest's `TestBCK201Oracle`) was done
2026-12-21; its doc's "Where things stand" is the follow-up list.
Phase 202 (image and incremental backup: BACKUP/IMAGE save, restore,
and compare, /RECORD, /SINCE=BACKUP, BACKUP/INCREMENTAL, /DELETE,
/FAST, /JOURNAL, /PHYSICAL, copy and compare between disks; INITIALIZE's
disk qualifiers, DUMP/HEADER, SET FILE/REMOVE and /ENTER, DISMOUNT
unloading a removable disk; SET MAGTAPE, `dclcmd/setmagtape.go` over
`corevms/magtape.go`; held to `testdata/inc202` and `mag202` by
multitest's `TestINC202Oracle` and `TestMAG202Oracle`) was done
2026-12-22, with the author's hands-on check; its doc's "Where things stand" is the follow-up list.
Phase 203 (the tapes milestone: `govax tape files`, `extract`, `build`,
and `add` over `internal/tapehost`; reel stepping, a stacker, SYSMAN's
CONTAINER ATTACH/STEP and `--attach-step`; `docs/USING-TAPES.md`;
SECURITY.md's Survey 3, tapes in a multiuser system; the probe
`testdata/ms203`, run on the author's simh, held to by multitest's
`TestMS203Oracle`, with `TestMS203VMSReels` reading VMS's reels at
govax) was done 2026-12-22, with the author's hands-on check, which
finished the tape program; its doc's
"Where things stand" is the follow-up list.
Phase 204 (the vault: `--vault` and `vax.vault.*`, a host directory of
each user's reels and disks, `internal/vault`; an automated operator,
`corevms/vault.go`, that answers MOUNT's, BACKUP's, and RMS's requests
by loading or creating the reel, from the needs requests carry,
`corevms/vaultneed.go`; the VAULT command; `SYS$EXAMPLES:VAULT_BACKUP.COM`,
a week of backups run unattended in multitest's
`TestVaultBackupWeek204`; SECURITY.md's Survey 4) was planned and done
2026-12-22, with the author's hands-on check (S4-2, a shared drive,
fixed 2026-12-23 by the vault's holds); its doc is
`docs/planning/PHASE-204 - tape vault.md`, its "Where things stand"
the follow-up list.
Phase 205 (PL/I performance: `/OPTIMIZE` again, for fewer memory
references: constants regrouped, live ranges colored over R0 to R11,
small procedures expanded in line with their traceback rows kept
(`opt/inline.go`, `dbgsym/inline.go`), an array element held in a
register through its loop, TRANSLATE's and VERIFY's tables made when
compiling; words in registers, ranges by place, variables whose
addresses are given away kept in registers between the calls
(`opt/confined.go`, `opt/descriptors.go`), common values across blocks,
subscripts stepped with their loops; the kernels and the measuring build,
`testdata/opt205`; `TestPLIOptimizerRandom`, programs compiled both ways
at random) was planned 2026-12-24 and done 2026-12-25; its doc is
`docs/planning/PHASE-205 - PLI performance.md`, its "Where things stand"
the follow-up list (calls between modules, a VMS round for the forms
real MACRO hasn't assembled).
Phase 206 (FORTRAN performance: `/OPTIMIZE` again, as Phase 205 did
PL/I's, for fewer memory references: a function's value of a derived type
built where it is assigned (`opt/results.go`), records moved by quadwords
(`opt/moves.go`), variables nothing reads after RETURN kept in registers,
each of a variable's lives a cell of its own (`opt/webs.go`), a register
weighed against its save, a function's value read from R0
(`opt/callvalues.go`), calls of a file's small procedures expanded in
line with their traceback rows kept (`opt/inline.go`; nothing with
`/DEBUG`'s symbols), the ranges of integers followed (`opt/ranges.go`:
MOD by a power of two a mask, tests settled), an array element held in a
register through its loop (`opt/elements.go`), FTNRTL's VERIFY and SCAN;
the kernels and the
measuring build, `testdata/opt206`; `TestFortranOptimizerRandom`,
programs compiled both ways at random) was planned 2026-12-25 and done
2026-12-26; its doc is `docs/planning/PHASE-206 - FORTRAN performance.md`,
its "Where things stand" the follow-up list (the subtasks not done,
expansion across files, a VMS round for six corpus programs).
Phase 207 (container locking: one govax process at a time writes a
container, each attachment holding a host lock on its open file, on Windows
too; `hostlock.Guard` around whatever else changes one; host diagnostics,
`internal/hostdiag` and `corevms/hostreport.go`, which host file is locked
and by which process, told only to the console and `govax-host.log`;
SECURITY.md's Survey 5) was planned and done 2026-12-27, with the author's
hands-on check; its doc is
`docs/planning/PHASE-207 - container locking.md`, its "Where things stand"
the follow-up list.
Phase 208 (flaky tests: each test that failed under a full run's load
and passed alone run to ground, `tools/flake`, one test or a package
run many times under load and stalls; ten faults of govax's found and
fixed, each an order of two steps a busy host could come between, among
them `internal/forksafe`, an interrupt key typed before its image
began, and a waiting process shown computable; the rest the tests',
their patterns in FLAKY-TESTS.md's "Working a flake") was done
2026-12-27; its doc is `docs/planning/PHASE-208 - flaky tests.md`, its
"Where things stand" the follow-up list.
Phase 209 (a process's failure is its own: nothing that an unprivileged
program does to itself stops the system) was opened 2026-12-27 from a
bug report. Subtask 1 was done the same day: an image that exits with
its own stack written over ends as an image does, where image exit,
finding no call frame to return from, halted the CPU (`cpu.ImageEnder`,
`machine.EndImageWithoutFrame`, the CLI's own stack pointer). Its doc is
`docs/planning/PHASE-209 - a process's failure.md`. Subtask 2, the same
day: a Go error returned by something govax did for a process's user- or
supervisor-mode code ends that process's image with SS$_BUGCHECK, as VMS
treats a bugcheck from those modes, the text told to the console and the
host log (`%GOVAX-E-PROCFAIL`, `machine/processfailure.go`,
`hostdiag.Reporter.ProcessFailed`); process 1 of single-user govax still
shows the raw error. Subtask 3, the same day: an error in the search
for a condition handler (a handler that can't be called,
`SYS$SRCHANDLER` reached cold, the dispatch's arrays ruined) goes to
the last chance handler, one report and the image's end, as VMS 7.1
does it (the probe `testdata/cond209`, held to by multitest's
`TestCond209Oracle`; `corevms/condition.go`'s "An error in the
search"). Subtask 4, the same day: the rest of the survey (the phase
doc's table of routes); a failure in a process under its own debugger
reaches the session as the image's end (`debuggedFailure`). Subtask 5,
2026-12-28: a random test (multitest's `TestProcessAbuseRandom209`:
MACRO programs that damage their own frames, stack, pages, ASTs, and PSL
in a multiuser system that must stay up; `GOVAX_ABUSE_SEED`,
`GOVAX_ABUSE_RANDOM`, `GOVAX_ABUSE_KEEP`) and the six faults it found:
image rundown repairs the user stack (`corevms/userstack.go`'s
`restoreUserStack`), the subprocess CLI keeps a copy of its own frames
and clears the PSL's flags when an image ends (`dclshell/subcli.go`), a
handler search round a chain of frames that never ends runs in parts
(`searchSlice`, `Environment.Again`), `$UNWIND` counts frames to a limit
(`maxUnwindFrames`), an AST ends by REI's rules (`cpu.REIAllows`), and
DCL's Ctrl/Y AST can't be held back by the image (`corevms/ast.go`'s
"The command interpreter's AST"). Subtask 6, the same day:
SECURITY.md's Survey 7 (Appendix H), which finished the phase, with
the author's hands-on check the same day. Its "Where things stand"
lists what is still open.
Phase 210 (DCL in supervisor mode: the CLI stub in supervisor mode on
a supervisor stack in P1, VMS 7.1's 32 pages that end at `7FFED800`; an image in
user mode on a stack of its own; `$EXIT` searching inward to DCL's
termination handler; a supervisor-mode Ctrl/Y AST; Phase 209's repairs
removed) was proposed 2026-12-28 on the branch `phase-210-plan` and
accepted by the author the same day; its doc,
`docs/planning/PHASE-210 - DCL in supervisor mode.md`, has the survey,
the recommendation, the decisions, the review, and the subtasks. Its
twelve subtasks are done, with the author's hands-on check
(2026-12-28). Option B (subtasks 2 to 8) was done 2026-12-28, its last
subtask the rundown set beside VMS's list (an image's `$DELPRC` of
itself and its `$EXIT` from executive or kernel mode delete the
process, `corevms.ExitDeletesProcess`) and multitest's
`TestCLIAbuseRandom210`, random programs aimed at their command
interpreter with Ctrl/Y typed at them. Option C's parts (subtasks 9 to
11) were accepted the same day. Subtask 9 was done 2026-12-28: process
1 of single-user govax on the same footing, the console in supervisor
mode on the supervisor stack once `EXE$INITIALIZE` has run, RUN
starting its image in user mode on a new user stack
(`machine.Machine`'s `EnterRoutine`, `restoreConsole`,
`ForceImageExit`, `declareConsoleChangeMode`; console's
`mode210_test.go`). Subtask 10, the same day: multitest's
`TestMode210Oracle` holds govax to the probe's capture,
`testdata/mode210`, at a single-user govax, in a session, and with
VMS's own image of the probe program, its listed differences checked
for stale entries. Subtask 11, the same day: SECURITY.md's Survey 8
(Appendix I), PLAN.md's summary, and the checklist for the author's
hands-on check, which passed the same day ("The author's hands-on
check" in its doc). Subtask 12, the same day, asked for after the
close-out: a routine that is called while process 1's image is
stopped (the debugger's CALL, SPAWN at the Ctrl/Y level) returns to
the image, whose registers the machine keeps
(`machine/imagecall.go`); CALL is held to VMS's log,
`testdata/dbgcmd`'s `call.dlg`, by both debugger session oracles. The
doc's "Where things stand" lists what is still
open. The branch was merged into main 2026-12-28, at the author's word.
Phase 211 (a deviations round: DEVIATIONS.md read against the code, its
stale entries marked or moved; eight small fixes where VMS's answer was
already on record, among them an exception's new PSL, DCL's OPEN of a
mailbox, and a login's working set; the lexical functions read against
the DCL Dictionary; eleven probes run by the author at the simh VAX in
three sittings, `testdata/mar211`, `svc211`, `dcl211`, `dcl211b`,
`fil211`, `fil211b`, `fil211c`, `tty211`, `prt211`, `prt211b`, and
`pwd211`, each with an oracle that lists its known differences and
fails when one comes to match (multitest's `probe211`); DISALLOW's
`%DCL-W-CONFLICT`; the separation pages as VMS's symbiont prints them,
`internal/symbiont`'s `TestSymbiontPrt211b`; a directory's blocks split
as VMS splits them, ods2 v0.1.48; DEVIATIONS.md restructured, in
sections by subject with "Open items" first) was planned 2026-12-28
and done 2026-12-29; its doc is
`docs/planning/PHASE-211 - deviations round.md`, its "Where things
stand" the list of what is unconfirmed still.
Phase 212 (process quotas charged: ASTLM, TQELM, BIOLM, DIOLM, BYTLM,
and FILLM charged and refused where a service uses the resource, the
counts derived from what is outstanding, `corevms/quotause.go`, one
check a quota and the registry `quotaCharges`, `corevms/quotacharge.go`;
`$QIO`'s resource wait; what DCL holds, `corevms/quotastanding.go`; CPULM
for every process, JTQUOTA; `$GETJPI`'s count items and SHOW
PROCESS/QUOTAS showing what is left; held to the probe
`testdata/quo212` by multitest's `TestQuo212Oracle`;
`TestQuotaRandom212`) was planned and done 2026-12-29, with the
author's hands-on check (2026-12-30); its doc is
`docs/planning/PHASE-212 - process quotas.md`, its "Where things
stand" the follow-up list, and VAX-VMS-INTERNALS.md's section 7.23 has
the design and the differences from VMS. A service that takes a
resource a quota limits asks the quota's check and is listed in
`quotaCharges` (`TestQuotaChargesRegistry`); nothing keeps a count.
Phase 213 (JSONRTL, a JSON library in MACRO-32: `SYS$SHARE:JSONRTL.EXE`,
VAX code as FTNRTL is, its `JSON$` routines parsing a text and reading
the parsed items, callable from FORTRAN, PL/I, and MACRO-32; the
sources and a sample program in each language in
`SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]`; `docs/JSON-LIBRARY.md`, whose
programs `TestGuideExamples` runs; held to Go's `encoding/json` as a
model by `TestCorpus` and `TestJSONRandom213`) was planned and done
2026-12-30, with the author's hands-on check, which included the
sources built and run on the simh VAX; its doc is
`docs/planning/PHASE-213 - JSON library.md`, its "Where things stand"
the follow-up list. Its subtask 11, after the check (a terminal and a
mailbox as the file, held by multitest's `TestJSONTerminal213`), has
a probe of its own, `testdata/rms213`: what `$OPEN` stores and what
`$READ` does for a terminal, a mailbox, and `NL:` opened for records or
blocks (`rms/deviceread.go`, `storeDeviceFormat`), which multitest's
`TestRMS213Oracle` holds govax to.
Phase 214 (the Message utility: the MESSAGE command and `govax
message`, `internal/message`; message sections in images, their layout
`docs/planning/MESSAGE-FORMAT.md`, a clean-room specification from the
files of two probes, `testdata/msg214` and `msg214b`, run at the simh
VAX; the VMS search order for `$GETMSG`, one function, `corevms`'s
`findMessage`; SET MESSAGE's file and field qualifiers; pointer files;
the milestone JSONRTL's and HFSRTL's messages as `.MSG` files linked
into the libraries, then FTNRTL's and PLIGRTL's; held to the probes by
multitest's `TestMsg214Oracle` and `TestMsg214bOracle`, and to a model
of the search by `internal/message`'s `TestMessageRandom214`;
SECURITY.md's Survey 9) was planned and done 2026-12-30, with the
author's hands-on check, which included files that govax made used at
the simh VAX; its doc is
`docs/planning/PHASE-214 - message utility.md`, its "Where things
stand" the follow-up list.
PLAN.md's candidate phases (Go commands on an image's footing, key
definitions, where a file goes on a volume, the node in device names,
a debugger round, origin marks,
CHECKSUM, foreign mounts, `$INIT_VOL`, security auditing, VMS's virtual
terminals, SHUTDOWN.COM by hand) are the next ideas.
Before it came PL/I (Phases
119–137, done 2026-12-03; Phase 119's doc has the survey, decisions, and phase list;
"PL/I" in prose, "PLI" in file names).

**Docs.** `docs/` holds what a user or a developer learning govax reads;
`docs/planning/` holds the planning record (PLAN.md, every phase doc,
DEVIATIONS-RESOLVED.md, FLAKY-TESTS.md). New phase docs go in `docs/planning/`; a doc in `docs/` names
one as `planning/PHASE-nn - topic.md`. A test that fails in a full run and passes
alone goes in `docs/planning/FLAKY-TESTS.md` (or gets the date added to its
entry), with its message, before moving on: the list of suspects to run to ground.

- `docs/USERS-GUIDE.md` — the user's manual: command line, configuration, every DCL
  command, procedures, MACRO, LINK, LIBRARY, RUN, the debugger, EDT, and terminal
  scripts in brief (chapter 14, the command lines, linking to SCRIPTING.md). Its examples were run
  on govax; when a change alters a command, a message, or an example's output, update
  it too. It was MANUAL.md until December 2026: a finished phase doc's "MANUAL.md" is
  this file (its chapter 14, FORTRAN-MANUAL.md), and PLI.md is PLI-MANUAL.md.
- `docs/SCRIPTING.md` — terminal scripts, standing alone: what they're for, the
  tutorial (its scripts `testdata/script176`), the language, the library, the
  capture, connections, probes (`govax probe`), and scripts in govax's development.
  It was USERS-GUIDE.md's chapter 14 until Phase 178 (its section n+1 is the old
  14.n). Update it as USERS-GUIDE.md.
- `docs/FORTRAN-MANUAL.md` and `docs/PLI-MANUAL.md` — the FORTRAN and PL/I user's manuals (a phase
  doc's "MANUAL.md's 14.n" is FORTRAN-MANUAL.md's section n). Update them as USERS-GUIDE.md.
  PLI-MANUAL.md's prose cites no phase numbers.
- `docs/MACRO32-MANUAL.md` — the MACRO-32 user's manual: the MACRO command, the
  language and its directives, macros and macro libraries, the system macros, the
  example programs, and LINK and LIBRARY as a MACRO programmer uses them. It was
  USERS-GUIDE.md's chapter 8 until December 2026; chapter 8 is now a summary that
  points to it, and chapters 9 and 10 keep the full LINK and LIBRARY. Update it as
  USERS-GUIDE.md (a change to LINK or LIBRARY may need both), and cite no phase
  numbers in its prose.
- `docs/FORTRAN-INTERNALS.md` and `docs/PLI-INTERNALS.md` — guided tours of each
  compiler and its run-time library, a section per phase.
- `docs/USING-TAPES.md` — tapes from a user's view: tape images, the drives,
  loading reels, labeled tapes, volume sets, stackers, SET MAGTAPE, BACKUP on
  tape, `govax tape` on the host, exchanging reels with SIMH. Update it as
  USERS-GUIDE.md, and cite no phase numbers in its prose.
- `docs/JSON-LIBRARY.md` — the guide to JSONRTL, the JSON library: the
  concepts, each routine, the conditions, calling it from FORTRAN, PL/I,
  and MACRO-32, files, limits, the samples, and the sources. Its marked
  blocks (`<!-- example NAME -->`, `<!-- output NAME -->`) are run by
  `internal/jsonrtl`'s `TestGuideExamples`. Update it as USERS-GUIDE.md,
  and cite no phase numbers in its prose.
- `docs/GOVAX-AS-A-SERVICE.md` — running a headless multiuser govax from launchd,
  systemd, or a Windows service wrapper.
- `docs/VAX-VMS-INTERNALS.md` — a standalone tutorial on how govax is a VAX and gives
  a program VMS. It never cites a phase doc; when a change alters a mechanism it
  describes, update it too.
- `docs/DEVIATIONS.md` — suspected ISA/behavior fidelity issues (see the bug-fixing
  policy below), in sections by subject; its first section, "Open items", lists what
  could be worked next (the candidate phases, missing features, known differences),
  each line a link to its entry: add a line with a new open item, and take the line
  out when the item closes. An entry with every bullet resolved moves to
  `docs/planning/DEVIATIONS-RESOLVED.md`.
- `docs/SECURITY.md` — running govax safely: the security model, the risks by
  attacker, the configuration's exposure, govax's host files, data at rest, best
  practices for a deployment; then the **surveys** (security audits) as
  appendices: Appendix A's index and method, an appendix per survey, findings
  numbered `Sn-m`. A new survey is a new appendix, not a phase doc, and its
  results are folded into the guide. Survey 1 (2026-12-15) is external threats
  to a multiuser system; Survey 2 (Appendix C, the same day) is the sizes,
  counts, and links in the binary formats and arguments Go code reads; Survey 3
  (Appendix D, 2026-12-22) is tapes in a multiuser system; Survey 4
  (Appendix E, the same day) is the vault; Survey 5 (Appendix F, 2026-12-27)
  is the host's locks; Survey 6 (Appendix G, the same day) is a review of the
  guide against the code, its nine findings found by reading and worked
  2026-12-28 (G.4's second table): seven fixed, S6-5 accepted with a start
  warning, and S6-2 (a privileged remote user reaching the host through what
  a console session runs) closed by an opt-in key and open by default: six
  routes held as they are by multitest's `TestSecurity6HostByLocalSession`,
  and `vax.multiuser.unprivileged` (`corevms/remoteprivilege.go`), which
  refuses every privileged account its remote logins, held by
  `TestSecurity6HostUnprivileged`; origin marks are PLAN.md's candidate
  phase; Survey 7 (Appendix H, 2026-12-28) is programs that damage
  their own process (Phase 209's findings, nine fixed); Survey 8
  (Appendix I, the same day) is what an image can reach of its command
  interpreter (Phase 210's review, twelve findings, six fixed, the rest
  notes or accepted); Survey 9 (Appendix J, 2026-12-30) is message
  files (Phase 214's review, ten findings, three fixed, the rest notes
  or accepted). Their open findings
  are the security follow-up list.
- `docs/DEBUG-RECORDS.md` (the DST format, from the author; check it against real
  MACRO's output), `docs/PERFORMANCE.md` (profiling with `govax --cpu-profile FILE`
  and the studies), `docs/MODE-STACKS.md`, `docs/DISK-DEVICES.md`, `docs/RMS-MACROS.md`.

## Reference material

- `reference/eVAX/` — a full, read-only copy of the C source tree (from upstream
  `tucats/evax`), the original behavioral reference. Do not edit it; if upstream
  changes, re-import. New Go comments don't cite it.
- `reference/AUDIT.md` — the C project's 32-vs-64-bit portability audit (why certain
  things in the C source look the way they do). `reference/CLAUDE.md` — the C
  project's own notes (e.g. CR-only line endings in some files).
- `~/Documents/Technical Doc/VMS/` — the manuals: the VAX architecture
  (`vax_instr_set.pdf`), the VMS manuals and OCR texts the phase docs cite (LIB$,
  System Services, DCL Dictionary, File Applications, Record Management Utilities,
  VAX FORTRAN, Fortran 90, VAX-11 PL/I), *VAX/VMS Internals and Data Structures*.
- `testdata/` — fixtures and probes. Each probe directory (named for its phase:
  `lib53`, `pg63`, `for80`, `idx88`, `prot93`, ...) has a README.md saying what it
  probes, how it was run on VMS, and which oracle test replays its `vax/` output. The
  compiler corpora are `testdata/fortran`, `testdata/fortran90`, and `testdata/pli`,
  each with a README (expected output worked by hand or by an independent model,
  never copied from a run). `testdata/disks/` holds local-only containers
  (gitignored).
- **Clean-room barrier.** govax's own system macros
  (`internal/bootdata/files/starlet.mar`) are written from DIGITAL's manuals and from
  real MACRO's *output*, never from VMS's STARLET macro library's text.
  `.claude/hooks/cleanroom.sh`, a PreToolUse hook, refuses tool calls that name that
  library, `testdata/vmslib`, `reference/vms`, or unaudited real-MACRO listings. It
  matches on text, so a command or search that merely mentions such a name is refused
  too. Use the Edit/Write tools for docs that name it, and `git commit -F` for such
  commit messages. Don't work around the hook; its test cases are in
  `.claude/hooks/cleanroom_test.sh`. The project is fully clean room: the VMS source archive
  (`~/Documents/Technical Doc/VMS/vmssrc_archive/`) is off-limits; earlier phase docs
  that cite it record history, not a method to follow. When neither a manual nor real
  VMS output settles a rule, make a reasonable choice and log it as unconfirmed in the
  phase doc. Exceptions: DIGITAL's *VAX/VMS Internals and Data Structures* is usable
  in full, cited where used (the *VMS Internals I ... Listings* course book is not);
  VSI's public *OpenVMS RTL Library (LIB$) Manual* (HTML), *RTL General Purpose
  (OTS$) Manual* (since 2026-12-09), and system services pages
  (`VSI-system-services-1.txt`, `-2.txt`) are usable like DIGITAL's manuals, what
  they add to VMS 7.3 being a probe case; a probe may call VMS's FORRTL.EXE as a black
  box to set or check FTNRTL's requirements, its code never copied or disassembled.
- `reference/vms/` — local-only (gitignored): licensed VMS 7.3 definition files that
  `internal/vmsdef`'s tables were generated from, used only with
  `internal/vmsdef/gen`. Never commit DIGITAL/HP/VSI-copyright material (see also
  `testdata/vmslib/` and `testdata/disks/`).

## Build & test

- `go build ./...`
- `go vet ./...` (and golangci-lint for style)
- `go test ./...`
- `go.mod`'s `toolchain` line is the Go release govax builds with, for its security
  fixes (SECURITY.md, S1-16); a local `go.work` needs the same line. Raise it with Go's
  patch releases, and check with `govulncheck ./...` (`golang.org/x/vuln`).
- `internal/console`'s tests run in parallel. Every top-level test starts with
  `t.Parallel()`, or, if it (or a helper it calls) changes what the whole process
  shares (`t.Chdir`, `t.Setenv`, gopackages' `settings.Set`/`Delete`,
  `withSettings`, `setSetting`, SET PROMPT/PERMANENT or SET EDITOR in a procedure), with
  `if testproc.Isolate(t) { return }`, which runs it in a child process of its own
  (`internal/testproc`). A long test is split into subtests that isolate themselves,
  its top level calling `testproc.Parallel(t)` (the corpora run in shards of 16). A
  costly result several tests read goes through `testproc.Shared`. A test may not
  rely on another having run first, nor on a directory another left it in: use
  `testdataDir`. No PL/I subtest may run over 30 seconds (`tools/testtimes`).
- Compiler tests belong in the compiler's own packages or `internal/dclcmd` where
  possible; the console suite is the slow path.
- Committed images are rebuilt by `go generate`: `./internal/ftnrtl`,
  `./internal/plirtl`, `./internal/fcalc`, `./internal/pcalc`, `./internal/dclshr`, `./internal/what`, `./internal/mountcmd`, `./internal/rtlimage`, `./internal/jsonrtl`,
  `./internal/sysdeflib` (FORSYSDEF.TLB, PLIGSYSDEF.TLB), `./internal/bootdata` (starlet.mlb, help libraries); each has a `TestCommittedImage`-style check. Raise an RTL's GSMATCH
  minor id with each new entry. An image or library names the govax build that made it
  (Phase 195, `internal/buildver`; a library as its librarian): a generator rebuilds it with the version the
  committed image names and keeps it if nothing changed, else stamps it with
  `cmd/govax/tools/buildver.txt`'s version; the tests rebuild with the image's own
  version, so `build -i` changes no image. A build package's `Build` takes the
  version; `GOVAX_RESTAMP=1 go generate ./...` stamps every image anew.
- Release builds (`tools/build`, `cmd/govax/build.sh`) are stripped (`-s -w
  -trimpath`; `-g` keeps the debug information) and compress the embedded files
  (Phase 160): after `go generate`, `go run ./internal/embedzip/gen` writes each
  package's `embed.zip` (gitignored), and the build uses `-tags govax_zip`. A
  package's `//go:embed` lives in its `embed_files.go` (`!govax_zip`, what `go
  build` and `go test` use); its `embed_zip.go` embeds the archive. A new package
  that embeds files gets both and an entry in gen's `targets`
  (`TestTargetsComplete`); its exported files are an `fs.FS`, read with
  `fs.ReadFile`.
- `internal/rms` is the only package that reads or writes a volume through the
  sibling module `github.com/tucats/ods2`. A few others import its leaf types
  only: `ondisk.Uic` and `volume.ErrDirectoryName` (`dclcmd`'s CREATE/DIRECTORY
  and BACKUP, `librtl`'s LIB$CREATE_DIR), and `vmstime` (`anl`, `hfsrtl`).
  `internal/anldisk` decodes a volume's raw blocks with `ondisk`'s layouts, the
  blocks read through a `Disk` its caller gives it (rms, or a container).
  `tools/odscheck`, the ODS-2 checker, is a module of its own that reads
  volumes with `ods2` directly. `go.mod` pins a tagged release; a local, gitignored `go.work` overrides it. When
  govax starts using new `ods2` API, tag and push `ods2`, then
  `GOWORK=off go get github.com/tucats/ods2@vX.Y.Z` and check
  `GOWORK=off go build ./...` before pushing govax.

## Architecture

Module `github.com/tucats/govax`. State lives in an instantiated struct passed
explicitly / receiver-bound — no package-level singleton mirroring the C source's
global `struct VAX vax`. Each package's `doc.go` (and its phase docs) has the detail;
this is the map.

### The machine

- `internal/registers` — registers, PSL, condition codes.
- `internal/vm` — virtual memory: translation, loads and stores, the instruction-fetch
  window, address spaces (`AddressSpace`), invalid PTE forms and the `Pager` hook, the
  frame allocator.
- `internal/cpu` — the decode/execute engine; every instruction (generated table),
  floating point on `vaxfloat`, packed decimal, traps, the trace fault, LDPCTX/SVPCTX,
  the scheduling hook, the clock, the busy-time meter CPU time is charged from (every
  `BeginRun` has its `EndRun`; a host wait inside a run is under `PauseBusy`).
  An image starts as a change to user mode on the user stack, with a new
  PSL and no frame of its starter's (`StartImage`, `exit.go`, Phase 210),
  at its driver, which RUN writes in a page of the process's own P1
  (`corevms.ImageDriverPage`, kernel-owned, the same address in every process),
  and ends by `$EXIT`, which searches inward to the command interpreter's
  supervisor-mode exit handler (`corevms/exit.go`): nothing of an image's
  end reads the image's stack. An exit that passes that handler by
  (`$EXIT` from executive or kernel mode, `$DELPRC` of the process
  itself) is the process's end (`ExitDeletesProcess`). Process 1 of a single-user govax has
  no stub: its DCL is the console, in supervisor mode on the supervisor
  stack once the microkernel has initialized, and the console takes the
  CPU back at its image's end (`Machine.restoreConsole`, `corevms`'s
  `ResumeIn`). Only a routine that the console calls on a frame of its
  own (CALL, and RUN from kernel mode: `ImageEnder`'s `ImageOnFrame`)
  ends by returning from that frame; when the frame is gone, the
  services end the image anyway (Phase 209). A routine that is called
  while process 1's image is stopped in the middle of its run (the
  debugger's CALL, SPAWN at the Ctrl/Y level) returns to the image, its
  registers kept (`machine/imagecall.go`); a new caller of
  `Machine.Call` gets that for nothing. A Go error a service returns is the process's
  failure, not the system's, outside kernel and executive mode
  (`machine/processfailure.go`): a new "can't happen" return needs no
  guard of its own, but one a program can reach should be VMS's answer.
  A service is Go inside one instruction, and nothing else runs until it
  returns: one that follows a list in a program's memory (call frames,
  a count the program can write) bounds it, or works in parts and comes
  back (`corevms`'s `Environment.Again`), and never sizes an allocation
  from it unchecked.
  XFC is govax's door from VAX code into Go (`xfc.go`); in a multiuser system
  (`ConsoleGuard`, the machine's `ConsoleClosed`) its console selectors are
  kernel-only, `XFC$CONSOLE_CMD` refused, and CHMK/CHME answer `SS$_ILLSER`
  (SECURITY.md, S1-1 to S1-5). A new selector or microkernel service must ask
  who may reach it.
- `internal/vaxfloat` — the F, D, G, H formats as exact `math/big` values rounded once;
  `PowerBySquaring`; IEEE/IBM/CRAY foreign formats. A leaf package.
- `internal/paging` — the PFN database, working set lists, the page file's block map
  (from the Internals book). A leaf package.
- `internal/sched` — VMS's scheduling rules (Internals book, chapter 10). A leaf.
- `internal/lck` — the lock manager ($ENQ/$DEQ rules, deadlock detection). A leaf.
- `internal/vmheap` — page pool and zones beneath the RTL's memory routines. A leaf.
- `internal/io` — device abstraction.

### VMS

- `internal/vmsdef` — VMS's definitions (symbols, messages, layouts, image symbol
  tables). `*_generated.go` are committed data merged by `go run
  ./internal/vmsdef/gen`; govax's own constants are `govaxdefs.go`, by hand.
  A library's messages are not a table here (Phase 214): they are its `.MSG`
  source (`JSONMSG.MSG`, `HFSMSG.MSG`, `FTNMSG.MSG`, `PLIGMSG.MSG`), which the
  Message utility compiles and the build links into the library's image.
  `imagemessages.go` reads the compiled sections out of the embedded images
  where Go code needs a text: FOR's and PLI's are among the system's messages
  (`SystemMessage`, as on VMS), and HFS's are found only by `LookupMessage`,
  the lookup of Go commands that stand linked with HFSRTL. A new or changed
  message is an edit of the `.MSG` file and `go generate`.
- `internal/lnm` — logical names: tables, access modes, search lists, translation.
- `internal/corevms` — system services and process machinery: `System` (shared) and
  `Environment` (per process), process creation and deletion, scheduling glue, waits
  and events, ASTs, conditions and traceback, mailboxes, global and file sections,
  the pager's VMS side (working sets, page file, writer), privileges and protection
  checks, device profiles and their templates (`devprofile.go`; one check,
  `deviceAccess`, `TestNoUncheckedDeviceAccess`), SET AUDIT's settings and
  security alarms (`audit.go`, `devalarm.go`, `alarm.go`), the queue
  manager, batch jobs, CPU time accounting and the null process, and
  the magtape driver (`tapedriver.go`, Phase 198: the TU81's `$QIO`
  functions over `rms.TapeUnit`) and the tape ACP's file functions
  (`tapeacp.go`, `tapeattr.go`, `tapecontrol.go`, Phase 199), and a
  volume set's wait for the operator (`tapevolume.go`, Phase 200).
  The text of a condition value is found in one place, `findMessage`
  (`imagemessages.go`, Phase 214): the message sections of the
  process's images and the files of their pointers, the process
  message file (`processmessages.go`, SET MESSAGE; passed by while an
  image installed with privileges runs), then `vmsdef.SystemMessage`.
  Whatever shows a status's text to a process asks it
  (`Environment.FindMessage`). A file that govax opens for an image
  without the program's asking (a pointer's message file) is opened
  with `Environment.OwnCredentials`, the user's access without an
  installed image's privileges, and read only up to a limit
  (`vmsimage.MaxMessageFile`, `rms.ReadRawFileUpTo`).
  The host's gate is `hostaccess.go`: `HostAllowed` and
  `HostCommandAllowed`, SYSPRV under `vax.sysprv.host` (always on in a
  multiuser system), and before it the lock of Phase 186: with
  `vax.multiuser.host` false (`System.HostLocked`) a remote job's
  process (`Job.remote`, `RemoteOrigin`: an SSH or web login and what
  it starts, batch jobs by `jobqueue.Job.Local`) is refused the host
  whatever its privileges. RMS's host context asks the same gate.
  `remoteprivilege.go` is the key `vax.multiuser.unprivileged`
  (SECURITY.md, S6-2): true refuses a remote job's login to an account
  that holds a privilege in `RemoteWithheld` or a system group's UIC
  (`RemoteRules.Refuses`, asked by the listeners' check,
  `StartInteractive`, a batch job's start, and `$CREPRC`'s LOGINOUT). A
  new way for a remote job to log in asks it too.
- `internal/librtl` — LIBRTL's LIB$/STR$/OTS$/CVT$ routines as shims (`Routines`
  table; missing entries signal NOTIMPL). `internal/mthrtl` (MTHRTL), `internal/lbrrtl`
  (LBRSHR), `internal/securertl` (SECURESHR), `internal/mountrtl` (MOUNTSHR's
  `$MOUNT` and DISMNTSHR's `$DISMOU`, Phase 193) are built the same way, and so is
  `internal/hfsrtl` (HFSRTL, govax's own host file library: `HFS$` routines over
  `hfs`, Phase 156). MTHRTL's
  functions' arithmetic is `internal/mthrtl/mthfn`, a leaf the PL/I compiler folds
  constants with.
- `internal/rtlimage` — the run-time libraries as images in SYS$SHARE (Phase
  175): LIBRTL, LIBRTL2, MTHRTL, LBRSHR, SECURESHR(P), HFSRTL, DECC$SHR,
  CMA$TIS_SHR, MOUNTSHR, DISMNTSHR, each with VMS's transfer vector and GSMATCH, built by `go
  generate` from MACRO-32 sources (`src/rtlshim.mar`'s macros) that ship in
  SYS$SOURCES with a BUILDname.COM. Most entries are a stub whose XFC
  (`XFC$RTLSHIM` 06, `XFC$RTLJSB` 07) passes a key, library<<16|offset,
  to the Go routine (`corevms/rtlkey.go`, `machine/rtlkeys.go`); a
  condition one raises is in the library (`corevms/signal.go`). A few
  routines are VAX code (`lib_callg.mar`, `dec_crtl.mar`: exit, atexit).
  LINK takes each library's description from `vmsdef/images.go`. Held to
  `testdata/rtl175` by console's `TestRTL175Oracle` and to
  `testdata/exit175` by multitest's `TestExit175Oracle`, which runs the
  probe itself at govax (Phase 178).
- `internal/rms` — RMS over real ODS-2 volumes (`ods2`) and host files: name
  processing, $PARSE/$SEARCH, sequential, relative, and indexed files, sharing and
  record locks, the mount table and the containers in the drives (`attach.go`:
  standing attachments and a mount's own, each an open host file; a
  tape drive's reel, an open `tapeimage.Tape`, `tapeattach.go`; its
  drive's state, `TapeUnit`, `tapeunit.go`, Phase 198; a labeled
  volume, `tapevolume.go`, `tapemount.go`, and its files, `tapeacp.go`,
  Phase 199; their records, `tapestream.go`, a program's RMS on them,
  `rmstape.go`, and volume sets, `tapeset.go`, Phase 200), the host/volume
  decision (`Session.Locate`), and the access checks (`access.go`;
  `TestNoUncheckedAccess`), the volume's profile asked first
  (`volaccess.go`). SET VOLUME and SET SECURITY/CLASS=VOLUME change a
  mounted volume's home block, every copy, and SECURITY.SYS through
  ods2 (`setvolume.go`, `volsecurity.go`, Phase 194); retention dates
  and erase on delete are `retention.go` and `erase.go`. Who may attach which container is decided in one place,
  `dclcmd/containers.go` (Phase 191), over `internal/containerlist`, a leaf that reads
  the root's `containers.json` and fails closed. A container goes only in its own kind
  of drive: `internal/containerkind`, a leaf, identifies a disk or a reel from the
  file's first bytes, and `Attach` refuses the other kind, or the other `"class"` the
  list gives (`checkKind`, `WrongKindError`).
- `internal/hfs` — the host file layer under RMS's host branches, EXE$OPEN,
  and HFSRTL: a host file open by records, bytes, or blocks, by-name
  operations, the one table of host openers (in RMS's mount table), and a
  host error's RMS condition. Knows nothing of the VAX (imports only
  `vmsdef` and `hostpath`). A host file's content is reached only through it
  (`corevms`'s `TestNoUncheckedHostAccess` lists the exceptions).
- `internal/hostlock` — locks on host files against other govax processes
  (flock, `LockFileEx`): `TryLock`, `TryLockShared`, `TryLockFile` on the
  caller's open file, `Wait`, and `Guard`, a change of a whole file under its
  lock; the records of who holds one, `~/.govax/holders`. A leaf. New code
  that opens a container by path takes its lock (rms's `lockContainer`).
- `internal/forksafe` — a listener whose accepted connections no child
  process can inherit (Phase 208; SECURITY.md, S1-17): on macOS, Go marks
  an accepted connection close-on-exec in a second step with no lock
  against a fork, so `forksafe.Listener` accepts under `syscall.ForkLock`.
  sshline's and webline's `Serve` wrap their listener; a test's own
  listener whose connections it expects to see closed does too. A leaf
  (`TestLeaf`).
- `internal/hostowner` — which host account owns a host file (a user id
  on macOS and Linux, unknown on Windows), for the checks of govax's host
  files: a multiuser start (`cmd/govax/hostmodes.go`: each place's mode
  and owner, and the directories above it, `%GOVAX-W-HOSTMODE`,
  `-HOSTOWNER`, `-HOSTDIR`) and a printer's queue directory (hostprint's
  `ErrQueueOwner`). A leaf (`TestLeaf`). A new host file or directory
  that a configuration key places goes in `multiuserHostFiles` or
  `multiuserHostTrees` (SECURITY.md, S6-6).
- `internal/hostdiag` — the reports of a refused lock and the host log
  (Phase 207). A user's message never names a host process, a profile, or a
  path they didn't type; that goes to `System.ReportHostLock`.
- `internal/hostpath` — a host path as a person writes one: a leading
  `~` a home directory by each host's rules (`~name` on macOS and Linux,
  `~\` on Windows), a relative path from a given directory (`From`),
  and govax's command line (`ExpandArgs`, an option's value after `=`
  too). The one place: hfs's entry points (`Context.use`), rms's `Side`,
  `MountTable.Attach`, and `InitializeContainerWith`, `hfs.FromRoot` for
  configuration keys, termscript's `hostFrom`, RUN's `findImage`, and
  cmd/govax's main. A leaf (`TestLeaf`).
- `internal/tapeimage` — simh's `.tap` tape images (Phase 197,
  `docs/planning/TAPE-FORMAT.md`): a `Tape` over a file, its position a
  byte offset, the attach scan's end of data (`Open`, `Walk`), reads and
  spaces both ways, writes of records, tape marks, and end-of-medium
  markers, capacity and EOT. A leaf (`TestLeaf`), fuzzed.
- `internal/tapehost` — a labeled tape on the host (Phase 203): a reel
  mounted in a drive of its own mount table, its files listed, copied
  off, or a new one built, through rms's DIRECTORY and COPY; `govax
  tape files`, `extract`, `build`, and `add` (`cmd/govax/tapehost.go`).
- `internal/vault` — the vault's directory on the host (Phase 204): a
  user's reels (`.TAP`) and disks (`.DSK`) by label, the name rules
  (fuzzed, every path inside the user's subdirectory), listing,
  counting against `vax.vault.limit`, and a reel's first file by its
  HDR1. A leaf. corevms's `vault.go` is the operator (its looks among
  the system's events and timers, its replies as `_NODE$VAULT:`),
  `vaultneed.go` what a request needs; dclcmd's `vault.go` loads and
  creates reels (the console's `VaultLoader`), `vaultcmd.go` is the
  VAULT command.
- `internal/ansilabel` — ANSI tape labels (Phase 199): VOL1, VMS's
  VOL2, HDR1 to HDR4 and their EOF and EOV trailers, each parsed from
  and formatted to 80 bytes as VMS 7.1 writes them (`testdata/tp197`,
  `ans199`, `ans199b`). A leaf, fuzzed.
- `internal/hostprint` — the host side of the line printers LPA0: to LPA7:
  (Phase 161): the `vax.printer.lpaN.*` keys and their `vax.printer.default.*`
  fallbacks, the queue directory and its host files' names, the print
  command with `%FILE%` quoted for the shell, and the `Runner` (`Recorder` in
  tests, so no test prints). A leaf.
- `internal/symbiont` — the print symbiont (Phase 161): a print job's
  files laid out on its form, with flag, burst, and trailer pages, as the
  bytes VMS's symbiont and line printer driver sent, then as host text.
  Knows nothing of RMS or the queue manager; `corevms/printjobs.go`
  drives it.
- `internal/isam` — RMS's indexed file structure (Prolog 3). `internal/fdl` — FDL.
- `internal/security` — protection, ACLs, privileges' rules. `internal/uaf` — the
  authorization file. `internal/authorize` — AUTHORIZE. `internal/sysman` — SYSMAN
  and DISKQUOTA, the disk quota utilities, run in place of their images as
  AUTHORIZE is (Phase 164). `internal/jobqueue` — the
  queue database.
- `internal/backup` — BACKUP save sets (on tape, Phase 201: the writer's
  `VolumeOutput` ends a volume at EOT; `ReadVolumes` reads a set across
  reels). `internal/diff` — DIFFERENCES' engine.
  `internal/sumslp` — SUMSLP's engine. `internal/anl` — ANALYZE/OBJECT, /IMAGE,
  /RMS_FILE reports. `internal/anldisk` — ANALYZE/DISK_STRUCTURE's checks and repairs, a
  volume's stages as findings with VMS's ANALDISK messages (Phase 163);
  `anldisk/damage` makes a volume's problems for its tests and probes.
  The Phase 163 probe's five volumes are kept as VMS judged them
  (`testdata/ana163/volumes`, the tests' `judgedVolume`): its log names
  blocks, and a volume built today may be laid out otherwise.
- `internal/sysvol` — the system volume's contents and manifest.
  `internal/sysdeflib` — the committed FORSYSDEF.TLB and PLIGSYSDEF.TLB it
  carries, written by the sysdef packages' `mkforsysdef` and `mkpligsysdef`.

### Front ends and DCL

- `internal/console` — the front end: routes each line to DCL, the debugger, or the
  interactive assembler; most end-to-end and oracle tests live here.
- `internal/machine` — the machine as the operator sees it: memory layout
  (INITIALIZE/MEMORY, "VMINIT"), image loading and activation, RUN, shims, the
  console's symbols and expressions; the engine's `cpu.SystemServices`.
- `internal/dclshell` — DCL: each process's `Shell`, command procedures, symbols and
  substitution, expressions, lexical functions, flow control, file I/O, SPAWN and
  subprocess CLIs, Ctrl/Y, batch mode. A process's CLI is reached from a stub in
  S0 that runs in supervisor mode on the supervisor stack (`subcli.go`, Phase
  210); its shim refuses any other mode (`fromStub`), and a new way from an
  image into DCL must ask who entered. An image enters it by a CHMS, to the
  stub's change mode handler (LIB$PAUSE's way, `dclpause.go`): the handler's
  Go reads nothing that the image supplied but the trap's code, which the CPU
  wrote and which is only compared with constants (`unrequested`, VMS's
  answers by code), and a new request marks itself from Go as LIB$PAUSE's
  does (`pauseRequested`).
- `internal/dclcmd` — the utility commands (DIRECTORY, COPY, MOUNT, MACRO, LINK,
  LIBRARY, FORTRAN, PLI, BACKUP, ...), each a method of `Context`; knows nothing of the
  console, DCL, or the machine.
- `internal/sshline` — the SSH listener (Phase 147): connections as terminal
  lines; the only importer of `golang.org/x/crypto/ssh` (`TestOnlyImporter`).
  `mix184_test.go`'s `TestMix184` is Phase 184's multiuser mix: the
  console, SSH, and two browsers on one system, sharing one Checker.
- `internal/breakin` — break-in detection and evasion (Phase 147's, moved in
  Phase 180): the database of failures by source, and the `Checker` that
  both listeners share (evasion, one Argon2id check at a time, the delay,
  events and alarms), made once by cmd/govax (`newChecker`). A leaf.
- `internal/logindialog` — VMS's login dialog at a terminal (Phase 180): a
  state machine over keys in, bytes out, and a clock (`Dialog`: `Key`,
  `Tick`, `Verdict`, `Deadline`), the username edited as on a hardcopy
  terminal (`hardcopy.go`); its caller checks each try. A leaf; its tests
  are the probes' cases (`testdata/web180`, `web180b`).
- `internal/consoledialog` — the multiuser console's login dialog (Phase
  185): logindialog run on the console's line between its sessions
  (`Dialog`: `Run`, `Released`, `Write` for the idle console, `Reading`),
  over a `Line` (cmd/govax's `hostKeyLine`, corevms's
  `DrivenVirtualLine`). A console that returns (`System.ConsoleReturns`)
  gives its line back at LOGOUT or a STOP; logins are checked by the
  console's rules (`breakin.Checker.CheckConsole`,
  `corevms.CheckConsoleLogin`: open accounts, SYSTEM past DISUSER and
  evasion) and posted (`PostConsoleLogin`). With
  `vax.console.logout.shutdown` true the console is Phase 184's. Held to
  `testdata/opa185` by multitest's `TestOPA185Oracle`.
- `internal/websocket` — RFC 6455, govax's own (Phase 179): the server's
  handshake (`CheckUpgrade`, `Upgrade`), the client's (`Dial`), and `Conn`'s
  messages, pings, and closes. A leaf; no `net/http`.
- `internal/webline` — the web listener (Phase 179, `--multiuser --web`): the HTTP
  server, the page's files (`static/`, embedded), the origin and Host checks,
  the pending limits, HTTPS (`certificate.go`, Phase 180), and each
  WebSocket as a terminal line on TTW (a `KeyLine`; the units numbered from
  0, from the one pool `maxusers` limits). `dialog.go` runs logindialog at
  each line, each try through `Config.Checker` (Phase 180). The only
  importer of `net/http` and `crypto/tls` (`TestOnlyImporter`).
  `system_test.go` logs in to a whole system; `oracle_test.go` replays the
  probes' records (`TestWeb180Oracle`, `TestWeb180bOracle`,
  `TestConn177Oracle`; `oracle_browser_test.go` the same in a browser);
  `problem.go`'s `Problem`s are the refusals that mean the
  configuration needs fixing, told to `Config.Problem` (cmd/govax's
  `--verbose`, `webreport.go`, through corevms's `PostOperatorReport`);
  `security_test.go`, `pagefiles_test.go`, and `unprivileged_test.go` are
  the security reviews' (Phases 180 and 184).
  `static/vt100/` is the page's VT100 (Phase 181): plain JavaScript
  modules, no npm, no build step, DOM-free (`parser.js`, `terminal.js`,
  `screen.js`, `charsets.js`, `reports.js`, `keys.js`, `picture.js`),
  the files ASCII (`TestVT100CoreASCII`). Its node tests are
  `jstest/*.test.js` (`jstest/README.md`), run by `TestVT100Core` where
  node 22 or later is (`GOVAX_NODE` or `PATH`; skipped otherwise).
  `vt100_cross_test.go`'s `TestVT100CrossCheck` holds it to vtscreen
  step by step (picture, `State`, replies) over every capture and
  ttprobe log in testdata, `testdata/vt181`'s streams, and random ones,
  through `jstest/crosscheck.js`; `TestVT100CrossCheckKeys` compares
  the key encoders. A sequence added to one model is added to both.
  The page itself (Phases 182 and 183) is `static/index.html`,
  `main.js` (the core, the screen's area fitted and followed, keys and
  text in, reconnecting, and the test hook `window.govaxTerminal`:
  `picture`, `state`, `size`, `connection`, `received`, `sent`,
  `drawn`, `settings`, `bell`, `keypad`, `pasting`, ...), `render.js`
  (a div per line, a span per rendition's run, a line rebuilt when its
  key changes), `keyboard.js` (a key event to a key's name: the same
  table as browsertest's `keys.go`), `keypad.js` (the on-screen keypad,
  EDT's names under DECKPAM), `paste.js`, `status.js` (the status bar
  and settings panel), `settings.js` (localStorage), `bell.js`,
  `bytelog.js`, `connection.js`, `terminal.css`; no script or style in
  the page (the CSP). The page's modules that touch no page have node
  tests in `jstest` too. `browser_test.go` drives it in a real browser
  (`internal/browsertest`): before a fake host (`TestBrowserPage`,
  `TestBrowserKeys`, every key's bytes held to vtscreen's,
  `TestBrowserRendering`, `TestBrowserFrame`, `TestBrowserKeyboard`,
  `TestBrowserKeypad`, `TestBrowserSize`, `TestBrowserPasteCopy`,
  `TestBrowserReconnect`) and a whole system (`TestBrowserLogin`),
  skipped without the browser.
- `internal/edt` — EDT, the editor EDIT/EDT runs (Phases 166–172):
  plain Go, knowing nothing of the machine, DCL, or RMS; it reads and
  writes through a `Terminal` and a `FileSystem` its caller gives it
  (`dclcmd/edt.go`, `dclcmd/edtfiles.go` over `rms/edtfile.go`). At a
  driven terminal the Terminal is a `KeyReader` too: one key at a time,
  unechoed (corevms's `ReadTerminalKey`, ttline's `Params.Key`, Phase 169),
  and a `RawWriter`, the screen written unformatted (`IO$M_NOFORMAT`,
  `CommandIO.WriteTerminalRaw`, corevms's `WriteOutputRaw`).
  `internal/edt/buffer` is its buffer model (buffers, lines, EDT's line
  numbers). Held to `testdata/edt166`, `testdata/edt167`, and
  `testdata/edt168` by multitest's `TestEDT166Oracle`,
  `TestEDT167Oracle`, and `TestEDT168Oracle`; `internal/edt`'s
  `TestProbeSessions` replays edt168's captures through `Run` byte for
  byte. The screen (`screen.go`, `screenmode.go`) is held to
  `testdata/edt169`'s pictures by `TestEDT169Oracle`, and keypad mode
  (`keys.go`, `keypad.go`, `keypadmode.go`, `prompts.go`, `defk.go`,
  `keypadhelp.go`) to `testdata/edt170`'s by `TestEDT170Oracle`.
  Startup files (`startup.go`), macros (`macro.go`), the journal
  (`journal.go`, `rms.EDTJournal` in `rms/edtfile.go`), `/RECOVER`
  (`recover.go`), and HELP (`help.go` over `SYS$HELP:EDTHELP.HLB`, its
  sources `internal/bootdata/files/edthelp`) are held to
  `testdata/edt171` by `TestEDT171Oracle`, HELP by its layout, since the
  text is govax's own. The milestone (`testdata/edt172`) is multitest's
  `TestEDT172Milestone` (a FORTRAN source edited in keypad and line
  mode, the files typed afterwards checked, and held to VMS's capture),
  `TestEDT172Sizes` (the same keys at 132 × 50 and 100 × 30),
  `TestEDT172Recover` (a hang-up and `/RECOVER`), `TestEDT172Probe` and
  `TestEDT172FormFeeds` (the last probes), and sshline's
  `TestSSHTwoEditors`; each oracle's
  list of differing cases is checked for stale entries.
- `internal/hostpty` — a host program on a host pseudo-terminal (macOS, Linux; Phase
  147): EDIT's editor for an SSH session, which sshline's line relays. A leaf.
- `internal/ttline` — the terminal driver's line editing, a leaf: keys in, the edited
  line and its echo out (insert and overstrike, recall, escape sequences, wrap), and
  read-verify fields (`verify.go`, TRM$K_EM_RDVERIFY). The driver's item-list reads
  (`IO$M_EXTEND`) are corevms's `ttitemlist.go`; RMS's terminal `$GET` reads
  through `corevms.ReadTerminalRecord` (`rms/terminal.go`, RAB$V_ETO `rms/eto.go`).
- `internal/dcl` — the grammar engine over `console.dcl` and `debug.dcl`
  (`internal/bootdata/files`). `internal/help` — HELP's libraries and sessions.
- `internal/debugger` — the VMS-style debugger (`debug.dcl`), reaching the machine
  through `machine/export.go`; its output held to VMS's logs by
  `TestDebuggerSessionOracle`.
- `internal/bootdata` — built-in files: grammars, STARTUP.COM, starlet macros, help
  sources.
- `internal/embedzip` — the embedded files compressed in a release build: an
  archive from an `fs.FS` and back, a leaf; `gen` writes the packages' archives.
- `cmd/govax` — the CLI: options, subcommands (`console`, `run`, `macro`, `message`, `fortran`,
  `pli`, `link`, `library`, `analyze`), the terminal and control keys, prompt history.

### Tools for VAX programs

- `internal/asm` — the assembler: the console's ASM and MACRO-32 (psects, macros,
  listings, objects with traceback and debug records).
- `internal/message` — the Message utility (Phase 214): a message source
  file compiled into an object module, with VMS's listing and
  diagnostics; plain Go, knowing nothing of the machine.
  `internal/message/section`, a leaf, is the message section, the
  pointer, and the vector as bytes (`docs/planning/MESSAGE-FORMAT.md`):
  `Parse`, `Read`, and `Reader`, which parses each section of a file
  once and refuses a vector whose sections would hold more than the
  file does. Both are fuzzed. `dclcmd/message.go` is the command.
  `TestMessageRandom214` (`GOVAX_MSG_SEED`, `GOVAX_MSG_RANDOM`) links
  random sources into a main image, a shareable image, a pointer's
  file, and the process message file, and holds `$GETMSG` to a model.
- `internal/obj` — the VAX object language. `internal/link` — LINK (images,
  shareable images, options, maps, debug tables). `internal/lbr` — libraries.
- `internal/vmsimage` — image headers. `internal/dbgsym` — an image's debug symbols.
  `internal/disasm` — the disassembler. `internal/symtab` — symbol tables.

### Compilers and their run-time libraries

- `internal/fortran` — the FORTRAN compiler, a package per pass (`source`, `lex`,
  `parse`/`ast`, `sema`, `ir`, `opt`, `codegen`, plus `format`, `listing`,
  `dbgtable`, `sysdef`); MACRO-32 out. `opt` is `/OPTIMIZE` (the default):
  `opt.Optimize` expands a file's small procedures' calls in line
  (`inline.go`, all the file's routines together), then runs `opt.Passes` on
  each routine; a pass added to the list is held by `TestPassesOnCorpus` and
  by programs compiled both ways (the corpora, `TestFortranOptimizerRandom`).
  `internal/ftnrtl` — FTNRTL.EXE in MACRO-32.
- `internal/pli` — the PL/I compiler, a package per pass (`source`, `prep`, `lex`,
  `parse`/`ast`, `sema`, `ir`, `opt`, `codegen`, `diag`); plain Go, knowing nothing of the
  machine. `opt` is `/OPTIMIZE` (the default), its passes over the IR and `macgen`'s. `strfn`, a leaf, is the string built-ins' one definition, which the
  preprocessor and sema's folding share. `internal/plirtl` — PLIGRTL.EXE in MACRO-32, entries `PLIG$`.
- `internal/macgen` — the MACRO writer and instruction passes both compilers share.
  `internal/flow` — the control flow graph, dominators, and natural loops both
  optimizers share, generic over a compiler's block type. A leaf.
  `internal/rtlbuild` — the reproducible RTL build. `internal/buildver` — govax's
  version in its tools' names (`LinkerID`, `Tool`, `Librarian`, shared with
  dclcmd's commands and LBRSHR) and the generators' stamping rule for images and
  libraries (`Generate`, `Committed`, `Of`; Phase 195).
  `internal/builtinimage` — the
  images built into govax (FTNRTL, PLIGRTL, DCLSHR), found last by RUN and LINK.
- `internal/fcalc` — FCALC.EXE, the Fortran 90 milestone program, shipped.
  `internal/pcalc` — PCALC.EXE, the PL/I milestone program (fcalc in PL/I), shipped.
- `internal/dclshr` — SYS$SYSTEM:TYPE.EXE, the TYPE command in PL/I, and
  SYS$SHARE:DCLSHR.EXE, its file list and selection routines (`DCL$FILE_LIST`,
  `DCL$NEXT_FILE`, ...), sources in `src/`, built by `build/`. CONSOLE.DCL's TYPE
  names the image, which types host files through HFSRTL; `dclcmd`'s TYPE is the
  fallback when it's missing (a grammar qualifier's `/handler`,
  `dcl.Result.NeedsHandler`, stays for a qualifier only Go can carry out).
  `GOVAX_TYPE_IMAGE=1 go test ./internal/console` runs the console's oracles
  against TYPE.EXE (`console.InstallTypeImage`).
- `internal/mountcmd` — SYS$SYSTEM:VMOUNT.EXE and DISMOUNT.EXE, the MOUNT
  and DISMOUNT commands as PL/I programs over `$MOUNT` and `$DISMOU`
  (Phase 193), sources in `src/`, built by `mkmount` (`go generate`),
  shipped on the system volume; CONSOLE.DCL's verbs name them. `dclcmd`'s
  MOUNT and DISMOUNT are the fallback where no image runs (process 1 of a
  multiuser system); both paths share `dclcmd`'s mount engine
  (`MountVolume`, `DismountVolume`), which the services reach through
  `corevms.VolumeServices`.
- `internal/jsonrtl` — SYS$SHARE:JSONRTL.EXE, the JSON library (Phase 213):
  twelve `JSON$` routines in MACRO-32 with no Go behind them (`src/`:
  the transfer vector, the parser, strings and numbers, the queries,
  `JSON$PARSE_FILE`), built by `mkjsonrtl` (`go generate`) through
  `rtlbuild`, a row of `builtinimage.Images`, so LINK finds it with no
  options file. Its names are `vmsdef`'s (`jsondefs.go`,
  `jsonmessages.go`), from which come `$JSONDEF` in the system macro
  library, FORSYSDEF, and PLIGSYSDEF (`fortran/sysdef`, `pli/sysdef`'s
  `json.go`). The sources ship in `SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]`
  with BUILDJSONRTL.COM, README.TXT, and `examples/`: JSONDEMO in
  MACRO-32, Fortran, and PL/I, which print one report. The tests hold
  it to a model over Go's `encoding/json` (`dump_test.go`; the corpus
  `testdata/json213`; `TestJSONRandom213`, `GOVAX_JSON_SEED`,
  `GOVAX_JSON_RANDOM`) and to lines worked by hand; `TestGuideExamples`
  runs every program of `docs/JSON-LIBRARY.md` from the guide's own
  text, so a changed example there is a changed test.
- `internal/what` — WHAT.EXE, a PL/I utility showing what each user runs
  ($GETJPIW over every process; Phase 159), with its CLD, help, and build
  procedure, sources in `src/`, built by `build/`; linked /NOTRACEBACK, to be
  installed /PRIVILEGED=WORLD. Uses only what VMS 7.1 has, so the program runs there,
  built there from its MACRO (govax's LINK gives the image govax's CLI$ routines).

### Testing support

- `internal/testproc` — tests in child processes (`Isolate`, `Parallel`, `Shared`).
- `internal/console/consoletest` — helpers for packages that drive a console;
  `System` is a whole govax with its system volume, for tests outside the
  console package (`NewSystem`, `Run`, `Quietly`, `WriteText`, `WriteFile`).
- `internal/multitest` — several users logged in at once, each at a driven virtual
  terminal, with scripts typed when the terminal reads (Phase 144).
  Its `RunScript`, `Drive`, and `CompareCapture` run terminal scripts (Phase 165);
  `GOVAX_LIVE_CAPTURE=FILE` writes each script's capture as it goes, to
  watch a long probe oracle or find where one stalls.
  `Options.ConsoleLogout` lets the console's LOGOUT shut a system down
  (`vax.console.logout.shutdown`), for the tests of that LOGOUT.
  `Options.ConsoleDialog` gives the console its login dialog, no one
  logged in at the start (Phase 185): `System.Console` types at it
  (`Type`, `Text`, `RunUntil`, `Drive`, `RunScript`), and
  `System.Checker` is the break-in Checker it and `StartWeb` share.
  `web.go`'s `StartWeb` and `RunInBackground` put a whole system behind a
  web listener for a browser (Phase 184): `browserscript_test.go` and
  `oraclerun_test.go` run scripts, the EDT oracles, and the script corpus
  through the browser (`TestBrowser...`, skipped without one), and
  `fit184browser_test.go` replays `testdata/fit184` at a web terminal.
- `internal/vtscreen` — a VT100's screen as the host's bytes leave it (DEC's VT100
  User Guide), its picture and `State` (what the picture leaves out), and the key
  encoder (a key name to a VT100's codes in the present modes). A leaf. The web
  terminal's JavaScript core is held to it (webline's `TestVT100CrossCheck`).
- `internal/termscript` — terminal scripts (Phase 165): the key notation, the
  capture's tagged lines (`DecodeCapture` gives back the bytes), the grammar (a
  statement table), and the engine (`Session` over a `Terminal`;
  `corevms.ScriptTerminal` is a govax line's, whose WAIT INPUT is a read armed,
  output drained, and the system idle; `HostTerminal` is a host program's on a
  pseudo-terminal, for `govax script --command`); `SET KEYNAMES EDT` lets KEY
  name EDT's keypad functions (`edtkeys.go`, Phase 170). Phase 176's language
  is loaded (`expand.go`: INCLUDE, PROCEDURE, FOR, REPEAT, IF into a flat list
  of labelled statements; `lint.go`) and run (`cases.go`, `flow.go`: cases,
  SETUP, RECOVER, WAIT … ELSE, WAIT FIRST, WATCH, SYNC). Imports only vtscreen
  and hostpty (and embedzip, for the built-in script library, `library/*.inc`,
  Phase 176). `govax --script` (`cmd/govax/script.go`), `govax script`
  (`hostscript.go`, `scriptcheck.go`), and multitest drive it. `docs/SCRIPTING.md`
  is its manual, its tutorial's scripts `testdata/script176`
  (`TestScriptTutorial`); `testdata/scripts` is the corpus of scripts as tests
  (`TestScriptCorpus`); examples in `testdata/script165`. Connections
  (`connection.go`, Phase 177): a `NAME.connection` file loaded with the
  script (`LoadOptions.Connection`), its CONNECT and DISCONNECT run
  around it; the built-in ones are `library/*.connection`, and
  `cmd/govax/connection.go` finds one (`--connection`,
  `vax.script.connection`, the root's `connections/`, the library).
  LOGIN and LOGOUT (`login.go`) expand into calls of the login dialogs,
  `library/vms.inc`'s LOGIN_DIALOG and LOGOUT_DIALOG, whose TYPE PASSWORD
  types from `Options.Passwords`; REQUIRES and CLEANUP are `ends.go`
  (`RequirementError`, govax's `SCRIPTREQ`; `SCRIPTPWD` when the operator
  gives no password). Probes (Phase 178): `probe.go` loads a
  `NAME.probe` (its SCRIPTs, SENDs, FETCHes, CAPTURE, ACCOUNT) with its
  scripts and connection, the probe's own steps four lists from
  `library/probe.inc` (mount, in, out, dismount); `proberun.go` runs
  one or several in a session (`ProbeRun`); `receive.go` is RECEIVE
  FILE, a typed exchange's fetch; `reelload.go` is ATTACH REEL and
  DETACH REEL (Phase 198), a tape drive loaded out of band by a
  `ReelLoader` terminal (corevms's `ScriptTerminal`, through a host
  task, `corevms/hosttask.go`, and console's `hostReels`), which the
  govax connection's TAPE_LOAD uses. `record.go`'s `ReadRecord` gives a
  capture or a ttprobe `.raw` log as its cases, which the oracles
  compare, each case's output from `Record.Settled` (what a case that
  left keys typed ahead owes, counted with it wherever it fell); `ttconvert.go` (`tools/ttconvert`) turns a ttprobe script
  into the language. `govax probe` is `cmd/govax/probe.go` and
  `proberun.go`; multitest's `RunProbe` runs a probe at govax for an
  oracle (`TestExit175Oracle`, `testdata/exit175`, the model).
- `internal/exchange` — a probe run's container exchange (Phase 178): an
  ODS-2 volume in a host file, each probe's files in `[NAME]`, built
  before the run (`Build`) and emptied after it (`Collect`) through
  `rms`.
- `internal/credential` — the passwords a script's run logs in with (Phase 177,
  Decision 5): a `Store` sealing each with AES-GCM under a random key made
  when the run starts, `Use` opening one into a buffer cleared afterwards,
  and `Ask`, the operator asked with echo off, refusing a run with no one
  at a terminal (`NoTerminalError`). Nothing carries a password but the
  terminal. A leaf (`TestLeaf`).
- `internal/browsertest` — a real browser at the web terminal (Phase 182):
  `Browser` (`Open`, `Key` by termscript's key names, `Type`, `Paste`,
  `Resize`, `Evaluate`, `Screenshot`, `Errors`, `Close`); headless Chrome
  over CDP (`cdp.go`, over `internal/websocket`'s client; `chrome.go`:
  `GOVAX_CHROME` or the usual paths, a scratch profile) and Safari over
  W3C WebDriver (`safari.go`, `GOVAX_BROWSER=safari`, Safari quit
  before the run and its window left uncovered; one session at a
  time). `ForTest` skips without the browser (`GOVAX_BROWSER=none` skips
  every browser test). A test harness: no package of govax imports it
  (`TestNotInGovax`), so it may import `net/http` (webline's
  `TestOnlyImporter` allows it). `tools/look` (`go run ./tools/look
  [SCRIPT]`) runs a session at a fresh govax in the browser and leaves
  numbered screenshots and screen pictures in a directory: read the PNGs
  to see the page as a person does (tools/README.md; doc.go).
  `terminal.go`'s `Terminal` is a termscript Terminal at the page (Phase
  184): keys as key events (`keySteps`, by the page's modes), output what
  the page received, a `SelfAnswerer`; given a `Host` (multitest's `Web`)
  it knows when govax reads. Scripts reach it by the library's
  `web-govax` connection (TRANSPORT BROWSER); `tools/look -script FILE`
  runs one. Settings come from `tucats/gopackages`' `app-cli/settings`
(`vax.hardware.clock`, `vax.quantum`, `vax.default.volume.*`, `vax.sysgen.*`,
`vax.library`, ...). Every key read must be in `cmd/govax/audit.go`'s
`configKeys`, with its kind (and a validator where the reader parses the
value), and documented under `HELP CONFIGURATION KEYS`
(`internal/bootdata/files/help/configuration.hlp`; `TestConfigKeysHaveHelp`).
Each profile is a system of its own (Phase 173): its host files (the
system container, SYSUAF, the queue file, the host key, the histories)
are in its root, `vax.root` or `~/.govax/PROFILE_root`
(`cmd/govax/root.go`), and a relative path a key gives is from the root
(`hfs.FromRoot`; the machine carries `HostRoot` and `Profile`).
`cmd/govax`'s TestMain gives its tests a temporary root
(`rootOverride`). For an ad-hoc run, a fresh `--profile` (or `HOME` a
scratch directory) is a whole separate system; never the author's
default profile.

## Bug-fixing policy while porting

The C source's fidelity to the VAX ISA/hardware definition is good but not perfect.
When you hit a bug or suspicious behavior while converting a piece of C to Go:

- **Clear, obvious logic errors not tied to ISA semantics** (off-by-one, copy-paste
  mistakes, dead code, a condition that plainly contradicts its own comment) — just fix
  them in the Go code as you go. No need to ask or log these.
- **Suspected ISA/hardware-definition fidelity issues** — cases where the emulated
  behavior doesn't match the VAX spec, or doesn't match what the C code's own comments
  claim it does — default to **documenting and deferring**: record the finding in
  `docs/DEVIATIONS.md`, and have the Go port replicate the C source's current
  (possibly imperfect) behavior for now, to be revisited in a future debugging round
  (see Phase 12). Only fix immediately if the correct fix is clear-cut and fits
  naturally within the current change's scope.
- **When it's not obvious which of the above applies**, ask the user rather than
  deciding unilaterally — this is a judgment call by design.

This mirrors how `reference/eVAX/AUDIT.md` was produced on the C side: findings get
catalogued with enough detail to act on later, not silently patched over or ignored.
