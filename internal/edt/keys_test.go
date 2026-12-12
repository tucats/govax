package edt

import (
	"strings"
	"testing"
)

// TestKeyTable is testdata/edt170's K01 and K02: SHOW KEY for the
// presets (FIND's NULs shown as ^@, the keys with none), DEFINE KEY for
// every key the manual says can't be defined, CONTROL [, GOLD with a
// small letter, GOLD ! with and without quotes, and key 22. The whole
// of K01 and K02 is held to VMS by multitest's TestEDT170Oracle.
func TestKeyTable(t *testing.T) {
	t.Parallel()

	runTranscriptFiles(t, listFiles(), shownList(1), []step{
		typed("SHOW KEY 8", said("(16L).")),
		typed("SHOW KEY 11", said(`"".`)),
		typed("SHOW KEY 20", said("GOLD")),
		typed("SHOW KEY GOLD 11", said("^@?'Search for: '^@.")),
		typed("SHOW KEY GOLD 16", said("RESET")),
		typed("SHOW KEY GOLD 21", said(`(CUTSR=DELETE PASTEKS"").`)),
		typed("SHOW KEY GOLD 12", said(msgNoDefinition)),
		typed("SHOW KEY CONTROL M", said("^M.")),
		typed("SHOW KEY CONTROL C", said(msgNoDefinition)),
		typed("SHOW KEY GOLD a", said("TC.")),
		typed("SHOW KEY GOLD CONTROL A", said(msgNoDefinition)),
		typed("SHOW KEY FUNCTION 1", said("^@?'Search for: '^@.")),
		typed("SHOW KEY 22", caret(11, errNotDefinable)),
		typed(`DEFINE KEY CONTROL C AS "W."`, ""),
		typed("SHOW KEY CONTROL C", said("W.")),
		typed(`DEFINE KEY CONTROL Y AS "W."`, ""),
		typed("SHOW KEY CONTROL Y", said("W.")),
		typed(`DEFINE KEY CONTROL [ AS "W."`, ""),
		typed("SHOW KEY CONTROL [", said("W.")),
		typed(`DEFINE KEY GOLD a AS "W."`, ""),
		typed("SHOW KEY GOLD A", said("W.")),
		typed(`DEFINE KEY GOLD ! AS "W."`, caret(16, errNotDefinable)),
		typed("SHOW KEY GOLD !", caret(14, errNotDefinable)),
		typed(`DEFINE KEY GOLD "!" AS "2W."`, ""),
		typed(`SHOW KEY GOLD "!"`, said("2W.")),
		typed(`DEFINE KEY CONTROL E AS ""`, ""),
		typed("SHOW KEY CONTROL E", said("")),
		typed(`DEFINE KEY CONTROL N AS "SEL RESET"`, ""),
		typed("SHOW KEY CONTROL N", said("SEL RESET")),
	})
}

// TestSectScales is Phase 169's Decision 12: SECT's count is 16 lines at
// a page of 24, scaled with the terminal's page, not SET LINES.
func TestSectScales(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		rows int
		want string
	}{
		{24, "(16L)."}, {30, "(20L)."}, {50, "(34L)."},
	} {
		s := &session{term: &sizedTerminal{rows: tt.rows}}
		if got, _ := s.keyDefinition(sectKey); got != tt.want {
			t.Errorf("at %d rows: %q, want %q", tt.rows, got, tt.want)
		}
	}
}

// sizedTerminal is a terminal of 80 columns and rows rows, for what reads
// only its size.
type sizedTerminal struct {
	transcript
	rows int
}

func (st *sizedTerminal) Size() (int, int) { return 80, st.rows }

