package console

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dclshell"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestAssignSymbol defines symbols with each operator and abbreviation,
// and rejects what it can't evaluate.
func TestAssignSymbol(t *testing.T) {
	t.Parallel()
	c := &Console{Interpreter: &dclshell.Interpreter{Shell: &dclshell.Shell{}}}

	for _, tc := range []struct{ name, op, text string }{
		{"DIR*ECTORY", ":==", " directory/size"},
		{"greet", "==", ` "Hello, ""World"""`},
		{"COUNT", "=", " 42"},
	} {
		if err := c.AssignSymbol(tc.name, tc.op, tc.text); err != nil {
			t.Fatalf("AssignSymbol(%q): %v", tc.name, err)
		}
	}

	for _, tc := range []struct{ word, value string }{
		{"DIR", "DIRECTORY/SIZE"},
		{"direc", "DIRECTORY/SIZE"},
		{"DIRECTORY", "DIRECTORY/SIZE"},
		{"GREET", `Hello, "World"`},
		{"COUNT", "42"},
	} {
		if v, ok := c.DCLSymbol(tc.word); !ok || v != tc.value {
			t.Errorf("DCLSymbol(%q) = %q, %v; want %q", tc.word, v, ok, tc.value)
		}
	}

	for _, word := range []string{"DI", "GREE", "DIRECTORYX"} {
		if v, ok := c.DCLSymbol(word); ok {
			t.Errorf("DCLSymbol(%q) = %q, want none", word, v)
		}
	}

	for _, tc := range []struct {
		name, op, text string
		code           uint32
	}{
		{"X", "=", " 12x", vmserrors.CLI_IVCHAR},
		{"X", "=", ` "a" "b"`, vmserrors.CLI_EXPSYN},
		{"X", "=", ` "a" b`, vmserrors.CLI_UNDSYM}, // the operand is read first
		{"A*B*C", ":=", "x", vmserrors.CLI_EXPSYN},
	} {
		err := c.AssignSymbol(tc.name, tc.op, tc.text)
		if !hasStatus(err, tc.code) {
			t.Errorf("AssignSymbol(%q %s %q) = %v, want code %#x", tc.name, tc.op, tc.text, err, tc.code)
		}
	}
}

// TestDispatch_dclSymbols assigns, uses, and deletes symbols through the
// dispatcher: an alias stands for its value, its value's first word isn't
// looked up again (so an alias of itself is an unknown verb, as VMS 7.3
// treats an alias of an alias), and DELETE/SYMBOL removes one.
func TestDispatch_dclSymbols(t *testing.T) {
	t.Parallel()
	c := newBootableConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))

	for _, line := range []string{"SD :== SET DEFAULT", "LOOP :== LOOP"} {
		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}

	if err := d.Dispatch("LOOP"); !hasStatus(err, vmserrors.CLI_IVVERB) {
		t.Errorf("LOOP = %v, want CLI_IVVERB", err)
	}

	if err := d.Dispatch("delete/symbol/global sd"); err != nil {
		t.Fatal(err)
	}

	if _, ok := c.DCLSymbol("SD"); ok {
		t.Error("SD is still defined")
	}

	if err := d.Dispatch("DELETE/SYMBOL SD"); !hasStatus(err, vmserrors.CLI_UNDSYM) {
		t.Errorf("deleting SD again = %v, want CLI_UNDSYM", err)
	}
}

// hasStatus reports whether err is a VMS error with status code.
func hasStatus(err error, code uint32) bool {
	var v vmserrors.VMSError

	return errors.As(err, &v) && v.Equals(code)
}

// dclSession is a console that runs commands through the console's
// dispatcher, and show runs one, returning its output.
func dclSession(t *testing.T) (*Dispatcher, func(string) string) {
	t.Helper()

	c := newBootableConsole(t)
	out := &bytes.Buffer{}
	c.Out = out
	d := NewDispatcher(c, loadEvaxGrammar(t))

	return d, func(line string) string {
		t.Helper()
		out.Reset()

		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}

		return out.String()
	}
}

