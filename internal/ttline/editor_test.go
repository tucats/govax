package ttline

import (
	"bytes"
	"testing"
)

// edited is a read with line editing on, a "$ " prompt, on an 80-column
// terminal that wraps: DCL's prompt on a VT100.
func edited() Params {
	return Params{Prompt: []byte("$ "), Editing: true, Width: 80, Wrap: true}
}

// with is edited() changed by f.
func with(f func(*Params)) Params {
	p := edited()
	f(&p)

	return p
}

// plain is a read with line editing off, no prompt: a program's $QIO.
func plain() Params { return Params{Width: 80, Wrap: true} }

// keyCase is one test: a line started with p, the setup keys typed (their
// echo not checked), then keys, whose echo is echo; after them the line
// is line with the cursor at cursor. A case whose line ends has result.
type keyCase struct {
	name   string
	p      Params
	setup  string
	keys   string
	line   string
	cursor int
	echo   string
	result *Result
}

// ended is the result of a line ended by terminator.
func ended(line, terminator string) *Result {
	return &Result{Line: []byte(line), Terminator: []byte(terminator), Reason: Terminated}
}

func runCase(t *testing.T, c keyCase) {
	t.Helper()

	e, _ := New(c.p)

	for i := range len(c.setup) {
		if _, done := e.Key(c.setup[i]); done {
			t.Fatalf("the setup keys ended the line at %d", i)
		}
	}

	var echo []byte

	done := false

	for i := range len(c.keys) {
		if done {
			t.Fatalf("the line ended before key %d", i)
		}

		out, d := e.Key(c.keys[i])
		echo = append(echo, out...)
		done = d
	}

	if got := string(echo); got != c.echo {
		t.Errorf("echo %q, want %q", got, c.echo)
	}

	if c.result == nil {
		if done {
			t.Fatalf("the line ended: %+v", e.Result())
		}

		if e.Line() != c.line || e.Cursor() != c.cursor {
			t.Errorf("line %q cursor %d, want %q cursor %d", e.Line(), e.Cursor(), c.line, c.cursor)
		}

		return
	}

	if !done {
		t.Fatalf("the line didn't end: %q cursor %d", e.Line(), e.Cursor())
	}

	r := e.Result()
	if !bytes.Equal(r.Line, c.result.Line) || !bytes.Equal(r.Terminator, c.result.Terminator) || r.Reason != c.result.Reason {
		t.Errorf("result %q %q %d, want %q %q %d", r.Line, r.Terminator, r.Reason,
			c.result.Line, c.result.Terminator, c.result.Reason)
	}
}

