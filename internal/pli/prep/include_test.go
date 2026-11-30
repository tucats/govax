package prep

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// files is an Opener over files in memory, by name: the name a %INCLUDE
// gives, in capitals, with .PLI added if it has no type, as the PLI
// command's opener gives the default type. Its modules are a text
// library's, by name; a module named BROKEN is a library that can't be
// read. It counts the files and modules it opens.
type files struct {
	lines   map[string][]string
	modules map[string][]string
	opened  []string
}

func (fs *files) OpenModule(module string, _ *source.File) (*source.File, error) {
	if module == "BROKEN" {
		return nil, errors.New("SYS$LIBRARY:PLISYSDEF.TLB is no text library")
	}

	lines, ok := fs.modules[module]
	if !ok {
		return nil, fmt.Errorf("%w %s", source.ErrNoModule, module)
	}

	fs.opened = append(fs.opened, "("+module+")")

	return &source.File{Spec: "LIB.TLB(" + module + ")", Lines: lines}, nil
}

func (fs *files) OpenInclude(name string, _ *source.File) (*source.File, error) {
	key := strings.ToUpper(name)
	if !strings.Contains(key, ".") {
		key += ".PLI"
	}

	lines, ok := fs.lines[key]
	if !ok {
		return nil, errors.New("no such file")
	}

	fs.opened = append(fs.opened, key)

	return &source.File{Spec: key, Lines: lines}, nil
}

// include runs a file named MAIN.PLI of the lines given through this pass,
// with includes from fs.
func include(fs *files, lines ...string) (*Output, []diag.Message) {
	var messages diag.List

	out := Process([]*source.File{{Spec: "MAIN.PLI", Lines: lines}}, Options{Opener: fs}, &messages)

	return out, messages.Messages()
}

// idents is the messages' identifiers, for comparing.
func idents(messages []diag.Message) string {
	var list []string
	for _, m := range messages {
		list = append(list, m.Ident)
	}

	return strings.Join(list, ",")
}

// order is the lines read, as FILE:number/depth.
func order(lines []*source.Line) string {
	var list []string
	for _, line := range lines {
		list = append(list, fmt.Sprintf("%s:%d/%d", line.File.Spec, line.Number, line.Depth()))
	}

	return strings.Join(list, " ")
}

// where is a token's place, as FILE:line:column.
func where(t lex.Token) string {
	return fmt.Sprintf("%s:%d:%d", t.Pos.Line.File.Spec, t.Pos.Line.Number, t.Pos.Column)
}

// TestInclude checks %INCLUDE of files: the forms the manuals show, the
// file's tokens in the statement's place, its lines recorded after the
// including line, and positions in the included file.
func TestInclude(t *testing.T) {
	t.Parallel()

	fs := &files{lines: map[string][]string{
		"APPLIC.SYM": {"DECLARE FOUND EXT STATIC,", "  DONE EXT STATIC"},
		"STATE.PLI":  {"DECLARE STATE FIXED;"},
		"SUM.PLI":    {"/* sums */ TOTAL = TOTAL + X;", "/* the end */"},
	}}

	// The manual's Figure 7-1: an %INCLUDE in the middle of a DECLARE,
	// with text after it on the same line.
	out, messages := include(fs,
		"DECLARE X FIXED,",
		"  NAME CHAR(*); %INCLUDE 'APPLIC.SYM '; DECLARE P POINTER;",
		"%include 'state';",
		"% INCLUDE",
		"  /* the file */ 'SUM' ;",
		"END;")
	if len(messages) != 0 {
		t.Fatalf("messages: %v", messages)
	}

	want := "DECLARE X FIXED , NAME CHAR ( * ) ; DECLARE FOUND EXT STATIC , DONE EXT STATIC DECLARE P POINTER ; " +
		"DECLARE STATE FIXED ; TOTAL = TOTAL + X ; END ;"
	if got := texts(out.Tokens); got != want {
		t.Errorf("tokens %q,\nwant %q", got, want)
	}

	wantOrder := "MAIN.PLI:1/0 MAIN.PLI:2/0 APPLIC.SYM:1/1 APPLIC.SYM:2/1 MAIN.PLI:3/0 STATE.PLI:1/1 " +
		"MAIN.PLI:4/0 MAIN.PLI:5/0 SUM.PLI:1/1 SUM.PLI:2/1 MAIN.PLI:6/0"
	if got := order(out.Lines); got != wantOrder {
		t.Errorf("lines in order\n%s\nwant\n%s", got, wantOrder)
	}

	for _, tok := range out.Tokens {
		if tok.Is("DONE") {
			if got := where(tok); got != "APPLIC.SYM:2:3" {
				t.Errorf("DONE at %s", got)
			}

			if from := tok.Pos.Line.File.From; from == nil || from.Line.Number != 2 || from.Column != 17 {
				t.Errorf("APPLIC.SYM included from %v", from)
			}

			if tok.Source.File.Spec != "APPLIC.SYM" {
				t.Errorf("DONE's text is %s's", tok.Source.File.Spec)
			}
		}
	}

	if eof := out.Tokens[len(out.Tokens)-1]; eof.Kind != lex.EOF || eof.Source.File.Spec != "MAIN.PLI" {
		t.Errorf("the EOF token isn't at the main file's end: %+v", eof)
	}
}

