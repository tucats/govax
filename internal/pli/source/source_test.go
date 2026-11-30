package source

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/diag"
)

// files is an Opener over files in memory, by name: the name a %INCLUDE
// gives, in capitals, with .PLI added if it has no type, as the PLI
// command's opener gives the default type.
type files map[string][]string

func (fs files) OpenInclude(name string, _ *File) (*File, error) {
	key := strings.ToUpper(name)
	if !strings.Contains(key, ".") {
		key += ".PLI"
	}

	lines, ok := fs[key]
	if !ok {
		return nil, errors.New("no such file")
	}

	return &File{Spec: key, Lines: lines}, nil
}

// read reads one file named MAIN.PLI of the lines given, with includes from
// fs, and returns the text and the messages.
func read(fs files, lines ...string) (*Text, []diag.Message) {
	var messages diag.List

	text := Read([]*File{{Spec: "MAIN.PLI", Lines: lines}}, fs, &messages)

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

	text, messages := read(nil, "A = B;", "\tC=D;   E = F;", "", "     LAST: END;")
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
		text, messages := read(nil, c.lines...)
		if len(messages) != 0 {
			t.Errorf("%q: messages %v", c.lines, messages)
		}

		if text.String() != c.want {
			t.Errorf("%q: text %q, want %q", c.lines, text.String(), c.want)
		}
	}

	// A comment's blank is where its /* was.
	text, _ := read(nil, "DECLARE/*X*/A;")
	if got := where(text.Pos[7]); got != "MAIN.PLI:1:8" {
		t.Errorf("the comment's blank at %s", got)
	}
}

