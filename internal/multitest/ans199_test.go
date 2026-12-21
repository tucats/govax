package multitest_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmsdef"
)

// ans199Dir is the probe's directory.
var ans199Dir = filepath.Join("..", "..", "testdata", "ans199")

// ans199Differ are the cases govax doesn't yet run as VMS 7.1 did, each
// with the reason. The oracle checks the list for stale entries: a case
// listed here that matches is an error, so that the list shrinks as
// govax is brought to VMS.
var ans199Differ = map[string]string{}

// ans199ReelDiffer are the records of the reels VMS wrote, by reel and
// record number (from 0, a tape mark counting as one), that govax
// doesn't yet write as VMS 7.1 did, with the reason; the oracle checks
// it for stale entries too.
var ans199ReelDiffer = map[string]map[int]string{
	"prot.tap": {
		0: "VOL1 of a volume INITIALIZE/PROTECTION wrote: VMS's accessibility '1' and label version '4' (ans199b)",
		1: "VOL2: VMS's encoding of the protection and owner, \"D%C000200A00200\" (ans199b)",
		2: "HDR1: VMS's accessibility '1' on a protected volume (ans199b)",
		6: "EOF1: as HDR1",
	},
}

// ans199Start is when VMS's run of the probe began (its capture's dates):
// govax's clock starts there, so that the labels it writes carry the
// dates VMS's did and the reels can be compared byte for byte.
var ans199Start = time.Date(2026, 12, 20, 20, 45, 0, 0, time.Local)

