package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The screen probe's oracle (docs/planning/PHASE-169 - EDT screen.md,
// subtask 8). testdata/edt169's three scripts typed their keys at VMS 7.1
// on simh, taking a picture of the screen (SCREEN) after each command
// line; vax/*.capture holds the pictures with the bytes. TestEDT169Oracle
// types the same keys at govax's driven console, each when the terminal
// reads, takes the same pictures, and holds each case's pictures to
// VMS's, in order: the cursor, the modes and the scrolling region, every
// row, and the reverse video runs. The bytes between the pictures aren't
// compared (Phase 166's Decision 7): govax draws a screen its own way.
//
// GOVAX_EDT169_DUMP names a directory to write both sides of each case
// that differs to, as <case>.vms and <case>.govax.

// edt169Scripts are the probe's scripts, in the order they ran.
var edt169Scripts = []string{"edt169", "edt169b", "edt169c"}

// edt169Theirs are the cases whose pictures differ from VMS's for a
// reason, with the reason, by picture: the picture's number in the case,
// from 1, or 0 for any. The oracle reports them and doesn't fail; a case
// is held to VMS in every other picture.
var edt169Theirs = map[string]map[int]string{
	// The driver's Cancel and Interrupt notices at EDT's key read: VMS's
	// began with CR or CR LF by a rule the run doesn't show, and ended
	// with CR LF; govax's driver begins by its cursor's column and leaves
	// a blank row (DEVIATIONS.md). EDT's redraw after it is compared.
	"edt169b M01": {28: cancelNotice},
	"edt169b E01": {
		9:  "the driver's Interrupt notice and DCL's prompt (DEVIATIONS.md); EDT draws nothing after CONTINUE, as on VMS",
		10: "the rows picture 9 left",
		11: "the rows picture 9 left",
	},
	"edt169c C05": {
		4:  cancelNotice,
		7:  cancelNotice,
		8:  "VMS redrew from where it believed the cursor was, a row off after the notice; govax draws where it is (Decision 14)",
		9:  "VMS's rows a row off since picture 8",
		10: "VMS's insert echoed past the notice (Decision 14)",
		11: cancelNotice,
		12: "VMS's insert echoed past the notice (Decision 14)",
	},

	// SHOW BUFFER's count of the lines read: on the screen VMS's EDT reads
	// further ahead than govax (44 lines for a window of 22), by a rule
	// the run doesn't show.
	"edt169b X02": {2: readAhead, 17: readAhead, 19: readAhead},
	"edt169c C03": {17: readAhead},
	"edt169c C04": {2: readAhead, 5: readAhead, 8: readAhead, 11: readAhead},

	// SET TERMINAL EDIT: VMS drew with a VT102's insert and delete line,
	// which the probe's VT100 hasn't; govax never uses them (Decision 9).
	"edt169b D01": {11: vt102, 12: vt102, 13: vt102},

	// VMS's driver wrapped EXT TYPE's long line by its own column count,
	// the escape sequences before it counted; govax writes the screen
	// unformatted, as IO$M_NOFORMAT.
	"edt169c C01": {22: "VMS's driver wrapped EXT TYPE's line by its column count, escape sequences counted"},

	// C07's -L within a wrapped line scrolled three rows, not the rule's
	// one (Decision 2, unexplained).
	"edt169c C07": {
		6: "-L within a wrapped line: VMS scrolled three rows, the rule one (Decision 2, unexplained)",
		7: "the window picture 6 left",
	},
}

// Reasons edt169Theirs gives more than once.
const (
	cancelNotice = "the driver's Cancel notice: VMS's began with CR or CR LF by a rule the run doesn't show, govax's by its column, with a blank row after (DEVIATIONS.md)"
	readAhead    = "SHOW BUFFER's lines read: VMS's EDT reads further ahead on the screen (unconfirmed rule)"
	vt102        = "SET TERMINAL EDIT: VMS used a VT102's insert and delete line, which the probe's VT100 hasn't (Decision 9)"
)

// edt169Statement matches a capture's statement line: its label, word,
// and the rest.
var edt169Statement = regexp.MustCompile(`^# ([\d.]+) (TYPE|KEY|SEND|NOTE|CASE|SCREEN)\b ?(.*)$`)

// edt169Convert is a probe script with its keys typed, and its pictures
// taken, when the terminal reads: each TYPE, KEY, SEND, SCREEN, and NOTE
// after a WAIT INPUT, the rest (its pacing, its WAITs, the INTERACT)
// dropped.
func edt169Convert(name, src string) string {
	var out strings.Builder

	out.WriteString("NOTE \"SCRIPT " + name + "\"\n")

	for _, line := range strings.Split(src, "\n") {
		word, _, _ := strings.Cut(strings.TrimSpace(line), " ")

		switch word {
		case "TYPE", "KEY", "SEND", "SCREEN", "NOTE":
			out.WriteString("WAIT INPUT\n" + line + "\n")
		}
	}

	out.WriteString("WAIT INPUT\n")

	return out.String()
}

