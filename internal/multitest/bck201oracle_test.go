package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/tapeimage"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmsdef"
)

// bck201Dir is the probe's directory.
var bck201Dir = filepath.Join("..", "..", "testdata", "bck201")

// bck201Differ are the cases govax doesn't yet run as VMS 7.1 did, each
// with the reason; the oracle checks the list for stale entries.
var bck201Differ = map[string]string{
	"W08": "VMS 7.1's BACKUP failed with ACCVIO on the tape that the user had mounted labeled, " +
		"having moved it (the drive no longer at BOT); govax refuses the tape with DEVMOUNT, untouched",
}

// bck201ReelDiffer are the records of the reels VMS wrote, by reel and
// record number (from 0, a tape mark counting as one), that govax
// doesn't yet write as VMS 7.1 did, with the reason.
var bck201ReelDiffer = map[string]map[int]string{}

// bck201Reels are the reels the probe brings back.
var bck201Reels = []string{
	"blank1.tap", "named.tap", "newreel.tap", "expiry.tap", "prot.tap", "blocks.tap", "nonansi.tap",
	"labelled.tap", "exact.tap", "damaged.tap", "mv1.tap", "mv2.tap", "as1.tap", "as2.tap",
}

// bck201Start is when VMS's run of the probe began (its capture's
// dates): govax's clock starts there, so that the labels it writes carry
// the dates VMS's did.
var bck201Start = time.Date(2026, 12, 21, 21, 13, 0, 0, time.Local)