// The keys with line editing on, in overstrike mode (the default) and
// insert mode, at the end and in the middle of a line.
func TestEditingKeys(t *testing.T) {
	t.Parallel()

	insert := with(func(p *Params) { p.Insert = true })

	cases := []keyCase{
		{name: "typing", p: edited(), keys: "abc", line: "abc", cursor: 3, echo: "abc"},
		{name: "DEL at the end", p: edited(), setup: "abc", keys: "\x7f", line: "ab", cursor: 2, echo: "\b \b"},
		{name: "DEL in the middle", p: edited(), setup: "abc\x04", keys: "\x7f", line: "ac", cursor: 1,
			echo: "\b \bc\x1b[K\b"},
		{name: "DEL at the start", p: edited(), setup: "abc\x08", keys: "\x7f", line: "abc", cursor: 0},
		{name: "Ctrl/D", p: edited(), setup: "abc", keys: "\x04", line: "abc", cursor: 2, echo: "\b"},
		{name: "Ctrl/D at the start", p: edited(), setup: "abc\x08", keys: "\x04", line: "abc", cursor: 0},
		{name: "Left", p: edited(), setup: "abc", keys: "\x1b[D", line: "abc", cursor: 2, echo: "\b"},
		{name: "Left, SS3", p: edited(), setup: "abc", keys: "\x1bOD", line: "abc", cursor: 2, echo: "\b"},
		{name: "Ctrl/F", p: edited(), setup: "abc\x08", keys: "\x06", line: "abc", cursor: 1, echo: "a"},
		{name: "Right", p: edited(), setup: "abc\x08", keys: "\x1b[C", line: "abc", cursor: 1, echo: "a"},
		{name: "Ctrl/F at the end", p: edited(), setup: "abc", keys: "\x06", line: "abc", cursor: 3},
		{name: "Ctrl/H", p: edited(), setup: "abc", keys: "\x08", line: "abc", cursor: 0, echo: "\r$ "},
		{name: "F12", p: edited(), setup: "abc", keys: "\x1b[24~", line: "abc", cursor: 0, echo: "\r$ "},
		{name: "Ctrl/E", p: edited(), setup: "abc\x08", keys: "\x05", line: "abc", cursor: 3, echo: "abc"},
		{name: "overstrike in the middle", p: edited(), setup: "abc\x04\x04", keys: "X", line: "aXc", cursor: 2,
			echo: "X"},
		{name: "overstrike at the end", p: edited(), setup: "abc", keys: "X", line: "abcX", cursor: 4, echo: "X"},
		{name: "insert in the middle", p: insert, setup: "abc\x04\x04", keys: "X", line: "aXbc", cursor: 2,
			echo: "Xbc\x1b[K\b\b"},
		{name: "Ctrl/A to insert", p: edited(), setup: "abc\x04\x04", keys: "\x01X", line: "aXbc", cursor: 2,
			echo: "Xbc\x1b[K\b\b"},
		{name: "F14 to insert", p: edited(), setup: "abc\x04\x04", keys: "\x1b[26~X", line: "aXbc", cursor: 2,
			echo: "Xbc\x1b[K\b\b"},
		{name: "insert far from the end", p: insert, setup: "abcdefghijk\x08", keys: "X", line: "Xabcdefghijk",
			cursor: 1, echo: "Xabcdefghijk\x1b[K\x1b[011D"},
		{name: "a tab inserted, as spaces", p: with(func(p *Params) { p.Insert = true; p.MechTab = true }),
			setup: "abc\x04", keys: "\t", line: "ab\tc", cursor: 3, echo: "    c\x1b[K\b"},
		{name: "Ctrl/A to overstrike", p: insert, setup: "abc\x04\x04", keys: "\x01X", line: "aXc", cursor: 2,
			echo: "X"},
		{name: "Ctrl/U at the end", p: edited(), setup: "abc", keys: "\x15", line: "", cursor: 0,
			echo: "\r\x1b[K$ \x1b[K"},
		{name: "Ctrl/U in the middle", p: edited(), setup: "abcd\x04\x04", keys: "\x15", line: "cd", cursor: 0,
			echo: "\r\x1b[K$ cd\x1b[K\b\b"},
		{name: "Ctrl/X", p: edited(), setup: "abcd\x04\x04", keys: "\x18", line: "cd", cursor: 0,
			echo: "\r\x1b[K$ cd\x1b[K\b\b"},
		{name: "Ctrl/J", p: edited(), setup: "show time", keys: "\n", line: "show ", cursor: 5,
			echo: "\b\b\b\b\x1b[K"},
		{name: "Ctrl/J after a space", p: edited(), setup: "show ", keys: "\n", line: "", cursor: 0,
			echo: "\b\b\b\b\b\x1b[K"},
		{name: "F13", p: edited(), setup: "a.b", keys: "\x1b[25~", line: "a.", cursor: 2, echo: "\b\x1b[K"},
		{name: "Ctrl/J in the middle", p: edited(), setup: "ab cd\x04\x04", keys: "\n", line: "cd", cursor: 0,
			echo: "\b\b\bcd\x1b[K\b\b"},
		{name: "Ctrl/R", p: edited(), setup: "ab\x04", keys: "\x12", line: "ab", cursor: 1,
			echo: "\r\x1b[K$ ab\x1b[K\b"},
		{name: "a control key does nothing", p: edited(), setup: "ab", keys: "\x0b\x0c\x17\x14", line: "ab",
			cursor: 2},
		{name: "tab", p: edited(), keys: "\t", line: "\t", cursor: 1, echo: "      "},
		{name: "tab, MECHTAB", p: with(func(p *Params) { p.MechTab = true }), keys: "\t", line: "\t", cursor: 1,
			echo: "\t"},
		{name: "insert before a tab is refused", p: insert, setup: "a\tb\x04\x04", keys: "X", line: "a\tb",
			cursor: 1, echo: "\a"},
		{name: "uppercase", p: with(func(p *Params) { p.Upcase = true }), keys: "aB1", line: "AB1", cursor: 3,
			echo: "AB1"},
		{name: "UTF-8", p: edited(), keys: "é", line: "é", cursor: 2, echo: "é"},
		{name: "UTF-8 left", p: edited(), setup: "aé", keys: "\x04", line: "aé", cursor: 1, echo: "\b"},
		{name: "UTF-8 DEL", p: edited(), setup: "aé", keys: "\x7f", line: "a", cursor: 1, echo: "\b \b"},
		{name: "an 8-bit character", p: edited(), keys: "\xe9a", line: "\xe9a", cursor: 2, echo: "\xe9a"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			runCase(t, c)
		})
	}
}

