package termscript

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// This file is the run-time control flow (docs/planning/PHASE-176 -
// script language.md, Decisions 8 and 9): what a script does when a wait
// isn't met, when one of several things may happen, when a case fails,
// and when something goes badly wrong.
//
//	WAIT "$ " TIMEOUT 15 ELSE KEY CTRL/Z     ! if "$ " doesn't come, Ctrl/Z
//
//	WAIT FIRST TIMEOUT 60                    ! whichever comes first
//	    WHEN "<NUL>$ "
//	    WHEN "Output off"
//	        SYNC "<NUL>$ "
//	    WHEN TIMEOUT
//	        KEY CTRL/Y
//	END WAIT
//
//	RECOVER                                  ! after a case fails
//	    KEY CTRL/Y
//	    WAIT "$ "
//	END RECOVER
//
//	WATCH "FATAL BUG CHECK" STOP             ! from here on
//
//	WAIT MATCH "V(\d+)\.(\d+)" INTO version  ! then <$version>, <$version.2>
//
// These act while the script runs, unlike FOR or IF, but the expander
// still lays them out in the flat list of statements, so --expand shows
// every statement that can run. A wait with ELSE is followed by the
// ELSE's statements (a statement, or a call and its procedure's); a WAIT
// FIRST by a statement for each WHEN line, each followed by its arm's
// statements, and one for END WAIT; RECOVER, like SETUP, by its
// statements and its END. The statements that mark them know where the
// others are (orElse, choice, span), and the runner jumps over what
// doesn't run: an ELSE whose wait was met, the arms not chosen, and the
// RECOVER block where it stands.
//
// A WATCH is checked whenever the output is looked at: in each wait's
// loop, in SLEEP, and after each statement. Its text, once seen, is a
// failure of the WATCH statement, noted where the text ended; FAIL then
// ends the case at once (even under SET FAILURE CONTINUE) and so leads
// to RECOVER, and STOP ends the script, the keyboard handed to the
// operator first if there is one.

// errUnmet is what a wait returns when it isn't met and something runs
// instead (an ELSE, or a WAIT FIRST's WHEN TIMEOUT): not a failure.
var errUnmet = errors.New("not met")

// A choice is a WAIT FIRST's arms, in the expanded list.
type choice struct {
	arms    []arm // the WHEN "text" arms, in order
	timeout *arm  // the WHEN TIMEOUT arm, or nil
	end     int   // the index of the END WAIT statement
}

// An arm is one WHEN of a WAIT FIRST: its text (in the notation; "" for
// WHEN TIMEOUT), the index of its WHEN statement, and the index after its
// last statement.
type arm struct {
	text    string
	at, end int
}

// The rows the statements that mark these blocks run. The runner does
// their work; WHEN is noted when its arm runs.
var (
	waitFirstDef  = &stmtDef{run: runWaitFirst}
	whenDef       = &stmtDef{run: noteOnly}
	waitEndDef    = &stmtDef{run: func(*Session, *Statement) error { return nil }}
	recoverDef    = &stmtDef{run: noteOnly}
	recoverEndDef = &stmtDef{run: noteOnly}
)

// runWaitFirst carries out a WAIT FIRST statement: it waits, and leaves
// the arm it chose in s.chosen for the runner: an arm's index, -1 for
// WHEN TIMEOUT, or -2 when the statement failed and no arm runs.
func runWaitFirst(s *Session, st *Statement) error {
	ch := st.choice
	texts := make([]string, len(ch.arms))
	s.chosen = -2

	for i, a := range ch.arms {
		b, err := s.decode(a.text)
		if err != nil {
			return err
		}

		texts[i] = string(b)
	}

	i, err := s.WaitFirst(texts, st.timeout(s), ch.timeout != nil)
	if err == nil {
		s.chosen = i
	}

	return err
}

// --- Loading ---

// openWord is the block a line opens, in capitals, or "": the line's
// first word when it is a block's, except that WAIT opens a block only
// as WAIT FIRST.
func openWord(text string) string {
	w := lineWord(text)

	switch {
	case w == "WAIT":
		rest := strings.TrimLeft(text, " \t")[len(w):]
		if lineWord(rest) == "FIRST" {
			return w
		}

		return ""
	case slices.Contains(blockWords, w):
		return w
	}

	return ""
}

