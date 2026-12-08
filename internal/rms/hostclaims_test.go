package rms

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/hfs"
)

// The commands' host files among the system's host file openers
// (docs/planning/PHASE-156 - host file system library.md, subtask 7): a
// command's read of a host file, DCL's OPEN of one, and LIBRARY's hold on
// one are claims in the mount table's hfs.Openers, which a program's
// HFS$OPEN and EXE$OPEN use too, so each sees the others as a volume
// file's openers do.

// hostClaimFile is a host text file of two lines, for the tests below.
func hostClaimFile(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "claims.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	return path
}

// isLocked reports whether err is (or wraps) a *LockedError naming name.
func isLocked(err error, name string) bool {
	var locked *LockedError

	return errors.As(err, &locked) && locked.Name == name
}

// TestHostReadersAndAWriter: a program's open of a host file to write,
// sharing nothing (as EXE$OPEN's and HFS$OPEN's by default), refuses a
// command's read of it, TYPE's (sharing everything) and COPY's (sharing
// reading) alike, with RMS$_FLK; once it closes, both read. A writer that
// shares reading lets TYPE read and not COPY, whose reader doesn't share
// writing, as on a volume (readhold.go).
func TestHostReadersAndAWriter(t *testing.T) {
	s, _ := newCopyTestSession(t)
	path := hostClaimFile(t)
	loc := FileLocation{Host: true, Name: path}

	typeRead := func() error {
		_, _, err := s.ReadRecordFileWith(loc, TextRecords, ShareAll)

		return err
	}

	copyRead := func() error {
		_, err := s.Copy(path, true, "OUT.TXT", false, CopyOptions{})

		return err
	}

	writer, err := s.Mounts.HostOpeners().Claim(path, hfs.OpPut, 0)
	if err != nil {
		t.Fatal(err)
	}

	if err := typeRead(); !isLocked(err, path) {
		t.Errorf("TYPE of a file a program writes: %v, want RMS$_FLK", err)
	}

	if err := copyRead(); !isLocked(err, path) {
		t.Errorf("COPY of a file a program writes: %v, want RMS$_FLK", err)
	}

	if _, _, err := s.ReadRawFile(loc); !isLocked(err, path) {
		t.Errorf("a whole-file read of a file a program writes: %v, want RMS$_FLK", err)
	}

	writer.Release()

	if err := typeRead(); err != nil {
		t.Errorf("TYPE once the writer closed: %v", err)
	}

	if err := copyRead(); err != nil {
		t.Errorf("COPY once the writer closed: %v", err)
	}

	sharing, err := s.Mounts.HostOpeners().Claim(path, hfs.OpPut, hfs.OpGet)
	if err != nil {
		t.Fatal(err)
	}
	defer sharing.Release()

	if err := typeRead(); err != nil {
		t.Errorf("TYPE of a file a writer shares reading: %v", err)
	}

	if _, _, err := s.ReadRawFile(loc); !isLocked(err, path) {
		t.Errorf("a reader sharing only reading, of a file a program writes: %v, want RMS$_FLK", err)
	}

	if n := s.Mounts.HostOpeners().Count(); n != 1 {
		t.Errorf("%d host files have openers after the reads, want 1 (the writer's)", n)
	}
}

