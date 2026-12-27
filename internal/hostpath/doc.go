// Package hostpath expands a host path that a person wrote. It replaces a
// leading "~" with a home directory, as a shell does, and it joins a relative
// path to a directory that the caller names.
//
// A host path names a file of the computer that govax runs on, as opposed to a
// VMS file specification such as DUA0:[SMITH]NOTES.TXT. People type host paths
// in many places, and only some of those places pass through a shell that
// expands "~". This package is the one place where govax applies the rule, so
// that "~/notes.txt" means the same file everywhere.
//
// # Callers
//
// Every place that names a host file goes through this package:
//
//   - a DCL file name that RMS places on the host (Side, a method of
//     internal/rms's Session, which HFSRTL and the DCL commands share);
//   - a container or tape reel that is put in a drive (Attach, a method of
//     internal/rms's MountTable) or created by INITIALIZE;
//   - the path in a configuration key (the FromRoot function of internal/hfs);
//   - the entry points of internal/hfs, which open and search host files;
//   - the files that a terminal script or a probe names (internal/termscript);
//   - the govax command line ([ExpandArgs], called by the main function of
//     cmd/govax).
//
// New code that accepts a host path from a person must call [Expand] or [From]
// before it opens the file, unless it passes the path to one of the callers
// above.
//
// # Expansion rules
//
// The rules depend on the host:
//
//   - "~" alone, or followed by a separator, is the home directory of the
//     user. [os.UserHomeDir] supplies it: $HOME on macOS and Linux, and
//     %USERPROFILE% on Windows. The separator is "/" on every host. On Windows
//     "\" is a separator too.
//   - On macOS and Linux, "~name", alone or before a "/", is the home
//     directory of the user called name. The Windows shells have no such form,
//     so on Windows it is an ordinary file name.
//   - Any other path is returned unchanged. A "~" later in a path, as in the
//     Windows short name PROGRA~1, has no special meaning.
//
// A home directory that cannot be found is reported as an [*Error].
// ExpandArgs is the exception. It leaves such an argument unchanged, so that
// the option that reads the argument can report the problem.
//
// # Testing
//
// The expansion functions work on an unexported host value, which holds the
// operating system name and the two lookups of home directories. The tests
// supply their own values, so that the Windows rules are tested on every host.
// The package is a leaf: it imports no other govax package, and TestLeaf
// enforces this.
package hostpath