// splitElse finds a line's ELSE, a word outside every string and before
// any comment, and returns the text before it and the text after it, both
// trimmed. ok is false when there is none, or when the line starts with
// ELSE (an IF's).
func splitElse(text string) (head, tail string, ok bool) {
	inString := false

	for i := 0; i < len(text); i++ {
		c := text[i]

		switch {
		case c == '"':
			inString = !inString // a doubled quote turns it off and on again
		case inString:
		case c == '!':
			return "", "", false
		case (i == 0 || text[i-1] == ' ' || text[i-1] == '\t') && len(text)-i >= 4 &&
			strings.EqualFold(text[i:i+4], "ELSE") && (i+4 == len(text) || strings.ContainsRune(" \t!", rune(text[i+4]))):
			head = strings.TrimSpace(text[:i])
			if head == "" {
				return "", "", false
			}

			tail, _, _ = strings.Cut(text[i+4:], "!")

			return head, strings.TrimSpace(tail), true
		}
	}

	return "", "", false
}

// elseLine expands a wait with ELSE: text is the whole line (its names
// substituted), head the wait, and tail what runs if it isn't met. The
// wait is noted with the whole line, and the tail's statements follow it.
func (x *expander) elseLine(ln srcLine, text, head, tail string, sc *scope, fr *frame) error {
	fail := func(format string, args ...any) error {
		return inFrame(errAt(ln, format, args...), fr)
	}

	st, err := parseLine(head)
	if err != nil {
		return fail("%v", err)
	}

	if st == nil || !st.def.orElse {
		return fail("ELSE follows only a WAIT, which may not be met")
	}

	ttoks, _, err := lexLine(tail)
	if err != nil {
		return fail("%v", err)
	}

	switch w := lineWord(tail); {
	case len(ttoks) == 0:
		return fail("ELSE needs a statement after it")
	case openWord(tail) != "" || slices.Contains([]string{"ELSE", "END", "WHEN", "PROCEDURE", "INCLUDE"}, w):
		return fail("ELSE is followed by one statement or a procedure's call, not %s", w)
	}

	if err := x.intoName(ln, st, sc, fr); err != nil {
		return err
	}

	_, st.Text, _ = lexLine(text)

	if err := x.emit(ln, fr, st); err != nil {
		return err
	}

	st.orElse = &span{begin: len(x.out)}

	if err := x.statementLine(ln, tail, ttoks, sc, fr); err != nil {
		return err
	}

	st.orElse.end = len(x.out)

	return nil
}

// intoName records the name a WAIT MATCH's INTO gives, so that the lines
// after it may use <$name>. It may not be a name already in use there.
func (x *expander) intoName(ln srcLine, st *Statement, sc *scope, fr *frame) error {
	name := st.Names["INTO"]
	if name == "" {
		return nil
	}

	if _, used := sc.lookup(name); used {
		return inFrame(errAt(ln, "<$%s> is already a parameter or a FOR variable here: INTO needs another name", name), fr)
	}

	x.runVars[name] = true

	return nil
}

