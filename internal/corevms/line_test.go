package corevms

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/sched"
)

// TestVirtualLine: a test's scripted line (PHASE-141, subtask 7). Keys
// fed are read in order, and make it ready; what is written is its
// output; its size and type are what it was given; the wake-up is called
// for each feed and the hang-up; after the hang-up, the keys fed before
// are read, then io.EOF, and a read waiting ends.
func TestVirtualLine(t *testing.T) {
	l := NewVirtualLine("vt100", 80, 24)

	wakes := 0
	l.SetWakeUp(func() { wakes++ })

	if l.Ready() {
		t.Fatal("ready with nothing fed")
	}

	l.Feed("ab")
	l.Feed("c")

	if !l.Ready() || wakes != 2 {
		t.Fatalf("ready %v, wakes %d; want ready, 2", l.Ready(), wakes)
	}

	buf := make([]byte, 8)
	if n, err := l.Read(buf); err != nil || string(buf[:n]) != "abc" {
		t.Errorf("read %q, %v; want abc", buf[:n], err)
	}

	_, _ = l.Write([]byte("$ "))

	if l.TakeOutput() != "$ " || l.Output() != "" {
		t.Error("output not recorded, or not forgotten")
	}

	l.Resize(132, 48)

	if c, r := l.Size(); c != 132 || r != 48 || l.Type() != "vt100" {
		t.Errorf("size %dx%d, type %q; want 132x48, vt100", c, r, l.Type())
	}

	// A resize wakes the machine, which takes it once.
	if wakes != 3 || !l.TakeResize() || l.TakeResize() {
		t.Errorf("wakes %d after the resize, or not taken once; want 3", wakes)
	}

	// A read waiting for a key ends at the hang-up.
	got := make(chan error)

	go func() {
		_, err := l.Read(buf)
		got <- err
	}()

	l.HangUp()

	if err := <-got; !errors.Is(err, io.EOF) {
		t.Errorf("waiting read at the hang-up: %v; want io.EOF", err)
	}

	l.Feed("lost")

	if !l.HungUp() || !l.Ready() || wakes != 5 {
		t.Errorf("hung up %v, ready %v, wakes %d; want true, true, 5", l.HungUp(), l.Ready(), wakes)
	}

	if n, err := l.Read(buf); n != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("read after the hang-up: %d, %v; want io.EOF", n, err)
	}
}

// TestTerminal_line: a Terminal talks to a Line. One made from streams
// can say whether a read would wait only if its input can, as before; its
// hang-up ends its reads. One on a virtual line, in a System's table,
// wakes the System when a key is fed, so the idle wait ends at once, and
// a process reading it waits in the scheduler until its line comes.
func TestTerminal_line(t *testing.T) {
	plain := NewTerminal("", strings.NewReader("x"), io.Discard)
	if _, ok := plain.in.(TerminalSource); ok {
		t.Error("a terminal on a plain reader says whether it's ready")
	}

	if _, ok := NewTerminal("", &scriptedTerminal{}, nil).in.(TerminalSource); !ok {
		t.Error("a terminal on a TerminalSource doesn't say whether it's ready")
	}

	if NewTerminal("", nil, nil).in != nil {
		t.Error("a terminal with no input has one")
	}

	plain.HangUp()

	if n, err := plain.in.Read(make([]byte, 1)); n != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("read after the hang-up: %d, %v; want io.EOF", n, err)
	}

	env, _ := fixture()
	withScheduler(env)

	line := NewVirtualLine("xterm", 100, 30)
	term := NewTerminalOn("TTA1", line)
	env.AddTerminal(term)

	if c, r := term.Size(); c != 100 || r != 30 || term.Type() != "xterm" || term.Line() != line {
		t.Errorf("terminal's size %dx%d, type %q; want the line's", c, r, term.Type())
	}

	p := newProcess(t, env)
	p.terminal = term

	if _, _, err := p.ReadInputLine("$ ", 80); !errors.Is(err, ErrWait) {
		t.Fatalf("read with nothing typed: %v; want ErrWait", err)
	}

	p.enterWait(true)

	if line.TakeOutput() != "$ " {
		t.Error("the read's prompt wasn't written to the line")
	}

	// Fed from another goroutine while the System waits idle: the wake-up
	// ends the wait long before its limit.
	go func() {
		time.Sleep(20 * time.Millisecond)
		line.Feed("hello\r")
	}()

	start := time.Now()

	if !env.waitForTerminalInput(10 * time.Second) {
		t.Fatal("the idle wait didn't look at the line")
	}

	if waited := time.Since(start); waited > 5*time.Second {
		t.Errorf("the idle wait took %v; want the feed to end it", waited)
	}

	env.pollEvents()
	wantState(t, p, sched.StateCOM, sched.ResourceNone)

	if got, _, err := p.ReadInputLine("$ ", 80); err != nil || got != "hello" {
		t.Errorf("read %q, %v; want hello", got, err)
	}

	console := env.NewConsoleTerminalOn(NewVirtualLine("", 0, 0))
	if console.Device() != "TTA0" || env.System.Terminal("TTA0") != console {
		t.Errorf("console on a line: %q; want TTA0, in the table", console.Device())
	}
}
