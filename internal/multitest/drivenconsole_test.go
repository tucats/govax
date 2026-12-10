package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestDrivenConsole is single-user govax's console on a driven line
// (docs/planning/PHASE-152 - one footing.md, subtask 2): process 1's DCL
// reads each command through the terminal driver, which echoes it, and
// its output comes back through the same line.
func TestDrivenConsole(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true})

	ok := s.RunConsole([]multitest.ConsoleStep{
		{After: "$ ", Keys: "WRITE SYS$OUTPUT \"HELLO\"\r"},
		{After: "$ ", Keys: "LOGOUT\r"},
	}, nil, nil)

	got := s.ConsoleTranscript()
	if !ok {
		t.Fatalf("the script stalled:\n%q", got)
	}


	for _, want := range []string{"$ WRITE SYS$OUTPUT \"HELLO\"\nHELLO\n$ LOGOUT\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("the console's transcript lacks %q:\n%q", want, got)
		}
	}
}

// TestDrivenConsoleKeys is the driven console's keys
// (docs/planning/PHASE-152 - one footing.md, subtask 2): Up recalls the
// last command; INQUIRE's reply is read by the driver; Ctrl/Y at the
// prompt echoes Interrupt and starts the line again; Ctrl/Y in a running
// image gives DCL's Ctrl/Y level, where STOP ends it; Ctrl/C ends a WAIT;
// Ctrl/Z at the prompt echoes Exit.
func TestDrivenConsoleKeys(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, Homes: true})

	s.WriteFile("DUA1:[000000]LOOP.MAR",
		"        .TITLE  LOOP",
		"        .ENTRY  START,^M<>",
		"10$:    BRB     10$",
		"        .END    START")

	ok := s.RunConsole([]multitest.ConsoleStep{
		{After: "$ ", Keys: "SET DEFAULT DUA1:[000000]\r"},
		{After: "$ ", Keys: "WRITE SYS$OUTPUT \"ONE\"\r"},
		{After: "$ ", Keys: "\x1b[A\r"},
		{After: "$ ", Keys: "INQUIRE X \"NAME\"\r"},
		{After: "NAME: ", Keys: "BOB\r"},
		{After: "$ ", Keys: "WRITE SYS$OUTPUT \"X=\",X\r"},
		{After: "$ ", Keys: "HALF TYPED\x19"},
		{After: "$ ", Keys: "MACRO LOOP\r"},
		{After: "$ ", Keys: "LINK LOOP\r"},
		{After: "$ ", Keys: "RUN LOOP\r"},
		{After: "RUN LOOP\n", Keys: "\x19"},
		{After: "$ ", Keys: "STOP\r"},
		{After: "$ ", Keys: "WRITE SYS$OUTPUT \"STATUS \",$STATUS\r"},
		{After: "$ ", Keys: "WAIT 0:10:00\r"},
		{After: "WAIT 0:10:00\n", Keys: "\x03"},
		{After: "$ ", Keys: "\x1a"},
		{After: "$ ", Keys: "LOGOUT\r"},
	}, nil, nil)

	got := s.ConsoleTranscript()
	if !ok {
		t.Fatalf("the script stalled:\n%s", got)
	}

	const interrupt = "\x1b7\x1b[7m Interrupt \x1b[m\x1b8\n\n"

	for _, want := range []string{
		"$ WRITE SYS$OUTPUT \"ONE\"\nONE\n$ \x02\x1b[K$ WRITE SYS$OUTPUT \"ONE\"\nONE\n",
		"$ INQUIRE X \"NAME\"\nNAME: BOB\n$ WRITE SYS$OUTPUT \"X=\",X\nX=BOB\n",
		"$ HALF TYPED\n" + interrupt + "$ MACRO LOOP\n",
		"$ RUN LOOP\n" + interrupt + "$ STOP\n",
		"STATUS %X00000611\n",
		"$ WAIT 0:10:00\n" + interrupt + "$ ",
		"Exit",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the console's transcript lacks %q", want)
		}
	}

	if t.Failed() {
		t.Logf("transcript:\n%q", got)
	}
}

