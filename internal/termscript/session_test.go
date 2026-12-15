package termscript

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// The expected captures here are worked out by hand from the capture's
// rules (Decision 4) and the fake's canned output, never copied from a
// run.

// runScript parses src and runs it on term.
func runScript(t *testing.T, term Terminal, opts Options, src string) *Result {
	t.Helper()

	sc, err := Parse("TEST", src)
	if err != nil {
		t.Fatal(err)
	}

	return sc.Run(NewSession(term, opts))
}

// wantCapture compares a capture with the expected lines.
func wantCapture(t *testing.T, r *Result, lines ...string) {
	t.Helper()

	if want := strings.Join(lines, "\n") + "\n"; r.Capture != want {
		t.Errorf("capture:\n%s\nwant:\n%s", r.Capture, want)
	}
}

// wantFailures compares a result's failures with the expected ones.
func wantFailures(t *testing.T, r *Result, want ...Failure) {
	t.Helper()

	if !slices.Equal(r.Failures, want) {
		t.Errorf("failures %v, want %v", r.Failures, want)
	}
}

// TestRunDialog runs a short DCL-like dialog and checks the whole
// capture: the start and end events, each statement where it came, and
// the output's tags.
func TestRunDialog(t *testing.T) {
	t.Parallel()

	term := newFake("\r\n$ ", true,
		cue{on: "SHOW TIME\r", send: "SHOW TIME\r\n  11-DEC-2026 10:00:00\r\n$ ", waiting: true})

	r := runScript(t, term, Options{}, `WAIT INPUT
TYPE "SHOW TIME"   ! the echo comes with the answer
WAIT "$ "
EXIT
SAY "not reached"
`)

	wantFailures(t, r)
	wantCapture(t, r,
		"# script TEST started",
		"|",
		": $<SP>",
		"# 1 WAIT INPUT",
		`# 2 TYPE "SHOW TIME"`,
		"| SHOW TIME",
		"|   11-DEC-2026 10:00:00",
		": $<SP>",
		`# 3 WAIT "$ "`,
		"# 4 EXIT",
		"# script TEST ended, 0 failures",
	)

	if got := term.typed(); got != "SHOW TIME\r" {
		t.Errorf("typed %q", got)
	}

	if !r.OK() || string(r.Output) != "\r\n$ SHOW TIME\r\n  11-DEC-2026 10:00:00\r\n$ " {
		t.Errorf("output %q", r.Output)
	}

	if back, err := DecodeCapture(r.Capture); err != nil || string(back) != string(r.Output) {
		t.Errorf("DecodeCapture: %q %v", back, err)
	}
}

// TestWaitMark checks Decision 3: a WAIT looks only after the mark, so
// the prompt already on the line can't satisfy a wait after keys are
// typed, and a match moves the mark past itself.
func TestWaitMark(t *testing.T) {
	t.Parallel()

	term := newFake("$ ", true,
		cue{on: "\r", send: "\r\nworking\r\n", delay: 30 * time.Millisecond},
	)

	s := NewSession(term, Options{})

	if err := s.Send([]byte("\r")); err != nil {
		t.Fatal(err)
	}

	// The old "$ " is before the mark: this wait must time out, though
	// "$ " is in the output.
	if err := s.WaitFor("$ ", 100*time.Millisecond); err == nil {
		t.Error(`WAIT "$ " met by the old prompt`)
	}

	if err := s.WaitFor("work", time.Second); err != nil {
		t.Fatal(err)
	}

	// "work" is now before the mark; "ing" after it.
	if err := s.Expect("working"); err != nil {
		t.Error(err) // EXPECT looks from the keys, not the mark
	}

	term.emit("working again\r\n")

	if err := s.WaitFor("ing", time.Second); err != nil {
		t.Error(err)
	}

	if err := s.WaitFor("ing", time.Second); err != nil {
		t.Error(err) // the second "ing", in "working again"
	}

	if err := s.WaitFor("ing", 50*time.Millisecond); err == nil {
		t.Error("a third ing found")
	}

	wantFailures(t, s.Finish(),
		Failure{Reason: `"$ " not seen within 0.1 seconds`},
		Failure{Reason: `"ing" not seen within 0.05 seconds`})
}

