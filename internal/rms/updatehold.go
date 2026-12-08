package rms

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
)

// Holding a file for update (docs/planning/PHASE-155 - library updates.md).
//
// A program that updates a file by reading all of it, changing its copy,
// and writing the file back (LIBRARY changing a library) would lose another
// process's update made in between: each reads the old file, and the one
// that writes last wins. On VMS the program has the file open throughout,
// sharing it with nobody, so a second updater's open waits or fails with
// RMS$_FLK. govax's updaters read and write whole files instead, so they
// hold the file for the time between.
//
// A volume file is held as the LBR$ routines hold a library they update
// (HoldFile): an access that lets nobody else read or write it, so that
// another updater's hold, an LBR$OPEN of it, and an RMS open of it conflict
// with it. A host file has no such access, so its hold is by name, in the
// mount table, which every process's session shares: its absolute path, in
// capitals (a host whose names ignore case has one file for two spellings
// of it). Only govax's updaters take a host file's hold.
//
// A volume file's access is on the file's ID, which RewriteRecordFile
// changes, so the holder lets its hold go just before it writes the file
// (Release, then the rewrite), as LBR$CLOSE does. Neither gives the machine
// up, so no other process runs in between. RewriteRecordFile writes
// without giving the machine up, so a reader of the whole file
// (ReadRawFile) reads it before an update or after it, never in the
// middle. A reader of a library reads it as VMS's LBR$OPEN to read would
// open it (ReadShared): while another process holds it to update, the
// read is refused, and the reader waits its turn as an updater does (VMS
// 7.1's LINK waited for a library LBR$OPEN held to update:
// testdata/lbr155, case H05). It takes no hold of its own, since what it
// read is its own copy.

// UpdateHold is a process's hold on a file for update (HoldForUpdate,
// HoldHostFile); Release lets it go.
type UpdateHold struct {
	name string   // the file held, as found
	acp  *ACPFile // a volume file's access
	t    *MountTable
	key  string // a host file's name in t.updates
}

// HoldForUpdate reads the file at loc, as ReadRawFile does, and holds it
// for update until the hold is released. A file another opener has (a
// process's hold, an LBR$ routine's, an RMS open) is a *LockedError, naming
// the file found, and nothing is held.
//
// The read and the hold are one step (neither gives the machine up), so
// what the caller has read is the file it holds, and nobody else can change
// it until the caller lets it go.
func (s *Session) HoldForUpdate(loc FileLocation) (*UpdateHold, []byte, FileLocation, error) {
	data, found, err := s.ReadRawFile(loc)
	if err != nil {
		return nil, nil, found, err
	}

	if found.Host {
		h, err := s.HoldHostFile(found)
		if err != nil {
			return nil, nil, found, err
		}

		return h, data, found, nil
	}

	f, err := s.HoldFile(found, true)
	if errors.Is(err, ErrACPAccessConflict) {
		return nil, nil, found, &LockedError{Name: found.Name}
	} else if err != nil {
		return nil, nil, found, err
	}

	return &UpdateHold{name: found.Name, acp: f}, data, found, nil
}

// HoldHostFile holds the host file at loc for update, by name: a file
// another process holds is a *LockedError.
func (s *Session) HoldHostFile(loc FileLocation) (*UpdateHold, error) {
	key := hostUpdateKey(loc.Name)

	t := s.Mounts
	if t.updates[key] {
		return nil, &LockedError{Name: loc.Name}
	}

	if t.updates == nil {
		t.updates = map[string]bool{}
	}

	t.updates[key] = true

	return &UpdateHold{name: loc.Name, t: t, key: key}, nil
}

// HoldFree reports whether a hold for update on the file found at loc
// could be taken now: no other opener's hold or access conflicts. It
// changes nothing, for a wait's test (a LIBRARY waiting for another
// process's hold to go). A file that can't be held for another reason is
// free, so that the holder's next try reports why.
func (s *Session) HoldFree(loc FileLocation) bool {
	if loc.Host {
		return !s.Mounts.updates[hostUpdateKey(loc.Name)]
	}

	f, err := s.HoldFile(loc, true)
	if err != nil {
		return !errors.Is(err, ErrACPAccessConflict)
	}

	_ = f.Deaccess()

	return true
}

// Read reads the file the hold holds, through it, for its holder: a
// reader's open of it would be refused by the hold itself, which lets no
// one else read it (decision 10: the same process is another opener).
// ok is false for a host file's hold, which keeps no reader out, so its
// holder reads the file as anyone does.
func (h *UpdateHold) Read() (data []byte, ok bool, err error) {
	if h == nil || h.acp == nil {
		return nil, false, nil
	}

	var buf bytes.Buffer
	if err := copyRawTo(&buf, h.acp.file); err != nil {
		return nil, true, err
	}

	return buf.Bytes(), true, nil
}

// Release lets the hold go. Releasing a nil hold, or one released before,
// does nothing.
func (h *UpdateHold) Release() {
	if h == nil {
		return
	}

	if h.acp != nil {
		_ = h.acp.Deaccess()
		h.acp = nil
	}

	if h.t != nil {
		delete(h.t.updates, h.key)
		h.t = nil
	}
}

// Holds reports whether the hold, not yet released, is on the file named
// name, as a *LockedError or a reader names it.
func (h *UpdateHold) Holds(name string) bool {
	return h != nil && (h.acp != nil || h.t != nil) && strings.EqualFold(h.name, name)
}

// hostUpdateKey is the name a hold on the host file at path is known by:
// its absolute path, in capitals.
func hostUpdateKey(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}

	return strings.ToUpper(filepath.Clean(path))
}

// ReadShared reads the file at loc, as ReadRawFile does, unless another
// process holds it to update or has it open to write: then it is a
// *LockedError, naming the file found, and nothing is returned. It is a
// reader's open of a library as LBR$OPEN to read makes one, which shares
// the file with other readers and no writer: ReadRawFile's own
// (readhold.go). A host file is refused while a process holds it
// (HoldHostFile).
func (s *Session) ReadShared(loc FileLocation) ([]byte, FileLocation, error) {
	data, found, err := s.ReadRawFile(loc)
	if err != nil {
		return nil, found, err
	}

	if found.Host && !s.ReadFree(found) {
		return nil, found, &LockedError{Name: found.Name}
	}

	return data, found, nil
}

// ReadFree reports whether the file found at loc may be read now as
// ReadShared reads it: no other opener has it to write. It changes
// nothing, for a reader's wait. A file that can't be held to read for
// another reason is free, so that the reader's next try reports why.
func (s *Session) ReadFree(loc FileLocation) bool {
	if loc.Host {
		return !s.Mounts.updates[hostUpdateKey(loc.Name)]
	}

	f, err := s.HoldFile(loc, false)
	if err != nil {
		return !errors.Is(err, ErrACPAccessConflict)
	}

	_ = f.Deaccess()

	return true
}
