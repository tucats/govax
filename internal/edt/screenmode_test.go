package edt

import (
	"fmt"
	"strings"
	"testing"
)

// Nokeypad mode on the screen (docs/planning/PHASE-169 - EDT screen.md,
// subtask 5), driven through Run at a terminal that reads keys. The
// expected screens are VMS's, as testdata/edt169's captures show them
// (W01, M01, I01, X02, C01, C06), worked into rows and cursors by hand.

// keyTerm is a terminal that reads keys, its output going to a
// vtscreen. Its items are keys (a string is split into its keys, an
// escape sequence whole), reads that end otherwise (an Input: ctrlC's
// and ctrlY's), and checks, a check running when a read reaches it, so
// it sees the screen as it was when the keys before it were done. A line
// read takes keys to a RETURN, echoing them as the driver would.
type keyTerm struct {
	*vtTerminal
	items []any
	keys  []Input
}

// ctrlC is a key read a Ctrl/C cancelled, the driver's Cancel written on
// the row below as VMS's driver writes it (edt169c's C05); ctrlY is one a
// Ctrl/Y interrupted, DCL's CONTINUE having resumed EDT.
var (
	ctrlC = Input{Kind: InputCancelled}
	ctrlY = Input{Kind: InputResumed}
)

// newKeyTerm is a key-reading terminal width by height.
func newKeyTerm(width, height int, items ...any) *keyTerm {
	return &keyTerm{vtTerminal: newVTTerminal(width, height), items: items}
}

func (k *keyTerm) KeyReads() bool { return true }

// Write writes text as DCL's terminal does, each "\n" a CR and a LF.
func (k *keyTerm) Write(text string) {
	k.vtTerminal.Write(strings.ReplaceAll(text, "\n", "\r\n"))
}

// next is the next key or read's end, running the checks before it.
func (k *keyTerm) next() Input {
	for len(k.keys) == 0 {
		if len(k.items) == 0 {
			return Input{Kind: InputStopped}
		}

		item := k.items[0]
		k.items = k.items[1:]

		switch v := item.(type) {
		case func():
			v()
		case Input:
			k.keys = append(k.keys, v)
		case string:
			for v != "" {
				n := keyLength(v)
				k.keys = append(k.keys, Input{Kind: InputLine, Text: v[:n]})
				v = v[n:]
			}
		}
	}

	in := k.keys[0]
	k.keys = k.keys[1:]

	return in
}

func (k *keyTerm) ReadKey() Input {
	in := k.next()
	if in.Kind == InputCancelled {
		_, _ = k.vt.Write([]byte("\r\n\x1b7\x1b[7m Cancel \x1b[m\x1b8\r\n"))
	}

	return in
}

func (k *keyTerm) ReadLine(prompt string) Input {
	k.Write(prompt)

	var line strings.Builder

	for {
		in := k.next()
		if in.Kind != InputLine {
			return in
		}

		if in.Text == keyReturn {
			k.Write(line.String() + "\r\n")

			return Input{Kind: InputLine, Text: line.String()}
		}

		line.WriteString(in.Text)
	}
}

// screenRun runs EDT at term over a file of lines.
func screenRun(t *testing.T, lines []string, term *keyTerm) uint32 {
	t.Helper()

	in := &InputFile{Name: "DISK$USER:[TEST]TEST.TXT;1", Lines: lines}

	return Run(term, Options{Input: "TEST.TXT", Files: &fakeFiles{in: in, name: "DISK$USER:[TEST]TEST.TXT;2"}})
}

// expect is a check that the screen's rows (from 1) hold the texts given,
// trailing blanks off, and the cursor is at row,col; and, for each
// "reverse:" text, that the picture has it.
func expect(t *testing.T, term *keyTerm, what string, row, col int, rows map[int]string, reverse ...string) func() {
	return func() {
		t.Helper()

		vt := term.vt

		for r, want := range rows {
			if got := strings.TrimRight(vt.Row(r), " "); got != want {
				t.Errorf("%s: row %d %q, want %q", what, r, got, want)
			}
		}

		if r, c := vt.Cursor(); r != row || c != col {
			t.Errorf("%s: cursor %d,%d, want %d,%d", what, r, c, row, col)
		}

		pic := vt.Picture()

		for _, rv := range reverse {
			if !strings.Contains(pic, "reverse: "+rv) {
				t.Errorf("%s: no reverse %q in\n%s", what, rv, pic)
			}
		}
	}
}

