package console

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/testproc"
)

// docs/planning/PHASE-142 - DCL API support.md, subtask 12: the CLI$
// routines' example on the system volume, SYS$SYSROOT:[SYSHLP.EXAMPLES.CLI]
// (internal/bootdata's examples/cli), built and run as its README.TXT says,
// its example session and messages held to what the README shows.

// readmeSession is README.TXT's example session and DCL's refusals: the
// commands to give (DCL's, LEDGER>'s, and replies to prompts) and the lines
// the README shows them printing.
type readmeSession struct {
	dcl     []string // the session's DCL command, then LEDGER's input
	input   []string
	output  []string
	refusal map[string][]string // a refused LEDGER command, and its lines
}

// readReadme reads README.TXT's session and refusals.
func readReadme(t *testing.T) readmeSession {
	t.Helper()

	b, err := fs.ReadFile(bootdata.FS, "examples/cli/readme.txt")
	if err != nil {
		t.Fatal(err)
	}

	text := string(b)
	s := readmeSession{refusal: map[string][]string{}}

	// DCL refuses a command ... before LEDGER runs: each "$ LEDGER" line
	// and the two lines under it.
	block := text[strings.Index(text, "DCL refuses a command"):strings.Index(text, "LEDGER's commands\n")]

	var cmd string

	for _, l := range strings.Split(block, "\n") {
		switch {
		case strings.HasPrefix(l, "  $ "):
			cmd = l[4:]
		case cmd != "" && strings.HasPrefix(l, "  "):
			s.refusal[cmd] = append(s.refusal[cmd], l[2:])
		}
	}

	block = text[strings.Index(text, "An example session\n"):strings.Index(text, "How LEDGER.PLI does it\n")]

	for _, l := range strings.Split(block, "\n")[2:] {
		if !strings.HasPrefix(l, "  ") {
			continue
		}

		l = l[2:]

		switch {
		case l == "$":
		case strings.HasPrefix(l, "$ "):
			s.dcl = append(s.dcl, l)
		case strings.HasPrefix(l, "LEDGER> "):
			s.input = append(s.input, strings.TrimPrefix(l, "LEDGER> "))
		case strings.HasPrefix(l, "_Amount: "):
			s.input = append(s.input, strings.TrimPrefix(l, "_Amount: "))
		default:
			s.output = append(s.output, l)
		}
	}

	return s
}

// TestCLIExample builds LEDGER from the system volume's example directory
// with README.TXT's commands, and runs its example session.
func TestCLIExample(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, false)
	readme := readReadme(t)

	quietly(t, run,
		"CREATE/DIRECTORY [.LEDGER]",
		"SET DEFAULT [.LEDGER]",
		"COPY SYS$SYSROOT:[SYSHLP.EXAMPLES.CLI]*.* []",
		"SET COMMAND/OBJECT LEDGERCMD",
		"PLI LEDGER",
		"LINK LEDGER,LEDGERCMD",
		`DEFINE LEDGER_DIR 'F$ENVIRONMENT("DEFAULT")'`,
		"SET COMMAND LEDGER")

	if len(readme.dcl) != 1 || len(readme.input) < 8 || len(readme.output) < 12 {
		t.Fatalf("README.TXT's session: %+v", readme)
	}

	writeText(t, c, "[TEST.LEDGER]SESSION.COM", append(append(readme.dcl, readme.input...), "$ EXIT")...)

	var got []string

	for _, l := range strings.Split(strings.TrimRight(run("@SESSION"), "\n"), "\n") {
		got = append(got, strings.TrimRight(l, " "))
	}

	if strings.Join(got, "\n") != strings.Join(readme.output, "\n") {
		t.Errorf("README.TXT's session:\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(readme.output, "\n"))
	}

	if len(readme.refusal) != 2 {
		t.Errorf("README.TXT's refusals: %v", readme.refusal)
	}

	for cmd, want := range readme.refusal {
		if got := strings.TrimRight(run(cmd), "\n"); got != strings.Join(want, "\n") {
			t.Errorf("%s:\n got:\n%s\nwant:\n%s", cmd, got, strings.Join(want, "\n"))
		}
	}
}
