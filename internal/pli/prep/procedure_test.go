package prep

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// procedureCase is lines run through the pass, and the tokens and messages
// they should give.
type procedureCase struct {
	lines          []string
	tokens, idents string
}

// checkCases runs each case and reports what differs.
func checkCases(t *testing.T, cases []procedureCase) {
	t.Helper()

	for _, c := range cases {
		tokens, _, idents := run(c.lines...)

		if tokens != c.tokens {
			t.Errorf("%q: tokens %q, want %q", c.lines, tokens, c.tokens)
		}

		if idents != c.idents {
			t.Errorf("%q: messages %s, want %s", c.lines, idents, c.idents)
		}
	}
}

// fib is the 1983 manual's Fibonacci procedure (20.2.3.18), with no % in
// its body but the first.
var fib = []string{
	"%F: PROCEDURE(X) RETURNS(FIXED);",
	"   DECLARE X FIXED;",
	"   IF (X <= 1)",
	"   THEN RETURN (1);",
	"   ELSE RETURN (F(X-1) + F(X-2));",
	"END; /* End Preprocessor Procedure */",
}

// lines joins lists of lines.
func lines(lists ...[]string) []string {
	var all []string
	for _, l := range lists {
		all = append(all, l...)
	}

	return all
}

// TestProcedureCalls checks procedures called from preprocessor
// statements: the manual's examples, parameters, scope, and RETURN.
func TestProcedureCalls(t *testing.T) {
	t.Parallel()

	checkCases(t, []procedureCase{
		// 20.2.3.18's A1 returns 12; a definition puts nothing in the
		// program, and the text goes on after its END.
		{[]string{
			"X = 1; %A1: PROCEDURE RETURNS (FIXED);",
			"DECLARE (A,B,C) FIXED; A = 2; B = 10; C = A + B; RETURN (C);",
			"END; Y = 2; %DCL N; %N = A1(); Z = N;",
		}, "X = 1 ; Y = 2 ; Z = 12 ;", ""},
		// A procedure named with no list is called with no arguments.
		{[]string{"%P: PROC RETURNS(CHAR); RETURN ('AB'); %END; %DCL T CHAR; %T = P || P; X = T;"}, "X = ABAB ;", ""},
		// The Fibonacci example: recursion, IF and a bare ELSE in a body.
		{lines(fib, []string{
			"%DECLARE Y FIXED;",
			"%Y = F(10); PUT LIST(Y);",
			"%Y = F(11); PUT LIST(Y);",
			"%Y = F(12); PUT LIST(Y);",
			"%DEACTIVATE Y; PUT LIST(Y);",
		}), "PUT LIST ( 89 ) ; PUT LIST ( 144 ) ; PUT LIST ( 233 ) ; PUT LIST ( Y ) ;", ""},
		// Arguments converted to the parameters' types; a parameter the
		// body doesn't declare is CHARACTER (the review's question 9).
		{[]string{
			"%P: PROC(A, B) RETURNS(FIXED); DCL A FIXED; RETURN (A * 2 + LENGTH(B)); END;",
			"%DCL N; %N = P('21', 5); X = N;",
		}, "X = 55 ;", ""},
		{[]string{"%P: PROC(A) RETURNS(FIXED); DCL A FIXED; RETURN (A); END; %DCL N; %N = P('X');"}, "", "CONVERSION"},
		// Too few arguments leave initial values, too many are ignored.
		{[]string{
			"%P: PROC(A, B, C) RETURNS(CHAR); DCL A FIXED, C BIT; RETURN (A || '/' || B || '/' || C); END;",
			"%DCL T CHAR; %T = '''' || P() || ''''; X = T; %T = '''' || P(1,'X',1,2,3) || ''''; Y = T;",
		}, "X = '            0//0000000000000000000000000000000' ; Y = '            1/X/0000000000000000000000000000001' ;", ""},
		// A procedure's value is converted to RETURNS's type, and cut.
		{[]string{"%P: PROC RETURNS(CHAR); RETURN (5); END; %DCL T CHAR; %T = '<' || P || '>'; X = T;"}, "X = < 5 > ;", ""},
		{[]string{"%P: PROC RETURNS(CHAR); RETURN (COPY('A', 300)); END; %DCL N; %N = LENGTH(P);"}, "", "PREPTRUNC"},
		{[]string{"%P: PROC RETURNS(FIXED); RETURN ('Q'); END; %DCL N; %N = 1; %N = P; X = N;"}, "X = 1 ;", "CONVERSION"},
		// Locals are the procedure's own; a call starts them afresh.
		{[]string{
			"%P: PROC RETURNS(FIXED); DCL K; K = K + 1; RETURN (K); END;",
			"%DCL N; %N = P + P; X = N;",
		}, "X = 2 ;", ""},
		// A procedure can't use a variable declared outside it (20.2.3.18,
		// the review's question 4), but calls other procedures.
		{[]string{"%DCL G; %P: PROC RETURNS(FIXED); RETURN (G); END; %DCL N; %N = P;"}, "", "PREPUNDECL"},
		{[]string{
			"%Q: PROC(X) RETURNS(FIXED); DCL X FIXED; RETURN (X + 1); END;",
			"%P: PROC RETURNS(FIXED); RETURN (Q(Q(1))); END; %DCL N; %N = P; X = N;",
		}, "X = 3 ;", ""},
		// A %REPLACE name is its constant in a body too.
		{[]string{"%REPLACE TEN BY 10; %P: PROC RETURNS(FIXED); RETURN (TEN); END; %DCL N; %N = P; X = N;"}, "X = 10 ;", ""},
		// Groups, labels, and a forward GOTO in a body.
		{[]string{
			"%P: PROC(A) RETURNS(FIXED); DCL A FIXED;",
			"  IF A > 0 THEN DO; A = A * 10; GOTO OUT; END; A = -1;",
			"  OUT: RETURN (A); END;",
			"%DCL N; %N = P(4); X = N; %N = P(0); Y = N;",
		}, "X = 40 ; Y = - 1 ;", ""},
		{[]string{"%P: PROC RETURNS(FIXED); L: ; GOTO L; RETURN (1); END; %DCL N; %N = P;"}, "", "PREPGOTO,PREPNORETURN"},
		// A body's statements may keep their %.
		{[]string{"%P: PROC RETURNS(FIXED); %DCL K; %K = 7; %RETURN (K); %END; %DCL N; %N = P; X = N;"}, "X = 7 ;", ""},
		// A failing RETURN fails the statement that called.
		{[]string{"%P: PROC RETURNS(FIXED); RETURN (1/0); END; %DCL N; %N = 3; %N = P; X = N;"}, "X = 3 ;", "ZERODIVIDE"},
		// No RETURN: PREPNORETURN, and the type's initial value.
		{[]string{"%P: PROC RETURNS(FIXED); DCL K; END; %DCL N; %N = 3; %N = P; X = N;"}, "X = 0 ;", "PREPNORETURN"},
		// A parameter's DECLARE is no second declaration; a second one is.
		{[]string{"%P: PROC(A) RETURNS(FIXED); DCL A; DCL A; RETURN (A); END; %DCL N; %N = P(1);"}, "", "PREPDUP"},
	})
}

