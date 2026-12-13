package dclshell_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// run174Login normalizes a LOGIN174.COM log's line for comparing govax's
// with VMS's: VMS's node and volume (SIMVAX, DUA1) become govax's (GOVAX,
// DUA0), and the values no two systems share are masked: PIDs, the job
// table's name, and JPI$_BYTLM (VMS's 512 under the quota for LOGINOUT,
// the phase doc's unconfirmed rules; in a subprocess the creator's).
func run174Login(line string) string {
	line = strings.NewReplacer("_SIMVAX$DUA1:", "_GOVAX$DUA0:", "DUA1:", "DUA0:").Replace(line)
	line = run174PID.ReplaceAllString(line, "${1}PID")
	line = run174JobTable.ReplaceAllString(line, "LNM$JOB_x")

	return run174Bytlm.ReplaceAllString(line, "BYTLM n")
}

var (
	run174PID      = regexp.MustCompile(`(MASTER |OWNER )[0-9A-F]{8}`)
	run174JobTable = regexp.MustCompile(`LNM\$JOB_[0-9A-F]{8}`)
	run174Bytlm    = regexp.MustCompile(`BYTLM \d+`)
)

// run174LoginLines is a LOGIN174.COM log's lines, normalized
// (run174Login), from its start to the line that begins with last.
func run174LoginLines(log, last string) []string {
	var lines []string

	for _, line := range strings.Split(strings.ReplaceAll(log, "\r", ""), "\n") {
		lines = append(lines, run174Login(line))
		if strings.HasPrefix(line, last) {
			break
		}
	}

	return lines
}

// run174LoginSystem is run174System with LOGIN174.COM in [RUN174].
func run174LoginSystem(t *testing.T) *consoletest.System {
	t.Helper()

	s := run174System(t)
	s.Quietly("SET DEFAULT DUA0:[RUN174]")
	s.WriteText("[RUN174]LOGIN174.COM", strings.Split(strings.TrimRight(run174Repo(t, "login174.com"), "\n"), "\n")...)

	return s
}

// TestRun174Loginout: RUN of LOGINOUT without /AUTHORIZE, detached and as
// a subprocess (docs/planning/PHASE-174 - RUN process.md, subtask 6;
// testdata/run174's L01, L04, L05). DCL runs the input file as a
// procedure at level 0, its loop and continued lines working: verify off
// and the long logout report at its end in a detached process, verify on
// and no report in a subprocess. The detached process is the creator's
// user with RUN's quotas, an empty job table, no login procedure, its
// streams process-permanent files on the input's volume, SYS$ERROR the
// output's (/ERROR ignored), TT the input's string, SYS$DISK executive.
func TestRun174Loginout(t *testing.T) {
	t.Parallel()

	s := run174LoginSystem(t)

	const login = "SYS$SYSTEM:LOGINOUT/INPUT=RUN174_DIR:LOGIN174.COM"

	for _, c := range []struct{ name, command, last string }{
		{"L01", "RUN/DETACHED/PROCESS_NAME=L01 " + login + "/OUTPUT=L01.LOG", "LNM SYS$SCRATCH"},
		{"L04", "RUN/DETACHED/PROCESS_NAME=L04/JOB_TABLE_QUOTA=5000 " + login + "/OUTPUT=L04.LOG/ERROR=L04.ERR", "LNM SYS$SCRATCH"},
		{"L05", "RUN/PROCESS_NAME=L05 " + login + "/OUTPUT=L05.LOG", "DEFAULT "},
	} {
		if out := s.Run(c.command); !strings.HasPrefix(out, "%RUN-S-PROC_ID, identification of created process is ") {
			t.Errorf("%s:\n%s", c.command, out)
		}

		run174Wait(t, s, c.name)

		log := s.Run("TYPE " + c.name + ".LOG")
		got := run174LoginLines(log, c.last)
		want := run174LoginLines(run174Repo(t, "vax/files/"+c.name+".LOG"), c.last)

		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s.LOG:\n%s\nVMS's:\n%s", c.name, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}

		// The symbols the login left: $RESTART, $SEVERITY, and $STATUS.
		for _, w := range []string{"  $RESTART == \"FALSE\"\n  $SEVERITY == \"1\"\n", "  \"TT\" = \"RUN174_DIR:LOGIN174.COM\"\n"} {
			if !strings.Contains(log, w) {
				t.Errorf("%s.LOG: no %q in\n%s", c.name, w, log)
			}
		}

		// A detached process's DCL ends with the long report, a
		// subprocess's with none.
		report := strings.Contains(log, "LOGIN174 END\n  SYSTEM       job terminated at ")
		if detached := c.name != "L05"; report != detached || !strings.Contains(log, "LOGIN174 END\n") {
			t.Errorf("%s.LOG's end:\n%s", c.name, log)
		}
	}

	if got := s.Run("DIRECTORY/NOHEADING/NOTRAILING L04.ERR"); !strings.Contains(got, "NOFILES") {
		t.Errorf("L04.ERR: %q", got)
	}
}

