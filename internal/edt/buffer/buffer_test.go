package buffer

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// num is a Number from its text, for the tables.
func num(t *testing.T, s string) Number {
	t.Helper()

	n, ok := ParseNumber(s)
	if !ok {
		t.Fatalf("ParseNumber(%q) failed", s)
	}

	return n
}

func TestParseNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want Number
		ok   bool
	}{
		{"2", 200000, true},
		{"2.11", 211000, true},
		{"4.01", 401000, true},
		{"2.", 200000, true},
		{".5", 50000, true},
		{"0", 0, true},
		{"1.00001", 100001, true},
		{"1.000001", 100000, true},
		{"1.1234567", 112345, true},
		{".", 0, false},
		{"", 0, false},
		{"1.2.3", 0, false},
		{"-1", 0, false},
		{"a", 0, false},
		{"99999999999999999999", Number(maxWhole) * One, true},
	}

	for _, tt := range tests {
		got, ok := ParseNumber(tt.in)
		if ok != tt.ok || got != tt.want {
			t.Errorf("ParseNumber(%q) = %d, %v; want %d, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

// TestColumn holds line mode's number column to testdata/edt166's (A.5).
func TestColumn(t *testing.T) {
	t.Parallel()

	tests := []struct{ in, want string }{
		{"1", "    1       "},
		{"2.11", "    2.11    "},
		{"100", "  100       "},
		{"4.01", "    4.01    "},
		{"4.1", "    4.1     "},
		{"4.10", "    4.1     "},
		{"0.1", "    0.1     "},
		{"99999.99999", "99999.99999 "},
		{"123456", "123456      "},
		{"123456.12345", "123456.12345 "},
	}

	for _, tt := range tests {
		if got := num(t, tt.in).Column(); got != tt.want {
			t.Errorf("Column(%s) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestNumbering holds INSERT's numbers to testdata/edt166's (A.5) and
// the manual's examples.
func TestNumbering(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		prev, next string // next "" for no line after
		count      int
		want       string
	}{
		{"three between 2 and 3", "2", "3", 3, "2.1 2.2 2.3"},
		{"twelve between 4 and 5", "4", "5", 12, "4.01 4.02 4.03 4.04 4.05 4.06 4.07 4.08 4.09 4.1 4.11 4.12"},
		{"one between 2.1 and 2.2", "2.1", "2.2", 1, "2.11"},
		{"the next", "2.11", "2.2", 1, "2.12"},
		{"between 100 and 110", "100", "110", 1, "101"},
		{"before line 1", "0", "1", 2, "0.1 0.2"},
		{"three before line 1", "0", "1", 3, "0.1 0.2 0.3"},
		{"after the last", "6", "", 2, "7 8"},
		{"duplicate five", "13", "14", 5, "13.1 13.2 13.3 13.4 13.5"},
		{"nine fit in tenths", "2", "3", 9, "2.1 2.2 2.3 2.4 2.5 2.6 2.7 2.8 2.9"},
		{"ten don't", "2", "3", 10, "2.01 2.02 2.03 2.04 2.05 2.06 2.07 2.08 2.09 2.1"},
		{"into an empty buffer", "0", "", 3, "1 2 3"},
		{"smallest", "1", "1.00002", 1, "1.00001"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var next Number
			if tt.next != "" {
				next = num(t, tt.next)
			}

			nums, err := Numbering(num(t, tt.prev), next, tt.next != "", tt.count)
			if err != nil {
				t.Fatal(err)
			}

			got := make([]string, len(nums))
			for i, n := range nums {
				got[i] = n.String()
			}

			if s := strings.Join(got, " "); s != tt.want {
				t.Errorf("got %s, want %s", s, tt.want)
			}
		})
	}

	if _, err := Numbering(num(t, "1"), num(t, "1.00001"), true, 1); !errors.Is(err, ErrNoRoom) {
		t.Errorf("no room: err %v, want ErrNoRoom", err)
	}
}

// source is a Source of the lines 1, 2, ... with texts, which counts the
// lines it has given.
func source(given *int, texts ...string) Source {
	return func() (Line, bool) {
		if *given >= len(texts) {
			return Line{}, false
		}

		*given++

		return Line{Num: Whole(*given), Text: texts[*given-1]}, true
	}
}

// numbers is the buffer's lines as "number:text" pairs.
func numbers(b *Buffer) string {
	var parts []string
	for _, l := range b.Lines(0, b.Len()) {
		parts = append(parts, l.Num.String()+":"+l.Text)
	}

	return strings.Join(parts, " ")
}

// filled is a buffer of the lines a, b, c, d, e numbered 1 to 5.
func filled() *Buffer {
	b := New(Main)
	given := 0
	b.SetSource(source(&given, "a", "b", "c", "d", "e"))

	return b
}

func TestReadAsNeeded(t *testing.T) {
	t.Parallel()

	b := New(Main)
	given := 0
	b.SetSource(source(&given, "a", "b", "c", "d", "e", "f"))

	if b.Read() != 0 || b.Complete() {
		t.Fatalf("before: read %d, complete %v", b.Read(), b.Complete())
	}

	// The first line, as EDT shows it at its start.
	if l, ok := b.Line(b.Current()); !ok || l.Text != "a" {
		t.Fatalf("first line %+v %v", l, ok)
	}

	if b.Read() != 1 || given != 1 || b.Complete() {
		t.Errorf("after the first: read %d, given %d, complete %v", b.Read(), given, b.Complete())
	}

	// TYPE 2.5 is line 3: it reads to line 3 and no further.
	if i := b.AtOrAfter(num(t, "2.5")); i != 2 || b.Read() != 3 {
		t.Errorf("AtOrAfter(2.5) = %d, read %d", i, b.Read())
	}

	// TYPE 0 is line 1.
	if i := b.AtOrAfter(0); i != 0 {
		t.Errorf("AtOrAfter(0) = %d", i)
	}

	// Past the end: the end, everything read.
	if i := b.AtOrAfter(Whole(9)); i != 6 || !b.Complete() {
		t.Errorf("AtOrAfter(9) = %d, complete %v", i, b.Complete())
	}
}

func TestInsert(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		at    int
		texts []string
		cur   int // the current line before
		want  string
		first int
		after int // the current line after
	}{
		{"between 2 and 3", 2, []string{"x", "y", "z"}, 2, "1:a 2:b 2.1:x 2.2:y 2.3:z 3:c 4:d 5:e", 2, 5},
		{"before line 1", 0, []string{"x", "y", "z"}, 0, "0.1:x 0.2:y 0.3:z 1:a 2:b 3:c 4:d 5:e", 0, 3},
		{"at the end", 99, []string{"x", "y"}, 5, "1:a 2:b 3:c 4:d 5:e 6:x 7:y", 5, 7},
		{"current before", 3, []string{"x"}, 1, "1:a 2:b 3:c 3.1:x 4:d 5:e", 3, 1},
		{"none", 2, nil, 2, "1:a 2:b 3:c 4:d 5:e", 2, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := filled()
			b.SetCurrent(tt.cur)

			first, err := b.Insert(tt.at, tt.texts)
			if err != nil {
				t.Fatal(err)
			}

			if got := numbers(b); got != tt.want {
				t.Errorf("lines %s, want %s", got, tt.want)
			}

			if first != tt.first || b.Current() != tt.after {
				t.Errorf("first %d, current %d; want %d, %d", first, b.Current(), tt.first, tt.after)
			}
		})
	}
}

// TestInsertAgain inserts between inserted lines, as A.5's I02 did.
func TestInsertAgain(t *testing.T) {
	t.Parallel()

	b := filled()

	steps := []struct {
		at   int
		want string
	}{
		{1, "1:a 1.1:x 2:b"},          // before b
		{2, "1:a 1.1:x 1.2:x 2:b"},    // before b again
		{2, "1:a 1.1:x 1.11:x 1.2:x"}, // between 1.1 and 1.2
		{3, "1:a 1.1:x 1.11:x 1.12:x 1.2:x"},
	}

	for _, s := range steps {
		if _, err := b.Insert(s.at, []string{"x"}); err != nil {
			t.Fatal(err)
		}

		if got := numbers(b); !strings.HasPrefix(got, s.want) {
			t.Errorf("lines %s, want %s ...", got, s.want)
		}
	}
}

func TestInsertNoRoom(t *testing.T) {
	t.Parallel()

	b := New(Main)
	b.Append(Line{Num: Whole(1), Text: "a"}, Line{Num: Whole(1) + Smallest, Text: "b"})

	if _, err := b.Insert(1, []string{"x"}); !errors.Is(err, ErrNoRoom) {
		t.Errorf("err %v, want ErrNoRoom", err)
	}

	if got := numbers(b); got != "1:a 1.00001:b" {
		t.Errorf("lines %s", got)
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		from, to int
		cur      int
		want     string
		removed  string
		after    int
	}{
		{"the current line", 2, 3, 2, "1:a 2:b 4:d 5:e", "c", 2},
		{"before the current", 0, 2, 3, "3:c 4:d 5:e", "a b", 1},
		{"after the current", 3, 5, 1, "1:a 2:b 3:c", "d e", 1},
		{"around the current", 1, 4, 2, "1:a 5:e", "b c d", 1},
		{"to the end", 3, 99, 4, "1:a 2:b 3:c", "d e", 3},
		{"nothing", 3, 3, 1, "1:a 2:b 3:c 4:d 5:e", "", 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := filled()
			b.SetCurrent(tt.cur)

			removed := b.Delete(tt.from, tt.to)

			var texts []string
			for _, l := range removed {
				texts = append(texts, l.Text)
			}

			if got := strings.Join(texts, " "); got != tt.removed {
				t.Errorf("removed %q, want %q", got, tt.removed)
			}

			if got := numbers(b); got != tt.want {
				t.Errorf("lines %s, want %s", got, tt.want)
			}

			if b.Current() != tt.after {
				t.Errorf("current %d, want %d", b.Current(), tt.after)
			}
		})
	}
}

func TestCopyAndMove(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		move     bool
		from, to int
		other    bool // to PASTE rather than within MAIN
		at       int
		main     string
		paste    string
		err      error
	}{
		{name: "copy to paste", from: 1, to: 3, other: true, main: "1:a 2:b 3:c 4:d 5:e", paste: "1:b 2:c"},
		{name: "move to paste", move: true, from: 1, to: 3, other: true, main: "1:a 4:d 5:e", paste: "1:b 2:c"},
		{name: "copy down", from: 0, to: 2, at: 3, main: "1:a 2:b 3:c 3.1:a 3.2:b 4:d 5:e"},
		{name: "copy up", from: 3, to: 5, at: 0, main: "0.1:d 0.2:e 1:a 2:b 3:c 4:d 5:e"},
		{name: "copy to the end", from: 0, to: 1, at: 99, main: "1:a 2:b 3:c 4:d 5:e 6:a"},
		{name: "move down", move: true, from: 0, to: 2, at: 4, main: "3:c 4:d 4.1:a 4.2:b 5:e"},
		{name: "move up", move: true, from: 3, to: 5, at: 1, main: "1:a 1.1:d 1.2:e 2:b 3:c"},
		{name: "move to the end", move: true, from: 0, to: 1, at: 99, main: "2:b 3:c 4:d 5:e 6:a"},
		{name: "move in place", move: true, from: 1, to: 3, at: 3, main: "1:a 2:b 3:c 4:d 5:e"},
		{name: "copy into itself", from: 1, to: 4, at: 2, main: "1:a 2:b 3:c 4:d 5:e", err: ErrOverlap},
		{name: "move into itself", move: true, from: 1, to: 4, at: 2, main: "1:a 2:b 3:c 4:d 5:e", err: ErrOverlap},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			set := NewSet()
			main := set.Current()
			given := 0
			main.SetSource(source(&given, "a", "b", "c", "d", "e"))

			dst := main
			if tt.other {
				dst = set.Get(Paste)
			}

			op := main.CopyTo
			if tt.move {
				op = main.MoveTo
			}

			if _, err := op(tt.from, tt.to, dst, tt.at); !errors.Is(err, tt.err) {
				t.Fatalf("err %v, want %v", err, tt.err)
			}

			if got := numbers(main); got != tt.main {
				t.Errorf("MAIN %s, want %s", got, tt.main)
			}

			if got := numbers(set.Get(Paste)); got != tt.paste {
				t.Errorf("PASTE %s, want %s", got, tt.paste)
			}
		})
	}
}