// edt169Shot is a picture of the screen: the last key typed before it,
// and the picture's lines (its header, rows, and runs).
type edt169Shot struct {
	after   string
	picture []string
}

// edt169Shots splits a capture into its cases' pictures, by the case's
// identifier, and gives the cases in order.
func edt169Shots(capture string) (map[string][]edt169Shot, []string) {
	cases := map[string][]edt169Shot{}

	var (
		order   []string
		current string
		after   string
		inShot  bool
	)

	for _, line := range strings.Split(capture, "\n") {
		if m := edt169Statement.FindStringSubmatch(line); m != nil {
			inShot = false

			if id, ok := caseStart(m[2], m[3]); ok {
				current = id
				order = append(order, id)

				continue
			}

			switch m[2] {
			case "TYPE", "KEY", "SEND":
				after = m[2] + " " + m[3]
			}

			continue
		}

		switch {
		case strings.HasPrefix(line, "# SCREEN "):
			if current != "" {
				cases[current] = append(cases[current], edt169Shot{after: after, picture: []string{line}})
				inShot = true
			}
		case inShot && strings.HasPrefix(line, "#  "):
			shots := cases[current]
			shots[len(shots)-1].picture = append(shots[len(shots)-1].picture, line)
		default:
			inShot = false
		}
	}

	return cases, order
}

// edt169Compare is how a case's pictures differ, "" if they don't: for
// each that differs, its number, the key before it, and its lines that
// differ.
func edt169Compare(want, got []edt169Shot) (string, []int) {
	var (
		sb    strings.Builder
		which []int
	)

	if len(want) != len(got) {
		fmt.Fprintf(&sb, "  %d pictures, VMS took %d\n", len(got), len(want))
	}

	for i := range min(len(want), len(got)) {
		w, g := want[i].picture, got[i].picture
		if strings.Join(w, "\n") == strings.Join(g, "\n") {
			continue
		}

		// A picture at DCL's prompt, one row lower than VMS's: VMS's
		// prompt begins with CR LF, scrolling the page once more, and
		// govax's doesn't (DEVIATIONS.md). The rest must match.
		if p := edt169PromptScrolled(g); p != nil && strings.Join(w, "\n") == strings.Join(p, "\n") {
			continue
		}

		which = append(which, i+1)
		fmt.Fprintf(&sb, "  picture %d, after %s:\n", i+1, want[i].after)

		wSet, gSet := map[string]bool{}, map[string]bool{}
		for _, l := range w {
			wSet[l] = true
		}

		for _, l := range g {
			gSet[l] = true
		}

		for _, l := range w {
			if !gSet[l] {
				fmt.Fprintf(&sb, "    VMS:   %s\n", l)
			}
		}

		for _, l := range g {
			if !wSet[l] {
				fmt.Fprintf(&sb, "    govax: %s\n", l)
			}
		}
	}

	return sb.String(), which
}

// edt169Row matches a picture's row line: its number and its text.
var edt169Row = regexp.MustCompile(`^#\s+(\d+) \|(.*)\|$`)

// edt169Reverse matches a picture's reverse video run on a row.
var edt169Reverse = regexp.MustCompile(`^(#\s+reverse: row )(\d+)(,.*)$`)

// edt169Cursor matches a picture header's cursor row.
var edt169Cursor = regexp.MustCompile(`cursor (\d+),`)

