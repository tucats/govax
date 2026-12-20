package multitest_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// TestTapeDriveCount: STARTUP.COM defines as many tape drives as
// vax.tape.drives says, MUA0: up, none for 0, so that a site may have
// fewer, more, or none (docs/planning/PHASE-197 - tapes plan and
// containers.md, Decision 4). Each count is a system of its own, in a
// child process, since a setting is the whole process's.
func TestTapeDriveCount(t *testing.T) {
	testproc.Parallel(t)

	for _, c := range []struct {
		name, drives string
		exist        []string
		missing      []string
	}{
		{"two", "2", []string{"MUA0:", "MUA1:"}, []string{"MUA2:"}},
		{"none", "0", nil, []string{"MUA0:"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			s := multitest.New(t, multitest.Options{System: true, Settings: map[string]string{"vax.tape.drives": c.drives}})

			exists := func(device string) string {
				return strings.TrimSpace(s.Dispatch(`WRITE SYS$OUTPUT F$GETDVI("` + device + `","EXISTS")`))
			}

			for _, d := range c.exist {
				if got := exists(d); got != "TRUE" {
					t.Errorf("vax.tape.drives %s: F$GETDVI(%s, EXISTS) = %q, want TRUE", c.drives, d, got)
				}
			}

			for _, d := range c.missing {
				if got := exists(d); got != "FALSE" {
					t.Errorf("vax.tape.drives %s: F$GETDVI(%s, EXISTS) = %q, want FALSE", c.drives, d, got)
				}
			}
		})
	}
}

// tp197Dir is the probe's directory.
var tp197Dir = filepath.Join("..", "..", "testdata", "tp197")

// tp197Run are the cases of testdata/tp197 that govax runs as VMS 7.1
// did, so far: TPVAL's $MTDEF and $MT2DEF values (S01), the drives with
// and without a reel (D01), ALLOCATE (D02), and, from Phase 198, MOUNT of
// a blank reel by a label and foreign (D03) and a write-locked reel's
// (W01). The other cases initialize, write, and read labeled tapes,
// which Phases 199 to 201 add to this list as they come. S00 shows each system's own setup (its
// version, its files' sizes) and is never compared.
const tp197Run = "S01,D01,D02,D03,W01"

// TestTP197Oracle holds govax's tape drives to testdata/tp197, VMS
// 7.1's on simh (docs/planning/PHASE-197 - tapes plan and containers.md,
// subtask 7), by running the probe itself at govax, a multiuser system
// named as the VAX was, its reel FIRST loaded in MUA0: by the
// govax connection's TAPE_LOAD (SYSMAN's CONTAINER ATTACH), and
// comparing each case run with VMS's capture, after tp197Masks.
//
// With TP197_DUMP naming a file, govax's capture is written there.
func TestTP197Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	// A multiuser govax, as the probe's VAX was, SYSTEM logged in at its
	// console, which writes a full line as VMS's terminal driver does
	// (the CR after SHOW DEVICE's 80-column heading). The node is the
	// simh VAX's, so that full device names read the same.
	s := multitest.New(t, multitest.Options{System: true, ConsoleDialog: true, SystemVolume: true})
	s.C.RTL.System.NodeName = "SIMVAX"
	s.C.RTL.System.HostName = ""

	s.SetPassword("SYSTEM", "SECRET197")

	if res := s.Console().RunScript("LOGIN SYSTEM\n", passwordMap{"SYSTEM": "SECRET197"}); len(res.Failures) > 0 {
		t.Fatalf("LOGIN SYSTEM: %v\n%s", res.Failures, s.Console().Text())
	}

	res, _ := s.RunProbeSelecting(filepath.Join(tp197Dir, "tp197.probe"), t.TempDir(), termscript.Selection{Cases: tp197Run})

	if dump := os.Getenv("TP197_DUMP"); dump != "" {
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

	want := tp197Cases(mustReadRecord(t, filepath.Join(tp197Dir, "vax", "tp197.capture")))
	got := tp197Cases(rec)

	for _, id := range strings.Split(tp197Run, ",") {
		g, ok := got[id]
		if !ok {
			t.Errorf("%s: govax's run has no such case", id)

			continue
		}

		if g != want[id] {
			t.Errorf("%s differs from VMS's record:\ngot  %q\nwant %q", id, g, want[id])
		}
	}
}

// tp197Masks even out what can't read the same on two systems, in
// order:
var tp197Masks = []struct {
	re   *regexp.Regexp
	with string
}{
	// The PID of the process that allocated a drive: F$GETDVI's, which
	// TP197D.COM writes as a number when it is all digits, and SHOW
	// DEVICE/FULL's owner process ID.
	{regexp.MustCompile(`#  PID = (?:%X)?[0-9A-F]{8}`), "#  PID = pid"},
	{regexp.MustCompile(`(Owner process ID +)[0-9A-F]{8}`), "${1}pid....."},
	// Carriage returns, as mnt191's oracle drops them: VMS writes the
	// line after SHOW DEVICE's 80-column heading with a CR before it,
	// govax without. Carriage control is held to other probes; here the
	// text is compared.
	{regexp.MustCompile(`\r`), ""},
}

// tp197Cases is each case's output, by case id, with tp197Masks applied.
func tp197Cases(rec *termscript.Record) map[string]string {
	cases := map[string]string{}

	for _, c := range rec.Cases {
		var out []byte
		for _, p := range c.Pieces {
			out = append(out, p.Output...)
		}

		text := string(out)
		for _, m := range tp197Masks {
			text = m.re.ReplaceAllString(text, m.with)
		}

		cases[c.ID] = text
	}

	return cases
}
