package termscript

import (
	"slices"
	"testing"
)

// The lint's tests (lint.go, Decision 13). The expected warnings were
// worked out by hand from the script before the first run.

// TestLint: a SYNC, a WAIT MATCH, and a WAIT FIRST arm the echo of the
// keys before them can meet; a line too wide for the screen, and the same
// line after SET SIZE; a wait whose text the echo can't hold; and a
// procedure never called.
func TestLint(t *testing.T) {
	t.Parallel()

	sc, err := ParseWith("TEST", `PROCEDURE UNUSED
END PROCEDURE
PROCEDURE USED
    TYPE "x"
END PROCEDURE
TYPE "WRITE SYS$OUTPUT ""$ X"""
SYNC "$ "
TYPE "SHOW TIME"
WAIT "<NUL>$ "
TYPE "1234567890123456789"
SET SIZE 40 24
TYPE "1234567890123456789"
SEND "ABC<CR>"
WAIT MATCH "B."
USED
TYPE "SHOW X"
WAIT FIRST
    WHEN "SHOW"
    WHEN "nothing"
END WAIT
`, LoadOptions{Include: mapIncluder(nil), Columns: 20})
	if err != nil {
		t.Fatal(err)
	}

	want := []Warning{
		{"6", "the line typed is 22 columns wide, and a line typed on a screen 20 columns wide may be 18 at most"},
		{"7", `SYNC waits for "$ ", which is in the keys typed before it, so their echo can meet it`},
		{"10", "the line typed is 19 columns wide, and a line typed on a screen 20 columns wide may be 18 at most"},
		{"14", "WAIT MATCH's expression matches the keys typed before it, so their echo can meet it"},
		{"17", `WAIT FIRST waits for "SHOW", which is in the keys typed before it, so their echo can meet it`},
		{"1", "procedure UNUSED is defined and never called"},
	}

	if got := sc.Warnings(); !slices.Equal(got, want) {
		t.Errorf("warnings:\n%q\nwant:\n%q", got, want)
	}
}

// TestProcedures: every procedure the script can call, an included
// file's among them, sorted by name, each with the first line of the
// comment just above it.
func TestProcedures(t *testing.T) {
	t.Parallel()

	sc := load(t, `INCLUDE "lib.inc"
! Types a command.
!
! Waits for nothing.
PROCEDURE CMD c
    TYPE "<$c>"
END PROCEDURE
CMD "x"
LIB
`, map[string]string{"lib.inc": "PROCEDURE LIB TIMEOUT=\"30\"   ! no comment above\nEND PROCEDURE\n"}, "")

	want := []ProcedureInfo{
		{Name: "CMD", Header: "CMD c", File: "TEST", Line: 5, Summary: "Types a command."},
		{Name: "LIB", Header: `LIB TIMEOUT="30"`, File: "lib.inc", Line: 1},
	}

	if got := sc.Procedures(); !slices.Equal(got, want) {
		t.Errorf("procedures:\n%+v\nwant:\n%+v", got, want)
	}

	if len(sc.Warnings()) != 0 {
		t.Errorf("warnings %q", sc.Warnings())
	}
}