// TestShowDCLSymbols shows symbols as DCL's SHOW SYMBOL does: "==" for a
// global symbol and "=" for a local one, the abbreviation's "*", a
// string's quotes doubled, and an integer in decimal, hex, and octal;
// those a wildcard matches, locals first, each table in name order; and
// one by any abbreviation it allows.
func TestShowDCLSymbols(t *testing.T) {
	t.Parallel()
	d, show := dclSession(t)

	if got := show("SHOW SYMBOL/ALL"); got != "" {
		t.Errorf("with none: %q", got)
	}

	for _, line := range []string{`FO*RTH :== $FORTH`, `say := "a ""b"" c"`, "N == 42", "NEG = -1"} {
		show(line)
	}

	all := `  NEG = -1   Hex = FFFFFFFF  Octal = 37777777777
  SAY = "a "b" c"
  $SEVERITY == "1"
  $STATUS == "%X00030001"
  FO*RTH == "$FORTH"
  N == 42   Hex = 0000002A  Octal = 00000000052
`
	// $STATUS and $SEVERITY are global symbols (dclstatus.go).
	if got := show("SHOW SYMBOL *"); got != all {
		t.Errorf("all:\n%s\nwant:\n%s", got, all)
	}

	if got, want := show("show symbol fo"), "  FO*RTH == \"$FORTH\"\n"; got != want {
		t.Errorf("by abbreviation: %q, want %q", got, want)
	}

	if got := show("SHOW SYMBOLS N*"); !strings.HasPrefix(got, "  NEG = -1") || strings.Count(got, "\n") != 2 {
		t.Errorf("wildcard: %q", got)
	}

	if got, want := show("SHOW SYMBOL/ALL"), "  NEG = -1   Hex = FFFFFFFF  Octal = 37777777777\n  SAY = \"a \"b\" c\"\n"; got != want {
		t.Errorf("/ALL (the local table): %q, want %q", got, want)
	}

	if got, want := show("SHOW SYMBOL/GLOBAL/ALL"), "  $SEVERITY == \"1\"\n  $STATUS == \"%X00030001\"\n  FO*RTH == \"$FORTH\"\n  N == 42   Hex = 0000002A  Octal = 00000000052\n"; got != want {
		t.Errorf("/GLOBAL/ALL: %q, want %q", got, want)
	}

	for line, code := range map[string]uint32{
		"SHOW SYMBOL NOSUCH":     vmserrors.CLI_UNDSYM,
		"SHOW SYMBOL NOSUCH*":    vmserrors.CLI_UNDSYM,
		"SHOW SYMBOL/LOCAL N":    vmserrors.CLI_UNDSYM,
		"SHOW SYMBOL/GLOBAL SAY": vmserrors.CLI_UNDSYM,
		"SHOW SYMBOL":            vmserrors.CLI_MISSINGPARAMETER,

		// The last of /LOCAL and /GLOBAL counts (testdata/dcl211's C09).
		"SHOW SYMBOL/GLOBAL/LOCAL N":   vmserrors.CLI_UNDSYM,
		"SHOW SYMBOL/LOCAL/GLOBAL SAY": vmserrors.CLI_UNDSYM,
	} {
		err := d.Dispatch(line)
		if code == 0 && err == nil || code != 0 && !hasStatus(err, code) {
			t.Errorf("%s: %v, want an error (%#x)", line, err, code)
		}
	}
}

// TestShowDCLSymbols_simh is SHOW SYMBOL as a VMS 7.3 system (a simh VAX
// session) shows its global symbols, and a local string symbol.
func TestShowDCLSymbols_simh(t *testing.T) {
	t.Parallel()
	_, show := dclSession(t)

	for _, line := range []string{
		`$RESTART == "FALSE"`,
		`$SEVERITY == "1"`,
		`$STATUS == "%X00030001"`,
		`REBOOT == "@SYS$SYSTEM:SHUTDOWN 0 SHUTDOWN YES NO LATER YES NONE"`,
		`SHUTDOWN == "@SYS$SYSTEM:SHUTDOWN 0 SHUTDOWN YES NO LATER NO NONE"`,
		`SHUTDOWN1 == "@SYS$SYSTEM:SHUTDOWN"`,
	} {
		// Typed, a line loses one "$" at its front (TypedCommand), so
		// the prompt's comes first and "$RESTART" stays the name.
		show("$ " + line)
	}

	want := `  $RESTART == "FALSE"
  $SEVERITY == "1"
  $STATUS == "%X00030001"
  REBOOT == "@SYS$SYSTEM:SHUTDOWN 0 SHUTDOWN YES NO LATER YES NONE"
  SHUTDOWN == "@SYS$SYSTEM:SHUTDOWN 0 SHUTDOWN YES NO LATER NO NONE"
  SHUTDOWN1 == "@SYS$SYSTEM:SHUTDOWN"
`
	if got := show("show sym *"); got != want {
		t.Errorf("show sym *:\n%s\nwant:\n%s", got, want)
	}

	// ":=" assigns the rest of the line as a string, digits or not.
	show("age := 55")

	if got, want := show("show sym/local age"), "  AGE = \"55\"\n"; got != want {
		t.Errorf("show sym/local age: %q, want %q", got, want)
	}

	if got, want := show("show sym shutdown"), "  SHUTDOWN == \"@SYS$SYSTEM:SHUTDOWN 0 SHUTDOWN YES NO LATER NO NONE\"\n"; got != want {
		t.Errorf("show sym shutdown: %q, want %q", got, want)
	}
}

