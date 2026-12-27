// Package hfs is the host file layer of govax. It opens, reads, writes, closes,
// deletes, renames, and searches for host files, and it creates and deletes
// host directories.
//
// A host file is a file of the computer that govax runs on. It is outside
// every VMS volume that govax mounts. VMS has no such concept, so most of the
// rules in this package are specific to govax. Where a VMS rule fits, the
// package follows it, so that a VAX program can treat a host file much like any
// other file.
//
// # Callers
//
// Every part of govax that reads or writes the content of a host file on
// behalf of a VMS process uses this package:
//
//   - internal/hfsrtl, the library of HFS$ routines that a VAX program calls;
//   - internal/rms, when a DCL command names a host file;
//   - internal/corevms, for the EXE$OPEN service.
//
// The package knows nothing about the VAX, processes, or RMS names. The Side
// method of the Session type in internal/rms decides whether a name is a host
// file, and supplies the default directory. The caller passes everything else
// in a [Context]: the system's table of open files, a function that reports
// whether the process may use the host, and a reader for the files that are
// built into govax. The HostContext method of the Environment type in
// internal/corevms builds the Context of a process.
//
// # Order of checks at an open
//
// [Context.Open] performs these steps in order, and the order matters:
//
//  1. It asks Context.MayUse. A refusal is RMS$_PRV, and nothing about the
//     file is disclosed.
//  2. It claims the file in the table of open files ([Openers.Claim]). A
//     conflict is RMS$_FLK. The file has not been touched, so a refused open
//     cannot truncate it. A file that will replace another one at its close
//     omits this step for the old file, whose readers are not disturbed.
//  3. It opens the file on the host.
//
// Operations by name ([Context.Delete], [Context.Rename], and the others) also
// ask MayUse first.
//
// # Rules for files
//
//   - Conditions. Every failure is an [*Error] that carries a VMS condition
//     value, which [Status] extracts. Where a host failure has the meaning of
//     an RMS condition, that condition is used. A missing file is RMS$_FNF,
//     for example. Other failures have conditions of the HFS facility, which
//     internal/vmsdef defines.
//   - Sharing. An open states the operations that it performs and the
//     operations that others may perform meanwhile, as in RMS. By default a
//     reader permits other readers, and a writer permits nobody. The table
//     identifies a file by its identity on the host, not by its name, so two
//     names for one file conflict. Host programs outside govax do not take
//     part.
//   - Replacement. A file that is written whole ([ModeWrite]) goes to a
//     temporary file in the same directory, which replaces the old file at the
//     close. A reader never sees a partly written file. [File.Discard]
//     abandons the new file. [ModeAppend], [ModeUpdate], and the Direct option
//     write in place.
//   - Data. A file can be read and written as text lines, as counted records
//     (a length before each record, the layout of object files on the host),
//     as bytes, or as 512-byte virtual blocks. One open file may mix them,
//     because all of them move the same position.
//
// # Code organization
//
//   - context.go: [Context] and the permission check.
//   - file.go: opening a file, and the [File] operations.
//   - names.go: operations by name, wildcard searches, and [FromRoot], which
//     resolves a path in a configuration key.
//   - sharing.go: [Openers], the table of open files, and [Ops].
//   - status.go: the condition values and Error. errno.go converts a host
//     error to a condition.
//
// # Rules for maintainers
//
//   - Do not open a host file elsewhere in internal with os.Open,
//     os.ReadFile, or a similar function. TestNoUncheckedHostAccess in
//     internal/corevms scans the source for such calls. Each exception is
//     listed there with its reason.
//   - The table of open files has no lock. One goroutine at a time runs the
//     VMS system, and only that goroutine may use the table.
//   - The package imports only internal/hostpath and internal/vmsdef.
//
// For more, see docs/planning/PHASE-156 - host file system library.md and
// docs/planning/PHASE-97 - host file access.md. docs/SECURITY.md describes who
// may use the host.
package hfs
