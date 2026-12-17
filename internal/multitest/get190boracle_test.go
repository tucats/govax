package multitest_test

import (
	"bytes"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// TestGet190bOracle holds the terminal driver's item-list reads, read
// verify, and RMS's RAB$V_ETO to testdata/get190b, VMS 7.1's answers
// (docs/planning/PHASE-190 - terminal GET.md, subtask 9), by running the
// probe itself at govax, as `govax probe` runs it through the govax
// connection, and comparing each case's output with VMS's capture byte
// for byte: the prompts, the echo, the rows, and IL190's lines (R0, the
// IOSB's two longwords, RMS's STS and STV, the buffer's bytes).
//
// S00 shows the VMS version and SHOW TERMINAL's characteristics, the
// simh VAX console's own, and is left out. The capture splits the
// output at a case's start, so a line DCL ends while CLEAN waits can
// fall at the end of one case at govax and at the start of the next at
// VMS: one CR LF at either end of a case is left out. E07, the last
// case, runs on into the probe's closing commands and, at VMS, the
// system's shutdown: it is compared up to the first of them. V43's read
// never ends, at VMS as at govax (Return at an ANY position sends the
// cursor back to the field's start): its case is recovered by Ctrl/Y
// in both, and no other case may fail. get190bPending lists the cases
// govax can't run yet, each checked to still differ.
//
// The probe takes about two and a half minutes, most of it the script's
// SLEEPs and the waits FINISH gives a read that may still be waiting.
func TestGet190bOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	want := get190bCases(mustReadRecord(t, filepath.Join(get190bDir, "vax", "get190b.capture")))
	if len(want) != 85 {
		t.Fatalf("VMS's record has %d cases after S00, want 85", len(want))
	}

	// The host's clock, as `govax probe` runs: Q06's read has a time
	// limit of 3 seconds, which the quantum clock would skip while the
	// system is idle.
	s := multitest.New(t, multitest.Options{
		DrivenConsole: true, SystemVolume: true, Budget: 8 * time.Minute,
		Settings: map[string]string{"vax.hardware.clock": "true"},
	})

	res, _ := s.RunProbe(filepath.Join(get190bDir, "get190b.probe"), t.TempDir())

	for _, c := range res.Cases {
		wantOutcome := termscript.Passed
		if c.ID == "V43" {
			wantOutcome = termscript.Recovered
		}

		if c.Outcome != wantOutcome {
			t.Errorf("%s %s, want %s", c.ID, c.Outcome, wantOutcome)
		}
	}

	if len(res.Failures) != 1 {
		t.Fatalf("the probe's failures: %+v, want V43's alone\n%s", res.Failures, res.Capture)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := get190bCases(rec)

	for id, why := range get190bPending {
		if got[id] == want[id] {
			t.Errorf("%s is listed as pending (%s), but matches VMS's record", id, why)
		}

		delete(got, id)
		delete(want, id)
	}

	for id, w := range want {
		g, ok := got[id]
		if !ok {
			t.Errorf("%s: govax's run has no such case", id)

			continue
		}

		if g != w {
			t.Errorf("%s differs from VMS's record:\ngot  %q\nwant %q", id, g, w)
		}
	}
}

// get190bDir is the probe's directory.
var get190bDir = filepath.Join("..", "..", "testdata", "get190b")

// get190bPending is the cases govax can't run yet, and why: none.
var get190bPending = map[string]string{}

// get190bClosing is where the probe's closing commands start, after
// E07's read.
var get190bClosing = regexp.MustCompile(`\r\x00\$ SET DEFAULT SYS\$LOGIN`)

// get190bCases is each case's output but S00's, by case id: one CR LF
// at either end left out, and E07's cut where the closing commands start.
func get190bCases(rec *termscript.Record) map[string]string {
	cases := map[string]string{}

	for _, c := range rec.Cases {
		if c.ID == "S00" {
			continue
		}

		var out []byte
		for _, p := range c.Pieces {
			out = append(out, p.Output...)
		}

		if c.ID == "E07" {
			if loc := get190bClosing.FindIndex(out); loc != nil {
				out = out[:loc[0]]
			}
		}

		out = bytes.TrimPrefix(out, []byte("\r\n"))
		out = bytes.TrimSuffix(out, []byte("\r\n"))
		cases[c.ID] = string(out)
	}

	return cases
}
