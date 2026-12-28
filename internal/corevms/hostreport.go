package corevms

import (
	"strings"

	"github.com/tucats/govax/internal/hostlock"
)

// The host's locks told to the host (docs/planning/PHASE-207 - container
// locking.md, Decisions 11 and 12).
//
// When a lock on the host makes govax refuse something, the user's message
// says what VMS's would. Which file, and which process of the host holds
// it, is for whoever runs govax: internal/hostdiag writes it to the host
// log, and the functions here show it on the console.
//
// The console is OPA0:, or TTA0: in a single-user govax, and nowhere else.
// An OPCOM message would reach every terminal enabled for its class, a
// remote operator's too, and OPERATOR.LOG, which remote users with
// privilege read. So this isn't one: it goes to the console's terminal
// itself, someone logged in there or not, whatever its REPLY/ENABLE and
// SET BROADCAST say. A headless system's goes to its log.
//
// Any goroutine may call these. What the console is to show is posted
// (report.go) and the machine shows it when it next looks at its events,
// so it comes after the message of the command that was refused.

// ReportHostLock reports that the host file at path is locked, so that why, a
// clause ("the queue manager cannot run in this session").
func (sys *System) ReportHostLock(path, why string) {
	sys.postHostReport(sys.HostReports.Locked(path, why))
}

// ReportHostLockFree says the lock on path was taken: a later refusal is
// reported again.
func (sys *System) ReportHostLockFree(path string) { sys.HostReports.Obtained(path) }

// ReportNoHostLock reports that the host file at path is used without a lock,
// its file system having none.
func (sys *System) ReportNoHostLock(path string) { sys.postHostReport(sys.HostReports.NoLocks(path)) }

// ReportHostWait reports a wait for the lock on path that has lasted.
func (sys *System) ReportHostWait(path string, holders []hostlock.Holder) {
	sys.postHostReport(sys.HostReports.Waiting(path, holders))
}

// ReportProcessFailure reports that env's process was ended because
// govax itself failed while carrying out something for it, cause
// (docs/planning/PHASE-209 - a process's failure.md, Decision 4): pc is
// where the process's code was, and outcome is what was done about it.
// The process's user sees SS$_BUGCHECK and nothing of this: cause is
// Go's own error text, which names govax's internals.
func (sys *System) ReportProcessFailure(env *Environment, pc uint32, outcome string, cause error) {
	sys.postHostReport(sys.HostReports.ProcessFailed(env.Process.PID, env.Process.Username, pc, outcome, cause.Error()))
}

func (sys *System) postHostReport(lines []string) {
	if len(lines) != 0 {
		sys.postReport(operatorReport{lines: lines, host: true})
	}
}

// ShowHostReports shows the host's reports posted and not yet shown, for
// a console whose input the machine doesn't wait for (console.RunLines).
// The operator's other reports stay for the machine. The machine's.
func (sys *System) ShowHostReports() {
	q := &sys.reportQueue
	if !q.posted.Load() {
		return
	}

	var host, rest []operatorReport

	q.mu.Lock()

	for _, r := range q.reports {
		if r.host {
			host = append(host, r)
		} else {
			rest = append(rest, r)
		}
	}

	q.reports = rest
	q.posted.Store(len(rest) != 0)
	q.mu.Unlock()

	for _, r := range host {
		sys.showHostReport(r.lines)
	}
}

// TakeHostReports takes from old, the System this one replaces, the host's
// reports it hadn't shown: those made while the system volume was mounted,
// before STARTUP.COM's INITIALIZE/MEMORY made the machine again.
func (sys *System) TakeHostReports(old *System) {
	if old == nil || old == sys {
		return
	}

	old.reportQueue.mu.Lock()
	reports := old.reportQueue.reports
	old.reportQueue.reports = nil
	old.reportQueue.posted.Store(false)
	old.reportQueue.mu.Unlock()

	for _, r := range reports {
		if r.host {
			sys.postReport(r)
		}
	}
}

// showHostReport shows lines on the console. The machine's.
func (sys *System) showHostReport(lines []string) {
	text := strings.Join(lines, "\n")

	if t := sys.operatorConsoleTerminal(); t != nil {
		if t.drv != nil {
			t.refreshChars()
			t.drv.message([]byte(text))
		} else {
			t.write(text + "\n")
		}

		return
	}

	if sys.WriteIdleConsole(text) || sys.ConsoleLog == nil {
		return
	}

	for _, line := range lines {
		sys.ConsoleLog(line)
	}
}
