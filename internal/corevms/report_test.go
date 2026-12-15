package corevms

import (
	"slices"
	"strings"
	"testing"
)

// TestOperatorReport: a report posted for the operator (report.go) is
// sent at the machine's next look as an OPCOM message of the NETWORK
// class while someone is logged in at the console, and is not shown
// there with the class disabled; with no one logged in, it goes to the
// idle console, and with no idle console either, to its fallback.
func TestOperatorReport(t *testing.T) {
	env, out, _, _, _ := operatorFixture(t)
	sys := env.System
	lines := []string{"%GOVAX-W-WEBHOST, web request for unknown host \"x\" from 192.0.2.7", "-GOVAX-I-REASON, why"}

	var fellBack [][]string

	fallback := func(l []string) { fellBack = append(fellBack, l) }

	sys.PostOperatorReport(lines, fallback)
	sys.serviceLogins()

	if s := out.String(); !strings.HasPrefix(s, "\a%%%%%%%%%%%  OPCOM  ") || !strings.HasSuffix(s, "\n"+strings.Join(lines, "\n")+"\n\n") {
		t.Errorf("at a console session: %q", s)
	}

	out.Reset()
	env.Operator.console &^= opcClassNetwork
	sys.PostOperatorReport(lines, fallback)
	sys.serviceLogins()

	if out.Len() != 0 || fellBack != nil {
		t.Errorf("NETWORK disabled: %q, fell back %q", out.String(), fellBack)
	}

	// No one logged in at the console, process 1 the job controller:
	// the idle console's writer.
	delete(sys.terminals, terminalName(sys.ConsoleDevice()))

	if env.Process.Job == nil {
		t.Fatal("the fixture's process has no job")
	}

	env.Process.Job.controller = true

	idle := &strings.Builder{}
	sys.SetIdleConsole(idle)
	sys.PostOperatorReport(lines, fallback)
	sys.serviceLogins()

	if idle.String() != strings.Join(lines, "\n")+"\n" || fellBack != nil {
		t.Errorf("at the idle console: %q, fell back %q", idle.String(), fellBack)
	}

	// No console at all: the fallback.
	sys.SetIdleConsole(nil)
	sys.PostOperatorReport(lines, fallback)
	sys.serviceLogins()

	if len(fellBack) != 1 || !slices.Equal(fellBack[0], lines) {
		t.Errorf("with no console, fell back %q", fellBack)
	}
}
