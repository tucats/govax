package webline

import (
	"time"

	"github.com/tucats/govax/internal/logindialog"
)

// The login dialog at a web line (docs/planning/PHASE-180 - web login
// dialog.md): VMS's, internal/logindialog's state machine, fed the line's
// keys and the time, each username and password checked by the break-in
// Checker every listener shares, so that a guesser's failures count the
// same here as at SSH.

// maxDialog is the longest a dialog, once begun, may hold its connection
// pending: each prompt has its own LGI_RETRY_TMO, but an empty username
// asks again for ever, and a pending connection holds one of
// MaxPending's places (govax's choice).
const maxDialog = 5 * time.Minute

// runDialog runs the login dialog at line, and returns the username it
// logged in, or an error once the line has hung up (the dialog's end
// written and the line hung up, or the browser gone). Before the first
// key that starts it, only the connection's LoginGrace limits it
// (Decision 2).
func (s *Server) runDialog(line *Line) (string, error) {
	d := logindialog.New(logindialog.Config{
		Announcement: s.announcement(),
		RetryLimit:   s.cfg.RetryLimit,
		RetryTimeout: s.cfg.RetryTimeout,
	})

	for {
		keys, err := line.ReadKeys(untilDeadline(d))

		switch {
		case err == ErrTimeout:
			if name, over, err := s.afterStep(line, d, d.Tick(time.Now())); over {
				return name, err
			}

			continue
		case err != nil:
			return "", err
		}

		for i, b := range keys {
			idle := d.State() == logindialog.Idle
			step := d.Key(b, time.Now())

			if idle && d.State() != logindialog.Idle {
				// The dialog has begun: its own timers limit each prompt,
				// and maxDialog the whole.
				_ = line.conn.SetDeadline(time.Now().Add(maxDialog))
			}

			checked := step.Check != nil
			if checked {
				// The keys after the Return are the dialog's to hold, as
				// are those typed during the check.
				step = s.check(line, d, step, keys[i+1:])
			}

			if name, over, err := s.afterStep(line, d, step); over {
				return name, err
			}

			if checked {
				break
			}
		}
	}
}

// untilDeadline is how long a read may wait for keys before the dialog's
// next timeout (0, for ever, when it has none); one already past waits
// not at all, so the tick comes at once.
func untilDeadline(d *logindialog.Dialog) time.Duration {
	deadline := d.Deadline()
	if deadline.IsZero() {
		return 0
	}

	return max(time.Until(deadline), time.Nanosecond)
}

// check writes the step that asks for a check, checks the username and
// password through the Checker (with none, nothing logs in), gives the
// dialog the keys typed meanwhile (after, then any that came during the
// check), and returns the verdict's step: those keys are type-ahead for
// the session after a login, dropped after a failure.
func (s *Server) check(line *Line, d *logindialog.Dialog, step logindialog.Step, after []byte) logindialog.Step {
	_, _ = line.Write(step.Output)

	ok := false
	if a := step.Check; s.cfg.Checker != nil {
		ok = s.cfg.Checker.Check(a.Username, line.Address(), a.Password)
	}

	now := time.Now()

	for _, b := range append(after, line.takeKeys()...) {
		d.Key(b, now)
	}

	return d.Verdict(ok, now)
}

// afterStep writes a step's output, and reports whether the dialog is
// over: logged in (the username, its type-ahead given back to the line
// for the session), or ended without a login, when the line hangs up as
// a remote line does (Decision 7) and the error says why.
func (s *Server) afterStep(line *Line, d *logindialog.Dialog, step logindialog.Step) (string, bool, error) {
	if len(step.Output) > 0 {
		_, _ = line.Write(step.Output)
	}

	switch {
	case step.LoggedIn:
		line.UnreadKeys(step.TypeAhead)

		return d.Username(), true, nil
	case d.State() == logindialog.Ended:
		line.refuse("")

		return "", true, dialogError{d.Ending()}
	}

	return "", false, nil
}

// dialogError is why a dialog ended without a login.
type dialogError struct{ why logindialog.Ending }

func (e dialogError) Error() string { return "the login dialog ended: " + e.why.String() }

// announcement is SYS$ANNOUNCE's text now, or "" with none.
func (s *Server) announcement() string {
	if s.cfg.Announcement == nil {
		return ""
	}

	return s.cfg.Announcement()
}