// TestDCLSymbols_localAndGlobal keeps a local and a global symbol of the
// same name apart: the local one is found first, SHOW SYMBOL/GLOBAL and
// /LOCAL find each, and DELETE/SYMBOL deletes the local one unless told
// /GLOBAL; /ALL empties a table.
func TestDCLSymbols_localAndGlobal(t *testing.T) {
	t.Parallel()
	d, show := dclSession(t)

	show(`X = "local"`)
	show(`X == "global"`)
	show(`Y == 1`)

	if got, want := show("SHOW SYMBOL X"), "  X = \"local\"\n"; got != want {
		t.Errorf("SHOW SYMBOL X: %q, want %q", got, want)
	}

	if got, want := show("SHOW SYMBOL/GLOBAL X"), "  X == \"global\"\n"; got != want {
		t.Errorf("SHOW SYMBOL/GLOBAL X: %q, want %q", got, want)
	}

	show("DELETE/SYMBOL X")

	if got, want := show("SHOW SYMBOL X"), "  X == \"global\"\n"; got != want {
		t.Errorf("after DELETE/SYMBOL X: %q, want %q", got, want)
	}

	if err := d.Dispatch("DELETE/SYMBOL X"); !hasStatus(err, vmserrors.CLI_UNDSYM) {
		t.Errorf("DELETE/SYMBOL X with only a global X: %v, want CLI_UNDSYM", err)
	}

	show("DELETE/SYMBOL/GLOBAL/ALL")

	if err := d.Dispatch("SHOW SYMBOL X*"); !hasStatus(err, vmserrors.CLI_UNDSYM) {
		t.Errorf("SHOW SYMBOL X* after DELETE/SYMBOL/GLOBAL/ALL: %v, want CLI_UNDSYM", err)
	}

	// Of /LOCAL and /GLOBAL the last one counts (DCL Dictionary,
	// DELETE/SYMBOL).
	for _, line := range []string{"BOTH = 1", "BOTH == 2", "DELETE/SYMBOL/GLOBAL/LOCAL BOTH"} {
		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}

	if got := show("SHOW SYMBOL BOTH"); !strings.Contains(got, "BOTH == 2") {
		t.Errorf("after DELETE/SYMBOL/GLOBAL/LOCAL the global symbol is left: got %q", got)
	}

	if err := d.Dispatch("BOTH = 1"); err != nil {
		t.Fatal(err)
	}

	if err := d.Dispatch("DELETE/SYMBOL/LOCAL/GLOBAL BOTH"); err != nil {
		t.Errorf("DELETE/SYMBOL/LOCAL/GLOBAL: %v", err)
	}

	if got := show("SHOW SYMBOL BOTH"); !strings.Contains(got, "BOTH = 1") {
		t.Errorf("after DELETE/SYMBOL/LOCAL/GLOBAL the local symbol is left: got %q", got)
	}

	for line, code := range map[string]uint32{
		"DELETE/SYMBOL":         vmserrors.CLI_MISSINGPARAMETER,
		"DELETE/SYMBOL/ALL Y":   vmserrors.CLI_MAXPARM, // VMS 7.1, testdata/dcl211b's K26
		"DELETE/SYMBOL/BOGUS Y": vmserrors.CLI_EXPSYN,
	} {
		if err := d.Dispatch(line); !hasStatus(err, code) {
			t.Errorf("%s: %v, want %#x", line, err, code)
		}
	}
}

// TestDispatch_fieldAssignment: a symbol's field assigned in place, the
// DCL Dictionary's two forms: NAME[offset,size] := string (its example 4,
// FILE_NAME[0,2] := OL), padded with blanks or cut, and blanks before an
// offset past the end; NAME[bit,size] = value over a string (testdata/
// sel139's round 2, "CC[8,8] = 7"), over an integer, and over a symbol
// not yet defined; and a field out of range, INVRANGE.
func TestDispatch_fieldAssignment(t *testing.T) {
	t.Parallel()
	c := newBootableConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))

	steps := []struct{ line, symbol, want string }{
		{"FILE_NAME := MYFILE", "FILE_NAME", "MYFILE"},
		{"FILE_NAME[0,2]:= OL", "FILE_NAME", "OLFILE"},
		{`FILE_NAME[2,3] := "x"`, "FILE_NAME", "OLx  E"},
		{"FILE_NAME[8,1] := Z", "FILE_NAME", "OLx  E  Z"},
		{`CC = "A.B.C"`, "CC", "A.B.C"},
		{"CC[8,8] = 7", "CC", "A\x07B.C"},
		{"CC[40,8] = 127", "CC", "A\x07B.C\x7f"},
		{"N = 1", "N", "1"},
		{"N[4,4] = 15", "N", "241"},
		{"G == 3", "G", "3"},
		{"G[0,1] == 0", "G", "2"},
		{"NEW[0,8] = 65", "NEW", "A"},
		{"NEW[16,8] = %X42", "NEW", "A\x00B"},
	}

	for _, s := range steps {
		if err := d.Dispatch(s.line); err != nil {
			t.Errorf("%s: %v", s.line, err)

			continue
		}

		if v, _ := c.DCLSymbol(s.symbol); v != s.want {
			t.Errorf("%s: %s is %q, want %q", s.line, s.symbol, v, s.want)
		}
	}

	for _, line := range []string{"FILE_NAME[769,1] := X", "N[30,4] = 1", "CC[-1,8] = 1"} {
		if err := d.Dispatch(line); !hasStatus(err, vmserrors.CLI_INVRANGE) {
			t.Errorf("%s: %v, want INVRANGE", line, err)
		}
	}
}
