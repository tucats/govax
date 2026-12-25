package opt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/strfn"
)

// TestStringTables: under /OPTIMIZE, TRANSLATE, SEARCH, and VERIFY whose
// table is decided by constants call PLIGRTL's _T entries with the table
// made when compiling (ir's lowerstringfns.go): 256 bytes among the
// routine's constants, the table the functions' definition gives. With a
// variable where the constant would be, or without /OPTIMIZE, the plain
// routines are called as before.
func TestStringTables(t *testing.T) {
	t.Parallel()

	lines := []string{
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (S, C) CHARACTER(10), (I, J, K) FIXED BINARY(31);",
		"    GET LIST(S, C);",
		"    S = TRANSLATE(S, 'XYZ', 'abc');",
		"    S = TRANSLATE(S, 'ABCDEFGHIJ');",
		"    I = VERIFY(S, '0123456789');",
		"    J = SEARCH(S, '+-');",
		"    K = VERIFY(S, C) + SEARCH(S, C);",
		"    S = TRANSLATE(S, C, 'abc');",
		"    PUT SKIP LIST(S, I, J, K);",
		"END T;",
	}

	// The calls of the string routines, in order, each with its table if
	// it is given one.
	type call struct {
		routine string
		table   string
	}

	calls := func(prog compiled) []call {
		var list []call

		for _, b := range prog.Routines[0].Blocks {
			for _, st := range b.Stmts {
				c, ok := st.(*ir.Call)
				if !ok || !(strings.Contains(c.Routine, "TRANSLATE") || strings.Contains(c.Routine, "VERIFY") || strings.Contains(c.Routine, "SEARCH")) {
					continue
				}

				found := call{routine: c.Routine}

				if strings.HasSuffix(c.Routine, "_T") {
					addr, ok := c.Args[1].(*ir.Addr)
					if !ok || addr.Of.Datum == nil || addr.Of.Datum.Kind != ir.TextDatum {
						t.Fatalf("%s: its second argument isn't a constant's address", c.Routine)
					}

					found.table = addr.Of.Datum.Text
				}

				list = append(list, found)
			}
		}

		return list
	}

	members := func(set string) string {
		table := make([]byte, 256)
		for i := 0; i < len(set); i++ {
			table[set[i]] = 1
		}

		return string(table)
	}

	want := []call{
		{ir.StringTranslateTable, strfn.Translate(strfn.Collate(), "XYZ", "abc", true)},
		{ir.StringTranslateTable, strfn.Translate(strfn.Collate(), "ABCDEFGHIJ", "", false)},
		{ir.StringVerifyTable, members("0123456789")},
		{ir.StringSearchTable, members("+-")},
		{ir.StringVerify, ""},
		{ir.StringSearch, ""},
		{ir.StringTranslate, ""},
	}

	got := calls(lowerWith(t, true, lines...))
	if len(got) != len(want) {
		t.Fatalf("the calls are %d, want %d: %+v", len(got), len(want), got)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("call %d is %s with a table of %d bytes, want %s with one of %d", i+1, got[i].routine, len(got[i].table), want[i].routine, len(want[i].table))
		}
	}

	// The first table: itself, but a, b, and c.
	if table := got[0].table; len(table) != 256 || table['a'] != 'X' || table['c'] != 'Z' || table['d'] != 'd' || table[0] != 0 || table[255] != 255 {
		t.Errorf("TRANSLATE's table is wrong: %q", table)
	}

	for _, c := range calls(lowerWith(t, false, lines...)) {
		if strings.HasSuffix(c.routine, "_T") {
			t.Errorf("without /OPTIMIZE, %s is called", c.routine)
		}
	}

	// And the program compiles to code the checks pass.
	prog := lowerWith(t, true, lines...)
	Optimize(prog.Program)

	if code := strings.Join(generate(t, prog, true), "\n"); !strings.Contains(code, "G^PLIG$VERIFY_T") {
		t.Errorf("no call of PLIG$VERIFY_T in\n%s", code)
	}
}
