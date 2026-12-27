package rms

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
	"github.com/tucats/ods2/volume"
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

	// The container as a crash now would leave it: a copy, since the
	// mounted one is locked.
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	path = filepath.Join(t.TempDir(), "crashed.dsk")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}

	r, err := AnalyzeContainer(path, anldisk.Options{Now: vmstime.FromTime(vmstime.VMSTime(0).Time().AddDate(300, 0, 0))})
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

// crashedVolume mounts a new volume as DUA0, writes a file A.TXT on it
// through RMS (everything flushed), then lets cut do part of an operation
// through ods2 directly, its bitmap changes left in memory as a crash
// would leave them, and returns a copy of the container as it then stands
// on disk: the volume after the crash.
func crashedVolume(t *testing.T, cut func(vol *volume.Volume, bm *volume.Bitmap, ib *volume.IndexBitmap) error) string {
	t.Helper()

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

	f, err := s.OpenDCLFile(FileLocation{Name: "A.TXT"}, DCLAccess{Write: true})
	if err != nil {
		t.Fatalf("OpenDCLFile(A.TXT, /WRITE): %v", err)
	}

	for range 40 {
		if sts := f.Put([]byte(strings.Repeat("text ", 20))); sts != rmsNormal {
			t.Fatalf("Put = %08X", sts)
		}
	}

	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	vol, _ := mounts.Lookup("DUA0")

	bm, ib, err := deviceBitmaps(vol.Devices[0])
	if err != nil {
		t.Fatal(err)
	}

	if err := cut(vol, bm, ib); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	crashed := filepath.Join(t.TempDir(), "crashed.dsk")
	if err := os.WriteFile(crashed, data, 0o600); err != nil {
		t.Fatal(err)
	}

	return crashed
}

// TestCrashRepaired: an operation cut short by a crash leaves damage that
// ANALYZE/DISK_STRUCTURE/REPAIR (the host command's path) mends, so that
// the volume scans clean afterwards (Phase 163, subtask 6). A delete whose
// frees never reached the disk leaves its header's slot marked in use and
// its blocks allocated; a create whose directory entry was never made
// leaves a lost file, which goes to [SYSLOST].
func TestCrashRepaired(t *testing.T) {
	now := vmstime.FromTime(vmstime.VMSTime(0).Time().AddDate(300, 0, 0))

	for _, tc := range []struct {
		name    string
		cut     func(vol *volume.Volume, bm *volume.Bitmap, ib *volume.IndexBitmap) error
		finds   []string
		syslost string
	}{
		{"delete", func(vol *volume.Volume, bm *volume.Bitmap, ib *volume.IndexBitmap) error {
			mfd, err := vol.OpenDirectory(ondisk.MasterFileDirectoryFid)
			if err != nil {
				return err
			}

			return volume.DeleteFile(mfd, "A.TXT", 1, bm, ib)
		}, []string{"BADHEADER", "ALLOCCLR", "FREESPADRIFT"}, ""},
		{"create", func(vol *volume.Volume, _ *volume.Bitmap, ib *volume.IndexBitmap) error {
			_, err := volume.CreateHeader(vol.Devices[0], ib, volume.NewFileHeader{
				Name: "B.TXT", Version: 1, Directory: ondisk.MasterFileDirectoryFid,
				RecordAttributes: ondisk.RecAttr{Format: ondisk.RecordFormatVariable},
			})

			return err
		}, []string{"LOSTHEADER"}, "B.TXT;1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := crashedVolume(t, tc.cut)

			before, err := AnalyzeContainer(path, anldisk.Options{Now: now})
			if err != nil {
				t.Fatal(err)
			}

			var found []string

			for _, f := range before.Findings[1:] { // after OPENQUOTA
				found = append(found, f.Ident)
			}

			if !slices.Equal(found, tc.finds) {
				t.Errorf("after the crash: %v, want %v", found, tc.finds)
			}

			if _, failed, err := RepairContainer(path, anldisk.Options{Now: now}); err != nil || len(failed) > 0 {
				t.Fatalf("RepairContainer: %v %v", failed, err)
			}

			after, err := AnalyzeContainer(path, anldisk.Options{Now: now})
			if err != nil {
				t.Fatal(err)
			}

			if len(after.Findings) != 1 {
				t.Errorf("after the repair: %+v", after.Findings)
			}

			for _, f := range after.Files {
				if f.Name == tc.syslost && f.Directory != "[SYSLOST]" {
					t.Errorf("%s is in %q, not [SYSLOST]", f.Name, f.Directory)
				}
			}
		})
	}
}