// What ends a line with line editing on.
func TestEditingTerminators(t *testing.T) {
	t.Parallel()

	ctrlK := DefaultSet()
	ctrlK.Add(0x0b)

	cases := []keyCase{
		{name: "Return", p: edited(), setup: "ab", keys: "\r", echo: "\r\n", result: ended("ab", "\r")},
		{name: "Return in the middle", p: edited(), setup: "ab\x04", keys: "\r", echo: "\r\n",
			result: ended("ab", "\r")},
		{name: "Ctrl/Z", p: edited(), keys: "\x1a", echo: "*Exit*\r\n", result: ended("", "\x1a")},
		{name: "Ctrl/Z after text", p: edited(), setup: "ab", keys: "\x1a", echo: "*Exit*\r\n",
			result: ended("ab", "\x1a")},
		{name: "F10", p: edited(), keys: "\x1b[21~", echo: "*Exit*\r\n", result: ended("", "\x1a")},
		{name: "Ctrl/Z, ANSI", p: with(func(p *Params) { p.ANSI = true }), keys: "\x1a",
			echo: "\x1b7\x1b[7m Exit \x1b[m\x1b8\r\n", result: ended("", "\x1a")},
		{name: "F6", p: edited(), setup: "ab", keys: "\x1b[17~",
			result: &Result{Line: []byte("ab"), Terminator: []byte("\x1b[17~"), Reason: Interrupt}},
		{name: "an escape sequence dropped", p: edited(), setup: "ab", keys: "\x1bOPc", line: "abc", cursor: 3,
			echo: "c"},
		{name: "an escape sequence in a CLI's read", p: with(func(p *Params) { p.CLIRecall = true }), setup: "ab",
			keys: "\x1bOP", result: ended("ab", "\x1bOP")},
		{name: "an escape sequence in a CLI's read, dropped", p: with(func(p *Params) {
			p.CLIRecall, p.DropSequences = true, true
		}), setup: "ab", keys: "\x1bOPc", line: "abc", cursor: 3, echo: "c"},
		{name: "an escape sequence, ESCAPE", p: with(func(p *Params) { p.Escape = true }), setup: "ab",
			keys: "\x1bOP", result: ended("ab", "\x1bOP")},
		{name: "an escape sequence, ESCAPE over DropSequences", p: with(func(p *Params) {
			p.DropSequences, p.Escape = true, true
		}), setup: "ab", keys: "\x1bOP", result: ended("ab", "\x1bOP")},
		{name: "an 8-bit escape sequence", p: edited(), keys: "\x9bA", line: "a"[:0], cursor: 0},
		{name: "a terminator of the read's own", p: with(func(p *Params) { p.Terminators = &ctrlK }),
			setup: "ab", keys: "\x0b", echo: "\x0b", result: ended("ab", "\x0b")},
		{name: "an editing key in the read's mask", p: with(func(p *Params) {
			s := DefaultSet()
			p.Terminators = &s
		}), setup: "ab", keys: "\x04", line: "ab", cursor: 1, echo: "\b"},
		{name: "Return, TRMNOECHO", p: with(func(p *Params) { p.TrmNoEcho = true }), setup: "ab", keys: "\r",
			result: ended("ab", "\r")},
		{name: "full", p: with(func(p *Params) { p.MaxLen = 3 }), keys: "abc", echo: "abc",
			result: &Result{Line: []byte("abc"), Reason: Full}},
		{name: "Ctrl/V Ctrl/D", p: edited(), setup: "ab", keys: "\x16\x04", echo: "\x04", result: ended("ab", "\x04")},
		{name: "Ctrl/V Ctrl/H", p: edited(), setup: "ab", keys: "\x16\x08", line: "ab", cursor: 2},
		{name: "Ctrl/V Ctrl/U", p: edited(), setup: "ab", keys: "\x16\x15", line: "", cursor: 0,
			echo: "\r\x1b[K$ \x1b[K"},
		{name: "Ctrl/V a", p: edited(), setup: "ab", keys: "\x16c", line: "abc", cursor: 3, echo: "c"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			runCase(t, c)
		})
	}
}

