package console

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vmserrors"
)

// newCommandDispatcher returns a Dispatcher on the console grammar and the
// console's output buffer, emptied.
func newCommandDispatcher(t *testing.T) (*Dispatcher, *Console, *bytes.Buffer) {
	t.Helper()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))

	buf.Reset()

	return d, c, buf
}

// TestCommands_noEcho checks that the console's old ECHO is gone
// (docs/planning/PHASE-161 - print queues.md, Decision 2): a verb VMS
// hasn't. Its PRINT went too, for VMS's (subtask 9).
func TestCommands_noEcho(t *testing.T) {
	t.Parallel()
	d, _, buf := newCommandDispatcher(t)

	for _, line := range []string{`ECHO "a/b", 10 + 6`} {
		buf.Reset()

		if err := d.Dispatch(line); !errors.Is(err, vmserrors.New(vmserrors.CLI_IVVERB)) {
			t.Errorf("%s = %v, want IVVERB", line, err)
		}

		if buf.Len() != 0 {
			t.Errorf("%s printed %q", line, buf.String())
		}
	}
}

func TestCommands_helpAliases(t *testing.T) {
	t.Parallel()
	d, _, buf := newCommandDispatcher(t)

	for _, line := range []string{"HELP/NOPROMPT", "HEL/NOPROMPT"} {
		buf.Reset()

		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}

		if !strings.Contains(buf.String(), "govax is a VAX emulator") {
			t.Errorf("%s printed %q", line, buf.String())
		}
	}
}

func TestCommands_time(t *testing.T) {
	t.Parallel()
	d, c, buf := newCommandDispatcher(t)

	if err := d.Dispatch("TIME SET RADIX 8"); err != nil {
		t.Fatal(err)
	}

	if c.Radix != 8 {
		t.Errorf("radix %d, want 8", c.Radix)
	}

	if !strings.Contains(buf.String(), "Elapsed time:") {
		t.Errorf("TIME printed %q", buf.String())
	}

	buf.Reset()

	if err := d.Dispatch("TIME"); err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(buf.String(), "Time is ") {
		t.Errorf("bare TIME printed %q", buf.String())
	}
}

func TestCommands_ifErrors(t *testing.T) {
	t.Parallel()
	d, _, _ := newCommandDispatcher(t)

	if err := d.Dispatch(ifTOKEN); !errors.Is(err, vmserrors.New(vmserrors.CLI_INSFPRM)) {
		t.Errorf("bare IF: %v, want CLI_INSFPRM", err)
	}

	if err := d.Dispatch("IF 0 THEN BOGUS"); err != nil {
		t.Errorf("IF 0 THEN BOGUS: %v (a false condition doesn't run its command)", err)
	}

	if err := d.Dispatch("IF 1 THEN BOGUS"); err == nil {
		t.Error("IF 1 THEN BOGUS: no error")
	}
}

// TestCommands_removed: the console's BOOT, TEST, ZERO, QUIT, VMINIT
// (INITIALIZE/MEMORY now), and CLEAR are gone (2026-11-08).
func TestCommands_removed(t *testing.T) {
	t.Parallel()
	d, _, _ := newCommandDispatcher(t)

	for _, line := range []string{"BOOT", "TEST X", "ZERO", "QUIT", "VMINIT", "CLEAR MEMORY", "CLEAR STRINGS", "SHOW STRING_POOL"} {
		if err := d.Dispatch(line); err == nil {
			t.Errorf("%s: no error", line)
		}
	}
}

// TestCommands_goIsNotConsole checks that GO and its spellings, and
// (once the microkernel is in place) ASM are the debugger's commands: the
// console's grammar has no GO (docs/planning/PHASE-42 - debugger package.md's
// command split test checks the debugger has them). The console's CALL is
// DCL's, which calls a procedure's subroutine (dclcall.go), and has no /STEP.
func TestCommands_goIsNotConsole(t *testing.T) {
	t.Parallel()
	g := loadEvaxGrammar(t)

	for _, line := range []string{"G", "GO 200", "EXEC", "EXECUTE .", "CALL/STEP A"} {
		if _, err := g.Parse(line); err == nil {
			t.Errorf("%s parsed as a console command", line)
		}
	}
}

