package hfs

import (
	"io/fs"
	"os"
)

// Host file sharing (docs/planning/PHASE-49 - record updates and locks.md,
// subtask 11, moved here from internal/rms in Phase 156): the arbitration RMS
// applies to a volume's files, for the host files programs open. The rule is
// the File Applications guide's per-operation one (section 7.1.2, Tables 7-3
// and 7-4): an open asks for the record operations its access names and lets
// others do those its sharing names, and may join the file's other
// openers only if each allows the other's; otherwise RMS$_FLK. A host
// file has no file ID, so a file is known by its identity on the host
// (os.SameFile: the same device and inode, whatever path named it).
//
// Only govax's own opens take part (HFSRTL's, EXE$OPEN's, and RMS's for
// the commands: their whole-file reads and writes, DCL's OPEN, and
// LIBRARY's hold on a library it changes); the host's programs aren't
// arbitrated.

// Ops is a set of record operations, for an opener's access or its
// sharing. The bits are RMS's (internal/rms's opSet), so RMS converts
// FAB$B_FAC and FAB$B_SHR to them by a cast.
type Ops uint8

// The record operations.
const (
	OpGet Ops = 1 << iota // read
	OpPut                 // write (a new record, or bytes and blocks)
	OpUpd                 // update in place
	OpDel                 // delete a record

	OpWrites = OpPut | OpUpd | OpDel
	OpAll    = OpGet | OpWrites
)

// opener is one open of a file: what it does and what it lets others do.
type opener struct {
	access, share Ops
}

// compatible reports whether openers a and b may have one file open
// together (the guide's tables, each way).
func (a opener) compatible(b opener) bool {
	return a.access&^b.share == 0 && b.access&^a.share == 0
}

// mayDelete reports whether a file open by o may be deleted or renamed:
// as Phase 155 has DELETE of a volume file (decision 11, after VMS 7.3's
// FILNOTDEL over RMS$_FLK), not while o writes it or shares nothing with
// readers; a reader that shares reading keeps what it has (the host's
// unlink leaves an open file readable, as ods2's delete-on-close does).
func (a opener) mayDelete() bool {
	return a.access&OpWrites == 0 && a.share&OpGet != 0
}

// Openers is the list of host files open through this package, with
// each one's openers. Its zero value is ready to use.
// Like RMS's MountTable, it is system state and needs no locking: one
// goroutine runs every process.
type Openers struct {
	files []*openFile
}

// openFile is one host file with openers.
type openFile struct {
	info    fs.FileInfo
	openers []*opener
}

// Claim is one open's place among a host file's openers; Release takes it
// out.
type Claim struct {
	t *Openers
	f *openFile
	o *opener
}

// DefaultSharing is the sharing an open with access asks for when it names
// none, as RMS's FAB$B_SHR of 0 does: a reader shares reading, an opener
// that writes shares nothing.
func DefaultSharing(access Ops) Ops {
	if access&OpWrites != 0 {
		return 0
	}

	return OpGet
}

// Claim asks to open the host file at path with access and share. It is
// made before the file is opened, so a refused open changes nothing (a
// truncating open doesn't truncate): an *Error with RMS$_FLK. A file that
// doesn't exist yet can't conflict: the claim is attached to it once it's
// open (Attach). Access always includes reading when it includes any
// write, and sharing any write includes sharing reading, as RMS's do.
func (t *Openers) Claim(path string, access, share Ops) (*Claim, error) {
	if access&OpWrites != 0 {
		access |= OpGet
	}

	if share&OpWrites != 0 {
		share |= OpGet
	}

	c := &Claim{t: t, o: &opener{access: access, share: share}}

	info, err := os.Stat(path)
	if err != nil {
		return c, nil
	}

	f := t.find(info)
	if f != nil {
		for _, other := range f.openers {
			if !c.o.compatible(*other) {
				return nil, fail("open", path, StatusFLK)
			}
		}
	}

	c.attach(f, info)

	return c, nil
}

// Attach records the claim against the file now open as file, if Claim
// couldn't (the open created it).
func (c *Claim) Attach(file *os.File) {
	if c == nil || c.f != nil || c.o == nil {
		return
	}

	if info, err := file.Stat(); err == nil {
		c.attach(c.t.find(info), info)
	}
}

// attach adds the claim's opener to f, or to a new entry for the file
// info describes if f is nil.
func (c *Claim) attach(f *openFile, info fs.FileInfo) {
	if f == nil {
		f = &openFile{info: info}
		c.t.files = append(c.t.files, f)
	}

	f.openers = append(f.openers, c.o)
	c.f = f
}

// find returns the entry for the file info describes, or nil.
func (t *Openers) find(info fs.FileInfo) *openFile {
	for _, f := range t.files {
		if os.SameFile(f.info, info) {
			return f
		}
	}

	return nil
}

// Release takes the claim out of its file's openers (at close); the file
// leaves the list with its last opener. Releasing again, or a nil claim,
// does nothing.
func (c *Claim) Release() {
	if c == nil || c.f == nil {
		return
	}

	f := c.f
	c.f = nil

	for i, o := range f.openers {
		if o == c.o {
			f.openers = append(f.openers[:i], f.openers[i+1:]...)

			break
		}
	}

	if len(f.openers) > 0 {
		return
	}

	for i, other := range c.t.files {
		if other == f {
			c.t.files = append(c.t.files[:i], c.t.files[i+1:]...)

			break
		}
	}
}

// MayDelete reports whether the host file at path may be deleted or
// renamed now: no opener writes it or keeps readers out (opener's
// mayDelete). A file that isn't there, or a nil table, may.
func (t *Openers) MayDelete(path string) bool {
	if t == nil {
		return true
	}

	info, err := os.Stat(path)
	if err != nil {
		return true
	}

	f := t.find(info)
	if f == nil {
		return true
	}

	for _, o := range f.openers {
		if !o.mayDelete() {
			return false
		}
	}

	return true
}

// Count reports how many host files have openers (for tests and
// displays).
func (t *Openers) Count() int { return len(t.files) }