// TestWaitMatchGroups checks WAIT MATCH's groups in a later SEND (as
// ttprobe answered OPCOM's request numbers), and an unset group's
// failure.
func TestWaitMatchGroups(t *testing.T) {
	t.Parallel()

	term := newFake("", false,
		cue{on: "REQUEST\r", send: "%OPCOM, request 42 from user TOM\r\n"},
		cue{on: "REPLY/TO=42 TOM\r", send: "done\r\n"},
	)

	r := runScript(t, term, Options{}, `SEND "REQUEST<CR>"
WAIT MATCH "request (\d+) from user ([A-Z]+)"
SEND "REPLY/TO=<$1> <$2><CR>"
WAIT "done"
SEND "<$3>"
`)

	wantFailures(t, r, Failure{Line: 5, Reason: "<$3> has no value, no WAIT MATCH has set it"})

	if got := term.typed(); got != "REQUEST\rREPLY/TO=42 TOM\r" {
		t.Errorf("typed %q", got)
	}
}

// TestFailures checks a WAIT's timeout: its line and reason in the
// Result, the capture, and the operator; SET FAILURE CONTINUE going on
// past it, and STOP ending the script.
func TestFailures(t *testing.T) {
	t.Parallel()

	op := &fakeOperator{}
	term := newFake("", false)

	r := runScript(t, term, Options{Operator: op}, `SET FAILURE CONTINUE
WAIT "never" TIMEOUT 0.02
SET FAILURE STOP
SET TIMEOUT 0.01
WAIT "never again"
NOTE "not reached"
`)

	want := []Failure{
		{Line: 2, Reason: `"never" not seen within 0.02 seconds`},
		{Line: 5, Reason: `"never again" not seen within 0.01 seconds`},
	}

	wantFailures(t, r, want...)

	if !slices.Equal(op.failed, want) || r.OK() {
		t.Errorf("operator saw %v", op.failed)
	}

	wantCapture(t, r,
		"# script TEST started",
		"# 1 SET FAILURE CONTINUE",
		`# 2 WAIT "never" TIMEOUT 0.02`,
		`# FAILED at line 2: "never" not seen within 0.02 seconds`,
		"# 3 SET FAILURE STOP",
		"# 4 SET TIMEOUT 0.01",
		`# 5 WAIT "never again"`,
		`# FAILED at line 5: "never again" not seen within 0.01 seconds`,
		"# script TEST ended, 2 failures",
	)

	if r.Failures[0].Error() != `line 2: "never" not seen within 0.02 seconds` {
		t.Errorf("%q", r.Failures[0].Error())
	}
}

