package rms

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestHoldForUpdate checks a hold on a volume file: another process's hold
// of the file, any version of it, is refused until it's released; another
// file isn't; and the hold outlives a rewrite, which gives the file a new
// file ID.
func TestHoldForUpdate(t *testing.T) {
	t.Parallel()

	s, _ := newCopyTestSession(t)

	other := NewSession(s.Mounts)
	if err := other.SetDefault("DUA0:"); err != nil {
		t.Fatal(err)
	}

	hold, data, found, err := s.HoldForUpdate(FileLocation{Name: "DUP.TXT"})
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(data, []byte("version two")) || !hold.Holds(found) {
		t.Fatalf("read %q from %s", data, found.Name)
	}

	for _, name := range []string{"DUP.TXT", "DUP.TXT;1", "[000000]dup.txt;2"} {
		var locked *LockedError
		if _, _, _, err := other.HoldForUpdate(FileLocation{Name: name}); !errors.As(err, &locked) {
			t.Errorf("%s: got %v, want a LockedError", name, err)
		}
	}

	foo, _, _, err := other.HoldForUpdate(FileLocation{Name: "FOO.TXT"})
	if err != nil {
		t.Fatalf("FOO.TXT: %v", err)
	}

	foo.Release()

	if _, err := s.RewriteRecordFile(found, TextRecords, [][]byte{[]byte("version three")}); err != nil {
		t.Fatal(err)
	}

	if _, _, _, err := other.HoldForUpdate(FileLocation{Name: "DUP.TXT"}); err == nil {
		t.Fatal("the hold didn't outlive the rewrite")
	}

	hold.Release()
	hold.Release()

	again, data, _, err := other.HoldForUpdate(FileLocation{Name: "DUP.TXT"})
	if err != nil || !bytes.Contains(data, []byte("version three")) {
		t.Fatalf("after the release: %v %q", err, data)
	}

	again.Release()
}

// TestHoldForUpdateHost checks a hold on a host file, by its path.
func TestHoldForUpdateHost(t *testing.T) {
	t.Parallel()

	s := NewSession(NewMountTable())
	path := filepath.Join(t.TempDir(), "LIB.TLB")

	if err := os.WriteFile(path, make([]byte, 512), 0o600); err != nil {
		t.Fatal(err)
	}

	hold, _, _, err := s.HoldForUpdate(FileLocation{Host: true, Name: path})
	if err != nil {
		t.Fatal(err)
	}

	other := NewSession(s.Mounts)

	var locked *LockedError
	if _, _, _, err := other.HoldForUpdate(FileLocation{Host: true, Name: path}); !errors.As(err, &locked) {
		t.Fatalf("got %v, want a LockedError", err)
	}

	hold.Release()

	if h, _, _, err := other.HoldForUpdate(FileLocation{Host: true, Name: path}); err != nil {
		t.Fatal(err)
	} else {
		h.Release()
	}
}

// TestRewriteDoesNotYield checks that RewriteRecordFile gives the machine
// up at none of its steps, however many records it writes, so that no
// other process finds the file missing or half written.
func TestRewriteDoesNotYield(t *testing.T) {
	t.Parallel()

	s, _ := newCopyTestSession(t)

	yields := 0
	defer s.Yielding(func() bool { yields++; return true })()

	records := make([][]byte, 4*yieldBlocks)
	for i := range records {
		records[i] = []byte("a record")
	}

	if _, err := s.RewriteRecordFile(FileLocation{Name: "DUA0:[000000]FOO.TXT;1"}, TextRecords, records); err != nil {
		t.Fatal(err)
	}

	if yields != 0 {
		t.Errorf("the rewrite gave the machine up %d times", yields)
	}

	// The session's yield point is back afterwards.
	if !s.yieldPoint() {
		t.Error("the session's yield point wasn't restored")
	}
}