// TestRun174Authorize: RUN/DETACHED/AUTHORIZE of LOGINOUT logs the
// process in from the authorization file as the creator's user, as a
// batch job's login is (testdata/run174's L02, T05): the account's
// quotas and home, SYS$LOGIN and its kin in the job table, the login
// procedures run; a relative /OUTPUT made in the home (L02's log, not
// in [RUN174], unconfirmed beyond that).
func TestRun174Authorize(t *testing.T) {
	t.Parallel()

	s := run174LoginSystem(t)

	// SYSTEM's home, as VMS 7.1's SYSTEM had it too.
	const home = "SYS$SYSROOT:[SYSMGR]"

	fillm := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETJPI("","FILLM")`))

	if out := s.Run("RUN/DETACHED/AUTHORIZE/PROCESS_NAME=L02 SYS$SYSTEM:LOGINOUT/INPUT=RUN174_DIR:LOGIN174.COM/OUTPUT=L02.LOG"); !strings.HasPrefix(out, "%RUN-S-PROC_ID, ") {
		t.Fatalf("RUN/AUTHORIZE:\n%s", out)
	}

	run174Wait(t, s, "L02")

	if got := s.Run("DIRECTORY/NOHEADING/NOTRAILING L02.LOG"); !strings.Contains(got, "NOFILES") {
		t.Errorf("L02.LOG in [RUN174]: %q", got)
	}

	log := s.Run("TYPE " + home + "L02.LOG")

	for _, w := range []string{
		"F$MODE OTHER\nMODE OTHER JOBTYPE 0\n",
		" FILLM " + fillm + " ",
		"VERIFY FALSE INTERACTIVE FALSE CAPTIVE FALSE\nDEFAULT " + home + "\n",
		`LNM SYS$LOGIN LNM$JOB_`,
		"\"" + home + "\"\n",
		"LOGIN174 END\n  SYSTEM       job terminated at ",
	} {
		if !strings.Contains(log, w) {
			t.Errorf("L02.LOG: no %q in\n%s", w, log)
		}
	}
}

// TestRun174LoginData: an image run from LOGINOUT's input file reads the
// data lines after its command, as from any procedure: the input file is
// SYS$INPUT, at the procedure's place in it.
func TestRun174LoginData(t *testing.T) {
	t.Parallel()

	s := run174LoginSystem(t)
	s.WriteText("[RUN174]DATA174.COM",
		"$ TYPE SYS$INPUT", "first line", "second line", "$ WRITE SYS$OUTPUT \"DATA174 DONE\"")

	if out := s.Run("RUN/DETACHED/PROCESS_NAME=DATA SYS$SYSTEM:LOGINOUT/INPUT=DATA174.COM/OUTPUT=DATA174.LOG"); !strings.HasPrefix(out, "%RUN-S-PROC_ID, ") {
		t.Fatalf("RUN:\n%s", out)
	}

	run174Wait(t, s, "DATA")

	if got := s.Run("TYPE DATA174.LOG"); !strings.HasPrefix(got, "first line\nsecond line\nDATA174 DONE\n") {
		t.Errorf("DATA174.LOG:\n%s", got)
	}
}