// TestCommands_asmOnlyBeforeKernel checks that the console's ASM works
// until the microkernel is in place and then says it is unrecognized.
func TestCommands_asmOnlyBeforeKernel(t *testing.T) {
	t.Parallel()
	c := newRunnableConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))

	// A stand-in microkernel: all that matters is that it defines
	// EXE$INITIALIZE.
	kernel := filepath.Join(t.TempDir(), "kernel.asm")
	src := "\t.entry\texe$initialize, ^m<>\n\tret\n\t.end\n"

	if err := os.WriteFile(kernel, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := d.Dispatch(`ASM "` + asmFixturePath(t, "xor.asm") + `"`); err != nil {
		t.Fatalf("ASM before the microkernel: %v", err)
	}

	if err := d.Dispatch(`ASM "` + kernel + `"`); err != nil {
		t.Fatalf("ASM of the microkernel: %v", err)
	}

	err := d.Dispatch(`ASM "` + asmFixturePath(t, "xor.asm") + `"`)
	if !errors.Is(err, vmserrors.New(vmserrors.CLI_IVVERB)) {
		t.Errorf("ASM after the microkernel = %v, want IVVERB", err)
	}

	if err := d.Dispatch("ASM"); err == nil || c.InAssemblerMode() {
		t.Errorf("bare ASM after the microkernel = %v (assembler mode %v)", err, c.InAssemblerMode())
	}
}

// TestCommands_at checks @'s spellings, that the console has no INCLUDE
// (docs/planning/PHASE-50 - DCL command procedures.md), and RunCommandLine, which
// took over INCLUDE/COMMAND_LINE.
func TestCommands_at(t *testing.T) {
	t.Parallel()
	d, c, _ := newCommandDispatcher(t)

	path := filepath.Join(t.TempDir(), "cmds.com")
	if err := os.WriteFile(path, []byte("$ N == 6\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, line := range []string{`@"` + path + `"`, `@ "` + path + `"`} {
		_ = c.DeleteSymbol("/GLOBAL N")

		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}

		if got, ok := c.Symbol("N"); !ok || got != "6" {
			t.Errorf("%s: N = %+v, %v; want 6", line, got, ok)
		}
	}

	for _, line := range []string{`INCLUDE "` + path + `"`, "INCLUDE/COMMAND_LINE"} {
		if err := d.Dispatch(line); !errors.Is(err, vmserrors.New(vmserrors.CLI_IVVERB)) {
			t.Errorf("%s: %v, want CLI_IVVERB", line, err)
		}
	}

	saved := CommandLineString
	defer func() { CommandLineString = saved }()

	CommandLineString = ""

	if c.RunCommandLine(d.Dispatch) || !c.Running() {
		t.Error("RunCommandLine with no command ran one, or ended the session")
	}

	CommandLineString = "M = 7"

	if !c.RunCommandLine(d.Dispatch) {
		t.Error("RunCommandLine didn't run the command")
	}

	if got, ok := c.Symbol("M"); !ok || got != "7" {
		t.Errorf("M = %+v, %v; want 7", got, ok)
	}

	if c.Running() || c.CommandLineErr() != nil {
		t.Errorf("after the one-shot command: running %v, error %v; want ended, no error", c.Running(), c.CommandLineErr())
	}
}

