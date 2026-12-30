package message

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/message/section"
)

// compileText compiles one source given as text.
func compileText(text string) *Result {
	return Compile([]Source{{Name: "TEST", Spec: "TEST.MSG", Text: []byte(text)}})
}

// symbolValue finds a symbol of a result.
func symbolValue(r *Result, name string) (uint32, bool) {
	for _, s := range r.Symbols {
		if s.Name == name {
			return s.Value, true
		}
	}

	return 0, false
}

// TestExpressions checks the expression rules that govax chose where the
// probe's sources do not say: the order of the operators, the slash that is
// a division and the slash that starts a qualifier, and longword arithmetic.
func TestExpressions(t *testing.T) {
	t.Parallel()

	tests := map[string]uint32{
		"10-3-2":         5,          // subtraction runs left to right
		"2*3+4":          10,         // multiplication first, on either side
		"2+3*4":          14,         //
		"20/3/2":         3,          // division runs left to right and drops the remainder
		"-7/2":           0xFFFFFFFD, // toward zero
		"1@4+1":          17,         // the shift binds tighter than addition
		"3*1@2":          12,         // and than multiplication
		"-1@4":           0xFFFFFFF0, // a sign belongs to its operand
		"-16@-2":         0xFFFFFFFC, // a right shift keeps the sign
		"1@32":           0,          //
		"1@31":           0x80000000, //
		"-1@-40":         0xFFFFFFFF, //
		"^XFF+^O10+^D10": 273,        //
		"^xff":           255,        // the radix letter in lower case
		"^XFFFFFFFF":     0xFFFFFFFF, // a longword's worth of digits
		"((2))":          2,          //
		"+5":             5,          //
		"--5":            5,          //
		"2147483647+1":   0x80000000, // arithmetic wraps round
		"(4+4)/(1+1)":    4,          //
		"A+B":            3,          // symbols defined earlier in the source
	}

	for expression, want := range tests {
		r := compileText("\t.LITERAL A=1,B=2\n\t.LITERAL X=" + expression + "\n\t.FACILITY F,1\nM <m>/ERROR\n")
		if got, ok := symbolValue(r, "X"); !ok || got != want || !r.OK() {
			t.Errorf("%s = %08X (defined %v, status %08X), want %08X", expression, got, ok, r.Status, want)
		}
	}

	// A slash before a qualifier's name ends the number. Before anything
	// else it divides.
	r := compileText("\t.LITERAL PRE=2\n\t.FACILITY F,40/4 /PREFIX=P_\nM <m>/FAO_COUNT=6/3/USER_VALUE=8/PRE/ERROR\n")
	if v, _ := symbolValue(r, "F$_FACILITY"); v != 0x80A || !r.OK() {
		t.Errorf("facility 40/4 = %X, status %08X: %v", v, r.Status, r.Diagnostics)
	}

	if m := r.Section.Messages; len(m) != 1 || m[0].FAOCount != 2 || m[0].UserValue != 4 {
		t.Errorf("message %+v", m)
	}
}

