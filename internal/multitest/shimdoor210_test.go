package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestShimDoor210: the command interpreter's shim opens only for the
// interpreter's own stub (docs/planning/PHASE-210 - DCL in supervisor
// mode.md, F1). EXE$CLI_COMMAND is reached by an XFC with the shim's code
// in R0, two instructions that any program can execute. An image that
// executed them was taken for the stub: DCL concluded that the image had
// ended, showed a status that nothing had set, and carried out the next
// command with the image still active and never run down.
//
// Three programs execute the XFC, in an unprivileged user's session of a
// multiuser system. Each is refused with SS$_NOPRIV, goes on to its own
// end, and leaves its own status:
//
//   - XSHIM returns what the XFC left in R0.
//   - XSHIM1 goes on to return 1, as the survey's probe did, which had
//     left $STATUS 0 and a message for it.
//   - XSHIMA executes it in an AST, where the stub's other XFC is.
func TestShimDoor210(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	shim := []string{"\tMOVL\t#64,R0", "\t.BYTE\t^XFC,^X7D"}

	security1Program(s, "XSHIM", nil, shim...)
	security1Program(s, "XSHIM1", nil, append(append([]string{}, shim...), "\tMOVL\t#1,R0")...)
	security1Program(s, "XSHIMA", []string{"DONE:\t.LONG\t0"},
		"\tPUSHL\t#0",
		"\tPUSHL\t#0",
		"\tPUSHAL\tAST",
		"\tCALLS\t#3,G^SYS$DCLAST",
		"\tMOVL\tDONE,R0",
		"\tRET",
		"\t.ENTRY\tAST,^M<>",
		"\tMOVL\t#64,R0",
		"\t.BYTE\t^XFC,^X7D",
		"\tMOVL\tR0,DONE")

	programs := []string{"XSHIM", "XSHIM1", "XSHIMA"}
	got, op, _ := security1Sessions(t, s, programs)

	for _, c := range []struct{ program, output, status string }{
		{"XSHIM", "%SYSTEM-F-NOPRIV, insufficient privilege or object protection violation\n", "%X00000024"},
		{"XSHIM1", "", "%X00000001"},
		{"XSHIMA", "%SYSTEM-F-NOPRIV, insufficient privilege or object protection violation\n", "%X00000024"},
	} {
		_, after, _ := strings.Cut(got, "$ RUN "+c.program+"\n")
		run, rest, _ := strings.Cut(after, "$ SHOW SYMBOL $STATUS\n")
		status, _, _ := strings.Cut(rest, "\n")

		if run != c.output || !strings.Contains(status, c.status) {
			t.Errorf("RUN %s wrote %q and left%s, want %q and %s", c.program, run, status, c.output, c.status)
		}
	}

	if strings.Contains(op, "PROCFAIL") {
		t.Errorf("the operator was told of a failure:\n%s", op)
	}
}