// TestJoined checks files joined by +: one stream, each file's lines in
// turn, a comment or string not running from one into the next, and the
// %REPLACE names of one known in the next.
func TestJoined(t *testing.T) {
	t.Parallel()

	var messages diag.List

	out := Process([]*source.File{
		{Spec: "A.PLI", Lines: []string{"%REPLACE N BY 5;", "A: PROC;", "/* open"}},
		{Spec: "B.PLI", Lines: []string{"X = N;", "END A;"}},
	}, Options{}, &messages)

	if got := texts(out.Tokens); got != "A : PROC ; X = 5 ; END A ;" {
		t.Errorf("tokens %q", got)
	}

	if idents(messages.Messages()) != "UNCLOSEDCOMMENT" {
		t.Errorf("messages: %v", messages.Messages())
	}

	if got := order(out.Lines); got != "A.PLI:1/0 A.PLI:2/0 A.PLI:3/0 B.PLI:1/0 B.PLI:2/0" {
		t.Errorf("lines %s", got)
	}
}

// TestIncludeNesting checks nested %INCLUDE files: four deep is allowed,
// five is fatal, and a file that includes itself stops there.
func TestIncludeNesting(t *testing.T) {
	t.Parallel()

	fs := &files{lines: map[string][]string{
		"L1.PLI":   {"%INCLUDE 'L2';"},
		"L2.PLI":   {"%INCLUDE 'L3';"},
		"L3.PLI":   {"%INCLUDE 'L4';"},
		"L4.PLI":   {"FOUR = 4;"},
		"L4X.PLI":  {"%INCLUDE 'L5';"},
		"L5.PLI":   {"FIVE = 5;"},
		"SELF.PLI": {"%INCLUDE 'SELF';"},
	}}

	out, messages := include(fs, "%INCLUDE 'L1';")
	if len(messages) != 0 || texts(out.Tokens) != "FOUR = 4 ;" {
		t.Errorf("four deep: %q, %v", texts(out.Tokens), messages)
	}

	fs.lines["L4.PLI"] = []string{"%INCLUDE 'L4X';"}

	_, messages = include(fs, "%INCLUDE 'L1';", "AFTER = 1;")
	if idents(messages) != "INCLDEPTH" || messages[0].Severity != diag.Fatal || messages[0].Pos.File != "L4.PLI" {
		t.Errorf("five deep: %v", messages)
	}

	out, messages = include(fs, "%INCLUDE 'SELF';", "AFTER = 1;")
	if idents(messages) != "INCLDEPTH" || strings.Contains(texts(out.Tokens), "AFTER") {
		t.Errorf("itself: %q, %v", texts(out.Tokens), messages)
	}

	// After the fatal message every line of the files being read is
	// recorded, the innermost's first.
	if got := order(out.Lines); !strings.HasSuffix(got, "SELF.PLI:1/4 MAIN.PLI:2/0") {
		t.Errorf("lines after a fatal message: %s", got)
	}
}