// TestSyntaxErrors checks the word that each kind of mistake names. The
// probe has VMS's wording for a few (E17 to E23, E32). The rest follow the
// same rule: the word at which the statement stopped making sense.
func TestSyntaxErrors(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"\t.LITERAL X=1/0":                   "%MESSAGE-E-BADVALUE, illegal qualifier value",
		"\t.LITERAL X=(1+2":                  "%MESSAGE-F-SYNTAX, error parsing ''",
		"\t.LITERAL X=1+":                    "%MESSAGE-F-SYNTAX, error parsing ''",
		"\t.LITERAL X=1 2":                   "%MESSAGE-F-SYNTAX, error parsing '2'",
		"\t.LITERAL X=^X":                    "%MESSAGE-F-SYNTAX, error parsing '^X'",
		"\t.LITERAL X=^O8":                   "%MESSAGE-F-SYNTAX, error parsing '^O8'",
		"\t.LITERAL =5":                      "%MESSAGE-F-SYNTAX, error parsing '='",
		"\t.LITERAL X,X":                     "%MESSAGE-E-DUPSYM, duplicate symbol definition",
		"\t.SEVERITY S":                      "%MESSAGE-F-SYNTAX, error parsing 'S'", // SUCCESS or SEVERE
		"\t.SEVERITY":                        "%MESSAGE-F-SYNTAX, error parsing ''",
		"\t.SEVERITY ERROR extra":            "%MESSAGE-F-SYNTAX, error parsing 'EXTRA'",
		"\t.BASE -1":                         "%MESSAGE-E-BADVALUE, illegal qualifier value",
		"\t.E":                               "", // .END, the only directive with that letter
		"\t.":                                "%MESSAGE-F-SYNTAX, error parsing ''",
		"\t.TITLE":                           "%MESSAGE-F-SYNTAX, error parsing ''",
		"\t.IDENT 'open":                     "%MESSAGE-F-SYNTAX, error parsing '''",
		"\t.IDENT V1.0":                      "%MESSAGE-F-SYNTAX, error parsing '.'",
		"\t.FACILITY F,1 /PREFIX":            "%MESSAGE-F-SYNTAX, error parsing ''",
		"\t.FACILITY F,1 /PREFIX=ABCDEFGHIJ": "%MESSAGE-E-SYMTOOLNG, symbol name too long",
		"\t.FACILITY /SYSTEM":                "%MESSAGE-F-SYNTAX, error parsing ''",
		"\t.FACILITY F,-1":                   "%MESSAGE-E-BADVALUE, illegal qualifier value",
		"NAME":                               "%MESSAGE-F-SYNTAX, error parsing ''",
		"NAME <one> <two>/ERROR":             "%MESSAGE-F-SYNTAX, error parsing '<'",
		"NAME <text>/FAO_COUNT/ERROR":        "%MESSAGE-F-SYNTAX, error parsing '/'",
		"NAME <text>/USER_VALUE=-1/ERROR":    "%MESSAGE-E-BADVALUE, illegal qualifier value",
		"NAME <text>/E":                      "", // /ERROR
		"NAME <text>/S":                      "%MESSAGE-F-SYNTAX, error parsing 'S'",
		"NAME <text>/I/ERROR":                "%MESSAGE-F-SYNTAX, error parsing 'I'", // /IDENTIFICATION or /INFORMATIONAL
		"NAME <text>/ERROR )":                "%MESSAGE-F-SYNTAX, error parsing ')'",
		"<text>/ERROR":                       "%MESSAGE-F-SYNTAX, error parsing '<'",
		"NAME \"" + strings.Repeat("x", 257) + "\"/ERROR": "%MESSAGE-E-BADVALUE, illegal qualifier value",
	}

	for source, want := range tests {
		r := compileText(source + "\nGOOD <a good message>/ERROR\n")

		got := ""
		if len(r.Diagnostics) > 0 {
			got = r.Diagnostics[0].String()
		}

		if got != want || len(r.Diagnostics) > 1 {
			t.Errorf("%q:\n got %q (%d diagnostics)\nwant %q", source, got, len(r.Diagnostics), want)
		}

		// The statement after the mistake is still compiled.
		if _, ok := symbolValue(r, "GOOD"); !ok {
			t.Errorf("%q: the next statement was lost", source)
		}
	}
}

// TestFacilityRules checks the bits that .FACILITY's qualifiers control, and
// what .END and a second .FACILITY reset.
func TestFacilityRules(t *testing.T) {
	t.Parallel()

	r := compileText(strings.Join([]string{
		"\t.FACILITY /SYSTEM SYS 5",  // qualifiers first, and no comma
		"ONE <one>/WARNING",          // SYS$_ONE: the default prefix with /SYSTEM
		"\t.FACILITY SHR,0 /SHARED",  // facility 0 may be shared
		"TWO <two>/SUCCESS",          //
		"THREE <three>/INFO",         //
		"\t.FACILITY CUST,5",         // a customer's facility 5 is another number
		"\t.SEVERITY FATAL",          //
		"\t.BASE 7",                  //
		"FOUR <four>",                //
		"\t.FACILITY CUST,5",         // the same facility again: numbers from 1
		"FIVE <five>/SEVERE",         // and the severity is cancelled
		"\t.END",                     //
		"SIX <six>/ERROR",            // after .END: no facility, no prefix
		"\t.FACILITY /PREFIX:X$ P,9", // a colon for the equals sign
		"SEVEN <seven>/ERROR",        //
	}, "\n"))

	if !r.OK() {
		t.Fatalf("status %08X: %v", r.Status, r.Diagnostics)
	}

	want := []Symbol{
		{"SYS$_FACILITY", 0x005},
		{"SYS$_ONE", 0x00058008},
		{"SHR$_FACILITY", 0x000},
		{"SHR_TWO", 0x00000009},
		{"SHR_THREE", 0x00000013},
		{"CUST$_FACILITY", 0x805},
		{"CUST_FOUR", 0x0805803C},
		{"CUST_FIVE", 0x0805800C},
		{"SIX", 0x0000800A},
		{"P$_FACILITY", 0x809},
		{"X$SEVEN", 0x0809800A},
	}

	if len(r.Symbols) != len(want) {
		t.Fatalf("symbols %+v", r.Symbols)
	}

	for i, w := range want {
		if r.Symbols[i] != w {
			t.Errorf("symbol %d: got %s = %08X, want %s = %08X", i, r.Symbols[i].Name, r.Symbols[i].Value, w.Name, w.Value)
		}
	}

	// One row for each facility number, under its first name.
	wantFacilities := []section.Facility{{Number: 0x005, Name: "SYS"}, {Number: 0, Name: "SHR"}, {Number: 0x805, Name: "CUST"}, {Number: 0x809, Name: "P"}}
	if len(r.Section.Facilities) != len(wantFacilities) {
		t.Fatalf("facilities %+v", r.Section.Facilities)
	}

	for i, w := range wantFacilities {
		if r.Section.Facilities[i] != w {
			t.Errorf("facility %d: got %+v, want %+v", i, r.Section.Facilities[i], w)
		}
	}
}

