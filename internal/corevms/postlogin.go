package corevms

import (
	"errors"
	"sync"
	"sync/atomic"
)

// Logins asked for by a network listener (docs/planning/PHASE-147 -
// SSH.md, Decision 7).
//
// An SSH connection is served on a goroutine of its own, which may not
// touch the machine (Phase 141, Part C). When its client has
// authenticated and asked for a shell, the goroutine posts a login
// request (PostLogin) and waits. The machine serves the requests when it
// next looks at its events (pollEvents, which runs between bursts of
// instructions and whenever the scheduler finds nothing to run): it
// notes the login in the authorization file (BeginLogin) and starts the
// session (StartInteractive), as a remote login, and answers the
// goroutine with nil or the refusal. VMS's job controller creates a
// terminal's process the same way, when the terminal driver asks it to.
//
// Once the system is shutting down, a request is refused with the
// shutdown's notice; and once the system has stopped serving requests
// (CloseLogins, after its loop ends), every request still waiting, and
// every new one, is refused the same way, so that no connection waits
// for an answer that will never come.

// loginRequest is a login waiting for the machine.
type loginRequest struct {
	line     Line
	username string
	done     chan error

	// start, when set, is a console login's (PostConsoleLogin), run in
	// place of the remote login's steps.
	start func() error
}

// loginQueue is the logins asked for and not yet served. Any goroutine
// posts to it, under mu.
type loginQueue struct {
	mu       sync.Mutex
	requests []*loginRequest
	closed   bool

	// posted is set while requests has any, so that the machine's look at
	// an empty queue, every time it polls its events, takes no lock.
	posted atomic.Bool
}

// LoginRefusal is a refused login's message, as the user is shown it
// ("%LOGIN-F-EXQUOTA, maximum number of users exceeded - try again
// later").
type LoginRefusal struct{ Text string }

func (r *LoginRefusal) Error() string { return r.Text }

// errShuttingDown is a login asked for while the system shuts down.
var errShuttingDown = &LoginRefusal{Text: ShutdownNotice}

// PostLogin asks the machine to log username in as a remote login at a
// terminal on line, and waits for its answer: nil once the session's
// process exists, or a *LoginRefusal. username's password has been
// checked (CheckRemoteLogin). Any goroutine may call it but the
// machine's, which serves it.
func (sys *System) PostLogin(line Line, username string) error {
	return sys.post(&loginRequest{line: line, username: username, done: make(chan error, 1)})
}

// post queues req for the machine and waits for its answer.
func (sys *System) post(req *loginRequest) error {
	q := &sys.loginQueue

	q.mu.Lock()

	if q.closed {
		q.mu.Unlock()

		return errShuttingDown
	}

	q.requests = append(q.requests, req)
	q.posted.Store(true)
	q.mu.Unlock()

	sys.Wake()

	return <-req.done
}

// CloseLogins ends the serving of login requests: each one waiting, and
// each one posted from now on, is refused with the shutdown's notice. A
// multiuser system calls it when its loop has stopped. Any goroutine may
// call it.
func (sys *System) CloseLogins() {
	q := &sys.loginQueue

	q.mu.Lock()
	q.closed = true
	waiting := q.requests
	q.requests = nil
	q.posted.Store(false)
	q.mu.Unlock()

	for _, req := range waiting {
		req.done <- errShuttingDown
	}
}

// serviceLogins serves the login requests posted since the last look
// (see this file's opening comment), after sending the security alarms
// (alarm.go) and the operator's reports (report.go) posted. The
// machine's.
func (sys *System) serviceLogins() {
	sys.sendAlarms()
	sys.sendReports()

	q := &sys.loginQueue
	if !q.posted.Load() {
		return
	}

	q.mu.Lock()
	waiting := q.requests
	q.requests = nil
	q.posted.Store(false)
	q.mu.Unlock()

	for _, req := range waiting {
		req.done <- sys.serveLogin(req)
	}
}

// serveLogin is one login request: refused during a shutdown; otherwise
// a console login's own steps, or BeginLogin and StartInteractive, a
// remote login.
func (sys *System) serveLogin(req *loginRequest) error {
	if sys.ShutdownRequested() {
		return errShuttingDown
	}

	var err error

	if req.start != nil {
		err = req.start()
	} else {
		var l *Login
		if l, err = sys.BeginLogin(req.username, true); err == nil {
			_, err = sys.StartInteractive(req.line, l, JobRemote)
		}
	}

	if err == nil {
		return nil
	}

	var refusal *LoginRefusal
	if errors.As(err, &refusal) {
		return refusal
	}

	var le *LoginError
	if errors.As(err, &le) {
		return &LoginRefusal{Text: le.Shown()}
	}

	// LoginError's text, and $CREPRC's status as statusError makes it,
	// lack the "%" that a message shows.
	return &LoginRefusal{Text: "%" + err.Error()}
}

// LoginRequestsWaiting is how many login requests wait for the machine.
// Any goroutine may call it.
func (sys *System) LoginRequestsWaiting() int {
	q := &sys.loginQueue

	q.mu.Lock()
	defer q.mu.Unlock()

	return len(q.requests)
}
