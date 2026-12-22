package rms

import (
	"fmt"
	"time"

	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
	"github.com/tucats/ods2/volume"
)

// AppendBytes writes data after the last byte of the file at loc, in
// place: a file of fixed-length 512-byte records that holds a stream of
// bytes, as VMS's BACKUP keeps its journal (testdata/inc202's
// INC202.BJL: "Fixed length 512 byte records", its end of file byte 321
// into its first block, revised once by each save that journaled to
// it). loc names one version of a volume file, which the process must
// be able to read and write; its last block is written again with data
// after its bytes, the file extended as it needs, its end of file byte
// after data's last, and its revision date and number brought up to
// date, as a file closed after writing is. A host file has data written
// at its end. It returns the file's location, its version given.
func (s *Session) AppendBytes(loc FileLocation, data []byte) (FileLocation, error) {
	if loc.Host {
		f, err := s.HostContext().Open(loc.Name, hfs.ModeAppend, hfs.Options{})
		if err != nil {
			return loc, fmt.Errorf("rms: appending to %s: %w", loc.Name, hostFailure(loc.Name, err))
		}

		if err := f.Write(data); err != nil {
			_ = f.Close()

			return loc, fmt.Errorf("rms: appending to %s: %w", loc.Name, hostFailure(loc.Name, err))
		}

		return loc, f.Close()
	}

	defer s.Yielding(nil)()

	failed := func(err error) (FileLocation, error) {
		return FileLocation{}, fmt.Errorf("rms: appending to %s: %w", loc.Name, err)
	}

	vol, spec, err := s.resolveVolume(loc.Name)
	if err != nil {
		return failed(err)
	}

	if !s.Mounts.Writable(spec.Device) {
		return failed(fmt.Errorf("%s: %w", spec.Device, ErrACPWriteLocked))
	}

	matches, err := s.openMatches(vol, spec, loc.Name)
	if err != nil {
		return failed(err)
	}

	if len(matches) != 1 {
		return failed(&NotFoundError{Spec: loc.Name})
	}

	f, err := s.openChecked(vol, matches[0], security.Read|security.Write, loc.Name)
	if err != nil {
		return failed(err)
	}

	_, bm, ib, err := resolveVolumeDest(s.Identity(), vol, spec)
	if err != nil {
		return failed(err)
	}

	if err := appendFileBytes(f, data, bm, ib); err != nil {
		return failed(err)
	}

	if err := volume.UpdateHeader(f, func(_ *ondisk.FileHeader, id *ondisk.Ident) {
		now := vmstime.FromTime(time.Now())
		id.RevisionDate = now
		id.Revision++

		retainRevised(f, id, now)
	}); err != nil {
		return failed(err)
	}

	for _, flush := range []func() error{bm.Flush, ib.Flush} {
		if err := flush(); err != nil {
			return failed(err)
		}
	}

	spec.Version = fmt.Sprint(matches[0].Version)

	return FileLocation{Name: spec.String()}, nil
}

// appendFileBytes writes data into f after its end of file byte: the
// block that byte is in read and written again with data's first bytes
// after the file's, then data's other blocks, and f's end of file byte
// after the last.
func appendFileBytes(f *volume.File, data []byte, bm *volume.Bitmap, ib *volume.IndexBitmap) error {
	attrs := f.Header.RecordAttributes

	// The file's length in bytes: its end of file block's bytes before
	// the first free byte, and every block before it. A file whose end
	// of file block is 0 is empty.
	length := 0
	if attrs.EndOfFileBlock > 0 {
		length = int(attrs.EndOfFileBlock-1)*ondisk.BlockSize + int(attrs.FirstFreeByte)
	}

	total := length + len(data)
	vbn := uint32(length/ondisk.BlockSize) + 1
	block := make([]byte, ondisk.BlockSize)

	if offset := length % ondisk.BlockSize; offset > 0 {
		if err := f.ReadBlock(vbn, block); err != nil {
			return err
		}

		clear(block[offset:])
		data = append(append([]byte{}, block[:offset]...), data...)
	}

	if err := f.OpenForWrite(bm, ib); err != nil {
		return err
	}

	for ; len(data) > 0; vbn++ {
		clear(block)
		n := copy(block, data)
		data = data[n:]

		if err := f.WriteBlock(vbn, block); err != nil {
			return fmt.Errorf("%w: %v", ErrACPDeviceFull, err)
		}
	}

	return f.CloseWithFinalByte(uint16(total % ondisk.BlockSize))
}
