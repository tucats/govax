package multitest_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The Phase 155 oracle (docs/planning/PHASE-155 - library updates.md,
// subtask 6): the lbr155 probe's script typed at a multiuser govax's
// console as the probe's driver typed it at VMS 7.1's, and what govax
// sends the terminal compared with what VMS sent, one SEND at a time, as
// the Phase 150 oracle does (opr150oracle_test.go's opening comment).
//
// The probe's commands wait for a library a subprocess holds: on VMS, two
// minutes before they give up, and the holders hold for 20 seconds to
// half an hour. The replay is the same with shorter times, so that it
// takes seconds: the commands' wait is lbr155Wait (dclcmd.SetLibraryWait),
// and the times typed are lbr155Times' (the holders' and DCL's WAITs),
// each masked back to VMS's in both sides' pieces. What the cases show
// (which command waits, how it ends, its message and $STATUS) doesn't
// depend on the times.
//
// The replay's system is set up as the VAX was by L155.COM, the files in
// SYS$SYSDEVICE:[L155] written there directly: the VAX's COPY from the
// exchange volume brought that volume's own files along too (Z99's
// DIRECTORY).

// lbr155Probe is the lbr155 probe's directory, from this package's.
var lbr155Probe = filepath.Join("..", "..", "testdata", "lbr155")

// lbr155Wait is the replay's wait for a held library, VMS's two minutes'.
const lbr155Wait = 3 * time.Second

// lbr155Times are the times the probe types and the replay's, which the
// replay types instead: H01's holder's 20 seconds, and the WAITs that let
// a holder start (3 seconds), finish its log (5), or end (30). Each of
// the replay's is distinct, so the masks give back VMS's.
var lbr155Times = []struct{ vms, govax string }{
	{"HOLD U0020", "HOLD U0002"},
	{"WAIT 00:00:03", "WAIT 00:00:00.50"},
	{"WAIT 00:00:05", "WAIT 00:00:00.30"},
	{"WAIT 00:00:30", "WAIT 00:00:00.70"},
}

// lbr155H07 is H07.COM as the replay has it: its WAIT 30 seconds is 1.5.
const lbr155H07 = "WAIT 00:00:01.50"

// lbr155Masks are the probe's own masks, after oracleMasks.
var lbr155Masks = []oracleMask{
	// DECdtss's events, which the VAX's OPCOM sent its console now and
	// then; govax has no DECdtss.
	{re: regexp.MustCompile(`(?s)\a%{11}  OPCOM  [^\n]*%{11}\nMessage from user SYSTEM on GOVAX\nEvent: [^\n]*DTSS,.*?streamUid[^\n]*\n\n\n`), with: ""},
	// The librarian that made the library: VMS's LIBRARIAN's version,
	// govax's name.
	{re: regexp.MustCompile(`Creator:  GOVAX Librarian( V\S*)?`), with: "Creator:  Librarian T09-20"},
	// The replay's times, VMS's again.
	{fn: func(piece string) string {
		for _, t := range lbr155Times {
			piece = strings.ReplaceAll(piece, t.govax, t.vms)
		}

		return piece
	}},
	{re: regexp.MustCompile(`holding it 2 seconds`), with: "holding it 20 seconds"},
	// The process ids.
	{re: regexp.MustCompile(`Process ID: {3}[0-9A-F]{8}`), with: "Process ID:   pppppppp"},
}

// lbr155Differences are the pieces govax sends otherwise than VMS 7.1
// did, by case and SEND, and why.
var lbr155Differences = map[string]string{
	// The run's.
	"Z99#3": "the VAX's [L155] has the exchange volume's own files too (000000.DIR, INDEXF.SYS, ...), which L155.COM's COPY brought along, and L155.COM itself",

	// govax's (DEVIATIONS.md, Phase 155).
	"H05#4": "LINK names the library by its related file's device as translated (DUA1:), where VMS keeps the concealed SYS$SYSDEVICE:",
	"Z99#2": "govax has no SHOW PROCESS/SUBPROCESSES (IVQUAL)",
}

// TestLbr155Oracle replays the lbr155 probe (this file's opening comment).
func TestLbr155Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	defer dclcmd.SetLibraryWait(lbr155Wait)()

	want := oracleLog(t, filepath.Join(lbr155Probe, "vax", "lbr155.raw"))

	s, op := lbr155Console(t)
	r := newOracleReplay(s, op)

	var ids []string

	for _, c := range oracleScript(t, filepath.Join(lbr155Probe, "lbr155.script")) {
		for i := range c.steps {
			for _, tm := range lbr155Times {
				c.steps[i].text = strings.ReplaceAll(c.steps[i].text, tm.vms, tm.govax)
			}

			// H03's Ctrl/Y keys come ten seconds into LIBRARY's wait, and
			// into its CONTINUE: the replay's, a second, well inside its
			// wait.
			if c.steps[i].op == "SLEEP" {
				c.steps[i].ms = min(c.steps[i].ms, 1000)
			}
		}

		ids = append(ids, c.id)
		r.add(c)
	}

	start := time.Now()

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	t.Logf("the replay took %s", time.Since(start))

	// LBR155_LOG, set, names a file for govax's bytes, to look at.
	if out := os.Getenv("LBR155_LOG"); out != "" {
		_ = os.WriteFile(out, []byte(op.RawOutput()), 0o600)
	}

	oracleCompareWith(t, oracleRules{masks: lbr155Masks, differences: lbr155Differences}, ids, want, r.pieces())
}

// lbr155Console boots a multiuser system, logs SYSTEM in at the console,
// and sets [L155] up there as L155.COM did on the VAX, the default left
// there.
func lbr155Console(t *testing.T) (*multitest.System, *multitest.Line) {
	t.Helper()

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Budget: 3 * time.Minute})

	// The replay's system has no system volume: its SYS$SYSDEVICE is the
	// scratch volume DUA1, concealed, as the VAX's names its system disk.
	for _, cmd := range []string{
		"DEFINE/SYSTEM/EXECUTIVE_MODE/TRANSLATION_ATTRIBUTES=CONCEALED SYS$SYSDEVICE DUA1:",
		"CREATE/DIRECTORY SYS$SYSDEVICE:[L155]",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	for _, name := range []string{
		"LBR155H.MAR", "SUB155.MAR", "MAIN155.MAR", "H07.COM", "ONE.TXT", "TWO.TXT", "THREE.TXT", "FOUR.TXT",
	} {
		data, err := os.ReadFile(filepath.Join(lbr155Probe, strings.ToLower(name)))
		if err != nil {
			t.Fatal(err)
		}

		text := string(data)
		if name == "H07.COM" {
			text = strings.ReplaceAll(text, "WAIT 00:00:30", lbr155H07)
		}

		s.WriteFile("SYS$SYSDEVICE:[L155]"+name, strings.Split(strings.TrimRight(text, "\n"), "\n")...)
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type(
		"SET DEFAULT SYS$SYSDEVICE:[L155]",
		"MACRO LBR155H", "LINK LBR155H", "MACRO SUB155", "MACRO MAIN155",
		"LIBRARY/CREATE/TEXT L155 ONE.TXT", "LIBRARY/CREATE/OBJECT L155O SUB155",
		"HOLD :== $SYS$SYSDEVICE:[L155]LBR155H",
		"WRITE SYS$OUTPUT \"L155 IS SET UP\"",
	)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if got := op.Transcript(); !strings.Contains(got, "L155 IS SET UP") || strings.Contains(got, "-E-") || strings.Contains(got, "-F-") {
		t.Fatalf("the setup:\n%s", got)
	}

	return s, op
}
