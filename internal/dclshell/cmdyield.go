package dclshell

import (
	"strconv"
	"strings"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
)

// Giving the machine up inside a long DCL command (docs/planning/PHASE-146 -
// commands in Go.md, Decisions 1 and 2).
//
// A DCL command is Go: while it runs, the engine is stopped in its
// process's shim (a session's), or between machine runs (process 1's), and
// no other process runs. Between commands DCL gives the CPU up
// (commandBoundary, dcllend.go), so a procedure of short commands shares
// the machine well; a long command (COPY of a thousand files, a compile)
// would hold it for its whole time. So such a command gives the CPU up in
// its middle too, at a yield point: between two whole RMS operations,
// where nothing it holds can go stale while another process runs. The
// command calls its Context's Yield there (dclcmd), which is CommandYield.
//
// A yield point does nothing, at no cost, unless all of these hold:
//
//   - another process is computable, once the System has looked at what
//     has happened (PollEvents: a line typed, a wait over);
//   - the command runs at its DCL's own level: a session's command on its
//     interpreter goroutine, or process 1's where it may lend the CPU
//     (canLend), not inside a machine run (an image's XFC$CONSOLE_CMD);
//   - with the hardware clock, the command has held the machine for its
//     slice, vax.command.slice milliseconds of the host's time, since it
//     started or last gave the CPU up; with the instruction-count clock,
//     it has reached yieldEvery yield points since then, so that a run is
//     the same every time.
//
// Then a session's DCL hands the CPU back to its shim as after a command
// (yieldCommand: the process stays computable, and goes on when the
// scheduler next chooses it), and process 1's lends it (lendCPU). A Ctrl/Y
// or Ctrl/C typed meanwhile is noted, and acted on when the command is
// done, as for any DCL command.
//
// A session's process deleted during the yield unwinds the command
// (handBack's errCLIAborted), through its defers; the process's rundown
// closes what RMS files it left open.

// CommandSliceSetting is the configuration key of the time slice: the
// longest, in milliseconds of the host's time, that a DCL command holds the
// machine before it gives it up at its next yield point.
const CommandSliceSetting = "vax.command.slice"

// DefaultCommandSlice is CommandSliceSetting's default, in milliseconds;
// MinCommandSlice and MaxCommandSlice are its bounds.
const (
	DefaultCommandSlice = 20
	MinCommandSlice     = 1
	MaxCommandSlice     = 1000
)

// yieldEvery is how many yield points a command passes, with the
// instruction-count clock, between two times it gives the CPU up.
const yieldEvery = 64

// ParseCommandSlice reads CommandSliceSetting's value: a number of
// milliseconds from MinCommandSlice to MaxCommandSlice. ok is false for
// any other text.
func ParseCommandSlice(value string) (ms int, ok bool) {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n < MinCommandSlice || n > MaxCommandSlice {
		return 0, false
	}

	return n, true
}

// commandSlice is the time slice: CommandSliceSetting's, or its default
// when it isn't set or isn't valid.
func commandSlice() time.Duration {
	ms := DefaultCommandSlice

	if settings.Exists(CommandSliceSetting) {
		if n, ok := ParseCommandSlice(settings.Get(CommandSliceSetting)); ok {
			ms = n
		}
	}

	return time.Duration(ms) * time.Millisecond
}

// commandStarted notes that a command starts in the DCL running now: its
// slice is measured from here.
func (c *Interpreter) commandStarted() {
	c.sliceStart = time.Time{}
	c.yieldPoints = 0
}

// CommandYield is a yield point of a long DCL command (dclcmd's
// Context.Yield; see above). It reports whether the CPU was given up, after
// which what the command read of a volume may have changed.
func (c *Interpreter) CommandYield() bool {
	if c.RTL == nil || c.machine.Engine == nil || c.consoleCommands > 0 || !c.Running() {
		return false
	}

	s := c.RTL.Scheduler()
	if s == nil {
		return false
	}

	sh := c.Shell

	// The slice starts at the command's first yield point when the
	// command didn't note its start (one run straight from a test).
	if sh.sliceStart.IsZero() {
		sh.sliceStart = time.Now()
	}

	if c.machine.Engine.HardwareClock() {
		if time.Since(sh.sliceStart) < commandSlice() {
			return false
		}
	} else {
		sh.yieldPoints++
		if sh.yieldPoints < yieldEvery {
			return false
		}
	}

	// A wait may be over that the scheduler hasn't looked at yet: it tests
	// the waits only before it chooses, and nothing chooses while the
	// command holds the CPU. A line typed at another terminal, or at the
	// console while process 1 lends the CPU waiting for it, ends a wait
	// that only this look sees.
	if len(s.Computable()) == 0 {
		c.RTL.System.PollEvents()

		if len(s.Computable()) == 0 {
			return false
		}
	}

	switch cli := sh.subCLI; {
	case cli != nil:
		cli.handBack(cliYield{kind: yieldCommand})

	case c.canLend():
		c.lendCPU(nil, 0)

	default:
		return false
	}

	sh.sliceStart, sh.yieldPoints = time.Now(), 0

	return true
}
