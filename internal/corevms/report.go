package corevms

import (
	"strings"
	"sync"
	"sync/atomic"
)

// The operator's reports (docs/planning/PHASE-185 - console logins.md,
// D.16).
//
// With --verbose, the web listener's refusals and events are told to the
// operator as they happen. Its goroutines may not touch the machine, so
// they post each report (PostOperatorReport), its lines govax's
// messages, and the machine sends it when it next looks at its events,
// as it sends the security alarms (alarm.go). Where it goes depends on
// who is at the console then:
//
//   - someone logged in at OPA0:: an OPCOM message of the NETWORK class
//     (govax's choice), which the console's operator sees unless the
//     class is disabled there (REPLY/DISABLE=NETWORK), and which
//     OPERATOR.LOG keeps;
//   - no one logged in, the console waiting for a login: the idle
//     console's writer (SetIdleConsole), on rows of their own;
//   - neither (a console with no terminal): the report's fallback, which
//     its poster gave, such as govax's standard output.

// opcClassNetwork is OPCOM's NETWORK class (operator.go's
// operatorClasses).
const opcClassNetwork uint32 = 1 << 6

// operatorReport is a report posted and not yet sent.
type operatorReport struct {
	lines    []string
	fallback func(lines []string)

	// host is a report for the host's console alone (hostreport.go).
	host bool
}

// reportQueue is the reports posted. Any goroutine posts to it, under
// mu.
type reportQueue struct {
	mu      sync.Mutex
	reports []operatorReport

	// posted is set while reports has any, so that the machine's look at
	// an empty queue takes no lock.
	posted atomic.Bool
}

// PostOperatorReport posts lines, govax's messages, for the operator
// (see above); fallback, if not nil, is given them when there is no
// console to show them. Any goroutine may call it.
func (sys *System) PostOperatorReport(lines []string, fallback func(lines []string)) {
	sys.postReport(operatorReport{lines: lines, fallback: fallback})
}

// postReport puts r in the queue and wakes the machine.
func (sys *System) postReport(r operatorReport) {
	q := &sys.reportQueue

	q.mu.Lock()
	q.reports = append(q.reports, r)
	q.posted.Store(true)
	q.mu.Unlock()

	sys.Wake()
}

// sendReports sends the reports posted since the last look. The
// machine's.
func (sys *System) sendReports() {
	q := &sys.reportQueue
	if !q.posted.Load() {
		return
	}

	q.mu.Lock()
	reports := q.reports
	q.reports = nil
	q.posted.Store(false)
	q.mu.Unlock()

	for _, r := range reports {
		sys.sendReport(r)
	}
}

// sendReport sends one report where the console's state says (see
// above).
func (sys *System) sendReport(r operatorReport) {
	if r.host {
		sys.showHostReport(r.lines)

		return
	}

	if sys.operatorConsoleTerminal() != nil {
		if env := sys.jobController(); env != nil {
			env.opcomSend(opcClassNetwork, nil, r.lines...)

			return
		}
	}

	if sys.WriteIdleConsole(strings.Join(r.lines, "\n")) {
		return
	}

	if r.fallback != nil {
		r.fallback(r.lines)
	}
}
