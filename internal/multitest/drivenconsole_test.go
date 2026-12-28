package multitest_test

import (
	"regexp"
	"strconv"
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
// image gives DCL's Ctrl/Y level, where STOP ends it, and so does one
// typed with the command's own line; Ctrl/C ends a WAIT; Ctrl/Z at the
// prompt echoes Exit.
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
		// The line and its Ctrl/Y typed together, as fast as keys come:
		// the key is the command's, however soon after the prompt.
		{After: "$ ", Keys: "RUN LOOP\r\x19"},
		{After: "$ ", Keys: "STOP\r"},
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
		"$ RUN LOOP\n" + interrupt + "$ STOP\n$ WAIT",
		// $STATUS as LINK LOOP left it: a Ctrl/Y's STOP keeps it, as
		// VMS 7.1's DCL keeps it after Ctrl/Y and EXIT (testdata/mnt191's
		// F01).
		"STATUS %X10000001\n",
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

// TestDrivenConsoleIOCounts holds process 1's buffered I/O count to VMS
// 7.1's for the io162 probe's DCL cases (docs/planning/PHASE-162 - IO
// counts.md, A.4): IO writes the count, and the difference between two
// IOs is what IO adds by itself (2: its line, and the next IO's read)
// plus what was done between them. A line DCL writes is one, whatever
// its length; a message a write per line; a read with its prompt one.
func TestDrivenConsoleIOCounts(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true})

	const io = "IO\r"

	ok := s.RunConsole([]multitest.ConsoleStep{
		{After: "$ ", Keys: `IO == "WRITE SYS$OUTPUT F$FAO(""BUFIO=!UL"",F$GETJPI("""",""BUFIO""))"` + "\r"},
		{After: "$ ", Keys: io},
		{After: "$ ", Keys: io}, // C01: nothing between
		{After: "$ ", Keys: "\r"},
		{After: "$ ", Keys: io}, // C02: an empty line
		{After: "$ ", Keys: "SHOW TIME\r"},
		{After: "$ ", Keys: io}, // C03
		{After: "$ ", Keys: "WRITE SYS$OUTPUT \"c04 one line\"\r"},
		{After: "$ ", Keys: io}, // C04
		{After: "$ ", Keys: "WRITE SYS$OUTPUT F$FAO(\"c04 !100*x end\")\r"},
		{After: "$ ", Keys: io}, // C04, longer than the terminal
		{After: "$ ", Keys: "SHOW NOSUCHTHING\r"},
		{After: "$ ", Keys: io}, // C06
		{After: "$ ", Keys: "INQUIRE C07 \"c07 value\"\r"},
		{After: "c07 value: ", Keys: "abc\r"},
		{After: "$ ", Keys: io}, // C07
		{After: "$ ", Keys: "LOGOUT\r"},
	}, nil, nil)

	got := s.ConsoleTranscript()
	if !ok {
		t.Fatalf("the script stalled:\n%s", got)
	}

	var counts []int

	for _, m := range regexp.MustCompile(`(?m)^BUFIO=(\d+)$`).FindAllStringSubmatch(got, -1) {
		n, _ := strconv.Atoi(m[1])
		counts = append(counts, n)
	}

	// VMS 7.1's differences, case by case (A.4's "Adds" and IO's 2).
	want := []struct {
		what string
		adds int
	}{
		{"nothing (C01)", 2},
		{"an empty line (C02)", 3},
		{"SHOW TIME (C03)", 4},
		{"a WRITE (C04)", 4},
		{"a WRITE longer than the terminal (C04)", 4},
		{"a message of two lines (C06)", 5},
		{"INQUIRE (C07)", 4},
	}

	if len(counts) != len(want)+1 {
		t.Fatalf("%d counts, want %d:\n%s", len(counts), len(want)+1, got)
	}

	for i, w := range want {
		if d := counts[i+1] - counts[i]; d != w.adds {
			t.Errorf("%s: BUFIO went up %d, want %d", w.what, d, w.adds)
		}
	}

	if t.Failed() {
		t.Logf("transcript:\n%s", got)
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