// TestHostWriteReplacesAroundReaders: a command's write of a host file
// replaces it at the end, its claim on the new file (D.8), so a program
// reading the old one isn't in its way and keeps reading what it had.
func TestHostWriteReplacesAroundReaders(t *testing.T) {
	s := NewSession(NewMountTable())
	path := hostClaimFile(t)
	loc := FileLocation{Host: true, Name: path}

	reader, err := s.Mounts.HostOpeners().Claim(path, hfs.OpGet, hfs.OpGet)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Release()

	if _, err := s.RewriteRecordFile(loc, TextRecords, [][]byte{[]byte("three")}); err != nil {
		t.Fatalf("rewriting a file a program reads: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil || string(data) != "three"+hostLineEnd {
		t.Errorf("the file holds %q, %v", data, err)
	}
}

// TestDCLOpenOfAHostFile: DCL's OPEN of a host file is one of its openers.
// OPEN/WRITE (no /SHARE) keeps every reader out; OPEN/READ/SHARE=READ
// lets readers in, and keeps another OPEN/WRITE out; a program's write
// refuses OPEN/READ.
func TestDCLOpenOfAHostFile(t *testing.T) {
	s := NewSession(NewMountTable())
	path := hostClaimFile(t)
	loc := FileLocation{Host: true, Name: path}

	w, err := s.OpenDCLFile(loc, DCLAccess{Write: true, Read: true})
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := s.ReadRecordFileWith(loc, TextRecords, ShareAll); !isLocked(err, path) {
		t.Errorf("TYPE of a file OPEN/READ/WRITE has: %v, want RMS$_FLK", err)
	}

	if _, err := s.OpenDCLFile(loc, DCLAccess{Read: true}); !isStatus(err, rmsFileLocked) {
		t.Errorf("OPEN/READ of a file OPEN/READ/WRITE has: %v, want RMS$_FLK", err)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	r, err := s.OpenDCLFile(loc, DCLAccess{Read: true, ShareRead: true})
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := s.ReadRawFile(loc); err != nil {
		t.Errorf("a reader of a file OPEN/READ/SHARE=READ has: %v", err)
	}

	if _, err := s.OpenDCLFile(loc, DCLAccess{Append: true}); !isStatus(err, rmsFileLocked) {
		t.Errorf("OPEN/APPEND of a file OPEN/READ has: %v, want RMS$_FLK", err)
	}

	_ = r.Close()

	program, err := s.Mounts.HostOpeners().Claim(path, hfs.OpPut, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer program.Release()

	if _, err := s.OpenDCLFile(loc, DCLAccess{Read: true}); !isStatus(err, rmsFileLocked) {
		t.Errorf("OPEN/READ of a file a program writes: %v, want RMS$_FLK", err)
	}
}

// TestHostUpdateHold: LIBRARY's hold on a host library is a claim that
// shares nothing. A second hold, a reader's ReadShared, and a program's
// open are refused, and the wait tests say so; the holder reads the file
// through its hold. A program's open to read keeps the hold out, and lets
// other readers in.
func TestHostUpdateHold(t *testing.T) {
	s := NewSession(NewMountTable())
	path := hostClaimFile(t)
	loc := FileLocation{Host: true, Name: path}

	hold, data, found, err := s.HoldForUpdate(loc)
	if err != nil || string(data) != "one\ntwo\n" || found.Name != path {
		t.Fatalf("HoldForUpdate = %q at %q, %v", data, found.Name, err)
	}

	if _, err := s.HoldHostFile(loc); !isLocked(err, path) {
		t.Errorf("a second hold: %v, want RMS$_FLK", err)
	}

	if _, _, err := s.ReadShared(loc); !isLocked(err, path) {
		t.Errorf("ReadShared of a held file: %v, want RMS$_FLK", err)
	}

	if s.HoldFree(loc) || s.ReadFree(loc) {
		t.Error("a held file is free to hold or read")
	}

	if _, err := s.Mounts.HostOpeners().Claim(path, hfs.OpGet, hfs.OpGet); hfs.Status(err) != hfs.StatusFLK {
		t.Errorf("a program's open of a held file: %v, want RMS$_FLK", err)
	}

	if got, ok, err := hold.Read(); !ok || err != nil || string(got) != "one\ntwo\n" {
		t.Errorf("the holder's read = %q, %v, %v", got, ok, err)
	}

	if !hold.Holds(path) {
		t.Error("the hold doesn't hold its file")
	}

	hold.Release()

	if hold.Holds(path) || !s.HoldFree(loc) || !s.ReadFree(loc) {
		t.Error("a released hold still holds")
	}

	program, err := s.Mounts.HostOpeners().Claim(path, hfs.OpGet, hfs.OpGet)
	if err != nil {
		t.Fatal(err)
	}
	defer program.Release()

	if _, err := s.HoldHostFile(loc); !isLocked(err, path) {
		t.Errorf("a hold of a file a program reads: %v, want RMS$_FLK", err)
	}

	if !s.ReadFree(loc) || s.HoldFree(loc) {
		t.Error("a file a program reads: want free to read, not to hold")
	}
}

// TestHostSaveSetSharing (subtask 8): BACKUP's read of a host save set is
// one of its openers, reading and sharing reading as a volume save set's
// is: a program writing it keeps BACKUP out (RMS$_FLK), and while BACKUP
// reads, a writer is kept out and a reader isn't.
func TestHostSaveSetSharing(t *testing.T) {
	s := NewSession(NewMountTable())
	path := hostClaimFile(t)
	loc := FileLocation{Host: true, Name: path}
	openers := s.Mounts.HostOpeners()

	writer, err := openers.Claim(path, hfs.OpPut, 0)
	if err != nil {
		t.Fatal(err)
	}

	var fe *DCLFileError
	if _, err := s.OpenSaveSet(loc); !errors.As(err, &fe) || fe.Status != rmsFileLocked {
		t.Errorf("a save set a program writes: %v, want RMS$_FLK", err)
	}

	writer.Release()

	set, err := s.OpenSaveSet(loc)
	if err != nil {
		t.Fatal(err)
	}

	if set.Size != 8 {
		t.Errorf("Size = %d, want 8", set.Size)
	}

	if _, err := openers.Claim(path, hfs.OpPut, hfs.OpGet|hfs.OpPut); hfs.Status(err) != hfs.StatusFLK {
		t.Errorf("a writer while BACKUP reads: %v, want RMS$_FLK", err)
	}

	reader, err := openers.Claim(path, hfs.OpGet, hfs.OpGet)
	if err != nil {
		t.Errorf("a reader while BACKUP reads: %v", err)
	} else {
		reader.Release()
	}

	if err := set.Close(); err != nil {
		t.Fatal(err)
	}

	if openers.Count() != 0 {
		t.Errorf("%d openers left after Close", openers.Count())
	}
}

// TestCopyToHostReplaces (subtask 8): COPY's host output is written whole
// through hfs and replaces the old file at once, so a program reading the
// old one isn't in its way.
func TestCopyToHostReplaces(t *testing.T) {
	s, _ := newCopyTestSession(t)
	path := hostClaimFile(t)

	reader, err := s.Mounts.HostOpeners().Claim(path, hfs.OpGet, hfs.OpGet)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Release()

	if _, err := s.Copy("FOO.TXT", false, path, true, CopyOptions{}); err != nil {
		t.Fatalf("COPY over a file a program reads: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if string(got) == "one\ntwo\n" {
		t.Error("the copy didn't replace the old file")
	}
}

// TestReadHostFileAndStat (subtask 8): ReadHostFile reads exactly the
// path, with no fallback for a bare name, as ReadRawFile's host read
// has; HostStat says what's there, a missing file the host's own error.
func TestReadHostFileAndStat(t *testing.T) {
	s := NewSession(NewMountTable())
	s.HostFallback = func(string) ([]byte, error) { return []byte("fallback\n"), nil }

	const bare = "NO-SUCH-HOST-FILE-156.TXT"

	if _, err := s.ReadHostFile(bare); !os.IsNotExist(err) {
		t.Errorf("ReadHostFile of a bare name not there: %v, want not found", err)
	}

	if data, _, err := s.ReadRawFile(FileLocation{Host: true, Name: bare}); err != nil || string(data) != "fallback\n" {
		t.Errorf("ReadRawFile of it = %q, %v; want the fallback", data, err)
	}

	path := hostClaimFile(t)

	if data, err := s.ReadHostFile(path); err != nil || string(data) != "one\ntwo\n" {
		t.Errorf("ReadHostFile = %q, %v", data, err)
	}

	if a, err := s.HostStat(filepath.Dir(path)); err != nil || !a.Directory {
		t.Errorf("HostStat of a directory = %+v, %v", a, err)
	}

	if a, err := s.HostStat(path); err != nil || a.Directory || a.Size != 8 {
		t.Errorf("HostStat of a file = %+v, %v", a, err)
	}

	if _, err := s.HostStat(path + ".gone"); !os.IsNotExist(err) {
		t.Errorf("HostStat of a missing file: %v, want not found", err)
	}

	var nilSession *Session
	if _, err := nilSession.HostStat(path); err != nil {
		t.Errorf("HostStat with no session: %v", err)
	}
}
