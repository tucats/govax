package termscript

import "fmt"

// ATTACH DISK and DETACH DISK: a container put in a disk drive, and
// taken out, out of band, as ATTACH REEL loads a tape drive
// (reelload.go; docs/planning/PHASE-202 - image and incremental
// backup.md, Decision 2). A probe gives VMS a scratch disk this way
// (probe.go's DISK): simh's connection attaches it at sim>, and govax's
// with these statements, which its terminal carries out in govax
// itself, as the host's own attach (--attach):
//
//	ATTACH DISK "DUA2:" "/path/to/scratch.dsk" WRITE
//	ATTACH DISK "DUA3:" "/path/to/fixture.dsk" NOWRITE
//	DETACH DISK "DUA2:"
//
// NOWRITE puts the container in write-locked. A Terminal that isn't a
// DiskLoader fails both statements.

// A DiskLoader is a Terminal whose system can load a disk drive itself,
// out of band: govax's (corevms.ScriptTerminal).
type DiskLoader interface {
	// AttachDisk puts the container file in the disk drive device,
	// write-locked if writeLocked. It returns when the container is in
	// the drive, or why it can't be.
	AttachDisk(device, file string, writeLocked bool) error

	// DetachDisk takes the container out of the disk drive device,
	// which must have nothing mounted.
	DetachDisk(device string) error
}

// attachDiskDef and detachDiskDef are the statements' rows.
var (
	attachDiskDef = &stmtDef{words: []string{"ATTACH", "DISK"}, args: []argKind{argString, argString, argWord},
		choices: []string{"WRITE", "NOWRITE"},
		run: func(s *Session, st *Statement) error {
			return s.AttachDisk(st.Strings[0], st.Strings[1], st.Words[0] == "NOWRITE")
		}}
	detachDiskDef = &stmtDef{words: []string{"DETACH", "DISK"}, args: []argKind{argString},
		run: func(s *Session, st *Statement) error {
			return s.DetachDisk(st.Strings[0])
		}}
)

// AttachDisk puts a container in a disk drive out of band: ATTACH DISK.
// The device and file are in the key notation.
func (s *Session) AttachDisk(device, file string, writeLocked bool) error {
	s.begin(func() string {
		text := fmt.Sprintf("ATTACH DISK %s %s", quote(device), quote(file))
		if writeLocked {
			return text + " NOWRITE"
		}

		return text + " WRITE"
	})

	loader, ok := s.term.(DiskLoader)
	if !ok {
		return s.fail("this terminal can't load a disk drive itself (ATTACH DISK is govax's)")
	}

	dev, err := s.decode(device)
	if err != nil {
		return err
	}

	path, err := s.decode(file)
	if err != nil {
		return err
	}

	if err := loader.AttachDisk(string(dev), string(path), writeLocked); err != nil {
		return s.fail(fmt.Sprintf("the container %s can't be put in %s, %v", path, dev, err))
	}

	return nil
}

// DetachDisk takes a container out of a disk drive out of band: DETACH
// DISK.
func (s *Session) DetachDisk(device string) error {
	s.begin(func() string { return "DETACH DISK " + quote(device) })

	loader, ok := s.term.(DiskLoader)
	if !ok {
		return s.fail("this terminal can't unload a disk drive itself (DETACH DISK is govax's)")
	}

	dev, err := s.decode(device)
	if err != nil {
		return err
	}

	if err := loader.DetachDisk(string(dev)); err != nil {
		return s.fail(fmt.Sprintf("the container can't be taken out of %s, %v", dev, err))
	}

	return nil
}
