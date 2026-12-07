package debugger_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/debugger"
	"github.com/tucats/govax/internal/vmserrors"
)

// programOnly is a target without the machine's commands, standing in for
// a process target: it is the machine target otherwise, so the program's
// commands work as the machine debugger's do.
type programOnly struct{ debugger.Target }

func (programOnly) Process() *corevms.Environment { return nil }

func (programOnly) System() bool { return false }

// newProgramSession returns a console whose debugger is a session on
// programOnly, opened at DBG>, and its output.
func newProgramSession(t *testing.T) (*console.Dispatcher, *bytes.Buffer) {
	t.Helper()

	c, out := consoletest.New(t)
	d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))
	c.Dispatcher = d
	c.Debugger = debugger.NewSession(c, consoletest.DebugGrammar(t), programOnly{debugger.MachineTarget(c.Machine)})

	if err := d.Dispatch("DEBUG"); err != nil {
		t.Fatalf("DEBUG: %v", err)
	}

	return d, out
}

// TestMachineCommandRefused: a process's debugger refuses each of the
// machine's commands as the VMS debugger refuses a command it doesn't
// have, naming the word, and adds govax's SYSDEBUG hint (Phase 149,
// Decision 3). The program's commands, and their forms without a
// machine qualifier, still run.
func TestMachineCommandRefused(t *testing.T) {
	t.Parallel()

	d, out := newProgramSession(t)

	refused := []struct{ line, word, command string }{
		{"ASM", "ASM", "ASM"},
		{"SHOW TB", "TB", "SHOW TB"},
		{"show translation_buffer", "TRANSLATION_BUFFER", "SHOW TRANSLATION_BUFFER"},
		{"SET PSL IPL=1F", "PSL", "SET PSL"},
		{"SET NOVM", "NOVM", "SET NOVM"},
		{"SET PROCESS 1", "PROCESS", "SET PROCESS"},
		{"SHOW PROCESS", "PROCESS", "SHOW PROCESS"},
		{"SET QUANTUM 5", "QUANTUM", "SET QUANTUM"},
		{"SHOW KSP", "KSP", "SHOW KSP"},
		{"SHOW P0BR", "P0BR", "SHOW P0BR"},
		{"CANCEL TB", "TB", "CANCEL TB"},
		{"SET BREAK/FAULT=4", "FAULT", "SET BREAK/FAULT"},
		{"CANCEL BREAK/FAU=4", "FAU", "CANCEL BREAK/FAU"},
		{"SHOW SYMBOL/SYSTEM", "SYSTEM", "SHOW SYMBOL/SYSTEM"},
		{"EXAMINE/PTE 200", "PTE", "EXAMINE/PTE"},
	}

	for _, tt := range refused {
		out.Reset()

		err := d.Dispatch(tt.line)

		want := "%DEBUG-E-SYNTAX, command syntax error at or near '" + tt.word + "'\n" +
			"%DEBUG-I-SYSDEBUG, '" + tt.command + "' is a SYSDEBUG command\n"
		if out.String() != want {
			t.Errorf("%s:\n got %q\nwant %q", tt.line, out.String(), want)
		}

		if err == nil || !vmserrors.MessageInhibited(err) {
			t.Errorf("%s: error %v, want an inhibited failure", tt.line, err)
		}
	}

	// The program's commands, a machine command's program form among
	// them, aren't refused.
	for _, line := range []string{"SHOW R0", "SHOW PC", "SHOW BREAK", "SHOW STEP", "SHOW SYMBOL X", "SET RADIX DECIMAL"} {
		out.Reset()

		_ = d.Dispatch(line)

		if strings.Contains(out.String(), "SYSDEBUG") {
			t.Errorf("%s was refused: %q", line, out.String())
		}
	}
}

// TestMachineDebuggerHasMachineCommands: the machine debugger, SYSDEBUG's
// session (DEBUG/SYSTEM's too), refuses none of them, and single-user
// DEBUG's, the VMS debugger's, refuses them as a process's debugger does.
// Each prompts as it should: SYSDBG> and DBG>.
func TestMachineDebuggerHasMachineCommands(t *testing.T) {
	t.Parallel()

	s := newSession(t)

	for _, verb := range []string{"SYSDEBUG", "DEBUG", "DEBUG/SYSTEM"} {
		if _, err := s.do(t, verb); err != nil {
			t.Fatal(err)
		}

		for _, line := range []string{"SHOW TB", "SHOW QUANTUM", "SHOW P0BR"} {
			out, err := s.do(t, line)
			refused := err != nil && strings.Contains(out, "is a SYSDEBUG command")

			if refused != (verb == "DEBUG") {
				t.Errorf("%s: %s: %q, %v", verb, line, out, err)
			}
		}

		if want := map[bool]string{true: "DBG> ", false: "SYSDBG> "}[verb == "DEBUG"]; s.c.DebuggerPrompt() != want {
			t.Errorf("%s: prompt %q, want %q", verb, s.c.DebuggerPrompt(), want)
		}

		if _, err := s.do(t, "EXIT"); err != nil {
			t.Fatal(err)
		}
	}
}

// TestSessionsHaveTheirOwnBindings: two sessions made from one grammar
// each run their own commands (each binds a copy of it).
func TestSessionsHaveTheirOwnBindings(t *testing.T) {
	t.Parallel()

	c, _ := consoletest.New(t)
	g := consoletest.DebugGrammar(t)

	first := debugger.New(c, g)
	second := debugger.NewSession(c, g, programOnly{debugger.MachineTarget(c.Machine)})

	if first.Dispatcher.Grammar == second.Dispatcher.Grammar || first.Dispatcher.Grammar == g {
		t.Fatal("the sessions share a grammar")
	}

	if first.Target().System() == second.Target().System() {
		t.Error("the targets are the same kind")
	}
}
