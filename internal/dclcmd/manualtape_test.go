package dclcmd_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// manualExample is a program of MACRO32-MANUAL.md and the session that
// runs it: the commands typed, each with the lines it writes.
type manualExample struct {
	source string
	steps  []manualStep
}

type manualStep struct {
	command string
	output  []string
}

// manualExampleNamed finds the program whose .TITLE line is title (the
// module's name and its words, which tell two SQUARES apart) in the
// manual's text, and the session (the text block after it).
func manualExampleNamed(t *testing.T, manual, title string) manualExample {
	t.Helper()

	re := regexp.MustCompile("(?s)```asm\n(\\s*\\.TITLE\\s+" + regexp.QuoteMeta(title) + "\n.*?)```\\s*```text\n(.*?)```")

	m := re.FindStringSubmatch(manual)
	if m == nil {
		t.Fatalf("MACRO32-MANUAL.md has no program %s followed by its session", title)
	}

	ex := manualExample{source: m[1]}

	for _, line := range strings.Split(strings.TrimRight(m[2], "\n"), "\n") {
		if cmd, ok := strings.CutPrefix(line, "$ "); ok {
			ex.steps = append(ex.steps, manualStep{command: cmd})

			continue
		}

		if len(ex.steps) > 0 {
			last := &ex.steps[len(ex.steps)-1]
			last.output = append(last.output, line)
		}
	}

	return ex
}

// TestManualTapeExamples runs MACRO32-MANUAL.md's two tape examples,
// "Reading and writing a tape" (TAPES, on a foreign tape) and "A file on
// a tape with RMS" (SQUARES, on a labeled one), as the manual's sessions
// type them, and holds each command's output to the manual's, so that
// the manual's examples stay true.
func TestManualTapeExamples(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile(filepath.Join("..", "..", "docs", "MACRO32-MANUAL.md"))
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct{ name, title string }{
		{"TAPES", "TAPES   Write records to a tape and read them back"},
		{"SQUARES", "SQUARES Write a file on a tape with RMS and read it back"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			title := c.name
			ex := manualExampleNamed(t, string(text), c.title)

			s := consoletest.NewSystem(t, nil)
			loadReel(t, s, "MUA0", false)
			s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[MANUAL]", "SET DEFAULT SYS$SYSDEVICE:[MANUAL]")
			s.WriteText("[MANUAL]"+title+".MAR", strings.Split(strings.TrimRight(ex.source, "\n"), "\n")...)

			for _, step := range ex.steps {
				got := strings.Split(strings.TrimRight(s.Run(step.command), "\n"), "\n")
				for i := range got {
					got[i] = strings.TrimRight(got[i], " ")
				}

				want := step.output
				if len(want) == 0 {
					want = []string{""}
				}

				if strings.Join(got, "\n") != strings.Join(want, "\n") {
					t.Errorf("$ %s\n%s\nwant (the manual)\n%s", step.command, strings.Join(got, "\n"), strings.Join(want, "\n"))
				}
			}
		})
	}
}
