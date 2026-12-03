package machine

import (
	"io"
	"testing"
	"time"
)

// keyAfter is a terminal whose key takes a while to come: its Read moves
// the test's clock on first.
type keyAfter struct{ wait func() }

func (k keyAfter) Read(p []byte) (int, error) {
	k.wait()

	p[0] = 'A'

	return 1, nil
}

// TestConsoleServicesUncharged: what an image has the console do in Go
// is not the image's busy time (docs/planning/PHASE-140 - process
// accounting.md, decision 4): a console command (XFC$CONSOLE_CMD), and
// the wait for a key (XFC$CONSOLE_READ). An image the command runs is a
// run of its own, and that is busy time.
func TestConsoleServicesUncharged(t *testing.T) {
	m, _ := newTestMachine(t)
	e := m.Engine

	now := time.Unix(1_000_000, 0)
	pass := func(d time.Duration) { now = now.Add(d) }

	e.SetHardwareClock(true)
	e.SetBusyClock(func() time.Time { return now })

	m.Hooks.ConsoleCommand = func(string) uint32 {
		pass(time.Second) // the command's own work, in Go

		e.BeginRun() // RUN: the image it runs
		pass(7 * time.Millisecond)
		e.EndRun()

		pass(time.Second)

		return 0
	}
	m.Hooks.Input = func() io.Reader { return keyAfter{wait: func() { pass(time.Minute) }} }

	e.BeginRun()
	pass(2 * time.Millisecond)

	if got := m.ConsoleCommand("RUN X"); got != 0 {
		t.Fatalf("ConsoleCommand returned %d", got)
	}

	if got := m.ConsoleReadByte(); got != 'A' {
		t.Fatalf("ConsoleReadByte returned %q", got)
	}

	pass(time.Millisecond)
	e.EndRun()

	if got, want := e.BusyTime(), uint64(10*time.Millisecond/100); got != want {
		t.Errorf("busy time %d, want %d: the image's 3 ms and the image it ran's 7", got, want)
	}
}