// TestRedrawnPrompt: DCL's prompt, which VMS's DCL writes "\r\0$ ", is
// written again after three NULs for a line recalled from DCL's buffer,
// and for Ctrl/X with line editing off; Ctrl/U there writes it as it was
// first written (testdata/tt143's C cases, B01, and B04). A prompt that
// isn't DCL's is written again as it is.
func TestRedrawnPrompt(t *testing.T) {
	t.Parallel()

	dcl := with(func(p *Params) {
		p.Prompt = []byte("\r\x00$ ")
		p.Recall, p.CLIRecall = []string{"one", "two"}, true
	})
	dclOff := with(func(p *Params) {
		p.Prompt = []byte("\r\x00$ ")
		p.Editing = false
	})
	other := with(func(p *Params) {
		p.Prompt = []byte("\rName: ")
		p.Editing = false
	})

	cases := []keyCase{
		{name: "Up", p: dcl, keys: "\x1b[A", line: "two", cursor: 3, echo: "\x02\r\x1b[K\x00\x00\x00$ two"},
		{name: "Ctrl/B", p: dcl, keys: "\x02", line: "two", cursor: 3, echo: "\x02\r\x1b[K\x00\x00\x00$ two"},
		{name: "Down", p: dcl, setup: "\x1b[A\x1b[A", keys: "\x1b[B", line: "two", cursor: 3,
			echo: "\r\x1b[K\x00\x00\x00$ two"},
		{name: "Up past the oldest", p: dcl, setup: "\x1b[A\x1b[A", keys: "\x1b[A", line: "", cursor: 0,
			echo: "\x02\r\x1b[K\x00\x00\x00$ "},
		{name: "Ctrl/X, editing off", p: dclOff, setup: "gone", keys: "\x18", line: "", cursor: 0,
			echo: "\r\n\x00\x00\x00$ \x1b[K"},
		{name: "Ctrl/U, editing off", p: dclOff, setup: "junk", keys: "\x15", line: "", cursor: 0,
			echo: "\r\n\r\x00$ \x1b[K"},
		{name: "Ctrl/X, another prompt", p: other, setup: "gone", keys: "\x18", line: "", cursor: 0,
			echo: "\r\n\rName: \x1b[K"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			runCase(t, c)
		})
	}
}

// Recall, by Ctrl/B and the arrows.
func TestRecall(t *testing.T) {
	t.Parallel()

	p := with(func(p *Params) { p.Recall = []string{"one", "two"} })
	cli := with(func(p *Params) { p.Recall, p.CLIRecall = []string{"one", "two"}, true })
	noEcho := with(func(p *Params) { p.Recall, p.NoEcho = []string{"one"}, true })

	cases := []keyCase{
		{name: "Up", p: p, keys: "\x1b[A", line: "two", cursor: 3, echo: "\r\x1b[K$ \x1b[Ktwo"},
		{name: "Ctrl/B", p: p, keys: "\x02", line: "two", cursor: 3, echo: "\r\x1b[K$ \x1b[Ktwo"},
		{name: "Up twice", p: p, keys: "\x1b[A\x1b[A", line: "one", cursor: 3,
			echo: "\r\x1b[K$ \x1b[Ktwo\r\x1b[K$ \x1b[Kone"},
		{name: "Up past the oldest", p: p, setup: "\x1b[A\x1b[A", keys: "\x1b[A", line: "one", cursor: 3},
		{name: "Down", p: p, setup: "\x1b[A\x1b[A", keys: "\x1b[B", line: "two", cursor: 3,
			echo: "\r\x1b[K$ \x1b[Ktwo"},
		{name: "Down past the newest", p: p, setup: "\x1b[A", keys: "\x1b[B", line: "", cursor: 0,
			echo: "\r\x1b[K$ \x1b[K"},
		{name: "Down with nothing recalled", p: p, setup: "ab", keys: "\x1b[B", line: "ab", cursor: 2},
		{name: "Up over a line typed", p: p, setup: "abcd", keys: "\x1b[A", line: "two", cursor: 3,
			echo: "\r\x1b[K$ \x1b[Ktwo"},
		{name: "no recall list", p: edited(), keys: "\x1b[A", line: "", cursor: 0},
		{name: "recall cut to the buffer", p: with(func(p *Params) {
			p.Recall = []string{"abcdef"}
			p.MaxLen = 4
		}), keys: "\x02", line: "abc", cursor: 3, echo: "\r\x1b[K$ \x1b[Kabc"},
		{name: "DCL's buffer: Up", p: cli, keys: "\x1b[A", line: "two", cursor: 3, echo: "\x02\r\x1b[K$ two"},
		{name: "DCL's buffer: Down", p: cli, setup: "\x1b[A\x1b[A", keys: "\x1b[B", line: "two", cursor: 3,
			echo: "\r\x1b[K$ two"},
		{name: "DCL's buffer: Down past the newest, twice", p: cli, setup: "\x1b[A", keys: "\x1b[B\x1b[B",
			line: "", cursor: 0, echo: "\r\x1b[K$ \r\x1b[K$ "},
		// Up past the oldest line of DCL's buffer: an empty line, again at
		// each Up, as VMS V7.1's (testdata/mu151's T05); Down then
		// recalls the oldest.
		{name: "DCL's buffer: Up past the oldest", p: cli, setup: "\x1b[A\x1b[A", keys: "\x1b[A\x1b[A",
			line: "", cursor: 0, echo: "\x02\r\x1b[K$ \x02\r\x1b[K$ "},
		{name: "DCL's buffer: Down after Up past the oldest", p: cli, setup: "\x1b[A\x1b[A\x1b[A",
			keys: "\x1b[B", line: "one", cursor: 3, echo: "\r\x1b[K$ one"},
		// A read that doesn't echo (a password's) ends at Up and Down, as
		// VMS's SET PASSWORD did (testdata/mu151's P06), and recalls nothing.
		{name: "no echo: Up ends the read", p: noEcho, setup: "pw", keys: "\x1b[A", result: ended("pw", "\x1b[A")},
		{name: "no echo: Down ends the read", p: noEcho, keys: "\x1b[B", result: ended("", "\x1b[B")},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			runCase(t, c)
		})
	}
}

