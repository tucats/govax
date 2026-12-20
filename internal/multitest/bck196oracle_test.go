package multitest_test

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// bck196Dir is the probe's directory.
var bck196Dir = filepath.Join("..", "..", "testdata", "bck196")

// TestBCK196Oracle holds BACKUP and SET FILE/ATTRIBUTE to
// testdata/bck196, VMS 7.1's answers for save sets from elsewhere
// (docs/planning/PHASE-196 - save sets from elsewhere.md, subtask 3), by
// running the probe itself at govax, as `govax probe` runs it through
// the govax connection, and comparing each case's output with VMS's
// capture: which record attributes BACKUP takes, SET FILE/ATTRIBUTE, a
// save set govax wrote, /INTERCHANGE and /VERIFY, the command a save set
// records, and the tape qualifiers on a disk save set.
//
// What can't read the same on two systems is evened out first
// (bck196Masks). S00 shows each system's own setup and is left out.
// bck196Differences are the cases govax answers otherwise, each checked
// to still differ.
//
// With BCK196_DUMP naming a file, govax's capture is written there, for
// TestBCK196Diff.
func TestBCK196Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true})

	// D2, D3, D4, and F20.BCK are made with qualifiers govax doesn't take
	// until subtasks 6 to 8 (bck196Differences).
	s.FetchesMayBeMissing = true

	res, _ := s.RunProbe(filepath.Join(bck196Dir, "bck196.probe"), t.TempDir())

	if dump := os.Getenv("BCK196_DUMP"); dump != "" {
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

	want := bck196Cases(mustReadRecord(t, filepath.Join(bck196Dir, "vax", "bck196.capture")))
	got := bck196Cases(rec)

	for _, id := range slices.Sorted(maps.Keys(want)) {
		if id == "S00" {
			continue
		}

		g, ok := got[id]
		if !ok {
			t.Errorf("%s: govax's run has no such case", id)

			continue
		}

		why, differs := bck196Differences[id]

		switch {
		case differs && g == want[id]:
			t.Errorf("%s is listed as differing (%s), but matches VMS's record", id, why)
		case !differs && g != want[id]:
			t.Errorf("%s differs from VMS's record:\ngot  %q\nwant %q", id, g, want[id])
		}
	}
}

// bck196Differences are bck196's cases govax answers otherwise than VMS
// 7.1, and why: each names the subtasks of Phase 196 that remove it.
// A01, C01, and every B case but B15 and B16 list a save set with
// /LIST=NL:, which govax refuses until subtask 11; the record check
// after it is subtask 5's, held by B15 and B16 (a restore and a
// compare).
var bck196Differences = map[string]string{
	"A01": "the repaired save set listed to NL: (subtask 11)",

	"B01": "a UDF save set refused (subtask 11)",
	"B02": "a VAR save set refused (subtask 11)",
	"B03": "FIX with LRL below the block size (subtask 11)",
	"B04": "FIX with LRL below the block size (subtask 11)",
	"B05": "an STMLF save set refused (subtask 11)",
	"B06": "a UDF save set refused (subtask 11)",
	"B07": "/LIST=NL: (subtask 11)",
	"B08": "FIX with LRL 0: OPENIN and IRC (subtask 11)",
	"B09": "FIX with LRL below the block size (subtask 11)",
	"B10": "/LIST=NL: (subtask 11)",
	"B11": "a UDF save set refused (subtask 11)",
	"B12": "FIX with LRL above the block size (subtask 11)",
	"B13": "/LIST=NL: (subtask 11)",
	"B14": "a UDF save set refused (subtask 11)",

	"C01": "govax's save set as COPY brought it, UDF, refused (subtask 11)",
	// VMS's B.DAT holds RMS's stale bytes after its end of file, where
	// govax's has zeros, and VMS's compare reads the whole last block. A
	// file govax writes has zeros there, so this case stays a difference;
	// subtask 15 is the rule, held by a unit test.
	"C03": "VMS's own file's bytes past its end of file (permanent; subtask 15 the rule)",
	"C04": "the protection of the directories a restore creates (subtask 16)",

	"D01": "directory files saved only when the pattern names them (subtask 14)",
	"D02": "/INTERCHANGE (subtasks 7, 14)",
	"D03": "/INTERCHANGE (subtask 7)",
	"D04": "/VERIFY on a save (subtask 6)",
	"D05": "/VERIFY on a restore (subtask 6)",
	"D06": "/VERIFY with /NEW_VERSION (subtask 6)",
	"D07": "/VERIFY on a list (subtask 6)",
	"D08": "/INTERCHANGE on a list (subtask 7)",
	"D09": "/INTERCHANGE on a restore (subtasks 7, 16)",

	"E01": "the recorded command's blanks, the continuation prompt's NUL (subtask 9)",
	"E02": "the recorded command's blanks (subtask 9)",

	"F01": "/LABEL (subtask 8)",
	"F02": "/NOASSIST (subtask 8)",
	"F03": "/ASSIST (subtask 8)",
	"F04": "/IGNORE=LABEL_PROCESSING (subtask 8)",
	"F05": "/IGNORE=LABEL (subtask 8)",
	"F06": "/EXACT_ORDER's placement (subtask 8)",
	"F07": "/RELEASE_TAPE's BADQUAL (subtask 8)",
	"F08": "/BUFFER_COUNT's BUFFQUAL (subtask 8)",
	"F11": "/REWIND (subtask 8)",
	"F12": "/DENSITY (subtask 8)",
	"F13": "/TAPE_EXPIRATION (subtask 8)",
	"F14": "/MEDIA_FORMAT (subtask 8)",
	"F15": "/INITIALIZE (subtask 8)",
	"F16": "/NOREWIND (subtask 8)",
	"F20": "the kit's command: /COMMENT on the verb, /LABEL, /VERIFY, /INTERCHANGE (subtasks 6, 7, 8)",
}

