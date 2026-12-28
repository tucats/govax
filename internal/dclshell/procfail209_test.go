package dclshell_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestProcessFailure209SingleUser: in single-user govax, a failure of
// govax's own in something it did for a program
// (docs/planning/PHASE-209 - a process's failure.md, Decisions 4 and 5).
//
// In process 1, the console's own, the run stops and the error is shown
// as it is: whoever is at the console is developing, and wants it. The
// image is run down when the next one starts, which has the whole stack.
//
// In any other process (here a subprocess that SPAWN made), the
// process's image ends with SS$_BUGCHECK, VMS's status for a bugcheck in
// user mode, and the process's CLI and process 1 go on.
func TestProcessFailure209SingleUser(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[F209]", "SET DEFAULT SYS$SYSDEVICE:[F209]")

	program := func(name string, body ...string) {
		lines := []string{"\t.TITLE\t" + name, "\t.ENTRY\tSTART,^M<R2,R3,R4,R5>"}
		lines = append(lines, body...)
		lines = append(lines, "\tRET", "\t.END\tSTART")
		s.WriteText("[F209]"+name+".MAR", lines...)
		s.Quietly("MACRO "+name, "LINK "+name)
	}

	// The condition handler search, reached with no condition being
	// dispatched: one of the returns written for what couldn't happen.
	program("XSRCH", "\tJMP\tG^SYS$SRCHANDLER")
	program("XFINE", "\tPUSHL\t#1", "\tCALLS\t#1,G^SYS$EXIT")

	s.Quietly("SET NOON")

	if out := s.Run("RUN XSRCH"); !strings.Contains(out, "SYS$SRCHANDLER reached at SP") {
		t.Errorf("RUN XSRCH in process 1 doesn't show the error:\n%s", out)
	}

	if out := s.Run("RUN XFINE"); out != "" {
		t.Errorf("RUN XFINE afterwards:\n%s", out)
	}

	if out := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(out, "%X00000001") {
		t.Errorf("RUN XFINE afterwards: $STATUS is%s", out)
	}

	out := s.Run("SPAWN RUN XSRCH")
	if !strings.Contains(out, "%SYSTEM-F-BUGCHECK, internal consistency failure") || strings.Contains(out, "SRCHANDLER reached") {
		t.Errorf("SPAWN RUN XSRCH:\n%s", out)
	}

	if out := s.Run("RUN XFINE"); out != "" {
		t.Errorf("RUN XFINE after the subprocess:\n%s", out)
	}
}