// The keys with line editing off: a program's read, with and without
// IO$M_NOFILTR, IO$M_NOECHO, and IO$M_ESCAPE.
func TestUneditedKeys(t *testing.T) {
	t.Parallel()

	prompted := plain()
	prompted.Prompt = []byte("Name: ")

	none := Set{}
	noFilter := plain()
	noFilter.NoFilter = true
	noFilter.Terminators = &none

	noEcho := plain()
	noEcho.NoEcho = true

	escape := plain()
	escape.Escape = true

	partial := escape
	partial.MaxLen = 4

	passAll := plain()
	passAll.PassAll = true

	cases := []keyCase{
		{name: "typing", p: plain(), keys: "ab", line: "ab", cursor: 2, echo: "ab"},
		{name: "DEL", p: plain(), setup: "ab", keys: "\x7f", line: "a", cursor: 1, echo: "\b \b"},
		{name: "Ctrl/U", p: plain(), setup: "ab", keys: "\x15", line: "", cursor: 0, echo: "\b\b\x1b[K"},
		{name: "Ctrl/U with a prompt", p: prompted, setup: "ab", keys: "\x15", line: "", cursor: 0,
			echo: "\r\nName: \x1b[K"},
		{name: "Ctrl/X", p: plain(), setup: "ab", keys: "\x18", line: "", cursor: 0, echo: "\b\b\x1b[K"},
		{name: "Ctrl/R", p: prompted, setup: "ab", keys: "\x12", line: "ab", cursor: 2, echo: "\r\nName: ab"},
		{name: "Ctrl/D ends it", p: plain(), setup: "ab", keys: "\x04", echo: "\x04", result: ended("ab", "\x04")},
		{name: "Return", p: plain(), setup: "ab", keys: "\r", echo: "\r\n", result: ended("ab", "\r")},
		{name: "Ctrl/H is data", p: plain(), setup: "ab", keys: "\x08", line: "ab\x08", cursor: 3, echo: "\x08"},
		{name: "an arrow is dropped", p: plain(), setup: "ab", keys: "\x1b[Ac", line: "abc", cursor: 3, echo: "c"},
		{name: "NOFILTR: DEL is data", p: noFilter, setup: "ab", keys: "\x7f\x15", line: "ab\x7f\x15", cursor: 4,
			echo: "\x7f\x15"},
		{name: "NOFILTR: DEL ends it", p: with(func(p *Params) { *p = plain(); p.NoFilter = true }), setup: "ab",
			keys: "\x7f", echo: "\x7f", result: ended("ab", "\x7f")},
		{name: "NOFILTR: Ctrl/X still cancels", p: noFilter, setup: "ab", keys: "\x18", line: "", cursor: 0,
			echo: "\b\b\x1b[K"},
		{name: "NOECHO", p: noEcho, keys: "ab\x7fc\r", result: ended("ac", "\r")},
		{name: "NOECHO with editing asked for", p: with(func(p *Params) { p.NoEcho = true }), keys: "ab\x04",
			result: ended("ab", "\x04")},
		{name: "ESCAPE", p: escape, setup: "ab", keys: "\x1b[A", result: ended("ab", "\x1b[A")},
		{name: "ESCAPE: a bad sequence", p: escape, keys: "\x1b[\x01\r",
			result: &Result{Terminator: []byte("\x1b[\r"), Reason: BadEscape}},
		{name: "ESCAPE: a control key in a sequence is passed over", p: escape, keys: "\x1b[\x01A",
			result: ended("", "\x1b[A")},
		{name: "ESCAPE: F6 is a sequence", p: escape, keys: "\x1b[17~", result: ended("", "\x1b[17~")},
		{name: "ESCAPE: a sequence that doesn't fit ends the line as it fills", p: partial, setup: "ab", keys: "\x1b[",
			result: &Result{Line: []byte("ab"), Terminator: []byte("\x1b["), Reason: PartEscape}},
		{name: "PASTHRU: ESC ends it", p: passAll, setup: "ab", keys: "\x1b", echo: "\x1b",
			result: ended("ab", "\x1b")},
		{name: "PASTHRU: DEL ends it", p: passAll, setup: "ab", keys: "\x7f", echo: "\x7f",
			result: ended("ab", "\x7f")},
		{name: "a bad sequence is dropped", p: plain(), keys: "\x1b[1 2c", line: "2c", cursor: 2, echo: "2c"},
		{name: "a bad sequence is dropped, Return ends the line", p: plain(), keys: "\x1b[\r", echo: "\r\n",
			result: ended("", "\r")},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			runCase(t, c)
		})
	}
}