// TestANS199Oracle holds govax's ANSI tape volumes (INITIALIZE, MOUNT,
// and the magnetic tape ACP's functions) to testdata/ans199, VMS 7.1's
// on simh (docs/planning/PHASE-199 - ANSI tape volumes.md, subtask 7).
// It runs the whole probe at govax, a multiuser system named as the VAX
// was and dated as its run was, and compares each case but S00 (each
// system's own setup) with VMS's capture after ans199Masks, and the
// reels govax wrote with VMS's, byte for byte.
//
// With ANS199_DUMP naming a file, govax's capture is written there; with
// ANS199_CASES naming a directory, each case's masked text is written
// there, as ID.vms and ID.govax, for diff, and the reels govax wrote.
func TestANS199Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := newANS199System(t, ans199Start)

	fetched := t.TempDir()
	res, _ := s.RunProbeSelecting(filepath.Join(ans199Dir, "ans199.probe"), fetched, termscript.Selection{})

	if dump := os.Getenv("ANS199_DUMP"); dump != "" {
		if err := os.WriteFile(dump, []byte(res.Capture), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v\n%s", res.Failures, res.Capture)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := ans199Cases(rec)
	want := ans199Cases(mustReadRecord(t, filepath.Join(ans199Dir, "vax", "ans199.capture")))

	if dir := os.Getenv("ANS199_CASES"); dir != "" {
		for id, text := range got {
			_ = os.WriteFile(filepath.Join(dir, id+".govax"), []byte(text), 0o644)
			_ = os.WriteFile(filepath.Join(dir, id+".vms"), []byte(want[id]), 0o644)
		}

		for _, reel := range []string{"scratch.tap", "prot.tap", "access.tap"} {
			if data, err := os.ReadFile(filepath.Join(fetched, "vax", reel)); err == nil {
				_ = os.WriteFile(filepath.Join(dir, reel), data, 0o644)
			}
		}
	}

	ids := make([]string, 0, len(got))
	for id := range got {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	for _, id := range ids {
		if id == "S00" {
			continue
		}

		w, ok := want[id]
		if !ok {
			t.Errorf("%s: VMS's capture has no such case", id)

			continue
		}

		reason, listed := ans199Differ[id]

		switch {
		case got[id] == w && listed:
			t.Errorf("%s matches VMS's record now: take it out of ans199Differ (%s)", id, reason)
		case got[id] != w && !listed:
			t.Errorf("%s differs from VMS's record:\n%s", id, lineDiff(w, got[id]))
		}
	}

	// The reels VMS wrote, byte for byte.
	for _, reel := range []string{"scratch.tap", "prot.tap", "access.tap"} {
		w, err := os.ReadFile(filepath.Join(ans199Dir, "vax", reel))
		if err != nil {
			t.Fatal(err)
		}

		g, err := os.ReadFile(filepath.Join(fetched, "vax", reel))
		if err != nil {
			t.Errorf("%s: %v", reel, err)

			continue
		}

		compareReels(t, reel, tapRecords(g), tapRecords(w), ans199ReelDiffer[reel])
	}
}

// compareReels compares the records govax wrote on a reel with VMS's,
// record by record, those differ lists excepted (and checked for
// staleness).
func compareReels(t *testing.T, reel string, got, want [][]byte, differ map[int]string) {
	t.Helper()

	if len(got) != len(want) {
		t.Errorf("%s: govax wrote %d records, VMS %d", reel, len(got), len(want))
	}

	for i := range min(len(got), len(want)) {
		same := bytes.Equal(got[i], want[i]) && (got[i] == nil) == (want[i] == nil)
		reason, listed := differ[i]

		switch {
		case same && listed:
			t.Errorf("%s record %d matches VMS's now: take it out of ans199ReelDiffer (%s)", reel, i, reason)
		case !same && !listed:
			t.Errorf("%s record %d:\n%q\nVMS's\n%q", reel, i, got[i], want[i])
		}
	}
}

// tapRecords splits a .tap image into its records, a tape mark as nil,
// up to an end-of-medium marker or the end of the data
// (docs/planning/TAPE-FORMAT.md: each record its length as a
// little-endian longword before and after it, padded to an even length).
func tapRecords(image []byte) [][]byte {
	var records [][]byte

	for len(image) >= 4 {
		n := binary.LittleEndian.Uint32(image)
		if n == 0xFFFFFFFF {
			break
		}

		if n == 0 {
			records = append(records, nil)
			image = image[4:]

			continue
		}

		n &= 0x00FFFFFF

		size := 8 + int(n+n&1)
		if size > len(image) {
			records = append(records, image) // what is left, as one record

			break
		}

		records = append(records, image[4:4+n])
		image = image[size:]
	}

	return records
}

// newANS199System is the system ans199's probes run at: a multiuser
// govax named as the simh VAX is, its clock started at start (a VMS
// run's start, so that the labels govax writes carry its dates), DEFAULT
// named as the VAX names [200,200], and SYSTEM logged in at the console.
func newANS199System(t *testing.T, start time.Time) *multitest.System {
	t.Helper()

	s := multitest.New(t, multitest.Options{System: true, ConsoleDialog: true, SystemVolume: true})
	s.C.RTL.System.NodeName = "SIMVAX"
	s.C.RTL.System.HostName = ""

	began := time.Now()
	s.C.RTL.System.Clock = func() uint64 {
		return vmsdef.Time(start.Add(time.Since(began)))
	}

	// The probe's VAX names [200,200], DEFAULT's UIC, DEFAULT (ans199's
	// P01 owner UIC), as its rights database had the account's
	// identifier.
	if st := s.C.RTL.AddIdentifier("DEFAULT", 0o200<<16|0o200, 0); st != 1 {
		t.Fatalf("DEFAULT's identifier: %#x", st)
	}

	s.SetPassword("SYSTEM", "SECRET199")

	if res := s.Console().RunScript("LOGIN SYSTEM\n", passwordMap{"SYSTEM": "SECRET199"}); len(res.Failures) > 0 {
		t.Fatalf("LOGIN SYSTEM: %v\n%s", res.Failures, s.Console().Text())
	}

	return s
}

// ans199Masks even out what can't read the same on two systems, in
// order: drv198's, and what a run's history leaves on a drive.
var ans199Masks = append([]struct {
	re   *regexp.Regexp
	with string
}{
	// The operations a drive has completed, which the ACP's own I/O and
	// every case before count up, and its lock name, which VMS 7.1's
	// F$GETDVI gives for a drive mounted with labels as an address.
	{regexp.MustCompile(`#  OPCNT = %X[0-9A-F]{8}`), "#  OPCNT = %X........"},
	{regexp.MustCompile(`(Operations completed) +\d+`), "${1} n"},
	{regexp.MustCompile(`#  DEVLOCKNAM = [^\n]*`), "#  DEVLOCKNAM = lock name"},
	// SHOW PROCESS's process ID.
	{regexp.MustCompile(`(Process ID: +)[0-9A-F]{8}`), "${1}pid....."},
}, drv198Masks...)

// ans199Cases is each case's output, by case id, with ans199Masks
// applied.
func ans199Cases(rec *termscript.Record) map[string]string {
	cases := map[string]string{}

	for _, c := range rec.Cases {
		var out []byte
		for _, p := range c.Pieces {
			out = append(out, p.Output...)
		}

		text := string(out)
		for _, m := range ans199Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		cases[c.ID] = text
	}

	return cases
}
