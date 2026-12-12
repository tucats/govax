package corevms

import (
	"errors"
	"testing"

	"github.com/tucats/govax/internal/sched"
)

// Key reads (keyread.go; docs/planning/PHASE-169 - EDT screen.md,
// subtask 2): one key at a time from a driven terminal, unechoed, an
// escape sequence whole.

// keyReader is a process on env's driven terminal, and a function that
// makes its key read as a command in Go would: again after each wait.
func keyReader(t *testing.T, env *Environment) (*Environment, func() (string, bool, error)) {
	t.Helper()

	p := newProcess(t, env)
	p.terminal = env.terminal

	return p, func() (string, bool, error) {
		key, ok, err := p.ReadTerminalKey()
		p.enterWait(errors.Is(err, ErrWait))

		return key, ok, err
	}
}

// TestKeyRead: a key read waits in LEF until a key is typed, echoes
// nothing, and gets the key: a character, a control character (Return,
// DEL, Ctrl/U, Ctrl/Z, none of them editing or ending the input), or a
// whole escape sequence. Keys typed ahead are read one by one.
func TestKeyRead(t *testing.T) {
	env, line, _, _ := drivenFixture(t)
	p, read := keyReader(t, env)

	if !p.KeyReads() {
		t.Fatal("a driven terminal doesn't read keys")
	}

	if _, _, err := read(); !errors.Is(err, ErrWait) {
		t.Fatalf("the read with nothing typed: %v, want ErrWait", err)
	}

	env.pollEvents()
	wantState(t, p, sched.StateLEF, sched.ResourceNone)

	if !p.terminal.ReadArmed() {
		t.Error("the key read isn't armed")
	}

	line.Feed("a")
	env.pollEvents()
	wantState(t, p, sched.StateCOM, sched.ResourceNone)

	if !p.TerminalReadReady() {
		t.Error("TerminalReadReady is false with the key typed")
	}

	if got, ok, err := read(); err != nil || !ok || got != "a" {
		t.Fatalf("the read: %q, %v, %v; want a", got, ok, err)
	}

	line.Feed("x\x1b[A\r\x7f\x15\x1a\x1bOPé")

	for _, want := range []string{"x", "\x1b[A", "\r", "\x7f", "\x15", "\x1a", "\x1bOP", "é"} {
		if got, ok, err := read(); err != nil || !ok || got != want {
			t.Errorf("the read: %q, %v, %v; want %q", got, ok, err, want)
		}
	}

	if got := line.TakeOutput(); got != "" {
		t.Errorf("the key reads echoed %q", got)
	}
}

// TestKeyRead_lineRead: a line read after key reads reads its line as
// ever, and a key read after a line read its key: Ctrl/Z ending a key
// read doesn't make the next line read the end of the input, nor does a
// line Ctrl/Z ended make the next key read one.
func TestKeyRead_lineRead(t *testing.T) {
	env, line, _, _ := drivenFixture(t)
	p, readKey := keyReader(t, env)

	line.Feed("\x1aline\r")

	if got, ok, err := readKey(); err != nil || !ok || got != "\x1a" {
		t.Fatalf("the key read: %q, %v, %v; want Ctrl/Z", got, ok, err)
	}

	if got, ok, err := p.ReadInputLine("> ", 80); err != nil || !ok || got != "line" {
		t.Fatalf("the line read: %q, %v, %v; want line", got, ok, err)
	}

	line.Feed("text\x1ak")

	if got, ok, err := p.ReadInputLine("> ", 80); err != nil || !ok || got != "text" {
		t.Fatalf("the line Ctrl/Z ended: %q, %v, %v; want text", got, ok, err)
	}

	if got, ok, err := readKey(); err != nil || !ok || got != "k" {
		t.Errorf("the key read after it: %q, %v, %v; want k", got, ok, err)
	}
}

// TestKeyRead_hangUp: a key read waiting when the line hangs up ends,
// ok false.
func TestKeyRead_hangUp(t *testing.T) {
	env, line, _, _ := drivenFixture(t)
	p, read := keyReader(t, env)

	if _, _, err := read(); !errors.Is(err, ErrWait) {
		t.Fatalf("the read with nothing typed: %v, want ErrWait", err)
	}

	line.HangUp()
	env.pollEvents()

	if !p.TerminalReadReady() {
		t.Error("TerminalReadReady is false after the hang-up")
	}

	if got, ok, err := read(); err != nil || ok {
		t.Errorf("the read after the hang-up: %q, %v, %v; want not ok", got, ok, err)
	}
}

// TestKeyRead_ctrlC: a Ctrl/C a command takes, typed at its key read, is
// noted for the command (CancelPending), and the read isn't armed again.
func TestKeyRead_ctrlC(t *testing.T) {
	env, line, _, _ := drivenFixture(t)
	p, read := keyReader(t, env)

	p.terminal.SetCommandCtrlC(true)

	if _, _, err := read(); !errors.Is(err, ErrWait) {
		t.Fatalf("the read with nothing typed: %v, want ErrWait", err)
	}

	line.Feed("\x03")
	env.pollEvents()

	if !p.terminal.CancelPending() {
		t.Error("the Ctrl/C wasn't noted for the command")
	}

	if p.terminal.ReadArmed() {
		t.Error("the key read was armed again after the Ctrl/C")
	}

	p.TerminalDone()
	p.terminal.TakeCancel()

	line.Feed("q")

	if got, ok, err := read(); err != nil || !ok || got != "q" {
		t.Errorf("the next read: %q, %v, %v; want q", got, ok, err)
	}
}

// TestKeyRead_noScheduler: with the scheduler off a key read waits for
// its key, typed on another goroutine.
func TestKeyRead_noScheduler(t *testing.T) {
	env, _ := fixture()

	line := NewDrivenVirtualLine("vt100", 80, 24)
	env.terminal = NewTerminalOn("", line)

	go line.Feed("\x1b[B")

	if got, ok, err := env.ReadTerminalKey(); err != nil || !ok || got != "\x1b[B" {
		t.Errorf("read %q, %v, %v; want Down", got, ok, err)
	}
}

// TestKeyRead_notDriven: a terminal govax doesn't drive reads no keys.
func TestKeyRead_notDriven(t *testing.T) {
	env, _ := fixture()
	env.terminal = NewTerminal("", nil, nil)

	if env.KeyReads() {
		t.Error("KeyReads is true for a terminal not driven")
	}

	if _, ok, err := env.ReadTerminalKey(); ok || err != nil {
		t.Errorf("ReadTerminalKey: %v, %v; want not ok", ok, err)
	}
}