// noReverse is a check that nothing is in reverse video.
func noReverse(t *testing.T, term *keyTerm, what string) func() {
	return func() {
		t.Helper()

		if pic := term.vt.Picture(); strings.Contains(pic, "reverse:") {
			t.Errorf("%s: reverse video in\n%s", what, pic)
		}
	}
}

// TestScreenInAndOut is W01: CHANGE's first screen of a short file, EX
// leaving the window scrolled up a line with EX on it and line mode's
// prompt at the foot, CHANGE again after TYPE 3 with the cursor on line
// 3, and QUIT's leaving.
func TestScreenInAndOut(t *testing.T) {
	t.Parallel()

	term := newKeyTerm(80, 24)
	term.items = []any{
		"SET NOKEYPAD\r", "CHANGE\r",
		func() {
			expect(t, term, "CHANGE", 1, 1, map[int]string{
				1: "Alpha line one", 6: "Echo final line", 7: "[EOB]", 8: "", 23: "", 24: "",
			})()

			if !strings.Contains(term.vt.Picture(), "scrolling region 1-22") {
				t.Error("no region 1-22")
			}
		},
		"EX\r",
		expect(t, term, "EX", 24, 2, map[int]string{1: "Bravo", 22: "EX", 23: "", 24: "*"}, "row 22, columns 1-2"),
		"TYPE 3\r", "CHANGE\r",
		expect(t, term, "CHANGE again", 3, 1, map[int]string{1: "Alpha line one", 3: "Charlie line three is the longest", 7: "[EOB]"}),
		"QUIT\r",
	}

	if got := screenRun(t, shortLines, term); got != StatusSuccess {
		t.Errorf("status %d", got)
	}

	out := term.out.String()
	if !strings.HasSuffix(out, "\x1b[;24r\x1b[m\x1b[24H\r\n\r\x1b[m\x1b)B\x1b[;r\x1b[24H\r\x1b>") {
		t.Errorf("QUIT's leaving: %q", out[max(0, len(out)-80):])
	}

	if strings.Count(out, "\x1b\\\x1b<\x1b[?6l\x1b[m\x1b)0\x1b[4l\x1b[H\x1b[H\x1b[?3l\x1b[;22r\x1b[H\x1b>\x1b[J") != 2 {
		t.Errorf("going in not VMS's sequence twice: %q", out)
	}
}

// TestCommandRow is M01: the keys echoed in reverse video on row 23,
// DELETE and Ctrl/U, a move's rows cleared, an error's bell and message
// with the command kept until the next key, an empty line clearing them,
// 3C), a line longer than the row (45 moves of a character), and Ctrl/W
// put in the line.
func TestCommandRow(t *testing.T) {
	t.Parallel()

	var term *keyTerm

	bells := func(want int) func() {
		return func() {
			if got := term.vt.Bells(); got != want {
				t.Errorf("%d bells, want %d", got, want)
			}
		}
	}

	term = newKeyTerm(80, 24, "SET NOKEYPAD\r", "CHANGE\r")
	term.items = append(term.items,
		"5L",
		expect(t, term, "5L typed", 23, 3, map[int]string{23: "5L"}, "row 23, columns 1-2"),
		"\r",
		expect(t, term, "5L run", 6, 1, map[int]string{23: "", 24: ""}),
		noReverse(t, term, "5L run"),
		"XYZ", keyDelete,
		expect(t, term, "DELETE", 23, 3, map[int]string{23: "XY"}, "row 23, columns 1-2"),
		keyCtrlU,
		expect(t, term, "Ctrl/U", 6, 1, map[int]string{23: ""}),
		"L\r", "XYZ\r",
		expect(t, term, "Invalid subcommand", 7, 1, map[int]string{23: "XYZ", 24: "Invalid subcommand"},
			"row 23, columns 1-3", "row 24, columns 1-18"),
		bells(1),
		"L\r",
		expect(t, term, "past the bottom", 7, 1, map[int]string{23: "L", 24: "Advance past bottom of buffer"}),
		"BR -L\r",
		expect(t, term, "past the top", 1, 1, map[int]string{23: "BR -L", 24: "Backup past top of buffer"}),
		"C\r",
		expect(t, term, "the next key clears", 1, 2, map[int]string{23: "", 24: ""}),
		"3C)\r",
		expect(t, term, "3C)", 1, 5, map[int]string{23: "", 24: ""}),
		"40000L\r", "\r",
		expect(t, term, "an empty line clears", 1, 5, map[int]string{23: "", 24: ""}),
		strings.Repeat("C ", 44)+"C",
		expect(t, term, "a long line", 24, 10, map[int]string{23: strings.TrimRight(strings.Repeat("C ", 40), " "), 24: "C C C C C"},
			"row 23, columns 1-80", "row 24, columns 1-9"),
		"\r",
		expect(t, term, "a long line run", 3, 29, map[int]string{23: "", 24: ""}),
		"L\x17\r",
		expect(t, term, "Ctrl/W in the line", 4, 1, map[int]string{23: "L^W", 24: "Invalid subcommand"}),
		"EXT SET QUIET\r", "XYZ\r",
		bells(5),
		"BELL\r",
		bells(6),
		"QUIT\r",
	)

	screenRun(t, shortLines, term)
}

