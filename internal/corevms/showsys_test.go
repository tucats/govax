package corevms

import (
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/vmsdef"
)

// sampleShowSystem is real SHOW SYSTEM output, from the author's VMS 7.1
// system (trailing blanks removed).
const sampleShowSystem = `OpenVMS V7.1  on node SIMVAX   7-OCT-2026 11:37:42.07  Uptime  0 00:00:31
  Pid    Process Name    State  Pri      I/O       CPU       Page flts  Pages
00000101 SWAPPER         HIB     16        0   0 00:00:00.01         0      0
0000010D SECURITY_SERVER HIB     10       27   0 00:00:00.03       952   1028
0000010E DNS$ADVER       LEF      4     1028   0 00:00:00.11      4917   1416
00000114 SYSTEM          CUR      7       95   0 00:00:00.01       649    469`

// TestSystemLayout: SHOW SYSTEM's lines, laid out from the sample's
// values, are the sample's lines.
func TestSystemLayout(t *testing.T) {
	want := strings.Split(sampleShowSystem, "\n")

	now := vmsdef.Time(time.Date(2026, time.October, 7, 11, 37, 42, 70_000_000, time.Local))
	boot := now - 31*10_000_000

	got := []string{
		systemTitle("OpenVMS V7.1", "SIMVAX", now, boot),
		systemHeadings,
		systemLine(0x101, "SWAPPER", "HIB", 16, 0, 1*100_000, 0, 0),
		systemLine(0x10D, "SECURITY_SERVER", "HIB", 10, 27, 3*100_000, 952, 1028),
		systemLine(0x10E, "DNS$ADVER", "LEF", 4, 1028, 11*100_000, 4917, 1416),
		systemLine(0x114, "SYSTEM", "CUR", 7, 95, 1*100_000, 649, 469),
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d:\n got %q\nwant %q", i, got[i], want[i])
		}
	}

	// A process that has used no CPU time shows a zero delta time, not a
	// date.
	zero := strings.Replace(want[2], "00:00:00.01", "00:00:00.00", 1)
	if got := systemLine(0x101, "SWAPPER", "HIB", 16, 0, 0, 0, 0); got != zero {
		t.Errorf("no CPU time:\n got %q\nwant %q", got, zero)
	}
}

// TestSystemReport: govax's SHOW SYSTEM lists its processes with their
// scheduling states, leaving out a deleted one.
func TestSystemReport(t *testing.T) {
	env, _ := fixture()
	withScheduler(env)

	env.Process.Name = "SYSTEM"
	two := newProcess(t, env)
	two.Process.Name = "TWO"
	three := newProcess(t, env)
	three.Process.Name = "THREE"

	_ = callWaiting(two, serviceSysHiber)
	env.DeleteProcess(three)

	lines := env.SystemReport("GOVAX 1.0-1", "myhost")
	if len(lines) != 4 {
		t.Fatalf("%d lines, want 4:\n%s", len(lines), strings.Join(lines, "\n"))
	}

	if !strings.HasPrefix(lines[0], "GOVAX 1.0-1  on node myhost  ") || lines[1] != systemHeadings {
		t.Errorf("title and headings:\n%s\n%s", lines[0], lines[1])
	}

	if !strings.HasPrefix(lines[2], "00000301 SYSTEM          COM      4") ||
		!strings.HasPrefix(lines[3], "00000302 TWO             HIB      4") {
		t.Errorf("process lines:\n%s\n%s", lines[2], lines[3])
	}
}

// meteredFixture is a fixture whose system time and busy time the test
// moves by hand: run moves both (instructions ran), and idle the system
// time alone (nothing ran).
func meteredFixture() (env *Environment, run, idle func(hundredths uint64)) {
	env, _ = fixture()

	now, busy := env.BootTime, uint64(0)
	env.Clock = func() uint64 { return now }
	env.SetBusyTime(func() uint64 { return busy }, nil)

	run = func(h uint64) { now, busy = now+h*cpuQuotaUnit, busy+h*cpuQuotaUnit }
	idle = func(h uint64) { now += h * cpuQuotaUnit }

	return env, run, idle
}

// TestCPUTime: a process is charged the busy time that passes while the
// CPU holds it, and none of the time nothing runs, with the scheduler or
// without; $GETJPI's JPI$_CPUTIM is in 10ms units.
func TestCPUTime(t *testing.T) {
	for _, scheduler := range []bool{false, true} {
		env, run, idle := meteredFixture()
		if scheduler {
			withScheduler(env)
		}

		idle(300) // the prompt waits
		run(25)
		idle(1000)

		if got := env.CPUTime(env); got != 25*cpuQuotaUnit {
			t.Errorf("scheduler %v: CPU time %d, want %d", scheduler, got, 25*cpuQuotaUnit)
		}

		if v := jpiItemsByName["JPI$_CPUTIM"](env); v != itemLong(25) {
			t.Errorf("scheduler %v: JPI$_CPUTIM %+v, want 25", scheduler, v)
		}

		// CPU time never exceeds the time since the process logged in.
		if cpu, elapsed := env.CPUTime(env), env.Clock()-env.Process.LoginTime; cpu > elapsed {
			t.Errorf("scheduler %v: CPU time %d exceeds elapsed time %d", scheduler, cpu, elapsed)
		}
	}
}

