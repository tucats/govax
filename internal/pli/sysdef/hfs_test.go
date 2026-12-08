package sysdef

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vmsdef"
)

// TestHFSModules holds HFS$OPEN's module to its whole text, checks that
// every HFS$ routine has a module, and that $HFSDEF has the constants and
// conditions, the item codes among them.
func TestHFSModules(t *testing.T) {
	t.Parallel()

	want := []string{
		"/* HFS$OPEN: govax's declaration of the run-time library routine */",
		"declare hfs$open external entry (",
		"    fixed bin(31),          /* handle */",
		"    char(*),                /* name */",
		"    fixed bin(31),          /* mode */",
		"    fixed bin(31),          /* [flags] */",
		"    char(*),                /* [default-type] */",
		"    char(*),                /* [result] */",
		"    fixed bin(15))          /* [result-length] */",
		"    options(variable) returns(fixed bin(31));",
	}

	if got, _ := Module("hfs$open"); !slices.Equal(got, want) {
		t.Errorf("HFS$OPEN:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	if got, _ := Module("HFS$FLUSH"); !slices.Contains(got, "    returns(fixed bin(31));") {
		t.Errorf("HFS$FLUSH, with no optional argument, isn't OPTIONS(VARIABLE):\n%s", strings.Join(got, "\n"))
	}

	names := make([]string, len(hfsRoutines))
	for i, r := range hfsRoutines {
		names[i] = r.Name

		if _, ok := Module(r.Name); !ok {
			t.Errorf("no module %s", r.Name)
		}
	}

	if !slices.Equal(names, vmsdef.HFSRoutines) {
		t.Errorf("hfsRoutines are\n%v\nwant HFSRTL's\n%v", names, vmsdef.HFSRoutines)
	}

	lines, ok := Module("$HFSDEF")
	if !ok {
		t.Fatal("no module $HFSDEF")
	}

	for _, line := range []string{
		"%replace HFS$K_READ by 1;",
		"%replace HFS$M_DELETE by 64;",
		"%replace HFI$_SIZE by 2;",
	} {
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.EqualFold(l, line) }) {
			t.Errorf("$HFSDEF hasn't %q:\n%s", line, strings.Join(lines, "\n"))
		}
	}

	if n := len(lines) - 1; n != len(vmsdef.HFSDefinitions) {
		t.Errorf("$HFSDEF has %d names, want HFSDefinitions' %d", n, len(vmsdef.HFSDefinitions))
	}
}

// TestHFSCalls compiles calls of every HFS$ routine through their modules
// as a program writes them: a constant mode and flags (dummies), an
// optional argument left out, a quadword position as two longwords, an
// item list a structure of the program's own, a condition compared with
// $HFSDEF's.
func TestHFSCalls(t *testing.T) {
	t.Parallel()

	r := compileWith(
		"T: PROCEDURE OPTIONS(MAIN);",
		"%INCLUDE $HFSDEF; %INCLUDE HFS$IS_HOST_FILE; %INCLUDE HFS$PARSE; %INCLUDE HFS$OPEN;",
		"%INCLUDE HFS$CLOSE; %INCLUDE HFS$GET_RECORD; %INCLUDE HFS$PUT_RECORD; %INCLUDE HFS$READ;",
		"%INCLUDE HFS$WRITE; %INCLUDE HFS$READ_BLOCK; %INCLUDE HFS$WRITE_BLOCK; %INCLUDE HFS$FLUSH;",
		"%INCLUDE HFS$GET_POSITION; %INCLUDE HFS$SET_POSITION; %INCLUDE HFS$GET_ATTRIBUTES;",
		"%INCLUDE HFS$DELETE; %INCLUDE HFS$RENAME; %INCLUDE HFS$CREATE_DIRECTORY; %INCLUDE HFS$SEARCH;",
		"%INCLUDE HFS$SEARCH_END; %INCLUDE HFS$GET_ERROR;",
		"DECLARE (S, H, C, N) FIXED BINARY(31), L FIXED BINARY(15), LINE CHARACTER(80),",
		"    BLOCK CHARACTER(512), POS(2) FIXED BINARY(31);",
		"DECLARE 1 ITEMS, 2 LEN FIXED BINARY(15) INITIAL(4), 2 CODE FIXED BINARY(15) INITIAL(HFI$_BLOCKS),",
		"    2 BUF POINTER, 2 RET POINTER INITIAL(NULL()), 2 STOP FIXED BINARY(31) INITIAL(0);",
		"S = HFS$IS_HOST_FILE('/tmp/x.txt');",
		"IF S = HFS$_HOSTFILE THEN S = HFS$IS_HOST_FILE('x.txt', HFS$M_HOST);",
		"S = HFS$PARSE('/tmp/x', LINE, L, '.LIS');",
		"S = HFS$OPEN(H, '/tmp/x.txt', HFS$K_WRITE, HFS$M_NEW);",
		"S = HFS$PUT_RECORD(H, 'a line');",
		"S = HFS$WRITE(H, 'bytes');",
		"S = HFS$WRITE_BLOCK(H, 2, BLOCK);",
		"S = HFS$FLUSH(H);",
		"S = HFS$CLOSE(H);",
		"S = HFS$OPEN(H, 'x', HFS$K_READ,, '.TXT', LINE, L);",
		"S = HFS$GET_RECORD(H, LINE, L);",
		"S = HFS$READ(H, LINE,, N);",
		"S = HFS$READ_BLOCK(H, 0, BLOCK, 512, N);",
		"S = HFS$GET_POSITION(H, POS);",
		"POS(1) = 0; POS(2) = 0;",
		"S = HFS$SET_POSITION(H, POS);",
		"BUF = ADDR(N);",
		"S = HFS$GET_ATTRIBUTES(, H, ITEMS);",
		"S = HFS$GET_ATTRIBUTES('/tmp/x.txt',, ITEMS);",
		"S = HFS$CLOSE(H, HFS$M_DELETE);",
		"S = HFS$GET_ERROR(LINE, L);",
		"S = HFS$RENAME('/tmp/a', '/tmp/b', HFS$M_REPLACE);",
		"S = HFS$DELETE('/tmp/b');",
		"S = HFS$CREATE_DIRECTORY('/tmp/d');",
		"S = HFS$DELETE('/tmp/d', HFS$M_DIRECTORY);",
		"C = 0;",
		"S = HFS$SEARCH(C, '/tmp/*.txt', LINE, L);",
		"S = HFS$SEARCH_END(C);",
		"END T;")
	if r.Errors != 0 || r.Warnings != 0 {
		t.Errorf("%s", messages(r))
	}
}
