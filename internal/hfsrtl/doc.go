// Package hfsrtl implements HFSRTL, the host file system library of govax. Its
// routines, whose names begin with HFS$, let a VAX program use the files of the
// computer that govax runs on.
//
// VMS has no such library. RMS, the VMS file system interface, reaches only VMS
// volumes and devices, and in govax a program's RMS calls keep that limit. A
// program that needs a host file calls HFS$OPEN, HFS$GET_RECORD, and the other
// routines, just as it calls the LIB$ routines of the VMS run-time library.
// The TYPE command of govax is such a program (internal/dclshr).
//
// # The path from a program to this package
//
//	CALLS #n, G^HFS$OPEN          the VAX program
//	  --> HFSRTL.EXE              a shareable image in SYS$SHARE
//	      --> XFC instruction     the door from VAX code into Go
//	          --> open (io.go)    the routine in this package
//	              --> internal/hfs
//
// HFSRTL.EXE is built from the MACRO sources hfs_vector.mar and hfs_shims.mar
// in internal/rtlimage. It begins with a transfer vector, a table with one
// 8-byte entry for each routine. A program that was linked against the image
// refers to a routine by its offset in this table. LINK finds the HFS$ names
// without an options file.
//
// The Go routines stand on two other packages. internal/hfs performs the file
// operations. The Side method of the Session type in internal/rms decides
// whether a name is a host file.
//
// # Calling conventions
//
// Every routine returns a condition value in R0 and signals nothing. The value
// is an RMS condition where one fits (RMS$_FNF for a missing file), and a
// condition of the HFS facility otherwise. A program that wants a message
// passes the value to LIB$SIGNAL or $PUTMSG. HFS$GET_ERROR returns the host's
// text for the last failure.
//
// Strings are passed by descriptor, and everything else is passed by reference.
// An optional argument may be omitted or 0. The constants (HFS$K_ modes, HFS$M_
// flags, HFI$_ item codes) are in internal/vmsdef/hfsdefs.go.
//
// # Handles
//
// HFS$OPEN writes a handle, a longword that identifies the open file. Handles
// belong to the image that is running (the ImageData of the process's
// Environment in internal/corevms). When the image exits, files that are still
// open are closed, as RMS does for its own files. A file that was being written
// whole is then committed, and replaces the old file.
//
// # Access to the host
//
// A routine that opens a file or acts on a name asks first whether the process
// may use the host (the HostAllowed method of Environment). The answer depends
// on the privilege SYSPRV, the vax.sysprv.host key, and the lock on remote
// users of a multiuser system. A refusal is RMS$_PRV. HFS$IS_HOST_FILE and
// HFS$PARSE only examine a name, and do not ask. Reads and writes on an open
// handle do not ask again, because VMS also checks access only at the open. A
// new routine that names a file must ask.
//
// # Code organization
//
//   - routines.go: the entries table, which lists the routines in vector order,
//     and Register, which installs them in the machine.
//   - io.go: the open, the close, and the operations on a handle.
//   - names.go: the operations on names, and HFS$GET_ERROR.
//   - state.go: the handles of an image, and the reading of arguments.
//
// # Addition of a routine
//
//  1. Append an entry to the entries table. Never insert, move, or remove an
//     entry, because existing programs depend on the offsets.
//     TestVectorOrder checks the order.
//  2. Add the name to HFSRoutines, and any constants, in
//     internal/vmsdef/hfsdefs.go. TestTables compares the two tables.
//  3. Add the declaration for PL/I in internal/pli/sysdef/hfs.go.
//  4. Add the vector entry and its stub to the two MACRO sources, and raise the
//     minor number of GSMATCH in internal/rtlimage/hfsrtl.opt. A program that
//     needs the new entry is then refused by an older image, instead of
//     calling past the end of the table. TestHFSRTLMatchControl, in
//     internal/rtlimage/build, checks the number.
//  5. Run go generate for internal/rtlimage and internal/sysdeflib.
//  6. Describe the routine in docs/USERS-GUIDE.md.
//
// # Testing
//
// program_test.go runs MACRO programs that call the routines, and
// compilers_test.go does the same with PL/I and FORTRAN.
// TestProgramPrivilege checks the refusals. TestUsersGuideExample runs the
// example in the user's guide.
//
// For more, see docs/planning/PHASE-156 - host file system library.md and
// docs/planning/PHASE-175 - RTL images.md.
package hfsrtl