// TestIncludeProblems checks what goes wrong with %INCLUDE statements.
func TestIncludeProblems(t *testing.T) {
	t.Parallel()

	cases := []struct {
		lines  []string
		idents string
		tokens string
	}{
		// A missing file is fatal, and nothing more is read.
		{[]string{"%INCLUDE 'GONE'; X = 1;", "Y = 2;"}, "INCLOPEN", ""},
		// A malformed statement is an error; reading goes on past its
		// semicolon or, without one, at its line's end.
		{[]string{"%INCLUDE 'OK' X = 1;", "Y = 2;"}, "BADINCLUDE", "Y = 2 ;"},
		{[]string{"%INCLUDE ''; Y = 2;"}, "BADINCLUDE", "Y = 2 ;"},
		{[]string{"%INCLUDE;", "Y = 2;"}, "BADINCLUDE", "Y = 2 ;"},
		{[]string{"%INCLUDE 'OK'", "Y = 2;"}, "BADINCLUDE", "Y = 2 ;"},
		{[]string{"%INCLUDE (2)'OK'; Y = 2;"}, "BADINCLUDE", "Y = 2 ;"},
		{[]string{"%INCLUDE '1'B; Y = 2;"}, "BADINCLUDE", "Y = 2 ;"},
		{[]string{"%INCLUDE"}, "BADINCLUDE", ""},
		// A module in no library, or a library that can't be read, is
		// fatal; a module named in apostrophes is a file.
		{[]string{"%INCLUDE $NOSUCH; Y = 2;"}, "INCLMODULE", ""},
		{[]string{"%INCLUDE BROKEN; Y = 2;"}, "INCLLIBRARY", ""},
		{[]string{"%INCLUDE '$STSDEF'; Y = 2;"}, "INCLOPEN", ""},
		{[]string{"%INCLUDE $STSDEF Y = 2;", "Z = 3;"}, "BADINCLUDE", "Z = 3 ;"},
		// Inside a comment or a string, a %INCLUDE is only text.
		{[]string{"/* %INCLUDE 'GONE'; */ S = '%INCLUDE ''GONE'';';"}, "", "S = '%INCLUDE ''GONE'';' ;"},
	}

	for _, c := range cases {
		fs := &files{lines: map[string][]string{"OK.PLI": {"OK = 1;"}}}

		out, messages := include(fs, c.lines...)
		if idents(messages) != c.idents {
			t.Errorf("%q: messages %v, want %s", c.lines, messages, c.idents)
		}

		if got := texts(out.Tokens); got != c.tokens {
			t.Errorf("%q: tokens %q, want %q", c.lines, got, c.tokens)
		}

		if len(fs.opened) != 0 {
			t.Errorf("%q: opened %v", c.lines, fs.opened)
		}
	}

	_, messages := include(&files{}, "  %INCLUDE 'GONE';")
	if got := messages[0].String(); got != "%PLIG-F-INCLOPEN, can't read the %INCLUDE file 'GONE': no such file\n"+
		"  at line 1 of MAIN.PLI\n    %INCLUDE 'GONE';\n    ^" {
		t.Errorf("message:\n%s", got)
	}

	_, messages = include(&files{}, "%PAGE;")
	if got := messages[0].Text; got != "the %PAGE statement (Phase 122's subtask 8) is not implemented yet" {
		t.Errorf("NOTIMPL's text: %s", got)
	}

	_, messages = include(&files{}, "  %include $nosuch;")
	if got := messages[0].String(); got != "%PLIG-F-INCLMODULE, no text library searched has the %INCLUDE module $NOSUCH\n"+
		"  at line 1 of MAIN.PLI\n    %include $nosuch;\n    ^" {
		t.Errorf("message:\n%s", got)
	}

	_, messages = include(&files{}, "%INCLUDE BROKEN;")
	if got := messages[0].Text; got != "can't search for the %INCLUDE module BROKEN: SYS$LIBRARY:PLISYSDEF.TLB is no text library" {
		t.Errorf("INCLLIBRARY's text: %s", got)
	}

	// With no opener, a %INCLUDE of a file or a module is fatal.
	var list diag.List

	Process([]*source.File{{Spec: "MAIN.PLI", Lines: []string{"%INCLUDE 'OK';"}}}, Options{}, &list)

	if m := list.Messages(); idents(m) != "INCLOPEN" || !strings.Contains(m[0].Text, "no %INCLUDE files can be read here") {
		t.Errorf("no opener: %v", m)
	}

	list = diag.List{}

	Process([]*source.File{{Spec: "MAIN.PLI", Lines: []string{"%INCLUDE $STSDEF;"}}}, Options{}, &list)

	if m := list.Messages(); idents(m) != "INCLLIBRARY" || !strings.Contains(m[0].Text, "no text libraries can be read here") {
		t.Errorf("no opener: %v", m)
	}
}