// TestScreenArrows is W05 and C06: an arrow at an empty line moves at
// once (DOWN keeping V's column across a short line), its error on row
// 24 alone; an arrow in a line being typed ends it without its move.
func TestScreenArrows(t *testing.T) {
	t.Parallel()

	term := newKeyTerm(80, 24, "SET NOKEYPAD\r", "CHANGE\r")
	term.items = append(term.items,
		"\x1b[A",
		expect(t, term, "UP at the top", 1, 1, map[int]string{23: "", 24: "Backup past top of buffer"}),
		"10C\r", "\x1b[B",
		expect(t, term, "DOWN", 2, 6, nil),
		"\x1b[B",
		expect(t, term, "DOWN again", 3, 11, nil),
		"\x1b[C",
		expect(t, term, "RIGHT", 3, 12, nil),
		"EL", "\x1b[D",
		expect(t, term, "EL then LEFT", 3, 34, map[int]string{23: ""}),
		"2", "\x1b[B",
		expect(t, term, "2 then DOWN", 3, 34, map[int]string{23: "2", 24: "Invalid subcommand"}),
		"QUIT\r",
	)

	screenRun(t, shortLines, term)
}

// TestScreenInsert is I01: I alone leaves I on row 23 and the cursor in
// the text; keys go in, RETURN splits (the rows below pushed down),
// DELETE erases, TAB and Ctrl/U are inserted, Ctrl/Z ends it and clears
// row 23; Iabc^Z inserts with no insert state; BR RW leaves its line on
// row 23 for the insert state.
func TestScreenInsert(t *testing.T) {
	t.Parallel()

	term := newKeyTerm(80, 24, "SET NOKEYPAD\r", "CHANGE\r")
	term.items = append(term.items,
		"L 3C\r", "I\r",
		expect(t, term, "I", 2, 4, map[int]string{23: "I"}, "row 23, columns 1"),
		"xyz",
		expect(t, term, "xyz", 2, 7, map[int]string{2: "Braxyzvo"}),
		"\r",
		expect(t, term, "RETURN", 3, 1, map[int]string{2: "Braxyz", 3: "vo", 4: "Charlie line three is the longest"}),
		"new line", keyDelete, keyDelete, "\t", "t", keyCtrlU, "after",
		expect(t, term, "typed", 3, 17, map[int]string{3: "new li  t^Uaftervo"}),
		keyCtrlZ,
		expect(t, term, "Ctrl/Z", 3, 17, map[int]string{23: ""}),
		"Iabc^Z\r",
		expect(t, term, "Iabc^Z", 3, 20, map[int]string{3: "new li  t^Uafterabcvo", 23: ""}),
		"BR RW\r",
		expect(t, term, "BR RW", 1, 1, map[int]string{1: "line one", 23: "BR RW"}),
		"Omega", "\x1b[D",
		expect(t, term, "an arrow inserted", 1, 13, map[int]string{1: "Omega<ESC>[Dline one"}),
		keyCtrlZ,
		"QUIT\r",
	)

	screenRun(t, shortLines, term)
}