// TestProcedureDefinitions checks definitions and their mistakes.
func TestProcedureDefinitions(t *testing.T) {
	t.Parallel()

	checkCases(t, []procedureCase{
		// RETURNS is required, its type one of the three.
		{[]string{"%P: PROC; RETURN (1); END; X = 1;"}, "X = 1 ;", "PREPRETURNS"},
		{[]string{"%P: PROC RETURNS(FLOAT); RETURN (1); END; X = 1;"}, "X = 1 ;", "PREPRETURNS"},
		// STATEMENT and RETURNS in either order.
		{[]string{"%P: PROC RETURNS(CHAR) STATEMENT; RETURN ('Y'); END; X = P;"}, "X = Y", ""},
		// A procedure is named by its label.
		{[]string{"%PROCEDURE RETURNS(FIXED); RETURN (1); END; X = 1;"}, "X = 1 ;", "PREPPROCNAME"},
		// Parameters are names, given once.
		{[]string{"%P: PROC(A, A) RETURNS(FIXED); RETURN (1); END; X = 1;"}, "X = 1 ;", "PREPDUP"},
		{[]string{"%P: PROC(A, 5) RETURNS(FIXED); RETURN (1); END; X = 1;"}, "X = 1 ;", "EXPECTED"},
		// A second definition, or a variable's or %REPLACE name's name.
		{[]string{"%P: PROC RETURNS(FIXED); RETURN (1); END; %P: PROC RETURNS(FIXED); RETURN (2); END; %DCL N; %N = P; X = N;"},
			"X = 1 ;", "PREPDUP"},
		{[]string{"%DCL P; %P: PROC RETURNS(FIXED); RETURN (1); END; X = 1;"}, "X = 1 ;", "PREPDUP"},
		{[]string{"%REPLACE P BY 3; %P: PROC RETURNS(FIXED); RETURN (1); END; X = P;"}, "X = 3 ;", "PREPREPLACE"},
		{[]string{"%P: PROC RETURNS(FIXED); RETURN (1); END; %REPLACE P BY 3;"}, "", "PREPREPLACE"},
		{[]string{"%P: PROC RETURNS(FIXED); RETURN (1); END; %DCL P;"}, "", "PREPDUP"},
		// A body's END matches its groups.
		{[]string{"%P: PROC RETURNS(FIXED); IF 1 THEN DO; RETURN (1); END; ELSE DO; END; RETURN (2); END; X = P;"},
			"X = 1 ;", ""},
		// Statements a body can't hold, a definition inside one, and a body
		// the text ends in.
		{[]string{"%P: PROC RETURNS(FIXED); %INCLUDE 'X'; REPLACE Q BY 1; PAGE; RETURN (1); END; X = P;"},
			"X = 1 ;", "PREPINPROC,PREPINPROC,PREPINPROC"},
		{[]string{"%P: PROC RETURNS(FIXED); Q: PROC RETURNS(FIXED); RETURN (2); END; RETURN (1); END; X = P;"},
			"X = 1 ;", "PREPNEST"},
		{[]string{"%P: PROC RETURNS(FIXED); RETURN (1); X = 1;"}, "", "PREPOPEN"},
		// RETURN stands only in a procedure.
		{[]string{"%RETURN (1); X = 1;"}, "X = 1 ;", "PREPRETURN"},
		// Text passed over skips a definition whole, which isn't made.
		{[]string{"%IF 0 %THEN %DO; %P: PROC RETURNS(FIXED); X = 1; RETURN (1); END; %END; Y = P;"}, "Y = P ;", ""},
		{[]string{"%GOTO L; %P: PROC RETURNS(FIXED); L: RETURN (1); END; %L: ; X = P;"}, "X = P ;", ""},
		// A %GOTO may reach a definition's label, which defines it.
		{[]string{"%GOTO P; X = 1; %P: PROC RETURNS(FIXED); RETURN (5); END; Y = P;"}, "Y = 5 ;", ""},
	})
}

