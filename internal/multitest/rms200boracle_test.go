package multitest_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmsdef"
)

// rms200bDir is the second probe's directory.
var rms200bDir = filepath.Join("..", "..", "testdata", "rms200b")

// rms200bDiffer are the cases govax doesn't yet run as VMS 7.1 did,
// each with the reason; the oracle checks the list for stale entries.
var rms200bDiffer = map[string]string{
	"R02": "the job's end: VMS 7.1's, stopped after its request was aborted, \"terminated with error status\" JOBABORT though its procedure went on " +
		"(its DISMOUNT perhaps behind the ACP's wait for the volume, the process then deleted: unconfirmed); govax's completed, as mnt191's H02 did",
}

// rms200bReelDiffer are the records of the reels VMS wrote, by reel and
// record number, that govax doesn't yet write as VMS 7.1 did, with the
// reason.
var rms200bReelDiffer = map[string]map[int]string{}

// rms200bReels are the reels the probe brings back.
var rms200bReels = []string{"set1.tap", "set2.tap", "set3.tap", "set4.tap", "wrong.tap", "set5.tap", "scratch.tap", "set6.tap", "blank.tap"}

// rms200bStart is when VMS's run of the probe began (its capture's
// dates).
var rms200bStart = time.Date(2026, 12, 21, 9, 13, 0, 0, time.Local)

// TestRMS200bOracle holds govax's tape volume sets to testdata/rms200b,
// VMS 7.1's on simh (docs/planning/PHASE-200 - RMS and DCL on tape.md,
// subtask 9f). It runs the whole probe at govax, a multiuser system
// named as the VAX was and dated as its run was, and compares each case
// but S00 with VMS's capture after rms200bMasks, and the reels govax
// wrote with VMS's, byte for byte.
//
// With RMS200B_DUMP naming a file, govax's capture is written there;
// with RMS200B_CASES naming a directory, each case's masked text is
// written there, as ID.vms and ID.govax, and the reels govax wrote;
// RMS200B_ONLY names the cases to run (a selection), the others not
// compared.
func TestRMS200bOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := newRMS200bSystem(t)

	fetched := t.TempDir()
	res, _ := s.RunProbeSelecting(filepath.Join(rms200bDir, "rms200b.probe"), fetched,
		termscript.Selection{Cases: os.Getenv("RMS200B_ONLY")})

	if dump := os.Getenv("RMS200B_DUMP"); dump != "" {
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

	got := rms200bCases(rec)
	want := rms200bCases(mustReadRecord(t, filepath.Join(rms200bDir, "vax", "rms200b.capture")))

	if dir := os.Getenv("RMS200B_CASES"); dir != "" {
		for id, text := range got {
			_ = os.WriteFile(filepath.Join(dir, id+".govax"), []byte(text), 0o644)
			_ = os.WriteFile(filepath.Join(dir, id+".vms"), []byte(want[id]), 0o644)
		}

		for _, reel := range rms200bReels {
			if data, err := os.ReadFile(filepath.Join(fetched, "vax", reel)); err == nil {
				_ = os.WriteFile(filepath.Join(dir, reel), data, 0o644)
			}
		}
	}

	only := os.Getenv("RMS200B_ONLY")

	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	for _, id := range ids {
		if id == "S00" || only != "" && !strings.Contains(","+only+",", ","+id+",") {
			continue
		}

		reason, listed := rms200bDiffer[id]

		g, ok := got[id]
		if !ok {
			if !listed {
				t.Errorf("%s: govax's run has no such case", id)
			}

			continue
		}

		switch {
		case g == want[id] && listed:
			t.Errorf("%s matches VMS's record now: take it out of rms200bDiffer (%s)", id, reason)
		case g != want[id] && !listed:
			t.Errorf("%s differs from VMS's record:\n%s", id, lineDiff(want[id], g))
		}
	}

	if only != "" {
		return
	}

	// The reels VMS wrote, byte for byte.
	for _, reel := range rms200bReels {
		w, err := os.ReadFile(filepath.Join(rms200bDir, "vax", reel))
		if err != nil {
			t.Fatal(err)
		}

		g, err := os.ReadFile(filepath.Join(fetched, "vax", reel))
		if err != nil {
			t.Errorf("%s: %v", reel, err)

			continue
		}

		compareReels(t, reel, tapRecords(g), tapRecords(w), rms200bReelDiffer[reel])
	}
}

