// Package respath finds the files that govax itself needs, such as its command
// grammar (console.dcl), its startup procedure (startup.com), and the assembler
// source of its microkernel (kernel.asm). A caller asks for a file by a short
// name, and a [Resolver] decides which copy to use.
//
// Several copies can exist because a user may replace any of these files. The
// copy that is built into the govax program is the last resort. It lets a
// standalone govax binary start with no other files present.
//
// # Search order
//
// A Resolver tries the following places in order and uses the first copy that
// it finds:
//
//  1. The name exactly as given, which is an absolute path or a path relative
//     to the working directory.
//  2. Each directory in [Resolver.Dirs], the list that the --path option
//     supplies.
//  3. The system volume, through [Resolver.Volume], when one is mounted. This
//     is the VMS disk that holds the govax system files (internal/sysvol).
//  4. [Resolver.Fallback], which is usually the set of files embedded in the
//     program (internal/bootdata).
//
// Only a missing file sends the search on to the next place. Any other
// failure, such as a permission error, ends the search. If no place has the
// file, the error is a [NotFoundError] that lists every place that was tried.
//
// The volume and the fallback are fs.FS file systems, whose names cannot
// contain "." or ".." elements. The search skips both for a name that is not
// valid there.
//
// # Choosing a method
//
//   - [Resolver.Open] and [Resolver.ReadFile] run the full search.
//     [Resolver.OpenFrom] and [Resolver.ReadFileFrom] also return the
//     [Origin] of the file.
//   - [Resolver.ReadConfigured] omits step 1. Use it on behalf of a VAX
//     process that may not read host files. Without step 1, a name that the
//     process chose cannot reach a file in the working directory of the host.
//     See docs/planning/PHASE-97 - host file access.md.
//   - [Resolver.ReadEmbedded] reads only the fallback. Use it when the copy
//     that was found cannot be used, for example when the grammar on the
//     system volume does not parse. A damaged volume is reported as a
//     [VolumeError], so that a caller can recognize this case.
//   - [Resolver.WithDir] returns a Resolver that searches one more directory
//     first, such as the directory of a file that includes another.
//
// A nil *Resolver is valid. It behaves as a plain read of a host file, with no
// search directories and no fallback, so that a test can build a console
// without setting one.
package respath