// TestScreenWrapInsert is C01 at SET WRAP 30: nothing wraps as text is
// typed; at Ctrl/Z past column 30 the line breaks after the last blank
// before the cursor, the cursor going with the text after it.
func TestScreenWrapInsert(t *testing.T) {
	t.Parallel()

	term := newKeyTerm(80, 24, "SET NOKEYPAD\r", "SET WRAP 30\r", "CHANGE\r")
	term.items = append(term.items,
		"I\r", "aaa bbb ccc ddd eee fff ggg hhh iii jjj ",
		expect(t, term, "typed", 1, 41, map[int]string{1: "aaa bbb ccc ddd eee fff ggg hhh iii jjj Alpha line one"}),
		keyCtrlZ,
		expect(t, term, "broken after the blank", 2, 1, map[int]string{
			1: "aaa bbb ccc ddd eee fff ggg hhh iii jjj", 2: "Alpha line one",
		}),
		"I\r", "kkk lll mmm nnn ooo ppp qqq rrr", keyCtrlZ,
		expect(t, term, "broken before rrr", 3, 4, map[int]string{2: "kkk lll mmm nnn ooo ppp qqq", 3: "rrrAlpha line one"}),
		"I\r", "short ", keyCtrlZ,
		expect(t, term, "short", 3, 10, map[int]string{3: "rrrshort Alpha line one"}),
		"QUIT\r",
	)

	screenRun(t, shortLines, term)
}

// reverses is a check that the screen's reverse video runs are exactly
// want ("row 23, columns 1-10").
func reverses(t *testing.T, term *keyTerm, what string, want ...string) func() {
	return func() {
		t.Helper()

		var got []string

		for _, l := range strings.Split(term.vt.Picture(), "\n") {
			if _, run, ok := strings.Cut(l, "reverse: "); ok {
				got = append(got, run)
			}
		}

		if strings.Join(got, "; ") != strings.Join(want, "; ") {
			t.Errorf("%s: reverse video %q, want %q", what, got, want)
		}
	}
}

// TestScreenEXT is X02 and C04: one line of EXT's output on row 24 with
// no "Press return to continue", in reverse video unless TYPE's; none
// clearing the rows at once; more scrolled up the page from row 24, the
// command with it, in the command row's reverse video until TYPE's lines,
// then "Press return to continue " in reverse, and any key thrown away
// and the window drawn again; EXT FIND showing another buffer.
func TestScreenEXT(t *testing.T) {
	t.Parallel()

	term := newKeyTerm(80, 24, "SET NOKEYPAD\r", "CHANGE\r")
	term.items = append(term.items,
		"EXT SHOW BUFFER\r",
		expect(t, term, "SHOW BUFFER", 24, 26, map[int]string{21: "EXT SHOW BUFFER", 24: "Press return to continue"}),
		reverses(t, term, "SHOW BUFFER", "row 21, columns 1-15", "row 22, columns 1-21", "row 23, columns 1-21", "row 24, columns 1-25"),
		"\r",
		expect(t, term, "redrawn", 1, 1, map[int]string{1: "Line 01 of NUM.TXT, a numbered line", 22: "Line 22 of NUM.TXT, a numbered line"}),
		reverses(t, term, "redrawn"),
		"EXT TYPE 1:30\r",
		expect(t, term, "TYPE 1:30", 24, 26, map[int]string{23: "   30       Line 30 of NUM.TXT, a numbered line"}),
		reverses(t, term, "TYPE 1:30", "row 24, columns 1-25"),
		"\r", "EXT TYPE 5\r",
		expect(t, term, "TYPE 5", 5, 1, map[int]string{23: "EXT TYPE 5", 24: "    5       Line 05 of NUM.TXT, a numbered line"}),
		reverses(t, term, "TYPE 5", "row 23, columns 1-10"),
		"\r", "EXT SET TAB 4\r",
		expect(t, term, "no output", 5, 1, map[int]string{23: "", 24: ""}),
		"EXT FOO\r",
		expect(t, term, "an error", 24, 26, map[int]string{21: "EXT FOO", 23: "Unrecognized command"}),
		reverses(t, term, "an error", "row 21, columns 1-7", "row 22, columns 1-6", "row 23, columns 1-20", "row 24, columns 1-25"),
		"\r", "EXT SHOW SCREEN\r",
		expect(t, term, "SHOW SCREEN", 5, 1, map[int]string{23: "EXT SHOW SCREEN", 24: "80"}),
		reverses(t, term, "SHOW SCREEN", "row 23, columns 1-15", "row 24, columns 1-2"),
		"L",
		expect(t, term, "the next key", 23, 2, map[int]string{23: "L", 24: ""}),
		"\r", "EXT FIND =PASTE\r",
		expect(t, term, "PASTE", 1, 1, map[int]string{1: "[EOB]", 2: ""}),
		"EXT FIND =MAIN\r",
		expect(t, term, "MAIN", 1, 1, map[int]string{1: "Line 01 of NUM.TXT, a numbered line"}),
		"EXT TYPE 10; SHOW BUFFER\r",
		reverses(t, term, "TYPE and SHOW", "row 20, columns 1-24", "row 24, columns 1-25"),
		// C04: L, DOWN, and Ctrl/Z each end it, thrown away.
		"L",
		expect(t, term, "L thrown away", 10, 1, map[int]string{23: "", 24: ""}),
		"\r", "EXT SHOW BUFFER\r", "\x1b[B",
		expect(t, term, "DOWN thrown away", 10, 1, nil),
		"EXT SHOW BUFFER\r", keyCtrlZ,
		expect(t, term, "Ctrl/Z thrown away", 10, 1, map[int]string{23: ""}),
		"EXT QUIT\r",
	)

	if got := screenRun(t, numLines(), term); got != StatusSuccess {
		t.Errorf("status %d", got)
	}

	if !strings.HasSuffix(term.out.String(), "\x1b[;r\x1b[24H\r\x1b>") {
		t.Errorf("EXT QUIT didn't leave")
	}
}

