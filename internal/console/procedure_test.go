package console

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dclshell"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmserrors"
)

// writeProcedure writes a host command procedure of lines in dir, and
// returns its path quoted for an @ command (a host path has a "/" and
// lowercase letters, so DCL needs the quotes).
func writeProcedure(t *testing.T, dir, name string, lines ...string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	writeFile(t, path, strings.Join(lines, "\n")+"\n")

	return `"` + path + `"`
}

// TestProcedure_parameters: P1 to P8 are the procedure's local symbols,
// "" for those not given (User's Manual, 12.14's SHOW SYMBOL example).
func TestProcedure_parameters(t *testing.T) {
	t.Parallel()
	d, _, buf := newCommandDispatcher(t)
	proc := writeProcedure(t, t.TempDir(), "params.com", "$ SHOW SYMBOL/LOCAL/ALL")

	if err := d.Dispatch("@" + proc + ` one "Two Words" "" x"y"z`); err != nil {
		t.Fatal(err)
	}

	want := strings.Join([]string{
		`  P1 = "ONE"`,
		`  P2 = "Two Words"`,
		`  P3 = ""`,
		`  P4 = "XyZ"`,
		`  P5 = ""`,
		`  P6 = ""`,
		`  P7 = ""`,
		`  P8 = ""`,
	}, "\n") + "\n"

	if buf.String() != want {
		t.Errorf("SHOW SYMBOL/LOCAL/ALL in the procedure:\n%s\nwant:\n%s", buf.String(), want)
	}
}

// TestProcedure_symbolScope: a procedure's local symbols go when it ends,
// its global ones stay; it sees the levels outside it; and a nested
// procedure's P1 is its own (User's Manual, 12.10 and 14.4).
func TestProcedure_symbolScope(t *testing.T) {
	t.Parallel()
	d, c, buf := newCommandDispatcher(t)
	dir := t.TempDir()

	inner := writeProcedure(t, dir, "inner.com",
		"$ SHOW SYMBOL OUTER",
		"$ SHOW SYMBOL TERM",
		"$ SHOW SYMBOL P1",
		`$ INNER = "i"`,
		`$ INNER_GLOBAL == "ig"`,
	)

	outer := writeProcedure(t, dir, "outer.com",
		`$ OUTER = "o"`,
		`$ TERM = "changed"`,
		`$ OUTER_GLOBAL == "og"`,
		"$ @"+inner,
		"$ SHOW SYMBOL/LOCAL/ALL",
	)

	for _, line := range []string{`TERM = "t"`, "@" + outer + " first"} {
		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}

	for _, want := range []string{
		`  OUTER = "o"`,
		`  TERM = "changed"`,
		`  P1 = ""`,
		`  P1 = "FIRST"`,
	} {
		if !strings.Contains(buf.String(), want+"\n") {
			t.Errorf("output lacks %q:\n%s", want, buf.String())
		}
	}

	if strings.Contains(buf.String(), "INNER") {
		t.Errorf("the inner procedure's locals outlived it:\n%s", buf.String())
	}

	if c.CommandLevel() != 0 {
		t.Errorf("command level %d after the procedures, want 0", c.CommandLevel())
	}

	for name, want := range map[string]string{"TERM": "t", "OUTER_GLOBAL": "og", "INNER_GLOBAL": "ig"} {
		if got, ok := c.DCLSymbol(name); !ok || got != want {
			t.Errorf("%s = %q, %v at level 0; want %q", name, got, ok, want)
		}
	}

	for _, name := range []string{"OUTER", "INNER", "P1"} {
		if got, ok := c.DCLSymbol(name); ok {
			t.Errorf("%s = %q at level 0; want undefined", name, got)
		}
	}
}

// TestProcedure_exit: EXIT ends the procedure it's in, and the level
// above goes on; at the terminal it ends govax. LOGOUT ends govax from
// inside a procedure.
func TestProcedure_exit(t *testing.T) {
	t.Parallel()
	d, c, buf := newCommandDispatcher(t)
	dir := t.TempDir()

	inner := writeProcedure(t, dir, "inner.com", `$ WRITE SYS$OUTPUT "before"`, "$ EXIT", `$ WRITE SYS$OUTPUT "after"`)
	outer := writeProcedure(t, dir, "outer.com", "$ @"+inner, `$ WRITE SYS$OUTPUT "back"`)

	if err := d.Dispatch("@" + outer); err != nil {
		t.Fatal(err)
	}

	if got := buf.String(); got != "before\nback\n" || !c.Running() {
		t.Errorf("output %q, running %v; want %q, still running", got, c.Running(), "before\nback\n")
	}

	quits := writeProcedure(t, dir, "quits.com", "$ LOGOUT", `$ WRITE SYS$OUTPUT "after"`)
	caller := writeProcedure(t, dir, "caller.com", "$ @"+quits, `$ WRITE SYS$OUTPUT "back"`)

	buf.Reset()

	if err := d.Dispatch("@" + caller); err != nil {
		t.Fatal(err)
	}

	if buf.Len() != 0 || c.Running() || c.CommandLevel() != 0 {
		t.Errorf("after LOGOUT in a procedure: output %q, running %v, level %d; want none, ended, 0",
			buf.String(), c.Running(), c.CommandLevel())
	}

	d2, c2, _ := newCommandDispatcher(t)
	if err := d2.Dispatch("EXIT"); err != nil || c2.Running() {
		t.Errorf("EXIT at the terminal: %v, running %v; want govax ended", err, c2.Running())
	}
}

