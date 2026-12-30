package rms

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/tucats/govax/internal/hfs"
)

// This file is how RMS reads a host file that a command names as its
// input: COPY's /HOST source, LIBRARY's library and input files, MACRO's
// sources, LINK's objects, and anything else read through ReadRawFile or
// ReadRecordFile.
//
// A host name with no directory in it ("starlet.mlb") that isn't in the
// current directory is also looked for through Session.HostFallback. The
// console points that at its search-path resolver (internal/respath): the
// -path directories, then govax's embedded files (internal/bootdata), so
// that "LIBRARY/LIST starlet.mlb" finds govax's own STARLET.MLB with no
// copy of it on the host. A name with a directory in it means exactly
// that file, and is never looked for anywhere else.

// hostContext is the host file layer's context for the session's host
// files (internal/hfs): the system's table of host openers, the mount
// table's, so that a command's read or write of a host file and a
// program's open of it see each other (docs/planning/PHASE-156 - host file
// system library.md, D.14), HostFallback for a bare name, and the
// session's gate (MayUseHost). Locate asks the gate when it places a name
// on the host, and says so in its own words, so for a name it placed the
// context's question is answered yes; the context asks it too for a
// command that reaches the host without Locate (a look at whether a host
// file is there, a host search), so that none of them tells a process the
// gate refuses anything about the host (docs/planning/PHASE-186 - host
// lockdown.md, D.4).
func (s *Session) hostContext() *hfs.Context {
	c := &hfs.Context{Fallback: s.readHostFallback, MayUse: s.MayUseHost}

	if s.Mounts != nil {
		c.Openers = s.Mounts.HostOpeners()
	}

	return c
}

// HostContext is the host file layer's context for a command's own use of
// the host (a search, a look at a directory): the session's table of
// openers and its gate, with no fallback. A nil
// session's is a context of its own, with a table no one else sees.
func (s *Session) HostContext() *hfs.Context {
	if s == nil {
		return &hfs.Context{}
	}

	c := s.hostContext()
	c.Fallback = nil

	return c
}

// HostStat is the attributes of the host file or directory at path,
// through the host file layer. A failure of the host's is the host's own
// error, as RMS's callers have it (hostFailure).
func (s *Session) HostStat(path string) (hfs.Attributes, error) {
	a, err := s.HostContext().Stat(path)
	if err != nil {
		return a, hostFailure(path, err)
	}

	return a, nil
}

// ReadHostFile reads the host file at path whole, exactly that file, with
// no fallback for a bare name: LINK's shareable images beside a host
// library. The read is one of the file's openers, sharing reading, as
// ReadRawFile's is. A nil session reads outside any table.
func (s *Session) ReadHostFile(path string) ([]byte, error) {
	return readHostWith(s.HostContext(), path, ShareReaders)
}

// readHostFile reads the host file path whole, or, when it doesn't exist
// and path is a bare name, the file of that name HostFallback finds. A
// directory is an error. The read is one of the file's openers while it
// reads, asking to read and letting others do what share says: an opener
// that keeps it out (a program writing the file and sharing nothing) is a
// *LockedError, as for a volume file (readhold.go). If the fallback
// finds nothing either, the error is the one opening path gave.
func (s *Session) readHostFile(path string, share ReaderSharing) ([]byte, error) {
	return readHostWith(s.hostContext(), path, share)
}

// readHostLimited is readHostFile for a file that may hold limit bytes
// at most, if limit is not 0: a longer file is not read, and the error
// is a *TooLargeError (ReadRawFileUpTo).
func (s *Session) readHostLimited(path string, share ReaderSharing, limit int64) ([]byte, error) {
	return readHostUpTo(s.hostContext(), path, share, limit)
}

// readHostWith is readHostFile in the host context ctx.
func readHostWith(ctx *hfs.Context, path string, share ReaderSharing) ([]byte, error) {
	return readHostUpTo(ctx, path, share, 0)
}

