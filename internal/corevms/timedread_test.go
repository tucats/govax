package corevms

import (
	"errors"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/vmsdef"
)

// Timed reads (docs/planning/PHASE-143 - terminal line editing.md,
// subtask 4b): IO$M_TIMED with a limit of p3 seconds.

// seconds is n seconds in VMS time units.
func seconds(n uint64) uint64 { return n * vmsdef.TicksPerSecond }

// TestTimedRead_driven: on a driven terminal the limit is the time
// between characters: each key starts it again. When it runs out the
// read gets what was typed, with SS$_TIMEOUT.
func TestTimedRead_driven(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)

	now := uint64(1_000_000_000)
	env.Clock = func() uint64 { return now }

	wantR0(t, callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnReadVBlk | modTimed, iosb: iosb, p: [6]uint32{buf, 20, 5}}), ssNormal)

	if d, ok := env.nextTimer(); !ok || d != now+seconds(5) || !env.hostTimedWaiter() {
		t.Errorf("next timer %d, %v; want the read's limit, a wait for the host's time", d, ok)
	}

	now += seconds(4)
	line.Feed("ab")
	env.pollEvents()

	now += seconds(4)
	env.pollEvents()

	if env.PendingIO() != 1 {
		t.Fatal("the read timed out 4 seconds after a key")
	}

	now += seconds(2)
	env.pollEvents()

	if st, n, _ := readIOSB(a, iosb); st != uint16(ssTimeout) || n != 2 || a.readString(buf, 2) != "ab" {
		t.Errorf("IOSB %d, %d; want SS$_TIMEOUT with ab", st, n)
	}

	if _, ok := env.nextTimer(); ok || env.hostTimedWaiter() {
		t.Error("the read is still a timer after it ended")
	}

	// A key typed now goes to the type-ahead: the read is over. Its row
	// was ended as VMS ends a timed read's (testdata/get190b's Q06).
	line.Feed("c")

	if got := line.TakeOutput(); got != "ab\r\n" {
		t.Errorf("echoed %q, want ab and the row ended, c not echoed", got)
	}
}

// TestTimedRead_inTime: a line that comes before the limit completes the
// read as usual.
func TestTimedRead_inTime(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)

	now := uint64(1_000_000_000)
	env.Clock = func() uint64 { return now }

	wantR0(t, callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnReadVBlk | modTimed, iosb: iosb, p: [6]uint32{buf, 20, 5}}), ssNormal)

	now += seconds(3)
	line.Feed("ok\r")
	env.pollEvents()

	if st, n, _ := readIOSB(a, iosb); st != ssNormal || n != 2 {
		t.Errorf("IOSB %d, %d; want SS$_NORMAL, 2", st, n)
	}
}

// TestTimedRead_host: on a terminal the host edits, the limit is the
// whole read's: when it runs out the read gets what has come.
func TestTimedRead_host(t *testing.T) {
	env, term, _, a, ch := pendingFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)

	now := uint64(1_000_000_000)
	env.Clock = func() uint64 { return now }

	wantR0(t, callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnReadVBlk | modTimed, iosb: iosb, p: [6]uint32{buf, 20, 5}}), ssNormal)

	term.typeIn("ab")
	now += seconds(4)
	env.pollEvents()

	if env.PendingIO() != 1 {
		t.Fatal("the read ended before its limit")
	}

	now += seconds(1)
	env.pollEvents()

	if st, n, _ := readIOSB(a, iosb); st != uint16(ssTimeout) || n != 2 || a.readString(buf, 2) != "ab" {
		t.Errorf("IOSB %d, %d; want SS$_TIMEOUT with ab", st, n)
	}
}

// Timed line reads (docs/planning/PHASE-189 - READ time out.md):
// TerminalReadOptions.Timed, DCL's READ/TIME_OUT, the same limit for a
// process's own line read.

// timedLineReader is a process on env's driven terminal, and a function
// that makes its timed line read of SYS$COMMAND as DCL would: again
// after each wait.
func timedLineReader(t *testing.T, env *Environment, limit int) (*Environment, func() (string, bool, error)) {
	t.Helper()

	p := newProcess(t, env)
	p.terminal = env.terminal

	return p, func() (string, bool, error) {
		line, ok, err := p.ReadCommandLineWith("> ", 80, TerminalReadOptions{Timed: true, TimeLimit: limit})
		p.enterWait(errors.Is(err, ErrWait))

		return line, ok, err
	}
}