// bck196Masks even out what can't read the same on two systems, in
// order:
var bck196Masks = []struct {
	re   *regexp.Regexp
	with string
}{
	// The times: a save set's date, its files', DIRECTORY's.
	{regexp.MustCompile(`\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d(:\d\d\.\d\d)?`), "DATE TIME"},
	// The operating system's version a summary records, VMS's V7.1 and
	// govax's V7.3 (SYS$VERSION).
	{regexp.MustCompile(`OpenVMS VAX version V7\.[13]`), "OpenVMS VAX version V7.n"},
	// The CPU ID register, which govax's summary leaves out (it records
	// 0, and a listing leaves out a 0, as VMS's does: Phase 69).
	{regexp.MustCompile(`CPU ID register: +[0-9A-F]{8}\r?\n`), ""},
	// The node in a summary's device: VMS's SIMVAX, govax's the host's.
	{regexp.MustCompile(`Written on: +_[A-Z0-9_-]+\$`), "Written on:        _NODE$"},
	// The buffer count, which VMS works out from the process's quotas
	// (8 and 32 in Phase 69's run, 10 and 40 in this one).
	{regexp.MustCompile(`Buffer count: +\d+`), "Buffer count:      n"},
	// File IDs.
	{regexp.MustCompile(`File ID: \(\d+,\d+,\d+\)`), "File ID: (n,n,n)"},
	// govax's two lines after BACKUP's refusal of a save set in records
	// of the wrong kind, its own addition (Decision 2), held by
	// dclcmd's tests.
	{regexp.MustCompile(`-GOVAX-I-(SAVESETATTR|REPAIRATTR), [^\r\n]*\r?\n`), ""},
}

// bck196Cases is each case's output, by case id, with bck196Masks
// applied.
func bck196Cases(rec *termscript.Record) map[string]string {
	cases := map[string]string{}

	for _, c := range rec.Cases {
		var out []byte
		for _, p := range c.Pieces {
			out = append(out, p.Output...)
		}

		text := string(out)
		for _, m := range bck196Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		cases[c.ID] = text
	}

	return cases
}

// TestBCK196Diff compares a govax capture of the probe, the file
// BCK196_GOT names (TestBCK196Oracle writes one to the file BCK196_DUMP
// names), with VMS's, case by case: for working on the oracle without
// running the probe again. With BCK196_OUT naming a directory, each
// differing case's two texts are written there, ID.govax and ID.vms, for
// diff. Skipped without BCK196_GOT.
func TestBCK196Diff(t *testing.T) {
	path := os.Getenv("BCK196_GOT")
	if path == "" {
		t.Skip("BCK196_GOT names no capture")
	}

	want := bck196Cases(mustReadRecord(t, filepath.Join(bck196Dir, "vax", "bck196.capture")))
	got := bck196Cases(mustReadRecord(t, path))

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

		if out := os.Getenv("BCK196_OUT"); out != "" {
			clean := func(s string) []byte {
				return []byte(strings.NewReplacer("\r\n", "\n", "\r", "<CR>", "\x00", "<NUL>").Replace(s))
			}
			_ = os.WriteFile(filepath.Join(out, id+".govax"), clean(g), 0o644)
			_ = os.WriteFile(filepath.Join(out, id+".vms"), clean(want[id]), 0o644)
		}
	}
}