// TestProcedure_errorEndsProcedure: by DCL's default action an error ends
// the procedure, and the procedures that called it, with its message shown
// once; a warning is shown and the procedure goes on (User's Manual, 13.8).
func TestProcedure_errorEndsProcedure(t *testing.T) {
	t.Parallel()
	d, c, buf := newCommandDispatcher(t)
	dir := t.TempDir()

	inner := writeProcedure(t, dir, "inner.com", `$ WRITE SYS$OUTPUT "one"`, "$ SET QUANTUM X", `$ WRITE SYS$OUTPUT "two"`)
	outer := writeProcedure(t, dir, "outer.com", "$ @"+inner, `$ WRITE SYS$OUTPUT "outer after"`)

	err := d.Dispatch("@" + outer)
	if !errors.Is(err, vmserrors.New(vmserrors.CLI_BADPARAMETER)) || !vmserrors.MessageInhibited(err) {
		t.Errorf("@outer: %v, want CLI_BADPARAMETER with its message shown", err)
	}

	out := buf.String()
	if !strings.HasPrefix(out, "one\n%DCL-E-BADPARAMETER") || strings.Count(out, "BADPARAMETER") != 1 ||
		strings.Contains(out, "two") || strings.Contains(out, "outer after") {
		t.Errorf("output:\n%s\nwant one, then the message once, then nothing", out)
	}

	if c.CommandLevel() != 0 || !c.Running() {
		t.Errorf("level %d, running %v; want 0, running", c.CommandLevel(), c.Running())
	}

	warns := writeProcedure(t, dir, "warns.com", "$ @X 1 2 3 4 5 6 7 8 9", `$ WRITE SYS$OUTPUT "still here"`)

	buf.Reset()

	if err := d.Dispatch("@" + warns); err != nil {
		t.Errorf("a procedure with a warning: %v", err)
	}

	if out := buf.String(); !strings.Contains(out, "%DCL-W-DEFOVF") || !strings.HasSuffix(out, "still here\n") {
		t.Errorf("output:\n%s\nwant DEFOVF's warning, then still here", out)
	}
}

// TestProcedure_dataLines: data lines (records without a "$") that
// nothing reads are skipped, with one SKPDAT warning for each run of them,
// and the procedure goes on (User's Manual, 13.3 and 13.8).
func TestProcedure_dataLines(t *testing.T) {
	t.Parallel()
	d, _, buf := newCommandDispatcher(t)
	proc := writeProcedure(t, t.TempDir(), "data.com",
		"$ "+typeCommand(t, "a"), "1993", "", "1994", "$ "+typeCommand(t, "b"), "1995")

	// The procedure ends with SKPDAT's status, a warning whose message
	// has been shown.
	if err := d.Dispatch("@" + proc); !errors.Is(err, vmserrors.New(vmserrors.CLI_SKPDAT)) || !vmserrors.MessageInhibited(err) {
		t.Errorf("@data: %v, want SKPDAT, shown", err)
	}

	skpdat := `%DCL-W-SKPDAT, image data (records not beginning with "$") ignored` + "\n"
	if want := "a\n" + skpdat + "b\n" + skpdat; buf.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", buf.String(), want)
	}
}