// TestProcedureInvocation checks procedures invoked from program text.
func TestProcedureInvocation(t *testing.T) {
	t.Parallel()

	id := "%ID: PROC(A) RETURNS(CHAR); RETURN (A); END;"
	quote := "%SHOW: PROC(A, B) RETURNS(CHAR); RETURN ('''' || A || '|' || B || ''''); END;"

	checkCases(t, []procedureCase{
		// Arguments are text, delimited outside balanced parentheses
		// (20.2.3.18's (Q(E,D), XYZ)), with their blanks.
		{[]string{quote, "X = SHOW(Q(E,D), XYZ);"}, "X = 'Q(E,D)| XYZ' ;", ""},
		{[]string{quote, "X = SHOW( A ,", "  B  );"}, "X = ' A |   B  ' ;", ""},
		// Strings keep their apostrophes.
		{[]string{id, "X = ID('S') + ID(3);"}, "X = 'S' + 3 ;", ""},
		// Arguments are scanned for replacement before they are passed;
		// text a replacement made is its tokens, blank separated.
		{[]string{quote, "%DCL N; %N = 4; X = SHOW(N, N+1);"}, "X = '4| 4+1' ;", ""},
		{[]string{quote, id, "X = SHOW(ID(A B),1);"}, "X = 'A B|1' ;", ""},
		// A name with no list, and (), are no arguments.
		{[]string{quote, "X = SHOW; Y = SHOW();"}, "X = '|' ; Y = '|' ;", ""},
		// The value is rescanned: names in it are replaced, and calls in
		// it take their arguments from it.
		{[]string{
			"%TWICE: PROC(A) RETURNS(CHAR); RETURN (A || '+' || A); END;",
			"%P: PROC RETURNS(CHAR); RETURN ('TWICE(K)'); END; %DCL K; %K = 3;",
			"X = P;",
		}, "X = 3 + 3 ;", ""},
		// NORESCAN, and %DEACTIVATE.
		{[]string{
			"%P: PROC RETURNS(CHAR); RETURN ('K'); END; %DCL K; %K = 3;",
			"%ACTIVATE P NORESCAN; X = P; %DEACTIVATE P; Y = P;",
		}, "X = K ; Y = P ;", ""},
		// A call that doesn't end, or fails, stands for nothing.
		{[]string{quote, "X = SHOW(A; Y = 1;"}, "X = ; Y = 1 ;", "EXPECTED"},
		{[]string{"%P: PROC(A) RETURNS(FIXED); DCL A FIXED; RETURN (A); END; X = P(Z); Y = 1;"}, "X = ; Y = 1 ;", "CONVERSION"},
		// A value that is no program text.
		{[]string{"%P: PROC RETURNS(CHAR); RETURN ('''A'); END; X = P;"}, "X = ;", "PREPVALUE"},
		// A FIXED value, and a BIT one.
		{[]string{"%P: PROC RETURNS(FIXED); RETURN (-7); END; X = P;"}, "X = - 7 ;", ""},
		{[]string{"%P: PROC RETURNS(BIT); RETURN ('1'B); END; X = P;"}, "X = '1000000000000000000000000000000'B ;", ""},
		// Names in strings aren't invoked.
		{[]string{quote, "X = 'SHOW';"}, "X = 'SHOW' ;", ""},
	})
}

