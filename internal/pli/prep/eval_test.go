package prep

import (
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/source"
)

// compiledAt is the compilation time the tests give DATE() and TIME().
var compiledAt = time.Date(2026, time.November, 30, 14, 5, 9, 870_000_000, time.UTC)

// run runs lines through the preprocessor and returns what it left: the
// program text's tokens, each preprocessor variable's value (as a constant
// would be written, value.String), and the messages' identifiers.
func run(lines ...string) (tokens string, vars map[string]string, idents string) {
	var messages diag.List

	p := newPreprocessor([]*source.File{{Spec: "T.PLI", Lines: lines}}, Options{Compiled: compiledAt}, &messages)
	p.run()

	vars = map[string]string{}
	for name, v := range p.globals.vars {
		vars[name] = v.value.String()
	}

	var list []string
	for _, m := range messages.Messages() {
		list = append(list, m.Ident)
	}

	return texts(p.out), vars, strings.Join(list, ",")
}

// valueAfter is a variable's value after running lines, and the messages.
func valueAfter(t *testing.T, name string, lines ...string) (string, string) {
	t.Helper()

	_, vars, idents := run(lines...)

	return vars[name], idents
}

// TestDeclare checks %DECLARE: the types, their initial values, factoring,
// and the mistakes.
func TestDeclare(t *testing.T) {
	t.Parallel()

	_, vars, idents := run(
		"%DECLARE A, B FIXED, C CHARACTER, D CHAR, E BIT;",
		"%DCL (F, G) CHARACTER, K;",
		"%DCL (H, (I, J) BIT) CHARACTER;",
		"X = 1;")

	want := map[string]string{
		"A": "0", "B": "0", "C": "''", "D": "''", "E": "'" + strings.Repeat("0", 31) + "'B",
		"F": "''", "G": "''", "K": "0",
	}

	if idents != "PREPATTR" {
		// (I, J) BIT inside a list given CHARACTER: the one conflict,
		// which declares nothing of its statement.
		t.Errorf("messages %s, want PREPATTR", idents)
	}

	for name, v := range want {
		if vars[name] != v {
			t.Errorf("%s = %s, want %s", name, vars[name], v)
		}
	}

	if _, ok := vars["H"]; ok {
		t.Errorf("a statement with a mistake declared H")
	}

	cases := []struct {
		lines  []string
		idents string
	}{
		{[]string{"%DECLARE A FIXED(5);"}, "PREPATTR"},
		{[]string{"%DECLARE A CHARACTER(10);"}, "PREPATTR"},
		{[]string{"%DECLARE A DECIMAL;"}, "PREPATTR"},
		{[]string{"%DECLARE A FIXED BIT;"}, "PREPATTR"},
		{[]string{"%DECLARE A B;"}, "PREPATTR"},
		{[]string{"%DECLARE A; %DECLARE A CHARACTER;"}, "PREPDUP"},
		{[]string{"%DECLARE (A, A);"}, "PREPDUP"},
		{[]string{"%REPLACE A BY 1; %DECLARE A;"}, "PREPREPLACE"},
		{[]string{"%DECLARE A; %REPLACE A BY 1;"}, "PREPREPLACE"},
		{[]string{"%DECLARE ;"}, "EXPECTED"},
		{[]string{"%DECLARE (A, B;"}, "EXPECTED"},
		{[]string{"%DECLARE A,;"}, "EXPECTED"},
		{[]string{"%DECLARE A"}, "EXPECTED"},
	}

	for _, c := range cases {
		if _, _, idents := run(c.lines...); idents != c.idents {
			t.Errorf("%q: messages %s, want %s", c.lines, idents, c.idents)
		}
	}
}

