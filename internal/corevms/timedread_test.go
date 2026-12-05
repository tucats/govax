package corevms

import (
	"testing"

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

	// A key typed now goes to the type-ahead: the read is over.
	line.Feed("c")

	if got := line.TakeOutput(); got != "ab" {
		t.Errorf("echoed %q, want ab alone", got)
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