// TestScreenWaits checks WAIT SCREEN for text drawn in pieces at cursor
// positions (A.3: the bytes never hold "[EOB]" whole), EXPECT SCREEN with
// and without ROW, EXPECT CURSOR, and a failure's picture.
func TestScreenWaits(t *testing.T) {
	t.Parallel()

	// A 20 x 4 screen. "[EO" at row 2, column 1, then "B]" placed after
	// it with a cursor move; the status line in reverse on row 4; the
	// cursor left at 1,1.
	term := newFake("", false, cue{
		on:    "\r",
		send:  "\x1b[2J\x1b[2;1H[EO\x1b[2;4HB]\x1b[4;1H\x1b[7mMAIN\x1b[m\x1b[1;1H",
		delay: 20 * time.Millisecond,
	})

	r := runScript(t, term, Options{Columns: 20, Rows: 4}, `SET FAILURE CONTINUE
SEND "<CR>"
WAIT SCREEN "[EOB]" ROW 2 TIMEOUT 2
EXPECT SCREEN "MAIN" ROW 4
EXPECT SCREEN "MAIN"
EXPECT CURSOR 1 1
EXPECT "[EOB]"
EXPECT SCREEN "MAIN" ROW 3
EXPECT CURSOR 2 1
WAIT SCREEN "x" ROW 5 TIMEOUT 0.01
`)

	wantFailures(t, r,
		Failure{Line: 7, Reason: `"[EOB]" not in the output`},
		Failure{Line: 8, Reason: `"MAIN" not on row 3`},
		Failure{Line: 9, Reason: "the cursor is at 1,1, not 2,1"},
		Failure{Line: 10, Reason: "row 5 is not on the screen, which has 4 rows"},
	)

	// The picture after line 8's failure: worked from the output above.
	picture := strings.Join([]string{
		`# FAILED at line 8: "MAIN" not on row 3`,
		"# SCREEN 20x4, cursor 1,1, keypad numeric, cursor keys normal",
		"#    1 |                    |",
		"#    2 |[EOB]               |",
		"#    3 |                    |",
		"#    4 |MAIN                |",
		"#      reverse: row 4, columns 1-4",
		"# 9 EXPECT CURSOR 2 1",
	}, "\n")

	if !strings.Contains(r.Capture, picture) {
		t.Errorf("capture:\n%s\nwant within it:\n%s", r.Capture, picture)
	}
}

// TestKeyModes checks that KEY sends what a VT100 in the screen's present
// modes sends: the program's DECKPAM and DECCKM, taken from its output
// before the keys are typed, change the arrow and keypad codes; *n
// repeats.
func TestKeyModes(t *testing.T) {
	t.Parallel()

	term := newFake("", false, cue{on: "\x1b[B", send: "\x1b=\x1b[?1h"})

	r := runScript(t, term, Options{}, `KEY DOWN KP7
KEY DOWN*2 KP7 PF1 CTRL/Z RETURN
`)

	wantFailures(t, r)

	if got, want := term.typed(), "\x1b[B7"+"\x1bOB\x1bOB\x1bOw\x1bOP\x1a\r"; got != want {
		t.Errorf("typed %q, want %q", got, want)
	}
}

// TestEDTKeyNames checks SET KEYNAMES EDT: EDT's keypad functions by
// name, a GOLD function as PF1 and its key, a repeat, and FIND and HELP
// as the LK201's keys again under SET KEYNAMES VT100. An EDT-only name
// under VT100 fails with a hint.
func TestEDTKeyNames(t *testing.T) {
	t.Parallel()

	// The program has put the keypad in application mode.
	term := newFake("\x1b=", false)

	r := runScript(t, term, Options{}, `SET KEYNAMES EDT
KEY FNDNXT FIND GOLD PAGE COMMAND DEL-L*2 OPEN-LINE ENTER
SET KEYNAMES VT100
KEY FIND HELP
KEY FNDNXT
`)

	wantFailures(t, r, Failure{Line: 5, Reason: "FNDNXT is EDT's name for a key; SET KEYNAMES EDT first"})

	want := "\x1bOR" + "\x1bOP\x1bOR" + "\x1bOP\x1bOw" + "\x1bOP\x1bOw" + "\x1bOS\x1bOS" + "\x1bOP\x1bOp" + "\x1bOM" +
		"\x1b[1~\x1b[28~"
	if got := term.typed(); got != want {
		t.Errorf("typed %q, want %q", got, want)
	}
}

// TestBreak checks KEY BREAK on a Terminal with a BREAK and on one
// without.
func TestBreak(t *testing.T) {
	t.Parallel()

	bt := breakTerm{newFake("", false)}
	r := runScript(t, bt, Options{}, "KEY CTRL/C BREAK RETURN\n")

	wantFailures(t, r)

	if got := bt.typed(); got != "\x03<BREAK>\r" || bt.breaks != 1 {
		t.Errorf("typed %q", got)
	}

	plain := newFake("", false)
	r = runScript(t, plain, Options{}, "KEY CTRL/C BREAK RETURN\n")

	wantFailures(t, r, Failure{Line: 1, Reason: "the terminal has no BREAK"})

	if got := plain.typed(); got != "\x03" {
		t.Errorf("typed %q", got)
	}
}

