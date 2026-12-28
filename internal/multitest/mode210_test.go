package multitest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// mode210Dir is Phase 210's mode probe: what a user-mode program sees of
// the way VMS keeps DCL apart from the image that DCL runs.
const mode210Dir = "../../testdata/mode210"

// TestMode210DryRun runs testdata/mode210's probe at govax, as `govax
// probe` runs it through the govax connection: MD210 assembled and
// linked there, and every case's image run (docs/planning/PHASE-210 -
// DCL in supervisor mode.md, subtask 2), with paging off and on. It
// holds the probe itself: its script must run to its end at govax with no
// case failing, every case must be in the capture, and DCL must go on
// after the last of them, whatever each case answers. An oracle holds
// govax to VMS's answers, vax/mode210.capture, once the phase's changes
// are in (subtask 10). Until then the cases whose answers are VMS's
// already are checked here, a subtask at a time:
//
//   - S1, since subtask 3: user mode may read the supervisor stack's
//     highest page and not write it, and $SETPRT, $CRETVA, and $DELTVA of
//     it for user mode answer SS$_PAGOWNVIO.
//
// GOVAX_MODE210_CAPTURE names a host file to write the capture to (the
// run's name is added to it), to read govax's answers beside VMS's.
func TestMode210DryRun(t *testing.T) {
	testproc.Parallel(t)

	paging := map[string]string{"vax.sysgen.paging.enable": "true"}

	for _, run := range []struct {
		name     string
		system   bool
		settings map[string]string
	}{
		{"fixed", false, nil},
		{"paging", false, paging},
		{"system", true, nil},
		{"system-paging", true, paging},
	} {
		t.Run(run.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			mode210DryRun(t, run.name, run.system, run.settings)
		})
	}
}