// TestStrings checks string constants: doubled apostrophes, line ends
// dropped inside them (the manual's 7.2.2 example), and positions.
func TestStrings(t *testing.T) {
	t.Parallel()

	text, messages := read(nil,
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

	text, messages := read(nil, "X = 1;", "  /* forgot to close", "Y = 2;")
	if idents(messages) != "UNCLOSEDCOMMENT" || messages[0].Pos.Line != 2 || messages[0].Pos.Column != 3 {
		t.Errorf("messages: %v", messages)
	}

	if text.String() != "X = 1;\n   " {
		t.Errorf("text %q", text.String())
	}

	if len(text.Lines) != 3 {
		t.Errorf("%d lines listed, want all 3", len(text.Lines))
	}

	text, messages = read(nil, "S = 'open", "and on;")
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

// TestJoined checks files joined by +: one text, each file's lines in
// turn, and a comment or string can't run from one into the next.
func TestJoined(t *testing.T) {
	t.Parallel()

	var messages diag.List

	text := Read([]*File{
		{Spec: "A.PLI", Lines: []string{"A: PROC;", "/* open"}},
		{Spec: "B.PLI", Lines: []string{"END A;"}},
	}, nil, &messages)

	if text.String() != "A: PROC;\n END A;\n" {
		t.Errorf("text %q", text.String())
	}

	if idents(messages.Messages()) != "UNCLOSEDCOMMENT" {
		t.Errorf("messages: %v", messages.Messages())
	}

	if len(text.Lines) != 3 || text.Lines[2].File.Spec != "B.PLI" || text.Lines[2].Depth() != 0 {
		t.Errorf("lines: %+v", text.Lines)
	}
}

// TestInclude checks %INCLUDE of files: the forms the manuals show, the
// file's text in the statement's place, its lines listed after the
// including line, and positions in the included file.
func TestInclude(t *testing.T) {
	t.Parallel()

	fs := files{
		"APPLIC.SYM": {"DECLARE FOUND EXT STATIC,", "  DONE EXT STATIC"},
		"STATE.PLI":  {"DECLARE STATE FIXED;"},
		"SUM.PLI":    {"/* sums */ TOTAL = TOTAL + X;"},
	}

	// The manual's Figure 7-1: an %INCLUDE in the middle of a DECLARE,
	// with text after it on the same line.
	text, messages := read(fs,
		"DECLARE X FIXED,",
		"  NAME CHAR(*); %INCLUDE 'APPLIC.SYM '; DECLARE P POINTER;",
		"%include 'state';",
		"% INCLUDE",
		"  /* the file */ 'SUM' ;",
		"END;")
	if len(messages) != 0 {
		t.Fatalf("messages: %v", messages)
	}

	want := "DECLARE X FIXED,\n" +
		"  NAME CHAR(*);  DECLARE FOUND EXT STATIC,\n  DONE EXT STATIC\n DECLARE P POINTER;\n" +
		" DECLARE STATE FIXED;\n\n" +
		"   TOTAL = TOTAL + X;\n\n" +
		"END;\n"
	if text.String() != want {
		t.Errorf("text %q,\nwant %q", text.String(), want)
	}

	var order []string
	for _, line := range text.Lines {
		order = append(order, fmt.Sprintf("%s:%d/%d", line.File.Spec, line.Number, line.Depth()))
	}

	wantOrder := "MAIN.PLI:1/0 MAIN.PLI:2/0 APPLIC.SYM:1/1 APPLIC.SYM:2/1 MAIN.PLI:3/0 STATE.PLI:1/1 " +
		"MAIN.PLI:4/0 MAIN.PLI:5/0 SUM.PLI:1/1 MAIN.PLI:6/0"
	if strings.Join(order, " ") != wantOrder {
		t.Errorf("lines in order\n%s\nwant\n%s", strings.Join(order, " "), wantOrder)
	}

	i := strings.Index(text.String(), "DONE")
	if got := where(text.Pos[i]); got != "APPLIC.SYM:2:3" {
		t.Errorf("DONE at %s", got)
	}

	if from := text.Pos[i].Line.File.From; from == nil || where(*from) != "MAIN.PLI:2:17" {
		t.Errorf("APPLIC.SYM included from %v", from)
	}
}

// TestIncludeNesting checks nested %INCLUDE files: four deep is allowed,
// five is fatal, and a file that includes itself stops there.
func TestIncludeNesting(t *testing.T) {
	t.Parallel()

	fs := files{
		"L1.PLI":   {"%INCLUDE 'L2';"},
		"L2.PLI":   {"%INCLUDE 'L3';"},
		"L3.PLI":   {"%INCLUDE 'L4';"},
		"L4.PLI":   {"FOUR = 4;"},
		"L4X.PLI":  {"%INCLUDE 'L5';"},
		"L5.PLI":   {"FIVE = 5;"},
		"SELF.PLI": {"%INCLUDE 'SELF';"},
	}

	text, messages := read(fs, "%INCLUDE 'L1';")
	if len(messages) != 0 || !strings.Contains(text.String(), "FOUR = 4;") {
		t.Errorf("four deep: %q, %v", text.String(), messages)
	}

	fs["L4.PLI"] = []string{"%INCLUDE 'L4X';"}

	_, messages = read(fs, "%INCLUDE 'L1';", "AFTER = 1;")
	if idents(messages) != "INCLDEPTH" || messages[0].Severity != diag.Fatal || messages[0].Pos.File != "L4.PLI" {
		t.Errorf("five deep: %v", messages)
	}

	text, messages = read(fs, "%INCLUDE 'SELF';", "AFTER = 1;")
	if idents(messages) != "INCLDEPTH" || strings.Contains(text.String(), "AFTER") {
		t.Errorf("itself: %q, %v", text.String(), messages)
	}
}

// TestIncludeProblems checks what goes wrong with %INCLUDE statements.
func TestIncludeProblems(t *testing.T) {
	t.Parallel()

	fs := files{"OK.PLI": {"OK = 1;"}}

	cases := []struct {
		lines  []string
		idents string
		text   string
	}{
		// A missing file is fatal, and nothing more is read.
		{[]string{"%INCLUDE 'GONE'; X = 1;", "Y = 2;"}, "INCLOPEN", " "},
		// A malformed statement is an error; reading goes on past its
		// semicolon or, without one, at its line's end.
		{[]string{"%INCLUDE 'OK' X = 1;", "Y = 2;"}, "BADINCLUDE", " \nY = 2;\n"},
		{[]string{"%INCLUDE ''; Y = 2;"}, "BADINCLUDE", "  Y = 2;\n"},
		{[]string{"%INCLUDE;", "Y = 2;"}, "BADINCLUDE", " \nY = 2;\n"},
		{[]string{"%INCLUDE 'OK'", "Y = 2;"}, "BADINCLUDE", " \nY = 2;\n"},
		// A text library's module is Phase 122's.
		{[]string{"%INCLUDE $STSDEF; Y = 2;"}, "NOTIMPL", "  Y = 2;\n"},
		// %REPLACE is prep's, and passes through; other % statements
		// are Phase 122's: their text stays too.
		{[]string{"%REPLACE MAX BY 10;"}, "", "%REPLACE MAX BY 10;\n"},
		{[]string{"%IF A;"}, "NOTIMPL", "%IF A;\n"},
		// Inside a comment or a string, a %INCLUDE is only text.
		{[]string{"/* %INCLUDE 'GONE'; */ S = '%INCLUDE ''GONE'';';"}, "", "  S = '%INCLUDE ''GONE'';';\n"},
	}

	for _, c := range cases {
		text, messages := read(fs, c.lines...)
		if idents(messages) != c.idents {
			t.Errorf("%q: messages %v, want %s", c.lines, messages, c.idents)
		}

		if text.String() != c.text {
			t.Errorf("%q: text %q, want %q", c.lines, text.String(), c.text)
		}
	}

	_, messages := read(fs, "  %INCLUDE 'GONE';")
	if got := messages[0].String(); got != "%PLIG-F-INCLOPEN, can't read the %INCLUDE file 'GONE': no such file\n"+
		"  at line 1 of MAIN.PLI\n    %INCLUDE 'GONE';\n    ^" {
		t.Errorf("message:\n%s", got)
	}

	_, messages = read(fs, "%DECLARE X FIXED;")
	if got := messages[0].Text; got != "the %DECLARE statement is not implemented yet" {
		t.Errorf("NOTIMPL's text: %s", got)
	}

	// With no opener, a %INCLUDE of a file is fatal.
	var list diag.List

	Read([]*File{{Spec: "MAIN.PLI", Lines: []string{"%INCLUDE 'OK';"}}}, nil, &list)

	if m := list.Messages(); idents(m) != "INCLOPEN" || !strings.Contains(m[0].Text, "no %INCLUDE files can be read here") {
		t.Errorf("no opener: %v", m)
	}
}
