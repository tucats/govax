package termscript

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Disks in probes (docs/planning/PHASE-202 - image and incremental
// backup.md, Decision 2): a probe's DISK lines, its disks made and
// brought back with its reels, and <$DISK_name>.

// TestParseProbeDisks: DISK's FROM, AS, and BLOCKS in any order.
func TestParseProbeDisks(t *testing.T) {
	t.Parallel()

	src := `PROBE dk
    DISK source BLOCKS 2400 AS "vax/source.dsk"
    DISK Image AS "vax/i.dsk" FROM "fixtures/image.dsk"
    DISK scratch BLOCKS 10
END PROBE
`

	p, err := ParseProbe(ProbeFile{Name: "dk/dk.probe", Src: src})
	if err != nil {
		t.Fatal(err)
	}

	want := []ProbeDisk{
		{Name: "SOURCE", Blocks: 2400, As: "vax/source.dsk", Line: 2},
		{Name: "IMAGE", From: "fixtures/image.dsk", As: "vax/i.dsk", Line: 3},
		{Name: "SCRATCH", Blocks: 10, Line: 4},
	}
	if !slices.Equal(p.Disks, want) {
		t.Errorf("Disks %+v,\n want %+v", p.Disks, want)
	}

	if p.Disk("image") != &p.Disks[1] || p.Disk("none") != nil {
		t.Error("Disk finds the wrong disk")
	}
}

// TestParseProbeDiskErrors: each mistake in a DISK is a SyntaxError at
// its line.
func TestParseProbeDiskErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, src string
		line      int
		reason    string
	}{
		{"neither", "PROBE p\n  DISK a\nEND PROBE\n", 2, "FROM or BLOCKS given"},
		{"both", "PROBE p\n  DISK a FROM \"x\" BLOCKS 4\nEND PROBE\n", 2, "FROM or BLOCKS given"},
		{"quoted", "PROBE p\n  DISK \"a\" BLOCKS 4\nEND PROBE\n", 2, "DISK is written"},
		{"blocks quoted", "PROBE p\n  DISK a BLOCKS \"4\"\nEND PROBE\n", 2, "DISK is written"},
		{"blocks zero", "PROBE p\n  DISK a BLOCKS 0\nEND PROBE\n", 2, "a blank disk has 1 to"},
		{"blocks many", "PROBE p\n  DISK a BLOCKS 99999999\nEND PROBE\n", 2, "a blank disk has 1 to"},
		{"blocks twice", "PROBE p\n  DISK a BLOCKS 4 BLOCKS 5\nEND PROBE\n", 2, "DISK is written"},
		{"word", "PROBE p\n  DISK a BLOCKS 4 INTO \"x\"\nEND PROBE\n", 2, "DISK is written"},
		{"no path", "PROBE p\n  DISK a BLOCKS 4 AS\nEND PROBE\n", 2, "DISK is written"},
		{"twice", "PROBE p\n  DISK a BLOCKS 4\n  DISK A BLOCKS 4\nEND PROBE\n", 3, "DISK A already, at line 2"},
	}

	for _, c := range cases {
		_, err := ParseProbe(ProbeFile{Name: "p.probe", Src: c.src})

		var se *SyntaxError
		if !errors.As(err, &se) || se.Line != c.line || !strings.Contains(se.Reason, c.reason) {
			t.Errorf("%s: %v (%+v), want line %d with %q", c.name, err, se, c.line, c.reason)
		}
	}
}

// TestProbeDisks: each disk is named in the tape directory and is
// <$DISK_name> to the scripts; MakeReels makes a blank disk of zeros and
// a copy of a fixture; FetchReels brings back those with an AS and
// removes them all.
func TestProbeDisks(t *testing.T) {
	t.Parallel()

	dir, work, fetch := filepath.Join(t.TempDir(), "lab"), t.TempDir(), t.TempDir()
	fixture := bytes.Repeat([]byte{7}, 1024)

	lp, err := loadTapeLab(t, dir, work, `PROBE lab
    DISK source BLOCKS 3 AS "vax/source.dsk"
    DISK image FROM "fix/image.dsk"
END PROBE
`, map[string]string{"lab.script": "TYPE \"<$DISK_SOURCE>\"\n", "fix/image.dsk": string(fixture)})
	if err != nil {
		t.Fatal(err)
	}

	p := lp.Probe

	if want := filepath.Join(work, "lab-source.dsk"); p.Disks[0].Work != want {
		t.Errorf("the disk's work file %s, want %s", p.Disks[0].Work, want)
	}

	if p.WorkDir() != work {
		t.Errorf("WorkDir %s, want %s", p.WorkDir(), work)
	}

	if got := lp.Scripts[0].Statements[0].Strings[0]; got != p.Disks[0].Work {
		t.Errorf("<$DISK_SOURCE> is %q, want %q", got, p.Disks[0].Work)
	}

	if err := p.MakeReels(); err != nil {
		t.Fatal(err)
	}

	for i, want := range [][]byte{make([]byte, 3*512), fixture} {
		got, err := os.ReadFile(p.Disks[i].Work)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("disk %s: %d bytes, %v; want %d", p.Disks[i].Name, len(got), err, len(want))
		}
	}

	got, err := p.FetchReels(fetch)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{filepath.Join(fetch, "vax", "source.dsk")}; !slices.Equal(got, want) {
		t.Errorf("fetched %q, want %q", got, want)
	}

	for _, d := range p.Disks {
		if _, err := os.Stat(d.Work); !os.IsNotExist(err) {
			t.Errorf("disk %s is still there: %v", d.Name, err)
		}
	}
}
