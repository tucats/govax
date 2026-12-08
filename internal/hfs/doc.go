// Package hfs is govax's host file layer (docs/planning/PHASE-156 - host
// file system library.md, D.2): the one place a host file is opened,
// read, written, closed, looked at, deleted, renamed, searched for, and
// made a directory of. HFSRTL's HFS$ routines (internal/hfsrtl), a VAX
// program's way to the host, stand on it.
//
// A host file is a file of the computer govax runs on, outside every
// volume govax mounts. VMS had no such thing, so most of what this
// package decides is govax's own; where VMS has a rule that fits, the
// package follows it:
//
//   - Every failure is a VMS condition value (Status): RMS's own where a
//     host failure means what an RMS condition means (a missing file is
//     RMS$_FNF, a locked one RMS$_FLK), so a host file's message is a
//     volume file's; HFS's own (vmsdef's HFS facility) for the rest.
//   - Opens share a file by RMS's per-operation rule (sharing.go): a
//     reader shares reading, a writer nothing, unless asked otherwise, and
//     a conflict is RMS$_FLK. A file is known by its identity on the host,
//     not its name.
//   - A file written whole (ModeWrite) goes to a temporary file in the
//     same directory and replaces the old one when it is closed, so a
//     reader never sees it half written (D.9). ModeAppend, ModeUpdate,
//     and Options.Direct write in place.
//   - A file is read and written as text lines, as govax's counted
//     records (the layout host object files have), as bytes, or as
//     512-byte virtual blocks, which may be mixed on one open file
//     (file.go).
//
// The package knows nothing of the VAX, of processes, or of RMS's names:
// which names are host files, and the default directory, are RMS's
// (internal/rms's Session.Side). A Context carries what a caller
// supplies: the system's table of openers, the process's privilege gate,
// and a reader for govax's own files found by a bare name.
package hfs
