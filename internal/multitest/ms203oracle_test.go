package multitest_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/tapehost"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// ms203Dir is the tapes milestone's probe directory.
var ms203Dir = filepath.Join("..", "..", "testdata", "ms203")

// ms203Start is when govax's clock starts for the probe's run: a time
// of the day the probe was written, until VMS's run gives its own.
var ms203Start = time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local)

// TestMS203Oracle runs the tapes milestone, testdata/ms203
// (docs/planning/PHASE-203 - tapes milestone.md, Decision 1), at govax:
// a multiuser system named as the VAX is. Every case must run through,
// and the reels govax wrote are read on the host as tapes VMS would
// read (internal/tapehost): FILES holds the files F01 and F02 copied to
// it, the same bytes, and GOVAX, mounted read-only, comes back as the
// fixture went in.
//
// The author's run at VMS 7.1 is to come (subtask 4's hand-off); its
// capture and reels, in vax/, are subtask 8's.
//
// With MS203_DUMP naming a file, govax's capture is written there; with
// MS203_KEEP naming a directory, the disks and reels govax's run brought
// back are copied there.
func TestMS203Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := newRMS200bSystem(t)
	s.C.RTL.System.Clock = clockFrom(ms203Start)

	fetched := t.TempDir()
	res, _ := s.RunProbeSelecting(filepath.Join(ms203Dir, "ms203.probe"), fetched,
		termscript.Selection{Cases: os.Getenv("MS203_ONLY")})

	if dump := os.Getenv("MS203_DUMP"); dump != "" {
		if err := os.WriteFile(dump, []byte(res.Capture), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for _, f := range res.Failures {
		t.Errorf("the probe's failure: %+v", f)
	}

	if keep := os.Getenv("MS203_KEEP"); keep != "" {
		reels, _ := filepath.Glob(filepath.Join(fetched, "vax", "*"))
		for _, reel := range reels {
			if b, err := os.ReadFile(reel); err == nil {
				_ = os.WriteFile(filepath.Join(keep, filepath.Base(reel)), b, 0o644)
			}
		}
	}

	if os.Getenv("MS203_ONLY") != "" {
		return
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"S00", "F01", "F02", "W01", "W02", "W03", "W04", "W05", "M01", "M02", "G01"} {
		if rec.Case(id) == nil {
			t.Errorf("govax's run has no case %s", id)
		}
	}

	// FILES: the files F01 and F02 copied, read back on the host.
	files := filepath.Join(fetched, "vax", "files.tap")

	r, err := tapehost.Open(files, false)
	if err != nil {
		t.Fatalf("FILES: %v", err)
	}

	out := t.TempDir()
	if _, err := r.Extract("*.*", out); err != nil {
		t.Errorf("FILES: %v", err)
	}

	_ = r.Close()

	for tape, sent := range map[string]string{
		"MS203T.TXT":  "fixtures/notes.txt",
		"INC202M.COM": "../inc202/INC202M.COM",
		"INC202V.COM": "../inc202/INC202V.COM",
	} {
		want, _ := os.ReadFile(filepath.Join(ms203Dir, sent))
		got, _ := os.ReadFile(filepath.Join(out, tape))

		if !bytes.Equal(got, want) {
			t.Errorf("FILES's %s, read on the host, is\n%q\nwant\n%q", tape, got, want)
		}
	}

	// MS203B.BIN reached VMS's disk as undefined records of 512 bytes
	// (the exchange's binary SEND), which the tape holds as one block of
	// 2,048 bytes, padded with zeros, as VMS 7.1 wrote U.BIN
	// (testdata/rms200's scratch.tap); read back, the block is the file.
	data, _ := os.ReadFile(filepath.Join(ms203Dir, "fixtures", "data.bin"))
	data = append(data, make([]byte, 2048-len(data))...)

	if got, _ := os.ReadFile(filepath.Join(out, "MS203B.BIN")); !bytes.Equal(got, data) {
		t.Errorf("FILES's MS203B.BIN, read on the host, is %d bytes, want %d", len(got), len(data))
	}

	// GOVAX, mounted read-only, is the fixture still.
	want, _ := os.ReadFile(filepath.Join(ms203Dir, "fixtures", "govax.tap"))
	if got, _ := os.ReadFile(filepath.Join(fetched, "vax", "govax.tap")); !bytes.Equal(got, want) {
		t.Errorf("GOVAX came back changed: %d bytes, the fixture %d", len(got), len(want))
	}

	if g := rec.Case("G01"); g != nil {
		var text strings.Builder
		for _, p := range g.Pieces {
			text.Write(p.Output)
		}

		for _, want := range []string{"NOTES.TXT;1", "DATA.BIN;1", "Number of difference records found: 0"} {
			if !strings.Contains(text.String(), want) {
				t.Errorf("G01 shows no %q:\n%s", want, text.String())
			}
		}
	}
}