// TestMoveNoRoom: a move whose lines can't be numbered moves nothing.
func TestMoveNoRoom(t *testing.T) {
	t.Parallel()

	b := New(Main)
	b.Append(Line{Num: Whole(1), Text: "a"}, Line{Num: Whole(1) + Smallest, Text: "b"},
		Line{Num: Whole(2), Text: "c"})
	b.SetCurrent(2)

	if _, err := b.MoveTo(2, 3, b, 1); !errors.Is(err, ErrNoRoom) {
		t.Fatalf("err %v, want ErrNoRoom", err)
	}

	if got := numbers(b); got != "1:a 1.00001:b 2:c" || b.Current() != 2 {
		t.Errorf("lines %s, current %d", got, b.Current())
	}
}

func TestText(t *testing.T) {
	t.Parallel()

	b := filled()
	b.SetText(0, "Dear Pat,")
	b.InsertText(0, 5, "dear ")
	b.InsertText(0, 99, "!")

	if l, _ := b.Line(0); l.Text != "Dear dear Pat,!" || l.Num != Whole(1) {
		t.Errorf("line %+v", l)
	}

	if got := b.DeleteText(0, 5, 5); got != "dear " {
		t.Errorf("deleted %q", got)
	}

	if got := b.DeleteText(0, 8, 99); got != ",!" {
		t.Errorf("deleted %q", got)
	}

	if l, _ := b.Line(0); l.Text != "Dear Pat" {
		t.Errorf("line %q", l.Text)
	}

	// Split line 1 after "Dear", then join it again.
	b.SetCurrent(2)

	if err := b.Split(0, 4); err != nil {
		t.Fatal(err)
	}

	if got := numbers(b); got != "1:Dear 1.1: Pat 2:b 3:c 4:d 5:e" || b.Current() != 3 {
		t.Errorf("split: %s, current %d", got, b.Current())
	}

	b.SetCurrent(1)
	b.Join(0)

	if got := numbers(b); got != "1:Dear Pat 2:b 3:c 4:d 5:e" || b.Current() != 0 {
		t.Errorf("joined: %s, current %d", got, b.Current())
	}
}