// TestFindQuote is FIND's preset run with its prompt answered: the NULs
// quote the answer as a string (Decision 2), and an empty answer is the
// search string again.
func TestFindQuote(t *testing.T) {
	t.Parallel()

	s := probeSession("LIST.TXT;1")
	s.nkEnter()

	for _, step := range []struct{ cmds, want string }{
		{"\x00line\x00", "Alpha [l]ine one"},
		{"\x00\x00", "Charlie [l]ine three is the longest"},
		{"\x00Delta\x00ADV", "[D]elta"},
	} {
		if err := s.nkLine(step.cmds); err != nil {
			t.Fatalf("%q: %s", step.cmds, err.msg)
		}

		w, p := s.cursor()
		if got := s.cursorText(w, p); got != step.want {
			t.Errorf("%q: %q, want %q", strings.ReplaceAll(step.cmds, "\x00", "^@"), got, step.want)
		}
	}
}

// TestCircumflexM is ^M as a line break (testdata/edt170's I01: Ctrl/M,
// ^M., split the line), and OPEN LINE's (^M-C): the line split, the
// cursor on the new terminator.
func TestCircumflexM(t *testing.T) {
	t.Parallel()

	s := probeSession("LIST.TXT;1")
	s.nkEnter()

	for _, step := range []struct{ cmds, want, lines string }{
		{"5C^M", "[ ]line one", "Alpha| line one|Bravo"},
		{"(^M-C)", "[<CR>]", "Alpha|| line one|Bravo"},
		{"L 2^M", "[ ]line one", "Alpha|||| line one|Bravo"},
	} {
		if err := s.nkLine(step.cmds); err != nil {
			t.Fatalf("%q: %s", step.cmds, err.msg)
		}

		w, p := s.cursor()
		if got := s.cursorText(w, p); got != step.want {
			t.Errorf("%q: %q, want %q", step.cmds, got, step.want)
		}

		var texts []string

		for i := range strings.Count(step.lines, "|") + 1 {
			l, _ := w.b.Line(i)
			texts = append(texts, l.Text)
		}

		if got := strings.Join(texts, "|"); got != step.lines {
			t.Errorf("%q: lines %q, want %q", step.cmds, got, step.lines)
		}
	}
}

// TestDecodeKey is the VT100's bytes for each key as EDT's key: the
// keypad in application mode, the arrows in either cursor key mode, the
// control keys (BACKSPACE, TAB, LINEFEED, RETURN linked to CONTROL H, I,
// J, M), DELETE, a character, and GOLD's forms.
func TestDecodeKey(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		text, name, gold string
		keypad           bool
	}{
		{"\x1bOP", "20", "GOLD 20", true},
		{"\x1bOQ", "10", "GOLD 10", true},
		{"\x1bOR", "11", "GOLD 11", true},
		{"\x1bOS", "17", "GOLD 17", true},
		{"\x1bOp", "0", "GOLD 0", true},
		{"\x1bOw", "7", "GOLD 7", true},
		{"\x1bOy", "9", "GOLD 9", true},
		{"\x1bOm", "18", "GOLD 18", true},
		{"\x1bOl", "19", "GOLD 19", true},
		{"\x1bOn", "16", "GOLD 16", true},
		{"\x1bOM", "21", "GOLD 21", true},
		{"\x1b[A", "12", "GOLD 12", true},
		{"\x1bOB", "13", "GOLD 13", true},
		{"\x1b[C", "14", "GOLD 14", true},
		{"\x1bOD", "15", "GOLD 15", true},
		{"\x1b[p", "", "", true},
		{"\x1b[2~", "", "", true},
		{"\x01", "CONTROL A", "GOLD CONTROL A", false},
		{"\b", "CONTROL H", "GOLD CONTROL H", false},
		{"\t", "CONTROL I", "GOLD CONTROL I", false},
		{"\n", "CONTROL J", "GOLD CONTROL J", false},
		{"\r", "CONTROL M", "GOLD CONTROL M", false},
		{"\x1b", "CONTROL [", "GOLD CONTROL [", false},
		{"\x7f", "DELETE", "GOLD DELETE", false},
		{"a", "", "GOLD A", false},
		{"*", "", "GOLD *", false},
	} {
		k := decodeKey(tt.text)
		if k.name != tt.name || goldName(k) != tt.gold || k.keypad != tt.keypad {
			t.Errorf("%q: %+v (%q), want %q, %q, %v", tt.text, k, goldName(k), tt.name, tt.gold, tt.keypad)
		}
	}
}
