package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// An image ends whatever it has done to its own user stack
// (docs/planning/PHASE-209 - a process's failure.md, subtask 1).
//
// A program's call frames are on its user stack, which it may write as it
// likes. govax starts an image on a frame of its own there, and an
// image's exit used to look for that frame by following the chain of
// saved frame pointers from FP. A program that had written over the
// chain (a store through a pointer never set, which held an address in
// the stack) left nothing to find, and the exit stopped the CPU instead:
// in a multiuser system, the whole system, for every user
// (GOVAX-S-HALTED). VMS's $EXIT never looks at the user stack: the image
// is run down, and the command interpreter goes on.
//
// Each program here ends with its stack in a different ruin. Each must
// end as an image does, ALICE's session and the operator's going on, and
// ALICE must be able to log out afterwards: her command interpreter's
// own frame is on the same stack, above her images' frames.
func TestImageExitRuinedStack(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	// $EXIT with no frame chain at all: FP is 0, so the frame CALLS
	// builds for SYS$EXIT has no caller.
	security1Program(s, "XNOFP", nil,
		"\tCLRL\tFP",
		"\tPUSHL\t#1",
		"\tCALLS\t#1,G^SYS$EXIT")

	// The frames above this routine's are written over, the image's
	// outermost one among them, and then the image exits.
	security1Program(s, "XOVER", nil,
		"\tMOVAL\t20(FP),R1",
		"\tMOVL\t#128,R0",
		"10$:\tMOVB\t#^X7F,(R1)+",
		"\tSOBGTR\tR0,10$",
		"\tPUSHL\t#1",
		"\tCALLS\t#1,G^SYS$EXIT")

	// The whole stack from this routine's frame up is written over, and
	// the store goes on until it faults: the condition's search finds a
	// handler address of 7F7F7F7F in this routine's own frame, and
	// nothing that can be called. This is the store through a pointer
	// that was never set.
	security1Program(s, "XFAULT", nil,
		"\tMOVL\tFP,R1",
		"10$:\tMOVB\t#^X7F,(R1)+",
		"\tBRB\t10$")

	// The image's outermost frame is written over, and then the stack
	// is used up: an exception there's no stack to report ends the
	// image without a handler called.
	security1Program(s, "XDEEP", nil,
		"\tMOVAL\t20(FP),R1",
		"\tMOVL\t#128,R0",
		"10$:\tMOVB\t#^X7F,(R1)+",
		"\tSOBGTR\tR0,10$",
		"20$:\tCLRQ\t-(SP)",
		"\tBRB\t20$")

	programs := []string{"XNOFP", "XOVER", "XFAULT", "XDEEP"}

	got, out := security1Run(t, s, programs)

	if strings.Contains(out, "HALT") || strings.Contains(got, "HALT") {
		t.Errorf("the CPU halted:\n%s\n%s", out, got)
	}

	// Each image's status is the command's: the status XNOFP and XOVER
	// exit with, and for XDEEP, which ends on an exception there's no
	// stack to report, SS$_ACCVIO with its message marked as shown, the
	// status VMS 7.1 ends such an image with (testdata/pg67's part Q).
	// None of the three writes a message.
	for _, c := range []struct{ name, status string }{
		{"XNOFP", "%X00000001"},
		{"XOVER", "%X00000001"},
		{"XDEEP", "%X1000000C"},
	} {
		_, after, _ := strings.Cut(got, "$ RUN "+c.name+"\n")
		run, rest, _ := strings.Cut(after, "$ SHOW SYMBOL $STATUS\n")
		status, _, _ := strings.Cut(rest, "\n")

		if run != "" || !strings.Contains(status, c.status) {
			t.Errorf("RUN %s wrote %q and left%s, want nothing and %s", c.name, run, status, c.status)
		}
	}

	// XFAULT's store faults at last, and the search for that access
	// violation's handler comes to the 7F7F7F7F in its own frame, which
	// can't be called: an error in the search, reported once by the last
	// chance handler, as VMS 7.1 reports it (testdata/cond209's X3; with
	// paging on the handler's page would be made, of zeros, and the
	// report an opcode fault's, as VMS's was). The stack this system has
	// doesn't grow.
	_, after, _ := strings.Cut(got, "$ RUN XFAULT\n")
	run, rest, _ := strings.Cut(after, "$ SHOW SYMBOL $STATUS\n")
	status, _, _ := strings.Cut(rest, "\n")

	if strings.Count(run, "%SYSTEM-F-ACCVIO, access violation, reason mask=01, virtual address=7F7F7F7F") != 1 ||
		strings.Count(run, "Improperly handled condition, image exit forced.") != 1 ||
		strings.Count(run, "%SYSTEM-F-") != 1 || !strings.Contains(status, "%X1000000C") {
		t.Errorf("RUN XFAULT wrote:\n%s\nand left%s", run, status)
	}

	if !strings.Contains(got, "logged out at") {
		t.Errorf("ALICE didn't log out:\n%s", got)
	}
}
