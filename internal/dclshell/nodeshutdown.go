package dclshell

import (
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/sysman"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SYSMAN's SHUTDOWN NODE, DCL's part (docs/planning/PHASE-184 - web
// terminal milestone.md, Decision 3; corevms's nodeshutdown.go has the
// whole of it).
//
// VMS runs the shutdown's countdown in a subprocess of the process that
// asked, so govax does too: SYSMAN's Shutdown callback spawns one,
// named as SPAWN names it (USERNAME_1), reading and writing NL:, and
// gives its CLI a task (subprocessCLI's task) to run in place of reading
// commands. The task runs on the subprocess's interpreter goroutine,
// taking its turns with the other processes as any DCL command does: it
// warns the users, waits for the next warning's time as WAIT does
// (waitUntil), and at 0 asks for the system's shutdown, then holds, as
// the console's LOGOUT does, until the shutdown deletes it. Deleting the
// subprocess before then (STOP, or its parent's logout) unwinds the task
// at its wait, which cancels the shutdown.

// startNodeShutdown is SYSMAN's Shutdown callback: the countdown's
// subprocess made, with req as its task. Single-user govax has no
// countdown to run while its user works, and says so.
func (c *Interpreter) startNodeShutdown(req sysman.ShutdownRequest) error {
	if !c.Multiuser() || c.subCLI == nil {
		return vmserrors.New(vmserrors.GOVAX_ONLYMULTI, "SHUTDOWN NODE")
	}

	env := c.RTL
	at := env.ShutdownAt(req.Minutes)

	child, status := env.Spawn(corevms.SpawnRequest{
		Input:  "NL:",
		Output: "NL:",
		Flags:  vmsdef.LibrarySymbols["CLI$M_NOWAIT"] | vmsdef.LibrarySymbols["CLI$M_NOCLISYM"],
	})
	if child == nil {
		return c.statusFailure(status)
	}

	c.cliOf(child).task = func(cli *subprocessCLI) { cli.c.countDown(cli, req, at) }

	return nil
}

// countDown is the shutdown's subprocess (see above), with the CPU its
// own: SHUTDOWN$TIME defined as at; each warning, the logins disabled
// from 6 minutes; and at 0 OPCOM's messages and the shutdown. It never
// returns: it holds until the shutdown deletes its process, or unwinds
// when its process is deleted first.
func (c *Interpreter) countDown(cli *subprocessCLI, req sysman.ShutdownRequest, at uint64) {
	env := c.RTL
	sys := env.System
	minute := sys.ShutdownMinute()
	start := time.Now()

	// A failure here (the system table full) leaves the name out, and
	// the shutdown goes on.
	_ = env.DefineShutdownTime(at)

	for left := req.Minutes; ; {
		if corevms.LogoffMinutes(left) {
			sys.SetInteractiveLimit(0)
		}

		// REPLY's refusal (no OPER, as SET PROFILE may have left the
		// process) sends nothing, and the countdown goes on.
		_ = env.WarnOfShutdown(left, req.RebootTime, req.Reason)

		next := corevms.NextShutdownWarning(left)
		if next < 0 {
			break
		}

		due := start.Add(time.Duration(req.Minutes-next) * minute)
		for time.Now().Before(due) {
			cli.interrupted = false
			c.waitUntil(func() bool { return false }, due, false)
		}

		left = next
	}

	env.ShutdownMessages()
	sys.RequestNodeShutdown(req.InvokeSyshutdown)
	cli.holdForShutdown()
}