// waitFirstBlock expands a WAIT FIRST block: header is its line's tokens,
// end its END WAIT line, and body the lines between, which checkBlocks
// has made sure start with a WHEN.
func (x *expander) waitFirstBlock(ln, end srcLine, header []lexeme, body []srcLine, sc *scope, fr *frame) error {
	fail := func(at srcLine, format string, args ...any) error {
		return inFrame(errAt(at, format, args...), fr)
	}

	st := &Statement{def: waitFirstDef, Quals: map[string]float64{}, choice: &choice{}}
	_, st.Text, _ = lexLine(substText(header))

	switch rest := header[2:]; {
	case len(rest) == 0:
	case len(rest) == 2 && !rest[0].string && strings.EqualFold(rest[0].text, "TIMEOUT") && !rest[1].string:
		v, err := readNumber(rest[1].text, argNumber)
		if err != nil {
			return fail(ln, "TIMEOUT needs a number, not %q", rest[1].text)
		}

		st.Quals["TIMEOUT"] = v
	default:
		return fail(ln, "WAIT FIRST takes only TIMEOUT and a number of seconds")
	}

	// The WHEN lines at the block's own level divide its arms.
	var whens []int

	depth := 0

	for i, b := range body {
		switch {
		case openWord(b.text) != "":
			depth++
		case lineWord(b.text) == "END":
			depth--
		case depth == 0 && lineWord(b.text) == "WHEN":
			whens = append(whens, i)
		}
	}

	if err := x.emit(ln, fr, st); err != nil {
		return err
	}

	ch := st.choice
	x.inWait++

	for k, at := range whens {
		wl := body[at]

		text, err := subst(wl, sc, x.runVars, x.globals)
		if err != nil {
			return inFrame(err, fr)
		}

		toks, noted, _ := lexLine(text)
		stop := len(body)

		if k+1 < len(whens) {
			stop = whens[k+1]
		}

		when := &Statement{Text: noted, def: whenDef, Quals: map[string]float64{}}
		a := arm{at: len(x.out)}

		switch {
		case len(toks) == 2 && !toks[1].string && strings.EqualFold(toks[1].text, "TIMEOUT"):
			if ch.timeout != nil {
				return fail(wl, "this WAIT FIRST has a WHEN TIMEOUT already")
			}

			ch.timeout = &a
		case len(toks) == 2 && toks[1].string:
			if err := CheckString(toks[1].text); err != nil {
				return fail(wl, "%v", err)
			}

			if toks[1].text == "" {
				return fail(wl, "WHEN needs some text to wait for")
			}

			for _, old := range ch.arms {
				if old.text == toks[1].text {
					return fail(wl, "this WAIT FIRST waits for %s already, in an arm before this one", quote(old.text))
				}
			}

			a.text = toks[1].text
		default:
			return fail(wl, `WHEN is written WHEN "text" or WHEN TIMEOUT`)
		}

		if err := x.emit(wl, fr, when); err != nil {
			return err
		}

		if err := x.expandLines(body[at+1:stop], sc, fr); err != nil {
			return err
		}

		a.end = len(x.out)

		if a.text == "" {
			*ch.timeout = a
		} else {
			ch.arms = append(ch.arms, a)
		}
	}

	x.inWait--

	if len(ch.arms) == 0 {
		return fail(ln, `the WAIT FIRST needs a WHEN "text" to wait for`)
	}

	ch.end = len(x.out)

	return x.emit(end, fr, &Statement{Text: "END WAIT", def: waitEndDef, Quals: map[string]float64{}})
}

// substText writes tokens back as a line, strings quoted.
func substText(toks []lexeme) string {
	words := make([]string, len(toks))
	for i, t := range toks {
		if t.string {
			words[i] = quote(t.text)
		} else {
			words[i] = t.text
		}
	}

	return strings.Join(words, " ")
}

// recoverBlock expands the RECOVER block, as setupBlock expands SETUP:
// at most one, in the main script outside every block (checkBlocks), and
// before the first CASE, so a reader meets it first.
func (x *expander) recoverBlock(ln, end srcLine, header []lexeme, body []srcLine, sc *scope, fr *frame) error {
	switch {
	case len(header) != 1:
		return errAt(ln, "RECOVER stands alone on its line")
	case x.recover != nil:
		return errAt(ln, "a script has one RECOVER block, and this one's is at line %s", x.recover.c.Label)
	case len(x.cases) > 0:
		return errAt(ln, "RECOVER comes before the first CASE (line %s)", x.cases[0].c.Label)
	}

	sp := &span{begin: len(x.out)}
	sp.c.Label = label(ln, fr)

	if err := x.emit(ln, fr, &Statement{Text: "RECOVER", def: recoverDef, Quals: map[string]float64{}, span: sp}); err != nil {
		return err
	}

	x.recover = sp
	x.inRecover = true

	if err := x.expandLines(body, sc, fr); err != nil {
		return err
	}

	x.inRecover = false
	sp.end = len(x.out)

	return x.emit(end, fr, &Statement{Text: "END RECOVER", def: recoverEndDef, Quals: map[string]float64{}, span: sp})
}

