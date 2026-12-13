package termscript

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The expander's tests (expand.go). Each expected listing was worked out
// by hand from Decisions 2 to 4 and 9 to 12 of the phase doc before the
// first run: a statement's label, then its text with the names
// substituted.

// mapIncluder reads included files from a map, by name; a name not in it
// can't be read, as HostIncluder says.
func mapIncluder(files map[string]string) Includer {
	return func(name, _ string) (string, string, error) {
		src, ok := files[name]
		if !ok {
			return "", "", fmt.Errorf("the included file %s can't be read", name)
		}

		return name, src, nil
	}
}

// load expands src, failing the test on an error.
func load(t *testing.T, src string, files map[string]string, target string) *Script {
	t.Helper()

	sc, err := ParseWith("TEST", src, LoadOptions{Include: mapIncluder(files), Target: target})
	if err != nil {
		var se *SyntaxError
		if errors.As(err, &se) {
			t.Fatalf("%v: %s", err, se.Reason)
		}

		t.Fatal(err)
	}

	return sc
}

// listing is a script's statements, each as "label text".
func listing(sc *Script) []string {
	out := make([]string, len(sc.Statements))
	for i, st := range sc.Statements {
		out[i] = st.Label + " " + st.Text
	}

	return out
}

func wantListing(t *testing.T, sc *Script, want ...string) {
	t.Helper()

	if got := listing(sc); !slices.Equal(got, want) {
		t.Errorf("listing:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestExpandPlain: a script with none of the expander's constructs reads
// as it always has, each statement labelled with its line.
func TestExpandPlain(t *testing.T) {
	t.Parallel()

	sc := load(t, "WAIT INPUT\n\n! a comment\nTYPE \"SHOW TIME\"  ! typed\n", nil, "")
	wantListing(t, sc, "1 WAIT INPUT", `4 TYPE "SHOW TIME"`)

	if sc.Statements[1].Line != 4 {
		t.Errorf("line %d", sc.Statements[1].Line)
	}
}

// TestExpandProcedure: a positional parameter and a qualifier with its
// default, given and not given; a string argument holding quotes, put in
// a string with its quotes doubled (Decision 4).
func TestExpandProcedure(t *testing.T) {
	t.Parallel()

	sc := load(t, `PROCEDURE DCL command TIMEOUT=60
    TYPE "<$command>"
    WAIT "$ " TIMEOUT <$timeout>
END PROCEDURE

DCL "SHOW DEFAULT"
dcl "WRITE SYS$OUTPUT ""X""" timeout 120   ! case-blind
`, nil, "")

	wantListing(t, sc,
		`6 DCL "SHOW DEFAULT"`,
		`6.1 TYPE "SHOW DEFAULT"`,
		`6.2 WAIT "$ " TIMEOUT 60`,
		`7 dcl "WRITE SYS$OUTPUT ""X""" timeout 120`,
		`7.1 TYPE "WRITE SYS$OUTPUT ""X"""`,
		`7.2 WAIT "$ " TIMEOUT 120`,
	)

	typed := sc.Statements[4]
	if typed.Strings[0] != `WRITE SYS$OUTPUT "X"` || typed.Line != 7 {
		t.Errorf("7.1: %q at line %d", typed.Strings[0], typed.Line)
	}

	if sc.Statements[5].Quals["TIMEOUT"] != 120 {
		t.Errorf("7.2: %v", sc.Statements[5].Quals)
	}
}

// TestExpandRest: a rest... parameter takes the line's remaining words,
// key names here, up to a qualifier.
func TestExpandRest(t *testing.T) {
	t.Parallel()

	sc := load(t, `PROCEDURE SHOT keys... QUIET=1
KEY <$keys>
WAIT QUIET <$QUIET>
SCREEN
END PROCEDURE
SHOT PF1 KP7
SHOT DOWN*3 QUIET 2
`, nil, "")

	wantListing(t, sc,
		"6 SHOT PF1 KP7",
		"6.1 KEY PF1 KP7",
		"6.2 WAIT QUIET 1",
		"6.3 SCREEN",
		"7 SHOT DOWN*3 QUIET 2",
		"7.1 KEY DOWN*3",
		"7.2 WAIT QUIET 2",
		"7.3 SCREEN",
	)

	if k := sc.Statements[5].Keys; len(k) != 1 || k[0] != (KeyPress{Name: "DOWN", Count: 3}) {
		t.Errorf("7.1's keys %v", k)
	}
}

// TestExpandIncludeAndNesting: procedures from an included file, called
// before the file defines them; a call inside a procedure, labelled
// with both lines; a "!" inside a string isn't a comment; an INCLUDE of
// a file already read does nothing.
func TestExpandIncludeAndNesting(t *testing.T) {
	t.Parallel()

	files := map[string]string{"lib.inc": `! a library
PROCEDURE OUTER x
    NOTE "outer <$x>"
    INNER "<$x>!"
END PROCEDURE
INCLUDE "lib.inc"
PROCEDURE INNER y
    SAY "inner <$y>"
END PROCEDURE
`}

	sc := load(t, "INCLUDE \"lib.inc\"\nOUTER \"A\"\n", files, "")

	wantListing(t, sc,
		`2 OUTER "A"`,
		`2.1 NOTE "outer A"`,
		`2.2 INNER "A!"`,
		`2.2.1 SAY "inner A!"`,
	)

	for _, st := range sc.Statements {
		if st.Line != 2 {
			t.Errorf("%s at line %d", st.Label, st.Line)
		}
	}
}

// TestExpandLoops: FOR over strings and words (an empty string among
// them), REPEAT, and IF on the target and on values, with and without
// ELSE.
func TestExpandLoops(t *testing.T) {
	t.Parallel()

	src := `FOR P IN "" "[.X]" DEV:
    TYPE "TYPE <$P>NOSUCH.TXT"
END FOR
REPEAT 2
    TYPE "W"
END REPEAT
IF TARGET GOVAX
    NOTE "govax"
ELSE
    NOTE "vms"
END IF
IF "a" NE "a"
    NOTE "never"
END IF
`

	common := []string{
		`2 TYPE "TYPE NOSUCH.TXT"`,
		`2 TYPE "TYPE [.X]NOSUCH.TXT"`,
		`2 TYPE "TYPE DEV:NOSUCH.TXT"`,
		`5 TYPE "W"`,
		`5 TYPE "W"`,
	}

	wantListing(t, load(t, src, nil, TargetGovax), append(slices.Clone(common), `8 NOTE "govax"`)...)
	wantListing(t, load(t, src, nil, TargetVMS), append(slices.Clone(common), `10 NOTE "vms"`)...)
}

// TestExpandOptionalParts: ana163's pattern, a qualifier that is empty
// unless given and an IF on it; and a FOR inside a procedure using both
// its variable and a parameter, nested in another FOR.
func TestExpandOptionalParts(t *testing.T) {
	t.Parallel()

	sc := load(t, `PROCEDURE CHECK n CONFIRM=""
    NOTE "case <$n>"
    IF "<$CONFIRM>" NE ""
        TYPE "<$CONFIRM>"
    END IF
END PROCEDURE
CHECK 1
CHECK 2 CONFIRM "N"
PROCEDURE GRID label
    FOR R IN 1 2
        FOR C IN A B
            NOTE "<$label> <$R><$C>"
        END FOR
    END FOR
END PROCEDURE
GRID "cell"
`, nil, "")

	wantListing(t, sc,
		"7 CHECK 1",
		`7.1 NOTE "case 1"`,
		`8 CHECK 2 CONFIRM "N"`,
		`8.1 NOTE "case 2"`,
		`8.3 TYPE "N"`,
		`16 GRID "cell"`,
		`16.3 NOTE "cell 1A"`,
		`16.3 NOTE "cell 1B"`,
		`16.3 NOTE "cell 2A"`,
		`16.3 NOTE "cell 2B"`,
	)
}

// TestExpandKeepsGroups: <$1> is WAIT MATCH's group, left for the run,
// in the main script and in a procedure's argument.
func TestExpandKeepsGroups(t *testing.T) {
	t.Parallel()

	sc := load(t, `PROCEDURE ECHO text
SEND "<$text>"
END PROCEDURE
WAIT MATCH "number ([0-9]+)"
SEND "<$1>"
ECHO "<$2>"
`, nil, "")

	wantListing(t, sc,
		`4 WAIT MATCH "number ([0-9]+)"`,
		`5 SEND "<$1>"`,
		`6 ECHO "<$2>"`,
		`6.1 SEND "<$2>"`,
	)
}

// TestExpandErrors: each error, at the line the error is in (in the file
// it is in), with its reason and the context that led there, worked out
// by hand from expand.go's messages.
func TestExpandErrors(t *testing.T) {
	t.Parallel()

	dcl := "PROCEDURE DCL command TIMEOUT=60\nTYPE \"<$command>\"\nEND PROCEDURE\n"

	cases := []struct {
		name   string
		src    string
		files  map[string]string
		target string
		file   string
		line   int
		reason string
	}{
		{"recursion", "PROCEDURE A\n    A\nEND PROCEDURE\nA\n", nil, "", "TEST", 2,
			"procedure A calls itself: A, A (in procedure A, called from line 4 of TEST)"},
		{"indirect recursion", "PROCEDURE A\nB\nEND PROCEDURE\nPROCEDURE B\nA\nEND PROCEDURE\nA\n", nil, "", "TEST", 5,
			"procedure A calls itself: A, B, A (in procedure B, called from line 2 of TEST, called from line 7 of TEST)"},
		{"unknown name", "TYPE \"<$X>\"\n", nil, "", "TEST", 1,
			"<$X> is not a parameter, a FOR variable, or an earlier WAIT MATCH's INTO name here"},
		{"missing argument", dcl + "DCL\n", nil, "", "TEST", 4,
			"DCL needs 1 argument (COMMAND), then the qualifier TIMEOUT"},
		{"extra string", dcl + "DCL \"A\" \"B\"\n", nil, "", "TEST", 4,
			"DCL takes 1 argument (COMMAND), then the qualifier TIMEOUT, not another string"},
		{"unknown word", dcl + "DCL \"A\" WAIT 5\n", nil, "", "TEST", 4,
			`DCL takes 1 argument (COMMAND), then the qualifier TIMEOUT, not "WAIT"`},
		{"qualifier twice", dcl + "DCL \"A\" TIMEOUT 1 TIMEOUT 2\n", nil, "", "TEST", 4,
			"TIMEOUT is given twice"},
		{"qualifier without value", dcl + "DCL \"A\" TIMEOUT\n", nil, "", "TEST", 4,
			"DCL's TIMEOUT needs a value"},
		{"defined twice", "PROCEDURE A\nEND PROCEDURE\nPROCEDURE A\nEND PROCEDURE\n", nil, "", "TEST", 3,
			"procedure A is already defined at line 1 of TEST"},
		{"keyword name", "PROCEDURE WAIT\nEND PROCEDURE\n", nil, "", "TEST", 1,
			"WAIT can't name a procedure: it is a statement's keyword"},
		{"reserved name", "PROCEDURE case\nEND PROCEDURE\n", nil, "", "TEST", 1,
			"CASE can't name a procedure: it is a statement's keyword"},
		{"bad name", "PROCEDURE 9LIVES\nEND PROCEDURE\n", nil, "", "TEST", 1,
			`"9LIVES" can't name a procedure: a name is letters, digits, _, and $`},
		{"no name", "PROCEDURE\nEND PROCEDURE\n", nil, "", "TEST", 1,
			"PROCEDURE needs a name"},
		{"parameter twice", "PROCEDURE A x X\nEND PROCEDURE\n", nil, "", "TEST", 1,
			"the parameter X is named twice"},
		{"positional after qualifier", "PROCEDURE A Q=1 x\nEND PROCEDURE\n", nil, "", "TEST", 1,
			"the parameter X comes after a qualifier: positional parameters come first"},
		{"positional after rest", "PROCEDURE A r... x\nEND PROCEDURE\n", nil, "", "TEST", 1,
			"the parameter X comes after R..., which takes the rest of the line"},
		{"procedure in a block", "FOR V IN a\nPROCEDURE X\nEND PROCEDURE\nEND FOR\n", nil, "", "TEST", 2,
			"PROCEDURE can't be inside a block (the FOR begun at line 1)"},
		{"include in a procedure", "PROCEDURE A\nINCLUDE \"x.inc\"\nEND PROCEDURE\n", nil, "", "TEST", 2,
			"INCLUDE can't be inside a block (the PROCEDURE begun at line 1)"},
		{"wrong END", "REPEAT 2\nEND FOR\n", nil, "", "TEST", 2,
			"END FOR, but the block open is the REPEAT begun at line 1 (END REPEAT ends it)"},
		{"no END", "IF \"a\" EQ \"a\"\nNOTE \"x\"\n", nil, "", "TEST", 1,
			"the IF block has no END IF"},
		{"END alone", "END\n", nil, "", "TEST", 1,
			"END must be followed by the block it ends: CASE, CLEANUP, FOR, IF, PROCEDURE, RECOVER, REPEAT, SETUP, or WAIT"},
		{"END with nothing open", "END FOR\n", nil, "", "TEST", 1,
			"END FOR, but no FOR block is open"},
		{"stray ELSE", "NOTE \"x\"\nELSE\n", nil, "", "TEST", 2,
			"ELSE is only in an IF block"},
		{"two ELSEs", "IF \"a\" EQ \"a\"\nELSE\nELSE\nEND IF\n", nil, "", "TEST", 3,
			"the IF begun at line 1 has an ELSE already"},
		{"REPEAT 0", "REPEAT 0\nEND REPEAT\n", nil, "", "TEST", 1,
			`REPEAT needs a whole number from 1 to 1000, not "0"`},
		{"FOR without IN", "FOR V a\nEND FOR\n", nil, "", "TEST", 1,
			"FOR is written FOR name IN value ..."},
		{"FOR without values", "FOR V IN\nEND FOR\n", nil, "", "TEST", 1,
			"FOR needs at least one value after IN"},
		{"FOR variable in use", "PROCEDURE A v\nFOR V IN 1\nEND FOR\nEND PROCEDURE\nA 1\n", nil, "", "TEST", 2,
			"<$V> is already in use here: give the FOR's variable another name (in procedure A, called from line 5 of TEST)"},
		{"IF operator", "IF \"a\" LT \"b\"\nEND IF\n", nil, "", "TEST", 1,
			`IF compares with EQ or NE, not "LT"`},
		{"IF TARGET unknown", "IF TARGET GOVAX\nEND IF\n", nil, "", "TEST", 1,
			"IF TARGET needs to know the target, and this run doesn't say"},
		{"IF TARGET bad", "IF TARGET SIMH\nEND IF\n", nil, TargetVMS, "TEST", 1,
			"IF TARGET is followed by GOVAX or VMS"},
		{"too many statements", "REPEAT 1000\nREPEAT 1000\nNOTE \"x\"\nEND REPEAT\nEND REPEAT\n", nil, "", "TEST", 3,
			"the script expands to more than 200000 statements"},
		{"error in a body", "PROCEDURE DCL\nWAITT \"x\"\nEND PROCEDURE\nNOTE \"y\"\nDCL\n", nil, "", "TEST", 2,
			`"WAITT" is not a statement (in procedure DCL, called from line 5 of TEST)`},
		{"statement in an include", "INCLUDE \"lib.inc\"\n", map[string]string{"lib.inc": "! lib\n\nNOTE \"x\"\n"}, "", "lib.inc", 3,
			"an included file holds only PROCEDURE blocks and INCLUDEs (included from line 1 of TEST)"},
		{"nested include", "INCLUDE \"a.inc\"\n", map[string]string{"a.inc": "! a\nINCLUDE \"b.inc\"\n", "b.inc": "END IF\n"}, "", "b.inc", 1,
			"END IF, but no IF block is open (included from line 2 of a.inc, included from line 1 of TEST)"},
		{"include missing", "INCLUDE \"nosuch.inc\"\n", nil, "", "TEST", 1,
			"the included file nosuch.inc can't be read"},
		{"include without a name", "INCLUDE lib.inc\n", nil, "", "TEST", 1,
			"INCLUDE needs a file's name in quotes, and nothing after it"},
		{"unclosed string", "NOTE \"x\n", nil, "", "TEST", 1,
			"a string has no closing quote"},
	}

	for _, c := range cases {
		_, err := ParseWith("TEST", c.src, LoadOptions{Include: mapIncluder(c.files), Target: c.target})

		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("%s: %v, want a SyntaxError", c.name, err)

			continue
		}

		if se.Script != c.file || se.Line != c.line || se.Reason != c.reason {
			t.Errorf("%s: %s line %d: %s\nwant %s line %d: %s", c.name, se.Script, se.Line, se.Reason, c.file, c.line, c.reason)
		}
	}
}

// TestHostIncluder: an INCLUDE's name is found from the directory of the
// file it is in, so a library may include its neighbours by name alone.
func TestHostIncluder(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}

	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("lib/a.inc", "INCLUDE \"b.inc\"\nPROCEDURE A\nB\nEND PROCEDURE\n")
	write("lib/b.inc", "PROCEDURE B\nNOTE \"b\"\nEND PROCEDURE\n")

	main := filepath.Join(dir, "main.script")

	sc, err := ParseWith(main, "INCLUDE \"lib/a.inc\"\nA\n", LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}

	wantListing(t, sc, "2 A", "2.1 B", `2.1.1 NOTE "b"`)

	_, err = ParseWith(main, "INCLUDE \"lib/none.inc\"\n", LoadOptions{})

	var se *SyntaxError
	if !errors.As(err, &se) || se.Reason != "the included file lib/none.inc can't be read" {
		t.Errorf("%v", err)
	}
}

// TestRunProcedure runs expanded statements: the capture notes each call
// and then its body's statements by their labels, and a failure in a
// procedure is named by its label (Decision 12).
func TestRunProcedure(t *testing.T) {
	t.Parallel()

	term := newFake("$ ", true,
		cue{on: "SHOW TIME\r", send: "SHOW TIME\r\n  13-DEC-2026 10:00:00\r\n$ ", waiting: true})

	r := runScript(t, term, Options{}, `SET FAILURE CONTINUE
PROCEDURE DCL command PROMPT="$ "
    TYPE "<$command>"
    WAIT "<$PROMPT>" TIMEOUT 0.02
END PROCEDURE
DCL "SHOW TIME"
DCL "SHOW DAY" PROMPT "never"
`)

	wantFailures(t, r, Failure{Line: 7, Label: "7.2", Reason: `"never" not seen within 0.02 seconds`})
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		"# 1 SET FAILURE CONTINUE",
		`# 6 DCL "SHOW TIME"`,
		`# 6.1 TYPE "SHOW TIME"`,
		"| SHOW TIME",
		"|   13-DEC-2026 10:00:00",
		": $<SP>",
		`# 6.2 WAIT "$ " TIMEOUT 0.02`,
		`# 7 DCL "SHOW DAY" PROMPT "never"`,
		`# 7.1 TYPE "SHOW DAY"`,
		`# 7.2 WAIT "never" TIMEOUT 0.02`,
		`# FAILED at line 7.2: "never" not seen within 0.02 seconds`,
		"# script TEST ended, 1 failure",
	)

	if r.Failures[0].Error() != `line 7.2: "never" not seen within 0.02 seconds` {
		t.Errorf("%q", r.Failures[0].Error())
	}
}
