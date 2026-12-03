package cpu

import "time"

// Busy time (docs/planning/PHASE-140 - process accounting.md, decisions
// 1 to 3): how long the engine has spent running instructions, in VMS
// time units (100ns). It is the meter process CPU time is read from:
// VMS charges a process for the time the CPU ran it, and the time the
// CPU ran nothing belongs to the null process.
//
// Busy time is not system time (systime.go). System time also moves while
// nothing runs: the prompt waits for a line, the scheduler idles until a
// timer is due. Busy time only moves while instructions run:
//
//   - In quantum mode (the deterministic clock), it is the instructions
//     run, counted at the clock's own rate: one millisecond for each
//     quantum of instructions (tickQuantum). The same program is charged
//     the same time on every run. The scheduler's idle jumps
//     (IdleUntil) move the system time and leave busy time alone.
//   - In hardware-clock mode, it is a stopwatch on the host's clock. The
//     stopwatch runs from the start of a run (BeginRun) to its end
//     (EndRun), and is stopped meanwhile over anything the host waits
//     for (PauseBusy): a sleep until a timer, a line from the terminal.
//     Outside a run it is stopped, so the time a command written in Go
//     takes, and the time between commands, is no process's.
//
// Runs can nest, and so can pauses, so each is counted: the stopwatch
// runs while at least one run is open and no pause is.
//
// A pause belongs to the run it began in. An image may have the console
// run a command, which is Go's work and so paused over, and that
// command may be RUN, a run of its own inside the pause. So a run
// begins unpaused, whatever pauses its caller has open: they are set
// aside (outer) and come back when the run ends, and the pauses the run
// opened itself end with it.

// busyMeter is the engine's busy-time state.
type busyMeter struct {
	// ticks is quantum mode's count: the emulated milliseconds that
	// instructions, not idle jumps, moved the clock on by.
	ticks uint64

	// runs counts the runs open (BeginRun without its EndRun), and
	// pauses the pauses open (PauseBusy without its resume) in the
	// innermost of them, or outside any.
	runs, pauses int

	// outer holds the pauses that were open when each open run began,
	// outermost run first: outer[i] is the count that comes back when
	// run i+1 ends. len(outer) is runs.
	outer []int

	// total is the time the stopwatch showed when it last stopped, and
	// since when it was last started, meaningful while it runs.
	total time.Duration
	since time.Time

	// now reads the host's clock: time.Now, unless a test has replaced
	// it (SetBusyClock).
	now func() time.Time
}

// running reports whether the stopwatch runs: in a run, and not paused.
func (b *busyMeter) running() bool {
	return b.runs > 0 && b.pauses == 0
}

// clock reads the host's clock.
func (b *busyMeter) clock() time.Time {
	if b.now != nil {
		return b.now()
	}

	return time.Now()
}

// change applies fn, which opens or closes a run or a pause, and starts
// or stops the stopwatch if that changed whether it runs.
func (b *busyMeter) change(fn func()) {
	was := b.running()

	fn()

	switch is := b.running(); {
	case is && !was:
		b.since = b.clock()
	case was && !is:
		b.total += b.clock().Sub(b.since)
	}
}

// BusyTime returns the time the engine has spent running instructions,
// in VMS time units (see this file's opening comment). It never goes
// backward.
func (e *Engine) BusyTime() uint64 {
	if !e.hardwareClock {
		return e.busy.ticks * vmsTicksPerMillisecond
	}

	total := e.busy.total
	if e.busy.running() {
		total += e.busy.clock().Sub(e.busy.since)
	}

	return uint64(total / 100) // a VMS time unit is 100ns
}

// beginBusy opens a run: in hardware-clock mode the stopwatch starts,
// unless a run was open already or a pause is. In quantum mode there is
// no stopwatch and nothing to do.
func (e *Engine) beginBusy() {
	if e.hardwareClock {
		e.busy.change(func() {
			e.busy.outer = append(e.busy.outer, e.busy.pauses)
			e.busy.runs, e.busy.pauses = e.busy.runs+1, 0
		})
	}
}

// EndRun ends the run the last BeginRun began: every BeginRun is paired
// with one, usually deferred, however the run ends. In hardware-clock
// mode the busy-time stopwatch stops when the outermost run ends.
func (e *Engine) EndRun() {
	if e.hardwareClock && e.busy.runs > 0 {
		e.busy.change(func() {
			last := len(e.busy.outer) - 1
			e.busy.runs, e.busy.pauses = e.busy.runs-1, e.busy.outer[last]
			e.busy.outer = e.busy.outer[:last]
		})
	}
}

// PauseBusy stops the busy-time stopwatch while the host waits or works
// on something that isn't the running process's instructions, and
// returns the function that starts it again:
//
//	defer e.PauseBusy()()
//
// Pauses nest: the stopwatch starts again when the last one is over. A
// pause outside a run is harmless, and so is one in quantum mode, where
// waiting runs no instructions and so costs no busy time anyway. The
// function returned does nothing the second time it is called, nor
// after the run the pause began in has ended.
func (e *Engine) PauseBusy() func() {
	if !e.hardwareClock {
		return func() {}
	}

	// level is the run the pause begins in: 0 outside any.
	level := e.busy.runs

	e.busy.change(func() { e.busy.pauses++ })

	done := false

	return func() {
		if done {
			return
		}

		done = true

		e.busy.change(func() {
			switch {
			case level == e.busy.runs:
				e.busy.pauses--
			case level < e.busy.runs:
				// A run begun since set this pause aside.
				e.busy.outer[level]--
			}
		})
	}
}

// SetBusyClock replaces the host clock the busy-time stopwatch reads,
// for tests, which move time on by hand instead of sleeping. nil puts
// time.Now back.
func (e *Engine) SetBusyClock(now func() time.Time) {
	e.busy.now = now
}

// SetHardwareClock chooses the engine's clock: the host's (true) or the
// deterministic count of instructions (false), as the vax.hardware.clock
// setting does when the engine is made. It is for tests of one mode or
// the other, before the engine runs anything.
func (e *Engine) SetHardwareClock(on bool) {
	e.hardwareClock = on
}
