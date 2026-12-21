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

// rms200Dir is the probe's directory.
var rms200Dir = filepath.Join("..", "..", "testdata", "rms200")

// rms200Differ are the cases govax doesn't yet run as VMS 7.1 did, each
// with the reason. The oracle checks the list for stale entries: a case
// listed here that matches is an error, so that the list shrinks as
// govax is brought to VMS.
var rms200Differ = map[string]string{
	"C08": "not run: VMS 7.1 hung in F$FILE_ATTRIBUTES of V.TXT; TestTapeFileAttributes holds govax to the part it ran",
	"C06": "a tape's refusals of DELETE, PURGE, RENAME, APPEND, SET FILE, and CREATE/DIRECTORY: Phase 200's subtask 7",
	"C09": "the tape C06 leaves: Phase 200's subtask 7",
}

// rms200Hung are the cases VMS 7.1 hung in and the probe interrupted,
// with where: govax's record of one begins with VMS's up to the
// interrupt, and goes on to what VMS never did.
var rms200Hung = map[string]string{
	"B03": "VMS 7.1 hung in RMS200L.COM's F$FILE_ATTRIBUTES of R80.DAT, as in C08",
}

// rms200ReelDiffer are the records of the reels VMS wrote, by reel and
// record number (from 0, a tape mark counting as one), that govax
// doesn't yet write as VMS 7.1 did, with the reason; the oracle checks
// it for stale entries too.
var rms200ReelDiffer = map[string]map[int]string{
	"scratch.tap": reelRecords("C06's APPEND, and the files after it: Phase 200's subtask 7",
		-1, 182, 183, 184, 187, 189, 190, 191, 194, 195, 196, 199, 201, 202, 203, 206),
}

// reelRecords lists records of a reel that differ for one reason.
func reelRecords(reason string, records ...int) map[int]string {
	m := map[int]string{}
	for _, r := range records {
		m[r] = reason
	}

	return m
}

// rms200Reels are the reels the probe brings back.
var rms200Reels = []string{"scratch.tap", "blocks.tap", "rms.tap"}

// rms200Start is when VMS's run of the probe began (its capture's
// dates): govax's clock starts there, so that the labels it writes carry
// the dates VMS's did and the reels can be compared byte for byte.
var rms200Start = time.Date(2026, 12, 20, 22, 25, 0, 0, time.Local)

