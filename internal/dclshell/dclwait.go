package dclshell

import (
	"strings"
	"time"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// WAIT (docs/planning/PHASE-50 - DCL command procedures.md): DCL's own command
// that waits a while, as the DCL Dictionary describes it.
//
//	WAIT delta-time
//
// The delta time is [dddd-][hh:mm:ss.cc], as F$CVTIME reads one
// (parseDeltaTime). The wait is real time, the host's, whatever the
// machine's clock; on the deterministic clock (no vax.hardware.clock),
// which counts instructions and so would stand nearly still while the
// host waits, WAIT then moves the system time on by the wait's length
// (advanceClock), so that F$TIME after WAIT 1 is a second later, as it
// is on VMS. The other processes run meanwhile (dcllend.go):
// process 1's WAIT lends them the CPU, waiting in the scheduler, and a
// subprocess's WAIT waits there, its shim's XFC run again when the time
// is up. A Ctrl/Y or Ctrl/C typed during WAIT ends it at once, in the
// process the terminal is attached to, as one typed during any of DCL's
// own commands is acted on when the command is done (dclcontroly.go); in
// another process, WAIT waits its whole time.

// waitPoll is how often WAIT looks for an attention key.
const waitPoll = 20 * time.Millisecond

// waitCommand is WAIT delta-time. A time that can't be read is
// CLI$_IVDTIME, its segment the time as VMS 7.3 showed it for WAIT
// NOTATIME: "0  NOTATIME", as though the time were made a delta of 0
// days (testdata/dcl50's round 6, where VMS ended the segment with a NUL
// byte, left out here as its buffer's garbage; the author saw "\0  BOB\"
// for WAIT BOB on VMS too, a known quirk of WAIT's message). WAIT
// leaves $STATUS alone, interrupted and resumed or run to its end
// (rounds 5 and 6).
func (c *Interpreter) waitCommand(r *dcl.Result) error {
	text := strings.TrimSpace(r.String("DELTA"))

	ticks, ok := parseDeltaTime(strings.ToUpper(text))
	if !ok {
		return vmserrors.NewSegment(vmserrors.CLI_IVDTIME, "0  "+text)
	}

	c.keepStatus()

	start := time.Now()
	deadline := start.Add(time.Duration(ticks) * (time.Second / time.Duration(vmsdef.TicksPerSecond)))

	if e := c.machine.Engine; e != nil && !e.HardwareClock() {
		defer c.advanceClock(e.SystemTime(), uint64(ticks), start)
	}

	c.waitUntil(func() bool { return false }, deadline)

	return nil
}

// CommandWait is a long command's wait (dclcmd's Context.Wait;
// docs/planning/PHASE-155 - library updates.md): until ready reports true,
// or limit has passed, or an attention key is typed, the other processes
// running meanwhile, as for WAIT. It reports whether it waited at all
// (not where nothing else can run: no processes, or a command an image's
// XFC$CONSOLE_CMD runs), and whether a Ctrl/Y or Ctrl/C ended the wait,
// which DCL acts on when the command is done. ready is called while the
// command's process waits, and must change nothing.
func (c *Interpreter) CommandWait(ready func() bool, limit time.Duration) (waited, interrupted bool) {
	if c.RTL == nil || c.consoleCommands > 0 {
		return false, false
	}

	return true, c.waitUntil(ready, time.Now().Add(limit))
}

// waitUntil waits until ready reports true or the host's time reaches
// deadline, the other processes running meanwhile, or until an attention
// key is typed at the process's terminal: it reports whether one was. The
// key is left for DCL to act on.
func (c *Interpreter) waitUntil(ready func() bool, deadline time.Time) (interrupted bool) {
	done := func() bool { return !time.Now().Before(deadline) || ready() }

	// A subprocess's or a session's wait ends at a Ctrl/Y too, when the
	// terminal is attached to it (subprocessAttention).
	if cli := c.subCLI; cli != nil {
		over := func() bool { return done() || cli.interrupted }

		for !over() {
			cli.handBack(cliYield{kind: yieldTimer, over: over, deadline: c.machineDeadline(time.Until(deadline))})
		}

		return cli.interrupted
	}

	attention := func() bool { return c.machine.Engine != nil && isAttentionKey(c.machine.Engine.PendingAttention()) }

	for {
		c.pollHostJobs()

		// The System looks at its terminals: a Ctrl/T typed at a driven
		// console shows its status line while process 1 waits, and an
		// interrupt key is echoed now, not at the next prompt.
		if c.RTL != nil {
			c.RTL.System.PollEvents()
		}

		switch {
		case attention():
			return true
		case done():
			return false
		}

		left := time.Until(deadline)

		// The others run while process 1 waits; when none can, the
		// host waits a while, the quantum clock moving on with it as far
		// as the next timer (an /AFTER time among them), and the job
		// controller looks at the time (HostIdle).
		if ran, _ := c.lendCPU(func() bool { return done() || attention() }, c.machineDeadline(left)); !ran {
			pause := func() { time.Sleep(min(time.Until(deadline), waitPoll)) }

			if c.machine.Engine == nil {
				pause()
			} else {
				c.RTL.HostIdle(c.machine.Engine, pause)
			}
		}
	}
}

// advanceClock moves the deterministic clock on after a WAIT that began
// at system time from and asked for ticks (VMS's 100ns units), host time
// start: to from+ticks when the wait ran its whole time, or by the host
// time it took when a Ctrl/Y ended it sooner. Time the other processes'
// instructions or the scheduler's idling (HostIdle, as far as the next
// timer) already counted isn't counted again: the clock only moves
// forward, to that time at most. A run stays deterministic, the time
// reached depending only on the wait's length. With the host's clock
// there is nothing to do.
func (c *Interpreter) advanceClock(from, ticks uint64, start time.Time) {
	e := c.machine.Engine
	if e == nil || e.HardwareClock() {
		return
	}

	elapsed := uint64(time.Since(start) / (time.Second / time.Duration(vmsdef.TicksPerSecond)))

	e.IdleUntil(from+min(ticks, elapsed), 0)
}
