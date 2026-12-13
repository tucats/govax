// Package hfsrtl is HFSRTL, govax's host file system library
// (docs/planning/PHASE-156 - host file system library.md): the HFS$
// routines a VAX program calls to use the files of the computer govax runs
// on, as it calls LIBRTL's. VMS had no such library. govax's HFSRTL.EXE,
// in SYS$SHARE, is built from MACRO sources (internal/rtlimage's
// hfs_*.mar), each entry of its transfer vector leading to a stub whose
// XFC runs a Go routine here (docs/planning/PHASE-175 - RTL images.md).
// LINK resolves an HFS$ name from govax's own tables with no options file,
// and describes the image from its file: ident 1,n, LEQUAL, n rising with
// each entry the vector gains.
//
// The routines stand on internal/hfs, govax's one host file layer, and on
// RMS's rule for which names are host files (rms.Session.Side). Each
// returns a condition value in R0, as LIB$'s routines do, and signals
// nothing: RMS's condition where a host failure means an RMS one (a
// missing file is RMS$_FNF), HFS's own otherwise (vmsdef's HFS facility).
// A program wanting a message passes the status to LIB$SIGNAL or $PUTMSG.
//
// What the routines take (D.4): strings by descriptor (any class LIB$
// reads; an output string fixed, varying, or dynamic), and everything else
// by reference: a handle, a mode, flags, counts, positions. An optional
// argument may be omitted or 0. The constants (HFS$K_ modes, HFS$M_
// flags, HFI$_ item codes) are vmsdef's hfsdefs.go.
//
// A file a program opens is known by a handle, a longword HFS$OPEN writes.
// Handles belong to the image (corevms.Environment.ImageData): one the
// image hasn't closed when it exits is closed then, as RMS's rundown closes
// an image's files, a file being written whole committed (Question 3 of
// the review). The last failure's host error text is kept, per image and
// per handle, for HFS$GET_ERROR.
//
// Every routine that names a file or opens one asks the process's
// privilege gate first (vax.sysprv.host, forced on in a multiuser system;
// corevms.Environment.HostAllowed): a refusal is RMS$_PRV. Reads and
// writes on an open handle aren't asked again, as VMS checks access at the
// open.
package hfsrtl