func TestSet(t *testing.T) {
	t.Parallel()

	s := NewSet()
	if s.Current().Name() != Main || s.Get("paste") == nil {
		t.Fatal("MAIN and PASTE")
	}

	if s.Get("extra") != nil {
		t.Error("EXTRA before it was named")
	}

	// Lookup makes a buffer the set doesn't have until it is kept.
	looked := s.Lookup("extra")
	if s.Get("extra") != nil || s.Lookup("EXTRA") == looked {
		t.Error("EXTRA kept by Lookup")
	}

	x := s.Select(looked)
	if x != looked || x.Name() != "EXTRA" || s.Current() != x || s.Find("Extra") != x ||
		s.Keep(New("EXTRA")) != x {
		t.Error("EXTRA after it was named")
	}

	s.Find("other")

	names := func() []string {
		var names []string
		for _, b := range s.All() {
			names = append(names, b.Name())
		}

		return names
	}

	if got := names(); !slices.Equal(got, []string{"MAIN", "PASTE", "EXTRA", "OTHER"}) {
		t.Errorf("buffers %v", got)
	}

	// Remove: MAIN and PASTE emptied, kept; another taken out, MAIN
	// current again if it was current.
	s.Get(Paste).Append(Line{Num: Whole(1), Text: "x"})

	if !s.Remove("paste") || s.Get(Paste).Len() != 0 {
		t.Error("PASTE not emptied")
	}

	if !s.Remove("extra") || s.Current() != s.Get(Main) || s.Remove("nosuch") {
		t.Error("EXTRA's removal")
	}

	if got := names(); !slices.Equal(got, []string{"MAIN", "PASTE", "OTHER"}) {
		t.Errorf("buffers after Remove %v", got)
	}
}

func TestClear(t *testing.T) {
	t.Parallel()

	b := filled()
	b.Line(0)
	b.Clear()

	if b.Len() != 0 || !b.Complete() || !b.AtEnd() {
		t.Errorf("after Clear: %d lines, complete %v", b.Len(), b.Complete())
	}
}