// mode210DryRun is one run of TestMode210DryRun, at a govax with
// settings: a single-user one, where the probe runs in process 1 at the
// console's own DCL, or with system a multiuser one, where it runs in
// the console's session, a process whose DCL is in supervisor mode.
func mode210DryRun(t *testing.T, name string, system bool, settings map[string]string) {
	t.Helper()

	opts := multitest.Options{DrivenConsole: true, SystemVolume: true, Settings: settings}
	if system {
		opts = multitest.Options{System: true, ConsoleDialog: true, SystemVolume: true, Settings: settings}
	}

	s := multitest.New(t, opts)

	if system {
		s.SetPassword("SYSTEM", "SECRET210")

		if res := s.Console().RunScript("LOGIN SYSTEM\n", passwordMap{"SYSTEM": "SECRET210"}); len(res.Failures) > 0 {
			t.Fatalf("LOGIN SYSTEM: %v\n%s", res.Failures, s.Console().Text())
		}
	}

	res, _ := s.RunProbe(filepath.Join(mode210Dir, "mode210.probe"), t.TempDir())

	if path := os.Getenv("GOVAX_MODE210_CAPTURE"); path != "" {
		if err := os.WriteFile(path+"."+name, []byte(res.Capture), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v\n%s", res.Failures, res.Capture)
	}

	// Each run of MD210 starts with these lines and names its case, so
	// a case that the script skipped or that never ran shows here.
	for _, text := range []string{
		"ENTRY PSL ", "ENTRY FRAMES ", "STACK PATTERN ",
		"CASE K1", "CASE T1", "CASE A1", "CASE A2", "CASE A3", "CASE E2", "CASE E3", "CASE X5",
		"CASE C1", "CASE C2", "CASE C3", "CASE C4", "CASE S1", "CASE Y1", "CASE Y2", "CASE Y3",
	} {
		if !strings.Contains(res.Capture, text) {
			t.Errorf("the capture has no %q", text)
		}
	}

	// S1's answers are VMS 7.1's.
	for _, text := range []string{
		"ADDRESS 7FFED800", "PROBE read 1 write 0",
		"SETPRT status 000001EC", "CRETVA status 000001EC", "DELTVA status 000001EC",
	} {
		if !strings.Contains(res.Capture, text) {
			t.Errorf("S1: the capture has no %q", text)
		}
	}

	// An image starts as VMS 7.1 starts one: in user mode with every
	// flag clear and six arguments.
	if n, runs := strings.Count(res.Capture, "ENTRY PSL 03C00000 ARGS 6"), strings.Count(res.Capture, "ENTRY PSL "); n != runs {
		t.Errorf("%d of %d runs began with PSL 03C00000 and six arguments", n, runs)
	}

	// In a session it is started with no frame above the startup's own
	// call: the last saved frame pointer is 0. (Process 1 of a
	// single-user govax still calls it from the console's frame.)
	if system {
		if n, runs := strings.Count(res.Capture, " LAST 00000000"), strings.Count(res.Capture, "ENTRY FRAMES "); n != runs {
			t.Errorf("%d of %d runs found a last saved FP of 0", n, runs)
		}
	}

	// Each image begins on a user stack of zeros, whatever the image
	// before it left there (VMS 7.1's K0 to K3).
	if n, runs := strings.Count(res.Capture, "STACK PATTERN 0 ZERO 1536"), strings.Count(res.Capture, "STACK PATTERN "); n != runs {
		t.Errorf("%d of %d runs began on a stack of zeros", n, runs)
	}

	// E2: a handler declared during the exit is called last.
	_, e2, _ := strings.Cut(res.Capture, "| CASE E2")
	e2, _, _ = strings.Cut(e2, "END CASE E2")

	first, common, last := strings.Index(e2, "EXH1 status"), strings.Index(e2, "EXITHANDLER status"), strings.Index(e2, "EXH2 status")
	if first < 0 || first > common || common > last {
		t.Errorf("E2: the exit handlers ran out of order (EXH1 at %d, EXITHANDLER at %d, EXH2 at %d)", first, common, last)
	}

	// The Ctrl/Y cases, as VMS 7.1 answered them. yCase is one case's
	// part of the capture (the change mode cases use it too).
	yCase := func(name string) string {
		_, text, _ := strings.Cut(res.Capture, "CASE "+name+" \"")
		text, _, _ = strings.Cut(text, "END CASE "+name)

		return text
	}

	// DCL reads its Ctrl/Y prompt with no AST active in the process.
	for _, name := range []string{"Y1", "Y2", "Y3"} {
		if !strings.Contains(yCase(name), "ASTACT 0 ") {
			t.Errorf("%s: an AST is active at the Ctrl/Y prompt", name)
		}
	}

	// STOP leaves SS$_NORMAL, and calls no exit handler.
	for _, name := range []string{"Y1", "Y2", "Y4"} {
		if text := yCase(name); !strings.Contains(text, "STATUS %X00000001 ") || strings.Contains(text, "EXITHANDLER") {
			t.Errorf("%s: STOP didn't leave %%X00000001 with no exit handler called", name)
		}
	}

	// EXIT leaves $STATUS as it was. In a session the image exits, and
	// its exit handler is called with SS$_CLIFRCEXT. (Process 1 of a
	// single-user govax still runs its image down with none called.)
	y3 := yCase("Y3")
	if !strings.Contains(y3, "STATUS %X00010001 ") {
		t.Errorf("Y3: EXIT didn't leave $STATUS as it was, %s", "%X00010001")
	}

	if called := strings.Contains(y3, "EXITHANDLER status 00000980"); called != system {
		t.Errorf("Y3: the exit handler called with SS$_CLIFRCEXT: %v, want %v", called, system)
	}

	// C1 and C4: a CHMS that the program executes. In a session it
	// reaches DCL's change mode handler, which answers CLI$_INVREQTYP in
	// R0, and the program goes on; the program's own user-mode handler
	// isn't called (C4's R0 is the status of the write before it).
	// (Process 1 of a single-user govax has no such handler, and the
	// CHMS is still the condition SS$_CMODSUPR.)
	c1, c4 := yCase("C1"), yCase("C4")

	if system {
		if !strings.Contains(c1, "RETURNED R0 00038822") || strings.Contains(c1, "CMODSUPR") {
			t.Error("C1: the CHMS wasn't answered with CLI$_INVREQTYP")
		}

		if !strings.Contains(c4, "CMH calls 0 code 00000000") || !strings.Contains(c4, "RETURNED R0 00000001") ||
			strings.Contains(c4, "CMODSUPR") {
			t.Error("C4: the CHMS wasn't answered by DCL, with the user-mode handler not called")
		}
	} else if !strings.Contains(c1, "CMODSUPR") || !strings.Contains(c4, "CMODSUPR") {
		t.Error("C1 and C4: process 1's CHMS wasn't SS$_CMODSUPR")
	}

	if t.Failed() {
		t.Logf("the capture:\n%s", res.Capture)
	}
}
