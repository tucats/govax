package console

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// PCALC as a tool (docs/planning/PHASE-133 - PLI milestone.md, subtask
// 15), as fcalc is one: the system volume holds SYS$SYSTEM:PCALC.EXE
// (internal/pcalc's committed image), its sources and include files in
// SYS$SYSROOT:[SYSHLP.EXAMPLES.PCALC] with BUILDPCALC.COM, and HELP PCALC
// in HELPLIB.HLB, pointing to HELP FCALC, which PCALC's own HELP shows; the
// supplied SYLOGIN.COM defines PCALC as a foreign command.

// runShippedPcalc runs the system volume's PCALC.EXE with input as its
// SYS$INPUT, and returns what it printed.
func runShippedPcalc(c *Console, run func(string) string, input string) string {
	c.In = strings.NewReader(input)

	return run("RUN SYS$SYSTEM:PCALC")
}

// TestPcalcOnSystemVolume: SYLOGIN.COM's PCALC symbol runs the system
// volume's image as a foreign command; PCALC's HELP shows what DCL's HELP
// FCALC shows, and DCL's HELP PCALC its own topic; and BUILDPCALC.COM
// builds PCALC.EXE from the sources beside it, which runs a script as the
// milestone's build does, and with INSTALL makes a new version of
// SYS$SYSTEM:PCALC.EXE, leaving nothing else behind.
func TestPcalcOnSystemVolume(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := fcalcToolConsole(t)

	quietly(t, run, "@SYS$MANAGER:SYLOGIN")

	if got := run("PCALC 2^10 + 1"); got != "1025\n" {
		t.Errorf("PCALC 2^10 + 1 printed %q", got)
	}

	t.Run("help", func(t *testing.T) {
		for _, topic := range []string{"", "COMMANDS SOLVE", "FUNCTIONS SPECIAL", "NOSUCH"} {
			dcl := run("HELP/NOPROMPT FCALC " + topic)
			own := runShippedPcalc(c, run, "help "+topic+"\n")

			// PCALC's output is its prompt, the help, and its prompt again
			// at the end of the input.
			own = strings.TrimPrefix(own, "pcalc> ")
			own = strings.TrimSuffix(strings.TrimRight(own, "\n"), "pcalc> ")

			if own != dcl {
				t.Errorf("PCALC's HELP %s printed:\n%s\nDCL's HELP FCALC %[1]s:\n%[3]s", topic, own, dcl)
			}
		}

		if got := run("HELP/NOPROMPT PCALC"); !strings.Contains(got, "VAX-11") || !strings.Contains(got, "HELP FCALC") {
			t.Errorf("HELP PCALC printed:\n%s", got)
		}
	})

	t.Run("build", func(t *testing.T) {
		out := run("@SYS$SYSROOT:[SYSHLP.EXAMPLES.PCALC]BUILDPCALC INSTALL")
		if out != "PCALC.EXE built\n" {
			t.Fatalf("BUILDPCALC printed:\n%s", out)
		}

		// The image in the examples' directory, and a new version in
		// SYS$SYSTEM, and nothing else made.
		for spec, want := range map[string]bool{
			"SYS$SYSROOT:[SYSHLP.EXAMPLES.PCALC]PCALC.EXE": true,
			"SYS$SYSTEM:PCALC.EXE;2":                       true,
			"SYS$SYSROOT:[SYSHLP.EXAMPLES.PCALC]*.OBJ":     false,
			"SYS$SYSROOT:[SYSHLP.EXAMPLES.PCALC]*.MAR":     false,
		} {
			if got := run(`WRITE SYS$OUTPUT F$SEARCH("` + spec + `") .NES. ""`); got != map[bool]string{true: "1\n", false: "0\n"}[want] {
				t.Errorf("F$SEARCH of %s: %s", spec, got)
			}
		}

		// The new version runs a script as the milestone's build does.
		script, err := os.ReadFile(filepath.Join(fcalcDirectory, "complex.in"))
		if err != nil {
			t.Fatal(err)
		}

		want, err := os.ReadFile(filepath.Join(fcalcDirectory, "complex.out"))
		if err != nil {
			t.Fatal(err)
		}

		if got := runShippedPcalc(c, run, string(script)); got != pcalcName(string(want)) {
			t.Errorf("the new PCALC.EXE on complex.in printed:\n%s", got)
		}
	})
}