// TestBCK201Oracle holds govax's BACKUP on tape to testdata/bck201, VMS
// 7.1's on simh (docs/planning/PHASE-201 - BACKUP on tape.md, subtask
// 7). It runs the whole probe at govax, a multiuser system named as the
// VAX was and dated as its run was, and compares each case but S00
// with VMS's capture after bck201Masks; and the reels govax wrote with
// VMS's, their labels and tape marks byte for byte and each save set
// block by its shape (bck201Shapes), since a block holds each system's
// files, dates, and version.
//
// With BCK201_DUMP naming a file, govax's capture is written there; with
// BCK201_CASES naming a directory, each case's masked text is written
// there, as ID.vms and ID.govax, and the reels govax wrote; BCK201_ONLY
// names the cases to run (a selection), the others not compared.
func TestBCK201Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := newRMS200bSystem(t)
	s.C.RTL.System.Clock = clockFrom(bck201Start)

	fetched := t.TempDir()
	res, _ := s.RunProbeSelecting(filepath.Join(bck201Dir, "bck201.probe"), fetched,
		termscript.Selection{Cases: os.Getenv("BCK201_ONLY")})

	if dump := os.Getenv("BCK201_DUMP"); dump != "" {
		if err := os.WriteFile(dump, []byte(res.Capture), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if len(res.Failures) != 0 {
		t.Errorf("the probe's failures: %+v", res.Failures)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := bck201Cases(rec)
	want := bck201Cases(mustReadRecord(t, filepath.Join(bck201Dir, "vax", "bck201.capture")))

	if dir := os.Getenv("BCK201_CASES"); dir != "" {
		for id, text := range got {
			_ = os.WriteFile(filepath.Join(dir, id+".govax"), []byte(text), 0o644)
			_ = os.WriteFile(filepath.Join(dir, id+".vms"), []byte(want[id]), 0o644)
		}

		for _, reel := range bck201Reels {
			if data, err := os.ReadFile(filepath.Join(fetched, "vax", reel)); err == nil {
				_ = os.WriteFile(filepath.Join(dir, reel), data, 0o644)
			}
		}
	}

	only := os.Getenv("BCK201_ONLY")

	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	for _, id := range ids {
		if id == "S00" || only != "" && !strings.Contains(","+only+",", ","+id+",") {
			continue
		}

		reason, listed := bck201Differ[id]

		g, ok := got[id]
		if !ok {
			if !listed {
				t.Errorf("%s: govax's run has no such case", id)
			}

			continue
		}

		switch {
		case g == want[id] && listed:
			t.Errorf("%s matches VMS's record now: take it out of bck201Differ (%s)", id, reason)
		case g != want[id] && !listed:
			t.Errorf("%s differs from VMS's record:\n%s", id, lineDiff(want[id], g))
		}
	}

	if only != "" {
		return
	}

	for _, reel := range bck201Reels {
		w, err := os.ReadFile(filepath.Join(bck201Dir, "vax", reel))
		if err != nil {
			t.Fatal(err)
		}

		g, err := os.ReadFile(filepath.Join(fetched, "vax", reel))
		if err != nil {
			t.Errorf("%s: %v", reel, err)

			continue
		}

		compareReels(t, reel, bck201Shapes(tapRecords(dataOf(t, g))), bck201Shapes(tapRecords(dataOf(t, w))),
			bck201ReelDiffer[reel])
	}
}

// dataOf is a reel's image up to its end of data: the bytes after it,
// which a later write from nearer the beginning left (labelled.tap's 352
// at VMS, after W08), aren't on the tape.
func dataOf(t *testing.T, image []byte) []byte {
	t.Helper()

	sum, err := tapeimage.Walk(tapeimage.NewBuffer(image), func(tapeimage.Object) bool { return true })
	if err != nil {
		t.Fatal(err)
	}

	return image[:sum.End]
}

// clockFrom is a system clock that starts at start and runs from now.
func clockFrom(start time.Time) func() uint64 {
	began := time.Now()

	return func() uint64 { return vmsdef.Time(start.Add(time.Since(began))) }
}

// bck201Shapes is a reel's records with each save set block (a record
// longer than a label) given as its shape: its size, and its header's
// kind, number, volume, block size, and flags, which say how the save
// set is laid out; labels and tape marks are kept as they are.
func bck201Shapes(records [][]byte) [][]byte {
	shapes := make([][]byte, len(records))

	for i, r := range records {
		if len(r) <= 80 {
			shapes[i] = r

			continue
		}

		h := backup.ParseHeader(r)
		shapes[i] = fmt.Appendf(nil, "a block of %d bytes: kind %d, number %d, volume %d, block size %d, flags %X",
			len(r), h.Application, h.Number, h.Volume, h.BlockSize, h.Flags)
	}

	return shapes
}

// bck201Masks even out what can't read the same on two systems, in
// order: rms200b's, then what this probe adds.
var bck201Masks = append(append([]struct {
	re   *regexp.Regexp
	with string
}{}, rms200bMasks...), []struct {
	re   *regexp.Regexp
	with string
}{
	// simh's console as a reel is changed, with its CONTINUE echoed
	// twice ("CCONTINUE", W10), which rms200b's mask doesn't take.
	{regexp.MustCompile(`\n+Simulation stopped, PC: [^\n]*\n(?:(?:sim> [^\n]*|%SIM-INFO: [^\n]*|Unit not attached|Simulation stopped, PC: [^\n]*|)\n)*?sim> C+ONTINUE\n`), ""},
	// A listing's summary: the version of VMS that wrote the save set
	// (govax is V7.3, the probe's VAX V7.1), and the CPU ID, which
	// govax, having none, leaves out.
	{regexp.MustCompile(`(Operating system:  OpenVMS VAX version) V7\.[0-9]`), "${1} V7.n"},
	{regexp.MustCompile(`(?m)^CPU ID register: +[0-9A-F]+\n`), ""},
	// The DCL prompt that ends a case, which VMS's capture gave the next
	// step after M04, its last.
	{regexp.MustCompile(`\n?\x00\$ $`), ""},
	// The line end after NEW: VMS's went with simh's console, which
	// rms200b's mask takes with the line ends before it (W03).
	{regexp.MustCompile(`BACKUP> NEW\n`), "BACKUP> NEW"},
	// A listed file's creation time: when the probe's files were put on
	// each system's disk, a one-digit day padded with a blank.
	{regexp.MustCompile(`(?m)^(\[[^\n]*;\d+ +\d+  )[ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d$`), "${1}dd-MMM-yyyy hh:mm"},
}...)

// bck201Cases is each case's output, by case id, with bck201Masks
// applied.
func bck201Cases(rec *termscript.Record) map[string]string {
	cases := map[string]string{}

	settled := rec.Settled()

	for _, c := range rec.Cases {
		out := settled[c.ID]

		text := string(out)
		for _, m := range bck201Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		cases[c.ID] = text
	}

	return cases
}