// TestAssignment checks %assignment, the arithmetic, and conversion to the
// target's type.
func TestAssignment(t *testing.T) {
	t.Parallel()

	declarations := "%DECLARE N FIXED, S CHARACTER, B BIT;"

	cases := []struct {
		target, expr string
		want         string
		idents       string
	}{
		// FIXED DECIMAL(10,0) arithmetic, Table 12-2's priorities.
		{"N", "2 + 3 * 4", "14", ""},
		{"N", "(2 + 3) * 4", "20", ""},
		{"N", "7 / 2", "3", ""},
		{"N", "-7 / 2", "-3", ""},
		{"N", "-2 ** 2", "-4", ""},
		{"N", "2 ** 3 ** 2", "512", ""},
		{"N", "10 ** 9", "1000000000", ""},
		{"N", "(-1) ** 9999999999", "-1", ""},
		{"N", "2.9", "2", ""},
		{"N", "1.5E1", "15", ""},
		{"N", "9999999999", "9999999999", ""},
		{"N", "9999999999 + 1", "0", "FIXEDOVERFLOW"},
		{"N", "10 ** 10", "0", "FIXEDOVERFLOW"},
		{"N", "2 ** 100", "0", "FIXEDOVERFLOW"},
		{"N", "12345678901", "0", "FIXEDOVERFLOW"},
		{"N", "1 / 0", "0", "ZERODIVIDE"},
		{"N", "2 ** -1", "0", "PREPPOWER"},
		{"N", "0 ** 0", "0", "PREPPOWER"},
		{"N", "101B", "0", "NOBINCONST"},

		// Conversions to FIXED.
		{"N", "'  42 '", "42", ""},
		{"N", "'-3.7'", "-3", ""},
		{"N", "''", "0", ""},
		{"N", "'ABC'", "0", "CONVERSION"},
		{"N", "'101'B", "5", ""},
		{"N", "'1'B + 1", "2", ""},

		// Conversions to CHARACTER: 13 characters for a FIXED value.
		{"S", "5", "'            5'", ""},
		{"S", "'X' || -5", "'X           -5'", ""},
		{"S", "'101'B", "'101'", ""},
		{"S", "(2)'AB' || 'C'", "'ABABC'", ""},
		{"S", "'IT''S'", "'IT''S'", ""},

		// Conversions to BIT(31), padded with zeros on the right.
		{"B", "'1'B", "'1" + strings.Repeat("0", 30) + "'B", ""},
		{"B", "5", "'" + strings.Repeat("0", 28) + "101'B", ""},
		{"B", "'011'", "'011" + strings.Repeat("0", 28) + "'B", ""},
		{"B", "'012'", "'" + strings.Repeat("0", 31) + "'B", "CONVERSION"},

		// Comparisons: numbers if either is FIXED, else strings, padded.
		{"N", "'10' = 10", "1", ""},
		{"N", "'A' < 'B'", "1", ""},
		{"N", "'AB' = 'AB  '", "1", ""},
		{"N", "'1'B = '100'B", "1", ""},
		{"N", "'ABC' ^= 'ABC'", "0", ""},
		{"N", "3 ^> 3", "1", ""},
		{"N", "2 ^< 3", "0", ""},
		{"N", "3 >= 4", "0", ""},

		// The logical operators, on bit strings.
		{"N", "'1100'B & '1010'B", "8", ""},
		{"N", "'1100'B | '1010'B", "14", ""},
		{"N", "^'0101'B", "10", ""},
		{"N", "1 < 2 & 3 < 2", "0", ""},
		{"N", "1 < 2 | 3 < 2", "1", ""},
		{"S", "'1'B || '0'B", "'10'", ""},

		// %REPLACE names stand for their constants.
		{"N", "TEN * 2", "20", ""},
		{"N", "LOW ** 2", "25", ""},

		// Mistakes.
		{"N", "UNKNOWN + 1", "0", "PREPUNDECL"},
		{"N", "S.X", "0", "PREPEXPR"},
		{"N", "1 2", "0", "EXPECTED"},
		{"N", "", "0", "EXPECTED"},
		{"N", "N(1)", "0", "PREPNOTFUNC"},
		{"N", "F(1)", "0", "PREPUNDECL"},
	}

	for _, c := range cases {
		lines := []string{"%REPLACE TEN BY 10; %REPLACE LOW BY -5;", declarations, "%" + c.target + " = " + c.expr + ";"}

		got, idents := valueAfter(t, c.target, lines...)
		if got != c.want {
			t.Errorf("%s = %s: got %s, want %s", c.target, c.expr, got, c.want)
		}

		if idents != c.idents {
			t.Errorf("%s = %s: messages %s, want %s", c.target, c.expr, idents, c.idents)
		}
	}
}