// TestSourceForms checks forms of a source file that the probe does not
// have: no line feed at the end, carriage returns, an empty file, several
// files, and a hyphen that is not a continuation.
func TestSourceForms(t *testing.T) {
	t.Parallel()

	// Carriage returns before the line feeds, no line feed at the end, a
	// statement continued by a hyphen, and a hyphen in a comment, which
	// continues nothing.
	r := compileText("\t.FACILITY F,1\r\nM <m>/ERROR\r\n\t.LITERAL A=5,-\r\n\t\tB=5 - 2 ! a comment -\r\n\t.END")
	if !r.OK() {
		t.Fatalf("status %08X: %v", r.Status, r.Diagnostics)
	}

	if a, _ := symbolValue(r, "A"); a != 5 {
		t.Errorf("A = %d, want 5", a)
	}

	if b, _ := symbolValue(r, "B"); b != 3 {
		t.Errorf("B = %d, want 3", b)
	}

	if len(r.Lines) != 5 || len(r.Statements) != 4 || r.Statements[2].First != 2 || r.Statements[2].Last != 3 {
		t.Errorf("%d lines in %d statements: %+v", len(r.Lines), len(r.Statements), r.Statements)
	}

	// An empty file and a file of one blank line define nothing.
	for _, text := range []string{"", "\n", "   \n! only a comment\n"} {
		r := compileText(text)
		if !r.NoMessages || r.Status != StatusNoMessages || len(r.Diagnostics) != 0 {
			t.Errorf("%q: NoMessages %v, status %08X", text, r.NoMessages, r.Status)
		}
	}

	// Two files are one compilation: the second sees the first's
	// facility, and its lines are numbered on from the first's.
	r = Compile([]Source{
		{Name: "ONE", Text: []byte("\t.FACILITY F,1\n\t.SEVERITY ERROR\n")},
		{Name: "TWO", Text: []byte("M <m>\nN <n>/BOGUS\n")},
	})

	if v, _ := symbolValue(r, "F_M"); v != 0x0801800A {
		t.Errorf("F_M = %08X", v)
	}

	if len(r.Diagnostics) != 1 || r.Diagnostics[0].Line != 4 || r.Lines[3].Source != 1 {
		t.Errorf("diagnostics %+v", r.Diagnostics)
	}
}

// TestListingOfContinuation checks the listing of a continued statement
// with a diagnostic on its second line: the first line is shown before the
// line in error.
func TestListingOfContinuation(t *testing.T) {
	t.Parallel()

	r := compileText("\t.FACILITY F,1\nM <m>-\n\t/BOGUS\nN <n>/ERROR\n")

	want := []string{
		"                         00000801     1 \t.FACILITY F,1",
		"                                      2 M <m>-",
		"                                      3 \t/BOGUS",
		"                                         !",
		"%MESSAGE-F-SYNTAX, error parsing 'BOGUS'",
		"                         0801800A     4 N <n>/ERROR",
	}

	// The marker is under the word, whose column is 9 once the tab is
	// expanded.
	want[3] = strings.Repeat(" ", 40+9) + "!"

	got := r.listingBody()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("listing:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// FuzzCompile gives the compiler arbitrary text. It must never panic, the
// listing must be writable, and a source that it accepts must make a
// section that can be written.
func FuzzCompile(f *testing.F) {
	for _, name := range []string{"ma", "mf", "mt", "e17", "e21", "e26", "e36", "e39"} {
		f.Add(probeSources(f, name)[0].Text)
	}

	f.Add([]byte("\t.LITERAL X=((((((1@-3)/0-\n"))

	f.Fuzz(func(t *testing.T, text []byte) {
		r := Compile([]Source{{Name: "FUZZ", Text: text}})

		r.listingBody()
		r.Summary()

		for _, d := range r.Diagnostics {
			if d.Line < 1 || d.Line > len(r.Lines) || d.Column < 0 {
				t.Fatalf("diagnostic at line %d of %d, column %d", d.Line, len(r.Lines), d.Column)
			}

			if d.Ident() == "" {
				t.Fatalf("diagnostic with status %08X", d.Status)
			}
		}

		// Every line belongs to one statement, in order.
		next := 0
		for _, s := range r.Statements {
			if s.First != next || s.Last < s.First {
				t.Fatalf("statement %+v after line %d", s, next)
			}

			next = s.Last + 1
		}

		if next != len(r.Lines) {
			t.Fatalf("the statements end at line %d of %d", next, len(r.Lines))
		}

		if r.OK() {
			if _, err := r.Section.Bytes(); err != nil {
				t.Fatalf("an accepted source's section: %v", err)
			}
		}
	})
}
