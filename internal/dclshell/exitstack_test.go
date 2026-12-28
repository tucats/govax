package dclshell_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/registers"
)

// TestImageExitRuinedStackProcessOne: in single-user govax, an image
// that exits with its own stack written over ends as an image does
// (docs/planning/PHASE-209 - a process's failure.md, subtask 1). RUN
// starts an image on a call frame on the image's stack, and the image's
// exit used to look for that frame by following the saved frame
// pointers from FP; a program that had written over them left nothing
// to find, and the CPU halted with the image still active. Now the
// image is run down, its status is the command's, and the stack pointer
// goes back to where RUN called it, so the next image has the whole
// stack again. multitest's TestImageExitRuinedStack is the same in a
// multiuser system, where the halt stopped every user.
//
// Nor does an image leave the next one its PSW: XTBIT ends with the T
// bit set, which was a trace trap at the next image's first instruction
// (machine.ImageClearedPSL; subtask 5).
func TestImageExitRuinedStackProcessOne(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[X209]", "SET DEFAULT SYS$SYSDEVICE:[X209]")

	program := func(name string, body ...string) {
		lines := []string{"\t.TITLE\t" + name, "\t.ENTRY\tSTART,^M<R2,R3,R4,R5>"}
		lines = append(lines, body...)
		lines = append(lines, "\tRET", "\t.END\tSTART")
		s.WriteText("[X209]"+name+".MAR", lines...)
		s.Quietly("MACRO "+name, "LINK "+name)
	}

	// $EXIT with no frame chain: FP is 0.
	program("XNOFP",
		"\tCLRL\tFP",
		"\tPUSHL\t#1",
		"\tCALLS\t#1,G^SYS$EXIT")

	// The frames above this routine's are written over, the image's
	// outermost among them, and the image exits with a status of its
	// own, a warning (%X10000000 keeps DCL from showing its message).
	program("XOVER",
		"\tMOVAL\t20(FP),R1",
		"\tMOVL\t#128,R0",
		"10$:\tMOVB\t#^X7F,(R1)+",
		"\tSOBGTR\tR0,10$",
		"\tPUSHL\t#^X10000A28",
		"\tCALLS\t#1,G^SYS$EXIT")

	// The same, and then the stack is used up: an exception there's no
	// stack to report ends the image with no handler called.
	program("XDEEP",
		"\tMOVAL\t20(FP),R1",
		"\tMOVL\t#128,R0",
		"10$:\tMOVB\t#^X7F,(R1)+",
		"\tSOBGTR\tR0,10$",
		"20$:\tCLRQ\t-(SP)",
		"\tBRB\t20$")

	// An exit handler sets T in the PSW that its RET restores, so the
	// image's last instructions run with it, and it is in the PSL when
	// the image has ended. (The exit control block, after the code: a
	// forward link, the handler, an argument count, and where the
	// status is stored.)
	program("XTBIT",
		"\tPUSHAB\tEXH",
		"\tCALLS\t#1,G^SYS$DCLEXH",
		"\tPUSHL\t#1",
		"\tCALLS\t#1,G^SYS$EXIT",
		"\tRET",
		"\t.ENTRY\tXH,^M<R2>",
		"\tBISW2\t#^X10,4(FP)",
		"\tRET",
		"XST:\t.LONG\t0",
		"EXH:\t.LONG\t0",
		"\t.ADDRESS XH",
		"\t.LONG\t1",
		"\t.ADDRESS XST")

	// A program that does nothing wrong, run after each of the others:
	// it has a stack to run on, and its status is its own.
	program("XFINE",
		"\tPUSHL\t#1",
		"\tCALLS\t#1,G^SYS$EXIT")

	s.Quietly("SET NOON")

	// The stack pointer every image is called with.
	sp := s.Console.CPU.GPR(registers.SP)

	for _, c := range []struct{ name, status string }{
		{"XNOFP", "%X00000001"},
		{"XOVER", "%X10000A28"},
		{"XDEEP", "%X1000000C"},
		{"XNOFP", "%X00000001"},
		{"XTBIT", "%X00000001"},
	} {
		if out := s.Run("RUN " + c.name); strings.Contains(out, "HALT") || strings.Contains(out, "%") {
			t.Errorf("RUN %s:\n%s", c.name, out)
		}

		if out := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(out, c.status) {
			t.Errorf("RUN %s: $STATUS is%swant %s", c.name, out, c.status)
		}

		if s.Console.ImageActive() {
			t.Errorf("RUN %s: the image is still active", c.name)
		}

		if got := s.Console.CPU.GPR(registers.SP); got != sp {
			t.Errorf("RUN %s: SP is %08X afterwards, want %08X", c.name, got, sp)
		}

		if out := s.Run("RUN XFINE"); out != "" {
			t.Errorf("RUN XFINE after %s:\n%s", c.name, out)
		}

		if out := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(out, "%X00000001") {
			t.Errorf("RUN XFINE after %s: $STATUS is%s", c.name, out)
		}
	}
}
