package termscript

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// What a script requires, and how a run ends (docs/planning/PHASE-177 -
// connections.md, Decisions 8 and 9).
//
//	REQUIRES LOGINS 2        ! two logins at once
//	REQUIRES TARGET VMS      ! only at a real VMS
//
//	CLEANUP                  ! however the script ends
//	    DCL_INTERRUPT
//	    DCL "DELETE [.PROBE]*.*;*"
//	END CLEANUP
//
// REQUIRES is checked when loading, against the connection (its LOGINS,
// its TARGET), or, with none, against the run (one login; its target): a
// run that can't meet it is refused before anything starts, with a
// RequirementError, not a syntax error, since the script is right and
// the run isn't. A run that doesn't know its target (--check with no
// connection and no --target) doesn't check REQUIRES TARGET. REQUIRES
// EXCHANGE CONTAINER (or TYPED), for a script whose files a probe's
// exchange brings (docs/planning/PHASE-178 - running probes.md, Decision
// 3), is met by a connection whose EXCHANGE line names that exchange.
//
// CLEANUP is a block, at most one, in the main script outside every
// other: like SETUP and RECOVER it stays in the expanded list, bracketed,
// and the runner passes over it where it stands. Script.Run runs it once
// the script has ended, however it ended: its last statement, a failure
// that stops it, a WATCH ... STOP, EXIT, or the operator's stop (Ctrl/C,
// or a signal the run takes as one). A failure in it ends it. Then the
// connection's DISCONNECT runs (connection.go), then the run hangs the
// transport up if it hasn't ended and resets the operator's terminal
// (cmd/govax). CLEANUP doesn't run when the script's statements never
// started (a failed CONNECT) or the session has ended.
//
// The operator's stop ends the script's statements (Options.Context);
// CLEANUP and DISCONNECT then run under Options.Abort, which a second
// stop cancels, so that they stop at once and the run hangs up.

// cleanupDef and cleanupEndDef are the rows CLEANUP's bracketing
// statements run: they only note it.
var (
	cleanupDef    = &stmtDef{run: noteOnly}
	cleanupEndDef = &stmtDef{run: noteOnly}
)

// A RequirementError is a run refused for what its script's REQUIRES
// asks and the run doesn't have: the SCRIPTREQ message's, Reason its
// REASON line.
type RequirementError struct {
	Script string
	Line   int
	Reason string
}

func (e *RequirementError) Error() string {
	return fmt.Sprintf("script %s's requirement at line %d can't be met", e.Script, e.Line)
}

// cleanupBlock expands the CLEANUP block, as recoverBlock expands
// RECOVER: at most one, in the main script outside every block
// (checkBlocks), anywhere among its lines.
func (x *expander) cleanupBlock(ln, end srcLine, header []lexeme, body []srcLine, sc *scope, fr *frame) error {
	switch {
	case len(header) != 1:
		return errAt(ln, "CLEANUP stands alone on its line")
	case x.cleanup != nil:
		return errAt(ln, "a script has one CLEANUP block, and this one's is at line %s", x.cleanup.c.Label)
	}

	sp := &span{begin: len(x.out)}
	sp.c.Label = label(ln, fr)

	if err := x.emit(ln, fr, &Statement{Text: "CLEANUP", def: cleanupDef, Quals: map[string]float64{}, span: sp}); err != nil {
		return err
	}

	x.cleanup = sp
	x.inCleanup = true

	if err := x.expandLines(body, sc, fr); err != nil {
		return err
	}

	x.inCleanup = false
	sp.end = len(x.out)

	return x.emit(end, fr, &Statement{Text: "END CLEANUP", def: cleanupEndDef, Quals: map[string]float64{}, span: sp})
}

