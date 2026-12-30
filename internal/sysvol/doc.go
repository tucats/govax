// Package sysvol defines the contents of the system volume, the VMS disk that
// holds the files of the operating system, and keeps an existing volume up to
// date with the govax program that starts on it.
//
// # System volume
//
// A VMS system starts from a system disk. The disk holds the files that VMS
// needs, and logical names lead to its directories:
//
//	SYS$SYSTEM     [SYSTEM.SYSEXE]   programs, such as TYPE.EXE
//	SYS$MANAGER    [SYSTEM.SYSMGR]   startup procedures and command grammars
//	SYS$LIBRARY    [SYSTEM.SYSLIB]   object, macro, and run-time libraries
//	SYS$HELP       [SYSTEM.SYSHLP]   help libraries and examples
//	SYS$MESSAGE    [SYSTEM.SYSMSG]   message files
//	SYS$SOURCES    [SYSTEM.SOURCES]  sources of the libraries (govax only)
//
// The govax program carries its own versions of such files. Several packages
// supply them: internal/bootdata has the startup procedure, the grammars, and
// the help, and others have the run-time libraries, the utilities written in
// PL/I, and the example programs. At its first start, govax creates the volume,
// with the label GOVAXSYS on device DUA0: by default, and writes the files to
// it. Users can then read, change, rebuild, and replace them with ordinary DCL
// commands, as they could on a VMS system.
//
// # Refreshing a volume
//
// A newer govax has newer files, and it must install them without destroying
// the changes that a user made. [Refresh] does this at a start. It depends on
// the [Kind] of each file and on the manifest, a file on the volume
// (GOVAX$FILES.DAT) that records a checksum of everything that govax wrote:
//
//   - A [Supplied] file belongs to govax. If its checksum still matches the
//     manifest, the user has not changed it, and a newer copy replaces it. If
//     the checksum differs, the file is kept, and the user is told once for
//     each new copy that was not installed. If the file was deleted, it is
//     written again.
//   - A [Seeded] file belongs to the user. govax writes it once, as a starting
//     point, and never again, even if the user deletes it.
//     SYSTARTUP_VMS.COM, the startup commands of the site, is an example.
//   - A help library is refreshed one module at a time (helplib.go), so that
//     the modules that a user added remain.
//
// Refresh writes the manifest last. If it is interrupted, the next start
// repeats the work safely. A manifest that cannot be read is an error, and
// Refresh then writes nothing, because it could not distinguish the user's
// files from its own.
//
// Files also have an owner and a protection (profile.go). The [Profile] of each
// file is recorded in the manifest and refreshed by similar rules.
//
// # Separation from RMS
//
// The package does not know how a volume is written. It works through the small
// [Volume] interface. internal/dclcmd/sysvolume.go implements the interface
// with RMS and calls Refresh, and the tests implement it with a map.
// internal/dclcmd/sysstamp.go skips Refresh at a start when nothing can have
// changed since the last one. The --system-refresh option forces it.
//
// The page file, PAGEFILE.SYS, is on the volume but not in the table of files.
// internal/rms/pagefile.go creates it.
//
// # Code organization
//
//   - files.go: the directories, and [Files], the table of every file.
//   - contents.go: the canonical form of a file, so that a file that is read
//     back compares equal to the one that was written.
//   - manifest.go: the [Manifest].
//   - populate.go: Refresh, and [Populate] for a new volume.
//   - helplib.go: the refresh of a help library.
//   - profile.go: owners and protections.
//
// # Addition of a file
//
// Add an entry to the table that Files returns, and add its directory to
// [Directories] if the directory is new. The contents must be identical every
// time that the same govax produces them. Otherwise every start would appear to
// have a newer copy. TestContentsRepeat checks this, and TestFileTable checks
// the table.
//
// A file that a generator builds, such as an image or a library, names the govax
// version that built it. The generators change that name only when the contents
// change (internal/buildver), so a new version of govax does not by itself
// replace every file on the volume.
//
// # Testing
//
// The tests here cover every rule of Refresh on a volume in memory. The tests
// in internal/console whose names begin with TestSystemVolume use a real
// container.
//
// For more, see docs/planning/PHASE-87 - system volume.md, and
// docs/planning/PHASE-195 - build versions.md. Section 11 of
// docs/VAX-VMS-INTERNALS.md describes the startup.
package sysvol
