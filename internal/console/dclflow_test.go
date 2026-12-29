package console

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dclshell"
	"github.com/tucats/govax/internal/vmserrors"
)

// Tests of labels and GOTO (dcllabel.go), IF blocks (dclif.go), and GOSUB
// and CALL (dclcall.go), from the User's Manual's rules and examples
// (13.2, 14.16, 14.17).

// runFlow runs a procedure of lines, as runStatusProcedure does, and
// returns its output.
func runFlow(t *testing.T, lines ...string) string {
	t.Helper()

	_, out, _ := runStatusProcedure(t, lines...)

	return out
}

// TestGotoLoop: a backward GOTO makes a loop (14.19), and a forward one
// passes over lines; a label may have a command after it.
func TestGotoLoop(t *testing.T) {
	t.Parallel()
	out := runFlow(t,
		"$ N = 0",
		"$ LOOP:",
		"$ N = N + 1",
		"$ IF N .LT. 3 THEN GOTO LOOP",
		`$ GOTO SHOW_IT`,
		`$ WRITE SYS$OUTPUT "passed over"`,
		`$ SHOW_IT: WRITE SYS$OUTPUT "N=''N'"`)

	if out != "N=3\n" {
		t.Errorf("output %q, want N=3", out)
	}
}

// TestGotoDuplicateLabels: of duplicate labels, GOTO goes to the one DCL
// processed last, or, when none has been, to the nearest after it
// (13.2.2's three rules).
func TestGotoDuplicateLabels(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		lines []string
		want  string
	}{
		{"all follow", []string{
			"$ GOTO A",
			`$ A: WRITE SYS$OUTPUT "first"`,
			"$ EXIT",
			`$ A: WRITE SYS$OUTPUT "second"`,
		}, "first\n"},
		{"before and after", []string{
			"$ N = 0",
			`$ A: WRITE SYS$OUTPUT "first"`,
			"$ N = N + 1",
			"$ IF N .EQ. 2 THEN EXIT",
			"$ GOTO A",
			`$ A: WRITE SYS$OUTPUT "second"`,
		}, "first\nfirst\n"},
		{"all precede", []string{
			"$ N = 0",
			`$ A: WRITE SYS$OUTPUT "one"`,
			`$ A: WRITE SYS$OUTPUT "two"`,
			"$ N = N + 1",
			"$ IF N .LT. 2 THEN GOTO A",
		}, "one\ntwo\ntwo\n"},
	} {
		if out := runFlow(t, tc.lines...); out != tc.want {
			t.Errorf("%s: output %q, want %q", tc.name, out, tc.want)
		}
	}
}

// TestGotoMissingLabel: a label that isn't there is USGOTO, and the
// procedure ends, at its end of file, with USGOTO's status marked as
// shown (VMS 7.3, round 5); an ON action can still take it somewhere.
func TestGotoMissingLabel(t *testing.T) {
	t.Parallel()
	err, out, status := runStatusProcedure(t, "$ GOTO NOWHERE", `$ WRITE SYS$OUTPUT "after"`)
	if strings.Count(out, "%DCL-W-USGOTO") != 1 || strings.Contains(out, "after") ||
		dclshell.VMSCondition(vmserrors.CLI_USGOTO)|stsInhibitMsg != status || !vmserrors.MessageInhibited(err) {
		t.Errorf("output %q, $STATUS %08X, @ %v; want USGOTO once, and the end", out, status, err)
	}

	out = runFlow(t,
		"$ GOTO START",
		"$ HANDLER:",
		`$ WRITE SYS$OUTPUT "handled"`,
		"$ EXIT",
		"$ START:",
		"$ ON WARNING THEN GOTO HANDLER",
		"$ GOTO NOWHERE",
		`$ WRITE SYS$OUTPUT "after"`)

	if !strings.Contains(out, "USGOTO") || !strings.HasSuffix(out, "handled\n") {
		t.Errorf("with ON WARNING THEN GOTO: %q, want USGOTO, then handled", out)
	}
}

