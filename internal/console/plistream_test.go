package console

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// GOVAX$PLIRTL's stream output (docs/planning/PHASE-120 - PLI first
// light.md, subtask 8): PUT [SKIP[(n)]] LIST to SYSPRINT, compiled by the
// PLI command and run, at the terminal (80 columns in the tests) and with
// SYS$OUTPUT a file (132), in both paging modes.

// pliLayout puts every kind of item the subset has: character constants
// and variables, decimal constants (FIXED DECIMAL(p), p+3 characters),
// FIXED BINARY variables and expressions (their converted precision's
// width, A.5.2), a FIXED BINARY(3) value too wide for its precision,
// lines continued by PUT without SKIP, SKIP(3), a line ending with a
// SKIP, and items that don't fit in the line or in any line.
const pliLayout = `LAYOUT: PROCEDURE OPTIONS(MAIN);
    DECLARE I FIXED BINARY(31), H FIXED BINARY(15), B FIXED BINARY(3);
    DECLARE S CHARACTER(8) INITIAL('ABCDEFGH');
    PUT LIST('first');
    PUT LIST(1, -1, 0, 12345);
    PUT SKIP(3) LIST(S, 'x');
    H = -32767; B = 100;
    PUT SKIP LIST(H, B, H+1, 2147483647, -2147483647);
    DO I = 1 TO 3;
        PUT SKIP LIST(I, I*I);
    END;
    PUT SKIP;
    PUT LIST((40)'*', (100)'-');
    PUT SKIP;
END LAYOUT;
`

// pliLayoutCommon is LAYOUT's output up to its last PUT, the same in both
// line sizes. Line 1 is the first PUT's, though it has no SKIP; SKIP(3)
// leaves two blank lines; each item after another starts at a tab stop
// (columns 1, 9, 17, ...) at least one blank past it; and the program's
// last PUT SKIP leaves no blank line at the end.
const pliLayoutCommon = "first      1      -1       0       12345\n" +
	"\n" +
	"\n" +
	"ABCDEFGH        x\n" +
	"   -32767          100     -32766          2147483647     -2147483647\n" +
	"             1               1\n" +
	"             2               4\n" +
	"             3               9\n" +
	"****************************************\n"

// TestPLIStream runs LAYOUT at the terminal, where the hundred hyphens
// don't fit after the stars and are split at 80, and with SYS$OUTPUT a
// file, a line of 132; SQUARES; and STOPS, whose line is written by the exit
// handler as STOP ends the image.
func TestPLIStream(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	eachLoader(t, func(t *testing.T, paging bool) {
		d, c, buf := shareFindConsole(t, paging)

		build := func(name, source string) {
			t.Helper()

			if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]" + name + ".PLI"}, rms.TextRecords, splitSource(source)); err != nil {
				t.Fatal(err)
			}

			shareFindRun(t, d, "PLI "+name)
			shareFindRun(t, d, "MACRO "+name)
			shareFindRun(t, d, "LINK "+name)

			if out := buf.String(); out != "" {
				t.Fatalf("PLI, MACRO, and LINK said:\n%s", out)
			}
		}

		const status = "  $STATUS == \"%X00000001\"\n"

		build("LAYOUT", pliLayout)

		want := pliLayoutCommon + strings.Repeat("-", 80) + "\n" + strings.Repeat("-", 20) + "\n" + status
		if got := shareRun(t, d, buf, "LAYOUT"); got != want {
			t.Errorf("LAYOUT at the terminal:\n%s\nwant:\n%s", got, want)
		}

		shareFindRun(t, d, "DEFINE/USER SYS$OUTPUT DUA1:[000000]LAYOUT.LIS")

		if got := shareRun(t, d, buf, "LAYOUT"); got != status {
			t.Errorf("LAYOUT to a file said:\n%s", got)
		}

		shareFindRun(t, d, "TYPE DUA1:[000000]LAYOUT.LIS")

		want = pliLayoutCommon + strings.Repeat("-", 100) + "\n"
		if got := buf.String(); got != want {
			t.Errorf("LAYOUT's file:\n%s\nwant:\n%s", got, want)
		}

		buf.Reset()

		// PLI.md's section 14 shows this one.
		build("SQUARES", `SQUARES: PROCEDURE OPTIONS(MAIN);
    DECLARE I FIXED BINARY(31);
    DO I = 1 TO 3;
        PUT SKIP LIST(I, I*I, 'squared');
    END;
END SQUARES;
`)

		want = "             1               1  squared\n" +
			"             2               4  squared\n" +
			"             3               9  squared\n" + status
		if got := shareRun(t, d, buf, "SQUARES"); got != want {
			t.Errorf("SQUARES:\n%s\nwant:\n%s", got, want)
		}

		build("STOPS", `STOPS: PROCEDURE OPTIONS(MAIN);
    PUT SKIP LIST('before', 'STOP');
    STOP;
    PUT SKIP LIST('after');
END STOPS;
`)

		want = "before  STOP\n" + status
		if got := shareRun(t, d, buf, "STOPS"); got != want {
			t.Errorf("STOPS:\n%s\nwant:\n%s", got, want)
		}
	})
}
