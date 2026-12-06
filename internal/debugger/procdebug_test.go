package debugger_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// countSource counts R2 down from 5, adding 1 to R3 each time round LOOP.
const countSource = `	.title	count
	.entry	start,^m<>
	movl	#5,r2
	clrl	r3
loop:	incl	r3
	sobgtr	r2,loop
	movl	#1,r0
	ret
	.end	start
`

// debugImage assembles and links src /DEBUG in a directory of its own,
// and returns the image's file name.
func debugImage(t *testing.T, s *session, name, src string) string {
	t.Helper()

	dir := t.TempDir()
	mar, obj, exe := filepath.Join(dir, name+".mar"), filepath.Join(dir, name+".obj"), filepath.Join(dir, name+".exe")

	if err := os.WriteFile(mar, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, line := range []string{
		`MACRO/DEBUG "` + mar + `"/OBJECT="` + obj + `"`,
		`LINK/DEBUG "` + obj + `"/EXECUTABLE="` + exe + `"`,
	} {
		if out, err := s.do(t, line); err != nil {
			t.Fatalf("%s: %v\n%s", line, err, out)
		}
	}

	return exe
}

// TestSubprocessRunDebug: RUN/DEBUG in a subprocess debugs the image with
// the subprocess's own debugger (Phase 149, subtask 4): its commands come
// from the procedure's data lines, a breakpoint stops the image, EXAMINE
// shows its registers, and GO runs it to its end.
func TestSubprocessRunDebug(t *testing.T) {
	t.Parallel()

	s := bootedSession(t)
	exe := debugImage(t, s, "count", countSource)

	proc := filepath.Join(t.TempDir(), "dbg.com")
	body := `$ RUN/DEBUG "` + exe + `"
SET BREAK LOOP
GO
EXAMINE R2
GO
EXAMINE R3
CANCEL BREAK/ALL
GO
EXIT
$ SHOW SYMBOL $STATUS
`

	if err := os.WriteFile(proc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := s.do(t, `SPAWN @"`+proc+`"`)
	if err != nil {
		t.Fatalf("SPAWN: %v\n%s", err, out)
	}

	t.Logf("\n%s", out)

	for _, want := range []string{
		"%DEBUG-I-INITIAL",
		"break at COUNT\\START\\LOOP",
		"COUNT\\START\\%R2:",
		"COUNT\\START\\%R3:",
		"%DEBUG-I-EXITSTATUS",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

// callSource is countSource with a routine of its own to CALL: TWICE
// returns its argument doubled.
const callSource = `	.title	calls
	.entry	start,^m<>
	movl	#5,r2
	clrl	r3
loop:	incl	r3
	sobgtr	r2,loop
	movl	#1,r0
	ret
	.entry	twice,^m<r2>
	movl	#77,r2
	mull3	#2,4(ap),r0
	ret
	.end	start
`

// TestSubprocessCall: CALL at a process debugger's DBG>, the image
// stopped at a breakpoint, runs the routine in the process, its value
// left in R0 (CALL's "value returned" message is a gap of every
// session); the image's other registers are as they were (TWICE's R2 is
// put back), and GO goes on from the breakpoint (Phase 149, subtask 4).
func TestSubprocessCall(t *testing.T) {
	t.Parallel()

	s := bootedSession(t)
	exe := debugImage(t, s, "calls", callSource)

	proc := filepath.Join(t.TempDir(), "call.com")
	body := `$ RUN/DEBUG "` + exe + `"
SET BREAK LOOP
GO
CALL TWICE(21)
EXAMINE R0
EXAMINE R2
CANCEL BREAK/ALL
GO
EXIT
`

	if err := os.WriteFile(proc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := s.do(t, `SPAWN @"`+proc+`"`)
	if err != nil {
		t.Fatalf("SPAWN: %v\n%s", err, out)
	}

	for _, want := range []string{
		"CALLS\\START\\%R0:        0000002A",
		"CALLS\\START\\%R2:        00000005",
		"%DEBUG-I-EXITSTATUS",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}
