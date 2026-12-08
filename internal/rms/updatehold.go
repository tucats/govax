package rms

import (
	"path/filepath"
	"strings"
)

// Holding a file for update (docs/planning/PHASE-155 - library updates.md).
//
// A program that updates a file by reading all of it, changing its copy,
// and writing the file back (LIBRARY changing a library) would lose another
// process's update made in between: each reads the old file, and the one
// that writes last wins. On VMS the program has the file open throughout,
// sharing it with no other writer, so a second updater's open fails with
// RMS$_FLK. govax's updaters read and write whole files instead, so they
// take a hold for the time between: while one process holds a file for
// update, another's HoldForUpdate of it is refused with a *LockedError.
//
// A hold names the file, not its file ID: RewriteRecordFile gives the file
// a new ID but keeps its name and version, so the hold outlives the
// rewrite. It names every version of the file at once, so that an update
// that writes a new version (LIBRARY/DATA) is covered too. It names the
// file as found, with its physical device (FileLocation.Physical), so that
// two logical names for one directory find the same hold. A host file's
// hold names its absolute path, in capitals (a host whose names ignore
// case has one file for two spellings of it).
//
// Only updaters take holds. A reader of the whole file (ReadRawFile)
// doesn't: what it reads is the file before an update or after it, never
// one in the middle, as RewriteRecordFile writes without giving the
// machine up.

// UpdateHold is a process's hold on a file for update (HoldForUpdate);
// Release lets it go.
type UpdateHold struct {
	t   *MountTable
	key string
}

// HoldForUpdate reads the file at loc, as ReadRawFile does, and holds it
// for update until the hold is released. A file another process holds is a
// *LockedError, naming the file found, and nothing is held.
//
// The read and the hold are one step (neither gives the machine up), so
// what the caller has read is the file it holds, and nobody else can change
// it until the caller lets it go.
func (s *Session) HoldForUpdate(loc FileLocation) (*UpdateHold, []byte, FileLocation, error) {
	data, found, err := s.ReadRawFile(loc)
	if err != nil {
		return nil, nil, found, err
	}

	key := updateKey(found)

	t := s.Mounts
	if t.updates[key] {
		return nil, nil, found, &LockedError{Name: found.Name}
	}

	if t.updates == nil {
		t.updates = map[string]bool{}
	}

	t.updates[key] = true

	return &UpdateHold{t: t, key: key}, data, found, nil
}

// Release lets the hold go. Releasing a nil hold, or one released before,
// does nothing.
func (h *UpdateHold) Release() {
	if h == nil || h.t == nil {
		return
	}

	delete(h.t.updates, h.key)
	h.t = nil
}

// Holds reports whether the hold is on the file at loc, as a reader found
// it: a caller that holds a file and reads it again (LIBRARY/DATA) needn't
// hold it twice.
func (h *UpdateHold) Holds(loc FileLocation) bool {
	return h != nil && h.t != nil && h.key == updateKey(loc)
}

// updateKey is the name a hold on the file found at loc is known by: its
// physical specification without its version, or a host file's absolute
// path, each in capitals.
func updateKey(loc FileLocation) string {
	if loc.Host {
		path, err := filepath.Abs(loc.Name)
		if err != nil {
			path = loc.Name
		}

		return "HOST:" + strings.ToUpper(filepath.Clean(path))
	}

	name := loc.Physical
	if name == "" {
		name = loc.Name
	}

	if i := strings.LastIndexByte(name, ';'); i >= 0 {
		name = name[:i]
	}

	return strings.ToUpper(name)
}
