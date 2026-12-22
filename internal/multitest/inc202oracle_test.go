package multitest_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// inc202Dir is the probe's directory.
var inc202Dir = filepath.Join("..", "..", "testdata", "inc202")

// inc202Differ are the cases govax doesn't yet run as VMS 7.1 did, each
// with the reason; the oracle checks the list for stale entries.
var inc202Differ = map[string]string{
	"U01": "a plain DISMOUNT of a disk doesn't yet unload it: VMS 7.1's left the drive answering MEDOFL to INITIALIZE and MOUNT until the disk was loaded again (subtask 18)",
}

// inc202Failing are the probe's failures that a case govax doesn't yet
// run as VMS did brings, by a piece of the reason, with the case.
var inc202Failing = map[string]string{
	// The disk U01 unloads is still in the drive, mounted.
	"the container can't be taken out of DUA3:": "U01",
}

// inc202Reels are the reels the probe brings back.
var inc202Reels = []string{"full.tap", "phys.tap"}

// inc202Start is when VMS's run of the probe began (its capture's
// dates): govax's clock starts there.
var inc202Start = time.Date(2026, 12, 22, 6, 47, 30, 0, time.Local)

// TestINC202Oracle holds govax's image and incremental BACKUP to
// testdata/inc202, VMS 7.1's on simh (docs/planning/PHASE-202 - image
// and incremental backup.md, subtask 14). It runs the whole probe at
// govax, a multiuser system named as the VAX was and dated as its run
// was, and compares each case but S00 with VMS's capture after
// inc202Masks, and the reels govax wrote with VMS's, their labels and
// tape marks byte for byte and each save set block by its shape.
//
// With INC202_DUMP naming a file, govax's capture is written there; with
// INC202_CASES naming a directory, each case's masked text is written
// there, as ID.vms and ID.govax, and the reels and disks govax wrote;
// INC202_ONLY names the cases to run (a selection), the others not
// compared.
func TestINC202Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := newRMS200bSystem(t)
	s.C.RTL.System.Clock = clockFrom(inc202Start)

	fetched := t.TempDir()
	res, _ := s.RunProbeSelecting(filepath.Join(inc202Dir, "inc202.probe"), fetched,
		termscript.Selection{Cases: os.Getenv("INC202_ONLY")})

	if dump := os.Getenv("INC202_DUMP"); dump != "" {
		if err := os.WriteFile(dump, []byte(res.Capture), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for _, f := range res.Failures {
		if !inc202Expected(f.Reason) {
			t.Errorf("the probe's failure: %+v", f)
		}
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := inc202Cases(rec)
	want := inc202Cases(mustReadRecord(t, filepath.Join(inc202Dir, "vax", "inc202.capture")))

	if dir := os.Getenv("INC202_CASES"); dir != "" {
		for id, text := range got {
			_ = os.WriteFile(filepath.Join(dir, id+".govax"), []byte(text), 0o644)
			_ = os.WriteFile(filepath.Join(dir, id+".vms"), []byte(want[id]), 0o644)
		}

		for _, name := range append(append([]string{}, inc202Reels...), "source.dsk", "target.dsk") {
			if data, err := os.ReadFile(filepath.Join(fetched, "vax", name)); err == nil {
				_ = os.WriteFile(filepath.Join(dir, name), data, 0o644)
			}
		}
	}

	only := os.Getenv("INC202_ONLY")

	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	for _, id := range ids {
		if id == "S00" || only != "" && !strings.Contains(","+only+",", ","+id+",") {
			continue
		}

		reason, listed := inc202Differ[id]

		g, ok := got[id]
		if !ok {
			if !listed {
				t.Errorf("%s: govax's run has no such case", id)
			}

			continue
		}

		switch {
		case g == want[id] && listed:
			t.Errorf("%s matches VMS's record now: take it out of inc202Differ (%s)", id, reason)
		case g != want[id] && !listed:
			t.Errorf("%s differs from VMS's record:\n%s", id, lineDiff(want[id], g))
		}
	}

	if only != "" {
		return
	}

	for _, reel := range inc202Reels {
		w, err := os.ReadFile(filepath.Join(inc202Dir, "vax", reel))
		if err != nil {
			t.Fatal(err)
		}

		g, err := os.ReadFile(filepath.Join(fetched, "vax", reel))
		if err != nil {
			t.Errorf("%s: %v", reel, err)

			continue
		}

		compareReels(t, reel, bck201Shapes(tapRecords(dataOf(t, g))), bck201Shapes(tapRecords(dataOf(t, w))), nil)
	}
}

// inc202Expected reports whether a failure's reason is one that a case
// in inc202Differ brings (inc202Failing).
func inc202Expected(reason string) bool {
	for piece, id := range inc202Failing {
		if _, listed := inc202Differ[id]; listed && strings.Contains(reason, piece) {
			return true
		}
	}

	return false
}

// inc202Masks even out what can't read the same on two systems, in
// order: bck201's, then what this probe adds.
var inc202Masks = append(append([]struct {
	re   *regexp.Regexp
	with string
}{}, bck201Masks...), []struct {
	re   *regexp.Regexp
	with string
}{
	// The XQP's caches are the system's (SHOW DEVICE/FULL).
	{regexp.MustCompile(`Blocks currently in extent cache +\d+`), "Blocks currently in extent cache    n"},
	{regexp.MustCompile(`Maximum buffers in FCP cache +\d+`), "Maximum buffers in FCP cache    n"},
	// A disk save set's buffer count follows the process's quotas: VMS
	// 7.1 recorded 10 here and 8 before (testdata/bck196's mask).
	{regexp.MustCompile(`(Block size: +32256\s+Group size: +\d+\s+Buffer count: +)\d+`), "${1}n"},
	// A full listing's dates: govax's volume dates are the host's clock,
	// not the system's.
	{regexp.MustCompile(`((?:Created|Revised|Backup|Expires): +)\d\d-[A-Z]{3}-\d{4} \d\d:\d\d`), "${1}dd-MMM-yyyy hh:mm"},
	// VMS's capture of I01's listing lost the bytes from B.DIR's record
	// format to B1.TXT's record attributes (the serial line's overrun):
	// both sides leave them out.
	{regexp.MustCompile(`(?s)(\[000000\]B\.DIR;1 .*?Contiguous\r?\n)  Record fo.*?t file format(\r?\n\[B\]CHG\.TXT)`), "${1}  (lost in VMS's capture)${2}"},
	// DUMP/HEADER's checksum covers the header's dates, the host's in
	// govax (above).
	{regexp.MustCompile(`(?m)^(Checksum: +)\d+`), "${1}n"},
	// The journal is on the login disk, its file ID the system's.
	{regexp.MustCompile(`(INC202\.BJL;\d+ +File ID: +)\(\d+,\d+,\d+\)`), "${1}(n,n,n)"},
}...)

// inc202Cases is each case's output, by case id, with inc202Masks
// applied.
func inc202Cases(rec *termscript.Record) map[string]string {
	cases := map[string]string{}

	for _, c := range rec.Cases {
		var out []byte
		for _, p := range c.Pieces {
			out = append(out, p.Output...)
		}

		text := string(out)
		for _, m := range inc202Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		cases[c.ID] = text
	}

	return cases
}