// TestScreenVerbs: TOP, SHL, SHR, and REF on the screen (W07, L01).
func TestScreenVerbs(t *testing.T) {
	t.Parallel()

	term := newKeyTerm(80, 24, "SET NOKEYPAD\r", "CHANGE\r")
	term.items = append(term.items,
		"10L TOP\r",
		expect(t, term, "TOP", 1, 1, map[int]string{1: "Line 11 of NUM.TXT, a numbered line"}),
		"SHL\r",
		expect(t, term, "SHL", 1, 1, map[int]string{1: "of NUM.TXT, a numbered line"}),
		"9SHR\r",
		expect(t, term, "SHR", 1, 1, map[int]string{1: "Line 11 of NUM.TXT, a numbered line"}),
		func() { _, _ = term.vt.Write([]byte("\x1b[5;1Hjunk")) },
		"REF\r",
		expect(t, term, "REF", 1, 1, map[int]string{5: "Line 15 of NUM.TXT, a numbered line"}),
		"QUIT\r",
	)

	screenRun(t, numLines(), term)
}

// TestScreenNotAtVT100: CHANGE at a VT52 is "Unrecognized command" still,
// under SET KEYPAD and NOKEYPAD.
func TestScreenNotAtVT100(t *testing.T) {
	t.Parallel()

	for _, set := range []string{"SET TERMINAL VT52\r", "SET NOKEYPAD\rSET TERMINAL VT52\r"} {
		term := newKeyTerm(80, 24, set+"CHANGE\r", "QUIT\r")
		screenRun(t, shortLines, term)

		if !strings.Contains(term.out.String(), "Unrecognized command") {
			t.Errorf("%q: CHANGE %q", set, term.out.String())
		}
	}
}

// TestScreenSizesRun is nokeypad mode at 132 × 50 and 100 × 30: the window
// the page less two, the command and message rows the last two.
func TestScreenSizesRun(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{132, 50}, {100, 30}} {
		cols, rows := size[0], size[1]

		term := newKeyTerm(cols, rows, "SET NOKEYPAD\r", "CHANGE\r")
		term.items = append(term.items,
			"40L\r",
			func() {
				if r, _ := term.vt.Cursor(); r != 2*(rows-2)/3+1 {
					t.Errorf("%dx%d: 40L's cursor on row %d, want %d", cols, rows, r, 2*(rows-2)/3+1)
				}
			},
			"XYZ\r",
			expect(t, term, fmt.Sprintf("%dx%d", cols, rows), 2*(rows-2)/3+1, 1,
				map[int]string{rows - 1: "XYZ", rows: "Invalid subcommand"}),
			"QUIT\r",
		)

		screenRun(t, numLines(), term)

		if !strings.Contains(term.out.String(), fmt.Sprintf("\x1b[;%dr", rows-2)) {
			t.Errorf("%dx%d: no region of %d rows", cols, rows, rows-2)
		}
	}
}