// TestRMS200Oracle holds govax's RMS and DCL on a labeled tape (COPY,
// DIRECTORY, TYPE, the refusals, DCL's file I/O and lexical functions,
// and a program's RMS services) to testdata/rms200, VMS 7.1's on simh
// (docs/planning/PHASE-200 - RMS and DCL on tape.md, subtask 8). It
// runs the whole probe at govax, a multiuser system named as the VAX
// was and dated as its run was, and compares each case but S00 and S01
// (each system's own setup) with VMS's capture after rms200Masks, and
// the reels govax wrote with VMS's, byte for byte.
//
// With RMS200_DUMP naming a file, govax's capture is written there; with
// RMS200_CASES naming a directory, each case's masked text is written
// there, as ID.vms and ID.govax, for diff, and the reels govax wrote.
func TestRMS200Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := newANS199System(t, rms200Start)

	// C08 isn't run: VMS 7.1 hung in it, in F$FILE_ATTRIBUTES of V.TXT,
	// and the procedure's loop over F$SEARCH of a name with no wildcard,
	// which finds the file at every call, never ends at govax
	// (rms200Differ). TestTapeFileAttributes holds govax to the part VMS
	// ran.
	fetched := t.TempDir()
	res, _ := s.RunProbeSelecting(filepath.Join(rms200Dir, "rms200.probe"), fetched,
		termscript.Selection{Passed: []string{"C08"}})

	if dump := os.Getenv("RMS200_DUMP"); dump != "" {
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

	got := rms200Cases(rec)
	want := rms200Cases(mustReadRecord(t, filepath.Join(rms200Dir, "vax", "rms200.capture")))

	if dir := os.Getenv("RMS200_CASES"); dir != "" {
		for id, text := range got {
			_ = os.WriteFile(filepath.Join(dir, id+".govax"), []byte(text), 0o644)
			_ = os.WriteFile(filepath.Join(dir, id+".vms"), []byte(want[id]), 0o644)
		}

		for _, reel := range rms200Reels {
			if data, err := os.ReadFile(filepath.Join(fetched, "vax", reel)); err == nil {
				_ = os.WriteFile(filepath.Join(dir, reel), data, 0o644)
			}
		}
	}

	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	for _, id := range ids {
		if id == "S00" || id == "S01" {
			continue
		}

		g, ok := got[id]
		if !ok && id == "C08" {
			continue
		}

		if !ok {
			t.Errorf("%s: govax's run has no such case", id)

			continue
		}

		if where, hung := rms200Hung[id]; hung {
			before, _, found := strings.Cut(want[id], "Interrupt")
			if i := strings.LastIndexByte(before, '\n'); i >= 0 {
				before = before[:i+1]
			}

			if !found {
				t.Errorf("%s: VMS's record has no interrupt now: take it out of rms200Hung (%s)", id, where)
			} else if !strings.HasPrefix(g, before) {
				t.Errorf("%s differs from VMS's record before the interrupt:\n%s", id, lineDiff(before, g[:min(len(g), len(before))]))
			}

			continue
		}

		reason, listed := rms200Differ[id]

		switch {
		case g == want[id] && listed:
			t.Errorf("%s matches VMS's record now: take it out of rms200Differ (%s)", id, reason)
		case g != want[id] && !listed:
			t.Errorf("%s differs from VMS's record:\n%s", id, lineDiff(want[id], g))
		}
	}

	// The reels VMS wrote, byte for byte.
	for _, reel := range rms200Reels {
		w, err := os.ReadFile(filepath.Join(rms200Dir, "vax", reel))
		if err != nil {
			t.Fatal(err)
		}

		g, err := os.ReadFile(filepath.Join(fetched, "vax", reel))
		if err != nil {
			t.Errorf("%s: %v", reel, err)

			continue
		}

		compareReels(t, reel, tapRecords(g), tapRecords(w), rms200ReelDiffer[reel])
	}
}

// rms200Masks even out what can't read the same on two systems, in
// order: ans199's (carriage returns gone among them), then what this
// probe adds.
var rms200Masks = append(append([]struct {
	re   *regexp.Regexp
	with string
}{}, ans199Masks...), []struct {
	re   *regexp.Regexp
	with string
}{
	// The STV of a program's $CREATE and $OPEN, the channel the file is
	// open on in VMS 7.1, and $DISPLAY's, what the stack held: govax
	// gives 0 for each (rmstape.go).
	{regexp.MustCompile(`(?m)^STS=%X(0001[0-9A-F]{3}[13579BDF]) STV=%X[0-9A-F]{8}$`), "STS=%X${1} STV=%X00000000"},
	// A form feed typed at the terminal: the line feeds to the next
	// page's top, as many as the rows since the last one leave, which
	// count back to the login, the two systems' own (C04's FTN.TXT).
	{regexp.MustCompile(`\n{3,}`), "\n(the line feeds of a form feed)\n"},
	// F$FILE_ATTRIBUTES's VERLIMIT and DIRECTORY, which VMS 7.1 didn't
	// have (CLI-W-IVKEYW) and govax gives as VMS 7.3 does.
	{regexp.MustCompile(`(?:%DCL-W-IVKEYW, unrecognized keyword - check validity and spelling\n \\(?:VERLIMIT|DIRECTORY)\\\n)?#  (VERLIMIT|DIRECTORY) = [^\n]*`), "#  ${1} = (VMS 7.3's item)"},
}...)

// rms200Cases is each case's output, by case id, with rms200Masks
// applied.
func rms200Cases(rec *termscript.Record) map[string]string {
	cases := map[string]string{}

	for _, c := range rec.Cases {
		var out []byte
		for _, p := range c.Pieces {
			out = append(out, p.Output...)
		}

		text := string(out)
		for _, m := range rms200Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		cases[c.ID] = text
	}

	return cases
}
