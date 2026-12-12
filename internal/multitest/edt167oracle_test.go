package multitest_test

import (
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// The line mode probe's oracle (docs/planning/PHASE-167 - EDT line
// mode.md, subtask 9). testdata/edt167's three scripts typed their keys
// at VMS 7.1 on simh, and vax/*.capture is what VMS sent;
// TestEDT167Oracle types the same keys at govax and compares case by
// case, as TestEDT166Oracle does (runEDTOracle).

// edt167Scripts are the probe's scripts, in the order they ran.
var edt167Scripts = []string{"edt167", "edt167b", "edt167c"}

// edt167Theirs are the cases whose output differs from VMS's for want of
// what a later phase builds, or of what isn't EDT's, with the reason.
var edt167Theirs = map[string]string{
	"edt167 N01":  "a Ctrl/C in a long TYPE stops after the line being shown (DEVIATIONS.md)",
	"edt167b V01": "a batch job's log: the oracle's system runs no queue manager (TestEDT167Files reads a log)",
	"edt167b Z03": "JOB.LOG, V01's batch job's log, isn't there",
	"edt167c X07": "JOB.LOG, V01's batch job's log, isn't there",
}

// edt167Skip are the steps the oracle compares cases without: what isn't
// EDT's, and what govax does its own way on purpose or until a later
// phase. Every other step of these cases is held to VMS.
var edt167Skip = map[string]edtSkip{
	"*": {[]string{`TYPE "DUMP`, `TYPE "SET TERMINAL/DEVICE_TYPE`},
		"DUMP's layout and the files' allocation, and SET TERMINAL's sequence on the VAX, aren't EDT's"},
	"edt167b G01": {[]string{`TYPE "SHOW HELP"`, `TYPE "SHOW VERSION"`},
		"SHOW VERSION is govax's (Phase 166's Decision 13); " + edt167SysCommon},
	"edt167b G02": {[]string{`TYPE "SHOW HELP"`, `TYPE "SET HELP MYHELP"`}, edt167SysCommon},
	"edt167b Z02": {[]string{`TYPE "SHOW VE"`, `TYPE "SHOW VERS"`, `TYPE "SHOW H"`},
		"SHOW VERSION is govax's (Phase 166's Decision 13); " + edt167SysCommon},
}

// edt167SysCommon is why SHOW HELP isn't compared: the VAX found
// EDTHELP.HLB in SYS$COMMON:[SYSHLP], SYS$SYSROOT being a search list of
// SYS$SPECIFIC and SYS$COMMON, while govax's SYS$SYSROOT is one
// directory tree, so the library's name differs in that word alone.
const edt167SysCommon = "the system root's directories aren't EDT's (SYS$COMMON on the VAX, SYS$SYSROOT at govax)"

// TestEDT167Oracle runs the probe's scripts at govax and compares.
func TestEDT167Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	runEDTOracle(t, edtOracle{
		dir:     filepath.Join("..", "..", "testdata", "edt167"),
		scripts: edt167Scripts,
		theirs:  edt167Theirs,
		skip:    edt167Skip,
		dump:    "GOVAX_EDT167_DUMP",
	})
}
