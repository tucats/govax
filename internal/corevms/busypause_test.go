package corevms

import (
	"io"
	"testing"
	"time"

	"github.com/tucats/govax/internal/cpu"
)

// The host's waits charge no process
// (docs/planning/PHASE-140 - process accounting.md, subtask 3). These
// tests give the System a busy-time meter that works as the engine's
// stopwatch does, on a clock the test moves: time that passes while the
// meter is paused isn't busy time.

// pausableFixture is a fixture with such a meter: pass moves the clock
// on, and the busy time with it unless the meter is paused.
func pausableFixture() (env *Environment, pass func(hundredths uint64)) {
	env, _ = fixture()

	now, busy, pauses := env.BootTime, uint64(0), 0

	env.Clock = func() uint64 { return now }
	env.SetBusyTime(func() uint64 { return busy }, func() func() {
		pauses++

		return func() { pauses-- }
	})

	pass = func(h uint64) {
		now += h * cpuQuotaUnit

		if pauses == 0 {
			busy += h * cpuQuotaUnit
		}
	}

	return env, pass
}

// slowInput is a terminal whose line takes a while to come: each Read
// lets wait hundredths pass first.
type slowInput struct {
	pass func(uint64)
	wait uint64
	text string
}

func (s *slowInput) Read(p []byte) (int, error) {
	s.pass(s.wait)

	if s.text == "" {
		return 0, io.EOF
	}

	n := copy(p, s.text)
	s.text = s.text[n:]

	return n, nil
}

// Ready makes slowInput a TerminalSource: asking takes a while too.
func (s *slowInput) Ready() bool {
	s.pass(s.wait)

	return true
}

// TestTerminalReadUncharged: a read of the terminal that blocks in the
// host until the line comes charges the reading process nothing, and
// what it runs afterward is charged as ever.
func TestTerminalReadUncharged(t *testing.T) {
	env, pass := pausableFixture()
	env.setConsoleIn(&slowInput{pass: pass, wait: 500, text: "HELLO\n"})

	pass(2) // the program runs up to its read

	line, err := env.consoleReader().ReadString('\n')
	if err != nil || line != "HELLO\n" {
		t.Fatalf("read %q, %v", line, err)
	}

	pass(3)

	if got := env.CPUTime(env); got != 5*cpuQuotaUnit {
		t.Errorf("CPU time %d, want %d: the wait for the line is nobody's", got, 5*cpuQuotaUnit)
	}

	if got := env.NullTime(); got != 500*cpuQuotaUnit {
		t.Errorf("null time %d, want the wait's %d", got, 500*cpuQuotaUnit)
	}
}

// TestIdleWaitsUncharged: the console's idle wait (HostIdle) and the
// scheduler's wait for the terminal (waitForTerminalInput) charge the
// current process nothing.
func TestIdleWaitsUncharged(t *testing.T) {
	env, pass := pausableFixture()

	pass(1)
	env.HostIdle(nil, func() { pass(200) })

	src := &slowInput{pass: pass, wait: 300}
	env.setConsoleIn(src)
	env.pushRead(env.terminal, &terminalRead{env: env})

	if !env.waitForTerminalInput(time.Millisecond) {
		t.Fatal("waitForTerminalInput didn't wait")
	}

	env.removeRead(env.terminal, 0)

	pass(1)

	if got := env.CPUTime(env); got != 2*cpuQuotaUnit {
		t.Errorf("CPU time %d, want %d", got, 2*cpuQuotaUnit)
	}
}

// TestSchedulerIdleUncharged: with the host's clock, a lone process
// that waits for a timer is charged none of the time the scheduler
// sleeps until it (idle, cpu.Engine.IdleUntil). The clock here is the
// host's own, so the test asks only that the 40 ms sleep is not there.
func TestSchedulerIdleUncharged(t *testing.T) {
	env, _ := fixture()

	e := cpu.NewEngine(env.cpu, env.mem)
	e.SetHardwareClock(true)
	env.Clock = e.SystemTime
	env.BootTime = e.SystemTime()
	env.InstallScheduler(e)

	e.BeginRun()
	defer e.EndRun()

	env.waitDeadline = e.SystemTime() + 40*ms
	start := time.Now()

	env.idle(e)

	env.waitDeadline = 0

	if slept := time.Since(start); slept < 30*time.Millisecond {
		t.Fatalf("idle returned after %v, want the 40 ms sleep", slept)
	}

	if got := env.CPUTime(env); got >= 20*ms {
		t.Errorf("CPU time %d ms after a 40 ms idle sleep, want next to none", got/ms)
	}
}
