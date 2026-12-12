package edt

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/edt/buffer"
	"github.com/tucats/govax/internal/termscript"
)

// This file replays testdata/edt168's captures, taken on VMS, against the
// nokeypad engine alone: each case's commands at the C* prompt, checked
// for the message and the line shown after each. Line mode's commands
// (SET TERMINAL HCPY, and EXT's) run without their output checked; the
// whole frame, bytes and all, is multitest's TestEDT168Oracle's.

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

	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "edt168", "vax", name))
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

// probeShown is what a change-mode command's output says: the message
// before the line, "" for none, and the line, the frame's CRs and LFs
// taken off. EXT's output before the line is left out.
func probeShown(out string) (msg, line string) {
	pieces := strings.Split(out, "\r\n")
	if len(pieces) < 3 {
		return "", "?" + out
	}

	middle := pieces[1 : len(pieces)-1]
	first := strings.TrimPrefix(middle[0], "\r")

	if m, ok := strings.CutPrefix(first, "\a"); ok && len(middle) > 1 {
		return m, strings.TrimPrefix(middle[len(middle)-1], "\r")
	}

	return "", strings.TrimPrefix(middle[len(middle)-1], "\r")
}

// probeSession is a session over a probe file, as EDIT/EDT starts it.
func probeSession(file string) *session {
	s := &session{
		term: &fakeTerminal{interactive: true}, buffers: buffer.NewSet(),
		set: defaultSettings(80, 24), startScreen: 80,
	}

	main := s.buffers.Current()
	for i, t := range probeFiles[file] {
		main.Append(buffer.Line{Num: buffer.Whole(i + 1), Text: t})
	}

	return s
}

// replayProbe replays a case's steps, skipping those skip names (by the
// statement's number) and every step after one of until's.
func replayProbe(t *testing.T, name string, steps []probeStep, skip map[int]string) {
	t.Helper()

	var (
		s      *session
		change bool
	)

	for _, st := range steps {
		if _, ok := skip[st.stmt]; ok {
			continue
		}

		typed := st.typed

		switch {
		case strings.HasPrefix(typed, "EDIT/EDT "):
			s, change = probeSession(strings.TrimPrefix(typed, "EDIT/EDT ")), false

			continue

		case s == nil:
			continue

		case !change && strings.EqualFold(typed, "CHANGE"):
			s.nkEnter()

			change = true

		case !change:
			s.noteRead(typed)
			s.commandLine(typed)

			continue

		case typed == "QUIT":
			s = nil

			continue

		case typed == "EX":
			s.nkLeave()

			change = false

			continue

		case strings.HasPrefix(typed, "EXT "):
			s.noteRead(typed)
			s.fromLineMode(func() { s.commandLine(strings.TrimPrefix(typed, "EXT ")) })

		default:
			s.noteRead(typed)

			if err := s.nkLine(typed); err != nil {
				msg, line := probeShown(st.out)
				w, p := s.cursor()

				if err.msg != msg || s.cursorText(w, p) != line {
					t.Errorf("%s %d %q: %q, %q; want %q, %q", name, st.stmt, typed, err.msg, s.cursorText(w, p), msg, line)
				}

				continue
			}
		}

		msg, line := probeShown(st.out)
		w, p := s.cursor()

		if msg != "" || s.cursorText(w, p) != line {
			t.Errorf("%s %d %q: %q, %q; want %q, %q", name, st.stmt, typed, "", s.cursorText(w, p), msg, line)
		}
	}
}

// TestProbeMovement replays the cases of the cursor's movement: every
// entity both ways (M01 to M07), each one's direction (Y01, Y02), and
// the command line (P01, P02).
func TestProbeMovement(t *testing.T) {
	t.Parallel()

	first := readProbe(t, "edt168.capture")
	third := readProbe(t, "edt168c.capture")

	for _, c := range []struct {
		name  string
		steps []probeStep
		skip  map[int]string
	}{
		{"M01", first["M01"], nil},
		{"M02", first["M02"], nil},
		{"M03", first["M03"], nil},
		{"M04", first["M04"], nil},
		{"M05", first["M05"], nil},
		{"M06", first["M06"], nil},
		{"M07", first["M07"], nil},
		{"P01", first["P01"], until(1136, "S and SN, subtask 6")},
		{"P02", first["P02"], nil},
		{"Y01", third["Y01"], nil},
		{"Y02", third["Y02"], nil},
		{"Y03", third["Y03"], until(415, "CHANGE with a range, subtask 8")},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if len(c.steps) == 0 {
				t.Fatal("no steps")
			}

			replayProbe(t, c.name, c.steps, c.skip)
		})
	}
}

// until skips a case's steps from statement n on, for the reason given.
func until(n int, reason string) map[int]string {
	skip := map[int]string{}
	for i := n; i < n+10000; i++ {
		skip[i] = reason
	}

	return skip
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
