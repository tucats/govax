package sysdef

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vmsdef"
)

// TestJSONModules holds two of the JSON$ routines' modules to their whole
// text, checks that every routine of JSONRTL has a module, and that
// $JSONDEF has the type codes and the conditions.
func TestJSONModules(t *testing.T) {
	t.Parallel()

	want := []string{
		"/* JSON$STRING: govax's declaration of the run-time library routine */",
		"declare json$string external entry (",
		"    fixed bin(31),          /* item */",
		"    char(*) varying,        /* value */",
		"    fixed bin(31))          /* [length] */",
		"    options(variable) returns(fixed bin(31));",
	}

	if got, _ := Module("json$string"); !slices.Equal(got, want) {
		t.Errorf("JSON$STRING:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	want = []string{
		"/* JSON$REAL: govax's declaration of the run-time library routine */",
		"declare json$real external entry (",
		"    fixed bin(31),          /* item */",
		"    float bin(53))          /* value */",
		"    returns(fixed bin(31));",
	}

	if got, _ := Module("JSON$REAL"); !slices.Equal(got, want) {
		t.Errorf("JSON$REAL:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	names := make([]string, len(jsonRoutines))
	for i, r := range jsonRoutines {
		names[i] = r.Name

		if _, ok := Module(r.Name); !ok {
			t.Errorf("no module %s", r.Name)
		}
	}

	if !slices.Equal(names, vmsdef.JSONRoutines) {
		t.Errorf("jsonRoutines are\n%v\nwant JSONRTL's\n%v", names, vmsdef.JSONRoutines)
	}

	lines, ok := Module("$JSONDEF")
	if !ok {
		t.Fatal("no module $JSONDEF")
	}

	for _, line := range []string{
		"%replace JSON$K_OBJECT by 5;",
		"%replace JSON$K_REAL by 7;",
	} {
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.EqualFold(l, line) }) {
			t.Errorf("$JSONDEF hasn't %q:\n%s", line, strings.Join(lines, "\n"))
		}
	}

	if n := len(lines) - 1; n != len(vmsdef.JSONDefinitions) {
		t.Errorf("$JSONDEF has %d names, want JSONDefinitions' %d", n, len(vmsdef.JSONDefinitions))
	}
}

// TestJSONCalls compiles calls of every JSON$ routine through their
// modules as a program writes them: a constant text and key, a key from
// a fixed-length string and from a VARYING one in parentheses, a result
// into a VARYING string, an optional argument left out, a constant index,
// one variable as item and element, a condition compared with $JSONDEF's.
// Nothing here may draw a warning.
func TestJSONCalls(t *testing.T) {
	t.Parallel()

	r := compileWith(
		"T: PROCEDURE OPTIONS(MAIN);",
		"%INCLUDE $JSONDEF; %INCLUDE JSON$PARSE; %INCLUDE JSON$PARSE_FILE; %INCLUDE JSON$FREE;",
		"%INCLUDE JSON$TYPE; %INCLUDE JSON$INTEGER; %INCLUDE JSON$REAL; %INCLUDE JSON$BOOLEAN;",
		"%INCLUDE JSON$STRING; %INCLUDE JSON$COUNT; %INCLUDE JSON$ELEMENT; %INCLUDE JSON$KEY;",
		"%INCLUDE JSON$MEMBER;",
		"DECLARE (S, DOC, ITEM, KIND, N, L, LINE, COL, FLAG) FIXED BINARY(31), X FLOAT BINARY(53),",
		"    TEXT CHARACTER(40), NAME CHARACTER(40) VARYING;",
		"S = JSON$PARSE('{\"a\":[1,2.5,true]}', DOC, N);",
		"IF S = JSON$_SYNTAX THEN STOP;",
		"S = JSON$PARSE('[1]', DOC);",
		"S = JSON$PARSE_FILE('CONFIG', DOC, LINE, COL);",
		"S = JSON$PARSE_FILE('CONFIG.JSON', DOC);",
		"S = JSON$TYPE(DOC, KIND);",
		"IF KIND ^= JSON$K_OBJECT THEN STOP;",
		"S = JSON$COUNT(DOC, N);",
		"S = JSON$KEY(DOC, 1, NAME, L);",
		"S = JSON$KEY(DOC, 1, NAME);",
		"S = JSON$MEMBER(DOC, 'a', ITEM);",
		"IF S = JSON$_NOMEMBER THEN STOP;",
		"S = JSON$MEMBER(DOC, (NAME), ITEM);",
		"S = JSON$MEMBER(DOC, SUBSTR(TEXT, 1, 3), ITEM);",
		"S = JSON$PARSE(TEXT, DOC);",
		"S = JSON$ELEMENT(ITEM, 1, ITEM);",
		"S = JSON$INTEGER(ITEM, N);",
		"S = JSON$REAL(ITEM, X);",
		"S = JSON$BOOLEAN(ITEM, FLAG);",
		"S = JSON$STRING(ITEM, NAME, L);",
		"S = JSON$STRING(ITEM, NAME);",
		"S = JSON$FREE(DOC);",
		"END T;")
	if r.Errors != 0 || r.Warnings != 0 {
		t.Errorf("%s", messages(r))
	}
}