// TestCommands_set checks SET's grammar: negated keywords and its
// sub-forms' values. SET has no name=value form: DCL's assignments
// replaced it (docs/planning/PHASE-50).
func TestCommands_set(t *testing.T) {
	t.Parallel()
	d, c, _ := newCommandDispatcher(t)

	steps := []string{
		"SET NOVERBOSE",
		"SET DEBUG VM, NOUSERHALT",
		"SET RADIX 10",
	}

	for _, line := range steps {
		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}

	if c.Radix != 10 {
		t.Errorf("radix %d after SET RADIX 10", c.Radix)
	}

	if c.Verbose {
		t.Error("Verbose on; want it off")
	}

	for _, line := range []string{"SET R=5", "SET X = 1 + 2 /PERMANENT", "SET NORADIX 10", "SET RADIX", "SET BOGUS", "SET V", "SET BREAK/BOGUS 100", "SET QUANTUM X"} {
		if err := d.Dispatch(line); err == nil {
			t.Errorf("%s: no error", line)
		}
	}
}

// TestCommands_typedDollar: a command typed at the terminal loses one "$"
// at its front, as a procedure's record does, so one pasted with its "$ "
// prompt runs; a second "$" is the verb, IVVERB. A procedure's record
// loses only its own "$". (VMS 7.3, the author's run, 2026-12-10: typed
// "$SHOW TIME" runs, "$ $ $ SHOW TIME" and "$$ SHOW TIME" are IVVERB
// \$\; in a procedure, "$ $ SHOW TIME" is IVVERB \$\ and "$ $SHOW TIME"
// IVVERB \$SHOW\; typed after blanks, "$" still goes, and "$X == 1"
// defines X.)
func TestCommands_typedDollar(t *testing.T) {
	t.Parallel()
	d, c, buf := newCommandDispatcher(t)

	for _, tc := range []struct {
		line, want string
	}{
		{`$ X = "one"`, ""},
		{`$ SHOW SYMBOL X`, "  X = \"one\"\n"},
		{`$SHOW SYMBOL X`, "  X = \"one\"\n"},
		{`  $   SHOW SYMBOL X`, "  X = \"one\"\n"},
		{`$`, ""},
		{`$ ! a comment`, ""},
		{`$Z == 1`, ""},
		{`SHOW SYMBOL Z`, "  Z == 1   Hex = 00000001  Octal = 00000000001\n"},
		{`        $Z = 2`, ""},
		{`        $SHOW SYMBOL Z`, "  Z = 2   Hex = 00000002  Octal = 00000000002\n"},
		{`$ $FOO = 2`, ""},
		{`$ SHOW SYMBOL $FOO`, "  $FOO = 2   Hex = 00000002  Octal = 00000000002\n"},
	} {
		buf.Reset()

		if err := d.Dispatch(tc.line); err != nil {
			t.Fatalf("%q: %v", tc.line, err)
		}

		if buf.String() != tc.want {
			t.Errorf("%q: output %q, want %q", tc.line, buf.String(), tc.want)
		}
	}

	for _, line := range []string{`$ $ $ SHOW TIME`, `$$ SHOW TIME`} {
		err := d.Dispatch(line)
		if !errors.Is(err, vmserrors.New(vmserrors.CLI_IVVERB)) || !strings.Contains(err.Error(), `\$\`) {
			t.Errorf("%q = %v, want IVVERB \\$\\", line, err)
		}
	}

	proc := writeProcedure(t, t.TempDir(), "dollar.com",
		"$ SET NOON",
		"$ Y == 1",
		"$ $ Y == 2",
		"$ $SHOW TIME",
		`$ WRITE SYS$OUTPUT "done"`,
	)

	buf.Reset()

	if err := d.Dispatch("@" + proc); err != nil && !vmserrors.MessageInhibited(err) {
		t.Fatalf("@dollar: %v", err)
	}

	if got, ok := c.Symbol("Y"); !ok || got != "1" {
		t.Errorf("Y = %q, %v; want 1", got, ok)
	}

	if out := buf.String(); strings.Count(out, "IVVERB") != 2 || !strings.Contains(out, `\$SHOW\`) || !strings.HasSuffix(out, "done\n") {
		t.Errorf("procedure output:\n%s", out)
	}
}
