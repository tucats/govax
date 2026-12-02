package console

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// pliTracedSource is a PL/I program that divides by zero in a begin block of
// an internal procedure, so that its traceback has a row for each of the
// three routines (docs/planning/PHASE-132 - PLI compiler usability.md,
// subtask 2). The rows should name the block BEGIN%6, for the line it starts
// on, and the procedure OUTER, and give the line of the division, 7, of the
// BEGIN statement, 6, and of the CALL, 4.
const pliTracedSource = `/* A traceback names each routine and its PL/I line. */
TRACED: PROCEDURE OPTIONS(MAIN);
    DECLARE N FIXED BINARY(31) INITIAL(0);
    CALL OUTER;
OUTER: PROCEDURE;
    BEGIN;
        N = 1 / N;
    END;
END OUTER;
END TRACED;
`

// TestPLITracebackLines holds a PL/I program's traceback to VAX-11 PL/I's
// names and its PL/I lines: compiled to an object the usual way, or to a
// MACRO file MACRO assembles (the object's traceback records carry them,
// internal/asm/compilerline.go); and assembled and linked /DEBUG and run
// /NODEBUG (the MACRO file's lines and routines, mapped through its comments
// by the machine), or compiled /DEBUG, which writes that MACRO file and an
// object with debugger records itself. Assembled /DEBUG and linked without it, the image keeps
// no line table and no source to map through, so the routines keep their
// MACRO names and have no lines.
func TestPLITracebackLines(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	d, c, buf := shareFindConsole(t, false)

	if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]TRACED.PLI"},
		rms.TextRecords, splitSource(pliTracedSource)); err != nil {
		t.Fatal(err)
	}

	deleteFilesAfter(t, d, "TRACED")

	withLines := map[string]string{"BEGIN%6": "7", "OUTER": "6", "TRACED": "4"}
	macroNames := map[string]string{"TRACED.OUTER.BEGIN$6": "", "TRACED.OUTER": "", "TRACED": ""}

	for _, tc := range []struct {
		name     string
		commands []string
		run      string
		want     map[string]string
	}{
		{"usual", []string{"PLI TRACED", "LINK TRACED"}, "RUN TRACED", withLines},
		{"no optimizing", []string{"PLI/NOOPTIMIZE TRACED", "LINK TRACED"}, "RUN TRACED", withLines},
		{"by MACRO", []string{"PLI/MACRO/NOOBJECT TRACED", "MACRO TRACED", "LINK TRACED"}, "RUN TRACED", withLines},
		{"debug", []string{"PLI/NOOPTIMIZE/MACRO/NOOBJECT TRACED", "MACRO/DEBUG TRACED", "LINK/DEBUG TRACED"}, "RUN/NODEBUG TRACED", withLines},
		{"PLI/DEBUG", []string{"PLI/DEBUG TRACED", "LINK/DEBUG TRACED"}, "RUN/NODEBUG TRACED", withLines},
		{"debug object, plain link", []string{"PLI/NOOPTIMIZE/MACRO/NOOBJECT TRACED", "MACRO/DEBUG TRACED", "LINK TRACED"}, "RUN TRACED", macroNames},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, command := range tc.commands {
				buf.Reset()
				shareFindRun(t, d, command)

				if out := buf.String(); out != "" && !strings.HasPrefix(out, "%PLIG-I-SUMMARY") {
					t.Fatalf("%s said:\n%s", command, out)
				}
			}

			buf.Reset()
			_ = d.Dispatch(tc.run)
			out := buf.String()

			if !strings.Contains(out, "%TRACE-F-TRACEBACK") {
				t.Fatalf("no traceback:\n%s", out)
			}

			for routine, line := range tc.want {
				if got, ok := tracebackLine(out, routine); !ok || got != line {
					t.Errorf("%s's line is %q (found %v), want %q, in:\n%s", routine, got, ok, line, out)
				}
			}
		})
	}
}