// Wrapping at the width: a line that reaches it goes on on the next row,
// the cursor never goes back, DEL crosses back, and an insert that would
// wrap the row is refused.
func TestWrap(t *testing.T) {
	t.Parallel()

	narrow := with(func(p *Params) { p.Width = 10 })
	narrowInsert := narrow
	narrowInsert.Insert = true

	cases := []keyCase{
		{name: "wrap", p: narrow, keys: "abcdefgh", line: "abcdefgh", cursor: 8, echo: "abcdefgh\r\n"},
		{name: "after a wrap", p: narrow, setup: "abcdefgh", keys: "i", line: "abcdefghi", cursor: 9, echo: "i"},
		{name: "no going back", p: narrow, setup: "abcdefghi", keys: "\x04\x04\x08", line: "abcdefghi",
			cursor: 8, echo: "\b\r"},
		{name: "DEL back across the wrap", p: narrow, setup: "abcdefgh", keys: "\x7f", line: "abcdefg",
			cursor: 7, echo: "\x1b[A\r\x1b[9C\x1b[K"},
		// The row drawn again in place (VMS V7.1, testdata/mu151's T04).
		{name: "Ctrl/U on the new row", p: narrow, setup: "abcdefghij", keys: "\x15", line: "abcdefgh",
			cursor: 8, echo: "\r\x1b[K\x1b[K"},
		{name: "Ctrl/U in the middle of the new row", p: narrow, setup: "abcdefghijkl\x04\x04", keys: "\x15",
			line: "abcdefghkl", cursor: 8, echo: "\r\x1b[Kkl\x1b[K\b\b"},
		{name: "Ctrl/U with no echo", p: with(func(p *Params) { p.NoEcho = true }), setup: "abc", keys: "\x15",
			line: "", cursor: 0, echo: ""},
		{name: "insert that would wrap", p: narrowInsert, setup: "abcdefg\x04", keys: "X", line: "abcdefg",
			cursor: 6, echo: "\a"},
		{name: "recall over a wrapped line", p: with(func(p *Params) {
			p.Width = 10
			p.Recall = []string{"dir"}
		}), setup: "abcdefghij", keys: "\x02", line: "dir", cursor: 3, echo: "\r\x1b[K$ \x1b[Kdir"},
		{name: "Ctrl/R of a wrapped line", p: narrow, setup: "abcdefghij", keys: "\x12", line: "abcdefghij",
			cursor: 10, echo: "\r\x1b[K$ abcdefgh\r\nij\x1b[K"},
		{name: "no wrap", p: with(func(p *Params) { p.Width = 10; p.Wrap = false }), keys: "abcdefghij",
			line: "abcdefghij", cursor: 10, echo: "abcdefghij"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			runCase(t, c)
		})
	}
}