// TestScreenLines is W06's SET LINES given with EXT: the window and its
// region shrink, SET CURSOR pulled in (7:14 to 7:9 at 10 lines, 7:7 at 8,
// and kept at 22), the cursor held on row 8 by 7:7, the bounds
// "Numeric value illegal", and one line with no region, its cursor
// still at the window's top when the window grows again.
func TestScreenLines(t *testing.T) {
	t.Parallel()

	term := newKeyTerm(80, 24)

	region := func(what string, want int) func() {
		return func() {
			if top, bottom := term.vt.Margins(); top != 1 || bottom != want {
				t.Errorf("%s: region %d-%d, want 1-%d", what, top, bottom, want)
			}
		}
	}

	term.items = []any{
		"SET NOKEYPAD\r", "CHANGE\r",
		"EXT SET LINES 10\r",
		expect(t, term, "SET LINES 10", 1, 1, map[int]string{10: "Line 10 of NUM.TXT, a numbered line", 11: "", 22: ""}),
		region("SET LINES 10", 10),
		"5L\r", "L\r", "L\r",
		expect(t, term, "row 8", 8, 1, map[int]string{1: "Line 01 of NUM.TXT, a numbered line"}),
		"EXT SHOW CURSOR\r",
		expect(t, term, "7:9", 8, 1, map[int]string{24: "7:9"}),
		"\r", "EXT SET LINES 8\r",
		expect(t, term, "SET LINES 8", 8, 1, map[int]string{8: "Line 08 of NUM.TXT, a numbered line", 9: "", 10: ""}),
		region("SET LINES 8", 8),
		"EXT SHOW CURSOR\r",
		expect(t, term, "7:7", 8, 1, map[int]string{24: "7:7"}),
		"\r", "EXT SET LINES 22\r", "EXT SHOW CURSOR\r",
		expect(t, term, "7:7 kept", 8, 1, map[int]string{22: "Line 22 of NUM.TXT, a numbered line", 24: "7:7"}),
		"\r", "BR 14L\r", "L\r",
		expect(t, term, "held on row 8", 8, 1, map[int]string{1: "Line 09 of NUM.TXT, a numbered line"}),
		"EXT SET LINES 23\r",
		expect(t, term, "SET LINES 23", 8, 1, map[int]string{24: "Numeric value illegal"}),
		"\r", "EXT SET CURSOR 5:22\r",
		expect(t, term, "SET CURSOR 5:22", 8, 1, map[int]string{24: "Numeric value illegal"}),
		"\r", "EXT SET LINES 1\r",
		expect(t, term, "SET LINES 1", 1, 1, map[int]string{1: "Line 16 of NUM.TXT, a numbered line", 2: ""}),
		region("SET LINES 1", 24),
		"L\r", "L\r",
		expect(t, term, "L at one line", 1, 1, map[int]string{1: "Line 18 of NUM.TXT, a numbered line"}),
		"EXT SET LINES 22\r",
		expect(t, term, "SET LINES 22", 1, 1, map[int]string{1: "Line 18 of NUM.TXT, a numbered line", 22: "Line 39 of NUM.TXT, a numbered line"}),
		region("SET LINES 22", 22),
		"QUIT\r",
	}

	screenRun(t, numLines(), term)
}