// TestTruncation checks PREPTRUNC.
func TestTruncation(t *testing.T) {
	t.Parallel()

	s, idents := valueAfter(t, "S", "%DECLARE S CHARACTER;", "%S = COPY('AB', 200);")
	if s != "'"+strings.Repeat("AB", 127)+"A'" || idents != "PREPTRUNC" {
		t.Errorf("S = %s, messages %s", s, idents)
	}

	b, idents := valueAfter(t, "B", "%DECLARE B BIT;", "%B = COPY('1'B, 40);")
	if b != "'"+strings.Repeat("1", 31)+"'B" || idents != "PREPTRUNC" {
		t.Errorf("B = %s, messages %s", b, idents)
	}

	if _, idents := valueAfter(t, "S", "%DECLARE S CHARACTER;", "%S = COPY('A', 255);"); idents != "" {
		t.Errorf("255 characters: messages %s", idents)
	}

	if _, idents := valueAfter(t, "S", "%DECLARE S CHARACTER;", "%S = COPY('AB', 20000);"); idents != "PREPLONG" {
		t.Errorf("40000 characters: messages %s", idents)
	}
}

// TestBuiltins checks Table 20-2's built-in functions.
func TestBuiltins(t *testing.T) {
	t.Parallel()

	cases := []struct {
		expr, want, idents string
	}{
		{"ABS(-5)", "5", ""},
		{"MAX(3, 7)", "7", ""},
		{"MIN(3, 7)", "3", ""},
		{"MOD(7, 3)", "1", ""},
		{"MOD(-1, 3)", "2", ""},
		{"MOD(1, -3)", "-2", ""},
		{"MOD(7, 0)", "7", ""},
		{"SIGN(-9)", "-1", ""},
		{"SIGN(0)", "0", ""},
		{"COPY('12', 3)", "'121212'", ""},
		{"COPY('1'B, 2) || ''", "'11'", ""},
		{"COPY('A', -1)", "''", "PREPARGVALUE"},
		{"INDEX('ABCDEF', 'DEF')", "4", ""},
		{"INDEX('ABC', '')", "0", ""},
		{"INDEX('0110'B, '11'B)", "2", ""},
		{"LENGTH('ABC')", "3", ""},
		{"LENGTH(5)", "13", ""},
		{"LENGTH('0101'B)", "4", ""},
		{"SEARCH('ABCDEFGHIJ', 'FIND')", "4", ""},
		{"SEARCH('ABSCAM', 'ABCDEFGHIJ')", "1", ""},
		{"SEARCH('XYZ', 'ABC')", "0", ""},
		{"VERIFY('HOW MUCH IS 1', 'ABCDEFGHIJKLMNOPQRSTUVWXYZ ')", "13", ""},
		{"VERIFY('ALL', 'AL')", "0", ""},
		{"SUBSTR('ISAK DINESEN', 6)", "'DINESEN'", ""},
		{"SUBSTR('ABCDE', 2, 3)", "'BCD'", ""},
		{"SUBSTR('ABC', 4)", "''", ""},
		{"SUBSTR('ABC', 5)", "''", "PREPSUBSTR"},
		{"SUBSTR('ABC', 2, 3)", "''", "PREPSUBSTR"},
		{"SUBSTR('ABC', 0, 1)", "''", "PREPSUBSTR"},
		{"SUBSTR('0110'B, 2, 2) || ''", "'11'", ""},
		{"TRANSLATE('1 2', '0', ' ')", "'102'", ""},
		{"TRANSLATE('BFFLZFBUB', 'E', 'F')", "'BEELZEBUB'", ""},
		{"TRANSLATE('ABC', 'X', 'AB')", "'X C'", ""},
		{"TRIM('  AB  ')", "'AB'", ""},
		{"TRIM('XXABYY', 'X', 'Y')", "'AB'", ""},
		{"TRIM('XXAB', '', 'B')", "'XXA'", ""},
		{"TRIM('AB', 'A')", "''", "PREPARGS"},
		{"TRIM(5)", "'5'", ""},
		{"BYTE(65)", "'A'", ""},
		{"BYTE(193)", "'A'", ""},
		{"BYTE(-1)", "''", "PREPARGVALUE"},
		{"RANK('A')", "65", ""},
		{"RANK('AB')", "''", "PREPARGVALUE"},
		{"DATE()", "'261130'", ""},
		{"TIME()", "'14050987'", ""},
		{"DATE", "''", "PREPBARE"},
		{"DATE(1)", "''", "PREPARGS"},
		{"ABS()", "''", "PREPARGS"},
		{"LINE()", "''", "NOTIMPL"},
		{"VARIANT()", "''", "NOTIMPL"},
		{"ABS(*)", "''", "PREPEXPR"},
	}

	for _, c := range cases {
		got, idents := valueAfter(t, "S", "%DECLARE S CHARACTER;", "%S = TRIM("+c.expr+");")

		want := c.want
		if want != "''" && !strings.HasPrefix(want, "'") {
			want = "'" + want + "'"
		}

		if got != want {
			t.Errorf("%s: got %s, want %s", c.expr, got, want)
		}

		if idents != c.idents {
			t.Errorf("%s: messages %s, want %s", c.expr, idents, c.idents)
		}
	}

	// A variable of a built-in's name hides it.
	if _, idents := valueAfter(t, "INDEX", "%DECLARE INDEX;", "%INDEX = INDEX('AB', 'B');"); idents != "PREPNOTFUNC" {
		t.Errorf("a variable named INDEX: messages %s", idents)
	}
}

