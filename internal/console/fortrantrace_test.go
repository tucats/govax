package console

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// tracedSource is a program whose third routine stops with a fatal condition, so
// that its traceback has a line for each of the three (docs/planning/PHASE-110 -
// Fortran 90 compiler usability.md, subtask 7c). The line numbers the traceback
// should show are each CALL's: 3, 9, and 14.
const tracedSource = `C     A traceback names each routine's FORTRAN line.
      PROGRAM TRACED
      CALL OUTER(3)
      END

      SUBROUTINE OUTER(N)
      INTEGER N, M
      M = N * 2
      CALL INNER(M)
      END

      SUBROUTINE INNER(M)
      PRINT *, 'STOPPING AT', M
      CALL LIB$STOP(%VAL(44))
      END
`

// TestFortranTracebackLines holds a FORTRAN program's traceback to its FORTRAN
// lines: compiled the usual way (the object's traceback records carry the
// FORTRAN lines, internal/asm/compilerline.go), and compiled and linked /DEBUG and
// run /NODEBUG (the MACRO file's lines, mapped through its comments). Assembled
// /DEBUG and linked without it, the object has no line table a LINK keeps, so the
// column is empty, as it was before.
func TestFortranTracebackLines(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	d, c, buf := shareFindConsole(t, false)

	if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]TRACED.FOR"},
		rms.TextRecords, splitSource(tracedSource)); err != nil {
		t.Fatal(err)
	}

	deleteFilesAfter(t, d, "TRACED")

	withLines := map[string]string{"INNER": "14", "OUTER": "9", "TRACED": "3"}
	noLines := map[string]string{"INNER": "", "OUTER": "", "TRACED": ""}

	for _, tc := range []struct {
		name     string
		commands []string
		run      string
		want     map[string]string
	}{
		{"usual", []string{"FORTRAN TRACED", "LINK TRACED"}, "RUN TRACED", withLines},
		{"no optimizing", []string{"FORTRAN/NOOPTIMIZE TRACED", "LINK TRACED"}, "RUN TRACED", withLines},
		{"debug", []string{"FORTRAN/DEBUG/NOOPTIMIZE TRACED", "LINK/DEBUG TRACED"}, "RUN/NODEBUG TRACED", withLines},
		{"debug object, plain link", []string{"FORTRAN/DEBUG/NOOPTIMIZE TRACED", "LINK TRACED"}, "RUN TRACED", noLines},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, command := range tc.commands {
				buf.Reset()
				shareFindRun(t, d, command)

				if out := buf.String(); out != "" {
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

// tracebackLine returns the line column of a traceback's line for routine of
// module TRACED.
func tracebackLine(out, routine string) (string, bool) {
	for _, line := range strings.Split(out, "\n") {
		if len(line) < 53 || strings.TrimSpace(line[:15]) != "TRACED" || strings.TrimSpace(line[16:47]) != routine {
			continue
		}

		return strings.TrimSpace(line[47:53]), true
	}

	return "", false
}

// expandedSource is a program whose calls /OPTIMIZE expands in line: OUTER's
// code is written where TRACED calls it, and INNER's inside that, so the image
// calls neither (docs/planning/PHASE-206 - FORTRAN performance.md, subtask 11).
// A traceback must still show a row for each, at its own line: INNER's at the
// call of LIB$STOP on line 13, OUTER's at line 9, TRACED's at line 3.
const expandedSource = `C     A traceback names a routine whose call was expanded in line.
      PROGRAM TRACED
      CALL OUTER(3)
      END

      SUBROUTINE OUTER(N)
      INTEGER N, M
      M = N * 2
      CALL INNER(M)
      END

      SUBROUTINE INNER(M)
      IF (M .GT. 0) CALL LIB$STOP(%VAL(44))
      END
`

// TestFortranTracebackExpanded holds the traceback of a program whose calls
// were expanded in line to the rows the calls would have had, and checks that
// they were expanded: all three rows are in TRACED's code, at one PC.
func TestFortranTracebackExpanded(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	d, c, buf := shareFindConsole(t, false)

	if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]TRACED.FOR"},
		rms.TextRecords, splitSource(expandedSource)); err != nil {
		t.Fatal(err)
	}

	deleteFilesAfter(t, d, "TRACED")

	for _, command := range []string{"FORTRAN TRACED", "LINK TRACED"} {
		buf.Reset()
		shareFindRun(t, d, command)

		if out := buf.String(); out != "" {
			t.Fatalf("%s said:\n%s", command, out)
		}
	}

	buf.Reset()
	_ = d.Dispatch("RUN TRACED")
	out := buf.String()

	for routine, line := range map[string]string{"INNER": "13", "OUTER": "9", "TRACED": "3"} {
		if got, ok := tracebackLine(out, routine); !ok || got != line {
			t.Errorf("%s's line is %q (found %v), want %q, in:\n%s", routine, got, ok, line, out)
		}
	}

	// One PC for all three rows: the one call there is, of LIB$STOP, is in
	// TRACED's own code.
	places := map[string]bool{}

	for _, line := range strings.Split(out, "\n") {
		if fields := strings.Fields(line); len(fields) == 5 && fields[0] == "TRACED" {
			places[fields[4]] = true
		}
	}

	if len(places) != 1 {
		t.Errorf("the rows are at %d places, want 1 (were the calls expanded?):\n%s", len(places), out)
	}
}
