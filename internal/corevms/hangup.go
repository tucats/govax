package corevms

import "github.com/tucats/govax/internal/vmsdef"

// A session's line hanging up (docs/planning/PHASE-144 - interactive
// processes.md, Decision 13).
//
// When a terminal's line drops (a modem's carrier, an SSH connection
// closed), VMS's terminal driver "delivers all enabled Ctrl/Y and
// out-of-band ASTs; the Ctrl/Y AST P2 argument is overwritten with
// SS$_HANGUP. The I/O operation in progress is canceled, and the status
// value SS$_HANGUP is returned in the I/O status block. DCL is
// responsible for process deletion after Ctrl/Y is delivered" (VSI's I/O
// User's Reference Manual, 5.1.3.1).
//
// govax's System does the whole of it when it next looks at its
// terminals (pollEvents, before the terminals' reads are served, so that
// the session's DCL never reads the end of the input as a LOGOUT):
//
//   - every Ctrl/Y AST enabled on a channel to the terminal is queued,
//     its parameter (P2 of the IO$M_CTRLYAST request) SS$_HANGUP;
//   - every $QIO read in the terminal's queue completes with SS$_HANGUP;
//     a later read or write gets SS$_HANGUP too (driven.go, outq.go);
//   - the job that owns the terminal has its master marked for deletion,
//     its final status SS$_HANGUP: its subprocesses are deleted first
//     (awaitSubprocesses), and a suspended one too, which VMS's DCL
//     would leave until the process was resumed (govax's choice, the
//     phase's review). No LOGOUT report is written: the line has gone.
//
// The deletion then frees the unit (completeInteractive). Govax's own
// close of a line after a logout (closeLine) is not a hang-up of a
// session, and neither is the console's: the classic console's line
// keeps what it did before, and a multiuser system's console line
// hanging up asks for the system's shutdown (shutdown.go), which deletes
// the console session last.

// ssHangUp is SS$_HANGUP, "data set hang-up".
var ssHangUp = vmsdef.Symbols["SS$_HANGUP"]

// serviceHangUps acts on each session terminal whose line has hung up
// since the last look (see above). The machine's.
func (sys *System) serviceHangUps() {
	for _, t := range sys.terminals {
		if t.drv == nil || t.hangUpSeen || !t.HungUp() {
			continue
		}

		// The console's line ending is a multiuser system's shutdown,
		// without the questions (shutdown.go): its session is deleted
		// last, by the shutdown, not here.
		if t.device == sys.ConsoleDevice() {
			if sys.consoleLine(t) {
				t.hangUpSeen = true
				sys.RequestShutdown()
			}

			continue
		}

		t.hangUpSeen = true
		sys.hangUp(t)
	}
}

// consoleLine reports whether t, the console's terminal, is a multiuser
// system's console session's: its owner's master is that session.
func (sys *System) consoleLine(t *Terminal) bool {
	if t.owner == nil {
		return false
	}

	master, ok := sys.FindProcess(t.owner.MasterPID)

	return ok && sys.consoleSession(master)
}

// hangUp is a hang-up of t's line (see above).
func (sys *System) hangUp(t *Terminal) {
	for _, env := range sys.procs.slots {
		if env != nil && !env.Deleted {
			env.deliverHangUpASTs(t)
		}
	}

	for i := len(t.queue) - 1; i >= 0; i-- {
		r := t.queue[i]
		if r.req == nil {
			continue
		}

		sys.removeRead(t, i)

		if !r.req.done {
			r.env.completeIO(r.req, ioStatus{status: ssHangUp})
		}
	}

	if t.owner == nil {
		return
	}

	master, ok := sys.FindProcess(t.owner.MasterPID)
	if !ok || master.Process.Job != t.owner || master.isProcessOne() {
		return
	}

	master.Process.ExitStatus = ssHangUp
	sys.markForDeletion(master)
}

// deliverHangUpASTs queues env's Ctrl/Y ASTs typed at t with the
// parameter SS$_HANGUP, and disarms them (they are one-shot).
func (env *Environment) deliverHangUpASTs(t *Terminal) {
	match := func(a attentionAST) bool { return a.key == AttentionCtrlY && env.System.typedAt(a, t) }
	found := false

	for _, a := range env.attentionASTs {
		if match(a) {
			env.queueAST(a.routine, ssHangUp, a.mode)

			found = true
		}
	}

	if found {
		env.disarmAttentionASTs(match)
		env.requestReschedule()
	}
}

// SessionHungUp reports whether env's terminal is a session's whose line
// has hung up: its DCL is not to read the end of the input as a logout,
// since the System deletes the process (see above), or, for a multiuser
// system's console session, shuts down (shutdown.go). The CLI calls it at
// the end of its input; it has the System act on the hang-up at once.
func (env *Environment) SessionHungUp() bool {
	t := env.terminal
	if t == nil || t.drv == nil || !t.HungUp() {
		return false
	}

	if t.device == env.System.ConsoleDevice() && !env.System.consoleLine(t) {
		return false
	}

	env.System.serviceHangUps()

	return true
}