// TestStatementOption checks a procedure with the STATEMENT option: the
// manual's APPEND (20.2.2), invoked each of its three ways.
func TestStatementOption(t *testing.T) {
	t.Parallel()

	appendProc := []string{
		"%APPEND: PROCEDURE (STRING, TO) STATEMENT RETURNS (CHARACTER);",
		"%DECLARE (STRING, TO) CHARACTER;",
		"%RETURN (",
		"'DO;' ||",
		"'IF LENGTH(' || STRING || ')+LENGTH(' || TO || ') > SIZE(' || TO || ') - 2' ||",
		"' THEN DO;' ||",
		"'PUT SKIP LIST (''Buffer overflowed appending to ' || TO || ''');' ||",
		"'SIGNAL FINISH;' ||",
		"'END;' ||",
		"'ELSE ' || TO || ' = ' || TO || ' || ' || STRING || ';' ||",
		"'END;'",
		");",
		"%END;",
	}

	want := "DO ; IF LENGTH ( 'New String' ) + LENGTH ( My_string ) > SIZE ( My_string ) - 2 THEN DO ; " +
		"PUT SKIP LIST ( 'Buffer overflowed appending to My_string' ) ; SIGNAL FINISH ; END ; " +
		"ELSE My_string = My_string || 'New String' ; END ;"

	for _, call := range []string{
		"APPEND STRING('New String') TO (My_string);",
		"APPEND TO(My_string) STRING('New String');",
		"APPEND('New String') TO(My_string);",
	} {
		tokens, _, idents := run(lines(appendProc, []string{call, "X = 1;"})...)
		if tokens != want+" X = 1 ;" || idents != "" {
			t.Errorf("%s:\n got %s %s\nwant %s X = 1 ;", call, tokens, idents, want)
		}
	}

	echo := "%E: PROC(A, B) STATEMENT RETURNS(CHAR); RETURN ('X = ''' || A || '/' || B || ''';'); END;"

	checkCases(t, []procedureCase{
		// A keyword naming no parameter, or one given already.
		{[]string{echo, "E C(1) B(2);"}, "X = '/2' ;", "PREPKEYWORD"},
		{[]string{echo, "E(1) A(2);"}, "X = '1/' ;", "PREPKEYWORD"},
		// A keyword argument is one argument, commas and all.
		{[]string{echo, "E B(1, 2);"}, "X = '/1, 2' ;", ""},
		// The invocation must end with a semicolon.
		{[]string{echo, "E A(1) 5; Y = 1;"}, "Y = 1 ;", "EXPECTED"},
		{[]string{echo, "E A(1)"}, "", "EXPECTED"},
		// 20.2.2's warning: an active procedure named as a keyword is
		// invoked, and its value read as keyword arguments.
		// (B's own list, (2), is its arguments, which it ignores.)
		{[]string{echo, "%B: PROC RETURNS(CHAR); RETURN ('A(7)'); END;", "E B(2);"}, "X = '7/' ;", ""},
	})
}