// New's echo, the starting text, and Redisplay.
func TestNewAndRedisplay(t *testing.T) {
	t.Parallel()

	e, echo := New(with(func(p *Params) { p.Initial = "dir" }))
	if string(echo) != "$ dir" || e.Line() != "dir" || e.Cursor() != 3 {
		t.Errorf("New: echo %q line %q cursor %d", echo, e.Line(), e.Cursor())
	}

	e.Key(0x04)

	if got := string(e.Redisplay()); got != "$ dir\b" {
		t.Errorf("Redisplay %q", got)
	}

	// A prompt that starts on a new row, and one written from column 5.
	e, _ = New(Params{Prompt: []byte("\r\nName: "), Width: 10, Wrap: true})
	if e.startCol != 6 {
		t.Errorf("start column %d, want 6", e.startCol)
	}

	e, _ = New(Params{Prompt: []byte(">"), Column: 5, Width: 80, Wrap: true})
	if e.startCol != 6 {
		t.Errorf("start column %d, want 6", e.startCol)
	}

	// No echo: the prompt is written, nothing else.
	e, echo = New(Params{Prompt: []byte("Password: "), NoEcho: true, Initial: "x"})
	if string(echo) != "Password: " {
		t.Errorf("NOECHO's first echo %q", echo)
	}

	if out, _ := e.Key('a'); len(out) != 0 {
		t.Errorf("NOECHO echoed %q", out)
	}

	// A key after the end does nothing.
	e, _ = New(edited())
	e.Key('\r')

	if out, done := e.Key('a'); len(out) != 0 || !done || e.Line() != "" {
		t.Errorf("a key after the end: %q %v %q", out, done, e.Line())
	}
}

// The default terminator set, as the I/O User's Reference Manual gives it.
func TestDefaultSet(t *testing.T) {
	t.Parallel()

	s := DefaultSet()

	for b := range 256 {
		want := b < 0x20 && (b < 0x08 || b > 0x0C) || b == 0x7F || (b >= 0x80 && b <= 0x9F) || b == 0xFF
		if s.Has(byte(b)) != want {
			t.Errorf("%#02x: %v, want %v", b, s.Has(byte(b)), want)
		}
	}
}

// The escape sequence forms of the I/O User's Reference Manual, 5.1.1.4,
// each ending a read that takes escape sequences.
func TestEscapeForms(t *testing.T) {
	t.Parallel()

	escape := plain()
	escape.Escape = true

	for _, seq := range []string{
		"\x1b7",     // ESC <fin>
		"\x1b(B",    // ESC <int> <fin>
		"\x1b;!0",   // ESC ; <int> <fin>
		"\x1b[1;2H", // CSI parameters
		"\x1b[1 q",  // CSI with an intermediate
		"\x1bO A",   // SS3 with an intermediate
		"\x9b2~",    // 8-bit CSI
		"\x8fP",     // 8-bit SS3
	} {
		t.Run(seq, func(t *testing.T) {
			t.Parallel()
			runCase(t, keyCase{p: escape, keys: seq, result: ended("", seq)})
		})
	}

	// Return makes a sequence bad, and is its last byte.
	for _, seq := range []string{"\x1b\r", "\x1b[1 2", "\x1bO\r", "\x1b(\r"} {
		t.Run("bad "+seq, func(t *testing.T) {
			t.Parallel()
			runCase(t, keyCase{p: escape, keys: seq,
				result: &Result{Terminator: []byte(seq), Reason: BadEscape}})
		})
	}
}

// Odd corners: a UTF-8 lead byte that leads nowhere, a prompt with
// controls in it, Ctrl/U on a wrapped line with no prompt, and the mode.
func TestCorners(t *testing.T) {
	t.Parallel()

	runCase(t, keyCase{name: "a lone UTF-8 lead byte", p: edited(), keys: "\xc3a", line: "\xc3a", cursor: 2,
		echo: "\xc3a"})

	e, _ := New(Params{Prompt: []byte("ab\x08\x1b[1m\tx"), Width: 80, Wrap: true})
	if e.startCol != 9 {
		t.Errorf("start column %d, want 9", e.startCol)
	}

	runCase(t, keyCase{name: "Ctrl/U on a wrapped line", p: Params{Width: 4, Wrap: true}, setup: "abcde",
		keys: "\x15", line: "", cursor: 0, echo: "\r\n"})

	e, _ = New(edited())
	e.Key(0x01)

	if !e.Inserting() {
		t.Error("Ctrl/A didn't switch to insert")
	}
}