// TestScreenSettings is L03's SET SCREEN and the other settings given
// with EXT, each redrawing the window: 132 columns by DECCOLM, 40 cut at
// 40 on 80 columns, 100 cut at 100 on 132, 80 again; NOTRUNCATE's
// wrapped rows; SET TEXT END; EIGHTBIT; NOSCROLL's region; and QUIT after
// CHANGE at 132 setting 80 columns again.
func TestScreenSettings(t *testing.T) {
	t.Parallel()

	term := newKeyTerm(80, 24)

	columns := func(what string, want int) func() {
		return func() {
			if c, _ := term.vt.Size(); c != want {
				t.Errorf("%s: %d columns, want %d", what, c, want)
			}
		}
	}

	region := func(what string, want int) func() {
		return func() {
			if _, bottom := term.vt.Margins(); bottom != want {
				t.Errorf("%s: region to %d, want %d", what, bottom, want)
			}
		}
	}

	term.items = []any{
		"SET NOKEYPAD\r", "CHANGE\r",
		"EXT SET SCREEN 132\r",
		columns("SET SCREEN 132", 132),
		expect(t, term, "SET SCREEN 132", 1, 1, map[int]string{5: ruler[:100], 6: ruler[:131] + "◆"}),
		"5L EL\r",
		expect(t, term, "5L EL", 6, 132, nil),
		"EXT SET SCREEN 40\r", "BR\r",
		columns("SET SCREEN 40", 80),
		expect(t, term, "SET SCREEN 40", 1, 1, map[int]string{2: ruler[:39] + "◆"}),
		"EXT SET SCREEN 100\r", "BR\r",
		columns("SET SCREEN 100", 132),
		expect(t, term, "SET SCREEN 100", 1, 1, map[int]string{5: ruler[:100], 6: ruler[:99] + "◆"}),
		"EXT SET SCREEN 80\r", "BR\r",
		columns("SET SCREEN 80", 80),
		expect(t, term, "SET SCREEN 80", 1, 1, map[int]string{4: ruler[:79] + "◆"}),
		"EXT SET NOTRUNCATE\r",
		expect(t, term, "NOTRUNCATE", 1, 1, map[int]string{4: ruler[:80], 5: "◆ 1"}),
		"EXT SET TRUNCATE\r", "EXT SET TEXT END \"The end\"\r", "ER\r",
		expect(t, term, "SET TEXT END", 14, 1, map[int]string{13: "Last short line", 14: "The end"}),
		"BR\r", "EXT SET TERMINAL EIGHTBIT\r",
		expect(t, term, "EIGHTBIT", 1, 1, map[int]string{8: "Esc<ESC>ff<FF>e8üdel<DEL>end"}),
		"EXT SET TERMINAL NOSCROLL\r",
		region("NOSCROLL", 24),
		"EXT SET TERMINAL SCROLL\r",
		region("SCROLL", 22),
		"EXT SET SCREEN 132\r", "QUIT\r",
	}

	screenRun(t, longFile, term)

	if out := term.out.String(); !strings.HasSuffix(out, "\x1b[;r\x1b[24H\r\n\x1b[H\x1b[?3l\r\x1b>") {
		t.Errorf("QUIT at 132 didn't set 80 columns: %q", out[max(0, len(out)-80):])
	}
}

// TestScreenResized: a terminal whose page changes under EDT. The window
// is at most the page less two, SET CURSOR pulled in to it, and the
// command and message rows the page's last two (govax's choice; VMS's
// EDT reads the page once).
func TestScreenResized(t *testing.T) {
	t.Parallel()

	term := newKeyTerm(80, 24)

	resize := func(cols, rows int) func() {
		return func() {
			term.width, term.height = cols, rows
			term.vt.Resize(cols, rows)
		}
	}

	term.items = []any{
		"SET NOKEYPAD\r", "CHANGE\r", "30L\r",
		expect(t, term, "30L", 15, 1, map[int]string{1: "Line 17 of NUM.TXT, a numbered line"}),
		resize(80, 12),
		"L\r",
		expect(t, term, "12 rows", 10, 1, map[int]string{1: "Line 23 of NUM.TXT, a numbered line", 11: ""}),
		"XYZ\r",
		expect(t, term, "12 rows' message", 10, 1, map[int]string{11: "XYZ", 12: "Invalid subcommand"}),
		func() {
			if _, bottom := term.vt.Margins(); bottom != 10 {
				t.Errorf("12 rows: region to %d, want 10", bottom)
			}
		},
		resize(100, 30),
		"L\r",
		expect(t, term, "30 rows", 11, 1, map[int]string{1: "Line 23 of NUM.TXT, a numbered line", 22: "Line 44 of NUM.TXT, a numbered line", 23: ""}),
		"XYZ\r",
		expect(t, term, "30 rows' message", 11, 1, map[int]string{29: "XYZ", 30: "Invalid subcommand"}),
		func() {
			if _, bottom := term.vt.Margins(); bottom != 22 {
				t.Errorf("30 rows: region to %d, want 22", bottom)
			}
		},
		"QUIT\r",
	}

	screenRun(t, numLines(), term)
}

