package rms

import "github.com/tucats/ods2/volume"

// A new file is its creator's while it is written (docs/planning/PHASE-155
// - library updates.md, decision 7).
//
// A command in Go that writes a whole file (MACRO's object, LINK's image,
// COPY's output, CREATE's, ...) makes the file first, putting it in its
// directory, and then writes its records or blocks. Writing a large file
// passes yield points (yield.go), where other processes run, and the new
// file, the name's highest version, is already there for them to find.
//
// On VMS the creator has the file open from its $CREATE to its $CLOSE, as
// an RMS opener asking to write and sharing nothing (FAC=PUT with no SHR,
// the File Applications guide's "SHARING NONE"), so meanwhile another
// process's open of it fails with RMS$_FLK. A whole-file writer here does
// the same: from just after it makes the file to its last block and
// attributes it holds an opener claim (FAC=PUT, SHR=NIL, sharing.go) and a
// file system access (Write, NoRead, NoWrite), the hold, and lets both go
// when the file is written. The hold is an ACPFile, the same kind of
// access an IO$_ACCESS or LBR$OPEN's hold makes, so RMS opens, IO$_ACCESS,
// LBR$OPEN, and HoldFile all find the file locked meanwhile.
//
// The records are written through the File the access holds, which is
// the one copy of the file's header every accessor shares: the header the
// last deaccess writes back is the one the writer wrote.
//
// A process deleted at a yield point unwinds its command through its
// defers, so each writer releases its hold with a defer. A file a writer
// gives up and deletes while it holds it is only marked for delete (ods2's
// delete-on-close), and goes at the hold's release.

// holdNewFile takes the creator's hold (see above) on f, a file just made
// on vol, which no one else can have accessed yet. vol is found in t's
// mount table for the opener claim, made for process pid; a volume not in
// it (or a nil t) gets the access alone. The caller writes f and then releases the hold
// (releaseNewFile).
func (t *MountTable) holdNewFile(vol *volume.Volume, f *volume.File, pid uint32) (*ACPFile, error) {
	mode := accessMode(facPut, shrNil)

	a, err := vol.AccessFile(f, mode)
	if err != nil {
		return nil, err
	}

	fid := fileIDFrom(f.Header.Fid)
	hold := &ACPFile{file: f, fid: fid, writable: true, access: a, usedAtAccess: f.UsedBlocks()}

	if t != nil {
		for device, m := range t.mounts {
			if m.Volume == vol {
				hold.mount = m
				hold.claim = t.claimOpen(device, fid, facPut, shrNil, pid)

				break
			}
		}
	}

	return hold, nil
}

// releaseNewFile lets the creator's hold go (Deaccess: the header written
// back, the opener claim released), keeping in *err the first error. A
// nil hold, or one already released, does nothing.
func releaseNewFile(hold *ACPFile, err *error) {
	if hold == nil {
		return
	}

	if rerr := hold.Deaccess(); rerr != nil && *err == nil {
		*err = rerr
	}
}

// dropRefusedOutput deletes the file fullName that a copy from a host file
// just made in dir, when its owner's disk quota refused its blocks as
// they were written (*err): the copy is reported refused at its open, as
// a volume file's is, and like it leaves no file behind. It runs after
// the creator's hold is let go.
func dropRefusedOutput(dir *volume.Directory, fullName string, version uint16, bm *volume.Bitmap, ib *volume.IndexBitmap, err *error) {
	if !OverQuota(*err) {
		return
	}

	if made, lookErr := createdVersion(dir, fullName, version); lookErr == nil {
		_ = volume.DeleteFile(dir, fullName, made, bm, ib)
	}
}
