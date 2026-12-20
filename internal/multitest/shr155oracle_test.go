package multitest_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The Phase 155 sharing oracle (docs/planning/PHASE-155 - library
// updates.md, subtask 11): the shr155 probe's script typed at a
// multiuser govax's console as the probe's driver typed it at VMS 7.1's,
// and what govax sends the terminal compared with what VMS sent, one SEND
// at a time, as the Phase 150 oracle does (opr150oracle_test.go's opening
// comment).
//
// Each case spawns a subprocess that opens a file (S155H.COM: to write,
// to write shared, to update, to read) and holds it, then has the console
// type the commands that read, copy, append to, delete, purge, assemble,
// link, run, or execute it: which of them are refused, with which
// message and $STATUS, and which go ahead. The probe's WAITs of three
// seconds, for a holder to open its file, are half a second here.
//
// The replay's system is set up as the VAX was by S155.COM: the probe's
// files written to SYS$SYSDEVICE:[S155], then assembled, linked, and
// copied there at the console.

// shr155Probe is the shr155 probe's directory, from this package's.
var shr155Probe = filepath.Join("..", "..", "testdata", "shr155")

// shr155Times are the times the probe types and the replay's, which the
// replay types instead and the masks give back.
var shr155Times = []struct{ vms, govax string }{
	{"WAIT 00:00:03", "WAIT 00:00:00.50"},
}

// shr155Masks are the probe's own masks, after oracleMasks: DECdtss's
// OPCOM events, the librarian's name, and the replay's times (as
// lbr155Masks).
var shr155Masks = []oracleMask{
	{re: regexp.MustCompile(`(?s)\a%{11}  OPCOM  [^\n]*%{11}\nMessage from user SYSTEM on GOVAX\nEvent: [^\n]*DTSS,.*?streamUid[^\n]*\n\n\n`), with: ""},
	{re: regexp.MustCompile(`Creator:  GOVAX Librarian( V\S*)?`), with: "Creator:  Librarian T09-20"},
	{fn: func(piece string) string {
		for _, t := range shr155Times {
			piece = strings.ReplaceAll(piece, t.govax, t.vms)
		}

		return piece
	}},
}

// shr155Differences are the pieces govax sends otherwise than VMS 7.1
// did, by case and SEND, and why. Those that are govax's own are
// DEVIATIONS.md's (its Phase 155 entry); the rest are the run's.
var shr155Differences = map[string]string{
	// The run's. VMS 7.1 echoed U1#7's line while OPCOM wrote, and the
	// driver typed it again; after U1#16, R1#2, R1#14, and M1#6's WAIT
	// DCL command, the driver's WAIT for "$ " took the prompt before it,
	// so the next SEND went before its prompt, and VMS's log has each
	// SEND's output in a later piece. The pieces joined are govax's.
	"U1#7":  "VMS echoed the line in parts around an OPCOM message, the driver typing it again; the command's output is govax's",
	"U1#16": "the WAIT's prompt came in the next piece of VMS's log (this group's comment)",
	"U1#17": "as U1#16: the next SEND was typed before the prompt",
	"U1#18": "as U1#16: VMS's piece has U1#17's output",
	"R1#1":  "as U1#16: VMS's piece has U1#18's output",
	"R1#2":  "as U1#16",
	"R1#3":  "as U1#16",
	"R1#4":  "as U1#16: VMS's piece has R1#3's output",
	"R1#14": "as U1#16",
	"R1#15": "as U1#16",
	"R1#16": "as U1#16",
	"M1#1":  "as U1#16: VMS's piece has R1#15 and R1#16's output",
	"M1#2":  "as U1#16",
	"M1#3":  "as U1#16",
	"M1#4":  "as U1#16: VMS's piece has M1#3's output",
	"M1#6":  "as U1#16",
	"M1#7":  "as U1#16",
	"M1#8":  "as U1#16: VMS's piece has M1#7's output",

	// govax's, and X1#3's device the run's.
	"W1#3":  "a file open to write is 0/6 blocks on VMS (its record still in RMS's buffer, six blocks allocated); govax's is 1/3",
	"W1#27": "a file DCL's OPEN/WRITE made is 1/6 blocks on VMS, 1/3 on govax",
	"W2#3":  "the shared writer's record is still in its RMS buffer on VMS, so TYPE shows nothing; govax writes it through",
	"W2#7":  "as W2#3: VMS's SEARCH finds no records (NULLFILE)",
	"W2#8":  "as W2#7: $STATUS is SEARCH's NOMATCHES on VMS",
	"W2#15": "as W1#3",
	"W3#3":  "as W2#3",
	"X1#3":  "IMGNAME names the device with its node (GOVAX$DUA0:) on VMS; govax's has none, and the replay's system disk is DUA1",
	"Z99#1": "as W1#27: the subprocesses' logs are 1/6 blocks on VMS",
	"Z99#3": "govax's SHOW PROCESS has no /SUBPROCESSES",
	"Z99#4": "as Z99#3: $STATUS after it",
}

// TestShr155Oracle replays the shr155 probe (this file's opening
// comment).
func TestShr155Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	want := oracleLog(t, filepath.Join(shr155Probe, "vax", "s155.raw"))

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Budget: 3 * time.Minute})

	for _, cmd := range []string{
		"DEFINE/SYSTEM/EXECUTIVE_MODE/TRANSLATION_ATTRIBUTES=CONCEALED SYS$SYSDEVICE DUA1:",
		"CREATE/DIRECTORY SYS$SYSDEVICE:[S155]",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	for _, name := range []string{"S155H.COM", "S155M.MAR", "S155C.COM", "ONE.TXT", "RD.TXT", "UPD.TXT"} {
		data, err := os.ReadFile(filepath.Join(shr155Probe, strings.ToLower(name)))
		if err != nil {
			t.Fatal(err)
		}

		s.WriteFile("SYS$SYSDEVICE:[S155]"+name, strings.Split(strings.TrimRight(string(data), "\n"), "\n")...)
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type(
		"SET DEFAULT SYS$SYSDEVICE:[S155]",
		"MACRO S155M", "LINK S155M", "COPY S155M.OBJ S155L.OBJ", "COPY S155M.EXE S155X.EXE",
		"LIBRARY/CREATE/TEXT S155 ONE.TXT",
		"WRITE SYS$OUTPUT \"S155 IS SET UP\"",
	)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if got := op.Transcript(); !strings.Contains(got, "S155 IS SET UP") || strings.Contains(got, "-E-") || strings.Contains(got, "-F-") {
		t.Fatalf("the setup:\n%s", got)
	}

	r := newOracleReplay(s, op)

	var ids []string

	for _, c := range oracleScript(t, filepath.Join(shr155Probe, "s155.script")) {
		for i := range c.steps {
			for _, tm := range shr155Times {
				c.steps[i].text = strings.ReplaceAll(c.steps[i].text, tm.vms, tm.govax)
			}
		}

		ids = append(ids, c.id)
		r.add(c)
	}

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if out := os.Getenv("SHR155_LOG"); out != "" {
		_ = os.WriteFile(out, []byte(op.RawOutput()), 0o600)
	}

	oracleCompareWith(t, oracleRules{masks: shr155Masks, differences: shr155Differences}, ids, want, r.pieces())
}
