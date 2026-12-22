package rms

import (
	"strings"

	"github.com/tucats/ods2/diskimage"
	"github.com/tucats/ods2/ondisk"
)

// A disk's logical blocks for BACKUP/PHYSICAL (docs/planning/PHASE-202 -
// image and incremental backup.md, subtask 12), read or written whole
// without regard to any file structure on them. The input may be a
// volume mounted Files-11, whose blocks are read under the file system's
// feet as VMS's BACKUP reads them (testdata/inc202's P01 saved DUA2:
// mounted so), or a disk mounted foreign; the output is a disk mounted
// foreign, as an image restore's is.

// PhysicalDisk is a disk's blocks: Blocks of them, from logical block 0.
type PhysicalDisk struct {
	key    string
	c      diskimage.Container
	w      diskimage.WritableContainer // nil for an input
	Blocks uint32

	// Label is the volume's label, from the volume's mount or the
	// foreign mount's ("" for none).
	Label string
}

// PhysicalInput is the disk in device's drive, to read: one with a
// volume mounted on it, Files-11 or foreign. It fails with a
// *NotMountedError for a drive with nothing mounted.
func (t *MountTable) PhysicalInput(device string) (*PhysicalDisk, error) {
	key := normalizeDeviceName(device)

	if m, ok := t.mounts[key]; ok {
		label, _ := t.CurrentLabel(key)
		c := m.Volume.Devices[0].Container

		return &PhysicalDisk{key: key, c: c, Blocks: c.Blocks(), Label: strings.TrimRight(label, " ")}, nil
	}

	if m, ok := t.foreignDisks[key]; ok {
		a, attached := t.attached[key]
		if !attached || a.tape != nil {
			return nil, &NoMediumError{Device: key}
		}

		return &PhysicalDisk{key: key, c: heldImage{a}, Blocks: a.Blocks, Label: m.Label}, nil
	}

	return nil, &NotMountedError{Device: key}
}

// PhysicalOutput is the disk in device's drive, to write: one mounted
// foreign, which fails with ErrNotForeign otherwise, and with
// ErrForeignWriteLocked when the mount can't write.
func (t *MountTable) PhysicalOutput(device string) (*PhysicalDisk, error) {
	key := normalizeDeviceName(device)

	m, ok := t.foreignDisks[key]
	if !ok {
		return nil, ErrNotForeign
	}

	a, ok := t.attached[key]
	if !ok || a.tape != nil {
		return nil, &NoMediumError{Device: key}
	}

	if !m.Writable || a.WriteLocked {
		return nil, ErrForeignWriteLocked
	}

	image := writableHeldImage{heldImage{a}}

	return &PhysicalDisk{key: key, c: image, w: image, Blocks: a.Blocks, Label: m.Label}, nil
}

// Read is n of the disk's blocks from lbn on, which must lie on the
// disk (ErrACPIllegalBlock otherwise).
func (p *PhysicalDisk) Read(lbn, n uint32) ([]byte, error) {
	if uint64(lbn)+uint64(n) > uint64(p.Blocks) {
		return nil, ErrACPIllegalBlock
	}

	out := make([]byte, int(n)*ondisk.BlockSize)

	for i := range n {
		if err := p.c.ReadBlock(lbn+i, out[int(i)*ondisk.BlockSize:]); err != nil {
			return nil, err
		}
	}

	return out, nil
}

// Write writes data, a whole number of blocks, to the disk from lbn on,
// which must lie on it (ErrACPIllegalBlock otherwise). An input can't be
// written (ErrForeignWriteLocked).
func (p *PhysicalDisk) Write(lbn uint32, data []byte) error {
	if p.w == nil {
		return ErrForeignWriteLocked
	}

	n := uint64(len(data)+ondisk.BlockSize-1) / ondisk.BlockSize
	if uint64(lbn)+n > uint64(p.Blocks) {
		return ErrACPIllegalBlock
	}

	block := make([]byte, ondisk.BlockSize)

	for i := 0; i < len(data); i += ondisk.BlockSize {
		clear(block)
		copy(block, data[i:])

		if err := p.w.WriteBlock(lbn+uint32(i/ondisk.BlockSize), block); err != nil {
			return err
		}
	}

	return nil
}

// Restored names an output's foreign mount for the volume now on it, as
// an image restore's is: the label in its home block, or none when the
// blocks written aren't a Files-11 volume.
func (t *MountTable) Restored(p *PhysicalDisk) {
	m, ok := t.foreignDisks[p.key]
	a, attached := t.attached[p.key]

	if !ok || !attached || a.tape != nil {
		return
	}

	if home, err := packHome(writableHeldImage{heldImage{a}}); err == nil {
		m.Label = strings.TrimRight(home.VolumeName, " ")
	} else {
		m.Label = ""
	}
}