// TestProcedure_output: /OUTPUT sends the procedure's output to a file,
// .LIS by default, and an error message to the terminal too (User's
// Manual, 13.6.4); the console's output is the terminal again after it.
// NL: discards the output.
func TestProcedure_output(t *testing.T) {
	t.Parallel()
	d, _, buf := newCommandDispatcher(t)
	dir := t.TempDir()

	inner := writeProcedure(t, dir, "inner.com", `$ WRITE SYS$OUTPUT "from inner"`)
	proc := writeProcedure(t, dir, "proc.com", `$ WRITE SYS$OUTPUT "to the file"`, "$ @"+inner, "$ SET QUANTUM X")
	result := filepath.Join(dir, "result")

	if err := d.Dispatch("@" + proc + `/OUTPUT="` + result + `"`); err == nil {
		t.Error("the procedure's error wasn't returned")
	}

	terminal := buf.String()
	if !strings.HasPrefix(terminal, "%DCL-E-BADPARAMETER") || strings.Contains(terminal, "to the file") {
		t.Errorf("terminal:\n%s\nwant only the error message", terminal)
	}

	data, err := os.ReadFile(result + ".lis")
	if err != nil {
		t.Fatal(err)
	}

	if got := string(data); got != "to the file\nfrom inner\n"+terminal {
		t.Errorf("result.lis:\n%s\nwant the output and the message", got)
	}

	buf.Reset()

	if err := d.Dispatch(`WRITE SYS$OUTPUT "terminal again"`); err != nil || buf.String() != "terminal again\n" {
		t.Errorf("after the procedure: %v, %q", err, buf.String())
	}

	buf.Reset()

	quiet := writeProcedure(t, dir, "quiet.com", `$ WRITE SYS$OUTPUT "discarded"`)
	if err := d.Dispatch("@" + quiet + "/OUTPUT=NL:"); err != nil || buf.Len() != 0 {
		t.Errorf("/OUTPUT=NL:: %v, terminal %q; want nothing shown", err, buf.String())
	}
}

// TestProcedure_volume: a procedure on a mounted volume, found through
// SET DEFAULT with .COM by default, its /OUTPUT file on the volume too.
func TestProcedure_volume(t *testing.T) {
	t.Parallel()
	d, c, buf := newCommandDispatcher(t)
	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:"); err != nil {
		t.Fatal(err)
	}

	records := [][]byte{[]byte(`$ WRITE SYS$OUTPUT "on the volume"`), []byte("$ SHOW SYMBOL P1")}
	if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "PROC.COM"}, rms.TextRecords, records); err != nil {
		t.Fatal(err)
	}

	if err := d.Dispatch("@PROC/OUTPUT=RESULT hello"); err != nil {
		t.Fatal(err)
	}

	if buf.Len() != 0 {
		t.Errorf("terminal %q, want nothing", buf.String())
	}

	if err := c.cmd().Type("RESULT.LIS", false, false); err != nil {
		t.Fatal(err)
	}

	if got := buf.String(); !strings.Contains(got, "on the volume\n") || !strings.Contains(got, `P1 = "HELLO"`) {
		t.Errorf("RESULT.LIS:\n%s", got)
	}

	// A file type with no name is a file named .LOG, as VMS 7.3 made one
	// (testdata/dcl50's round 1).
	buf.Reset()

	if err := d.Dispatch("@PROC/OUTPUT=.LOG"); err != nil {
		t.Fatal(err)
	}

	if err := c.cmd().Type(".LOG;1", false, false); err != nil {
		t.Fatal(err)
	}

	if got := buf.String(); !strings.Contains(got, "on the volume\n") {
		t.Errorf(".LOG:\n%s", got)
	}
}

// TestProcedure_hostNames: a host procedure is found with .COM added, and
// a name DCL uppercased is found in lowercase; a missing one is DCL's
// OPENIN with RMS$_FNF, its host name in quotes.
func TestProcedure_hostNames(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	d, c, _ := newCommandDispatcher(t)
	dir := t.TempDir()
	t.Chdir(dir)

	writeFile(t, filepath.Join(dir, "setr6.com"), "$ R6 == 7\n")

	if err := d.Dispatch("@setr6"); err != nil {
		t.Fatal(err)
	}

	if got, ok := c.Symbol("R6"); !ok || got != "7" {
		t.Errorf("R6 = %+v, %v; want 7", got, ok)
	}

	want := "DCL-E-OPENIN, error opening \"NOSUCH.COM\" as input\n-RMS-E-FNF, file not found"
	if err := d.Dispatch("@NOSUCH"); err == nil || err.Error() != want {
		t.Errorf("@NOSUCH: %v, want %q", err, want)
	}
}

// TestProcedure_depth: procedures nest at most 32 command levels deep,
// the terminal's among them; the @ that would make the 32nd fails with
// a warning, CLI_STKOVF, and each level goes on (VMS 7.3's run of
// testdata/dcl50).
func TestProcedure_depth(t *testing.T) {
	t.Parallel()
	d, c, buf := newCommandDispatcher(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "self.com")
	writeFile(t, path, `$ @"`+path+`"`+"\n"+`$ WRITE SYS$OUTPUT "after"`+"\n")

	if err := d.Dispatch(`@"` + path + `"`); err != nil {
		t.Errorf("a procedure that runs itself: %v", err)
	}

	if out := buf.String(); strings.Count(out, "STKOVF") != 1 || strings.Count(out, "after") != dclshell.MaxCommandLevels {
		t.Errorf("output:\n%s", out)
	}

	if c.CommandLevel() != 0 || c.SymbolLevels() != 1 {
		t.Errorf("level %d, %d symbol levels; want 0 and 1", c.CommandLevel(), c.SymbolLevels())
	}
}