// TestTimedLineRead_driven: on a driven terminal a timed line read's
// limit is the time between keys, from its prompt: each key starts it
// again, and when it runs out the read gets what was typed, with
// ErrReadTimeout, the process's wait over, the row ended with CR LF. A
// key typed after that is type-ahead.
func TestTimedLineRead_driven(t *testing.T) {
	env, line, _, _ := drivenFixture(t)

	now := uint64(1_000_000_000)
	env.Clock = func() uint64 { return now }

	p, read := timedLineReader(t, env, 5)

	if _, _, err := read(); !errors.Is(err, ErrWait) {
		t.Fatalf("the read with nothing typed: %v, want ErrWait", err)
	}

	if d, ok := env.nextTimer(); !ok || d != now+seconds(5) || !env.hostTimedWaiter() {
		t.Errorf("next timer %d, %v; want the read's limit, a wait for the host's time", d, ok)
	}

	now += seconds(4)
	line.Feed("ab")
	env.pollEvents()

	now += seconds(4)
	env.pollEvents()
	wantState(t, p, sched.StateLEF, sched.ResourceNone)

	if _, _, err := read(); !errors.Is(err, ErrWait) {
		t.Fatalf("the read 4 seconds after a key: %v, want ErrWait", err)
	}

	now += seconds(2)
	env.pollEvents()
	wantState(t, p, sched.StateCOM, sched.ResourceNone)

	if got, ok, err := read(); !errors.Is(err, ErrReadTimeout) || !ok || got != "ab" {
		t.Errorf("the read after its limit: %q, %v, %v; want ab, ErrReadTimeout", got, ok, err)
	}

	if _, ok := env.nextTimer(); ok || env.hostTimedWaiter() {
		t.Error("the read is still a timer after it ended")
	}

	line.Feed("c")

	if got := line.TakeOutput(); got != "\r> ab\r\n" {
		t.Errorf("echoed %q, want the prompt and ab, the row ended, and no c", got)
	}
}

// TestTimedLineRead_inTime: a line typed within the limit is the read's,
// as an untimed read's is.
func TestTimedLineRead_inTime(t *testing.T) {
	env, line, _, _ := drivenFixture(t)

	now := uint64(1_000_000_000)
	env.Clock = func() uint64 { return now }

	_, read := timedLineReader(t, env, 5)

	if _, _, err := read(); !errors.Is(err, ErrWait) {
		t.Fatalf("the read with nothing typed: %v, want ErrWait", err)
	}

	now += seconds(3)
	line.Feed("ok\r")
	env.pollEvents()

	if got, ok, err := read(); err != nil || !ok || got != "ok" {
		t.Errorf("the read: %q, %v, %v; want ok", got, ok, err)
	}
}

// TestTimedLineRead_zero: a limit of 0 reads the type-ahead only: a line
// typed ahead is the read's, part of one is returned as far as it goes
// with ErrReadTimeout, and nothing is an empty line timed out, all at
// once.
func TestTimedLineRead_zero(t *testing.T) {
	for _, c := range []struct {
		name, ahead, want string
		err               error
	}{
		{"a line", "one\r", "one", nil},
		{"part of a line", "pa", "pa", ErrReadTimeout},
		{"nothing", "", "", ErrReadTimeout},
	} {
		t.Run(c.name, func(t *testing.T) {
			env, line, _, _ := drivenFixture(t)
			_, read := timedLineReader(t, env, 0)

			line.Feed(c.ahead)

			got, ok, err := read()
			if !errors.Is(err, c.err) || !ok || got != c.want {
				t.Errorf("the read: %q, %v, %v; want %q, %v", got, ok, err, c.want, c.err)
			}

			if len(env.terminal.queue) != 0 {
				t.Error("the read is still in the terminal's queue")
			}
		})
	}
}