// checkWatch is WATCH's check: a watch for nothing would be met at once.
func checkWatch(st *Statement) error {
	if st.Strings[0] == "" {
		return errors.New("WATCH needs some text to watch for")
	}

	return nil
}

// --- Running: the session's side ---

// A watch is a WATCH in force: its text, whether it stops the script
// (STOP) or fails the case (FAIL), the WATCH statement's line and label,
// for its failure, and where in the output it looks from.
type watch struct {
	text   []byte
	stop   bool
	halted bool // a connection's WATCH ... HALTED: the target no longer runs
	line   int
	label  string
	from   int
}

// A watchHit is a watch whose text has been seen, ending at raw[at].
type watchHit struct {
	w  *watch
	at int
}

// Watch watches the output from here on for text: WATCH. stop says the
// script ends when it is seen (STOP); otherwise the case fails (FAIL). A
// second WATCH for the same text takes the place of the first, but a
// connection's WATCH ... HALTED keeps its meaning: the text still says
// the target has halted, whatever the script's WATCH says.
func (s *Session) Watch(text string, stop bool) {
	s.begin(func() string {
		action := " FAIL"
		if stop {
			action = " STOP"
		}

		return "WATCH \"" + EncodeString([]byte(text)) + "\"" + action
	})

	w := &watch{text: []byte(text), stop: stop, from: len(s.raw)}
	if s.stmt != nil {
		w.line, w.label = stmtPlace(s.stmt)
	}

	for i, old := range s.watches {
		if bytes.Equal(old.text, w.text) {
			w.halted = old.halted
			s.watches[i] = w

			return
		}
	}

	s.watches = append(s.watches, w)
}

// watchSeen looks for the watches' texts in the output taken, and returns
// the one seen first that hasn't been acted on, or nil.
func (s *Session) watchSeen() *watchHit {
	if s.pending != nil || len(s.watches) == 0 {
		return s.pending
	}

	for _, w := range s.watches {
		i := bytes.Index(s.raw[w.from:], w.text)
		if i < 0 {
			// Keep what could still be the start of the text.
			w.from = max(w.from, len(s.raw)-len(w.text)+1)

			continue
		}

		if at := w.from + i + len(w.text); s.pending == nil || at < s.pending.at {
			s.pending = &watchHit{w: w, at: at}
		}
	}

	if s.pending != nil {
		s.pending.w.from = s.pending.at
	}

	return s.pending
}

// watchFailure records the failure of the watch seen (watchSeen's), noted
// where its text ended, and leaves it for the runner (tripped).
func (s *Session) watchFailure() error {
	h := s.pending
	s.pending = nil
	s.tripped = h.w

	return s.record(Failure{Line: h.w.line, Label: h.w.label,
		Reason: "the watched text \"" + EncodeString(h.w.text) + "\" was seen"}, h.at)
}

// checkWatches takes the output and, if a watched text has been seen,
// records its failure: after each statement the runner carries out.
func (s *Session) checkWatches() error {
	if len(s.watches) == 0 {
		return nil
	}

	s.Pump()

	if s.watchSeen() == nil {
		return nil
	}

	return s.watchFailure()
}

// skipWatches moves every watch past the output taken: what came while
// the operator had the keyboard isn't watched.
func (s *Session) skipWatches() {
	for _, w := range s.watches {
		w.from = len(s.raw)
	}

	s.pending = nil
}

// unmet ends a wait that wasn't met: a failure, unless something runs
// instead (s.otherwise), when it is noted as not met and errUnmet is
// returned.
func (s *Session) unmet(reason string) error {
	if s.otherwise == "" {
		return s.fail(reason)
	}

	where := ""
	if s.stmt != nil {
		where = " at line " + stmtLabel(s.stmt)
	}

	s.event("not met" + where + ": " + reason + ", so " + s.otherwise)

	return errUnmet
}