// requires checks a REQUIRES line, toks its tokens, against the run.
func (x *expander) requires(ln srcLine, toks []lexeme, fr *frame) error {
	fail := func(format string, args ...any) error {
		return inFrame(errAt(ln, format, args...), fr)
	}

	switch {
	case fr != nil || x.inConn != "":
		return fail("REQUIRES stands in the main script, not in a procedure or a connection")
	case len(toks) != 3 || toks[1].string || toks[2].string:
		return fail(requiresForm)
	}

	unmet := func(format string, args ...any) error {
		le := errAt(ln, format, args...)
		le.unmet = true

		return le
	}

	what := "the run"

	switch {
	case x.conn != nil:
		what = "the connection " + x.conn.Name
	case x.opts.Console != "":
		what = "govax's console"
	}

	switch strings.ToUpper(toks[1].text) {
	case "LOGINS":
		n, err := strconv.Atoi(toks[2].text)
		if err != nil || n < 1 || n > 99 {
			return fail("REQUIRES LOGINS is followed by how many logins at once the script needs, from 1 to 99")
		}

		allows := 1
		if x.conn != nil {
			allows = x.conn.Logins
		}

		if n > allows {
			return unmet("the script requires %d logins at once, and %s allows %d", n, what, allows)
		}

	case "TARGET":
		want := strings.ToUpper(toks[2].text)
		if want != TargetVMS && want != TargetGovax {
			return fail("REQUIRES TARGET is followed by VMS or GOVAX")
		}

		if x.opts.Target != "" && x.opts.Target != want {
			return unmet("the script requires the target %s, and %s's is %s", want, what, x.opts.Target)
		}

	case "EXCHANGE":
		want := strings.ToUpper(toks[2].text)
		if want != ExchangeContainer && want != ExchangeTyped {
			return fail("REQUIRES EXCHANGE is followed by CONTAINER or TYPED")
		}

		has := ""
		if x.conn != nil {
			has = x.conn.Exchange
		}

		switch {
		case has == "":
			return unmet("the script requires a %s exchange, and %s has none", strings.ToLower(want), what)
		case has != want:
			return unmet("the script requires a %s exchange, and %s's is %s", strings.ToLower(want), what, strings.ToLower(has))
		}

	default:
		return fail("%s, not REQUIRES %s", requiresForm, strings.ToUpper(toks[1].text))
	}

	return nil
}

// requiresForm is how REQUIRES is written, for its errors.
const requiresForm = "REQUIRES is written REQUIRES LOGINS n, REQUIRES TARGET VMS (or GOVAX), or REQUIRES EXCHANGE CONTAINER (or TYPED)"

// --- Running ---

// end runs what follows the script's statements, however they ended:
// CLEANUP, if the statements started and the session hasn't ended, then
// the connection's DISCONNECT. From here on only Options.Abort stops the
// run: the operator's first stop ended the statements, and a second
// stops these at once.
func (s *Session) end(sc *Script, started bool) {
	s.ctx = s.abortContext()

	// What follows may expect what the script watched for (a console's
	// prompt), and a watch seen and not yet acted on is the script's.
	s.dropWatches()

	if started {
		s.cleanup(sc)
	}

	s.disconnect()
}

// abortContext is the context what follows a script's statements runs
// under: Options.Abort, or one never cancelled.
func (s *Session) abortContext() context.Context {
	if s.opts.Abort != nil {
		return s.opts.Abort
	}

	return context.Background()
}

// cleanup runs a script's CLEANUP, if it has one and the session hasn't
// ended, been stopped a second time, or seen its target halt (a
// connection's WATCH ... HALTED), under s.ctx as end set it.
func (s *Session) cleanup(sc *Script) {
	if sc.cleanup == nil || s.term.Ended() || s.ctx.Err() != nil {
		return
	}

	if s.halted {
		s.event("the target has halted, so the CLEANUP doesn't run")

		return
	}

	r := &runner{sc: sc, s: s}
	sts := sc.Statements
	sp := sc.cleanup

	r.noteSpan(sts[sp.begin], "")

	if c := r.run(sp.begin+1, sp.end, inRecover); c == goOn {
		r.noteSpan(sts[sp.end], "")
	} else if !s.term.Ended() && s.ctx.Err() == nil {
		s.event("the CLEANUP failed")
	}

	s.dropWatches()
}
