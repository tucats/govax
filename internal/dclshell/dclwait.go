package dclshell

import (
	"strings"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"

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

	c.waitUntil(func() bool { return false }, deadline, true)

	return nil
}

// CommandWait is a long command's wait (dclcmd's Context.Wait;
// docs/planning/PHASE-155 - library updates.md): until ready reports true,
// or limit has passed, the other processes running meanwhile, as for
// WAIT. It reports whether it waited at all (not where nothing else can
// run: no processes, or a command an image's XFC$CONSOLE_CMD runs), and
// whether a Ctrl/Y or Ctrl/C ended the wait. ready is called while the
// command's process waits, and must change nothing.
//
// The command stands for an image VMS runs (LIBRARIAN, LINK), which a
// Ctrl/Y interrupts where it is: DCL acts on the key at once, the command
// paused in its wait, as it does for an image (commandInterrupted). If
// CONTINUE lets the command go on, the wait goes on, the time it was
// paused not counted, as VMS 7.1's LIBRARIAN's went on (testdata/lbr155,
// case H03); otherwise interrupted is true, and the command ends.
//
// STOP/QUEUE/ENTRY of the batch job (StopJobImage) ends the wait too,
// interrupted, as $FORCEX ends an image: the command takes it
// (TakeCommandForcedExit) and ends with its status.
func (c *Interpreter) CommandWait(ready func() bool, limit time.Duration) (waited, interrupted bool) {
	if c.RTL == nil || c.consoleCommands > 0 {
		return false, false
	}

	if cli := c.subCLI; cli != nil {
		cli.commandWaiting = true
		defer func() { cli.commandWaiting = false }()
	}

	left := limit

	for {
		start := time.Now()

		if !c.waitUntil(ready, start.Add(left), false) {
			return true, false
		}

		left -= time.Since(start)

		if c.forcedExitPending() || !c.commandInterrupted() {
			return true, true
		}
	}
}

// forcedExitPending reports whether a forced exit has ended the
// waiting command of the subprocess or batch job DCL runs now
// (StopJobImage).
func (c *Interpreter) forcedExitPending() bool {
	cli := c.subCLI

	return cli != nil && cli.forced
}

// TakeCommandForcedExit is dclcmd's Context.ForcedExit: it takes the
// forced exit that ended a command's wait (CommandWait), reporting its
// status, or false if none ended it.
func (c *Interpreter) TakeCommandForcedExit() (uint32, bool) {
	if !c.forcedExitPending() {
		return 0, false
	}

	cli := c.subCLI
	cli.forced = false

	return cli.forcedStatus, true
}

// StopJobImage is the machine's Hooks.StopImage, STOP/QUEUE/ENTRY's: a
// subprocess's or batch job's command that stands for an image, waiting
// (CommandWait), is ended with status, its wait over at its next look;
// an image it runs is made to exit, as $FORCEX makes it. It reports
// false for a process that runs neither, at its DCL.
//
// A waiting command isn't sent $FORCEX's AST: the process's DCL, not the
// command, would take it, and end the process. A batch job stopped so
// writes no logout report (subcli.go).
func (c *Interpreter) StopJobImage(env *corevms.Environment, status uint32) bool {
	switch cli := c.clis[env]; {
	case cli == nil:
		return false
	case cli.commandWaiting:
		cli.forced, cli.forcedStatus, cli.jobStopped = true, status, cli.batch != nil

		return true
	case cli.imageActive:
		c.RTL.ForceExit(env, status)
		cli.jobStopped = cli.batch != nil

		return true
	}

	return false
}

// commandInterrupted acts on a Ctrl/Y or Ctrl/C that ended a long
// command's wait (CommandWait), the command paused, by the rules for an
// image DCL interrupts (dclcontroly.go): at command level 0, DCL reads
// the Ctrl/Y level, where CONTINUE lets the command go on, and EXIT,
// STOP, or a command that runs an image end it (the image's command
// running once it has ended); in a procedure, with no ON CONTROL_Y, the
// Ctrl/Y level is read for the procedure, and with one the command ends
// and the procedure takes the action once it has. It reports whether the
// command goes on. Process 1's Ctrl/C at the console's command level 0
// keeps govax's meaning: it ends the command, with no Ctrl/Y level.
func (c *Interpreter) commandInterrupted() (resume bool) {
	if c.RTL != nil {
		c.abortSharedInput(c.RTL.Terminal(), cpu.AttentionCtrlY)
	}

	topLevel := c.currentLevel() == nil && c.controlYLevelActive == nil && !c.stopping

	if cli := c.subCLI; cli != nil {
		cli.interrupted = false

		switch {
		case topLevel:
			return c.readControlYLevel(nil, true)
		case !c.dclTakesControlY():
			return false
		case c.controlYHandler() == nil && c.controlYLevel(c.currentLevel()):
			return true
		}

		c.controlYTaken = true

		return false
	}

	key := byte(0)
	if e := c.machine.Engine; e != nil {
		key = e.PendingAttention()
	}

	switch {
	case topLevel && key == cpu.AttentionCtrlY:
		c.forgetAttention()

		return c.readControlYLevel(nil, true)
	case topLevel, !c.dclTakesAttention(key):
		return false
	}

	c.forgetAttention()

	if c.controlYHandler() == nil && c.controlYLevel(c.currentLevel()) {
		return true
	}

	c.controlYTaken = true

	return false
}

// waitUntil waits until ready reports true or the host's time reaches
// deadline, the other processes running meanwhile, or until an attention
// key is typed at the process's terminal: it reports whether one was. The
// key is left for DCL to act on. timer says the wait is the WAIT
// command's own, which holds a timer queue entry of the job's while a
// subprocess or a session waits (corevms's TimerWait).
func (c *Interpreter) waitUntil(ready func() bool, deadline time.Time, timer bool) (interrupted bool) {
	done := func() bool { return !time.Now().Before(deadline) || ready() }

	// A subprocess's or a session's wait ends at a Ctrl/Y too, when the
	// terminal is attached to it (subprocessAttention).
	if cli := c.subCLI; cli != nil {
		over := func() bool { return done() || cli.interrupted || c.forcedExitPending() }

		for !over() {
			cli.handBack(cliYield{
				kind: yieldTimer, over: over, deadline: c.machineDeadline(time.Until(deadline)), timer: timer,
			})
		}

		return cli.interrupted || c.forcedExitPending()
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