// TestReplies checks that the screen's answers to DA and DSR are typed at
// the line and noted in the capture right after the request.
func TestReplies(t *testing.T) {
	t.Parallel()

	term := newFake("A\x1b[cB\x1b[6n", false)
	r := runScript(t, term, Options{}, "NOTE \"done\"\n")

	if got := term.typed(); got != "\x1b[?1;2c\x1b[1;3R" {
		t.Errorf("typed %q", got)
	}

	wantCapture(t, r,
		"# script TEST started",
		": A<ESC>[c",
		"# the terminal answers <ESC>[?1;2c",
		": B<ESC>[6n",
		"# the terminal answers <ESC>[1;3R",
		`# 1 NOTE "done"`,
		"# script TEST ended, 0 failures",
	)
}

// TestCaptureOff checks CAPTURE OFF and ON: the output between them is
// left out, with a note of how much; the screen still sees it.
func TestCaptureOff(t *testing.T) {
	t.Parallel()

	term := newFake("", false,
		cue{on: "1", send: "banner\r\n"},
		cue{on: "2", send: "kept\r\n"},
	)

	r := runScript(t, term, Options{}, `CAPTURE OFF
SEND "1"
WAIT "banner<CR><LF>"
CAPTURE ON
SEND "2"
WAIT "kept"
CAPTURE OFF
`)

	wantCapture(t, r,
		"# script TEST started",
		"# 1 CAPTURE OFF",
		`# 2 SEND "1"`,
		`# 3 WAIT "banner<CR><LF>"`,
		"# 4 CAPTURE ON",
		"# 8 bytes of output left out",
		`# 5 SEND "2"`,
		": kept", // a WAIT is noted where it was met: after its match
		`# 6 WAIT "kept"`,
		"|",
		"# 7 CAPTURE OFF",
		"# script TEST ended, 0 failures",
	)

	if !r.Screen.Contains("banner") {
		t.Error("the screen missed the left-out output")
	}
}

// TestCaptureOffFirst checks CAPTURE OFF as a script's first statement:
// output already sent but not yet taken, as a boot's is under --script,
// is left out too, so the capture doesn't depend on how far the boot had
// got when the script began.
func TestCaptureOffFirst(t *testing.T) {
	t.Parallel()

	term := newFake("govax 1.2\r\n$ ", true)

	r := runScript(t, term, Options{}, `CAPTURE OFF
WAIT INPUT
CAPTURE ON
`)

	wantCapture(t, r,
		"# script TEST started",
		"# 1 CAPTURE OFF",
		"# 2 WAIT INPUT",
		"# 3 CAPTURE ON",
		"# 13 bytes of output left out",
		"# script TEST ended, 0 failures",
	)
}

// TestSessionEnd checks WAIT END, a statement that needs the session
// after it ended, a WAIT that can't be met once it ends, and HANGUP.
func TestSessionEnd(t *testing.T) {
	t.Parallel()

	term := newFake("$ ", true, cue{on: "LOGOUT\r", send: "LOGOUT\r\n  logged out\r\n", end: true, delay: 10 * time.Millisecond})

	r := runScript(t, term, Options{}, `SET FAILURE CONTINUE
TYPE "LOGOUT"
WAIT END TIMEOUT 2
WAIT "never"
WAIT INPUT
TYPE "SHOW TIME"
HANGUP
`)

	wantFailures(t, r,
		Failure{Line: 4, Reason: `"never" not seen before the session ended`},
		Failure{Line: 5, Reason: "the session ended"},
		Failure{Line: 6, Reason: "the session has ended"},
	)

	if term.hungUp {
		t.Error("HANGUP hung up an ended session")
	}

	live := newFake("", false)
	r = runScript(t, live, Options{}, "HANGUP\nWAIT END TIMEOUT 1\n")

	wantFailures(t, r)

	if !live.hungUp {
		t.Error("HANGUP didn't hang up")
	}
}