// rms200bMasks even out what can't read the same on two systems, in
// order: rms200's, then what this probe adds.
var rms200bMasks = append(append([]struct {
	re   *regexp.Regexp
	with string
}{}, rms200Masks...), []struct {
	re   *regexp.Regexp
	with string
}{
	// simh's console as a reel is changed: what the VAX never sees
	// (drv198's mask, with the DETACH of an empty drive, the capacity
	// set before an ATTACH, and a command typed twice).
	// The block goes with the line ends before it, so that what was
	// typed at the prompt meanwhile (a REPLY) stays on the prompt's line.
	{regexp.MustCompile(`\n+Simulation stopped, PC: [^\n]*\n(?:(?:sim> [^\n]*|%SIM-INFO: [^\n]*|Unit not attached|Simulation stopped, PC: [^\n]*|)\n)*?sim> CONTINUE\n`), ""},
	// Blank lines, which the two systems' broadcasts and simh's console
	// leave in different numbers, and rms200's form feeds among them.
	{regexp.MustCompile(`\(the line feeds of a form feed\)\n`), ""},
	{regexp.MustCompile(`(?m)^[ \t]*\n`), ""},
	// OPCOM's acknowledgment of a REPLY, timed.
	{regexp.MustCompile(`\d\d:\d\d:\d\d\.\d\d, (request \d+ was)`), "hh:mm:ss, ${1}"},
	// A batch job's accounting, the two systems' own, its last line
	// wrapped at VMS's width.
	{regexp.MustCompile(`(?s)  Accounting information:\n.*?Elapsed time:[^\n]*(?:\n[0-9.]+)?`), "  Accounting information: ..."},
	// COPY's message, wrapped at the width by TYPE where the probes'
	// disk's name puts it, and the disk's name (mnt193's mask).
	{regexp.MustCompile(`(%COPY-S-COPIED, [^\n]*)\n([^\n]*\))`), "${1}${2}"},
	{regexp.MustCompile(`DISK\$PROBES:`), "DUA1:"},
}...)

// rms200bCases is each case's output, by case id, with rms200bMasks
// applied.
func rms200bCases(rec *termscript.Record) map[string]string {
	cases := map[string]string{}

	for _, c := range rec.Cases {
		var out []byte
		for _, p := range c.Pieces {
			out = append(out, p.Output...)
		}

		text := string(out)
		for _, m := range rms200bMasks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		cases[c.ID] = text
	}

	return cases
}

// newRMS200bSystem is a multiuser system for rms200b, named as the VAX
// was and dated as its run was, SYSTEM logged in at the console (the
// operator's terminal, every class enabled), with a queue manager for
// the probe's batch jobs.
func newRMS200bSystem(t *testing.T) *multitest.System {
	t.Helper()

	s := multitest.New(t, multitest.Options{System: true, ConsoleDialog: true, SystemVolume: true, Budget: 40 * time.Minute})
	s.C.RTL.System.NodeName = "SIMVAX"
	s.C.RTL.System.HostName = ""
	s.VAXSylogin()

	began := time.Now()
	s.C.RTL.System.Clock = func() uint64 {
		return vmsdef.Time(rms200bStart.Add(time.Since(began)))
	}

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	if out := s.Dispatch("START/QUEUE/MANAGER"); out != "" && (strings.Contains(out, "-E-") || strings.Contains(out, "-F-")) {
		t.Fatalf("START/QUEUE/MANAGER: %s", out)
	}

	s.SetPassword("SYSTEM", "SECRET199")

	if res := s.Console().RunScript("LOGIN SYSTEM\n", passwordMap{"SYSTEM": "SECRET199"}); len(res.Failures) > 0 {
		t.Fatalf("LOGIN SYSTEM: %v\n%s", res.Failures, s.Console().Text())
	}

	return s
}
