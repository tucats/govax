// Package tapehost is a labeled tape on the host (docs/planning/PHASE-203
// - tapes milestone.md, Decision 2): a tape image, a .tap file in simh's
// format, opened with no VAX running, its ANSI files listed, copied off
// to host files, and a new labeled tape built from host files. It is
// what "govax tape files", "extract", and "build" do.
//
// It writes no tape code of its own. A reel is attached to a tape drive
// of a mount table of its own, as SYSMAN's CONTAINER ATTACH would attach
// it, and from then on every operation is rms's: INITIALIZE's
// (MountTable.InitializeTape), MOUNT's labeled mount
// (MountTable.MountTapeLabeled), DIRECTORY's listing (Session.Directory),
// and COPY's copy to and from a tape (Session.CopyTape). So the labels,
// record formats, and blocks are the ones the VAX side writes, and a
// tape built here is the tape COPY would have written.
//
// A note for a reader new to Go: a package's doc comment, like this
// one, comes before its package clause; the functions a package exports
// are the ones whose names start with a capital letter (Open, Build).
package tapehost

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/rms"
)

// drive is the tape drive a Reel's mount table has the reel in. It is
// the reel's own table, so any drive's name would do; it appears in the
// file specifications that DIRECTORY prints ("MUA0:[]NOTES.TXT;1").
const drive = "MUA0"

// labeledBlockSize is a labeled tape's block size when a mount names
// none: 2048 bytes, as VMS's MOUNT gives one.
const labeledBlockSize = 2048

// Reel is a tape image opened on the host, mounted as a labeled volume.
type Reel struct {
	path    string
	mounts  *rms.MountTable
	session *rms.Session
	label   string
}

// ErrNotLabeled is a reel whose first record isn't a VOL1 label: blank,
// written foreign, or not a VMS tape.
var ErrNotLabeled = errors.New("the tape has no ANSI volume label")

// Open opens the tape image at path and mounts its labeled volume, for
// reading only unless write.
func Open(path string, write bool) (*Reel, error) {
	if err := readable(path); err != nil {
		return nil, err
	}

	r, err := attach(path, write, false)
	if err != nil {
		return nil, err
	}

	if err := r.mount(write); err != nil {
		_ = r.detach()

		return nil, err
	}

	return r, nil
}

// Build makes a new tape image at path, initialized as a labeled volume
// labeled label (up to 6 characters, as INITIALIZE takes it), and
// mounts it for writing. A file that exists is written over only with
// replace.
func Build(path, label string, replace bool) (*Reel, error) {
	label = strings.ToUpper(strings.TrimSpace(label))
	if label == "" || len(label) > 6 {
		return nil, fmt.Errorf("the label %q isn't 1 to 6 characters", label)
	}

	// A new tape is blank: a file replaced is emptied first, since a
	// write leaves what was after it in place, as simh's do.
	if _, err := os.Stat(path); err == nil {
		if !replace {
			return nil, fmt.Errorf("%s exists", rms.QuoteHost(path))
		}

		if err := os.Truncate(path, 0); err != nil {
			return nil, err
		}
	}

	r, err := attach(path, true, true)
	if err != nil {
		return nil, err
	}

	if err := r.mounts.InitializeTape(drive, rms.TapeInitOptions{Label: label, Today: ansilabel.DateOf(time.Now())}); err != nil {
		_ = r.detach()

		return nil, fmt.Errorf("the tape can't be initialized: %w", err)
	}

	if err := r.mount(true); err != nil {
		_ = r.detach()

		return nil, err
	}

	return r, nil
}

// attach puts the reel at path in a drive of a new mount table, made
// empty when it doesn't exist with create (Build's), and the unit
// acknowledges it, as MOUNT's PACKACK does.
func attach(path string, write, create bool) (*Reel, error) {
	o := rms.AttachOptions{Name: path, Path: path, Tape: true, WriteLocked: !write, Kind: rms.AttachStanding, Create: create}

	mounts := rms.NewMountTable()
	if _, err := mounts.Attach(drive, o); err != nil {
		return nil, err
	}

	mounts.TapeUnit(drive).PackAck()

	return &Reel{path: path, mounts: mounts, session: rms.NewSession(mounts)}, nil
}

