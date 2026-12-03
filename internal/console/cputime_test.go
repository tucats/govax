package console_test

import (
	"testing"
	"time"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/testproc"
)

// CPU time among several processes
// (docs/planning/PHASE-140 - process accounting.md, subtask 4).

// msVMS is a millisecond in VMS time units (100ns).
const msVMS = 10_000

// cpuTimes runs three processes for n instructions and returns what each
// was charged for them and the busy time that passed. Processes one and
// two count without end, at the same priority; three, a counter too, is
// suspended, so it never runs. The scheduling quantum is 100
// instructions.
func cpuTimes(t *testing.T, n int, prepare func(c *console.Console)) (one, two, three, busy uint64) {
	t.Helper()

	c, _ := scheduledConsole(t, "100", counter())

	p1 := c.RTL
	p2 := handBuiltProcess(t, c, counter())
	p3 := handBuiltProcess(t, c, counter())
	sys := p1.System

	if st := p1.SuspendProcess(p3); st&1 == 0 {
		t.Fatalf("suspending process 3: %#x", st)
	}

	if prepare != nil {
		prepare(c)
	}

	c.Engine.BeginRun()
	defer c.Engine.EndRun()

	before := map[*corevms.Environment]uint64{}
	for _, env := range []*corevms.Environment{p1, p2, p3} {
		before[env] = sys.CPUTime(env)
	}

	busy0, charged0 := c.Engine.BusyTime(), sys.ChargedTime()

	step(t, c, n)

	one = sys.CPUTime(p1) - before[p1]
	two = sys.CPUTime(p2) - before[p2]
	three = sys.CPUTime(p3) - before[p3]
	busy = c.Engine.BusyTime() - busy0

	// Everything that ran was charged to some process, and once.
	if charged := sys.ChargedTime() - charged0; charged != busy || one+two+three != busy {
		t.Errorf("busy time %d, charged %d, the processes' %d+%d+%d", busy, charged, one, two, three)
	}

	if countOf(t, c, p3) != 0 {
		t.Error("the suspended process ran")
	}

	return one, two, three, busy
}

// checkShares checks that two processes shared busy evenly, to within
// slack, and that the third got none.
func checkShares(t *testing.T, one, two, three, busy, slack uint64) {
	t.Helper()

	if three != 0 {
		t.Errorf("the suspended process was charged %d", three)
	}

	diff := max(one, two) - min(one, two)
	if one == 0 || two == 0 || diff > slack {
		t.Errorf("the two running processes were charged %d and %d of %d, want halves within %d", one, two, busy, slack)
	}
}

// TestCPUTime_sharedQuantumClock: on the quantum clock, two processes
// that compute share the CPU time evenly, a process that doesn't run
// gets none, and the time is the instructions run at the clock's rate:
// a millisecond for each clock quantum of instructions. (That quantum
// is 1 once STARTUP.COM has run, its SET QUANTUM 1, whatever
// vax.quantum says: a millisecond an instruction.)
func TestCPUTime_sharedQuantumClock(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	setSetting(t, "vax.hardware.clock", "false")

	const n = 40_000

	var perTick uint64

	one, two, three, busy := cpuTimes(t, n, func(c *console.Console) {
		_, initial := c.Engine.Quantum()
		perTick = uint64(initial)
	})

	if perTick != 1 {
		t.Errorf("the clock's quantum is %d instructions, want STARTUP.COM's 1", perTick)
	}

	if want := n / perTick * msVMS; busy != want {
		t.Errorf("busy time %d for %d instructions, want %d", busy, n, want)
	}

	// A turn is a scheduling quantum of 100 instructions; the processes
	// may be a turn apart, and each charge is to the millisecond.
	checkShares(t, one, two, three, busy, (2*100/perTick+2)*msVMS)
}

// TestCPUTime_sharedHardwareClock: the same with the host's clock, here
// a clock that moves a microsecond an instruction, so the figures are
// exact: each process is charged the host's time that passed while it
// ran.
func TestCPUTime_sharedHardwareClock(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	setSetting(t, "vax.hardware.clock", "true")

	const n = 40_000

	one, two, three, busy := cpuTimes(t, n, func(c *console.Console) {
		base := time.Unix(1_000_000, 0)
		c.Engine.SetBusyClock(func() time.Time {
			return base.Add(time.Duration(c.Engine.InstructionCount()) * time.Microsecond)
		})
	})

	if want := uint64(n * 10); busy != want { // a microsecond is 10 VMS units
		t.Errorf("busy time %d for %d instructions, want %d", busy, n, want)
	}

	// A turn is 100 instructions, 100 microseconds.
	checkShares(t, one, two, three, busy, 2*100*10)
}
