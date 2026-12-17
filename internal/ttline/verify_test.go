package ttline

import (
	"bytes"
	"strings"
	"testing"
)

// dateField is a left-justified date field, DD-MMM-YY, the manual's
// example's form: digits, a marker, letters, a marker, digits; the fill
// a space, shown as *.
func dateField(f func(*Verify)) Params {
	n, a := byte(CVNumeric), byte(CVUpper|CVLower)
	v := &Verify{Picture: []byte{n, n, 0, a, a, a, 0, n, n}, Fill: ' ', Clear: '*'}

	if f != nil {
		f(v)
	}

	return Params{Prompt: []byte("D: "), Width: 80, Wrap: true, Initial: "  -   -  ", Upcase: true, Verify: v}
}

// verifyRun starts a read with p, types keys, and returns the whole echo
// and whether the read ended.
func verifyRun(p Params, keys string) (*Editor, string, bool) {
	e, echo := New(p)
	out := append([]byte{}, echo...)

	done := false

	for i := range len(keys) {
		if done {
			break
		}

		var o []byte
		o, done = e.Key(keys[i])
		out = append(out, o...)
	}

	return e, string(out), done
}

// TestVerify_leftJustified: characters are checked, stored, and echoed,
// the cursor going over markers; one that fails ends the read unechoed,
// its terminator, the cursor's index where it was typed.
func TestVerify_leftJustified(t *testing.T) {
	t.Parallel()

	e, echo, done := verifyRun(dateField(nil), "12jan9x")
	if !done {
		t.Fatal("x didn't end the read")
	}

	if echo != "D: 12-JAN-9" {
		t.Errorf("echo %q, want the prompt and 12-JAN-9", echo)
	}

	r := e.Result()
	if string(r.Line) != "12-JAN-9 " || string(r.Terminator) != "x" || r.Cursor != 8 || !r.Verify || r.FieldFull {
		t.Errorf("result %+v, want the field, x at 8", r)
	}

	// Return is no data either.
	e, _, _ = verifyRun(dateField(nil), "1\r")
	if r := e.Result(); string(r.Terminator) != "\r" || r.Cursor != 1 {
		t.Errorf("Return: %+v, want Return at 1", r)
	}

	// A digit where a letter goes ends it too.
	e, _, _ = verifyRun(dateField(nil), "123")
	if r := e.Result(); string(r.Terminator) != "3" || r.Cursor != 3 {
		t.Errorf("3 at a letter: %+v, want 3 at 3", r)
	}
}

// TestVerify_full: a full field ends at the next character, its index
// past the field; with AUTO_TAB it ends as it fills, with no terminator.
func TestVerify_full(t *testing.T) {
	t.Parallel()

	e, _, _ := verifyRun(dateField(nil), "12JAN99!")
	if r := e.Result(); string(r.Terminator) != "!" || r.Cursor != 9 || string(r.Line) != "12-JAN-99" {
		t.Errorf("one more: %+v, want ! past the field", r)
	}

	e, _, done := verifyRun(dateField(func(v *Verify) { v.AutoTab = true }), "12JAN99")
	if r := e.Result(); !done || r.Terminator != nil || !r.FieldFull || r.Reason != Full || r.Cursor != 9 {
		t.Errorf("AUTO_TAB: done %v, %+v; want it full", done, r)
	}
}

// TestVerify_shown: the field up to EchoFrom is shown after the prompt,
// the fill as the clear character, and the markers after it, the cursor
// left at the next data position; from the field's end the first
// character typed is its terminator (testdata/get190b's V05). NOCLEAR
// shows a fill after any other character as itself (V14).
func TestVerify_shown(t *testing.T) {
	t.Parallel()

	p := dateField(nil)
	p.EchoFrom = 9

	e, echo, done := verifyRun(p, "1")
	if echo != "D: **-***-**" {
		t.Errorf("echo %q, want the field, the cursor after it", echo)
	}

	if r := e.Result(); !done || string(r.Terminator) != "1" || r.Cursor != 9 || r.FieldFull {
		t.Errorf("from the end: done %v, %+v; want 1 the terminator at 9", done, r)
	}

	p.EchoFrom = 2
	if _, echo := New(p); string(echo) != "D: **-" {
		t.Errorf("from 2: %q, want the marker after it shown", echo)
	}

	p = dateField(func(v *Verify) { v.NoClear = true })
	p.EchoFrom = 9

	if _, echo := New(p); string(echo) != "D: **-   -  " {
		t.Errorf("NOCLEAR: %q, want the fills after the marker as themselves", echo)
	}

	p = dateField(nil)

	p.Initial = "--12"
	p.Verify = &Verify{Picture: []byte{0, 0, CVNumeric, CVNumeric}, Fill: ' ', Clear: '_'}
	p.EchoFrom = 0

	if _, echo := New(p); string(echo) != "D: --" {
		t.Errorf("leading markers: %q, want them shown", echo)
	}
}

