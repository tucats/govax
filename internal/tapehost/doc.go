// Package tapehost works on a labeled tape from the host, with no VAX running.
// It lists the files on a tape image, copies them to host files, builds a new
// tape from host files, and adds files to a tape. It implements the commands
// "govax tape files", "extract", "build", and "add" (cmd/govax/tapehost.go).
//
// # Labeled tapes
//
// A tape image is a host file (.tap) that holds the records of a magnetic
// tape. A labeled tape has a volume label at its start and short label records
// around each file, which give the name of the file and the format of its
// records. internal/tapeimage and internal/ansilabel explain the image and the
// labels. A tape without labels has no file names, so [Open] refuses it with
// [ErrNotLabeled].
//
// # Structure
//
// The package contains no tape code of its own. A [Reel] is a tape image in a
// drive (MUA0:) of a private mount table, and every operation is the one that
// the corresponding DCL command uses in internal/rms:
//
//	Reel method     internal/rms operation              DCL command
//	Build           MountTable.InitializeTape           INITIALIZE
//	Open            MountTable.MountTapeLabeled         MOUNT
//	Directory       Session.Directory                   DIRECTORY
//	Extract, Add    Session.CopyTape                    COPY
//
// The labels, record formats, and blocks are therefore the same as those that
// the VAX side writes. A tape that is built here is identical in form to one
// that COPY would have written. A change to the handling of tapes belongs in
// internal/rms, where both sides receive it.
//
// # Security rule
//
// Only cmd/govax may import this package, and TestOnlyCommandLine enforces
// this. The package opens host files without asking whether the user may use
// the host. That is correct for a person at the host's command line, and wrong
// for a VMS user of a multiuser system. For the same reason the package has an
// exemption in TestNoUncheckedHostAccess, in internal/corevms.
//
// # Testing and further reading
//
// TestBuildAndRead builds a tape and reads it back. TestReadVMSTape reads
// tapes that VMS 7.1 wrote (testdata/tp197).
//
// The commands are described in docs/USING-TAPES.md, and the design in
// docs/planning/PHASE-203 - tapes milestone.md.
package tapehost