// TestOperator checks SAY and PAUSE with an operator who answers, PAUSE
// with none, and the operator's stop (Ctrl/C) in the middle of a wait.
func TestOperator(t *testing.T) {
	t.Parallel()

	op := &fakeOperator{answer: true}
	r := runScript(t, newFake("", false), Options{Operator: op}, `SAY "hello <LT>there>"
PAUSE "look"
`)

	if !slices.Equal(op.said, []string{"hello <there>"}) || !slices.Equal(op.paused, []string{"look"}) {
		t.Errorf("said %q, paused %q", op.said, op.paused)
	}

	if strings.Contains(r.Capture, "no operator") {
		t.Error("an answered pause noted as unanswered")
	}

	r = runScript(t, newFake("", false), Options{}, "PAUSE \"look\"\n")

	if !strings.Contains(r.Capture, "# 1 PAUSE \"look\"\n# no operator to answer the pause\n") {
		t.Errorf("capture:\n%s", r.Capture)
	}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(30*time.Millisecond, cancel)

	r = runScript(t, newFake("", false), Options{Context: ctx}, "WAIT \"never\" TIMEOUT 10\nNOTE \"not reached\"\n")

	wantFailures(t, r, Failure{Line: 1, Reason: "stopped by the operator"})

	if !r.Stopped || r.OK() || strings.Contains(r.Capture, "not reached") {
		t.Errorf("capture:\n%s", r.Capture)
	}
}

// TestWaitQuiet checks WAIT QUIET: met once output stops for the time
// given, counted from the keys typed when they were typed last.
func TestWaitQuiet(t *testing.T) {
	t.Parallel()

	term := newFake("", false, cue{on: "go", send: "1", delay: 20 * time.Millisecond})
	s := NewSession(term, Options{})

	start := time.Now()

	if err := s.Send([]byte("go")); err != nil {
		t.Fatal(err)
	}

	if err := s.WaitQuiet(60*time.Millisecond, time.Second); err != nil {
		t.Fatal(err)
	}

	// The output came at about 20 ms, so quiet holds at about 80 ms.
	if d := time.Since(start); d < 80*time.Millisecond {
		t.Errorf("quiet after %v", d)
	}

	if string(s.Raw()) != "1" {
		t.Errorf("raw %q", s.Raw())
	}

	term.emit("more")

	if err := s.WaitQuiet(time.Second, 50*time.Millisecond); err == nil {
		t.Error("quiet met during output")
	}
}

// TestKeyDelay checks SET KEYDELAY: the keys go in one at a time, an
// escape sequence whole.
func TestKeyDelay(t *testing.T) {
	t.Parallel()

	got := splitKeys([]byte("ab\x1b[24;1Hc\x1bOP\x9bA\x1b?w\x8fq\x1b\x1b[\x18d\x1bO"))
	want := []string{"a", "b", "\x1b[24;1H", "c", "\x1bOP", "\x9bA", "\x1b?w", "\x8fq", "\x1b", "\x1b[", "\x18", "d", "\x1bO"}

	if len(got) != len(want) {
		t.Fatalf("%q", got)
	}

	for i := range want {
		if string(got[i]) != want[i] {
			t.Errorf("key %d: %q, want %q", i, got[i], want[i])
		}
	}

	term := newFake("", false)
	s := NewSession(term, Options{})
	s.SetKeyDelay(15 * time.Millisecond)

	start := time.Now()

	if err := s.Send([]byte("a\x1bOPb")); err != nil {
		t.Fatal(err)
	}

	if d := time.Since(start); d < 30*time.Millisecond {
		t.Errorf("three keys in %v", d)
	}

	if term.typed() != "a\x1bOPb" {
		t.Errorf("typed %q", term.typed())
	}
}

