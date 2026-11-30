package source

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/diag"
)

// read reads one file named MAIN.PLI of the lines given, and returns the
// text and the messages.
func read(lines ...string) (*Text, []diag.Message) {
	var messages diag.List

	text := Read(&File{Spec: "MAIN.PLI", Lines: lines}, &messages)

	return text, messages.Messages()
}

// idents is the messages' identifiers, for comparing.
func idents(messages []diag.Message) string {
	var list []string
	for _, m := range messages {
		list = append(list, m.Ident)
	}

	return strings.Join(list, ",")
}

// where is the place a character came from, as "FILE:line:column".
func where(p Pos) string {
	return fmt.Sprintf("%s:%d:%d", p.Line.File.Spec, p.Line.Number, p.Column)
}

// TestLinesAndPositions checks that every column is read, that a line end
// is a newline, and that every character knows where it came from.
func TestLinesAndPositions(t *testing.T) {
	t.Parallel()

	text, messages := read("A = B;", "\tC=D;   E = F;", "", "     LAST: END;")
	if len(messages) != 0 {
		t.Fatalf("messages: %v", messages)
	}

	want := "A = B;\n\tC=D;   E = F;\n\n     LAST: END;\n"
	if text.String() != want {
		t.Errorf("text %q, want %q", text.String(), want)
	}

	if len(text.Pos) != len(text.Chars) {
		t.Fatalf("%d positions for %d characters", len(text.Pos), len(text.Chars))
	}

	for i, check := range map[int]string{
		0:  "MAIN.PLI:1:1", // A
		6:  "MAIN.PLI:1:7", // the first line's end
		7:  "MAIN.PLI:2:1", // the tab
		8:  "MAIN.PLI:2:2", // C
		22: "MAIN.PLI:3:1", // the empty line's end
		28: "MAIN.PLI:4:6", // L, after five blanks
	} {
		if got := where(text.Pos[i]); got != check {
			t.Errorf("character %d (%q) at %s, want %s", i, text.Chars[i], got, check)
		}
	}

	if len(text.Lines) != 4 || text.Lines[3].Number != 4 || text.Lines[3].Text != "     LAST: END;" {
		t.Errorf("lines: %+v", text.Lines)
	}
}

// TestComments checks the manual's 7.4.2: a comment is one blank, may span
// lines, doesn't nest, and is only text inside a string.
func TestComments(t *testing.T) {
	t.Parallel()

	cases := []struct {
		lines []string
		want  string
	}{
		{[]string{"A = B + C ; /* Add B and C */"}, "A = B + C ;  \n"},
		{[]string{"DECLARE/*COUNTER*/A FIXED;"}, "DECLARE A FIXED;\n"},
		{[]string{"/* This module performs", "   these steps: */ X = 1;"}, "  X = 1;\n"},
		// Commenting out a statement that has a comment of its own: the
		// first */ ends the comment, whichever /* began it.
		{[]string{"/* DECLARE EOF BIT(1); /* end-of-file */ Y = 2;"}, "  Y = 2;\n"},
		{[]string{"S = '/* not a comment */';"}, "S = '/* not a comment */';\n"},
		{[]string{"A=B/C*D;"}, "A=B/C*D;\n"},
		{[]string{"X = 1; /**/"}, "X = 1;  \n"},
	}

	for _, c := range cases {
		text, messages := read(c.lines...)
		if len(messages) != 0 {
			t.Errorf("%q: messages %v", c.lines, messages)
		}

		if text.String() != c.want {
			t.Errorf("%q: text %q, want %q", c.lines, text.String(), c.want)
		}
	}

	// A comment's blank is where its /* was.
	text, _ := read("DECLARE/*X*/A;")
	if got := where(text.Pos[7]); got != "MAIN.PLI:1:8" {
		t.Errorf("the comment's blank at %s", got)
	}
}

// TestStrings checks string constants: doubled apostrophes, line ends
// dropped inside them (the manual's 7.2.2 example), and positions.
func TestStrings(t *testing.T) {
	t.Parallel()

	text, messages := read(
		"A = 'THIS IS A VERY LONG STRING THAT MUST BE CONTI",
		"NUED ON MORE THAN ONE LINE';",
		"B = 'IT''S' || '';",
		"C = '  LEADING",
		"   BLANKS KEPT';")
	if len(messages) != 0 {
		t.Fatalf("messages: %v", messages)
	}

	want := "A = 'THIS IS A VERY LONG STRING THAT MUST BE CONTINUED ON MORE THAN ONE LINE';\n" +
		"B = 'IT''S' || '';\n" +
		"C = '  LEADING   BLANKS KEPT';\n"
	if text.String() != want {
		t.Errorf("text %q,\nwant %q", text.String(), want)
	}

	// The N of NUED is the second line's first column.
	i := strings.Index(text.String(), "NUED")
	if got := where(text.Pos[i]); got != "MAIN.PLI:2:1" {
		t.Errorf("NUED at %s", got)
	}
}

// TestUnclosed checks a comment and a string the file ends inside: an
// error at the start of each, and the string closed so later passes see a
// whole token.
func TestUnclosed(t *testing.T) {
	t.Parallel()

	text, messages := read("X = 1;", "  /* forgot to close", "Y = 2;")
	if idents(messages) != "UNCLOSEDCOMMENT" || messages[0].Pos.Line != 2 || messages[0].Pos.Column != 3 {
		t.Errorf("messages: %v", messages)
	}

	if text.String() != "X = 1;\n   " {
		t.Errorf("text %q", text.String())
	}

	if len(text.Lines) != 3 {
		t.Errorf("%d lines listed, want all 3", len(text.Lines))
	}

	text, messages = read("S = 'open", "and on;")
	if idents(messages) != "UNCLOSEDSTRING" || messages[0].Pos.Column != 5 {
		t.Errorf("messages: %v", messages)
	}

	if text.String() != "S = 'openand on;'" {
		t.Errorf("text %q", text.String())
	}

	got := messages[0].String()
	if !strings.Contains(got, "%PLIG-E-UNCLOSEDSTRING, this string constant has no closing apostrophe before the end of MAIN.PLI") ||
		!strings.HasSuffix(got, "S = 'open\n      ^") {
		t.Errorf("message:\n%s", got)
	}
}

// TestPercentStatements checks that % statements, %INCLUDE among them, are
// left in the text for the preprocessor, and that the Text and its File
// know each other.
func TestPercentStatements(t *testing.T) {
	t.Parallel()

	text, messages := read("%INCLUDE 'GONE'; /* %IF */ %REPLACE N BY 1;")
	if len(messages) != 0 {
		t.Fatalf("messages: %v", messages)
	}

	if text.String() != "%INCLUDE 'GONE';   %REPLACE N BY 1;\n" {
		t.Errorf("text %q", text.String())
	}

	if text.File == nil || text.File.Text != text || text.File.Spec != "MAIN.PLI" {
		t.Errorf("the text's file: %+v", text.File)
	}
}
