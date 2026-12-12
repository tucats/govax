package multitest_test

import (
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// The nokeypad probe's oracle (docs/planning/PHASE-168 - EDT nokeypad
// commands.md, subtask 9). testdata/edt168's scripts typed their keys at
// VMS 7.1 on simh, in hardcopy change mode, and vax/*.capture is what VMS
// sent; TestEDT168Oracle types the same keys at govax and compares case
// by case, as TestEDT166Oracle does (runEDTOracle). internal/edt's
// TestProbeSessions holds every byte of each EDT session to the same
// captures; this holds the whole system's: DCL, the files, the terminal.

// edt168Scripts are the probe's scripts, in the order they ran.
var edt168Scripts = []string{"edt168", "edt168b", "edt168c", "edt168d"}

// edt168Theirs are the cases whose output differs from VMS's for want of
// what a later phase builds, or of what isn't EDT's, with the reason.
var edt168Theirs = map[string]string{
	"edt168 S01":  "the VAX's own setup (its directory left from a run before)",
	"edt168b S03": "the VAX's own setup (its directory left from a run before)",
	"edt168c S04": "the VAX's own setup (its directory left from a run before)",
	"edt168d S05": "the VAX's own setup (its directory left from a run before)",

	"edt168b X01": "DEFK's key read: a line read, echoed, stands in until Phase 169's key reads (Decision 9)",
	"edt168c Y06": "HELP's diagram and pages are EDTHELP.HLB's text, govax's own words (Phase 166's Decision 11)",
	"edt168d Z06": "HELP's diagram and pages are EDTHELP.HLB's text, govax's own words (Phase 166's Decision 11)",
}

// edt168Unset are the line numbers VMS left unset on a PASTE's last,
// partial line at [EOB] (DEVIATIONS.md), and govax's for that line, as
// TYPE shows them.
var edt168Unset = map[string][2]string{
	"edt168c Y04": {"1159131213.58095 ", "    8       "},
	"edt168d Z04": {"    0.00002 ", "    9       "},
}

// edt168Skip are the steps the oracle compares cases without: what isn't
// EDT's. Every other step of these cases is held to VMS.
var edt168Skip = map[string]edtSkip{
	"*": {[]string{`TYPE "DUMP`, `TYPE "SET TERMINAL/DEVICE_TYPE`},
		"DUMP's layout and the files' allocation, and SET TERMINAL's sequence on the VAX, aren't EDT's"},
}

// TestEDT168Oracle runs the probe's scripts at govax and compares.
func TestEDT168Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	runEDTOracle(t, edtOracle{
		dir:     filepath.Join("..", "..", "testdata", "edt168"),
		scripts: edt168Scripts,
		theirs:  edt168Theirs,
		skip:    edt168Skip,
		unset:   edt168Unset,
		dump:    "GOVAX_EDT168_DUMP",
	})
}