// TestDrivenConsoleCreate is CREATE's lines typed at the driven console:
// a command DCL runs in Go reads SYS$INPUT through the driver, which
// echoes each line, and Ctrl/Z ends the file. It once read the host's
// stream behind the driver's back, echoing nothing and never ending.
func TestDrivenConsoleCreate(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, Homes: true})

	ok := s.RunConsole([]multitest.ConsoleStep{
		{After: "$ ", Keys: "CREATE DUA1:[000000]NOTES.TXT\r"},
		{After: "NOTES.TXT\n", Keys: "first line\r"},
		{After: "first line\n", Keys: "second line\r"},
		{After: "second line\n", Keys: "\x1a"},
		{After: "$ ", Keys: "TYPE DUA1:[000000]NOTES.TXT\r"},
		{After: "$ ", Keys: "LOGOUT\r"},
	}, nil, nil)

	got := s.ConsoleTranscript()
	if !ok {
		t.Fatalf("the script stalled:\n%q", got)
	}

	const want = "$ TYPE DUA1:[000000]NOTES.TXT\nfirst line\nsecond line\n$ "
	if !strings.Contains(got, want) {
		t.Errorf("the console's transcript lacks %q:\n%q", want, got)
	}
}

// TestDrivenConsoleReadKeys is Ctrl/Y and Ctrl/C typed while an image
// waits in a read of the driven console (LIB$GET_INPUT): Ctrl/Y gives
// DCL's Ctrl/Y level, its prompt on a line of its own, not after the
// image's, and STOP ends the image; Ctrl/C ends it.
func TestDrivenConsoleReadKeys(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, Homes: true})

	s.WriteFile("DUA1:[000000]ASK.MAR",
		"        .TITLE  ASK",
		"        .PSECT  DATA,WRT,NOEXE",
		"BUF:    .BLKB   80",
		"DESC:   .WORD   80",
		"        .BYTE   14,1",
		"        .ADDRESS BUF",
		"PRM:    .ASCID  /Line? /",
		"        .PSECT  CODE,NOWRT,EXE",
		"        .ENTRY  START,^M<>",
		"10$:    PUSHAQ  PRM",
		"        PUSHAQ  DESC",
		"        CALLS   #2,G^LIB$GET_INPUT",
		"        BLBS    R0,10$",
		"        RET",
		"        .END    START")

	ok := s.RunConsole([]multitest.ConsoleStep{
		{After: "$ ", Keys: "SET DEFAULT DUA1:[000000]\r"},
		{After: "$ ", Keys: "MACRO ASK\r"},
		{After: "$ ", Keys: "LINK ASK\r"},
		{After: "$ ", Keys: "RUN ASK\r"},
		{After: "Line? ", Keys: "ONE\r"},
		{After: "Line? ", Keys: "\x19"},
		{After: "$ ", Keys: "STOP\r"},
		{After: "$ ", Keys: "RUN ASK\r"},
		{After: "Line? ", Keys: "\x03"},
		{After: "$ ", Keys: "LOGOUT\r"},
	}, nil, nil)

	got := s.ConsoleTranscript()
	if !ok {
		t.Fatalf("the script stalled:\n%s", got)
	}

	const interrupt = "\x1b7\x1b[7m Interrupt \x1b[m\x1b8\n\n"

	// Ctrl/C, which no AST takes, ends the image, as single-user govax's
	// Ctrl/C always has.
	for _, want := range []string{
		"Line? ONE\nLine? \n" + interrupt + "$ STOP\n",
		"$ RUN ASK\nLine? \n" + interrupt + "%GOVAX-I-ATTENTION, execution interrupted",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the console's transcript lacks %q", want)
		}
	}

	if t.Failed() {
		t.Logf("transcript:\n%q", got)
	}
}
