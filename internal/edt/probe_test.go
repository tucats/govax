package edt

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/edt/buffer"
	"github.com/tucats/govax/internal/termscript"
)

// This file reads testdata/edt168's captures, taken on VMS, into their
// cases' steps, and makes sessions over the probe's files for the unit
// tests. session_probe_test.go replays the captures through Run.

// probeFiles are the files testdata/edt168's scripts make (S02).
var probeFiles = map[string][]string{
	"LIST.TXT;1": {"Alpha line one", "Bravo", "Charlie line three is the longest", "Delta", "", "Echo final line"},
	"CASE.TXT;1": {
		"Maynard, MA", "Mixed Case Words here", "in albuquerque, new mexico",
		"The United States of America", "lowercase UPPERCASE MiXeD",
	},
	"TABS.TXT;1": {
		"This is the first line of text.", "This is the second line of text.",
		"This is the third line of text.", "This is the fourth line of text.",
	},
	"TEXT.TXT;1": {
		"The quick brown fox. It jumps!  Over the lazy dog? Yes.",
		"Second line, with words-and-hyphens; and (parens) here.",
		"",
		"A new paragraph starts here.  It has two",
		"lines and ends.",
		"   ",
		"Third\tparagraph, with a tab. Mr. Smith",
		"went home.",
		"",
		"",
		"Fourth paragraph after two empty lines.",
		"\f",
		"Page two begins here. PAGE marker",
		"Last line of page two",
	},
}

// probeStep is a line a script typed and what the session sent after it,
// to the next statement that types.
type probeStep struct {
	stmt  int
	typed string
	out   string
}

// readProbe reads a capture of testdata/edt168/vax into its cases' steps.
func readProbe(t *testing.T, name string) map[string][]probeStep {
	t.Helper()

	return readProbeIn(t, "edt168", name)
}

// readProbeIn reads a capture of testdata/<probe>/vax into its cases'
// steps.
func readProbeIn(t *testing.T, probe, name string) map[string][]probeStep {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", probe, "vax", name))
	if err != nil {
		t.Fatal(err)
	}

	cases := map[string][]probeStep{}

	var (
		cur    string
		step   *probeStep
		output []string
	)

	flush := func() {
		if step == nil {
			return
		}

		var b []byte

		if len(output) > 0 {
			b, err = termscript.DecodeCapture(strings.Join(output, "\n") + "\n")
		}

		if err != nil {
			t.Fatalf("%s at %d: %v", name, step.stmt, err)
		}

		step.out = string(b)
		cases[cur] = append(cases[cur], *step)
		step, output = nil, nil
	}

	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		if !strings.HasPrefix(line, "# ") {
			if step != nil && line != "" {
				output = append(output, line)
			}

			continue
		}

		fields := strings.SplitN(line[2:], " ", 3)
		if len(fields) < 3 {
			continue
		}

		n, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}

		switch fields[1] {
		case "NOTE":
			flush()

			if c, ok := strings.CutPrefix(fields[2], `"CASE `); ok {
				cur, _, _ = strings.Cut(c, " ")
			}

		case "TYPE", "KEY":
			flush()

			typed := fields[2]
			if fields[1] == "TYPE" {
				typed = strings.ReplaceAll(typed[1:len(typed)-1], `""`, `"`)
			} else {
				typed = "<" + typed + ">"
			}

			step = &probeStep{stmt: n, typed: typed}
		}
	}

	flush()

	return cases
}

// probeNow is the time DATE gave in edt168b's I01.
var probeNow = time.Date(2026, 12, 11, 21, 12, 13, 0, time.Local)

// probeSession is a session over a probe file, as EDIT/EDT starts it.
func probeSession(file string) *session {
	s := &session{
		term: &fakeTerminal{interactive: true}, buffers: buffer.NewSet(),
		set: defaultSettings(80, 24), startScreen: 80,
		opts: Options{Now: func() time.Time { return probeNow }},
	}

	// MAIN reads its lines as they are needed, as a session's does, so
	// SHOW BUFFER's count of lines read matches VMS's; EDIT/EDT has read
	// the first, to show it.
	lines, i := probeFiles[file], 0
	main := s.buffers.Current()
	main.SetSource(func() (buffer.Line, bool) {
		if i == len(lines) {
			return buffer.Line{}, false
		}

		i++

		return buffer.Line{Num: buffer.Whole(i), Text: lines[i-1]}, true
	})
	main.Line(0)

	return s
}

// TestCaseOnMove is DUPC, DLWC, and DMOV (edt168b's C01): the letters a
// later move passes over changed, a terminator alone changing nothing.
func TestCaseOnMove(t *testing.T) {
	t.Parallel()

	s := probeSession("CASE.TXT;1")
	s.nkEnter()

	for _, step := range []struct{ cmds, want string }{
		{"DUPC L", "[M]ixed Case Words here"},
		{"BR", "[M]AYNARD, MA"},
		{"2L DLWC -L", "[m]ixed case words here"},
		{"DMOV EL", "mixed case words here[<CR>]"},
		{"DUPC C", "[i]n albuquerque, new mexico"},
		{"-2W", "mixed case words [H]ERE"},
		{"DMOV W -W", "mixed case words [H]ERE"},
	} {
		if err := s.nkLine(step.cmds); err != nil {
			t.Fatalf("%q: %s", step.cmds, err.msg)
		}

		w, p := s.cursor()
		if got := s.cursorText(w, p); got != step.want {
			t.Errorf("%q: %q, want %q", step.cmds, got, step.want)
		}
	}
}
