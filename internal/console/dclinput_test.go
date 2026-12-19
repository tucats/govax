package console

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vmserrors"
)

// skpdatLine and ivvaluLine are CLI$_SKPDAT's and CLI$_IVVALU's
// messages, as a procedure shows them.
const (
	skpdatLine = `%DCL-W-SKPDAT, image data (records not beginning with "$") ignored` + "\n"
	ivvaluLine = "%DCL-W-IVVALU, invalid value syntax - see command documentation\n"
)

// typeCommand writes text as a host file and returns a TYPE command that
// types it: a command that runs an image, as VMS's TYPE.EXE is, after
// which DCL skips a procedure's data lines, where after WRITE, which is
// DCL's own, it reads the next line as a command.
func typeCommand(t *testing.T, text string) string {
	t.Helper()

	return "TYPE " + writeProcedure(t, t.TempDir(), "TEXT.TXT", text)
}

// runInputProcedure writes lines as a command procedure, runs it, and
// returns what it wrote. A failure the procedure has already shown is
// not an error here.
func runInputProcedure(t *testing.T, lines ...string) string {
	t.Helper()

	d, _, buf := newCommandDispatcher(t)
	proc := writeProcedure(t, t.TempDir(), "input.com", lines...)

	if err := d.Dispatch("@" + proc); err != nil && !vmserrors.MessageInhibited(err) {
		t.Fatalf("@input: %v", err)
	}

	return buf.String()
}

