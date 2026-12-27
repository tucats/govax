// Package dclcmd implements the utility commands of DCL, such as DIRECTORY,
// COPY, MOUNT, BACKUP, PRINT, MACRO, LINK, FORTRAN, and SHOW SYSTEM.
//
// DCL is the command language of VMS. On a real VMS system, DCL parses a
// command and then usually runs a program that does the work. In govax most of
// those programs are Go functions, and this package has them. A user sees no
// difference. The messages, the output, and the final status are those of VMS
// 7.1.
//
// The commands of the DCL language itself, such as IF, GOTO, SPAWN, and symbol
// assignment, are in internal/dclshell.
//
// # From the command line to a method
//
// Every command is a method of [Context]. A command line reaches it like this:
//
//	$ PURGE/KEEP=2 *.TXT
//	    dclshell     expands symbols, and passes the line to the grammar
//	    dcl          parses it by console.dcl into a dcl.Result
//	    console      dispatch.go: the handler bound to PURGE reads the
//	                 qualifiers from the Result
//	    dclcmd       Context.PurgeSelected does the work
//	    rms          finds and deletes the files
//
// The methods take ordinary Go arguments, not a dcl.Result. The handlers in
// internal/console translate between the two.
//
// This package knows nothing of the console, the interpreter, or the CPU, and
// it must not import them. What a command needs from them is in its Context.
//
// # Context
//
// A [Context] describes the environment of one command. The console builds a
// new one for each command (Console.cmd in internal/console/cmdcontext.go).
// The $MOUNT and $DISMOU system services build one too, with Service set, so
// that a program and a command share the code that mounts a volume
// (internal/console/volumeservices.go).
//
// The fields are of two kinds:
//
//   - The state that the command works on: the output, the RMS session with
//     the default directory (ContainerSession), the logical names, the process
//     (RTL), and the mounted volumes and devices of the system.
//   - Functions by which the command asks DCL for something: to read a reply
//     at the terminal, to set $STATUS, to wait, or to run a host program.
//
// A function field can be nil, which means that the service is not available.
// Many tests, and commands in a procedure, have no terminal to ask. Check a
// field for nil before calling it. RTL is nil until the machine is
// initialized.
//
// # Terms
//
//   - A volume is a disk or tape with a file structure. ODS-2 is the structure
//     of VMS disks. Mounting a volume makes its files available.
//   - A container is a host file that holds the contents of a disk or tape. It
//     is attached to a drive, such as DUA1: or MUA0:, before it is mounted.
//   - RMS, in internal/rms, is the file system interface of VMS. All access to
//     files goes through it.
//   - A file specification can name a file on a volume or a file on the host.
//     Session.Locate in internal/rms decides which.
//   - OPCOM is the part of VMS that sends requests to the operator, for
//     example to load a tape.
//
// # Map of the files
//
// A test file has the name of the file that it tests, or of the VMS probe that
// it repeats. The groups are these:
//
// Shared parts:
//
//   - context.go, and status.go for common status values
//   - selection.go: the qualifiers that select files (/SINCE, /EXCLUDE,
//     /BY_OWNER, ...), and [Condition], which makes an error from a VMS
//     condition value
//   - confirm.go: the question of /CONFIRM
//   - filenames.go, uic.go, units.go: default file names, user identification
//     codes, and free device units
//   - page.go: output one screen at a time
//   - hostprogram.go: programs that run on the host, such as an editor
//
// Files:
//
//   - directory.go, type.go, copy.go, append.go, delete.go, purge.go,
//     rename.go, search.go, create.go (directories), createfile.go, default.go
//   - differences.go and sumslp.go, over internal/diff and internal/sumslp
//   - dump.go and dumpheader.go
//   - convert.go and createfdl.go, over internal/fdl
//   - setdir.go, setfileattr.go, setfileentry.go: SET DIRECTORY and SET FILE
//   - edt.go and edtfiles.go: EDIT/EDT, over internal/edt
//   - edit.go: EDIT with an editor of the host
//
// Volumes and containers:
//
//   - containers.go: the rules for who can attach which container
//   - mount.go: MOUNT and DISMOUNT
//   - mountkind.go: private, group, and system mounts
//   - foreigndisk.go: disks mounted without their file structure
//   - assist.go: a mount that waits for the operator to load a volume
//   - initdevice.go, initdisk.go, init_container.go: INITIALIZE
//   - setvolume.go, volumesecurity.go, volumealarm.go, showquota.go
//   - analyzedisk.go: ANALYZE/DISK_STRUCTURE, over internal/anldisk
//   - ramdisk.go: disks in memory
//   - sysvolume.go, sysstamp.go, sysnames.go, defvolume.go: the system volume,
//     its updates, and the volume that a profile mounts by default
//
// Tapes and the vault:
//
//   - tapeinit.go, tapemount.go (foreign), tapelabeled.go (ANSI labels),
//     tapedevice.go, setmagtape.go
//   - tapevolume.go: waiting for the next reel of a volume set
//   - reelstep.go: a drive that loads the next reel by itself
//   - vault.go, vaultcmd.go, vaultconfig.go: the vault, a host directory with
//     the reels and disks of each user, from which an automatic operator loads
//     drives
//
// BACKUP, over the save set format in internal/backup:
//
//   - backup.go: the command and the choice of an operation
//   - backupset.go, backuplist.go, backupsave.go, backuprestore.go,
//     backupcompare.go, backupcopy.go, backupverify.go: the operations
//   - backupselect.go, backupdelete.go, backupjournal.go: qualifiers
//   - backupimage.go, backupimagerestore.go: a whole volume (/IMAGE)
//   - backupincremental.go, backupincrestore.go: only the files that changed
//     (/SINCE=BACKUP, /INCREMENTAL)
//   - backupphysical.go: raw blocks (/PHYSICAL)
//   - backuptape.go, backupvolumes.go: save sets on tape, and across reels
//
// Devices and logical names:
//
//   - device.go: DEFINE/DEVICE and SHOW DEVICES
//   - allocate.go: ALLOCATE and DEALLOCATE
//   - terminal.go, showterminal.go, printer.go
//   - devicesecurity.go, classsecurity.go: who can use a device
//   - logical.go: DEFINE, ASSIGN, SHOW LOGICAL, and the related commands
//
// Batch and print queues, over the queue manager in internal/corevms:
//
//   - queues.go, showqueue.go, queuesecurity.go
//   - jobs.go: SUBMIT and the entries of a queue
//   - print.go: PRINT
//   - printqueues.go: the qualifiers of printer queues
//   - forms.go, characteristics.go: the properties of print jobs
//
// Security, users, and the system:
//
//   - security.go, showsecurity.go, protection.go, privileges.go, setuic.go
//   - audit.go, intrusion.go, logins.go, install.go
//   - setprocess.go, showquotas.go, workingset.go
//   - showsys.go, showusers.go, broadcast.go, reply.go
//
// Development tools, over internal/asm, internal/link, internal/lbr, and the
// compilers:
//
//   - macro.go, macroupdate.go: the assembler
//   - link.go, linksource.go, userlib.go, syslib.go, clirtn.go, libinit.go:
//     the linker, and where it finds symbols and modules
//   - library.go, libwait.go: LIBRARY, and waiting for a library in use
//   - fortran.go, fortranobject.go, fortranmodules.go, fortranstarlet.go
//   - pli.go, pliobject.go
//   - compiledobject.go, compilerend.go, includelib.go: shared by both
//     compilers
//   - analyze.go, analyzerms.go: reports on objects, images, and files
//
// Commands about commands:
//
//   - help.go, over internal/help
//   - setcommand.go, setcommandobj.go: SET COMMAND
//
// # Rules
//
// Errors are VMS conditions. Return an error that carries a condition value,
// from [Condition] or from internal/vmserrors. DCL shows its message and
// stores the value in $STATUS, which procedures test. If the command has
// already written its message, wrap the error with vmserrors.InhibitMessage.
// The text and the status must be those of VMS. docs/planning/STYLE-GUIDE.md
// has the rules for messages that only govax has.
//
// Do not open a host file directly. The process that runs the command may not
// have the right to use the host. RMS asks for permission when it opens a
// file, and other code must ask corevms.Environment.HostAllowed first.
// TestNoUncheckedHostAccess in internal/corevms fails for a new call that is
// not on its list. The right to attach a container is decided only in
// containers.go.
//
// Only one process of the system runs at any moment, and a command keeps the
// machine until it gives it up. Therefore:
//
//   - A command that can run for long starts with "defer c.yielding()()". RMS
//     then lets other processes run between files and blocks. In a loop of its
//     own, the command calls yieldPoint or recordYield between complete file
//     operations, never in the middle of one.
//   - A command that must wait, for a tape or a library, uses Context.Wait. Do
//     not sleep.
//   - The compilers, the assembler, and similar pure computation run on
//     another goroutine through c.offload, while the other processes run. That
//     code must not write to the output of the command, and must use
//     c.withBaton for each access to RMS.
//
// TYPE, MOUNT, and DISMOUNT are also VAX programs (internal/dclshr and
// internal/mountcmd), and DCL normally runs the program. The Go method is used
// when the program is missing, and in process 1 of a multiuser system, which
// cannot run programs. Keep both versions alike. MOUNT and DISMOUNT share one
// mount engine here, [Context.MountVolume] and [Context.DismountVolume].
//
// # Adding a command
//
// PURGE is a good model to follow. The steps are:
//
//  1. Describe the command in internal/bootdata/files/console.dcl. The package
//     comment of internal/dcl explains the grammar.
//  2. Write a method of Context in a file here, and test it here.
//  3. Bind a handler in bindGrammar in internal/console/dispatch.go. Most
//     handlers read the qualifiers, call the method on d.Console.cmd(), and
//     return its error through utilityStatus, which sets the status of
//     success. A command that belongs to DCL itself is bound in
//     internal/dclshell.
//  4. If the command runs as a program with a different name on VMS, add it to
//     the tables in internal/dclshell/imagname.go. SHOW PROCESS and $GETJPI
//     report that name while the command runs.
//  5. Add the help topic internal/bootdata/files/help/NAME.hlp, then run "go
//     generate ./internal/bootdata".
//  6. Update docs/USERS-GUIDE.md.
//
// A new qualifier needs steps 1, 3, 5, and 6. Tests in internal/console find
// missing parts: TestNoCommandWithoutHandler, TestEveryVerbHasHelp, and
// TestEveryQualifierHasHelp. A command that reads a configuration key must
// also list the key in cmd/govax/audit.go.
//
// # Testing
//
// The tests here call the methods directly or run commands in a small system
// from internal/console/consoletest. Compiler tests belong here or in the
// packages of the compiler, because the tests of internal/console are slow.
//
// The reference for behavior is VMS itself. For most commands a probe, a
// script of commands, was run on VMS 7.1, and its output is in testdata. An
// oracle test runs the same commands on govax and compares. Most oracle tests
// are in internal/multitest, such as TestMNT191Oracle (containers),
// TestVOL194Oracle (SET VOLUME), and TestINC202Oracle (image and incremental
// BACKUP). Older ones are in internal/console, such as TestBackup69Oracle. A
// comment such as "testdata/sel139's Z07" names the case of a probe that
// settled a rule.
//
// # Further reading
//
// docs/USERS-GUIDE.md describes the commands for users, and
// docs/USING-TAPES.md describes tapes. docs/DISK-DEVICES.md explains disks,
// and docs/SECURITY.md the rules of access. In docs/planning, these documents
// explain the larger parts:
//
//   - PHASE-139 - file selection qualifiers.md
//   - PHASE-146 - commands in Go.md, for yield points and offloaded work
//   - PHASE-161 - print queues.md
//   - PHASE-191 - containers and devices.md and PHASE-193 - mount services.md
//   - PHASE-197 - tapes plan and containers.md, and the phases up to 203
//   - PHASE-202 - image and incremental backup.md
//   - PHASE-204 - tape vault.md
package dclcmd