// TestNullTime: the time charged to no process is the null process's,
// and the two together are the uptime; a deleted process's time stays
// charged; busy time with no process current is the null process's too.
func TestNullTime(t *testing.T) {
	env, run, idle := meteredFixture()
	sys := env.System

	check := func(when string, charged, null uint64) {
		t.Helper()

		if got := sys.ChargedTime(); got != charged*cpuQuotaUnit {
			t.Errorf("%s: charged %d, want %d", when, got, charged*cpuQuotaUnit)
		}

		if got := sys.NullTime(); got != null*cpuQuotaUnit {
			t.Errorf("%s: null time %d, want %d", when, got, null*cpuQuotaUnit)
		}

		if up := sys.Clock() - sys.BootTime; sys.ChargedTime()+sys.NullTime() != up {
			t.Errorf("%s: charged %d and null %d don't add up to the uptime %d",
				when, sys.ChargedTime(), sys.NullTime(), up)
		}
	}

	check("at boot", 0, 0)

	run(10)
	idle(40)
	check("process 1 ran", 10, 40)

	// A second process runs, and is deleted: its time stays charged.
	two := newProcess(t, env)

	sys.SetCurrent(two)
	run(7)

	if got := sys.CPUTime(two); got != 7*cpuQuotaUnit {
		t.Errorf("process 2's CPU time %d, want %d", got, 7*cpuQuotaUnit)
	}

	if got := sys.CPUTime(env); got != 10*cpuQuotaUnit {
		t.Errorf("process 1's CPU time %d after process 2 ran, want %d", got, 10*cpuQuotaUnit)
	}

	sys.DeleteProcess(two)
	sys.SetCurrent(env)
	idle(3)
	check("process 2 deleted", 17, 43)

	// With no process holding the CPU, what runs is charged to none.
	sys.SetCurrent(nil)
	run(5)
	sys.SetCurrent(env)
	run(1)
	check("ran with no process", 18, 48)

	if n := sys.NullProcess(); n.Name != "NULL" || n.PID != 0 || n.Priority != 0 || n.CPUTime != 48*cpuQuotaUnit {
		t.Errorf("null process %+v, want NULL, PID 0, priority 0, %d", n, 48*cpuQuotaUnit)
	}

	// The null process isn't in the table: nothing lists or finds it.
	if _, found := sys.FindProcess(0); found {
		t.Error("FindProcess(0) found a process, want none")
	}

	for _, p := range sys.Processes() {
		if p.Process.PID&pidIndexMask == 0 {
			t.Errorf("process %08X has the null process's index", p.Process.PID)
		}
	}
}

// TestLoginRestartsAccounting: a process's CPU time starts over at its
// login, and what it was charged before becomes the null process's: the
// boot's instructions run in process 1's context before anyone logs in.
func TestLoginRestartsAccounting(t *testing.T) {
	env, run, idle := meteredFixture()
	sys := env.System

	run(45) // the boot
	idle(5)

	sys.restartAccounting(env)

	if got := sys.CPUTime(env); got != 0 {
		t.Errorf("CPU time %d after the login, want 0", got)
	}

	if got := sys.NullTime(); got != 50*cpuQuotaUnit {
		t.Errorf("null time %d, want the boot's %d", got, 50*cpuQuotaUnit)
	}

	run(3)

	if got := sys.CPUTime(env); got != 3*cpuQuotaUnit {
		t.Errorf("CPU time %d, want %d", got, 3*cpuQuotaUnit)
	}

	if up := sys.Clock() - sys.BootTime; sys.ChargedTime()+sys.NullTime() != up {
		t.Errorf("charged %d and null %d don't add up to the uptime %d", sys.ChargedTime(), sys.NullTime(), up)
	}
}

// TestQuotaAndLimitUseCPUTime: the CPU time a subprocess gives back when
// it is deleted, and a batch job's CPU limit, go by the time the process
// ran, not by the time that passed while it waited
// (docs/planning/PHASE-140 - process accounting.md, subtask 4).
func TestQuotaAndLimitUseCPUTime(t *testing.T) {
	parent, run, idle := meteredFixture()
	withScheduler(parent)

	sys := parent.System

	// The child took 400 (10ms units) of its owner's CPU limit, ran for
	// 100, and waited a long while.
	child := newProcess(t, parent)
	child.Process.Owner = parent.Process.PID
	parent.Process.CPULimit = 600
	child.Process.cpuDeducted = 400

	sys.SetCurrent(child)
	run(100)
	idle(50_000)

	// A batch job with a limit of 150: the wait didn't use it up.
	child.batch = &batchRun{}
	child.Process.CPULimit = 150

	sys.accountTime()
	sys.checkCPULimit()

	if child.batch.forced != 0 || child.deletePending {
		t.Fatalf("the job was ended at %d of its 150: forced %#x", child.cpuTime/cpuQuotaUnit, child.batch.forced)
	}

	run(49)
	sys.accountTime()
	sys.checkCPULimit()

	if child.batch.forced != 0 {
		t.Fatalf("the job was ended at 149 of its 150")
	}

	run(1)
	sys.accountTime()
	sys.checkCPULimit()

	if child.batch.forced != ssExcpuTim {
		t.Fatalf("the job wasn't ended at its limit: forced %#x, CPU time %d", child.batch.forced, child.cpuTime/cpuQuotaUnit)
	}

	// Deleted, it gives back the 250 it didn't use.
	sys.DeleteProcess(child)

	if got := parent.Process.CPULimit; got != 600+250 {
		t.Errorf("the owner's CPU limit is %d, want %d", got, 600+250)
	}

	if got := sys.ChargedTime(); got != 150*cpuQuotaUnit {
		t.Errorf("charged %d, want the child's %d", got, 150*cpuQuotaUnit)
	}
}
