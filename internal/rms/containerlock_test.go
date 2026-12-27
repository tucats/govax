package rms

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/hostlock"
)

// TestContainerLock holds an attachment to many readers or one writer
// between two govax sessions, each a mount table of its own (two open
// files conflict in one process as in two), for a disk and a reel
// (docs/planning/PHASE-207 - container locking.md, Decision 1).
func TestContainerLock(t *testing.T) {
	disk := newTestVolumeFile(t, "LOCKED")

	reel := filepath.Join(t.TempDir(), "reel.tap")
	if err := os.WriteFile(reel, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, kind := range []struct {
		name, drive, path string
		tape              bool
	}{{"disk", "DUA1", disk, false}, {"reel", "MUA1", reel, true}} {
		for _, c := range []struct {
			name                  string
			firstReads, thenReads bool
			beside, refused       bool
		}{
			{"two writers", false, false, false, true},
			{"a reader beside a writer", false, true, false, true},
			{"a writer beside a reader", true, false, false, true},
			{"two readers", true, true, false, false},
			{"a reader let in beside a writer", false, true, true, false},
		} {
			t.Run(kind.name+", "+c.name, func(t *testing.T) {
				first, second := NewMountTable(), NewMountTable()

				if _, err := first.Attach(kind.drive, AttachOptions{Name: kind.path, Tape: kind.tape, WriteLocked: c.firstReads}); err != nil {
					t.Fatal(err)
				}

				again := AttachOptions{Name: kind.path, Tape: kind.tape, WriteLocked: c.thenReads, BesideWriter: c.beside}

				a, err := second.Attach(kind.drive, again)

				var busy *ContainerBusyError
				if errors.As(err, &busy) != c.refused || (err != nil) != c.refused {
					t.Fatalf("the second attach: %v", err)
				}

				if busy != nil && (busy.Path != kind.path || busy.Device != kind.drive || !errors.Is(err, hostlock.ErrLocked)) {
					t.Errorf("the refusal: %+v", busy)
				}

				if c.beside && !a.WriteLocked {
					t.Error("a container read beside its writer isn't write-locked")
				}

				if !c.refused {
					_ = second.Detach(kind.drive)
				}

				if err := first.Detach(kind.drive); err != nil {
					t.Fatal(err)
				}

				again.WriteLocked = false
				if _, err := second.Attach(kind.drive, again); err != nil {
					t.Errorf("after the first's Detach: %v", err)
				}

				_ = second.DetachAll()
			})
		}
	}
}

// TestContainerLockEnds: a mount's own lock goes with the mount, a
// standing one stays through it, and a refused attach leaves none.
func TestContainerLockEnds(t *testing.T) {
	path := newTestVolumeFile(t, "ENDS")

	locked := func() bool {
		l, err := hostlock.TryLock(path)
		_ = l.Close()

		return errors.Is(err, hostlock.ErrLocked)
	}

	m := NewMountTable()
	if err := m.Mount("DUA1", path, true); err != nil {
		t.Fatal(err)
	}

	if !locked() {
		t.Error("a mounted container isn't locked")
	}

	if err := m.Dismount("DUA1"); err != nil {
		t.Fatal(err)
	}

	if locked() {
		t.Error("the lock outlives its mount")
	}

	if _, err := m.Attach("DUA1", AttachOptions{Name: path}); err != nil {
		t.Fatal(err)
	}

	if err := m.MountAttached("DUA1", true); err != nil {
		t.Fatal(err)
	}

	if err := m.Dismount("DUA1"); err != nil {
		t.Fatal(err)
	}

	if !locked() {
		t.Error("a standing attachment's lock went with a dismount")
	}

	if _, err := m.Attach("DUA2", AttachOptions{Name: path}); !errors.As(err, new(*InUseError)) {
		t.Errorf("a second drive: %v, want the drive that has it named", err)
	}

	if err := m.DismountAll(); err != nil {
		t.Fatal(err)
	}

	if locked() {
		t.Error("the lock outlives the session")
	}

	if err := os.Truncate(path, 700); err != nil {
		t.Fatal(err)
	}

	if _, err := m.Attach("DUA1", AttachOptions{Name: path}); !errors.As(err, new(*NotVolumeError)) {
		t.Fatalf("part of a block: %v", err)
	}

	if locked() {
		t.Error("a refused attach left its lock")
	}
}
