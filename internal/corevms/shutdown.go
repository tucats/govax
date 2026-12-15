package corevms

import "io"

// A multiuser system's shutdown (docs/planning/PHASE-145 - the system
// loop.md, Decision 7).
//
// A multiuser govax shuts down when the operator says so at the
// console's LOGOUT, when the console's input ends, or when the host
// sends govax SIGTERM or SIGHUP. Each of those only asks: it sets the
// System's shutdown request (RequestShutdown) and raises the wake-up, so
// that the system loop, which may be waiting idle, looks at once. A
// signal arrives on a goroutine of its own, and the console's keys on
// the line's, so the request is an atomic flag that any goroutine may
// set; nothing else of the machine is touched there.
//
// The shutdown itself is the main goroutine's, once the loop has
// stopped (dclshell's ShutDown), in this order:
//
//  1. every session but the console's is told (NotifySessions);
//  2. every session but the console's is deleted (EndSessions), the loop
//     stepping the machine until they are gone, so that each line hangs
//     up after what was written to it has gone out;
//  3. the batch jobs are ended, and every other process left but the
//     console session's is deleted (EndOtherProcesses);
//  4. process 1, as SYSTEM, runs the site's shutdown procedure,
//     SYS$MANAGER:SYSHUTDWN.COM, if there is one, its output going to
//     the console (SessionOutput);
//  5. the console session is deleted last, with no LOGOUT report.
//
// VMS's own shutdown is a command procedure (SHUTDOWN.COM) with
// questions and timed warnings of its own, which the console's LOGOUT
// doesn't imitate: the notice and the order are govax's. SYSMAN's
// SHUTDOWN NODE gives VMS's warnings and last lines (nodeshutdown.go),
// and then shuts down by this same path.

// ShutdownNotice is what every session but the console's is sent when a
// multiuser system shuts down, on a line of its own: govax's own text.
const ShutdownNotice = "%GOVAX-I-SHUTDOWN, the system is shutting down"

// RequestShutdown asks a multiuser system to shut down (see above), and
// raises the wake-up so that an idle system loop sees it at once. Any
// goroutine may call it; asking again changes nothing.
func (sys *System) RequestShutdown() {
	sys.shutdown.Store(true)
	sys.Wake()
}

// ShutdownRequested reports whether the system is to shut down
// (RequestShutdown). Any goroutine may call it.
func (sys *System) ShutdownRequested() bool { return sys.shutdown.Load() }

// IsConsoleSession reports whether env is the operator's session of a
// multiuser system: the master of the interactive job on the console's
// device (StartConsoleSession). Its LOGOUT asks to shut the system down.
func (env *Environment) IsConsoleSession() bool { return env.System.consoleSession(env) }

// sessions returns the masters of the interactive jobs logged in now,
// the console's included: the processes with a session's terminal.
func (sys *System) sessions() []*Environment {
	var list []*Environment

	for _, env := range sys.procs.slots {
		if env != nil && !env.Deleted && env.session != nil {
			list = append(list, env)
		}
	}

	return list
}

// InteractiveJobs is how many interactive jobs are logged in, the
// console's session among them: the users a shutdown logs out.
func (sys *System) InteractiveJobs() int { return len(sys.sessions()) }

// NotifySessions sends text, on a line of its own, to the terminal of
// every session but except's (which may be nil), as a broadcast of class
// SHUTDOWN (docs/planning/PHASE-150 - operators and users.md, Decision
// 12): through a line being typed, which is written again after it, and
// not to a terminal set NOBROADCAST or with SET BROADCAST=NOSHUTDOWN. The
// write never waits.
func (sys *System) NotifySessions(text string, except *Environment) {
	var terminals []*Terminal

	for _, env := range sys.sessions() {
		if env != except {
			terminals = append(terminals, env.session)
		}
	}

	sys.Broadcast(terminals, text, BroadcastShutdown)
}

// WriteSession writes text, a line, to env's session's terminal, if env
// is a session's master: the shutdown's report of the batch jobs it
// ended, on the console.
func (env *Environment) WriteSession(text string) {
	if env.session != nil {
		env.session.write(text + "\n")
	}
}

// SessionOutput is env's session's terminal as an output stream, or nil
// if env is no session's master: where the shutdown sends what
// SYSHUTDWN.COM displays. Each line written goes out with a return and a
// line feed, as the terminal's driver formats it.
func (env *Environment) SessionOutput() io.Writer {
	if env.session == nil {
		return nil
	}

	return env.session.Output()
}

// EndSessions marks every session but except's for deletion (the
// deletion of each runs when the scheduler next gives it the CPU, its
// subprocesses first), and returns how many there were.
func (sys *System) EndSessions(except *Environment) int {
	n := 0

	for _, env := range sys.sessions() {
		if env != except {
			sys.markForDeletion(env)

			n++
		}
	}

	return n
}

// SessionsLeft is how many sessions but except's are still there.
func (sys *System) SessionsLeft(except *Environment) int {
	n := 0

	for _, env := range sys.sessions() {
		if env != except {
			n++
		}
	}

	return n
}

// EndOtherProcesses marks for deletion every process but process 1 and
// except (and except's subprocesses, which except's own deletion
// deletes first), and returns how many are left to go.
func (sys *System) EndOtherProcesses(except *Environment) int {
	n := 0

	for _, env := range sys.othersThan(except) {
		sys.markForDeletion(env)

		n++
	}

	return n
}

// ProcessesLeft is how many processes but process 1, except, and
// except's subprocesses are still there.
func (sys *System) ProcessesLeft(except *Environment) int { return len(sys.othersThan(except)) }

// DeleteOthersNow deletes at once, without the scheduler, every process
// EndOtherProcesses would mark: the shutdown's last resort for a process
// whose deletion never ran.
func (sys *System) DeleteOthersNow(except *Environment) {
	for _, env := range sys.othersThan(except) {
		sys.DeleteNow(env)
	}
}

// othersThan returns the processes left but process 1, except, and the
// processes except owns.
func (sys *System) othersThan(except *Environment) []*Environment {
	var list []*Environment

	for _, env := range sys.procs.slots {
		if env == nil || env.Deleted || env.isProcessOne() || env == except {
			continue
		}

		if except != nil && env.Process.Owner == except.Process.PID {
			continue
		}

		list = append(list, env)
	}

	return list
}

// EndSession marks env, a session's master, for deletion: the console
// session's end, last in a shutdown. No LOGOUT report is written.
func (sys *System) EndSession(env *Environment) { sys.markForDeletion(env) }

// MarkForDeletion is $DELPRC's part for a process other than the caller
// (delete.go's markForDeletion): env is marked for deletion, its
// subprocesses first, and the deletion runs when the scheduler next
// gives it the CPU. A command in a session's DCL (STOP) uses it: that DCL
// runs while the CPU is in the session's own process, so it can neither
// delete another process at once nor move the CPU.
func (sys *System) MarkForDeletion(env *Environment) { sys.markForDeletion(env) }