// TestGotoBlocks: a label inside an IF block the GOTO isn't in isn't a
// target (14.16.5's example), and going out of a block closes it.
func TestGotoBlocks(t *testing.T) {
	t.Parallel()
	out := runFlow(t,
		"$ GOTO TEST_1",
		"$ EXIT",
		"$ IF 1.EQ.1",
		`$       THEN WRITE SYS$OUTPUT "What are we doing here?"`,
		"$ TEST_1:",
		`$       WRITE SYS$OUTPUT "Got to the label"`,
		"$ ENDIF",
		"$ EXIT")

	if !strings.Contains(out, "USGOTO") || strings.Contains(out, "Got to") {
		t.Errorf("into a block: %q, want USGOTO", out)
	}

	out = runFlow(t,
		"$ IF 1",
		"$ THEN",
		"$     GOTO OUT",
		`$     WRITE SYS$OUTPUT "no"`,
		"$ ENDIF",
		"$ OUT:",
		"$ ENDIF")

	if strings.Contains(out, "no") || !strings.Contains(out, "INVIFNEST") {
		t.Errorf("out of a block: %q, want the block closed (the second ENDIF INVIFNEST)", out)
	}

	// Within the block it's in, a label after an inner block's ENDIF, and
	// one already run past, are targets.
	out = runFlow(t,
		"$ N = 0",
		"$ IF 1",
		"$ THEN",
		"$ AGAIN:",
		"$     N = N + 1",
		"$     IF N .LT. 3 THEN GOTO AGAIN",
		"$     GOTO DONE",
		"$     IF 1",
		"$     THEN",
		"$     ENDIF",
		`$ DONE: WRITE SYS$OUTPUT "N=''N'"`,
		"$ ENDIF",
		`$ WRITE SYS$OUTPUT "end"`)

	if out != "N=3\nend\n" {
		t.Errorf("within a block: %q", out)
	}
}

// TestLabelsAtTerminal: at command level 0 a label is ignored, with
// NOLBLS, and GOTO has nothing to search.
func TestLabelsAtTerminal(t *testing.T) {
	t.Parallel()
	d, _, buf := newCommandDispatcher(t)

	// The message names the label, and the line is no command: it
	// returns no failure, with or without a command after the label
	// (VMS 7.1, testdata/dcl211's L20).
	nolbls := "%DCL-W-NOLBLS, label ignored - use only within command procedures\n \\HERE:\\\n"

	if err := d.Dispatch("HERE:"); err != nil || buf.String() != nolbls {
		t.Errorf("a label: %v, %q", err, buf.String())
	}

	buf.Reset()

	if err := d.Dispatch(`HERE: WRITE SYS$OUTPUT "run"`); err != nil || buf.String() != nolbls+"run\n" {
		t.Errorf("a label and a command: %v, %q", err, buf.String())
	}

	if err := d.Dispatch("GOTO HERE"); !hasStatus(err, vmserrors.CLI_USGOTO) {
		t.Errorf("GOTO: %v, want USGOTO", err)
	}

	// An assignment isn't a label.
	if err := d.Dispatch("X:=1"); err != nil {
		t.Errorf("X:=1: %v", err)
	}
}

// TestIfBlocks: the THEN branch or the ELSE branch runs, THEN and ELSE
// may carry a command, blocks nest, and the lines of a branch that
// doesn't run are passed over unread: not substituted, data and all.
func TestIfBlocks(t *testing.T) {
	t.Parallel()
	out := runFlow(t,
		"$ IF 0",
		"$ THEN",
		`$     WRITE SYS$OUTPUT "'F$BOGUS()'"`,
		"some data",
		"$     IF 1",
		"$     THEN",
		`$         WRITE SYS$OUTPUT "inner"`,
		"$     ELSE",
		`$         WRITE SYS$OUTPUT "inner else"`,
		"$     ENDIF",
		`$ ELSE WRITE SYS$OUTPUT "else command"`,
		`$     WRITE SYS$OUTPUT "else"`,
		"$ ENDIF",
		`$ IF "yes"`,
		`$ THEN WRITE SYS$OUTPUT "then command"`,
		`$     WRITE SYS$OUTPUT "then"`,
		"$     IF 0",
		"$     THEN",
		`$         WRITE SYS$OUTPUT "no"`,
		"$     ENDIF",
		"$ ELSE",
		`$     WRITE SYS$OUTPUT "no"`,
		"$ ENDI",
		`$ WRITE SYS$OUTPUT "done"`)

	if out != "else command\nelse\nthen command\nthen\ndone\n" {
		t.Errorf("output:\n%s", out)
	}
}