// TestTimedLineRead_host: on a terminal the host edits, the limit is the
// whole read's: when it runs out the read gets what has come.
func TestTimedLineRead_host(t *testing.T) {
	env, term, _, _, _ := pendingFixture(t)

	now := uint64(1_000_000_000)
	env.Clock = func() uint64 { return now }

	read := func() (string, bool, error) {
		line, ok, err := env.ReadCommandLineWith("> ", 80, TerminalReadOptions{Timed: true, TimeLimit: 5})
		env.enterWait(errors.Is(err, ErrWait))

		return line, ok, err
	}

	if _, _, err := read(); !errors.Is(err, ErrWait) {
		t.Fatalf("the read with nothing typed: %v, want ErrWait", err)
	}

	term.typeIn("ab")
	now += seconds(4)
	env.pollEvents()

	if _, _, err := read(); !errors.Is(err, ErrWait) {
		t.Fatalf("the read before its limit: %v, want ErrWait", err)
	}

	now += seconds(1)
	env.pollEvents()

	if got, ok, err := read(); !errors.Is(err, ErrReadTimeout) || !ok || got != "ab" {
		t.Errorf("the read after its limit: %q, %v, %v; want ab, ErrReadTimeout", got, ok, err)
	}
}

// rmsTimedReader is timedLineReader for RMS's timed $GET (rms.Context's
// hooks, as rms/terminal.go calls them): AwaitTerminal with the time
// limit, then ExpireTerminal, and the line read if it came in time.
func rmsTimedReader(t *testing.T, env *Environment, limit int) (*Environment, func() (string, bool, error)) {
	t.Helper()

	p := newProcess(t, env)
	p.terminal = env.terminal

	return p, func() (string, bool, error) {
		err := p.AwaitTerminal(rms.TerminalRead{MaxLen: 80, Prompt: "> ", Timed: true, TimeLimit: limit})
		p.enterWait(errors.Is(err, ErrWait))

		if err != nil {
			return "", false, err
		}

		if typed, expired := p.ExpireTerminal(80); expired {
			return string(typed), true, nil
		}

		line, _ := readTerminalLine(p, 80)
		p.TerminalDone()

		return line, false, nil
	}
}

// TestTimedGet_driven: RMS's timed $GET of a driven terminal is limited
// as a timed line read is, from its prompt and between keys: when the
// limit runs out, ExpireTerminal ends it with what was typed, the row
// ended with CR LF.
func TestTimedGet_driven(t *testing.T) {
	env, line, _, _ := drivenFixture(t)

	now := uint64(1_000_000_000)
	env.Clock = func() uint64 { return now }

	p, read := rmsTimedReader(t, env, 5)

	if _, _, err := read(); !errors.Is(err, ErrWait) {
		t.Fatalf("the $GET with nothing typed: %v, want ErrWait", err)
	}

	now += seconds(4)
	line.Feed("ab")
	env.pollEvents()

	now += seconds(4)
	env.pollEvents()
	wantState(t, p, sched.StateLEF, sched.ResourceNone)

	now += seconds(2)
	env.pollEvents()
	wantState(t, p, sched.StateCOM, sched.ResourceNone)

	if got, expired, err := read(); err != nil || !expired || got != "ab" {
		t.Errorf("the $GET after its limit: %q, %v, %v; want ab, expired", got, expired, err)
	}

	if len(env.terminal.queue) != 0 {
		t.Error("the read is still in the terminal's queue")
	}

	if got := line.TakeOutput(); got != "\r> ab\r\n" {
		t.Errorf("echoed %q, want the prompt and ab, the row ended", got)
	}
}

// TestTimedGet_inTime: a line typed in time is the $GET's record.
func TestTimedGet_inTime(t *testing.T) {
	env, line, _, _ := drivenFixture(t)

	now := uint64(1_000_000_000)
	env.Clock = func() uint64 { return now }

	_, read := rmsTimedReader(t, env, 5)

	if _, _, err := read(); !errors.Is(err, ErrWait) {
		t.Fatalf("the $GET with nothing typed: %v, want ErrWait", err)
	}

	now += seconds(3)
	line.Feed("ok\r")
	env.pollEvents()

	if got, expired, err := read(); err != nil || expired || got != "ok" {
		t.Errorf("the $GET: %q, %v, %v; want ok, in time", got, expired, err)
	}
}
