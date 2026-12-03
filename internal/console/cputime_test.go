package console_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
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

// End to end (subtask 7): with the host's clock, CPU time is the time a
// process really ran.

// hardwareClockConsole is a console on the host's clock whose process 1
// runs code, with a run open, as GO opens one, so the busy-time
// stopwatch runs while the test steps.
func hardwareClockConsole(t *testing.T, code []byte) *console.Console {
	t.Helper()

	setSetting(t, "vax.hardware.clock", "true")

	c, _ := scheduledConsole(t, longQuantum, code)

	c.Engine.BeginRun()
	t.Cleanup(c.Engine.EndRun)

	return c
}

// stepFor steps c, batch instructions between looks at the clock, for
// about d of the host's time, and returns how long it took.
func stepFor(t *testing.T, c *console.Console, d time.Duration, batch int) time.Duration {
	t.Helper()

	begin := time.Now()

	for time.Since(begin) < d {
		step(t, c, batch)
	}

	return time.Since(begin)
}

// vmsTime is d in VMS time units (100ns).
func vmsTime(d time.Duration) uint64 { return uint64(d / 100) }

// TestCPUTime_timerWait: a process that waits 300 ms for a timer, alone,
// is charged next to nothing: the scheduler sleeps in the host
// meanwhile, and that time is the null process's.
func TestCPUTime_timerWait(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c := hardwareClockConsole(t, timerProgram(t, 300))
	one := c.RTL
	sys := one.System

	cpu0, null0 := sys.CPUTime(one), sys.NullTime()
	begin := time.Now()

	runUntilDone(t, c, 100_000, one)

	wall := time.Since(begin)
	cpu, null := sys.CPUTime(one)-cpu0, sys.NullTime()-null0

	if wall < 300*time.Millisecond {
		t.Fatalf("the wait took %v, want 300 ms", wall)
	}

	if cpu > vmsTime(50*time.Millisecond) {
		t.Errorf("CPU time %d ms over a %v wait, want next to none", cpu/msVMS, wall)
	}

	if null < vmsTime(250*time.Millisecond) {
		t.Errorf("null time %d ms over a %v wait, want nearly all of it", null/msVMS, wall)
	}
}

// TestCPUTime_compute: a process that computes without a pause is
// charged nearly all the time that passes, and never more.
func TestCPUTime_compute(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c := hardwareClockConsole(t, counter())
	one := c.RTL
	sys := one.System

	cpu0 := sys.CPUTime(one)
	wall := stepFor(t, c, 200*time.Millisecond, 1000)
	cpu := sys.CPUTime(one) - cpu0

	if cpu > vmsTime(wall)+msVMS || cpu < vmsTime(wall)*8/10 {
		t.Errorf("CPU time %d ms of %v computing, want nearly all of it and no more", cpu/msVMS, wall)
	}
}

// TestCPUTime_loneHibernate: a process that hibernates with no timer
// and nothing to wake it is charged next to nothing, as on VMS. The
// scheduler has no time to sleep until, so it naps in the host between
// its tries of the wait (corevms's idleNap); without the nap the tries
// were all of the process's time.
func TestCPUTime_loneHibernate(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	code, _ := assembleAt(t, "sleep:	calls	#0, @#sys$hiber\n	brb	sleep\n")

	c := hardwareClockConsole(t, code)
	one := c.RTL
	sys := one.System

	step(t, c, 100) // into the $HIBER

	cpu0 := sys.CPUTime(one)
	wall := stepFor(t, c, 200*time.Millisecond, 5)
	cpu := sys.CPUTime(one) - cpu0

	t.Logf("a lone $HIBER: CPU time %d ms of %v", cpu/msVMS, wall)

	if cpu > vmsTime(wall)/10 {
		t.Errorf("CPU time %d ms of %v hibernating, want a small part", cpu/msVMS, wall)
	}
}

// TestCPUTime_subprocessHostProgram: a subprocess whose DCL runs a host
// program (SPAWN/HOST) is charged none of the program's time: its DCL is
// Go, and what the host does for it is no VAX process's CPU time.
func TestCPUTime_subprocessHostProgram(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	if runtime.GOOS == "windows" {
		t.Skip("needs the host's sleep command")
	}

	c := hardwareClockConsole(t, brbSelf)
	sys := c.RTL.System

	commands := writeCommands(t, "$ SPAWN/HOST sleep 0.4", "$ LOGOUT")
	begin := time.Now()

	cli := loginout(t, c, commands)

	wall := time.Since(begin)
	if wall < 400*time.Millisecond {
		t.Fatalf("the job took %v, want the host program's 400 ms", wall)
	}

	// Process 1 computes meanwhile (brbSelf), so the job's time is a
	// small part of the whole, and the host program's none of it.
	if cpu := sys.CPUTime(cli); cpu > vmsTime(100*time.Millisecond) {
		t.Errorf("the job was charged %d ms of %v, want next to none", cpu/msVMS, wall)
	}
}

// TestCPUTime_everyReport: every report of a process's CPU time gives
// the same figure, the instructions it ran at the quantum clock's rate:
// $GETJPI's JPI$_CPUTIM (F$GETJPI), SHOW SYSTEM, and
// LOGOUT/FULL. Here 5,000 instructions, five seconds.
func TestCPUTime_everyReport(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	setSetting(t, "vax.hardware.clock", "false")

	c, out := scheduledConsole(t, longQuantum, counter())
	one := c.RTL
	sys := one.System
	d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))

	before := sys.CPUTime(one)

	step(t, c, 5000)

	cpu := sys.CPUTime(one)
	if cpu-before != 5000*msVMS {
		t.Fatalf("5,000 instructions were charged %d ms, want 5,000", (cpu-before)/msVMS)
	}

	// The figure as a delta time, to the hundredth.
	h := cpu / (10 * msVMS)
	delta := fmt.Sprintf("0 00:00:%02d.%02d", h/100, h%100)

	out.Reset()

	for _, command := range []string{`WRITE SYS$OUTPUT "CPUTIM=", F$GETJPI("","CPUTIM")`, "SHOW SYSTEM"} {
		if err := d.Dispatch(command); err != nil {
			t.Fatalf("%s: %v", command, err)
		}
	}

	text := out.String() + strings.Join(one.LogoutReport(true, true), "\n")

	for _, want := range []string{
		fmt.Sprintf("CPUTIM=%d\n", h),
		"   " + delta + " ", // SHOW SYSTEM's CPU column
		"Charged CPU time:           " + delta,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}

	if up := sys.Clock() - sys.BootTime; sys.ChargedTime()+sys.NullTime() != up {
		t.Errorf("charged %d and null %d don't add up to the uptime %d", sys.ChargedTime(), sys.NullTime(), up)
	}
}