// TestDirectCalls checks the capture of steps a Go test calls directly:
// each describes itself, with no line number.
func TestDirectCalls(t *testing.T) {
	t.Parallel()

	term := newFake("$ ", true, cue{on: "\r", send: "DIR\r\n$ ", waiting: true})
	s := NewSession(term, Options{Name: "GO"})

	_ = s.WaitInput(time.Second)
	_ = s.Type("DIR")
	_ = s.Key(KeyPress{"DOWN", 2})
	_ = s.ExpectScreen("nothing", 0)

	r := s.Finish()

	if !strings.HasPrefix(r.Capture, strings.Join([]string{
		": $<SP>",
		"# WAIT INPUT",
		`# TYPE "DIR"`,
		"| DIR",
		": $<SP>",
		"# KEY DOWN*2",
		`# EXPECT SCREEN "nothing"`,
		`# FAILED: "nothing" not on the screen`,
		"# SCREEN 80x24",
	}, "\n")) {
		t.Errorf("capture:\n%s", r.Capture)
	}

	if !strings.HasSuffix(r.Capture, "# script GO ended, 1 failure\n") {
		t.Errorf("capture ends:\n%s", r.Capture)
	}
}

// interactOperator is an Operator at a keyboard: at INTERACT it types
// its keys, then hands the keyboard back.
type interactOperator struct {
	fakeOperator
	keys  []string
	texts []string
}

func (o *interactOperator) Interact(text string) (<-chan []byte, bool) {
	o.texts = append(o.texts, text)

	ch := make(chan []byte, len(o.keys))
	for _, k := range o.keys {
		ch <- []byte(k)
	}

	close(ch)

	return ch, true
}

// TestInteract checks INTERACT: the operator's keys go to the session
// and aren't in the capture, their output is, the keyboard handed back is
// noted, and a WAIT after it looks only past where the output stood then.
// With no operator at a keyboard it is a failure.
func TestInteract(t *testing.T) {
	t.Parallel()

	term := newFake("Password: ", true,
		cue{on: "secret\r", send: "\r\nwelcome\r\n$ ", waiting: true},
		cue{on: "X\r", send: "X\r\nwelcome back\r\n$ ", waiting: true},
	)
	op := &interactOperator{keys: []string{"sec", "ret\r"}}

	r := runScript(t, term, Options{Operator: op}, `INTERACT "Log in, then press Ctrl/\ "
TYPE "X"
WAIT "welcome"
`)

	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	if string(term.fed) != "secret\rX\r" || !slices.Equal(op.texts, []string{`Log in, then press Ctrl/\ `}) {
		t.Errorf("fed %q, shown %q", term.fed, op.texts)
	}

	wantCapture(t, r,
		"# script TEST started",
		": Password:<SP>",
		`# 1 INTERACT "Log in, then press Ctrl/\ "`,
		"|",
		"| welcome",
		": $<SP>",
		"# the operator handed the keyboard back",
		`# 2 TYPE "X"`,
		"| X",
		": welcome",
		`# 3 WAIT "welcome"`,
		"|  back", // the first "welcome", before the mark, didn't meet it
		": $<SP>",
		"# script TEST ended, 0 failures",
	)

	none := runScript(t, newFake("$ ", true), Options{Operator: &fakeOperator{}}, `INTERACT "log in"`)
	wantFailures(t, none, Failure{Line: 1, Reason: "no operator at a keyboard to hand it to"})
}

// endingOperator is an Operator at a keyboard who never hands it back,
// told (InteractEnder) when the session ends.
type endingOperator struct {
	fakeOperator
	ended bool
}

func (o *endingOperator) Interact(string) (<-chan []byte, bool) {
	return make(chan []byte), true
}

func (o *endingOperator) EndInteract() { o.ended = true }

