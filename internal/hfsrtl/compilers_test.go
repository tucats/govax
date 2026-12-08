package hfsrtl_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// compileAndRun compiles source, a program named name, with command (PLI
// or FORTRAN), links it, and runs it on s; dir is DIR in source and in
// what it writes.
func compileAndRun(t *testing.T, s *consoletest.System, command, name, ext, dir string, source []string) string {
	t.Helper()

	for i, line := range source {
		source[i] = strings.ReplaceAll(line, "DIR", dir)
	}

	s.WriteText("[TEST]"+name+ext, source...)

	for _, c := range []string{command + " " + name, "LINK " + name} {
		if out := s.Run(c); out != "" {
			t.Fatalf("%s:\n%s", c, out)
		}
	}

	return strings.ReplaceAll(s.Run("RUN "+name), dir, "DIR")
}

// TestPLIProgram runs a PL/I program that calls the HFS$ routines through
// govax's modules ($HFSDEF and an ENTRY module per routine): CHARACTER
// arguments by descriptor, constants as dummies, an optional argument left
// out (the default type given, the flags not; a handle with no name), a
// position as two longwords, and an item list of the program's own.
func TestPLIProgram(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	s := testSystem(t)

	got := compileAndRun(t, s, "PLI", "HFSPLI", ".PLI", dir, []string{
		"HFSPLI: PROCEDURE OPTIONS(MAIN);",
		"%INCLUDE $HFSDEF; %INCLUDE HFS$IS_HOST_FILE; %INCLUDE HFS$OPEN; %INCLUDE HFS$CLOSE;",
		"%INCLUDE HFS$PUT_RECORD; %INCLUDE HFS$GET_RECORD; %INCLUDE HFS$GET_POSITION;",
		"%INCLUDE HFS$GET_ATTRIBUTES;",
		"DECLARE (S, H, BLOCKS) FIXED BINARY(31), L FIXED BINARY(15), LINE CHARACTER(255),",
		"    POS(2) FIXED BINARY(31);",
		"DECLARE 1 ITEMS, 2 LEN FIXED BINARY(15) INITIAL(4),",
		"    2 CODE FIXED BINARY(15) INITIAL(HFI$_BLOCKS), 2 BUF POINTER, 2 RET POINTER,",
		"    2 STOP FIXED BINARY(31) INITIAL(0);",
		"S = HFS$IS_HOST_FILE('DIR/out.txt');",
		"IF S = HFS$_HOSTFILE THEN PUT SKIP LIST('a host file');",
		"S = HFS$OPEN(H, 'DIR/out.txt', HFS$K_WRITE);",
		"CALL SHOW('open write', S);",
		"S = HFS$PUT_RECORD(H, 'first line');",
		"S = HFS$PUT_RECORD(H, 'second line');",
		"S = HFS$CLOSE(H);",
		"CALL SHOW('close', S);",
		"S = HFS$OPEN(H, 'DIR/out', HFS$K_READ,, '.txt', LINE, L);",
		"CALL SHOW('open read', S);",
		"IF SUBSTR(LINE, 1, L) = 'DIR/out.txt' THEN PUT SKIP LIST('name with the default type');",
		"S = HFS$GET_RECORD(H, LINE, L);",
		"DO WHILE (MOD(S, 2) = 1);",
		"    PUT SKIP EDIT('record: ', SUBSTR(LINE, 1, L)) (A, A);",
		"    S = HFS$GET_RECORD(H, LINE, L);",
		"END;",
		"CALL SHOW('at end', S);",
		"S = HFS$GET_POSITION(H, POS);",
		"PUT SKIP EDIT('position', POS(1), POS(2)) (A, F(4), F(4));",
		"ITEMS.BUF = ADDR(BLOCKS); ITEMS.RET = NULL();",
		"S = HFS$GET_ATTRIBUTES(, H, ITEMS);",
		"CALL SHOW('get_attributes', S);",
		"PUT SKIP EDIT('blocks', BLOCKS) (A, F(4));",
		"S = HFS$CLOSE(H, HFS$M_DELETE);",
		"CALL SHOW('close and delete', S);",
		"S = HFS$OPEN(H, 'DIR/out.txt', HFS$K_READ);",
		"CALL SHOW('open deleted', S);",
		"SHOW: PROCEDURE(LABEL, S);",
		"    DECLARE LABEL CHARACTER(*), S FIXED BINARY(31);",
		"    PUT SKIP EDIT(LABEL, S) (A, F(10));",
		"END SHOW;",
		"END HFSPLI;",
	})

	want := strings.Join([]string{
		"a host file",
		"open write     65537",
		"close     65537",
		"open read     65537",
		"name with the default type",
		"record: first line",
		"record: second line",
		"at end     98938",
		"position  23   0",
		"get_attributes     65537",
		"blocks   1",
		"close and delete     65537",
		"open deleted     98962",
	}, "\n")

	if strings.TrimRight(got, "\n") != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}

	if _, err := os.Stat(filepath.Join(dir, "out.txt")); err == nil {
		t.Error("out.txt, closed with HFS$M_DELETE, is still there")
	}
}