// WaitFirst waits for whichever of texts comes first in the output after
// the mark: WAIT FIRST. It returns the index of the text seen, the one
// that begins first (of two that begin together, the one given first),
// and moves the mark to its end. When none is seen within timeout, or
// before the session ends, it fails; but with orTimeout set it notes that
// WHEN TIMEOUT runs instead and returns -1.
func (s *Session) WaitFirst(texts []string, timeout time.Duration, orTimeout bool) (int, error) {
	quoted := make([]string, len(texts))
	for i, t := range texts {
		quoted[i] = "\"" + EncodeString([]byte(t)) + "\""
	}

	describe := func() string { return "WAIT FIRST " + strings.Join(quoted, " ") }
	list := orList(quoted)

	saved := s.otherwise
	defer func() { s.otherwise = saved }()

	s.otherwise = ""
	if orTimeout {
		s.otherwise = "WHEN TIMEOUT runs"
	}

	chosen := -1

	err := s.wait(describe, timeout, func() bool {
		best, bestAt := -1, 0

		for i, t := range texts {
			if j := bytes.Index(s.raw[s.mark:], []byte(t)); j >= 0 && (best < 0 || j < bestAt) {
				best, bestAt = i, j
			}
		}

		if best < 0 {
			return false
		}

		s.mark += bestAt + len(texts[best])
		s.metAt = s.mark
		chosen = best

		return true
	}, list+" not seen", list+" not seen before the session ended")

	if errors.Is(err, errUnmet) {
		return -1, nil
	}

	return chosen, err
}

// --- Running: the runner's side ---

// run carries out the statements from index lo up to hi, in the mode the
// block they're in gives. It passes over the SETUP and RECOVER blocks
// where they stand, runs each CASE (runCase), and jumps over an ELSE
// whose wait was met and a WAIT FIRST's arms not chosen.
func (r *runner) run(lo, hi int, m mode) control {
	s := r.s
	sts := r.sc.Statements

	for i := lo; i < hi; i++ {
		st := sts[i]

		switch st.def {
		case setupDef, recoverDef, cleanupDef:
			i = st.span.end

			continue

		case caseDef:
			if c := r.runCase(st.span); c != goOn {
				return c
			}

			i = st.span.end

			continue
		}

		c := r.step(st, m)

		switch {
		case c == elseRuns:
			if c := r.run(st.orElse.begin, st.orElse.end, m); c != goOn {
				return c
			}

			i = st.orElse.end - 1

		case c != goOn:
			return c

		case st.login != nil && s.jump >= 0:
			i = s.jump - 1 // a LOGIN's or LOGOUT's parts that don't run (login.go)
			s.jump = -1

		case st.orElse != nil:
			i = st.orElse.end - 1 // the wait was met: its ELSE doesn't run

		case st.def == waitFirstDef:
			// The arm's WHEN is noted, then its statements run. When the
			// WAIT FIRST failed under SET FAILURE CONTINUE, none does.
			ch := st.choice

			var a *arm

			switch {
			case s.chosen >= 0:
				a = &ch.arms[s.chosen]
			case s.chosen == -1:
				a = ch.timeout
			}

			if a != nil {
				if c := r.run(a.at, a.end, m); c != goOn {
					return c
				}
			}

			i = ch.end
		}
	}

	return goOn
}

// runRecover runs the RECOVER block after a case's failure. goOn means
// the recovery worked; endCase that a statement in it failed, whatever
// SET FAILURE says; endScript and stopScript end the script.
func (r *runner) runRecover() control {
	sp := r.sc.recover
	sts := r.sc.Statements

	r.noteSpan(sts[sp.begin], "")

	if c := r.run(sp.begin+1, sp.end, inRecover); c != goOn {
		return c
	}

	r.noteSpan(sts[sp.end], "")

	return goOn
}

// stopForWatch ends the script for a WATCH ... STOP: the keyboard is
// handed to the operator first, if there is one, to look at what went
// wrong.
func (r *runner) stopForWatch() {
	s := r.s
	w := r.stopper

	s.Pump()

	text := "the watched text \"" + EncodeString(w.text) + "\" was seen"

	if _, err := s.interact(text+" - the script stops once you hand the keyboard back",
		"the keyboard is handed to the operator before the script stops"); err != nil {
		return
	}

	where := (&Failure{Line: w.line, Label: w.label}).where()

	if w.halted {
		s.event(fmt.Sprintf("the target has halted, as the WATCH at line %s says: nothing more is typed at it", where))

		return
	}

	s.event(fmt.Sprintf("the script stops, as the WATCH at line %s says", where))
}