// mount mounts the reel's labeled volume, as MOUNT does with the
// volume's own label, writable as write says.
func (r *Reel) mount(write bool) error {
	labels, err := r.mounts.ReadTapeLabels(drive)
	if err != nil {
		return fmt.Errorf("the tape's labels can't be read: %w", err)
	}

	if !labels.Labeled() {
		return ErrNotLabeled
	}

	vol1 := *labels.Volume
	m := rms.TapeMount{
		Writable: write, Owner: rms.Ownership{Kind: rms.MountSystem}, Label: vol1.ID,
		Volume: vol1, BlockSize: labeledBlockSize,
		Labels: []string{vol1.ID}, Relative: 1, SetID: vol1.ID,
	}

	if err := r.mounts.MountTapeLabeled(drive, m); err != nil {
		return fmt.Errorf("the tape can't be mounted: %w", err)
	}

	r.label = vol1.ID

	return nil
}

// Label is the volume's label.
func (r *Reel) Label() string { return r.label }

// Directory lists the tape's files as DIRECTORY lists them, with full
// set DIRECTORY/FULL's form.
func (r *Reel) Directory(full bool) (string, error) {
	text, _, err := r.session.Directory(drive+":", rms.DirectoryOptions{Full: full})

	return text, err
}

// Extract copies the tape's files that pattern names (NAME.TYPE, with
// wildcards; "*.*" for all) to dir, a host directory, as COPY copies
// them: a file of variable-length records becomes a text file of lines,
// one of fixed-length records its records' bytes. A dir that doesn't
// exist is created; one that names a file that isn't a directory is
// refused. It returns what was copied.
func (r *Reel) Extract(pattern, dir string) ([]rms.CopyResult, error) {
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	} else if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("cannot create directory %s", dir)
		}
	}

	source := drive + ":" + pattern

	from, err := r.session.Locate(source, false)
	if err != nil {
		return nil, err
	}

	to, err := r.session.LocateOutput(dir+string(filepath.Separator), true)
	if err != nil {
		return nil, err
	}

	results, err := r.session.CopyTape(source, from, dir+string(filepath.Separator), to, rms.CopyOptions{Quiet: true})

	var notFound *rms.NotFoundError
	if errors.As(err, &notFound) {
		err = fmt.Errorf("%w: %s", ErrNoMatch, pattern)
	}

	return results, err
}

// ErrNoMatch is Extract's error when no file on the tape matches its
// pattern.
var ErrNoMatch = errors.New("no file on the tape matches")

// readable returns the host's error for a file at path that can't be
// opened to read, open path: no such file or directory, before the
// mount table or COPY would report it in words of its own.
func readable(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}

	return f.Close()
}

// Add copies the host file at path to the end of the tape, as COPY
// copies one: a text file as variable-length records with carriage
// return carriage control, or with binary its bytes as 512-byte
// fixed-length records.
func (r *Reel) Add(path string, binary bool) ([]rms.CopyResult, error) {
	if err := readable(path); err != nil {
		return nil, err
	}

	from, err := r.session.Locate(path, true)
	if err != nil {
		return nil, err
	}

	dest := drive + ":"

	to, err := r.session.LocateOutput(dest, false)
	if err != nil {
		return nil, err
	}

	return r.session.CopyTape(path, from, dest, to, rms.CopyOptions{Binary: binary, Quiet: true})
}

// Close dismounts the volume and takes the reel out of its drive,
// rewound, which closes the host file.
func (r *Reel) Close() error {
	r.mounts.DismountTape(drive)

	return r.detach()
}

// detach takes the reel out of the drive, closing its file.
func (r *Reel) detach() error {
	return r.mounts.Detach(drive)
}
