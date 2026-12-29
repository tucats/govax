package dclshell_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestRundownAfterFatalException: an image that ends by an exception
// that no handler takes, or by a HALT (a reserved opcode in user mode),
// is run down as one that returns: its user-mode logical names go, and
// its exit handlers are called. DEVIATIONS.md's oldest entries said
// otherwise, from the time when only an image's return from its main
// routine ran it down (docs/planning/PHASE-211 - deviations round.md,
// subtask 19).
func TestRundownAfterFatalException(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[X211]", "SET DEFAULT SYS$SYSDEVICE:[X211]")

	program := func(name string, lines ...string) {
		lines = append([]string{"\t.TITLE\t" + name}, lines...)
		s.WriteText("[X211]"+name+".MAR", append(lines, "\t.END\tSTART")...)
		s.Quietly("MACRO "+name, "LINK "+name)
	}

	// A write to address 0: an access violation.
	program("XFLT",
		"\t.ENTRY\tSTART,^M<>",
		"\tCLRL\t@#0",
		"\tRET")

	// HALT, which user mode may not execute.
	program("XHLT",
		"\t.ENTRY\tSTART,^M<>",
		"\tHALT",
		"\tRET")

	// An exit handler is declared, and then the image faults. (The exit
	// control block: a forward link, the handler, an argument count,
	// and where the status is stored.)
	program("XEXH",
		"MSG:\t.ASCID\t/the exit handler ran/",
		"EXH:\t.LONG\t0",
		"\t.ADDRESS XH",
		"\t.LONG\t1",
		"\t.ADDRESS ST",
		"ST:\t.LONG\t0",
		"\t.ENTRY\tSTART,^M<>",
		"\tPUSHAB\tEXH",
		"\tCALLS\t#1,G^SYS$DCLEXH",
		"\tCLRL\t@#0",
		"\tRET",
		"\t.ENTRY\tXH,^M<>",
		"\tPUSHAQ\tMSG",
		"\tCALLS\t#1,G^LIB$PUT_OUTPUT",
		"\tRET")

	for _, c := range []struct{ image, message string }{
		{"XFLT", "%SYSTEM-F-ACCVIO"},
		{"XHLT", "%SYSTEM-F-OPCDEC"},
	} {
		s.Quietly("DEFINE/USER_MODE X211_NAME Y")

		if got := s.Run("RUN " + c.image); !strings.Contains(got, c.message) {
			t.Errorf("RUN %s: %q, want %s", c.image, got, c.message)
		}

		if got := s.Run("SHOW LOGICAL X211_NAME"); !strings.Contains(got, "%SHOW-S-NOTRAN") {
			t.Errorf("after RUN %s, the user-mode name is still there: %q", c.image, got)
		}
	}

	got := s.Run("RUN XEXH")
	if !strings.Contains(got, "%SYSTEM-F-ACCVIO") || !strings.Contains(got, "the exit handler ran") {
		t.Errorf("RUN XEXH: %q, want the access violation and the exit handler's line", got)
	}
}
