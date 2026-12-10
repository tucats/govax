package rms

import (
	"strings"
	"testing"

	"github.com/tucats/ods2/vmstime"
)

// TestOpenFileExtensionOnDisk: a file left open for write, grown by its
// writes past several extensions, has its blocks marked allocated on the
// volume itself, not only in the bitmap held in memory, so a crash while
// it is open (a batch job's log file, say) leaves no blocks it uses
// marked free, and its header's slot is marked in use (Phase 163's
// crash-safety finding; ods2 v0.1.36). The volume is scanned as a
// container, from disk, with nothing flushed.
func TestOpenFileExtensionOnDisk(t *testing.T) {
	mounts := NewMountTable()
	path := newTestVolumeFile(t, "CRASH")

	if err := mounts.Mount("DUA0", path, true); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	t.Cleanup(func() { _ = mounts.DismountAll() })

	s := NewSession(mounts)
	if err := s.SetDefault("DUA0:"); err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	f, err := s.OpenDCLFile(FileLocation{Name: "RUN.LOG"}, DCLAccess{Write: true})
	if err != nil {
		t.Fatalf("OpenDCLFile(RUN.LOG, /WRITE): %v", err)
	}

	t.Cleanup(func() { _ = f.Close() })

	record := []byte(strings.Repeat("a line of a batch job's log ", 3))
	for range 200 {
		if sts := f.Put(record); sts != rmsNormal {
			t.Fatalf("Put = %08X", sts)
		}
	}

	r, err := AnalyzeContainer(path, vmstime.FromTime(vmstime.VMSTime(0).Time().AddDate(300, 0, 0)))
	if err != nil {
		t.Fatal(err)
	}

	// The file must have grown while open, or the test proves nothing.
	grown := false

	for _, file := range r.Files {
		if file.Name == "RUN.LOG;1" && file.Allocated >= 10 {
			grown = true
		}
	}

	if !grown {
		t.Fatalf("RUN.LOG;1 didn't grow to 10 blocks while open: %+v", r.Files)
	}

	// ALLOCSET: blocks the file maps, marked free. BADDIRENT: its header's
	// slot marked free, so its directory entry names no file.
	for _, finding := range r.Findings {
		switch finding.Ident {
		case "ALLOCSET", "BADDIRENT":
			t.Errorf("the open file isn't recorded on disk: %s", finding.Message())
		}
	}
}
