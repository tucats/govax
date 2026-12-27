// Package mountcmd holds the MOUNT and DISMOUNT commands as VAX programs:
// VMOUNT.EXE and DISMOUNT.EXE, with their sources.
//
// A VMS volume, such as a disk or a tape, must be mounted before programs can
// use its files. The commands do little themselves. Each is a PL/I program
// that asks DCL for the parameters and qualifiers of the command, converts
// them into the arguments of a system service ($MOUNT or $DISMOU), calls the
// service, and exits with its status. The service makes every check and
// writes every message.
//
//	DCL           parses the MOUNT command
//	VMOUNT.EXE    this package
//	$MOUNT        internal/mountrtl
//	mount engine  internal/dclcmd
//
// The programs use only what VMS 7.1 also has, with one exception. For the
// /CONTAINER qualifier, which only govax has, VMOUNT calls
// GOVAX$MOUNT_CONTAINER and finds that routine by name while it runs.
//
// The verbs in the DCL grammar (console.dcl) name the images. They also have
// Go handlers in internal/dclcmd, which DCL uses when an image is missing and
// in process 1 of a multiuser system, which cannot run an image. Both paths
// reach the same mount engine, so a change to the rules of mounting belongs
// in dclcmd and not here.
//
// # Files
//
//	src/vmount.pli      MOUNT, with comments for a reader new to PL/I
//	src/dismount.pli    DISMOUNT
//	src/buildmount.com  the DCL procedure that builds both on govax
//	vmount.exe          the images, generated and committed
//	dismount.exe
//
// On the system volume the images are in SYS$SYSTEM, and the files from src
// are in SYS$EXAMPLES:[MOUNT].
//
// # Adding a qualifier
//
// Add it to the verb in internal/bootdata/files/console.dcl, and to the
// program here, which must pass it to the service as an item or a flag. If the
// service does not have it yet, add it to internal/mountrtl and to the mount
// engine. Add it to the Go handler too. Then run
// "go generate ./internal/mountcmd" and commit the images.
//
// # Testing
//
// TestImagesRun runs both programs in a whole system. TestCommittedImages in
// the build package fails when an image does not match its source. In
// internal/multitest, TestMNT193Oracle compares the commands and services
// with recorded VMS output. The design is in
// docs/planning/PHASE-193 - mount services.md.
package mountcmd