// edt169PromptScrolled is govax's picture at DCL's prompt (the cursor on
// a row that begins "$ ") as VMS's prompt, which begins with CR LF, would
// have left it: on the last row, the page scrolled once more, each row
// but the last moved up a row and the one above the prompt blank, the
// reverse runs with them; on a row above it, the prompt a row lower.
// Nil if the picture isn't at DCL's prompt.
func edt169PromptScrolled(pic []string) []string {
	var rows [][2]string

	for _, l := range pic[1:] {
		if m := edt169Row.FindStringSubmatch(l); m != nil {
			rows = append(rows, [2]string{m[1], m[2]})
		}
	}

	m := edt169Cursor.FindStringSubmatch(pic[0])
	if m == nil || len(rows) < 3 {
		return nil
	}

	var cursor int

	_, _ = fmt.Sscan(m[1], &cursor)
	if cursor < 1 || cursor > len(rows) || !strings.HasPrefix(rows[cursor-1][1], "$ ") {
		return nil
	}

	last := len(rows)
	blank := strings.Repeat(" ", len(rows[0][1]))
	header := pic[0]
	moved := func(row int) int { return row - 1 } // where a row's text goes

	text := make([]string, last)

	if cursor == last {
		for i := range last - 2 {
			text[i] = rows[i+1][1]
		}

		text[last-2], text[last-1] = blank, rows[last-1][1]
	} else {
		for i := range last {
			text[i] = rows[i][1]
		}

		text[cursor-1], text[cursor] = blank, rows[cursor-1][1]
		header = edt169Cursor.ReplaceAllString(header, fmt.Sprintf("cursor %d,", cursor+1))
		moved = func(row int) int { return row }
	}

	out := []string{header}

	for i := range last {
		out = append(out, fmt.Sprintf("# %4s |%s|", rows[i][0], text[i]))
	}

	for _, l := range pic[1:] {
		m := edt169Reverse.FindStringSubmatch(l)
		if m == nil {
			continue
		}

		var row int

		_, _ = fmt.Sscan(m[2], &row)
		if r := moved(row); r >= 1 && r < last {
			out = append(out, fmt.Sprintf("%s%d%s", m[1], r, m[3]))
		}
	}

	return out
}

// TestEDT169Oracle runs the probe's scripts at govax and compares their
// pictures.
func TestEDT169Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	edt169Oracle(t, consoleOracleRun)
}

// edt169Oracle runs the probe's scripts by run and compares their
// pictures with VMS's.
func edt169Oracle(t *testing.T, run oracleRun) {
	t.Helper()

	dir := filepath.Join("..", "..", "testdata", "edt169")

	script := "SET FAILURE CONTINUE\n"

	for _, name := range edt169Scripts {
		src, err := os.ReadFile(filepath.Join(dir, name+".script"))
		if err != nil {
			t.Fatal(err)
		}

		script += edt169Convert(name, string(src))
	}

	r := run(t, multitest.Options{SystemVolume: true}, script)
	if !r.OK() {
		t.Errorf("%v", r.Failures)
	}

	if dump := os.Getenv("GOVAX_EDT169_DUMP"); dump != "" {
		_ = os.WriteFile(filepath.Join(dump, "govax.capture"), []byte(r.Capture), 0o644)
	}

	parts := edt166Parts(r.Capture)

	var failed, reported []string

	// differing is the pictures of each case that differs (stalePictures).
	differing := map[string][]int{}

	for _, name := range edt169Scripts {
		vax, err := os.ReadFile(filepath.Join(dir, "vax", name+".capture"))
		if err != nil {
			t.Fatal(err)
		}

		want, order := edt169Shots(string(vax))
		got, _ := edt169Shots(parts[name])

		for _, id := range order {
			key := name + " " + id

			diff, which := edt169Compare(want[id], got[id])
			if diff == "" {
				continue
			}

			differing[key] = differingPictures(which)

			if dump := os.Getenv("GOVAX_EDT169_DUMP"); dump != "" {
				_ = os.WriteFile(filepath.Join(dump, key+".vms"), []byte(edt169Join(want[id])), 0o644)
				_ = os.WriteFile(filepath.Join(dump, key+".govax"), []byte(edt169Join(got[id])), 0o644)
			}

			if why := edt169Why(key, which, len(want[id]) == len(got[id])); why != "" {
				reported = append(reported, fmt.Sprintf("%s (%s):\n%s", key, why, diff))

				continue
			}

			failed = append(failed, key+":\n"+diff)
		}
	}

	sort.Strings(reported)

	for _, r := range reported {
		t.Logf("differs, as expected: %s", r)
	}

	for _, f := range failed {
		t.Errorf("differs from VMS: %s", f)
	}

	stalePictures(t, edt169Theirs, differing)
}

// edt169Why is the reason a case's pictures differ, "" unless every
// picture that differs has one (edt169Theirs) and they are as many as
// VMS's.
func edt169Why(key string, which []int, sameCount bool) string {
	reasons := edt169Theirs[key]
	if reasons == nil {
		return ""
	}

	if why, ok := reasons[0]; ok {
		return why
	}

	if !sameCount {
		return ""
	}

	var whys []string

	for _, n := range which {
		why, ok := reasons[n]
		if !ok {
			return ""
		}

		whys = append(whys, fmt.Sprintf("%d: %s", n, why))
	}

	return strings.Join(whys, "; ")
}

// edt169Join is a case's pictures as text, for a diff.
func edt169Join(shots []edt169Shot) string {
	var sb strings.Builder

	for i, s := range shots {
		fmt.Fprintf(&sb, "## picture %d, after %s\n%s\n", i+1, s.after, strings.Join(s.picture, "\n"))
	}

	return sb.String()
}