// readHostUpTo is readHostWith with readHostLimited's limit.
func readHostUpTo(ctx *hfs.Context, path string, share ReaderSharing, limit int64) ([]byte, error) {
	if a, err := ctx.Stat(path); err == nil && a.Directory {
		return nil, &hfs.Error{Op: "open", Path: path, Status: hfs.StatusIsDir}
	}

	f, err := ctx.Open(path, hfs.ModeRead, hfs.Options{Share: share.hostOps(), ShareGiven: true})
	if err != nil {
		return nil, hostFailure(path, err)
	}

	defer func() { _ = f.Close() }()

	// The size is asked of the open file, so that it is the size of the
	// file that is read.
	if limit > 0 {
		size, err := f.Size()
		if err != nil {
			return nil, hostFailure(path, err)
		}

		if size > limit {
			return nil, &TooLargeError{Spec: path, Size: size, Limit: limit}
		}
	}

	data, err := f.ReadAll()
	if err != nil {
		return nil, hostFailure(path, err)
	}

	return data, nil
}

// writeHostFile writes data as the whole of the host file path. The new
// file replaces the old one when it's closed (hfs's ModeWrite), so a
// reader never sees it half written and a failure leaves the old one; it
// keeps the old one's permissions. Its claim among the openers is on the
// new file, so the old one's readers aren't in its way (D.8).
func (s *Session) writeHostFile(path string, data []byte) error {
	ctx := s.hostContext()

	f, err := ctx.Open(path, hfs.ModeWrite, hfs.Options{})
	if err != nil {
		return hostFailure(path, err)
	}

	if err := f.Write(data); err != nil {
		_ = f.Discard(ctx)

		return hostFailure(path, err)
	}

	return hostFailure(path, f.Close())
}

// hostFailure is the error for the host layer's failure err on the host
// file path: a file another opener keeps this one out of is a
// *LockedError, as a volume file's is; a failure of the host's is the
// host's own error, as RMS's callers have always had it (os.IsNotExist
// doesn't look inside an *hfs.Error); any other is err.
func hostFailure(path string, err error) error {
	var e *hfs.Error

	switch {
	case hfs.Status(err) == hfs.StatusFLK:
		return &LockedError{Name: path}
	case errors.As(err, &e) && e.Err != nil:
		return e.Err
	}

	return err
}

// readHostFallback looks for the bare name through HostFallback. Since a
// VMS file name has no case, and govax's embedded files are all in lower
// case, a name typed in upper case ("STARLET.MLB") is tried in lower case
// too.
func (s *Session) readHostFallback(name string) ([]byte, error) {
	if s.HostFallback == nil || name != filepath.Base(name) {
		return nil, fs.ErrNotExist
	}

	var err error

	for _, n := range []string{name, strings.ToLower(name)} {
		var data []byte
		if data, err = s.HostFallback(n); err == nil {
			return data, nil
		}
	}

	return nil, err
}

// FoldHostPath finds the host file or directory path names, ignoring
// case, and returns its path as the host spells it and true, or false
// when there is none. A VMS file name has no case, and DCL uppercases
// what it's given ("PAUSE :== $/home/me/pause.exe" names
// /HOME/ME/PAUSE.EXE), so a name that isn't there as spelled is matched,
// one component at a time, against what each directory holds. On a
// host whose file system ignores case (macOS's, as usually set up) the
// path is there as spelled; on one that doesn't (Linux's), this is what
// finds it. Where a directory holds more than one name that matches, the
// first in sorted order is taken.
func FoldHostPath(path string) (string, bool) {
	if _, err := os.Lstat(path); err == nil {
		return path, true
	}

	// Find the longest leading part of the path that exists as spelled,
	// then match each component after it.
	path = filepath.Clean(path)
	base := path
	var rest []string

	for {
		if _, err := os.Lstat(base); err == nil {
			break
		}

		parent := filepath.Dir(base)
		if parent == base {
			// Nothing of the path exists, not even its root: a relative
			// path's components are matched from the current directory.
			base = ""

			break
		}

		rest = append([]string{filepath.Base(base)}, rest...)
		base = parent
	}

	for _, name := range rest {
		dir := base
		if dir == "" {
			dir = "."
		}

		entries, err := os.ReadDir(dir)
		if err != nil {
			return "", false
		}

		found := ""

		for _, e := range entries {
			if strings.EqualFold(e.Name(), name) {
				found = e.Name()

				break
			}
		}

		if found == "" {
			return "", false
		}

		base = filepath.Join(base, found)
	}

	return base, true
}
