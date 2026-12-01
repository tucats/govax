package sysdef

import (
	"slices"
	"strings"
	"testing"
)

// TestRoutineModules holds a few LIB$ modules to their whole text: a
// function with optional arguments, a subroutine (LIB$SIGNAL returns
// nothing, so it is CALLed), and LIB$ESTABLISH, whose old handler comes
// back as a POINTER.
func TestRoutineModules(t *testing.T) {
	t.Parallel()

	want := map[string][]string{
		"LIB$GET_INPUT": {
			"/* LIB$GET_INPUT: govax's declaration of the run-time library routine */",
			"declare lib$get_input external entry (",
			"    char(*),                /* resultant-string */",
			"    char(*),                /* [prompt-string] */",
			"    fixed bin(15))          /* [resultant-length] */",
			"    options(variable) returns(fixed bin(31));",
		},
		"LIB$PUT_OUTPUT": {
			"/* LIB$PUT_OUTPUT: govax's declaration of the run-time library routine */",
			"declare lib$put_output external entry (",
			"    char(*))                /* message-string */",
			"    returns(fixed bin(31));",
		},
		"LIB$SIGNAL": {
			"/* LIB$SIGNAL: govax's declaration of the run-time library routine */",
			"declare lib$signal external entry (",
			"    fixed bin(31) value,    /* condition-value */",
			"    any value)              /* [condition-argument] */",
			"    options(variable);",
		},
		"LIB$ESTABLISH": {
			"/* LIB$ESTABLISH: govax's declaration of the run-time library routine */",
			"declare lib$establish external entry (",
			"    entry value)            /* new-handler */",
			"    returns(pointer);",
		},
		"LIB$AST_IN_PROG": {
			"/* LIB$AST_IN_PROG: govax's declaration of the run-time library routine */",
			"declare lib$ast_in_prog external entry",
			"    returns(fixed bin(31));",
		},
	}

	for name, lines := range want {
		got, ok := Module(name)
		if !ok {
			t.Errorf("no module %s", name)

			continue
		}

		if !slices.Equal(got, lines) {
			t.Errorf("%s:\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(lines, "\n"))
		}
	}

	if n := len(Routines()); n < 140 {
		t.Errorf("%d LIB$ routines, want at least 140", n)
	}
}

// TestRoutineCalls compiles calls of LIB$ routines through their modules
// as a program writes them: an omitted argument, a constant to a
// by-reference parameter (a dummy), a pointer for an address, a FLOAT
// for an F_floating, a subroutine CALLed, LIB$ESTABLISH's old handler
// kept in a POINTER (in a begin block, not the main procedure, whose
// handler it would replace: ESTABLISH).
func TestRoutineCalls(t *testing.T) {
	t.Parallel()

	r := compileWith(
		"T: PROCEDURE OPTIONS(MAIN);",
		"%INCLUDE LIB$GET_INPUT; %INCLUDE LIB$PUT_OUTPUT; %INCLUDE LIB$SIGNAL; %INCLUDE LIB$GET_VM;",
		"%INCLUDE LIB$FREE_VM; %INCLUDE LIB$WAIT; %INCLUDE LIB$ESTABLISH; %INCLUDE LIB$REVERT;",
		"%INCLUDE LIB$GETJPI; %INCLUDE LIB$SYS_FAO; %INCLUDE LIB$EXTZV; %INCLUDE $JPIDEF;",
		"DECLARE S FIXED BINARY(31), LINE CHARACTER(80), L FIXED BINARY(15), P POINTER,",
		"    OLD POINTER, W FIXED BINARY(31);",
		"S = LIB$GET_INPUT(LINE, 'Name: ', L);",
		"S = LIB$GET_INPUT(LINE,, L);",
		"S = LIB$PUT_OUTPUT('Hello');",
		"CALL LIB$SIGNAL(1);",
		"S = LIB$GET_VM(64, P);",
		"S = LIB$FREE_VM(64, P);",
		"S = LIB$WAIT(0.25E0);",
		"BEGIN; OLD = LIB$ESTABLISH(H); OLD = LIB$REVERT(); END;",
		"S = LIB$GETJPI(JPI$_PID,,, W,,);",
		"S = LIB$SYS_FAO('!UL', L, LINE, 42);",
		"W = LIB$EXTZV(0, 8, ADDR(W));",
		"H: PROCEDURE(SIG, MECH) RETURNS(FIXED BINARY(31));",
		"DECLARE (SIG, MECH) FIXED BINARY(31);",
		"RETURN(0);",
		"END H;",
		"END T;")
	if r.Errors != 0 || r.Warnings != 0 {
		t.Errorf("%s", messages(r))
	}
}
