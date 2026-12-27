package debugger_test

import (
	"testing"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/debugger"
)

// Where a command line is understood.
const (
	consoleOnly  = "console"  // only the console's grammar (console.dcl) parses it
	debuggerOnly = "debugger" // only the debugger's (debug.dcl)
	both         = "both"     // each grammar has its own version
	neither      = "neither"  // removed, or never a command
)

// TestGrammarSplit lists the commands that docs/planning/PHASE-42 - debugger
// package.md's "command split" tables assign to the console and to the
// debugger, and checks each line parses in exactly the grammar(s) it should: a
// command that landed in the wrong grammar, or in neither, fails here. The
// console is the VMS command line (files, logical names, MACRO, LINK, RUN,
// ...); the debugger is the machine debugger (memory, registers, breakpoints,
// stepping).
//
// Only the parse is checked, not what a command does, so a line is written
// with just enough parameters to be complete.
func TestGrammarSplit(t *testing.T) {
	console := consoletest.ConsoleGrammar(t)
	debug := consoletest.DebugGrammar(t)

	cases := []struct {
		line  string
		where string
	}{
		// Verbs the console keeps: the VMS commands and the machine's
		// life cycle.
		{"ASSIGN A B", consoleOnly},
		{"AUTHORIZE SHOW SYSTEM", consoleOnly},
		{"BOOT", neither},
		{"COPY A B", consoleOnly},
		{"CREATE/DIRECTORY [A]", consoleOnly},
		{"DEBUG", consoleOnly},
		{"DEFINE A B", consoleOnly},
		{"DELETE A.B;1", consoleOnly},
		{"DIRECTORY", consoleOnly},
		{"DISMOUNT DUA0", consoleOnly},
		{"IF 1 THEN WRITE SYS$OUTPUT 1", consoleOnly},
		{"FORTRAN A", consoleOnly},
		{"PLI A", consoleOnly},
		{"INQUIRE X", consoleOnly},
		{"INITIALIZE/VAX 100", consoleOnly},
		{"LIBRARY A", consoleOnly},
		{"LINK A", consoleOnly},
		{"MACRO A", consoleOnly},
		{"MOUNT DUA0 A", consoleOnly},
		{"OPEN IN A.DAT", consoleOnly},
		{"CLOSE IN", consoleOnly},
		{"READ IN X", consoleOnly},
		{"WRITE SYS$OUTPUT X", consoleOnly},
		{"PURGE", consoleOnly},
		{"RENAME A B", consoleOnly},
		{"RUN A", consoleOnly},
		{"SPAWN/NOWAIT/PROCESS=X RUN A", consoleOnly},
		{"TIME", consoleOnly},
		{"TYPE A", both},
		{"INITIALIZE/MEMORY", consoleOnly},
		{"VMINIT", neither},
		{"STOP SOMEONE", consoleOnly},
		{"ZERO", neither},
		{"TEST", neither},

		// Verbs both have, each its own: starting and ending a run, help,
		// and command files.
		{"ASM", both}, // the console keeps it until the microkernel is in place
		{"ASSEMBLE", both},
		{"EXIT", both},
		{"QUIT", debuggerOnly}, // the console ends with EXIT or LOGOUT
		{"HELP", both},

		// Command files: the debugger's @ is in its grammar (INCLUDE is
		// its name there). The console's "@file" is DCL's, read before
		// the grammar (internal/dclshell/procedure.go), and the console
		// has no INCLUDE (docs/planning/PHASE-50 - DCL command procedures.md).
		{"INCLUDE A", debuggerOnly},
		{"@A", debuggerOnly},

		// Verbs the debugger took from the console.
		{"GO", debuggerOnly},
		{"G", debuggerOnly},
		{"EXECUTE 200", debuggerOnly},
		{"CALL A", both}, // the console's is DCL's, a procedure's subroutine
		{"CALL/STEP A", debuggerOnly},
		{"EXAMINE 200", debuggerOnly},
		{"EX 200", both}, // the console's EXIT, with a status
		{"DEPOSIT 200 = 1", debuggerOnly},
		{"STEP", debuggerOnly},
		{"S", debuggerOnly},
		{"EVALUATE 1", debuggerOnly},
		{"SYMBOLIZE 200", debuggerOnly},
		{"EXAMINE/INSTRUCTION 200", debuggerOnly},

		// Verbs removed outright: EXAMINE/INSTRUCTION replaced DISASSEMBLE.
		{"DISASSEMBLE 200", neither},

		// SHOW: the console's keywords.
		{"SHOW DEFAULT", consoleOnly},
		{"SHOW LOGICAL A", consoleOnly},
		{"SHOW TRANSLATION A", consoleOnly},
		{"SHOW DEVICES", consoleOnly},
		{"SHOW VERSION", consoleOnly},
		{"SHOW QUANTUM", debuggerOnly},
		{"SHOW DEBUG", consoleOnly},
		{"SHOW INSTRUCTIONS", debuggerOnly},
		{"SHOW EXPAND", neither},
		{"SHOW STRING_POOL", debuggerOnly},
		{"SHOW STRINGS", debuggerOnly},
		{"SHOW SYMBOLS A", both},              // the console's are DCL's symbols; the debugger's the program's and the machine's
		{"SHOW SYMBOL/GLOBAL A", consoleOnly}, // DCL's
		{"SHOW SYMBOL/LOCAL/ALL", consoleOnly},
		{"SHOW SYMBOL/SYSTEM", debuggerOnly}, // the machine's symbol table
		{"SHOW SYMBOL/ADDRESS A", debuggerOnly},

		// SHOW: the debugger's.
		{"SHOW REGISTERS", debuggerOnly},
		{"SHOW R0", debuggerOnly},
		{"SHOW PC", debuggerOnly},
		{"SHOW P0BR", debuggerOnly},
		{"SHOW PSL", debuggerOnly},
		{"SHOW CPU_STATUS", debuggerOnly},
		{"SHOW CLOCK", debuggerOnly},
		{"SHOW BASE", debuggerOnly},
		{"SHOW MEMORY", both},
		{"SHOW MAPS", neither},
		{"SHOW TB", debuggerOnly},
		{"SHOW REGIONS", debuggerOnly},
		{"SHOW PAGE 200", debuggerOnly},
		{"SHOW SCB", debuggerOnly},
		{"SHOW SHIM", debuggerOnly},
		{"SHOW EXCEPTIONS", debuggerOnly},
		{"SHOW CALLS", debuggerOnly},
		{"SHOW STACK", debuggerOnly},
		{"SHOW KSP", debuggerOnly},
		{"SHOW BREAK", debuggerOnly},
		{"SHOW TRACE", debuggerOnly},
		{"SHOW WATCH", debuggerOnly},
		{"SHOW WATCHPOINTS", debuggerOnly},
		{"SHOW STEP", debuggerOnly},
		{"SHOW MODE", debuggerOnly},
		{"SHOW IMAGE", debuggerOnly},
		{"SHOW MODULE", debuggerOnly},
		{"SHOW PROCESS", both},
		{"SHOW SYMBOL A", both}, // DCL's symbols at the console; the debugger's is VMS's SHOW SYMBOL
		{"SHOW SCOPE", debuggerOnly},
		{"SHOW LANGUAGE", debuggerOnly},
		{"SHOW SOURCE", debuggerOnly},

		// SHOW and SET RADIX: each grammar's own radix (Decision 8).
		{"SHOW RADIX", both},
		{"SET RADIX HEX", both},

		// SHOW entries that parsed and then had no handler, and were removed.
		{"SHOW ERROR", neither},
		{"SHOW ASSEMBLER_FLAGS", neither},
		{"SHOW COMMAND_ARGS", neither},
		{"SHOW SYMBOL/TEMPORARY", neither},

		// SET: the console's.
		{"SET DEFAULT A", consoleOnly},
		{"SET QUANTUM 1", both},
		{"SET UIQUANTUM 1", neither},
		{"SET DEBUG VM", consoleOnly},
		{"SET VERBOSE", consoleOnly},
		{"SET VERIFY", consoleOnly},

		// SET: the debugger's.
		{"SET BREAK 200", debuggerOnly},
		{"SET TRACE 200", debuggerOnly},
		{"SET WATCH 200", debuggerOnly},
		{"SET STEP OVER", debuggerOnly},
		{"SET SOURCE A", debuggerOnly},
		{"SET MODE SYMBOLIC", debuggerOnly},
		{"SET MODULE A", debuggerOnly},
		// The console's SET PROCESS is DCL's, its privileges (Phase 93)
		// and another process's priority and suspension, by name (Phase
		// 94); the debugger's moves the CPU to another process, by PID.
		{"SET PROCESS 302", both},
		{"SET PROCESS", both},
		{"SET PROCESS/PRIVILEGES=BYPASS", consoleOnly},
		{"SET PROCESS/PRIORITY=3/IDENTIFICATION=302", consoleOnly},
		{"SET PROTECTION=(W:R)/DEFAULT", consoleOnly},
		{"SHOW PROTECTION", consoleOnly},
		{"SET PSL N=1", debuggerOnly},
		{"SET PTE 200 VALID=1", debuggerOnly},
		{"SET FAULT 3", debuggerOnly},
		{"SET VM", debuggerOnly},
		{"SET BASE 200", debuggerOnly},

		// CLEAR and CANCEL: the debugger's, CLEAR a synonym of CANCEL. The
		// console has no CLEAR. Its CANCEL is DCL's (Phase 174), of a
		// process's wakeups, whose one parameter is a process name: a
		// debugger CANCEL of one word parses there too, as a name.
		{"CLEAR STRINGS", debuggerOnly},
		{"CANCEL STRINGS", both},
		{"CLEAR SYMBOL/ALL", debuggerOnly}, // the machine's symbol table; DCL's is DELETE/SYMBOL
		{"CANCEL SYMBOL A", debuggerOnly},
		{"CLEAR SYM/ALL", debuggerOnly},
		{"SHOW SYM A", both},
		{"CLEAR MEMORY", neither},
		{"CANCEL MEMORY", consoleOnly},
		{"CANCEL BREAK/ALL", debuggerOnly},
		{"CANCEL TRACE/ALL", debuggerOnly},
		{"CANCEL WATCH/ALL", debuggerOnly},
		{"CANCEL TB", both},
		{"CANCEL INTERRUPT/ALL", debuggerOnly},
		{"CANCEL RADIX", both},
		{"CLEAR TB", debuggerOnly},
		{"CLEAR BREAK/ALL", debuggerOnly},

		// CLEAR entries that parsed and then had no handler, and were removed.
		{"CLEAR ERROR", neither},
		{"CLEAR PROFILES", neither},
	}

	for _, tc := range cases {
		_, consoleErr := console.Parse(tc.line)
		_, debugErr := debug.Parse(tc.line)

		inConsole, inDebugger := consoleErr == nil, debugErr == nil

		var got string

		switch {
		case inConsole && inDebugger:
			got = both
		case inConsole:
			got = consoleOnly
		case inDebugger:
			got = debuggerOnly
		default:
			got = neither
		}

		if got != tc.where {
			t.Errorf("%-28s parses in: %-8s want: %-8s (console: %v; debugger: %v)",
				tc.line, got, tc.where, consoleErr, debugErr)
		}
	}
}

// TestNoCommandWithoutHandler: every command the debugger's grammar parses
// reaches a handler (dcl.Grammar.Unhandled; Phase 113, subtask 11).
func TestNoCommandWithoutHandler(t *testing.T) {
	c, _ := consoletest.New(t)
	c.Dispatcher = console.NewDispatcher(c, consoletest.ConsoleGrammar(t))
	g := debugger.Install(c, consoletest.DebugGrammar(t)).Dispatcher.Grammar

	if unhandled := g.Unhandled(); len(unhandled) > 0 {
		t.Errorf("commands with no handler: %v", unhandled)
	}
}
