package multitest_test

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// vol194Dir is the probe's directory.
var vol194Dir = filepath.Join("..", "..", "testdata", "vol194")

// TestVOL194Oracle holds SET VOLUME, SET SECURITY/CLASS=VOLUME, and what
// a volume's home block and profile decide to testdata/vol194, VMS 7.1's
// answers (docs/planning/PHASE-194 - SET VOLUME.md, subtask 9), by
// running the probe itself at govax, at a multiuser console set up as
// the VAX was (mnt191System), and comparing each case's output with
// VMS's capture: SET VOLUME's qualifiers, where each value goes in the
// home block and SECURITY.SYS, its messages and errors, a mount's own
// owner and protection, who may change a volume, what the volume's
// protection lets the world do, a new label, the files' expiration
// dates under retention, and erase on delete.
//
// What can't read the same on two systems is evened out first
// (vol194Cases: mnt193's masks, then vol194Masks). S00 shows each
// system's own setup and is left out. vol194Differences are the cases
// govax answers otherwise, each checked to still differ.
//
// With VOL194_DUMP naming a file, govax's capture is written there, for
// TestVOL194Diff; VOL194_CASES selects cases, as govax probe's --case
// does, and then only the cases run are compared.
func TestVOL194Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := mnt191System(t)

	// The VAX's rights database names group 200 PROT93, as mnt193's
	// oracle says.
	if st := s.C.RTL.AddIdentifier("PROT93", 0o200<<16|0xFFFF, 0); st != 1 {
		t.Fatalf("AddIdentifier PROT93: %#x", st)
	}

	selected := os.Getenv("VOL194_CASES")
	res, _ := s.RunProbeSelecting(filepath.Join(vol194Dir, "vol194.probe"), t.TempDir(), termscript.Selection{Cases: selected})

	if dump := os.Getenv("VOL194_DUMP"); dump != "" {
		if err := os.WriteFile(dump, []byte(res.Capture), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v", res.Failures)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	want := vol194Cases(mustReadRecord(t, filepath.Join(vol194Dir, "vax", "vol194.capture")))
	got := vol194Cases(rec)

	for _, id := range slices.Sorted(maps.Keys(want)) {
		if id == "S00" {
			continue
		}

		g, ok := got[id]
		if !ok {
			if selected == "" {
				t.Errorf("%s: govax's run has no such case", id)
			}

			continue
		}

		why, differs := vol194Differences[id]

		switch {
		case differs && g == want[id]:
			t.Errorf("%s is listed as differing (%s), but matches VMS's record", id, why)
		case !differs && g != want[id]:
			t.Errorf("%s differs from VMS's record:\ngot  %q\nwant %q", id, g, want[id])
		}
	}
}

// vol194Differences are vol194's cases govax answers otherwise than VMS
// 7.1, and why.
var vol194Differences = map[string]string{}

// vol194Masks even out what can't read the same on two systems, after
// mnt193's, in order:
var vol194Masks = []struct {
	re   *regexp.Regexp
	with string
}{
	// HOM194.COM's volume creation date, each system's SCR191 made on
	// its own day.
	{regexp.MustCompile(`#HOM CREDATE = %X[0-9A-F]{16}`), "#HOM CREDATE = %Xdate"},
	// SECURITY.SYS's profile begins with its check, the XOR of its other
	// longwords, which item 2's difference (below) changes: in
	// HOM194.COM's header line, and in G01's DUMP of the file's first
	// block. The rest of the header is compared.
	{regexp.MustCompile(`#SEC header [0-9A-F]{8}`), "#SEC header CHECK..."},
	{regexp.MustCompile(`(?m)^( 00020007 00000068 00000000 )[0-9A-F]{8} .{4}`), "${1}xxxxxxxx ...."},
	// The profile's item 2, 0208 on the ten VMS volumes in testdata/disks
	// but SCR191, whose 0200 VMS wrote when it initialized it; ods2
	// writes 0208 (the phase doc's survey). HOM194.COM's line, and G01's
	// DUMP.
	{regexp.MustCompile(`#SEC item type %X0002 length 6 020[08]`), "#SEC item type %X0002 length 6 020x"},
	{regexp.MustCompile(`00080[08]02 00060002`), "000800xx 00060002"},
	// The file IDs files are given, and the times: SHOW TIME's, and the
	// files' dates (rms's TestRetention holds their rules).
	{regexp.MustCompile(`File ID:  \(\d+,\d+,\d+\)`), "File ID:  (n,n,0)"},
	{regexp.MustCompile(`\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d`), "DATE TIME"},
	// LB194's blocks: block 0, the boot block VMS's INITIALIZE writes and
	// govax's leaves zero, shown once the marker is gone (J01, J03, J04);
	// a marker's, which holds the time the probe made it; and where the
	// files' blocks are, each system's allocator's choice (FIND's count,
	// the blocks with the marker in them, is compared).
	{regexp.MustCompile(`#LBN 0\n#  [0-9A-F]{64}\n#  [0-9A-F]{64}\n#  uniform=\S+`), "#LBN 0, the boot block"},
	{regexp.MustCompile(`#  [0-9A-F]{64}`), "#  BLOCK"},
	{regexp.MustCompile(`(#FIND count=\d+) first=\d+ last=\d+`), "$1 first=n last=n"},
	{regexp.MustCompile(`#LBN [1-9]\d*`), "#LBN n"},
	// The system's own volumes' logical names (H01): VMS's system disk
	// and govax's, govax's scratch RAM disk, and the probes' disk; and a
	// volume's equivalence, VMS's the device's full name, govax's "_DUA2:"
	// (mnt191Masks).
	{regexp.MustCompile(`  "DISK\$(?:OPENVMS071|GOVAXSYS|SCRATCH|PROBES)" = "[^"]*"\n`), ""},
	{regexp.MustCompile(`= "(?:SIMVAX\$|_)(DUA\d+:)"`), `= "_$1"`},
	// HELP's texts for the erase qualifiers (J03 to J05), which are
	// govax's own words; VMS's HELP has no DELETE /ERASE, which it keeps
	// under DELETE's "file" subtopic.
	{regexp.MustCompile(`(?s)(TYPE VOL194H\.LIS\n).*?(\x00\$ U MARK)`), "${1}HELP's text\n${2}"},
	// A SYNCHRONIZE of a job VMS had already lost (its %JBC-E-NOSUCHENT
	// is gone by mnt191Masks): govax keeps the job's end until a
	// SYNCHRONIZE has it, and shows the job's final status, the last
	// failure of its procedure, which VMS's job ended with too.
	{regexp.MustCompile(`(SYNCHRONIZE/ENTRY='\$ENTRY'\n)%[A-Z]+-[EFW]-[^\n]*\n(?:-[^\n]*\n)*`), "$1"},
}

// vol194Cases is each case's output, by case id, with mnt193's masks and
// vol194Masks applied.
func vol194Cases(rec *termscript.Record) map[string]string {
	cases := mnt193Cases(rec)

	for id, text := range cases {
		for _, m := range vol194Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		cases[id] = text
	}

	return cases
}

// TestVOL194Diff compares a govax capture of the probe, the file
// VOL194_GOT names (TestVOL194Oracle writes one to the file VOL194_DUMP
// names), with VMS's, case by case: for working on the oracle without
// running the probe again. With VOL194_OUT naming a directory, each
// differing case's two texts are written there, ID.govax and ID.vms, for
// diff. Skipped without VOL194_GOT.
func TestVOL194Diff(t *testing.T) {
	path := os.Getenv("VOL194_GOT")
	if path == "" {
		t.Skip("VOL194_GOT names no capture")
	}

	want := vol194Cases(mustReadRecord(t, filepath.Join(vol194Dir, "vax", "vol194.capture")))
	got := vol194Cases(mustReadRecord(t, path))

	for _, id := range slices.Sorted(maps.Keys(want)) {
		g, ok := got[id]
		if !ok {
			t.Errorf("%s: not run", id)

			continue
		}

		if g == want[id] {
			continue
		}

		t.Errorf("%s differs", id)

		if out := os.Getenv("VOL194_OUT"); out != "" {
			clean := func(s string) []byte {
				return []byte(strings.NewReplacer("\r\n", "\n", "\r", "<CR>", "\x00", "<NUL>").Replace(s))
			}
			_ = os.WriteFile(filepath.Join(out, id+".govax"), clean(g), 0o644)
			_ = os.WriteFile(filepath.Join(out, id+".vms"), clean(want[id]), 0o644)
		}
	}
}