// TestVerify_delete: DELETE takes back the last character, the fill
// shown again; at the field's start it does nothing, or with TERM_DEL
// ends the read.
func TestVerify_delete(t *testing.T) {
	t.Parallel()

	e, echo, _ := verifyRun(dateField(nil), "12\x7f")
	if want := "D: 12-\b\b*\b"; echo != want {
		t.Errorf("echo %q, want %q", echo, want)
	}

	if e.Line() != "1 -   -  " || e.Cursor() != 1 {
		t.Errorf("field %q cursor %d, want 1 and the cursor at 1", e.Line(), e.Cursor())
	}

	if _, _, done := verifyRun(dateField(nil), "\x7f"); done {
		t.Error("DELETE at the start ended the read")
	}

	e, _, done := verifyRun(dateField(func(v *Verify) { v.TermDel = true }), "\x7f")
	if r := e.Result(); !done || !bytes.Equal(r.Terminator, []byte{keyDEL}) || r.Cursor != 0 {
		t.Errorf("TERM_DEL: done %v, %+v; want DELETE at 0", done, r)
	}
}

// TestVerify_arrows: with ARROWS Left and Right move among the data
// positions; past an end, TERM_ARROW ends the read; without ARROWS an
// arrow ends it.
func TestVerify_arrows(t *testing.T) {
	t.Parallel()

	arrows := func(v *Verify) { v.Arrows = true }
	escape := func(f func(*Verify)) Params {
		p := dateField(f)
		p.Escape = true

		return p
	}

	e, _, _ := verifyRun(escape(arrows), "12\x1b[D\x1b[D5")
	if e.Line() != "52-   -  " || e.Cursor() != 1 {
		t.Errorf("field %q cursor %d, want 52 and the cursor at 1", e.Line(), e.Cursor())
	}

	if _, _, done := verifyRun(escape(arrows), "\x1b[D"); done {
		t.Error("Left at the start ended a read without TERM_ARROW")
	}

	e, _, done := verifyRun(escape(func(v *Verify) { v.Arrows, v.TermArrow = true, true }), "\x1b[D")
	if r := e.Result(); !done || string(r.Terminator) != "\x1b[D" {
		t.Errorf("TERM_ARROW: done %v, %+v; want Left the terminator", done, r)
	}

	e, _, done = verifyRun(escape(nil), "\x1b[D")
	if r := e.Result(); !done || string(r.Terminator) != "\x1b[D" {
		t.Errorf("no ARROWS: done %v, %+v; want Left the terminator", done, r)
	}

	// Right goes past the last position to the field's end; there the
	// next character is the terminator, FIELD_FULL clear (get190b's V36).
	e, echo, done := verifyRun(escape(func(v *Verify) { v.Arrows, v.TermArrow = true, true }), "12jan9\x1b[CX")
	if r := e.Result(); !done || string(r.Terminator) != "X" || r.Cursor != 9 || r.FieldFull {
		t.Errorf("Right at the end: done %v, %+v; want X at 9, FIELD_FULL clear", done, r)
	}

	if !strings.HasSuffix(echo, "9*") {
		t.Errorf("Right at the end: echo %q, want it over the last position", echo)
	}

	// Without escape sequences, ESC is a character no class takes: it
	// ends the read alone (testdata/get190b's V07).
	e, _, done = verifyRun(dateField(arrows), "12\x1b[D")
	if r := e.Result(); !done || string(r.Terminator) != "\x1b" || r.Cursor != 3 {
		t.Errorf("no ESCAPE: done %v, %+v; want ESC the terminator at 3", done, r)
	}
}

// TestVerify_toggle: TOGGLE's Ctrl/A switches a left-justified field to
// insert, which shifts the rest of the field right; the result says the
// read ended the other way.
func TestVerify_toggle(t *testing.T) {
	t.Parallel()

	p := Params{Prompt: []byte("> "), Width: 80, Initial: "    ", Escape: true,
		Verify: &Verify{Picture: []byte{CVPrintable, CVPrintable, CVPrintable, CVPrintable}, Fill: ' ', Clear: '.',
			Toggle: true, Arrows: true}}

	e, echo, _ := verifyRun(p, "ab\x1b[D\x01X\r")
	// The cursor stays on the X inserted (testdata/get190b's V28).
	if r := e.Result(); string(r.Line) != "aXb " || !r.OtherWay || r.Cursor != 1 {
		t.Errorf("result %+v, want aXb, insert mode, the cursor at 1", r)
	}

	if want := "> ab\bXb.\b\b\b"; echo != want {
		t.Errorf("echo %q, want %q", echo, want)
	}
}