// TestProcedureInput_data: what reads a procedure's data lines, and what
// becomes of those nothing reads (dclinput.go).
func TestProcedureInput_data(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		lines []string
		want  string
	}{
		{
			// TYPE SYS$INPUT reads the data up to the next "$" line,
			// blank and indented lines as they are.
			name:  "type",
			lines: []string{"$ TYPE SYS$INPUT", "one", "", "  two", `$ WRITE SYS$OUTPUT "after"`},
			want:  "one\n\n  two\nafter\n",
		},
		{
			name:  "type with a colon, after IF's THEN",
			lines: []string{"$ IF 1 THEN TYPE SYS$INPUT:", "one", `$ WRITE SYS$OUTPUT "after"`},
			want:  "one\nafter\n",
		},
		{
			// A logical name that translates to SYS$INPUT, directly or
			// through another, is the input too (RMS's iterative
			// translation).
			name: "logical names",
			lines: []string{"$ DEFINE INFILE SYS$INPUT", "$ DEFINE OTHER INFILE:", "$ TYPE INFILE", "one",
				"$ TYPE OTHER", "two", `$ WRITE SYS$OUTPUT "after"`},
			want: "one\ntwo\nafter\n",
		},
		{
			// An EOD line ends the input and is used up; the data
			// after it, which TYPE doesn't read, is skipped.
			name:  "EOD",
			lines: []string{"$ TYPE SYS$INPUT", "one", "$ EOD", "two", `$ WRITE SYS$OUTPUT "after"`},
			want:  "one\n" + skpdatLine + "after\n",
		},
		{
			// DECK makes "$" lines data, up to EOD.
			name:  "DECK",
			lines: []string{"$ TYPE SYS$INPUT", "$ DECK", `$ WRITE SYS$OUTPUT "x"`, "plain", "$ EOD", `$ WRITE SYS$OUTPUT "after"`},
			want:  "$ WRITE SYS$OUTPUT \"x\"\nplain\nafter\n",
		},
		{
			// /DOLLARS's string ends the deck instead, and an EOD
			// line inside it is data.
			name:  "DECK/DOLLARS",
			lines: []string{"$ TYPE SYS$INPUT", `$ DECK/DOLL="%%"`, "$ EOD", "%% the end", `$ WRITE SYS$OUTPUT "after"`},
			want:  "$ EOD\nafter\n",
		},
		{
			// DECK read by DCL itself is IVVALU, a warning, and starts
			// no deck; EOD does nothing (VMS 7.3, testdata/dcl50's I3).
			name: "DECK as a command",
			lines: []string{`$ WRITE SYS$OUTPUT "a"`, "$ DECK", "$ " + typeCommand(t, "run"), `WRITE SYS$OUTPUT "data"`, "$ EOD", `$ WRITE SYS$OUTPUT "b"`,
				`$ DECK/DOLLARS="%%"`, `WRITE SYS$OUTPUT "read"`},
			want: "a\n" + ivvaluLine + "run\n" + skpdatLine + "b\n" + ivvaluLine + "read\n",
		},
		{
			// A lone "$" ends the run of an image's data DCL skips: the
			// data after it is a command (VMS 7.3, I8); a comment too.
			name: "a lone dollar",
			lines: []string{"$ TYPE SYS$INPUT", "one", "$", `WRITE SYS$OUTPUT "read"`, "$ " + typeCommand(t, "a"), "skipped",
				"$ ! a comment", `WRITE SYS$OUTPUT "read too"`},
			want: "one\nread\na\n" + skpdatLine + "read too\n",
		},
		{
			// A "$" after blanks or a tab is data (VMS 7.3, I8).
			name:  "indented dollars",
			lines: []string{"$ TYPE SYS$INPUT", "  $ blanks", "\t$ tab", `$ WRITE SYS$OUTPUT "after"`},
			want:  "  $ blanks\n\t$ tab\nafter\n",
		},
		{
			// After one of DCL's own commands, a data line is a command
			// (VMS 7.3, testdata/dcl50's V6).
			name:  "data after an assignment",
			lines: []string{"$ X = 1", `WRITE SYS$OUTPUT "a command"`, `$ WRITE SYS$OUTPUT "after"`},
			want:  "a command\nafter\n",
		},
		{
			name:  "data at the start",
			lines: []string{`WRITE SYS$OUTPUT "a command"`},
			want:  "a command\n",
		},
		{
			// After an image, data is skipped.
			name:  "data after an image",
			lines: []string{"$ " + typeCommand(t, "a"), `WRITE SYS$OUTPUT "data"`, "more", `$ WRITE SYS$OUTPUT "b"`},
			want:  "a\n" + skpdatLine + "b\n",
		},
		{
			// Image verification shows each line as it is read, before
			// TYPE types it; procedure verification is off.
			name:  "image verification",
			lines: []string{"$ SET VERIFY=(NOPROCEDURE,IMAGE)", "$ TYPE SYS$INPUT", "one", "two", "$ SET NOVERIFY"},
			want:  "one\none\ntwo\ntwo\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := runInputProcedure(t, tc.lines...); got != tc.want {
				t.Errorf("output:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

// TestProcedureInput_dataAfterFailure: the data lines after an image
// that failed are skipped, with one SKPDAT warning, before the ON action
// that the failure sets off: VMS 7.1 warned of CREATE's data line before
// its error ended the subroutine (testdata/vol194's F02).
func TestProcedureInput_dataAfterFailure(t *testing.T) {
	t.Parallel()

	missing := `TYPE "` + filepath.Join(t.TempDir(), "MISSING.TXT") + `"`

	for _, tc := range []struct {
		name  string
		lines []string
		after string
	}{
		{
			// The action ends the procedure: the warning, and nothing
			// after it.
			name:  "exit",
			lines: []string{"$ ON WARNING THEN EXIT", "$ " + missing, "data", "more", `$ WRITE SYS$OUTPUT "b"`},
			after: skpdatLine,
		},
		{
			// The action goes on in the procedure: the lines are gone,
			// warned of once.
			name: "goto",
			lines: []string{"$ ON WARNING THEN GOTO L", "$ " + missing, "data", `$ WRITE SYS$OUTPUT "b"`,
				`$L: WRITE SYS$OUTPUT "at L"`},
			after: skpdatLine + "at L\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runInputProcedure(t, tc.lines...)

			if i := strings.Index(got, "%DCL-W-SKPDAT"); i < 0 || !strings.HasPrefix(got[:i], "%TYPE-") || got[i:] != tc.after {
				t.Errorf("output:\n%s\nwant TYPE's message, then:\n%s", got, tc.after)
			}
		})
	}
}

// TestProcedureInput_nested: a nested procedure's TYPE SYS$INPUT reads
// its own data lines, and the outer procedure's input is its own again
// when it returns; a data line after the @ is a command, @ being DCL's.
func TestProcedureInput_nested(t *testing.T) {
	t.Parallel()
	d, _, buf := newCommandDispatcher(t)
	dir := t.TempDir()

	inner := writeProcedure(t, dir, "inner.com", "$ TYPE SYS$INPUT", "inner data")
	outer := writeProcedure(t, dir, "outer.com", "$ @"+inner, `WRITE SYS$OUTPUT "outer command"`,
		"$ TYPE SYS$INPUT", "outer data")

	if err := d.Dispatch("@" + outer); err != nil {
		t.Fatalf("@outer: %v", err)
	}

	if want := "inner data\nouter command\nouter data\n"; buf.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", buf.String(), want)
	}
}

// TestProcedureInput_terminal: at the terminal, TYPE SYS$INPUT types
// what is typed, to the end of the input; DECK is IVVALU, and EOD does
// nothing, leaving $STATUS as it was (VMS 7.3, testdata/dcl50's I3).
func TestProcedureInput_terminal(t *testing.T) {
	t.Parallel()
	d, c, buf := newCommandDispatcher(t)
	c.In = strings.NewReader("typed one\ntyped two\n")

	if err := d.Dispatch("DECK"); !errors.Is(err, vmserrors.New(vmserrors.CLI_IVVALU)) {
		t.Errorf("DECK: %v, want IVVALU", err)
	}

	deckStatus := c.Status()
	// VMS 7.3 gave %X00038088, CLI$_IVVALU.
	if deckStatus&^stsInhibitMsg != 0x00038088 {
		t.Errorf("$STATUS after DECK: %08X, want %%X00038088", deckStatus)
	}

	for _, line := range []string{"EOD", "TYPE SYS$INPUT"} {
		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}

		if line == "EOD" && c.Status() != deckStatus {
			t.Errorf("$STATUS after EOD: %08X, want DECK's", c.Status())
		}
	}

	if want := "typed one\ntyped two\n"; buf.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", buf.String(), want)
	}
}


// TestIsInputStream: SYS$INPUT by name and through logical names, and
// names that lead elsewhere.
func TestIsInputStream(t *testing.T) {
	t.Parallel()
	d, c, _ := newCommandDispatcher(t)

	for _, line := range []string{
		"DEFINE INFILE SYS$INPUT", "DEFINE OTHER INFILE:", "DEFINE AFILE SYS$INPUT:[DIR]X.DAT",
		"DEFINE LOOP1 LOOP2", "DEFINE LOOP2 LOOP1",
	} {
		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}

	for spec, want := range map[string]bool{
		"SYS$INPUT": true, "sys$input:": true, "INFILE": true, "OTHER:": true,
		"AFILE": false, "SYS$INPUT:X.DAT": false, "LOOP1": false, "NOSUCH": false, "X.DAT": false,
	} {
		if got := c.IsInputStream(spec); got != want {
			t.Errorf("IsInputStream(%q) = %v, want %v", spec, got, want)
		}
	}
}
