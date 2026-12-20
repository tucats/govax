package rms

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/tucats/govax/internal/tapeimage"
)

// Reels in tape drives (tapeattach.go).

// TestTapeAttach_blankReel attaches an empty file to a tape drive: a
// blank reel, at BOT, its good data ending at 0, with no blocks and no
// Files-11 volume; written through the drive's tape, it is the file that
// changes, and the detach leaves the file as written.
func TestTapeAttach_blankReel(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "blank.tap")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	mt := NewMountTable()

	a, err := mt.Attach("mua0:", AttachOptions{Name: path, Path: path, Tape: true})
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}

	if a.Device != "MUA0" || !a.Tape || a.Blocks != 0 || a.WriteLocked || a.Kind != AttachStanding {
		t.Errorf("Attach = %+v, want MUA0, a reel, no blocks, writable, standing", a)
	}

	tape, ok := mt.Tape("MUA0")
	if !ok {
		t.Fatal("Tape(MUA0): no reel")
	}

	if !tape.AtBOT() || tape.End() != 0 || tape.Capacity() != DefaultTapeCapacity || tape.WriteLocked() {
		t.Errorf("the reel: BOT %v, end %d, capacity %d, write-locked %v; want BOT, 0, %d, not locked",
			tape.AtBOT(), tape.End(), tape.Capacity(), tape.WriteLocked(), DefaultTapeCapacity)
	}

	if _, ok := mt.AttachedLabel("MUA0"); ok {
		t.Error("AttachedLabel found a home block on a reel")
	}

	var notVol *NotVolumeError
	if err := mt.MountAttached("MUA0", true); !errors.As(err, &notVol) {
		t.Errorf("MountAttached of a reel = %v, want a *NotVolumeError", err)
	}

	if err := mt.InitializeAttached("MUA0", "REEL", 1<<16|4); !errors.As(err, &notVol) {
		t.Errorf("InitializeAttached of a reel = %v, want a *NotVolumeError", err)
	}

	// An 80-byte record and a tape mark, through the drive's tape.
	if st, err := tape.WriteRecord(make([]byte, 80), false); st != tapeimage.StatusOK || err != nil {
		t.Fatalf("WriteRecord: %v, %v", st, err)
	}

	if st, err := tape.WriteTapeMark(); st != tapeimage.StatusOK || err != nil {
		t.Fatalf("WriteTapeMark: %v, %v", st, err)
	}

	if err := mt.Detach("MUA0"); err != nil {
		t.Fatalf("Detach: %v", err)
	}

	if _, ok := mt.Tape("MUA0"); ok {
		t.Error("the reel is still in MUA0 after its detach")
	}

	// 4 + 80 + 4 for the record, 4 for the tape mark.
	if info, err := os.Stat(path); err != nil || info.Size() != 92 {
		t.Errorf("the reel after its detach: %v, %v; want 92 bytes", info, err)
	}
}

// TestTapeAttach_reelScanned: a reel with data is scanned at its attach,
// its good data ending after its last object, and a second attach of the
// same file to another drive is refused, as a disk container's is.
func TestTapeAttach_reelScanned(t *testing.T) {
	t.Parallel()

	b := tapeimage.NewBuffer(nil)

	tape, _, err := tapeimage.Open(b, tapeimage.Options{})
	if err != nil {
		t.Fatal(err)
	}

	_, _ = tape.WriteRecord([]byte("VOL1"), false)
	_, _ = tape.WriteTapeMark()
	_, _ = tape.WriteTapeMark()

	path := filepath.Join(t.TempDir(), "data.tap")
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	mt := NewMountTable()

	if _, err := mt.Attach("MUA1", AttachOptions{Name: path, Tape: true, Capacity: 1000}); err != nil {
		t.Fatalf("Attach: %v", err)
	}

	got, _ := mt.Tape("MUA1")
	if got.End() != int64(len(b.Bytes())) || got.Capacity() != 1000 {
		t.Errorf("the reel's end %d, capacity %d; want %d, 1000", got.End(), got.Capacity(), len(b.Bytes()))
	}

	var inUse *InUseError
	if _, err := mt.Attach("MUA2", AttachOptions{Name: path, Tape: true}); !errors.As(err, &inUse) || inUse.Other != "MUA1" {
		t.Errorf("a second attach of the reel = %v, want an *InUseError naming MUA1", err)
	}

	if err := mt.DetachAll(); err != nil {
		t.Fatalf("DetachAll: %v", err)
	}
}

// TestTapeAttach_create: a reel that doesn't exist is refused unless its
// attach asks for it to be made, when it is made empty and owner-only; a
// reel that exists is used as it is by such an attach. A disk drive's
// attach can't make its container.
func TestTapeAttach_create(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "new.tap")
	mt := NewMountTable()

	var open *ContainerOpenError
	if _, err := mt.Attach("MUA0", AttachOptions{Name: path, Tape: true}); !errors.As(err, &open) {
		t.Fatalf("Attach of a missing reel = %v, want a *ContainerOpenError", err)
	}

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a refused attach made the reel: %v", err)
	}

	if _, err := mt.Attach("MUA0", AttachOptions{Name: path, Tape: true, Create: true}); err != nil {
		t.Fatalf("Attach/CREATE: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil || info.Size() != 0 {
		t.Fatalf("the reel made: %v, %v; want an empty file", info, err)
	}

	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("the reel made has mode %v, want 0600", info.Mode().Perm())
	}

	if err := mt.Detach("MUA0"); err != nil {
		t.Fatal(err)
	}

	// /CREATE of a reel that exists leaves it as it is.
	if err := os.WriteFile(path, []byte{0, 0, 0, 0}, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := mt.Attach("MUA0", AttachOptions{Name: path, Tape: true, Create: true}); err != nil {
		t.Fatalf("Attach/CREATE of a reel that exists: %v", err)
	}

	if tape, _ := mt.Tape("MUA0"); tape.End() != 4 {
		t.Errorf("the reel that existed ends at %d, want 4 (its tape mark)", tape.End())
	}

	disk := filepath.Join(dir, "new.dsk")
	if _, err := mt.Attach("DUA1", AttachOptions{Name: disk, Create: true}); !errors.As(err, &open) || !errors.Is(err, errCreateDisk) {
		t.Errorf("Attach/CREATE of a disk = %v, want errCreateDisk", err)
	}

	if _, err := os.Stat(disk); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused disk attach made its container: %v", err)
	}
}

// TestTapeAttach_writeLocked: a reel attached write-locked refuses
// writes, as a reel without its write ring does; one the host won't let
// be written is write-locked rather than refused, when asked.
func TestTapeAttach_writeLocked(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "locked.tap")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	mt := NewMountTable()

	a, err := mt.Attach("MUA0", AttachOptions{Name: path, Tape: true, WriteLocked: true})
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}

	tape, _ := mt.Tape("MUA0")
	if !a.WriteLocked || !tape.WriteLocked() {
		t.Errorf("write-locked: attachment %v, tape %v; want both", a.WriteLocked, tape.WriteLocked())
	}

	if st, _ := tape.WriteTapeMark(); st != tapeimage.StatusWriteLocked {
		t.Errorf("a write on a write-locked reel: %v, want %v", st, tapeimage.StatusWriteLocked)
	}

	if err := mt.Detach("MUA0"); err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		return
	}

	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}

	a, err = mt.Attach("MUA0", AttachOptions{Name: path, Tape: true, LockIfReadOnly: true})
	if err != nil || !a.WriteLocked {
		t.Errorf("Attach of a read-only reel: %+v, %v; want it write-locked", a, err)
	}

	_ = mt.DetachAll()
}