// TestProcedureLimits checks that a runaway recursion is a message.
func TestProcedureLimits(t *testing.T) {
	t.Parallel()

	tokens, _, ids := run("%R: PROC(N) RETURNS(FIXED); DCL N; RETURN (R(N + 1)); END;",
		"%DCL K; %K = 5; %K = R(0); X = K; %K = R(0); Y = K;")
	if tokens != "X = 5 ; Y = 5 ;" || ids != "PREPDEPTH,PREPDEPTH" {
		t.Errorf("depth: %s %s", tokens, ids)
	}

	var messages diag.List

	p := newPreprocessor([]*source.File{{Spec: "T.PLI", Lines: []string{
		"%W: PROC(N) RETURNS(FIXED); DCL N; IF N = 0 THEN RETURN (0); RETURN (W(N-1) + W(N-1)); END;",
		"%DCL K; %K = W(20); X = K; %K = W(1); Y = K;",
	}}}, Options{Compiled: compiledAt}, &messages)
	p.stepLimit = 10_000
	p.run()

	// Once the statements run out, no procedure runs again.
	if got, ids := texts(p.out), idents(messages.Messages()); got != "X = 0 ; Y = 0 ;" || ids != "PREPSTEPS" {
		t.Errorf("steps: %s %s", got, ids)
	}
}

// TestProcedureOrigin checks where a procedure's value's tokens stand.
func TestProcedureOrigin(t *testing.T) {
	t.Parallel()

	tokens, messages := process("%P: PROC RETURNS(CHAR); RETURN ('A + B'); END;", "  X = P;")
	if len(messages) != 0 {
		t.Fatalf("messages: %v", messages)
	}

	a := tokens[2]

	o := a.Origin
	if a.Text != "A" || a.Pos.Line.Number != 2 || a.Pos.Column != 7 ||
		o == nil || o.Maker != lex.Procedure || o.Name != "P" || o.At.Line.Number != 1 || o.At.Column != 2 {
		t.Errorf("the token %q at %d:%d has origin %+v", a.Text, a.Pos.Line.Number, a.Pos.Column, o)
	}
}

// TestProcedureMessagesPoint checks the new messages' texts and places.
func TestProcedureMessagesPoint(t *testing.T) {
	t.Parallel()

	cases := []struct {
		lines []string
		want  string
	}{
		{[]string{"%P: PROC; RETURN (1); END;"},
			"%PLIG-E-PREPRETURNS, the preprocessor procedure P must say what it returns: RETURNS(CHARACTER), " +
				"RETURNS(FIXED), or RETURNS(BIT) (20.2.3.18)\n  at line 1 of T.PLI\n  %P: PROC; RETURN (1); END;\n      ^"},
		{[]string{"%P: PROC RETURNS(FIXED);", "  Q: PROC RETURNS(FIXED); END; END;"},
			"%PLIG-E-PREPNEST, preprocessor procedures don't nest, so Q can't be defined inside P (20.2.3.18)\n" +
				"  at line 2 of T.PLI\n    Q: PROC RETURNS(FIXED); END; END;\n       ^"},
		{[]string{"%P: PROC RETURNS(FIXED);", "  X = 1;"},
			"%PLIG-E-PREPOPEN, this preprocessor procedure has no %END before the end of the program\n" +
				"  at line 1 of T.PLI\n  %P: PROC RETURNS(FIXED);\n   ^"},
		{[]string{"%DCL G; %P: PROC RETURNS(FIXED); RETURN (G); END; %DCL N; %N = P;"},
			"%PLIG-E-PREPUNDECL, G is no preprocessor variable or %REPLACE name here: a preprocessor procedure " +
				"knows only its parameters and its own variables (20.2.3.18)\n  at line 1 of T.PLI\n" +
				"  %DCL G; %P: PROC RETURNS(FIXED); RETURN (G); END; %DCL N; %N = P;\n" +
				"                                           ^"},
		{[]string{"%E: PROC(A) STATEMENT RETURNS(CHAR); RETURN (A); END;", "E Z(1);"},
			"%PLIG-E-PREPKEYWORD, the keyword argument Z of E names none of its parameters\n" +
				"  at line 2 of T.PLI\n  E Z(1);\n    ^"},
	}

	for _, c := range cases {
		_, messages := process(c.lines...)
		if len(messages) == 0 || messages[0].String() != c.want {
			t.Errorf("%q:\n got %q\nwant %q", c.lines, messages, c.want)
		}
	}

	_, messages := process("%P: PROC RETURNS(FIXED); DCL K; END; %DCL N; %N = P;")
	if len(messages) != 1 || !strings.Contains(messages[0].String(), "P ended without a RETURN statement, so returns 0") {
		t.Errorf("PREPNORETURN: %v", messages)
	}
}