// TestScreenCtrlC is C05 (Decision 14), the window from line 17, the
// cursor on row 15: a Ctrl/C in a typed line stops it being run, EDT
// redrawing over the driver's Cancel, ringing, and clearing its message
// at once; at an empty line the next key is thrown away and "CTRL/C
// ignored" stays until the next; in the insert state keys go on into the
// text, and Ctrl/Z ends it with "CTRL/C ignored".
func TestScreenCtrlC(t *testing.T) {
	t.Parallel()

	term := newKeyTerm(80, 24)

	bells := func(want int) func() {
		return func() {
			if got := term.vt.Bells(); got != want {
				t.Errorf("%d bells, want %d", got, want)
			}
		}
	}

	term.items = []any{
		"SET NOKEYPAD\r", "CHANGE\r", "30L 5C\r",
		expect(t, term, "30L 5C", 15, 6, map[int]string{15: "Line 31 of NUM.TXT, a numbered line"}),
		"4C", ctrlC, "L",
		expect(t, term, "a key after the Ctrl/C", 23, 4, map[int]string{23: "4CL"}),
		"\r",
		expect(t, term, "aborted", 15, 6, map[int]string{
			15: "Line 31 of NUM.TXT, a numbered line", 16: "Line 32 of NUM.TXT, a numbered line", 23: "", 24: "",
		}),
		noReverse(t, term, "aborted"),
		bells(1),
		"3L\r",
		expect(t, term, "3L", 15, 1, map[int]string{15: "Line 34 of NUM.TXT, a numbered line"}),
		ctrlC, "L",
		expect(t, term, "ignored", 15, 1, map[int]string{
			15: "Line 34 of NUM.TXT, a numbered line", 16: "Line 35", 24: "CTRL/C ignored",
		}, "row 24, columns 1-14"),
		bells(2),
		"\r",
		expect(t, term, "an empty line after it", 15, 1, map[int]string{15: "Line 34 of NUM.TXT, a numbered line", 24: ""}),
		"I\r", "abc", ctrlC, "def",
		expect(t, term, "inserting after it", 15, 7, map[int]string{15: "abcdefLine 34 of NUM.TXT, a numbered line", 23: "I"}),
		keyCtrlZ,
		expect(t, term, "Ctrl/Z", 15, 7, map[int]string{
			14: "Line 33 of NUM.TXT, a numbered line", 15: "abcdefLine 34 of NUM.TXT, a numbered line",
			16: "Line 35", 23: "", 24: "CTRL/C ignored",
		}, "row 24, columns 1-14"),
		bells(3),
		"L\r",
		expect(t, term, "L", 15, 1, map[int]string{14: "abcdefLine 34 of NUM.TXT, a numbered line", 15: "Line 35", 24: ""}),
		"EXT SET QUIET\r", ctrlC, "L",
		bells(3),
		"QUIT\r",
	}

	screenRun(t, numLines(), term)
}

// TestScreenCtrlY is E01's Ctrl/Y and CONTINUE: EDT draws nothing again,
// so DCL's lines stay on the screen until REF.
func TestScreenCtrlY(t *testing.T) {
	t.Parallel()

	term := newKeyTerm(80, 24)
	term.items = []any{
		"SET NOKEYPAD\r", "CHANGE\r", "2L\r",
		func() { _, _ = term.vt.Write([]byte("\x1b7\x1b[7m Interrupt \x1b[m\x1b8\r\n\r\n$ CONTINUE\r\n")) },
		ctrlY, "L\r",
		expect(t, term, "after CONTINUE", 4, 1, map[int]string{3: " Interrupt e three is the longest", 5: "$ CONTINUE"}),
		"REF\r",
		expect(t, term, "REF", 4, 1, map[int]string{3: "Charlie line three is the longest", 5: ""}),
		"QUIT\r",
	}

	screenRun(t, shortLines, term)
}
