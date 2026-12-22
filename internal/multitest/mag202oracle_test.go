package multitest_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"
	"time"

	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// mag202Dir is the SET MAGTAPE probe's directory.
var mag202Dir = filepath.Join("..", "..", "testdata", "mag202")

// mag202Differ are the cases govax doesn't yet run as VMS 7.1 did, each
// with the reason; the oracle checks the list for stale entries.
var mag202Differ = map[string]string{}

// mag202Start is when VMS's run of the probe began (its OPCOM
// messages' dates): govax's clock starts there.
var mag202Start = time.Date(2026, 12, 22, 10, 14, 0, 0, time.Local)

// TestMAG202Oracle holds govax's SET MAGTAPE to testdata/mag202, VMS
// 7.1's on simh (docs/planning/PHASE-202 - image and incremental
// backup.md, subtask 20). It runs the whole probe at govax, a multiuser
// system named as the VAX was, and compares each case but S00 with VMS's
// capture after mag202Masks, and the reels govax wrote with VMS's, record
// by record (SCRATCH byte for byte; LABELED's labels as bck201's
// shapes take them).
//
// With MAG202_DUMP naming a file, govax's capture is written there; with
// MAG202_CASES naming a directory, each case's masked text is written
// there, as ID.vms and ID.govax.
func TestMAG202Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := newRMS200bSystem(t)
	s.C.RTL.System.Clock = clockFrom(mag202Start)

	fetched := t.TempDir()
	res, _ := s.RunProbeSelecting(filepath.Join(mag202Dir, "mag202.probe"), fetched, termscript.Selection{})

	if dump := os.Getenv("MAG202_DUMP"); dump != "" {
		if err := os.WriteFile(dump, []byte(res.Capture), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for _, f := range res.Failures {
		t.Errorf("the probe's failure: %+v", f)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := mag202Cases(rec)
	want := mag202Cases(mustReadRecord(t, filepath.Join(mag202Dir, "vax", "mag202.capture")))

	if dir := os.Getenv("MAG202_CASES"); dir != "" {
		for id, text := range got {
			_ = os.WriteFile(filepath.Join(dir, id+".govax"), []byte(text), 0o644)
			_ = os.WriteFile(filepath.Join(dir, id+".vms"), []byte(want[id]), 0o644)
		}
	}

	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	for _, id := range ids {
		if id == "S00" {
			continue
		}

		reason, listed := mag202Differ[id]

		g, ok := got[id]
		if !ok {
			if !listed {
				t.Errorf("%s: govax's run has no such case", id)
			}

			continue
		}

		switch {
		case g == want[id] && listed:
			t.Errorf("%s matches VMS's record now: take it out of mag202Differ (%s)", id, reason)
		case g != want[id] && !listed:
			t.Errorf("%s differs from VMS's record:\n%s", id, lineDiff(want[id], g))
		}
	}

	for _, reel := range []string{"scratch.tap", "labeled.tap"} {
		w, err := os.ReadFile(filepath.Join(mag202Dir, "vax", reel))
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

// mag202Masks even out what can't read the same on two systems: bck201's,
// then what this probe adds.
var mag202Masks = append(append([]struct {
	re   *regexp.Regexp
	with string
}{}, bck201Masks...), []struct {
	re   *regexp.Regexp
	with string
}{}...)

// mag202Cases is each case's output, by case id, with mag202Masks
// applied.
func mag202Cases(rec *termscript.Record) map[string]string {
	cases := map[string]string{}

	for _, c := range rec.Cases {
		var out []byte
		for _, p := range c.Pieces {
			out = append(out, p.Output...)
		}

		text := string(out)
		for _, m := range mag202Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		cases[c.ID] = text
	}

	return cases
}