// TestVerify_rightJustified: characters come in at the right, the field
// shifting left, the prompt and field written again each time; it is
// full when the first position is no longer the fill.
func TestVerify_rightJustified(t *testing.T) {
	t.Parallel()

	n := byte(CVNumeric)
	p := Params{Prompt: []byte("\x1b[5;10H"), Width: 80, Initial: "   ", EchoFrom: 3,
		Verify: &Verify{Picture: []byte{n, n, n}, Fill: ' ', Clear: '_', RightJustify: true}}

	e, echo, _ := verifyRun(p, "12\x7f3")
	want := "\x1b[5;10H___" + "\x1b[5;10H__1" + "\x1b[5;10H_12" + "\x1b[5;10H__1" + "\x1b[5;10H_13"

	if echo != want {
		t.Errorf("echo %q, want %q", echo, want)
	}

	if e.Line() != " 13" {
		t.Errorf("field %q, want \" 13\"", e.Line())
	}

	// The index is the last position's (get190b's V11, V34, V38, V41),
	// past it when a character typed into the full field ended the read
	// (V12).
	for keys, want := range map[string]int{"12\x7f3\r": 2, "1\r": 2, "\r": 2, "123\r": 2} {
		e, _, _ := verifyRun(p, keys)
		if r := e.Result(); r.Cursor != want {
			t.Errorf("%q: the index %d, want %d", keys, r.Cursor, want)
		}
	}

	e, _, done := verifyRun(p, "1234")
	if r := e.Result(); !done || string(r.Terminator) != "4" || r.Cursor != 3 || string(r.Line) != "123" {
		t.Errorf("full: done %v, %+v; want 4 the terminator, the index 3", done, r)
	}
}

// TestVerify_anyTakesTab: an ANY position takes Tab, a PRINTABLE one
// doesn't (testdata/get190b's V21, V20).
func TestVerify_anyTakesTab(t *testing.T) {
	t.Parallel()

	field := func(mask byte) Params {
		return Params{Prompt: []byte("> "), Width: 80, Initial: "  ",
			Verify: &Verify{Picture: []byte{mask, mask}, Fill: ' ', Clear: ' '}}
	}

	e, _, _ := verifyRun(field(CVAny), "~\tX")
	if r := e.Result(); string(r.Line) != "~\t" || string(r.Terminator) != "X" || r.Cursor != 2 {
		t.Errorf("ANY: %+v, want ~ and Tab, X the terminator at 2", r)
	}

	e, _, _ = verifyRun(field(CVPrintable), "\t")
	if r := e.Result(); string(r.Terminator) != "\t" || r.Cursor != 0 {
		t.Errorf("PRINTABLE: %+v, want Tab the terminator at 0", r)
	}
}

// TestVerify_returnAtAny: Return at an ANY position sends the cursor back
// to the field's start, echoed as CR LF; in a full field it ends the read
// (VMS 7.1: testdata/get190b's V43, V46 to V48).
func TestVerify_returnAtAny(t *testing.T) {
	t.Parallel()

	any := Params{Prompt: []byte("> "), Width: 80, Initial: "  ",
		Verify: &Verify{Picture: []byte{CVAny, CVAny}, Fill: ' ', Clear: ' '}}

	cases := []struct {
		keys, line, term, echo string
	}{
		{keys: "\rabc", line: "ab", term: "c", echo: "\r\nab"},
		{keys: "ab\r", line: "ab", term: "\r", echo: "ab"},
		{keys: "a\rbcX", line: "bc", term: "X", echo: "a\r\nbc"},
	}

	for _, c := range cases {
		e, echo, done := verifyRun(any, c.keys)
		if r := e.Result(); !done || string(r.Line) != c.line || string(r.Terminator) != c.term || r.Cursor != 2 {
			t.Errorf("%q: done %v, %+v; want %q, %q the terminator at 2", c.keys, done, r, c.line, c.term)
		}

		if !strings.HasSuffix(echo, c.echo) {
			t.Errorf("%q: echo %q, want it to end %q", c.keys, echo, c.echo)
		}
	}

	if _, _, done := verifyRun(any, "\rX\rX\r"); done {
		t.Error("Return, X, Return, X, Return ended the read (V43: it went on)")
	}
}