// TestColumn: the cursor's screen column after the echo: after the prompt
// and the keys, back where the cursor moved, after a wrap, at the left
// margin after Return, and after the prompt alone with no echo.
func TestColumn(t *testing.T) {
	cases := []struct {
		name string
		p    Params
		keys string
		want int
	}{
		{"prompt", edited(), "", 2},
		{"keys", edited(), "abc", 5},
		{"moved left", edited(), "abc\x1b[D", 4},
		{"prompt column", with(func(p *Params) { p.Column = 10 }), "a", 13},
		{"wrapped", with(func(p *Params) { p.Width = 4 }), "abc", 1},
		{"return", edited(), "abc\r", 0},
		{"ctrl/z", edited(), "abc\x1a", 0},
		{"no echo", with(func(p *Params) { p.NoEcho = true }), "abc", 2},
		{"no echo, return", with(func(p *Params) { p.NoEcho = true }), "abc\r", 2},
		{"terminator not echoed", with(func(p *Params) { p.TrmNoEcho = true }), "abc\r", 5},
	}

	for _, c := range cases {
		e, _ := New(c.p)

		for i := range len(c.keys) {
			e.Key(c.keys[i])
		}

		if got := e.Column(); got != c.want {
			t.Errorf("%s: column %d, want %d", c.name, got, c.want)
		}
	}
}

// TestLefts: a move of the cursor left is backspaces up to 7 columns and
// one CSI sequence from 8 (VMS V7.1 wrote 7 backspaces, and CSI 009 D and
// CSI 011 D: testdata/tt143 and testdata/mu151's T03).
func TestLefts(t *testing.T) {
	t.Parallel()

	for n, want := range map[int]string{
		1: "\b", 7: "\b\b\b\b\b\b\b", 8: "\x1b[008D", 9: "\x1b[009D", 11: "\x1b[011D", 120: "\x1b[120D",
	} {
		if got := lefts(n); got != want {
			t.Errorf("lefts(%d) = %q, want %q", n, got, want)
		}
	}
}

// A key read (Params.Key) ends at the first key: a character as the
// line's one character, a control character or an escape sequence as
// its terminator, with nothing echoed, edited, or filtered, whatever the
// terminal's line editing.
func TestKeyReads(t *testing.T) {
	t.Parallel()

	key := with(func(p *Params) { p.Prompt, p.NoEcho, p.Key = nil, true, true })
	full := func(c string) *Result { return &Result{Line: []byte(c), Reason: Full} }

	cases := []keyCase{
		{name: "a letter", p: key, keys: "a", result: full("a")},
		{name: "lowercase is kept", p: with(func(p *Params) { *p = key; p.Upcase = true }), keys: "a", result: full("a")},
		{name: "a UTF-8 character whole", p: key, keys: "é", result: full("é")},
		{name: "Return", p: key, keys: "\r", result: ended("", "\r")},
		{name: "DEL", p: key, keys: "\x7f", result: ended("", "\x7f")},
		{name: "Ctrl/U", p: key, keys: "\x15", result: ended("", "\x15")},
		{name: "Ctrl/A, an editing key", p: key, keys: "\x01", result: ended("", "\x01")},
		{name: "Tab", p: key, keys: "\t", result: ended("", "\t")},
		{name: "Ctrl/Z", p: key, keys: "\x1a", result: ended("", "\x1a")},
		{name: "an arrow", p: key, keys: "\x1b[A", result: ended("", "\x1b[A")},
		{name: "a keypad key", p: key, keys: "\x1bOP", result: ended("", "\x1bOP")},
		{name: "F6 is a sequence", p: key, keys: "\x1b[17~", result: ended("", "\x1b[17~")},
		{name: "a bad sequence", p: key, keys: "\x1b[\r",
			result: &Result{Terminator: []byte("\x1b[\r"), Reason: BadEscape}},
		{name: "MaxLen doesn't cut a sequence", p: with(func(p *Params) { *p = key; p.MaxLen = 1 }), keys: "\x1b[A",
			result: ended("", "\x1b[A")},
		{name: "a terminator set doesn't matter", p: with(func(p *Params) { *p = key; p.Terminators = &Set{} }),
			keys: "\r", result: ended("", "\r")},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			runCase(t, c)
		})
	}
}