// TestFortranProgram runs a FORTRAN program that calls the HFS$ routines
// with nothing but INCLUDE '($HFSDEF)': a character constant by
// descriptor, a PARAMETER by reference, %VAL(0) for an argument left out.
func TestFortranProgram(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "in.txt"), []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := testSystem(t)

	got := compileAndRun(t, s, "FORTRAN", "HFSFOR", ".FOR", dir, slices.Concat([]string{
		"      PROGRAM HFSFOR",
		"      IMPLICIT NONE",
		"      INCLUDE '($HFSDEF)'",
		"      INTEGER*4 ISTAT, IH, N, ITEMS(4)",
		"      INTEGER*2 L, ILIST(2)",
		"      CHARACTER*80 LINE",
		"      CHARACTER*(*) PATH",
		"      PARAMETER (PATH = ",
	}, fortranString(dir+"/in.txt"), []string{
		"     1 )",
		"      EQUIVALENCE (ITEMS(1), ILIST(1))",
		"      ISTAT = HFS$OPEN(IH, PATH, HFS$K_READ)",
		"      TYPE 100, 'open', ISTAT",
		"   10 ISTAT = HFS$GET_RECORD(IH, LINE, L)",
		"      IF (.NOT. ISTAT) GOTO 20",
		"      TYPE 200, LINE(1:L)",
		"      GOTO 10",
		"   20 TYPE 100, 'at end', ISTAT",
		"      ILIST(1) = 8",
		"      ILIST(2) = HFI$_SIZE",
		"      ITEMS(2) = %LOC(N)",
		"      ITEMS(3) = 0",
		"      ITEMS(4) = 0",
		"      ISTAT = HFS$GET_ATTRIBUTES(%VAL(0), IH, ITEMS)",
		"      TYPE 100, 'size', N",
		"      ISTAT = HFS$CLOSE(IH)",
		"      ISTAT = HFS$OPEN(IH, PATH, HFS$K_WRITE, HFS$M_NEW)",
		"      TYPE 100, 'open new', ISTAT",
		"  100 FORMAT (1X, A, I10)",
		"  200 FORMAT (1X, 'record: ', A)",
		"      END",
	}))

	want := strings.Join([]string{
		"open     65537",
		"record: alpha",
		"record: beta",
		"at end     98938",
		"size        11",
		"open new     98946",
	}, "\n")

	if strings.TrimRight(got, "\n") != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// fortranString is s as a FORTRAN character constant on continuation
// lines, so that a long host path keeps within column 72: each line a
// piece of it, joined by //.
func fortranString(s string) []string {
	const piece = 50

	var lines []string

	for len(s) > 0 {
		n := min(piece, len(s))
		joiner := ""

		if len(lines) > 0 {
			joiner = "// "
		}

		lines = append(lines, "     1 "+joiner+"'"+s[:n]+"'")
		s = s[n:]
	}

	return lines
}