// TestIncludeModules checks %INCLUDE of text library modules: a module's
// tokens in the statement's place, its lines recorded after the including
// line, a module including a file and another module, the nesting limit
// counting modules and files together, and a module in a %IF not taken
// never asked for.
func TestIncludeModules(t *testing.T) {
	t.Parallel()

	fs := &files{
		lines: map[string][]string{"MORE.PLI": {"%INCLUDE INNER;"}},
		modules: map[string][]string{
			"$STSDEF": {"%REPLACE STS$K_SUCCESS BY 1;", "DECLARE STS$V_SUCCESS FIXED;"},
			"OUTER":   {"%INCLUDE 'MORE';"},
			"INNER":   {"X = STS$K_SUCCESS;"},
			"DEEP1":   {"%INCLUDE DEEP2;"},
			"DEEP2":   {"%INCLUDE DEEP3;"},
			"DEEP3":   {"%INCLUDE DEEP4;"},
			"DEEP4":   {"%INCLUDE DEEP5;"},
			"DEEP5":   {"FIVE = 5;"},
		},
	}

	out, messages := include(fs, "%include $stsdef; Y = STS$K_SUCCESS;", "%INCLUDE OUTER;")
	if len(messages) != 0 {
		t.Fatalf("messages: %v", messages)
	}

	if got := texts(out.Tokens); got != "DECLARE STS$V_SUCCESS FIXED ; Y = 1 ; X = 1 ;" {
		t.Errorf("tokens %q", got)
	}

	wantOrder := "MAIN.PLI:1/0 LIB.TLB($STSDEF):1/1 LIB.TLB($STSDEF):2/1 MAIN.PLI:2/0 LIB.TLB(OUTER):1/1 " +
		"MORE.PLI:1/2 LIB.TLB(INNER):1/3"
	if got := order(out.Lines); got != wantOrder {
		t.Errorf("lines in order\n%s\nwant\n%s", got, wantOrder)
	}

	_, messages = include(fs, "%INCLUDE DEEP1;")
	if idents(messages) != "INCLDEPTH" || messages[0].Pos.File != "LIB.TLB(DEEP4)" {
		t.Errorf("five deep: %v", messages)
	}

	fs.opened = nil

	out, messages = include(fs, "%IF 0 %THEN %INCLUDE $NOSUCH; Z = 1;")
	if len(messages) != 0 || len(fs.opened) != 0 || texts(out.Tokens) != "Z = 1 ;" {
		t.Errorf("not taken: %q, %v, opened %v", texts(out.Tokens), messages, fs.opened)
	}
}

// TestIncludeReadWhenReached checks that an included file is read only when
// its %INCLUDE is obeyed: its messages follow those of the file including
// it, and a %INCLUDE after a fatal message is never read.
func TestIncludeReadWhenReached(t *testing.T) {
	t.Parallel()

	fs := &files{lines: map[string][]string{"BAD.PLI": {"S = 'open"}, "OK.PLI": {"OK = 1;"}}}

	_, messages := include(fs, "X = 1TO;", "%INCLUDE 'BAD';")
	if got := idents(messages); got != "BADNUMBER,UNCLOSEDSTRING" {
		t.Errorf("messages in order: %s", got)
	}

	fs.opened = nil

	_, messages = include(fs, "%INCLUDE 'GONE';", "%INCLUDE 'OK';")
	if idents(messages) != "INCLOPEN" || len(fs.opened) != 0 {
		t.Errorf("after a fatal message: %v, opened %v", messages, fs.opened)
	}
}
