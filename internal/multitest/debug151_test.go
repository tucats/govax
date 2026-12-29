package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// callmeLines is the probe's CALLME (testdata/mu151/callme.mar): a main
// program that writes a line, and a routine TWELVE that returns 12.
var callmeLines = []string{
	"        .TITLE  CALLME",
	"        .PSECT  CALLME_DATA,NOWRT,NOEXE,LONG",
	"TEXT:   .ASCID  /CALLME RAN/",
	"        .PSECT  CALLME_CODE,EXE,NOWRT,LONG",
	"        .ENTRY  CALLME,^M<>",
	"        PUSHAQ  TEXT",
	"        CALLS   #1,G^LIB$PUT_OUTPUT",
	"        MOVL    #1,R0",
	"        RET",
	"        .ENTRY  TWELVE,^M<>",
	"        MOVL    #12,R0",
	"        RET",
	"        .END    CALLME",
}

// TestDebuggerAsVMS151 is a session's debugger as VMS V7.1's was in Phase
// 151's probe (testdata/mu151; docs/planning/PHASE-151 - multiuser
// close-out.md, step 6d):
//
//   - D01: in a procedure run at a terminal, the debugger reads its
//     commands from the terminal, not the procedure's data lines, which
//     DCL then skips with one SKPDAT;
//   - D03: CALL says what the routine returned;
//   - D02: Ctrl/C during GO echoes no Interrupt, and the prompt comes
//     back on the next row, with no message.
func TestDebuggerAsVMS151(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.WriteFile("DUA1:[ALICE]CALLME.MAR", callmeLines...)
	s.WriteFile("DUA1:[ALICE]SPIN.MAR", spinLines...)
	s.WriteFile("DUA1:[ALICE]DBG151.COM",
		"$ RUN CALLME",
		"EXAMINE/DECIMAL R0",
		"CALL TWELVE",
		"GO",
		"EXIT",
		`$ WRITE SYS$OUTPUT "END"+"MARK"`,
		"$ EXIT")

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MACRO/DEBUG CALLME", "LINK/DEBUG CALLME", "MACRO/DEBUG SPIN", "LINK/DEBUG SPIN",
		"@DBG151", "CALL TWELVE", "EXIT",
		"RUN SPIN", "GO")
	a.Press("\x03")
	a.Type("EXIT", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := strings.ReplaceAll(a.Transcript(), "\x00", "")

	for _, want := range []string{
		"DBG> CALL TWELVE\nvalue returned is 0000000C\nDBG> EXIT\n" +
			"%DCL-W-SKPDAT, image data (records not beginning with \"$\") ignored\nENDMARK\n",
		// Ctrl/C during GO: the prompt again, on the next row (D02).
		"DBG> GO\nDBG> EXIT\n",
		// A blank row under the session's opening lines (D01).
		"Module: CALLME\n\nDBG> ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}

	// The prompt's bytes, as VMS's debugger wrote them: eight NULs
	// before "DBG> ", after CR LF for a session's first prompt, which
	// leaves a blank row under its opening lines, and after a carriage
	// return otherwise, Ctrl/C's too (D01 to D03).
	const fill = "\x00\x00\x00\x00\x00\x00\x00\x00"

	raw := a.RawOutput()

	for _, want := range []string{
		"Module: CALLME\r\n\r\n" + fill + "DBG> CALL TWELVE\r\n",
		"value returned is 0000000C\r\n\r" + fill + "DBG> EXIT\r\n",
		"Module: SPIN\r\n\r\n" + fill + "DBG> GO\r\n\r" + fill + "DBG> EXIT\r\n",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("no %q in:\n%q", want, raw)
		}
	}

	if n := strings.Count(raw, "DBG> "); n != strings.Count(raw, fill+"DBG> ") {
		t.Errorf("%d DBG> prompts, not every one after eight NULs:\n%q", n, raw)
	}

	for _, unwanted := range []string{"CALLME RAN", "ATTENTION", "Interrupt"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("%q in:\n%s", unwanted, got)
		}
	}
}
