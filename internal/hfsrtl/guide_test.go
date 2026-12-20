package hfsrtl_test

import (
	"os"
	"strings"
	"testing"
)

// TestUsersGuideExample runs the PL/I program of USERS-GUIDE.md's "The
// host file library (HFSRTL)", which numbers the lines of a host file in
// the host's current directory, and holds it to the output the guide
// shows. The names TYPE/HOST is given are quoted, as the guide quotes
// them: unquoted, DCL makes them NOTES.TXT and NUMBERED.TXT, which a
// case-sensitive host (Linux) doesn't find. It changes the current directory, so it isn't parallel (a
// top-level test that isn't runs before the parallel ones resume).
func TestUsersGuideExample(t *testing.T) {
	t.Chdir(t.TempDir())

	if err := os.WriteFile("notes.txt", []byte("Buy milk\nCall Pat\nFix the gate\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := testSystem(t)
	s.WriteText("[TEST]NUMBER.PLI",
		"NUMBER: PROCEDURE OPTIONS(MAIN);",
		"%INCLUDE $HFSDEF; %INCLUDE $RMSDEF;",
		"%INCLUDE HFS$OPEN; %INCLUDE HFS$CLOSE;",
		"%INCLUDE HFS$GET_RECORD; %INCLUDE HFS$PUT_RECORD;",
		"%INCLUDE LIB$STOP;",
		"DECLARE (S, IN, OUT) FIXED BINARY(31), N FIXED BINARY(15),",
		"        L FIXED BINARY(15), LINE CHARACTER(255), NUM CHARACTER(4);",
		"",
		"S = HFS$OPEN(IN, 'notes.txt', HFS$K_READ, HFS$M_HOST);",
		"IF MOD(S, 2) = 0 THEN CALL LIB$STOP(S);",
		"S = HFS$OPEN(OUT, 'numbered.txt', HFS$K_WRITE, HFS$M_HOST);",
		"IF MOD(S, 2) = 0 THEN CALL LIB$STOP(S);",
		"",
		"N = 0;",
		"S = HFS$GET_RECORD(IN, LINE, L);",
		"DO WHILE (MOD(S, 2) = 1);",
		"    N = N + 1;",
		"    PUT STRING(NUM) EDIT(N) (F(4));",
		"    S = HFS$PUT_RECORD(OUT, NUM || '  ' || SUBSTR(LINE, 1, L));",
		"    S = HFS$GET_RECORD(IN, LINE, L);",
		"END;",
		"IF S ^= RMS$_EOF THEN CALL LIB$STOP(S);",
		"",
		"S = HFS$CLOSE(IN);",
		"S = HFS$CLOSE(OUT);",
		"PUT SKIP EDIT(N, ' lines numbered') (F(4), A);",
		"END NUMBER;",
	)

	var got strings.Builder

	for _, c := range []string{`TYPE/HOST "notes.txt"`, "PLI NUMBER", "LINK NUMBER", "RUN NUMBER", `TYPE/HOST "numbered.txt"`} {
		got.WriteString("$ " + c + "\n" + s.Run(c))
	}

	want := `$ TYPE/HOST "notes.txt"
Buy milk
Call Pat
Fix the gate
$ PLI NUMBER
$ LINK NUMBER
$ RUN NUMBER
   3 lines numbered
$ TYPE/HOST "numbered.txt"
   1  Buy milk
   2  Call Pat
   3  Fix the gate
`
	if got.String() != want {
		t.Errorf("the guide's example:\n%s\nwant:\n%s", got.String(), want)
	}

	if err := os.Remove("notes.txt"); err != nil {
		t.Fatal(err)
	}

	if out := s.Run("RUN NUMBER"); !strings.Contains(out, "%RMS-F-FNF, file not found") || !strings.Contains(out, "%PLI-F-ERROR") {
		t.Errorf("RUN with notes.txt missing:\n%s", out)
	}
}