// TestStatements checks how % statements are told apart, and what is left
// of the program text.
func TestStatements(t *testing.T) {
	t.Parallel()

	cases := []struct {
		lines          []string
		tokens, idents string
	}{
		// Preprocessor statements leave nothing in the program text.
		{[]string{"%DECLARE N; %N = 2; X = 1;"}, "X = 1 ;", ""},
		// A name then = is an assignment, whatever the name.
		{[]string{"%DECLARE DO; %DO = 1;"}, "", ""},
		{[]string{"%DO = 1;"}, "", "PREPUNDECL"},
		// A word that begins no statement.
		{[]string{"%FOO X; Y = 1;"}, "Y = 1 ;", "PREPSTMT"},
		// A labeled statement, and the later subtasks' statements.
		{[]string{"%L: DECLARE N;"}, "", ""},
		{[]string{"%DEACT N;"}, "", "NOTIMPL"},
		// An active variable in program text: not replaced yet, reported
		// once.
		{[]string{"%DECLARE N; X = N + N;"}, "X = N + N ;", "NOTIMPL"},
		// A failing statement assigns nothing, and the next one runs.
		{[]string{"%DECLARE N; %N = 1 / 0; %N = 3; X = 1;"}, "X = 1 ;", "ZERODIVIDE"},
	}

	for _, c := range cases {
		tokens, _, idents := run(c.lines...)

		if tokens != c.tokens {
			t.Errorf("%q: tokens %q, want %q", c.lines, tokens, c.tokens)
		}

		if idents != c.idents {
			t.Errorf("%q: messages %s, want %s", c.lines, idents, c.idents)
		}
	}

	if n, _ := valueAfter(t, "N", "%DECLARE N; %N = 1 / 0; %N = N + 3;"); n != "3" {
		t.Errorf("after a failed assignment, N = %s", n)
	}
}

// TestMessagesPoint checks where the evaluator's messages point.
func TestMessagesPoint(t *testing.T) {
	t.Parallel()

	var messages diag.List

	Process([]*source.File{{Spec: "T.PLI", Lines: []string{"%DECLARE N;", "%N = 1 + 2 / 0;"}}}, Options{}, &messages)

	m := messages.Messages()
	if len(m) != 1 || m[0].String() != "%PLIG-E-ZERODIVIDE, the preprocessor divides by zero here (ZERODIVIDE)\n"+
		"  at line 2 of T.PLI\n  %N = 1 + 2 / 0;\n             ^" {
		t.Errorf("messages %q", m[0].String())
	}
}
