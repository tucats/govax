package console

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestFileLimitAtDCL: the job's open file limit, FILLM, at DCL (Phase
// 212). Each file that OPEN opens is one of the job's files, and so is
// the entry DCL keeps for a command procedure. With none left, OPEN and
// @ are refused with RMS$_ACC and SS$_EXQUOTA, as VMS 7.1 refused a
// program's $OPEN (testdata/quo212, the case LF), and CLOSE gives a file
// back.
func TestFileLimitAtDCL(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	d, c, buf := newCommandDispatcher(t)
	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:[000000]"); err != nil {
		t.Fatalf("SET DEFAULT: %v", err)
	}

	env := c.RTL
	env.Process.Job.Pooled.FILLM = 2

	run := func(line string) string {
		t.Helper()
		buf.Reset()

		err := d.Dispatch(line)
		out := buf.String()

		if err != nil {
			out += err.Error()
		}

		return out
	}

	left := func(want string) {
		t.Helper()

		if got := strings.TrimSpace(run(`WRITE SYS$OUTPUT F$GETJPI("","FILCNT")`)); got != want {
			t.Errorf("F$GETJPI FILCNT = %s, want %s", got, want)
		}
	}

	left("2")

	for _, line := range []string{"OPEN/WRITE A A.DAT", "OPEN/WRITE B B.DAT"} {
		if out := run(line); out != "" {
			t.Fatalf("%s: %s", line, out)
		}
	}

	left("0")

	// A third file, and a procedure, are refused.
	out := run("OPEN/WRITE C C.DAT")
	for _, want := range []string{"DCL-E-OPENOUT, error opening", "C.DAT", "-RMS-E-ACC, ", "-SYSTEM-F-EXQUOTA, "} {
		if !strings.Contains(out, want) {
			t.Errorf("OPEN past the limit:\n%s\nwant %q in it", out, want)
		}
	}

	proc := writeProcedure(t, t.TempDir(), "p.com", `$ WRITE SYS$OUTPUT "IN P ", F$GETJPI("","FILCNT")`)

	out = run("@" + proc)
	for _, want := range []string{"DCL-E-OPENIN, error opening", "-RMS-E-ACC, ", "-SYSTEM-F-EXQUOTA, "} {
		if !strings.Contains(out, want) {
			t.Errorf("@ past the limit:\n%s\nwant %q in it", out, want)
		}
	}

	if strings.Contains(out, "IN P") {
		t.Errorf("the procedure ran past the limit:\n%s", out)
	}

	// CLOSE gives one back: the procedure runs, holding one file itself,
	// and one that it calls holds no more.
	if out := run("CLOSE B"); out != "" {
		t.Fatalf("CLOSE B: %s", out)
	}

	left("1")

	inner := writeProcedure(t, t.TempDir(), "inner.com", `$ WRITE SYS$OUTPUT "INNER ", F$GETJPI("","FILCNT")`)
	outer := writeProcedure(t, t.TempDir(), "outer.com",
		`$ WRITE SYS$OUTPUT "OUTER ", F$GETJPI("","FILCNT")`,
		`$ @`+inner,
	)

	out = run("@" + outer)
	if !strings.Contains(out, "OUTER 0") || !strings.Contains(out, "INNER 0") {
		t.Errorf("the procedures:\n%s\nwant OUTER 0 and INNER 0", out)
	}

	left("1")

	if out := run("CLOSE A"); out != "" {
		t.Fatalf("CLOSE A: %s", out)
	}

	left("2")
}