// TestInteractSessionEnds: a session that ends while the operator has the
// keyboard takes it back at once, telling an InteractEnder, and the
// script goes on (here, to a WAIT that then fails as after any end).
func TestInteractSessionEnds(t *testing.T) {
	t.Parallel()

	term := newFake("$ ", true, cue{on: "LOGOUT\r", send: "  logged out\r\n", end: true})
	op := &endingOperator{}

	r := runScript(t, term, Options{Operator: op}, `SET FAILURE CONTINUE
TYPE "LOGOUT"
INTERACT "watch it go"
WAIT "$ " TIMEOUT 1
`)

	wantFailures(t, r, Failure{Line: 4, Reason: `"$ " not seen before the session ended`})

	if !op.ended || !strings.Contains(r.Capture, "# the session ended while the operator had the keyboard") {
		t.Errorf("ended %v; capture:\n%s", op.ended, r.Capture)
	}
}

// TestSetSize: SET SIZE tells a Resizer and resizes the screen model, at
// 132 × 50 and 100 × 30; a Terminal that isn't one, or refuses, fails it.
func TestSetSize(t *testing.T) {
	t.Parallel()

	term := &sizeTerm{fakeTerm: newFake("hi", true,
		cue{on: "A", send: "\x1b[50;132HZ", waiting: true},
		cue{on: "B", send: "\x1b[30;100HY\x1b[30;101HX", waiting: true})}

	r := runScript(t, term, Options{}, `SET SIZE 132 50
TYPE "A"
WAIT INPUT
EXPECT CURSOR 50 132
SET SIZE 100 30
TYPE "B"
WAIT INPUT
EXPECT CURSOR 30 100
`)
	wantFailures(t, r)

	if want := [][2]int{{132, 50}, {100, 30}}; !slices.Equal(term.sizes, want) {
		t.Errorf("sizes %v, want %v", term.sizes, want)
	}

	if c, rows := r.Screen.Size(); c != 100 || rows != 30 {
		t.Errorf("screen %d x %d", c, rows)
	}

	// A cursor address past the edge is held at it: X overwrote Y.
	if got := r.Screen.Row(30); !strings.HasSuffix(got, "X") || strings.Contains(got, "Y") {
		t.Errorf("row 30 %q", got)
	}

	if got := strings.TrimRight(r.Screen.Row(1), " "); got != "hi" {
		t.Errorf("row 1 %q, the text before the resizes", got)
	}

	// A Terminal that can't be resized fails SET SIZE, the size kept.
	r = runScript(t, newFake("", true), Options{}, "SET FAILURE CONTINUE\nSET SIZE 132 50\n")
	wantFailures(t, r, Failure{Line: 2, Reason: "this terminal can't be resized"})

	if c, rows := r.Screen.Size(); c != 80 || rows != 24 {
		t.Errorf("screen %d x %d after a failed SET SIZE", c, rows)
	}

	refusing := &sizeTerm{fakeTerm: newFake("", true), refuse: errors.New("no window")}
	r = runScript(t, refusing, Options{}, "SET SIZE 100 30\n")
	wantFailures(t, r, Failure{Line: 1, Reason: "the terminal can't be resized, no window"})
}

// selfAnswering is a fake whose far end answers the host's requests
// itself, as the web terminal's emulator does (SelfAnswerer).
type selfAnswering struct{ *fakeTerm }

func (selfAnswering) AnswersItself() bool { return true }

// TestSelfAnswerer: a far end that answers itself isn't typed the
// answers, which the capture still notes where the requests were.
func TestSelfAnswerer(t *testing.T) {
	t.Parallel()

	term := newFake("A\x1b[cB\x1b[6n", false)
	r := runScript(t, selfAnswering{term}, Options{}, "NOTE \"done\"\n")

	if got := term.typed(); got != "" {
		t.Errorf("typed %q", got)
	}

	wantCapture(t, r,
		"# script TEST started",
		": A<ESC>[c",
		"# the terminal answers <ESC>[?1;2c",
		": B<ESC>[6n",
		"# the terminal answers <ESC>[1;3R",
		`# 1 NOTE "done"`,
		"# script TEST ended, 0 failures",
	)
}