// TestIfBlockErrors: commands between a block's IF and its THEN are
// passed over, and an ENDIF there is INVIFNEST, closing the block; THEN
// and ENDIF out of place are INVIFNEST, and the procedure goes on; an
// ELSE with no block open is INVIFNEST and ends the procedure, SET NOON
// or not (VMS 7.1, testdata/dcl211's L07); IF 1 THEN alone does nothing;
// blocks nest 15 deep (VMS 7.3, round 5).
func TestIfBlockErrors(t *testing.T) {
	t.Parallel()

	out := runFlow(t, "$ SET NOON", "$ THEN", `$ WRITE SYS$OUTPUT "a"`, "$ ENDIF", `$ WRITE SYS$OUTPUT "b"`)
	if strings.Count(out, "INVIFNEST") != 2 || !strings.Contains(out, "a\n") || !strings.HasSuffix(out, "b\n") {
		t.Errorf("THEN and ENDIF alone:\n%s", out)
	}

	_, out, status := runStatusProcedure(t, "$ SET NOON", "$ ELSE", `$ WRITE SYS$OUTPUT "no"`)
	if strings.Count(out, "INVIFNEST") != 1 || strings.Contains(out, "no\n") || status != 0x1003894A {
		t.Errorf("ELSE alone: $STATUS %08X\n%s", status, out)
	}

	out = runFlow(t, "$ SET NOON", "$ IF 1", `$ WRITE SYS$OUTPUT "x"`, "$ ENDIF", `$ WRITE SYS$OUTPUT "after"`)
	if strings.Contains(out, "x\n") || strings.Count(out, "INVIFNEST") != 1 || !strings.HasSuffix(out, "after\n") {
		t.Errorf("a command and an ENDIF before THEN:\n%s", out)
	}

	// A second operand where THEN belongs is two operands with no
	// operator, and the message's second line is the word after it
	// (VMS 7.1, testdata/dcl211b's I11).
	out = runFlow(t, "$ SET NOON", "$ IF 1 2", "$ IF 1 THEN", `$ WRITE SYS$OUTPUT "after"`)
	if strings.Count(out, "EXPSYN") != 1 || strings.Count(out, "%DCL") != 1 || !strings.HasSuffix(out, "after\n") {
		t.Errorf("IF 1 2, and IF 1 THEN:\n%s", out)
	}

	out = runFlow(t, "$ SET NOON", "$ X = 5", `$ IF 1 X THEN WRITE SYS$OUTPUT "no"`, `$ IF 1 "TEXT" THEN WRITE SYS$OUTPUT "no"`,
		"$ IF 1 )", `$ WRITE SYS$OUTPUT "after"`)
	if strings.Count(out, "EXPSYN") != 2 || strings.Count(out, ` \THEN\`) != 2 || strings.Count(out, "NOTHEN") != 1 ||
		strings.Contains(out, "no\n") || !strings.HasSuffix(out, "after\n") {
		t.Errorf("an operand where THEN belongs:\n%s", out)
	}

	lines := []string{"$ SET NOON"}
	for range dclshell.MaxIfBlocks + 1 {
		lines = append(lines, "$ IF 1", "$ THEN")
	}

	lines = append(lines, `$ WRITE SYS$OUTPUT "deep"`)

	out = runFlow(t, lines...)
	if strings.Count(out, "INVIFNEST") != 1 || !strings.Contains(out, "deep\n") {
		t.Errorf("%d blocks:\n%s", dclshell.MaxIfBlocks+1, out)
	}
}

// TestIfBlocksAtTerminal: a block needs a procedure. At the terminal
// the IF, its THEN, its ELSE, and its ENDIF are each INVIFNEST, and no
// branch runs (VMS 7.1, testdata/dcl211's L21). An IF with its THEN on
// the same line works there.
func TestIfBlocksAtTerminal(t *testing.T) {
	t.Parallel()
	d, _, buf := newCommandDispatcher(t)

	for _, line := range []string{"IF 1", `THEN WRITE SYS$OUTPUT "a"`, `ELSE WRITE SYS$OUTPUT "b"`, "ENDIF"} {
		if err := d.Dispatch(line); !hasStatus(err, vmserrors.CLI_INVIFNEST) {
			t.Errorf("%s: %v, want INVIFNEST", line, err)
		}
	}

	if err := d.Dispatch(`IF 1 THEN WRITE SYS$OUTPUT "c"`); err != nil {
		t.Fatal(err)
	}

	if buf.String() != "c\n" {
		t.Errorf("output %q, want c", buf.String())
	}
}

// TestIfKeepsStatus: IF, THEN, ELSE, and ENDIF leave $STATUS alone, so a
// block can test the command before it.
func TestIfKeepsStatus(t *testing.T) {
	t.Parallel()
	_, out, status := runStatusProcedure(t,
		"$ FOOBAR",
		"$ IF .NOT. $STATUS",
		"$ THEN",
		`$     WRITE SYS$OUTPUT "failed"`,
		"$     IF 1 THEN CONTINUE",
		"$     X = 1",
		"$ ENDIF",
		"$ IF 1",
		"$ THEN",
		"$ ELSE",
		"$ ENDIF")

	if !strings.HasSuffix(out, "failed\n") || status != dclshell.CLINormal {
		t.Errorf("output %q, $STATUS %08X", out, status)
	}

	_, _, status = runStatusProcedure(t, "$ FOOBAR", "$ IF 1", "$ THEN", "$ ELSE", "$ ENDIF")
	if status != statusIvverb {
		t.Errorf("$STATUS %08X after the block, want IVVERB's", status)
	}
}

// TestGosub: GOSUB and RETURN, nested, with RETURN's status (14.16.6's
// GOSUB.COM).
func TestGosub(t *testing.T) {
	t.Parallel()
	out := runFlow(t,
		"$ GOSUB TEST1",
		`$ WRITE SYS$OUTPUT "back ''$STATUS'"`,
		"$ EXIT",
		"$ TEST1:",
		`$     WRITE SYS$OUTPUT "This is GOSUB level 1."`,
		"$     GOSUB TEST2",
		"$     RETURN %X3",
		"$ TEST2:",
		`$     WRITE SYS$OUTPUT "This is GOSUB level 2."`,
		"$     RETURN")

	if out != "This is GOSUB level 1.\nThis is GOSUB level 2.\nback %X00000003\n" {
		t.Errorf("output:\n%s", out)
	}

	// RETURN puts back the blocks open at the GOSUB.
	out = runFlow(t,
		"$ IF 1",
		"$ THEN",
		"$     GOSUB S",
		"$ ELSE",
		`$     WRITE SYS$OUTPUT "no"`,
		"$ ENDIF",
		`$ WRITE SYS$OUTPUT "end"`,
		"$ EXIT",
		"$ S:",
		"$ IF 0",
		"$ THEN",
		"$     RETURN",
		"$ ENDIF",
		"$ RETURN")

	if out != "end\n" {
		t.Errorf("blocks: %q", out)
	}
}

// TestGosubErrors: RETURN without GOSUB, a missing label (the end of the
// procedure), GOSUBs too deep (15 run, the 16th refused: VMS 7.3), and
// GOSUB and RETURN at the terminal.
func TestGosubErrors(t *testing.T) {
	t.Parallel()
	// RETURN with no GOSUB says nothing, and the procedure goes on (VMS
	// 7.3 showed nothing: testdata/msg157's D32).
	if out := runFlow(t, "$ RETURN", `$ WRITE SYS$OUTPUT "after"`); out != "after\n" {
		t.Errorf("RETURN: %q, want nothing, and on", out)
	}

	if out := runFlow(t, "$ GOSUB NOWHERE", `$ WRITE SYS$OUTPUT "after"`); !strings.Contains(out, "%DCL-W-USGOSUB") || strings.Contains(out, "after") {
		t.Errorf("GOSUB NOWHERE: %q, want USGOSUB, and the end", out)
	}

	out := runFlow(t, "$ N = 0", "$ R:", "$ N = N + 1", "$ GOSUB R", `$ WRITE SYS$OUTPUT "N=''N'"`)
	if strings.Count(out, "GOSUBMAX") != 1 || !strings.HasSuffix(out, "N=16\n") {
		t.Errorf("too deep: %q", out)
	}

	d, _, _ := newCommandDispatcher(t)
	if err := d.Dispatch("GOSUB X"); !hasStatus(err, vmserrors.CLI_INVGOSUB) {
		t.Errorf("at the terminal: %v, want INVGOSUB", err)
	}

	// RETURN at the terminal is silent: without a status it marks
	// $STATUS as shown, and with one it sets it (VMS 7.3, round 6).
	_ = d.Dispatch("FROBNICATE")

	if err := d.Dispatch("RETURN"); err != nil || d.Console.Status() != 0x10038090 {
		t.Errorf("RETURN at the terminal: %v, $STATUS %08X, want %08X", err, d.Console.Status(), 0x10038090)
	}

	if err := d.Dispatch("RETURN 3"); err != nil || d.Console.Status() != 3 {
		t.Errorf("RETURN 3 at the terminal: %v, $STATUS %08X, want 3", err, d.Console.Status())
	}
}

// TestCall: CALL runs a subroutine at a new level with its parameters;
// running the procedure line by line passes over subroutines; EXIT's
// status is CALL's (14.17).
func TestCall(t *testing.T) {
	t.Parallel()
	err, out, status := runStatusProcedure(t,
		"$ SHOW_IT: SUBROUTINE",
		`$     WRITE SYS$OUTPUT "''P1' ''P2'"`,
		"$     X = 1",
		"$     NESTED: SUBROUTINE",
		`$         WRITE SYS$OUTPUT "nested"`,
		"$     ENDSUBROUTINE",
		"$     CALL NESTED",
		"$ ENDSUBROUTINE",
		`$ WRITE SYS$OUTPUT "main"`,
		`$ CALL SHOW_IT "Hello there" two`,
		`$ WRITE SYS$OUTPUT "after [''P1'] [''X']"`,
		"$ CALL FAILS",
		"$ EXIT",
		"$ FAILS: SUBROUTINE",
		"$     EXIT 3",
		`$     WRITE SYS$OUTPUT "no"`,
		"$ ENDSUBROUTINE")

	if err != nil || out != "main\nHello there TWO\nnested\nafter [] []\n" || status != 3|stsInhibitMsg {
		t.Errorf("@: %v, $STATUS %08X, output:\n%s", err, status, out)
	}
}

// TestCallOutward: a subroutine may CALL a subroutine outside it, as VMS
// 7.1 did (testdata/lib158's round 3, D1): the search goes on in the
// calling level, then in the one that called it. The target may come
// before the outer CALL or after it, and the subroutine goes on after
// its CALL with the target's status.
func TestCallOutward(t *testing.T) {
	t.Parallel()
	err, out, status := runStatusProcedure(t,
		"$ BEFORE: SUBROUTINE",
		`$     WRITE SYS$OUTPUT "before reached"`,
		"$ ENDSUBROUTINE",
		"$ CALL D1",
		`$ WRITE SYS$OUTPUT "back from D1"`,
		"$ EXIT",
		"$ D1: SUBROUTINE",
		"$     INNER: SUBROUTINE",
		"$         CALL AFTER",
		"$         CALL BEFORE",
		"$         EXIT 7",
		"$     ENDSUBROUTINE",
		"$     CALL INNER",
		`$     WRITE SYS$OUTPUT "D1 gave ''$STATUS'"`,
		"$ ENDSUBROUTINE",
		"$ AFTER: SUBROUTINE",
		`$     WRITE SYS$OUTPUT "after reached"`,
		"$     EXIT %X10010001",
		"$ ENDSUBROUTINE")

	want := "after reached\nbefore reached\nD1 gave %X00000007\nback from D1\n"
	if err != nil || out != want || status&1 != 1 {
		t.Errorf("@: %v, $STATUS %08X, output:\n%s", err, status, out)
	}
}

// TestCallErrors: a subroutine inside another can't be called from
// outside it (14.17.1.2's BAR); a label that isn't a SUBROUTINE's runs,
// then INVCALL;
// labels are local to the subroutine's level; a SUBROUTINE with no
// ENDSUBROUTINE; CALL at the terminal.
func TestCallErrors(t *testing.T) {
	t.Parallel()
	out := runFlow(t,
		"$ CALL BAR",
		"$ CALL PLAIN",
		"$ CALL OUTSIDE",
		`$ WRITE SYS$OUTPUT "after"`,
		"$ EXIT",
		"$ PLAIN:",
		"$ MAIN: SUBROUTINE",
		"$     BAR: SUBROUTINE",
		"$     ENDSUBROUTINE",
		"$ ENDSUBROUTINE",
		"$ OUTSIDE: SUBROUTINE",
		"$     GOTO PLAIN",
		"$ ENDSUBROUTINE")

	// A missing CALL target ends the procedure, as GOTO's does (VMS 7.3).
	if out != "%DCL-W-USCALL, CALL target BAR either missing, misspelled, or inaccessible\n" {
		t.Errorf("output:\n%s", out)
	}

	// A plain label runs at a new level, and CALL then fails with
	// INVCALL, an error that ends the procedure (VMS 7.3, round 6).
	if out := runFlow(t, "$ CALL PLAIN", `$ WRITE SYS$OUTPUT "after"`, "$ EXIT", "$ PLAIN:", `$ WRITE SYS$OUTPUT "at plain"`, "$ EXIT"); out != "at plain\n%DCL-E-INVCALL, invalid CALL nesting structure or data inconsistency detected\n" {
		t.Errorf("a plain label: %q", out)
	}

	// A label outside the subroutine isn't the subroutine's: its GOTO
	// ends the subroutine's level, and the CALL's procedure goes on.
	out = runFlow(t,
		"$ CALL OUTSIDE",
		`$ WRITE SYS$OUTPUT "after"`,
		"$ EXIT",
		"$ PLAIN:",
		"$ OUTSIDE: SUBROUTINE",
		"$     GOTO PLAIN",
		"$ ENDSUBROUTINE")

	if !strings.Contains(out, "USGOTO") || !strings.HasSuffix(out, "after\n") {
		t.Errorf("a GOTO out of a subroutine:\n%s", out)
	}

	// A SUBROUTINE with no ENDSUBROUTINE, reached line by line: the
	// search for its end fails as a GOTO's does, and the procedure ends
	// with INVCALL's status (VMS 7.1, testdata/dcl211's L12). Called, it
	// runs to the end of the file and returns (L10).
	_, out, status := runStatusProcedure(t, "$ SET NOON", "$ S: SUBROUTINE", `$ WRITE SYS$OUTPUT "no"`)
	if !strings.Contains(out, "USGOTO") || strings.Contains(out, "no\n") || status != 0x10038942 {
		t.Errorf("no ENDSUBROUTINE: $STATUS %08X, %q", status, out)
	}

	out = runFlow(t, "$ CALL S", `$ WRITE SYS$OUTPUT "after"`, "$ EXIT", "$ S: SUBROUTINE", `$ WRITE SYS$OUTPUT "in S"`)
	if out != "in S\nafter\n" {
		t.Errorf("a called subroutine with no ENDSUBROUTINE: %q", out)
	}

	if out := runFlow(t, "$ ENDSUBROUTINE"); !strings.Contains(out, "INVCALL") {
		t.Errorf("ENDSUBROUTINE alone: %q", out)
	}

	d, _, _ := newCommandDispatcher(t)
	if err := d.Dispatch("CALL X"); !hasStatus(err, vmserrors.CLI_INVCALL) {
		t.Errorf("at the terminal: %v, want INVCALL", err)
	}
}

// TestCallOutput: CALL/OUTPUT sends the subroutine's output to a file.
func TestCallOutput(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	log := filepath.Join(dir, "sub.log")

	out := runFlow(t,
		`$ CALL/OUTPUT="`+log+`" S "to the file"`,
		`$ WRITE SYS$OUTPUT "here"`,
		"$ EXIT",
		"$ S: SUBROUTINE",
		`$ WRITE SYS$OUTPUT "''P1'"`,
		"$ ENDSUBROUTINE")

	data, err := os.ReadFile(log)
	if err != nil || string(data) != "to the file\n" || out != "here\n" {
		t.Errorf("file %q (%v), output %q", data, err, out)
	}
}
